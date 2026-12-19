package main

import (
	"flag"
	"io"
	"testing"

	"github.com/L0cutus/gestrip/internal/scambio"
)

// L'aiutante dello scambio (slice 211b) aspetta /healthz sull'indirizzo fisso della faccia interna: deve essere quello
// di default di serve.
func TestIndirizzoDellaSaluteDelloScambio(t *testing.T) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := opzioniDiServe(fs)
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if o.Interna != scambio.IndirizzoSalute {
		t.Fatalf("faccia interna di default %s, l'aiutante dello scambio aspetta %s", o.Interna, scambio.IndirizzoSalute)
	}
}
