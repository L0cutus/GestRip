// Package disco raccoglie le chiamate al file system che più pacchetti facevano ciascuno con la sua copia (slice 222,
// D-219): spazio libero, lucchetto di una cartella, rinomina che non sovrascrive. I pacchetti le chiamano attraverso
// involucri di una riga che tengono i loro nomi, i loro agganci per i test e i loro errori.
package disco

import "errors"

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
