package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La bozza di una vendita (slice 150, VEN-04…VEN-07), come gli eventi new, save e delete di SalesLive e i loro test dello
// standalone a go-baseline (sales_live_test.exs: «the creation has its own address…», «invalid forms do not mutate…»,
// «the price is typed in euros…», «a price that is not an amount…», «staff is denied … crafted sensitive sale events»),
// senza LiveView. Tutti i dati sono inventati.

// moduloVuotoAtteso è #sale-form di una vendita nuova (la data di oggi in negozio: l'orologio finto di facciaConVendite è
// il 22/11/2026) con l'azione data, il token b.token e i canali senza scelta; su /sales con il campo nascosto da_registro.
func moduloVuotoAtteso(b *browser, azione string, dalRegistro ...bool) string {
	segno := ""
	if len(dalRegistro) > 0 && dalRegistro[0] {
		segno = `<input name="da_registro" type="hidden" value="1">` + "\n"
	}
	return `<form id="sale-form" action="` + azione + `" method="post" class="vendita-modulo" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + b.token + `">
` + segno + `<div class="fieldset">
<label for="sale_sale_on"><span class="label">Data vendita</span>
<input type="date" id="sale_sale_on" name="sale[sale_on]" value="2026-11-22" required></label>
</div>
<div class="fieldset">
<label for="sale_channel"><span class="label">Canale</span>
<select id="sale_channel" name="sale[channel]" required>
<option value="eBay">eBay</option>
<option value="Vinted">Vinted</option>
<option value="Etsy">Etsy</option>
<option value="Subito">Subito</option>
<option value="Sito">Sito</option>
<option value="Altro">Altro</option>
</select></label>
</div>
<div class="fieldset vendita-campo-largo">
<label for="sale_item_description"><span class="label">Articolo</span>
<textarea id="sale_item_description" name="sale[item_description]" required>
</textarea></label>
</div>
<div class="fieldset">
<label for="sale_buyer_display_name"><span class="label">Nome acquirente</span>
<input type="text" id="sale_buyer_display_name" name="sale[buyer_display_name]" value="" required></label>
</div>
<div class="fieldset">
<label for="sale_serial_number"><span class="label">Matricola</span>
<input type="text" id="sale_serial_number" name="sale[serial_number]" value=""></label>
</div>
<div class="fieldset">
<label for="sale_price_euros"><span class="label">Prezzo (€)</span>
<input type="text" id="sale_price_euros" name="sale[price_euros]" value="" inputmode="decimal" placeholder="es. 150,00"></label>
</div>
<div class="fieldset">
<label for="sale_warranty_months"><span class="label">Garanzia in mesi</span>
<input type="number" id="sale_warranty_months" name="sale[warranty_months]" value="24" min="0" max="120"></label>
</div>
<div class="fieldset">
<label for="sale_buyer_address"><span class="label">Indirizzo</span>
<input type="text" id="sale_buyer_address" name="sale[buyer_address]" value=""></label>
</div>
<div class="fieldset">
<label for="sale_buyer_postal_code"><span class="label">CAP</span>
<input type="text" id="sale_buyer_postal_code" name="sale[buyer_postal_code]" value=""></label>
</div>
<div class="fieldset">
<label for="sale_buyer_city"><span class="label">Città</span>
<input type="text" id="sale_buyer_city" name="sale[buyer_city]" value=""></label>
</div>
<div class="fieldset">
<label for="sale_buyer_province"><span class="label">Provincia</span>
<input type="text" id="sale_buyer_province" name="sale[buyer_province]" value=""></label>
</div>
<div class="fieldset">
<label for="sale_buyer_email"><span class="label">Email</span>
<input type="email" id="sale_buyer_email" name="sale[buyer_email]" value=""></label>
</div>
<div class="fieldset">
<label for="sale_buyer_phone"><span class="label">Telefono</span>
<input type="text" id="sale_buyer_phone" name="sale[buyer_phone]" value=""></label>
</div>
<div class="fieldset">
<label for="sale_buyer_fiscal_id"><span class="label">Identificativo fiscale</span>
<input type="text" id="sale_buyer_fiscal_id" name="sale[buyer_fiscal_id]" value=""></label>
</div>
<div class="fieldset vendita-campo-largo">
<label for="sale_internal_notes"><span class="label">Note interne</span>
<textarea id="sale_internal_notes" name="sale[internal_notes]">
</textarea></label>
</div>
<button type="submit" class="vendita-campo-largo">Salva bozza</button>
</form>
<ol id="sale-revisions" class="vendita-revisioni">
</ol>
</section>
</main>`
}

// moduloVendita è un modulo della bozza con il token e i campi dati a coppie (sale[<chiave>], valore).
func moduloVendita(b *browser, kv ...string) url.Values {
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set("sale["+kv[i]+"]", kv[i+1])
	}
	return v
}

// bozzaMinima è il modulo minimo valido, con i campi in più dati.
func bozzaMinima(b *browser, kv ...string) url.Values {
	v := moduloVendita(b, "sale_on", "2026-09-05", "channel", "Vinted", "item_description", "Anello inventato", "buyer_display_name", "Acquirente Prova")
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set("sale["+kv[i]+"]", kv[i+1])
	}
	return v
}

// ultimaVendita è l'id dell'ultima vendita scritta.
func (p provaVendite) ultimaVendita(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := p.d.Lettura.QueryRow(`SELECT max(id) FROM vendite`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (p provaVendite) conta(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := p.d.Lettura.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// inventario: VEN-04, VEN-02
// La pagina della bozza nuova, per titolare e dipendente (the creation has its own address…): «← Indietro» al registro,
// il registro, «Nuova vendita» e il modulo vuoto con la data di oggi in negozio e 24 mesi, senza il riquadro della
// vendita né «Elimina bozza»; i filtri dell'indirizzo restano nel registro, nella barra e nell'azione del modulo. /sales
// ha lo stesso modulo, senza la barra.
func TestNuovaVenditaPagina(t *testing.T) {
	p := facciaConVendite(t, nil)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Collana emessa", "Acquirente Uno", "", 2026, 1, nil, false)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/sales/nuova", nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", nome, r.codice)
		}
		contiene(t, nome, r.corpo, "<title>Vendite · Laboratorio</title>", `<a id="sale-back" href="/sales" class="gs-back-btn">← Indietro</a>`,
			`<a id="sale-`+sid(emessa)+`" href="/sales/`+sid(emessa)+`"`, "<section class=\"vendita-scheda\">\n<h2>Nuova vendita</h2>\n"+moduloVuotoAtteso(b, "/sales/nuova"))
		nonContiene(t, nome, r.corpo, `id="sale-detail"`, `id="delete-draft"`, "Elimina bozza")
		r = b.vai("GET", "/sales/nuova?stato=draft&p=4", nil, nil)
		contiene(t, nome+" con filtri", r.corpo, `<a id="sale-back" href="/sales?stato=draft" class="gs-back-btn">← Indietro</a>`,
			`<p id="register-empty">Nessuna vendita per questi filtri.</p>`, `<form id="sale-form" action="/sales/nuova?stato=draft" method="post"`,
			`<a id="new-sale" href="/sales/nuova?stato=draft" class="pulsante-contorno">Nuova bozza</a>`)
		nonContiene(t, nome+" con filtri", r.corpo, `<a id="sale-`+sid(emessa)+`"`)
		r = b.vai("GET", "/sales?cerca=collana", nil, nil)
		contiene(t, nome+" registro", r.corpo, "<h2>Nuova vendita</h2>\n"+moduloVuotoAtteso(b, "/sales/nuova?cerca=collana", true))
		nonContiene(t, nome+" registro", r.corpo, `id="sale-back"`)
	}
}

// inventario: VEN-04, VEN-32
// Salvare una bozza nuova (owner configures shop and creates…; staff is denied…): 302 alla sua scheda con i filtri,
// «Vendita salvata.» una volta sola, il riquadro e il modulo con i valori salvati (ripuliti, il prezzo in euro come
// «120,00»), la riga sale.draft_created con l'attore; «Elimina bozza» con la conferma solo per il titolare. Le righe
// delle caselle arrivano con «\r\n» e si salvano con «\n».
func TestCreaVendita(t *testing.T) {
	p := facciaConVendite(t, nil)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		b.vai("GET", "/sales/nuova", nil, nil)
		r := b.vai("POST", "/sales/nuova?stato=draft", bozzaMinima(b, "item_description", "  Anello\r\nda 120 ", "price_euros", "120",
			"internal_notes", "Riga uno\r\nRiga due", "buyer_city", "  "), nil)
		id := p.ultimaVendita(t)
		if !redirectA(r, "/sales/"+sid(id)+"?stato=draft") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		r = b.vai("GET", r.location, nil, nil)
		contiene(t, nome, r.corpo, `<div role="status" class="flash flash-info">Vendita salvata.</div>`, "<h2>Bozza</h2>",
			`<p id="sale-detail-code" class="vendita-codice">Bozza non emessa</p>`, `<p id="sale-detail-price">Prezzo: 120,00 €</p>`,
			`<form id="sale-form" action="/sales/`+sid(id)+`/modifica?stato=draft" method="post"`,
			`name="sale[price_euros]" value="120,00"`, `name="sale[buyer_city]" value=""`, "required>\nAnello\nda 120</textarea>",
			"<textarea id=\"sale_internal_notes\" name=\"sale[internal_notes]\">\nRiga uno\nRiga due</textarea>",
			`<option value="Vinted" selected>Vinted</option>`, `<a id="sale-`+sid(id)+`" href="/sales/`+sid(id)+`?stato=draft"`)
		// «Emetti dati salvati» per tutti (slice 152), poi «Elimina bozza» del titolare, nello stesso riquadro.
		emetti := `<div class="vendita-azioni">
<form action="/sales/` + sid(id) + `/emetti?stato=draft" method="post" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + b.token + `">
<button id="issue-sale" type="submit" data-confirm="Emettere i dati salvati? Non saranno modificabili.">Emetti dati salvati</button>
</form>
`
		elimina := `<form action="/sales/` + sid(id) + `/elimina?stato=draft" method="post" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + b.token + `">
<button id="delete-draft" type="submit" class="pulsante-pericolo" data-confirm="Eliminare questa bozza?">Elimina bozza</button>
</form>
</div>`
		if nome == "titolare" {
			contiene(t, nome, r.corpo, emetti+elimina)
		} else {
			contiene(t, nome, r.corpo, emetti+`</div>`)
			nonContiene(t, nome, r.corpo, `id="delete-draft"`, "Elimina bozza")
		}
		if r2 := b.vai("GET", "/sales/"+sid(id), nil, nil); strings.Contains(r2.corpo, "Vendita salvata.") {
			t.Errorf("%s: il messaggio resta", nome)
		}
		email := map[string]string{"titolare": "titolare@esempio.it", "dipendente": "banco@esempio.it"}[nome]
		if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.draft_created' AND risorsa = 'sale' AND id_risorsa = ? AND attore = ?`, sid(id), email); n != 1 {
			t.Errorf("%s: audit %d", nome, n)
		}
		var descr, note string
		if err := p.d.Lettura.QueryRow(`SELECT descrizione, note_interne FROM vendite WHERE id = ?`, id).Scan(&descr, &note); err != nil {
			t.Fatal(err)
		}
		if descr != "Anello\nda 120" || note != "Riga uno\nRiga due" {
			t.Errorf("%s: %q %q", nome, descr, note)
		}
	}
}

// inventario: VEN-04, VEN-05
// Le regole dei campi viste dalla pagina: un modulo rifiutato è la pagina ridisegnata (200, nessun messaggio in alto) con
// l'errore sotto il campo e il valore scritto, e niente scritto; i bordi passano e salvano.
func TestCreaVenditaRegoleDeiCampi(t *testing.T) {
	p := facciaConVendite(t, nil)
	b := dipendenteDentro(t, p.h)
	b.vai("GET", "/sales/nuova", nil, nil)
	casi := []struct {
		nome, campo, valore, errore, mostrato string
	}{
		{"articolo vuoto", "item_description", "   ", vendite.MsgObbligatorio, ""},
		{"acquirente vuoto", "buyer_display_name", "", vendite.MsgObbligatorio, `name="sale[buyer_display_name]" value=""`},
		{"data vuota", "sale_on", "", vendite.MsgObbligatorio, `name="sale[sale_on]" value=""`},
		{"canale sconosciuto", "channel", "ebay", vendite.MsgNonValido, ""},
		{"mesi 121", "warranty_months", "121", vendite.MsgAlMassimo120, `name="sale[warranty_months]" value="121"`},
		{"mesi -1", "warranty_months", "-1", vendite.MsgAlmenoZero, `name="sale[warranty_months]" value="-1"`},
		{"mesi vuoti", "warranty_months", "", vendite.MsgObbligatorio, `name="sale[warranty_months]" value=""`},
		{"mesi testo", "warranty_months", "due anni", vendite.MsgNonValido, `name="sale[warranty_months]" value="due anni"`},
		{"anno 9988", "sale_on", "9988-01-01", vendite.MsgDataFuoriAmbito, `name="sale[sale_on]" value="9988-01-01"`},
		{"giorno che non c'è", "sale_on", "2026-02-30", vendite.MsgNonValido, `name="sale[sale_on]" value="2026-02-30"`},
		{"anno zero", "sale_on", "0000-06-01", vendite.MsgNonValido, `name="sale[sale_on]" value="0000-06-01"`},
		{"prezzo negativo", "price_euros", "-5", vendite.MsgPrezzoNonValido, `name="sale[price_euros]" value="-5"`},
		{"prezzo tre decimali", "price_euros", "150,505", vendite.MsgPrezzoNonValido, ""},
		{"prezzo troppe cifre", "price_euros", "123456789012345678901", vendite.MsgPrezzoNonValido, ""},
		{"prezzo con l'euro", "price_euros", " 50 euro ", vendite.MsgPrezzoNonValido, `name="sale[price_euros]" value="50 euro"`},
		{"matricola lunga", "serial_number", strings.Repeat("s", 256), vendite.MsgTroppoLungo(255), ""},
		{"CAP lungo", "buyer_postal_code", strings.Repeat("1", 21), vendite.MsgTroppoLungo(20), ""},
		{"città lunga", "buyer_city", strings.Repeat("c", 121), vendite.MsgTroppoLungo(120), ""},
		{"provincia lunga", "buyer_province", strings.Repeat("p", 21), vendite.MsgTroppoLungo(20), ""},
		{"telefono lungo", "buyer_phone", strings.Repeat("0", 81), vendite.MsgTroppoLungo(80), ""},
		{"identificativo lungo", "buyer_fiscal_id", strings.Repeat("F", 41), vendite.MsgTroppoLungo(40), ""},
		{"email lunga", "buyer_email", strings.Repeat("e", 256), vendite.MsgTroppoLungo(255), ""},
		{"indirizzo lungo", "buyer_address", strings.Repeat("v", 256), vendite.MsgTroppoLungo(255), ""},
		{"acquirente lungo", "buyer_display_name", strings.Repeat("a", 256), vendite.MsgTroppoLungo(255), ""},
		{"articolo lungo", "item_description", strings.Repeat("x", 2001), vendite.MsgTroppoLungo(2000), ""},
	}
	for _, c := range casi {
		r := b.vai("POST", "/sales/nuova", bozzaMinima(b, c.campo, c.valore), nil)
		if r.codice != 200 {
			t.Errorf("%s: %d %q", c.nome, r.codice, r.location)
			continue
		}
		// L'errore sta sotto il suo campo: subito dopo la sua etichetta.
		i := strings.Index(r.corpo, `name="sale[`+c.campo+`]"`)
		j := strings.Index(r.corpo[max(i, 0):], "</div>")
		if i < 0 || j < 0 || !strings.Contains(r.corpo[i:i+j], `<p class="field-error">`+inHTML(c.errore)+`</p>`) {
			t.Errorf("%s: errore %q non sotto il campo", c.nome, c.errore)
		}
		if n := strings.Count(r.corpo, `class="field-error"`); n != 1 {
			t.Errorf("%s: %d errori", c.nome, n)
		}
		contiene(t, c.nome, r.corpo, "<h2>Nuova vendita</h2>", `<a id="sale-back" href="/sales"`, c.mostrato)
		nonContiene(t, c.nome, r.corpo, "flash-info", "flash-errore")
	}
	if n := p.conta(t, `SELECT count(*) FROM vendite`) + p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.%'`); n != 0 {
		t.Fatalf("i rifiuti hanno scritto %d righe", n)
	}
	buoni := []struct{ campo, valore, colonna, salvato string }{
		{"warranty_months", "0", "mesi_garanzia", "0"},
		{"warranty_months", "120", "mesi_garanzia", "120"},
		{"sale_on", "9987-12-31", "data_vendita", "9987-12-31"},
		{"price_euros", "150", "prezzo_centesimi", "15000"},
		{"price_euros", "150,50", "prezzo_centesimi", "15050"},
		{"price_euros", "99.90", "prezzo_centesimi", "9990"},
		{"price_euros", "", "ifnull(prezzo_centesimi, 'NULL')", "NULL"},
		{"buyer_postal_code", strings.Repeat("1", 20), "acquirente_cap", strings.Repeat("1", 20)},
		{"item_description", strings.Repeat("x", 2000), "length(descrizione)", "2000"},
		{"channel", "Subito", "canale", "Subito"},
	}
	for _, c := range buoni {
		r := b.vai("POST", "/sales/nuova", bozzaMinima(b, c.campo, c.valore), nil)
		id := p.ultimaVendita(t)
		if !redirectA(r, "/sales/"+sid(id)) {
			t.Errorf("%s=%q: %d %q", c.campo, c.valore, r.codice, r.location)
			continue
		}
		var got string
		if err := p.d.Lettura.QueryRow(`SELECT `+c.colonna+` FROM vendite WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.salvato {
			t.Errorf("%s=%q: salvato %q, atteso %q", c.campo, c.valore, got, c.salvato)
		}
	}
}

// inHTML è il testo come lo scrive html/template in un nodo di testo.
func inHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "'", "&#39;", "<", "&lt;", ">", "&gt;", `"`, "&#34;").Replace(s)
}

// inventario: VEN-06
// La modifica di una bozza: riuscita, la scheda con «Vendita salvata.» e i valori nuovi e sale.draft_updated; rifiutata,
// la scheda ridisegnata con il riquadro del salvato e il modulo con i valori scritti e l'errore (a price that is not an
// amount…), niente scritto. Il prezzo importato resta se non si tocca.
func TestModificaVendita(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-11-03", "Etsy", "Bracciale inventato", "Acquirente Due", "", 0, 0, 5000, false)
	eseguiSQL(t, p.d, `UPDATE vendite SET prezzo_testo = '50 circa' WHERE id = ?`, id)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/sales/"+sid(id)+"?cerca=bracciale", nil, nil)
		contiene(t, nome, r.corpo, `<form id="sale-form" action="/sales/`+sid(id)+`/modifica?cerca=bracciale" method="post"`,
			`name="sale[price_euros]" value="50 circa"`, `<option value="Etsy" selected>Etsy</option>`, `name="sale[warranty_months]" value="24"`)
		r = b.vai("POST", "/sales/"+sid(id)+"/modifica?cerca=bracciale", moduloVendita(b, "price_euros", "50 euro", "buyer_city", " Altrove "), nil)
		if r.codice != 200 {
			t.Fatalf("%s: rifiuto %d", nome, r.codice)
		}
		contiene(t, nome+" rifiuto", r.corpo, "<h2>Bozza</h2>", `<p id="sale-detail-price">Prezzo: 50 circa €</p>`,
			`name="sale[price_euros]" value="50 euro" inputmode="decimal" placeholder="es. 150,00"></label>`+"\n"+`<p class="field-error">`+inHTML(vendite.MsgPrezzoNonValido)+`</p>`,
			`name="sale[buyer_city]" value="Altrove"`, `<a id="sale-back" href="/sales?cerca=bracciale"`)
		nonContiene(t, nome+" rifiuto", r.corpo, "flash-info", "flash-errore")
		r = b.vai("POST", "/sales/"+sid(id)+"/modifica?cerca=bracciale", moduloVendita(b, "price_euros", "50 circa", "item_description", "Bracciale "+nome), nil)
		if !redirectA(r, "/sales/"+sid(id)+"?cerca=bracciale") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		r = b.vai("GET", r.location, nil, nil)
		contiene(t, nome+" salvata", r.corpo, `<div role="status" class="flash flash-info">Vendita salvata.</div>`,
			`<p id="sale-detail-item">Bracciale `+nome+`</p>`, `<p id="sale-detail-price">Prezzo: 50 circa €</p>`)
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.draft_updated' AND id_risorsa = ?`, sid(id)); n != 2 {
		t.Errorf("audit %d", n)
	}
	var testoPrezzo string
	if err := p.d.Lettura.QueryRow(`SELECT prezzo_testo FROM vendite WHERE id = ?`, id).Scan(&testoPrezzo); err != nil || testoPrezzo != "50 circa" {
		t.Errorf("testo del prezzo %q %v", testoPrezzo, err)
	}
}

// inventario: VEN-06, VEN-14, VEN-07, VEN-18, ACC-05
// Le vendite che non sono bozze: la scheda non ha né il modulo della bozza né «Elimina bozza» (il titolare ha quello
// della correzione, verso /correggi: slice 153); il save forgiato della bozza del dipendente ha «Operazione riservata al
// titolare.» (la correzione è del titolare), quello del titolare torna alla scheda senza messaggio (la correzione ha la
// sua rotta, /correggi, vendita_correzione.go); niente cambia. Una vendita che non c'è, nel cestino o un id illeggibile:
// il registro con «Operazione non consentita.».
func TestModificaVenditaNonBozza(t *testing.T) {
	p := facciaConVendite(t, nil)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Orologio inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	buttata := p.vendita(t, "2026-10-16", "eBay", "Bozza buttata", "Acquirente Cestino", "", 0, 0, nil, true)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/sales/"+sid(emessa), nil, nil)
		nonContiene(t, nome, r.corpo, `/modifica`, `id="delete-draft"`, "Salva bozza")
		if nome == "titolare" {
			contiene(t, nome, r.corpo, `<form id="sale-form" action="/sales/`+sid(emessa)+`/correggi" method="post"`)
		} else {
			nonContiene(t, nome, r.corpo, `id="sale-form"`)
		}
		r = b.vai("POST", "/sales/"+sid(emessa)+"/modifica?stato=issued", moduloVendita(b, "item_description", "Correzione forgiata"), nil)
		if !redirectA(r, "/sales/"+sid(emessa)+"?stato=issued") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		r = b.vai("GET", r.location, nil, nil)
		if nome == "dipendente" {
			contiene(t, nome, r.corpo, `<div role="alert" class="flash flash-errore">Operazione riservata al titolare.</div>`)
		} else {
			nonContiene(t, nome, r.corpo, "flash-errore", "flash-info")
		}
		for _, percorso := range []string{"/sales/" + sid(buttata) + "/modifica", "/sales/999999/modifica", "/sales/abc/modifica", "/sales/0/modifica"} {
			r = b.vai("POST", percorso+"?cerca=x", moduloVendita(b, "item_description", "Forgiata"), nil)
			if !redirectA(r, "/sales?cerca=x") {
				t.Errorf("%s %s: %d %q", nome, percorso, r.codice, r.location)
			}
			r = b.vai("GET", r.location, nil, nil)
			contiene(t, nome+" "+percorso, r.corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`)
		}
	}
	if n := p.conta(t, `SELECT count(*) FROM vendite WHERE descrizione LIKE '%orgiat%'`) + p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.%'`); n != 0 {
		t.Fatalf("scritto %d", n)
	}
}

// inventario: VEN-07, ACC-05
// «Elimina bozza» (invalid forms do not mutate…; staff is denied … crafted sensitive sale events): il titolare cancella
// la bozza e torna al registro con i filtri senza messaggio, con sale.draft_deleted; il POST forgiato del dipendente
// torna alla scheda con «Operazione riservata al titolare.» e la bozza resta; una vendita emessa «Eliminazione non
// consentita.» sulla scheda, una che non c'è sul registro.
func TestEliminaVendita(t *testing.T) {
	p := facciaConVendite(t, nil)
	bozza := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Orologio inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	dip := dipendenteDentro(t, p.h)
	dip.vai("GET", "/sales/"+sid(bozza), nil, nil)
	r := dip.vai("POST", "/sales/"+sid(bozza)+"/elimina?stato=draft", url.Values{"_csrf_token": {dip.token}}, nil)
	if !redirectA(r, "/sales/"+sid(bozza)+"?stato=draft") {
		t.Fatalf("dipendente: %d %q", r.codice, r.location)
	}
	r = dip.vai("GET", r.location, nil, nil)
	contiene(t, "dipendente", r.corpo, `<div role="alert" class="flash flash-errore">Operazione riservata al titolare.</div>`, `<p id="sale-detail-item">Bracciale inventato</p>`)
	if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ?`, bozza) != 1 {
		t.Fatal("il dipendente ha eliminato")
	}
	tit := titolareDentro(t, p.h)
	tit.vai("GET", "/sales/"+sid(emessa), nil, nil)
	r = tit.vai("POST", "/sales/"+sid(emessa)+"/elimina", url.Values{"_csrf_token": {tit.token}}, nil)
	if !redirectA(r, "/sales/"+sid(emessa)) {
		t.Fatalf("emessa: %d %q", r.codice, r.location)
	}
	contiene(t, "emessa", tit.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Eliminazione non consentita.</div>`)
	r = tit.vai("POST", "/sales/"+sid(bozza)+"/elimina?stato=draft", url.Values{"_csrf_token": {tit.token}}, nil)
	if !redirectA(r, "/sales?stato=draft") {
		t.Fatalf("titolare: %d %q", r.codice, r.location)
	}
	r = tit.vai("GET", r.location, nil, nil)
	contiene(t, "dopo", r.corpo, `<p id="register-empty">Nessuna vendita per questi filtri.</p>`, "<h2>Nuova vendita</h2>")
	nonContiene(t, "dopo", r.corpo, "flash-errore", "flash-info")
	if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ?`, bozza) != 0 || p.conta(t, `SELECT count(*) FROM vendite WHERE id = ?`, emessa) != 1 {
		t.Fatal("eliminazione sbagliata")
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.draft_deleted' AND id_risorsa = ? AND attore = 'titolare@esempio.it'`, sid(bozza)); n != 1 {
		t.Errorf("audit %d", n)
	}
	for _, percorso := range []string{"/sales/" + sid(bozza) + "/elimina", "/sales/abc/elimina"} {
		r = tit.vai("POST", percorso+"?cerca=x", url.Values{"_csrf_token": {tit.token}}, nil)
		if !redirectA(r, "/sales?cerca=x") {
			t.Fatalf("%s: %d %q", percorso, r.codice, r.location)
		}
		contiene(t, percorso, tit.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Eliminazione non consentita.</div>`)
	}
	// Il dipendente su un id illeggibile torna al registro.
	if r := dip.vai("POST", "/sales/abc/elimina?cerca=x", url.Values{"_csrf_token": {dip.token}}, nil); !redirectA(r, "/sales?cerca=x") {
		t.Errorf("dipendente id illeggibile: %d %q", r.codice, r.location)
	}
}

// inventario: VEN-04, VEN-06, ACC-05
// Moduli forgiati e accesso: senza la mappa sale si torna alla pagina senza messaggio e niente si scrive; senza il token
// il 403; senza accesso il login.
func TestVenditaModuliForgiati(t *testing.T) {
	p := facciaConVendite(t, nil)
	bozza := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/nuova", nil, nil)
	for nome, v := range map[string]url.Values{
		"vuoto":  {"_csrf_token": {b.token}},
		"testo":  {"_csrf_token": {b.token}, "sale": {"x"}},
		"lista":  {"_csrf_token": {b.token}, "sale[]": {"x"}},
		"altro":  {"_csrf_token": {b.token}, "vendita[item_description]": {"x"}},
		"misto":  {"_csrf_token": {b.token}, "sale": {"x"}, "sale[item_description]": {"x"}},
		"filtri": {"_csrf_token": {b.token}, "filters[cerca]": {"x"}},
	} {
		if r := b.vai("POST", "/sales/nuova?cerca=x", v, nil); !redirectA(r, "/sales/nuova?cerca=x") {
			t.Errorf("%s nuova: %d %q", nome, r.codice, r.location)
		}
		if r := b.vai("POST", "/sales/"+sid(bozza)+"/modifica", v, nil); !redirectA(r, "/sales/"+sid(bozza)) {
			t.Errorf("%s modifica: %d %q", nome, r.codice, r.location)
		}
	}
	// Un id illeggibile va al registro con «Operazione non consentita.» anche senza la mappa sale.
	if r := b.vai("POST", "/sales/abc/modifica?cerca=x", url.Values{"_csrf_token": {b.token}}, nil); !redirectA(r, "/sales?cerca=x") {
		t.Errorf("id illeggibile senza mappa: %d %q", r.codice, r.location)
	} else {
		contiene(t, "id illeggibile senza mappa", b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`)
	}
	// Un campo come lista: «Valore non valido.» sotto il campo.
	v := bozzaMinima(b)
	v.Del("sale[channel]")
	v.Set("sale[channel][]", "eBay")
	r := b.vai("POST", "/sales/nuova", v, nil)
	contiene(t, "canale lista", r.corpo, "</select></label>\n"+`<p class="field-error">Valore non valido.</p>`)
	senza := bozzaMinima(b)
	senza.Del("_csrf_token")
	for _, percorso := range []string{"/sales/nuova", "/sales/" + sid(bozza) + "/modifica", "/sales/" + sid(bozza) + "/elimina"} {
		if r := b.vai("POST", percorso, senza, nil); r.codice != 403 {
			t.Errorf("%s senza token: %d", percorso, r.codice)
		}
	}
	anonimo := nuovoBrowser(t, p.h)
	if r := anonimo.vai("GET", "/sales/nuova", nil, nil); !redirectA(r, "/login") {
		t.Errorf("nuova senza accesso: %d %q", r.codice, r.location)
	}
	if p.conta(t, `SELECT count(*) FROM vendite`) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.%'`) != 0 {
		t.Fatal("un modulo forgiato ha scritto")
	}
}

// facciaConAltreVendite è la faccia interna sul database e sugli account di p, con le vendite v al posto di quelle vere.
func facciaConAltreVendite(t *testing.T, p provaVendite, v Vendite) http.Handler {
	t.Helper()
	o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, accounts.NuoviUtenti(p.d, o))
	dd.Orologio, dd.Limiti, dd.Vendite = o, ratelimit.Nuovo(o), v
	h, _, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// venditeRifiutoSparita rifiutano il modulo, ma la vendita non c'è più quando la scheda si ridisegna.
type venditeRifiutoSparita struct{ venditeFinte }

func (venditeRifiutoSparita) ModificaBozza(context.Context, int64, vendite.ModuloBozza, audit.Contesto) error {
	return &vendite.BozzaRifiutata{Errori: map[string][]string{"item_description": {vendite.MsgObbligatorio}}, Valori: map[string]string{}}
}

// inventario: VEN-06
// Un rifiuto della modifica su una vendita che intanto è sparita (eliminata o nel cestino da un'altra persona): il
// registro con «Operazione non consentita.», non il 500.
func TestModificaVenditaRifiutoSparita(t *testing.T) {
	p := facciaConVendite(t, nil)
	b := titolareDentro(t, facciaConAltreVendite(t, p, venditeRifiutoSparita{}))
	b.vai("GET", "/sales", nil, nil)
	r := b.vai("POST", "/sales/7/modifica?cerca=x", moduloVendita(b, "item_description", ""), nil)
	if !redirectA(r, "/sales?cerca=x") {
		t.Fatalf("%d %q", r.codice, r.location)
	}
	contiene(t, "sparita", b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`)
}

// venditeBozzaGuasta leggono e mostrano, ma non scrivono.
type venditeBozzaGuasta struct{ Vendite }

func (venditeBozzaGuasta) CreaBozza(context.Context, vendite.ModuloBozza, audit.Contesto) (int64, error) {
	return 0, errors.New("database guasto")
}

func (venditeBozzaGuasta) ModificaBozza(context.Context, int64, vendite.ModuloBozza, audit.Contesto) error {
	return errors.New("database guasto")
}

func (venditeBozzaGuasta) EliminaBozza(context.Context, int64, audit.Contesto) error {
	return errors.New("database guasto")
}

// inventario: VEN-04, VEN-06, VEN-07
// Un guasto del database: la creazione ridisegna con «Operazione non consentita.» e i valori scritti; la modifica
// ridisegna la scheda con il messaggio e il salvato; l'eliminazione «Eliminazione non consentita.» sulla scheda. La
// faccia senza vendite e le vendite guaste in lettura sono il 500.
func TestVenditaBozzaGuasti(t *testing.T) {
	p := facciaConVendite(t, nil)
	bozza := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	b := titolareDentro(t, facciaConAltreVendite(t, p, venditeBozzaGuasta{vendite.Nuove(p.d, clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)))}))
	b.vai("GET", "/sales/nuova", nil, nil)
	r := b.vai("POST", "/sales/nuova", bozzaMinima(b, "item_description", "Anello <scritto>"), nil)
	contiene(t, "creazione", r.corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`,
		"required>\nAnello &lt;scritto&gt;</textarea>", `name="sale[sale_on]" value="2026-09-05"`, `name="sale[warranty_months]" value="24"`)
	r = b.vai("POST", "/sales/"+sid(bozza)+"/modifica", moduloVendita(b, "item_description", "Cambiata"), nil)
	contiene(t, "modifica", r.corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`,
		`<p id="sale-detail-item">Bracciale inventato</p>`, "required>\nBracciale inventato</textarea>")
	r = b.vai("POST", "/sales/"+sid(bozza)+"/elimina", url.Values{"_csrf_token": {b.token}}, nil)
	if !redirectA(r, "/sales/"+sid(bozza)) {
		t.Fatalf("eliminazione: %d %q", r.codice, r.location)
	}
	contiene(t, "eliminazione", b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Eliminazione non consentita.</div>`)
	for nome, v := range map[string]Vendite{"guaste": venditeGuaste{}, "assenti": nil} {
		b := titolareDentro(t, facciaConAltreVendite(t, p, v))
		b.vai("GET", "/", nil, nil) // il token: le pagine delle vendite sono il 500
		for _, c := range []struct{ metodo, percorso string }{{"GET", "/sales/nuova"}, {"POST", "/sales/" + sid(bozza) + "/modifica"}} {
			var f url.Values
			if c.metodo == "POST" {
				f = moduloVendita(b, "item_description", "x")
			}
			if r := b.vai(c.metodo, c.percorso, f, nil); r.codice != 500 {
				t.Errorf("%s %s %s: %d", nome, c.metodo, c.percorso, r.codice)
			}
		}
	}
}

// inventario: VEN-05
// Il prezzo delle vendite si legge con la stessa regola dei prezzi delle buste (Money.cents/1 per tutti e due nello
// standalone): vendite.Centesimi e buste.Centesimi danno lo stesso risultato.
func TestCentesimiDelleVenditeComeLeBuste(t *testing.T) {
	for _, s := range []string{"", "0", "150", "150,50", "150.5", "150,505", "-5", "1.000", "1.000,00", " 5", "5 ", "€5", "12345678901234567,89",
		"123456789012345678901", "92233720368547758,07", "92233720368547758,08", "0,01", ",5", "5,", "٥", "00012", "00000000000000000001", "000000000000000000001"} {
		c1, ok1 := vendite.Centesimi(s)
		c2, ok2 := buste.Centesimi(s)
		if c1 != c2 || ok1 != ok2 {
			t.Errorf("%q: vendite %d %v, buste %d %v", s, c1, ok1, c2, ok2)
		}
	}
}

// inventario: VEN-04, VEN-02
// Il modulo di /sales ridisegnato dopo un rifiuto (o un guasto) resta senza «← Indietro» e con il suo campo nascosto, anche
// al secondo rifiuto, come lo standalone, che resta su /sales; quello di /sales/nuova ha la barra.
func TestNuovaVenditaDalRegistroSenzaBarra(t *testing.T) {
	p := facciaConVendite(t, nil)
	b := dipendenteDentro(t, p.h)
	b.vai("GET", "/sales", nil, nil)
	dalRegistro := func() url.Values {
		v := bozzaMinima(b, "item_description", "")
		v.Set("da_registro", "1")
		return v
	}
	for i := 0; i < 2; i++ {
		r := b.vai("POST", "/sales/nuova?cerca=x", dalRegistro(), nil)
		if r.codice != 200 {
			t.Fatalf("rifiuto %d: %d", i, r.codice)
		}
		contiene(t, "dal registro", r.corpo, `<input name="da_registro" type="hidden" value="1">`, `<p class="field-error">Campo obbligatorio.</p>`)
		nonContiene(t, "dal registro", r.corpo, `id="sale-back"`)
	}
	for _, v := range []string{"0", "", "si"} {
		f := bozzaMinima(b, "item_description", "")
		f.Set("da_registro", v)
		r := b.vai("POST", "/sales/nuova?cerca=x", f, nil)
		contiene(t, "da_registro="+v, r.corpo, `<a id="sale-back" href="/sales?cerca=x" class="gs-back-btn">← Indietro</a>`)
		nonContiene(t, "da_registro="+v, r.corpo, `name="da_registro"`)
	}
	// Un guasto dal registro: il messaggio, senza la barra.
	g := titolareDentro(t, facciaConAltreVendite(t, p, venditeBozzaGuasta{vendite.Nuove(p.d, clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC)))}))
	g.vai("GET", "/sales", nil, nil)
	f := bozzaMinima(g)
	f.Set("da_registro", "1")
	r := g.vai("POST", "/sales/nuova", f, nil)
	contiene(t, "guasto dal registro", r.corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`, `name="da_registro"`)
	nonContiene(t, "guasto dal registro", r.corpo, `id="sale-back"`)
}

// inventario: VEN-04
// La data come la legge cast_date/1 di Ecto: un istante vale il suo giorno; la mappa sale[sale_on][year|month|day] con
// tre interi è la data, con le tre parti vuote il campo vuoto («Campo obbligatorio.»), con una parte mancante, vuota o
// non un testo, o come lista, «Valore non valido.».
func TestCreaVenditaDataComeEcto(t *testing.T) {
	p := facciaConVendite(t, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/nuova", nil, nil)
	salvata := func(nome string, v url.Values, attesa string) {
		t.Helper()
		r := b.vai("POST", "/sales/nuova", v, nil)
		id := p.ultimaVendita(t)
		if !redirectA(r, "/sales/"+sid(id)) {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		var data string
		if err := p.d.Lettura.QueryRow(`SELECT data_vendita FROM vendite WHERE id = ?`, id).Scan(&data); err != nil || data != attesa {
			t.Errorf("%s: %q %v", nome, data, err)
		}
	}
	salvata("istante", bozzaMinima(b, "sale_on", "2026-10-15T23:30:00+02:00"), "2026-10-15")
	salvata("spazio", bozzaMinima(b, "sale_on", "2026-10-16 08:00:00.5"), "2026-10-16")
	pezzi := func(kv ...string) url.Values {
		v := bozzaMinima(b)
		v.Del("sale[sale_on]")
		for i := 0; i+1 < len(kv); i += 2 {
			v.Set("sale[sale_on]"+kv[i], kv[i+1])
		}
		return v
	}
	salvata("tre parti", pezzi("[year]", "2026", "[month]", "3", "[day]", "07"), "2026-03-07")
	rifiuto := func(nome string, v url.Values, msg string, scritto ...string) {
		t.Helper()
		r := b.vai("POST", "/sales/nuova", v, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		// Una mappa non si rimostra (il campo è vuoto); un testo si rimostra com'è scritto.
		contiene(t, nome, r.corpo, `name="sale[sale_on]" value="`+strings.Join(scritto, "")+`" required></label>`+"\n"+`<p class="field-error">`+msg+`</p>`)
	}
	rifiuto("tre parti vuote", pezzi("[year]", "", "[month]", "", "[day]", ""), "Campo obbligatorio.")
	rifiuto("parte mancante", pezzi("[year]", "2026", "[month]", "3"), "Valore non valido.")
	rifiuto("parte vuota", pezzi("[year]", "2026", "[month]", "", "[day]", "7"), "Valore non valido.")
	rifiuto("parte non testo", pezzi("[year][]", "2026", "[month]", "3", "[day]", "7"), "Valore non valido.")
	rifiuto("giorno che non c'è", pezzi("[year]", "2026", "[month]", "2", "[day]", "30"), "Valore non valido.")
	rifiuto("lista", pezzi("[]", "2026-03-07"), "Valore non valido.")
	// Date.new/3 accetta ogni anno (eval sullo standalone, s150a): il 10000 lo ferma la D-142, il -10000 il CHECK delle date.
	rifiuto("anno 10000", pezzi("[year]", "10000", "[month]", "1", "[day]", "1"), inHTML(vendite.MsgDataFuoriAmbito), "9996-01-01")
	rifiuto("anno -10000", pezzi("[year]", "-10000", "[month]", "1", "[day]", "1"), "Valore non valido.", "-9996-01-01")
	rifiuto("ora fuori limite", bozzaMinima(b, "sale_on", "2026-10-15T25:00:00"), "Valore non valido.", "2026-10-15T25:00:00")
}
