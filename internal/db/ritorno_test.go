package db

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// La copia per il ritorno automatico (slice 212, D-222): file 0600 senza -wal accanto, integra, con le stesse
// migrazioni e i dati dell'originale; la chiave del server rinnovata e quella di prima tenuta come chiave del backup,
// come nel ripristino (D-171: tutti i login annullati, i link già mandati valgono ancora). L'originale non cambia.
func TestCopiaPerIlRitorno(t *testing.T) {
	d, dir := apriProva(t)
	o := orologio()
	if _, err := d.Migra(ctx, o); err != nil {
		t.Fatal(err)
	}
	prima, err := d.ChiaveServer(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	var migrazioni int
	if err := d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&migrazioni); err != nil || migrazioni == 0 {
		t.Fatal(migrazioni, err)
	}
	dest := filepath.Join(dir, "copia", "gestrip.db")
	if err := os.Mkdir(filepath.Dir(dest), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.CopiaPerIlRitorno(ctx, dest, o); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(dest)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
		t.Fatalf("copia %v %v", st, err)
	}
	for _, accanto := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(dest + accanto); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("accanto alla copia c'è %s: %v", accanto, err)
		}
	}
	c, err := sql.Open("sqlite", URIDi(dest)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var nuova, delBackup []byte
	var n int
	if err := c.QueryRowContext(ctx, `SELECT valore FROM segreti WHERE nome = 'chiave_server'`).Scan(&nuova); err != nil {
		t.Fatal(err)
	}
	if err := c.QueryRowContext(ctx, `SELECT valore FROM segreti WHERE nome = ?`, NomeChiaveServerDelBackup).Scan(&delBackup); err != nil {
		t.Fatal(err)
	}
	if err := c.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil || n != migrazioni {
		t.Fatalf("migrazioni nella copia %d %v", n, err)
	}
	if len(nuova) != LunghezzaChiaveServer || bytes.Equal(nuova, prima) || !bytes.Equal(delBackup, prima) {
		t.Fatalf("chiavi: nuova %x, del backup %x, prima %x", nuova, delBackup, prima)
	}
	// L'originale tiene la sua chiave.
	if k, err := d.ChiaveServer(ctx, o); err != nil || !bytes.Equal(k, prima) {
		t.Fatalf("originale cambiato: %x %v", k, err)
	}
	// Un file che c'è già non si sovrascrive.
	if err := d.CopiaPerIlRitorno(ctx, dest, o); err == nil {
		t.Fatal("copia sopra un file che c'è")
	}
}

// Una chiave del backup che c'è già (un ripristino di prima) resta: è la più vecchia, come in IsolaRipristino.
func TestCopiaPerIlRitornoTieneLaChiaveDelBackup(t *testing.T) {
	d, dir := apriProva(t)
	o := orologio()
	if _, err := d.Migra(ctx, o); err != nil {
		t.Fatal(err)
	}
	vecchia := bytes.Repeat([]byte{7}, LunghezzaChiaveServer)
	if _, err := d.Scrittura.ExecContext(ctx, `INSERT INTO segreti (nome, valore, creato_il) VALUES (?, ?, '2026-01-01T00:00:00.000000Z')`,
		NomeChiaveServerDelBackup, vecchia); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "copia.db")
	if err := d.CopiaPerIlRitorno(ctx, dest, o); err != nil {
		t.Fatal(err)
	}
	c, err := sql.Open("sqlite", URIDi(dest)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var delBackup []byte
	if err := c.QueryRowContext(ctx, `SELECT valore FROM segreti WHERE nome = ?`, NomeChiaveServerDelBackup).Scan(&delBackup); err != nil ||
		!bytes.Equal(delBackup, vecchia) {
		t.Fatalf("%x %v", delBackup, err)
	}
}

// Un guasto dopo la creazione della copia (qui il rinnovo della chiave, bloccato da un trigger copiato con lei): la
// copia e i suoi vicini si tolgono, non resta una copia a metà.
func TestCopiaPerIlRitornoTogliLaCopiaNonRiuscita(t *testing.T) {
	d, dir := apriProva(t)
	o := orologio()
	if _, err := d.Migra(ctx, o); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Scrittura.ExecContext(ctx, `CREATE TRIGGER blocca_segreti BEFORE INSERT ON segreti
		BEGIN SELECT RAISE(ABORT, 'guasto finto'); END`); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "copia", "gestrip.db")
	if err := os.Mkdir(filepath.Dir(dest), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := d.CopiaPerIlRitorno(ctx, dest, o); err == nil {
		t.Fatal("copia riuscita col trigger")
	}
	for _, p := range []string{dest, dest + "-journal", dest + "-wal", dest + "-shm"} {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s rimasto: %v", filepath.Base(p), err)
		}
	}
}
