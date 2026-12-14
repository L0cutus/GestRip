package accounts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// L'invio del link della password dimenticata (slice 174, ACC-13 e ACC-14): deliver/3 e notify_changed/2 di
// PasswordRecovery dello standalone a go-baseline, su un invio subito finto (quello vero è
// uscita.Coda.MandaSubitoAlNegozio, provato in internal/uscita con il bot finto e l'SMTP finto).

const internoProva = "https://negozio.esempio.ts.net:8443"

type mandatoFinto struct{ Canale, Oggetto, Testo string }

// invioFinto è ConsegnaSubito: registra ogni messaggio e risponde con l'esito del canale ("" accettato).
type invioFinto struct {
	mu      sync.Mutex
	esiti   map[string]string
	mandati []mandatoFinto
	// durante, se c'è, gira a ogni invio (lo stato del database nel momento dell'invio).
	durante func(canale string)
}

func (f *invioFinto) MandaSubitoAlNegozio(_ context.Context, canale, oggetto, testo string) string {
	if f.durante != nil {
		f.durante(canale)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mandati = append(f.mandati, mandatoFinto{canale, oggetto, testo})
	return f.esiti[canale]
}

func (f *invioFinto) tutti() []mandatoFinto {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]mandatoFinto(nil), f.mandati...)
}

// recuperoConInvio è il recupero con l'invio finto, l'indirizzo interno di prova e il lavoro in disparte fatto
// subito; reg è il registro del processo.
func recuperoConInvio(t *testing.T, esiti map[string]string) (*Recupero, *Utenti, *db.DB, *invioFinto, *bytes.Buffer) {
	t.Helper()
	r, u, d, _ := recuperoProva(t)
	f := &invioFinto{esiti: esiti}
	var reg bytes.Buffer
	r.ConInvio(f, internoProva, slog.New(slog.NewTextHandler(&reg, nil)))
	r.disparte = func(g func()) { g() }
	return r, u, d, f, &reg
}

var reLinkMandato = regexp.MustCompile(`\n` + regexp.QuoteMeta(internoProva) + `/reset/([A-Za-z0-9_-]{43})\n`)

// tokenDel è il token del link nel testo mandato.
func tokenDel(t *testing.T, testo string) string {
	t.Helper()
	m := reLinkMandato.FindStringSubmatch(testo)
	if m == nil {
		t.Fatalf("nessun link nel testo %q", testo)
	}
	return m[1]
}

func testoLinkTelegram(tok string) string {
	return "🔐 Reset password del titolare\nNegozio: Negozio\n\nLink valido 30 min, monouso:\n" + internoProva + "/reset/" + tok +
		"\n\nSe non hai richiesto il reset, ignora questo messaggio."
}

func testoLinkEmail(tok string) string {
	return "Reset della password del titolare per Negozio.\n\nLink valido 30 minuti, monouso:\n" + internoProva + "/reset/" + tok +
		"\n\nSe non hai richiesto il reset, ignora questa email."
}

func canaleDelLink(t *testing.T, d *db.DB) (canale string, revocato bool) {
	t.Helper()
	var c, rv any
	if err := d.Lettura.QueryRow(`SELECT canale, revocato_il FROM reset_password WHERE origine = 'pagina' ORDER BY id DESC LIMIT 1`).Scan(&c, &rv); err != nil {
		t.Fatal(err)
	}
	if c != nil {
		canale = c.(string)
	}
	return canale, rv != nil
}

// inventario: ACC-13
// Telegram per primo (deliver/3): il link sull'indirizzo della faccia interna (D-28), il testo dello standalone,
// «telegram» sulla riga del link, che resta aperto e vale, e la riga «ok» con il canale, senza il token.
func TestInvioDelLinkSuiCanali(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{})
	esito, err := r.RichiestaDallaPagina(ctx, "203.0.113.5")
	if err != nil || esito != "telegram" {
		t.Fatalf("esito %q %v", esito, err)
	}
	m := f.tutti()
	if len(m) != 1 || m[0].Canale != "telegram" || m[0].Oggetto != "" {
		t.Fatalf("mandati %+v", m)
	}
	tok := tokenDel(t, m[0].Testo)
	if m[0].Testo != testoLinkTelegram(tok) {
		t.Errorf("testo %q", m[0].Testo)
	}
	if c, rv := canaleDelLink(t, d); c != "telegram" || rv {
		t.Errorf("riga del link: canale %q revocato %v", c, rv)
	}
	if email, ok, err := r.AccountDel(ctx, tok); err != nil || !ok || email != "titolare@esempio.it" {
		t.Errorf("il link mandato non apre: %q %v %v", email, ok, err)
	}
	if got := ultimoEvento(t, d); got != `public|203.0.113.5|password_reset.requested|user|1|ok|{"channel":"telegram"}` {
		t.Errorf("registro: %q", got)
	}
}

// inventario: ACC-13
// Telegram rifiuta o non c'è: l'email, con l'oggetto e il testo dello standalone, «email» sulla riga del link.
// Il nome del negozio è quello del profilo (OnlineSales.shop_name/0).
func TestLinkPerEmailSeTelegramNonVa(t *testing.T) {
	for _, tg := range []string{"refused", "not_configured"} {
		r, _, d, f, _ := recuperoConInvio(t, map[string]string{"telegram": tg})
		esito, err := r.RichiestaDallaPagina(ctx, "203.0.113.5")
		if err != nil || esito != "email" {
			t.Fatalf("%s: esito %q %v", tg, esito, err)
		}
		m := f.tutti()
		if len(m) != 2 || m[0].Canale != "telegram" || m[1].Canale != "email" {
			t.Fatalf("%s: mandati %+v", tg, m)
		}
		tok := tokenDel(t, m[1].Testo)
		if m[1].Oggetto != "[Negozio] Reset password del titolare" || m[1].Testo != testoLinkEmail(tok) {
			t.Errorf("%s: email %q %q", tg, m[1].Oggetto, m[1].Testo)
		}
		if tokenDel(t, m[0].Testo) != tok {
			t.Errorf("%s: due link diversi nello stesso giro", tg)
		}
		if c, rv := canaleDelLink(t, d); c != "email" || rv {
			t.Errorf("%s: riga del link: canale %q revocato %v", tg, c, rv)
		}
		if got := ultimoEvento(t, d); got != `public|203.0.113.5|password_reset.requested|user|1|ok|{"channel":"email"}` {
			t.Errorf("%s: registro: %q", tg, got)
		}
	}
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{"telegram": "refused"})
	if _, err := d.Scrittura.Exec(`INSERT INTO profilo_negozio (nome, condizioni_garanzia, creato_il, aggiornato_il) VALUES ('Oreficeria Inventata', '', ?, ?)`, istante, istante); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RichiestaDallaPagina(ctx, "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	m := f.tutti()
	if !strings.Contains(m[0].Testo, "\nNegozio: Oreficeria Inventata\n") || m[1].Oggetto != "[Oreficeria Inventata] Reset password del titolare" ||
		!strings.HasPrefix(m[1].Testo, "Reset della password del titolare per Oreficeria Inventata.\n") {
		t.Errorf("nome del negozio: %+v", m)
	}
}

// inventario: ACC-13
// Nessun canale va: il link si annulla, la riga «failed» ha l'esito di ogni canale e «channel: none» (deliver/3);
// un canale spento (D-166) dà «not_configured» come un canale senza configurazione (lo dice l'invio).
func TestLinkSenzaCanaleCheVa(t *testing.T) {
	for _, c := range []struct{ tg, email, dati string }{
		{"not_configured", "not_configured", `{"channel":"none","email":"not_configured","telegram":"not_configured"}`},
		{"refused", "refused", `{"channel":"none","email":"refused","telegram":"refused"}`},
		{"not_configured", "refused", `{"channel":"none","email":"refused","telegram":"not_configured"}`},
	} {
		r, _, d, f, _ := recuperoConInvio(t, map[string]string{"telegram": c.tg, "email": c.email})
		esito, err := r.RichiestaDallaPagina(ctx, "203.0.113.5")
		if err != nil || esito != "no_channel" {
			t.Fatalf("%v: esito %q %v", c, esito, err)
		}
		if len(f.tutti()) != 2 {
			t.Errorf("%v: mandati %d", c, len(f.tutti()))
		}
		if can, rv := canaleDelLink(t, d); can != "" || !rv {
			t.Errorf("%v: riga del link: canale %q revocato %v", c, can, rv)
		}
		if got := ultimoEvento(t, d); got != `public|203.0.113.5|password_reset.requested|user|1|failed|`+c.dati {
			t.Errorf("%v: registro: %q", c, got)
		}
	}
}

// inventario: ACC-13
// D-167: senza indirizzo_interno la pagina non manda niente, il link si annulla e la riga «failed» ha
// «address: not_configured». Senza invio (un recupero senza canali) è come nessun canale configurato.
func TestLinkSenzaIndirizzoInterno(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{})
	r.ConInvio(f, "", nil)
	esito, err := r.RichiestaDallaPagina(ctx, "203.0.113.5")
	if err != nil || esito != "no_address" {
		t.Fatalf("esito %q %v", esito, err)
	}
	if len(f.tutti()) != 0 {
		t.Errorf("mandato senza indirizzo: %+v", f.tutti())
	}
	if can, rv := canaleDelLink(t, d); can != "" || !rv {
		t.Errorf("riga del link: canale %q revocato %v", can, rv)
	}
	if got := ultimoEvento(t, d); got != `public|203.0.113.5|password_reset.requested|user|1|failed|{"address":"not_configured","channel":"none"}` {
		t.Errorf("registro: %q", got)
	}
	// Senza invio ma con l'indirizzo: i due canali «not_configured».
	r.ConInvio(nil, internoProva, nil)
	if esito, err := r.RichiestaDallaPagina(ctx, "203.0.113.6"); err != nil || esito != "no_channel" {
		t.Fatalf("senza invio: esito %q %v", esito, err)
	}
	if got := ultimoEvento(t, d); got != `public|203.0.113.6|password_reset.requested|user|1|failed|{"channel":"none","email":"not_configured","telegram":"not_configured"}` {
		t.Errorf("senza invio: registro: %q", got)
	}
}

// inventario: ACC-13
// Il limite e l'assenza del titolare non mandano niente.
func TestLinkNonMandatoSenzaTitolareOOltreIlLimite(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{})
	for range 3 {
		if _, err := r.RichiestaDallaPagina(ctx, "203.0.113.5"); err != nil {
			t.Fatal(err)
		}
		r.o.(*clock.Finto).Sposta(resetRecente) // il link mandato non è più recente (D-192): la richiesta dopo conta
	}
	if esito, _ := r.RichiestaDallaPagina(ctx, "203.0.113.5"); esito != "rate_limited" || len(f.tutti()) != 3 {
		t.Errorf("oltre il limite: %q, mandati %d", esito, len(f.tutti()))
	}
	if _, err := d.Scrittura.Exec(`UPDATE utenti SET attivo = 0 WHERE ruolo = 'titolare'`); err != nil {
		t.Fatal(err)
	}
	if esito, _ := r.RichiestaDallaPagina(ctx, "203.0.113.9"); esito != "no_account" || len(f.tutti()) != 3 {
		t.Errorf("senza titolare: %q, mandati %d", esito, len(f.tutti()))
	}
}

// testoAvviso è il corpo di notify_changed/2 alle 09:15:07 UTC del 30/10/2026 (10:15 sull'orologio del negozio).
func testoAvviso(ip string) string {
	return "✅ Password del titolare cambiata\nNegozio: Negozio\nQuando: 30/10/2026 10:15\nIP: " + ip +
		"\n\nSe non sei stato tu, intervieni subito: chi l'ha cambiata ha avuto accesso a questo canale."
}

// inventario: ACC-14
// Dopo Reimposta l'avviso «password cambiata» va sul canale da cui è partito il link (notify_changed/2), dopo il
// commit (la password nuova è già scritta quando parte), con la riga password_reset.notice dell'attore «system».
func TestAvvisoPasswordCambiata(t *testing.T) {
	nuova := "una-password-nuova-lunga"
	for _, c := range []struct {
		esiti         map[string]string
		canale, esito string
		oggetto       string
	}{
		{map[string]string{}, "telegram", "ok", ""},
		{map[string]string{"telegram": "refused"}, "email", "ok", "[Negozio] Password del titolare cambiata"},
	} {
		r, u, d, f, _ := recuperoConInvio(t, c.esiti)
		if _, err := r.RichiestaDallaPagina(ctx, "203.0.113.5"); err != nil {
			t.Fatal(err)
		}
		tok := tokenDel(t, f.tutti()[len(f.tutti())-1].Testo)
		// L'avviso va solo sul canale del link, anche se l'altro andrebbe.
		f.esiti = map[string]string{c.canale: ""}
		var giaScritta bool
		f.durante = func(string) { _, giaScritta, _ = u.Autentica(ctx, "titolare@esempio.it", nuova) }
		prima := len(f.tutti())
		if err := r.Reimposta(ctx, tok, nuova, nuova, "203.0.113.7"); err != nil {
			t.Fatal(err)
		}
		m := f.tutti()[prima:]
		if len(m) != 1 || m[0].Canale != c.canale || m[0].Oggetto != c.oggetto || m[0].Testo != testoAvviso("203.0.113.7") {
			t.Fatalf("%s: avviso %+v", c.canale, m)
		}
		if !giaScritta {
			t.Errorf("%s: l'avviso è partito prima del commit", c.canale)
		}
		if got := ultimoEvento(t, d); got != `system|203.0.113.7|password_reset.notice|installation|password|ok|{"channel":"`+c.canale+`"}` {
			t.Errorf("%s: registro: %q", c.canale, got)
		}
	}
}

// inventario: ACC-14
// Un avviso non preso dà «failed»; un link della console (D-04) non ha un canale da avvisare; senza IP «?»; una
// reimpostazione rifiutata non avvisa nessuno.
func TestAvvisoPasswordCambiataCasi(t *testing.T) {
	nuova := "una-password-nuova-lunga"
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{})
	if _, err := r.RichiestaDallaPagina(ctx, "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	tok := tokenDel(t, f.tutti()[0].Testo)
	if err := r.Reimposta(ctx, tok, nuova, nuova+"x", "203.0.113.7"); err == nil || len(f.tutti()) != 1 {
		t.Fatalf("rifiutata: %v, mandati %d", err, len(f.tutti()))
	}
	f.esiti = map[string]string{"telegram": "refused"}
	if err := r.Reimposta(ctx, tok, nuova, nuova, ""); err != nil {
		t.Fatal(err)
	}
	m := f.tutti()
	if len(m) != 2 || m[1].Canale != "telegram" || m[1].Testo != testoAvviso("?") {
		t.Fatalf("avviso %+v", m)
	}
	if got := ultimoEvento(t, d); got != `system|-|password_reset.notice|installation|password|failed|{"channel":"telegram"}` {
		t.Errorf("registro: %q", got)
	}
	tokConsole, _, _, err := r.LinkDallaConsole(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Reimposta(ctx, tokConsole, nuova+"2", nuova+"2", "203.0.113.8"); err != nil {
		t.Fatal(err)
	}
	if len(f.tutti()) != 2 {
		t.Errorf("avviso per un link della console: %+v", f.tutti()[2:])
	}
	if got := ultimoEvento(t, d); !strings.Contains(got, "password_reset.completed") {
		t.Errorf("registro dopo la console: %q", got)
	}
}

// inventario: ACC-13, ACC-14
// Il token va solo nel testo dato all'invio: mai nel registro delle azioni, in nessuna colonna del database (lì
// c'è solo la sua impronta, nella sua riga), nella coda in uscita, nel registro del processo, negli errori.
func TestTokenDelResetMaiFuori(t *testing.T) {
	r, _, d, f, reg := recuperoConInvio(t, map[string]string{})
	var tokens []string
	// Nessun canale, poi l'email, poi Telegram: ogni link nuovo annulla quelli prima, l'ultimo resta aperto.
	for i, esiti := range []map[string]string{{"telegram": "refused", "email": "refused"}, {"telegram": "refused"}, {}} {
		f.esiti = esiti
		if _, err := r.RichiestaDallaPagina(ctx, "203.0.113."+string(rune('1'+i))); err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, tokenDel(t, f.tutti()[len(f.tutti())-1].Testo))
	}
	f.esiti = map[string]string{}
	if err := r.Reimposta(ctx, tokens[2], "una-password-nuova-lunga", "una-password-nuova-lunga", "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if err := r.Reimposta(ctx, tokens[0], "una-password-nuova-lunga", "una-password-nuova-lunga", "203.0.113.9"); err == nil ||
		strings.Contains(err.Error(), tokens[0]) {
		t.Errorf("link annullato: %v", err)
	}
	tokenResetMaiVisto(t, d, reg.String(), tokens...)
}

// tokenResetMaiVisto: il token (e la sua impronta in esadecimale) non è nel registro del processo, in nessuna riga
// del registro delle azioni, della coda in uscita o del database intero (ogni colonna come testo e come esadecimale).
func tokenResetMaiVisto(t *testing.T, d *db.DB, registro string, tokens ...string) {
	t.Helper()
	var coda int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM messaggi_in_uscita`).Scan(&coda); err != nil || coda != 0 {
		t.Errorf("righe nella coda in uscita: %d %v", coda, err)
	}
	var tutto strings.Builder
	tabelle, err := d.Lettura.Query(`SELECT name FROM sqlite_schema WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	var nomi []string
	for tabelle.Next() {
		var n string
		_ = tabelle.Scan(&n)
		nomi = append(nomi, n)
	}
	_ = tabelle.Close()
	for _, n := range nomi {
		righe, err := d.Lettura.Query(`SELECT * FROM "` + n + `"`)
		if err != nil {
			t.Fatal(err)
		}
		col, _ := righe.Columns()
		for righe.Next() {
			v := make([]any, len(col))
			p := make([]any, len(col))
			for i := range v {
				p[i] = &v[i]
			}
			_ = righe.Scan(p...)
			for _, x := range v {
				switch y := x.(type) {
				case []byte:
					tutto.WriteString(string(y) + "|" + hex.EncodeToString(y) + "|")
				case string:
					tutto.WriteString(y + "|")
				}
			}
		}
		_ = righe.Close()
	}
	for _, tk := range tokens {
		h := sha256.Sum256([]byte(tk))
		hx := hex.EncodeToString(h[:])
		if strings.Contains(registro, tk) || strings.Contains(registro, hx) {
			t.Error("il token o la sua impronta nel registro del processo")
		}
		if strings.Contains(tutto.String(), tk) {
			t.Error("il token in chiaro nel database")
		}
		var audit string
		_ = d.Lettura.QueryRow(`SELECT coalesce(group_concat(attore || azione || risorsa || id_risorsa || esito || dati || coalesce(ip, '')), '') FROM eventi_audit`).Scan(&audit)
		if strings.Contains(audit, tk) || strings.Contains(strings.ToLower(audit), hx) {
			t.Error("il token o la sua impronta nel registro delle azioni")
		}
	}
}

// inventario: ACC-14
// Revisione 174: il contesto della richiesta finisce con la risposta; l'avviso in disparte
// deve andare lo stesso (context.WithoutCancel). Uccide la mutazione «dopo := ctx».
func TestAvvisoDopoLaFineDellaRichiesta(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{})
	if _, err := r.RichiestaDallaPagina(ctx, "203.0.113.5"); err != nil {
		t.Fatal(err)
	}
	tok := tokenDel(t, f.tutti()[0].Testo)
	var dopo func()
	r.disparte = func(g func()) { dopo = g }
	c, annulla := context.WithCancel(ctx)
	if err := r.Reimposta(c, tok, "una-password-nuova-lunga", "una-password-nuova-lunga", "203.0.113.7"); err != nil {
		t.Fatal(err)
	}
	annulla()
	dopo()
	if got := ultimoEvento(t, d); got != `system|203.0.113.7|password_reset.notice|installation|password|ok|{"channel":"telegram"}` {
		t.Errorf("registro: %q", got)
	}
}

// inventario: ACC-13
// Revisione 174: il nome del negozio illeggibile prima dell'invio dà errore e non manda niente (decisione del coordinatore).
func TestLinkNonMandatoSenzaNomeNegozio(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{})
	if _, err := d.Scrittura.Exec(`ALTER TABLE profilo_negozio RENAME TO profilo_negozio_via`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RichiestaDallaPagina(ctx, "203.0.113.5"); err == nil || len(f.tutti()) != 0 {
		t.Errorf("err %v, mandati %d", err, len(f.tutti()))
	}
}

// inventario: ACC-13
// Una richiesta dalla pagina non annulla un link aperto di meno di 15 minuti fa (slice 199): niente link nuovo, niente
// invio, il link arrivato vale ancora; nel registro una riga «skipped» l'ora per indirizzo. Dai 15 minuti in poi la
// richiesta fa come prima: annulla e manda un link nuovo. Il comando locale annulla sempre.
func TestRichiestaNonAnnullaUnLinkRecente(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{"telegram": ""})
	o := r.o.(*clock.Finto)
	if e, err := r.RichiestaDallaPagina(ctx, "203.0.113.20"); err != nil || e != "telegram" {
		t.Fatalf("prima richiesta: %q %v", e, err)
	}
	primo := tokenDel(t, f.tutti()[0].Testo)
	o.Sposta(resetRecente - time.Microsecond)
	for range 3 {
		if e, err := r.RichiestaDallaPagina(ctx, "203.0.113.21"); err != nil || e != "recent_link" {
			t.Fatalf("richiesta dopo meno di 15 minuti: %q %v", e, err)
		}
	}
	if n := len(f.tutti()); n != 1 {
		t.Errorf("mandati %d link, atteso 1", n)
	}
	if _, ok, err := r.AccountDel(ctx, primo); !ok || err != nil {
		t.Errorf("il link arrivato non vale più: %v %v", ok, err)
	}
	if n := contaEventi(t, d, "skipped"); n != 1 {
		t.Errorf("righe «skipped»: %d, attesa 1", n)
	}
	if got := ultimoEvento(t, d); got != `public|203.0.113.21|password_reset.requested|installation|password|skipped|{"reason":"recent_link"}` {
		t.Errorf("riga %q", got)
	}
	var righe int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM reset_password`).Scan(&righe); err != nil || righe != 1 {
		t.Errorf("righe di reset_password: %d %v", righe, err)
	}
	o.Sposta(time.Microsecond)
	if e, err := r.RichiestaDallaPagina(ctx, "203.0.113.21"); err != nil || e != "telegram" {
		t.Fatalf("richiesta dopo 15 minuti: %q %v", e, err)
	}
	if _, ok, _ := r.AccountDel(ctx, primo); ok {
		t.Error("dopo 15 minuti il link vecchio non è annullato")
	}
	secondo := tokenDel(t, f.tutti()[1].Testo)
	// Il comando locale non aspetta: annulla anche un link appena mandato.
	if _, _, _, err := r.LinkDallaConsole(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.AccountDel(ctx, secondo); ok {
		t.Error("il comando locale non ha annullato il link recente")
	}
}

// inventario: ACC-13
// Un link che non parte per un errore (qui il profilo del negozio che non si legge) si annulla: la richiesta dopo non lo
// trova «recente» e manda un link nuovo (review della 199).
func TestLinkNonPartitoNonERecente(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{"telegram": ""})
	if _, err := d.Scrittura.Exec(`ALTER TABLE profilo_negozio RENAME TO profilo_nascosto`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RichiestaDallaPagina(ctx, "203.0.113.30"); err == nil {
		t.Fatal("con il profilo che non si legge la richiesta non dà errore")
	}
	var aperti int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM reset_password WHERE revocato_il IS NULL`).Scan(&aperti); err != nil || aperti != 0 {
		t.Errorf("link non partito ancora aperto: %d %v", aperti, err)
	}
	if _, err := d.Scrittura.Exec(`ALTER TABLE profilo_nascosto RENAME TO profilo_negozio`); err != nil {
		t.Fatal(err)
	}
	if e, err := r.RichiestaDallaPagina(ctx, "203.0.113.30"); err != nil || e != "telegram" || len(f.tutti()) != 1 {
		t.Errorf("richiesta dopo il guasto: %q %v, mandati %d", e, err, len(f.tutti()))
	}
}
