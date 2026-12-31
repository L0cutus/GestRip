package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// L'emissione dalla scheda (slice 152, VEN-11, VEN-12, VEN-13), come l'evento issue, finish/2 e il riquadro
// #issued-public-link di SalesLive e sales_live_test.exs dello standalone a go-baseline («owner configures shop and creates,
// issues…»), senza LiveView. Tutti i dati sono inventati.

const pubblicoVendite = "https://garanzie.example.test:8443"

type provaEmissione struct {
	provaVendite
	reg *bytes.Buffer
	o   *clock.Finto
}

// facciaEmissione è la faccia interna con un database vero, le vendite vere, l'indirizzo pubblico dato ("" senza) e il
// registro dell'applicazione in memoria.
func facciaEmissione(t *testing.T, pubblico string) provaEmissione {
	t.Helper()
	d, err := db.Apri(conModello(t, filepath.Join(t.TempDir(), "gestrip.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	inserisciConti(t, d, contiBase)
	reg := &bytes.Buffer{}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti = o, ratelimit.Nuovo(o)
	dd.Vendite = vendite.Nuove(d, o)
	dd.IndirizzoPubblico, dd.Configurazione = pubblico, configProva
	h, _, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	return provaEmissione{provaVendite: provaVendite{h: h, d: d}, reg: reg, o: o}
}

// profilo scrive il profilo del negozio inventato.
func (p provaEmissione) profilo(t *testing.T) {
	t.Helper()
	if _, err := p.d.Scrittura.Exec(`INSERT INTO profilo_negozio (nome, condizioni_garanzia, creato_il, aggiornato_il)
		VALUES ('Negozio Inventato', 'Condizioni inventate.', '2026-11-01T09:00:00.000000Z', '2026-11-01T09:00:00.000000Z')`); err != nil {
		t.Fatal(err)
	}
}

func (p provaEmissione) conta(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := p.d.Lettura.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// emetti manda «Emetti dati salvati» della vendita id con la query data.
func emettiDalla(b *browser, id int64, query string) risposta {
	b.t.Helper()
	return b.vai("POST", "/sales/"+sid(id)+"/emetti"+query, url.Values{"_csrf_token": {b.token}}, nil)
}

var reLinkEmesso = regexp.MustCompile(`<p id="issued-public-link" class="riquadro vendita-link">Link mostrato una volta: <a href="([^"]+)">([^<]+)</a></p>`)

// inventario: VEN-11, VEN-13
// Il pulsante: sulla scheda di una bozza «Emetti dati salvati» con la conferma dello standalone, per titolare e
// dipendente, con i filtri del registro nell'azione; non sulla vendita nuova, sul registro, su una vendita emessa o chiusa.
func TestEmettiPulsante(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	bozza := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Orologio inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	chiusa := p.vendita(t, "2026-10-16", "eBay", "Spilla inventata", "Acquirente Tre", "refunded", 2026, 2, nil, false)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/sales/"+sid(bozza)+"?cerca=bracciale", nil, nil)
		contiene(t, nome, r.corpo, `<div class="vendita-azioni">
<form action="/sales/`+sid(bozza)+`/emetti?cerca=bracciale" method="post" data-invio-unico>
<input name="_csrf_token" type="hidden" value="`+b.token+`">
<button id="issue-sale" type="submit" data-confirm="Emettere i dati salvati? Non saranno modificabili.">Emetti dati salvati</button>
</form>
`)
		nonContiene(t, nome, r.corpo, `id="issued-public-link`)
		for _, percorso := range []string{"/sales/" + sid(emessa), "/sales/" + sid(chiusa), "/sales/nuova", "/sales"} {
			nonContiene(t, nome+" "+percorso, b.vai("GET", percorso, nil, nil).corpo, `id="issue-sale"`, "Emetti dati salvati", "/emetti")
		}
	}
}

// inventario: VEN-11, VEN-12, VEN-13
// L'emissione dalla scheda, per titolare e dipendente: 302 alla scheda con i filtri e l'identificativo dell'esito; la
// prima GET mostra «Documento emesso. Conserva subito il link pubblico.», il codice, «Emessa», la revisione 1, nessun
// modulo, e «Link mostrato una volta:» con <indirizzo pubblico>/w/<token di 43 caratteri>, senza cache; l'impronta nel
// database è quella del token. Ricaricata, la pagina non ha più né link né messaggio. Il token non è nel registro
// dell'applicazione, nell'audit, nell'indirizzo o nei cookie. sale.issued con l'attore.
func TestEmettiVendita(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	for i, nome := range []string{"titolare", "dipendente"} {
		var br *browser
		if nome == "titolare" {
			br = titolareDentro(t, p.h)
		} else {
			br = dipendenteDentro(t, p.h)
		}
		id := p.vendita(t, "2025-06-30", "Etsy", "Anello inventato "+nome, "Acquirente "+nome, "", 0, 0, 15000, false)
		br.vai("GET", "/sales/"+sid(id)+"?stato=draft", nil, nil)
		r := emettiDalla(br, id, "?stato=draft")
		prefisso := "/sales/" + sid(id) + "?stato=draft&esito="
		if r.codice != 302 || !strings.HasPrefix(r.location, prefisso) || len(r.location) != len(prefisso)+22 {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		g := br.vai("GET", r.location, nil, nil)
		codice := "V-2025-000" + string(rune('1'+i))
		contiene(t, nome, g.corpo, `<div role="status" class="flash flash-info">Documento emesso. Conserva subito il link pubblico.</div>`,
			"<h2>Emessa</h2>\n", `<p id="sale-detail-code" class="vendita-codice">`+codice+`</p>`,
			`<p id="sale-detail-status">Emessa · 2025-06-30 · Etsy</p>`, "Revisione 1 · 2025-06-30 · Anello inventato "+nome)
		nonContiene(t, nome, g.corpo, `id="issue-sale"`, `id="photo-form"`, `id="delete-draft"`, "flash-errore", "/modifica")
		// Dopo l'emissione il titolare ha il modulo della correzione (slice 153), il dipendente nessun modulo.
		if nome == "titolare" {
			contiene(t, nome, g.corpo, `<form id="sale-form" action="/sales/`+sid(id)+`/correggi?stato=draft" method="post"`)
		} else {
			nonContiene(t, nome, g.corpo, `id="sale-form"`)
		}
		if c := g.h.Get("Cache-Control"); c != "no-store" {
			t.Errorf("%s: Cache-Control %q", nome, c)
		}
		m := reLinkEmesso.FindStringSubmatch(g.corpo)
		if m == nil || m[1] != m[2] || !strings.HasPrefix(m[1], pubblicoVendite+"/w/") {
			t.Fatalf("%s: riquadro del link assente o sbagliato", nome)
		}
		// Il riquadro sta subito sotto il titolo, prima del dettaglio, come nello standalone.
		if !strings.Contains(g.corpo, "<h2>Emessa</h2>\n"+m[0]+"\n"+`<div id="sale-detail"`) {
			t.Errorf("%s: il riquadro non è fra il titolo e il dettaglio", nome)
		}
		token := strings.TrimPrefix(m[1], pubblicoVendite+"/w/")
		if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(token) {
			t.Fatalf("%s: token di %d caratteri", nome, len(token))
		}
		h := sha256.Sum256([]byte(token))
		if p.conta(t, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ? AND hash_token_pubblico = ?`, id, h[:]) != 1 {
			t.Errorf("%s: l'impronta non è quella del token", nome)
		}
		if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.issued' AND id_risorsa = ? AND attore = ? AND
			dati = ?`, sid(id), map[string]string{"titolare": "titolare@esempio.it", "dipendente": "banco@esempio.it"}[nome],
			`{"document":"`+codice+`","revision":1}`) != 1 {
			t.Errorf("%s: audit", nome)
		}
		if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE instr(dati, ?) > 0 OR instr(coalesce(user_agent, ''), ?) > 0`, token, token) != 0 ||
			strings.Contains(p.reg.String(), token) || strings.Contains(r.location, token) {
			t.Errorf("%s: il token è uscito", nome)
		}
		for _, c := range br.c.Jar.Cookies(mustURL(t, br.srv.URL)) {
			if strings.Contains(c.Value, token) {
				t.Errorf("%s: il token nel cookie %s", nome, c.Name)
			}
		}
		// Ricaricata: niente link, niente messaggio.
		g2 := br.vai("GET", r.location, nil, nil)
		if g2.codice != 200 || strings.Contains(g2.corpo, token) || strings.Contains(g2.corpo, "issued-public-link") ||
			strings.Contains(g2.corpo, "Documento emesso") {
			t.Errorf("%s: il link resta dopo la ricarica (%d)", nome, g2.codice)
		}
	}
	if got := p.conta(t, `SELECT count(*) FROM vendite WHERE stato = 'issued' AND anno_documento = 2025`); got != 2 {
		t.Errorf("emesse %d", got)
	}
}

// inventario: VEN-13, VEN-14, VEN-19
// D-163 (slice 167b, voce 27): la scheda che mostra una volta sola il link e il token del PDF (dopo l'emissione e dopo la
// correzione) ha la sezione segnata data-ricarica-dal-ritorno; app.js, quando una pagina segnata è ripresa dalla cache
// avanti/indietro (pageshow con persisted), la ricarica: una GET dello stesso indirizzo, che trova il link già consumato.
// Il segno c'è solo sulla GET che consuma il link: non sulla bozza, sulla scheda ricaricata o su quella ridisegnata da un
// POST rifiutato (lì la ricarica rimanderebbe il modulo). Lo script sta in app.js, il file statico che la testa della
// pagina carica: la CSP dello standalone non ha script-src (TestIntestazioniPagina).
func TestSchedaConLinkSiRicaricaDallaCacheAvantiIndietro(t *testing.T) {
	const segno = `<section class="vendita-scheda" data-ricarica-dal-ritorno>`
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	id := p.vendita(t, "2025-06-30", "Etsy", "Anello inventato", "Acquirente Uno", "", 0, 0, 15000, false)
	b := titolareDentro(t, p.h)
	nonContiene(t, "bozza", b.vai("GET", "/sales/"+sid(id), nil, nil).corpo, "data-ricarica-dal-ritorno")
	r := emettiDalla(b, id, "")
	g := b.vai("GET", r.location, nil, nil)
	contiene(t, "emissione", g.corpo, segno+"\n<h2>Emessa</h2>\n"+`<p id="issued-public-link"`,
		`<script defer src="`+percorsoAsset("app.js")+`"></script>`)
	if g.h.Get("Cache-Control") != "no-store" || !strings.Contains(g.corpo, `name="public_token" value="`) ||
		strings.Contains(g.corpo, `name="public_token" value=""`) {
		t.Errorf("emissione: senza no-store o senza il token del PDF")
	}
	ric := b.vai("GET", r.location, nil, nil).corpo
	nonContiene(t, "ricaricata", ric, "data-ricarica-dal-ritorno", "issued-public-link")
	contiene(t, "ricaricata: token del PDF vuoto", ric, `name="public_token" value=""`)
	rif := correggiDalla(b, id, "", "sale_on", "2027-01-02")
	if rif.codice != 200 {
		t.Fatalf("correzione rifiutata: %d", rif.codice)
	}
	nonContiene(t, "correzione rifiutata", rif.corpo, "data-ricarica-dal-ritorno")
	p.o.Sposta(time.Hour)
	r = correggiDalla(b, id, "", "sale_on", "2025-06-30", "channel", "Etsy", "item_description", "Anello corretto",
		"buyer_display_name", "Acquirente Uno", "price_euros", "150,00", "warranty_months", "24")
	if r.codice != 302 {
		t.Fatalf("correzione: %d", r.codice)
	}
	contiene(t, "correzione", b.vai("GET", r.location, nil, nil).corpo, segno+"\n<h2>Emessa</h2>\n"+`<p id="issued-public-link"`)
	nonContiene(t, "correzione ricaricata", b.vai("GET", r.location, nil, nil).corpo, "data-ricarica-dal-ritorno")
	contiene(t, "app.js", string(leggiStatico("app.js")), `window.addEventListener("pageshow", event => {
  if (event.persisted && document.querySelector("[data-ricarica-dal-ritorno]")) location.reload()
})`)
}

// inventario: VEN-13
// Il link si mostra solo nella sessione che ha emesso e solo sulla sua vendita: un'altra sessione (anche dello stesso
// utente) con lo stesso indirizzo non lo vede e non lo consuma, una HEAD non lo consuma, lo stesso identificativo su
// un'altra vendita non vale; dopo durataEsito non vale più.
func TestEmettiLinkSoloPerChiEmette(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	id := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	altra := p.vendita(t, "2026-11-04", "Vinted", "Collana inventata", "Acquirente Tre", "", 0, 0, nil, false)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	r := emettiDalla(b, id, "")
	esito := strings.TrimPrefix(r.location, "/sales/"+sid(id)+"?esito=")
	altroUtente := dipendenteDentro(t, p.h)
	stessoUtente := titolareDentro(t, p.h)
	for nome, x := range map[string]*browser{"altro utente": altroUtente, "stesso utente, altro accesso": stessoUtente} {
		if g := x.vai("GET", r.location, nil, nil); g.codice != 200 || strings.Contains(g.corpo, "issued-public-link") || strings.Contains(g.corpo, "Documento emesso") {
			t.Errorf("%s: %d vede il link", nome, g.codice)
		}
	}
	if g := b.vai("GET", "/sales/"+sid(altra)+"?esito="+esito, nil, nil); strings.Contains(g.corpo, "issued-public-link") {
		t.Error("il link su un'altra vendita")
	}
	if g := b.vai("HEAD", r.location, nil, nil); g.codice != 200 {
		t.Errorf("HEAD %d", g.codice)
	}
	if g := b.vai("GET", r.location, nil, nil); !strings.Contains(g.corpo, `id="issued-public-link"`) {
		t.Fatal("il link non arriva a chi ha emesso dopo gli altri tentativi")
	}
	// Scaduto: dopo durataEsito non si mostra più.
	id2 := p.vendita(t, "2026-11-05", "Vinted", "Orecchini inventati", "Acquirente Quattro", "", 0, 0, nil, false)
	b.vai("GET", "/sales/"+sid(id2), nil, nil)
	r2 := emettiDalla(b, id2, "")
	p.o.Sposta(durataEsito)
	if g := b.vai("GET", r2.location, nil, nil); strings.Contains(g.corpo, "issued-public-link") {
		t.Error("link scaduto mostrato")
	}
}

// inventario: VEN-11, VEN-12
// Senza indirizzo_pubblico (D-145, come la D-46 delle buste): l'emissione si rifiuta prima di toccare qualunque cosa,
// per titolare e dipendente, con «Documento non emesso: manca … .» sulla scheda della bozza; nessun numero consumato
// (contatore invariato), nessuna revisione, nessuna riga d'audit, la bozza intatta e ancora con «Emetti dati salvati».
func TestEmettiSenzaIndirizzoPubblico(t *testing.T) {
	p := facciaEmissione(t, "")
	p.profilo(t)
	if _, err := p.d.Scrittura.Exec(`INSERT INTO sequenze_documenti_cortesia (anno, ultimo_numero) VALUES (2026, 7)`); err != nil {
		t.Fatal(err)
	}
	id := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	var prima string
	if err := p.d.Lettura.QueryRow(`SELECT stato || aggiornato_il || descrizione FROM vendite WHERE id = ?`, id).Scan(&prima); err != nil {
		t.Fatal(err)
	}
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		b.vai("GET", "/sales/"+sid(id), nil, nil)
		r := emettiDalla(b, id, "?cerca=x")
		if !redirectA(r, "/sales/"+sid(id)+"?cerca=x") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		g := b.vai("GET", r.location, nil, nil)
		contiene(t, nome, g.corpo, `<div role="alert" class="flash flash-errore">Documento non emesso: manca «indirizzo_pubblico = https://host[:porta]» in `+
			configProva+`, poi riavvia gestrip serve con «`, "<h2>Bozza</h2>", `id="issue-sale"`)
		nonContiene(t, nome, g.corpo, "issued-public-link", "/w/", "Documento emesso")
	}
	var dopo string
	if err := p.d.Lettura.QueryRow(`SELECT stato || aggiornato_il || descrizione FROM vendite WHERE id = ?`, id).Scan(&dopo); err != nil {
		t.Fatal(err)
	}
	if dopo != prima || p.conta(t, `SELECT ultimo_numero FROM sequenze_documenti_cortesia WHERE anno = 2026`) != 7 ||
		p.conta(t, `SELECT count(*) FROM revisioni_vendite`)+p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.%'`) != 0 {
		t.Fatal("il rifiuto ha toccato qualcosa")
	}
}

// venditeRegistroGuasto emettono davvero poco (un token inventato) e hanno il registro guasto finché guasto è vero.
type venditeRegistroGuasto struct {
	venditeFinte
	guasto *bool
}

func (v venditeRegistroGuasto) Emetti(context.Context, int64, audit.Contesto) (vendite.Emissione, error) {
	return vendite.Emissione{Codice: "V-2026-0001", Revisione: 1, Token: "TOKENINVENTATO0123456789abcdefghijklmnopqr"}, nil
}

func (v venditeRegistroGuasto) Dettaglio(_ context.Context, id int64) (vendite.Scheda, error) {
	a, n := int64(2026), int64(1)
	return vendite.Scheda{Riga: vendite.Riga{ID: id, Anno: &a, Numero: &n, DataVendita: "2026-11-03", Canale: "Etsy",
		Descrizione: "Anello inventato", Acquirente: "Acquirente Prova", Stato: vendite.StatoEmessa}}, nil
}

func (v venditeRegistroGuasto) Registro(ctx context.Context, f vendite.Filtri) (vendite.Registro, error) {
	if *v.guasto {
		return vendite.Registro{}, errors.New("registro guasto")
	}
	return v.venditeFinte.Registro(ctx, f)
}

// inventario: VEN-13
// Un guasto nella lettura del registro dopo l'emissione dà la pagina d'errore ma non consuma il link: ricaricata la
// scheda, il link e il messaggio ci sono ancora (una volta).
func TestEmettiLinkNonConsumatoDaUnGuasto(t *testing.T) {
	p := facciaConVendite(t, nil)
	guasto := false
	o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, accounts.NuoviUtenti(p.d, o))
	dd.Orologio, dd.Limiti, dd.Vendite, dd.IndirizzoPubblico = o, ratelimit.Nuovo(o), venditeRegistroGuasto{guasto: &guasto}, pubblicoVendite
	h, _, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := titolareDentro(t, h)
	b.vai("GET", "/sales", nil, nil)
	r := emettiDalla(b, 7, "")
	guasto = true
	if g := b.vai("GET", r.location, nil, nil); g.codice != 500 || strings.Contains(g.corpo, "TOKENINVENTATO") {
		t.Fatalf("con il guasto: %d", g.codice)
	}
	guasto = false
	g := b.vai("GET", r.location, nil, nil)
	contiene(t, "dopo il guasto", g.corpo, `Link mostrato una volta: <a href="`+pubblicoVendite+`/w/TOKENINVENTATO0123456789abcdefghijklmnopqr">`,
		"Documento emesso. Conserva subito il link pubblico.")
	if g := b.vai("GET", r.location, nil, nil); strings.Contains(g.corpo, "TOKENINVENTATO") {
		t.Error("il link resta dopo la seconda lettura")
	}
}

// inventario: VEN-11
// I rifiuti: senza profilo del negozio «Configura prima il profilo negozio.» sulla scheda (la bozza resta, il numero non
// si consuma); una vendita già emessa «Operazione non consentita.» sulla scheda; una che non c'è, nel cestino o un id
// illeggibile il registro con «Operazione non consentita.» e i filtri; senza token il 403, senza accesso il login. Nessun
// rifiuto nel registro dell'applicazione.
func TestEmettiRifiuti(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	bozza := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Orologio inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	cestino := p.vendita(t, "2026-10-20", "eBay", "Collana buttata", "Acquirente Cestino", "", 0, 0, nil, true)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		b.vai("GET", "/sales/"+sid(bozza), nil, nil)
		r := emettiDalla(b, bozza, "?cerca=x")
		if !redirectA(r, "/sales/"+sid(bozza)+"?cerca=x") {
			t.Fatalf("%s senza profilo: %d %q", nome, r.codice, r.location)
		}
		g := b.vai("GET", r.location, nil, nil)
		contiene(t, nome, g.corpo, `<div role="alert" class="flash flash-errore">Configura prima il profilo negozio.</div>`, `id="issue-sale"`)
		nonContiene(t, nome, g.corpo, "issued-public-link")
		r = emettiDalla(b, emessa, "?cerca=x")
		if !redirectA(r, "/sales/"+sid(emessa)+"?cerca=x") {
			t.Fatalf("%s emessa: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome+" emessa", b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`)
		for _, x := range []string{sid(cestino), "999", "0", "abc", "-1"} {
			r = b.vai("POST", "/sales/"+x+"/emetti?cerca=x", url.Values{"_csrf_token": {b.token}}, nil)
			if !redirectA(r, "/sales?cerca=x") {
				t.Fatalf("%s %s: %d %q", nome, x, r.codice, r.location)
			}
			contiene(t, nome+" "+x, b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`)
		}
		if r := b.vai("POST", "/sales/"+sid(bozza)+"/emetti", url.Values{}, nil); r.codice != 403 {
			t.Errorf("%s senza token: %d", nome, r.codice)
		}
	}
	if r := nuovoBrowser(t, p.h).vai("POST", "/sales/"+sid(bozza)+"/emetti", url.Values{}, nil); r.codice == 302 && r.location == "/login" || r.codice == 403 {
		// senza accesso: il login o il 403 del token mancante, mai l'emissione
	} else {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	if p.conta(t, `SELECT count(*) FROM vendite WHERE stato = 'issued'`) != 1 || p.conta(t, `SELECT count(*) FROM revisioni_vendite`) != 0 ||
		p.conta(t, `SELECT count(*) FROM sequenze_documenti_cortesia`) != 0 || p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.issued'`) != 0 {
		t.Fatal("un rifiuto ha scritto")
	}
	if strings.Contains(p.reg.String(), "level=ERROR") {
		t.Errorf("registro: %q", p.reg.String())
	}
}

// venditeEmissioneGuasta rispondono all'emissione con l'errore dato.
type venditeEmissioneGuasta struct {
	venditeFinte
	err error
}

func (v venditeEmissioneGuasta) Emetti(context.Context, int64, audit.Contesto) (vendite.Emissione, error) {
	return vendite.Emissione{}, v.err
}

// inventario: VEN-11
// Un guasto (database, catena, dati della revisione): la scheda con «Operazione non consentita.» e una riga nel registro
// dell'applicazione con la causa; mai un link. Senza le vendite la pagina d'errore.
func TestEmettiGuasti(t *testing.T) {
	p := facciaConVendite(t, nil)
	for nome, err := range map[string]error{"database": errors.New("database guasto"), "catena": vendite.ErrCatenaNonValida,
		"revisione": vendite.ErrRevisioneNonValida} {
		reg := &bytes.Buffer{}
		o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), accounts.NuoviUtenti(p.d, o))
		dd.Orologio, dd.Limiti, dd.Vendite, dd.IndirizzoPubblico = o, ratelimit.Nuovo(o), venditeEmissioneGuasta{err: err}, pubblicoVendite
		h, _, e := costruisciInterna(dd, nil)
		if e != nil {
			t.Fatal(e)
		}
		b := titolareDentro(t, h)
		b.vai("GET", "/sales", nil, nil)
		r := emettiDalla(b, 7, "?cerca=x")
		if !redirectA(r, "/sales/7?cerca=x") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		if !strings.Contains(reg.String(), "vendita non emessa") || !strings.Contains(reg.String(), err.Error()) {
			t.Errorf("%s: registro %q", nome, reg.String())
		}
	}
	senza := facciaConAltreVendite(t, p, nil)
	b := titolareDentro(t, senza)
	b.vai("GET", "/", nil, nil)
	if r := emettiDalla(b, 7, ""); r.codice != 500 {
		t.Errorf("senza vendite: %d", r.codice)
	}
}
