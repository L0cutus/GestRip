package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/figlitest"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Voce OPS-22, in parte (senza segno «inventario:», vedi giornale_test.go).
// Il processo vero: gestrip serve con un giornale interrotto scrive il messaggio per il titolare su stderr, apre la
// pagina di blocco (slice 277) e con SIGTERM esce con 0; con una faccia che non si apre esce con 1, come prima della pagina.
// gestrip giornale stato dice lo stato ed esce con 0; risolvi con la parola sbagliata esce con 1 e lo dice.
func TestGiornaleProcessoVero(t *testing.T) {
	dati := t.TempDir()
	db := filepath.Join(dati, "gestrip.db")
	mettiGiornale(t, dati, interrottaAlPasso2)
	esegui := func(argomenti ...string) (string, int) {
		t.Helper()
		cmd, righe := figlio(t, nil, argomenti...)
		stderr, err := uscitaEntro(t, cmd, righe, tempoUscitaGiornale)
		var uscita *exec.ExitError
		switch {
		case err == nil:
			return stderr, 0
		case errors.As(err, &uscita):
			return stderr, uscita.ExitCode()
		}
		t.Fatal(err)
		return "", -1
	}
	occupata, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", portaLiberaServe(t))) // non effimera: quella la rifiuta un controllo prima
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = occupata.Close() }()
	e, codice := esegui("serve", "-senza-volume-cifrato", "-db", db, "-interna", "127.0.0.1:0", "-pubblica", occupata.Addr().String(),
		"-config", filepath.Join(dati, "manca.conf"))
	if codice != 1 || !strings.Contains(e, "GestRip non parte") || !strings.Contains(e, "gestrip giornale stato -db "+db) ||
		!strings.Contains(e, "la pagina di blocco non si può mostrare: faccia pubblica: listen") {
		t.Errorf("serve con il giornale interrotto e una porta occupata: uscita %d, stderr:\n%s", codice, e)
	}
	cmd, righe := figlio(t, nil, "serve", "-senza-volume-cifrato", "-db", db, "-interna", "127.0.0.1:0", "-pubblica", "127.0.0.1:0",
		"-config", filepath.Join(dati, "manca.conf"))
	var stderr strings.Builder
	scadenza := time.After(tempoUscitaGiornale)
	for aperta := false; !aperta; {
		select {
		case r, ok := <-righe:
			if !ok {
				t.Fatalf("serve è uscito senza mostrare la pagina:\n%s", stderr.String())
			}
			stderr.WriteString(r + "\n")
			aperta = strings.Contains(r, "mostro la pagina di blocco")
		case <-scadenza:
			t.Fatalf("la pagina di blocco non si apre:\n%s", stderr.String())
		}
	}
	must(t, cmd.Process.Signal(syscall.SIGTERM))
	err = aspettaFine(cmd, righe, &stderr, tempoDelloStop)
	e = stderr.String()
	if prima, _, _ := strings.Cut(e, "mostro la pagina di blocco"); err != nil || !strings.Contains(prima, "GestRip non parte") ||
		!strings.Contains(prima, "gestrip giornale stato -db "+db) {
		t.Errorf("pagina di blocco: %v, stderr:\n%s", err, e)
	}
	if strings.Contains(e, "in ascolto") {
		t.Error("serve ha aperto le facce vere")
	}
	if _, codice := esegui("giornale", "stato", "-db", db); codice != 0 {
		t.Errorf("giornale stato: uscita %d", codice)
	}
	e, codice = esegui("giornale", "risolvi", "-conferma", "risolto", "-db", db)
	if codice != 1 || !strings.Contains(e, "RISOLTO") || !strings.Contains(e, "non ho fatto niente") {
		t.Errorf("risolvi con la parola sbagliata: uscita %d, stderr:\n%s", codice, e)
	}
	if _, codice := esegui("giornale", "boh"); codice != 2 {
		t.Errorf("azione sconosciuta: uscita %d", codice)
	}
	if let := giornale.Leggi(dati); let.Stato != giornale.Interrotta {
		t.Errorf("il giornale è cambiato: %v", let.Stato)
	}
}

// tieniGiornale è il figlio che prende il lucchetto delle operazioni di dati, lo scrive su stderr e lo tiene finché lo
// stdin non finisce.
func tieniGiornale(dati string) int {
	l, err := giornale.Prendi(dati)
	if err != nil {
		fmt.Fprintln(os.Stderr, "errore:", err)
		return 1
	}
	fmt.Fprintln(os.Stderr, "preso")
	_, _ = io.Copy(io.Discard, os.Stdin)
	_ = l.Rilascia()
	return 0
}

// serve con un'operazione in corso (un altro processo tiene il lucchetto e il giornale non ha esito) non parte, esce
// con 1 e dice di aspettare e riprovare; finito il processo, il giornale è «interrotta» e serve resta fermo.
func TestServeConOperazioneInCorso(t *testing.T) {
	dati := t.TempDir()
	db := filepath.Join(dati, "gestrip.db")
	mettiGiornale(t, dati, interrottaAlPasso2)
	r, w := io.Pipe()
	tiene, righe := figlioCon(t, func(c *exec.Cmd) { c.Stdin = r }, []string{"GESTRIP_TEST_TIENI_GIORNALE=" + dati})
	t.Cleanup(func() { _ = w.Close() }) // se il test cade prima, il figlio esce da solo (gira prima del Cleanup di figlitest)
	select {
	case riga := <-righe:
		if riga != "preso" {
			t.Fatalf("il figlio non ha preso il lucchetto: %q", riga)
		}
	case <-time.After(tempoUscitaGiornale):
		t.Fatalf("il figlio non ha preso il lucchetto entro %v", tempoUscitaGiornale)
	}
	cmd, righeServe := figlio(t, nil, "serve", "-senza-volume-cifrato", "-db", db, "-interna", "127.0.0.1:0", "-pubblica", "127.0.0.1:0")
	testo, err := uscitaEntro(t, cmd, righeServe, tempoUscitaGiornale)
	var uscita *exec.ExitError
	if !errors.As(err, &uscita) || uscita.ExitCode() != 1 {
		t.Errorf("serve con l'operazione in corso: %v, attesa l'uscita 1", err)
	}
	for _, s := range []string{"in questo momento è in corso", "Aspetta qualche minuto (per esempio 10 minuti) e riprova.",
		"passo 2 di 3", "Non cancellare né spostare file nella cartella di GestRip.", "gestrip giornale stato -db " + db} {
		if !strings.Contains(testo, s) {
			t.Errorf("manca %q in:\n%s", s, testo)
		}
	}
	_ = w.Close()
	if err := tiene.Wait(); err != nil {
		t.Fatal(err)
	}
	if let := giornale.Leggi(dati); let.Stato != giornale.Interrotta {
		t.Errorf("dopo il figlio: %v", let.Stato)
	}
}

// tempoUscitaGiornale è quanto un figlio di questi test ha per uscire: serve fermo dal giornale esce subito.
var tempoUscitaGiornale = 30 * time.Second

// uscitaEntro legge lo stderr del figlio fino alla fine e ne aspetta l'uscita, entro tempo. Se il figlio non esce
// (per esempio serve che parte per una regressione invece di fermarsi), SIGKILL al suo gruppo e il test cade con un
// messaggio chiaro, invece di restare appeso.
func uscitaEntro(t *testing.T, cmd *figlitest.Figlio, righe <-chan string, tempo time.Duration) (string, error) {
	t.Helper()
	var b strings.Builder
	scadenza := time.After(tempo)
	for {
		select {
		case r, ok := <-righe:
			if ok {
				b.WriteString(r + "\n")
				continue
			}
			return b.String(), cmd.Wait()
		case <-scadenza:
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Wait() // ucciso: l'esito non conta
			t.Fatalf("il figlio %v non è uscito entro %v (serve è partito invece di fermarsi?); ucciso con SIGKILL. "+
				"stderr finora:\n%s", cmd.Args[1:], tempo, b.String())
			return "", nil
		}
	}
}
