package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// T2 (slice 215a): il margine prima dell'apertura è l'attesa massima dell'esito più il rientro.
func TestMargineAperturaUgualeAttesaPiuRientro(t *testing.T) {
	if tempoAttesaEsito+scambio.TempoAvvio != aggiorna.MargineApertura {
		t.Fatalf("attesa %v + rientro %v ≠ margine %v", tempoAttesaEsito, scambio.TempoAvvio, aggiorna.MargineApertura)
	}
}

// mercoledì 16/12/2026 alle 04:30 di Roma: negozio chiuso, ma apre alle 06:30, fra meno di 2 ore e 5 minuti.
var oraDentroIlMargine = time.Date(2026, 12, 16, 4, 30, 0, 0, clock.Roma)

// Il testo del rifiuto per il margine: quando apre, da quando si potrà rifare, la regola con l'ultimo avvio 04:25.
func rifiutoDelMargine(t *testing.T, err error, verbo string) {
	t.Helper()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
		t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
	}
	for _, s := range []string{"il negozio apre mercoledì alle 06:30, fra meno di 2 ore e 5 minuti",
		"si potrà rifare dalle 21:00 di mercoledì 16/12", "si " + verbo + " dalle 21:00 alle 04:25"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("manca %q in %q", s, err.Error())
		}
	}
}

// gestrip aggiorna all'avvio dentro il margine: rifiuto, niente toccato (né giornale né backup né richiesta).
func TestAggiornaRifiutaDentroIlMargine(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.orologio.Imposta(oraDentroIlMargine)
	_, err := p.esegui()
	rifiutoDelMargine(t, err, "aggiorna")
	if !strings.Contains(err.Error(), "adesso non si aggiorna") || !strings.HasSuffix(err.Error(), "Non ho toccato niente") {
		t.Errorf("%v", err)
	}
	if len(p.eventi) != 0 {
		t.Errorf("eventi %v", p.eventi)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.Nessuna {
		t.Errorf("giornale %v", let.Stato)
	}
}

// Al margine esatto (04:25:00) si aggiorna.
func TestAggiornaAlMargineEsatto(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.orologio.Imposta(time.Date(2026, 12, 16, 4, 25, 0, 0, clock.Roma))
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiesta(t)
		p.scambia(t, "1.5.0")
		registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
	}
	if out, err := p.esegui(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// Il backup finisce dentro il margine: «fallita con ritorno pulito», nessuna richiesta, il backup resta.
func TestAggiornaMargineDopoIlBackup(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.dopoBackup = func() { p.orologio.Imposta(oraDentroIlMargine) }
	_, err := p.esegui()
	rifiutoDelMargine(t, err, "aggiorna")
	if !strings.HasPrefix(err.Error(), "rimandato: il negozio apre fra poco, nulla cambiato") {
		t.Errorf("%v", err)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Passo != 1 {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Error("richiesta scritta")
	}
}

// gestrip torna-indietro all'avvio dentro il margine: rifiuto, giornale dell'aggiornamento intatto.
func TestTornaIndietroRifiutaDentroIlMargine(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.orologio.Imposta(oraDentroIlMargine)
	_, err := p.torna("TORNA-INDIETRO", true)
	rifiutoDelMargine(t, err, "torna indietro")
	if !strings.Contains(err.Error(), "adesso non si torna indietro") {
		t.Errorf("%v", err)
	}
	if len(p.eventi) != 0 {
		t.Errorf("eventi %v", p.eventi)
	}
	giornaleDellAggiornamento(t, p)
}

// Il backup del torna-indietro finisce dentro il margine: «fallita con ritorno pulito», nessuna richiesta.
func TestTornaIndietroMargineDopoIlBackup(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.dopoBackup = func() { p.orologio.Imposta(oraDentroIlMargine) }
	_, err := p.torna("TORNA-INDIETRO", true)
	rifiutoDelMargine(t, err, "torna indietro")
	if !strings.HasPrefix(err.Error(), "rimandato: il negozio apre fra poco, nulla cambiato") {
		t.Errorf("%v", err)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Operazione != operazioneTornaIndietro {
		t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("richiesta scritta")
	}
}

// Il negozio aperto: il rifiuto dice anche da quando si potrà rifare.
func TestAggiornaNegozioApertoDiceQuando(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.orologio.Imposta(time.Date(2026, 12, 16, 10, 0, 0, 0, clock.Roma))
	_, err := p.esegui()
	if err == nil || !strings.Contains(err.Error(), "il negozio è aperto (mercoledì 06:30–21:00)") ||
		!strings.Contains(err.Error(), "si potrà rifare dalle 21:00 di mercoledì 16/12") {
		t.Fatalf("%v", err)
	}
}

// Il testo intero della regola nel rifiuto: l'ultimo avvio (apertura meno il margine), il margine in parole e l'ora in
// cui devono finire attesa e rientro (l'apertura).
func TestTestoFinestra(t *testing.T) {
	f := aggiorna.Finestra{Motivo: "il negozio è aperto", Dalle: time.Date(2026, 12, 16, 21, 0, 0, 0, clock.Roma)}
	atteso := "il negozio è aperto; si potrà rifare dalle 21:00 di mercoledì 16/12: si aggiorna dalle 21:00 alle 04:25 " +
		"nei giorni di apertura, e nei giorni di chiusura fino a 2 ore e 5 minuti prima dell'apertura del giorno dopo " +
		"(l'attesa dell'esito e il rientro devono finire prima delle 06:30)"
	if s := testoFinestra(f, "aggiorna"); s != atteso {
		t.Fatalf("%q\natteso %q", s, atteso)
	}
}
