# 212 — Ritorno automatico (T5.3, D-222)

- **Via:** via notturno del 20/12/2026 dell'Orchestratore (tetto 5), ricontrollato dal coordinatore; 3ª slice del giro.
  Perimetro mandato al coordinatore prima del codice e approvato con la **D-222**.
- **Decisioni:** **D-222** (coordinatore, 20/12): perimetro 212 punti 1–7, più:
  - (a) la copia del database di prima la fa l'aiutante a servizio fermo, eseguita dal binario **vecchio** come utente
    del servizio, mai dal nuovo;
  - (b) il database si rimette **sempre**, anche senza migrazioni; il ritorno è un ripristino e annulla tutti i login
    (**D-171**);
  - (c) il bootstrap (sa tornare indietro solo un aiutante che contiene già la 212) va solo scritto;
  - eccezione di `serve` stretta per la vecchia: `r.Da` = programma, stesso id **e** `stato.json` di quell'id con
    «ritorno-in-corso», «ritornato» o «fallito-prima»; con «fallito», stato assente o illeggibile la vecchia **non**
    parte (D-204);
  - esito di transizione «ritorno-in-corso» (scritto dopo database e `current` rimessi, prima di avviare la vecchia);
    aggiorna aspetta «ritornato» o «fallito»;
  - `ReadWritePaths` su `/var/lib/gestrip` intera accettato per la 212; il database in una sottocartella sua va in
    lista per la T5.4;
  - banco a giro intero (il diff tocca l'avvio di `serve`).
  Usa anche D-204, D-207, D-214, D-220 (chiude il caso della vecchia che non ripartiva dopo un fallimento prima dello
  scambio).
- **Voci:** tocca **OPS-20** (il ritorno automatico al database di prima è fatto; la prova vera resta alla 217).
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Ordine dei passi, esiti e testi in `docs/SVILUPPO.md`, sezione «Ritorno automatico (slice 212, D-222)».
- **Copia del database di prima** (`gestrip copia-per-il-ritorno ID`, `cmd/gestrip/copia_ritorno.go`,
  `internal/db/ritorno.go`): l'aiutante la fa eseguire al binario vecchio come utente del servizio, a servizio fermo,
  dopo lo stop e prima di `Scambia`, in **ogni** giro. `VACUUM INTO` in `scambio-prima/<id>/` (cartella 0700, file
  0600), chiave del server rinnovata nella copia (D-171, stesso meccanismo di `IsolaRipristino`), journal DELETE,
  `quick_check`, numero di migrazioni, fsync. Rifiuta root, non crea il database, rifiuta una cartella già esistente.
- **Controlli prima della fermata** (`internal/scambio/ritorno_linux.go`): cartella dei dati dell'utente del servizio,
  non scrivibile da gruppo e altri, non collegamento; database e `-wal` file normali dell'utente; spazio libero per
  database + `-wal` + 64 MiB. Se manca qualcosa, «fallito» senza toccare il servizio.
- **Ritorno** quando la nuova non risponde: stop della nuova; database, `-wal`, `-shm`, `-journal` della nuova messi
  da parte come `gestrip.db.dopo-<id>-<UTC>` (`renameat2` NOREPLACE su cartelle aperte con O_NOFOLLOW, mai cancellati);
  la copia, ricontrollata (dispositivo, inode e dimensione uguali a quelli del controllo dopo la copia), rimessa al
  posto del database; fsync delle due cartelle; rinomine disfatte se il ritorno si ferma a metà. **Prima il database,
  poi `current`**. Poi «ritorno-in-corso», avvio della vecchia, stesso controllo «risponde?»; «ritornato» solo dopo la
  risposta. Se la vecchia non risponde, la si ferma ed esito «fallito». Un segnale durante il ritorno non lo
  interrompe (`context.WithoutCancel`).
- **Esiti nuovi** in `stato.json` (`internal/aggiorna/stato.go`, formato sempre 1): «ritorno-in-corso», «ritornato»,
  «fallito-prima» (fallito prima dello scambio, database mai toccato, vecchia riavviata), e il campo facoltativo
  `dati_nuovi` (percorso assoluto dei dati messi da parte, solo con «ritorno-in-corso», «ritornato» o «fallito»). Un
  binario di prima della 212 legge gli esiti nuovi come illeggibili (verso prudente).
- **`gestrip aggiorna`**: «ritorno-in-corso» non chiude l'attesa; «ritornato» → «fallita con ritorno pulito» (uscita
  1) con il percorso dei dati nuovi e l'avviso del login da rifare; con `dati_nuovi` lo dice anche con «fallito» e
  all'attesa scaduta. Controlla `/var/lib/gestrip` prima del backup. Attesa portata a 110 minuti (prima 65).
- **Eccezione di `serve`** (`cmd/gestrip/giornale.go`): la vecchia parte solo con le regole della D-222; la nuova non
  parte più con «ritorno-in-corso», «ritornato» o «fallito-prima» del suo id.
- **Unità** (`deploy/gestrip-scambio.service`): `TimeoutStartSec=105min` (`scambio.TempoMassimoAiutante`);
  `ReadWritePaths=/opt/gestrip /var/lib/gestrip-scambio /var/lib/gestrip` (rinominare il database cambia le voci della
  cartella; un `ReadWritePaths` sul solo file è un montaggio, che non si rinomina: EBUSY);
  `InaccessiblePaths=-/var/lib/gestrip/secrets`, `ReadOnlyPaths=-/var/lib/gestrip/media -/var/lib/gestrip/cache`
  (verificato nel codice che né l'aiutante né il figlio della copia li toccano; l'effetto vero di systemd resta per
  la 217). `deploy/README.md` chiede `/var/lib/gestrip` dell'utente del servizio e non scrivibile da gruppo e altri.
- **SVILUPPO.md**: sezione nuova; regola «le migrazioni toccano solo il database» (oggi vera: solo `.sql` in
  transazione, ATTACH/VACUUM/PRAGMA vietati); bootstrap; blackout fra la rinomina del database e `Scambia` per la 217.

## Test
Test prima rossi per esiti, copia, eccezione (19 casi nuovi più 3 per «ritorno-in-corso»), `serve` vero con la
vecchia, aggiorna con gli esiti nuovi, tempi e unità. Test dell'aiutante su file system temporanei veri con systemctl,
salute e copia finti: ritorno riuscito, vecchia che non risponde dopo il ritorno, spazio insufficiente, rinomina a metà
(3 punti), disfa e fsync falliti, copia cambiata, collegamenti simbolici, segnale durante il ritorno, «ritornato» non
scritto, giro senza `current`. Dopo il banco solo test (vedi «Mutazioni»):
`internal/scambio/ritorno_controlli_linux_test.go` e casi in `stato_linux_test.go`, `aggiorna_linux_test.go`,
`copia_ritorno_linux_test.go`, `db/ritorno_test.go`.

## Per il manuale
- Se dopo un aggiornamento la versione nuova non risponde, GestRip torna da solo alla versione di prima, con il
  database com'era prima dell'aggiornamento.
- Le scritture fatte dalla versione nuova non si perdono: restano in un file `gestrip.db.dopo-…` nella cartella dei
  dati, da non cancellare. `gestrip aggiorna` dice dove si trova.
- Dopo il ritorno tutti devono rifare il login; i link già dati a clienti e artigiani continuano a funzionare.
- `gestrip aggiorna` può aspettare l'esito fino a 110 minuti (prima 65).
- Prima di fermare GestRip, l'aggiornamento controlla che ci sia spazio per una copia del database: se manca, non
  tocca niente.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. Chiuse nella slice: MEDIA 1 (requisito di `/var/lib/gestrip` nel README e controllo in aggiorna prima
del backup), MEDIA 2 (percorso `dopo-…` anche se il disfa non riesce), MEDIA 7 (regola delle migrazioni scritta,
verificata vera); BASSA 3 (`dati_nuovi` invece del testo), 4 (testo del `-wal` collegamento), 5 (`InaccessiblePaths`
e `ReadOnlyPaths`), 10 (confronto della copia). La 9 (segnale durante l'attesa della nuova) resta come nella 211b; la 6
(copie che restano) è della 216; la 8 va in lista (sotto).

## Mutazioni
Primo giro: 94 compilate, 63 uccise, 31 sopravvissute. Ventuno erano buchi veri dei test (controlli del proprietario e
dei permessi, FIFO, copia vuota, `-journal`/`-wal` accanto alla copia, spazio del `-wal`, database assente, fsync
contati, NOREPLACE, «ritornato» non scritto, `dati_nuovi` fuori posto, pulizia della copia fallita, giro senza
`current`): chiusi con soli test, tutte e 21 rilanciate e uccise. Restano 10 equivalenti o difensive (dispositivo
diverso con lo stesso inode, ordine del disfa, messaggio con database della nuova assente, utf8 del percorso,
`Da == A`, `quick_check`, pragma DELETE e numero di migrazioni della copia, due fsync non osservabili).

## Banco
Giro intero verde **al primo giro** (istanza `grgo-s212a`, 32 minuti, memoria libera minima 28,9 GB): HTTP 133
scenari, 1775 passi, 0 inattese, 0 errori; browser 62 scenari, 0 inattese, 0 errori. Impronta del diff prima del banco
`7890c012…`, dopo le mutazioni identica (`7890c012…`); binario ricompilato dopo le mutazioni identico a quello del
banco (`b0cb9887…`, copre i file nuovi). Dopo il banco sono cambiati solo test: impronta dei file non di test
`c5f0b8e1…` uguale prima e dopo.

## Check
`scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO`: uscita 0, copertura 353 voci, chiuse 298, rosse
0, parziali 23, aperte 21, fuori v1 11. Senza l'esito del banco le chiuse scendono a 63 (atteso).

## In lista
- **(Revisione 8, D-222)** i comandi della console che non guardano il giornale (backup, prova-backup, backup-remoto,
  reset-link, invito, primo-titolare, esporta-dettati) aprono e scrivono il database anche con il giornale fermo o
  durante il ritorno; nessuno crea un database vuoto. Slice a parte prima del cutover, forse con la 214. **Fatto**
  nella slice console (D-227): `docs/SVILUPPO.md`, «Comandi della console e giornale (slice console, D-227)».
- **(T5.4)** database in una sottocartella sua, per stringere `ReadWritePaths`; `Restart=` di `gestrip.service`.
- **(215)** con 110 minuti di attesa un aggiornamento iniziato poco prima delle 06:30 può finire a negozio quasi
  aperto.
- **(217)** provare davvero `InaccessiblePaths`/`ReadOnlyPaths` dentro il `ReadWritePaths`, il cambio d'utente del
  figlio, EBUSY, il blackout fra la rinomina del database e `Scambia`, le mutanti fsync non osservabili.
- **(216)** pulizia di `scambio-prima/*` e `gestrip.db.dopo-*`.
- **(214)** un binario di prima della 212 legge «ritornato»/«fallito-prima» come illeggibile.
- Dopo il ritorno `releases/<nuova>` resta installata: la stessa versione non si reinstalla (voluto).

## Misure dei sottoagenti
- Lettura dello stato (Opus): ~87k token, 1,5 minuti.
- Implementatore (Opus): primo giro ~230k token, ~50 minuti; correzioni ~150k token, ~40 minuti. LSP: usato poco (un
  `findReferences` nel primo giro, niente nel secondo), utile per una rinomina senza leggere i test.
- Revisore (Opus): ~140k token, ~5 minuti.
- Mutazioni (Opus): ~105k token, ~25 minuti in tutto (94 mutanti, poi test per 21).
- Banco: 1 giro intero, verde.
