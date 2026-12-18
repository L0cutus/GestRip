package sidecar

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// attributi: gruppo di processi suo (il suo pid) e SIGKILL se muore il thread che lo avvia.
func attributi() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}

// segnala manda sig al gruppo pid (il figlio ne è il capo: Setpgid). Il SIGKILL va al gruppo e anche al processo; gli
// altri segnali una volta sola, al gruppo, e al processo solo se il gruppo non c'è più (ESRCH): llama-server al
// secondo SIGTERM esce subito con 1 («Received second interrupt»), che per D-211 sarebbe un falso «caduto da solo»
// (slice 205b). Un gruppo o un processo che non c'è più (ESRCH) va bene.
func segnala(pid int, sig syscall.Signal) {
	if sig == syscall.SIGKILL {
		segnalaGruppo(pid, sig)
		_ = uccidi(pid, sig)
		return
	}
	if pid <= 0 || errors.Is(uccidi(-pid, sig), syscall.ESRCH) {
		_ = uccidi(pid, sig)
	}
}

// uccidi è syscall.Kill (variabile solo perché i test contano i segnali mandati, slice 205b).
var uccidi = syscall.Kill

// segnalaGruppo manda sig al gruppo pid. Finché nel gruppo resta un processo il kernel non
// riusa quel numero come gruppo, quindi dopo la raccolta del figlio colpisce solo i suoi nipoti.
func segnalaGruppo(pid int, sig syscall.Signal) {
	if pid > 0 {
		_ = uccidi(-pid, sig)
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

// pfExiting è PF_EXITING, il flag del kernel per un thread che ha cominciato a uscire (do_exit).
const pfExiting = 0x4

// inUscita dice se il processo pid è uscito o sta uscendo (slice 205b), con una sola lettura di /proc/<pid>/stat: un
// file che non c'è (ENOENT, ESRCH) vuol dire processo raccolto; per il resto decide uscitaDaStat. Un altro errore di
// lettura (EACCES con hidepid, EMFILE) dà falso, «non so»: decide poi lo stato della wait (D-211).
func inUscita(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
	}
	return uscitaDaStat(b)
}

// uscitaDaStat legge il contenuto di /proc/<pid>/stat (dopo l'ultima «)», perché il nome del programma può contenere
// spazi e parentesi): uscito se lo stato è Z (zombie) o X (morto), in uscita se il thread principale ha il flag
// PF_EXITING (campo 9). Il kernel lo mette prima di chiudere i file del processo: chi ha visto chiudersi una
// connessione del figlio perché il figlio è uscito lo trova già messo. Un contenuto che non si legge dà falso.
func uscitaDaStat(b []byte) bool {
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return false
	}
	campi := strings.Fields(string(b[i+1:]))
	if len(campi) == 0 {
		return false
	}
	if campi[0] == "Z" || campi[0] == "X" {
		return true
	}
	if len(campi) < 7 {
		return false
	}
	flag, err := strconv.ParseUint(campi[6], 10, 64)
	return err == nil && flag&pfExiting != 0
}
