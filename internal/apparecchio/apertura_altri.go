//go:build !unix

package apparecchio

import "errors"

// Fuori da unix (solo sviluppo) il controllo comunque rifiuta: non c'è /proc.
const (
	aperturaCartella = 0
	aperturaFile     = 0
)

// erroreLink: senza O_NOFOLLOW nessuna apertura fallisce per un link.
var erroreLink = errors.New("apparecchio: link")
