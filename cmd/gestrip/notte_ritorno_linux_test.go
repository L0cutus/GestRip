package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// gestrip notte con il ritorno prenotato (slice 215b, D-231): il percorso di gestrip torna-indietro -conferma nello
// stesso processo, con gli agganci della 213b (tetto prima della richiesta, prenotazione tolta all'inizio del
// giornale) e il destino della prenotazione (resta con il motivo, decade, si toglie).

// binarioDiPrima scrive releases/<v>/bin/gestrip finto: `versione` dice v, «sa: torna-indietro-1» e, con marcatore,
// «sa: torna-indietro-2».
func binarioDiPrima(t *testing.T, radice, v string, marcatore bool) string {
	t.Helper()
	bin := scambio.BinarioDi(radice, v)
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	corpo := "#!/bin/sh\necho " + v + "\necho 'sa: torna-indietro-1'\n"
	if marcatore {
		corpo += "echo 'sa: torna-indietro-2'\n"
	}
	if err := os.WriteFile(bin, []byte(corpo), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// provaRitorno è la prova del torna-indietro (aggiornamento riuscito 1.4.0 → 1.5.0, copia di prima, programma 1.5.0)
// con la versione di prima che dichiara il marcatore e il ritorno prenotato come lo scrive serve. La cartella dei
// download non c'è (l'aggiornamento di partenza non veniva da lì): notte la crea per il suo lucchetto.
type provaRitorno struct {
	*provaAggiorna
	file string
}

func ritornoPrenotato() prenotazione.Prenotazione {
	return prenotazione.Prenotazione{Operazione: prenotazione.OperazioneTornaIndietro, Riferimento: idAggiorna,
		Attuale: "1.5.0", DiPrima: "1.4.0", Utente: "titolare@example.com", Quando: oraChiusa.Add(-12 * time.Hour)}
}

func nuovaProvaRitorno(t *testing.T) *provaRitorno {
	t.Helper()
	p := nuovaProvaTorna(t)
	p.a.chiavettaNotte = "/mnt/chiavetta-inventata"
	binarioDiPrima(t, p.radice, "1.4.0", true)
	r := &provaRitorno{provaAggiorna: p, file: prenotazione.Percorso(p.dati)}
	if err := prenotazione.Scrivi(r.file, ritornoPrenotato()); err != nil {
		t.Fatal(err)
	}
	return r
}

func (p *provaRitorno) notte() (string, error) {
	var out bytes.Buffer
	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	err := p.a.notte(ctx, &out)
	return out.String(), err
}

func (p *provaRitorno) leggiPrenotazione(t *testing.T) (prenotazione.Prenotazione, bool) {
	t.Helper()
	l, presente, err := prenotazione.Leggi(p.file)
	if err != nil {
		t.Fatalf("prenotazione: %v", err)
	}
	return l, presente
}

// ritornatoDallAiutante è l'aiutante finto di un ritorno riuscito.
func ritornatoDallAiutante(t *testing.T, p *provaAggiorna) {
	p.leggiRichiestaTorna(t)
	p.scambia(t, "1.4.0")
	esitoTorna(t, p.fileStato, aggiorna.EsitoRitornato, datiMessiDiProva)
}

// Il ritorno prenotato riesce: stesso giro della console (backup, segnali ignorati, richiesta del torna-indietro,
// attesa, «riuscita»), con il lucchetto dei download tenuto per tutto il giro e la prenotazione tolta dopo l'inizio
// del giornale e prima del backup.
func TestNotteRitornoRiuscito(t *testing.T) {
	p := nuovaProvaRitorno(t)
	cart := cartellaDownload(p.dati)
	tenuto := 0
	p.dopoBackup = func() {
		if l, err := aggiornamenti.BloccaCartella(cart); errors.Is(err, aggiornamenti.ErrOccupata) {
			tenuto++
		} else if err == nil {
			_ = l.Close()
		}
		if _, err := os.Lstat(p.file); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("prenotazione ancora lì durante il backup: %v", err)
		}
		if let := giornale.Leggi(p.dati); let.Reg.Operazione != operazioneTornaIndietro {
			t.Errorf("giornale durante il backup: %+v", let.Reg)
		}
	}
	p.aiutante = ritornatoDallAiutante
	out, err := p.notte()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"backup /mnt/chiavetta-inventata", "ignora", "aspetta"}; !slices.Equal(p.eventi[:3], want) {
		t.Errorf("eventi %v", p.eventi)
	}
	if tenuto != 1 {
		t.Errorf("lucchetto dei download non tenuto durante il backup")
	}
	let := giornale.Leggi(p.dati)
	if let.Stato != giornale.Riuscita || let.Reg.Operazione != operazioneTornaIndietro || let.Reg.A != "1.4.0" {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Error("prenotazione rimasta")
	}
	for _, c := range []string{"Ritorno prenotato da titolare@example.com", "dalla versione 1.5.0 alla 1.4.0",
		"Torna indietro riuscito"} {
		if !strings.Contains(out, c) {
			t.Errorf("manca %q:\n%s", c, out)
		}
	}
}

// Rifiuti passeggeri prima dell'inizio del giornale: niente toccato, uscita 1, la prenotazione resta valida con
// l'ultimo tentativo e il motivo in italiano.
func TestNotteRitornoRifiutiPassaggeri(t *testing.T) {
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaRitorno) func()
		dice    string
	}{
		{"negozio aperto", func(t *testing.T, p *provaRitorno) func() {
			p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
			return nil
		}, "negozio"},
		{"apre fra poco", func(t *testing.T, p *provaRitorno) func() {
			p.orologio.Imposta(time.Date(2026, 12, 16, 4, 0, 0, 0, time.UTC))
			return nil
		}, "apre"},
		{"chiavetta assente", func(t *testing.T, p *provaRitorno) func() {
			p.a.controllaChiavetta = func(string, string) error { return errors.New("non montata") }
			return nil
		}, "chiavetta"},
		{"chiavetta diversa da quella dell'unità", func(t *testing.T, p *provaRitorno) func() {
			p.a.chiavettaNotte = "/media/gestrip-backup"
			return nil
		}, "chiama il tecnico"},
		{"lucchetto dei backup occupato", func(t *testing.T, p *provaRitorno) func() {
			l, err := backup.PrendiLucchetto(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, "backup"},
		{"cartella dei download in uso", func(t *testing.T, p *provaRitorno) func() {
			if err := os.Mkdir(cartellaDownload(p.dati), 0o700); err != nil {
				t.Fatal(err)
			}
			l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Close() }
		}, "in uso"},
		{"richiesta di scambio già presente", func(t *testing.T, p *provaRitorno) func() {
			if err := os.WriteFile(filepath.Join(p.cartella, scambio.NomeRichiesta), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "richiesta"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRitorno(t)
			prima := giornale.Leggi(p.dati)
			if f := c.prepara(t, p); f != nil {
				defer f()
			}
			out, err := p.notte()
			if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("%v (codice %d)\n%s", err, codiceAggiorna(err), out)
			}
			if len(p.eventi) != 0 {
				t.Fatalf("toccato qualcosa: %v", p.eventi)
			}
			pr, presente := p.leggiPrenotazione(t)
			if !presente || !pr.Attiva() || pr.UltimoTentativo == nil || !strings.Contains(pr.UltimoTentativo.Motivo, c.dice) ||
				pr.Operazione != prenotazione.OperazioneTornaIndietro || strings.Contains(pr.UltimoTentativo.Motivo, "context") {
				t.Fatalf("prenotazione %+v %+v", pr, pr.UltimoTentativo)
			}
			if dopo := giornale.Leggi(p.dati); dopo.Stato != prima.Stato || dopo.Reg.Id != prima.Reg.Id {
				t.Errorf("giornale toccato: %v %+v", dopo.Stato, dopo.Reg)
			}
			if !strings.Contains(out, "Ritorno prenotato non partito stanotte") {
				t.Errorf("uscita:\n%s", out)
			}
		})
	}
}

// Decadenza: l'aggiornamento prenotato non è più quello da disfare (un altro ritorno, un riferimento o una versione
// diversi), il giornale è fermo, la copia di prima è sparita o in WAL, la versione di prima non c'è più o non dichiara
// più il marcatore. La prenotazione resta solo come decaduta con il motivo, niente fatto, uscita 1; la notte dopo
// niente.
func TestNotteRitornoDecade(t *testing.T) {
	cambia := func(f func(*prenotazione.Prenotazione)) func(t *testing.T, p *provaRitorno) {
		return func(t *testing.T, p *provaRitorno) {
			pr, _ := p.leggiPrenotazione(t)
			f(&pr)
			if err := prenotazione.Scrivi(p.file, pr); err != nil {
				t.Fatal(err)
			}
		}
	}
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaRitorno)
		dice    string
	}{
		{"riferimento diverso", cambia(func(pr *prenotazione.Prenotazione) {
			pr.Riferimento = strings.Repeat("e", 32)
		}), "non è più quello prenotato"},
		{"versione attuale diversa", cambia(func(pr *prenotazione.Prenotazione) { pr.Attuale = "1.5.1" }),
			"non è più quello prenotato"},
		{"un altro ritorno nel frattempo", func(t *testing.T, p *provaRitorno) {
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			op, err := giornale.IniziaConId(l, p.orologio, operazioneTornaIndietro, "1.5.0", "1.4.0", idTorna, passiTornaIndietro)
			if err != nil {
				t.Fatal(err)
			}
			if err := op.Fine(giornale.EsitoRiuscita, ""); err != nil {
				t.Fatal(err)
			}
			_ = l.Rilascia()
		}, "ultimo aggiornamento riuscito"},
		{"giornale fermo", func(t *testing.T, p *provaRitorno) {
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := giornale.IniziaConId(l, p.orologio, operazioneTornaIndietro, "1.5.0", "1.4.0", idTorna, passiTornaIndietro); err != nil {
				t.Fatal(err)
			}
			_ = l.Rilascia()
		}, motivoGiornaleFermo},
		{"copia di prima sparita", func(t *testing.T, p *provaRitorno) {
			if err := os.RemoveAll(filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna)); err != nil {
				t.Fatal(err)
			}
		}, "copia del database di prima"},
		{"copia di prima in WAL", func(t *testing.T, p *provaRitorno) {
			testa := append([]byte("SQLite format 3\x00"), 0x10, 0x00, 2, 2)
			if err := os.WriteFile(filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase), testa, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "WAL"},
		{"versione di prima tolta", func(t *testing.T, p *provaRitorno) {
			if err := os.RemoveAll(filepath.Join(p.radice, aggiorna.CartellaReleases, "1.4.0")); err != nil {
				t.Fatal(err)
			}
		}, "non è più installata"},
		{"programma della versione di prima sparito", func(t *testing.T, p *provaRitorno) {
			if err := os.Remove(scambio.BinarioDi(p.radice, "1.4.0")); err != nil {
				t.Fatal(err)
			}
		}, "non c'è più"},
		{"versione di prima senza il marcatore", func(t *testing.T, p *provaRitorno) {
			binarioDiPrima(t, p.radice, "1.4.0", false)
		}, "sa: torna-indietro-2"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRitorno(t)
			c.prepara(t, p)
			prima := giornale.Leggi(p.dati)
			out, err := p.notte()
			if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("%v\n%s", err, out)
			}
			if dopo := giornale.Leggi(p.dati); len(p.eventi) != 0 || dopo.Stato != prima.Stato || dopo.Reg.Id != prima.Reg.Id {
				t.Fatalf("toccato qualcosa: %v, giornale %v → %v", p.eventi, prima.Stato, dopo.Stato)
			}
			pr, presente := p.leggiPrenotazione(t)
			if !presente || pr.Attiva() || !strings.Contains(pr.Decaduta.Motivo, c.dice) || !pr.Decaduta.Quando.Equal(p.orologio.Adesso()) ||
				strings.Contains(pr.Decaduta.Motivo, "Non ho toccato niente") {
				t.Fatalf("prenotazione %+v %+v", pr, pr.Decaduta)
			}
			if !strings.Contains(out, "La prenotazione del ritorno è decaduta") {
				t.Errorf("uscita:\n%s", out)
			}
			b, _ := os.ReadFile(p.file)
			p.orologio.Sposta(24 * time.Hour)
			if out, err := p.notte(); err != nil || !strings.Contains(out, "decaduta") {
				t.Fatalf("notte dopo: %v\n%s", err, out)
			}
			if dopo, _ := os.ReadFile(p.file); string(dopo) != string(b) || len(p.eventi) != 0 {
				t.Fatalf("notte dopo: riscritta o toccato qualcosa %v", p.eventi)
			}
		})
	}
}

// Appena il giornale del ritorno è iniziato la prenotazione si toglie, anche se poi il ritorno non riesce (backup
// fallito: «fallita con ritorno pulito»; esito mai arrivato: uscita 3).
func TestNotteRitornoToltaAncheSeFallisce(t *testing.T) {
	p := nuovaProvaRitorno(t)
	p.erroreBackup = errors.New("chiavetta piena")
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "chiavetta piena") ||
		strings.Contains(out, "non partito") {
		t.Fatalf("%v\n%s", err, out)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Operazione != operazioneTornaIndietro {
		t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta dopo l'inizio del giornale")
	}
	p = nuovaProvaRitorno(t)
	p.a.attesa = 3 * time.Minute
	if _, err := p.notte(); codiceAggiorna(err) != uscitaFermo {
		t.Fatalf("%v", err)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta con il giornale fermo")
	}
}

// Il togli non riuscito: niente backup né richiesta, giornale chiuso «fallita con ritorno pulito».
func TestNotteRitornoTogliNonRiuscito(t *testing.T) {
	p := nuovaProvaRitorno(t)
	vecchio := togliPrenotazione
	t.Cleanup(func() { togliPrenotazione = vecchio })
	togliPrenotazione = func(string) error { return errors.New("disco in sola lettura") }
	if _, err := p.notte(); err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "prenotazione") {
		t.Fatalf("%v", err)
	}
	if len(p.eventi) != 0 || giornale.Leggi(p.dati).Stato != giornale.FallitaConRitorno {
		t.Fatalf("eventi %v, giornale %v", p.eventi, giornale.Leggi(p.dati).Stato)
	}
}

// Il tetto prima della richiesta vale anche per il ritorno: un backup oltre il tetto, niente richiesta, giornale
// «fallita con ritorno pulito» con il testo del tetto; l'attesa dell'esito resta fuori dal tetto.
func TestNotteRitornoTetto(t *testing.T) {
	// Tempi larghi (non 20 ms): sotto carico i controlli prima del backup (lucchetti, `versione` della versione di
	// prima) non devono arrivare al tetto. Il backup aspetta solo la scadenza del contesto.
	const tetto = 2 * time.Second
	cambiaTetto(t, tetto)
	p := nuovaProvaRitorno(t)
	nonApplicato := false
	p.a.backup = func(ctx context.Context, _ *backup.Lucchetto, _ *db.DB, _ string, _ io.Writer) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Minute):
			nonApplicato = true
			return errors.New("tetto non applicato")
		}
	}
	out, err := p.notte()
	if nonApplicato || err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
		t.Fatalf("%v %v\n%s", nonApplicato, err, out)
	}
	let := giornale.Leggi(p.dati)
	if let.Stato != giornale.FallitaConRitorno || !strings.Contains(let.Reg.Errore, "tempo massimo prima della richiesta") ||
		strings.Contains(let.Reg.Errore, "deadline") {
		t.Fatalf("giornale %v %q", let.Stato, let.Reg.Errore)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("richiesta scritta: %v", err)
	}
	// Attesa fuori dal tetto: backup veloce, esito solo dopo che il tetto è passato (contato dall'avvio) → riuscita.
	p = nuovaProvaRitorno(t)
	inizio := time.Now()
	p.aiutante = func(t *testing.T, pa *provaAggiorna) {
		time.Sleep(time.Until(inizio.Add(tetto + 500*time.Millisecond)))
		ritornatoDallAiutante(t, pa)
	}
	if out, err := p.notte(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if time.Since(inizio) <= tetto {
		t.Fatal("l'esito è arrivato prima del tetto: la prova non dice niente")
	}
}

// La console non usa gli agganci della notte: tornaIndietro senza controllo del ritorno, finestra né tetto; e la
// parola è una sola, quella di tornaindietro.Parola.
func TestTornaIndietroConsoleSenzaAgganciDellaNotte(t *testing.T) {
	a := ambienteVeroAggiorna("1.5.0")
	if a.controlloDelRitorno != nil || a.finestra != nil || a.tettoPrimaDellaRichiesta != 0 || a.dopoInizia != nil {
		t.Fatal("agganci della notte nell'ambiente della console")
	}
	if tornaindietro.Parola != "TORNA-INDIETRO" || !strings.Contains(errUsoTornaIndietro.Error(), tornaindietro.Parola) {
		t.Fatal(tornaindietro.Parola)
	}
	// Il percorso della console resta quello di prima con la versione di prima senza il marcatore.
	p := nuovaProvaTorna(t)
	binarioDiPrima(t, p.radice, "1.4.0", false)
	p.aiutante = ritornatoDallAiutante
	if out, err := p.torna(tornaindietro.Parola, true); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
