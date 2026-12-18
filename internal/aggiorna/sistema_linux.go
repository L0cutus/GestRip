//go:build linux

package aggiorna

import (
	"errors"
	"math"

	"golang.org/x/sys/unix"
)

// rinominaNoReplace rinomina da in a solo se a non c'è (RENAME_NOREPLACE, come tools/pacchetto/crea.go): una
// cartella comparsa nel frattempo, anche vuota, non si sostituisce mai.
func rinominaNoReplace(da, a string) error {
	err := unix.Renameat2(unix.AT_FDCWD, da, unix.AT_FDCWD, a, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.ENOTEMPTY) {
		return unix.EEXIST
	}
	return err
}

// scambiaNomiOS scambia atomicamente i due nomi (RENAME_EXCHANGE): tutti e due devono esserci.
func scambiaNomiOS(a, b string) error {
	return unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
}

// spazioDisponibile sono i byte (f_bavail per la dimensione del frammento) e gli inode liberi nel file system della
// cartella. Un file system senza un numero fisso di inode (btrfs dice f_files = 0) non ha tetto.
func spazioDisponibile(cartella string) (byteLiberi, inodeLiberi uint64, err error) {
	var s unix.Statfs_t
	if err := unix.Statfs(cartella, &s); err != nil {
		return 0, 0, err
	}
	inodeLiberi = s.Ffree
	if s.Files == 0 {
		inodeLiberi = math.MaxUint64
	}
	return s.Bavail * uint64(s.Frsize), inodeLiberi, nil
}
