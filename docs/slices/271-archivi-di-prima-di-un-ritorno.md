# 271 — Dopo un ritorno i backup rimasti senza riga si tolgono da soli, ma solo dopo 90 giorni

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-265, D-268. **Voce:** 66. **Rischio:** alto (cancella backup).
- **Modello:** Opus. Revisione: da fare.

## Cosa cambia
- Prima: gli archivi fatti fra un aggiornamento e il suo ritorno perdevano la riga nel registro e restavano per sempre, sulla chiavetta e sul server.
- **Recupero** (`internal/backup/dopo_ritorno.go`): il lavoro notturno, 10 minuti dopo l'avvio e prima del suo primo giro, legge **tutti** i database messi
  da parte e copia nella tabella nuova `archivi_solo_rotazione` (0032) le righe che `verifiche_backup` non ha. In sottofondo e non all'avvio, per non
  ritardare la partenza e non pesare mentre l'aiutante prova la versione rimessa. Il database messo da parte non si apre mai: se ne apre una copia
  temporanea con il suo `-wal`, controllata e poi tolta. Prima si guarda lo spazio (due volte i file più 10 GiB). Un errore è una riga di avviso; si riprova il
  giorno dopo. Con il lucchetto dei backup occupato si riprova al giro dopo.
- **Rotazione della chiavetta:** dopo le regole di sempre toglie un archivio di quelli solo se è scaduto, `verifiche_backup` non ha righe con quel percorso,
  percorso, byte e SHA-256 ricalcolato combaciano, e il file è lo stesso prima, durante e dopo la lettura. Ogni dubbio è un avviso e l'archivio resta.
  Se l'impronta è un'altra si segna e non si rilegge più.
- **Rotazione remota:** lo stesso, un archivio per notte, riletto a flusso senza scrivere su disco, in al più due ore. Si prova prima quello provato meno di
  recente. Se non riesce, l'archivio resta e la copia della notte è comunque buona.
- **Orologio:** alla data si aggiunge un conto che non dipende solo dall'orologio: servono 90 turni di backup diversi dopo il ritorno. Orologio avanti: non scade
  niente prima. Orologio indietro: non scade niente. Se era indietro al momento del ritorno, i 90 giorni contano dal più tardo fra l'ultimo backup messo da
  parte e adesso.
- **Chiavetta piena:** nessuna cancellazione anticipata. Il motivo del backup fallito e il riquadro rosso dicono quanti backup di prima di un ritorno
  ci sono, quanti GB e da che giorno si tolgono da soli; per avere posto prima, l'assistenza.
- Non parte in demo, su una copia isolata, con `-senza-lavori-automatici` e senza chiavetta configurata. Il ripristino svuota la tabella.

## Da decidere
- La rotazione parte solo dopo un backup riuscito (guardia di sempre). Con la chiavetta già piena il backup non riesce, quindi nemmeno gli archivi già
  scaduti si tolgono da soli: il messaggio lo dice («dopo un backup riuscito»). Il rimedio è il pulsante della voce 67.

## Limiti
- Le notti senza backup (PC spento) allungano i 90 giorni di altrettante notti.
- Se i dati messi da parte non ci sono più (tolti a mano, o puliti prima del recupero) i loro archivi restano, come prima della 271.
- Le righe che stanno solo nella `archivi_solo_rotazione` di un database messo da parte (ritorni ripetuti) non si copiano: si copiano dai database messi da
  parte di allora, finché ci sono.
- Il database `prima-provata` di un rientro non si guarda.
- Una lettura sbagliata del supporto che non dà errore segna l'archivio come diverso: resta per sempre.
- Il server SFTP non dà un identificativo del file: come nella rotazione di sempre valgono tipo, byte e ora di modifica.
- Fra l'ultimo controllo e la cancellazione passa un istante, come nella rotazione di sempre.
- La rilettura remota allunga il backup di quella notte, con il lucchetto dei backup preso, al più di due ore.
- Lo spazio finito sul server remoto non ha il messaggio nuovo.
- Il ripristino da un backup resta com'era: i suoi archivi senza riga non si toccano.

## Prove e mutazioni
- Giro intero con backup veri e il ritorno come resta sul disco (righe solo nel `-wal`): annotati una volta sola, originale identico al byte, ancora lì la
  notte prima della scadenza, tolti la notte dopo. L'aiutante vero non gira in questa prova.
- Una prova per ogni guardia, chiavetta e server finto; con la tabella piena «l'ultimo verificato» (D-11) e i 7 + 4 non cambiano; una prova ferma chi usa la
  tabella fuori dalla rotazione.
- Migrazione: da un database della versione precedente con dati; la precedente rifiuta quello nuovo e, dopo il ritorno, apre la copia.
- Mutazioni sulle guardie: 79, tutte uccise nell'ultimo giro. Le sopravvissute dei giri prima hanno portato prove nuove; per due la condizione era un doppione
  di un'altra guardia ed è stata tolta dal codice.
- Suite intera una volta dopo il rebase sulla 270 (`cmd/gestrip`, `internal/...`, `tools/...`): due prove con gli elenchi da aggiornare per la tabella nuova
  (`internal/importer`, `internal/media`), corrette e rifatte verdi. Restano rosse `tools/pacchetto` e una di `internal/apparecchio` perché i temporanei
  stavano dentro la cartella del repo (percorso rifiutato o scambiato dalla prova): da rifare con i temporanei fuori. `go vet` e `staticcheck` (pacchetti toccati) puliti.
- **Da fare:** `-race`, banco, CI, VM.

## Per il manuale
Fatto: capitolo 11 (quanti backup restano, poco spazio sulla chiavetta) e capitolo 15 («Cosa succede dopo il ritorno»).
