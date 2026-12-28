package apparecchio

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// programmiAssenti sono i tre modi in cui il programma dell'estrazione può non esserci (slice 260, D-255).
func programmiAssenti(t *testing.T) map[string]string {
	t.Helper()
	rotto := filepath.Join(t.TempDir(), "llama-server")
	if err := os.Symlink(filepath.Join(t.TempDir(), "manca"), rotto); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"file che manca":        filepath.Join(t.TempDir(), "llama-server"),
		"collegamento rotto":    rotto,
		"cartella che manca":    filepath.Join(t.TempDir(), "manca", "bin", "llama-server"),
		"cartella a fine corsa": filepath.Join(t.TempDir(), "manca") + "/",
	}
}

// inventario: RIP-H-54, OPS-08
// Senza il programma dell'estrazione il file dell'apparecchio si legge lo stesso (slice 260, D-255): il sidecar resta
// configurato, identico a quello con il programma al suo posto, e la configurazione lo dice.
func TestProgrammaEstrazioneAssente(t *testing.T) {
	r := regoleProva()
	buono := eseguibile(t, 0o755)
	con, err := LeggiCon(scrivi(t, ricetta(buono, "")), r)
	if err != nil || con.ProgrammaEstrazioneAssente {
		t.Fatalf("con il programma: assente=%v %v", con.ProgrammaEstrazioneAssente, err)
	}
	for nome, p := range programmiAssenti(t) {
		c, err := LeggiCon(scrivi(t, ricetta(p, "")), r)
		if err != nil {
			t.Errorf("%s: %v", nome, err)
			continue
		}
		if !c.ProgrammaEstrazioneAssente || c.ModelloEstrazione != "prova-0.8b" || len(c.Sidecar) != 1 {
			t.Errorf("%s: %+v", nome, c)
			continue
		}
		got, vuole := c.Sidecar[0], con.Sidecar[0]
		if got.PrimaDiAvviare == nil {
			t.Errorf("%s: senza la verifica del modello", nome)
		}
		got.PrimaDiAvviare, vuole.PrimaDiAvviare, vuole.Programma = nil, nil, p
		if !reflect.DeepEqual(got, vuole) {
			t.Errorf("%s: %+v\natteso %+v", nome, got, vuole)
		}
		// Il candidato resta severo: lo stesso percorso è un rifiuto.
		if err := ControllaProgramma(p); err == nil || !strings.Contains(err.Error(), "il programma "+p+" non esiste") {
			t.Errorf("%s: candidato: %v", nome, err)
		}
		// Con SoloForma il disco non si guarda.
		if c, err := LeggiCon(scrivi(t, ricetta(p, "")), Regole{SoloForma: true}); err != nil || c.ProgrammaEstrazioneAssente || c.Sidecar != nil {
			t.Errorf("%s: SoloForma: %+v %v", nome, c, err)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// Il programma assente non copre nessun altro rifiuto della lettura (slice 260, D-255).
func TestProgrammaAssenteGliAltriRifiutiRestano(t *testing.T) {
	assente := ricetta(filepath.Join(t.TempDir(), "llama-server"), "")
	effimera := regoleProva()
	effimera.Effimere = &Intervallo{Primo: 20000, Ultimo: 30000}
	for _, c := range []struct {
		nome, testo string
		regole      Regole
		vuole       string
	}{
		{"chiave sconosciuta", assente + "sidecar_estrazione_argomenti = -t 8\n", regoleProva(), "chiave sconosciuta"},
		{"modello fuori catalogo", strings.Replace(assente, "prova-0.8b", "altro-9b", 1), regoleProva(), "«altro-9b»"},
		{"porta effimera", assente, effimera, "porte effimere"},
		{"porta che manca", strings.Replace(assente, "sidecar_estrazione_porta = 27301\n", "", 1), regoleProva(), "manca «sidecar_estrazione_porta»"},
		{"stessa porta", assente + "sidecar_trascrizione = /opt/stt {porta}\nsidecar_trascrizione_porta = 27301\n", regoleProva(), "la stessa porta"},
		{"salute", assente + "sidecar_estrazione_salute = health\n", regoleProva(), "percorso di salute"},
	} {
		if _, err := LeggiCon(scrivi(t, c.testo), c.regole); err == nil || !strings.Contains(err.Error(), c.vuole) {
			t.Errorf("%s: %v; voglio %q", c.nome, err, c.vuole)
		}
	}
	// Un file dell'apparecchio che il gruppo può scrivere.
	p := scrivi(t, assente)
	if err := os.Chmod(p, 0o664); err != nil {
		t.Fatal(err)
	}
	if _, err := LeggiCon(p, regoleProva()); err == nil || !strings.Contains(err.Error(), "possono scriverlo") {
		t.Errorf("permessi del file: %v", err)
	}
}
