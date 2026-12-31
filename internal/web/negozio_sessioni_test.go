package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// La sezione «Accessi all'installazione» della pagina «Impostazioni del negozio» e POST /settings/sessions/terminate-all
// (negozio.go, slice 173, ACC-12), come la sezione #installation-sessions di ShopLive, SessionController.terminate_all e
// session_revocation_test.exs dello standalone (go-baseline): un modulo normale con il CSRF e la conferma; riuscito,
// tutte le sessioni dell'installazione cadono (anche questa), i cookie della faccia interna si rifanno vuoti e si va a
// /login con «Sessioni terminate. Ogni utente deve rifare il login.»; rifiutato, /settings/shop con «Sessioni non
// terminate: riprova dopo un nuovo accesso.». Dati inventati.

const rottaTerminaSessioni = "/settings/sessions/terminate-all"

// utentiAvvolti è Utenti con TerminaSessioni preceduta da prima (il ruolo cambiato fra il controllo della sessione e
// la scrittura) e seguita da dopo, se c'è.
type utentiAvvolti struct {
	Utenti
	prima, dopo func()
}

func (u utentiAvvolti) TerminaSessioni(ctx context.Context, chi accounts.Utente, c audit.Contesto) (int64, error) {
	u.prima()
	n, err := u.Utenti.TerminaSessioni(ctx, chi, c)
	if u.dopo != nil {
		u.dopo()
	}
	return n, err
}

// facciaSessioni è facciaConBuste (account e buste veri sullo stesso database) con gli account avvolti da avvolgi.
func facciaSessioni(t *testing.T, avvolgi func(Utenti, *db.DB) Utenti) (http.Handler, *db.DB) {
	t.Helper()
	d, err := db.Apri(conModello(t, filepath.Join(t.TempDir(), "gestrip.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 10, 31, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	inserisciConti(t, d, contiBase)
	var u Utenti = accounts.NuoviUtenti(d, o)
	if avvolgi != nil {
		u = avvolgi(u, d)
	}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, u)
	dd.Orologio, dd.Limiti = o, ratelimit.Nuovo(o)
	dd.Buste = buste.Nuove(d, o)
	dd.Inviti, dd.IndirizzoInterno = accounts.NuoviInviti(d, o), indirizzoProva
	dd.IndirizzoPubblico, dd.Configurazione = indirizzoPubblicoProva, configProva
	return mustInterna(t, dd), d
}

func righeSessioniTerminate(t *testing.T, d *db.DB) []string {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT attore || '|' || risorsa || '|' || id_risorsa || '|' || esito || '|' || dati FROM eventi_audit WHERE azione = 'sessions.terminated_all' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rr.Close()
	var out []string
	for rr.Next() {
		var s string
		if err := rr.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func versioniSessione(t *testing.T, d *db.DB) string {
	t.Helper()
	var s string
	if err := d.Lettura.QueryRow(`SELECT group_concat(versione_sessione, ' ') FROM (SELECT versione_sessione FROM utenti ORDER BY id)`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// istantaneaFuoriDagliAccount è il contenuto di ogni tabella tranne gli account e il registro: le buste con i loro
// link, gli inviti, i link del reset… Una «chiudi tutte» non deve cambiarne niente.
func istantaneaFuoriDagliAccount(t *testing.T, d *db.DB) string {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT IN ('utenti', 'eventi_audit', 'sqlite_sequence') ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var tabelle []string
	for rr.Next() {
		var n string
		if err := rr.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tabelle = append(tabelle, n)
	}
	_ = rr.Close()
	var b strings.Builder
	for _, tab := range tabelle {
		righe, err := d.Lettura.Query(`SELECT * FROM "` + tab + `"`)
		if err != nil {
			t.Fatal(err)
		}
		colonne, _ := righe.Columns()
		for righe.Next() {
			v := make([]any, len(colonne))
			p := make([]any, len(colonne))
			for i := range v {
				p[i] = &v[i]
			}
			if err := righe.Scan(p...); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&b, "%s %v\n", tab, v)
		}
		_ = righe.Close()
	}
	return b.String()
}

// cookieDi è il valore del cookie nome nei Set-Cookie della risposta, e se c'è.
func cookieDi(r risposta, nome string) (*http.Cookie, bool) {
	for _, v := range r.h.Values("Set-Cookie") {
		if c, err := http.ParseSetCookie(v); err == nil && c.Name == nome {
			return c, true
		}
	}
	return nil, false
}

// inventario: ACC-12
// La sezione è l'ultima della pagina, dopo «Colori della barra», con il titolo e la frase dello standalone, un modulo
// normale verso la rotta con il token CSRF e il pulsante con la domanda di conferma (data-confirm).
func TestPaginaNegozioAccessi(t *testing.T) {
	h, _ := facciaSessioni(t, nil)
	b := titolareDentro(t, h)
	r := b.vai("GET", rottaNegozio, nil, nil)
	if r.codice != 200 {
		t.Fatalf("pagina %d", r.codice)
	}
	contiene(t, "sezione", r.corpo, `<section id="installation-sessions" class="negozio-sezione">`+"\n"+`<h2>Accessi all'installazione</h2>`+"\n"+
		`<p class="blocco-piccolo">Disconnette tutti i dispositivi, compreso questo. Ogni utente deve rifare il login.</p>`+"\n"+
		`<form id="terminate-sessions-form" action="/settings/sessions/terminate-all" method="post">`+"\n"+
		`<input name="_csrf_token" type="hidden" value="`+b.token+`">`+"\n"+
		`<button id="terminate-sessions" type="submit" data-confirm="Terminare tutte le sessioni, compresa questa? Ogni utente dovrà rifare il login.">Termina tutte le sessioni</button>`+"\n"+
		`</form>`+"\n"+`</section>`)
	if i, j := strings.Index(r.corpo, `id="appearance-form"`), strings.Index(r.corpo, `id="terminate-sessions-form"`); !(0 < i && i < j) {
		t.Errorf("ordine: colori %d, accessi %d", i, j)
	}
}

// inventario: ACC-12
// Due browser del titolare e uno del dipendente: il POST del primo porta a /login con il messaggio (una volta sola), il
// cookie di sessione rifatto senza accesso e senza Max-Age, il segreto CSRF nuovo; alla richiesta dopo tutti e tre sono
// fuori, anche sulle azioni; le versioni di tutti gli account salgono, una riga «sessions.terminated_all» con il numero
// di account; il login di nuovo funziona con la stessa password. Le buste con i loro link e gli inviti aperti restano.
func TestTerminaTutteLeSessioni(t *testing.T) {
	h, d := facciaSessioni(t, nil)
	primo, secondo, banco := titolareDentro(t, h), titolareDentro(t, h), dipendenteDentro(t, h)
	primo.vai("GET", "/nuova", nil, nil)
	if r := primo.vai("POST", "/nuova", bustaProva(primo), nil); r.codice != http.StatusFound {
		t.Fatalf("busta: %d", r.codice)
	}
	primo.vai("GET", "/settings/utenti", nil, nil)
	if r := primo.vai("POST", "/settings/utenti/invita", url.Values{"_csrf_token": {primo.token}, "user[email]": {"nuova@esempio.it"},
		"user[role]": {"dipendente"}}, nil); r.codice >= 400 {
		t.Fatalf("invito: %d", r.codice)
	}
	if contaRighe(t, d, `SELECT count(*) FROM inviti_utenti`) != 1 || contaRighe(t, d, `SELECT count(*) FROM buste`) != 1 {
		t.Fatal("manca l'invito o la busta")
	}
	fuori := istantaneaFuoriDagliAccount(t, d)
	var hash string
	if err := d.Lettura.QueryRow(`SELECT group_concat(coalesce(hash_password, '-'), ',') FROM utenti`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	secondo.vai("GET", "/nuova", nil, nil)
	banco.vai("GET", "/nuova", nil, nil)
	primo.vai("GET", rottaNegozio, nil, nil)
	csrfPrima := csrfDelBrowser(t, primo)
	r := primo.vai("POST", rottaTerminaSessioni, url.Values{"_csrf_token": {primo.token}}, nil)
	if !redirectA(r, "/login") {
		t.Fatalf("terminate-all: %d %q", r.codice, r.location)
	}
	s, ok := cookieDi(r, "__Host-gestrip_sessione_interna")
	if !ok || s.MaxAge != 0 || s.Value == "" {
		t.Errorf("cookie di sessione: %+v", s)
	}
	if c, ok := cookieDi(r, nomeCookieCSRF(t, primo)); !ok || c.Value == csrfPrima {
		t.Errorf("segreto CSRF non rinnovato: %+v", c)
	}
	l := primo.vai("GET", "/login", nil, nil)
	contiene(t, "login", l.corpo, `<div role="status" class="flash flash-info">Sessioni terminate. Ogni utente deve rifare il login.</div>`)
	if l2 := primo.vai("GET", "/login", nil, nil); strings.Contains(l2.corpo, "Sessioni terminate") {
		t.Error("il messaggio resta")
	}
	// Gli altri due mandano un modulo della pagina aperta prima (token valido): la sessione è già chiusa.
	for nome, b := range map[string]*browser{"primo": primo, "secondo": secondo, "dipendente": banco} {
		if r := b.vai("POST", "/nuova", bustaProva(b), nil); !redirectA(r, "/login") {
			t.Errorf("%s: POST /nuova %d %q", nome, r.codice, r.location)
		}
		if r := b.vai("GET", "/", nil, nil); !redirectA(r, "/login") {
			t.Errorf("%s: GET / %d %q", nome, r.codice, r.location)
		}
	}
	if v := versioniSessione(t, d); v != "1 1 1 1 1" {
		t.Errorf("versioni %s", v)
	}
	if righe := righeSessioniTerminate(t, d); len(righe) != 1 || righe[0] != `titolare@esempio.it|installation|sessions|ok|{"accounts":5}` {
		t.Errorf("registro %q", righe)
	}
	if dopo := istantaneaFuoriDagliAccount(t, d); dopo != fuori {
		t.Errorf("cambiato fuori dagli account:\n%s\nprima:\n%s", dopo, fuori)
	}
	var hashDopo string
	if err := d.Lettura.QueryRow(`SELECT group_concat(coalesce(hash_password, '-'), ',') FROM utenti`).Scan(&hashDopo); err != nil || hashDopo != hash {
		t.Errorf("password cambiate: %v", err)
	}
	nuovo := titolareDentro(t, h)
	if r := nuovo.vai("GET", "/", nil, nil); r.codice != 200 {
		t.Errorf("dopo un login nuovo: %d", r.codice)
	}
	dipendenteDentro(t, h)
}

// csrfDelBrowser è il valore del cookie del segreto CSRF che il browser ha adesso.
func csrfDelBrowser(t *testing.T, b *browser) string {
	t.Helper()
	u, _ := url.Parse(b.srv.URL)
	for _, c := range b.c.Jar.Cookies(u) {
		if c.Name == nomeCookieCSRF(t, b) {
			return c.Value
		}
	}
	t.Fatal("manca il cookie CSRF")
	return ""
}

// nomeCookieCSRF è il nome del cookie del segreto: quello che non è la sessione.
func nomeCookieCSRF(t *testing.T, b *browser) string {
	t.Helper()
	u, _ := url.Parse(b.srv.URL)
	for _, c := range b.c.Jar.Cookies(u) {
		if c.Name != "__Host-gestrip_sessione_interna" {
			return c.Name
		}
	}
	t.Fatal("manca il cookie CSRF")
	return ""
}

// inventario: ACC-12
// Il doppio invio dalla stessa pagina: il secondo POST parte con i cookie di prima (il browser non ha ancora la
// risposta del primo) e trova la sessione già chiusa, quindi va a /login come una richiesta senza accesso; le versioni
// salgono una volta sola, una riga sola. Senza token CSRF: 403, niente scritto.
func TestTerminaSessioniDoppioInvio(t *testing.T) {
	h, d := facciaSessioni(t, nil)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	if r := b.vai("POST", rottaTerminaSessioni, url.Values{}, nil); r.codice != http.StatusForbidden {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	if v := versioniSessione(t, d); v != "0 0 0 0" {
		t.Errorf("versioni dopo il 403: %s", v)
	}
	u, _ := url.Parse(b.srv.URL)
	vecchi := b.c.Jar.Cookies(u)
	if r := b.vai("POST", rottaTerminaSessioni, url.Values{"_csrf_token": {b.token}}, nil); !redirectA(r, "/login") {
		t.Fatalf("primo invio: %d %q", r.codice, r.location)
	}
	for _, c := range vecchi {
		c.Path, c.Secure = "/", true
	}
	b.c.Jar.SetCookies(u, vecchi)
	if r := b.vai("POST", rottaTerminaSessioni, url.Values{"_csrf_token": {b.token}}, nil); !redirectA(r, "/login") {
		t.Errorf("secondo invio: %d %q", r.codice, r.location)
	}
	if v := versioniSessione(t, d); v != "1 1 1 1" {
		t.Errorf("versioni %s", v)
	}
	if righe := righeSessioniTerminate(t, d); len(righe) != 1 {
		t.Errorf("registro %q", righe)
	}
}

// inventario: ACC-12
// Il titolare declassato fra il controllo della sessione e la scrittura: la condizione dentro la UPDATE lo ferma,
// /settings/shop con «Sessioni non terminate: riprova dopo un nuovo accesso.», niente scritto, nessuna riga, il segreto
// CSRF resta.
func TestTerminaSessioniTitolareDeclassato(t *testing.T) {
	h, d := facciaSessioni(t, func(u Utenti, d *db.DB) Utenti {
		return utentiAvvolti{Utenti: u, prima: func() {
			_, _ = d.Scrittura.Exec(`INSERT INTO utenti (email, ruolo, attivo, hash_password, creato_il, aggiornato_il) VALUES ('altra@esempio.it', 'titolare', 1, 'x', '2026-10-30T09:00:00.000000Z', '2026-10-30T09:00:00.000000Z')`)
			_, _ = d.Scrittura.Exec(`UPDATE utenti SET ruolo = 'dipendente' WHERE email = 'titolare@esempio.it'`)
		}}
	})
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	r := b.vai("POST", rottaTerminaSessioni, url.Values{"_csrf_token": {b.token}}, nil)
	if !redirectA(r, rottaNegozio) {
		t.Fatalf("declassato: %d %q", r.codice, r.location)
	}
	if _, ok := cookieDi(r, nomeCookieCSRF(t, b)); ok {
		t.Error("il rifiuto rinnova il segreto CSRF")
	}
	if v := versioniSessione(t, d); v != "0 0 0 0 0" {
		t.Errorf("versioni %s", v)
	}
	if righe := righeSessioniTerminate(t, d); len(righe) != 0 {
		t.Errorf("registro %q", righe)
	}
	// Adesso è dipendente: la pagina del titolare lo manda alla home, e «Operazione riservata al titolare.» prende il
	// posto del messaggio del rifiuto, come put_flash di require_owner/2 nello standalone.
	p := b.vai("GET", rottaNegozio, nil, nil)
	if !redirectA(p, "/") {
		t.Errorf("pagina dopo: %d %q", p.codice, p.location)
	}
	home := b.vai("GET", "/", nil, nil)
	contiene(t, "home", home.corpo, `<div role="alert" class="flash flash-errore">`+msgSoloTitolareAtteso+`</div>`)
}

// inventario: ACC-12
// Il messaggio del rifiuto si vede sulla pagina: qui il ruolo cambia solo durante la scrittura e torna subito dopo,
// così la pagina dopo il redirect la vede ancora il titolare (una volta sola); niente scritto.
func TestTerminaSessioniRifiutoSullaPagina(t *testing.T) {
	h, d := facciaSessioni(t, func(u Utenti, d *db.DB) Utenti {
		return utentiAvvolti{Utenti: u, prima: func() {
			_, _ = d.Scrittura.Exec(`UPDATE utenti SET ruolo = 'dipendente' WHERE id = 1`)
		}, dopo: func() {
			_, _ = d.Scrittura.Exec(`UPDATE utenti SET ruolo = 'titolare' WHERE id = 1`)
		}}
	})
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	if r := b.vai("POST", rottaTerminaSessioni, url.Values{"_csrf_token": {b.token}}, nil); !redirectA(r, rottaNegozio) {
		t.Fatalf("rifiuto: %d %q", r.codice, r.location)
	}
	p := b.vai("GET", rottaNegozio, nil, nil)
	contiene(t, "pagina", p.corpo, `<div role="alert" class="flash flash-errore">Sessioni non terminate: riprova dopo un nuovo accesso.</div>`)
	if p2 := b.vai("GET", rottaNegozio, nil, nil); strings.Contains(p2.corpo, "Sessioni non terminate") {
		t.Error("il messaggio resta")
	}
	if v := versioniSessione(t, d); v != "0 0 0 0" {
		t.Errorf("versioni %s", v)
	}
	if righe := righeSessioniTerminate(t, d); len(righe) != 0 {
		t.Errorf("registro %q", righe)
	}
}

// inventario: ACC-12
// Se la riga del registro non si scrive la richiesta è un errore (l'eccezione di Repo.transaction nello standalone):
// 500, le versioni restano, la sessione di questo browser vale ancora.
func TestTerminaSessioniSenzaRegistro(t *testing.T) {
	h, d := facciaSessioni(t, nil)
	eseguiSQL(t, d, `CREATE TRIGGER blocca BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sessions.terminated_all' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	if r := b.vai("POST", rottaTerminaSessioni, url.Values{"_csrf_token": {b.token}}, nil); r.codice != http.StatusInternalServerError {
		t.Errorf("senza registro: %d %q", r.codice, r.location)
	}
	if v := versioniSessione(t, d); v != "0 0 0 0" {
		t.Errorf("versioni %s", v)
	}
	if r := b.vai("GET", rottaNegozio, nil, nil); r.codice != 200 {
		t.Errorf("sessione dopo: %d", r.codice)
	}
}
