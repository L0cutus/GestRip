package web

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La scheda di una vendita (slice 149, VEN-03), come SalesLive :show e sales_live_test.exs dello standalone a
// go-baseline, senza LiveView: GET /sales/{id}. Tutti i dati sono inventati.

// revisioneVendita scrive la revisione numero n della vendita e dà il suo id.
func (p provaVendite) revisioneVendita(t *testing.T, vendita, n int64, data, descrizione string) int64 {
	t.Helper()
	r, err := p.d.Scrittura.Exec(`INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento,
		numero_documento, data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome,
		venditore_nome, condizioni_garanzia, hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
		VALUES (?, ?, 2026, 1, ?, 'eBay', ?, 24, ?, '2028-10-15', 'Acquirente Prova', 'Negozio Prova', 'Condizioni di prova',
		randomblob(32), '2030-10-15T23:59:59.999999Z', '2026-11-01T09:00:00.000000Z', '2026-11-01T09:00:00.000000Z')`,
		vendita, n, data, descrizione, data)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

func sid(id int64) string { return strconv.FormatInt(id, 10) }

// inventario: VEN-03, VEN-02
// La scheda di una vendita chiusa con tutti i campi, per titolare e dipendente: «← Indietro» al registro con i filtri e
// la pagina, il registro con gli stessi filtri sopra, la sezione con lo stato, il riquadro intero nell'ordine dello
// standalone (prezzo: il testo importato prima dei centesimi; la riga dell'indirizzo composta), le revisioni nel loro
// numero con la revoca in ora di Roma, e solo quelle della vendita. Le righe del registro portano i filtri anche qui.
func TestSchedaVenditaCompleta(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "Vinted", "Orologio <inventato> & bello", "Acquirente Uno", "returned", 2026, 4, 12050, false)
	eseguiSQL(t, p.d, `UPDATE vendite SET numero_serie = 'SN-PROVA-1', prezzo_testo = '99,9', mesi_garanzia = 36,
		acquirente_indirizzo = 'Via Inventata 1', acquirente_cap = '00000', acquirente_citta = 'Città Prova',
		acquirente_provincia = 'XX', acquirente_email = 'acquirente@example.test', acquirente_telefono = '000 0000000',
		acquirente_id_fiscale = 'CODICE-PROVA', note_interne = 'Nota <di> prova' WHERE id = ?`, id)
	altra := p.vendita(t, "2026-10-16", "eBay", "Anello inventato", "Acquirente Due", "", 2026, 5, nil, false)
	seconda := p.revisioneVendita(t, id, 2, "2026-10-16", "Orologio corretto")
	p.revisioneVendita(t, altra, 1, "2026-10-16", "Revisione di un'altra vendita")
	prima := p.revisioneVendita(t, id, 1, "2026-10-15", "Orologio <inventato> & bello")
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'QR <sbagliato>', ?)`,
		prima, "2026-11-02T09:05:00.000000Z")
	sezione := `<section class="vendita-scheda">
<h2>Reso</h2>
<div id="sale-detail" class="riquadro vendita-dettaglio">
<p id="sale-detail-code" class="vendita-codice">V-2026-0004</p>
<p id="sale-detail-status">Reso · 2026-10-15 · Vinted</p>
<p id="sale-detail-item">Orologio &lt;inventato&gt; &amp; bello</p>
<p id="sale-detail-serial">Matricola: SN-PROVA-1</p>
<p id="sale-detail-price">Prezzo: 99,9 €</p>
<p id="sale-detail-warranty-months">Garanzia: 36 mesi</p>
<p id="sale-detail-buyer">Acquirente Uno</p>
<p id="sale-detail-address">Via Inventata 1 00000 Città Prova XX</p>
<p id="sale-detail-email">acquirente@example.test</p>
<p id="sale-detail-phone">000 0000000</p>
<p id="sale-detail-fiscal-id">CODICE-PROVA</p>
<p id="sale-detail-notes">Note interne: Nota &lt;di&gt; prova</p>
<p id="sale-detail-closure">2026-11-02: Motivo inventato</p>
</div>
<div id="staff-photos" class="vendita-foto">
</div>
`
	// Fra le foto e le revisioni, solo per il titolare, il modulo della riapertura (slice 154).
	revisioni := `<ol id="sale-revisions" class="vendita-revisioni">
<li id="revision-` + sid(prima) + `">Revisione 1 · 2026-10-15 · Orologio &lt;inventato&gt; &amp; bello<p class="vendita-revoca">Link revocato il 02/11/2026 10:05 · QR &lt;sbagliato&gt;</p></li>
<li id="revision-` + sid(seconda) + `">Revisione 2 · 2026-10-16 · Orologio corretto</li>
</ol>
</section>
</main>`
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/sales/"+sid(id), nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", nome, r.codice)
		}
		// Il titolare ha, sotto la revisione corrente non revocata, il modulo della revoca (slice 155).
		base, revisioni := revisioni, revisioni
		revisioniCon := func(string) string { return base }
		if nome == "titolare" {
			revisioniCon = func(query string) string {
				return strings.Replace(base, "Orologio corretto</li>", "Orologio corretto"+moduloRevocaAtteso(id, seconda, 2, query, b.token, true, ""), 1)
			}
			revisioni = revisioniCon("")
		}
		contiene(t, nome, r.corpo, "<title>Vendite · Laboratorio</title>",
			`<main class="gs-page">`+"\n"+`<nav class="gs-back-bar" aria-label="Ritorno"><a id="sale-back" href="/sales" class="gs-back-btn">← Indietro</a></nav>`+"\n"+`<div class="vendite-testa">`,
			`<p id="register-total">2 vendite</p>`, `id="sale-`+sid(altra)+`"`,
			rigaVendita(id, "", "V-2026-0004", "2026-10-15", "Reso", "99,9 €", "Orologio &lt;inventato&gt; &amp; bello", "Acquirente Uno", "Vinted"),
			`</div>`+"\n"+sezione, revisioni)
		// Il modulo del PDF (slice 157) prima delle revisioni, per tutti, con la revisione più recente scelta e senza token.
		pdf := moduloPDFAtteso(id, b.token, "", [2]int64{prima, 1}, [2]int64{seconda, 2})
		if nome == "dipendente" {
			contiene(t, nome, r.corpo, sezione+pdf+revisioni)
		} else {
			// «🗑 Sposta nel cestino» (slice 158) solo per il titolare, fra le foto e la riapertura.
			contiene(t, nome, r.corpo, sezione+cestinoVenditaAtteso(id, "", b.token)+`<form id="reopen-form" action="/sales/`+sid(id)+`/riapri" method="post"`, codaRiapertura("")+strings.TrimPrefix(pdf, `<form id="sale-pdf-form"`)+revisioni)
		}
		nonContiene(t, nome, r.corpo, "Revisione di un&#39;altra vendita", `role="alert"`)
		// Con i filtri e una pagina oltre l'ultima: il registro filtrato, la barra e le righe alla pagina mostrata.
		r = b.vai("GET", "/sales/"+sid(id)+"?cerca=+orologio+&stato=returned&data_da=ieri&p=7", nil, nil)
		contiene(t, nome+" con filtri", r.corpo,
			`<a id="sale-back" href="/sales?cerca=orologio&amp;stato=returned" class="gs-back-btn">← Indietro</a>`,
			`name="filters[cerca]" value="orologio"`, `<option value="returned" selected>Reso</option>`, `<p id="register-total">1 vendita</p>`,
			`<a id="sale-`+sid(id)+`" href="/sales/`+sid(id)+`?cerca=orologio&amp;stato=returned" `, sezione, revisioniCon("?cerca=orologio&amp;stato=returned"))
		nonContiene(t, nome+" con filtri", r.corpo, `id="sale-`+sid(altra)+`"`)
		// La vendita aperta resta sotto anche se il registro filtrato non la mostra; la barra porta la pagina dalla 2.
		r = b.vai("GET", "/sales/"+sid(id)+"?canale=eBay&p=%2B1", nil, nil)
		contiene(t, nome+" fuori dal registro", r.corpo, `<a id="sale-back" href="/sales?canale=eBay" class="gs-back-btn">`,
			`<p id="register-total">1 vendita</p>`, `<p id="sale-detail-code" class="vendita-codice">V-2026-0004</p>`)
		nonContiene(t, nome+" fuori dal registro", r.corpo, `<a id="sale-`+sid(id)+`"`)
		// «+N» è un id (Id.positive/1).
		r = b.vai("GET", "/sales/%2B"+sid(altra), nil, nil)
		contiene(t, nome+" +id", r.corpo, `<p id="sale-detail-code" class="vendita-codice">V-2026-0005</p>`, "<h2>Emessa</h2>")
	}
	// La barra porta la pagina quando è dalla 2.
	for i := int64(10); i < 41; i++ {
		p.vendita(t, "2026-10-17", "Etsy", "Spilla inventata", "Acquirente Tre", "", 2026, i, nil, false)
	}
	r := titolareDentro(t, p.h).vai("GET", "/sales/"+sid(id)+"?p=2", nil, nil)
	contiene(t, "pagina 2", r.corpo, `<a id="sale-back" href="/sales?p=2" class="gs-back-btn">`, `<span id="register-page">Pagina 2 di 2</span>`,
		`href="/sales/`+sid(id)+`?p=2"`)
}

// inventario: VEN-03
// Le righe facoltative come il :if dello standalone: una bozza senza niente («Bozza non emessa», nessuna riga facoltativa,
// il modulo della bozza della 150, elenco delle revisioni vuoto); un testo vuoto disegna la sua riga (nil no); la riga dell'indirizzo solo con via o città;
// il prezzo dai centesimi senza il testo importato, o dal testo importato vuoto.
func TestSchedaVenditaRigheFacoltative(t *testing.T) {
	p := facciaConVendite(t, nil)
	bozza := p.vendita(t, "2026-11-03", "Altro", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	eseguiSQL(t, p.d, `UPDATE vendite SET acquirente_cap = '00000', acquirente_provincia = 'XX' WHERE id = ?`, bozza)
	b := dipendenteDentro(t, p.h)
	r := b.vai("GET", "/sales/"+sid(bozza), nil, nil)
	contiene(t, "bozza", r.corpo, `<section class="vendita-scheda">
<h2>Bozza</h2>
<div id="sale-detail" class="riquadro vendita-dettaglio">
<p id="sale-detail-code" class="vendita-codice">Bozza non emessa</p>
<p id="sale-detail-status">Bozza · 2026-11-03 · Altro</p>
<p id="sale-detail-item">Bracciale inventato</p>
<p id="sale-detail-warranty-months">Garanzia: 24 mesi</p>
<p id="sale-detail-buyer">Acquirente Due</p>
</div>
<div id="staff-photos" class="vendita-foto">
</div>
<form id="sale-form" action="/sales/`+sid(bozza)+`/modifica" method="post"`, "</form>\n</div>\n"+`<ol id="sale-revisions" class="vendita-revisioni">
</ol>
</section>`)

	vuoti := p.vendita(t, "2026-11-04", "Sito", "Collana inventata", "Acquirente Tre", "", 2026, 1, 500, false)
	eseguiSQL(t, p.d, `UPDATE vendite SET numero_serie = '', prezzo_testo = '', acquirente_indirizzo = '', acquirente_cap = '00000',
		acquirente_email = '', acquirente_telefono = '', acquirente_id_fiscale = '', note_interne = '' WHERE id = ?`, vuoti)
	r = b.vai("GET", "/sales/"+sid(vuoti), nil, nil)
	contiene(t, "testi vuoti", r.corpo, `<p id="sale-detail-item">Collana inventata</p>
<p id="sale-detail-serial">Matricola: </p>
<p id="sale-detail-price">Prezzo: 5,00 €</p>
<p id="sale-detail-warranty-months">Garanzia: 24 mesi</p>
<p id="sale-detail-buyer">Acquirente Tre</p>
<p id="sale-detail-address">00000</p>
<p id="sale-detail-email"></p>
<p id="sale-detail-phone"></p>
<p id="sale-detail-fiscal-id"></p>
<p id="sale-detail-notes">Note interne: </p>
</div>`)

	citta := p.vendita(t, "2026-11-05", "Etsy", "Spilla inventata", "Acquirente Quattro", "annulled", 2026, 2, nil, false)
	eseguiSQL(t, p.d, `UPDATE vendite SET acquirente_citta = 'Città Prova', acquirente_provincia = 'XX' WHERE id = ?`, citta)
	r = b.vai("GET", "/sales/"+sid(citta), nil, nil)
	contiene(t, "città", r.corpo, "<h2>Annullata</h2>", `<p id="sale-detail-buyer">Acquirente Quattro</p>
<p id="sale-detail-address">Città Prova XX</p>
<p id="sale-detail-closure">2026-11-02: Motivo inventato</p>
</div>`)
	nonContiene(t, "città", r.corpo, `id="sale-detail-price"`, `id="sale-detail-serial"`)
}

// inventario: VEN-03, VEN-02
// «Vendita non trovata.»: un id che non è un intero positivo, che nessuno ha scritto, una vendita nel cestino (emessa o
// bozza). Si torna al registro con i filtri dell'indirizzo e il messaggio nel riquadro degli errori, una volta. Per il
// dipendente come per il titolare.
func TestSchedaVenditaNonTrovata(t *testing.T) {
	p := facciaConVendite(t, nil)
	buttata := p.vendita(t, "2026-10-21", "Etsy", "Collana buttata", "Acquirente Cestino", "", 2026, 3, 500, true)
	p.revisioneVendita(t, buttata, 1, "2026-10-21", "Collana buttata")
	bozza := p.vendita(t, "2026-10-22", "Etsy", "Bozza buttata", "Acquirente Cestino", "", 0, 0, nil, true)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		for _, id := range []string{"999", "abc", "0", "-1", "1.5", "1e2", "%20" + sid(buttata), sid(buttata), sid(bozza), "99999999999999999999"} {
			if r := b.vai("GET", "/sales/"+id, nil, nil); !redirectA(r, "/sales") {
				t.Errorf("%s %s: %d %q", nome, id, r.codice, r.location)
			}
			r := b.vai("GET", "/sales", nil, nil)
			contiene(t, nome+" "+id, r.corpo, `<div role="alert" class="flash flash-errore">Vendita non trovata.</div>`)
			if r := b.vai("GET", "/sales", nil, nil); r.codice != 200 || strings.Contains(r.corpo, "Vendita non trovata.") {
				t.Errorf("%s %s: il messaggio resta", nome, id)
			}
		}
		// I filtri dell'indirizzo, letti come li legge il registro, e la pagina.
		for q, dove := range map[string]string{
			"?cerca=+anello+&stato=&data_a=2026-12-31&canale[]=x": "/sales?cerca=anello&data_a=2026-12-31",
			"?stato=issued&p=3":   "/sales?stato=issued&p=3",
			"?p=abc&data_da=ieri": "/sales",
		} {
			if r := b.vai("GET", "/sales/999"+q, nil, nil); !redirectA(r, dove) {
				t.Errorf("%s %s: %d %q, atteso %q", nome, q, r.codice, r.location, dove)
			}
		}
	}
}

// venditeSenzaRegistro aprono la scheda ma non leggono il registro.
type venditeSenzaRegistro struct{ venditeGuaste }

func (venditeSenzaRegistro) Dettaglio(context.Context, int64) (vendite.Scheda, error) {
	return vendite.Scheda{Riga: vendite.Riga{ID: 1, Stato: vendite.StatoBozza}}, nil
}

// venditeSchedaGuasta leggono il registro ma non la vendita.
type venditeSchedaGuasta struct{ venditeFinte }

func (venditeSchedaGuasta) Dettaglio(context.Context, int64) (vendite.Scheda, error) {
	return vendite.Scheda{}, errors.New("database guasto")
}

// inventario: VEN-03, ACC-05, ACC-02
// Chi non è entrato va al login con la pagina ricordata e, dopo l'entrata, torna alla scheda chiesta; un guasto del database (nella vendita, nel registro o in tutti e
// due) e la faccia senza vendite sono il 500 dello standalone, non «Vendita non trovata.».
func TestSchedaVenditaAccessoEGuasti(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Orologio inventato", "Acquirente Uno", "", 2026, 1, nil, false)
	anonimo := nuovoBrowser(t, p.h)
	if r := anonimo.vai("GET", "/sales/"+sid(id)+"?stato=issued", nil, nil); !redirectA(r, "/login") {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	// Dopo l'entrata si torna alla scheda chiesta, con i suoi filtri (ACC-02).
	if r := anonimo.prova("titolare@esempio.it", pwProva); !redirectA(r, "/sales/"+sid(id)+"?stato=issued") {
		t.Errorf("ritorno dopo l'entrata: %d %q", r.codice, r.location)
	}
	for nome, v := range map[string]Vendite{"guaste": venditeGuaste{}, "senza registro": venditeSenzaRegistro{}, "vendita guasta": venditeSchedaGuasta{},
		"assenti": nil} {
		u := &utentiFinti{attivo: true, ruolo: accounts.Dipendente}
		dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, u)
		dd.Vendite = v
		b := nuovoBrowser(t, mustInterna(t, dd))
		if r := b.entra(emailProva, passwordProva); !redirectA(r, "/") {
			t.Fatalf("%s: accesso %d", nome, r.codice)
		}
		if r := b.vai("GET", "/sales/1", nil, nil); r.codice != 500 {
			t.Errorf("%s: %d %q", nome, r.codice, r.location)
		}
	}
	// La faccia finta delle altre prove: ogni vendita è non trovata.
	u := &utentiFinti{attivo: true, ruolo: accounts.Titolare}
	b := nuovoBrowser(t, mustInterna(t, dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, u)))
	b.entra(emailProva, passwordProva)
	if r := b.vai("GET", "/sales/1", nil, nil); !redirectA(r, "/sales") {
		t.Errorf("vendite finte: %d %q", r.codice, r.location)
	}
}
