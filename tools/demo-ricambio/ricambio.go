//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/disco"
)

// attesaSalute è quanto la demo ha per rispondere dopo un avvio; tempoComando il tetto di un systemctl o di un passo, sopra
// i tempi di gestrip-demo.service.
const (
	attesaSalute = time.Minute
	tempoComando = 3 * time.Minute
	// attesaLucchetto è quanto «subito» aspetta un giro del timer: il tetto di gestrip-demo-ricambio.service.
	attesaLucchetto = 20 * time.Minute
)

// ricambio è la parte che ferma e avvia la demo. Non tocca nessun file: lo fanno i passi.
type ricambio struct {
	passo     func(ctx context.Context, nome string) (string, error)
	systemctl func(ctx context.Context, args ...string) (string, error)
	salute    func(ctx context.Context) error
	attesa    time.Duration
	registro  io.Writer
	punto     func(string) // solo le prove
}

func (r ricambio) qui(punto string) {
	if r.punto != nil {
		r.punto(punto)
	}
}

func (r ricambio) scrivi(f string, a ...any) {
	_, _ = fmt.Fprintf(r.registro, "demo-ricambio: "+f+"\n", a...)
}

func (r ricambio) fai(ctx context.Context, nome string) error {
	_, err := r.passo(ctx, nome)
	r.qui("passo " + nome)
	return err
}

func (r ricambio) ferma(ctx context.Context) error {
	_, err := r.systemctl(ctx, "stop", servizio)
	r.qui("stop")
	return err
}

// errNonRisponde è la demo partita che non risponde: la colpa è del negozio in uso. Un comando che non riesce è un altro errore.
var errNonRisponde = errors.New("la demo non risponde")

// avvia fa partire la demo e aspetta che risponda.
func (r ricambio) avvia(padre context.Context) error {
	ctx := padre
	_, err := r.systemctl(ctx, "start", servizio)
	r.qui("start")
	if err != nil {
		return err
	}
	ctx, fine := context.WithTimeout(ctx, r.attesa)
	defer fine()
	for {
		err := r.salute(ctx)
		if err == nil {
			r.qui("risponde")
			return nil
		}
		select {
		case <-ctx.Done():
			if padre.Err() != nil {
				return padre.Err()
			}
			return fmt.Errorf("%w dopo %v: %w", errNonRisponde, r.attesa, err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// controllo è il giro del timer: finisce un ricambio rimasto a metà, o ne fa uno se serve. Una demo fermata a mano resta ferma.
func (r ricambio) controllo(ctx context.Context) error {
	s, err := r.leggiStato(ctx)
	if err != nil {
		return err
	}
	if s.InCorso {
		// Un giro partito prima dello spegnimento può arrivare qui dopo: la demo spenta non si riaccende.
		if err := r.timerAttivo(ctx); err != nil {
			r.scrivi("un ricambio è rimasto a metà, ma non lo finisco: %v", err)
			return nil
		}
		if err := r.riprendi(ctx, s.Altro); !errors.Is(err, errNonRisponde) {
			return err
		}
		return r.ricambia(ctx, "nessun negozio risponde")
	}
	if s.Motivo == "" {
		return nil
	}
	// is-active esce con un errore per ogni stato che non è «active»: conta la parola.
	switch attiva, err := r.systemctl(ctx, "is-active", servizio); strings.TrimSpace(attiva) {
	case "":
		return fmt.Errorf("stato di %s: %w", servizio, err)
	case "inactive", "deactivating":
		r.scrivi("la demo è ferma: non la tocco")
		return nil
	case "active":
	default: // caduta: spenta così resta «failed», e non si riaccende
		if err := r.timerAttivo(ctx); err != nil {
			r.scrivi("la demo è %s, ma non la azzero: %v", strings.TrimSpace(attiva), err)
			return nil
		}
	}
	return r.ricambia(ctx, s.Motivo)
}

func (r ricambio) leggiStato(ctx context.Context) (s stato, err error) {
	testo, err := r.passo(ctx, "stato")
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(testo), &s); err != nil {
		return s, fmt.Errorf("stato della demo: %w", err)
	}
	return s, nil
}

// riprendi finisce un ricambio rimasto a metà. Se il negozio in uso non risponde e ce n'è un altro intero prova con quello:
// può essere l'ultimo che funzionava, e crearne uno nuovo lo butterebbe. errNonRisponde vuol dire che non risponde nessuno dei
// due; con un altro errore non si sa, e chi chiama si ferma: il segno resta e il giro dopo riprova.
func (r ricambio) riprendi(ctx context.Context, altro bool) error {
	r.scrivi("un ricambio è rimasto a metà: lo finisco")
	err := r.avvia(ctx)
	if errors.Is(err, errNonRisponde) && altro {
		r.scrivi("%v: provo con l'altro negozio", err)
		if err := r.ferma(ctx); err != nil {
			return err
		}
		if err := r.fai(ctx, "scambia"); err != nil {
			return err
		}
		err = r.avvia(ctx)
	}
	if err != nil {
		r.scrivi("%v", err)
		return err
	}
	return r.fai(ctx, "riuscito")
}

// timerAttivo è nil se il timer del ricambio gira. Con il timer fermo la demo è spenta: accenderla da qui la lascerebbe aperta
// senza più azzeramenti.
func (r ricambio) timerAttivo(ctx context.Context) error {
	x, err := r.systemctl(ctx, "is-active", timer)
	if strings.TrimSpace(x) == "active" {
		return nil
	}
	return fmt.Errorf("%s non è attivo (%w): la demo resterebbe accesa senza azzerarsi più. Prima: systemctl enable --now %s %s",
		timer, err, timer, servizio)
}

// subito azzera adesso. Un ricambio rimasto a metà si finisce prima, per tornare a un negozio che risponde.
func (r ricambio) subito(ctx context.Context) error {
	if err := r.timerAttivo(ctx); err != nil {
		return err
	}
	s, err := r.leggiStato(ctx)
	if err != nil {
		return err
	}
	if s.InCorso {
		if err := r.riprendi(ctx, s.Altro); err != nil && !errors.Is(err, errNonRisponde) {
			return err
		}
	}
	return r.ricambia(ctx, "chiesto a mano")
}

// ricambia azzera la demo. Fino a «segna» la demo gira su quella di prima, e un errore la lascia lì.
func (r ricambio) ricambia(ctx context.Context, motivo string) error {
	r.scrivi("azzero la demo: %s", motivo)
	senzaPosto := false
	if err := r.fai(ctx, "crea"); errors.Is(err, errPosto) {
		r.scrivi("%v: tolgo prima il vecchio", err)
		senzaPosto = true
	} else if err != nil {
		return fmt.Errorf("negozio nuovo non creato, la demo resta su quello di prima: %w", err)
	}
	if err := r.fai(ctx, "segna"); err != nil {
		return err
	}
	if err := r.ferma(ctx); err != nil {
		return err // il segno resta: il controllo dopo la rimette su
	}
	cambia := "scambia"
	if senzaPosto {
		cambia = "svuota" // il nuovo lo crea «avvio», prima di serve
	}
	if err := r.fai(ctx, cambia); err != nil {
		return errors.Join(err, r.avvia(ctx))
	}
	err := r.avvia(ctx)
	if err == nil {
		if err := r.fai(ctx, "riuscito"); err != nil {
			return err
		}
		r.scrivi("demo azzerata")
		return nil
	}
	if senzaPosto {
		return fmt.Errorf("negozio nuovo: %w", err)
	}
	r.scrivi("%v: rimetto il negozio di prima", err)
	err = fmt.Errorf("il negozio nuovo non risponde: %w", err)
	if e := r.ferma(ctx); e != nil {
		return errors.Join(err, e)
	}
	if e := r.fai(ctx, "scambia"); e != nil {
		return errors.Join(err, e, r.avvia(ctx))
	}
	if e := r.avvia(ctx); e != nil {
		return errors.Join(err, e)
	}
	return errors.Join(err, r.fai(ctx, "pulisci"))
}

// ricambioVero usa systemctl, i passi come utente della demo e la salute della faccia interna.
func ricambioVero() (ricambio, error) {
	u, err := user.Lookup(utente)
	if err != nil {
		return ricambio{}, err
	}
	uid, errU := strconv.ParseUint(u.Uid, 10, 32)
	gid, errG := strconv.ParseUint(u.Gid, 10, 32)
	if err := errors.Join(errU, errG); err != nil {
		return ricambio{}, err
	}
	if uid == 0 || gid == 0 {
		return ricambio{}, fmt.Errorf("l'utente %s è root", utente)
	}
	return ricambio{
		passo: func(ctx context.Context, nome string) (string, error) {
			return esegui(ctx, &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: []uint32{}},
				radice+"/demo-ricambio", "passo", nome)
		},
		systemctl: func(ctx context.Context, args ...string) (string, error) {
			return esegui(ctx, nil, "/usr/bin/systemctl", append([]string{"--no-ask-password"}, args...)...)
		},
		salute:   func(ctx context.Context) error { return saluteDi(ctx, "http://"+facciaInterna+"/healthz") },
		attesa:   attesaSalute,
		registro: os.Stderr,
	}, nil
}

// esegui lancia un programma con l'ambiente pulito e, se c'è, un altro utente; dà quello che scrive.
func esegui(ctx context.Context, chi *syscall.Credential, programma string, args ...string) (string, error) {
	ctx, fine := context.WithTimeout(ctx, tempoComando)
	defer fine()
	cmd := exec.CommandContext(ctx, programma, args...)
	cmd.Env, cmd.Dir = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}, "/"
	nelSuoGruppo(cmd)
	cmd.SysProcAttr.Credential = chi
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, os.Stderr
	err := cmd.Run()
	var uscita *exec.ExitError
	switch {
	case chi != nil && errors.As(err, &uscita) && uscita.ExitCode() == uscitaSenzaPosto:
		err = errPosto
	case err != nil:
		err = fmt.Errorf("%s %s: %w", programma, strings.Join(args, " "), err)
	}
	return out.String(), err
}

// nelSuoGruppo: il figlio, e i figli suoi, muoiono con questo processo e allo scadere del tempo.
func nelSuoGruppo(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
}

// saluteDi prova una volta /healthz: 200 e «ok», senza proxy né rimandi.
func saluteDi(ctx context.Context, indirizzo string) error {
	ctx, fine := context.WithTimeout(ctx, 5*time.Second)
	defer fine()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, indirizzo, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // in sola lettura
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || string(corpo) != "ok" {
		return fmt.Errorf("/healthz: %d %q", resp.StatusCode, corpo)
	}
	return nil
}

// unoPerVolta esegue fai con il lucchetto del ricambio; se è occupato aspetta fino ad attesa, poi disco.ErrOccupata.
func unoPerVolta(ctx context.Context, percorso string, attesa time.Duration, fai func(context.Context) error) error {
	scade := time.Now().Add(attesa)
	for {
		libera, err := prendiLucchetto(percorso)
		if err == nil {
			defer libera()
			return fai(ctx)
		}
		if !errors.Is(err, disco.ErrOccupata) || !time.Now().Before(scade) {
			return fmt.Errorf("lucchetto del ricambio: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// prendiLucchetto tiene un ricambio per volta. Il file lo crea la posa, leggibile solo da root.
func prendiLucchetto(percorso string) (func(), error) {
	f, err := os.OpenFile(percorso, os.O_RDONLY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			err = disco.ErrOccupata
		}
		return nil, errors.Join(err, f.Close())
	}
	return func() { _ = f.Close() }, nil
}
