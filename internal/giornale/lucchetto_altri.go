//go:build !linux

package giornale

import (
	"errors"
	"os"
)

// errSoloLinux: il lucchetto delle operazioni c'è solo su Linux (il PC del negozio).
var errSoloLinux = errors.New("giornale: lucchetto delle operazioni solo su Linux")

func bloccaFile(string) (*os.File, error) { return nil, errSoloLinux }

func bloccaFileEsistente(string) (*os.File, error) { return nil, errSoloLinux }

func creaServe(string) error { return errSoloLinux }

// bloccaServe fuori da Linux: l'aiutante non c'è, quindi serve parte senza lucchetto (un *LucchettoServe senza file).
func bloccaServe(_ string, esclusivo bool) (*os.File, error) {
	if esclusivo {
		return nil, errSoloLinux
	}
	return nil, nil
}

// lucchettoTenuto fuori da Linux dice di no: un'operazione senza esito resta «interrotta», che ferma.
func lucchettoTenuto(string) bool { return false }

func fileTenuto(string) bool { return false }

// apriSenzaSeguire fuori da Linux apre e basta (Leggi ha già scartato i collegamenti con Lstat).
func apriSenzaSeguire(p string) (*os.File, error) { return os.Open(p) }
