package web

import (
	"context"
	"encoding/hex"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/stampe"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La pagina della garanzia /w/{token} sulla faccia pubblica (slice 161, VEN-21, VEN-23, VEN-27 per /w/), come
// PublicSaleController.show/2 e public_sale_controller_test.exs dello standalone a go-baseline, con le vendite vere: le
// vendite si emettono con vendite.Emetti, che dà il token vero. Tutti i dati, i nomi e i token sono inventati.

type provaGaranzia struct {
	interna, pubblica http.Handler
	d                 *db.DB
	v                 *vendite.Vendite
	o                 *clock.Finto
	reg               *registroSicuro
	archivio          *media.Archivio // le foto delle vendite (slice 163)
}

var chiGaranzia = audit.Contesto{Attore: "titolare@example.test"}

// facceGaranzia sono le due facce con un database vero, le vendite vere, il profilo del negozio inventato con tutti i
// campi e il registro dell'applicazione in memoria (anche quello delle richieste).
func facceGaranzia(t *testing.T) provaGaranzia {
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
	eseguiSQL(t, d, `INSERT INTO profilo_negozio (nome, ragione_sociale, indirizzo, cap, citta, provincia, email, email_vendite,
		telefono, partita_iva, codice_fiscale, condizioni_garanzia, creato_il, aggiornato_il) VALUES ('Bottega Inventata',
		'Bottega Inventata S.a.s.', 'Via Inventata 1', '00000', 'Paese di Prova', 'PR', 'bottega@example.test', '',
		'0423 000 000', 'IT00000000000', 'CFNEGOZIOINVENTATO', ?, ?, ?)`,
		"Condizioni inventate.\nSeconda riga <b>non</b> grassetto.", "2026-11-01T09:00:00.000000Z", "2026-11-01T09:00:00.000000Z")
	reg := &registroSicuro{}
	a := media.Nuovo(filepath.Join(t.TempDir(), "media"))
	v := vendite.Nuove(d, o).ConFoto(a, normalizzaQui{})
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti, dd.Vendite = o, ratelimit.Nuovo(o), v
	dd.IndirizzoPubblico, dd.Configurazione = pubblicoVendite, configProva
	pub, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	return provaGaranzia{interna: mustInterna(t, dd), pubblica: pub, d: d, v: v, o: o, reg: reg, archivio: a}
}

// emessa crea ed emette una vendita con i campi dati (più quelli minimi) e dà il suo id e l'emissione.
func (p provaGaranzia) emessa(t *testing.T, kv ...string) (int64, vendite.Emissione) {
	t.Helper()
	m := vendite.ModuloBozza{}
	campi := append([]string{"sale_on", "2026-09-05", "channel", "Vinted", "item_description", "Anello inventato",
		"buyer_display_name", "Acquirente Inventato"}, kv...)
	for i := 0; i+1 < len(campi); i += 2 {
		x := campi[i+1]
		m[campi[i]] = &x
	}
	id, err := p.v.CreaBozza(context.Background(), m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	e, err := p.v.Emetti(context.Background(), id, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	return id, e
}

// tokenGaranziaMaiVisto: né il token né la sua impronta nel registro dell'applicazione (anche le righe delle richieste) e
// nell'audit.
func tokenGaranziaMaiVisto(t *testing.T, p provaGaranzia, tokens ...string) {
	t.Helper()
	var audit string
	if err := p.d.Lettura.QueryRow(`SELECT coalesce(group_concat(attore || azione || risorsa || id_risorsa || esito || dati ||
		coalesce(ip, '') || coalesce(user_agent, ''), '|'), '') FROM eventi_audit`).Scan(&audit); err != nil {
		t.Fatal(err)
	}
	for _, tk := range tokens {
		h := hex.EncodeToString(vendite.ImprontaToken(tk))
		for nome, testo := range map[string]string{"registro": p.reg.String(), "audit": audit} {
			if strings.Contains(testo, tk) || strings.Contains(strings.ToLower(testo), h) {
				t.Errorf("il token o la sua impronta nel %s", nome)
			}
		}
	}
}

// inventario: VEN-21, VEN-23, VEN-27
// La pagina di una vendita emessa, aperta con il token del QR: 200 text/html con no-store, no-referrer e X-Robots-Tag
// «noindex, nofollow»; il certificato con gli id dello standalone: il nome del negozio, «Documento V-2026-0001 · acquisto
// del 05/09/2026», la striscia verde «✅ Garanzia valida fino al 05/03/2028» (18 mesi), descrizione e condizioni con il
// testo scappato e attaccato ai tag, «Riferimento», acquirente, «18 mesi», i contatti del venditore con la P.IVA, la via,
// il telefono tel: senza spazi e l'email del negozio (quella delle vendite è vuota), il piè. Mai i dati privati
// dell'acquirente, il prezzo, le note interne, il canale, il token, «Versione sostituita» né i pezzi della 162 e 163.
func TestPaginaGaranziaPubblica(t *testing.T) {
	p := facceGaranzia(t)
	_, e := p.emessa(t, "item_description", "Anello <script>alert(1)</script>", "serial_number", "SN-9", "warranty_months", "18",
		"buyer_address", "INDIRIZZO PRIVATO", "buyer_email", "privato@example.test", "buyer_phone", "TELEFONO PRIVATO",
		"buyer_fiscal_id", "FISCALE PRIVATO", "buyer_city", "CITTA PRIVATA", "buyer_postal_code", "99999",
		"internal_notes", "NOTA PRIVATA", "price_euros", "9876,54")
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.61"
	r := b.vai("GET", "/w/"+e.Token, nil, nil)
	if r.codice != 200 || r.h.Get("Content-Type") != "text/html; charset=utf-8" || r.h.Get("Cache-Control") != "no-store" ||
		r.h.Get("Referrer-Policy") != "no-referrer" || r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("pagina:\n%s", senzaVariabili(r))
	}
	contiene(t, "pagina", r.corpo, `<main class="garanzia">`, `<article id="public-warranty" class="garanzia-scheda">
<p id="sale-public-shop" class="garanzia-negozio">Bottega Inventata</p>
<h1>Certificato di garanzia</h1>
<p id="sale-public-document" class="garanzia-documento">Documento V-2026-0001 · acquisto del 05/09/2026</p>
<p id="sale-public-banner" class="garanzia-striscia garanzia-valida">✅ Garanzia valida fino al 05/03/2028</p>
<section class="garanzia-riquadro">
<h2>Oggetto</h2>
<div class="garanzia-riga"><span class="garanzia-etichetta">Descrizione</span> <span id="sale-public-item" class="garanzia-testo">Anello &lt;script&gt;alert(1)&lt;/script&gt;</span></div>
<div class="garanzia-riga"><span class="garanzia-etichetta">Riferimento</span> <span id="sale-public-serial">SN-9</span></div>
<div class="garanzia-riga"><span class="garanzia-etichetta">Acquirente</span> <span id="sale-public-buyer">Acquirente I.</span></div>
<div class="garanzia-riga"><span class="garanzia-etichetta">Garanzia</span> <span id="sale-public-months">18 mesi</span></div>
</section>
<section class="garanzia-riquadro">
<h2>Condizioni di garanzia</h2>
<p id="sale-public-terms" class="garanzia-condizioni">Condizioni inventate.
Seconda riga &lt;b&gt;non&lt;/b&gt; grassetto.</p>
</section>
<section id="sale-public-contact" class="garanzia-riquadro">
<h2>Per assistenza contatta il venditore</h2>
<p>Bottega Inventata</p>
<p class="garanzia-tenue">Bottega Inventata S.a.s. <span>— P.IVA IT00000000000</span></p>
<p class="garanzia-tenue">Via Inventata 1</p>
<a id="sale-public-phone" class="garanzia-contatto" href="tel:0423000000">📞 0423 000 000</a>
<a id="sale-public-email" class="garanzia-contatto" href="mailto:bottega@example.test">✉ bottega@example.test</a>
</section>
<footer class="garanzia-piede">Pagina di consultazione garanzia — non è un documento fiscale.</footer>
</article>
</main>`)
	nonContiene(t, "pagina", senzaCSRFDellaPagina(r.corpo), "INDIRIZZO PRIVATO", "privato@example.test", "TELEFONO PRIVATO", "FISCALE PRIVATO",
		"CITTA PRIVATA", "99999", "NOTA PRIVATA", "9876", "987654", "Vinted", "CFNEGOZIOINVENTATO", "Paese di Prova", "<script>alert",
		"Acquirente Inventato", "Inventato",
		e.Token, "replaced-notice", "Versione sostituita", "/current", "public-photos", "/photos/")
	tokenGaranziaMaiVisto(t, p, e.Token)
	if !strings.Contains(p.reg.String(), `rotta="GET /w/{token}"`) {
		t.Errorf("la riga della richiesta senza il pattern:\n%s", p.reg.String())
	}
}

// inventario: VEN-21, VEN-23
// Le righe facoltative vuote non si scrivono (present?/1): senza riferimento, ragione sociale (e quindi la P.IVA), via,
// telefono ed email non c'è la riga né un tel: o mailto: vuoto; con l'email delle vendite piena si scrive quella. La
// revisione 1 di una vendita corretta ha «Versione sostituita» con il link alla corrente (slice 162) e i suoi dati; una vendita
// chiusa ha la striscia rossa con lo stato in parole, anche dal QR vecchio; riaperta torna verde. Una garanzia finita
// (oggi dopo la fine, giorno di Roma) ha la striscia gialla con la data.
func TestPaginaGaranziaVarianti(t *testing.T) {
	p := facceGaranzia(t)
	eseguiSQL(t, p.d, `UPDATE profilo_negozio SET ragione_sociale = '', indirizzo = NULL, telefono = '', email = '', email_vendite = ''`)
	id, e1 := p.emessa(t)
	b := nuovoBrowser(t, p.pubblica)
	r := b.vai("GET", "/w/"+e1.Token, nil, nil)
	contiene(t, "senza righe", r.corpo, `<section id="sale-public-contact" class="garanzia-riquadro">
<h2>Per assistenza contatta il venditore</h2>
<p>Bottega Inventata</p>
</section>`, `<div class="garanzia-riga"><span class="garanzia-etichetta">Descrizione</span> <span id="sale-public-item" class="garanzia-testo">Anello inventato</span></div>
<div class="garanzia-riga"><span class="garanzia-etichetta">Acquirente</span>`)
	nonContiene(t, "senza righe", r.corpo, "Riferimento", "sale-public-serial", "P.IVA", "tel:", "mailto:", "sale-public-phone", "sale-public-email")
	eseguiSQL(t, p.d, `UPDATE profilo_negozio SET email = 'bottega@example.test', email_vendite = 'vendite@example.test'`)
	m := vendite.ModuloBozza{}
	for k, v := range map[string]string{"sale_on": "2026-09-05", "channel": "Vinted", "item_description": "Anello corretto",
		"buyer_display_name": "Acquirente Inventato"} {
		m[k] = &v
	}
	e2, err := p.v.Correggi(context.Background(), id, m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	r = b.vai("GET", "/w/"+e1.Token, nil, nil)
	contiene(t, "sostituita", r.corpo, `<p id="sale-public-banner" class="garanzia-striscia garanzia-valida">✅ Garanzia valida fino al 05/09/2028</p>
<aside id="replaced-notice" class="garanzia-sostituita">
<strong>Versione sostituita</strong>
<p>Questo documento conserva i dati originali.</p>
<a class="garanzia-corrente" href="/w/`+e1.Token+`/current">Consulta la versione corrente</a>
</aside>
<section class="garanzia-riquadro">`, `>Anello inventato</span>`)
	nonContiene(t, "sostituita", r.corpo, e2.Token, "mailto:")
	r = b.vai("GET", "/w/"+e2.Token, nil, nil)
	contiene(t, "corrente", r.corpo, `>Anello corretto</span>`,
		`<a id="sale-public-email" class="garanzia-contatto" href="mailto:vendite@example.test">✉ vendite@example.test</a>`)
	nonContiene(t, "corrente", r.corpo, "replaced-notice")
	for stato, parola := range map[string]string{vendite.StatoReso: "resa", vendite.StatoRimborsata: "rimborsata", vendite.StatoAnnullata: "annullata"} {
		data, motivo := "2026-11-20", "Motivo inventato"
		if err := p.v.Chiudi(context.Background(), id, stato, &data, &motivo, chiGaranzia); err != nil {
			t.Fatal(err)
		}
		for _, tk := range []string{e1.Token, e2.Token} {
			contiene(t, stato, b.vai("GET", "/w/"+tk, nil, nil).corpo,
				`<p id="sale-public-banner" class="garanzia-striscia garanzia-non-attiva">❌ Vendita `+parola+` — garanzia non attiva</p>`)
		}
		if err := p.v.Riapri(context.Background(), id, &motivo, chiGaranzia); err != nil {
			t.Fatal(err)
		}
		contiene(t, "riaperta", b.vai("GET", "/w/"+e1.Token, nil, nil).corpo, `garanzia-valida">✅ Garanzia valida fino al 05/09/2028</p>`)
	}
	p.o.Imposta(time.Date(2028, 9, 5, 22, 30, 0, 0, time.UTC)) // le 00:30 del 6 settembre a Roma
	contiene(t, "terminata", b.vai("GET", "/w/"+e2.Token, nil, nil).corpo,
		`<p id="sale-public-banner" class="garanzia-striscia garanzia-terminata">⏳ Garanzia terminata il 05/09/2028</p>`)
}

// inventario: VEN-21, VEN-27
// Il rifiuto unico (risposta E): un token che non c'è, di forma sbagliata (corto, lungo, con caratteri fuori da base64url,
// con il riempimento, con una barra codificata), revocato, scaduto, della vendita nel cestino e il guasto del database
// danno lo stesso 404 «Documento non disponibile», identico al byte con le stesse intestazioni (senza Content-Type,
// no-store, no-referrer, X-Robots-Tag), e una HEAD lo stesso senza corpo. Ogni rifiuto scrive la sua riga
// sale.public_access_denied; il guasto (la riga che non si scrive) lascia una riga fissa nel registro, senza token.
func TestPaginaGaranziaRifiutoUnico(t *testing.T) {
	p := facceGaranzia(t)
	_, e := p.emessa(t)
	_, revocata := p.emessa(t, "sale_on", "2026-09-06")
	_, nelCestino := p.emessa(t, "sale_on", "2026-09-07")
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = '2026-11-21T09:00:00.000000Z' WHERE numero_documento = 3`)
	motivo := "QR sbagliato"
	var revId int64
	if err := p.d.Lettura.QueryRow(`SELECT id FROM revisioni_vendite WHERE numero_documento = 2`).Scan(&revId); err != nil {
		t.Fatal(err)
	}
	var venditaRev int64
	if err := p.d.Lettura.QueryRow(`SELECT vendita_id FROM revisioni_vendite WHERE id = ?`, revId).Scan(&venditaRev); err != nil {
		t.Fatal(err)
	}
	if err := p.v.Revoca(context.Background(), venditaRev, revId, &motivo, chiGaranzia); err != nil {
		t.Fatal(err)
	}
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.62"
	atteso := senzaVariabili(b.vai("GET", "/w/"+strings.Repeat("A", 43), nil, nil))
	if !strings.HasPrefix(atteso, "404\n") || !strings.HasSuffix(atteso, "\nDocumento non disponibile") ||
		strings.Contains(atteso, "\nContent-Type:") || !strings.Contains(atteso, "X-Robots-Tag: noindex, nofollow") ||
		!strings.Contains(atteso, "Cache-Control: no-store") || !strings.Contains(atteso, "Referrer-Policy: no-referrer") {
		t.Fatalf("rifiuto:\n%s", atteso)
	}
	percorsi := []string{"/w/corto", "/w/" + e.Token + "A", "/w/" + e.Token[:42] + "=", "/w/" + e.Token[:42] + "%2B",
		"/w/" + e.Token[:21] + "%2F" + e.Token[22:], "/w/" + e.Token[:42] + "%C3%A8", "/w/" + revocata.Token, "/w/" + nelCestino.Token}
	for _, x := range percorsi {
		if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
			t.Errorf("%d caratteri:\n%s", len(x), got)
		}
	}
	// La HEAD: stesso codice e intestazioni, nessun corpo; la pagina buona con la HEAD è un 200 senza corpo.
	if r := b.vai("HEAD", "/w/"+revocata.Token, nil, nil); r.codice != 404 || r.corpo != "" || r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Errorf("HEAD rifiutata:\n%s", senzaVariabili(r))
	}
	if r := b.vai("HEAD", "/w/"+e.Token, nil, nil); r.codice != 200 || r.corpo != "" || r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Errorf("HEAD buona:\n%s", senzaVariabili(r))
	}
	// Scaduta: il giorno dopo la scadenza del link (fine garanzia + 24 mesi alle 23:59:59.999999Z).
	p.o.Imposta(time.Date(2030, 9, 6, 0, 0, 0, 0, time.UTC))
	if got := senzaVariabili(b.vai("GET", "/w/"+e.Token, nil, nil)); got != atteso {
		t.Errorf("scaduta:\n%s", got)
	}
	p.o.Imposta(time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC))
	// Il guasto: la riga d'audit che non si scrive.
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, x := range []string{"/w/" + e.Token, "/w/" + strings.Repeat("A", 43)} {
		if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
			t.Errorf("guasto:\n%s", got)
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if n := strings.Count(p.reg.String(), "pagina della garanzia non letta"); n != 2 {
		t.Errorf("righe del guasto nel registro: %d\n%s", n, p.reg.String())
	}
	// Una riga «denied» per ogni rifiuto (il primo, i percorsi, la HEAD, la scaduta), «viewed» per la HEAD buona.
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_access_denied'
		AND risorsa = 'sale_revision' AND id_risorsa = 'unknown' AND esito = 'denied' AND attore = 'public' AND ip = '203.0.113.62'`); n != len(percorsi)+3 {
		t.Errorf("righe denied: %d, attese %d", n, len(percorsi)+3)
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_viewed'`); n != 1 {
		t.Errorf("righe viewed: %d", n)
	}
	tokenGaranziaMaiVisto(t, p, e.Token, revocata.Token, nelCestino.Token)
}

// inventario: VEN-27
// Sulla faccia interna /w/ non c'è (scelta tecnica 10, come /r/): un token buono, con o senza accesso, ha il 404 di sempre
// della faccia interna, non la pagina e non il rifiuto delle vendite, e non scrive righe.
func TestPaginaGaranziaNonSullaInterna(t *testing.T) {
	p := facceGaranzia(t)
	_, e := p.emessa(t)
	prima := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit`)
	nessuno := senzaVariabili(nuovoBrowser(t, p.interna).vai("GET", "/nessuna-rotta-"+strings.Repeat("x", 10), nil, nil))
	for nome, b := range map[string]*browser{"anonimo": nuovoBrowser(t, p.interna), "titolare": titolareDentro(t, p.interna)} {
		r := b.vai("GET", "/w/"+e.Token, nil, nil)
		if r.codice != 404 || strings.Contains(r.corpo, "Certificato di garanzia") || r.corpo == "Documento non disponibile" ||
			r.h.Get("X-Robots-Tag") != "" {
			t.Errorf("%s:\n%s", nome, senzaVariabili(r))
		}
		if nome == "anonimo" && senzaVariabili(r) != nessuno {
			t.Errorf("%s: non è il 404 di sempre:\n%s\n%s", nome, senzaVariabili(r), nessuno)
		}
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public%'`); n != 0 {
		t.Errorf("righe pubbliche dalla faccia interna: %d (prima %d)", n, prima)
	}
}

// inventario: VEN-21
// La rotta della pagina è il percorso del QR del documento di cortesia e del link mostrato una volta, più il token
// (scelta tecnica 1): se uno dei tre cambia, il QR già nei pacchi non aprirebbe più la pagina.
func TestRottaGaranziaUgualeAlQR(t *testing.T) {
	if stampe.PercorsoQR != percorsoPubblicoGaranzia || patternGaranzia != "GET "+stampe.PercorsoQR+"{token}" {
		t.Fatalf("QR %q, link %q, rotta %q", stampe.PercorsoQR, percorsoPubblicoGaranzia, patternGaranzia)
	}
	_, f, err := costruisciPubblica(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range f.rotte {
		if r.pattern == patternGaranzia {
			n++
			if r.chi != aperta || r.guscio {
				t.Errorf("rotta della garanzia: %+v", r)
			}
		}
	}
	if n != 1 {
		t.Errorf("rotta della garanzia registrata %d volte sulla faccia pubblica", n)
	}
	_, fi, err := costruisciInterna(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range fi.rotte {
		if strings.HasPrefix(strings.TrimPrefix(r.pattern, "GET "), percorsoPubblicoGaranzia) {
			t.Errorf("rotta della garanzia sulla faccia interna: %q", r.pattern)
		}
	}
}

// inventario: VEN-21
// Senza le vendite (Dipendenze.Vendite nil) la pagina è il rifiuto unico, con una riga fissa nel registro.
func TestPaginaGaranziaSenzaVendite(t *testing.T) {
	reg := &registroSicuro{}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), &utentiFinti{attivo: true})
	dd.Vendite = nil
	h, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	r := nuovoBrowser(t, h).vai("GET", "/w/"+strings.Repeat("A", 43), nil, nil)
	if r.codice != 404 || r.corpo != "Documento non disponibile" || r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Errorf("senza vendite:\n%s", senzaVariabili(r))
	}
	if !strings.Contains(reg.String(), "pagina della garanzia: vendite assenti") {
		t.Errorf("registro:\n%s", reg.String())
	}
}

// inventario: VEN-21, VEN-22, VEN-28
// Il nome dell'acquirente sulla faccia pubblica. Vendita nata qui (slice 224, D-168/D-234): la pagina del token e la
// versione aggiornata mostrano «Maria G. D. L.» in #sale-public-buyer, senza le altre parole del nome. La stessa vendita
// importata dal vecchio programma (id_flask, slice 235, D-237): le due pagine e il vecchio QR mostrano «M. G. D. L.», e
// nessuna parola del nome è nell'HTML. La scheda interna ha sempre il nome intero. Nome inventato.
func TestPaginaGaranziaNomeAbbreviato(t *testing.T) {
	const intero = "Maria Grazia De Luca"
	p := facceGaranzia(t)
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskGaranzia))
	id, e := p.emessa(t, "buyer_display_name", intero)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.64"
	dentro := titolareDentro(t, p.interna)
	pagina := func(nome, url, atteso string, vietate ...string) {
		t.Helper()
		r := b.vai("GET", url, nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", nome, r.codice)
		}
		contiene(t, nome, r.corpo, `<span id="sale-public-buyer">`+atteso+`</span>`)
		senzaCasuali := senzaCSRFDellaPagina(r.corpo) // «De» può capitare nel token
		for _, x := range vietate {
			if regexp.MustCompile(`(?i)\b` + x + `\b`).MatchString(senzaCasuali) {
				t.Errorf("%s: la parola %q del nome è nella pagina", nome, x)
			}
		}
	}
	scheda := func(nome string) {
		t.Helper()
		r := dentro.vai("GET", "/sales/"+strconv.FormatInt(id, 10), nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", nome, r.codice)
		}
		contiene(t, nome, r.corpo, intero)
	}
	pagina("pagina", "/w/"+e.Token, "Maria G. D. L.", "Grazia", "De", "Luca")
	pagina("corrente", "/w/"+e.Token+"/current", "Maria G. D. L.", "Grazia", "De", "Luca")
	scheda("scheda interna")
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = 4712 WHERE id = ?`, id)
	parole := strings.Fields(intero)
	pagina("importata, pagina", "/w/"+e.Token, "M. G. D. L.", parole...)
	pagina("importata, corrente", "/w/"+e.Token+"/current", "M. G. D. L.", parole...)
	pagina("importata, vecchio QR", qrFlask("4712"), "M. G. D. L.", parole...)
	scheda("importata, scheda interna")
}

// inventario: VEN-21, VEN-22, VEN-28
// Una vendita importata con un nome senza lettere: le tre pagine rispondono 200 con il campo dell'acquirente vuoto, senza
// errori nel registro dell'applicazione (D-237).
func TestPaginaGaranziaImportataSenzaLettere(t *testing.T) {
	p := facceGaranzia(t)
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskGaranzia))
	id, e := p.emessa(t, "buyer_display_name", "123 456")
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = 4712 WHERE id = ?`, id)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.65"
	for _, url := range []string{"/w/" + e.Token, "/w/" + e.Token + "/current", qrFlask("4712")} {
		r := b.vai("GET", url, nil, nil)
		if r.codice != 200 {
			t.Fatalf("codice %d", r.codice)
		}
		contiene(t, "pagina", r.corpo, `<span id="sale-public-buyer"></span>`, "Certificato di garanzia")
		nonContiene(t, "pagina", r.corpo, "123 456")
	}
	if strings.Contains(p.reg.String(), "level=ERROR") {
		t.Errorf("errori nel registro:\n%s", p.reg.String())
	}
}
