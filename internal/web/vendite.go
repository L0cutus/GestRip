package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode"

	"github.com/L0cutus/gestrip/internal/audit"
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
//   - ogni riga è un link alla sua scheda (/sales/{id}, slice 149, vendita_scheda.go) con i filtri e la pagina;
//     «Nuova bozza» porta a /sales/nuova con i filtri (slice 150, vendita_bozza.go);
//   - sotto il registro la vendita nuova con il modulo #sale-form (mount: select_sale(new_sale()), slice 150); il
//     dettaglio di :show è della 149 (vendita_scheda.go).

const (
	rottaRegistroVendite = "/sales"
	rottaFiltraVendite   = "/sales/filtra"
	// La rotta della scheda (149) e quella della bozza nuova (150).
	patternSchedaVendita = "GET /sales/{id}"
	patternNuovaVendita  = "GET /sales/nuova"
	msgNessunaVendita    = "Nessuna vendita registrata."
	msgNessunaPerFiltri  = "Nessuna vendita per questi filtri."
)

// Vendite sono le vendite della faccia interna (internal/vendite): il registro e il dettaglio di una vendita (la scheda).
type Vendite interface {
	Registro(ctx context.Context, f vendite.Filtri) (vendite.Registro, error)
	Dettaglio(ctx context.Context, id int64) (vendite.Scheda, error)
	// La bozza (slice 150, vendita_bozza.go).
	CreaBozza(ctx context.Context, m vendite.ModuloBozza, c audit.Contesto) (int64, error)
	ModificaBozza(ctx context.Context, id int64, m vendite.ModuloBozza, c audit.Contesto) error
	EliminaBozza(ctx context.Context, id int64, c audit.Contesto) error
	// Le foto (slice 151, vendita_foto.go).
	FotoAllegata(ctx context.Context, id int64, percorso string, c audit.Contesto) (int64, error)
	RimuoviFoto(ctx context.Context, id int64, posizione string, c audit.Contesto) error
	LeggiFotoPersonale(ctx context.Context, id int64, posizione string, c audit.Contesto) (*vendite.FotoLetta, error)
	// L'emissione (slice 152, vendita_emissione.go).
	Emetti(ctx context.Context, id int64, c audit.Contesto) (vendite.Emissione, error)
	// La correzione (slice 153, vendita_correzione.go).
	Correggi(ctx context.Context, id int64, m vendite.ModuloBozza, c audit.Contesto) (vendite.Emissione, error)
	// La chiusura e la riapertura (slice 154, vendita_chiusura.go).
	Chiudi(ctx context.Context, id int64, stato string, data, motivo *string, c audit.Contesto) error
	Riapri(ctx context.Context, id int64, motivo *string, c audit.Contesto) error
	// La revoca del link di una revisione (slice 155, vendita_revoca.go).
	Revoca(ctx context.Context, vendita, revisione int64, motivo *string, c audit.Contesto) error
	// Il documento di cortesia (slice 157, vendita_documento.go).
	DocumentoCortesia(ctx context.Context, vendita, revisione int64, token string, c audit.Contesto,
		fai func(vendite.RevisioneDocumento) ([]byte, error)) (vendite.Documento, error)
	// La pagina della garanzia del QR, sulla faccia pubblica (slice 161, garanzia_pubblica.go).
	PaginaGaranzia(ctx context.Context, token string, c audit.Contesto) (vendite.PaginaGaranzia, error)
	// La versione aggiornata /w/{token}/current (slice 162, garanzia_pubblica.go).
	VersioneCorrente(ctx context.Context, token string, c audit.Contesto) (vendite.PaginaGaranzia, error)
	// Le foto della pagina e della versione aggiornata (slice 163, garanzia_pubblica.go); ip solo per le finestre (D-122).
	FotoGaranzia(ctx context.Context, token, posizione string, corrente bool, ip string) (*vendite.FotoLetta, error)
	// La pagina dei vecchi QR del Flask /g/{id}?t=&exp= (slice 164, garanzia_flask.go).
	PaginaGaranziaFlask(ctx context.Context, id, firma, scad string, c audit.Contesto) (vendite.PaginaGaranzia, error)
	// Le foto dei vecchi QR /g/{id}/foto/{nome} (slice 165, garanzia_flask.go); ip solo per le finestre (D-122).
	FotoGaranziaFlask(ctx context.Context, id, nome string, c vendite.CredenzialeFotoFlask, ip string) (*vendite.FotoLetta, error)
}

// rigaVenditaVista è una vendita del registro come la disegna la pagina.
type rigaVenditaVista struct {
	ID                                                        int64
	Codice, Data, Stato, Prezzo, Articolo, Acquirente, Canale string
	Href                                                      string // la scheda con il registro (selection/1)
}

type datiVendite struct {
	Indietro               string // «← Indietro» (#sale-back) della scheda, "" sul registro
	NuovaBozza             string // l'indirizzo di «Nuova bozza» (150)
	Cerca, DataDa, DataA   string
	Stati, Canali          []opzione
	Totale                 int64
	Righe                  []rigaVenditaVista
	Vuoto                  string // il messaggio dell'elenco vuoto, "" con righe
	Pagina, Pagine         int64
	Precedente, Successiva string                  // "" senza
	Sezione                string                  // il titolo della sezione sotto il registro: lo stato della vendita o «Nuova vendita»
	Scheda                 *schedaVenditaVista     // la vendita aperta sotto il registro (149), nil per la vendita nuova
	Modulo                 *moduloVenditaVista     // #sale-form: la vendita nuova o una bozza (150), un'emessa per il titolare (153), nil per le altre
	Elimina                string                  // l'azione di «Elimina bozza» (150), "" se non c'è
	Emetti                 string                  // l'azione di «Emetti dati salvati» (152), "" fuori dalla bozza
	LinkEmesso             *linkVenditaVista       // il riquadro «Link mostrato una volta:» (152), nil se non c'è
	Foto                   []fotoVenditaVista      // la griglia #staff-photos (151): nil per la vendita nuova
	CaricaFoto             *caricaFotoVista        // #photo-form (151): solo su una bozza
	Chiusura               *chiusuraVenditaVista   // #close-form (154): solo su un'emessa
	Riapertura             *riaperturaVenditaVista // #reopen-form (154): solo su una chiusa, per il titolare
	PDF                    *pdfVenditaVista        // #sale-pdf-form (157): su una vendita non in bozza
	Cestino                *cestinoVenditaVista    // #trash-sale (158): su una vendita non in bozza, per il titolare
	selezione              []coppiaQuery           // selection/1: i filtri letti alla pagina mostrata
}

// registraVendite mette il registro, il suo modulo dei filtri e la scheda, per tutto il personale.
func (f *facciaWeb) registraVendite(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET "+rottaRegistroVendite, personale, f.registroVendite)
	f.rotta(mux, "GET "+rottaFiltraVendite, personale, f.filtraVendite)
	f.rottaConGuscio(mux, patternSchedaVendita, personale, f.schedaVendita)
	// La bozza (slice 150, vendita_bozza.go): le POST che la ridisegnano dopo un rifiuto hanno il guscio.
	f.rottaConGuscio(mux, patternNuovaVendita, personale, f.nuovaVendita)
	f.rottaConGuscio(mux, "POST "+rottaNuovaVendita, personale, f.creaVendita)
	f.rottaConGuscio(mux, "POST /sales/{id}/modifica", personale, f.modificaVendita)
	f.azioneDelTitolare(mux, "POST /sales/{id}/elimina", msgSoloTitolare, tornaAllaVendita, f.eliminaVendita)
	// Le foto (slice 151, vendita_foto.go).
	f.registraFotoVendite(mux)
	// L'emissione (slice 152, vendita_emissione.go).
	f.rotta(mux, "POST /sales/{id}/emetti", personale, f.emettiVendita)
	// La correzione (slice 153, vendita_correzione.go): solo il titolare; ridisegna la scheda dopo un rifiuto.
	f.azioneDelTitolareConGuscio(mux, rottaCorrezioneVendita, msgSoloTitolare, tornaAllaVendita, f.correggiVendita)
	// La chiusura (personale: rimborso e annullamento li ferma il gestore) e la riapertura (solo il titolare), slice 154,
	// vendita_chiusura.go: ridisegnano la scheda dopo un rifiuto.
	f.rottaConGuscio(mux, rottaChiusuraVendita, personale, f.chiudiVendita)
	f.azioneDelTitolareConGuscio(mux, rottaRiaperturaVendita, msgSoloTitolare, tornaAllaVendita, f.riapriVendita)
	// La revoca del link di una revisione (slice 155, vendita_revoca.go): solo il titolare; ridisegna la scheda dopo un rifiuto.
	f.azioneDelTitolareConGuscio(mux, rottaRevocaVendita, msgSoloTitolare, tornaAllaVendita, f.revocaVendita)
	// Il documento di cortesia (slice 157, vendita_documento.go): sono byte, niente guscio; per tutto il personale.
	f.rotta(mux, rottaDocumentoVendita, personale, f.documentoVendita)
	// Il cestino (slice 158, vendita_cestino.go): solo il titolare; il dipendente torna alla scheda.
	f.azioneDelTitolare(mux, rottaCestinoVendita, msgSoloTitolare, tornaAllaVendita, f.cestinaVendita)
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

// filtriDellIndirizzo sono i filtri del registro letti dall'indirizzo della richiesta (normalize/1).
func filtriDellIndirizzo(r *http.Request) vendite.Filtri {
	q := r.URL.RawQuery
	return filtriVendite(func(nome string) (string, bool) { return testoPlug(q, nome) })
}

// registroVendite è GET /sales (handle_params :index e render/1 di SalesLive, la parte del registro).
func (f *facciaWeb) registroVendite(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("registro delle vendite senza le vendite")
		Errore(w, r)
		return
	}
	d, err := f.datiRegistroVendite(r.Context(), filtriDellIndirizzo(r))
	if err != nil {
		f.letturaNonRiuscita(r, "registro delle vendite non letto", "tipo", err)
		Errore(w, r)
		return
	}
	// Sotto il registro la vendita nuova (mount: select_sale(new_sale())), con il suo modulo (slice 150).
	f.conModuloNuovo(&d, nil, nil, true)
	f.mostraCon(w, r, "vendite", http.StatusOK, "", d)
}

// datiRegistroVendite è refresh/1 di SalesLive: il registro con i filtri dati, come lo disegna la pagina.
func (f *facciaWeb) datiRegistroVendite(ctx context.Context, filtri vendite.Filtri) (datiVendite, error) {
	reg, err := f.vendite.Registro(ctx, filtri)
	if err != nil {
		return datiVendite{}, err
	}
	fl := reg.Filtri
	d := datiVendite{Cerca: fl.Cerca, DataDa: fl.DataDa, DataA: fl.DataA, Totale: reg.Totale, Pagina: fl.Pagina, Pagine: reg.Pagine}
	// Ogni link che lascia il registro porta il registro con sé (selection/1): i filtri, alla sua pagina.
	selezione := parametriRegistro(fl, fl.Pagina)
	d.selezione = selezione
	d.NuovaBozza = conQuery(rottaNuovaVendita, selezione)
	d.Stati = append(d.Stati, opzione{Valore: "", Etichetta: "Tutti gli stati", Scelta: fl.Stato == ""})
	for _, s := range vendite.Stati() {
		d.Stati = append(d.Stati, opzione{Valore: s, Etichetta: vendite.EtichettaStato(s), Scelta: fl.Stato == s})
	}
	d.Canali = append(d.Canali, opzione{Valore: "", Etichetta: "Tutti i canali", Scelta: fl.Canale == ""})
	for _, c := range vendite.Canali() {
		d.Canali = append(d.Canali, opzione{Valore: c, Etichetta: c, Scelta: fl.Canale == c})
	}
	for _, x := range reg.Righe {
		v := rigaVenditaVista{ID: x.ID, Codice: x.Codice(), Data: x.DataVendita, Stato: vendite.EtichettaStato(x.Stato), Prezzo: x.Prezzo(),
			Articolo: x.Descrizione, Acquirente: x.Acquirente, Canale: x.Canale,
			Href: conQuery(rottaRegistroVendite+"/"+strconv.FormatInt(x.ID, 10), selezione)}
		if v.Codice == "" {
			v.Codice = "Bozza"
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
	return d, nil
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
