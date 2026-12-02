# 140 — Eliminazione definitiva dal cestino, la pagina

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 140 della tabella; sezione
  «Rischi»; nota sul banco: si confronta il rifiuto, la riuscita solo con i test Go). Decisioni **D-128** (dubbi 3, 4, 6 e
  7 della 139) e **D-129** (Stefano, 01/12/2026: i testi nuovi di questa slice; il nuovo tentativo: coordinatore). Chi
  decide per il resto: **lo standalone** a `go-baseline` (`TrashLive`: il pulsante `purge-…`, la conferma, l'evento
  `purge` con `Accounts.owner?` e `"confirm" => "1"`, i quattro `put_flash(:error, …)` e «Eliminato definitivamente.»).
- **Voci:** RIP-S-53 (parte «pagina»: con la 139 la voce è intera). OPS-17 resta **parziale**: si chiude con la 142
  (decisione del coordinatore, 01/12/2026: la voce nomina anche la conservazione delle foto). **Dipende
  da:** 139, 137. **Dipendenze nuove:** nessuna. **Migrazioni nuove:** nessuna.
- **Modelli:** implementatore Opus (~230k token, ~75 minuti di orologio, mutazioni comprese; correzioni della revisione
  ~60k token, ~25 minuti). Revisore Opus (~130k token, ~25 minuti): 0 ALTA, 1 MEDIA, 4 BASSE, corrette.
- **Banco:** rosso in tutti e due i giri (s140a, s140b), solo nel browser e solo per la nota 8 (500 dello standalone);
  HTTP verde, il Go mai 5xx, `cestino` verde. Pubblicata così con l'ok di Stefano (02/12/2026, tramite il coordinatore).

## Cosa c'è

- **Pagina** (`internal/web/cestino_pagina.go`, `pagine/cestino.html`): sulla riga a **zero giorni rimasti** (lo stesso
  zero che disegna «Finestra scaduta», i bordi della 137) e **solo per il titolare**, dopo «↩ Ripristina», il modulo
  `POST /cestino/repair/<id>/elimina` con il CSRF, `confirm=1` nascosto e il pulsante rosso `#purge-repair-<id>`
  «Elimina definitivamente» (`pulsante-cestino`, `data-confirm`, `data-invio-unico`). Il dipendente non lo vede mai.
- **Rotta:** una per famiglia del cestino, **`soloTitolare` per ogni famiglia** (l'evento `purge` controlla
  `Accounts.owner?` prima di tutto): il dipendente con il suo token vero, o il titolare retrocesso, vanno a / con
  «Operazione riservata al titolare.» senza toccare niente. La conferma vale solo con **un** valore `confirm` uguale a
  «1». Il gestore chiama `buste.EliminaDalCestino`; il motore ricontrolla tutto, quindi un modulo falso del titolare a
  finestra non scaduta è «La finestra non è ancora scaduta.».
- **Esiti:** riuscita → 302 a `/cestino` con «Eliminato definitivamente.» (flash info), la riga sparita; un rifiuto con
  messaggio (`buste.MessaggioEliminazione`) → 302 a `/cestino` con il messaggio nel blocco degli errori, la busta resta;
  i rifiuti senza messaggio (`ErrNienteDaEliminare` anche per id malformato, `ErrCambiataNelFrattempo`,
  `ErrConfermaEliminazione`) → 302 a `/cestino` senza niente, come lo standalone che ignora l'evento; un guasto
  (`ErrSenzaCodaMedia`, database) → lo stesso, più la riga fissa «elemento non eliminato dal cestino» nel registro (né
  numero, né nome, né errore). Uno svuotamento della coda non riuscito dopo il commit resta una riuscita, con l'avviso
  «coda dei media non svuotata dopo un'eliminazione definitiva» (la coda la finisce il giro della pulizia).
- **D-129 nel motore** (`internal/buste/cestino_elimina.go`):
  - **(a)** `Buste.EliminaDalCestino` = `EliminaDefinitivamente` e, se l'errore porta `db.ErrProvaCambiata` (la prova
    del backup cambiata fra il controllo e la transazione, per esempio il backup della notte finito mentre si aspettava
    il lucchetto), **un** secondo tentativo da capo, con la prova rifatta sul registro di adesso. Se cade ancora,
    l'errore del secondo tentativo con il suo messaggio (di solito «Il backup non è verificabile.»). Gli altri errori non
    si riprovano. `EliminaDefinitivamente` resta un tentativo solo (i test della 139 non cambiano);
  - **(b)** l'attesa del lucchetto delle cancellazioni dei media (un backup che legge l'archivio, anche da un altro
    processo: il flock) è al massimo `AttesaEliminazione` = 30 s **in tutto**, compreso il tentativo di (a): il secondo ha solo il tempo che
    il primo non ha aspettato, e con niente rimasto è subito `ErrBackupInCorso` (`media.Pulizia.ConLucchettiESvuotaEntro`,
    nuovo: il limite vale solo per l'attesa, non per la transazione né per lo svuotamento). Oltre: `ErrBackupInCorso`
    (causa `media.ErrCancellazioniOccupate`) → «È in corso un backup: riprova fra qualche minuto.». Un ctx della richiesta
    che finisce prima non è «backup in corso» (nessun messaggio). `ConAttesaEliminazione` accorcia l'attesa solo nei
    test;
  - **(c)** una chiave dei media malformata (una firma importata con un vecchio nome di file) che `media.Accoda` rifiuta →
    `ErrFileNonValido` (causa `media.ErrChiave`) → «Questa busta ha un file con un nome non valido e non si può eliminare.
    Avvisa chi ti segue il programma.». Le foto non possono averla (CHECK `chiave = hex(sha256)` nello schema): la firma
    della busta e gli eventi di firma sì.
  In tutti e tre i casi niente cambia e la busta resta nel cestino.
- **`serve`** (`cmd/gestrip/main.go`, `mediaServe.buste`): le buste hanno la pulizia dei media dello stesso archivio
  (`ConPulizia`, dubbio 7 della 139, D-128). I lucchetti sono dell'archivio, quindi condivisi con il giro della pulizia
  di `serve` anche se le due `Pulizia` sono istanze diverse.

## Testi

| Dove | Testo | Da |
|---|---|---|
| pulsante | «Elimina definitivamente» | `trash_live.ex` render/1 |
| conferma | «Eliminare definitivamente questo elemento? Un backup verificato è obbligatorio e l'operazione non può essere annullata.» | `data-confirm` del pulsante (il brief citava solo la seconda frase: il testo intero è questo) |
| riuscita | «Eliminato definitivamente.» | `put_flash(:info, …)` |
| rifiuti | «La finestra non è ancora scaduta.», «Serve un backup verificato dopo il cestinamento.», «Il backup verificato precede il cestinamento.», «Il backup non è verificabile.» | `put_flash(:error, …)` (già nella 139) |
| backup in corso | «È in corso un backup: riprova fra qualche minuto.» | **D-129** (Stefano, 01/12/2026) |
| file rovinato | «Questa busta ha un file con un nome non valido e non si può eliminare. Avvisa chi ti segue il programma.» | **D-129** |

## Prove

`CGO_ENABLED=0 $HOME/sdk/go1.27.3/bin/go test -tags nodynamic` su `internal/buste`, `internal/web`, `internal/media`,
`internal/db`, `cmd/...`, `tools/...`: verdi. Nessuna attesa di 30 secondi veri: i test accorciano l'attesa a
100–150 ms.

- `internal/web/cestino_elimina_test.go` (registro e archivio inventati, orologio della pagina finto):
  - `TestPaginaCestinoPulsanteElimina`: titolare a 0 giorni sì (modulo esatto, conferma compresa), a 1 e 29 giorni no;
    finestra 60 → 9 giorni, no; finestra 1 → tutte e tre scadute, sì; il dipendente mai;
  - `TestPaginaCestinoElimina`: riuscita, «Eliminato definitivamente.», cestino vuoto, busta e cliente via,
    `repair.purged` del titolare con data del cestino, ora del backup e una chiave in coda, il file della firma tolto
    subito dall'archivio, coda vuota; un secondo POST senza messaggi né scritture;
  - `TestPaginaCestinoEliminaRifiuti`: senza CSRF / CSRF falso 403; dipendente con token vero e `confirm=1` → / con
    «Operazione riservata al titolare.»; senza conferma, `confirm` 0, «true» o doppio; id malformati, che non c'è, fuori
    dal cestino; famiglia `sale` senza rotta; finestra non scaduta; **titolare retrocesso**; registro vuoto («Serve un
    backup verificato…», il rifiuto del banco), backup prima, archivio sparito. Mai una riga `repair.purged`;
  - `TestPaginaCestinoEliminaD129`: (b) con un backup che tiene davvero il lucchetto, (c) con una firma rovinata, motore
    vero;
  - `TestPaginaCestinoEliminaMessaggi`: ogni errore (anche con la causa unita) con il suo messaggio o nessuno, la riga
    del guasto solo per i guasti, lo svuotamento non riuscito.
  - Ritoccati `cestino_pagina_test.go` (`rigaCestinoCon`, `formElimina`: il titolare vede il pulsante sulla riga
    scaduta), `ruoli_test.go` (la rotta nella tabella dei permessi, `soloTitolare`), `nuova_test.go` (il metodo finto).
- `internal/buste/cestino_elimina_pagina_test.go`: `TestEliminaDalCestinoRiprovaERiesce` (riesce al secondo tentativo con
  l'impronta del backup nuovo), `…RiprovaUnaVoltaSola` (cade due volte: due tentativi, non tre, «Il backup non è
  verificabile.», niente toccato; ripristinata, orologio del registro avanti, finestra allungata: un tentativo solo),
  `…AspettaUnBackup` (attesa di base 30 s; oltre il limite `ErrBackupInCorso` dopo 150 ms, niente toccato; il backup che
  finisce prima → riesce; il ctx che finisce prima → niente messaggio), `…ChiaveRovinata`, `TestMessaggioEliminazioneD129`.
- `internal/media/lucchetto_linux_test.go`: `TestConLucchettiESvuotaEntro` (stesso processo e altro processo: limite,
  ctx finito, senza limite; libero con `dentro` più lungo del limite: la coda si svuota).
- `cmd/gestrip/pulizia_test.go`: `TestServeBusteConLaPuliziaDeiMedia` (le buste di `serve` non rifiutano per
  `ErrSenzaCodaMedia`; senza archivio sì).

## Mutazioni

A mano con `to-be-deleted-after-use/_slice-140/muta.py` (testo cambiato, test mirati con `-timeout 90s`, file rimesso e
SHA-256 confrontato; `sha-prima.txt`, `muta.log`; impronte finali uguali a quelle di prima). **32 valide: 30 uccise, 2
equivalenti.** Cinque al primo giro non compilavano (W5, W9, W13, M2, M5, variabile non usata): rifatte come W5b, W9b,
W13b e M5b; M2 lasciata. W16 (testo ripetuto nel file) rifatta come W16b.

- **Uccise:** pulsante anche al dipendente (W1), anche a finestra aperta (W2, W3), rotta `personale` invece di
  `soloTitolare` (W4), conferma sempre vera o presa dall'ultimo valore (W5b, W6), il rifiuto come info (W7) o senza
  messaggio (W9b), niente «Eliminato definitivamente.» (W8), niente riga del guasto (W10) o riga anche per la conferma
  mancante (W11), niente avviso dello svuotamento (W12), niente sessione salvata (W16b), modulo senza conferma o senza
  `confirm` (W14, W15); nessun nuovo tentativo (B1), un nuovo tentativo per ogni errore (B2) o due (B3), attesa di base
  0 o senza limite (B4, B5, B10), backup in corso e chiave rovinata non tradotti (B6, B7) o senza messaggio (B8, B9);
  in `media` attesa senza limite (M1, M5b), ctx finito preso per «occupate» (M3), ctx della richiesta ignorato
  nell'attesa (M4, **viva al primo giro**: uccisa con un controllo del tempo nel caso «ctx finito»); `ConPulizia` tolta
  da `serve` (C1).
- **Equivalenti, lasciate:** W13b (un id malformato arriva al motore come id 0, che dà lo stesso `ErrNienteDaEliminare`),
  M2 (`!preso` è una doppia barriera: dopo il lucchetto preso un `DeadlineExceeded` può venire solo dal ctx della
  richiesta, che la condizione `ctx.Err() == nil` esclude già).

## Banco

Scenario `cestino` esteso (`tools/banco/browser/banco.mjs`, `eliminaFalso`; `bench/browser/cestino.json`, voce RIP-S-53;
`tools/banco/browser_test.go`). **Il rifiuto «Serve un backup verificato dopo il cestinamento.» non si raggiunge nel
banco:** la finestra conta giorni di calendario del negozio, la durata minima è 1 e la busta dello scenario è buttata nello
stesso giro, quindi non scade mai (con 1 giorno ne resta 1); i dati sintetici non hanno buste nel cestino di giorni
prima. Cambiare la durata con la pagina della 138 non basta. Si confrontano quindi, prima del ripristino della 137: il
pulsante assente per il titolare a finestra aperta (`cestino.elimina` «(nessuno)») e un **modulo falso** aggiunto dallo
scenario alla riga (nello standalone un pulsante `phx-click="purge"` con `phx-value-confirm="1"`, nel Go il POST con il
CSRF della pagina e `confirm=1`), rifiutato da tutte e due con «La finestra non è ancora scaduta.» su `/cestino`, la riga
che resta, nessuna `repair.purged`; poi la pagina si riapre (il flash d'errore di LiveView resterebbe accanto a
«Ripristinato.») e il resto dello scenario non cambia. `node --check` e test di `tools/banco` verdi. Il banco non è
stato lanciato dall'implementatore.

Esito (capo-slice, 02/12/2026): **due giri, tutti e due rossi solo nel browser per la nota 8**. Configurazione:
`gestrip-standalone:fab-225`, `sintetici-import`, «memoria libera» del coordinatore; guardia sotto 10 GB mai scattata,
minimo ~30 GiB; `banco giu` senza avanzi dopo ogni giro; impronte dei PNG del manuale uguali prima e dopo. In tutti e
due i giri l'HTTP è verde: 92 scenari, 1376 passi, 0 inattese, 0 errori.

- **s140a:** browser **22 inattese, 3 errori**. Lo standalone risponde 500 dopo ~5 s («Database busy» / «database is
  locked») in `sessioni-rientro` (desktop), `salva-avverti` e `sollecito-artigiano` (telefono). Le altre inattese
  vengono a cascata dai dati non rimessi a posto (per esempio sul telefono «Incastonatore Sintetico» con 2 riparazioni
  invece di 1).
- **s140b (il solo rigiro):** browser **114 inattese, 2 errori**: 500 dello standalone in `sollecito-artigiano` e
  `raccolta-esclusioni` (desktop); a cascata resta «Artigiano Sollecito 085 desktop» in `anagrafica-artigiani` e
  `sessioni-consegna`.
- **Il Go non ha mai dato 5xx.** Lo scenario **`cestino` è verde in tutti e due i giri**, desktop e telefono:
  `cestino.elimina` «(nessuno)», `elimina-falso` «La finestra non è ancora scaduta.» su `/cestino` con la riga presente
  e nessuna `repair.purged`; le sole note sono quelle attese della 137 (D-125, `di-nuovo.percorso`).
- **`scripts/check` con `GESTRIP_BANCO_ESITO`:** con s140a voci 353, chiuse 232, **rosse 0**, parziali 24, aperte 86,
  fuori v1 11; con s140b chiuse 225, rosse 0, parziali 31. Le chiuse mancanti sono le voci degli scenari caduti.
- **Decisione:** Stefano (02/12/2026, tramite il coordinatore): la 140 si pubblica con il rosso della nota 8; la regola
  resta un solo rigiro, poi decide Stefano.

## Segno di copertura

`// inventario: RIP-S-53` sui test nuovi e su quelli della 139, che portavano «Voce RIP-S-53 …, in parte» in attesa della
pagina. **OPS-17 senza segno** (decisione del coordinatore): dove si prova il backup c'è «Voce OPS-17, in parte
(… si chiude con la 142)»; le note della 122 restano com'erano. In `tools/copertura` una voce senza segni è **«aperta»** (non c'è uno stato
«parziale» senza test segnati): OPS-17 risulta aperta, come dopo la 139; il segno lo mette la 142.

## LSP

2 chiamate a gopls: `goToImplementation` sull'interfaccia `web.Buste` (12 involucri nei test, tutti con `Buste`
incorporato: nessun metodo da aggiungere oltre a `busteFinte`) e `findReferences` su `ConLucchettiESvuotaEntro` (ha dato
solo `pulizia.go`: indice non aggiornato, lì grep). Il resto con grep e lettura.

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** al primo giro: voci 353, chiuse 58, rosse 0, parziali 199,
aperte 85, fuori v1 11 (dopo la 139: 57, 198, 87); segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`. Dopo le correzioni della revisione rosso una volta (`TestNessunOrologioFuoriDaClock`: `time.Now` per misurare
l'attesa, ora `clock.Sistema{}`), poi **verde**: chiuse 57, rosse 0, parziali 199, aperte 86, fuori v1 11 (OPS-17 torna
aperta, RIP-S-53 parziale senza l'esito del banco). `-race` sui test dell'attesa (buste e media): verdi.

## Revisione

Revisore Opus (~130k token, ~25 minuti): **0 ALTA, 1 MEDIA, 4 BASSE, corrette**, più una nota. Mutazioni del revisore
(`to-be-deleted-after-use/_slice-140/rev-opus/`): 21, 17 uccise; O2 e O3 equivalenti (la famiglia e l'id 0 li rifiuta
comunque `famigliaDi` o la lettura della busta); **O6 e H3 uccise** dopo le correzioni (`muta-dopo-rev.log`; O6 rifatta
come O6b sul codice nuovo). Mutazioni dell'implementatore sulle correzioni: R1b (secondo tentativo con tutta l'attesa),
R2 (resto zero = senza limite), R3b (attesa misurata zero) uccise; R4 (l'attesa restituita quando il lucchetto non
arriva) equivalente: con `ErrBackupInCorso` non c'è un secondo tentativo che la usi.

1. **MEDIA, l'attesa era 30 s per tentativo** (D-129 precisata: 30 s in tutto). **Corretta:** `EliminaDalCestino`
   passa al secondo tentativo solo il resto (`eliminaUnaVolta` dice quanto ha aspettato il lucchetto); resto ≤ 0 →
   subito `ErrBackupInCorso`, mai `ConLucchettiESvuotaEntro` con zero («senza limite»). `TestEliminaDalCestinoAttesaInTutto`:
   un backup che riprende il lucchetto fra i due tentativi (600 ms in tutto, non 450 + 600), e con l'orologio
   dell'attesa finto il caso peggiore (29,9 s il primo: 100 ms al secondo) e il primo che ha usato tutto (zero: niente
   attesa). L'attesa conta solo il lucchetto, non la lettura dell'archivio per la prova (minuti con qualche GB, non è
   un backup in corso).
2. **BASSA, «un solo tentativo» non provato per l'orologio del registro avanti (O6).** **Corretta:** il gancio
   `inizioTentativo` conta ogni tentativo dall'inizio, anche quelli che cadono prima della prova.
3. **BASSA, `confirm` doppio `["1","0"]` (H3).** **Corretta:** il caso c'è, con `["1","1"]`.
4. **BASSA, il commento di `TestServeBusteConLaPuliziaDeiMedia` prometteva lo svuotamento.** **Corretto il commento:**
   lo svuotamento lo provano `TestEliminaDefinitivamente` e `TestPaginaCestinoElimina`.
5. **BASSA, «la richiesta finisce prima del limite» non guardava la busta.** **Corretta:** ora controlla che database,
   coda e archivio siano uguali a prima.
6. **Nota (nessuna correzione):** il dipendente o il titolare retrocesso con un modulo forgiato vanno a / con
   «Operazione riservata al titolare.», mentre lo standalone ignora l'evento in silenzio. È lo stesso schema del
   ripristino della 137 (rotte `soloTitolare`); resta così.

## Dubbi

1. **Banco:** il rifiuto «Serve un backup verificato…» chiesto dal piano non si può confrontare (vedi «Banco»). Per averlo
   servirebbe una busta nel cestino da almeno un giorno in tutte e due le app (per esempio una riga con `deleted_at`
   vecchio aggiunta dalla catena alla cattura Flask prima dei due import): cambia i dati di tutti gli scenari, quindi è
   una scelta del capo-slice/coordinatore. **Deciso (coordinatore):** va bene così, niente cambi ai dati della cattura;
   il rifiuto senza backup e la riuscita sono coperti solo dai test Go, perché nel banco nessuna busta può avere la
   finestra scaduta.
2. **Prova di ripristino (D-129 (b)):** la prova di ripristino settimanale non prende il lucchetto delle cancellazioni dei
   media (prende solo quello dei backup), quindi l'eliminazione non la aspetta: non serve, perché legge l'archivio sulla
   chiavetta e non i media. **Verificato nel codice** (decisione del coordinatore): `Prova.Esegui` legge dal registro
   l'ultimo archivio verificato, lo conferma sulla chiavetta e lo passa a `VerificaArchivio`, che lo decifra ed estrae
   il database in una cartella temporanea del volume dei dati (poi tolta); scrive solo una riga di `prove_ripristino`.
   Non apre mai i file vivi di `media/` né le tabelle che l'eliminazione tocca. Il messaggio si vede solo con un
   backup in corso.
3. **Attesa per tentativo:** con il nuovo tentativo di (a) le attese potevano sommarsi. **Deciso (coordinatore):** 30 s in
   tutto, corretto (Revisione, punto 1).
4. **OPS-17:** **Deciso (coordinatore):** resta parziale e si chiude con la 142, perché la voce nomina anche la
   conservazione delle foto, che usa lo stesso registro dei backup.
