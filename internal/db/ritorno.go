package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"github.com/L0cutus/gestrip/internal/clock"
)

// CopiaPerIlRitorno è la copia del database di prima per il ritorno automatico (slice 212, D-222). La lancia
// `gestrip copia-per-il-ritorno` del binario VECCHIO, come utente del servizio, con gestrip.service fermo; root non
// apre mai SQLite. Passi:
//   - CopiaACaldo (VACUUM INTO) in dest, che non deve esistere (file 0600 creato in modo esclusivo);
//   - sulla copia, in una transazione: la chiave del server rinnovata come nel ripristino
//     (rinnovaChiaveTenendoQuellaDelBackup: se la copia si rimette al posto del database, tutti i login sono annullati,
//     D-171; se non si usa, non cambia niente);
//   - la copia lasciata in modalità journal DELETE, così è un file solo (niente -wal da portare con lei): serve la
//     rimette in WAL alla prima apertura;
//   - verifica: quick_check «ok» e lo stesso numero di migrazioni registrate dell'originale;
//   - fsync del file (quello della cartella lo fa chi chiama).
//
// Con un errore dopo la creazione la copia si toglie.
func (d *DB) CopiaPerIlRitorno(ctx context.Context, dest string, o clock.Orologio) (err error) {
	var attese int
	if err := d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&attese); err != nil {
		return fmt.Errorf("migrazioni registrate nell'originale: %w", err)
	}
	if err := d.CopiaACaldo(ctx, dest); err != nil {
		return err
	}
	defer func() {
		if err == nil {
			return
		}
		for _, p := range []string{dest, dest + "-journal", dest + "-wal", dest + "-shm"} {
			if errRm := os.Remove(p); errRm != nil && !errors.Is(errRm, os.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("copia non riuscita %s da togliere a mano: %w", p, errRm))
			}
		}
	}()
	if err := preparaCopiaPerIlRitorno(ctx, dest, o.Adesso().UTC().Format(FormatoIstante), attese); err != nil {
		return err
	}
	f, err := os.Open(dest)
	if err != nil {
		return err
	}
	err = f.Sync()
	return errors.Join(err, f.Close())
}

// dsnCopiaPerIlRitorno: FULL è già il predefinito di SQLite, qui è scritto perché non dipenda da quello (D-284).
func dsnCopiaPerIlRitorno(dest string) string {
	return URIDi(dest) + "?_pragma=journal_mode(DELETE)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)&_txlock=immediate"
}

// preparaCopiaPerIlRitorno rinnova la chiave nella copia, la lascia in journal DELETE e la controlla.
func preparaCopiaPerIlRitorno(ctx context.Context, dest, adesso string, attese int) (err error) {
	c, err := sql.Open("sqlite", dsnCopiaPerIlRitorno(dest))
	if err != nil {
		return err
	}
	c.SetMaxOpenConns(1)
	defer func() { err = errors.Join(err, c.Close()) }()
	var modo string
	if err := c.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&modo); err != nil || modo != "delete" {
		return fmt.Errorf("copia: modalità del journal %q: %v", modo, err)
	}
	tx, err := c.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo Commit non fa niente
	if err := rinnovaChiaveTenendoQuellaDelBackup(ctx, tx, adesso); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	var esito string
	if err := c.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&esito); err != nil {
		return fmt.Errorf("integrità della copia: %w", err)
	}
	if esito != "ok" {
		return fmt.Errorf("integrità della copia %q", esito)
	}
	var n int
	if err := c.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil {
		return fmt.Errorf("migrazioni registrate nella copia: %w", err)
	}
	if n != attese {
		return fmt.Errorf("migrazioni registrate nella copia %d, attese %d", n, attese)
	}
	return nil
}
