//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Il segno del rifiuto (slice 274): solo per lo stato che non si legge e per i dati in movimento di un'altra operazione.

func (p *prova) fileRifiuto() string { return filepath.Join(p.a.cartellaStato, NomeRifiuto) }

// segnoDiPrima lascia il segno di un giro passato, di un'altra richiesta.
func (p *prova) segnoDiPrima(t *testing.T) {
	t.Helper()
	if err := p.a.scriviSegno(NomeRifiuto, nuovoRifiuto(idFermo, errors.New("di prima"))); err != nil {
		t.Fatal(err)
	}
}

func (p *prova) segnato(t *testing.T, id string, dice ...string) {
	t.Helper()
	motivo, ok := RifiutataSenzaToccare(p.fileRifiuto(), id)
	if !ok {
		t.Fatal("nessun segno del rifiuto")
	}
	for _, d := range dice {
		if !strings.Contains(motivo, d) {
			t.Errorf("il motivo non dice %q: %s", d, motivo)
		}
	}
	if fi, err := os.Lstat(p.fileRifiuto()); err != nil || fi.Mode() != 0o644 {
		t.Errorf("segno %v %v, voluto un file 0644", fi, err)
	}
}

func (p *prova) senzaSegno(t *testing.T) {
	t.Helper()
	if _, err := os.Lstat(p.fileRifiuto()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("il segno del rifiuto c'è: %v", err)
	}
}

// casiRifiuto sono i due rifiuti con il segno; prepara lascia lo stato, con un giornale che non dice niente di idFermo.
var casiRifiuto = []struct {
	nome, dice string
	prepara    func(t *testing.T, p *prova)
}{
	{"stato illeggibile", "non si legge", func(t *testing.T, p *prova) { scriviFile(t, p.a.fileStato, "{") }},
	{"dati in movimento", "/x/da-parte", func(t *testing.T, p *prova) { p.segnaStato(t, fermo(false)) }},
}

// Il segno come lo scrive davvero l'aiutante. testdata/rifiuti.json li tiene tutti e due (STATO e DATI al posto dei percorsi) e li
// legge anche la prova dei comandi in cmd/gestrip. Si riscrive con
// GESTRIP_SCRIVI_TESTDATA=1 go test -run TestSegnoDelRifiuto$ ./internal/scambio
func TestSegnoDelRifiuto(t *testing.T) {
	segni := map[string]string{}
	for _, c := range casiRifiuto {
		for _, tipo := range tipiRipetuta {
			for _, guasto := range guastiRipetuta {
				t.Run(c.nome+"/"+tipo.nome+"/"+guasto.nome, func(t *testing.T) {
					p := tipo.prepara(t)
					c.prepara(t, p)
					p.segnoDiPrima(t)
					// Altre versioni più vecchie: una potatura toglierebbe qualcosa, anche quella a cui tornare.
					for _, v := range []string{"0.9.0", "0.8.0", "0.7.0"} {
						scriviFile(t, filepath.Join(p.a.radice, aggiorna.CartellaReleases, v, "bin", "gestrip"), v)
					}
					guasto.rompi(t, p)
					p.fsyncDellaRichiesta(t, guasto.fsync)
					stato, dati, radice := p.byteDelloStato(t), foto(t, p.a.cartellaDati), foto(t, p.a.radice)
					esito, err := p.a.esegui(context.Background())
					if err == nil || esito != "" {
						t.Fatalf("%q %v", esito, err)
					}
					if string(stato) != string(p.byteDelloStato(t)) || !uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) {
						t.Error("stato, dati o versioni toccati")
					}
					p.nessunServizio(t)
					p.richiestaTolta(t)
					p.segnato(t, p.id, c.dice, "erve il tecnico")
					b, err := os.ReadFile(p.fileRifiuto())
					if err != nil {
						t.Fatal(err)
					}
					segni[c.nome] = strings.NewReplacer(p.a.fileStato, "STATO", p.a.cartellaDati, "DATI").Replace(string(b))

					// Un giro senza richiesta non lo toglie: il comando può non averlo ancora letto.
					if esito, _ := p.a.esegui(context.Background()); esito != "" {
						t.Errorf("giro a vuoto: %q", esito)
					}
					p.segnato(t, p.id)
				})
			}
		}
	}
	file := filepath.Join("testdata", "rifiuti.json")
	nuovo, err := json.MarshalIndent(segni, "", "  ")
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

// Ogni altro giro con una richiesta non scrive il segno, e toglie quello di prima.
func TestSegnoDelRifiutoSoloInDueCasi(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T) *prova
	}{
		{"riuscito", func(t *testing.T) *prova { return tipiRipetuta[0].prepara(t) }},
		{"torna-indietro riuscito", func(t *testing.T) *prova { return tipiRipetuta[1].prepara(t) }},
		{"già eseguita", func(t *testing.T) *prova {
			p := tipiRipetuta[0].prepara(t)
			tipiRipetuta[0].registraEsito(t, p, idDiProva, aggiorna.EsitoRiuscito)
			return p
		}},
		{"già eseguita, rimasta in movimento", func(t *testing.T) *prova {
			p := tipiRipetuta[0].prepara(t)
			tipiRipetuta[0].registraEsito(t, p, idDiProva, aggiorna.EsitoDatiInMovimento)
			return p
		}},
		{"fallito", func(t *testing.T) *prova {
			p := tipiRipetuta[0].prepara(t)
			p.rompiCurrent(t)
			return p
		}},
		{"torna-indietro dopo un rientro", func(t *testing.T) *prova {
			p := tipiRipetuta[1].prepara(t)
			tipiRipetuta[1].registraEsito(t, p, idFermo, aggiorna.EsitoRientrato)
			return p
		}},
		{"ripresa riuscita", func(t *testing.T) *prova {
			p := interrotta(t, false)
			p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(idInterrotta)))
			return p
		}},
		{"ripresa con lo stato illeggibile", func(t *testing.T) *prova {
			p := interrotta(t, false)
			scriviFile(t, p.a.fileStato, "{")
			p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(idInterrotta)))
			return p
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := c.prepara(t)
			p.segnoDiPrima(t)
			_, _ = p.a.esegui(context.Background()) // l'esito lo guardano le altre prove
			p.richiestaTolta(t)
			p.senzaSegno(t)
		})
	}
}

func richiestaInByte(t *testing.T, r Richiesta) []byte {
	t.Helper()
	b, err := CodificaRichiesta(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Il segno di prima che non si toglie: non si esegue niente, perché quello stesso segno potrebbe parlare di questa richiesta.
func TestSegnoDelRifiutoCheNonSiToglie(t *testing.T) {
	for _, tipo := range tipiRipetuta {
		t.Run(tipo.nome, func(t *testing.T) {
			p := tipo.prepara(t)
			scriviFile(t, filepath.Join(p.fileRifiuto(), "dentro"), "x")
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, "niente installato")
			if !strings.Contains(err.Error(), NomeRifiuto) {
				t.Errorf("%v", err)
			}
			p.nessunServizio(t)
			p.databaseIntatto(t)
		})
	}
}

// Con una traccia di questa richiesta sul disco, o senza poterlo sapere, un giro di prima può aver toccato qualcosa: niente segno.
func TestSegnoDelRifiutoConUnaTraccia(t *testing.T) {
	dati := func(nome ...string) func(*testing.T, *prova, string) {
		return func(t *testing.T, p *prova, id string) {
			scriviFile(t, filepath.Join(p.a.cartellaDati, strings.ReplaceAll(filepath.Join(nome...), "ID", id)), "x")
		}
	}
	stato := func(contenuto string) func(*testing.T, *prova, string) {
		return func(t *testing.T, p *prova, id string) {
			scriviFile(t, filepath.Join(p.a.cartellaStato, nomeInstallazione), strings.ReplaceAll(contenuto, "ID", id))
		}
	}
	for _, c := range []struct {
		nome    string
		traccia func(t *testing.T, p *prova, id string)
		sempre  bool // vale come dubbio con qualunque id
	}{
		{"copia di prima", dati(CartellaCopie, "ID", NomeDatabase), false},
		{"database messo da parte", dati(PrefissoDopo + "ID-20261219T010000Z"), false},
		{"media messi da parte", dati(CartellaMessiDaParte, "20261219-010000-ID", CartellaMedia, "x"), false},
		{"versione copiata", stato(`{"id":"ID","versione":"1.3.0"}`), false},
		{"segno dell'installazione rotto", stato("{"), true},
		{"messi-da-parte che non è una cartella", dati(CartellaMessiDaParte), true},
	} {
		for _, caso := range casiRifiuto {
			for _, sua := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/sua=%v", c.nome, caso.nome, sua), func(t *testing.T) {
					p := tipiRipetuta[0].prepara(t)
					caso.prepara(t, p)
					c.traccia(t, p, map[bool]string{true: p.id, false: idFermo}[sua])
					_, err := p.a.esegui(context.Background())
					if err == nil {
						t.Fatal("accettata")
					}
					if !sua && !c.sempre {
						p.segnato(t, p.id, caso.dice)
						return
					}
					p.senzaSegno(t)
					if !strings.Contains(err.Error(), "segno del rifiuto non scritto") || !strings.Contains(err.Error(), caso.dice) {
						t.Errorf("%v", err)
					}
				})
			}
		}
	}
}

// Il segno che non si scrive resta un errore in più: il rifiuto è lo stesso.
func TestSegnoDelRifiutoNonScritto(t *testing.T) {
	for _, caso := range casiRifiuto {
		t.Run(caso.nome, func(t *testing.T) {
			p := tipiRipetuta[0].prepara(t)
			caso.prepara(t, p)
			vera := fsyncDellaCartella
			fsyncDellaCartella = func(string) error { return errFinto }
			defer func() { fsyncDellaCartella = vera }()
			esito, err := p.a.esegui(context.Background())
			if esito != "" || !errors.Is(err, errFinto) || !strings.Contains(err.Error(), caso.dice) ||
				!strings.Contains(err.Error(), "segno del rifiuto non scritto") {
				t.Fatalf("%q %v", esito, err)
			}
			p.nessunServizio(t)
		})
	}
}

// La corrente che manca in ogni punto fra la richiesta e il segno: il giornale è «interrotta» in tutti e tre, il segno non cambia
// niente. Finché il motivo del rifiuto resta, anche la ripresa rifiuta; tolto quello, la ripresa chiude come sempre.
func TestSegnoDelRifiutoConUnBlackout(t *testing.T) {
	for _, caso := range casiRifiuto {
		for _, torna := range []bool{false, true} {
			for _, punto := range []string{"richiesta ancora lì", "richiesta tolta, niente segno", "segno scritto"} {
				t.Run(fmt.Sprintf("%s/torna=%v/%s", caso.nome, torna, punto), func(t *testing.T) {
					p := interrotta(t, torna)
					buono, errB := os.ReadFile(p.a.fileStato)
					caso.prepara(t, p)
					ric := Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente}
					if torna {
						ric = Richiesta{Tipo: TipoTornaIndietro, Id: idInterrotta, Versione: "0.9.0", Riferimento: idDaDisfare}
					}
					stato, dati, radice := p.byteDelloStato(t), foto(t, p.a.cartellaDati), foto(t, p.a.radice)
					rifiuta := func(r Richiesta) {
						t.Helper()
						if esito, err := p.chiedi(t, r); err == nil || esito != "" {
							t.Fatalf("%q %v", esito, err)
						}
						if string(stato) != string(p.byteDelloStato(t)) || !uguali(dati, foto(t, p.a.cartellaDati)) ||
							!uguali(radice, foto(t, p.a.radice)) || len(p.chiamate) != 0 {
							t.Errorf("toccato qualcosa: %v", p.chiamate)
						}
					}
					// Dopo il riavvio la richiesta ancora lì la legge un giro nuovo: è lo stesso rifiuto, con nessuno che aspetta.
					rifiuta(ric)
					p.segnato(t, idInterrotta, caso.dice)
					if punto == "richiesta tolta, niente segno" {
						if err := os.Remove(p.fileRifiuto()); err != nil {
							t.Fatal(err)
						}
					}
					rifiuta(ripresaDi(idInterrotta))
					p.senzaSegno(t)

					if errB == nil {
						scriviFile(t, p.a.fileStato, string(buono))
					} else if err := os.Remove(p.a.fileStato); err != nil {
						t.Fatal(err)
					}
					p.a.accensione = func() (string, error) { return "accensione-2", nil }
					if esito, err := p.chiedi(t, ripresaDi(idInterrotta)); err != nil || esito != aggiorna.EsitoFallitoPrima {
						t.Fatalf("ripresa: %q %v", esito, err)
					}
				})
			}
		}
	}
}

// Un secondo giro con la stessa richiesta (la cancellazione non durevole e un blackout, oppure qualcuno che la riscrive), con il
// motivo del rifiuto ormai passato.
func TestSegnoDelRifiutoSecondoGiro(t *testing.T) {
	for _, torna := range []bool{false, true} {
		ric := func(p *prova) Richiesta {
			if torna {
				return Richiesta{Tipo: TipoTornaIndietro, Id: idInterrotta, Versione: "0.9.0", Riferimento: idDaDisfare}
			}
			return Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente}
		}
		// Il comando ha già letto il segno e chiuso il giornale: la richiesta non si esegue più.
		t.Run(fmt.Sprintf("torna=%v/giornale chiuso", torna), func(t *testing.T) {
			p := interrotta(t, torna)
			l, err := giornale.Prendi(p.a.cartellaDati)
			if err != nil {
				t.Fatal(err)
			}
			g := giornale.Leggi(p.a.cartellaDati)
			if err := os.Remove(filepath.Join(p.a.cartellaDati, giornale.NomeGiornale)); err != nil {
				t.Fatal(err)
			}
			op, err := giornale.IniziaConId(l, clock.NuovoFinto(oraDiProva(t)), g.Reg.Operazione, g.Reg.Da, g.Reg.A, g.Reg.Id, []string{"uno"})
			if err == nil {
				err = op.Fine(giornale.EsitoFallitaConRitorno, "rifiutata")
			}
			if err := errors.Join(err, l.Rilascia()); err != nil {
				t.Fatal(err)
			}
			dati, radice := foto(t, p.a.cartellaDati), foto(t, p.a.radice)
			esito, err := p.chiedi(t, ric(p))
			if err == nil || esito != "" || len(p.chiamate) != 0 || !uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) {
				t.Fatalf("%q %v %v", esito, err, p.chiamate)
			}
		})
		// Il comando aspetta ancora: il segno del primo giro sparisce prima di ogni passo del secondo.
		t.Run(fmt.Sprintf("torna=%v/comando che aspetta", torna), func(t *testing.T) {
			p := interrotta(t, torna)
			if err := p.a.scriviSegno(NomeRifiuto, nuovoRifiuto(idInterrotta, errors.New("primo giro"))); err != nil {
				t.Fatal(err)
			}
			chiesto := 0
			p.a.comandoAspetta = func(string) (bool, error) { chiesto++; p.senzaSegno(t); return true, nil }
			if _, err := p.chiedi(t, ric(p)); chiesto == 0 {
				t.Fatalf("il controllo non è stato fatto: %v", err)
			}
		})
	}
}

func TestRifiutataSenzaToccare(t *testing.T) {
	buono := `{"id":"` + idDiProva + `","motivo":"perché sì"}`
	for _, c := range []struct {
		nome   string
		scrivi func(t *testing.T, f string)
		vale   bool
	}{
		{"buono", func(t *testing.T, f string) { scriviFile(t, f, buono) }, true},
		{"assente", func(*testing.T, string) {}, false},
		{"di un'altra richiesta", func(t *testing.T, f string) { scriviFile(t, f, strings.Replace(buono, idDiProva, idFermo, 1)) }, false},
		{"senza motivo", func(t *testing.T, f string) { scriviFile(t, f, `{"id":"`+idDiProva+`","motivo":""}`) }, false},
		{"a metà", func(t *testing.T, f string) { scriviFile(t, f, buono[:len(buono)-3]) }, false},
		{"vuoto", func(t *testing.T, f string) { scriviFile(t, f, "") }, false},
		{"un campo sconosciuto", func(t *testing.T, f string) { scriviFile(t, f, `{"altro":1,`+buono[1:]) }, false},
		{"campo doppio", func(t *testing.T, f string) { scriviFile(t, f, `{"motivo":"x",`+buono[1:]) }, false},
		{"altro in coda", func(t *testing.T, f string) { scriviFile(t, f, buono+buono) }, false},
		{"troppo grande", func(t *testing.T, f string) { scriviFile(t, f, buono+strings.Repeat(" ", fileRifiutoMassimo)) }, false},
		{"collegamento", func(t *testing.T, f string) {
			scriviFile(t, f+".vero", buono)
			if err := os.Symlink(f+".vero", f); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"cartella", func(t *testing.T, f string) { scriviFile(t, filepath.Join(f, "x"), buono) }, false},
		{"fifo", func(t *testing.T, f string) {
			if err := unix.Mkfifo(f, 0o644); err != nil {
				t.Fatal(err)
			}
		}, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), NomeRifiuto)
			c.scrivi(t, f)
			if motivo, ok := RifiutataSenzaToccare(f, idDiProva); ok != c.vale || (motivo == "perché sì") != c.vale {
				t.Errorf("%q %v", motivo, ok)
			}
		})
	}
	// Un id vuoto non combacia mai.
	f := filepath.Join(t.TempDir(), NomeRifiuto)
	scriviFile(t, f, `{"id":"","motivo":"x"}`)
	if _, ok := RifiutataSenzaToccare(f, ""); ok {
		t.Error("id vuoto accettato")
	}
}

// Un motivo lunghissimo o con byte strani si legge ancora.
func TestNuovoRifiuto(t *testing.T) {
	p := nuovaProva(t)
	for _, m := range []string{strings.Repeat("è", 5000), "x" + strings.Repeat("è", 5000), strings.Repeat("\x01", 5000), "rotto \xff qui"} {
		if err := p.a.scriviSegno(NomeRifiuto, nuovoRifiuto(idDiProva, errors.New(m))); err != nil {
			t.Fatal(err)
		}
		if motivo, ok := RifiutataSenzaToccare(p.fileRifiuto(), idDiProva); !ok || len(motivo) > motivoRifiutoMassimo+3 {
			t.Errorf("%v, %d byte", ok, len(motivo))
		}
	}
}
