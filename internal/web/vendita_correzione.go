package web

import (
	"errors"
	"net/http"

	"github.com/L0cutus/gestrip/internal/vendite"
)

// La correzione di una vendita emessa (slice 153, VEN-14), come l'evento save di SalesLive su una vendita emessa
// (revise_sale/3, solo del titolare), finish/2 e il modulo #sale-form dello standalone a go-baseline, senza LiveView:
//   - sulla scheda di una vendita EMESSA, solo per il titolare, il modulo #sale-form con i valori salvati della vendita
//     (to_form(draft_changeset(sale, %{}))), senza le note interne (il campo è solo della bozza), e il pulsante «Emetti
//     correzione» con la conferma «Emettere una nuova revisione immutabile?». Non c'è per il dipendente, né su una vendita
//     chiusa;
//   - POST /sales/{id}/correggi (solo il titolare, azioneDelTitolareConGuscio: il dipendente torna alla scheda con
//     «Operazione riservata al titolare.», owner_denied) è save su un'emessa: vendite.Correggi. Riuscita, come
//     l'emissione (slice 152): 302 alla scheda con i filtri e ?esito=…, e la prima GET mostra «Documento emesso. Conserva
//     subito il link pubblico.» e «Link mostrato una volta:» con il link della revisione nuova (deposito linkVendite);
//   - un modulo rifiutato (anche «Deve restare nell'anno del documento.») ridisegna la scheda (200) con gli errori sotto i
//     campi e i valori del changeset, come la bozza;
//   - senza indirizzo_pubblico (D-145 estesa) la correzione si rifiuta prima di toccare qualunque cosa con «Correzione non
//     salvata: manca … .», dopo aver guardato lo stato (una bozza o una vendita chiusa vanno come gli altri rifiuti); senza profilo «Configura prima il profilo negozio.»; un guasto (catena, dati della
//     revisione, database) «Operazione non consentita.» con la riga nel registro dell'applicazione: in questi tre casi la
//     scheda si ridisegna con i valori scritti nel modulo, che LiveView lascerebbe nei campi (il flash non tocca il modulo);
//   - una vendita che non c'è, nel cestino o un id illeggibile: il registro con «Operazione non consentita.»; una vendita
//     non più emessa (chiusa, o senza revisione sigillata) torna alla scheda senza messaggio (lo standalone mette in
//     modulo un changeset con il solo errore sullo stato, che la pagina non mostra).

const (
	azioneCorrezione        = "/correggi"
	msgCorrezioneNonSalvata = "Correzione non salvata: " // D-145 estesa (Stefano, 04/12/2026)
	confermaCorrezione      = "Emettere una nuova revisione immutabile?"
	pulsanteCorrezione      = "Emetti correzione"
	pulsanteBozza           = "Salva bozza"
	rottaCorrezioneVendita  = "POST /sales/{id}" + azioneCorrezione
)

// correggiVendita è POST /sales/{id}/correggi (l'evento save su una vendita emessa, solo del titolare).
func (f *facciaWeb) correggiVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("correzione senza le vendite")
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
	// D-145 estesa: senza indirizzo_pubblico il token nuovo non si potrebbe mostrare; niente si tocca. Prima lo stato,
	// come farebbe Correggi: una vendita che non è emessa (anche una bozza forgiata) va come gli altri rifiuti.
	if f.pubblico == "" {
		f.rifiutoSenzaIndirizzo(w, r, id, registro, scheda, m)
		return
	}
	e, err := f.vendite.Correggi(r.Context(), id, m, contestoDi(r))
	var rif *vendite.BozzaRifiutata
	switch {
	case err == nil:
		st := statoDi(r)
		esito := f.linkVendite.metti(st.dati.Utente, st.dati.Nonce, esitoBusta{Busta: id, Link: f.linkVendita(e.Token),
			Messaggio: msgDocumentoEmesso})
		f.vaiA(w, r, indirizzoVendita(id, "", append(sel, coppiaQuery{parametroEsitoEmissione, esito})))
	case errors.As(err, &rif):
		f.mostraVenditaConModulo(w, r, id, "", rif.Valori, rif.Errori)
	case errors.Is(err, vendite.ErrSenzaProfilo):
		f.ridisegnaCorrezione(w, r, id, msgConfiguraProfilo, m)
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.vaiAConErrore(w, r, registro, msgOperazioneNonConsent)
	case errors.Is(err, vendite.ErrNonEmessa):
		f.vaiA(w, r, scheda)
	case errors.Is(err, vendite.ErrSenzaRevisioneCorrente):
		f.registro.Error("vendita emessa senza revisione sigillata", "vendita", id)
		f.vaiA(w, r, scheda)
	default:
		// L'errore non porta mai il token: nel database c'è solo l'impronta, e l'errore viene dal database.
		f.registro.Error("correzione della vendita non riuscita", "errore", err.Error())
		f.ridisegnaCorrezione(w, r, id, msgOperazioneNonConsent, m)
	}
}

// rifiutoSenzaIndirizzo è il rifiuto della D-145 estesa, dopo lo stato: una vendita che non c'è o nel cestino il registro
// con «Operazione non consentita.», una non emessa la scheda senza messaggio, un'emessa la scheda ridisegnata con
// «Correzione non salvata: <cosa configurare>.» e i valori scritti.
func (f *facciaWeb) rifiutoSenzaIndirizzo(w http.ResponseWriter, r *http.Request, id int64, registro, scheda string, m vendite.ModuloBozza) {
	s, err := f.vendite.Dettaglio(r.Context(), id)
	switch {
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.vaiAConErrore(w, r, registro, msgOperazioneNonConsent)
	case err != nil:
		f.letturaNonRiuscita(r, "vendita non letta", "tipo", err)
		Errore(w, r)
	case s.Stato != vendite.StatoEmessa:
		f.vaiA(w, r, scheda)
	default:
		f.mostraScheda(w, r, s, msgCorrezioneNonSalvata+f.comeConfigurare()+".", scritti(m, vendite.ValoriBozza(s)), nil)
	}
}

// ridisegnaCorrezione ridisegna la scheda della vendita id con il messaggio errore in alto e i valori scritti nel modulo m
// (sopra quelli salvati).
func (f *facciaWeb) ridisegnaCorrezione(w http.ResponseWriter, r *http.Request, id int64, errore string, m vendite.ModuloBozza) {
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
	f.mostraScheda(w, r, s, errore, scritti(m, vendite.ValoriBozza(s)), nil)
}
