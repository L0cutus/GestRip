//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Una versione ritirata non ancora svuotata (slice 244, D-244, voce 61) è un pacchetto intero e buono: aggiorna la
// rifiuta comunque la si scriva, prima della verifica, ma solo dentro la cartella dei download.

// provaRitirata è una prova di aggiorna con la cartella dei download e le verifiche del pacchetto contate.
type provaRitirata struct {
	*provaAggiorna
	cart      string
	verifiche int
}

func nuovaProvaRitirata(t *testing.T) *provaRitirata {
	t.Helper()
	p := &provaRitirata{provaAggiorna: nuovaProvaAggiorna(t)}
	p.cart = cartellaDownload(p.dati)
	if err := os.Mkdir(p.cart, 0o700); err != nil {
		t.Fatal(err)
	}
	vera := p.a.verifica
	p.a.verifica = func(c, corrente string) (pacchetto.Risultato, error) {
		p.verifiche++
		return vera(c, corrente)
	}
	return p
}

// sposta mette il pacchetto in dest e lo rende la sorgente di aggiorna.
func (p *provaRitirata) sposta(t *testing.T, dest string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(p.pacchetto, dest); err != nil {
		t.Fatal(err)
	}
	p.pacchetto = dest
}

// collega crea un collegamento simbolico a dest fuori dai download e ne dà il percorso.
func collega(t *testing.T, dest string) string {
	t.Helper()
	l := filepath.Join(t.TempDir(), "collegamento")
	if err := os.Symlink(dest, l); err != nil {
		t.Fatal(err)
	}
	return l
}

// rifiutata lancia aggiorna e controlla che si fermi senza giornale, backup né richiesta; ne dà l'errore.
func (p *provaRitirata) rifiutata(t *testing.T) error {
	t.Helper()
	prima := giornale.Leggi(p.dati)
	out, err := p.esegui()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
		t.Fatalf("errore %v\n%s", err, out)
	}
	if dopo := giornale.Leggi(p.dati); len(p.eventi) != 0 || dopo.Stato != prima.Stato {
		t.Errorf("toccato qualcosa: %v, giornale %v → %v", p.eventi, prima.Stato, dopo.Stato)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !os.IsNotExist(err) {
		t.Errorf("richiesta all'aiutante: %v", err)
	}
	return err
}

// lucchettoLibero controlla che il lucchetto dei download sia stato rilasciato.
func (p *provaRitirata) lucchettoLibero(t *testing.T) {
	t.Helper()
	l, err := aggiornamenti.BloccaCartella(p.cart)
	if err != nil {
		t.Fatalf("lucchetto non rilasciato: %v", err)
	}
	_ = l.Close()
}

// La cartella dei dati raggiunta da un collegamento: il confronto vale sui percorsi risolti di tutte e due le parti.
func TestBloccaSeDownloadDatiCollegati(t *testing.T) {
	p := nuovaProvaRitirata(t)
	p.sposta(t, filepath.Join(p.cart, ".ritirata-1.5.0"))
	l, ritirata, err := bloccaSeDownload(p.pacchetto, cartellaDownload(collega(t, p.dati)))
	if err != nil || l == nil || !ritirata {
		t.Fatalf("lucchetto %v, ritirata %v, errore %v", l != nil, ritirata, err)
	}
	_ = l.Close()
}

func TestAggiornaVersioneRitirata(t *testing.T) {
	const segno = ".ritirata-1.5.0"
	for _, c := range []struct {
		nome, dove string // dove sta il pacchetto nella cartella dei download
		// scritto è il percorso dato ad aggiorna
		scritto func(t *testing.T, p *provaRitirata) string
	}{
		{"assoluto", segno, func(_ *testing.T, p *provaRitirata) string { return p.pacchetto }},
		{"barra finale", segno, func(_ *testing.T, p *provaRitirata) string { return p.pacchetto + "/" }},
		{"relativo", segno, func(t *testing.T, p *provaRitirata) string {
			t.Chdir(p.dati)
			return "aggiornamenti/" + segno
		}},
		{"da dentro, con il punto", segno, func(t *testing.T, p *provaRitirata) string {
			t.Chdir(p.pacchetto)
			return "."
		}},
		{"con due punti", segno, func(_ *testing.T, p *provaRitirata) string {
			return p.cart + "/scaricamento/../" + segno + "/bin/.."
		}},
		{"collegamento alla versione", segno, func(t *testing.T, p *provaRitirata) string { return collega(t, p.pacchetto) }},
		{"collegamento ai download", segno, func(t *testing.T, p *provaRitirata) string {
			return filepath.Join(collega(t, p.cart), segno)
		}},
		{"sottocartella", segno + "/dentro", func(_ *testing.T, p *provaRitirata) string { return p.pacchetto }},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRitirata(t)
			p.sposta(t, filepath.Join(p.cart, c.dove))
			p.pacchetto = c.scritto(t, p)
			assoluto, err := filepath.Abs(p.pacchetto)
			if err != nil {
				t.Fatal(err)
			}
			err = p.rifiutata(t)
			if want := "la versione in " + assoluto + " è stata ritirata e non si installa. Aspetta il prossimo " +
				"aggiornamento. Non ho toccato niente"; err.Error() != want {
				t.Errorf("errore %q, atteso %q", err, want)
			}
			if p.verifiche != 0 {
				t.Errorf("pacchetto verificato %d volte", p.verifiche)
			}
			p.lucchettoLibero(t)
		})
	}
}

// Con il lucchetto occupato vale il messaggio del lucchetto, anche per una versione ritirata.
func TestAggiornaRitirataLucchettoOccupato(t *testing.T) {
	p := nuovaProvaRitirata(t)
	p.sposta(t, filepath.Join(p.cart, ".ritirata-1.5.0"))
	l, err := aggiornamenti.BloccaCartella(p.cart)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	if err := p.rifiutata(t); !strings.Contains(err.Error(), "è in uso") || strings.Contains(err.Error(), "ritirata") {
		t.Errorf("errore %v", err)
	}
	if p.verifiche != 0 {
		t.Errorf("pacchetto verificato %d volte", p.verifiche)
	}
}

// Un percorso che non si risolve, anche con il nome di una ritirata, e un collegamento a una versione non ritirata danno
// l'errore della verifica del pacchetto, mai «ritirata».
func TestAggiornaNonRitirataErroreDellaVerifica(t *testing.T) {
	for _, c := range []struct {
		nome    string
		scritto func(t *testing.T, manca string) string
	}{
		{"cartella assente", func(_ *testing.T, manca string) string { return manca }},
		{"collegamento rotto", collega},
		{"collegamento a una non ritirata", func(t *testing.T, manca string) string {
			buona := filepath.Join(filepath.Dir(manca), "1.5.0")
			if err := os.Mkdir(buona, 0o700); err != nil {
				t.Fatal(err)
			}
			return collega(t, buona)
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRitirata(t)
			p.pacchetto = c.scritto(t, filepath.Join(p.cart, ".ritirata-1.5.0"))
			_, attesa := p.a.verifica(p.pacchetto, "1.4.0")
			if attesa == nil {
				t.Fatal("la verifica accetta il percorso")
			}
			p.verifiche = 0
			if err := p.rifiutata(t); err.Error() != attesa.Error() || strings.Contains(err.Error(), "è stata ritirata") {
				t.Errorf("errore %q, atteso %q", err, attesa)
			}
			if p.verifiche != 1 {
				t.Errorf("pacchetto verificato %d volte su 1", p.verifiche)
			}
			p.lucchettoLibero(t)
		})
	}
}

// Quello che si installava si installa: un pacchetto buono altrove, anche con il nome di una ritirata, e uno non
// ritirato nei download, anche con una ritirata accanto.
func TestAggiornaNonRitirataSiInstalla(t *testing.T) {
	for _, c := range []struct {
		nome string
		dove func(t *testing.T, p *provaRitirata) string
	}{
		{"altrove con il nome di una ritirata", func(t *testing.T, _ *provaRitirata) string {
			return filepath.Join(t.TempDir(), ".ritirata-1.5.0")
		}},
		{"nei download", func(t *testing.T, p *provaRitirata) string {
			if err := os.Mkdir(filepath.Join(p.cart, ".ritirata-1.4.9"), 0o700); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(p.cart, "1.5.0")
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRitirata(t)
			p.sposta(t, c.dove(t, p))
			p.aiutante = func(t *testing.T, a *provaAggiorna) {
				if r := a.leggiRichiesta(t); r.Sorgente != p.pacchetto {
					t.Errorf("sorgente %q, attesa %q", r.Sorgente, p.pacchetto)
				}
				a.scambia(t, "1.5.0")
				registraEsito(t, a.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
			}
			if out, err := p.esegui(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			p.lucchettoLibero(t)
		})
	}
}
