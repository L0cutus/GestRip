//go:build linux

package scambio

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

// giàNelRegistro dice se la richiesta id non si può più eseguire. Con un registro che non si legge non si sa: vale sì, e lo si
// riscrive «cominciata» con questo id, perché poteva dire proprio quello. Così il comando non chiude come se niente fosse stato
// toccato, e la richiesta dopo, con un altro id, passa. Se il comando non aspetta, o non si sa, il registro resta com'è: poteva
// parlare della richiesta di un comando ancora vivo.
func (a *ambiente) giàNelRegistro(id string) (bool, error) {
	r, err := leggiRegistro(filepath.Join(a.cartellaStato, NomeRegistro))
	switch {
	case err == nil:
		return r.Id == id, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return true, errors.Join(fmt.Errorf("il registro delle richieste %s non si legge: %w", NomeRegistro, err),
		a.segnaSeAtteso(registro{Id: id, Fase: faseCominciata}))
}

func (a *ambiente) segnaCominciata(id string) error {
	return a.scriviSegno(NomeRegistro, registro{Id: id, Fase: faseCominciata})
}

func (a *ambiente) segnaRifiutata(id string, motivo error) error {
	return a.segnaSeAtteso(registro{Id: id, Fase: faseRifiutata, Motivo: motivoPerRegistro(motivo)})
}

// segnaSeAtteso scrive il registro se il comando di r aspetta. Se non aspetta nessuno, o non si sa, non serve a niente e coprirebbe
// la richiesta di un comando ancora vivo, che così potrebbe essere eseguita due volte.
func (a *ambiente) segnaSeAtteso(r registro) error {
	if atteso, err := a.comandoAspetta(r.Id); err != nil || !atteso {
		return err
	}
	return a.scriviSegno(NomeRegistro, r)
}
