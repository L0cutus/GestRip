package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/L0cutus/gestrip/internal/importer"
)

// percorsoAssoluto è un percorso scritto in un comando, assoluto e ripulito. Un relativo parte dalla cartella corrente vera, non da PWD, che
// dopo un collegamento è un'altra: è il file che mostra ls. Lo usano -db, la cartella di restore e i percorsi di import, che devono
// scegliere lo stesso posto.
func percorsoAssoluto(scritto string) (string, error) {
	if filepath.IsAbs(scritto) {
		return filepath.Clean(scritto), nil
	}
	qui, err := cartellaCorrente()
	if err != nil {
		return "", fmt.Errorf("percorso relativo, e la cartella corrente non si legge (%w): indica il percorso intero. Non ho fatto niente", err)
	}
	return filepath.Join(qui, scritto), nil
}

// assolutiDiImport rende assoluti i percorsi di import; quelli non dati restano vuoti.
func assolutiDiImport(o *importer.Opzioni) error {
	for _, p := range []*string{&o.Sorgente, &o.Destinazione, &o.Report, &o.Media, &o.Miniature} {
		if *p == "" {
			continue
		}
		var err error
		if *p, err = percorsoAssoluto(*p); err != nil {
			return err
		}
	}
	return nil
}

// percorsoDelDatabase è il valore di -db assoluto e ripulito, una volta sola per ogni comando, appena letti gli argomenti (slice 284,
// D-286): la cartella del giornale, dei lucchetti e dei segreti è così quella del file che db.Apri apre davvero. Con «gestrip.db/.» erano
// due cartelle diverse. Vuoto o una cartella: rifiuto, altrimenti si guarderebbe il giornale della cartella sopra. I messaggi non dicono il
// percorso: esporta-dettati non ne scrive (può esserci il nome di un cliente).
// Resta un caso: con «link/../gestrip.db» i «..» si tolgono dal testo, senza seguire il collegamento.
func percorsoDelDatabase(scritto string) (string, error) {
	if strings.TrimSpace(scritto) == "" {
		return "", errors.New("-db è vuoto: indica il file del database. Non ho fatto niente")
	}
	p, err := percorsoAssoluto(scritto)
	if err != nil {
		return "", err
	}
	// Un errore qui (non c'è, o non si può guardare) lo dicono i controlli di ogni comando.
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return "", errors.New("-db è una cartella: indica il file del database, di solito gestrip.db. Non ho fatto niente")
	}
	return p, nil
}
