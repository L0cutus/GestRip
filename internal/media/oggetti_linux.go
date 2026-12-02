package media

import (
	"os"
	"syscall"
	"time"
)

// epoca è l'origine dei tempi dei file (1/1/1970 UTC).
var epoca = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)

// cambiatoIl è l'ora di cambio (ctime) del file: il link del nome definitivo la aggiorna. È l'ora scritta nel file,
// non l'orologio del sistema (che fuori da internal/clock non si legge): per questo niente time.Unix.
func cambiatoIl(fi os.FileInfo) time.Time {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		sec, nsec := st.Ctim.Unix()
		return epoca.Add(time.Duration(sec)*time.Second + time.Duration(nsec))
	}
	return fi.ModTime()
}
