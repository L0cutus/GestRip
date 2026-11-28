package buste

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// La durata del cestino (slice 138, Trash.Config.put/2 dello standalone, trash_test.exs «the window is the owner's»).

func testoGiorni(s string) ValoreGiorniCestino {
	return ValoreGiorniCestino{Mandato: true, Testo: true, Valore: s}
}

// statoDurata è la riga dell'impostazione («valore|aggiornata_il», «assente» senza riga) e le righe trash.configured.
func statoDurata(t *testing.T, b *Buste, d *db.DB) (string, []string) {
	t.Helper()
	riga := "assente"
	if n := valore(t, d, `SELECT count(*) FROM impostazioni WHERE chiave = 'trash.retention_days'`); n != int64(0) {
		riga = valore(t, d, `SELECT valore || '|' || aggiornata_il FROM impostazioni WHERE chiave = 'trash.retention_days'`).(string)
	}
	return riga, righeAudit(t, b, "trash.configured")
}

// inventario: RIP-S-54, ADM-14
// Un salvataggio accettato: la chiave scritta come intero (Integer.to_string), la lettura di GiorniCestino (quella di
// scheda e pagina /cestino) che dà il valore nuovo, trash.configured dell'autore con «changed». Lo stesso valore di
// nuovo: niente scritto, ma una riga nuova con «changed» vuoto. Un campo non mandato tiene il valore.
func TestSalvaGiorniCestino(t *testing.T) {
	b, d, o := prova(t)
	adesso := time.Date(2026, 11, 28, 9, 30, 0, 0, time.UTC)
	o.Imposta(adesso)
	if r, err := b.SalvaGiorniCestino(ctx, testoGiorni("+007"), chi); r != "" || err != nil {
		t.Fatalf("7: %q %v", r, err)
	}
	riga, aa := statoDurata(t, b, d)
	if want := "7|" + adesso.Format(db.FormatoIstante); riga != want {
		t.Errorf("riga = %q, attesa %q", riga, want)
	}
	if g, _ := b.GiorniCestino(ctx); g != 7 {
		t.Errorf("letti %d", g)
	}
	if len(aa) != 1 || aa[0] != `config|{"changed":["retention_days"]}` {
		t.Errorf("audit: %v", aa)
	}
	if v := valore(t, d, `SELECT attore || '|' || ip || '|' || risorsa || '|' || esito FROM eventi_audit WHERE azione = 'trash.configured'`); v != "titolare@esempio.test|203.0.113.7|trash|ok" {
		t.Errorf("riga d'audit: %v", v)
	}
	o.Imposta(adesso.Add(time.Hour))
	for i, v := range []ValoreGiorniCestino{testoGiorni("7"), {}} {
		if r, err := b.SalvaGiorniCestino(ctx, v, chi); r != "" || err != nil {
			t.Fatalf("%d: %q %v", i, r, err)
		}
		riga2, aa := statoDurata(t, b, d)
		if riga2 != riga {
			t.Errorf("%d: senza cambi la riga è cambiata: %q", i, riga2)
		}
		if len(aa) != 2+i || aa[1+i] != `config|{"changed":[]}` {
			t.Errorf("%d: audit senza cambi: %v", i, aa)
		}
	}
	// I bordi accettati.
	for _, c := range []struct {
		v string
		g int64
	}{{"1", 1}, {"365", 365}, {"30", 30}} {
		if r, err := b.SalvaGiorniCestino(ctx, testoGiorni(c.v), chi); r != "" || err != nil {
			t.Fatalf("%s: %q %v", c.v, r, err)
		}
		if g, _ := b.GiorniCestino(ctx); g != c.g {
			t.Errorf("%s: letti %d", c.v, g)
		}
	}
}

// inventario: RIP-S-54
// I rifiuti con i testi dello standalone, senza scrivere niente (né la chiave né l'audit): fuori da 1–365 (anche oltre i
// 64 bit e negativi) «deve essere fra 1 e 365 giorni»; vuoto o di soli spazi «Campo obbligatorio.»; non un intero
// (spazi ai bordi, decimali, lettere, «1_0») o una lista «Valore non valido.».
func TestSalvaGiorniCestinoRifiuti(t *testing.T) {
	b, d, _ := prova(t)
	if r, err := b.SalvaGiorniCestino(ctx, testoGiorni("12"), chi); r != "" || err != nil {
		t.Fatal(r, err)
	}
	riga, aa := statoDurata(t, b, d)
	for _, c := range []struct {
		v    ValoreGiorniCestino
		atte string
	}{
		{testoGiorni("0"), "deve essere fra 1 e 365 giorni"}, {testoGiorni("366"), "deve essere fra 1 e 365 giorni"},
		{testoGiorni("-1"), "deve essere fra 1 e 365 giorni"}, {testoGiorni("99999999999999999999"), "deve essere fra 1 e 365 giorni"},
		{testoGiorni("-99999999999999999999"), "deve essere fra 1 e 365 giorni"},
		{testoGiorni(""), "Campo obbligatorio."}, {testoGiorni("   "), "Campo obbligatorio."}, {testoGiorni("\t\n"), "Campo obbligatorio."},
		{testoGiorni(" 45"), "Valore non valido."}, {testoGiorni("45 "), "Valore non valido."}, {testoGiorni("4.5"), "Valore non valido."},
		{testoGiorni("abc"), "Valore non valido."}, {testoGiorni("1_0"), "Valore non valido."}, {testoGiorni("0x1f"), "Valore non valido."},
		{testoGiorni("+"), "Valore non valido."}, {ValoreGiorniCestino{Mandato: true}, "Valore non valido."},
	} {
		if r, err := b.SalvaGiorniCestino(ctx, c.v, chi); r != c.atte || err != nil {
			t.Errorf("%+v: %q %v, atteso %q", c.v, r, err, c.atte)
		}
		if riga2, aa2 := statoDurata(t, b, d); riga2 != riga || len(aa2) != len(aa) {
			t.Errorf("%+v: scritto qualcosa: %q %v", c.v, riga2, aa2)
		}
	}
}

// inventario: RIP-S-54
// Un valore salvato rovinato si legge 30 (la lettura della 136): salvare 30 sopra di lui non è un cambio (niente
// scritto, audit con «changed» vuoto, come lo standalone); salvare un altro valore lo sostituisce.
func TestSalvaGiorniCestinoSopraRovinato(t *testing.T) {
	for _, rovinato := range []string{"abc", "0", "366", " 7", ""} {
		b, d, _ := prova(t)
		esegui(t, d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('trash.retention_days', ?, ?)`, rovinato, istanteProva)
		if g, _ := b.GiorniCestino(ctx); g != 30 {
			t.Errorf("%q: letti %d", rovinato, g)
		}
		if r, err := b.SalvaGiorniCestino(ctx, testoGiorni("30"), chi); r != "" || err != nil {
			t.Fatal(r, err)
		}
		if riga, aa := statoDurata(t, b, d); riga != rovinato+"|"+istanteProva || len(aa) != 1 || aa[0] != `config|{"changed":[]}` {
			t.Errorf("%q con 30: %q %v", rovinato, riga, aa)
		}
		if r, err := b.SalvaGiorniCestino(ctx, testoGiorni("9"), chi); r != "" || err != nil {
			t.Fatal(r, err)
		}
		if g, _ := b.GiorniCestino(ctx); g != 9 {
			t.Errorf("%q poi 9: letti %d", rovinato, g)
		}
	}
}

// inventario: RIP-S-54
// Tutto o niente: senza autore, con l'audit guasto o con un guasto prima del commit il valore resta quello di prima.
func TestSalvaGiorniCestinoTuttoONiente(t *testing.T) {
	b, d, _ := prova(t)
	fermo := func(nome string) {
		t.Helper()
		// Una transazione lasciata aperta da un errore (senza il Rollback) terrebbe l'unica connessione di scrittura:
		// la si chiede con un limite breve, così il test cade subito invece di aspettare i 10 minuti di go test.
		breve, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		conn, err := d.Scrittura.Conn(breve)
		if err != nil {
			t.Fatalf("%s: la scrittura è ancora occupata (transazione non chiusa): %v", nome, err)
		}
		_ = conn.Close()
		if riga, aa := statoDurata(t, b, d); riga != "assente" || len(aa) != 0 {
			t.Errorf("%s: scritto %q %v", nome, riga, aa)
		}
	}
	if _, err := b.SalvaGiorniCestino(ctx, testoGiorni("8"), audit.Contesto{}); err == nil {
		t.Error("senza autore: nessun errore")
	}
	fermo("senza autore")
	esegui(t, d, `CREATE TRIGGER niente_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'trash.configured' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if _, err := b.SalvaGiorniCestino(ctx, testoGiorni("8"), chi); err == nil {
		t.Error("audit guasto senza errore")
	}
	fermo("audit guasto")
	esegui(t, d, `DROP TRIGGER niente_audit`)
	guasto := errors.New("guasto prima del commit")
	b.primaDelCommit = func(*sql.Tx) error { return guasto }
	if _, err := b.SalvaGiorniCestino(ctx, testoGiorni("8"), chi); !errors.Is(err, guasto) {
		t.Errorf("prima del commit: %v", err)
	}
	fermo("prima del commit")
	b.primaDelCommit = nil
	if r, err := b.SalvaGiorniCestino(ctx, testoGiorni("8"), chi); r != "" || err != nil {
		t.Errorf("dopo: %q %v", r, err)
	}
	if g, _ := b.GiorniCestino(ctx); g != 8 {
		t.Errorf("dopo: letti %d", g)
	}
}
