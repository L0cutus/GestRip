package sidecar

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// conPid è il figlio finto nel modo dato che scrive il suo pid in un file: dà il comando e il file.
func conPid(t *testing.T, modo string) (Comando, string) {
	t.Helper()
	c := finto(t, modo)
	f := filepath.Join(t.TempDir(), "pid")
	c.Ambiente = []string{"GESTRIP_TEST_PID=" + f}
	return c, f
}

// pidScritto aspetta il pid scritto dal figlio finto.
func pidScritto(t *testing.T, f string) int {
	t.Helper()
	var pid int
	aspettaChe(t, "il pid del figlio", func() bool {
		b, err := os.ReadFile(f)
		if err != nil || len(b) == 0 {
			return false
		}
		pid, err = strconv.Atoi(string(b))
		return err == nil
	})
	return pid
}

// tempiUnaVolta: avvio corto, controlli fitti, arresto breve.
var tempiUnaVolta = Tempi{Avvio: 800 * time.Millisecond, PassoAvvio: 10 * time.Millisecond, Risposta: time.Second, Arresto: time.Second}

// Il figlio pronto: Vivo, la prima Ferma dice che era vivo, la seconda no; dopo non resta niente.
func TestAvviaUnaVoltaPronto(t *testing.T) {
	c, f := conPid(t, "sano")
	p, errNice, err := AvviaUnaVolta(context.Background(), c, tempiUnaVolta, 0)
	if err != nil || errNice != nil {
		t.Fatal(err, errNice)
	}
	pid := pidScritto(t, f)
	if p.Pid() != pid || !p.Vivo() {
		t.Errorf("pid %d (scritto %d), vivo %v", p.Pid(), pid, p.Vivo())
	}
	if !p.Ferma() || p.Ferma() || p.Vivo() {
		t.Error("Ferma: la prima deve dire vivo, la seconda no; dopo non è più vivo")
	}
	aspettaMorto(t, pid)
}

// Un figlio che ascolta anche fuori da 127.0.0.1 dà 200 alla salute ma non è «suo»: mai pronto, errore entro il tempo
// d'avvio e figlio fermato (revisione della 205, punto 17).
func TestAvviaUnaVoltaAscoltoOvunque(t *testing.T) {
	c, f := conPid(t, "ovunque")
	p, _, err := AvviaUnaVolta(context.Background(), c, tempiUnaVolta, 0)
	if p != nil || err == nil || err.Error() != "il server non è pronto entro 800ms" {
		t.Errorf("%v %v", p, err)
	}
	aspettaMorto(t, pidScritto(t, f))
}

// Un contesto annullato durante l'avvio (figlio mai pronto, tempo d'avvio lungo) torna subito con context.Canceled
// e il figlio fermato (revisione della 205, punto 18).
func TestAvviaUnaVoltaContestoAnnullato(t *testing.T) {
	c, f := conPid(t, "muto")
	tm := tempiUnaVolta
	tm.Avvio = time.Minute
	ctx, annulla := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, annulla)
	inizio := time.Now()
	p, _, err := AvviaUnaVolta(ctx, c, tm, 0)
	if p != nil || !errors.Is(err, context.Canceled) || time.Since(inizio) > 5*time.Second {
		t.Errorf("%v %v dopo %v", p, err, time.Since(inizio))
	}
	aspettaMorto(t, pidScritto(t, f))
}

// Una porta già occupata su 127.0.0.1 dà ErrPortaOccupata senza avviare il figlio.
func TestAvviaUnaVoltaPortaOccupata(t *testing.T) {
	c, f := conPid(t, "sano")
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(c.Porta))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	p, _, err := AvviaUnaVolta(context.Background(), c, tempiUnaVolta, 0)
	if p != nil || !errors.Is(err, ErrPortaOccupata) {
		t.Errorf("%v %v", p, err)
	}
	time.Sleep(200 * time.Millisecond) // un figlio partito per sbaglio avrebbe già scritto il pid
	if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("il figlio è partito: %v", err)
	}
}

// Un figlio uscito da solo: Ferma dice che non era vivo, anche la seconda volta (revisione della 205, punto 20).
func TestFermaFiglioUscitoDaSolo(t *testing.T) {
	f, _, err := avviaCon(Comando{Nome: "prova", Programma: os.Args[0], Argomenti: []string{"sidecar-finto", "mai", "0"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	<-f.uscito
	p := &Processo{f: f, arresto: time.Second}
	if p.Vivo() || p.Ferma() || p.Ferma() {
		t.Error("un figlio uscito da solo non è vivo e Ferma non lo dice vivo")
	}
}

// morto: uno zombie (avviato e non ancora raccolto) e un pid che non c'è sono morti, il processo dei test no; Vivo
// di un figlio zombie non ancora raccolto è falso (revisione della 205, punti 19, 21, 22).
func TestMorto(t *testing.T) {
	cmd := exec.Command(os.Args[0], "sidecar-finto", "mai", "0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	aspettaChe(t, "lo zombie", func() bool { stato, _, ok := statDi(pid); return ok && stato == 'Z' })
	if !morto(pid) {
		t.Error("uno zombie non è morto")
	}
	if (&Processo{f: &figlio{pid: pid, uscito: make(chan struct{})}}).Vivo() {
		t.Error("un figlio zombie non raccolto è vivo")
	}
	if err := cmd.Wait(); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatal(err)
	}
	if !morto(1 << 30) {
		t.Error("un pid che non c'è non è morto")
	}
	if morto(os.Getpid()) {
		t.Error("il processo dei test è morto")
	}
}
