# 153 — Correzione di una vendita emessa: revisione N+1 sigillata con un link nuovo (solo il titolare)

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 153; rischi «Revisioni
  immutabili», «Il token della garanzia», «Banco»); ricevuta 152 (`Emetti`, `controllaCatena`, il deposito dei link, D-145,
  D-146, D-147); voce 26 di `docs/domande-aperte.md`. Lo standalone a `go-baseline`: `OnlineSales.revise_sale/3`,
  `current_revision/2`, `corrected_sale/2`, `maybe_clear_imported_price_text/3`, `copy_revision_photos/4`,
  `revision_attrs/8`; `Sale.draft_changeset/2` e `project_revision_changeset/2`; `SaleRevision.snapshot_fields/0` e
  `create_changeset/2`; `SalesLive` (evento `save` su un'emessa, `finish/2`, il modulo `#sale-form` con «Emetti
  correzione» e `data-confirm`); il catalogo `it` («must stay in document year» → «Deve restare nell'anno del
  documento.»); i test di `online_sales_test.exs` («issued sales cannot be edited or deleted and corrections append a new
  revision», «an explicit price clear removes inherited import-only text…», «invalid revision data does not replace the
  current version», «issued revisions reject direct updates and deletes at the database boundary» e i quattro sul prezzo
  della slice 187). Confronto **sul codice**, nessun eval nello standalone (niente banco).
- **Voci:** VEN-14 (correzione), VEN-15 (immutabilità). **Dipendenze nuove:** nessuna. **Migrazioni:** `0027_vendite_nessuna_riscrittura.sql`
  (D-149). **D:** D-145 estesa, D-148, D-149, D-150.
- **Modelli:** implementatore Opus.
- **Banco:** **fatto, verde al primo giro** (`s153a`, 04/12/2026); vedi «Banco (04/12/2026)» in fondo. Scenari HTTP nuovi `vendite-correzione` e `vendite-correzione-dipendente`,
  browser nuovo `vendite-correggi`; `vendite-emetti` cambiato (voce 26: sul Go gira sul Go con l'indirizzo pubblico).

## Cosa fa

### 1. Il dominio: `internal/vendite/correzione.go`

`Correggi(ctx, id, modulo, contesto)` è `revise_sale/3`. Il token nuovo si genera prima (come l'emissione), poi una
transazione di scrittura (BEGIN IMMEDIATE sull'unica connessione di scrittura):

1. la vendita fuori dal cestino (`ErrVenditaNonTrovata`) ed **emessa** (`ErrNonEmessa`: bozza o chiusa), con anno e numero
   del documento (`leggiPerScrivere` della 150, che ora li legge);
2. la **revisione corrente** (`current_revision/2`): la più alta **con il sigillo**; senza, `ErrSenzaRevisioneCorrente`;
3. il **profilo del negozio** (`ErrSenzaProfilo`), prima del modulo, come lo standalone;
4. i **dati corretti** (`corrected_sale/2`): il changeset della bozza (`changeset` della 150, `Sale.draft_changeset/2`) sui
   campi **della revisione corrente** (snapshot, non la riga della vendita), con i soli campi del modulo che la revisione
   fotografa più `price_euros` (le **note interne** non entrano). Un rifiuto è `*BozzaRifiutata`. Con il resto valido, la
   data deve restare nell'anno del documento della revisione corrente, altrimenti «Deve restare nell'anno del
   documento.» sotto la data. `price_euros` nuovo o svuotato toglie il testo importato (lo fa già il changeset); se il
   modulo porta `price_cents` e i centesimi cambiano (o restano vuoti con un testo importato) il testo si perde
   (`maybe_clear_imported_price_text/3`); `price_text` forgiato non entra;
5. i controlli di `SaleRevision.create_changeset/2` (`ErrRevisioneNonValida`), come l'emissione;
6. la vendita prende i campi corretti (`project_revision_changeset/2`: tutti i campi della revisione, il testo del prezzo
   compreso; note interne, numero ed emissione restano) con `aggiornato_il`, **solo se qualcosa cambia** (Repo.update/1
   senza cambi non scrive); l'UPDATE è condizionato a «emessa fuori dal cestino» e deve prendere una riga (`ErrNonEmessa`);
7. la **revisione N+1** (`scriviRevisione`, la stessa INSERT dell'emissione, estratta da `Emetti`): precedente = la
   corrente, lo stesso documento della vendita, garanzia dalla data con i mesi corretti, il profilo com'è adesso,
   l'impronta del **token nuovo**, la scadenza del link dalla fine della garanzia, le ore della correzione;
8. la **catena** (`controllaCatena`, D-146): numero N+1 dopo la N sigillata della stessa vendita, campi uguali alla vendita
   e al profilo;
9. le **foto della revisione corrente** copiate nella nuova (`copy_revision_photos/4`; le foto della bozza non contano
   più), il **sigillo**, `sale.revised` con `{"document": "V-AAAA-NNNN", "revision": N+1}`.

Un errore in qualunque passo annulla tutto. La revisione corrente, le sue foto, il suo sigillo e il suo token **non si
toccano**: i QR già nei pacchi continuano ad aprire la loro revisione. Il risultato è lo stesso `Emissione` dell'emissione
(che non stampa il token).

### 2. La pagina: `internal/web/vendita_correzione.go`, `vendita_scheda.go`, `pagine/vendite.html`

- Sulla scheda di una vendita **emessa**, **solo per il titolare**, il modulo `#sale-form` (come il `:if` del modulo dello
  standalone: bozza, o emessa e titolare) verso `POST /sales/{id}/correggi` con i filtri, i valori salvati della vendita
  (`to_form(draft_changeset(sale, %{}))`), **senza le note interne** (il campo è solo della bozza) e con **«Emetti
  correzione»** e la conferma **«Emettere una nuova revisione immutabile?»** (`data-confirm`). Niente su una vendita chiusa
  o per il dipendente. La bozza tiene «Salva bozza» senza conferma (il modulo ha ora `Pulsante` e `Conferma`).
- **`POST /sales/{id}/correggi`** (`azioneDelTitolareConGuscio`: il dipendente torna alla scheda con «Operazione riservata
  al titolare.»; nella tabella dei permessi la riga «evento save di una vendita emessa» prende la rotta):
  - riuscita: come l'emissione (152), 302 alla scheda con i filtri e `esito`, il link della **revisione nuova** nel
    deposito `linkVendite`, e la prima GET mostra «Documento emesso. Conserva subito il link pubblico.» (il messaggio dello
    standalone per emissione e correzione, `finish/2`) e «Link mostrato una volta:»;
  - modulo rifiutato (anche l'anno): la scheda ridisegnata (200) con gli errori sotto i campi e i valori del changeset.
    **D-148** (Stefano): il Go mostra «Deve restare nell'anno del documento.» sotto la data; lo standalone non mostra
    niente (l'errore va sul changeset originale senza azione, e phoenix_ecto non disegna gli errori di un changeset senza
    azione, la stessa regola della 150);
  - **D-145 estesa** (Stefano): senza `indirizzo_pubblico` la correzione si rifiuta **prima di toccare qualunque cosa**
    con «Correzione non salvata: <comeConfigurare>.» (il testo dell'emissione resta «Documento non emesso: …»). Lo stato si
    guarda prima: una bozza o una chiusa forgiate tornano alla scheda senza messaggio, una che non c'è al registro (BASSA 4
    della revisione);
  - senza profilo «Configura prima il profilo negozio.»; guasto (catena, dati della revisione, database) «Operazione non
    consentita.» con una riga nel registro dell'applicazione (mai il token). In questi tre casi la scheda si ridisegna con i
    **valori scritti nel modulo** (in LiveView il flash non tocca i campi);
  - vendita che non c'è, nel cestino o id illeggibile: il registro con «Operazione non consentita.»; non più emessa
    (chiusa, bozza): la scheda senza messaggio (lo standalone mette in modulo un changeset con l'errore sul solo stato, che
    la pagina non mostra); senza revisione sigillata: lo stesso, con una riga nel registro.

### 3. Il banco (voce 26 compresa)

- **Voce 26, fatta qui:** con i dati, `comandoBrowser` passa `GO_TELEGRAM_URL` e `banco.mjs` fa girare gli scenari di
  `SUL_GO_CON_INDIRIZZO` (`vendite-emetti`, `vendite-correggi`) **sul Go con Telegram** della 074b invece che sul Go del
  confronto, in un contesto suo con il suo accesso (chiuso alla fine). È lo stesso binario sugli stessi dati subito dopo
  l'import, con `indirizzo_pubblico = https://go-telegram.invalid:8443`; l'origine passa già dal Caddy e dalla CA
  dell'istanza. Lì girano solo `telegram-acceso` (HTTP, sulle buste 23 e 26) e questi due, che usano vendite loro. Sul
  database vuoto il Go con Telegram non c'è: gli scenari girano sul Go del confronto (solo `/sales/nuova`). Costo: una
  ventina di righe in `banco.mjs`, una riga in `browser.go`; nessuna immagine da ricostruire (`banco.mjs` è montato).
- `vendite-emetti`: tolti i quindici `solo_go`; le attese con i dati sono quelle dell'emissione riuscita, uguali nelle due
  app (codici `V-2025-0001…0004`, forma del link, «Emessa», revisione 1, riga del registro, `sale.issued` +2).
- `vendite-correggi` (nuovo): una vendita sua del **2024** per vista (il contatore del 2024 è solo suo), emessa; il modulo
  della correzione (pulsante, campi, valori, niente note interne, niente parti della bozza); la data nel 2025 rifiutata
  sotto il campo, nessuna revisione; la correzione riuscita (articolo e prezzo) con il messaggio, la forma del link, lo
  stesso codice, revisioni 1 e 2; la ricarica senza link; il dipendente senza modulo; `sale.issued` +1, `sale.revised` +1.
- `vendite-correzione` e `vendite-correzione-dipendente` (HTTP, sola lettura su `/sales/1`, la vendita sintetica emessa):
  il modulo, il pulsante, la conferma, i valori della data, del prezzo e dell'acquirente, l'articolo, niente note interne né
  «Salva bozza»; il dipendente nessun modulo.

## File toccati

- Nuovi: `internal/vendite/correzione.go`, `internal/vendite/correzione_test.go`, `internal/importer/immutabili_test.go`,
  `internal/web/vendita_correzione.go`, `internal/web/vendita_correzione_test.go`, `bench/scenari/vendite-correzione.json`,
  `bench/scenari/vendite-correzione-dipendente.json`, `bench/browser/vendite-correggi.json`, questa ricevuta.
- Cambiati: `internal/vendite/emissione.go` (`scriviRevisione` estratta da `Emetti`, stessa INSERT), `internal/vendite/bozza.go`
  (`leggiPerScrivere` legge anno e numero), `internal/vendite/foto_test.go` (l'orologio in `provaFoto`),
  `internal/web/vendite.go` (interfaccia con `Correggi`, la rotta), `internal/web/vendita_scheda.go` (il modulo sull'emessa
  del titolare), `internal/web/vendita_bozza.go` (`Correzione`, `Pulsante`, `Conferma` del modulo), `internal/web/pagine/vendite.html`,
  `internal/web/vendite_test.go` (i finti con `Correggi`), `internal/web/ruoli_test.go` (una riga), `internal/web/guscio_test.go`
  (una rotta con il guscio), `internal/web/vendita_bozza_test.go` e `vendita_emissione_test.go` (il titolare ha ora il modulo
  della correzione sull'emessa), `tools/banco/browser/banco.mjs` (`venditeCorrezione`, `SUL_GO_CON_INDIRIZZO`),
  `tools/banco/browser.go` (`GO_TELEGRAM_URL`), `tools/banco/browser_test.go`, `tools/banco/dati_test.go`,
  `bench/browser/vendite-emetti.json`, `docs/SVILUPPO.md` («Vendite: la correzione»), `docs/domande-aperte.md` (voce 26,
  voce 27 nuova), `docs/manuale/da-scrivere.md`.

## Prove

`CGO_ENABLED=0 -tags nodynamic`; la prova concorrente anche con `-race`. Dati tutti inventati.

- `internal/vendite/correzione_test.go`:
  - `TestCorreggiVendita` (vendita con due foto e note interne, profilo cambiato dopo l'emissione, foto della bozza tolta:
    revisione 2 **colonna per colonna** (anche il numero delle colonne), precedente la 1, stesso documento, venditore di
    adesso, impronta del token nuovo, scadenza dalla fine della garanzia; la 1 **identica** con foto e sigillo; foto
    copiate dalla 1 con l'ora nuova; la 2 sigillata e chiusa alle foto; la vendita con i campi nuovi e `aggiornato_il`, note
    e numero rimasti; audit; contatore invariato; nessun token nel database; poi la 3 dopo la 2);
  - `TestCorreggiPrezzo` (testo importato lasciato, testo che non è un importo, prezzo nuovo, svuotato, `price_cents`
    forgiato vuoto, uguale e diverso, `price_text` forgiato, prezzo non valido senza scritture, note interne forgiate);
  - `TestCorreggiRifiuti` (assente, id 0, bozza, chiusa, senza sigillo, cestino, senza profilo prima del modulo, mesi 121,
    articolo vuoto, tre date fuori dall'anno con il valore rimesso, anno e mesi insieme, 31/12 che passa, nome del negozio
    lungo, condizioni di spazi; ogni volta niente cambia);
  - `TestCorreggiDallaRevisione` (la base è la revisione, non la vendita importata che dice altro; una correzione senza
    cambi fa la revisione 3 e non tocca `aggiornato_il`);
  - `TestCorrezioneFallitaNonLasciaNiente` (sei guasti: vendita, revisione, catena, foto, sigillo, audit; dopo, la 2);
  - `TestProiettaGuardia` (vendita chiusa, nel cestino o bozza dentro la transazione: `ErrNonEmessa`; senza differenze
    nessuna scrittura);
  - `TestCorrezioniConcorrenti` (otto correzioni insieme della stessa vendita: tutte riescono, numeri da 2 a 9 uno
    ciascuno, ognuna dopo quella prima, tutte sigillate, token diversi, la vendita come l'ultima);
  - `TestImmutabilitaAlConfine` (VEN-15: dopo emissione, correzione e una revoca, UPDATE di **ogni colonna** (anche con lo
    stesso valore), UPSERT e DELETE rifiutati su revisioni, foto, sigilli e revoche; la vendita con revisioni non si
    cancella; «Elimina bozza» rifiutata; niente cambia);
  - `TestNessunReplaceSulleTabelleImmutabili` (nessun `INSERT OR REPLACE`/`REPLACE INTO` sulle quattro tabelle nei sorgenti
    di `internal` e `cmd`; domanda 2).
- `internal/importer/immutabili_test.go`: `TestTriggerDiImmutabilitaDopoLImport` (dopo un import sintetico i nove trigger
  ci sono con lo **stesso testo** del database migrato, nessun altro trigger su quelle tabelle, e fermano UPDATE di ogni
  colonna e DELETE delle righe importate e una foto nuova sulla revisione sigillata).
- `internal/web/vendita_correzione_test.go`: `TestCorrezioneModulo` (il modulo byte per byte nelle parti che contano, per
  titolare; dipendente, chiusa e bozza), `TestCorreggiVendita` (302 con `esito`, messaggio, link della revisione 2 diverso
  dal primo e con l'impronta giusta, `no-store`, audit, note interne rimaste, token fuori da registro, audit, indirizzo e
  cookie, ricarica senza link), `TestCorreggiDatiNonValidi` (anno, mesi, articolo, prezzo: 200 con l'errore e il modulo),
  `TestCorreggiSoloTitolare`, `TestCorreggiRifiuti` (D-145 con i valori scritti, senza profilo, chiusa, bozza, cestino,
  999, 0, abc, -1, senza la mappa `sale`), `TestCorreggiGuasti` (database, catena, revisione, senza revisione; senza
  vendite il 500).
- Adattate: `TestModificaVenditaNonBozza`, `TestEmettiVendita` (il titolare ha il modulo della correzione sull'emessa),
  `TestRotteConGuscio`, `TestOgniRottaHaIlSuoPermesso`.
- `tools/banco`: `TestComandoBrowser` (`GO_TELEGRAM_URL` solo con i dati), `TestScenariSulGoConIndirizzo`,
  `TestScenariCorrezioneVenditaAtteseCoerenti`, `TestScenariBrowserDelRepo` (voci, attese, vuoto di `vendite-correggi`;
  attese nuove di `vendite-emetti`).

## Mutazioni

A mano con `to-be-deleted-after-use/slice-153/muta.py` (testo cambiato, test mirati: `./internal/vendite` per il dominio e
l'immutabilità, `./internal/web` per la pagina, `./tools/banco` per la voce 26, `./internal/importer` per i trigger
dell'import; file rimessi e impronte SHA-256 confrontate alla fine: uguali). Log `muta-1.log` e `muta-2.log`.
**90 valide: 89 uccise, 1 equivalente, 0 vive.**

- **Stato, revisione corrente, profilo** (D01–D06): stato non guardato o guardato male, revisione senza sigillo, la più
  bassa invece della più alta, errore senza revisione scambiato, profilo mancante ignorato.
- **Dati corretti** (D07–D24): base dalla vendita invece che dalla revisione (D08), anno non controllato o solo «non prima»
  (D09, D10), testo del messaggio (D11), le tre condizioni di `maybe_clear_imported_price_text` e il testo non tolto
  (D12–D16), campi dell'acquirente scambiati o persi (D17–D21, D24), mesi e centesimi persi (D22, D23).
- **Proiezione** (D25–D32): scrittura anche senza cambi, senza il «niente da scrivere», guardie dell'UPDATE su stato e
  cestino, righe prese, `aggiornato_il`, testo del prezzo non proiettato, errore della proiezione ignorato.
- **Revisione, catena, foto, sigillo, audit, transazione** (D33–D47, T01, T02): numero N+2, senza precedente, altro
  documento, catena non guardata, foto della bozza invece della revisione o nessuna foto, sigillo tolto, audit con azione,
  revisione o documento sbagliati, Rollback al posto del Commit, token mostrato diverso da quello salvato, controlli di
  `create_changeset` saltati, scadenza e fine garanzia sbagliate; **T01** la revisione corrente letta prima della
  transazione di scrittura (uccisa da `TestCorrezioniConcorrenti`); T02 il token fisso.
- **INSERT comune** (S01–S05), **pagina** (W01–W27: la rotta aperta al dipendente, D-145 tolta o con un altro testo, i
  messaggi, il link vuoto o perso, le destinazioni dei rifiuti, le righe nel registro, i valori scritti persi, il modulo
  per il dipendente o su una chiusa, senza conferma, verso `/modifica`, con le note interne, i testi del pulsante e della
  domanda, il pulsante della bozza), **banco** (B01–B03), **trigger** (M01–M06: un trigger d'immutabilità spento alla volta:
  lo vedono `TestImmutabilitaAlConfine` e `TestTriggerDiImmutabilitaDopoLImport`).
- **Primo giro:** 5 scritte male (non compilavano: D02, D16, D25, W05, W15), riscritte e uccise; 4 vive chiuse con prove più
  strette: D19 e D21 (`TestCorreggiVendita` ora corregge anche email, telefono, identificativo fiscale, provincia, CAP e
  indirizzo), D32 (`TestCorrezioneFallitaNonLasciaNiente` vuole il suo errore per ogni guasto: la catena non copre un passo
  che non ha scritto). **Equivalente:** D07 (le note interne lasciate nel modulo): il changeset le accetta senza limiti, e i
  dati corretti non le usano mai; il filtro resta, come `take_known/2` dello standalone.
- `-race`: `CGO_ENABLED=1 go test -race -count=3 -tags nodynamic -run 'Concorrent|Correg' ./internal/vendite` verde.
- **Dopo la revisione** (`muta-3.log`…`muta-6.log`, impronte uguali): 18 nuove. R01–R11 sui trigger della 0027, **una
  condizione alla volta** (id, vendita e numero, impronta della revisione; id, revisione e posizione della foto; id e
  revisione di sigillo e revoca; `RAISE(IGNORE)` al posto di `ABORT`); R12–R16 sulla pagina (testo della D-145 estesa, stato
  guardato prima, destinazione dell'assente, valori scritti, testo del registro); R17 il `main.` della prova statica; R18
  il nome in `TriggerSoloGo`. R04 è la stessa di R01 (contata una volta). Prima volta vive R01 e R05 (l'id di una revisione e
  di una foto: le altre condizioni coprivano le prove con gli stessi valori): chiuse con due casi nuovi di
  `TestNessunaRiscritturaConReplace` (stesso id con numero e impronta nuovi; stessa foto in un'altra posizione). Giro
  completo finale su tutto (`muta-5.log`, con W03, W12, W14, W25 e W26 riscritte sul codice di adesso in `muta-6.log`).
  **Totale sul codice di adesso: 107 valide, 106 uccise, 1 equivalente (D07), 0 vive.**

## Esito

- Primo giro di `scripts/check` (`check-1.log`) rosso solo su `gofmt` (due file di prova), formattati. Al primo giro di
  `internal/web` cadevano, come atteso, la lista delle rotte con il guscio, `TestModificaVenditaNonBozza` e `TestEmettiVendita`
  (il titolare ha ora il modulo della correzione sull'emessa): adattati.
- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` sull'albero finale (`check-3.log`, dopo le mutazioni e le prove più
  strette): **verde**. Voci 353: chiuse 63, rosse 0, parziali 215, aperte 64, fuori v1 11 (VEN-14 da aperta a parziale;
  si chiude dopo il banco); segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`.
- Dopo le decisioni e le correzioni della revisione, `scripts/check` di nuovo **verde** (`check-4.log`), stessi numeri.

## Scelte

1. **Una rotta a parte, `/correggi`**, invece di far correggere `/modifica`: lo standalone ha un solo evento `save` che
   decide con lo stato **mostrato** (le assegnazioni del socket); senza LiveView il modulo dice da sé cosa si voleva fare
   (bozza o correzione), e una bozza emessa da un altro nel frattempo non diventa una correzione fatta dal modulo della
   bozza. La tabella dei permessi aveva già la riga del titolare senza rotta.
2. **`scriviRevisione` estratta da `Emetti`**: una sola INSERT delle revisioni per emissione e correzione. Le prove della 152
   restano verdi; cinque mutazioni nuove (S01–S05) la guardano.
3. **I valori scritti restano nel modulo** quando la correzione si ferma per D-145, profilo o guasto (la pagina si
   ridisegna, 200): in LiveView i campi restano come scritti, e dopo un 302 andrebbero persi.
4. **Due correzioni insieme danno N+1 e N+2** (BEGIN IMMEDIATE e una sola connessione di scrittura: la seconda legge la
   revisione corrente dopo che la prima ha confermato). Lo standalone, con SQLite e Ecto, dà lo stesso o una sola riuscita
   (l'indice unico `vendita_id, numero_revisione`); mai due revisioni con lo stesso numero.
5. **`proietta` non scrive senza cambi** (come `Repo.update/1`): una correzione che non cambia niente fa comunque una
   revisione nuova con un link nuovo, ma la vendita resta com'è.

## Differenze dallo standalone

- **Senza LiveView il link della correzione passa da un 302 e una GET**, come l'emissione (scelta tecnica 1).
- **Senza indirizzo pubblico il Go non corregge (D-145 estesa)**, con «Correzione non salvata: …»: lo standalone ha sempre
  l'host.
- **D-148:** l'errore dell'anno si vede sotto la data solo nel Go.
- **D-149:** nel Go revisioni, foto, sigilli e revoche non si riscrivono nemmeno con `INSERT OR REPLACE` (4 trigger solo Go).
- **D-150, rotta a parte** (Scelte, 1): un `POST /modifica` forgiato su un'emessa torna alla scheda come nella 150, invece di
  correggere.
- **Errori della revisione** (`create_changeset` sui dati importati): «Operazione non consentita.» come nella 152, invece del
  changeset della revisione nel modulo.

## Decisioni applicate (04/12/2026)

Arrivate tramite il coordinatore dopo la revisione indipendente; righe già nell'inventario (non scritte dall'implementatore).
Le tre domande del primo resoconto sono chiuse così.

- **D-145 estesa** (Stefano, domanda 1): nella correzione il rifiuto senza indirizzo pubblico è «Correzione non salvata:
  <cosa configurare>.»; l'emissione resta com'è. Test: `TestCorreggiRifiuti`.
- **D-148** (Stefano): il Go tiene «Deve restare nell'anno del documento.» sotto il campo; lo standalone non mostra niente.
  Nello scenario `vendite-correggi` la fase `anno` aspetta un segnale neutro (`premiNeutro`: nel Go la pagina di `/correggi`,
  nello standalone il modulo senza `phx-submit-loading`) e `anno.errori` è una deviazione D-148 in `bench/deviazioni.json`
  (passi 0 e 1), tolta dalle attese.
- **D-149** (coordinatore, domanda 2): il buco di `INSERT OR REPLACE` si chiude **in questa slice** con quattro trigger
  `BEFORE INSERT` (migrazione `0027_vendite_nessuna_riscrittura.sql`), non con `recursive_triggers(1)`. Rifiutano una riga
  che ne troverebbe già una: revisioni per `id`, per `(vendita_id, numero_revisione)` e per `hash_token_pubblico`; foto delle
  revisioni per `id` e per `(revisione_vendita_id, posizione)`; sigilli e revoche per `id` e per `revisione_vendita_id`.
  Messaggi «… non si riscrivono». Sono nello schema Go e quindi nel database dell'import (che migra prima di copiare);
  `importer.TriggerSoloGo` li elenca con il perché e `TestTriggerDelloStandalone` li ammette solo da lì. Nessun INSERT
  legittimo scrive una riga già presente (emissione, correzione, foto della bozza, che sono un'altra tabella, e import su un
  database vuoto: le loro prove restano verdi). **VEN-15 al confine del database ora vale anche contro REPLACE.**
- **D-150** (coordinatore, domanda 3): la rotta separata `/correggi` resta.
- **Limite accettato (coordinatore, VEN-15):** con accesso diretto al database si può ancora **aggiungere** a mano una
  revisione N+1 sigillata (un INSERT di una riga nuova non è una riscrittura, e la catena si controlla nel codice, non in un
  trigger: D-146). Il coordinatore lo accetta: chi scrive direttamente nel database può comunque sostituire l'intero file.
  Il limite è annotato nella riga D-146 dell'inventario.
- **Seconda revisione (04/12/2026):** nessuna ALTA né MEDIA; tre BASSE corrette: `premiNeutro` dello standalone aspetta
  prima che il modulo prenda `phx-submit-loading` (timeout breve, non un errore) e poi che lo perda; il commento della 0027 e
  `SVILUPPO.md` dicono che anche `INSERT OR IGNORE` e `ON CONFLICT DO NOTHING` su una riga già presente vanno in ABORT;
  `TestTriggerDiImmutabilitaDopoLImport` prova anche REPLACE senza id su sigilli e revoche (la revisione) e sull'impronta per
  le revisioni.

## Correzioni dopo la revisione (04/12/2026)

1. Commento di `internal/web/vendita_bozza.go` riscritto (la correzione ha la sua rotta, D-150).
2. Il registro dell'applicazione nel ramo dei guasti dice «correzione della vendita non riuscita».
3. `TestNessunReplaceSulleTabelleImmutabili` riconosce anche `main.` davanti alla tabella.
4. Senza indirizzo pubblico la correzione guarda prima lo stato (`rifiutoSenzaIndirizzo`): bozza o chiusa forgiate alla
   scheda senza messaggio, assente al registro.
5. Prove nuove: `TestNessunaRiscritturaConReplace` rifà le prove del revisore con valori diversi (ora del sigillo, sigillo
   spostato riusando l'id, sigillo nuovo su una revisione sigillata, motivo della revoca, revoca spostata, revoca nuova
   sulla stessa revisione, revisione con lo stesso id anche con numero e impronta nuovi, con la stessa vendita e numero, con
   la stessa impronta, foto con lo stesso id anche in un'altra posizione, foto di una revisione non sigillata nella stessa
   posizione, e la sequenza «togli il sigillo all'ultima revisione, riscrivila, risigilla» passo per passo): falliscono
   tutte e niente cambia; poi un sigillo e una revoca legittimi passano. `TestTriggerDiImmutabilitaDopoLImport` conta ora 13
   trigger e prova REPLACE sulle righe importate. Adattate: `TestControllaCatena` (il caso con un'altra revisione 1 toglie
   anche il trigger nuovo, nella transazione che si annulla), le prove delle migrazioni (`TestMigrazioniSuDatabaseVuotoEDopoIlRiavvio`,
   `TestMigrazioneGiriSuUnDatabaseInUso`).

## Ipotesi da confermare al banco

1. Sullo standalone, dopo «Emetti correzione» con la domanda accettata, «Documento emesso. Conserva subito il link
   pubblico.» e il riquadro del link con la stessa forma dell'emissione (`/w/` + 43 caratteri).
2. Nella fase `anno` lo standalone non mostra errori in `#sale-form p` (`anno.errori` = «(nessuno)», D-148), il segnale
   neutro (`#sale-form` senza `phx-submit-loading`) arriva senza timeout e le revisioni restano 1.
3. Gli id dei campi del modulo dell'emessa nello standalone (`#sale-form [id^="sale_"]`) sono i quattordici del Go, nello
   stesso ordine, senza `sale_internal_notes` (e senza altri id che comincino con `sale_`).
4. I valori del modulo dell'emessa nello standalone: `2024-05-10 | Subito | <articolo> | 153,00 | 12`.
5. Lo standalone dopo la correzione non mostra più `#issue-sale`, `#photo-form`, `#delete-draft` (`0,0,0`), ha il
   pulsante «Emetti correzione» anche ricaricata, e il prezzo «Prezzo: 160,00 €».
6. `contaRegistro` vede `sale.revised` nella pagina dell'audit dello standalone (`/audit?action=sale.revised`).
7. Le revisioni nello standalone: «Revisione 1 · 2024-05-10 · <articolo> | Revisione 2 · 2024-05-10 · <articolo> corretto»
   (prima riga di ogni `li`).
8. I codici `V-2024-0001` (PC) e `V-2024-0002` (telefono): nessun altro scenario emette nel 2024, nelle due app.
9. **Voce 26:** il Go con Telegram risponde al browser (stesso Caddy e stessa CA), accetta le credenziali sintetiche del
   titolare e del dipendente, e l'emissione riuscita dà gli stessi valori dello standalone (codici `V-2025-0001…0004`, riga
   del registro, `sale.issued` +2); `pagina.fuori-origine` resta 0 (il link punta a `go-telegram.invalid`, ma non si apre).
10. HTTP: lo standalone su `/sales/1` per il titolare ha `#sale-form` con il primo `button` «Emetti correzione» e il
    `data-confirm`, il valore della data `2026-10-15` e del prezzo `120,50`, l'articolo nella `textarea`; per il dipendente
    niente modulo.

## Banco (04/12/2026)

Con il «memoria libera» del coordinatore (85 GB disponibili, nessun container `grgo-*`), dopo la seconda revisione. Binari
statici in `to-be-deleted-after-use/slice-153/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati `sintetici-import`;
guardia della memoria ogni 5 s (`guardia.sh`, sotto 10 GB ferma tutto), mai scattata: minimo disponibile **~83,7 GiB**
(87 772 792 kB).

- **Migrazione 0027 sull'istanza:** `schema_migrations` arriva a 27 e i quattro trigger `*_nessuna_riscrittura` ci sono,
  sia nel Go del confronto sia nel Go con Telegram (letti in sola lettura dopo `banco su`).
- **s153a** (giro completo): HTTP 105 scenari, 1477 passi, **0 inattese, 0 errori**; browser 46 scenari, 92 viste, **0
  inattese, 0 da decidere, 0 errori** (59 differenze attese, fra cui le due D-148). Nel log dello standalone nessun «Database
  busy» né «database is locked»: **la nota 8 non è tornata**, quindi nessun rigiro `s153b`.
- **Voce 26:** `vendite-emetti` e `vendite-correggi` sul Go con l'indirizzo pubblico: l'emissione e la correzione riuscite
  hanno gli stessi valori nelle due app (codici `V-2025-0001…0004` e `V-2024-0001`/`0002`, forma del link, messaggi, riga
  del registro, `sale.issued` e `sale.revised`); `pagina.fuori-origine` 0 in tutte le viste. La voce 26 di
  `docs/domande-aperte.md` si può togliere.
- **Ipotesi verificate (sullo standalone, `browser-s153a.json`):** 1 sì (messaggio e forma del link dopo la correzione);
  2 sì (fase `anno`: segnale neutro senza timeout, `anno.errori` «(nessuno)», revisioni 1); 3 sì (i 14 id `sale_*`, stesso
  ordine, senza note interne); 4 sì (`2024-05-10 | Subito | … | 153,00 | 12`); 5 sì (`0,0,0`, pulsante anche ricaricata,
  «Prezzo: 160,00 €»); 6 sì (`sale.revised` +1 dall'audit); 7 sì (le due righe delle revisioni); 8 sì (`V-2024-0001` e
  `0002`); 9 sì (voce 26, sopra); 10 sì (gli scenari HTTP `vendite-correzione` e `-dipendente` senza inattese).
- **Copertura con l'esito del giro verde** (`GESTRIP_BANCO_ESITO`, prima di `banco giu`, `check-6.log`): voci 353, chiuse
  **262**, rosse 0, parziali 16, aperte 64, fuori v1 11; segreti e dati veri OK.
- `banco giu`: «AVANZI: nessuno»; alla fine nessun container `grgo-*`, guardia fermata. Esito salvato in
  `to-be-deleted-after-use/slice-153/esito-s153a.json` (osservazioni in `browser-s153a.json`).

## Per il manuale

Sezione «Vendite: la correzione (slice 153)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della 160): «Emetti
correzione» solo del titolare e la domanda; la correzione non cambia il documento già spedito ma ne fa una revisione nuova
con lo stesso numero, le stesse foto e un link nuovo da copiare subito; il QR già nel pacco continua ad aprire la sua
revisione; la data solo nello stesso anno; il prezzo importato come testo resta finché non si cambia; le note interne non
c'entrano; senza indirizzo pubblico o profilo niente cambia.

## LSP

Non usato: le diagnostiche le hanno date `go vet`, `staticcheck` e `scripts/check`.
