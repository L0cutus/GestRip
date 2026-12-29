package db

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// sincronia legge PRAGMA synchronous: 0 OFF, 1 NORMAL, 2 FULL, 3 EXTRA.
func sincronia(t *testing.T, c *sql.DB) int {
	t.Helper()
	var n int
	if err := c.QueryRow(`PRAGMA synchronous`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Voce 80, D-284: una transazione confermata è sul disco. Vale anche per una connessione riaperta (database/sql può
// buttarne una e aprirne un'altra), perciò l'impostazione sta nel DSN e non in un comando dato una volta.
func TestScritturaDurevole(t *testing.T) {
	d, err := Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { chiudi(t, d) })
	if n := sincronia(t, d.Scrittura); n != 2 {
		t.Errorf("synchronous = %d; atteso 2 (FULL)", n)
	}
	// Una tabella temporanea vive quanto la connessione: se non c'è più, la connessione è un'altra.
	if _, err := d.Scrittura.ExecContext(context.Background(), `CREATE TEMP TABLE questa (a)`); err != nil {
		t.Fatal(err)
	}
	d.Scrittura.SetMaxIdleConns(0)
	if n := sincronia(t, d.Scrittura); n != 2 {
		t.Errorf("connessione riaperta: synchronous = %d; atteso 2 (FULL)", n)
	}
	var n int
	if err := d.Scrittura.QueryRow(`SELECT count(*) FROM sqlite_temp_schema`).Scan(&n); err != nil || n != 0 {
		t.Errorf("la connessione non è stata riaperta (%d, %v): la prova non prova niente", n, err)
	}
}

func TestCopiaPerIlRitornoDurevole(t *testing.T) {
	c, err := sql.Open("sqlite", dsnCopiaPerIlRitorno(filepath.Join(t.TempDir(), "copia.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if n := sincronia(t, c); n != 2 {
		t.Errorf("synchronous = %d; atteso 2 (FULL)", n)
	}
}

// reSincronia trova «synchronous(X)» e «synchronous = X», come si scrivono in un DSN o in un PRAGMA.
var reSincronia = regexp.MustCompile(`(?i)synchronous\s*(?:\(|=|%28|%3d)\s*['"]?([a-z0-9]+)`)

// Nessun file del programma o degli strumenti abbassa synchronous: un'apertura nuova con NORMAL o OFF cade qui.
func TestNessunoAbbassaSynchronous(t *testing.T) {
	trovate := 0
	radice := filepath.Join("..", "..")
	err := filepath.WalkDir(radice, func(p string, v fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if v.IsDir() {
			if n := v.Name(); n == ".git" || n == "to-be-deleted-after-use" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range reSincronia.FindAllSubmatch(b, -1) {
			trovate++
			switch strings.ToUpper(string(m[1])) {
			case "FULL", "EXTRA", "2", "3":
			default:
				t.Errorf("%s: %s; una scrittura confermata può sparire con un blackout (D-284)", p, m[0])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if trovate < 3 { // db.go, ritorno.go, importa.go
		t.Errorf("trovate %d impostazioni, attese almeno 3: la ricerca non legge più il codice", trovate)
	}
}
