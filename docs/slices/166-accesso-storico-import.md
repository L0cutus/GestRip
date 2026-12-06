# 166 — Accesso storico dei vecchi QR dopo l'import e segreto Flask (T4.13)

- **Piano:** `piano-T4.13-bozza.md` (approvato da Stefano il 05/12/2026), riga della 166; scelte tecniche 5 e 6,
  incongruenze 4 e 6.
- **Voci:** **VEN-31** fatta (controllo nell'import e trigger sulle modifiche); **OPS-27** coperta per lettura del
  segreto, backup e ripristino, **parziale in `vociDivise` fino alla T5** (scelta del coordinatore, 06/12): mancano la
  copia del segreto vero al passaggio e il rifiuto di un valore diverso da quello installato (installer e cutover).
- **D applicate:** **D-161** (il controllo dell'accesso storico sta nella transazione dell'import, dopo la copia, invece
  che in un trigger sugli INSERT; trigger solo sulle modifiche). Nessuna D nuova (ultima D-162).
- **Riferimento dello standalone:** `go-baseline` = `302439d` (`sales_legacy_access_requires_seal_update`,
  `revision_photo_metadata/3`, `SalePhotos.attach/3`, `copy_draft_photos/4`, import storico).
- **Modelli:** implementatore Opus (~215k token contati dallo strumento / ~28 min di orologio, più correzioni ~25k / ~16
  min); revisione Opus (~112k / ~13 min). LSP: non usato.

## Cosa cambia

- `internal/importer/importa.go`: `controllaAccessoFlask`, dopo la copia e le chiavi esterne, dentro la transazione
  dell'import (come la catena della D-146). Ogni vendita con `id_flask` e `accesso_flask_spento_il` vuoto, **anche nel
  cestino** come lo standalone, deve avere la revisione 1 sigillata e le foto uguali a quelle della vendita sui sei campi
  di `revision_photo_metadata/3` (posizione, chiave, nome file, tipo, byte, SHA-256; la data no), confrontate con due
  EXCEPT. Se no, una riga bloccante con solo codice e id (`vendite/accesso_flask_senza_sigillo`,
  `vendite/accesso_flask_foto_diverse`, tabella «sales», colonna «legacy_id»): niente nomi di file, chiavi o id Flask; la
  transazione si annulla e il database nuovo non resta.
- `internal/db/migrazioni/0029_accesso_flask_sigillo.sql`: trigger `vendite_accesso_flask_richiede_sigillo` sulle sole
  UPDATE di `id_flask` e `accesso_flask_spento_il`, traduzione di `sales_legacy_access_requires_seal_update` (stesse
  guardie su passaggio, NULL, doppione e revisione 1 sigillata; cambia il testo del RAISE). Nessun trigger sugli INSERT.
  `internal/importer/mappa.go`: tabella dei trigger aggiornata.
- **OPS-27:** segni di copertura su `firmeflask.TestLeggi`, `TestServeSegretoFlask`, `TestServeSegretoFlaskGaranzia`,
  `TestArchivioContenuto`, `TestRipristinoInCartellaNuova`; voce in `vociDivise` con la nota sulla T5.
- **Scelta tecnica 6:** la riga su `sale.legacy_linked` c'era già dalla 164; la sezione nuova la richiama.
- `docs/SVILUPPO.md`: sezione della 166.

## Differenze dallo standalone

- Lo standalone, quando installa il trigger, rifiuta un database che ha già vendite con l'accesso acceso senza sigillo; il
  Go no, perché la 0029 arriva prima del passaggio e ogni import fa già il controllo (coordinatore, 06/12).
- Le impronte si confrontano dopo la traduzione dell'import. A `go-baseline` lo standalone scrive `sha256` come TEXT di
  32 byte grezzi in tutte e due le tabelle (lo schema dice BLOB; D-42) e la copia della bozza tiene il tipo; l'importer
  del Go le scrive BLOB in tutte e due. Provato con test (sotto), come chiesto dal coordinatore.

## Revisione

0 ALTA, 1 MEDIA, 2 BASSE, corrette:
- MEDIA: tutte le vendite dei test erano nel cestino (la fixture riempie `deleted_at`), quindi nessun test provava una
  vendita normale e la mutazione «controlla solo il cestino» restava viva. Ora `accessoAcceso` mette `deleted_at = NULL`;
  «senza sigillo» e «foto diverse» girano fuori e dentro il cestino; caso buono anche nel cestino.
- BASSA: OPS-27 era chiusa per intero: ora in `vociDivise`.
- BASSA: caso buono «corretta più volte» (revisioni 2 e 3 sigillate, la 3 con una foto diversa; revisione 1 uguale alla
  vendita): l'import passa.
- Impronte (coordinatore): passano TEXT/TEXT (formato reale) e i due misti TEXT/BLOB e BLOB/TEXT; si fermano con un byte
  cambiato, tutto BLOB e misto; un avviso `tipo/impronta_testo` controlla che il TEXT arrivi davvero come TEXT.
- Verificati dal revisore: query uguale al confronto ordinato dello standalone (indice unico per posizione, tabelle
  STRICT senza COLLATE); nessun rifiuto di dati buoni (foto in ordine diverso, vendita corretta, cestino); rapporto senza
  dati; rollback; 0029 sicura su un database in uso; nessun codice Go cambia `id_flask` o l'accesso.

## Mutazioni

- Implementatore: 22 (14 import, 8 trigger), 21 uccise, 1 equivalente (`sha256` legata a `chiave` dal CHECK
  `chiave = lower(hex(sha256))`).
- Revisore: **28 provate, 28 valide, 24 uccise, 3 equivalenti, 1 viva poi uccisa** (M3b, «solo nel cestino»: dopo la
  correzione cadono 9 casi; uccisa anche l'opposta). Equivalenti: `sha256` tolta e `chiave` tolta (CHECK), `BEFORE
  UPDATE` su tutte le colonne (la guardia sul passaggio richiede comunque il cambio delle due colonne).

## Test instabile

In un giro di `scripts/check` dell'implementatore è caduto `TestLavoratoreFotoCheLoStandaloneAccetta`
(`internal/imaging`, non toccato dalla 166), poi passato da solo e nei giri dopo, compreso quello del capo-slice: voce 32
delle domande aperte (coordinatore, 06/12).

## Banco

Con il «memoria libera» del coordinatore (Basalt a 2 slot accesa, Strata spenta, 27 GB, disco al 70%). **s166a verde al
primo giro, nota 8 non comparsa** (secondo giro di fila dopo la 165b):
- l'import della catena passa il controllo nuovo (vendita sintetica con `id_flask` 4711, revisione 1 sigillata, foto
  uguali);
- HTTP 117 scenari, 1551 passi, 0 inattese; browser 52 scenari, 104 viste, 77 attese, 0 inattese, 0 errori;
- `contaRegistro: standalone 319 chiamate, 24.2 s di attesa; go 319 chiamate, 0.1 s di attesa`; `banco esegui` 1882 s;
- guardia mai scattata (minimo ~22,5 GiB); `banco giu`: «AVANZI: nessuno»;
- copertura con l'esito di s166a: voci 353, chiuse 276, rosse 0, parziali 18 (OPS-27 in `vociDivise`), aperte 48,
  fuori v1 11.

## Per il manuale (168)

Niente di visibile nell'uso di tutti i giorni. Per il capitolo dell'import: se una vendita del vecchio programma ha il
vecchio QR attivo ma la sua prima versione non è sigillata con le stesse foto, l'import si ferma e il rapporto dice il
numero della vendita.
