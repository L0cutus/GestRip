# 158 — Il cestino delle vendite: spostamento, pagina e ripristino

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 158; rischio «una pagina che
  dimentica il cestino mostra una vendita buttata»). Lo standalone a `go-baseline`: `Trash.discard/4`, `Trash.restore/4`,
  `Trash.owner_only?/1`, `discarded(:sale)`, l'evento `trash` e il pulsante `#trash-sale` di `SalesLive`, l'evento `restore`
  e le righe di `TrashLive`, il filtro `deleted_at` di `Repo.prepare_query/3` su `Sale`.
- **Voci:** VEN-18 (spostamento, pagina e ripristino), **divisa** con la 159 (eliminazione definitiva): messa in
  `vociDivise` di `tools/copertura` con «spostamento, pagina e ripristino fatti (158), eliminazione definitiva nella 159».
- **D applicate:** **D-136** (risposta A: ripristino non riuscito, «Vendita non ripristinata.»/«Busta non ripristinata.» nel
  riquadro rosso degli errori; aggiorna la D-126), **D-137** (risposta C: numero davanti alla descrizione e stato in
  italiano nella pagina del cestino), **D-138** (risposta D, parte della 158: la frase sul QR nella domanda dello
  spostamento). Le righe nell'inventario (281–283) le ha scritte il coordinatore.
- **Dipendenze nuove:** nessuna. **Migrazioni:** nessuna. **Modelli:** implementatore Opus.
- **D del coordinatore (04/12/2026):** **D-155** (ripristino forgiato dal dipendente → `/` con il messaggio), **D-156**
  (vendita già nel cestino o assente → il registro con lo stesso messaggio).
- **Banco:** **s158a verde** (04/12/2026, vedi «Banco»).

## Cosa fa

### 1. Il dominio: `internal/buste/cestino_vendite.go`, `internal/buste/cestino_pagina.go`

Il cestino resta nelle buste (scelta tecnica 5 del piano: `buste` non importa `vendite`, e la pagina del cestino è già lì).

- **`SpostaVenditaNelCestino(ctx, id, contesto)`** è `Trash.discard(:sale, …)` dopo la regola dell'evento `trash`
  (`status != "draft"`). In una transazione di scrittura (BEGIN IMMEDIATE):
  1. la sola scrittura `UPDATE vendite SET cancellata_il = adesso, aggiornato_il = adesso WHERE id = ? AND cancellata_il IS
     NULL AND stato <> 'draft'` decide; le guardie su stato e cestino sono nella scrittura, quindi due spostamenti insieme
     ne fanno riuscire uno solo;
  2. se non ha preso la riga, una lettura (filtrata) dice il perché: bozza fuori dal cestino → `ErrVenditaInBozza`, tutto il
     resto (assente, già nel cestino, id < 1) → `ErrVenditaNonCestinabile`;
  3. `sale.trashed` (risorsa `sale`, id della vendita, esito `ok`, dati `{}`, come `"#{family}.#{verb}"` dello standalone);
  4. commit. Ogni errore (audit compreso, o senza autore) non scrive niente.
- **Famiglia `"sale"`** in `famiglieCestino` (`FamigliaVendite`): `SoloTitolare()` vero (`owner_only?(:sale)`),
  `Eliminabile()` **falso** fino alla 159; elenco `venditeNelCestino` (= `discarded(:sale)`: etichetta = descrizione,
  dettaglio = acquirente, stato com'è nel database, più anno e numero del documento per la D-137, ordine `cancellata_il
  DESC, id`); ripristino `UPDATE vendite SET cancellata_il = NULL, aggiornato_il = adesso WHERE id = ? AND cancellata_il IS
  NOT NULL` con `sale.restored` (lo stesso motore della 137, `RipristinaDalCestino`).
- Revisioni, foto, sigilli e revoche non si toccano: lo spostamento e il ripristino scrivono solo la riga di `vendite`
  (i trigger della 0009 e della 0027 restano come sono).

### 2. La pagina

- **Scheda** (`internal/web/vendita_cestino.go`, `vendita_scheda.go`, `pagine/vendite.html`): «🗑 Sposta nel cestino»
  (`#trash-sale`) solo per il titolare e solo su una vendita non in bozza, dopo le azioni della bozza e prima del modulo
  della chiusura (l'ordine dello standalone); `data-confirm` = «Spostare questa vendita nel cestino? Resta recuperabile.
  Finché resta nel cestino il QR del pacco non apre la garanzia.» (D-138); l'azione porta i filtri del registro.
- **`POST /sales/{id}/cestino`** con `azioneDelTitolare`: il dipendente (anche con modulo forgiato e il suo CSRF) torna alla
  scheda con «Operazione riservata al titolare.»; senza CSRF 403, senza accesso `/login`. Esiti:
  - riuscita → il registro con i filtri e «Vendita spostata nel cestino.»;
  - bozza → la scheda con «Operazione riservata al titolare.» (l'evento dello standalone manda a `owner_denied/1`);
  - assente, già nel cestino, id malformato → il registro con «Vendita non spostata nel cestino.»;
  - guasto → la scheda con «Vendita non spostata nel cestino.» e «vendita non spostata nel cestino» nel registro
    dell'applicazione.
- **Pagina `/cestino`** (`internal/web/cestino_pagina.go`): la riga «Vendita» con `V-AAAA-NNNN · descrizione` (D-137;
  senza numero la sola descrizione), acquirente, stato in italiano con `vendite.EtichettaStato` (D-137), data, giorni,
  «Finestra scaduta»; «↩ Ripristina» solo al titolare; **mai «Elimina definitivamente» per una vendita** e la rotta
  `POST /cestino/sale/{id}/elimina` non c'è (404) finché la famiglia non è `Eliminabile` (159).
- **Ripristino** `POST /cestino/sale/{id}/ripristina`: rotta `soloTitolare` (il dipendente va a `/` con «Operazione
  riservata al titolare.»); riuscita «Ripristinato.»; rifiuti e guasti tornano a `/cestino` con «Vendita non
  ripristinata.» nel riquadro rosso degli errori (**D-136**; per le buste «Busta non ripristinata.», che prima stava nel
  flash di «Ripristinato.», D-126). `tipiCestino` ha cartellino e messaggio per famiglia.
- `docs/SVILUPPO.md`: sezione nuova «Vendite: il cestino…» e la D-136 nella sezione della pagina del cestino.

### 3. Il banco (scritto, non lanciato)

- Browser **`vendite-cestino`** (`tools/banco/browser/banco.mjs`, `bench/browser/vendite-cestino.json`), in
  `SUL_GO_CON_INDIRIZZO` (sul Go emette solo il Go con l'indirizzo pubblico, D-145), **anno 2020** (contatore solo suo).
  Sul vuoto solo `/sales/nuova` senza pulsante. Con i dati: bozza «Anello banco 158 <vista>» senza pulsante, emissione,
  seconda pagina della scheda, spostamento (domanda, messaggio), secondo tocco dalla seconda pagina («Vendita non spostata
  nel cestino.»), ricerca vuota e scheda «Vendita non trovata.», la riga di `/cestino` (tipo, etichetta, dettaglio,
  stato, giorni, ripristina, niente elimina), il dipendente (riga senza «↩ Ripristina», scheda non trovata), il
  ripristino («Ripristinato.»), la vendita di nuovo nel registro con il pulsante, i conti del registro (`sale.issued`,
  `sale.trashed`, `sale.restored` = 1). **Alla fine la vendita è fuori dal cestino**, emessa come quelle degli altri
  scenari: lo scenario «cestino» legge `#trash-empty`.
- Deviazioni in `bench/deviazioni.json`: D-138 su `sposta.finestra` e `di-nuovo.finestra`, D-137 su `cestino.etichetta`,
  `cestino.stato`, `dipendente.etichetta`, `dipendente.stato`, nelle due viste (12 righe).
- `tools/banco/browser_test.go`: inventario, attese, ramo «sul vuoto», deviazioni attese, `TestScenariSulGoConIndirizzo`.
- Nessuno scenario HTTP nuovo (vedi «Limiti»).

## Inventario delle query e delle rotte che leggono vendite, revisioni o foto

Ogni riga: dove, cosa legge o scrive, come esclude il cestino, quale test lo prova con una vendita nel cestino.
`TestFiltroDelCestinoInOgniQuery` (internal/db) controlla in più che ogni query su `vendite` scriva `cancellata_il IS NULL`
o abbia un'eccezione motivata. `TestVenditaNelCestinoSparisceOvunque` (internal/vendite) fa lo spostamento **vero** e poi
chiama ogni funzione qui sotto.

| Dove | Funzione / rotta | Filtro | Test con la vendita nel cestino |
|---|---|---|---|
| `vendite/registro.go:94` | `Registro` (GET `/sales`, conto e righe) | `v.cancellata_il IS NULL` nel WHERE comune | `TestVenditaNelCestinoSparisceOvunque` (tre filtri), `TestCestinoVenditaSpostaERipristina` (registro e ricerca) |
| `vendite/scheda.go:89` (+ `:100` revisioni, foto) | `Dettaglio` (GET `/sales/{id}` e ogni ridisegno della scheda) | vendita `v.cancellata_il IS NULL`, revisioni lette solo dopo | idem («Vendita non trovata.» per titolare e dipendente) |
| `vendite/foto.go:74` (`statoVendita`) poi `:100–112` | `FotoVisibili`, `LeggiFotoPersonale` (GET `/sales/{id}/photos/{pos}`), `FotoAllegata`, `RimuoviFoto` | la vendita prima di foto e revisioni | `TestVenditaNelCestinoSparisceOvunque` (foto negata con riga «denied», allega e rimuovi rifiutate) |
| `vendite/documento.go:101–105` (+ `:176` ricontrollo nella stessa transazione) | `DocumentoCortesia` (POST `/sales/{id}/document.pdf`, 157) | `v.cancellata_il IS NULL` nella JOIN | `TestVenditaNelCestinoSparisceOvunque` (revisioni 1 e 2 col token giusto), `TestCestinoVenditaSpostaERipristina` (404 unico, nessun `sale.pdf_generated`); già `TestDocumentoCortesiaRifiuti`/`Ricontrollo` (157) |
| `vendite/revoca.go:61`, `:86` | `Revoca` (POST `/sales/{id}/revoca`, 155) | `v.cancellata_il IS NULL` nella JOIN | `TestVenditaNelCestinoSparisceOvunque` (revisioni 1 e 2: `ErrRevocaNonConsentita`, niente scritto); già il caso «moved to the trash meanwhile» della 155 |
| `vendite/chiusura.go:157` | `Chiudi` (POST `/sales/{id}/chiudi`, 154) | `AND cancellata_il IS NULL` nella scrittura | `TestVenditaNelCestinoSparisceOvunque` |
| `vendite/chiusura.go:187` | `Riapri` (POST `/sales/{id}/riapri`, 154) | idem | idem (chiusa nel cestino: `ErrNonChiusa`; dopo il ripristino si riapre) |
| `vendite/correzione.go:148` (+ `:70` revisione corrente dopo) | `Correggi` (POST `/sales/{id}/correggi`, 153) | idem | idem |
| `vendite/emissione.go:212`, `:284` | `Emetti` (POST `/sales/{id}/emetti`, 152) e il controllo della revisione precedente | idem | idem |
| `vendite/bozza.go:608`, `:647`, `:672` | lettura della bozza, `ModificaBozza`, `EliminaBozza` (150) | idem | idem |
| `vendite/bozza.go:572` | `CreaBozza` | (inserimento: nessuna vendita da escludere) | — |
| `buste/cestino_vendite.go:54` | `SpostaVenditaNelCestino` | `cancellata_il IS NULL` nella scrittura | `TestSpostaVenditaNelCestino*`, `TestCestinoVenditeConcorrenza` |
| `buste/cestino_vendite.go:96` | lettura del rifiuto | `cancellata_il IS NULL` | `TestSpostaVenditaNelCestinoBozzaGiaButtata` |
| `buste/cestino_vendite.go:113` | `venditeNelCestino` (GET `/cestino`) | `IS NOT NULL` (eccezione nel controllo, con il motivo) | `TestSpostaVenditaNelCestino`, `TestCestinoBusteEVenditeInsieme` |
| `buste/cestino_vendite.go:58` | ripristino (POST `/cestino/sale/{id}/ripristina`) | `IS NOT NULL` (eccezione, con il motivo) | `TestRipristinaVenditaDalCestino`, `TestCestinoVenditaRipristinoRifiuti` |

Fuori da `internal/vendite` e `internal/buste` nessun pacchetto legge `vendite` (cercato con grep su `FROM`/`JOIN`/`UPDATE`):
l'import scrive soltanto; la pagina pubblica `/w/…` non c'è ancora (T4.13: lì il filtro servirà, vedi «Ipotesi»). Le rotte
web delle vendite passano tutte da queste funzioni (`f.vendite.Registro`, `Dettaglio` ×7, `CreaBozza`, `ModificaBozza`,
`EliminaBozza`, `FotoAllegata`, `RimuoviFoto`, `LeggiFotoPersonale`, `Emetti`, `Correggi`, `Chiudi`, `Riapri`, `Revoca`,
`DocumentoCortesia`).

## File toccati

- Nuovi: `internal/buste/cestino_vendite.go`, `internal/buste/cestino_vendite_test.go`, `internal/web/vendita_cestino.go`,
  `internal/web/vendita_cestino_test.go`, `internal/vendite/cestino_test.go`, `bench/browser/vendite-cestino.json`, questa
  ricevuta.
- Modificati: `internal/buste/cestino_pagina.go` (+ test), `internal/web/cestino_pagina.go` (+ test), `internal/web/vendite.go`,
  `internal/web/vendita_scheda.go` (+ test), `internal/web/nuova.go`, `internal/web/nuova_test.go`, `internal/web/ruoli_test.go`,
  `internal/web/pagine/vendite.html`, `internal/db/filtro_cestino_test.go`, `tools/copertura/copertura.go` (+ test),
  `tools/banco/browser/banco.mjs`, `tools/banco/browser_test.go`, `bench/deviazioni.json`, `docs/SVILUPPO.md`.

## Prove

- **Dominio buste** (`cestino_vendite_test.go`): `TestSpostaVenditaNelCestino` (emessa e chiusa: solo i due segni cambiano,
  audit esatto, voci della pagina con anno e numero; bozza `ErrVenditaInBozza`; già nel cestino, 0, −1, assente
  `ErrVenditaNonCestinabile`; i rifiuti non cambiano niente), `…BozzaGiaButtata`, `…TuttoONiente` (senza autore, audit
  guasto, errore prima del commit), `TestRipristinaVenditaDalCestino`, `TestRipristinaVenditaTuttoONiente`,
  `TestCestinoBusteEVenditeInsieme` (le due famiglie nella stessa pagina, il ripristino di una famiglia non prende la riga
  dell'altra), **`TestCestinoVenditeConcorrenza`** (10 spostamenti insieme → 1 riuscito e 1 riga d'audit; 20 giri di
  spostamento contro ripristino: stato finale coerente con le righe d'audit).
- **Dominio vendite** (`cestino_test.go`): `TestVenditaNelCestinoSparisceOvunque` (vedi l'inventario).
- **Pagina** (`vendita_cestino_test.go`): `TestCestinoVenditaPulsante`, `TestCestinoVenditaSpostaERipristina`,
  `TestCestinoVenditaRifiuti` (dipendente forgiato con il suo CSRF, senza e con CSRF falso, senza accesso, bozza, già nel
  cestino, assente, id malformati, guasto), `TestCestinoVenditaRipristinoRifiuti` (dipendente forgiato, senza CSRF, fuori
  dal cestino, assente, id malformati, guasto). Aggiornati `TestSchedaVenditaCompleta`, i test della pagina del cestino
  (D-136), `TestTipiCestinoPerOgniFamiglia`, `TestFamiglieCestino`, la tabella dei permessi (evento trash e restore della
  vendita), le eccezioni del filtro.
- `-race` (`CGO_ENABLED=1 -tags nodynamic -run …`): vedi «Esito».

## Mutazioni

33 mutazioni (script `mutazioni.py` e log nei temporanei `slice-158/`), file rimessi con le impronte uguali:
**30 uccise, 2 vive equivalenti, 1 non valida**.
- **Non valida:** la prima versione della mutazione «senza la guardia dello stato» ha colpito il commento in testa al file
  (stesso testo); rifatta sulla costante SQL (`stato <> '` + statoVenditaBozza + `'`): **uccisa** (dominio e pagina).
- **Uccise:** guardia del cestino nello spostamento, `n != 1`, ramo bozza e ramo «assente» del rifiuto, audit ignorato,
  `provaPrimaDelCommit` saltato, elenco senza filtro, etichetta e dettaglio scambiati, ripristino senza guardia, famiglia
  non solo del titolare, famiglia eliminabile; pulsante anche al dipendente o anche sulla bozza, riuscita verso la scheda,
  bozza con l'altro messaggio, «assente» verso la scheda, guasto senza riga nel registro, guasto verso il registro, azione
  senza filtri, id malformato senza filtri, rotta senza `azioneDelTitolare`, etichetta senza numero, stato non tradotto,
  «Elimina definitivamente» per le vendite, rotta dell'eliminazione registrata, ripristino non `soloTitolare`, messaggio
  della busta per la vendita, separatore, condizione del numero rovesciata.
- **Equivalenti:**
  - **`id < 1` tolto:** l'UPDATE non prende niente, la lettura del rifiuto non trova la riga → lo stesso
    `ErrVenditaNonCestinabile`; il controllo risparmia una transazione.
  - **ordine `cancellata_il` ASC in `venditeNelCestino`:** la pagina riordina tutte le voci con `sort.SliceStable` sulla data
    del cestino; a pari data resta l'ordine per id, uguale nelle due versioni.

## Esito

- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** (uscita 0; gofmt, vet, staticcheck, errcheck, build,
  test; copertura: voci 353, chiuse 61, rosse 0, parziali 221, aperte 60, fuori v1 11; segreti e dati veri OK). Rispetto alla
  157 una chiusa in meno e una parziale in più: è **VEN-18**, che un test della bozza (`vendita_bozza_test.go`) già segnava e
  che ora è in `vociDivise` fino alla 159.
- `-race` (`CGO_ENABLED=1 -tags nodynamic -run 'Cestino|Concorr|Ripristin'`) su `buste`, `web` e `vendite`: verdi.

## Differenze dallo standalone (tutte fra le domande)

1. **Titolare su una bozza** (solo con un modulo forgiato: il pulsante non c'è): «Operazione riservata al titolare.» come
   l'evento dello standalone (che manda a `owner_denied/1` ogni `trash` che non passa il suo `if`). Tenuto, senza D.
2. **Vendita già nel cestino o assente (D-156):** il Go torna al registro con «Vendita non spostata nel cestino.»; lo
   standalone resta sulla scheda che ha in memoria con lo stesso messaggio (nel Go la scheda di una vendita nel cestino non
   si apre). Nel banco il messaggio (riquadro rosso) è lo stesso; il percorso dopo il secondo tocco non si confronta.
3. **Dipendente che forgia il ripristino di una vendita (D-155):** il Go va a `/` con «Operazione riservata al titolare.»
   (rotta `soloTitolare`, come l'eliminazione della 140); lo standalone ignora l'evento in silenzio.
4. **«Elimina definitivamente» per una vendita a finestra scaduta:** lo standalone lo mostra già; il Go no fino alla 159.
5. **Classe del pulsante:** `pulsante-cestino` (quella del cestino della busta) invece di `btn`: solo stile.

## Decisioni applicate (04/12/2026)

- Domande 1, 5–8 tenute come proposte; separatore « · » confermato da Stefano il 04/12/2026 («sì va bene», annotato nella D-137); D-155 e D-156 citate nel
  codice (`vendita_cestino.go`, `cestino_pagina.go`), nei test e in `docs/SVILUPPO.md`; D-136 su D-126 confermata.

## Correzioni dopo la revisione (04/12/2026)

- **B1 — figlie delle vendite nel controllo statico.** In `internal/db/filtro_cestino_test.go` il conto dei pezzi SQL ha
  anche le tabelle figlie delle vendite (`tabelleFiglie`: `revisioni_vendite`, `foto_revisioni_vendite`, `foto_vendite`,
  `sigilli_revisioni_vendite`, `revoche_revisioni_vendite`, dopo FROM/JOIN/UPDATE/DELETE FROM, non INSERT INTO). Un pezzo
  che le tocca senza la vendita con `cancellata_il IS NULL` nello stesso pezzo è un errore di
  **`TestFiltroDelCestinoNelleFiglie`**, a meno che non stia in `eccezioniFiglieCestino` con il numero esatto e il motivo.
  Le 9 eccezioni (10 pezzi) sono tutte query che vengono **dopo** la lettura filtrata della vendita nella stessa
  transazione (`motivoVenditaGiaLetta`): `Correggi` (copia delle foto), `leggiRevisioneCorrente`, `leggiDocumento`
  (revisione corrente), `Emetti` (copia delle foto), `RimuoviFoto`, `queryFotoBozza`/`queryFotoRev`, `fotoPerStato`,
  `scriviRevoca` (conto delle revoche), `dettaglio` (revisioni). `TestFiltroDelCestinoRiconosce` ha sette casi nuovi
  (figlia sola per impronta, DELETE con le virgolette, figlia con la vendita senza filtro, figlia con la JOIN filtrata,
  INSERT, nome simile, concatenazione). Le **figlie delle buste** restano fuori: decine di query le leggono per id di una
  busta già letta (il motivo `motivoGiaLetta` della 136) e un elenco così non direbbe niente di nuovo. La raccolta degli
  orfani dei media (`internal/media/pulizia.go`) costruisce la query con `Sprintf`: il test non la vede (limite noto della
  136), ed è giusto che tenga anche le foto delle vendite nel cestino. `docs/PIANO.md`, riga della T4.13: «la /w/ deve
  escludere le vendite nel cestino (D-138)».
- **B2:** `buste.StatoVenditaBozza` esportata (solo per il test) e legata a `vendite.StatoBozza` da
  `TestStatoBozzaUgualeNeiDuePacchetti` (internal/web, che importa tutti e due).
- **B3:** il guasto dello spostamento scrive nel registro dell'applicazione la sola riga fissa «vendita non spostata nel
  cestino», senza causa né attributi (come il ripristino della 137); `TestCestinoVenditaRifiuti` controlla che la riga
  finisca col solo messaggio.
- **Mutazioni dopo la revisione** (`mutazioni2.py`, log `mutazioni2.log` e `mutazioni2b.log`): **13 valide, 12 uccise,
  1 equivalente, 0 non valide**, file rimessi con le impronte uguali. Uccise: una query nuova sulla sola
  `revisioni_vendite` per impronta in `scheda.go` (la mutazione chiesta), la JOIN filtrata tolta dalla revoca,
  un'eccezione con la chiave sbagliata, `revisioni_vendite` tolta dalle figlie, il controllo solo sulla JOIN mancante, la
  regex anche su INSERT INTO, la regex senza il confine, il controllo spento, `StatoVenditaBozza` cambiata, la causa nel
  registro; e due che al primo giro erano vive e sono state uccise rafforzando i test: le figlie non sommate nelle
  concatenazioni (caso `figliaConcatenata`) e l'id nella riga del registro (controllo della riga fissa). Equivalente:
  `figlieSenzaFiltro` senza `c.rif == 0` (un pezzo senza riferimenti alla vendita non può avere il filtro).
- `scripts/check` verde (`check2.log`); `-race` (`-run 'Cestino|Concorr|Ripristin|StatoBozza'`) su buste, web e vendite
  verde.

## Ipotesi da confermare al banco

1. Sul Go con l'indirizzo pubblico il contatore del 2020 è libero e la vista desktop gira prima della telefono (le
   deviazioni D-137 nominano `V-2020-0001` e `V-2020-0002`), come per la 155 (V-2022-0001/0002).
2. Nello standalone, dopo lo spostamento, la pagina mostra «Vendita spostata nel cestino.» (flash info) e la ricerca del
   registro non trova più la vendita; la scheda aperta di nuovo dà «Vendita non trovata.» con il percorso `/sales`.
3. Nello standalone il secondo tocco dalla seconda pagina mostra «Vendita non spostata nel cestino.» nel riquadro errori
   (`Trash.discard` su una riga già cestinata dà `{:error, …}`).
4. La riga della pagina del cestino dello standalone ha il dettaglio «Acquirente Banco 158 <vista>» e lo stato `issued`
   (D-137: il Go «Emessa»), giorni 30, il dipendente senza «↩ Ripristina» ma con la riga.
5. Il ripristino nello standalone scrive `sale.restored` e la vendita torna nella ricerca con il pulsante.
6. Gli altri scenari non vedono la vendita della 158 nel cestino (alla fine è fuori); nel registro resta una vendita
   emessa in più per vista, come per gli scenari 152–157.

## Banco (04/12/2026)

Con il «memoria libera» del coordinatore (28 GB, nessuna istanza grgo, Strata spento). Binari statici in
`to-be-deleted-after-use/slice-158/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati `sintetici-import`, `sg
docker`; guardia della memoria ogni 5 s (`guardia.sh`), **mai scattata**, minimo disponibile ~26,7 GiB (28 004 908 kB).

- **s158a:** HTTP 111 scenari, 1509 passi, **0 inattese, 0 errori**; browser 50 scenari, 100 viste, 77 attese, **0
  inattese, 0 da decidere, 0 errori**: **BANCO VERDE** al primo giro. `vendite-cestino` verde nelle due viste, con le 12
  differenze attese D-137 e D-138 e nient'altro. Ipotesi 1–6 tutte confermate. Nessun «Database busy» né «database is
  locked» nel log (nessuna nota 8).
- **Copertura con l'esito** (`GESTRIP_BANCO_ESITO`, prima di `banco giu`, `check3.log`): voci 353, chiuse **264**, rosse 0,
  parziali **18**, aperte 60, fuori v1 11; segreti e dati veri OK. Rispetto alla 157 (265/17) VEN-18 passa da chiusa a
  parziale (`vociDivise`, fino alla 159); VEN-26 resta parziale.
- `banco giu`: «AVANZI: nessuno», nessun container `grgo-*`, guardia fermata. Esito in
  `to-be-deleted-after-use/slice-158/esito-s158a.json`, log in `esegui-s158a.log`.

## Per il manuale

- Il titolare ha «🗑 Sposta nel cestino» sulla scheda di una vendita emessa o chiusa (non sulle bozze). La domanda avvisa
  che finché la vendita resta nel cestino il QR del pacco non apre la garanzia.
- Una vendita nel cestino sparisce dal registro, dalla ricerca e dalla stampa del documento; la scheda non si apre.
- Nella pagina «🗑 Cestino» le vendite compaiono come «Vendita», con il numero V-AAAA-NNNN davanti all'articolo e lo stato
  in italiano; solo il titolare può ripristinarle con «↩ Ripristina».
- Se un ripristino non riesce, il messaggio («Vendita non ripristinata.» o «Busta non ripristinata.») compare nel
  riquadro rosso degli errori.

## Limiti

- **Niente scenario HTTP nuovo:** il browser copre pulsante, domanda, pagina e ripristino nelle due app; uno HTTP in sola
  lettura sulla vendita sintetica `/sales/1` direbbe solo che il pulsante c'è (con la domanda in deviazione D-138). Se il
  coordinatore lo vuole, si aggiunge.
- La pagina pubblica `/w/…` (T4.13) dovrà filtrare il cestino: la D-138 lo promette («il QR del pacco non apre la
  garanzia»), ma oggi la pagina non esiste.
- Niente eliminazione definitiva (159).

## LSP

gopls non usato: fanno fede `go vet` e `scripts/check`, verdi.
