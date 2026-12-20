package main

import (
	"flag"
	"io"
	"path/filepath"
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

// Il ritorno (slice 212): l'aiutante rinomina il database di serve e dei comandi della console, e gestrip aggiorna
// aspetta più del tetto dell'aiutante.
func TestDatabaseEAttesaDelloScambio(t *testing.T) {
	if filepath.Join(scambio.CartellaDati, scambio.NomeDatabase) != dbDiDefault {
		t.Fatalf("l'aiutante lavora su %s/%s, il database di default è %s", scambio.CartellaDati, scambio.NomeDatabase, dbDiDefault)
	}
	if tempoAttesaEsito <= scambio.TempoMassimoAiutante {
		t.Fatalf("attesa dell'esito %v non sopra il tetto dell'aiutante %v", tempoAttesaEsito, scambio.TempoMassimoAiutante)
	}
}
