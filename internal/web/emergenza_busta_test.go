package web

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/buste"
)

// La scansione, la ricerca e la riga legata a una busta dalla pagina dell'evento (slice 183, EME-08, EME-09, EME-10; D-172,
// D-173, D-179), come gli eventi mode, scan, pick e save di EmergencyLive dello standalone a go-baseline
// (emergency_live_test.exs: "the scan", "the pick from the list"). Tutti i dati sono inventati.

// bustaRegistro è una busta inventata con il codice QR, lo stato e il prezzo scritto dati.
func bustaRegistro(t *testing.T, p provaEmergenza, qr, stato string, prezzo any) int64 {
	t.Helper()
	id := bustaScheda(t, p.d, p.o, func(a *buste.Accettazione) {
		a.CodiceQR, a.GemelleConfermate, a.Descrizione, a.NomeCliente = qr, qr, "Anello", "Cliente Inventato"
	})
	eseguiSQL(t, p.d, `UPDATE buste SET stato = ?, prezzo_testo = ? WHERE id = ?`, stato, prezzo, id)
	return id
}

func statoBustaEme(t *testing.T, p provaEmergenza, id int64) string {
	t.Helper()
	var s string
	if err := p.d.Lettura.QueryRow(`SELECT stato FROM buste WHERE id = ?`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

var reLegame = regexp.MustCompile(`<input name="legame" type="hidden" value="([^"]+)">`)

// legameDi è il legame firmato del modulo della riga nella pagina ("" senza).
func legameDi(corpo string) string {
	if m := reLegame.FindStringSubmatch(corpo); m != nil {
		return m[1]
	}
	return ""
}

// scansiona manda il modulo della scansione con il codice e le scelte tenute.
func scansiona(b *browser, id, codice, aliquota, pagamento string) risposta {
	b.t.Helper()
	return b.vai("POST", "/emergenza/"+id+"/qr", url.Values{"_csrf_token": {b.token}, "qr": {codice},
		"entry[vat_rate_percent]": {aliquota}, "entry[payment_method]": {pagamento}}, nil)
}

// rigaLegata sono i campi del modulo della riga con il legame e la modalità.
func rigaLegata(descrizione, importo, aliquota, pagamento, cliente, legame, modo string) url.Values {
	v := rigaLibera(descrizione, importo, aliquota, pagamento, cliente)
	v["legame"], v["modo"] = []string{legame}, []string{modo}
	return v
}

// moduloLegatoAtteso è l'inizio del modulo della riga con la modalità, il legame e «🏷️ Busta».
func moduloLegatoAtteso(token, evento, modo, legame, numero string) string {
	return `<form id="emergency-entry-form" action="/emergenza/` + evento + `/righe" method="post" class="riquadro emergenza-modulo-riga" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + token + `">
<input name="modo" type="hidden" value="` + modo + `">
<input name="legame" type="hidden" value="` + legame + `">
<p id="emergency-entry-bag" class="forte">🏷️ Busta ` + numero + `</p>
`
}

// inventario: EME-08, EME-09
// Le modalità come link (D-179): «📷 QR rip.» disegna il pannello con il campo, «📷 Scansiona» e «Cerca», con l'aliquota e
// il pagamento scelti nei campi nascosti; «🔎 Ricerca» la tendina delle buste disponibili (con il prezzo o «?») e «Scegli»,
// o «Nessuna riparazione disponibile.»; una modalità sconosciuta è «✏ Libera». Il modulo della riga resta quello vuoto.
func TestEmergenzaModalita(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := dipendenteDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	qr := b.vai("GET", "/emergenza/"+id+"?modo=qr", nil, nil).corpo
	contiene(t, "qr", qr, `<a id="emergency-mode-qr" href="/emergenza/`+id+`?modo=qr" class="emergenza-modo emergenza-modo-attivo">📷 QR rip.</a>`,
		`<div id="emergency-panel-qr" class="riquadro"><p class="sotto">Scansiona il QR sulla busta: la riparazione viene marcata consegnata e i dati precompilati nel modulo qui sotto.</p>
<form id="emergency-qr-form" action="/emergenza/`+id+`/qr" method="post" class="emergenza-qr" data-tieni-scelte>
<input name="_csrf_token" type="hidden" value="`+b.token+`">
<input name="entry[vat_rate_percent]" type="hidden" value=""><input name="entry[payment_method]" type="hidden" value="">
<input id="emergency-qr-code" name="qr" type="text" autocomplete="off" placeholder="Scansiona o inserisci manualmente" class="emergenza-qr-codice">
<button id="emergency-qr-scan" type="button" data-target="emergency-qr-code" data-submit="emergency-qr-form" class="pulsante-contorno">📷 Scansiona</button>
<button type="submit" class="emergenza-pulsante">Cerca</button>
</form>
</div>
`+`<form id="emergency-entry-form" action="/emergenza/`+id+`/righe" method="post" class="riquadro emergenza-modulo-riga" data-invio-unico>
<input name="_csrf_token" type="hidden" value="`+b.token+`">
<input name="modo" type="hidden" value="qr">
<div class="fieldset">`)
	nonContiene(t, "qr", qr, `id="emergency-panel-libera"`, `id="emergency-qr-message"`, `name="legame"`)
	cerca := b.vai("GET", "/emergenza/"+id+"?modo=cerca", nil, nil).corpo
	contiene(t, "cerca vuota", cerca, `<select id="emergency-pick-repair" name="pick[repair_id]"><option value="">— scegli riparazione —</option></select>
<button id="emergency-pick-submit" type="submit" class="pulsante-contorno">Scegli</button>
</form>
<p id="emergency-pick-empty" class="sotto">Nessuna riparazione disponibile.</p>`, `<p class="sotto">Seleziona una riparazione pronta o consegnata non ancora registrata.</p>`,
		`<form id="emergency-pick-form" action="/emergenza/`+id+`/scegli" method="post" class="emergenza-scegli" data-tieni-scelte>`)
	a := bustaRegistro(t, p, "RIP-2026-0045", "pronta", "35,50")
	c := bustaRegistro(t, p, "RIP-2026-0046", "consegnata", nil)
	bustaRegistro(t, p, "RIP-2026-0047", "in_lavorazione", nil)
	cerca = b.vai("GET", "/emergenza/"+id+"?modo=cerca", nil, nil).corpo
	contiene(t, "cerca", cerca, `<option value="">— scegli riparazione —</option><option value="`+sid(c)+`">0046/26 — Cliente Inventato (? €)</option><option value="`+
		sid(a)+`">0045/26 — Cliente Inventato (35,50 €)</option></select>`)
	nonContiene(t, "cerca", cerca, `emergency-pick-empty`, `0047/26`)
	for _, m := range []string{"strano", "", "LIBERA"} {
		contiene(t, "modo "+m, b.vai("GET", "/emergenza/"+id+"?modo="+m, nil, nil).corpo, sezioneRigaAttesa(id))
	}
}

// inventario: EME-05, EME-08, EME-10, EME-22
// La scansione dalla pagina: il codice scritto come lo legge la home (« rip-2026-0045 »), la busta consegnata, il modulo
// precompilato (D-172: «Rip. 0045/26 — Anello», il prezzo scritto, il cliente) con l'aliquota e il pagamento tenuti,
// «🏷️ Busta 0045/26» e il legame. «➕ Registra riga» scrive la riga legata (busta_id, repair_id nell'audit) e torna in
// «✏ Libera» con il modulo vuoto; lo stesso legame una seconda volta: «Riparazione già in registro emergenza.» con il modulo
// pieno e il legame tenuto, niente scritto; una seconda scansione: il rifiuto nel pannello e il modulo vuoto.
func TestEmergenzaScansioneERigaLegata(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := dipendenteDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	busta := bustaRegistro(t, p, "RIP-2026-0045", "pronta", "35,50")
	r := scansiona(b, id, " rip-2026-0045 ", "10", "pos")
	if r.codice != http.StatusOK {
		t.Fatalf("scansione: %d %q", r.codice, r.location)
	}
	legame := legameDi(r.corpo)
	if legame == "" {
		t.Fatal("scansione: manca il legame")
	}
	contiene(t, "scansione", r.corpo, `class="emergenza-modo emergenza-modo-attivo">📷 QR rip.</a>`,
		`<input name="entry[vat_rate_percent]" type="hidden" value="10"><input name="entry[payment_method]" type="hidden" value="pos">`,
		strings.TrimSuffix(moduloLegatoAtteso(b.token, id, "qr", legame, "0045/26"), "\n")+
			strings.TrimPrefix(moduloRigaAtteso(b.token, id, "Rip. 0045/26 — Anello", "35,50", "10", "pos", "Cliente Inventato", nil),
				`<form id="emergency-entry-form" action="/emergenza/`+id+`/righe" method="post" class="riquadro emergenza-modulo-riga" data-invio-unico>
<input name="_csrf_token" type="hidden" value="`+b.token+`">`))
	nonContiene(t, "scansione", r.corpo, `id="emergency-qr-message"`, `class="flash flash-errore"`)
	if s := statoBustaEme(t, p, busta); s != "consegnata" {
		t.Errorf("stato dopo la scansione: %s", s)
	}
	if a := auditEmergenza(t, p); len(a) != 2 || a[1] != "banco@esempio.it emergency.qr_scan "+sid(busta)+` {"bag_number":"1/26"}` {
		t.Errorf("audit della scansione: %q", a)
	}
	campi := rigaLegata("Rip. 0045/26 — Anello", "35,50", "10", "pos", "Cliente Inventato", legame, "qr")
	r = mandaRiga(b, id, campi)
	if r.codice != http.StatusFound || r.location != "/emergenza/"+id {
		t.Fatalf("riga legata: %d %q", r.codice, r.location)
	}
	d := b.dopo(r).corpo
	contiene(t, "dopo la riga", d, flashInfoEme("Riga #1 registrata."), sezioneRigaAttesa(id)+moduloRigaAtteso(b.token, id, "", "", "", "", "", nil))
	rr := righeWeb(t, p)
	if len(rr) != 1 || rr[0].busta == nil || *rr[0].busta != busta || rr[0].lordo != 3550 || rr[0].aliquota != 10 || rr[0].pagamento != "pos" {
		t.Fatalf("riga: %+v", rr)
	}
	if a := auditEmergenza(t, p); !strings.Contains(a[len(a)-1], `"repair_id":`+sid(busta)) {
		t.Errorf("audit della riga: %q", a[len(a)-1])
	}
	r = mandaRiga(b, id, campi)
	if r.codice != http.StatusOK {
		t.Fatalf("doppio addebito: %d %q", r.codice, r.location)
	}
	contiene(t, "doppio addebito", r.corpo, flashErroreEme("Riparazione già in registro emergenza."), moduloLegatoAtteso(b.token, id, "qr", legame, "0045/26"),
		`value="Rip. 0045/26 — Anello"`, `id="emergency-panel-qr"`)
	if len(righeWeb(t, p)) != 1 {
		t.Error("doppio addebito scritto")
	}
	r = scansiona(b, id, "RIP-2026-0045", "22", "contanti")
	contiene(t, "seconda scansione", r.corpo, `<p id="emergency-qr-message" class="emergenza-qr-errore">⚠️ Riparazione già in registro emergenza.</p>`,
		moduloRigaAtteso(b.token, id, "", "", "", "", "", nil)[:200])
	nonContiene(t, "seconda scansione", r.corpo, `name="legame"`, `value="22" selected`)
}

// inventario: EME-08, EME-11
// I rifiuti della scansione nel pannello (scan_error/1): codice vuoto, codice di nessuno, più buste con lo stesso numero
// scritto (D-173 e D-186, nessuna toccata); senza il campo qr non fa niente (di nuovo alla modalità); evento chiuso: la pagina
// dell'evento con «L'evento è chiuso…», niente toccato; evento che non c'è: l'indice.
func TestEmergenzaScansioneRifiuti(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	g1 := bustaRegistro(t, p, "RIP-2026-0088", "pronta", nil)
	g2 := bustaRegistro(t, p, "RIP-2026-0088", "pronta", nil)
	g3 := bustaRegistro(t, p, "RIP-2025-0089", "pronta", nil)
	g4 := bustaRegistro(t, p, "RIP-2026-0089", "pronta", nil)
	for _, c := range []struct{ codice, messaggio string }{
		{"  ", "QR non fornito"}, {"QR-DI-NESSUNO", "Nessuna riparazione trovata per questo QR"},
		{" 0088 ", "Più buste corrispondono a «0088»: scrivi il numero con l'anno o usa il QR."},
		// D-186: una sola dell'anno in corso non basta senza l'anno scritto.
		{"89", "Più buste corrispondono a «89»: scrivi il numero con l'anno o usa il QR."},
	} {
		r := scansiona(b, id, c.codice, "", "")
		if r.codice != http.StatusOK {
			t.Errorf("%q: %d", c.codice, r.codice)
			continue
		}
		contiene(t, c.codice, r.corpo, `<p id="emergency-qr-message" class="emergenza-qr-errore">⚠️ `+strings.ReplaceAll(c.messaggio, "'", "&#39;")+`</p>`)
		nonContiene(t, c.codice, r.corpo, `name="legame"`)
	}
	for _, g := range []int64{g1, g2, g3, g4} {
		if s := statoBustaEme(t, p, g); s != "pronta" {
			t.Errorf("busta %d: %s", g, s)
		}
	}
	if r := b.vai("POST", "/emergenza/"+id+"/qr", url.Values{"_csrf_token": {b.token}}, nil); r.codice != http.StatusFound ||
		r.location != "/emergenza/"+id+"?modo=qr" {
		t.Errorf("senza qr: %d %q", r.codice, r.location)
	}
	if r := scansiona(b, "999", "RIP-2026-0088", "", ""); r.codice != http.StatusFound || r.location != "/emergenza" {
		t.Errorf("evento che non c'è: %d %q", r.codice, r.location)
	}
	b.vai("POST", "/emergenza/"+id+"/chiudi", url.Values{"_csrf_token": {b.token}}, nil)
	r := scansiona(b, id, "QR-DI-NESSUNO", "", "")
	if r.codice != http.StatusFound || r.location != "/emergenza/"+id {
		t.Fatalf("evento chiuso: %d %q", r.codice, r.location)
	}
	contiene(t, "evento chiuso", b.dopo(r).corpo, flashErroreEme("L'evento è chiuso: non accetta altre righe."))
	if a := auditEmergenza(t, p); len(a) != 2 {
		t.Errorf("audit dei rifiuti: %q", a)
	}
}

// inventario: EME-09
// La scelta dall'elenco (D-179): il server rilegge l'elenco e lega solo una busta che ci sta, con la precompilazione, le
// scelte tenute e la voce scelta nella tendina; lo stato della busta non cambia e nessuna riga d'audit. Una scelta che
// non sta nell'elenco (una busta in lavorazione, un id con lo zero davanti, uno che non c'è) non lega niente.
func TestEmergenzaScelta(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := dipendenteDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	busta := bustaRegistro(t, p, "RIP-2026-0045", "pronta", nil)
	eseguiSQL(t, p.d, `UPDATE buste SET prezzo_centesimi = 1250 WHERE id = ?`, busta)
	lavoro := bustaRegistro(t, p, "RIP-2026-0046", "in_lavorazione", nil)
	scegli := func(v string) risposta {
		return b.vai("POST", "/emergenza/"+id+"/scegli", url.Values{"_csrf_token": {b.token}, "pick[repair_id]": {v},
			"entry[vat_rate_percent]": {"4"}, "entry[payment_method]": {"bonifico"}}, nil)
	}
	r := scegli(sid(busta))
	legame := legameDi(r.corpo)
	if r.codice != http.StatusOK || legame == "" {
		t.Fatalf("scelta: %d %q", r.codice, legame)
	}
	contiene(t, "scelta", r.corpo, `<option value="`+sid(busta)+`" selected>0045/26 — Cliente Inventato (12.50 €)</option>`,
		moduloLegatoAtteso(b.token, id, "cerca", legame, "0045/26"), `value="Rip. 0045/26 — Anello"`, `value="12.50"`,
		`<option value="4" selected>4%</option>`, `<option value="bonifico" selected>Bonifico</option>`,
		`class="emergenza-modo emergenza-modo-attivo">🔎 Ricerca</a>`)
	if s := statoBustaEme(t, p, busta); s != "pronta" {
		t.Errorf("la scelta ha cambiato lo stato: %s", s)
	}
	if a := auditEmergenza(t, p); len(a) != 1 {
		t.Errorf("audit della scelta: %q", a)
	}
	for _, v := range []string{sid(lavoro), "0" + sid(busta), "999", ""} {
		r := scegli(v)
		if r.codice != http.StatusOK {
			t.Errorf("%q: %d", v, r.codice)
			continue
		}
		contiene(t, "scelta "+v, r.corpo, `id="emergency-panel-cerca"`, `<option value="4" selected>4%</option>`)
		nonContiene(t, "scelta "+v, r.corpo, `name="legame"`, "🏷️ Busta", ` selected>0045/26`)
	}
	if r := b.vai("POST", "/emergenza/"+id+"/scegli", url.Values{"_csrf_token": {b.token}}, nil); r.codice != http.StatusFound ||
		r.location != "/emergenza/"+id+"?modo=cerca" {
		t.Errorf("senza scelta: %d %q", r.codice, r.location)
	}
}

// manomesso è il legame con la busta cambiata e la firma di prima.
func manomesso(t *testing.T, legame, busta string) string {
	t.Helper()
	d64, m64, _ := strings.Cut(legame, ".")
	dati, err := base64.RawURLEncoding.DecodeString(d64)
	if err != nil {
		t.Fatal(err)
	}
	parti := strings.SplitN(string(dati), "|", 5)
	parti[1] = busta
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parti, "|"))) + "." + m64
}

// inventario: EME-08, EME-10
// Il legame firmato (scelta tecnica 2 del piano): manomesso (un'altra busta con la firma di prima), inventato, di un altro
// utente o scaduto (più di un'ora) → la riga non si scrive e la pagina dice «Riga non registrata.» con il modulo pieno,
// senza legame; un legame vuoto è una riga libera. Con il legame buono la riga si scrive.
func TestEmergenzaLegameManomesso(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	apriEmergenza(tit, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	busta := bustaRegistro(t, p, "RIP-2026-0045", "pronta", "35,50")
	altra := bustaRegistro(t, p, "RIP-2026-0046", "pronta", "20")
	legame := legameDi(scansiona(tit, id, "RIP-2026-0045", "", "").corpo)
	for _, c := range []struct {
		nome   string
		b      *browser
		legame string
	}{
		{"manomesso", tit, manomesso(t, legame, sid(altra))},
		{"inventato", tit, "abc.def"},
		{"senza firma", tit, strings.Split(legame, ".")[0]},
		{"di un altro utente", dip, legame},
	} {
		r := mandaRiga(c.b, id, rigaLegata("Rip. 0045/26 — Anello", "35,50", "10", "pos", "Cliente Prova", c.legame, "qr"))
		if r.codice != http.StatusOK {
			t.Errorf("%s: %d %q", c.nome, r.codice, r.location)
			continue
		}
		// Il modulo svuotato come per la scelta forgiata: restano solo aliquota e pagamento.
		contiene(t, c.nome, r.corpo, flashErroreEme("Riga non registrata."), `id="emergency-panel-qr"`,
			`<option value="10" selected>10%</option>`, `<option value="pos" selected>POS</option>`)
		nonContiene(t, c.nome, r.corpo, `name="legame"`, "🏷️ Busta", "Rip. 0045/26", `value="35,50"`, "Cliente Prova")
	}
	if rr := righeWeb(t, p); len(rr) != 0 {
		t.Fatalf("scritto con un legame cattivo: %+v", rr)
	}
	p.o.Imposta(p.o.Adesso().Add(time.Hour + time.Second))
	r := mandaRiga(tit, id, rigaLegata("Rip. 0045/26 — Anello", "35,50", "22", "contanti", "", legame, "qr"))
	contiene(t, "scaduto", r.corpo, flashErroreEme("Riga non registrata."))
	if rr := righeWeb(t, p); len(rr) != 0 {
		t.Fatalf("scritto con il legame scaduto: %+v", rr)
	}
	r = mandaRiga(tit, id, rigaLegata("Vendita libera", "5", "22", "contanti", "", "", "libera"))
	if rr := righeWeb(t, p); r.codice != http.StatusFound || len(rr) != 1 || rr[0].busta != nil {
		t.Fatalf("legame vuoto: %d %+v", r.codice, rr)
	}
	legame = legameDi(scansiona(tit, id, "RIP-2026-0046", "", "").corpo)
	r = mandaRiga(tit, id, rigaLegata("Rip. 0046/26 — Anello", "20", "22", "contanti", "", legame, "qr"))
	if rr := righeWeb(t, p); r.codice != http.StatusFound || len(rr) != 2 || rr[1].busta == nil || *rr[1].busta != altra {
		t.Fatalf("legame buono: %d %+v", r.codice, rr)
	}
	_ = busta
}

// inventario: EME-08
// Un legame cattivo si guarda prima dei campi (revisione della 183): con un importo non valido la risposta è lo stesso
// «Riga non registrata.» col modulo svuotato (niente «Importo non valido.»), e rimandare il modulo così com'è non scrive
// una riga libera «Rip. …».
func TestEmergenzaLegameCattivoPrimaDeiCampi(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	tit := titolareDentro(t, p.h)
	apriEmergenza(tit, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	bustaRegistro(t, p, "RIP-2026-0045", "pronta", "35,50")
	altra := bustaRegistro(t, p, "RIP-2026-0046", "pronta", "20")
	legame := legameDi(scansiona(tit, id, "RIP-2026-0045", "", "").corpo)
	r := mandaRiga(tit, id, rigaLegata("Rip. 0045/26 — Anello", "12,345", "4", "bonifico", "", manomesso(t, legame, sid(altra)), "qr"))
	if r.codice != http.StatusOK {
		t.Fatalf("legame cattivo e importo non valido: %d %q", r.codice, r.location)
	}
	contiene(t, "legame cattivo", r.corpo, flashErroreEme("Riga non registrata."), `<option value="4" selected>4%</option>`,
		`<option value="bonifico" selected>Bonifico</option>`)
	nonContiene(t, "legame cattivo", r.corpo, "Importo non valido.", "Rip. 0045/26", `value="12,345"`, `name="legame"`, "🏷️ Busta")
	// Il modulo rimandato com'è stato disegnato: vuoto, senza legame.
	r = mandaRiga(tit, id, rigaLegata("", "", "4", "bonifico", "", "", "qr"))
	if r.codice != http.StatusOK {
		t.Fatalf("modulo rimandato: %d %q", r.codice, r.location)
	}
	if rr := righeWeb(t, p); len(rr) != 0 {
		t.Fatalf("righe dopo un legame cattivo: %+v", rr)
	}
}

// inventario: EME-08
// Un legame buono con un errore di campo («400/500», poi l'importo vuoto) resta nel modulo con «🏷️ Busta»; corretto
// l'importo, la riga si scrive legata alla busta.
func TestEmergenzaLegameBuonoConErroreDiCampo(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	tit := titolareDentro(t, p.h)
	apriEmergenza(tit, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	busta := bustaRegistro(t, p, "RIP-2026-0045", "pronta", "400/500")
	legame := legameDi(scansiona(tit, id, "RIP-2026-0045", "", "").corpo)
	if legame == "" {
		t.Fatal("scansione senza legame")
	}
	for _, importo := range []string{"400/500", ""} {
		r := mandaRiga(tit, id, rigaLegata("Rip. 0045/26 — Anello", importo, "22", "contanti", "", legame, "qr"))
		if r.codice != http.StatusOK {
			t.Fatalf("%q: %d %q", importo, r.codice, r.location)
		}
		contiene(t, importo, r.corpo, "🏷️ Busta 0045/26", `value="Rip. 0045/26 — Anello"`)
		nonContiene(t, importo, r.corpo, "Riga non registrata.")
		if legameDi(r.corpo) != legame {
			t.Errorf("%q: legame cambiato o perso", importo)
		}
	}
	r := mandaRiga(tit, id, rigaLegata("Rip. 0045/26 — Anello", "450", "22", "contanti", "", legame, "qr"))
	if rr := righeWeb(t, p); r.codice != http.StatusFound || len(rr) != 1 || rr[0].busta == nil || *rr[0].busta != busta {
		t.Fatalf("riga legata dopo l'errore: %d %+v", r.codice, rr)
	}
}

// inventario: EME-08
// Il legame vale solo per l'evento per cui è firmato: chiuso il primo e aperto un secondo evento, il legame del primo non
// lega la busta nel secondo (la riga non si scrive).
func TestEmergenzaLegameDiUnAltroEvento(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Primo"}})
	primo := sid(eventiWeb(t, p)[0].id)
	bustaRegistro(t, p, "RIP-2026-0045", "pronta", "35,50")
	legame := legameDi(scansiona(b, primo, "RIP-2026-0045", "", "").corpo)
	b.vai("POST", "/emergenza/"+primo+"/chiudi", url.Values{"_csrf_token": {b.token}}, nil)
	apriEmergenza(b, url.Values{"event[reason]": {"Secondo"}})
	secondo := sid(eventiWeb(t, p)[1].id)
	r := mandaRiga(b, secondo, rigaLegata("Rip. 0045/26 — Anello", "35,50", "22", "contanti", "", legame, "qr"))
	contiene(t, "altro evento", r.corpo, flashErroreEme("Riga non registrata."))
	if rr := righeWeb(t, p); len(rr) != 0 {
		t.Fatalf("scritto nell'altro evento: %+v", rr)
	}
}

// inventario: EME-08
// legameBusta da solo: la firma letta torna busta e numero; evento, utente, scadenza (esclusa) e chiave diversi no.
func TestLegameBusta(t *testing.T) {
	l := legameBusta{chiave: []byte("sottochiave-legame-di-prova-lunga-32-byte")}
	adesso := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	tok := l.firma(3, 7, 2, "0045/26 | x", adesso.Add(time.Hour))
	if b, n, ok := l.leggi(tok, 3, 2, adesso); !ok || b != 7 || n != "0045/26 | x" {
		t.Errorf("buono: %d %q %v", b, n, ok)
	}
	for _, c := range []struct {
		nome           string
		l              legameBusta
		evento, utente int64
		quando         time.Time
	}{
		{"evento", l, 4, 2, adesso}, {"utente", l, 3, 1, adesso}, {"scaduto", l, 3, 2, adesso.Add(time.Hour)},
		{"chiave", legameBusta{chiave: []byte("un'altra-sottochiave-del-legame-32-byte")}, 3, 2, adesso}, {"senza chiave", legameBusta{}, 3, 2, adesso},
	} {
		if _, _, ok := c.l.leggi(tok, c.evento, c.utente, c.quando); ok {
			t.Errorf("%s: accettato", c.nome)
		}
	}
	// Senza chiave (la sottochiave mancante) nemmeno un legame firmato senza chiave vale.
	if _, _, ok := (legameBusta{}).leggi(legameBusta{}.firma(3, 7, 2, "0045/26", adesso.Add(time.Hour)), 3, 2, adesso); ok {
		t.Error("legame senza chiave accettato")
	}
}
