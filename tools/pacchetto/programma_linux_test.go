package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Il programma vero (D-213): si compilano tools/pacchetto (normale e, per la sola chiave-nuova, con il tag
// pacchettotest che spegne il controllo «rimovibile») e cmd/gestrip con la versione 1.0.0, e si lanciano come processi
// con la password scritta su un terminale finto (pty di Linux, aperto con /dev/ptmx e le ioctl di x/sys/unix). Usa la
// cifratura vera di minisign (scrypt con 1 GiB di memoria), quindi niente t.Parallel.

// compila costruisce un pacchetto del modulo nel file dato.
func compila(t *testing.T, uscita string, argomenti ...string) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"build", "-o", uscita}, argomenti...)...)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-tags=nodynamic")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %v: %v\n%s", argomenti, err, out)
	}
}

// apriPty apre un terminale finto: il lato padrone (per il test) e il lato schiavo (lo stdin del figlio).
func apriPty(t *testing.T) (padrone, schiavo *os.File) {
	t.Helper()
	p, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("niente /dev/ptmx:", err)
	}
	if err := unix.IoctlSetPointerInt(int(p.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(int(p.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	s, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close(); _ = s.Close() })
	return p, s
}

type esito struct {
	codice      int
	out, errore string
	terminale   string // quello che il figlio ha scritto sul terminale (eco e, se sul pty, lo stdout)
	ecoAccesa   bool   // l'eco del terminale dopo l'uscita
}

// opzioniLancio dice come lanciare: password da scrivere alle domande (nil: stdin è /dev/null), stdout sul terminale,
// segnale da mandare alla domanda numero segnaleAlla (da 1) invece di rispondere.
type opzioniLancio struct {
	password     []string
	stdoutSulPty bool
	segnale      os.Signal
	segnaleAlla  int
}

// lanciaConPty esegue il binario con lo stdin su un pty e scrive le password quando il programma le chiede (la
// domanda arriva su stderr), solo dopo che il programma ha spento l'eco (o dopo un secondo, così un programma che
// non la spegne si vede dall'eco). Raccoglie quello che il figlio scrive sul terminale.
func lanciaConPty(t *testing.T, binario string, o opzioniLancio, argomenti ...string) esito {
	t.Helper()
	cmd := exec.Command(binario, argomenti...)
	var out bytes.Buffer
	cmd.Stdout = &out
	letto, scrittoErr := io.Pipe()
	var errore bytes.Buffer
	cmd.Stderr = io.MultiWriter(&errore, scrittoErr)
	var (
		padrone, schiavo *os.File
		muTerm           sync.Mutex
		terminale        bytes.Buffer
	)
	if o.password != nil {
		padrone, schiavo = apriPty(t)
		cmd.Stdin = schiavo
		if o.stdoutSulPty {
			cmd.Stdout = schiavo
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := padrone.Read(buf)
				muTerm.Lock()
				terminale.Write(buf[:n])
				muTerm.Unlock()
				if err != nil {
					return
				}
			}
		}()
	}
	ecoSpenta := func() bool {
		tio, err := unix.IoctlGetTermios(int(schiavo.Fd()), unix.TCGETS)
		return err == nil && tio.Lflag&unix.ECHO == 0
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	domande := make(chan struct{}, 8)
	go func() {
		buf := make([]byte, 4096)
		var visto string
		for {
			n, err := letto.Read(buf)
			visto += string(buf[:n])
			for strings.Contains(visto, "assword") && strings.Contains(visto[strings.Index(visto, "assword"):], ": ") {
				i := strings.Index(visto, "assword")
				visto = visto[i+len("assword"):]
				select {
				case domande <- struct{}{}:
				default:
				}
			}
			if err != nil {
				return
			}
		}
	}()
	fatto := make(chan error, 1)
	go func() { fatto <- cmd.Wait(); _ = scrittoErr.Close() }()
	scaduto := time.After(2 * time.Minute)
	resta := o.password
	numero := 0
	for {
		select {
		case <-domande:
			numero++
			if len(resta) == 0 && o.segnale == nil {
				continue
			}
			for limite := time.Now().Add(time.Second); !ecoSpenta() && time.Now().Before(limite); {
				time.Sleep(10 * time.Millisecond)
			}
			if o.segnale != nil && numero == o.segnaleAlla {
				if err := cmd.Process.Signal(o.segnale); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if len(resta) == 0 {
				continue
			}
			if _, err := padrone.Write([]byte(resta[0] + "\n")); err != nil {
				t.Fatal(err)
			}
			resta = resta[1:]
		case err := <-fatto:
			e := esito{out: out.String(), errore: errore.String()}
			if padrone != nil {
				time.Sleep(100 * time.Millisecond) // l'ultima eco
				muTerm.Lock()
				e.terminale = terminale.String()
				muTerm.Unlock()
				e.ecoAccesa = !ecoSpenta()
			}
			var u *exec.ExitError
			switch {
			case err == nil:
				return e
			case errors.As(err, &u):
				e.codice = u.ExitCode()
				return e
			}
			t.Fatal(err)
		case <-scaduto:
			_ = cmd.Process.Kill()
			t.Fatalf("%v: non finisce; stderr %q", argomenti, errore.String())
		}
	}
}

// controllaTerminale: la password non è comparsa sul terminale e l'eco è tornata accesa.
func controllaTerminale(t *testing.T, cosa string, e esito) {
	t.Helper()
	if strings.Contains(e.terminale, passwordFinta) || strings.Contains(e.terminale, "sbagliata-ma-lunga") {
		t.Errorf("%s: la password è comparsa sul terminale: %q", cosa, e.terminale)
	}
	if !e.ecoAccesa {
		t.Errorf("%s: dopo l'uscita l'eco del terminale è spenta", cosa)
	}
}

func TestProgrammaVero(t *testing.T) {
	if testing.Short() {
		t.Skip("compila tre programmi e usa scrypt vero")
	}
	bin := t.TempDir()
	prova := filepath.Join(bin, "pacchetto-prova")
	normale := filepath.Join(bin, "pacchetto")
	gestrip := filepath.Join(bin, "gestrip")
	compila(t, prova, "-tags=nodynamic,pacchettotest", "./tools/pacchetto")
	compila(t, normale, "./tools/pacchetto")
	compila(t, gestrip, "-ldflags=-X github.com/L0cutus/gestrip/internal/versione.Versione=1.0.0", "./cmd/gestrip")

	lavoro := t.TempDir()
	chiavetta := filepath.Join(lavoro, "chiavetta", "gestrip-firma")
	if err := os.Mkdir(filepath.Dir(chiavetta), 0o755); err != nil {
		t.Fatal(err)
	}
	pw2 := []string{passwordFinta, passwordFinta}

	// Il binario normale rifiuta una cartella che non sta su una chiavetta, prima di chiedere la password.
	e := lanciaConPty(t, normale, opzioniLancio{password: pw2, stdoutSulPty: true}, "chiave-nuova", "-out", chiavetta)
	if e.codice != 1 || !strings.Contains(e.errore, "rimovibile") || strings.Contains(e.errore, "assword") {
		t.Fatalf("binario normale su una cartella non rimovibile: %+v", e)
	}
	if _, err := os.Lstat(chiavetta); err == nil {
		t.Fatal("il binario normale ha creato la cartella")
	}
	if b, err := os.ReadFile(normale); err != nil || bytes.Contains(b, []byte("BINARIO DI PROVA")) {
		t.Fatalf("il binario normale contiene il codice di prova (%v)", err)
	}

	// chiave-nuova con lo stdout fuori dal terminale: rifiuto, niente scritto.
	if e := lanciaConPty(t, prova, opzioniLancio{password: pw2}, "chiave-nuova", "-out", chiavetta); e.codice != 1 ||
		!strings.Contains(e.errore, "l'uscita non è un terminale") {
		t.Fatalf("chiave-nuova con stdout in un file: %+v", e)
	}
	// Un segnale alla seconda domanda: uscita 1, eco riaccesa, niente scritto.
	e = lanciaConPty(t, prova, opzioniLancio{password: pw2[:1], stdoutSulPty: true, segnale: os.Interrupt, segnaleAlla: 2}, "chiave-nuova", "-out", chiavetta)
	if e.codice != 1 || !strings.Contains(e.errore, "pacchetto: interrotto") {
		t.Fatalf("chiave-nuova interrotta: %+v", e)
	}
	controllaTerminale(t, "chiave-nuova interrotta", e)
	if _, err := os.Lstat(chiavetta); err == nil {
		t.Fatal("chiave-nuova interrotta ha creato la cartella")
	}

	// chiave-nuova con il binario di prova, la password due volte sul terminale, lo stdout sul terminale.
	e = lanciaConPty(t, prova, opzioniLancio{password: pw2, stdoutSulPty: true}, "chiave-nuova", "-out", chiavetta)
	if e.codice != 0 || !strings.Contains(e.terminale, "Key id: ") || !strings.Contains(e.errore, "BINARIO DI PROVA") {
		t.Fatalf("chiave-nuova: %+v", e)
	}
	controllaTerminale(t, "chiave-nuova", e)
	privata, pubblica := filepath.Join(chiavetta, NomePrivata), filepath.Join(chiavetta, NomePubblica)
	testoPriv, err := os.ReadFile(privata)
	if err != nil {
		t.Fatal(err)
	}
	// Sul terminale le righe finiscono con \r\n.
	if !strings.Contains(strings.ReplaceAll(e.terminale, "\r\n", "\n"), string(testoPriv)) || strings.Contains(e.errore, passwordFinta) {
		t.Fatal("la stampa per la carta non ha la privata cifrata, o mostra la password")
	}
	if voci, _ := os.ReadDir(chiavetta); len(voci) != 2 {
		t.Fatalf("sulla chiavetta: %v", voci)
	}
	// Una seconda volta: i file ci sono già, non si sovrascrivono.
	if e := lanciaConPty(t, prova, opzioniLancio{password: pw2, stdoutSulPty: true}, "chiave-nuova", "-out", chiavetta); e.codice != 1 || !strings.Contains(e.errore, "esiste già") {
		t.Fatalf("seconda chiave-nuova: %+v", e)
	}

	// crea con il binario normale.
	da := filepath.Join(lavoro, "preparata")
	scrivi(t, filepath.Join(da, "bin", "gestrip"), "binario finto\n", 0o755)
	scrivi(t, filepath.Join(da, "LEGGIMI.txt"), "ciao\n", 0o644)
	pkg := filepath.Join(lavoro, "gestrip-1.1.0")
	crea := []string{"crea", "-versione", "1.1.0", "-da", da, "-chiave", privata, "-out", pkg}
	accanto := func(cosa string) {
		t.Helper()
		voci, _ := os.ReadDir(lavoro)
		var nomi []string
		for _, v := range voci {
			nomi = append(nomi, v.Name())
		}
		if !slices.Equal(nomi, []string{"chiavetta", "preparata"}) && !slices.Equal(nomi, []string{"chiavetta", "gestrip-1.1.0", "preparata"}) {
			t.Fatalf("%s: nella cartella di lavoro %v", cosa, nomi)
		}
	}
	if e := lanciaConPty(t, normale, opzioniLancio{}, crea...); e.codice != 1 || !strings.Contains(e.errore, "la password si scrive solo dal terminale") {
		t.Fatalf("crea senza terminale: %+v", e)
	}
	accanto("crea senza terminale")
	e = lanciaConPty(t, normale, opzioniLancio{password: []string{"sbagliata-ma-lunga"}}, crea...)
	if e.codice != 1 || !strings.Contains(e.errore, "password sbagliata") {
		t.Fatalf("crea con la password sbagliata: %+v", e)
	}
	controllaTerminale(t, "crea con la password sbagliata", e)
	accanto("crea con la password sbagliata")
	// Un segnale mentre chiede la password (la copia è già fatta): uscita 1, eco riaccesa, temporanea tolta.
	e = lanciaConPty(t, normale, opzioniLancio{password: []string{}, segnale: syscall.SIGTERM, segnaleAlla: 1}, crea...)
	if e.codice != 1 || !strings.Contains(e.errore, "pacchetto: interrotto") {
		t.Fatalf("crea interrotta: %+v", e)
	}
	controllaTerminale(t, "crea interrotta", e)
	accanto("crea interrotta")
	e = lanciaConPty(t, normale, opzioniLancio{password: []string{passwordFinta}}, crea...)
	if e.codice != 0 {
		t.Fatalf("crea: %+v", e)
	}
	controllaTerminale(t, "crea", e)
	accanto("crea")

	// verifica con la chiave data: 0; con la stessa versione del programma: 1.
	if e := lanciaConPty(t, normale, opzioniLancio{}, "verifica", "-chiave-pubblica", pubblica, "-versione-programma", "1.0.0", pkg); e.codice != 0 ||
		!strings.Contains(e.out, "Pacchetto 1.1.0, canale stabile, 2 file") {
		t.Fatalf("verifica: %+v", e)
	}
	if e := lanciaConPty(t, normale, opzioniLancio{}, "verifica", "-chiave-pubblica", pubblica, "-versione-programma", "1.1.0", pkg); e.codice != 1 {
		t.Fatalf("verifica stessa versione: %+v", e)
	}

	// gestrip vero: le sue chiavi incorporate sono vuote, lo stesso pacchetto si rifiuta.
	g := lanciaConPty(t, gestrip, opzioniLancio{}, "verifica-pacchetto", pkg)
	if g.codice != 1 || g.errore != "gestrip: pacchetto rifiutato: nessuna chiave di firma nel programma: aggiornamenti disattivati\n" {
		t.Fatalf("gestrip verifica-pacchetto: %+v", g)
	}
	if v := lanciaConPty(t, gestrip, opzioniLancio{}, "versione"); v.codice != 0 || v.out != "1.0.0\nsa: torna-indietro-1\nsa: torna-indietro-2\n" {
		t.Fatalf("gestrip versione: %+v", v)
	}
}
