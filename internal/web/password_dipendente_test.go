package web

import (
	"net/url"
	"strings"
	"testing"
)

// inventario: ACC-07, ACC-09, ACC-10
// Il dipendente che dimentica la password (slice 251, voce 36), come lo racconta il cap. 14 del manuale: il titolare
// disattiva l'account e invita di nuovo la stessa email; il dipendente apre il link, sceglie la password ed entra. La
// password e la sessione di prima non valgono più; l'account di prima resta fra i disattivati.
func TestDipendenteDimenticaLaPassword(t *testing.T) {
	const email, pwNuova = "banco@esempio.it", "una password nuova"
	h, d, _ := facciaConInviti(t, contiBase, indirizzoProva)
	vecchio := nuovoBrowser(t, h)
	if r := vecchio.prova(email, pwProva); !redirectA(r, "/") {
		t.Fatalf("accesso con la password di prima: %d", r.codice)
	}
	idVecchio := idDi(t, d, email)

	b := titolareDentro(t, h)
	b.vai("GET", "/settings/utenti", nil, nil)
	if r := b.vai("POST", "/settings/utenti/invita", formInvito(b, email, "", "dipendente"), nil); reLinkInvito.MatchString(r.corpo) ||
		!strings.Contains(r.corpo, "Questa email è già registrata su un account.") {
		t.Errorf("invito prima di disattivare: %d", r.codice)
	}
	b.vai("GET", "/settings/utenti", nil, nil)
	if r := b.vai("POST", "/settings/utenti/"+idVecchio+"/disattiva", url.Values{"_csrf_token": {b.token}}, nil); !redirectA(r, "/settings/utenti") {
		t.Fatalf("disattiva: %d %q", r.codice, r.location)
	}
	b.vai("GET", "/settings/utenti", nil, nil)
	r := b.vai("POST", "/settings/utenti/invita", formInvito(b, email, "", "dipendente"), nil)
	m := reLinkInvito.FindStringSubmatch(r.corpo)
	if r.codice != 200 || m == nil {
		t.Fatalf("invito della stessa email: %d", r.codice)
	}

	nuovo := nuovoBrowser(t, h)
	nuovo.vai("GET", "/login", nil, nil)
	if r := nuovo.vai("POST", "/invito/"+m[1], url.Values{"_csrf_token": {nuovo.token}, "password[password]": {pwNuova},
		"password[password_confirmation]": {pwNuova}}, nil); !redirectA(r, "/login") {
		t.Fatalf("scelta della password: %d %q", r.codice, r.location)
	}
	if r := nuovo.prova(email, pwNuova); !redirectA(r, "/") {
		t.Fatalf("accesso con la password nuova: %d %q", r.codice, r.location)
	}
	if r := nuovo.vai("GET", "/", nil, nil); r.codice != 200 {
		t.Errorf("la lista dopo l'accesso: %d", r.codice)
	}
	if r := vecchio.vai("GET", "/", nil, nil); !redirectA(r, "/login") {
		t.Errorf("la sessione di prima vale ancora: %d", r.codice)
	}
	if r := nuovoBrowser(t, h).prova(email, pwProva); redirectA(r, "/") {
		t.Error("si entra ancora con la password di prima")
	}
	if n := contaRighe(t, d, `SELECT count(*) FROM utenti WHERE email = '`+email+`' AND (attivo = 0) = (id = `+idVecchio+`)`); n != 2 {
		t.Errorf("%d account come attesi, 2: quello di prima disattivato e uno nuovo attivo", n)
	}
	b.vai("GET", "/settings/utenti", nil, nil)
	if r := b.vai("GET", "/settings/utenti", nil, nil); !strings.Contains(r.corpo, "Mostra disattivati (2)") {
		t.Error("l'account di prima non è fra i disattivati")
	}
}
