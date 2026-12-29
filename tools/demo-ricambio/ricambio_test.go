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
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/disco"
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
	must(t, os.WriteFile(b.a.in(inUso, "visitatori"), []byte("scritto nel numero 1"), 0o600))
	if b.numero(t) != "1" {
		t.Fatal("il negozio di partenza non è il numero 1")
	}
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
		if peso, err := strconv.ParseInt(leggi("foto-grandi"), 10, 64); err == nil {
			if err := errors.Join(scrivi(filepath.Join(d, "media", "grande"), ""), os.Truncate(filepath.Join(d, "media", "grande"), peso)); err != nil {
				return err
			}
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
			if ctx.Err() != nil { // come exec con un contesto chiuso: il figlio non parte
				return "", ctx.Err()
			}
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
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			switch strings.Join(args, " ") {
			case "is-active " + servizio:
				if leggi("caduta") != "" {
					return "failed\n", errors.New("exit status 3")
				}
				if _, err := os.Stat(attiva); err != nil {
					return "inactive\n", errors.New("exit status 3")
				}
				return "active\n", nil
			case "is-active " + timer:
				if leggi("timer-fermo") != "" {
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
	if x, _ := os.ReadFile(b.a.in(inUso, "visitatori")); (string(x) == "scritto nel numero 1") != (string(foto) == "1") {
		t.Fatalf("negozio %s con dentro %q", foto, x)
	}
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

	// Poco spazio, database grande, segno mancante o nel futuro: dopo un ricambio riuscito si azzera subito, dopo uno fallito
	// non prima della pausa.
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
		if i%2 == 0 {
			must(t, b.r.controllo(ctx))
			c.dopo()
			pulita(c.nome, strconv.Itoa(i+3))
			continue
		}
		must(t, b.a.segnaOra(b.a.in(segnoProva)))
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
	b.invecchia(t, b.a.in(inUso, segnoNato), 3*time.Hour)
	_, err := b.r.systemctl(ctx, "stop", servizio)
	must(t, err)
	must(t, b.r.controllo(ctx))
	if b.attiva() || b.numero(t) != "7" {
		t.Error("il controllo ha toccato una demo fermata a mano")
	}
	must(t, b.r.subito(ctx))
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
		vero, partita := b.r.systemctl, false
		b.r.systemctl = func(ctx context.Context, args ...string) (string, error) {
			if args[0] == "start" && !partita { // lo spazio torna solo se il vecchio non c'è più
				partita = true
				if v := b.voci(t); v != segnoCorso {
					t.Errorf("durante %v: all'avvio ci sono %q: il vecchio tiene ancora il disco", durante, v)
				}
				b.metti(t, "libero", strconv.Itoa(200*mega))
				must(t, os.RemoveAll(filepath.Join(b.dir, "crea-rotto")))
			}
			return vero(ctx, args...)
		}
		b.metti(t, "rotto", strconv.Itoa(2)) // il primo nuovo, se nasce, non risponde: conta come fallito
		if durante {
			b.metti(t, "rotto", "3") // il 2 è quello creato a metà
		}
		if err := b.r.ricambia(ctx, "disco pieno"); err == nil {
			t.Error("un nuovo che non risponde dato per buono")
		}
		if _, err := os.Lstat(b.a.in(segnoProva)); err != nil {
			t.Errorf("durante %v: fallito senza il segno della pausa: %v", durante, err)
		}
		b.metti(t, "rotto", "")
		must(t, b.r.controllo(ctx))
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
	// E per la pausa non si riprova, nemmeno con l'area piena.
	b.metti(t, "libero", "0")
	b.metti(t, "rotto", "")
	must(t, b.r.controllo(context.Background()))
	if b.numero(t) != "1" {
		t.Error("ritentato prima della pausa dopo un ricambio fallito")
	}
	b.invecchia(t, b.a.in(segnoProva), pausa)
	b.metti(t, "libero", strconv.Itoa(sogliaLibero-1))
	must(t, b.r.controllo(context.Background()))
	if b.numero(t) != "3" {
		t.Errorf("dopo la pausa: negozio %s", b.numero(t))
	}
}

// Un negozio nuovo che pesa troppo non arriva alla fermata, nemmeno quando ha riempito l'area: la demo resta su quello di prima.
// All'avvio, dove un altro non c'è, è un errore chiaro.
func TestNegozioTroppoGrande(t *testing.T) {
	ctx := context.Background()
	for _, piena := range []bool{false, true} {
		b := nuovoBanco(t)
		b.metti(t, "foto-grandi", strconv.Itoa(massimoNegozio))
		if piena {
			b.metti(t, "crea-rotto", "si")
			b.metti(t, "libero-dopo", "0")
		}
		err := b.r.ricambia(ctx, "prova")
		if err == nil || !strings.Contains(err.Error(), "pesa 96.") || !strings.Contains(err.Error(), "al più 96") || !strings.Contains(err.Error(), "-foto") {
			t.Errorf("piena %v: %v", piena, err)
		}
		if b.numero(t) != "1" || b.voci(t) != inUso || !b.attiva() || strings.Contains(b.log.String(), "tolgo prima") {
			t.Errorf("piena %v: negozio %s, voci %q, attiva %v\n%s", piena, b.numero(t), b.voci(t), b.attiva(), b.log)
		}
		must(t, os.RemoveAll(b.a.in(inUso)))
		b.metti(t, "libero", strconv.Itoa(200*mega))
		if err := b.a.passo(ctx, "avvio", io.Discard); err == nil || !strings.Contains(err.Error(), "-foto") || b.voci(t) != "" {
			t.Errorf("avvio, piena %v: %v, voci %q", piena, err, b.voci(t))
		}
	}
	// Al limite ci sta: il peso è a pagine intere, foto e database insieme.
	b := nuovoBanco(t)
	altro, err := pesoDi(b.a.in(inUso))
	must(t, err)
	b.metti(t, "foto-grandi", strconv.FormatInt(massimoNegozio-altro-4096, 10))
	must(t, b.r.ricambia(ctx, "al limite"))
	if p, err := pesoDi(filepath.Join(b.dir, "non-c-e")); p != 0 || err != nil {
		t.Errorf("cartella che manca: %d %v", p, err)
	}
}

// I segni sono file: una cartella al loro posto non si cancella con quello che contiene.
func TestSegnoCheEUnaCartella(t *testing.T) {
	b := nuovoBanco(t)
	for _, n := range []string{segnoCorso, segnoProva} {
		must(t, os.MkdirAll(b.a.in(n, "dentro"), 0o700))
	}
	for _, p := range []string{"pulisci", "riuscito"} {
		if err := b.a.passo(context.Background(), p, io.Discard); err == nil {
			t.Errorf("%s ha accettato una cartella", p)
		}
	}
	for _, n := range []string{segnoCorso, segnoProva} {
		if _, err := os.Stat(b.a.in(n, "dentro")); err != nil {
			t.Error(err)
		}
	}
}

// montata: una cartella sul disco, o dentro un'area in memoria senza esserne la radice, non è la demo.
func TestMontata(t *testing.T) {
	if err := montata(t.TempDir()); err == nil || !strings.Contains(err.Error(), "montaggio") {
		t.Errorf("cartella qualunque: %v", err)
	}
	if err := montata("/proc"); err == nil {
		t.Error("un montaggio che non è in memoria accettato")
	}
	if err := montata("/dev/shm"); err != nil {
		t.Errorf("un'area in memoria montata: %v", err)
	}
	dentro, err := os.MkdirTemp("/dev/shm", "gestrip-prova-")
	must(t, err)
	t.Cleanup(func() { _ = os.Remove(dentro) })
	if err := montata(dentro); err == nil {
		t.Error("una cartella dentro un'area in memoria accettata")
	}
}

// Solo EPERM, il rifiuto del filtro, dice che non si esce. Il filtro vero lo prova systemd_test.go.
func TestSenzaUscita(t *testing.T) {
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { _ = c.Close() })
	if err := senzaUscita(c.LocalAddr().String()); err == nil || !strings.Contains(err.Error(), "è partito") {
		t.Errorf("un pacchetto partito: %v", err)
	}
	if err := senzaUscita("127.0.0.1:99999"); err == nil || !strings.Contains(err.Error(), "non so") {
		t.Errorf("un errore diverso: %v", err)
	}
	// EPERM vale solo dalla scrittura: all'apertura il filtro non c'entra.
	rifiuto := &net.OpError{Op: "x", Err: os.NewSyscallError("x", syscall.EPERM)}
	if err := esitoRete(nil, rifiuto); err != nil {
		t.Errorf("il rifiuto del filtro: %v", err)
	}
	for _, e := range [][2]error{{rifiuto, nil}, {nil, syscall.EACCES}, {nil, syscall.ENETUNREACH}} {
		if err := esitoRete(e[0], e[1]); err == nil || !strings.Contains(err.Error(), "non so") {
			t.Errorf("%v: %v", e, err)
		}
	}
}

// «subito» dopo un ricambio ucciso, con il nuovo in uso che non risponde: prima si torna al vecchio, così se nemmeno il prossimo
// funziona la demo resta su quello.
func TestSubitoRiprende(t *testing.T) {
	b := nuovoBanco(t)
	b.metti(t, "rotto", "2")
	aMetà(t, b)
	b.metti(t, "crea-rotto", "si")
	b.metti(t, "libero-dopo", strconv.Itoa(200*mega))
	if err := b.r.subito(context.Background()); err == nil || b.numero(t) != "1" || !b.attiva() || b.voci(t) != inUso {
		t.Errorf("%v: negozio %s, voci %q, attiva %v\n%s", err, b.numero(t), b.voci(t), b.attiva(), b.log)
	}
}

// Con il timer fermo «subito» non tocca niente, demo spenta o accesa che sia, e dice come riaccendere.
func TestSubitoVuoleIlTimer(t *testing.T) {
	for _, accesa := range []bool{true, false} {
		b := nuovoBanco(t)
		if !accesa {
			must(t, os.RemoveAll(filepath.Join(b.dir, "attiva")))
		}
		b.metti(t, "timer-fermo", "si")
		err := b.r.subito(context.Background())
		if err == nil || !strings.Contains(err.Error(), "enable --now "+timer+" "+servizio) || b.attiva() != accesa || b.numero(t) != "1" || b.voci(t) != inUso {
			t.Errorf("accesa %v: %v, negozio %s, attiva %v", accesa, err, b.numero(t), b.attiva())
		}
	}
}

// Un giro del timer arrivato dopo lo spegnimento, con un ricambio a metà, non riaccende la demo; riacceso il timer lo finisce.
func TestRipresaVuoleIlTimer(t *testing.T) {
	b := nuovoBanco(t)
	aMetà(t, b)
	must(t, os.RemoveAll(filepath.Join(b.dir, "attiva")))
	prima := b.voci(t)
	b.metti(t, "timer-fermo", "si")
	if err := b.r.controllo(context.Background()); err != nil || b.attiva() || b.voci(t) != prima {
		t.Errorf("timer fermo: %v, attiva %v, voci %q, prima %q", err, b.attiva(), b.voci(t), prima)
	}
	must(t, os.Remove(filepath.Join(b.dir, "timer-fermo")))
	if err := b.r.controllo(context.Background()); err != nil || !b.attiva() || b.voci(t) != inUso {
		t.Errorf("timer riacceso: %v, attiva %v, voci %q", err, b.attiva(), b.voci(t))
	}
}

// Una demo caduta si azzera quando è ora, ma non se è stata spenta: systemd la lascia «failed» anche dopo lo spegnimento.
func TestDemoCadutaESpenta(t *testing.T) {
	b := nuovoBanco(t)
	must(t, os.RemoveAll(filepath.Join(b.dir, "attiva")))
	must(t, os.Remove(b.a.in(inUso, segnoNato)))
	b.metti(t, "caduta", "si")
	b.metti(t, "timer-fermo", "si")
	if err := b.r.controllo(context.Background()); err != nil || b.attiva() || b.numero(t) != "1" {
		t.Errorf("spenta: %v, attiva %v, negozio %s", err, b.attiva(), b.numero(t))
	}
	must(t, os.Remove(filepath.Join(b.dir, "timer-fermo")))
	if err := b.r.controllo(context.Background()); err != nil || !b.attiva() || b.numero(t) != "2" {
		t.Errorf("accesa: %v, attiva %v, negozio %s", err, b.attiva(), b.numero(t))
	}
}

// Nella ripresa un comando che non riesce non dice niente dei negozi: ci si ferma, il segno resta, i due negozi pure, e il giro
// dopo ritrova quello che funzionava.
func TestRipresaConUnComandoCheFallisce(t *testing.T) {
	ctx := context.Background()
	for _, come := range []string{"start", "stop", "scambia"} {
		for _, a := range []string{"controllo", "subito"} {
			b := nuovoBanco(t)
			b.metti(t, "rotto", "2")
			aMetà(t, b)
			must(t, os.Remove(b.a.in(segnoProva)))
			buono := b.r
			guasto := errors.New("comando finto non riuscito")
			b.r.systemctl = func(ctx context.Context, args ...string) (string, error) {
				if args[0] == come {
					return "", guasto
				}
				return buono.systemctl(ctx, args...)
			}
			b.r.passo = func(ctx context.Context, nome string) (string, error) {
				if nome == come {
					return "", guasto
				}
				return buono.passo(ctx, nome)
			}
			gira := map[string]func(context.Context) error{"controllo": b.r.controllo, "subito": b.r.subito}[a]
			if err := gira(ctx); !errors.Is(err, guasto) {
				t.Errorf("%s, %s: %v", a, come, err)
			}
			if v := b.voci(t); v != "in-corso negozio nuovo" || b.numero(t) != "2" {
				t.Errorf("%s, %s: voci %q, negozio %s", a, come, v, b.numero(t))
			}
			if n, _ := os.ReadFile(filepath.Join(b.dir, "contatore")); string(n) != "2" {
				t.Errorf("%s, %s: creato un negozio (%s)", a, come, n)
			}
			must(t, buono.controllo(ctx))
			if b.numero(t) != "1" || b.voci(t) != inUso {
				t.Errorf("%s, %s: il giro dopo ha lasciato %s, %q", a, come, b.numero(t), b.voci(t))
			}
		}
	}
}

// Chi viene fermato mentre aspetta la risposta non ha saputo niente del negozio: non è un errNonRisponde.
func TestAttesaInterrotta(t *testing.T) {
	b := nuovoBanco(t)
	b.metti(t, "rotto", "1")
	ctx, fine := context.WithCancel(context.Background())
	defer fine()
	b.r.attesa = time.Minute
	b.r.punto = func(p string) {
		if p == "start" {
			fine()
		}
	}
	if err := b.r.avvia(ctx); !errors.Is(err, context.Canceled) || errors.Is(err, errNonRisponde) {
		t.Errorf("errore %v", err)
	}
}

// Il ricambio e la ripresa riusciti tolgono «tentato», e prima di «in-corso»: chi muore in mezzo non lascia la pausa.
func TestOrdineDeiSegni(t *testing.T) {
	ctx := context.Background()
	c := func(b *banco, n string) bool { _, err := os.Lstat(b.a.in(n)); return err == nil }
	for nome, gira := range map[string]func(*banco) error{
		"ricambio": func(b *banco) error { return b.r.ricambia(ctx, "prova") },
		"ripresa":  func(b *banco) error { aMetà(t, b); return b.r.controllo(ctx) },
	} {
		b := nuovoBanco(t)
		visto := false
		b.a.punto = func(p string) {
			if p == "riuscito" {
				visto = true
				if c(b, segnoProva) || !c(b, segnoCorso) {
					t.Errorf("%s: tentato %v, in-corso %v", nome, c(b, segnoProva), c(b, segnoCorso))
				}
			}
		}
		if err := gira(b); err != nil || !visto || c(b, segnoProva) || c(b, segnoCorso) {
			t.Errorf("%s: %v, visto %v, tentato %v, in-corso %v", nome, err, visto, c(b, segnoProva), c(b, segnoCorso))
		}
	}
}

// Una creazione interrotta fra i controlli e il segno dell'ora: l'avvio mette in uso quel negozio e il controllo dopo non lo
// azzera. Un segno che c'è già non si sposta: la durata conta da quando il negozio è nato.
func TestAvvioDàLOraAlPronto(t *testing.T) {
	ctx := context.Background()
	for _, manca := range []bool{true, false} {
		b := nuovoBanco(t)
		must(t, b.a.passo(ctx, "crea", io.Discard))
		must(t, os.RemoveAll(b.a.in(inUso)))
		if manca {
			must(t, os.Remove(b.a.in(nuovo, segnoNato)))
		} else {
			b.invecchia(t, b.a.in(nuovo, segnoNato), 25*time.Hour)
		}
		must(t, b.a.passo(ctx, "avvio", io.Discard))
		if s, err := b.a.stato(); err != nil || b.numero(t) != "2" || (s.Motivo == "") != manca {
			t.Errorf("segno che manca %v: negozio %s, stato %+v, %v", manca, b.numero(t), s, err)
		}
	}
}

// Manca il negozio in uso e quello pronto non ha passato i controlli: all'avvio si rifanno, e se non va bene se ne crea uno.
func TestAvvioRicontrollaIlPronto(t *testing.T) {
	ctx := context.Background()
	for nome, rovina := range map[string]func(*banco){
		"troppo pesante": func(b *banco) {
			must(t, os.WriteFile(b.a.in(nuovo, "media", "grande"), nil, 0o600))
			must(t, os.Truncate(b.a.in(nuovo, "media", "grande"), massimoNegozio))
		},
		"guasto": func(b *banco) {
			p := b.a.in(nuovo, nomeDatabase)
			x, err := os.ReadFile(p)
			must(t, err)
			must(t, os.WriteFile(p, append(x[:4096:4096], bytes.Repeat([]byte{0xff}, len(x)-4096)...), 0o600))
		},
	} {
		b := nuovoBanco(t)
		must(t, b.a.passo(ctx, "crea", io.Discard))
		must(t, os.RemoveAll(b.a.in(inUso)))
		rovina(b)
		chiuso, fine := context.WithCancel(ctx)
		fine()
		if err := b.a.avvio(chiuso); !errors.Is(err, context.Canceled) || b.voci(t) != nuovo {
			t.Errorf("%s, interrotto: %v, voci %q", nome, err, b.voci(t))
		}
		must(t, b.a.passo(ctx, "avvio", io.Discard))
		if b.numero(t) != "3" || b.voci(t) != inUso {
			t.Errorf("%s: negozio %s, voci %q", nome, b.numero(t), b.voci(t))
		}
	}
}

// Due ricambi insieme: si fanno uno dopo l'altro; un giro del timer che trova occupato non tocca niente.
func TestDueRicambiInsieme(t *testing.T) {
	ctx := context.Background()
	b := nuovoBanco(t)
	b.r.registro = io.Discard
	b.metti(t, "lucchetto", "")
	lucchetto := filepath.Join(b.dir, "lucchetto")
	var dentro, visti atomic.Int32
	esiti := make(chan error)
	for range 2 {
		go func() {
			esiti <- unoPerVolta(ctx, lucchetto, time.Minute, func(ctx context.Context) error {
				if dentro.Add(1) != 1 {
					return errors.New("due ricambi nello stesso momento")
				}
				defer dentro.Add(-1)
				visti.Add(1)
				if err := unoPerVolta(ctx, lucchetto, 0, func(context.Context) error { return nil }); !errors.Is(err, disco.ErrOccupata) {
					return fmt.Errorf("lucchetto preso due volte: %v", err)
				}
				return b.r.subito(ctx)
			})
		}()
	}
	must(t, errors.Join(<-esiti, <-esiti))
	if b.numero(t) != "3" || visti.Load() != 2 || b.voci(t) != inUso || !b.attiva() {
		t.Errorf("negozio %s, voci %q, attiva %v", b.numero(t), b.voci(t), b.attiva())
	}
	chiuso, fine := context.WithCancel(ctx)
	fine()
	libera, err := prendiLucchetto(lucchetto)
	must(t, err)
	defer libera()
	if err := unoPerVolta(chiuso, lucchetto, time.Minute, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("attesa interrotta: %v", err)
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
	if _, err := os.Lstat(b.a.in(segnoProva)); err == nil {
		t.Error("un negozio nato dopo un riavvio conta come un ricambio da ritentare")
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
		{"controllo", 1000, "da root"}, {"subito", 1000, "da root"}, {"avvio", 0, "mai root"}, {"passo svuota", 0, "mai root"},
		// Con l'utente giusto si ferma perché l'area non è montata: qui la demo non c'è.
		{"controllo", 0, "montaggio"}, {"subito", 0, "montaggio"}, {"avvio", 1000, "montaggio"}, {"passo svuota", 1000, "montaggio"}} {
		if err := comando(context.Background(), strings.Fields(c.args), c.uid, io.Discard); err == nil || !strings.Contains(err.Error(), c.vuole) {
			t.Errorf("%q con uid %d: %v", c.args, c.uid, err)
		}
	}
}

const figlioUcciso = "DEMO_RICAMBIO_UCCISO"

type scenario struct {
	prepara func(*testing.T, *banco)
	gira    func(context.Context, *banco) error
	// maiSenza: in ogni istante il negozio in uso è intero (falso a disco pieno, quando il vecchio si toglie prima).
	maiSenza bool
	// ammessi sono i negozi che possono restare dopo il controllo: mai un terzo quando uno dei primi due funziona.
	ammessi string
}

func ricambiaEBasta(ctx context.Context, b *banco) error { return b.r.ricambia(ctx, "prova") }

// aMetà prepara un ricambio ucciso dopo lo scambio: in uso c'è il numero 2, accanto l'1.
func aMetà(t *testing.T, b *banco) {
	ctx := context.Background()
	for _, p := range []string{"crea", "segna"} {
		must(t, b.a.passo(ctx, p, io.Discard))
	}
	must(t, b.r.ferma(ctx))
	must(t, b.a.passo(ctx, "scambia", io.Discard))
}

func controllaEBasta(ctx context.Context, b *banco) error { return b.r.controllo(ctx) }

var scenari = map[string]scenario{
	"normale":     {func(*testing.T, *banco) {}, ricambiaEBasta, true, "1 2"},
	"disco pieno": {func(t *testing.T, b *banco) { b.metti(t, "libero", "0") }, ricambiaEBasta, false, "1 2 3"},
	"il nuovo non risponde": {func(t *testing.T, b *banco) { b.metti(t, "rotto", "2") }, func(ctx context.Context, b *banco) error {
		if err := ricambiaEBasta(ctx, b); err == nil {
			return errors.New("doveva fallire")
		}
		return nil
	}, true, "1"},
	"ripresa": {aMetà, controllaEBasta, true, "2"},
	// Il nuovo è già in uso e non risponde: il vecchio, l'ultimo che funzionava, si ritrova.
	"ripresa col nuovo guasto": {func(t *testing.T, b *banco) { b.metti(t, "rotto", "2"); aMetà(t, b) }, controllaEBasta, true, "1"},
	// Nemmeno l'altro risponde: allora se ne crea uno.
	"ripresa con due guasti": {func(t *testing.T, b *banco) {
		b.metti(t, "rotto", "2")
		must(t, os.WriteFile(b.a.in(inUso, "media", "foto"), []byte("2"), 0o600))
		must(t, os.Remove(b.a.in(inUso, "visitatori")))
		aMetà(t, b)
	}, controllaEBasta, true, "3 4"},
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
	ctx, fine := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer fine()
	b.a.punto = func(string) {
		if manca == 0 && pezzi[3] == "TERM" {
			must(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
			<-ctx.Done()
		} else if manca == 0 {
			_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
			select {}
		}
		manca--
	}
	b.r.punto = b.a.punto
	err = scenari[pezzi[0]].gira(ctx, b)
	if pezzi[3] == "KILL" || ctx.Err() == nil {
		t.Fatalf("non ucciso: %v", err)
	}
	t.Logf("fermato con ordine: %v", err)
}

// SIGKILL, e SIGTERM a chi conduce, in ogni punto di ogni strada. Subito dopo, su una copia, l'avvio di serve trova un negozio intero, vecchio o nuovo;
// il controllo del timer riporta la demo accesa, che risponde e su uno dei negozi ammessi; un ricambio dopo non lascia resti. Fuori dalla cartella della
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
		if err := s.gira(ctx, b); err != nil {
			t.Fatalf("%s, senza interruzioni: %v", nome, err)
		}
		if len(visti) < 5 {
			t.Fatalf("%s: solo i punti %q", nome, visti)
		}
		for n := range 2 * len(visti) {
			i, segnale := n/2, []string{"KILL", "TERM"}[n%2]
			t.Run(fmt.Sprintf("%s/%d %s/%s", nome, i, visti[i], segnale), func(t *testing.T) {
				t.Parallel()
				b := nuovoBanco(t)
				spazioDiProva(b)
				s.prepara(t, b)
				vicino := impronta(t, filepath.Join(b.dir, "vicino"))
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFiglioUcciso$", "-test.v")
				cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%s|%d|%s|%s", figlioUcciso, nome, i, b.dir, segnale))
				out, err := cmd.CombinedOutput()
				var uscita *exec.ExitError
				if segnale == "TERM" {
					if err != nil {
						t.Fatalf("il figlio non si è fermato con ordine: %v\n%s", err, out)
					}
				} else if !errors.As(err, &uscita) || uscita.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
					t.Fatalf("il figlio non è stato ucciso: %v\n%s", err, out)
				}
				if s.maiSenza {
					b.numero(t)
				}
				copia := apriBanco(t.TempDir())
				must(t, os.CopyFS(copia.dir, os.DirFS(b.dir)))
				spazioDiProva(copia)
				must(t, copia.a.passo(ctx, "avvio", io.Discard))
				if n := copia.numero(t); s.maiSenza && n != "1" && n != "2" && !strings.Contains(s.ammessi, n) {
					t.Errorf("all'avvio il negozio è il %s, voluto il vecchio o il nuovo", n)
				}
				if err := b.r.controllo(ctx); err != nil {
					t.Fatalf("il controllo dopo: %v\n%s", err, b.log)
				}
				if n := b.numero(t); !slices.Contains(strings.Fields(s.ammessi), n) {
					t.Errorf("dopo il controllo il negozio è il %s, ammessi %s\n%s", n, s.ammessi, b.log)
				}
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
