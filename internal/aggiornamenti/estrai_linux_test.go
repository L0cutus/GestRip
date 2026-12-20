//go:build linux

package aggiornamenti

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// L'estrazione accetta solo cartelle e file normali con percorsi puliti, dentro i tetti; tutto il resto si rifiuta.
func TestEstrazioneSicura(t *testing.T) {
	buono := []voceTar{{nome: "bin/", tipo: tar.TypeDir}, {nome: "bin/gestrip", tipo: tar.TypeReg, contenuto: "x", modo: 0o755},
		{nome: "a/b/c.txt", tipo: tar.TypeReg, contenuto: "ciao"}}
	dest := filepath.Join(t.TempDir(), "fuori")
	if err := estraiTar(scriviTarFile(t, buono), dest, 1<<20); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "a", "b", "c.txt")); err != nil || string(b) != "ciao" {
		t.Fatalf("%q %v", b, err)
	}
	if fi, err := os.Lstat(filepath.Join(dest, "bin")); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("cartella del tar: %v %v", fi.Mode(), err)
	}
	lungo := strings.Repeat(strings.Repeat("p", 200)+"/", 5) // con il nome finale supera pacchetto.MassimoPercorso, ogni pezzo sotto MassimoNome
	casi := []struct {
		nome  string
		voci  []voceTar
		dice  string
		tetto int64
	}{
		{"percorso assoluto", []voceTar{{nome: "/etc/passwd", tipo: tar.TypeReg, contenuto: "x"}}, "percorso", 0},
		{"risale", []voceTar{{nome: "../fuori", tipo: tar.TypeReg, contenuto: "x"}}, "percorso", 0},
		{"risale in mezzo", []voceTar{{nome: "a/../../fuori", tipo: tar.TypeReg, contenuto: "x"}}, "percorso", 0},
		{"punto iniziale", []voceTar{{nome: "./a", tipo: tar.TypeReg, contenuto: "x"}}, "percorso", 0},
		{"barra rovescia", []voceTar{{nome: `a\b`, tipo: tar.TypeReg, contenuto: "x"}}, "percorso", 0},
		{"collegamento simbolico", []voceTar{{nome: "l", tipo: tar.TypeSymlink, collegamento: "/etc"}}, "tipo", 0},
		{"collegamento fisico", []voceTar{{nome: "a", tipo: tar.TypeReg, contenuto: "x"}, {nome: "b", tipo: tar.TypeLink, collegamento: "a"}}, "tipo", 0},
		{"dispositivo", []voceTar{{nome: "d", tipo: tar.TypeChar}}, "tipo", 0},
		{"fifo", []voceTar{{nome: "f", tipo: tar.TypeFifo}}, "tipo", 0},
		{"ripetuto", []voceTar{{nome: "a", tipo: tar.TypeReg, contenuto: "x"}, {nome: "a", tipo: tar.TypeReg, contenuto: "y"}}, "due volte", 0},
		{"file sotto un file", []voceTar{{nome: "a", tipo: tar.TypeReg, contenuto: "x"}, {nome: "a/b", tipo: tar.TypeReg, contenuto: "y"}}, "", 0},
		{"carattere di controllo", []voceTar{{nome: "a\x01b", tipo: tar.TypeReg, contenuto: "x", formato: tar.FormatGNU}}, "percorso", 0},
		{"UTF-8 non valido", []voceTar{{nome: "a\xffb", tipo: tar.TypeReg, contenuto: "x", formato: tar.FormatGNU}}, "percorso", 0},
		{"percorso troppo lungo", []voceTar{{nome: lungo + strings.Repeat("q", 30), tipo: tar.TypeReg, contenuto: "x"}}, "(troppo lungo)", 0},
		{"nome troppo lungo", []voceTar{{nome: strings.Repeat("n", 256), tipo: tar.TypeReg, contenuto: "x"}}, "nome troppo lungo", 0},
		{"oltre il tetto", []voceTar{{nome: "a", tipo: tar.TypeReg, contenuto: strings.Repeat("x", 100)}}, "tetto", 50},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			tetto := c.tetto
			if tetto == 0 {
				tetto = 1 << 20
			}
			// dest sta in una cartella dove non c'è nient'altro: qualsiasi nome nuovo accanto (fuori, etc, …) è una fuga.
			dest := filepath.Join(t.TempDir(), "dentro", "dest")
			if err := os.Mkdir(filepath.Dir(dest), 0o700); err != nil {
				t.Fatal(err)
			}
			err := estraiTar(scriviTarFile(t, c.voci), dest, tetto)
			if err == nil || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("%v, atteso con %q", err, c.dice)
			}
			for _, d := range []string{filepath.Dir(dest), filepath.Dir(filepath.Dir(dest))} {
				voci, err := os.ReadDir(d)
				if err != nil || len(voci) != 1 {
					t.Fatalf("scritto fuori in %s: %v %v", d, voci, err)
				}
			}
		})
	}
	t.Run("troppe voci", func(t *testing.T) {
		var voci []voceTar
		for i := range massimoVoci + 1 {
			voci = append(voci, voceTar{nome: "d" + strings.Repeat("x", i%7) + "/" + string(rune('a'+i%26)) + "-" + itoa(i), tipo: tar.TypeReg})
		}
		err := estraiTar(scriviTarFile(t, voci), filepath.Join(t.TempDir(), "fuori"), 1<<30)
		if err == nil || !strings.Contains(err.Error(), "voci") {
			t.Fatalf("%v", err)
		}
	})
	// Un file che dichiara più di pacchetto.MassimoPerFile si rifiuta dall'intestazione, anche con il tetto totale largo.
	t.Run("file oltre il tetto per file", func(t *testing.T) {
		var b bytes.Buffer
		w := tar.NewWriter(&b)
		if err := w.WriteHeader(&tar.Header{Name: "grande", Typeflag: tar.TypeReg, Mode: 0o644, Size: pacchetto.MassimoPerFile + 1}); err != nil {
			t.Fatal(err)
		}
		b.Write(make([]byte, 4096))
		p := filepath.Join(t.TempDir(), "p.tar")
		if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		err := estraiTar(p, filepath.Join(t.TempDir(), "fuori"), 1<<62)
		if err == nil || !strings.Contains(err.Error(), "per file") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("cartella di destinazione già presente", func(t *testing.T) {
		dest := t.TempDir()
		if err := estraiTar(scriviTarFile(t, buono), dest, 1<<20); err == nil {
			t.Fatal("estratto in una cartella che c'era già")
		}
	})
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	s := ""
	for ; i > 0; i /= 10 {
		s = string(rune('0'+i%10)) + s
	}
	return s
}

func scriviTarFile(t *testing.T, voci []voceTar) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.tar")
	if err := os.WriteFile(p, scriviTar(t, voci), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
