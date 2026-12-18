package main

import (
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Le pulizie sono le cose da rimettere a posto se il comando viene interrotto da un segnale: il terminale con l'eco,
// la cartella temporanea di crea, i file a metà di chiave-nuova. Si registrano con allaFine e si tolgono quando non
// servono più; il gestore dei segnali (solo nel programma vero, installato da main) le esegue in ordine inverso ed
// esce con 1.
var (
	muPulizie sync.Mutex
	pulizie   []*func()
)

// allaFine registra una pulizia per il caso di un segnale e dà la funzione che la toglie.
func allaFine(f func()) (togli func()) {
	muPulizie.Lock()
	defer muPulizie.Unlock()
	p := &f
	pulizie = append(pulizie, p)
	return func() {
		muPulizie.Lock()
		defer muPulizie.Unlock()
		pulizie = slices.DeleteFunc(pulizie, func(x *func()) bool { return x == p })
	}
}

// eseguiPulizie fa le pulizie registrate, dall'ultima alla prima. Tiene il lucchetto: nessuna pulizia si toglie o si
// aggiunge mentre girano.
func eseguiPulizie() {
	muPulizie.Lock()
	defer muPulizie.Unlock()
	for _, p := range slices.Backward(pulizie) {
		(*p)()
	}
	pulizie = nil
}

// segnaliDiFine sono i segnali che interrompono il comando: si rimette a posto e si esce con 1.
var segnaliDiFine = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP}

// gestisciSegnali, nel programma vero, esegue le pulizie a un segnale di fine ed esce con 1.
func gestisciSegnali() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, segnaliDiFine...)
	go func() {
		s := <-c
		eseguiPulizie()
		_, _ = fmt.Fprintf(os.Stderr, "\npacchetto: interrotto (%v): ho tolto i file lasciati a metà\n", s)
		os.Exit(1)
	}()
}

// proteggiProcesso, nel programma vero: niente core dump né lettura della memoria da parte di altri processi dello
// stesso utente (PR_SET_DUMPABLE 0), e un errore grave non stampa la memoria delle goroutine.
func proteggiProcesso() {
	_ = unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
	debug.SetTraceback("none")
}

// avvisoMlock si stampa una volta sola se la memoria dei segreti non si può bloccare (fuori dallo swap).
var avvisoMlock sync.Once

// blocca tiene in memoria (fuori dallo swap) i byte di un segreto: password, file della chiave, chiave in chiaro. Se
// non si può (limite di memoria bloccata) avvisa e si va avanti.
func blocca(b []byte, stderr interface{ Write([]byte) (int, error) }) {
	if len(b) == 0 {
		return
	}
	if err := unix.Mlock(b); err != nil {
		avvisoMlock.Do(func() {
			_, _ = fmt.Fprintf(stderr, "pacchetto: avviso: non riesco a tenere i segreti fuori dallo swap (%v): vado avanti\n", err)
		})
	}
}

// byteDi è la memoria di una variabile (per bloccare la chiave in chiaro, che sta dentro la struttura di minisign).
func byteDi[T any](p *T) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(p)), unsafe.Sizeof(*p))
}
