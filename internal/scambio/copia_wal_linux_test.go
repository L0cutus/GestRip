//go:build linux

package scambio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// copiaVeraInScambioPrima fa, in dati/scambio-prima/rif, la copia come la fa oggi il binario vecchio
// (CopiaPerIlRitorno da un database aperto e migrato con db.Apri) e dà il percorso della copia e la cartella aperta.
func copiaVeraInScambioPrima(t *testing.T) (string, int) {
	t.Helper()
	dati := t.TempDir()
	d, err := db.Apri(filepath.Join(dati, NomeDatabase))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Migra(context.Background(), clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	cartella := filepath.Join(dati, CartellaCopie, "rif")
	if err := os.MkdirAll(cartella, 0o700); err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(cartella, NomeDatabase)
	if err := d.CopiaPerIlRitorno(context.Background(), copia, clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	cfd, err := unix.Open(cartella, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(cfd) })
	return copia, cfd
}

// Voce 49 delle domande aperte (slice 223, D-230): la copia appena fatta passa; la stessa copia aperta come la apre
// serve (WAL), scritta e chiusa in modo ordinato resta un file solo ma con l'intestazione in WAL, e si rifiuta.
func TestControllaCopiaInIntestazioneWAL(t *testing.T) {
	nonDaRoot(t)
	a := &ambiente{fstat: unix.Fstat}
	u := Utente{Uid: uint32(os.Getuid()), Gid: uint32(os.Getgid())}

	t.Run("copia appena fatta", func(t *testing.T) {
		_, cfd := copiaVeraInScambioPrima(t)
		if _, err := a.controllaCopiaIn(cfd, u); err != nil {
			t.Fatalf("la copia appena fatta deve passare: %v", err)
		}
	})

	t.Run("aperta in WAL e chiusa", func(t *testing.T) {
		copia, cfd := copiaVeraInScambioPrima(t)
		d, err := db.Apri(copia)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Scrittura.Exec(`CREATE TABLE prova_serve (x INTEGER); INSERT INTO prova_serve VALUES (1)`); err != nil {
			t.Fatal(err)
		}
		if err := d.Chiudi(); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"-wal", "-shm", "-journal"} {
			if _, err := os.Lstat(copia + s); err == nil {
				t.Fatalf("dopo la chiusura ordinata c'è ancora %s", s)
			}
		}
		b, err := os.ReadFile(copia)
		if err != nil || len(b) < 20 || b[18] != 2 || b[19] != 2 {
			t.Fatalf("intestazione non in WAL: %v", err)
		}
		_, err = a.controllaCopiaIn(cfd, u)
		if err == nil || !strings.Contains(err.Error(), "WAL") || !errors.As(err, new(erroreDiPubblico)) {
			t.Fatalf("copia con l'intestazione in WAL accettata o messaggio poco chiaro: %v", err)
		}
	})
}

// intestazione dà 20 byte che cominciano come un database SQLite, con i byte 18 e 19 dati.
func intestazione(b18, b19 byte) []byte {
	b := append([]byte(intestazioneSQLite), 1, 0, b18, b19)
	return b
}

// IntestazioneInWAL (slice 223, secondo giro): basta uno dei due byte a 2; servono 20 byte e il prefisso di SQLite.
func TestIntestazioneInWAL(t *testing.T) {
	nonSQLite := append([]byte("Non sono un SQLite\x00"), 0)
	nonSQLite[18] = 2
	for _, c := range []struct {
		nome string
		b    []byte
		wal  bool
	}{
		{"journal classico", intestazione(1, 1), false},
		{"WAL", intestazione(2, 2), true},
		{"solo il byte 18", intestazione(2, 1), true},
		{"solo il byte 19", intestazione(1, 2), true},
		{"corta", intestazione(2, 2)[:19], false},
		{"vuota", nil, false},
		{"non SQLite con il byte 18 a 2", nonSQLite, false},
	} {
		if g := IntestazioneInWAL(c.b); g != c.wal {
			t.Errorf("%s: %v, voluto %v", c.nome, g, c.wal)
		}
	}
}

// copiaNonInWAL su file scritti a mano: il solo byte 18 o il solo 19 a 2 rifiutano; un file di 19 byte (intestazione
// incompleta) e uno non SQLite con il byte 18 a 2 passano; un altro inode o dispositivo da quello controllato, o un file
// che non è normale (una FIFO), si rifiutano.
func TestCopiaNonInWALSuFile(t *testing.T) {
	nonDaRoot(t)
	a := &ambiente{fstat: unix.Fstat}
	prepara := func(t *testing.T, contenuto []byte) (int, infoFile) {
		t.Helper()
		dir := t.TempDir()
		p := filepath.Join(dir, NomeDatabase)
		if err := os.WriteFile(p, contenuto, 0o600); err != nil {
			t.Fatal(err)
		}
		cfd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = unix.Close(cfd) })
		var st unix.Stat_t
		if err := unix.Stat(p, &st); err != nil {
			t.Fatal(err)
		}
		return cfd, infoFile{presente: true, dimensione: st.Size, dev: uint64(st.Dev), ino: st.Ino}
	}
	nonSQLite := append([]byte("Non sono un SQLite\x00"), 0, 0, 0, 0)
	nonSQLite[18] = 2
	for _, c := range []struct {
		nome      string
		b         []byte
		cambia    func(*infoFile)
		rifiutata string
	}{
		{"solo il byte 18", intestazione(2, 1), nil, "WAL"},
		{"solo il byte 19", intestazione(1, 2), nil, "WAL"},
		{"19 byte", intestazione(2, 2)[:19], nil, ""},
		{"non SQLite", nonSQLite, nil, ""},
		{"journal classico", append(intestazione(1, 1), make([]byte, 100)...), nil, ""},
		{"altro inode", intestazione(1, 1), func(i *infoFile) { i.ino ^= 1 }, "cambiata durante il controllo"},
		{"altro dispositivo", intestazione(1, 1), func(i *infoFile) { i.dev ^= 1 }, "cambiata durante il controllo"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			cfd, info := prepara(t, c.b)
			if c.cambia != nil {
				c.cambia(&info)
			}
			err := a.copiaNonInWAL(cfd, info)
			switch {
			case c.rifiutata == "" && err != nil:
				t.Fatalf("rifiutata: %v", err)
			case c.rifiutata != "" && (err == nil || !strings.Contains(err.Error(), c.rifiutata)):
				t.Fatalf("non rifiutata o messaggio sbagliato: %v", err)
			}
		})
	}
	t.Run("FIFO", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, NomeDatabase)
		if err := unix.Mkfifo(p, 0o600); err != nil {
			t.Fatal(err)
		}
		var st unix.Stat_t
		if err := unix.Stat(p, &st); err != nil {
			t.Fatal(err)
		}
		cfd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = unix.Close(cfd) }()
		if err := a.copiaNonInWAL(cfd, infoFile{presente: true, dev: uint64(st.Dev), ino: st.Ino}); err == nil {
			t.Fatal("FIFO accettata")
		}
	})
}

// M10 (slice 223, terzo giro): gestrip.db è un collegamento a un file con l'intestazione in journal; anche con il
// dispositivo e l'inode del file vero, copiaNonInWAL non lo segue (O_NOFOLLOW) e si rifiuta.
func TestCopiaNonInWALNonSegueICollegamenti(t *testing.T) {
	nonDaRoot(t)
	a := &ambiente{fstat: unix.Fstat}
	dir := t.TempDir()
	vero := filepath.Join(t.TempDir(), "vero.db")
	if err := os.WriteFile(vero, intestazione(1, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(vero, filepath.Join(dir, NomeDatabase)); err != nil {
		t.Fatal(err)
	}
	var st unix.Stat_t
	if err := unix.Stat(vero, &st); err != nil {
		t.Fatal(err)
	}
	cfd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(cfd) }()
	if err := a.copiaNonInWAL(cfd, infoFile{presente: true, dimensione: st.Size, dev: uint64(st.Dev), ino: st.Ino}); err == nil {
		t.Fatal("collegamento seguito")
	}
}
