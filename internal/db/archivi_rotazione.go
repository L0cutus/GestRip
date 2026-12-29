package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Gli archivi di backup di prima di un ritorno alla versione precedente (slice 271, D-268): la tabella
// archivi_solo_rotazione (migrazione 0032). La legge solo la rotazione (internal/backup): niente di quello che sblocca
// le cancellazioni (D-11) o sceglie i 7 + 4 (D-114) deve usare queste funzioni.

// ArchivioSoloRotazione è una riga di archivi_solo_rotazione.
type ArchivioSoloRotazione struct {
	ID           int64
	Destinazione string // DestinazioneChiavetta o DestinazioneSFTP
	Archivio     string
	SHA256       string
	Byte         int64
	CatturatoIl  time.Time
	Ritorno      string // id dell'operazione che ha messo da parte il database
	RitornatoIl  time.Time
	ScadeIl      time.Time
	ProvatoIl    time.Time // zero: mai
	Diverso      bool      // l'impronta ricalcolata non era SHA256
	Tolto        bool      // la rotazione l'ha cancellato (o stava per farlo)
}

// ArchiviDellaCopia legge, da una copia di un database messo da parte da un ritorno, gli archivi del suo registro sulla
// chiavetta e sul server (di ogni esito, come la rotazione) e l'istante più avanti del registro intero (zero senza
// righe). file dev'essere una copia temporanea: aprirlo recupera il -wal, quindi lo scrive. Controlla l'integrità
// prima di leggere. Riempie solo Destinazione, Archivio, SHA256, Byte e CatturatoIl; una colonna che manca è un errore.
func ArchiviDellaCopia(ctx context.Context, file string) (v []ArchivioSoloRotazione, ultimo time.Time, err error) {
	c, err := sql.Open("sqlite", URIDi(file)+"?mode=rw&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, time.Time{}, err
	}
	c.SetMaxOpenConns(1)
	defer func() { err = errors.Join(err, c.Close()) }()
	var esito string
	if err := c.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&esito); err != nil {
		return nil, time.Time{}, fmt.Errorf("integrità della copia: %w", err)
	}
	if esito != "ok" {
		return nil, time.Time{}, fmt.Errorf("integrità della copia %q", esito)
	}
	rr, err := c.QueryContext(ctx, `SELECT destinazione, archivio, sha256, byte, catturato_il, verificato_il
		FROM verifiche_backup ORDER BY id`)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("registro dei backup nella copia: %w", err)
	}
	defer func() { _ = rr.Close() }() // sola lettura
	for rr.Next() {
		var a ArchivioSoloRotazione
		var catturato, verificato string
		if err := rr.Scan(&a.Destinazione, &a.Archivio, &a.SHA256, &a.Byte, &catturato, &verificato); err != nil {
			return nil, time.Time{}, fmt.Errorf("registro dei backup nella copia: %w", err)
		}
		visto, errV := time.Parse(FormatoIstante, verificato)
		if a.CatturatoIl, err = time.Parse(FormatoIstante, catturato); err != nil || errV != nil {
			return nil, time.Time{}, fmt.Errorf("registro dei backup nella copia: istante illeggibile: %w", errors.Join(err, errV))
		}
		for _, t := range []time.Time{a.CatturatoIl, visto} {
			if t.After(ultimo) {
				ultimo = t
			}
		}
		if a.Destinazione == DestinazioneChiavetta || a.Destinazione == DestinazioneSFTP {
			v = append(v, a)
		}
	}
	if err := rr.Err(); err != nil {
		return nil, time.Time{}, fmt.Errorf("registro dei backup nella copia: %w", err)
	}
	return v, ultimo, nil
}

// AggiungiArchiviSoloRotazione scrive in una transazione sola gli archivi che verifiche_backup non conosce (nessuna riga
// con la stessa destinazione e lo stesso percorso) e che non ci sono già per lo stesso ritorno. Dà quanti ne ha aggiunti.
func AggiungiArchiviSoloRotazione(ctx context.Context, d *DB, v []ArchivioSoloRotazione) (int, error) {
	tx, err := d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	n := 0
	for _, a := range v {
		res, err := tx.ExecContext(ctx, `INSERT INTO archivi_solo_rotazione
			(destinazione, archivio, sha256, byte, catturato_il, ritorno, ritornato_il, scade_il)
			SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8
			WHERE NOT EXISTS (SELECT 1 FROM verifiche_backup WHERE destinazione = ?1 AND archivio = ?2)
			ON CONFLICT (destinazione, archivio, sha256, byte, ritorno) DO NOTHING`,
			a.Destinazione, a.Archivio, a.SHA256, a.Byte, a.CatturatoIl.UTC().Format(FormatoIstante), a.Ritorno,
			a.RitornatoIl.UTC().Format(FormatoIstante), a.ScadeIl.UTC().Format(FormatoIstante))
		if err != nil {
			return 0, fmt.Errorf("archivi di prima del ritorno: %w", err)
		}
		k, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		n += int(k)
	}
	return n, tx.Commit()
}

// ArchiviSoloRotazione dà tutte le righe di una destinazione, in ordine di id.
func ArchiviSoloRotazione(ctx context.Context, q Elencatore, destinazione string) ([]ArchivioSoloRotazione, error) {
	rr, err := q.QueryContext(ctx, `SELECT id, destinazione, archivio, sha256, byte, catturato_il, ritorno, ritornato_il,
		scade_il, coalesce(provato_il, ''), diverso_il IS NOT NULL,
		tolto_il IS NOT NULL FROM archivi_solo_rotazione WHERE destinazione = ? ORDER BY id`,
		destinazione)
	if err != nil {
		return nil, fmt.Errorf("archivi di prima del ritorno: %w", err)
	}
	defer func() { _ = rr.Close() }() // sola lettura
	var v []ArchivioSoloRotazione
	for rr.Next() {
		var a ArchivioSoloRotazione
		var catturato, ritornato, scade, provato string
		if err := rr.Scan(&a.ID, &a.Destinazione, &a.Archivio, &a.SHA256, &a.Byte, &catturato, &a.Ritorno, &ritornato, &scade,
			&provato, &a.Diverso, &a.Tolto); err != nil {
			return nil, fmt.Errorf("archivi di prima del ritorno: %w", err)
		}
		for _, x := range []struct {
			s string
			t *time.Time
		}{{catturato, &a.CatturatoIl}, {ritornato, &a.RitornatoIl}, {scade, &a.ScadeIl}, {provato, &a.ProvatoIl}} {
			if x.s == "" {
				continue // mai provato
			}
			if *x.t, err = time.Parse(FormatoIstante, x.s); err != nil {
				return nil, fmt.Errorf("archivi di prima del ritorno: istante illeggibile: %w", err)
			}
		}
		v = append(v, a)
	}
	if err := rr.Err(); err != nil {
		return nil, fmt.Errorf("archivi di prima del ritorno: %w", err)
	}
	return v, nil
}

// SegnaArchiviProvati scrive sulle righe id che adesso se ne comincia a rileggere l'impronta (provato_il).
func SegnaArchiviProvati(ctx context.Context, d *DB, id []int64, adesso time.Time) error {
	return segnaArchivi(ctx, d, `UPDATE archivi_solo_rotazione SET provato_il = ? WHERE id = ?`, id, adesso)
}

// SegnaArchiviDiversi scrive sulle righe id che l'impronta ricalcolata è un'altra (diverso_il): non si provano più.
func SegnaArchiviDiversi(ctx context.Context, d *DB, id []int64, adesso time.Time) error {
	return segnaArchivi(ctx, d, `UPDATE archivi_solo_rotazione SET diverso_il = ? WHERE id = ?`, id, adesso)
}

// SegnaArchiviTolti scrive sulle righe id che l'archivio si sta per cancellare (tolto_il): quel percorso non si tocca più.
func SegnaArchiviTolti(ctx context.Context, d *DB, id []int64, adesso time.Time) error {
	return segnaArchivi(ctx, d, `UPDATE archivi_solo_rotazione SET tolto_il = ? WHERE id = ?`, id, adesso)
}

// RitornoAnnotato dice se le righe di quel ritorno ci sono già (si scrivono tutte in una transazione).
func RitornoAnnotato(ctx context.Context, q Interrogatore, ritorno string) (bool, error) {
	var si bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM archivi_solo_rotazione WHERE ritorno = ?)`, ritorno).Scan(&si); err != nil {
		return false, fmt.Errorf("archivi di prima del ritorno: %w", err)
	}
	return si, nil
}

func segnaArchivi(ctx context.Context, d *DB, q string, id []int64, adesso time.Time) error {
	for _, x := range id {
		if _, err := d.Scrittura.ExecContext(ctx, q, adesso.UTC().Format(FormatoIstante), x); err != nil {
			return fmt.Errorf("archivi di prima del ritorno: %w", err)
		}
	}
	return nil
}

// NottiConBackup conta i turni diversi con almeno un backup riuscito sulla chiavetta ('ok', o 'avviso': riuscito con un
// errore dopo) cominciato fra dal e fino. È la misura dei giorni passati davvero che non si fida del solo orologio: un orologio che salta avanti di tre mesi non
// aggiunge tre mesi di turni.
func NottiConBackup(ctx context.Context, q Interrogatore, dal, fino time.Time) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(DISTINCT turno) FROM esecuzioni_backup
		WHERE esito IN ('ok', 'avviso') AND iniziato_il >= ? AND iniziato_il <= ?`,
		dal.UTC().Format(FormatoIstante), fino.UTC().Format(FormatoIstante)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("notti con un backup: %w", err)
	}
	return n, nil
}
