//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// esempioRientro è un «fallito» del rientro come lo scrive davvero l'aiutante. testdata/rientro-falliti.json li tiene tutti (la
// cartella dei dati è DATI) e li legge anche la prova della console di cmd/gestrip. Si riscrive con
// GESTRIP_SCRIVI_TESTDATA=1 go test -run TestRientroFallitiVeri ./internal/scambio
type esempioRientro struct {
	Caso      string `json:"caso"`
	AlPosto   bool   `json:"al_posto"` // il database dell'attuale è di nuovo nella cartella dei dati
	Messaggio string `json:"messaggio"`
	DatiNuovi string `json:"dati_nuovi"`
}

// Ogni «fallito» del rientro dice NotaAttualeAlSuoPosto se e solo se il database dell'attuale è davvero al suo posto.
func TestRientroFallitiVeri(t *testing.T) {
	scambia := func(p *provaRientro, vero bool, cade error) {
		p.a.scambia = func(radice, v string) error {
			if !p.nelRientro {
				return aggiorna.Scambia(radice, v)
			}
			if vero {
				if err := aggiorna.Scambia(radice, v); err != nil {
					return err
				}
			}
			return cade
		}
	}
	registra := func(p *provaRientro, esito string) {
		vero := p.a.registra
		p.a.registra = func(file string, sc aggiorna.Scambio) error {
			if sc.Esito == esito && p.fermate >= 3 {
				return errFinto
			}
			return vero(file, sc)
		}
	}
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaRientro)
	}{
		{"annuncio non scritto", func(_ *testing.T, p *provaRientro) { registra(p, aggiorna.EsitoDatiInMovimento) }},
		{"rinomine disfatte", func(_ *testing.T, p *provaRientro) {
			vera, n := p.a.rinominaIn, 0
			p.a.rinominaIn = func(da int, x string, a int, y string) error {
				if p.nelRientro {
					if n++; n == 2 {
						return errFinto
					}
				}
				return vera(da, x, a, y)
			}
		}},
		{"rinomine disfatte in parte", func(_ *testing.T, p *provaRientro) {
			vera, n := p.a.rinominaIn, 0
			p.a.rinominaIn = func(da int, x string, a int, y string) error {
				if p.nelRientro {
					if n++; n == 3 || n == 4 {
						return errFinto
					}
				}
				return vera(da, x, a, y)
			}
		}},
		{"rinomine non durevoli", func(t *testing.T, p *provaRientro) {
			p.a.fsyncCartella = func(fd int) error {
				if p.nelRientro && percorsoDi(t, fd) == p.a.cartellaDati {
					return errFinto
				}
				return fsyncDescrittore(fd)
			}
		}},
		{"current non cambiato", func(_ *testing.T, p *provaRientro) { scambia(p, false, errFinto) }},
		{"current incerto", func(_ *testing.T, p *provaRientro) { scambia(p, true, errFinto) }},
		{"segnale prima dell'avvio", func(_ *testing.T, p *provaRientro) {
			p.a.servizio = servizioRientro{servizioFinto{p.prova}, &p.fermate, 3}
		}},
		{"esito non scritto", func(_ *testing.T, p *provaRientro) { registra(p, aggiorna.EsitoRientroInCorso) }},
		{"attuale che non risponde", func(_ *testing.T, p *provaRientro) { p.attualeMuta = true }},
		{"segnale durante il controllo dell'attuale", func(_ *testing.T, p *provaRientro) {
			p.a.salute = saluteConSegnaleSullAttuale{saluteRientro{p.prova, &p.attualeMuta}}
		}},
		{"attuale che non risponde e non si ferma", func(_ *testing.T, p *provaRientro) {
			p.attualeMuta = true
			p.a.servizio = servizioCheContaLeFermate{servizioRientro{servizioFinto{p.prova}, &p.fermate, 0}, new(int), 5}
		}},
	}
	esempi := make([]esempioRientro, 0, len(casi))
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRientro(t)
			c.prepara(t, p)
			esito, err := p.a.esegui(context.Background())
			u := p.ultimo(t)
			if esito != aggiorna.EsitoFallito || err == nil || u.Esito != esito || u.DatiNuovi == "" {
				t.Fatalf("%q %v %+v", esito, err, u)
			}
			db := filepath.Join(p.a.cartellaDati, NomeDatabase)
			_, errDB := os.Lstat(db) // con un disfacimento a metà può non esserci nessun database
			alPosto := errDB == nil && inodo(t, db) == p.inodi[""]
			if strings.Contains(u.Messaggio, aggiorna.NotaAttualeAlSuoPosto) != alPosto {
				t.Errorf("database dell'attuale al suo posto %v, messaggio %q", alPosto, u.Messaggio)
			}
			senza := func(s string) string { return strings.ReplaceAll(s, p.a.cartellaDati, "DATI") }
			esempi = append(esempi, esempioRientro{c.nome, alPosto, senza(u.Messaggio), senza(u.DatiNuovi)})
		})
	}
	file := filepath.Join("testdata", "rientro-falliti.json")
	nuovo, err := json.MarshalIndent(esempi, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	nuovo = append(nuovo, '\n')
	if os.Getenv("GESTRIP_SCRIVI_TESTDATA") == "1" {
		if err := os.WriteFile(file, nuovo, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != string(nuovo) {
		t.Errorf("%s non è quello che scrive l'aiutante (%v): riscrivilo con GESTRIP_SCRIVI_TESTDATA=1. Adesso:\n%s", file, err, nuovo)
	}
}
