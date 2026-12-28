package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// Slice 264 (D-259): senza il lucchetto della cartella dei download gestrip notte non scrive mai una prenotazione
// attiva, e un file sparito in una qualunque delle letture è «nessuna prenotazione». Tutto per l'aggiornamento e per il
// ritorno.

// provaLucchetto è una delle due prove (aggiornamento o ritorno), con quello che serve qui.
type provaLucchetto struct {
	*provaAggiorna
	file  string
	notte func() (string, error)
}

// perTutteEDue fa la prova con l'aggiornamento e con il ritorno prenotato.
func perTutteEDue(t *testing.T, f func(t *testing.T, p *provaLucchetto)) {
	t.Run("aggiornamento", func(t *testing.T) {
		p := nuovaProvaNotte(t)
		f(t, &provaLucchetto{p.provaAggiorna, p.file, p.notte})
	})
	t.Run("ritorno", func(t *testing.T) {
		p := nuovaProvaRitorno(t)
		if err := os.Mkdir(cartellaDownload(p.dati), 0o700); err != nil {
			t.Fatal(err)
		}
		f(t, &provaLucchetto{p.provaAggiorna, p.file, p.notte})
	})
}

// occupa prende il lucchetto dei download fino alla fine della prova.
func (p *provaLucchetto) occupa(t *testing.T) {
	t.Helper()
	l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
}

// byteDi dà i byte della prenotazione, che deve esserci.
func (p *provaLucchetto) byteDi(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(p.file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// sparita controlla che la prenotazione non sia ricomparsa.
func (p *provaLucchetto) sparita(t *testing.T) {
	t.Helper()
	if b, err := os.ReadFile(p.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("prenotazione ricomparsa: %s %v", b, err)
	}
}

// fermo controlla che non sia partito niente: prima è il giornale di prima di notte.
func (p *provaLucchetto) fermo(t *testing.T, prima giornale.Lettura) {
	t.Helper()
	dopo := giornale.Leggi(p.dati)
	stesso := dopo.Stato == prima.Stato && (dopo.Reg == nil) == (prima.Reg == nil) &&
		(dopo.Reg == nil || dopo.Reg.Id == prima.Reg.Id) // senza giornale Reg è nil
	if len(p.eventi) != 0 || !stesso {
		t.Fatalf("partito qualcosa: %v, giornale %v → %v", p.eventi, prima.Stato, dopo.Stato)
	}
}

// nonScritta: rifiuto con uscita 1 e il motivo nel messaggio, il file identico, la prenotazione valida nella pagina
// senza un motivo, e nessuna frase che prometta il motivo nella pagina.
func (p *provaLucchetto) nonScritta(t *testing.T, dice string) {
	t.Helper()
	prima, gPrima := p.byteDi(t), giornale.Leggi(p.dati)
	out, err := p.notte()
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), dice) ||
		!strings.Contains(err.Error(), "nella pagina il motivo di stanotte non c'è") {
		t.Fatalf("%v (codice %d)\n%s", err, codiceAggiorna(err), out)
	}
	if !strings.Contains(out, "non partito stanotte") || strings.Contains(out, "la prenotazione resta") {
		t.Errorf("uscita:\n%s", out)
	}
	if dopo := p.byteDi(t); dopo != prima {
		t.Fatalf("prenotazione riscritta senza il lucchetto:\n%s%s", prima, dopo)
	}
	st, err := statoDellaPrenotazione(p.file)
	if err != nil || st == nil || st.Problema != "" || st.Decaduta != nil || st.UltimoTentativo != nil {
		t.Fatalf("pagina: %+v %v", st, err)
	}
	p.fermo(t, gPrima)
}

// cambiaLettura e cambiaScrittura mettono un aggancio fino alla fine della prova.
func cambiaLettura(t *testing.T, f func(file string) (prenotazione.Prenotazione, bool, error)) {
	vecchia := leggiPrenotazione
	t.Cleanup(func() { leggiPrenotazione = vecchia })
	leggiPrenotazione = f
}

func cambiaScrittura(t *testing.T, f func(file string, p prenotazione.Prenotazione) error) {
	vecchia := scriviPrenotazione
	t.Cleanup(func() { scriviPrenotazione = vecchia })
	scriviPrenotazione = f
}

// Lucchetto occupato e nessuno tocca la prenotazione: identica, e il motivo è solo nel messaggio d'uscita.
func TestNotteOccupataNonScrive(t *testing.T) {
	perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
		p.occupa(t)
		p.nonScritta(t, "in uso")
	})
}

// Un errore del lucchetto che non è «occupata»: come occupato, niente scritto.
func TestNotteErroreDelLucchettoNonScrive(t *testing.T) {
	perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
		senzaPermessi(t, cartellaDownload(p.dati))
		p.nonScritta(t, "permission denied")
	})
}

// Il ritorno crea la cartella dei download se manca: un errore nel crearla o nel guardarla può passare da solo, niente
// scritto.
func TestNotteRitornoCartellaNonLettaNonScrive(t *testing.T) {
	t.Run("Mkdir", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("da root i permessi non fermano la creazione")
		}
		r := nuovaProvaRitorno(t)
		if err := os.Chmod(r.dati, 0o500); err != nil { //nolint:gosec // cartella: serve il bit x
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(r.dati, 0o700) }) //nolint:gosec // cartella: serve il bit x
		(&provaLucchetto{r.provaAggiorna, r.file, r.notte}).nonScritta(t, "permission denied")
	})
	t.Run("Lstat", func(t *testing.T) {
		r := nuovaProvaRitorno(t)
		vecchio := lstatDownload
		t.Cleanup(func() { lstatDownload = vecchio })
		lstatDownload = func(string) (os.FileInfo, error) { return nil, syscall.EIO }
		(&provaLucchetto{r.provaAggiorna, r.file, r.notte}).nonScritta(t, syscall.EIO.Error())
	})
}

// Una cartella dei download non vera non passa da sola: anche il ritorno decade, con il motivo nella pagina, e la notte
// dopo non parte niente. (Per l'aggiornamento: TestNotteDecade.)
func TestNotteRitornoCartellaNonVeraDecade(t *testing.T) {
	r := nuovaProvaRitorno(t)
	if err := os.Symlink(t.TempDir(), cartellaDownload(r.dati)); err != nil {
		t.Fatal(err)
	}
	p, prima := &provaLucchetto{r.provaAggiorna, r.file, r.notte}, giornale.Leggi(r.dati)
	if out, err := p.notte(); err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(out, "è decaduta") {
		t.Fatalf("%v\n%s", err, out)
	}
	st, err := statoDellaPrenotazione(p.file)
	if err != nil || st == nil || st.Decaduta == nil || !strings.Contains(st.Decaduta.Motivo, "non è una cartella vera") {
		t.Fatalf("pagina: %+v %v", st, err)
	}
	if out, err := p.notte(); err != nil || !strings.Contains(out, "è decaduta") {
		t.Fatalf("notte dopo: %v\n%s", err, out)
	}
	p.fermo(t, prima)
}

// Chi ha il lucchetto toglie la prenotazione mentre notte rifiuta (prima del lucchetto, o proprio prima di una
// scrittura, se ci fosse): il file non ricompare e la notte dopo non parte niente.
func TestNotteOccupataTolta(t *testing.T) {
	for _, quando := range []string{"prima del lucchetto", "prima della scrittura"} {
		t.Run(quando, func(t *testing.T) {
			perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
				p.occupa(t)
				prima := giornale.Leggi(p.dati)
				tolta := false
				togli := func() {
					tolta = true
					if err := prenotazione.Togli(p.file); err != nil {
						t.Fatal(err)
					}
				}
				if quando == "prima del lucchetto" {
					vecchio := primaDelLucchettoNotte
					t.Cleanup(func() { primaDelLucchettoNotte = vecchio })
					primaDelLucchettoNotte = togli
				} else {
					cambiaScrittura(t, func(file string, pr prenotazione.Prenotazione) error {
						togli()
						return prenotazione.Scrivi(file, pr)
					})
				}
				out, err := p.notte()
				if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "in uso") {
					t.Fatalf("%v\n%s", err, out)
				}
				if !tolta {
					togli() // nessuna scrittura: la toglie subito dopo
				}
				p.sparita(t)
				if out, err := p.notte(); err != nil || !strings.Contains(out, "Nessuna operazione prenotata") {
					t.Fatalf("notte dopo: %v\n%s", err, out)
				}
				p.fermo(t, prima)
			})
		})
	}
}

// Annullata durante una lettura, la prima o quella sotto il lucchetto: fra le due letture del file (il contenuto e i
// byte) o dentro la prima (che allora la dice illeggibile). È «nessuna prenotazione»: uscita 0, il file non ricompare.
func TestNotteAnnullataDuranteLaLettura(t *testing.T) {
	for _, dentro := range []bool{false, true} {
		for _, lettura := range []int{1, 2} {
			t.Run(fmt.Sprintf("lettura %d, dentro %v", lettura, dentro), func(t *testing.T) {
				perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
					if lettura == 1 {
						p.occupa(t) // con i byte nil si arrivava alla scrittura senza lucchetto
					}
					prima, n := giornale.Leggi(p.dati), 0
					cambiaLettura(t, func(file string) (prenotazione.Prenotazione, bool, error) {
						pr, presente, err := prenotazione.Leggi(file)
						if n++; n != lettura {
							return pr, presente, err
						}
						if err := os.Remove(file); err != nil {
							t.Fatal(err)
						}
						if dentro {
							return prenotazione.Prenotazione{}, true, fmt.Errorf("%w: cambiato durante la lettura", prenotazione.ErrIlleggibile)
						}
						return pr, presente, err
					})
					out, err := p.notte()
					if err != nil || !strings.Contains(out, "Nessuna operazione prenotata") {
						t.Fatalf("%v\n%s", err, out)
					}
					if n != lettura {
						t.Fatalf("%d letture, attese %d", n, lettura)
					}
					p.sparita(t)
					p.fermo(t, prima)
				})
			})
		}
	}
}

// Annullata fra le due letture con la cartella dei download sparita: nemmeno «decaduta» ricompare.
func TestNotteAnnullataSenzaCartella(t *testing.T) {
	p := nuovaProvaNotte(t)
	if err := os.RemoveAll(cartellaDownload(p.dati)); err != nil {
		t.Fatal(err)
	}
	cambiaLettura(t, func(file string) (prenotazione.Prenotazione, bool, error) {
		pr, presente, err := prenotazione.Leggi(file)
		_ = os.Remove(file)
		return pr, presente, err
	})
	if out, err := p.notte(); err != nil || !strings.Contains(out, "Nessuna operazione prenotata") {
		t.Fatalf("%v\n%s", err, out)
	}
	(&provaLucchetto{p.provaAggiorna, p.file, p.notte}).sparita(t)
}

// Cambiata fra le due letture, la prima o quella sotto il lucchetto: stanotte niente, e la prenotazione nuova resta
// com'è. Anche quando la prima era decaduta: quella nuova non parte al suo posto.
func TestNotteCambiataFraLeDueLetture(t *testing.T) {
	for _, decaduta := range []bool{false, true} {
		for _, lettura := range []int{1, 2} {
			if decaduta && lettura == 2 {
				continue // una decaduta si ferma alla prima lettura
			}
			t.Run(fmt.Sprintf("lettura %d, decaduta %v", lettura, decaduta), func(t *testing.T) {
				perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
					buona, _, err := prenotazione.Leggi(p.file)
					if err != nil {
						t.Fatal(err)
					}
					if decaduta {
						vecchia := buona
						vecchia.Decaduta = &prenotazione.Tentativo{Quando: oraChiusa, Motivo: "prova"}
						if err := prenotazione.Scrivi(p.file, vecchia); err != nil {
							t.Fatal(err)
						}
					}
					prima, n, nuova := giornale.Leggi(p.dati), 0, ""
					cambiaLettura(t, func(file string) (prenotazione.Prenotazione, bool, error) {
						pr, presente, err := prenotazione.Leggi(file)
						if n++; n == lettura {
							altra := buona
							altra.Utente = "altro@example.com"
							if err := prenotazione.Scrivi(file, altra); err != nil {
								t.Fatal(err)
							}
							nuova = p.byteDi(t)
						}
						return pr, presente, err
					})
					if out, err := p.notte(); !errors.Is(err, errCambiataAdesso) || codiceAggiorna(err) != uscitaNienteCambiato {
						t.Fatalf("%v\n%s", err, out)
					}
					if b := p.byteDi(t); b != nuova {
						t.Fatalf("prenotazione nuova toccata:\n%s%s", nuova, b)
					}
					p.fermo(t, prima)
				})
			})
		}
	}
}

// Con il lucchetto preso: il motivo si scrive come prima; se il file è sparito prima della scrittura non ricompare, e
// l'uscita non dice che la prenotazione resta.
func TestNotteConIlLucchettoPreso(t *testing.T) {
	for _, sparisce := range []bool{false, true} {
		t.Run(fmt.Sprintf("sparisce %v", sparisce), func(t *testing.T) {
			perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
				prima := giornale.Leggi(p.dati)
				p.a.controllaChiavetta = func(string, string) error {
					if l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati)); !errors.Is(err, aggiornamenti.ErrOccupata) {
						if err == nil {
							_ = l.Close()
						}
						t.Errorf("lucchetto non tenuto: %v", err)
					}
					if sparisce {
						if err := os.Remove(p.file); err != nil {
							t.Fatal(err)
						}
					}
					return errors.New("non montata")
				}
				out, err := p.notte()
				if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "non montata") {
					t.Fatalf("%v\n%s", err, out)
				}
				p.fermo(t, prima)
				if sparisce {
					p.sparita(t)
					if strings.Contains(out, "la prenotazione resta") || !strings.Contains(err.Error(), "non c'è più") {
						t.Fatalf("%v\n%s", err, out)
					}
					return
				}
				st, errS := statoDellaPrenotazione(p.file)
				if errS != nil || st == nil || st.Decaduta != nil || st.UltimoTentativo == nil ||
					!strings.Contains(st.UltimoTentativo.Motivo, "non montata") || !strings.Contains(out, "la prenotazione resta") {
					t.Fatalf("%+v %v\n%s", st, errS, out)
				}
			})
		})
	}
}

// Sparita sotto il lucchetto prima di una decadenza: non ricompare nemmeno decaduta.
func TestNotteSparitaPrimaDellaDecadenza(t *testing.T) {
	p := nuovaProvaNotte(t)
	vecchia := improntaManifest
	t.Cleanup(func() { improntaManifest = vecchia })
	improntaManifest = func(string) (string, error) {
		_ = os.Remove(p.file)
		return "", fmt.Errorf("%w: %w", prenotazione.ErrPacchetto, syscall.ENOENT)
	}
	if out, err := p.notte(); err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
		t.Fatalf("%v\n%s", err, out)
	}
	(&provaLucchetto{p.provaAggiorna, p.file, p.notte}).sparita(t)
}

// scriviSeUguale: scrive solo sul file con gli stessi byte; se il file non c'è rifiuta sempre, anche con letti nil.
func TestScriviSeUguale(t *testing.T) {
	file := filepath.Join(t.TempDir(), prenotazione.NomeFile)
	pr := ritornoPrenotato()
	for _, letti := range [][]byte{nil, {}, []byte("x")} {
		if err := scriviSeUguale(file, letti, pr); err == nil || !strings.Contains(err.Error(), "non c'è più") {
			t.Fatalf("file assente, letti %q: %v", letti, err)
		}
		if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("scritto: %v", err)
		}
	}
	if err := prenotazione.Scrivi(file, pr); err != nil {
		t.Fatal(err)
	}
	letti, _ := os.ReadFile(file)
	nuova := pr
	nuova.Utente = "altro@example.com"
	if err := scriviSeUguale(file, []byte("altro"), nuova); err == nil || !strings.Contains(err.Error(), "cambiata intanto") {
		t.Fatalf("cambiata: %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != string(letti) {
		t.Fatalf("riscritta: %s", b)
	}
	if err := scriviSeUguale(file, letti, nuova); err != nil {
		t.Fatal(err)
	}
	if l, _, err := prenotazione.Leggi(file); err != nil || l.Utente != "altro@example.com" {
		t.Fatalf("%+v %v", l, err)
	}
}

// La pagina intera con il lucchetto occupato: l'aggiornamento resta prenotato, senza motivo.
func TestPaginaDopoNotteOccupata(t *testing.T) {
	n := nuovaProvaNotte(t)
	p := &provaLucchetto{n.provaAggiorna, n.file, n.notte}
	p.occupa(t)
	if _, err := p.notte(); err == nil {
		t.Fatal("partito")
	}
	st := paginaDi(n.provaAggiorna, nil).Stato(context.Background()).Prenotazione
	if st == nil || st.Versione != "1.5.0" || st.Problema != "" || st.UltimoTentativo != nil || st.Decaduta != nil {
		t.Fatalf("%+v", st)
	}
}
