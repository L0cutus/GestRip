package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"modernc.org/sqlite"
)

// ErrRovinato: SQLite dice che il database è rovinato (o non è un database). Ogni altro errore di Integro vuol dire «non lo so».
var ErrRovinato = errors.New("database rovinato")

// Integro fa un quick_check in sola lettura del database in percorso, mentre nessuno lo usa. Legge anche un «-wal» rimasto, senza
// portarlo nel database. Il tempo massimo lo mette chi chiama, con ctx.
func Integro(ctx context.Context, percorso string) (err error) {
	for _, s := range []string{"", "-wal", "-shm"} { // come privato: mai attraverso un collegamento
		fi, err := os.Lstat(percorso + s)
		if s != "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("%s%s: non è un file normale", percorso, s)
		}
	}
	c, err := sql.Open("sqlite", URIDi(percorso)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.Close()) }()
	c.SetMaxOpenConns(1)
	var esito string
	err = c.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&esito)
	var se *sqlite.Error
	switch {
	case errors.As(err, &se) && (se.Code()&0xff == sqliteCorrotto || se.Code()&0xff == sqliteNonDatabase):
		return fmt.Errorf("%w: %w", ErrRovinato, err)
	case err != nil:
		return err
	case esito != "ok":
		return fmt.Errorf("%w: %s", ErrRovinato, esito)
	}
	return nil
}

// ContaTabelle conta le tabelle del programma nel database in percorso, in sola lettura e con il suo -wal. Il registro delle migrazioni,
// che nasce per primo, non conta.
func ContaTabelle(ctx context.Context, percorso string) (n int, err error) {
	c, err := sql.Open("sqlite", URIDi(percorso)+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, c.Close()) }()
	c.SetMaxOpenConns(1)
	err = c.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name <> 'schema_migrations'`).Scan(&n)
	return n, err
}

// I codici di SQLite per un database rovinato e per un file che non è un database.
const (
	sqliteCorrotto    = 11
	sqliteNonDatabase = 26
)
