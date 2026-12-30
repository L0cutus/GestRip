package scambio

import "errors"

// ComandoRicostruisci e ParolaRicostruisci sono il comando del tecnico per uno stato.json rovinato e la sua parola di conferma, maiuscole
// esatte (slice 289a, D-292).
const (
	ComandoRicostruisci = "ricostruisci-stato"
	ParolaRicostruisci  = "RICOSTRUISCI"
)

// OpzioniRicostruisci sono le opzioni del comando.
type OpzioniRicostruisci struct {
	// Conferma: senza, il comando guarda e basta.
	Conferma bool
	// Massimo prende il posto di quello letto nel file rovinato, che può essere sbagliato; mai sotto le versioni che ci sono.
	Massimo string
	// DatiDaParte è il gruppo di dati messi da parte da ricordare nello stato, quando ce n'è più di uno.
	DatiDaParte string
}

// ErrNienteDaRicostruire: lo stato si legge, o non è mai servito. ErrGiàRicostruito: questo comando era già riuscito.
var (
	ErrNienteDaRicostruire = errors.New("non c'è niente da ricostruire")
	ErrGiàRicostruito      = errors.New("lo stato è già stato ricostruito, e si legge: si va avanti")
)
