# Slice 294: le prove di `internal/web` più veloci

Solo prove, nessuna modifica al programma, niente banco. Quasi ogni prova di `internal/web` creava un database e ci applicava tutte le migrazioni (circa 110 ms).
Ora il database vuoto migrato si prepara una volta per processo (`internal/web/db_prova_test.go`) e ogni prova ne riceve una copia sua.

- La copia si legge a database chiuso, e il modello si rifiuta se accanto è rimasto un `-wal`, uno `-shm` o un `-journal`.
- Ogni prova chiama ancora `Migra`, che non trova niente da applicare e controlla nomi e impronte. L'ora scritta in `schema_migrations` è quella del modello: nessuna prova la usa.
- `TestConModello`: la copia ha lo stesso schema e le stesse righe di un database migrato da capo, e una scrittura in una copia non si vede nell'altra.
- Cambiati 48 punti in 42 file, solo la riga di `db.Apri`. Le prove delle migrazioni (`internal/db`) non cambiano. Niente prove in parallelo, niente `TMPDIR` in RAM.

**Misura** (31/12/2026, pc-fisso, due giri alternati, prove divise in 6 processi): somma delle durate da 439 e 425 s a 280 e 284 s, circa il 35% in meno. Elenco ed esiti
uguali, sottoprove comprese (7 saltate anche prima), più `TestConModello`.

**Esito:** `scripts/check` 0 in 436 s (prima 559 e 565 s), con l'esito del banco della 291.

**Per il manuale:** niente di visibile.
