package giornale

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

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

// bloccaFileEsistente è bloccaFile su un file che c'è già: mai creato, aperto in sola lettura.
func bloccaFileEsistente(p string) (*os.File, error) {
	f, err := os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("giornale: lucchetto %s: %w", filepath.Base(p), err)
	}
	if err := flockSenzaAttesa(f); err != nil {
		_ = f.Close() // mai bloccato: niente da perdere
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrOccupato
		}
		return nil, fmt.Errorf("giornale: lucchetto %s: %w", filepath.Base(p), err)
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
// niente; nel dubbio dice di no. La prova è condivisa: due prove nello stesso istante (serve e l'aiutante, slice 269) non si
// scambiano a vicenda per un'operazione in corso; chi tiene il lucchetto davvero lo ha esclusivo.
func fileTenuto(p string) bool {
	f, err := os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }() // chiudere toglie il flock preso qui
	return errors.Is(flock(f, unix.LOCK_SH), unix.EWOULDBLOCK)
}

func flockSenzaAttesa(f *os.File) error { return flock(f, unix.LOCK_EX) }

// flock prende il lucchetto del tipo dato senza aspettare.
func flock(f *os.File, tipo int) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var errF error
	if err := rc.Control(func(fd uintptr) { errF = unix.Flock(int(fd), tipo|unix.LOCK_NB) }); err != nil {
		return err
	}
	return errF
}

// apriSenzaSeguire apre il giornale in sola lettura senza seguire un collegamento scambiato dopo Lstat.
func apriSenzaSeguire(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}
