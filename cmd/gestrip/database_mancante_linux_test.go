//go:build linux

package main

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Il database che manca in una cartella dove il negozio ha già lavorato (slice 290, D-293, voce 93).

const fraseMancante = "Il database, cioè l&#39;archivio di clienti e riparazioni, non è al suo posto."

func mancaIlDatabase(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("il database è nato: %v", err)
	}
}

// Un negozio che ha lavorato, con e senza foto: la pagina, nessun database nuovo, niente toccato, lucchetto di serve libero. Nessuna
// riga dice di togliere qualcosa. Rimesso il database la pagina si chiude e GestRip parte.
func TestDatabaseMancantePagina(t *testing.T) {
	for nome, prepara := range map[string]func(t *testing.T, dir string){
		"senza foto":               func(*testing.T, string) {},
		"con la cartella media":    func(t *testing.T, dir string) { must(t, os.Mkdir(filepath.Join(dir, "media"), 0o700)) },
		"con i resti di un import": func(t *testing.T, dir string) { must(t, os.Mkdir(filepath.Join(dir, ".gestrip-import-1"), 0o700)) },
	} {
		t.Run(nome, func(t *testing.T) {
			dir := t.TempDir()
			p, stato := filepath.Join(dir, "gestrip.db"), filepath.Join(t.TempDir(), "stato.json")
			o := opzioniServe{DB: p, SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: stato}
			if err := avviaServe(t, o); err != nil { // il primo avvio vero, che lascia il segno
				t.Fatal(err)
			}
			prepara(t, dir)
			must(t, os.Rename(p, filepath.Join(dir, "altrove")))
			b := blocca(t, opzioniServe{DB: p, fileStatoScambio: stato})
			b.guarda(t)
			b.guarda(t)
			codice, corpo := richiesta(t, "GET", b.interna+"/")
			if codice != http.StatusServiceUnavailable || !strings.Contains(corpo, fraseMancante) || strings.Contains(corpo, dir) {
				t.Errorf("%d\n%s", codice, corpo)
			}
			if codice, corpo := richiesta(t, "GET", b.pubblica+"/r/TOKEN"); codice != 503 || !strings.Contains(corpo, "in manutenzione") {
				t.Errorf("clienti: %d %q", codice, corpo)
			}
			mancaIlDatabase(t, p)
			l, err := giornale.EscludiServe(dir)
			if err != nil {
				t.Fatalf("la pagina tiene il lucchetto di serve: %v", err)
			}
			must(t, l.Rilascia())
			must(t, os.Rename(filepath.Join(dir, "altrove"), p))
			b.siAccorge(t)
			s := b.avvisi.String()
			if righeCon(s, "il database manca") != 1 || !strings.Contains(s, "nemmeno le foto") || strings.Contains(s, "togli") ||
				strings.Contains(s, "import interrotto") != (nome == "con i resti di un import") {
				t.Errorf("registro:\n%s", s)
			}
			if err := avviaServe(t, o); err != nil {
				t.Errorf("con il database rimesso: %v", err)
			}
		})
	}
}

// Mentre l'aiutante aspetta questa versione si esce con un errore, che lui conta; se non aspetta, la pagina.
func TestDatabaseMancanteSottoLAiutante(t *testing.T) {
	for _, lavora := range []bool{true, false} {
		p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
		must(t, os.RemoveAll(p.db))
		must(t, os.WriteFile(filepath.Join(p.dati, backup.LucchettoBackup), nil, 0o600))
		l, err := giornale.Prendi(p.dati)
		must(t, err)
		la, err := giornale.PrendiAggiornamento(p.dati)
		must(t, err)
		t.Cleanup(func() { must(t, errors.Join(la.Rilascia(), l.Rilascia())) })
		conAiutante(t, risponde(lavora, nil))
		o := opzioniServe{DB: p.db, versione: "1.5.0", fileStatoScambio: p.stato, ripresa: p.l}
		if lavora {
			if _, err := esceSenzaPagina(t, o); !errors.Is(err, backup.ErrMancante) {
				t.Errorf("%v", err)
			}
		} else if _, corpo := richiesta(t, "GET", blocca(t, o).interna+"/"); !strings.Contains(corpo, fraseMancante) {
			t.Errorf("senza la frase:\n%s", corpo)
		}
		mancaIlDatabase(t, p.db)
	}
}

// Il database sparisce dopo i controlli e prima dell'apertura: serve esce senza crearlo, e l'avvio dopo mostra la pagina. Alla prima
// installazione invece lo crea.
func TestDatabaseSparitoPrimaDiAprire(t *testing.T) {
	p := filepath.Join(t.TempDir(), "gestrip.db")
	o := opzioniServe{DB: p, SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: filepath.Join(t.TempDir(), "stato.json")}
	if err := avviaServe(t, o); err != nil {
		t.Fatal(err)
	}
	o.primaDiAprire = func() { must(t, os.Remove(p)) }
	if err := avviaServe(t, o); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v", err)
	}
	mancaIlDatabase(t, p)
	blocca(t, opzioniServe{DB: p, fileStatoScambio: o.fileStatoScambio})
}

// La cartella dei dati si attraversa ma non si elenca: il segno si vede lo stesso, e vince.
func TestDatabaseMancanteCartellaNonElencabile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root elenca tutto")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "gestrip.db")
	stato := filepath.Join(t.TempDir(), "stato.json")
	must(t, avviaServe(t, opzioniServe{DB: p, SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: stato}))
	must(t, errors.Join(os.Remove(p), os.Chmod(dir, 0o300)))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	blocca(t, opzioniServe{DB: p, fileStatoScambio: stato})
}

// Nel programma solo serve può creare il database del negozio: ogni altro comando usa db.ApriEsistente.
func TestSoloServeCreaIlDatabase(t *testing.T) {
	file, err := filepath.Glob("*.go")
	must(t, err)
	var dove []string
	for _, f := range file {
		b, err := os.ReadFile(f)
		must(t, err)
		for range strings.Count(string(b), "db.Apri"+"\n") + strings.Count(string(b), "db.Apri"+"(") {
			if !strings.HasSuffix(f, "_test.go") {
				dove = append(dove, f)
			}
		}
	}
	if len(dove) != 1 || dove[0] != "main.go" {
		t.Errorf("db.Apri in %v", dove)
	}
}
