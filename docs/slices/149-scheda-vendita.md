# 149 — Scheda di una vendita in sola lettura

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 149; scelte tecniche 4 e 5).
  Lo standalone a `go-baseline`: `SalesLive` (`sales_live.ex`: `handle_params :show`, `show_sale/2`, `buyer_address/1`,
  `status_label/1` e il riquadro della vendita di `render/1`), `OnlineSales.get_sale/1` (`online_sales.ex:85`),
  `Id.positive/1`, `Clock.stamp/1`, `back_bar/1` (`core_components.ex`), `sales_live_test.exs` («a sale has its own
  address…», «opening a row keeps the register…», «the detail of a closed sale still prints…»). D: **D-141** (ritorno con i
  filtri dopo «Vendita non trovata.») e **D-140** estesa (filtrare dalla scheda chiude la vendita aperta), decise da
  Stefano il 03/12/2026 dopo la revisione.
- **Voci:** VEN-03 (dettaglio vendita con indirizzo proprio). Resta **parziale** per la griglia delle foto (151); VEN-02
  ha ora il pezzo «aprire una riga conserva i filtri e la barra "indietro" li riporta» (manca «Nuova bozza», 150).
  **Dipendenze nuove:** nessuna. **Migrazioni:** nessuna.
- **Modelli:** implementatore Opus.
- **Banco:** **verde** al primo giro (s149a, 03/12/2026): scenari nuovi `vendite-scheda` e `vendite-scheda-dipendente`,
  sotto «Banco» e «Banco (03/12/2026)».

## Cosa fa

### 1. Il dominio: `Vendite.Dettaglio` (`internal/vendite/scheda.go`)

- `Dettaglio(ctx, id)` è `get_sale/1` per un id già letto: la vendita **fuori dal cestino** (`v.cancellata_il IS NULL`)
  con le colonne della riga del registro e quelle della scheda (matricola, mesi di garanzia, indirizzo, CAP, città,
  provincia, email, telefono, identificativo fiscale, note interne, data e motivo della chiusura), più le revisioni con
  la loro revoca (`preload revisions: :revocation`), nell'ordine del numero di revisione e poi dell'id. Sul database di
  lettura, senza scrivere niente. Vendita che non c'è o nel cestino: `ErrVenditaNonTrovata`; un altro errore resta un
  errore (500).
- `Scheda.RigaIndirizzo()` è `buyer_address/1`: via, CAP, città e provincia che ci sono e non sono vuoti, separati da uno
  spazio; la riga si mostra solo se via **o** città non sono NULL (anche vuote), come il `:if` dello standalone.
- Il metodo si chiama **`Dettaglio`**, non `Scheda`: `TestLetturaSenzaAuditSoloDaiChiamantiNoti` (`internal/web`, slice
  037b) conta ogni chiamata `.Scheda(ctx, id)` come la lettura senza audit della busta, e con quel nome cadeva.

### 2. La pagina `GET /sales/{id}` (`internal/web/vendita_scheda.go`, `pagine/vendite.html`)

- `rottaConGuscio`, **personale** (titolare e dipendente: live_session `:authenticated`). Come lo standalone è la **stessa
  pagina del registro** (scelta tecnica 4), titolo «Vendite · Laboratorio»:
  - in cima la barra «← Indietro» (`<nav class="gs-back-bar"><a id="sale-back" class="gs-back-btn">`, `back_bar/1`),
    verso `/sales` con i filtri e la pagina **mostrata** (`SaleIndex.query(@filters)`: la pagina portata dentro i
    limiti, quindi `?p=7` su un registro di una pagina torna a `/sales`);
  - poi il registro con i filtri dell'indirizzo, come su `/sales` (le righe portano gli stessi filtri);
  - sotto, la sezione della vendita: `<h2>` con lo stato («Emessa»…), il riquadro `#sale-detail` con, nell'ordine dello
    standalone: `#sale-detail-code` (codice o «Bozza non emessa»), `#sale-detail-status` («Emessa · 2026-10-15 ·
    eBay»), `#sale-detail-item`, `#sale-detail-serial` («Matricola: …»), `#sale-detail-price` («Prezzo: …», il testo
    importato prima dei centesimi, `price_display/2`), `#sale-detail-warranty-months` («Garanzia: N mesi»),
    `#sale-detail-buyer`, `#sale-detail-address`, `#sale-detail-email`, `#sale-detail-phone`, `#sale-detail-fiscal-id`,
    `#sale-detail-notes` («Note interne: …»), `#sale-detail-closure` («data: motivo»);
  - poi `#sale-revisions`, un `<ol>` con un `<li id="revision-<id>">` per revisione: «Revisione N · data · articolo»
    e, sotto una revisione revocata, «Link revocato il gg/mm/aaaa hh:mm · motivo» (`Clock.stamp/1`, ora di Roma).
- **Righe facoltative come lo standalone:** il suo `:if` guarda `nil`, quindi un testo vuoto disegna la riga («Matricola:
  » vuota, «Note interne: »), un NULL no. Il prezzo solo se `price_display/2` dà qualcosa.
- **Non trovata** (`show_sale/2`): un id che non è un intero positivo (`idPositivo`, come `Id.positive/1`: «abc», «0»,
  «-1», «1.5», «1e2», « 3», un numero troppo grande; «+3» vale 3), una vendita che non c'è, una vendita **nel cestino**
  (emessa o bozza): 302 al registro con «Vendita non trovata.» nel riquadro degli errori, una volta sola, **con i filtri
  dell'indirizzo** (e la pagina come scritta, **D-141**). Guasto del database (vendita o registro) e faccia senza vendite: 500.
- Nessuna riga d'audit, come lo standalone.

### 3. Il registro della 148

- **Ogni riga è un link alla sua scheda** con i filtri e la pagina (`selection/1`): tolto il ramo `div` e il controllo
  `haRotta` per la scheda, che con la rotta registrata nello stesso `registraVendite` sarebbe sempre vero (una mutazione
  lì sarebbe stata equivalente). «Nuova bozza» resta dietro `haRotta` fino alla 150.
- La costruzione del registro è uscita in `datiRegistroVendite` (usata da `/sales` e da `/sales/{id}`), con la selezione
  dei link (`selezione`) tenuta nei dati per la barra «← Indietro».

## File toccati

- Nuovi: `internal/vendite/scheda.go`, `internal/vendite/scheda_test.go`, `internal/web/vendita_scheda.go`,
  `internal/web/vendita_scheda_test.go`, `bench/scenari/vendite-scheda.json`, `bench/scenari/vendite-scheda-dipendente.json`,
  questa ricevuta.
- Cambiati: `internal/web/vendite.go` (interfaccia `Vendite` con `Dettaglio`, rotta della scheda, `datiRegistroVendite`,
  righe sempre link), `internal/web/pagine/vendite.html` (barra «← Indietro», righe link, sezione della vendita),
  `internal/web/statici/app.css` (sei regole `vendita-…`), `internal/web/vendite_test.go` (`venditeFinte` e
  `venditeGuaste` con `Dettaglio`, `conRotteVendita` solo con la 150, righe come link),
  `internal/web/ruoli_test.go` (riga `GET /sales/{id}` VEN-03, personale), `internal/web/guscio_test.go` (`GET
  /sales/{id}` fra le rotte col guscio), `tools/banco/dati_test.go` (i due scenari nuovi possono avere `atteso_dati`;
  test nuovo `TestScenariSchedaVenditaAtteseCoerenti`), `docs/SVILUPPO.md` (sezione «Vendite: la scheda», link del
  registro), `docs/manuale/da-scrivere.md` (sezione della 149), `docs/domande-aperte.md` (voce 23, `TestStimaNegozioGuasto`).

## Prove

`CGO_ENABLED=0 -tags nodynamic`. Tutti i dati inventati («Acquirente Uno», «Orologio inventato», `example.test`…).

- `internal/vendite/scheda_test.go`: `TestSchedaCompleta` (tutti i campi, il prezzo testo prima dei centesimi, due
  revisioni scritte fuori ordine e una di un'altra vendita, la revoca con motivo e ora), `TestSchedaBozza` (tutti i
  facoltativi nil, nessuna revisione), `TestSchedaNonTrovata` (cestino emessa con revisione e bozza, 999, 0, −1; poi
  ripristinata si apre), `TestSchedaGuasti` (ora della revoca illeggibile, tabella delle revoche o colonna che mancano:
  errore, mai «non trovata»), `TestRigaIndirizzo` (otto casi, vuoti compresi).
- `internal/web/vendita_scheda_test.go`: `TestSchedaVenditaCompleta` (titolare e dipendente: barra, registro, sezione
  intera byte per byte con l'HTML scappato e la revoca alle 10:05 di Roma; filtri e pagina oltre l'ultima nella barra e
  nelle righe; vendita aperta anche fuori dal registro filtrato; «+id»; la pagina 2 nella barra con 33 vendite),
  `TestSchedaVenditaRigheFacoltative` (bozza senza niente, testi vuoti che disegnano la riga, indirizzo con il solo CAP,
  con la sola città, prezzo dai centesimi con il testo importato vuoto, chiusura di un'annullata),
  `TestSchedaVenditaNonTrovata` (dieci id per titolare e dipendente: 302 a `/sales`, messaggio una volta; i filtri e la
  pagina nell'indirizzo del ritorno), `TestSchedaVenditaAccessoEGuasti` (senza accesso al login; vendita guasta,
  registro guasto, faccia senza vendite: 500; le vendite finte delle altre prove: non trovata).
- `internal/web/vendite_test.go` della 148 adattato: le righe sono link anche senza la rotta della 150.
- Ruoli e guscio: `TestOgniRottaHaIlSuoPermesso`, `TestRotteConGuscio` con la riga nuova.
- `tools/banco`: `TestScenarioUtentiSuiDueDati` e `TestScenariSchedaVenditaAtteseCoerenti` (con un 302 ogni attesa sulla
  scheda dice «(assente)»; con un 200 la Location è vuota, c'è il codice `V-2026-0001` e «(assente)» solo per i campi che
  la vendita sintetica non ha). Rimesso a mano il difetto della 148 in uno scenario (tolte dalle attese dei dati
  sintetici la Location vuota e il codice), il test cade con tre messaggi; rimesso il file, verde.

## Mutazioni

A mano con `to-be-deleted-after-use/slice-149/muta.py` (testo cambiato, test mirati: `./internal/vendite` per il dominio,
`./internal/web -run Vendit` per la pagina; file rimessi e impronte SHA-256 confrontate alla fine: uguali). Log in
`muta.log` e `muta-2.log`. **40 valide: 39 uccise, 1 equivalente, 0 vive.**

- **Primo giro:** 40, di cui 3 che non compilavano e 3 vive.
  - **D9** (`righe.Err()` ignorato) era **viva**: nessuna prova faceva cadere la lettura a metà. Nuovo caso in
    `TestSchedaGuasti`: al posto della tabella delle revoche una vista che per la seconda revisione chiama `json()` su un
    testo che non è JSON (errore durante il passo, non nella `Scan`). **Uccisa.**
  - **W9** (il guasto della vendita non va al 500) era **viva**: il guasto finto rompeva anche il registro, e il 500
    arrivava da lì. Nuove vendite finte `venditeSchedaGuasta` (registro buono, vendita guasta). **Uccisa.**
  - **T1** (`{{with .Matricola}}…{{.}}` scritto come `{{if .Matricola}}…{{.Matricola}}`) è **equivalente**: `html/template`
    stampa il valore puntato da un `*string`, quindi l'uscita è la stessa byte per byte.
  - **D6**, **W5**, **W14** non compilavano (import non più usati, campo ripetuto): rifatte (`sql.ErrConnDone` al posto di
    `sql.ErrNoRows`; l'ora in UTC tenendo l'import; le note prese dalla matricola), **uccise**.
- **Uccise** (dominio, `scheda.go`): filtro del cestino tolto (D1); revisioni per id (D2) o a scendere (D3); `JOIN` al
  posto di `LEFT JOIN` (D4); revisioni di altre vendite (D5); «non trovata» non riconosciuta (D6); revoca mai letta (D7);
  ora della revoca illeggibile ignorata (D8); errore a metà delle revisioni ignorato (D9); testo vuoto nella riga
  dell'indirizzo (D10); separatore «, » (D11); riga solo con la via (D12) o solo se non vuota (D13); errore della query
  delle revisioni ignorato (D14); CAP e città scambiati (D15); telefono e identificativo fiscale scambiati (D16).
- **Uccise** (pagina, `vendita_scheda.go` e `vendite.go`): «Bozza» al posto di «Bozza non emessa» (W1); data e canale
  scambiati (W2); riga dell'indirizzo sempre (W3); «data motivo» senza i due punti (W4); ora della revoca in UTC (W5); id
  illeggibile che apre una scheda vuota (W6); ritorno senza filtri (W7) o senza la pagina (W8); guasto della vendita non
  al 500 (W9); guasto del registro che disegna la pagina (W10); barra senza filtri (W11); faccia senza vendite non
  controllata (W12); revoca senza il motivo (W13); note dalla matricola (W14); telefono dall'email (W15); «+id» rifiutato
  (W16); selezione non tenuta per la barra (V1); righe del registro senza filtri (V2).
- **Uccise** (template): barra legata a un altro campo (T2); riga della revoca tolta (T3); «Prezzo:» anche senza prezzo
  (T4); chiusura tolta (T5); titolo della sezione col codice invece dello stato (T6).

## Esito

- Pacchetti toccati (`internal/vendite`, `internal/web`, `internal/db`, `cmd/gestrip`, `tools/banco`): al primo giro
  `internal/web` cadeva in `TestLetturaSenzaAuditSoloDaiChiamantiNoti` («chiamante non ammesso della lettura senza
  audit: internal/web.schedaVendita», `pacchetti.log`): il metodo del dominio si chiamava `Scheda`. Rinominato in
  `Dettaglio` (sopra, «Cosa fa» 1), poi verdi.
- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde al primo giro** (`check.log`): voci 353, chiuse 59, rosse 0,
  parziali 204, aperte 79, fuori v1 11 (VEN-03 da aperta a parziale); segreti e dati veri OK; senza
  `GESTRIP_BANCO_ESITO`. `TestStimaNegozioGuasto` (voce 23) verde.
- `-race` non lanciato: la slice non ha codice concorrente (due letture sul database di lettura).

## Scelte

1. **Una pagina sola** (scelta tecnica 4): la scheda è la pagina del registro con la vendita sotto, come lo standalone, non
   una pagina a parte. Il template è lo stesso (`vendite`), con due blocchi in più che compaiono solo sulla scheda.
2. **Il ritorno della vendita non trovata tiene i filtri** (riga 149 del piano: «"Vendita non trovata." e ritorno al
   registro con i filtri»). Lo standalone torna a `/sales` senza filtri (`push_navigate(to: ~p"/sales")`, e l'inventario
   VEN-03 dice «ritorno a `/sales`»). Ho seguito il piano approvato; senza filtri nell'indirizzo il risultato è lo stesso
   dello standalone. Vedi «Differenze» e la domanda 1 (**D-141**).
3. **Il metodo del dominio è `Dettaglio`** per non cadere nel test statico delle letture della busta senza audit (sopra).
4. **Le revoche nell'elenco delle revisioni** si mostrano già (riga rossa «Link revocato il …»), anche se la revoca è della
   155: sono dati che l'import porta e che lo standalone mostra a tutti in sola lettura. Il modulo «Revoca link» no.
5. **Due letture separate** (vendita, poi revisioni) senza una transazione di lettura, come il resto del codice: le
   revisioni si aggiungono soltanto, quindi il caso peggiore è una revisione nuova in più nell'elenco.
6. **Registro letto dopo la vendita:** prima `Dettaglio` (per decidere fra pagina e ritorno), poi il registro; un registro
   guasto con la vendita trovata è il 500, non una pagina a metà.

## Differenze dallo standalone

- **Ritorno con i filtri** su «Vendita non trovata.» (scelta 2): lo standalone va a `/sales`, il Go a `/sales?<filtri>`.
  Visibile solo se l'indirizzo aveva dei filtri. **D-141.**
- **Il modulo dei filtri dalla scheda** porta al registro senza la vendita aperta: nello standalone il `push_patch` a
  `/sales?…` lascia la vendita aperta sotto (la selezione resta, «narrowing the register must not throw away the sale
  open below it»), finché non si ricarica la pagina. Nel Go `/sales/filtra` va a `/sales?…` e la vendita sparisce. Le
  pagine «‹ Precedente / Successiva ›» invece fanno la stessa cosa nelle due app (`navigate` a `/sales?…`). **D-140**
  (estesa).
- **`GET /sales/` con la barra finale** (dalla 148, non della 149): 404 nel Go, il registro nello standalone. In lista
  come voce 24 di `docs/domande-aperte.md`, non corretto.
- **Mancano per ora** sulla scheda: la griglia delle foto `#staff-photos` (151), i moduli della bozza e della correzione
  (150, 153), «Emetti dati salvati» ed «Elimina bozza» (150, 152), «🗑 Sposta nel cestino» (158), la chiusura (154), la
  riapertura (154), il modulo del PDF (157), i moduli «Revoca link» dentro le revisioni (155). Temporanee, non D.
- **`/sales/nuova`** fino alla 150 dà «Vendita non trovata.» (nello standalone è la bozza nuova); nessun link ci porta.
- **Markup:** classi del Go; testi visibili, id e struttura (`nav` della barra, `h2`, `p` del riquadro, `ol`/`li`) come lo
  standalone. Il `<section>` non ha id (nemmeno nello standalone).

## Domande aperte

1. **Ritorno della vendita non trovata con o senza filtri.** Il piano dice «ritorno al registro con i filtri», lo
   standalone e l'inventario tornano a `/sales` puliti. Raccomandazione: tenere i filtri e scriverlo come D.
2. **Il modulo dei filtri dalla scheda chiude la vendita** (seconda differenza). Raccomandazione: lasciarlo così,
   dentro la D-140.

**Risposte di Stefano (03/12/2026, tramite il coordinatore), come raccomandato:** 1. si tiene il ritorno con i filtri,
registrato come **D-141**; 2. si tiene così, aggiunto alla **D-140**. Il passo del banco con i filtri e senza dati resta
senza la Location (la differenza è quella della D-141).

**Fuori slice:** `GET /sales/` con la barra finale (voce 24 di `docs/domande-aperte.md`, dalla 148).

## Correzioni dopo la revisione (03/12/2026)

Nessun difetto alto né medio. **BASSA:** il commento di `TestSchedaVenditaAccessoEGuasti` diceva «con la pagina
ricordata» ma il test guardava solo `/login`. Ora il test entra dopo il rifiuto e controlla il ritorno a
`/sales/<id>?stato=issued` (ACC-02, `richiedeAccesso`).

## Per il manuale

Sezione «Vendite: la scheda di una vendita (slice 149)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della
160): la riga del registro apre la vendita sotto il registro, con il suo indirizzo; cosa mostra il riquadro; l'elenco
delle revisioni con «Link revocato il …»; «← Indietro» con gli stessi filtri e la stessa pagina; «Vendita non trovata.».

## Banco

**Da fare dal coordinatore** (l'implementatore non lancia il banco). File pronti, non ancora girati, scritti da
`to-be-deleted-after-use/slice-149/genera_scenari.py`:

- `bench/scenari/vendite-scheda.json` (titolare, 16 passi) e `bench/scenari/vendite-scheda-dipendente.json` (dipendente,
  5 passi), con tutti e due i dati: senza dati (solo gli account) e con `sintetici-import` (`atteso_dati`).
- **Cosa confrontano**, sullo standalone e sul Go:
  - `/sales` e `/sales?stato=issued`: l'`href` della riga `#sale-1` (`/sales/1`, `/sales/1?stato=issued`);
  - `/sales/1`, `/sales/1?cerca=+sintetico+&stato=issued&p=3` e `/sales/%2B1`: codice, Location, «← Indietro» e il
    suo `href` (`/sales`, `/sales?cerca=sintetico&stato=issued`), contatore e riga del registro, il riquadro
    `#sale-detail` intero e ogni `#sale-detail-…`, la riga «Revisione 1 · 2026-10-15 · Orologio sintetico di prova»
    (`testo:`); per il dipendente anche `#sale-revisions` intero (il titolare nello standalone ha dentro il modulo
    «Revoca link», che il Go non ha ancora: per lui solo il `testo:`);
  - non trovata: `/sales/999999`, `/sales/non-un-numero`, `/sales/0`, `/sales/-1`, `/sales/1.5` → 302 a `/sales`; poi
    `/sales` con «Vendita non trovata.» presente una volta e assente alla pagina dopo (l'ultimo passo consuma il messaggio, così lo scenario finisce pulito).
- **Dati:** senza dati ogni `/sales/1` è il 302 (nessuna vendita); con `sintetici-import` la vendita sintetica della 026
  (`tools/banco/vendita.go`): emessa, `V-2026-0001`, 15/10/2026, eBay, «Orologio sintetico di prova», `SINT-0001`,
  120,50 €, **12 mesi**, «Acquirente Sintetico», `acquirente@example.invalid`, città «Paese di Prova» (riga
  dell'indirizzo «Paese di Prova»), senza telefono, identificativo fiscale, note e chiusura; una revisione.
- **Il passo con i filtri e senza dati** non confronta la Location: lo standalone va a `/sales`, il Go a
  `/sales?cerca=sintetico&stato=issued&p=3` (differenza della domanda 1). Se la D viene approvata si può aggiungere un
  passo con la Location e una riga in `bench/deviazioni.json`; se si sceglie lo standalone, il passo si riscrive con la
  Location `/sales`.
- **Ipotesi da verificare al primo giro:** id **1** e numero `V-2026-0001` (confermati dal banco della 148); la riga
  della revisione con la data **2026-10-15** e l'articolo uguale alla vendita; `internal_notes` NULL nello standalone (la
  bozza è creata senza note: Ecto lascia nil); il 302 di LiveView alla prima richiesta (render senza connessione) con
  Location `/sales` e il messaggio nel flash. Se il primo giro dice altro, si correggono le attese con i valori misurati
  dopo aver capito perché.
- **Differenze attese:** nessuna sui campi confrontati. Nessuna riga nuova in `bench/deviazioni.json`.
- **Come si lancia** (coordinatore, con il «memoria libera»): come per la 148, solo gli scenari `vendite-scheda*` con i
  dati sintetici (`banco su -dati sintetici-import`, `confronta` sugli scenari nuovi, `banco giu`), poi il giro intero
  prima del commit.

## Banco (03/12/2026)

- **s149a** (binari statici in `to-be-deleted-after-use/slice-149/banco-bin/`, immagine `gestrip-standalone:fab-225`,
  dati `sintetici-import`): HTTP **97 scenari, 1425 passi, 0 inattese, 0 errori** («BANCO VERDE»); browser **42 scenari,
  84 viste, 0 inattese, 0 da decidere, 0 errori** («BANCO BROWSER VERDE»). Nessun rigiro: la nota 8 non è comparsa
  (nessun `Database busy` nel log dello standalone).
- `vendite-scheda` (16 passi) e `vendite-scheda-dipendente` (5 passi) verdi al primo giro, senza correzioni agli
  scenari; verdi anche `vendite-registro` e `vendite-registro-dipendente` con le righe ora link.
- **Il Go mai 5xx** (log del container: 200, 201, 302, 400, 403, 404, 410, 415, 422, 429).
- **Ipotesi confermate** (le attese valgono per tutte e due le app): vendita sintetica id 1, `V-2026-0001`, «Emessa ·
  2026-10-15 · eBay», «Matricola: SINT-0001», «Prezzo: 120,50 €», «Garanzia: 12 mesi», riga dell'indirizzo «Paese di
  Prova», email presente, telefono, identificativo fiscale, note e chiusura assenti (note NULL anche nello standalone);
  «Revisione 1 · 2026-10-15 · Orologio sintetico di prova»; `/sales/%2B1` apre la vendita 1; il 302 della prima
  richiesta di LiveView a `/sales` con «Vendita non trovata.» alla pagina dopo, una volta sola.
- Copertura con l'esito del banco (s149a, `GESTRIP_BANCO_ESITO`, prima di `banco giu`): `scripts/check` verde, voci 353:
  chiuse 247, rosse 0, parziali 16, aperte 79, fuori v1 11 (`check-banco.log`). Log del giro in
  `to-be-deleted-after-use/slice-149/` (cancellati dopo il commit); la cartella dell'istanza l'ha tolta `banco giu`.
- Memoria minima disponibile **~28,2 GiB** (guardia sotto 10 GB, controllo ogni 5 s, mai scattata); `banco giu` senza
  avanzi (`docker ps -a` senza container `grgo-*`).
