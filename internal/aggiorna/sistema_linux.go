//go:build linux

package aggiorna

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/disco"
)

// rinominaNoReplace rinomina da in a solo se a non c'è (disco.RinominaSenzaSovrascrivere, RENAME_NOREPLACE come
// tools/pacchetto/crea.go): una cartella comparsa nel frattempo, anche vuota, non si sostituisce mai. L'errore resta
// l'errno nudo di sempre (senza *os.LinkError), con ENOTEMPTY tradotto in EEXIST.
func rinominaNoReplace(da, a string) error {
	err := disco.RinominaSenzaSovrascrivere(da, a)
	var le *os.LinkError
	if errors.As(err, &le) {
		err = le.Err
	}
	// Solo difensivo: con RENAME_NOREPLACE Linux dà EEXIST prima di guardare se la cartella è vuota, quindi ENOTEMPTY
	// non arriva; se un kernel o un file system lo desse, resta «c'è già».
	if errors.Is(err, unix.ENOTEMPTY) {
		return unix.EEXIST
	}
	return err
}

// scambiaNomiOS scambia atomicamente i due nomi (RENAME_EXCHANGE): tutti e due devono esserci.
func scambiaNomiOS(a, b string) error {
	return unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
}

// spazioDisponibile sono i byte (f_bavail per la dimensione del frammento, f_bsize se è 0) e gli inode liberi nel file
// system della cartella (disco.Spazio). Un file system senza un numero fisso di inode (btrfs dice f_files = 0) non ha
// tetto.
func spazioDisponibile(cartella string) (byteLiberi, inodeLiberi uint64, err error) {
	return disco.Spazio(cartella)
}
