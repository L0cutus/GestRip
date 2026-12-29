# 271 — Dopo un ritorno i backup rimasti senza riga si tolgono da soli, ma solo dopo 90 giorni

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-265, D-268. **Voce:** 66. **Rischio:** alto (cancella backup).
- **Modello:** Opus. Revisione: Codex, primo giro «non si unisce»; corretta o dichiarata nei limiti. Secondo giro: da fare.

## Cosa cambia
- Prima: gli archivi fatti fra un aggiornamento e il suo ritorno perdevano la riga nel registro e restavano per sempre, sulla chiavetta e sul server.
- **Recupero** (`internal/backup/dopo_ritorno.go`): il lavoro notturno, 10 minuti dopo l'avvio e prima del suo primo giro, legge **tutti** i database messi
  da parte e copia nella tabella nuova `archivi_solo_rotazione` (0032) le righe che `verifiche_backup` non ha. In sottofondo e non all'avvio, per non
  ritardare la partenza e non pesare mentre l'aiutante prova la versione rimessa. Il database messo da parte non si apre mai: se ne apre una copia
  temporanea con il suo `-wal`, controllata e poi tolta. Prima si guarda lo spazio (due volte i file più 10 GiB). Un errore è una riga di avviso; si riprova il
  giorno dopo. Con il lucchetto dei backup occupato si riprova al giro dopo.
  Un ritorno già annotato non si ricopia.
- **Rotazione della chiavetta:** dopo le regole di sempre rilegge **un** archivio di quelli per backup e lo toglie solo se è scaduto, `verifiche_backup` non
  ha righe con quel percorso, percorso, byte e SHA-256 ricalcolato combaciano, e il file è lo stesso prima, durante e dopo la lettura. Si prova prima quello
  provato meno di recente. Ogni dubbio è un avviso e l'archivio resta. Se l'impronta è un'altra si segna e non si rilegge più.
- **Rotazione remota:** lo stesso, un archivio per turno di backup (anche con «Esegui adesso», il comando o un riavvio), riletto a flusso senza scrivere
  su disco. Si fa per ultima, con una connessione sua che si chiude dopo due ore qualunque cosa stia facendo, quando la copia remota e il backup sono già
  scritti: in quelle ore niente allarme di copia vecchia, e un blackout non perde il successo.
- **7 + 4 al loro posto:** `daTenere` sceglie fra i file presenti e non vede quelli che mancano. Qui si applica anche al registro, e ogni archivio scelto deve
  esserci con i suoi byte. Così su una chiavetta appena cambiata non si toglie niente finché i 7 + 4 non si sono riformati (circa cinque settimane).
- **Una volta sola:** `tolto_il` si scrive subito prima di cancellare. Una copia rimessa a mano lì resta; dopo un blackout in mezzo, o una cancellazione non
  riuscita, resta anche l'originale. Subito prima si riguardano lo stop, il backup appena fatto e l'archivio.
- **Orologio:** alla data si aggiunge un conto che non dipende solo dall'orologio: servono 90 turni di backup diversi dopo il ritorno. Orologio avanti: non scade
  niente prima. Orologio indietro: non scade niente. Se era indietro al momento del ritorno, i 90 giorni contano dal più tardo fra l'ultimo backup messo da
  parte e adesso. Con un'ora nel futuro nel registro dei backup non si toglie niente.
- **Chiavetta piena:** nessuna cancellazione anticipata. Il motivo del backup fallito e il riquadro rosso dicono quanti backup di prima di un ritorno
  ci sono, quanti GB e da che giorno cominciano a togliersi; per avere posto prima, una chiavetta più grande (testo approvato). Solo se lo spazio manca sulla
  chiavetta, non sul disco dei dati.
- Non parte in demo, su una copia isolata, con `-senza-lavori-automatici` e senza chiavetta configurata. Il ripristino svuota la tabella.

## Deciso
- La rotazione parte solo dopo un backup riuscito (guardia di sempre) e così resta: con la chiavetta già piena nemmeno gli archivi scaduti si tolgono da soli.

## Limiti
- Le notti senza backup (PC spento) allungano i 90 giorni di altrettante notti.
- Se i dati messi da parte non ci sono più (tolti a mano, o puliti prima del recupero) i loro archivi restano, come prima della 271.
- Le righe che stanno solo nella `archivi_solo_rotazione` di un database messo da parte (ritorni ripetuti) non si copiano: si copiano dai database messi da
  parte di allora, finché ci sono.
- Il database `prima-provata` di un rientro non si guarda.
- Una lettura sbagliata del supporto che non dà errore segna l'archivio come diverso: resta per sempre.
- Il server SFTP non dà un identificativo del file: come nella rotazione di sempre valgono tipo, byte e ora di modifica.
- Fra l'ultimo controllo e la cancellazione passa un istante, la stessa finestra della rotazione di sempre: niente quarantena.
- Su una chiavetta o un server scambiati, quando i 7 + 4 si sono riformati lì, le copie identiche già scadute si tolgono.
- Percorso riusato con un'altra impronta nella rotazione ordinaria: difetto di prima, in lista alla voce 66.
- Il database messo da parte si riconosce dal nome stretto nella cartella privata dei dati, non dal giornale dell'aiutante.
- Un ritorno senza righe da annotare si riguarda a ogni avvio (una copia del suo database).
- Se l'orologio è andato molto avanti durante un backup, gli archivi di prima di un ritorno restano finché quell'ora non passa.
- Il messaggio della chiavetta piena conta gli archivi per percorso e byte: uno con il contenuto cambiato si scopre solo quando si rilegge.
- La rilettura remota allunga il backup di quella notte, con il lucchetto dei backup preso, al più di due ore.
- Lo spazio finito sul server remoto non ha il messaggio nuovo.
- Il ripristino da un backup resta com'era: i suoi archivi senza riga non si toccano.

## Prove e mutazioni
- Giro intero con backup veri e il ritorno come resta sul disco (righe solo nel `-wal`): annotati una volta sola, originale identico al byte, ancora lì la
  notte prima della scadenza, poi tolti uno per notte. L'aiutante vero non gira in questa prova.
- Una prova per ogni guardia, chiavetta e server finto; con la tabella piena «l'ultimo verificato» (D-11) e i 7 + 4 non cambiano; una prova ferma chi usa la
  tabella fuori dalla rotazione, un'altra chi comincia a sfoltire `esecuzioni_backup`.
- La guardia dei 7 + 4 non resta ferma in un uso normale: 30 sequenze casuali di 400 giorni con più backup al giorno, verifiche fallite e PC spento anche due
  settimane. Con quasi tutti gli archivi persi il giorno 200 riparte da sola entro 60 giorni.
- Migrazione: da un database della versione precedente con dati; la precedente rifiuta quello nuovo e, dopo il ritorno, apre la copia.
- Mutazioni sulle guardie: 109, tutte uccise. Le 10 sopravvissute del primo giro dopo la revisione hanno portato prove nuove; un'altra ha mostrato una
  condizione inutile, tolta dal codice.
- Dopo le correzioni, pacchetti interi verdi: `internal/backup`, `db`, `importer`, `media`, `buste`, `pulizia`, `web` e `cmd/gestrip`; `go vet` su tutto e
  `staticcheck` sui pacchetti toccati puliti. Il comando `gestrip backup` chiama la stessa funzione del notturno, ma non ha una prova sua per il server.
- **Da fare:** `-race`, banco, CI, VM; `tools/pacchetto` e una prova di `internal/apparecchio` con i temporanei fuori dalla cartella del repo.

## Per il manuale
Fatto: capitolo 11 (quanti backup restano, poco spazio sulla chiavetta) e capitolo 15 («Cosa succede dopo il ritorno»).
