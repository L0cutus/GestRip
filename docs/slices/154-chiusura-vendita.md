# 154 — Chiusura e riapertura di una vendita emessa (reso, rimborso, annullamento; riapertura del titolare)

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 154; risposta **H** = D-139,
  «Confermare la chiusura?»; incongruenza 5). Lo standalone a `go-baseline`: `OnlineSales.return_sale/4`, `refund_sale/4`,
  `annul_sale/4`, `close_sale/6`, `reopen_sale/3`, `closed/1`, `require_reason/1`, `require_status/2`, `fetch_sale/2`,
  `@closed_statuses`; `Sale.close_changeset/2` e `validate_closed_on/1`; `Repo.prepare_query/3` (il filtro del cestino anche
  su `update_all`); `SalesLive` (eventi `close` e `reopen`, `closure_options/1`, `closed?/1`, `owner_denied/1`, `finish/2`,
  `select_sale/2` con `close_form` e `reopen_form`, i moduli `#close-form` e `#reopen-form`, il dettaglio
  `#sale-detail-closure`); i test di `online_sales_test.exs` («return, refund, and annulment require a date and reason and
  are terminal», «reopening a closed sale returns it to issued and leaves the closure in the audit», «reopening refuses a
  sale that is not closed and changes nothing», «a second reopening of the same sale finds nothing left to reopen»,
  «reopening without a reason writes neither the status nor an audit line», «reopening moves the sale it names and leaves
  every other closed sale closed», «a failed reopening audit rolls the status back») e di `sales_live_test.exs` («owner
  configures shop and creates, issues, revises and refunds a minimal sale», «the detail of a closed sale still prints what
  the source's detail prints», «only the owner reopens a closed sale and a forged event is refused», «staff is denied owner
  settings and crafted sensitive sale events»). Confronto **sul codice**, nessun eval nello standalone (niente banco).
- **Voci:** VEN-16 (chiusura), VEN-17 (riapertura). **Dipendenze nuove:** nessuna. **Migrazioni:** nessuna. **D:** D-139
  applicata; **D-151** (Stefano) e **D-152** (coordinatore) nuove, vedi «Decisioni applicate».
- **Modelli:** implementatore Opus.
- **Banco:** **fatto, verde al primo giro** (`s154a`, 04/12/2026); vedi «Banco (04/12/2026)» in fondo. Scenari HTTP nuovi `vendite-chiusura` e `vendite-chiusura-dipendente`, browser
  nuovo `vendite-chiudi` (sul Go con l'indirizzo pubblico, `SUL_GO_CON_INDIRIZZO`).

## Cosa fa

### 1. Il dominio: `internal/vendite/chiusura.go`

- **`Chiudi(ctx, id, stato, data, motivo, contesto)`** è `close_sale/6` (con `return_sale/4`, `refund_sale/4`,
  `annul_sale/4`): una transazione di scrittura (BEGIN IMMEDIATE) con, nell'ordine dello standalone,
  1. la vendita fuori dal cestino (`ErrVenditaNonTrovata`) ed **emessa** (`ErrNonEmessa`: bozza o già chiusa, prima del
     modulo);
  2. `close_changeset/2` (`cambioDiChiusura`): lo stato fra i chiusi (`validate_inclusion`); la data con il cast `:date` di
     Ecto (`leggiData`, anche con l'ora; vuota o di soli spazi è mancante); il motivo, vuoto o di soli spazi mancante,
     ripulito ai bordi, da 1 a 2000 **grafemi**; data e motivo obbligatori; la data **non prima della data di vendita**
     (`validate_closed_on`, l'uguale passa). Un rifiuto è `*ChiusuraRifiutata` con gli errori per campo (la pagina non li
     mostra, come lo standalone);
  3. l'UPDATE (`scriviChiusura`) con la **guardia** `stato = 'issued' AND cancellata_il IS NULL`, che deve prendere una riga
     (`ErrNonEmessa`), con `aggiornato_il`;
  4. la riga d'audit `sale.returned`, `sale.refunded` o `sale.annulled` con `{"document": "V-AAAA-NNNN"}` e, solo nel Go,
     `"closed_on"` e `"reason"` (data e motivo scritti sulla vendita: **D-151**).
- **`Riapri(ctx, id, motivo, contesto)`** è `reopen_sale/3`: prima il motivo (`require_reason/1`: un testo, ripulito, non
  vuoto; altrimenti `ErrMotivoRiapertura` senza toccare il database), poi **un solo UPDATE** con la guardia «stato fra i
  chiusi e fuori dal cestino» (`closed/1` con il filtro di `prepare_query/3`), senza letture prima: è l'unica autorità, e di
  due riaperture insieme ne riesce **una sola** (`ErrNonChiusa` per le altre). Stato `issued`, data e motivo della chiusura
  a NULL, `aggiornato_il`; poi `sale.reopened` con `{"reason": <motivo ripulito>}`. La riga della chiusura resta.
- **`StatiChiusi()`** è `@closed_statuses` (gli stati dello schema tolti bozza ed emessa): la chiusura porta solo lì, la
  riapertura riprende solo da lì.
- Un errore in qualunque passo (anche la riga d'audit) annulla tutto. Revisioni, foto, sigilli e revoche non si toccano
  (e i trigger della 0009 e della 0027 lo impedirebbero comunque).

### 2. La pagina: `internal/web/vendita_chiusura.go`, `vendita_scheda.go`, `pagine/vendite.html`

- Su un'**emessa**, per **tutto il personale**, il modulo `#close-form` «Chiudi vendita e disattiva garanzia»: «Operazione»
  (`closure_options/1`: il titolare «Reso», «Rimborso totale», «Annullamento»; il dipendente solo «Reso»), «Data» (oggi in
  negozio, obbligatoria), «Motivo» (obbligatorio), «Conferma chiusura» con la domanda **«Confermare la chiusura?»
  (D-139)**. Id e nomi dello standalone (`closure_operation`, `closure_closed_on`, `closure_reason`, `closure[…]`). Sta dopo
  le azioni della bozza e prima delle revisioni (in mezzo arriveranno cestino 158 e PDF 156/157, come nello standalone).
- Su una **chiusa**, **solo per il titolare**, `#reopen-form` «Riapri la vendita» con la nota «La chiusura resta nella storia
  della vendita: riaprire aggiunge una riga e non ne toglie nessuna.», «Motivo della riapertura» (non obbligatorio nel
  browser, come lo standalone) e «Riapri» con «Riportare la vendita a emessa?».
- **`POST /sales/{id}/chiudi`** (personale, con il guscio) è `close`: `closure[operation]` «return», «refund» o «annul»
  (altro, mancante o non un testo: «Operazione non consentita.»); rimborso e annullamento del dipendente: «Operazione
  riservata al titolare.» sulla scheda, senza toccare niente (`owner_denied/1`); la data anche nelle tre parti
  `closure[closed_on][year|month|day]` (cast `:date`); il motivo con «\r\n» → «\n» (069c). Riuscita: 302 alla scheda con i
  filtri e **«Vendita salvata.»** (`finish/2` con `{:ok, sale}`, il testo dello standalone). Rifiuto (dati, non più emessa,
  guasto con la riga nel registro dell'applicazione): la scheda ridisegnata (200) con «Chiusura non consentita: verifica
  data e motivo obbligatori.» e i **valori scritti** nel modulo (LiveView li lascia nei campi); vendita che non c'è, nel
  cestino o id illeggibile: il registro con lo stesso messaggio. Senza la mappa `closure`: la scheda senza messaggio.
- **`POST /sales/{id}/riapri`** (`azioneDelTitolareConGuscio`: il dipendente torna alla scheda con «Operazione riservata al
  titolare.») è `reopen`: riuscita 302 con **«Vendita riaperta.»**; motivo vuoto «Scrivi il motivo della riapertura.»; non
  chiusa o guasto «Riapertura non consentita.» (scheda ridisegnata con il motivo scritto; registro se la vendita non c'è
  più). Senza `reopen[reason]`: la scheda senza messaggio (`handle_event("reopen", _params)`).
- **Tabella dei permessi:** la riga «evento reopen» prende la rotta; «evento close» è una riga nuova di tutti; «evento close
  con rimborso o annullamento» resta senza rotta ed entra in **`azioniDelTitolareDentro`** (nuovo, in `ruoli_test.go`):
  l'elenco delle azioni del titolare che lo standalone decide con un campo dentro un evento di tutti (**D-152**).
  `TestUnaVoceUnPermesso` le ammette solo così (riga del titolare senza rotta e con il messaggio, rotta di tutti nominata e
  nella tabella come personale).

### 3. Il banco

- HTTP `vendite-chiusura` e `vendite-chiusura-dipendente` (sola lettura su `/sales/1`, la vendita sintetica emessa):
  titolo del modulo, operazioni (tre o solo «Reso»), valori delle opzioni, tipi, nomi e `required` dei campi, pulsante,
  niente riapertura. La domanda del pulsante è nel `confronta` ma non nelle attese: due deviazioni **D-139** in
  `bench/deviazioni.json` (passo 2). `TestScenariChiusuraVenditaAtteseCoerenti`.
- Browser `vendite-chiudi` (nuovo, in `SUL_GO_CON_INDIRIZZO`: emette, quindi sul Go gira sul Go con l'indirizzo pubblico):
  una vendita sua del **2023** per vista (il contatore del 2023 è solo suo: `V-2023-0001` desktop, `0002` telefono), emessa;
  il modulo della chiusura; una data **prima della vendita** rifiutata; il **rimborso** (messaggio, stato, riga della
  chiusura, moduli, riga del registro); la riapertura **senza motivo** e **con il motivo**; il **dipendente** (solo «Reso»,
  chiude con «Reso», niente riapertura); `sale.issued`, `sale.refunded`, `sale.returned`, `sale.reopened` +1. Le tre
  domande della chiusura (`prima`, `chiusa`, `dipendente`) sono sei deviazioni **D-139** (tolte dalle attese). Le vendite
  restano nelle due app, chiuse con «Reso» (si toglieranno con il cestino della 158).

## File toccati

- Nuovi: `internal/vendite/chiusura.go`, `internal/vendite/chiusura_test.go`, `internal/web/vendita_chiusura.go`,
  `internal/web/vendita_chiusura_test.go`, `bench/scenari/vendite-chiusura.json`,
  `bench/scenari/vendite-chiusura-dipendente.json`, `bench/browser/vendite-chiudi.json`, questa ricevuta.
- Cambiati: `internal/web/vendite.go` (interfaccia con `Chiudi` e `Riapri`, le due rotte, i campi della pagina),
  `internal/web/vendita_scheda.go` (`disegnaSchedaVendita` con `ritocca`, i due moduli), `internal/web/vendita_bozza.go`
  (`dataInPezzi` con il nome della mappa), `internal/web/pagine/vendite.html`, `internal/web/statici/app.css`
  (`.vendita-chiusura`), `internal/web/vendite_test.go` (i finti), `internal/web/ruoli_test.go` (tre righe e
  `azioniDelTitolareDentro`), `internal/web/guscio_test.go` (due rotte con il guscio), `internal/web/a_capo_test.go` (due
  caselle), `internal/web/vendita_scheda_test.go` (il titolare ha la riapertura sulla chiusa), `bench/deviazioni.json`
  (otto righe D-139), `tools/banco/browser/banco.mjs` (`venditeChiusura`, `SUL_GO_CON_INDIRIZZO`),
  `tools/banco/browser_test.go`, `tools/banco/dati_test.go`, `docs/SVILUPPO.md` («Vendite: la chiusura e la riapertura»),
  `docs/manuale/da-scrivere.md`.

## Prove

`CGO_ENABLED=0 -tags nodynamic`; le concorrenti anche con `-race`. Dati tutti inventati.

- `internal/vendite/chiusura_test.go`:
  - `TestChiudiVendita` (le tre operazioni: la vendita **colonna per colonna** come prima tranne stato, data, motivo
    ripulito e `aggiornato_il`; data con l'ora tolta; data uguale a quella di vendita; revisioni, foto, sigilli e contatori
    identici; audit; la scheda; una seconda chiusura di ogni tipo `ErrNonEmessa` senza cambi);
  - `TestChiudiRifiuti` (assente, id 0, cestino, bozza, chiusa, chiusa con dati non validi; stato emessa, bozza o ignoto;
    data mancante, vuota, di spazi, storta, con uno spazio davanti, prima della vendita, anno zero, negativa; motivo
    mancante, vuoto, di spazi Unicode, 2001 grafemi; tutti insieme; ogni volta niente cambia; 2000 grafemi da 4000
    caratteri passano);
  - `TestScriviChiusuraGuardia` (chiusa, nel cestino, bozza o cancellata dentro la transazione: `ErrNonEmessa`; un'altra
    vendita non si tocca);
  - `TestChiusuraFallitaNonLasciaNiente` e `TestRiaperturaFallitaNonLasciaNiente` (guasto dell'UPDATE e della riga d'audit);
  - `TestRiapriVendita` (i tre stati: colonna per colonna, revisioni identiche, `sale.reopened` con il motivo ripulito, la
    riga della chiusura resta, poi si richiude);
  - `TestRiapriRifiuti` (motivo mancante, vuoto o di spazi prima di guardare la vendita; emessa, bozza, assente, 0, nel
    cestino; una seconda riapertura; le altre vendite chiuse restano chiuse);
  - `TestRiapertureConcorrenti` (otto riaperture insieme: **una** riuscita, sette `ErrNonChiusa`, una riga d'audit; poi
    otto chiusure insieme di tipi diversi: una riuscita);
  - `TestStatiChiusi`.
- `internal/web/vendita_chiusura_test.go`: `TestChiusuraERiaperturaModuli` (i due moduli **byte per byte**, per titolare e
  dipendente, emessa, chiusa e bozza, l'ordine nella pagina), `TestChiudiVenditaDallaScheda` (le tre operazioni: 302,
  messaggio, riga della chiusura con «\n», moduli, audit), `TestChiusuraDelDipendente` (rimborso e annullamento forgiati,
  operazione ignota, mancante o lista, reso con la data in tre parti), `TestChiudiRifiuti`, `TestRiapriVenditaDallaScheda`,
  `TestChiusuraERiaperturaGuasti`.
- Adattate: `TestSchedaVenditaCompleta`, `TestRotteConGuscio`, `TestCaselleDiPiuRigheNormalizzate`,
  `TestOgniRottaHaIlSuoPermesso`, `TestUnaVoceUnPermesso`; `tools/banco`: `TestScenariBrowserDelRepo`,
  `TestScenariSulGoConIndirizzo`, `TestScenarioUtentiSuiDueDati`, nuovo `TestScenariChiusuraVenditaAtteseCoerenti`.
- `tools/banco`: anche `TestOgniScenarioBrowserHaLaSuaFunzione` (nuovo: ogni scenario di `bench/browser` ha la sua funzione
  in `SCENARI` di `banco.mjs`; senza, la riga mancante cadeva solo al banco: era la mutazione B02 viva al primo giro).
- `-race`: `CGO_ENABLED=1 go test -race -count=3 -tags nodynamic -run 'Concorrent|Chiud|Riapr' ./internal/vendite` verde.

## Mutazioni

A mano con `to-be-deleted-after-use/slice-154/muta.py` (testo cambiato, test mirati: `./internal/vendite` per il dominio,
`./internal/web` per la pagina, la tabella dei permessi e il modello, `./tools/banco` per il banco; file rimessi e impronte
SHA-256 confrontate alla fine: uguali). Log `muta-1.log` e `muta-2.log`. **69 valide: 69 uccise, 0 equivalenti, 0 vive.**

- **Chiusura** (D01–D22): stato non guardato prima del modulo, stato chiuso non controllato, data vuota accettata, data
  illeggibile accettata, «prima della vendita» con `<=` o tolto, motivo oltre 2000 con `>=` o contato in byte, motivo non
  ripulito, motivo vuoto accettato, guardie dell'UPDATE su stato e cestino, righe prese `> 1`, azione e documento
  dell'audit, Rollback al posto del Commit, stato, data e motivo scritti sbagliati, un errore solo ignorato, `StatiChiusi`
  con l'emessa, l'azione d'audit del rimborso.
- **Riapertura** (R01–R09): motivo non guardato, guardia con l'emessa fra gli stati, guardia del cestino tolta, righe prese
  `> 1`, azione e motivo dell'audit, data della chiusura non tolta, Rollback, ora fissa.
- **Pagina** (W01–W36): il dipendente con rimborso e annullamento, la regola rovesciata, le operazioni del dipendente, la
  scelta dell'operazione, i messaggi di riuscita e di rifiuto scambiati, le destinazioni, «\r\n» non normalizzato, la data in
  tre parti, i valori scritti persi (motivo, data, operazione), la riapertura per il dipendente, la chiusura su una chiusa,
  la data di oggi, il modulo senza motivo, le righe nel registro dell'applicazione, i messaggi degli id illeggibili, il
  modulo senza `closure`, le rotte con il permesso sbagliato, i moduli tolti dalla scheda, le domande e `required` nel
  modello, `selected` tolto, il rifiuto senza messaggio.
- **Banco** (B01, B02): lo scenario tolto da `SUL_GO_CON_INDIRIZZO` o dalla mappa `SCENARI`.
- **Primo giro:** 8 scritte male (non compilavano: D01, D04, D08, D09, D18, D19, W14, W15), riscritte e uccise; 1 viva (B02),
  chiusa con `TestOgniScenarioBrowserHaLaSuaFunzione`. Dopo il primo giro anche il caso «chiusa con dati non validi» in
  `TestChiudiRifiuti` (lo stato si guarda prima del modulo), che uccide D01.

## Esito

- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` (`check-1.log`, prima delle mutazioni): **verde**; voci 353: chiuse 63,
  rosse 0, parziali 217, aperte 62, fuori v1 11 (VEN-16 e VEN-17 da aperte a parziali; si chiudono dopo il banco); segreti e
  dati veri OK; senza `GESTRIP_BANCO_ESITO`.
- Sull'albero finale (`check-2.log`, dopo le mutazioni e la prova nuova): **verde**, stessi numeri.

## Scelte

1. **Due rotte, `/chiudi` e `/riapri`**, come i due eventi `close` e `reopen`. `/chiudi` è di tutto il personale perché il
   reso è del dipendente; il permesso di rimborso e annullamento lo decide il gestore sul campo `closure[operation]`, come
   `SalesLive` (prima l'operazione, poi il ruolo, poi il dominio).
2. **I valori scritti restano nel modulo** dopo un rifiuto (la scheda ridisegnata, 200), come la 153: in LiveView il flash
   non tocca i campi.
3. **`scriviChiusura` estratta** dall'UPDATE della chiusura, per provare la guardia da sola (come `proietta` della 153): nel
   flusso normale la lettura nella stessa transazione la rende ridondante, ma resta la regola del piano (guardia sullo stato
   e sul cestino nell'UPDATE).
4. **La riapertura non legge prima di scrivere** (come `reopen_sale/3`): l'UPDATE con la guardia decide da solo; con BEGIN
   IMMEDIATE e una sola connessione le riaperture si mettono comunque in fila.

## Differenze dallo standalone

- **D-139:** «Confermare la chiusura?» invece di «Confermare la chiusura definitiva?».
- **Senza LiveView** riuscita con 302 e GET; i rifiuti ridisegnano la scheda (200) con i valori scritti.
- **Vendita che non c'è più o nel cestino:** il Go porta al registro con il messaggio della chiusura o della riapertura; lo
  standalone lo mostra sulla pagina vecchia ancora aperta (la vendita non c'è più, quindi la scheda non si può ridisegnare).
- **Modulo forgiato senza `closure`:** il Go torna alla scheda senza messaggio; nello standalone l'evento non trova la sua
  clausola e la pagina si ricollega.
- **Riapertura forgiata dal dipendente senza `reopen[reason]`:** il Go dice «Operazione riservata al titolare.» (il ruolo si
  guarda prima, `azioneDelTitolareConGuscio`); lo standalone ignora l'evento (la clausola di ripiego non guarda il ruolo).
  Niente cambia in nessuno dei due.

## Decisioni applicate (04/12/2026)

Arrivate tramite il coordinatore dopo la revisione indipendente; le righe D le scrive il coordinatore nell'inventario.

- **D-151** (Stefano, domanda della revisione): la riga d'audit della chiusura porta anche la data e il motivo
  (`{"closed_on", "document", "reason"}`), così restano dopo una riapertura, che li toglie dalla vendita. Nessun cambio di
  schema. Lo standalone scrive solo `{"document"}`. Prove: `TestChiudiVendita` (le tre chiusure), `TestRiapriVendita`
  (chiudi, riapri: la riga della chiusura ha ancora data e motivo), `TestChiudiVenditaDallaScheda`. Il banco non legge i dati
  dell'audit (conta solo le righe con `contaRegistro`): nessuna deviazione.
- **D-152** (coordinatore, domanda 1): l'eccezione `azioniDelTitolareDentro` in `TestUnaVoceUnPermesso` resta. Per la 160: la
  riga «close con rimborso o annullamento» resta senza rotta per costruzione e il controllo «nessuna riga senza rotta» la
  deve saltare.
- **Motivo della riapertura** senza limite di lunghezza, come lo standalone (domanda 2): resta com'è, nessuna D.
- **«Vendita salvata.»** dopo la chiusura (domanda 3): resta, nessuna D.

## Correzioni dopo la revisione (04/12/2026)

1. `docs/manuale/da-scrivere.md`: tolta la promessa della garanzia «disattivata» (la pagina pubblica arriva con la T4.13);
   detto invece che data e motivo restano nel registro attività.
2. Prova nuova `TestChiusuraERiaperturaCSRF`: `POST /sales/{id}/chiudi` e `/riapri` senza token o con un token sbagliato
   danno 403, per titolare e dipendente, e niente cambia; senza accesso nessuna riuscita.
3. La nota di `#reopen-form` ha la classe sua `vendita-chiusura-nota` (stile in `app.css`), non più quella delle foto.

## Ipotesi da confermare al banco

1. HTTP: sullo standalone `/sales/1` del titolare ha `#close-form` con `h3` «Chiudi vendita e disattiva garanzia», il
   `select#closure_operation` (`closure[operation]`) con «Reso Rimborso totale Annullamento» e i valori `return`, `refund`,
   `annul`; `closure_closed_on` `type="date"`, `required`; `closure_reason` `required`; il primo `button` «Conferma chiusura»
   con la domanda «Confermare la chiusura definitiva?» (D-139); niente `#reopen-form`. Il dipendente solo «Reso».
2. Browser: nello standalone `#closure_operation option` dà `return=Reso | refund=Rimborso totale | annul=Annullamento`
   (titolare) e `return=Reso` (dipendente); la data proposta ha la forma `AAAA-MM-GG` e il motivo è vuoto.
3. La data prima della vendita (2023-04-11 su una vendita del 2023-04-12) dà nello standalone il flash d'errore «Chiusura non
   consentita: verifica data e motivo obbligatori.» e la vendita resta «Emessa».
4. Dopo il rimborso: «Vendita salvata.», titolo «Rimborsata», `#sale-detail-closure` «2023-05-02: Rimborso banco 154»,
   `#close-form` 0, `#reopen-form` 1, `#sale-form` 0; la riga del registro «V-2023-0001 · 2023-04-12 · Rimborsata Anello banco
   154 desktop 👤 Acquirente Banco 154 desktop · 🏷 Sito» (senza prezzo).
5. Nello standalone il primo `p` di `#reopen-form` è la nota; la riapertura senza motivo (la casella non è `required`) si
   invia e dà «Scrivi il motivo della riapertura.» con la vendita ancora «Rimborsata».
6. La riapertura con il motivo: «Vendita riaperta.», «Emessa», niente riga della chiusura, `#close-form` 1, `#reopen-form` 0;
   la domanda «Riportare la vendita a emessa?» uguale nelle due app.
7. Il dipendente: chiude con «Reso» → «Vendita salvata.», «Reso», «2023-05-03: Reso banco 154», nessun modulo.
8. Il registro: `sale.issued`, `sale.refunded`, `sale.returned`, `sale.reopened` +1 ciascuna per vista nelle due app;
   `V-2023-0001` e `V-2023-0002` (nessun altro scenario emette nel 2023).
9. Le altre pagine delle vendite non cambiano attese: il modulo della chiusura su `/sales/1` non tocca i campi già confrontati
   (`vendite-scheda`, `vendite-correzione`, `vendite-foto*`).

## Mutazioni dopo la revisione

Giro completo sul codice di adesso (`muta-3.log`, impronte uguali), con le quattro nuove della D-151 (D23–D26: data o motivo
tolti dall'audit, motivo non ripulito, data com'è arrivata) e W37 (la classe della nota): **74 valide, 74 uccise, 0
equivalenti, 0 vive.** `scripts/check` di nuovo verde (`check-3.log`).

## Banco (04/12/2026)

Con il «memoria libera» del coordinatore (29 GB disponibili), dopo le correzioni della revisione. Binari statici in
`to-be-deleted-after-use/slice-154/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati `sintetici-import`; guardia della
memoria ogni 5 s (`guardia.sh`, sotto 10 GB ferma tutto), mai scattata: minimo disponibile **~26,8 GiB** (28 095 916 kB).

- **s154a** (giro completo): HTTP 107 scenari, 1483 passi, **0 inattese, 0 errori**; browser 47 scenari, 94 viste, **0
  inattese, 0 da decidere, 0 errori** (65 differenze attese: fra queste le sei D-139 di `vendite-chiudi`; nell'HTTP le due
  D-139 di `vendite-chiusura` e `-dipendente`). Nel log dello standalone nessun «Database busy» né «database is locked»: la
  nota 8 non è tornata, nessun s154b.
- **Ipotesi:** tutte confermate dal giro verde (gli scenari ne confrontano i valori nelle due app con le attese scritte).
- **Copertura con l'esito** (`GESTRIP_BANCO_ESITO`, prima di `banco giu`, `check-4.log`): voci 353, chiuse **264**, rosse 0,
  parziali 16, aperte 62, fuori v1 11; segreti e dati veri OK.
- `banco giu`: «AVANZI: nessuno»; nessun container `grgo-*`, guardia fermata. Esito in
  `to-be-deleted-after-use/slice-154/esito-s154a.json` (osservazioni in `browser-s154a.json`).

## Per il manuale

Sezione «Vendite: la chiusura e la riapertura (slice 154)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della 160).

## LSP

Non usato: fanno fede `go vet`, `staticcheck` e `scripts/check`.
