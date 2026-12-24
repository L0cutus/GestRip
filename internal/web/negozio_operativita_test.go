package web

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/db"
)

// La sezione «Operatività» della pagina «Impostazioni del negozio» (negozio.go, slice 169, ADM-03), come l'evento
// save_operator di ShopLive dello standalone (go-baseline) e Settings.Operator, senza LiveView:
//   - POST /settings/shop/operativita con operator[due_days], operator[show_ready], operator[show_delivered] e
//     operator[gallery_size];
//   - riuscito, ritorno alla pagina (302, push_navigate) con «Impostazioni di operatività salvate.» (D-164: gli accenti);
//     un modulo senza la mappa operator è «Richiesta non riconosciuta: nessuna impostazione salvata.»; un guasto del
//     database «Impostazioni non salvate: riprova.» con i valori riletti.
// Solo il titolare. Dati inventati.

const rottaOperativita = "/settings/shop/operativita"

// moduloOperativitaWeb è il modulo dell'operatività con i campi dati (gli altri non arrivano).
func moduloOperativitaWeb(b *browser, kv ...string) url.Values {
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set("operator["+kv[i]+"]", kv[i+1])
	}
	return v
}

// chiaviOperativita dà le quattro chiavi come sono salvate: «12|1|0|M», «∅» per una riga che non c'è.
func chiaviOperativita(t *testing.T, d *db.DB) string {
	t.Helper()
	var out []string
	for _, k := range []string{"scadenza_giorni", "home_mostra_pronte", "home_mostra_consegnate", "galleria_dim"} {
		var v string
		if err := d.Lettura.QueryRow(`SELECT valore FROM impostazioni WHERE chiave = ?`, k).Scan(&v); err != nil {
			v = "∅"
		}
		out = append(out, v)
	}
	return strings.Join(out, "|")
}

func righeAuditOperativita(t *testing.T, d *db.DB) int {
	t.Helper()
	return contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'settings.operator_updated'`)
}

const (
	campoGiorniOp = `<label for="operator_due_days"><span class="label">Giorni della finestra «in scadenza»</span>` + "\n" +
		`<input type="number" id="operator_due_days" name="operator[due_days]" value="%s" min="1"></label>`
	campoPronteOp      = `<input type="hidden" name="operator[show_ready]" value="false"><label class="gs-spunta"><input type="checkbox" id="operator_show_ready" name="operator[show_ready]" value="true"%s><span>Mostra in home le buste pronte</span></label>`
	campoConsegnateOp  = `<input type="hidden" name="operator[show_delivered]" value="false"><label class="gs-spunta"><input type="checkbox" id="operator_show_delivered" name="operator[show_delivered]" value="true"%s><span>Mostra in home le buste consegnate</span></label>`
	campoGalleriaOpPre = `<label for="operator_gallery_size"><span class="label">Dimensione delle foto nella galleria</span>` + "\n" +
		`<select id="operator_gallery_size" name="operator[gallery_size]">`
)

// campiOperativita sono i campi come la pagina li disegna con quei valori.
func campiOperativita(giorni string, pronte, consegnate bool, galleria string) []string {
	spunta := func(b bool) string {
		if b {
			return " checked"
		}
		return ""
	}
	opzioni := ""
	for _, o := range [][2]string{{"S", "Piccole"}, {"M", "Medie"}, {"L", "Grandi"}} {
		sel := ""
		if o[0] == galleria {
			sel = " selected"
		}
		opzioni += `<option value="` + o[0] + `"` + sel + `>` + o[1] + `</option>`
	}
	return []string{strings.Replace(campoGiorniOp, "%s", giorni, 1), strings.Replace(campoPronteOp, "%s", spunta(pronte), 1),
		strings.Replace(campoConsegnateOp, "%s", spunta(consegnate), 1), campoGalleriaOpPre + opzioni + `</select></label>`}
}

// inventario: ADM-03
// La pagina del titolare ha, fra il profilo e la stima (l'ordine di ShopLive), la sezione «Operatività» con i testi dello
// standalone con gli accenti (D-164: «Operatività», «non è attivo», «Salva operatività»), il modulo #operator-form (POST
// con il token, un solo invio) con i giorni (min 1, senza massimo, come lo standalone), i due interruttori (il nascosto
// «false» come core_components) e la grandezza delle foto. Senza niente di salvato: 7, tutte e due accese, «Medie».
func TestPaginaNegozioOperativita(t *testing.T) {
	h, _ := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	r := b.vai("GET", rottaNegozio, nil, nil)
	if r.codice != 200 {
		t.Fatalf("pagina %d", r.codice)
	}
	contiene(t, "sezione", r.corpo, `<section id="shop-operator" class="negozio-sezione">`+"\n"+`<h2>Operatività</h2>`,
		`<p class="blocco-piccolo">I due interruttori tolgono le righe dalla home soltanto quando non è attivo nessun filtro. I contatori restano sempre completi, e seguire una card li riporta in lista.</p>`,
		`<form id="operator-form" action="/settings/shop/operativita" method="post" data-invio-unico>`+"\n"+`<input name="_csrf_token" type="hidden" value="`+b.token+`">`,
		`<button type="submit">Salva operatività</button>`)
	contiene(t, "campi", r.corpo, campiOperativita("7", true, true, "M")...)
	if i, j, k := strings.Index(r.corpo, `id="shop-form"`), strings.Index(r.corpo, `id="operator-form"`), strings.Index(r.corpo, `id="shop-estimate"`); !(0 < i && i < j && j < k) {
		t.Errorf("ordine: profilo %d, operatività %d, stima %d", i, j, k)
	}
	nonContiene(t, "pagina", r.corpo, "Operativita", "non e' attivo", "max=\"365\"", "flash-errore", "flash-info")
}

// inventario: ADM-03
// Salvare: ritorno alla pagina (302) con «Impostazioni di operatività salvate.» una volta sola (D-164), la pagina con i
// valori salvati, le quattro chiavi nella tabella, una riga «settings.operator_updated» con l'attore e i nomi delle chiavi
// cambiate (mai i valori); profilo e stima non toccati. La home legge subito la soglia nuova.
func TestSalvaOperativitaNegozio(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	r := b.vai("POST", rottaOperativita, moduloOperativitaWeb(b, "due_days", "12", "show_ready", "true", "show_delivered", "false", "gallery_size", "L"), nil)
	if !redirectA(r, rottaNegozio) {
		t.Fatalf("atteso il ritorno alla pagina, avuto %d %q", r.codice, r.location)
	}
	r = b.vai("GET", rottaNegozio, nil, nil)
	contiene(t, "dopo", r.corpo, `<div role="status" class="flash flash-info">Impostazioni di operatività salvate.</div>`)
	contiene(t, "campi", r.corpo, campiOperativita("12", true, false, "L")...)
	if r2 := b.vai("GET", rottaNegozio, nil, nil); strings.Contains(r2.corpo, "Impostazioni di operatività salvate") {
		t.Error("il messaggio resta alla pagina dopo")
	}
	if got := chiaviOperativita(t, d); got != "12|1|0|L" {
		t.Fatalf("chiavi %s", got)
	}
	var risorsa, id, esito, dati, attore string
	if err := d.Lettura.QueryRow(`SELECT risorsa, id_risorsa, esito, dati, attore FROM eventi_audit WHERE azione = 'settings.operator_updated'`).
		Scan(&risorsa, &id, &esito, &dati, &attore); err != nil {
		t.Fatalf("audit: %v", err)
	}
	if risorsa != "settings" || id != "operator" || esito != "ok" || attore != "titolare@esempio.it" ||
		dati != `{"changed":["scadenza_giorni","home_mostra_pronte","home_mostra_consegnate","galleria_dim"]}` {
		t.Errorf("audit %s|%s|%s|%s|%s", risorsa, id, esito, dati, attore)
	}
	if contaRighe(t, d, `SELECT count(*) FROM profilo_negozio`)+contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione IN ('shop_profile.updated', 'settings.estimate_updated')`) != 0 {
		t.Fatal("l'operatività ha scritto il profilo o la stima")
	}
	if chiaviStima(t, d) != "∅|∅|∅" {
		t.Fatal("l'operatività ha scritto la stima")
	}
	// Il nascosto «false» e poi la casella: vale l'ultimo valore (Plug).
	f := moduloOperativitaWeb(b, "due_days", "12", "show_delivered", "false", "gallery_size", "L")
	f["operator[show_ready]"] = []string{"false", "true"}
	if !redirectA(b.vai("POST", rottaOperativita, f, nil), rottaNegozio) || chiaviOperativita(t, d) != "12|1|0|L" {
		t.Fatalf("nascosto e casella: %s", chiaviOperativita(t, d))
	}
	f["operator[show_ready]"] = []string{"false"}
	if !redirectA(b.vai("POST", rottaOperativita, f, nil), rottaNegozio) || chiaviOperativita(t, d) != "12|0|0|L" {
		t.Fatalf("spenta: %s", chiaviOperativita(t, d))
	}
}

// inventario: ADM-03
// I valori limite non si rifiutano: 0 diventa 1, 366 diventa 365, «7abc» vale 7, una casella che manca del tutto (né
// nascosto né casella) è spenta, «X» per la galleria vale «Medie»; la pagina mostra quello che è stato tenuto, non quello
// che si è scritto, con il messaggio di riuscita. Una galleria o dei giorni scritti come lista valgono come mancanti.
func TestOperativitaNegozioValoriLimite(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	for _, c := range []struct {
		nome       string
		kv         []string
		salvate    string
		giorni     string
		pronte     bool
		consegnate bool
		galleria   string
	}{
		{"zero", []string{"due_days", "0", "show_ready", "true", "show_delivered", "true", "gallery_size", "S"}, "1|1|1|S", "1", true, true, "S"},
		{"oltre", []string{"due_days", "366", "show_ready", "true", "show_delivered", "true", "gallery_size", "S"}, "365|1|1|S", "365", true, true, "S"},
		{"7abc", []string{"due_days", "7abc", "show_ready", "true", "show_delivered", "true", "gallery_size", "S"}, "7|1|1|S", "7", true, true, "S"},
		{"casella mancante", []string{"due_days", "20", "show_ready", "true", "gallery_size", "L"}, "20|1|0|L", "20", true, false, "L"},
		{"galleria X", []string{"due_days", "20", "show_ready", "true", "show_delivered", "true", "gallery_size", "X"}, "20|1|1|M", "20", true, true, "M"},
	} {
		r := b.vai("POST", rottaOperativita, moduloOperativitaWeb(b, c.kv...), nil)
		if !redirectA(r, rottaNegozio) {
			t.Errorf("%s: %d %q", c.nome, r.codice, r.location)
			continue
		}
		if got := chiaviOperativita(t, d); got != c.salvate {
			t.Errorf("%s: salvate %s, attese %s", c.nome, got, c.salvate)
		}
		p := b.vai("GET", rottaNegozio, nil, nil).corpo
		contiene(t, c.nome, p, "Impostazioni di operatività salvate.")
		contiene(t, c.nome, p, campiOperativita(c.giorni, c.pronte, c.consegnate, c.galleria)...)
	}
	f := moduloOperativitaWeb(b, "show_ready", "true", "show_delivered", "true")
	f.Set("operator[due_days][]", "30")
	f.Set("operator[gallery_size][x]", "L")
	b.vai("POST", rottaOperativita, f, nil)
	if got := chiaviOperativita(t, d); got != "7|1|1|M" {
		t.Errorf("campi come lista o mappa: %s", got)
	}
	if righeAuditOperativita(t, d) != 6 {
		t.Errorf("righe d'audit %d", righeAuditOperativita(t, d))
	}
}

// inventario: ADM-03
// Un modulo senza la mappa operator (un invio forgiato) non salva niente e dice «Richiesta non riconosciuta: nessuna
// impostazione salvata.» (pagina ridisegnata, 200); senza token il modulo non passa (403). Il modulo dell'operatività
// mandato al profilo o alla stima non salva l'operatività.
func TestOperativitaNegozioModuliForgiati(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	for nome, f := range map[string]url.Values{
		"vuoto":         {"_csrf_token": {b.token}},
		"altro":         {"_csrf_token": {b.token}, "sciocchezze": {"1"}},
		"testo":         {"_csrf_token": {b.token}, "operator": {"x"}},
		"lista":         {"_csrf_token": {b.token}, "operator[]": {"x"}},
		"della stima":   {"_csrf_token": {b.token}, "estimate[enabled]": {"true"}},
		"prefisso":      {"_csrf_token": {b.token}, "xoperator[due_days]": {"3"}, "operator_x[due_days]": {"3"}},
		"lista e mappa": {"_csrf_token": {b.token}, "operator[due_days]": {"3"}, "operator[]": {"x"}},
	} {
		r := b.vai("POST", rottaOperativita, f, nil)
		if r.codice != 200 {
			t.Errorf("%s: %d %q", nome, r.codice, r.location)
			continue
		}
		contiene(t, nome, r.corpo, `<div role="alert" class="flash flash-errore">Richiesta non riconosciuta: nessuna impostazione salvata.</div>`, `id="operator-form"`)
	}
	if chiaviOperativita(t, d) != "∅|∅|∅|∅" || righeAuditOperativita(t, d) != 0 {
		t.Fatal("un invio forgiato ha scritto")
	}
	for _, rotta := range []string{rottaNegozio, rottaStima} {
		contiene(t, rotta, b.vai("POST", rotta, moduloOperativitaWeb(b, "due_days", "3"), nil).corpo, "Richiesta non riconosciuta: nessuna impostazione salvata.")
	}
	if chiaviOperativita(t, d) != "∅|∅|∅|∅" {
		t.Fatal("il profilo o la stima hanno scritto l'operatività")
	}
	senza := moduloOperativitaWeb(b, "due_days", "3")
	senza.Del("_csrf_token")
	if r := b.vai("POST", rottaOperativita, senza, nil); r.codice != http.StatusForbidden || chiaviOperativita(t, d) != "∅|∅|∅|∅" {
		t.Fatalf("POST senza token: %d", r.codice)
	}
}

// inventario: ADM-03
// Solo il titolare: il dipendente che forza un salvataggio va alla home e non scrive niente; chi non è entrato non salva.
func TestOperativitaNegozioSoloTitolare(t *testing.T) {
	h, d := facciaConBuste(t, nil)
	dip := dipendenteDentro(t, h)
	dip.vai("GET", "/", nil, nil)
	if r := dip.vai("POST", rottaOperativita, moduloOperativitaWeb(dip, "due_days", "3", "show_ready", "false"), nil); !redirectA(r, "/") {
		t.Errorf("POST del dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "home", dip.vai("GET", "/", nil, nil).corpo, `Operazione riservata al titolare.`)
	if chiaviOperativita(t, d) != "∅|∅|∅|∅" || righeAuditOperativita(t, d) != 0 {
		t.Fatal("il dipendente ha scritto l'operatività")
	}
	anon := nuovoBrowser(t, h)
	if r := anon.vai("POST", rottaOperativita, url.Values{"operator[due_days]": {"3"}}, nil); r.codice == http.StatusOK || chiaviOperativita(t, d) != "∅|∅|∅|∅" {
		t.Errorf("senza accesso: %d", r.codice)
	}
}

// operativitaGuasta avvolge le buste di una prova: la lettura o la scrittura delle impostazioni della home falliscono come
// un database guasto.
type operativitaGuasta struct {
	Buste
	lettura, scrittura bool
}

func (p operativitaGuasta) LeggiImpostazioniHome(ctx context.Context) (buste.ImpostazioniHome, error) {
	if p.lettura {
		return buste.ImpostazioniHome{}, errors.New("guasto della lettura")
	}
	return p.Buste.LeggiImpostazioniHome(ctx)
}

func (p operativitaGuasta) SalvaOperativita(ctx context.Context, m buste.ModuloOperativita, c audit.Contesto) error {
	if p.scrittura {
		return errors.New("guasto della scrittura")
	}
	return p.Buste.SalvaOperativita(ctx, m, c)
}

// inventario: ADM-03
// Un guasto del database: se le impostazioni non si leggono la pagina è quella d'errore (500) con la riga nel registro; se
// non si scrivono, la pagina dice «Impostazioni non salvate: riprova.» con i valori salvati (riletti, non quelli scritti:
// come assign_operator(Operator.read())) e una riga nel registro, senza i valori.
func TestOperativitaNegozioGuasto(t *testing.T) {
	var reg bytes.Buffer
	h, _ := facciaConBusteCon(t, &reg, func(b Buste) Buste { return operativitaGuasta{Buste: b, lettura: true} })
	b := titolareDentro(t, h)
	if r := b.vai("GET", rottaNegozio, nil, nil); r.codice != 500 {
		t.Errorf("lettura guasta: %d", r.codice)
	}
	contiene(t, "registro", reg.String(), "impostazioni di operatività non lette")
	reg.Reset()
	h, d := facciaConBusteCon(t, &reg, func(b Buste) Buste { return operativitaGuasta{Buste: b, scrittura: true} })
	b = titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	r := b.vai("POST", rottaOperativita, moduloOperativitaWeb(b, "due_days", "61", "show_ready", "false", "show_delivered", "false", "gallery_size", "L"), nil)
	if r.codice != 200 {
		t.Fatalf("scrittura guasta: %d", r.codice)
	}
	contiene(t, "scrittura", r.corpo, `<div role="alert" class="flash flash-errore">Impostazioni non salvate: riprova.</div>`)
	contiene(t, "valori salvati", r.corpo, campiOperativita("7", true, true, "M")...)
	registro := senzaIdRichiesta(reg.String()) // l'id a caso può contenere «61» (voce 23)
	contiene(t, "registro", registro, `level=ERROR msg="impostazioni di operatività non salvate" errore="guasto della scrittura"`+"\n")
	nonContiene(t, "registro", registro, "61", "due_days", "operator[")
	if chiaviOperativita(t, d) != "∅|∅|∅|∅" || righeAuditOperativita(t, d) != 0 {
		t.Fatal("il guasto ha scritto")
	}
}

// inventario: ADM-03, RIP-H-08
// Quello che si salva è quello che la home legge: con le consegnate spente una busta consegnata sparisce dalla lista senza
// filtri e torna riaccendendole.
func TestOperativitaNegozioSullaHome(t *testing.T) {
	h, d, o := facciaConBusteE(t, nil, indirizzoPubblicoProva)
	c := bustaHome(t, d, o, "2/26", "Q", `stato = 'consegnata', data_consegna = '2026-10-31'`)
	l := bustaHome(t, d, o, "3/26", "Q", ``)
	b := titolareDentro(t, h)
	lista := func() string { return strings.Join(ordineRiquadri(b.vai("GET", "/", nil, nil).corpo), ",") }
	entrambe := strconv.FormatInt(l, 10) + "," + strconv.FormatInt(c, 10)
	if got := lista(); got != entrambe {
		t.Fatalf("accese: %s", got)
	}
	b.vai("GET", rottaNegozio, nil, nil)
	if !redirectA(b.vai("POST", rottaOperativita, moduloOperativitaWeb(b, "due_days", "7", "show_ready", "true", "show_delivered", "false", "gallery_size", "M"), nil), rottaNegozio) {
		t.Fatal("salvataggio")
	}
	if got := lista(); got != strconv.FormatInt(l, 10) {
		t.Errorf("consegnate spente: %s", got)
	}
	b.vai("POST", rottaOperativita, moduloOperativitaWeb(b, "due_days", "7", "show_ready", "true", "show_delivered", "true", "gallery_size", "M"), nil)
	if got := lista(); got != entrambe {
		t.Errorf("riaccese: %s", got)
	}
}
