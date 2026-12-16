//go:build !linux

package modelli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Fuori da Linux (solo sviluppo: l'apparecchio è Linux) lo spazio libero non si legge e lo
// scaricamento rifiuta invece di partire senza saperlo.
func spazioLiberoDi(string) (uint64, error) {
	return 0, errors.New("controllo dello spazio libero solo su Linux")
}

// rinominaSenzaSovrascrivere fuori da Linux: Lstat e poi rinomina, con una finestra fra i due.
func rinominaSenzaSovrascrivere(da, a string) error {
	if _, err := os.Lstat(a); !errors.Is(err, fs.ErrNotExist) {
		return &os.LinkError{Op: "rename", Old: da, New: a, Err: fs.ErrExist}
	}
	return os.Rename(da, a)
}

// apriSenzaCollegamenti fuori da Linux: Lstat e poi apertura, con una finestra fra i due.
func apriSenzaCollegamenti(p string, flag int, perm os.FileMode) (*os.File, error) {
	if fi, err := os.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s è un collegamento", p)
	}
	return os.OpenFile(p, flag, perm)
}

// bloccaCartella fuori da Linux non blocca niente (solo sviluppo).
func bloccaCartella(p string) (*os.File, error) { return os.Open(p) }

// proprietario fuori da Linux non si controlla (solo sviluppo).
func proprietario(os.FileInfo) (int, bool) { return 0, false }

// apriInLettura fuori da Linux: come apriSenzaCollegamenti.
func apriInLettura(p string) (*os.File, error) { return apriSenzaCollegamenti(p, os.O_RDONLY, 0) }

// chiaveFile fuori da Linux non c'è: Ricordo non ricorda niente e verifica sempre tutto (solo sviluppo).
type chiaveFile struct{}

func chiaveDaInfo(os.FileInfo) (chiaveFile, bool) { return chiaveFile{}, false }
