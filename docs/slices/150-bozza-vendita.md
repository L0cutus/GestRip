# 150 — Bozza di una vendita: creazione, modifica ed eliminazione

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 150; scelte tecniche 4 e 5;
  risposta B: chi fa cosa sulle vendite come oggi). Lo standalone a `go-baseline`: `Sale.draft_changeset/2`,
  `cast_price_euros/1`, `with_price_euros/1`, `trim_strings/2`, `validate_sale_date/1` (`online_sales/sale.ex`),
  `OnlineSales.create_draft/2`, `update_draft/3`, `delete_draft/2`, `fetch_sale/2`, `require_status/2`
  (`online_sales.ex`), `Money.cents/1` e `euros/2` (`money.ex`), `SalesLive` (`mount/3`, `handle_params :new`, eventi
  `new`, `save`, `delete`, `finish/2`, `owner_denied/1`, `new_sale/0`, `select_sale/2` e il modulo `#sale-form` di
  `render/1`), `CoreComponents.input/1` e `translate_error/1`, il catalogo `priv/gettext/it/LC_MESSAGES/errors.po`,
  `Audit.insert/6`, la migrazione `20260905193000` (CHECK `valid_sale_date_range`, `sale_photos` con `on_delete:
  :delete_all`), i test `sales_live_test.exs` e `online_sales_test.exs` citati nelle prove. Ecto 3.14.2 (`mix.lock`).
  **D:** D-142 (testo della data oltre il 9987), D-97 estesa («Città»), D-143 (dopo il salvataggio la scheda), decise da
  Stefano il 03/12/2026 (sotto, «Domande aperte»).
- **Voci:** VEN-04 (nuova bozza), VEN-05 (prezzo in euro), VEN-06 (modifica di una bozza), VEN-07 (eliminazione di una
  bozza); VEN-02 ha ora anche «Nuova bozza» con i filtri. **Dipendenze nuove:** nessuna. **Migrazioni:** nessuna.
- **Modelli:** implementatore Opus.
- **Banco:** **da fare** (non lanciato dall'implementatore): scenari HTTP nuovi `vendite-nuova` e
  `vendite-nuova-dipendente`, scenario browser nuovo `vendite-bozza`, sotto «Banco».

## Cosa fa

### 1. Il dominio: `internal/vendite/bozza.go`

- `CreaBozza(ctx, modulo, contesto)` è `create_draft/2`: il changeset su una vendita nuova (i default di `%Sale{}`: 24
  mesi, il resto NULL), poi in **una transazione** l'INSERT in bozza (`stato = 'draft'`, le ore del negozio in UTC) e la
  riga `sale.draft_created`; dà l'id.
- `ModificaBozza(ctx, id, modulo, contesto)` è `update_draft/3`: nella transazione rilegge la vendita **fuori dal
  cestino** (`fetch_sale/2`: altrimenti `ErrVenditaNonTrovata`) e **ancora in bozza** (`require_status/2`: altrimenti
  `ErrNonInBozza`), applica il changeset ai valori salvati, riscrive le sole colonne cambiate con `aggiornato_il` (senza
  cambi niente UPDATE, come `repo.update/1`) e scrive `sale.draft_updated` (anche senza cambi, come lo standalone).
- `EliminaBozza(ctx, id, contesto)` è `delete_draft/2`: stessi controlli, poi `DELETE` vero della riga (le foto della
  bozza vanno con `ON DELETE CASCADE`, come `sale_photos`) e `sale.draft_deleted`.
- Le righe d'audit sono quelle di `Audit.insert/6` con il contesto `%{actor: email}` di `SalesLive`: attore, azione,
  risorsa `sale`, l'id, esito `ok`, dati `{}`, **senza** ip né user_agent. Se la riga non si scrive niente cambia
  (`TestBozzaSenzaAuditNienteCambia`).
- **Il changeset di Ecto com'è** (come il profilo del negozio della 087), sui campi di `@draft_fields` più `price_euros`:
  - `cast/3`: un campo che non arriva non cambia; vuoto o di soli spazi Unicode è NULL (`empty_trimmed_string?`); è un
    cambio solo se diverso dal salvato; un campo arrivato come lista o mappa è «Valore non valido.»;
  - la data con `cast_date/1` di Ecto: `Date.from_iso8601/1` (segno facoltativo, quattro cifre, giorno che esiste nel
    calendario ISO; il «+» si toglie), poi `NaiveDateTime.from_iso8601/1` tenendo il giorno (con «T» o lo spazio,
    frazioni e fuso facoltativi), o le tre parti `sale[sale_on][year|month|day]` (`DataDaiPezzi`); uno spazio davanti
    «Valore non valido.» (correzione dopo la revisione); gli interi con `cast_integer/1`: meno di 32 byte, poi
    `Integer.parse/1` letto per intero (segno e zeri davanti sì, spazi e decimali no; fino a 31 cifre, oltre i 64 bit);
  - `trim_strings`: solo i cambi di testo, e un valore ripulito uguale al salvato non è più un cambio;
  - `validate_required` su data, canale, articolo, acquirente e mesi, sul valore che resterebbe e solo per i campi senza
    un errore di cast: «Campo obbligatorio.»;
  - `validate_sale_date`: anno oltre il 9987 «Data fuori dall'intervallo consentito (al massimo il 31/12/9987).»
    (**D-142**; lo standalone mostra «is outside the supported range»);
  - `validate_inclusion` del canale (eBay, Vinted, Etsy, Subito, Sito, Altro, maiuscole comprese): «Valore non valido.»;
  - `cast_price_euros`: il prezzo in euro con `Money.cents/1` («150» 15000, «150,50» e «150.50» 15050; cifre ASCII,
    virgola o punto e al più due decimali, al più 20 byte, dentro i 64 bit; altrimenti «Prezzo non valido: scrivi
    l'importo in euro, per esempio 150 oppure 150,50.» sul campo). Un prezzo nuovo toglie il testo importato
    (`prezzo_testo`), svuotarlo toglie centesimi e testo, non toccarlo (anche riscritto uguale) li lascia tutti e due;
  - `validate_number`: mesi da 0 a 120 («Almeno 0.», «Al massimo 120.»), `price_cents` almeno 0 (è nel cast: un modulo
    forgiato lo può mandare, e lascia il testo importato, come lo standalone);
  - `validate_length` in grafemi, sui cambi: articolo 2000; matricola, acquirente, indirizzo, email 255; CAP 20; città
    120; provincia 20; telefono 80; identificativo fiscale 40; note interne senza limite: «Troppo lungo (massimo N
    caratteri).»;
  - i CHECK del database con il changeset valido: l'unico che le validazioni non coprono è `valid_sale_date_range` (dal
    0001-01-01): l'anno zero o negativo è «Valore non valido.» (`check_constraint/3` senza messaggio).
- Un rifiuto è `*BozzaRifiutata`: gli errori dei soli campi **arrivati** (il modulo li mostra solo così,
  `used_input?/1`) e i valori del modulo come `input_value/3` (il cambio ripulito, il testo scritto dove non c'è un
  cambio, il salvato o il default dove il campo non arriva).
- `ValoriNuovaBozza(oggi)` è `new_sale/0` per il modulo (la data di oggi in negozio, 24 mesi), `ValoriBozza(scheda)` il
  modulo di una bozza salvata, con il prezzo di `price_input/2` (`IngressoEuro`: il testo importato se non è vuoto,
  altrimenti i centesimi come «120,50»).
- `vendite.Nuove(d, o)` prende ora l'orologio del negozio e tiene il registro delle azioni.

### 2. La pagina (`internal/web/vendita_bozza.go`, `vendite.go`, `vendita_scheda.go`, `pagine/vendite.html`)

- **Una pagina sola, come lo standalone** (scelta tecnica 4): sotto il registro la sezione della vendita.
  - `GET /sales` ha sotto il registro «Nuova vendita» con il modulo vuoto (`mount/3`: `select_sale(new_sale())`), senza
    barra; `GET /sales/nuova` (`handle_params :new`) lo stesso con «← Indietro» al registro con i filtri;
  - la scheda di una **bozza** (`GET /sales/{id}`) ha sotto il riquadro il modulo con i valori salvati e, solo per il
    titolare, «Elimina bozza» con la conferma «Eliminare questa bozza?»; una vendita emessa o chiusa non ha né l'uno né
    l'altro (la correzione è della 153);
  - l'elenco `#sale-revisions` c'è sempre, anche vuoto, come lo standalone.
- Il modulo `#sale-form` («Salva bozza») ha i campi, gli id (`sale_<campo>`), i nomi (`sale[<campo>]`), le etichette
  (con «Città» accentata, **D-97** estesa; lo standalone ha «Citta»), i tipi (`date`, `select`, `textarea`, `number` con `min="0"` e
  `max="120"`, `email`, il prezzo `text` con `inputmode="decimal"` e il segnaposto «es. 150,00») e i `required` dello
  standalone, in due colonne dal telefono largo in su. Gli errori stanno sotto il loro campo (`<p class="field-error">`).
  Le due caselle di più righe (articolo e note interne) passano da `aCapoUnix`.
- `POST /sales/nuova` (save di una vendita nuova) e `POST /sales/{id}/modifica` (save di una bozza), per tutto il
  personale: riuscito, **302 alla scheda** con i filtri e «Vendita salvata.»; rifiutato, la pagina ridisegnata (200) con
  i valori e gli errori, senza messaggio in alto (la scheda rilegge il riquadro dal salvato).
- La modifica di una vendita che **non è più una bozza**: il dipendente torna alla scheda con «Operazione riservata al
  titolare.» (`owner_denied/1`: lo standalone manda il save di un'emessa alla correzione, che è del titolare); il titolare
  torna alla scheda senza messaggio (vedi «Scelte», 4). Una vendita che non c'è, nel cestino o un id illeggibile: il
  registro con «Operazione non consentita.» (`finish/2`).
- `POST /sales/{id}/elimina` è l'evento `delete`, con `azioneDelTitolare`: il dipendente torna alla scheda con «Operazione
  riservata al titolare.» e la bozza resta; il titolare: riuscito, il registro con i filtri, **senza messaggio** (come
  `select_sale(new_sale())`); una vendita emessa «Eliminazione non consentita.» sulla scheda; una che non c'è più (o un id
  illeggibile) la stessa frase sul registro.
- L'azione dei moduli porta i filtri del registro nell'indirizzo (l'`index_params` del socket): dopo il salvataggio o
  l'eliminazione il registro è quello di prima.
- Moduli forgiati e guasti: senza la mappa `sale[…]` (nello standalone l'evento non trova la sua clausola e la pagina si
  ricollega) si torna alla pagina senza messaggio; un guasto del database ridisegna con «Operazione non consentita.» e i
  valori scritti (creazione) o il salvato (modifica), con una riga nel registro senza i valori; l'eliminazione guasta dà
  «Eliminazione non consentita.».
- **«Nuova bozza»** è ora sempre un link a `/sales/nuova` con i filtri: tolto il controllo `haRotta` della 148, che con la
  rotta registrata sarebbe sempre vero (una mutazione lì sarebbe stata equivalente, come nella 149 per le righe).

## File toccati

- Nuovi: `internal/vendite/bozza.go`, `internal/vendite/bozza_test.go`, `internal/web/vendita_bozza.go`,
  `internal/web/vendita_bozza_test.go`, `bench/scenari/vendite-nuova.json`, `bench/scenari/vendite-nuova-dipendente.json`,
  `bench/browser/vendite-bozza.json`, questa ricevuta.
- Cambiati: `internal/vendite/vendite.go` (`Nuove(d, o)`, orologio e registro), `internal/vendite/registro_test.go`
  (l'orologio della prova), `internal/web/vendite.go` (interfaccia `Vendite` con le tre azioni, rotte, `datiVendite` con
  sezione, modulo ed eliminazione, «Nuova bozza» senza `haRotta`, il modulo vuoto su `/sales`),
  `internal/web/vendita_scheda.go` (`mostraScheda`: il modulo e «Elimina bozza» di una bozza), `internal/web/pagine/vendite.html`
  (la sezione, il modulo, «Elimina bozza», il template `errori-vendita`), `internal/web/statici/app.css` (cinque regole
  `vendita-…`), `internal/web/vendite_test.go` (i finti con le tre azioni, «Nuova bozza» sempre, `conRotteVendita` tolto),
  `internal/web/vendita_scheda_test.go` (la bozza con il modulo), `internal/web/ruoli_test.go` (tre righe nuove e la
  rotta di «delete»), `internal/web/guscio_test.go` (tre rotte col guscio), `internal/web/a_capo_test.go` (le due caselle),
  `cmd/gestrip/main.go` (`vendite.Nuove(d, clock.Sistema{})`), `tools/banco/browser/banco.mjs` (`venditeBozza`),
  `tools/banco/browser_test.go` (voci, attese e il vuoto di `vendite-bozza`), `tools/banco/dati_test.go` (`atteso_dati`
  ammessi per `vendite-nuova*`, `TestScenariBozzaVenditaAtteseCoerenti`), `docs/SVILUPPO.md` (sezione «Vendite: la bozza»,
  le righe del registro e della scheda), `docs/manuale/da-scrivere.md` (sezione della 150).

## Prove

`CGO_ENABLED=0 -tags nodynamic`. Tutti i dati inventati («Anello inventato», «Acquirente Prova», `example.test`…).

- `internal/vendite/bozza_test.go`:
  - `TestCreaBozzaMinima` (testi ripuliti anche dallo spazio non separabile, facoltativi vuoti NULL, 24 mesi, stato e ore,
    la riga d'audit con attore, risorsa, id, esito e dati, senza ip e user_agent; tutti i campi; un campo che non arriva);
  - `TestCreaBozzaObbligatori` (i cinque vuoti o di soli spazi Unicode, mesi svuotati, errori dei soli campi arrivati,
    niente scritto);
  - `TestCreaBozzaCanali` (i sei, con spazi; «ebay», «EBAY», altri);
  - `TestCreaBozzaMesi` (**0, 120**, «+24», «007», «-0»; **121**, **-1**, enormi, testo, «24.0», spazi, «1e2», cifre
    arabe, «+-1»);
  - `TestCreaBozzaData` (**9987-12-31**, 0001-01-01, «+2026-10-15», 29/02 del 2024 e del 2000; **9988-01-01** e «+9999…»
    con il messaggio inglese; 30/02, 29/02 del 2025, del 1900 e del 2100, mese 13 e 00, altre forme, uno spazio, un istante, «10000-01-01»; anno zero e
    negativi «Valore non valido.» solo con il resto buono);
  - `TestCreaBozzaLunghezze` (ogni campo **al massimo** e **uno di più**, in grafemi «é» composti, dopo la ripulitura;
    note senza limite; la tabella dei massimi);
  - `TestCreaBozzaPrezzo` («150», «150,50», «150.5», «0», «0,01», spazi ai bordi, **vuoto**, il massimo dei 64 bit,
    20 byte; **negativo**, migliaia, **tre decimali**, simbolo, testo, «150,», «,50», **21 byte** (anche dentro i 64 bit),
    oltre i 64 bit, uno spazio in mezzo; niente scritto);
  - `TestCreaBozzaCampiForgiati` (liste, `price_cents` buono, negativo, enorme, testo; euro che vincono sui centesimi;
    stato e testo del prezzo non nel cast);
  - `TestCreaBozzaValoriDopoUnRifiuto` (`input_value/3` campo per campo, il default dei mesi);
  - `TestModificaBozza` (senza cambi niente UPDATE e `aggiornato_il` fermo, i cambi, un facoltativo svuotato NULL, le righe
    d'audit, un rifiuto che non cambia niente);
  - `TestModificaBozzaPrezzoImportato` (testo importato non toccato, con spazi, centesimi forgiati, prezzo nuovo,
    svuotato, rifiutato, testo di soli spazi, stessi centesimi da un altro testo);
  - `TestBozzaSoloInBozza` (emessa e chiusa `ErrNonInBozza`; cestino, 999, 0, −1 `ErrVenditaNonTrovata`; niente audit);
  - `TestEliminaBozza` (la riga e la sua foto della bozza via, l'altra resta, l'audit, la seconda volta non trovata);
  - `TestBozzaSenzaAuditNienteCambia` (un trigger che rompe l'audit: creazione, modifica ed eliminazione annullate);
  - `TestValoriDelModulo` (`ValoriNuovaBozza`, `ValoriBozza`, `IngressoEuro`).
- `internal/web/vendita_bozza_test.go`:
  - `TestNuovaVenditaPagina` (titolare e dipendente: barra, registro, il modulo intero byte per byte con la data del
    negozio; con i filtri nella barra, nell'azione e in «Nuova bozza»; `/sales` con lo stesso modulo e senza barra);
  - `TestCreaVendita` (titolare e dipendente: 302 alla scheda con i filtri, «Vendita salvata.» una volta, riquadro e modulo
    con i valori salvati e il prezzo «120,00», «\r\n» salvati «\n», «Elimina bozza» col suo modulo solo al titolare,
    l'audit con l'attore);
  - `TestCreaVenditaRegoleDeiCampi` (25 rifiuti, ognuno con l'errore **sotto il suo campo**, un errore solo, il valore
    scritto, niente in alto, niente scritto: obbligatori, canale, mesi 121/−1/vuoti/testo, anno 9988, 30/02, anno zero,
    prezzo negativo/tre decimali/troppe cifre/con «euro», ogni lunghezza + 1; poi 10 bordi buoni salvati: mesi 0 e 120,
    9987-12-31, «150», «150,50», «99.90», prezzo vuoto, CAP di 20, articolo di 2000, «Subito»);
  - `TestModificaVendita` (il modulo con il testo importato, un rifiuto con il riquadro del salvato e il modulo scritto,
    il salvataggio con il messaggio, il testo importato che resta, l'audit);
  - `TestModificaVenditaNonBozza` (niente modulo su un'emessa; il dipendente con il rifiuto del titolare, il titolare
    senza messaggio; cestino, 999999, «abc», 0 al registro con «Operazione non consentita.»; niente scritto);
  - `TestEliminaVendita` (il POST forgiato del dipendente, un'emessa, il titolare con il ritorno senza messaggio, l'audit,
    non trovata e id illeggibile sul registro);
  - `TestModificaVenditaRifiutoSparita` (un rifiuto su una vendita sparita nel frattempo: il registro, non il 500);
  - `TestVenditaModuliForgiati` (sei moduli senza la mappa `sale`, un id illeggibile senza la mappa, un campo come lista,
    il 403 senza token, il login);
  - `TestVenditaBozzaGuasti` (creazione, modifica ed eliminazione con il database che non scrive; vendite guaste o
    assenti: 500);
  - `TestCentesimiDelleVenditeComeLeBuste` (23 testi, la stessa risposta di `buste.Centesimi`).
- Della 148 e 149 adattati: `TestRegistroVenditeVuoto`, `TestRegistroVenditeRighe`, `TestRegistroVenditePagine`
  («Nuova bozza» sempre), `TestSchedaVenditaRigheFacoltative` (la bozza ha il modulo).
- Ruoli, guscio, caselle: `TestOgniRottaHaIlSuoPermesso`, `TestAzioniDelTitolareConIlLoroRifiuto`, `TestRotteConGuscio`,
  `TestCaselleDiPiuRigheNormalizzate` con le righe nuove; `TestFiltroDelCestinoInOgniQuery` (internal/db) vede le query
  nuove (UPDATE e DELETE hanno il filtro anche se la transazione ha già controllato).
- `tools/banco`: `TestScenariBrowserDelRepo` con `vendite-bozza`; `TestScenariBozzaVenditaAtteseCoerenti` (nuovo).
  Rimesso a mano un difetto in `vendite-nuova.json` (tolto un `atteso_dati` del contatore, una Location in un 200): il test
  cade con due messaggi; rimesso il file, verde.

## Mutazioni

A mano con `to-be-deleted-after-use/slice-150/muta.py` (testo cambiato, test mirati: `./internal/vendite` per il dominio,
`./internal/web -run 'Vendit|Bozza|Centesimi'` per la pagina e il modello; file rimessi e impronte SHA-256 confrontate alla
fine: uguali). Log in `muta-1.log` e `muta-2.log`. **80 valide: 80 uccise, 0 equivalenti, 0 vive.**

- **Primo giro:** 80, di cui 1 che non compilava e 5 vive.
  - **D19** (lunghezza in byte invece che in grafemi) non compilava (l'import di `uniseg` restava senza uso): rifatta
    contando le rune, **uccisa** da `TestCreaBozzaLunghezze` («é» composto).
  - **D36** (`Money.cents` fino a 21 byte) era **viva**: il caso di 21 cifre cadeva comunque oltre i 64 bit. Nuovi casi
    «00000000000000000001» (20 byte, 100 centesimi) e «000000000000000000001» (21 byte, rifiutato), anche nel confronto con
    `buste.Centesimi`. **Uccisa.**
  - **D38** (bisestile solo «divisibile per 4») era **viva**: nuovi casi 1900-02-29 e 2100-02-29 rifiutati, 2000-02-29
    buono. **Uccisa.**
  - **W20** (modifica con un id illeggibile senza il controllo) era **viva**: l'id 0 dava «non trovata» lo stesso; un
    modulo senza la mappa `sale` però tornava a `/sales/0`. Nuovo caso in `TestVenditaModuliForgiati`. **Uccisa.**
  - **W23** (rifiuto della modifica su una vendita sparita nel frattempo: 500 invece del registro) era **viva**: nuovo
    `TestModificaVenditaRifiutoSparita` con le vendite finte. **Uccisa.**
  - **T5** (il riquadro di «Elimina bozza» nascosto) era **viva**: la prova guardava solo il modulo; ora guarda anche il
    `div` che lo contiene. **Uccisa.**
- **Uccise** (dominio, `bozza.go`): spazi Unicode non vuoti (D1); campo non testo accettato (D2); data (D3) o intero (D4)
  illeggibili accettati; ogni campo arrivato un cambio (D5); niente ripulitura (D6) o ripulito uguale al salvato ancora un
  cambio (D7); obbligatorio anche dopo un errore di cast (D8) o solo sui cambi (D9); 9987 rifiutato (D10); canale non
  controllato (D11); prezzo svuotato (D12) o nuovo (D13) che lascia il testo importato; prezzo non valido accettato (D14);
  centesimi negativi accettati (D15); mesi −1 (D16) e 120 (D17); lunghezza al massimo rifiutata (D18) o in rune (D19);
  anno zero accettato (D20); centesimi oltre i 64 bit (D21); errori dei campi non arrivati mostrati (D22); valori del
  rifiuto con il testo scritto prima del cambio (D23) o senza il salvato (D24); niente default dei mesi (D25); nomi delle
  tre azioni d'audit (D26–D28); niente audit senza cambi (D29); modifica (D30) ed eliminazione (D31) di una non bozza;
  rilettura senza il filtro del cestino (D32); `aggiornato_il` fermo (D33); testo di soli spazi del prezzo mostrato (D34);
  centesimi scritti male nel modulo (D35); 21 byte (D36); segno dell'anno (D37); bisestili (D38); anno negativo senza
  «-» (D39); modulo nuovo senza i 24 mesi (D40); testo importato non tolto nel database (D41); testo importato non letto
  (D42); eliminazione che non cancella (D43); CAP di 21 (D44); mesi non obbligatori (D45); ora sbagliata (D46).
- **Uccise** (pagina, `vendita_bozza.go`, `vendita_scheda.go`, `vendite.go`): caselle con «\r\n» (W1); modulo senza la
  mappa accettato (W2); niente «Vendita salvata.» (W3); scheda senza i filtri (W4); messaggio in alto su un rifiuto (W5);
  dipendente senza il rifiuto del titolare (W6); titolare con il rifiuto (W7); non trovata sulla scheda (W8); messaggio
  dopo l'eliminazione (W9); eliminazione non trovata sulla scheda (W10); «Elimina bozza» al dipendente (W11); modulo su
  un'emessa (W12); il dipendente fermato torna al registro (W13); canale salvato non scelto (W14); niente modulo su
  `/sales` (W15); niente barra su `/sales/nuova` (W16); valori persi dopo un guasto (W17); azione senza i filtri (W18);
  «Nuova bozza» senza i filtri (W19); id illeggibile (W20); modulo senza mappa sulla modifica (W21); valori del rifiuto
  persi (W22); vendita sparita (W23); id illeggibile nell'eliminazione senza messaggio (W24); guasto senza messaggio (W25);
  barra senza i filtri (W26).
- **Uccise** (modello): errori del prezzo non mostrati (T1); «Elimina bozza» senza la domanda (T2); data non obbligatoria
  (T3); «Città» con l'accento (T4); riquadro dell'eliminazione nascosto (T5); «Elimina bozza» senza il token (T6); note
  interne non rimostrate (T7); mesi senza il massimo (T8).
- Non mutati: lo scenario browser (`venditeBozza` in `banco.mjs`) e i file JSON del banco, provati da
  `TestScenariBrowserDelRepo` e `TestScenariBozzaVenditaAtteseCoerenti`.

## Esito

- Pacchetti toccati (`internal/vendite`, `internal/web`, `internal/db`, `cmd/gestrip`, `tools/banco`): al primo giro di
  `internal/web` cadevano le prove della 148 che registravano a mano la rotta di «Nuova bozza» (`conRotteVendita`: la
  rotta ora c'è, registrarla due volte è un panic del mux) o che volevano «Nuova bozza» assente; adattate (sopra,
  «Prove»). In `tools/banco` lo scenario HTTP si chiamava come quello browser (`vendite-bozza`, vietato da
  `TestScenariBrowserDelRepo`): rinominati gli HTTP in `vendite-nuova*`. Poi verdi (`pacchetti.log`).
- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** (`check.log`): voci 353, chiuse 62, rosse 0, parziali 208,
  aperte 72, fuori v1 11 (VEN-04, VEN-05, VEN-06, VEN-07 e VEN-32 da aperte a parziali: chiuse dopo il banco); segreti e
  dati veri OK; senza `GESTRIP_BANCO_ESITO`.
- `-race` non lanciato: nessun codice concorrente nuovo (le scritture sono in una transazione sul database di scrittura).

## Scelte

1. **Il changeset di Ecto com'è, non una validazione «simile»** (come la 087): i casi limite si vedono nei dati. Un valore
   riscritto uguale (anche con spazi ai bordi) non cambia e non tocca `aggiornato_il`; un campo che non arriva non cambia;
   il testo importato del prezzo resta finché non si tocca il prezzo.
2. **Dopo il salvataggio, la scheda** (`/sales/<id>`, **D-143**): lo standalone resta sull'indirizzo dove era (`/sales/nuova` o
   `/sales`) e disegna la vendita salvata sotto il registro; senza LiveView il Go rimanda all'indirizzo della vendita, che
   mostra la stessa cosa e si può ricaricare. Dopo l'eliminazione, il registro (lo standalone resta su `/sales/<id>` con
   la vendita nuova sotto).
3. **Il modulo vuoto anche su `/sales`**: lo standalone lo disegna su `:index` (`mount/3` seleziona `new_sale()`), e i suoi
   test lo usano («invalid forms do not mutate…»). Il modulo manda a `POST /sales/nuova`.
4. **Il save del titolare su una vendita non più in bozza torna alla scheda senza messaggio.** Nello standalone il save di
   un'emessa del titolare è la correzione (153); un save partito da una bozza che nel frattempo è stata emessa finisce in
   `update_draft` → «must be draft», un changeset senza azione che il modulo non mostra: nessun messaggio. Il Go fa la
   seconda cosa finché la 153 non porta la correzione (la 153 deciderà la sua rotta). Per il dipendente invece
   «Operazione riservata al titolare.» (il suo save forgiato su un'emessa nello standalone).
5. **Non trovata sul registro con «Operazione non consentita.»**: è `finish/2` per `{:error, :not_found}` di
   `update_draft`; il Go torna al registro perché la scheda di una vendita che non c'è direbbe «Vendita non trovata.» e
   coprirebbe il messaggio. Per l'eliminazione la stessa cosa con «Eliminazione non consentita.».
6. **Guasti con un messaggio** invece della pagina LiveView che cade (come la 087 e la 086): «Operazione non consentita.»
   (il ramo `finish(socket, _)`), i valori scritti restano; il banco non può osservarlo.
7. **`vendite.Centesimi` è una copia di `buste.Centesimi`**: il pacchetto delle vendite non importa `internal/buste` (scelta
   tecnica 5 e SVILUPPO); `TestCentesimiDelleVenditeComeLeBuste` (in `internal/web`, che li vede tutti e due) le tiene uguali.
   Anche la lettura della data è la regola di `buste.DataISO`, riscritta qui con l'anno.
8. **Gli errori solo sotto i campi arrivati** (`used_input?/1`): un modulo forgiato senza un campo obbligatorio non salva
   e non mostra quell'errore, come lo standalone.
9. **Le foto della bozza eliminata**: le righe vanno con `ON DELETE CASCADE` (come `sale_photos`); i file restano
   all'archivio finché la raccolta dei file orfani della 144 non li toglie, come nello standalone (nessun `media.Accoda`
   qui; le foto della bozza arrivano con la 151, che può rivederlo).
10. **`aggiornato_il` e `creato_il`** con l'orologio del negozio in UTC al microsecondo, come `timestamps(type:
    :utc_datetime_usec)`.

## Differenze dallo standalone

- **Indirizzo dopo il salvataggio e dopo l'eliminazione** (Scelte, 2; D-143 per il salvataggio): il Go va alla scheda o al registro, lo standalone
  resta dov'era. Il banco non guarda l'indirizzo.
- **«Nuova bozza»** è un link (`<a id="new-sale">`) invece del pulsante `phx-click="new"`: stesso testo e stesso id,
  stesso indirizzo d'arrivo.
- **Le date delle vendite e quelle delle buste** non si leggono più allo stesso modo: le vendite accettano l'istante e la
  mappa come Ecto (correzione dopo la revisione), le buste no (`dataDalModulo`, scelta della 053). Non tocca lo standalone:
  è una differenza solo dentro il Go.
- **`price_cents` forgiato oltre i 64 bit** è «Valore non valido.» (non mostrato: il campo non c'è nella pagina); nello
  standalone l'INSERT cadrebbe. Solo un modulo forgiato.
- **Il messaggio di un salvataggio precedente** nello standalone resta in cima finché non si naviga (anche sopra un rifiuto
  successivo); nel Go ogni risposta ha solo il suo. Il banco carica la pagina da capo prima di ogni azione.
- **Un modulo senza la mappa `sale`**: nello standalone la pagina LiveView cade e si ricollega; il Go torna alla pagina
  senza messaggio. Solo un modulo forgiato.
- **Mancano per ora** sulla scheda di una bozza: le foto (151) ed «Emetti dati salvati» (152). Temporanee, non D.

## Domande aperte

Risposte di Stefano (03/12/2026, tramite il coordinatore), tutte come raccomandato:

1. **D-142:** con un anno oltre il 9987 il testo è «Data fuori dall'intervallo consentito (al massimo il 31/12/9987).» (lo
   standalone mostra «is outside the supported range», fuori dal suo catalogo). Corretto; righe D-142 in
   `bench/deviazioni.json` per `rifiuto.errori` del browser (le due viste).
2. **D-97 estesa:** «Città» con l'accento anche nel modulo della bozza. Corretto; righe D-97 in `bench/deviazioni.json` per
   `visibile:sale-form/label@10` dei due scenari HTTP (passi 2 e 3) e per `pagina.etichette` del browser.
3. **D-143:** dopo il salvataggio il Go apre la scheda `/sales/<id>` (Scelte, 2). Resta così; il banco non confronta
   l'indirizzo dopo il salvataggio (il browser non lo guarda, l'HTTP non salva), quindi nessuna riga in `deviazioni.json`.
4. Il save del titolare su una vendita emessa (Scelte, 4): resta fino alla 153, nessuna decisione.

## Correzioni dopo la revisione (03/12/2026)

Nessun difetto alto né medio. Tre **BASSE**, tutte verso lo standalone:

1. **La data come `cast_date/1` di Ecto 3.14.2** (`leggiData`, `DataDaiPezzi`): oltre a `Date.from_iso8601/1` ora si legge
   la forma data-ora di `NaiveDateTime.from_iso8601/1`, tenendo il giorno: «T» o uno spazio, ore, minuti e secondi di due
   cifre (ore fino a 23, minuti e secondi fino a 59), frazione facoltativa con il punto o la virgola, fuso facoltativo
   «Z», ±hh:mm, ±hhmm o ±hh (ore fino a 23, minuti fino a 59, «-00:00» rifiutato), che si scarta. E la mappa
   `sale[sale_on][year|month|day]` (letta nel Go da `dataInPezzi`): tre parti uguali e vuote sono il campo vuoto («Campo
   obbligatorio.»), tre interi letti per intero di un giorno che esiste (anni da -9999 a 9999, `Date.new/3`) la data,
   ogni altro caso (parte mancante, vuota, con spazi, non un testo, una lista) «Valore non valido.». Dopo un rifiuto una
   mappa non si rimostra (il campo è vuoto), un testo sì com'è scritto. **Verificato sullo standalone vero** (vedi sotto,
   «Verifica della data sullo standalone»).
2. **Gli interi come `cast_integer/1`** (`leggiIntero`): meno di 32 byte, altrimenti «Valore non valido.» (mesi e
   `price_cents`). Prove con 31 e 32 byte.
3. **Il modulo di `/sales` ridisegnato senza «← Indietro»**: il modulo sotto il registro porta il campo nascosto
   `da_registro=1`; il ridisegno dopo un rifiuto o un guasto non mette la barra e ritiene il campo (anche al secondo
   rifiuto), come lo standalone che resta su `/sales`. `TestNuovaVenditaDalRegistroSenzaBarra`.

Prove nuove o cambiate: `TestCreaBozzaData` (istanti buoni e rifiutati), `TestCreaBozzaMesi` (31 e 32 byte),
`TestCreaBozzaCampiForgiati` (`price_cents` di 31 e 32 byte), `TestDataDaiPezzi` (22 casi), `TestCreaVenditaDataComeEcto`
(istante, spazio, tre parti, parti vuote, mancanti, non testo, lista, ora fuori limite), `TestNuovaVenditaDalRegistroSenzaBarra`,
`TestNuovaVenditaPagina` (il campo nascosto su `/sales`).

**Mutazioni dopo le correzioni** (stesso `muta.py`, più `nuove_mutazioni.py`; log `muta-3.log` e `muta-4.log`, impronte
uguali): tutto l'elenco di prima più 25 nuove sul codice cambiato. Al primo giro 4 vive, 1 che non compilava e 3 vecchie
da riscrivere perché il testo era cambiato (W15, W16, W26 → W15b, W16b, W26b, uccise).
- **R13** (le tre parti vuote controllate solo su anno e mese) e **R16** (niente controllo dei 64 bit: 2^64+2026 diventava
  2026) erano **vive**: nuovi casi in `TestDataDaiPezzi`. **Uccise.**
- **R17** (il fuso «Z» trattato come un numero), **R18** (il controllo della lista `sale[sale_on][]`) e **R19** (il
  controllo delle parti annidate, al secondo giro) erano **equivalenti**: le parti che mancano si leggono 0, e una lista o
  una parte annidata lasciano già mancare la parte come testo. **Tolti i tre controlli**, così non restano mutazioni
  equivalenti. Anche il limite di ±1 000 000 su una parte (equivalente: `dataISO` rifiuta lo stesso) è stato tolto prima
  del giro. R19 non compilava (import senza uso): rifatta, poi equivalente come detto.
- **Uccise:** ore 24 (R1), minuti 60 (R2), secondi 60 (R3), fuso con 24 ore (R4) e 60 minuti (R5), «-00:00» (R6), solo «T»
  (R7), solo il punto nella frazione (R8), fuso senza «±hhmm» (R9), minuti del fuso obbligatori (R10), anni −10000 (R11)
  e 10000 (R12), una parte letta solo all'inizio (R14), 32 byte (R15), la mappa non letta (R20), «da_registro» con un
  valore qualsiasi (R21), la barra sempre (R22), il modulo che non si segna (R23), `/sales` senza il segno (R24), il segno
  sbagliato nel modello (R25), e di nuovo le mutazioni della data D3, D4, D10, D20, D37, D38, D39.
- **Totale sul codice di adesso: tutte le valide uccise, 0 equivalenti, 0 vive.**

Dopo le correzioni `scripts/check` è di nuovo **verde** (`check-2.log`): voci 353, chiuse 62, rosse 0, parziali 208, aperte
72, fuori v1 11; segreti e dati veri OK. Gli scenari non cambiano per queste tre correzioni.

## Decisioni di Stefano applicate (03/12/2026)

- **D-142:** `vendite.MsgDataFuoriAmbito` è «Data fuori dall'intervallo consentito (al massimo il 31/12/9987).»; il test
  nuovo `TestTestiDeiMessaggi` fissa parola per parola tutti i messaggi dei campi. Righe D-142 in `bench/deviazioni.json`
  (`vendite-bozza`, `rifiuto.errori`, le due viste) e in `TestScenariBrowserDelRepo`.
- **D-97 estesa:** l'etichetta «Città» nel modulo (`pagine/vendite.html`). Righe D-97 in `bench/deviazioni.json` per
  `visibile:sale-form/label@10` (scenari HTTP `vendite-nuova` e `vendite-nuova-dipendente`, passi 2 e 3) e per
  `pagina.etichette` del browser; il confronto HTTP della città ora è sull'etichetta, non su `testo:Citta`.
- **D-143:** dopo il salvataggio la scheda `/sales/<id>` (Scelte, 2); nessun confronto del banco la tocca.
- Mutazioni sul codice cambiato (`muta-5.log`): l'etichetta (T4, rovesciata), il testo della D-142 (M1) e un altro
  messaggio (M2): **uccise**.
- `scripts/check` dopo il banco: **verde** (`check-3.log`), voci 353: chiuse 62, rosse 0, parziali 208, aperte 72, fuori v1 11.

## Verifica della data sullo standalone (banco s150a, 03/12/2026)

Con l'istanza s150a accesa e il giro finito, nel container `grgo-s150a-app` (release `gestrip_standalone`; il filesystem
è in sola lettura, quindi lo script è passato sullo stdin: `docker exec -i grgo-s150a-app bin/gestrip_standalone eval
"IO.read(:stdio, :eof) |> Code.eval_string()"`), `Ecto.Type.cast(:date, x)` e `Ecto.Type.cast(:integer, x)` su 45 + 4
casi (script `to-be-deleted-after-use/slice-150/data.exs`, risposte in `eval-data.log`):

- **Uguali al Go** in tutte le forme di testo: la data, «+» davanti, «T» e spazio, frazione con il punto e con la virgola
  (anche di 10 cifre), «Z», «+01:00», «+0100», «+01», «-0000» e «-00» buoni; «-00:00», «t» e «z» minuscole, secondo 60,
  ora 24, «10:00» senza secondi, «10:00:00.» senza cifre, fuso +24:00 e +02:60, uno spazio in fondo, «20261015»,
  «10000-01-01» e «+10000-01-01» rifiutati; «-0001-01-01» e «0000-01-01» letti (poi il CHECK). La mappa: tre parti
  vuote nil, parte mancante o vuota o con lo spazio o «1,5» rifiutata, «+2026»/«010» letti, 30 febbraio rifiutato.
  `cast_integer`: 31 byte letti, 32 rifiutati, «+24» sì, « 24» no.
- **Diverso dal Go, corretto:** nella mappa `Date.new/3` accetta **ogni anno intero** (10000, −10000,
  18446744073709553642), mentre il Go li rifiutava («Valore non valido.»). Ora `DataDaiPezzi` li accetta: un anno oltre il
  9999 diventa il 9996 o il 9999 (stesso bisestile, così il 29 febbraio vale come sull'anno vero), che validate_sale_date
  ferma con la D-142 come lo standalone; uno sotto il −9999 il −9996 o il −9999, che il CHECK delle date ferma con «Valore
  non valido.» come lo standalone. Unica differenza rimasta (solo un modulo forgiato): dopo il rifiuto il campo della data
  mostra l'anno ridotto («9996-01-01») invece di «10000-01-01». Prove: `TestDataDaiPezzi` (anni grandi, bisestili, mese e
  giorno oltre i 64 bit) e `TestCreaVenditaDataComeEcto` (10000 con la D-142, −10000 con «Valore non valido.»).
  Mutazioni sul codice nuovo (`muta-6…9.log`): tutte uccise; i controlli di mese, giorno e intervallo degli anni che
  rifacevano quelli di `dataISO` (equivalenti) sono stati tolti.

## Per il manuale

Sezione «Vendite: la bozza (slice 150)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della 160): il modulo sotto il
registro e «Nuova bozza», i campi obbligatori, la garanzia 0–120 con 24, il prezzo in euro e il suo messaggio, gli errori
sotto i campi, «Vendita salvata.», il prezzo importato a parole, «Elimina bozza» solo del titolare con la domanda e senza
cestino.

## Banco

**Da fare dal coordinatore** (l'implementatore non lancia il banco). File pronti, non ancora girati, scritti da
`to-be-deleted-after-use/slice-150/genera_scenari.py`; la funzione browser è `venditeBozza` in `tools/banco/browser/banco.mjs`.

- **HTTP `vendite-nuova` (titolare, 7 passi) e `vendite-nuova-dipendente` (dipendente, 7 passi)**, sola lettura, con tutti
  e due i dati:
  - `/sales/nuova` e `/sales/nuova?stato=draft&cerca=+anello+&p=2`: codice, nessuna Location, «← Indietro» e il suo `href`
    (`/sales`, `/sales?cerca=anello&stato=draft`), «Nuova bozza», il contatore («0 vendite»; con `sintetici-import` «1
    vendita» senza il filtro delle bozze), nessun `#sale-detail` né «Elimina bozza», i canali, l'articolo vuoto, la data di
    oggi (confrontata fra le due app, senza attesa fissa), le etichette (la città a parte: `visibile:sale-form/label@10`, D-97), per ogni campo `name`,
    `required` e `type`, i mesi (`24`, `min` 0, `max` 120), il prezzo (`inputmode`, segnaposto, vuoto);
  - `/sales`: il modulo sotto il registro, senza barra;
  - `/sales/1`: niente «Salva bozza» né «Elimina bozza» (sul vuoto il 302 a `/sales`; con i dati la vendita sintetica
    emessa). Per il titolare non si confronta il campo dell'acquirente: lo standalone gli mostra il modulo della
    correzione («Emetti correzione»), che il Go avrà con la 153;
  - `/sales` alla fine: consuma «Vendita non trovata.» del passo prima sul vuoto (lo scenario finisce pulito).
- **Browser `vendite-bozza`** (desktop e telefono; con il database vuoto solo la pagina `/sales/nuova`): con
  `sintetici-import` crea e toglie le sue bozze, con nomi per vista («Anello banco 150 desktop»…), date del 2025:
  - `pagina`: titolo della sezione, etichette, campi (`nome:tipo*`), pulsante, 24 mesi, la data di oggi a Roma, nessun
    «Elimina bozza»;
  - `rifiuto` (il modulo senza la validazione del browser): anno 9988, articolo di soli spazi, prezzo «50 euro», 121
    mesi, CAP di 21 cifre → i cinque errori nell'ordine dei campi, nessun messaggio in alto, i valori rimasti, niente
    salvato;
  - `salva`: «Vendita salvata.», «Bozza», il riquadro intero, «150,50» nel campo, «Elimina bozza», la riga nel registro;
  - `modifica-rifiuto` (−1 mesi, «Almeno 0.», il riquadro col salvato) e `modifica` (dalla scheda caricata da capo: 12
    mesi, «99.90», articolo «… corretto»);
  - `elimina`: la domanda «Eliminare questa bozza?», nessun messaggio, «Nuova vendita» sotto, la ricerca «0 vendite»;
  - `dipendente` (un contesto suo): salva una bozza, niente «Elimina bozza»; il titolare la toglie (anche dopo un errore,
    nel `finally`), «0 vendite»;
  - `registro`: `sale.draft_created` 2, `sale.draft_updated` 1, `sale.draft_deleted` 2 per vista.
- **Ordine:** gli scenari HTTP girano per nome (`vendite-nuova` prima di `vendite-registro` e `vendite-scheda`) e non
  scrivono niente; il livello browser gira dopo tutto l'HTTP, quindi le bozze di `vendite-bozza` non toccano
  `vendite-registro` né `vendite-scheda`; alla fine non ne resta nessuna. Nessun altro scenario browser legge le vendite.
  (Il piano diceva che `vendite-registro` avrebbe visto «quelle create dalla 150»: con l'HTTP prima del browser non è
  possibile, e non serve.)
- **Ipotesi da verificare al primo giro:** gli errori dello standalone in `<p>` dentro `#sale-form` senza altri `<p>` (il
  componente `input/1` lo dice); `section h2` è il titolo della sezione nelle due app; il filtro `/audit?action=sale.…`
  dello standalone conta le tre azioni; la data di oggi nel campo è quella di Roma in tutte e due; il `select` dello
  standalone ha `required`. Se il primo giro dice altro, si correggono le attese con i valori misurati dopo aver capito
  perché.
- **Differenze attese:** nessuna nei campi confrontati. Nessuna riga nuova in `bench/deviazioni.json` (se Stefano sceglie
  le D proposte, una per `rifiuto.errori` e una per `pagina.etichette`).
- **Come si lancia** (coordinatore, con il «memoria libera»): solo `vendite-nuova*` (HTTP) e `vendite-bozza` (browser)
  con i dati sintetici, poi il giro intero prima del commit.

## Banco (03/12/2026)

Con il «memoria libera» del coordinatore, dopo le risposte di Stefano (D-142, D-97 estesa, D-143). Binari statici in
`to-be-deleted-after-use/slice-150/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati `sintetici-import`; guardia
della memoria sotto 10 GB ogni 5 s (`guardia.sh`), mai scattata: minimo disponibile **~28,7 GiB** (30 047 752 kB).

- **s150a** (giro completo): HTTP 99 scenari, 1439 passi, **16 inattese**, 0 errori: tutte in `vendite-nuova` e
  `vendite-nuova-dipendente`, passi 2 e 3, `attributo:sale_price_euros:value` e `attributo:sale_buyer_display_name:value`.
  **Scenario sbagliato, non il Go:** Phoenix non scrive l'attributo `value` per un valore nil, il Go scrive `value=""`; nel
  browser è lo stesso campo vuoto. Tolti i due confronti (`genera_scenari.py`). Browser 43 scenari, 86 viste: `vendite-bozza`
  **verde** al primo giro nelle due viste; 55 inattese e 1 errore tutti di `provider-telegram` desktop, perché lo standalone
  ha dato un 500 su `GET /audit` dopo 5016 ms con `Exqlite.Error database is locked` (**nota 8**).
- **s150b** (l'unico rigiro, completo, con gli scenari corretti e il Go dopo la correzione della data in tre parti, sotto):
  HTTP 99 scenari, 1439 passi, **0 inattese, 0 errori** (`vendite-nuova` e `vendite-nuova-dipendente` verdi, con le righe
  D-97 attese); browser 43 scenari, 86 viste, 53 differenze attese, **64 inattese e 1 errore, tutti di `provider-posta`
  desktop**, di nuovo per la **nota 8** (due `database is locked` nel log dello standalone, 500 su `GET /audit`).
  `vendite-bozza` **verde** nelle due viste, con le righe D-97 (`pagina.etichette`) e D-142 (`rifiuto.errori`). Come
  dice la regola, dopo il rigiro mi fermo: il banco resta rosso **solo per la nota 8**: **pubblicata per decisione di Stefano del 3/12**
  («pubblica», come per la 148).
- **Codici del Go** in s150b (log del container): 200, 201, 302, 400, 403, 404, 410, 415, 422, 429, più **un 500** e **un
  503** che non sono della 150 e non hanno dato differenze: il 500 è `GET /repairs/{id}/photos/{foto}` nello scenario
  browser `firma-riquadro` («foto non letta» quando la pagina cambia indirizzo 16 ms dopo: la richiesta viene annullata);
  il 503 è `GET /r/{token}/telegram` dello scenario HTTP `telegram-cliente`, a cui lo standalone risponde allo stesso modo.
  Li segnalo al coordinatore; non li ho toccati. Il 500 è in lista come voce 25 di `docs/domande-aperte.md`.
- **Ipotesi confermate:** gli errori dello standalone in `<p>` dentro `#sale-form`, `section h2` come titolo della
  sezione, il filtro `/audit?action=sale.…` nelle due app (registro 2/1/2 per vista), la data di oggi di Roma nelle due
  app, il `select` con `required`; la D-143 non tocca nessun confronto.
- **Esito:** `esito-s150a.json` e `esito-s150b.json` in `to-be-deleted-after-use/slice-150/` (s150b: `verde_http` true,
  browser rosso solo per `provider-posta`). La copertura con `GESTRIP_BANCO_ESITO` **non** l'ho calcolata, perché l'esito
  non è verde (la regola la vuole con l'esito verde); `scripts/check` senza l'esito è verde (`check-3.log`, sotto
  «Esito»). `banco giu` di s150a e s150b senza avanzi (`docker ps -a` senza container `grgo-*`).
- **Copertura con l'esito s150b** (dopo il «pubblica» di Stefano): `scripts/check` verde, voci 353: chiuse 252, rosse 0,
  parziali 18, aperte 72, fuori v1 11.
