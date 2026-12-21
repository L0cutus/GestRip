package aggiorna

import (
	"fmt"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// MargineApertura è il tempo che deve mancare almeno all'apertura del negozio quando parte uno scambio (gestrip
// aggiorna e gestrip torna-indietro, slice 215a, T2): i 110 minuti dell'attesa massima dell'esito dell'aiutante
// (tempoAttesaEsito in cmd/gestrip) più i 15 del rientro (scambio.TempoAvvio). Così, anche nel caso peggiore, la
// cassa non riapre con GestRip fermo a metà di uno scambio. Un test in cmd/gestrip lo tiene uguale alla somma.
const MargineApertura = 125 * time.Minute

// orizzonteFinestra è fin dove si cerca la prossima finestra buona: più di una settimana, così con qualsiasi regola
// valida c'è almeno una notte o un giorno chiuso.
const orizzonteFinestra = 8 * 24 * time.Hour

// Finestra dice se adesso si può far partire uno scambio (Si) e perché. Se no, Apre è l'apertura troppo vicina
// (zero se il negozio è già aperto o il motivo è un altro) e Dalle il primo minuto da cui si potrà rifare (zero se non
// si sa: orologio sconosciuto o regola non valida).
type Finestra struct {
	Si          bool
	Motivo      string
	Apre, Dalle time.Time
}

// FinestraDiScambio dice se adesso si può far partire uno scambio con la regola dell'orario: il negozio è chiuso
// (FuoriOrario) e non apre prima di adesso+margine. L'apertura si cerca adesso e a ogni minuto intero dopo, fino a
// adesso+margine escluso: le fasce sono in minuti interi e il fuso di Roma ha scarti di ore intere, quindi nessuna
// apertura sfugge. Il margine è tempo vero: nella notte del cambio d'ora conta l'ora che c'è davvero. Nel dubbio
// (orologio zero, regola non valida) la risposta è no, come per FuoriOrario.
func FinestraDiScambio(adesso time.Time, r Regola, margine time.Duration) Finestra {
	fuori, motivo := FuoriOrario(adesso, r)
	if adesso.IsZero() || r.Valida() != nil {
		return Finestra{Motivo: motivo}
	}
	if !fuori {
		return Finestra{Motivo: motivo, Dalle: prossimaFinestra(adesso, r, margine)}
	}
	if apre, ok := primaApertura(adesso, r, margine); ok {
		l := apre.In(clock.Roma)
		return Finestra{Motivo: fmt.Sprintf("il negozio apre %s alle %s, fra meno di %s", nomiGiorni[l.Weekday()],
			l.Format("15:04"), TestoDurata(margine)), Apre: apre, Dalle: prossimaFinestra(adesso, r, margine)}
	}
	return Finestra{Si: true, Motivo: motivo}
}

// primaApertura è il primo minuto intero dopo adesso, prima di adesso+margine, con il negozio aperto.
func primaApertura(adesso time.Time, r Regola, margine time.Duration) (time.Time, bool) {
	fine := adesso.Add(margine)
	for m := adesso.Truncate(time.Minute).Add(time.Minute); m.Before(fine); m = m.Add(time.Minute) {
		if fuori, _ := FuoriOrario(m, r); !fuori {
			return m, true
		}
	}
	return time.Time{}, false
}

// prossimaFinestra è il primo minuto intero dopo adesso da cui il negozio resta chiuso per tutto il margine (zero se
// non c'è entro orizzonteFinestra).
func prossimaFinestra(adesso time.Time, r Regola, margine time.Duration) time.Time {
	k := int((margine + time.Minute - 1) / time.Minute) // i minuti interi in [m, m+margine)
	if k < 1 {
		k = 1
	}
	inizio := adesso.Truncate(time.Minute).Add(time.Minute)
	chiusi := 0
	for i := 0; i < int(orizzonteFinestra/time.Minute); i++ {
		if fuori, _ := FuoriOrario(inizio.Add(time.Duration(i)*time.Minute), r); fuori {
			chiusi++
		} else {
			chiusi = 0
		}
		if chiusi >= k {
			return inizio.Add(time.Duration(i-k+1) * time.Minute)
		}
	}
	return time.Time{}
}

// FraseDalle è «dalle 21:00 di mercoledì 16/12», sull'orologio del negozio.
func FraseDalle(t time.Time) string {
	l := t.In(clock.Roma)
	return "dalle " + l.Format("15:04") + " di " + nomiGiorni[l.Weekday()] + " " + l.Format("02/01")
}

// TestoDurata è una durata in ore e minuti, in parole: «2 ore e 5 minuti», «1 ora», «45 minuti».
func TestoDurata(d time.Duration) string {
	ore, minuti := int(d/time.Hour), int(d%time.Hour/time.Minute)
	parola := func(n int, uno, tanti string) string {
		if n == 1 {
			return "1 " + uno
		}
		return fmt.Sprintf("%d %s", n, tanti)
	}
	switch {
	case ore == 0:
		return parola(minuti, "minuto", "minuti")
	case minuti == 0:
		return parola(ore, "ora", "ore")
	}
	return parola(ore, "ora", "ore") + " e " + parola(minuti, "minuto", "minuti")
}
