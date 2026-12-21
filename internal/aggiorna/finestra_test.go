package aggiorna

import (
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// La regola delle prove: aperto da martedì a domenica 06:30–21:00, lunedì chiuso (come l'orario della D-215 con un
// giorno di chiusura).
func regolaConLunediChiuso() Regola {
	r := Regola{Fasce: []Fascia{{Da: 6*time.Hour + 30*time.Minute, A: 21 * time.Hour}}}
	for g := range r.Giorni {
		r.Giorni[g] = time.Weekday(g) != time.Monday
	}
	return r
}

func aRoma(a, m, g, h, mi, s int) time.Time {
	return time.Date(a, time.Month(m), g, h, mi, s, 0, clock.Roma)
}

// Il margine è 2 ore e 5 minuti: 110 minuti d'attesa massima dell'esito più 15 di rientro (slice 215a, T2).
func TestMargineApertura(t *testing.T) {
	if MargineApertura != 125*time.Minute {
		t.Fatalf("margine %v", MargineApertura)
	}
}

// T2 (slice 215a): si scambia solo a negozio chiuso e con almeno il margine prima della prossima apertura; il rifiuto
// dice quando apre e da quando si potrà rifare. Dicembre 2026: il 15 è martedì, il 21 lunedì.
func TestFinestraDiScambio(t *testing.T) {
	r := regolaConLunediChiuso()
	casi := []struct {
		nome        string
		adesso      time.Time
		si          bool
		apre, dalle time.Time
		dice        string
	}{
		{nome: "sera di un giorno aperto", adesso: aRoma(2026, 12, 15, 22, 0, 0), si: true},
		{nome: "appena chiuso", adesso: aRoma(2026, 12, 15, 21, 0, 0), si: true},
		{nome: "margine esatto", adesso: aRoma(2026, 12, 16, 4, 25, 0), si: true},
		{nome: "un secondo dentro il margine", adesso: aRoma(2026, 12, 16, 4, 25, 1), apre: aRoma(2026, 12, 16, 6, 30, 0),
			dalle: aRoma(2026, 12, 16, 21, 0, 0), dice: "apre mercoledì alle 06:30"},
		{nome: "dentro il margine", adesso: aRoma(2026, 12, 16, 5, 0, 0), apre: aRoma(2026, 12, 16, 6, 30, 0),
			dalle: aRoma(2026, 12, 16, 21, 0, 0), dice: "fra meno di 2 ore e 5 minuti"},
		{nome: "un minuto prima dell'apertura", adesso: aRoma(2026, 12, 16, 6, 29, 59), apre: aRoma(2026, 12, 16, 6, 30, 0),
			dalle: aRoma(2026, 12, 16, 21, 0, 0), dice: "apre mercoledì alle 06:30"},
		{nome: "negozio aperto", adesso: aRoma(2026, 12, 16, 9, 0, 0), dalle: aRoma(2026, 12, 16, 21, 0, 0),
			dice: "il negozio è aperto"},
		{nome: "un minuto prima della chiusura", adesso: aRoma(2026, 12, 16, 20, 59, 0), dalle: aRoma(2026, 12, 16, 21, 0, 0),
			dice: "il negozio è aperto"},
		// Lunedì chiuso: si può tutto il giorno, il margine conta per l'apertura di martedì.
		{nome: "domenica sera prima del lunedì chiuso", adesso: aRoma(2026, 12, 20, 23, 0, 0), si: true},
		{nome: "lunedì chiuso di mattina", adesso: aRoma(2026, 12, 21, 5, 0, 0), si: true},
		{nome: "lunedì chiuso a mezzogiorno", adesso: aRoma(2026, 12, 21, 12, 0, 0), si: true},
		{nome: "notte fra lunedì e martedì, dentro il margine", adesso: aRoma(2026, 12, 22, 4, 26, 0),
			apre: aRoma(2026, 12, 22, 6, 30, 0), dalle: aRoma(2026, 12, 22, 21, 0, 0), dice: "apre martedì alle 06:30"},
		// Il salto all'ora legale (domenica 28/03/2027 alle 02:00 si passa alle 03:00): il margine è tempo vero.
		{nome: "ora legale, margine esatto", adesso: aRoma(2027, 3, 28, 4, 25, 0), si: true},
		{nome: "ora legale, dentro il margine", adesso: aRoma(2027, 3, 28, 4, 26, 0), apre: aRoma(2027, 3, 28, 6, 30, 0),
			dalle: aRoma(2027, 3, 28, 21, 0, 0), dice: "apre domenica alle 06:30"},
		{nome: "ora legale, prima del salto", adesso: aRoma(2027, 3, 28, 1, 30, 0), si: true},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			f := FinestraDiScambio(c.adesso, r, MargineApertura)
			if f.Si != c.si || !f.Apre.Equal(c.apre) || !f.Dalle.Equal(c.dalle) {
				t.Fatalf("finestra %+v, attesi si=%v apre=%v dalle=%v", f, c.si, c.apre, c.dalle)
			}
			if f.Motivo == "" || !strings.Contains(f.Motivo, c.dice) {
				t.Fatalf("motivo %q, atteso che contenga %q", f.Motivo, c.dice)
			}
		})
	}
}

// Con l'orologio sconosciuto o la regola non valida non si scambia e non si sa quando si potrà.
func TestFinestraDiScambioNelDubbio(t *testing.T) {
	if f := FinestraDiScambio(time.Time{}, regolaConLunediChiuso(), MargineApertura); f.Si || !f.Dalle.IsZero() || f.Motivo == "" {
		t.Fatalf("orologio zero: %+v", f)
	}
	if f := FinestraDiScambio(aRoma(2026, 12, 15, 23, 0, 0), Regola{}, MargineApertura); f.Si || !f.Dalle.IsZero() ||
		!strings.Contains(f.Motivo, "regola") {
		t.Fatalf("regola vuota: %+v", f)
	}
}

// Con un margine più lungo della notte non si scambia mai nei giorni aperti: Dalle cade nel giorno chiuso.
func TestFinestraDiScambioMargineLungo(t *testing.T) {
	f := FinestraDiScambio(aRoma(2026, 12, 15, 22, 0, 0), regolaConLunediChiuso(), 10*time.Hour)
	if f.Si || !f.Dalle.Equal(aRoma(2026, 12, 20, 21, 0, 0)) {
		t.Fatalf("finestra %+v", f)
	}
}

// Il testo del momento da cui si potrà rifare.
func TestFraseDalle(t *testing.T) {
	if s := FraseDalle(aRoma(2026, 12, 16, 21, 0, 0)); s != "dalle 21:00 di mercoledì 16/12" {
		t.Fatalf("%q", s)
	}
}

// Il margine è tempo vero, non ora d'orologio: domenica 28/03/2027 alle 01:30 (ora solare) mancano 5 ore d'orologio
// all'apertura delle 06:30 (ora legale), ma solo 4 di tempo vero (alle 02:00 si salta alle 03:00). Con un margine di
// 5 ore è un rifiuto; con 4 ore esatte si può.
func TestFinestraDiScambioTempoVero(t *testing.T) {
	adesso := aRoma(2027, 3, 28, 1, 30, 0)
	if f := FinestraDiScambio(adesso, regolaConLunediChiuso(), 5*time.Hour); f.Si || !f.Apre.Equal(aRoma(2027, 3, 28, 6, 30, 0)) {
		t.Fatalf("5 ore: %+v", f)
	}
	if f := FinestraDiScambio(adesso, regolaConLunediChiuso(), 4*time.Hour); !f.Si {
		t.Fatalf("4 ore: %+v", f)
	}
}

// Le durate in parole, al singolare e al plurale, con e senza ore o minuti (anche zero).
func TestTestoDurata(t *testing.T) {
	for d, atteso := range map[time.Duration]string{
		0:                             "0 minuti",
		time.Minute:                   "1 minuto",
		45 * time.Minute:              "45 minuti",
		time.Hour:                     "1 ora",
		2 * time.Hour:                 "2 ore",
		time.Hour + time.Minute:       "1 ora e 1 minuto",
		MargineApertura:               "2 ore e 5 minuti",
		10*time.Hour + 59*time.Minute: "10 ore e 59 minuti",
	} {
		if s := TestoDurata(d); s != atteso {
			t.Errorf("TestoDurata(%v) = %q, atteso %q", d, s, atteso)
		}
	}
}

// Con un margine zero (o negativo) a negozio aperto, Dalle è il primo minuto chiuso, non un minuto in cui è aperto.
func TestFinestraDiScambioMargineZero(t *testing.T) {
	for _, m := range []time.Duration{0, -time.Minute} {
		f := FinestraDiScambio(aRoma(2026, 12, 16, 9, 0, 0), regolaConLunediChiuso(), m)
		if f.Si || !f.Dalle.Equal(aRoma(2026, 12, 16, 21, 0, 0)) {
			t.Fatalf("margine %v: %+v", m, f)
		}
	}
}
