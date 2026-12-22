package prenotazione

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

var quando = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

func valida() Prenotazione {
	return Prenotazione{Operazione: OperazioneAggiorna, Versione: "1.5.0", SHA256: strings.Repeat("ab", 32),
		Utente: "titolare@example.com", Quando: quando}
}

// Scrittura e lettura: il file è 0600, i campi facoltativi tornano uguali, nessun temporaneo resta.
func TestScriviELeggi(t *testing.T) {
	dir := t.TempDir()
	file := Percorso(dir)
	if _, presente, err := Leggi(file); presente || err != nil {
		t.Fatalf("senza file: %v %v", presente, err)
	}
	p := valida()
	if err := Scrivi(file, p); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(file)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("permessi %v %v", fi, err)
	}
	l, presente, err := Leggi(file)
	if err != nil || !presente || !l.Attiva() || l.Versione != "1.5.0" || l.UltimoTentativo != nil || !l.Quando.Equal(quando) {
		t.Fatalf("%+v %v %v", l, presente, err)
	}
	p.UltimoTentativo = &Tentativo{Quando: quando.Add(time.Hour), Motivo: "chiavetta assente"}
	p.Decaduta = &Tentativo{Quando: quando.Add(2 * time.Hour), Motivo: "versione cambiata"}
	if err := Scrivi(file, p); err != nil {
		t.Fatal(err)
	}
	l, _, err = Leggi(file)
	if err != nil || l.Attiva() || l.UltimoTentativo.Motivo != "chiavetta assente" || l.Decaduta.Motivo != "versione cambiata" {
		t.Fatalf("%+v %v", l, err)
	}
	voci, _ := os.ReadDir(dir)
	if len(voci) != 1 {
		t.Fatalf("resti nella cartella: %v", voci)
	}
	if err := Togli(file); err != nil {
		t.Fatal(err)
	}
	if err := Togli(file); err != nil {
		t.Fatalf("seconda volta: %v", err)
	}
}

// Scrittura atomica: se la rinomina non riesce il file di prima resta uguale byte per byte e il temporaneo sparisce.
func TestScritturaAtomica(t *testing.T) {
	dir := t.TempDir()
	file := Percorso(dir)
	if err := Scrivi(file, valida()); err != nil {
		t.Fatal(err)
	}
	prima, _ := os.ReadFile(file)
	vecchia := rinomina
	t.Cleanup(func() { rinomina = vecchia })
	visto := false
	rinomina = func(da, a string) error {
		// Al momento della rinomina il temporaneo è già completo e nella stessa cartella.
		b, err := os.ReadFile(da)
		if err != nil || filepath.Dir(da) != dir || !strings.Contains(string(b), "1.6.0") {
			t.Errorf("temporaneo %s: %v", da, err)
		}
		visto = true
		return errors.New("rinomina finta rotta")
	}
	p := valida()
	p.Versione = "1.6.0"
	if err := Scrivi(file, p); err == nil {
		t.Fatal("nessun errore")
	}
	dopo, _ := os.ReadFile(file)
	if !visto || string(dopo) != string(prima) {
		t.Fatalf("file cambiato:\n%s\n%s", prima, dopo)
	}
	voci, _ := os.ReadDir(dir)
	if len(voci) != 1 {
		t.Fatalf("temporaneo rimasto: %v", voci)
	}
}

// Lettura rigorosa: ogni file storto è illeggibile (mai una prenotazione da eseguire).
func TestLetturaRigorosa(t *testing.T) {
	buono := `{"formato":1,"operazione":"aggiorna","versione":"1.5.0","sha256":"` + strings.Repeat("ab", 32) +
		`","utente":"titolare@example.com","prenotata":"2026-12-22T10:00:00Z"}`
	if _, err := Decodifica([]byte(buono)); err != nil {
		t.Fatalf("il buono: %v", err)
	}
	casi := map[string]string{
		"vuoto":                 ``,
		"null":                  `null`,
		"troncato":              buono[:40],
		"campo sconosciuto":     strings.Replace(buono, `"formato":1,`, `"formato":1,"altro":1,`, 1),
		"campo ripetuto":        strings.Replace(buono, `"formato":1,`, `"formato":1,"formato":1,`, 1),
		"maiuscole":             strings.Replace(buono, `"formato"`, `"Formato"`, 1),
		"formato 2":             strings.Replace(buono, `"formato":1`, `"formato":2`, 1),
		"manca la versione":     strings.Replace(buono, `"versione":"1.5.0",`, ``, 1),
		"versione null":         strings.Replace(buono, `"versione":"1.5.0"`, `"versione":null`, 1),
		"versione storta":       strings.Replace(buono, `"1.5.0"`, `"01.5.0"`, 1),
		"torna-indietro (215b)": strings.Replace(buono, `"aggiorna"`, `"torna-indietro"`, 1),
		"operazione vuota":      strings.Replace(buono, `"aggiorna"`, `""`, 1),
		"sha maiuscola":         strings.Replace(buono, strings.Repeat("ab", 32), strings.Repeat("AB", 32), 1),
		"sha corta":             strings.Replace(buono, strings.Repeat("ab", 32), "abcd", 1),
		"utente vuoto":          strings.Replace(buono, `"titolare@example.com"`, `""`, 1),
		"utente con a capo":     strings.Replace(buono, `"titolare@example.com"`, `"a\nb"`, 1),
		"data storta":           strings.Replace(buono, `2026-12-22T10:00:00Z`, `22/12/2026`, 1),
		"dati dopo":             buono + `{}`,
		"tentativo senza motivo": strings.Replace(buono, `}`,
			`,"ultimo_tentativo":{"quando":"2026-12-22T22:00:00Z"}}`, 1),
		"motivo vuoto": strings.Replace(buono, `}`, `,"decaduta":{"quando":"2026-12-22T22:00:00Z","motivo":""}}`, 1),
		"motivo troppo lungo": strings.Replace(buono, `}`, `,"decaduta":{"quando":"2026-12-22T22:00:00Z","motivo":"`+
			strings.Repeat("x", MassimoMotivo+1)+`"}}`, 1),
	}
	for nome, c := range casi {
		if _, err := Decodifica([]byte(c)); !errors.Is(err, ErrIlleggibile) {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

// Il file sul disco: un collegamento, una cartella, un file scrivibile da altri o troppo grande sono illeggibili.
func TestLetturaDelFile(t *testing.T) {
	dir := t.TempDir()
	vero := filepath.Join(dir, "vero.json")
	if err := Scrivi(vero, valida()); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(vero, link); err != nil {
		t.Fatal(err)
	}
	cartella := filepath.Join(dir, "cartella.json")
	if err := os.Mkdir(cartella, 0o700); err != nil {
		t.Fatal(err)
	}
	aperto := filepath.Join(dir, "aperto.json")
	b, _ := os.ReadFile(vero)
	if err := os.WriteFile(aperto, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(aperto, 0o666); err != nil {
		t.Fatal(err)
	}
	grande := filepath.Join(dir, "grande.json")
	if err := os.WriteFile(grande, []byte(strings.Repeat(" ", DimensioneMassima+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	// Scrivibile dal solo gruppo (0620): illeggibile come quello aperto a tutti.
	gruppo := filepath.Join(dir, "gruppo.json")
	if err := os.WriteFile(gruppo, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(gruppo, 0o620); err != nil {
		t.Fatal(err)
	}
	// Una prenotazione valida allungata con spazi (JSON ancora valido) a DimensioneMassima+1 byte: rifiutata per la
	// dimensione, non per il contenuto; a DimensioneMassima esatti si legge.
	troppo := filepath.Join(dir, "troppo.json")
	if err := os.WriteFile(troppo, append(append([]byte{}, b...), strings.Repeat(" ", DimensioneMassima+1-len(b))...), 0o600); err != nil {
		t.Fatal(err)
	}
	giusto := filepath.Join(dir, "giusto.json")
	if err := os.WriteFile(giusto, append(append([]byte{}, b...), strings.Repeat(" ", DimensioneMassima-len(b))...), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, presente, err := Leggi(giusto); err != nil || !presente || p.Versione != valida().Versione {
		t.Errorf("a DimensioneMassima esatti: %v %v", presente, err)
	}
	for _, f := range []string{link, cartella, aperto, grande, gruppo, troppo} {
		if _, presente, err := Leggi(f); !presente || !errors.Is(err, ErrIlleggibile) {
			t.Errorf("%s: %v %v", filepath.Base(f), presente, err)
		}
	}
	// Di un altro utente: illeggibile.
	vecchio := uidDelProcesso
	t.Cleanup(func() { uidDelProcesso = vecchio })
	uidDelProcesso = func() int { return os.Geteuid() + 1 }
	if _, _, err := Leggi(vero); !errors.Is(err, ErrIlleggibile) {
		t.Errorf("altro utente: %v", err)
	}
}

// Una prenotazione non valida non si scrive.
func TestScriviRifiutaNonValida(t *testing.T) {
	file := Percorso(t.TempDir())
	p := valida()
	p.Operazione = "torna-indietro"
	if err := Scrivi(file, p); err == nil {
		t.Fatal("scritta")
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file creato: %v", err)
	}
}

func TestMotivo(t *testing.T) {
	if m := Motivo("riga uno\nriga\tdue"); m != "riga uno riga due" {
		t.Errorf("%q", m)
	}
	if m := Motivo("  "); m == "" {
		t.Error("vuoto")
	}
	lungo := Motivo(strings.Repeat("è", MassimoMotivo))
	if len(lungo) > MassimoMotivo || !strings.HasSuffix(lungo, "…") || !testoPulito(lungo) {
		t.Errorf("lungo: %d byte", len(lungo))
	}
}

// L'impronta è quella del manifest; una cartella che è un collegamento, che manca o un manifest che è un collegamento
// non si leggono.
func TestImprontaManifest(t *testing.T) {
	dir := t.TempDir()
	pacc := filepath.Join(dir, "1.5.0")
	if err := os.Mkdir(pacc, 0o700); err != nil {
		t.Fatal(err)
	}
	man := []byte(`{"formato":1}`)
	if err := os.WriteFile(filepath.Join(pacc, pacchetto.NomeManifest), man, 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(man)
	if s, err := ImprontaManifest(pacc); err != nil || s != hex.EncodeToString(h[:]) || !ImprontaValida(s) {
		t.Fatalf("%s %v", s, err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(pacc, link); err != nil {
		t.Fatal(err)
	}
	altro := filepath.Join(dir, "altro")
	if err := os.Mkdir(altro, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(pacc, pacchetto.NomeManifest), filepath.Join(altro, pacchetto.NomeManifest)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{link, altro, filepath.Join(dir, "manca")} {
		if _, err := ImprontaManifest(c); !errors.Is(err, ErrPacchetto) {
			t.Errorf("%s: %v", filepath.Base(c), err)
		}
	}
}
