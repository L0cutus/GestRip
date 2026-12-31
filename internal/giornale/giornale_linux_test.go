package giornale

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/figlitest"
)

// TestMain: con GIORNALE_TEST_FIGLIO il binario dei test fa da processo figlio (vedi figlioGiornale).
func TestMain(m *testing.M) {
	if azione := os.Getenv("GIORNALE_TEST_FIGLIO"); azione != "" {
		os.Exit(figlioGiornale(azione, os.Getenv("GIORNALE_TEST_DATI")))
	}
	os.Exit(m.Run())
}

// figlioGiornale è il processo figlio dei test. «operazione»: prende il lucchetto, scrive l'intenzione e i passi 1 e
// 2, scrive «pronto» e aspetta per sempre (lo uccide il test). «lucchetto»: prova a prendere il lucchetto e scrive
// «preso» o «occupato»; se l'ha preso lo tiene finché lo stdin non finisce.
func figlioGiornale(azione, dati string) int {
	switch azione {
	case "operazione":
		l, err := Prendi(dati)
		if err != nil {
			fmt.Println("errore:", err)
			return 1
		}
		op, err := Inizia(l, clock.Sistema{}, "aggiornamento", "1.4.0", "1.5.0", []string{"backup", "cambio di versione", "riavvio"})
		if err == nil {
			err = op.Passo(1)
		}
		if err == nil {
			err = op.Passo(2)
		}
		if err != nil {
			fmt.Println("errore:", err)
			return 1
		}
		fmt.Println("pronto")
		select {}
	case "lucchetto":
		l, err := Prendi(dati)
		switch {
		case errors.Is(err, ErrOccupato):
			fmt.Println("occupato")
			return 0
		case err != nil:
			fmt.Println("errore:", err)
			return 1
		}
		fmt.Println("preso")
		_, _ = io.Copy(io.Discard, os.Stdin)
		_ = l.Rilascia()
		return 0
	}
	return 3
}

// avviaFiglio avvia il figlio con l'azione e dà la prima riga che scrive.
func avviaFiglio(t *testing.T, azione, dati string, stdin io.Reader) (*figlitest.Figlio, <-chan string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "GIORNALE_TEST_FIGLIO="+azione, "GIORNALE_TEST_DATI="+dati)
	cmd.Stdin = stdin
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	f := figlitest.Avvia(t, cmd)
	righe := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(out)
		if sc.Scan() {
			righe <- sc.Text()
		}
		close(righe)
		_, _ = io.Copy(io.Discard, out)
	}()
	return f, righe
}

func rigaEntro(t *testing.T, righe <-chan string) string {
	t.Helper()
	select {
	case r := <-righe:
		return r
	case <-time.After(30 * time.Second):
		t.Fatal("il figlio non ha scritto niente")
	}
	return ""
}

// inventario: OPS-22
// Blackout simulato con SIGKILL: il figlio tiene il lucchetto e ha scritto l'intenzione e il passo 2. Finché vive chi
// legge vede «in corso» e il lucchetto è occupato; ucciso, il kernel libera il lucchetto e il giornale resta
// «interrotta» al passo 2, che ferma. Il lucchetto si riprende.
func TestSIGKILLConIlLucchetto(t *testing.T) {
	dati := t.TempDir()
	f, righe := avviaFiglio(t, "operazione", dati, nil)
	if r := rigaEntro(t, righe); r != "pronto" {
		t.Fatalf("figlio: %q", r)
	}
	if let := Leggi(dati); let.Stato != InCorso || !let.Stato.Fermo() {
		t.Errorf("figlio vivo: %v", let.Stato)
	}
	if _, err := Prendi(dati); !errors.Is(err, ErrOccupato) {
		t.Errorf("lucchetto con il figlio vivo: %v", err)
	}
	if err := f.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = f.Wait()
	let := Leggi(dati)
	if let.Stato != Interrotta || !let.Stato.Fermo() || let.Reg == nil || let.Reg.Passo != 2 || let.Reg.Operazione != "aggiornamento" {
		t.Fatalf("dopo SIGKILL: %+v", let)
	}
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal("lucchetto non liberato dopo SIGKILL:", err)
	}
	_ = l.Rilascia()
	if let := Leggi(dati); let.Stato != Interrotta {
		t.Errorf("riprendere il lucchetto ha cambiato lo stato: %v", let.Stato)
	}
}

// inventario: OPS-22
// I due fsync di giornale.json (non quelli dello storico che scrive Risolvi) si fanno e il loro errore si vede. Il file: il temporaneo diventa una pipe, dove fsync non si
// può fare, e il giornale resta quello di prima. La cartella: dopo la rinomina al suo posto c'è /proc/self, dove fsync non si
// può fare, e l'operazione non dice «fatto».
func TestFsyncDelGiornale(t *testing.T) {
	inizia := func(t *testing.T) (string, *Operazione) {
		dati := filepath.Join(t.TempDir(), "dati")
		if err := os.Mkdir(dati, 0o700); err != nil {
			t.Fatal(err)
		}
		l, err := Prendi(dati)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Rilascia() })
		op, err := Inizia(l, clock.NuovoFinto(oraProva), "aggiornamento", "1", "2", []string{"a", "b"})
		if err != nil {
			t.Fatal(err)
		}
		return dati, op
	}
	t.Run("file", func(t *testing.T) {
		dati, op := inizia(t)
		prima, _ := os.ReadFile(filepath.Join(dati, NomeGiornale))
		scritto := scriviDati
		sostituisci(t, &scriviDati, func(f *os.File, b []byte) error {
			if err := scritto(f, b); err != nil {
				return err
			}
			var tubo [2]int
			if err := unix.Pipe2(tubo[:], unix.O_CLOEXEC); err != nil {
				return err
			}
			defer func() { _ = unix.Close(tubo[0]); _ = unix.Close(tubo[1]) }()
			return unix.Dup3(tubo[1], int(f.Fd()), unix.O_CLOEXEC)
		})
		if err := op.Passo(1); !errors.Is(err, syscall.EINVAL) || !strings.Contains(err.Error(), "(fsync)") {
			t.Errorf("fsync del file: %v", err)
		}
		if dopo, _ := os.ReadFile(filepath.Join(dati, NomeGiornale)); !bytes.Equal(prima, dopo) {
			t.Error("giornale cambiato senza l'fsync del file")
		}
	})
	t.Run("cartella", func(t *testing.T) {
		dati, op := inizia(t)
		vera := dati + ".vera"
		sostituisci(t, &rinomina, func(da, a string) error {
			return errors.Join(os.Rename(da, a), os.Rename(dati, vera), os.Symlink("/proc/self", dati))
		})
		t.Cleanup(func() { _ = os.Remove(dati); _ = os.Rename(vera, dati) })
		if err := op.Passo(1); !errors.Is(err, syscall.EINVAL) || !strings.Contains(err.Error(), "fsync della cartella") {
			t.Errorf("fsync della cartella: %v", err)
		}
	})
}

// inventario: OPS-22
// Più processi chiedono il lucchetto insieme: uno solo lo prende, gli altri escono subito con «occupato», senza
// aspettare che il primo finisca.
func TestLucchettoFraProcessi(t *testing.T) {
	dati := t.TempDir()
	const n = 4
	type figlioAperto struct {
		f     *figlitest.Figlio
		righe <-chan string
		w     *io.PipeWriter
	}
	var figli []figlioAperto
	for range n {
		r, w := io.Pipe()
		f, righe := avviaFiglio(t, "lucchetto", dati, r)
		figli = append(figli, figlioAperto{f, righe, w})
	}
	presi, occupati := 0, 0
	for _, fa := range figli {
		switch r := rigaEntro(t, fa.righe); r {
		case "preso":
			presi++
		case "occupato":
			occupati++
		default:
			t.Errorf("figlio: %q", r)
		}
	}
	if presi != 1 || occupati != n-1 {
		t.Errorf("presi %d, occupati %d", presi, occupati)
	}
	for _, fa := range figli {
		_ = fa.w.Close()
		if err := fa.f.Wait(); err != nil {
			t.Errorf("figlio: %v", err)
		}
	}
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal("lucchetto dopo i figli:", err)
	}
	_ = l.Rilascia()
}

// Un giornale.json che è una FIFO (o una cartella, o un collegamento) è illeggibile perché non è un file normale, e
// Leggi lo dice subito: non lo apre, quindi non resta appeso ad aspettare chi scrive dall'altra parte della FIFO.
func TestGiornaleFIFOECartellaNonFileNormale(t *testing.T) {
	fifo := t.TempDir()
	percorso := filepath.Join(fifo, NomeGiornale)
	if err := unix.Mkfifo(percorso, 0o600); err != nil {
		t.Fatal(err)
	}
	fatto := make(chan Lettura, 1)
	go func() { fatto <- Leggi(fifo) }()
	var let Lettura
	select {
	case let = <-fatto:
	case <-time.After(5 * time.Second):
		// Sblocca la lettura appesa (apre la FIFO dall'altra parte), così il test non lascia una goroutine ferma.
		if w, err := os.OpenFile(percorso, os.O_WRONLY|unix.O_NONBLOCK, 0); err == nil {
			_ = w.Close()
		}
		<-fatto
		t.Fatal("Leggi su una FIFO è rimasta appesa: ha aperto un file che non è normale")
	}
	cartella := t.TempDir()
	if err := os.Mkdir(filepath.Join(cartella, NomeGiornale), 0o700); err != nil {
		t.Fatal(err)
	}
	collegamento := t.TempDir()
	vero := filepath.Join(t.TempDir(), "altrove.json")
	if err := os.WriteFile(vero, []byte(registrazioneJSON(t, nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(vero, filepath.Join(collegamento, NomeGiornale)); err != nil {
		t.Fatal(err)
	}
	for nome, l := range map[string]Lettura{"FIFO": let, "cartella": Leggi(cartella), "collegamento": Leggi(collegamento)} {
		if l.Stato != Illeggibile || !strings.Contains(l.Problema, "non è un file normale") {
			t.Errorf("%s: stato %v, problema %q", nome, l.Stato, l.Problema)
		}
	}
}

// Inizia e Risolvi con un lucchetto preso e poi rilasciato rifiutano: il giornale resta identico byte per byte e
// non nasce nessuno storico.
func TestLucchettoRilasciatoNonScrive(t *testing.T) {
	casi := []struct {
		nome      string
		contenuto string
		fa        func(*Lucchetto) error
	}{
		{"Inizia", registrazioneJSON(t, nil), func(l *Lucchetto) error {
			_, err := Inizia(l, clock.NuovoFinto(oraProva), "aggiornamento", "1.5.0", "1.6.0", []string{"backup"})
			return err
		}},
		{"Risolvi", registrazioneJSON(t, inCorso), func(l *Lucchetto) error {
			_, err := Risolvi(l, clock.NuovoFinto(oraProva), "controllato")
			return err
		}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dati := t.TempDir()
			scriviGrezzo(t, dati, c.contenuto)
			l, err := Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			if err := l.Rilascia(); err != nil {
				t.Fatal(err)
			}
			if err := c.fa(l); !errors.Is(err, errSenzaLucchetto) {
				t.Errorf("con il lucchetto rilasciato: %v", err)
			}
			b, err := os.ReadFile(filepath.Join(dati, NomeGiornale))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(b, []byte(c.contenuto)) {
				t.Errorf("giornale cambiato:\n%s", b)
			}
			if s := storici(t, dati); len(s) != 0 {
				t.Errorf("storici creati: %v", s)
			}
		})
	}
}

// Il file del lucchetto non si prende mai attraverso un collegamento: Prendi rifiuta e non crea né blocca il file a
// cui punta.
func TestLucchettoCollegamento(t *testing.T) {
	for _, esiste := range []bool{false, true} {
		dati := t.TempDir()
		bersaglio := filepath.Join(t.TempDir(), "bersaglio")
		if esiste {
			if err := os.WriteFile(bersaglio, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(bersaglio, filepath.Join(dati, NomeLucchetto)); err != nil {
			t.Fatal(err)
		}
		l, err := Prendi(dati)
		if err == nil {
			_ = l.Rilascia()
			t.Errorf("bersaglio esistente %v: lucchetto preso attraverso un collegamento", esiste)
		}
		if _, err := os.Lstat(bersaglio); !esiste && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("il bersaglio del collegamento è stato creato: %v", err)
		}
	}
}

// apriSenzaSeguire non segue un collegamento (quello scambiato fra Lstat e l'apertura): ELOOP.
func TestLeggiApriSenzaSeguireCollegamento(t *testing.T) {
	dir := t.TempDir()
	vero := filepath.Join(dir, "vero.json")
	if err := os.WriteFile(vero, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, NomeGiornale)
	if err := os.Symlink(vero, link); err != nil {
		t.Fatal(err)
	}
	f, err := apriSenzaSeguire(link)
	if err == nil {
		_ = f.Close()
	}
	if !errors.Is(err, unix.ELOOP) {
		t.Errorf("apriSenzaSeguire su un collegamento: %v, atteso ELOOP", err)
	}
}
