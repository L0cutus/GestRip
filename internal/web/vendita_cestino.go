package web

import (
	"errors"
	"net/http"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// «🗑 Sposta nel cestino» sulla scheda di una vendita (slice 158, VEN-18 spostamento), come il pulsante #trash-sale e
// l'evento trash di SalesLive dello standalone a go-baseline, senza LiveView:
//   - il pulsante c'è solo per il titolare e solo su una vendita non in bozza (emessa o chiusa), fra le azioni della bozza
//     e il modulo della chiusura, con la domanda dello standalone «Spostare questa vendita nel cestino? Resta
//     recuperabile.» e, dopo, «Finché resta nel cestino il QR del pacco non apre la garanzia.» (D-138);
//   - POST /sales/{id}/cestino (azioneDelTitolare: il dipendente, anche con un modulo forgiato e il suo token CSRF, torna
//     alla scheda con «Operazione riservata al titolare.», owner_denied/1, e niente si muove), con il CSRF di ogni modulo;
//   - riuscita: il registro con i filtri e «Vendita spostata nel cestino.» (select_sale(new_sale()), refresh/1 e il flash
//     info dell'evento);
//   - una bozza (modulo forgiato del titolare): la scheda con «Operazione riservata al titolare.», come l'evento, che manda
//     a owner_denied/1 ogni trash che non è del titolare su una vendita non in bozza;
//   - una vendita che non c'è, già nel cestino o un id malformato: il registro con «Vendita non spostata nel cestino.»
//     (**D-156**: lo standalone resta sulla scheda che ha in memoria; nel Go la scheda di una vendita nel cestino non si
//     apre);
//   - un guasto (audit compreso): la scheda con «Vendita non spostata nel cestino.» e una riga fissa nel registro
//     dell'applicazione (senza la causa, come il ripristino della 137); la vendita resta dov'era.
// Le regole e la riga d'audit sale.trashed sono di buste.SpostaVenditaNelCestino.

const (
	azioneCestinoVendita        = "/cestino"
	rottaCestinoVendita         = "POST /sales/{id}" + azioneCestinoVendita
	msgVenditaSpostataNelCest   = "Vendita spostata nel cestino."
	msgVenditaNonSpostataNelCes = "Vendita non spostata nel cestino."
	// D-138 (Stefano, 03/12/2026): la domanda dello standalone e la conseguenza per l'acquirente.
	domandaCestinoVendita = "Spostare questa vendita nel cestino? Resta recuperabile. Finché resta nel cestino il QR del pacco non apre la garanzia."
)

// cestinoVenditaVista è il pulsante #trash-sale.
type cestinoVenditaVista struct {
	Azione, Domanda string
}

// conCestinoVendita mette il pulsante sulla scheda di una vendita non in bozza, solo per il titolare (il :if del
// pulsante: @sale.status != "draft" && Accounts.owner?).
func conCestinoVendita(r *http.Request, d *datiVendite, s vendite.Scheda) {
	if s.Stato == vendite.StatoBozza || !titolareDi(r) {
		return
	}
	d.Cestino = &cestinoVenditaVista{Azione: indirizzoVendita(s.ID, azioneCestinoVendita, d.selezione), Domanda: domandaCestinoVendita}
}

// cestinaVendita è POST /sales/{id}/cestino (l'evento trash, solo del titolare: il dipendente lo ferma azioneDelTitolare).
func (f *facciaWeb) cestinaVendita(w http.ResponseWriter, r *http.Request) {
	sel := selezioneDi(r)
	registro := conQuery(rottaRegistroVendite, sel)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, registro, msgVenditaNonSpostataNelCes)
		return
	}
	switch err := f.buste.SpostaVenditaNelCestino(r.Context(), id, contestoDi(r)); {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgVenditaSpostataNelCest, true
		f.vaiA(w, r, registro)
	case errors.Is(err, buste.ErrVenditaNonCestinabile): // D-156
		f.vaiAConErrore(w, r, registro, msgVenditaNonSpostataNelCes)
	case errors.Is(err, buste.ErrVenditaInBozza):
		f.vaiAConErrore(w, r, indirizzoVendita(id, "", sel), msgSoloTitolare)
	default:
		// Una riga fissa, senza la causa, come il ripristino della 137.
		f.registro.Error("vendita non spostata nel cestino")
		f.vaiAConErrore(w, r, indirizzoVendita(id, "", sel), msgVenditaNonSpostataNelCes)
	}
}
