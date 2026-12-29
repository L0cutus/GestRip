package web

// «Torna indietro stanotte» (slice 215b, D-231), nella pagina «Torna alla versione di prima» del titolare:
//   - POST /settings/aggiornamenti/torna-indietro/stanotte (parola): prenota per la notte il ritorno alla versione di
//     prima; la parola scritta deve essere esattamente tornaindietro.Parola, se no niente arriva a serve;
//   - POST /settings/aggiornamenti/torna-indietro/stanotte/annulla: toglie il ritorno prenotato;
//   - solo il titolare, con il CSRF come le altre azioni; file, lucchetto, controllo del marcatore della versione di
//     prima e audit (updates.rollback_booked, updates.rollback_booking_cancelled) li fa serve (RitornoNotte,
//     cmd/gestrip). Il ritorno lo fa gestrip notte alle 23:00, con il PC acceso: la pagina lo dice.
// Una prenotazione sola alla volta: con l'aggiornamento prenotato il pulsante non c'è e la pagina dice di annullare
// prima quello. La pagina «Aggiornamenti» mostra il riquadro del ritorno prenotato (vistaNotte).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// RitornoVisto è il ritorno che il titolare ha visto nella pagina (i campi nascosti del modulo): serve prenota solo se
// l'anteprima di adesso dice lo stesso aggiornamento da disfare e la stessa versione di prima.
type RitornoVisto struct {
	Riferimento, DiPrima string
}

// RitornoNotte è il ritorno prenotato di serve. Stato è la prenotazione che c'è, di qualsiasi operazione (nil se non
// c'è). Prenota dà la versione di prima del ritorno visto e l'istante scritto nella prenotazione (come
// PrenotazioneNotte), o rifiuta con prenotazione.ErrSenzaMarcatore, ErrAltraOperazione, ErrGiàPrenotata,
// ErrNonDisfacibile, ErrInUso o un errore che avvolge ErrIlleggibile; Annulla con ErrNessuna, ErrAltraOperazione,
// ErrInUso o ErrIlleggibile. Tutti e due con ErrStatoIncerto se non si sa che cosa è rimasto.
type RitornoNotte interface {
	Stato(ctx context.Context) *StatoPrenotazione
	Prenota(ctx context.Context, a audit.Contesto, visto RitornoVisto) (diPrima string, quando time.Time, err error)
	Annulla(ctx context.Context, a audit.Contesto) error
}

const (
	rottaRitornoStanotte = rottaTornaIndietro + "/stanotte"
	rottaRitornoAnnulla  = rottaRitornoStanotte + "/annulla"
)

// Messaggi del ritorno prenotato.
const (
	msgRitornoParola         = "Per prenotare il ritorno scrivi %s (in maiuscolo, senza spazi) nel campo: niente prenotato."
	msgRitornoSenzaMarcatore = "La versione di prima non sa ancora mostrare l'esito di un ritorno prenotato: il ritorno lo fa chi ti aiuta con GestRip dalla console, con il comando gestrip torna-indietro -conferma %s. Niente prenotato."
	msgRitornoAltra          = "C'è già prenotato l'aggiornamento: si fa una cosa per notte. Per prenotare il ritorno annulla prima l'aggiornamento dalla pagina Aggiornamenti."
	msgRitornoGià            = "Il ritorno è già prenotato."
	msgRitornoNonDisfacibile = "Ritorno non prenotato (l'aggiornamento da disfare o la versione di prima non sono più quelli mostrati): la situazione è cambiata: ricarica la pagina."
	msgRitornoDiPrimaNonVa   = "La versione di prima non può tornare da sola: il ritorno lo fa chi ti aiuta con GestRip dalla console, con il comando gestrip torna-indietro -conferma %s. Niente prenotato."
	msgRitornoNonRiuscito    = "Prenotazione del ritorno non riuscita: riprova; se succede ancora chiedi a chi ti aiuta con GestRip."
	msgRitornoAnnullato      = "Prenotazione del ritorno annullata: stanotte non si torna indietro."
	msgRitornoNiente         = "Non c'è nessun ritorno prenotato da annullare."
	msgRitornoAnnullaAltra   = "La prenotazione che c'è non è un ritorno: l'aggiornamento prenotato si annulla dalla pagina Aggiornamenti."
	// testoRitornoPrenotato è l'avviso della sezione «Aggiorna stanotte» con il ritorno prenotato.
	testoRitornoPrenotato = "C'è il ritorno alla versione di prima prenotato: si fa una cosa per notte. Per aggiornare annulla prima il ritorno."
)

// ritornoVista è il riquadro del ritorno prenotato (pagina «Torna alla versione di prima» e «Aggiornamenti») e, nella
// prima, il modulo per prenotarlo; i testi sono già scritti.
type ritornoVista struct {
	Problema string
	// Prenotato: il ritorno valido («ritorno dalla versione A alla B»), chi e quando, quando parte.
	Prenotato, Chi, Parte, Ora, PCAcceso string
	NonPartito, Decaduta                 string
	// Altra: l'aggiornamento prenotato blocca il ritorno (versione prenotata).
	Altra string
	// Prenotabile: il modulo con la parola (DiPrima la versione a cui si torna); SenzaConteggi: il pulsante manca solo
	// perché i conteggi di «cosa si perde» non si vedono.
	Prenotabile   bool
	DiPrima       string
	Riferimento   string
	SenzaConteggi bool
	Parola        string
	RottaPrenota  string
	RottaAnnulla  string
	// Annullabile: serve offre il ritorno, quindi il suo annullamento (sempre nella pagina del ritorno).
	Annullabile bool
}

// vistaRitorno è il riquadro del ritorno prenotato p (valido o decaduto); nil se p non è un ritorno.
func vistaRitorno(p *StatoPrenotazione, adesso time.Time) *ritornoVista {
	if !p.ritorno() {
		return nil
	}
	v := &ritornoVista{Ora: prenotazione.Ora, Parte: quandoParte(adesso), PCAcceso: testoPCAcceso,
		Parola: tornaindietro.Parola, RottaPrenota: rottaRitornoStanotte, RottaAnnulla: rottaRitornoAnnulla, Annullabile: true}
	if p.Decaduta != nil {
		v.Decaduta = fmt.Sprintf("%s (il %s). Non si torna indietro: se serve ancora, va prenotato di nuovo.",
			strings.TrimRight(p.Decaduta.Motivo, "."), quando(p.Decaduta.Quando))
		return v
	}
	v.Prenotato = fmt.Sprintf("ritorno dalla versione %s alla %s", p.Versione, p.DiPrima)
	v.Chi = fmt.Sprintf("prenotato da %s il %s", p.Utente, quando(p.Quando))
	if t := p.UltimoTentativo; t != nil {
		v.NonPartito = fmt.Sprintf("%s (tentativo del %s). La prenotazione resta: si riprova la notte dopo alle %s.",
			strings.TrimRight(t.Motivo, "."), quando(t.Quando), prenotazione.Ora)
	}
	return v
}

// vistaRitornoPagina è la sezione della pagina «Torna alla versione di prima»: il riquadro della prenotazione che c'è e
// il modulo, solo se l'anteprima dice che c'è un aggiornamento da disfare con i conteggi, la prenotazione si legge e
// non ce n'è una valida (di nessuna delle due operazioni). Il marcatore della versione di prima si controlla al POST,
// non qui. nil se non c'è niente da dire.
func vistaRitornoPagina(ap tornaindietro.Anteprima, p *StatoPrenotazione, adesso time.Time) *ritornoVista {
	if p != nil && p.Problema != "" {
		return &ritornoVista{Problema: p.Problema}
	}
	v := vistaRitorno(p, adesso)
	if v == nil {
		v = &ritornoVista{Ora: prenotazione.Ora, Parte: quandoParte(adesso), PCAcceso: testoPCAcceso,
			Parola: tornaindietro.Parola, RottaPrenota: rottaRitornoStanotte, RottaAnnulla: rottaRitornoAnnulla}
	}
	if p.valida() && !p.ritorno() {
		v.Altra = p.Versione
	}
	if ap.Niente == "" && !p.valida() {
		if ap.Conteggi == tornaindietro.ConteggiFatti {
			v.Prenotabile, v.DiPrima, v.Riferimento = true, ap.DiPrima, ap.Riferimento
		} else {
			v.SenzaConteggi = true
		}
	}
	if v.Prenotato == "" && v.Decaduta == "" && v.Altra == "" && !v.Prenotabile && !v.SenzaConteggi {
		return nil
	}
	return v
}

// prenotaRitorno è POST /settings/aggiornamenti/torna-indietro/stanotte.
func (f *facciaWeb) prenotaRitorno(w http.ResponseWriter, r *http.Request) {
	if f.ritorno == nil {
		Errore(w, r)
		return
	}
	st := statoDi(r)
	st.cambiata = true
	if parola, _ := ultimo(r, "parola"); parola != tornaindietro.Parola {
		st.dati.Errore = fmt.Sprintf(msgRitornoParola, tornaindietro.Parola)
		f.vaiA(w, r, rottaTornaIndietro)
		return
	}
	rif, _ := ultimo(r, "riferimento")
	vista, _ := ultimo(r, "di_prima")
	diPrima, presa, err := f.ritorno.Prenota(r.Context(), contestoDi(r), RitornoVisto{Riferimento: rif, DiPrima: vista})
	switch {
	case err == nil:
		st.dati.Info = f.confermaPrenotata("Ritorno alla versione "+diPrima, "il ritorno", presa)
	case errors.Is(err, prenotazione.ErrStatoIncerto):
		st.dati.Errore = f.statoIncerto(err)
	case errors.Is(err, prenotazione.ErrSenzaMarcatore):
		st.dati.Errore = fmt.Sprintf(msgRitornoSenzaMarcatore, tornaindietro.Parola)
	case errors.Is(err, prenotazione.ErrDiPrimaNonVa):
		st.dati.Errore = fmt.Sprintf(msgRitornoDiPrimaNonVa, tornaindietro.Parola)
	case errors.Is(err, prenotazione.ErrAltraOperazione):
		st.dati.Errore = msgRitornoAltra
	case errors.Is(err, prenotazione.ErrGiàPrenotata):
		st.dati.Errore = msgRitornoGià
	case errors.Is(err, prenotazione.ErrNonDisfacibile):
		st.dati.Errore = msgRitornoNonDisfacibile
	case errors.Is(err, prenotazione.ErrInUso):
		st.dati.Errore = msgPrenotaInUso
	case errors.Is(err, prenotazione.ErrIlleggibile):
		st.dati.Errore = msgPrenotaIlleggibile
	default:
		f.registro.Error("ritorno notturno non prenotato", "tipo", fmt.Sprintf("%T", err))
		st.dati.Errore = msgRitornoNonRiuscito
	}
	f.vaiA(w, r, rottaTornaIndietro)
}

// annullaRitorno è POST /settings/aggiornamenti/torna-indietro/stanotte/annulla.
func (f *facciaWeb) annullaRitorno(w http.ResponseWriter, r *http.Request) {
	if f.ritorno == nil {
		Errore(w, r)
		return
	}
	st := statoDi(r)
	switch err := f.ritorno.Annulla(r.Context(), contestoDi(r)); {
	case err == nil:
		st.dati.Info = msgRitornoAnnullato
	case errors.Is(err, prenotazione.ErrStatoIncerto):
		st.dati.Errore = f.statoIncerto(err)
	case errors.Is(err, prenotazione.ErrNessuna):
		st.dati.Errore = msgRitornoNiente
	case errors.Is(err, prenotazione.ErrAltraOperazione):
		st.dati.Errore = msgRitornoAnnullaAltra
	case errors.Is(err, prenotazione.ErrInUso):
		st.dati.Errore = msgPrenotaInUso
	case errors.Is(err, prenotazione.ErrIlleggibile):
		st.dati.Errore = msgPrenotaIlleggibile
	default:
		f.registro.Error("ritorno notturno non annullato", "tipo", fmt.Sprintf("%T", err))
		st.dati.Errore = msgAnnullaNonRiuscito
	}
	st.cambiata = true
	f.vaiA(w, r, rottaTornaIndietro)
}
