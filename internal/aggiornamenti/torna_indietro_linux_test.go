package aggiornamenti

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Dopo un gestrip torna-indietro (slice 214, D-224) il programma è la versione di prima (1.4.0) ma il massimo mai
// installato resta quella lasciata (1.5.0: nello stato e in releases/): il controllo da internet non la ripropone, né
// una più vecchia; propone solo una versione più nuova del massimo. Con il massimo vero, aggiorna.MassimoInstallato
// su una radice e uno stato come li lascia il torna-indietro (anche con lo stato perso: conta releases/).
func TestDopoIlTornaIndietroNonRipropone(t *testing.T) {
	for _, c := range []struct {
		nome, pubblicata string
		statoPerso       bool
		proposta         bool
	}{
		{"la versione lasciata", "1.5.0", false, false},
		{"la versione lasciata, stato perso", "1.5.0", true, false},
		{"una fra le due", "1.4.1", false, false},
		{"una più nuova della lasciata", "1.6.0", false, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			radice := t.TempDir()
			for _, v := range []string{"1.4.0", "1.5.0"} {
				if err := os.MkdirAll(filepath.Join(radice, aggiorna.CartellaReleases, v), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := aggiorna.Scambia(radice, "1.4.0"); err != nil {
				t.Fatal(err)
			}
			stato := filepath.Join(t.TempDir(), "stato.json")
			if !c.statoPerso {
				if err := aggiorna.AggiornaMassimo(stato, "1.5.0"); err != nil {
					t.Fatal(err)
				}
				if err := aggiorna.RegistraScambio(stato, aggiorna.Scambio{Esito: aggiorna.EsitoRitornato,
					Id: "abcdefabcdefabcdefabcdefabcdef01", Da: "1.5.0", A: "1.4.0", Quando: time.Now(),
					DatiNuovi: "/var/lib/gestrip/messi-da-parte/20261219-023000-abcdefabcdefabcdefabcdefabcdef01"}); err != nil {
					t.Fatal(err)
				}
			}
			p := nuovaProva(t, "stabile")
			p.c.Programma = "1.4.0"
			p.c.Massimo = func() (string, error) { return aggiorna.MassimoInstallato(radice, stato) }
			p.s.pubblica(t, p.k, "stabile", c.pubblicata)
			es, err := p.c.Controlla(bg)
			if err != nil {
				t.Fatal(err)
			}
			_, pronto := p.c.Pronto()
			if (es.Pronta != "") != c.proposta || pronto != c.proposta || (p.s.quante("/stabile/gestrip-") != 0) != c.proposta {
				t.Fatalf("proposta attesa %v: esito %+v, pronto %v, pacchetti chiesti %d", c.proposta, es, pronto,
					p.s.quante("/stabile/gestrip-"))
			}
		})
	}
}
