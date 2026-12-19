package disco

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// chiamateFinte dà un renameat2 che risponde sempre errR (nil: rinomina vera) e un linkat che risponde errL (nil:
// collegamento vero); conta le chiamate a linkat.
func chiamateFinte(errR, errL error, linkChiamato *int) Chiamate {
	return Chiamate{
		Renameat2: func(dfd int, da string, adfd int, a string, flag uint) error {
			if errR == nil {
				return unix.Renameat2(dfd, da, adfd, a, flag)
			}
			return errR
		},
		Linkat: func(dfd int, da string, adfd int, a string, flag int) error {
			*linkChiamato++
			if errL == nil {
				return unix.Linkat(dfd, da, adfd, a, flag)
			}
			return errL
		},
	}
}

// preparaRinomina crea da con un contenuto noto; a non c'è.
func preparaRinomina(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	da, a := filepath.Join(dir, "x.parziale"), filepath.Join(dir, "x")
	if err := os.WriteFile(da, []byte("nuovo"), 0o600); err != nil {
		t.Fatal(err)
	}
	return da, a
}

func pubblicato(t *testing.T, da, a string) {
	t.Helper()
	if b, err := os.ReadFile(a); err != nil || string(b) != "nuovo" {
		t.Errorf("nome nuovo: %q %v", b, err)
	}
	if _, err := os.Lstat(da); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("il vecchio nome c'è ancora: %v", err)
	}
}

func TestRinominaConRipiegoRenameat2Riuscito(t *testing.T) {
	da, a := preparaRinomina(t)
	n := 0
	if err := RinominaConRipiego(da, a, chiamateFinte(nil, nil, &n)); err != nil {
		t.Fatal(err)
	}
	pubblicato(t, da, a)
	if n != 0 {
		t.Errorf("linkat chiamata %d volte dopo una rinomina riuscita", n)
	}
	// Le chiamate di sistema vere fanno lo stesso.
	da, a = preparaRinomina(t)
	if err := RinominaConRipiego(da, a, Chiamate{Renameat2: unix.Renameat2, Linkat: unix.Linkat}); err != nil {
		t.Fatal(err)
	}
	pubblicato(t, da, a)
}

// Un errore di renameat2 che non sia EINVAL o ENOSYS torna come *os.LinkError «rename» e link non si tenta.
func TestRinominaConRipiegoAltroErroreNonRipiega(t *testing.T) {
	for _, e := range []error{unix.EACCES, unix.EEXIST, unix.EXDEV, unix.EPERM} {
		da, a := preparaRinomina(t)
		n := 0
		err := RinominaConRipiego(da, a, chiamateFinte(e, nil, &n))
		var le *os.LinkError
		if !errors.As(err, &le) || le.Op != "rename" || le.Old != da || le.New != a || !errors.Is(err, e) {
			t.Errorf("%v: errore %#v, atteso *os.LinkError rename", e, err)
		}
		if n != 0 {
			t.Errorf("%v: linkat chiamata %d volte", e, n)
		}
		if _, err := os.Lstat(a); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%v: il nome nuovo c'è: %v", e, err)
		}
	}
}

// EINVAL e ENOSYS (FUSE senza rename2, CIFS, 9p): link e poi il vecchio nome si toglie.
func TestRinominaConRipiegoSuLink(t *testing.T) {
	for _, e := range []error{unix.EINVAL, unix.ENOSYS} {
		da, a := preparaRinomina(t)
		n := 0
		if err := RinominaConRipiego(da, a, chiamateFinte(e, nil, &n)); err != nil {
			t.Fatalf("%v: %v", e, err)
		}
		if n != 1 {
			t.Errorf("%v: linkat chiamata %d volte", e, n)
		}
		pubblicato(t, da, a)
	}
}

// Il nome nuovo c'è già: link non sovrascrive, *os.LinkError «link» con fs.ErrExist, i due file restano com'erano.
func TestRinominaConRipiegoLinkSuNomeCheCe(t *testing.T) {
	da, a := preparaRinomina(t)
	if err := os.WriteFile(a, []byte("vecchio"), 0o600); err != nil {
		t.Fatal(err)
	}
	n := 0
	err := RinominaConRipiego(da, a, chiamateFinte(unix.EINVAL, nil, &n))
	var le *os.LinkError
	if !errors.As(err, &le) || le.Op != "link" || !errors.Is(err, fs.ErrExist) || errors.Is(err, ErrRinominaNonSupportata) {
		t.Fatalf("errore %#v, atteso *os.LinkError link con fs.ErrExist", err)
	}
	if b, _ := os.ReadFile(a); string(b) != "vecchio" {
		t.Errorf("sovrascritto: %q", b)
	}
	if b, _ := os.ReadFile(da); string(b) != "nuovo" {
		t.Errorf("vecchio nome: %q", b)
	}
}

// Né renameat2 né link: ErrRinominaNonSupportata con le due cause; niente cambia sul disco.
func TestRinominaConRipiegoNonSupportata(t *testing.T) {
	for _, e := range []error{unix.EPERM, unix.EOPNOTSUPP} {
		da, a := preparaRinomina(t)
		n := 0
		err := RinominaConRipiego(da, a, chiamateFinte(unix.ENOSYS, e, &n))
		var ns *ErroreRinominaNonSupportata
		if !errors.Is(err, ErrRinominaNonSupportata) || !errors.As(err, &ns) {
			t.Fatalf("%v: errore %#v, atteso ErrRinominaNonSupportata", e, err)
		}
		if !errors.Is(ns.Rinomina, unix.ENOSYS) || !errors.Is(ns.Collegamento, e) || !errors.Is(err, unix.ENOSYS) || !errors.Is(err, e) {
			t.Errorf("%v: cause %v / %v", e, ns.Rinomina, ns.Collegamento)
		}
		if errors.Is(err, fs.ErrExist) || errors.Is(err, ErrNomeVecchioRimasto) {
			t.Errorf("%v: errore %v risponde anche ad altro", e, err)
		}
		if _, err := os.Lstat(a); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%v: il nome nuovo c'è: %v", e, err)
		}
	}
}

// Link riuscito ma il vecchio nome non si toglie (cartella di partenza senza scrittura): ErrNomeVecchioRimasto con
// la causa; il nome nuovo c'è.
func TestRinominaConRipiegoNomeVecchioRimasto(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root la cartella senza scrittura si scrive lo stesso")
	}
	base := t.TempDir()
	partenza := filepath.Join(base, "partenza")
	if err := os.Mkdir(partenza, 0o700); err != nil {
		t.Fatal(err)
	}
	da, a := filepath.Join(partenza, "x.parziale"), filepath.Join(base, "x")
	if err := os.WriteFile(da, []byte("nuovo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(partenza, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(partenza, 0o700) })
	n := 0
	err := RinominaConRipiego(da, a, chiamateFinte(unix.EINVAL, nil, &n))
	var vr *ErroreNomeVecchioRimasto
	if !errors.Is(err, ErrNomeVecchioRimasto) || !errors.As(err, &vr) || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("errore %#v, atteso ErrNomeVecchioRimasto con EACCES", err)
	}
	var pe *os.PathError
	if vr.Da != da || !errors.As(vr.Err, &pe) || pe.Op != "remove" {
		t.Errorf("dettagli %+v", vr)
	}
	if errors.Is(err, ErrRinominaNonSupportata) {
		t.Errorf("risponde anche a ErrRinominaNonSupportata: %v", err)
	}
	if b, err := os.ReadFile(a); err != nil || string(b) != "nuovo" {
		t.Errorf("nome nuovo: %q %v", b, err)
	}
}

// I testi degli errori di disco (chi chiama li traduce, ma un errore che arriva com'è si deve leggere).
func TestRinominaConRipiegoTestiDegliErrori(t *testing.T) {
	ns := &ErroreRinominaNonSupportata{Rinomina: unix.EINVAL, Collegamento: unix.EPERM}
	if got, want := ns.Error(), "disco: renameat2 RENAME_NOREPLACE e link non supportati (renameat2: invalid argument; "+
		"link: operation not permitted)"; got != want {
		t.Errorf("testo %q, atteso %q", got, want)
	}
	vr := &ErroreNomeVecchioRimasto{Da: "/x/a.parziale", Err: &os.PathError{Op: "remove", Path: "/x/a.parziale", Err: unix.EACCES}}
	if got, want := vr.Error(), "disco: file pubblicato con un collegamento, ma il vecchio nome resta: remove "+
		"/x/a.parziale: permission denied"; got != want {
		t.Errorf("testo %q, atteso %q", got, want)
	}
}

// Il ripiego collega il collegamento simbolico stesso (link senza AT_SYMLINK_FOLLOW), come farebbe renameat2: il
// file a cui punta non prende un secondo nome.
func TestRinominaConRipiegoCollegamentoSimbolico(t *testing.T) {
	dir := t.TempDir()
	bersaglio := filepath.Join(dir, "bersaglio")
	if err := os.WriteFile(bersaglio, []byte("altro"), 0o600); err != nil {
		t.Fatal(err)
	}
	da, a := filepath.Join(dir, "coll"), filepath.Join(dir, "nuovo")
	if err := os.Symlink(bersaglio, da); err != nil {
		t.Fatal(err)
	}
	n := 0
	if err := RinominaConRipiego(da, a, chiamateFinte(unix.EINVAL, nil, &n)); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(a)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("il nome nuovo non è il collegamento: %v %v", fi, err)
	}
	if dest, err := os.Readlink(a); err != nil || dest != bersaglio {
		t.Errorf("punta a %q %v", dest, err)
	}
	var st unix.Stat_t
	if err := unix.Stat(bersaglio, &st); err != nil || st.Nlink != 1 {
		t.Errorf("il bersaglio ha %d nomi (%v), atteso 1", st.Nlink, err)
	}
}
