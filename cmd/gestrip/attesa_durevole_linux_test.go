package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// La richiesta tolta dal comando a tempo scaduto non ricompare dopo un blackout (slice 253, D-250): giornale, rimozione,
// fsync della cartella, per gestrip aggiorna e gestrip torna-indietro. È la cosa gemella della D-247 (l'aiutante).

const eventoTogli = "togli con il giornale fallita senza ritorno indietro pulito"

// fineAttesa sono gli eventi dopo l'ultima attesa.
func fineAttesa(p *provaAggiorna) []string {
	for i := len(p.eventi) - 1; i >= 0; i-- {
		if p.eventi[i] == "aspetta" {
			return p.eventi[i+1:]
		}
	}
	return p.eventi
}

// controllaFineAttesa: a tempo scaduto la rimozione, a giornale già chiuso, poi un solo fsync della cartella.
func controllaFineAttesa(t *testing.T, p *provaAggiorna) {
	t.Helper()
	if e, want := fineAttesa(p), []string{eventoTogli, "fsync di " + p.cartella}; !slices.Equal(e, want) {
		t.Errorf("dopo l'attesa %q, attesi %q", e, want)
	}
}

// comandiConAttesa sono i due comandi che aspettano l'esito dell'aiutante.
var comandiConAttesa = []struct {
	nome  string
	nuova func(t *testing.T) *provaAggiorna
	lanci func(p *provaAggiorna) error
}{
	{"aggiorna", nuovaProvaAggiorna, func(p *provaAggiorna) error { _, err := p.esegui(); return err }},
	{"torna-indietro", nuovaProvaTorna, func(p *provaAggiorna) error { _, err := p.torna("TORNA-INDIETRO", true); return err }},
}

func TestAttesaScadutaRichiestaDurevole(t *testing.T) {
	const (
		base  = "nessun esito dall'aiutante dello scambio entro 60 minuti: GestRip resta fermo finché chi ti aiuta con GestRip non controlla (gestrip giornale stato)"
		fsync = "richiesta di scambio tolta, ma la cancellazione non è resa durevole (fsync della cartella): "
	)
	fsyncRotto := func(p *provaAggiorna) {
		p.a.sincronizzaRichiesta = func(c string) error {
			p.eventi = append(p.eventi, "fsync di "+c)
			return syscall.EIO
		}
	}
	giàSparita := func(t *testing.T, p *provaAggiorna) { p.leggiRichiesta(t) }
	casi := []struct {
		nome     string
		aiutante func(t *testing.T, p *provaAggiorna)
		prepara  func(p *provaAggiorna)
		// senzaFsync: la rimozione è fallita, l'fsync non si prova (come nella D-247).
		senzaFsync bool
		messaggio  string
	}{
		{nome: "richiesta presente", messaggio: base},
		{nome: "richiesta già sparita", aiutante: giàSparita, messaggio: base},
		{nome: "rimozione fallita", prepara: func(p *provaAggiorna) {
			p.a.togliRichiesta = func(f string) error {
				p.eventi = append(p.eventi, "togli con il giornale "+giornale.Leggi(p.dati).Stato.String())
				return &fs.PathError{Op: "remove", Path: "richiesta.json", Err: syscall.EACCES}
			}
		}, senzaFsync: true, messaggio: base + " (inoltre: remove richiesta.json: permission denied)"},
		{nome: "fsync fallito", prepara: fsyncRotto, messaggio: base + " (inoltre: " + fsync + "input/output error)"},
		{nome: "richiesta già sparita e fsync fallito", aiutante: giàSparita, prepara: fsyncRotto,
			messaggio: base + " (inoltre: " + fsync + "input/output error)"},
	}
	for _, cmd := range comandiConAttesa {
		for _, c := range casi {
			t.Run(cmd.nome+"/"+c.nome, func(t *testing.T) {
				p := cmd.nuova(t)
				p.aiutante = c.aiutante
				if c.prepara != nil {
					c.prepara(p)
				}
				// Lo stato della cartella al momento dell'fsync: la richiesta deve essere già tolta.
				sincronizza := p.a.sincronizzaRichiesta
				p.a.sincronizzaRichiesta = func(cartella string) error {
					if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, fs.ErrNotExist) {
						t.Errorf("fsync con la richiesta ancora presente: %v", err)
					}
					return sincronizza(cartella)
				}
				err := cmd.lanci(p)
				if codiceAggiorna(err) != uscitaFermo || err.Error() != c.messaggio {
					t.Errorf("codice %d, messaggio:\n%v\natteso:\n%s", codiceAggiorna(err), err, c.messaggio)
				}
				if c.senzaFsync {
					if e := fineAttesa(p); !slices.Equal(e, []string{eventoTogli}) {
						t.Errorf("dopo l'attesa %q, attesa solo la rimozione", e)
					}
				} else {
					controllaFineAttesa(t, p)
				}
				if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaSenzaRitorno {
					t.Errorf("giornale %v", let.Stato)
				}
			})
		}
	}
}

// Se non si scrive nemmeno il giornale la richiesta si toglie e si sincronizza lo stesso, e il messaggio porta i due errori.
func TestAttesaScadutaGiornaleEFsyncFalliti(t *testing.T) {
	for _, cmd := range comandiConAttesa {
		t.Run(cmd.nome, func(t *testing.T) {
			p := cmd.nuova(t)
			t.Cleanup(func() { _ = os.Chmod(p.dati, 0o700) })
			p.aiutante = func(t *testing.T, p *provaAggiorna) {
				if err := os.Chmod(p.dati, 0o500); err != nil {
					t.Fatal(err)
				}
			}
			p.a.sincronizzaRichiesta = func(string) error { return fmt.Errorf("fsync di prova: %w", syscall.EIO) }
			err := cmd.lanci(p)
			if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), "permission denied") ||
				!strings.Contains(err.Error(), "non è resa durevole (fsync della cartella): fsync di prova") {
				t.Errorf("codice %d, errore %v", codiceAggiorna(err), err)
			}
			if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("richiesta rimasta: %v", err)
			}
		})
	}
}

// Con l'esito in tempo o l'attesa interrotta (SIGTERM) il comando non tocca la richiesta e non sincronizza, come prima.
func TestAttesaNonScadutaNienteFsync(t *testing.T) {
	for _, cmd := range comandiConAttesa {
		for _, interrotta := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/interrotta %v", cmd.nome, interrotta), func(t *testing.T) {
				p := cmd.nuova(t)
				if interrotta {
					p.a.aspetta = func(context.Context, time.Duration) bool { return false }
				} else {
					p.aiutante = func(t *testing.T, p *provaAggiorna) {
						r := p.leggiRichiesta(t)
						registraEsito(t, p.fileStato, aggiorna.EsitoFallitoPrima, r.Id, "prova")
					}
				}
				err := cmd.lanci(p)
				if err == nil {
					t.Fatal("nessun errore")
				}
				if let := giornale.Leggi(p.dati); interrotta && (codiceAggiorna(err) != uscitaFermo || let.Stato != giornale.Interrotta) {
					t.Errorf("attesa interrotta: codice %d, giornale %v", codiceAggiorna(err), let.Stato)
				}
				for _, e := range p.eventi {
					if strings.HasPrefix(e, "togli") || strings.HasPrefix(e, "fsync") {
						t.Errorf("evento %q senza attesa scaduta", e)
					}
				}
			})
		}
	}
}

// Nel programma l'aggancio è l'fsync vero della cartella (sincronizzaCartella), non un finto.
func TestSincronizzaRichiestaVera(t *testing.T) {
	f := ambienteVeroAggiorna("x").sincronizzaRichiesta
	if f == nil || reflect.ValueOf(f).Pointer() != reflect.ValueOf(sincronizzaCartella).Pointer() {
		t.Fatal("ambienteVeroAggiorna non usa sincronizzaCartella")
	}
}
