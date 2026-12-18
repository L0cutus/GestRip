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
	"syscall"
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

// inventario: RIP-H-54, OPS-08
// uscitaNostra (D-211): nostra solo la morte per il SIGTERM o il SIGKILL che abbiamo mandato, o il codice 0 dopo il
// nostro SIGTERM; un altro codice, un altro segnale o un'uscita senza il nostro segnale è un figlio caduto da solo.
func TestUscitaNostra(t *testing.T) {
	esce := func(c int) syscall.WaitStatus { return syscall.WaitStatus(c << 8) }
	segnale := func(s syscall.Signal) syscall.WaitStatus { return syscall.WaitStatus(s) }
	for _, c := range []struct {
		nome            string
		ws              syscall.WaitStatus
		termine, ucciso bool
		nostra          bool
	}{
		{"codice 0 senza segnale", esce(0), false, false, false},
		{"codice 0 dopo il SIGTERM", esce(0), true, false, true},
		{"codice 0 dopo il SIGKILL", esce(0), true, true, true},
		{"codice 4 senza segnale", esce(4), false, false, false},
		{"codice 4 dopo il SIGTERM", esce(4), true, false, false},
		{"codice 4 dopo il SIGKILL", esce(4), true, true, false},
		{"SIGTERM senza segnale", segnale(syscall.SIGTERM), false, false, false},
		{"SIGTERM nostro", segnale(syscall.SIGTERM), true, false, true},
		{"SIGTERM dopo il SIGKILL", segnale(syscall.SIGTERM), true, true, true},
		{"SIGKILL senza segnale", segnale(syscall.SIGKILL), false, false, false},
		{"SIGKILL col solo SIGTERM", segnale(syscall.SIGKILL), true, false, false},
		{"SIGKILL nostro", segnale(syscall.SIGKILL), true, true, true},
		{"SIGSEGV senza segnale", segnale(syscall.SIGSEGV), false, false, false},
		{"SIGSEGV dopo i nostri", segnale(syscall.SIGSEGV), true, true, false},
		{"SIGABRT con core dopo il SIGTERM", segnale(syscall.SIGABRT) | 0x80, true, false, false},
		{"fermato (non uscito)", syscall.WaitStatus(0x7f | int(syscall.SIGSTOP)<<8), true, true, false},
	} {
		if got := uscitaNostra(c.ws, c.termine, c.ucciso); got != c.nostra {
			t.Errorf("%s: nostra %v, attesa %v", c.nome, got, c.nostra)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// FermaNostra sul figlio vero (slice 205b, D-211): vivo fino al nostro SIGTERM (morto per il segnale o uscito con 0
// al segnale) o sordo al SIGTERM e morto per il nostro SIGKILL è nostro; uscito con 2 al nostro SIGTERM, o uscito da
// solo (codice 0 o 3) prima dell'arresto, no. La seconda chiamata dà sempre falso; dopo non resta niente.
func TestFermaNostra(t *testing.T) {
	for _, c := range []struct {
		modo, esito string
		nostra      bool
	}{
		{"sano", "segnale terminated", true},
		{"pulito", "codice 0", true},
		{"sordo", "segnale killed", true},
		{"sporco", "codice 2", false},
	} {
		cmd, f := conPid(t, c.modo)
		tm := tempiUnaVolta
		if c.modo != "sordo" {
			tm.Arresto = 10 * time.Second // con -race l'uscita del figlio aspetta 1 s (GORACE atexit_sleep_ms)
		}
		p, _, err := AvviaUnaVolta(context.Background(), cmd, tm, 0)
		if err != nil {
			t.Fatal(c.modo, err)
		}
		if got := p.FermaNostra(); got != c.nostra || p.Esito() != c.esito || p.FermaNostra() || p.Ferma() {
			t.Errorf("%s: nostra %v (attesa %v), esito %q (atteso %q)", c.modo, got, c.nostra, p.Esito(), c.esito)
		}
		aspettaMorto(t, pidScritto(t, f))
	}
	for _, c := range []struct{ modo, esito string }{{"zero", "codice 0"}, {"mai", "codice 3"}} {
		f, _, err := avviaCon(Comando{Nome: "prova", Programma: os.Args[0], Argomenti: []string{"sidecar-finto", c.modo, "0"}}, 0)
		if err != nil {
			t.Fatal(err)
		}
		<-f.uscito // uscito e raccolto prima dell'arresto
		p := &Processo{f: f, arresto: time.Second}
		if p.FermaNostra() || p.Esito() != c.esito || f.termine || f.ucciso {
			t.Errorf("%s uscito da solo: nostra, esito %q, termine %v, ucciso %v", c.modo, p.Esito(), f.termine, f.ucciso)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// inUscita: uno zombie non ancora raccolto e un pid che non c'è stanno uscendo, il processo dei test no (slice 205b).
func TestInUscita(t *testing.T) {
	cmd := exec.Command(os.Args[0], "sidecar-finto", "zero", "0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	aspettaChe(t, "lo zombie", func() bool { stato, _, ok := statDi(pid); return ok && stato == 'Z' })
	if !inUscita(pid) {
		t.Error("uno zombie non sta uscendo")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if !inUscita(1<<30) || inUscita(os.Getpid()) {
		t.Error("pid che non c'è / processo dei test")
	}
}

// inventario: RIP-H-54, OPS-08
// nostraDa (D-211): un figlio che stava già uscendo prima dell'arresto non è mai un'uscita nostra, qualunque sia lo
// stato della wait; altrimenti decide uscitaNostra.
func TestNostraDa(t *testing.T) {
	for _, ws := range []syscall.WaitStatus{0, 4 << 8, syscall.WaitStatus(syscall.SIGTERM), syscall.WaitStatus(syscall.SIGKILL)} {
		for _, termine := range []bool{false, true} {
			for _, ucciso := range []bool{false, true} {
				if nostraDa(true, ws, termine, ucciso) {
					t.Errorf("già in uscita, %#x %v %v: nostra", uint32(ws), termine, ucciso)
				}
				if nostraDa(false, ws, termine, ucciso) != uscitaNostra(ws, termine, ucciso) {
					t.Errorf("non in uscita, %#x %v %v: diversa da uscitaNostra", uint32(ws), termine, ucciso)
				}
			}
		}
	}
	if !nostraDa(false, 0, true, false) || !nostraDa(false, syscall.WaitStatus(syscall.SIGTERM), true, false) {
		t.Error("codice 0 o SIGTERM dopo il nostro SIGTERM, senza uscita prima: deve essere nostra")
	}
}

// inventario: RIP-H-54, OPS-08
// uscitaDaStat su contenuti finti di /proc/<pid>/stat: il nome del programma con spazi e «) (», lo stato Z e X, il
// flag PF_EXITING (0x4) acceso o spento fra altri flag, campi mancanti o illeggibili (slice 205b).
func TestUscitaDaStat(t *testing.T) {
	stat := func(nome, stato, flag string) []byte {
		return []byte("1234 (" + nome + ") " + stato + " 1 1234 1234 0 -1 " + flag + " 10 0 0 0 5 3 0 0 20 0 9 0 100\n")
	}
	for _, c := range []struct {
		nome   string
		b      []byte
		uscita bool
	}{
		{"vivo", stat("llama-server", "S", "4194560"), false},     // 0x400100: senza 0x4
		{"in uscita", stat("llama-server", "R", "4194564"), true}, // 0x400104
		{"solo PF_EXITING", stat("x", "D", "4"), true},
		{"tutti i flag meno 0x4", stat("x", "S", "4294967291"), false},
		{"nome con ) ( e spazi, in uscita", stat("a) (b c) S 1 2 3 4 5 0", "R", "4"), true},
		{"nome con ) ( e spazi, vivo", stat("a) (b 4 c) Z 1 1 1 1 1 4", "S", "64"), false},
		{"zombie", stat("x", "Z", "0"), true},
		{"morto", stat("x", "X", "0"), true},
		{"zombie con i campi tagliati", []byte("1 (x) Z"), true},
		{"campi mancanti", []byte("1 (x) R 1 1 1"), false},
		{"flag illeggibile", stat("x", "R", "quattro"), false},
		{"senza parentesi", []byte("1 x R 1 1 1 1 1 4"), false},
		{"vuoto", nil, false},
		{"solo il nome", []byte("1 (x)"), false},
	} {
		if got := uscitaDaStat(c.b); got != c.uscita {
			t.Errorf("%s: uscita %v, attesa %v", c.nome, got, c.uscita)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// FermaNostra su un figlio che risulta già in uscita quando l'arresto comincia (inUscitaDi finta: il figlio è vivo e
// muore per il nostro SIGTERM) non è un'uscita nostra: decide il controllo di prima, non la wait (slice 205b).
func TestFermaNostraFiglioGiaInUscita(t *testing.T) {
	vera := inUscitaDi
	t.Cleanup(func() { inUscitaDi = vera })
	cmd, f := conPid(t, "sano")
	p, _, err := AvviaUnaVolta(context.Background(), cmd, tempiUnaVolta, 0)
	if err != nil {
		t.Fatal(err)
	}
	chiesto := 0
	inUscitaDi = func(pid int) bool { chiesto = pid; return true }
	if p.FermaNostra() || chiesto != p.Pid() || p.Esito() != "segnale terminated" || !p.f.termine {
		t.Errorf("nostra; chiesto per %d (figlio %d), esito %q, termine %v", chiesto, p.Pid(), p.Esito(), p.f.termine)
	}
	aspettaMorto(t, pidScritto(t, f))
}

// inventario: RIP-H-54, OPS-08
// Il SIGTERM dell'arresto parte una volta sola (slice 205b): un finto llama-server che a un secondo SIGTERM esce con 1
// esce con 0, e FermaNostra lo dice nostro. Ripetuto.
func TestFermaNostraUnSoloSIGTERM(t *testing.T) {
	tm := tempiUnaVolta
	tm.Arresto = 10 * time.Second // con -race l'uscita del figlio aspetta 1 s (GORACE atexit_sleep_ms)
	for i := range 10 {
		cmd, f := conPid(t, "llama")
		p, _, err := AvviaUnaVolta(context.Background(), cmd, tm, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !p.FermaNostra() || p.Esito() != "codice 0" {
			t.Errorf("giro %d: non nostra, esito %q", i, p.Esito())
		}
		aspettaMorto(t, pidScritto(t, f))
	}
}

// inventario: RIP-H-54, OPS-08
// Anche il supervisore di serve manda il SIGTERM una volta sola: il finto llama-server fermato esce con 0 (slice 205b).
func TestSupervisoreUnSoloSIGTERM(t *testing.T) {
	for i := range 5 {
		tm := tempiProva
		tm.Arresto = 10 * time.Second
		p := parti(t, finto(t, "llama"), tm)
		p.nuovoPronto(t)
		p.ferma(t)
		if r := p.registro.String(); !strings.Contains(r, `msg="sidecar: fermato"`) || !strings.Contains(r, `uscita="codice 0"`) {
			t.Errorf("giro %d: registro:\n%s", i, r)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// segnala con kill finta (slice 205b): il SIGTERM una volta sola, al gruppo; al processo solo se il gruppo non c'è
// (ESRCH), non per altri errori; il SIGKILL al gruppo e al processo.
func TestSegnalaUnaVolta(t *testing.T) {
	vera := uccidi
	t.Cleanup(func() { uccidi = vera })
	for _, c := range []struct {
		nome    string
		sig     syscall.Signal
		errGr   error
		mandati []string
	}{
		{"SIGTERM", syscall.SIGTERM, nil, []string{"-4321 terminated"}},
		{"SIGTERM senza gruppo", syscall.SIGTERM, syscall.ESRCH, []string{"-4321 terminated", "4321 terminated"}},
		{"SIGTERM con EPERM", syscall.SIGTERM, syscall.EPERM, []string{"-4321 terminated"}},
		{"SIGKILL", syscall.SIGKILL, nil, []string{"-4321 killed", "4321 killed"}},
	} {
		var mandati []string
		uccidi = func(pid int, sig syscall.Signal) error {
			mandati = append(mandati, strconv.Itoa(pid)+" "+sig.String())
			if pid < 0 {
				return c.errGr
			}
			return nil
		}
		segnala(4321, c.sig)
		if strings.Join(mandati, ",") != strings.Join(c.mandati, ",") {
			t.Errorf("%s: mandati %q, attesi %q", c.nome, mandati, c.mandati)
		}
	}
}
