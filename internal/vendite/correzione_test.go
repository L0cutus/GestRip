package vendite

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// La correzione (slice 153, VEN-14, VEN-15), come OnlineSales.revise_sale/3 e i test di online_sales_test.exs dello
// standalone a go-baseline («issued sales cannot be edited or deleted and corrections append a new revision», «an explicit
// price clear removes inherited import-only text without accepting it from params», «invalid revision data does not
// replace the current version», «issued revisions reject direct updates and deletes at the database boundary», «an issued
// sale revised with the imported text left as it was keeps text and cents», «an imported text that is not an amount
// survives a revision of another field», «an issued sale revised with a new euro price drops the imported text», «a
// revision with a price that is not one is refused and the sale is untouched»). Tutti i dati sono inventati.

const istanteCorrezione = "2026-11-20T10:00:00.000000Z"

// correggi corregge la vendita id con il modulo m e vuole che riesca.
func correggi(t *testing.T, v *Vendite, id int64, m ModuloBozza) Emissione {
	t.Helper()
	e, err := v.Correggi(ctx, id, m, chi)
	if err != nil {
		t.Fatalf("correzione di %d: %v %+v", id, err, rifiutoDi(err))
	}
	return e
}

// fotoRevisione sono le foto della revisione rev come «posizione chiave nome tipo byte sha256 creato_il».
func fotoRevisione(t *testing.T, d *db.DB, rev int64) []string {
	t.Helper()
	righe, err := d.Lettura.Query(`SELECT posizione, chiave, nome_file, tipo_mime, byte, hex(sha256), creato_il
		FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? ORDER BY posizione`, rev)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var v []string
	for righe.Next() {
		var pos, n int64
		var k, nome, tipo, h, il string
		if err := righe.Scan(&pos, &k, &nome, &tipo, &n, &h, &il); err != nil {
			t.Fatal(err)
		}
		v = append(v, fmt.Sprintf("%d %s %s %s %d %s %s", pos, k, nome, tipo, n, h, il))
	}
	return v
}

// senzaOra toglie l'ultima parola (l'ora di creazione) da ogni foto.
func senzaOra(ff []string) []string {
	var v []string
	for _, f := range ff {
		v = append(v, f[:strings.LastIndex(f, " ")])
	}
	return v
}

// istantanea sono tutte le righe delle tabelle immutabili e della vendita id, per vedere che niente cambia.
func istantanea(t *testing.T, d *db.DB, id int64) string {
	t.Helper()
	var b strings.Builder
	revs := []int64{}
	righe, err := d.Lettura.Query(`SELECT id FROM revisioni_vendite WHERE vendita_id = ? ORDER BY id`, id)
	if err != nil {
		t.Fatal(err)
	}
	for righe.Next() {
		var r int64
		if err := righe.Scan(&r); err != nil {
			t.Fatal(err)
		}
		revs = append(revs, r)
	}
	_ = righe.Close() // sola lettura
	fmt.Fprintf(&b, "vendita %v\n", colonne(t, d, id))
	for _, r := range revs {
		fmt.Fprintf(&b, "revisione %v\nfoto %v\nsigilli %d\n", colonneRevisione(t, d, r), fotoRevisione(t, d, r),
			conta(t, d, `SELECT count(*) FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ?`, r))
	}
	fmt.Fprintf(&b, "audit %d contatori %v\n", conta(t, d, `SELECT count(*) FROM eventi_audit`), sequenze(t, d))
	return b.String()
}

// inventario: VEN-14
// Una vendita emessa con due foto e le note interne, corretta dal titolare un'ora dopo: la revisione 2 segue la 1 (la
// precedente), ha lo stesso documento, i campi corretti, il venditore dal profilo di adesso, un token nuovo (la sua
// impronta, mai il testo) con la scadenza contata dalla data, l'ora della correzione; la revisione 1 resta identica,
// colonna per colonna, con le sue foto e il suo sigillo; le foto della 1 sono copiate nella 2 (stesse chiavi, ora nuova),
// la 2 è sigillata e non prende foto; la vendita prende i campi corretti con aggiornato_il, tiene note interne, numero ed
// emissione; sale.revised con il documento e la revisione 2; nessun numero nuovo. Una seconda correzione dà la 3 dopo la 2.
func TestCorreggiVendita(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := crea(t, p.v, minimo("sale_on", "2025-01-31", "warranty_months", "12", "price_euros", "150", "internal_notes", "Nota interna inventata"))
	p.allega(t, id, 1)
	p.allega(t, id, 2)
	e1 := emetti(t, p.v, id)
	prima := colonneRevisione(t, p.d, e1.Revisione)
	fotoPrima := fotoRevisione(t, p.d, e1.Revisione)
	// Le foto della bozza non contano più: la correzione copia quelle della revisione corrente.
	eseguiSQL(t, p.d, `DELETE FROM foto_vendite WHERE vendita_id = ? AND posizione = 2`, id)
	// Il profilo cambia dopo l'emissione: la correzione fotografa quello di adesso, la revisione 1 tiene il suo.
	eseguiSQL(t, p.d, `UPDATE profilo_negozio SET telefono = '111 111', email_vendite = 'vendite@example.test'`)
	p.o.Sposta(time.Hour)
	e2 := correggi(t, p.v, id, minimo("sale_on", "2025-03-31", "warranty_months", "11", "item_description", "Anello corretto",
		"buyer_display_name", "Acquirente Corretto", "buyer_city", "Città Corretta", "price_euros", "150,00",
		"buyer_email", "corretta@example.test", "buyer_phone", "000 111", "buyer_fiscal_id", "IDINVENTATO", "buyer_province", "PV",
		"buyer_postal_code", "11111", "buyer_address", "Via Corretta 2",
		"internal_notes", "Nota forgiata"))
	if e2.Codice != "V-2025-0001" || !reToken.MatchString(e2.Token) || e2.Token == e1.Token || e2.Revisione == e1.Revisione {
		t.Fatalf("correzione %q, token uguale %v, revisione %d", e2.Codice, e2.Token == e1.Token, e2.Revisione)
	}
	if got := colonneRevisione(t, p.d, e1.Revisione); !maps.Equal(got, prima) {
		t.Errorf("la revisione 1 è cambiata:\n%v\n%v", prima, got)
	}
	if got := fotoRevisione(t, p.d, e1.Revisione); !slices.Equal(got, fotoPrima) {
		t.Errorf("foto della revisione 1 cambiate: %v", got)
	}
	r := colonneRevisione(t, p.d, e2.Revisione)
	atteso := map[string]string{"id": strconv.FormatInt(e2.Revisione, 10), "vendita_id": strconv.FormatInt(id, 10),
		"revisione_precedente_id": strconv.FormatInt(e1.Revisione, 10), "numero_revisione": "2", "anno_documento": "2025",
		"numero_documento": "1", "data_vendita": "2025-03-31", "canale": "Vinted", "descrizione": "Anello corretto",
		"numero_serie": "<nil>", "prezzo_centesimi": "15000", "prezzo_testo": "<nil>", "mesi_garanzia": "11",
		"garanzia_dal": "2025-03-31", "garanzia_al": "2026-02-28", "acquirente_nome": "Acquirente Corretto",
		"acquirente_indirizzo": "Via Corretta 2", "acquirente_cap": "11111", "acquirente_citta": "Città Corretta",
		"acquirente_provincia": "PV", "acquirente_email": "corretta@example.test", "acquirente_telefono": "000 111",
		"acquirente_id_fiscale": "IDINVENTATO", "venditore_nome": "Negozio Prova", "venditore_ragione_sociale": "Negozio Prova S.r.l.",
		"venditore_indirizzo": "Via Inventata 1", "venditore_cap": "00000", "venditore_citta": "Paese di Prova",
		"venditore_provincia": "PR", "venditore_email": "negozio@example.test", "venditore_email_vendite": "vendite@example.test",
		"venditore_telefono": "111 111", "venditore_partita_iva": "00000000000",
		"condizioni_garanzia": "Condizioni di garanzia inventate.", "hash_token_pubblico": hex.EncodeToString(ImprontaToken(e2.Token)),
		"token_pubblico_scade_il": "2028-02-28T23:59:59.999999Z", "emessa_il": istanteCorrezione, "creato_il": istanteCorrezione}
	if len(r) != len(atteso) {
		t.Errorf("colonne della revisione %d, attese %d: una colonna nuova va guardata qui", len(r), len(atteso))
	}
	for k, x := range atteso {
		if r[k] != x {
			t.Errorf("revisione 2 %s = %q, attesa %q", k, r[k], x)
		}
	}
	if prima["venditore_telefono"] != "000 000" || prima["hash_token_pubblico"] != hex.EncodeToString(ImprontaToken(e1.Token)) {
		t.Errorf("revisione 1: %v", prima)
	}
	fotoDopo := fotoRevisione(t, p.d, e2.Revisione)
	if !slices.Equal(senzaOra(fotoDopo), senzaOra(fotoPrima)) || len(fotoDopo) != 2 || !strings.HasSuffix(fotoDopo[0], istanteCorrezione) {
		t.Errorf("foto copiate %v, della 1 %v", fotoDopo, fotoPrima)
	}
	if conta(t, p.d, `SELECT count(*) FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ? AND sigillata_il = ?`, e2.Revisione, istanteCorrezione) != 1 ||
		conta(t, p.d, `SELECT count(*) FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ? AND sigillata_il = ?`, e1.Revisione, istanteProva) != 1 {
		t.Error("sigilli")
	}
	if _, err := p.d.Scrittura.Exec(`INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime,
		byte, sha256, creato_il) SELECT ?, 9, chiave, nome_file, tipo_mime, byte, sha256, creato_il
		FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? LIMIT 1`, e2.Revisione, e2.Revisione); err == nil {
		t.Error("una foto entra nella revisione corretta, già sigillata")
	}
	v := colonne(t, p.d, id)
	for k, x := range map[string]string{"stato": "issued", "anno_documento": "2025", "numero_documento": "1", "emessa_il": istanteProva,
		"aggiornato_il": istanteCorrezione, "data_vendita": "2025-03-31", "descrizione": "Anello corretto", "mesi_garanzia": "11",
		"acquirente_nome": "Acquirente Corretto", "acquirente_citta": "Città Corretta", "note_interne": "Nota interna inventata",
		"prezzo_centesimi": "15000", "prezzo_testo": "<nil>"} {
		if v[k] != x {
			t.Errorf("vendita %s = %q, attesa %q", k, v[k], x)
		}
	}
	if got := righeAudit(t, p.d, "sale.revised", id); !slices.Equal(got, []string{`ok {"document":"V-2025-0001","revision":2}`}) {
		t.Errorf("audit %v", got)
	}
	if got := sequenze(t, p.d); !slices.Equal(got, []string{"2025:1"}) {
		t.Errorf("contatori %v", got)
	}
	for _, tok := range []string{e1.Token, e2.Token} {
		if dove := tokenNelDatabase(t, p.d, tok); len(dove) != 0 {
			t.Errorf("token in chiaro nel database: %v", dove)
		}
	}
	// Le foto visibili sono quelle della revisione corrente (la 2).
	if got := posizioni(p.visibili(t, id)); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("foto visibili %v", got)
	}
	e3 := correggi(t, p.v, id, modulo("serial_number", "SN-3"))
	r3 := colonneRevisione(t, p.d, e3.Revisione)
	if r3["numero_revisione"] != "3" || r3["revisione_precedente_id"] != strconv.FormatInt(e2.Revisione, 10) ||
		r3["descrizione"] != "Anello corretto" || r3["numero_serie"] != "SN-3" || r3["acquirente_nome"] != "Acquirente Corretto" {
		t.Errorf("revisione 3 %v", r3)
	}
	if len(fotoRevisione(t, p.d, e3.Revisione)) != 2 {
		t.Error("foto della 3")
	}
	s := scheda(t, p.v, id)
	if len(s.Revisioni) != 3 || s.Revisioni[2].Numero != 3 || s.Codice() != "V-2025-0001" {
		t.Errorf("scheda %+v", s.Revisioni)
	}
}

// inventario: VEN-14
// Il prezzo: il testo importato lasciato com'è resta con i centesimi; un testo che non è un importo sopravvive alla
// correzione di un altro campo; un prezzo nuovo in euro toglie il testo; svuotarlo toglie tutti e due; price_cents
// forgiato vuoto su una revisione senza centesimi toglie il testo, price_text forgiato non entra; price_cents forgiato
// uguale lascia il testo, diverso lo toglie. Le note interne del modulo non cambiano la vendita.
func TestCorreggiPrezzo(t *testing.T) {
	v, d := prova(t)
	profiloProva(t, d, nil)
	emessaCon := func(testo string, cent *int64) int64 {
		id := metti(t, d, vendita{data: "2025-05-05", prezzoTesto: &testo, prezzo: cent})
		emetti(t, v, id)
		return id
	}
	cent := int64(19990)
	ultima := func(id int64) map[string]string {
		var rev int64
		if err := d.Lettura.QueryRow(`SELECT max(id) FROM revisioni_vendite WHERE vendita_id = ?`, id).Scan(&rev); err != nil {
			t.Fatal(err)
		}
		return colonneRevisione(t, d, rev)
	}
	controlla := func(nome string, id int64, testo, centesimi string) {
		t.Helper()
		r, c := ultima(id), colonne(t, d, id)
		if r["prezzo_testo"] != testo || r["prezzo_centesimi"] != centesimi || c["prezzo_testo"] != testo || c["prezzo_centesimi"] != centesimi {
			t.Errorf("%s: revisione %s/%s, vendita %s/%s, attesi %s/%s", nome, r["prezzo_testo"], r["prezzo_centesimi"],
				c["prezzo_testo"], c["prezzo_centesimi"], testo, centesimi)
		}
	}
	id := emessaCon("199,900 trattabili", &cent)
	correggi(t, v, id, modulo("price_euros", "199,900 trattabili", "buyer_display_name", "Cliente nuovo"))
	controlla("lasciato", id, "199,900 trattabili", "19990")
	id = emessaCon("400/500", nil)
	correggi(t, v, id, modulo("price_euros", "400/500", "item_description", "Anello corretto"))
	controlla("non è un importo", id, "400/500", "<nil>")
	id = emessaCon("199,900", &cent)
	correggi(t, v, id, modulo("price_euros", "180"))
	controlla("prezzo nuovo", id, "<nil>", "18000")
	id = emessaCon("199,900", &cent)
	correggi(t, v, id, modulo("price_euros", ""))
	controlla("svuotato", id, "<nil>", "<nil>")
	id = emessaCon("199,900", nil)
	correggi(t, v, id, modulo("price_cents", "", "price_text", "forged"))
	controlla("centesimi vuoti forgiati", id, "<nil>", "<nil>")
	id = emessaCon("199,900", &cent)
	correggi(t, v, id, modulo("price_cents", "19990", "price_text", "forged"))
	controlla("centesimi uguali forgiati", id, "199,900", "19990")
	correggi(t, v, id, modulo("price_cents", "100"))
	controlla("centesimi diversi forgiati", id, "<nil>", "100")
	// Senza price_cents nel modulo il testo resta anche se nient'altro cambia.
	id = emessaCon("su richiesta", nil)
	correggi(t, v, id, modulo("buyer_display_name", "Altro"))
	controlla("senza prezzo nel modulo", id, "su richiesta", "<nil>")
	// Un prezzo che non è un importo: rifiutato sul campo, niente cambia.
	prima := istantanea(t, d, id)
	if r := rifiutoDi(correggiErr(v, id, modulo("price_euros", "9O"))); r == nil || len(r.Errori["price_euros"]) != 1 {
		t.Fatalf("prezzo non valido: %+v", r)
	}
	if istantanea(t, d, id) != prima {
		t.Error("il rifiuto ha scritto")
	}
	// Le note interne: il modulo della correzione non le porta; forgiate non entrano.
	id = metti(t, d, vendita{data: "2025-05-05"})
	eseguiSQL(t, d, `UPDATE vendite SET note_interne = 'Nota vera' WHERE id = ?`, id)
	emetti(t, v, id)
	correggi(t, v, id, modulo("internal_notes", "Nota forgiata", "buyer_display_name", "Altro"))
	if c := colonne(t, d, id); c["note_interne"] != "Nota vera" || c["acquirente_nome"] != "Altro" {
		t.Errorf("note interne %q", c["note_interne"])
	}
}

// txScrittura apre una transazione sulla connessione di scrittura, annullata alla fine della prova.
func txScrittura(t *testing.T, d *db.DB) *sql.Tx {
	t.Helper()
	tx, err := d.Scrittura.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() }) // le prove non confermano niente
	return tx
}

func correggiErr(v *Vendite, id int64, m ModuloBozza) error {
	_, err := v.Correggi(ctx, id, m, chi)
	return err
}

// inventario: VEN-14
// I rifiuti: una vendita che non c'è o nel cestino (ErrVenditaNonTrovata), una bozza o una vendita chiusa (ErrNonEmessa,
// prima del profilo), un'emessa senza revisione sigillata (ErrSenzaRevisioneCorrente), senza il profilo (ErrSenzaProfilo,
// prima del modulo), dati non validi (mesi oltre 120, articolo svuotato), la data fuori dall'anno del documento («Deve
// restare nell'anno del documento.», solo con il resto valido), dati della revisione che create_changeset rifiuta
// (ErrRevisioneNonValida). Ogni volta niente cambia: nessuna revisione, foto, sigillo, audit o contatore.
func TestCorreggiRifiuti(t *testing.T) {
	v, d := prova(t)
	bozza := crea(t, v, minimo())
	chiusa := metti(t, d, vendita{anno: 2026, numero: 6, stato: "returned"})
	senzaSigillo := metti(t, d, vendita{anno: 2026, numero: 7})
	revisione(t, d, senzaSigillo, 1, "2026-10-15", "Anello di prova")
	for nome, c := range map[int64]error{999: ErrVenditaNonTrovata, 0: ErrVenditaNonTrovata, bozza: ErrNonEmessa, chiusa: ErrNonEmessa,
		senzaSigillo: ErrSenzaRevisioneCorrente} {
		if err := correggiErr(v, nome, minimo()); !errors.Is(err, c) {
			t.Errorf("%d senza profilo: %v", nome, err)
		}
	}
	profiloProva(t, d, nil)
	id := crea(t, v, minimo("sale_on", "2026-01-01"))
	emetti(t, v, id)
	cestino := crea(t, v, minimo())
	emetti(t, v, cestino)
	eseguiSQL(t, d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, cestino)
	eseguiSQL(t, d, `DELETE FROM profilo_negozio`)
	// Senza profilo anche con un modulo che non va: il profilo si guarda prima.
	if err := correggiErr(v, id, minimo("warranty_months", "121")); !errors.Is(err, ErrSenzaProfilo) {
		t.Errorf("senza profilo: %v", err)
	}
	profiloProva(t, d, nil)
	prima := istantanea(t, d, id)
	if err := correggiErr(v, cestino, minimo()); !errors.Is(err, ErrVenditaNonTrovata) {
		t.Errorf("cestino: %v", err)
	}
	unErrore(t, "mesi", rifiutoDi(correggiErr(v, id, modulo("warranty_months", "121"))).Errori, "warranty_months", MsgAlMassimo120)
	unErrore(t, "articolo", rifiutoDi(correggiErr(v, id, modulo("item_description", " "))).Errori, "item_description", MsgObbligatorio)
	for _, data := range []string{"2027-01-01", "2025-12-31", "9987-01-01"} {
		r := rifiutoDi(correggiErr(v, id, modulo("sale_on", data)))
		if r == nil {
			t.Fatalf("%s accettata", data)
		}
		unErrore(t, data, r.Errori, "sale_on", MsgAnnoDocumento)
		if r.Valori["sale_on"] != data {
			t.Errorf("%s: valore %q", data, r.Valori["sale_on"])
		}
	}
	// L'anno si guarda solo con il resto valido; l'errore del campo arriva solo per un campo del modulo.
	unErrore(t, "anno e mesi", rifiutoDi(correggiErr(v, id, modulo("sale_on", "2027-01-01", "warranty_months", "121"))).Errori,
		"warranty_months", MsgAlMassimo120)
	if istantanea(t, d, id) != prima {
		t.Fatal("un rifiuto ha scritto")
	}
	// Dentro l'anno va: l'ultimo giorno.
	if e := correggi(t, v, id, modulo("sale_on", "2026-12-31")); e.Codice != "V-2026-0001" {
		t.Errorf("31/12 %q", e.Codice)
	}
	prima = istantanea(t, d, id)
	eseguiSQL(t, d, `UPDATE profilo_negozio SET nome = ?`, strings.Repeat("n", 256))
	if err := correggiErr(v, id, minimo()); !errors.Is(err, ErrRevisioneNonValida) {
		t.Errorf("nome del negozio lungo: %v", err)
	}
	eseguiSQL(t, d, `UPDATE profilo_negozio SET nome = 'Negozio Prova', condizioni_garanzia = ' '`)
	if err := correggiErr(v, id, minimo()); !errors.Is(err, ErrRevisioneNonValida) {
		t.Errorf("condizioni di spazi: %v", err)
	}
	if istantanea(t, d, id) != prima {
		t.Fatal("un rifiuto della revisione ha scritto")
	}
}

// inventario: VEN-14
// La base della correzione è la revisione corrente, non la riga della vendita: una vendita (importata) che dice altro
// dalla sua revisione si corregge dai dati della revisione, e la vendita li prende tutti (project_revision_changeset/2),
// il testo del prezzo compreso. Una correzione che non cambia niente fa lo stesso una revisione nuova con un token nuovo,
// ma non tocca aggiornato_il della vendita (Repo.update/1 senza cambi non scrive).
func TestCorreggiDallaRevisione(t *testing.T) {
	v, d, o := provaConOrologio(t)
	profiloProva(t, d, nil)
	id := crea(t, v, minimo("sale_on", "2025-02-02", "serial_number", "SN-1"))
	e1 := emetti(t, v, id)
	eseguiSQL(t, d, `UPDATE vendite SET descrizione = 'Diversa', numero_serie = NULL, prezzo_testo = 'testo', acquirente_cap = '99'
		WHERE id = ?`, id)
	o.Sposta(time.Hour)
	e2 := correggi(t, v, id, modulo("buyer_display_name", "Altro"))
	r := colonneRevisione(t, d, e2.Revisione)
	c := colonne(t, d, id)
	for k, x := range map[string]string{"descrizione": "Anello inventato", "numero_serie": "SN-1", "prezzo_testo": "<nil>",
		"acquirente_cap": "<nil>", "acquirente_nome": "Altro"} {
		if r[k] != x || c[k] != x {
			t.Errorf("%s: revisione %q, vendita %q, atteso %q", k, r[k], c[k], x)
		}
	}
	if c["aggiornato_il"] != istanteCorrezione {
		t.Errorf("aggiornato_il %s", c["aggiornato_il"])
	}
	// Niente da cambiare: la revisione 3 c'è, la vendita non si scrive.
	o.Sposta(time.Hour)
	e3 := correggi(t, v, id, ModuloBozza{})
	if colonneRevisione(t, d, e3.Revisione)["numero_revisione"] != "3" || e3.Token == e2.Token || e3.Token == e1.Token {
		t.Error("revisione 3")
	}
	if c := colonne(t, d, id); c["aggiornato_il"] != istanteCorrezione {
		t.Errorf("aggiornato_il senza cambi %s", c["aggiornato_il"])
	}
	if got := righeAudit(t, d, "sale.revised", id); len(got) != 2 || got[1] != `ok {"document":"V-2025-0001","revision":3}` {
		t.Errorf("audit %v", got)
	}
}

// inventario: VEN-14, VEN-15, VEN-32
// Una correzione che fallisce in qualunque passo (vendita, revisione, catena, foto, sigillo, audit) non lascia niente: la
// revisione corrente resta quella, la vendita com'era, nessuna foto, sigillo o riga sale.revised. Tolto il guasto, la
// stessa correzione dà la revisione 2.
func TestCorrezioneFallitaNonLasciaNiente(t *testing.T) {
	guasti := map[string]string{
		"vendita":   `CREATE TRIGGER guasto BEFORE UPDATE ON vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"revisione": `CREATE TRIGGER guasto BEFORE INSERT ON revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"catena":    `CREATE TRIGGER guasto AFTER INSERT ON revisioni_vendite BEGIN UPDATE profilo_negozio SET nome = 'Altro'; END`,
		"foto":      `CREATE TRIGGER guasto BEFORE INSERT ON foto_revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"sigillo":   `CREATE TRIGGER guasto BEFORE INSERT ON sigilli_revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"audit":     `CREATE TRIGGER guasto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.revised' BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
	}
	for nome, guasto := range guasti {
		t.Run(nome, func(t *testing.T) {
			p := provaConFoto(t)
			profiloProva(t, p.d, nil)
			id := crea(t, p.v, minimo())
			p.allega(t, id, 1)
			e1 := emetti(t, p.v, id)
			prima := istantanea(t, p.d, id)
			eseguiSQL(t, p.d, guasto)
			p.o.Sposta(time.Hour)
			_, err := p.v.Correggi(ctx, id, modulo("item_description", "Anello corretto"), chi)
			if err == nil {
				t.Fatal("corretta con il guasto")
			}
			// Ogni guasto dà il suo errore: la catena non copre un passo che non ha scritto.
			if (nome == "catena") != errors.Is(err, ErrCatenaNonValida) {
				t.Errorf("%s: %v", nome, err)
			}
			if got := istantanea(t, p.d, id); got != prima {
				t.Errorf("è rimasto qualcosa:\n%s\n%s", prima, got)
			}
			eseguiSQL(t, p.d, `DROP TRIGGER guasto`)
			if nome == "catena" {
				eseguiSQL(t, p.d, `UPDATE profilo_negozio SET nome = 'Negozio Prova'`)
			}
			e2 := correggi(t, p.v, id, modulo("item_description", "Anello corretto"))
			if r := colonneRevisione(t, p.d, e2.Revisione); r["numero_revisione"] != "2" || r["revisione_precedente_id"] != strconv.FormatInt(e1.Revisione, 10) {
				t.Errorf("dopo il guasto %v", r)
			}
		})
	}
}

// inventario: VEN-14
// La guardia dell'UPDATE della vendita: se fra la lettura e la scrittura la vendita non è più emessa o è finita nel
// cestino (qui la funzione proietta chiamata da sola, nella sua transazione), la riga non si prende e l'errore è
// ErrNonEmessa; senza differenze non si scrive niente, nemmeno aggiornato_il.
func TestProiettaGuardia(t *testing.T) {
	v, d := prova(t)
	profiloProva(t, d, nil)
	id := crea(t, v, minimo())
	emetti(t, v, id)
	s := scheda(t, v, id)
	n := s
	n.Descrizione = "Altro"
	for nome, cambio := range map[string]string{
		"chiusa":  `UPDATE vendite SET stato = 'returned', data_chiusura = '2026-11-20', motivo_chiusura = 'reso' WHERE id = ?`,
		"cestino": `UPDATE vendite SET cancellata_il = '` + istanteProva + `' WHERE id = ?`,
		"bozza":   `UPDATE vendite SET stato = 'draft', anno_documento = NULL, numero_documento = NULL, emessa_il = NULL WHERE id = ?`,
	} {
		tx := txScrittura(t, d)
		if _, err := tx.Exec(cambio, id); err != nil {
			t.Fatal(err)
		}
		if err := proietta(ctx, tx, id, s, n, istanteCorrezione); !errors.Is(err, ErrNonEmessa) {
			t.Errorf("%s: %v", nome, err)
		}
		_ = tx.Rollback()
	}
	tx := txScrittura(t, d)
	if _, err := tx.Exec(`CREATE TRIGGER nessuna_scrittura BEFORE UPDATE ON vendite BEGIN SELECT RAISE(ABORT, 'scritta'); END`); err != nil {
		t.Fatal(err)
	}
	if err := proietta(ctx, tx, id, s, s, istanteCorrezione); err != nil {
		t.Errorf("senza differenze: %v", err)
	}
	if err := proietta(ctx, tx, id, s, n, istanteCorrezione); err == nil {
		t.Error("con una differenza non ha scritto")
	}
}

// inventario: VEN-14
// Correzioni insieme: otto correzioni della stessa vendita che partono insieme riescono tutte (BEGIN IMMEDIATE sull'unica
// connessione di scrittura: si mettono in fila e ognuna parte dalla revisione scritta dalla prima), con i numeri da 2 a 9
// uno ciascuna, ognuna dopo quella con il numero prima, tutte sigillate e con token diversi; la vendita ha i dati
// dell'ultima. Lo standalone dà N+1 e N+2, o una sola riuscita: mai due revisioni con lo stesso numero o una catena rotta.
// Da far girare anche con -race.
func TestCorrezioniConcorrenti(t *testing.T) {
	v, d := prova(t)
	profiloProva(t, d, nil)
	id := crea(t, v, minimo())
	emetti(t, v, id)
	const quante = 8
	via := make(chan struct{})
	var wg sync.WaitGroup
	risultati := make([]Emissione, quante)
	errs := make([]error, quante)
	for i := range quante {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-via
			risultati[i], errs[i] = v.Correggi(context.Background(), id, modulo("item_description", "Versione "+strconv.Itoa(i)), chi)
		}()
	}
	close(via)
	wg.Wait()
	token := map[string]bool{}
	for i, err := range errs {
		if err != nil {
			t.Fatalf("correzione %d: %v", i, err)
		}
		token[risultati[i].Token] = true
	}
	if len(token) != quante {
		t.Errorf("token diversi %d", len(token))
	}
	righe, err := d.Lettura.Query(`SELECT r.numero_revisione, coalesce(p.numero_revisione, 0), p.vendita_id IS r.vendita_id, r.descrizione,
		(SELECT count(*) FROM sigilli_revisioni_vendite s WHERE s.revisione_vendita_id = r.id)
		FROM revisioni_vendite r LEFT JOIN revisioni_vendite p ON p.id = r.revisione_precedente_id WHERE r.vendita_id = ?
		ORDER BY r.numero_revisione`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var numeri []int64
	var ultima string
	for righe.Next() {
		var n, prec int64
		var stessa bool
		var descr string
		var sigilli int
		if err := righe.Scan(&n, &prec, &stessa, &descr, &sigilli); err != nil {
			t.Fatal(err)
		}
		if prec != n-1 || (n > 1 && !stessa) || sigilli != 1 {
			t.Errorf("revisione %d: precedente %d, stessa vendita %v, sigilli %d", n, prec, stessa, sigilli)
		}
		numeri, ultima = append(numeri, n), descr
	}
	if !slices.Equal(numeri, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9}) {
		t.Fatalf("numeri %v", numeri)
	}
	if c := colonne(t, d, id); c["descrizione"] != ultima {
		t.Errorf("vendita %q, ultima revisione %q", c["descrizione"], ultima)
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.revised'`); n != quante {
		t.Errorf("audit %d", n)
	}
}

// inventario: VEN-15
// Al confine del database (issued revisions reject direct updates and deletes at the database boundary): dopo emissione,
// correzione e una revoca, nessuna colonna di revisioni, foto delle revisioni, sigilli e revoche si riscrive (UPDATE colonna
// per colonna, anche con lo stesso valore, e l'UPSERT ON CONFLICT DO UPDATE), nessuna riga si cancella, una revisione
// sigillata non prende foto, e la vendita con revisioni non si cancella (ON DELETE RESTRICT); la bozza non si elimina
// più. Niente cambia.
func TestImmutabilitaAlConfine(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := crea(t, p.v, minimo())
	p.allega(t, id, 1)
	e1 := emetti(t, p.v, id)
	correggi(t, p.v, id, modulo("item_description", "Anello corretto"))
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'Prova', ?)`,
		e1.Revisione, istanteProva)
	prima := istantanea(t, p.d, id)
	revoche := func() string {
		var s string
		if err := p.d.Lettura.QueryRow(`SELECT group_concat(id || ' ' || revisione_vendita_id || ' ' || motivo || ' ' || revocata_il, '|')
			FROM revoche_revisioni_vendite`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	revochePrima := revoche()
	for _, tab := range []string{"revisioni_vendite", "foto_revisioni_vendite", "sigilli_revisioni_vendite", "revoche_revisioni_vendite"} {
		righe, err := p.d.Lettura.Query(`SELECT name FROM pragma_table_info(?)`, tab)
		if err != nil {
			t.Fatal(err)
		}
		var colonne []string
		for righe.Next() {
			var n string
			if err := righe.Scan(&n); err != nil {
				t.Fatal(err)
			}
			colonne = append(colonne, n)
		}
		_ = righe.Close() // sola lettura
		if len(colonne) < 3 {
			t.Fatalf("%s: colonne %v", tab, colonne)
		}
		rifiuta := func(nome, q string) {
			t.Helper()
			// L'UPSERT delle foto lo ferma prima il trigger delle revisioni sigillate.
			if _, err := p.d.Scrittura.Exec(q); err == nil || !strings.Contains(err.Error(), "non si ") && !strings.Contains(err.Error(), "sigillata") {
				t.Errorf("%s %s: %v", tab, nome, err)
			}
		}
		for _, c := range colonne {
			rifiuta("UPDATE "+c, `UPDATE `+tab+` SET "`+c+`" = "`+c+`"`)
		}
		rifiuta("UPSERT", `INSERT INTO `+tab+` SELECT * FROM `+tab+` WHERE true ON CONFLICT (id) DO UPDATE SET id = excluded.id`)
		rifiuta("DELETE", `DELETE FROM `+tab)
	}
	if _, err := p.d.Scrittura.Exec(`DELETE FROM vendite WHERE id = ?`, id); err == nil {
		t.Error("la vendita con le revisioni si cancella")
	}
	if err := p.v.EliminaBozza(ctx, id, chi); !errors.Is(err, ErrNonInBozza) {
		t.Errorf("elimina bozza: %v", err)
	}
	if istantanea(t, p.d, id) != prima || revoche() != revochePrima {
		t.Error("qualcosa è cambiato")
	}
}

// inventario: VEN-15
// I trigger d'immutabilità fermano UPDATE e DELETE, ma non un INSERT OR REPLACE (o REPLACE INTO): SQLite toglie la riga
// in conflitto senza far scattare i trigger di cancellazione quando recursive_triggers è spento, come nel Go (e nello
// standalone). Sigilli e revoche si potrebbero così riscrivere o spostare (domande della slice 153). Finché lo schema non
// lo ferma, nessun codice del programma deve usarlo su quelle tabelle: questa prova legge i sorgenti.
func TestNessunReplaceSulleTabelleImmutabili(t *testing.T) {
	re := regexp.MustCompile(`(?is)(?:\bor\s+replace|\breplace)\s+into\s+(?:main\.)?["\x60]?(revisioni_vendite|foto_revisioni_vendite|sigilli_revisioni_vendite|revoche_revisioni_vendite)\b`)
	visti := 0
	for _, radice := range []string{filepath.Join("..", "..", "internal"), filepath.Join("..", "..", "cmd")} {
		err := filepath.WalkDir(radice, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			visti++
			if m := re.FindString(string(b)); m != "" {
				t.Errorf("%s: %q", p, m)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if visti < 50 || !re.MatchString("INSERT OR REPLACE INTO sigilli_revisioni_vendite") || !re.MatchString("replace into\n revoche_revisioni_vendite") || !re.MatchString("REPLACE INTO main.foto_revisioni_vendite") ||
		re.MatchString("INSERT INTO sigilli_revisioni_vendite") {
		t.Errorf("la prova non vede i sorgenti (%d file) o l'espressione non funziona", visti)
	}
}

// inventario: VEN-15
// D-149: le prove del revisore della 153 con INSERT OR REPLACE e valori diversi ora falliscono tutte, e niente cambia:
// l'ora di un sigillo, un sigillo spostato su un'altra revisione riusando l'id, il motivo di una revoca, una revoca
// spostata, la revisione riscritta (stesso id, anche con numero e impronta nuovi; nuovo id con la stessa vendita e lo
// stesso numero; nuovo id e numero con la stessa impronta del token), una foto riscritta (stesso id, anche in un'altra
// posizione; stessa revisione e posizione, anche di una revisione non sigillata), e la sequenza «togli il sigillo all'ultima revisione, riscrivila, risigillala» passo per passo.
func TestNessunaRiscritturaConReplace(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := crea(t, p.v, minimo())
	p.allega(t, id, 1)
	e1 := emetti(t, p.v, id)
	e2 := correggi(t, p.v, id, modulo("item_description", "Anello corretto"))
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'Prova', ?)`,
		e1.Revisione, istanteProva)
	// Una revisione 3 non sigillata con una foto, scritta a mano (com'è un attimo prima del sigillo).
	tx := txScrittura(t, p.d)
	r3 := copiaRevisione(t, tx, e2.Revisione, map[string]any{"numero_revisione": 3, "revisione_precedente_id": e2.Revisione})
	if _, err := tx.Exec(`INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256,
		creato_il) SELECT ?, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il FROM foto_revisioni_vendite
		WHERE revisione_vendita_id = ?`, r3, e2.Revisione); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	prima := istantanea(t, p.d, id)
	tutto := func() string {
		var s string
		if err := p.d.Lettura.QueryRow(`SELECT (SELECT group_concat(id || ' ' || revisione_vendita_id || ' ' || motivo || ' ' || revocata_il, '|')
			FROM revoche_revisioni_vendite) || '#' || (SELECT group_concat(id || ' ' || revisione_vendita_id || ' ' || sigillata_il, '|')
			FROM sigilli_revisioni_vendite) || '#' || (SELECT group_concat(id || ' ' || revisione_vendita_id || ' ' || posizione || ' ' ||
			nome_file, '|') FROM foto_revisioni_vendite) || '#' || (SELECT group_concat(id || ' ' || numero_revisione || ' ' || descrizione,
			'|') FROM revisioni_vendite)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	tuttoPrima := tutto()
	var sig1, sig2, rev1, foto1 int64
	for q, x := range map[string]*int64{
		`SELECT id FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ` + sid(e1.Revisione): &sig1,
		`SELECT id FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ` + sid(e2.Revisione): &sig2,
		`SELECT id FROM revoche_revisioni_vendite WHERE revisione_vendita_id = ` + sid(e1.Revisione): &rev1,
		`SELECT id FROM foto_revisioni_vendite WHERE revisione_vendita_id = ` + sid(e2.Revisione):    &foto1,
	} {
		if err := p.d.Lettura.QueryRow(q).Scan(x); err != nil {
			t.Fatal(err)
		}
	}
	altro := "2030-01-01T00:00:00.000000Z"
	copiaCon := func(rev int64, cambi string) string {
		// La revisione rev con le colonne date (testo SQL «colonna AS colonna») al posto delle sue.
		righe, err := p.d.Lettura.Query(`SELECT name FROM pragma_table_info('revisioni_vendite')`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = righe.Close() }()
		sost := map[string]string{}
		for _, c := range strings.Split(cambi, ";") {
			k, v, _ := strings.Cut(c, "=")
			sost[k] = v
		}
		var cols, vals []string
		for righe.Next() {
			var n string
			if err := righe.Scan(&n); err != nil {
				t.Fatal(err)
			}
			cols = append(cols, n)
			if v, ok := sost[n]; ok {
				vals = append(vals, v)
			} else {
				vals = append(vals, n)
			}
		}
		return `INSERT OR REPLACE INTO revisioni_vendite (` + strings.Join(cols, ", ") + `) SELECT ` + strings.Join(vals, ", ") +
			` FROM revisioni_vendite WHERE id = ` + sid(rev)
	}
	prove := []struct{ nome, q string }{
		{"ora del sigillo", `INSERT OR REPLACE INTO sigilli_revisioni_vendite (id, revisione_vendita_id, sigillata_il) VALUES (` +
			sid(sig2) + `, ` + sid(e2.Revisione) + `, '` + altro + `')`},
		{"sigillo spostato riusando l'id", `INSERT OR REPLACE INTO sigilli_revisioni_vendite (id, revisione_vendita_id, sigillata_il) VALUES (` +
			sid(sig1) + `, ` + sid(r3) + `, '` + altro + `')`},
		{"sigillo nuovo per una revisione sigillata", `REPLACE INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (` +
			sid(e2.Revisione) + `, '` + altro + `')`},
		{"motivo della revoca", `INSERT OR REPLACE INTO revoche_revisioni_vendite (id, revisione_vendita_id, motivo, revocata_il) VALUES (` +
			sid(rev1) + `, ` + sid(e1.Revisione) + `, 'Altro motivo', '` + istanteProva + `')`},
		{"revoca spostata", `INSERT OR REPLACE INTO revoche_revisioni_vendite (id, revisione_vendita_id, motivo, revocata_il) VALUES (` +
			sid(rev1) + `, ` + sid(e2.Revisione) + `, 'Prova', '` + istanteProva + `')`},
		{"revoca nuova sulla stessa revisione", `REPLACE INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (` +
			sid(e1.Revisione) + `, 'Altro motivo', '` + altro + `')`},
		{"revisione con lo stesso id", copiaCon(r3, "descrizione='Riscritta'")},
		{"revisione con lo stesso id, numero e impronta nuovi", copiaCon(r3, "numero_revisione=7;descrizione='Riscritta';hash_token_pubblico=randomblob(32)")},
		{"revisione con la stessa vendita e lo stesso numero", copiaCon(r3, "id=NULL;descrizione='Riscritta';hash_token_pubblico=randomblob(32)")},
		{"revisione con la stessa impronta", copiaCon(r3, "id=NULL;numero_revisione=4;descrizione='Riscritta'")},
		{"foto con lo stesso id", `INSERT OR REPLACE INTO foto_revisioni_vendite (id, revisione_vendita_id, posizione, chiave, nome_file,
			tipo_mime, byte, sha256, creato_il) SELECT id, revisione_vendita_id, posizione, chiave, 'altra.jpg', tipo_mime, byte, sha256,
			creato_il FROM foto_revisioni_vendite WHERE id = ` + sid(foto1)},
		{"foto della revisione non sigillata, stesso id in un'altra posizione", `INSERT OR REPLACE INTO foto_revisioni_vendite (id,
			revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il) SELECT id, revisione_vendita_id, 9, chiave,
			'altra.jpg', tipo_mime, byte, sha256, creato_il FROM foto_revisioni_vendite WHERE revisione_vendita_id = ` + sid(r3)},
		{"foto della revisione non sigillata, stessa posizione", `INSERT OR REPLACE INTO foto_revisioni_vendite (revisione_vendita_id,
			posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il) SELECT revisione_vendita_id, posizione, chiave, 'altra.jpg',
			tipo_mime, byte, sha256, creato_il FROM foto_revisioni_vendite WHERE revisione_vendita_id = ` + sid(r3)},
		// La sequenza del revisore, passo per passo: togliere il sigillo all'ultima revisione sigillata (il suo id su
		// un'altra), riscriverla, risigillarla.
		{"sequenza: togli il sigillo", `INSERT OR REPLACE INTO sigilli_revisioni_vendite (id, revisione_vendita_id, sigillata_il) VALUES (` +
			sid(sig2) + `, ` + sid(r3) + `, '` + altro + `')`},
		{"sequenza: riscrivi la revisione", copiaCon(e2.Revisione, "descrizione='Riscritta'")},
		{"sequenza: risigilla", `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (` + sid(e2.Revisione) +
			`, '` + altro + `')`},
	}
	for _, x := range prove {
		_, err := p.d.Scrittura.Exec(x.q)
		if err == nil || !strings.Contains(err.Error(), "non si riscriv") && !strings.Contains(err.Error(), "sigillata") {
			t.Errorf("%s: %v", x.nome, err)
		}
	}
	if istantanea(t, p.d, id) != prima || tutto() != tuttoPrima {
		t.Errorf("qualcosa è cambiato:\n%s\n%s", tuttoPrima, tutto())
	}
	// Le scritture legittime passano ancora: sigillare la 3, una revoca sulla 2.
	eseguiSQL(t, p.d, `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (?, ?)`, r3, istanteProva)
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'Prova', ?)`, e2.Revisione, istanteProva)
}
