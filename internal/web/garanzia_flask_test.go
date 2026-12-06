package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La pagina dei vecchi QR del Flask /g/{id}?t=…&exp=… sulla faccia pubblica (slice 164, VEN-28, VEN-30 per /g/), come
// PublicSaleController.legacy/2 e public_sale_legacy_test.exs dello standalone a go-baseline, con le vendite vere. Il
// segreto è quello sintetico dei vettori dello standalone; dati e id del Flask inventati.

const (
	segretoFlaskGaranzia = "synthetic-legacy-secret"
	scadFlask2100        = "4102444800" // 01/01/2100
)

// firmaGaranziaFlask è la firma del Flask scritta a mano (come sign/2 del test dello standalone).
func firmaGaranziaFlask(id, exp string) string {
	m := hmac.New(sha256.New, []byte(segretoFlaskGaranzia))
	m.Write([]byte("garanzia:" + id + ":" + exp))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// facceFlask sono le facce della garanzia con il segreto Flask sintetico e una vendita corretta (revisione 2 corrente)
// con l'id del Flask 4711; dà anche l'emissione corrente.
func facceFlask(t *testing.T) (provaGaranzia, int64, vendite.Emissione) {
	t.Helper()
	p := facceGaranzia(t)
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskGaranzia))
	id, _ := p.emessa(t)
	m := vendite.ModuloBozza{}
	for k, v := range map[string]string{"sale_on": "2026-09-05", "channel": "Vinted", "item_description": "Anello corretto",
		"buyer_display_name": "Acquirente Inventato"} {
		m[k] = &v
	}
	e2, err := p.v.Correggi(context.Background(), id, m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = 4711 WHERE id = ?`, id)
	return p, id, e2
}

// qrFlask è l'indirizzo del vecchio QR di id con la firma giusta e la scadenza del 2100.
func qrFlask(id string) string {
	return "/g/" + id + "?t=" + firmaGaranziaFlask(id, scadFlask2100) + "&exp=" + scadFlask2100
}

// firmaMaiVista: la firma del vecchio QR non è nel registro dell'applicazione (anche le righe delle richieste) né
// nell'audit.
func firmaMaiVista(t *testing.T, p provaGaranzia, firme ...string) {
	t.Helper()
	var audit string
	if err := p.d.Lettura.QueryRow(`SELECT coalesce(group_concat(attore || azione || risorsa || id_risorsa || esito || dati ||
		coalesce(ip, '') || coalesce(user_agent, ''), '|'), '') FROM eventi_audit`).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	for _, f := range firme {
		for nome, testo := range map[string]string{"registro": p.reg.String(), "audit": audit} {
			if strings.Contains(strings.ToLower(testo), strings.ToLower(f)) {
				t.Errorf("la firma %s… nel %s", f[:6], nome)
			}
		}
	}
}

// senzaCSRF toglie dal corpo il gettone CSRF della pagina, diverso a ogni risposta.
func senzaCSRF(corpo string) string {
	return regexp.MustCompile(`<meta name="csrf-token" content="[^"]*">`).ReplaceAllString(corpo, "")
}

// inventario: VEN-28
// Il vecchio QR di una vendita corretta apre la pagina della revisione corrente: 200 con no-store, no-referrer e
// X-Robots-Tag, il corpo **identico al byte** a quello della pagina /w/ del token della corrente (la stessa proiezione,
// senza foto), senza «Versione sostituita», senza link alla corrente né ad altri token. HEAD: 200 senza corpo. Il
// registro delle richieste ha solo il pattern, mai la firma.
func TestPaginaGaranziaFlaskPubblica(t *testing.T) {
	p, _, e2 := facceFlask(t)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.71"
	r := b.vai("GET", qrFlask("4711"), nil, nil)
	if r.codice != 200 || r.h.Get("Content-Type") != "text/html; charset=utf-8" || r.h.Get("Cache-Control") != "no-store" ||
		r.h.Get("Referrer-Policy") != "no-referrer" || r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("pagina:\n%s", senzaVariabili(r))
	}
	contiene(t, "pagina", r.corpo, `<p id="sale-public-document" class="garanzia-documento">Documento V-2026-0001 · acquisto del 05/09/2026</p>
<p id="sale-public-banner" class="garanzia-striscia garanzia-valida">✅ Garanzia valida fino al 05/09/2028</p>
<section class="garanzia-riquadro">`, `>Anello corretto</span>`)
	nonContiene(t, "pagina", r.corpo, "replaced-notice", "Versione sostituita", "/current", "/w/", "public-photos", "/photos/",
		"/g/", e2.Token, firmaGaranziaFlask("4711", scadFlask2100))
	w := b.vai("GET", "/w/"+e2.Token, nil, nil)
	if w.codice != 200 || senzaCSRF(w.corpo) != senzaCSRF(r.corpo) {
		t.Errorf("la pagina /g/ non è quella della corrente:\n%s\n---\n%s", r.corpo, w.corpo)
	}
	if h := b.vai("HEAD", qrFlask("4711"), nil, nil); h.codice != 200 || h.corpo != "" || h.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Errorf("HEAD:\n%s", senzaVariabili(h))
	}
	if !strings.Contains(p.reg.String(), `rotta="GET /g/{id}"`) {
		t.Errorf("la riga della richiesta senza il pattern:\n%s", p.reg.String())
	}
	firmaMaiVista(t, p, firmaGaranziaFlask("4711", scadFlask2100))
	tokenGaranziaMaiVisto(t, p, e2.Token)
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.legacy_public_viewed' AND risorsa = 'sale_revision'
		AND id_risorsa = '`+strconv.FormatInt(e2.Revisione, 10)+`' AND esito = 'ok' AND dati = '{}' AND attore = 'public' AND ip = '203.0.113.71'`); n != 1 {
		t.Errorf("righe viewed: %d", n) // GET e HEAD nella stessa finestra (D-160): una riga
	}
}

// inventario: VEN-28, VEN-30, VEN-26
// Il rifiuto unico: ogni modo di fallire dà lo stesso 404 «Documento non disponibile», identico al byte, con le
// intestazioni della pagina (senza Content-Type): firma maiuscola, sbagliata, di un altro id, scadenza passata, a parole,
// mancante; senza t; la firma in sig invece che in t; t ed exp come lista o mappa (param/2); una seconda exp che vince
// (l'ultima, come Plug); la t buona seguita da una cattiva; id non numerico, zero, negativo, decimale, inesistente; la
// corrente revocata; il guasto del database. La HEAD lo stesso senza corpo. Una t cattiva seguita dalla buona apre (vince
// l'ultima). Ogni rifiuto scrive sale.legacy_public_denied; il guasto lascia una riga fissa nel registro, senza firma.
func TestPaginaGaranziaFlaskRifiutoUnico(t *testing.T) {
	p, id, e2 := facceFlask(t)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.72"
	buona := firmaGaranziaFlask("4711", scadFlask2100)
	atteso := senzaVariabili(b.vai("GET", "/g/4799?t="+firmaGaranziaFlask("4799", scadFlask2100)+"&exp="+scadFlask2100, nil, nil))
	if !strings.HasPrefix(atteso, "404\n") || !strings.HasSuffix(atteso, "\nDocumento non disponibile") ||
		strings.Contains(atteso, "\nContent-Type:") || !strings.Contains(atteso, "X-Robots-Tag: noindex, nofollow") ||
		!strings.Contains(atteso, "Cache-Control: no-store") || !strings.Contains(atteso, "Referrer-Policy: no-referrer") {
		t.Fatalf("rifiuto:\n%s", atteso)
	}
	passata := "1700000000"
	percorsi := []string{
		"/g/4711?t=" + strings.ToUpper(buona) + "&exp=" + scadFlask2100,
		"/g/4711?t=" + strings.Repeat("0", 32) + "&exp=" + scadFlask2100,
		"/g/4711?t=" + firmaGaranziaFlask("4712", scadFlask2100) + "&exp=" + scadFlask2100,
		"/g/4711?t=" + firmaGaranziaFlask("4711", passata) + "&exp=" + passata,
		"/g/4711?t=" + buona + "&exp=domani",
		"/g/4711?t=" + buona,
		"/g/4711?exp=" + scadFlask2100,
		"/g/4711",
		"/g/4711?sig=" + buona + "&exp=" + scadFlask2100,
		"/g/4711?t[]=" + buona + "&exp=" + scadFlask2100,
		"/g/4711?t=" + buona + "&exp[]=" + scadFlask2100,
		"/g/4711?t[a]=1&exp[b]=2",
		"/g/4711?t=" + buona + "&exp=" + scadFlask2100 + "&exp=4102444801",
		"/g/4711?t=" + buona + "&exp=" + scadFlask2100 + "&t=" + strings.Repeat("0", 32),
		"/g/abc?t=" + buona + "&exp=" + scadFlask2100,
		"/g/4711.0?t=" + buona + "&exp=" + scadFlask2100,
		"/g/%204711?t=" + buona + "&exp=" + scadFlask2100,
		qrFlask("0"),
		"/g/-4711?t=" + buona + "&exp=" + scadFlask2100,
	}
	for _, x := range percorsi {
		if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
			t.Errorf("%s:\n%s", strings.ReplaceAll(x, buona, "<buona>"), got)
		}
	}
	// Vince l'ultima t: la cattiva seguita dalla buona apre.
	if r := b.vai("GET", "/g/4711?t="+strings.Repeat("0", 32)+"&exp="+scadFlask2100+"&t="+buona, nil, nil); r.codice != 200 {
		t.Errorf("l'ultima t buona: %d", r.codice)
	}
	if r := b.vai("HEAD", "/g/4711?t="+strings.ToUpper(buona)+"&exp="+scadFlask2100, nil, nil); r.codice != 404 || r.corpo != "" ||
		r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Errorf("HEAD rifiutata:\n%s", senzaVariabili(r))
	}
	// Il guasto, da un altro indirizzo (dallo stesso, dentro la finestra della D-160, la pagina vista non scrive righe e
	// quindi esce: TestPaginaGaranziaFlaskSenzaRigaNonEsce di internal/vendite).
	b.ip = "203.0.113.75"
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, x := range []string{qrFlask("4711"), qrFlask("4799")} {
		if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
			t.Errorf("guasto:\n%s", got)
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	b.ip = "203.0.113.72"
	if err := p.v.Revoca(context.Background(), id, e2.Revisione, ptr("QR sbagliato"), chiGaranzia); err != nil {
		t.Fatal(err)
	}
	if got := senzaVariabili(b.vai("GET", qrFlask("4711"), nil, nil)); got != atteso {
		t.Errorf("revocata:\n%s", got)
	}
	if n := strings.Count(p.reg.String(), "pagina del vecchio QR non letta"); n != 2 {
		t.Errorf("righe del guasto nel registro: %d\n%s", n, p.reg.String())
	}
	// Una riga «denied» per il primo, i percorsi, la HEAD e la revocata; «viewed» per l'ultima t buona.
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.legacy_public_denied' AND risorsa = 'sale_revision'
		AND id_risorsa = 'unknown' AND esito = 'denied' AND dati = '{}' AND attore = 'public' AND ip = '203.0.113.72'`); n != len(percorsi)+3 {
		t.Errorf("righe denied: %d, attese %d", n, len(percorsi)+3)
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.legacy_public_viewed'`); n != 1 {
		t.Errorf("righe viewed: %d", n)
	}
	firmaMaiVista(t, p, buona, firmaGaranziaFlask("4799", scadFlask2100))
}

// inventario: VEN-28
// Il limite ai tentativi conta /g/ nella famiglia dei token (come /w/): dopo 30 rifiuti da un indirizzo anche il QR buono
// è il rifiuto unico; da un altro indirizzo apre.
func TestPaginaGaranziaFlaskLimite(t *testing.T) {
	p, _, _ := facceFlask(t)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.73"
	for range 30 {
		b.vai("GET", "/g/4711?t="+strings.Repeat("0", 32)+"&exp="+scadFlask2100, nil, nil)
	}
	if r := b.vai("GET", qrFlask("4711"), nil, nil); r.codice != 404 || r.corpo != "Documento non disponibile" {
		t.Errorf("dopo 30 rifiuti: %d %q", r.codice, r.corpo)
	}
	altro := nuovoBrowser(t, p.pubblica)
	altro.ip = "203.0.113.74"
	if r := altro.vai("GET", qrFlask("4711"), nil, nil); r.codice != 200 {
		t.Errorf("altro indirizzo: %d", r.codice)
	}
}

// inventario: VEN-28
// Sulla faccia interna /g/ non c'è (scelta tecnica 10): il QR buono, con o senza accesso, ha il 404 di sempre della
// faccia interna e non scrive righe. Sulla pubblica la rotta è registrata una volta, aperta e senza guscio.
func TestPaginaGaranziaFlaskNonSullaInterna(t *testing.T) {
	p, _, _ := facceFlask(t)
	nessuno := senzaVariabili(nuovoBrowser(t, p.interna).vai("GET", "/nessuna-rotta-"+strings.Repeat("x", 10), nil, nil))
	for nome, b := range map[string]*browser{"anonimo": nuovoBrowser(t, p.interna), "titolare": titolareDentro(t, p.interna)} {
		r := b.vai("GET", qrFlask("4711"), nil, nil)
		if r.codice != 404 || strings.Contains(r.corpo, "Certificato di garanzia") || r.corpo == "Documento non disponibile" ||
			r.h.Get("X-Robots-Tag") != "" {
			t.Errorf("%s:\n%s", nome, senzaVariabili(r))
		}
		if nome == "anonimo" && senzaVariabili(r) != nessuno {
			t.Errorf("%s: non è il 404 di sempre:\n%s\n%s", nome, senzaVariabili(r), nessuno)
		}
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.legacy%'`); n != 0 {
		t.Errorf("righe dalla faccia interna: %d", n)
	}
	_, f, err := costruisciPubblica(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range f.rotte {
		if r.pattern == patternGaranziaFlask {
			n++
			if r.chi != aperta || r.guscio {
				t.Errorf("rotta /g/: %+v", r)
			}
		}
	}
	if n != 1 || patternGaranziaFlask != "GET /g/{id}" {
		t.Errorf("rotta /g/ registrata %d volte: %q", n, patternGaranziaFlask)
	}
	_, fi, err := costruisciInterna(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range fi.rotte {
		if strings.HasPrefix(strings.TrimPrefix(r.pattern, "GET "), "/g/") {
			t.Errorf("rotta /g/ sulla faccia interna: %q", r.pattern)
		}
	}
}

// inventario: VEN-28
// Senza le vendite (Dipendenze.Vendite nil) il vecchio QR è il rifiuto unico, con una riga fissa nel registro.
func TestPaginaGaranziaFlaskSenzaVendite(t *testing.T) {
	reg := &registroSicuro{}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), &utentiFinti{attivo: true})
	dd.Vendite = nil
	h, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	r := nuovoBrowser(t, h).vai("GET", qrFlask("4711"), nil, nil)
	if r.codice != 404 || r.corpo != "Documento non disponibile" || r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Errorf("senza vendite:\n%s", senzaVariabili(r))
	}
	if !strings.Contains(reg.String(), "pagina del vecchio QR: vendite assenti") {
		t.Errorf("registro:\n%s", reg.String())
	}
}
