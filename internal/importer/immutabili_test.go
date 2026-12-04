package importer

import (
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
)

// triggerImmutabilita sono i trigger della 0009 e della 0027 che tengono ferme revisioni, foto delle revisioni, sigilli e revoche delle
// vendite (VEN-15): la correzione della slice 153 aggiunge una revisione e conta su di loro per non riscrivere niente.
var triggerImmutabilita = []string{
	"revisioni_vendite_immutabili_modifica", "revisioni_vendite_immutabili_cancellazione",
	"foto_revisioni_vendite_immutabili_modifica", "foto_revisioni_vendite_immutabili_cancellazione",
	"foto_revisioni_vendite_solo_aperte",
	"sigilli_revisioni_vendite_immutabili_modifica", "sigilli_revisioni_vendite_immutabili_cancellazione",
	"revoche_revisioni_vendite_immutabili_modifica", "revoche_revisioni_vendite_immutabili_cancellazione",
	// D-149 (slice 153, migrazione 0027): niente riscritture con INSERT OR REPLACE.
	"revisioni_vendite_nessuna_riscrittura", "foto_revisioni_vendite_nessuna_riscrittura",
	"sigilli_revisioni_vendite_nessuna_riscrittura", "revoche_revisioni_vendite_nessuna_riscrittura",
}

// inventario: VEN-15
// Il database che l'import scrive ha i trigger d'immutabilità delle vendite, con lo stesso testo di un database migrato
// (l'import non li toglie e non li sostituisce), e fermano davvero le righe importate: la revisione 1 sigillata della
// vendita sintetica, la sua foto, il suo sigillo e la revoca della revisione 2 non si modificano (nessuna colonna), non
// si cancellano e non si riscrivono con REPLACE (D-149); la revisione sigillata non prende foto nuove.
func TestTriggerDiImmutabilitaDopoLImport(t *testing.T) {
	_, o := preparaImport(t, nil)
	if es := importa(t, o); es.Verdetto != Riconciliato {
		t.Fatalf("verdetto %s", es.Verdetto)
	}
	d, err := db.Apri(o.Destinazione)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	m := migrato(t)
	for _, nome := range triggerImmutabilita {
		var importato, voluto string
		if err := d.Lettura.QueryRow(`SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = ?`, nome).Scan(&importato); err != nil {
			t.Errorf("%s nel database importato: %v", nome, err)
			continue
		}
		if err := m.Lettura.QueryRow(`SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = ?`, nome).Scan(&voluto); err != nil {
			t.Fatalf("%s nel database migrato: %v", nome, err)
		}
		if importato != voluto {
			t.Errorf("%s diverso:\n%s\n%s", nome, importato, voluto)
		}
	}
	// Nessun altro trigger su quelle tabelle, in tutti e due i database: l'elenco qui sopra è tutto.
	const quanti = `SELECT count(*) FROM sqlite_schema WHERE type = 'trigger' AND tbl_name IN ('revisioni_vendite',
		'foto_revisioni_vendite', 'sigilli_revisioni_vendite', 'revoche_revisioni_vendite')`
	for nome, q := range map[string]*db.DB{"importato": d, "migrato": m} {
		var n int
		if err := q.Lettura.QueryRow(quanti).Scan(&n); err != nil || n != len(triggerImmutabilita) {
			t.Errorf("%s: %d trigger sulle tabelle immutabili, attesi %d (%v)", nome, n, len(triggerImmutabilita), err)
		}
	}
	for tab, n := range map[string]int{"revisioni_vendite": 2, "foto_revisioni_vendite": 1, "sigilli_revisioni_vendite": 1,
		"revoche_revisioni_vendite": 1} {
		var righe int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM ` + tab).Scan(&righe); err != nil || righe != n {
			t.Fatalf("%s: %d righe importate, attese %d (%v)", tab, righe, n, err)
		}
		cols, err := d.Lettura.Query(`SELECT name FROM pragma_table_info(?)`, tab)
		if err != nil {
			t.Fatal(err)
		}
		var nomi []string
		for cols.Next() {
			var c string
			if err := cols.Scan(&c); err != nil {
				t.Fatal(err)
			}
			nomi = append(nomi, c)
		}
		_ = cols.Close() // sola lettura
		for _, c := range nomi {
			if _, err := d.Scrittura.Exec(`UPDATE ` + tab + ` SET "` + c + `" = "` + c + `"`); err == nil || !strings.Contains(err.Error(), "non si modific") {
				t.Errorf("%s.%s modificata: %v", tab, c, err)
			}
		}
		if _, err := d.Scrittura.Exec(`DELETE FROM ` + tab); err == nil || !strings.Contains(err.Error(), "non si cancell") {
			t.Errorf("%s cancellata: %v", tab, err)
		}
	}
	if _, err := d.Scrittura.Exec(`INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte,
		sha256, creato_il) SELECT revisione_vendita_id, posizione + 10, chiave, nome_file, tipo_mime, byte, sha256, creato_il
		FROM foto_revisioni_vendite`); err == nil || !strings.Contains(err.Error(), "sigillata") {
		t.Errorf("foto nuova sulla revisione sigillata importata: %v", err)
	}
	// D-149: nessuna riga importata si riscrive con REPLACE (la revisione 2 non ha sigillo né foto: senza i trigger della
	// 0027 la sua riscrittura passerebbe).
	for tab, q := range map[string]string{
		"revisioni_vendite":         `INSERT OR REPLACE INTO revisioni_vendite SELECT * FROM revisioni_vendite WHERE numero_revisione = 2`,
		"foto_revisioni_vendite":    `INSERT OR REPLACE INTO foto_revisioni_vendite SELECT * FROM foto_revisioni_vendite`,
		"sigilli_revisioni_vendite": `INSERT OR REPLACE INTO sigilli_revisioni_vendite SELECT * FROM sigilli_revisioni_vendite`,
		"revoche_revisioni_vendite": `REPLACE INTO revoche_revisioni_vendite SELECT * FROM revoche_revisioni_vendite`,
		// Senza id: la chiave naturale (la revisione del sigillo e della revoca, l'impronta della revisione).
		"sigillo senza id": `INSERT OR REPLACE INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il)
			SELECT revisione_vendita_id, '2030-01-01T00:00:00.000000Z' FROM sigilli_revisioni_vendite`,
		"revoca senza id": `INSERT OR REPLACE INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il)
			SELECT revisione_vendita_id, 'Altro motivo', revocata_il FROM revoche_revisioni_vendite`,
		"revisione con la stessa impronta": `INSERT OR REPLACE INTO revisioni_vendite (vendita_id, revisione_precedente_id, numero_revisione,
			anno_documento, numero_documento, data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome,
			venditore_nome, condizioni_garanzia, hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
			SELECT vendita_id, revisione_precedente_id, 9, anno_documento, numero_documento, data_vendita, canale, 'Riscritta',
			mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia, hash_token_pubblico,
			token_pubblico_scade_il, emessa_il, creato_il FROM revisioni_vendite WHERE numero_revisione = 2`,
	} {
		if _, err := d.Scrittura.Exec(q); err == nil || !strings.Contains(err.Error(), "non si riscriv") {
			t.Errorf("%s riscritta con REPLACE: %v", tab, err)
		}
	}
}
