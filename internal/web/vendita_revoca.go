package web

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"

	"github.com/L0cutus/gestrip/internal/vendite"
)

// La revoca del link di una revisione (slice 155, VEN-26 parte interna), come l'evento revoke di SalesLive,
// current_revision?/1 e i moduli #revoke-form-<id> dell'elenco #sale-revisions dello standalone a go-baseline, senza
// LiveView:
//   - nell'elenco delle revisioni, solo per il titolare e solo sotto una revisione con il link non revocato, il modulo
//     #revoke-form-<id> con revoke[revision_id] nascosto, sulla revisione corrente (il numero più alto) l'avviso
//     #revoke-current-<id>, il campo «Motivo della revoca» (#revoke-reason-<id>, al massimo 2000, obbligatorio) e «Revoca
//     link» con la domanda «Revocare il link della revisione N? L'azione non si annulla: il QR già stampato smetterà di
//     aprire il documento.». Una revisione revocata ha la riga «Link revocato il …» e nessun modulo;
//   - POST /sales/{id}/revoca (solo il titolare, azioneDelTitolareConGuscio: il dipendente torna alla scheda con
//     «Operazione riservata al titolare.», owner_denied/1) è revoke: revoke[revision_id] deve essere l'id di una revisione
//     scritto come lo scrive la pagina (to_string(&1.id) == id), altrimenti «Revoca non consentita.»; poi vendite.Revoca.
//     Riuscita: 302 alla scheda con i filtri e «Link revocato.». Link già revocato: la scheda ridisegnata con le revisioni
//     di adesso e «Link già revocato.» (reload_revisions/1). Motivo mancante, di soli spazi o oltre 2000:
//     «Scrivi il motivo della revoca (al massimo 2000 caratteri).» con il motivo scritto nel campo (LiveView non tocca il
//     campo). Revisione d'altri o vendita nel cestino, o guasto (con la riga nel registro dell'applicazione, D-153: anche la
//     riga d'audit che non si scrive): «Revoca non consentita.»; se la vendita non c'è più (o è nel cestino) sul registro. Un modulo senza revoke[revision_id] o senza
//     revoke[reason] torna alla scheda senza messaggio (handle_event("revoke", _params) non fa niente);
//   - il motivo è di una casella di LiveView: «\r\n» diventa «\n» (decisione 069c);
//   - il token non passa mai di qui: né nel modulo, né nell'indirizzo, né nel registro dell'applicazione o nell'audit.

const (
	azioneRevocaVendita    = "/revoca"
	rottaRevocaVendita     = "POST /sales/{id}" + azioneRevocaVendita
	msgLinkRevocato        = "Link revocato."
	msgLinkGiaRevocato     = "Link già revocato."
	msgMotivoRevoca        = "Scrivi il motivo della revoca (al massimo 2000 caratteri)."
	msgRevocaNonConsentita = "Revoca non consentita."
)

// revocaVenditaVista è il modulo #revoke-form-<id> di una revisione con il link non revocato.
type revocaVenditaVista struct {
	ID       int64 // la revisione
	Azione   string
	Numero   int64
	Corrente bool   // current_revision?/1: l'avviso #revoke-current-<id>
	Motivo   string // il motivo scritto, dopo un rifiuto
}

// reCampoRevoca sono i nomi revoke[<campo>] con, dopo, niente (un testo) o altre parentesi (una lista o una mappa).
var reCampoRevoca = regexp.MustCompile(`^revoke\[([^\[\]]+)\](.*)$`)

// conRevoche mette, solo per il titolare, il modulo della revoca sotto ogni revisione della vendita s con il link non
// revocato; l'avviso sulla revisione corrente (il numero più alto).
func conRevoche(r *http.Request, d *datiVendite, s vendite.Scheda) {
	if !titolareDi(r) || d.Scheda == nil {
		return
	}
	var ultima int64
	for _, x := range s.Revisioni {
		ultima = max(ultima, x.Numero)
	}
	for i, x := range s.Revisioni {
		if x.Revoca != nil {
			continue
		}
		d.Scheda.Revisioni[i].Revoca = &revocaVenditaVista{ID: x.ID, Azione: indirizzoVendita(s.ID, azioneRevocaVendita, d.selezione),
			Numero: x.Numero, Corrente: x.Numero == ultima}
	}
}

// idRevisione è l'id di revoke[revision_id] se è scritto come la pagina scrive un id (un intero positivo senza segni né
// zeri davanti): SalesLive confronta il testo con to_string/1 dell'id.
func idRevisione(p *string) (int64, bool) {
	if p == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(*p, 10, 64)
	return n, err == nil && n > 0 && strconv.FormatInt(n, 10) == *p
}

// revocaVendita è POST /sales/{id}/revoca (l'evento revoke, solo del titolare: il dipendente lo ferma
// azioneDelTitolareConGuscio).
func (f *facciaWeb) revocaVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("revoca senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, conQuery(rottaRegistroVendite, sel), msgRevocaNonConsentita)
		return
	}
	scheda := indirizzoVendita(id, "", sel)
	m, mappa := moduloAMappa(r, "revoke", reCampoRevoca)
	rev, c1 := m["revision_id"]
	motivo, c2 := m["reason"]
	if !mappa || !c1 || !c2 {
		f.vaiA(w, r, scheda)
		return
	}
	motivo = testoACapo(motivo)
	revisione, ok := idRevisione(rev)
	if !ok {
		f.ridisegnaRevoca(w, r, id, msgRevocaNonConsentita, 0, nil)
		return
	}
	switch err := f.vendite.Revoca(r.Context(), id, revisione, motivo, contestoDi(r)); {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgLinkRevocato, true
		f.vaiA(w, r, scheda)
	case errors.Is(err, vendite.ErrGiaRevocata):
		f.ridisegnaRevoca(w, r, id, msgLinkGiaRevocato, 0, nil)
	case errors.Is(err, vendite.ErrMotivoRevoca):
		f.ridisegnaRevoca(w, r, id, msgMotivoRevoca, revisione, motivo)
	case errors.Is(err, vendite.ErrRevocaNonConsentita):
		f.ridisegnaRevoca(w, r, id, msgRevocaNonConsentita, 0, nil)
	default:
		// D-153: un guasto (anche la riga d'audit che non si scrive) è «Revoca non consentita.» con la riga nel registro
		// dell'applicazione; lo standalone, con l'audit guasto, direbbe «Scrivi il motivo della revoca …».
		f.registro.Error("revoca del link non riuscita", "errore", err.Error())
		f.ridisegnaRevoca(w, r, id, msgRevocaNonConsentita, 0, nil)
	}
}

// ridisegnaRevoca ridisegna la scheda della vendita id, con le revisioni di adesso, e il messaggio errore; il motivo scritto
// torna nel modulo della revisione revisione, se c'è ancora. La vendita che non c'è più porta al registro con lo stesso
// messaggio.
func (f *facciaWeb) ridisegnaRevoca(w http.ResponseWriter, r *http.Request, id int64, errore string, revisione int64, motivo *string) {
	s, err := f.vendite.Dettaglio(r.Context(), id)
	if errors.Is(err, vendite.ErrVenditaNonTrovata) {
		f.vaiAConErrore(w, r, conQuery(rottaRegistroVendite, selezioneDi(r)), errore)
		return
	}
	if err != nil {
		f.letturaNonRiuscita(r, "vendita non letta", "tipo", err)
		Errore(w, r)
		return
	}
	f.disegnaSchedaVendita(w, r, s, errore, false, nil, nil, func(d *datiVendite) {
		if motivo == nil {
			return
		}
		for i, x := range d.Scheda.Revisioni {
			if x.ID == revisione && x.Revoca != nil {
				d.Scheda.Revisioni[i].Revoca.Motivo = *motivo
			}
		}
	})
}
