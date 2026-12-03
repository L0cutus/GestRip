# 148 — Registro delle vendite in sola lettura

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 148; scelta tecnica 5; nota
  finale 4 sul test statico del filtro del cestino). Lo standalone a `go-baseline`: `SalesLive` (`sales_live.ex`, azione
  `:index` e la parte alta di `render/1`), `OnlineSales.SaleIndex` (`sale_index.ex`), `OnlineSales.document_code/1` e
  `price_display/2` (`online_sales.ex`), `Repo.prepare_query/3` (il filtro del cestino), `router.ex` (live_session
  `:authenticated`). Nessuna D nuova (proposte sotto, nessuna necessaria).
- **Voci:** VEN-01 (registro: elenco, ordine, pagine, contatore, elenco vuoto, cestino escluso) e VEN-02 (ricerca e
  filtri nell'indirizzo). Restano **parziali** per due pezzi che arrivano con le slice dopo: l'apertura di una riga con i
  filtri (VEN-02 «aprire una riga… conserva i filtri», 149) e «Nuova bozza» (150); il codice è già pronto (sotto,
  «Link che arrivano dopo»). **Dipendenze nuove:** nessuna. **Migrazioni:** nessuna.
- **Modelli:** implementatore Opus.
- **Banco:** **da fare** (non lanciato dall'implementatore): scenari nuovi `vendite-registro` e
  `vendite-registro-dipendente`, sotto «Banco».

## Cosa fa

### 1. Il pacchetto del dominio `internal/vendite` (scelta tecnica 5)

- `vendite.go`: `Vendite` (`Nuove(d *db.DB)`), gli stati e i canali dello standalone nel loro ordine (`Stati`, `Canali`),
  `EtichettaStato` (`status_label/1`: «Bozza», «Emessa», «Reso», «Rimborsata», «Annullata»), `CodiceDocumento`
  (`document_code/1`: «V-AAAA-NNNN» con almeno quattro cifre, "" per una bozza) e `PrezzoDaMostrare` (`price_display/2`:
  il testo importato se c'è e non è vuoto, altrimenti i centesimi come «120,50», sempre con « €»; "" senza prezzo).
- `registro.go`: `Registro(ctx, Filtri)` (`SaleIndex.build/1`), sul database di lettura, senza scrivere niente (SalesLive
  non scrive righe d'audit per il registro):
  - sempre `v.cancellata_il IS NULL` (il filtro globale dello standalone vale anche per `Sale`);
  - ricerca (`search/2`): nome dell'acquirente, descrizione, matricola e, **solo per le vendite con il numero**, il codice
    `printf('V-%d-%04d', anno, numero)` (una bozza non risponde a «V-0-0000»); `ModelloRicerca` mette l'escape davanti a
    `\`, `%` e `_` (`escape_like/1`), con `ESCAPE '\'`; maiuscole e minuscole come SQLite (solo ASCII), come lo standalone;
  - stato e canale: qualunque testo non vuoto è un'uguaglianza esatta (uno sconosciuto non trova niente);
  - date: `data_vendita` fra gli estremi, inclusi;
  - ordine (`order_rows/1`): bozze davanti, poi anno e numero del documento a scendere, poi l'id a scendere;
  - 30 righe per pagina (`VenditePerPagina`), totale di tutta la selezione, pagina portata fra 1 e l'ultima.

### 2. La pagina `GET /sales` (`internal/web/vendite.go`, `pagine/vendite.html`)

- `rottaConGuscio`, **personale** (titolare e dipendente: live_session `:authenticated` dello standalone). La voce
  «Vendite» del menu ☰ ora compare da sola (c'era già in `vociMenu`).
- Titolo «Vendite · Laboratorio» (`titoloDelModello`), «Registro vendite», il modulo `#register-filters` con le etichette
  dello standalone («Cerca cliente, articolo, matricola o documento», «Stato» con «Tutti gli stati» e i cinque stati,
  «Canale» con «Tutti i canali» e i sei canali, «Vendute dal», «Vendute al»), campi `filters[…]` con gli id `filters_…`
  dello standalone.
- `#register-total` «N vendita/vendite»; `#sales` con una riga `#sale-<id>` per vendita: **codice o «Bozza»** · data
  (AAAA-MM-GG, come la stampa lo standalone) · stato · prezzo (solo se c'è), poi l'articolo, poi «👤 acquirente · 🏷
  canale»; `#register-empty` «Nessuna vendita registrata.» senza filtri letti, «Nessuna vendita per questi filtri.» con
  almeno uno (anche uno stato sconosciuto); `#register-pages` con «‹ Precedente», «Pagina X di Y», «Successiva ›» solo
  con più di una pagina.
- **Indirizzo** (`SaleIndex.query/2`): i filtri nell'ordine cerca, stato, canale, data_da, data_a, i vuoti tolti, `p` solo
  dalla 2; senza parametri `/sales` senza «?» (come `~p"/sales?#{[]}"`: lo standalone lo prova con
  `#register-previous[href='/sales']`).
- **Lettura dell'indirizzo** (`normalize/1`): cerca, stato e canale senza spazi ai bordi (un valore che non è un testo,
  come `stato[]=x`, vale vuoto); date con `Date.from_iso8601/1` dopo il trim (`buste.DataISO`), illeggibili ignorate;
  pagina con `Id.positive/1` (`idPositivo`: «+2» vale 2, «abc», «0», «1.5» valgono 1).

### 3. Il modulo dei filtri `GET /sales/filtra` (l'evento `filter`)

Lo standalone filtra con `phx-change` e `push_patch` a `SaleIndex.address/1`. Senza LiveView il modulo è un GET a
`/sales/filtra`, che risponde con un 302 a `/sales?…` con i soli filtri letti come li legge il registro, **non vuoti** e
**senza la pagina** (un filtro nuovo riparte dalla prima, VEN-02). Un modulo senza la mappa `filters[…]` (o con
`filters=x`, `filters[]=x`) va a `/sales` (lo standalone ignora l'evento). Personale, come la pagina; nella tabella dei
permessi come «evento filter (SalesLive)».

### 4. Link che arrivano dopo (149, 150)

La riga diventa un link a `/sales/{id}?<filtri e pagina>` e compare «Nuova bozza» verso `/sales/nuova?<filtri e
pagina>` **solo quando quelle rotte sono registrate** (`f.haRotta`), come le voci del menu: oggi la riga è un `div` e il
pulsante non c'è, niente link verso un 404. Il test li prova registrando le due rotte con una pagina qualsiasi.

### 5. Il test statico del filtro del cestino esteso alle vendite (nota 4 del piano)

`internal/db/filtro_cestino_test.go`: la regola conta i riferimenti a `buste` **e a `vendite`** (FROM, JOIN, UPDATE,
DELETE FROM; non INSERT INTO; non le tabelle figlie come `foto_vendite`, `revisioni_vendite`); un pezzo che legge le due
tabelle vuole due filtri. Oggi nel codice non c'era nessuna query sulle vendite, quindi nessuna eccezione nuova.
`TestFiltroDelCestinoRiconosce` ha otto casi nuovi sulle vendite; il test nuovo `TestFiltroDelCestinoGuardaLeVendite`
controlla che il test statico veda davvero le query del registro (almeno due pezzi sulle vendite in `internal/vendite`,
tutti con il filtro): se il pacchetto le scrivesse in un modo che il test non legge (per esempio con `Sprintf`), il conto
andrebbe a zero e il test lo direbbe. La sezione «Cestino: spostamento e filtro» di `docs/SVILUPPO.md` lo dice.

## File toccati

- Nuovi: `internal/vendite/vendite.go`, `internal/vendite/registro.go`, `internal/vendite/registro_test.go`,
  `internal/web/vendite.go`, `internal/web/vendite_test.go`, `internal/web/pagine/vendite.html`,
  `bench/scenari/vendite-registro.json`, `bench/scenari/vendite-registro-dipendente.json`, questa ricevuta.
- Cambiati: `internal/web/salute.go` (`Dipendenze.Vendite`, `facciaWeb.vendite`, `registraVendite`),
  `internal/web/guscio.go` (titolo «Vendite»), `internal/web/statici/app.css` (cinque regole `vendite-…`),
  `cmd/gestrip/main.go` (`Vendite: vendite.Nuove(d)` in serve), `internal/db/filtro_cestino_test.go`,
  `tools/banco/dati_test.go` (`TestScenarioUtentiSuiDueDati`: i passi `/sales…` dei due scenari nuovi possono avere
  `atteso_dati`), `internal/web/ruoli_test.go` (due righe: `GET /sales` VEN-01 e `GET /sales/filtra` VEN-02, personale),
  `internal/web/guscio_test.go` (il menu ha «Vendite», `GET /sales` fra le rotte col guscio, tolta dalle rotte «in più»
  di `TestMenuCresceConLeRotte`), `internal/web/accesso_test.go` (`venditeFinte` nelle dipendenze di prova),
  `docs/SVILUPPO.md` (sezione «Vendite: il registro», regola del filtro), `docs/manuale/da-scrivere.md` (sezione della 148).

## Prove

`CGO_ENABLED=0 -tags nodynamic`. Tutti i dati inventati («Acquirente Prova», «Anello di prova»…).

- `internal/vendite/registro_test.go`: `TestRegistroVuoto`, `TestRegistroOrdine` (bozze davanti fra loro per id, poi
  anno e numero; una emessa e una bozza nel cestino non ci sono e non contano), `TestRegistroPagine` (31 vendite: 30 + 1,
  pagina 3 e 99 → 2, pagina 0 e −3 → 1, selezione stretta con le sue pagine), `TestRegistroRicerca` (20 casi: nome,
  descrizione, matricola, codice intero e a pezzi, maiuscole, «V-0-0000» e «V-0» niente, «%», «_», «oro_b», «a_ello»,
  «An%llo», `\`, una vendita nel cestino mai trovata), `TestRegistroFiltri` (13 casi: stati, stato in italiano o
  sconosciuto, canale esatto, estremi delle date inclusi, rovesciati, tutto insieme), `TestCodicePrezzoEtichette`,
  `TestModelloRicerca`.
- `internal/web/vendite_test.go`: `TestRegistroVenditeVuoto` (titolare e dipendente: titolo, modulo intero byte per
  byte, «0 vendite», «Nessuna vendita registrata.», niente pagine né «Nuova bozza», voce del menu),
  `TestRegistroVenditeRighe` (righe intere, HTML scappato, cestino escluso, nessun link senza la 149; con le rotte della
  149 e della 150 i link e «Nuova bozza» con i filtri), `TestRegistroVenditeFiltriDallIndirizzo` (valori del modulo,
  scelte selezionate, i due messaggi dell'elenco vuoto, «%» e «_», parametri non testo), `TestRegistroVenditePagine`
  (31 vendite: barre esatte, `/sales` senza «?» per la prima, «+2», pagine non valide, i filtri nei link, la pagina nei
  link delle righe e di «Nuova bozza»), `TestFiltraVendite` (nove moduli, per titolare e dipendente),
  `TestRegistroVenditeAccessoEGuasti` (senza accesso al login; database guasto e faccia senza vendite: 500).
- `internal/db`: `TestFiltroDelCestinoRiconosce` (casi delle vendite), `TestFiltroDelCestinoGuardaLeVendite`,
  `TestFiltroDelCestinoInOgniQuery` verde senza eccezioni nuove.
- Ruoli: `TestOgniRottaHaIlSuoPermesso`, `TestUnaVoceUnPermesso` e `TestRotteConGuscio` con le due righe nuove.
- Esito dei pacchetti e del check: sezione «Esito».

## Mutazioni

A mano con `to-be-deleted-after-use/slice-148/muta.py` (testo cambiato, test mirati dei pacchetti, file rimessi e impronte
SHA-256 confrontate alla fine: uguali). Log in `muta.log` e `muta-2.log`. **40 valide: 40 uccise, 0 equivalenti, 0 vive.**

- **Primo giro:** 39, di cui 2 vive e 1 che non compilava.
  - **R16** (stato con `LIKE` al posto di `=`) era **viva**: nuovi casi «stato maiuscolo» e «stato con il jolly» (e
    «canale con il jolly», R19 nuova), **uccise**.
  - **W3** (la pagina tolta dai campi del modulo in `/sales/filtra`) era **viva perché equivalente**: il codice tolto non
    serviva (`parametriRegistro(fl, 1)` ignora già la pagina). Tolto quel codice; W3 rifatta come «la pagina del modulo
    nell'indirizzo», **uccisa** (`filters[p]=4`).
  - **W4** non compilava (`unicode` non più usato): rifatta con un trim sbagliato, **uccisa**.
- **Uccise** (dominio): filtro del cestino tolto (R1, uccisa anche dal solo test statico: «2 query sulle buste o sulle
  vendite senza…»); ordine delle bozze (R2), dell'anno (R3), del numero (R4), dell'id (R5); 31 per pagina (R6); pagina
  non portata all'ultima (R7); escape di `%` (R8), `_` (R9), `\` (R10); codice anche per le bozze (R11); matricola non
  cercata (R12); codice senza le quattro cifre (R13); estremi delle date esclusi (R14, R15); stato e canale con `LIKE`
  (R16, R19); stato che non conta come filtro (R17); acquirente non cercato (R18); testo vuoto del prezzo preso per buono
  (V1); codice a tre cifre (V2); centesimi negativi mostrati (V3); etichetta di uno stato (V4).
- **Uccise** (pagina): `p=1` scritto (W1); «?» anche senza parametri (W2); la pagina nell'indirizzo del modulo (W3); niente
  trim dei filtri (W4); messaggi dell'elenco vuoto scambiati (W5); link delle righe senza la loro pagina (W6); stato non
  selezionato nel menu (W7); «Bozza» non scritto (W8); link alla scheda senza la sua rotta (W9); «Nuova bozza» senza la
  sua rotta (W10); faccia senza vendite non controllata (W11); canale letto da «stato» (W12); «‹ Precedente» dalla
  pagina 3 (W13); «Successiva ›» anche sull'ultima (W14); pagina dell'indirizzo ignorata (W15); guasto che disegna la
  pagina (W16).
- **Test statico** (S1): la regola senza `vendite` fa fallire `TestFiltroDelCestinoRiconosce` e
  `TestFiltroDelCestinoGuardaLeVendite`.

## Esito

- Pacchetti toccati (`internal/web`, `internal/db`, `internal/vendite`, `cmd/gestrip`, `tools/banco`): verdi
  (`to-be-deleted-after-use/slice-148/pacchetti.log`).
- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **rosso al primo giro** (`check.log`) per due cose:
  - `tools/banco` `TestScenarioUtentiSuiDueDati`: i passi dei due scenari nuovi con `atteso_dati` non erano nell'elenco
    del test; aggiunti (sopra, «File toccati»);
  - `internal/web` `TestStimaNegozioGuasto` («registro: non doveva esserci "=61"»): **non toccato dalla slice**, verde
    da solo cinque volte di fila (`-count=5`) e nel giro dopo; probabilmente un numero a caso del registro del processo
    che contiene «=61». Da mettere in lista come test instabile (non indagato).
- **Secondo giro: verde** (`check-2.log`): voci 353, chiuse 59, rosse 0, parziali 203, aperte 80, fuori v1 11; segreti e
  dati veri OK; senza `GESTRIP_BANCO_ESITO`.
- **Dopo le correzioni della revisione: verde** (`check-3.log`), stessi numeri; `TestStimaNegozioGuasto` verde.
- `-race` non lanciato: la slice non ha codice concorrente (due letture sul database di lettura).

## Correzioni dopo la revisione (03/12/2026)

La revisione indipendente del coordinatore ha trovato due cose, tutte e due corrette:

- **MEDIA, scenari del banco.** In 10 passi (`vendite-registro` passi 2, 3, 4, 9, 10, 11, 19, 20;
  `vendite-registro-dipendente` passi 2 e 3) `atteso` diceva `visibile:sale-1` «(assente)», ma `atteso_dati` dei dati
  sintetici cambiava solo contatore e messaggio. `attesePer` unisce chiave per chiave, quindi sui dati sintetici restava
  «riga assente» con la riga presente in tutte e due le app: 10 passi rossi. Tolta quell'attesa dai passi dove i dati
  sintetici mostrano la vendita (`visibile:sale-1` resta in `confronta`; i passi che non trovano niente con tutti e due i
  dati la tengono). Test nuovo `TestScenariVenditeAtteseCoerenti` (`tools/banco/dati_test.go`): per ogni dato, le attese
  unite non possono dire un contatore con vendite e la riga assente, né «0 vendite» e la riga presente. Rimesso il
  difetto in un passo, il test cade («vendite-registro[2] con i dati "sintetici-import": … non tornano»).
- **BASSA, regola del test statico.** `reRiferimentoBuste` non vedeva la tabella fra virgolette o apici inversi
  (`FROM "vendite"`, ``FROM `vendite` ``) né il join con la virgola (`FROM buste b, vendite v`). Ora la tabella può
  stare fra `"` o `` ` ``, e una regola in più (`reRiferimentoVirgola`) conta la tabella dopo una virgola, con l'alias
  facoltativo, seguita da un'altra virgola, da WHERE, da un JOIN o dalla fine del pezzo (non una colonna che si chiama
  così). Cinque casi nuovi in `TestFiltroDelCestinoRiconosce` (virgolette, apici, virgola con un filtro solo, virgola con
  due filtri, colonna «vendite»). Mutazioni: senza la regola della virgola, o con la vecchia regola senza virgolette, il
  test cade. Nessuna eccezione nuova nel codice di adesso.

## Scelte

1. **Pacchetto `internal/vendite`** separato da `internal/buste` (scelta tecnica 5): nessuno dei due importa l'altro,
   così la 158 può dare al cestino di `internal/buste` la famiglia «sale» senza un ciclo. Per le date il web usa
   `buste.DataISO` (il web importa già tutti e due); il dominio riceve i filtri già letti.
2. **La lettura dell'indirizzo sta nel web** (`filtriVendite`), come quella dello storico delle consegne e della home, con
   `testoPlug` (Plug) e `idPositivo`.
3. **Il modulo dei filtri è un GET a `/sales/filtra` con un 302**, invece di un GET diretto a `/sales`: così i vuoti
   spariscono dall'indirizzo e la pagina si azzera, come `address/1` (regola di VEN-02). Una rotta in più nella tabella
   dei permessi, del personale (la riga «evento filter»).
4. **Niente ricerca mentre si scrive** (`phx-debounce="200"` dello standalone): si preme «Filtra» (testo solo Go, come
   nello storico delle consegne). Un'aggiunta con JavaScript si può fare dopo, se Stefano la vuole.
5. **Link e «Nuova bozza» solo con le loro rotte**, per non mostrare link verso pagine che il Go non ha ancora (regola del
   menu). Il riquadro della vendita sotto il registro (`Nuova vendita` con il modulo vuoto della bozza) è della 150.
6. **Nessuna riga d'audit** per la lettura del registro, come lo standalone (VEN-01 non ne chiede; le pagine delle buste
   che la scrivono lo fanno perché lo fa lo standalone).

## Differenze dallo standalone

- **«Filtra»** e niente filtro mentre si scrive (sopra, scelta 4): testo e comportamento solo Go, nessun dato diverso.
- **Il riquadro sotto il registro non c'è** (la bozza vuota «Nuova vendita» con il suo modulo, che lo standalone mostra su
  `/sales`), né «Nuova bozza» né i link delle righe: arrivano con la 149 e la 150 (il registro è «in sola lettura» per il
  piano). Temporanea, non una D.
- **`/sales/filtra`** esiste solo nel Go: nello standalone quell'indirizzo è `/sales/:id` con un id illeggibile
  («Vendita non trovata.»). Nessuno lo scrive a mano; il banco non lo chiede allo standalone.
- **Markup:** la riga senza link è un `div` (nello standalone un `<a>`); le classi sono quelle del Go. Il testo visibile
  e gli id sono gli stessi.

## Domande aperte

1. **Filtrare mentre si scrive.** Lo standalone aggiorna il registro mentre si scrive nella ricerca (dopo 200 ms) e al
   cambio di un menu; il Go vuole «Filtra». **Raccomandazione:** tenere «Filtra» per ora (come lo storico delle
   consegne); se Stefano preferisce, una slice piccola con JavaScript che manda il modulo al cambio dei menu e delle date
   (non a ogni lettera). Nessuna D se si tiene così (il comportamento è un modulo come gli altri del Go); se il
   coordinatore la ritiene una differenza visibile, una D «filtri del registro con il pulsante Filtra».
2. **Il passo `solo_go` di `/sales/filtra` nel banco.** Non l'ho messo: un passo `solo_go` vuole una D approvata. Se il
   coordinatore vuole provarlo anche sul banco, serve una D (o va bene la sola prova Go, `TestFiltraVendite`).
   **Raccomandazione:** la sola prova Go.

**Risposte di Stefano (03/12/2026, tramite il coordinatore):** 1. «filtra ok»: si tiene «Filtra», registrata come
**D-140**; 2. basta la prova Go (`TestFiltraVendite`), nessun passo `solo_go` sul banco.

## Per il manuale

Sezione «Vendite: il registro (slice 148)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della 160): «Vendite» nel
menu per tutti; una riga per vendita con numero `V-2026-0001` o «Bozza», data, stato, prezzo, articolo, acquirente e
canale; prima le bozze, 30 per pagina; ricerca anche nel numero del documento e nella matricola, filtri stato, canale e
date con «Filtra»; «%» e «_» presi alla lettera; i due messaggi dell'elenco vuoto; le vendite nel cestino non ci sono.

## Banco

**Da fare dal coordinatore** (l'implementatore non lancia il banco). File pronti, non ancora girati:

- `bench/scenari/vendite-registro.json` (titolare, 21 passi) e `bench/scenari/vendite-registro-dipendente.json`
  (dipendente, 4 passi), con tutti e due i dati: senza dati (solo gli account) e con `sintetici-import` (`atteso_dati`).
- **Cosa confrontano**, sullo standalone e sul Go, su `/sales` con l'indirizzo scritto a mano (i filtri non hanno bisogno
  del modulo): codice, contatore `#register-total`, messaggio `#register-empty`, la riga `#sale-1` (testo visibile),
  la barra `#register-pages` (assente: c'è una vendita sola), le scelte dei due menu (`filters_stato`, `filters_canale`),
  nomi, tipi e valori dei campi `filters_…`, le etichette dei campi e le intestazioni della pagina; poi la ricerca
  (`V-2026-0001`, `v-2026-000`, `V-0-0000`, `%`, `_`, `Orologio_sintetico`, `SINT-0001`, `acquirente sintetico`), i filtri
  (stato emessa, bozza, «Emessa» in italiano, sconosciuto; canale `eBay`, `Vinted`, `ebay`; date incluse ed escluse; tutto
  insieme con spazi ai bordi che il modulo mostra tolti), date illeggibili e pagine non valide (`p=99`, `p=abc`).
- **Dati:** senza dati il registro è vuoto («Nessuna vendita registrata.» o «… per questi filtri.»); con
  `sintetici-import` c'è la vendita sintetica della 026 (`tools/banco/vendita.go`: 15/10/2026, eBay, «Orologio sintetico
  di prova», matricola `SINT-0001`, 120,50 €, «Acquirente Sintetico», emessa). Le vendite create dalla 150 si
  aggiungeranno qui quando ci saranno.
- **Ipotesi da verificare al primo giro:** la vendita sintetica ha l'id **1** nelle due app (`#sale-1`) e il numero
  **`V-2026-0001`** (l'anno della data di vendita, primo numero dell'anno: i dati sintetici non hanno altre vendite). Se il
  primo giro dice altro, si correggono le attese con i valori misurati dopo aver capito perché (il codice non cambia).
- **Differenze attese:** nessuna sui campi confrontati (il riquadro della bozza sotto il registro, «Nuova bozza» e il
  pulsante «Filtra» non sono fra i campi). Nessuna riga nuova in `bench/deviazioni.json`.
- **Come si lancia** (coordinatore, con il «memoria libera»): come gli altri giri HTTP, per esempio solo i due scenari
  nuovi con i dati sintetici (`banco su -dati sintetici-import`, poi `confronta` sugli scenari `vendite-registro*`, poi
  `banco giu`), e il giro intero prima del commit come sempre.

## Banco (03/12/2026)

- **s148a**: HTTP 95 scenari, 1404 passi, 0 inattese, 0 errori («BANCO VERDE» del livello HTTP); browser 42 scenari, 84
  viste, 6 inattese e 1 errore: 4 inattese e l'errore in `storico-correzioni` (desktop, fase «fine»), `500 GET
  /repairs/64` dello standalone dopo 5020 ms con `Database busy` sull'`INSERT` in `audit_events` (nota 8), più le 2 a
  catena già note in `anagrafica-artigiani[1]` («3 riparazioni» dello standalone contro «1» del Go).
- **s148b** (unico rigiro, identico): HTTP di nuovo verde (95 scenari, 1404 passi, 0 inattese); browser 4 inattese e 1
  errore, tutte di `storico-correzioni` (telefono, fase «fine»), `500 GET /repairs/90` dello standalone con `Database
  busy` (nota 8). Il banco resta rosso solo per la nota 8: **pubblicata per decisione di Stefano del 3/12** («pubblica»).
- In tutti e due i giri: **il Go mai 5xx**, nessuna differenza inattesa su `vendite-registro` (21 passi) e
  `vendite-registro-dipendente` (4 passi), con i dati `sintetici-import`; nessuna correzione agli scenari.
- Ipotesi confermate: la vendita sintetica ha l'id **1** nelle due app (`#sale-1` uguale nei due registri; nel Go la riga
  `vendite` ha id 1) e il numero **`V-2026-0001`** (`testo:V-2026-0001` presente nelle due app, la ricerca
  `cerca=V-2026-0001` dà «1 vendita»; nel Go anno 2026, numero 1).
- Copertura con l'esito del banco (s148b, dopo il «pubblica» di Stefano): `scripts/check` verde, voci 353: chiuse 243, rosse 0, parziali 19, aperte 80, fuori v1 11. Esiti grezzi in
  `to-be-deleted-after-use/slice-148/` (cancellati dopo il commit).
- Memoria minima ~28,9 GiB, guardia sotto 10 GB mai scattata; `banco giu` senza avanzi dopo ogni giro.
