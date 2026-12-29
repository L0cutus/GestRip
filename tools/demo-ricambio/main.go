//go:build linux

// Comando demo-ricambio azzera la demo pubblica (slice 270, D-263, D-267): crea un negozio finto nuovo accanto a quello in
// uso, ferma la demo, scambia le due cartelle e riavvia. Non fa parte del programma del negozio, e nessun percorso si può
// dare da fuori: sono tutti fissi qui sotto.
//
//	demo-ricambio controllo    ogni due minuti, da gestrip-demo-ricambio.timer: azzera se è ora o se lo spazio finisce
//	demo-ricambio subito       azzera adesso (sudo, a mano)
//	demo-ricambio avvio        prima di serve, da gestrip-demo.service: un negozio intero c'è sempre
//	demo-ricambio rete         prima di tutto, da gestrip-demo.service: riesce solo se il divieto di uscita funziona
//	demo-ricambio passo NOME   uso interno
//
// controllo e subito girano da root solo per systemctl: ogni file della demo lo tocca un figlio con l'utente della demo.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/disco"
)

const (
	utente         = "gestrip-demo"
	servizio       = "gestrip-demo.service"
	timer          = "gestrip-demo-ricambio.timer"
	radice         = "/opt/gestrip-demo/bin"
	cartellaDati   = "/var/lib/gestrip-demo"
	configurazione = "/etc/gestrip-demo/apparecchio.conf"
	filePassword   = "/etc/gestrip-demo/password"
	fileLucchetto  = "/etc/gestrip-demo/ricambio.lock" // lo apre solo root: la demo non può tenerlo fermo
	facciaInterna  = "127.0.0.1:27111"
	facciaPubblica = "127.0.0.1:27112"
)

// I comandi del README per accendere e spegnere la demo. Con il lucchetto del ricambio non cadono a metà di uno, quando la demo è
// ferma e le cartelle si stanno scambiando.
const (
	accendi = "flock " + fileLucchetto + " systemctl enable --now " + timer + " " + servizio
	spegni  = "flock " + fileLucchetto + " systemctl disable --now " + timer + " " + servizio
)

// Le misure dell'area della demo. Un negozio finto con i disegni pesa circa 1 MB (docs/slices/270).
const (
	mega = 1 << 20
	// misuraArea è quella di gestrip-demo-area.mount.
	misuraArea = 256 * mega
	// postoPerUnNegozio è lo spazio libero che si vuole per creare il nuovo accanto al vecchio.
	postoPerUnNegozio = 32 * mega
	// sogliaLibero: sotto, si azzera. Sta sopra postoPerUnNegozio, così di regola il nuovo ci sta ancora.
	sogliaLibero = 64 * mega
	// massimoDatabase: sopra, si azzera anche se lo spazio c'è.
	massimoDatabase = 100 * mega
	// massimoNegozio: un negozio appena nato più pesante si rifiuta. Due devono stare nell'area con la riserva.
	massimoNegozio = (misuraArea - sogliaLibero) / 2
)

const (
	uscitaErrore     = 1
	uscitaUso        = 2
	uscitaSenzaPosto = 3 // di «passo crea»: errPosto attraversa il confine fra i due processi
)

func main() {
	ctx, ferma := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer ferma()
	err := comando(ctx, os.Args[1:], os.Geteuid(), os.Stdout)
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, "demo-ricambio:", err)
	ferma()
	switch {
	case errors.Is(err, errUso):
		os.Exit(uscitaUso)
	case errors.Is(err, errPosto):
		os.Exit(uscitaSenzaPosto)
	}
	os.Exit(uscitaErrore)
}

var errUso = errors.New("uso: demo-ricambio controllo|subito|avvio|rete")

func comando(ctx context.Context, args []string, uid int, out io.Writer) error {
	if len(args) == 0 {
		return errUso
	}
	switch {
	case len(args) == 1 && args[0] == "rete":
		return senzaUscita(indirizzoDiProva)
	case len(args) == 1 && (args[0] == "controllo" || args[0] == "subito"):
		if uid != 0 {
			return errors.New("va lanciato da root: ferma e avvia " + servizio)
		}
		if err := montata(cartellaDati); err != nil {
			return err
		}
		r, err := ricambioVero()
		if err != nil {
			return err
		}
		if args[0] == "subito" {
			return unoPerVolta(ctx, fileLucchetto, attesaLucchetto, r.subito)
		}
		err = unoPerVolta(ctx, fileLucchetto, 0, r.controllo)
		if errors.Is(err, disco.ErrOccupata) {
			fmt.Fprintln(os.Stderr, "demo-ricambio: un altro ricambio è in corso")
			return nil
		}
		return err
	case len(args) == 1 && args[0] == "avvio", len(args) == 2 && args[0] == "passo":
		// Mai root: un collegamento messo da chi avesse preso la demo non deve portare fuori dai file della demo.
		if uid == 0 {
			return errors.New("i file della demo li tocca solo l'utente " + utente + ", mai root")
		}
		if err := montata(cartellaDati); err != nil {
			return err
		}
		return areaVera().passo(ctx, args[len(args)-1], out)
	}
	return errUso
}

// areaVera è la cartella della demo con i percorsi e le misure di produzione.
func areaVera() area {
	return area{
		base:   cartellaDati,
		semina: negozioFinto(radice+"/negoziofinto", filePassword),
		libero: func() (uint64, error) { return disco.SpazioLibero(cartellaDati) },
		adesso: time.Now,
		durata: func() (time.Duration, error) { return durataDi(configurazione) },
	}
}

// durataDi legge la durata dal file dell'apparecchio della demo, lo stesso da cui serve prende i testi: è l'unica fonte.
func durataDi(percorso string) (time.Duration, error) {
	c, err := apparecchio.LeggiCon(percorso, apparecchio.Regole{SoloForma: true})
	if err != nil {
		return 0, err
	}
	if !c.Demo || c.DemoRicambio == 0 {
		return 0, fmt.Errorf("%s: servono «%s = si» e «%s = 2h»", percorso, apparecchio.ChiaveDemo, apparecchio.ChiaveDemoRicambio)
	}
	return c.DemoRicambio, nil
}

// negozioFinto crea un negozio con lo strumento negoziofinto; la password resta nel suo file.
func negozioFinto(programma, password string) func(context.Context, string) error {
	return func(ctx context.Context, dir string) error {
		cmd := exec.CommandContext(ctx, programma, "-dati", dir, "-password-file", password)
		cmd.Env = []string{"PATH=/usr/bin:/bin"}
		nelSuoGruppo(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("negoziofinto: %w: %s", err, out)
		}
		return nil
	}
}

// passo esegue un passo sui file della demo. «stato» scrive il suo esito in JSON su out.
func (a area) passo(ctx context.Context, nome string, out io.Writer) error {
	libera, err := a.blocca(ctx)
	if err != nil {
		return err
	}
	defer libera()
	if err := a.controlla(); err != nil {
		return err
	}
	switch nome {
	case "avvio":
		return a.avvio(ctx)
	case "stato":
		s, err := a.stato()
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(s)
	case "crea":
		return a.crea(ctx)
	case "segna":
		return a.segna()
	case "scambia":
		return a.scambia()
	case "svuota":
		return a.svuota()
	case "pulisci":
		return a.pulisci(false)
	case "riuscito":
		return a.pulisci(true)
	}
	return errUso
}
