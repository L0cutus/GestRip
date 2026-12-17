package apparecchio

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// inventario: RIP-H-54, OPS-08
// LeggiPerIlCandidato legge nella sola forma il programma dell'estrazione, le porte di tutti i sidecar e la cartella dei
// modelli: il modello del file può mancare dal catalogo e il programma dal disco. Un file che manca dà righe vuote.
func TestLeggiPerIlCandidato(t *testing.T) {
	p := filepath.Join(t.TempDir(), "apparecchio.conf")
	testo := "sidecar_estrazione_modello = non-nel-catalogo\nsidecar_estrazione_programma = /non/esiste/llama-server\n" +
		"sidecar_estrazione_porta = 27301\nsidecar_trascrizione = /non/esiste/stt {porta}\nsidecar_trascrizione_porta = 27302\n" +
		"modelli_cartella = /srv/modelli\n"
	if err := os.WriteFile(p, []byte(testo), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := LeggiPerIlCandidato(p)
	if err != nil || r.Programma != "/non/esiste/llama-server" || !slices.Equal(r.Porte, []int{27301, 27302}) || r.CartellaModelli != "/srv/modelli" {
		t.Errorf("%+v %v", r, err)
	}
	if r, err := LeggiPerIlCandidato(filepath.Join(t.TempDir(), "manca")); err != nil || r.Programma != "" || len(r.Porte) != 0 {
		t.Errorf("file che manca: %+v %v", r, err)
	}
	// LeggiCon con SoloForma continua a non dare sidecar.
	if c, err := LeggiCon(p, Regole{SoloForma: true}); err != nil || c.Sidecar != nil {
		t.Errorf("SoloForma: %+v %v", c.Sidecar, err)
	}
}

// inventario: RIP-H-54, OPS-08
// La porta del candidato: da 1024 a 65535, fuori dalle effimere, diversa da quelle dei sidecar del file.
func TestControllaPortaCandidato(t *testing.T) {
	e := Intervallo{Primo: 32768, Ultimo: 60999}
	if err := ControllaPortaCandidato(27303, e, []int{27301, 27302}); err != nil {
		t.Errorf("27303: %v", err)
	}
	for porta, attesa := range map[int]string{1023: "fra 1024 e 65535", 65536: "fra 1024 e 65535", 32768: "porte effimere",
		60999: "porte effimere", 27302: "quella di un sidecar"} {
		if err := ControllaPortaCandidato(porta, e, []int{27301, 27302}); err == nil || !strings.Contains(err.Error(), attesa) {
			t.Errorf("%d: %v", porta, err)
		}
	}
}
