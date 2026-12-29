package scambio

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// DatiInMovimento rifiuta un'operazione nuova se l'ultimo scambio u è rimasto «dati-in-movimento» (slice 274, D-271): non si
// sa quale database è al suo posto, e l'esito di un'operazione nuova coprirebbe l'unica traccia di dove sono i dati. Lo usano
// l'aiutante, prima di scrivere qualunque esito, e i comandi aggiorna, torna-indietro, import e restore. Il
// torna-indietro sullo stesso aggiornamento si rifiuta comunque, anche dopo la risoluzione (controllaRiferimento).
//
// Il rifiuto cade solo quando il tecnico ha risolto a mano proprio quell'operazione: una risoluzione, nel giornale di adesso o
// nello storico della cartella dei dati (chi inizia un'operazione archivia il giornale di prima), rimanda a un giornale con lo
// stesso id. Nel dubbio, con un file che manca o non si legge, il rifiuto resta. Il giornale lo scrive l'utente del servizio:
// la risoluzione toglie solo questo rifiuto, ogni altro controllo dell'aiutante resta.
func DatiInMovimento(dati string, u aggiorna.Scambio) error {
	if u.Esito != aggiorna.EsitoDatiInMovimento {
		return nil
	}
	err := risoltaAMano(dati, u.Id)
	if err == nil {
		return nil
	}
	return fmt.Errorf("un'operazione di prima si è fermata mentre spostava i dati («%s», da %s a %s, id %s): non si sa quale "+
		"database è al suo posto, i dati messi da parte sono, in tutto o in parte, in %s. Serve il tecnico: finché non ha "+
		"controllato e risolto quell'operazione a mano non se ne fanno altre (%w)", u.Esito, u.Da, u.A, u.Id, u.DatiNuovi, err)
}

// risoltaAMano cerca la risoluzione a mano dell'operazione id. Senza, l'errore dice quale file manca o non si legge.
func risoltaAMano(dati, id string) error {
	let := giornale.Leggi(dati)
	if let.Stato == giornale.Illeggibile {
		return fmt.Errorf("%s non si legge: %s", let.Percorso, let.Problema)
	}
	regs, err := giornale.Storico(dati)
	if err != nil {
		return fmt.Errorf("in %s: %w", dati, err)
	}
	if let.Reg != nil {
		regs = append(regs, *let.Reg)
	}
	var rotti error
	for _, r := range regs {
		if r.Risolta == nil {
			continue
		}
		prima, err := giornale.LeggiStorico(dati, r.Risolta.Storico)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			rotti = errors.Join(rotti, fmt.Errorf("manca %s, il giornale di un'operazione risolta a mano",
				filepath.Join(dati, r.Risolta.Storico)))
		case err != nil:
			rotti = errors.Join(rotti, fmt.Errorf("in %s: %w", dati, err))
		case prima.Id == id:
			return nil
		}
	}
	if rotti != nil {
		return rotti
	}
	return fmt.Errorf("né %s né i giornali di prima accanto dicono che è stata risolta a mano", let.Percorso)
}
