//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Dopo un «dati-in-movimento» rimasto nello stato non si fa niente di nuovo finché il tecnico non ha risolto a mano proprio
// quell'operazione (slice 274, D-271).

const (
	idFermo              = "77777777777777777777777777777777"
	aggiornamentoInCorso = "risolta, poi un aggiornamento in corso"
)

// giornaleDi è un giornale vero in una cartella dei dati; ogni passo è un'ora dopo quello di prima.
type giornaleDi struct {
	t    *testing.T
	dati string
	ora  time.Time
}

func (g *giornaleDi) con(fai func(l *giornale.Lucchetto, o clock.Orologio) error) {
	g.t.Helper()
	g.ora = g.ora.Add(time.Hour)
	l, err := giornale.Prendi(g.dati)
	if err != nil {
		g.t.Fatal(err)
	}
	if err := errors.Join(fai(l, clock.NuovoFinto(g.ora)), l.Rilascia()); err != nil {
		g.t.Fatal(err)
	}
}

func (g *giornaleDi) interrotta(id string) {
	g.t.Helper()
	g.con(func(l *giornale.Lucchetto, o clock.Orologio) error {
		_, err := giornale.IniziaConId(l, o, giornale.OperazioneTornaIndietro, "1.3.0", "1.0.0", id, []string{"uno"})
		return err
	})
}

// inCorso è un aggiornamento che un comando vivo sta aspettando: i due lucchetti restano presi fino alla fine della prova.
func (g *giornaleDi) inCorso(id string) {
	g.t.Helper()
	g.ora = g.ora.Add(time.Hour)
	l, err := giornale.Prendi(g.dati)
	if err != nil {
		g.t.Fatal(err)
	}
	la, err := giornale.PrendiAggiornamento(g.dati)
	if err != nil {
		g.t.Fatal(err)
	}
	g.t.Cleanup(func() { _, _ = la.Rilascia(), l.Rilascia() })
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(g.ora), giornale.OperazioneAggiornamento, "1.0.0", "1.3.0", id, passiVeri(giornale.OperazioneAggiornamento))
	if err == nil {
		err = op.Passo(2)
	}
	if err != nil {
		g.t.Fatal(err)
	}
}

func (g *giornaleDi) riuscita(id string) {
	g.t.Helper()
	g.con(func(l *giornale.Lucchetto, o clock.Orologio) error {
		op, err := giornale.IniziaConId(l, o, "import", "", "", id, []string{"uno"})
		if err != nil {
			return err
		}
		return op.Fine(giornale.EsitoRiuscita, "")
	})
}

func (g *giornaleDi) risolvi() (storico string) {
	g.t.Helper()
	g.con(func(l *giornale.Lucchetto, o clock.Orologio) error {
		r, err := giornale.Risolvi(l, o, "controllato")
		storico = r.Storico
		return err
	})
	return storico
}

// storie sono i modi in cui il giornale può essere dopo un «dati-in-movimento» di idFermo. rifiuto: le parole che il rifiuto
// deve dire, nil se si può andare avanti. senzaTraccia: di idFermo non si sa niente, e il rifiuto dice che cosa copiare dopo un
// ripristino in una cartella nuova.
var storie = []struct {
	nome    string
	fai     func(g *giornaleDi)
	rifiuto []string

	senzaTraccia bool
}{
	{"interrotta, non risolta", func(g *giornaleDi) { g.interrotta(idFermo) }, []string{giornale.NomeGiornale}, false},
	{"nessun giornale", func(*giornaleDi) {}, []string{giornale.NomeGiornale}, true},
	{"risolta", func(g *giornaleDi) { g.interrotta(idFermo); g.risolvi() }, nil, false},
	{"risolta, poi un import e altre operazioni", func(g *giornaleDi) {
		g.interrotta(idFermo)
		g.risolvi()
		g.riuscita(strings.Repeat("5", 32))
		g.riuscita(strings.Repeat("6", 32))
	}, nil, false},
	{"risolta, poi risolta un'altra", func(g *giornaleDi) {
		g.interrotta(idFermo)
		g.risolvi()
		g.interrotta(strings.Repeat("5", 32))
		g.risolvi()
	}, nil, false},
	{"risolta, poi un torna-indietro interrotto", func(g *giornaleDi) {
		g.interrotta(idFermo)
		g.risolvi()
		g.interrotta(strings.Repeat("5", 32))
	}, nil, false},
	{aggiornamentoInCorso, func(g *giornaleDi) {
		g.interrotta(idFermo)
		g.risolvi()
		g.inCorso(idDiProva)
	}, nil, false},
	{"risolta un'altra", func(g *giornaleDi) { g.interrotta(strings.Repeat("5", 32)); g.risolvi() }, []string{giornale.NomeGiornale}, true},
	{"nello storico ma mai risolta", func(g *giornaleDi) {
		g.interrotta(idFermo)
		b, err := os.ReadFile(filepath.Join(g.dati, giornale.NomeGiornale))
		if err == nil {
			err = errors.Join(os.WriteFile(filepath.Join(g.dati, "giornale-storico-20260101-000000.json"), b, 0o600),
				os.Remove(filepath.Join(g.dati, giornale.NomeGiornale)))
		}
		if err != nil {
			g.t.Fatal(err)
		}
	}, []string{giornale.NomeGiornale}, false},
	{"storico che manca", func(g *giornaleDi) {
		g.interrotta(idFermo)
		s := g.risolvi()
		if err := os.Remove(filepath.Join(g.dati, s)); err != nil {
			g.t.Fatal(err)
		}
	}, []string{"manca", "giornale-storico-20261219-"}, false},
	{"storico che non si legge", func(g *giornaleDi) {
		g.interrotta(idFermo)
		scriviFile(g.t, filepath.Join(g.dati, g.risolvi()), "{")
	}, []string{"illeggibile", "giornale-storico-20261219-"}, false},
	{"un altro storico che non si legge", func(g *giornaleDi) {
		g.interrotta(idFermo)
		g.risolvi()
		scriviFile(g.t, filepath.Join(g.dati, "giornale-storico-20260101-000000.json"), "{")
	}, []string{"illeggibile", "giornale-storico-20260101-000000.json"}, false},
	{"giornale che non si legge", func(g *giornaleDi) {
		g.interrotta(idFermo)
		g.risolvi()
		scriviFile(g.t, filepath.Join(g.dati, giornale.NomeGiornale), "{")
	}, []string{"non si legge", giornale.NomeGiornale}, false},
}

func controllaRifiuto(t *testing.T, err error, parole []string) {
	t.Helper()
	if err == nil {
		t.Fatal("accettato")
	}
	for _, p := range append([]string{"dati-in-movimento", idFermo, "/x/da-parte", "erve chi ti aiuta con GestRip",
		"possono anche non essere stati ancora spostati"}, parole...) {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("il rifiuto non dice %q: %v", p, err)
		}
	}
	testo := strings.ReplaceAll(err.Error(), "la cancellazione non è resa durevole", "") // della richiesta, non dei dati
	for _, p := range []string{"cancell", "elimin", "rimuov", "togli"} {
		if strings.Contains(testo, p) {
			t.Errorf("il rifiuto parla di cancellare: %v", err)
		}
	}
}

func fermo(torna bool) aggiorna.Scambio {
	s := aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: idFermo, Da: "1.0.0", A: "1.2.0", DatiNuovi: "/x/da-parte",
		Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)}
	if torna {
		s.Da, s.A, s.Riferimento = "1.3.0", "1.0.0", idRiferimento
	}
	return s
}

func nuovoGiornaleDi(t *testing.T, dati string) *giornaleDi {
	return &giornaleDi{t, dati, time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)}
}

func TestDatiInMovimentoRifiuto(t *testing.T) {
	for _, s := range storie {
		t.Run(s.nome, func(t *testing.T) {
			dati := t.TempDir()
			s.fai(nuovoGiornaleDi(t, dati))
			err := DatiInMovimento(dati, fermo(false))
			if s.rifiuto == nil {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			controllaRifiuto(t, err, s.rifiuto)
			for _, p := range []string{"ripristinato un backup in una cartella nuova", "giornale-storico-*.json", "senza sovrascrivere"} {
				if strings.Contains(fmt.Sprint(err), p) != s.senzaTraccia {
					t.Errorf("«%s» atteso %v: %v", p, s.senzaTraccia, err)
				}
			}
		})
	}
	// Ogni altro esito non riguarda questa funzione.
	for _, e := range []string{"", aggiorna.EsitoFallito, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRientroInCorso} {
		if err := DatiInMovimento("/non/esiste", aggiorna.Scambio{Esito: e}); err != nil {
			t.Errorf("%q: %v", e, err)
		}
	}
}

// L'aiutante: rifiuta senza toccare niente (stato byte per byte, dati, servizio), qualunque guasto ci sia prima; dopo la
// risoluzione l'aggiornamento arriva in fondo.
func TestAiutanteConDatiInMovimento(t *testing.T) {
	for _, s := range storie {
		for _, guasto := range guastiRipetuta {
			if s.rifiuto == nil && guasto.causa+guasto.nome != "tutto a posto" {
				continue
			}
			t.Run(s.nome+"/"+guasto.nome, func(t *testing.T) {
				p := nuovaProva(t)
				p.richiedi(t, "1.3.0")
				if err := aggiorna.RegistraScambio(p.a.fileStato, fermo(false)); err != nil {
					t.Fatal(err)
				}
				s.fai(nuovoGiornaleDi(t, p.a.cartellaDati))
				if s.nome == aggiornamentoInCorso { // con il giornale e i lucchetti veri del comando
					p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(p.a.cartellaDati, id) }
				}
				guasto.rompi(t, p)
				p.fsyncDellaRichiesta(t, guasto.fsync)
				stato, dati := p.byteDelloStato(t), foto(t, p.a.cartellaDati)
				esito, err := p.a.esegui(context.Background())
				if s.rifiuto == nil {
					if err != nil || esito != aggiorna.EsitoRiuscito || p.corrente(t) != "1.3.0" {
						t.Fatalf("%q %v", esito, err)
					}
					return
				}
				controllaRifiuto(t, err, s.rifiuto)
				if esito != "" || string(stato) != string(p.byteDelloStato(t)) || !uguali(dati, foto(t, p.a.cartellaDati)) {
					t.Errorf("esito %q, stato o dati toccati", esito)
				}
				p.nessunServizio(t)
				p.richiestaTolta(t)
			})
		}
	}
}

// Lo stesso torna-indietro non si riprova neanche dopo la risoluzione: i dati li ha rimessi a posto il tecnico, non si sa come.
func TestTornaIndietroDopoDatiInMovimento(t *testing.T) {
	for i := range 2 * len(guastiRipetuta) {
		risolta, guasto := i%2 == 1, guastiRipetuta[i/2]
		t.Run(fmt.Sprintf("risolta=%v/%s", risolta, guasto.nome), func(t *testing.T) {
			p := nuovaProvaTorna(t)
			if err := aggiorna.RegistraScambio(p.a.fileStato, fermo(true)); err != nil {
				t.Fatal(err)
			}
			g := nuovoGiornaleDi(t, p.a.cartellaDati)
			g.interrotta(idFermo)
			if risolta {
				g.risolvi()
			}
			guasto.rompi(t, p.prova)
			p.fsyncDellaRichiesta(t, guasto.fsync)
			stato, dati := p.byteDelloStato(t), foto(t, p.a.cartellaDati)
			esito, err := p.a.esegui(context.Background())
			controllaRifiuto(t, err, nil)
			if esito != "" || string(stato) != string(p.byteDelloStato(t)) || !uguali(dati, foto(t, p.a.cartellaDati)) {
				t.Errorf("esito %q, stato o dati toccati", esito)
			}
			if risolta != strings.Contains(err.Error(), "Non riprovo") {
				t.Errorf("rifiuto %v", err)
			}
			p.nessunServizio(t)
			p.richiestaTolta(t)
		})
	}
}

// Il torna-indietro ucciso davvero (SIGKILL) intorno a «dati-in-movimento»: come TestRipresaDopoUnProcessoUcciso, a ogni passo
// del giro. Riparte finché nessun file è stato spostato.
const figlioUccisoMovimento = "GESTRIP_FIGLIO_UCCISO_MOVIMENTO"

func TestFiglioUccisoMovimento(t *testing.T) {
	v := os.Getenv(figlioUccisoMovimento)
	if v == "" {
		t.Skip("lo lancia TestMovimentoUcciso")
	}
	m := osserva(t, giriMovimento()[1])
	m.senzaAltr = true
	if _, err := fmt.Sscan(v, &m.spegniA); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(luoghiFiglio{m.p.a.radice, m.p.a.cartellaDati, m.p.a.cartellaStato, m.p.a.fileStato, m.p.a.cartellaRichiesta, m.p.id})
	if err != nil {
		t.Fatal(err)
	}
	scriviFile(t, filepath.Join(os.Getenv("TMPDIR"), "luoghi.json"), string(b))
	m.spegni = func() { _ = syscall.Kill(os.Getpid(), syscall.SIGKILL); select {} }
	l, err := giornale.Prendi(m.p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	la, err := giornale.PrendiAggiornamento(m.p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(oraDiProva(t)), giornale.OperazioneTornaIndietro, "1.3.0", "1.0.0", m.p.id, passiVeri(giornale.OperazioneTornaIndietro))
	if err == nil {
		err = op.Passo(2)
	}
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.p.a.esegui(context.Background())
	t.Fatalf("non ucciso: %v %v %v", err, l, la)
}

func TestMovimentoUcciso(t *testing.T) {
	// ferma, prima dello stato, stato, ferma, tre rinomine, current.
	// Dopo la terza rinomina il database di prima è al suo posto: la ripresa finisce il ritorno (slice 276). Con current già cambiato
	// può essere un rientro: fermo.
	for n, riparte := range []bool{true, true, true, true, false, false, true, false} {
		t.Run(fmt.Sprint(n+1), func(t *testing.T) {
			tmp := t.TempDir()
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestFiglioUccisoMovimento$", "-test.v")
			cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d", figlioUccisoMovimento, n+1), "TMPDIR="+tmp)
			out, err := cmd.CombinedOutput()
			var uscita *exec.ExitError
			if !errors.As(err, &uscita) || uscita.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
				t.Fatalf("il figlio non è stato ucciso: %v\n%s", err, out)
			}
			var l luoghiFiglio
			b, err := os.ReadFile(filepath.Join(tmp, "luoghi.json"))
			if err := errors.Join(err, json.Unmarshal(b, &l)); err != nil {
				t.Fatal(err)
			}
			p := nuovaProva(t)
			p.a.radice, p.a.cartellaDati, p.a.cartellaStato = l.Radice, l.Dati, l.CartellaStato
			p.a.fileStato, p.a.cartellaRichiesta = l.FileStato, l.Richieste
			p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(l.Dati, id) }
			p.a.accensione = func() (string, error) { return "accensione-2", nil }
			p.a.stessoBinario = func(int, string) error { return nil }
			p.erroriUnaVolta["salute"] = errFinto // il servizio è fermo finché l'aiutante non lo avvia
			prima, stato := foto(t, l.Dati), p.byteDelloStato(t)
			e, err := p.chiedi(t, ripresaDi(l.Sorgente)) // qui Sorgente è l'id
			if !uguali(prima, foto(t, l.Dati)) {
				t.Error("la cartella dei dati è cambiata")
			}
			if !riparte {
				if err == nil || e != "" || p.chiamate != nil || string(stato) != string(p.byteDelloStato(t)) {
					t.Fatalf("doveva restare fermo: %q %v %v", e, err, p.chiamate)
				}
				if u := p.ultimo(t); u.Esito != aggiorna.EsitoDatiInMovimento {
					t.Errorf("stato %+v", u)
				}
				return
			}
			voluto := aggiorna.EsitoFallitoPrima
			if n >= 6 {
				voluto = aggiorna.EsitoRitornato
			}
			if u := p.ultimo(t); err != nil || e != voluto || u.Esito != e || p.chiamate[len(p.chiamate)-1] != "avvia" {
				t.Fatalf("%q %v %v %+v", e, err, p.chiamate, u)
			}
		})
	}
}

// Lo stato che non si legge ferma l'aiutante prima di ogni ramo, anche se un attimo dopo si legge di nuovo: niente esito sopra un
// «dati-in-movimento» che nessuno ha visto. La richiesta si toglie lo stesso.
func TestAiutanteConLoStatoCheNonSiLegge(t *testing.T) {
	nonDaRoot(t)
	for _, tipo := range tipiRipetuta {
		for _, guasto := range guastiRipetuta {
			for _, aspetta := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/aspettato=%v", tipo.nome, guasto.nome, aspetta), func(t *testing.T) {
					p := tipo.prepara(t)
					p.a.comandoAspetta = func(string) (bool, error) { return aspetta, nil }
					if err := aggiorna.RegistraScambio(p.a.fileStato, fermo(false)); err != nil {
						t.Fatal(err)
					}
					guasto.rompi(t, p)
					p.fsyncDellaRichiesta(t, guasto.fsync)
					stato, dati := p.byteDelloStato(t), foto(t, p.a.cartellaDati)
					torna := func() {
						if err := os.Chmod(p.a.fileStato, 0o644); err != nil {
							t.Fatal(err)
						}
					}
					if err := os.Chmod(p.a.fileStato, 0); err != nil {
						t.Fatal(err)
					}
					registra := p.a.registra
					p.a.registra = func(f string, s aggiorna.Scambio) error { torna(); return registra(f, s) }
					esito, err := p.a.esegui(context.Background())
					torna()
					if err == nil || esito != "" {
						t.Fatalf("%q %v", esito, err)
					}
					for _, m := range []string{"il file di stato dell'aiutante " + p.a.fileStato + " non si legge", "erve chi ti aiuta con GestRip", "non va cancellato", "già stata eseguita"} {
						if !strings.Contains(err.Error(), m) {
							t.Errorf("manca %q: %v", m, err)
						}
					}
					if string(stato) != string(p.byteDelloStato(t)) || !uguali(dati, foto(t, p.a.cartellaDati)) ||
						slices.ContainsFunc(p.chiamate, func(c string) bool { return c != "fsync richiesta" }) {
						t.Errorf("toccato qualcosa: %v, stato %+v", p.chiamate, p.ultimo(t))
					}
					p.richiestaTolta(t)
				})
			}
		}
	}
}

// Un errore di un attimo non rifiuta niente e non nasconde niente: si riprova, e poi valgono i controlli di sempre.
func TestAiutanteConLoStatoCheTornaLeggibile(t *testing.T) {
	nonDaRoot(t)
	for _, c := range []struct {
		nome, dice string
		stato      func(tipo tipoRipetuta) aggiorna.Scambio
	}{
		{"niente di strano", "", func(tipoRipetuta) aggiorna.Scambio {
			s := fermo(false)
			s.Esito, s.DatiNuovi = aggiorna.EsitoFallito, ""
			return s
		}},
		{"dati in movimento", "dati-in-movimento", func(tipoRipetuta) aggiorna.Scambio { return fermo(false) }},
		{"richiesta già eseguita", motivoRipetuta, func(tipoRipetuta) aggiorna.Scambio {
			s := fermo(false)
			s.Id, s.Esito, s.DatiNuovi = idDiProva, aggiorna.EsitoFallito, ""
			return s
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			tipo := tipiRipetuta[0]
			p := tipo.prepara(t)
			if err := aggiorna.RegistraScambio(p.a.fileStato, c.stato(tipo)); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(p.a.fileStato, 0); err != nil {
				t.Fatal(err)
			}
			fatto := make(chan error, 1)
			go func() {
				time.Sleep(100 * time.Millisecond)
				fatto <- os.Chmod(p.a.fileStato, 0o644)
			}()
			esito, err := p.a.esegui(context.Background())
			if e := <-fatto; e != nil {
				t.Fatal(e)
			}
			if c.dice == "" {
				if err != nil || esito != aggiorna.EsitoRiuscito {
					t.Fatalf("%q %v", esito, err)
				}
				return
			}
			if err == nil || esito != "" || !strings.Contains(err.Error(), c.dice) || len(p.chiamate) != 0 {
				t.Fatalf("%q %v %v", esito, err, p.chiamate)
			}
		})
	}
}
