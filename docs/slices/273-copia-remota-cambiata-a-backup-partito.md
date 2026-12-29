# 273 — La copia remota spenta o cambiata a backup partito non si fa più

- **Via:** coordinatore, 29/12/2026. **Decisione:** D-270. **Voce:** 69. **Rischio:** basso.
- **Modello:** Opus. Revisione: Codex, primo giro «non si unisce»: 1 alta (una finestra fra l'ultima rilettura e il caricamento), 2 medie, 1 bassa, tutte corrette.
  Secondo giro «non si unisce»: 1 media e 2 basse corrette; 1 alta non accolta (il file a metà di un caricamento non riuscito si toglie anche dopo il cambio: vedi i limiti).

## Cosa cambia
- Prima: la configurazione della copia remota si leggeva solo all'inizio del backup. Spenta o cambiata nelle ore dopo, la copia andava lo stesso sul server di prima, e lì la rotazione
  cancellava gli archivi vecchi.
- **Ora `Remoto.Copia` la rilegge:** prima di collegarsi, prima di togliere ogni `.pending` rimasto (è già una cancellazione), subito prima di caricare e prima della rotazione. Salvata di nuovo
  uguale va bene. Vale per il backup notturno, «Esegui adesso» e il comando.
- **Spenta o cambiata prima del caricamento:** dal momento in cui il cambio si vede non parte più niente verso il server, neanche una cancellazione. Vale
  anche se intanto il server di prima dà errore. Nello storico il backup è «riuscito, con un avviso», con «copia remota saltata» e il perché. Nessuna riga in `copie_remote`: una
  riga «fallita» farebbe partire un allarme per una cosa voluta dal titolare.
- **Illeggibile prima del caricamento:** niente sul server, riga «fallita» con codice «configurazione», come prima quando era illeggibile dall'inizio.
- **Durante il caricamento:** l'archivio arriva sul server di prima e resta registrato; nessun archivio si toglie, neanche quelli di prima di un ritorno (271). Riga «avviso» con codice «rotazione».
- L'esito non dice mai «riuscita». Il backup sulla chiavetta resta valido.

## Limiti
- **Un caricamento già partito non si interrompe:** il cambio si vede alla fine, e l'archivio di quella notte resta sul server di prima.
- **Se quel caricamento non riesce**, il file a metà appena creato si toglie dal server di prima anche dopo il cambio, e l'esito è «fallita» con il suo motivo. Non è un backup di nessuno, e
  lasciarlo occuperebbe posto su un server che il programma non guarda più.
- Quell'archivio conta come copia buona per l'avviso delle 26 ore, anche se la destinazione è già un'altra. Succedeva già cambiando server subito dopo un backup.
- Dopo un cambio l'avviso delle 26 ore può scattare prima del backup dopo: è vero, la copia manca.
- Fra una rilettura e quello che segue passa un istante, e la rotazione (secondi) non la rifà per ogni archivio: un cambio proprio lì non si vede.
- Il comando `gestrip backup` non scrive nello storico: lì il motivo si vede solo a schermo. Esce con un errore, come per ogni altro avviso.

## Prove
- Spenta, cambiata, illeggibile e salvata uguale, in cinque momenti, con il giro notturno intero e il server finto: file sul server, storico, riga, connessioni aperte.
- Spenta: nessun allarme, né subito né due notti dopo. Cambiata: il backup dopo va nella destinazione nuova e quella di prima non si tocca.
- Lo stop e il tempo massimo arrivati a rilettura cominciata restano tali. Quello che si legge nella console.
- Prove vecchie cambiate: due cambiavano la configurazione solo in memoria; ora la salvano.
- Il server di prima che dà errore dopo il cambio; tre `.pending` e il cambio dopo il primo.
- Mutazioni: 14 su 14 uccise.
- Banco: non serve, `serve`, rotte e pagine non cambiano (nella pagina Backup cambia solo il testo del motivo).
- `scripts/check` 0 su `8cd2e87` (353 voci, 301 chiuse, 0 rosse); `-race` verde su `internal/backup`; CI di prova verde (52471514257).
- **Dentro anche, in un commit a parte di sole prove:** `portaLiberaServe` poteva pescare a caso la 27301, la porta fissa del sidecar nel file di prova, e
  `TestCandidatoDalFileDellApparecchio` cadeva (CI di `9d4e007`). Ora 27301, 27302 e 27303 sono escluse; altri pescaggi a caso di porte non ce ne sono.

## Per il manuale
- Se spegni o cambi la copia remota mentre un backup è in corso, quel backup resta solo sulla chiavetta: nello storico leggi «copia remota saltata» e il perché.
- Se l'hai cambiata, la nuova destinazione parte dal prossimo backup. Per farlo subito premi «Esegui adesso».
- Se il caricamento era già partito, quell'archivio finisce sul server di prima. In quel giro lì il programma non toglie i backup vecchi.
