package prenotazione

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// Slice 265 (D-261): se cade l'fsync della cartella la scrittura e la rimozione danno errore, ma il file è già cambiato
// (chi chiama deve rimettere quello di prima); vale anche per i byte rimessi.
func TestErroreDopoIlCambio(t *testing.T) {
	file := Percorso(t.TempDir())
	if err := Scrivi(file, valida()); err != nil {
		t.Fatal(err)
	}
	prima, err := LeggiByte(file)
	if err != nil {
		t.Fatal(err)
	}
	vecchia := sincronizzaCartella
	t.Cleanup(func() { sincronizzaCartella = vecchia })
	rotto := errors.New("disco finto rotto")
	sincronizzaCartella = func(string) error { return rotto }
	p := valida()
	p.Versione = "1.6.0"
	if err := Scrivi(file, p); !errors.Is(err, rotto) {
		t.Fatalf("scrivi: %v", err)
	}
	if b, _ := LeggiByte(file); !strings.Contains(string(b), "1.6.0") {
		t.Fatalf("file %q", b)
	}
	if err := ScriviByte(file, prima); !errors.Is(err, rotto) {
		t.Fatalf("rimetti: %v", err)
	}
	if b, _ := LeggiByte(file); string(b) != string(prima) {
		t.Fatalf("file %q", b)
	}
	if err := Togli(file); !errors.Is(err, rotto) {
		t.Fatalf("togli: %v", err)
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file rimasto: %v", err)
	}
}
