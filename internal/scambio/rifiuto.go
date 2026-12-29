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

// Il segno del rifiuto (slice 274, D-271): in due casi l'aiutante rifiuta una richiesta e non può scriverlo nello stato, perché
// non si legge o perché coprirebbe un «dati-in-movimento». Senza un segno il comando aspetterebbe fino alla scadenza e il giornale
// resterebbe «fallita senza ritorno», con GestRip fermo per un'operazione che non ha toccato niente.

type rifiuto struct {
	Id     string `json:"id"`
	Motivo string `json:"motivo"`
}

const (
	motivoRifiutoMassimo = 2 << 10  // byte del motivo
	fileRifiutoMassimo   = 16 << 10 // nel JSON un byte ne può prendere sei
)

// nuovoRifiuto taglia un motivo troppo lungo, che renderebbe il segno illeggibile.
func nuovoRifiuto(id string, motivo error) rifiuto {
	m := strings.ToValidUTF8(motivo.Error(), "?")
	if len(m) > motivoRifiutoMassimo {
		n := motivoRifiutoMassimo
		for !utf8.RuneStart(m[n]) {
			n--
		}
		m = m[:n] + "…"
	}
	return rifiuto{Id: id, Motivo: m}
}

// RifiutataSenzaToccare dà il motivo se l'aiutante ha lasciato il segno del rifiuto per la richiesta id: servizio, versioni e
// dati non li ha toccati. Un segno che manca, di un'altra richiesta, che non è un file normale o che non si capisce per intero
// vale no: chi aspetta continua ad aspettare.
func RifiutataSenzaToccare(file, id string) (string, bool) {
	r, err := leggiRifiuto(file)
	if err != nil || !aggiorna.IdValido(id) || r.Id != id || r.Motivo == "" {
		return "", false
	}
	return r.Motivo, true
}

func leggiRifiuto(file string) (r rifiuto, err error) {
	visto, err := os.Lstat(file)
	if err != nil {
		return rifiuto{}, err
	}
	if !visto.Mode().IsRegular() {
		return rifiuto{}, errors.New("non è un file normale")
	}
	f, err := os.Open(file)
	if err != nil {
		return rifiuto{}, err
	}
	defer func() { _ = f.Close() }() // solo lettura
	aperto, err := f.Stat()
	if err != nil {
		return rifiuto{}, err
	}
	if !os.SameFile(visto, aperto) {
		return rifiuto{}, errors.New("cambiato durante l'apertura")
	}
	b, err := io.ReadAll(io.LimitReader(f, fileRifiutoMassimo+1))
	if err != nil {
		return rifiuto{}, err
	}
	if len(b) > fileRifiutoMassimo {
		return rifiuto{}, errors.New("troppo grande")
	}
	if err := jsonv2.Unmarshal(b, &r, jsonv2.RejectUnknownMembers(true)); err != nil {
		return rifiuto{}, err
	}
	return r, nil
}
