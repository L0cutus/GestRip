package giornale

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Il lucchetto di serve (slice 285, D-287): più serve insieme, mai con l'aiutante.
func TestLucchettoServe(t *testing.T) {
	d := t.TempDir()
	if _, err := EscludiServe(d); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("senza il file: %v", err)
	}
	if voci, err := os.ReadDir(d); err != nil || len(voci) != 0 {
		t.Fatalf("l'esclusivo ha creato qualcosa: %v %v", voci, err)
	}
	primo, err := TieniServe(d)
	if err != nil {
		t.Fatal(err)
	}
	secondo, err := TieniServe(d)
	if err != nil {
		t.Fatalf("due serve non convivono: %v", err)
	}
	if fi, err := os.Stat(filepath.Join(d, NomeLucchettoServe)); err != nil || fi.Mode() != 0o600 {
		t.Fatalf("permessi: %v %v", fi, err)
	}
	if fl, err := unix.FcntlInt(primo.f.Fd(), unix.F_GETFD, 0); err != nil || fl&unix.FD_CLOEXEC == 0 {
		t.Errorf("il lucchetto passa ai figli: %v", err)
	}
	if err := primo.Rilascia(); err != nil {
		t.Fatal(err)
	}
	if _, err := EscludiServe(d); !errors.Is(err, ErrOccupato) {
		t.Fatalf("con un serve vivo: %v", err)
	}
	if err := errors.Join(secondo.Rilascia(), secondo.Rilascia(), (*LucchettoServe)(nil).Rilascia()); err != nil {
		t.Fatal(err)
	}
	ex, err := EscludiServe(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TieniServe(d); !errors.Is(err, ErrOccupato) {
		t.Errorf("serve parte con l'aiutante al lavoro: %v", err)
	}
	if err := PreparaLucchettoServe(d); err != nil { // il file c'è e non si prende niente
		t.Error(err)
	}
	if err := ex.Rilascia(); err != nil {
		t.Fatal(err)
	}
}

// Root non lascia un file suo nella cartella dell'utente del servizio, che poi non partirebbe più; quello che c'è lo usa.
func TestLucchettoServeDaRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("la cartella della prova sarebbe di root")
	}
	d := t.TempDir()
	uidEffettivo = func() int { return 0 }
	defer func() { uidEffettivo = os.Geteuid }()
	if _, err := TieniServe(d); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("creato da root: %v", err)
	}
	if voci, err := os.ReadDir(d); err != nil || len(voci) != 0 {
		t.Fatalf("%v %v", voci, err)
	}
	uidEffettivo = os.Geteuid
	if err := PreparaLucchettoServe(d); err != nil {
		t.Fatal(err)
	}
	uidEffettivo = func() int { return 0 }
	l, err := TieniServe(d)
	if err := errors.Join(err, l.Rilascia()); err != nil {
		t.Error(err)
	}
}

// L'esclusivo lo apre root nella cartella dell'utente del servizio: niente collegamenti, FIFO o altro, e senza fermarsi ad aspettare.
func TestLucchettoServeSoloFileNormale(t *testing.T) {
	for nome, metti := range map[string]func(p string) error{
		"collegamento": func(p string) error {
			vero := filepath.Join(filepath.Dir(p), "vero")
			return errors.Join(os.WriteFile(vero, nil, 0o600), os.Symlink(vero, p))
		},
		"fifo":     func(p string) error { return unix.Mkfifo(p, 0o600) },
		"cartella": func(p string) error { return os.Mkdir(p, 0o700) },
	} {
		t.Run(nome, func(t *testing.T) {
			d := t.TempDir()
			if err := metti(filepath.Join(d, NomeLucchettoServe)); err != nil {
				t.Fatal(err)
			}
			fatto := make(chan error, 2)
			go func() {
				_, err := EscludiServe(d)
				fatto <- err
				_, err = TieniServe(d)
				fatto <- err
			}()
			for range 2 {
				select {
				case err := <-fatto:
					if err == nil || errors.Is(err, ErrOccupato) {
						t.Errorf("accettato: %v", err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("fermo ad aspettare")
				}
			}
		})
	}
}
