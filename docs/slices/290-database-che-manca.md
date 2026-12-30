# Slice 290: il database che manca (D-293, voce 93)

**Problema.** `db.Apri` crea il file se non c'è. In un negozio che ha già lavorato, con `gestrip.db` sparito, GestRip ripartiva vuoto; con la
cartella `media` accanto invece non partiva, senza pagina, e il messaggio consigliava di togliere «i resti», cioè le foto dei clienti.

**Che cosa cambia**
- `backup.ControllaMancante`: il database manca e accanto c'è `.lucchetto-backup`, `media` (anche vuota) o un `-wal` non vuoto. `serve` mostra la
  pagina di blocco, con un motivo nuovo; se l'aiutante sta aspettando proprio questa versione esce con un errore, come per il database rovinato.
- I soli resti di un import (`.gestrip-import-*`) restano un errore. Nessun messaggio, di `serve` o di `import`, dice più di togliere qualcosa.
- Solo chi deve creare un database può farlo. `db.Apri` (crea se manca) resta a `serve` quando la prima installazione è riconosciuta, all'import e al
  ripristino, che lo costruiscono in una cartella loro. Tutti gli altri usano `db.ApriEsistente`: un file sparito fra il controllo e l'apertura è un errore.
- Il collegamento in scrittura usa `mode=rw`: nemmeno una connessione riaperta dal driver crea il file.
- Il segno `.lucchetto-backup` nasce dopo le migrazioni e **prima di aprire le porte**; se non si può scrivere in modo durevole `serve` lo toglie e non parte. Se
  c'è già, la cartella si risincronizza a ogni avvio, e un guasto è solo un avviso. Prima lo creava la
  pulizia dei backup, e un errore era solo una riga.
- Un database SQLite buono ma senza tabelle, dove il negozio ha già lavorato, vale come rovinato: fino alla 289 ne nasceva uno.
- `import` rifiuta una destinazione con accanto un `-wal` o un `-journal`: sono di un altro database, e SQLite li applicherebbe a quello nuovo.

**Il file che sparisce mentre `serve` lavora** (provato). Il backup fallisce prima di scrivere e la rotazione non parte. Dopo una scrittura
interrotta il driver butta la connessione e ne apre un'altra: senza `mode=rw` nasceva un file vuoto di 4096 byte.

**Non cambia:** la prima installazione, `import` e `restore`. Le frasi nuove della pagina di blocco (`internal/web/blocco.go`) sono approvate da Stefano il
30/12/2026 (C-153); i commenti nel codice e nella prova dicono ancora «provvisorie» e si correggono con la 291.

**Fuori tema, una riga:** `internal/scambio/sistema_altri.go` (289a) non si compilava fuori da Linux, mancava l'import di `io`.

**Revisione:** Codex. Primo giro 7 rilievi (2 alti, 3 medi, 2 bassi), secondo 3 (2 alti, 1 medio), terzo 2 (1 alto, 1 medio), tutti corretti; l'ultima correzione l'ha riletta il coordinatore.

**Limite accettato:** il segno si può ancora perdere se insieme il processo è ucciso fra la sua creazione e la sincronizzazione, quella dell'avvio dopo
fallisce, un blackout ne perde il nome, e poi sparisce il database in un negozio senza foto.

**Voce 97:** chiusa con una riga in `deploy/README.md`.

**Prove:** mutazioni 29 su 29 uccise; `scripts/check` 0 su `99815ff`; CI di prova verde (52794819187, su `6963689`: lo stesso codice più la ripresa). **Banco:** verde il 30/12, uno solo con la 291: numeri e impronta in `291-comando-morto.md`.
