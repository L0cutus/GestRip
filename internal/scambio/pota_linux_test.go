package scambio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Slice 216a (D-226): l'aiutante pota releases a inizio giro, dopo le temporanee e prima di installare: restano la
// corrente, il Da dell'ultimo aggiornamento e le più recenti, fino a 3; la nuova si installa dopo. Ogni versione tolta
// è una riga nel registro.
func TestGiroPotaLeVersioni(t *testing.T) {
	p := nuovaProva(t)
	for _, v := range []string{"0.7.0", "0.8.0", "0.9.0"} {
		if err := os.Mkdir(filepath.Join(p.a.radice, aggiorna.CartellaReleases, v), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito,
		Id: "0123456789abcdef0123456789abcdef", Da: "0.7.0", A: "1.0.0", Quando: time.Now().UTC(), Messaggio: "prova"}); err != nil {
		t.Fatal(err)
	}
	var reg bytes.Buffer
	p.a.registro = &reg
	p.richiedi(t, "1.3.0")
	if esito, err := p.a.esegui(context.Background()); err != nil || esito != aggiorna.EsitoRiuscito {
		t.Fatalf("esito %q %v", esito, err)
	}
	voci, _ := os.ReadDir(filepath.Join(p.a.radice, aggiorna.CartellaReleases))
	var nomi []string
	for _, v := range voci {
		nomi = append(nomi, v.Name())
	}
	if !slices.Equal(nomi, []string{"0.7.0", "0.9.0", "1.0.0", "1.3.0"}) {
		t.Fatalf("releases: %v", nomi)
	}
	if !strings.Contains(reg.String(), "tolta la versione vecchia releases/0.8.0") {
		t.Fatalf("registro: %q", reg.String())
	}
}

// Un errore della potatura è una riga nel registro e il giro va avanti.
func TestGiroPotaturaFallitaNonFerma(t *testing.T) {
	p := nuovaProva(t)
	var reg bytes.Buffer
	p.a.registro = &reg
	p.a.potaVersioni = func(string, string) ([]string, error) { return nil, errors.New("disco rotto") }
	p.richiedi(t, "1.3.0")
	if esito, err := p.a.esegui(context.Background()); err != nil || esito != aggiorna.EsitoRiuscito {
		t.Fatalf("esito %q %v", esito, err)
	}
	if !strings.Contains(reg.String(), "potatura delle versioni non riuscita (il giro va avanti): disco rotto") {
		t.Fatalf("registro: %q", reg.String())
	}
}

// La potatura gira anche nei giri senza richiesta (l'aiutante parte e trova niente da fare).
func TestGiroSenzaRichiestaPota(t *testing.T) {
	p := nuovaProva(t)
	for _, v := range []string{"0.7.0", "0.8.0", "0.9.0"} {
		if err := os.Mkdir(filepath.Join(p.a.radice, aggiorna.CartellaReleases, v), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito,
		Id: "0123456789abcdef0123456789abcdef", Da: "0.7.0", A: "1.0.0", Quando: time.Now().UTC(), Messaggio: "prova"}); err != nil {
		t.Fatal(err)
	}
	if esito, err := p.a.esegui(context.Background()); err != nil || esito != "" {
		t.Fatalf("esito %q %v", esito, err)
	}
	if _, err := os.Stat(filepath.Join(p.a.radice, aggiorna.CartellaReleases, "0.8.0")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("0.8.0 non potata: %v", err)
	}
}

// Con le temporanee non pulite la potatura non parte.
func TestGiroTemporaneeNonPuliteNonPota(t *testing.T) {
	p := nuovaProva(t)
	tmp := filepath.Join(p.a.radice, ".current.tmp-0123456789abcdef")
	if err := os.MkdirAll(filepath.Join(tmp, "dentro"), 0o755); err != nil {
		t.Fatal(err)
	}
	chiamate := 0
	p.a.potaVersioni = func(string, string) ([]string, error) { chiamate++; return nil, nil }
	if _, err := p.a.esegui(context.Background()); err == nil {
		t.Fatal("atteso l'errore della pulizia delle temporanee")
	}
	if chiamate != 0 {
		t.Fatal("potatura con le temporanee non pulite")
	}
}

// L'aiutante vero pota.
func TestAmbienteVeroPota(t *testing.T) {
	a, err := ambienteVero("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if a.potaVersioni == nil {
		t.Fatal("aiutante vero senza potatura")
	}
}
