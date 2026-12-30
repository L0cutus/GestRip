package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/scambio"
)

func TestOpzioniDiRicostruisci(t *testing.T) {
	for _, c := range []struct {
		args  []string
		vuole scambio.OpzioniRicostruisci
		err   error
	}{
		{nil, scambio.OpzioniRicostruisci{}, nil},
		{[]string{"-conferma", "RICOSTRUISCI", "-massimo", "1.2.0", "-dati-da-parte", "x"}, scambio.OpzioniRicostruisci{Conferma: true, Massimo: "1.2.0", DatiDaParte: "x"}, nil},
		{[]string{"-conferma", "ricostruisci"}, scambio.OpzioniRicostruisci{}, errConfermaRicostruisci},
		{[]string{"-boh"}, scambio.OpzioniRicostruisci{}, errUsoRicostruisci},
		{[]string{"RICOSTRUISCI"}, scambio.OpzioniRicostruisci{}, errUsoRicostruisci},
	} {
		if o, err := opzioniDiRicostruisci(c.args); o != c.vuole || !errors.Is(err, c.err) {
			t.Errorf("%v: %+v %v", c.args, o, err)
		}
	}
}

// La pagina degli aggiornamenti non chiama «non riuscito» uno stato ricostruito a mano.
func TestUltimoScambioRicostruito(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "stato.json")
	quando := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	if err := aggiorna.ScriviRicostruito(f, "1.0.0", aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: "77777777777777777777777777777777", A: "1.0.0",
		Quando: quando, Messaggio: aggiorna.InizioStatoRicostruito + "x"}); err != nil {
		t.Fatal(err)
	}
	if u := ultimoScambio(f, d); u.Esito != fraseStatoRicostruito || u.Operazione != "" || u.A != "" || !u.Quando.Equal(quando) || u.Problema != "" {
		t.Errorf("%+v", u)
	}
}
