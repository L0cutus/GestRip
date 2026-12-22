package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Voce 51 delle domande aperte (slice 223, D-230): un -db il cui ULTIMO elemento è un collegamento simbolico si
// rifiuta in tutti i comandi della console che prendono -db, prima del lucchetto del giornale: lucchetto, giornale e
// secrets/ si cercherebbero nella cartella del collegamento e non in quella vera. Un collegamento nelle cartelle sopra
// non si rifiuta; un -db che non c'è ancora resta come oggi.

// collegaIlDatabase mette in una cartella nuova un gestrip.db che è un collegamento simbolico al database vero p.
func collegaIlDatabase(t *testing.T, p string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "gestrip.db")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	return link
}

// rifiutoCollegamento lancia il comando con il -db collegamento e controlla il rifiuto: messaggio chiaro, la cartella
// del collegamento con solo il collegamento (niente lucchetto né giornale) e quella vera com'era.
func rifiutoCollegamento(t *testing.T, link, vero string, esegui func() error) {
	t.Helper()
	prima := fotografia(t, filepath.Dir(vero))
	err := esegui()
	if err == nil || !strings.Contains(err.Error(), "-db "+link+" è un collegamento simbolico: indica il file vero del database") {
		t.Fatalf("-db collegamento: %v", err)
	}
	voci, e := os.ReadDir(filepath.Dir(link))
	if e != nil || len(voci) != 1 {
		t.Errorf("nella cartella del collegamento: %v %v", voci, e)
	}
	if dopo := fotografia(t, filepath.Dir(vero)); dopo != prima {
		t.Errorf("cartella vera cambiata:\n%s\n%s", prima, dopo)
	}
}

func TestComandiConsoleRifiutanoIlDBCollegamento(t *testing.T) {
	ctx := context.Background()
	for _, x := range append(comandiConsole(), comandiConsoleRami()...) {
		t.Run(x.nome, func(t *testing.T) {
			p, fuori := x.prepara(t)
			link := collegaIlDatabase(t, p)
			rifiutoCollegamento(t, link, p, func() error { return x.esegui(ctx, link, fuori, io.Discard) })
		})
	}
	t.Run("verifica-backup", func(t *testing.T) {
		p := databaseConChiave(t)
		link := collegaIlDatabase(t, p)
		rifiutoCollegamento(t, link, p, func() error {
			return verificaBackup(ctx, opzioniVerificaBackup{DB: link, Archivio: filepath.Join(t.TempDir(), "x.tar.age")}, io.Discard)
		})
	})
	t.Run("conferma-ripristino", func(t *testing.T) {
		p := databaseVuoto(t)
		link := collegaIlDatabase(t, p)
		rifiutoCollegamento(t, link, p, func() error {
			return confermaRipristino(ctx, opzioniConfermaRipristino{DB: link}, io.Discard, strings.NewReader(""))
		})
	})
	for _, azione := range []string{"stato", "risolvi"} {
		t.Run("giornale "+azione, func(t *testing.T) {
			p := databaseVuoto(t)
			link := collegaIlDatabase(t, p)
			o := opzioniGiornale{Azione: azione, DB: link, Conferma: parolaRisolto}
			rifiutoCollegamento(t, link, p, func() error { return comandoGiornale(o, io.Discard, clock.NuovoFinto(time.Now())) })
		})
	}
}

// Un collegamento in una cartella sopra il database non si rifiuta: la guardia passa (lucchetto preso e lasciato) e il
// comando fa il suo lavoro.
func TestComandiConsoleCollegamentoSopraIlDB(t *testing.T) {
	ctx := context.Background()
	for _, x := range comandiConsole() {
		if !x.riesce {
			continue
		}
		t.Run(x.nome, func(t *testing.T) {
			p, fuori := x.prepara(t)
			sopra := filepath.Join(t.TempDir(), "dati")
			if err := os.Symlink(filepath.Dir(p), sopra); err != nil {
				t.Fatal(err)
			}
			if err := x.esegui(ctx, filepath.Join(sopra, filepath.Base(p)), fuori, io.Discard); err != nil {
				t.Fatalf("collegamento sopra il database: %v", err)
			}
		})
	}
	t.Run("giornale stato", func(t *testing.T) {
		p := databaseVuoto(t)
		sopra := filepath.Join(t.TempDir(), "dati")
		if err := os.Symlink(filepath.Dir(p), sopra); err != nil {
			t.Fatal(err)
		}
		o := opzioniGiornale{Azione: "stato", DB: filepath.Join(sopra, filepath.Base(p))}
		if err := comandoGiornale(o, io.Discard, clock.NuovoFinto(time.Now())); err != nil {
			t.Fatal(err)
		}
	})
}

// dbNonCollegamento: un -db che non c'è passa (i comandi che lo ammettono oggi restano come sono), un file vero passa,
// una cartella passa (la giudica il comando, come oggi), un collegamento (anche pendente) no.
func TestDBNonCollegamento(t *testing.T) {
	dir := t.TempDir()
	vero := filepath.Join(dir, "gestrip.db")
	if err := os.WriteFile(vero, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	pendente := filepath.Join(dir, "pendente.db")
	if err := os.Symlink(filepath.Join(dir, "manca"), pendente); err != nil {
		t.Fatal(err)
	}
	for p, rifiuto := range map[string]bool{filepath.Join(dir, "nuovo.db"): false, vero: false, pendente: true, t.TempDir(): false,
		collegaIlDatabase(t, vero): true} {
		err := dbNonCollegamento(p)
		if (err != nil) != rifiuto {
			t.Errorf("%s: %v", p, err)
		}
	}
}

// Slice 223, secondo giro: da root con un -db collegamento esce il rifiuto di root, prima di quello del collegamento,
// nella guardia comune, in conferma-ripristino e in giornale risolvi (giornale stato non rifiuta root: resta il rifiuto
// del collegamento).
func TestRootPrimaDelDBCollegamento(t *testing.T) {
	ctx := context.Background()
	// comeRoot fa sembrare root chi lancia, dopo aver preparato il database (la preparazione da root si rifiuterebbe).
	comeRoot := func(t *testing.T) {
		vecchio := uidEffettivo
		uidEffettivo = func() int { return 0 }
		t.Cleanup(func() { uidEffettivo = vecchio })
	}
	daRoot := func(t *testing.T, err error) {
		t.Helper()
		if !errors.Is(err, errRoot) || strings.Contains(err.Error(), "collegamento simbolico") {
			t.Fatalf("da root: %v", err)
		}
	}
	for _, x := range append(comandiConsole(), comandiConsoleRami()...) {
		t.Run(x.nome, func(t *testing.T) {
			p, fuori := x.prepara(t)
			link := collegaIlDatabase(t, p)
			comeRoot(t)
			daRoot(t, x.esegui(ctx, link, fuori, io.Discard))
		})
	}
	t.Run("conferma-ripristino", func(t *testing.T) {
		link := collegaIlDatabase(t, databaseVuoto(t))
		comeRoot(t)
		daRoot(t, confermaRipristino(ctx, opzioniConfermaRipristino{DB: link}, io.Discard, strings.NewReader("")))
	})
	t.Run("giornale risolvi", func(t *testing.T) {
		o := opzioniGiornale{Azione: "risolvi", DB: collegaIlDatabase(t, databaseVuoto(t)), Conferma: parolaRisolto}
		comeRoot(t)
		daRoot(t, comandoGiornale(o, io.Discard, clock.NuovoFinto(time.Now())))
	})
	t.Run("giornale stato", func(t *testing.T) {
		link := collegaIlDatabase(t, databaseVuoto(t))
		comeRoot(t)
		err := comandoGiornale(opzioniGiornale{Azione: "stato", DB: link}, io.Discard, clock.NuovoFinto(time.Now()))
		if err == nil || !strings.Contains(err.Error(), "collegamento simbolico") {
			t.Fatalf("%v", err)
		}
	})
}
