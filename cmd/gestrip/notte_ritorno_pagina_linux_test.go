package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
	"github.com/L0cutus/gestrip/internal/web"
)

// Il ritorno prenotato in serve (slice 215b, D-231): prenotare e annullare dalla pagina «Torna alla versione di
// prima» (file, lucchetto dei download, controllo del marcatore al POST, audit con i conteggi), una prenotazione alla
// volta, e lo stato che la pagina legge.

// provaRitornoServe: il torna-indietro di nuovaProvaTorna con la copia vera (per i conteggi), un evento dopo
// l'aggiornamento, la versione di prima con il marcatore e il ritorno di serve sul database vero.
func provaRitornoServe(t *testing.T) (*provaRitorno, *ritornoDiServe, *db.DB) {
	t.Helper()
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	eventoDopo(t, d)
	binarioDiPrima(t, p.radice, "1.4.0", true)
	p.a.chiavettaNotte = "/mnt/chiavetta-inventata"
	s := &prenotazioneDiServe{dati: p.dati, d: d, orologio: p.orologio, pronto: func() (string, bool) { return "", false }}
	return &provaRitorno{provaAggiorna: p, file: prenotazione.Percorso(p.dati)}, &ritornoDiServe{prenotazioni: s, torna: anteprimaDi(p, d)}, d
}

// vistoProva è il ritorno che la pagina mostra con provaRitornoServe (i campi nascosti del modulo).
var vistoProva = web.RitornoVisto{Riferimento: idAggiorna, DiPrima: "1.4.0"}

// datiAudit dà il campo dati dell'ultima riga con l'azione.
func datiAudit(t *testing.T, d *db.DB, azione string) string {
	t.Helper()
	var dati string
	if err := d.Lettura.QueryRow(`SELECT dati FROM eventi_audit WHERE azione = ? ORDER BY id DESC LIMIT 1`, azione).Scan(&dati); err != nil {
		t.Fatal(err)
	}
	return dati
}

// Prenota: il file del ritorno (riferimento, versioni, chi e quando), la cartella dei download creata per il suo
// lucchetto, la riga updates.rollback_booked con id la versione attuale e i conteggi mostrati; lo stato per la
// pagina; annulla: file tolto e updates.rollback_booking_cancelled; una seconda volta niente da annullare.
func TestPrenotaRitornoDiServe(t *testing.T) {
	p, r, d := provaRitornoServe(t)
	ctx := context.Background()
	diPrima, _, err := r.Prenota(ctx, titolareProva, vistoProva)
	if err != nil || diPrima != "1.4.0" {
		t.Fatalf("%q %v", diPrima, err)
	}
	pr, presente := p.leggiPrenotazione(t)
	if !presente || !pr.Attiva() || pr.Operazione != prenotazione.OperazioneTornaIndietro || pr.Riferimento != idAggiorna ||
		pr.Attuale != "1.5.0" || pr.DiPrima != "1.4.0" || pr.Utente != titolareProva.Attore || !pr.Quando.Equal(p.orologio.Adesso()) {
		t.Fatalf("%+v", pr)
	}
	if fi, err := os.Lstat(cartellaDownload(p.dati)); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Fatalf("cartella dei download: %v %v", fi, err)
	}
	if righe := righeAudit(t, d, azioneRitornoPrenotato); len(righe) != 1 || righe[0] != "titolare@example.com 1.5.0" {
		t.Fatalf("audit %v", righe)
	}
	dati := datiAudit(t, d, azioneRitornoPrenotato)
	for _, c := range []string{`"version":"1.5.0"`, `"previous_version":"1.4.0"`, `"reference":"` + idAggiorna + `"`,
		`"events_after":1`, `"what":"buste"`, `"now":`, `"before":`} {
		if !strings.Contains(dati, c) {
			t.Errorf("dati dell'audit senza %s: %s", c, dati)
		}
	}
	st := r.Stato(ctx)
	if st == nil || st.Operazione != prenotazione.OperazioneTornaIndietro || st.Versione != "1.5.0" || st.DiPrima != "1.4.0" ||
		st.Utente != titolareProva.Attore || st.Problema != "" {
		t.Fatalf("stato %+v", st)
	}
	if err := r.Annulla(ctx, titolareProva); err != nil {
		t.Fatal(err)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta")
	}
	if righe := righeAudit(t, d, azioneRitornoAnnullato); len(righe) != 1 || righe[0] != "titolare@example.com 1.5.0" {
		t.Fatalf("audit %v", righe)
	}
	if dati := datiAudit(t, d, azioneRitornoAnnullato); !strings.Contains(dati, `"previous_version":"1.4.0"`) ||
		!strings.Contains(dati, `"lapsed":false`) {
		t.Fatalf("dati %s", dati)
	}
	if err := r.Annulla(ctx, titolareProva); !errors.Is(err, prenotazione.ErrNessuna) {
		t.Fatalf("seconda volta: %v", err)
	}
	if r.Stato(ctx) != nil {
		t.Fatal("stato senza prenotazione")
	}
}

// Rifiuti senza scrivere niente (né file né audit): versione di prima senza il marcatore, che non si lancia, niente
// da disfare, conteggi non riusciti, cartella dei download in uso, prenotazione illeggibile, ritorno già prenotato,
// aggiornamento prenotato.
func TestPrenotaRitornoRifiuti(t *testing.T) {
	scrivi := func(pr prenotazione.Prenotazione) func(t *testing.T, p *provaRitorno) func() {
		return func(t *testing.T, p *provaRitorno) func() {
			if err := prenotazione.Scrivi(p.file, pr); err != nil {
				t.Fatal(err)
			}
			return nil
		}
	}
	aggiorna := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: "1.6.0",
		SHA256: strings.Repeat("ab", 32), Utente: "titolare@example.com", Quando: oraChiusa}
	niente := func(*testing.T, *provaRitorno) func() { return nil }
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaRitorno) func()
		err     error
		visto   *web.RitornoVisto
	}{
		// Secondo giro: il POST prenota il ritorno che il titolare ha visto, se no niente.
		{"riferimento visto diverso", niente, prenotazione.ErrNonDisfacibile,
			&web.RitornoVisto{Riferimento: strings.Repeat("e", 32), DiPrima: "1.4.0"}},
		{"versione di prima vista diversa", niente, prenotazione.ErrNonDisfacibile,
			&web.RitornoVisto{Riferimento: idAggiorna, DiPrima: "1.3.0"}},
		{"niente visto", niente, prenotazione.ErrNonDisfacibile, &web.RitornoVisto{}},
		{"versione di prima senza il marcatore", func(t *testing.T, p *provaRitorno) func() {
			binarioDiPrima(t, p.radice, "1.4.0", false)
			return nil
		}, prenotazione.ErrSenzaMarcatore, nil},
		{"versione di prima che non si lancia", func(t *testing.T, p *provaRitorno) func() {
			if err := os.Chmod(scambio.BinarioDi(p.radice, "1.4.0"), 0o644); err != nil {
				t.Fatal(err)
			}
			return nil
		}, prenotazione.ErrDiPrimaNonVa, nil},
		// Terzo giro: la versione di prima che non può tornare da sola (il tecnico), non «riprova».
		{"versione di prima che dice un'altra versione", func(t *testing.T, p *provaRitorno) func() {
			scriviProgramma(t, p, "#!/bin/sh\necho 1.4.1\necho 'sa: torna-indietro-1'\necho 'sa: torna-indietro-2'\n")
			return nil
		}, prenotazione.ErrDiPrimaNonVa, nil},
		{"programma della versione di prima sparito", func(t *testing.T, p *provaRitorno) func() {
			if err := os.Remove(scambio.BinarioDi(p.radice, "1.4.0")); err != nil {
				t.Fatal(err)
			}
			return nil
		}, prenotazione.ErrDiPrimaNonVa, nil},
		{"versione di prima con un'uscita strana", func(t *testing.T, p *provaRitorno) func() {
			scriviProgramma(t, p, "#!/bin/sh\necho 1.4.0\necho 'ciao mondo'\n")
			return nil
		}, prenotazione.ErrDiPrimaNonVa, nil},
		{"niente da disfare", func(t *testing.T, p *provaRitorno) func() {
			if err := os.RemoveAll(filepath.Join(p.dati, scambio.CartellaCopie)); err != nil {
				t.Fatal(err)
			}
			return nil
		}, prenotazione.ErrNonDisfacibile, nil},
		{"conteggi non riusciti", func(t *testing.T, _ *provaRitorno) func() {
			vecchio := contaPerdite
			contaPerdite = func(context.Context, *sql.DB, string) (tornaindietro.Perdite, error) {
				return tornaindietro.Perdite{}, errors.New("disco")
			}
			return func() { contaPerdite = vecchio }
		}, prenotazione.ErrNonDisfacibile, nil},
		{"cartella dei download in uso", func(t *testing.T, p *provaRitorno) func() {
			if err := os.Mkdir(cartellaDownload(p.dati), 0o700); err != nil {
				t.Fatal(err)
			}
			l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Close() }
		}, prenotazione.ErrInUso, nil},
		{"prenotazione illeggibile", func(t *testing.T, p *provaRitorno) func() {
			if err := os.WriteFile(p.file, []byte("rotta"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, prenotazione.ErrIlleggibile, nil},
		{"ritorno già prenotato", scrivi(ritornoPrenotato()), prenotazione.ErrGiàPrenotata, nil},
		{"aggiornamento prenotato", scrivi(aggiorna), prenotazione.ErrAltraOperazione, nil},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p, r, d := provaRitornoServe(t)
			if f := c.prepara(t, p); f != nil {
				defer f()
			}
			prima, _ := os.ReadFile(p.file)
			visto := vistoProva
			if c.visto != nil {
				visto = *c.visto
			}
			_, _, err := r.Prenota(context.Background(), titolareProva, visto)
			if err == nil || (c.err != nil && !errors.Is(err, c.err)) {
				t.Fatalf("%v", err)
			}
			if dopo, _ := os.ReadFile(p.file); string(dopo) != string(prima) {
				t.Fatalf("file cambiato: %q", dopo)
			}
			if righe := righeAudit(t, d, azioneRitornoPrenotato); len(righe) != 0 {
				t.Fatalf("audit %v", righe)
			}
		})
	}
}

// Una prenotazione alla volta, nei due versi, senza sostituzioni silenziose; una decaduta dell'altra operazione si
// sostituisce; annullare l'operazione che non è quella prenotata non toglie niente.
func TestUnaPrenotazioneAllaVolta(t *testing.T) {
	ctx := context.Background()
	// Il ritorno prenotato blocca l'aggiornamento (prenotazione e annullamento).
	n, s, d := provaPrenota(t)
	if err := prenotazione.Scrivi(n.file, ritornoPrenotato()); err != nil {
		t.Fatal(err)
	}
	prima, _ := os.ReadFile(n.file)
	if _, err := s.Prenota(ctx, "1.5.0", titolareProva); !errors.Is(err, prenotazione.ErrAltraOperazione) {
		t.Fatalf("aggiorna sopra il ritorno: %v", err)
	}
	if err := s.Annulla(ctx, titolareProva); !errors.Is(err, prenotazione.ErrAltraOperazione) {
		t.Fatalf("annulla aggiorna sul ritorno: %v", err)
	}
	if dopo, _ := os.ReadFile(n.file); string(dopo) != string(prima) {
		t.Fatal("ritorno toccato")
	}
	if righe := righeAudit(t, d, "updates.booked"); len(righe) != 0 {
		t.Fatalf("audit %v", righe)
	}
	// Il ritorno decaduto si sostituisce con l'aggiornamento.
	dec := ritornoPrenotato()
	dec.Decaduta = &prenotazione.Tentativo{Quando: oraChiusa, Motivo: "copia sparita"}
	if err := prenotazione.Scrivi(n.file, dec); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Prenota(ctx, "1.5.0", titolareProva); err != nil {
		t.Fatalf("aggiorna sopra il ritorno decaduto: %v", err)
	}
	if pr, _ := n.leggiPrenotazione(t); pr.Operazione != prenotazione.OperazioneAggiorna || !pr.Attiva() {
		t.Fatalf("%+v", pr)
	}

	// L'aggiornamento prenotato blocca l'annullamento del ritorno; decaduto, si sostituisce con il ritorno.
	p, r, _ := provaRitornoServe(t)
	agg := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: "1.6.0",
		SHA256: strings.Repeat("ab", 32), Utente: "titolare@example.com", Quando: oraChiusa}
	if err := prenotazione.Scrivi(p.file, agg); err != nil {
		t.Fatal(err)
	}
	if err := r.Annulla(ctx, titolareProva); !errors.Is(err, prenotazione.ErrAltraOperazione) {
		t.Fatalf("annulla il ritorno sull'aggiornamento: %v", err)
	}
	if _, presente := p.leggiPrenotazione(t); !presente {
		t.Fatal("aggiornamento tolto")
	}
	agg.Decaduta = &prenotazione.Tentativo{Quando: oraChiusa, Motivo: "pacchetto sparito"}
	if err := prenotazione.Scrivi(p.file, agg); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Prenota(ctx, titolareProva, vistoProva); err != nil {
		t.Fatalf("ritorno sopra l'aggiornamento decaduto: %v", err)
	}
	if pr, _ := p.leggiPrenotazione(t); pr.Operazione != prenotazione.OperazioneTornaIndietro || !pr.Attiva() {
		t.Fatalf("%+v", pr)
	}
}

// Il marcatore si controlla solo al POST: lo stato e l'anteprima della pagina non lanciano la versione di prima.
func TestVisitaNonLanciaLaVersioneDiPrima(t *testing.T) {
	p, r, _ := provaRitornoServe(t)
	traccia := filepath.Join(t.TempDir(), "lanciata")
	bin := scambio.BinarioDi(p.radice, "1.4.0")
	corpo := "#!/bin/sh\necho x >> " + traccia + "\necho 1.4.0\necho 'sa: torna-indietro-1'\necho 'sa: torna-indietro-2'\n"
	if err := os.WriteFile(bin, []byte(corpo), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	r.Stato(ctx)
	r.torna.Anteprima(ctx)
	if _, err := os.Lstat(traccia); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("versione di prima lanciata da una visita")
	}
	if _, _, err := r.Prenota(ctx, titolareProva, vistoProva); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(traccia); err != nil || string(b) != "x\n" {
		t.Fatalf("al POST: %q %v", b, err)
	}
}

// Dalla pagina alla notte: il ritorno prenotato da serve è quello che gestrip notte esegue fino all'esito.
func TestPrenotaRitornoPoiNotte(t *testing.T) {
	p, r, d := provaRitornoServe(t)
	if _, _, err := r.Prenota(context.Background(), titolareProva, vistoProva); err != nil {
		t.Fatal(err)
	}
	if err := d.Chiudi(); err != nil { // come gestrip notte, che serve non tiene aperto
		t.Fatal(err)
	}
	p.aiutante = ritornatoDallAiutante
	p.orologio.Sposta(time.Hour) // le 23:00 di Roma
	if out, err := p.notte(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta")
	}
}

// La pagina Aggiornamenti legge anche il ritorno prenotato: operazione, versioni, chi.
func TestPaginaAggiornamentiLeggeIlRitorno(t *testing.T) {
	p := nuovaProvaRitorno(t)
	st := paginaDi(p.provaAggiorna, nil).Stato(context.Background())
	pr := st.Prenotazione
	if pr == nil || pr.Operazione != prenotazione.OperazioneTornaIndietro || pr.Versione != "1.5.0" || pr.DiPrima != "1.4.0" ||
		pr.Utente != "titolare@example.com" || pr.Problema != "" {
		t.Fatalf("%+v", pr)
	}
}
