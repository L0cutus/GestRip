package web

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

// Slice 295 (D-307): le pagine che si vedono prima di entrare hanno il riquadro .accesso in ogni variante, il pulsante
// principale e l'errore con le classi del foglio, e i moduli con gli stessi campi di prima.
func TestAspettoPrimaDellAccesso(t *testing.T) {
	campi := regexp.MustCompile(`(?s)<form .*?>|<input .*?>|<button.*?</button>|<a .*?</a>`)
	const csrf = `<input name="_csrf_token" type="hidden" value="gettone">`
	const bottone = `<button class="gs-btn-applica">`
	due := func(nome string) []string {
		return []string{`<input name="` + nome + `[password]" value="" type="password" required autocomplete="new-password">`,
			`<input name="` + nome + `[password_confirmation]" value="" type="password" required autocomplete="new-password">`}
	}
	for _, c := range []struct {
		pagina, errore string // errore: l'id del paragrafo, se la pagina ne ha uno
		dati           any
		etichette      []string
		modulo         []string
	}{
		{"configura", "setup-error", datiConfigura{Codice: "abc", Email: "a@esempio.it", Errore: "Guasto.", Minimo: 12},
			[]string{"<label>Email <input", "<label>Password (almeno 12 caratteri) <input", "<label>Ripeti la password <input"},
			append(append([]string{`<form action="/configura/abc" method="post" id="setup-form">`, csrf,
				`<input name="user[email]" value="a@esempio.it" type="email" required autocomplete="username">`}, due("user")...), bottone+"Crea il titolare</button>")},
		{"configura_non_valido", "", nil, nil, nil},
		{"login", "", nil, []string{`<label for="email">Email</label>`, `<label for="password">Password</label>`}, []string{`<form action="/login" method="post">`, csrf,
			`<input id="email" type="email" name="user[email]" value="" required autocomplete="username">`,
			`<input id="password" type="password" name="user[password]" value="" required autocomplete="current-password">`, bottone + "Accedi</button>",
			`<a href="/reset-request" id="forgot-password">Password dimenticata?</a>`}},
		{"invito", "invitation-error", datiInvito{Link: "abc", Email: "a@esempio.it", Errore: "Guasto.", Minimo: 12},
			[]string{"<label>Password (almeno 12 caratteri) <input", "<label>Ripeti la password <input"},
			append(append([]string{`<form action="/invito/abc" method="post">`, csrf}, due("password")...), bottone+"Attiva l'accesso</button>")},
		{"invito_non_valido", "", nil, nil, nil},
		{"reset_richiesta", "", datiReset{Minuti: 30}, nil, []string{`<form action="/reset-request" method="post" id="reset-request-form">`, csrf, bottone + "Invia link reset</button>",
			`<a href="/login">← Torna al login</a>`}},
		{"reset_richiesta", "", datiReset{Inviata: true, Minuti: 30}, nil, []string{`<a href="/login">← Torna al login</a>`}},
		{"reset_nuova", "reset-error", datiReset{Token: "abc", Email: "a@esempio.it", Errore: "Guasto.", Minimo: 12},
			[]string{"<label>Nuova password (almeno 12 caratteri) <input", "<label>Conferma password <input"},
			append(append([]string{`<form action="/reset/abc" method="post">`, csrf}, due("password")...), bottone+"Salva nuova password</button>")},
		{"reset_non_valido", "", nil, nil, []string{`<a href="/reset-request" class="gs-btn-nuova">Richiedi nuovo link</a>`}},
	} {
		var b bytes.Buffer
		if err := pagine.ExecuteTemplate(&b, c.pagina, datiPagina{Token: "gettone", Dati: c.dati}); err != nil {
			t.Fatal(c.pagina, err)
		}
		h := b.String()
		contiene(t, c.pagina, h, `<main class="gs-page accesso">`, `<p class="accesso-marchio">GestRip</p>`)
		contiene(t, c.pagina, h, c.etichette...)
		if c.errore != "" {
			contiene(t, c.pagina, h, `<p id="`+c.errore+`" class="flash flash-errore">Guasto.</p>`)
		}
		if a, v := strings.Join(campi.FindAllString(h, -1), "\n"), strings.Join(c.modulo, "\n"); a != v {
			t.Errorf("%s, modulo:\n%s\nvoluto:\n%s", c.pagina, a, v)
		}
	}
	css := string(leggiStatico("app.css"))
	contiene(t, "app.css", css, ".accesso label { display: block;", `.accesso input:not([type="hidden"]) { display: block; width: 100%; min-height: 2.75rem;`,
		"@media (prefers-color-scheme: dark) {\n  :root:has(.accesso) { color-scheme: dark;")
}
