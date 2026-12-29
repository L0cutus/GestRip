package scambio

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Il registro dell'ultima richiesta di scambio (slice 274, D-271): un file di root con id, fase e motivo. Lo scrive solo
// l'aiutante, per una richiesta che il suo comando sta aspettando. Una richiesta già nel registro non si esegue più, e da
// «cominciata» non si passa mai a «rifiutata» (il contrario sì, se il registro per un momento non si legge: il comando allora aspetta):
//   - «cominciata», prima di toccare qualunque cosa per lei;
//   - «rifiutata», se non si è toccato niente e nello stato non si può scrivere (non si legge, o ha un «dati-in-movimento» di
//     un'altra operazione): il comando che la legge chiude subito, invece di aspettare fino alla scadenza.

const (
	faseCominciata = "cominciata"
	faseRifiutata  = "rifiutata"
)

type registro struct {
	Id     string `json:"id"`
	Fase   string `json:"fase"`
	Motivo string `json:"motivo"` // solo con «rifiutata»
}

const (
	motivoRegistroMassimo = 2 << 10  // byte del motivo
	fileRegistroMassimo   = 16 << 10 // nel JSON un byte ne può prendere sei
)

// motivoPerRegistro taglia un motivo troppo lungo, che renderebbe il registro illeggibile.
func motivoPerRegistro(motivo error) string {
	m := strings.ToValidUTF8(motivo.Error(), "?")
	if len(m) > motivoRegistroMassimo {
		n := motivoRegistroMassimo
		for !utf8.RuneStart(m[n]) {
			n--
		}
		m = m[:n] + "…"
	}
	return m
}

// RifiutataSenzaToccare dà il motivo se nel registro la richiesta id è «rifiutata»: servizio, versioni e dati non sono stati
// toccati, e non lo saranno più per lei. Un registro che manca, di un'altra richiesta, «cominciata» o che non si capisce vale no.
func RifiutataSenzaToccare(file, id string) (string, bool) {
	r, err := leggiRegistro(file)
	if err != nil || r.Id != id || r.Fase != faseRifiutata {
		return "", false
	}
	return r.Motivo, true
}

func leggiRegistro(file string) (r registro, err error) {
	visto, err := os.Lstat(file)
	if err != nil {
		return registro{}, err
	}
	if !visto.Mode().IsRegular() {
		return registro{}, errors.New("non è un file normale")
	}
	f, err := os.Open(file)
	if err != nil {
		return registro{}, err
	}
	defer func() { _ = f.Close() }() // solo lettura
	aperto, err := f.Stat()
	if err != nil {
		return registro{}, err
	}
	if !os.SameFile(visto, aperto) {
		return registro{}, errors.New("cambiato durante l'apertura")
	}
	b, err := io.ReadAll(io.LimitReader(f, fileRegistroMassimo+1))
	if err != nil {
		return registro{}, err
	}
	if len(b) > fileRegistroMassimo {
		return registro{}, errors.New("troppo grande")
	}
	if err := jsonv2.Unmarshal(b, &r, jsonv2.RejectUnknownMembers(true)); err != nil {
		return registro{}, err
	}
	if !aggiorna.IdValido(r.Id) || (r.Fase != faseCominciata && r.Fase != faseRifiutata) || (r.Fase == faseRifiutata) != (r.Motivo != "") {
		return registro{}, errors.New("campi non validi")
	}
	return r, nil
}
