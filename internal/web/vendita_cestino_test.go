package web

import (
	"bytes"
	"context"
	"log/slog"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Il cestino delle vendite (slice 158, VEN-18 spostamento, pagina e ripristino), come il pulsante #trash-sale e l'evento
// trash di SalesLive, l'evento restore e le righe «Vendita» di TrashLive e trash_live_test.exs dello standalone a
// go-baseline, senza LiveView. Tutti i dati sono inventati. L'orologio è fermo al 22/11/2026 09:00 UTC (10:00 a Roma).

// provaCestinoVendite è la faccia interna con un database vero, le vendite e le buste vere (il cestino delle vendite sta
// nelle buste) e il registro dell'applicazione.
type provaCestinoVendite struct {
	provaVendite
	o   *clock.Finto
	reg *bytes.Buffer
	b   *buste.Buste
}

func facciaConCestinoVendite(t *testing.T) provaCestinoVendite {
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
	var reg bytes.Buffer
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(&reg, &slog.HandlerOptions{Level: slog.LevelDebug})),
		accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti = o, ratelimit.Nuovo(o)
	dd.Vendite = vendite.Nuove(d, o)
	bb := buste.Nuove(d, o)
	dd.Buste = bb
	h, _, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	return provaCestinoVendite{provaVendite: provaVendite{h: h, d: d}, o: o, reg: &reg, b: bb}
}

// cestinoVenditaAtteso è il riquadro di «🗑 Sposta nel cestino» della scheda (D-138), con i filtri query dell'azione.
func cestinoVenditaAtteso(id int64, query, csrf string) string {
	return `<div class="vendita-azioni">
<form action="/sales/` + sid(id) + `/cestino` + query + `" method="post" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + csrf + `">
<button id="trash-sale" type="submit" class="pulsante-cestino" data-confirm="Spostare questa vendita nel cestino? Resta recuperabile. Finché resta nel cestino il QR del pacco non apre la garanzia.">🗑 Sposta nel cestino</button>
</form>
</div>
`
}

// rigaCestinoVendita è la riga della pagina /cestino per una vendita (D-137: numero davanti alla descrizione, stato in
// italiano), con «↩ Ripristina» se ripristina (solo il titolare).
func rigaCestinoVendita(b *browser, id int64, etichetta, acquirente, stato, il string, giorni string, scaduta, ripristina bool) string {
	s := `<li id="trash-sale-` + sid(id) + `" class="cestino-voce">` + "\n" +
		`<div class="cestino-testo"><span class="cestino-tipo">Vendita</span> <span id="trash-label-sale-` + sid(id) + `" class="forte">` + etichetta + `</span>` + "\n" +
		`<div class="sotto">` + acquirente + ` · ` + stato + ` · cestinato il ` + il + `</div></div>` + "\n" +
		`<div class="cestino-giorni"><div id="trash-days-sale-` + sid(id) + `" class="cestino-numero">` + giorni + `</div><div class="cestino-unita">giorni</div></div>` + "\n"
	if scaduta {
		s += `<span class="cestino-scaduta">Finestra scaduta</span>` + "\n"
	}
	if ripristina {
		s += `<form action="/cestino/sale/` + sid(id) + `/ripristina" method="post" data-invio-unico><input name="_csrf_token" type="hidden" value="` + b.token +
			`"><button id="restore-sale-` + sid(id) + `" type="submit" class="pulsante-contorno" data-confirm="Riportare questo elemento fra quelli attivi?">↩ Ripristina</button></form>` + "\n"
	}
	return s + `</li>`
}

// formEliminaVendita è il modulo di «Elimina definitivamente» di una vendita (slice 159), con la domanda dello
// standalone e la frase della D-138.
func formEliminaVendita(b *browser, id int64) string {
	return `<form action="/cestino/sale/` + sid(id) + `/elimina" method="post" data-invio-unico><input name="_csrf_token" type="hidden" value="` + b.token +
		`"><input name="confirm" type="hidden" value="1"><button id="purge-sale-` + sid(id) + `" type="submit" class="pulsante-cestino" ` +
		`data-confirm="Eliminare definitivamente questo elemento? Un backup verificato è obbligatorio e l&#39;operazione non può essere annullata. ` +
		`Il QR del pacco non funzionerà mai più.">Elimina definitivamente</button></form>`
}

const (
	flashSpostata    = `<div role="status" class="flash flash-info">Vendita spostata nel cestino.</div>`
	flashNonSpostata = `<div role="alert" class="flash flash-errore">Vendita non spostata nel cestino.</div>`
	flashSoloTitol   = `<div role="alert" class="flash flash-errore">Operazione riservata al titolare.</div>`
)

// inventario: VEN-18
// Lo stato della bozza che la guardia dello spostamento (buste, che non importa vendite) esclude è quello delle vendite:
// se uno dei due cambia, una bozza finirebbe nel cestino o un'emessa non ci andrebbe più.
func TestStatoBozzaUgualeNeiDuePacchetti(t *testing.T) {
	if buste.StatoVenditaBozza != vendite.StatoBozza {
		t.Errorf("buste.StatoVenditaBozza = %q, vendite.StatoBozza = %q", buste.StatoVenditaBozza, vendite.StatoBozza)
	}
}

// inventario: VEN-18
// Il pulsante come il :if dello standalone: solo per il titolare e solo su una vendita non in bozza (emessa, reso,
// rimborsata, annullata), con la domanda della D-138 e i filtri del registro nell'azione; mai per il dipendente, mai su una
// bozza (che ha «Elimina bozza»).
func TestCestinoVenditaPulsante(t *testing.T) {
	p := facciaConCestinoVendite(t)
	var non []int64
	for i, stato := range []string{"issued", "returned", "refunded", "annulled"} {
		non = append(non, p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", stato, 2026, int64(i+1), nil, false))
	}
	bozza := p.vendita(t, "2026-10-15", "eBay", "Bozza inventata", "Acquirente Due", "", 0, 0, nil, false)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	tit.vai("GET", "/sales", nil, nil) // il token CSRF della sessione dopo l'accesso
	dip.vai("GET", "/sales", nil, nil)
	for _, id := range non {
		contiene(t, "titolare "+sid(id), tit.vai("GET", "/sales/"+sid(id), nil, nil).corpo, cestinoVenditaAtteso(id, "", tit.token))
		contiene(t, "filtri "+sid(id), tit.vai("GET", "/sales/"+sid(id)+"?cerca=anello&canale=eBay", nil, nil).corpo,
			cestinoVenditaAtteso(id, "?cerca=anello&amp;canale=eBay", tit.token))
		nonContiene(t, "dipendente "+sid(id), dip.vai("GET", "/sales/"+sid(id), nil, nil).corpo, "trash-sale", "Sposta nel cestino")
	}
	for nome, b := range map[string]*browser{"titolare": tit, "dipendente": dip} {
		nonContiene(t, nome+" bozza", b.vai("GET", "/sales/"+sid(bozza), nil, nil).corpo, "trash-sale", "Sposta nel cestino")
		nonContiene(t, nome+" registro", b.vai("GET", "/sales", nil, nil).corpo, "trash-sale")
	}
}

// inventario: VEN-18
// Lo spostamento del titolare: il registro con i filtri e «Vendita spostata nel cestino.»; la vendita sparisce dal
// registro (anche cercata) e la scheda è «Vendita non trovata.»; il PDF con il token giusto è il 404 unico (prima del
// cestino era il 404 della D-145: il token passava); sale.trashed nel registro. La pagina /cestino ha la riga «Vendita»
// con il numero davanti alla descrizione, l'acquirente, lo stato in italiano (D-137), i giorni e, solo per il titolare,
// «↩ Ripristina»; a finestra scaduta «Elimina definitivamente» per il titolare (slice 159, con la domanda della D-138;
// l'eliminazione la prova TestCestinoVenditaElimina). Il ripristino del titolare:
// «Ripristinato.», sale.restored, la vendita di nuovo nel registro e nella scheda.
func TestCestinoVenditaSpostaERipristina(t *testing.T) {
	p := facciaConCestinoVendite(t)
	id := p.vendita(t, "2026-10-15", "Vinted", "Orologio <inventato>", "Acquirente Uno", "returned", 2026, 4, nil, false)
	altra := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "", 2026, 5, nil, false)
	rev := p.revisioneConToken(t, id, 1, tokenProva1)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	tit.vai("GET", "/sales", nil, nil) // il token CSRF della sessione dopo l'accesso
	dip.vai("GET", "/sales", nil, nil)
	pdf := func() risposta {
		return tit.vai("POST", "/sales/"+sid(id)+"/document.pdf", url.Values{"_csrf_token": {tit.token}, "revision_id": {sid(rev)},
			"public_token": {tokenProva1}}, nil)
	}
	if r := pdf(); r.codice != 404 || !strings.Contains(r.corpo, "Documento non generato: ") {
		t.Fatalf("PDF prima del cestino: %d %q", r.codice, r.corpo)
	}
	tit.vai("GET", "/sales/"+sid(id)+"?cerca=a", nil, nil)
	r := tit.vai("POST", "/sales/"+sid(id)+"/cestino?cerca=a", url.Values{"_csrf_token": {tit.token}}, nil)
	if !redirectA(r, "/sales?cerca=a") {
		t.Fatalf("spostamento: %d %q", r.codice, r.location)
	}
	g := tit.vai("GET", "/sales?cerca=a", nil, nil)
	contiene(t, "registro", g.corpo, flashSpostata, `id="sale-`+sid(altra)+`"`)
	nonContiene(t, "registro", g.corpo, `id="sale-`+sid(id)+`"`, "Orologio &lt;inventato&gt;")
	nonContiene(t, "cerca", tit.vai("GET", "/sales?cerca=Orologio", nil, nil).corpo, `id="sale-`+sid(id)+`"`)
	for nome, b := range map[string]*browser{"titolare": tit, "dipendente": dip} {
		if r := b.vai("GET", "/sales/"+sid(id), nil, nil); !redirectA(r, "/sales") {
			t.Errorf("%s scheda: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome+" scheda", b.vai("GET", "/sales", nil, nil).corpo, `<div role="alert" class="flash flash-errore">Vendita non trovata.</div>`)
	}
	if r := pdf(); r.codice != 404 || !strings.Contains(r.corpo, msgDocumentoNonDisponibile) || strings.Contains(r.corpo, "Documento non generato") {
		t.Errorf("PDF nel cestino: %d %q", r.codice, r.corpo)
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed' AND risorsa = 'sale' AND id_risorsa = ?
		AND attore = 'titolare@esempio.it' AND esito = 'ok' AND dati = '{}'`, sid(id)); n != 1 {
		t.Errorf("sale.trashed %d", n)
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.pdf_generated'`); n != 0 {
		t.Errorf("PDF scritti: %d", n)
	}
	// La pagina del cestino: la riga della vendita, il pulsante solo del titolare.
	il := "22/11/2026 10:00"
	contiene(t, "cestino titolare", tit.vai("GET", "/cestino", nil, nil).corpo,
		rigaCestinoVendita(tit, id, "V-2026-0004 · Orologio &lt;inventato&gt;", "Acquirente Uno", "Reso", il, "30", false, true))
	contiene(t, "cestino dipendente", dip.vai("GET", "/cestino", nil, nil).corpo,
		rigaCestinoVendita(dip, id, "V-2026-0004 · Orologio &lt;inventato&gt;", "Acquirente Uno", "Reso", il, "30", false, false))
	// A finestra scaduta: «Finestra scaduta» e, per il titolare, «Elimina definitivamente» (slice 159).
	p.o.Imposta(time.Date(2027, 1, 30, 9, 0, 0, 0, time.UTC))
	tit = titolareDentro(t, p.h) // la sessione di prima è scaduta
	tit.vai("GET", "/sales", nil, nil)
	c := tit.vai("GET", "/cestino", nil, nil).corpo
	contiene(t, "scaduta", c, strings.TrimSuffix(rigaCestinoVendita(tit, id, "V-2026-0004 · Orologio &lt;inventato&gt;", "Acquirente Uno",
		"Reso", il, "0", true, true), "</li>")+formEliminaVendita(tit, id)+"\n</li>")
	// Il ripristino del titolare.
	if r := tit.vai("POST", "/cestino/sale/"+sid(id)+"/ripristina", url.Values{"_csrf_token": {tit.token}}, nil); !redirectA(r, "/cestino") {
		t.Fatalf("ripristino: %d %q", r.codice, r.location)
	}
	c = tit.vai("GET", "/cestino", nil, nil).corpo
	contiene(t, "ripristinata", c, `<div role="status" class="flash flash-info">Ripristinato.</div>`, `id="trash-empty"`)
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.restored' AND risorsa = 'sale' AND id_risorsa = ?
		AND attore = 'titolare@esempio.it' AND esito = 'ok' AND dati = '{}'`, sid(id)); n != 1 {
		t.Errorf("sale.restored %d", n)
	}
	contiene(t, "di nuovo nel registro", tit.vai("GET", "/sales", nil, nil).corpo, `id="sale-`+sid(id)+`"`)
	if r := tit.vai("GET", "/sales/"+sid(id), nil, nil); r.codice != 200 || !strings.Contains(r.corpo, cestinoVenditaAtteso(id, "", tit.token)) {
		t.Errorf("scheda dopo il ripristino: %d", r.codice)
	}
}

// inventario: VEN-18, ACC-05
// I rifiuti dello spostamento: il dipendente, anche con un modulo forgiato e il suo CSRF, torna alla scheda con
// «Operazione riservata al titolare.» (owner_denied/1); senza CSRF o con uno falso 403; senza accesso /login. Il titolare
// su una bozza: la scheda con «Operazione riservata al titolare.» (come l'evento); su una vendita già nel cestino, che non
// c'è o un id malformato: il registro con «Vendita non spostata nel cestino.» (D-156). Un guasto (l'audit che non si scrive): la
// scheda con lo stesso messaggio e una riga nel registro dell'applicazione. Niente si muove in nessun caso.
func TestCestinoVenditaRifiuti(t *testing.T) {
	p := facciaConCestinoVendite(t)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	bozza := p.vendita(t, "2026-10-15", "eBay", "Bozza inventata", "Acquirente Due", "", 0, 0, nil, false)
	buttata := p.vendita(t, "2026-10-15", "eBay", "Buttata inventata", "Acquirente Tre", "", 2026, 2, nil, true)
	niente := func(cosa string) {
		t.Helper()
		if n := p.conta(t, `SELECT count(*) FROM vendite WHERE cancellata_il IS NOT NULL`); n != 1 {
			t.Errorf("%s: %d vendite nel cestino", cosa, n)
		}
		if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed'`); n != 0 {
			t.Errorf("%s: %d righe sale.trashed", cosa, n)
		}
	}
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	tit.vai("GET", "/sales", nil, nil) // il token CSRF della sessione dopo l'accesso
	dip.vai("GET", "/sales", nil, nil)
	// Il dipendente con un modulo forgiato.
	if r := dip.vai("POST", "/sales/"+sid(id)+"/cestino?stato=issued", url.Values{"_csrf_token": {dip.token}}, nil); !redirectA(r, "/sales/"+sid(id)+"?stato=issued") {
		t.Errorf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.vai("GET", "/sales/"+sid(id)+"?stato=issued", nil, nil).corpo, flashSoloTitol)
	niente("dipendente")
	for nome, csrf := range map[string]url.Values{"senza CSRF": {}, "CSRF falso": {"_csrf_token": {"falso"}}} {
		if r := tit.vai("POST", "/sales/"+sid(id)+"/cestino", csrf, nil); r.codice != 403 {
			t.Errorf("%s: %d", nome, r.codice)
		}
	}
	fuori := nuovoBrowser(t, p.h)
	fuori.vai("GET", "/login", nil, nil)
	if r := fuori.vai("POST", "/sales/"+sid(id)+"/cestino", url.Values{"_csrf_token": {fuori.token}}, nil); !redirectA(r, "/login") {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	niente("CSRF")
	// Il titolare su una bozza.
	if r := tit.vai("POST", "/sales/"+sid(bozza)+"/cestino", url.Values{"_csrf_token": {tit.token}}, nil); !redirectA(r, "/sales/"+sid(bozza)) {
		t.Errorf("bozza: %d %q", r.codice, r.location)
	}
	contiene(t, "bozza", tit.vai("GET", "/sales/"+sid(bozza), nil, nil).corpo, flashSoloTitol)
	niente("bozza")
	// Già nel cestino, che non c'è, id malformati: il registro con i filtri.
	for _, x := range []string{sid(buttata), "999", "0", "-1", "x", "%2B" + sid(buttata)} {
		r := tit.vai("POST", "/sales/"+x+"/cestino?canale=eBay", url.Values{"_csrf_token": {tit.token}}, nil)
		if !redirectA(r, "/sales?canale=eBay") {
			t.Errorf("%s: %d %q", x, r.codice, r.location)
			continue
		}
		g := tit.vai("GET", "/sales?canale=eBay", nil, nil).corpo
		contiene(t, x, g, flashNonSpostata)
		nonContiene(t, x, g, "flash-info")
	}
	niente("id")
	// Un guasto: la scheda con il messaggio, la riga nel registro dell'applicazione.
	eseguiSQL(t, p.d, `CREATE TRIGGER blocca BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.trashed' BEGIN SELECT RAISE(ABORT, 'guasto-prova-158'); END`)
	if r := tit.vai("POST", "/sales/"+sid(id)+"/cestino", url.Values{"_csrf_token": {tit.token}}, nil); !redirectA(r, "/sales/"+sid(id)) {
		t.Fatalf("guasto: %d %q", r.codice, r.location)
	}
	contiene(t, "guasto", tit.vai("GET", "/sales/"+sid(id), nil, nil).corpo, flashNonSpostata, `id="trash-sale"`)
	niente("guasto")
	contiene(t, "registro", p.reg.String(), "vendita non spostata nel cestino")
	nonContiene(t, "registro", p.reg.String(), "guasto-prova-158", "Anello inventato")
	// Una riga fissa: il solo messaggio, nessun attributo (né la causa né l'id).
	for _, r := range strings.Split(p.reg.String(), "\n") {
		if strings.Contains(r, "vendita non spostata nel cestino") && !strings.HasSuffix(r, `level=ERROR msg="vendita non spostata nel cestino"`) {
			t.Errorf("riga del registro non fissa: %q", r)
		}
	}
}

// inventario: VEN-18, ACC-05
// I rifiuti del ripristino di una vendita: il dipendente non ha il pulsante e il suo modulo forgiato (con il CSRF) va a /
// con «Operazione riservata al titolare.» (D-155: la rotta è soloTitolare; lo standalone ignora l'evento); senza CSRF 403. Il
// titolare: una vendita fuori dal cestino, che non c'è o un id malformato tornano a /cestino con «Vendita non
// ripristinata.» nel riquadro degli errori (D-136); un guasto anche con una riga fissa nel registro. Niente si muove.
func TestCestinoVenditaRipristinoRifiuti(t *testing.T) {
	p := facciaConCestinoVendite(t)
	buttata := p.vendita(t, "2026-10-15", "eBay", "Buttata inventata", "Acquirente Uno", "", 2026, 1, nil, true)
	fuori := p.vendita(t, "2026-10-15", "eBay", "Fuori inventata", "Acquirente Due", "", 2026, 2, nil, false)
	resta := func(cosa string) {
		t.Helper()
		if n := p.conta(t, `SELECT count(*) FROM vendite WHERE cancellata_il IS NOT NULL AND id = ?`, buttata); n != 1 {
			t.Errorf("%s: la vendita è uscita dal cestino", cosa)
		}
		if n := p.conta(t, `SELECT count(*) FROM vendite WHERE cancellata_il IS NOT NULL`); n != 1 {
			t.Errorf("%s: %d vendite nel cestino", cosa, n)
		}
		if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.restored'`); n != 0 {
			t.Errorf("%s: %d righe sale.restored", cosa, n)
		}
	}
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	tit.vai("GET", "/sales", nil, nil) // il token CSRF della sessione dopo l'accesso
	dip.vai("GET", "/sales", nil, nil)
	nonContiene(t, "dipendente", dip.vai("GET", "/cestino", nil, nil).corpo, "restore-sale-")
	if r := dip.vai("POST", "/cestino/sale/"+sid(buttata)+"/ripristina", url.Values{"_csrf_token": {dip.token}}, nil); !redirectA(r, "/") {
		t.Errorf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.vai("GET", "/", nil, nil).corpo, flashSoloTitol)
	resta("dipendente")
	if r := tit.vai("POST", "/cestino/sale/"+sid(buttata)+"/ripristina", url.Values{}, nil); r.codice != 403 {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	resta("CSRF")
	for _, x := range []string{sid(fuori), "999", "0", "x", "-1"} {
		if r := tit.vai("POST", "/cestino/sale/"+x+"/ripristina", url.Values{"_csrf_token": {tit.token}}, nil); !redirectA(r, "/cestino") {
			t.Errorf("%s: %d %q", x, r.codice, r.location)
		}
		c := tit.vai("GET", "/cestino", nil, nil).corpo
		contiene(t, x, c, `<div role="alert" class="flash flash-errore">Vendita non ripristinata.</div>`)
		nonContiene(t, x, c, "Ripristinato.", "Busta non ripristinata.", "flash-info")
	}
	resta("id")
	eseguiSQL(t, p.d, `CREATE TRIGGER blocca BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.restored' BEGIN SELECT RAISE(ABORT, 'guasto-prova-158'); END`)
	if r := tit.vai("POST", "/cestino/sale/"+sid(buttata)+"/ripristina", url.Values{"_csrf_token": {tit.token}}, nil); !redirectA(r, "/cestino") {
		t.Fatalf("guasto: %d %q", r.codice, r.location)
	}
	c := tit.vai("GET", "/cestino", nil, nil).corpo
	contiene(t, "guasto", c, `<div role="alert" class="flash flash-errore">Vendita non ripristinata.</div>`, `id="restore-sale-`+sid(buttata)+`"`)
	resta("guasto")
	contiene(t, "registro", p.reg.String(), "elemento non ripristinato dal cestino")
	nonContiene(t, "registro", p.reg.String(), "guasto-prova-158", "Buttata inventata")
}
