package scambio

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// I controlli di root sui file del ritorno (slice 212, D-222) uno per uno: cartella dei dati, database e vicini prima
// della fermata, copia di prima e suoi vicini, fsync e rinomine senza sovrascrivere.

// percorsoDi dà il percorso di un descrittore aperto (anche O_PATH), da /proc.
func percorsoDi(t *testing.T, fd int) string {
	t.Helper()
	p, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// proprietarioDiverso fa dire a fstat che il file o la cartella percorso è di un altro utente (i test non possono
// fare chown).
func (p *prova) proprietarioDiverso(t *testing.T, percorso string) {
	p.a.fstat = func(fd int, st *statoFile) error {
		if err := unix.Fstat(fd, st); err != nil {
			return err
		}
		if percorsoDi(t, fd) == percorso {
			st.Uid++
		}
		return nil
	}
}

// Rifiuti prima della fermata: la cartella dei dati o il database non vanno, il servizio non si tocca.
func TestControlliPrimaDellaFermata(t *testing.T) {
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *prova)
		atteso  string
	}{
		{"cartella dei dati scrivibile dal gruppo", func(t *testing.T, p *prova) {
			if err := os.Chmod(p.a.cartellaDati, 0o770); err != nil {
				t.Fatal(err)
			}
		}, "scrivibile da gruppo e altri"},
		{"cartella dei dati collegamento", func(t *testing.T, p *prova) {
			link := filepath.Join(t.TempDir(), "dati")
			if err := os.Symlink(p.a.cartellaDati, link); err != nil {
				t.Fatal(err)
			}
			p.a.cartellaDati = link
			p.a.spazioLibero = func(string) (uint64, error) { return 1 << 40, nil }
		}, "servizio non toccato"},
		{"cartella dei dati di un altro utente", func(t *testing.T, p *prova) {
			p.proprietarioDiverso(t, p.a.cartellaDati)
		}, "non è dell'utente del servizio"},
		{"database di un altro utente", func(t *testing.T, p *prova) {
			p.proprietarioDiverso(t, filepath.Join(p.a.cartellaDati, NomeDatabase))
		}, "non è un file normale dell'utente del servizio"},
		{"-wal che non è un file normale", func(t *testing.T, p *prova) {
			wal := filepath.Join(p.a.cartellaDati, NomeDatabase+"-wal")
			if err := os.Remove(wal); err != nil {
				t.Fatal(err)
			}
			if err := unix.Mkfifo(wal, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "non è un file normale"},
		{"database assente", func(t *testing.T, p *prova) {
			if err := os.Remove(filepath.Join(p.a.cartellaDati, NomeDatabase)); err != nil {
				t.Fatal(err)
			}
		}, "il database non c'è"},
		{"spazio che basta per il database ma non per il -wal", func(t *testing.T, p *prova) {
			p.libero = uint64(len(contenutoNuovo)) + MargineSpazio
		}, "spazio libero insufficiente"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			c.prepara(t, p)
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, c.atteso)
			p.nessunServizio(t)
		})
	}
}

// Senza current non c'è il binario di prima per la copia del database: rifiuto prima della fermata.
func TestNessunaCorrenteNienteCopia(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	if err := os.Remove(filepath.Join(p.a.radice, aggiorna.NomeCorrente)); err != nil {
		t.Fatal(err)
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "nessuna versione corrente")
	p.nessunServizio(t)
}

// Copie di prima che non vanno: vuota, con un -journal o un -wal (file normali) accanto. «fallito-prima», la vecchia
// riavviata, il database mai toccato.
func TestCopiaDiPrimaNonValida(t *testing.T) {
	for _, caso := range []string{"vuota", "-journal accanto", "-wal accanto"} {
		t.Run(caso, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.copiaFatta = func(percorso string) error {
				contenuto := contenutoDiPrima
				if caso == "vuota" {
					contenuto = ""
				}
				if err := os.WriteFile(percorso, []byte(contenuto), 0o600); err != nil {
					return err
				}
				switch caso {
				case "-journal accanto":
					return os.WriteFile(percorso+"-journal", []byte("journal"), 0o600)
				case "-wal accanto":
					return os.WriteFile(percorso+"-wal", []byte("wal"), 0o600)
				}
				return nil
			}
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "copia del database")
			p.chiamateUguali(t, "verifica", "copia", "versione", "ferma", "copiadb", "togli", "esito", "avvia")
			p.databaseIntatto(t)
		})
	}
}

// contaFsync registra il percorso di ogni cartella su cui si fa l'fsync.
func (p *prova) contaFsync(t *testing.T) *[]string {
	var cartelle []string
	p.a.fsyncCartella = func(fd int) error {
		cartelle = append(cartelle, percorsoDi(t, fd))
		return fsyncDescrittore(fd)
	}
	return &cartelle
}

// Il ritorno riuscito rende durevoli tutte e due le cartelle: quella dei dati (database rimesso, dati della nuova da
// parte) e quella della copia (da cui la copia è uscita).
func TestRitornoFsyncDelleDueCartelle(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	cartelle := p.contaFsync(t)
	p.erroriUnaVolta["binario"] = errFinto
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRitornato, esito, err, "ritorno alla versione")
	copia := filepath.Join(p.a.cartellaDati, CartellaCopie, idDiProva)
	var dati, cop int
	for _, c := range *cartelle {
		switch c {
		case p.a.cartellaDati:
			dati++
		case copia:
			cop++
		}
	}
	if dati != 1 || cop != 1 {
		t.Fatalf("fsync: %v", *cartelle)
	}
}

// Rinomine disfatte dopo un guasto: anche il disfa si rende durevole con l'fsync della cartella dei dati.
func TestRitornoDisfaConFsync(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	cartelle := p.contaFsync(t)
	p.erroriUnaVolta["binario"] = errFinto
	vera, chiamata := p.a.rinominaIn, 0
	p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
		chiamata++
		if chiamata == 2 { // il -wal non si sposta: il database già spostato torna indietro
			return errFinto
		}
		return vera(dfdDa, da, dfdA, a)
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "ritorno non riuscito")
	p.databaseIntatto(t)
	// Il primo è quello della richiesta tolta (slice 250), prima di tutto il giro.
	if !slices.Equal(*cartelle, []string{p.a.cartellaRichiesta, p.a.cartellaDati}) {
		t.Fatalf("fsync dopo il disfa: %v", *cartelle)
	}
}

// Il nome dei dati da mettere da parte c'è già: la rinomina non lo sovrascrive (RENAME_NOREPLACE), niente ritorno,
// il file che c'era resta com'era.
func TestRitornoNonSovrascriveIDatiMessiDaParte(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	const cera = "dati messi da parte prima"
	if err := os.WriteFile(filepath.Join(p.a.cartellaDati, dopoAtteso), []byte(cera), 0o600); err != nil {
		t.Fatal(err)
	}
	p.erroriUnaVolta["binario"] = errFinto
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "ritorno non riuscito")
	if p.leggi(t, dopoAtteso) != cera || p.leggi(t, NomeDatabase) != contenutoNuovo || p.leggi(t, NomeDatabase+"-wal") != walNuovo ||
		p.corrente(t) != "1.3.0" {
		t.Fatalf("sovrascritto: %q %q", p.leggi(t, dopoAtteso), p.leggi(t, NomeDatabase))
	}
}

// «ritornato» che non si scrive: l'esito resta «ritorno-in-corso» (già scritto) e l'errore lo dice.
func TestRitornatoNonScritto(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.erroriUnaVolta["binario"] = errFinto
	vero := p.a.registra
	p.a.registra = func(file string, sc aggiorna.Scambio) error {
		if sc.Esito == aggiorna.EsitoRitornato {
			return errFinto
		}
		return vero(file, sc)
	}
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornoInCorso || err == nil {
		t.Fatalf("%q %v", esito, err)
	}
	if s, _ := p.stato(t); s.UltimoScambio.Esito != aggiorna.EsitoRitornoInCorso {
		t.Fatalf("%+v", s.UltimoScambio)
	}
}
