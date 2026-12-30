# 282 — Un salvataggio confermato resta anche se manca la corrente

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-281, D-284, voce 80. **Rischio:** basso nel codice, ma tocca ogni scrittura.
- **Modello:** Opus (la sessione). **Revisione:** Codex, un giro: «si unisce»; corretti i due rilievi (la scorciatoia `_sync` del driver nella prova sul codice, una frase qui sotto).

## Cosa cambia
- **`synchronous=FULL` al posto di `NORMAL`** in `internal/db`: ogni transazione confermata è sul disco prima che il programma dica «salvato». Prima lo era solo al checkpoint, e un blackout poteva
  togliere le ultime operazioni confermate.
- **Senza eccezioni:** programma, console, migrazioni, importazione, ripristino e strumenti passano da `db.Apri`. Scritto esplicito anche nelle due aperture a parte che scrivono (copia per il ritorno,
  database nuovo dell'importazione): lì FULL era già il predefinito di SQLite.
- **Non cambia** niente di quello che si vede. Le copie a caldo avevano già il loro fsync.

## Quanto costa (mediane, NORMAL → FULL, dati sintetici, giri alternati)
| Operazione | NVMe SPCC di pc-fisso, btrfs | Disco lento simulato |
|---|---|---|
| Una scheda | 0,23 → 3,73 ms | 0,22 → 14,3 ms |
| Scheda con 3 foto | 34 → 45 ms | 134 → 185 ms |
| Importazione di 20.000 buste | 4,33 → 4,55 s | nessuna differenza visibile |

Il disco lento è lo stesso NVMe con 10 ms in più a ogni fsync (strace), non un disco vero. Un fsync in più per transazione (anche per ogni file tolto dalla coda delle cancellazioni): 4 per una scheda con 3 foto, 34 in tutto per l'importazione.

## Foto e righe (letto nel codice, non provato con un blackout)
- Una foto o una firma nuova va sul disco prima della sua riga: la riga senza il file non dovrebbe succedere, né prima né adesso (tranne il caso della voce 83).
- **Un caso che FULL chiude:** la compressione conferma la riga con il file nuovo e mette in coda quello vecchio; dopo quel commit la coda delle cancellazioni toglie il file. Con NORMAL un
  blackout lì poteva riportare la riga di prima con il suo file già tolto. Vale per ogni file che passa dalla coda.

## Limiti
- Un disco che dice «scritto» tenendo i dati nella sua cache: nessuna impostazione lo ripara. Il database rovinato è la voce 81.
- Due nomi di file senza fsync della cartella: voce 83.
- La perdita vera con un blackout non è provata: servirebbe togliere la corrente a una macchina.

## Prove
- `PRAGMA synchronous` vale 2 sulla connessione di scrittura, anche riaperta, e sulle due aperture a parte. Nessun file del programma o degli strumenti lo abbassa.
- **Mutazioni:** NORMAL e OFF nel database, NORMAL nella copia per il ritorno, 1 nell'importazione: tutte prese; anche `_sync=1` e un valore messo insieme a pezzi in un file nuovo. Togliere il parametro dal database è equivalente, perché il predefinito è FULL.
- **Temporanei delle prove in `/dev/shm`: lasciati fuori.** Ogni prova crea un database con 32 migrazioni, quindi la suite si allunga. Intera, su disco, dura 557 secondi (9970 prove passate, 27 saltate).
  Spostando i due pacchetti che ci guadagnano (`internal/web`, `internal/buste`) si risparmierebbero circa 100 secondi, stimati dai tempi dei pacchetti. Ma anche lì ci sono prove su permessi e file, che devono restare sul disco.
- **`scripts/check`** 0 in 538 secondi. **CI di prova** (52633382477) e **di main** (52640943240) verdi.
- **Banco** verde: 1930 secondi contro i 1931 di prima.
