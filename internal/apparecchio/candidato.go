package apparecchio

import (
	"context"
	"errors"
	"fmt"

	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// PerIlCandidato sono le righe del file dell'apparecchio che servono a `gestrip verifica-modello -candidato` (slice
// 205, D-208): il programma dell'estrazione (vuoto se il file non lo dice), le porte di tutti i sidecar e la cartella
// dei modelli (vuota se il file non la dice).
type PerIlCandidato struct {
	Programma       string
	Porte           []int
	CartellaModelli string
}

// LeggiPerIlCandidato legge il file nella sola forma (come «gestrip modelli»: niente catalogo, perché il candidato può
// essere un modello diverso da quello in servizio, e niente controlli contro la macchina). Un file che manca dà
// righe vuote. Il file non si scrive mai.
func LeggiPerIlCandidato(percorso string) (PerIlCandidato, error) {
	c, err := leggiConSidecar(percorso, Regole{SoloForma: true})
	if err != nil {
		return PerIlCandidato{}, err
	}
	r := PerIlCandidato{CartellaModelli: c.CartellaModelli}
	for _, s := range c.Sidecar {
		r.Porte = append(r.Porte, s.Porta)
		if s.Nome == famigliaEstrazione {
			r.Programma = s.Programma
		}
	}
	return r, nil
}

// ControllaProgramma è il controllo del programma dell'estrazione della 203: percorso assoluto di un file regolare ed
// eseguibile. Per il candidato un programma che manca è un rifiuto, anche dopo la 260 (D-255).
func ControllaProgramma(p string) error { return controllaProgramma(p) }

// ControllaPortaCandidato controlla la porta del candidato come quelle dei sidecar della 203: da sidecar.PortaMinima a
// 65535, fuori dall'intervallo effimero e diversa dalle porte dei sidecar del file (quello in servizio non si tocca).
func ControllaPortaCandidato(porta int, effimere Intervallo, delFile []int) error {
	if err := leggiSidecar(new(sidecar.Comando), "porta", fmt.Sprint(porta)); err != nil {
		return err
	}
	if err := ControllaFuoriDalleEffimere(porta, effimere); err != nil {
		return err
	}
	for _, p := range delFile {
		if p == porta {
			return errors.New("la porta è quella di un sidecar del file dell'apparecchio: scegline un'altra con -porta")
		}
	}
	return nil
}

// VerificaModello è il controllo prima dell'avvio della 203 per una voce qualsiasi del catalogo: la cartella dei
// modelli in sola lettura (modelli.ControllaCartella) e il file della voce con la dimensione e lo SHA-256 del catalogo,
// sempre ricalcolato. L'errore è un sidecar.Motivo fisso («modello non verificato: …»: mai percorsi né impronte) o
// ctx.Err().
func VerificaModello(ctx context.Context, cartella string, v modelli.Voce) error {
	return controlloModello(cartella, v, &modelli.Ricordo{})(ctx)
}
