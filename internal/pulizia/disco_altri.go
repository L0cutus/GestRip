//go:build !linux

package pulizia

import (
	"errors"
	"time"
)

const (
	tipoAltro = iota
	tipoFile
	tipoCartella
)

type voceDisco struct {
	nome     string
	tipo     int
	modifica time.Time
}

type cartella struct{}

var errSoloLinux = errors.New("pulizia: solo su Linux")

func apriCartella(string) (*cartella, error)        { return nil, errSoloLinux }
func (c *cartella) sotto(string) (*cartella, error) { return nil, errSoloLinux }
func (c *cartella) chiudi()                         {}
func (c *cartella) elenca() ([]voceDisco, error)    { return nil, errSoloLinux }
func (c *cartella) togli(string, bool) error        { return errSoloLinux }
func (c *cartella) rimuoviTutto(string) error       { return errSoloLinux }
