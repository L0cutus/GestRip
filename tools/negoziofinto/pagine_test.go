package main

import (
	"log/slog"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
	"github.com/L0cutus/gestrip/internal/web"
)

func pagine(t *testing.T, d *db.DB, a *media.Archivio, o clock.Orologio, password string) {
	chiavi, err := d.SottoChiaviDiServe(t.Context(), o)
	controlla(t, err)
	dep := web.Dipendenze{
		Registro: slog.New(slog.DiscardHandler), Orologio: o, ChiaveSessione: chiavi.Sessione, ChiaveCSRF: chiavi.CSRF, ChiaveGalleria: chiavi.Galleria,
		Limiti: ratelimit.Nuovo(o), Audit: audit.Nuovo(d, o),
		Utenti: accounts.NuoviUtenti(d, o), Inviti: accounts.NuoviInviti(d, o),
		PrimoTitolare: accounts.NuovoPrimoTitolare(d, o), Recupero: accounts.NuovoRecupero(d, o),
		Buste: buste.Nuove(d, o).ConFoto(a, normalizzatore{}), Vendite: vendite.Nuove(d, o).ConFoto(a, normalizzatore{}),
	}
	interna, err := web.Interna(dep)
	controlla(t, err)
	pubblica, err := web.Pubblica(dep)
	controlla(t, err)
	login := httptest.NewRecorder()
	interna.ServeHTTP(login, httptest.NewRequest("GET", "/login", nil))
	token := regexp.MustCompile(`name="csrf-token" content="([^"]+)"`).FindStringSubmatch(login.Body.String())
	if login.Code != 200 || token == nil {
		t.Fatal("pagina di accesso non disponibile")
	}
	form := url.Values{"_csrf_token": {token[1]}, "user[email]": {dipendente}, "user[password]": {password}}
	req := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range login.Result().Cookies() {
		req.AddCookie(c)
	}
	accesso := httptest.NewRecorder()
	interna.ServeHTTP(accesso, req)
	if accesso.Header().Get("Location") != "/" {
		t.Fatalf("accesso fallito, HTTP %d", accesso.Code)
	}
	percorsi := []string{"/", "/sales", "/settings/anagrafiche", "/handovers", "/handovers/history"}
	percorsi = append(percorsi, testi(t, d, "SELECT '/repairs/'||id FROM buste")...)
	percorsi = append(percorsi, testi(t, d, "SELECT '/sales/'||id FROM vendite")...)
	percorsi = append(percorsi, testi(t, d, "SELECT '/handovers/'||id FROM consegne_artigiani WHERE chiusa_il IS NULL")...)
	for _, p := range percorsi {
		req := httptest.NewRequest("GET", p, nil)
		for _, c := range accesso.Result().Cookies() {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		interna.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Errorf("%s HTTP %d", p, w.Code)
		}
	}
	for i, token := range testi(t, d, "SELECT token_pubblico FROM buste ORDER BY id") {
		w := httptest.NewRecorder()
		pubblica.ServeHTTP(w, httptest.NewRequest("GET", "/r/"+token, nil))
		if w.Code != 200 {
			t.Errorf("pagina cliente %d HTTP %d", i+1, w.Code)
		}
	}
}
