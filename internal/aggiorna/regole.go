package aggiorna

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/versione"
)

// visibile rende visibili i caratteri strani (controllo, bidi) di un testo che arriva da fuori, e lo accorcia.
func visibile(s string) string {
	if len(s) > 64 {
		s = s[:64] + "…"
	}
	q := strconv.QuoteToGraphic(s)
	return strings.ReplaceAll(q[1:len(q)-1], `\"`, `"`)
}

// Ammissibile dice se un pacchetto verificato si può installare sul programma alla versione programma, dato il
// massimo mai installato (dal file di stato, "" se nessuno) e il canale della macchina (aggiornamenti_canale del file
// dell'apparecchio, slice 213, D-223). Le regole, in quest'ordine:
//
//  1. il canale della macchina è stabile o beta; programma, massimo e pacchetto sono versioni valide, e il canale del
//     manifest è quello della sua versione (il commento firmato lo lega già al manifest: pacchetto.Verifica);
//  2. canale: una macchina stabile accetta solo pacchetti stabili, una beta accetta tutti (il canale del programma
//     non conta: un programma beta su una macchina tornata stabile aspetta la stabile);
//  3. il pacchetto è strettamente più nuovo del programma (lo controlla già la 208) e del massimo mai installato;
//  4. il manifest contiene bin/gestrip eseguibile.
//
// Vale per `gestrip aggiorna` da chiavetta, per l'aiutante della 211b e per i download della 213. Un rifiuto è un
// *pacchetto.Rifiuto con il motivo in italiano.
func Ammissibile(programma, massimo, canale string, m pacchetto.Manifest) error {
	if canale != versione.CanaleStabile && canale != versione.CanaleBeta {
		return rifiuta("il canale della macchina «%s» non è valido (%s o %s): niente aggiornamenti", visibile(canale),
			versione.CanaleStabile, versione.CanaleBeta)
	}
	if programma == versione.Sviluppo {
		return rifiuta("programma di sviluppo: niente aggiornamenti")
	}
	vp, ok := analizzaNome(programma)
	if !ok {
		return rifiuta("la versione del programma «%s» non è valida: niente aggiornamenti", visibile(programma))
	}
	var vm versione.V
	if massimo != "" {
		if vm, ok = analizzaNome(massimo); !ok {
			return rifiuta("la versione più alta già installata «%s» non è valida: controlla il file di stato", visibile(massimo))
		}
	}
	vk, ok := analizzaNome(m.Versione)
	if !ok {
		return rifiuta("la versione del pacchetto «%s» non è valida", visibile(m.Versione))
	}
	if m.Canale != vk.Canale() {
		return rifiuta("il canale del manifest «%s» non corrisponde alla versione %s", visibile(m.Canale), vk)
	}
	if canale == versione.CanaleStabile && vk.Canale() == versione.CanaleBeta {
		return rifiuta("la macchina è sul canale stabile: il pacchetto %s è una beta e non si installa", vk)
	}
	switch vk.Confronta(vp) {
	case 0:
		return rifiuta("il programma è già questa versione (%s)", vp)
	case -1:
		return rifiuta("il pacchetto %s è più vecchio del programma %s: non si torna indietro", vk, vp)
	}
	if massimo != "" && vk.Confronta(vm) <= 0 {
		return rifiuta("il pacchetto %s non è più nuovo della versione più alta già installata (%s): non si torna indietro", vk, vm)
	}
	for _, f := range m.File {
		if f.Percorso == "bin/gestrip" && f.Eseguibile {
			return nil
		}
	}
	return rifiuta("il pacchetto non contiene il programma bin/gestrip eseguibile")
}

// Fascia è un intervallo d'apertura nell'ora del negozio (clock.Roma), come distanza dalla mezzanotte: aperto da Da
// compreso ad A escluso. 0 ≤ Da < 24h, 0 < A ≤ 24h, in minuti interi; A = 24h vuol dire «fino a mezzanotte». Con Da > A
// la fascia attraversa la mezzanotte e vale per il giorno in cui comincia: 22:00–02:00 di sabato copre anche la
// domenica fino alle 2, anche se la domenica è chiusa. È la scelta prudente (nella coda il negozio conta come aperto,
// quindi non si aggiorna), confermata dal coordinatore il 18/12/2026 (D-214): «un giorno di chiusura vale tutto intero» qui
// vuol dire che il giorno chiuso non ha fasce sue, non che cancella la coda di quella del giorno prima.
type Fascia struct {
	Da, A time.Duration
}

// Regola è l'orario del negozio. Giorni è indicizzato da time.Weekday (come i giorni d'apertura di D-17 in
// internal/jobs); le stesse fasce valgono per ogni giorno aperto, e un giorno chiuso non ha fasce sue. Nel codice non
// c'è nessuna regola predefinita: la regola vera la decide Stefano e arriva con la 211c.
type Regola struct {
	Giorni [7]bool
	Fasce  []Fascia
}

// Valida dice se la regola è usabile: almeno un giorno aperto, almeno una fascia, ogni fascia nei limiti e non vuota.
func (r Regola) Valida() error {
	aperto := false
	for _, g := range r.Giorni {
		aperto = aperto || g
	}
	if !aperto {
		return errors.New("nessun giorno di apertura")
	}
	if len(r.Fasce) == 0 {
		return errors.New("nessuna fascia oraria di apertura")
	}
	for i, f := range r.Fasce {
		switch {
		case f.Da < 0 || f.Da >= 24*time.Hour:
			return fmt.Errorf("la fascia %d comincia fuori dalla giornata", i+1)
		case f.A <= 0 || f.A > 24*time.Hour:
			return fmt.Errorf("la fascia %d finisce fuori dalla giornata (per «fino a mezzanotte» si usa 24:00)", i+1)
		case f.Da == f.A:
			return fmt.Errorf("la fascia %d è vuota", i+1)
		case f.Da%time.Minute != 0 || f.A%time.Minute != 0:
			return fmt.Errorf("la fascia %d non è in minuti interi", i+1)
		}
	}
	return nil
}

var nomiGiorni = [7]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"}

func orario(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

// FuoriOrario dice se adesso il negozio è chiuso secondo la regola (true: si può aggiornare), con il motivo. Si guarda
// l'ora sull'orologio di Roma: nel giorno del salto di marzo le ore fra 2:00 e 3:00 non esistono (una fascia che
// comincia alle 2:30 comincia di fatto alle 3:00), in quello di ottobre le ore fra 2:00 e 3:00 ci sono due volte e
// valgono tutte e due. Con una regola non valida o un istante zero la risposta è sempre false: nel dubbio non si
// aggiorna.
func FuoriOrario(adesso time.Time, r Regola) (bool, string) {
	if adesso.IsZero() {
		return false, "orario attuale sconosciuto: niente aggiornamento"
	}
	if err := r.Valida(); err != nil {
		return false, "regola dell'orario non valida: " + err.Error()
	}
	l := adesso.In(clock.Roma)
	oggi := l.Weekday()
	ieri := (oggi + 6) % 7
	ora := time.Duration(l.Hour())*time.Hour + time.Duration(l.Minute())*time.Minute +
		time.Duration(l.Second())*time.Second + time.Duration(l.Nanosecond())
	aperto := func(g time.Weekday, f Fascia) (bool, string) {
		return false, fmt.Sprintf("il negozio è aperto (%s %s–%s)", nomiGiorni[g], orario(f.Da), orario(f.A))
	}
	for _, f := range r.Fasce {
		if f.Da < f.A {
			if r.Giorni[oggi] && ora >= f.Da && ora < f.A {
				return aperto(oggi, f)
			}
			continue
		}
		if r.Giorni[oggi] && ora >= f.Da {
			return aperto(oggi, f)
		}
		if r.Giorni[ieri] && ora < f.A {
			return aperto(ieri, f)
		}
	}
	if !r.Giorni[oggi] {
		return true, nomiGiorni[oggi] + " il negozio è chiuso"
	}
	return true, "fuori dalle fasce di apertura di " + nomiGiorni[oggi]
}
