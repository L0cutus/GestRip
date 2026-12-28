package web

import (
	"errors"
	"net/http"
	"regexp"
	"slices"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La chiusura e la riapertura di una vendita (slice 154, VEN-16, VEN-17), come gli eventi close e reopen di SalesLive,
// closure_options/1, i moduli #close-form e #reopen-form e owner_denied/1 dello standalone a go-baseline, senza LiveView:
//   - sulla scheda di una vendita EMESSA, per tutto il personale, il modulo #close-form «Chiudi vendita e disattiva
//     garanzia»: «Operazione» (il titolare «Reso», «Rimborso totale», «Annullamento»; il dipendente solo «Reso»), «Data»
//     (oggi in negozio) e «Motivo», obbligatori, e «Conferma chiusura» con la domanda «Confermare la chiusura?» (D-139: lo
//     standalone chiede «Confermare la chiusura definitiva?», ma la vendita si può riaprire). Sta dopo le azioni della
//     bozza e prima dell'elenco delle revisioni, come nello standalone (in mezzo arriveranno cestino e PDF);
//   - POST /sales/{id}/chiudi (personale) è close: closure[operation] «return», «refund» o «annul» (altrimenti, anche
//     mancante o non un testo, «Operazione non consentita.»); rimborso e annullamento del dipendente «Operazione riservata
//     al titolare.» (owner_denied/1), senza toccare niente; poi vendite.Chiudi con la data (anche nelle tre parti
//     closure[closed_on][year|month|day], come il cast :date) e il motivo. Riuscita: 302 alla scheda con i filtri e
//     «Vendita salvata.» (finish/2 con {:ok, sale}). Rifiutata (dati, vendita non più emessa, guasto): «Chiusura non
//     consentita: verifica data e motivo obbligatori.» sulla scheda ridisegnata (200) con i valori scritti nel modulo, che
//     LiveView lascerebbe nei campi; se la vendita non c'è più (o è nel cestino) lo stesso messaggio sul registro. Un modulo
//     senza la mappa closure torna alla scheda senza messaggio (nello standalone l'evento non trova la sua clausola);
//   - sulla scheda di una vendita CHIUSA, solo per il titolare, il modulo #reopen-form «Riapri la vendita» con la nota «La
//     chiusura resta nella storia della vendita: riaprire aggiunge una riga e non ne toglie nessuna.», «Motivo della
//     riapertura» e «Riapri» con la domanda «Riportare la vendita a emessa?»;
//   - POST /sales/{id}/riapri (solo il titolare, azioneDelTitolareConGuscio: il dipendente torna alla scheda con
//     «Operazione riservata al titolare.») è reopen: vendite.Riapri. Riuscita: 302 alla scheda con «Vendita riaperta.»;
//     motivo mancante o di soli spazi «Scrivi il motivo della riapertura.»; non chiusa, nel cestino o guasto «Riapertura non
//     consentita.» (sulla scheda ridisegnata, o sul registro se la vendita non c'è più). Un modulo senza reopen[reason]
//     torna alla scheda senza messaggio (handle_event("reopen", _params) non fa niente).
// Le due caselle di testo sono di LiveView nello standalone: «\r\n» diventa «\n» (decisione 069c). Le righe d'audit e le
// regole dei campi sono di vendite.Chiudi e vendite.Riapri.

const (
	azioneChiusuraVendita     = "/chiudi"
	azioneRiaperturaVendita   = "/riapri"
	rottaChiusuraVendita      = "POST /sales/{id}" + azioneChiusuraVendita
	rottaRiaperturaVendita    = "POST /sales/{id}" + azioneRiaperturaVendita
	msgChiusuraNonConsentita  = "Chiusura non consentita: verifica data e motivo obbligatori."
	msgVenditaRiaperta        = "Vendita riaperta."
	msgMotivoRiapertura       = "Scrivi il motivo della riapertura."
	msgRiaperturaNonConsentit = "Riapertura non consentita."
	operazioneReso            = "return"
)

// operazioniChiusura sono closure_options/1 del titolare, nel loro ordine: il valore del modulo, l'etichetta e lo stato.
var operazioniChiusura = []struct{ Valore, Etichetta, Stato string }{
	{operazioneReso, "Reso", vendite.StatoReso},
	{"refund", "Rimborso totale", vendite.StatoRimborsata},
	{"annul", "Annullamento", vendite.StatoAnnullata},
}

// chiusuraVenditaVista è il modulo #close-form: l'azione (con i filtri del registro), le operazioni e i valori nei campi.
type chiusuraVenditaVista struct {
	Azione       string
	Operazioni   []opzione
	Data, Motivo string
}

// riaperturaVenditaVista è il modulo #reopen-form.
type riaperturaVenditaVista struct {
	Azione, Motivo string
}

// vistaChiusura è il modulo della chiusura con le operazioni di chi guarda (closure_options/1: il dipendente solo il
// reso) e i valori dati; un'operazione che non è fra quelle mostrate lascia scelta la prima, come il browser.
func vistaChiusura(azione string, titolare bool, operazione, data, motivo string) *chiusuraVenditaVista {
	v := &chiusuraVenditaVista{Azione: azione, Data: data, Motivo: motivo}
	for _, o := range operazioniChiusura {
		if !titolare && o.Valore != operazioneReso {
			continue
		}
		v.Operazioni = append(v.Operazioni, opzione{Valore: o.Valore, Etichetta: o.Etichetta, Scelta: o.Valore == operazione})
	}
	return v
}

// chiusa dice se lo stato è uno dei chiusi (closed?/1).
func chiusa(stato string) bool { return slices.Contains(vendite.StatiChiusi(), stato) }

// conChiusuraERiapertura mette sulla scheda della vendita s i moduli della chiusura (un'emessa, tutto il personale, con i
// valori iniziali: reso, la data di oggi in negozio, il motivo vuoto) e della riapertura (una chiusa, solo il titolare).
func (f *facciaWeb) conChiusuraERiapertura(r *http.Request, d *datiVendite, s vendite.Scheda) {
	if s.Stato == vendite.StatoEmessa {
		d.Chiusura = vistaChiusura(indirizzoVendita(s.ID, azioneChiusuraVendita, d.selezione), titolareDi(r), operazioneReso,
			clock.Oggi(f.orologio).String(), "")
	}
	if chiusa(s.Stato) && titolareDi(r) {
		d.Riapertura = &riaperturaVenditaVista{Azione: indirizzoVendita(s.ID, azioneRiaperturaVendita, d.selezione)}
	}
}

// reCampoChiusura e reCampoRiapertura sono i nomi closure[<campo>] e reopen[<campo>] con, dopo, niente (un testo) o altre
// parentesi (una lista o una mappa).
var (
	reCampoChiusura   = regexp.MustCompile(`^closure\[([^\[\]]+)\](.*)$`)
	reCampoRiapertura = regexp.MustCompile(`^reopen\[([^\[\]]+)\](.*)$`)
)

// testoACapo è il testo di un campo (nil: mancante o non un testo) con «\r\n» come «\n».
func testoACapo(p *string) *string {
	if p == nil {
		return nil
	}
	a := aCapoUnix(*p)
	return &a
}

// chiudiVendita è POST /sales/{id}/chiudi (l'evento close).
func (f *facciaWeb) chiudiVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("chiusura senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	registro := conQuery(rottaRegistroVendite, sel)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, registro, msgChiusuraNonConsentita)
		return
	}
	scheda := indirizzoVendita(id, "", sel)
	m, mappa := moduloAMappa(r, "closure", reCampoChiusura)
	if !mappa {
		f.vaiA(w, r, scheda)
		return
	}
	if v, c := m["closed_on"]; c && v == nil {
		m["closed_on"] = dataInPezzi(r, "closure[closed_on]")
	}
	m["reason"] = testoACapo(m["reason"])
	stato := ""
	if op := m["operation"]; op != nil {
		for _, o := range operazioniChiusura {
			if o.Valore == *op {
				stato = o.Stato
			}
		}
	}
	switch {
	case stato == "":
		f.ridisegnaChiusura(w, r, id, msgOperazioneNonConsent, m)
		return
	case stato != vendite.StatoReso && !titolareDi(r):
		f.vaiAConErrore(w, r, scheda, msgSoloTitolare)
		return
	}
	err := f.vendite.Chiudi(r.Context(), id, stato, m["closed_on"], m["reason"], contestoDi(r))
	var rif *vendite.ChiusuraRifiutata
	switch {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgVenditaSalvata, true
		f.vaiA(w, r, scheda)
	case errors.As(err, &rif), errors.Is(err, vendite.ErrNonEmessa), errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.ridisegnaChiusura(w, r, id, msgChiusuraNonConsentita, m)
	default:
		f.registro.Error("chiusura della vendita non riuscita", "errore", err.Error())
		f.ridisegnaChiusura(w, r, id, msgChiusuraNonConsentita, m)
	}
}

// ridisegnaChiusura ridisegna la scheda della vendita id con il messaggio errore e, se la vendita è ancora emessa, i
// valori scritti nel modulo della chiusura m; la vendita che non c'è più porta al registro con lo stesso messaggio.
func (f *facciaWeb) ridisegnaChiusura(w http.ResponseWriter, r *http.Request, id int64, errore string, m map[string]*string) {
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
		if d.Chiusura == nil {
			return
		}
		c := d.Chiusura
		op := operazioneReso
		if v := m["operation"]; v != nil {
			op = *v
		}
		d.Chiusura = vistaChiusura(c.Azione, titolareDi(r), op, c.Data, c.Motivo)
		if v := m["closed_on"]; v != nil {
			d.Chiusura.Data = *v
		}
		if v := m["reason"]; v != nil {
			d.Chiusura.Motivo = *v
		}
	})
}

// riapriVendita è POST /sales/{id}/riapri (l'evento reopen, solo del titolare: il dipendente lo ferma
// azioneDelTitolareConGuscio).
func (f *facciaWeb) riapriVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("riapertura senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	registro := conQuery(rottaRegistroVendite, sel)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, registro, msgRiaperturaNonConsentit)
		return
	}
	scheda := indirizzoVendita(id, "", sel)
	m, mappa := moduloAMappa(r, "reopen", reCampoRiapertura)
	motivo, c := m["reason"]
	if !mappa || !c {
		f.vaiA(w, r, scheda)
		return
	}
	motivo = testoACapo(motivo)
	switch err := f.vendite.Riapri(r.Context(), id, motivo, contestoDi(r)); {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgVenditaRiaperta, true
		f.vaiA(w, r, scheda)
	case errors.Is(err, vendite.ErrMotivoRiapertura):
		f.ridisegnaRiapertura(w, r, id, msgMotivoRiapertura, motivo)
	case errors.Is(err, vendite.ErrNonChiusa):
		f.ridisegnaRiapertura(w, r, id, msgRiaperturaNonConsentit, motivo)
	default:
		f.registro.Error("riapertura della vendita non riuscita", "errore", err.Error())
		f.ridisegnaRiapertura(w, r, id, msgRiaperturaNonConsentit, motivo)
	}
}

// ridisegnaRiapertura ridisegna la scheda della vendita id con il messaggio errore e, se è ancora chiusa, il motivo scritto
// nel modulo; la vendita che non c'è più porta al registro con lo stesso messaggio.
func (f *facciaWeb) ridisegnaRiapertura(w http.ResponseWriter, r *http.Request, id int64, errore string, motivo *string) {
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
		if d.Riapertura != nil && motivo != nil {
			d.Riapertura.Motivo = *motivo
		}
	})
}
