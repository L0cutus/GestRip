package assist

import (
	"errors"
	"fmt"
)

// L'AI del negozio (slice 201e-1, D-197, D-217): il sidecar dell'estrazione che serve avvia sul PC del negozio. Il
// contratto è lo stesso per ogni modello (D-198): POST <indirizzo>/v1/chat/completions compatibile OpenAI con la
// scheda nel formato corto (D-103), e GET /health per il supervisore. Qui non c'è niente di un programma o di un
// modello in particolare: solo lo stato, l'indirizzo e il nome del modello da mettere nella richiesta.
//
// Priorità (D-217): con il sidecar configurato comanda lui, con la chiave vuota e solo verso questa macchina; se è in
// avvio o giù l'estrazione dà un errore chiaro e NON passa al remoto (i dettati non escono dal negozio in silenzio).
// L'indirizzo della pagina vale solo se il sidecar non è configurato («spento» della D-197 = non configurato).

// FaseLocale è lo stato dell'AI del negozio come lo vede il negozio.
type FaseLocale string

const (
	LocalePronta  FaseLocale = "pronta"
	LocaleInAvvio FaseLocale = "in avvio"
	LocaleGiu     FaseLocale = "giù" // anche una fase sconosciuta
)

// StatoLocale è la fotografia dell'AI del negozio: la fase e l'ultimo motivo di un problema, un testo fisso senza
// percorsi, impronte o PID (vuoto se non c'è).
type StatoLocale struct {
	Fase   FaseLocale
	Motivo string
}

// MotoreLocale è l'AI del negozio vista dall'assistente: in serve, il supervisore del sidecar dell'estrazione.
type MotoreLocale interface {
	Stato() StatoLocale
	// Indirizzo è la radice HTTP, su questa macchina (http://127.0.0.1:<porta>).
	Indirizzo() string
	// Modello è il nome del modello da mettere nella richiesta.
	Modello() string
}

// Le etichette fisse del campo «motore» della riga assist.extract: nessun dato del cliente, nessun indirizzo.
const (
	MotoreLocaleAudit = "locale"
	MotoreRemotoAudit = "remoto"
)

// ErrLocaleNonPronto: il sidecar è configurato ma non pronto; non si chiede niente a nessuno e non si scrive audit.
// Con errors.Is si distingue ErrLocaleInAvvio da ErrLocaleGiu.
var (
	ErrLocaleNonPronto = errors.New("assist: AI del negozio non pronta")
	ErrLocaleInAvvio   = fmt.Errorf("%w (in avvio)", ErrLocaleNonPronto)
	ErrLocaleGiu       = fmt.Errorf("%w (giù)", ErrLocaleNonPronto)
)

// sceltaEstrazione è il motore che l'estrazione usa adesso: la configurazione del client, se la connessione va solo al
// loopback, l'etichetta per l'audit e, per il locale non pronto, l'errore da dare prima di ogni richiesta.
type sceltaEstrazione struct {
	cfg        Configurazione
	soloLocale bool
	motore     string
	nonPronto  error
}

// collegamento è il client del modello per la scelta.
func (s sceltaEstrazione) collegamento(i *Impostazioni) Collegamento {
	return Collegamento{Config: s.cfg, Attesa: i.Attesa, SoloLocale: s.soloLocale, Motore: s.motore}
}

// sceltaLocale è la scelta con il sidecar configurato: chiave vuota sempre, solo loopback, l'errore se non è pronto.
func sceltaLocale(m MotoreLocale) sceltaEstrazione {
	s := sceltaEstrazione{cfg: Configurazione{Indirizzo: m.Indirizzo(), Modello: m.Modello()}, soloLocale: true, motore: MotoreLocaleAudit}
	switch m.Stato().Fase {
	case LocalePronta:
	case LocaleInAvvio:
		s.nonPronto = ErrLocaleInAvvio
	default:
		s.nonPronto = ErrLocaleGiu
	}
	return s
}
