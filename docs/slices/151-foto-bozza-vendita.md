# 151 — Foto della bozza di una vendita: caricamento, rimozione e lettura per il personale

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 151; rischio «Foto della bozza
  contro foto della revisione»; scelte tecniche 4 e 5; risposta B: le foto sono di tutto il personale). Lo standalone a
  `go-baseline`: `SalePhotos` (`sale_photos.ex`: `attach/3`, `remove/3`, `list_draft/1`, `list_revision/1`, `visible/2`,
  `read_staff/4`, `authorized/4`, `record/6`), `SalePhotoController.show/2`, `OnlineSales.get_current_revision/1` e
  `current_revision/2`, `copy_draft_photos/4` (l'emissione copia, non sposta), `SalesLive` (`allow_upload(:photo, …)` di
  `mount/3`, eventi `validate-photo`, `save-photo`, `remove-photo`, `staff_photos/1`, la griglia `#staff-photos` e il modulo
  `#photo-form` di `render/1`), `RepairLive.upload_error/1` (per la D proposta), `MediaStore.normalize/1`, `image_type/1`,
  `image_extension/1`, `max_input_bytes/0`, i test `sale_photos_test.exs` e `sales_live_test.exs` («staff attaches a validated
  photo to a saved draft», «an issued sale's grid draws the sealed revision…»). Inventario VEN-08, VEN-09, VEN-10.
- **Voci:** VEN-08 (caricamento), VEN-09 (rimozione), VEN-10 (lettura per il personale); VEN-03 ha ora la griglia delle
  foto (era rimasta parziale per questo). **Dipendenze nuove:** nessuna. **Migrazioni:** nessuna.
- **Modelli:** implementatore Opus.
- **Banco:** **verde** (s151b, 03/12/2026, giro completo con i binari finali): scenari HTTP nuovi `vendite-foto` e
  `vendite-foto-dipendente`, scenario browser nuovo `vendite-foto-bozza`, sotto «Banco (03/12/2026)».

## Cosa fa

### 1. Il dominio: `internal/vendite/foto.go`

- **Una regola sola per le foto che si vedono** (`fotoPerStato`, `visible/2` con `:staff`): di una **bozza** le righe di
  `foto_vendite`; di una vendita **emessa o chiusa** le foto della **revisione corrente** (`current_revision/2`: la revisione
  con il numero più alto **che ha il sigillo**), mai quelle della bozza, che l'emissione copia e lascia nella tabella; senza
  una revisione sigillata nessuna foto (lo standalone chiude: `:denied`). La usano tutte e due le facce: `FotoVisibili`,
  `Scheda.Foto` (riempita da `Dettaglio`, così la griglia è la stessa risposta della rotta dei byte) e la lettura.
- `FotoAllegata(ctx, id, percorso, contesto)` è `attach/3`:
  - prima, fuori da ogni lucchetto (come `MediaStore.normalize/1`), il file del caricamento si legge senza seguire un link
    (`media.ApriInLettura`, al più 25 MiB + 1 byte) e si **normalizza** con il `Normalizzatore` (in serve
    `imaging.Lavoratore`, il processo figlio delle buste): JPEG di base senza metadati, raddrizzato, lato massimo e
    qualità di `imaging.Normalizza`. **È il formato che il Go dà già alle foto delle buste** e quello dello standalone
    dalla sua slice 191 (VEN-08 dice «salvata in JPEG»): nessuna scelta nuova;
  - poi con il **lucchetto dell'archivio** (`ConLucchetto`, quello della pulizia dei media) e in **una transazione**: la
    vendita fuori dal cestino (`ErrVenditaNonTrovata`) e in bozza (`ErrNonInBozza`), la **prima posizione libera** fra 1 e
    6 (`primaLibera`, `Enum.find(1..6, …)`; tutte prese: `ErrTroppeFoto`), il file nell'archivio per SHA-256
    (`SalvaConLucchetto`, solo dopo questi controlli: la settima foto non scrive file), la riga di `foto_vendite`
    («photo» con l'estensione dei byte, il tipo dei byte, i byte, l'impronta BLOB come la D-42, l'ora del negozio in UTC)
    e la riga d'audit `sale.photo_added` con `{"position": N}` (attore, nessun ip né user agent, come il contesto
    `%{actor: email}` di `SalesLive`). Se la riga d'audit non si scrive niente si registra (il file resta orfano alla
    pulizia, come nello standalone).
- `RimuoviFoto(ctx, id, posizione, contesto)` è `remove/3`: nella transazione la vendita in bozza, la foto alla posizione
  **scritta come la scrive `to_string/1`** («1»; «01», «+1», « 1», «1.0» non la trovano: `ErrFotoNonTrovata`), `DELETE`
  della sola riga e `sale.photo_removed` con la posizione. **Il file resta** (vedi sotto, «File orfani»).
- `LeggiFotoPersonale(ctx, id, posizione, contesto)` è `read_staff/4`: la foto autorizzata si legge **fuori da ogni
  transazione** (come lo standalone, che non tiene il database mentre legge fino a 16 MiB), poi **una riga
  `sale.staff_photo_viewed` per ogni lettura**, «ok» con i byte o «denied» con nil (vendita che non c'è o nel cestino,
  posizione che non c'è o scritta diversa, file guasto), risorsa `sale`, id della vendita, dati `{}`. **Se la riga non si
  scrive: un errore e niente byte** (D-100). Il tipo è quello dei byte (`media.TipoImmagine`, `image_type/1` a un
  argomento: JPEG, PNG, WebP o `application/octet-stream`), non quello della riga.
- `ConFoto(archivio, normalizzatore)`: senza (una faccia senza media) caricamento e lettura sono `ErrSenzaArchivio`.
  `cmd/gestrip` le dà lo stesso archivio e lo stesso processo delle immagini delle buste (`mediaServe.vendite`).

### 2. La pagina (`internal/web/vendita_foto.go`, `vendita_scheda.go`, `pagine/vendite.html`)

- **La griglia `#staff-photos`** sotto il riquadro di **ogni vendita salvata** (anche emessa o chiusa; non sulla vendita
  nuova): una cella per foto con `<img src="/sales/{id}/photos/{posizione}" alt="Foto articolo N">` e, **solo per una
  bozza**, «Rimuovi foto N» (un modulo POST con il token e la conferma «Rimuovere la foto dalla bozza?», data-confirm di
  `app.js`). Due colonne, tre dal telefono largo in su, foto quadrate ritagliate (`grid-cols-2 sm:grid-cols-3`,
  `aspect-square object-cover` dello standalone).
- **Il modulo `#photo-form`**, solo su una bozza, dopo il modulo della bozza: «Foto salvate: N / 6», «Una foto per
  caricamento, JPEG/PNG/WebP, massimo 25 MiB. I metadati vengono rimossi.», il campo file `photo` con `accept=".jpg,.jpeg,.png,.webp"`,
  senza `multiple` (`max_entries: 1`) e con `aria-label="Foto articolo"`, gli errori del caricamento sotto il campo e
  «Salva foto», **spento con sei foto**. È un modulo multipart vero con il token in testa (funziona senza JavaScript).
- **`POST /sales/{id}/foto`** (`rottaConFile`, personale; corpo al più 25 MiB + 1 MiB) è `save-photo`: il corpo si legge
  come quello delle foto della busta (`riceviUna` di `foto_scheda.go`, nella cartella privata dei caricamenti, tolta sempre)
  con le regole di `allow_upload(:photo)`: la **prima voce** del campo `photo` si misura (oltre 25 MiB: `too_large`) e si
  guarda il formato (estensione o tipo dichiarato, come `accepted?/2`: altrimenti `not_accepted`); le voci in più si
  leggono senza tenerle (`too_many_files`); un file in un altro campo è il 400, un corpo oltre il limite senza una
  violazione già vista il 413. Poi:
  - gli errori di LiveView vanno sotto il campo della **scheda di quella vendita**, una volta (sessione: `ErroriFoto` con
    il campo nuovo `ErroriFotoVendita`, tolti da qualunque pagina come quelli della busta), con le frasi della D-144
    («Una foto per volta.», «Formato non supportato.», «Foto oltre il limite di 25 MiB.»; prima quella del caricamento,
    poi quelle delle voci, come `upload_errors/1` e `/2`). **Con uno di questi errori niente si salva e non c'è un
    messaggio in alto** (lo standalone non manda il modulo; misurato sul banco s151a2);
  - con la foto salvata, 302 alla scheda con i filtri del registro e «Foto salvata.»;
  - senza (nessuna voce, immagine non valida, la settima, la vendita non più in bozza, un guasto): «Foto rifiutata:
    massimo sei immagini valide, solo su bozza salvata.» nel riquadro rosso, sulla scheda; **sul registro** se la vendita
    non c'è, è nel cestino o l'id non si legge (come la 150, scelta 5). Nel registro dell'applicazione solo i guasti veri
    («foto della vendita non salvata», «… non elaborata adesso» con la causa), mai nomi di file o chiavi.
- **`POST /sales/{id}/foto/{posizione}/rimuovi`** (personale) è `remove-photo`: riuscita, la scheda con i filtri **senza
  messaggio** (lo standalone ridisegna solo la griglia); altrimenti «Rimozione non consentita.» nel riquadro rosso (sul
  registro se la vendita non c'è).
- **`GET /sales/{id}/photos/{posizione}`** (`f.rotta`, personale: niente guscio, sono byte) è `SalePhotoController.show/2`:
  `Cache-Control: no-store` e `Referrer-Policy: no-referrer` su ogni risposta; un id che non è un intero positivo è il 404
  **senza riga** (`Id.positive/1` viene prima di `read_staff/4`); il resto passa da `LeggiFotoPersonale`: 200 con il tipo
  dei byte, o il 404 «Foto non disponibile» **senza Content-Type** (`fotoNonDisponibile`, tolta da `paginaFoto` delle
  buste e usata da tutte e due); se la riga d'audit non si scrive la pagina d'errore 500 senza byte (D-100, come le foto
  delle buste; lo standalone dà il 404). Niente miniature: lo standalone non ne ha per le vendite.

### 3. File orfani

- La foto tolta dalla bozza lascia il file nell'archivio, come lo standalone e come «Elimina foto» delle buste: lo
  raccoglie la **raccolta degli orfani** della 144 dopo un backup verificato.
- **Le tabelle delle foto delle vendite sono già fra i riferimenti**: `media.Riferimenti` ha `foto_vendite.chiave` e
  `foto_revisioni_vendite.chiave` (righe 4 e 5 della tabella della ricevuta 144; `TestRiferimentiCopronoLoSchema` le
  controlla). Quindi un file che la bozza non usa più ma una revisione sì (stesso indirizzo di contenuto) **non è mai
  orfano**: `TestRimuoviFotoFileDiUnaRevisione` lo prova con `media.Usata`. Nessun cambio alla 144.
- `EliminaBozza` (150) toglie le righe con `ON DELETE CASCADE`: i file vanno agli orfani nello stesso modo (scelta 9 della
  150, confermata qui).

## File toccati

- Nuovi: `internal/vendite/foto.go`, `internal/vendite/foto_test.go`, `internal/web/vendita_foto.go`,
  `internal/web/vendita_foto_test.go`, `bench/scenari/vendite-foto.json`, `bench/scenari/vendite-foto-dipendente.json`,
  `bench/browser/vendite-foto-bozza.json`, questa ricevuta.
- Cambiati: `internal/vendite/vendite.go` (archivio e normalizzatore in `Vendite`), `internal/vendite/scheda.go`
  (`Scheda.Foto` in `Dettaglio`), `internal/web/vendite.go` (interfaccia `Vendite` con le tre azioni delle foto, `datiVendite`
  con `Foto` e `CaricaFoto`, le rotte), `internal/web/vendita_scheda.go` (`conFotoDellaScheda`), `internal/web/foto.go`
  (`fotoNonDisponibile` tolta da `paginaFoto`, uguale), `internal/web/foto_scheda.go` (azzera `ErroriFotoVendita`, correzione 4),
  `bench/deviazioni.json` (quattro righe D-144), `internal/web/sessione.go` (`ErroriFotoVendita`),
  `internal/web/accesso.go` (lo toglie con gli altri errori delle foto), `internal/web/pagine/vendite.html` (griglia e
  modulo), `internal/web/statici/app.css` (le regole `vendita-foto…`), `internal/web/vendite_test.go` (i finti con le tre
  azioni), `internal/web/vendita_scheda_test.go` (la griglia vuota nelle schede attese), `internal/web/ruoli_test.go` (tre
  righe), `internal/web/sicurezza_test.go` (`no-referrer` della rotta nuova), `cmd/gestrip/main.go` (`mediaServe.vendite`),
  `tools/banco/browser/banco.mjs` (`venditeFoto`), `tools/banco/browser_test.go` (voci, attese e vuoto di
  `vendite-foto-bozza`), `tools/banco/dati_test.go` (`atteso_dati` ammessi per `vendite-foto*`,
  `TestScenariFotoVenditaAtteseCoerenti`), `docs/SVILUPPO.md` (sezione «Vendite: le foto»), `docs/manuale/da-scrivere.md`
  (sezione della 151), `to-be-deleted-after-use/README.md`.

## Prove

`CGO_ENABLED=0 -tags nodynamic`. Le immagini si fanno nei test (PNG di 2×2 pixel di un colore, byte inventati): nessuna
foto vera.

- `internal/vendite/foto_test.go`:
  - `TestFotoAllegataSeiPosizioni` (sei foto alle posizioni 1–6, JPEG «photo.jpg», chiave = SHA-256 dei byte salvati,
    impronta, byte, ora; le sei righe `sale.photo_added` con la posizione; la **settima** `ErrTroppeFoto` senza riga, file
    né audit);
  - `TestFotoAllegataPrimaPosizioneLibera` (tolte la 2 e la 5, le nuove vanno alla 2 poi alla 5, poi la settima no; le
    foto di un'altra bozza non contano);
  - `TestFotoAllegataRifiuti` (emessa e chiusa `ErrNonInBozza`; cestino, assente e id 0 `ErrVenditaNonTrovata`; SVG, byte a
    caso e file vuoto `imaging.ErrImmagine`; file che manca e **link** `ErrFileCaricamento`; il figlio che non ce la fa;
    senza archivio o normalizzatore; niente scritto);
  - `TestFotoSenzaAuditNienteCambia` (caricamento e rimozione annullati; il file del caricamento fallito resta orfano);
  - `TestRimuoviFoto` (nove posizioni scritte male o assenti, emessa, cestino, assente: niente tolto né audit; la
    rimozione buona con la sua riga, la foto non si legge più, il file resta e non è più usato);
  - `TestRimuoviFotoFileDiUnaRevisione` (il file tolto dalla bozza ma usato da una revisione resta «usato»; le due tabelle
    fra i `media.Riferimenti`);
  - `TestFotoDiUnaVenditaEmessaSoloDellaRevisione` (**il rischio della slice**: una vendita emessa con tre foto della bozza
    ancora nella tabella e tre revisioni, la 1 e la 2 sigillate con foto diverse, la 3 aperta con altre; una chiusa; una
    emessa senza sigillo: i byte e la griglia, anche quella della scheda, sono **solo** della revisione corrente; la
    posizione che ha solo la bozza è negata; nessuna rimozione da un'emessa);
  - `TestLeggiFotoPersonale` (tipi dai byte JPEG, PNG e senza firma; sei posizioni negate, cestino e assente; le righe
    «ok {}»/«denied {}» una per lettura, con il solo attore, senza ip né user agent; senza archivio);
  - `TestLeggiFotoPersonaleSenzaAuditNienteByte` (D-100: riga che non si scrive = errore senza byte, per una foto data e
    per una negata; database guasto = errore senza riga);
  - `TestFotoVisibiliVuoteENonTrovate`.
- `internal/web/vendita_foto_test.go`:
  - `TestFotoVenditaGrigliaEModulo` (titolare e dipendente: la griglia vuota e il modulo del caricamento **byte per byte**,
    con i filtri nell'azione e dopo il modulo della bozza; niente su `/sales/nuova` e `/sales`; due celle con «Rimuovi foto
    N»; «Salva foto» spento con sei foto);
  - `TestFotoVenditaEmessaSoloDellaRevisione` (la scheda e i byte di un'emessa: la foto della revisione, mai quella della
    bozza, senza «Rimuovi» né caricamento);
  - `TestCaricaFotoVendita` (titolare e dipendente: 302 con i filtri, «Foto salvata.» una volta, contatore e cella, la riga
    «photo.jpg» image/jpeg, l'audit con l'attore, la foto servita come JPEG; i caricamenti vuoti);
  - `TestCaricaFotoVenditaRifiuti` (14 casi in fila sulla stessa bozza: nessun file, campo vuoto, GIF, testo, oltre 25 MiB,
    non un'immagine, due con la prima GIF: rifiutati; solo l'estensione buona e solo il tipo buono: salvati; due file: la
    prima salvata con `too_many_files`; la seconda oltre il limite; quinta, sesta, **settima** rifiutata; gli errori sotto
    il campo nell'ordine e una volta sola; gli errori di una vendita non vanno su un'altra; **un file solo oltre il limite
    del corpo** dà `too_large`, non il 413; nessun rifiuto nel registro dell'applicazione);
  - `TestCaricaFotoVenditaNonBozza` (emessa e chiusa: la scheda con il rifiuto e senza modulo; cestino, 999, 0, «abc»: il
    registro con i filtri; niente scritto, niente nel registro);
  - `TestCaricaFotoVenditaForgiatiEGuasti` (un file in un altro campo 400, senza token 403, senza accesso al login; il
    figlio che non ce la fa, un'immagine rifiutata, un errore qualsiasi: il messaggio, e nel registro solo i guasti, mai il
    nome del file; l'audit rotto: niente foto e la riga nel registro);
  - `TestCaricaFotoVenditaOltreIlLimiteClienteFermo` (un client fermo dopo il limite del corpo ha il ritorno alla scheda
    entro il tempo del pezzo, come la busta nella 118b);
  - `TestRimuoviFotoVendita` (titolare e dipendente: quattro posizioni sbagliate, la rimozione buona senza messaggio con la
    riga d'audit, senza token 403; emessa sulla scheda, cestino/assente/«abc» sul registro; nessun rifiuto nel registro);
  - `TestRottaFotoVendita` (titolare e dipendente: tipi PNG e senza firma, intestazioni, i byte; cinque 404 senza tipo con
    la riga «denied»; tre id illeggibili senza riga; le righe «ok» con il solo attore, anche con un User-Agent);
  - `TestRottaFotoVenditaSenzaAudit` (D-100: 500 senza byte; vendite guaste e assenti: 500 sulla lettura, i messaggi
    sulle azioni, le righe nel registro).
- Adattate: `TestSchedaVenditaCompleta` e `TestSchedaVenditaRigheFacoltative` (la griglia vuota),
  `TestOgniRottaHaIlSuoPermesso` (tre righe), `TestIntestazioniDiSicurezzaSuOgniRotta` (`no-referrer` anche qui).
- `tools/banco`: `TestScenariBrowserDelRepo` con `vendite-foto-bozza`; `TestScenariFotoVenditaAtteseCoerenti` (nuovo).

## Mutazioni

A mano con `to-be-deleted-after-use/slice-151/muta.py` (testo cambiato, test mirati: `./internal/vendite` per il dominio,
`./internal/web -run 'FotoVendit|OltreIlLimiteClienteFermo|RottaFotoVendita|RimuoviFotoVendita|CaricaFotoVendita|SchedaVendita|OgniRotta|IntestazioniDiSicurezza'`
per la pagina e il modello; file rimessi e impronte SHA-256 confrontate alla fine: uguali). Log `muta-1.log` e `muta-2.log`.
**71 valide: 70 uccise, 1 equivalente, 0 vive.**

- **Primo giro:** 71, nessuna che non compilava, 2 non uccise.
  - **W35** (la scadenza di lettura tolta anche con il corpo interrotto oltre il limite) era **viva**: nuovo
    `TestCaricaFotoVenditaOltreIlLimiteClienteFermo` (come `TestCaricamentoOltreIlLimiteClienteFermo` della busta, 118b:
    un client fermo dopo il limite ha la risposta entro il tempo del pezzo). **Uccisa** (`muta-2.log`).
  - **D7** (`ORDER BY posizione` tolto dall'elenco delle foto della bozza) è **equivalente**: la query filtra per
    `vendita_id` e SQLite la legge sull'indice unico `foto_vendite_posizione (vendita_id, posizione)`, quindi le righe
    escono già in ordine di posizione anche inserite fuori ordine (lo fanno le prove della prima posizione libera). L'ORDER BY
    resta, come nello standalone (`list/3`), per non dipendere dal piano.
- **Uccise** (dominio, `foto.go` e `scheda.go`): sei foto diventano sette (D1); filtro del cestino tolto (D2); chiusa con le
  foto della bozza (D3); revisione senza sigillo presa (D4); revisione più vecchia (D5); senza sigillo le foto della bozza
  (D6); senza normalizzatore accettato (D8); emessa accettata (D9); sesta posizione persa (D10); prima libera dopo l'ultima
  (D11); nome «foto…» (D12); tipo della riga fisso (D13); posizione tolta dall'audit (D14); azione sbagliata (D15);
  rimozione da un'emessa (D16); posizione letta come intero, «01» accettata (D17); rimozione di più righe (D18); posizione
  tolta dall'audit della rimozione (D19); lettura negata scritta «ok» (D20); byte senza la riga (D21, **D-100**); file
  guasto dato come foto (D22); tipo dalla riga (D23); vendita assente come errore (D24); id dell'audit sbagliato (D25);
  griglia della scheda vuota (D26); errore del file non segnato (D27); settima con un altro errore (D29); posizione assente
  con un altro errore (D30).
- **Uccise** (pagina, `vendita_foto.go`): i tre messaggi (W1–W3); «Rimuovi» su un'emessa (W4); caricamento su un'emessa
  (W5); «Salva foto» acceso con sei (W6); errori di un'altra vendita (W7); `too_many_files` con due (W8) e fuori ordine
  (W9); seconda voce scritta (W10); altro campo accettato (W11); `not_accepted` scambiato (W12); voce enorme senza segno
  (W13); senza voci chiamato il dominio (W14); vendita assente sulla scheda (W15); i guasti nel registro sbagliati
  (W16–W19, W22, W23); rimozione al registro (W20) e assente sulla scheda (W21); senza `no-store` (W24) o `no-referrer`
  (W25); id illeggibile con la riga (W26); audit rotto come 404 (W27); tipo fisso (W28); limite del corpo senza il MiB
  (W29); id illeggibile del caricamento non al registro (W30); senza «Foto salvata.» (W31); rifiuto senza messaggio
  (W32); azioni senza i filtri (W33, W34); scadenza tolta col corpo interrotto (W35, al secondo giro).
- **Uccise** (modello): conferma tolta (T1), `accept` diverso (T2), «Salva foto» mai spento (T3), contatore senza «/ 6»
  (T4), modulo senza multipart (T5), errori senza «Caricamento non valido: » (T6), testo alternativo vuoto (T7).
- Non mutati: lo scenario browser (`venditeFoto` in `banco.mjs`) e i file JSON del banco, provati da
  `TestScenariBrowserDelRepo` e `TestScenariFotoVenditaAtteseCoerenti`; la pulizia degli errori nella sessione
  (`accesso.go`): togliere `ErroriFotoVendita` lascerebbe un id senza errori, che non mostra niente (equivalente per
  costruzione, quindi non messa nel conto).

## Esito

- Pacchetti toccati (`internal/vendite`, `internal/web`, `internal/db`, `internal/media`, `cmd/gestrip`, `tools/banco`):
  al primo giro di `internal/web` cadevano, come atteso, la tabella dei permessi (tre rotte nuove), le intestazioni di
  sicurezza (`no-referrer` della rotta nuova) e le schede attese della 149 (la griglia vuota); in `tools/banco` lo scenario
  browser si chiamava come quello HTTP (`vendite-foto`), rinominato `vendite-foto-bozza`. Poi verdi (`web.log`).
- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** (`check.log`): voci 353, chiuse 62, rosse 0, parziali 211,
  aperte 69, fuori v1 11 (VEN-08, VEN-09, VEN-10 da aperte a parziali: chiuse dopo il banco); segreti e dati veri OK; senza
  `GESTRIP_BANCO_ESITO`.
- `-race` non lanciato: nessun codice concorrente nuovo (il lucchetto e la transazione sono quelli già provati dalle buste).
- LSP non usato: le diagnostiche le hanno date `go vet` e `scripts/check`.

## Scelte

1. **JPEG come le buste.** La normalizzazione è `imaging.Normalizza` (la stessa delle buste) attraverso il processo figlio:
   JPEG di base senza metadati. È anche il formato dello standalone dalla sua 191; le foto importate più vecchie possono
   essere PNG e si servono come PNG (tipo dai byte).
2. **La normalizzazione fuori dal lucchetto**, come `attach/3` (`MediaStore.normalize/1` prima di `with_lock/1`); le buste
   la fanno dentro (scelta della 038 per le foto in gruppo). Il lucchetto copre la transazione e il salvataggio del file,
   quindi la pulizia dei media non cancella mai un file appena salvato.
3. **Errori del caricamento nella sessione, una volta**, come le foto della busta (`ErroriFoto`), con un campo nuovo per la
   vendita (`ErroriFotoVendita`): senza LiveView la pagina dopo il caricamento è un'altra richiesta.
4. **Vendita che non c'è o nel cestino: il registro con il messaggio**, come la 150 (scelta 5): la scheda direbbe «Vendita
   non trovata.» e coprirebbe il messaggio.
5. **Nessun ricontrollo della sessione dopo l'arrivo della foto**: `save-photo` di `SalesLive` non lo fa (`RepairLive` sì,
   e la 038 lo copia). La sessione si controlla all'inizio della richiesta come per ogni rotta.
6. **Il tipo servito dai soli byte** (`image_type/1`): per le vendite lo standalone non guarda la riga, quindi la D-47 delle
   buste (ripiego sulla riga solo se `image/…`) non serve: un tipo ignoto è `application/octet-stream`.
7. **`Scheda.Foto` dentro `Dettaglio`**: la griglia legge con la stessa regola e lo stesso stato della scheda, in una
   chiamata sola, come `staff_photos/1` sulla vendita appena letta.
8. **`fotoNonDisponibile`** è il 404 di `paginaFoto` delle buste messo in una funzione: lo usano le due rotte, la risposta
   delle buste non cambia (le loro prove non sono state toccate e passano).

## Differenze dallo standalone

- **Gli errori del caricamento si vedono dopo «Salva foto»**, non appena si sceglie il file: senza LiveView non c'è il
  preflight (`validate-photo`). Gli stessi testi, nello stesso posto.
- **Dopo il caricamento e la rimozione la pagina si ricarica** (302 alla scheda), come dopo il salvataggio della bozza
  (D-143): lo standalone ridisegna solo la griglia. Il banco carica la pagina da capo prima di ogni azione.
- **Audit che non si scrive sulla lettura: 500 invece del 404** (D-100, come le foto delle buste). Non si provoca da HTTP.
- **Un corpo abusivo** (oltre 25 MiB + 1 MiB senza una voce già fuori misura) è il 413, come le foto della busta; un file
  in un altro campo il 400. Lo standalone non ha un corpo HTTP (LiveView manda i pezzi sul socket).
- **Due file in un invio** (solo un modulo forgiato: il campo non ha `multiple`): il Go non salva niente e mostra solo
  l'errore del campo, come lo standalone (misurato sul banco s151a3 con `multiple` acceso a mano; il testo è la D-144).
- **Con un errore del caricamento** (formato, misura, più file) lo standalone non manda il modulo: nessun messaggio in alto,
  solo l'errore sotto il campo. Il Go fa lo stesso dopo l'invio (corretto dopo s151a2).
- **La vendita che non c'è o nel cestino** porta al registro con il messaggio (Scelte, 4); lo standalone lo mette sulla
  pagina dov'era.

## Domande aperte

1. **D proposta (prossima libera D-144): gli errori del caricamento in italiano.** Lo standalone stampa le parole di
   LiveView com'è (`Caricamento non valido: too_large`, `… not_accepted`, `… too_many_files`): inglese, fuori dal
   catalogo, come il caso della D-142. Il Go oggi le copia **identiche** (il banco le confronta). Opzioni: (a) lasciarle;
   (b) i testi che lo standalone usa già per gli stessi errori sulla scheda della busta (`RepairLive.upload_error/1`):
   «Foto oltre il limite di 25 MiB.», «Formato non supportato.» e, per il troppi file, «Una foto per volta.» (la busta dice
   «Massimo 2 foto per volta.»; qui `max_entries` è 1); (c) come (b) con «Caricamento non valido: » davanti. → **(b)**:
   frasi già note a chi usa le buste, niente parole inglesi. Se sì: tre costanti in `vendita_foto.go`, il modello senza il
   prefisso, una riga D-144 in `bench/deviazioni.json` per `formato.errori` di `vendite-foto-bozza` (le due viste).
2. **D-100 estesa a `/sales/{id}/photos/{posizione}`**: la riga d'audit che non si scrive dà il 500 senza byte (lo
   standalone il 404). È la regola già scelta per le foto delle buste: chiedo solo di scriverla anche per le vendite nella
   riga della D-100.
3. **D-48 per le vendite?** Se il processo delle foto non ce la fa adesso (tempo, memoria, avvio), le buste dicono «Foto non
   elaborata adesso: riprova tra poco.» (D-48); le vendite oggi dicono come lo standalone «Foto rifiutata: massimo sei
   immagini valide, solo su bozza salvata.» (e nel registro «non elaborata adesso» con la causa). Opzioni: (a) come lo
   standalone (oggi); (b) la frase della D-48 anche qui. → **(b)**: dice il vero (la foto non è rifiutata, riprovare
   funziona), ed è la stessa frase delle buste. È una riga di codice; l'ho lasciata (a) perché è una decisione di prodotto.

## Correzioni dopo la revisione (03/12/2026)

Revisione indipendente del coordinatore: nessun difetto ALTO né MEDIO, nessuna strada fa uscire le foto della bozza dopo
l'emissione. Cinque BASSE, corrette così:

1. **Stato e foto nella stessa lettura.** `FotoVisibili` e `Dettaglio` leggono ora la vendita, le revisioni e le foto in
   **una transazione di sola lettura** (`BeginTx` con `ReadOnly`, SQLite in WAL: una sola istantanea). Un'emissione che
   arriva in mezzo non può più mescolare lo stato di prima con le foto di dopo. Nota per le mutazioni: togliere la
   transazione è **equivalente nei risultati**, perché l'emissione copia le foto della bozza e non le toglie, quindi
   anche senza istantanea una lettura fra le due query dà «bozza con le sue foto», cioè lo stesso risultato; la transazione
   resta come difesa (una 152 o una 159 che toccassero le foto nella stessa transazione dell'emissione non dovranno
   ricordarsene).
2. **Banco, la foto della bozza fuori dalla revisione: limite, non fatto.** Nella vendita sintetica (`tools/banco/vendita.go`)
   la bozza e la revisione hanno la stessa foto per costruzione: lo standalone copia le foto della bozza all'emissione e
   dopo non lascia toccare la bozza (`attach/3` e `remove/3` vogliono `draft`); il suo stesso test lo dice («the two tables
   hold the same rows for the whole life of a sale in this build; the import is what can make them diverge»). L'unico
   modo sarebbe un `INSERT` a mano in `sale_photos` dopo `issue_sale`, che la 026 vieta apposta
   (`TestScriptVenditaComeLaPagina`: lo script usa solo le funzioni della pagina, «mai una scrittura a mano») e che
   cambierebbe i conteggi della catena (`sale_photos`, la famiglia media, l'avviso D-42). Quindi la fuga la provano i
   test Go (`TestFotoDiUnaVenditaEmessaSoloDellaRevisione` nel dominio e nella pagina), dove le due tabelle divergono come
   dopo un import; nel banco il passo `/sales/1/photos/2` (404 nelle due app) resta, e il browser guarda che la griglia
   dell'emessa abbia solo la posizione 1. Se il coordinatore preferisce l'`INSERT` a mano, è da decidere con Stefano
   perché cambia una regola della 026.
3. **Più voci nello stesso invio: niente salvato.** Con più di una voce del campo `photo` il gestore non chiama il dominio:
   solo `too_many_files` (più gli errori delle voci) sotto il campo; dopo il banco s151a2, senza il messaggio in alto. Ogni voce buona si scrive nella cartella della
   richiesta e si toglie con lei (il limite del corpo ne lascia arrivare intera una sola), così non resta un controllo
   «solo la prima» che sarebbe equivalente. Test: `TestCaricaFotoVenditaDueFileNienteSalvato` (due foto buone: niente
   righe, audit, file nell'archivio né resti) e i casi «due», «due, la seconda grande», «tre buone» di
   `TestCaricaFotoVenditaRifiuti`.
4. **Errori di sessione fra buste e vendite.** `ErroriFoto` è uno solo: ogni caricamento ora azzera l'id dell'altra
   famiglia (`foto_scheda.go` azzera `ErroriFotoVendita`, `vendita_foto.go` azzera `ErroriFotoBusta`). Test:
   `TestErroriFotoNonPassanoFraBusteEVendite` (vendita poi busta, busta poi vendita, senza aprire le pagine: nessuna mostra
   gli errori dell'altra; ognuna da sola mostra i suoi).
5. **Revisione revocata:** `TestFotoDiUnaRevisioneRevocata` (una revisione corrente con il link revocato mostra ancora le
   sue foto al personale: griglia, scheda con la revoca, byte; come `visible/2`, che non guarda la revoca).

**Mutazioni dopo le correzioni** (stesso `muta.py`, test della pagina estesi a `ErroriFotoNon|Caricamento`, cioè anche le
prove del caricamento della busta per `foto_scheda.go`; log `muta-3.log`, impronte uguali): tutto l'elenco di prima più 7
sul codice cambiato. **Uccise:** l'id della vendita non azzerato dalla busta (C1) e quello della busta non azzerato dalla
vendita (C2), più voci salvate (C3), nessuna voce scritta (C6), la griglia della scheda vuota nella transazione (D26b),
senza voci il dominio chiamato (W14b); e di nuovo tutte le altre. **Equivalenti:** D7 (come prima) e **C4** (le foto lette
fuori dalla transazione: vedi il punto 1, l'emissione non toglie le foto della bozza, quindi il risultato non cambia). Non
più nell'elenco: W10 («solo la prima voce si scrive», tolto con il punto 3) e le vecchie D26 e W14, riscritte come D26b e
W14b sul testo nuovo. **Totale sul codice di adesso: 73 uccise, 2 equivalenti, 0 vive.**

Dopo le correzioni `scripts/check` è di nuovo **verde** (`check-2.log`): voci 353, chiuse 63, rosse 0, parziali 211, aperte 68, fuori v1 11. (Per farlo girare ho spostato in `to-be-deleted-after-use/slice-151/.revisione-fuori-dal-check/` il test di prova del revisore, `zz_revisione_test.go`, che stava in `revisione/` dentro il modulo e faceva cadere `go vet ./...`: il punto davanti alla cartella la toglie da `./...`; il file è intatto.)

## Decisioni applicate (03/12/2026)

Arrivate tramite il coordinatore; righe già nell'inventario (non scritte dall'implementatore).

- **D-144** (Stefano, domanda 1): gli errori sotto il campo del caricamento sono le frasi della busta, senza prefisso:
  `msgFotoOltreLimite` «Foto oltre il limite di 25 MiB.», `msgFormatoFoto` «Formato non supportato.» (le stesse costanti di
  `foto_scheda.go`, che `riceviUna` dà già) e `msgUnaFotoPerVolta` «Una foto per volta.»; il modello stampa il testo com'è.
  Test: `TestErroriCaricamentoVenditaD144` (le tre frasi, l'ordine, niente «Caricamento non valido» né parole inglesi) e
  tutte le attese aggiornate. **Banco:** due righe D-144 in `bench/deviazioni.json` per `formato.errori` di
  `vendite-foto-bozza` (le due viste: standalone «Caricamento non valido: not_accepted», Go «Formato non supportato.»),
  tolto `formato.errori` dalle attese dello scenario, `TestScenariBrowserDelRepo` le conta.
- **D-100 estesa** a `/sales/{id}/photos/{posizione}` (coordinatore): resta il 500 senza byte quando la riga d'audit non si
  scrive (`TestRottaFotoVenditaSenzaAudit`, `TestLeggiFotoPersonaleSenzaAuditNienteByte`). Nessun codice cambiato; non si
  provoca da HTTP, nessuna riga nel banco.
- **D-48 estesa alle vendite** (Stefano, domanda 3): con `imaging.ErrRisorse` il messaggio è
  `buste.MsgFotoNonElaborata` «Foto non elaborata adesso: riprova tra poco.» invece di «Foto rifiutata: …» (nel registro
  resta «foto della vendita non elaborata adesso» con la causa). Test: il caso «risorse» di
  `TestCaricaFotoVenditaForgiatiEGuasti`. Non si provoca dal banco.
- Le domande aperte 1–3 sopra sono chiuse così.

**Mutazioni sul codice cambiato dalle decisioni** (`muta-4.log`, impronte uguali): «Una foto per volta.» cambiata (E1),
errori delle voci non riportati (E2), voce enorme non segnata (E3), D-48 tolta (E4), prefisso rimesso nel modello (E5),
la frase sbagliata per più voci (E6): **6 su 6 uccise**. Le vecchie W8, W9, W12, W13 e T6 avevano il testo di prima
(atomi e prefisso): le loro versioni sul testo nuovo sono E2, E3, E5, E6.

## Per il manuale

Sezione «Vendite: le foto della bozza (slice 151)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della 160):
dove si caricano, una per volta fino a 6, i formati e i 25 MiB, «Foto salvata.», il rifiuto, «Rimuovi foto N» con la
domanda e il posto riusato, dopo l'emissione le foto del documento, il registro delle azioni.

## Banco

**Da fare dal coordinatore** (l'implementatore non lancia il banco). File pronti, non ancora girati, scritti da
`to-be-deleted-after-use/slice-151/genera_scenari.py`; la funzione browser è `venditeFoto` in `tools/banco/browser/banco.mjs`.

- **HTTP `vendite-foto` (titolare, 11 passi) e `vendite-foto-dipendente` (dipendente)**, sola lettura, con tutti e due i
  dati:
  - `/sales/1/photos/1` senza accesso: 302 a `/login`, e dopo il login il ritorno lì;
  - `/sales/1/photos/1`: con i dati 200 `image/jpeg` (la foto della **revisione** della vendita sintetica: la 026 ha la
    stessa chiave nella bozza e nella revisione), `no-store`, `no-referrer`, `nosniff`, nessun `x-photo-variant`;
    lunghezza e dimensioni confrontate fra le due app (sono gli stessi byte importati), senza attesa fissa; sul vuoto il
    404;
  - 404 «Foto non disponibile» senza tipo: `/sales/1/photos/2`, `…/01`, `/sales/abc/…`, `/sales/0/…`, `/sales/999999/…`;
  - `/sales/1`: con i dati la cella (`src` `/sales/1/photos/1`, `alt` «Foto articolo 1»), nessuna seconda, nessun
    `#photo-form`, niente «Rimuovi foto» né «Salva foto»; sul vuoto il 302 a `/sales`, consumato dal passo `/sales` finale.
- **Browser `vendite-foto-bozza`** (desktop e telefono; sul vuoto solo `/sales/nuova`, senza griglia né caricamento): con
  `sintetici-import` crea la sua bozza («Anello banco 151 <vista>», 2025-02-10) e la toglie alla fine (anche dopo un
  errore):
  - `bozza`: «Foto salvate: 0 / 6», il testo, il campo (`photo:.jpg,.jpeg,.png,.webp:false:Foto articolo`), «Salva foto»,
    griglia vuota;
  - `una`, `due`, `terza`: «Foto salvata.», contatore, posizioni dalla griglia, testo alternativo, «Rimuovi foto 1», la
    foto vista dal browser (`200 image/jpeg 320x240` da un PNG 320×240: **numero, posizioni, tipo e dimensioni, mai i
    byte**);
  - `non-immagine` (un `.png` che non è un'immagine) e `formato` (un `.txt`): «Foto rifiutata: …», gli errori sotto il
    campo, le posizioni che restano;
  - `rimuovi`: la domanda «Rimuovere la foto dalla bozza?», nessun messaggio, resta la 2; poi `terza` torna alla 1 (prima
    libera);
  - `emessa`: la vendita sintetica `/sales/1`, posizione 1, niente «Rimuovi», niente caricamento, `200 image/jpeg 64x48`;
  - `registro`: `sale.photo_added` 3, `sale.photo_removed` 1 per vista, `sale.staff_photo_viewed` solo «cresce» (quante
    volte il browser chiede le immagini dipende dalla pagina: LiveView non ricarica quelle rimaste).
- **Ordine:** gli HTTP girano prima e non scrivono niente; nel livello browser `vendite-bozza` e `vendite-foto-bozza`
  creano e tolgono ciascuno le proprie bozze con nomi diversi. Le foto tolte lasciano file orfani nell'archivio delle due
  app (alla raccolta degli orfani): nessun altro scenario conta i file delle vendite.
- **Ipotesi da verificare al primo giro:** (1) `formato`: nello standalone LiveView mostra `not_accepted` già alla scelta
  e l'invio arriva lo stesso al server, che risponde «Foto rifiutata: …» (`consume_uploaded_entries` senza voci buone); se
  il client di LiveView non invia, il passo aspetta 30 s il messaggio e cade: allora si tiene solo `formato.errori` letto
  dopo la scelta; (2) `live_file_input` scrive `accept=".jpg,.jpeg,.png,.webp"` con le virgole e senza `multiple`; (3) la
  normalizzazione delle due app dà 320×240 da un 320×240 (sotto il lato massimo); (4) l'immagine sintetica è 64×48
  (`tools/banco/vendita.go`). Se il primo giro dice altro, si correggono le attese con i valori misurati dopo aver capito
  perché.
- **Differenze attese:** `formato.errori` e gli altri errori del campo sono uguali finché la D proposta (domanda 1) non è
  scelta; con la (b) una riga D-144 in `bench/deviazioni.json`. Nessun'altra.
- **Come si lancia** (coordinatore, con il «memoria libera»): `vendite-foto*` (HTTP) e `vendite-foto-bozza` (browser) con
  i dati sintetici, poi il giro intero prima del commit.

## Banco (03/12/2026)

Con il «memoria libera» del coordinatore, dopo le decisioni D-144, D-100 estesa e D-48 estesa. Binari statici in
`to-be-deleted-after-use/slice-151/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati `sintetici-import`; guardia
della memoria sotto 10 GB ogni 5 s (`guardia.sh`), mai scattata: minimo disponibile **~27,8 GiB** (29 103 956 kB, durante s151b).

- **s151a** (giro completo): HTTP 101 scenari, 1461 passi, **0 inattese, 0 errori** (`vendite-foto*` verdi). Browser 44
  scenari, 88 viste: **70 inattese e 2 errori, tutti di `vendite-foto-bozza`**, nella fase `formato`: lo standalone non ha
  mai dato «Foto rifiutata: …» (timeout dei 30 s), quindi le fasi dopo erano «(assente)». Fino a quella fase (pagina, una,
  due, non-immagine) tutto uguale. In più lo scenario leggeva gli errori del campo solo con il prefisso «Caricamento non
  valido», che la D-144 toglie nel Go. **Scenario corretto** (`erroriCampo` legge i paragrafi del modulo tolti contatore e
  testo; la fase `formato` aspetta al più 8 s e legge la pagina com'è) e aggiunta la fase `due-file` (invio forgiato con
  due foto, `multiple` acceso a mano).
- **s151a2** (solo `vendite-foto*` e `vendite-foto-bozza`, istanza nuova): misurato che **con un errore di LiveView lo
  standalone non manda il modulo**: dopo il `.txt` solo l'errore sotto il campo, **nessun messaggio in alto**, niente
  salvato. Il Go dava anche «Foto rifiutata: …»: **Go corretto** come dice la regola (con un errore del caricamento la
  scheda senza messaggio, `caricaFotoVendita`; test e mutazioni F1–F3, `muta-5.log`, uccise).
- **s151a3** (stessi scenari, Go corretto): `formato` uguale; **`due-file` uguale nel comportamento** (nessuna foto salvata,
  nessun messaggio, solo l'errore del campo: la correzione 3 della revisione era giusta), diverso solo il testo, che è la
  D-144 (standalone «Caricamento non valido: too_many_files», Go «Una foto per volta.»): due righe D-144 in più in
  `bench/deviazioni.json` (`due-file.errori`, le due viste) e in `TestScenariBrowserDelRepo`.
- **s151b** (giro completo finale, binari dell'albero finale dopo `scripts/check` verde): HTTP 101 scenari, 1461 passi,
  1576 differenze attese, **0 inattese, 0 errori**; browser 44 scenari, 88 viste, 57 differenze attese, **0 inattese, 0
  errori** (la nota 8 non si è vista). **BANCO VERDE, BANCO BROWSER VERDE.** Codici 5xx del Go nel log: solo il 503 di
  `GET /r/{token}/telegram` (come lo standalone) e il 500 «foto non letta» di `GET /repairs/{id}/photos/{foto}` (voce 25 di
  `docs/domande-aperte.md`, già segnalato nella 150): nessuno della 151.
- **Ipotesi verificate:** `accept=".jpg,.jpeg,.png,.webp"` senza `multiple` e `aria-label` uguali (`bozza.campo`); JPEG
  320×240 da un PNG 320×240 nelle due app; la foto sintetica 64×48 della revisione; posizioni, contatore, conferma della
  rimozione e prima posizione libera uguali; il passo `formato` **diverso dall'ipotesi** (sopra: niente invio, Go corretto).
- **Esito:** `esito-s151a.json` e `esito-s151b.json` in `to-be-deleted-after-use/slice-151/`. **Copertura con l'esito s151b** (`GESTRIP_BANCO_ESITO`, prima di `banco giu`): `scripts/check` verde (`check-5.log`), voci 353: chiuse 258, rosse 0, parziali 16, aperte 68, fuori v1 11.
- `banco giu` di s151a, s151a2, s151a3 e s151b: «AVANZI: nessuno» ogni volta; alla fine `sg docker -c 'docker ps -a'` senza container `grgo-*`. Guardia fermata.

