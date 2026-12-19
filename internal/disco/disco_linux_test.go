package disco

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// I blocchi si contano in Frsize; Bsize solo se Frsize è 0.
func TestByteLiberiFrsizeEBsize(t *testing.T) {
	s := unix.Statfs_t{Bavail: 10, Frsize: 4096, Bsize: 1 << 20}
	if got := byteLiberi(&s); got != 10*4096 {
		t.Errorf("con Frsize: %d, atteso %d", got, 10*4096)
	}
	s.Frsize = 0
	if got := byteLiberi(&s); got != 10<<20 {
		t.Errorf("con Frsize 0: %d, atteso %d (ripiego su Bsize)", got, 10<<20)
	}
}

func TestInodeLiberi(t *testing.T) {
	if got := inodeLiberi(&unix.Statfs_t{Files: 100, Ffree: 7}); got != 7 {
		t.Errorf("inode liberi = %d, attesi 7", got)
	}
	if got := inodeLiberi(&unix.Statfs_t{Files: 0, Ffree: 0}); got != math.MaxUint64 {
		t.Errorf("senza tetto = %d, atteso MaxUint64", got)
	}
}

func TestSpazioSuCartellaVera(t *testing.T) {
	dir := t.TempDir()
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		t.Fatal(err)
	}
	atteso := byteLiberi(&s)
	vicino := func(nome string, got uint64) {
		d := int64(got) - int64(atteso)
		if d < -(64<<20) || d > 64<<20 {
			t.Errorf("%s = %d, statfs dice %d", nome, got, atteso)
		}
	}
	l, err := SpazioLibero(dir)
	if err != nil || l == 0 {
		t.Fatalf("SpazioLibero = %d, %v", l, err)
	}
	vicino("SpazioLibero", l)
	b, i, err := Spazio(dir)
	if err != nil || b == 0 || i == 0 {
		t.Fatalf("Spazio = %d, %d, %v", b, i, err)
	}
	vicino("Spazio", b)

	// Confronto esatto con lo statfs letto nel test: si ripete finché il file system resta fermo fra le due letture.
	for range 20 {
		var s1, s2 unix.Statfs_t
		if err := unix.Statfs(dir, &s1); err != nil {
			t.Fatal(err)
		}
		b, i, err := Spazio(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := unix.Statfs(dir, &s2); err != nil {
			t.Fatal(err)
		}
		if byteLiberi(&s1) != byteLiberi(&s2) || inodeLiberi(&s1) != inodeLiberi(&s2) {
			continue
		}
		if b != byteLiberi(&s1) || i != inodeLiberi(&s1) {
			t.Errorf("Spazio = %d byte, %d inode; statfs dice %d, %d", b, i, byteLiberi(&s1), inodeLiberi(&s1))
		}
		return
	}
	t.Skip("file system mai fermo fra due letture")
}

func TestSpazioSuPercorsoInesistente(t *testing.T) {
	p := filepath.Join(t.TempDir(), "non-c-è")
	if _, err := SpazioLibero(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("SpazioLibero: %v, atteso ENOENT", err)
	}
	if _, _, err := Spazio(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Spazio: %v, atteso ENOENT", err)
	}
}

func fdAperti(t *testing.T) int {
	t.Helper()
	v, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("niente /proc/self/fd")
	}
	return len(v)
}

func TestBloccaCartellaDueVolte(t *testing.T) {
	dir := t.TempDir()
	primo, err := BloccaCartella(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = primo.Close() }()

	// Il secondo non aspetta (LOCK_NB): con un tempo massimo, perché senza LOCK_NB resterebbe fermo.
	type esito struct {
		f   *os.File
		err error
	}
	ch := make(chan esito, 1)
	prima := fdAperti(t)
	go func() { f, err := BloccaCartella(dir); ch <- esito{f, err} }()
	var e esito
	select {
	case e = <-ch:
	case <-time.After(5 * time.Second):
		_ = primo.Close() // sblocca la goroutine
		t.Fatal("il secondo lucchetto aspetta invece di rifiutare")
	}
	if !errors.Is(e.err, ErrOccupata) || e.f != nil {
		t.Fatalf("secondo lucchetto: %v, %v; atteso ErrOccupata", e.f, e.err)
	}
	if dopo := fdAperti(t); dopo != prima {
		t.Errorf("descrittori aperti %d → %d: la cartella del lucchetto non preso è rimasta aperta", prima, dopo)
	}

	// Chiuso il primo, il lucchetto si riprende.
	_ = primo.Close()
	f, err := BloccaCartella(dir)
	if err != nil {
		t.Fatalf("dopo la chiusura: %v", err)
	}
	_ = f.Close()
}

func TestBloccaCartellaRifiutaCollegamento(t *testing.T) {
	base := t.TempDir()
	vera := filepath.Join(base, "vera")
	if err := os.Mkdir(vera, 0o700); err != nil {
		t.Fatal(err)
	}
	coll := filepath.Join(base, "coll")
	if err := os.Symlink(vera, coll); err != nil {
		t.Fatal(err)
	}
	f, err := BloccaCartella(coll)
	if err == nil {
		_ = f.Close()
		t.Fatal("lucchetto preso attraverso un collegamento simbolico")
	}
	var pe *os.PathError
	// Con O_DIRECTORY|O_NOFOLLOW il kernel dice ENOTDIR (ELOOP senza O_DIRECTORY).
	if !errors.As(err, &pe) || !errors.Is(err, unix.ENOTDIR) || errors.Is(err, ErrLucchetto) {
		t.Errorf("errore %v, atteso *os.PathError con ENOTDIR, non ErrLucchetto", err)
	}
}

// Un file normale non è una cartella: ENOTDIR dall'apertura (O_DIRECTORY), non un errore del lucchetto.
func TestBloccaCartellaRifiutaFileNormale(t *testing.T) {
	p := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := BloccaCartella(p)
	if err == nil {
		_ = f.Close()
		t.Fatal("lucchetto preso su un file normale")
	}
	var pe *os.PathError
	if !errors.As(err, &pe) || !errors.Is(err, unix.ENOTDIR) || errors.Is(err, ErrLucchetto) {
		t.Errorf("errore %v, atteso *os.PathError con ENOTDIR, non ErrLucchetto", err)
	}
}

// Un errore del lucchetto risponde a ErrLucchetto e all'errore di sistema, con il testo di quest'ultimo; uno
// dell'apertura no.
func TestErroreLucchetto(t *testing.T) {
	var err error = &erroreLucchetto{err: unix.ENOLCK}
	if !errors.Is(err, ErrLucchetto) || !errors.Is(err, unix.ENOLCK) || errors.Is(err, ErrOccupata) {
		t.Errorf("errori.Is sbagliato per %v", err)
	}
	if err.Error() != unix.ENOLCK.Error() {
		t.Errorf("testo %q, atteso %q", err.Error(), unix.ENOLCK.Error())
	}
	_, errA := BloccaCartella(filepath.Join(t.TempDir(), "non-c-è"))
	var pe *os.PathError
	if !errors.As(errA, &pe) || errors.Is(errA, ErrLucchetto) {
		t.Errorf("apertura: %v, atteso *os.PathError e non ErrLucchetto", errA)
	}
}

func TestRinominaSenzaSovrascrivere(t *testing.T) {
	dir := t.TempDir()
	scrivi := func(nome, testo string) string {
		p := filepath.Join(dir, nome)
		if err := os.WriteFile(p, []byte(testo), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	da := scrivi("da", "nuovo")

	// Su un file che c'è: fs.ErrExist, *os.LinkError, niente cambia.
	a := scrivi("a", "vecchio")
	err := RinominaSenzaSovrascrivere(da, a)
	var le *os.LinkError
	if !errors.Is(err, fs.ErrExist) || !errors.As(err, &le) {
		t.Fatalf("su un file: %v, atteso *os.LinkError con fs.ErrExist", err)
	}
	if b, _ := os.ReadFile(a); string(b) != "vecchio" {
		t.Errorf("il file esistente è cambiato: %q", b)
	}

	// Su una cartella vuota (da è una cartella: rename(2) la sostituirebbe).
	daC := filepath.Join(dir, "daC")
	vuota := filepath.Join(dir, "vuota")
	for _, c := range []string{daC, vuota} {
		if err := os.Mkdir(c, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := RinominaSenzaSovrascrivere(daC, vuota); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("su una cartella vuota: %v, atteso fs.ErrExist", err)
	}
	if _, err := os.Stat(daC); err != nil {
		t.Errorf("la cartella di partenza è sparita: %v", err)
	}

	// Riuscita.
	c := filepath.Join(dir, "c")
	if err := RinominaSenzaSovrascrivere(da, c); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(c); string(b) != "nuovo" {
		t.Errorf("dopo la rinomina: %q", b)
	}
	if _, err := os.Lstat(da); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("il vecchio nome c'è ancora: %v", err)
	}
}

// Un errore del flock diverso da «occupata» risponde a ErrLucchetto, ha il testo dell'errore di sistema e la cartella
// si richiude.
func TestBloccaCartellaErroreDelFlock(t *testing.T) {
	vero := flock
	t.Cleanup(func() { flock = vero })
	flock = func(int, int) error { return unix.ENOLCK }
	prima := fdAperti(t)
	f, err := BloccaCartella(t.TempDir())
	if err == nil {
		_ = f.Close()
		t.Fatal("lucchetto preso con il flock in errore")
	}
	var pe *os.PathError
	if !errors.Is(err, ErrLucchetto) || !errors.Is(err, unix.ENOLCK) || errors.Is(err, ErrOccupata) || errors.As(err, &pe) {
		t.Errorf("errore %#v, atteso ErrLucchetto con ENOLCK", err)
	}
	if err.Error() != unix.ENOLCK.Error() {
		t.Errorf("testo %q, atteso %q", err.Error(), unix.ENOLCK.Error())
	}
	if dopo := fdAperti(t); dopo != prima {
		t.Errorf("descrittori aperti %d → %d", prima, dopo)
	}
}
