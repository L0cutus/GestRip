package aggiorna

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// conVersioni è una radice di prova con releases/<v> per ogni versione data.
func conVersioni(t *testing.T, versioni ...string) string {
	t.Helper()
	r := radiceDiProva(t)
	for _, v := range versioni {
		if err := os.Mkdir(filepath.Join(r, CartellaReleases, v), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func corrente(t *testing.T, radice string) string {
	t.Helper()
	v, err := Corrente(radice)
	if err != nil {
		t.Fatal(err)
	}
	return v.String()
}

// soloAttesi controlla che nella radice ci siano solo releases e current (niente collegamenti temporanei rimasti).
func soloAttesi(t *testing.T, radice string) {
	t.Helper()
	voci, _ := os.ReadDir(radice)
	for _, v := range voci {
		if v.Name() != CartellaReleases && v.Name() != NomeCorrente {
			t.Errorf("voce in più nella radice: %s", v.Name())
		}
	}
}

func TestScambiaCorrenteAssente(t *testing.T) {
	r := conVersioni(t, "1.3.0")
	if _, err := Corrente(r); !errors.Is(err, ErrNessunaCorrente) {
		t.Fatalf("senza current: %v", err)
	}
	if err := Scambia(r, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	dest, err := os.Readlink(filepath.Join(r, NomeCorrente))
	if err != nil || dest != "releases/1.3.0" {
		t.Fatalf("current → %q %v", dest, err)
	}
	if v := corrente(t, r); v != "1.3.0" {
		t.Fatal(v)
	}
	soloAttesi(t, r)
}

func TestScambiaCollegamentoEsistente(t *testing.T) {
	r := conVersioni(t, "1.2.0", "1.3.0-beta.1")
	if err := Scambia(r, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := Scambia(r, "1.3.0-beta.1"); err != nil {
		t.Fatal(err)
	}
	if v := corrente(t, r); v != "1.3.0-beta.1" {
		t.Fatal(v)
	}
	// Indietro (lo farà il ritorno della 212): lo scambio in sé non guarda le versioni.
	if err := Scambia(r, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if v := corrente(t, r); v != "1.2.0" {
		t.Fatal(v)
	}
	soloAttesi(t, r)
}

func TestScambiaCorrenteNonCollegamento(t *testing.T) {
	for nome, metti := range map[string]func(p string) error{
		"cartella": func(p string) error { return os.Mkdir(p, 0o755) },
		"file":     func(p string) error { return os.WriteFile(p, []byte("x"), 0o644) },
	} {
		t.Run(nome, func(t *testing.T) {
			r := conVersioni(t, "1.3.0")
			p := filepath.Join(r, NomeCorrente)
			if err := metti(p); err != nil {
				t.Fatal(err)
			}
			rifiutoCon(t, Scambia(r, "1.3.0"), "current non è un collegamento simbolico")
			st, err := os.Lstat(p)
			if err != nil || st.Mode()&os.ModeSymlink != 0 {
				t.Fatal("current è stato toccato")
			}
			if _, err := Corrente(r); err == nil || errors.Is(err, ErrNessunaCorrente) {
				t.Fatalf("Corrente su un current che non è un collegamento: %v", err)
			}
			soloAttesi(t, r)
		})
	}
}

func TestScambiaVersioneCheNonC(t *testing.T) {
	r := conVersioni(t, "1.2.0")
	if err := Scambia(r, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, CartellaReleases, "1.4.0"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("1.2.0", filepath.Join(r, CartellaReleases, "1.5.0")); err != nil {
		t.Fatal(err)
	}
	casi := map[string]string{
		"1.3.0":     "releases/1.3.0 non c'è",
		"1.4.0":     "releases/1.4.0 non è una cartella",
		"1.5.0":     "releases/1.5.0 non è una cartella",
		"v1.2.0":    "non è una versione valida",
		"01.2.0":    "non è una versione valida",
		"../1.2.0":  "non è una versione valida",
		"sviluppo":  "non è una versione valida",
		"1.2.0/bin": "non è una versione valida",
	}
	for v, atteso := range casi {
		rifiutoCon(t, Scambia(r, v), atteso)
		if c := corrente(t, r); c != "1.2.0" {
			t.Fatalf("%s: current è cambiato in %s", v, c)
		}
	}
	soloAttesi(t, r)
}

func TestCorrenteCheEsceDaReleases(t *testing.T) {
	for _, dest := range []string{
		"../releases/1.3.0", "/opt/gestrip/releases/1.3.0", "releases/../../1.3.0", "releases/1.3.0/bin",
		"altro/1.3.0", "releases/nonversione", "releases/01.3.0", "releases/", "1.3.0", "./releases/1.3.0",
		"releases//1.3.0", "",
	} {
		t.Run(dest, func(t *testing.T) {
			r := conVersioni(t, "1.3.0")
			if dest == "" {
				t.Skip("un collegamento vuoto non si crea su Linux")
			}
			if err := os.Symlink(dest, filepath.Join(r, NomeCorrente)); err != nil {
				t.Fatal(err)
			}
			_, err := Corrente(r)
			if err == nil || !strings.Contains(err.Error(), "fuori da releases") {
				t.Fatalf("current → %q: %v", dest, err)
			}
		})
	}
}
