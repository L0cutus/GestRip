package giornale

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Storico (slice 214): le operazioni conservate, dalla più recente alla più vecchia, anche con la stessa ora (il
// numero del nome fa da ordine); un file storico rovinato è un errore; i nomi che non sono storici non contano.
func TestStorico(t *testing.T) {
	dati := t.TempDir()
	o := clock.NuovoFinto(time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC))
	if s, err := Storico(dati); err != nil || len(s) != 0 {
		t.Fatalf("vuoto: %v %v", s, err)
	}
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	for i, nome := range []string{"primo", "secondo", "terzo", "quarto"} {
		if i == 2 {
			o.Imposta(time.Date(2026, 12, 16, 21, 0, 0, 0, time.UTC))
		}
		op, err := Inizia(l, o, nome, "1.0.0", "1.1.0", []string{"p"})
		if err != nil {
			t.Fatal(err)
		}
		if err := op.Fine(EsitoRiuscita, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dati, "giornale-storico-x.txt"), []byte("altro"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Storico(dati)
	if err != nil {
		t.Fatal(err)
	}
	var nomi []string
	for _, r := range s {
		nomi = append(nomi, r.Operazione)
	}
	if len(nomi) != 3 || nomi[0] != "terzo" || nomi[1] != "secondo" || nomi[2] != "primo" {
		t.Fatalf("ordine %v", nomi)
	}
	if err := os.WriteFile(filepath.Join(dati, "giornale-storico-20261216-220000.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Storico(dati); err == nil {
		t.Fatal("storico rovinato accettato")
	}
}
