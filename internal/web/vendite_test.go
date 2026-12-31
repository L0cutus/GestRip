package web

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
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

// Il registro delle vendite (slice 148, VEN-01, VEN-02), come SalesLive :index e sales_live_test.exs dello standalone a
// go-baseline, senza LiveView: GET /sales e il modulo dei filtri GET /sales/filtra. Tutti i dati sono inventati.

// venditeFinte è il registro vuoto delle prove che non guardano le vendite.
type venditeFinte struct{}

func (venditeFinte) Registro(_ context.Context, f vendite.Filtri) (vendite.Registro, error) {
	f.Pagina = 1
	return vendite.Registro{Filtri: f, Pagine: 1}, nil
}

func (venditeFinte) Dettaglio(context.Context, int64) (vendite.Scheda, error) {
	return vendite.Scheda{}, vendite.ErrVenditaNonTrovata
}

func (venditeFinte) CreaBozza(context.Context, vendite.ModuloBozza, audit.Contesto) (int64, error) {
	return 0, errors.New("vendite finte")
}

func (venditeFinte) ModificaBozza(context.Context, int64, vendite.ModuloBozza, audit.Contesto) error {
	return vendite.ErrVenditaNonTrovata
}

func (venditeFinte) EliminaBozza(context.Context, int64, audit.Contesto) error {
	return vendite.ErrVenditaNonTrovata
}

func (venditeFinte) FotoAllegata(context.Context, int64, string, audit.Contesto) (int64, error) {
	return 0, vendite.ErrVenditaNonTrovata
}

func (venditeFinte) RimuoviFoto(context.Context, int64, string, audit.Contesto) error {
	return vendite.ErrVenditaNonTrovata
}

func (venditeFinte) LeggiFotoPersonale(context.Context, int64, string, audit.Contesto) (*vendite.FotoLetta, error) {
	return nil, nil
}

func (venditeFinte) Emetti(context.Context, int64, audit.Contesto) (vendite.Emissione, error) {
	return vendite.Emissione{}, vendite.ErrVenditaNonTrovata
}

func (venditeFinte) Correggi(context.Context, int64, vendite.ModuloBozza, audit.Contesto) (vendite.Emissione, error) {
	return vendite.Emissione{}, vendite.ErrVenditaNonTrovata
}

func (venditeFinte) Chiudi(context.Context, int64, string, *string, *string, audit.Contesto) error {
	return vendite.ErrVenditaNonTrovata
}

func (venditeFinte) Riapri(context.Context, int64, *string, audit.Contesto) error {
	return vendite.ErrNonChiusa
}

func (venditeFinte) Revoca(context.Context, int64, int64, *string, audit.Contesto) error {
	return vendite.ErrRevocaNonConsentita
}

func (venditeFinte) DocumentoCortesia(context.Context, int64, int64, string, audit.Contesto,
	func(vendite.RevisioneDocumento) ([]byte, error)) (vendite.Documento, error) {
	return vendite.Documento{}, vendite.ErrDocumentoNonDisponibile
}

func (venditeFinte) PaginaGaranzia(context.Context, string, audit.Contesto) (vendite.PaginaGaranzia, error) {
	return vendite.PaginaGaranzia{}, vendite.ErrGaranziaNonDisponibile
}

func (venditeFinte) VersioneCorrente(context.Context, string, audit.Contesto) (vendite.PaginaGaranzia, error) {
	return vendite.PaginaGaranzia{}, vendite.ErrGaranziaNonDisponibile
}
func (venditeFinte) FotoGaranzia(context.Context, string, string, bool, string) (*vendite.FotoLetta, error) {
	return nil, nil
}
func (venditeFinte) PaginaGaranziaFlask(context.Context, string, string, string, audit.Contesto) (vendite.PaginaGaranzia, error) {
	return vendite.PaginaGaranzia{}, vendite.ErrGaranziaNonDisponibile
}
func (venditeFinte) FotoGaranziaFlask(context.Context, string, string, vendite.CredenzialeFotoFlask, string) (*vendite.FotoLetta, error) {
	return nil, nil
}

// venditeGuaste rispondono sempre con un errore.
type venditeGuaste struct{}

func (venditeGuaste) CreaBozza(context.Context, vendite.ModuloBozza, audit.Contesto) (int64, error) {
	return 0, errors.New("database guasto")
}

func (venditeGuaste) ModificaBozza(context.Context, int64, vendite.ModuloBozza, audit.Contesto) error {
	return errors.New("database guasto")
}

func (venditeGuaste) EliminaBozza(context.Context, int64, audit.Contesto) error {
	return errors.New("database guasto")
}

func (venditeGuaste) FotoAllegata(context.Context, int64, string, audit.Contesto) (int64, error) {
	return 0, errors.New("database guasto")
}

func (venditeGuaste) RimuoviFoto(context.Context, int64, string, audit.Contesto) error {
	return errors.New("database guasto")
}

func (venditeGuaste) LeggiFotoPersonale(context.Context, int64, string, audit.Contesto) (*vendite.FotoLetta, error) {
	return nil, errors.New("database guasto")
}

func (venditeGuaste) Emetti(context.Context, int64, audit.Contesto) (vendite.Emissione, error) {
	return vendite.Emissione{}, errors.New("database guasto")
}

func (venditeGuaste) Correggi(context.Context, int64, vendite.ModuloBozza, audit.Contesto) (vendite.Emissione, error) {
	return vendite.Emissione{}, errors.New("database guasto")
}

func (venditeGuaste) Chiudi(context.Context, int64, string, *string, *string, audit.Contesto) error {
	return errors.New("database guasto")
}

func (venditeGuaste) Riapri(context.Context, int64, *string, audit.Contesto) error {
	return errors.New("database guasto")
}

func (venditeGuaste) Revoca(context.Context, int64, int64, *string, audit.Contesto) error {
	return errors.New("database guasto")
}

func (venditeGuaste) DocumentoCortesia(context.Context, int64, int64, string, audit.Contesto,
	func(vendite.RevisioneDocumento) ([]byte, error)) (vendite.Documento, error) {
	return vendite.Documento{}, errors.New("database guasto")
}

func (venditeGuaste) PaginaGaranzia(context.Context, string, audit.Contesto) (vendite.PaginaGaranzia, error) {
	return vendite.PaginaGaranzia{}, errors.New("database guasto")
}

func (venditeGuaste) VersioneCorrente(context.Context, string, audit.Contesto) (vendite.PaginaGaranzia, error) {
	return vendite.PaginaGaranzia{}, errors.New("database guasto")
}
func (venditeGuaste) FotoGaranzia(context.Context, string, string, bool, string) (*vendite.FotoLetta, error) {
	return nil, errors.New("database guasto")
}
func (venditeGuaste) PaginaGaranziaFlask(context.Context, string, string, string, audit.Contesto) (vendite.PaginaGaranzia, error) {
	return vendite.PaginaGaranzia{}, errors.New("database guasto")
}
func (venditeGuaste) FotoGaranziaFlask(context.Context, string, string, vendite.CredenzialeFotoFlask, string) (*vendite.FotoLetta, error) {
	return nil, errors.New("database guasto")
}

func (venditeGuaste) Registro(context.Context, vendite.Filtri) (vendite.Registro, error) {
	return vendite.Registro{}, errors.New("database guasto")
}

func (venditeGuaste) Dettaglio(context.Context, int64) (vendite.Scheda, error) {
	return vendite.Scheda{}, errors.New("database guasto")
}

type provaVendite struct {
	h http.Handler
	d *db.DB
}

// facciaConVendite è la faccia interna con un database vero, gli account di contiBase e le vendite vere; extra aggiunge
// rotte.
func facciaConVendite(t *testing.T, extra func(*facciaWeb, *http.ServeMux)) provaVendite {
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
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti = o, ratelimit.Nuovo(o)
	dd.Vendite = vendite.Nuove(d, o)
	h, _, err := costruisciInterna(dd, extra)
	if err != nil {
		t.Fatal(err)
	}
	return provaVendite{h: h, d: d}
}

// vendita scrive una vendita inventata: numero 0 è una bozza; altrimenti emessa, o lo stato chiuso dato.
func (p provaVendite) vendita(t *testing.T, data, canale, descrizione, acquirente, stato string, anno, numero int64, prezzo any, cestino bool) int64 {
	t.Helper()
	var a, n, emessa, chiusa, motivo, buttata any
	if numero != 0 {
		a, n, emessa = anno, numero, "2026-11-01T09:00:00.000000Z"
		if stato == "" {
			stato = "issued"
		}
	} else {
		stato = "draft"
	}
	if stato != "draft" && stato != "issued" {
		chiusa, motivo = "2026-11-02", "Motivo inventato"
	}
	if cestino {
		buttata = "2026-11-20T09:00:00.000000Z"
	}
	r, err := p.d.Scrittura.Exec(`INSERT INTO vendite (data_vendita, canale, descrizione, prezzo_centesimi, acquirente_nome, stato,
		anno_documento, numero_documento, emessa_il, data_chiusura, motivo_chiusura, cancellata_il, creato_il, aggiornato_il)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '2026-11-01T09:00:00.000000Z', '2026-11-01T09:00:00.000000Z')`,
		data, canale, descrizione, prezzo, acquirente, stato, a, n, emessa, chiusa, motivo, buttata)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

// rigaVendita è la riga del registro, un link alla scheda; href "" è la scheda senza filtri.
func rigaVendita(id int64, href, codice, data, stato, prezzo, articolo, acquirente, canale string) string {
	sid := strconv.FormatInt(id, 10)
	if href == "" {
		href = "/sales/" + sid
	}
	apri, chiudi := `<a id="sale-`+sid+`" href="`+href+`" class="riquadro vendita-riga">`, `</a>`
	s := apri + `<strong>` + codice + `</strong> · ` + data + ` · ` + stato
	if prezzo != "" {
		s += ` <span>· ` + prezzo + `</span>`
	}
	return s + `<br>` + articolo + `<br>👤 ` + acquirente + ` · 🏷 ` + canale + chiudi
}

const moduloFiltriVuoto = `<form id="register-filters" method="get" action="/sales/filtra" class="riquadro storico-filtri vendite-filtri">
<label class="vendite-cerca"><span>Cerca cliente, articolo, matricola o documento</span> <input type="text" id="filters_cerca" name="filters[cerca]" value=""></label>
<label><span>Stato</span> <select id="filters_stato" name="filters[stato]">
<option value="" selected>Tutti gli stati</option>
<option value="draft">Bozza</option>
<option value="issued">Emessa</option>
<option value="returned">Reso</option>
<option value="refunded">Rimborsata</option>
<option value="annulled">Annullata</option>
</select></label>
<label><span>Canale</span> <select id="filters_canale" name="filters[canale]">
<option value="" selected>Tutti i canali</option>
<option value="eBay">eBay</option>
<option value="Vinted">Vinted</option>
<option value="Etsy">Etsy</option>
<option value="Subito">Subito</option>
<option value="Sito">Sito</option>
<option value="Altro">Altro</option>
</select></label>
<label><span>Vendute dal</span> <input type="date" id="filters_data_da" name="filters[data_da]" value=""></label>
<label><span>Vendute al</span> <input type="date" id="filters_data_a" name="filters[data_a]" value=""></label>
<div class="storico-azioni"><button type="submit">Filtra</button></div>
</form>`

// inventario: VEN-01, VEN-02
// Registro vuoto, per titolare e dipendente: titolo «Vendite · Laboratorio», «Registro vendite», il modulo dei filtri con
// le scelte dello standalone, «0 vendite», «Nessuna vendita registrata.», niente pagine; la voce «Vendite» del menu;
// «Nuova bozza» a /sales/nuova (150) e, sotto, la vendita nuova senza «← Indietro» (vendita_bozza_test.go).
func TestRegistroVenditeVuoto(t *testing.T) {
	p := facciaConVendite(t, nil)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/sales", nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", nome, r.codice)
		}
		contiene(t, nome, r.corpo, "<title>Vendite · Laboratorio</title>", "<h1>Registro vendite</h1>", moduloFiltriVuoto,
			`<p id="register-total">0 vendite</p>`, `<div id="sales" class="vendite-elenco">`+"\n</div>",
			`<p id="register-empty">Nessuna vendita registrata.</p>`, `<a href="/sales"`)
		contiene(t, nome, r.corpo, `<a id="new-sale" href="/sales/nuova" class="pulsante-contorno">Nuova bozza</a>`, `<h2>Nuova vendita</h2>`)
		nonContiene(t, nome, r.corpo, `id="register-pages"`, `<a id="sale-`, `id="sale-back"`, `id="sale-detail"`)
	}
}

// inventario: VEN-01
// Le righe: codice o «Bozza», data, stato in italiano, prezzo solo se c'è, articolo, acquirente e canale; le bozze
// davanti, poi anno e numero a scendere; le vendite nel cestino (bozza o emessa) non ci sono e non contano. Ogni riga è
// un link alla sua scheda (149); le righe e «Nuova bozza» (150) portano il registro.
func TestRegistroVenditeRighe(t *testing.T) {
	p := facciaConVendite(t, nil)
	emessa := p.vendita(t, "2026-10-15", "eBay", "Orologio inventato", "Acquirente Uno", "", 2026, 1, 12050, false)
	bozza := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	reso := p.vendita(t, "2026-10-20", "Sito", "Spilla <rara> & bella", "Acquirente Tre", "returned", 2026, 2, nil, false)
	buttata := p.vendita(t, "2026-10-21", "Etsy", "Collana buttata", "Acquirente Cestino", "", 2026, 3, 500, true)
	p.vendita(t, "2026-10-22", "Etsy", "Bozza buttata", "Acquirente Cestino", "", 0, 0, nil, true)
	b := dipendenteDentro(t, p.h)
	r := b.vai("GET", "/sales", nil, nil)
	contiene(t, "righe", r.corpo, `<p id="register-total">3 vendite</p>`, `<div id="sales" class="vendite-elenco">`+"\n"+
		rigaVendita(bozza, "", "Bozza", "2026-11-03", "Bozza", "", "Bracciale inventato", "Acquirente Due", "Vinted")+"\n"+
		rigaVendita(reso, "", "V-2026-0002", "2026-10-20", "Reso", "", "Spilla &lt;rara&gt; &amp; bella", "Acquirente Tre", "Sito")+"\n"+
		rigaVendita(emessa, "", "V-2026-0001", "2026-10-15", "Emessa", "120,50 €", "Orologio inventato", "Acquirente Uno", "eBay")+"\n</div>")
	nonContiene(t, "righe", r.corpo, "Acquirente Cestino", "buttata", "V-2026-0003", `id="sale-`+strconv.FormatInt(buttata, 10)+`"`,
		`id="register-empty"`, `<div id="sale-`)

	p2 := facciaConVendite(t, nil)
	e2 := p2.vendita(t, "2026-10-15", "eBay", "Orologio inventato", "Acquirente Uno", "", 2026, 1, 12050, false)
	b2 := titolareDentro(t, p2.h)
	r = b2.vai("GET", "/sales", nil, nil)
	contiene(t, "titolare", r.corpo, `<a id="new-sale" href="/sales/nuova" class="pulsante-contorno">Nuova bozza</a>`,
		rigaVendita(e2, "/sales/"+strconv.FormatInt(e2, 10), "V-2026-0001", "2026-10-15", "Emessa", "120,50 €", "Orologio inventato", "Acquirente Uno", "eBay"),
		`<p id="register-total">1 vendita</p>`)
	// I link portano i filtri e la pagina (selection/1): «Nuova bozza» e la riga.
	r = b2.vai("GET", "/sales?cerca=+orologio+&canale=eBay&data_a=2026-12-31&stato=", nil, nil)
	contiene(t, "con filtri", r.corpo, `href="/sales/nuova?cerca=orologio&amp;canale=eBay&amp;data_a=2026-12-31"`,
		`href="/sales/`+strconv.FormatInt(e2, 10)+`?cerca=orologio&amp;canale=eBay&amp;data_a=2026-12-31"`)
}

// inventario: VEN-02
// I filtri dall'indirizzo (normalize/1): cerca e stato senza spazi ai bordi, le date illeggibili ignorate, la pagina non
// valida è la 1; il modulo li mostra. «Nessuna vendita per questi filtri.» con un filtro (anche uno stato sconosciuto),
// «Nessuna vendita registrata.» se i filtri letti sono tutti vuoti. «%» e «_» si cercano come scritti.
func TestRegistroVenditeFiltriDallIndirizzo(t *testing.T) {
	p := facciaConVendite(t, nil)
	sconto := p.vendita(t, "2026-03-10", "eBay", "Anello sconto 50%", "Acquirente Uno", "", 2026, 7, nil, false)
	altra := p.vendita(t, "2026-03-20", "Etsy", "Anello liscio", "Acquirente Due", "", 2026, 8, nil, false)
	b := titolareDentro(t, p.h)
	r := b.vai("GET", "/sales?cerca=+anello+&stato=%20issued&canale=eBay&data_da=2026-03-01&data_a=31%2F03%2F2026&p=abc", nil, nil)
	contiene(t, "filtri", r.corpo, `name="filters[cerca]" value="anello"`, `<option value="issued" selected>Emessa</option>`,
		`<option value="eBay" selected>eBay</option>`, `name="filters[data_da]" value="2026-03-01"`, `name="filters[data_a]" value=""`,
		`<p id="register-total">1 vendita</p>`, `id="sale-`+strconv.FormatInt(sconto, 10)+`"`)
	nonContiene(t, "filtri", r.corpo, `id="sale-`+strconv.FormatInt(altra, 10)+`"`, `<option value="" selected>Tutti gli stati</option>`)
	casi := []struct {
		query, vuoto string
		trovate      []int64
	}{
		{"cerca=%25", "", []int64{sconto}},
		{"cerca=_", msgNessunaPerFiltri, nil},
		{"cerca=a_ello", msgNessunaPerFiltri, nil},
		{"cerca=V-2026-0008", "", []int64{altra}},
		{"stato=xyz", msgNessunaPerFiltri, nil},
		{"stato=Emessa", msgNessunaPerFiltri, nil},
		{"canale=Altro", msgNessunaPerFiltri, nil},
		{"data_da=2026-03-11", "", []int64{altra}},
		{"data_a=2026-03-10", "", []int64{sconto}},
		{"data_da=2027-01-01", msgNessunaPerFiltri, nil},
		{"cerca=%20&stato=&data_da=ieri&canale[]=eBay&p=2", "", []int64{altra, sconto}},
	}
	for _, c := range casi {
		r := b.vai("GET", "/sales?"+c.query, nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", c.query, r.codice)
		}
		for _, id := range []int64{sconto, altra} {
			dentro := strings.Contains(r.corpo, `id="sale-`+strconv.FormatInt(id, 10)+`"`)
			atteso := false
			for _, x := range c.trovate {
				atteso = atteso || x == id
			}
			if dentro != atteso {
				t.Errorf("%s: vendita %d nel registro %v, atteso %v", c.query, id, dentro, atteso)
			}
		}
		if c.vuoto != "" {
			contiene(t, c.query, r.corpo, `<p id="register-empty">`+c.vuoto+`</p>`)
		} else if len(c.trovate) == 0 {
			t.Fatalf("%s: caso senza attese", c.query)
		}
	}
	// Con le vendite ma tutti i filtri illeggibili: è il registro intero.
	r = b.vai("GET", "/sales?data_da=ieri&data_a=", nil, nil)
	contiene(t, "date illeggibili", r.corpo, `<p id="register-total">2 vendite</p>`)
	// Senza vendite visibili e senza filtri letti il messaggio è quello del registro vuoto, anche con parametri vuoti.
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = '2026-11-20T09:00:00.000000Z'`)
	r = b.vai("GET", "/sales?cerca=+&stato=&data_da=ieri&p=3", nil, nil)
	contiene(t, "vuoto senza filtri", r.corpo, `<p id="register-empty">Nessuna vendita registrata.</p>`, `<p id="register-total">0 vendite</p>`)
	r = b.vai("GET", "/sales?cerca=anello", nil, nil)
	contiene(t, "vuoto con filtri", r.corpo, `<p id="register-empty">Nessuna vendita per questi filtri.</p>`)
}

// inventario: VEN-01
// 30 righe per pagina, il contatore di tutta la selezione, «‹ Precedente», «Pagina X di Y» e «Successiva ›» con i filtri
// e la pagina solo dalla 2 (la prima è /sales senza «?»); una pagina oltre l'ultima è l'ultima.
func TestRegistroVenditePagine(t *testing.T) {
	p := facciaConVendite(t, nil)
	var prima int64
	for i := int64(1); i <= 31; i++ {
		id := p.vendita(t, "2026-10-15", "eBay", "Anello numero "+strconv.FormatInt(i, 10), "Acquirente Prova", "", 2026, i, nil, false)
		if i == 1 {
			prima = id
		}
	}
	b := dipendenteDentro(t, p.h)
	r := b.vai("GET", "/sales", nil, nil)
	contiene(t, "prima", r.corpo, `<p id="register-total">31 vendite</p>`,
		`<nav id="register-pages" class="storico-pagine"><span id="register-page">Pagina 1 di 2</span> <a id="register-next" href="/sales?p=2" class="pulsante-contorno">Successiva ›</a></nav>`,
		"V-2026-0031", "V-2026-0002")
	nonContiene(t, "prima", r.corpo, `id="register-previous"`, "V-2026-0001<", `?p=1"`)
	for _, q := range []string{"?p=2", "?p=99", "?p=%2B2"} {
		r = b.vai("GET", "/sales"+q, nil, nil)
		contiene(t, q, r.corpo, `<p id="register-total">31 vendite</p>`,
			`<nav id="register-pages" class="storico-pagine"><a id="register-previous" href="/sales" class="pulsante-contorno">‹ Precedente</a> <span id="register-page">Pagina 2 di 2</span></nav>`,
			"V-2026-0001<")
		nonContiene(t, q, r.corpo, `id="register-next"`, "V-2026-0002")
		// La riga porta la sua pagina (selection/1), anche quando la pagina chiesta era oltre l'ultima.
		contiene(t, q, r.corpo, `<a id="sale-`+strconv.FormatInt(prima, 10)+`" href="/sales/`+strconv.FormatInt(prima, 10)+`?p=2" `,
			`<a id="new-sale" href="/sales/nuova?p=2" `)
	}
	for _, q := range []string{"?p=0", "?p=-1", "?p=1.5", "?p=", "?p[]=2"} {
		r = b.vai("GET", "/sales"+q, nil, nil)
		contiene(t, q, r.corpo, `<span id="register-page">Pagina 1 di 2</span>`)
	}
	// html/template scrive il «+» come &#43; (il browser e il banco lo rileggono «+», come Phoenix lo scrive).
	r = b.vai("GET", "/sales?cerca=anello+numero&stato=issued&p=2", nil, nil)
	contiene(t, "con filtri", r.corpo, `<a id="register-previous" href="/sales?cerca=anello&#43;numero&amp;stato=issued" class="pulsante-contorno">‹ Precedente</a>`)
	r = b.vai("GET", "/sales?cerca=anello+numero&stato=issued", nil, nil)
	contiene(t, "con filtri, prima", r.corpo, `<a id="register-next" href="/sales?cerca=anello&#43;numero&amp;stato=issued&amp;p=2" class="pulsante-contorno">Successiva ›</a>`)
	// Una selezione di una pagina sola non ha la barra.
	r = b.vai("GET", "/sales?cerca=V-2026-003", nil, nil)
	contiene(t, "una pagina", r.corpo, `<p id="register-total">2 vendite</p>`)
	nonContiene(t, "una pagina", r.corpo, `id="register-pages"`)
}

// inventario: VEN-02
// Il modulo dei filtri (l'evento filter, SaleIndex.address/1): un 302 all'indirizzo del registro con i soli filtri letti
// e non vuoti, nel loro ordine, senza la pagina; senza la mappa filters il registro senza filtri. Per il dipendente come
// per il titolare.
func TestFiltraVendite(t *testing.T) {
	p := facciaConVendite(t, nil)
	casi := map[string]string{
		"filters%5Bcerca%5D=+x+&filters%5Bstato%5D=&filters%5Bcanale%5D=eBay&filters%5Bdata_da%5D=2026-13-01&filters%5Bdata_a%5D=2026-03-01&p=3": "/sales?cerca=x&canale=eBay&data_a=2026-03-01",
		"filters%5Bdata_a%5D=2026-03-01&filters%5Bstato%5D=issued&filters%5Bcerca%5D=a+b%26c%25":                                                 "/sales?cerca=a+b%26c%25&stato=issued&data_a=2026-03-01",
		"filters%5Bcerca%5D=&filters%5Bstato%5D=&filters%5Bcanale%5D=&filters%5Bdata_da%5D=&filters%5Bdata_a%5D=":                                "/sales",
		"filters%5Bcerca%5D%5B%5D=x&filters%5Bp%5D=4&filters%5Bstato%5D=+xyz":                                                                    "/sales?stato=xyz",
		"filters=x":                         "/sales",
		"":                                  "/sales",
		"cerca=x":                           "/sales",
		"filters%5B%5D=x":                   "/sales",
		"filters%5Bdata_da%5D=+2026-01-05+": "/sales?data_da=2026-01-05",
	}
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		for q, dove := range casi {
			percorso := "/sales/filtra"
			if q != "" {
				percorso += "?" + q
			}
			if r := b.vai("GET", percorso, nil, nil); !redirectA(r, dove) {
				t.Errorf("%s %s: %d %q, atteso %q", nome, q, r.codice, r.location, dove)
			}
		}
	}
}

// inventario: VEN-01, ACC-05
// Chi non è entrato va al login (live_session :authenticated); un guasto del database e la faccia senza vendite sono il
// 500 dello standalone.
func TestRegistroVenditeAccessoEGuasti(t *testing.T) {
	p := facciaConVendite(t, nil)
	anonimo := nuovoBrowser(t, p.h)
	for _, percorso := range []string{"/sales", "/sales/filtra?filters%5Bcerca%5D=x"} {
		if r := anonimo.vai("GET", percorso, nil, nil); !redirectA(r, "/login") {
			t.Errorf("%s senza accesso: %d %q", percorso, r.codice, r.location)
		}
	}
	for nome, v := range map[string]Vendite{"guaste": venditeGuaste{}, "assenti": nil} {
		u := &utentiFinti{attivo: true, ruolo: accounts.Dipendente}
		dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, u)
		dd.Vendite = v
		b := nuovoBrowser(t, mustInterna(t, dd))
		if r := b.entra(emailProva, passwordProva); !redirectA(r, "/") {
			t.Fatalf("%s: accesso %d", nome, r.codice)
		}
		if r := b.vai("GET", "/sales", nil, nil); r.codice != 500 {
			t.Errorf("%s: %d", nome, r.codice)
		}
	}
}
