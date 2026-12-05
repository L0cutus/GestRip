package web

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La chiusura e la riapertura dalla scheda (slice 154, VEN-16, VEN-17), come gli eventi close e reopen di SalesLive e i
// test di sales_live_test.exs dello standalone a go-baseline («owner configures shop and creates, issues, revises and
// refunds a minimal sale», «the detail of a closed sale still prints what the source's detail prints», «only the owner
// reopens a closed sale and a forged event is refused», «staff is denied owner settings and crafted sensitive sale
// events»), senza LiveView. Tutti i dati sono inventati.

// moduloChiusura è il modulo closure[…] con i campi dati a coppie, più il token.
func moduloChiusura(b *browser, kv ...string) url.Values {
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set("closure["+kv[i]+"]", kv[i+1])
	}
	return v
}

// chiudiDalla manda il modulo della chiusura della vendita id con la query data.
func chiudiDalla(b *browser, id int64, query string, kv ...string) risposta {
	b.t.Helper()
	return b.vai("POST", "/sales/"+sid(id)+"/chiudi"+query, moduloChiusura(b, kv...), nil)
}

// riapriDalla manda il modulo della riapertura della vendita id con il motivo dato (nil: senza reopen[reason]).
func riapriDalla(b *browser, id int64, query string, motivo *string) risposta {
	b.t.Helper()
	v := url.Values{"_csrf_token": {b.token}}
	if motivo != nil {
		v.Set("reopen[reason]", *motivo)
	}
	return b.vai("POST", "/sales/"+sid(id)+"/riapri"+query, v, nil)
}

func ptr(s string) *string { return &s }

// testaChiusura è l'inizio di #close-form della vendita id con la query data, fino al token (che cambia).
func testaChiusura(id int64, query string) string {
	return `<form id="close-form" action="/sales/` + sid(id) + `/chiudi` + query + `" method="post" class="vendita-chiusura" data-invio-unico>
<input name="_csrf_token" type="hidden" value="`
}

// codaChiusura è il resto di #close-form dopo il token, byte per byte.
func codaChiusura(opzioni, data, motivo string) string {
	return `<h3>Chiudi vendita e disattiva garanzia</h3>
<div class="fieldset">
<label for="closure_operation"><span class="label">Operazione</span>
<select id="closure_operation" name="closure[operation]">
` + opzioni + `</select></label></div>
<div class="fieldset">
<label for="closure_closed_on"><span class="label">Data</span>
<input type="date" id="closure_closed_on" name="closure[closed_on]" value="` + data + `" required></label></div>
<div class="fieldset">
<label for="closure_reason"><span class="label">Motivo</span>
<textarea id="closure_reason" name="closure[reason]" required>
` + motivo + `</textarea></label></div>
<button type="submit" data-confirm="Confermare la chiusura?">Conferma chiusura</button>
</form>
`
}

const (
	opzioniTitolare = `<option value="return" selected>Reso</option>
<option value="refund">Rimborso totale</option>
<option value="annul">Annullamento</option>
`
	opzioniDipendente = `<option value="return" selected>Reso</option>
`
)

// codaRiapertura è il resto di #reopen-form dopo il token, byte per byte, fino al modulo del PDF che lo segue (slice 157).
func codaRiapertura(motivo string) string {
	return `<h3>Riapri la vendita</h3>
<p class="vendita-chiusura-nota">La chiusura resta nella storia della vendita: riaprire aggiunge una riga e non ne toglie nessuna.</p>
<div class="fieldset">
<label for="reopen_reason"><span class="label">Motivo della riapertura</span>
<textarea id="reopen_reason" name="reopen[reason]">
` + motivo + `</textarea></label></div>
<button type="submit" data-confirm="Riportare la vendita a emessa?">Riapri</button>
</form>
<form id="sale-pdf-form"`
}

// inventario: VEN-16, VEN-17
// I moduli: su un'emessa #close-form per tutto il personale (il titolare con le tre operazioni, il dipendente solo «Reso»),
// verso /chiudi con i filtri, con la data di oggi in negozio, il motivo vuoto e la conferma della D-139; niente
// riapertura. Su una chiusa, solo per il titolare, #reopen-form verso /riapri con la nota, il campo e la conferma dello
// standalone, e la riga della chiusura nel dettaglio; niente chiusura. Una bozza non ha né l'uno né l'altro. Il modulo della
// chiusura sta dopo la correzione e prima delle revisioni.
func TestChiusuraERiaperturaModuli(t *testing.T) {
	p := facciaConVendite(t, nil)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	chiusa := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "refunded", 2026, 2, nil, false)
	bozza := p.vendita(t, "2026-10-17", "Etsy", "Collana inventata", "Acquirente Tre", "", 0, 0, nil, false)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	r := tit.vai("GET", "/sales/"+sid(emessa)+"?cerca=anello", nil, nil)
	contiene(t, "titolare", r.corpo, testaChiusura(emessa, "?cerca=anello"),
		codaChiusura(opzioniTitolare, "2026-11-22", "")+`<form id="sale-pdf-form"`)
	if strings.Index(r.corpo, `id="close-form"`) < strings.Index(r.corpo, `id="sale-form"`) {
		t.Error("la chiusura sta prima della correzione")
	}
	nonContiene(t, "titolare emessa", r.corpo, `id="reopen-form"`, "/riapri")
	d := dip.vai("GET", "/sales/"+sid(emessa), nil, nil)
	contiene(t, "dipendente", d.corpo, testaChiusura(emessa, ""), codaChiusura(opzioniDipendente, "2026-11-22", ""))
	nonContiene(t, "dipendente", d.corpo, `value="refund"`, `value="annul"`, `id="reopen-form"`)
	c := tit.vai("GET", "/sales/"+sid(chiusa)+"?stato=refunded", nil, nil)
	contiene(t, "chiusa", c.corpo, `<form id="reopen-form" action="/sales/`+sid(chiusa)+`/riapri?stato=refunded" method="post" class="vendita-chiusura" data-invio-unico>`,
		codaRiapertura(""), `<p id="sale-detail-closure">2026-11-02: Motivo inventato</p>`)
	nonContiene(t, "chiusa", c.corpo, `id="close-form"`, "/chiudi")
	nonContiene(t, "chiusa dipendente", dip.vai("GET", "/sales/"+sid(chiusa), nil, nil).corpo, `id="reopen-form"`, `id="close-form"`, "/riapri")
	for nome, b := range map[string]*browser{"titolare": tit, "dipendente": dip} {
		nonContiene(t, "bozza "+nome, b.vai("GET", "/sales/"+sid(bozza), nil, nil).corpo, `id="reopen-form"`, `id="close-form"`)
	}
}

// inventario: VEN-16
// Le tre chiusure del titolare: 302 alla scheda con i filtri e «Vendita salvata.»; lo stato, la data e il motivo ripulito
// (con «\r\n» diventato «\n»); la riga d'audit dell'operazione con il documento e il titolare. La scheda mostra la
// chiusura, la riapertura e non più la chiusura né la correzione.
func TestChiudiVenditaDallaScheda(t *testing.T) {
	for _, x := range []struct{ op, stato, azione, titolo string }{
		{"return", "returned", "sale.returned", "Reso"}, {"refund", "refunded", "sale.refunded", "Rimborsata"},
		{"annul", "annulled", "sale.annulled", "Annullata"},
	} {
		t.Run(x.op, func(t *testing.T) {
			p := facciaConVendite(t, nil)
			id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
			b := titolareDentro(t, p.h)
			b.vai("GET", "/sales/"+sid(id), nil, nil)
			r := chiudiDalla(b, id, "?cerca=x", "operation", x.op, "closed_on", "2026-11-20", "reason", " Richiesta\r\ncliente ")
			if !redirectA(r, "/sales/"+sid(id)+"?cerca=x") {
				t.Fatalf("%d %q %s", r.codice, r.location, r.corpo)
			}
			g := b.vai("GET", r.location, nil, nil)
			contiene(t, x.op, g.corpo, `<div role="status" class="flash flash-info">Vendita salvata.</div>`, "<h2>"+x.titolo+"</h2>",
				"<p id=\"sale-detail-closure\">2026-11-20: Richiesta\ncliente</p>", `id="reopen-form"`)
			nonContiene(t, x.op, g.corpo, `id="close-form"`, `id="sale-form"`)
			if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND stato = ? AND data_chiusura = '2026-11-20' AND motivo_chiusura = ?`,
				id, x.stato, "Richiesta\ncliente") != 1 {
				t.Error("vendita non chiusa come atteso")
			}
			if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = ? AND id_risorsa = ? AND attore = 'titolare@esempio.it' AND
				dati = ?`, x.azione, sid(id), `{"closed_on":"2026-11-20","document":"V-2026-0004","reason":"Richiesta\ncliente"}`) != 1 {
				t.Error("audit")
			}
		})
	}
}

// inventario: VEN-16, ACC-05, VEN-33
// Il dipendente chiude con «Reso» (anche con la data nelle tre parti closure[closed_on][year|month|day]); un rimborso o un
// annullamento forgiati sono «Operazione riservata al titolare.» sulla scheda, senza toccare niente, come un'operazione che
// non c'è («Operazione non consentita.», anche mancante o come lista) per tutti.
func TestChiusuraDelDipendente(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	dip := dipendenteDentro(t, p.h)
	dip.vai("GET", "/sales/"+sid(id), nil, nil)
	for _, op := range []string{"refund", "annul"} {
		r := chiudiDalla(dip, id, "?p=2", "operation", op, "closed_on", "2026-11-20", "reason", "Forgiata")
		if !redirectA(r, "/sales/"+sid(id)+"?p=2") {
			t.Fatalf("%s: %d %q", op, r.codice, r.location)
		}
		contiene(t, op, dip.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione riservata al titolare.</div>`)
	}
	for nome, v := range map[string]url.Values{
		"ignota":   moduloChiusura(dip, "operation", "reopen", "closed_on", "2026-11-20", "reason", "Forgiata"),
		"mancante": moduloChiusura(dip, "closed_on", "2026-11-20", "reason", "Forgiata"),
		"lista":    {"_csrf_token": {dip.token}, "closure[operation][]": {"return"}, "closure[closed_on]": {"2026-11-20"}, "closure[reason]": {"Forgiata"}},
	} {
		r := dip.vai("POST", "/sales/"+sid(id)+"/chiudi", v, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, r.corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`, "Forgiata</textarea>")
	}
	if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND stato = 'issued'`, id) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit`) != 0 {
		t.Fatal("la vendita è cambiata")
	}
	v := url.Values{"_csrf_token": {dip.token}, "closure[operation]": {"return"}, "closure[closed_on][year]": {"2026"},
		"closure[closed_on][month]": {"11"}, "closure[closed_on][day]": {"21"}, "closure[reason]": {"Reso del cliente"}}
	if r := dip.vai("POST", "/sales/"+sid(id)+"/chiudi", v, nil); !redirectA(r, "/sales/"+sid(id)) {
		t.Fatalf("reso: %d %q %s", r.codice, r.location, r.corpo)
	}
	if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND stato = 'returned' AND data_chiusura = '2026-11-21'`, id) != 1 ||
		p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.returned' AND attore = 'banco@esempio.it'`) != 1 {
		t.Error("reso del dipendente")
	}
	// Il dipendente non ha la riapertura: la scheda della chiusa non la mostra (lo prova TestRiapriSoloTitolare).
}

// inventario: VEN-16
// I rifiuti della chiusura: dati non validi (data mancante, prima della vendita, illeggibile; motivo vuoto) o una vendita
// non più emessa ridisegnano la scheda (200) con «Chiusura non consentita: verifica data e motivo obbligatori.» e i valori
// scritti; una vendita che non c'è, nel cestino o un id illeggibile portano al registro con lo stesso messaggio; un modulo
// senza closure torna alla scheda senza messaggio. Niente cambia.
func TestChiudiRifiuti(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	chiusa := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "refunded", 2026, 5, nil, false)
	cestino := p.vendita(t, "2026-10-16", "Etsy", "Spilla buttata", "Acquirente Due", "", 2026, 6, nil, true)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	const errore = `<div role="alert" class="flash flash-errore">Chiusura non consentita: verifica data e motivo obbligatori.</div>`
	for nome, kv := range map[string][]string{
		"data mancante": {"operation", "annul", "closed_on", "", "reason", "Scritto a mano"},
		"data prima":    {"operation", "annul", "closed_on", "2026-10-14", "reason", "Scritto a mano"},
		"data storta":   {"operation", "annul", "closed_on", "2026-13-01", "reason", "Scritto a mano"},
		"motivo vuoto":  {"operation", "annul", "closed_on", "2026-10-14", "reason", "   "},
	} {
		r := chiudiDalla(b, id, "?cerca=x", kv...)
		if r.codice != 200 {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, r.corpo, errore, `<option value="annul" selected>Annullamento</option>`,
			`name="closure[closed_on]" value="`+kv[3]+`" required>`, kv[5]+"</textarea>", `action="/sales/`+sid(id)+`/chiudi?cerca=x"`)
	}
	r := chiudiDalla(b, chiusa, "", "operation", "return", "closed_on", "2026-11-20", "reason", "Di nuovo")
	if r.codice != 200 {
		t.Fatalf("chiusa: %d", r.codice)
	}
	contiene(t, "chiusa", r.corpo, errore, "<h2>Rimborsata</h2>", `id="reopen-form"`)
	nonContiene(t, "chiusa", r.corpo, `id="close-form"`)
	for nome, x := range map[string]string{"cestino": sid(cestino), "assente": "999", "zero": "0", "testo": "abc"} {
		r := b.vai("POST", "/sales/"+x+"/chiudi?stato=issued", moduloChiusura(b, "operation", "return", "closed_on", "2026-11-20", "reason", "Reso"), nil)
		if !redirectA(r, "/sales?stato=issued") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, b.vai("GET", r.location, nil, nil).corpo, errore)
	}
	if r := b.vai("POST", "/sales/"+sid(id)+"/chiudi?p=2", url.Values{"_csrf_token": {b.token}, "closure": {"x"}}, nil); !redirectA(r, "/sales/"+sid(id)+"?p=2") {
		t.Errorf("senza closure: %d %q", r.codice, r.location)
	}
	if g := b.vai("GET", "/sales/"+sid(id), nil, nil); strings.Contains(g.corpo, "flash-errore") {
		t.Error("senza closure con un messaggio")
	}
	if p.conta(t, `SELECT count(*) FROM vendite WHERE stato = 'issued'`) != 2 || p.conta(t, `SELECT count(*) FROM eventi_audit`) != 0 {
		t.Error("è cambiato qualcosa")
	}
}

// inventario: VEN-17
// La riapertura del titolare: 302 alla scheda con i filtri e «Vendita riaperta.»; la vendita torna emessa senza la riga della
// chiusura, con il modulo della chiusura di nuovo; sale.reopened con il motivo ripulito («\r\n» come «\n»). Il motivo vuoto
// «Scrivi il motivo della riapertura.» (200, il modulo con quanto scritto); una vendita non chiusa «Riapertura non
// consentita.» sulla scheda, una che non c'è o nel cestino sul registro; un modulo senza reopen[reason] torna alla scheda
// senza messaggio. Il dipendente: «Operazione riservata al titolare.» e niente cambia.
func TestRiapriVenditaDallaScheda(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "returned", 2026, 4, nil, false)
	emessa := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "", 2026, 5, nil, false)
	cestino := p.vendita(t, "2026-10-16", "Etsy", "Spilla buttata", "Acquirente Due", "annulled", 2026, 6, nil, true)
	dip := dipendenteDentro(t, p.h)
	dip.vai("GET", "/sales/"+sid(id), nil, nil)
	if r := riapriDalla(dip, id, "?p=2", ptr("Forgiata")); !redirectA(r, "/sales/"+sid(id)+"?p=2") {
		t.Fatalf("dipendente: %d %q", r.codice, r.location)
	} else {
		contiene(t, "dipendente", dip.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione riservata al titolare.</div>`)
	}
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	r := riapriDalla(b, id, "?cerca=x", ptr(" \r\n "))
	if r.codice != 200 {
		t.Fatalf("motivo vuoto: %d", r.codice)
	}
	contiene(t, "motivo vuoto", r.corpo, `<div role="alert" class="flash flash-errore">Scrivi il motivo della riapertura.</div>`,
		`action="/sales/`+sid(id)+`/riapri?cerca=x"`, codaRiapertura(" \n "))
	for nome, x := range map[string]string{"cestino": sid(cestino), "assente": "999", "zero": "0"} {
		r := b.vai("POST", "/sales/"+x+"/riapri?stato=annulled", url.Values{"_csrf_token": {b.token}, "reopen[reason]": {"Motivo"}}, nil)
		if !redirectA(r, "/sales?stato=annulled") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Riapertura non consentita.</div>`)
	}
	n := riapriDalla(b, emessa, "", ptr("Motivo"))
	if n.codice != 200 {
		t.Fatalf("emessa: %d", n.codice)
	}
	contiene(t, "emessa", n.corpo, `<div role="alert" class="flash flash-errore">Riapertura non consentita.</div>`, `id="close-form"`)
	for nome, v := range map[string]url.Values{"senza reopen": {"_csrf_token": {b.token}}, "senza motivo": {"_csrf_token": {b.token}, "reopen[altro]": {"x"}}} {
		if r := b.vai("POST", "/sales/"+sid(id)+"/riapri", v, nil); !redirectA(r, "/sales/"+sid(id)) {
			t.Errorf("%s: %d %q", nome, r.codice, r.location)
		}
	}
	if p.conta(t, `SELECT count(*) FROM vendite WHERE stato = 'issued'`) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit`) != 0 {
		t.Fatal("è cambiato qualcosa")
	}
	r = riapriDalla(b, id, "?cerca=x", ptr("  Il reso\r\nnon era di questa vendita "))
	if !redirectA(r, "/sales/"+sid(id)+"?cerca=x") {
		t.Fatalf("riapertura: %d %q", r.codice, r.location)
	}
	g := b.vai("GET", r.location, nil, nil)
	contiene(t, "riaperta", g.corpo, `<div role="status" class="flash flash-info">Vendita riaperta.</div>`, "<h2>Emessa</h2>", `id="close-form"`)
	nonContiene(t, "riaperta", g.corpo, `id="reopen-form"`, `sale-detail-closure`)
	if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND stato = 'issued' AND data_chiusura IS NULL AND motivo_chiusura IS NULL`, id) != 1 {
		t.Error("vendita non riaperta")
	}
	if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.reopened' AND id_risorsa = ? AND attore = 'titolare@esempio.it' AND
		dati = ?`, sid(id), `{"reason":"Il reso\nnon era di questa vendita"}`) != 1 {
		t.Error("audit")
	}
}

// venditeChiusuraGuasta hanno una vendita (emessa o chiusa) e rispondono a chiusura e riapertura con l'errore dato.
type venditeChiusuraGuasta struct {
	venditeFinte
	stato string
	err   error
}

func (v venditeChiusuraGuasta) Dettaglio(_ context.Context, id int64) (vendite.Scheda, error) {
	a, n := int64(2026), int64(1)
	return vendite.Scheda{Riga: vendite.Riga{ID: id, Anno: &a, Numero: &n, DataVendita: "2026-11-03", Canale: "Etsy",
		Descrizione: "Anello inventato", Acquirente: "Acquirente Prova", Stato: v.stato}, MesiGaranzia: 24}, nil
}

func (v venditeChiusuraGuasta) Chiudi(context.Context, int64, string, *string, *string, audit.Contesto) error {
	return v.err
}

func (v venditeChiusuraGuasta) Riapri(context.Context, int64, *string, audit.Contesto) error {
	return v.err
}

// inventario: VEN-16, VEN-17
// Un guasto del database: la chiusura ridisegna la scheda con «Chiusura non consentita: …» e i valori scritti, la
// riapertura con «Riapertura non consentita.», tutte e due con una riga nel registro dell'applicazione. Senza le vendite la
// pagina d'errore.
func TestChiusuraERiaperturaGuasti(t *testing.T) {
	p := facciaConVendite(t, nil)
	for _, stato := range []string{vendite.StatoEmessa, vendite.StatoReso} {
		reg := &bytes.Buffer{}
		o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), accounts.NuoviUtenti(p.d, o))
		dd.Orologio, dd.Limiti, dd.Vendite = o, ratelimit.Nuovo(o), venditeChiusuraGuasta{stato: stato, err: errors.New("database guasto")}
		h, _, e := costruisciInterna(dd, nil)
		if e != nil {
			t.Fatal(e)
		}
		b := titolareDentro(t, h)
		b.vai("GET", "/sales", nil, nil)
		if stato == vendite.StatoEmessa {
			r := chiudiDalla(b, 7, "", "operation", "refund", "closed_on", "2026-11-20", "reason", "Scritto a mano")
			if r.codice != 200 {
				t.Fatalf("chiusura: %d", r.codice)
			}
			contiene(t, "chiusura", r.corpo, `<div role="alert" class="flash flash-errore">Chiusura non consentita: verifica data e motivo obbligatori.</div>`,
				`<option value="refund" selected>Rimborso totale</option>`, "Scritto a mano</textarea>")
			if !strings.Contains(reg.String(), "chiusura della vendita non riuscita") || !strings.Contains(reg.String(), "database guasto") {
				t.Errorf("registro %q", reg.String())
			}
		} else {
			r := riapriDalla(b, 7, "", ptr("Scritto a mano"))
			if r.codice != 200 {
				t.Fatalf("riapertura: %d", r.codice)
			}
			contiene(t, "riapertura", r.corpo, `<div role="alert" class="flash flash-errore">Riapertura non consentita.</div>`, codaRiapertura("Scritto a mano"))
			if !strings.Contains(reg.String(), "riapertura della vendita non riuscita") || !strings.Contains(reg.String(), "database guasto") {
				t.Errorf("registro %q", reg.String())
			}
		}
	}
	senza := facciaConAltreVendite(t, p, nil)
	b := titolareDentro(t, senza)
	b.vai("GET", "/", nil, nil)
	if r := chiudiDalla(b, 7, "", "operation", "return"); r.codice != 500 {
		t.Errorf("chiusura senza vendite: %d", r.codice)
	}
	if r := riapriDalla(b, 7, "", ptr("x")); r.codice != 500 {
		t.Errorf("riapertura senza vendite: %d", r.codice)
	}
}

// inventario: VEN-16, VEN-17, ACC-17
// Il CSRF: la chiusura e la riapertura senza il token (o con un token sbagliato) sono rifiutate con 403, per il titolare e
// per il dipendente, e niente cambia; senza accesso portano al login.
func TestChiusuraERiaperturaCSRF(t *testing.T) {
	p := facciaConVendite(t, nil)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	chiusa := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "returned", 2026, 5, nil, false)
	chiudi := url.Values{"closure[operation]": {"return"}, "closure[closed_on]": {"2026-11-20"}, "closure[reason]": {"Reso"}}
	riapri := url.Values{"reopen[reason]": {"Motivo"}}
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		b.vai("GET", "/sales/"+sid(emessa), nil, nil)
		for _, token := range []string{"", "sbagliato"} {
			for percorso, v := range map[string]url.Values{"/sales/" + sid(emessa) + "/chiudi": chiudi, "/sales/" + sid(chiusa) + "/riapri": riapri} {
				f := cloneValues(v)
				if token != "" {
					f.Set("_csrf_token", token)
				}
				if r := b.vai("POST", percorso, f, nil); r.codice != 403 {
					t.Errorf("%s %s token %q: %d %q", nome, percorso, token, r.codice, r.location)
				}
			}
		}
	}
	fuori := nuovoBrowser(t, p.h)
	if r := fuori.vai("POST", "/sales/"+sid(emessa)+"/chiudi", chiudi, nil); r.codice == 200 || r.codice == 302 && r.location != "/login" {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND stato = 'issued'`, emessa) != 1 ||
		p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND stato = 'returned'`, chiusa) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit`) != 0 {
		t.Error("senza CSRF è cambiato qualcosa")
	}
}
