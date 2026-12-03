package vendite

import (
	"errors"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// La scheda di una vendita (slice 149, VEN-03), come OnlineSales.get_sale/1 e sales_live_test.exs dello standalone a
// go-baseline. Tutti i dati sono inventati.

// revisione scrive la revisione numero n della vendita, con la data e l'articolo dati, e dà il suo id.
func revisione(t *testing.T, d *db.DB, vendita, n int64, data, descrizione string) int64 {
	t.Helper()
	r, err := d.Scrittura.ExecContext(ctx, `INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento,
		numero_documento, data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome,
		venditore_nome, condizioni_garanzia, hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
		VALUES (?, ?, 2026, 1, ?, 'eBay', ?, 24, ?, '2028-10-15', 'Acquirente Prova', 'Negozio Prova', 'Condizioni di prova',
		randomblob(32), '2030-10-15T23:59:59.999999Z', ?, ?)`, vendita, n, data, descrizione, data, istanteProva, istanteProva)
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func scheda(t *testing.T, v *Vendite, id int64) Scheda {
	t.Helper()
	s, err := v.Dettaglio(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func testo(s string) *string { return &s }

func uguale(p *string, atteso string) bool { return p != nil && *p == atteso }

// inventario: VEN-03
// Una vendita emessa con tutti i campi: le colonne della riga del registro e quelle della scheda, le revisioni nel loro
// numero (scritte fuori ordine) con la revoca di una, solo quelle della vendita.
func TestSchedaCompleta(t *testing.T) {
	v, d := prova(t)
	id := metti(t, d, vendita{data: "2026-10-15", canale: "Vinted", descrizione: "Orologio di prova", acquirente: "Acquirente Uno",
		serie: "SN-PROVA-1", anno: 2026, numero: 4, stato: "returned", prezzoTesto: testo("99,9"), prezzo: new(int64(12050))})
	eseguiSQL(t, d, `UPDATE vendite SET mesi_garanzia = 36, acquirente_indirizzo = 'Via Inventata 1', acquirente_cap = '00000',
		acquirente_citta = 'Città Prova', acquirente_provincia = 'XX', acquirente_email = 'acquirente@example.test',
		acquirente_telefono = '000 0000000', acquirente_id_fiscale = 'CODICE-PROVA', note_interne = 'Nota di prova' WHERE id = ?`, id)
	altra := metti(t, d, vendita{anno: 2026, numero: 5})
	seconda := revisione(t, d, id, 2, "2026-10-16", "Orologio corretto")
	revisione(t, d, altra, 1, "2026-10-15", "Revisione di un'altra vendita")
	prima := revisione(t, d, id, 1, "2026-10-15", "Orologio di prova")
	eseguiSQL(t, d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'QR sbagliato', ?)`,
		prima, "2026-11-02T09:05:00.000000Z")

	s := scheda(t, v, id)
	if s.ID != id || s.Codice() != "V-2026-0004" || s.DataVendita != "2026-10-15" || s.Canale != "Vinted" ||
		s.Descrizione != "Orologio di prova" || s.Acquirente != "Acquirente Uno" || s.Stato != "returned" ||
		s.Prezzo() != "99,9 €" || s.MesiGaranzia != 36 {
		t.Errorf("riga: %+v", s.Riga)
	}
	for nome, c := range map[string]struct {
		p      *string
		atteso string
	}{
		"matricola": {s.NumeroSerie, "SN-PROVA-1"}, "indirizzo": {s.Indirizzo, "Via Inventata 1"}, "cap": {s.CAP, "00000"},
		"città": {s.Citta, "Città Prova"}, "provincia": {s.Provincia, "XX"}, "email": {s.Email, "acquirente@example.test"},
		"telefono": {s.Telefono, "000 0000000"}, "id fiscale": {s.IDFiscale, "CODICE-PROVA"}, "note": {s.NoteInterne, "Nota di prova"},
		"data di chiusura": {s.DataChiusura, "2026-11-01"}, "motivo": {s.MotivoChiusura, "Motivo di prova"},
	} {
		if !uguale(c.p, c.atteso) {
			t.Errorf("%s: %v, atteso %q", nome, c.p, c.atteso)
		}
	}
	if len(s.Revisioni) != 2 {
		t.Fatalf("revisioni: %+v", s.Revisioni)
	}
	r1, r2 := s.Revisioni[0], s.Revisioni[1]
	if r1.ID != prima || r1.Numero != 1 || r1.DataVendita != "2026-10-15" || r1.Descrizione != "Orologio di prova" || r1.Revoca == nil ||
		r1.Revoca.Motivo != "QR sbagliato" || !r1.Revoca.Il.Equal(time.Date(2026, 11, 2, 9, 5, 0, 0, time.UTC)) {
		t.Errorf("prima revisione: %+v %+v", r1, r1.Revoca)
	}
	if r2.ID != seconda || r2.Numero != 2 || r2.DataVendita != "2026-10-16" || r2.Descrizione != "Orologio corretto" || r2.Revoca != nil {
		t.Errorf("seconda revisione: %+v", r2)
	}
	if riga, c := s.RigaIndirizzo(); !c || riga != "Via Inventata 1 00000 Città Prova XX" {
		t.Errorf("riga dell'indirizzo: %q %v", riga, c)
	}
}

// inventario: VEN-03
// Una bozza senza i campi facoltativi: tutti nil, nessuna revisione, il prezzo vuoto.
func TestSchedaBozza(t *testing.T) {
	v, d := prova(t)
	id := metti(t, d, vendita{})
	s := scheda(t, v, id)
	if s.Codice() != "" || s.Stato != "draft" || s.Prezzo() != "" || s.MesiGaranzia != 24 || s.Revisioni != nil {
		t.Errorf("bozza: %+v", s)
	}
	for nome, p := range map[string]*string{"matricola": s.NumeroSerie, "indirizzo": s.Indirizzo, "cap": s.CAP, "città": s.Citta,
		"provincia": s.Provincia, "email": s.Email, "telefono": s.Telefono, "id fiscale": s.IDFiscale, "note": s.NoteInterne,
		"chiusura": s.DataChiusura, "motivo": s.MotivoChiusura} {
		if p != nil {
			t.Errorf("%s: %q, atteso nil", nome, *p)
		}
	}
}

// inventario: VEN-03
// Non trovata: un id che nessuno ha scritto, una vendita nel cestino (bozza o emessa), anche con le sue revisioni.
func TestSchedaNonTrovata(t *testing.T) {
	v, d := prova(t)
	buttata := metti(t, d, vendita{anno: 2026, numero: 1, cestino: true})
	revisione(t, d, buttata, 1, "2026-10-15", "Anello di prova")
	bozza := metti(t, d, vendita{cestino: true})
	for _, id := range []int64{buttata, bozza, 999, 0, -1} {
		if _, err := v.Dettaglio(ctx, id); !errors.Is(err, ErrVenditaNonTrovata) {
			t.Errorf("%d: %v", id, err)
		}
	}
	// Ripristinata, si apre.
	eseguiSQL(t, d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, buttata)
	if s := scheda(t, v, buttata); len(s.Revisioni) != 1 {
		t.Errorf("ripristinata: %+v", s)
	}
}

// Un guasto del database è un errore, non «non trovata»; un istante di revoca illeggibile anche.
func TestSchedaGuasti(t *testing.T) {
	v, d := prova(t)
	id := metti(t, d, vendita{anno: 2026, numero: 1})
	r := revisione(t, d, id, 1, "2026-10-15", "Anello di prova")
	eseguiSQL(t, d, `DROP TRIGGER revoche_revisioni_vendite_immutabili_modifica`)
	eseguiSQL(t, d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'Motivo', ?)`, r, istanteProva)
	eseguiSQL(t, d, `PRAGMA ignore_check_constraints = ON`)
	eseguiSQL(t, d, `UPDATE revoche_revisioni_vendite SET revocata_il = 'ieri'`)
	if _, err := v.Dettaglio(ctx, id); err == nil || errors.Is(err, ErrVenditaNonTrovata) {
		t.Errorf("revoca illeggibile: %v", err)
	}
	// Un errore a metà della lettura delle revisioni (righe.Err): al posto della tabella delle revoche una vista che per
	// la seconda revisione chiama json() su un testo che non è JSON.
	revisione(t, d, id, 2, "2026-10-16", "Anello corretto")
	eseguiSQL(t, d, `DROP TABLE revoche_revisioni_vendite`)
	eseguiSQL(t, d, `CREATE VIEW revoche_revisioni_vendite AS SELECT r.id AS revisione_vendita_id,
		CASE WHEN r.numero_revisione = 2 THEN json('non json') ELSE 'Motivo' END AS motivo, NULL AS revocata_il
		FROM revisioni_vendite r`)
	if _, err := v.Dettaglio(ctx, id); err == nil || errors.Is(err, ErrVenditaNonTrovata) {
		t.Errorf("errore a metà delle revisioni: %v", err)
	}
	eseguiSQL(t, d, `DROP VIEW revoche_revisioni_vendite`)
	if _, err := v.Dettaglio(ctx, id); err == nil || errors.Is(err, ErrVenditaNonTrovata) {
		t.Errorf("senza la tabella delle revoche: %v", err)
	}
	eseguiSQL(t, d, `ALTER TABLE vendite RENAME COLUMN note_interne TO note_altrove`)
	if _, err := v.Dettaglio(ctx, id); err == nil || errors.Is(err, ErrVenditaNonTrovata) {
		t.Errorf("senza una colonna: %v", err)
	}
}

// inventario: VEN-03
// buyer_address/1: via, CAP, città e provincia non vuoti, separati da uno spazio; la riga c'è solo con la via o la città
// (anche vuote: il :if dello standalone guarda nil).
func TestRigaIndirizzo(t *testing.T) {
	vuoto := ""
	casi := []struct {
		via, cap, citta, prov *string
		riga                  string
		c                     bool
	}{
		{nil, nil, nil, nil, "", false},
		{nil, testo("00000"), nil, testo("XX"), "00000 XX", false},
		{testo("Via Prova 2"), nil, nil, nil, "Via Prova 2", true},
		{nil, nil, testo("Città"), nil, "Città", true},
		{&vuoto, testo("00000"), nil, nil, "00000", true},
		{nil, nil, &vuoto, nil, "", true},
		{testo("Via"), &vuoto, testo("Città"), &vuoto, "Via Città", true},
		{testo("Via"), testo("00000"), testo("Città"), testo("XX"), "Via 00000 Città XX", true},
	}
	for i, c := range casi {
		s := Scheda{Indirizzo: c.via, CAP: c.cap, Citta: c.citta, Provincia: c.prov}
		if riga, ok := s.RigaIndirizzo(); riga != c.riga || ok != c.c {
			t.Errorf("caso %d: %q %v, atteso %q %v", i, riga, ok, c.riga, c.c)
		}
	}
}

func eseguiSQL(t *testing.T, d *db.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.Scrittura.ExecContext(ctx, q, args...); err != nil {
		t.Fatal(err)
	}
}
