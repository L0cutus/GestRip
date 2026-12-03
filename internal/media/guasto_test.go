package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Slice 144b (D-134): dopo un Leggi non riuscito, GuastoDelFile dice se la colpa è del file soltanto (manca, o non è
// l'oggetto del suo nome) o di qualcos'altro (la cartella, i permessi, il disco), che non si salta.
func TestGuastoDelFile(t *testing.T) {
	buono := []byte("contenuto inventato di una foto")
	k := impronta(buono)
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, a *Archivio, dir string) string // dà la chiave da guardare
		motivo  string
		ok      bool
		daRoot  bool // il caso vale anche da root
	}{
		{"file mancante", func(t *testing.T, a *Archivio, dir string) string {
			salva(t, a, []byte("un altro"))
			return k
		}, GuastoMancante, true, true},
		{"contenuto diverso", func(t *testing.T, _ *Archivio, dir string) string {
			scrivi(t, dir, k, []byte("contenuto di un'altra foto"), 0o400)
			return k
		}, GuastoContenuto, true, true},
		{"file vuoto", func(t *testing.T, _ *Archivio, dir string) string {
			scrivi(t, dir, k, nil, 0o400)
			return k
		}, GuastoContenuto, true, true},
		{"oltre il massimo", func(t *testing.T, _ *Archivio, dir string) string {
			scrivi(t, dir, k, make([]byte, MaxByte+1), 0o400)
			return k
		}, GuastoContenuto, true, true},
		{"una cartella con il nome", func(t *testing.T, _ *Archivio, dir string) string {
			cartella(t, dir)
			if err := os.Mkdir(filepath.Join(dir, k), 0o700); err != nil {
				t.Fatal(err)
			}
			return k
		}, GuastoContenuto, true, true},
		{"un link con il nome", func(t *testing.T, a *Archivio, dir string) string {
			altro := salva(t, a, buono[1:])
			if err := os.Symlink(filepath.Join(dir, altro), filepath.Join(dir, k)); err != nil {
				t.Fatal(err)
			}
			return k
		}, GuastoContenuto, true, true},
		{"file buono", func(t *testing.T, a *Archivio, _ string) string { return salva(t, a, buono) }, "", false, true},
		{"chiave non valida", func(t *testing.T, a *Archivio, _ string) string {
			salva(t, a, buono)
			return strings.ToUpper(k)
		}, "", false, true},
		{"cartella dell'archivio mancante", func(t *testing.T, _ *Archivio, _ string) string { return k }, "", false, true},
		{"cartella dell'archivio che è un file", func(t *testing.T, _ *Archivio, dir string) string {
			if err := os.WriteFile(dir, []byte("non una cartella"), 0o600); err != nil {
				t.Fatal(err)
			}
			return k
		}, "", false, true},
		{"cartella senza permesso", func(t *testing.T, a *Archivio, dir string) string {
			salva(t, a, []byte("un altro"))
			togliPermessi(t, dir, 0o600)
			return k
		}, "", false, false},
		{"file senza permesso di lettura", func(t *testing.T, a *Archivio, dir string) string {
			salva(t, a, buono)
			togliPermessi(t, filepath.Join(dir, k), 0o000)
			return k
		}, "", false, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			if !c.daRoot && os.Geteuid() == 0 {
				t.Skip("da root i permessi non contano")
			}
			a, dir := archivio(t)
			chiave := c.prepara(t, a, dir)
			if _, err := a.Leggi(chiave); err == nil && c.ok {
				t.Fatal("Leggi riuscita")
			}
			if motivo, ok := a.GuastoDelFile(chiave); motivo != c.motivo || ok != c.ok {
				t.Errorf("GuastoDelFile: %q, %v; attesi %q, %v", motivo, ok, c.motivo, c.ok)
			}
		})
	}
}

func salva(t *testing.T, a *Archivio, b []byte) string {
	t.Helper()
	k, err := a.Salva(b)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func cartella(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}

func scrivi(t *testing.T, dir, k string, b []byte, perm os.FileMode) {
	t.Helper()
	cartella(t, dir)
	if err := os.WriteFile(filepath.Join(dir, k), b, perm); err != nil {
		t.Fatal(err)
	}
}

// togliPermessi mette perm a p e lo rimette a 0700 alla fine (per la pulizia della cartella temporanea).
func togliPermessi(t *testing.T, p string, perm os.FileMode) {
	t.Helper()
	if err := os.Chmod(p, perm); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o700) })
}
