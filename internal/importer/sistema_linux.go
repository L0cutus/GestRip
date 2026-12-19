package importer

import "github.com/L0cutus/gestrip/internal/disco"

// rinominaSenzaSovrascrivere dà a da il nome a solo se a non c'è (disco.RinominaSenzaSovrascrivere,
// renameat2 con RENAME_NOREPLACE): qualunque nome che c'è già dà EEXIST. rename(2) da solo
// sostituirebbe una cartella vuota comparsa nel frattempo (e un file, se da fosse un file).
func rinominaSenzaSovrascrivere(da, a string) error { return disco.RinominaSenzaSovrascrivere(da, a) }

// spazioLiberoDi dà i byte liberi per l'utente nella cartella (disco.SpazioLibero: Bavail × Frsize
// di statfs, Bsize se Frsize è 0).
func spazioLiberoDi(dir string) (uint64, error) { return disco.SpazioLibero(dir) }
