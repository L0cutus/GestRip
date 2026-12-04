package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La correzione dalla scheda (slice 153, VEN-14), come l'evento save di SalesLive su una vendita emessa (revise_sale/3),
// finish/2 e il modulo #sale-form dello standalone a go-baseline, senza LiveView. Tutti i dati sono inventati.

// emessaDalDominio emette la bozza id con le vendite vere sul database di p (senza la pagina: anche senza indirizzo
// pubblico) e dà l'emissione.
func (p provaEmissione) emessaDalDominio(t *testing.T, id int64) vendite.Emissione {
	t.Helper()
	e, err := vendite.Nuove(p.d, p.o).Emetti(context.Background(), id, audit.Contesto{Attore: "titolare@esempio.it"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// correggiDalla manda il modulo della correzione della vendita id con la query data.
func correggiDalla(b *browser, id int64, query string, kv ...string) risposta {
	b.t.Helper()
	return b.vai("POST", "/sales/"+sid(id)+"/correggi"+query, moduloVendita(b, kv...), nil)
}

// pulsanteCorreggi è il pulsante del modulo della correzione, byte per byte.
const pulsanteCorreggi = `<button type="submit" class="vendita-campo-largo" data-confirm="Emettere una nuova revisione immutabile?">Emetti correzione</button>
</form>`

// inventario: VEN-14
// Il modulo: sulla scheda di una vendita emessa, solo per il titolare, #sale-form verso /correggi con i filtri, i valori
// salvati della vendita (il prezzo come lo scrive il modulo), senza le note interne, con «Emetti correzione» e la conferma
// dello standalone; niente foto da caricare, niente «Emetti dati salvati» né «Elimina bozza». Il dipendente non ha il
// modulo; una vendita chiusa non lo ha per nessuno; la bozza tiene «Salva bozza» senza conferma.
func TestCorrezioneModulo(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	id := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, 15050, false)
	if _, err := p.d.Scrittura.Exec(`UPDATE vendite SET note_interne = 'Nota inventata', acquirente_citta = 'Città Inventata' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	p.emessaDalDominio(t, id)
	chiusa := p.vendita(t, "2026-10-16", "eBay", "Spilla inventata", "Acquirente Tre", "refunded", 2026, 9, nil, false)
	bozza := p.vendita(t, "2026-11-04", "Vinted", "Collana inventata", "Acquirente Quattro", "", 0, 0, nil, false)
	tit := titolareDentro(t, p.h)
	r := tit.vai("GET", "/sales/"+sid(id)+"?cerca=bracciale", nil, nil)
	contiene(t, "titolare", r.corpo, `<form id="sale-form" action="/sales/`+sid(id)+`/correggi?cerca=bracciale" method="post" class="vendita-modulo" data-invio-unico>`,
		`<input type="date" id="sale_sale_on" name="sale[sale_on]" value="2026-11-03" required>`,
		`<option value="Vinted" selected>Vinted</option>`, "Bracciale inventato</textarea>",
		`name="sale[price_euros]" value="150,50"`, `name="sale[buyer_city]" value="Città Inventata"`,
		`<input type="text" id="sale_buyer_fiscal_id" name="sale[buyer_fiscal_id]" value=""></label>
</div>
`+pulsanteCorreggi, "Note interne: Nota inventata")
	nonContiene(t, "titolare", r.corpo, `sale[internal_notes]`, `id="photo-form"`, `id="issue-sale"`, `id="delete-draft"`, "Salva bozza")
	nonContiene(t, "dipendente", dipendenteDentro(t, p.h).vai("GET", "/sales/"+sid(id), nil, nil).corpo, `id="sale-form"`, "Emetti correzione", "/correggi")
	nonContiene(t, "chiusa", tit.vai("GET", "/sales/"+sid(chiusa), nil, nil).corpo, `id="sale-form"`, "Emetti correzione", "/correggi")
	g := tit.vai("GET", "/sales/"+sid(bozza), nil, nil)
	contiene(t, "bozza", g.corpo, `<button type="submit" class="vendita-campo-largo">Salva bozza</button>`, `sale[internal_notes]`)
	nonContiene(t, "bozza", g.corpo, "Emetti correzione", "nuova revisione immutabile")
}

// inventario: VEN-14, VEN-13
// La correzione riuscita: 302 alla scheda con i filtri e l'esito; la prima GET mostra «Documento emesso. Conserva subito
// il link pubblico.», il riquadro con il link della revisione NUOVA (un token diverso dal primo, la cui impronta è sulla
// revisione 2), l'articolo corretto, le revisioni 1 e 2, lo stesso codice; senza cache. Ricaricata, niente link. Il token
// non esce (registro, audit, indirizzo, cookie). sale.revised con il titolare. Le note interne restano.
func TestCorreggiVendita(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	id := p.vendita(t, "2025-06-30", "Etsy", "Anello inventato", "Acquirente Uno", "", 0, 0, 15000, false)
	if _, err := p.d.Scrittura.Exec(`UPDATE vendite SET note_interne = 'Nota inventata' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	primo := reLinkEmesso.FindStringSubmatch(b.vai("GET", emettiDalla(b, id, "").location, nil, nil).corpo)
	if primo == nil {
		t.Fatal("emissione senza link")
	}
	p.o.Sposta(time.Hour)
	b.vai("GET", "/sales/"+sid(id)+"?stato=issued", nil, nil)
	r := correggiDalla(b, id, "?stato=issued", "sale_on", "2025-06-30", "channel", "Etsy", "item_description", "Anello corretto",
		"buyer_display_name", "Acquirente Uno", "price_euros", "150,00", "warranty_months", "24", "internal_notes", "forgiate")
	prefisso := "/sales/" + sid(id) + "?stato=issued&esito="
	if r.codice != 302 || !strings.HasPrefix(r.location, prefisso) || len(r.location) != len(prefisso)+22 {
		t.Fatalf("%d %q", r.codice, r.location)
	}
	g := b.vai("GET", r.location, nil, nil)
	contiene(t, "corretta", g.corpo, `<div role="status" class="flash flash-info">Documento emesso. Conserva subito il link pubblico.</div>`,
		"<h2>Emessa</h2>\n", `<p id="sale-detail-code" class="vendita-codice">V-2025-0001</p>`, `<p id="sale-detail-item">Anello corretto</p>`,
		"Revisione 1 · 2025-06-30 · Anello inventato", "Revisione 2 · 2025-06-30 · Anello corretto", "Note interne: Nota inventata",
		pulsanteCorreggi)
	if c := g.h.Get("Cache-Control"); c != "no-store" {
		t.Errorf("Cache-Control %q", c)
	}
	m := reLinkEmesso.FindStringSubmatch(g.corpo)
	if m == nil || m[1] != m[2] || !strings.HasPrefix(m[1], pubblicoVendite+"/w/") || m[1] == primo[1] {
		t.Fatal("riquadro del link assente, sbagliato o con il token della revisione 1")
	}
	token := strings.TrimPrefix(m[1], pubblicoVendite+"/w/")
	h := sha256.Sum256([]byte(token))
	if p.conta(t, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ? AND numero_revisione = 2 AND hash_token_pubblico = ?`, id, h[:]) != 1 {
		t.Error("l'impronta della revisione 2 non è quella del token mostrato")
	}
	if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.revised' AND id_risorsa = ? AND attore = 'titolare@esempio.it' AND
		dati = '{"document":"V-2025-0001","revision":2}'`, sid(id)) != 1 {
		t.Error("audit")
	}
	if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND note_interne = 'Nota inventata' AND descrizione = 'Anello corretto'`, id) != 1 {
		t.Error("vendita")
	}
	if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE instr(dati, ?) > 0`, token) != 0 || strings.Contains(p.reg.String(), token) ||
		strings.Contains(r.location, token) {
		t.Error("il token è uscito")
	}
	for _, c := range b.c.Jar.Cookies(mustURL(t, b.srv.URL)) {
		if strings.Contains(c.Value, token) {
			t.Errorf("il token nel cookie %s", c.Name)
		}
	}
	if g2 := b.vai("GET", r.location, nil, nil); strings.Contains(g2.corpo, token) || strings.Contains(g2.corpo, "issued-public-link") {
		t.Error("il link resta dopo la ricarica")
	}
}

// inventario: VEN-14
// Dati non validi: la scheda ridisegnata (200) con l'errore sotto il campo e il valore scritto, il modulo della correzione
// ancora lì; nessuna revisione nuova, nessuna riga d'audit, la vendita com'era. La data fuori dall'anno del documento ha
// «Deve restare nell'anno del documento.».
func TestCorreggiDatiNonValidi(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	id := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	p.emessaDalDominio(t, id)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	for nome, c := range map[string]struct{ campo, valore, errore string }{
		"anno":     {"sale_on", "2027-01-02", "Deve restare nell&#39;anno del documento."},
		"mesi":     {"warranty_months", "121", "Al massimo 120."},
		"articolo": {"item_description", " ", "Campo obbligatorio."},
		"prezzo":   {"price_euros", "9O", "Prezzo non valido: scrivi l&#39;importo in euro, per esempio 150 oppure 150,50."},
	} {
		r := correggiDalla(b, id, "?cerca=x", c.campo, c.valore)
		if r.codice != 200 {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, r.corpo, `<p class="field-error">`+c.errore+`</p>`, `action="/sales/`+sid(id)+`/correggi?cerca=x"`, pulsanteCorreggi)
		nonContiene(t, nome, r.corpo, "flash-errore", "issued-public-link")
	}
	contiene(t, "valore", correggiDalla(b, id, "", "sale_on", "2027-01-02").corpo, `name="sale[sale_on]" value="2027-01-02"`)
	if p.conta(t, `SELECT count(*) FROM revisioni_vendite`) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.revised'`) != 0 ||
		p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND descrizione = 'Bracciale inventato' AND data_vendita = '2026-11-03'`, id) != 1 {
		t.Fatal("un rifiuto ha scritto")
	}
}

// inventario: VEN-14
// Solo il titolare: il dipendente (anche con il modulo forgiato) torna alla scheda con «Operazione riservata al titolare.»
// e niente cambia; senza token il 403.
func TestCorreggiSoloTitolare(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	id := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	p.emessaDalDominio(t, id)
	b := dipendenteDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	r := correggiDalla(b, id, "?cerca=x", "item_description", "Forgiato")
	if !redirectA(r, "/sales/"+sid(id)+"?cerca=x") {
		t.Fatalf("%d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione riservata al titolare.</div>`)
	if r := titolareDentro(t, p.h).vai("POST", "/sales/"+sid(id)+"/correggi", moduloVendita(&browser{}, "item_description", "x"), nil); r.codice != 403 {
		t.Errorf("senza token: %d", r.codice)
	}
	if p.conta(t, `SELECT count(*) FROM revisioni_vendite`) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.revised'`) != 0 {
		t.Fatal("il rifiuto ha scritto")
	}
}

// inventario: VEN-14
// I rifiuti prima di scrivere: senza indirizzo_pubblico (D-145 estesa) «Correzione non salvata: manca … .» (dopo lo
// stato: una bozza o una chiusa forgiate tornano alla scheda senza messaggio), senza profilo
// «Configura prima il profilo negozio.», tutti e due sulla scheda ridisegnata con i valori scritti nel modulo; una vendita
// chiusa o una bozza tornano alla scheda senza messaggio; una che non c'è, nel cestino o un id illeggibile il registro con
// «Operazione non consentita.»; un modulo senza la mappa sale torna alla scheda. Niente scritto, niente nel registro
// dell'applicazione.
func TestCorreggiRifiuti(t *testing.T) {
	senza := facciaEmissione(t, "")
	senza.profilo(t)
	id := senza.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	senza.emessaDalDominio(t, id)
	b := titolareDentro(t, senza.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	r := correggiDalla(b, id, "?cerca=x", "item_description", "Scritto a mano")
	if r.codice != 200 {
		t.Fatalf("senza indirizzo: %d %q", r.codice, r.location)
	}
	contiene(t, "senza indirizzo", r.corpo, `<div role="alert" class="flash flash-errore">Correzione non salvata: manca «indirizzo_pubblico = https://host[:porta]» in `+
		configProva+`, poi riavvia gestrip serve con «`, "Scritto a mano</textarea>", pulsanteCorreggi)
	// L'avviso della revoca sulla revisione corrente (slice 155) nomina «/w/…/current»: non è un link.
	nonContiene(t, "senza indirizzo", strings.ReplaceAll(r.corpo, "(/w/…/current)", ""), "issued-public-link", "/w/")
	// Lo stato viene prima della D-145: una bozza o una chiusa forgiate tornano alla scheda senza messaggio, una che non c'è
	// al registro.
	bozzaSenza := senza.vendita(t, "2026-11-04", "Vinted", "Collana inventata", "Acquirente Quattro", "", 0, 0, nil, false)
	chiusaSenza := senza.vendita(t, "2026-10-16", "eBay", "Spilla inventata", "Acquirente Tre", "refunded", 2026, 9, nil, false)
	for nome, x := range map[string]int64{"bozza": bozzaSenza, "chiusa": chiusaSenza} {
		r = correggiDalla(b, x, "?cerca=x", "item_description", "Scritto a mano")
		if !redirectA(r, "/sales/"+sid(x)+"?cerca=x") {
			t.Fatalf("senza indirizzo, %s: %d %q", nome, r.codice, r.location)
		}
		nonContiene(t, "senza indirizzo, "+nome, b.vai("GET", r.location, nil, nil).corpo, "flash-errore", "flash-info")
	}
	if r = correggiDalla(b, 999, "?cerca=x", "item_description", "x"); !redirectA(r, "/sales?cerca=x") {
		t.Fatalf("senza indirizzo, assente: %d %q", r.codice, r.location)
	}
	if senza.conta(t, `SELECT count(*) FROM revisioni_vendite`) != 1 || senza.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.revised'`) != 0 {
		t.Fatal("senza indirizzo ha scritto")
	}

	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	emessa := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	p.emessaDalDominio(t, emessa)
	chiusa := p.vendita(t, "2026-10-16", "eBay", "Spilla inventata", "Acquirente Tre", "refunded", 2026, 9, nil, false)
	bozza := p.vendita(t, "2026-11-04", "Vinted", "Collana inventata", "Acquirente Quattro", "", 0, 0, nil, false)
	cestino := p.vendita(t, "2026-10-20", "eBay", "Collana buttata", "Acquirente Cestino", "", 2026, 10, nil, true)
	if _, err := p.d.Scrittura.Exec(`DELETE FROM profilo_negozio`); err != nil {
		t.Fatal(err)
	}
	b = titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(emessa), nil, nil)
	r = correggiDalla(b, emessa, "?cerca=x", "item_description", "Scritto a mano")
	if r.codice != 200 {
		t.Fatalf("senza profilo: %d %q", r.codice, r.location)
	}
	contiene(t, "senza profilo", r.corpo, `<div role="alert" class="flash flash-errore">Configura prima il profilo negozio.</div>`,
		"Scritto a mano</textarea>", pulsanteCorreggi)
	for nome, x := range map[string]int64{"chiusa": chiusa, "bozza": bozza} {
		r = correggiDalla(b, x, "?cerca=x", "item_description", "Scritto a mano")
		if !redirectA(r, "/sales/"+sid(x)+"?cerca=x") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		nonContiene(t, nome, b.vai("GET", r.location, nil, nil).corpo, "flash-errore", "flash-info")
	}
	for _, x := range []string{sid(cestino), "999", "0", "abc", "-1"} {
		r = b.vai("POST", "/sales/"+x+"/correggi?cerca=x", moduloVendita(b, "item_description", "x"), nil)
		if !redirectA(r, "/sales?cerca=x") {
			t.Fatalf("%s: %d %q", x, r.codice, r.location)
		}
		contiene(t, x, b.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`)
	}
	if r = b.vai("POST", "/sales/"+sid(emessa)+"/correggi?cerca=x", moduloVendita(b), nil); !redirectA(r, "/sales/"+sid(emessa)+"?cerca=x") {
		t.Errorf("senza la mappa sale: %d %q", r.codice, r.location)
	}
	if p.conta(t, `SELECT count(*) FROM revisioni_vendite`) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.revised'`) != 0 {
		t.Fatal("un rifiuto ha scritto")
	}
	if strings.Contains(p.reg.String(), "level=ERROR") || strings.Contains(senza.reg.String(), "level=ERROR") {
		t.Errorf("registro: %q %q", p.reg.String(), senza.reg.String())
	}
}

// venditeCorrezioneGuasta hanno una vendita emessa e rispondono alla correzione con l'errore dato.
type venditeCorrezioneGuasta struct {
	venditeFinte
	err error
}

func (v venditeCorrezioneGuasta) Dettaglio(_ context.Context, id int64) (vendite.Scheda, error) {
	a, n := int64(2026), int64(1)
	return vendite.Scheda{Riga: vendite.Riga{ID: id, Anno: &a, Numero: &n, DataVendita: "2026-11-03", Canale: "Etsy",
		Descrizione: "Anello inventato", Acquirente: "Acquirente Prova", Stato: vendite.StatoEmessa}, MesiGaranzia: 24}, nil
}

func (v venditeCorrezioneGuasta) Correggi(context.Context, int64, vendite.ModuloBozza, audit.Contesto) (vendite.Emissione, error) {
	return vendite.Emissione{}, v.err
}

// inventario: VEN-14
// Un guasto (database, catena, dati della revisione): la scheda ridisegnata con «Operazione non consentita.», i valori
// scritti e una riga nel registro dell'applicazione con la causa; una vendita emessa senza revisione sigillata torna alla
// scheda senza messaggio, con una riga nel registro. Senza le vendite la pagina d'errore.
func TestCorreggiGuasti(t *testing.T) {
	p := facciaConVendite(t, nil)
	for nome, c := range map[string]struct {
		err    error
		codice int
		riga   string
	}{"database": {errors.New("database guasto"), 200, "correzione della vendita non riuscita"},
		"catena":          {vendite.ErrCatenaNonValida, 200, "correzione della vendita non riuscita"},
		"revisione":       {vendite.ErrRevisioneNonValida, 200, "correzione della vendita non riuscita"},
		"senza revisione": {vendite.ErrSenzaRevisioneCorrente, 302, "vendita emessa senza revisione sigillata"},
	} {
		reg := &bytes.Buffer{}
		o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), accounts.NuoviUtenti(p.d, o))
		dd.Orologio, dd.Limiti, dd.Vendite, dd.IndirizzoPubblico = o, ratelimit.Nuovo(o), venditeCorrezioneGuasta{err: c.err}, pubblicoVendite
		h, _, e := costruisciInterna(dd, nil)
		if e != nil {
			t.Fatal(e)
		}
		b := titolareDentro(t, h)
		b.vai("GET", "/sales", nil, nil)
		r := correggiDalla(b, 7, "?cerca=x", "item_description", "Scritto a mano")
		if r.codice != c.codice {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		if c.codice == 200 {
			contiene(t, nome, r.corpo, `<div role="alert" class="flash flash-errore">Operazione non consentita.</div>`, "Scritto a mano</textarea>")
		} else if !redirectA(r, "/sales/7?cerca=x") {
			t.Errorf("%s: %q", nome, r.location)
		}
		if !strings.Contains(reg.String(), c.riga) || c.codice == 200 && !strings.Contains(reg.String(), c.err.Error()) {
			t.Errorf("%s: registro %q", nome, reg.String())
		}
	}
	senza := facciaConAltreVendite(t, p, nil)
	b := titolareDentro(t, senza)
	b.vai("GET", "/", nil, nil)
	if r := correggiDalla(b, 7, ""); r.codice != 500 {
		t.Errorf("senza vendite: %d", r.codice)
	}
}
