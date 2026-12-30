package main

import (
	"errors"
	"flag"
	"io"

	"github.com/L0cutus/gestrip/internal/scambio"
)

// gestrip ricostruisci-stato dalla console (slice 289a, D-292): qui solo le opzioni, il lavoro è in internal/scambio.

var errUsoRicostruisci = errors.New("uso: gestrip " + scambio.ComandoRicostruisci + " [-massimo VERSIONE] [-dati-da-parte NOME] [-conferma " +
	scambio.ParolaRicostruisci + "]   (da root, a servizi fermi; senza -conferma guarda soltanto)")

var errConfermaRicostruisci = errors.New("la parola di conferma è " + scambio.ParolaRicostruisci + ", tutta in maiuscolo: non ho fatto niente")

func opzioniDiRicostruisci(args []string) (scambio.OpzioniRicostruisci, error) {
	var o scambio.OpzioniRicostruisci
	fl := flag.NewFlagSet(scambio.ComandoRicostruisci, flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	fl.StringVar(&o.Massimo, "massimo", "", "la versione più alta mai installata, se quella letta nel file rovinato è sbagliata")
	fl.StringVar(&o.DatiDaParte, "dati-da-parte", "", "quale gruppo di dati messi da parte ricordare, se ce n'è più di uno")
	conferma := fl.String("conferma", "", "la parola "+scambio.ParolaRicostruisci)
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		return scambio.OpzioniRicostruisci{}, errUsoRicostruisci
	}
	if *conferma != "" && *conferma != scambio.ParolaRicostruisci {
		return scambio.OpzioniRicostruisci{}, errConfermaRicostruisci
	}
	o.Conferma = *conferma != ""
	return o, nil
}
