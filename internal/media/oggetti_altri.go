//go:build !linux

package media

import (
	"os"
	"time"
)

// cambiatoIl fuori da Linux (solo sviluppo): l'ora di modifica.
func cambiatoIl(fi os.FileInfo) time.Time { return fi.ModTime() }
