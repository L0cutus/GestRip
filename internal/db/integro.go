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
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(err, &se) && (se.Code()&0xff == sqliteCorrotto || se.Code()&0xff == sqliteNonDatabase):
		return fmt.Errorf("%w: %w", ErrRovinato, err)
	case err != nil:
		return err
	case esito != "ok":
		return fmt.Errorf("%w: %s", ErrRovinato, esito)
	}
	return nil
}

// I codici di SQLite per un database rovinato e per un file che non è un database.
const (
	sqliteCorrotto    = 11
	sqliteNonDatabase = 26
)
