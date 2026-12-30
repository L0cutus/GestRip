package db

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"modernc.org/sqlite"
)

func TestIntegro(t *testing.T) {
	dir := t.TempDir()
	vivo := filepath.Join(dir, "vivo.db")
	d, err := Apri(vivo)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	for _, q := range []string{`CREATE TABLE t (a TEXT)`, `PRAGMA wal_checkpoint(TRUNCATE)`,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 3000) INSERT INTO t SELECT hex(randomblob(200)) FROM n`} {
		if _, err := d.Scrittura.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Com'è dopo un blackout: le ultime scritture stanno solo nel -wal, e lo -shm non c'è.
	copia := func(nome string) string {
		p := filepath.Join(dir, nome)
		for _, s := range []string{"", "-wal"} {
			b, err := os.ReadFile(vivo + s)
			if err != nil || len(b) == 0 {
				t.Fatalf("%q: %v", s, err)
			}
			if err := os.WriteFile(p+s, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	buono := copia("buono.db")
	prima, err := os.ReadFile(buono)
	if err != nil {
		t.Fatal(err)
	}
	if err := Integro(t.Context(), buono); err != nil {
		t.Errorf("buono: %v", err)
	}
	if dopo, err := os.ReadFile(buono); err != nil || string(dopo) != string(prima) {
		t.Errorf("il database è cambiato: %v", err)
	}
	dopo, err := Apri(buono)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := errors.Join(dopo.Lettura.QueryRow(`SELECT count(*) FROM t`).Scan(&n), dopo.Chiudi()); err != nil || n != 3000 {
		t.Errorf("righe dopo il controllo: %d %v", n, err)
	}

	// La pagina 2 è rovinata nel file, ma nel -wal ce n'è una buona: è intero solo per chi legge anche il -wal.
	guasta := func(b []byte, da, a int) {
		for i := da; i < a; i++ {
			b[i] = 0xff
		}
	}
	coperto := copia("coperto.db")
	b, err := os.ReadFile(coperto)
	if err != nil {
		t.Fatal(err)
	}
	guasta(b, 4096, 2*4096)
	if err := os.WriteFile(coperto, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Integro(t.Context(), coperto); err != nil {
		t.Errorf("con la pagina buona nel -wal: %v", err)
	}
	if err := os.Remove(coperto + "-wal"); err != nil {
		t.Fatal(err)
	}
	if err := Integro(t.Context(), coperto); !errors.Is(err, ErrRovinato) {
		t.Errorf("senza il -wal: %v", err)
	}

	// Ora è tutto nel file: una pagina in mezzo si rovina, o la prima dopo l'intestazione (SQLite dà un errore invece di una risposta).
	b, err = os.ReadFile(buono)
	if err != nil {
		t.Fatal(err)
	}
	schema := slices.Clone(b)
	guasta(schema, 100, 4096)
	guasta(b, len(b)/4096/2*4096, (len(b)/4096/2+1)*4096)
	scrivi := func(nome string, b []byte) string {
		p := filepath.Join(dir, nome)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, p := range []string{scrivi("rovinato.db", b), scrivi("schema.db", schema), scrivi("altro.db", []byte("questo non è un database, è un testo qualunque"))} {
		if err := Integro(t.Context(), p); !errors.Is(err, ErrRovinato) {
			t.Errorf("%s: %v", p, err)
		}
	}

	collegato := filepath.Join(dir, "collegato.db")
	if err := os.Symlink(buono, collegato); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{collegato, filepath.Join(dir, "manca.db")} {
		if err := Integro(t.Context(), p); err == nil || errors.Is(err, ErrRovinato) {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "manca.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("creato: %v", err)
	}
}

// Il tempo massimo ferma anche un controllo già cominciato.
func TestIntegroTempoMassimo(t *testing.T) {
	p := filepath.Join(t.TempDir(), "grande.db")
	d, err := Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Scrittura.Exec(`CREATE TABLE t (a TEXT)`)
	if err == nil {
		_, err = d.Scrittura.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 100000) INSERT INTO t SELECT hex(randomblob(100)) FROM n`)
	}
	if err := errors.Join(err, d.Chiudi()); err != nil {
		t.Fatal(err)
	}
	inizio := time.Now()
	if err := Integro(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	// La macchina può essere più veloce adesso che nella misura: se il controllo finisce prima del limite si dimezza e si riprova.
	limite := time.Since(inizio) / 2
	for range 12 {
		ctx, annulla := context.WithTimeout(t.Context(), limite)
		err = Integro(ctx, p)
		annulla()
		if err != nil {
			break
		}
		limite /= 2
	}
	t.Logf("limite %v: %v", limite, err)
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrRovinato) {
		t.Errorf("limite %v: %v", limite, err)
	}
}

var arrivato, vai chan struct{}

// registraFerma registra la funzione una volta sola: SQLite la tiene per tutto il processo.
var registraFerma = sync.OnceFunc(func() {
	sqlite.MustRegisterDeterministicScalarFunction("prova_ferma_controllo", 1, func(_ *sqlite.FunctionContext, _ []driver.Value) (driver.Value, error) {
		if arrivato != nil {
			close(arrivato)
			arrivato = nil
			<-vai
		}
		return int64(1), nil
	})
})

// Il controllo mentre un altro lavora sul database (il backup, slice 288): chi scrive non trova mai «database is locked», e il controllo
// non porta il -wal nel file. La sovrapposizione è sicura: quick_check calcola le colonne generate, e quella della tabella ferma il
// controllo a metà finché le scritture non sono finite.
func TestIntegroMentreSiScrive(t *testing.T) {
	registraFerma()
	for _, soglia := range []int{0, 1000} { // 0: nessun checkpoint da solo; 1000 è il normale
		t.Run(fmt.Sprintf("wal_autocheckpoint %d", soglia), func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "vivo.db")
			d, err := Apri(p)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = d.Chiudi() }()
			for _, q := range []string{`CREATE TABLE ferma (a, b AS (prova_ferma_controllo(a)) VIRTUAL NOT NULL)`, `INSERT INTO ferma (a) VALUES (1)`, `CREATE TABLE t (a TEXT)`,
				`PRAGMA wal_checkpoint(TRUNCATE)`, fmt.Sprintf(`PRAGMA wal_autocheckpoint = %d`, soglia), `INSERT INTO t VALUES ('prima')`} {
				if _, err := d.Scrittura.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			prima, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			qui := make(chan struct{})
			arrivato, vai = qui, make(chan struct{})
			fatto := make(chan error, 1)
			go func() { fatto <- Integro(t.Context(), p) }()
			select {
			case <-qui:
			case err := <-fatto:
				t.Fatalf("il controllo non si è fermato a metà: %v", err)
			}
			for i := range 20 { // in tutto più di 1000 pagine
				inizio := time.Now()
				if _, err := d.Scrittura.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 1000) INSERT INTO t SELECT hex(randomblob(200)) FROM n`); err != nil {
					t.Fatalf("scrittura %d: %v", i, err)
				}
				if d := time.Since(inizio); d > 4*time.Second { // busy_timeout è 5
					t.Errorf("scrittura %d ferma per %v", i, d)
				}
			}
			select {
			case err := <-fatto:
				t.Fatalf("il controllo era già finito: %v", err)
			default:
			}
			close(vai)
			if err := <-fatto; err != nil {
				t.Errorf("controllo: %v", err)
			}
			if dopo, err := os.ReadFile(p); err != nil || (soglia == 0 && string(dopo) != string(prima)) {
				t.Errorf("il -wal è finito nel database: %v", err)
			}
			if err := Integro(t.Context(), p); err != nil {
				t.Errorf("dopo: %v", err)
			}
		})
	}
}
