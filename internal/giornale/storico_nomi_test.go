package giornale

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Storico (slice 214) legge solo i nomi giornale-storico-AAAAMMGG-hhmmss[-N].json con una data vera e N da 2 in su:
// un file con un altro nome non conta, anche se dentro c'è un giornale valido.
func TestStoricoSoloNomiValidi(t *testing.T) {
	dati := t.TempDir()
	o := clock.NuovoFinto(time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC))
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	for _, nome := range []string{"primo", "secondo"} {
		op, err := Inizia(l, o, nome, "1.0.0", "1.1.0", []string{"p"})
		if err != nil {
			t.Fatal(err)
		}
		if err := op.Fine(EsitoRiuscita, ""); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Storico(dati)
	if err != nil || len(s) != 1 {
		t.Fatalf("storico %v %v", s, err)
	}
	trovati, err := filepath.Glob(filepath.Join(dati, prefissoStorico+"*.json"))
	if err != nil || len(trovati) != 1 {
		t.Fatalf("storici %v %v", trovati, err)
	}
	valido, err := os.ReadFile(trovati[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, nome := range []string{
		prefissoStorico + "20261216-210000-1.json", // numero 1: il primo non ha suffisso
		prefissoStorico + "20261216-2100002.json",  // numero senza trattino
		prefissoStorico + "20261399-210000.json",   // data che non esiste
		prefissoStorico + "20261216-210000-x.json", // numero che non è un numero
	} {
		if err := os.WriteFile(filepath.Join(dati, nome), valido, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := Storico(dati); err != nil || len(s) != 1 {
		t.Fatalf("nomi non validi letti come storico: %d voci, %v", len(s), err)
	}
}
