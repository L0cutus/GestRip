package db

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
)

// SegnoNegozioFinto è il PRAGMA application_id che tools/negoziofinto mette nel suo database («FINT» in ASCII, slice 267):
// metà dell'accensione del modo demo (slice 268, D-263). Il database di un negozio ha 0. Distingue i dati finti, non li
// protegge: chi scrive il file può cambiarlo.
const SegnoNegozioFinto = 0x46494E54

// SegnoNelFile legge il segno dall'intestazione del file, senza aprirlo con SQLite: niente -wal, niente permessi
// cambiati, niente file creato. Un file che manca è fs.ErrNotExist; uno vuoto, corto o che non è SQLite non ha il segno.
// Un segno scritto e rimasto solo nel -wal qui non si vede: per questo serve lo rilegge con LeggiSegno a database aperto.
func SegnoNelFile(percorso string) (bool, error) {
	// Lo stesso file che apre Apri: con «link/..» il percorso ripulito e quello seguito dal sistema possono essere due.
	percorso, err := filepath.Abs(percorso)
	if err != nil {
		return false, err
	}
	f, err := os.OpenFile(percorso, os.O_RDONLY|aperturaPrivata, 0) // né link né attese su una FIFO, come privato
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }() // in sola lettura: la chiusura non perde niente
	// Prima di leggere, come privato: da una FIFO con uno scrittore zitto la lettura non tornerebbe.
	if fi, err := f.Stat(); err != nil {
		return false, err
	} else if !fi.Mode().IsRegular() {
		return false, fmt.Errorf("%s: non è un file regolare", percorso)
	}
	testa := make([]byte, 72) // i byte 68-71 sono application_id, big-endian (formato del file di SQLite, §1.3)
	switch _, err := io.ReadFull(f, testa); {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return false, nil
	case err != nil:
		return false, err
	}
	return bytes.HasPrefix(testa, []byte("SQLite format 3\x00")) && binary.BigEndian.Uint32(testa[68:]) == SegnoNegozioFinto, nil
}

// LeggiSegno legge il segno dal database aperto, -wal compreso.
func LeggiSegno(ctx context.Context, q Interrogatore) (bool, error) {
	var id int64
	err := q.QueryRowContext(ctx, `PRAGMA application_id`).Scan(&id)
	return id == SegnoNegozioFinto, err
}

// TettoVisite conta le righe di visita scritte nel registro delle azioni e dice quando non se ne scrivono più (slice 270,
// D-267). Quali righe sono visite lo sa internal/audit.
type TettoVisite struct {
	massimo int64
	scritte atomic.Int64
}

// NuovoTettoVisite è un tetto di massimo righe con già righe scritte.
func NuovoTettoVisite(massimo, già int64) *TettoVisite {
	t := &TettoVisite{massimo: massimo}
	t.scritte.Store(già)
	return t
}

// Prendi conta una visita e dice se c'era ancora posto.
func (t *TettoVisite) Prendi() bool { return t.scritte.Add(1) <= t.massimo }
