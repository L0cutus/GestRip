package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// gestrip notte (slice 213b, D-229): la prenotazione del titolare eseguita alle 23:00 con lo stesso percorso di
// gestrip aggiorna, e il destino della prenotazione (resta con il motivo, decade, si toglie all'inizio del giornale).

// provaNotte è la prova di aggiorna con il pacchetto nella cartella dei download, come lo lascia la 213, e la
// prenotazione della 1.5.0 scritta come la scrive serve.
type provaNotte struct {
	*provaAggiorna
	file string
}

func nuovaProvaNotte(t *testing.T) *provaNotte {
	t.Helper()
	p := nuovaProvaAggiorna(t)
	cart := cartellaDownload(p.dati)
	if err := os.Mkdir(cart, 0o700); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(cart, "1.5.0")
	if err := os.Rename(p.pacchetto, dest); err != nil {
		t.Fatal(err)
	}
	p.pacchetto = dest
	sha, err := prenotazione.ImprontaManifest(dest)
	if err != nil {
		t.Fatal(err)
	}
	// La chiavetta che l'unità rende scrivibile: nella prova quella del file dell'apparecchio della prova.
	p.a.chiavettaNotte = "/mnt/chiavetta-inventata"
	n := &provaNotte{provaAggiorna: p, file: prenotazione.Percorso(p.dati)}
	if err := prenotazione.Scrivi(n.file, prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna,
		Versione: "1.5.0", SHA256: sha, Utente: "titolare@example.com", Quando: oraChiusa.Add(-36 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return n
}

func (p *provaNotte) notte() (string, error) {
	var out bytes.Buffer
	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	err := p.a.notte(ctx, &out)
	return out.String(), err
}

// leggiPrenotazione dà la prenotazione su disco (presente falso se non c'è).
func (p *provaNotte) leggiPrenotazione(t *testing.T) (prenotazione.Prenotazione, bool) {
	t.Helper()
	l, presente, err := prenotazione.Leggi(p.file)
	if err != nil {
		t.Fatalf("prenotazione: %v", err)
	}
	return l, presente
}

// Senza prenotazione: uscita 0, niente fatto, niente scritto (nemmeno la cartella dei download o il giornale).
func TestNotteSenzaPrenotazione(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	prima := vociDi(t, p.dati)
	var out bytes.Buffer
	if err := p.a.notte(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if len(p.eventi) != 0 || vociDi(t, p.dati) != prima {
		t.Fatalf("toccato qualcosa: %v\n%s\n%s", p.eventi, prima, vociDi(t, p.dati))
	}
	if !strings.Contains(out.String(), "Nessuna operazione prenotata") {
		t.Errorf("uscita: %q", out.String())
	}
}

// Prenotazione valida: lo stesso giro di aggiorna dalla cartella dei download (backup, segnali ignorati, attesa,
// «riuscita»), con il lucchetto dei download tenuto per tutto il giro e la prenotazione tolta subito dopo l'inizio
// del giornale, prima del backup.
func TestNotteRiuscita(t *testing.T) {
	p := nuovaProvaNotte(t)
	cart := cartellaDownload(p.dati)
	tenuto := 0
	prova := func(quando string) {
		if l, err := aggiornamenti.BloccaCartella(cart); err == nil {
			_ = l.Close()
			t.Errorf("%s: lucchetto dei download libero", quando)
		} else if errors.Is(err, aggiornamenti.ErrOccupata) {
			tenuto++
		}
	}
	p.dopoBackup = func() {
		prova("durante il backup")
		if _, err := os.Lstat(p.file); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("prenotazione ancora lì durante il backup: %v", err)
		}
	}
	p.aiutante = func(t *testing.T, pa *provaAggiorna) {
		prova("durante l'attesa")
		r := pa.leggiRichiesta(t)
		if r.Versione != "1.5.0" || r.Sorgente != pa.pacchetto {
			t.Errorf("richiesta %+v", r)
		}
		pa.scambia(t, "1.5.0")
		registraEsito(t, pa.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
	}
	out, err := p.notte()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := []string{"backup /mnt/chiavetta-inventata", "ignora", "aspetta"}; !slices.Equal(p.eventi, want) {
		t.Errorf("eventi %v, attesi %v", p.eventi, want)
	}
	if tenuto != 2 {
		t.Errorf("lucchetto tenuto %d volte su 2", tenuto)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.Riuscita || let.Reg.A != "1.5.0" {
		t.Errorf("giornale %+v", let)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Error("prenotazione rimasta")
	}
	if l, err := aggiornamenti.BloccaCartella(cart); err != nil {
		t.Errorf("lucchetto dei download non rilasciato: %v", err)
	} else {
		_ = l.Close()
	}
	if !strings.Contains(out, "Aggiornamento prenotato") || !strings.Contains(out, "Aggiornamento riuscito") {
		t.Errorf("uscita:\n%s", out)
	}
}

// Un «fallito» dell'aiutante prima della fermata del servizio (per esempio la cancellazione della richiesta non resa
// durevole, slice 250): anche di notte l'attesa si chiude subito, uscita 1, giornale «fallita con ritorno pulito»,
// GestRip riparte e la prenotazione, tolta all'inizio del giornale, non torna.
func TestNotteFallitoPrimaDellaFermata(t *testing.T) {
	controlla := func(t *testing.T, p *provaAggiorna, file, programma, out string, err error) {
		t.Helper()
		if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "«fallito»") {
			t.Fatalf("%v\n%s", err, out)
		}
		if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno {
			t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
		}
		if err := controllaGiornaleCon(p.db, io.Discard, programma, p.fileStato); err != nil {
			t.Errorf("GestRip non riparte: %v", err)
		}
		if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("prenotazione rimasta: %v", err)
		}
	}
	t.Run("aggiornamento", func(t *testing.T) {
		p := nuovaProvaNotte(t)
		p.aiutante = func(t *testing.T, pa *provaAggiorna) {
			pa.leggiRichiesta(t)
			registraEsito(t, pa.fileStato, aggiorna.EsitoFallito, idAggiorna, "richiesta non resa durevole")
		}
		out, err := p.notte()
		controlla(t, p.provaAggiorna, p.file, "1.4.0", out, err)
	})
	t.Run("torna-indietro", func(t *testing.T) {
		p := nuovaProvaRitorno(t)
		p.aiutante = riprovaTorna(aggiorna.EsitoFallito, "", nil)
		out, err := p.notte()
		controlla(t, p.provaAggiorna, p.file, "1.5.0", out, err)
	})
}

// Rifiuti passeggeri prima dell'inizio del giornale: niente fatto, uscita 1, la prenotazione resta valida con
// l'ultimo tentativo e il motivo; la notte dopo si riprova. Il lucchetto dei download occupato è a parte: non scrive
// niente (TestNotteOccupataNonScrive).
func TestNotteRifiutiPassaggeri(t *testing.T) {
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaNotte) func()
		dice    string
	}{
		{"lucchetto dei backup occupato", func(t *testing.T, p *provaNotte) func() {
			l, err := backup.PrendiLucchetto(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, "backup"},
		{"negozio aperto", func(t *testing.T, p *provaNotte) func() {
			p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)) // martedì alle 10:00 di Roma
			return nil
		}, "negozio"},
		{"apre fra poco", func(t *testing.T, p *provaNotte) func() {
			p.orologio.Imposta(time.Date(2026, 12, 16, 4, 0, 0, 0, time.UTC)) // mercoledì alle 05:00 di Roma
			return nil
		}, "apre"},
		{"chiavetta assente", func(t *testing.T, p *provaNotte) func() {
			p.a.controllaChiavetta = func(string, string) error { return errors.New("non montata") }
			return nil
		}, "chiavetta"},
		{"lucchetto del giornale occupato", func(t *testing.T, p *provaNotte) func() {
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, "operazione"},
		{"richiesta di scambio già presente", func(t *testing.T, p *provaNotte) func() {
			if err := os.WriteFile(filepath.Join(p.cartella, scambio.NomeRichiesta), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "richiesta"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaNotte(t)
			giornalePrima := giornale.Leggi(p.dati).Stato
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
				!pr.UltimoTentativo.Quando.Equal(p.orologio.Adesso()) {
				t.Fatalf("prenotazione %+v %+v", pr, pr.UltimoTentativo)
			}
			if giornale.Leggi(p.dati).Stato != giornalePrima {
				t.Errorf("giornale toccato: %v", giornale.Leggi(p.dati).Stato)
			}
		})
	}
}

// Decadenza: versione cambiata, impronta diversa, pacchetto sparito o rifiutato dalla verifica. La prenotazione
// resta nel file solo come decaduta con il motivo (la pagina lo dice), niente fatto, uscita 1; la notte dopo non
// fa niente e non scrive niente.
func TestNotteDecade(t *testing.T) {
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaNotte)
		dice    string
	}{
		{"versione sostituita da una più nuova", func(t *testing.T, p *provaNotte) {
			if err := os.Rename(p.pacchetto, filepath.Join(filepath.Dir(p.pacchetto), "1.6.0")); err != nil {
				t.Fatal(err)
			}
		}, "non c'è più"},
		{"pacchetto sparito", func(t *testing.T, p *provaNotte) {
			if err := os.RemoveAll(p.pacchetto); err != nil {
				t.Fatal(err)
			}
		}, "non c'è più"},
		{"versione ritirata, cartella ancora piena", func(t *testing.T, p *provaNotte) {
			ritirata(t, p.pacchetto, false)
		}, "non c'è più"},
		{"versione ritirata, resta il segno vuoto", func(t *testing.T, p *provaNotte) {
			ritirata(t, p.pacchetto, true)
		}, "non c'è più"},
		{"cartella dei download sparita", func(t *testing.T, p *provaNotte) {
			if err := os.RemoveAll(cartellaDownload(p.dati)); err != nil {
				t.Fatal(err)
			}
		}, "non c'è più"},
		{"cartella dei download sostituita da un collegamento", func(t *testing.T, p *provaNotte) {
			cart := cartellaDownload(p.dati)
			altrove := filepath.Join(t.TempDir(), "download")
			if err := os.Rename(cart, altrove); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(altrove, cart); err != nil {
				t.Fatal(err)
			}
		}, "non è una cartella vera"},
		{"manifest è un collegamento", func(t *testing.T, p *provaNotte) {
			// Il manifest sostituito da un collegamento a una sua copia: ELOOP all'apertura, una forma sbagliata e non
			// un errore che passa, quindi decade e non rimanda.
			m := filepath.Join(p.pacchetto, "manifest.json")
			copia := filepath.Join(t.TempDir(), "manifest.json")
			b, err := os.ReadFile(m)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(copia, b, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(m); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(copia, m); err != nil {
				t.Fatal(err)
			}
		}, "non si legge più"},
		{"giornale fermo (blackout dopo l'inizio)", func(t *testing.T, p *provaNotte) {
			// Un aggiornamento morto fra IniziaConId e il togli della prenotazione: giornale «interrotta», prenotazione
			// ancora attiva. Non deve ripartire da sola dopo la sistemazione del tecnico.
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := giornale.IniziaConId(l, p.orologio, operazioneAggiornamento, "1.4.0", "1.5.0", idAggiorna, passiAggiornamento); err != nil {
				t.Fatal(err)
			}
			_ = l.Rilascia() // senza Fine: «interrotta», ferma GestRip
		}, "il giornale delle operazioni è fermo: serve chi ti aiuta con GestRip; dopo, prenota di nuovo"},
		{"impronta diversa", func(t *testing.T, p *provaNotte) {
			pr, _ := p.leggiPrenotazione(t)
			pr.SHA256 = strings.Repeat("0", 64)
			if err := prenotazione.Scrivi(p.file, pr); err != nil {
				t.Fatal(err)
			}
		}, "diverso"},
		{"pacchetto rifiutato dalla verifica", func(t *testing.T, p *provaNotte) {
			p.a.verifica = func(string, string) (pacchetto.Risultato, error) {
				return pacchetto.Risultato{}, &pacchetto.Rifiuto{Messaggio: "firma non valida"}
			}
		}, "firma non valida"},
		{"già installata", func(t *testing.T, p *provaNotte) {
			p.a.programma = "1.5.0"
			p.scambia(t, "1.5.0")
		}, "già questa versione"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaNotte(t)
			c.prepara(t, p)
			giornalePrima := giornale.Leggi(p.dati)
			out, err := p.notte()
			if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("%v\n%s", err, out)
			}
			if dopo := giornale.Leggi(p.dati); len(p.eventi) != 0 || dopo.Stato != giornalePrima.Stato {
				t.Fatalf("toccato qualcosa: %v, giornale %v → %v", p.eventi, giornalePrima.Stato, dopo.Stato)
			}
			pr, presente := p.leggiPrenotazione(t)
			if !presente || pr.Attiva() || !strings.Contains(pr.Decaduta.Motivo, c.dice) || !pr.Decaduta.Quando.Equal(p.orologio.Adesso()) {
				t.Fatalf("prenotazione %+v %+v", pr, pr.Decaduta)
			}
			// La coda sta nel messaggio, una volta sola, e mai nel motivo che va in pagina (slice 266).
			const coda = "Non ho toccato niente"
			if strings.Contains(pr.Decaduta.Motivo, coda) || strings.Count(err.Error(), coda) != 1 {
				t.Errorf("motivo %q, messaggio %q", pr.Decaduta.Motivo, err)
			}
			// La notte dopo: niente da fare, niente scritto.
			prima, _ := os.ReadFile(p.file)
			p.orologio.Sposta(24 * time.Hour)
			if out, err := p.notte(); err != nil || !strings.Contains(out, "decaduta") {
				t.Fatalf("notte dopo: %v\n%s", err, out)
			}
			if dopo, _ := os.ReadFile(p.file); string(dopo) != string(prima) || len(p.eventi) != 0 {
				t.Fatalf("notte dopo: riscritta o toccato qualcosa %v", p.eventi)
			}
		})
	}
}

// Appena il giornale è iniziato la prenotazione si toglie, anche se poi l'aggiornamento non riesce: l'esito sta nel
// giornale, come per aggiorna (qui il backup fallito: «fallita con ritorno pulito», uscita 1).
func TestNotteToltaAncheSeFallisce(t *testing.T) {
	p := nuovaProvaNotte(t)
	p.erroreBackup = errors.New("chiavetta piena")
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "chiavetta piena") ||
		strings.Contains(err.Error(), "non partito") || strings.Contains(out, "non partito") {
		t.Fatalf("%v\n%s", err, out)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno {
		t.Fatalf("giornale %v", let.Stato)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta dopo l'inizio del giornale")
	}
	// Esito mai arrivato dopo la richiesta: uscita 3 come aggiorna, e la prenotazione è già tolta.
	p = nuovaProvaNotte(t)
	p.a.attesa = 3 * time.Minute
	out, err = p.notte()
	if codiceAggiorna(err) != uscitaFermo {
		t.Fatalf("%v (codice %d)\n%s", err, codiceAggiorna(err), out)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta con il giornale fermo")
	}
}

// Se la prenotazione non si toglie dopo l'inizio del giornale, niente backup e niente richiesta: il giornale si chiude
// «fallita con ritorno pulito» (rifarla la notte dopo è meglio di un secondo aggiornamento non voluto).
func TestNotteTogliNonRiuscito(t *testing.T) {
	p := nuovaProvaNotte(t)
	vecchio := togliPrenotazione
	t.Cleanup(func() { togliPrenotazione = vecchio })
	togliPrenotazione = func(string) error { return errors.New("disco in sola lettura") }
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "prenotazione") {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(p.eventi) != 0 || giornale.Leggi(p.dati).Stato != giornale.FallitaConRitorno {
		t.Fatalf("eventi %v, giornale %v", p.eventi, giornale.Leggi(p.dati).Stato)
	}
}

// Il tetto prima della richiesta: un backup che dura oltre il tetto si ferma e niente richiesta («fallita con ritorno
// pulito», con il testo del tetto e non «context deadline exceeded»), così il SIGTERM di TimeoutStartSec non arriva
// mai durante l'attesa dell'esito.
func TestNotteTettoPrimaDellaRichiesta(t *testing.T) {
	// Tetto largo (non 20 ms, come 7a70cde per TestNotteAttesaFuoriDalTetto): sotto carico di disco i controlli prima
	// del backup (database, versione) consumavano tutto il tetto e l'errore arrivava prima del backup.
	cambiaTetto(t, 2*time.Second)
	for _, nome := range []string{"backup interrotto dal tetto", "backup finito dopo il tetto"} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaNotte(t)
			// Un tempo massimo suo: se il tetto non si applica il backup finto non resta appeso fino al timeout dei
			// test, ma si ferma dopo qualche secondo e il test cade.
			nonApplicato, chiamato := false, false
			p.a.backup = func(ctx context.Context, _ *backup.Lucchetto, _ *db.DB, _ string, _ io.Writer) error {
				chiamato = true
				select {
				case <-ctx.Done():
				case <-time.After(10 * time.Second):
					nonApplicato = true
					return errors.New("tetto non applicato")
				}
				if nome == "backup interrotto dal tetto" {
					return ctx.Err()
				}
				return nil // finito, ma il tetto è passato: niente richiesta
			}
			out, err := p.notte()
			if !chiamato {
				t.Fatalf("il tetto è passato prima del backup: la prova non dice niente (%v)", err)
			}
			if nonApplicato {
				t.Fatalf("il tetto non si è applicato in 10 s: %v", err)
			}
			if err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
				t.Fatalf("%v\n%s", err, out)
			}
			let := giornale.Leggi(p.dati)
			if let.Stato != giornale.FallitaConRitorno || !strings.Contains(let.Reg.Errore, "tempo massimo prima della richiesta") ||
				strings.Contains(let.Reg.Errore, "deadline") {
				t.Fatalf("giornale %v %q", let.Stato, let.Reg.Errore)
			}
			if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("richiesta scritta: %v", err)
			}
		})
	}
	// E aggiorna non ha il limite.
	if ambienteVeroAggiorna("1.4.0").tettoPrimaDellaRichiesta != 0 {
		t.Fatal("aggiorna con un tetto")
	}
}

// cambiaTetto mette il tetto di notte a d per il test.
func cambiaTetto(t *testing.T, d time.Duration) {
	vecchio := tettoNotte
	tettoNotte = d
	t.Cleanup(func() { tettoNotte = vecchio })
}

// Il percorso vero di notte applica le 3 ore (nessun valore del test): il backup vede la scadenza del contesto.
func TestNotteTettoVero(t *testing.T) {
	p := nuovaProvaNotte(t)
	inizio := time.Now()
	visto := false
	p.a.backup = func(ctx context.Context, _ *backup.Lucchetto, _ *db.DB, _ string, _ io.Writer) error {
		sc, ok := ctx.Deadline()
		resta := sc.Sub(inizio)
		if !ok || resta > tettoPrimaDellaRichiestaNotte+time.Second || resta < tettoPrimaDellaRichiestaNotte-time.Minute {
			t.Errorf("scadenza %v (%v)", resta, ok)
		}
		visto = true
		return errors.New("basta così")
	}
	if _, err := p.notte(); err == nil || !visto {
		t.Fatalf("%v %v", err, visto)
	}
	if tettoPrimaDellaRichiestaNotte != 3*time.Hour {
		t.Fatal("tetto cambiato senza cambiare l'unità")
	}
}

// L'attesa dell'esito è fuori dal tetto: tetto corto, backup veloce, esito che arriva dopo il tetto → riuscita.
func TestNotteAttesaFuoriDalTetto(t *testing.T) {
	// Tempi larghi (non 30 ms, come la TestNotteRitornoTetto della 215b): sotto carico i controlli prima della
	// richiesta non devono arrivare al tetto (CI di 62ea379, «passato il tempo massimo prima della richiesta»).
	const tetto = 2 * time.Second
	cambiaTetto(t, tetto)
	p := nuovaProvaNotte(t)
	aspetta := p.a.aspetta
	p.a.aspetta = func(ctx context.Context, d time.Duration) bool {
		return aspetta(ctx, d) && ctx.Err() == nil
	}
	inizio := time.Now()
	p.aiutante = func(t *testing.T, pa *provaAggiorna) {
		time.Sleep(time.Until(inizio.Add(tetto + 500*time.Millisecond))) // il tetto è passato
		pa.leggiRichiesta(t)
		pa.scambia(t, "1.5.0")
		registraEsito(t, pa.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
	}
	if out, err := p.notte(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if time.Since(inizio) <= tetto {
		t.Fatal("l'esito è arrivato prima del tetto: la prova non dice niente")
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.Riuscita {
		t.Fatalf("giornale %v", let.Stato)
	}
}

// Un errore di lettura del manifest che non è «non c'è» (EIO, EACCES…) è passeggero: la prenotazione resta.
func TestNotteImprontaNonLeggibile(t *testing.T) {
	p := nuovaProvaNotte(t)
	vecchia := improntaManifest
	t.Cleanup(func() { improntaManifest = vecchia })
	improntaManifest = func(string) (string, error) {
		return "", fmt.Errorf("%w: %w", prenotazione.ErrPacchetto, syscall.EIO)
	}
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "non partito") {
		t.Fatalf("%v\n%s", err, out)
	}
	pr, _ := p.leggiPrenotazione(t)
	if !pr.Attiva() || pr.UltimoTentativo == nil || len(p.eventi) != 0 {
		t.Fatalf("%+v %v", pr, p.eventi)
	}
}

// Un contesto chiuso prima dell'inizio del giornale (SIGTERM, spegnimento) è passeggero con un motivo in italiano,
// mai «context canceled».
func TestNotteContestoInItaliano(t *testing.T) {
	p := nuovaProvaNotte(t)
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	p.ctx = ctx
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
		t.Fatalf("%v\n%s", err, out)
	}
	pr, _ := p.leggiPrenotazione(t)
	if !pr.Attiva() || pr.UltimoTentativo == nil || strings.Contains(pr.UltimoTentativo.Motivo, "context") ||
		!strings.Contains(pr.UltimoTentativo.Motivo, "interrotto") {
		t.Fatalf("%+v", pr.UltimoTentativo)
	}
	// Il tetto scaduto prima del backup: il testo del tetto.
	cambiaTetto(t, time.Nanosecond)
	p = nuovaProvaNotte(t)
	if _, err := p.notte(); err == nil {
		t.Fatal("partito")
	}
	pr, _ = p.leggiPrenotazione(t)
	if pr.UltimoTentativo == nil || strings.Contains(pr.UltimoTentativo.Motivo, "deadline") ||
		!strings.Contains(pr.UltimoTentativo.Motivo, "tempo massimo prima della richiesta") {
		t.Fatalf("%+v", pr.UltimoTentativo)
	}
}

// La chiavetta configurata deve essere quella che l'unità rende scrivibile: altrimenti rimanda con un motivo chiaro.
// Vuota: chiavetta non configurata come per aggiorna.
func TestNotteChiavettaDellUnità(t *testing.T) {
	p := nuovaProvaNotte(t)
	if err := os.WriteFile(p.config, []byte("backup_chiavetta = /mnt/altra-chiavetta\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := p.notte()
	dice := "la chiavetta dei backup è configurata in /mnt/altra-chiavetta, ma l'aggiornamento notturno può scrivere " +
		"solo in /mnt/chiavetta-inventata: chiama chi ti aiuta con GestRip"
	if err == nil || !strings.Contains(err.Error(), dice) || len(p.eventi) != 0 {
		t.Fatalf("%v\n%s", err, out)
	}
	if pr, _ := p.leggiPrenotazione(t); !pr.Attiva() || pr.UltimoTentativo == nil || !strings.Contains(pr.UltimoTentativo.Motivo, dice) {
		t.Fatalf("%+v", pr.UltimoTentativo)
	}
	must(t, os.Remove(p.config)) // il file che manca (slice 292): la prenotazione resta, e il motivo lo dice
	if _, err := p.notte(); err == nil || !strings.Contains(err.Error(), apparecchio.ErrFileMancante.Error()) || len(p.eventi) != 0 {
		t.Fatalf("senza file: %v", err)
	}
	if pr, _ := p.leggiPrenotazione(t); !pr.Attiva() || pr.UltimoTentativo == nil || !strings.Contains(pr.UltimoTentativo.Motivo, p.config) {
		t.Fatalf("senza file: %+v", pr.UltimoTentativo)
	}
	if err := os.WriteFile(p.config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.notte(); err == nil || !strings.Contains(err.Error(), "non è configurata") {
		t.Fatalf("vuota: %v", err)
	}
	if ambienteVeroAggiorna("1.4.0").chiavettaNotte != chiavettaDellUnità {
		t.Fatal("la chiavetta di produzione non è quella dell'unità")
	}
}

// Rilettura sotto il lucchetto: il titolare annulla fra la prima lettura e il lucchetto → niente.
func TestNotteAnnullataPrimaDelLucchetto(t *testing.T) {
	p := nuovaProvaNotte(t)
	vecchio := primaDelLucchettoNotte
	t.Cleanup(func() { primaDelLucchettoNotte = vecchio })
	primaDelLucchettoNotte = func() {
		if err := os.Remove(p.file); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := p.notte(); err != nil || !strings.Contains(out, "Nessuna operazione prenotata") {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(p.eventi) != 0 || giornale.Leggi(p.dati).Stato != giornale.Nessuna {
		t.Fatalf("partito: %v", p.eventi)
	}
}

// Senza lucchetto (occupato) notte non scrive: la prenotazione che serve ha cambiato intanto resta com'è.
func TestNotteNonCopreUnaPrenotazioneNuova(t *testing.T) {
	p := nuovaProvaNotte(t)
	l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	vecchio := primaDelLucchettoNotte
	t.Cleanup(func() { primaDelLucchettoNotte = vecchio })
	primaDelLucchettoNotte = func() {
		pr, _ := p.leggiPrenotazione(t)
		pr.Utente = "altro@example.com"
		if err := prenotazione.Scrivi(p.file, pr); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.notte(); err == nil || !strings.Contains(err.Error(), "in uso") {
		t.Fatalf("%v", err)
	}
	if pr, _ := p.leggiPrenotazione(t); pr.Utente != "altro@example.com" || pr.UltimoTentativo != nil {
		t.Fatalf("riscritta: %+v", pr)
	}
}

// Una prenotazione illeggibile non si esegue e non si tocca: uscita 1.
func TestNotteIlleggibile(t *testing.T) {
	p := nuovaProvaNotte(t)
	if err := os.WriteFile(p.file, []byte(`{"formato":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "non si legge") {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(p.file); string(b) != `{"formato":1}` || len(p.eventi) != 0 {
		t.Fatalf("toccato: %s %v", b, p.eventi)
	}
}

// Root: rifiutato prima di leggere qualsiasi cosa.
func TestNotteRoot(t *testing.T) {
	p := nuovaProvaNotte(t)
	prima, _ := os.ReadFile(p.file)
	p.a.uid = func() int { return 0 }
	if _, err := p.notte(); !errors.Is(err, errRoot) {
		t.Fatalf("%v", err)
	}
	if dopo, _ := os.ReadFile(p.file); string(dopo) != string(prima) || len(p.eventi) != 0 {
		t.Fatal("toccato qualcosa")
	}
}

// gestrip notte non prende argomenti.
func TestArgomentiDiNotte(t *testing.T) {
	if err := argomentiNotte(nil); err != nil {
		t.Fatal(err)
	}
	for _, a := range [][]string{{"x"}, {"-db", "y"}, {""}} {
		if err := argomentiNotte(a); err == nil {
			t.Errorf("%q accettati", a)
		}
	}
}

// La chiavetta dell'unità scritta con spazi intorno è la stessa: il giro parte e non rimanda. (Con la barra finale
// no: la lettura del file dell'apparecchio la rifiuta prima, «senza barra finale», e notte rimanda.)
func TestNotteChiavettaDellUnitàScrittaDiversa(t *testing.T) {
	for _, c := range []string{" /mnt/chiavetta-inventata "} {
		t.Run(fmt.Sprintf("%q", c), func(t *testing.T) {
			p := nuovaProvaNotte(t)
			if err := os.WriteFile(p.config, []byte("backup_chiavetta = "+c+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			p.aiutante = func(t *testing.T, pa *provaAggiorna) {
				pa.leggiRichiesta(t)
				pa.scambia(t, "1.5.0")
				registraEsito(t, pa.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
			}
			out, err := p.notte()
			if err != nil || strings.Contains(out, "non partito") || len(p.eventi) == 0 {
				t.Fatalf("%v, eventi %v\n%s", err, p.eventi, out)
			}
			if _, presente := p.leggiPrenotazione(t); presente {
				t.Fatal("prenotazione rimasta")
			}
		})
	}
}

// Il giornale che diventa fermo dopo il controllo sotto il lucchetto (dentro l'impronta del manifest) arriva a esegui,
// che lo rifiuta con *giornale.ErrFermo: la prenotazione decade con motivoGiornaleFermo e non viene rimandata.
func TestNotteGiornaleFermoDuranteEsegui(t *testing.T) {
	p := nuovaProvaNotte(t)
	vecchia := improntaManifest
	t.Cleanup(func() { improntaManifest = vecchia })
	improntaManifest = func(cartella string) (string, error) {
		l, err := giornale.Prendi(p.dati)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := giornale.IniziaConId(l, p.orologio, operazioneAggiornamento, "1.4.0", "1.5.0", idAggiorna, passiAggiornamento); err != nil {
			t.Fatal(err)
		}
		_ = l.Rilascia() // senza Fine: «interrotta», giornale fermo
		return vecchia(cartella)
	}
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || strings.Contains(err.Error(), "non partito") {
		t.Fatalf("%v\n%s", err, out)
	}
	pr, presente := p.leggiPrenotazione(t)
	if !presente || pr.Attiva() || pr.Decaduta.Motivo != motivoGiornaleFermo || pr.UltimoTentativo != nil {
		t.Fatalf("%+v %+v", pr.Decaduta, pr.UltimoTentativo)
	}
	if len(p.eventi) != 0 {
		t.Fatalf("eventi %v", p.eventi)
	}
}
