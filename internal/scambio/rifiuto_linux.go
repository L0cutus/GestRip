//go:build linux

package scambio

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// segnaRifiuto scrive il segno del rifiuto, quando la richiesta è già stata tolta. L'ordine conta poco: con un blackout prima
// del segno, o prima che il comando lo legga, il giornale resta «interrotta» come senza segno.
//
// Con lo stato illeggibile, o di un'altra operazione, non si sa se un giro di prima ha già cominciato questa stessa richiesta: con
// una traccia sul disco, o nel dubbio, il segno non si scrive.
func (a *ambiente) segnaRifiuto(id string, motivo error) error {
	err := a.maiCominciata(id)
	if err == nil {
		err = a.scriviSegno(NomeRifiuto, nuovoRifiuto(id, motivo))
	}
	if err != nil {
		return fmt.Errorf("segno del rifiuto non scritto, il comando aspetta fino alla scadenza: %w", err)
	}
	return nil
}

// maiCominciata: nessuna versione copiata per l'operazione id, nessuna copia del database di prima e niente messo da parte.
func (a *ambiente) maiCominciata(id string) error {
	switch i, err := a.leggiInstallazione(); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("%s: %w", nomeInstallazione, err)
	case i.Id == id:
		return fmt.Errorf("la richiesta %s ha già copiato la versione %s", id, i.Versione)
	}
	for _, c := range []struct {
		cartella string
		sua      func(nome string) bool
	}{
		{"", func(n string) bool { return strings.HasPrefix(n, PrefissoDopo+id) }},
		{CartellaCopie, func(n string) bool { return n == id }},
		{CartellaMessiDaParte, func(n string) bool { return strings.HasSuffix(n, "-"+id) }},
	} {
		voci, err := os.ReadDir(filepath.Join(a.cartellaDati, c.cartella))
		if c.cartella != "" && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, v := range voci {
			if c.sua(v.Name()) {
				return fmt.Errorf("la richiesta %s è già stata cominciata: c'è %s", id, filepath.Join(c.cartella, v.Name()))
			}
		}
	}
	return nil
}

// togliRifiuto toglie il segno di un giro passato. L'id basta già a non farlo valere per un'altra richiesta.
func (a *ambiente) togliRifiuto() error {
	err := os.Remove(filepath.Join(a.cartellaStato, NomeRifiuto))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("segno del rifiuto di prima: %w", err)
	}
	return nil
}
