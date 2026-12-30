//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Il file di configurazione del PC che manca in negozio (slice 292, D-298, voce 64).

const fraseConfigurazione = "Il file con le impostazioni di questo computer non è al suo posto."

// delNegozio è serve come lo lancia gestrip.service, senza -senza-volume-cifrato, con il file di configurazione che manca.
func delNegozio(t *testing.T) (o opzioniServe, dir string) {
	t.Helper()
	dir = t.TempDir()
	return opzioniServe{DB: filepath.Join(dir, "gestrip.db"), radiceSistema: sistemaSintetico(t, dir, true), avvisi: io.Discard,
		Config: filepath.Join(t.TempDir(), "apparecchio.conf"), fileStatoScambio: filepath.Join(t.TempDir(), "stato.json")}, dir
}

// La pagina, niente database nuovo, niente toccato, lucchetto di serve libero; l'aggiornamento non la scambia per una versione sana. Con il
// file rimesso la pagina si chiude e GestRip parte. Lo stesso su un negozio che ha già lavorato.
func TestConfigurazioneMancantePagina(t *testing.T) {
	for _, lavorato := range []bool{false, true} {
		o, dir := delNegozio(t)
		if lavorato {
			con := o
			con.Config = configurazione(t, "")
			must(t, avviaServe(t, con))
		}
		prima := impronta(t, dir)
		b := blocca(t, o)
		b.guarda(t)
		b.guarda(t)
		codice, corpo := richiesta(t, "GET", b.interna+"/")
		if codice != http.StatusServiceUnavailable || !strings.Contains(corpo, fraseConfigurazione) ||
			!strings.Contains(corpo, "Per chi interviene: manca "+o.Config+": "+strings.ReplaceAll(apparecchio.ComeRimetterlo, "'", "&#39;")+"</small>") {
			t.Errorf("%d\n%s", codice, corpo)
		}
		if codice, corpo := richiesta(t, "GET", b.interna+"/healthz"); codice != http.StatusServiceUnavailable || corpo != "unavailable" {
			t.Errorf("salute: %d %q", codice, corpo)
		}
		if codice, corpo := richiesta(t, "GET", b.pubblica+"/r/TOKEN"); codice != 503 || !strings.Contains(corpo, "in manutenzione") ||
			strings.Contains(corpo, o.Config) {
			t.Errorf("clienti: %d %q", codice, corpo)
		}
		if dopo := impronta(t, dir); dopo != prima {
			t.Errorf("la pagina ha toccato i dati:\n%s\nprima:\n%s", dopo, prima)
		}
		if lavorato { // altrimenti il lucchetto non c'è ancora, e la pagina non lo crea (l'impronta qui sopra)
			l, err := giornale.EscludiServe(dir)
			if err != nil {
				t.Fatalf("la pagina tiene il lucchetto di serve: %v", err)
			}
			must(t, l.Rilascia())
		}
		must(t, os.WriteFile(o.Config, nil, 0o600))
		b.siAccorge(t)
		if s := b.avvisi.String(); righeCon(s, "GestRip non parte: il file con le impostazioni di questo computer") != 1 || !strings.Contains(s, o.Config) {
			t.Errorf("registro:\n%s", s)
		}
		if err := avviaServe(t, o); err != nil {
			t.Errorf("con il file rimesso: %v", err)
		}
	}
}

// Anche un cambio dello stato dell'aiutante chiude la pagina, con il file che manca ancora: può esserci un'altra pagina da mostrare.
func TestConfigurazioneMancanteStatoCambiato(t *testing.T) {
	o, _ := delNegozio(t)
	b := blocca(t, o)
	b.guarda(t)
	must(t, os.WriteFile(o.fileStatoScambio, []byte("{}"), 0o600))
	b.siAccorge(t)
}

// Dove il file può mancare: sviluppo, banco e demo, che passano -senza-volume-cifrato, e chi non chiede nessun file.
func TestConfigurazioneMancanteDoveSiPuò(t *testing.T) {
	o, _ := delNegozio(t)
	o.SenzaVolumeCifrato = true
	if err := avviaServe(t, o); err != nil {
		t.Errorf("con -senza-volume-cifrato: %v", err)
	}
	o, _ = delNegozio(t)
	o.Config = ""
	if err := avviaServe(t, o); err != nil {
		t.Errorf("con -config vuoto: %v", err)
	}
}

// Il giornale fermo vince: la sua pagina, non questa.
func TestConfigurazioneMancanteDopoIlGiornale(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	o, _ := delNegozio(t)
	o.DB, o.radiceSistema, o.versione, o.fileStatoScambio, o.ripresa = p.db, sistemaSintetico(t, p.dati, true), "1.5.0", p.stato, p.l
	must(t, os.WriteFile(filepath.Join(p.dati, giornale.NomeGiornale), []byte("rovinato"), 0o600))
	if _, corpo := richiesta(t, "GET", blocca(t, o).interna+"/"); strings.Contains(corpo, fraseConfigurazione) || !strings.Contains(corpo, "segna gli aggiornamenti è rovinato") {
		t.Errorf("pagina:\n%s", corpo)
	}
}

// Un aggiornamento interrotto che l'aiutante ha già finito si chiude anche senza il file: il giornale viene prima, e il controllo del
// database che lo chiude lo legge soltanto. L'avvio dopo resta su questa pagina, e il database non lo apre più.
func TestConfigurazioneMancanteDopoUnaRipresa(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idRipresa, Da: "1.4.0", A: "1.5.0", Messaggio: aggiorna.InizioProvaRipresa + "x"})
	o, _ := delNegozio(t)
	o.DB, o.radiceSistema, o.versione, o.fileStatoScambio, o.ripresa = p.db, sistemaSintetico(t, p.dati, true), "1.5.0", p.stato, p.l
	controlli := 0
	p.l.integro = func(context.Context, string) error { controlli++; return nil }
	blocca(t, o).esce(t, errFermoCambiato) // la chiusura cambia il giornale: si riparte al primo sguardo
	if s := giornale.Leggi(p.dati).Stato; s != giornale.Riuscita || controlli != 1 {
		t.Fatalf("giornale %v, controlli %d", s, controlli)
	}
	if _, corpo := richiesta(t, "GET", blocca(t, o).interna+"/"); !strings.Contains(corpo, fraseConfigurazione) || controlli != 1 {
		t.Errorf("controlli %d, pagina:\n%s", controlli, corpo)
	}
}

// Mentre l'aiutante aspetta questa versione si esce con un errore, che lui conta; se non aspetta, la pagina.
func TestConfigurazioneMancanteSottoLAiutante(t *testing.T) {
	for _, lavora := range []bool{true, false} {
		p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
		l, err := giornale.Prendi(p.dati)
		must(t, err)
		la, err := giornale.PrendiAggiornamento(p.dati)
		must(t, err)
		t.Cleanup(func() { must(t, errors.Join(la.Rilascia(), l.Rilascia())) })
		conAiutante(t, risponde(lavora, nil))
		o, _ := delNegozio(t)
		o.DB, o.radiceSistema, o.versione, o.fileStatoScambio, o.ripresa = p.db, sistemaSintetico(t, p.dati, true), "1.5.0", p.stato, p.l
		if lavora {
			if _, err := esceSenzaPagina(t, o); !errors.Is(err, apparecchio.ErrFileMancante) {
				t.Errorf("%v", err)
			}
		} else if _, corpo := richiesta(t, "GET", blocca(t, o).interna+"/"); !strings.Contains(corpo, fraseConfigurazione) {
			t.Errorf("senza la frase:\n%s", corpo)
		}
	}
}

// La demo senza il suo file resta ferma per il segno del negozio finto, e senza pagina: è pubblica.
func TestConfigurazioneMancanteDemo(t *testing.T) {
	p, o, _ := corrente(t)
	d, err := db.Apri(p.db)
	must(t, err)
	_, err = d.Scrittura.Exec(fmt.Sprintf(`PRAGMA application_id = %d`, db.SegnoNegozioFinto))
	must(t, errors.Join(err, d.Chiudi()))
	o.Config = filepath.Join(t.TempDir(), "apparecchio.conf")
	if _, err := esceSenzaPagina(t, o); err == nil || !strings.Contains(err.Error(), "è un negozio finto") {
		t.Errorf("%v", err)
	}
}
