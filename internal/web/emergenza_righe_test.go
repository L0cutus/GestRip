package web

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/uscita"
)

// La riga libera dalla pagina dell'evento (slice 182, EME-05, EME-07, EME-11, EME-22 in parte), come gli eventi entry e
// save di EmergencyLive dello standalone a go-baseline (emergency_live_test.exs: "the free line"). Tutti i dati sono
// inventati.

// mandaRiga apre la pagina dell'evento e manda il modulo «➕ Aggiungi riga» con i campi dati.
func mandaRiga(b *browser, id string, campi url.Values) risposta {
	b.t.Helper()
	b.vai("GET", "/emergenza/"+id, nil, nil)
	f := url.Values{"_csrf_token": {b.token}}
	for k, v := range campi {
		f[k] = v
	}
	return b.vai("POST", "/emergenza/"+id+"/righe", f, nil)
}

// rigaLibera sono i campi di una riga libera.
func rigaLibera(descrizione, importo, aliquota, pagamento, cliente string) url.Values {
	return url.Values{"entry[description]": {descrizione}, "entry[gross_euros]": {importo}, "entry[vat_rate_percent]": {aliquota},
		"entry[payment_method]": {pagamento}, "entry[customer_name]": {cliente}}
}

type rigaWeb struct {
	evento, anno, numero, lordo, imponibile, iva int64
	aliquota                                     int
	descrizione, pagamento                       string
	cliente, attore                              *string
	busta                                        *int64
}

func righeWeb(t *testing.T, p provaEmergenza) []rigaWeb {
	t.Helper()
	rr, err := p.d.Lettura.Query(`SELECT evento_emergenza_id, anno_documento, numero, lordo_centesimi, imponibile_centesimi,
		iva_centesimi, aliquota_iva, descrizione, pagamento, nome_cliente, attore, busta_id FROM righe_emergenza ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var out []rigaWeb
	for rr.Next() {
		var x rigaWeb
		if err := rr.Scan(&x.evento, &x.anno, &x.numero, &x.lordo, &x.imponibile, &x.iva, &x.aliquota, &x.descrizione,
			&x.pagamento, &x.cliente, &x.attore, &x.busta); err != nil {
			t.Fatal(err)
		}
		out = append(out, x)
	}
	return out
}

// opzioniAttese sono le opzioni di una tendina, scelta quella con il valore dato.
func opzioniAttese(scelta string, coppie ...string) string {
	var s strings.Builder
	for i := 0; i < len(coppie); i += 2 {
		s.WriteString(`<option value="` + coppie[i] + `"`)
		if coppie[i] == scelta {
			s.WriteString(" selected")
		}
		s.WriteString(">" + coppie[i+1] + "</option>")
	}
	return s.String()
}

// moduloRigaAtteso è il modulo «➕ Aggiungi riga» con i valori (già scappati) e gli errori dei campi (chiave del campo).
func moduloRigaAtteso(token, evento, descrizione, importo, aliquota, pagamento, cliente string, errori map[string]string) string {
	errore := func(c string) string {
		if e, ok := errori[c]; ok {
			return `<p class="field-error">` + html.EscapeString(e) + "</p>\n"
		}
		return ""
	}
	return `<form id="emergency-entry-form" action="/emergenza/` + evento + `/righe" method="post" class="riquadro emergenza-modulo-riga" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + token + `">
<div class="fieldset">
<label for="entry_description"><span class="label">Descrizione *</span>
<input type="text" id="entry_description" name="entry[description]" value="` + descrizione + `"></label>
` + errore("description") + `</div>
<div class="fieldset">
<label for="entry_gross_euros"><span class="label">Importo lordo € *</span>
<input type="text" id="entry_gross_euros" name="entry[gross_euros]" inputmode="decimal" value="` + importo + `"></label>
` + errore("gross_euros") + `</div>
<div class="fieldset">
<label for="entry_vat_rate_percent"><span class="label">IVA %</span>
<select id="entry_vat_rate_percent" name="entry[vat_rate_percent]">` + opzioniAttese(aliquota, "22", "22%", "10", "10%", "4", "4%", "0", "0% / Esente") + `</select></label>
` + errore("vat_rate_percent") + `</div>
<div class="fieldset">
<label for="entry_payment_method"><span class="label">Pagamento</span>
<select id="entry_payment_method" name="entry[payment_method]">` + opzioniAttese(pagamento, "contanti", "Contanti", "pos", "POS", "bonifico", "Bonifico", "non_riscosso", "Non riscosso") + `</select></label>
` + errore("payment_method") + `</div>
<div class="fieldset">
<label for="entry_customer_name"><span class="label">Cliente (opz.)</span>
<input type="text" id="entry_customer_name" name="entry[customer_name]" value="` + cliente + `"></label>
` + errore("customer_name") + `</div>
<button type="submit" class="emergenza-pulsante emergenza-registra-pulsante">➕ Registra riga</button>
</form>
`
}

// sezioneRigaAttesa è l'inizio della sezione «➕ Aggiungi riga» con la sola modalità «✏ Libera» e il suo pannello.
func sezioneRigaAttesa(evento string) string {
	return `<section id="emergency-add" class="emergenza-aggiungi">
<h2>➕ Aggiungi riga</h2>
<div class="emergenza-modi"><a id="emergency-mode-libera" href="/emergenza/` + evento + `?modo=libera" class="emergenza-modo emergenza-modo-attivo">✏ Libera</a></div>
<div id="emergency-panel-libera" class="riquadro"><p class="sotto">Vendita generica, non legata a una riparazione.</p></div>
`
}

// inventario: EME-04, EME-05, EME-07, EME-22
// Il titolare e il dipendente scrivono righe libere: la pagina con la sezione «➕ Aggiungi riga» (la sola «✏ Libera») e il
// modulo vuoto; l'importo con la virgola e con il punto; «Riga #N registrata.» con il redirect alla pagina dell'evento,
// la riga, il conteggio e il totale; il modulo di nuovo vuoto; emergency.entry_create senza il cliente.
func TestRigaEmergenzaLibera(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	// Prima un evento chiuso con due righe del 2025: evento (2), riga (3) e numero (1) sono tre valori diversi.
	vecchio := p.evento(t, "2025-12-30T08:30:00.000000Z", "2025-12-30T18:00:00.000000Z", "Guasto vecchio", nil)
	eseguiSQL(t, p.d, `INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione, lordo_centesimi,
		aliquota_iva, imponibile_centesimi, iva_centesimi, pagamento, creato_il) VALUES (?, 2025, ?, 'Anno scorso', 100, 22, 82, 18,
		'contanti', '2025-12-30T09:00:00.000000Z')`, vecchio, 900)
	eseguiSQL(t, p.d, `INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione, lordo_centesimi,
		aliquota_iva, imponibile_centesimi, iva_centesimi, pagamento, creato_il) VALUES (?, 2025, ?, 'Anno scorso', 100, 22, 82, 18,
		'contanti', '2025-12-30T09:00:00.000000Z')`, vecchio, 901)
	apriEmergenza(tit, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[1].id)
	if id != "2" {
		t.Fatalf("evento: %s", id)
	}
	pagina := tit.vai("GET", "/emergenza/"+id, nil, nil).corpo
	contiene(t, "pagina", pagina, sezioneRigaAttesa(id)+moduloRigaAtteso(tit.token, id, "", "", "", "", "", nil))
	nonContiene(t, "pagina", pagina, `id="emergency-mode-qr"`, `id="emergency-mode-cerca"`)
	r := mandaRiga(tit, id, rigaLibera("  Cinturino <inventato>  ", "12,20", "22", "contanti", " Cliente Inventato "))
	if r.codice != http.StatusFound || r.location != "/emergenza/"+id {
		t.Fatalf("prima riga: %d %q", r.codice, r.location)
	}
	d := tit.dopo(r).corpo
	contiene(t, "dopo la prima", d, flashInfoEme("Riga #1 registrata."), `<span id="emergency-entry-3-number" class="forte">#1</span>`,
		`<span id="emergency-entry-3-amount" class="emergenza-importo">12,20 €</span>`,
		`<p id="emergency-entry-3-description">Cinturino &lt;inventato&gt;</p>`, `👤 Cliente Inventato`,
		`<strong id="emergency-count">1 righe</strong>`, `<strong id="emergency-total">Totale: 12,20 €</strong>`,
		moduloRigaAtteso(tit.token, id, "", "", "", "", "", nil))
	nonContiene(t, "dopo la prima", d, `id="emergency-entries-empty"`)
	r = mandaRiga(dip, id, rigaLibera("Batteria", "7.5", "4", "pos", ""))
	contiene(t, "dopo la seconda", dip.dopo(r).corpo, flashInfoEme("Riga #2 registrata."), `<strong id="emergency-count">2 righe</strong>`,
		`<strong id="emergency-total">Totale: 19,70 €</strong>`, `<span id="emergency-entry-4-vat">IVA 4% · 0,29 €</span>`,
		`<span id="emergency-entry-4-payment">💶 POS</span>`)
	rr := righeWeb(t, p)[2:]
	if len(rr) != 2 || rr[0].numero != 1 || rr[0].lordo != 1220 || rr[0].imponibile != 1000 || rr[0].iva != 220 ||
		*rr[0].cliente != "Cliente Inventato" || *rr[0].attore != "titolare@esempio.it" || rr[1].numero != 2 || rr[1].lordo != 750 ||
		rr[1].cliente != nil || *rr[1].attore != "banco@esempio.it" || rr[1].anno != 2026 {
		t.Errorf("righe: %+v", rr)
	}
	a := auditEmergenza(t, p)
	if len(a) != 3 || a[1] != "titolare@esempio.it emergency.entry_create 3 "+
		`{"document_year":2026,"emergency_event_id":2,"gross_cents":1220,"number":1,"payment_method":"contanti","repair_id":null,"vat_rate_percent":22}` {
		t.Errorf("audit: %q", a)
	}
	if strings.Contains(strings.Join(a, "\n"), "Cliente") {
		t.Errorf("audit con il cliente: %q", a)
	}
}

// inventario: EME-05
// I rifiuti dei campi: la pagina dell'evento ridisegnata (200) con i valori mandati e l'errore sotto ogni campo, niente
// scritto. Aliquota 7 e pagamento «carta» forgiati: «Valore non ammesso.» (la tendina senza nessuna scelta, come
// options_for_select). Lo zero: l'errore dello standalone è sul campo dei centesimi, che il modulo non mostra: il modulo
// torna con i valori e nessun errore visibile. I soli centesimi (gross_cents): «Importo obbligatorio.» (scelta tecnica 11).
func TestRigaEmergenzaRifiuti(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := dipendenteDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	for _, c := range []struct {
		nome                                     string
		campi                                    url.Values
		descr, importo, aliquota, pagam, cliente string
		errori                                   map[string]string
	}{
		{"vuota", rigaLibera("   ", "", "22", "contanti", ""), "   ", "", "22", "contanti", "",
			map[string]string{"description": "Campo obbligatorio.", "gross_euros": "Importo obbligatorio."}},
		{"importo", rigaLibera("Anello <x>", "12,345", "10", "pos", "C"), "Anello &lt;x&gt;", "12,345", "10", "pos", "C",
			map[string]string{"gross_euros": "Importo non valido."}},
		{"forgiati", rigaLibera("Anello", "5", "7", "carta", ""), "Anello", "5", "7", "carta", "",
			map[string]string{"vat_rate_percent": "Valore non ammesso.", "payment_method": "Valore non ammesso."}},
		{"zero", rigaLibera("Anello", "0", "22", "bonifico", ""), "Anello", "0", "22", "bonifico", "", nil},
		{"centesimi", url.Values{"entry[description]": {"Anello"}, "entry[gross_cents]": {"500"}}, "Anello", "", "", "", "",
			map[string]string{"gross_euros": "Importo obbligatorio."}},
	} {
		r := mandaRiga(b, id, c.campi)
		if r.codice != http.StatusOK {
			t.Errorf("%s: %d %q", c.nome, r.codice, r.location)
			continue
		}
		contiene(t, c.nome, r.corpo, moduloRigaAtteso(b.token, id, c.descr, c.importo, c.aliquota, c.pagam, c.cliente, c.errori),
			`<h1>🚨 Evento #`+id+`</h1>`)
		nonContiene(t, c.nome, r.corpo, `class="flash`)
		if c.errori == nil {
			nonContiene(t, c.nome, r.corpo, `class="field-error"`)
		}
	}
	if rr := righeWeb(t, p); len(rr) != 0 || len(auditEmergenza(t, p)) != 1 {
		t.Errorf("scritto: %+v", rr)
	}
}

// inventario: EME-05
// Busta, numero, anno, evento, autore, imponibile e IVA non vengono mai dal modulo: un busta_id (anche entry[repair_id]) e
// gli altri campi forgiati si ignorano; i centesimi mandati accanto all'importo scritto non contano.
func TestRigaEmergenzaCampiForgiati(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	busta, _ := p.bustaFirmata(t)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	f := rigaLibera("Cinturino", "12.20", "22", "contanti", "")
	for k, v := range map[string]string{"busta_id": sid(busta), "entry[repair_id]": sid(busta), "entry[busta_id]": sid(busta),
		"entry[number]": "77", "entry[document_year]": "1999", "entry[gross_cents]": "1", "entry[taxable_cents]": "1",
		"entry[vat_cents]": "1", "entry[actor]": "qualcun-altro", "entry[emergency_event_id]": "999", "entry[charge_round]": "5"} {
		f[k] = []string{v}
	}
	r := mandaRiga(b, id, f)
	if r.codice != http.StatusFound {
		t.Fatalf("forgiata: %d", r.codice)
	}
	rr := righeWeb(t, p)
	if len(rr) != 1 || rr[0].busta != nil || rr[0].numero != 1 || rr[0].anno != 2026 || sid(rr[0].evento) != id || rr[0].lordo != 1220 ||
		rr[0].imponibile != 1000 || rr[0].iva != 220 || *rr[0].attore != "titolare@esempio.it" {
		t.Errorf("riga: %+v", rr)
	}
	var giro int
	if err := p.d.Lettura.QueryRow(`SELECT giro_addebito FROM righe_emergenza`).Scan(&giro); err != nil || giro != 0 {
		t.Errorf("giro: %d %v", giro, err)
	}
}

// inventario: EME-11
// Evento chiuso: la pagina dell'evento con «L'evento è chiuso: non accetta altre righe.» e senza modulo; evento che non
// c'è o id che non è un intero positivo: l'indice con «Evento d'emergenza non trovato.». Niente scritto, nessun numero
// consumato. Un modulo sbagliato su un evento chiuso: lo stesso messaggio, perché il modulo non c'è più. Un modulo senza
// campi entry[…] non fa niente (save senza entry); senza CSRF niente.
func TestRigaEmergenzaEventoChiusoOInesistente(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	b.vai("GET", "/emergenza/"+id, nil, nil)
	vecchio := b.token
	chiudiEmergenza(b, id)
	riga := rigaLibera("Tardiva", "5", "22", "contanti", "")
	riga.Set("_csrf_token", vecchio)
	r := b.vai("POST", "/emergenza/"+id+"/righe", riga, nil)
	if r.codice != http.StatusFound || r.location != "/emergenza/"+id {
		t.Fatalf("chiuso: %d %q", r.codice, r.location)
	}
	d := b.dopo(r).corpo
	contiene(t, "chiuso", d, flashErroreEme("L'evento è chiuso: non accetta altre righe."))
	nonContiene(t, "chiuso", d, `id="emergency-entry-form"`, `id="emergency-add"`)
	sbagliata := rigaLibera("", "", "22", "contanti", "")
	sbagliata.Set("_csrf_token", b.token)
	r = b.vai("POST", "/emergenza/"+id+"/righe", sbagliata, nil)
	if r.codice != http.StatusOK {
		t.Fatalf("sbagliata su chiuso: %d", r.codice)
	}
	contiene(t, "sbagliata su chiuso", r.corpo, flashErroreEme("L'evento è chiuso: non accetta altre righe."))
	nonContiene(t, "sbagliata su chiuso", r.corpo, `id="emergency-entry-form"`)
	for _, x := range []string{"9999", "abc", "0", "-1", "99999999999999999999"} {
		b.vai("GET", "/emergenza", nil, nil)
		f := rigaLibera("Persa", "5", "22", "contanti", "")
		f.Set("_csrf_token", b.token)
		r := b.vai("POST", "/emergenza/"+x+"/righe", f, nil)
		if r.codice != http.StatusFound || r.location != "/emergenza" {
			t.Errorf("%s: %d %q", x, r.codice, r.location)
			continue
		}
		contiene(t, x, b.dopo(r).corpo, flashErroreEme("Evento d'emergenza non trovato."))
	}
	if rr := righeWeb(t, p); len(rr) != 0 {
		t.Fatalf("scritto: %+v", rr)
	}
	apriEmergenza(b, url.Values{"event[reason]": {"Di nuovo"}})
	nuovo := sid(eventiWeb(t, p)[1].id)
	r = mandaRiga(b, nuovo, url.Values{"descrizione": {"senza mappa"}})
	if r.codice != http.StatusFound || r.location != "/emergenza/"+nuovo || len(righeWeb(t, p)) != 0 {
		t.Errorf("senza mappa: %d %q", r.codice, r.location)
	}
	nonContiene(t, "senza mappa", b.dopo(r).corpo, `class="flash`)
	if r := b.vai("POST", "/emergenza/"+nuovo+"/righe", rigaLibera("Senza CSRF", "5", "22", "contanti", ""), nil); r.codice != http.StatusForbidden {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	r = mandaRiga(b, nuovo, rigaLibera("Buona", "5", "22", "contanti", ""))
	if rr := righeWeb(t, p); len(rr) != 1 || rr[0].numero != 1 || !strings.Contains(b.dopo(r).corpo, flashInfoEme("Riga #1 registrata.")) {
		t.Errorf("dopo i rifiuti: %+v", rr)
	}
}

// inventario: EME-05
// Un errore della scrittura (qui un trigger di prova): «Riga non registrata.» sulla pagina dell'evento, con il modulo
// ancora pieno; niente scritto.
func TestRigaEmergenzaNonRegistrata(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	eseguiSQL(t, p.d, `CREATE TRIGGER prova_riga BEFORE INSERT ON righe_emergenza BEGIN SELECT RAISE(ABORT, 'riga inventata rifiutata'); END`)
	r := mandaRiga(b, id, rigaLibera("Cinturino", "12,20", "10", "pos", "Cliente"))
	if r.codice != http.StatusOK {
		t.Fatalf("rifiutata: %d %q", r.codice, r.location)
	}
	contiene(t, "rifiutata", r.corpo, flashErroreEme("Riga non registrata."),
		moduloRigaAtteso(b.token, id, "Cinturino", "12,20", "10", "pos", "Cliente", nil))
	if len(righeWeb(t, p)) != 0 || len(auditEmergenza(t, p)) != 1 {
		t.Error("scritto qualcosa")
	}
}

// inventario: EME-08, EME-09
// «📷 QR rip.» e «🔎 Ricerca» compaiono, prima di «✏ Libera» e nell'ordine dello standalone, solo quando la slice 183
// registra le loro rotte (patternQREmergenza, patternScegliEmergenza), come i link dei documenti.
func TestRigaEmergenzaModalitaConLeRotte(t *testing.T) {
	p := facciaConEmergenza(t, func(f *facciaWeb, mux *http.ServeMux) {
		for _, x := range []string{patternQREmergenza, patternScegliEmergenza} {
			f.rotta(mux, x, personale, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		}
	})
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	contiene(t, "modalità", b.vai("GET", "/emergenza/"+id, nil, nil).corpo, `<div class="emergenza-modi"><a id="emergency-mode-qr" href="/emergenza/`+id+
		`?modo=qr" class="emergenza-modo">📷 QR rip.</a><a id="emergency-mode-cerca" href="/emergenza/`+id+
		`?modo=cerca" class="emergenza-modo">🔎 Ricerca</a><a id="emergency-mode-libera" href="/emergenza/`+id+
		`?modo=libera" class="emergenza-modo emergenza-modo-attivo">✏ Libera</a></div>`)
}

// postaInPanicoWeb va in panico all'accodamento.
type postaInPanicoWeb struct{}

func (postaInPanicoWeb) Accoda(context.Context, uscita.Destinazione, uscita.Contenuto, audit.Contesto) (int64, error) {
	panic("coda inventata in panico")
}

// inventario: EME-02
// La coda va in panico mentre avvisa il titolare dell'apertura del dipendente: l'evento resta aperto e la pagina
// dell'evento si mostra (nessun 500).
func TestApriEmergenzaCodaInPanico(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	p.reg.ConPosta(postaInPanicoWeb{})
	b := dipendenteDentro(t, p.h)
	r := apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	ee := eventiWeb(t, p)
	if len(ee) != 1 || r.codice != http.StatusFound || r.location != "/emergenza/"+sid(ee[0].id) || ee[0].chiuso != nil {
		t.Fatalf("apertura: %d %q %+v", r.codice, r.location, ee)
	}
	d := b.dopo(r)
	if d.codice != http.StatusOK {
		t.Fatalf("pagina: %d", d.codice)
	}
	contiene(t, "pagina", d.corpo, flashInfoEme("Evento d'emergenza aperto."), bannerAtteso+sid(ee[0].id))
}

// inventario: EME-22
// Se la riga d'audit della riga non si scrive (qui un trigger di prova) non si scrive niente e la pagina è l'errore (500),
// come lo standalone che solleva nella transazione.
func TestRigaEmergenzaSenzaAudit(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	eseguiSQL(t, p.d, `CREATE TRIGGER prova_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'emergency.entry_create'
		BEGIN SELECT RAISE(ABORT, 'audit inventato rifiutato'); END`)
	r := mandaRiga(b, id, rigaLibera("Cinturino", "12,20", "22", "contanti", ""))
	if r.codice != http.StatusInternalServerError {
		t.Fatalf("senza audit: %d %q", r.codice, r.location)
	}
	if len(righeWeb(t, p)) != 0 || len(auditEmergenza(t, p)) != 1 {
		t.Error("scritto senza audit")
	}
}

// inventario: EME-05
// Le chiavi del modulo come Plug: una chiave mandata due volte vale l'ultima; un modulo con il solo entry[gross_euros] è
// la mappa entry (qualunque campo entry[…]) e dà l'errore della descrizione, non il redirect di un modulo senza mappa.
func TestRigaEmergenzaChiaviDelModulo(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	f := rigaLibera("Prima", "5", "22", "contanti", "")
	f["entry[description]"] = []string{"Prima", "Ultima"}
	if r := mandaRiga(b, id, f); r.codice != http.StatusFound {
		t.Fatalf("chiave doppia: %d", r.codice)
	}
	if rr := righeWeb(t, p); len(rr) != 1 || rr[0].descrizione != "Ultima" {
		t.Errorf("chiave doppia: %+v", rr)
	}
	r := mandaRiga(b, id, url.Values{"entry[gross_euros]": {"5"}})
	if r.codice != http.StatusOK {
		t.Fatalf("solo l'importo: %d %q", r.codice, r.location)
	}
	contiene(t, "solo l'importo", r.corpo, moduloRigaAtteso(b.token, id, "", "5", "", "", "",
		map[string]string{"description": "Campo obbligatorio."}))
	if len(righeWeb(t, p)) != 1 {
		t.Error("scritto senza descrizione")
	}
}
