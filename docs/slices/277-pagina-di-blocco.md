# 277 — Pagina di blocco nel browser quando GestRip è fermo

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-274, D-276, D-277 (frasi, C-137), C-134. **Rischio:** medio.
- **Modello:** Opus. **Revisione:** Codex, due giri in sola lettura: al primo «non si unisce» (2 alte, 2 medie, 2 basse), al secondo «si unisce» con 2 basse sulle prove, corrette.
  La media su `posa.sh` è la voce 78. Coordinatore: approvata senza correzioni, anche l'uscita ogni 10 minuti.

## Cosa cambia
- **Con il giornale «interrotta», «fallita senza ritorno» o illeggibile** `serve` scrive il messaggio nel registro come prima e, invece di uscire, tiene aperte le due facce con
  una pagina che dice che cosa è successo e che cosa fare (`cmd/gestrip/pagina_blocco.go`, `internal/web/blocco.go`).
- **503 a tutto**, con ogni metodo, senza cache; `/healthz` dice «unavailable». Niente database, lucchetti o scritture; il gestore non legge il corpo delle richieste.
- **Se ne va da sola:** ogni 5 secondi confronta i byte di `giornale.json` e `stato.json` con quelli letti prima della ripresa. Se cambiano esce con errore e systemd riavvia
  dopo 30 secondi. Uno stop esce con 0.
- **Riprova comunque ogni 10 minuti** (dopo il primo giro di Codex): un intoppo passeggero può non cambiare nessuno dei due file, e la pagina resterebbe per sempre dove prima bastava il
  riavvio di systemd. In quei 30 secondi il browser non si collega.
- **Esce come prima, senza aprire porte:** «in corso», versione che non è quella corrente (con qualunque giornale fermo), demo, configurazione illeggibile, indirizzi o porte non ammessi, ripresa da ritentare.
- **Ripresa da ritentare** (`daRifare`, non era nel perimetro): se la chiusura del giornale o la richiesta all'aiutante non riescono (lucchetti tenuti da un altro comando, disco
  pieno), nessuno dei due file cambia. Prima ci riprovava systemd ogni 30 secondi, e continua a farlo.
- **Clienti:** la frase nuova vale anche per una copia ripristinata e isolata.
- **Controllo e apertura delle facce** sono funzioni sole, usate da `serve` e dalla pagina (`controllaFacce`, `apriFacce`, `accendiFacce`).

## Chi guardava se GestRip è spento
- **Comandi di console, `aggiorna`, `torna-indietro`, `giornale risolvi`, `restore`, `import`:** guardano lucchetti e giornale, mai il servizio. Non cambia niente.
- **Aiutante:** vuole `/healthz` 200 «ok». La ripresa della 276 vede il 503, ferma la pagina e va avanti; in quella della 269 l'avvio finale non fa niente e la pagina esce perché
  è cambiato `stato.json`.
- **Soglia dei riavvii:** con il comando vivo il giornale è «in corso» e la pagina non c'è. Se il comando muore, la versione nuova mostra la pagina invece di uscire: l'aiutante
  torna indietro dopo 15 minuti e non dopo 3 riavvii (già accettato).
- **`posa.sh` e la procedura di ripristino:** «active» non dice più che GestRip lavora. La procedura in `deploy/README.md` ora chiede anche `/healthz`; `posa.sh` non è cambiato.

## Limiti
- **La mattina dopo un aggiornamento fallito** l'aiutante lascia il servizio spento: si vede ancora «impossibile connettersi» fino alla 278.
- Chi rimette a posto `current` o il database senza toccare i due file aspetta fino a 10 minuti, o riavvia il servizio: prima bastavano 30 secondi.
- `posa.sh` dice «active» anche con la pagina di blocco: voce 78, prima del negozio.
- Se la chiusura del giornale o la richiesta all'aiutante non riescono mai (per esempio disco pieno) la pagina non compare e resta «impossibile connettersi», come prima (accettato).
- Fra l'uscita della pagina e il riavvio, circa 30 secondi, il browser non si collega.
- Il messaggio nel registro dice ancora «un paio di minuti» e «il tecnico»: la pagina e il manuale dicono 20 minuti.

## Prove
- Parole della pagina confrontate per intero; ogni metodo e molti percorsi sulle due facce; CSP uguale all'impronta dello stile; un testo ostile nel giornale resta testo.
- Per i tre stati, con e senza database: cartella dei dati uguale per nomi, permessi, date e byte; lucchetti liberi con la pagina accesa.
- Ogni cambio dei due file fa uscire, riscriverli uguali no; un cambio durante la ripresa o durante l'apertura si vede subito.
- Lucchetto occupato e poi libero (giornale e download): niente pagina, e GestRip riparte. Richiesta di ripresa tolta e mai provata: dopo 10 minuti si riprova e si chiede di nuovo.
- Risoluzione a mano e ripresa della 269 con la pagina accesa, `serve` intero e aiutante finto. Quella della 276 con un servizio attivo che non risponde c'era già.
- Una faccia che non si apre, che ascolta altrove o che cade: l'altra si chiude.
- Pagina guardata a 390 e 1366 pixel, chiara e scura.
- **systemd vero** (`TestRipresaConSystemdVero`, solo in CI): la pagina esce da sola dopo la ripresa della 269; dopo un rifiuto resta su senza riavvii; risolto a mano, riparte. Verde in CI (52563789294, su `790ff58`).
- **Mutazioni** (insieme alla 278, script unico): 42 su questo codice. Tre vive all'inizio (attesa di chi guarda i file, stop durante la chiusura, `Connection: close`) e una che non compilava:
  aggiunte le prove, adesso prese tutte.
- **`-race`** sul codice di 277 e 278 insieme: zero corse. In cmd/gestrip cadono `TestBinarioStatico` e le due con il binario intero, come su main.
- **CI di prova** su `790ff58` (52563789294): systemd vero verde, rossa per una prova impaziente (`TestPaginaDiBloccoFacciaCheManca` guardava se l'altra faccia era chiusa un istante prima che lo fosse).
  Riprodotta in locale 1496 volte su 1500 con un processore solo, corretta la prova; il codice non cambia. Rifatta su `306e1f3`: verde (52572683128).
- `scripts/check` 0 su `790ff58` e su `306e1f3`. Banco: uno solo con la 278, sul commit finale della 278 (deciso con il coordinatore), verde: vedi la ricevuta della 278.
