package web

import (
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/buste"
)

// I link pubblici della slice 198 (D-189, D-190, D-191, Stefano 14/12/2026), solo Go: «Spegni il link» del lotto e
// «Revoca il link» dell'artigiano (solo il titolare, con il CSRF), l'avviso partito senza link dopo la revoca del
// titolare, e l'X-Robots-Tag su /r/, /stato/ e /lotto/. Nomi e indirizzi inventati.

// inventario: ORE-14
// «Spegni il link» sulla pagina di un lotto inviato: il dipendente non vede il pulsante e, se lo forza, torna alla
// pagina del lotto con «Solo il titolare può spegnere il link del lotto.» senza scrivere; senza token 403. Il
// titolare lo vede e lo tocca: torna alla pagina con «Link del lotto spento…», ready_lot.link_disabled, la pagina dice
// «spento dal titolare il …» senza più il pulsante e il link pubblico è il rifiuto; un secondo tocco dice che non c'è
// niente da spegnere.
func TestSpegniLinkLottoDallaPagina(t *testing.T) {
	h, d, o := facciaConBusteE(t, nil, indirizzoPubblicoProva)
	l := lottoConOreficeria(t, d)
	uno := prontaDelLotto(t, d, o, "", "Uno")
	eseguiSQL(t, d, `UPDATE buste SET lotto_avviso_id = ? WHERE id = ?`, l, uno)
	eseguiSQL(t, d, `UPDATE lotti_avviso SET inviato_il = '2026-10-31T08:30:00.000000Z' WHERE id = ?`, l)
	dip := dipendenteDentro(t, h)
	r := dip.vai("GET", percorsoLotto(l), nil, nil)
	contiene(t, "dipendente", r.corpo, `<span id="ready-lot-gone-link">Il link mandato all&#39;oreficeria vale fino al 29/01/2027 09:30.</span>`)
	nonContiene(t, "dipendente", r.corpo, "ready-lot-disable-link")
	if r := dip.vai("POST", percorsoLotto(l)+"/spegni-link", nil, nil); r.codice != 403 {
		t.Fatalf("senza token: %d", r.codice)
	}
	r = dip.vai("POST", percorsoLotto(l)+"/spegni-link", modulo(dip), nil)
	if r.codice != 302 || r.location != percorsoLotto(l) {
		t.Fatalf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente rifiutato", seguiRedirect(t, dip, r).corpo, `<div role="alert" class="flash flash-errore">Solo il titolare può spegnere il link del lotto.</div>`)
	if contaRighe(t, d, `SELECT count(*) FROM lotti_avviso WHERE link_spento_il IS NOT NULL`)+
		contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'ready_lot.link_disabled'`) != 0 {
		t.Fatal("il dipendente ha spento il link")
	}
	tit := titolareDentro(t, h)
	r = tit.vai("GET", percorsoLotto(l), nil, nil)
	contiene(t, "titolare", r.corpo, `<form id="ready-lot-disable-link-form" action="/ready-lots/`+itoa(l)+`/spegni-link" method="post" data-invio-unico><input name="_csrf_token" type="hidden" value="`+tit.token+`"><button id="ready-lot-disable-link" type="submit" class="pulsante-contorno" data-confirm="Spegnere il link del lotto? L&#39;oreficeria non potrà più aprirlo e il lotto non si potrà più reinviare.">Spegni il link</button></form>`)
	if r := tit.vai("POST", percorsoLotto(l)+"/spegni-link", nil, nil); r.codice != 403 {
		t.Fatalf("titolare senza token: %d", r.codice)
	}
	r = tit.vai("POST", percorsoLotto(l)+"/spegni-link", modulo(tit), nil)
	if r.codice != 302 || r.location != percorsoLotto(l) {
		t.Fatalf("spegni: %d %q", r.codice, r.location)
	}
	r = seguiRedirect(t, tit, r)
	contiene(t, "spento", r.corpo, `<div role="status" class="flash flash-info">Link del lotto spento: l&#39;oreficeria non lo apre più.</div>`,
		`<span id="ready-lot-gone-link">Il link mandato all&#39;oreficeria è stato spento dal titolare il 31/10/2026 10:00.</span>`)
	nonContiene(t, "spento", r.corpo, "ready-lot-disable-link")
	if n := contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'ready_lot.link_disabled' AND attore = 'titolare@esempio.it' AND id_risorsa = '`+itoa(l)+`'`); n != 1 {
		t.Fatalf("audit: %d", n)
	}
	// Lo storico non offre più il reinvio.
	nonContiene(t, "storico", tit.vai("GET", percorsoStoricoLotto(l), nil, nil).corpo, "ready-lot-resend")
	r = tit.vai("POST", percorsoLotto(l)+"/spegni-link", modulo(tit), nil)
	contiene(t, "di nuovo", seguiRedirect(t, tit, r).corpo, `<div role="alert" class="flash flash-errore">Il link di questo lotto non è acceso: niente da spegnere.</div>`)
}

// inventario: ART-23, RIP-S-25
// «Revoca il link» nel riquadro del link dell'artigiano: solo per il titolare. Il dipendente non lo vede e, se lo
// forza, torna alla scheda con «Solo il titolare può revocare il link dell'artigiano.»; senza token 403. Il titolare
// lo tocca: «Link dell'artigiano revocato…», repair.artisan_link_revoked, il link di prima è il 404 della pagina
// dell'artigiano e la scheda ne mostra uno nuovo («g2.1.»), che apre la pagina.
func TestRevocaLinkArtigianoDallaScheda(t *testing.T) {
	p, c, _, _ := facceArtigiano(t)
	dip := dipendenteDentro(t, p.interna)
	r := dip.vai("GET", percorsoScheda(c.ID), nil, nil)
	contiene(t, "dipendente", r.corpo, `id="repair-artisan-link-url"`)
	nonContiene(t, "dipendente", r.corpo, "repair-artisan-link-revoke")
	vecchio := linkArtigianoDi(r.corpo)
	pub := nuovoBrowser(t, p.pubblica)
	if a := pub.vai("GET", strings.TrimPrefix(vecchio, indirizzoPubblicoProva), nil, nil); a.codice != 200 {
		t.Fatalf("link di prima: %d", a.codice)
	}
	revoca := percorsoScheda(c.ID) + "/revoca-link-artigiano"
	if r := dip.vai("POST", revoca, nil, nil); r.codice != 403 {
		t.Fatalf("senza token: %d", r.codice)
	}
	r = dip.vai("POST", revoca, modulo(dip), nil)
	if r.codice != 302 || !strings.HasPrefix(r.location, percorsoScheda(c.ID)) {
		t.Fatalf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente rifiutato", seguiRedirect(t, dip, r).corpo, `<div role="alert" class="flash flash-errore">Solo il titolare può revocare il link dell&#39;artigiano.</div>`)
	if contaRighe(t, p.d, `SELECT count(*) FROM buste WHERE versione_link_artigiano != 0`) != 0 {
		t.Fatal("il dipendente ha revocato il link")
	}
	tit := titolareDentro(t, p.interna)
	r = tit.vai("GET", percorsoScheda(c.ID), nil, nil)
	contiene(t, "titolare", r.corpo, `<form id="repair-artisan-link-revoke-form" action="`+revoca+`" method="post" data-invio-unico><input name="_csrf_token" type="hidden" value="`+tit.token+`">`,
		`<button id="repair-artisan-link-revoke" type="submit" class="pulsante-contorno" data-confirm="Revocare il link dell&#39;artigiano? I link già mandati smettono di valere; il prossimo sollecito ne porta uno nuovo.">Revoca il link</button></form>`)
	r = tit.vai("POST", revoca, modulo(tit, "mostra", tit.segno), nil)
	if r.codice != 302 || !strings.HasPrefix(r.location, percorsoScheda(c.ID)) {
		t.Fatalf("revoca: %d %q", r.codice, r.location)
	}
	r = seguiRedirect(t, tit, r)
	contiene(t, "revocato", r.corpo, `<div role="status" class="flash flash-info">Link dell&#39;artigiano revocato: i link mandati prima non valgono più.</div>`)
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.artisan_link_revoked' AND attore = 'titolare@esempio.it' AND id_risorsa = '`+strconv.FormatInt(c.ID, 10)+`' AND dati = '{"version":1}'`); n != 1 {
		t.Fatalf("audit: %d", n)
	}
	if a := pub.vai("GET", strings.TrimPrefix(vecchio, indirizzoPubblicoProva), nil, nil); a.codice != 404 || a.corpo != "Riparazione non disponibile" {
		t.Fatalf("link di prima dopo la revoca: %d %q", a.codice, a.corpo)
	}
	nuovo := linkArtigianoDi(r.corpo)
	if !strings.Contains(nuovo, "?t=g2.1.") {
		t.Fatalf("link nuovo: %q", nuovo)
	}
	if a := pub.vai("GET", strings.TrimPrefix(nuovo, indirizzoPubblicoProva), nil, nil); a.codice != 200 {
		t.Fatalf("link nuovo: %d", a.codice)
	}
}

// inventario: CLI-32
// D-191: dopo «Revoca link» del titolare, l'«Invia» del popup (di un dipendente) parte senza link e la pagina dopo
// dice «Avviso senza link: link revocato dal titolare.»; il link non rinasce. La scheda dice che il link è revocato
// dal titolare e che gli avvisi partono senza.
func TestAvvisoSenzaLinkDopoLaRevoca(t *testing.T) {
	h, d, o := facciaConBusteE(t, nil, indirizzoPubblicoProva)
	id := bustaHome(t, d, o, "1/26", "", "stato = 'pronta'")
	tit := titolareDentro(t, h)
	tit.vai("GET", percorsoScheda(id), nil, nil)
	if r := tit.vai("POST", percorsoScheda(id)+"/revoca-link", modulo(tit, "mostra", tit.segno), nil); r.codice != 302 {
		t.Fatalf("revoca: %d", r.codice)
	}
	b := dipendenteDentro(t, h)
	b.vai("GET", percorsoScheda(id), nil, nil)
	f := moduloAvviso(t, b.vai("GET", percorsoScheda(id)+"/avviso?mostra="+b.segno, nil, nil).corpo)
	f.Set("_csrf_token", b.token)
	f.Set("notice[body]", "Pronta! {link}")
	r := b.vai("POST", percorsoScheda(id)+"/avviso", f, nil)
	if r.codice != 302 || r.location != buste.IndirizzoWaMe("+39333111", "Pronta!") {
		t.Fatalf("invio %d %q", r.codice, r.location)
	}
	if colonna(t, d, id, "token_pubblico") != "∅" || contaRighe(t, d, `SELECT count(*) FROM buste WHERE token_pubblico_revocato_il IS NOT NULL`) != 1 {
		t.Fatal("il link è rinato")
	}
	corpo := b.vai("GET", percorsoScheda(id), nil, nil).corpo
	contiene(t, "scheda", corpo, `<div role="status" class="flash flash-info">Avviso senza link: link revocato dal titolare.</div>`,
		"revocato dal titolare: gli avvisi partono senza link finché il titolare non genera un nuovo link")
}

// inventario: CLI-21, ORE-14
// Solo Go (slice 198): ogni risposta delle pagine di /r/, /stato/ e /lotto/ ha X-Robots-Tag «noindex, nofollow»,
// anche il 404 e i percorsi che nessuna rotta serve; le foto no (come quelle dell'artigiano e delle vendite), né le
// altre rotte pubbliche.
func TestNoindexDeiLinkPubblici(t *testing.T) {
	h, _, _ := facciaPubblicaProva(t)
	b := nuovoBrowser(t, h)
	for _, x := range []struct {
		percorso, robots string
	}{
		{"/r/nessuno", "noindex, nofollow"},
		{"/r/nessuno/conversazione", "noindex, nofollow"},
		{"/stato/12/26?t=0.0", "noindex, nofollow"},
		{"/stato/email-x", "noindex, nofollow"},
		{"/lotto/nessuno", "noindex, nofollow"},
		{"/%6Cotto/nessuno", "noindex, nofollow"},
		{"/r/nessuno/foto/1", ""},
		{"/lotto/nessuno/buste/1/foto/1", ""},
		{"/foto/45_26/x.jpg", ""},
		{"/rr/nessuno", ""},
	} {
		if r := b.vai("GET", x.percorso, nil, nil); r.h.Get("X-Robots-Tag") != x.robots {
			t.Errorf("%s: %d %q", x.percorso, r.codice, r.h.Get("X-Robots-Tag"))
		}
	}
}

// inventario: ORE-12, ORE-14
// «Spegni il link» anche nel dettaglio dello storico (giro di correzioni della 198): il dipendente non lo vede e, se lo
// forza, torna al dettaglio con «Solo il titolare può spegnere il link del lotto.»; senza token 403. Il titolare lo
// tocca: torna al dettaglio con «Link del lotto spento…», lo stato «spento dal titolare il …», niente più pulsante né
// riquadro del reinvio.
func TestSpegniLinkLottoDalloStorico(t *testing.T) {
	h, d, o := facciaConBusteE(t, nil, indirizzoPubblicoProva)
	l := lottoConOreficeria(t, d)
	uno := prontaDelLotto(t, d, o, "", "Uno")
	eseguiSQL(t, d, `UPDATE buste SET lotto_avviso_id = ? WHERE id = ?`, l, uno)
	eseguiSQL(t, d, `UPDATE lotti_avviso SET inviato_il = '2026-10-31T08:30:00.000000Z' WHERE id = ?`, l)
	spegni := percorsoStoricoLotto(l) + "/spegni-link"
	dip := dipendenteDentro(t, h)
	nonContiene(t, "dipendente", dip.vai("GET", percorsoStoricoLotto(l), nil, nil).corpo, "ready-lot-history-disable-link")
	if r := dip.vai("POST", spegni, nil, nil); r.codice != 403 {
		t.Fatalf("senza token: %d", r.codice)
	}
	r := dip.vai("POST", spegni, modulo(dip), nil)
	if r.codice != 302 || r.location != percorsoStoricoLotto(l) {
		t.Fatalf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente rifiutato", seguiRedirect(t, dip, r).corpo, `<div role="alert" class="flash flash-errore">Solo il titolare può spegnere il link del lotto.</div>`)
	if contaRighe(t, d, `SELECT count(*) FROM lotti_avviso WHERE link_spento_il IS NOT NULL`) != 0 {
		t.Fatal("il dipendente ha spento il link")
	}
	tit := titolareDentro(t, h)
	contiene(t, "titolare", tit.vai("GET", percorsoStoricoLotto(l), nil, nil).corpo,
		`<form id="ready-lot-history-disable-link-form" action="`+spegni+`" method="post" data-invio-unico><input name="_csrf_token" type="hidden" value="`+tit.token+`"><button id="ready-lot-history-disable-link" type="submit" class="pulsante-contorno" data-confirm="Spegnere il link del lotto? L&#39;oreficeria non potrà più aprirlo e il lotto non si potrà più reinviare.">Spegni il link</button></form>`)
	r = tit.vai("POST", spegni, modulo(tit), nil)
	if r.codice != 302 || r.location != percorsoStoricoLotto(l) {
		t.Fatalf("spegni: %d %q", r.codice, r.location)
	}
	r = seguiRedirect(t, tit, r)
	contiene(t, "spento", r.corpo, `<div role="status" class="flash flash-info">Link del lotto spento: l&#39;oreficeria non lo apre più.</div>`,
		`<p id="ready-lot-history-link" class="sotto">Il link mandato all&#39;oreficeria è stato spento dal titolare il 31/10/2026 10:00.</p>`)
	nonContiene(t, "spento", r.corpo, "ready-lot-history-disable-link", "ready-lot-resend")
	r = tit.vai("POST", spegni, modulo(tit), nil)
	contiene(t, "di nuovo", seguiRedirect(t, tit, r).corpo, `<div role="alert" class="flash flash-errore">Il link di questo lotto non è acceso: niente da spegnere.</div>`)
}
