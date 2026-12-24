package web

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/db"
)

// La sezione «Colori della barra» della pagina «Impostazioni del negozio» e la barra in alto (negozio.go, guscio.go,
// slice 172, ADM-06), come gli eventi preview_appearance e save_appearance di ShopLive dello standalone (go-baseline),
// Branding.Appearance e Layouts.app, senza LiveView:
//   - POST /settings/shop/aspetto con appearance[navbar_bg], appearance[navbar_text] e appearance[navbar_logo_size];
//   - riuscito, ritorno alla pagina (302, push_navigate) con «Aspetto della barra aggiornato.»; un colore non valido
//     «Colori non validi (formato #RRGGBB richiesto).» con i valori salvati (200, niente scritto); un modulo senza la
//     mappa appearance «Richiesta non riconosciuta: nessuna impostazione salvata.»; un guasto del database «Aspetto non
//     salvato: riprova.»;
//   - la barra di ogni pagina interna ha lo style e la classe navbar-tinted di Appearance.css/1 e tinted?/1, solo con
//     valori ricontrollati; finché non si sceglie niente, nessuno style.
// L'anteprima è uno script della pagina (app.js), senza richieste: la provano il banco e il browser. Solo il titolare.
// Dati inventati.

const rottaAspetto = "/settings/shop/aspetto"

// moduloAspettoWeb è il modulo dei colori con i campi dati (gli altri non arrivano).
func moduloAspettoWeb(b *browser, kv ...string) url.Values {
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set("appearance["+kv[i]+"]", kv[i+1])
	}
	return v
}

// chiaviAspetto dà le tre chiavi come sono salvate: «#123456|#fafafa|48», «∅» per una riga che non c'è.
func chiaviAspetto(t *testing.T, d *db.DB) string {
	t.Helper()
	var out []string
	for _, k := range []string{"navbar_bg", "navbar_text", "navbar_logo_size"} {
		var v string
		if err := d.Lettura.QueryRow(`SELECT valore FROM impostazioni WHERE chiave = ?`, k).Scan(&v); err != nil {
			v = "∅"
		}
		out = append(out, v)
	}
	return strings.Join(out, "|")
}

func righeAuditAspetto(t *testing.T, d *db.DB) int {
	t.Helper()
	return contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'branding.appearance_updated'`)
}

// campiAspetto sono i campi e l'anteprima come la pagina li disegna con quei valori.
func campiAspetto(sfondo, testo, grandezza string) []string {
	return []string{
		`<input id="appearance-bg" type="color" name="appearance[navbar_bg]" value="` + sfondo + `">`,
		`<input id="appearance-text" type="color" name="appearance[navbar_text]" value="` + testo + `">`,
		`<span class="label">Dimensione del logo: <span id="appearance-size-label">` + grandezza + `px</span></span>`,
		`<input id="appearance-size" type="range" name="appearance[navbar_logo_size]" value="` + grandezza + `" min="24" max="64">`,
		`<div id="navbar-mockup" data-sfondo="` + sfondo + `" data-testo="` + testo + `" data-grandezza="` + grandezza +
			`" style="background-color:` + sfondo + `;color:` + testo + `">`,
		`style="height:` + grandezza + `px;width:` + grandezza + `px">`,
	}
}

// testataBarra è il tag di apertura della barra: la classe e lo style. Senza scelta lo style c'è ma è vuoto, come
// LiveView stampa uno style nil (shop_appearance_test.exs:223 a go-baseline; banco s172a, coordinatore 08/12).
func testataBarra(variante, colorata, stile string) string {
	c := "navbar"
	if variante == "workshop" {
		c += " workshop-header"
	}
	if colorata == "si" {
		c += " navbar-tinted"
	}
	s := ` style="` + stile + `"`
	return `<header class="` + c + `"` + s + `>`
}

// inventario: ADM-06
// La sezione è dopo «Logo e icone», con la frase dello standalone, il modulo #appearance-form verso la rotta dei colori,
// i predefiniti della sorgente quando non si è scelto niente (#1a1a1a, #ffffff, 40) e l'anteprima #navbar-mockup con il
// logo e «Nome negozio» senza profilo. La barra non ha style né navbar-tinted.
func TestPaginaNegozioAspetto(t *testing.T) {
	h, _ := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	r := b.vai("GET", rottaNegozio, nil, nil)
	if r.codice != 200 {
		t.Fatalf("pagina %d", r.codice)
	}
	contiene(t, "sezione", r.corpo, `<section id="shop-appearance" class="negozio-sezione">`+"\n"+`<h2>Colori della barra</h2>`,
		`<p class="blocco-piccolo">Scegli i colori della barra in alto e la dimensione del logo. Valgono per tutte le pagine dopo il salvataggio.</p>`,
		`<form id="appearance-form" action="/settings/shop/aspetto" method="post" data-invio-unico>`+"\n"+`<input name="_csrf_token" type="hidden" value="`+b.token+`">`,
		`<span class="label">Colore di sfondo</span>`, `<span class="label">Colore del testo</span>`,
		`<span class="label">Anteprima</span>`, `<img src="/branding/logo.jpg" alt="" class="aspetto-logo"`,
		`<span class="aspetto-nome">Nome negozio</span>`, `<span class="aspetto-menu">☰</span>`,
		`<button type="submit">Salva colori</button>`)
	contiene(t, "campi", r.corpo, campiAspetto("#1a1a1a", "#ffffff", "40")...)
	if i, j := strings.Index(r.corpo, `id="logo-form"`), strings.Index(r.corpo, `id="appearance-form"`); !(0 < i && i < j) {
		t.Errorf("ordine: logo %d, colori %d", i, j)
	}
	contiene(t, "barra", r.corpo, testataBarra("app", "no", ""))
	nonContiene(t, "barra", r.corpo, "navbar-tinted", "--navbar-text", "flash-errore", "flash-info")
}

// inventario: ADM-06
// Salvare: ritorno alla pagina (302) con «Aspetto della barra aggiornato.» una volta sola, la pagina con i valori salvati,
// le tre chiavi, una riga «branding.appearance_updated» con l'attore e le tre scelte; la barra di ogni pagina interna
// (anche la home, con la barra della bottega) prende lo style e navbar-tinted. Il nome del negozio nell'anteprima.
func TestSalvaAspettoNegozio(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	eseguiSQL(t, d, `INSERT INTO profilo_negozio (nome, condizioni_garanzia, creato_il, aggiornato_il) VALUES ('Bottega Inventata', '', '2026-01-01T00:00:00.000000Z', '2026-01-01T00:00:00.000000Z')`)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	r := b.vai("POST", rottaAspetto, moduloAspettoWeb(b, "navbar_bg", "#123456", "navbar_text", "#fafafa", "navbar_logo_size", "48"), nil)
	if !redirectA(r, rottaNegozio) {
		t.Fatalf("atteso il ritorno alla pagina, avuto %d %q", r.codice, r.location)
	}
	stile := "background-color:#123456;--navbar-text:#fafafa;--navbar-logo-size:48px"
	r = b.vai("GET", rottaNegozio, nil, nil)
	contiene(t, "dopo", r.corpo, `<div role="status" class="flash flash-info">Aspetto della barra aggiornato.</div>`,
		testataBarra("app", "si", stile), `<span class="aspetto-nome">Bottega Inventata</span>`)
	contiene(t, "campi", r.corpo, campiAspetto("#123456", "#fafafa", "48")...)
	if r2 := b.vai("GET", rottaNegozio, nil, nil); strings.Contains(r2.corpo, "Aspetto della barra aggiornato") {
		t.Error("il messaggio resta alla pagina dopo")
	}
	if got := chiaviAspetto(t, d); got != "#123456|#fafafa|48" {
		t.Fatalf("chiavi %s", got)
	}
	var risorsa, id, esito, dati, attore string
	if err := d.Lettura.QueryRow(`SELECT risorsa, id_risorsa, esito, dati, attore FROM eventi_audit WHERE azione = 'branding.appearance_updated'`).
		Scan(&risorsa, &id, &esito, &dati, &attore); err != nil {
		t.Fatalf("audit: %v", err)
	}
	if risorsa != "branding" || id != "appearance" || esito != "ok" || attore != "titolare@esempio.it" || dati != `{"bg":"#123456","size":48,"text":"#fafafa"}` {
		t.Errorf("audit %s|%s|%s|%s|%s", risorsa, id, esito, dati, attore)
	}
	for _, p := range []string{"/", "/sales", "/nuova", "/settings/templates", "/audit"} {
		v := "app"
		if p == "/" || p == "/nuova" {
			v = "workshop"
		}
		contiene(t, p, b.vai("GET", p, nil, nil).corpo, testataBarra(v, "si", stile), `class="navbar-logo"`)
	}
}

// inventario: ADM-06
// Un colore che non è #RRGGBB («#12345», «red», vuoto, mancante) rifiuta tutto: la pagina (200) dice «Colori non validi
// (formato #RRGGBB richiesto).» e mostra quello che è salvato, non quello che si è scritto; niente scritto né nel
// registro. Colori con gli spazi intorno passano (trim).
func TestAspettoNegozioColoriNonValidi(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	if !redirectA(b.vai("POST", rottaAspetto, moduloAspettoWeb(b, "navbar_bg", "#abcdef", "navbar_text", "#111111", "navbar_logo_size", "30"), nil), rottaNegozio) {
		t.Fatal("primo salvataggio")
	}
	b.vai("GET", rottaNegozio, nil, nil)
	for nome, kv := range map[string][]string{
		"#12345":       {"navbar_bg", "#12345", "navbar_text", "#000000", "navbar_logo_size", "50"},
		"red":          {"navbar_bg", "#000000", "navbar_text", "red", "navbar_logo_size", "50"},
		"vuoto":        {"navbar_bg", "", "navbar_text", "#000000", "navbar_logo_size", "50"},
		"senza testo":  {"navbar_bg", "#000000", "navbar_logo_size", "50"},
		"solo misura":  {"navbar_logo_size", "50"},
		"script":       {"navbar_bg", `red;}</style><script>alert(1)</script>`, "navbar_text", "#000000"},
		"sette cifre":  {"navbar_bg", "#1234567", "navbar_text", "#000000"},
		"senza cancel": {"navbar_bg", "123456", "navbar_text", "#000000"},
	} {
		r := b.vai("POST", rottaAspetto, moduloAspettoWeb(b, kv...), nil)
		if r.codice != 200 {
			t.Errorf("%s: %d %q", nome, r.codice, r.location)
			continue
		}
		contiene(t, nome, r.corpo, `<div role="alert" class="flash flash-errore">Colori non validi (formato #RRGGBB richiesto).</div>`)
		contiene(t, nome, r.corpo, campiAspetto("#abcdef", "#111111", "30")...)
		nonContiene(t, nome, r.corpo, "alert(1)", "#12345\"", "Aspetto della barra aggiornato")
	}
	if got := chiaviAspetto(t, d); got != "#abcdef|#111111|30" || righeAuditAspetto(t, d) != 1 {
		t.Fatalf("un rifiuto ha scritto: %s, %d righe", got, righeAuditAspetto(t, d))
	}
	if !redirectA(b.vai("POST", rottaAspetto, moduloAspettoWeb(b, "navbar_bg", " #00ff00 ", "navbar_text", "#000000\n", "navbar_logo_size", "40"), nil), rottaNegozio) ||
		chiaviAspetto(t, d) != "#00ff00|#000000|40" {
		t.Fatalf("trim: %s", chiaviAspetto(t, d))
	}
}

// inventario: ADM-06
// La grandezza non rifiuta: 10 diventa 24, 100 diventa 64, «abc» vale 40, un campo che manca vale 40; la barra prende la
// grandezza tenuta. Un colore scritto come lista vale come mancante (rifiutato).
func TestAspettoNegozioGrandezza(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	for _, c := range []struct{ scritta, tenuta string }{{"10", "24"}, {"100", "64"}, {"abc", "40"}, {"", "40"}, {" 50 ", "50"}} {
		r := b.vai("POST", rottaAspetto, moduloAspettoWeb(b, "navbar_bg", "#123456", "navbar_text", "#fafafa", "navbar_logo_size", c.scritta), nil)
		if !redirectA(r, rottaNegozio) {
			t.Errorf("%q: %d", c.scritta, r.codice)
			continue
		}
		if got := chiaviAspetto(t, d); got != "#123456|#fafafa|"+c.tenuta {
			t.Errorf("%q: salvate %s", c.scritta, got)
		}
		p := b.vai("GET", rottaNegozio, nil, nil).corpo
		contiene(t, c.scritta, p, testataBarra("app", "si", "background-color:#123456;--navbar-text:#fafafa;--navbar-logo-size:"+c.tenuta+"px"))
		contiene(t, c.scritta, p, campiAspetto("#123456", "#fafafa", c.tenuta)...)
	}
	b.vai("POST", rottaAspetto, moduloAspettoWeb(b, "navbar_bg", "#000000", "navbar_text", "#ffffff"), nil)
	if got := chiaviAspetto(t, d); got != "#000000|#ffffff|40" {
		t.Errorf("senza grandezza: %s", got)
	}
	f := moduloAspettoWeb(b, "navbar_text", "#ffffff", "navbar_logo_size", "30")
	f.Set("appearance[navbar_bg][]", "#000000")
	contiene(t, "lista", b.vai("POST", rottaAspetto, f, nil).corpo, "Colori non validi (formato #RRGGBB richiesto).")
	if got := chiaviAspetto(t, d); got != "#000000|#ffffff|40" {
		t.Errorf("colore come lista: %s", got)
	}
}

// inventario: ADM-06
// Un modulo senza la mappa appearance non salva niente e dice «Richiesta non riconosciuta: nessuna impostazione
// salvata.» (200); senza token il modulo non passa (403). Il modulo dei colori mandato alle altre rotte non salva i colori.
func TestAspettoNegozioModuliForgiati(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	for nome, f := range map[string]url.Values{
		"vuoto":       {"_csrf_token": {b.token}},
		"testo":       {"_csrf_token": {b.token}, "appearance": {"x"}},
		"lista":       {"_csrf_token": {b.token}, "appearance[]": {"x"}},
		"senza mappa": {"_csrf_token": {b.token}, "navbar_bg": {"#000000"}},
		"altra mappa": {"_csrf_token": {b.token}, "operator[due_days]": {"3"}},
	} {
		r := b.vai("POST", rottaAspetto, f, nil)
		if r.codice != 200 {
			t.Errorf("%s: %d %q", nome, r.codice, r.location)
			continue
		}
		contiene(t, nome, r.corpo, `<div role="alert" class="flash flash-errore">Richiesta non riconosciuta: nessuna impostazione salvata.</div>`, `id="appearance-form"`)
	}
	for _, rotta := range []string{rottaNegozio, rottaStima, rottaOperativita} {
		b.vai("POST", rotta, moduloAspettoWeb(b, "navbar_bg", "#000000", "navbar_text", "#ffffff"), nil)
	}
	if chiaviAspetto(t, d) != "∅|∅|∅" || righeAuditAspetto(t, d) != 0 {
		t.Fatal("un invio forgiato ha scritto i colori")
	}
	senza := moduloAspettoWeb(b, "navbar_bg", "#000000", "navbar_text", "#ffffff")
	senza.Del("_csrf_token")
	if r := b.vai("POST", rottaAspetto, senza, nil); r.codice != http.StatusForbidden || chiaviAspetto(t, d) != "∅|∅|∅" {
		t.Fatalf("POST senza token: %d", r.codice)
	}
}

// inventario: ADM-06
// Solo il titolare: il dipendente che forza un salvataggio va alla home e non scrive niente; chi non è entrato non salva.
func TestAspettoNegozioSoloTitolare(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	dip := dipendenteDentro(t, h)
	dip.vai("GET", "/", nil, nil)
	if r := dip.vai("POST", rottaAspetto, moduloAspettoWeb(dip, "navbar_bg", "#000000", "navbar_text", "#ffffff"), nil); !redirectA(r, "/") {
		t.Errorf("POST del dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "home", dip.vai("GET", "/", nil, nil).corpo, `Operazione riservata al titolare.`)
	if chiaviAspetto(t, d) != "∅|∅|∅" || righeAuditAspetto(t, d) != 0 {
		t.Fatal("il dipendente ha scritto i colori")
	}
	anon := nuovoBrowser(t, h)
	if r := anon.vai("POST", rottaAspetto, url.Values{"appearance[navbar_bg]": {"#000000"}, "appearance[navbar_text]": {"#ffffff"}}, nil); r.codice == http.StatusOK || chiaviAspetto(t, d) != "∅|∅|∅" {
		t.Errorf("senza accesso: %d", r.codice)
	}
}

// aspettoGuasto avvolge le buste di una prova: la lettura o la scrittura dei colori falliscono come un database guasto.
type aspettoGuasto struct {
	Buste
	lettura, scrittura bool
}

func (p aspettoGuasto) LeggiAspetto(ctx context.Context) (buste.Aspetto, error) {
	if p.lettura {
		return buste.Aspetto{}, errors.New("guasto della lettura")
	}
	return p.Buste.LeggiAspetto(ctx)
}

func (p aspettoGuasto) SalvaAspetto(ctx context.Context, m buste.ModuloAspetto, c audit.Contesto) (buste.Aspetto, error) {
	if p.scrittura {
		return buste.Aspetto{}, errors.New("guasto della scrittura")
	}
	return p.Buste.SalvaAspetto(ctx, m, c)
}

// inventario: ADM-06
// Un guasto del database: se i colori non si leggono ogni pagina interna è quella d'errore (500, come Appearance.read/0
// che solleva nel layout) con la riga nel registro; se non si scrivono, la pagina dice «Aspetto non salvato: riprova.»
// con i valori salvati e una riga nel registro, senza i valori.
func TestAspettoNegozioGuasto(t *testing.T) {
	var reg bytes.Buffer
	h, _ := facciaConBusteCon(t, &reg, func(b Buste) Buste { return aspettoGuasto{Buste: b, lettura: true} })
	b := titolareDentro(t, h)
	for _, p := range []string{rottaNegozio, "/"} {
		if r := b.vai("GET", p, nil, nil); r.codice != 500 {
			t.Errorf("lettura guasta %s: %d", p, r.codice)
		}
	}
	contiene(t, "registro", reg.String(), "colori della barra non letti")
	reg.Reset()
	h, d := facciaConBusteCon(t, &reg, func(b Buste) Buste { return aspettoGuasto{Buste: b, scrittura: true} })
	b = titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	r := b.vai("POST", rottaAspetto, moduloAspettoWeb(b, "navbar_bg", "#0a0b0c", "navbar_text", "#000000", "navbar_logo_size", "61"), nil)
	if r.codice != 200 {
		t.Fatalf("scrittura guasta: %d", r.codice)
	}
	contiene(t, "scrittura", r.corpo, `<div role="alert" class="flash flash-errore">Aspetto non salvato: riprova.</div>`)
	contiene(t, "valori salvati", r.corpo, campiAspetto("#1a1a1a", "#ffffff", "40")...)
	// Senza l'ora e l'id a caso della richiesta, che possono contenere «61» (test instabile nella 175, voce 23).
	registro := senzaIdRichiesta(reg.String())
	contiene(t, "registro", registro, `level=ERROR msg="colori della barra non salvati" errore="guasto della scrittura"`+"\n")
	nonContiene(t, "registro", registro, "0a0b0c", "61", "navbar_logo_size", "appearance[")
	if chiaviAspetto(t, d) != "∅|∅|∅" || righeAuditAspetto(t, d) != 0 {
		t.Fatal("il guasto ha scritto")
	}
}

// inventario: ADM-06
// Quello che l'import ha portato e non è un colore o un numero non arriva mai al markup: la barra non ha style, il modulo
// e l'anteprima mostrano i predefiniti. La sola grandezza dà lo style della grandezza, senza navbar-tinted; un solo
// colore prende il predefinito per l'altro.
func TestAspettoBarraLettaRicontrollata(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	metti := func(k, v string) {
		eseguiSQL(t, d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, '2026-01-01T00:00:00Z')
			ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore`, k, v)
	}
	metti("navbar_bg", `red;}</style><script>alert(1)</script>`)
	metti("navbar_text", "javascript:alert(1)")
	metti("navbar_logo_size", "9999px;position:fixed")
	b := titolareDentro(t, h)
	for _, p := range []string{"/", rottaNegozio} {
		c := b.vai("GET", p, nil, nil).corpo
		nonContiene(t, p, c, "alert(1)", "position:fixed", "navbar-tinted", "--navbar")
	}
	contiene(t, "predefiniti", b.vai("GET", rottaNegozio, nil, nil).corpo, campiAspetto("#1a1a1a", "#ffffff", "40")...)
	metti("navbar_logo_size", "56")
	contiene(t, "solo grandezza", b.vai("GET", "/", nil, nil).corpo, testataBarra("workshop", "no", "--navbar-logo-size:56px"))
	metti("navbar_text", "#00ff00")
	contiene(t, "un colore", b.vai("GET", "/sales", nil, nil).corpo,
		testataBarra("app", "si", "background-color:#1a1a1a;--navbar-text:#00ff00;--navbar-logo-size:56px"))
}

// inventario: ADM-06
// L'inchiostro della barra (--navbar-text) va solo sul testo della barra (marchio, nome e sottotitolo della bottega,
// ☰ e campanella), mai sul pannello del menu; l'anteprima la fa app.js sui campi del modulo, senza richieste, con lo stesso
// controllo dei valori (un valore che non è un colore o un numero tiene quello di partenza, come from_params/2).
func TestAspettoFoglioEScript(t *testing.T) {
	css := string(leggiStatico("app.css"))
	contiene(t, "app.css", css, `.navbar-tinted .navbar-marchio a, .navbar-tinted .bottega-marchio, .navbar-tinted .bottega-nome,`,
		`.navbar-tinted .bottega-sotto, .navbar-tinted > .menu > summary, .navbar-tinted #nav-bell { color: var(--navbar-text); }`)
	js := string(leggiStatico("app.js"))
	contiene(t, "app.js", js, `event.target.closest("#appearance-form")`, `document.getElementById("navbar-mockup")`,
		`/^#[0-9A-Fa-f]{6}$/`, `anteprima.dataset.sfondo`, `anteprima.style.backgroundColor = sfondo`, `anteprima.style.color = testo`,
		`etichetta.textContent = grandezza + "px"`)
	nonContiene(t, "app.js", js, `fetch("/settings/shop/aspetto"`)
}
