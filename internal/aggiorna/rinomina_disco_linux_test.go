package aggiorna

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// rinominaNoReplace dà l'errno nudo di sempre (slice 222): niente *os.LinkError attorno.
func TestRinominaNoReplaceErrnoNudo(t *testing.T) {
	dir := t.TempDir()
	da, a := filepath.Join(dir, "da"), filepath.Join(dir, "a")
	for _, p := range []string{da, a} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := rinominaNoReplace(da, a); err != unix.EEXIST { // proprio l'errno nudo
		t.Errorf("su un nome che c'è: %#v, atteso unix.EEXIST nudo", err)
	}
	if err := rinominaNoReplace(filepath.Join(dir, "manca"), filepath.Join(dir, "b")); err != unix.ENOENT { // idem
		t.Errorf("sorgente mancante: %#v, atteso unix.ENOENT nudo", err)
	}
}
