//go:build linux

package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// Voce 87 (slice 285, D-287): la 1.4.0 lanciata a mano passa i controlli e si ferma (qui su una FIFO al posto di
// mountinfo, letto fra i controlli e db.Apri); intanto l'aggiornamento finisce, current è la 1.5.0; poi si sveglia.
// Oppure l'operazione è cominciata e si è interrotta: current è ancora la 1.4.0, ma il giornale adesso la ferma.
func TestServeSospesoDuranteUnAggiornamento(t *testing.T) {
	t.Run("aggiornamento finito", func(t *testing.T) {
		serveSospeso(t, "1.5.0", func(t *testing.T, p *provaRipresa) {
			must(t, os.MkdirAll(filepath.Join(p.l.radice, "releases", "1.5.0"), 0o700))
			must(t, aggiorna.Scambia(p.l.radice, "1.5.0"))
			s, err := sql.Open("sqlite", p.db)
			must(t, err)
			_, err = s.Exec(`CREATE TABLE della_1_5_0 (x TEXT)`) // il database migrato: la 1.4.0 non la conosce
			must(t, errors.Join(err, s.Close()))
		})
	})
	t.Run("operazione interrotta", func(t *testing.T) {
		serveSospeso(t, "", func(t *testing.T, p *provaRipresa) {
			l, err := giornale.Prendi(p.dati)
			must(t, err)
			_, err = giornale.IniziaConId(l, p.o, operazioneAggiornamento, "1.4.0", "1.5.0", idRipresa, passiAggiornamento)
			must(t, errors.Join(err, l.Rilascia()))
		})
	})
}

// serveSospeso: intanto succede mentre serve è sospeso; al risveglio non deve partire, e l'errore deve dire motivo.
func serveSospeso(t *testing.T, motivo string, intanto func(*testing.T, *provaRipresa)) {
	t.Helper()
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	must(t, os.Remove(p.db))
	must(t, os.Remove(filepath.Join(p.dati, "giornale.json"))) // nessuna operazione: un giorno normale
	d, err := db.Apri(p.db)
	must(t, err)
	_, err = d.Migra(context.Background(), clock.Sistema{})
	must(t, err)
	must(t, d.Chiudi())

	radice := sistemaSintetico(t, p.dati, true)
	fifo := filepath.Join(radice, "proc/self/mountinfo")
	testo, err := os.ReadFile(fifo)
	must(t, err)
	must(t, os.Remove(fifo))
	must(t, unix.Mkfifo(fifo, 0o600))

	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	pronto, finito := make(chan struct{}), make(chan error, 1)
	go func() {
		finito <- serve(ctx, opzioniServe{DB: p.db, radiceSistema: radice, avvisi: io.Discard, versione: "1.4.0", fileStatoScambio: p.stato,
			ripresa: p.l, Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", SenzaLavoriAutomatici: true},
			func(net.Addr, net.Addr) { close(pronto) })
	}()
	// Si apre in scrittura solo quando serve è fermo a leggerla: ha già passato giornale e versione.
	var w *os.File
	for fine := time.Now().Add(30 * time.Second); w == nil; time.Sleep(5 * time.Millisecond) {
		if w, err = os.OpenFile(fifo, os.O_WRONLY|unix.O_NONBLOCK, 0); err != nil { // nessuno la legge ancora
			w = nil
		}
		select {
		case err := <-finito:
			t.Fatalf("serve finito prima di leggerla: %v", err)
		default:
		}
		if time.Now().After(fine) {
			t.Fatalf("serve non la legge: %v", err)
		}
	}

	intanto(t, p)

	_, err = w.Write(testo)
	must(t, err)
	must(t, w.Close())
	select {
	case <-pronto:
		c, _ := aggiorna.Corrente(p.l.radice)
		t.Errorf("la 1.4.0 è partita, in uso c'è la %s", c)
		ferma()
		t.Log(<-finito)
	case err := <-finito:
		if err == nil || !strings.Contains(err.Error(), motivo) {
			t.Errorf("non parte, ma per altro: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("né partita né rifiutata")
	}
}

// inventario: OPS-15
// Con l'aiutante al lavoro serve non parte e non crea il database; da acceso tiene il lucchetto, e lo lascia quando si ferma.
func TestServeTieneIlSuoLucchetto(t *testing.T) {
	dati := t.TempDir()
	percorso := filepath.Join(dati, "gestrip.db")
	o := opzioniServe{DB: percorso, radiceSistema: sistemaSintetico(t, dati, true), avvisi: io.Discard, Interna: "127.0.0.1:0",
		Pubblica: "127.0.0.1:0", SenzaLavoriAutomatici: true}
	if l, err := tieniIlDatabase(filepath.Join(dati, "manca")); err == nil { // la cartella può tornare prima di db.Apri
		t.Errorf("cartella dei dati che manca: avanti senza lucchetto (%v)", l)
	}
	must(t, giornale.PreparaLucchettoServe(dati))
	ex, err := giornale.EscludiServe(dati)
	must(t, err)
	breve, basta := context.WithTimeout(context.Background(), 5*time.Second) // se parte, la prova non resta appesa
	defer basta()
	if err := serve(breve, o, func(net.Addr, net.Addr) { basta() }); !errors.Is(err, errAiutanteAlLavoro) {
		t.Fatalf("con l'aiutante al lavoro: %v", err)
	}
	if _, err := os.Lstat(percorso); !os.IsNotExist(err) {
		t.Errorf("database aperto: %v", err)
	}
	must(t, ex.Rilascia())

	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	pronto, finito := make(chan struct{}), make(chan error, 1)
	go func() { finito <- serve(ctx, o, func(net.Addr, net.Addr) { close(pronto) }) }()
	select {
	case <-pronto:
	case err := <-finito:
		t.Fatalf("non parte: %v", err)
	}
	if _, err := giornale.EscludiServe(dati); !errors.Is(err, giornale.ErrOccupato) {
		t.Errorf("serve acceso senza lucchetto: %v", err)
	}
	ferma()
	must(t, <-finito)
	ex, err = giornale.EscludiServe(dati)
	must(t, err)
	must(t, ex.Rilascia())
}

// Il rifiuto per un altro serve è passeggero: la prenotazione torna con il motivo, e la notte dopo l'operazione si fa davvero.
func TestNotteConUnAltroServe(t *testing.T) {
	const motivo = aggiorna.MotivoAltroServe + ". Spegni e riaccendi il computer: la prossima notte riprovo"
	rimessa := func(t *testing.T, p *provaAggiorna, prima prenotazione.Prenotazione, file, out string, err error) {
		t.Helper()
		if err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
			t.Fatalf("%v\n%s", err, out)
		}
		q, c, errL := prenotazione.Leggi(file)
		if errL != nil || !c || q.UltimoTentativo == nil || q.UltimoTentativo.Motivo != motivo || q.Decaduta != nil {
			t.Fatalf("prenotazione %+v %v %v", q, c, errL)
		}
		q.UltimoTentativo = nil
		if q != prima {
			t.Errorf("rimessa diversa: %+v, era %+v", q, prima)
		}
		if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno {
			t.Errorf("giornale %v", let.Stato)
		}
	}
	t.Run("aggiornamento", func(t *testing.T) {
		p := nuovaProvaNotte(t)
		prima, _ := p.leggiPrenotazione(t)
		p.aiutante = func(t *testing.T, pa *provaAggiorna) {
			registraEsito(t, pa.fileStato, aggiorna.EsitoFallitoPrima, pa.leggiRichiesta(t).Id, aggiorna.MotivoAltroServe)
		}
		unaNotte := func(cifra string) { // un'altra notte, un'altra richiesta
			p.aiutanteFatto = false
			p.a.nuovoId = func() (string, error) { return strings.Repeat(cifra, 32), nil }
		}
		for _, cifra := range []string{"1", "2"} {
			unaNotte(cifra)
			out, err := p.notte()
			rimessa(t, p.provaAggiorna, prima, p.file, out, err)
		}
		p.aiutante = func(t *testing.T, pa *provaAggiorna) {
			id := pa.leggiRichiesta(t).Id
			pa.scambia(t, "1.5.0")
			registraEsito(t, pa.fileStato, aggiorna.EsitoRiuscito, id, "riuscito")
		}
		unaNotte("3")
		if out, err := p.notte(); err != nil {
			t.Fatalf("la notte dopo: %v\n%s", err, out)
		}
		if _, c := p.leggiPrenotazione(t); c {
			t.Error("prenotazione rimasta dopo l'aggiornamento riuscito")
		}
	})
	t.Run("ritorno", func(t *testing.T) {
		p := nuovaProvaRitorno(t)
		p.aiutante = func(t *testing.T, pa *provaAggiorna) {
			must(t, aggiorna.RegistraScambio(pa.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idTorna, Da: "1.5.0", A: "1.4.0",
				Riferimento: idAggiorna, Quando: oraChiusa, Messaggio: aggiorna.MotivoAltroServe}))
		}
		out, err := p.notte()
		rimessa(t, p.provaAggiorna, ritornoPrenotato(), p.file, out, err)
	})
	t.Run("un'altra prenotazione nel frattempo", func(t *testing.T) {
		p := nuovaProvaNotte(t)
		altra, _ := p.leggiPrenotazione(t)
		altra.Utente = "altro@example.com"
		p.aiutante = func(t *testing.T, pa *provaAggiorna) {
			must(t, prenotazione.Scrivi(p.file, altra))
			registraEsito(t, pa.fileStato, aggiorna.EsitoFallitoPrima, idAggiorna, aggiorna.MotivoAltroServe)
		}
		if _, err := p.notte(); err == nil || !strings.Contains(err.Error(), "forse non è stata rimessa") {
			t.Fatal(err)
		}
		if q, _ := p.leggiPrenotazione(t); q != altra {
			t.Errorf("prenotazione coperta: %+v", q)
		}
	})
}
