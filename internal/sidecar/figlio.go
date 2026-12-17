package sidecar

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

// figlio è un sidecar partito.
type figlio struct {
	pid    int
	proc   *os.Process
	uscito chan struct{} // chiuso quando Wait è tornata
	stato  *os.ProcessState
}

// avvia fa partire il programma di c con l'ambiente di c (solo quello), la cartella «/», niente
// standard input né output, un gruppo di processi suo e, su Linux, SIGKILL se muore il thread che
// lo ha avviato (Pdeathsig). Pdeathsig guarda il thread, non il processo: la goroutine che fa Start
// resta bloccata sul suo thread fino a Wait, così il runtime non chiude quel thread mentre il
// figlio vive.
func avvia(c Comando) (*figlio, error) {
	f, _, err := avviaCon(c, 0)
	return f, err
}

// avviaCon è avvia con una priorità più bassa per il figlio (nice > 0; slice 205): il thread bloccato che fa Start
// abbassa prima la sua (setpriority su Linux vale per il thread) e il figlio la eredita dalla nascita, con tutti i
// thread che crea dopo. Quel thread non torna mai al runtime: la goroutine finisce senza sbloccarlo e il runtime lo
// chiude. Se la priorità non si cambia il figlio parte lo stesso e l'errore torna come secondo valore.
func avviaCon(c Comando, nice int) (*figlio, error, error) {
	cmd := &exec.Cmd{
		Path:        c.Programma,
		Args:        c.argomenti(),
		Env:         append([]string{}, c.Ambiente...), // mai nil: nil vorrebbe dire l'ambiente di GestRip
		Dir:         "/",
		SysProcAttr: attributi(),
	}
	f := &figlio{uscito: make(chan struct{})}
	partito := make(chan error, 1)
	var errNice error
	go func() {
		runtime.LockOSThread()
		if nice == 0 {
			defer runtime.UnlockOSThread()
		} else {
			errNice = abbassaPriorita(nice) // il thread resta bloccato: muore con la goroutine
		}
		if err := cmd.Start(); err != nil {
			partito <- err
			return
		}
		f.pid, f.proc = cmd.Process.Pid, cmd.Process
		partito <- nil
		_ = cmd.Wait() // l'esito sta in ProcessState
		f.stato = cmd.ProcessState
		close(f.uscito)
	}()
	if err := <-partito; err != nil {
		return nil, errNice, err
	}
	return f, errNice, nil
}

// ferma chiude il figlio: SIGTERM al gruppo e al figlio, SIGKILL dopo arresto, e dopo che il figlio
// è uscito SIGKILL al gruppo per i nipoti rimasti. Torna a figlio raccolto (o dopo un secondo
// arresto, se nemmeno SIGKILL lo raccoglie: un processo bloccato nel kernel).
func (f *figlio) ferma(arresto time.Duration) {
	if !f.finito() {
		segnala(f.pid, syscall.SIGTERM)
		if !f.aspetta(arresto) {
			segnala(f.pid, syscall.SIGKILL)
			f.aspetta(arresto)
		}
	}
	segnalaGruppo(f.pid, syscall.SIGKILL)
}

func (f *figlio) finito() bool {
	select {
	case <-f.uscito:
		return true
	default:
		return false
	}
}

// aspetta aspetta l'uscita del figlio al più d.
func (f *figlio) aspetta(d time.Duration) bool {
	ctx, annulla := context.WithTimeout(context.Background(), d)
	defer annulla()
	select {
	case <-f.uscito:
		return true
	case <-ctx.Done():
		return false
	}
}

// esito è il codice d'uscita o il segnale del figlio raccolto, per il registro.
func (f *figlio) esito() string {
	if !f.finito() || f.stato == nil {
		return "non raccolto"
	}
	if ws, ok := f.stato.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return "segnale " + ws.Signal().String()
	}
	return "codice " + strconv.Itoa(f.stato.ExitCode())
}
