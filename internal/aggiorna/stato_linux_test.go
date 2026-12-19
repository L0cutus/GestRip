package aggiorna

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const idDiProva = "0123456789abcdef0123456789abcdef"

const statoBuono = `{"formato":1,"massimo":"1.3.0","ultimo_scambio":{"esito":"riuscito","id":"0123456789abcdef0123456789abcdef","da":"1.2.0","a":"1.3.0","quando":"2026-12-18T02:00:00Z","messaggio":""}}`

func fileStato(t *testing.T, contenuto string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "stato.json")
	if err := os.WriteFile(p, []byte(contenuto), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStatoBuonoEAssente(t *testing.T) {
	s, presente, err := LeggiStato(fileStato(t, statoBuono))
	if err != nil || !presente {
		t.Fatal(presente, err)
	}
	quando := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	if s.Massimo != "1.3.0" || s.UltimoScambio.Esito != EsitoRiuscito || s.UltimoScambio.Id != idDiProva || s.UltimoScambio.Da != "1.2.0" ||
		s.UltimoScambio.A != "1.3.0" || !s.UltimoScambio.Quando.Equal(quando) {
		t.Fatalf("%+v", s)
	}
	s, presente, err = LeggiStato(filepath.Join(t.TempDir(), "stato.json"))
	if err != nil || presente || s.Massimo != "" || s.UltimoScambio.Esito != "" {
		t.Fatal(s, presente, err)
	}
}

func TestStatoIlleggibile(t *testing.T) {
	casi := map[string]string{
		"vuoto":                 "",
		"solo spazi":            "  \n",
		"null":                  "null",
		"array":                 "[]",
		"oggetto vuoto":         "{}",
		"troncato":              statoBuono[:40],
		"dati dopo":             statoBuono + "{}",
		"testo dopo":            statoBuono + " x",
		"campo sconosciuto":     strings.Replace(statoBuono, `"formato":1,`, `"formato":1,"altro":2,`, 1),
		"campo ripetuto":        strings.Replace(statoBuono, `"formato":1,`, `"formato":1,"formato":1,`, 1),
		"maiuscole diverse":     strings.Replace(statoBuono, `"massimo"`, `"Massimo"`, 1),
		"formato 2":             strings.Replace(statoBuono, `"formato":1`, `"formato":2`, 1),
		"formato null":          strings.Replace(statoBuono, `"formato":1`, `"formato":null`, 1),
		"massimo null":          strings.Replace(statoBuono, `"massimo":"1.3.0"`, `"massimo":null`, 1),
		"massimo mancante":      strings.Replace(statoBuono, `"massimo":"1.3.0",`, ``, 1),
		"massimo non valido":    strings.Replace(statoBuono, `"massimo":"1.3.0"`, `"massimo":"v1.3"`, 1),
		"scambio null":          `{"formato":1,"massimo":"1.3.0","ultimo_scambio":null}`,
		"scambio mancante":      `{"formato":1,"massimo":"1.3.0"}`,
		"scambio senza campo":   strings.Replace(statoBuono, `,"messaggio":""`, ``, 1),
		"esito sconosciuto":     strings.Replace(statoBuono, `"riuscito"`, `"forse"`, 1),
		"data non valida":       strings.Replace(statoBuono, `2026-12-18T02:00:00Z`, `ieri`, 1),
		"da non valida":         strings.Replace(statoBuono, `"da":"1.2.0"`, `"da":"x"`, 1),
		"nessuno con dati":      strings.Replace(statoBuono, `"riuscito"`, `""`, 1),
		"UTF-8 non valido":      strings.Replace(statoBuono, `"messaggio":""`, "\"messaggio\":\"\xff\"", 1),
		"troppo grande":         statoBuono + strings.Repeat(" ", DimensioneMassimaStato),
		"nessuno solo con id":   `{"formato":1,"massimo":"","ultimo_scambio":{"esito":"","id":"0123456789abcdef0123456789abcdef","da":"","a":"","quando":"","messaggio":""}}`,
		"id mancante":           strings.Replace(statoBuono, `"id":"0123456789abcdef0123456789abcdef",`, ``, 1),
		"id null":               strings.Replace(statoBuono, `"id":"0123456789abcdef0123456789abcdef"`, `"id":null`, 1),
		"id vuoto con esito":    strings.Replace(statoBuono, `"id":"0123456789abcdef0123456789abcdef"`, `"id":""`, 1),
		"id maiuscolo":          strings.Replace(statoBuono, `"id":"0123456789abcdef0123456789abcdef"`, `"id":"0123456789ABCDEF0123456789abcdef"`, 1),
		"id corto":              strings.Replace(statoBuono, `"id":"0123456789abcdef0123456789abcdef"`, `"id":"0123456789abcdef0123456789abcde"`, 1),
		"a scambiata con nulla": strings.Replace(statoBuono, `"a":"1.3.0"`, `"a":""`, 1),
	}
	for nome, c := range casi {
		t.Run(nome, func(t *testing.T) {
			_, _, err := LeggiStato(fileStato(t, c))
			if !errors.Is(err, ErrStatoIlleggibile) {
				t.Fatalf("atteso illeggibile, avuto %v", err)
			}
		})
	}
	dir := t.TempDir()
	cartella := filepath.Join(dir, "cartella")
	_ = os.Mkdir(cartella, 0o755)
	link := filepath.Join(dir, "link")
	_ = os.Symlink(fileStato(t, statoBuono), link)
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{cartella, link, fifo} {
		t.Run(filepath.Base(p), func(t *testing.T) {
			fatto := make(chan error, 1)
			go func() { _, _, err := LeggiStato(p); fatto <- err }()
			select {
			case err := <-fatto:
				if !errors.Is(err, ErrStatoIlleggibile) {
					t.Fatalf("atteso illeggibile, avuto %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("LeggiStato si è bloccata")
			}
		})
	}
}

func TestScriviStatoInterno(t *testing.T) {
	vecchia := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(vecchia) })
	var eventi []string
	conAggancio(t, &sincronizza, func(f *os.File) error {
		eventi = append(eventi, "sync "+f.Name())
		return f.Sync()
	})
	conAggancio(t, &rinominaStato, func(da, a string) error {
		eventi = append(eventi, "rinomina "+a)
		return os.Rename(da, a)
	})
	dir := t.TempDir()
	p := filepath.Join(dir, "stato.json")
	s := Stato{Massimo: "1.3.0-beta.2", UltimoScambio: Scambio{Esito: EsitoFallito, Id: idDiProva, Da: "1.2.0", A: "1.3.0-beta.2",
		Quando: time.Date(2026, 12, 18, 3, 4, 5, 0, time.FixedZone("x", 3600)), Messaggio: "non risponde"}}
	if err := scriviStato(p, s); err != nil {
		t.Fatal(err)
	}
	letto, presente, err := LeggiStato(p)
	if err != nil || !presente || letto.Massimo != s.Massimo || letto.UltimoScambio.Messaggio != "non risponde" || letto.UltimoScambio.Id != idDiProva ||
		!letto.UltimoScambio.Quando.Equal(s.UltimoScambio.Quando) {
		t.Fatal(letto, err)
	}
	voci, _ := os.ReadDir(dir)
	if len(voci) != 1 {
		t.Fatalf("temporanei rimasti: %v", voci)
	}
	if st, _ := os.Lstat(p); st.Mode() != 0o644 {
		t.Errorf("permessi dello stato %v, attesi 0644 anche con umask 077", st.Mode())
	}
	// Ordine: fsync del temporaneo, rinomina, fsync della cartella.
	if len(eventi) != 3 || !strings.HasPrefix(eventi[0], "sync "+filepath.Join(dir, ".stato-")) ||
		eventi[1] != "rinomina "+p || eventi[2] != "sync "+dir {
		t.Fatalf("ordine degli fsync: %v", eventi)
	}
	// Uno stato non valido non si scrive.
	if err := scriviStato(p, Stato{Massimo: "x"}); err == nil {
		t.Fatal("scritto un massimo non valido")
	}
	if err := scriviStato(p, Stato{Massimo: "1.3.0", UltimoScambio: Scambio{Esito: "boh"}}); err == nil {
		t.Fatal("scritto un esito sconosciuto")
	}
	if letto, _, _ := LeggiStato(p); letto.Massimo != "1.3.0-beta.2" {
		t.Fatal("lo stato di prima è cambiato")
	}
}

func TestAggiornaMassimo(t *testing.T) {
	p := filepath.Join(t.TempDir(), "stato.json")
	passi := []struct{ v, atteso string }{
		{"1.2.0", "1.2.0"},
		{"1.3.0-beta.1", "1.3.0-beta.1"},
		{"1.2.5", "1.3.0-beta.1"}, // più vecchia: non scende
		{"1.3.0-beta.1", "1.3.0-beta.1"},
		{"1.3.0", "1.3.0"},
		{"1.3.0-beta.9", "1.3.0"},
		{"1.10.0", "1.10.0"},
		{"1.9.0", "1.10.0"},
	}
	massimoPrima := ""
	for _, ps := range passi {
		prima, _ := os.Lstat(p)
		if err := AggiornaMassimo(p, ps.v); err != nil {
			t.Fatal(ps.v, err)
		}
		// Con una versione uguale o più vecchia il file non si riscrive (la scrittura fa sempre un file nuovo).
		if dopo, _ := os.Lstat(p); prima != nil && (ps.atteso == massimoPrima) != os.SameFile(prima, dopo) {
			t.Fatalf("dopo %s: riscrittura sbagliata (stesso file: %v)", ps.v, os.SameFile(prima, dopo))
		}
		massimoPrima = ps.atteso
		s, _, err := LeggiStato(p)
		if err != nil || s.Massimo != ps.atteso {
			t.Fatalf("dopo %s: massimo %q (%v), atteso %s", ps.v, s.Massimo, err, ps.atteso)
		}
	}
	// L'esito dell'ultimo scambio resta.
	s, _, _ := LeggiStato(p)
	s.UltimoScambio = Scambio{Esito: EsitoRiuscito, Id: idDiProva, Da: "1.3.0", A: "1.10.0", Quando: time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)}
	if err := scriviStato(p, s); err != nil {
		t.Fatal(err)
	}
	if err := AggiornaMassimo(p, "2.0.0"); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := LeggiStato(p); s.Massimo != "2.0.0" || s.UltimoScambio.A != "1.10.0" {
		t.Fatal(s)
	}
	if err := AggiornaMassimo(p, "sviluppo"); err == nil {
		t.Fatal("accettata una versione non valida")
	}
	// Stato illeggibile: errore e file non toccato.
	brutto := fileStato(t, `{"formato":1,"massimo":"9.0.0"}`)
	if err := AggiornaMassimo(brutto, "1.0.0"); !errors.Is(err, ErrStatoIlleggibile) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(brutto); string(b) != `{"formato":1,"massimo":"9.0.0"}` {
		t.Fatal("stato illeggibile riscritto")
	}
}
