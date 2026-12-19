package modelli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/disco"
)

// spazioLiberoDi dà i byte liberi per l'utente nella cartella (disco.SpazioLibero: Bavail × Frsize di
// statfs, Bsize se Frsize è 0), come l'import e il backup.
func spazioLiberoDi(dir string) (uint64, error) { return disco.SpazioLibero(dir) }

// rinominaSenzaSovrascrivere dà a da il nome a solo se a non c'è (renameat2 con RENAME_NOREPLACE,
// in un colpo solo): un nome che c'è già dà un errore con fs.ErrExist e resta com'è. Dove il file
// system non lo sa fare (EINVAL, ENOSYS) si ripiega su link(2) e poi unlink, che non sovrascrive mai
// nemmeno lui: è disco.RinominaConRipiego (slice 222b), lo stesso del backup, con le variabili renameat2 e
// linkat di questo pacchetto; linkat si ripete su EINTR, come faceva os.Link. Se link non è supportato (EPERM
// di vfat ed exFAT, EOPNOTSUPP, ENOSYS di FUSE e rete) ErrRinominaNonSupportata con le due cause; un altro
// errore di link (ENOSPC, EROFS, EACCES, EIO…) torna come *os.LinkError «link», come prima. Se il .parziale
// non si toglie dopo il link (il modello è già pubblicato) un errore che lo dice.
func rinominaSenzaSovrascrivere(da, a string) error {
	err := disco.RinominaConRipiego(da, a, disco.Chiamate{Renameat2: renameat2, Linkat: linkatSenzaEINTR})
	var ns *disco.ErroreRinominaNonSupportata
	var vr *disco.ErroreNomeVecchioRimasto
	switch {
	case errors.As(err, &ns) && linkNonSupportato(ns.Collegamento):
		return fmt.Errorf("%w (renameat2: %w; link: %w)", ErrRinominaNonSupportata, ns.Rinomina, ns.Collegamento)
	case errors.As(err, &ns):
		return &os.LinkError{Op: "link", Old: da, New: a, Err: ns.Collegamento}
	case errors.As(err, &vr):
		return fmt.Errorf("modelli: modello pubblicato con un collegamento, ma %s non si toglie: %w", filepath.Base(da), vr.Err)
	}
	return err
}

// linkNonSupportato dice se l'errore di link è quello di un file system che i collegamenti non li sa fare.
func linkNonSupportato(err error) bool {
	return errors.Is(err, unix.EPERM) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOSYS)
}

// linkatSenzaEINTR è linkat ripetuta finché il kernel risponde EINTR.
func linkatSenzaEINTR(olddirfd int, oldpath string, newdirfd int, newpath string, flags int) error {
	for {
		if err := linkat(olddirfd, oldpath, newdirfd, newpath, flags); !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

// renameat2 e linkat sono le chiamate di sistema; variabili per i test (un file system senza renameat2 non si
// provoca altrimenti).
var (
	renameat2 = unix.Renameat2
	linkat    = unix.Linkat
)

// apriSenzaCollegamenti apre p con i flag dati; un collegamento simbolico come ultimo pezzo del
// percorso è un errore (O_NOFOLLOW).
func apriSenzaCollegamenti(p string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(p, flag|unix.O_NOFOLLOW|unix.O_CLOEXEC, perm)
}

// bloccaCartella prende il flock esclusivo della cartella senza aspettare: un altro scaricamento
// nella stessa cartella lo tiene (ErrOccupata). Il kernel lo toglie se il processo muore.
// L'apertura e il lucchetto sono quelli di disco.BloccaCartella.
func bloccaCartella(p string) (*os.File, error) {
	f, err := disco.BloccaCartella(p)
	if errors.Is(err, disco.ErrOccupata) {
		return nil, ErrOccupata
	}
	return f, err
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
