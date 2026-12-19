//go:build !linux

package disco

import (
	"errors"
	"os"
)

// Fuori da Linux (solo sviluppo: l'apparecchio è Linux) disco rifiuta tutto. I pacchetti hanno ciascuno il suo
// sistema_altri.go con il comportamento voluto (il backup rifiuta, modelli apre senza lucchetto) e non chiamano disco.
var errSoloLinux = errors.New("disco: solo su Linux")

func SpazioLibero(string) (uint64, error)               { return 0, errSoloLinux }
func Spazio(string) (uint64, uint64, error)             { return 0, 0, errSoloLinux }
func BloccaCartella(string) (*os.File, error)           { return nil, errSoloLinux }
func RinominaSenzaSovrascrivere(string, string) error   { return errSoloLinux }
func RinominaConRipiego(string, string, Chiamate) error { return errSoloLinux }
