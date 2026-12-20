package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// `gestrip copia-per-il-ritorno ID` (slice 212): la lancia l'aiutante con il binario vecchio, come utente del servizio,
// a servizio fermo. Copia in scambio-prima/<id>/gestrip.db (cartelle 0700, file 0600), chiave del server rinnovata
// nella copia (D-171), originale intatto.
func TestCopiaPerIlRitorno(t *testing.T) {
	dbp := databaseVuoto(t)
	dati := filepath.Dir(dbp)
	d, err := db.Apri(dbp)
	if err != nil {
		t.Fatal(err)
	}
	prima, err := d.ChiaveServer(context.Background(), clock.Sistema{})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	if err := comandoCopiaPerIlRitorno(context.Background(), []string{idAggiorna}, dati, clock.NuovoFinto(oraChiusa)); err != nil {
		t.Fatal(err)
	}
	cartella := filepath.Join(dati, scambio.CartellaCopie, idAggiorna)
	for _, c := range []string{filepath.Dir(cartella), cartella} {
		if st, err := os.Lstat(c); err != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
			t.Fatalf("cartella %s: %v %v", c, st, err)
		}
	}
	copia := filepath.Join(cartella, scambio.NomeDatabase)
	if st, err := os.Lstat(copia); err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
		t.Fatalf("copia: %v %v", st, err)
	}
	if voci, _ := os.ReadDir(cartella); len(voci) != 1 {
		t.Fatalf("nella cartella della copia: %v", voci)
	}
	leggiChiave := func(p string) []byte {
		c, err := sql.Open("sqlite", db.URIDi(p)+"?mode=ro")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		var k []byte
		if err := c.QueryRow(`SELECT valore FROM segreti WHERE nome = 'chiave_server'`).Scan(&k); err != nil {
			t.Fatal(err)
		}
		return k
	}
	if bytes.Equal(leggiChiave(copia), prima) || !bytes.Equal(leggiChiave(dbp), prima) {
		t.Fatal("chiave non rinnovata nella copia o cambiata nell'originale")
	}
	// Una seconda copia con lo stesso id: rifiutata, quella di prima resta.
	if err := comandoCopiaPerIlRitorno(context.Background(), []string{idAggiorna}, dati, clock.Sistema{}); err == nil {
		t.Fatal("seconda copia con lo stesso id")
	}
	if _, err := os.Lstat(copia); err != nil {
		t.Fatal(err)
	}
}

func TestCopiaPerIlRitornoRifiuti(t *testing.T) {
	casi := []struct {
		nome    string
		args    []string
		prepara func(t *testing.T, dati string)
		root    bool
		atteso  string
	}{
		{nome: "root", root: true, atteso: "root"},
		{nome: "senza id", args: []string{}, atteso: "uso"},
		{nome: "due argomenti", args: []string{idAggiorna, "x"}, atteso: "uso"},
		{nome: "id non valido", args: []string{"../../etc"}, atteso: "uso"},
		{nome: "database assente", prepara: func(t *testing.T, dati string) {
			if err := os.Remove(filepath.Join(dati, scambio.NomeDatabase)); err != nil {
				t.Fatal(err)
			}
		}, atteso: "database"},
		{nome: "database collegamento", prepara: func(t *testing.T, dati string) {
			db := filepath.Join(dati, scambio.NomeDatabase)
			if err := os.Rename(db, db+".vero"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(db+".vero", db); err != nil {
				t.Fatal(err)
			}
		}, atteso: "database"},
		{nome: "cartella delle copie collegamento", prepara: func(t *testing.T, dati string) {
			if err := os.Symlink(t.TempDir(), filepath.Join(dati, scambio.CartellaCopie)); err != nil {
				t.Fatal(err)
			}
		}, atteso: scambio.CartellaCopie},
		{nome: "cartella dell'id già presente", prepara: func(t *testing.T, dati string) {
			if err := os.MkdirAll(filepath.Join(dati, scambio.CartellaCopie, idAggiorna), 0o700); err != nil {
				t.Fatal(err)
			}
		}, atteso: "c'è già"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dati := filepath.Dir(databaseVuoto(t))
			if c.prepara != nil {
				c.prepara(t, dati)
			}
			if c.root {
				vero := uidEffettivo
				uidEffettivo = func() int { return 0 }
				defer func() { uidEffettivo = vero }()
			}
			args := c.args
			if args == nil {
				args = []string{idAggiorna}
			}
			err := comandoCopiaPerIlRitorno(context.Background(), args, dati, clock.Sistema{})
			if err == nil || !strings.Contains(err.Error(), c.atteso) {
				t.Fatalf("errore %v, atteso con %q", err, c.atteso)
			}
			// Un rifiuto per il database viene prima di creare le cartelle delle copie.
			if c.atteso == "database" {
				if _, err := os.Lstat(filepath.Join(dati, scambio.CartellaCopie)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("cartella delle copie creata: %v", err)
				}
			}
			if c.nome == "database assente" {
				if _, err := os.Lstat(filepath.Join(dati, scambio.NomeDatabase)); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("database creato")
				}
			}
		})
	}
}
