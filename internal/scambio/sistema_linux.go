//go:build linux

package scambio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/disco"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/versione"
)

type statoFile = unix.Stat_t

// ambienteVero è l'ambiente del programma: percorsi fissi, funzioni vere. Non tocca il disco.
func ambienteVero(programma string) (*ambiente, error) {
	return &ambiente{
		radice:              Radice,
		fileStato:           FileStato,
		cartellaStato:       CartellaStato,
		cartellaRichiesta:   CartellaRichiesta,
		cartellaDati:        CartellaDati,
		programma:           programma,
		èRoot:               func() bool { return os.Geteuid() == 0 },
		verifica:            pacchetto.VerificaConChiaviDelProgramma,
		canale:              canaleDellaMacchina,
		installa:            aggiorna.Installa,
		sincronizzaReleases: aggiorna.SincronizzaReleases,
		scambia:             aggiorna.Scambia,
		aggiornaMassimo:     aggiorna.AggiornaMassimo,
		registra:            aggiorna.RegistraScambio,
		togliVersione:       aggiorna.TogliVersione,
		potaVersioni:        aggiorna.PotaVersioni,
		versione:            versioneVera{tempo: TempoVersione},
		copiaDB:             copiaVera{tempo: TempoCopiaDatabase},
		spazioLibero:        disco.SpazioLibero,
		rinominaIn:          rinominaSenzaSovrascrivereIn,
		fsyncCartella:       fsyncDescrittore,
		servizio:            servizioVero(),
		salute:              saluteVera(),
		stessoBinario:       stessoBinarioVero,
		tempoAvvio:          TempoAvvio,
		intervalloAvvio:     IntervalloAvvio,
		adesso:              clock.Sistema{}.Adesso,
		fstat:               unix.Fstat,
		gidDi:               gidDalDatabase,
		registro:            os.Stderr,
		comandoAspetta:      func(id string) (bool, error) { return comandoAspettaVero(CartellaDati, id) },
		accensione:          Accensione,
		siSpegne:            spegnimentoVero().siSpegne,
		unitàAttive: func(ctx context.Context) (attive []string, err error) {
			for _, u := range unitàDaFermare {
				attiva, err := servizioSystemctl{programma: Systemctl, tempo: TempoSpegnimento}.attiva(ctx, "/run/systemd/system", u)
				if err != nil {
					return nil, err
				}
				if attiva {
					attive = append(attive, u)
				}
			}
			return attive, nil
		},
		collega: collegaSenzaSeguire,
		chown: func(fd int, u Utente) error {
			return unix.Fchown(fd, int(u.Uid), int(u.Gid))
		},
	}, nil
}

// canaleDellaMacchina è il canale degli aggiornamenti scritto nel file dell'apparecchio (percorso fisso), con il file e
// la cartella di root (canaleDa).
func canaleDellaMacchina() (string, error) { return canaleDa(apparecchio.PercorsoConfigurazione, 0) }

// canaleDa legge il canale degli aggiornamenti dal file dell'apparecchio percorso, per l'aiutante root (slice 213,
// D-223): come fanno sshd e sudo con i loro file, la cartella e il file devono essere dell'utente uid (root nel
// programma) e non scrivibili da gruppo e altri, il file un file normale e non un collegamento; altrimenti rifiuto con
// il motivo. Il file si legge poi solo nella forma (l'aiutante non avvia sidecar). Un file (o una cartella) che manca
// vale stabile, il canale più stretto.
func canaleDa(percorso string, uid uint32) (string, error) {
	controlla := func(p string, cartella bool) (bool, error) {
		fi, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		switch {
		case fi.Mode()&os.ModeSymlink != 0:
			return false, fmt.Errorf("%s è un link: deve essere il file (o la cartella) stesso", p)
		case cartella && !fi.IsDir(), !cartella && !fi.Mode().IsRegular():
			return false, fmt.Errorf("%s non è una cartella o un file normale", p)
		case !ok:
			return false, fmt.Errorf("%s: proprietario illeggibile", p)
		case st.Uid != uid:
			return false, fmt.Errorf("%s non è di root (proprietario %d): sudo chown root:root %s", p, st.Uid, p)
		case fi.Mode().Perm()&0o022 != 0:
			return false, fmt.Errorf("%s è scrivibile dal gruppo o dagli altri (permessi %04o): sudo chmod go-w %s", p, fi.Mode().Perm(), p)
		}
		return true, nil
	}
	for _, x := range []struct {
		p        string
		cartella bool
	}{{filepath.Dir(percorso), true}, {percorso, false}} {
		c, err := controlla(x.p, x.cartella)
		if err != nil {
			return "", err
		}
		if !c {
			return versione.CanaleStabile, nil
		}
	}
	c, err := apparecchio.LeggiCon(percorso, apparecchio.Regole{SoloForma: true})
	if err != nil {
		return "", err
	}
	return c.Canale(), nil
}

// prendiLucchetto prende il flock esclusivo su cartellaStato/lucchetto senza aspettare: un altro aiutante al lavoro
// dà ErrOccupato. Il file non si toglie mai (toglierlo romperebbe il lucchetto di chi lo tiene).
func (a *ambiente) prendiLucchetto() (func(), error) {
	fd, err := unix.Open(filepath.Join(a.cartellaStato, NomeLucchetto),
		unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, fmt.Errorf("scambio: lucchetto: %w", err)
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd) // solo il lucchetto
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrOccupato
		}
		return nil, fmt.Errorf("scambio: lucchetto: %w", err)
	}
	return func() { _ = unix.Close(fd) }, nil // la chiusura toglie il flock
}

// leggiRichiesta apre la cartella della richiesta (O_DIRECTORY|O_NOFOLLOW: un collegamento non si apre e non si
// tocca), poi la richiesta relativa al descrittore della cartella con O_NOFOLLOW|O_NONBLOCK, la controlla con fstat
// sul descrittore (file normale, dello stesso proprietario della cartella, non scrivibile da gruppo e altri, al più
// DimensioneMassimaRichiesta byte) e la legge una volta sola. L'utente del servizio è il proprietario della cartella
// (non root, cartella non scrivibile da gruppo e altri) con il suo gruppo principale preso dal database degli utenti.
// Poi la toglie (unlinkat sul descrittore della cartella) qualunque cosa fosse, anche se la cartella non va bene: con
// PathExists una richiesta rimasta farebbe riscattare la unit path fino al tetto di avvii di systemd, e la path
// resterebbe ferma anche per le richieste buone. Richiesta assente: errAssente (o l'errore della cartella).
//
// Quando dà una richiesta senza errore la sua cancellazione è durevole (slice 250, D-247): dopo un blackout non
// ricompare e la unit path non rilancia l'aiutante con il giornale «interrotta». Se non è riuscito SOLO l'fsync della
// cartella, dà la richiesta e l'utente buoni insieme a un *erroreNonDurevole: esegui registra «fallito», tranne nei rifiuti che non scrivono
// niente nello stato (elencati lì). Con ogni
// altro errore (cartella, lettura, unlinkat, decodifica) l'fsync non riuscito è solo testo in più: nessun esito.
func (a *ambiente) leggiRichiesta() (Richiesta, Utente, error) {
	dfd, err := apriCartellaRichiesta(a.cartellaRichiesta)
	if err != nil {
		return Richiesta{}, Utente{}, err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	if a.dopoAperturaCartella != nil {
		a.dopoAperturaCartella()
	}
	utente, errCartella := a.utenteDellaCartella(dfd)

	fd, err := unix.Openat(dfd, NomeRichiesta, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOCTTY, 0)
	if errors.Is(err, unix.ENOENT) {
		if errCartella != nil {
			return Richiesta{}, Utente{}, errCartella
		}
		return Richiesta{}, Utente{}, errAssente
	}
	var b []byte
	var errLettura error
	switch {
	case err != nil:
		errLettura = illeggibile(fmt.Sprintf("non si apre (collegamento simbolico o altro): %v", err))
	case errCartella != nil:
		_ = unix.Close(fd) // non si legge: la cartella non va bene
	default:
		b, errLettura = a.leggiDescrittore(fd, utente.Uid)
	}
	errTogli, errFsync := a.togliRichiesta(dfd)
	if errCartella != nil || errLettura != nil || errTogli != nil {
		return Richiesta{}, Utente{}, errors.Join(errCartella, errLettura, errTogli, errFsync)
	}
	r, err := DecodificaRichiesta(b)
	if err != nil {
		return Richiesta{}, Utente{}, errors.Join(err, errFsync)
	}
	if errFsync != nil {
		return r, utente, &erroreNonDurevole{errFsync}
	}
	return r, utente, nil
}

// ripresaChiesta: nella cartella c'è la richiesta «riprendi» di id, buona come la vuole leggiRichiesta. Sola lettura: resta lì per il giro
// dopo. Ogni errore vale no.
func (a *ambiente) ripresaChiesta(id string) bool {
	dfd, err := apriCartellaRichiesta(a.cartellaRichiesta)
	if err != nil {
		return false
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	utente, err := a.utenteDellaCartella(dfd)
	if err != nil {
		return false
	}
	fd, err := unix.Openat(dfd, NomeRichiesta, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOCTTY, 0)
	if err != nil {
		return false
	}
	b, err := a.leggiDescrittore(fd, utente.Uid)
	if err != nil {
		return false
	}
	r, err := DecodificaRichiesta(b)
	return err == nil && r.Tipo == TipoRiprendi && r.Id == id
}

// apriCartellaRichiesta apre la cartella della richiesta senza seguire un collegamento.
func apriCartellaRichiesta(cartella string) (int, error) {
	dfd, err := unix.Open(cartella, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("scambio: cartella della richiesta %s (deve essere una cartella vera): %w", cartella, err)
	}
	return dfd, nil
}

// togliRichiesta toglie la richiesta relativa al descrittore della cartella (mai per percorso: la cartella potrebbe
// essere stata scambiata dopo l'apertura) e rende durevole la cancellazione con l'fsync della stessa cartella (slice
// 250, D-247), anche se la richiesta era già sparita (ENOENT: chi l'ha tolta può non averlo fatto). I due errori sono
// distinti: con errTogli l'fsync non si prova. L'fsync è uno solo: dopo un fallimento il kernel può aver già scartato
// l'errore, e un secondo tentativo direbbe «bene» senza aver scritto niente.
func (a *ambiente) togliRichiesta(dfd int) (errTogli, errFsync error) {
	if err := unix.Unlinkat(dfd, NomeRichiesta, 0); err != nil && !errors.Is(err, unix.ENOENT) {
		return fmt.Errorf("scambio: non riesco a togliere la richiesta: %w", err), nil
	}
	if err := a.fsyncCartella(dfd); err != nil {
		return nil, fmt.Errorf("scambio: fsync della cartella della richiesta: %w", err)
	}
	return nil, nil
}

// scartaRichiesta toglie la richiesta senza leggerla (quando il giro non può comunque andare), con lo stesso fsync:
// se non riesce è un errore come gli altri, senza esito (non c'è un id).
func (a *ambiente) scartaRichiesta() error {
	dfd, err := apriCartellaRichiesta(a.cartellaRichiesta)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	return errors.Join(a.togliRichiesta(dfd))
}

// utenteDellaCartella: proprietario della cartella (non root; cartella non scrivibile da gruppo e altri) e il suo
// gruppo principale dal database degli utenti, che non deve essere root.
func (a *ambiente) utenteDellaCartella(dfd int) (Utente, error) {
	var sd statoFile
	if err := a.fstat(dfd, &sd); err != nil {
		return Utente{}, fmt.Errorf("scambio: cartella della richiesta: %w", err)
	}
	if sd.Mode&unix.S_IFMT != unix.S_IFDIR || sd.Uid == 0 || sd.Mode&0o022 != 0 {
		return Utente{}, fmt.Errorf("scambio: la cartella della richiesta %s deve essere dell'utente del servizio "+
			"(non root) e non scrivibile da gruppo e altri", a.cartellaRichiesta)
	}
	gid, err := a.gidDi(sd.Uid)
	if err != nil {
		return Utente{}, fmt.Errorf("scambio: gruppo dell'utente del servizio (uid %d): %w", sd.Uid, err)
	}
	if gid == 0 {
		return Utente{}, fmt.Errorf("scambio: l'utente del servizio (uid %d) ha il gruppo root", sd.Uid)
	}
	return Utente{Uid: sd.Uid, Gid: gid}, nil
}

// gidDalDatabase è il gruppo principale dell'utente uid secondo il database degli utenti (/etc/passwd).
func gidDalDatabase(uid uint32) (uint32, error) {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return 0, err
	}
	g, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("gruppo %q non numerico", u.Gid)
	}
	return uint32(g), nil
}

// leggiDescrittore controlla il file aperto con fstat e lo legge al più per il tetto più un byte; chiude fd.
func (a *ambiente) leggiDescrittore(fd int, proprietario uint32) ([]byte, error) {
	f := os.NewFile(uintptr(fd), NomeRichiesta)
	defer func() { _ = f.Close() }() // solo lettura
	var st statoFile
	if err := a.fstat(fd, &st); err != nil {
		return nil, fmt.Errorf("scambio: richiesta: %w", err)
	}
	switch {
	case st.Mode&unix.S_IFMT != unix.S_IFREG:
		return nil, illeggibile("non è un file normale")
	case st.Uid != proprietario:
		return nil, illeggibile("non è dell'utente del servizio (il proprietario della cartella)")
	case st.Mode&0o022 != 0:
		return nil, illeggibile("scrivibile dal gruppo o da altri")
	case st.Size > DimensioneMassimaRichiesta:
		return nil, illeggibile("troppo grande")
	}
	b, err := io.ReadAll(io.LimitReader(f, DimensioneMassimaRichiesta+1))
	if err != nil {
		return nil, fmt.Errorf("scambio: richiesta: %w", err)
	}
	if len(b) > DimensioneMassimaRichiesta {
		return nil, illeggibile("troppo grande")
	}
	return b, nil
}

// servizioSystemctl ferma, avvia senza aspettare e interroga gestrip.service con systemctl: percorso fisso, ambiente
// minimo, tempo massimo per comando.
type servizioSystemctl struct {
	programma string
	tempo     time.Duration
}

func servizioVero() servizioSystemctl {
	return servizioSystemctl{programma: Systemctl, tempo: TempoSystemctl}
}

// spegnimentoVero è systemctl con il tempo di siSpegne.
func spegnimentoVero() servizioSystemctl {
	return servizioSystemctl{programma: Systemctl, tempo: TempoSpegnimento}
}

// siSpegne: systemd dice «stopping» da quando comincia lo spegnimento, prima di fermare le unità, e l'uscita è 1: conta il testo.
//
// Il segnale dello spegnimento arriva a tutta l'unità dell'aiutante, e può uccidere anche questa domanda: senza risposta si rifà, fino a
// tre volte e in tutto nel tempo di s.
func (s servizioSystemctl) siSpegne() bool {
	ctx, annulla := context.WithTimeout(context.Background(), s.tempo)
	defer annulla()
	for range 3 {
		b, _ := s.uscita(ctx, "is-system-running")
		if r := string(bytes.TrimSpace(b)); r != "" {
			return r == "stopping"
		}
		if !clock.Aspetta(ctx, 100*time.Millisecond) {
			break
		}
	}
	return false
}

// AiutanteAlLavoro dice se l'aiutante sta lavorando, chiesto a systemd senza privilegi (slice 283, voce 76): i suoi lucchetti
// sono di root. Con un errore non si sa.
func AiutanteAlLavoro(ctx context.Context) (bool, error) {
	return servizioSystemctl{programma: Systemctl, tempo: TempoSpegnimento}.aiutanteAlLavoro(ctx, "/run/systemd/system")
}

func (s servizioSystemctl) aiutanteAlLavoro(ctx context.Context, cartella string) (bool, error) {
	return s.attiva(ctx, cartella, NomeAiutante)
}

// attiva dice se unità non è ferma: cartella c'è solo se il PC è avviato con systemd (sd_booted); se no, per esempio da un disco di soccorso,
// nessuno può lanciare l'aiutante. Un'unità che non c'è è «inactive».
func (s servizioSystemctl) attiva(ctx context.Context, cartella, unità string) (bool, error) {
	if _, err := os.Lstat(cartella); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	out, err := s.esegui(ctx, "show", "-p", "ActiveState", unità)
	if err != nil {
		return false, err
	}
	stato, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "ActiveState=")
	if !ok || stato == "" {
		return false, fmt.Errorf("systemctl show: risposta inattesa %q", out)
	}
	return stato != "inactive" && stato != "failed", nil
}

func (s servizioSystemctl) Ferma(ctx context.Context) error {
	_, err := s.esegui(ctx, "stop", NomeServizio)
	return err
}

// Avvia mette in coda l'avvio e torna subito (--no-block): l'attesa, con il suo tempo massimo, la fa l'aiutante, così
// un avvio lungo (la migrazione) non viene interrotto uccidendo il client.
func (s servizioSystemctl) Avvia(ctx context.Context) error {
	_, err := s.esegui(ctx, "start", "--no-block", NomeServizio)
	return err
}

// Stato legge ActiveState, SubState, MainPID e NRestarts con un solo systemctl show.
func (s servizioSystemctl) Stato(ctx context.Context) (StatoServizio, error) {
	out, err := s.esegui(ctx, "show", "-p", "ActiveState", "-p", "SubState", "-p", "MainPID", "-p", "NRestarts", NomeServizio)
	if err != nil {
		return StatoServizio{}, err
	}
	return leggiShow(out)
}

// leggiShow legge le righe «ActiveState=…» e «MainPID=…» (in qualunque ordine, tutte e due, una volta sola) e
// «SubState=…» e «NRestarts=…», che sono in più (slice 258, D-254): se mancano, sono ripetute o NRestarts non è un numero
// non sono note e il resto vale lo stesso.
func leggiShow(out []byte) (StatoServizio, error) {
	var st StatoServizio
	visti := map[string]bool{}
	for _, riga := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		k, v, ok := strings.Cut(riga, "=")
		if ok && k == "SubState" {
			st.Sotto = v
			if visti[k] {
				st.Sotto = ""
			}
			visti[k] = true
			continue
		}
		if ok && k == "NRestarts" {
			// 31 bit: sta in un int ovunque. ParseUint rifiuta anche i segni.
			n, err := strconv.ParseUint(v, 10, 31)
			st.Riavvii, st.RiavviiNoti = int(n), err == nil && !visti[k]
			if !st.RiavviiNoti {
				st.Riavvii = 0
			}
			visti[k] = true
			continue
		}
		if !ok || visti[k] {
			return StatoServizio{}, fmt.Errorf("systemctl show: riga inattesa %q", riga)
		}
		visti[k] = true
		switch k {
		case "ActiveState":
			st.Attivo = v
		case "MainPID":
			pid, err := strconv.Atoi(v)
			if err != nil || pid < 0 {
				return StatoServizio{}, fmt.Errorf("systemctl show: MainPID %q", v)
			}
			st.PID = pid
		default:
			return StatoServizio{}, fmt.Errorf("systemctl show: riga inattesa %q", riga)
		}
	}
	if !visti["ActiveState"] || !visti["MainPID"] {
		return StatoServizio{}, errors.New("systemctl show: mancano ActiveState o MainPID")
	}
	return st, nil
}

func (s servizioSystemctl) esegui(ctx context.Context, args ...string) ([]byte, error) {
	b, err := s.uscita(ctx, args...)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// uscita è esegui che dà quello che systemctl ha scritto anche quando esce con un errore.
func (s servizioSystemctl) uscita(ctx context.Context, args ...string) ([]byte, error) {
	ctx, annulla := context.WithTimeout(ctx, s.tempo)
	defer annulla()
	cmd := exec.CommandContext(ctx, s.programma, append([]string{"--no-ask-password"}, args...)...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.Dir = "/"
	figlioNelSuoGruppo(cmd)
	var uscita, errori limitato
	cmd.Stdout, cmd.Stderr = &uscita, &errori
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("systemctl %s: tempo massimo di %v scaduto o interrotto", strings.Join(args, " "), s.tempo)
	}
	if err != nil && uscita.troppa {
		uscita.b.Reset() // un pezzo non è una risposta
	}
	if err != nil {
		return uscita.b.Bytes(), fmt.Errorf("systemctl %s: %w (%s)", strings.Join(args, " "), err, bytes.TrimSpace(errori.b.Bytes()))
	}
	if uscita.troppa {
		return nil, fmt.Errorf("systemctl %s: uscita troppo lunga", strings.Join(args, " "))
	}
	return uscita.b.Bytes(), nil
}

// saluteHTTP prova una volta /healthz: 200 con corpo esatto «ok», niente redirect, niente proxy.
type saluteHTTP struct {
	url   string
	tempo time.Duration
}

func saluteVera() saluteHTTP {
	return saluteHTTP{url: "http://" + IndirizzoSalute + "/healthz", tempo: TempoProvaSalute}
}

func (s saluteHTTP) Prova(ctx context.Context) error {
	ctx, annulla := context.WithTimeout(ctx, s.tempo)
	defer annulla()
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // solo lettura
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || string(corpo) != "ok" {
		return &erroreSalute{codice: resp.StatusCode, corpo: string(corpo)}
	}
	return nil
}

// stessoBinarioVero controlla che il processo pid esegua proprio il file binario: /proc/<pid>/exe e il binario sono lo
// stesso file (dispositivo e inode, non il testo del percorso).
func stessoBinarioVero(pid int, binario string) error {
	if pid <= 1 {
		return fmt.Errorf("processo %d non valido", pid)
	}
	exe, err := os.Stat(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return err
	}
	b, err := os.Stat(binario)
	if err != nil {
		return err
	}
	if !os.SameFile(exe, b) {
		return fmt.Errorf("il processo %d esegue un altro file", pid)
	}
	return nil
}

// versioneVera lancia `binario versione` come utente del servizio, mai come root: ambiente vuoto, cartella «/», stdin
// da /dev/null, uscita con un tetto, tempo massimo e poi SIGKILL al gruppo del figlio.
type versioneVera struct {
	tempo time.Duration
	// senzaCambioUtente: solo i test (che non sono root) non cambiano utente.
	senzaCambioUtente bool
}

// credenziale è l'utente del servizio senza gruppi supplementari.
func credenziale(u Utente) *syscall.Credential {
	return &syscall.Credential{Uid: u.Uid, Gid: u.Gid, Groups: []uint32{}}
}

func (v versioneVera) Controlla(ctx context.Context, binario, attesa, capacita string, u Utente) error {
	if u.Uid == 0 || u.Gid == 0 {
		return errors.New("il binario nuovo non gira mai come root")
	}
	ctx, annulla := context.WithTimeout(ctx, v.tempo)
	defer annulla()
	cmd := v.comando(ctx, binario, u)
	var uscita limitato
	cmd.Stdout = &uscita
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return rifiutoVersione{fmt.Sprintf("`versione` del binario %s: tempo massimo di %v scaduto", attesa, v.tempo), ErrTempoVersione}
	case err != nil:
		return fmt.Errorf("`versione` del binario %s: %w", attesa, err)
	case uscita.troppa:
		return rifiutoVersione{fmt.Sprintf("`versione` del binario %s: uscita troppo lunga", attesa), ErrUscitaVersione}
	}
	ver, sa, ok := leggiUscitaVersione(uscita.b.String())
	if ok && ver != attesa {
		return versioneDiversa(uscita.b.String(), attesa)
	}
	if !ok {
		return rifiutoVersione{fmt.Sprintf("`versione` del binario stampa %q invece di %q", uscita.b.String(), attesa), ErrUscitaVersione}
	}
	if capacita != "" && !slices.Contains(sa, capacita) {
		return fmt.Errorf("%w: il programma %s non dice «%s%s»", ErrSenzaCapacita, attesa, PrefissoCapacita, capacita)
	}
	return nil
}

// ControllaVersioneQui lancia `binario versione` come l'utente di questo processo (serve e gestrip notte girano già
// come utente del servizio: niente cambio d'utente), con lo stesso controllo dell'aiutante (versioneVera: ambiente
// vuoto, cartella «/», stdin da /dev/null, uscita con un tetto, tempo massimo e poi SIGKILL al gruppo del figlio) e
// la stessa lettura dell'uscita: la prima riga deve essere attesa e, con capacita non vuota, ci deve essere
// «sa: capacita» (senza: un errore che avvolge ErrSenzaCapacita). Mai da root (slice 215b, D-231).
func ControllaVersioneQui(ctx context.Context, binario, attesa, capacita string, tempo time.Duration) error {
	if os.Geteuid() == 0 {
		return errors.New("`versione` della versione di prima non si lancia da root")
	}
	u := Utente{Uid: uint32(os.Geteuid()), Gid: uint32(os.Getegid())}
	return versioneVera{tempo: tempo, senzaCambioUtente: true}.Controlla(ctx, binario, attesa, capacita, u)
}

// leggiUscitaVersione legge l'uscita di `gestrip versione` (UscitaVersione): la prima riga è la versione, ogni altra
// è «sa: <nome>» con il nome fatto di minuscole, cifre e trattini; tutto finisce con un a capo, niente righe vuote.
func leggiUscitaVersione(s string) (string, []string, bool) {
	corpo, ok := strings.CutSuffix(s, "\n")
	if !ok {
		return "", nil, false
	}
	righe := strings.Split(corpo, "\n")
	var sa []string
	for _, r := range righe[1:] {
		nome, ok := strings.CutPrefix(r, PrefissoCapacita)
		if !ok || nome == "" || strings.Trim(nome, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return "", nil, false
		}
		sa = append(sa, nome)
	}
	return righe[0], sa, true
}

// comando costruisce `binario versione`: ambiente vuoto, cartella «/», stdin da /dev/null, stderr scartato, gruppo di
// processi suo e, poi (figlioNelSuoGruppo riscrive SysProcAttr), l'utente del servizio senza gruppi supplementari.
func (v versioneVera) comando(ctx context.Context, binario string, u Utente) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binario, "versione")
	cmd.Env = []string{} // vuoto, non nil (nil vorrebbe dire l'ambiente di root)
	cmd.Dir = "/"
	cmd.Stdin = nil // /dev/null
	cmd.Stderr = io.Discard
	figlioNelSuoGruppo(cmd)
	if !v.senzaCambioUtente {
		cmd.SysProcAttr.Credential = credenziale(u)
	}
	return cmd
}

// figlioNelSuoGruppo mette il figlio in un gruppo di processi suo, che muore con l'aiutante e che un tempo scaduto
// uccide intero (anche i nipoti); WaitDelay chiude le uscite rimaste aperte da un nipote.
func figlioNelSuoGruppo(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
}

// limitato tiene al più MassimoUscitaVersione byte e ricorda se ne sono arrivati di più.
type limitato struct {
	b      bytes.Buffer
	troppa bool
}

func (l *limitato) Write(p []byte) (int, error) {
	n := len(p) // si dice sempre di aver preso tutto: il figlio non deve vedere errori di scrittura
	if resto := MassimoUscitaVersione - l.b.Len(); len(p) > resto {
		l.troppa = true
		p = p[:max(resto, 0)]
	}
	l.b.Write(p)
	return n, nil
}
