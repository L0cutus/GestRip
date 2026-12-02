# 144 — I file orfani

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 144 della tabella; sezione
  «Rischi»: niente si cancella per sempre senza un backup verificato sulla chiavetta catturato dopo il momento che conta,
  qui «la data del file orfano»; ogni dubbio → non mette in coda). Decisioni **D-55**, **D-110**, **D-128**, **D-130**,
  **D-131**, **D-132** (stesso giro, stessi blocchi, stesso stop della 142 e della 143), spirito della **D-121**
  (elenco esplicito controllato contro lo schema). Chi decide per il resto: **lo standalone** a `go-baseline`
  (`PhotoRetention.run/1`: `orphan_candidates/0`, `process_orphans/4`, `queue_orphan/3`, `require_fresh_proof/2`,
  `audit!/5`; `MediaStore.list_objects/0`, `object_identity/1`, `same_object?/1`, `read_object/1`, `referenced?/1`,
  `deletion_pending?/1`, `with_lock/1`).
- **Voci:** **RIP-S-55 completa** (cancellazione 142, compressione 143, orfani 144: segni `// inventario: RIP-S-55` al
  posto di «Voce RIP-S-55, in parte» su tutti i test della 142, della 143 e della 144); **RIP-S-57**: la parte «orfani»
  è fatta (segni sui test nuovi), ma la voce **resta parziale** per le esportazioni vecchie (`TestPuliziaEsportazioniVecchie`
  saltato, con l'esportazione dell'istanza: incongruenza 7 del piano corretta sotto); **RIP-S-32**: il file della foto
  tolta dalla scheda ora va via (segno su `TestGiroOrfaniInCoda`; la voce era già coperta per la rimozione).
  **Dipende da:** 142. **Dipendenze nuove:** nessuna. **Migrazioni nuove:** nessuna.
- **Modelli:** implementatore Opus (~250k token, ~110 minuti di orologio, mutazioni, `-race` e check compresi;
  correzioni della revisione ~60k token, ~40 minuti). Revisore Opus (~150k token, ~75 minuti): 0 ALTA, 0 MEDIA, 6 BASSE,
  controllo dei riferimenti confermato (7 colonne, come `referenced?/1`); 20 mutazioni, 13 uccise, 7 vive (R5, R10,
  R14–R18): test aggiunti, sotto «Correzioni della revisione».
- **Banco:** nessuno (test Go).

## Cosa c'è

- **`internal/media/oggetti.go`** (con `oggetti_linux.go` e `oggetti_altri.go`):
  - `media.Oggetto` (chiave, byte, ora di modifica e **ora di cambio** del file, e il file stesso) e
    `Oggetto.SogliaBackup()`: il più tardo fra mtime e ctime, **più un secondo**, portato all'ultimo microsecondo del suo
    secondo (lo standalone: `modified_at + 999_999 µs`; il secondo in più è sotto, «Il margine»);
  - `Oggetto.Stesso` (`same_object?/1`: chiave, inode e dispositivo, byte, mtime, ctime);
  - `Archivio.Oggetto(k)` (`object_identity/1`: solo una chiave valida che nomina un file normale non vuoto, senza
    seguire i link) e `Archivio.Oggetti()` (`list_objects/0`: in ordine di nome; una cartella che manca non ha oggetti,
    una che non si legge è `ErrSalvataggio`);
  - `media.Usata` (`referenced?/1`, la stessa interrogazione dello svuotamento), `media.InCoda`
    (`deletion_pending?/1`), `media.UsateOInCoda` (tutte le chiavi usate o in coda in una sola lettura, per scegliere le
    candidate).
- **`internal/buste/conservazione_foto_orfani.go`**: la raccolta, dentro `GiroConservazioneFoto`:
  1. le candidate si scelgono **prima** delle foto, come lo standalone (`orphan_candidates/0` prima di
     `process_photos/5`): un file nuovo della compressione dello stesso giro non è fra loro, i file delle foto
     cancellate o compresse sono già in coda. Con la chiave della cancellazione rovinata non si scelgono (dubbio 1);
  2. dopo le foto (solo se il giro delle foto è finito senza errore) la prova del backup: **quella delle foto** se c'è,
     altrimenti `db.ProvaBackupDopo` con la soglia più bassa fra le candidate. La soglia di un file è
     `SogliaBackup` e, se il database viene da un import, l'import (D-128);
  3. per ogni candidata nell'ordine del nome: soglia non prima della cattura → **il giro si ferma** con
     `ErrBackupPrecedente` (`:halt` al primo `:stale`, come le foto); poi, con i lucchetti dei media
     (`ConLucchettiESvuota`), il file letto con la sua impronta (`read_object/1`: guasto o sparito → `ErrArchivioOrfani`,
     genere «archivio», il giro si ferma) e ancora lo stesso (altrimenti saltato); poi una **transazione immediata che
     ricontrolla tutto**: orologio (D-110), chiave della cancellazione non rovinata (D-130), nessuna riga lo usa, non è in
     coda, lo stesso file, soglia riletta con l'import, `AncoraValida`. Poi `media.Accoda`, la riga
     `media.orphan_queued`, il commit; dopo il commit la coda si svuota con i lucchetti presi (il file va via solo se
     nessuna riga lo usa, `cancellaUna`).
- **`conservazione_foto_cancella.go`** ritoccato: il giro è diviso in `fotoInConservazione` (le foto, invariate, che ora
  danno anche la prova usata) e `orfaniInCoda`; `GiroConservazioneFoto` dice foto cancellate o compresse **più** orfani in
  coda; le righe `media.orphan_queued` non contano come evento recente per la guardia dell'orologio (D-110); genere nuovo
  `archivio`.
- Gancio dei test `Buste.primaDellOrfano` (dopo il controllo della soglia, prima dei lucchetti).
- `serve` non cambia: la conservazione delle foto è già nel giro della pulizia con le buste di `serve` (142).

## Audit

`media.orphan_queued`, risorsa `media_object`, id = la chiave del file, esito `ok`, attore `retention`, senza IP, nella
stessa transazione della coda; dati dello standalone: `byte_size`, `modified_at` (mtime al secondo più 999 999 µs),
`backup_sha256`, `backup_captured_at`.

## I riferimenti contati (uno per uno)

Sono `media.Riferimenti`, l'elenco unico che usano **sia** lo svuotamento della coda **sia** la raccolta degli orfani
(scelta delle candidate e ricontrollo nella transazione):

| # | Tabella | Colonna | Cosa | Nello standalone |
|---|---|---|---|---|
| 1 | `foto_buste` | `chiave` | foto delle buste | `repair_photos.storage_key` |
| 2 | `buste` | `firma_chiave` | firma della consegna attuale | `repairs.signature_storage_key` |
| 3 | `eventi_firma_consegna` | `chiave` | ogni firma catturata o azzerata (una firma azzerata resta protetta dal suo evento) | `delivery_signature_events.storage_key` |
| 4 | `foto_vendite` | `chiave` | foto delle vendite | `sale_photos.storage_key` |
| 5 | `foto_revisioni_vendite` | `chiave` | foto delle revisioni delle vendite | `sale_revision_photos.storage_key` |
| 6 | `documenti_storici` | `chiave` | PDF del Flask | `historical_documents.storage_key` |
| 7 | `immagini_negozio` | `chiave` | logo e icone | `branding_assets.storage_key` |

Più la coda stessa, `cancellazioni_media.chiave`: un file in coda non è un orfano (`deletion_pending?/1`).

**Riferimenti che solo il Go ha:** **nessuno**. Cercati nello schema migrato (501 colonne: elenco in
`to-be-deleted-after-use/_slice-144/colonne.txt`) e nel codice: le tabelle solo del Go (invii delle foto, giri, Telegram,
versioni dello stato, dettati, backup) non nominano file dell'archivio; `invii_foto.foto_id` punta a una riga di
`foto_buste`, che ha la sua chiave. I dettati sono testo, le miniature stanno nella loro cartella (cache, non
nell'archivio), gli archivi dei backup sono fuori da `media/`. Chi scrive file nell'archivio (gopls, sotto): il
caricamento delle foto, la firma e la compressione, tutti con `SalvaConLucchetto` dentro il lucchetto dell'archivio fino
alla riga scritta; l'import scrive una cartella nuova prima del database.

**Il test che lo tiene vero:** `TestRiferimentiCopronoLoSchema` (`internal/media/riferimenti_test.go`), allargato: per
ogni colonna dello schema migrato che **sembra puntare a un file** (nel nome una di `chiave|sha|impronta|hash|file|
archivio|percorso|media|oggetto|allegat|pdf|audio|immagin|document|firma|foto|logo|icon|blob|path|key`, oppure un vincolo
da indirizzo di contenuto nel `CREATE TABLE`: `length(x) = 64` o `x = lower(hex(…))`) vuole la colonna in
`media.Riferimenti` o in `nonOggetti` con il perché (48 colonne escluse, ognuna con la sua ragione: impronte e nomi delle
righe che hanno già la chiave, impronte di segreti, archivi dei backup, parole uguali con un altro senso). Fallisce anche
se un elenco nomina una colonna che non c'è, se una colonna sta in tutti e due, se il vincolo non si trova più, e se
`Riferimenti` non è uguale a `referenced?/1` dello standalone (come prima).

## Il margine per un caricamento in corso

È quello dello standalone, e basta: (1) il **lucchetto dell'archivio**: il caricamento delle foto, la firma e la
compressione salvano il file e scrivono la riga tenendolo (gopls: le sole tre chiamate di `SalvaConLucchetto` fuori dai
test), e la transazione dell'orfano lo tiene, quindi vede o il file con la sua riga o niente; (2) il **backup**: il
file deve essere più vecchio della cattura dell'ultimo backup verificato, e un file appena caricato non lo è mai. In più
dello standalone il **ctime** nella soglia: il file prende il suo nome con un link, che cambia il ctime e non l'mtime; con
il solo mtime un file scritto un istante prima della cattura e linkato dopo l'elenco del backup passerebbe senza essere
nel backup. Con il ctime: cattura dopo il link, e il backup elenca i media dopo la cattura senza cancellazioni in corso
(`SenzaCancellazioni`), quindi il file è nel backup. E **un secondo di margine**: il kernel scrive le ore dei file con un
orologio grossolano, che può restare indietro di qualche millisecondo rispetto all'ora che legge il backup; a cavallo di
un secondo la sola arrotondatura dello standalone non basta. L'ha mostrato `scripts/check` (sotto): con la sola
arrotondatura il caso «file toccato dopo il backup» è caduto una volta su un sistema carico.

## Dopo un import (D-55) e i casi della 143

- Dopo un import senza un backup verificato dopo l'import il giro salta tutto (`BloccatoDopoImport`, come le foto); la
  soglia di ogni file comprende l'import (D-128), riletta dentro la transazione (l'import arrivato nel frattempo →
  `ErrBackupPrecedente`). La coda ereditata dallo standalone è «già in coda»: non si rimette.
- Il file nuovo di una compressione la cui transazione salta resta senza riga (143): non è candidato nello stesso giro
  (le candidate sono scelte prima), va in coda in un giro dopo, con un backup catturato dopo di lui.

## Prove

`CGO_ENABLED=0 -tags nodynamic`, prima solo i pacchetti: `internal/buste`, `internal/media`, `cmd/gestrip`,
`internal/imaging` verdi. I file hanno le ore vere del sistema, come il registro: i backup dei test sono catturati
«adesso», dopo la soglia di ogni file (`backupDopoIFile` aspetta il secondo dopo); i sottotest sono in parallelo
(~13 s in tutto).

- `internal/buste/conservazione_foto_orfani_test.go`:
  - `TestGiroOrfaniInCoda` (RIP-S-55, RIP-S-57, RIP-S-32): la foto tolta con `RimuoviFoto` e un caricamento senza riga
    vanno in coda e via, con le due righe esatte; restano i file di **ognuna** delle 7 colonne, il file già in coda (tolto
    dalla coda senza riga dell'orfano), un nome che non è una chiave, una cartella, un link, un file vuoto; il secondo
    giro non fa niente;
  - `TestGiroOrfaniBackup` (10 casi: nessun backup, solo fallito, solo cartella, backup prima del file, **nello stesso
    secondo**, **file toccato dopo il backup** (ctime), archivio sparito, un byte diverso, verifica nel futuro, **copia
    isolata** dopo un ripristino): errore col genere, niente toccato;
  - `TestGiroOrfaniSiFermaAlFileRecente` (i due ordini: il recente ferma il giro, quelli prima restano in coda; con un
    backup nuovo finisce);
  - `TestGiroOrfaniCambiaNelFrattempo` (17 casi fra la scelta e la transazione: una riga lo usa in **ognuna** delle 7
    colonne, messo in coda da un altro, file sostituito, file toccato, orologio avanti, chiave rovinata → saltato; file
    tolto → «archivio»; backup nuovo, archivio tolto → non verificabile; import dopo il backup → precede);
  - `TestGiroOrfaniArchivioGuasto` (file con un contenuto che non è il suo nome, righe che usano i file illeggibili,
    cartella che non si legge: errore, niente in coda);
  - `TestGiroOrfaniDopoImport`, `TestGiroOrfaniChiaveRovinata`, `TestGiroOrfaniOrologioAvanti` (anche: le righe
    dell'orfano non sbloccano la guardia), `TestGiroOrfaniTuttoONiente` (guasto prima del commit, audit e coda rifiutati),
    `TestGiroOrfaniDopoLeFoto` (foto di 24 mesi e orfano nello stesso giro; foto ferma → orfano resta).
- `internal/media/oggetti_test.go`: `TestOggetti`, `TestOggettoStesso`, `TestOggettoSogliaBackup`, `TestUsateOInCoda`
  (ognuna delle 7 colonne, la coda, la firma azzerata, una tabella che manca = errore).
- `internal/media/riferimenti_test.go`: `TestRiferimentiCopronoLoSchema` allargato (sopra).
- `cmd/gestrip/pulizia_test.go`: `TestServeConservazioneDelleFoto` mette in coda anche un file orfano dal giro d'avvio di
  `serve` (backup ora catturato dopo i file).
- `-race` (`CGO_ENABLED=1`) su `Orfani|ConservazioneFoto|Oggett|UsateOInCoda|Riferimenti|PuliziaConservazione|
  TestServeConservazione` in `internal/buste`, `internal/media`, `cmd/gestrip`: verde (`_slice-144/race.log`).

## Mutazioni

A mano con `to-be-deleted-after-use/_slice-144/muta.py` (testo cambiato, test mirati di `internal/buste` e, per i file di
`media`, anche di `internal/media`; file rimessi e impronte SHA-256 confrontate dopo ognuna; alla fine i cinque file
uguali a `sha-prima.txt` e `sha-prima-2.txt`). Log in `muta.log`, esiti in `muta-tutte.out`.

**52 valide: 46 uccise, 6 equivalenti.** Quattro al primo giro non compilavano (O1, O1b, O40, O43: variabile non più
usata), rifatte come O1c, O1d, O40b, O43b: **uccise**. **O47** (errore della lettura delle righe che usano i file preso
per «nessuna candidata») era **viva**: test nuovo «righe che usano i file illeggibili», rifatta come O47b, **uccisa**.
Dopo le due correzioni venute da `scripts/check` (niente `time.Unix`, un secondo di margine) rifatte sul codice nuovo:
O43c (ctime letto come mtime), O13c (soglia senza margine né arrotondamento), O14c (soglia senza il secondo di margine,
com'era), O14d (con margine ma arrotondata per difetto): **uccise** (impronte in `sha-prima-3.txt` e `sha-prima-4.txt`,
uguali alla fine).

- **Uccise** (fra le altre): transazione senza `Usata` (O2) o senza `InCoda` (O3); candidate senza filtro (O1c, uccisa dai
  test della 142 e 143: le foto usate diventano candidate e fermano il giro); file non letto con l'impronta (O4); stesso
  oggetto mai controllato (O7); soglia dentro tolta (O9), fuori e dentro (O10); `AncoraValida` tolta (O11); **soglia
  senza ctime** (O12, O43b), **senza arrotondare** (O13) o arrotondata per difetto (O14); soglia senza l'import (O15) o
  import non riletto dentro (O16); chiave rovinata mai guardata (O17b) o non riletta dentro (O18); orologio non riletto
  (O19); righe dell'orfano contate come evento (O20); blocco dopo l'import ignorato (O21); oggetti non normali (O22),
  vuoti (O23), con un nome non chiave (O24), link seguiti (O25); scelta senza la coda (O26) o senza una colonna (O27);
  `Usata` senza una colonna (O28); `Riferimenti` senza `immagini_negozio` (O29); `Stesso` senza inode (O30), ctime (O31),
  mtime (O32); errori di coda (O33), audit (O34), commit (O35) ignorati; prova per la soglia più alta (O37); **candidate
  scelte dopo le foto** (O38, uccisa dai test della 143: il file nuovo della compressione saltata diventa candidato);
  orfani anche dopo un errore delle foto (O39); orfani non contati (O40b); genere «archivio» tolto o non messo (O42,
  O44); cartella illeggibile ignorata (O45).
- **Equivalenti (6), doppie barriere o costo:** O5 e O6 (stesso oggetto prima o dentro la transazione, sotto lo stesso
  lucchetto: insieme, O7, uccisa); O8 (soglia fuori: la ricontrolla la transazione; O10 uccisa); O17 (chiave rovinata
  alla scelta: la rilegge la transazione; O17b uccisa); O36 (prova sempre richiesta di nuovo: solo una lettura in più
  dell'archivio); O46 (cattura uguale alla soglia accettata fuori e dentro: la rifiutano comunque `ProvaBackupDopo` e
  `AncoraValida`, che vogliono la cattura strettamente dopo).

## Correzioni della revisione

Nessun codice dell'app cambiato: i test nuovi passano sul codice com'era (nessun errore vero). Test in
`internal/buste/conservazione_foto_orfani_test.go`:

- `TestGiroOrfaniErroriNellaTransazione`: un errore delle letture dentro la transazione dell'orfano non vale mai come «no».
  Casi, con la rottura fatta dal gancio `primaDellOrfano` (dopo la scelta, prima della transazione): impostazioni
  illeggibili (`LeggiConservazioneFotoPerCancellare`), una tabella di `media.Riferimenti` illeggibile (**`Usata` in
  errore**), la coda che dà errore a ogni lettura ma accetta le scritture (una vista con un trigger `INSTEAD OF`: sbaglia
  solo `InCoda`), il segno dell'import illeggibile (`istanteImport` dentro); in più il segno rovinato nella transazione
  della foto prima del suo commit (`istanteImport` fuori **e** dentro). Sempre: errore, niente in coda, nessuna riga
  dell'orfano, il file resta;
- `TestGiroOrfaniModificatoIl`: mtime (2025) e ctime (adesso) in secondi diversi; `modified_at` dell'audit è quello
  dell'mtime.

**Mutazioni della revisione rifatte** con `muta.py` (esiti in `muta-rev.out`, impronte in `sha-prima-5.txt` uguali alla
fine): R10, R14, R15, R16, R17 **uccise**; R17b (R17 e R18 insieme) **uccisa**. **Equivalenti (2):**
- **R5** (`UsateOInCoda` senza `rr.Err()`): la query è una `UNION`, che SQLite calcola tutta al primo passo, quindi un
  errore arriva già da `Query` (provato con una vista che sbaglia: «malformed JSON» da `Query`, mai da `rr.Err()`). Resta
  solo un guasto di I/O a metà lettura, che un test non provoca senza un driver finto; e anche allora le candidate in più
  passano dal ricontrollo `Usata` nella transazione;
- **R18** (errore dell'import prima degli orfani ignorato): la stessa lettura dentro la transazione di ogni orfano dà lo
  stesso errore prima di mettere in coda (doppia barriera, uccisa in coppia come R17b); e un import illeggibile ferma il
  giro già prima, al blocco dopo l'import.

## LSP

4 chiamate a gopls: `workspaceSymbol` su `SalvaConLucchetto` (in `internal/media/archivio.go`) e `findReferences` sul
metodo: fuori dai test solo `foto.go`, `firma.go`, `conservazione_foto_comprimi.go` e `Archivio.Salva`; `findReferences`
su `Archivio.Salva`: solo test. È la base del «margine» sopra (ogni scrittura di un file dell'archivio tiene il
lucchetto fino alla riga). Due `findReferences` su `Riferimenti` e `Accoda` cadute («no identifier found», «column is
beyond end of line»: file cambiati dalle mutazioni mentre gopls li leggeva). Il resto con grep e lettura; fa fede
`scripts/check`.

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **rosso al primo giro**, per due cose vere, corrette qui:
`TestNessunOrologioFuoriDaClock` (la guardia della JOB-01 vieta `time.Unix` fuori da `internal/clock`: il ctime ora si
converte dall'epoca, senza leggere l'orologio) e, una volta sola, `TestGiroOrfaniBackup/file_toccato_dopo_il_backup`
(l'orologio grossolano del kernel: il secondo di margine, sopra). **Verde al secondo giro** (log in
`to-be-deleted-after-use/_slice-144/check.log`): voci 353, **chiuse 59** (RIP-S-55 in più rispetto alla 143), rosse 0,
parziali 201, aperte 82, fuori v1 11; segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`. Dopo le correzioni: i test
degli orfani tre volte di fila verdi, e `-race` (`CGO_ENABLED=1`) di nuovo verde (`race-2.log`).

**Dopo le correzioni della revisione:** `-race` sui test degli orfani verde (`race-3.log`); `scripts/check` **verde al
primo giro** (`check-dopo-rev.log`), stessi numeri: voci 353, chiuse 59, rosse 0, parziali 201, aperte 82, fuori v1 11.

## Dubbi (decisi dal coordinatore nella D-133, 02/12/2026: tutti e quattro come la raccomandazione)

1. **D-130 e gli orfani.** Con la chiave «Elimina dopo (mesi)» salvata e rovinata la D-130 ferma la cancellazione delle
   foto; gli orfani non dipendono dalla chiave (lo standalone non ha il caso). Scelta di adesso, la prudente: **nessun
   orfano in coda** finché la chiave non si risalva (anche ricontrollato nella transazione); l'avviso è quello della
   D-130. **Raccomandazione:** tenerla. È lo stesso avviso che già chiede di risalvare la pagina, e un ritardo nella
   raccolta non costa niente; l'alternativa (raccogliere lo stesso) è innocua ma separa due regole che il titolare legge
   come una («oggi niente è stato cancellato»).
2. **Un orfano più recente del backup ferma il giro, ogni minuto, fino al backup dopo** (come lo standalone, `:halt`
   al primo `:stale`, e come le foto nella 142, D-131). Il caso comune: una foto caricata e tolta lo stesso giorno, o un
   file nuovo di una compressione saltata. Gli orfani dopo nell'ordine del nome aspettano. **Corretto dopo la
   revisione:** la rilettura dell'archivio del backup a ogni minuto capita solo se un orfano vecchio viene **dopo** uno
   recente nell'ordine dei nomi **e** il backup non è di notte (per esempio alle 19:00); con il backup alle 02:30 non
   succede. Quando capita, dura fino al backup dopo, e la riga nel registro dell'app resta una al giorno.
   **Raccomandazione:** tenerlo come lo standalone, come deciso per le foto (D-131); se il costo delle riletture si
   vede, la stessa attesa crescente della D-131 vale anche qui.
3. **Il ctime nella soglia** (più severo dello standalone, sopra «Il margine»): un file toccato (per esempio da un
   ripristino o da una copia che rifà i permessi) aspetta il backup dopo anche se il contenuto è vecchio. **Raccomandazione:**
   tenerlo: è l'unico modo per sapere che il file era già nel backup con il suo nome; il costo è al più un giorno.
4. **File guasto nell'archivio** (nome di una chiave, contenuto diverso, o un file sparito fra la scelta e la
   transazione): come lo standalone (`read_object/1` → errore, `:halt`) il giro si ferma con il genere «archivio» e
   riprova ogni minuto, per sempre finché qualcuno non lo toglie a mano; gli orfani dopo aspettano. È come il dubbio 3
   della 143 (D-132: come lo standalone; la strada «salta il file con un avviso» è la voce 21 di `domande-aperte.md`).
   **Raccomandazione:** come la D-132, la stessa voce 21 copre anche questo caso.
   **Deciso (D-133):** come lo standalone; aggiunto alla voce 21 di `docs/domande-aperte.md`. **Superato dalla D-134**
   (Stefano, 02/12/2026): la foto o il file guasto, mancante o che non si comprime si salta con un avviso. Modifica la
   D-132 e la D-133; si fa in una slice del prossimo giro, non nella 144 (qui il comportamento resta quello dello
   standalone).

## Limiti noti (dalla revisione)

- **L'avviso nel registro dell'app è uno al giorno, con il tipo del primo errore** (BASSA 1): se il giro si ferma prima
  per un orfano recente («backup_precedente») e poi, dopo il backup, per un file guasto («archivio»), il secondo tipo non
  si scrive fino al giorno dopo; un file guasto può restare nascosto per giorni dietro un orfano recente. Lo risolve la
  D-134 (il file guasto si salta con un avviso suo).
- **Un file con mtime o ctime nel futuro** (BASSA 5; orologio avanti quando è stato scritto, o ore copiate) ha la soglia nel
  futuro: la prova dice «nel futuro» e il giro si ferma finché l'orologio non la raggiunge, come lo standalone (che
  confronta con la cattura e non trova mai un backup dopo). Niente va in coda nel frattempo.

## Incongruenze trovate

- Piano, incongruenza 7: «La 144 la chiude davvero» per la RIP-S-57. Non del tutto: la parte «orfani» è fatta, ma la voce
  ha anche «pulisce le esportazioni vecchie» (`TestPuliziaEsportazioniVecchie` saltato), che arriva con l'esportazione
  dell'istanza. RIP-S-57 resta parziale.
  **Corretto dal coordinatore (02/12/2026):** il piano (riga 144 e incongruenza 7) ora dice che la 144 chiude la parte
  «orfani» della RIP-S-57; le «esportazioni vecchie» restano parziali fino all'esportazione dell'istanza. L'inventario
  resta com'è.

## Per il manuale

Riga (144) aggiunta in `docs/manuale/da-scrivere.md`, sezione del cestino e della conservazione, per il capitolo 12
(146).
