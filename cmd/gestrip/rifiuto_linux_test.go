//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// «rifiutata» nel registro dell'aiutante (slice 274) vista da aggiorna, da torna-indietro e da serve. I file sono quelli che l'aiutante scrive
// davvero (li controlla TestRegistroRifiutata in internal/scambio).

const (
	rifiutoIlleggibile = "stato illeggibile"
	rifiutoInMovimento = "dati in movimento"
)

type comandoRifiutato struct {
	nome, id, partenza, arrivo string
	prova                      func(t *testing.T) *provaAggiorna
	lancia                     func(p *provaAggiorna) (string, error)
}

func comandiRifiutati() []comandoRifiutato {
	return []comandoRifiutato{
		{"aggiorna", idAggiorna, "1.4.0", "1.5.0", nuovaProvaAggiorna, (*provaAggiorna).esegui},
		{"torna-indietro", idTorna, "1.5.0", "1.4.0", nuovaProvaTorna,
			func(p *provaAggiorna) (string, error) { return p.torna("TORNA-INDIETRO", true) }},
	}
}

// guastaLoStato lascia lo stato come lo trova l'aiutante che rifiuta.
func guastaLoStato(t *testing.T, p *provaAggiorna, caso string) {
	t.Helper()
	if caso == rifiutoIlleggibile {
		must(t, os.WriteFile(p.fileStato, []byte("{"), 0o600))
		return
	}
	inMovimento(t, p.fileStato, idFermato, "", "/x/da-parte")
}

// segnaIlRifiuto scrive il registro dell'aiutante vero per la richiesta id.
func segnaIlRifiuto(t *testing.T, p *provaAggiorna, caso, id string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "scambio", "testdata", "rifiuti.json"))
	must(t, err)
	var segni map[string]string
	must(t, json.Unmarshal(b, &segni))
	var s struct {
		Id     string `json:"id"`
		Motivo string `json:"motivo"`
	}
	must(t, json.Unmarshal([]byte(segni[caso]), &s))
	must(t, os.WriteFile(p.a.fileRegistro, []byte(strings.Replace(segni[caso], s.Id, id, 1)), 0o600))
}

// riavvia è l'avvio del PC dopo: la ripresa della 269, che non deve chiedere niente, e il controllo di serve.
func riavvia(t *testing.T, p *provaAggiorna, programma string) error {
	t.Helper()
	var avvisi bytes.Buffer
	l := &luoghiRipresa{radice: p.radice, richieste: p.cartella, segno: filepath.Join(filepath.Dir(p.fileStato), scambio.NomeRipresa),
		accensione: func() (string, error) { return "accensione-2", nil }}
	riprendiAllAvvio(context.Background(), p.db, &avvisi, programma, p.fileStato, l, p.orologio)
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("la ripresa ha scritto una richiesta (%v): %s", err, avvisi.String())
	}
	return controllaGiornaleCon(p.db, io.Discard, programma, p.fileStato)
}

// Dal rifiuto al riavvio: il comando chiude al primo giro, GestRip riparte, e serve fa partire le stesse versioni che faceva
// partire prima del comando.
func TestRifiutoSenzaToccareFinoInFondo(t *testing.T) {
	for _, caso := range []string{rifiutoIlleggibile, rifiutoInMovimento} {
		for _, c := range comandiRifiutati() {
			t.Run(c.nome+"/"+caso, func(t *testing.T) {
				p := c.prova(t)
				chiParte := func() (v []string) {
					for _, programma := range []string{"1.3.0", "1.4.0", "1.5.0", "1.6.0"} {
						if controllaGiornaleCon(p.db, io.Discard, programma, p.fileStato) == nil {
							v = append(v, programma)
						}
					}
					return v
				}
				buono, errB := os.ReadFile(p.fileStato)
				guastaLoStato(t, p, caso)
				prima := chiParte()
				if errB == nil {
					must(t, os.WriteFile(p.fileStato, buono, 0o600))
				} else {
					must(t, os.Remove(p.fileStato))
				}
				p.aiutante = func(t *testing.T, p *provaAggiorna) {
					p.leggiRichiesta(t)
					guastaLoStato(t, p, caso)
					segnaIlRifiuto(t, p, caso, c.id)
				}
				_, err := c.lancia(p)
				if codiceAggiorna(err) != uscitaNienteCambiato || p.trascorso.Minutes() != 1 {
					t.Fatalf("dopo %v: %v", p.trascorso, err)
				}
				dice := map[string]string{rifiutoIlleggibile: "non si legge", rifiutoInMovimento: "/x/da-parte"}[caso]
				for _, m := range []string{"GestRip non è stato toccato", "rimasto alla versione " + c.partenza, dice} {
					if !strings.Contains(err.Error(), m) {
						t.Errorf("manca %q: %v", m, err)
					}
				}
				let := giornale.Leggi(p.dati)
				if let.Stato != giornale.FallitaConRitorno || let.Reg.Id != c.id || !strings.Contains(let.Reg.Errore, dice) {
					t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
				}
				if n := len(p.eventi); n < 2 || p.eventi[n-2] != "corrente" || p.eventi[n-1] != "fsync di "+p.cartella {
					t.Errorf("eventi %v", p.eventi)
				}
				if err := riavvia(t, p, c.partenza); err != nil {
					t.Errorf("serve non parte: %v", err)
				}
				if dopo := chiParte(); !slices.Equal(prima, dopo) {
					t.Errorf("serve prima %v, dopo %v", prima, dopo)
				}
			})
		}
	}
}

// Tutto quello che non è un rifiuto buono per questa richiesta: si aspetta fino alla scadenza, come senza registro.
func TestRifiutoCheNonVale(t *testing.T) {
	proprio := func(t *testing.T, p *provaAggiorna, c comandoRifiutato, esito string) {
		s := aggiorna.Scambio{Esito: esito, Id: c.id, Da: c.partenza, A: c.arrivo, Quando: oraChiusa, Messaggio: "prova", DatiNuovi: "/x/y"}
		must(t, aggiorna.RegistraScambio(p.fileStato, s))
	}
	for _, x := range []struct {
		nome string
		fai  func(t *testing.T, p *provaAggiorna, c comandoRifiutato)
		dopo func(t *testing.T, p *provaAggiorna) // un giro più tardi
	}{
		{"nessun registro", func(t *testing.T, p *provaAggiorna, _ comandoRifiutato) { guastaLoStato(t, p, rifiutoIlleggibile) }, nil},
		{"rifiutata un'altra richiesta", func(t *testing.T, p *provaAggiorna, _ comandoRifiutato) {
			guastaLoStato(t, p, rifiutoIlleggibile)
			segnaIlRifiuto(t, p, rifiutoIlleggibile, idFermato)
		}, nil},
		{"cominciata", func(t *testing.T, p *provaAggiorna, c comandoRifiutato) {
			guastaLoStato(t, p, rifiutoIlleggibile)
			must(t, os.WriteFile(p.a.fileRegistro, []byte(`{"id":"`+c.id+`","fase":"cominciata","motivo":""}`), 0o600))
		}, nil},
		{"registro rotto", func(t *testing.T, p *provaAggiorna, c comandoRifiutato) {
			guastaLoStato(t, p, rifiutoIlleggibile)
			must(t, os.WriteFile(p.a.fileRegistro, []byte(`{"id":"`+c.id+`"`), 0o600))
		}, nil},
		{"current cambiato", func(t *testing.T, p *provaAggiorna, c comandoRifiutato) {
			guastaLoStato(t, p, rifiutoIlleggibile)
			segnaIlRifiuto(t, p, rifiutoIlleggibile, c.id)
			p.scambia(t, c.arrivo)
		}, nil},
		{"current che non si legge", func(t *testing.T, p *provaAggiorna, c comandoRifiutato) {
			guastaLoStato(t, p, rifiutoIlleggibile)
			segnaIlRifiuto(t, p, rifiutoIlleggibile, c.id)
			must(t, os.Remove(filepath.Join(p.radice, aggiorna.NomeCorrente)))
		}, nil},
		{"richiesta di nuovo lì", func(t *testing.T, p *provaAggiorna, c comandoRifiutato) {
			guastaLoStato(t, p, rifiutoIlleggibile)
			segnaIlRifiuto(t, p, rifiutoIlleggibile, c.id)
			must(t, os.WriteFile(filepath.Join(p.cartella, scambio.NomeRichiesta), []byte("x"), 0o600))
		}, nil},
		{"dati in movimento di questa richiesta", func(t *testing.T, p *provaAggiorna, c comandoRifiutato) {
			proprio(t, p, c, aggiorna.EsitoDatiInMovimento)
			segnaIlRifiuto(t, p, rifiutoInMovimento, c.id)
		}, nil},
		{"questa richiesta era cominciata, poi lo stato non si legge", func(t *testing.T, p *provaAggiorna, c comandoRifiutato) {
			proprio(t, p, c, aggiorna.EsitoDatiInMovimento)
		}, func(t *testing.T, p *provaAggiorna) {
			guastaLoStato(t, p, rifiutoIlleggibile)
			segnaIlRifiuto(t, p, rifiutoIlleggibile, map[string]string{"1.4.0": idAggiorna, "1.5.0": idTorna}[p.a.programma])
		}},
	} {
		for _, c := range comandiRifiutati() {
			t.Run(fmt.Sprintf("%s/%s", c.nome, x.nome), func(t *testing.T) {
				p := c.prova(t)
				p.aiutante = func(t *testing.T, p *provaAggiorna) { p.leggiRichiesta(t); x.fai(t, p, c) }
				if x.dopo != nil {
					primo := p.aiutante
					p.aiutante = func(t *testing.T, p *provaAggiorna) {
						primo(t, p)
						p.aiutanteFatto = false
						p.aiutante = func(t *testing.T, p *provaAggiorna) { x.dopo(t, p) }
					}
				}
				_, err := c.lancia(p)
				if codiceAggiorna(err) != uscitaFermo || p.trascorso < p.a.attesa || giornale.Leggi(p.dati).Stato != giornale.FallitaSenzaRitorno {
					t.Fatalf("dopo %v, giornale %v: %v", p.trascorso, giornale.Leggi(p.dati).Stato, err)
				}
			})
		}
	}
}

// Un esito già scritto per questa richiesta vince sul registro.
func TestRifiutoConUnEsito(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiesta(t)
		p.scambia(t, "1.5.0")
		registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
		segnaIlRifiuto(t, p, rifiutoIlleggibile, idAggiorna)
	}
	if _, err := p.esegui(); err != nil || giornale.Leggi(p.dati).Stato != giornale.Riuscita {
		t.Fatalf("%v, giornale %v", err, giornale.Leggi(p.dati).Stato)
	}
}

// Il giornale che non si chiude resta «interrotta»: il comando lo dice, con l'uscita di quando GestRip resta fermo.
func TestRifiutoConIlGiornaleCheNonSiScrive(t *testing.T) {
	nonDaRootQui(t)
	p := nuovaProvaAggiorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiesta(t)
		guastaLoStato(t, p, rifiutoIlleggibile)
		segnaIlRifiuto(t, p, rifiutoIlleggibile, idAggiorna)
		must(t, os.Chmod(p.dati, 0o500))
		t.Cleanup(func() { _ = os.Chmod(p.dati, 0o700) })
	}
	_, err := p.esegui()
	if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), "il giornale non si scrive") {
		t.Fatalf("%v", err)
	}
}

func nonDaRootQui(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("i permessi non fermano root")
	}
}
