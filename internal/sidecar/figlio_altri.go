//go:build !linux

package sidecar

import (
	"errors"
	"os"
	"syscall"
)

// Fuori da Linux (solo sviluppo: l'apparecchio è Linux) niente gruppo né Pdeathsig: si ferma il
// solo figlio.
func attributi() *syscall.SysProcAttr { return nil }

func segnala(pid int, sig syscall.Signal) {
	if p, err := os.FindProcess(pid); err == nil {
		if sig == syscall.SIGKILL {
			_ = p.Kill()
		} else {
			_ = p.Signal(sig)
		}
	}
}

func segnalaGruppo(int, syscall.Signal) {}

// abbassaPriorita fuori da Linux non si fa (solo sviluppo): il figlio parte con la priorità di GestRip.
func abbassaPriorita(int) error {
	return errors.New("priorità del figlio non cambiata: solo su Linux")
}

// morto fuori da Linux non si sa prima della raccolta: vale quello che dice Wait.
func morto(int) bool { return false }

// inUscita fuori da Linux non si sa prima della raccolta: vale quello che dice Wait.
func inUscita(int) bool { return false }
