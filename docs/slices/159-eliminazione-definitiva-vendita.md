# 159 — L'eliminazione definitiva di una vendita dal cestino

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 159; risposta **D** = D-138;
  risposta **E**: si elimina anche con la garanzia in corso; rischio «Eliminazione definitiva» con le regole della T4.11).
  Lo standalone a `go-baseline`: `purge_dependents(:sale)` e `purge_orphan_parent(:sale)` di `trash.ex`, l'evento `purge` di
  `TrashLive`, le migrazioni `20260917210000_enable_permanent_sale_purge`, `20260917213000_queue_media_and_unlink_sale_revisions`
  e `20260918140000_import_historical_media` (che rifà il trigger delle foto delle revisioni con il permesso).
- **Voci:** VEN-18 (eliminazione definitiva). **Chiude VEN-18:** tolta da `vociDivise` di `tools/copertura`.
- **D applicate:** **D-138** (la frase «Il QR del pacco non funzionerà mai più.» nella domanda dell'eliminazione di una
  vendita); **D-157** (coordinatore, 05/12/2026, domande 1-3): il permesso apre solo le DELETE, `CHECK` sulla famiglia,
  un permesso rimasto ferma tutto con una riga fissa nel registro.
- **Dipendenze nuove:** nessuna. **Migrazioni:** **0028** `permessi_eliminazione_definitiva`. **Modelli:** implementatore Opus.
- **Banco:** s159a, dopo la revisione (esito sotto).

## Cosa fa

### 1. La migrazione 0028

- Tabella `permessi_eliminazione_definitiva (famiglia, id_risorsa)`, chiave primaria sulle due, `STRICT`, con
  `CHECK (famiglia IN ('sale'))` (lo standalone non controlla il valore: **D-157**).
- I trigger di **cancellazione** di revisioni, foto delle revisioni, sigilli e revoche rifatti (DROP e CREATE, **stessi nomi e
  stessi messaggi** della 0009) con `WHEN NOT EXISTS (…permesso 'sale' per la vendita…)`; per foto, sigilli e revoche la
  vendita si trova passando dalla revisione, come lo standalone. I trigger delle **modifiche** restano come sono, anche
  quello delle revisioni (lo standalone lo apre: **D-157**); le riscritture con `INSERT OR REPLACE` le rifiuta sempre la 0027.
- `importer`: i trigger hanno gli stessi nomi, quindi **nessuna voce nuova in `TriggerSoloGo`** (lo standalone ha gli stessi
  trigger con la stessa eccezione); aggiornate le note di `importer.Trigger` (le quattro cancellazioni «con il permesso»,
  la modifica delle revisioni «senza, apposta»). `permanent_deletion_permits` resta scartata dall'import (a riposo è vuota e
  l'import lo controlla già, `dati/permessi_eliminazione_presenti`); la tabella del Go è in `TabelleSoloGo` con il perché.

### 2. Il motore della 139 apre la famiglia `"sale"`

- `famiglieCestino` (`internal/buste/cestino_pagina.go`): ogni famiglia porta la lettura della riga nel cestino
  (`leggiNelCestino`) e le cancellazioni nella transazione (`cancella`). Buste: `leggiBustaNelCestino` e `cancellaBusta`
  (il codice della 139 spostato, senza cambiarlo). Vendite: `eliminabile: true`, `leggiVenditaNelCestino`,
  `cancellaVendita`.
- `cestino_elimina.go`: la guardia `famiglia != FamigliaBuste` è ora `!f.eliminabile`; l'audit è `string(famiglia) +
  ".purged"` con la risorsa della famiglia (`repair.purged` come prima, `sale.purged` per le vendite). Tutto il resto è
  quello della 139/140 per tutte e due: conferma, finestra in giorni del negozio, prova del backup verificato **dopo il
  cestinamento** (e dopo l'import, D-128) **fuori dalla transazione**, lucchetti dei media, transazione immediata che
  ricontrolla (riga ancora nel cestino con la stessa data, finestra, prova ancora valida), `media.Accoda`, audit con
  `deleted_at`, `retention_days`, `backup_sha256`, `backup_captured_at`, `media_objects_queued`, svuotamento dopo il
  commit; un secondo tentativo se la prova cambia (D-128/D-129); la copia isolata dopo un ripristino non elimina (la prova
  della 139 la rifiuta già).
- `cancellaVendita` (`internal/buste/cestino_elimina_vendite.go`), nell'ordine di `purge_dependents(:sale)`:
  1. le chiavi dei media: foto della bozza e foto delle revisioni (`UNION`);
  2. la tabella dei permessi deve essere vuota, poi il permesso `('sale', id)`;
  3. `figlieVendita`: revoche, foto delle revisioni, sigilli (per revisione), le revisioni **dalla più recente**
     (`sqlRevisioniFoglie`, a giri: prima quelle che nessun'altra nomina come precedente; la chiave esterna
     `revisione_precedente_id` è RESTRICT e si controlla riga per riga), le foto della bozza;
  4. via il permesso (una riga, se no `ErrPermessoRimasto`) e di nuovo la tabella vuota;
  5. la vendita con la guardia `cancellata_il = ?` (un'altra data: `ErrCambiataNelFrattempo`).
  Nessun genitore orfano (`purge_orphan_parent(:sale)` non fa niente). Restano l'audit della vendita (D-14) e il contatore
  dell'anno: il numero `V-AAAA-NNNN` non si riusa (risposta E).
- **Il permesso non esiste mai fuori dalla transazione:** si scrive e si toglie dentro la stessa transazione immediata,
  prima della cancellazione della vendita e del commit; un errore a qualunque passo lo porta via con il rollback; un
  permesso che c'è già (non può succedere) ferma l'eliminazione senza toccare niente.

### 3. La pagina

- `internal/web/cestino_pagina.go`: la rotta `POST /cestino/sale/{id}/elimina` nasce da sola (`Eliminabile()`), **solo
  titolare** come per le buste; il pulsante «Elimina definitivamente» per il titolare a finestra scaduta, stessa conferma,
  stessi messaggi. La domanda è per famiglia (`tipiCestino.DomandaEliminazione`): per le vendite quella dello standalone
  più « Il QR del pacco non funzionerà mai più.» (**D-138**). `datiCestino.DomandaEliminazione` tolto (la domanda sta
  nella voce); `pagine/cestino.html` la legge dalla voce.
- Tabella dei permessi (`ruoli_test.go`): la riga «evento purge di una vendita».

### 4. Copertura, documenti, banco

- `tools/copertura`: VEN-18 fuori da `vociDivise` (resta solo VEN-26).
- `docs/SVILUPPO.md`: sezione nuova «Vendite: l'eliminazione definitiva dal cestino».
- **Banco (scritto, non lanciato):** scenario browser nuovo **`vendite-elimina`** (`bench/browser/vendite-elimina.json`,
  `SUL_GO_CON_INDIRIZZO`, **anno 2019**, libero: gli altri scenari usano 2020–2025 e i dati sintetici il 2026). Crea la sua
  vendita, la emette, la butta (le domande si accettano e non si leggono, così niente deviazioni nuove: quella dello
  spostamento la confronta già `vendite-cestino`), legge la riga e l'assenza del pulsante a finestra aperta, manda il
  **modulo falso dell'eliminazione** (`eliminaFalso` della 140, ora con la famiglia: `'repair'` di base, invariato per le
  buste) e si aspetta «La finestra non è ancora scaduta.» nelle due app, la riga ancora lì, nessuna `sale.purged`; poi
  ripristina («Ripristinato.»). Alla fine la vendita è emessa e fuori dal cestino, come quelle degli altri scenari.
  `tools/banco/browser_test.go`: inventario, attese, ramo sul vuoto, `SUL_GO_CON_INDIRIZZO`.

## File toccati

- Nuovi: `internal/db/migrazioni/0028_permessi_eliminazione.sql`, `internal/buste/cestino_elimina_vendite.go`,
  `internal/buste/cestino_elimina_vendite_test.go`, `internal/web/vendita_elimina_test.go`, `bench/browser/vendite-elimina.json`,
  questa ricevuta.
- Modificati: `internal/buste/cestino_elimina.go`, `cestino_pagina.go`, `cestino_vendite.go` (commento),
  `cestino_elimina_test.go` (un'esclusa), `cestino_pagina_test.go`, `giri_test.go` (la 0028 nel test della migrazione su un
  database in uso); `internal/web/cestino_pagina.go`, `pagine/cestino.html`, `cestino_pagina_test.go`, `cestino_elimina_test.go`
  (`scriviBackupProva`, famiglia sconosciuta e busta come vendita), `vendita_cestino_test.go`, `ruoli_test.go`;
  `internal/db/filtro_cestino_test.go` (le eccezioni nuove, con il motivo); `internal/importer/mappa.go`,
  `internal/importer/schema_test.go` (28 migrazioni); `tools/copertura/copertura.go` (+ test); `tools/banco/browser/banco.mjs`,
  `tools/banco/browser_test.go`; `docs/SVILUPPO.md`; `docs/PIANO.md` (dopo la revisione: «fatto: 159» sulla riga di VEN-18 e
  il promemoria del vecchio QR Flask nella riga della T4.13).

## Prove

- **Dominio** (`internal/buste/cestino_elimina_vendite_test.go`, vendite con tre revisioni sigillate in catena, due revocate,
  foto della bozza copiata nelle revisioni e una condivisa con un'altra vendita):
  - `TestEliminaVenditaDefinitivamente`: ogni colonna dello schema che nomina la vendita o una sua revisione (lette dallo
    schema con `pragma_foreign_key_list`, tutte seminate) vuota; vendita via; `sale.purged` esatta; coda svuotata, il file
    condiviso resta; contatore e audit della vendita restano; l'altra vendita intatta; nessun permesso; la seconda volta
    niente da eliminare.
  - `TestEliminaVenditaRifiuti`: finestra, nessun backup, backup prima, archivio sparito (i quattro messaggi), senza
    conferma, fuori dal cestino, bozza, assente, 0, −1: niente toccato.
  - `TestEliminaVenditaTuttoONiente`: guasti sulle foto della bozza, sui sigilli, sulla vendita, sull'audit, prima del
    commit, senza attore: niente toccato, nessun permesso.
  - **`TestPermessoSoloNellaTransazione`**: prima del commit la transazione non vede più il permesso; un'altra connessione
    non vede niente della transazione aperta; dopo la riuscita la tabella è vuota; un permesso rimasto (della stessa
    vendita o di un'altra) ferma tutto (`ErrPermessoRimasto`) senza toccare niente.
  - **`TestPermessoApreSoloLaSuaVendita`**: senza permesso le quattro tabelle non si cancellano (messaggi della 0009); il
    permesso di un'altra vendita non apre niente; quello giusto apre le cancellazioni ma **mai le modifiche**; il CHECK
    della famiglia.
  - `TestEliminaVenditaCatenaDelleRevisioni`: id che non seguono la catena (dati importati); un legame da un'altra vendita
    ferma tutto (`errRevisioniLegate`; lo standalone, che stacca il legame solo nella vendita eliminata, cadrebbe sulla chiave
    esterna: stesso esito, niente cancellato).
  - `TestEliminaVenditaCambiaNelFrattempo`: ripristinata, o ripristinata e ributtata, fra la prova e la transazione.
  - **`TestEliminaVenditaConcorrenza`**: tre eliminazioni insieme (una riesce, una `sale.purged`); otto giri di
    eliminazione contro ripristino con il ripristino in ritardo crescente: ogni giro è tutto eliminato o tutto ripristinato,
    l'audit coincide, nessun permesso (nell'ultimo giro locale: 7 eliminate, 1 ripristinata).
  - **`TestFiglieVenditaCopronoLoSchema`**: il test chiesto, fallisce per ogni chiave esterna verso `vendite` o
    `revisioni_vendite` fuori da `figlieVendita`, per ogni colonna con un nome da vendita (`vendita_id`, `sale_id`,
    `revisione_…_id`…) non classificata, per una voce che lo schema non ha; controlla l'ordine (figlie delle revisioni
    prima delle revisioni).
  - Aggiornati `TestFamiglieCestino` (tutte e due eliminabili, con lettura e cancellazioni), `TestFiglieBustaCopronoLoSchema`
    (un'esclusa), `TestMigrazioneGiriSuUnDatabaseInUso`.
- **Pagina** (`internal/web/vendita_elimina_test.go`, `TestCestinoVenditaElimina`): pulsante solo del titolare a finestra
  scaduta con la domanda della D-138; senza CSRF e CSRF falso 403; senza accesso `/login`; **il dipendente con il suo
  token vero e `confirm=1` a `/` con «Operazione riservata al titolare.»**; il titolare senza conferma, id assente,
  malformato o fuori dal cestino: pagina senza messaggi; «La finestra non è ancora scaduta.»; «Serve un backup verificato
  dopo il cestinamento.»; la riuscita con «Eliminato definitivamente.», tabelle vuote, file cancellato, `sale.purged` con
  impronta e ora del backup; il secondo invio non fa niente. Aggiornati `TestCestinoVenditaSpostaERipristina` (il pulsante a
  finestra scaduta), `TestTipiCestinoPerOgniFamiglia`, `TestPaginaCestinoEliminaRifiuti`, la tabella dei permessi.
- `-race` (`CGO_ENABLED=1 -tags nodynamic -run 'EliminaVendita|Permesso|EliminaDefinitivamente|EliminaDalCestino|CestinoVendite|Concorr'`
  su `internal/buste`, `-run Cestino` su `internal/web`): **verdi**.

## Mutazioni

Script `to-be-deleted-after-use/slice-159/mutazioni.py` (testo cambiato, test mirati di buste o web, file rimesso e impronte
confrontate: **uguali**), log `mutazioni.log` e `mutazioni2.log`. **34 provate: 33 valide, 27 uccise, 6 equivalenti, 1 non
valida.**
- **Non valida:** M5 (il conto del permesso tolto ignorato lasciava `n` inutilizzata: non compila); rifatta come M5b.
- **Uccise:** famiglia non eliminabile; primo controllo dei permessi tolto; permesso mai tolto, mai scritto; soglia dei
  permessi a 1; trigger delle revisioni e delle foto aperti da ogni permesso; trigger dei sigilli senza eccezione; trigger
  delle revoche senza la revisione; CHECK della famiglia tolto; revoche e foto della bozza fuori dall'elenco; revisioni
  prima dei sigilli; revisioni in un giro solo; revisioni rimaste ignorate; chiavi senza le revisioni; **chiavi senza la
  bozza** (M21: viva al primo giro, uccisa aggiungendo al test una foto rimasta solo nella bozza); audit e risorsa sempre
  `repair`; lettura senza la data; ricontrollo dentro senza la data; lettura della vendita dalle buste; figlie delle
  revisioni cancellate per vendita; nella pagina: domanda senza la D-138, domanda non nella voce, rotta al personale,
  pulsante al dipendente.
- **Equivalenti (lasciate):**
  - M2, guardia `!f.eliminabile` tolta: oggi tutte le famiglie sono eliminabili (resta per una famiglia futura);
  - M4 e M5b, il secondo controllo dei permessi e il conto della riga tolta: doppie barriere fra loro (ognuna basta);
  - M14, trigger senza `famiglia = 'sale'`: il CHECK della 0028 non lascia scrivere un'altra famiglia;
  - M24 e M25, guardia della riga e data del cestino nella DELETE della vendita: la transazione immediata ha già riletto
    la stessa data (le stesse doppie barriere M12/M14b della 139).

### Mutazioni della ripresa (correzioni B1-B3)

Script `mutazioni_rev.py` (stesso giro), log `mutazioni-rev.log`. **8 provate: 8 valide, 8 uccise, 0 equivalenti**,
impronte uguali.
- R1 guasto senza messaggio; R2 messaggio del guasto anche sui rifiuti muti; R3 riga del registro tolta; R4 testo
  dell'errore nella pagina (web).
- R5 aggancio della prova prima della scrittura del permesso.
- **R6** la 0028 rifà `sigilli_revisioni_vendite_nessuna_riscrittura` aprendola con il permesso; **R7** lo stesso per le
  revoche: uccise da `TestPermessoApreSoloLaSuaVendita` («… riscritta: <nil>»), controllato a mano che il motivo sia
  quello.
- R8 il permesso scritto per tutte le vendite.

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** due volte prima della revisione (`check1.log`, `check2.log`) e
di nuovo dopo le correzioni B1-B3 (`check3.log`; uscita 0; gofmt, vet, staticcheck, errcheck, build, test; segreti e dati
veri OK). Copertura senza `GESTRIP_BANCO_ESITO`: voci 353, chiuse 61, rosse 0, parziali 221, aperte 60, fuori v1 11. `-race`
(`CGO_ENABLED=1 -tags nodynamic -run`) verde sui test della 159 in buste e web.

## Banco (05/12/2026)

Con il «memoria libera» del coordinatore (28 GB, nessuna istanza grgo, Strata spento). Binari statici dell'albero dopo
`check3` in `to-be-deleted-after-use/slice-159/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati `sintetici-import`,
`sg docker`; guardia della memoria ogni 5 s (`guardia.sh`), **mai scattata**, minimo disponibile ~27,0 GiB (28 266 440 kB).

- **s159a:** HTTP 111 scenari, 1509 passi, **0 inattese, 0 errori (BANCO VERDE)**; browser 51 scenari, 102 viste, 77
  attese, **45 inattese e 3 errori**, tutti di scenari che non c'entrano: `consegne-solleciti` desktop (37), `storico-correzioni`
  telefono (4), `vendite-bozza` telefono (4), ognuno con un timeout dello standalone. Nel log dello standalone 3 «Database
  busy»/«database is locked» (GET /handovers/reminders, /repairs/90, /audit): **nota 8**. Righe in `nota8-s159a.txt`.
- **s159b** (una sola ripetizione, istanza nuova): HTTP di nuovo verde (stessi numeri); browser 77 attese, **9 inattese e 1
  errore, tutti di `whatsapp` telefono**: lo standalone dà «500 GET /audit» per un «database is locked». Di nuovo **nota 8**;
  righe in `nota8-s159b.txt`. Come da regola **mi fermo qui** (niente s159c) e la copertura con `GESTRIP_BANCO_ESITO` **non
  si prende** (nessun giro verde).
- **`vendite-elimina` verde in tutti e due i giri e in tutte e due le viste**, uguale nelle due app: pulsante assente a
  finestra aperta, modulo falso → «La finestra non è ancora scaduta.» su `/cestino`, riga ancora lì, nessuna `sale.purged`,
  ripristino «Ripristinato.», conti del registro issued/trashed/restored 1 e purged 0. Verdi anche `cestino` (buste),
  `vendite-cestino` e le altre vendite. **Ipotesi 1-7 confermate.**
- `banco giu` di s159a e s159b: «AVANZI: nessuno»; nessun container `grgo-*`; guardia fermata. Esiti in
  `to-be-deleted-after-use/slice-159/esito-s159a.json` ed `esito-s159b.json`, log in `esegui-s159a.log` ed
  `esegui-s159b.log`.
- **VEN-18** si chiude con il primo giro verde (la nota 8 lo impedisce oggi); VEN-26 resta parziale.

## Decisioni del coordinatore (05/12/2026)

1-3. **D-157:** il permesso apre solo le DELETE (le modifiche e le riscritture restano chiuse), `CHECK` sulla famiglia,
   un permesso rimasto ferma ogni eliminazione di vendite con una riga fissa nel registro (e, dopo la revisione, il
   messaggio rosso del guasto sulla pagina).
4. Accettato: il banco confronta «La finestra non è ancora scaduta.» come nella 140. Il rifiuto senza backup
   («Serve un backup verificato dopo il cestinamento.») e la riuscita restano ai test Go (`TestCestinoVenditaElimina`,
   `TestEliminaVenditaDefinitivamente`, `TestEliminaVenditaRifiuti`).
5. Lo scenario separato `vendite-elimina` (2019) va bene.
6. `docs/PIANO.md`: la riga «VEN-18 rifà i trigger…» segnata «(fatto: 159)»; nella riga della T4.13 il promemoria del
   vecchio QR Flask (sotto, B2).

## Correzioni della revisione

- **B1, guasto senza messaggio.** Un errore del motore senza messaggio suo (catena di revisioni rovinata,
  `ErrPermessoRimasto`, guasto del database, `ErrSenzaCodaMedia`) lasciava la pagina muta. Ora il ramo `default` di
  `eliminaDalCestino` mette nel riquadro degli errori `msgEliminazioneGuasta` = «Eliminazione non riuscita: avvisa chi ti
  segue il programma.» (stile D-129). **Testo provvisorio**, aspetta la conferma di Stefano: una sola costante in
  `internal/web/cestino_pagina.go`. Il registro resta la riga fissa «elemento non eliminato dal cestino», senza numero, nome
  né testo dell'errore. Vale per tutte le famiglie (anche le buste: lo stesso ramo). Test: `TestPaginaCestinoEliminaMessaggi`
  (motore finto: guasto generico, `ErrSenzaCodaMedia` e `ErrPermessoRimasto` avvolto, con il messaggio e senza il testo
  dell'errore) e `TestCestinoVenditaElimina` (motore vero: un permesso rimasto nel database, messaggio, riga del registro,
  niente toccato).
- **B2, riferimenti senza chiave esterna.** In `TestFiglieVenditaCopronoLoSchema` fra le escluse, con il motivo,
  `corrispondenze_import_flask.id_standalone` (`tabella_standalone = 'sales'`) ed `eventi_audit.id_risorsa`: restano come
  nello standalone. Il nome da vendita ora prende anche `vendita`, `vendita_…`, `sale`/`sales`, `sale_…` senza chiave
  esterna (provato sui nomi `x.vendita`, `x.vendita_numero`, `x.sale_ref`). **Limite:** un riferimento «tabella + id»
  generico nuovo non si riconosce dal nome: lo deve vedere la revisione.
  - **Per la T4.13:** un vecchio QR Flask che passa da `corrispondenze_import_flask` verso una vendita eliminata deve dare
    404 (scritto anche nella riga della T4.13 del PIANO).
- **B3, test più stretti.**
  - `TestPermessoApreSoloLaSuaVendita`: con il permesso attivo (e senza) un `INSERT OR REPLACE` di una riga vera di
    revisioni, foto, sigilli e revoche è rifiutato dalla 0027 con il suo messaggio.
  - `TestPermessoSoloNellaTransazione`: un aggancio solo per i test (`provaDopoIlPermesso`, nil in produzione) gira subito
    dopo la scrittura del permesso: la transazione lo vede, la `Lettura` (un'altra connessione) no, a transazione aperta.

## Note (senza cambiare il codice)

- `MsgFileNonValido` dice «Questa busta ha un file con un nome non valido…»: secondo la revisione per le vendite non può
  comparire, quindi il testo resta com'è.
- Per le vendite venute da Flask restano `documenti_storici` e la corrispondenza degli id in
  `corrispondenze_import_flask`, come nello standalone: da scrivere nel manuale nella 160.

## Differenze dallo standalone (tutte fra le domande)

1. Il trigger delle **modifiche** delle revisioni resta chiuso anche con il permesso; il Go cancella le revisioni dalla più
   recente invece di staccare il legame con un UPDATE. Nessuna differenza visibile.
2. `CHECK (famiglia IN ('sale'))` sulla tabella dei permessi.
3. Il controllo «tabella dei permessi vuota» prima e dopo: un avanzo ferma l'eliminazione (lo standalone andrebbe avanti).
4. La domanda dell'eliminazione di una vendita ha la frase della D-138 (già decisa).

## Ipotesi da confermare al banco

1. Il contatore del 2019 è libero nelle due app (desktop `V-2019-0001`, telefono `V-2019-0002`; il banco legge solo la
   forma `V-2019-NNNN`).
2. Nello standalone il modulo falso con `phx-value-family="sale"` arriva all'evento `purge`, che risponde «La finestra non è
   ancora scaduta.» (`eligible_row/3` → `:not_eligible`) nel riquadro errori, sulla pagina `/cestino`, con la riga ancora lì
   e nessuna `sale.purged`.
3. Nel Go il POST del modulo falso torna a `/cestino` con lo stesso messaggio nel riquadro errori.
4. A finestra aperta nessuna delle due app disegna `#purge-sale-<id>`; sul vuoto `/cestino` non ha `purge-sale-`.
5. Il ripristino finale dà «Ripristinato.» e la riga sparisce; i conti del registro: `sale.issued`, `sale.trashed`,
   `sale.restored` = 1, `sale.purged` = 0.
6. `cestino` (buste) resta verde con `eliminaFalso` cambiato solo nella famiglia (di base `'repair'`).
7. Gli scenari dopo trovano il cestino vuoto e una vendita emessa in più per vista (come dopo 152–158).

## Per il manuale (160)

- Il titolare, passata la finestra del cestino, ha «Elimina definitivamente» anche sulle vendite; la domanda avvisa che il
  QR del pacco non funzionerà mai più. Serve un backup verificato dopo il cestinamento, come per le buste.
- Con la vendita se ne vanno revisioni, foto, sigilli, revoche e foto della bozza; restano le righe del registro delle azioni,
  e il numero `V-AAAA-NNNN` non viene più usato.

## Limiti

- Il banco confronta solo il rifiuto «La finestra non è ancora scaduta.» (come la 140 per le buste): nel banco la finestra
  non può scadere. Il rifiuto senza backup e la riuscita li provano i test Go (domanda 4).
- La pagina pubblica `/w/` non c'è ancora (T4.13): oggi nessun link pubblico si può provare dopo l'eliminazione.

## LSP

gopls non usato: fanno fede `go vet` e `scripts/check`.
