package importer

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
)

// Accesso storico dei vecchi QR dopo l'import (slice 166, VEN-31, D-161). La vendita sintetica 1 ha legacy_id e una
// revisione 1 sigillata; nella sorgente di base l'accesso è spento e le foto della revisione sono diverse da quelle
// della vendita (file media 4 contro 3), e il riempitivo della fixture mette la vendita nel cestino (deleted_at).
// accessoAcceso la rende «buona» e fuori dal cestino: accesso acceso e la foto della revisione 1 uguale campo per campo a
// quella della vendita, come la lascia activate_imported_legacy_access/1 dello standalone.
func accessoAcceso(c *sql.DB) {
	esegui(c, `UPDATE sales SET legacy_id = 4711, legacy_access_disabled_at = NULL, deleted_at = NULL WHERE id = 1`)
	esegui(c, `UPDATE sale_revision_photos SET position = f.position, storage_key = f.storage_key,
		original_filename = f.original_filename, mime_type = f.mime_type, byte_size = f.byte_size, sha256 = f.sha256
		FROM sale_photos f WHERE f.sale_id = 1 AND sale_revision_photos.sale_revision_id = 1`)
}

// nelCestino mette la vendita 1 nel cestino: il controllo la guarda lo stesso (come lo standalone).
func nelCestino(c *sql.DB) {
	esegui(c, `UPDATE sales SET deleted_at = '2026-01-02T03:04:05.000000Z' WHERE id = 1`)
}

// impronteTestoReali porta le impronte delle foto della vendita e delle revisioni nel formato vero dello standalone
// (D-42): SalePhotos.attach/3 passa a Repo.query il binario di :crypto.hash/2, che exqlite salva come TEXT di 32 byte, e
// copy_draft_photos/4 lo copia con INSERT … SELECT, che tiene il tipo. Lo schema dice BLOB, ma i valori sono TEXT.
func impronteTestoReali(tabelle ...string) func(c *sql.DB) {
	return func(c *sql.DB) {
		for _, tab := range tabelle {
			esegui(c, `UPDATE `+tab+` SET sha256 = CAST(sha256 AS TEXT)`)
		}
	}
}

// improntaToccata cambia un byte dell'impronta della foto della revisione 1 (e la chiave, che nel Go è l'esadecimale
// dell'impronta: così la riga passa il CHECK e arriva al confronto).
func improntaToccata(c *sql.DB) {
	var b []byte
	if err := c.QueryRow(`SELECT CAST(sha256 AS BLOB) FROM sale_photos WHERE sale_id = 1`).Scan(&b); err != nil {
		panic(err)
	}
	b[0] ^= 1
	esegui(c, `UPDATE sale_revision_photos SET sha256 = ?, storage_key = ? WHERE sale_revision_id = 1`, b, hex.EncodeToString(b))
}

// insieme fa i ritocchi in fila.
func insieme(fs ...func(c *sql.DB)) func(c *sql.DB) {
	return func(c *sql.DB) {
		for _, f := range fs {
			f(c)
		}
	}
}

// voceAccesso è la sola differenza attesa: il codice, la tabella e l'id della vendita, nient'altro.
// impronta4 è lo SHA-256 del file media 4 (la foto della revisione nella fixture).
func impronta4() []byte {
	h := sha256.Sum256(contenutoMedia(4))
	return h[:]
}

func voceAccesso(codice string, id int64) Voce {
	return Voce{Codice: codice, Tabella: "sales", Id: ptr(id), Colonna: "legacy_id"}
}

// soloVociAccesso dà le voci del report sull'accesso storico.
func soloVociAccesso(vs []Voce) []Voce {
	var out []Voce
	for _, v := range vs {
		if strings.HasPrefix(v.Codice, "vendite/accesso_flask") {
			out = append(out, v)
		}
	}
	return out
}

// inventario: VEN-31, OPS-05
// D-161: l'import passa con una vendita che ha legacy_id e l'accesso storico acceso se la revisione 1 è sigillata con le
// foto uguali a quelle della vendita (posizione, chiave, nome, tipo, byte, SHA-256), e la porta con id_flask e
// l'accesso acceso; con l'accesso spento, o senza legacy_id, il controllo non guarda la vendita (la sorgente di base ha
// le foto diverse e passa).
func TestAccessoFlaskImportBuono(t *testing.T) {
	for nome, ritocca := range map[string]func(*sql.DB){
		"accesso acceso, revisione 1 sigillata, foto uguali": accessoAcceso,
		"accesso spento, foto diverse":                       nil,
		// Revisioni 2 e 3 sigillate (la 3 con una foto diversa): conta solo la revisione 1.
		"corretta più volte": insieme(accessoAcceso, func(c *sql.DB) {
			esegui(c, `CREATE TEMP TABLE terza AS SELECT * FROM sale_revisions WHERE id = 2`)
			esegui(c, `UPDATE terza SET id = 3, revision_number = 3, previous_revision_id = 2, public_token_hash = randomblob(32)`)
			esegui(c, `INSERT INTO sale_revisions SELECT * FROM terza`)
			esegui(c, `DROP TABLE terza`)
			esegui(c, `INSERT INTO sale_revision_seals (sale_revision_id, sealed_at) VALUES (2, '2025-01-01T00:00:00.000000Z'),
				(3, '2025-01-02T00:00:00.000000Z')`)
			esegui(c, `INSERT INTO sale_revision_photos (sale_revision_id, position, storage_key, original_filename, mime_type, byte_size,
				sha256, inserted_at) VALUES (3, 1, ?, 'terza.jpg', 'image/jpeg', ?, ?, '2025-01-02T00:00:00.000000Z')`,
				chiaveMedia(4), len(contenutoMedia(4)), impronta4())
		}),
		"impronte come TEXT in tutte e due (formato reale)": insieme(accessoAcceso,
			impronteTestoReali("sale_photos", "sale_revision_photos")),
		"impronte miste: TEXT nella vendita, BLOB nella revisione": insieme(accessoAcceso, impronteTestoReali("sale_photos")),
		"impronte miste: BLOB nella vendita, TEXT nella revisione": insieme(accessoAcceso, impronteTestoReali("sale_revision_photos")),
		"nel cestino, foto uguali":                                 insieme(accessoAcceso, nelCestino),
		"senza legacy_id, accesso acceso, senza sigillo": func(c *sql.DB) {
			esegui(c, `UPDATE sales SET legacy_id = NULL, legacy_access_disabled_at = NULL WHERE id = 1`)
			esegui(c, `DELETE FROM sale_revision_seals`)
		},
		"accesso spento, senza sigillo": func(c *sql.DB) { esegui(c, `DELETE FROM sale_revision_seals`) },
		"accesso acceso, nessuna foto né nella vendita né nella revisione 1": func(c *sql.DB) {
			esegui(c, `UPDATE sales SET legacy_access_disabled_at = NULL WHERE id = 1`)
			esegui(c, `DELETE FROM sale_photos`)
			esegui(c, `DELETE FROM sale_revision_photos`)
		},
	} {
		t.Run(nome, func(t *testing.T) {
			_, o := preparaImport(t, ritocca)
			es := importa(t, o)
			r, _ := leggiReport(t, o.Report)
			if es.Verdetto != Riconciliato || len(soloVociAccesso(r.Differenze)) > 0 {
				b, _ := json.Marshal(r.Differenze)
				t.Fatalf("verdetto %s, differenze %s", es.Verdetto, b)
			}
			// Le impronte come TEXT sono arrivate davvero così all'import (l'avviso D-42 per tabella).
			for tab, ok := range map[string]bool{
				"sale_photos":          strings.Contains(nome, "TEXT nella vendita") || strings.Contains(nome, "tutte e due"),
				"sale_revision_photos": strings.Contains(nome, "TEXT nella revisione") || strings.Contains(nome, "tutte e due"),
			} {
				if ha(r.Avvisi, "tipo/impronta_testo", tab, 0, "sha256") != ok {
					t.Errorf("%s: avviso tipo/impronta_testo %v, atteso %v", tab, !ok, ok)
				}
			}
		})
	}
	_, o := preparaImport(t, accessoAcceso)
	if es := importa(t, o); es.Verdetto != Riconciliato {
		t.Fatalf("verdetto %s", es.Verdetto)
	}
	d, err := db.Apri(o.Destinazione)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	var idFlask sql.NullInt64
	var spento sql.NullString
	if err := d.Lettura.QueryRow(`SELECT id_flask, accesso_flask_spento_il FROM vendite WHERE id = 1`).Scan(&idFlask, &spento); err != nil ||
		!idFlask.Valid || spento.Valid {
		t.Errorf("vendita 1 importata: id_flask %v, accesso spento %v (%v)", idFlask, spento, err)
	}
}

// inventario: VEN-31, OPS-05
// D-161: una vendita con legacy_id e l'accesso storico acceso senza revisione 1 sigillata, o con le foto della revisione
// 1 diverse da quelle della vendita, ferma l'import: il report dice il codice e l'id della vendita e nient'altro (né
// nomi di file né impronte), il database nuovo non resta (la transazione si annulla) e il verdetto è bloccato.
func TestAccessoFlaskImportFermo(t *testing.T) {
	const senza, diverse = "vendite/accesso_flask_senza_sigillo", "vendite/accesso_flask_foto_diverse"
	conAccesso := func(f func(c *sql.DB)) func(c *sql.DB) {
		return func(c *sql.DB) { accessoAcceso(c); f(c) }
	}
	casi := []struct {
		nome    string
		ritocca func(*sql.DB)
		voci    []Voce
	}{
		{"senza sigillo", conAccesso(func(c *sql.DB) { esegui(c, `DELETE FROM sale_revision_seals`) }), []Voce{voceAccesso(senza, 1)}},
		{"senza sigillo, nel cestino", conAccesso(func(c *sql.DB) { nelCestino(c); esegui(c, `DELETE FROM sale_revision_seals`) }),
			[]Voce{voceAccesso(senza, 1)}},
		{"foto diverse, nel cestino", conAccesso(func(c *sql.DB) { nelCestino(c); esegui(c, `UPDATE sale_revision_photos SET position = 2`) }),
			[]Voce{voceAccesso(diverse, 1)}},
		{"un byte dell'impronta cambiato", conAccesso(improntaToccata), []Voce{voceAccesso(diverse, 1)}},
		{"un byte dell'impronta cambiato, impronte miste", conAccesso(insieme(impronteTestoReali("sale_photos"), improntaToccata)),
			[]Voce{voceAccesso(diverse, 1)}},
		{"sigillata la 2, non la 1", conAccesso(func(c *sql.DB) { esegui(c, `UPDATE sale_revision_seals SET sale_revision_id = 2`) }),
			[]Voce{voceAccesso(senza, 1)}},
		{"senza revisione 1", conAccesso(func(c *sql.DB) {
			esegui(c, `UPDATE sale_revisions SET revision_number = 3 WHERE id = 1`)
		}), []Voce{voceAccesso(senza, 1)}},
		{"foto di un'altra vendita (impronta diversa)", func(c *sql.DB) {
			esegui(c, `UPDATE sales SET legacy_id = 4711, legacy_access_disabled_at = NULL, deleted_at = NULL WHERE id = 1`)
		}, []Voce{voceAccesso(diverse, 1)}},
		{"una foto in più nella revisione", conAccesso(func(c *sql.DB) {
			esegui(c, `INSERT INTO sale_revision_photos (sale_revision_id, position, storage_key, original_filename, mime_type,
				byte_size, sha256, inserted_at) SELECT 1, 2, storage_key, original_filename, mime_type, byte_size, sha256, inserted_at
				FROM sale_photos WHERE sale_id = 1`)
		}), []Voce{voceAccesso(diverse, 1)}},
		{"una foto in meno nella revisione", conAccesso(func(c *sql.DB) {
			esegui(c, `INSERT INTO sale_photos (sale_id, position, storage_key, original_filename, mime_type, byte_size, sha256,
				inserted_at) SELECT 1, 2, storage_key, original_filename, mime_type, byte_size, sha256, inserted_at
				FROM sale_photos WHERE sale_id = 1`)
		}), []Voce{voceAccesso(diverse, 1)}},
		{"nessuna foto nella revisione", conAccesso(func(c *sql.DB) { esegui(c, `DELETE FROM sale_revision_photos`) }),
			[]Voce{voceAccesso(diverse, 1)}},
		{"posizione diversa", conAccesso(func(c *sql.DB) { esegui(c, `UPDATE sale_revision_photos SET position = 2`) }),
			[]Voce{voceAccesso(diverse, 1)}},
		{"nome del file diverso", conAccesso(func(c *sql.DB) {
			esegui(c, `UPDATE sale_revision_photos SET original_filename = 'altro-nome-inventato.jpg'`)
		}), []Voce{voceAccesso(diverse, 1)}},
		{"tipo diverso", conAccesso(func(c *sql.DB) { esegui(c, `UPDATE sale_revision_photos SET mime_type = 'image/webp'`) }),
			[]Voce{voceAccesso(diverse, 1)}},
		{"byte diversi", conAccesso(func(c *sql.DB) { esegui(c, `UPDATE sale_revision_photos SET byte_size = byte_size + 1`) }),
			[]Voce{voceAccesso(diverse, 1)}},
		{"due vendite, una buona e una senza revisioni", conAccesso(func(c *sql.DB) {
			esegui(c, `CREATE TEMP TABLE seconda AS SELECT * FROM sales WHERE id = 1`)
			esegui(c, `UPDATE seconda SET id = 2, legacy_id = 4712, status = 'draft', document_year = NULL, document_number = NULL,
				issued_at = NULL, closed_on = NULL, closed_reason = NULL`)
			esegui(c, `INSERT INTO sales SELECT * FROM seconda`)
			esegui(c, `DROP TABLE seconda`)
		}), []Voce{voceAccesso(senza, 2)}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dir, o := preparaImport(t, c.ritocca)
			es := importa(t, o)
			r := controllaBloccato(t, dir, o, es)
			if got := soloVociAccesso(r.Differenze); !reflect.DeepEqual(got, c.voci) {
				b, _ := json.Marshal(r.Differenze)
				t.Errorf("differenze %s, attese sull'accesso %+v", b, c.voci)
			}
			_, b := leggiReport(t, o.Report)
			for _, x := range []string{"altro-nome-inventato", "image/webp", "4711", "4712", chiaveMedia(3), chiaveMedia(4)} {
				if strings.Contains(string(b), x) {
					t.Errorf("il report contiene %q", x)
				}
			}
		})
	}
}

// inventario: VEN-31
// D-161: il trigger della 0029 rifiuta le sole modifiche che danno un id_flask o accendono l'accesso storico a una
// vendita senza revisione 1 sigillata, come sales_legacy_access_requires_seal_update dello standalone; le permette con
// la revisione 1 sigillata, e lascia passare gli INSERT (l'import li scrive prima delle revisioni e dei sigilli), lo
// spegnimento, il togliere l'id_flask, le modifiche che non cambiano quelle colonne e le altre colonne. Un id_flask
// già di un'altra vendita è il rifiuto dell'indice unico, non del trigger (come lo standalone).
func TestTriggerAccessoFlask(t *testing.T) {
	_, o := preparaImport(t, accessoAcceso)
	if es := importa(t, o); es.Verdetto != Riconciliato {
		t.Fatalf("verdetto %s", es.Verdetto)
	}
	d, err := db.Apri(o.Destinazione)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	var sql0029 string
	if err := d.Lettura.QueryRow(`SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = 'vendite_accesso_flask_richiede_sigillo'`).
		Scan(&sql0029); err != nil {
		t.Fatalf("trigger nel database importato: %v", err)
	}
	m := migrato(t)
	var voluto string
	if err := m.Lettura.QueryRow(`SELECT sql FROM sqlite_schema WHERE type = 'trigger' AND name = 'vendite_accesso_flask_richiede_sigillo'`).
		Scan(&voluto); err != nil || voluto != sql0029 {
		t.Fatalf("trigger diverso dal database migrato: %v", err)
	}
	w := d.Scrittura
	rifiuto := func(nome, q string, args ...any) {
		t.Helper()
		if _, err := w.Exec(q, args...); err == nil || !strings.Contains(err.Error(), "revisione 1 sigillata") {
			t.Errorf("%s: %v, atteso il rifiuto del trigger", nome, err)
		}
	}
	passa := func(nome, q string, args ...any) {
		t.Helper()
		if _, err := w.Exec(q, args...); err != nil {
			t.Errorf("%s: %v", nome, err)
		}
	}
	// Vendita 1 importata: revisione 1 sigillata.
	passa("id_flask cambiato con la revisione 1 sigillata", `UPDATE vendite SET id_flask = 900 WHERE id = 1`)
	passa("accesso spento", `UPDATE vendite SET accesso_flask_spento_il = '2026-12-01T00:00:00.000000Z' WHERE id = 1`)
	passa("accesso riacceso con la revisione 1 sigillata", `UPDATE vendite SET accesso_flask_spento_il = NULL WHERE id = 1`)

	// Vendite senza revisioni: INSERT come l'import, con l'id_flask e l'accesso acceso, passa.
	const nuova = `INSERT INTO vendite (id, data_vendita, canale, descrizione, acquirente_nome, id_flask, accesso_flask_spento_il,
		creato_il, aggiornato_il) VALUES (?, '2025-01-02', 'Altro', 'Oggetto inventato', 'Acquirente inventato', ?, ?,
		'2025-01-02T00:00:00.000000Z', '2025-01-02T00:00:00.000000Z')`
	passa("INSERT con id_flask e accesso acceso", nuova, 20, 920, nil)
	passa("INSERT con id_flask e accesso spento", nuova, 21, 921, "2025-01-03T00:00:00.000000Z")
	passa("INSERT senza id_flask", nuova, 22, nil, nil)

	rifiuto("id_flask cambiato senza sigillo", `UPDATE vendite SET id_flask = 930 WHERE id = 20`)
	rifiuto("id_flask dato senza sigillo", `UPDATE vendite SET id_flask = 931 WHERE id = 22`)
	rifiuto("accesso acceso senza sigillo", `UPDATE vendite SET accesso_flask_spento_il = NULL WHERE id = 21`)
	rifiuto("id_flask e accesso insieme senza sigillo", `UPDATE vendite SET id_flask = 932, accesso_flask_spento_il = NULL WHERE id = 21`)
	passa("stesso id_flask riscritto", `UPDATE vendite SET id_flask = id_flask, accesso_flask_spento_il = NULL WHERE id = 20`)
	passa("altra colonna", `UPDATE vendite SET descrizione = 'Altro oggetto', aggiornato_il = '2025-02-01T00:00:00.000000Z' WHERE id = 20`)
	passa("id_flask nuovo con l'accesso spento", `UPDATE vendite SET id_flask = 933 WHERE id = 21`)
	passa("id_flask tolto", `UPDATE vendite SET id_flask = NULL WHERE id = 20`)
	if _, err := w.Exec(`UPDATE vendite SET id_flask = 900 WHERE id = 22`); err == nil || strings.Contains(err.Error(), "revisione 1") ||
		!strings.Contains(err.Error(), "UNIQUE") {
		t.Errorf("id_flask di un'altra vendita: %v, atteso l'indice unico", err)
	}

	// Una revisione sigillata che non è la 1 non basta; la revisione 1 sigillata sì.
	const revisione = `INSERT INTO revisioni_vendite (vendita_id, revisione_precedente_id, numero_revisione, anno_documento,
		numero_documento, data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome,
		condizioni_garanzia, hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
		SELECT 22, NULL, ?, anno_documento, numero_documento + 50, data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal,
		garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia, randomblob(32), token_pubblico_scade_il, emessa_il, creato_il
		FROM revisioni_vendite WHERE id = 1`
	sigilla := func(numero int) {
		t.Helper()
		passa("revisione", revisione, numero)
		passa("sigillo", `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il)
			SELECT id, '2025-01-04T00:00:00.000000Z' FROM revisioni_vendite WHERE vendita_id = 22 AND numero_revisione = ?`, numero)
	}
	sigilla(2)
	rifiuto("id_flask con la sola revisione 2 sigillata", `UPDATE vendite SET id_flask = 940 WHERE id = 22`)
	passa("revisione 1 aperta", revisione, 1)
	rifiuto("id_flask con la revisione 1 non sigillata", `UPDATE vendite SET id_flask = 940 WHERE id = 22`)
	passa("sigillo della revisione 1", `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il)
		SELECT id, '2025-01-04T00:00:00.000000Z' FROM revisioni_vendite WHERE vendita_id = 22 AND numero_revisione = 1`)
	passa("id_flask con la revisione 1 sigillata", `UPDATE vendite SET id_flask = 940 WHERE id = 22`)
}
