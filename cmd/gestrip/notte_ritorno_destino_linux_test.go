package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// Secondo giro della 215b: il ritorno offerto anche senza il controllo degli aggiornamenti, i rifiuti notturni divisi
// fra passeggeri (resta) e strutturali (decade), la versione di prima che dice un'altra versione, i tempi legati a
// quello che notte usa davvero, il testo di «niente da fare» per tutte e due le operazioni.

// restaConIlMotivo: la prenotazione resta valida con il motivo, niente toccato, uscita 1.
func restaConIlMotivo(t *testing.T, p *provaRitorno, dice string) {
	t.Helper()
	prima := giornale.Leggi(p.dati)
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), dice) {
		t.Fatalf("%v (codice %d)\n%s", err, codiceAggiorna(err), out)
	}
	if len(p.eventi) != 0 {
		t.Fatalf("toccato qualcosa: %v", p.eventi)
	}
	pr, presente := p.leggiPrenotazione(t)
	if !presente || !pr.Attiva() || pr.UltimoTentativo == nil || !strings.Contains(pr.UltimoTentativo.Motivo, dice) {
		t.Fatalf("prenotazione %+v %+v", pr, pr.UltimoTentativo)
	}
	if dopo := giornale.Leggi(p.dati); dopo.Stato != prima.Stato || dopo.Reg.Id != prima.Reg.Id {
		t.Errorf("giornale toccato: %v %+v", dopo.Stato, dopo.Reg)
	}
	if !strings.Contains(out, "Ritorno prenotato non partito stanotte") {
		t.Errorf("uscita:\n%s", out)
	}
}

// decaduto: la prenotazione resta solo come decaduta con il motivo, niente toccato, uscita 1.
func decaduto(t *testing.T, p *provaRitorno, dice string) {
	t.Helper()
	prima := giornale.Leggi(p.dati)
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), dice) {
		t.Fatalf("%v\n%s", err, out)
	}
	if dopo := giornale.Leggi(p.dati); len(p.eventi) != 0 || dopo.Stato != prima.Stato || dopo.Reg.Id != prima.Reg.Id {
		t.Fatalf("toccato qualcosa: %v, giornale %v → %v", p.eventi, prima.Stato, dopo.Stato)
	}
	pr, presente := p.leggiPrenotazione(t)
	if !presente || pr.Attiva() || !strings.Contains(pr.Decaduta.Motivo, dice) || strings.Contains(pr.Decaduta.Motivo, ": riprova") {
		t.Fatalf("prenotazione %+v %+v", pr, pr.Decaduta)
	}
	if !strings.Contains(out, "La prenotazione del ritorno è decaduta") {
		t.Errorf("uscita:\n%s", out)
	}
}

// senzaPermessi toglie i permessi a f (e li rimette alla fine); da root i permessi non contano: salta.
func senzaPermessi(t *testing.T, f string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	fi, err := os.Lstat(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f, fi.Mode().Perm()) })
}

// conRiprova: l'aggiornamento da disfare dietro un torna-indietro «fallita con ritorno pulito» (con lo storico del
// giornale); dà il file dello storico dell'aggiornamento.
func conRiprova(t *testing.T, p *provaRitorno) string {
	t.Helper()
	idsDiversi(p.provaAggiorna)
	tentativoPulito(t, p.provaAggiorna, "fallito-prima")
	p.eventi = nil
	storici, err := filepath.Glob(filepath.Join(p.dati, "giornale-storico-*.json"))
	if err != nil || len(storici) == 0 {
		t.Fatalf("storico: %v %v", storici, err)
	}
	return storici[0]
}

// Rifiuti passeggeri (letture che non riescono per permessi o I/O): la prenotazione resta.
func TestNotteRitornoLettureNonRiuscite(t *testing.T) {
	copia := func(p *provaRitorno) string {
		return filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase)
	}
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaRitorno)
		dice    string
	}{
		{"stato dell'aiutante senza permessi", func(t *testing.T, p *provaRitorno) { senzaPermessi(t, p.fileStato) },
			"file di stato dell'aiutante"},
		{"copia di prima che non si apre", func(t *testing.T, p *provaRitorno) { senzaPermessi(t, copia(p)) },
			"adesso non si legge"},
		{"cartella della copia senza permessi", func(t *testing.T, p *provaRitorno) {
			senzaPermessi(t, filepath.Dir(copia(p)))
		}, "adesso non si legge"},
		{"storico senza permessi", func(t *testing.T, p *provaRitorno) { senzaPermessi(t, conRiprova(t, p)) },
			"storico del giornale"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRitorno(t)
			c.prepara(t, p)
			restaConIlMotivo(t, p, c.dice)
		})
	}
}

// Rifiuti strutturali: la prenotazione decade.
func TestNotteRitornoDecadeAncora(t *testing.T) {
	copia := func(p *provaRitorno) string {
		return filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase)
	}
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaRitorno)
		dice    string
	}{
		{"-wal accanto alla copia", func(t *testing.T, p *provaRitorno) {
			if err := os.WriteFile(copia(p)+"-wal", nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "accanto alla copia"},
		{"permessi della copia", func(t *testing.T, p *provaRitorno) {
			if err := os.Chmod(copia(p), 0o640); err != nil {
				t.Fatal(err)
			}
		}, "non va"},
		{"rientro della 214b", func(t *testing.T, p *provaRitorno) {
			if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRientrato, Id: idTorna,
				Da: "1.5.0", A: "1.4.0", Quando: oraChiusa, Riferimento: idAggiorna}); err != nil {
				t.Fatal(err)
			}
		}, "già tornato"},
		{"stato dell'aiutante rotto", func(t *testing.T, p *provaRitorno) {
			if err := os.WriteFile(p.fileStato, []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "file di stato dell'aiutante"},
		{"storico rotto", func(t *testing.T, p *provaRitorno) {
			if err := os.WriteFile(conRiprova(t, p), []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "storico del giornale non si legge"},
		// Terzo giro: un programma che non può rispondere bene la notte dopo fa decadere.
		{"versione di prima non eseguibile", func(t *testing.T, p *provaRitorno) {
			if err := os.Chmod(scambio.BinarioDi(p.radice, "1.4.0"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, "non si può lanciare"},
		{"versione di prima che esce con un errore", func(t *testing.T, p *provaRitorno) {
			scriviProgramma(t, p, "#!/bin/sh\nexit 3\n")
		}, "non si può lanciare"},
		{"versione di prima che non è un programma", func(t *testing.T, p *provaRitorno) {
			scriviProgramma(t, p, "non sono un programma\n")
		}, "non si può lanciare"},
		{"versione di prima con un'uscita strana", func(t *testing.T, p *provaRitorno) {
			scriviProgramma(t, p, "#!/bin/sh\necho 1.4.0\necho 'ciao mondo'\n")
		}, "non si può lanciare"},
		{"versione di prima che dice un'altra versione", func(t *testing.T, p *provaRitorno) {
			corpo := "#!/bin/sh\necho 1.4.1\necho 'sa: torna-indietro-1'\necho 'sa: torna-indietro-2'\n"
			if err := os.WriteFile(scambio.BinarioDi(p.radice, "1.4.0"), []byte(corpo), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "un'altra versione"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRitorno(t)
			c.prepara(t, p)
			decaduto(t, p, c.dice)
		})
	}
}

// La copia che cambia durante il controllo è un rifiuto strutturale e il testo non dice «riprova»; così anche
// l'ultima operazione del giornale cambiata sotto i lucchetti.
func TestCopiaCambiataDuranteIlControllo(t *testing.T) {
	dir := t.TempDir()
	f, altro := filepath.Join(dir, "gestrip.db"), filepath.Join(dir, "altro")
	for _, x := range []string{f, altro} {
		if err := os.WriteFile(x, []byte("SQLite format 3\x00"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fi, err := os.Lstat(altro)
	if err != nil {
		t.Fatal(err)
	}
	err = copiaDiPrimaNonInWAL(f, fi)
	if d := (*decadenza)(nil); !errors.As(err, &d) || !strings.Contains(err.Error(), "è cambiata durante il controllo") ||
		strings.Contains(err.Error(), "riprova") {
		t.Fatalf("%v", err)
	}
	// Dalla console «riprova» ha senso; di notte la prenotazione decade e il motivo non lo dice.
	g := giornaleCambiato()
	if !strings.Contains(g.Error(), ": riprova") || !strings.Contains(g.Error(), "è cambiata mentre controllavo") ||
		strings.Contains(g.motivo(), "riprova") || !strings.Contains(g.motivo(), "è cambiata mentre controllavo") {
		t.Fatalf("console %q, notte %q", g.Error(), g.motivo())
	}
}

// Il ritorno si offre ovunque non sia la copia isolata o -senza-lavori-automatici, anche con il controllo degli
// aggiornamenti spento. Allora «Aggiorna stanotte» non prenota niente (nessuna versione pronta) ma c'è, perché un
// aggiornamento prenotato prima si deve poter vedere e annullare (terzo giro).
func TestRitornoSenzaControlloDegliAggiornamenti(t *testing.T) {
	p, _, d := provaRitornoServe(t)
	torna := anteprimaDi(p.provaAggiorna, d)
	agg, rit := prenotazioniDiServe(p.dati, nil, d, p.orologio, torna, false, false)
	if agg == nil || rit == nil {
		t.Fatalf("%v %v", agg, rit)
	}
	if _, err := agg.Prenota(context.Background(), "1.6.0", titolareProva); !errors.Is(err, prenotazione.ErrNonPronta) {
		t.Fatalf("aggiornamento senza controllo: %v", err)
	}
	vecchio := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: "1.6.0",
		SHA256: strings.Repeat("ab", 32), Utente: "titolare@example.com", Quando: oraChiusa}
	if err := prenotazione.Scrivi(p.file, vecchio); err != nil {
		t.Fatal(err)
	}
	if err := agg.Annulla(context.Background(), titolareProva); err != nil {
		t.Fatalf("annullamento senza controllo: %v", err)
	}
	if ap := rit.torna.Anteprima(context.Background()); ap.Niente != "" || ap.Conteggi != tornaindietro.ConteggiFatti {
		t.Fatalf("anteprima %+v", ap)
	}
	if diPrima, _, err := rit.Prenota(context.Background(), titolareProva, vistoProva); err != nil || diPrima != "1.4.0" {
		t.Fatalf("%q %v", diPrima, err)
	}
	for _, c := range []struct{ isolata, senzaLavori bool }{{true, false}, {false, true}} {
		if agg, rit := prenotazioniDiServe(p.dati, nil, d, p.orologio, torna, c.isolata, c.senzaLavori); agg != nil || rit != nil {
			t.Fatalf("%+v: %v %v", c, agg, rit)
		}
	}
}

// I tempi del ritorno sono quelli che notteRitorno usa davvero: con un tetto o un'attesa diversi il test cade.
func TestTempiDelRitornoNotteVeri(t *testing.T) {
	a := ambienteVeroAggiorna("1.5.0")
	b := a.ambienteDelRitornoNotte(prenotazione.Percorso(t.TempDir()), ritornoPrenotato(), new(bool))
	if b.tettoPrimaDellaRichiesta <= 0 || b.tettoPrimaDellaRichiesta+b.attesa+margineUnitàNotte != tempoMassimoRitornoNotte ||
		tempoMassimoRitornoNotte > tempoMassimoNotte {
		t.Fatalf("tetto %v + attesa %v + margine %v ≠ %v (massimo %v)", b.tettoPrimaDellaRichiesta, b.attesa,
			margineUnitàNotte, tempoMassimoRitornoNotte, tempoMassimoNotte)
	}
	if b.finestra == nil || b.controlloDelRitorno == nil || b.dopoInizia == nil {
		t.Fatal("agganci della notte mancanti")
	}
	// Il controllo del marcatore sta dentro il tetto; la riga dell'unità è il massimo dei due giri.
	if tempoMarcatore != 5*time.Second || tempoMarcatore > b.tettoPrimaDellaRichiesta {
		t.Fatalf("tempo del marcatore %v", tempoMarcatore)
	}
	if tempoMassimoNotte != max(tempoMassimoAggiornaNotte, tempoMassimoRitornoNotte) {
		t.Fatalf("TimeoutStartSec %v non è il massimo dei due giri", tempoMassimoNotte)
	}
	conRighe(t, "gestrip-notte.service", righeDiDeploy(t, "gestrip-notte.service"), "TimeoutStartSec="+minuti(tempoMassimoNotte))
}

// «Niente da fare» e la prenotazione illeggibile valgono per tutte e due le operazioni.
func TestNienteDaFarePerTutteEDue(t *testing.T) {
	p := nuovaProvaRitorno(t)
	if err := prenotazione.Togli(p.file); err != nil {
		t.Fatal(err)
	}
	if out, err := p.notte(); err != nil || !strings.Contains(out, "Nessuna operazione prenotata") {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.WriteFile(p.file, []byte("rotta"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.notte(); err == nil || !strings.Contains(err.Error(), "la prenotazione notturna non si legge") ||
		strings.Contains(err.Error(), "dell'aggiornamento notturno") {
		t.Fatalf("%v", err)
	}
}

// scriviProgramma sostituisce il programma della versione di prima 1.4.0.
func scriviProgramma(t *testing.T, p *provaRitorno, corpo string) {
	t.Helper()
	if err := os.WriteFile(scambio.BinarioDi(p.radice, "1.4.0"), []byte(corpo), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Terzo giro: `versione` della versione di prima che non risponde in tempo è passeggero (la prenotazione resta).
func TestNotteRitornoMarcatoreLento(t *testing.T) {
	p := nuovaProvaRitorno(t)
	scriviProgramma(t, p, "#!/bin/sh\nexec /bin/sleep 30\n")
	vecchio := controllaVersioneDiPrima
	t.Cleanup(func() { controllaVersioneDiPrima = vecchio })
	controllaVersioneDiPrima = func(ctx context.Context, radice, v string) error {
		return scambio.ControllaVersioneQui(ctx, scambio.BinarioDi(radice, v), v, scambio.CapacitaPrenotazione, 200*time.Millisecond)
	}
	restaConIlMotivo(t, p, "versione di prima")
}

// Terzo giro: un'altra operazione in corso alle 23:00 (giornale «in corso», lucchetto tenuto) rimanda, per tutte e due
// le operazioni; un giornale interrotto resta una decadenza (TestNotteDecade, TestNotteRitornoDecade).
func TestNotteOperazioneInCorsoRimanda(t *testing.T) {
	inCorso := func(t *testing.T, dati string, p *provaAggiorna) {
		l, err := giornale.Prendi(dati)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Rilascia() })
		if _, err := giornale.IniziaConId(l, p.orologio, operazioneTornaIndietro, "1.5.0", "1.4.0", idTorna, passiTornaIndietro); err != nil {
			t.Fatal(err)
		}
		if s := giornale.Leggi(dati).Stato; s != giornale.InCorso {
			t.Fatalf("stato %v", s)
		}
	}
	t.Run("ritorno", func(t *testing.T) {
		p := nuovaProvaRitorno(t)
		inCorso(t, p.dati, p.provaAggiorna)
		out, err := p.notte()
		pr, _ := p.leggiPrenotazione(t)
		if err == nil || !pr.Attiva() || pr.UltimoTentativo == nil || !strings.Contains(pr.UltimoTentativo.Motivo, "in corso") ||
			!strings.Contains(out, "non partito stanotte") {
			t.Fatalf("%v %+v\n%s", err, pr, out)
		}
	})
	t.Run("aggiornamento", func(t *testing.T) {
		p := nuovaProvaNotte(t)
		inCorso(t, p.dati, p.provaAggiorna)
		out, err := p.notte()
		pr, _ := p.leggiPrenotazione(t)
		if err == nil || !pr.Attiva() || pr.UltimoTentativo == nil || !strings.Contains(pr.UltimoTentativo.Motivo, "in corso") ||
			!strings.Contains(out, "non partito stanotte") {
			t.Fatalf("%v %+v\n%s", err, pr, out)
		}
	})
}

// Terzo giro: lo stato dell'aiutante cambiato durante la lettura (la rinomina dell'aiutante) è passeggero; un file di
// stato rotto no.
func TestStatoCambiatoPasseggero(t *testing.T) {
	if !passeggero(fmt.Errorf("x: %w", aggiorna.ErrStatoCambiato)) {
		t.Fatal("cambiato durante la lettura non è passeggero")
	}
	if passeggero(fmt.Errorf("x: %w", aggiorna.ErrStatoIlleggibile)) {
		t.Fatal("uno stato rotto è passeggero")
	}
}
