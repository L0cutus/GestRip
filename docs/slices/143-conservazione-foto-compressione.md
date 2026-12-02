# 143 — Conservazione delle foto, la compressione

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 143 della tabella; domanda **D**
  (a); domanda **M** chiusa con la (a); sezione «Rischi»: niente si tocca senza un backup verificato sulla chiavetta
  catturato dopo il momento che conta; «Compressione»: si confronta il comportamento, non i byte). Decisioni **D-130**
  (con la chiave della compressione rovinata si usa la base 12 e si comprime; lo stop vale solo per la cancellazione),
  **D-131**, **D-110**, **D-55**, **D-128**. Chi decide per il resto: **lo standalone** a `go-baseline`
  (`PhotoRetention.run/1` per l'azione `:compress`: `action/3`, `mutate_photo(:compress)`, `compress_transaction/3`,
  `current/1`, `retention_metadata/3`, `audit!/5`; `MediaStore.compress_object/1`, `store_while_locked/1`;
  `priv/compress_retained_image.py`; `photo_retention_test.exs`).
- **Voci:** RIP-S-55 (parte «compressione»; resta aperta: gli orfani sono della 144). Nessun segno «inventario:» nuovo:
  i test dicono «Voce RIP-S-55, in parte». **Dipende da:** 142. **Dipendenze nuove:** nessuna. **Migrazioni nuove:**
  nessuna (`foto_buste.compressa_il` c'è dalla 0007).
- **Modelli:** implementatore Opus (~230k token, ~75 minuti di orologio, mutazioni, `-race` e check compresi; correzioni
  della revisione ~50k token, ~30 minuti). Revisore Opus (~120k token, ~55 minuti): 0 ALTA, 1 MEDIA (avviso D-130 ripetuto
  ogni minuto), 3 BASSE (quattro buchi nei test, una nota sui limiti); 22 mutazioni valide, 14 uccise, 4 equivalenti, 4
  vive (R5, R14, R20, R21: test aggiunti, sotto). Tutte corrette qui.
- **Banco:** nessuno (test Go con foto inventate).

## Cosa c'è

- **`imaging.Comprimi(in)`** (`internal/imaging/imaging.go`): `compress_retained_image.py`. Foto salvata fino a 16 MiB e
  4096² pixel, un solo fotogramma (un JPEG Ultra HDR, MPO per Pillow, è rifiutato come nello script); raddrizzata
  secondo l'EXIF, poi nel riquadro di **1280** (mai ingrandita), senza metadati; **stesso formato**: JPEG di base e
  WebP con perdita a **qualità 80** (WebP metodo 4), PNG **senza perdita** con la compressione più forte; risultato
  1 byte–16 MiB. Il pezzo comune con la miniatura è `raddrizzataNelRiquadro` (la miniatura ora lo usa, stesso
  comportamento). Differenze dichiarate (tema H): CatmullRom invece del BICUBIC di Pillow, JPEG senza Huffman ottimizzato,
  zlib di Go: cambiano i byte, non formato né dimensioni.
- **Processo delle immagini:** operazione nuova `image-worker comprimi` (`imaging.OpComprimi`,
  `Lavoratore.Comprimi`), con gli stessi limiti del figlio (1440 MiB di dati, 8 s di CPU, 10 s di orologio) e gli stessi
  due posti (`MaxFigli`) di caricamenti e miniature: CPU e memoria restano quelle della T4.3.
- **Il giro** (`internal/buste/conservazione_foto_cancella.go`, ritoccato): ora è `action/3` dello standalone. Per ogni
  foto candidata, nell'ordine dell'id, `azioneConservazione`: con l'età della cancellazione → cancella (142); altrimenti,
  non ancora compressa (`compressa_il` NULL) e con l'età della compressione → comprime. Stessi blocchi (orologio avanti,
  import senza backup), stessa prova del backup una volta per giro con la soglia più bassa fra le candidate (cancellare
  **o** comprimere), stesso stop alla prima foto più recente del backup. Le righe `repair.photo_compressed` non contano
  come evento recente per la guardia dell'orologio (D-110), come quelle della cancellazione.
- **La compressione di una foto** (`internal/buste/conservazione_foto_comprimi.go`, `mutate_photo(:compress)`):
  1. fuori da lucchetti e transazioni: il file letto dall'archivio (`Archivio.Leggi`, che controlla l'impronta) e
     passato al compressore. Un risultato di un altro formato è un errore (guardia in più, sotto). Se non è **più
     piccolo** si tiene l'originale (`compress_object/1`);
  2. con i lucchetti dei media (`Pulizia.ConLucchettiESvuota`, come la 142): **prima il file nuovo**
     (`SalvaConLucchetto`), poi la transazione immediata che **ricontrolla tutto** (orologio, soglie rilette, foto della
     stessa busta e con lo stesso file, busta chiusa e fuori dal cestino, `azioneConservazione` di nuovo uguale a
     «comprimi», soglia del backup riletta con l'import, `AncoraValida`), poi **la riga aggiornata** (chiave, impronta,
     byte, `compressa_il` e `aggiornato_il` all'ora del giro; posizione, visibilità, nome, tipo restano), **il file
     vecchio in coda** (`media.Accoda`, solo se la chiave cambia) e la riga d'audit. Dopo il commit la coda si svuota: il
     file vecchio va via se nessun'altra riga lo usa.
  Foto cambiata nel frattempo: saltata senza errore; il file nuovo già scritto resta senza riga (come lo standalone: lo
  raccoglie la 144). La busta non cambia.
- **Errore nuovo:** `buste.ErrCompressioneFoto` (file guasto o mancante, rifiuto o `ErrRisorse` del processo delle
  immagini, formato diverso, salvataggio non riuscito), genere **`compressione`** per il registro della pulizia (una riga
  al giorno, come la 142). Ferma il giro e il giro dopo riprova (`:compression_failed`, `:halt`). Una richiesta annullata
  dà l'errore del contesto.
- **`Buste.ConCompressoreFoto(c)`**: senza compressore il giro cancella soltanto (i test della 142 restano com'erano). In
  `serve` (`cmd/gestrip/main.go`, `mediaServe.buste`) il compressore è lo stesso `imaging.Lavoratore` dei caricamenti.
- `GiroConservazioneFoto` dice ora quante foto ha **cancellato o compresso**.

## Audit

`repair.photo_compressed`, risorsa `repair`, id della busta, esito `ok`, attore `retention`, senza IP, nella stessa
transazione: `photo_id`, `position`, `status`, `retention_started_at`, `compress_after_months` (la soglia usata),
`delete_after_months`, `previous_storage_key`, `from_bytes`, `to_bytes`, `new_storage_key`, `backup_sha256`,
`backup_captured_at` (`retention_metadata/3` più quelli di `compress_transaction/3` e la prova di `audit!/5`). Una foto non
più piccola ha `from_bytes` = `to_bytes` e `new_storage_key` = `previous_storage_key`.

## D-130 e le soglie (verificato sul codice della 142)

`LeggiConservazioneFotoPerCancellare` dice **rovinata** anche per la coppia non valida, e in quel caso
`LeggiConservazioneFoto` torna a **12 e 24** come lo standalone, anche se la chiave della compressione salvata è buona.
Quindi la coppia non valida **cambia** la soglia della compressione. Scelta, in attesa del dubbio 1: senza chiave rovinata
la soglia è quella dello standalone; con la chiave della cancellazione rovinata si comprime con **il più tardo** fra la
soglia dello standalone e la chiave della compressione letta da sola (la sua base se rovinata): mai prima di quello che una
delle due letture dice. Con la chiave della **compressione** rovinata (e la cancellazione buona) non è «rovinata»: base 12,
si comprime e si cancella normalmente (D-130). L'avviso `photo_retention.deletion_skipped` resta **al più uno per giorno del
negozio** e il giro non si ferma più lì: va avanti con la sola compressione. Poiché il giro può ora uscire con un errore
dopo l'avviso (nessun backup, foto più recente del backup, compressione non riuscita) e la pulizia lo riprova ogni minuto,
prima di scriverlo si guarda il registro: se c'è già un avviso con lo stesso giorno del negozio non se ne scrive un altro
(`avvisoSospesoGiaOggi`; correzione del MEDIO della revisione, che nella prima versione ne scriveva uno a ogni giro).

## Verifica della domanda M e D-131 per la compressione

L'import porta `retention_compressed_at` in `foto_buste.compressa_il` (`internal/importer/mappa.go:241`). Il giro guarda
`compressa_il IS NOT NULL` (lettura e ricontrollo), e l'aggiornamento ha la guardia `compressa_il IS NULL`. **Test:**
`TestGiroConservazioneFotoGiaCompressaNelloStandalone`: database importato, due foto in una busta chiusa da 13 mesi,
una con `compressa_il` dello standalone: prima del backup dopo l'import niente (e nessuna chiamata al compressore); dopo,
solo l'altra si comprime e il compressore è chiamato una volta; sei mesi dopo nessuna chiamata.

## Prove

`CGO_ENABLED=0 $HOME/sdk/go1.27.3/bin/go test -tags nodynamic` su `internal/imaging`, `internal/buste`, `internal/media`,
`internal/web`, `cmd/gestrip`: verdi. Foto tutte generate nei test (`internal/imaging/sintetiche`).

- `internal/imaging/comprimi_test.go`: PNG di 1400 px con un testo nei metadati → PNG 1280, testo sparito; PNG nel
  riquadro → stessi pixel; JPEG 4096² normalizzato → JPEG di base 1280², qualità 80 (luminanza 6), senza EXIF/ICC, più
  piccolo; JPEG con orientamento 6 → raddrizzato; piccolo non ingrandito; WebP → WebP 1280×640; rifiuti (non immagine,
  vuota, oltre 16 MiB, oltre 4096², MPO) e limiti esatti; le opzioni dei codificatori (risultato uguale byte per byte alla
  foto nel riquadro codificata con le opzioni dello script); nel figlio gli stessi byte, e il figlio vero
  `image-worker comprimi`.
- `internal/buste/conservazione_foto_comprimi_test.go`:
  - `TestGiroConservazioneFotoComprime`: a 12 mesi esatti JPEG, PNG con metadati, WebP diventano nuovi nel loro formato,
    nel riquadro, senza metadati; la foto già piccola resta e si segna compressa; righe, file, coda e audit esatti; una
    foto di 24 mesi nello stesso giro si cancella; non si toccano un giorno prima, una già compressa, una busta aperta;
    secondo giro: niente;
  - `TestGiroConservazioneFotoGiaCompressaNelloStandalone` (sopra);
  - `TestGiroConservazioneFotoCompressioneBackup` (nessun backup, foto modificata dopo, archivio sparito: compressore
    mai chiamato; lo stop alla foto recente nell'ordine dell'id);
  - `TestGiroConservazioneFotoCompressioneNonRiuscita` (rifiuto, risorse, file mancante, file guasto, altro formato,
    formato ignoto: genere `compressione`, niente cambiato, la foto da cancellare dopo resta; richiesta annullata);
  - `TestGiroConservazioneFotoCompressioneCambiaNelFrattempo` (14 casi: riaperta, nel cestino, foto tolta, sostituita,
    spostata, compressa nel frattempo, soglie cambiate, arrivata l'età della cancellazione, conservazione iniziata dopo,
    orologio avanti → saltata; foto o busta modificate → precede; backup nuovo → non verificabile; il file nuovo resta
    senza riga, il vecchio resta);
  - `TestGiroConservazioneFotoCompressioneChiaveRovinata` (7 combinazioni di soglie, foto a 6, 11, 12, 18 e 24 mesi);
  - `TestGiroConservazioneFotoCompressioneTuttoONiente` (guasto prima del commit, audit, aggiornamento e coda rifiutati);
  - `TestGiroConservazioneFotoCompressioneFileCondiviso` (il file vecchio usato da un'altra busta resta);
  - dopo le mutazioni: `TestGiroConservazioneFotoCompressioneNonPiuPiccola` (risultato più pesante o dello stesso peso:
    tenuto l'originale) e `TestGiroConservazioneFotoCompressioneOrologioAvanti` (le righe della compressione non sbloccano
    la guardia dell'orologio).
- `cmd/gestrip/pulizia_test.go`: `TestServeConservazioneDelleFoto` comprime anche, con il processo delle immagini vero,
  il JPEG inventato di una busta consegnata da 13 mesi (JPEG 1280×960 più piccolo, riga d'audit, file vecchio tolto).
- I test della 142 restano tutti com'erano e verdi (senza compressore il giro cancella soltanto).
- `CGO_ENABLED=1 -race -tags nodynamic -run 'ConservazioneFoto|PuliziaConservazione|TestServeConservazione|Comprimi'` su
  `internal/buste`, `internal/media`, `cmd/gestrip`, `internal/imaging`: verdi.

## Mutazioni

A mano con `to-be-deleted-after-use/_slice-143/muta.py` (testo cambiato, test mirati del pacchetto, file rimesso e
impronta SHA-256 confrontata dopo ognuna; alla fine i cinque file uguali a `sha-prima.txt`). Log in `muta.log`.

**42 valide: 35 uccise, 7 equivalenti.** Una non compilava (B16, variabile non più usata): rifatta come B16b, uccisa.

- **Uccise al primo giro** (29): riquadro 1281 (I1), qualità 90 (I2), MPO accettato (I4), limite di pixel della
  normalizzazione (I5), limite d'ingresso 25 MiB (I6), PNG scritto in JPEG (I8), figlio che normalizza invece di
  comprimere (I11); già compressa ricompressa (B1), compressione con l'età della cancellazione (B2), compressione prima
  della cancellazione (B3), cancellazione con la chiave rovinata (B4), compressione senza compressore (B5), soglia della
  compressione senza il «più tardo» (B6) o con la sola chiave (B7), giro fermo dopo l'avviso D-130 come prima (B8),
  formato diverso accettato (B11), formato ignoto accettato (B12), cattura non ricontrollata dentro (B18), `AncoraValida`
  tolta (B19), file vecchio non in coda (B20), `compressa_il` non scritta (B22), `aggiornato_il` non aggiornato (B23),
  audit ignorato (B24), niente gancio prima del commit (B25), genere `compressione` tolto (B26), foto da comprimere
  cancellata (B28), `from_bytes` sbagliato (B29), lettura di `compressa_il` rovesciata (B30); `serve` senza compressore
  (C1).
- **Vive al primo giro e uccise con test nuovi** (5): PNG con la compressione più veloce (I3) e WebP qualità 70 (I9) →
  `TestComprimiOpzioniDelFormato`; righe della compressione contate dalla guardia dell'orologio (B9) →
  `TestGiroConservazioneFotoCompressioneOrologioAvanti`; risultato più pesante (B10) o dello stesso peso (B31) tenuto →
  `TestGiroConservazioneFotoCompressioneNonPiuPiccola`. Più B16b (ricontrollo dell'azione tolto) uccisa.
- **Equivalenti (7):** I7 (`WebPIntero` sul risultato: libwebp dà sempre un RIFF intero, doppia barriera); I10 (lo scambio
  dei lati prima del riquadro: il riquadro è quadrato, quindi conta niente; c'era già nella miniatura); I12 (limite
  d'ingresso del padre: il figlio rifiuta da sé oltre 16 MiB); B14 (controllo del contesto: l'errore del compressore
  contiene già `context.Canceled`); B15 (chiave non riletta: la guardia `chiave = ?` dell'UPDATE salta la riga); B17
  (guardia `compressa_il IS NULL` dell'UPDATE: il ricontrollo dell'azione la salta prima); B21 (file in coda anche con la
  stessa chiave: lo svuotamento vede che la riga lo usa e toglie solo la riga della coda).

## LSP

3 chiamate a gopls: `findReferences` su `riferimentoConservazione` (risposta con le righe di prima delle modifiche e
senza il file nuovo: indice non aggiornato), `findReferences` su `LeggiConservazioneFotoPerCancellare` (caduta con
«column is beyond end of line», stesso motivo), `workspaceSymbol` su `raddrizzataNelRiquadro` (trovata in
`internal/imaging/imaging.go`). Il resto con grep e lettura; fa fede `scripts/check`.

## Correzioni della revisione

- **MEDIO, avviso D-130 ripetuto:** `avvisoSospesoGiaOggi` (sopra). Test `TestGiroConservazioneFotoAvvisoUnaVoltaAlGiorno`
  (compressione rifiutata e nessun backup: tre giri nello stesso giorno → un avviso; il giorno dopo → due; la foto di 24
  mesi resta).
- **R5:** `TestGiroConservazioneFotoCompressioneChiaveRovinata` controlla `compress_after_months` nell'audit di ogni foto
  compressa (18 con la coppia 18/10).
- **R14:** caso nuovo «compressione 30, cancellazione non salvata»: niente chiave rovinata, quindi 12 e 24 dello
  standalone (il «più tardo» vale solo con la chiave rovinata).
- **R20:** `TestComprimiRisultatoGrande` (PNG 1280² di rumore, più di 4 MiB, intero nel processo e dal figlio).
- **R21:** `TestGiroConservazioneFotoCompressioneSalvataggioNonRiuscito` (un file guasto al nome del file nuovo: genere
  «compressione», con `media.ErrSalvataggio`, niente cambiato).
- **Mutazioni rifatte** (stesso script, righe «dopo la revisione» in `muta.log`, impronte in `sha-prima-rev.txt` uguali alla
  fine): R5, R14, R20 (uscita del figlio a 4 MiB), R20b (limite dell'uscita di `Comprimi` a 4 MiB), R21, A2 (avviso «già
  oggi» solo allo stesso istante), A1b (avviso a ogni giro) e A3b (avviso mai scritto se ce n'è uno vecchio): **8 uccise**
  (A1 e A3 al primo giro non compilavano, rifatte come A1b e A3b). Totale dell'implementatore: **50 valide, 43 uccise,
  7 equivalenti.**

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde al primo giro** (log in
`to-be-deleted-after-use/_slice-143/check.log`). Voci 353: **chiuse 58**, rosse 0, parziali 201, aperte 83, fuori v1 11
(uguali alla 142: RIP-S-55 resta parziale fino alla 144); segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`.

**Dopo le correzioni della revisione:** `-race -run 'ConservazioneFoto|Comprimi'` su `internal/buste` e `internal/imaging`
verde; `scripts/check` di nuovo **verde**, stessi numeri (`check-dopo-rev.log`).

## Dubbi (decisi dal coordinatore nella D-132, 02/12/2026: tutti e quattro come la raccomandazione)

1. **Soglia della compressione con la chiave della cancellazione rovinata** (D-130 dice solo «si comprime», e la coppia
   non valida fa tornare lo standalone a 12 anche con una compressione salvata buona, per esempio 18 e 10). Scelta di
   adesso: il più tardo fra la soglia dello standalone e la chiave della compressione letta da sola (con 18 e 10 si
   comprime a 18; con 6 e 3 a 12). **Raccomandazione:** tenerla: non comprime mai prima di quello che il titolare ha
   salvato o di quello che farebbe lo standalone.
2. **Con la cancellazione sospesa (D-130) si comprimono anche le foto che avrebbero l'età della cancellazione** (non
   ancora compresse). Lo standalone non ha il caso (le cancellerebbe). **Raccomandazione:** tenerlo: è la regola «lo stop
   vale solo per la cancellazione», la foto resta (più leggera) e sarebbe stata compressa comunque prima di essere
   cancellata. In alternativa lasciarle intatte finché la chiave non si risalva.
3. **Una foto che non si comprime ferma tutto il giro, ogni minuto** (file guasto o mancante, foto che il processo delle
   immagini rifiuta): come lo standalone (`:compression_failed` → `:halt`), anche le foto dopo (pure da cancellare)
   aspettano, e il registro dice «compressione» una volta al giorno. Con una sola foto rovinata la conservazione si
   ferma per sempre. **Raccomandazione:** per ora come lo standalone; se capita, una slice dopo che salta quella foto con
   un avviso nel registro attività (decisione di prodotto). **Deciso (D-132):** come lo standalone; la strada «salta la
   foto con un avviso» è in `docs/domande-aperte.md` (voce 21) come decisione di prodotto per più avanti.
4. **Guardia in più dello standalone:** un risultato del processo delle immagini di un altro formato (o di un formato
   che non si riconosce) non si salva ed è un errore; lo standalone si fida dello script. **Raccomandazione:** tenerla:
   protegge la riga, che tiene nome e tipo, da una foto rovinata dalla ricodifica.

## Limiti noti

- Il file nuovo scritto prima di una transazione che poi salta o fallisce resta nell'archivio senza riga (come lo
  standalone): lo raccoglie la 144.
- Primo giro dopo il passaggio: le foto delle buste importate contano dall'import (verifica M), quindi la prima
  compressione arriva 12 mesi dopo; poi il giro comprime una foto alla volta con il figlio (al più 10 s ciascuna),
  dividendo i due posti con caricamenti e miniature.
- **Dodici mesi dopo l'import tutte le foto importate diventano da comprimere lo stesso giorno** (contano tutte
  dall'import). Il giro può durare ore: intanto lo svuotamento della coda dei media e la scadenza dei dettati, che stanno
  nello stesso giro della pulizia, aspettano, e i caricamenti hanno un solo posto su due del processo delle immagini. Lo
  standalone fa lo stesso (revisione della 143, BASSA).
