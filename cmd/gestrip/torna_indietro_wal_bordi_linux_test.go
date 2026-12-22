package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/scambio"
)

// Slice 223, terzo giro: i bordi di copiaDiPrimaNonInWAL.

// fileConIntestazione scrive in una cartella nuova un file con l'intestazione di un database in journal classico.
func fileConIntestazione(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), scambio.NomeDatabase)
	b := append([]byte("SQLite format 3\x00"), 1, 0, 1, 1)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// M12: il percorso è un collegamento al file vero, fi è il Lstat del file vero: non si segue (O_NOFOLLOW), errore.
func TestCopiaDiPrimaNonInWALNonSegueICollegamenti(t *testing.T) {
	vero := fileConIntestazione(t)
	fi, err := os.Lstat(vero)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), scambio.NomeDatabase)
	if err := os.Symlink(vero, link); err != nil {
		t.Fatal(err)
	}
	if err := copiaDiPrimaNonInWAL(link, fi); err == nil {
		t.Fatal("collegamento seguito")
	}
	// Il file vero con il suo Lstat passa.
	if err := copiaDiPrimaNonInWAL(vero, fi); err != nil {
		t.Fatal(err)
	}
}

// M13: il FileInfo di un altro file (stessa intestazione): «cambiata durante il controllo».
func TestCopiaDiPrimaNonInWALAltroFile(t *testing.T) {
	f := fileConIntestazione(t)
	altro, err := os.Lstat(fileConIntestazione(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := copiaDiPrimaNonInWAL(f, altro); err == nil || !strings.Contains(err.Error(), "cambiata durante il controllo") {
		t.Fatalf("%v", err)
	}
}
