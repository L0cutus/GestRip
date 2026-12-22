package tornaindietro

import (
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Parola è la parola di conferma del torna-indietro: `gestrip torna-indietro -conferma Parola` dalla console e il
// campo da scrivere sotto «Torna indietro stanotte» nella pagina (slice 215b, D-231). Esatta, in maiuscolo, senza
// spazi. SCELTA PROVVISORIA (domanda S-d di Stefano ancora aperta): sta solo qui, così cambiarla è una riga.
const Parola = "TORNA-INDIETRO"

// Conteggi dice com'è andato il confronto di «cosa si perde».
type Conteggi int

const (
	// ConteggiFatti: Perdite è valido.
	ConteggiFatti Conteggi = iota
	// ConteggiScaduti: TempoMassimoConteggi è passato prima della fine (database grande o disco lento).
	ConteggiScaduti
	// ConteggiNonRiusciti: la copia o il database non si sono letti.
	ConteggiNonRiusciti
	// ConteggiCopiaCambiata: la copia di prima è cambiata durante la lettura (ErrCopiaCambiata), i numeri non si
	// mostrano.
	ConteggiCopiaCambiata
)

// Anteprima è quello che la pagina «Torna alla versione di prima» mostra (slice 215a): gli stessi controlli di
// gestrip torna-indietro senza -conferma, più «cosa si perde» e la finestra oraria. Non cambia niente.
type Anteprima struct {
	// Adesso è la versione di questo programma.
	Adesso string
	// Niente dice perché adesso non c'è niente da disfare ("" se c'è): il rifiuto della console, senza «Non ho
	// toccato niente». Con Niente pieno i campi sotto sono vuoti.
	Niente string
	// DiPrima è la versione a cui si tornerebbe; Iniziato l'inizio dell'aggiornamento da disfare nel giornale.
	DiPrima  string
	Iniziato time.Time
	// Riferimento è l'id dell'aggiornamento da disfare (giornale e stato.json): serve alla prenotazione del ritorno
	// (215b), la pagina non lo mostra.
	Riferimento string
	// MessiDaParte è la cartella dove andrebbero i dati scritti dopo: dentro, una cartella nuova
	// <AAAAMMGG-hhmmss>-<codice> con l'ora e il codice del torna-indietro, che si sanno solo quando parte.
	MessiDaParte string
	Perdite      Perdite
	Conteggi     Conteggi
	// Finestra è se adesso si potrebbe far partire (negozio chiuso e margine prima dell'apertura).
	Finestra aggiorna.Finestra
	// Comando è quello che lancia il tecnico dalla console.
	Comando string
}
