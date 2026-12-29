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
	d.Scrittura.SetMaxIdleConns(0) // chiude quella libera
	c, err := d.Scrittura.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var temporanee, n int
	if err := c.QueryRowContext(context.Background(), `SELECT count(*) FROM sqlite_temp_schema`).Scan(&temporanee); err != nil || temporanee != 0 {
		t.Fatalf("la connessione non è stata riaperta (%d, %v): la prova non prova niente", temporanee, err)
	}
	if err := c.QueryRowContext(context.Background(), `PRAGMA synchronous`).Scan(&n); err != nil || n != 2 {
		t.Errorf("connessione riaperta: synchronous = %d, %v; atteso 2 (FULL)", n, err)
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

var (
	// reNomina trova chi nomina l'impostazione: synchronous, o le scorciatoie _sync e _synchronous del driver nel DSN.
	reNomina = regexp.MustCompile(`(?i)synchronous|_sync\b`)
	// reAlta è l'unica forma ammessa: il valore scritto per intero accanto al nome, FULL o EXTRA.
	reAlta = regexp.MustCompile(`(?i)^(synchronous|_sync)\s*(\(|=)\s*(FULL|EXTRA|2|3)\b`)
)

// Nessun file del programma o degli strumenti abbassa synchronous: un'apertura nuova con NORMAL o OFF, o con un valore
// messo insieme a pezzi, cade qui. I commenti a riga intera non contano. Chi non lo nomina ha il predefinito, FULL.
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
		for i, riga := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(riga), "//") {
				continue
			}
			for _, m := range reNomina.FindAllStringIndex(riga, -1) {
				trovate++
				if !reAlta.MatchString(riga[m[0]:]) {
					t.Errorf("%s:%d: synchronous diverso da FULL; una scrittura confermata può sparire con un blackout (D-284)", p, i+1)
				}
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
