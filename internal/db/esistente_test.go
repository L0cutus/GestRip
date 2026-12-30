package db

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Un database che manca non nasce né con ApriEsistente né quando il pool riapre lo scrittore (slice 290, D-293).
func TestDatabaseCheMancaNonNasce(t *testing.T) {
	p := filepath.Join(t.TempDir(), "gestrip.db")
	assente := func() {
		t.Helper()
		if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("il file c'è: %v", err)
		}
	}
	if d, err := ApriEsistente(p); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%v %v", d, err)
	}
	assente()
	for _, apri := range []func(string) (*DB, error){Apri, ApriEsistente} { // la prima lo crea
		d, err := apri(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Scrittura.Exec(`CREATE TABLE IF NOT EXISTS x (a)`); err != nil {
			t.Fatal(err)
		}
		if err := d.Chiudi(); err != nil {
			t.Fatal(err)
		}
	}
	d, err := ApriEsistente(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	for _, s := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(p + s); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	d.Scrittura.SetMaxIdleConns(-1) // chiude quella ferma: la prossima è per forza nuova
	if _, err := d.Scrittura.Exec(`INSERT INTO x VALUES (1)`); err == nil || !strings.Contains(err.Error(), "unable to open") {
		t.Errorf("la riapertura: %v", err)
	}
	assente()
}
