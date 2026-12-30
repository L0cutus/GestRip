package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/giornale"
)

// Slice 284 (D-286, voce 86): -db diventa assoluto e ripulito una volta sola, alla lettura degli argomenti. Prima la cartella (giornale,
// lucchetti, segreti) veniva dal percorso scritto e db.Apri lo ripuliva: potevano essere due cartelle diverse.

// comandiConDb sono i comandi che hanno -db, con gli argomenti che servono per arrivare a guardarlo.
var comandiConDb = map[string][]string{
	"serve": nil, "reset-link": nil, "primo-titolare": nil, "invito": nil,
	"chiave-backup": nil, "backup": {"-cartella", "/x"}, "verifica-backup": {"/x"}, "prova-backup": {"-remota"},
	"chiave-sftp": nil, "backup-remoto": {"-togli"}, "esporta-dettati": {"/x"}, "conferma-ripristino": nil,
	"giornale stato": nil, "giornale risolvi": nil,
}

// lancia fa girare il programma vero fino in fondo: quello che scrive e l'uscita.
func lancia(t *testing.T, argomenti ...string) (string, int) {
	t.Helper()
	ctx, ferma := context.WithTimeout(t.Context(), time.Minute)
	defer ferma()
	cmd := exec.CommandContext(ctx, os.Args[0], argomenti...)
	cmd.Env = append(os.Environ(), "GESTRIP_TEST_FIGLIO=1")
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	err := cmd.Run()
	if e := (*exec.ExitError)(nil); err != nil && !errors.As(err, &e) {
		t.Fatal(err)
	}
	return b.String(), cmd.ProcessState.ExitCode()
}

// servi avvia serve con quel -db e legge quello che scrive finché dice se parte o no; dir, se c'è, è la cartella corrente com'è in una shell entrata da un
// collegamento. A fine prova il figlio si ferma.
func servi(t *testing.T, dir, percorso string) string {
	t.Helper()
	_, righe := figlioCon(t, func(cmd *exec.Cmd) {
		if dir != "" {
			cmd.Dir, cmd.Env = dir, append(cmd.Env, "PWD="+dir)
		}
	}, nil, "serve", "-senza-volume-cifrato", "-senza-lavori-automatici", "-db", percorso, "-interna", "127.0.0.1:0", "-pubblica", "127.0.0.1:0",
		"-config", filepath.Join(t.TempDir(), "manca.conf"))
	var b strings.Builder
	scadenza := time.After(time.Minute) // largo: ci si ferma alla frase
	for {
		select {
		case r, ok := <-righe:
			b.WriteString(r + "\n")
			if !ok || strings.Contains(r, "in ascolto") || strings.Contains(r, "GestRip non parte") {
				return b.String()
			}
		case <-scadenza:
			t.Fatalf("serve non dice niente: %s", b.String())
		}
	}
}

func assente(t *testing.T, file string) {
	t.Helper()
	if _, err := os.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s c'è: %v", file, err)
	}
}

// Un -db vuoto o che è una cartella è un uso sbagliato in tutti i comandi, e chi lo scrive legge il motivo.
func TestDbVuotoOCartella(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	t.Cleanup(func() {
		if s := giornale.Leggi(p.dati).Stato; s != giornale.Interrotta {
			t.Errorf("giornale %v", s)
		}
	})
	for nome, altri := range comandiConDb {
		t.Run(nome, func(t *testing.T) {
			t.Parallel()
			for _, c := range []struct{ percorso, motivo string }{{"", "-db è vuoto"}, {p.dati, "-db è una cartella"}, {p.dati + "/", "-db è una cartella"}} {
				argomenti := append(append(strings.Fields(nome), "-db", c.percorso), altri...)
				if s, uscita := lancia(t, argomenti...); uscita != 2 || !strings.Contains(s, c.motivo) || strings.Contains(s, p.dati) {
					t.Errorf("%q: uscita %d, %s", c.percorso, uscita, s)
				}
			}
		})
	}
}

// Il resto passa com'è, assoluto e ripulito: che il file manchi o non si possa guardare lo dicono i controlli di ogni comando.
func TestPercorsoDelDatabase(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	t.Chdir(dir)
	must(t, os.WriteFile("gestrip.db", nil, 0o600))
	for scritto, voluto := range map[string]string{"gestrip.db": dir + "/gestrip.db", "./x/../gestrip.db/": dir + "/gestrip.db", "manca.db": dir + "/manca.db",
		"gestrip.db/sotto.db": dir + "/gestrip.db/sotto.db", dbDiDefault: dbDiDefault, "/a//b/./c.db/.": "/a/b/c.db"} {
		if p, err := percorsoDelDatabase(scritto); err != nil || p != voluto {
			t.Errorf("%q: %q %v", scritto, p, err)
		}
	}
	via := filepath.Join(dir, "via")
	must(t, os.Mkdir(via, 0o700))
	t.Chdir(via)
	must(t, os.Remove(via))
	if p, err := percorsoDelDatabase("gestrip.db"); err == nil || !strings.Contains(err.Error(), "indica il percorso intero") {
		t.Errorf("cartella corrente tolta: %q %v", p, err)
	}
	if p, err := percorsoDelDatabase(dbDiDefault); err != nil || p != dbDiDefault {
		t.Errorf("un percorso intero non guarda la cartella corrente: %q %v", p, err)
	}
}

// «gestrip.db/.» è gestrip.db, con il suo giornale: serve si ferma anche se il database manca (prima ne creava uno vuoto), e giornale
// stato dice che è fermo.
func TestServeConUnPuntoInFondoEDatabaseAssente(t *testing.T) {
	for _, fine := range []string{"/.", "/", "/x/.."} {
		t.Run(fine, func(t *testing.T) {
			t.Parallel()
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
			must(t, os.Remove(p.db))
			s := servi(t, "", p.db+fine)
			if strings.Contains(s, "in ascolto") || !strings.Contains(s, "GestRip non parte") {
				t.Errorf("%q: %s", fine, s)
			}
			assente(t, p.db)
			if s, uscita := lancia(t, "giornale", "stato", "-db", p.db+fine); uscita != 0 || !strings.Contains(s, "interrotta") {
				t.Errorf("giornale stato %q: uscita %d, %s", fine, uscita, s)
			}
		})
	}
}

// Un -db relativo con «..» da una cartella raggiunta con un collegamento: conta la cartella vera, quella che mostra ls, per il giornale e
// per il database.
func TestServeRelativoDaUnCollegamento(t *testing.T) {
	for _, fermo := range []string{"vera", "scritta"} { // dove sta il giornale fermo
		t.Run(fermo, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			vera, scritta, link := filepath.Join(base, "altrove", "dati"), filepath.Join(base, "dati"), filepath.Join(base, "link")
			must(t, errors.Join(os.MkdirAll(vera, 0o700), os.MkdirAll(filepath.Join(base, "altrove", "qui"), 0o700), os.Mkdir(scritta, 0o700),
				os.Symlink(filepath.Join(base, "altrove", "qui"), link)))
			mettiGiornale(t, map[string]string{"vera": vera, "scritta": scritta}[fermo], interrottaAlPasso2)
			s := servi(t, link, "../dati/gestrip.db")
			assente(t, filepath.Join(scritta, "gestrip.db")) // mai toccata
			if fermo == "vera" {
				assente(t, filepath.Join(vera, "gestrip.db"))
				if strings.Contains(s, "in ascolto") || !strings.Contains(s, "GestRip non parte") {
					t.Errorf("giornale fermo in %s: %s", fermo, s)
				}
				return
			}
			if _, err := os.Lstat(filepath.Join(vera, "gestrip.db")); err != nil || !strings.Contains(s, "in ascolto") {
				t.Errorf("giornale fermo in %s: %v, %s", fermo, err, s)
			}
		})
	}
}

// restore e import con un relativo scelgono la stessa cartella di serve: se no serve, lanciato dallo stesso posto, troverebbe vuota la sua e
// ci creerebbe un database nuovo.
func TestRestoreEImportRelativiDaUnCollegamento(t *testing.T) {
	base := t.TempDir()
	qui, link := filepath.Join(base, "altrove", "qui"), filepath.Join(base, "link")
	must(t, errors.Join(os.MkdirAll(qui, 0o700), os.Symlink(qui, link)))
	chiave := filepath.Join(base, "chiave")
	must(t, os.WriteFile(chiave, []byte("non è una chiave"), 0o600))
	t.Chdir(link)
	t.Setenv("PWD", link)
	voluta := filepath.Join(base, "altrove", "dati")
	err := ripristina(t.Context(), opzioniRipristino{Archivio: "x", Chiave: chiave, Cartella: "../dati"}, io.Discard, strings.NewReader(""), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "la cartella dei dati "+voluta+" non è stata creata") {
		t.Errorf("restore: %v", err)
	}
	o := opzioniImport{SenzaVolumeCifrato: true}
	o.Destinazione, o.Sorgente, o.Report = "../dati/gestrip.db", "../s.db", "../r.json"
	must(t, assolutiDiImport(&o.Opzioni))
	if o.Destinazione != filepath.Join(voluta, "gestrip.db") || o.Sorgente != filepath.Join(base, "altrove", "s.db") || o.Report != filepath.Join(base, "altrove", "r.json") || o.Media != "" {
		t.Errorf("import: %+v", o.Opzioni)
	}
	must(t, os.Mkdir(voluta, 0o700))
	o = opzioniImport{radiceSistema: t.TempDir()} // il comando intero, fino al controllo del volume, che dice la cartella
	o.Destinazione = "../dati/gestrip.db"
	if _, err := importa(t.Context(), o, io.Discard); err == nil || !strings.Contains(err.Error(), voluta) {
		t.Errorf("import: %v", err)
	}
}
