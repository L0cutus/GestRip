package media

import (
	"os"
	"path/filepath"
	"strconv"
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

// Slice 144b-bis (D-135): Manca dice, senza leggere il file, se il file della chiave non c'è nella cartella dell'archivio,
// che c'è. Serve al giro della conservazione per contare prima di toccare qualcosa i file che mancano (archivio vuoto,
// disco non montato). Tutto il resto (file presente anche se guasto, chiave non valida, cartella mancante, che è un file
// o che non si legge) è «no».
func TestManca(t *testing.T) {
	buono := []byte("contenuto inventato di una foto")
	k := impronta(buono)
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, a *Archivio, dir string) string
		manca   bool
		daRoot  bool
	}{
		{"file mancante, cartella con altri file", func(t *testing.T, a *Archivio, _ string) string {
			salva(t, a, []byte("un altro"))
			return k
		}, true, true},
		{"file mancante, cartella vuota", func(t *testing.T, _ *Archivio, dir string) string {
			cartella(t, dir)
			return k
		}, true, true},
		{"file buono", func(t *testing.T, a *Archivio, _ string) string { return salva(t, a, buono) }, false, true},
		{"file guasto ma presente", func(t *testing.T, _ *Archivio, dir string) string {
			scrivi(t, dir, k, []byte("un altro contenuto"), 0o400)
			return k
		}, false, true},
		{"file vuoto", func(t *testing.T, _ *Archivio, dir string) string {
			scrivi(t, dir, k, nil, 0o400)
			return k
		}, false, true},
		{"una cartella con il nome", func(t *testing.T, _ *Archivio, dir string) string {
			cartella(t, dir)
			if err := os.Mkdir(filepath.Join(dir, k), 0o700); err != nil {
				t.Fatal(err)
			}
			return k
		}, false, true},
		{"un link rotto con il nome", func(t *testing.T, _ *Archivio, dir string) string {
			cartella(t, dir)
			if err := os.Symlink(filepath.Join(dir, "non-c-e"), filepath.Join(dir, k)); err != nil {
				t.Fatal(err)
			}
			return k
		}, false, true},
		{"cartella dell'archivio che è un link a una cartella vuota (disco montato altrove, revisione)", func(t *testing.T, _ *Archivio, dir string) string {
			vera := dir + "-disco"
			cartella(t, vera)
			if err := os.Symlink(vera, dir); err != nil {
				t.Fatal(err)
			}
			return k
		}, true, true},
		{"chiave non valida", func(t *testing.T, _ *Archivio, dir string) string {
			cartella(t, dir)
			return "non-una-chiave"
		}, false, true},
		{"cartella dell'archivio mancante", func(t *testing.T, _ *Archivio, _ string) string { return k }, false, true},
		{"cartella dell'archivio che è un file", func(t *testing.T, _ *Archivio, dir string) string {
			if err := os.WriteFile(dir, []byte("non una cartella"), 0o600); err != nil {
				t.Fatal(err)
			}
			return k
		}, false, true},
		{"cartella senza permesso", func(t *testing.T, a *Archivio, dir string) string {
			salva(t, a, []byte("un altro"))
			togliPermessi(t, dir, 0o600)
			return k
		}, false, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			if !c.daRoot && os.Geteuid() == 0 {
				t.Skip("da root i permessi non contano")
			}
			a, dir := archivio(t)
			if got := a.Manca(c.prepara(t, a, dir)); got != c.manca {
				t.Errorf("Manca: %v, atteso %v", got, c.manca)
			}
		})
	}
}

// Slice 144b-bis (D-135 aggiornata): Disponibile dice se la cartella dell'archivio c'è e ha almeno un oggetto. Senza la
// cartella (anche un link a un disco non montato) o senza nessun oggetto (solo temporanei, nomi che non sono chiavi,
// file vuoti) «no» senza errore: il giro della conservazione lo tratta come l'archivio vuoto. La cartella che c'è ma non
// è una cartella, o che non si legge, è un errore e non diventa mai «no».
func TestDisponibile(t *testing.T) {
	for _, c := range []struct {
		nome        string
		prepara     func(t *testing.T, a *Archivio, dir string)
		disponibile bool
		errore      bool
		daRoot      bool
	}{
		{"un oggetto", func(t *testing.T, a *Archivio, _ string) { salva(t, a, []byte("una foto")) }, true, false, true},
		{"un oggetto fra tanti altri nomi", func(t *testing.T, a *Archivio, dir string) {
			for i := range 300 {
				scrivi(t, dir, ".upload-"+strconv.Itoa(i), []byte("x"), 0o600)
			}
			salva(t, a, []byte("una foto"))
		}, true, false, true},
		{"cartella che manca", func(*testing.T, *Archivio, string) {}, false, false, true},
		{"link a un disco non montato", func(t *testing.T, _ *Archivio, dir string) {
			if err := os.Symlink(dir+"-disco-non-montato", dir); err != nil {
				t.Fatal(err)
			}
		}, false, false, true},
		{"link a un disco montato", func(t *testing.T, _ *Archivio, dir string) {
			vera := dir + "-disco"
			scrivi(t, vera, impronta([]byte("una foto")), []byte("una foto"), 0o400)
			if err := os.Symlink(vera, dir); err != nil {
				t.Fatal(err)
			}
		}, true, false, true},
		{"cartella vuota", func(t *testing.T, _ *Archivio, dir string) { cartella(t, dir) }, false, false, true},
		{"solo nomi che non sono oggetti", func(t *testing.T, _ *Archivio, dir string) {
			scrivi(t, dir, ".upload-123", []byte("temporaneo"), 0o600)
			scrivi(t, dir, "non-una-chiave", []byte("x"), 0o600)
			scrivi(t, dir, impronta([]byte("vuoto")), nil, 0o600)
			if err := os.Mkdir(filepath.Join(dir, impronta([]byte("cartella"))), 0o700); err != nil {
				t.Fatal(err)
			}
			// Revisione della seconda parte: un link con il nome di una chiave verso un file pieno non è un oggetto
			// (come per Oggetto), quindi non rende disponibile l'archivio.
			fuori := dir + "-fuori"
			scrivi(t, fuori, "foto", []byte("una foto"), 0o600)
			if err := os.Symlink(filepath.Join(fuori, "foto"), filepath.Join(dir, impronta([]byte("una foto")))); err != nil {
				t.Fatal(err)
			}
		}, false, false, true},
		{"cartella che è un file", func(t *testing.T, _ *Archivio, dir string) {
			if err := os.WriteFile(dir, []byte("non una cartella"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, false, true, true},
		{"cartella che non si elenca", func(t *testing.T, a *Archivio, dir string) {
			salva(t, a, []byte("una foto"))
			togliPermessi(t, dir, 0o300)
		}, false, true, false},
		{"cartella che non si attraversa", func(t *testing.T, a *Archivio, dir string) {
			salva(t, a, []byte("una foto"))
			togliPermessi(t, dir, 0o600)
		}, false, true, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			if !c.daRoot && os.Geteuid() == 0 {
				t.Skip("da root i permessi non contano")
			}
			a, dir := archivio(t)
			c.prepara(t, a, dir)
			d, err := a.Disponibile()
			if d != c.disponibile || (err != nil) != c.errore {
				t.Errorf("Disponibile: %v, %v; attesi %v, errore %v", d, err, c.disponibile, c.errore)
			}
		})
	}
}
