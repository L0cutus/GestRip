// Package disco raccoglie le chiamate al file system che più pacchetti facevano ciascuno con la sua copia (slice 222,
// D-219): spazio libero, lucchetto di una cartella, rinomina che non sovrascrive (senza ripiego, o con il ripiego
// link+unlink della slice 222b). I pacchetti le chiamano attraverso involucri di una riga che tengono i loro nomi, i
// loro agganci per i test e i loro errori.
package disco

import (
	"errors"
	"fmt"
)

// ErrOccupata: il lucchetto della cartella lo tiene già qualcun altro (anche un'altra descrizione aperta nello stesso
// processo). Chi chiama lo traduce nel suo errore.
var ErrOccupata = errors.New("disco: lucchetto della cartella già preso")

// ErrLucchetto avvolge un errore del flock che non è ErrOccupata (non uno dell'apertura, che torna com'è): chi
// chiama li distingue con errors.Is. Il testo dell'errore resta quello dell'errore di sistema, senza aggiunte.
var ErrLucchetto = errors.New("disco: lucchetto della cartella non preso")

// erroreLucchetto è un errore del flock: si legge come l'errore di sistema e risponde sia a ErrLucchetto sia a lui.
type erroreLucchetto struct{ err error }

func (e *erroreLucchetto) Error() string   { return e.err.Error() }
func (e *erroreLucchetto) Unwrap() []error { return []error{ErrLucchetto, e.err} }

// ErrRinominaNonSupportata: il file system non sa né renameat2 con RENAME_NOREPLACE né link (FAT sotto FUSE, certe
// condivisioni di rete). L'errore di RinominaConRipiego è un *ErroreRinominaNonSupportata con le due cause; chi chiama
// lo traduce nel suo errore, con il suo consiglio.
var ErrRinominaNonSupportata = errors.New("disco: renameat2 RENAME_NOREPLACE e link non supportati")

// ErrNomeVecchioRimasto: il ripiego ha fatto il collegamento (il file ha il nome nuovo) ma il vecchio nome non si
// toglie. L'errore è un *ErroreNomeVecchioRimasto con la causa.
var ErrNomeVecchioRimasto = errors.New("disco: file pubblicato con un collegamento, ma il vecchio nome resta")

// ErroreRinominaNonSupportata porta le due cause: Rinomina è l'errore di renameat2 (EINVAL o ENOSYS), Collegamento
// quello di link.
type ErroreRinominaNonSupportata struct{ Rinomina, Collegamento error }

func (e *ErroreRinominaNonSupportata) Error() string {
	return fmt.Sprintf("%v (renameat2: %v; link: %v)", ErrRinominaNonSupportata, e.Rinomina, e.Collegamento)
}

func (e *ErroreRinominaNonSupportata) Unwrap() []error {
	return []error{ErrRinominaNonSupportata, e.Rinomina, e.Collegamento}
}

// ErroreNomeVecchioRimasto porta il vecchio nome (Da, il percorso dato) e l'errore della sua rimozione.
type ErroreNomeVecchioRimasto struct {
	Da  string
	Err error
}

func (e *ErroreNomeVecchioRimasto) Error() string {
	return fmt.Sprintf("%v: %v", ErrNomeVecchioRimasto, e.Err)
}

func (e *ErroreNomeVecchioRimasto) Unwrap() []error { return []error{ErrNomeVecchioRimasto, e.Err} }

// Chiamate sono le due chiamate di sistema di RinominaConRipiego, con la firma di golang.org/x/sys/unix
// (unix.Renameat2, unix.Linkat): i pacchetti passano le loro variabili, che i test sostituiscono (un file system senza
// renameat2 non si provoca altrimenti).
type Chiamate struct {
	Renameat2 func(olddirfd int, oldpath string, newdirfd int, newpath string, flags uint) error
	Linkat    func(olddirfd int, oldpath string, newdirfd int, newpath string, flags int) error
}
