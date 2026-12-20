package aggiorna

import (
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

func manifestCon(ver string, file ...pacchetto.VoceFile) pacchetto.Manifest {
	canale := "stabile"
	if strings.Contains(ver, "-beta.") {
		canale = "beta"
	}
	if file == nil {
		file = []pacchetto.VoceFile{{Percorso: "bin/gestrip", Dimensione: 1, Eseguibile: true}}
	}
	return pacchetto.Manifest{Formato: 1, Versione: ver, Canale: canale, File: file}
}

func TestAmmissibile(t *testing.T) {
	casi := []struct {
		canale, programma, massimo, pacchetto, atteso string // atteso "" = ammesso
	}{
		// Macchina stabile: solo pacchetti stabili.
		{"stabile", "1.2.0", "", "1.3.0", ""},
		{"stabile", "1.2.0", "1.2.0", "1.3.0", ""},
		{"stabile", "1.2.0", "1.2.9", "1.3.0", ""},
		{"stabile", "1.2.0", "", "1.2.0", "il programma è già questa versione (1.2.0)"},
		{"stabile", "1.2.0", "", "1.1.0", "il pacchetto 1.1.0 è più vecchio del programma 1.2.0"},
		{"stabile", "1.2.0", "1.3.0", "1.3.0", "il pacchetto 1.3.0 non è più nuovo della versione più alta già installata (1.3.0)"},
		{"stabile", "1.2.0", "1.4.0", "1.3.0", "il pacchetto 1.3.0 non è più nuovo della versione più alta già installata (1.4.0)"},
		{"stabile", "1.2.0", "1.3.0-beta.2", "1.3.0", ""},
		{"stabile", "1.2.0", "", "1.3.0-beta.1", "la macchina è sul canale stabile: il pacchetto 1.3.0-beta.1 è una beta e non si installa"},
		{"stabile", "1.2.0", "1.4.0", "1.3.0-beta.1", "la macchina è sul canale stabile"},
		// Un programma beta su una macchina tornata stabile: solo la stabile.
		{"stabile", "1.3.0-beta.1", "", "1.3.0-beta.2", "la macchina è sul canale stabile"},
		{"stabile", "1.3.0-beta.1", "", "1.3.0", ""},
		// Macchina beta: beta e stabili, anche da un programma stabile.
		{"beta", "1.2.0", "", "1.3.0-beta.1", ""},
		{"beta", "1.2.0", "", "1.3.0", ""},
		{"beta", "1.3.0-beta.1", "", "1.3.0-beta.2", ""},
		{"beta", "1.3.0-beta.1", "", "1.3.0", ""},
		{"beta", "1.3.0-beta.1", "1.3.0-beta.1", "1.3.0-beta.2", ""},
		{"beta", "1.3.0-beta.2", "", "1.3.0-beta.2", "il programma è già questa versione (1.3.0-beta.2)"},
		{"beta", "1.3.0-beta.2", "", "1.3.0-beta.1", "più vecchio del programma"},
		{"beta", "1.3.0-beta.1", "1.3.0-beta.5", "1.3.0-beta.3", "non è più nuovo della versione più alta già installata (1.3.0-beta.5)"},
		{"beta", "1.3.0-beta.1", "1.3.0", "1.3.0", "non è più nuovo della versione più alta già installata (1.3.0)"},
		{"beta", "1.3.0", "", "1.3.0-beta.9", "più vecchio del programma"},
		// Canale della macchina sconosciuto: niente aggiornamenti.
		{"", "1.2.0", "", "1.3.0", "il canale della macchina «» non è valido"},
		{"nightly", "1.2.0", "", "1.3.0", "il canale della macchina «nightly» non è valido"},
		// Programma e massimo non validi.
		{"stabile", "sviluppo", "", "1.3.0", "programma di sviluppo: niente aggiornamenti"},
		{"stabile", "1.2", "", "1.3.0", "la versione del programma «1.2» non è valida"},
		{"stabile", "1.2.0", "boh", "1.3.0", "la versione più alta già installata «boh» non è valida"},
		{"stabile", "1.2.0", "", "1.3", "la versione del pacchetto «1.3» non è valida"},
	}
	for _, c := range casi {
		err := Ammissibile(c.programma, c.massimo, c.canale, manifestCon(c.pacchetto))
		chi := c.canale + ":" + c.programma + "/" + c.massimo + "/" + c.pacchetto
		if c.atteso == "" {
			if err != nil {
				t.Errorf("%s: rifiutato: %v", chi, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: ammesso, atteso %q", chi, c.atteso)
			continue
		}
		rifiutoCon(t, err, c.atteso)
	}
}

func TestAmmissibileCanaleDelManifest(t *testing.T) {
	m := manifestCon("1.3.0")
	m.Canale = "beta"
	rifiutoCon(t, Ammissibile("1.3.0-beta.1", "", "beta", m), "il canale del manifest «beta» non corrisponde alla versione 1.3.0")
}

func TestAmmissibileServeGestrip(t *testing.T) {
	casi := map[string][]pacchetto.VoceFile{
		"manca":          {{Percorso: "bin/llama-server", Dimensione: 1, Eseguibile: true}},
		"non eseguibile": {{Percorso: "bin/gestrip", Dimensione: 1, Eseguibile: false}},
		"altrove":        {{Percorso: "gestrip", Dimensione: 1, Eseguibile: true}},
	}
	for nome, file := range casi {
		t.Run(nome, func(t *testing.T) {
			rifiutoCon(t, Ammissibile("1.2.0", "", "stabile", manifestCon("1.3.0", file...)),
				"il pacchetto non contiene il programma bin/gestrip eseguibile")
		})
	}
}

// roma è un istante nell'ora di Roma.
func roma(a int, m time.Month, g, h, min, s int) time.Time {
	return time.Date(a, m, g, h, min, s, 0, clock.Roma)
}

func ore(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }

// martedìSabato è una regola di prova: martedì–sabato, 9:00–13:00 e 15:30–19:30.
var martedìSabato = Regola{
	Giorni: [7]bool{time.Tuesday: true, time.Wednesday: true, time.Thursday: true, time.Friday: true, time.Saturday: true},
	Fasce:  []Fascia{{Da: ore(9, 0), A: ore(13, 0)}, {Da: ore(15, 30), A: ore(19, 30)}},
}

func tuttiIGiorni(fasce ...Fascia) Regola {
	return Regola{Giorni: [7]bool{true, true, true, true, true, true, true}, Fasce: fasce}
}

func TestFuoriOrario(t *testing.T) {
	// Dicembre 2026: il 14 è lunedì, il 15 martedì, il 19 sabato, il 20 domenica.
	sabatoNotte := Regola{Giorni: [7]bool{time.Saturday: true}, Fasce: []Fascia{{Da: ore(22, 0), A: ore(2, 0)}}}
	casi := []struct {
		nome   string
		adesso time.Time
		regola Regola
		fuori  bool
		motivo string
	}{
		{"lunedì chiuso nell'ora di una fascia", roma(2026, 12, 14, 10, 0, 0), martedìSabato, true, "lunedì il negozio è chiuso"},
		{"domenica chiusa", roma(2026, 12, 20, 12, 0, 0), martedìSabato, true, "domenica il negozio è chiuso"},
		{"martedì in fascia", roma(2026, 12, 15, 10, 0, 0), martedìSabato, false, "il negozio è aperto (martedì 09:00–13:00)"},
		{"martedì all'apertura esatta", roma(2026, 12, 15, 9, 0, 0), martedìSabato, false, "09:00–13:00"},
		{"martedì un attimo prima", roma(2026, 12, 15, 8, 59, 59), martedìSabato, true, "fuori dalle fasce di apertura di martedì"},
		{"martedì alla chiusura esatta", roma(2026, 12, 15, 13, 0, 0), martedìSabato, true, "fuori dalle fasce"},
		{"martedì pausa pranzo", roma(2026, 12, 15, 14, 0, 0), martedìSabato, true, "fuori dalle fasce"},
		{"martedì pomeriggio", roma(2026, 12, 15, 19, 29, 59), martedìSabato, false, "15:30–19:30"},
		{"martedì sera", roma(2026, 12, 15, 23, 0, 0), martedìSabato, true, "fuori dalle fasce"},
		{"martedì mezzanotte", roma(2026, 12, 15, 0, 0, 0), martedìSabato, true, "fuori dalle fasce"},
		{"istante in UTC", time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC), martedìSabato, false, "09:00–13:00"},
		// Fascia che attraversa la mezzanotte: vale per il giorno in cui comincia, anche se il giorno dopo è chiuso.
		{"sabato prima della fascia notturna", roma(2026, 12, 19, 21, 59, 59), sabatoNotte, true, "fuori dalle fasce"},
		{"sabato nella fascia notturna", roma(2026, 12, 19, 22, 0, 0), sabatoNotte, false, "sabato 22:00–02:00"},
		{"sabato un attimo prima di mezzanotte", time.Date(2026, 12, 19, 23, 59, 59, 999999999, clock.Roma), sabatoNotte, false, "22:00–02:00"},
		{"domenica a mezzanotte, coda del sabato", roma(2026, 12, 20, 0, 0, 0), sabatoNotte, false, "sabato 22:00–02:00"},
		{"domenica all'una, coda del sabato", roma(2026, 12, 20, 1, 0, 0), sabatoNotte, false, "sabato 22:00–02:00"},
		{"domenica alle due", roma(2026, 12, 20, 2, 0, 0), sabatoNotte, true, "domenica il negozio è chiuso"},
		{"sabato all'una: il venerdì è chiuso", roma(2026, 12, 19, 1, 0, 0), sabatoNotte, true, "fuori dalle fasce"},
		{"fino a mezzanotte", roma(2026, 12, 15, 23, 59, 59), tuttiIGiorni(Fascia{Da: ore(20, 0), A: 24 * time.Hour}), false, "20:00–24:00"},
		{"mezzanotte dopo fino a mezzanotte", roma(2026, 12, 16, 0, 0, 0), tuttiIGiorni(Fascia{Da: ore(20, 0), A: 24 * time.Hour}), true, "fuori dalle fasce"},
		// Ora legale, 29/03/2026 (domenica): alle 2:00 si passa alle 3:00, le 2:xx non esistono.
		{"marzo prima del salto", time.Date(2026, 3, 29, 0, 59, 59, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(2, 30), A: ore(4, 0)}), true, "fuori dalle fasce"},
		{"marzo dopo il salto", time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(2, 30), A: ore(4, 0)}), false, "02:30–04:00"},
		{"marzo fascia notturna che finisce nell'ora che non c'è", time.Date(2026, 3, 29, 0, 59, 59, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(22, 0), A: ore(2, 30)}), false, "sabato 22:00–02:30"},
		{"marzo fascia notturna dopo il salto", time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(22, 0), A: ore(2, 30)}), true, "fuori dalle fasce"},
		// Ora solare, 25/10/2026 (domenica): alle 3:00 si torna alle 2:00, le 2:xx ci sono due volte.
		{"ottobre prima volta delle 2:30", time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(2, 0), A: ore(3, 0)}), false, "02:00–03:00"},
		{"ottobre seconda volta delle 2:30", time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(2, 0), A: ore(3, 0)}), false, "02:00–03:00"},
		{"ottobre alle 3:00 dopo il ritorno", time.Date(2026, 10, 25, 2, 0, 0, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(2, 0), A: ore(3, 0)}), true, "fuori dalle fasce"},
		{"ottobre all'1:59 la prima volta", time.Date(2026, 10, 24, 23, 59, 0, 0, time.UTC), tuttiIGiorni(Fascia{Da: ore(2, 0), A: ore(3, 0)}), true, "fuori dalle fasce"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			fuori, motivo := FuoriOrario(c.adesso, c.regola)
			if fuori != c.fuori || !strings.Contains(motivo, c.motivo) {
				t.Fatalf("FuoriOrario(%v) = %v %q, atteso %v con %q", c.adesso.In(clock.Roma), fuori, motivo, c.fuori, c.motivo)
			}
		})
	}
}

// Una regola che non vale non dà mai «fuori orario»: nel dubbio non si aggiorna.
func TestFuoriOrarioRegolaNonValida(t *testing.T) {
	adesso := roma(2026, 12, 14, 10, 0, 0) // lunedì
	casi := map[string]Regola{
		"vuota":           {},
		"senza fasce":     {Giorni: martedìSabato.Giorni},
		"senza giorni":    {Fasce: martedìSabato.Fasce},
		"fascia vuota":    tuttiIGiorni(Fascia{Da: ore(9, 0), A: ore(9, 0)}),
		"inizio negativo": tuttiIGiorni(Fascia{Da: -time.Minute, A: ore(9, 0)}),
		"inizio a 24":     tuttiIGiorni(Fascia{Da: 24 * time.Hour, A: ore(9, 0)}),
		"fine oltre 24":   tuttiIGiorni(Fascia{Da: ore(9, 0), A: 24*time.Hour + time.Minute}),
		"fine a zero":     tuttiIGiorni(Fascia{Da: ore(9, 0), A: 0}),
	}
	for nome, r := range casi {
		t.Run(nome, func(t *testing.T) {
			if err := r.Valida(); err == nil {
				t.Fatal("regola accettata")
			}
			fuori, motivo := FuoriOrario(adesso, r)
			if fuori || !strings.Contains(motivo, "regola dell'orario non valida") {
				t.Fatalf("%v %q", fuori, motivo)
			}
		})
	}
	if fuori, motivo := FuoriOrario(time.Time{}, martedìSabato); fuori || !strings.Contains(motivo, "orario") {
		t.Fatalf("istante zero: %v %q", fuori, motivo)
	}
	if err := martedìSabato.Valida(); err != nil {
		t.Fatal(err)
	}
}
