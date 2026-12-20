package giornale

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// bloccaFile apre (o crea, 0600, mai attraverso un collegamento) il file del lucchetto e ne prende il flock esclusivo
// senza aspettare: occupato è ErrOccupato. Come il lucchetto dei backup (internal/backup, slice 124): il flock vale
// per descrizione di file aperto, quindi esclude anche due prese nello stesso processo.
func bloccaFile(p string) (*os.File, error) {
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("giornale: lucchetto delle operazioni: %w", err)
	}
	if err := flockSenzaAttesa(f); err != nil {
		_ = f.Close() // mai bloccato: niente da perdere
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrOccupato
		}
		return nil, fmt.Errorf("giornale: lucchetto delle operazioni: %w", err)
	}
	return f, nil
}

// lucchettoTenuto dice se un processo vivo tiene il lucchetto delle operazioni di dati. Non crea il file: se manca,
// nessuno lo tiene. Lo prende e lo lascia subito; nel dubbio (un errore diverso da «occupato») dice di no, e
// l'operazione senza esito resta «interrotta», che ferma lo stesso.
func lucchettoTenuto(dati string) bool {
	return fileTenuto(dati + string(os.PathSeparator) + NomeLucchetto)
}

// fileTenuto dice se un processo vivo tiene il flock del file p (lucchettoTenuto, AggiornamentoInCorso). Non crea
// niente; nel dubbio dice di no.
func fileTenuto(p string) bool {
	f, err := os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // chiudere toglie il flock preso qui
	return errors.Is(flockSenzaAttesa(f), unix.EWOULDBLOCK)
}

func flockSenzaAttesa(f *os.File) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var errF error
	if err := rc.Control(func(fd uintptr) { errF = unix.Flock(int(fd), unix.LOCK_EX|unix.LOCK_NB) }); err != nil {
		return err
	}
	return errF
}

// apriSenzaSeguire apre il giornale in sola lettura senza seguire un collegamento scambiato dopo Lstat.
func apriSenzaSeguire(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}
