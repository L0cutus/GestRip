package scambio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const richiestaBuona = `{"formato":1,"id":"00112233445566778899aabbccddeeff","versione":"1.3.0","sorgente":"/var/lib/gestrip/scambio/pacchetto"}`

func TestDecodificaRichiesta(t *testing.T) {
	r, err := DecodificaRichiesta([]byte(richiestaBuona + "\n"))
	if err != nil || r != (Richiesta{Id: idDiProva, Versione: "1.3.0", Sorgente: "/var/lib/gestrip/scambio/pacchetto"}) {
		t.Fatalf("%+v %v", r, err)
	}
	b, err := CodificaRichiesta(r)
	if err != nil || string(b) != richiestaBuona+"\n" {
		t.Fatalf("%s %v", b, err)
	}
	if _, err := CodificaRichiesta(Richiesta{Id: "x", Versione: "1.3.0", Sorgente: "/a"}); err == nil {
		t.Fatal("codificata una richiesta non valida")
	}
	sost := func(da, a string) string { return strings.Replace(richiestaBuona, da, a, 1) }
	casi := map[string]string{
		"vuota":               "",
		"null":                "null",
		"array":               "[]",
		"oggetto vuoto":       "{}",
		"troncata":            richiestaBuona[:30],
		"dati dopo":           richiestaBuona + "{}",
		"testo dopo":          richiestaBuona + " x",
		"campo sconosciuto":   sost(`"formato":1,`, `"formato":1,"altro":2,`),
		"campo ripetuto":      sost(`"formato":1,`, `"formato":1,"formato":1,`),
		"maiuscole diverse":   sost(`"id"`, `"Id"`),
		"formato 2":           sost(`"formato":1`, `"formato":2`),
		"formato null":        sost(`"formato":1`, `"formato":null`),
		"id null":             sost(`"id":"00112233445566778899aabbccddeeff"`, `"id":null`),
		"id mancante":         sost(`"id":"00112233445566778899aabbccddeeff",`, ``),
		"id corto":            sost(`"id":"00112233445566778899aabbccddeeff"`, `"id":"0011"`),
		"id maiuscolo":        sost(`aabbccddeeff`, `AABBCCDDEEFF`),
		"versione mancante":   sost(`"versione":"1.3.0",`, ``),
		"versione non valida": sost(`"1.3.0"`, `"v1.3"`),
		"versione con zeri":   sost(`"1.3.0"`, `"1.03.0"`),
		"versione sviluppo":   sost(`"1.3.0"`, `"sviluppo"`),
		"sorgente null":       sost(`"/var/lib/gestrip/scambio/pacchetto"`, `null`),
		"sorgente relativa":   sost(`"/var/lib/gestrip/scambio/pacchetto"`, `"pacchetto"`),
		"sorgente non pulita": sost(`"/var/lib/gestrip/scambio/pacchetto"`, `"/var/lib/../tmp/x"`),
		"sorgente con /":      sost(`"/var/lib/gestrip/scambio/pacchetto"`, `"/var/lib/x/"`),
		"sorgente radice":     sost(`"/var/lib/gestrip/scambio/pacchetto"`, `"/"`),
		"sorgente vuota":      sost(`"/var/lib/gestrip/scambio/pacchetto"`, `""`),
		"sorgente con NUL":    sost(`/pacchetto"`, `/pac\u0000chetto"`),
		"sorgente lunga":      sost(`/pacchetto"`, "/"+strings.Repeat("a", MassimoSorgente)+`"`),
		"UTF-8 non valido":    sost(`/pacchetto"`, "/pac\xffchetto\""),
		"troppo grande":       richiestaBuona + strings.Repeat(" ", DimensioneMassimaRichiesta),
	}
	for nome, c := range casi {
		t.Run(nome, func(t *testing.T) {
			if _, err := DecodificaRichiesta([]byte(c)); !errors.Is(err, ErrRichiestaIlleggibile) {
				t.Fatalf("attesa illeggibile, avuto %v", err)
			}
		})
	}
}

// Una richiesta illeggibile si toglie e non si fa niente: nessun esito (non c'è un id di cui fidarsi), nessuna
// chiamata.
func illeggibileSenzaNiente(t *testing.T, p *prova) {
	t.Helper()
	fatto := make(chan error, 1)
	go func() { _, err := p.a.esegui(context.Background()); fatto <- err }()
	var err error
	select {
	case err = <-fatto:
	case <-time.After(10 * time.Second):
		t.Fatal("l'aiutante si è bloccato")
	}
	if !errors.Is(err, ErrRichiestaIlleggibile) {
		t.Fatalf("attesa illeggibile, avuto %v", err)
	}
	if len(p.chiamate) != 0 {
		t.Fatalf("chiamate %v", p.chiamate)
	}
	if _, presente := p.stato(t); presente {
		t.Fatal("stato scritto")
	}
	p.richiestaTolta(t)
}

func TestRichiestaIlleggibileSuDisco(t *testing.T) {
	t.Run("contenuto", func(t *testing.T) {
		for _, c := range []string{"", "null", richiestaBuona + "x", `{"formato":1}`} {
			p := nuovaProva(t)
			p.scriviRichiesta(t, []byte(c))
			illeggibileSenzaNiente(t, p)
		}
	})
	t.Run("troppo grande", func(t *testing.T) {
		p := nuovaProva(t)
		p.scriviRichiesta(t, []byte(richiestaBuona+strings.Repeat(" ", 1<<20)))
		illeggibileSenzaNiente(t, p)
	})
	t.Run("collegamento simbolico", func(t *testing.T) {
		p := nuovaProva(t)
		vera := filepath.Join(t.TempDir(), "vera.json")
		b, _ := CodificaRichiesta(Richiesta{Id: idDiProva, Versione: "1.3.0", Sorgente: p.sorgente})
		if err := os.WriteFile(vera, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(vera, p.fileRichiesta()); err != nil {
			t.Fatal(err)
		}
		illeggibileSenzaNiente(t, p)
		if _, err := os.Stat(vera); err != nil {
			t.Fatal("tolto il file puntato invece del collegamento")
		}
	})
	t.Run("FIFO", func(t *testing.T) {
		p := nuovaProva(t)
		if err := syscall.Mkfifo(p.fileRichiesta(), 0o600); err != nil {
			t.Fatal(err)
		}
		illeggibileSenzaNiente(t, p)
	})
	for _, perm := range []os.FileMode{0o620, 0o602, 0o666} {
		t.Run("scrivibile da altri "+perm.String(), func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			if err := os.Chmod(p.fileRichiesta(), perm); err != nil {
				t.Fatal(err)
			}
			illeggibileSenzaNiente(t, p)
		})
	}
	t.Run("proprietario sbagliato", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.fstat = func(fd int, st *unix.Stat_t) error {
			err := unix.Fstat(fd, st)
			if st.Mode&unix.S_IFMT == unix.S_IFREG {
				st.Uid++ // il file non è del proprietario della cartella
			}
			return err
		}
		illeggibileSenzaNiente(t, p)
	})
}

// La cartella della richiesta deve essere di un utente che non è root, con un gruppo principale (dal database degli
// utenti) che non è root, e non scrivibile da altri: altrimenti errore, niente esito, e la richiesta si toglie lo
// stesso (con PathExists riscatterebbe fino al tetto di systemd). Solo una cartella che è un collegamento non si
// tocca.
func TestCartellaDellaRichiestaSbagliata(t *testing.T) {
	casi := map[string]func(p *prova){
		"di root": func(p *prova) {
			p.a.fstat = func(fd int, st *unix.Stat_t) error {
				err := unix.Fstat(fd, st)
				if st.Mode&unix.S_IFMT == unix.S_IFDIR {
					st.Uid = 0
				}
				return err
			}
		},
		"gruppo root":         func(p *prova) { p.utente.Gid = 0 },
		"gruppo illeggibile":  func(p *prova) { p.errori["gid"] = errFinto },
		"scrivibile da tutti": func(p *prova) { _ = os.Chmod(p.a.cartellaRichiesta, 0o777) },
	}
	for nome, guasta := range casi {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			guasta(p)
			esito, err := p.a.esegui(context.Background())
			if err == nil || esito != "" || len(p.chiamate) != 0 {
				t.Fatalf("%q %v %v", esito, err, p.chiamate)
			}
			if _, presente := p.stato(t); presente {
				t.Fatal("stato scritto")
			}
			p.richiestaTolta(t)
		})
	}
	t.Run("collegamento", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		vera := p.a.cartellaRichiesta + "-vera"
		if err := os.Rename(p.a.cartellaRichiesta, vera); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(vera, p.a.cartellaRichiesta); err != nil {
			t.Fatal(err)
		}
		if esito, err := p.a.esegui(context.Background()); err == nil || esito != "" || len(p.chiamate) != 0 {
			t.Fatalf("%q %v %v", esito, err, p.chiamate)
		}
		if _, err := os.Lstat(filepath.Join(vera, NomeRichiesta)); err != nil {
			t.Fatal("tolta la richiesta attraverso un collegamento")
		}
	})
}

// La richiesta si toglie relativa al descrittore della cartella aperta: se dopo l'apertura la cartella viene
// scambiata con un'altra, si toglie quella letta, non quella che ora sta al percorso.
func TestRichiestaToltaDallaCartellaAperta(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	vecchia := p.a.cartellaRichiesta + "-vecchia"
	p.a.dopoAperturaCartella = func() {
		if err := os.Rename(p.a.cartellaRichiesta, vecchia); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(p.a.cartellaRichiesta, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.fileRichiesta(), []byte("un'altra"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if esito, err := p.a.esegui(context.Background()); esito != "riuscito" || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
	if _, err := os.Lstat(filepath.Join(vecchia, NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("la richiesta letta non è stata tolta")
	}
	if b, err := os.ReadFile(p.fileRichiesta()); err != nil || string(b) != "un'altra" {
		t.Fatalf("tolta la richiesta sbagliata: %q %v", b, err)
	}
}

func TestRichiestaAssente(t *testing.T) {
	p := nuovaProva(t)
	if esito, err := p.a.esegui(context.Background()); esito != "" || err != nil || len(p.chiamate) != 0 {
		t.Fatalf("%q %v %v", esito, err, p.chiamate)
	}
	if _, presente := p.stato(t); presente {
		t.Fatal("stato scritto")
	}
	// Una richiesta assente con la pulizia da fare: le temporanee si tolgono lo stesso.
	tmp := filepath.Join(p.a.radice, ".current.tmp-0123456789abcdef")
	if err := os.Symlink("releases/1.0.0", tmp); err != nil {
		t.Fatal(err)
	}
	if esito, err := p.a.esegui(context.Background()); esito != "" || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
	if _, err := os.Lstat(tmp); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temporanea non pulita")
	}
}
