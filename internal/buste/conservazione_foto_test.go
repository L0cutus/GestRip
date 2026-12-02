package buste

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// La conservazione delle foto, l'impostazione (slice 141, PhotoRetention.Config dello standalone, photo_retention_test.exs
// «defaults to twelve and twenty-four months and records only accepted changes», photo_retention_live_test.exs).

func mesiFoto(s string) ValoreMesiFoto { return ValoreMesiFoto{Mandato: true, Testo: true, Valore: s} }

func moduloFoto(c, e string) ModuloConservazioneFoto {
	return ModuloConservazioneFoto{Comprimi: mesiFoto(c), Elimina: mesiFoto(e)}
}

// statoConservazione sono le due righe dell'impostazione («valore|aggiornata_il», «assente» senza riga) e le righe
// photo_retention.configured.
func statoConservazione(t *testing.T, b *Buste, d *db.DB) ([2]string, []string) {
	t.Helper()
	var r [2]string
	for i, k := range []string{ChiaveMesiComprimiFoto, ChiaveMesiEliminaFoto} {
		r[i] = "assente"
		if n := valore(t, d, `SELECT count(*) FROM impostazioni WHERE chiave = ?`, k); n != int64(0) {
			r[i] = valore(t, d, `SELECT valore || '|' || aggiornata_il FROM impostazioni WHERE chiave = ?`, k).(string)
		}
	}
	return r, righeAudit(t, b, "photo_retention.configured")
}

func sogliFoto(t *testing.T, b *Buste) ConservazioneFoto {
	t.Helper()
	p, err := b.ConservazioneFoto(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// inventario: RIP-S-56, ADM-15
// Le basi 12 e 24; un salvataggio accettato scrive le due chiavi come interi (Integer.to_string), la lettura dà i valori
// nuovi, photo_retention.configured dell'autore con «changed», «previous» e «accepted». Gli stessi valori di nuovo:
// le chiavi si riscrivono (write/3 le scrive sempre) e c'è una riga con «changed» vuoto; un campo non mandato tiene il
// suo valore e l'altro cambia da solo.
func TestSalvaConservazioneFoto(t *testing.T) {
	b, d, o := prova(t)
	if p := sogliFoto(t, b); p != (ConservazioneFoto{12, 24}) {
		t.Errorf("basi: %+v", p)
	}
	adesso := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	o.Imposta(adesso)
	if e, err := b.SalvaConservazioneFoto(ctx, moduloFoto("+018", "030"), chi); !e.Nessuno() || err != nil {
		t.Fatalf("18 e 30: %+v %v", e, err)
	}
	ist := adesso.Format(db.FormatoIstante)
	righe, aa := statoConservazione(t, b, d)
	if righe != [2]string{"18|" + ist, "30|" + ist} {
		t.Errorf("righe: %v", righe)
	}
	if p := sogliFoto(t, b); p != (ConservazioneFoto{18, 30}) {
		t.Errorf("letti %+v", p)
	}
	if len(aa) != 1 || aa[0] != `config|{"accepted":{"compress_after_months":18,"delete_after_months":30},"changed":["compress_after_months","delete_after_months"],"previous":{"compress_after_months":12,"delete_after_months":24}}` {
		t.Errorf("audit: %v", aa)
	}
	if v := valore(t, d, `SELECT attore || '|' || ip || '|' || risorsa || '|' || esito FROM eventi_audit WHERE azione = 'photo_retention.configured'`); v != "titolare@esempio.test|203.0.113.7|photo_retention|ok" {
		t.Errorf("riga d'audit: %v", v)
	}
	// Gli stessi valori: le chiavi riscritte con l'ora nuova, «changed» vuoto.
	adesso = adesso.Add(time.Hour)
	o.Imposta(adesso)
	if e, err := b.SalvaConservazioneFoto(ctx, moduloFoto("18", "30"), chi); !e.Nessuno() || err != nil {
		t.Fatalf("di nuovo: %+v %v", e, err)
	}
	ist = adesso.Format(db.FormatoIstante)
	righe, aa = statoConservazione(t, b, d)
	if righe != [2]string{"18|" + ist, "30|" + ist} || len(aa) != 2 ||
		aa[1] != `config|{"accepted":{"compress_after_months":18,"delete_after_months":30},"changed":[],"previous":{"compress_after_months":18,"delete_after_months":30}}` {
		t.Errorf("di nuovo: %v %v", righe, aa)
	}
	// Un campo solo: l'altro resta.
	if e, err := b.SalvaConservazioneFoto(ctx, ModuloConservazioneFoto{Elimina: mesiFoto("40")}, chi); !e.Nessuno() || err != nil {
		t.Fatalf("solo elimina: %+v %v", e, err)
	}
	if _, aa = statoConservazione(t, b, d); sogliFoto(t, b) != (ConservazioneFoto{18, 40}) || len(aa) != 3 ||
		aa[2] != `config|{"accepted":{"compress_after_months":18,"delete_after_months":40},"changed":["delete_after_months"],"previous":{"compress_after_months":18,"delete_after_months":30}}` {
		t.Errorf("solo elimina: %+v %v", sogliFoto(t, b), aa)
	}
	if e, err := b.SalvaConservazioneFoto(ctx, ModuloConservazioneFoto{Comprimi: mesiFoto("6")}, chi); !e.Nessuno() || err != nil {
		t.Fatalf("solo comprimi: %+v %v", e, err)
	}
	if _, aa = statoConservazione(t, b, d); sogliFoto(t, b) != (ConservazioneFoto{6, 40}) || aa[3] != `config|{"accepted":{"compress_after_months":6,"delete_after_months":40},"changed":["compress_after_months"],"previous":{"compress_after_months":18,"delete_after_months":40}}` {
		t.Errorf("solo comprimi: %+v %v", sogliFoto(t, b), aa)
	}
	// Nessun campo: un salvataggio senza cambi.
	if e, err := b.SalvaConservazioneFoto(ctx, ModuloConservazioneFoto{}, chi); !e.Nessuno() || err != nil {
		t.Fatalf("nessun campo: %+v %v", e, err)
	}
	if _, aa = statoConservazione(t, b, d); len(aa) != 5 || sogliFoto(t, b) != (ConservazioneFoto{6, 40}) {
		t.Errorf("nessun campo: %v", aa)
	}
	// I bordi accettati: 1 e 2, 119 e 120, e la cancellazione appena maggiore.
	for _, c := range []struct {
		c, e string
		p    ConservazioneFoto
	}{{"1", "2", ConservazioneFoto{1, 2}}, {"119", "120", ConservazioneFoto{119, 120}}, {"1", "120", ConservazioneFoto{1, 120}}, {"12", "24", ConservazioneFoto{12, 24}}} {
		if e, err := b.SalvaConservazioneFoto(ctx, moduloFoto(c.c, c.e), chi); !e.Nessuno() || err != nil {
			t.Fatalf("%s %s: %+v %v", c.c, c.e, e, err)
		}
		if p := sogliFoto(t, b); p != c.p {
			t.Errorf("%s %s: letti %+v", c.c, c.e, p)
		}
	}
}

// inventario: RIP-S-56
// I rifiuti con i testi dello standalone, sotto il campo giusto, senza scrivere niente (né le chiavi né l'audit):
// «Almeno 1.» e «Al massimo 120.» (validate_number, anche oltre i 64 bit), «Campo obbligatorio.» per vuoto o soli
// spazi, «Valore non valido.» per un testo che non è un intero o una lista; la cancellazione non maggiore della
// compressione «deve essere maggiore della soglia di compressione» sotto la cancellazione, prima del suo errore di
// validate_number. Il confronto usa il valore di adesso per un campo non mandato o con un cast fallito, e non c'è con
// un campo vuoto.
func TestSalvaConservazioneFotoRifiuti(t *testing.T) {
	b, d, _ := prova(t)
	righe, aa := statoConservazione(t, b, d)
	const magg = "deve essere maggiore della soglia di compressione"
	for _, c := range []struct {
		m    ModuloConservazioneFoto
		c, e []string
	}{
		{moduloFoto("24", "24"), nil, []string{magg}},
		{moduloFoto("24", "12"), nil, []string{magg}},
		{moduloFoto("0", "24"), []string{"Almeno 1."}, nil},
		{moduloFoto("-5", "24"), []string{"Almeno 1."}, nil},
		{moduloFoto("12", "121"), nil, []string{"Al massimo 120."}},
		{moduloFoto("121", "24"), []string{"Al massimo 120."}, []string{magg}},
		{moduloFoto("130", "125"), []string{"Al massimo 120."}, []string{magg, "Al massimo 120."}},
		{moduloFoto("99999999999999999999", "24"), []string{"Al massimo 120."}, []string{magg}},
		{moduloFoto("12", "99999999999999999999"), nil, []string{"Al massimo 120."}},
		{moduloFoto("-99999999999999999999", "24"), []string{"Almeno 1."}, nil},
		{moduloFoto("", "24"), []string{"Campo obbligatorio."}, nil},
		{moduloFoto("  ", "\t"), []string{"Campo obbligatorio."}, []string{"Campo obbligatorio."}},
		{moduloFoto("12", ""), nil, []string{"Campo obbligatorio."}},
		{moduloFoto("", "0"), []string{"Campo obbligatorio."}, []string{"Almeno 1."}},
		// Sotto 1 con una compressione buona: il confronto c'è (get_field dà lo 0 anche se fuori limite), prima di validate_number.
		{moduloFoto("12", "0"), nil, []string{magg, "Almeno 1."}},
		{moduloFoto("abc", "24"), []string{"Valore non valido."}, nil},
		{moduloFoto(" 12", "24"), []string{"Valore non valido."}, nil},
		{moduloFoto("12", "4.5"), nil, []string{"Valore non valido."}},
		{moduloFoto("1_0", "0x1f"), []string{"Valore non valido."}, []string{"Valore non valido."}},
		{moduloFoto("+", "24"), []string{"Valore non valido."}, nil},
		{ModuloConservazioneFoto{Comprimi: ValoreMesiFoto{Mandato: true}, Elimina: mesiFoto("30")}, []string{"Valore non valido."}, nil},
		// Un cast fallito o un campo non mandato: il confronto con il valore di adesso (12 e 24).
		{moduloFoto("abc", "10"), []string{"Valore non valido."}, []string{magg}},
		{moduloFoto("30", "dieci"), nil, []string{magg, "Valore non valido."}},
		{ModuloConservazioneFoto{Elimina: mesiFoto("12")}, nil, []string{magg}},
		{ModuloConservazioneFoto{Comprimi: mesiFoto("24")}, nil, []string{magg}},
		{ModuloConservazioneFoto{Comprimi: mesiFoto("30"), Elimina: ValoreMesiFoto{Mandato: true}}, nil, []string{magg, "Valore non valido."}},
	} {
		e, err := b.SalvaConservazioneFoto(ctx, c.m, chi)
		if err != nil || !slices.Equal(e.Comprimi, c.c) || !slices.Equal(e.Elimina, c.e) {
			t.Errorf("%+v: %+v %v, attesi %q %q", c.m, e, err, c.c, c.e)
		}
		if e.Nessuno() {
			t.Errorf("%+v: accettato", c.m)
		}
		if righe2, aa2 := statoConservazione(t, b, d); righe2 != righe || len(aa2) != len(aa) {
			t.Errorf("%+v: scritto qualcosa: %v %v", c.m, righe2, aa2)
		}
	}
	if p := sogliFoto(t, b); p != (ConservazioneFoto{12, 24}) {
		t.Errorf("dopo i rifiuti: %+v", p)
	}
}

// inventario: RIP-S-56, ADM-15
// get/0: ogni valore salvato rovinato (assente, non un intero, fuori da 1–120) vale la sua base; se la coppia non ha la
// cancellazione maggiore valgono le due basi, 12 e 24. Il primo salvataggio accettato riscrive le due chiavi.
func TestConservazioneFotoRovinata(t *testing.T) {
	for _, c := range []struct {
		comprimi, elimina string // "-" = riga assente
		p                 ConservazioneFoto
	}{
		{"-", "-", ConservazioneFoto{12, 24}},
		{"6", "-", ConservazioneFoto{6, 24}},
		{"-", "36", ConservazioneFoto{12, 36}},
		{"+6", "036", ConservazioneFoto{6, 36}},
		{"abc", "36", ConservazioneFoto{12, 36}},
		{"0", "36", ConservazioneFoto{12, 36}},
		{"121", "36", ConservazioneFoto{12, 36}},
		{" 6", "36", ConservazioneFoto{12, 36}},
		{"", "36", ConservazioneFoto{12, 36}},
		{"6", "1_0", ConservazioneFoto{6, 24}},
		{"6", "-24", ConservazioneFoto{6, 24}},
		{"6", "99999999999999999999", ConservazioneFoto{6, 24}},
		// La coppia: la cancellazione non maggiore → le due basi, anche quando ciascuno da solo era buono.
		{"30", "24", ConservazioneFoto{12, 24}},
		{"24", "24", ConservazioneFoto{12, 24}},
		{"30", "-", ConservazioneFoto{12, 24}},
		{"-", "12", ConservazioneFoto{12, 24}},
		{"-", "6", ConservazioneFoto{12, 24}},
		{"40", "abc", ConservazioneFoto{12, 24}},
		{"1", "2", ConservazioneFoto{1, 2}},
		{"119", "120", ConservazioneFoto{119, 120}},
	} {
		b, d, _ := prova(t)
		for _, kv := range [][2]string{{ChiaveMesiComprimiFoto, c.comprimi}, {ChiaveMesiEliminaFoto, c.elimina}} {
			if kv[1] != "-" {
				esegui(t, d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)`, kv[0], kv[1], istanteProva)
			}
		}
		if p := sogliFoto(t, b); p != c.p {
			t.Errorf("%q %q: letti %+v, attesi %+v", c.comprimi, c.elimina, p, c.p)
		}
		// La stessa lettura dentro una transazione (quella che userà il salvataggio e i giri della 142).
		tx, err := d.Scrittura.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if p, err := LeggiConservazioneFoto(ctx, tx); err != nil || p != c.p {
			t.Errorf("%q %q nella transazione: %+v %v", c.comprimi, c.elimina, p, err)
		}
		_ = tx.Rollback()
		// Salvare le soglie lette (nessun cambio) riscrive tutte e due le chiavi in forma pulita.
		if e, err := b.SalvaConservazioneFoto(ctx, ModuloConservazioneFoto{}, chi); !e.Nessuno() || err != nil {
			t.Fatalf("%q %q: %+v %v", c.comprimi, c.elimina, e, err)
		}
		if righe, aa := statoConservazione(t, b, d); righe[0] != strconv.FormatInt(c.p.ComprimiDopo, 10)+"|"+istanteProva ||
			righe[1] != strconv.FormatInt(c.p.EliminaDopo, 10)+"|"+istanteProva || len(aa) != 1 {
			t.Errorf("%q %q dopo il salvataggio: %v %v", c.comprimi, c.elimina, righe, aa)
		}
	}
}

// inventario: RIP-S-56
// Tutto o niente: senza autore, con l'audit guasto, con la scrittura di una chiave guasta o con un guasto prima del
// commit le soglie restano quelle di prima e la scrittura non resta occupata. Una lettura non riuscita è un errore.
func TestSalvaConservazioneFotoTuttoONiente(t *testing.T) {
	b, d, _ := prova(t)
	fermo := func(nome string) {
		t.Helper()
		breve, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		conn, err := d.Scrittura.Conn(breve)
		if err != nil {
			t.Fatalf("%s: la scrittura è ancora occupata (transazione non chiusa): %v", nome, err)
		}
		_ = conn.Close()
		if righe, aa := statoConservazione(t, b, d); righe != [2]string{"assente", "assente"} || len(aa) != 0 {
			t.Errorf("%s: scritto %v %v", nome, righe, aa)
		}
	}
	if _, err := b.SalvaConservazioneFoto(ctx, moduloFoto("18", "30"), audit.Contesto{}); err == nil {
		t.Error("senza autore: nessun errore")
	}
	fermo("senza autore")
	esegui(t, d, `CREATE TRIGGER niente_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'photo_retention.configured' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if _, err := b.SalvaConservazioneFoto(ctx, moduloFoto("18", "30"), chi); err == nil {
		t.Error("audit guasto senza errore")
	}
	fermo("audit guasto")
	esegui(t, d, `DROP TRIGGER niente_audit`)
	esegui(t, d, `CREATE TRIGGER niente_elimina BEFORE INSERT ON impostazioni WHEN NEW.chiave = 'photo_retention.delete_after_months' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if _, err := b.SalvaConservazioneFoto(ctx, moduloFoto("18", "30"), chi); err == nil {
		t.Error("chiave guasta senza errore")
	}
	fermo("chiave guasta")
	esegui(t, d, `DROP TRIGGER niente_elimina`)
	guasto := errors.New("guasto prima del commit")
	b.primaDelCommit = func(*sql.Tx) error { return guasto }
	if _, err := b.SalvaConservazioneFoto(ctx, moduloFoto("18", "30"), chi); !errors.Is(err, guasto) {
		t.Errorf("prima del commit: %v", err)
	}
	fermo("prima del commit")
	b.primaDelCommit = nil
	// Una lettura non riuscita è un errore, mai le basi (la 142 non deve credere a soglie che non ha letto).
	finito, cancel := context.WithCancel(ctx)
	cancel()
	if p, err := b.ConservazioneFoto(finito); err == nil {
		t.Errorf("lettura non riuscita senza errore: %+v", p)
	}
	fermo("lettura non riuscita")
	// Solo la seconda lettura (la cancellazione) non riesce: anche questo è un errore, mai le basi.
	sg := &secondaGuasta{q: d.Lettura}
	if p, err := LeggiConservazioneFoto(ctx, sg); err == nil || sg.n != 2 {
		t.Errorf("seconda lettura non riuscita: %+v %v (letture %d)", p, err, sg.n)
	}
	if e, err := b.SalvaConservazioneFoto(ctx, moduloFoto("18", "30"), chi); !e.Nessuno() || err != nil {
		t.Errorf("dopo: %+v %v", e, err)
	}
	if p := sogliFoto(t, b); p != (ConservazioneFoto{18, 30}) {
		t.Errorf("dopo: letti %+v", p)
	}
}

// secondaGuasta legge dal database vero, ma alla seconda query passa un contesto annullato: la riga torna con l'errore.
type secondaGuasta struct {
	q lettore
	n int
}

func (s *secondaGuasta) QueryRowContext(c context.Context, q string, args ...any) *sql.Row {
	s.n++
	if s.n == 2 {
		finito, cancel := context.WithCancel(c)
		cancel()
		return s.q.QueryRowContext(finito, q, args...)
	}
	return s.q.QueryRowContext(c, q, args...)
}
