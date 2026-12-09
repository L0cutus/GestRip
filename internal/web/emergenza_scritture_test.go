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

// Apertura e chiusura dell'evento dalle pagine (slice 181, EME-02, EME-14, EME-22 in parte), come gli eventi open e close
// di EmergencyLive dello standalone a go-baseline (emergency_live_test.exs: "the register's own page", "what the counter
// is told", "closing the register"). Tutti i dati sono inventati.

// postaEmergenza è la coda in uscita delle prove: tiene i messaggi e se l'evento era già confermato quando sono arrivati.
type postaEmergenza struct {
	p     provaEmergenza
	testi []string
	dest  []uscita.Destinazione
	dopo  []bool
}

func (q *postaEmergenza) Accoda(ctx context.Context, dest uscita.Destinazione, cont uscita.Contenuto, _ audit.Contesto) (int64, error) {
	var n int
	if err := q.p.d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM eventi_emergenza WHERE chiuso_il IS NULL`).Scan(&n); err != nil {
		return 0, err
	}
	q.dopo = append(q.dopo, n == 1)
	q.testi, q.dest = append(q.testi, cont.Testo), append(q.dest, dest)
	return int64(len(q.testi)), nil
}

// conPostaEmergenza è facciaConEmergenza con Telegram configurato e la coda delle prove.
func conPostaEmergenza(t *testing.T) (provaEmergenza, *postaEmergenza) {
	t.Helper()
	p := facciaConEmergenza(t, nil)
	eseguiSQL(t, p.d, `INSERT INTO segreti_provider (nome, valore, aggiornato_il) VALUES ('outgoing.telegram.bot_token', '123456:AAH-token-di-prova', ?)`, istanteHome)
	eseguiSQL(t, p.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('outgoing.telegram.chat_id', '-1009999999999', ?)`, istanteHome)
	q := &postaEmergenza{p: p}
	p.reg.ConPosta(q)
	return p, q
}

// apri manda il modulo «Apri nuovo evento» dalla pagina dell'indice.
func apriEmergenza(b *browser, campi url.Values) risposta {
	b.t.Helper()
	b.vai("GET", "/emergenza", nil, nil)
	f := url.Values{"_csrf_token": {b.token}}
	for k, v := range campi {
		f[k] = v
	}
	return b.vai("POST", "/emergenza/apri", f, nil)
}

func chiudiEmergenza(b *browser, id string) risposta {
	b.t.Helper()
	b.vai("GET", "/emergenza", nil, nil)
	return b.vai("POST", "/emergenza/"+id+"/chiudi", url.Values{"_csrf_token": {b.token}}, nil)
}

type eventoWeb struct {
	id                          int64
	motivo                      string
	matricola, apertoDa, chiuso *string
}

func eventiWeb(t *testing.T, p provaEmergenza) []eventoWeb {
	t.Helper()
	rr, err := p.d.Lettura.Query(`SELECT id, motivo, matricola_registratore, aperto_da, chiuso_da FROM eventi_emergenza ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var out []eventoWeb
	for rr.Next() {
		var e eventoWeb
		if err := rr.Scan(&e.id, &e.motivo, &e.matricola, &e.apertoDa, &e.chiuso); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func auditEmergenza(t *testing.T, p provaEmergenza) []string {
	t.Helper()
	rr, err := p.d.Lettura.Query(`SELECT attore || ' ' || azione || ' ' || id_risorsa || ' ' || dati FROM eventi_audit
		WHERE azione LIKE 'emergency.%' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var out []string
	for rr.Next() {
		var x string
		if err := rr.Scan(&x); err != nil {
			t.Fatal(err)
		}
		out = append(out, x)
	}
	return out
}

func flashInfoEme(m string) string {
	return `<div role="status" class="flash flash-info">` + html.EscapeString(m) + "</div>"
}
func flashErroreEme(m string) string {
	return `<div role="alert" class="flash flash-errore">` + html.EscapeString(m) + "</div>"
}

// inventario: EME-02, EME-21, EME-22
// Il titolare apre: la pagina dell'evento con «Evento d'emergenza aperto.» (un redirect, così il banner si ridisegna), il
// banner su ogni pagina interna, l'evento con motivo, matricola e autore, emergency.event_open; nessun avviso, perché ha
// aperto il titolare. L'indice ha il riquadro con «🔒 Chiudi evento» e non più il modulo.
func TestApriEmergenzaDelTitolare(t *testing.T) {
	p, q := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	r := apriEmergenza(b, url.Values{"event[reason]": {"  Blackout <inventato>  "}, "event[recorder_serial]": {" BY-9 "}})
	ee := eventiWeb(t, p)
	if len(ee) != 1 || r.codice != http.StatusFound || r.location != "/emergenza/"+sid(ee[0].id) {
		t.Fatalf("apertura: %d %q %+v", r.codice, r.location, ee)
	}
	e := ee[0]
	if e.motivo != "Blackout <inventato>" || e.matricola == nil || *e.matricola != "BY-9" || e.apertoDa == nil ||
		*e.apertoDa != "titolare@esempio.it" || e.chiuso != nil {
		t.Errorf("evento: %+v", e)
	}
	d := b.dopo(r)
	contiene(t, "dettaglio", d.corpo, flashInfoEme("Evento d'emergenza aperto."), bannerAtteso+sid(e.id),
		`<h1>🚨 Evento #`+sid(e.id)+`</h1>`, `<span id="emergency-event-state">APERTO</span>`)
	for _, percorso := range []string{"/", "/sales", "/emergenza"} {
		contiene(t, percorso, b.vai("GET", percorso, nil, nil).corpo, bannerAtteso+sid(e.id))
	}
	i := b.vai("GET", "/emergenza", nil, nil).corpo
	contiene(t, "indice", i, `<form id="emergency-close-form" action="/emergenza/`+sid(e.id)+`/chiudi"`)
	nonContiene(t, "indice", i, `id="emergency-open-form"`)
	if a := auditEmergenza(t, p); len(a) != 1 || a[0] != "titolare@esempio.it emergency.event_open "+sid(e.id)+` {"recorder_serial_present":true}` {
		t.Errorf("audit: %q", a)
	}
	if len(q.testi) != 0 {
		t.Errorf("il titolare ha avvisato: %q", q.testi)
	}
}

// inventario: EME-02
// Una chiave doppia nel modulo: vince l'ultimo valore, come Plug (event[reason] e event[recorder_serial] due volte).
func TestApriEmergenzaChiaveDoppia(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	r := apriEmergenza(b, url.Values{"event[reason]": {"Primo", "Ultimo"}, "event[recorder_serial]": {"AA-1", "BB-2"}})
	ee := eventiWeb(t, p)
	if len(ee) != 1 || r.codice != http.StatusFound {
		t.Fatalf("apertura: %d %q %+v", r.codice, r.location, ee)
	}
	if e := ee[0]; e.motivo != "Ultimo" || e.matricola == nil || *e.matricola != "BB-2" {
		t.Errorf("evento: %+v", e)
	}
}

// inventario: EME-02
// Il dipendente apre: stessa pagina, e l'avviso al titolare in coda per la chat del negozio, dopo il commit, con il testo
// dello standalone. Il dipendente non vede «🔒 Chiudi evento». Il motivo vuoto è quello della D-178.
func TestApriEmergenzaDelDipendenteAvvisaIlTitolare(t *testing.T) {
	p, q := conPostaEmergenza(t)
	b := dipendenteDentro(t, p.h)
	r := apriEmergenza(b, url.Values{"event[reason]": {"   "}, "event[recorder_serial]": {""}})
	ee := eventiWeb(t, p)
	if len(ee) != 1 || r.location != "/emergenza/"+sid(ee[0].id) {
		t.Fatalf("apertura: %d %q %+v", r.codice, r.location, ee)
	}
	if e := ee[0]; e.motivo != "Registratore telematico non disponibile" || e.matricola != nil || *e.apertoDa != "banco@esempio.it" {
		t.Errorf("evento: %+v", e)
	}
	if len(q.testi) != 1 || q.testi[0] != "🚨 Registro d'Emergenza aperto da staff.\nMotivo: Registratore telematico non disponibile\nEvento #"+sid(ee[0].id) ||
		q.dest[0] != (uscita.Destinazione{Canale: "telegram", Destinatario: "shop", Indirizzo: "-1009999999999"}) || !q.dopo[0] {
		t.Errorf("avviso: %q %+v %v", q.testi, q.dest, q.dopo)
	}
	contiene(t, "dettaglio", b.dopo(r).corpo, flashInfoEme("Evento d'emergenza aperto."))
	i := b.vai("GET", "/emergenza", nil, nil).corpo
	contiene(t, "indice del dipendente", i, `<section id="emergency-open"`, bannerAtteso+sid(ee[0].id))
	nonContiene(t, "indice del dipendente", i, "Chiudi evento", "/chiudi", `id="emergency-open-form"`)
	if a := auditEmergenza(t, p); len(a) != 1 || a[0] != "banco@esempio.it emergency.event_open "+sid(ee[0].id)+` {"recorder_serial_present":false}` {
		t.Errorf("audit: %q", a)
	}
}

// inventario: EME-02
// Telegram non configurato: l'apertura del dipendente va a buon fine e nessun messaggio parte.
func TestApriEmergenzaSenzaTelegram(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	q := &postaEmergenza{p: p}
	p.reg.ConPosta(q)
	r := apriEmergenza(dipendenteDentro(t, p.h), url.Values{"event[reason]": {"Guasto"}})
	if ee := eventiWeb(t, p); len(ee) != 1 || r.location != "/emergenza/"+sid(ee[0].id) || len(q.testi) != 0 {
		t.Errorf("apertura: %q %+v %q", r.location, ee, q.testi)
	}
}

// inventario: EME-02
// Un motivo o una matricola oltre 255 grafemi: l'indice ridisegnato (200) con i valori mandati e l'errore sotto il
// campo, niente scritto. 255 grafemi (anche composti) passano.
func TestApriEmergenzaTroppoLungo(t *testing.T) {
	p, q := conPostaEmergenza(t)
	b := dipendenteDentro(t, p.h)
	lungo := strings.Repeat("é", 255) + "x"
	r := apriEmergenza(b, url.Values{"event[reason]": {lungo}, "event[recorder_serial]": {"M <1>"}})
	if r.codice != http.StatusOK || len(eventiWeb(t, p)) != 0 || len(auditEmergenza(t, p)) != 0 || len(q.testi) != 0 {
		t.Fatalf("motivo lungo: %d %q", r.codice, r.location)
	}
	contiene(t, "motivo lungo", r.corpo, moduloAperturaAtteso(b.token, lungo, "M &lt;1&gt;", "Troppo lungo (massimo 255 caratteri).", ""))
	nonContiene(t, "motivo lungo", r.corpo, `id="emergency-banner"`, `class="flash`)
	r = apriEmergenza(b, url.Values{"event[reason]": {""}, "event[recorder_serial]": {strings.Repeat("9", 256)}})
	contiene(t, "matricola lunga", r.corpo, moduloAperturaAtteso(b.token, "", strings.Repeat("9", 256), "", "Troppo lungo (massimo 255 caratteri)."))
	if len(eventiWeb(t, p)) != 0 {
		t.Fatal("scritto con la matricola lunga")
	}
	giusto := strings.Repeat("é", 255)
	r = apriEmergenza(b, url.Values{"event[reason]": {giusto}})
	if ee := eventiWeb(t, p); len(ee) != 1 || ee[0].motivo != giusto || r.codice != http.StatusFound {
		t.Errorf("255 grafemi: %d %d", r.codice, len(ee))
	}
}

// inventario: EME-02
// Il secondo «Apri» (un modulo disegnato prima dell'apertura) lo rifiuta l'indice unico: l'indice con «Esiste già un
// evento aperto. Chiudilo prima di aprirne un altro.», niente scritto e nessun avviso. Un modulo senza i campi event[…]
// non fa niente, come l'evento open dello standalone con un'altra forma.
func TestApriEmergenzaSecondoRifiutato(t *testing.T) {
	p, q := conPostaEmergenza(t)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	dip.vai("GET", "/emergenza", nil, nil)
	vecchio := dip.token
	if r := apriEmergenza(tit, url.Values{"event[reason]": {"Primo"}}); r.codice != http.StatusFound {
		t.Fatalf("primo: %d", r.codice)
	}
	r := dip.vai("POST", "/emergenza/apri", url.Values{"_csrf_token": {vecchio}, "event[reason]": {"Secondo"}}, nil)
	if r.codice != http.StatusFound || r.location != "/emergenza" {
		t.Fatalf("secondo: %d %q", r.codice, r.location)
	}
	i := dip.dopo(r).corpo
	contiene(t, "secondo", i, flashErroreEme("Esiste già un evento aperto. Chiudilo prima di aprirne un altro."), `<section id="emergency-open"`)
	if ee := eventiWeb(t, p); len(ee) != 1 || ee[0].motivo != "Primo" || len(auditEmergenza(t, p)) != 1 || len(q.testi) != 0 {
		t.Errorf("scritto dal secondo: %+v %q", ee, q.testi)
	}
	r = dip.vai("POST", "/emergenza/apri", url.Values{"_csrf_token": {dip.token}, "reason": {"Senza mappa"}}, nil)
	if r.codice != http.StatusFound || r.location != "/emergenza" || len(eventiWeb(t, p)) != 1 {
		t.Errorf("senza mappa: %d %q", r.codice, r.location)
	}
	nonContiene(t, "senza mappa", dip.dopo(r).corpo, `class="flash`)
}

// inventario: EME-14, EME-21, EME-22
// Il titolare chiude: l'indice con «Evento d'emergenza chiuso.», il banner sparito, il modulo di apertura di nuovo,
// l'evento nello storico, chiuso_da e emergency.event_close. La seconda chiusura: «L'evento d'emergenza è già chiuso.»;
// un evento che non c'è o un id che non è un intero positivo: «Evento d'emergenza non trovato.»; niente scritto.
func TestChiudiEmergenza(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	b := titolareDentro(t, p.h)
	apriEmergenza(b, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	r := chiudiEmergenza(b, id)
	if r.codice != http.StatusFound || r.location != "/emergenza" {
		t.Fatalf("chiusura: %d %q", r.codice, r.location)
	}
	i := b.dopo(r).corpo
	contiene(t, "chiusa", i, flashInfoEme("Evento d'emergenza chiuso."), `<form id="emergency-open-form"`, `<li id="emergency-event-`+id+`"`)
	nonContiene(t, "chiusa", i, `id="emergency-banner"`, `id="emergency-open"`, "Chiudi evento")
	nonContiene(t, "home", b.vai("GET", "/", nil, nil).corpo, `id="emergency-banner"`)
	if e := eventiWeb(t, p)[0]; e.chiuso == nil || *e.chiuso != "titolare@esempio.it" {
		t.Errorf("evento: %+v", e)
	}
	for _, c := range []struct{ id, msg string }{{id, "L'evento d'emergenza è già chiuso."}, {"9999", "Evento d'emergenza non trovato."},
		{"abc", "Evento d'emergenza non trovato."}, {"0", "Evento d'emergenza non trovato."}, {"99999999999999999999", "Evento d'emergenza non trovato."}} {
		r := chiudiEmergenza(b, c.id)
		if r.codice != http.StatusFound || r.location != "/emergenza" {
			t.Errorf("%s: %d %q", c.id, r.codice, r.location)
			continue
		}
		contiene(t, c.id, b.dopo(r).corpo, flashErroreEme(c.msg))
	}
	if a := auditEmergenza(t, p); len(a) != 2 || a[1] != "titolare@esempio.it emergency.event_close "+id+" {}" {
		t.Errorf("audit: %q", a)
	}
	// «+1» e «001» sono l'evento 1, come Id.positive/1.
	apriEmergenza(b, url.Values{"event[reason]": {"Di nuovo"}})
	if r := chiudiEmergenza(b, "%2B"+sid(eventiWeb(t, p)[1].id)); r.location != "/emergenza" || !strings.Contains(b.dopo(r).corpo, flashInfoEme("Evento d'emergenza chiuso.")) {
		t.Errorf("id con il più: %d %q", r.codice, r.location)
	}
}

// inventario: EME-14, ACC-05
// Il dipendente che manda a mano la chiusura (e il titolare retrocesso, con il ruolo riletto a ogni richiesta): l'indice
// con «Solo il titolare può chiudere l'evento d'emergenza.», l'evento ancora aperto, nessuna riga d'audit. Senza il
// token CSRF niente.
func TestChiudiEmergenzaDelDipendenteRifiutata(t *testing.T) {
	p, _ := conPostaEmergenza(t)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	apriEmergenza(tit, url.Values{"event[reason]": {"Guasto"}})
	id := sid(eventiWeb(t, p)[0].id)
	r := chiudiEmergenza(dip, id)
	if r.codice != http.StatusFound || r.location != "/emergenza" {
		t.Fatalf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.dopo(r).corpo, flashErroreEme("Solo il titolare può chiudere l'evento d'emergenza."), `<section id="emergency-open"`)
	if r := tit.vai("POST", "/emergenza/"+id+"/chiudi", url.Values{}, nil); r.codice != http.StatusForbidden {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	tit.vai("GET", "/emergenza", nil, nil)
	token := tit.token
	eseguiSQL(t, p.d, `UPDATE utenti SET ruolo = 'dipendente' WHERE email = 'titolare@esempio.it'`)
	r = tit.vai("POST", "/emergenza/"+id+"/chiudi", url.Values{"_csrf_token": {token}}, nil)
	contiene(t, "retrocesso", tit.dopo(r).corpo, flashErroreEme("Solo il titolare può chiudere l'evento d'emergenza."))
	if e := eventiWeb(t, p)[0]; e.chiuso != nil || len(auditEmergenza(t, p)) != 1 {
		t.Errorf("chiuso dal dipendente: %+v %q", e, auditEmergenza(t, p))
	}
}
