package vendite

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
)

// L'emissione (slice 152, VEN-11, VEN-12, VEN-13), come OnlineSales.issue_sale/3 e i test di online_sales_test.exs dello
// standalone a go-baseline («issuance allocates document identity and freezes seller, buyer, and warranty snapshots»,
// «annual numbering advances without reusing failed audit allocations», «issuance snapshots content-addressed photos and
// seals the revision», «concurrent issuance allocates distinct annual document numbers»), più il trigger
// sale_revisions_validate_chain portato nel codice. Tutti i dati sono inventati.

// profiloProva scrive il profilo del negozio con i campi facoltativi dati (colonna → valore; nil per NULL).
func profiloProva(t *testing.T, d *db.DB, extra map[string]any) {
	t.Helper()
	col := map[string]any{"nome": "Negozio Prova", "ragione_sociale": "Negozio Prova S.r.l.", "indirizzo": "Via Inventata 1",
		"cap": "00000", "citta": "Paese di Prova", "provincia": "PR", "email": "negozio@example.test", "email_vendite": nil,
		"telefono": "000 000", "partita_iva": "00000000000", "condizioni_garanzia": "Condizioni di garanzia inventate."}
	for k, v := range extra {
		col[k] = v
	}
	var nomi, segni []string
	var args []any
	for _, k := range slices.Sorted(maps.Keys(col)) {
		nomi, segni, args = append(nomi, k), append(segni, "?"), append(args, col[k])
	}
	eseguiSQL(t, d, `INSERT INTO profilo_negozio (`+strings.Join(nomi, ", ")+`, creato_il, aggiornato_il) VALUES (`+
		strings.Join(segni, ", ")+`, ?, ?)`, append(args, istanteProva, istanteProva)...)
}

// emetti emette la bozza id e vuole che riesca.
func emetti(t *testing.T, v *Vendite, id int64) Emissione {
	t.Helper()
	e, err := v.Emetti(ctx, id, chi)
	if err != nil {
		t.Fatalf("emissione di %d: %v", id, err)
	}
	return e
}

// sequenze sono le righe di sequenze_documenti_cortesia come «anno:ultimo».
func sequenze(t *testing.T, d *db.DB) []string {
	t.Helper()
	righe, err := d.Lettura.Query(`SELECT anno, ultimo_numero FROM sequenze_documenti_cortesia ORDER BY anno`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var v []string
	for righe.Next() {
		var a, n int64
		if err := righe.Scan(&a, &n); err != nil {
			t.Fatal(err)
		}
		v = append(v, fmt.Sprintf("%d:%d", a, n))
	}
	return v
}

// colonneRevisione legge la revisione rev come testo (NULL: «<nil>»; i BLOB in esadecimale).
func colonneRevisione(t *testing.T, d *db.DB, rev int64) map[string]string {
	t.Helper()
	righe, err := d.Lettura.Query(`SELECT * FROM revisioni_vendite WHERE id = ?`, rev)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	nomi, _ := righe.Columns()
	if !righe.Next() {
		t.Fatalf("revisione %d assente", rev)
	}
	valori := make([]any, len(nomi))
	dest := make([]any, len(nomi))
	for i := range valori {
		dest[i] = &valori[i]
	}
	if err := righe.Scan(dest...); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for i, n := range nomi {
		switch x := valori[i].(type) {
		case nil:
			out[n] = "<nil>"
		case []byte:
			out[n] = hex.EncodeToString(x)
		default:
			out[n] = fmt.Sprint(x)
		}
	}
	return out
}

// tokenNelDatabase sono le colonne (tabella.colonna) di ogni tabella che contengono il testo dato, anche dentro un BLOB.
func tokenNelDatabase(t *testing.T, d *db.DB, testo string) []string {
	t.Helper()
	righe, err := d.Lettura.Query(`SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	var tabelle []string
	for righe.Next() {
		var n string
		if err := righe.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tabelle = append(tabelle, n)
	}
	_ = righe.Close() // solo lettura
	var dove []string
	for _, tab := range tabelle {
		cols, err := d.Lettura.Query(`SELECT name FROM pragma_table_info(?)`, tab)
		if err != nil {
			t.Fatal(err)
		}
		var nomi []string
		for cols.Next() {
			var n string
			if err := cols.Scan(&n); err != nil {
				t.Fatal(err)
			}
			nomi = append(nomi, n)
		}
		_ = cols.Close() // solo lettura
		for _, c := range nomi {
			if conta(t, d, `SELECT count(*) FROM "`+tab+`" WHERE instr(CAST("`+c+`" AS BLOB), CAST(? AS BLOB)) > 0`, testo) > 0 {
				dove = append(dove, tab+"."+c)
			}
		}
	}
	return dove
}

var reToken = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// inventario: VEN-11, VEN-12, VEN-13
// Una bozza del 29/02/2024 con 12 mesi, il prezzo, due foto e il profilo del negozio: diventa «issued» con l'anno 2024
// (della data di vendita, non di oggi), il numero 1 e l'ora di emissione; la revisione 1 fotografa la vendita e il profilo
// (inizio garanzia = data di vendita, fine 28/02/2025, link fino al 28/02/2027 23:59:59.999999 UTC), ha l'impronta
// SHA-256 del testo del token e niente precedente; le foto sono copiate (le righe della bozza restano), la revisione è
// sigillata e non prende più foto; sale.issued con il documento e la revisione. Il token ha 43 caratteri base64url (32
// byte) e non è da nessuna parte nel database; due emissioni danno token diversi.
func TestEmettiBozza(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, map[string]any{"email_vendite": "vendite@example.test", "telefono": nil})
	id := crea(t, p.v, minimo("sale_on", "2024-02-29", "warranty_months", "12", "price_euros", "159", "serial_number", "SN-1",
		"buyer_city", "Città Inventata", "buyer_email", "acquirente@example.test", "internal_notes", "Nota interna inventata"))
	p.allega(t, id, 1)
	p.allega(t, id, 2)
	// Le foto della bozza hanno un'ora di prima: la copia prende l'ora dell'emissione.
	eseguiSQL(t, p.d, `UPDATE foto_vendite SET creato_il = '2026-01-01T08:00:00.000000Z' WHERE vendita_id = ?`, id)
	bozza := colonne(t, p.d, id)
	e := emetti(t, p.v, id)
	if e.Codice != "V-2024-0001" || !reToken.MatchString(e.Token) {
		t.Fatalf("emissione %q token di %d caratteri", e.Codice, len(e.Token))
	}
	if b, err := base64.RawURLEncoding.DecodeString(e.Token); err != nil || len(b) != 32 {
		t.Fatalf("token: %d byte, %v", len(b), err)
	}
	v := colonne(t, p.d, id)
	for k, x := range map[string]string{"stato": "issued", "anno_documento": "2024", "numero_documento": "1",
		"emessa_il": istanteProva, "aggiornato_il": istanteProva, "data_chiusura": "<nil>", "motivo_chiusura": "<nil>"} {
		if v[k] != x {
			t.Errorf("vendita %s = %q, attesa %q", k, v[k], x)
		}
	}
	for _, k := range []string{"data_vendita", "descrizione", "prezzo_centesimi", "note_interne", "creato_il", "cancellata_il"} {
		if v[k] != bozza[k] {
			t.Errorf("vendita %s cambiata: %q → %q", k, bozza[k], v[k])
		}
	}
	r := colonneRevisione(t, p.d, e.Revisione)
	atteso := map[string]string{"vendita_id": strconv.FormatInt(id, 10), "revisione_precedente_id": "<nil>", "numero_revisione": "1",
		"anno_documento": "2024", "numero_documento": "1", "data_vendita": "2024-02-29", "canale": "Vinted",
		"descrizione": "Anello inventato", "numero_serie": "SN-1", "prezzo_centesimi": "15900", "prezzo_testo": "<nil>",
		"mesi_garanzia": "12", "garanzia_dal": "2024-02-29", "garanzia_al": "2025-02-28", "acquirente_nome": "Acquirente Prova",
		"acquirente_indirizzo": "<nil>", "acquirente_cap": "<nil>", "acquirente_citta": "Città Inventata",
		"acquirente_provincia": "<nil>", "acquirente_email": "acquirente@example.test", "acquirente_telefono": "<nil>",
		"acquirente_id_fiscale": "<nil>", "venditore_nome": "Negozio Prova", "venditore_ragione_sociale": "Negozio Prova S.r.l.",
		"venditore_indirizzo": "Via Inventata 1", "venditore_cap": "00000", "venditore_citta": "Paese di Prova",
		"venditore_provincia": "PR", "venditore_email": "negozio@example.test", "venditore_email_vendite": "vendite@example.test",
		"venditore_telefono": "<nil>", "venditore_partita_iva": "00000000000",
		"condizioni_garanzia": "Condizioni di garanzia inventate.", "hash_token_pubblico": hex.EncodeToString(ImprontaToken(e.Token)),
		"token_pubblico_scade_il": "2027-02-28T23:59:59.999999Z", "emessa_il": istanteProva, "creato_il": istanteProva,
		"id": strconv.FormatInt(e.Revisione, 10)}
	if len(r) != len(atteso) {
		t.Errorf("colonne della revisione %d, attese %d: una colonna nuova va guardata qui", len(r), len(atteso))
	}
	for k, x := range atteso {
		if r[k] != x {
			t.Errorf("revisione %s = %q, attesa %q", k, r[k], x)
		}
	}
	if r["hash_token_pubblico"] == hex.EncodeToString([]byte(e.Token)) || len(ImprontaToken(e.Token)) != 32 {
		t.Error("l'impronta non è lo SHA-256 del token")
	}
	bozzaFoto := conta(t, p.d, `SELECT count(*) FROM foto_vendite WHERE vendita_id = ?`, id)
	stesse := conta(t, p.d, `SELECT count(*) FROM foto_revisioni_vendite r JOIN foto_vendite f ON f.vendita_id = ?
		AND f.posizione = r.posizione AND f.chiave = r.chiave AND f.nome_file = r.nome_file AND f.tipo_mime = r.tipo_mime
		AND f.byte = r.byte AND f.sha256 = r.sha256 WHERE r.revisione_vendita_id = ? AND r.creato_il = ?`, id, e.Revisione, istanteProva)
	if bozzaFoto != 2 || stesse != 2 || conta(t, p.d, `SELECT count(*) FROM foto_revisioni_vendite`) != 2 {
		t.Errorf("foto: bozza %d, copiate uguali %d", bozzaFoto, stesse)
	}
	if got := posizioni(p.visibili(t, id)); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("foto visibili %v", got)
	}
	if conta(t, p.d, `SELECT count(*) FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ? AND sigillata_il = ?`, e.Revisione, istanteProva) != 1 {
		t.Error("revisione non sigillata")
	}
	if _, err := p.d.Scrittura.Exec(`INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime,
		byte, sha256, creato_il) SELECT revisione_vendita_id, 9, chiave, nome_file, tipo_mime, byte, sha256, creato_il
		FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? LIMIT 1`, e.Revisione); err == nil {
		t.Error("una foto entra in una revisione sigillata")
	}
	if got := righeAudit(t, p.d, "sale.issued", id); !slices.Equal(got, []string{`ok {"document":"V-2024-0001","revision":1}`}) {
		t.Errorf("audit %v", got)
	}
	if got := sequenze(t, p.d); !slices.Equal(got, []string{"2024:1"}) {
		t.Errorf("contatori %v", got)
	}
	if dove := tokenNelDatabase(t, p.d, e.Token); len(dove) != 0 {
		t.Errorf("il token in chiaro è nel database: %v", dove)
	}
	altra := emetti(t, p.v, crea(t, p.v, minimo("sale_on", "2024-12-31")))
	if altra.Token == e.Token || altra.Codice != "V-2024-0002" {
		t.Errorf("seconda emissione %q, stesso token %v", altra.Codice, altra.Token == e.Token)
	}
	s := scheda(t, p.v, id)
	if s.Stato != StatoEmessa || s.Codice() != "V-2024-0001" || len(s.Revisioni) != 1 || s.Revisioni[0].Numero != 1 {
		t.Errorf("scheda %+v", s)
	}
}

// inventario: VEN-11
// Il prezzo importato come testo, la data di fine mese e zero mesi: la revisione copia il testo e i centesimi così come
// sono, garanzia di zero mesi (fine = inizio), link fino a 24 mesi dopo; il profilo con i campi facoltativi NULL e vuoti
// li copia com'è (NULL resta NULL, vuoto resta vuoto).
func TestEmettiCopiaComEra(t *testing.T) {
	v, d := prova(t)
	profiloProva(t, d, map[string]any{"ragione_sociale": nil, "indirizzo": "", "email_vendite": "", "partita_iva": nil})
	testo, cent := "Cento euro circa", int64(9999)
	id := metti(t, d, vendita{data: "2025-01-31", prezzoTesto: &testo, prezzo: &cent})
	eseguiSQL(t, d, `UPDATE vendite SET mesi_garanzia = 0 WHERE id = ?`, id)
	e := emetti(t, v, id)
	r := colonneRevisione(t, d, e.Revisione)
	for k, x := range map[string]string{"prezzo_testo": testo, "prezzo_centesimi": "9999", "garanzia_dal": "2025-01-31",
		"garanzia_al": "2025-01-31", "token_pubblico_scade_il": "2027-01-31T23:59:59.999999Z", "venditore_ragione_sociale": "<nil>",
		"venditore_indirizzo": "", "venditore_email_vendite": "", "venditore_partita_iva": "<nil>", "numero_serie": "<nil>"} {
		if r[k] != x {
			t.Errorf("revisione %s = %q, attesa %q", k, r[k], x)
		}
	}
	if e.Codice != "V-2025-0001" {
		t.Errorf("codice %q", e.Codice)
	}
	// Fine mese due volte: 31/01/2022 + 1 mese = 28/02/2022, + 24 mesi = 28/02/2024 (non il 29: i mesi si contano dalla
	// fine della garanzia, non dalla data di vendita).
	fm := metti(t, d, vendita{data: "2022-01-31"})
	eseguiSQL(t, d, `UPDATE vendite SET mesi_garanzia = 1 WHERE id = ?`, fm)
	r = colonneRevisione(t, d, emetti(t, v, fm).Revisione)
	if r["garanzia_al"] != "2022-02-28" || r["token_pubblico_scade_il"] != "2024-02-28T23:59:59.999999Z" {
		t.Errorf("fine mese: garanzia %s, link %s", r["garanzia_al"], r["token_pubblico_scade_il"])
	}
}

// inventario: VEN-12
// La numerazione: l'anno della data di vendita; un'emissione fallita (la riga d'audit che non si scrive) non consuma il
// numero e lascia la bozza; poi 1 e 2 nel 2026 e di nuovo 1 nel 2027; il contatore importato continua (42 dopo 41); oltre
// 9999 il numero si allunga senza troncare; la coppia anno e numero è unica nel database.
func TestNumerazioneAnnuale(t *testing.T) {
	v, d := prova(t)
	profiloProva(t, d, nil)
	prima := crea(t, v, minimo("sale_on", "2026-01-01"))
	eseguiSQL(t, d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	if _, err := v.Emetti(ctx, prima, chi); err == nil {
		t.Fatal("emessa senza audit")
	}
	if colonne(t, d, prima)["stato"] != "draft" || conta(t, d, `SELECT count(*) FROM revisioni_vendite`) != 0 || len(sequenze(t, d)) != 0 {
		t.Fatal("l'emissione fallita ha lasciato qualcosa")
	}
	eseguiSQL(t, d, `DROP TRIGGER audit_rotto`)
	if e := emetti(t, v, prima); e.Codice != "V-2026-0001" {
		t.Errorf("prima %q", e.Codice)
	}
	if e := emetti(t, v, crea(t, v, minimo("sale_on", "2026-08-01"))); e.Codice != "V-2026-0002" {
		t.Errorf("seconda %q", e.Codice)
	}
	if e := emetti(t, v, crea(t, v, minimo("sale_on", "2027-01-01"))); e.Codice != "V-2027-0001" {
		t.Errorf("anno dopo %q", e.Codice)
	}
	// L'orologio del negozio è il 20/11/2026: una vendita del 2025 prende un numero del 2025.
	if e := emetti(t, v, crea(t, v, minimo("sale_on", "2025-12-31"))); e.Codice != "V-2025-0001" {
		t.Errorf("anno della vendita %q", e.Codice)
	}
	// Il contatore importato dallo standalone continua da dove era.
	eseguiSQL(t, d, `INSERT INTO sequenze_documenti_cortesia (anno, ultimo_numero) VALUES (2023, 41), (2022, 9999)`)
	if e := emetti(t, v, crea(t, v, minimo("sale_on", "2023-06-01"))); e.Codice != "V-2023-0042" {
		t.Errorf("dopo l'import %q", e.Codice)
	}
	if e := emetti(t, v, crea(t, v, minimo("sale_on", "2022-06-01"))); e.Codice != "V-2022-10000" {
		t.Errorf("oltre 9999 %q", e.Codice)
	}
	if got := sequenze(t, d); !slices.Equal(got, []string{"2022:10000", "2023:42", "2025:1", "2026:2", "2027:1"}) {
		t.Errorf("contatori %v", got)
	}
	// Un numero già usato (un contatore rimesso indietro a mano) non si riusa: il database rifiuta e niente cambia.
	eseguiSQL(t, d, `UPDATE sequenze_documenti_cortesia SET ultimo_numero = 1 WHERE anno = 2026`)
	doppia := crea(t, v, minimo("sale_on", "2026-03-01"))
	if _, err := v.Emetti(ctx, doppia, chi); err == nil {
		t.Fatal("numero riusato")
	}
	if colonne(t, d, doppia)["stato"] != "draft" || !slices.Contains(sequenze(t, d), "2026:1") {
		t.Error("il rifiuto ha lasciato qualcosa")
	}
	if n := conta(t, d, `SELECT count(*) FROM vendite WHERE anno_documento = 2026 AND numero_documento = 2`); n != 1 {
		t.Errorf("V-2026-0002 su %d vendite", n)
	}
}

// inventario: VEN-11, VEN-12, VEN-32
// Un'emissione che fallisce in qualunque passo (vendita, revisione, catena, foto, sigillo, audit) non lascia niente:
// la bozza resta bozza con le sue foto, nessuna revisione, foto di revisione o sigillo, nessuna riga sale.issued, il
// contatore com'era (il numero non si consuma). Dopo, la stessa bozza si emette con il numero che toccava.
func TestEmissioneFallitaNonConsumaIlNumero(t *testing.T) {
	guasti := map[string]string{
		"vendita":   `CREATE TRIGGER guasto BEFORE UPDATE ON vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"revisione": `CREATE TRIGGER guasto BEFORE INSERT ON revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		// Il profilo cambia sotto la revisione: la catena non torna più.
		"catena":    `CREATE TRIGGER guasto AFTER INSERT ON revisioni_vendite BEGIN UPDATE profilo_negozio SET nome = 'Altro'; END`,
		"foto":      `CREATE TRIGGER guasto BEFORE INSERT ON foto_revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"sigillo":   `CREATE TRIGGER guasto BEFORE INSERT ON sigilli_revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"audit":     `CREATE TRIGGER guasto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.issued' BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"contatore": `CREATE TRIGGER guasto BEFORE UPDATE ON sequenze_documenti_cortesia BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
	}
	for nome, guasto := range guasti {
		t.Run(nome, func(t *testing.T) {
			p := provaConFoto(t)
			profiloProva(t, p.d, nil)
			emetti(t, p.v, crea(t, p.v, minimo()))
			id := crea(t, p.v, minimo())
			p.allega(t, id, 1)
			eseguiSQL(t, p.d, guasto)
			_, err := p.v.Emetti(ctx, id, chi)
			if err == nil {
				t.Fatal("emessa con il guasto")
			}
			if nome == "catena" && !errors.Is(err, ErrCatenaNonValida) {
				t.Errorf("catena: %v", err)
			}
			if c := colonne(t, p.d, id); c["stato"] != "draft" || c["anno_documento"] != "<nil>" || c["emessa_il"] != "<nil>" {
				t.Errorf("vendita %v", c)
			}
			for q, n := range map[string]int{`SELECT count(*) FROM revisioni_vendite`: 1, `SELECT count(*) FROM foto_revisioni_vendite`: 0,
				`SELECT count(*) FROM sigilli_revisioni_vendite`: 1, `SELECT count(*) FROM foto_vendite`: 1,
				`SELECT count(*) FROM eventi_audit WHERE azione = 'sale.issued'`: 1} {
				if got := conta(t, p.d, q); got != n {
					t.Errorf("%s: %d, atteso %d", q, got, n)
				}
			}
			if got := sequenze(t, p.d); !slices.Equal(got, []string{"2026:1"}) {
				t.Errorf("contatori %v", got)
			}
			eseguiSQL(t, p.d, `DROP TRIGGER guasto`)
			if nome == "catena" {
				eseguiSQL(t, p.d, `UPDATE profilo_negozio SET nome = 'Negozio Prova'`)
			}
			if e := emetti(t, p.v, id); e.Codice != "V-2026-0002" {
				t.Errorf("dopo il guasto %q", e.Codice)
			}
		})
	}
}

// inventario: VEN-11
// I rifiuti prima di scrivere: una vendita che non c'è o nel cestino (ErrVenditaNonTrovata), una già emessa o chiusa
// (ErrNonInBozza), senza il profilo del negozio (ErrSenzaProfilo), dati della revisione che create_changeset rifiuta
// (ErrRevisioneNonValida: articolo oltre 2000 grafemi o acquirente oltre 255 importati, nome del negozio oltre 255,
// condizioni di garanzia vuote). Niente cambia e il contatore non si tocca.
func TestEmettiRifiuti(t *testing.T) {
	v, d := prova(t)
	id := crea(t, v, minimo())
	cestino := metti(t, d, vendita{cestino: true})
	emessa := metti(t, d, vendita{anno: 2026, numero: 5})
	chiusa := metti(t, d, vendita{anno: 2026, numero: 6, stato: "returned"})
	if _, err := v.Emetti(ctx, id, chi); !errors.Is(err, ErrSenzaProfilo) {
		t.Fatalf("senza profilo: %v", err)
	}
	// Lo stato si guarda prima del profilo (require_status/2 prima di fetch_profile/1).
	for _, x := range []int64{emessa, chiusa} {
		if _, err := v.Emetti(ctx, x, chi); !errors.Is(err, ErrNonInBozza) {
			t.Errorf("%d senza profilo: %v", x, err)
		}
	}
	profiloProva(t, d, nil)
	lunga := metti(t, d, vendita{descrizione: strings.Repeat("é", 2001)})
	// Testi di soli spazi (importati: la pagina li ripulisce): Ecto li fa nil e validate_required li rifiuta.
	spazi := metti(t, d, vendita{descrizione: " \t\n "})
	spaziAcq := metti(t, d, vendita{acquirente: "\u00a0 "})
	lungo := metti(t, d, vendita{acquirente: strings.Repeat("a", 256)})
	giusta := metti(t, d, vendita{descrizione: strings.Repeat("é", 2000), acquirente: strings.Repeat("a", 255)})
	for nome, c := range map[string]struct {
		id  int64
		err error
	}{"assente": {999, ErrVenditaNonTrovata}, "zero": {0, ErrVenditaNonTrovata}, "cestino": {cestino, ErrVenditaNonTrovata},
		"emessa": {emessa, ErrNonInBozza}, "chiusa": {chiusa, ErrNonInBozza}, "articolo lungo": {lunga, ErrRevisioneNonValida},
		"acquirente lungo": {lungo, ErrRevisioneNonValida}, "articolo di spazi": {spazi, ErrRevisioneNonValida},
		"acquirente di spazi": {spaziAcq, ErrRevisioneNonValida}} {
		if _, err := v.Emetti(ctx, c.id, chi); !errors.Is(err, c.err) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	eseguiSQL(t, d, `UPDATE profilo_negozio SET condizioni_garanzia = ''`)
	if _, err := v.Emetti(ctx, id, chi); !errors.Is(err, ErrRevisioneNonValida) {
		t.Errorf("condizioni vuote: %v", err)
	}
	eseguiSQL(t, d, `UPDATE profilo_negozio SET condizioni_garanzia = ' '`)
	if _, err := v.Emetti(ctx, id, chi); !errors.Is(err, ErrRevisioneNonValida) {
		t.Errorf("condizioni di spazi: %v", err)
	}
	eseguiSQL(t, d, `UPDATE profilo_negozio SET condizioni_garanzia = 'C', nome = '  '`)
	if _, err := v.Emetti(ctx, id, chi); !errors.Is(err, ErrRevisioneNonValida) {
		t.Errorf("nome del negozio di spazi: %v", err)
	}
	eseguiSQL(t, d, `UPDATE profilo_negozio SET condizioni_garanzia = 'C', nome = ?`, strings.Repeat("n", 256))
	if _, err := v.Emetti(ctx, id, chi); !errors.Is(err, ErrRevisioneNonValida) {
		t.Errorf("nome del negozio lungo: %v", err)
	}
	if conta(t, d, `SELECT count(*) FROM revisioni_vendite`)+conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.issued'`) != 0 ||
		len(sequenze(t, d)) != 0 || colonne(t, d, id)["stato"] != "draft" || colonne(t, d, cestino)["stato"] != "draft" {
		t.Fatal("un rifiuto ha scritto")
	}
	// Al limite: 2000 grafemi (di due punti di codice ciascuno), 255 caratteri, nome di 255 e condizioni di un carattere.
	eseguiSQL(t, d, `UPDATE profilo_negozio SET nome = ?`, strings.Repeat("n", 255))
	if e := emetti(t, v, giusta); e.Codice != "V-2026-0001" {
		t.Errorf("al limite %q", e.Codice)
	}
}

// inventario: VEN-12
// Emissioni insieme (concurrent issuance allocates distinct annual document numbers): otto bozze dello stesso anno emesse
// da otto goroutine che partono insieme hanno i numeri da 1 a 8, uno ciascuna; due emissioni insieme della stessa bozza:
// una sola riesce, l'altra è ErrNonInBozza, e il contatore conta una volta. Da far girare anche con -race.
func TestEmissioniConcorrenti(t *testing.T) {
	v, d := prova(t)
	profiloProva(t, d, nil)
	var ids []int64
	for i := range 8 {
		ids = append(ids, crea(t, v, minimo("buyer_display_name", "Acquirente "+strconv.Itoa(i))))
	}
	via := make(chan struct{})
	var wg sync.WaitGroup
	codici := make([]string, len(ids))
	errs := make([]error, len(ids))
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-via
			e, err := v.Emetti(context.Background(), id, chi)
			codici[i], errs[i] = e.Codice, err
		}()
	}
	close(via)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("emissione %d: %v", i, err)
		}
	}
	slices.Sort(codici)
	var attesi []string
	for n := 1; n <= len(ids); n++ {
		attesi = append(attesi, fmt.Sprintf("V-2026-%04d", n))
	}
	if !slices.Equal(codici, attesi) {
		t.Fatalf("codici %v", codici)
	}
	stessa := crea(t, v, minimo())
	via = make(chan struct{})
	risultati := make([]error, 2)
	for i := range risultati {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-via
			_, risultati[i] = v.Emetti(context.Background(), stessa, chi)
		}()
	}
	close(via)
	wg.Wait()
	riuscite, bozza := 0, 0
	for _, err := range risultati {
		switch {
		case err == nil:
			riuscite++
		case errors.Is(err, ErrNonInBozza):
			bozza++
		default:
			t.Errorf("errore %v", err)
		}
	}
	if riuscite != 1 || bozza != 1 {
		t.Fatalf("riuscite %d, non più bozza %d", riuscite, bozza)
	}
	if got := sequenze(t, d); !slices.Equal(got, []string{"2026:9"}) {
		t.Errorf("contatori %v", got)
	}
	if n := conta(t, d, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`, stessa); n != 1 {
		t.Errorf("%d revisioni della stessa bozza", n)
	}
}

// inventario: VEN-11
// La vendita cambia dentro la transazione fra la lettura e l'UPDATE (un trigger sul contatore la emette con un altro
// numero, o la mette nel cestino): l'UPDATE condizionato a «bozza fuori dal cestino» non prende la riga, l'emissione è
// ErrNonInBozza e niente resta, nemmeno il numero né il cambio del trigger. È la difesa che non lascia riscrivere il
// numero di un documento già emesso.
func TestEmettiGuardiaDellUpdate(t *testing.T) {
	for nome, cambio := range map[string]string{
		"emessa":  `UPDATE vendite SET stato = 'issued', anno_documento = 1999, numero_documento = 1, emessa_il = '` + istanteProva + `'`,
		"cestino": `UPDATE vendite SET cancellata_il = '` + istanteProva + `'`,
	} {
		t.Run(nome, func(t *testing.T) {
			v, d := prova(t)
			profiloProva(t, d, nil)
			id := crea(t, v, minimo())
			eseguiSQL(t, d, `CREATE TRIGGER cambia AFTER INSERT ON sequenze_documenti_cortesia BEGIN `+cambio+`; END`)
			if _, err := v.Emetti(ctx, id, chi); !errors.Is(err, ErrNonInBozza) {
				t.Fatalf("emissione: %v", err)
			}
			if c := colonne(t, d, id); c["stato"] != "draft" || c["anno_documento"] != "<nil>" || c["cancellata_il"] != "<nil>" {
				t.Errorf("vendita %v", c)
			}
			if len(sequenze(t, d)) != 0 || conta(t, d, `SELECT count(*) FROM revisioni_vendite`) != 0 {
				t.Error("l'emissione annullata ha lasciato qualcosa")
			}
		})
	}
}

// copiaRevisione scrive nella transazione una revisione copiata da rev con le colonne date al posto delle sue (nil per
// NULL) e un'impronta nuova; dà l'id.
func copiaRevisione(t *testing.T, tx *sql.Tx, rev int64, cambi map[string]any) int64 {
	t.Helper()
	righe, err := tx.Query(`SELECT name FROM pragma_table_info('revisioni_vendite') WHERE name NOT IN ('id', 'hash_token_pubblico')`)
	if err != nil {
		t.Fatal(err)
	}
	var cols []string
	for righe.Next() {
		var n string
		if err := righe.Scan(&n); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, n)
	}
	_ = righe.Close() // solo lettura
	var sel []string
	var args []any
	for _, c := range cols {
		if x, ok := cambi[c]; ok {
			sel, args = append(sel, "?"), append(args, x)
		} else {
			sel = append(sel, c)
		}
	}
	r, err := tx.Exec(`INSERT INTO revisioni_vendite (`+strings.Join(cols, ", ")+`, hash_token_pubblico) SELECT `+strings.Join(sel, ", ")+
		`, randomblob(32) FROM revisioni_vendite WHERE id = ?`, append(args, rev)...)
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// inventario: VEN-11
// Il controllo della catena (sale_revisions_validate_chain, scelta tecnica 2): sulla revisione 1 di una vendita emessa
// passa; ogni campo della vendita e del profilo cambiato da solo (anche da un valore a NULL, da NULL a un valore e da
// NULL a vuoto, dove si può) la fa rifiutare, come la vendita non più «issued» o nel cestino e il profilo che manca. Le
// revisioni scritte a mano: la 2 con la precedente sigillata passa; la 1 con una precedente, la 2 senza, la 2 con la
// precedente senza sigillo, di un'altra vendita o con il numero sbagliato, l'inizio garanzia diverso dalla data, anno o
// numero del documento diversi: rifiutate.
func TestControllaCatena(t *testing.T) {
	v, d := prova(t)
	profiloProva(t, d, map[string]any{"email_vendite": nil})
	testo, cent := "Prezzo importato", int64(100)
	id := metti(t, d, vendita{serie: "SN", prezzoTesto: &testo, prezzo: &cent})
	eseguiSQL(t, d, `UPDATE vendite SET acquirente_email = 'a@example.test', acquirente_cap = '' WHERE id = ?`, id)
	rev := emetti(t, v, id).Revisione
	altra := emetti(t, v, metti(t, d, vendita{})).Revisione
	caso := func(nome string, ok bool, prepara func(tx *sql.Tx) int64) {
		t.Helper()
		tx, err := d.Scrittura.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }() // ogni caso lascia il database com'era
		r := prepara(tx)
		err = controllaCatena(ctx, tx, r)
		if ok && err != nil || !ok && !errors.Is(err, ErrCatenaNonValida) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	esegui := func(tx *sql.Tx, q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	caso("revisione 1", true, func(*sql.Tx) int64 { return rev })
	campiVendita := map[string]any{"data_vendita": "2026-10-16", "canale": "Etsy", "descrizione": "Altro", "numero_serie": nil,
		"prezzo_centesimi": nil, "prezzo_testo": nil, "mesi_garanzia": 12, "acquirente_nome": "Altro",
		"acquirente_indirizzo": "Via", "acquirente_cap": nil, "acquirente_citta": "", "acquirente_provincia": "PR",
		"acquirente_email": "b@example.test", "acquirente_telefono": "1", "acquirente_id_fiscale": "X",
		"anno_documento": 2025, "numero_documento": 99, "cancellata_il": istanteProva}
	for k, x := range campiVendita {
		caso("vendita."+k, false, func(tx *sql.Tx) int64 {
			esegui(tx, `UPDATE vendite SET `+k+` = ? WHERE id = ?`, x, id)
			return rev
		})
	}
	caso("vendita.stato", false, func(tx *sql.Tx) int64 {
		esegui(tx, `UPDATE vendite SET stato = 'returned', data_chiusura = '2026-11-01', motivo_chiusura = 'm' WHERE id = ?`, id)
		return rev
	})
	caso("vendita.prezzo_testo uguale", true, func(tx *sql.Tx) int64 {
		esegui(tx, `UPDATE vendite SET note_interne = 'le note non contano', aggiornato_il = ? WHERE id = ?`, istanteProva, id)
		return rev
	})
	campiProfilo := map[string]any{"nome": "Altro", "ragione_sociale": nil, "indirizzo": "", "cap": nil, "citta": nil,
		"provincia": nil, "email": nil, "email_vendite": "", "telefono": nil, "partita_iva": nil, "condizioni_garanzia": "Altre"}
	for k, x := range campiProfilo {
		caso("profilo."+k, false, func(tx *sql.Tx) int64 {
			esegui(tx, `UPDATE profilo_negozio SET `+k+` = ?`, x)
			return rev
		})
	}
	caso("profilo.sottotitolo", true, func(tx *sql.Tx) int64 {
		esegui(tx, `UPDATE profilo_negozio SET sottotitolo = 'non conta', codice_fiscale = 'non conta'`)
		return rev
	})
	caso("profilo assente", false, func(tx *sql.Tx) int64 {
		esegui(tx, `DELETE FROM profilo_negozio`)
		return rev
	})
	caso("revisione 2", true, func(tx *sql.Tx) int64 {
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 2, "revisione_precedente_id": rev})
	})
	caso("revisione 1 con la precedente", false, func(tx *sql.Tx) int64 {
		// Un'altra revisione 1 della stessa vendita: l'indice unico e il trigger della D-149 si tolgono per il caso (la
		// transazione li rimette).
		esegui(tx, `DROP INDEX revisioni_vendite_numero`)
		esegui(tx, `DROP TRIGGER revisioni_vendite_nessuna_riscrittura`)
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 1, "revisione_precedente_id": rev})
	})
	caso("revisione 2 senza precedente", false, func(tx *sql.Tx) int64 {
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 2, "revisione_precedente_id": nil})
	})
	caso("revisione 3 dopo la 1", false, func(tx *sql.Tx) int64 {
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 3, "revisione_precedente_id": rev})
	})
	caso("precedente di un'altra vendita", false, func(tx *sql.Tx) int64 {
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 2, "revisione_precedente_id": altra})
	})
	caso("precedente senza sigillo", false, func(tx *sql.Tx) int64 {
		r2 := copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 2, "revisione_precedente_id": rev})
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 3, "revisione_precedente_id": r2})
	})
	caso("precedente sigillata", true, func(tx *sql.Tx) int64 {
		r2 := copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 2, "revisione_precedente_id": rev})
		esegui(tx, `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (?, ?)`, r2, istanteProva)
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 3, "revisione_precedente_id": r2})
	})
	caso("inizio garanzia", false, func(tx *sql.Tx) int64 {
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 2, "revisione_precedente_id": rev,
			"garanzia_dal": "2026-10-14"})
	})
	caso("numero di revisione zero", false, func(tx *sql.Tx) int64 {
		esegui(tx, `PRAGMA ignore_check_constraints = ON`)
		defer esegui(tx, `PRAGMA ignore_check_constraints = OFF`)
		return copiaRevisione(t, tx, rev, map[string]any{"numero_revisione": 0, "revisione_precedente_id": nil})
	})
	if err := controllaCatena(ctx, mustTx(t, d), 999999); err == nil {
		t.Error("revisione assente accettata")
	}
}

// mustTx è una transazione di sola lettura chiusa alla fine del test.
func mustTx(t *testing.T, d *db.DB) *sql.Tx {
	t.Helper()
	tx, err := d.Lettura.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() }) // sola lettura
	return tx
}

// inventario: VEN-11
// add_months/2: il giorno che non c'è nel mese d'arrivo diventa l'ultimo (anche negli anni bisestili e nei secoli), zero
// mesi è la stessa data, l'ultima data ammessa (31/12/9987) arriva al 9999 con garanzia e conservazione; mesi negativi e
// date illeggibili sono un errore.
func TestAggiungiMesi(t *testing.T) {
	for _, c := range []struct {
		data   string
		mesi   int
		attesa string
	}{
		{"2024-02-29", 12, "2025-02-28"}, {"2024-01-31", 1, "2024-02-29"}, {"2023-01-31", 1, "2023-02-28"},
		{"2026-10-15", 0, "2026-10-15"}, {"2025-02-28", 24, "2027-02-28"}, {"2024-03-31", 11, "2025-02-28"},
		{"1900-01-31", 1, "1900-02-28"}, {"2000-01-31", 1, "2000-02-29"}, {"2024-12-31", 1, "2025-01-31"},
		{"2024-11-30", 1, "2024-12-30"}, {"2024-12-15", 13, "2026-01-15"}, {"2024-08-31", 1, "2024-09-30"},
		{"9987-12-31", 120, "9997-12-31"}, {"9997-12-31", 24, "9999-12-31"}, {"0001-01-01", 0, "0001-01-01"},
		{"0001-03-31", 11, "0002-02-28"},
	} {
		if got, err := AggiungiMesi(c.data, c.mesi); err != nil || got != c.attesa {
			t.Errorf("%s + %d = %q %v, attesa %s", c.data, c.mesi, got, err, c.attesa)
		}
	}
	for _, c := range []struct {
		data string
		mesi int
	}{{"2024-01-01", -1}, {"2024-02-30", 1}, {"24-01-01", 1}, {"", 0}, {"2024-01-01T00:00:00", 0}} {
		if got, err := AggiungiMesi(c.data, c.mesi); err == nil {
			t.Errorf("%q + %d = %q", c.data, c.mesi, got)
		}
	}
}

// inventario: VEN-13
// Il token in chiaro non esce mai dal risultato per sbaglio: stampato con %v, %+v, %#v, %s o in un errore impacchettato il
// risultato dell'emissione non lo mostra; l'impronta è lo SHA-256 del testo.
func TestEmissioneNonStampaIlToken(t *testing.T) {
	e := Emissione{Codice: "V-2026-0001", Revisione: 3, Token: "TOKEN-INVENTATO-0123456789-abcdefghijklmnop"}
	for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
		if s := fmt.Sprintf(f, e); strings.Contains(s, e.Token) || !strings.Contains(s, "V-2026-0001") {
			t.Errorf("%s: %q", f, s)
		}
	}
	if s := fmt.Errorf("x: %v", e).Error(); strings.Contains(s, e.Token) {
		t.Errorf("errore %q", s)
	}
	if got := hex.EncodeToString(ImprontaToken("abc")); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("impronta %s", got)
	}
}
