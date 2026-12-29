//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Il ricambio su una cartella di prova, con un negozio finto piccolo (un database vero con il segno) e un systemctl finto che,
// come l'unità vera, fa girare «avvio» prima di dare la demo per avviata. Lo stato sta tutto in file, così una prova può
// uccidere il processo e un altro può guardare che cosa è rimasto.

type banco struct {
	dir string // demo/ è la cartella della demo; accanto, vicino/ è un negozio vero che nessuno deve toccare
	a   area
	r   ricambio
	log *bytes.Buffer
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// databaseDiProva scrive un database con una riga e, se segno, il segno del negozio finto.
func databaseDiProva(t *testing.T, p string, segno bool) {
	t.Helper()
	d, err := db.Apri(p)
	must(t, err)
	_, err = d.Scrittura.Exec(`CREATE TABLE prova (x); INSERT INTO prova VALUES (1)`)
	must(t, err)
	if segno {
		_, err = d.Scrittura.Exec(fmt.Sprintf(`PRAGMA application_id = %d`, db.SegnoNegozioFinto))
		must(t, err)
	}
	must(t, d.Chiudi())
}

// nuovoBanco ha la demo accesa sul negozio numero 1.
func nuovoBanco(t *testing.T) *banco {
	t.Helper()
	b := apriBanco(t.TempDir())
	must(t, os.MkdirAll(filepath.Join(b.dir, "vicino"), 0o700))
	must(t, os.Mkdir(b.a.base, 0o700))
	databaseDiProva(t, filepath.Join(b.dir, "vicino", nomeDatabase), false)
	databaseDiProva(t, filepath.Join(b.dir, "modello.db"), true)
	b.metti(t, "libero", strconv.Itoa(200*mega))
	_, err := b.r.systemctl(context.Background(), "start", servizio)
	must(t, err)
	if b.numero(t) != "1" {
		t.Fatal("il negozio di partenza non è il numero 1")
	}
	must(t, os.Remove(b.a.in(segnoProva)))
	return b
}

func apriBanco(dir string) *banco {
	b := &banco{dir: dir, log: &bytes.Buffer{}}
	leggi := func(n string) string { x, _ := os.ReadFile(filepath.Join(dir, n)); return string(x) }
	scrivi := func(p, testo string) error { return os.WriteFile(p, []byte(testo), 0o600) }
	b.a = area{
		base:   filepath.Join(dir, "demo"),
		adesso: time.Now,
		durata: func() (time.Duration, error) { return 2 * time.Hour, nil },
		libero: func() (uint64, error) { return strconv.ParseUint(leggi("libero"), 10, 64) },
	}
	b.a.semina = func(_ context.Context, d string) error {
		n, _ := strconv.Atoi(leggi("contatore"))
		n++
		if err := errors.Join(scrivi(filepath.Join(dir, "contatore"), strconv.Itoa(n)), os.MkdirAll(filepath.Join(d, "media"), 0o700),
			scrivi(filepath.Join(d, "media", "foto"), strconv.Itoa(n))); err != nil {
			return err
		}
		modello, err := os.ReadFile(filepath.Join(dir, "modello.db"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, nomeIncompleto), modello[:len(modello)/2], 0o600); err != nil {
			return err
		}
		b.a.qui("semina a metà")
		if leggi("crea-rotto") != "" {
			_ = scrivi(filepath.Join(dir, "libero"), leggi("libero-dopo"))
			return errors.New("creazione finta non riuscita")
		}
		return errors.Join(os.WriteFile(filepath.Join(d, nomeIncompleto), modello, 0o600),
			os.Rename(filepath.Join(d, nomeIncompleto), filepath.Join(d, nomeDatabase)))
	}
	attiva := filepath.Join(dir, "attiva")
	b.r = ricambio{
		attesa: 300 * time.Millisecond, registro: b.log,
		passo: func(ctx context.Context, nome string) (string, error) {
			if nome == "scambia" || nome == "svuota" {
				if _, err := os.Stat(attiva); err == nil {
					return "", errors.New("cartelle cambiate sotto una demo accesa")
				}
			}
			var out bytes.Buffer
			err := b.a.passo(ctx, nome, &out)
			return out.String(), err
		},
		systemctl: func(ctx context.Context, args ...string) (string, error) {
			switch strings.Join(args, " ") {
			case "is-active " + servizio:
				if _, err := os.Stat(attiva); err != nil {
					return "inactive\n", errors.New("exit status 3")
				}
				return "active\n", nil
			case "stop " + servizio:
				return "", os.RemoveAll(attiva)
			case "start " + servizio:
				if err := b.a.passo(ctx, "avvio", io.Discard); err != nil {
					return "", err
				}
				return "", scrivi(attiva, "x")
			}
			return "", fmt.Errorf("systemctl %q inatteso", args)
		},
		salute: func(context.Context) error {
			if _, err := os.Stat(attiva); err != nil {
				return errors.New("demo ferma")
			}
			if foto, _ := os.ReadFile(b.a.in(inUso, "media", "foto")); string(foto) == leggi("rotto") {
				return errors.New("questo negozio non risponde")
			}
			return nil
		},
	}
	return b
}

func (b *banco) metti(t *testing.T, nome, testo string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(b.dir, nome), []byte(testo), 0o600))
}

// numero è quale negozio è in uso: il database deve aprirsi, con il segno, e la foto deve essere la sua.
func (b *banco) numero(t *testing.T) string {
	t.Helper()
	if ok, err := b.a.intero(inUso); !ok || err != nil {
		t.Fatalf("il negozio in uso non è intero: %v", err)
	}
	must(t, verifica(context.Background(), b.a.in(inUso, nomeDatabase)))
	foto, err := os.ReadFile(b.a.in(inUso, "media", "foto"))
	must(t, err)
	return string(foto)
}

func (b *banco) attiva() bool {
	_, err := os.Stat(filepath.Join(b.dir, "attiva"))
	return err == nil
}

// voci sono i nomi nella cartella della demo, senza il segno dell'ultima prova.
func (b *banco) voci(t *testing.T) string {
	t.Helper()
	vv, err := os.ReadDir(b.a.base)
	must(t, err)
	var nn []string
	for _, v := range vv {
		if v.Name() != segnoProva {
			nn = append(nn, v.Name())
		}
	}
	return strings.Join(nn, " ")
}

// impronta è ogni file sotto dir con i suoi byte.
func impronta(t *testing.T, dir string) string {
	t.Helper()
	var s strings.Builder
	must(t, filepath.WalkDir(dir, func(p string, v fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if v.Type().IsRegular() {
			x, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			fmt.Fprintf(&s, "%s %x\n", p, sha256.Sum256(x))
		} else {
			fmt.Fprintf(&s, "%s %v\n", p, v.Type())
		}
		return nil
	}))
	return s.String()
}

func (b *banco) invecchia(t *testing.T, p string, d time.Duration) {
	t.Helper()
	q := time.Now().Add(-d)
	must(t, os.Chtimes(p, q, q))
}

func TestRicambio(t *testing.T) {
	ctx := context.Background()
	b := nuovoBanco(t)
	vicino := impronta(t, filepath.Join(b.dir, "vicino"))
	pulita := func(cosa, numero string) {
		t.Helper()
		if n := b.numero(t); n != numero || b.voci(t) != inUso || !b.attiva() {
			t.Fatalf("%s: negozio %s (voluto %s), voci %q, attiva %v\n%s", cosa, n, numero, b.voci(t), b.attiva(), b.log)
		}
	}
	must(t, b.r.controllo(ctx))
	pulita("appena nata", "1")

	// La durata: un minuto prima niente, allo scadere si azzera. Poi il conto riparte.
	b.invecchia(t, b.a.in(inUso, segnoNato), 2*time.Hour-time.Minute)
	must(t, b.r.controllo(ctx))
	pulita("un minuto prima", "1")
	b.invecchia(t, b.a.in(inUso, segnoNato), 2*time.Hour)
	must(t, b.r.controllo(ctx))
	pulita("allo scadere", "2")
	must(t, b.r.controllo(ctx))
	pulita("dopo", "2")

	// Poco spazio, database grande, segno mancante o nel futuro: si azzera, ma non prima della pausa.
	nessuna := func() {}
	for i, c := range []struct {
		nome        string
		prima, dopo func()
	}{
		{"poco spazio", func() { b.metti(t, "libero", strconv.Itoa(sogliaLibero-1)) }, func() { b.metti(t, "libero", strconv.Itoa(sogliaLibero)) }},
		{"database grande", func() { must(t, os.Truncate(b.a.in(inUso, nomeDatabase), massimoDatabase+1)) }, nessuna},
		{"wal grande", func() {
			must(t, os.WriteFile(b.a.in(inUso, nomeDatabase+"-wal"), nil, 0o600))
			must(t, os.Truncate(b.a.in(inUso, nomeDatabase+"-wal"), massimoDatabase))
		}, nessuna},
		{"senza segno", func() { must(t, os.Remove(b.a.in(inUso, segnoNato))) }, nessuna},
		{"segno nel futuro", func() { b.invecchia(t, b.a.in(inUso, segnoNato), -time.Hour) }, nessuna},
	} {
		c.prima()
		must(t, b.r.controllo(ctx))
		if foto, _ := os.ReadFile(b.a.in(inUso, "media", "foto")); string(foto) != strconv.Itoa(i+2) {
			t.Fatalf("%s: azzerata prima della pausa", c.nome)
		}
		b.invecchia(t, b.a.in(segnoProva), pausa)
		must(t, b.r.controllo(ctx))
		c.dopo()
		pulita(c.nome, strconv.Itoa(i+3))
	}

	// Fermata a mano: il controllo non la riaccende, il ricambio chiesto a mano sì.
	b.invecchia(t, b.a.in(segnoProva), time.Hour)
	b.invecchia(t, b.a.in(inUso, segnoNato), 3*time.Hour)
	_, err := b.r.systemctl(ctx, "stop", servizio)
	must(t, err)
	must(t, b.r.controllo(ctx))
	if b.attiva() || b.numero(t) != "7" {
		t.Error("il controllo ha toccato una demo fermata a mano")
	}
	must(t, b.r.ricambia(ctx, "a mano"))
	pulita("a mano", "8")
	if impronta(t, filepath.Join(b.dir, "vicino")) != vicino {
		t.Error("toccato qualcosa fuori dalla cartella della demo")
	}
}

// La creazione non riesce: la demo non si ferma nemmeno, e resta su quella di prima.
func TestCreazioneFallita(t *testing.T) {
	ctx := context.Background()
	b := nuovoBanco(t)
	b.metti(t, "crea-rotto", "si")
	b.metti(t, "libero-dopo", strconv.Itoa(postoPerUnNegozio/2))
	vero := b.r.systemctl
	b.r.systemctl = func(ctx context.Context, args ...string) (string, error) {
		t.Errorf("systemctl %v: la demo non si doveva toccare", args)
		return vero(ctx, args...)
	}
	b.r.registro = io.Discard
	if err := b.r.ricambia(ctx, "prova"); err == nil || !strings.Contains(err.Error(), "resta su quello di prima") {
		t.Errorf("errore %v", err)
	}
	if b.numero(t) != "1" || b.voci(t) != inUso || !b.attiva() {
		t.Errorf("negozio %s, voci %q, attiva %v", b.numero(t), b.voci(t), b.attiva())
	}
	// Un negozio creato guasto (l'intestazione è buona, il resto no) o senza segno: la demo non si ferma lo stesso.
	must(t, os.Remove(filepath.Join(b.dir, "crea-rotto")))
	b.metti(t, "libero", strconv.Itoa(200*mega))
	modello := filepath.Join(b.dir, "modello.db")
	buono, err := os.ReadFile(modello)
	must(t, err)
	must(t, os.WriteFile(modello, append(buono[:4096:4096], bytes.Repeat([]byte{0xff}, len(buono)-4096)...), 0o600))
	for _, caso := range []string{"guasto", "senza segno"} {
		if caso == "senza segno" {
			must(t, os.Remove(modello))
			databaseDiProva(t, modello, false)
		}
		if err := b.r.ricambia(ctx, "prova"); err == nil || b.numero(t) != "1" || b.voci(t) != inUso || !b.attiva() {
			t.Errorf("negozio %s: %v", caso, err)
		}
	}
}

// Il disco pieno, prima o durante la creazione: si toglie il vecchio e il nuovo nasce all'avvio.
func TestDiscoPieno(t *testing.T) {
	ctx := context.Background()
	for _, durante := range []bool{false, true} {
		b := nuovoBanco(t)
		b.metti(t, "libero", strconv.Itoa(postoPerUnNegozio-1))
		if durante {
			b.metti(t, "libero", strconv.Itoa(postoPerUnNegozio))
			b.metti(t, "crea-rotto", "si")
			b.metti(t, "libero-dopo", strconv.Itoa(postoPerUnNegozio/2-1))
		}
		vero := b.r.systemctl
		b.r.systemctl = func(ctx context.Context, args ...string) (string, error) {
			if args[0] == "start" { // lo spazio torna solo se il vecchio non c'è più
				if v := b.voci(t); v != segnoCorso {
					t.Errorf("durante %v: all'avvio ci sono %q: il vecchio tiene ancora il disco", durante, v)
				}
				b.metti(t, "libero", strconv.Itoa(200*mega))
				must(t, os.RemoveAll(filepath.Join(b.dir, "crea-rotto")))
			}
			return vero(ctx, args...)
		}
		must(t, b.r.ricambia(ctx, "disco pieno"))
		if b.numero(t) == "1" || b.voci(t) != inUso || !b.attiva() {
			t.Errorf("durante %v: negozio %s, voci %q, attiva %v", durante, b.numero(t), b.voci(t), b.attiva())
		}
	}
}

// Il negozio nuovo non risponde: si rimette quello di prima, con i suoi dati, e il comando lo dice.
func TestNuovoCheNonRisponde(t *testing.T) {
	b := nuovoBanco(t)
	b.metti(t, "rotto", "2")
	must(t, os.WriteFile(b.a.in(inUso, "scritto-dai-visitatori"), nil, 0o600))
	if err := b.r.ricambia(context.Background(), "prova"); err == nil || !strings.Contains(err.Error(), "non risponde") {
		t.Errorf("errore %v", err)
	}
	if _, err := os.Stat(b.a.in(inUso, "scritto-dai-visitatori")); err != nil || b.numero(t) != "1" || b.voci(t) != inUso || !b.attiva() {
		t.Errorf("negozio %s, voci %q, attiva %v, %v", b.numero(t), b.voci(t), b.attiva(), err)
	}
}

// Una cancellazione comincia sempre cambiando nome alla cartella, ancora piena: interrotta a metà, non lascia mai un database
// buono senza le sue foto dove intero lo prenderebbe per un negozio.
func TestSiCancellaSoloDaButta(t *testing.T) {
	b := nuovoBanco(t)
	visto := false
	b.a.punto = func(p string) {
		if p == "da buttare" && !visto {
			visto = true
			_, dove := os.Lstat(b.a.in(inUso))
			_, foto := os.Lstat(b.a.in(daButtare, "media", "foto"))
			if !errors.Is(dove, fs.ErrNotExist) || foto != nil {
				t.Errorf("in uso %v, foto da buttare %v", dove, foto)
			}
		}
	}
	if err := b.a.svuota(); err != nil || !visto || b.voci(t) != "" {
		t.Errorf("%v, visto %v, voci %q", err, visto, b.voci(t))
	}
	if err := b.a.scambia(); err == nil {
		t.Error("scambio senza un negozio pronto")
	}
	must(t, os.Mkdir(b.a.in(nuovo), 0o700))
	if err := b.a.scambia(); err == nil || b.voci(t) != nuovo {
		t.Errorf("messa in uso una cartella vuota: %v", err)
	}
}

// avvio: la cartella vuota (un riavvio della macchina) prende un negozio; quello che c'è già resta; un resto senza database e
// un negozio pronto accanto si usano come si deve.
func TestAvvio(t *testing.T) {
	ctx := context.Background()
	avvia := func(b *banco) { t.Helper(); must(t, b.a.passo(ctx, "avvio", io.Discard)) }
	b := nuovoBanco(t)
	if avvia(b); b.numero(t) != "1" {
		t.Error("avvio ha cambiato un negozio che c'era")
	}
	must(t, os.RemoveAll(b.a.in(inUso)))
	if avvia(b); b.numero(t) != "2" || b.voci(t) != inUso {
		t.Errorf("cartella vuota: negozio %s, voci %q", b.numero(t), b.voci(t))
	}
	must(t, b.a.passo(ctx, "crea", io.Discard))
	must(t, os.Remove(b.a.in(inUso, nomeDatabase)))
	if avvia(b); b.numero(t) != "3" {
		t.Errorf("in uso senza database, uno pronto accanto: negozio %s", b.numero(t))
	}
	must(t, os.Remove(b.a.in(inUso, nomeDatabase)))
	if avvia(b); b.numero(t) != "4" || b.voci(t) != inUso {
		t.Errorf("solo resti: negozio %s, voci %q", b.numero(t), b.voci(t))
	}
}

// Ogni passo rifiuta, senza toccare niente, una cartella che è (o contiene, o sta dentro) quella del negozio, che passa da un
// collegamento o che ha un database senza il segno, dovunque sia.
func TestRifiuti(t *testing.T) {
	ctx := context.Background()
	passi := []string{"avvio", "stato", "crea", "segna", "scambia", "svuota", "pulisci"}
	for nome, prepara := range map[string]func(*banco){
		"negozio vero in uso":      func(b *banco) { must(t, os.RemoveAll(b.a.in(inUso))); veroIn(t, b.a.in(inUso)) },
		"negozio vero in nuovo":    func(b *banco) { veroIn(t, b.a.in(nuovo)) },
		"negozio vero in butta":    func(b *banco) { veroIn(t, b.a.in(daButtare)) },
		"negozio vero alla radice": func(b *banco) { databaseDiProva(t, b.a.in(nomeDatabase), false) },
		"negozio vero più in giù":  func(b *banco) { veroIn(t, b.a.in(inUso, "copie", "ieri")) },
		"incompleto in uso":        func(b *banco) { databaseDiProva(t, b.a.in(inUso, nomeIncompleto), false) },
		"in uso è un collegamento": func(b *banco) {
			must(t, os.Rename(b.a.in(inUso), filepath.Join(b.dir, "altrove")))
			must(t, os.Symlink(filepath.Join(b.dir, "altrove"), b.a.in(inUso)))
		},
		"nuovo è un collegamento": func(b *banco) { must(t, os.Symlink(filepath.Join(b.dir, "vicino"), b.a.in(nuovo))) },
		"la cartella è un collegamento": func(b *banco) {
			must(t, os.Rename(b.a.base, filepath.Join(b.dir, "vera")))
			must(t, os.Symlink("vera", b.a.base))
		},
	} {
		b := nuovoBanco(t)
		prepara(b)
		prima := impronta(t, b.dir)
		for _, p := range passi {
			if err := b.a.passo(ctx, p, io.Discard); err == nil {
				t.Errorf("%s: passo %s accettato", nome, p)
			}
			if dopo := impronta(t, b.dir); dopo != prima {
				t.Fatalf("%s: il passo %s ha toccato qualcosa:\n%s\n%s", nome, p, prima, dopo)
			}
		}
	}
	// Il percorso si guarda prima di tutto, anche se la cartella esiste.
	b := nuovoBanco(t)
	giro := filepath.Join(t.TempDir(), "giro")
	must(t, os.Symlink(b.dir, giro))
	for base, vuole := range map[string]string{scambio.CartellaDati: "del negozio", scambio.CartellaDati + "/demo": "del negozio",
		"/var/lib": "del negozio", "/": "del negozio", "": "assoluto", "demo": "assoluto", b.a.base + "/": "assoluto",
		filepath.Join(giro, "demo"): "passa da un collegamento"} {
		if err := (area{base: base}).controlla(); err == nil || !strings.Contains(err.Error(), vuole) {
			t.Errorf("%q: %v", base, err)
		}
	}
	for p, vuole := range map[string]bool{"/var/lib/gestrip": true, "/var/lib/gestrip/x": true, "/var/lib/gestrip-demo": false, "/var/lib": false, "/": false} {
		if dentro(p, scambio.CartellaDati) != vuole {
			t.Errorf("dentro(%q) = %v", p, !vuole)
		}
	}
	if err := (area{base: cartellaDati}).controlla(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("la cartella vera della demo è rifiutata: %v", err)
	}
}

func veroIn(t *testing.T, dir string) {
	t.Helper()
	must(t, os.MkdirAll(dir, 0o700))
	databaseDiProva(t, filepath.Join(dir, nomeDatabase), false)
}

func TestComando(t *testing.T) {
	for _, c := range []struct {
		args  string
		uid   int
		vuole string
	}{{"", 0, "uso:"}, {"altro", 0, "uso:"}, {"controllo x", 0, "uso:"}, {"passo", 1000, "uso:"}, {"avvio /var/lib/gestrip", 1000, "uso:"},
		{"controllo", 1000, "da root"}, {"subito", 1000, "da root"}, {"avvio", 0, "mai root"}, {"passo svuota", 0, "mai root"}} {
		if err := comando(context.Background(), strings.Fields(c.args), c.uid, io.Discard); err == nil || !strings.Contains(err.Error(), c.vuole) {
			t.Errorf("%q con uid %d: %v", c.args, c.uid, err)
		}
	}
}

const figlioUcciso = "DEMO_RICAMBIO_UCCISO"

type scenario struct {
	prepara func(*testing.T, *banco)
	gira    func(*banco) error
	// maiSenza: in ogni istante il negozio in uso è intero (falso a disco pieno, quando il vecchio si toglie prima).
	maiSenza bool
}

func ricambiaEBasta(b *banco) error { return b.r.ricambia(context.Background(), "prova") }

var scenari = map[string]scenario{
	"normale":     {func(*testing.T, *banco) {}, ricambiaEBasta, true},
	"disco pieno": {func(t *testing.T, b *banco) { b.metti(t, "libero", "0") }, ricambiaEBasta, false},
	"il nuovo non risponde": {func(t *testing.T, b *banco) { b.metti(t, "rotto", "2") }, func(b *banco) error {
		if err := ricambiaEBasta(b); err == nil {
			return errors.New("doveva fallire")
		}
		return nil
	}, true},
	"ripresa": {func(t *testing.T, b *banco) {
		ctx := context.Background()
		for _, p := range []string{"crea", "segna"} {
			must(t, b.a.passo(ctx, p, io.Discard))
		}
		must(t, b.r.ferma(ctx))
		must(t, b.a.passo(ctx, "scambia", io.Discard))
	}, func(b *banco) error { return b.r.controllo(context.Background()) }, true},
}

// spazioDiProva: con lo scenario «disco pieno» lo spazio torna quando il vecchio non c'è più.
func spazioDiProva(b *banco) {
	vero := b.a.libero
	b.a.libero = func() (uint64, error) {
		if _, err := os.Lstat(b.a.in(inUso)); errors.Is(err, fs.ErrNotExist) {
			return 200 * mega, nil
		}
		return vero()
	}
}

func TestFiglioUcciso(t *testing.T) {
	v := os.Getenv(figlioUcciso)
	if v == "" {
		t.Skip("lo lancia TestUccisoInOgniPunto")
	}
	pezzi := strings.Split(v, "|")
	manca, err := strconv.Atoi(pezzi[1])
	must(t, err)
	b := apriBanco(pezzi[2])
	spazioDiProva(b)
	b.a.punto = func(string) {
		if manca == 0 {
			_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
			select {}
		}
		manca--
	}
	b.r.punto = b.a.punto
	t.Fatalf("non ucciso: %v", scenari[pezzi[0]].gira(b))
}

// SIGKILL in ogni punto di ogni strada. Subito dopo, su una copia, l'avvio di serve trova un negozio intero, vecchio o nuovo;
// il controllo del timer riporta la demo accesa e che risponde; un ricambio dopo non lascia resti. Fuori dalla cartella della
// demo non cambia niente.
func TestUccisoInOgniPunto(t *testing.T) {
	ctx := context.Background()
	for nome, s := range scenari {
		b := nuovoBanco(t)
		spazioDiProva(b)
		s.prepara(t, b)
		var visti []string
		b.a.punto = func(p string) { visti = append(visti, p) }
		b.r.punto = b.a.punto
		if err := s.gira(b); err != nil {
			t.Fatalf("%s, senza interruzioni: %v", nome, err)
		}
		if len(visti) < 5 {
			t.Fatalf("%s: solo i punti %q", nome, visti)
		}
		for i, punto := range visti {
			t.Run(fmt.Sprintf("%s/%d %s", nome, i, punto), func(t *testing.T) {
				b := nuovoBanco(t)
				spazioDiProva(b)
				s.prepara(t, b)
				vicino := impronta(t, filepath.Join(b.dir, "vicino"))
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFiglioUcciso$", "-test.v")
				cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%s|%d|%s", figlioUcciso, nome, i, b.dir))
				out, err := cmd.CombinedOutput()
				var uscita *exec.ExitError
				if !errors.As(err, &uscita) || uscita.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
					t.Fatalf("il figlio non è stato ucciso: %v\n%s", err, out)
				}
				if s.maiSenza {
					b.numero(t)
				}
				copia := apriBanco(t.TempDir())
				must(t, os.CopyFS(copia.dir, os.DirFS(b.dir)))
				spazioDiProva(copia)
				must(t, copia.a.passo(ctx, "avvio", io.Discard))
				if n := copia.numero(t); s.maiSenza && n != "1" && n != "2" {
					t.Errorf("all'avvio il negozio è il %s, voluto il vecchio o il nuovo", n)
				}
				if err := b.r.controllo(ctx); err != nil {
					t.Fatalf("il controllo dopo: %v\n%s", err, b.log)
				}
				b.numero(t)
				if err := b.r.salute(ctx); err != nil {
					t.Errorf("dopo il controllo: %v\n%s", err, b.log)
				}
				if _, err := os.Lstat(b.a.in(segnoCorso)); err == nil {
					t.Error("il segno del ricambio è rimasto")
				}
				b.metti(t, "libero", strconv.Itoa(200*mega))
				b.metti(t, "rotto", "")
				must(t, b.r.ricambia(ctx, "un altro"))
				if v := b.voci(t); v != inUso {
					t.Errorf("resti: %q", v)
				}
				if impronta(t, filepath.Join(b.dir, "vicino")) != vicino {
					t.Error("toccato qualcosa fuori dalla cartella della demo")
				}
			})
		}
	}
}
