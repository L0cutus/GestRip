package modelli

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// spazioLiberoDi dà i byte liberi per l'utente nella cartella: Bavail × Frsize di statfs (Bsize se
// Frsize è 0), come l'import e il backup.
func spazioLiberoDi(dir string) (uint64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		return 0, err
	}
	blocco := uint64(s.Frsize)
	if blocco == 0 {
		blocco = uint64(s.Bsize)
	}
	return s.Bavail * blocco, nil
}

// rinominaSenzaSovrascrivere dà a da il nome a solo se a non c'è (renameat2 con RENAME_NOREPLACE,
// in un colpo solo): un nome che c'è già dà un errore con fs.ErrExist e resta com'è. Dove il file
// system non lo sa fare (EINVAL, ENOSYS) si ripiega su link(2) e poi unlink, che non sovrascrive mai
// nemmeno lui.
func rinominaSenzaSovrascrivere(da, a string) error {
	err := unix.Renameat2(unix.AT_FDCWD, da, unix.AT_FDCWD, a, unix.RENAME_NOREPLACE)
	if err == nil {
		return nil
	}
	if !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) {
		return &os.LinkError{Op: "rename", Old: da, New: a, Err: err}
	}
	if err := os.Link(da, a); err != nil {
		return err
	}
	return os.Remove(da)
}

// apriSenzaCollegamenti apre p con i flag dati; un collegamento simbolico come ultimo pezzo del
// percorso è un errore (O_NOFOLLOW).
func apriSenzaCollegamenti(p string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(p, flag|unix.O_NOFOLLOW|unix.O_CLOEXEC, perm)
}

// bloccaCartella prende il flock esclusivo della cartella senza aspettare: un altro scaricamento
// nella stessa cartella lo tiene (ErrOccupata). Il kernel lo toglie se il processo muore.
func bloccaCartella(p string) (*os.File, error) {
	f, err := os.OpenFile(p, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	rc, err := f.SyscallConn()
	if err == nil {
		var errF error
		if err = rc.Control(func(fd uintptr) { errF = unix.Flock(int(fd), unix.LOCK_EX|unix.LOCK_NB) }); err == nil {
			err = errF
		}
	}
	if err != nil {
		_ = f.Close() // lucchetto mai preso: niente da perdere
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrOccupata
		}
		return nil, err
	}
	return f, nil
}

// proprietario dà l'utente che possiede il file.
func proprietario(fi os.FileInfo) (int, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t) // os.Lstat dà quello di syscall, non di unix
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}

// apriInLettura apre p in sola lettura senza seguire collegamenti e senza bloccarsi se al posto del
// file, fra il controllo e l'apertura, è comparsa una FIFO (O_NONBLOCK; poi lo stat la rifiuta).
func apriInLettura(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
}

// chiaveFile riconosce un file senza leggerlo: se cambia uno di questi campi il file può essere cambiato. Il ctime
// non si rimette indietro senza cambiare l'orologio del sistema (Chtimes lo aggiorna), quindi copre anche un
// contenuto riscritto con l'ora di modifica rimessa com'era.
type chiaveFile struct {
	dispositivo, inode uint64
	dimensione         int64
	modifica, cambio   int64 // nanosecondi
}

// chiaveDaInfo è la chiave dello stat di un file regolare (di solito f.Stat() del file aperto).
func chiaveDaInfo(fi os.FileInfo) (chiaveFile, bool) {
	if !fi.Mode().IsRegular() {
		return chiaveFile{}, false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return chiaveFile{}, false
	}
	return chiaveFile{dispositivo: uint64(st.Dev), inode: st.Ino, dimensione: st.Size,
		modifica: st.Mtim.Nano(), cambio: st.Ctim.Nano()}, true
}
