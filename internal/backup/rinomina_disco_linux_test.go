package backup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/disco"
)

// rinominaSenzaSovrascrivere sopra disco.RinominaConRipiego (slice 222b): i testi degli errori sono quelli di prima,
// parola per parola, e rispondono ai sentinel del backup (non a quelli di disco).
func TestRinominaSopraDiscoTestiDiPrima(t *testing.T) {
	vr, vl := renameat2, linkat
	t.Cleanup(func() { renameat2, linkat = vr, vl })
	dir := t.TempDir()
	da, a := filepath.Join(dir, "x.pending"), filepath.Join(dir, "x")
	if err := os.WriteFile(da, []byte("archivio"), 0o600); err != nil {
		t.Fatal(err)
	}

	renameat2 = func(int, string, int, string, uint) error { return unix.EINVAL }
	linkat = func(int, string, int, string, int) error { return unix.EOPNOTSUPP }
	err := rinominaSenzaSovrascrivere(da, a)
	atteso := ErrRinominaNonSupportata.Error() + " (renameat2: " + unix.EINVAL.Error() + "; link: " +
		unix.EOPNOTSUPP.Error() + ")"
	if err == nil || err.Error() != atteso {
		t.Errorf("testo %v, atteso %q", err, atteso)
	}
	if !errors.Is(err, ErrRinominaNonSupportata) || !errors.Is(err, unix.EINVAL) || !errors.Is(err, unix.EOPNOTSUPP) ||
		errors.Is(err, disco.ErrRinominaNonSupportata) {
		t.Errorf("catena %v", err)
	}

	// Un altro errore di renameat2: *os.LinkError rename, com'era.
	renameat2 = func(int, string, int, string, uint) error { return unix.EXDEV }
	err = rinominaSenzaSovrascrivere(da, a)
	if want := (&os.LinkError{Op: "rename", Old: da, New: a, Err: unix.EXDEV}).Error(); err == nil || err.Error() != want {
		t.Errorf("testo %v, atteso %q", err, want)
	}
}

// Link riuscito, il .pending non si toglie: il messaggio del backup con il nome base e la causa.
func TestRinominaSopraDiscoPendingRimasto(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root la cartella senza scrittura si scrive lo stesso")
	}
	vr := renameat2
	t.Cleanup(func() { renameat2 = vr })
	renameat2 = func(int, string, int, string, uint) error { return unix.ENOSYS }
	base := t.TempDir()
	partenza := filepath.Join(base, "partenza")
	if err := os.Mkdir(partenza, 0o700); err != nil {
		t.Fatal(err)
	}
	da, a := filepath.Join(partenza, "x.pending"), filepath.Join(base, "x")
	if err := os.WriteFile(da, []byte("archivio"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(partenza, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(partenza, 0o700) })
	err := rinominaSenzaSovrascrivere(da, a)
	causa := &os.PathError{Op: "remove", Path: da, Err: unix.EACCES}
	atteso := "backup: archivio pubblicato con un collegamento, ma x.pending non si toglie: " + causa.Error()
	if err == nil || err.Error() != atteso {
		t.Errorf("testo %v, atteso %q", err, atteso)
	}
	if !errors.Is(err, fs.ErrPermission) || errors.Is(err, disco.ErrNomeVecchioRimasto) {
		t.Errorf("catena %v", err)
	}
}
