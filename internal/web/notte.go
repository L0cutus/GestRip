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
// prenotazione.ErrNessuna, ErrInUso o ErrIlleggibile. Tutti e due con prenotazione.ErrStatoIncerto se non si sa che
// cosa è rimasto. Prenota dà l'istante scritto nella prenotazione, preso con i lucchetti in mano, e risponde dopo averli
// lasciati (quandoPrenotata).
type PrenotazioneNotte interface {
	Prenota(ctx context.Context, versione string, a audit.Contesto) (time.Time, error)
	Annulla(ctx context.Context, a audit.Contesto) error
}

// StatoPrenotazione è la prenotazione come la legge serve: Problema non vuoto se il file non si legge (allora il resto
// è vuoto e la pagina non offre né prenotazione né annullamento: la guarda il tecnico). Operazione è
// prenotazione.OperazioneAggiorna o, dalla 215b, prenotazione.OperazioneTornaIndietro; per l'aggiornamento Versione è
// la versione prenotata, per il ritorno quella da cui si torna indietro e DiPrima quella a cui si torna.
type StatoPrenotazione struct {
	Problema         string
	Operazione       string
	Versione, Utente string
	DiPrima          string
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
	msgPrenotaIlleggibile = "La prenotazione che c'è già non si legge: chiedi a chi ti aiuta con GestRip."
	msgPrenotaNonRiuscita = "Prenotazione non riuscita: riprova; se succede ancora chiedi a chi ti aiuta con GestRip."
	msgAnnullata          = "Prenotazione annullata: l'aggiornamento non parte."
	msgNienteDaAnnullare  = "Non c'è nessuna prenotazione da annullare."
	msgAnnullaNonRiuscito = "Annullamento non riuscito: riprova; se succede ancora chiedi a chi ti aiuta con GestRip."
	// msgStatoIncerto: il cambio non è riuscito e non si sa se è rimasto (prenotazione.ErrStatoIncerto).
	msgStatoIncerto = "Non è sicuro se la prenotazione è cambiata o no: ricarica la pagina e guarda che cosa risulta prenotato. Se non è quello che vuoi, prenota o annulla di nuovo; se succede ancora chiedi a chi ti aiuta con GestRip."
	// testoPCAcceso: il timer ha Persistent=false, quindi una notte con il PC spento si salta (e si riprova la notte
	// dopo, la prenotazione resta).
	testoPCAcceso = "Lascia il PC acceso stanotte"
)

// quandoParte è la sera in cui parte una prenotazione fatta adesso: «stasera», o «domani sera» dalle 23:00 di Roma in poi
// (minuto esatto compreso, D-260). Una fatta prima delle 23:00 può ancora dover partire stasera: il giro comincia fino a
// un minuto dopo. Non «stanotte»: fra mezzanotte e l'alba non si capirebbe quale notte.
func quandoParte(adesso time.Time) string {
	if clock.Locale(adesso).Format("15:04") >= prenotazione.Ora {
		return "domani sera"
	}
	return "stasera"
}

// quandoPrenotata è la sera in cui parte la prenotazione fatta nell'istante presa (quello scritto nel file: gestrip
// notte conta da lì), detta a chi legge adesso; "" se le 23:00 di quella sera sono già passate (slice 265, D-261).
// Allora il giro di stasera può essere passato senza trovarla, e parte domani, o può doverla ancora leggere, e parte
// stasera: il timer ha fino a un minuto di ritardo. adesso va preso dopo che serve ha lasciato i lucchetti: se è prima
// delle 23:00, a quell'ora il file era già scritto e i lucchetti di serve liberi.
func quandoPrenotata(presa, adesso time.Time) string {
	sere := 0 // da oggi alla sera della partenza
	if quandoParte(presa) != "stasera" {
		sere = 1
	}
	sere -= clock.DataDi(adesso).Sub(clock.DataDi(presa))
	switch {
	case sere > 0:
		return "domani sera"
	case sere == 0 && quandoParte(adesso) == "stasera":
		return "stasera"
	}
	return ""
}

// confermaPrenotata è la conferma dopo una prenotazione riuscita: cosa è «Aggiornamento alla versione X» o «Ritorno alla
// versione X», chi «l'aggiornamento» o «il ritorno».
func (f *facciaWeb) confermaPrenotata(cosa, chi string, presa time.Time) string {
	sera := quandoPrenotata(presa, f.orologio.Adesso())
	if sera == "" {
		return fmt.Sprintf("%s prenotato proprio mentre passavano le %s: può partire già stasera, se no parte domani sera "+
			"alle %s. Lascia il PC acceso tutte e due le sere.", cosa, prenotazione.Ora, prenotazione.Ora)
	}
	return fmt.Sprintf("%s prenotato per %s alle %s. %s: se è spento, quella notte %s non parte e si riprova la notte dopo.",
		cosa, sera, prenotazione.Ora, testoPCAcceso, chi)
}

// statoIncerto scrive nel registro il dettaglio di un errore prenotazione.ErrStatoIncerto e dà il testo della pagina.
func (f *facciaWeb) statoIncerto(err error) string {
	f.registro.Error("prenotazione notturna in stato incerto", "errore", err.Error())
	return msgStatoIncerto
}

// ritorno dice se la prenotazione è del ritorno (215b).
func (p *StatoPrenotazione) ritorno() bool {
	return p != nil && p.Problema == "" && p.Operazione == prenotazione.OperazioneTornaIndietro
}

// valida dice se c'è una prenotazione leggibile e non decaduta (di qualsiasi operazione).
func (p *StatoPrenotazione) valida() bool { return p != nil && p.Problema == "" && p.Decaduta == nil }

// notteVista è la sezione «Aggiorna stanotte» della pagina, con i testi già scritti. Dalla 215b anche il riquadro del
// ritorno prenotato (Ritorno) e l'avviso dell'altra operazione (Altra: il ritorno vale, niente pulsante).
type notteVista struct {
	Problema string
	// Prenotata: c'è una prenotazione valida (testo della prima riga, chi e quando, e quando parte).
	Prenotata, Chi, Parte string
	NonPartito, Decaduta  string
	// Prenotabile è la versione pronta da prenotare con il pulsante ("" nessun pulsante).
	Prenotabile string
	Ora         string
	PCAcceso    string
	Altra       string
	// Annullabile: serve offre «Aggiorna stanotte», quindi il suo annullamento.
	Annullabile bool
	// Ritorno è il riquadro del ritorno prenotato (nil se non c'è).
	Ritorno *ritornoVista
}

// Aggiorna dice se c'è qualcosa da mostrare nella sezione dell'aggiornamento (oltre al riquadro del ritorno).
func (v *notteVista) Aggiorna() bool {
	return v.Problema != "" || v.Prenotata != "" || v.Decaduta != "" || v.Prenotabile != "" || v.Altra != ""
}

// vistaNotte prepara la sezione; nil se non c'è niente da dire (né versione pronta né prenotazione) o se serve non
// offre né l'aggiornamento (offerta) né il ritorno (conRitorno). Con il ritorno prenotato (215b) la sezione
// dell'aggiornamento non ha il pulsante finché il ritorno vale (una prenotazione alla volta), e il ritorno ha il suo
// riquadro se serve lo offre, anche senza «Aggiorna stanotte» (controllo degli aggiornamenti spento).
func vistaNotte(st StatoAggiornamenti, offerta, conRitorno bool, adesso time.Time) *notteVista {
	p := st.Prenotazione
	if p == nil && (!offerta || st.Disponibile == "") {
		return nil
	}
	// Una prenotazione che c'è si mostra sempre, di qualsiasi operazione (terzo giro della 215b: con il controllo
	// spento un aggiornamento prenotato prima resta visibile); l'annullamento solo se serve lo offre.
	v := &notteVista{Ora: prenotazione.Ora, Parte: quandoParte(adesso), PCAcceso: testoPCAcceso, Annullabile: offerta}
	if p != nil && p.Problema != "" {
		v.Problema = p.Problema
		return v
	}
	if p.ritorno() {
		v.Ritorno = vistaRitorno(p, adesso)
		v.Ritorno.Annullabile = conRitorno
		switch {
		case !offerta || st.Disponibile == "":
		case p.Decaduta == nil:
			v.Altra = testoRitornoPrenotato
		default:
			v.Prenotabile = st.Disponibile
		}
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
	if offerta && st.Disponibile != "" && !(attiva && p.Versione == st.Disponibile) {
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
	var presa time.Time
	var err error
	if v == "" {
		err = prenotazione.ErrNonPronta
	} else {
		presa, err = f.prenotazione.Prenota(r.Context(), v, contestoDi(r))
	}
	switch {
	case err == nil:
		st.dati.Info = f.confermaPrenotata("Aggiornamento alla versione "+v, "l'aggiornamento", presa)
	case errors.Is(err, prenotazione.ErrStatoIncerto):
		st.dati.Errore = f.statoIncerto(err)
	case errors.Is(err, prenotazione.ErrNonPronta):
		st.dati.Errore = msgPrenotaNonPronta
	case errors.Is(err, prenotazione.ErrAltraOperazione):
		st.dati.Errore = testoRitornoPrenotato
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
	case errors.Is(err, prenotazione.ErrStatoIncerto):
		st.dati.Errore = f.statoIncerto(err)
	case errors.Is(err, prenotazione.ErrNessuna):
		st.dati.Errore = msgNienteDaAnnullare
	case errors.Is(err, prenotazione.ErrAltraOperazione):
		st.dati.Errore = testoRitornoPrenotato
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
