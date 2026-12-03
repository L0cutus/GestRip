# 146 — Manuale cap. 12 «Cestino e conservazione delle foto» (T4.11, ultima slice)

- **Fonte:** piano della T4.11 (`~/Condivisi/GestRip-Go/piano-T4.11-bozza.md`), riga 146, risposte G, H e J (J: (a),
  capitolo nuovo 12) e «Rischi»; le righe (135)…(144b-bis) di `docs/manuale/da-scrivere.md`; le ricevute 134–144b; il
  codice (`internal/buste/cestino*.go`, `conservazione_foto*.go`, `internal/web/cestino*.go`, `conservazione_foto.go`,
  `registro.go` e le pagine). Dove le righe e il codice non coincidevano si è seguito il codice (sotto).
- **Voci:** nessuna voce cambiata (documentazione e ricette del banco). Nessuna D nuova (ultima D-135).
- **Modelli:** scrittore Opus, worktree `slice-146` da `main` a e593030. Senza banco: le schermate si fanno dopo, con
  il permesso della memoria (comando sotto).

## Cosa c'è

- **`docs/manuale/12-cestino-e-conservazione-delle-foto.md`** (nuovo): buttare una busta («🗑 Sposta nel cestino», la
  domanda, dove sparisce, dettato e notifiche Telegram che non tornano); la pagina «🗑 Cestino» (giorni di calendario,
  «Finestra scaduta» che non cancella, «↩ Ripristina» anche dopo la finestra); Impostazioni → «Cestino» (1–365, 30,
  cambiare i giorni non cancella niente); l'eliminazione definitiva (solo titolare, solo a finestra scaduta, mai da
  sola) e **perché serve il backup della notte**, i sei rifiuti in una tabella, cosa va via e cosa resta (cliente e
  opposizione ai dettati, Registro Emergenza, riga del registro attività, vecchi link «0046/26» della 135); **per quanto
  resta nei backup** una busta eliminata (circa 5 settimane con la rotazione 7 + 4; il backup a mano in una cartella non
  ruota; risposta G); **ripristino da un backup dopo un'eliminazione** (la busta torna, di solito nel cestino, fra le
  attive se il backup è di prima del cestino: controllare e rieliminare; risposta H); la conservazione delle foto
  (compressione a 12 mesi, cancellazione a 24, buste riaperte, giorno che non c'è nel mese, firme/documenti/vendite mai,
  buste importate, il backup prima di tutto), i file orfani, foto e file guasti saltati con un avviso e l'archivio che
  manca (144b, 144b-bis, descritti senza citare i testi, allora provvisori; **approvati da Stefano il 03/12/2026,
  D-134**, ora citati per intero); Impostazioni → «Foto» (1–120, «deve essere
  maggiore della soglia di compressione», «Politica salvata.», l'avviso D-130 citato per intero perché approvato); il
  registro attività (filtri, attore `retention`, avvisi con il loro testo nella colonna «Azione», tabella delle dodici
  azioni del capitolo); «Da sapere».
- **Numerazione (risposta J):** «Amministrazione» passa da 12 a 13, il glossario da 13 a 14. Il capitolo
  Amministrazione non esiste ancora e il glossario resta `99-glossario.md`, quindi nessun file si rinomina: cambiano
  solo il sommario (voci 12–14 e il video della posta «capitolo 13»), il rimando del capitolo 10 («capitolo 13
  Amministrazione») e le due intestazioni di `da-scrivere.md` «per il capitolo 13 Amministrazione». Le ricevute e le
  riprese vecchie che dicono «capitolo 12» per l'amministrazione restano com'erano (sono storia).
- **`11-backup-e-ripristino.md`:** rimandi al 12 nella rotazione (5 settimane), dopo il riavvio del ripristino
  (controllare cestino e lista, rieliminare) e in «Da sapere» (perché serve il backup della notte).
- **`00-sommario.md`**, **`99-glossario.md`** (8 voci nuove: Backup verificato, Cestino, Compressione delle foto,
  Conservazione delle foto, Eliminazione definitiva, File orfano, Finestra del cestino, Registro attività; «Ripristino»
  distinto da «↩ Ripristina»), **`da-scrivere.md`** (tolte le dodici righe (135)…(144b-bis), passate nel capitolo, con
  la nota nell'introduzione; sezione nuova «Cestino e conservazione: figure mancanti»).
- **Schermate, definite e non ancora fatte** (`bench/manuale/schermate.json` e `tools/banco/browser/manuale.mjs`,
  prima di `assistente-configurato`): `12-scheda-cestino-telefono.png` (ricetta `scheda`, busta 5, `#repair-trash`),
  `12-impostazioni-cestino-desktop.png` (`cestino-durata`), `12-impostazioni-foto-desktop.png` (`conservazione-foto`),
  `12-registro-cestino-desktop.png` (`registro-cestino`, `/audit?action=repair.trashed`, ora con i secondi scritta
  fissa) e `12-cestino-telefono.png` (`cestino-pagina`, ora di «cestinato il» scritta fissa). `preparaCestino` crea una
  busta del manuale e la butta dalla scheda una volta per giro; cambia i dati, quindi è scritto anche in SVILUPPO
  («Schermate del manuale»). **Solo a parole** (il banco non le prepara): la riga a finestra scaduta con «Elimina
  definitivamente» e il rifiuto senza backup; le righe d'avviso della conservazione nel registro (sul banco il giro si ferma
  prima degli avvisi: dati da un import senza backup verificato e niente chiavetta, vedi «Revisione»); le domande di conferma, che sono finestre del browser.
- **Finché il banco non gira**, i cinque riferimenti `img/12-*.png` del capitolo puntano a file che non ci sono ancora:
  sono gli unici link mancanti del manuale.

## Comando delle schermate (da lanciare con «memoria libera»)

Come la sezione «Schermate del manuale» di SVILUPPO, dal worktree, con `gestrip` e `banco` compilati in
`to-be-deleted-after-use/slice-146/banco-bin`:

    B=to-be-deleted-after-use/slice-146/banco-bin
    sg docker -c "$B/banco su -nome man -immagine gestrip-standalone:fab-225 -gestrip $B/gestrip -dati sintetici-import"
    sg docker -c "$B/banco manuale -nome man"
    sg docker -c "$B/banco giu -nome man"

`banco manuale` rifà **tutte** le schermate dell'elenco: le vecchie ridisegnate con differenze del giorno si rimettono
com'erano (come nella 132).

## Dove da-scrivere e codice non coincidevano (si è seguito il codice)

- **(142) «Dopo il passaggio dal vecchio programma i 24 mesi contano dal giorno dell'import»:** non è così. L'import
  porta `retention_started_at` → `conservazione_iniziata_il` (`internal/importer/mappa.go:220`) e il giro conta solo da
  lì; lo standalone lo ha scritto alla sua migrazione del 18/09/2026 (o all'import Flask) e poi alla chiusura. Quindi
  per le buste importate i mesi contano come li contava già lo standalone: il passaggio non li fa ripartire (è anche la
  chiusura della domanda M nella 142). Il capitolo dice questo; il blocco dopo l'import senza backup (D-55) resta.
- **(141) i limiti dei mesi:** fuori da 1–120 il campo dice «Almeno 1.» o «Al massimo 120.»; la riga non li nominava.
  Il capitolo non li cita (basta «da 1 a 120»).

## Prove

- `node --check tools/banco/browser/manuale.mjs`; `schermate.json` letto da `TestSchermateDelRepo` (dentro
  `scripts/check`).
- Link del manuale controllati con uno script temporaneo (`to-be-deleted-after-use/slice-146/controlla_link.py`):
  mancano solo i cinque PNG del capitolo 12.
- `scripts/check` verde (voci 353: chiuse 59, rosse 0; segreti e dati veri OK).

## Mutazioni

Nessuna: documentazione e ricette del banco (le prova il giro del banco).

## Per il manuale

È il manuale: capitolo 12.

## Revisione

Revisore Opus, sul worktree `slice-146` non committato; ogni frase del capitolo confrontata con il codice
(`internal/buste/cestino*.go`, `conservazione_foto*.go`, `internal/web/cestino*.go`, `conservazione_foto.go`,
`registro.go`, le pagine, `internal/imaging`, `internal/media/pulizia.go`, `internal/backup`, `cmd/gestrip/main.go`).

- **MEDIA, corretta** (cap. 12, «Buttare una busta nel cestino»): la domanda era citata «Spostare la busta 0045/26 nel
  cestino? …», ma il numero è quello visibile della D-64: «#0045/26» con l'etichetta, «N. 45/26» senza
  (`confermaCestino`, `TestSchedaCestinoPulsante`). Ora «#0045/26», con la nota su «N. 45/26».
- **BASSA, corretta** (cap. 12, «Per quanto resta nei backup»): «chi si accorge dopo più di un mese non ritrova più la
  busta» contraddiceva le «circa 5 settimane» della rotazione 7 + 4: ora «rischia di non ritrovare più».
- **BASSA, corretta** (cap. 12, «Foto e file guasti»): «Il testo esatto di questi avvisi è ancora provvisorio» è una nota
  per lo sviluppo, non per il titolare: tolta; resta la descrizione senza citare i testi della 144b e della 144b-bis. *(Superata il 03/12/2026: testi
  approvati da Stefano il 03/12/2026, D-134, e ora citati parola per parola nel capitolo.)*
- **BASSA, corretta** (cap. 12, Impostazioni → «Foto»): «nel giro del giorno dopo» → «al giro successivo della
  conservazione, di solito il giorno dopo» (il giro è uno per giorno del negozio, ma se quel giorno non è ancora
  riuscito, per esempio per il backup, riprova ogni minuto).
- **BASSA, corretta** (`da-scrivere.md`, «figure mancanti»; detto anche in «Cosa c'è» sopra): «il Go del banco gira senza
  lavori automatici, quindi la conservazione non parte mai» non è vero: la pulizia dei media, con il giro della
  conservazione, parte anche con `-senza-lavori-automatici` (`cmd/gestrip/main.go`, fuori dallo switch). Sul banco non
  scrive avvisi perché i dati vengono da un import senza backup verificato (`BloccatoDopoImport` ferma il giro prima
  delle soglie) e non c'è la chiavetta. Il commento di `manuale.mjs` («niente chiavetta né lavori automatici») resta:
  la chiavetta basta come motivo.
- Verificato e giusto: chi può fare cosa (rotte `personale`/`soloTitolare`, menu e schede); 1–365 e 30; 1–120, 12 e 24,
  «deve essere maggiore della soglia di compressione», «Politica salvata.», «Impostazioni salvate.», «deve essere fra 1
  e 365 giorni»; i giorni di calendario del negozio; «Finestra scaduta» e «Elimina definitivamente» solo al titolare a
  zero giorni; i sei messaggi di rifiuto identici a `MessaggioEliminazione`; cosa va via (`figlieBusta`, cliente senza
  altre buste anche nel cestino, `dettati_esclusioni` ON DELETE CASCADE) e cosa resta (emergenza staccata, audit con
  impronta e ora del backup, file condivisi); soglia del backup = più tardo fra cestino e import; compressione (stesso
  formato, 1280 px, senza metadati, tenuta se non più leggera, una volta sola); cancellazione, orfani, avvisi al più uno
  al giorno, D-135; il testo D-130 identico a `MsgCancellazioneFotoSospesa`; le dodici azioni del registro e
  `etichettaAzione` (gli avvisi mostrano il testo nella colonna, il nome tecnico resta nell'elenco del filtro); periodi
  7/30/90/365; attore `retention`.
- **Domanda 2 (vera):** il ripristino (`backup.Ripristina`, `db.IsolaRipristino`, `ConfermaRipristino`) rimette il
  database del backup così com'è e non tocca `buste`: tocca solo impostazioni, segreti, registri dei backup e coda in
  uscita. Una busta eliminata dopo un backup fatto prima del cestino torna con `cancellata_il` NULL, cioè fra le attive
  (con il suo dettato e le sue iscrizioni Telegram di allora).
- **Ricette:** coerenti con le esistenti (`bustaNuova`, `vai`, `fissaOra`, la variabile di modulo una volta per giro
  come `preparaStima`); id e selettori esistono (`#trash-repair`, `#repair-trash`, `#trash-repair-<id>`, `#trash-form`,
  `#photo-retention-form`, `#audit-filter`, `#audit-total`, `#audit-table`); l'ora del registro con i secondi
  (`02/01/2006 15:04:05`) e quella del cestino (`clock.Timbro`) si scrivono fisse. Le cinque voci sono prima di
  `assistente-configurato`, che ritaglia solo `#ai-card, #stt-card`: le altre schermate non cambiano. I dati sintetici
  hanno il cestino vuoto (`bench/browser/cestino.json`), quindi la pagina mostra solo la busta del manuale. Non
  lanciate.
- Link: tutti a posto, mancano solo i cinque `img/12-*.png` previsti. Nessun rimando rimasto a «capitolo 12
  Amministrazione» nel manuale.
- `scripts/check` dopo le correzioni: verde (voci 353: chiuse 59, rosse 0; segreti e dati veri OK).

## Precisazione della domanda H (coordinatore, 03/12/2026)

Il piano T4.11 (domanda H) diceva che, ripristinando un backup fatto prima di un'eliminazione, la busta torna **nel
cestino**. È vero solo se il backup è stato fatto dopo il cestinamento. Se il backup è di prima, la busta torna **fra le
attive**, con il suo dettato e le iscrizioni Telegram di allora: il ripristino rimette il database del backup com'è
(verificato dalla revisione sul codice). Il capitolo descrive i due casi. Decisione del coordinatore: è il comportamento
naturale del ripristino e non serve chiedere a Stefano. Rinumerazione (Amministrazione 13, glossario 14) confermata dal
coordinatore; i testi degli avvisi 144b e 144b-bis restano descritti senza citazione finché Stefano non li conferma.

Schermate fatte il 03/12/2026: banco `man` riuscito (46 schermate, nessuna ricetta cambiata); i cinque `img/12-*.png`
controllati uno per uno e tenuti; le vecchie ridisegnate (04-stampanti, 06-fotocamera, 06-lista, 06-senza-fotocamera,
09-storico-lotto) rimesse com'erano. 04-stampanti cambia davvero (la barra delle Impostazioni ora ha anche «Cestino» e
«Foto»): rimessa com'era in attesa del coordinatore. Link del manuale: nessuno mancante.

Schermata `04-stampanti-desktop.png` aggiornata (coordinatore, 03/12/2026): la barra delle Impostazioni ora ha anche le
schede «Cestino» (138) e «Foto» (141), che nell'immagine di prima mancavano; ridisegnata dallo stesso giro del banco `man`.
