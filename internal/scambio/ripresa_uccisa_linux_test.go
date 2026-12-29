//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Il blackout visto come processo ucciso davvero (SIGKILL: niente defer, lucchetti lasciati dal sistema), a ogni passo del
// giro e della ripresa. Il figlio è questo stesso programma di test: fa il comando (giornale, lucchetti, richiesta) e
// l'aiutante. Il padre guarda che cosa è rimasto e fa la ripresa «alla nuova accensione».

const figlioUcciso = "GESTRIP_FIGLIO_UCCISO"

type luoghiFiglio struct{ Radice, Dati, CartellaStato, FileStato, Richieste, Sorgente string }

func TestFiglioUcciso(t *testing.T) {
	v := os.Getenv(figlioUcciso)
	if v == "" {
		t.Skip("lo lancia TestRipresaDopoUnProcessoUcciso")
	}
	modo, passo, _ := strings.Cut(v, "/")
	p := interrotta(t, false)
	uccidi := func() { _ = syscall.Kill(os.Getpid(), syscall.SIGKILL); select {} }
	b, err := json.Marshal(luoghiFiglio{p.a.radice, p.a.cartellaDati, p.a.cartellaStato, p.a.fileStato, p.a.cartellaRichiesta, p.sorgente})
	if err != nil {
		t.Fatal(err)
	}
	scriviFile(t, filepath.Join(os.Getenv("TMPDIR"), "luoghi.json"), string(b))
	p.uccidi = uccidi
	if modo == "ripresa" {
		if err := os.Mkdir(filepath.Join(p.a.radice, "releases", "1.3.0"), 0o755); err != nil {
			t.Fatal(err)
		}
		p.copiata(t)
		p.panico = passo
		_, err := p.chiedi(t, ripresaDi(idInterrotta))
		t.Fatalf("non ucciso: %v", err)
	}
	// Il giro intero: il giornale di interrotta si rifà con i lucchetti tenuti da questo processo.
	if err := os.Remove(filepath.Join(p.a.cartellaDati, giornale.NomeGiornale)); err != nil {
		t.Fatal(err)
	}
	lg, err := giornale.Prendi(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	la, err := giornale.PrendiAggiornamento(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := giornale.IniziaConId(lg, clock.NuovoFinto(oraDiProva(t)), giornale.OperazioneAggiornamento, "1.0.0", "1.3.0", idInterrotta, passiVeri(giornale.OperazioneAggiornamento))
	if err != nil {
		t.Fatal(err)
	}
	if passo == "backup" {
		uccidi()
	}
	if err := op.Passo(2); err != nil {
		t.Fatal(err)
	}
	p.id = idInterrotta
	if passo == "richiesta" {
		b, err := CodificaRichiesta(Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente})
		if err != nil {
			t.Fatal(err)
		}
		scriviFile(t, filepath.Join(p.a.cartellaRichiesta, NomeRichiesta), string(b))
		uccidi()
	}
	p.panico = passo
	_, err = p.chiedi(t, Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente})
	t.Fatalf("non ucciso: %v %v %v", err, la, lg)
}

func TestRipresaDopoUnProcessoUcciso(t *testing.T) {
	for _, c := range []struct {
		modo, passo string
		riparte     bool
	}{
		{"giro", "backup", true}, {"giro", "richiesta", true}, {"giro", "verifica", true}, {"giro", "copia", true},
		{"giro", "versione", true}, {"giro", "ferma", true}, {"giro", "copiadb", true}, {"giro", "scambia", true},
		{"giro", "avvia", false}, {"giro", "salute", false},
		{"ripresa", "togli", true}, {"ripresa", "esito", true}, {"ripresa", "avvia", true},
	} {
		t.Run(c.modo+"/"+c.passo, func(t *testing.T) {
			tmp := t.TempDir()
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestFiglioUcciso$", "-test.v")
			cmd.Env = append(os.Environ(), figlioUcciso+"="+c.modo+"/"+c.passo, "TMPDIR="+tmp)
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
			p.a.stessoBinario = func(_ int, b string) error {
				if c, err := aggiorna.Corrente(l.Radice); err != nil || b != binarioDi(l.Radice, c.String()) {
					return errFinto
				}
				return nil
			}
			p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(l.Dati, id) }
			p.a.accensione = func() (string, error) { return "accensione-2", nil }
			if s := giornale.Leggi(l.Dati).Stato; s != giornale.Interrotta {
				t.Fatalf("giornale %v", s)
			}
			prima, radice := foto(t, l.Dati), foto(t, l.Radice)
			p.erroriUnaVolta["salute"] = errFinto // il PC si è appena riacceso: il servizio è fermo
			var e string
			if c.passo == "richiesta" { // rimasta sul disco: la unit path fa partire l'aiutante da sola
				e, err = p.a.esegui(context.Background())
			} else {
				e, err = p.chiedi(t, ripresaDi(idInterrotta))
			}
			if !uguali(prima, foto(t, l.Dati)) {
				t.Error("la cartella dei dati è cambiata")
			}
			if !c.riparte { // la nuova era in prova: si finisce (slice 280)
				if u := p.ultimo(t); err != nil || e != aggiorna.EsitoRiuscito || u.Id != idInterrotta || u.Esito != e || !uguali(radice, foto(t, l.Radice)) {
					t.Fatalf("doveva finire la prova: %q %v %v %+v", e, err, p.chiamate, u)
				}
				return
			}
			if err != nil || p.chiamate[len(p.chiamate)-1] != "avvia" {
				t.Fatalf("%q %v %v", e, err, p.chiamate)
			}
			if u := p.ultimo(t); u.Id != idInterrotta || u.Esito != aggiorna.EsitoFallitoPrima {
				t.Errorf("%+v", u)
			}
			if v := p.corrente(t); v != "1.0.0" {
				t.Errorf("current %s", v)
			}
			if _, err := os.Lstat(filepath.Join(l.Radice, "releases", "1.3.0")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("la versione mai usata è rimasta: %v", err)
			}
		})
	}
}

// Rilievi della revisione: il torna-indietro senza riferimento, i lucchetti discordi, il tentativo contato anche con un errore
// prima, la potatura che non si fa per una ripresa.
func TestRipresaRilieviDellaRevisione(t *testing.T) {
	t.Run("torna-indietro, fallito senza riferimento", func(t *testing.T) {
		p := interrotta(t, true)
		p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, Da: "1.0.0", A: "0.9.0"})
		if e, err := p.chiedi(t, ripresaDi(idInterrotta)); err == nil || e != "" || len(p.chiamate) != 0 {
			t.Errorf("%q %v %v", e, err, p.chiamate)
		}
	})
	t.Run("non si sa se il comando aspetta: il riferimento resta", func(t *testing.T) {
		p := interrotta(t, true)
		p.a.comandoAspetta = func(string) (bool, error) { return false, errFinto }
		e, err := p.chiedi(t, Richiesta{Tipo: TipoTornaIndietro, Id: idInterrotta, Versione: "0.9.0", Riferimento: idDaDisfare})
		if u := p.ultimo(t); err == nil || e != aggiorna.EsitoFallito || u.Riferimento != idDaDisfare || u.Da != "1.0.0" {
			t.Errorf("%q %v %+v", e, err, u)
		}
	})
	t.Run("solo il lucchetto dell'aggiornamento", func(t *testing.T) {
		p := interrotta(t, false)
		l, err := giornale.PrendiAggiornamento(p.a.cartellaDati)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := comandoAspettaVero(p.a.cartellaDati, idInterrotta); err == nil {
			t.Error("deve essere un «non si sa»")
		}
		if err := l.Rilascia(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("fsync della richiesta caduto: il tentativo conta", func(t *testing.T) {
		p := interrotta(t, false)
		vera := p.a.fsyncCartella
		p.a.fsyncCartella = func(int) error { return errFinto }
		if e, err := p.chiedi(t, ripresaDi(idInterrotta)); !errors.Is(err, errFinto) || e != "" || len(p.chiamate) != 0 {
			t.Errorf("%q %v %v", e, err, p.chiamate)
		}
		p.a.fsyncCartella = vera
		acc, err := p.a.accensione()
		if err != nil {
			t.Fatal(err)
		}
		if già, err := GiàTentata(filepath.Join(p.a.cartellaStato, NomeRipresa), idInterrotta, acc); err != nil || !già {
			t.Errorf("tentativo non segnato: %v %v", già, err)
		}
	})
	t.Run("comando morto, fsync caduto: il tentativo conta", func(t *testing.T) {
		p := interrotta(t, false)
		p.a.fsyncCartella = func(int) error { return errFinto }
		if e, err := p.chiedi(t, Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente}); !errors.Is(err, errFinto) || e != "" {
			t.Errorf("%q %v", e, err)
		}
		acc, _ := p.a.accensione()
		if già, err := GiàTentata(filepath.Join(p.a.cartellaStato, NomeRipresa), idInterrotta, acc); err != nil || !già {
			t.Errorf("tentativo non segnato: %v %v", già, err)
		}
	})
	t.Run("nessuna potatura prima di un rifiuto", func(t *testing.T) {
		p := interrotta(t, false)
		for i := range 4 {
			if err := os.MkdirAll(filepath.Join(p.a.radice, "releases", fmt.Sprintf("0.%d.0", i+1), "bin"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := aggiorna.AggiornaMassimo(p.a.fileStato, "1.0.0"); err != nil {
			t.Fatal(err)
		}
		scriviFile(t, filepath.Join(p.a.cartellaDati, NomeDatabase+".dopo-"+idInterrotta+"-x"), "x")
		prima := foto(t, p.a.radice)
		if _, err := p.chiedi(t, ripresaDi(idInterrotta)); err == nil || !uguali(prima, foto(t, p.a.radice)) {
			t.Errorf("%v", err)
		}
	})
}
