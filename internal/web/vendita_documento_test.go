package web

import (
	"context"
	"encoding/hex"
	"fmt"
	"github.com/L0cutus/gestrip/internal/audit"
	"log/slog"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/pdf/lettura"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/stampe"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Il documento di cortesia dalla scheda (slice 157, VEN-19), come SaleDocumentController.create/2, il modulo
// #sale-pdf-form di SalesLive e sale_document_controller_test.exs dello standalone a go-baseline. Tutti i dati e i token
// sono inventati.

// moduloPDFAtteso è #sale-pdf-form della vendita id, byte per byte: le revisioni come (id, numero), scelta la più alta.
func moduloPDFAtteso(id int64, csrf, token string, revisioni ...[2]int64) string {
	var ultima, scelta int64
	for _, r := range revisioni {
		if r[1] > ultima {
			ultima, scelta = r[1], r[0]
		}
	}
	var o strings.Builder
	for _, r := range revisioni {
		o.WriteString(`<option value="` + sid(r[0]) + `"`)
		if r[0] == scelta {
			o.WriteString(" selected")
		}
		o.WriteString(`>Revisione ` + sid(r[1]) + "</option>\n")
	}
	return `<form id="sale-pdf-form" action="/sales/` + sid(id) + `/document.pdf" method="post" target="_blank" class="vendita-pdf">
<input name="_csrf_token" type="hidden" value="` + csrf + `">
<h3>Documento PDF con QR</h3>
<div class="fieldset">
<label><span class="label">Revisione da stampare</span>
<select name="revision_id">
` + o.String() + `</select></label></div>
<div class="fieldset">
<label><span class="label">Token originale della revisione</span>
<input type="password" name="public_token" value="` + token + `" required autocomplete="off"></label></div>
<p class="vendita-pdf-nota">Per ristampare, inserisci il token finale del link garanzia conservato. Nessun token viene rigenerato.</p>
<button type="submit">Scarica PDF</button>
</form>
`
}

// facciaDocumento è facciaEmissione con l'archivio delle foto (per le foto sigillate del documento).
func facciaDocumento(t *testing.T, pubblico string) (provaDocumento, *media.Archivio) {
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
	reg := &registroSicuro{}
	a := media.Nuovo(filepath.Join(t.TempDir(), "media"))
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti = o, ratelimit.Nuovo(o)
	dd.Vendite = vendite.Nuove(d, o).ConFoto(a, nil)
	dd.IndirizzoPubblico, dd.Configurazione = pubblico, configProva
	h, _, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	return provaDocumento{provaEmissione: provaEmissione{provaVendite: provaVendite{h: h, d: d}, o: o}, reg: reg}, a
}

// provaDocumento è provaEmissione con un registro che si legge mentre il server scrive (la riga della richiesta si scrive
// dopo la risposta).
type provaDocumento struct {
	provaEmissione
	reg *registroSicuro
}

// Reset svuota il registro.
func (r *registroSicuro) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.b.Reset()
}

// revisioneConToken scrive la revisione n sigillata della vendita con l'impronta del token dato; foto (se non nil) sono
// le chiavi delle foto sigillate nell'ordine.
func (p provaVendite) revisioneConToken(t *testing.T, vendita, n int64, token string, foto ...string) int64 {
	t.Helper()
	return p.revisioneConTokenSigillo(t, vendita, n, token, true, "2030-10-15T23:59:59.999999Z", foto...)
}

// revisioneConTokenSigillo è revisioneConToken, con il sigillo solo se sigillata.
func (p provaVendite) revisioneConTokenSigillo(t *testing.T, vendita, n int64, token string, sigillata bool, scade string, foto ...string) int64 {
	t.Helper()
	r, err := p.d.Scrittura.Exec(`INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento,
		numero_documento, data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome,
		venditore_nome, condizioni_garanzia, hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
		VALUES (?, ?, 2026, 7, '2026-10-15', 'eBay', 'Anello di prova', 24, '2026-10-15', '2028-10-15', 'Acquirente Prova',
		'Negozio Prova', 'Condizioni di prova', ?, ?, '2026-11-01T09:00:00.000000Z',
		'2026-11-01T09:00:00.000000Z')`, vendita, n, vendite.ImprontaToken(token), scade)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	for i, k := range foto {
		b, _ := hex.DecodeString(k)
		eseguiSQL(t, p.d, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte,
			sha256, creato_il) VALUES (?, ?, ?, 'photo.jpg', 'image/jpeg', 10, ?, '2026-11-01T09:00:00.000000Z')`, id, i+1, k, b)
	}
	if sigillata {
		eseguiSQL(t, p.d, `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (?, '2026-11-01T09:00:00.000000Z')`, id)
	}
	return id
}

const (
	tokenProva1 = "SINTETICO-documento-prova-uno-xxxxxxxxxxxxx" // 43 caratteri base64url
	tokenProva2 = "SINTETICO-documento-prova-due-xxxxxxxxxxxxx"
)

// scarica è la POST del modulo del PDF con i campi dati (più il token CSRF) e la query data.
func scarica(b *browser, id string, query string, kv ...string) risposta {
	b.t.Helper()
	b.vai("GET", "/", nil, nil) // il token CSRF di questo accesso si legge da una pagina
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return b.vai("POST", "/sales/"+id+"/document.pdf"+query, v, nil)
}

// negato controlla il 404 unico di send_resp/3: il testo, niente Content-Type, no-store e no-referrer.
func negato(t *testing.T, cosa string, r risposta, testo string) {
	t.Helper()
	if r.codice != 404 || r.corpo != testo || len(r.h.Values("Content-Type")) != 0 || r.h.Get("Cache-Control") != "no-store" ||
		r.h.Get("Referrer-Policy") != "no-referrer" || r.h.Get("Content-Disposition") != "" {
		t.Errorf("%s: %d %q %v", cosa, r.codice, r.corpo, r.h)
	}
}

// qrDel legge il PDF e dà i testi dei QR della prima pagina e il testo normalizzato.
func qrDel(t *testing.T, b []byte) ([]string, string) {
	t.Helper()
	d, err := lettura.Leggi(b)
	if err != nil {
		t.Fatal(err)
	}
	qq, err := lettura.CodiciQR(d.Pagine[0])
	if err != nil {
		t.Fatal(err)
	}
	var v []string
	for _, q := range qq {
		v = append(v, q.Testo)
	}
	return v, lettura.TestoNormalizzato(d)
}

// inventario: VEN-19
// Il modulo: su una vendita emessa o chiusa, per titolare e dipendente, #sale-pdf-form verso /sales/<id>/document.pdf
// (senza i filtri), con target _blank, le revisioni nell'ordine del numero, la più recente scelta, il token vuoto. Non c'è
// sulla bozza, sulla vendita nuova o sul registro.
func TestDocumentoPDFModulo(t *testing.T) {
	p := facciaConVendite(t, nil)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	chiusa := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "returned", 2026, 2, nil, false)
	bozza := p.vendita(t, "2026-10-17", "Etsy", "Collana inventata", "Acquirente Tre", "", 0, 0, nil, false)
	// Le revisioni scritte fuori ordine: la scelta è la più alta, non l'ultima scritta.
	e2 := p.revisioneVendita(t, emessa, 2, "2026-10-15", "Anello corretto")
	e1 := p.revisioneVendita(t, emessa, 1, "2026-10-15", "Anello inventato")
	c1 := p.revisioneVendita(t, chiusa, 1, "2026-10-16", "Spilla inventata")
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/sales/"+sid(emessa)+"?cerca=anello", nil, nil)
		contiene(t, nome+" emessa", r.corpo, moduloPDFAtteso(emessa, b.token, "", [2]int64{e1, 1}, [2]int64{e2, 2})+`<ol id="sale-revisions"`)
		r = b.vai("GET", "/sales/"+sid(chiusa), nil, nil)
		contiene(t, nome+" chiusa", r.corpo, moduloPDFAtteso(chiusa, b.token, "", [2]int64{c1, 1}))
		for _, percorso := range []string{"/sales/" + sid(bozza), "/sales/nuova", "/sales"} {
			nonContiene(t, nome+" "+percorso, b.vai("GET", percorso, nil, nil).corpo, "sale-pdf-form", "document.pdf", "public_token")
		}
	}
}

// inventario: VEN-19, VEN-11, VEN-14
// Il token precompilato: solo sulla scheda subito dopo l'emissione (e dopo la correzione, con la revisione nuova scelta),
// ed è quello del link mostrato; ricaricata la pagina il campo è vuoto. Con quel token il PDF esce, e il suo QR porta
// esattamente al link mostrato (lo stesso indirizzo pubblico e lo stesso percorso, stampe.PercorsoQR =
// percorsoPubblicoGaranzia). La pagina con il token non resta nella cache.
func TestDocumentoPDFTokenDopoLEmissione(t *testing.T) {
	if stampe.PercorsoQR != percorsoPubblicoGaranzia {
		t.Fatalf("percorso del QR %q, del link %q", stampe.PercorsoQR, percorsoPubblicoGaranzia)
	}
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	b := titolareDentro(t, p.h)
	id := p.vendita(t, "2025-06-30", "Etsy", "Anello inventato", "Acquirente Uno", "", 0, 0, 15000, false)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	g := b.vai("GET", emettiDalla(b, id, "").location, nil, nil)
	m := reLinkEmesso.FindStringSubmatch(g.corpo)
	if m == nil {
		t.Fatalf("link non mostrato: %s", g.corpo)
	}
	link := m[2]
	token := strings.TrimPrefix(link, pubblicoVendite+"/w/")
	if len(token) != 43 || g.h.Get("Cache-Control") != "no-store" {
		t.Fatalf("token di %d caratteri, cache %q", len(token), g.h.Get("Cache-Control"))
	}
	var r1 int64
	if err := p.d.Lettura.QueryRow(`SELECT id FROM revisioni_vendite WHERE vendita_id = ?`, id).Scan(&r1); err != nil {
		t.Fatal(err)
	}
	contiene(t, "dopo l'emissione", g.corpo, moduloPDFAtteso(id, b.token, token, [2]int64{r1, 1}))
	r := scarica(b, sid(id), "", "revision_id", sid(r1), "public_token", token)
	if r.codice != 200 {
		t.Fatalf("PDF: %d %q", r.codice, r.corpo)
	}
	qr, testo := qrDel(t, []byte(r.corpo))
	if len(qr) != 1 || qr[0] != link || !strings.Contains(testo, "V-2025-0001") {
		t.Errorf("QR %q (link %q), testo %q", qr, link, testo)
	}
	ricaricata := b.vai("GET", "/sales/"+sid(id), nil, nil)
	contiene(t, "ricaricata", ricaricata.corpo, moduloPDFAtteso(id, b.token, "", [2]int64{r1, 1}))
	nonContiene(t, "ricaricata", ricaricata.corpo, token)
	// La correzione: il token della revisione 2, scelta.
	c := correggiDalla(b, id, "", "sale_on", "2025-06-30", "channel", "Etsy", "item_description", "Anello corretto",
		"buyer_display_name", "Acquirente Uno", "warranty_months", "24")
	if c.codice != 302 {
		t.Fatalf("correzione: %d", c.codice)
	}
	g2 := b.vai("GET", c.location, nil, nil)
	m2 := reLinkEmesso.FindStringSubmatch(g2.corpo)
	if m2 == nil {
		t.Fatal("link della correzione non mostrato")
	}
	token2 := strings.TrimPrefix(m2[2], pubblicoVendite+"/w/")
	var r2 int64
	if err := p.d.Lettura.QueryRow(`SELECT id FROM revisioni_vendite WHERE vendita_id = ? AND numero_revisione = 2`, id).Scan(&r2); err != nil {
		t.Fatal(err)
	}
	contiene(t, "dopo la correzione", g2.corpo, moduloPDFAtteso(id, b.token, token2, [2]int64{r1, 1}, [2]int64{r2, 2}))
	nonContiene(t, "dopo la correzione", g2.corpo, token)
	// La revisione 1 con il suo token originale: «Versione sostituita»; la 2 no.
	for rev, tk := range map[int64]string{r1: token, r2: token2} {
		x := scarica(b, sid(id), "", "revision_id", sid(rev), "public_token", tk)
		if x.codice != 200 {
			t.Fatalf("revisione %d: %d", rev, x.codice)
		}
		qr, testo := qrDel(t, []byte(x.corpo))
		if len(qr) != 1 || qr[0] != pubblicoVendite+"/w/"+tk ||
			strings.Contains(testo, "Versione sostituita") != (rev == r1) {
			t.Errorf("revisione %d: QR %d, sostituita %v", rev, len(qr), strings.Contains(testo, "Versione sostituita"))
		}
	}
}

// inventario: VEN-19, VEN-32
// Il PDF riuscito, per titolare e dipendente: 200 con application/pdf; charset=utf-8, no-store, no-referrer,
// «attachment; filename="cortesia-V-AAAA-NNNN.pdf"» e la lunghezza; «inline» con inline come testo nel corpo o nella
// query, «attachment» con inline come lista; una riga sale.pdf_generated sulla sale_revision per ogni PDF, con l'attore e
// nessun dato. Il token non c'è nell'audit, nel registro dell'applicazione (anche le righe delle richieste) né nelle
// intestazioni.
func TestDocumentoPDFScarica(t *testing.T) {
	p, _ := facciaDocumento(t, pubblicoVendite)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 3, nil, false)
	rev := p.revisioneConToken(t, id, 1, tokenProva1)
	casi := []struct {
		nome, query string
		kv          []string
		disp        string
	}{
		{"titolare", "", nil, "attachment"},
		{"dipendente", "", nil, "attachment"},
		{"inline nel corpo", "", []string{"inline", "1"}, "inline"},
		{"inline vuoto", "", []string{"inline", ""}, "inline"},
		{"inline nella query", "?inline", nil, "inline"},
		{"inline lista", "?inline", []string{"inline[]", "1"}, "attachment"},
		{"inline mappa", "", []string{"inline[a]", "1"}, "attachment"},
	}
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	for i, c := range casi {
		b := tit
		if c.nome == "dipendente" {
			b = dip
		}
		r := scarica(b, sid(id), c.query, append([]string{"revision_id", sid(rev), "public_token", tokenProva1}, c.kv...)...)
		if r.codice != 200 || !strings.HasPrefix(r.corpo, "%PDF-") || r.h.Get("Content-Type") != "application/pdf; charset=utf-8" ||
			r.h.Get("Cache-Control") != "no-store" || r.h.Get("Referrer-Policy") != "no-referrer" ||
			r.h.Get("Content-Disposition") != c.disp+`; filename="cortesia-V-2026-0003.pdf"` || r.h.Get("Content-Length") != sid(int64(len(r.corpo))) {
			t.Errorf("%s: %d %v", c.nome, r.codice, r.h)
		}
		for k, vv := range r.h {
			if strings.Contains(k+strings.Join(vv, " "), tokenProva1) {
				t.Errorf("%s: il token nell'intestazione %s", c.nome, k)
			}
		}
		if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.pdf_generated' AND risorsa = 'sale_revision'
			AND id_risorsa = ? AND esito = 'ok' AND dati = '{}' AND ip IS NULL AND user_agent IS NULL`, sid(rev)); n != i+1 {
			t.Errorf("%s: righe d'audit %d", c.nome, n)
		}
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.pdf_generated' AND attore = ?`, "banco@esempio.it"); n != 1 {
		t.Errorf("righe del dipendente: %d", n)
	}
	tokenMaiVisto(t, p, tokenProva1)
}

// tokenMaiVisto: il token (e la sua impronta in esadecimale) non è nel registro dell'applicazione né in nessuna riga
// d'audit.
func tokenMaiVisto(t *testing.T, p provaDocumento, tokens ...string) {
	t.Helper()
	righe, err := p.d.Lettura.Query(`SELECT attore || azione || risorsa || id_risorsa || esito || dati || coalesce(ip, '') ||
		coalesce(user_agent, '') FROM eventi_audit`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var audit strings.Builder
	for righe.Next() {
		var s string
		if err := righe.Scan(&s); err != nil {
			t.Fatal(err)
		}
		audit.WriteString(s)
	}
	for _, tk := range tokens {
		h := hex.EncodeToString(vendite.ImprontaToken(tk))
		for nome, testo := range map[string]string{"registro": p.reg.String(), "audit": audit.String()} {
			if strings.Contains(testo, tk) || strings.Contains(strings.ToLower(testo), h) {
				t.Errorf("il token o la sua impronta nel %s", nome)
			}
		}
	}
}

// inventario: VEN-19
// Ogni rifiuto è lo stesso 404 «Documento non disponibile: verifica revisione e token originale.» senza Content-Type, con
// no-store e no-referrer, senza riga d'audit e senza il token da nessuna parte: campi mancanti, vuoti, come lista o mappa;
// il token, la revisione o tutti e due solo nella query (qui non valgono); lunghezza sbagliata; un token d'altri; la revisione d'altri; id illeggibili;
// revisione revocata, non sigillata o scaduta; vendita nel cestino. Senza accesso il 302 a /login, senza CSRF il 403.
func TestDocumentoPDFRifiuti(t *testing.T) {
	p, _ := facciaDocumento(t, pubblicoVendite)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 3, nil, false)
	altra := p.vendita(t, "2026-10-16", "eBay", "Spilla inventata", "Acquirente Due", "", 2026, 4, nil, false)
	rev := p.revisioneConToken(t, id, 1, tokenProva1)
	revAltra := p.revisioneConToken(t, altra, 1, tokenProva2)
	revocata := p.vendita(t, "2026-10-17", "eBay", "Collana inventata", "Acquirente Tre", "", 2026, 5, nil, false)
	revRevocata := p.revisioneConToken(t, revocata, 1, "SINTETICO-documento-revocata-xxxxxxxxxxxxxx")
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'QR sbagliato', '2026-11-02T09:00:00.000000Z')`, revRevocata)
	cestino := p.vendita(t, "2026-10-18", "eBay", "Bracciale inventato", "Acquirente Quattro", "", 2026, 6, nil, true)
	revCestino := p.revisioneConToken(t, cestino, 1, "SINTETICO-documento-cestino-xxxxxxxxxxxxxxx")
	b := titolareDentro(t, p.h)
	casi := []struct {
		nome, id, query string
		kv              []string
	}{
		{"niente", sid(id), "", nil},
		{"senza token", sid(id), "", []string{"revision_id", sid(rev)}},
		{"senza revisione", sid(id), "", []string{"public_token", tokenProva1}},
		{"token vuoto", sid(id), "", []string{"revision_id", sid(rev), "public_token", ""}},
		{"token nella query", sid(id), "?public_token=" + tokenProva1, []string{"revision_id", sid(rev)}},
		{"revisione nella query", sid(id), "?revision_id=" + sid(rev), []string{"public_token", tokenProva1}},
		{"token e revisione nella query", sid(id), "?revision_id=" + sid(rev) + "&public_token=" + tokenProva1, nil},
		{"token corto", sid(id), "", []string{"revision_id", sid(rev), "public_token", tokenProva1[:42]}},
		{"token lungo", sid(id), "", []string{"revision_id", sid(rev), "public_token", tokenProva1 + "x"}},
		{"token d'altri", sid(id), "", []string{"revision_id", sid(rev), "public_token", tokenProva2}},
		{"token come lista", sid(id), "", []string{"revision_id", sid(rev), "public_token[]", tokenProva1}},
		{"token come mappa", sid(id), "", []string{"revision_id", sid(rev), "public_token", tokenProva1, "public_token[a]", tokenProva1}},
		{"revisione come lista", sid(id), "", []string{"revision_id[]", sid(rev), "public_token", tokenProva1}},
		{"revisione illeggibile", sid(id), "", []string{"revision_id", "uno", "public_token", tokenProva1}},
		{"revisione zero", sid(id), "", []string{"revision_id", "0", "public_token", tokenProva1}},
		{"revisione d'altri col suo token", sid(id), "", []string{"revision_id", sid(revAltra), "public_token", tokenProva2}},
		{"vendita d'altri", sid(altra), "", []string{"revision_id", sid(rev), "public_token", tokenProva1}},
		{"vendita illeggibile", "uno", "", []string{"revision_id", sid(rev), "public_token", tokenProva1}},
		{"vendita assente", "999", "", []string{"revision_id", sid(rev), "public_token", tokenProva1}},
		{"revocata", sid(revocata), "", []string{"revision_id", sid(revRevocata), "public_token", "SINTETICO-documento-revocata-xxxxxxxxxxxxxx"}},
		{"nel cestino", sid(cestino), "", []string{"revision_id", sid(revCestino), "public_token", "SINTETICO-documento-cestino-xxxxxxxxxxxxxxx"}},
	}
	for _, c := range casi {
		r := scarica(b, c.id, c.query, c.kv...)
		negato(t, c.nome, r, msgDocumentoNonDisponibile)
	}
	// Una revisione non sigillata e una scaduta.
	nonSigillata := p.vendita(t, "2026-10-19", "eBay", "Orecchini inventati", "Acquirente Cinque", "", 2026, 7, nil, false)
	tokenNS := "SINTETICO-documento-senza-sigillo-xxxxxxxxx"
	rNS := p.revisioneConTokenSigillo(t, nonSigillata, 1, tokenNS, false, "2030-10-15T23:59:59.999999Z")
	negato(t, "non sigillata", scarica(b, sid(nonSigillata), "", "revision_id", sid(rNS), "public_token", tokenNS), msgDocumentoNonDisponibile)
	// La scadenza: il link vale finché l'ora di adesso (l'orologio del negozio, 2026-11-22 09:00 UTC) è prima della
	// scadenza; alla scadenza esatta no (public_token_expires_at > now).
	tokenScade := "SINTETICO-documento-scadenza-xxxxxxxxxxxxxx"
	scaduta := p.vendita(t, "2026-10-20", "eBay", "Ciondolo inventato", "Acquirente Sei", "", 2026, 8, nil, false)
	rScaduta := p.revisioneConTokenSigillo(t, scaduta, 1, tokenScade, true, "2026-11-22T09:00:00.000000Z")
	negato(t, "scaduta", scarica(b, sid(scaduta), "", "revision_id", sid(rScaduta), "public_token", tokenScade), msgDocumentoNonDisponibile)
	viva := p.vendita(t, "2026-10-21", "eBay", "Fermacravatta inventato", "Acquirente Sette", "", 2026, 9, nil, false)
	tokenViva := "SINTETICO-documento-ancora-viva-xxxxxxxxxxx"
	rViva := p.revisioneConTokenSigillo(t, viva, 1, tokenViva, true, "2026-11-22T09:00:00.000001Z")
	if r := scarica(b, sid(viva), "", "revision_id", sid(rViva), "public_token", tokenViva); r.codice != 200 {
		t.Errorf("un microsecondo prima della scadenza: %d %q", r.codice, r.corpo)
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.pdf_generated'`); n != 1 {
		t.Errorf("righe d'audit: %d (attesa 1, del solo PDF riuscito)", n)
	}
	// Senza accesso e senza CSRF.
	fuori := nuovoBrowser(t, p.h)
	fuori.vai("GET", "/login", nil, nil)
	if r := scarica(fuori, sid(id), "", "revision_id", sid(rev), "public_token", tokenProva1); !redirectA(r, "/login") {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	if r := b.vai("POST", "/sales/"+sid(id)+"/document.pdf", url.Values{"revision_id": {sid(rev)}, "public_token": {tokenProva1}}, nil); r.codice != 403 {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.pdf_generated'`); n != 1 {
		t.Errorf("righe d'audit dopo accesso e CSRF: %d", n)
	}
	if strings.Contains(p.reg.String(), "documento di cortesia non fatto") {
		t.Errorf("un rifiuto nel registro come guasto: %s", p.reg.String())
	}
	tokenMaiVisto(t, p, tokenProva1, tokenProva2)
}

// inventario: VEN-19
// D-145 estesa: senza indirizzo_pubblico, con il token giusto, il 404 dice che cosa manca (la riga del file e il
// riavvio) e il PDF non esce, senza riga d'audit; con un token sbagliato il 404 di sempre (prima si controlla il token).
func TestDocumentoPDFSenzaIndirizzo(t *testing.T) {
	p, _ := facciaDocumento(t, "")
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 3, nil, false)
	rev := p.revisioneConToken(t, id, 1, tokenProva1)
	b := titolareDentro(t, p.h)
	negato(t, "token sbagliato", scarica(b, sid(id), "", "revision_id", sid(rev), "public_token", tokenProva2), msgDocumentoNonDisponibile)
	negato(t, "token giusto", scarica(b, sid(id), "", "revision_id", sid(rev), "public_token", tokenProva1),
		"Documento non generato: manca «indirizzo_pubblico = https://host[:porta]» in "+configProva+
			", poi riavvia gestrip serve con «sudo systemctl restart gestrip».")
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.pdf_generated'`); n != 0 {
		t.Errorf("righe d'audit: %d", n)
	}
	tokenMaiVisto(t, p, tokenProva1, tokenProva2)
}

// inventario: VEN-19
// D-154 e photo_data/1: una foto sigillata con byte illeggibili, o che manca nell'archivio, ferma il documento con il 404
// «Documento non generato: una foto della revisione non si legge.» (solo con il token giusto: con un token sbagliato il
// 404 di sempre); il tipo e i codici della causa vanno nel registro dell'applicazione, senza il testo né il token; niente audit.
func TestDocumentoPDFFotoGuaste(t *testing.T) {
	p, a := facciaDocumento(t, pubblicoVendite)
	b := titolareDentro(t, p.h)
	illeggibile, err := a.Salva([]byte("non una foto inventata"))
	if err != nil {
		t.Fatal(err)
	}
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 3, nil, false)
	rev := p.revisioneConToken(t, id, 1, tokenProva1, illeggibile)
	negato(t, "illeggibile, token sbagliato", scarica(b, sid(id), "", "revision_id", sid(rev), "public_token", tokenProva2), msgDocumentoNonDisponibile)
	negato(t, "illeggibile", scarica(b, sid(id), "", "revision_id", sid(rev), "public_token", tokenProva1), msgDocumentoFotoIllegibile)
	if s := p.reg.String(); !strings.Contains(s, `level=ERROR msg="documento di cortesia non fatto" tipo=`) || strings.Contains(s, "foto 1") {
		t.Errorf("registro: %s", s)
	}
	tokenMaiVisto(t, p, tokenProva1, tokenProva2) // prima di svuotare il registro
	p.reg.Reset()
	mancante := strings.Repeat("ab", 32)
	altra := p.vendita(t, "2026-10-16", "eBay", "Spilla inventata", "Acquirente Due", "", 2026, 4, nil, false)
	rev2 := p.revisioneConToken(t, altra, 1, tokenProva2, mancante)
	negato(t, "mancante", scarica(b, sid(altra), "", "revision_id", sid(rev2), "public_token", tokenProva2), msgDocumentoFotoIllegibile)
	if s := p.reg.String(); !strings.Contains(s, `level=ERROR msg="documento di cortesia non fatto" tipo=`) || strings.Contains(s, "foto 1") ||
		strings.Contains(s, mancante) {
		t.Errorf("registro: %s", s)
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.pdf_generated'`); n != 0 {
		t.Errorf("righe d'audit: %d", n)
	}
	tokenMaiVisto(t, p, tokenProva1, tokenProva2)
}

// inventario: VEN-19
// Un guasto delle vendite è il 404 di sempre, con il tipo della causa nel registro dell'applicazione e mai il suo testo; senza le vendite il 404.
func TestDocumentoPDFGuasti(t *testing.T) {
	senzaArchivio := fmt.Errorf("%w: foto 1: %w", vendite.ErrFotoDocumento, vendite.ErrSenzaArchivio)
	for nome, v := range map[string]Vendite{"guaste": venditeGuaste{}, "assenti": nil,
		"senza archivio": venditeConErrore{err: senzaArchivio}} {
		reg := &registroSicuro{}
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), &utentiFinti{attivo: true})
		dd.Vendite = v
		dd.IndirizzoPubblico = pubblicoVendite
		h, _, err := costruisciInterna(dd, nil)
		if err != nil {
			t.Fatal(err)
		}
		b := nuovoBrowser(t, h)
		b.entra(emailProva, passwordProva)
		negato(t, nome, scarica(b, "7", "", "revision_id", "1", "public_token", tokenProva1), msgDocumentoNonDisponibile)
		atteso := `level=ERROR msg="documento di cortesia non fatto" tipo=`
		if nome == "assenti" {
			atteso = "documento di cortesia senza le vendite"
		}
		if s := reg.String(); !strings.Contains(s, atteso) || strings.Contains(s, "database guasto") || strings.Contains(s, "archivio delle foto") || strings.Contains(s, tokenProva1) {
			t.Errorf("%s: registro %q", nome, reg.String())
		}
	}
}

// inventario: VEN-19
// cortesiaDi porta ogni campo della revisione autorizzata nel campo con lo stesso nome di stampe.Cortesia: i due tipi
// hanno gli stessi campi, e una revisione con tutti i campi pieni dà una Cortesia con tutti i campi uguali.
func TestCortesiaDiOgniCampo(t *testing.T) {
	var x vendite.RevisioneDocumento
	rv := reflect.ValueOf(&x).Elem()
	for i := range rv.NumField() {
		f := rv.Field(i)
		switch f.Kind() {
		case reflect.String:
			f.SetString("campo " + rv.Type().Field(i).Name)
		case reflect.Int64:
			f.SetInt(int64(i + 1))
		case reflect.Bool:
			f.SetBool(true)
		case reflect.Pointer:
			switch f.Type().Elem().Kind() {
			case reflect.String:
				s := "campo " + rv.Type().Field(i).Name
				f.Set(reflect.ValueOf(&s))
			case reflect.Int64:
				n := int64(i + 100)
				f.Set(reflect.ValueOf(&n))
			}
		case reflect.Slice:
			f.Set(reflect.ValueOf([][]byte{[]byte("foto " + rv.Type().Field(i).Name)}))
		default:
			t.Fatalf("campo %s di tipo %s", rv.Type().Field(i).Name, f.Kind())
		}
	}
	c := reflect.ValueOf(cortesiaDi(x))
	if c.NumField() != rv.NumField() {
		t.Fatalf("campi: stampe %d, vendite %d", c.NumField(), rv.NumField())
	}
	for i := range rv.NumField() {
		nome := rv.Type().Field(i).Name
		g := c.FieldByName(nome)
		if !g.IsValid() || !reflect.DeepEqual(g.Interface(), rv.Field(i).Interface()) {
			t.Errorf("campo %s: %v", nome, g)
		}
	}
}

// inventario: VEN-19
// Il deposito del link mostrato una volta toglie gli esiti scaduti anche quando si legge soltanto (prendiPer): il token
// di una vendita non resta in memoria oltre i 5 minuti perché dopo nessuno ha più scritto nel deposito.
func TestDepositoPulisceAncheLeggendo(t *testing.T) {
	o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	dep := nuovoDepositoEsiti(o)
	dep.metti(7, "nonce-a", esitoBusta{Link: linkMostrato{URL: "https://h/w/" + tokenProva1, Token: tokenProva1}})
	o.Sposta(durataEsito - time.Microsecond)
	if _, ok := dep.prendi("un-altro-id", 7, "nonce-a"); ok || dep.quantiEsiti() != 1 {
		t.Fatalf("prima della scadenza: %d", dep.quantiEsiti())
	}
	o.Sposta(time.Microsecond)
	if _, ok := dep.prendi("un-altro-id", 7, "nonce-a"); ok || dep.quantiEsiti() != 0 {
		t.Errorf("alla scadenza il token resta in memoria: %d esiti", dep.quantiEsiti())
	}
}

// venditeConErrore sono vendite il cui documento di cortesia dà sempre err.
type venditeConErrore struct {
	venditeGuaste
	err error
}

func (v venditeConErrore) DocumentoCortesia(context.Context, int64, int64, string, audit.Contesto,
	func(vendite.RevisioneDocumento) ([]byte, error)) (vendite.Documento, error) {
	return vendite.Documento{}, v.err
}
