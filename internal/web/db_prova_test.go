package web

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// modelloMigrato è il file di un database vuoto con tutte le migrazioni, fatto una volta per processo: rifarlo in ogni prova
// costava circa 110 ms, copiarlo circa 3 (31/12/2026). Si legge a database chiuso e senza -wal accanto, quindi è intero.
var modelloMigrato = sync.OnceValues(func() (_ []byte, err error) {
	dir, err := os.MkdirTemp("", "gestrip-modello-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	p := filepath.Join(dir, "gestrip.db")
	d, err := db.Apri(p)
	if err != nil {
		return nil, err
	}
	_, err = d.Migra(context.Background(), clock.NuovoFinto(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
	if err := errors.Join(err, d.Chiudi()); err != nil {
		return nil, err
	}
	for _, accanto := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(p + accanto); !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("modello del database: %s ancora accanto al file (%v)", accanto, err)
		}
	}
	return os.ReadFile(p)
})

// conModello scrive in percorso, che non deve esistere, una copia del modello solo di questa prova, e ridà percorso: si usa
// dentro db.Apri. La prova chiama lo stesso Migra, che così non ha niente da applicare e controlla nomi e impronte. Le prove
// delle migrazioni stanno in internal/db e non passano da qui.
func conModello(t *testing.T, percorso string) string {
	t.Helper()
	b, err := modelloMigrato()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(percorso, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	return percorso
}

// La copia è un database come quello migrato da capo: stesso schema, stesse righe di partenza e niente da migrare. Due copie
// non si vedono.
func TestConModello(t *testing.T) {
	o := clock.NuovoFinto(martediPromemoria)
	apri := func(p string) *db.DB {
		d, err := db.Apri(p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Chiudi() })
		return d
	}
	nuovo := apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if fatte, err := nuovo.Migra(t.Context(), o); err != nil || len(fatte) == 0 {
		t.Fatalf("migrazioni da capo: %v %v", fatte, err)
	}
	copia, altra := apri(conModello(t, filepath.Join(t.TempDir(), "gestrip.db"))), apri(conModello(t, filepath.Join(t.TempDir(), "gestrip.db")))
	for _, d := range []*db.DB{copia, altra} {
		if fatte, err := d.Migra(t.Context(), o); err != nil || len(fatte) != 0 {
			t.Fatalf("migrazioni sulla copia: %v %v", fatte, err)
		}
	}
	voluto := contenutoDB(t, nuovo)
	if len(voluto) < 50 {
		t.Fatalf("contenuto troppo corto: %d righe", len(voluto))
	}
	if c := contenutoDB(t, copia); !slices.Equal(c, voluto) {
		t.Errorf("la copia non è come il database migrato da capo:\n%q\n%q", c, voluto)
	}
	eseguiSQL(t, copia, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('prova_modello', '1', ?)`, istanteHome)
	if c := contenutoDB(t, altra); !slices.Equal(c, voluto) {
		t.Error("una scrittura in una copia si vede nell'altra")
	}
}

// contenutoDB dà lo schema e tutte le righe di un database, tranne l'ora delle migrazioni.
func contenutoDB(t *testing.T, d *db.DB) []string {
	t.Helper()
	righe := func(q string) (r []string) {
		rows, err := d.Lettura.QueryContext(t.Context(), q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			r = append(r, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := righe(`SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_schema ORDER BY type, name`)
	for _, tab := range righe(`SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name`) {
		var colonne []string
		for _, c := range righe(`SELECT name FROM pragma_table_info('` + tab + `') WHERE name <> 'applicata_il' ORDER BY cid`) {
			colonne = append(colonne, `quote("`+c+`")`)
		}
		for _, x := range righe(`SELECT ` + strings.Join(colonne, ` || ',' || `) + ` FROM "` + tab + `" ORDER BY 1`) {
			r = append(r, tab+" "+x)
		}
	}
	return r
}
