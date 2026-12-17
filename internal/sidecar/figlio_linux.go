package sidecar

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// attributi: gruppo di processi suo (il suo pid) e SIGKILL se muore il thread che lo avvia.
func attributi() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}

// segnala manda sig al gruppo pid e al processo pid. Un gruppo o un processo che non c'è più
// (ESRCH) va bene.
func segnala(pid int, sig syscall.Signal) {
	segnalaGruppo(pid, sig)
	_ = syscall.Kill(pid, sig)
}

// segnalaGruppo manda sig al gruppo pid. Finché nel gruppo resta un processo il kernel non
// riusa quel numero come gruppo, quindi dopo la raccolta del figlio colpisce solo i suoi nipoti.
func segnalaGruppo(pid int, sig syscall.Signal) {
	if pid > 0 {
		_ = syscall.Kill(-pid, sig)
	}
}

// abbassaPriorita mette nice al thread che chiama (su Linux setpriority con PRIO_PROCESS e 0 vale per il thread).
func abbassaPriorita(nice int) error { return syscall.Setpriority(syscall.PRIO_PROCESS, 0, nice) }

// morto dice se il processo pid è uscito anche se non ancora raccolto: /proc/<pid>/stat che manca, o con lo stato Z
// (zombie) o X (morto).
func morto(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true
	}
	campi := strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+1:]))
	return len(campi) == 0 || campi[0] == "Z" || campi[0] == "X"
}
