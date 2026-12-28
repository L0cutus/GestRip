package web

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La bozza di una vendita (slice 150, VEN-04…VEN-07), come gli eventi new, save (bozza nuova e bozza salvata) e delete di
// SalesLive dello standalone a go-baseline, senza LiveView:
//   - il modulo #sale-form («Salva bozza») sta sotto il registro: vuoto su /sales e su /sales/nuova (titolo «Nuova
//     vendita», new_sale/0: la data di oggi in negozio e 24 mesi di garanzia; su /sales/nuova in più «← Indietro»), con i
//     valori salvati sulla scheda di una bozza. Una vendita chiusa non ha il modulo; un'emessa lo ha solo per il titolare,
//     per la correzione (slice 153, vendita_correzione.go);
//   - GET /sales/nuova (personale): la pagina della bozza nuova, con i filtri del registro nell'indirizzo;
//   - POST /sales/nuova (personale) è save con una vendita nuova (create_draft/2), POST /sales/{id}/modifica (personale)
//     save con una bozza (update_draft/3): riuscito, 302 alla scheda con i filtri e «Vendita salvata.»; rifiutato, la
//     pagina ridisegnata (200) con l'errore sotto ogni campo arrivato e i valori del changeset, senza messaggio in alto.
//     L'azione del modulo porta i filtri del registro nell'indirizzo, come l'index_params del socket;
//   - la modifica di una vendita che non è più una bozza: il dipendente ha «Operazione riservata al titolare.» (owner_denied:
//     lo standalone manda il save di un'emessa alla correzione, solo del titolare); il titolare torna alla scheda senza
//     messaggio (update_draft rifiuta con un changeset senza azione, che il modulo non mostra): la correzione ha la sua
//     rotta, POST /sales/{id}/correggi (slice 153, D-150, vendita_correzione.go), e il modulo di un'emessa porta lì. Una vendita che non c'è o nel cestino: il registro con «Operazione non consentita.» (finish/2);
//   - POST /sales/{id}/elimina (solo il titolare, azioneDelTitolare: il dipendente torna alla scheda con «Operazione
//     riservata al titolare.») è delete: «Elimina bozza» con la conferma «Eliminare questa bozza?», solo sulle bozze e solo
//     per il titolare. Riuscito, il registro con i filtri, senza messaggio (select_sale(new_sale())); altrimenti
//     «Eliminazione non consentita.» (sulla scheda, o sul registro se la vendita non c'è più);
//   - un modulo senza la mappa sale (nello standalone l'evento non trova la sua clausola e la pagina si ricollega) torna
//     alla pagina senza messaggio; un guasto del database ridisegna con «Operazione non consentita.» e i valori scritti.
// Le regole dei campi e le righe d'audit sono di vendite.CreaBozza, ModificaBozza ed EliminaBozza.

const (
	rottaNuovaVendita        = "/sales/nuova"
	msgVenditaSalvata        = "Vendita salvata."
	msgOperazioneNonConsent  = "Operazione non consentita."
	msgEliminazioneNonConsen = "Eliminazione non consentita."
	titoloNuovaVendita       = "Nuova vendita"
)

// moduloVenditaVista è il modulo #sale-form: l'azione (con i filtri del registro), i valori per campo e gli errori sotto i
// campi. DalRegistro segna il modulo di /sales (il campo nascosto da_registro): ridisegnato dopo un rifiuto resta senza
// «← Indietro», come lo standalone, che resta su /sales.
type moduloVenditaVista struct {
	Azione      string
	Valori      map[string]string
	Errori      map[string][]string
	Canali      []opzione
	DalRegistro bool
	// Correzione segna il modulo di una vendita emessa (slice 153): senza le note interne, con «Emetti correzione» e la
	// conferma «Emettere una nuova revisione immutabile?» al posto di «Salva bozza».
	Correzione bool
	Pulsante   string
	Conferma   string
}

// campoDalRegistro è il campo nascosto del modulo di /sales.
const campoDalRegistro = "da_registro"

// reCampoVendita è un nome del modulo sale[<campo>] con, dopo, niente (un testo) o altre parentesi (una lista o una mappa).
var reCampoVendita = regexp.MustCompile(`^sale\[([^\[\]]+)\](.*)$`)

// moduloDellaVendita legge sale[<campo>] (l'ultimo valore, come Plug); il secondo valore dice se il modulo è la mappa sale.
// Le due caselle di più righe (articolo e note interne) sono di LiveView nello standalone: «\n» (decisione 069c).
func moduloDellaVendita(r *http.Request) (vendite.ModuloBozza, bool) {
	campi, mappa := moduloAMappa(r, "sale", reCampoVendita)
	if v, c := campi["sale_on"]; c && v == nil {
		campi["sale_on"] = dataInPezzi(r, "sale[sale_on]")
	}
	for _, k := range []string{"item_description", "internal_notes"} {
		if v := campi[k]; v != nil {
			a := aCapoUnix(*v)
			campi[k] = &a
		}
	}
	return vendite.ModuloBozza(campi), mappa
}

// dataInPezzi è la data arrivata come mappa <base>[year|month|day] (sale[sale_on], closure[closed_on]: cast_date/1 di Ecto
// su una mappa, con vendite.DataDaiPezzi): nil, cioè «Valore non valido.», se una parte non è un testo (anche una lista
// <base>[], che non ha le tre parti).
func dataInPezzi(r *http.Request, base string) *string {
	var p [3]*string
	for i, nome := range []string{"year", "month", "day"} {
		// Una parte annidata (sale[sale_on][year][]) lascia mancare la parte come testo: nil.
		if v, ok := ultimo(r, base+"["+nome+"]"); ok {
			p[i] = &v
		}
	}
	return vendite.DataDaiPezzi(p[0], p[1], p[2])
}

// vistaModuloVendita è il modulo con l'azione, i valori e gli errori dati.
func vistaModuloVendita(azione string, valori map[string]string, errori map[string][]string) *moduloVenditaVista {
	m := &moduloVenditaVista{Azione: azione, Valori: valori, Errori: errori, Pulsante: pulsanteBozza}
	for _, c := range vendite.Canali() {
		m.Canali = append(m.Canali, opzione{Valore: c, Etichetta: c, Scelta: valori["channel"] == c})
	}
	return m
}

// azioneNuovaVendita è l'azione del modulo di una vendita nuova, con il registro.
func azioneNuovaVendita(sel []coppiaQuery) string { return conQuery(rottaNuovaVendita, sel) }

// indirizzoVendita è /sales/{id}<resto> con il registro.
func indirizzoVendita(id int64, resto string, sel []coppiaQuery) string {
	return conQuery(rottaRegistroVendite+"/"+strconv.FormatInt(id, 10)+resto, sel)
}

// selezioneDi è il registro che la richiesta porta nell'indirizzo (i filtri letti, con la pagina com'è scritta).
func selezioneDi(r *http.Request) []coppiaQuery {
	f := filtriDellIndirizzo(r)
	return parametriRegistro(f, f.Pagina)
}

// conModuloNuovo mette sotto il registro la sezione della vendita nuova con i valori e gli errori dati (nil: new_sale/0).
// dalRegistro dice se il modulo è quello di /sales.
func (f *facciaWeb) conModuloNuovo(d *datiVendite, valori map[string]string, errori map[string][]string, dalRegistro bool) {
	if valori == nil {
		valori = vendite.ValoriNuovaBozza(clock.Oggi(f.orologio).String())
	}
	d.Sezione = titoloNuovaVendita
	d.Modulo = vistaModuloVendita(azioneNuovaVendita(d.selezione), valori, errori)
	d.Modulo.DalRegistro = dalRegistro
}

// mostraNuovaVendita disegna /sales/nuova: «← Indietro», il registro e il modulo vuoto (o con i valori e gli errori dati);
// il modulo di /sales ridisegnato dopo un rifiuto o un guasto senza la barra.
func (f *facciaWeb) mostraNuovaVendita(w http.ResponseWriter, r *http.Request, errore string, valori map[string]string, errori map[string][]string) {
	if f.vendite == nil {
		f.registro.Error("bozza nuova senza le vendite")
		Errore(w, r)
		return
	}
	d, err := f.datiRegistroVendite(r.Context(), filtriDellIndirizzo(r))
	if err != nil {
		f.letturaNonRiuscita(r, "registro delle vendite non letto", "tipo", err)
		Errore(w, r)
		return
	}
	// Il modulo di /sales ridisegnato resta senza la barra, come lo standalone che resta su /sales.
	dalRegistro := r.PostForm.Get(campoDalRegistro) == "1" // vuoto per una GET
	if !dalRegistro {
		d.Indietro = conQuery(rottaRegistroVendite, d.selezione)
	}
	f.conModuloNuovo(&d, valori, errori, dalRegistro)
	f.mostraCon(w, r, "vendite", http.StatusOK, errore, d)
}

// nuovaVendita è GET /sales/nuova (handle_params :new).
func (f *facciaWeb) nuovaVendita(w http.ResponseWriter, r *http.Request) {
	f.mostraNuovaVendita(w, r, "", nil, nil)
}

// scritti sono i valori scritti nel modulo, per ridisegnarlo dopo un guasto (un campo che non è un testo resta vuoto).
func scritti(m vendite.ModuloBozza, base map[string]string) map[string]string {
	v := map[string]string{}
	for k, x := range base {
		v[k] = x
	}
	for k, x := range m {
		if _, c := v[k]; c && x != nil {
			v[k] = *x
		}
	}
	return v
}

// creaVendita è save con una vendita nuova.
func (f *facciaWeb) creaVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("bozza nuova senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	m, mappa := moduloDellaVendita(r)
	if !mappa {
		f.vaiA(w, r, azioneNuovaVendita(sel))
		return
	}
	id, err := f.vendite.CreaBozza(r.Context(), m, contestoDi(r))
	var rif *vendite.BozzaRifiutata
	switch {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgVenditaSalvata, true
		f.vaiA(w, r, indirizzoVendita(id, "", sel))
	case errors.As(err, &rif):
		f.mostraNuovaVendita(w, r, "", rif.Valori, rif.Errori)
	default:
		// Mai i valori scritti nel registro.
		f.registro.Error("bozza della vendita non creata", "errore", err.Error())
		f.mostraNuovaVendita(w, r, msgOperazioneNonConsent, scritti(m, vendite.ValoriNuovaBozza(clock.Oggi(f.orologio).String())), nil)
	}
}

// modificaVendita è save con una bozza salvata.
func (f *facciaWeb) modificaVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("bozza della vendita senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	registro := conQuery(rottaRegistroVendite, sel)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, registro, msgOperazioneNonConsent)
		return
	}
	scheda := indirizzoVendita(id, "", sel)
	m, mappa := moduloDellaVendita(r)
	if !mappa {
		f.vaiA(w, r, scheda)
		return
	}
	err := f.vendite.ModificaBozza(r.Context(), id, m, contestoDi(r))
	var rif *vendite.BozzaRifiutata
	switch {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgVenditaSalvata, true
		f.vaiA(w, r, scheda)
	case errors.As(err, &rif):
		f.mostraVenditaConModulo(w, r, id, "", rif.Valori, rif.Errori)
	case errors.Is(err, vendite.ErrNonInBozza) && !titolareDi(r):
		f.vaiAConErrore(w, r, scheda, msgSoloTitolare)
	case errors.Is(err, vendite.ErrNonInBozza):
		f.vaiA(w, r, scheda)
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.vaiAConErrore(w, r, registro, msgOperazioneNonConsent)
	default:
		f.registro.Error("bozza della vendita non salvata", "errore", err.Error())
		f.mostraVenditaConModulo(w, r, id, msgOperazioneNonConsent, nil, nil)
	}
}

// mostraVenditaConModulo ridisegna la scheda della bozza id (letta di nuovo: il riquadro mostra il salvato) con i valori e
// gli errori dati nel modulo (nil: i valori salvati) e il messaggio errore in alto.
func (f *facciaWeb) mostraVenditaConModulo(w http.ResponseWriter, r *http.Request, id int64, errore string, valori map[string]string, errori map[string][]string) {
	s, err := f.vendite.Dettaglio(r.Context(), id)
	if errors.Is(err, vendite.ErrVenditaNonTrovata) {
		f.vaiAConErrore(w, r, conQuery(rottaRegistroVendite, selezioneDi(r)), msgOperazioneNonConsent)
		return
	}
	if err != nil {
		f.letturaNonRiuscita(r, "vendita non letta", "tipo", err)
		Errore(w, r)
		return
	}
	f.mostraScheda(w, r, s, errore, valori, errori)
}

// eliminaVendita è delete (solo il titolare: il dipendente lo ferma azioneDelTitolare).
func (f *facciaWeb) eliminaVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("eliminazione della bozza senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	registro := conQuery(rottaRegistroVendite, sel)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, registro, msgEliminazioneNonConsen)
		return
	}
	switch err := f.vendite.EliminaBozza(r.Context(), id, contestoDi(r)); {
	case err == nil:
		f.vaiA(w, r, registro)
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.vaiAConErrore(w, r, registro, msgEliminazioneNonConsen)
	default:
		if !errors.Is(err, vendite.ErrNonInBozza) {
			f.registro.Error("bozza della vendita non eliminata", "errore", err.Error())
		}
		f.vaiAConErrore(w, r, indirizzoVendita(id, "", sel), msgEliminazioneNonConsen)
	}
}

// tornaAllaVendita è dove torna il dipendente fermato su «Elimina bozza»: la scheda con il registro (il registro, se l'id
// non è un intero positivo).
func tornaAllaVendita(r *http.Request) string {
	sel := selezioneDi(r)
	if id, ok := idPositivo(r.PathValue("id")); ok {
		return indirizzoVendita(id, "", sel)
	}
	return conQuery(rottaRegistroVendite, sel)
}
