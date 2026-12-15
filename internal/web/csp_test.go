package web

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
)

// Le regole del browser (slice 200, solo Go): la Content-Security-Policy delle pagine lascia eseguire solo gli script
// e i fogli del programma ('self'), niente script scritti dentro le pagine (né <script> senza src né attributi on…=),
// niente <style> nelle pagine; restano gli style="" degli elementi (style-src-attr), che servono ai colori scelti dal
// titolare e alla pagina della firma. X-Content-Type-Options: nosniff su ogni risposta, anche logo, asset ed errori.

var (
	reScriptInline = regexp.MustCompile(`(?i)<script\b[^>]*>`)
	reAttributoOn  = regexp.MustCompile(`(?i)<[a-z][^>]*\son[a-z]+\s*=`)
	reStyleTag     = regexp.MustCompile(`(?i)<style\b`)
	reSrcScript    = regexp.MustCompile(`\bsrc="(/assets/[a-z0-9.-]+\.js)"`)
)

// inventario: ACC-18
// La politica, esatta: script e fogli solo dal programma, le immagini anche data: e blob: (anteprime delle foto e
// del logo), i suoni blob:, niente plugin; restano base-uri e frame-ancestors di prima.
func TestPoliticaDelBrowser(t *testing.T) {
	want := "base-uri 'self'; frame-ancestors 'self'; default-src 'self'; script-src 'self'; style-src 'self'; " +
		"style-src-attr 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; object-src 'none';"
	if cspPagine != want {
		t.Errorf("CSP\n%s\natteso\n%s", cspPagine, want)
	}
	for _, d := range strings.Split(cspPagine, ";") {
		d = strings.TrimSpace(d)
		if strings.HasPrefix(d, "script-src") && strings.Contains(d, "unsafe") || strings.Contains(d, "unsafe-eval") {
			t.Errorf("direttiva troppo larga: %q", d)
		}
	}
}

// inventario: ACC-18
// Nessun modello delle pagine ha uno script scritto dentro, un attributo on…= o un <style>: gli script hanno sempre
// src, e solo verso un asset del programma.
func TestModelliSenzaScriptInline(t *testing.T) {
	err := fs.WalkDir(filePagine, "pagine", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := filePagine.ReadFile(p)
		if err != nil {
			return err
		}
		s := string(b)
		for _, m := range reScriptInline.FindAllString(s, -1) {
			if !strings.Contains(m, ` src="{{asset "`) {
				t.Errorf("%s: script senza src di un asset: %s", p, m)
			}
		}
		if m := reAttributoOn.FindString(s); m != "" {
			t.Errorf("%s: attributo on…=: %s", p, m)
		}
		if reStyleTag.MatchString(s) {
			t.Errorf("%s: <style> nella pagina", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// inventario: ACC-18, ADM-08
// Le pagine disegnate (interne del titolare, login, informativa) hanno la politica e non hanno script inline né
// on…=; ogni script che collegano è un asset servito come JavaScript, con nosniff.
func TestPagineConLaPolitica(t *testing.T) {
	b, _ := dentroCome(t, accounts.Titolare, nil)
	pagine := []string{"/", "/audit", "/settings/utenti"}
	controlla := func(b *browser, p string) {
		t.Helper()
		r := b.vai("GET", p, nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", p, r.codice)
		}
		if got := r.h.Get("Content-Security-Policy"); got != cspPagine {
			t.Errorf("%s: CSP %q", p, got)
		}
		for _, m := range reScriptInline.FindAllString(r.corpo, -1) {
			if !reSrcScript.MatchString(m) {
				t.Errorf("%s: script inline %s", p, m)
			}
		}
		if m := reAttributoOn.FindString(r.corpo); m != "" {
			t.Errorf("%s: attributo on…=: %s", p, m)
		}
		if reStyleTag.MatchString(r.corpo) {
			t.Errorf("%s: <style> nella pagina", p)
		}
		for _, m := range reSrcScript.FindAllStringSubmatch(r.corpo, -1) {
			a := b.vai("GET", m[1], nil, nil)
			if a.codice != 200 || a.h.Get("Content-Type") != "text/javascript; charset=utf-8" || a.h.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s: %s %d %q %q", p, m[1], a.codice, a.h.Get("Content-Type"), a.h.Get("X-Content-Type-Options"))
			}
		}
	}
	for _, p := range pagine {
		controlla(b, p)
	}
	a := nuovoBrowser(t, internaProva(&sondaFinta{pronto: true}, nessunRegistro))
	controlla(a, "/login")
	pub := nuovoBrowser(t, pubblicaProva(&sondaFinta{pronto: true}, nessunRegistro))
	controlla(pub, "/privacy")
}

// inventario: ADM-08
// La tavolozza salvata si applica ancora nella testa, prima del disegno, ma da un file: tema.js, sincrono (senza
// defer) e prima di </head>, con le tavolozze scure e la chiave negli attributi data-; il foglio delle tavolozze è
// temi.css; il worker si registra da pwa.js. Gli asset hanno le righe dello script di prima.
func TestTemaEWorkerDaFile(t *testing.T) {
	b, _ := dentroCome(t, accounts.Titolare, nil)
	testa := testaDi(b.vai("GET", "/", nil, nil).corpo)
	tema := regexp.MustCompile(`<script src="(/assets/tema-[0-9a-f]{12}\.js)" data-scure="crepuscolo notte ambra" data-chiave="app-tema"></script>`).FindStringSubmatch(testa)
	pwa := regexp.MustCompile(`<script src="(/assets/pwa-[0-9a-f]{12}\.js)"></script>`).FindStringSubmatch(testa)
	temi := regexp.MustCompile(`<link rel="stylesheet" href="(/assets/temi-[0-9a-f]{12}\.css)">`).FindStringSubmatch(testa)
	if tema == nil || pwa == nil || temi == nil {
		t.Fatalf("la testa non collega tema.js, pwa.js o temi.css:\n%s", testa)
	}
	js := b.vai("GET", tema[1], nil, nil).corpo
	for _, s := range []string{
		`const DARK = (script.getAttribute("data-scure") || "").split(" ").filter(Boolean);`,
		`const KEY = script.getAttribute("data-chiave") || "app-tema";`,
		`if (id) { root.setAttribute("data-tema", id); } else { root.removeAttribute("data-tema"); }`,
		`root.setAttribute("data-theme", DARK.indexOf(id) !== -1 ? "dark" : "light");`,
		"apply(stored);",
	} {
		if !strings.Contains(js, s) {
			t.Errorf("tema.js non contiene %q", s)
		}
	}
	if !strings.Contains(b.vai("GET", pwa[1], nil, nil).corpo, `navigator.serviceWorker.register("/sw.js", { scope: "/" })`) {
		t.Error("pwa.js non registra il worker")
	}
	css := b.vai("GET", temi[1], nil, nil)
	if css.h.Get("Content-Type") != "text/css; charset=utf-8" || css.corpo != cssTemi() {
		t.Errorf("temi.css: %q", css.h.Get("Content-Type"))
	}
	// La pagina di accesso non ha la tavolozza ma registra il worker.
	a := nuovoBrowser(t, internaProva(&sondaFinta{pronto: true}, nessunRegistro))
	login := testaDi(a.vai("GET", "/login", nil, nil).corpo)
	if !strings.Contains(login, `<script src="`+percorsoAsset("pwa.js")+`"></script>`) || strings.Contains(login, "tema-") {
		t.Errorf("login:\n%s", login)
	}
}

// inventario: ACC-18, ADM-22
// Le mani che erano negli attributi on…= passano da app.js: il ruolo che si manda da solo al cambio, la conferma
// della disattivazione, «←» dell'anteprima. Il processore del microfono è un asset, non un blob: con script-src 'self'
// un blob: non partirebbe.
func TestManiDaAppJS(t *testing.T) {
	b, _ := dentroCome(t, accounts.Titolare, nil)
	js := assetDellaPagina(t, b, b.vai("GET", "/", nil, nil).corpo, "js", "text/javascript; charset=utf-8")
	m := regexp.MustCompile(`const PERCORSO_PROCESSORE = "(/assets/processore-audio-[0-9a-f]{12}\.js)"`).FindStringSubmatch(js)
	if m == nil || strings.Contains(js, "__PROCESSORE__") || strings.Contains(js, "new Blob([CODICE_PROCESSORE]") {
		t.Fatal("app.js senza l'indirizzo del processore")
	}
	for _, s := range []string{"contesto.audioWorklet.addModule(PERCORSO_PROCESSORE)", `closest("[data-invia-al-cambio]")`,
		`closest("[data-indietro]")`, "history.back()"} {
		if !strings.Contains(js, s) {
			t.Errorf("app.js non contiene %q", s)
		}
	}
	p := b.vai("GET", m[1], nil, nil)
	if p.codice != 200 || !strings.Contains(p.corpo, `registerProcessor("gestrip-registratore", Registratore)`) ||
		!strings.Contains(p.corpo, "class Registratore extends AudioWorkletProcessor") {
		t.Errorf("processore: %d", p.codice)
	}
	u, err := fs.ReadFile(filePagine, "pagine/utenti.html")
	if err != nil || !strings.Contains(string(u), `name="ruolo" data-invia-al-cambio>`) ||
		!strings.Contains(string(u), `data-confirm="Disattivare questo utente?">Disattiva</button>`) {
		t.Errorf("utenti: ruolo o conferma senza i segni per app.js (%v)", err)
	}
	c, err := fs.ReadFile(filePagine, "pagine/pagina_cliente.html")
	if err != nil || !strings.Contains(string(c), `id="fab-back" class="gs-fab gs-fab-left" data-indietro title="Indietro"`) {
		t.Errorf("pagina del cliente: «←» senza il segno per app.js (%v)", err)
	}
}

// inventario: ACC-18
// nosniff anche fuori dalle pagine: il 404, l'errore della query, il logo, le icone, il manifest, il worker, /healthz.
func TestNosniffDappertutto(t *testing.T) {
	a := nuovoBrowser(t, internaProva(&sondaFinta{pronto: true}, nessunRegistro))
	for _, p := range []string{"/non-esiste", "/login?x=%ff", "/branding/logo.jpg", "/branding/icon-192.png", "/manifest.webmanifest",
		"/sw.js", "/healthz", "/assets/nessuno.js"} {
		r := a.vai("GET", p, nil, nil)
		if got := r.h.Values("X-Content-Type-Options"); len(got) != 1 || got[0] != "nosniff" {
			t.Errorf("%s (%d): %q", p, r.codice, got)
		}
	}
	pub := nuovoBrowser(t, pubblicaProva(&sondaFinta{pronto: true}, nessunRegistro))
	for _, p := range []string{"/non-esiste", "/branding/logo.jpg", "/healthz"} {
		r := pub.vai("GET", p, nil, nil)
		if got := r.h.Values("X-Content-Type-Options"); len(got) != 1 || got[0] != "nosniff" {
			t.Errorf("pubblica %s (%d): %q", p, r.codice, got)
		}
	}
}

// inventario: ACC-18
// La CSP nuova vale solo per le risposte HTML (giro 200a): un PDF, un CSV, un'immagine o un JSON che passano da Pagina
// tengono quella di put_secure_browser_headers dello standalone, perché in Chrome ed Edge object-src 'none' su un PDF
// può dare la pagina bianca del visore. HTML scritto senza Content-Type (lo indovina net/http) conta come HTML. Il
// controllore della risposta (scadenze dei caricamenti) arriva ancora alla connessione.
func TestCSPSoloSulleRisposteHTML(t *testing.T) {
	casi := []struct {
		nome, tipo, corpo string
		codice            int
		csp               string
	}{
		{"pdf", "application/pdf", "%PDF-1.7\n", 200, cspStandalone},
		{"csv", "text/csv; charset=utf-8", "a;b\r\n", 200, cspStandalone},
		{"png", "image/png", "\x89PNG\r\n\x1a\n", 200, cspStandalone},
		{"json", "application/json", "{}", 200, cspStandalone},
		{"testo", "text/plain; charset=utf-8", "Riparazione non disponibile", 404, cspStandalone},
		{"html", "text/html; charset=utf-8", "<!DOCTYPE html><p>x", 200, cspPagine},
		{"html 422", "text/html; charset=utf-8", "<!DOCTYPE html><p>x", 422, cspPagine},
		{"html indovinato", "", "<!DOCTYPE html><html><p>x", 200, cspPagine},
		// Prove di mutazione della slice 200: il tipo si legge senza badare a maiuscole e spazi, e deve cominciare con
		// text/html (un tipo che contiene solo «html» non è una pagina).
		{"html maiuscolo", "Text/HTML; charset=utf-8", "<!DOCTYPE html><p>x", 200, cspPagine},
		{"html con spazio", " text/html", "<!DOCTYPE html><p>x", 200, cspPagine},
		{"xhtml", "application/xhtml+xml", "<html xmlns=\"http://www.w3.org/1999/xhtml\"/>", 200, cspStandalone},
		{"redirect", "", "", 302, cspStandalone},
	}
	for _, c := range casi {
		rec := httptest.NewRecorder()
		Pagina(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.tipo != "" {
				w.Header().Set("Content-Type", c.tipo)
			}
			if c.codice != 200 {
				w.WriteHeader(c.codice)
			}
			_, _ = io.WriteString(w, c.corpo)
		})).ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
		if got := rec.Header().Values("Content-Security-Policy"); len(got) != 1 || got[0] != c.csp {
			t.Errorf("%s: CSP %q", c.nome, got)
		}
		if rec.Code != c.codice || rec.Body.String() != c.corpo {
			t.Errorf("%s: %d %q", c.nome, rec.Code, rec.Body.String())
		}
	}
	// Il controllore della risposta passa dall'involucro (Unwrap): le scadenze si spostano ancora.
	srv := httptest.NewServer(Pagina(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Minute)); err != nil {
			t.Errorf("scadenza: %v", err)
		}
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = io.WriteString(w, "%PDF")
	})))
	defer srv.Close()
	r, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.Header.Get("Content-Security-Policy") != cspStandalone {
		t.Errorf("server: %q", r.Header.Get("Content-Security-Policy"))
	}
}

// Un PDF vero dell'app (l'etichetta della busta) ha la CSP dello standalone, la scheda della busta quella nuova.
func TestCSPDelPDFEDellaPagina(t *testing.T) {
	h, d, o := facciaConBusteE(t, nil, indirizzoPubblicoProva)
	id := strconv.FormatInt(bustaScheda(t, d, o, nil), 10)
	b := titolareDentro(t, h)
	if r := b.vai("GET", percorsoEtichetta(id), nil, nil); r.codice != 200 || !unaVolta(r, "Content-Security-Policy", cspStandalone) {
		t.Errorf("etichetta: %d %q", r.codice, r.h.Values("Content-Security-Policy"))
	}
	if r := b.vai("GET", "/repairs/"+id, nil, nil); r.codice != 200 || !unaVolta(r, "Content-Security-Policy", cspPagine) {
		t.Errorf("scheda: %d %q", r.codice, r.h.Values("Content-Security-Policy"))
	}
}

// Nella pagina della firma le misure fisse (altezza del riquadro, touch-action del canvas, pulsanti alti) sono classi
// di app.css, non attributi style (giro 200a): negli attributi restano solo i colori scelti dal titolare e i campioni
// delle tavolozze. Il foglio ha le regole con i valori di prima.
func TestFirmaSenzaStiliNegliAttributi(t *testing.T) {
	m, err := fs.ReadFile(filePagine, "pagine/firma.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m), "style=") {
		t.Error("firma.html ha ancora attributi style")
	}
	css := string(leggiStatico("app.css"))
	for _, r := range []string{
		".firma-pad-cornice { height: 45vh; min-height: 14rem; }",
		".firma-pad-tela { width: 100%; height: 100%; touch-action: none; }",
		".firma-campo-alto { min-height: 44px; font-size: 16px; }",
		".firma-comando { min-height: 48px; }",
		".firma-comando-link { min-height: 48px; line-height: 48px; }",
	} {
		if !strings.Contains(css, r) {
			t.Errorf("app.css senza %q", r)
		}
	}
}
