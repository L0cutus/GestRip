package main

import (
	"github.com/L0cutus/gestrip/internal/pdf"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
)

func TestLeggiScenario(t *testing.T) {
	s, err := leggiScenario("healthz.json", strings.NewReader(`{
		"nome": "healthz",
		"inventario": ["ADM-20"],
		"passi": [{"metodo": "GET", "percorso": "/healthz?ignored=x",
		           "confronta": ["codice", "corpo", "intestazione:content-type", "intestazione:set-cookie"]}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Nome != "healthz" || len(s.Passi) != 1 || s.Passi[0].Percorso != "/healthz?ignored=x" {
		t.Errorf("scenario = %+v", s)
	}
}

func TestLeggiScenarioRifiuta(t *testing.T) {
	casi := map[string]string{
		"campo ignoto":       `{"nome":"x","passi":[{"metodo":"GET","percorso":"/","confronta":["colore"]}]}`,
		"senza passi":        `{"nome":"x","passi":[]}`,
		"percorso assoluto":  `{"nome":"x","passi":[{"metodo":"GET","percorso":"https://altro/","confronta":["codice"]}]}`,
		"chiave sconosciuta": `{"nome":"x","pasi":[]}`,
		"inventario errato":  `{"nome":"x","inventario":["adm20"],"passi":[{"metodo":"GET","percorso":"/","confronta":["codice"]}]}`,
		// Il client Go le ignora o le riscrive: lo scenario sarebbe verde senza provare niente.
		"intestazione Host":       `{"nome":"x","passi":[{"metodo":"GET","percorso":"/","intestazioni":{"host":"a"},"confronta":["codice"]}]}`,
		"intestazione lunghezza":  `{"nome":"x","passi":[{"metodo":"GET","percorso":"/","intestazioni":{"Content-Length":"1"},"confronta":["codice"]}]}`,
		"intestazione Connection": `{"nome":"x","passi":[{"metodo":"GET","percorso":"/","intestazioni":{"Connection":"close"},"confronta":["codice"]}]}`,
		"intestazione Transfer":   `{"nome":"x","passi":[{"metodo":"GET","percorso":"/","intestazioni":{"Transfer-Encoding":"chunked"},"confronta":["codice"]}]}`,
		"due corpi":               `{"nome":"x","passi":[{"metodo":"POST","percorso":"/","corpo":"a=b","corpo_base64":"AA==","confronta":["codice"]}]}`,
		"base64 rotto":            `{"nome":"x","passi":[{"metodo":"POST","percorso":"/","corpo_base64":"A=A=","confronta":["codice"]}]}`,
		"base64 senza =":          `{"nome":"x","passi":[{"metodo":"POST","percorso":"/","corpo_base64":"AA","confronta":["codice"]}]}`,
	}
	for nome, src := range casi {
		if _, err := leggiScenario("x.json", strings.NewReader(src)); err == nil {
			t.Errorf("%s: accettato", nome)
		}
	}
}

func esito(codice int, corpo string, h map[string][]string) risposta {
	return risposta{Codice: codice, Corpo: corpo, Intestazioni: h}
}

func TestConfrontaUguali(t *testing.T) {
	p := passo{Confronta: []string{"codice", "corpo", "intestazione:cache-control", "intestazione:set-cookie"}}
	a := esito(200, "ok", map[string][]string{"Cache-Control": {"no-store"}, "Server": {"Caddy"}})
	b := esito(200, "ok", map[string][]string{"Cache-Control": {"no-store"}})
	if d := confronta(p, a, b); len(d) != 0 {
		t.Errorf("differenze inattese: %v", d)
	}
}

func TestConfrontaTrovaLeDifferenze(t *testing.T) {
	p := passo{Confronta: []string{"codice", "corpo", "intestazione:cache-control", "intestazione:set-cookie"}}
	a := esito(200, "ok", map[string][]string{"Cache-Control": {"no-store"}})
	b := esito(503, "unavailable", map[string][]string{"Cache-Control": {"private"}, "Set-Cookie": {"x=1"}})
	d := confronta(p, a, b)
	campi := map[string]bool{}
	for _, x := range d {
		campi[x.Campo] = true
	}
	for _, c := range []string{"codice", "corpo", "intestazione:cache-control", "intestazione:set-cookie"} {
		if !campi[c] {
			t.Errorf("differenza su %s non trovata: %v", c, d)
		}
	}
}

func TestDeviazioniCopronoSoloLaDifferenzaDichiarata(t *testing.T) {
	devs, err := leggiDeviazioni(strings.NewReader(`[
		{"id": "D-05", "scenario": "blocco", "passo": 0, "campo": "intestazione:cache-control",
		 "standalone": "no-store", "go": "no-store, private", "motivo": "esempio"}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	attesa := differenza{Scenario: "blocco", Passo: 0, Campo: "intestazione:cache-control", Standalone: "no-store", Go: "no-store, private"}
	if id, ok := devs.copre(attesa); !ok || id != "D-05" {
		t.Errorf("deviazione dichiarata non riconosciuta: %q %v", id, ok)
	}
	altro := attesa
	altro.Go = "public"
	if _, ok := devs.copre(altro); ok {
		t.Error("una deviazione con un valore diverso da quello dichiarato è stata accettata")
	}
	altro = attesa
	altro.Scenario = "altro"
	if _, ok := devs.copre(altro); ok {
		t.Error("deviazione applicata allo scenario sbagliato")
	}
}

func TestLeggiDeviazioniRifiutaIDNonValidi(t *testing.T) {
	if _, err := leggiDeviazioni(strings.NewReader(`[{"id":"X-1","scenario":"a","passo":0,"campo":"codice","standalone":"1","go":"2","motivo":"m"}]`)); err == nil {
		t.Error("ID di deviazione non valido accettato")
	}
	if _, err := leggiDeviazioni(strings.NewReader(`[{"id":"D-01","scenario":"a","passo":0,"campo":"codice","standalone":"1","go":"2"}]`)); err == nil {
		t.Error("deviazione senza motivo accettata")
	}
}

func TestDeviazioniApprovateNellInventario(t *testing.T) {
	inv := "| ID | Voce |\n|---|---|\n| D-01 | RIP-S-46 | x | y | Stefano |\n| D-05 | CLI-21 | x | y | Stefano |\n"
	ok, err := deviazioniApprovate(strings.NewReader(inv))
	if err != nil {
		t.Fatal(err)
	}
	if !ok["D-01"] || !ok["D-05"] || ok["D-02"] {
		t.Errorf("approvate = %v", ok)
	}
}

// «presenza:nome» confronta solo se l'intestazione c'è, non il valore (x-request-id).
func TestValorePresenza(t *testing.T) {
	r := risposta{Intestazioni: http.Header{"X-Request-Id": {"abc"}}}
	if r.valore("presenza:x-request-id") != "presente" || (risposta{}).valore("presenza:x-request-id") != "assente" {
		t.Errorf("presenza: %q", r.valore("presenza:x-request-id"))
	}
	if !campoValido("presenza:x-request-id") || campoValido("presenza:") || campoValido("presenza:X-Request-Id") {
		t.Error("campoValido sbagliato per presenza:")
	}
}

// «visibile:id» è il testo visibile dell'elemento con quell'id: i tag tolti (quelli di blocco e
// <br> valgono uno spazio, quelli in linea niente), le entità decodificate, gli spazi compattati. Così due pagine con markup diverso
// (Phoenix e html/template) si confrontano sul testo che legge chi lavora, «+» e «'» compresi
// (html/template li scrive &#43; e &#39;).
func TestValoreVisibile(t *testing.T) {
	corpo := `<html><body>
<div id="fuori"><dd id="repair-recipient">
  <a href="tel:+39">&#43;39 000</a>
  <span class="x">Oreficeria <b>Rossi</b></span>
</dd><div id="annidato"><div>uno <div>due</div></div> tre</div><div>dopo</div></div>
<span id='apice'>niente</span><input id="vuoto" value="x"><p id="ultimo">l&#39;oreficeria &amp; co.<!-- nota --> fine</p>
<dd id="repair-recipient-bis">non io</dd>
</body></html>`
	r := risposta{Corpo: corpo}
	casi := map[string]string{
		"visibile:repair-recipient": "+39 000 Oreficeria Rossi",
		"visibile:annidato":         "uno due tre",
		"visibile:fuori":            "+39 000 Oreficeria Rossi uno due tre dopo",
		"visibile:vuoto":            "",
		"visibile:ultimo":           "l'oreficeria & co. fine",
		"visibile:manca":            "(assente)",
		"visibile:apice":            "(assente)", // solo id="…" con le virgolette doppie, come scrivono le due app
	}
	for campo, atteso := range casi {
		if got := r.valore(campo); got != atteso {
			t.Errorf("%s = %q, atteso %q", campo, got, atteso)
		}
	}
	// Un tag uguale chiuso da sé non apre un livello; un data-id non è l'id; un commento con «>»
	// dentro sparisce intero.
	for _, c := range []struct{ corpo, id, atteso string }{
		{`<div id="s">a<div/>b</div>c`, "s", "a b"},
		{`<i data-id="x">no</i><i id="x">sì</i>`, "x", "sì"},
		{`<p id="c">prima<!-- a > b -->dopo</p>`, "c", "primadopo"},
	} {
		if got := (risposta{Corpo: c.corpo}).valore("visibile:" + c.id); got != c.atteso {
			t.Errorf("%s: %q, atteso %q", c.corpo, got, c.atteso)
		}
	}
	// Un elemento non chiuso: tutto il resto del corpo, senza bloccarsi.
	if got := (risposta{Corpo: `<p id="a">resto <b>qui`}).valore("visibile:a"); got != "resto qui" {
		t.Errorf("non chiuso: %q", got)
	}
	// Due id uguali: conta il primo.
	if got := (risposta{Corpo: `<i id="d">primo</i><i id="d">secondo</i>`}).valore("visibile:d"); got != "primo" {
		t.Errorf("doppio: %q", got)
	}
	for _, c := range []string{"visibile:repair-detail", "visibile:a_b", "visibile:A1"} {
		if !campoValido(c) {
			t.Errorf("%s rifiutato", c)
		}
	}
	for _, c := range []string{"visibile:", "visibile:a b", `visibile:a"`, "visibile:-a", "visibile:a>"} {
		if campoValido(c) {
			t.Errorf("%s accettato", c)
		}
	}
	// Un'attesa su visibile: si confronta con il testo, anche «(assente)».
	if err := attesaValida(map[string]string{"visibile:repair-status": "In lavorazione"}); err != nil {
		t.Error(err)
	}
	p := passo{Confronta: []string{"visibile:x"}}
	a := risposta{Corpo: `<b id="x">€ 1,00</b>`}
	b := risposta{Corpo: `<span class="y" id="x">€  1,00 </span>`}
	if d := confronta(p, a, b); len(d) != 0 {
		t.Errorf("stesso testo visibile: %v", d)
	}
	b.Corpo = `<span id="x">€ 1,01</span>`
	if d := confronta(p, a, b); len(d) != 1 {
		t.Errorf("testo diverso non visto: %v", d)
	}
}

// Review della 032: un tag in linea non aggiunge spazio («333<span>111</span>» non è «333 111»),
// uno di blocco e <br> sì; i commenti spariscono senza spazio.
func TestVisibileTagInLinea(t *testing.T) {
	for _, c := range []struct{ corpo, atteso string }{
		{`<dd id="t">333<span>111</span></dd>`, "333111"},
		{`<dd id="t">333<div>111</div></dd>`, "333 111"},
		{`<dd id="t">uno<br>due<br/>tre</dd>`, "uno due tre"},
		{`<p id="t">a<strong>b</strong><em>c</em><a href="x">d</a><small>e</small><code>f</code><i>g</i><b>h</b></p>`, "abcdefgh"},
		{`<div id="t"><dt>Data</dt><dd>05/01/2026</dd></div>`, "Data 05/01/2026"},
		{`<p id="t">a<!-- x -->b</p>`, "ab"},
	} {
		if got := (risposta{Corpo: c.corpo}).valore("visibile:t"); got != c.atteso {
			t.Errorf("%s: %q, atteso %q", c.corpo, got, c.atteso)
		}
	}
	a := risposta{Corpo: `<dd id="t">333<span>111</span></dd>`}
	b := risposta{Corpo: `<dd id="t">333 <span>111</span></dd>`}
	if d := confronta(passo{Confronta: []string{"visibile:t"}}, a, b); len(d) != 1 {
		t.Errorf("«333111» e «333 111» uguali: %v", d)
	}
}

// «grezzo:» è il testo con gli a capo e gli spazi intatti (tag tolti senza spazio, entità
// decodificate): una riga vuota in testa a un riquadro pre-wrap è una differenza.
func TestValoreGrezzo(t *testing.T) {
	r := risposta{Corpo: "<dd id=\"g\" class=\"whitespace-pre-wrap\">Anello\nSaldatura &amp; <b>oro</b>  </dd>"}
	if got := r.valore("grezzo:g"); got != "Anello\nSaldatura & oro  " {
		t.Errorf("grezzo %q", got)
	}
	if got := r.valore("visibile:g"); got != "Anello Saldatura & oro" {
		t.Errorf("visibile %q", got)
	}
	a := risposta{Corpo: `<dd id="g">Nota</dd>`}
	b := risposta{Corpo: "<dd id=\"g\">\nNota</dd>"}
	if d := confronta(passo{Confronta: []string{"grezzo:g"}}, a, b); len(d) != 1 {
		t.Errorf("riga vuota in testa non vista: %v", d)
	}
	if d := confronta(passo{Confronta: []string{"visibile:g"}}, a, b); len(d) != 0 {
		t.Errorf("visibile vede la riga vuota: %v", d)
	}
	if got := (risposta{Corpo: `<p>x</p>`}).valore("grezzo:g"); got != "(assente)" {
		t.Errorf("assente %q", got)
	}
}

// I localizzatori: un id, oppure «.classe@n» (l'n-esimo elemento con quella classe), seguiti
// facoltativamente da «/tag» o «/tag@n» (il primo o l'n-esimo tag con quel nome dentro).
func TestLocalizzatori(t *testing.T) {
	corpo := `<section id="sez"><dl><div><dt>Data</dt><dd>05/01</dd></div><div><dt>Cliente</dt><dd>Ada</dd></div></dl>
<dd class="x whitespace-pre-wrap">uno</dd><dd class="whitespace-pre-wrap y">due</dd><dd class="whitespace-pre-wrapper">no</dd>
<dd id="rec"><a href="tel:333 111" class="u">333 111</a></dd></section>`
	r := risposta{Corpo: corpo}
	for campo, atteso := range map[string]string{
		"visibile:sez/dd":                        "05/01",
		"visibile:sez/dd@2":                      "Ada",
		"visibile:sez/dd@9":                      "(assente)",
		"visibile:sez/dl":                        "Data 05/01 Cliente Ada",
		"grezzo:.whitespace-pre-wrap@1":          "uno",
		"grezzo:.whitespace-pre-wrap@2":          "due",
		"grezzo:.whitespace-pre-wrap@3":          "(assente)",
		"visibile:.u@1":                          "333 111",
		"attributo:rec/a:href":                   "tel:333 111",
		"attributo:.whitespace-pre-wrap@2:class": "whitespace-pre-wrap y",
		"attributo:rec/a:title":                  "(senza attributo)",
		"attributo:manca/a:href":                 "(assente)",
	} {
		if got := r.valore(campo); got != atteso {
			t.Errorf("%s = %q, atteso %q", campo, got, atteso)
		}
	}
}

// «attributo:loc:nome» è il valore dell'attributo nel tag di apertura, entità decodificate (le
// due app scappano diversamente: &quot; e &#34;); un attributo senza valore è «».
func TestValoreAttributo(t *testing.T) {
	a := risposta{Corpo: `<a id="t" href="tel:33&quot;3&lt;x&gt; 1">x</a><input id="q" required>`}
	b := risposta{Corpo: `<a href="tel:33&#34;3&lt;x&gt; 1" id="t">y</a>`}
	if got := a.valore("attributo:t:href"); got != `tel:33"3<x> 1` {
		t.Errorf("href %q", got)
	}
	if d := confronta(passo{Confronta: []string{"attributo:t:href"}}, a, b); len(d) != 0 {
		t.Errorf("stesso href: %v", d)
	}
	if got := a.valore("attributo:q:required"); got != "" {
		t.Errorf("booleano %q", got)
	}
	b.Corpo = `<a id="t" href="tel:333%20111">x</a>`
	a.Corpo = `<a id="t" href="tel:333 111">x</a>`
	if d := confronta(passo{Confronta: []string{"attributo:t:href"}}, a, b); len(d) != 1 {
		t.Errorf("%%20 e spazio uguali: %v", d)
	}
	// data-href non è href.
	if got := (risposta{Corpo: `<a id="t" data-href="x">y</a>`}).valore("attributo:t:href"); got != "(senza attributo)" {
		t.Errorf("data-href %q", got)
	}
}

func TestCampiNuoviValidi(t *testing.T) {
	for _, c := range []string{"grezzo:a", "grezzo:.whitespace-pre-wrap@1", "visibile:sez/dd@2", "visibile:sez/dl",
		"attributo:rec/a:href", "attributo:t:data-x", "attributo:.c@1:class"} {
		if !campoValido(c) {
			t.Errorf("%s rifiutato", c)
		}
	}
	for _, c := range []string{"grezzo:", "grezzo:.c", "grezzo:.c@0", "visibile:a/", "visibile:a/dd@0", "visibile:a/DD",
		"attributo:a", "attributo:a:", "attributo::href", "attributo:a:Href", "attributo:a:h ref", "visibile:a/b/c"} {
		if campoValido(c) {
			t.Errorf("%s accettato", c)
		}
	}
}

// Per le foto (slice 037): «impronta» è lo SHA-256 esadecimale del corpo, «lunghezza» i suoi byte,
// «dimensioni» larghezza×altezza dell'immagine che il corpo contiene (JPEG, PNG o WebP), o «(non
// un'immagine)». Così si confrontano i byte di una foto senza metterli nell'esito, e una miniatura
// fatta in Go con una fatta da Pillow (byte diversi per scelta, tema H) dalle dimensioni.
func TestValoreImprontaLunghezzaDimensioni(t *testing.T) {
	for _, c := range []string{"impronta", "lunghezza", "dimensioni"} {
		if !campoValido(c) {
			t.Errorf("%s non valido", c)
		}
	}
	r := risposta{Corpo: "abc"}
	if got := r.valore("impronta"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("impronta %s", got)
	}
	if got := r.valore("lunghezza"); got != "3" {
		t.Errorf("lunghezza %s", got)
	}
	if got := r.valore("dimensioni"); got != "(non un'immagine)" {
		t.Errorf("dimensioni %s", got)
	}
	j, err := fotoSintetica()
	if err != nil {
		t.Fatal(err)
	}
	if got := (risposta{Corpo: string(j)}).valore("dimensioni"); got != "64x48" {
		t.Errorf("dimensioni del JPEG %s", got)
	}
	webp := sintetiche.WebP(30, 20, 1)
	if got := (risposta{Corpo: string(webp)}).valore("dimensioni"); got != "30x20" {
		t.Errorf("dimensioni del WebP %s", got)
	}
}

// forma-json (slice 039): il JSON com'è scritto, chiavi nel loro ordine, senza spazi, ogni numero
// «#»; tutto il resto uguale. Un corpo che non è esattamente un valore JSON è «(non JSON)».
func TestFormaJSON(t *testing.T) {
	for corpo, atteso := range map[string]string{
		`{"ok":true,"photo_id":12}`:                  `{"ok":true,"photo_id":#}`,
		` { "ok" : true , "photo_id" : 1.5e3 } `:     `{"ok":true,"photo_id":#}`,
		`{"photo_id":12,"ok":true}`:                  `{"photo_id":#,"ok":true}`,
		`{"error":"Busta non trovata.","ok":false}`:  `{"error":"Busta non trovata.","ok":false}`,
		`{"a":[1,"x",null,{"b":[]},{}],"c":{"d":2}}`: `{"a":[#,"x",null,{"b":[]},{}],"c":{"d":#}}`,
		`[]`:              `[]`,
		`7`:               `#`,
		`"\u00e8"`:        `"è"`,
		``:                nonJSON,
		`Forbidden`:       nonJSON,
		`{"ok":true}{}`:   nonJSON,
		`{"ok":true} 1`:   nonJSON,
		`{"ok":true`:      nonJSON,
		`{"ok" true}`:     nonJSON,
		`<html>Forbidden`: nonJSON,
	} {
		if g := formaJSON(corpo); g != atteso {
			t.Errorf("formaJSON(%q) = %q, atteso %q", corpo, g, atteso)
		}
	}
	if !campoValido("forma-json") {
		t.Error("forma-json non è un campo valido")
	}
	if g := (risposta{Corpo: `{"ok":true,"photo_id":3}`}).valore("forma-json"); g != `{"ok":true,"photo_id":#}` {
		t.Errorf("valore: %q", g)
	}
}

// «pdf:formato» e «pdf:testo» (slice 042, D-24): il formato delle pagine in mm interi e il testo
// estratto normalizzato, letti con internal/pdf/lettura; il PDF di Chromium dello standalone e quello
// del motore Go per la stessa busta danno gli stessi valori. Un corpo che non è un PDF lo dice.
func TestValoriPDF(t *testing.T) {
	for _, c := range []string{"pdf:formato", "pdf:testo"} {
		if !campoValido(c) {
			t.Errorf("%s non valido", c)
		}
	}
	if campoValido("pdf:") || campoValido("pdf:pagine") {
		t.Error("campo pdf sconosciuto valido")
	}
	b, err := os.ReadFile("../../internal/pdf/lettura/testdata/chromium-ricevuta-5.pdf")
	if err != nil {
		t.Fatal(err)
	}
	r := risposta{Corpo: string(b)}
	if got := r.valore("pdf:formato"); got != "80x297" {
		t.Errorf("formato %q", got)
	}
	if got := r.valore("pdf:testo"); !strings.HasPrefix(got, "Negozio Busta 5/26 CLIENTE Cliente <Sintetico> & 5 TELEFONO") ||
		!strings.HasSuffix(got, "Prezzo finale: da definire Conservare questa ricevuta per il ritiro.") {
		t.Errorf("testo %q", got)
	}
	n := risposta{Corpo: "Not Found"}
	if n.valore("pdf:formato") != "(non un PDF)" || n.valore("pdf:testo") != "(non un PDF)" {
		t.Errorf("%q %q", n.valore("pdf:formato"), n.valore("pdf:testo"))
	}
}

// «pdf:qr» e «pdf:posizioni» (slice 043, D-24): il contenuto dei QR di ogni pagina (decodificato dai
// rettangoli, anche trasposto come lo stampa lo standalone) e le posizioni chiave dell'etichetta busta,
// confrontate entro ±0,5 mm. Sull'etichetta di Chromium della busta 5/26 il QR è «SINT-QR-0005»; un
// PDF senza QR lo dice, un corpo che non è un PDF anche.
func TestValoriQRePosizioni(t *testing.T) {
	for _, c := range []string{"pdf:qr", "pdf:posizioni"} {
		if !campoValido(c) {
			t.Errorf("%s non valido", c)
		}
	}
	b, err := os.ReadFile("../../internal/pdf/lettura/testdata/chromium-etichetta-5.pdf")
	if err != nil {
		t.Fatal(err)
	}
	r := risposta{Corpo: string(b)}
	if got := r.valore("pdf:qr"); got != "SINT-QR-0005" {
		t.Errorf("qr %q", got)
	}
	pos := r.valore("pdf:posizioni")
	if pos != "qr 53.87 5.94 16.09 15.90; numero 16.67; consegna 2.91 30.96; fatto 3.04 53.58 3.70 3.70" {
		t.Errorf("posizioni %q", pos)
	}
	ricevuta, err := os.ReadFile("../../internal/pdf/lettura/testdata/chromium-ricevuta-5.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if got := (risposta{Corpo: string(ricevuta)}).valore("pdf:qr"); got != "(nessun QR)" {
		t.Errorf("ricevuta: %q", got)
	}
	n := risposta{Corpo: "Not Found"}
	if n.valore("pdf:qr") != "(non un PDF)" || n.valore("pdf:posizioni") != "(non un PDF)" {
		t.Errorf("%q %q", n.valore("pdf:qr"), n.valore("pdf:posizioni"))
	}

	// Le posizioni si confrontano entro ±0,5 mm, nelle attese e fra le due app.
	p := passo{Confronta: []string{"pdf:posizioni"}}
	base := etichettaSpostata(t, 0)
	if d := confronta(p, base, etichettaSpostata(t, 0.45)); len(d) != 0 {
		t.Errorf("0,45 mm: %v", d)
	}
	if d := confronta(p, base, etichettaSpostata(t, 1)); len(d) != 1 {
		t.Errorf("1 mm: %v", d)
	}
	pa := passo{Atteso: map[string]string{"pdf:posizioni": "(non un PDF)"}}
	if d := confronta(pa, n, n); len(d) != 0 {
		t.Errorf("attesa: %v", d)
	}
	if d := confronta(pa, n, base); len(d) != 1 {
		t.Errorf("attesa mancata: %v", d)
	}
}

// etichettaSpostata è un PDF del motore con le quattro posizioni chiave di un'etichetta, con il QR
// spostato a destra di dx mm.
func etichettaSpostata(t *testing.T, dx float64) risposta {
	t.Helper()
	d, err := pdf.Nuovo(76, 127)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.QR(51+dx, 3, 22, "SINT-QR-0005"); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		testo string
		y     float64
	}{{"#5/26", 10}, {"Consegna: 03/11/2026", 28}} {
		if err := d.Riga(pdf.Casella{X: 3, Larghezza: 70, Corpo: 9}, r.testo, r.y); err != nil {
			t.Fatal(err)
		}
	}
	d.Riquadro(3.2, 53.5, 3.6, 3.6, 0.4, pdf.Nero)
	b, err := d.Byte()
	if err != nil {
		t.Fatal(err)
	}
	return risposta{Corpo: string(b)}
}

// Una deviazione con «togli» (slice 044, D-01: la sezione delle foto del report) copre una differenza
// di pdf:testo solo se il testo dello standalone contiene la frase esattamente «copie» volte (una per
// scheda del passo) e, tolte quelle copie (con gli spazi normalizzati), è esattamente quello del Go. Vuole standalone e go vuoti, il solo campo pdf:testo
// e il livello HTTP.
func TestDeviazioneConTogli(t *testing.T) {
	devs, err := leggiDeviazioni(strings.NewReader(`[{"id": "D-01", "scenario": "report", "passo": 3, "campo": "pdf:testo",
		"togli": "📷 FOTO Nessuna foto allegata.", "copie": 2, "standalone": "", "go": "", "motivo": "sezione delle foto tolta"}]`))
	if err != nil {
		t.Fatal(err)
	}
	sa := "#1/26 Anello 📷 FOTO Nessuna foto allegata. Pagina 1 / 2 #2/26 Bracciale 📷 FOTO Nessuna foto allegata. Pagina 2 / 2"
	d := differenza{Scenario: "report", Passo: 3, Campo: "pdf:testo", Standalone: sa, Go: "#1/26 Anello Pagina 1 / 2 #2/26 Bracciale Pagina 2 / 2"}
	if id, ok := devs.copre(d); !ok || id != "D-01" {
		t.Errorf("non coperta: %q %v", id, ok)
	}
	for nome, cambia := range map[string]func(*differenza){
		"go diverso": func(x *differenza) { x.Go = "#1/26 Anello Pagina 1 / 2 #2/26 Bracciali Pagina 2 / 2" },
		"una sola copia tolta": func(x *differenza) {
			x.Go = "#1/26 Anello Pagina 1 / 2 #2/26 Bracciale 📷 FOTO Nessuna foto allegata. Pagina 2 / 2"
		},
		"frase assente":            func(x *differenza) { x.Standalone, x.Go = "#1/26 Anello", "#1/26" },
		"passo diverso":            func(x *differenza) { x.Passo = 4 },
		"campo diverso":            func(x *differenza) { x.Campo = "pdf:formato" },
		"scenario diverso":         func(x *differenza) { x.Scenario = "altro" },
		"ordine cambiato nel go":   func(x *differenza) { x.Go = "#2/26 Bracciale Pagina 2 / 2 #1/26 Anello Pagina 1 / 2" },
		"go senza l'ultima pagina": func(x *differenza) { x.Go = "#1/26 Anello Pagina 1 / 2" },
		// Una nota della busta uguale alla frase, che il Go non stampa: sono 3 copie, non 2.
		"nota uguale alla frase tolta dal go": func(x *differenza) {
			x.Standalone = "#1/26 Anello NOTE 📷 FOTO Nessuna foto allegata. 📷 FOTO Nessuna foto allegata. Pagina 1 / 2 " +
				"#2/26 Bracciale 📷 FOTO Nessuna foto allegata. Pagina 2 / 2"
			x.Go = "#1/26 Anello NOTE Pagina 1 / 2 #2/26 Bracciale Pagina 2 / 2"
		},
	} {
		x := d
		cambia(&x)
		if _, ok := devs.copre(x); ok {
			t.Errorf("%s: coperta", nome)
		}
	}
	for _, j := range []string{
		`[{"id":"D-01","scenario":"r","passo":0,"campo":"pdf:testo","togli":"x","copie":1,"standalone":"a","go":"","motivo":"m"}]`,
		`[{"id":"D-01","scenario":"r","passo":0,"campo":"pdf:testo","togli":"x","copie":1,"standalone":"","go":"b","motivo":"m"}]`,
		`[{"id":"D-01","scenario":"r","passo":0,"campo":"codice","togli":"x","copie":1,"standalone":"","go":"","motivo":"m"}]`,
		`[{"id":"D-01","livello":"browser","scenario":"r","passo":0,"campo":"pagina.titolo","togli":"x","copie":1,"standalone":"","go":"","motivo":"m"}]`,
		`[{"id":"D-01","scenario":"r","passo":0,"campo":"pdf:testo","togli":"   ","copie":1,"standalone":"","go":"","motivo":"m"}]`,
		`[{"id":"D-01","scenario":"r","passo":0,"campo":"pdf:testo","togli":"x","standalone":"","go":"","motivo":"m"}]`,
		`[{"id":"D-01","scenario":"r","passo":0,"campo":"pdf:testo","togli":"x","copie":0,"standalone":"","go":"","motivo":"m"}]`,
		`[{"id":"D-01","scenario":"r","passo":0,"campo":"codice","copie":1,"standalone":"1","go":"2","motivo":"m"}]`,
	} {
		if _, err := leggiDeviazioni(strings.NewReader(j)); err == nil {
			t.Errorf("accettata: %s", j)
		}
	}
}

// La D-192 copre solo «no-store» del Go al posto del Cache-Control di Plug dello standalone, e solo su quell'intestazione.
func TestCoperturaD192(t *testing.T) {
	var ds deviazioni
	if id, ok := ds.copre(differenza{Campo: "intestazione:cache-control", Standalone: cachePlug, Go: "no-store"}); !ok || id != "D-192" {
		t.Errorf("no-store non coperto: %q %v", id, ok)
	}
	for _, x := range []differenza{
		{Campo: "intestazione:cache-control", Standalone: "no-store", Go: cachePlug},
		{Campo: "intestazione:cache-control", Standalone: cachePlug, Go: "private, no-store"},
		{Campo: "intestazione:cache-control", Standalone: "private, max-age=86400", Go: "no-store"},
		{Campo: "intestazione:pragma", Standalone: cachePlug, Go: "no-store"},
	} {
		if _, ok := ds.copre(x); ok {
			t.Errorf("coperta per sbaglio: %+v", x)
		}
	}
}

// La D-191 (slice 198) copre solo «noindex, nofollow» del Go dove lo standalone non manda X-Robots-Tag, e solo sulle
// pagine di /r/, /stato/ e /lotto/: non le foto, non le altre rotte, non un altro valore o un'altra intestazione.
func TestCoperturaD191(t *testing.T) {
	var ds deviazioni
	for _, p := range []string{"/r/{token}", "/r/{token}/conversazione", "/stato/12/26?t=1.abc", "/stato/email-x",
		"/lotto/SINTETICO-banco-lotto-14-xxxxxxx", "/lotto/disabled-import-1"} {
		if id, ok := ds.copre(differenza{Campo: "intestazione:x-robots-tag", Standalone: "", Go: robotsNoindex, Percorso: p}); !ok || id != "D-191" {
			t.Errorf("%s non coperto: %q %v", p, id, ok)
		}
	}
	for _, x := range []differenza{
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: robotsNoindex, Percorso: "/lotto/x/buste/14/foto/4"},
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: robotsNoindex, Percorso: "/r/{token}/foto/1"},
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: robotsNoindex, Percorso: "/artigiano/1"},
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: robotsNoindex, Percorso: "/repairs/1"},
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: robotsNoindex, Percorso: "/r"},
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: robotsNoindex, Percorso: ""},
		{Campo: "intestazione:x-robots-tag", Standalone: robotsNoindex, Go: "", Percorso: "/r/{token}"},
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: "noindex", Percorso: "/r/{token}"},
		{Campo: "intestazione:cache-control", Standalone: "", Go: robotsNoindex, Percorso: "/r/{token}"},
		// Un Go che non manda l'intestazione resta una differenza (o, uguale allo standalone, la vede atteso_go).
		{Campo: "intestazione:x-robots-tag", Standalone: "", Go: "", Percorso: "/lotto/x"},
		{Campo: "intestazione:x-robots-tag", Standalone: robotsNoindex, Go: "", Percorso: "/lotto/x"},
	} {
		if _, ok := ds.copre(x); ok {
			t.Errorf("coperta per sbaglio: %+v", x)
		}
	}
}

// Le regole della D-205 coprono solo la CSP del Go al posto di quella di Phoenix, e solo su una risposta HTML del Go
// (giro 200a: PDF, JSON e testo tengono la CSP dello standalone), e nosniff del Go dove lo standalone non lo manda: non
// il contrario, non un'altra CSP, non un'altra intestazione.
func TestCoperturaD205(t *testing.T) {
	var ds deviazioni
	for _, x := range []differenza{
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: cspGo, Percorso: "/login", TipoGo: "text/html; charset=utf-8"},
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: cspGo, Percorso: "/r/{token}", TipoGo: "text/html"},
		{Campo: "intestazione:x-content-type-options", Standalone: "", Go: "nosniff", Percorso: "/branding/logo.jpg"},
		{Campo: "presenza:x-content-type-options", Standalone: "assente", Go: "presente", Percorso: "/sw.js"},
		{Campo: "attributo:fab-back:onclick", Standalone: "history.back()", Go: "(senza attributo)", Percorso: "/repairs/1/anteprima"},
	} {
		if id, ok := ds.copre(x); !ok || id != idD205 {
			t.Errorf("non coperta: %+v (%q %v)", x, id, ok)
		}
	}
	for _, x := range []differenza{
		{Campo: "intestazione:content-security-policy", Standalone: cspGo, Go: cspStandalone},
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: cspGo, TipoGo: "application/pdf"},
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: cspGo, TipoGo: "application/json"},
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: cspGo, TipoGo: ""},
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: cspGo + " "},
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: "default-src 'self'"},
		{Campo: "intestazione:content-security-policy", Standalone: "", Go: cspGo},
		// Prove di mutazione della slice 200: su una risposta HTML conta anche la CSP dello standalone, e il tipo deve
		// cominciare con text/html (non basta contenere «html»).
		{Campo: "intestazione:content-security-policy", Standalone: "", Go: cspGo, TipoGo: "text/html"},
		{Campo: "intestazione:content-security-policy", Standalone: "default-src 'none';", Go: cspGo, TipoGo: "text/html; charset=utf-8"},
		{Campo: "intestazione:content-security-policy", Standalone: cspStandalone, Go: cspGo, TipoGo: "application/xhtml+xml"},
		{Campo: "intestazione:x-content-type-options", Standalone: "sniff", Go: "nosniff"},
		{Campo: "intestazione:content-security-policy-report-only", Standalone: cspStandalone, Go: cspGo},
		{Campo: "intestazione:x-content-type-options", Standalone: "nosniff", Go: ""},
		{Campo: "intestazione:x-content-type-options", Standalone: "", Go: "nosniff, nosniff"},
		{Campo: "presenza:x-content-type-options", Standalone: "presente", Go: "assente"},
		{Campo: "intestazione:x-frame-options", Standalone: "", Go: "nosniff"},
		{Campo: "attributo:fab-back:onclick", Standalone: "history.back()", Go: "history.go(-1)"},
		{Campo: "attributo:fab-other:onclick", Standalone: "history.back()", Go: "(senza attributo)"},
	} {
		if _, ok := ds.copre(x); ok {
			t.Errorf("coperta per sbaglio: %+v", x)
		}
	}
}

// atteso_go (slice 198): in un passo sulle due app guarda solo il Go. Un Go uguale allo standalone ma diverso
// dall'attesa è una differenza «atteso Go …», che nessuna regola copre; lo standalone non conta.
func TestAttesoGo(t *testing.T) {
	p := passo{Metodo: "GET", Percorso: "/lotto/x", Confronta: []string{"intestazione:x-robots-tag"},
		AttesoGo: map[string]string{"intestazione:x-robots-tag": robotsNoindex}}
	senza := risposta{Codice: 200, Intestazioni: http.Header{}}
	con := risposta{Codice: 200, Intestazioni: http.Header{"X-Robots-Tag": {robotsNoindex}}}
	var ds deviazioni
	if d := confronta(p, senza, con); len(d) != 1 {
		t.Fatalf("Go giusto: %v", d)
	} else if _, ok := ds.copre(d[0]); !ok {
		t.Fatalf("la differenza voluta non è coperta: %v", d[0])
	}
	d := confronta(p, senza, senza)
	if len(d) != 1 || d[0].Campo != "atteso Go intestazione:x-robots-tag="+robotsNoindex || d[0].Go != "" {
		t.Fatalf("Go senza intestazione: %v", d)
	}
	if _, ok := ds.copre(d[0]); ok {
		t.Fatal("coperta per sbaglio")
	}
}

// Ogni differenza del confronto porta il Content-Type della risposta del Go (giro 200a), per le regole che valgono
// solo su un tipo di risposta (la CSP della D-205 solo sull'HTML).
func TestDifferenzaConIlTipoDelGo(t *testing.T) {
	p := passo{Metodo: "GET", Percorso: "/x", Confronta: []string{"intestazione:content-security-policy"}}
	a := risposta{Codice: 200, Intestazioni: http.Header{"Content-Security-Policy": {cspStandalone}, "Content-Type": {"text/html; charset=utf-8"}}}
	b := risposta{Codice: 200, Intestazioni: http.Header{"Content-Security-Policy": {cspGo}, "Content-Type": {"application/pdf"}}}
	d := confronta(p, a, b)
	if len(d) != 1 || d[0].TipoGo != "application/pdf" {
		t.Fatalf("%+v", d)
	}
	var ds deviazioni
	if _, ok := ds.copre(d[0]); ok {
		t.Error("CSP nuova su un PDF coperta")
	}
}
