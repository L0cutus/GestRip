//go:build !linux

package scambio

import "errors"

// L'aiutante c'è solo su Linux.
var errSoloLinux = errors.New("scambio: l'aiutante dello scambio c'è solo su Linux")

type statoFile = struct{}

func ambienteVero(string) (*ambiente, error) { return nil, errSoloLinux }

func (a *ambiente) prendiLucchetto() (func(), error) { return nil, errSoloLinux }
func (a *ambiente) scartaRichiesta() error           { return errSoloLinux }
func (a *ambiente) leggiRichiesta() (Richiesta, Utente, error) {
	return Richiesta{}, Utente{}, errSoloLinux
}
