# 152 — Emissione di una vendita: numero V-AAAA-NNNN, revisione 1 sigillata e link mostrato una volta

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 152; scelte tecniche 1, 2 e 3;
  rischi «Numerazione», «Il token della garanzia», «Banco»). Lo standalone a `go-baseline`: `OnlineSales.issue_sale/2,3`,
  `fetch_sale/2`, `require_status/2`, `fetch_profile/1`, `next_document_number/2`, `revision_attrs/8`, `copy_draft_photos/4`,
  `add_months/2`, `generate_token/0`, `hash_token/1`, `document_code/1`; `Sale.issue_changeset/2`;
  `SaleRevision.create_changeset/2` e `snapshot_fields/0`; `SaleRevisionSeal.changeset/2`; il trigger
  `sale_revisions_validate_chain` nella forma finale (migrazione `20260918150000`, `sale_revision_chain(true)`, con
  `price_text`); `SalesLive` (evento `issue`, `finish/2`, `select_sale/2` che azzera `public_token`, il riquadro
  `#issued-public-link`, il pulsante `#issue-sale`); i test `online_sales_test.exs` («issuance allocates document identity
  and freezes…», «annual numbering advances without reusing failed audit allocations», «issuance snapshots
  content-addressed photos and seals the revision», «concurrent issuance allocates distinct annual document numbers»).
  Inventario VEN-11, VEN-12, VEN-13. Il confronto è **sul codice** (Ecto, changeset, query del numero): nessun eval nel
  container dello standalone (niente banco).
- **Voci:** VEN-11 (emissione), VEN-12 (numerazione annuale), VEN-13 (link mostrato una volta). **Dipendenze nuove:**
  nessuna. **Migrazioni:** nessuna (vedi «Scelte», 1).
- **Modelli:** implementatore Opus.
- **Banco:** **fatto, rosso solo per la nota 8 dello standalone** (fuori dalla 152); vedi «Banco (04/12/2026)» in fondo: scenari HTTP nuovi `vendite-emissione` e `vendite-emissione-dipendente`,
  scenario browser nuovo `vendite-emetti`.

## Cosa fa

### 1. Il dominio: `internal/vendite/emissione.go`

`Emetti(ctx, id, contesto)` è `issue_sale/3`. Il token si genera prima (32 byte di `crypto/rand` in base64url senza
riempimento: **43 caratteri**), poi **una transazione di scrittura** (BEGIN IMMEDIATE sull'unica connessione di
scrittura: due emissioni non si sovrappongono mai):

1. la vendita **fuori dal cestino** (`ErrVenditaNonTrovata`) e **in bozza** (`ErrNonInBozza`), letta con
   `leggiPerScrivere` della 150 (gli stessi campi, compreso `prezzo_testo`);
2. il **profilo del negozio** (`ErrSenzaProfilo` senza la riga) e i controlli di `SaleRevision.create_changeset/2` che lo
   schema non fa già (`ErrRevisioneNonValida`: articolo oltre 2000 grafemi, acquirente o nome del negozio oltre 255,
   condizioni di garanzia vuote; possibili solo con dati importati o scritti fuori dalla pagina). Questi rifiuti vengono
   **prima** del contatore, come lo standalone (`:profile` prima di `:document_number`);
3. il **numero**: `INSERT INTO sequenze_documenti_cortesia (anno, ultimo_numero) VALUES (?, 1) ON CONFLICT (anno) DO UPDATE
   SET ultimo_numero = ultimo_numero + 1 RETURNING ultimo_numero`, la stessa query di `next_document_number/2`, per l'anno
   della **data di vendita** (`sale_on.year`), mai quello di oggi;
4. la vendita diventa `issued` con anno, numero, `emessa_il` e `aggiornato_il` all'ora del negozio (UTC): `UPDATE … WHERE
   id = ? AND stato = 'draft' AND cancellata_il IS NULL`, e la riga presa deve essere una;
5. la **revisione 1** (`revision_attrs/8`): i campi della vendita della stessa transazione (`snapshot_fields/0`: data,
   canale, articolo, matricola, centesimi **e testo importato del prezzo**, mesi, acquirente con indirizzo, CAP, città,
   provincia, email, telefono, identificativo fiscale; **non** le note interne), inizio garanzia = data di vendita, fine =
   `AggiungiMesi(data, mesi)` (`add_months/2`: il giorno che non c'è nel mese d'arrivo diventa l'ultimo), il venditore dal
   profilo com'è adesso (nome, ragione sociale, indirizzo, CAP, città, provincia, email, email vendite, telefono, partita
   IVA, condizioni di garanzia; NULL resta NULL e vuoto resta vuoto), `hash_token_pubblico` = `ImprontaToken(token)` (SHA-256
   **del testo** del token, come `hash_token/1`), scadenza del link = fine garanzia + 24 mesi alle `23:59:59.999999Z`
   (`DateTime.new!(…, ~T[23:59:59.999999])` in UTC), nessuna precedente;
6. il **controllo della catena** (`controllaCatena`, scelta tecnica 2): vedi «Scelte», 1;
7. le **foto della bozza copiate** nella revisione (`copy_draft_photos/4`: stesse posizioni, chiavi, nomi, tipi, byte e
   impronte, `creato_il` di adesso; le righe della bozza restano, come nello standalone);
8. il **sigillo** (`sigilli_revisioni_vendite` con l'ora: dopo, il trigger della 0009 non lascia entrare altre foto);
9. `sale.issued` con `{"document": "V-AAAA-NNNN", "revision": 1}`, attore del contesto.

Un errore in **qualunque** passo annulla tutto: la vendita resta bozza, nessuna revisione, foto di revisione, sigillo o
riga d'audit, e **il contatore torna com'era** (il numero non si consuma). Il risultato `Emissione{Codice, Revisione,
Token}` ha `String` e `GoString` che non stampano il token.

### 2. La pagina: `internal/web/vendita_emissione.go`, `vendita_scheda.go`, `pagine/vendite.html`

- Sulla scheda di una **bozza**, per **titolare e dipendente**, «Emetti dati salvati» (`#issue-sale`, conferma «Emettere i
  dati salvati? Non saranno modificabili.» con `data-confirm` di `app.js`) in un modulo suo, **prima** di «Elimina bozza» del
  titolare, nello stesso riquadro `.vendita-azioni` (l'ordine dello standalone). Emette i dati **salvati**: il pulsante non
  porta i campi del modulo della bozza, come `phx-click="issue"`. Non c'è sulla vendita nuova, sul registro, su una vendita
  emessa o chiusa.
- **`POST /sales/{id}/emetti`** (`f.rotta`, personale; nella tabella dei permessi come «evento issue (SalesLive)», VEN-11):
  - riuscita: 302 alla scheda con i filtri del registro e `esito=<22 caratteri casuali>`; il link e il messaggio stanno in
    un **deposito in memoria a parte** (`linkVendite`, un `depositoEsiti` nuovo: un identificativo delle vendite non vale
    mai sulla home o su una busta con lo stesso id), legati a utente, accesso (nonce della sessione) e vendita, per 5 minuti
    (`durataEsito`). La **prima GET** della scheda li prende e li toglie (scelta tecnica 1): «Documento emesso. Conserva
    subito il link pubblico.» nel riquadro verde e, subito sotto il titolo «Emessa», `<p id="issued-public-link">Link mostrato
    una volta: <a href="…">…</a></p>` con `<indirizzo_pubblico>/w/<token>` (scelta tecnica 3), con `Cache-Control: no-store`.
    Ricaricare, tornare indietro o aprire un'altra vendita non lo mostra più; una HEAD, un'altra sessione (anche dello
    stesso utente) o un'altra vendita non lo consumano;
  - **senza `indirizzo_pubblico` (D-145)**: l'emissione **si rifiuta prima di toccare qualunque cosa**, dopo l'id, come
    «Genera nuovo link» delle buste (D-46): la scheda con «Documento non emesso: manca «indirizzo_pubblico =
    https://host[:porta]» in <file>, poi riavvia gestrip serve con «…».» nel riquadro rosso. Il testo segue lo schema della
    D-46 («Nuovo link … non generato: » + `comeConfigurare` + «.»; il lotto ha «Lotto non inviato: …»): nessuna parola nuova
    oltre a «Documento non emesso». Nessun numero consumato, nessuna revisione, la bozza intatta;
  - il link si prende dal deposito **solo dopo** che il registro della pagina è letto (correzione della revisione): un
    guasto in mezzo dà la pagina d'errore e la scheda ricaricata mostra ancora link e messaggio, una volta;
  - senza profilo: la scheda con «Configura prima il profilo negozio.» nel riquadro rosso; una vendita che non c'è, nel
    cestino o un id illeggibile: il registro con i filtri e «Operazione non consentita.» (come la 150); una vendita non più
    in bozza (anche la seconda di due emissioni insieme) o un guasto (catena, dati della revisione, database): la scheda con
    «Operazione non consentita.» (`finish/2`). Nel registro dell'applicazione solo i guasti («vendita non emessa» con la
    causa), mai il token: nel database c'è solo l'impronta, e gli errori vengono dal database.
- Il token **non va mai** nel database (solo l'impronta), nel registro dell'applicazione, nell'audit, nell'indirizzo (né nel
  302 né nell'`esito`), nei cookie o nella risposta ricaricata: lo provano `TestEmettiBozza` (ogni colonna di ogni tabella)
  e `TestEmettiVendita` (audit, registro, `Location`, cookie, ricarica).

## File toccati

- Nuovi: `internal/vendite/emissione.go`, `internal/vendite/emissione_test.go`, `internal/web/vendita_emissione.go`,
  `internal/web/vendita_emissione_test.go`, `bench/scenari/vendite-emissione.json`,
  `bench/scenari/vendite-emissione-dipendente.json`, `bench/browser/vendite-emetti.json`, questa ricevuta.
- Cambiati: `internal/web/vendite.go` (interfaccia `Vendite` con `Emetti`, la rotta, `datiVendite.Emetti` e `LinkEmesso`),
  `internal/web/vendita_scheda.go` (`disegnaSchedaVendita` con il messaggio e il riquadro; «Emetti dati salvati» sulla
  bozza), `internal/web/salute.go` (il deposito `linkVendite`), `internal/web/pagine/vendite.html` (riquadro del link,
  pulsante), `internal/web/statici/app.css` (`.vendita-link`), `internal/importer/mappa.go` (la nota di
  `sale_revisions_validate_chain` in `Trigger`), `internal/web/vendite_test.go` (i finti con `Emetti`),
  `internal/web/vendita_bozza_test.go` e `vendita_scheda_test.go` (il riquadro delle azioni della bozza),
  `internal/web/ruoli_test.go` (una riga), `tools/banco/browser/banco.mjs` (`venditeEmissione`),
  `tools/banco/browser_test.go` (voci, attese, vuoto di `vendite-emetti`), `tools/banco/dati_test.go` (`atteso_dati`
  ammessi, `TestScenariEmissioneVenditaAtteseCoerenti`), `docs/SVILUPPO.md` (sezione «Vendite: l'emissione»),
  `docs/manuale/da-scrivere.md` (sezione della 152).

## Prove

`CGO_ENABLED=0 -tags nodynamic`; la prova concorrente anche con `CGO_ENABLED=1 go test -race -count=3` (verde). Tutti i
dati sono inventati.

- `internal/vendite/emissione_test.go`:
  - `TestEmettiBozza` (bozza del 29/02/2024, 12 mesi, prezzo, due foto, profilo: «issued» 2024/1 con l'ora; **tutte** le
    colonne della revisione confrontate una per una, anche il numero delle colonne, così una colonna nuova va guardata;
    fine 28/02/2025, link fino al 28/02/2027 23:59:59.999999Z, impronta = SHA-256 del testo; foto copiate identiche e
    rimaste nella bozza; sigillo; una foto in più rifiutata dal trigger; audit; contatore; **il token in nessuna colonna di
    nessuna tabella**; seconda emissione con un altro token e il numero 2);
  - `TestEmettiCopiaComEra` (prezzo come testo importato e centesimi, fine mese, zero mesi, profilo con NULL e vuoti);
  - `TestNumerazioneAnnuale` (audit rotto: niente scritto e nessun contatore; poi 2026/1, 2026/2, 2027/1; una vendita del
    2025 emessa «nel 2026» prende 2025/1; il contatore importato continua, 2023/42; oltre 9999 `V-2022-10000`; un contatore
    rimesso indietro a mano non fa riusare un numero: l'indice unico rifiuta e niente cambia);
  - `TestEmissioneFallitaNonConsumaIlNumero` (sette guasti, uno per passo: vendita, revisione, catena, foto, sigillo, audit,
    contatore: niente resta e il contatore è com'era; tolto il guasto, la stessa bozza prende il numero che toccava);
  - `TestEmettiRifiuti` (assente, id 0, cestino, emessa, chiusa (anche senza profilo: lo stato viene prima), senza profilo, articolo e acquirente troppo lunghi,
    condizioni vuote, nome del negozio lungo; e i limiti esatti che passano);
  - `TestEmissioniConcorrenti` (otto goroutine che partono insieme: numeri da 1 a 8, uno ciascuna; due emissioni insieme
    della stessa bozza: una riesce, l'altra `ErrNonInBozza`, il contatore conta una volta);
  - `TestEmettiGuardiaDellUpdate` (la vendita emessa con un altro numero o messa nel cestino da un trigger dentro la
    transazione, fra la lettura e l'UPDATE: `ErrNonInBozza`, niente resta, nemmeno il numero);
  - `TestControllaCatena` (la revisione 1 passa; ognuno dei 18 campi della vendita e degli 11 del profilo cambiato da solo,
    anche valore↔NULL e NULL↔vuoto, la fa rifiutare, come la vendita chiusa, nel cestino, il profilo assente; note interne,
    sottotitolo e codice fiscale non contano; le revisioni scritte a mano: la 2 dopo la 1 sigillata e la 3 dopo la 2
    sigillata passano; la 1 con una precedente, la 2 senza, la 3 dopo la 1, la precedente di un'altra vendita, la
    precedente senza sigillo, l'inizio garanzia diverso dalla data, il numero di revisione zero: rifiutate);
  - `TestAggiungiMesi` (16 casi: anni bisestili, secoli, fine mese, fino al 9999; 5 errori);
  - `TestEmissioneNonStampaIlToken` (`%v`, `%+v`, `%#v`, `%s`, errori impacchettati; impronta nota di «abc»).
- `internal/web/vendita_emissione_test.go`:
  - `TestEmettiPulsante` (il modulo del pulsante **byte per byte** con i filtri, per titolare e dipendente; assente su
    emessa, chiusa, vendita nuova e registro);
  - `TestEmettiVendita` (titolare e dipendente: 302 con `esito` di 22 caratteri, messaggio, codice, «Emessa», revisione 1,
    niente modulo, foto o pulsanti, `no-store`, il riquadro fra il titolo e il dettaglio con `href` uguale al testo, token
    di 43 caratteri la cui impronta è nel database, audit con l'attore; il token fuori da audit, registro, `Location` e
    cookie; ricaricata niente link né messaggio);
  - `TestEmettiLinkSoloPerChiEmette` (altro utente, stesso utente in un altro accesso, un'altra vendita con lo stesso
    `esito`, una HEAD: non vedono e non consumano; poi chi ha emesso lo vede; scaduto dopo 5 minuti non si vede);
  - `TestEmettiSenzaIndirizzoPubblico` (il riquadro con cosa configurare, niente `/w/`);
  - `TestEmettiRifiuti` (senza profilo, emessa, cestino, 999, 0, «abc», -1, senza token 403, senza accesso; niente
    scritto, niente errori nel registro dell'applicazione);
  - `TestEmettiGuasti` (database, catena, dati della revisione: la scheda e la riga nel registro; senza le vendite il 500).
- Adattate: `TestCreaVendita` (il riquadro delle azioni con i due moduli), `TestSchedaVenditaRigheFacoltative` (la
  chiusura del riquadro), `TestOgniRottaHaIlSuoPermesso` (una riga).
- `tools/banco`: `TestScenariBrowserDelRepo` con `vendite-emetti`; `TestScenariEmissioneVenditaAtteseCoerenti` (nuovo).

## Mutazioni

A mano con `to-be-deleted-after-use/slice-152/muta.py` (testo cambiato, test mirati: `./internal/vendite` per il dominio,
`./internal/web -run 'Emett|OgniRotta|CreaVendita|SchedaVendita|FotoVendita|IntestazioniDiSicurezza'` per la pagina e il
modello; file rimessi e impronte SHA-256 confrontate alla fine: uguali). Log `muta-1.log` e `muta-2.log`.
**110 valide: 108 uccise, 2 equivalenti, 0 vive.**

- **Numerazione e transazione** (E01–E44): anno di oggi invece di quello della data (E01), `+ 2` e `+ 0` nel contatore
  (E02, E03), primo numero 2 (E04), UPDATE senza «bozza» (E05), senza il controllo della riga presa (E06), senza «fuori dal
  cestino» (E41), stato controllato male (E24), profilo mancante preso per vuoto (E25), commit tolto (E23), catena non
  guardata (E16), foto copiate solo in parte (E17) o con l'ora e l'id sbagliati (E18), sigillo tolto (E19), audit con
  revisione, documento o azione sbagliati (E20–E22), le ore di vendita, revisione e sigillo (E39, E40, E42, E43),
  l'anno letto male (E44).
- **Revisione e token:** revisione 2 (E07), inizio e fine garanzia scambiati (E08, E09), conservazione 12 mesi (E10), ora di
  scadenza (E11), **token in chiaro nel database** (E12), impronta di un altro testo (E13), 31 byte (E14), base64 con il
  riempimento (E15), campi del venditore e dell'acquirente scambiati o persi (E30–E33), i limiti di `create_changeset`
  (E26–E29), `add_months` (E34–E37).
- **Catena:** ognuna delle 33 condizioni `AND …` di `queryCatena` tolta da sola (C01–C33), la regola della revisione 1
  (C90), il sigillo della precedente (C91), il numero della precedente (C92), il risultato rovesciato (C95), il profilo in
  OR (C96). **Equivalenti:** C93 (`> 1` → `>= 0`: per la revisione 0 o 1 la precedente dovrebbe avere il numero 0 o meno,
  che il CHECK non ammette) e C94 (tolto `revisione_precedente_id IS NOT NULL`: con NULL l'EXISTS su `precedente.id = NULL`
  è già falso).
- **Pagina e modello** (W01–W22, T01–T04): i messaggi, `/w/` diventato `/r/`, l'indirizzo senza `indirizzo_pubblico`, le
  destinazioni dei rifiuti, la riga nel registro, HEAD che consuma, `no-store`, un'altra vendita che prende il link, il
  testo di cosa configurare, l'`esito` tolto dall'indirizzo, il messaggio vuoto, il pulsante solo del titolare, il riquadro
  non passato, il messaggio non mostrato, i filtri persi, la conferma tolta, l'`href` vuoto, il riquadro delle azioni
  legato a «Elimina bozza», il testo del riquadro senza indirizzo.
- **Primo giro:** 9 vive. Chiuse con test nuovi o più stretti: E05, E06, E41 (`TestEmettiGuardiaDellUpdate`: la vendita
  cambiata da un trigger dentro la transazione), E24 (`TestEmettiRifiuti`: emessa e chiusa senza profilo danno
  `ErrNonInBozza`), E18 (`TestEmettiBozza`: le foto della bozza con un'ora diversa). E44 ed E45 (controlli di lunghezza e
  segno dell'anno, equivalenti per lo schema) sono sparite rifacendo `annoDellaData` con `time.Parse`; la nuova E44 è
  uccisa. Due mutazioni scritte male (E20 con il testo due volte, W14 che non compilava) riscritte e uccise.
- `-race`: `CGO_ENABLED=1 go test -race -count=3 ./internal/vendite -run 'Emission|Emett|Numerazione'` verde.

## Esito

- Primo giro di `scripts/check` (`check-1.log`) **rosso solo sulla copertura**: lo scenario browser si chiamava come quello
  HTTP (`vendite-emissione`), rinominato `vendite-emetti` (come `vendite-foto-bozza` nella 151). Al primo giro di
  `internal/web` cadevano, come atteso, la tabella dei permessi (una rotta nuova) e le due prove della bozza che guardano il
  riquadro delle azioni.
- Dopo le decisioni e le correzioni, `scripts/check` di nuovo **verde** (`check-3.log`), stessi numeri.
- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` sull'albero del primo resoconto (`check-2.log`): **verde**. Voci 353: chiuse 63,
  rosse 0, parziali 214, aperte 65, fuori v1 11 (VEN-11, VEN-12, VEN-13 da aperte a parziali: chiuse dopo il banco); segreti
  e dati veri OK; senza `GESTRIP_BANCO_ESITO`.

## Scelte

1. **La catena nel codice, nessun trigger nel database** (scelta tecnica 2, «da verificare nella 152»: verificato). Il
   trigger dello standalone (`sale_revisions_validate_chain`, forma finale con `price_text`) è diventato la query
   `queryCatena`, che gira **sulla riga già scritta** nella stessa transazione (più forte di un controllo sui valori
   calcolati: guarda quello che c'è davvero nel database) e che la 153 riuserà. La parte «che non dipende dal profilo»
   **non** va nel database, perché l'import non la rispetta: `importer` copia tabella per tabella nell'ordine della `Mappa`
   (revisioni, poi foto delle revisioni, poi sigilli), quindi la revisione 2 di una vendita corretta arriva quando la 1 non
   ha ancora il sigillo; e le revisioni storiche sono di vendite poi chiuse (`stato` non più `issued`) o corrette (campi
   diversi dalla vendita). Anche la sola parte «numero, precedente della stessa vendita, inizio = data, anno e numero della
   vendita» passerebbe l'import, ma farebbe cadere le prove esistenti che scrivono revisioni a mano (149, 151, 144, media)
   senza proteggere niente in più: l'unico codice che scrive revisioni è questo (e la 153 con la stessa funzione). È la
   **D-146**. Nota aggiornata in `importer.Trigger`.
2. **Il contatore dentro la transazione**, come `Multi.run(:document_number, …)`: un errore dopo lo annulla con il resto.
   Due emissioni insieme le serializza SQLite (BEGIN IMMEDIATE, una connessione di scrittura); la seconda dell'**stessa**
   bozza trova la vendita già emessa e non tocca il contatore.
3. **L'ora è quella dell'orologio del negozio** (`clock.Orologio`, in UTC), non `DateTime.utc_now()`: come tutte le
   scritture del Go (150, 151), così le prove la fissano. `emessa_il`, `aggiornato_il`, `creato_il` della revisione e delle
   foto copiate e `sigillata_il` sono la stessa ora (lo standalone ne prende di poco diverse, Ecto e `now`).
4. **Le regole di `SaleRevision.create_changeset/2` portate solo dove lo schema non arriva** (lunghezze in grafemi,
   condizioni non vuote); il resto (canale, mesi 0–120, numeri positivi, date) sono CHECK della 0009.
5. **Un deposito a parte** per i link delle vendite (`linkVendite`), invece di riusare `esiti` delle buste: lì `prendi`
   della home guarda solo `Busta == 0` e `prendiPer` di una busta confronta un id che può coincidere con quello di una
   vendita.
6. **Il riquadro del link come nello standalone** (dopo il titolo, prima del dettaglio, filo dorato e indirizzo che va a
   capo), con `href` = l'indirizzo pubblico intero (lo standalone usa `~p"/w/…"` relativo, perché la sua pagina pubblica sta
   sulla stessa origine; nel Go la faccia interna non serve `/w/`).

## Differenze dallo standalone

- **Senza LiveView il link passa da un 302 e una GET** (scelta tecnica 1): stesso comportamento visibile (una volta,
  ricaricando sparisce), con 5 minuti al massimo fra l'emissione e la pagina.
- **Origine del link:** il Go stampa `indirizzo_pubblico`, lo standalone `Endpoint.url()` (scelta tecnica 3). Il banco
  confronta la forma.
- **Errori della revisione:** lo standalone mette il changeset della revisione al posto del modulo della bozza (`finish/2`
  con `%Ecto.Changeset{}`), che non c'è più dopo un'emissione fallita; il Go dice «Operazione non consentita.». Possibile
  solo con dati importati fuori dalle regole.
- **Un doppio invio senza JavaScript (D-147)**: il secondo POST trova la vendita già emessa («Operazione non
  consentita.») e il browser mostra quella risposta, quindi il link del primo resta nel deposito e non si vede. Con
  JavaScript `data-invio-unico` blocca il secondo invio; nello standalone `phx-click` fa lo stesso. Stefano ha deciso di
  lasciarlo così.
- **Senza indirizzo pubblico il Go non emette (D-145)**: lo standalone ha sempre l'host configurato.

## Decisioni applicate (04/12/2026)

Arrivate tramite il coordinatore; righe già nell'inventario (non scritte dall'implementatore). Le tre domande del primo
resoconto sono chiuse così.

- **D-145** (Stefano, domanda 1): senza `indirizzo_pubblico` l'emissione si rifiuta prima di toccare qualunque cosa (come
  la D-46), con «Documento non emesso: <comeConfigurare>.». Tolto `#issued-public-link-missing`. Test:
  `TestEmettiSenzaIndirizzoPubblico` (titolare e dipendente; contatore del 2026 a 7 rimasto 7, bozza intatta fino a
  `aggiornato_il`, nessuna revisione né riga d'audit, «Emetti dati salvati» ancora lì).
- **D-146** (coordinatore, domanda 2): la catena delle revisioni si controlla nel codice (`controllaCatena`), senza
  trigger nel database (Scelte, 1).
- **D-147** (Stefano, domanda 3): doppia emissione e doppio invio senza JavaScript restano «Operazione non consentita.».

## Correzioni dopo la revisione (04/12/2026)

Revisione indipendente: tre BASSE, corrette.

1. **Testi di soli spazi** in articolo, acquirente, nome del negozio e condizioni di garanzia (possibili solo con dati
   importati): `ErrRevisioneNonValida`, come Ecto che li fa nil e poi `validate_required` (`strings.TrimSpace`, gli stessi
   spazi Unicode di `String.trim/1`). Casi nuovi in `TestEmettiRifiuti` (tabulazioni e a capo, spazio indivisibile).
2. **Scadenza del link dalla fine della garanzia**: `TestEmettiCopiaComEra` con il 31/01/2022 e un mese: garanzia fino al
   28/02/2022, link fino al **28/02/2024** 23:59:59.999999Z (contando da data + 25 mesi sarebbe il 29).
3. **Il link non si perde con un guasto**: `disegnaSchedaVendita` prende il link dal deposito solo dopo
   `datiRegistroVendite`. Test `TestEmettiLinkNonConsumatoDaUnGuasto` (registro guasto: 500 senza token; ricaricata, il
   link e il messaggio; la terza volta niente).

**Mutazioni sul codice cambiato** (`muta-3.log`, impronte uguali): rifiuto D-145 tolto (R01), testo senza cosa configurare
(R02), al registro invece che alla scheda (R03), ognuno dei quattro campi tolto dal controllo dei soli spazi (R04–R07),
`TrimSpace` tolto (R08, riscritta: la prima versione non compilava), scadenza contata dalla data di vendita (R09), link
preso prima del registro (R10), link mai preso (R11): **11 su 11 uccise**. W04, W13 e T04 non esistono più (il codice del
riquadro senza indirizzo è tolto dalla D-145). **Totale sul codice di adesso: 118 valide, 116 uccise, 2 equivalenti (C93,
C94), 0 vive.**

## Per il manuale

Sezione «Vendite: l'emissione (slice 152)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della 160): «Emetti dati
salvati» e la domanda, si emettono i dati salvati, il numero V-AAAA-NNNN con l'anno della data di vendita e mai riusato,
il link **da copiare subito** perché sparisce ricaricando, senza indirizzo pubblico, senza profilo del negozio, dopo
l'emissione niente si tocca più.

## Banco (04/12/2026)

Con il «memoria libera» del coordinatore (30 GB disponibili, nessun container `grgo-*`), dopo le decisioni D-145, D-146,
D-147 e le correzioni della revisione. Binari statici in `to-be-deleted-after-use/slice-152/banco-bin/`, immagine
`gestrip-standalone:fab-225`, dati `sintetici-import`; guardia della memoria sotto 10 GB ogni 5 s (`guardia.sh`), mai
scattata: minimo disponibile **~28,9 GiB** (30 319 568 kB, durante s152b).

- **Scenari.** HTTP `vendite-emissione` e `vendite-emissione-dipendente` (sola lettura: dopo l'accesso `/sales/1`,
  `/sales/nuova` e `/sales` senza «Emetti dati salvati», senza riquadro del link e senza «Documento emesso»; il codice
  `V-2026-0001` con i dati). Browser `vendite-emetti` (il nome non è `vendite-emissione`: la copertura vuole nomi diversi fra
  HTTP e browser, come nella 151): il titolare crea «Anello banco 152 <vista>» (15/03/2025, Etsy, 152 €, 12 mesi), preme
  «Emetti dati salvati» e accetta la domanda, legge l'esito, ricarica; poi il dipendente fa lo stesso in un contesto suo.
- **s152a** (giro completo): HTTP 103 scenari, 1471 passi, **0 inattese, 0 errori**. Browser: 2 errori, tutti e due di
  `vendite-emetti` sul Go (fase emetti). **Causa:** il Go del confronto del banco **non ha `indirizzo_pubblico`** (ce l'ha
  solo il secondo Go con Telegram, slice 074b), quindi per la D-145 rifiuta l'emissione («Documento non emesso: manca …»),
  e lo scenario aspettava «Documento emesso.». Nessun difetto del Go: è la D-145. **Scenario corretto:** aspetta l'uno o
  l'altro esito; i campi dell'esito sono `solo_go` con il motivo della D-145 (per il Go l'attesa è il rifiuto con la bozza
  intatta e `sale.issued` +0; il valore dello standalone si stampa come NOTA); restano confrontati pulsante, domanda,
  «Garanzia: 12 mesi», ricarica senza link e i pulsanti del dipendente. Due letture rese indipendenti da slice future:
  la prima riga di ogni revisione (lo standalone ha già il modulo di revoca della 155 dentro la riga) e le parti della
  bozza senza `#sale-form` (lo standalone tiene il modulo sull'emessa per la correzione della 153).
- **Ipotesi verificate (sullo standalone, s152a, `browser-s152a.json`):**
  1. codici per vista: `V-2025-0001` e `0002` sul PC, `0003` e `0004` sul telefono: **sì**;
  2. ricaricata la scheda il riquadro sparisce (`ricarica.link` 0, nessun messaggio): **sì**;
  3. testo «Link mostrato una volta: <url>» su una riga dopo la pulizia degli spazi: **sì**;
  4. `href` relativo che finisce con `/w/<token>`, token di 43 caratteri: **sì**
     (`Link mostrato una volta: <origine>/w/<token di 43> href=…/w/<token>`);
  5. profilo del negozio presente (lo standalone ha emesso): **sì**;
  6. la conferma arriva a Playwright come `confirm: Emettere i dati salvati? Non saranno modificabili.`, **uguale** nelle due app;
  7. riga del registro dell'emessa `V-2025-0001 · 2025-03-15 · Emessa · 152,00 € Anello banco 152 desktop 👤 … · 🏷 Etsy`;
     nel Go, che nel banco rifiuta, la riga resta quella della bozza.
  Il dipendente vede «Emetti dati salvati» e non «Elimina bozza» in tutte e due le app (`1,0`).
- **Eval nello standalone** (`eval-numero.exs`, `bin/gestrip_standalone eval` nel container `grgo-s152a-app`, in una
  transazione annullata: niente resta): con il contatore del 2022 a 9999 il numero dopo è **`V-2022-10000`**; una vendita
  del 2021 emessa oggi prende **`V-2021-0001`**; 31/01/2022 con un mese: fine garanzia **2022-02-28**, link fino al
  **2024-02-28T23:59:59.999999Z**; token di 43 caratteri, impronta = SHA-256 del testo. Tutto uguale al Go (prove
  `TestNumerazioneAnnuale`, `TestEmettiCopiaComEra`, `TestEmettiBozza`).
- **s152a2** (giro completo con lo scenario corretto): HTTP 103 scenari, **0 inattese, 0 errori**; browser
  `vendite-emetti` **verde**; 4 inattese e 1 errore tutti di `storico-correzioni` (telefono, standalone: `500 GET
  /repairs/90`), nel log dello standalone **«(Exqlite.Error) Database busy»** alle 08:00:45: è la **nota 8**
  (`nota8-s152a2.txt`). Nessuna riga della 152.
- **s152b** (l'unico rigiro per la nota 8): HTTP 103 scenari, 1471 passi, **0 inattese, 0 errori**; browser `vendite-emetti` di nuovo
  **verde** (tutte le sue righe sono ATTESA o NOTA dello standalone, nessuna inattesa); 6 inattese e 1 errore tutti di
  `sollecito-artigiano` (telefono, standalone: `500 GET /repairs/89`), e nel log dello standalone di nuovo **«Database
  busy»** alle 08:29:42 (`nota8-s152b.txt`). **La nota 8 è tornata: mi sono fermato come da istruzioni, decide Stefano.**
  Nessuna riga della 152 in nessuno dei due giri.
- **Copertura con l'esito del giro verde** (`GESTRIP_BANCO_ESITO`, prima di `banco giu`): **non lanciata**: nessun giro è verde per intero (la nota 8 dello
  standalone nei due giri). Copertura senza esito del banco (`check-3.log`): voci 353, chiuse 63, rosse 0, parziali 214,
  aperte 65, fuori v1 11. Gli esiti dei tre giri sono salvati in `esito-s152a.json`, `esito-s152a2.json`, `esito-s152b.json`.
- `banco giu` di ogni istanza: «AVANZI: nessuno»; alla fine nessun container `grgo-*`, guardia fermata.
- **Pubblicata per decisione di Stefano (04/12/2026, tramite il coordinatore)** con la nota 8, come la 148 e la 150. Testo della
  D-145 approvato. Copertura con l'esito `s152b` (`GESTRIP_BANCO_ESITO`, dopo il «pubblica»): voci 353, chiuse 259, rosse 0,
  parziali 18, aperte 65, fuori v1 11. L'emissione riuscita al banco è la voce 26 di `docs/domande-aperte.md` (prima della 157).

## LSP

Non usato: le diagnostiche le hanno date `go vet`, `staticcheck` e `scripts/check`.
