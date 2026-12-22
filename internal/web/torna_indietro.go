package web

// La pagina «Torna alla versione di prima» (slice 215a, T5.3, D-228), solo Go, solo il titolare, in sola lettura:
//   - GET /settings/aggiornamenti/torna-indietro: versione di adesso e di prima, inizio dell'aggiornamento da disfare,
//     cosa finirebbe messo da parte (conteggi per tipo e eventi del registro dopo l'aggiornamento), la cartella
//     prevista, gli avvisi della D-171 (login di tutti, link dati dopo l'aggiornamento), se adesso si potrebbe fare
//     (finestra oraria con il margine prima dell'apertura) e il comando per il tecnico. È una sottopagina della futura
//     pagina «Aggiornamenti» (216b), che la collegherà;
//   - l'anteprima la calcola serve (TornaIndietro) solo quando il titolare apre la pagina, con un tempo massimo per i
//     conteggi: nessun lavoro in sottofondo, niente scritto sul disco o nel database, nessuna richiesta all'aiutante,
//     nessuna riga del registro;
//   - dalla 215b (D-231) la sezione «Torna indietro stanotte» (ritorno_notte.go): il pulsante con la parola, che
//     prenota il ritorno per la notte, e il riquadro della prenotazione; senza RitornoNotte la pagina guarda soltanto
//     e il ritorno lo fa il tecnico dalla console.

import (
	"context"
	"fmt"
	"net/http"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// TornaIndietro è l'anteprima del torna-indietro di serve (cmd/gestrip, anteprimaDiServe).
type TornaIndietro interface {
	Anteprima(ctx context.Context) tornaindietro.Anteprima
}

const rottaTornaIndietro = "/settings/aggiornamenti/torna-indietro"

// datiTornaIndietro è la pagina.
type datiTornaIndietro struct {
	// NonDisponibile: serve non ha l'anteprima (copia isolata).
	NonDisponibile bool
	Adesso, Niente string
	DiPrima        string
	// Iniziato è l'inizio dell'aggiornamento da disfare, «15/12/2026 alle 22:00» (anche nell'avviso dei link, come la
	// console).
	Iniziato string
	// Margine è aggiorna.MargineApertura in parole.
	Margine              string
	MessiDaParte         string
	Voci                 []voceTornaIndietro
	EventiDopo           int64
	Scaduti, NonRiusciti bool
	// CopiaCambiata: la copia di prima è cambiata durante i conteggi (slice 223).
	CopiaCambiata bool
	SiPuo         bool
	Motivo, Dalle string
	Comando       string
	// Notte è la sezione «Torna indietro stanotte» (215b); nil: niente sezione, si guarda soltanto.
	Notte *ritornoVista
}

// voceTornaIndietro è una riga di «cosa si perde».
type voceTornaIndietro struct {
	Cosa          string
	Adesso, Prima int64
	Differenza    string
}

// differenza è la differenza in parole: «5 in più», «1 in meno», «nessuna differenza».
func differenza(v tornaindietro.Voce) string {
	switch d := v.Differenza(); {
	case d > 0:
		return fmt.Sprintf("%d in più", d)
	case d < 0:
		return fmt.Sprintf("%d in meno", -d)
	}
	return "nessuna differenza"
}

// datiDelTornaIndietro prepara la pagina dall'anteprima.
func datiDelTornaIndietro(ap tornaindietro.Anteprima) datiTornaIndietro {
	d := datiTornaIndietro{Adesso: ap.Adesso, Niente: ap.Niente}
	if ap.Niente != "" {
		return d
	}
	d.DiPrima, d.MessiDaParte, d.Comando = ap.DiPrima, ap.MessiDaParte, ap.Comando
	d.Iniziato, d.Margine = clock.Formatta(ap.Iniziato, "02/01/2006 alle 15:04"), aggiorna.TestoDurata(aggiorna.MargineApertura)
	switch ap.Conteggi {
	case tornaindietro.ConteggiScaduti:
		d.Scaduti = true
	case tornaindietro.ConteggiNonRiusciti:
		d.NonRiusciti = true
	case tornaindietro.ConteggiCopiaCambiata:
		d.CopiaCambiata = true
	default:
		for _, v := range ap.Perdite.Voci {
			d.Voci = append(d.Voci, voceTornaIndietro{Cosa: v.Cosa, Adesso: v.Adesso, Prima: v.Prima, Differenza: differenza(v)})
		}
		d.EventiDopo = ap.Perdite.EventiDopo
	}
	d.SiPuo, d.Motivo = ap.Finestra.Si, ap.Finestra.Motivo
	if !ap.Finestra.Si && !ap.Finestra.Dalle.IsZero() {
		d.Dalle = aggiorna.FraseDalle(ap.Finestra.Dalle)
	}
	return d
}

// paginaTornaIndietro è GET /settings/aggiornamenti/torna-indietro.
func (f *facciaWeb) paginaTornaIndietro(w http.ResponseWriter, r *http.Request) {
	d := datiTornaIndietro{NonDisponibile: true}
	if f.tornaIndietro != nil {
		ap := f.tornaIndietro.Anteprima(r.Context())
		d = datiDelTornaIndietro(ap)
		if f.ritorno != nil {
			d.Notte = vistaRitornoPagina(ap, f.ritorno.Stato(r.Context()), f.orologio.Adesso())
		}
	}
	f.mostraConInfo(w, r, "torna_indietro", http.StatusOK, "", "", d)
}

// registraTornaIndietro registra la pagina e, dalla 215b, le due azioni del ritorno prenotato (solo il titolare).
func (f *facciaWeb) registraTornaIndietro(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET "+rottaTornaIndietro, soloTitolare, f.paginaTornaIndietro)
	f.rotta(mux, "POST "+rottaRitornoStanotte, soloTitolare, f.prenotaRitorno)
	f.rotta(mux, "POST "+rottaRitornoAnnulla, soloTitolare, f.annullaRitorno)
}
