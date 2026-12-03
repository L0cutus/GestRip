package vendite

import (
	"database/sql"
	"errors"
	"maps"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// La bozza (slice 150, VEN-04…VEN-07), come Sale.draft_changeset/2, create_draft/2, update_draft/3 e delete_draft/2 e i
// loro test dello standalone a go-baseline (online_sales_test.exs: «minimal drafts validate fields…», «sale dates leave
// room…», «clearing warranty months…», «the price typed in euros (slice 187)», «issued sales cannot be edited or
// deleted…»). Tutti i dati sono inventati.

var chi = audit.Contesto{Attore: "titolare@example.test"}

func provaConOrologio(t *testing.T) (*Vendite, *db.DB, *clock.Finto) {
	t.Helper()
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(ctx, o); err != nil {
		t.Fatal(err)
	}
	return Nuove(d, o), d, o
}

// modulo è un modulo con i campi dati a coppie (chiave, valore).
func modulo(kv ...string) ModuloBozza {
	m := ModuloBozza{}
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		m[kv[i]] = &v
	}
	return m
}

// minimo è il modulo minimo valido, con i campi in più dati (che vincono).
func minimo(kv ...string) ModuloBozza {
	m := modulo("sale_on", "2026-09-05", "channel", "Vinted", "item_description", "Anello inventato", "buyer_display_name", "Acquirente Prova")
	maps.Copy(m, modulo(kv...))
	return m
}

// colonne legge le colonne della vendita id come testo (NULL: «<nil>»).
func colonne(t *testing.T, d *db.DB, id int64) map[string]string {
	t.Helper()
	righe, err := d.Lettura.Query(`SELECT * FROM vendite WHERE id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	nomi, _ := righe.Columns()
	if !righe.Next() {
		t.Fatalf("vendita %d assente", id)
	}
	valori := make([]sql.NullString, len(nomi))
	dest := make([]any, len(nomi))
	for i := range valori {
		dest[i] = &valori[i]
	}
	if err := righe.Scan(dest...); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for i, n := range nomi {
		out[n] = "<nil>"
		if valori[i].Valid {
			out[n] = valori[i].String
		}
	}
	return out
}

func conta(t *testing.T, d *db.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Lettura.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func crea(t *testing.T, v *Vendite, m ModuloBozza) int64 {
	t.Helper()
	id, err := v.CreaBozza(ctx, m, chi)
	if err != nil {
		t.Fatalf("creazione rifiutata: %v %+v", err, rifiutoDi(err))
	}
	return id
}

func rifiutoDi(err error) *BozzaRifiutata {
	var r *BozzaRifiutata
	if errors.As(err, &r) {
		return r
	}
	return nil
}

// errori sono gli errori del modulo m su una vendita nuova (nil se è valido; allora la vendita c'è).
func erroriNuova(t *testing.T, v *Vendite, m ModuloBozza) map[string][]string {
	t.Helper()
	_, err := v.CreaBozza(ctx, m, chi)
	if err == nil {
		return nil
	}
	r := rifiutoDi(err)
	if r == nil {
		t.Fatalf("errore che non è un rifiuto: %v", err)
	}
	return r.Errori
}

func unErrore(t *testing.T, nome string, e map[string][]string, campo, msg string) {
	t.Helper()
	if len(e) != 1 || len(e[campo]) != 1 || e[campo][0] != msg {
		t.Errorf("%s: errori %v, atteso solo %s: %q", nome, e, campo, msg)
	}
}

// inventario: VEN-04
// Una bozza minima: i testi ripuliti dagli spazi ai bordi, i facoltativi vuoti o di soli spazi NULL, 24 mesi di
// garanzia, nessun prezzo, stato bozza senza numero, le ore del negozio, e la riga sale.draft_created con l'attore, la
// risorsa «sale», l'id, «ok» e i dati vuoti (niente ip né user_agent: l'audit di SalesLive porta solo l'attore).
func TestCreaBozzaMinima(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	id := crea(t, v, minimo("item_description", "  Anello\ninventato  ", "buyer_display_name", "\tAcquirente Prova ",
		"serial_number", "   ", "buyer_city", "", "internal_notes", " Nota ", "price_euros", " "))
	c := colonne(t, d, id)
	attesi := map[string]string{"data_vendita": "2026-09-05", "canale": "Vinted", "descrizione": "Anello\ninventato",
		"acquirente_nome": "Acquirente Prova", "numero_serie": "<nil>", "acquirente_citta": "<nil>", "note_interne": "Nota",
		"mesi_garanzia": "24", "prezzo_centesimi": "<nil>", "prezzo_testo": "<nil>", "stato": "draft", "anno_documento": "<nil>",
		"numero_documento": "<nil>", "emessa_il": "<nil>", "cancellata_il": "<nil>", "creato_il": "2026-11-20T09:00:00.000000Z",
		"aggiornato_il": "2026-11-20T09:00:00.000000Z", "acquirente_email": "<nil>", "id_flask": "<nil>"}
	for k, a := range attesi {
		if c[k] != a {
			t.Errorf("%s = %q, atteso %q", k, c[k], a)
		}
	}
	var attore, azione, risorsa, idr, esito, dati string
	var ip, ua sql.NullString
	if err := d.Lettura.QueryRow(`SELECT attore, azione, risorsa, id_risorsa, esito, dati, ip, user_agent FROM eventi_audit
		ORDER BY id DESC LIMIT 1`).Scan(&attore, &azione, &risorsa, &idr, &esito, &dati, &ip, &ua); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join([]string{attore, azione, risorsa, idr, esito, dati}, "|"); got != "titolare@example.test|sale.draft_created|sale|"+sid(id)+"|ok|{}" || ip.Valid || ua.Valid {
		t.Errorf("audit = %q ip %v ua %v", got, ip, ua)
	}
	// Tutti i campi, scritti e ripuliti; i mesi scritti vincono sul default.
	id = crea(t, v, minimo("serial_number", " SN-1 ", "warranty_months", "36", "buyer_address", " Via Inventata 1 ", "buyer_postal_code", "00000",
		"buyer_city", "Città Prova", "buyer_province", "XX", "buyer_email", "acquirente@example.test", "buyer_phone", "000 000",
		"buyer_fiscal_id", "CF-PROVA", "price_euros", "120,50", "channel", "Altro"))
	c = colonne(t, d, id)
	for k, a := range map[string]string{"numero_serie": "SN-1", "mesi_garanzia": "36", "acquirente_indirizzo": "Via Inventata 1",
		"acquirente_cap": "00000", "acquirente_citta": "Città Prova", "acquirente_provincia": "XX", "acquirente_email": "acquirente@example.test",
		"acquirente_telefono": "000 000", "acquirente_id_fiscale": "CF-PROVA", "prezzo_centesimi": "12050", "prezzo_testo": "<nil>", "canale": "Altro"} {
		if c[k] != a {
			t.Errorf("tutti i campi: %s = %q, atteso %q", k, c[k], a)
		}
	}
	// Un campo che non arriva non cambia: i mesi restano al default, i facoltativi NULL.
	id = crea(t, v, modulo("sale_on", "2026-09-05", "channel", "eBay", "item_description", "x", "buyer_display_name", "y"))
	if c := colonne(t, d, id); c["mesi_garanzia"] != "24" || c["note_interne"] != "<nil>" {
		t.Errorf("senza campi: %v", c)
	}
}

// inventario: VEN-04
// I campi obbligatori (data, canale, articolo, acquirente, mesi di garanzia): vuoti o di soli spazi Unicode
// «Campo obbligatorio.», tutti insieme, e niente scritto (né la vendita né l'audit). I mesi svuotati sono un errore del
// modulo, non del database (clearing warranty months…). Un campo che non arriva e non ha default è obbligatorio lo
// stesso, ma il suo errore non si mostra (used_input?/1).
func TestCreaBozzaObbligatori(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	e := erroriNuova(t, v, modulo("sale_on", " ", "channel", "", "item_description", " \n", "buyer_display_name", "\t", "warranty_months", ""))
	for _, k := range obbligatori {
		if len(e[k]) != 1 || e[k][0] != MsgObbligatorio {
			t.Errorf("%s: %v", k, e[k])
		}
	}
	if len(e) != len(obbligatori) {
		t.Errorf("errori %v", e)
	}
	unErrore(t, "mesi svuotati", erroriNuova(t, v, minimo("warranty_months", "  ")), "warranty_months", MsgObbligatorio)
	// Solo l'articolo arriva (invalid forms do not mutate): l'errore dell'articolo si mostra, gli altri no.
	e = erroriNuova(t, v, modulo("item_description", ""))
	if len(e) != 1 || e["item_description"][0] != MsgObbligatorio {
		t.Errorf("solo l'articolo: %v", e)
	}
	if n := conta(t, d, `SELECT count(*) FROM vendite`) + conta(t, d, `SELECT count(*) FROM eventi_audit`); n != 0 {
		t.Fatalf("i rifiuti hanno scritto %d righe", n)
	}
}

// inventario: VEN-04
// I canali: i sei dello standalone come scritti, ripuliti dagli spazi; un altro testo (anche con le maiuscole diverse)
// «Valore non valido.».
func TestCreaBozzaCanali(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	for _, c := range Canali() {
		id := crea(t, v, minimo("channel", " "+c+" "))
		if got := colonne(t, d, id)["canale"]; got != c {
			t.Errorf("%s: salvato %q", c, got)
		}
	}
	for _, c := range []string{"ebay", "EBAY", "Amazon", "Sito web", "e Bay"} {
		unErrore(t, c, erroriNuova(t, v, minimo("channel", c)), "channel", MsgNonValido)
	}
}

// inventario: VEN-04
// I mesi di garanzia: un intero da 0 a 120 (Integer.parse/1 letto per intero: il segno e gli zeri davanti valgono,
// nessuno spazio, niente decimali); 121 «Al massimo 120.», -1 «Almeno 0.», un numero enorme «Al massimo 120.», un testo
// «Valore non valido.».
func TestCreaBozzaMesi(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	// cast_integer/1: meno di 32 byte; 31 vanno ancora letti.
	trentuno, trentadue := strings.Repeat("0", 29)+"12", strings.Repeat("0", 30)+"12"
	for scritto, salvato := range map[string]string{"0": "0", "120": "120", "+24": "24", "007": "7", "-0": "0", "60": "60", trentuno: "12"} {
		id := crea(t, v, minimo("warranty_months", scritto))
		if got := colonne(t, d, id)["mesi_garanzia"]; got != salvato {
			t.Errorf("%q: salvato %q, atteso %q", scritto, got, salvato)
		}
	}
	for scritto, msg := range map[string]string{"121": MsgAlMassimo120, "-1": MsgAlmenoZero, "99999999999999999999999": MsgAlMassimo120,
		"-99999999999999999999999": MsgAlmenoZero, "abc": MsgNonValido, "24.0": MsgNonValido, " 24": MsgNonValido, "24 ": MsgNonValido,
		"1e2": MsgNonValido, "٢٤": MsgNonValido, "+-1": MsgNonValido, trentadue: MsgNonValido,
		strings.Repeat("9", 31): MsgAlMassimo120} {
		unErrore(t, scritto, erroriNuova(t, v, minimo("warranty_months", scritto)), "warranty_months", msg)
	}
}

// inventario: VEN-04
// La data di vendita (sale dates leave room…): fino al 9987-12-31; il 9988 «is outside the supported range» (il testo
// inglese dello standalone, che il catalogo non traduce); un giorno che non c'è, una forma diversa, uno spazio davanti
// «Valore non valido.»; il «+» davanti si toglie; un istante (cast_date/1 prova NaiveDateTime.from_iso8601/1) vale il suo
// giorno, con «T» o lo spazio, frazioni e fuso, purché ora e fuso stiano nei limiti; l'anno zero o negativo passa il
// changeset e lo ferma il CHECK del database («Valore non valido.», solo quando il resto è buono).
func TestCreaBozzaData(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	for scritto, salvato := range map[string]string{"9987-12-31": "9987-12-31", "0001-01-01": "0001-01-01", "+2026-10-15": "2026-10-15",
		"2024-02-29": "2024-02-29", "2000-02-29": "2000-02-29",
		"2026-10-15T10:00:00": "2026-10-15", "2026-10-15 23:59:59": "2026-10-15", "2026-10-15T00:00:00.123456Z": "2026-10-15",
		"2026-10-15T10:00:00,5+02:00": "2026-10-15", "2026-10-15T10:00:00-0130": "2026-10-15", "2026-10-15T10:00:00+05": "2026-10-15",
		"+2026-10-15T10:00:00Z": "2026-10-15", "2026-10-15T10:00:00.1234567890-23:59": "2026-10-15"} {
		id := crea(t, v, minimo("sale_on", scritto))
		if got := colonne(t, d, id)["data_vendita"]; got != salvato {
			t.Errorf("%q: salvato %q", scritto, got)
		}
	}
	for scritto, msg := range map[string]string{"9988-01-01": MsgDataFuoriAmbito, "+9999-12-31": MsgDataFuoriAmbito,
		"2026-02-30": MsgNonValido, "2025-02-29": MsgNonValido, "1900-02-29": MsgNonValido, "2100-02-29": MsgNonValido, "2026-13-01": MsgNonValido, "2026-00-10": MsgNonValido,
		"15/10/2026": MsgNonValido, "20261015": MsgNonValido, " 2026-10-15": MsgNonValido, "2026-10-15T24:00:00": MsgNonValido,
		"2026-10-15T10:60:00": MsgNonValido, "2026-10-15T10:00:60": MsgNonValido, "2026-10-15T10:00": MsgNonValido,
		"2026-10-15T10:00:00.": MsgNonValido, "2026-10-15T10:00:00-00:00": MsgNonValido, "2026-10-15T10:00:00+24:00": MsgNonValido,
		"2026-10-15T10:00:00+02:60": MsgNonValido, "2026-10-15t10:00:00": MsgNonValido, "2026-02-30T10:00:00": MsgNonValido,
		"2026-10-15T10:00:00 ": MsgNonValido, "2026-10-15T1:00:00": MsgNonValido, "9988-01-01T00:00:00": MsgDataFuoriAmbito,
		"0000-01-01": MsgNonValido, "-0001-01-01": MsgNonValido, "-9999-12-31": MsgNonValido, "10000-01-01": MsgNonValido} {
		unErrore(t, scritto, erroriNuova(t, v, minimo("sale_on", scritto)), "sale_on", msg)
	}
	// Il CHECK non gira con un altro errore: l'anno zero non ha il suo messaggio.
	unErrore(t, "anno zero e canale", erroriNuova(t, v, minimo("sale_on", "0000-01-01", "channel", "x")), "channel", MsgNonValido)
}

// inventario: VEN-04
// Le lunghezze in grafemi, dopo la ripulitura: al massimo passa, uno di più «Troppo lungo (massimo N caratteri).»; un
// grafema di più punti di codice conta uno; le note interne non hanno un limite.
func TestCreaBozzaLunghezze(t *testing.T) {
	v, _, _ := provaConOrologio(t)
	for _, c := range campiBozza {
		if c.massimo == 0 {
			continue
		}
		pieno := strings.Repeat("é", c.massimo)
		if e := erroriNuova(t, v, minimo(c.Chiave, " "+pieno+" ")); e != nil {
			t.Errorf("%s al massimo: %v", c.Chiave, e)
		}
		unErrore(t, c.Chiave, erroriNuova(t, v, minimo(c.Chiave, pieno+"x")), c.Chiave, MsgTroppoLungo(c.massimo))
	}
	if e := erroriNuova(t, v, minimo("internal_notes", strings.Repeat("n", 5000))); e != nil {
		t.Errorf("note lunghe: %v", e)
	}
	got := map[string]int{}
	for _, c := range campiBozza {
		got[c.Chiave] = c.massimo
	}
	atteso := map[string]int{"sale_on": 0, "channel": 0, "item_description": 2000, "serial_number": 255, "price_cents": 0, "warranty_months": 0,
		"buyer_display_name": 255, "buyer_address": 255, "buyer_postal_code": 20, "buyer_city": 120, "buyer_province": 20, "buyer_email": 255,
		"buyer_phone": 80, "buyer_fiscal_id": 40, "internal_notes": 0}
	if !maps.Equal(got, atteso) {
		t.Errorf("massimi %v", got)
	}
}

// inventario: VEN-05
// Il prezzo in euro (Money.cents/1): «150» 15000 centesimi, «150,50» e «150.5» 15050, «0» zero, spazi ai bordi tolti;
// vuoto nessun prezzo; un negativo, un separatore delle migliaia, tre decimali, un simbolo, più di 20 byte o oltre i 64
// bit restano sul campo con «Prezzo non valido: …» e niente si scrive.
func TestCreaBozzaPrezzo(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	for scritto, salvato := range map[string]string{"150": "15000", "150,50": "15050", "150.5": "15050", "0": "0", " 19,99 ": "1999",
		"0,01": "1", "": "<nil>", "92233720368547758,07": "9223372036854775807", "00000000000000000001": "100"} {
		id := crea(t, v, minimo("price_euros", scritto))
		if c := colonne(t, d, id); c["prezzo_centesimi"] != salvato || c["prezzo_testo"] != "<nil>" {
			t.Errorf("%q: centesimi %q testo %q", scritto, c["prezzo_centesimi"], c["prezzo_testo"])
		}
	}
	prima := conta(t, d, `SELECT count(*) FROM vendite`)
	for _, scritto := range []string{"-5", "1.000,00", "150,505", "€ 150", "150 euro", "150,", ",50", "abc", "123456789012345678901",
		"92233720368547758,08", "1 50", "000000000000000000001"} {
		unErrore(t, scritto, erroriNuova(t, v, minimo("price_euros", scritto)), "price_euros", MsgPrezzoNonValido)
	}
	if conta(t, d, `SELECT count(*) FROM vendite`) != prima {
		t.Fatal("un prezzo rifiutato ha scritto")
	}
	if c, ok := Centesimi("12345678901234567,89"); !ok || c != 1234567890123456789 {
		t.Errorf("20 byte: %d %v", c, ok)
	}
}

// inventario: VEN-04
// Un campo che arriva in una forma che non è un testo (una lista o una mappa nel modulo) è «Valore non valido.», anche
// quelli obbligatori; price_cents (nel cast, ma senza un campo nella pagina) si legge come intero almeno 0 e oltre i 64
// bit si ferma.
func TestCreaBozzaCampiForgiati(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	m := minimo()
	m["channel"], m["serial_number"] = nil, nil
	e := erroriNuova(t, v, m)
	if len(e) != 2 || e["channel"][0] != MsgNonValido || e["serial_number"][0] != MsgNonValido {
		t.Errorf("non testi: %v", e)
	}
	id := crea(t, v, minimo("price_cents", "500"))
	if got := colonne(t, d, id)["prezzo_centesimi"]; got != "500" {
		t.Errorf("price_cents: %q", got)
	}
	unErrore(t, "centesimi negativi", erroriNuova(t, v, minimo("price_cents", "-1")), "price_cents", MsgAlmenoZero)
	unErrore(t, "centesimi enormi", erroriNuova(t, v, minimo("price_cents", "9223372036854775808")), "price_cents", MsgNonValido)
	unErrore(t, "centesimi testo", erroriNuova(t, v, minimo("price_cents", "x")), "price_cents", MsgNonValido)
	unErrore(t, "centesimi di 32 byte", erroriNuova(t, v, minimo("price_cents", strings.Repeat("0", 31)+"5")), "price_cents", MsgNonValido)
	id = crea(t, v, minimo("price_cents", strings.Repeat("0", 30)+"5"))
	if got := colonne(t, d, id)["prezzo_centesimi"]; got != "5" {
		t.Errorf("price_cents di 31 byte: %q", got)
	}
	// Il prezzo in euro vince sui centesimi forgiati.
	id = crea(t, v, minimo("price_cents", "500", "price_euros", "7"))
	if got := colonne(t, d, id)["prezzo_centesimi"]; got != "700" {
		t.Errorf("euro e centesimi: %q", got)
	}
	// Un campo che non è del cast (stato, testo del prezzo) non si legge.
	id = crea(t, v, minimo("status", "issued", "price_text", "rubato"))
	if c := colonne(t, d, id); c["stato"] != "draft" || c["prezzo_testo"] != "<nil>" {
		t.Errorf("campi estranei: %v", c)
	}
}

// inventario: VEN-04
// Più errori insieme, uno per campo, nei campi arrivati; i valori del modulo come input_value/3: il cambio ripulito, il
// testo scritto dove non c'è un cambio (anche un errore di cast), il default dove il campo non arriva.
func TestCreaBozzaValoriDopoUnRifiuto(t *testing.T) {
	v, _, _ := provaConOrologio(t)
	m := modulo("sale_on", "2026-02-30", "channel", "eBay", "item_description", "  Anello  ", "buyer_display_name", "",
		"price_euros", " 12 euro ", "warranty_months", "+024", "buyer_city", " ", "serial_number", strings.Repeat("x", 256))
	_, err := v.CreaBozza(ctx, m, chi)
	r := rifiutoDi(err)
	if r == nil {
		t.Fatalf("atteso un rifiuto: %v", err)
	}
	// +024 è 24: niente cambio, niente errore sui mesi.
	errAttesi := map[string][]string{"sale_on": {MsgNonValido}, "buyer_display_name": {MsgObbligatorio}, "price_euros": {MsgPrezzoNonValido},
		"serial_number": {MsgTroppoLungo(255)}}
	if len(r.Errori) != len(errAttesi) {
		t.Errorf("errori %v", r.Errori)
	}
	for k, e := range errAttesi {
		if strings.Join(r.Errori[k], "|") != strings.Join(e, "|") {
			t.Errorf("%s: %v", k, r.Errori[k])
		}
	}
	valori := map[string]string{"sale_on": "2026-02-30", "channel": "eBay", "item_description": "Anello", "buyer_display_name": "",
		"price_euros": "12 euro", "warranty_months": "+024", "buyer_city": " ", "serial_number": strings.Repeat("x", 256),
		"buyer_address": "", "internal_notes": "", "price_cents": "", "buyer_email": "", "buyer_phone": "", "buyer_fiscal_id": "",
		"buyer_postal_code": "", "buyer_province": ""}
	if !maps.Equal(r.Valori, valori) {
		t.Errorf("valori\n%v\natteso\n%v", r.Valori, valori)
	}
	// Mesi non arrivati: il default.
	_, err = v.CreaBozza(ctx, modulo("item_description", ""), chi)
	if r := rifiutoDi(err); r == nil || r.Valori["warranty_months"] != "24" || r.Valori["sale_on"] != "" {
		t.Errorf("default: %+v", r)
	}
}

// inventario: VEN-06
// La modifica: un campo cambiato si riscrive con aggiornato_il, gli altri restano; un campo che non arriva non cambia; un
// valore uguale al salvato (anche con spazi ai bordi) non è un cambio, e senza cambi non c'è UPDATE (aggiornato_il resta);
// ogni salvataggio scrive sale.draft_updated. Svuotare un facoltativo lo rimette NULL.
func TestModificaBozza(t *testing.T) {
	v, d, o := provaConOrologio(t)
	id := crea(t, v, minimo("serial_number", "SN-1", "buyer_city", "Città Prova", "price_euros", "50"))
	o.Sposta(time.Hour)
	if err := v.ModificaBozza(ctx, id, modulo("item_description", " Anello inventato ", "serial_number", "SN-1", "warranty_months", "24"), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["aggiornato_il"] != "2026-11-20T09:00:00.000000Z" {
		t.Errorf("senza cambi aggiornato_il = %q", c["aggiornato_il"])
	}
	o.Sposta(time.Hour)
	if err := v.ModificaBozza(ctx, id, modulo("item_description", "Anello corretto", "buyer_city", " ", "channel", "Etsy"), chi); err != nil {
		t.Fatal(err)
	}
	c := colonne(t, d, id)
	for k, a := range map[string]string{"descrizione": "Anello corretto", "acquirente_citta": "<nil>", "canale": "Etsy", "numero_serie": "SN-1",
		"prezzo_centesimi": "5000", "acquirente_nome": "Acquirente Prova", "aggiornato_il": "2026-11-20T11:00:00.000000Z",
		"creato_il": "2026-11-20T09:00:00.000000Z", "stato": "draft"} {
		if c[k] != a {
			t.Errorf("%s = %q, atteso %q", k, c[k], a)
		}
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.draft_updated' AND id_risorsa = ? AND risorsa = 'sale' AND esito = 'ok'`, sid(id)); n != 2 {
		t.Errorf("righe draft_updated %d", n)
	}
	// Un rifiuto non cambia niente e non scrive l'audit.
	err := v.ModificaBozza(ctx, id, modulo("item_description", "", "buyer_city", "Altrove"), chi)
	if r := rifiutoDi(err); r == nil || r.Errori["item_description"][0] != MsgObbligatorio || r.Valori["buyer_city"] != "Altrove" ||
		r.Valori["serial_number"] != "SN-1" || r.Valori["price_euros"] != "50,00" {
		t.Fatalf("rifiuto: %v %+v", err, r)
	}
	if c2 := colonne(t, d, id); !maps.Equal(c, c2) {
		t.Error("il rifiuto ha cambiato la vendita")
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.draft_updated'`); n != 2 {
		t.Errorf("il rifiuto ha scritto l'audit: %d", n)
	}
}

// inventario: VEN-05, VEN-06
// Il testo importato del prezzo: il modulo lo mostra com'è (se non è vuoto), e salvarlo senza toccarlo lascia testo e
// centesimi; un prezzo nuovo toglie il testo; svuotare toglie tutti e due; un testo di soli spazi mostra i centesimi;
// centesimi forgiati lasciano il testo.
func TestModificaBozzaPrezzoImportato(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	cent := int64(12050)
	nuova := func(testoPrezzo string) int64 {
		return metti(t, d, vendita{prezzoTesto: &testoPrezzo, prezzo: &cent})
	}
	id := nuova("120,50 circa")
	s := scheda(t, v, id)
	if got := ValoriBozza(s)["price_euros"]; got != "120,50 circa" {
		t.Fatalf("modulo: %q", got)
	}
	if err := v.ModificaBozza(ctx, id, modulo("price_euros", "120,50 circa", "item_description", "Altro"), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "120,50 circa" || c["prezzo_centesimi"] != "12050" {
		t.Errorf("non toccato: %v %v", c["prezzo_testo"], c["prezzo_centesimi"])
	}
	// Con spazi ai bordi: ripulito è uguale al salvato, non cambia.
	if err := v.ModificaBozza(ctx, id, modulo("price_euros", " 120,50 circa "), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "120,50 circa" {
		t.Errorf("spazi: %v", c["prezzo_testo"])
	}
	if err := v.ModificaBozza(ctx, id, modulo("price_cents", "99"), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "120,50 circa" || c["prezzo_centesimi"] != "99" {
		t.Errorf("centesimi forgiati: %v %v", c["prezzo_testo"], c["prezzo_centesimi"])
	}
	if err := v.ModificaBozza(ctx, id, modulo("price_euros", "130"), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "<nil>" || c["prezzo_centesimi"] != "13000" {
		t.Errorf("nuovo prezzo: %v %v", c["prezzo_testo"], c["prezzo_centesimi"])
	}
	id = nuova("su richiesta")
	if err := v.ModificaBozza(ctx, id, modulo("price_euros", ""), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "<nil>" || c["prezzo_centesimi"] != "<nil>" {
		t.Errorf("svuotato: %v %v", c["prezzo_testo"], c["prezzo_centesimi"])
	}
	// Un prezzo che non è un importo: niente cambia.
	id = nuova("su richiesta")
	if r := rifiutoDi(v.ModificaBozza(ctx, id, modulo("price_euros", "50 euro"), chi)); r == nil || r.Valori["price_euros"] != "50 euro" {
		t.Fatalf("prezzo rifiutato: %+v", r)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "su richiesta" || c["prezzo_centesimi"] != "12050" {
		t.Errorf("rifiutato: %v %v", c["prezzo_testo"], c["prezzo_centesimi"])
	}
	// Un testo di soli spazi: il modulo mostra i centesimi, e salvarli com'è lascia il testo.
	id = nuova("  ")
	if got := ValoriBozza(scheda(t, v, id))["price_euros"]; got != "120,50" {
		t.Fatalf("testo vuoto: %q", got)
	}
	if err := v.ModificaBozza(ctx, id, modulo("price_euros", "120,50"), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "  " || c["prezzo_centesimi"] != "12050" {
		t.Errorf("testo vuoto salvato: %q %v", c["prezzo_testo"], c["prezzo_centesimi"])
	}
	// Uguali centesimi da un altro testo («120.50»): cambiano solo testo (via) e niente centesimi.
	id = nuova("120 e 50")
	if err := v.ModificaBozza(ctx, id, modulo("price_euros", "120.50"), chi); err != nil {
		t.Fatal(err)
	}
	if c := colonne(t, d, id); c["prezzo_testo"] != "<nil>" || c["prezzo_centesimi"] != "12050" {
		t.Errorf("stessi centesimi: %v %v", c["prezzo_testo"], c["prezzo_centesimi"])
	}
}

// inventario: VEN-06, VEN-07
// Modifica ed eliminazione solo di una bozza fuori dal cestino: emessa o chiusa ErrNonInBozza, che non c'è o nel
// cestino ErrVenditaNonTrovata; niente cambia e niente audit.
func TestBozzaSoloInBozza(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	emessa := metti(t, d, vendita{anno: 2026, numero: 1})
	reso := metti(t, d, vendita{anno: 2026, numero: 2, stato: "returned"})
	buttata := metti(t, d, vendita{cestino: true})
	for _, id := range []int64{emessa, reso} {
		prima := colonne(t, d, id)
		if err := v.ModificaBozza(ctx, id, modulo("item_description", "Forgiata"), chi); !errors.Is(err, ErrNonInBozza) {
			t.Errorf("modifica %d: %v", id, err)
		}
		if err := v.EliminaBozza(ctx, id, chi); !errors.Is(err, ErrNonInBozza) {
			t.Errorf("eliminazione %d: %v", id, err)
		}
		if !maps.Equal(prima, colonne(t, d, id)) {
			t.Errorf("%d cambiata", id)
		}
	}
	for _, id := range []int64{buttata, 999, 0, -1} {
		if err := v.ModificaBozza(ctx, id, modulo("item_description", "Forgiata"), chi); !errors.Is(err, ErrVenditaNonTrovata) {
			t.Errorf("modifica %d: %v", id, err)
		}
		if err := v.EliminaBozza(ctx, id, chi); !errors.Is(err, ErrVenditaNonTrovata) {
			t.Errorf("eliminazione %d: %v", id, err)
		}
	}
	if conta(t, d, `SELECT count(*) FROM vendite WHERE id = ? AND descrizione = 'Anello di prova'`, buttata) != 1 {
		t.Error("la bozza nel cestino è cambiata")
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit`); n != 0 {
		t.Errorf("audit %d", n)
	}
}

// inventario: VEN-07
// L'eliminazione cancella davvero la riga (non il cestino), con le sue foto della bozza, e scrive sale.draft_deleted con
// l'id; le altre vendite restano.
func TestEliminaBozza(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	id := crea(t, v, minimo())
	altra := crea(t, v, minimo())
	eseguiSQL(t, d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		VALUES (?, 1, lower(hex(zeroblob(32))), 'a.jpg', 'image/jpeg', 10, zeroblob(32), '2026-11-20T09:00:00.000000Z')`, id)
	if err := v.EliminaBozza(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	if conta(t, d, `SELECT count(*) FROM vendite WHERE id = ?`, id)+conta(t, d, `SELECT count(*) FROM foto_vendite`) != 0 {
		t.Error("bozza o foto rimaste")
	}
	if conta(t, d, `SELECT count(*) FROM vendite WHERE id = ?`, altra) != 1 {
		t.Error("l'altra bozza è sparita")
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.draft_deleted' AND id_risorsa = ? AND risorsa = 'sale'
		AND esito = 'ok' AND dati = '{}' AND attore = 'titolare@example.test'`, sid(id)); n != 1 {
		t.Errorf("audit %d", n)
	}
	if err := v.EliminaBozza(ctx, id, chi); !errors.Is(err, ErrVenditaNonTrovata) {
		t.Errorf("seconda eliminazione: %v", err)
	}
}

// inventario: VEN-04, VEN-06, VEN-07, VEN-32
// Se la riga d'audit non si scrive l'azione si annulla (una transazione sola): niente vendita creata, cambiata o tolta.
func TestBozzaSenzaAuditNienteCambia(t *testing.T) {
	v, d, _ := provaConOrologio(t)
	id := crea(t, v, minimo())
	prima := colonne(t, d, id)
	eseguiSQL(t, d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	if _, err := v.CreaBozza(ctx, minimo(), chi); err == nil || rifiutoDi(err) != nil {
		t.Errorf("creazione: %v", err)
	}
	if err := v.ModificaBozza(ctx, id, modulo("item_description", "Cambiata"), chi); err == nil || rifiutoDi(err) != nil {
		t.Errorf("modifica: %v", err)
	}
	if err := v.EliminaBozza(ctx, id, chi); err == nil || errors.Is(err, ErrNonInBozza) || errors.Is(err, ErrVenditaNonTrovata) {
		t.Errorf("eliminazione: %v", err)
	}
	if conta(t, d, `SELECT count(*) FROM vendite`) != 1 || !maps.Equal(prima, colonne(t, d, id)) {
		t.Error("senza audit qualcosa è cambiato")
	}
}

// inventario: VEN-04, VEN-05
// I valori dei moduli: la vendita nuova (la data data, 24 mesi, il resto vuoto) e una bozza salvata (i suoi valori, il
// prezzo come price_input/2, i NULL vuoti).
func TestValoriDelModulo(t *testing.T) {
	n := ValoriNuovaBozza("2026-11-20")
	if len(n) != len(campiBozza)+1 || n["sale_on"] != "2026-11-20" || n["warranty_months"] != "24" || n["channel"] != "" || n["price_euros"] != "" {
		t.Errorf("nuova: %v", n)
	}
	cent := int64(5)
	s := Scheda{Riga: Riga{DataVendita: "2026-10-15", Canale: "Etsy", Descrizione: "Anello", Acquirente: "Acquirente", PrezzoCentesimi: &cent},
		MesiGaranzia: 0, Citta: testo("Città"), NoteInterne: testo("")}
	b := ValoriBozza(s)
	atteso := map[string]string{"sale_on": "2026-10-15", "channel": "Etsy", "item_description": "Anello", "buyer_display_name": "Acquirente",
		"warranty_months": "0", "buyer_city": "Città", "internal_notes": "", "price_euros": "0,05", "price_cents": "5", "price_text": "",
		"serial_number": "", "buyer_address": "", "buyer_postal_code": "", "buyer_province": "", "buyer_email": "", "buyer_phone": "",
		"buyer_fiscal_id": ""}
	if !maps.Equal(b, atteso) {
		t.Errorf("bozza\n%v\natteso\n%v", b, atteso)
	}
	for _, c := range []struct {
		testo *string
		cent  *int64
		esce  string
	}{{nil, nil, "<nil>"}, {testo(""), nil, "<nil>"}, {testo(" x "), &cent, " x "}, {nil, &cent, "0,05"}, {testo(" "), &cent, "0,05"}} {
		got := "<nil>"
		if p := IngressoEuro(c.testo, c.cent); p != nil {
			got = *p
		}
		if got != c.esce {
			t.Errorf("IngressoEuro: %q, atteso %q", got, c.esce)
		}
	}
	big := int64(1234567)
	if p := IngressoEuro(nil, &big); p == nil || *p != "12345,67" {
		t.Errorf("IngressoEuro grande: %v", p)
	}
}

func sid(id int64) string { return strconv.FormatInt(id, 10) }

// inventario: VEN-04
// La data in tre parti (cast_date/1 di una mappa %{"year","month","day"}): tre interi letti per intero di un giorno che
// esiste (ogni anno intero, come Date.new/3) sono la data; le tre parti vuote sono il campo vuoto; una parte mancante, non intera
// (anche con uno spazio) o un giorno che non c'è «Valore non valido.» (nil).
func TestDataDaiPezzi(t *testing.T) {
	casi := []struct {
		a, m, g *string
		esce    string
	}{
		{testo("2026"), testo("10"), testo("15"), "2026-10-15"},
		{testo("+2026"), testo("010"), testo("5"), "2026-10-05"},
		{testo("-1"), testo("1"), testo("1"), "-0001-01-01"},
		{testo("9999"), testo("12"), testo("31"), "9999-12-31"},
		{testo("2024"), testo("2"), testo("29"), "2024-02-29"},
		{testo(""), testo(""), testo(""), ""},
		{testo(""), testo(""), nil, "<nil>"},
		{testo(""), testo(""), testo("1"), "<nil>"},
		{testo("18446744073709553642"), testo("1"), testo("1"), "9999-01-01"},
		{nil, testo("1"), testo("1"), "<nil>"},
		{testo("2026"), nil, testo("1"), "<nil>"},
		{testo("2026"), testo(""), testo("15"), "<nil>"},
		{testo(" 2026"), testo("10"), testo("15"), "<nil>"},
		{testo("2026"), testo("10"), testo("15 "), "<nil>"},
		{testo("2026"), testo("2"), testo("30"), "<nil>"},
		{testo("2025"), testo("2"), testo("29"), "<nil>"},
		{testo("2026"), testo("13"), testo("1"), "<nil>"},
		{testo("2026"), testo("0"), testo("1"), "<nil>"},
		{testo("2026"), testo("1"), testo("0"), "<nil>"},
		// Date.new/3 accetta ogni anno intero (eval sullo standalone, s150a): fuori dai quattro numeri un anno dello stesso
		// segno e bisestile.
		{testo("10000"), testo("1"), testo("1"), "9996-01-01"},
		{testo("10001"), testo("1"), testo("1"), "9999-01-01"},
		{testo("10000"), testo("2"), testo("29"), "9996-02-29"},
		{testo("10100"), testo("2"), testo("29"), "<nil>"},
		{testo("-10000"), testo("1"), testo("1"), "-9996-01-01"},
		{testo("-10001"), testo("1"), testo("1"), "-9999-01-01"},
		{testo("99999999999999999999999"), testo("1"), testo("1"), "9999-01-01"},
		{testo("1000001"), testo("1"), testo("1"), "9999-01-01"},
		{testo("2026"), testo("99999999999999999999"), testo("1"), "<nil>"},
		{testo("2026"), testo("1"), testo("99999999999999999999"), "<nil>"},
		{testo("2026"), testo("1"), testo("18446744073709551617"), "<nil>"},
		{testo("2026"), testo("18446744073709551617"), testo("1"), "<nil>"},
		{testo("2026"), testo("12"), testo("31"), "2026-12-31"},
		{testo("2026"), testo("4"), testo("31"), "<nil>"},
		{testo("1900"), testo("2"), testo("29"), "<nil>"},
		{testo("2000"), testo("2"), testo("29"), "2000-02-29"},
		{testo("-4"), testo("2"), testo("29"), "-0004-02-29"},
		{testo("2026"), testo("1,5"), testo("1"), "<nil>"},
	}
	for _, c := range casi {
		got := "<nil>"
		if p := DataDaiPezzi(c.a, c.m, c.g); p != nil {
			got = *p
		}
		if got != c.esce {
			t.Errorf("%v/%v/%v: %q, atteso %q", testoDi(c.a), testoDi(c.m), testoDi(c.g), got, c.esce)
		}
	}
}

// inventario: VEN-04, VEN-05
// I testi dei messaggi dei campi, parola per parola: quelli di Ecto come il catalogo it dello standalone, il prezzo come
// lo scrive lo standalone, la data fuori intervallo in italiano (D-142, al posto di «is outside the supported range»).
func TestTestiDeiMessaggi(t *testing.T) {
	for got, atteso := range map[string]string{
		MsgObbligatorio:    "Campo obbligatorio.",
		MsgNonValido:       "Valore non valido.",
		MsgAlmenoZero:      "Almeno 0.",
		MsgAlMassimo120:    "Al massimo 120.",
		MsgDataFuoriAmbito: "Data fuori dall'intervallo consentito (al massimo il 31/12/9987).",
		MsgPrezzoNonValido: "Prezzo non valido: scrivi l'importo in euro, per esempio 150 oppure 150,50.",
		MsgTroppoLungo(20): "Troppo lungo (massimo 20 caratteri).",
	} {
		if got != atteso {
			t.Errorf("%q, atteso %q", got, atteso)
		}
	}
}
