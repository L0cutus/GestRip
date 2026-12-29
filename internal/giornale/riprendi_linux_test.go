//go:build linux

package giornale

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Riprendi vuole il giornale identico a quello letto prima, non solo lo stesso id.
func TestRiprendi(t *testing.T) {
	dati, o := t.TempDir(), clock.NuovoFinto(time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC))
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	_, err = IniziaConId(l, o, "aggiornamento", "1.0.0", "1.1.0", strings.Repeat("a", 32), []string{"uno", "due"})
	if err := errors.Join(err, l.Rilascia()); err != nil {
		t.Fatal(err)
	}
	letto := Leggi(dati).Reg
	if _, err := Riprendi(l, o, letto); err == nil {
		t.Error("senza lucchetto")
	}
	if l, err = Prendi(dati); err != nil {
		t.Fatal(err)
	}
	diverso := *letto
	diverso.A = "1.2.0"
	if _, err := Riprendi(l, o, &diverso); err == nil {
		t.Error("accettato con un altro arrivo")
	}
	op, err := Riprendi(l, o, letto)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(op.Fine(EsitoRiuscita, ""), l.Rilascia()); err != nil {
		t.Fatal(err)
	}
	if s := Leggi(dati).Stato; s != Riuscita {
		t.Errorf("stato %v", s)
	}
}

// Un'altra prova del lucchetto nello stesso istante non fa sembrare viva un'operazione interrotta.
func TestProvaDelLucchettoCondivisa(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lucchetto")
	f, err := bloccaFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !fileTenuto(p) {
		t.Error("tenuto davvero e non visto")
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	altra, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = altra.Close() }() // solo lettura
	if err := flock(altra, unix.LOCK_SH); err != nil {
		t.Fatal(err)
	}
	if fileTenuto(p) {
		t.Error("una prova scambiata per un'operazione in corso")
	}
}

// TieniOperazioni non crea il file e vale come Prendi: lo stesso lucchetto.
func TestTieniOperazioni(t *testing.T) {
	dati := t.TempDir()
	if _, err := TieniOperazioni(dati); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("senza file: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dati, NomeLucchetto)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("il file è stato creato: %v", err)
	}
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TieniOperazioni(dati); !errors.Is(err, ErrOccupato) {
		t.Errorf("tenuto: %v", err)
	}
	if err := l.Rilascia(); err != nil {
		t.Fatal(err)
	}
	if l, err = TieniOperazioni(dati); err != nil {
		t.Fatal(err)
	}
	if _, err := Prendi(dati); !errors.Is(err, ErrOccupato) || !lucchettoTenuto(dati) {
		t.Errorf("non risulta tenuto: %v", err)
	}
	if err := l.Rilascia(); err != nil || lucchettoTenuto(dati) {
		t.Errorf("non lasciato: %v", err)
	}
}
