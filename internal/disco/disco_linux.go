package disco

import (
	"errors"
	"math"
	"os"

	"golang.org/x/sys/unix"
)

// byteLiberi sono i byte liberi per l'utente: Bavail × Frsize (i blocchi si contano in Frsize, come statvfs; Bsize è
// solo la dimensione consigliata per scrivere e su alcuni file system di rete è più grande). Bsize resta il ripiego se
// Frsize è 0.
func byteLiberi(s *unix.Statfs_t) uint64 {
	blocco := uint64(s.Frsize)
	if blocco == 0 {
		blocco = uint64(s.Bsize)
	}
	return s.Bavail * blocco
}

// SpazioLibero dà i byte liberi per l'utente nel file system della cartella (statfs).
func SpazioLibero(dir string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return byteLiberi(&s), nil
}

// Spazio dà i byte liberi (come SpazioLibero) e gli inode liberi nel file system della cartella. Un file system senza un
// numero fisso di inode (btrfs dice f_files = 0) non ha tetto: math.MaxUint64.
func Spazio(dir string) (byteL, inode uint64, err error) {
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		return 0, 0, err
	}
	return byteLiberi(&s), inodeLiberi(&s), nil
}

// inodeLiberi sono gli inode liberi; senza tetto (f_files = 0) math.MaxUint64.
func inodeLiberi(s *unix.Statfs_t) uint64 {
	if s.Files == 0 {
		return math.MaxUint64
	}
	return s.Ffree
}

// BloccaCartella apre la cartella (mai attraverso un collegamento simbolico) e ne prende il flock esclusivo senza
// aspettare. Il kernel lo toglie se il processo muore. Lucchetto occupato → ErrOccupata. Un errore dell'apertura torna
// com'è (*os.PathError, mai ErrLucchetto); un altro errore del lucchetto risponde a ErrLucchetto (errors.Is) con il
// testo dell'errore di sistema.
func BloccaCartella(p string) (*os.File, error) {
	f, err := os.OpenFile(p, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	rc, err := f.SyscallConn()
	if err == nil {
		var errF error
		if err = rc.Control(func(fd uintptr) { errF = flock(int(fd), unix.LOCK_EX|unix.LOCK_NB) }); err == nil {
			err = errF
		}
	}
	if err != nil {
		_ = f.Close() // lucchetto mai preso: niente da perdere
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrOccupata
		}
		return nil, &erroreLucchetto{err: err}
	}
	return f, nil
}

// flock è la chiamata di sistema; una variabile per i test (un errore del lucchetto diverso da «occupata» non si
// provoca altrimenti).
var flock = unix.Flock

// RinominaSenzaSovrascrivere dà a da il nome a solo se a non c'è (renameat2 con RENAME_NOREPLACE, in un colpo solo):
// qualunque nome che c'è già, anche una cartella vuota, dà un *os.LinkError con fs.ErrExist. Niente ripiego: dove il
// file system non lo sa fare (EINVAL, ENOSYS di FUSE e rete) l'errore torna a chi chiama.
func RinominaSenzaSovrascrivere(da, a string) error {
	if err := unix.Renameat2(unix.AT_FDCWD, da, unix.AT_FDCWD, a, unix.RENAME_NOREPLACE); err != nil {
		return &os.LinkError{Op: "rename", Old: da, New: a, Err: err}
	}
	return nil
}

// RinominaConRipiego dà a da il nome a solo se a non c'è, come RinominaSenzaSovrascrivere, ma dove il file system non
// sa fare renameat2 con RENAME_NOREPLACE (EINVAL o ENOSYS: FUSE senza rename2 come ntfs-3g, CIFS, 9p) ripiega su
// link(2) e poi toglie il vecchio nome. Link non sovrascrive mai, quindi nemmeno il ripiego può schiacciare un file;
// un blackout fra link e unlink lascia due nomi dello stesso file intero. Link senza AT_SYMLINK_FOLLOW: se da è un
// collegamento simbolico, il nome nuovo è il collegamento stesso, come con renameat2. Linkat non si ripete su EINTR
// (chi vuole lo fa nella sua Linkat). Gli errori:
//   - renameat2 con un errore diverso da EINVAL ed ENOSYS: *os.LinkError «rename» (link non si tenta);
//   - link su un nome che c'è già: *os.LinkError «link» con fs.ErrExist;
//   - link con un altro errore: *ErroreRinominaNonSupportata (ErrRinominaNonSupportata, con le due cause);
//   - vecchio nome che non si toglie dopo il link: *ErroreNomeVecchioRimasto (ErrNomeVecchioRimasto, con la causa).
func RinominaConRipiego(da, a string, c Chiamate) error {
	err := c.Renameat2(unix.AT_FDCWD, da, unix.AT_FDCWD, a, unix.RENAME_NOREPLACE)
	if err == nil {
		return nil
	}
	if !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) {
		return &os.LinkError{Op: "rename", Old: da, New: a, Err: err}
	}
	errLink := c.Linkat(unix.AT_FDCWD, da, unix.AT_FDCWD, a, 0)
	switch {
	case errLink == nil:
	case errors.Is(errLink, unix.EEXIST):
		return &os.LinkError{Op: "link", Old: da, New: a, Err: errLink} // fs.ErrExist
	default:
		return &ErroreRinominaNonSupportata{Rinomina: err, Collegamento: errLink}
	}
	if err := os.Remove(da); err != nil {
		return &ErroreNomeVecchioRimasto{Da: da, Err: err}
	}
	return nil
}
