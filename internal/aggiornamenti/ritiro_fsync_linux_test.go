//go:build linux

package aggiornamenti

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// figlioFsync è la variabile d'ambiente del processo figlio di TestRitiroSincronizzaLaCartella.
const figlioFsync = "GESTRIP_PROVA_FSYNC_ROTTO"

// rompiFsync fa rispondere EIO a ogni fsync di questo processo, su tutti i thread, con un filtro seccomp: non serve
// nessun permesso e non si può togliere, quindi si usa solo in un processo figlio. Colpisce solo fsync, non fdatasync. Se il
// sistema non accetta il filtro il test si salta; se lo accetta, controlla su dir che faccia quello che deve.
func rompiFsync(t *testing.T, dir string) {
	t.Helper()
	if os.Getenv(figlioFsync) == "" {
		t.Fatal("il filtro si installa solo nel processo figlio")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	filtro := []unix.SockFilter{
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 0}, // il numero della chiamata
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: unix.SYS_FSYNC, Jf: 1},
		{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ERRNO | uint32(unix.EIO)},
		{Code: unix.BPF_RET | unix.BPF_K, K: unix.SECCOMP_RET_ALLOW},
	}
	programma := unix.SockFprog{Len: uint16(len(filtro)), Filter: &filtro[0]}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		t.Skipf("filtro seccomp non installabile qui (no_new_privs): %v", err)
	}
	if r, _, e := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC,
		uintptr(unsafe.Pointer(&programma))); r != 0 || e != 0 {
		t.Skipf("filtro seccomp non installabile qui: %d, %v", int(r), e)
	}
	d, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if err := d.Sync(); !errors.Is(err, unix.EIO) {
		t.Fatalf("con il filtro fsync dà %v, atteso EIO", err)
	}
	if err := unix.Fdatasync(int(d.Fd())); err != nil {
		t.Fatalf("il filtro tocca anche fdatasync: %v", err)
	}
}

// Il ritiro sincronizza la cartella dei download dopo la rinomina (slice 243 e 249, voce 61): senza, un blackout può far
// tornare installabile una versione ritirata. Il blackout non si prova; si prova che l'fsync si chiede: in un processo
// dove ogni fsync fallisce resta l'avviso, e il ritiro vale lo stesso.
func TestRitiroSincronizzaLaCartella(t *testing.T) {
	if os.Getenv(figlioFsync) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRitiroSincronizzaLaCartella$", "-test.v")
		cmd.Env = append(os.Environ(), figlioFsync+"=1")
		out, err := cmd.CombinedOutput()
		if err == nil && strings.Contains(string(out), "--- SKIP: TestRitiroSincronizzaLaCartella") {
			t.Skipf("non provato, il processo figlio lo ha saltato:\n%s", out)
		}
		if err != nil || !strings.Contains(string(out), "--- PASS: TestRitiroSincronizzaLaCartella") {
			t.Fatalf("processo figlio: %v\n%s", err, out)
		}
		return
	}
	cartella := t.TempDir()
	const ver = "0.9.1"
	if err := os.Mkdir(filepath.Join(cartella, ver), 0o700); err != nil {
		t.Fatal(err)
	}
	rompiFsync(t, cartella)
	var reg bytes.Buffer
	c := &Controllore{Cartella: cartella, Registro: slog.New(slog.NewTextHandler(&reg, nil))}
	if err := c.segnaRitirata(ver); err != nil {
		t.Errorf("un fsync fallito annulla il ritiro: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cartella, prefissoRitirata+ver)); err != nil {
		t.Errorf("la cartella non ha il nome di una ritirata: %v", err)
	}
	if n := strings.Count(reg.String(), "cartella dei download non sincronizzata dopo il ritiro"); n != 1 {
		t.Errorf("%d avvisi di fsync fallito, atteso 1: la cartella non si sincronizza dopo la rinomina\n%s", n, reg.String())
	}
}
