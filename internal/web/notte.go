package web

// «Aggiorna stanotte» (slice 213b, D-229), nella pagina «Aggiornamenti» del titolare:
//   - POST /settings/aggiornamenti/stanotte (versione): prenota per la notte la versione scaricata e controllata;
//   - POST /settings/aggiornamenti/stanotte/annulla: toglie la prenotazione;
//   - solo il titolare, con il CSRF come le altre azioni; file, lucchetto e audit (updates.booked,
//     updates.booking_cancelled) li fa serve (PrenotazioneNotte, cmd/gestrip). L'installazione la fa gestrip notte
//     alle 23:00 (gestrip-notte.timer), con il PC acceso: la pagina lo dice.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// PrenotazioneNotte è la prenotazione dell'aggiornamento notturno di serve. Prenota rifiuta con
// prenotazione.ErrNonPronta (la versione non è più quella pronta), prenotazione.ErrInUso (cartella dei download sotto
// lucchetto) o un errore che avvolge prenotazione.ErrIlleggibile (la prenotazione che c'è non si legge); Annulla con
// prenotazione.ErrNessuna, ErrInUso o ErrIlleggibile.
type PrenotazioneNotte interface {
	Prenota(ctx context.Context, versione string, a audit.Contesto) error
	Annulla(ctx context.Context, a audit.Contesto) error
}

// StatoPrenotazione è la prenotazione come la legge serve: Problema non vuoto se il file non si legge (allora il resto
// è vuoto e la pagina non offre né prenotazione né annullamento: la guarda il tecnico).
type StatoPrenotazione struct {
	Problema         string
	Versione, Utente string
	Quando           time.Time
	// UltimoTentativo: l'ultima notte in cui non è partita (nil se nessuna). Decaduta: non vale più (nil se vale).
	UltimoTentativo, Decaduta *TentativoNotte
}

// TentativoNotte è un momento con il suo motivo, già in parole.
type TentativoNotte struct {
	Quando time.Time
	Motivo string
}

const (
	rottaStanotte = rottaAggiornamenti + "/stanotte"
	rottaAnnulla  = rottaStanotte + "/annulla"
)

// Messaggi dopo le due azioni.
const (
	msgPrenotaNonPronta   = "La versione da prenotare non è più quella scaricata e controllata: guarda di nuovo la pagina."
	msgPrenotaInUso       = "Un'operazione sugli aggiornamenti è in corso (di notte è l'aggiornamento prenotato stesso, che può durare qualche ora; di giorno il controllo degli aggiornamenti): riprova più tardi."
	msgPrenotaIlleggibile = "La prenotazione che c'è già non si legge: chiedi al tecnico."
	msgPrenotaNonRiuscita = "Prenotazione non riuscita: riprova; se succede ancora chiedi al tecnico."
	msgAnnullata          = "Prenotazione annullata: l'aggiornamento non parte."
	msgNienteDaAnnullare  = "Non c'è nessuna prenotazione da annullare."
	msgAnnullaNonRiuscito = "Annullamento non riuscito: riprova; se succede ancora chiedi al tecnico."
	// testoPCAcceso: il timer ha Persistent=false, quindi una notte con il PC spento si salta (e si riprova la notte
	// dopo, la prenotazione resta).
	testoPCAcceso = "Lascia il PC acceso stanotte"
)

// quandoParte è «stasera», o «domani sera» dalle 23:00 di Roma in poi (minuto esatto compreso: quella di stasera è
// già partita). Non «stanotte»: fra mezzanotte e l'alba non si capirebbe quale notte.
func quandoParte(adesso time.Time) string {
	if clock.Locale(adesso).Format("15:04") >= prenotazione.Ora {
		return "domani sera"
	}
	return "stasera"
}

// notteVista è la sezione «Aggiorna stanotte» della pagina, con i testi già scritti.
type notteVista struct {
	Problema string
	// Prenotata: c'è una prenotazione valida (testo della prima riga, chi e quando, e quando parte).
	Prenotata, Chi, Parte string
	NonPartito, Decaduta  string
	// Prenotabile è la versione pronta da prenotare con il pulsante ("" nessun pulsante).
	Prenotabile string
	Ora         string
	PCAcceso    string
}

// vistaNotte prepara la sezione; nil se non c'è niente da dire (né versione pronta né prenotazione) o se serve non
// offre la prenotazione.
func vistaNotte(st StatoAggiornamenti, offerta bool, adesso time.Time) *notteVista {
	p := st.Prenotazione
	if !offerta || (st.Disponibile == "" && p == nil) {
		return nil
	}
	v := &notteVista{Ora: prenotazione.Ora, Parte: quandoParte(adesso), PCAcceso: testoPCAcceso}
	if p != nil && p.Problema != "" {
		v.Problema = p.Problema
		return v
	}
	attiva := p != nil && p.Decaduta == nil
	if attiva {
		v.Prenotata = p.Versione
		v.Chi = fmt.Sprintf("prenotato da %s il %s", p.Utente, quando(p.Quando))
		if t := p.UltimoTentativo; t != nil {
			v.NonPartito = fmt.Sprintf("%s (tentativo del %s). La prenotazione resta: si riprova la notte dopo alle %s.",
				strings.TrimRight(t.Motivo, "."), quando(t.Quando), prenotazione.Ora)
		}
	}
	if p != nil && p.Decaduta != nil {
		v.Decaduta = fmt.Sprintf("%s (il %s). Non si aggiorna: per aggiornare va prenotato di nuovo.",
			strings.TrimRight(p.Decaduta.Motivo, "."), quando(p.Decaduta.Quando))
	}
	if st.Disponibile != "" && !(attiva && p.Versione == st.Disponibile) {
		v.Prenotabile = st.Disponibile
	}
	return v
}

// prenotaStanotte è POST /settings/aggiornamenti/stanotte.
func (f *facciaWeb) prenotaStanotte(w http.ResponseWriter, r *http.Request) {
	if f.prenotazione == nil {
		Errore(w, r)
		return
	}
	st := statoDi(r)
	v, _ := ultimo(r, "versione")
	v = strings.TrimSpace(v)
	var err error
	if v == "" {
		err = prenotazione.ErrNonPronta
	} else {
		err = f.prenotazione.Prenota(r.Context(), v, contestoDi(r))
	}
	switch {
	case err == nil:
		st.dati.Info = fmt.Sprintf("Aggiornamento alla versione %s prenotato per %s alle %s. %s: se è spento, quella "+
			"notte l'aggiornamento non parte e si riprova la notte dopo.", v, quandoParte(f.orologio.Adesso()), prenotazione.Ora, testoPCAcceso)
	case errors.Is(err, prenotazione.ErrNonPronta):
		st.dati.Errore = msgPrenotaNonPronta
	case errors.Is(err, prenotazione.ErrInUso):
		st.dati.Errore = msgPrenotaInUso
	case errors.Is(err, prenotazione.ErrIlleggibile):
		st.dati.Errore = msgPrenotaIlleggibile
	default:
		f.registro.Error("aggiornamento notturno non prenotato", "tipo", fmt.Sprintf("%T", err))
		st.dati.Errore = msgPrenotaNonRiuscita
	}
	st.cambiata = true
	f.vaiA(w, r, rottaAggiornamenti)
}

// annullaStanotte è POST /settings/aggiornamenti/stanotte/annulla.
func (f *facciaWeb) annullaStanotte(w http.ResponseWriter, r *http.Request) {
	if f.prenotazione == nil {
		Errore(w, r)
		return
	}
	st := statoDi(r)
	switch err := f.prenotazione.Annulla(r.Context(), contestoDi(r)); {
	case err == nil:
		st.dati.Info = msgAnnullata
	case errors.Is(err, prenotazione.ErrNessuna):
		st.dati.Errore = msgNienteDaAnnullare
	case errors.Is(err, prenotazione.ErrInUso):
		st.dati.Errore = msgPrenotaInUso
	case errors.Is(err, prenotazione.ErrIlleggibile):
		st.dati.Errore = msgPrenotaIlleggibile
	default:
		f.registro.Error("prenotazione notturna non annullata", "tipo", fmt.Sprintf("%T", err))
		st.dati.Errore = msgAnnullaNonRiuscito
	}
	st.cambiata = true
	f.vaiA(w, r, rottaAggiornamenti)
}
