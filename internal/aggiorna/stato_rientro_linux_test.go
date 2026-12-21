package aggiorna

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Gli esiti del rientro del torna-indietro (slice 214b, D-225): «rientro-in-corso» e «rientrato» si scrivono e si
// rileggono nel formato 1, con dati_nuovi (la cartella messa da parte, che contiene prima-provata) e riferimento; uno
// stato scritto a mano con questi esiti si legge; sono distinti da tutti gli altri.
func TestEsitiDelRientro(t *testing.T) {
	const (
		dati = "/var/lib/gestrip/messi-da-parte/20261221-023000-0123456789abcdef0123456789abcdef"
		rif  = "ffeeddccbbaa99887766554433221100"
	)
	quando := time.Date(2026, 12, 21, 2, 30, 0, 0, time.UTC)
	for _, e := range []string{EsitoRientroInCorso, EsitoRientrato} {
		p := filepath.Join(t.TempDir(), "stato.json")
		sc := Scambio{Esito: e, Id: idDiProva, Da: "1.3.0", A: "1.2.0", Quando: quando, Messaggio: "prova",
			DatiNuovi: dati, Riferimento: rif}
		if err := RegistraScambio(p, sc); err != nil {
			t.Fatalf("%s: %v", e, err)
		}
		s, presente, err := LeggiStato(p)
		if err != nil || !presente || s.UltimoScambio.Esito != e || s.UltimoScambio.DatiNuovi != dati ||
			s.UltimoScambio.Riferimento != rif {
			t.Fatalf("%s: %+v %v %v", e, s, presente, err)
		}
		b, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(b), `"formato":1,`) || !strings.Contains(string(b), `"esito":"`+e+`"`) {
			t.Fatalf("%s: %s %v", e, b, err)
		}
		// Senza dati_nuovi né riferimento si scrivono lo stesso (il formato non li vuole).
		if err := RegistraScambio(filepath.Join(t.TempDir(), "s.json"), Scambio{Esito: e, Id: idDiProva, Da: "1.3.0",
			A: "1.2.0", Quando: quando}); err != nil {
			t.Fatalf("%s senza campi facoltativi: %v", e, err)
		}
		letto := fileStato(t, strings.Replace(strings.Replace(statoBuono, `"esito":"riuscito"`, `"esito":"`+e+`"`, 1),
			`"messaggio":""`, `"messaggio":"","dati_nuovi":"`+dati+`","riferimento":"`+rif+`"`, 1))
		if s, _, err := LeggiStato(letto); err != nil || s.UltimoScambio.Esito != e || s.UltimoScambio.DatiNuovi != dati {
			t.Fatalf("%s scritto a mano: %+v %v", e, s, err)
		}
	}
	altri := []string{EsitoRiuscito, EsitoFallito, EsitoRitornoInCorso, EsitoRitornato, EsitoFallitoPrima}
	for _, e := range []string{EsitoRientroInCorso, EsitoRientrato} {
		for _, x := range altri {
			if e == x {
				t.Fatalf("%s non distinto", e)
			}
		}
	}
	if EsitoRientroInCorso == EsitoRientrato {
		t.Fatal("esiti del rientro non distinti")
	}
	// Un esito vicino ma sconosciuto resta illeggibile.
	brutto := fileStato(t, strings.Replace(statoBuono, `"esito":"riuscito"`, `"esito":"rientro"`, 1))
	if _, _, err := LeggiStato(brutto); !errors.Is(err, ErrStatoIlleggibile) {
		t.Fatalf("esito sconosciuto letto: %v", err)
	}
}
