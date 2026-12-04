package web

import (
	"errors"
	"net/http"

	"github.com/L0cutus/gestrip/internal/vendite"
)

// L'emissione di una bozza (slice 152, VEN-11, VEN-12, VEN-13), come l'evento issue, finish/2 e il riquadro
// #issued-public-link di SalesLive dello standalone a go-baseline, senza LiveView:
//   - sulla scheda di una bozza, per tutto il personale, «Emetti dati salvati» (#issue-sale) con la conferma «Emettere i
//     dati salvati? Non saranno modificabili.», prima di «Elimina bozza» del titolare; emette i dati **salvati**, non
//     quelli scritti nel modulo e non ancora salvati (il pulsante è un modulo a parte, come phx-click="issue");
//   - POST /sales/{id}/emetti (personale) è issue: vendite.Emetti. Riuscito, 302 alla scheda con i filtri del registro e
//     un identificativo monouso (?esito=…): la prima GET di quella scheda, nella stessa sessione, mostra «Documento
//     emesso. Conserva subito il link pubblico.» e il riquadro «Link mostrato una volta:» con <indirizzo pubblico>/w/<token>
//     (scelta tecnica 1 del piano T4.12: il token resta solo in memoria per durataEsito, legato a utente e accesso, e si
//     consuma alla prima visualizzazione; ricaricare la pagina lo fa sparire come nello standalone, e «indietro» non
//     riemette). Mai nel database, nel registro, nell'audit, in un cookie o nell'indirizzo (l'identificativo è casuale e
//     non porta niente);
//   - senza indirizzo_pubblico (D-145, come «Genera nuovo link» delle buste, D-46) l'emissione si rifiuta prima di toccare
//     qualunque cosa, dopo l'id: la scheda con «Documento non emesso: manca … .» (comeConfigurare), nessun numero
//     consumato, la bozza com'era (il token non si conserva: emettere senza poterlo mostrare lo perderebbe per sempre);
//   - senza profilo del negozio «Configura prima il profilo negozio.» sulla scheda, niente scritto, il numero non si
//     consuma; una vendita che non c'è o nel cestino il registro con «Operazione non consentita.» (finish/2, come la 150);
//     una vendita non più in bozza o un guasto la scheda con «Operazione non consentita.» (nel registro
//     dell'applicazione solo i guasti, mai il token).

const (
	msgDocumentoEmesso       = "Documento emesso. Conserva subito il link pubblico."
	msgConfiguraProfilo      = "Configura prima il profilo negozio."
	parametroEsitoEmissione  = "esito"
	percorsoPubblicoGaranzia = "/w/"
)

// linkVenditaVista è il riquadro del link mostrato una volta.
type linkVenditaVista struct {
	URL   string
	Token string // il token del link, per il modulo del PDF (slice 157): solo in memoria e nella pagina di questa GET
}

// linkVendita è <indirizzo_pubblico>/w/<token> (l'emissione senza indirizzo_pubblico si rifiuta prima, D-145).
func (f *facciaWeb) linkVendita(token string) linkMostrato {
	return linkMostrato{URL: f.pubblico + percorsoPubblicoGaranzia + token, Token: token}
}

// emettiVendita è POST /sales/{id}/emetti (l'evento issue).
func (f *facciaWeb) emettiVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("emissione senza le vendite")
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
	// D-145: senza indirizzo_pubblico niente si tocca (D-46 delle buste).
	if f.pubblico == "" {
		f.vaiAConErrore(w, r, scheda, "Documento non emesso: "+f.comeConfigurare()+".")
		return
	}
	e, err := f.vendite.Emetti(r.Context(), id, contestoDi(r))
	switch {
	case err == nil:
		// Il messaggio viaggia con il link, come il flash e public_token nello stesso render dello standalone.
		st := statoDi(r)
		esito := f.linkVendite.metti(st.dati.Utente, st.dati.Nonce, esitoBusta{Busta: id, Link: f.linkVendita(e.Token),
			Messaggio: msgDocumentoEmesso})
		f.vaiA(w, r, indirizzoVendita(id, "", append(sel, coppiaQuery{parametroEsitoEmissione, esito})))
	case errors.Is(err, vendite.ErrSenzaProfilo):
		f.vaiAConErrore(w, r, scheda, msgConfiguraProfilo)
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.vaiAConErrore(w, r, registro, msgOperazioneNonConsent)
	case errors.Is(err, vendite.ErrNonInBozza):
		f.vaiAConErrore(w, r, scheda, msgOperazioneNonConsent)
	default:
		// L'errore non porta mai il token: nel database c'è solo l'impronta, e l'errore viene dal database.
		f.registro.Error("vendita non emessa", "errore", err.Error())
		f.vaiAConErrore(w, r, scheda, msgOperazioneNonConsent)
	}
}

// linkEmessoDaMostrare è il link dell'esito ?esito=<id> della scheda della vendita, una volta sola, con la risposta che
// non resta nella cache del browser; dà il messaggio da mostrare con il link ("" e nil se non c'è niente). Una HEAD non
// lo consuma; un identificativo di un'altra sessione o di un'altra vendita non lo consuma.
func (f *facciaWeb) linkEmessoDaMostrare(w http.ResponseWriter, r *http.Request, vendita int64) (string, *linkVenditaVista) {
	id := r.URL.Query().Get(parametroEsitoEmissione)
	if id == "" || r.Method != http.MethodGet {
		return "", nil
	}
	st := statoDi(r)
	e, ok := f.linkVendite.prendiPer(id, st.dati.Utente, st.dati.Nonce, vendita)
	if !ok {
		return "", nil
	}
	w.Header().Set("Cache-Control", "no-store")
	return e.Messaggio, &linkVenditaVista{URL: e.Link.URL, Token: e.Link.Token}
}
