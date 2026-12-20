# 214 — Tornare indietro dalla console (T5.3, D-224)

- **Via:** via notturno del 20/12/2026 dell'Orchestratore (tetto 5), ricontrollato dal coordinatore; 5ª e ultima slice
  del giro. Perimetro mandato al coordinatore prima del codice e approvato con la **D-224**.
- **Decisioni:** **D-224** (coordinatore, 20/12): perimetro 214 punti 1–15, più:
  - (A) solo a negozio chiuso, come aggiorna (D-215); l'urgenza di giorno resta al tecnico o alla 215;
  - (B) collegamenti fissi di **tutto** l'archivio media, senza aprire SQLite; stesso filesystem obbligatorio;
    media tolto da `ReadOnlyPaths` dell'unità dell'aiutante, con le condizioni del coordinatore: solo file normali con
    `linkat` senza seguire, saltati simbolici e tipi strani nel registro, niente aperto né scritto dentro media, cache
    in sola lettura e secrets inaccessibile, un test che cade se in media cambia qualcosa;
  - (C) se la versione di prima non risponde, via semplice; il ritorno automatico all'attuale è la **214b**, in lista;
  - (D) il controllo da internet (213) non ripropone versioni ≤ `MassimoInstallato` (era già così, ora con un test);
  - (E) una slice sola;
  - punto 11 corretto: la versione attuale riparte **solo** con «fallito-prima» esplicito per quell'id;
  - revisione MEDIA 1: un tentativo fallito pulito si può riprovare (catena di torna-indietro falliti puliti), con
    test di due falliti di fila e poi uno riuscito, e i rifiuti con `current` spostato o `dati_nuovi`.
  Usa anche D-171 (login annullati), D-204, D-214, D-215, D-220, D-222 e la risposta 7a del piano T5 (cartella con la
  data; la pulizia a 90 giorni è della 216).
- **Voci:** tocca **OPS-20** (il ritorno indietro dalla console è fatto; la prova vera resta alla 217). Nessuna voce
  si chiude.
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Ordine dei passi, esiti e testi in `docs/SVILUPPO.md`, sezione «Torna indietro dalla console (slice 214, D-224)».
- **`gestrip torna-indietro [-conferma TORNA-INDIETRO]`** (`cmd/gestrip/torna_indietro.go`): senza conferma solo
  l'anteprima (versioni, data dell'aggiornamento, dove va quello scritto dopo, login da rifare, link dati dopo che non
  funzioneranno più). Con la conferma: rifiuti di aggiorna più quelli dell'aggiornamento da disfare (ultimo
  aggiornamento riuscito verso questo programma, stato «riuscito», `releases/<da>`, copia `scambio-prima/<id>` con i
  controlli della 212), backup verificato sulla chiavetta, giornale «torna-indietro», ricontrollo dell'orario,
  richiesta, attesa dell'esito (estratta da aggiorna in `attendiEsito`, comune ai due comandi). Uscite 0/1/2/3 come
  aggiorna.
- **Richiesta** (`internal/scambio/richiesta.go`): campi `tipo` («torna-indietro») e `riferimento`; senza `tipo` è
  quella della 211b, uguale byte per byte; parser stretto.
- **Aiutante** (`internal/scambio/torna_indietro_linux.go`): controlli da root (stato, eccezione al «mai una versione
  più vecchia» solo verso il «da» del riferimento, `releases`, cartella dei dati, copia, media sullo stesso
  dispositivo), la versione di prima deve stampare `sa: torna-indietro-1` in `gestrip versione`, stop, collegamenti
  fissi dei media in `messi-da-parte/<AAAAMMGG-hhmmss>-<id>/media/`, poi il database (`scambiaIlDatabase`, il codice
  della 212 con la cartella di destinazione come parametro, rinomine verso il descrittore già aperto), poi `current`,
  «ritorno-in-corso», avvio e controllo, «ritornato». Voci dei media saltate contate nel messaggio.
- **`stato.json`**: campo facoltativo `riferimento` (formato 1 invariato).
- **Giornale** (`internal/giornale`): `Storico` per leggere gli storici dal più recente (serve alla riprova).
- **Eccezione di `serve`** (`cmd/gestrip/giornale.go`, `eccezioneDelTornaIndietro`): la versione di prima parte con
  «ritorno-in-corso» o «ritornato»; l'attuale solo con «fallito-prima»; la riga negli avvisi dice il passo vero.
- **`gestrip versione`** stampa anche `sa: torna-indietro-1`; l'aiutante accetta dopo la prima riga solo righe
  `sa: <nome>`.
- **Unità** (`deploy/gestrip-scambio.service`): `-/var/lib/gestrip/media` tolto da `ReadOnlyPaths`. **La protezione
  persa è solo questa:** il kernel non impedisce più all'aiutante di scrivere nell'archivio media; resta la garanzia
  del codice (dentro media solo lettura dei nomi, `fstatat` e `linkat`, mai aperture in scrittura) e il test che
  confronta elenco, dimensioni, mtime e inode prima e dopo. **Perché:** `ReadOnlyPaths` è un montaggio bind, e un
  `link()` fra due montaggi dà EXDEV anche sullo stesso disco, quindi i collegamenti fissi non si potrebbero fare;
  e l'aiutante gira già da root con tutta `/var/lib/gestrip` scrivibile, database compreso, quindi la sola lettura
  su media non proteggeva i dati più importanti. `cache` resta in sola lettura e `secrets` inaccessibile.
- **Documenti:** `docs/SVILUPPO.md` (sezione nuova, rimandi della 211c e della 212 aggiornati, bootstrap),
  `docs/PIANO.md` riga 65 (`rollback` → `torna-indietro`), `deploy/README.md`.
- **Bootstrap:** un aiutante di prima della 214 rifiuta l'uscita a più righe di `versione` di una versione nuova, e una
  versione di prima senza la 214 non si raggiunge col torna-indietro: la prima installazione vera deve partire da una
  versione che ha già la 214.

## Test
Test prima rossi per il comando, la richiesta, l'aiutante, l'eccezione e la riprova (alcuni, scritti dopo il codice
nel giro delle correzioni, verificati con 9 mutanti tutti uccisi). File nuovi: `internal/scambio/
torna_indietro_linux_test.go`, `torna_indietro_bordi_linux_test.go`, `richiesta_torna_linux_test.go`;
`cmd/gestrip/torna_indietro_linux_test.go`, `torna_indietro_bordi_linux_test.go`;
`internal/aggiornamenti/torna_indietro_linux_test.go`; `internal/giornale/storico_test.go`, `storico_nomi_test.go`.
Coprono: giro riuscito con `-wal`/`-shm`/`-journal` e media in sottocartelle (stessi inode), media mai cambiati in
ogni caso, versione di prima senza la 214, rifiuti, collegamento che fallisce a metà (EXDEV, EPERM), cartelle
scambiate o sostituite da collegamenti, segnali, vecchia che non risponde, riprova (due falliti puliti e poi riuscito;
rifiuti con `dati_nuovi`, `current` spostato, altra versione, storico illeggibile), tabella dell'eccezione di `serve`
per ogni stato, unità. Dopo il banco solo test (sotto, «Mutazioni»).

## Per il manuale
- C'è un comando per il tecnico, `gestrip torna-indietro`, che rimette la versione di prima dell'ultimo aggiornamento,
  con il database com'era prima di quell'aggiornamento. Si usa solo a negozio chiuso.
- Senza la parola di conferma il comando mostra soltanto cosa farebbe; per farlo davvero va scritto
  `-conferma TORNA-INDIETRO`.
- Quello scritto dopo l'aggiornamento (buste, vendite, foto) non si perde: va in
  `/var/lib/gestrip/messi-da-parte/<data>-…/`, da non cancellare; per riaverlo serve il tecnico.
- Dopo il ritorno tutti devono rifare il login. I link dati a clienti e artigiani **dopo** l'aggiornamento non
  funzionano più; quelli dati prima sì.
- Si torna indietro di un solo aggiornamento. Se il tentativo non riesce senza aver toccato niente (per esempio il
  negozio si è aperto durante il backup), si può riprovare.
- Prima di tutto il comando fa un backup verificato sulla chiavetta.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. MEDIA 1 (dopo un tentativo fallito pulito non si poteva più riprovare, mentre il messaggio diceva di
sì): chiusa con la riprova, approvata dal coordinatore. MEDIA 2 (la versione di prima restava accesa dopo un segnale
durante il controllo): ora si ferma, stato sempre uguale. BASSE chiuse: 3 (errore di `Scambia` in nota), 4 (cartella
messa da parte riaperta per nome: ora si usa il descrittore), 5 (voci saltate contate nel messaggio), 6 (scritto come
accettato in SVILUPPO), 7 (fchown/fchmod veri in lista per la 217). Più il punto 11 corretto (vedi Decisioni).

## Mutazioni
192 mutanti compilati: primo giro 129 uccisi, 63 sopravvissuti. 49 erano buchi veri dei test (conto dei saltati,
esiti non scritti, segnali, fsync anche nel disfa, archivio media sparito o sostituito, profondità, controllo
dispositivo/inode, collegamenti al posto delle cartelle, umask, rifiuti di proprietario e permessi, riprove con altre
versioni, storico con nomi strani, uscita 3 con `current` spostato): chiusi con soli test, rilanciati e uccisi. Finale
**178 uccisi, 14 sopravvissuti**, equivalenti o difensivi (stesso esito per altra via, `O_NOFOLLOW` contro una corsa
senza aggancio nei test, file di un altro utente che richiedono root, dispositivo 0, valori mai vuoti).

## Banco
Giro intero verde **al primo giro** (istanza `grgo-s214a`, 32 minuti, memoria disponibile minima 26,8 GB): HTTP 133
scenari, 1775 passi, 0 inattese, 0 errori; browser 62 scenari, 0 inattese, 0 errori. Impronta del diff prima del banco
`d2acec25…`, binario del banco `df261f83…`. Dopo il banco sono cambiati solo test: impronte dei file non di test
`0899bfcf…` (diff) e `f3cf4a39…` (file nuovi) uguali prima e dopo le mutazioni.

## Check
`scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO`: uscita 0, copertura 353 voci, chiuse 298, rosse
0, parziali 23, aperte 21, fuori v1 11.

## In lista
- **214b:** ritorno automatico all'attuale con i suoi dati se la versione di prima non risponde (oggi: servizio fermo
  e tecnico).
- **(216)** pulizia a 90 giorni con avviso di `messi-da-parte/*`; allineare il nome `gestrip.db.dopo-…` della 212.
- **(217)** EXDEV vero sotto systemd, `fchown`/`fchmod` veri e controllo «creata da root» con uid diversi,
  `/proc/<pid>/exe` vero.
- **(215)** la data mostrata è l'inizio dell'aggiornamento nel giornale, un po' prima della copia vera.
- Un rifiuto dell'aiutante prima del controllo dello stato scrive «fallito» senza riferimento: la riprova non passa
  più e serve il tecnico (voluto, scritto in SVILUPPO).
- Restano dalla 212: comandi della console senza controllo del giornale (slice a parte prima del cutover).

## Misure dei sottoagenti
- Implementatore (Opus): primo giro ~230k token, ~75 minuti; correzioni ~120k token, ~50 minuti. LSP: non usato
  (grep e sed sui file indicati).
- Revisore (Opus): ~130k token, ~4 minuti.
- Mutazioni (Opus): ~180k token, ~95 minuti (192 mutanti, poi test per 49; ~40 s di compilazione per mutante).
- Banco: 1 giro intero, verde.
