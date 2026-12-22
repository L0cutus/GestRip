# 213b — «Aggiorna stanotte»: la prenotazione dell'aggiornamento notturno (T5.3, D-229)

- **Via:** via del 22/12/2026 dell'Orchestratore (00:37, tetto 5, solo Opus), passato dal coordinatore; 1ª slice del
  giro. Perimetro mandato al coordinatore prima del codice e approvato come **D-229** (supera la D-223 sul `.path`).
- **Decisioni (D-229):**
  - A: un **timer** alle 23:00 (`Persistent=false`) al posto del `.path` della D-223: il servizio parte solo di notte,
    guarda la prenotazione ed esce; un riavvio non perde niente perché la prenotazione sta sul disco;
  - B: ora fissa 23:00, un solo tentativo per notte;
  - C: stessa ora nei giorni di chiusura (l'aggiornamento di giorno resta al tecnico con `gestrip aggiorna`);
  - D: `User=gestrip` nell'unità come segnaposto: il nome vero lo decide la T5.4;
  - E: esito solo nella pagina e nel banner, niente Telegram o email;
  - aggiunta del coordinatore: quando si prenota la pagina dice di lasciare il PC acceso quella notte.
  - Dubbi dell'implementatore decisi dal coordinatore: azioni d'audit `updates.booked` / `updates.booking_cancelled`
    (come `updates.ready` della 213); l'avviso «Decaduta» resta finché non si prenota di nuovo; una prenotazione
    illeggibile non si tocca dalla pagina («chiedi al tecnico»); testi aggiunti tenuti.
- **Voci:** nessuna voce dell'inventario si chiude (la T5.3 continua con pulizia e 215b).
- **Modelli:** tutto Opus. Implementazione (due giri), revisione e mutazioni sono sottoagenti; check e banco li ha
  rilanciati il capo-slice.

## Cosa cambia
Regole in `docs/SVILUPPO.md`, sezione «Aggiorna stanotte (slice 213b, D-229)»; unità e motivi riga per riga in
`deploy/README.md`.

- **Pagina Aggiornamenti** (`/settings/aggiornamenti`, solo titolare, POST con CSRF): pulsante «Aggiorna stanotte»
  quando c'è una versione scaricata e valida; con una prenotazione attiva «Annulla la prenotazione». La pagina dice
  quando parte («stasera alle 23:00», dalle 23:00 in poi «domani sera alle 23:00»), di lasciare il PC acceso e che
  prima fa un backup sulla chiavetta. Mostra anche «Non partito stanotte: <motivo>» e «Decaduta: <motivo>». Il banner
  della 213 non dice più «chiama il tecnico» e rimanda alla pagina.
- **Prenotazione** (`internal/prenotazione`): `prenotazione.json` nella cartella dei dati, scrittura atomica
  (temporaneo, fsync, rinomina, fsync della cartella), una sola alla volta, lettura rigorosa. Dentro: operazione
  (oggi solo `aggiorna`, pronta per `torna-indietro` della 215b), versione, impronta SHA-256 del `manifest.json`
  firmato (il tar si cancella dopo l'estrazione), chi e quando, ultimo tentativo, decadenza con il motivo.
- **`gestrip notte`** (`cmd/gestrip/notte.go`): senza argomenti, mai root. Senza prenotazione esce 0 senza scrivere.
  Con la prenotazione prende il lucchetto dei download, la rilegge, ricontrolla versione e impronta, poi segue nello
  stesso processo il percorso di `gestrip aggiorna` (finestra D-215 con `MargineApertura`, backup verificato sulla
  chiavetta, giornale, richiesta all'aiutante, attesa dell'esito) con un tetto di 3 ore prima della richiesta.
- **Destino della prenotazione:**
  - rifiuto passeggero prima dell'inizio del giornale (lucchetto dei backup occupato, finestra chiusa, chiavetta
    assente o configurata fuori dalla cartella dell'unità, errore di lettura del manifest, tetto): resta, con il
    motivo in italiano, e si riprova la notte dopo;
  - versione cambiata, impronta diversa, pacchetto sparito o rifiutato, cartella dei download sostituita da un
    collegamento, **giornale fermo** (anche dopo un blackout fra l'inizio del giornale e il togli): decade;
  - giornale iniziato: si toglie sempre; l'esito sta nel giornale e in `stato.json`.
- **`gestrip aggiorna`**: tre agganci nuovi in `esegui` (lucchetto dei download già preso, azione dopo l'inizio del
  giornale, tetto prima della richiesta), neutri per `aggiorna` (verificato in revisione).
- **deploy/**: `gestrip-notte.timer` (OnCalendar 23:00, `Persistent=false`) e `gestrip-notte.service` (oneshot,
  utente del servizio, `ExecStart=/opt/gestrip/current/bin/gestrip notte`, `TimeoutStartSec=300min` = 3 h prima della
  richiesta + 110 min d'attesa dell'esito + 10 min, `ReadWritePaths=/var/lib/gestrip -/media/gestrip-backup`,
  `PrivateDevices=yes`, protezioni come l'aiutante ma senza root). Un test lega le righe alle costanti;
  `systemd-analyze calendar` provato se c'è.

## File toccati
- Nuovi: `internal/prenotazione/prenotazione.go`, `internal/prenotazione/prenotazione_test.go`,
  `cmd/gestrip/notte.go`, `cmd/gestrip/notte_pagina.go`, `cmd/gestrip/notte_linux_test.go`,
  `cmd/gestrip/notte_pagina_linux_test.go`, `cmd/gestrip/notte_deploy_test.go`, `internal/web/notte.go`,
  `internal/web/notte_test.go`, `deploy/gestrip-notte.timer`, `deploy/gestrip-notte.service`,
  `docs/slices/213b-aggiorna-stanotte.md`.
- Modificati: `cmd/gestrip/aggiorna.go`, `cmd/gestrip/aggiornamenti_pagina.go`, `cmd/gestrip/main.go`,
  `internal/web/aggiornamenti_pagina.go`, `internal/web/salute.go`, `internal/web/ruoli_test.go`,
  `internal/web/pagine/aggiornamenti.html`, `internal/web/pagine/base.html`, `deploy/README.md`, `docs/SVILUPPO.md`.

## Test
- `cmd/gestrip/notte_linux_test.go`: senza prenotazione, riuscita, rifiuti passeggeri, decadenze (anche
  collegamento e giornale fermo), tolta anche se fallisce, tetto vero e attesa fuori dal tetto, impronta non
  leggibile, contesto in italiano, chiavetta dell'unità, annullata prima del lucchetto, prenotazione nuova non
  coperta, illeggibile, root, argomenti.
- `cmd/gestrip/notte_pagina_linux_test.go`: prenota e annulla (audit con sha256), rifiuti, commit non riuscito,
  prenotazione non apribile, prenota poi notte, pagina che legge la prenotazione.
- `cmd/gestrip/notte_deploy_test.go`: righe delle unità, tempi, calendario.
- `internal/web/notte_test.go`: pulsante, prenota, rifiuti, stasera/domani (22:59, 23:00, 23:30, 02:00), versione
  più nuova, decaduta e illeggibile, banner; due rotte in `ruoli_test.go`.
- Nel primo giro il pacchetto `internal/prenotazione` è stato scritto prima dei suoi test (detto dall'implementatore);
  tutto il resto, e il secondo giro, con i test prima rossi.

## Per il manuale
Quando c'è una versione nuova già scaricata, Impostazioni → Aggiornamenti mostra il pulsante «Aggiorna stanotte».
Premendolo, GestRip prenota l'aggiornamento per le 23:00 e ricorda di lasciare il PC acceso quella notte: se è spento,
l'aggiornamento non parte. Prima di installare fa un backup sulla chiavetta, che deve restare inserita. Finché non è
partito si può premere «Annulla la prenotazione». Se una notte non è partito, la pagina dice «Non partito stanotte»
con il motivo e riprova da sola la notte dopo. Se nel frattempo la versione è cambiata o non c'è più, o il programma
è fermo e serve il tecnico, la pagina dice «Decaduta» e, se serve, si prenota di nuovo. La mattina dopo il risultato
è nella riga «Ultima operazione del giornale».

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. Nessun pacchetto diverso da quello prenotato può passare; agganci neutri per `aggiorna`;
`TimeoutStartSec` sicuro (un SIGTERM può arrivare solo prima della richiesta). MEDIA, corrette nel secondo giro:
blackout fra inizio del giornale e togli della prenotazione (ora decade con il giornale fermo); doc che diceva
«l'annullamento toglie anche una decaduta» (allineata alla pagina); test mancanti per rilettura sotto il lucchetto,
`scriviSeUguale`, ripristino dopo un commit fallito, tetto vero, attesa fuori dal tetto. BASSE corrette: errori di
lettura del manifest passeggeri, errori di contesto in italiano, controllo della chiavetta dell'unità, testi
«stasera/domani sera», testo del lucchetto occupato. Non fatta: banner «già prenotata» (dovrebbe leggere il file a
ogni pagina; in lista).

## Mutazioni
Sottoagente Opus, dopo il banco, 46 prove: **37 uccise**, 4 che non compilavano rifatte in forma che compila e uccise,
9 sopravvissute. Codice tornato identico (diff e file nuovi confrontati; il capo-slice ha ricontrollato che il codice
dell'app sia lo stesso passato al banco).
- Sopravvissute coperte con test nuovi (solo test, dopo il banco): `ErrFermo` restituito da `esegui` (ora decade,
  `TestNotteGiornaleFermoDuranteEsegui`); manifest come collegamento (sottocaso di `TestNotteDecade`); permessi 0620
  e `DimensioneMassima+1` in `TestLetturaDelFile`; versione diversa da quella pronta in `Prenota`
  (`TestPrenotaDiServeVersioneDiversa`). Il test del tetto ha ora un tempo massimo suo (5 s) invece di restare appeso
  10 minuti.
- Accettate: le tre difese sovrapposte contro un collegamento nella lettura della prenotazione (Lstat, `O_NOFOLLOW`,
  `SameFile`: togliendone una o due il collegamento resta rifiutato); fsync della cartella (non osservabile senza un
  blackout vero, 217); `filepath.Clean` e `TrimSpace` sulla chiavetta in `notte.go` sono equivalenti perché la
  lettura di `apparecchio.conf` toglie già gli spazi e rifiuta la barra finale: restano come difesa.

## Banco
Istanza `s213c`, giro intero, **verde al primo giro**: browser 62 scenari, 124 viste, 0 inattese, 0 errori; HTTP
verde. Minimo di memoria libera 74 GiB, durata 32 minuti. Nessuno scenario nuovo (lo standalone non ha la funzione).

## Check
`scripts/check` con l'esito del banco: verde; copertura 299 chiuse su 353, 0 rosse. Nel secondo giro
dell'implementatore `TestMarchioConIlBinarioIntero` è caduto una volta sotto carico (già in lista come instabile),
verde al rilancio.

## In lista
- **Per la 217:** prova sotto systemd vero (timer che scatta, riavvio con la prenotazione, catena notte → aggiorna →
  aiutante → nuova versione, protezioni); con `PrivateDevices=yes` la chiavetta montata deve restare scrivibile;
  **sospensione**: un timer di calendario scaduto parte al risveglio, e nei giorni di chiusura la finestra D-215 è
  aperta, quindi installerebbe di giorno (`Persistent=false` vale solo per il PC spento).
- **Per la T5.4:** installare e abilitare `gestrip-notte.timer`; nome vero dell'utente al posto di `User=gestrip`;
  percorso della chiavetta `/media/gestrip-backup` uguale in `backup_chiavetta` e nell'unità.
- Banner «già prenotata» (punto H della revisione); `Prenota` non ricontrolla `pronto()` sotto il lucchetto (innocuo:
  di notte la prenotazione decade); riquadro che dice «illeggibile» anche per un errore di permessi (EACCES).
