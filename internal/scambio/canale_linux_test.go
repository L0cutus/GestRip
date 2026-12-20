//go:build linux

package scambio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Il canale della macchina (slice 213, D-223): l'aiutante lo rilegge da sé dal file dell'apparecchio e rifà
// l'ammissione con quello; un file che non si legge ferma l'installazione prima di copiare.
func TestCanaleDellaMacchinaNellAiutante(t *testing.T) {
	t.Run("illeggibile", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.canale = func() (string, error) { return "", errors.New("riga 3: chiave sconosciuta") }
		copiato := false
		p.a.installa = func(string, string, pacchetto.Risultato, string, string, string) error { copiato = true; return nil }
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "canale della macchina")
		if copiato {
			t.Fatal("installata lo stesso")
		}
	})
	t.Run("beta su una macchina stabile", func(t *testing.T) {
		p := nuovaProva(t)
		p.sorgente, p.pub, p.priv = pacchettoFirmato(t, "1.3.0-beta.1")
		p.richiedi(t, "1.3.0-beta.1")
		p.a.canale = func() (string, error) { return "stabile", nil }
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "la macchina è sul canale stabile")
	})
}

// Il canale vero dell'aiutante (canaleDa): file e cartella dell'utente atteso (root nel programma, qui chi lancia i
// test) e non scrivibili da gruppo e altri, come sshd e sudo; se no rifiuto con il motivo. File che manca: stabile.
func TestCanaleDaFileDellaMacchina(t *testing.T) {
	io := uint32(os.Getuid())
	prepara := func(t *testing.T, testo string) (string, string) {
		dir := filepath.Join(t.TempDir(), "gestrip")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(dir, "apparecchio.conf")
		if testo != "" {
			if err := os.WriteFile(f, []byte(testo), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir, f
	}
	_, f := prepara(t, "aggiornamenti_canale = beta\n")
	if c, err := canaleDa(f, io); err != nil || c != "beta" {
		t.Fatalf("beta: %q %v", c, err)
	}
	_, f = prepara(t, "backup_chiavetta = /mnt/x\n")
	if c, err := canaleDa(f, io); err != nil || c != "stabile" {
		t.Fatalf("senza riga: %q %v", c, err)
	}
	_, f = prepara(t, "")
	if c, err := canaleDa(f, io); err != nil || c != "stabile" {
		t.Fatalf("file che manca: %q %v", c, err)
	}
	casi := []struct {
		nome  string
		rompi func(t *testing.T, dir, f string)
		uid   uint32
		dice  string
	}{
		{"file di un altro utente", nil, io + 1, "non è di root"},
		{"file scrivibile dal gruppo", func(t *testing.T, _, f string) { cambia(t, f, 0o664) }, io, "scrivibile"},
		{"file scrivibile da tutti", func(t *testing.T, _, f string) { cambia(t, f, 0o646) }, io, "scrivibile"},
		{"cartella scrivibile dal gruppo", func(t *testing.T, dir, _ string) { cambia(t, dir, 0o775) }, io, "scrivibile"},
		{"file collegamento", func(t *testing.T, dir, f string) {
			altro := filepath.Join(dir, "vero.conf")
			if err := os.Rename(f, altro); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(altro, f); err != nil {
				t.Fatal(err)
			}
		}, io, "link"},
		{"file che è una cartella", func(t *testing.T, _, f string) {
			if err := os.Remove(f); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(f, 0o755); err != nil {
				t.Fatal(err)
			}
		}, io, "file normale"},
		{"canale sconosciuto", func(t *testing.T, _, f string) {
			if err := os.WriteFile(f, []byte("aggiornamenti_canale = nightly\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, io, "aggiornamenti_canale"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dir, f := prepara(t, "aggiornamenti_canale = beta\n")
			if c.rompi != nil {
				c.rompi(t, dir, f)
			}
			if canale, err := canaleDa(f, c.uid); err == nil || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("%q %v, atteso con %q", canale, err, c.dice)
			}
		})
	}
	// Nel giro dell'aiutante il rifiuto è «fallito» prima della copia, con il motivo.
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	_, f = prepara(t, "aggiornamenti_canale = beta\n")
	cambia(t, f, 0o666)
	p.a.canale = func() (string, error) { return canaleDa(f, io) }
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "canale della macchina")
	if !strings.Contains(err.Error(), "scrivibile") {
		t.Fatalf("motivo: %v", err)
	}
}

func cambia(t *testing.T, p string, m os.FileMode) {
	t.Helper()
	if err := os.Chmod(p, m); err != nil {
		t.Fatal(err)
	}
}
