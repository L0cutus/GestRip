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

// TogliVersione (slice 211b): toglie una versione non corrente, mai la corrente, un collegamento o un file.
func TestTogliVersione(t *testing.T) {
	radice := radiceDiProva(t)
	for _, v := range []string{"1.0.0", "1.3.0"} {
		if err := os.MkdirAll(filepath.Join(radice, CartellaReleases, v, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(radice, CartellaReleases, v, "bin", "gestrip"), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Un collegamento dentro la versione non si segue.
	fuori := t.TempDir()
	if err := os.Symlink(fuori, filepath.Join(radice, CartellaReleases, "1.3.0", "fuori")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fuori, "intatto"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Scambia(radice, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := TogliVersione(radice, "1.0.0"); !errors.Is(err, ErrVersioneCorrente) {
		t.Fatalf("tolta la corrente: %v", err)
	}
	if err := TogliVersione(radice, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	voci, _ := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if len(voci) != 1 || voci[0].Name() != "1.0.0" {
		t.Fatalf("releases %v", voci)
	}
	if _, err := os.Stat(filepath.Join(fuori, "intatto")); err != nil {
		t.Fatal("seguito un collegamento")
	}
	if m, err := MassimoInstallato(radice, filepath.Join(radice, "stato.json")); err != nil || m != "1.0.0" {
		t.Fatalf("massimo %q %v", m, err)
	}
	// Un collegamento al posto della versione e una versione che non c'è.
	if err := os.Symlink("1.0.0", filepath.Join(radice, CartellaReleases, "1.4.0")); err != nil {
		t.Fatal(err)
	}
	rifiutoCon(t, TogliVersione(radice, "1.4.0"), "non è una cartella")
	if err := TogliVersione(radice, "1.5.0"); err == nil {
		t.Fatal("tolta una versione che non c'è")
	}
	rifiutoCon(t, TogliVersione(radice, "../x"), "non è una versione valida")
	// Rinomina che fallisce: la versione resta dov'era.
	if err := os.Mkdir(filepath.Join(radice, CartellaReleases, "1.6.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	conAggancio(t, &rinominaVersioneDaTogliere, func(string, string) error { return errors.New("finto") })
	if err := TogliVersione(radice, "1.6.0"); err == nil {
		t.Fatal("errore perso")
	}
	if _, err := os.Stat(filepath.Join(radice, CartellaReleases, "1.6.0")); err != nil {
		t.Fatal(err)
	}
	// current illeggibile: non si toglie niente.
	_ = os.Remove(filepath.Join(radice, NomeCorrente))
	_ = os.Symlink("/altrove", filepath.Join(radice, NomeCorrente))
	conAggancio(t, &rinominaVersioneDaTogliere, rinominaSenzaSostituire)
	if err := TogliVersione(radice, "1.6.0"); err == nil {
		t.Fatal("tolta con current illeggibile")
	}
}
