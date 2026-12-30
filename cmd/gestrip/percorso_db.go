package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// percorsoDelDatabase è il valore di -db assoluto e ripulito, una volta sola per ogni comando, appena letti gli argomenti (slice 284,
// D-286): la cartella del giornale, dei lucchetti e dei segreti è così quella del file che db.Apri apre davvero. Con «gestrip.db/.» erano
// due cartelle diverse. Un relativo parte dalla cartella corrente vera, non da PWD, che dopo un collegamento è un'altra: è il file che
// mostra ls. Vuoto o una cartella: rifiuto, altrimenti si guarderebbe il giornale della cartella sopra. I messaggi non dicono il
// percorso: esporta-dettati non ne scrive (può esserci il nome di un cliente).
// Resta un caso: con «link/../gestrip.db» i «..» si tolgono dal testo, senza seguire il collegamento.
func percorsoDelDatabase(scritto string) (string, error) {
	if strings.TrimSpace(scritto) == "" {
		return "", errors.New("-db è vuoto: indica il file del database. Non ho fatto niente")
	}
	p := filepath.Clean(scritto)
	if !filepath.IsAbs(p) {
		qui, err := cartellaCorrente()
		if err != nil {
			return "", fmt.Errorf("-db è un percorso relativo e la cartella corrente non si legge (%w): indica il percorso intero. "+
				"Non ho fatto niente", err)
		}
		p = filepath.Join(qui, p)
	}
	// Un errore qui (non c'è, o non si può guardare) lo dicono i controlli di ogni comando.
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return "", errors.New("-db è una cartella: indica il file del database, di solito gestrip.db. Non ho fatto niente")
	}
	return p, nil
}
