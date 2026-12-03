package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Il registro delle vendite in sola lettura (slice 148, VEN-01, VEN-02), come SalesLive :index e SaleIndex dello
// standalone a go-baseline, senza LiveView:
//   - GET /sales (titolare e dipendente, live_session :authenticated): «Registro vendite», il modulo dei filtri
//     #register-filters (cerca, stato, canale, «Vendute dal», «Vendute al»), il contatore «N vendita/vendite», una riga
//     per vendita (codice o «Bozza», data, stato, prezzo, articolo, 👤 acquirente, 🏷 canale), «Nessuna vendita
//     registrata.» o «Nessuna vendita per questi filtri.» e le pagine «‹ Precedente», «Pagina X di Y», «Successiva ›»
//     con i filtri nell'indirizzo (SaleIndex.query/2: cerca, stato, canale, data_da, data_a, p; vuoti tolti, la pagina
//     solo dalla 2). La voce «Vendite» del menu compare da sola con la rotta (vociMenu);
//   - GET /sales/filtra: il modulo dei filtri (l'evento filter, push_patch a SaleIndex.address/1). Senza LiveView il
//     modulo è un GET che va qui, e qui un 302 porta all'indirizzo del registro con i soli filtri letti e non vuoti,
//     dalla prima pagina, così l'indirizzo è quello dello standalone. Un modulo senza la mappa filters[…] torna al
//     registro senza filtri (lo standalone ignora l'evento);
//   - i link di ogni riga (/sales/{id} con i filtri) e «Nuova bozza» (/sales/nuova con i filtri) si disegnano solo
//     quando le loro rotte ci sono (slice 149 e 150), come le voci del menu: mai un link verso un 404;
//   - il riquadro della vendita sotto il registro (la bozza vuota di :index, il dettaglio di :show) arriva con la 149 e
//     la 150: qui il registro è in sola lettura.

const (
	rottaRegistroVendite = "/sales"
	rottaFiltraVendite   = "/sales/filtra"
	// Le rotte della scheda (149) e della bozza nuova (150): i loro link compaiono quando le rotte ci sono.
	patternSchedaVendita = "GET /sales/{id}"
	patternNuovaVendita  = "GET /sales/nuova"
	msgNessunaVendita    = "Nessuna vendita registrata."
	msgNessunaPerFiltri  = "Nessuna vendita per questi filtri."
)

// Vendite sono le vendite della faccia interna (internal/vendite): per ora il registro.
type Vendite interface {
	Registro(ctx context.Context, f vendite.Filtri) (vendite.Registro, error)
}

// rigaVenditaVista è una vendita del registro come la disegna la pagina.
type rigaVenditaVista struct {
	ID                                                        int64
	Codice, Data, Stato, Prezzo, Articolo, Acquirente, Canale string
	Href                                                      string // "" senza la scheda (149)
}

type datiVendite struct {
	NuovaBozza             string // l'indirizzo di «Nuova bozza», "" senza la rotta (150)
	Cerca, DataDa, DataA   string
	Stati, Canali          []opzione
	Totale                 int64
	Righe                  []rigaVenditaVista
	Vuoto                  string // il messaggio dell'elenco vuoto, "" con righe
	Pagina, Pagine         int64
	Precedente, Successiva string // "" senza
}

// registraVendite mette il registro e il suo modulo dei filtri, per tutto il personale.
func (f *facciaWeb) registraVendite(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET "+rottaRegistroVendite, personale, f.registroVendite)
	f.rotta(mux, "GET "+rottaFiltraVendite, personale, f.filtraVendite)
}

// testoPulito è clean_string/1 di SaleIndex: un testo senza spazi ai bordi; "" se non è un testo.
func testoPulito(v string, testo bool) string {
	if !testo {
		return ""
	}
	return strings.TrimFunc(v, unicode.IsSpace)
}

// dataFiltro è date/1 di SaleIndex: Date.from_iso8601/1 dopo String.trim/1; "" se non è una data o non è un testo.
func dataFiltro(v string, testo bool) string {
	d, _ := buste.DataISO(testoPulito(v, testo))
	return d
}

// filtriVendite è normalize/1 di SaleIndex sul valore dei parametri dato da valore(nome) (false se manca o non è un
// testo): cerca, stato e canale ripuliti, le date ISO, la pagina con Id.positive/1 (altrimenti 1).
func filtriVendite(valore func(nome string) (string, bool)) vendite.Filtri {
	f := vendite.Filtri{Cerca: testoPulito(valore("cerca")), Stato: testoPulito(valore("stato")),
		Canale: testoPulito(valore("canale")), DataDa: dataFiltro(valore("data_da")), DataA: dataFiltro(valore("data_a")), Pagina: 1}
	if v, ok := valore("p"); ok {
		if p, ok := idPositivo(v); ok {
			f.Pagina = p
		}
	}
	return f
}

// parametriRegistro è SaleIndex.query/2: i filtri nel loro ordine, i vuoti tolti, la pagina solo dalla 2.
func parametriRegistro(f vendite.Filtri, pagina int64) []coppiaQuery {
	var q []coppiaQuery
	for _, x := range []coppiaQuery{{"cerca", f.Cerca}, {"stato", f.Stato}, {"canale", f.Canale}, {"data_da", f.DataDa}, {"data_a", f.DataA}} {
		if x.Valore != "" {
			q = append(q, x)
		}
	}
	if pagina > 1 {
		q = append(q, coppiaQuery{"p", strconv.FormatInt(pagina, 10)})
	}
	return q
}

// conQuery è l'indirizzo percorso con i parametri q, senza «?» quando non ce ne sono (~p"…?#{[]}").
func conQuery(percorso string, q []coppiaQuery) string {
	if len(q) == 0 {
		return percorso
	}
	return percorso + "?" + codificaQuery(q)
}

// registroVendite è GET /sales (handle_params :index e render/1 di SalesLive, la parte del registro).
func (f *facciaWeb) registroVendite(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("registro delle vendite senza le vendite")
		Errore(w, r)
		return
	}
	q := r.URL.RawQuery
	reg, err := f.vendite.Registro(r.Context(), filtriVendite(func(nome string) (string, bool) { return testoPlug(q, nome) }))
	if err != nil {
		f.registro.Error("registro delle vendite non letto")
		Errore(w, r)
		return
	}
	fl := reg.Filtri
	d := datiVendite{Cerca: fl.Cerca, DataDa: fl.DataDa, DataA: fl.DataA, Totale: reg.Totale, Pagina: fl.Pagina, Pagine: reg.Pagine}
	// Ogni link che lascia il registro porta il registro con sé (selection/1): i filtri, alla sua pagina.
	selezione := parametriRegistro(fl, fl.Pagina)
	if f.haRotta(patternNuovaVendita) {
		d.NuovaBozza = conQuery(rottaRegistroVendite+"/nuova", selezione)
	}
	d.Stati = append(d.Stati, opzione{Valore: "", Etichetta: "Tutti gli stati", Scelta: fl.Stato == ""})
	for _, s := range vendite.Stati() {
		d.Stati = append(d.Stati, opzione{Valore: s, Etichetta: vendite.EtichettaStato(s), Scelta: fl.Stato == s})
	}
	d.Canali = append(d.Canali, opzione{Valore: "", Etichetta: "Tutti i canali", Scelta: fl.Canale == ""})
	for _, c := range vendite.Canali() {
		d.Canali = append(d.Canali, opzione{Valore: c, Etichetta: c, Scelta: fl.Canale == c})
	}
	scheda := f.haRotta(patternSchedaVendita)
	for _, x := range reg.Righe {
		v := rigaVenditaVista{ID: x.ID, Codice: x.Codice(), Data: x.DataVendita, Stato: vendite.EtichettaStato(x.Stato), Prezzo: x.Prezzo(),
			Articolo: x.Descrizione, Acquirente: x.Acquirente, Canale: x.Canale}
		if v.Codice == "" {
			v.Codice = "Bozza"
		}
		if scheda {
			v.Href = conQuery(rottaRegistroVendite+"/"+strconv.FormatInt(x.ID, 10), selezione)
		}
		d.Righe = append(d.Righe, v)
	}
	if reg.Totale == 0 {
		d.Vuoto = msgNessunaVendita
		if fl.Attivi() {
			d.Vuoto = msgNessunaPerFiltri
		}
	}
	if fl.Pagina > 1 {
		d.Precedente = conQuery(rottaRegistroVendite, parametriRegistro(fl, fl.Pagina-1))
	}
	if fl.Pagina < reg.Pagine {
		d.Successiva = conQuery(rottaRegistroVendite, parametriRegistro(fl, fl.Pagina+1))
	}
	f.mostraCon(w, r, "vendite", http.StatusOK, "", d)
}

// filtraVendite è GET /sales/filtra (l'evento filter): 302 a SaleIndex.address/1 dei campi filters[…], cioè i filtri
// letti come li legge il registro, senza i vuoti e dalla prima pagina. Senza la mappa filters il registro senza filtri.
func (f *facciaWeb) filtraVendite(w http.ResponseWriter, r *http.Request) {
	m, ok := parametroPlug(r.URL.RawQuery, "filters")
	if !ok || m.tipo != valoreMappa {
		f.vaiA(w, r, rottaRegistroVendite)
		return
	}
	fl := filtriVendite(func(nome string) (string, bool) {
		v, ok := m.mappa[nome]
		if !ok {
			return "", false
		}
		return v.testo()
	})
	// address/1 non porta la pagina: un filtro nuovo riparte dalla prima.
	f.vaiA(w, r, conQuery(rottaRegistroVendite, parametriRegistro(fl, 1)))
}
