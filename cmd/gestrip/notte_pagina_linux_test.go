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

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// La prenotazione di serve (slice 213b, D-229): file, lucchetto dei download, audit; e la parte della pagina che la
// legge.

var titolareProva = audit.Contesto{Attore: "titolare@example.com"}

// provaPrenota è la prova di notte senza prenotazione scritta, con la prenotazione di serve sul database vero e la
// 1.5.0 pronta.
func provaPrenota(t *testing.T) (*provaNotte, *prenotazioneDiServe, *db.DB) {
	t.Helper()
	p := nuovaProvaNotte(t)
	if err := os.Remove(p.file); err != nil {
		t.Fatal(err)
	}
	d, err := db.Apri(p.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	s := &prenotazioneDiServe{dati: p.dati, d: d, orologio: p.orologio,
		pronto: func() (string, bool) { return "1.5.0", true }}
	return p, s, d
}

// righeAudit dà le righe dell'audit con l'azione, come «attore id».
func righeAudit(t *testing.T, d *db.DB, azione string) []string {
	t.Helper()
	rows, err := d.Lettura.Query(`SELECT attore, id_risorsa FROM eventi_audit WHERE azione = ? AND risorsa = 'update' ORDER BY id`, azione)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var r []string
	for rows.Next() {
		var a, id string
		if err := rows.Scan(&a, &id); err != nil {
			t.Fatal(err)
		}
		r = append(r, a+" "+id)
	}
	return r
}

// Prenota: il file con la versione pronta, l'impronta del suo manifest, chi e quando, e la riga updates.booked; annulla:
// file tolto e riga updates.booking_cancelled; una seconda volta: niente da annullare.
func TestPrenotaEAnnullaDiServe(t *testing.T) {
	p, s, d := provaPrenota(t)
	ctx := context.Background()
	if _, err := s.Prenota(ctx, "1.5.0", titolareProva); err != nil {
		t.Fatal(err)
	}
	pr, presente := p.leggiPrenotazione(t)
	sha, _ := prenotazione.ImprontaManifest(p.pacchetto)
	if !presente || !pr.Attiva() || pr.Versione != "1.5.0" || pr.SHA256 != sha || pr.Utente != titolareProva.Attore ||
		!pr.Quando.Equal(p.orologio.Adesso()) || pr.Operazione != prenotazione.OperazioneAggiorna {
		t.Fatalf("%+v", pr)
	}
	if r := righeAudit(t, d, "updates.booked"); len(r) != 1 || r[0] != "titolare@example.com 1.5.0" {
		t.Fatalf("audit %v", r)
	}
	var dati string
	if err := d.Lettura.QueryRow(`SELECT dati FROM eventi_audit WHERE azione = 'updates.booked'`).Scan(&dati); err != nil ||
		!strings.Contains(dati, `"sha256":"`+sha+`"`) || !strings.Contains(dati, `"version":"1.5.0"`) {
		t.Fatalf("dati dell'audit %s %v", dati, err)
	}
	if err := s.Annulla(ctx, titolareProva); err != nil {
		t.Fatal(err)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta")
	}
	if r := righeAudit(t, d, "updates.booking_cancelled"); len(r) != 1 || r[0] != "titolare@example.com 1.5.0" {
		t.Fatalf("audit %v", r)
	}
	if err := s.Annulla(ctx, titolareProva); !errors.Is(err, prenotazione.ErrNessuna) {
		t.Fatalf("seconda volta: %v", err)
	}
	if r := righeAudit(t, d, "updates.booking_cancelled"); len(r) != 1 {
		t.Fatalf("audit in più: %v", r)
	}
}

// Rifiuti senza scrivere niente (né file né audit): versione non più pronta, nessuna versione pronta, cartella dei
// download sotto lucchetto, pacchetto sparito, prenotazione illeggibile, database che non si scrive.
func TestPrenotaDiServeRifiuti(t *testing.T) {
	casi := []struct {
		nome     string
		prepara  func(t *testing.T, p *provaNotte, s *prenotazioneDiServe, d *db.DB) func()
		versione string
		err      error
	}{
		{"versione diversa da quella pronta", nil, "1.4.9", prenotazione.ErrNonPronta},
		{"nessuna versione pronta", func(_ *testing.T, _ *provaNotte, s *prenotazioneDiServe, _ *db.DB) func() {
			s.pronto = func() (string, bool) { return "", false }
			return nil
		}, "1.5.0", prenotazione.ErrNonPronta},
		{"cartella dei download in uso", func(t *testing.T, p *provaNotte, _ *prenotazioneDiServe, _ *db.DB) func() {
			l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Close() }
		}, "1.5.0", prenotazione.ErrInUso},
		{"pacchetto sparito", func(t *testing.T, p *provaNotte, _ *prenotazioneDiServe, _ *db.DB) func() {
			if err := os.RemoveAll(p.pacchetto); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "1.5.0", prenotazione.ErrNonPronta},
		{"prenotazione illeggibile", func(t *testing.T, p *provaNotte, _ *prenotazioneDiServe, _ *db.DB) func() {
			if err := os.WriteFile(p.file, []byte("rotta"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "1.5.0", prenotazione.ErrIlleggibile},
		{"database chiuso", func(t *testing.T, _ *provaNotte, _ *prenotazioneDiServe, d *db.DB) func() {
			if err := d.Chiudi(); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "1.5.0", nil},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p, s, d := provaPrenota(t)
			if c.prepara != nil {
				if f := c.prepara(t, p, s, d); f != nil {
					defer f()
				}
			}
			prima, _ := os.ReadFile(p.file)
			_, err := s.Prenota(context.Background(), c.versione, titolareProva)
			if err == nil || (c.err != nil && !errors.Is(err, c.err)) {
				t.Fatalf("%v", err)
			}
			if dopo, _ := os.ReadFile(p.file); string(dopo) != string(prima) {
				t.Fatalf("file cambiato: %q", dopo)
			}
			if c.nome != "database chiuso" {
				if r := righeAudit(t, d, "updates.booked"); len(r) != 0 {
					t.Fatalf("audit %v", r)
				}
			}
		})
	}
	// Annulla con la prenotazione illeggibile o la cartella in uso: niente tolto.
	p, s, _ := provaPrenota(t)
	if err := os.WriteFile(p.file, []byte("rotta"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Annulla(context.Background(), titolareProva); !errors.Is(err, prenotazione.ErrIlleggibile) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Lstat(p.file); err != nil {
		t.Fatal("tolta")
	}
}

// Dalla pagina alla notte: la prenotazione fatta da serve è quella che gestrip notte esegue fino all'esito.
func TestPrenotaPoiNotte(t *testing.T) {
	p, s, _ := provaPrenota(t)
	if _, err := s.Prenota(context.Background(), "1.5.0", titolareProva); err != nil {
		t.Fatal(err)
	}
	p.aiutante = func(t *testing.T, pa *provaAggiorna) {
		pa.leggiRichiesta(t)
		pa.scambia(t, "1.5.0")
		registraEsito(t, pa.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
	}
	p.orologio.Sposta(time.Hour) // le 23:00 di Roma
	if out, err := p.notte(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, presente := p.leggiPrenotazione(t); presente {
		t.Fatal("prenotazione rimasta")
	}
}

// La pagina legge la prenotazione: valida con l'ultimo tentativo, decaduta, illeggibile (problema, mai il contenuto).
func TestPaginaLeggeLaPrenotazione(t *testing.T) {
	p := nuovaProvaNotte(t)
	pag := paginaDi(p.provaAggiorna, nil)
	st := pag.Stato(context.Background())
	if st.Prenotazione == nil || st.Prenotazione.Versione != "1.5.0" || st.Prenotazione.Utente != "titolare@example.com" ||
		st.Prenotazione.Problema != "" || st.Prenotazione.UltimoTentativo != nil || st.Prenotazione.Decaduta != nil {
		t.Fatalf("%+v", st.Prenotazione)
	}
	pr, _ := p.leggiPrenotazione(t)
	pr.UltimoTentativo = &prenotazione.Tentativo{Quando: oraChiusa, Motivo: "chiavetta assente"}
	pr.Decaduta = &prenotazione.Tentativo{Quando: oraChiusa.Add(24 * time.Hour), Motivo: "pacchetto sparito"}
	if err := prenotazione.Scrivi(p.file, pr); err != nil {
		t.Fatal(err)
	}
	st = pag.Stato(context.Background())
	if st.Prenotazione.UltimoTentativo.Motivo != "chiavetta assente" || st.Prenotazione.Decaduta.Motivo != "pacchetto sparito" {
		t.Fatalf("%+v", st.Prenotazione)
	}
	if err := os.WriteFile(p.file, []byte(`{"formato":9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st = pag.Stato(context.Background())
	if st.Prenotazione == nil || st.Prenotazione.Problema != "la prenotazione per la notte "+
		"(aggiornamento o ritorno) non si legge: finché resta così non parte niente. Chiedi a chi ti aiuta con GestRip" || st.Prenotazione.Versione != "" {
		t.Fatalf("%+v", st.Prenotazione)
	}
	if err := os.Remove(p.file); err != nil {
		t.Fatal(err)
	}
	if st = pag.Stato(context.Background()); st.Prenotazione != nil {
		t.Fatalf("senza file: %+v", st.Prenotazione)
	}
}

// Il commit dell'audit che non riesce: il file torna com'era (tolto se non c'era, i byte di prima se c'era).
func TestPrenotaCommitNonRiuscito(t *testing.T) {
	vecchio := commitPrenotazione
	t.Cleanup(func() { commitPrenotazione = vecchio })
	p, s, d := provaPrenota(t)
	commitPrenotazione = func(tx *sql.Tx) error {
		_ = tx.Rollback()
		return errors.New("commit finto rotto")
	}
	if _, err := s.Prenota(context.Background(), "1.5.0", titolareProva); err == nil {
		t.Fatal("nessun errore")
	}
	if _, err := os.Lstat(p.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file rimasto senza audit: %v", err)
	}
	commitPrenotazione = vecchio
	if _, err := s.Prenota(context.Background(), "1.5.0", titolareProva); err != nil {
		t.Fatal(err)
	}
	prima, _ := os.ReadFile(p.file)
	commitPrenotazione = func(tx *sql.Tx) error {
		_ = tx.Rollback()
		return errors.New("commit finto rotto")
	}
	if err := s.Annulla(context.Background(), titolareProva); err == nil {
		t.Fatal("nessun errore")
	}
	if dopo, _ := os.ReadFile(p.file); string(dopo) != string(prima) {
		t.Fatalf("file non rimesso: %q", dopo)
	}
	if r := righeAudit(t, d, "updates.booking_cancelled"); len(r) != 0 {
		t.Fatalf("audit %v", r)
	}
}

// Una prenotazione che non si apre per i permessi (non «illeggibile»): Prenota rifiuta con un errore che non è
// ErrIlleggibile (la pagina dice «non riuscita») e non la sovrascrive.
func TestPrenotaPrenotazioneNonApribile(t *testing.T) {
	p, s, _ := provaPrenota(t)
	if _, err := s.Prenota(context.Background(), "1.5.0", titolareProva); err != nil {
		t.Fatal(err)
	}
	prima, _ := os.ReadFile(p.file)
	if err := os.Chmod(p.file, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p.file, 0o600) })
	_, err := s.Prenota(context.Background(), "1.5.0", titolareProva)
	if err == nil || errors.Is(err, prenotazione.ErrIlleggibile) || errors.Is(err, prenotazione.ErrNonPronta) {
		t.Fatalf("%v", err)
	}
	_ = os.Chmod(p.file, 0o600)
	if dopo, _ := os.ReadFile(p.file); string(dopo) != string(prima) {
		t.Fatal("sovrascritta")
	}
}

// Prenota una versione che non è quella pronta anche se la sua cartella c'è nei download: ErrNonPronta, nessun file
// e nessuna riga d'audit (il confronto con pronto() non è coperto dall'impronta del manifest).
func TestPrenotaDiServeVersioneDiversa(t *testing.T) {
	p, s, d := provaPrenota(t)
	altra := filepath.Join(filepath.Dir(p.pacchetto), "1.4.9")
	if err := os.CopyFS(altra, os.DirFS(p.pacchetto)); err != nil {
		t.Fatal(err)
	}
	if _, err := prenotazione.ImprontaManifest(altra); err != nil {
		t.Fatalf("la cartella della 1.4.9 non si legge: %v", err)
	}
	if _, err := s.Prenota(context.Background(), "1.4.9", titolareProva); !errors.Is(err, prenotazione.ErrNonPronta) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Lstat(p.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file scritto: %v", err)
	}
	if r := righeAudit(t, d, "updates.booked"); len(r) != 0 {
		t.Fatalf("audit %v", r)
	}
}
