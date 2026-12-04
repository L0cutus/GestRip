# 157 — Il documento di cortesia scaricato dalla scheda della vendita

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 157; rischi «Il token della
  garanzia», «PDF diverso da Chromium», «Foto della bozza contro foto della revisione»). Lo standalone a `go-baseline`:
  `SaleDocumentController.create/2` (con `headers/1`, `disposition/1`), la rotta `post "/sales/:id/document.pdf"`
  (`log: false`, pipeline `:browser`, tutto il personale), `SaleDocument.generate/5`, `authorized/3`, `photo_data/1`,
  `filename/1` e il modulo `#sale-pdf-form` di `SalesLive`.
- **Voci:** VEN-19 e VEN-20 (VEN-20 tolta da `vociDivise`; **VEN-26 resta** fino alla T4.13). **Dipendenze nuove:**
  nessuna. **Migrazioni:** nessuna. **D:** D-145 estesa (156) applicata alla rotta, D-154 (causa nel registro).
- **Modelli:** implementatore Opus.
- **Banco:** s157a e s157b rossi, **s157c verde** (04/12/2026, vedi «Banco»).

## Cosa fa

### 1. Il dominio: `internal/vendite/documento.go`

- **`DocumentoCortesia(ctx, vendita, revisione, token, contesto, fai)`** è `generate/5`:
  1. token di 43 byte (`LunghezzaToken`), altrimenti `ErrDocumentoNonDisponibile`;
  2. in una transazione di sola lettura `autorizzata` (`authorized/3`): una SELECT con la revisione **della vendita**, la
     vendita **fuori dal cestino** (il filtro di `prepare_query` dello standalone), il **sigillo** (JOIN), la **scadenza**
     (`token_pubblico_scade_il > adesso`) e **nessuna revoca**; poi l'impronta SHA-256 del token confrontata con
     `subtle.ConstantTimeCompare` (come `Plug.Crypto.secure_compare/2`). Nella stessa transazione la revisione corrente (la più
     alta sigillata) per `Sostituita` e le chiavi delle foto **sigillate della revisione** (non quelle della bozza: rischio
     «Foto della bozza contro foto della revisione»);
  3. le foto lette dall'archivio fuori dalla transazione; una lettura fallita è `ErrFotoDocumento` con «foto N» e la causa;
  4. `fai` fa il PDF (la closure della pagina: `vendite` non può importare `stampe`); deve cominciare con «%PDF-»;
  5. una transazione di scrittura **ricontrolla** `autorizzata` e che lo stato della vendita sia quello letto prima, poi
     scrive `sale.pdf_generated` sulla `sale_revision` con l'id della revisione, dati `{}`, solo l'attore (come lo standalone:
     niente ip né user agent) e conferma. Solo dopo il PDF esce.
- Ogni rifiuto e ogni errore: niente audit, niente scritto. **Il token non finisce in nessun errore.**
- `NomeFileCortesia(codice)` è `filename/1`: `cortesia-V-AAAA-NNNN.pdf`.

### 2. La pagina: `internal/web/vendita_documento.go`, `vendita_scheda.go`, `vendita_emissione.go`, `esiti.go`, `pagine/vendite.html`

- **`POST /sales/{id}/document.pdf`**, tutto il personale, con il CSRF. `revision_id`, `public_token` e `inline` si leggono
  **solo dal corpo** (vedi «Differenze»); un campo che arriva come lista o mappa non vale.
- **Riuscito:** 200, `Content-Type: application/pdf; charset=utf-8` (come `put_resp_content_type/2`),
  `Content-Disposition: attachment; filename="cortesia-V-AAAA-NNNN.pdf"` o `inline` con `inline` come testo (corpo, o la query
  per il solo «inline»), `Content-Length`.
- **Ogni rifiuto:** 404 «Documento non disponibile: verifica revisione e token originale.» **senza Content-Type**
  (`send_resp/3`), senza audit.
- **Sempre:** `Cache-Control: no-store` e `Referrer-Policy: no-referrer` (`headers/1`; eccezione in `sicurezza_test`).
- **Senza indirizzo pubblico (D-145 estesa, decisione Q1):** il token si controlla **prima**; se è giusto, 404 «Documento
  non generato: manca «indirizzo_pubblico = https://host[:porta]» in <file>, poi riavvia gestrip serve con «sudo systemctl
  restart gestrip».» (la parte dopo i due punti è la stessa dell'emissione e della correzione). Con un token sbagliato il 404
  di sempre. Pagina 404 senza JavaScript, stessi header degli altri rifiuti.
- **Foto illeggibile o mancante (D-154, decisione Q2):** solo con il token giusto (niente oracoli), 404 «Documento non
  generato: una foto della revisione non si legge.», stessi header; vale per una foto che stampe non decodifica
  (`ErrFotoCortesia`) e per una che non si legge dall'archivio (`ErrFotoDocumento`). La causa nel registro dell'applicazione
  («documento di cortesia non fatto», senza token: gli errori non lo portano).
- **Ogni altro guasto** (database, audit, motore, vendite senza archivio): il 404 di sempre, con la causa nel registro.
- **Il modulo** `#sale-pdf-form` sulla scheda di ogni vendita non in bozza, per tutto il personale, fra la chiusura/riapertura
  e l'elenco delle revisioni come nello standalone: POST, `target="_blank"`, «Documento PDF con QR», «Revisione da stampare»
  (`revision_id`, «Revisione N», scelta quella col numero più alto), «Token originale della revisione» (`public_token`,
  password, `required`, `autocomplete="off"`), la nota «Per ristampare, inserisci il token finale del link garanzia
  conservato. Nessun token viene rigenerato.» e «Scarica PDF».
- **Token precompilato solo subito dopo l'emissione o la correzione:** il deposito `linkVendite` della 152 ora tiene anche il
  token (`linkMostrato.Token`) e lo consegna, con il link, solo alla prima GET della scheda; dopo un ricaricamento il campo è
  vuoto. **Correzione della revisione (BASSA 2):** il deposito toglie gli scaduti anche quando si legge (`prendiPer` chiama
  `pulisci`), così il token non resta in memoria oltre i 5 minuti.
- **QR = link mostrato:** il QR si fa con lo stesso `f.pubblico` del link e `stampe.PercorsoQR`, che un test fissa uguale a
  `percorsoPubblicoGaranzia`; un altro test legge il QR del PDF e lo confronta con il link mostrato.

### 3. Il banco (scritto, non lanciato)

- **HTTP** `vendite-documento` (titolare) e `vendite-documento-dipendente`: sola lettura del modulo su `/sales/1` (con i dati:
  revisione 1 scelta, campo del token vuoto; senza dati la vendita non c'è) e POST del documento **solo con token inventati**
  (43 «A» o «B», o vuoto): 404 con il testo, `no-store`, `no-referrer`, senza Content-Type né Content-Disposition; senza
  accesso 302 a `/login`; senza CSRF 403. Coerenza in `TestScenariDocumentoVenditaAtteseCoerenti`.
- **Browser** `vendite-pdf` (anno **2021**, in `SUL_GO_CON_INDIRIZZO`): crea ed emette la sua vendita, legge il modulo (token
  precompilato = token del link), scarica il PDF mandando il modulo com'è (richiesta del contesto, urlencoded, stessi cookie),
  «inline», ricarica (campo vuoto), rifiuti (vuoto, sbagliato, senza CSRF), ristampa col token scritto a mano, correzione
  (revisione 2 scelta e precompilata), la revisione 1 col suo token (PDF «sostituito»), i token scambiati (404), revoca della
  1 (404), il dipendente che stampa la 2, il conteggio di `sale.pdf_generated` (5). **Correzione della revisione (MEDIA 1):**
  il link mostrato si legge dal **testo** del riquadro (`^Link mostrato una volta: (\S+)$`, come `formaLink` della 152), non
  dall'href: lo standalone ha nell'href solo `/w/<token>`. Lo fissa `TestVenditePDFLeggeIlLinkDalTesto`.
- **Confronto D-24 del PDF nel browser:** il PDF va in «<passo>:pdf» (base64) con «<passo>:pdf-link» (SHA-256 del link
  mostrato, calcolato in Node). `espandiPDF` (`tools/banco/pdfbrowser.go`), chiamata da `leggiUscitaBrowser`, toglie i due
  campi e mette `:pdf:formato`, `:pdf:testo` (come `pdf:formato` e `pdf:testo` dell'HTTP) e `:pdf:qr`: «= link mostrato» se
  il QR porta esattamente al link, altrimenti solo la forma («<origine>/w/<token di N> (diverso dal link)»), **mai il testo**.
  I tre campi non sono negli attesi: li confronta il banco fra le due app.

## File toccati

- Nuovi: `internal/vendite/documento.go`, `internal/vendite/documento_test.go`, `internal/web/vendita_documento.go`,
  `internal/web/vendita_documento_test.go`, `tools/banco/pdfbrowser.go`, `tools/banco/pdfbrowser_test.go`,
  `bench/scenari/vendite-documento.json`, `bench/scenari/vendite-documento-dipendente.json`, `bench/browser/vendite-pdf.json`.
- Cambiati: `internal/web/esiti.go` (`linkMostrato.Token`, `pulisci` in `prendiPer`), `vendita_emissione.go` (il token nel deposito),
  `vendita_scheda.go` (`conModuloPDF`), `vendite.go` (interfaccia, campo `PDF`, rotta), `pagine/vendite.html` (modulo),
  `statici/app.css`; i test `vendite_test.go`, `ruoli_test.go`, `sicurezza_test.go`, `vendita_chiusura_test.go`,
  `vendita_scheda_test.go`; `tools/banco/browser.go` (chiama `espandiPDF`), `browser/banco.mjs` (scenario, `createHash`,
  `SUL_GO_CON_INDIRIZZO`), `browser_test.go`, `dati_test.go`; `tools/copertura/copertura.go` e `copertura_test.go` (VEN-20
  tolta da `vociDivise`); `docs/SVILUPPO.md` (sezione nuova, nota della 156 aggiornata); `docs/domande-aperte.md` (voce 16,
  Q4).

## Prove

- **Dominio** (`documento_test.go`): `TestDocumentoCortesia` (le due revisioni con il loro token, dati della revisione, foto
  sigillate con i byte dell'archivio, `Sostituita` solo sulla 1, codice, due righe d'audit esatte, nient'altro cambiato, token
  e impronta mai nell'audit); `TestDocumentoCortesiaRifiuti` (13 casi: lunghezze, token d'altri, revisione o vendita
  sbagliata o mancante, non sigillata, cestino, scaduta al microsecondo e un microsecondo prima, revocata; `fai` mai chiamato;
  token mai nell'errore); `TestDocumentoCortesiaRicontrollo` (revoca, chiusura, cestino, scadenza **mentre** il PDF si fa:
  niente PDF né audit); `TestDocumentoCortesiaErrori` (`fai` guasto, non PDF, foto guasta e mancante, senza archivio, senza
  foto e senza archivio, audit rotto); `TestNomeFileCortesia`; **`TestDocumentoCortesiaFotoDellaRevisione`** (correzione
  MEDIA 2 e BASSA 1: foto diverse scritte nel database, revisione 1 → A, revisione 2 → B, bozza → C, il PDF di ognuna ha
  solo la sua; un'altra vendita con una revisione di numero 3 non rende «sostituita» la 2 di questa).
- **Pagina** (`vendita_documento_test.go`): modulo per titolare e dipendente, niente in bozza; token precompilato dopo
  emissione e correzione e vuoto dopo il ricaricamento; QR = link mostrato, `PercorsoQR == percorsoPubblicoGaranzia`;
  intestazioni e varianti di `inline`; audit; 21 rifiuti (compresi token o revisione **solo nella query**, liste, mappe),
  senza accesso 302, senza CSRF 403; D-145 col testo «Documento non generato: …»; foto guaste col testo della D-154 (con il
  token sbagliato il 404 di sempre); guasti, compreso «senza archivio» (404 di sempre); `TestCortesiaDiOgniCampo`
  (riflessione); `TestDepositoPulisceAncheLeggendo` (BASSA 2). In ogni test
  `tokenMaiVisto`: registro dell'applicazione (anche la riga della richiesta) e audit senza token né impronta; le pagine
  ridisegnate e i messaggi non lo portano.
- **Stampe (decisione (a)):** `TestCortesiaOrdineDelTesto`, `TestCortesiaPrezzoConDescrizioneSuDuePagine`.
- **Banco:** `TestEspandiPDFDelBrowser`, `TestQRRispettoAlLink`, `TestUscitaBrowserEspandeIPDF`, `TestVenditePDFLeggeIlLinkDalTesto`,
  `TestScenariDocumentoVenditaAtteseCoerenti`, `TestScenariSulGoConIndirizzo` e `TestScenariBrowserDelRepo` aggiornati.
- `-race` (`CGO_ENABLED=1 -tags nodynamic -run 'Documento|Cortesia|NomeFile|Emetti|Correg'`) su `vendite` e `web`: verdi
  (una corsa solo nei test, sul registro letto mentre il server scriveva, tolta con `registroSicuro`).
- `scripts/check`: vedi «Esito».

## Mutazioni

Prima della revisione: 33 mutazioni (script e log nei temporanei), **31 uccise, 2 vive equivalenti, 0 non valide**; file rimessi con le impronte
uguali. Le uccise: scadenza `>=`, cestino, vendita, sigillo facoltativo, revoca, impronta ignorata, mai sostituita, corrente
ASC, stato non ricontrollato, prefisso PDF, foto perse, azione e risorsa dell'audit, «foto N», errore di `fai`; modulo in
bozza, prima revisione scelta, token mai precompilato, liste accettate, `inline` dal corpo e dalla query, `no-store` sul
rifiuto e sul PDF, testo D-145, causa non registrata, Content-Type sul rifiuto, token o revisione dalla query, charset, QR con
un altro token, `Sostituita` persa.
Equivalenti:
- **lunghezza solo vuoto** (`len(token) == 0` al posto di `!= 43`): un token di altra lunghezza non può avere la stessa
  impronta, quindi il risultato è lo stesso; il controllo resta come lo standalone (`byte_size == 43`) e risparmia la query.
- **ricontrollo senza il suo errore**: se il ricontrollo fallisce lo stato letto è «» e diverso da quello di prima, quindi è
  comunque `ErrDocumentoNonDisponibile`; cambierebbe solo un guasto del database (404 in tutti e due i casi).

## Mutazioni dopo la revisione (04/12/2026)

44 mutazioni (le 33 di prima più 11 sul codice cambiato), **42 uccise, 2 vive equivalenti (le stesse di sopra), 0 non
valide**; file rimessi con le impronte uguali. Le nuove, tutte uccise: **R1** (foto della revisione corrente invece di
quella chiesta), **R2** (`queryFotoBozza` con la vendita) e **R2b** (`queryFotoBozza` con l'id della revisione), **R7** (la
corrente senza il filtro della vendita), il prefisso vecchio «Documento non disponibile: », la foto col 404 di sempre,
l'errore di stampe o di vendite non riconosciuto come foto, «senza archivio» trattato come foto, la causa della foto non
registrata, `prendiPer` senza `pulisci`.

## Esito

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** (uscita 0; copertura: voci 353, chiuse 62, rosse 0, parziali 220, aperte 60, fuori v1 11; segreti e dati veri OK). VEN-19 e VEN-20 si chiudono con il banco.

## Scelte

1. **Il token prima della D-145.** Una richiesta senza un token giusto dà il 404 di sempre anche sul Go senza indirizzo
   pubblico: il testo con la configurazione lo vede solo chi ha davvero il token. Così il banco HTTP (sul Go del confronto,
   senza indirizzo) coincide con lo standalone.
2. **Vendita nel cestino negata già qui**, come il filtro dello standalone (`Repo.get` con `prepare_query`).
3. **Le foto della revisione, non della bozza**, lette fuori dalla transazione come la pagina pubblica dello standalone.
4. **Nessun `data-invio-unico`** sul modulo: apre una scheda nuova (`target="_blank"`) e due PDF non fanno danni.

## Differenze dallo standalone

1. **Token, revisione e `inline` solo dal corpo** (il brief: mai nell'indirizzo; la query si ignora). Lo standalone li prende anche dalla query
   (merge di Plug); il suo modulo li manda nel corpo, quindi in negozio non cambia nulla. `inline` vale anche dalla query
   (solo per «inline», non porta segreti).
2. **D-145 estesa e D-154:** lo standalone non ha questi casi (dà il 404 unico); i testi «Documento non generato: …» sono
   di Stefano (Q1, Q2).
3. **Il registro delle richieste** del Go scrive comunque una riga con il solo pattern della rotta (lo standalone ha
   `log: false`): niente token, niente indirizzo completo.
4. **Un modulo multipart** non passa dal CSRF del Go (403); lo standalone lo accetterebbe. Il modulo è urlencoded.
5. **`Content-Type` del rifiuto:** nessuno nelle due app (da confermare al banco, ipotesi 2).

## Decisioni applicate (04/12/2026)

Righe già nell'inventario, in D-145 e D-154; nessuna D nuova (l'ultima resta la D-154).

1. **Q1, D-145 estesa:** resta la pagina 404 del PDF, senza JavaScript, col testo di Stefano «Documento non generato: <cosa
   configurare>.»; la parte <cosa configurare> è quella dell'emissione e della correzione; solo dopo la verifica del token.
2. **Q2, D-154:** foto illeggibile o mancante → «Documento non generato: una foto della revisione non si legge.», solo dopo
   la verifica del token, stessi header e stesso status (404) della D-145; la causa nel registro senza token. Gli altri
   guasti restano sul 404 unico.
3. **Q3:** la query (token e revisione) viene **ignorata**, e va bene così: un token solo nella query è come un token che
   manca (404 di sempre).
4. **Q4:** il campo resta `type="password"` come nello standalone; in `docs/domande-aperte.md` la voce 16 «Q4 157: Chrome
   propone di salvare il token? Prova di Stefano al negozio».

## Correzioni dopo la revisione (04/12/2026)

- **MEDIA 1:** `venditePDF` legge il link mostrato dal testo del riquadro, non dall'href (test
  `TestVenditePDFLeggeIlLinkDalTesto`).
- **MEDIA 2 e BASSA 1:** `TestDocumentoCortesiaFotoDellaRevisione` (R1, R2 e R7 ora muoiono).
- **BASSA 2:** `pulisci` anche in `prendiPer` (`TestDepositoPulisceAncheLeggendo`).
- **BASSA 4:** tolta dal commento di `venditePDF` la frase «token e link non finiscono mai nelle osservazioni»: il PDF in
  base64 del file grezzo porta il QR; resta il limite scritto sotto.

## Ipotesi da confermare al banco

1. Il modulo dello standalone ha le stesse etichette, l'ordine e gli attributi (`password`, `required`, `autocomplete="off"`,
   `target="_blank"`), e il valore della revisione scelta è `1` sulla vendita sintetica.
2. Il 404 dello standalone non ha Content-Type né Content-Disposition (`send_resp/3`) e ha `cache-control: no-store` e
   `referrer-policy: no-referrer` (che `put_secure_browser_headers` non riscrive dopo).
3. Lo standalone, senza CSRF, risponde 403 (`Plug.CSRFProtection.InvalidCSRFTokenError`); senza accesso 302 a `/login`.
4. **D-24:** `:pdf:formato` e `:pdf:testo` uguali fra Chromium e Go (testo normalizzato), compresa «Versione sostituita…»
   solo sulla revisione 1; `:pdf:qr` «= link mostrato» nelle due app (il QR dello standalone è trasposto: il lettore lo legge
   già). Se il numero di pagine è diverso, `:pdf:qr` ha un « | (nessun QR)» in più da una parte: è la domanda della 043.
5. Lo standalone dà `filename="cortesia-V-2021-NNNN.pdf"` con le virgolette e `inline;`/`attachment;` come il Go.
6. Lo standalone conta 5 righe `sale.pdf_generated` per vista (scarica, inline, ristampa, sostituita, dipendente).
7. Il token precompilato: nello standalone il campo è pieno subito dopo l'emissione e la correzione e vuoto dopo il
   ricaricamento e per il dipendente che apre la scheda.

## Limiti

- **Il file delle osservazioni del banco browser** contiene i byte del PDF, quindi il QR con il token di una vendita
  **inventata** sulle istanze del banco (lo stesso vale per l'HTTP della 156 coi suoi token sintetici). Le osservazioni
  espanse e il rapporto non lo portano più.
- Il confronto del QR nel browser vale solo se il link letto nel riquadro `#issued-public-link` è quello del QR: è il punto.
- I test del registro guardano il registro dell'applicazione dei test; il registro di accesso del proxy (Caddy) non è del Go:
  il token non va mai nell'indirizzo, quindi non ci arriva.

## Banco (04/12/2026)

Con il «memoria libera» del coordinatore (28 GB), dopo le correzioni della revisione e `scripts/check` verde (`check2.log`).
Binari statici in `to-be-deleted-after-use/slice-157/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati
`sintetici-import`; guardia della memoria ogni 5 s (`guardia.sh`), mai scattata, minimo disponibile **~26,7 GiB**
(27 984 460 kB).

- **s157a:** HTTP 111 scenari, 1509 passi, **0 inattese, 0 errori** (`vendite-documento` e `vendite-documento-dipendente`
  verdi: le ipotesi 2 e 3 confermate). Browser **rosso**:
  - `vendite-pdf`: ogni download dava 404 **nelle due app**. **Errore dello scenario:** con la vendita del 2021 e 12 mesi di
    garanzia il link scadeva nel 2024 (fine garanzia + 24 mesi), quindi i token erano giusti ma scaduti. Corretto: 120 mesi
    (il massimo), link fino al 2033; `TestVenditePDFLeggeIlLinkDalTesto` fissa data e mesi.
  - `consegne-solleciti` (non della 157): timeout dello standalone, 500 su `GET /handovers/reminders` con «Database busy»
    sull'INSERT dell'audit: **nota 8** (righe in `nota8-s157a.txt`).
- **s157b** (istanza nuova, l'unica ripetizione concessa): HTTP di nuovo **verde** (111, 1509, 0, 0); browser 49 scenari,
  98 viste, 65 attese, **4 inattese**, 0 errori; nessun «Database busy» nel log dello standalone (la nota 8 non è tornata).
  Le 4 inattese sono tutte `vendite-pdf` `scarica:pdf:testo` e `sostituita:pdf:testo` (desktop e telefono):
  - **stesse parole, ordine diverso in due punti** (testo normalizzato, lunghezza uguale): Chromium estrae l'insegna
    «Negozio» **prima** di «DOCUMENTO DI CORTESIA / GARANZIA», il Go **dopo** «Canale Sito»; Chromium estrae il prezzo
    «157,00 €» **dopo** la descrizione, il Go **prima** («PREZZO 157,00 € Anello banco…»). È l'ordine in cui il motore Go
    disegna le due colonne (prima la destra), non il contenuto: **differenza vera del Go**, non dello scenario. Mi sono
    fermato come chiede il coordinatore.
  - Tutto il resto di `vendite-pdf` uguale nelle due app e alle attese: modulo, token precompilato solo dopo emissione e
    correzione, rifiuti, intestazioni, `inline`, revoca, dipendente, 5 righe `sale.pdf_generated`, `:pdf:formato` (1 pagina
    A4) e `:pdf:qr` **«= link mostrato»** in tutti gli 8 PDF delle due app (verificato anche a parte, `.qr/` nei
    temporanei). Ipotesi 1, 4 (formato e QR), 5, 6 e 7 confermate; la 4 cade solo sull'ordine del testo.
- Copertura con l'esito non fatta (giro non verde). `banco giu`: «AVANZI: nessuno», nessun container `grgo-*`, guardia
  fermata. Esiti in `to-be-deleted-after-use/slice-157/esito-s157a.json` e `esito-s157b.json`, osservazioni grezze in
  `browser-s157b.json` (con i PDF: QR col token della vendita inventata).
- **Decisione del coordinatore: (a).** In `internal/stampe/cortesia.go` cambia solo l'**ordine di disegno**, come Chromium
  (l'ordine del DOM dello standalone), e non le posizioni:
  - **intestazione:** prima la colonna di sinistra (insegna e righe del venditore), poi la destra (titolo e tabella N.
    documento / Data vendita / Canale); `f.y` dopo è il più basso dei due fondi, come prima;
  - **riga della descrizione:** prima la descrizione e il «Rif.», poi il prezzo, scritto sulla pagina e alla y dell'inizio
    della riga (salvate prima della descrizione) anche se la descrizione continua sulla pagina dopo; poi il flusso torna
    alla pagina dove è arrivata la descrizione.
  - Test: `TestCortesiaOrdineDelTesto` (insegna < ragione sociale < titolo < tabella; descrizione < Rif. < prezzo <
    garanzia, anche con prezzo importato lungo e descrizione lunga), `TestCortesiaPrezzoConDescrizioneSuDuePagine`; in
    `TestCortesiaContenutiEOrdine` l'ordine atteso ora ha il prezzo dopo il Rif. I test su coordinate e margini
    (`TestCortesiaPrezzo`, `TestCortesiaDentroIMargini`, …) sono rimasti verdi senza modifiche.
  - Mutazioni (`mutazioni-ordine.py`): **6 valide, 6 uccise, 0 equivalenti** (testata nell'ordine vecchio, prezzo prima
    della descrizione, prezzo sulla pagina corrente, fondo della sola colonna destra, prezzo alla y dopo la descrizione,
    pagina non rimessa).
  - `scripts/check` verde (`check3.log`).
- **s157c** (istanza nuova, 04/12/2026; guardia mai scattata, minimo ~26,1 GiB = 27 344 004 kB): HTTP 111 scenari, 1509
  passi, **0 inattese, 0 errori**; browser 49 scenari, 98 viste, 65 attese, **0 inattese, 0 da decidere, 0 errori**:
  **BANCO VERDE**. `vendite-pdf` verde con `:pdf:formato`, `:pdf:testo` e `:pdf:qr` uguali nelle due app. Nessun «Database
  busy» né «database is locked» nel log dello standalone: la nota 8 non è tornata (nessun `nota8-s157c.txt`). Ipotesi 1-7
  tutte confermate.
- **Copertura con l'esito** (`GESTRIP_BANCO_ESITO`, prima di `banco giu`, `check4.log`): voci 353, chiuse **265**, rosse 0,
  parziali **17**, aperte 60, fuori v1 11; segreti e dati veri OK. VEN-19 e VEN-20 chiuse, VEN-26 resta parziale
  (`vociDivise`), verificato con la tabella di `tools/copertura` sull'esito s157c.
- `banco giu`: «AVANZI: nessuno», nessun container `grgo-*`, guardia fermata. Esito in
  `to-be-deleted-after-use/slice-157/esito-s157c.json` (osservazioni in `browser-s157c.json`).

## Per il manuale

- Riga da aggiungere a `docs/manuale/da-scrivere.md` dal coordinatore se serve: «Stampare il documento di cortesia:
  subito dopo l'emissione il token è già scritto; dopo, si incolla il token finale del link garanzia conservato».

## LSP

gopls non usato: fanno fede `go vet` e `scripts/check`.
