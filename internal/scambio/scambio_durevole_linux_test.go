//go:build linux

package scambio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// La versione nuova non si avvia mai con un cambio di current non durevole (slice 269, D-264). Il disco finto ricorda
// l'ultimo current reso durevole: è quello che si ritroverebbe dopo un blackout. Il quadro da non far mai nascere è
// «current sulla vecchia, database scritto dalla nuova»: la ripresa lo prenderebbe per un database mai toccato.
func TestNuovaMaiAvviataSenzaScambioDurevole(t *testing.T) {
	const bene, vecchio, fsync, fsyncDue, caduto, rimesso = "bene", "collegamento vecchio", "fsync", "fsync e collegamento", "caduto", "rimesso, fsync caduto"
	for _, avanti := range []string{bene, vecchio, fsync, fsyncDue, caduto, rimesso} {
		for _, indietro := range []string{bene, vecchio, fsync, fsyncDue, caduto} {
			t.Run(avanti+"/"+indietro, func(t *testing.T) {
				p := nuovaProva(t)
				p.richiedi(t, "1.3.0")
				durevole, giri := "1.0.0", 0
				p.a.scambia = func(radice, v string) error {
					p.chiamate = append(p.chiamate, "scambia "+v)
					guasto := []string{avanti, indietro, caduto}[min(giri, 2)]
					giri++
					switch guasto {
					case caduto:
						return errFinto
					case rimesso: // current è tornato dov'era, ma sul disco può esserci ancora il cambio
						return fmt.Errorf("%w: %w", aggiorna.ErrScambioNonDurevole, errFinto)
					}
					if err := aggiorna.Scambia(radice, v); err != nil {
						return err
					}
					switch guasto {
					case fsyncDue:
						return fmt.Errorf("%w: %w: %w", aggiorna.ErrScambioNonDurevole, aggiorna.ErrCollegamentoVecchio, errFinto)
					case fsync:
						return fmt.Errorf("%w: %w", aggiorna.ErrScambioNonDurevole, errFinto)
					case vecchio:
						durevole = v
						return fmt.Errorf("%w: %w", aggiorna.ErrCollegamentoVecchio, errFinto)
					}
					durevole = v
					return nil
				}
				p.a.servizio = servizioChe{servizioFinto{p}, func() {
					c := p.corrente(t)
					if c == "1.3.0" && durevole != c {
						t.Errorf("nuova avviata con current durevole su %s", durevole)
					}
					p.chiamate = append(p.chiamate, "avviata "+c)
				}}
				prima := foto(t, p.a.cartellaDati)
				esito, err := p.a.esegui(context.Background())
				nuova := slices.Contains(p.chiamate, "avviata 1.3.0")
				vecchia := slices.Contains(p.chiamate, "avviata 1.0.0")
				switch {
				case avanti == bene || avanti == vecchio:
					if esito != aggiorna.EsitoRiuscito || err != nil || !nuova {
						t.Fatalf("%q %v %v", esito, err, p.chiamate)
					}
					return
				case avanti == caduto || indietro == bene || indietro == vecchio:
					if esito != aggiorna.EsitoFallitoPrima || err == nil || nuova || !vecchia || p.corrente(t) != "1.0.0" {
						t.Fatalf("%q %v %v", esito, err, p.chiamate)
					}
					if _, err := os.Lstat(filepath.Join(p.a.radice, "releases", "1.3.0")); err == nil {
						t.Error("la versione mai usata è rimasta: lo stesso aggiornamento sarebbe rifiutato")
					}
				default:
					// Né avanti né indietro: fermo, e il comando scrive «fallita senza ritorno» dovunque punti current.
					if esito != aggiorna.EsitoFallito || err == nil || nuova || vecchia ||
						!strings.HasPrefix(p.ultimo(t).Messaggio, aggiorna.InizioCurrentIncerto) {
						t.Fatalf("%q %v %v %+v", esito, err, p.chiamate, p.ultimo(t))
					}
					if _, err := os.Lstat(filepath.Join(p.a.radice, "releases", "1.3.0")); err != nil {
						t.Errorf("tolta una versione a cui current può puntare: %v", err)
					}
				}
				dopo := foto(t, p.a.cartellaDati)
				for nome, c := range prima {
					if dopo[nome] != c {
						t.Errorf("%s cambiato", nome)
					}
				}
			})
		}
	}
}

// Un segnale arrivato proprio durante il cambio non durevole non fa partire la nuova.
func TestSegnaleConLoScambioNonDurevole(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.scambia = func(radice, v string) error {
		p.chiamate = append(p.chiamate, "scambia "+v)
		if err := aggiorna.Scambia(radice, v); err != nil || v == "1.0.0" {
			return err
		}
		if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
			t.Error(err)
		}
		time.Sleep(200 * time.Millisecond)
		return fmt.Errorf("%w: %w", aggiorna.ErrScambioNonDurevole, errFinto)
	}
	p.a.servizio = servizioChe{servizioFinto{p}, func() {
		if c := p.corrente(t); c != "1.0.0" {
			t.Errorf("avviata %s", c)
		}
	}}
	if e, err := p.a.esegui(context.Background()); e != aggiorna.EsitoFallitoPrima || err == nil {
		t.Errorf("%q %v", e, err)
	}
}

// La versione copiata che non si toglie: niente esito, e il messaggio non dice che non è stato toccato niente.
func TestRipresaVersioneCheNonSiToglie(t *testing.T) {
	p := interrotta(t, false)
	if err := os.Mkdir(filepath.Join(p.a.radice, "releases", "1.3.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.copiata(t)
	p.errori["togli"] = errFinto
	esito, err := p.chiedi(t, ripresaDi(idInterrotta))
	if esito != "" || !errors.Is(err, errFinto) || slices.Contains(p.chiamate, "esito") || slices.Contains(p.chiamate, "avvia") {
		t.Fatalf("%q %v %v", esito, err, p.chiamate)
	}
	if s := err.Error(); strings.Contains(s, "Non ho toccato niente") || !strings.Contains(s, "solo in parte") {
		t.Error(s)
	}
}
