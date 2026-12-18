//go:build !linux

package aggiorna

import "errors"

// L'aggiornamento c'è solo su Linux: altrove si rifiuta sempre.
var errSoloLinux = errors.New("l'aggiornamento si fa solo su Linux")

func rinominaNoReplace(string, string) error { return errSoloLinux }
func scambiaNomiOS(string, string) error     { return errSoloLinux }

func spazioDisponibile(string) (uint64, uint64, error) { return 0, 0, errSoloLinux }
