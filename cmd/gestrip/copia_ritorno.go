package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// errUsoCopia: argomenti sbagliati di gestrip copia-per-il-ritorno.
var errUsoCopia = errors.New("uso: gestrip " + scambio.ComandoCopia + " ID   (la lancia l'aiutante dello scambio, " +
	"come utente del servizio, con GestRip fermo: non serve lanciarla a mano)")

// comandoCopiaPerIlRitorno è `gestrip copia-per-il-ritorno ID` (slice 212, D-222): la copia del database di prima per
// il ritorno automatico. La lancia l'aiutante dello scambio con il binario della versione di PRIMA (mai la nuova),
// come utente del servizio, con gestrip.service fermo: root non apre mai SQLite. Percorsi fissi: il database
// dati/gestrip.db, la copia dati/scambio-prima/<ID>/gestrip.db (cartelle 0700 create qui; quella dell'ID non deve
// esistere). La copia è db.CopiaPerIlRitorno: VACUUM INTO, chiave del server rinnovata (D-171), journal DELETE,
// verifica. Root la controlla dopo (internal/scambio) e, solo se la nuova non risponde, la rimette al posto del
// database.
func comandoCopiaPerIlRitorno(ctx context.Context, args []string, dati string, o clock.Orologio) error {
	if err := rifiutaRoot(); err != nil {
		return err
	}
	if len(args) != 1 || !aggiorna.IdValido(args[0]) {
		return errUsoCopia
	}
	id := args[0]
	// Lanciata a mano aprirebbe un database che l'aiutante può star spostando (voce 75, slice 283). Quando la lancia lui il comando
	// aspetta con i due lucchetti: l'ha controllato subito prima di fermare il servizio. Se è morto durante la fermata la copia si rifiuta
	// e l'aiutante chiude con «fallito-prima», senza aver toccato niente.
	let := giornale.Leggi(dati)
	if let.Stato != giornale.InCorso || let.Reg.Id != id || let.Reg.Operazione != operazioneAggiornamento || !giornale.AggiornamentoInCorso(dati) {
		return fmt.Errorf("copia per il ritorno: l'aggiornamento %s non è in corso: non ho fatto niente", id)
	}
	percorso := filepath.Join(dati, scambio.NomeDatabase)
	// Il database deve esserci ed essere il file stesso: db.Apri ne creerebbe uno vuoto.
	if st, err := os.Lstat(percorso); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("copia per il ritorno: il database %s non c'è o non è un file normale: %v", percorso, err)
	}
	if err := databaseNonVuoto(percorso, false); err != nil { // slice 288: db.Apri lo riempirebbe
		return fmt.Errorf("copia per il ritorno: %w", err)
	}
	copie := filepath.Join(dati, scambio.CartellaCopie)
	if err := os.Mkdir(copie, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("copia per il ritorno: %w", err)
	}
	if st, err := os.Lstat(copie); err != nil || !st.IsDir() {
		return fmt.Errorf("copia per il ritorno: %s non è una cartella (o è un collegamento simbolico): %v", copie, err)
	}
	cartella := filepath.Join(copie, id)
	if err := os.Mkdir(cartella, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("copia per il ritorno: la cartella %s c'è già: non la sovrascrivo", cartella)
		}
		return fmt.Errorf("copia per il ritorno: %w", err)
	}
	d, err := db.ApriEsistente(percorso)
	if err != nil {
		return fmt.Errorf("copia per il ritorno: %w", err)
	}
	errC := d.CopiaPerIlRitorno(ctx, filepath.Join(cartella, scambio.NomeDatabase), o)
	if err := errors.Join(errC, d.Chiudi()); err != nil {
		return fmt.Errorf("copia per il ritorno: %w", err)
	}
	if err := errors.Join(sincronizzaCartella(cartella), sincronizzaCartella(copie)); err != nil {
		return fmt.Errorf("copia per il ritorno (fsync delle cartelle): %w", err)
	}
	return nil
}
