package giornale

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Slice 211c, secondo giro (D-220): il lucchetto dell'aggiornamento, tenuto solo da gestrip aggiorna, separato dal
// lucchetto delle operazioni (che tengono anche restore, import, conferma-ripristino e risolvi).
func TestLucchettoAggiornamento(t *testing.T) {
	dati := t.TempDir()
	if AggiornamentoInCorso(dati) {
		t.Fatal("in corso senza lucchetto")
	}
	if _, err := os.Lstat(filepath.Join(dati, NomeLucchettoAggiornamento)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("la sonda ha creato il file")
	}
	l, err := PrendiAggiornamento(dati)
	if err != nil {
		t.Fatal(err)
	}
	if !AggiornamentoInCorso(dati) {
		t.Error("non in corso con il lucchetto preso")
	}
	if _, err := PrendiAggiornamento(dati); !errors.Is(err, ErrOccupato) {
		t.Errorf("seconda presa: %v", err)
	}
	// Il lucchetto delle operazioni è un altro: preso da un altro comando non dice «aggiornamento in corso».
	lo, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(filepath.Join(dati, NomeLucchettoAggiornamento)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("file del lucchetto: %v %v", fi, err)
	}
	if err := l.Rilascia(); err != nil {
		t.Fatal(err)
	}
	if err := l.Rilascia(); err != nil {
		t.Errorf("seconda Rilascia: %v", err)
	}
	if AggiornamentoInCorso(dati) {
		t.Error("in corso con solo il lucchetto delle operazioni")
	}
	_ = lo.Rilascia()
	var nullo *LucchettoAggiornamento
	if err := nullo.Rilascia(); err != nil {
		t.Errorf("Rilascia su nil: %v", err)
	}
}
