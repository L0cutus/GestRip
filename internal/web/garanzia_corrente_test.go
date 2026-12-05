package web

import (
	"context"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/vendite"
)

// La versione aggiornata /w/{token}/current, il link «Consulta la versione corrente» e l'effetto pubblico della revoca
// sulla faccia pubblica (slice 162, VEN-22, VEN-26), come PublicSaleController.current/2 (document/3 con :current) e
// show.html.heex dello standalone a go-baseline. Tutti i dati, i nomi e i token sono inventati.

// correggiGaranzia corregge la vendita id con la descrizione data e dà l'emissione nuova.
func (p provaGaranzia) correggiGaranzia(t *testing.T, id int64, descrizione string) vendite.Emissione {
	t.Helper()
	m := vendite.ModuloBozza{}
	for k, v := range map[string]string{"sale_on": "2026-09-05", "channel": "Vinted", "item_description": descrizione,
		"buyer_display_name": "Acquirente Inventato"} {
		m[k] = &v
	}
	e, err := p.v.Correggi(context.Background(), id, m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// revocaGaranzia revoca il link della revisione dell'emissione e della vendita id.
func (p provaGaranzia) revocaGaranzia(t *testing.T, id int64, e vendite.Emissione) {
	t.Helper()
	motivo := "Revoca inventata"
	if err := p.v.Revoca(context.Background(), id, e.Revisione, &motivo, chiGaranzia); err != nil {
		t.Fatal(err)
	}
}

// riquadroSostituita è il riquadro «Versione sostituita» di show.html.heex, con il link alla corrente se c'è.
func riquadroSostituita(link string) string {
	s := `<aside id="replaced-notice" class="garanzia-sostituita">
<strong>Versione sostituita</strong>
<p>Questo documento conserva i dati originali.</p>
`
	if link != "" {
		s += `<a class="garanzia-corrente" href="` + link + `">Consulta la versione corrente</a>
`
	}
	return s + `</aside>`
}

// inventario: VEN-22, VEN-27
// Una vendita corretta: la pagina del QR vecchio è «sostituita» con il link «Consulta la versione corrente» a
// /w/<token vecchio>/current (l'href di current_href, senza il token della corrente); il link porta alla revisione nuova,
// 200 text/html con no-store, no-referrer e noindex, senza riquadro «sostituita» e senza nessuno dei due token. Lo stesso
// dal QR nuovo. La pagina della corrente non ha il link (non è sostituita). Il registro delle richieste ha il pattern,
// mai il token; la HEAD come la GET senza corpo.
func TestVersioneCorrentePubblica(t *testing.T) {
	p := facceGaranzia(t)
	id, e1 := p.emessa(t)
	e2 := p.correggiGaranzia(t, id, "Anello corretto")
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.71"
	r := b.vai("GET", "/w/"+e1.Token, nil, nil)
	contiene(t, "pagina vecchia", r.corpo, riquadroSostituita("/w/"+e1.Token+"/current"), `>Anello inventato</span>`)
	nonContiene(t, "pagina vecchia", r.corpo, e2.Token, "Anello corretto")
	if strings.Count(r.corpo, e1.Token) != 1 {
		t.Errorf("il token vecchio fuori dal link: %d volte", strings.Count(r.corpo, e1.Token))
	}
	for _, e := range []vendite.Emissione{e1, e2} {
		r := b.vai("GET", "/w/"+e.Token+"/current", nil, nil)
		if r.codice != 200 || r.h.Get("Content-Type") != "text/html; charset=utf-8" || r.h.Get("Cache-Control") != "no-store" ||
			r.h.Get("Referrer-Policy") != "no-referrer" || r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
			t.Fatalf("corrente:\n%s", senzaVariabili(r))
		}
		contiene(t, "corrente", r.corpo, `<p id="sale-public-document" class="garanzia-documento">Documento V-2026-0001 · acquisto del 05/09/2026</p>
<p id="sale-public-banner" class="garanzia-striscia garanzia-valida">✅ Garanzia valida fino al 05/09/2028</p>
<section class="garanzia-riquadro">`, `>Anello corretto</span>`)
		nonContiene(t, "corrente", r.corpo, "replaced-notice", "Consulta la versione corrente", "/current", e1.Token, e2.Token,
			"Anello inventato")
		if h := b.vai("HEAD", "/w/"+e.Token+"/current", nil, nil); h.codice != 200 || h.corpo != "" {
			t.Errorf("HEAD:\n%s", senzaVariabili(h))
		}
	}
	nonContiene(t, "pagina nuova", b.vai("GET", "/w/"+e2.Token, nil, nil).corpo, "replaced-notice", "/current")
	tokenGaranziaMaiVisto(t, p, e1.Token, e2.Token)
	if !strings.Contains(p.reg.String(), `rotta="GET /w/{token}/current"`) {
		t.Errorf("la riga della richiesta senza il pattern:\n%s", p.reg.String())
	}
}

// inventario: VEN-22, VEN-26, VEN-27
// L'effetto pubblico della revoca, visibile subito, con il rifiuto unico identico al byte (anche con la HEAD): revocata
// la corrente, la pagina del QR vecchio resta «sostituita» senza il link, la sua /current è il rifiuto, e il QR revocato
// è il rifiuto su pagina e corrente. Una correzione riapre link e /current sulla revisione nuova; revocare la revisione
// vecchia chiude solo il suo QR. La vendita chiusa ha la striscia rossa anche sulla corrente, riaperta torna verde; nel
// cestino la /current è il rifiuto, ripristinata torna. Un token inventato o di forma sbagliata sulla /current è il
// rifiuto.
func TestVersioneCorrenteRevocaPubblica(t *testing.T) {
	p := facceGaranzia(t)
	id, e1 := p.emessa(t)
	e2 := p.correggiGaranzia(t, id, "Anello corretto")
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.72"
	atteso := senzaVariabili(b.vai("GET", "/w/"+strings.Repeat("A", 43)+"/current", nil, nil))
	if !strings.HasPrefix(atteso, "404\n") || !strings.HasSuffix(atteso, "\nDocumento non disponibile") ||
		strings.Contains(atteso, "\nContent-Type:") || !strings.Contains(atteso, "X-Robots-Tag: noindex, nofollow") {
		t.Fatalf("rifiuto:\n%s", atteso)
	}
	if got := senzaVariabili(b.vai("GET", "/w/"+strings.Repeat("A", 43), nil, nil)); got != atteso {
		t.Fatalf("rifiuto della pagina diverso da quello della corrente:\n%s", got)
	}
	rifiuto := func(nome, percorso string) {
		t.Helper()
		if got := senzaVariabili(b.vai("GET", percorso, nil, nil)); got != atteso {
			t.Errorf("%s:\n%s", nome, got)
		}
		if h := b.vai("HEAD", percorso, nil, nil); h.codice != 404 || h.corpo != "" || h.h.Get("X-Robots-Tag") != "noindex, nofollow" {
			t.Errorf("%s, HEAD:\n%s", nome, senzaVariabili(h))
		}
	}
	rifiuto("forma sbagliata", "/w/corto/current")
	p.revocaGaranzia(t, id, e2)
	r := b.vai("GET", "/w/"+e1.Token, nil, nil)
	contiene(t, "corrente revocata", r.corpo, riquadroSostituita(""))
	nonContiene(t, "corrente revocata", r.corpo, "Consulta la versione corrente", "/current")
	rifiuto("corrente dal QR vecchio, corrente revocata", "/w/"+e1.Token+"/current")
	rifiuto("QR revocato", "/w/"+e2.Token)
	rifiuto("corrente dal QR revocato", "/w/"+e2.Token+"/current")

	e3 := p.correggiGaranzia(t, id, "Anello ricorretto")
	contiene(t, "dopo la correzione", b.vai("GET", "/w/"+e1.Token, nil, nil).corpo, riquadroSostituita("/w/"+e1.Token+"/current"))
	r = b.vai("GET", "/w/"+e1.Token+"/current", nil, nil)
	contiene(t, "corrente dopo la correzione", r.corpo, `>Anello ricorretto</span>`)
	nonContiene(t, "corrente dopo la correzione", r.corpo, e3.Token)
	rifiuto("corrente dal QR revocato dopo la correzione", "/w/"+e2.Token+"/current")

	data, motivo := "2026-11-20", "Motivo inventato"
	if err := p.v.Chiudi(context.Background(), id, vendite.StatoRimborsata, &data, &motivo, chiGaranzia); err != nil {
		t.Fatal(err)
	}
	contiene(t, "chiusa", b.vai("GET", "/w/"+e1.Token+"/current", nil, nil).corpo,
		`<p id="sale-public-banner" class="garanzia-striscia garanzia-non-attiva">❌ Vendita rimborsata — garanzia non attiva</p>`)
	if err := p.v.Riapri(context.Background(), id, &motivo, chiGaranzia); err != nil {
		t.Fatal(err)
	}
	contiene(t, "riaperta", b.vai("GET", "/w/"+e1.Token+"/current", nil, nil).corpo, `garanzia-valida">✅ Garanzia valida fino al 05/09/2028</p>`)

	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = '2026-11-21T09:00:00.000000Z' WHERE id = ?`, id)
	rifiuto("nel cestino", "/w/"+e1.Token+"/current")
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, id)
	if r := b.vai("GET", "/w/"+e1.Token+"/current", nil, nil); r.codice != 200 {
		t.Errorf("ripristinata:\n%s", senzaVariabili(r))
	}

	p.revocaGaranzia(t, id, e1)
	rifiuto("QR vecchio revocato", "/w/"+e1.Token)
	rifiuto("corrente dal QR vecchio revocato", "/w/"+e1.Token+"/current")
	if r := b.vai("GET", "/w/"+e3.Token+"/current", nil, nil); r.codice != 200 || !strings.Contains(r.corpo, `>Anello ricorretto</span>`) {
		t.Errorf("QR nuovo dopo la revoca del vecchio:\n%s", senzaVariabili(r))
	}
	tokenGaranziaMaiVisto(t, p, e1.Token, e2.Token, e3.Token)
}

// inventario: VEN-22, VEN-27
// Sulla faccia interna /w/{token}/current non c'è (scelta tecnica 10): il 404 di sempre, nessuna riga. Sulla pubblica un
// guasto è il rifiuto unico con una riga fissa nel registro, senza token. La rotta è registrata una volta sola, sulla
// faccia pubblica, aperta e senza guscio, ed è il percorso della pagina più «/current».
func TestVersioneCorrenteSoloPubblica(t *testing.T) {
	if patternCorrente != patternGaranzia+"/current" {
		t.Fatalf("rotta della corrente %q", patternCorrente)
	}
	p := facceGaranzia(t)
	_, e := p.emessa(t)
	nessuno := senzaVariabili(nuovoBrowser(t, p.interna).vai("GET", "/nessuna-rotta-"+strings.Repeat("x", 10), nil, nil))
	if got := senzaVariabili(nuovoBrowser(t, p.interna).vai("GET", "/w/"+e.Token+"/current", nil, nil)); got != nessuno {
		t.Errorf("faccia interna:\n%s", got)
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public%'`); n != 0 {
		t.Errorf("righe pubbliche dalla faccia interna: %d", n)
	}
	// Sulla pubblica, il guasto (la riga d'audit che non si scrive) è il rifiuto unico con la riga fissa nel registro.
	pub := nuovoBrowser(t, p.pubblica)
	atteso := senzaVariabili(pub.vai("GET", "/w/"+strings.Repeat("A", 43)+"/current", nil, nil))
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	if got := senzaVariabili(pub.vai("GET", "/w/"+e.Token+"/current", nil, nil)); got != atteso {
		t.Errorf("guasto:\n%s", got)
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if n := strings.Count(p.reg.String(), "pagina della garanzia non letta"); n != 1 {
		t.Errorf("righe del guasto nel registro: %d", n)
	}
	tokenGaranziaMaiVisto(t, p, e.Token)
	_, f, err := costruisciPubblica(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range f.rotte {
		if r.pattern == patternCorrente {
			n++
			if r.chi != aperta || r.guscio {
				t.Errorf("rotta della corrente: %+v", r)
			}
		}
	}
	if n != 1 {
		t.Errorf("rotta della corrente registrata %d volte", n)
	}
}
