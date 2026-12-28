package scambio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// La cancellazione della richiesta resa durevole (slice 250, D-247): dopo un blackout una richiesta già presa non deve
// ricomparire, perché la unit path rilancerebbe l'aiutante con il giornale «interrotta».

const fsyncRichiesta = "fsync richiesta"

// fsyncDellaRichiesta mette fra le chiamate ogni fsync del descrittore della cartella della richiesta (riconosciuto da
// dispositivo e inode), controlla che in quel momento la richiesta non ci sia più e poi dà errore (nil: l'fsync vero).
// Gli altri fsync restano veri e fuori dal registro.
func (p *prova) fsyncDellaRichiesta(t *testing.T, errore error) {
	t.Helper()
	var cartella unix.Stat_t
	if err := unix.Stat(p.a.cartellaRichiesta, &cartella); err != nil {
		t.Fatal(err)
	}
	p.a.fsyncCartella = func(fd int) error {
		var st unix.Stat_t
		if err := unix.Fstat(fd, &st); err != nil {
			t.Errorf("fsync di un descrittore non valido: %v", err)
		}
		if st.Dev != cartella.Dev || st.Ino != cartella.Ino {
			return fsyncDescrittore(fd)
		}
		p.chiamate = append(p.chiamate, fsyncRichiesta)
		if _, err := os.Lstat(p.fileRichiesta()); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("fsync con la richiesta ancora nella cartella: %v", err)
		}
		if errore != nil {
			return errore
		}
		return fsyncDescrittore(fd)
	}
}

// fsyncChiesti conta gli fsync della cartella della richiesta.
func (p *prova) fsyncChiesti() int {
	n := 0
	for _, c := range p.chiamate {
		if c == fsyncRichiesta {
			n++
		}
	}
	return n
}

// senzaEsito: nessun esito e nessun passo del giro (nemmeno la verifica), l'fsync chiesto quante volte dette.
func (p *prova) senzaEsito(t *testing.T, esito string, err error, fsync int) {
	t.Helper()
	if esito != "" || err == nil || len(p.chiamate) != fsync || p.fsyncChiesti() != fsync {
		t.Fatalf("atteso nessun esito con errore e %d fsync, avuto %q %v %v", fsync, esito, err, p.chiamate)
	}
	if _, presente := p.stato(t); presente {
		t.Fatal("stato scritto")
	}
}

// Ordine: tolta la richiesta, un solo fsync della sua cartella, poi il resto del giro.
func TestRichiestaDurevolePrimaDelGiro(t *testing.T) {
	t.Run("aggiornamento", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.fsyncDellaRichiesta(t, nil)
		if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("%q %v", esito, err)
		}
		if p.fsyncChiesti() != 1 || !slices.Equal(p.chiamate[:3], []string{fsyncRichiesta, "verifica", "copia"}) {
			t.Fatalf("chiamate %v", p.chiamate)
		}
	})
	t.Run("torna-indietro", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		p.fsyncDellaRichiesta(t, nil)
		if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRitornato || err != nil {
			t.Fatalf("%q %v", esito, err)
		}
		if p.fsyncChiesti() != 1 ||
			!slices.Equal(p.chiamate[:3], []string{fsyncRichiesta, "versione " + CapacitaTornaIndietro, "ferma"}) {
			t.Fatalf("chiamate %v", p.chiamate)
		}
	})
}

// Solo l'fsync non riesce: «fallito» con il motivo, un solo tentativo, niente altro toccato.
func TestRichiestaNonDurevole(t *testing.T) {
	const motivo = "la cancellazione non è resa durevole"
	t.Run("aggiornamento", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.fsyncDellaRichiesta(t, errFinto)
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, motivo)
		if !strings.Contains(err.Error(), errFinto.Error()) {
			t.Fatalf("errore senza la causa: %v", err)
		}
		p.chiamateUguali(t, fsyncRichiesta, "esito")
		p.richiestaTolta(t)
		p.databaseIntatto(t)
		if p.corrente(t) != "1.0.0" || !slices.Equal(p.versioniInstallate(t), []string{"1.0.0"}) {
			t.Fatalf("current %s, releases %v", p.corrente(t), p.versioniInstallate(t))
		}
	})
	// Il riferimento controllato resta nell'esito: gestrip torna-indietro dice «si può riprovare», e deve essere vero.
	t.Run("torna-indietro", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		vera := p.a.fsyncCartella
		p.fsyncDellaRichiesta(t, errFinto)
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, motivo)
		p.chiamateUguali(t, fsyncRichiesta, "esito")
		p.richiestaTolta(t)
		p.databaseIntatto(t)
		if _, err := os.Lstat(filepath.Join(p.a.cartellaDati, CartellaMessiDaParte)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("messi-da-parte creata: %v", err)
		}
		if p.corrente(t) != "1.3.0" || !slices.Equal(p.versioniInstallate(t), []string{"1.0.0", "1.3.0"}) {
			t.Fatalf("current %s, releases %v", p.corrente(t), p.versioniInstallate(t))
		}
		if s, _ := p.stato(t); s.UltimoScambio.Riferimento != idRiferimento || s.UltimoScambio.DatiNuovi != "" {
			t.Fatalf("esito %+v", s.UltimoScambio)
		}
		p.a.fsyncCartella = vera
		p.idNuovo(t)
		p.richiediTorna(t, "1.0.0", idRiferimento)
		if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRitornato || err != nil {
			t.Fatalf("riprova: %q %v", esito, err)
		}
	})
	// Un riferimento che non è l'ultimo aggiornamento: «fallito» lo stesso, ma il riferimento non controllato non va
	// nell'esito.
	t.Run("torna-indietro con un altro riferimento", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		p.richiediTorna(t, "1.0.0", strings.Repeat("a", 32))
		p.fsyncDellaRichiesta(t, errFinto)
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, motivo)
		p.chiamateUguali(t, fsyncRichiesta, "esito")
		if s, _ := p.stato(t); s.UltimoScambio.Riferimento != "" ||
			strings.Contains(s.UltimoScambio.Messaggio, "non è l'ultimo registrato") {
			t.Fatalf("esito %+v", s.UltimoScambio)
		}
	})
	// Dopo «rientrato» o «rientro-in-corso» con lo stesso riferimento lo stato non si riscrive mai (slice 214b, D-225).
	for _, prima := range []string{aggiorna.EsitoRientrato, aggiorna.EsitoRientroInCorso} {
		t.Run("torna-indietro dopo "+prima, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: prima, Id: strings.Repeat("1", 32),
				Da: "1.3.0", A: "1.0.0", Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC), Riferimento: idRiferimento,
				DatiNuovi: "/var/lib/gestrip/messi-da-parte/x"}); err != nil {
				t.Fatal(err)
			}
			s0, _ := p.stato(t)
			p.fsyncDellaRichiesta(t, errFinto)
			esito, err := p.a.esegui(context.Background())
			if esito != "" || err == nil || !strings.Contains(err.Error(), motivo) || !strings.Contains(err.Error(), prima) ||
				!errors.Is(err, errFinto) {
				t.Fatalf("%q %v", esito, err)
			}
			p.chiamateUguali(t, fsyncRichiesta)
			if s, _ := p.stato(t); s != s0 {
				t.Fatalf("stato riscritto: %+v", s)
			}
		})
	}
}

// Con un altro errore vince quello, come prima della slice 250: nessun esito, anche se pure l'fsync non riesce.
func TestRichiestaNonDurevoleConAltriErrori(t *testing.T) {
	t.Run("non si decodifica", func(t *testing.T) {
		p := nuovaProva(t)
		p.scriviRichiesta(t, []byte(`{"formato":1}`))
		p.fsyncDellaRichiesta(t, errFinto)
		esito, err := p.a.esegui(context.Background())
		p.senzaEsito(t, esito, err, 1)
		if !errors.Is(err, ErrRichiestaIlleggibile) || !errors.Is(err, errFinto) {
			t.Fatalf("attesa illeggibile con l'errore dell'fsync, avuto %v", err)
		}
		p.richiestaTolta(t)
	})
	t.Run("illeggibile", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		if err := os.Chmod(p.fileRichiesta(), 0o666); err != nil {
			t.Fatal(err)
		}
		p.fsyncDellaRichiesta(t, errFinto)
		esito, err := p.a.esegui(context.Background())
		p.senzaEsito(t, esito, err, 1)
		if !errors.Is(err, ErrRichiestaIlleggibile) || !errors.Is(err, errFinto) {
			t.Fatalf("attesa illeggibile con l'errore dell'fsync, avuto %v", err)
		}
		p.richiestaTolta(t)
	})
	t.Run("cartella che non va bene", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.utente.Gid = 0
		p.fsyncDellaRichiesta(t, errFinto)
		esito, err := p.a.esegui(context.Background())
		p.senzaEsito(t, esito, err, 1)
		if !strings.Contains(err.Error(), "gruppo root") {
			t.Fatalf("errore %v", err)
		}
		p.richiestaTolta(t)
	})
	// La richiesta non si toglie: niente è cambiato nella cartella, l'fsync non si chiede.
	t.Run("unlinkat non riesce", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		if err := os.Chmod(p.a.cartellaRichiesta, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p.a.cartellaRichiesta, 0o755) }) // per togliere la cartella temporanea
		p.fsyncDellaRichiesta(t, errFinto)
		esito, err := p.a.esegui(context.Background())
		p.senzaEsito(t, esito, err, 0)
		if !errors.Is(err, unix.EACCES) || !strings.Contains(err.Error(), "non riesco a togliere") {
			t.Fatalf("errore %v", err)
		}
	})
}

// Due guasti insieme: «fallito» con il motivo dell'altro (pulizia delle temporanee o current), e nell'errore anche l'fsync.
func TestRichiestaNonDurevoleConUnAltroGuasto(t *testing.T) {
	for _, c := range []struct {
		nome, motivo string
		rompi        func(*testing.T, *prova)
	}{
		{"pulizia", "pulizia delle temporanee non riuscita", func(t *testing.T, p *prova) {
			tmp := filepath.Join(p.a.radice, ".current.tmp-0123456789abcdef", "dentro") // una cartella piena non si toglie
			if err := os.MkdirAll(tmp, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"current", "current non leggibile", func(t *testing.T, p *prova) {
			cur := filepath.Join(p.a.radice, "current")
			if err := errors.Join(os.Remove(cur), os.Symlink("altrove/1.0.0", cur)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			c.rompi(t, p)
			p.fsyncDellaRichiesta(t, errFinto)
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, c.motivo)
			if !strings.Contains(err.Error(), errFinto.Error()) {
				t.Fatalf("errore senza l'fsync: %v", err)
			}
			p.chiamateUguali(t, fsyncRichiesta, "esito")
			p.richiestaTolta(t)
		})
	}
}

// La richiesta sparisce dopo l'apertura (unlinkat dà ENOENT): chi l'ha tolta può non averlo reso durevole, l'fsync si
// fa lo stesso e il suo errore conta lo stesso.
func TestRichiestaSparitaDopoLApertura(t *testing.T) {
	for _, errore := range []error{nil, errFinto} {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		sparita := false
		p.a.fstat = func(fd int, st *unix.Stat_t) error {
			err := unix.Fstat(fd, st)
			if st.Mode&unix.S_IFMT == unix.S_IFREG && !sparita { // il primo file normale è la richiesta
				sparita = true
				if err := os.Remove(p.fileRichiesta()); err != nil {
					t.Errorf("richiesta non tolta dal test: %v", err)
				}
			}
			return err
		}
		p.fsyncDellaRichiesta(t, errore)
		esito, err := p.a.esegui(context.Background())
		if errore != nil {
			p.fallitoCon(t, esito, err, "la cancellazione non è resa durevole")
			p.chiamateUguali(t, fsyncRichiesta, "esito")
			continue
		}
		if esito != aggiorna.EsitoRiuscito || err != nil || p.fsyncChiesti() != 1 || p.chiamate[0] != fsyncRichiesta {
			t.Fatalf("%q %v %v", esito, err, p.chiamate)
		}
	}
}

// La richiesta scartata senza leggerla (lucchetto che non si apre): stesso fsync; se non riesce si unisce all'errore
// del lucchetto, senza esito.
func TestRichiestaScartataDurevole(t *testing.T) {
	for _, errore := range []error{nil, errFinto} {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.cartellaStato = filepath.Join(p.a.cartellaStato, "manca")
		p.fsyncDellaRichiesta(t, errore)
		esito, err := p.a.esegui(context.Background())
		p.senzaEsito(t, esito, err, 1)
		if !errors.Is(err, os.ErrNotExist) || errors.Is(err, errFinto) != (errore != nil) {
			t.Fatalf("errore %v", err)
		}
		p.richiestaTolta(t)
	}
}
