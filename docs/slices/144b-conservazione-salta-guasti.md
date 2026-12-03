# 144b — Conservazione delle foto: le foto e i file guasti si saltano

- **Fonte:** **D-134** (Stefano, 02/12/2026; modifica la D-132 e la D-133), voce 21 di `docs/domande-aperte.md`, punto 1
  del «Prossimo passo» di `docs/handoff/2026-12-02-fine-144.md`. Restano valide **D-130** (chiave della cancellazione
  rovinata: nessuna cancellazione e nessun orfano), **D-131**, **D-110**, **D-55**, **D-128**, e il resto di D-132 e
  D-133. Lo standalone a `go-baseline` si ferma (`:compression_failed` → `:halt`, `read_object/1` → `:halt`): qui il Go
  se ne allontana per decisione di Stefano.
- **Voci:** nessuna voce nuova; RIP-S-55 resta chiusa (segni `// inventario: RIP-S-55` sui test nuovi), RIP-S-57 resta
  parziale (segno anche sul test degli orfani saltati). **Dipende da:** 142, 143, 144. **Dipendenze nuove:** nessuna.
  **Migrazioni nuove:** nessuna.
- **Modelli:** implementatore Opus (~200k token, ~100 minuti di orologio, mutazioni, `-race` e check compresi).
  Revisione: Opus (sottoagente del coordinatore, 03/12/2026), sezione «Revisione» in fondo.
- **Banco:** nessuno (test Go), come 142–144.

## Cosa cambia

- **`media.Archivio.GuastoDelFile(k)`** (`internal/media/archivio.go`, nuovo): dopo un `Leggi(k)` non riuscito rifà la
  stessa lettura passo per passo e dice se la colpa è **del file soltanto**: `file_missing` (il file non c'è, la cartella
  sì) o `file_corrupt` (c'è ma non è un file normale, è vuoto, supera 16 MiB o ha un'altra impronta). Per tutto il resto
  dice «no» (sotto, «Come distinguo»).
- **La compressione** (`conservazione_foto_comprimi.go`): una foto si **salta** quando il suo file manca o è rovinato
  (`GuastoDelFile`), quando il processo delle immagini la **rifiuta** (`imaging.ErrImmagine`), o quando il file salvato
  non è di un formato che si riconosce (JPEG, PNG, WebP): motivo `file_missing`, `file_corrupt` o `image_rejected`. Tutti
  gli altri errori restano `ErrCompressioneFoto` (genere «compressione») e fermano il giro come prima.
- **Gli orfani** (`conservazione_foto_orfani.go`): un file candidato che, con i lucchetti presi, risulta rovinato o
  sparito si **salta** (motivo `file_corrupt` o `file_missing`); una cartella che non si elenca, un file che non si apre
  per i permessi o un errore di lettura restano `ErrArchivioOrfani` (genere «archivio») e fermano il giro.
- **Il giro** (`conservazione_foto_cancella.go`): un errore interno `*saltata` non esce mai da `GiroConservazioneFoto`:
  il ciclo delle foto e quello degli orfani scrivono l'avviso (`avvisaSaltata`, **fuori** dai lucchetti e fuori dalla
  transazione della foto) e passano alla successiva. La foto saltata non conta fra quelle lavorate; la sua riga e il suo
  file non si toccano (niente transazione, niente file nuovo: si salta prima di `SalvaConLucchetto`). Il giro, se il
  resto va bene, finisce senza errore e la pulizia segna il giorno: **domani si riprova** la stessa foto (e si avvisa di
  nuovo, al più una volta).
- **Al più un avviso al giorno per foto o per file:** `avvisoSospesoGiaOggi` diventa `avvisoGiaOggi(azione, risorsa,
  id, foto)`: l'ultima riga di quell'azione sulla stessa risorsa (stessa busta e stesso `photo_id`, o stessa chiave del
  file) con lo stesso giorno del negozio (Roma) di adesso → niente avviso. L'avviso della D-130 usa la stessa funzione
  su `photo_retention` / `config` (tutte le sue righe hanno quell'id: comportamento uguale a prima). La lettura usa
  l'indice `(risorsa, id_risorsa)`.
- **Guardia dell'orologio (D-110):** le due azioni nuove si aggiungono alle righe del lavoro che non contano come evento
  recente (`riferimentoConservazione`), come quelle della 142–144.
- **`/audit`** (`internal/web/registro.go`, `etichettaAzione`): le due righe nuove mostrano nella colonna «Azione» il
  loro testo, come l'avviso della D-130; il filtro elenca sempre i nomi.

## Gli avvisi (audit)

| Azione | Risorsa, id | Esito | Dati |
|---|---|---|---|
| `photo_retention.compression_skipped` | `repair`, id della busta | `skipped` | `photo_id`, `storage_key`, `reason` (`file_missing`, `file_corrupt`, `image_rejected`), `message` |
| `media.orphan_skipped` | `media_object`, la chiave del file | `skipped` | `reason` (`file_missing`, `file_corrupt`), `message` |

Attore `retention`, senza IP, scritti da soli (`Registra`) dopo il fallimento, come l'avviso della D-130. Nomi sul
modello di `photo_retention.deletion_skipped` e `media.orphan_queued`.

**Testi (scelta di prodotto, approvati da Stefano il 03/12/2026, D-134):**
- foto: «Conservazione delle foto: una foto di questa busta non si è potuta comprimere (il file manca, è rovinato o non è
  una foto valida), quindi oggi è stata saltata e resta com'è. Si riprova domani; se l'avviso torna, avvisa chi ti segue
  il programma.»
- file: «Conservazione delle foto: un file che nessuna busta usa più è rovinato o è sparito, quindi oggi non è stato
  tolto. Si riprova domani; se l'avviso torna, avvisa chi ti segue il programma.»

Costanti `buste.MsgCompressioneFotoSaltata` e `buste.MsgOrfanoSaltato`. «Avvisa chi ti segue il programma» viene dal
testo della D-129 (140).

## Come distinguo «guasto» da «errore» (vincolo 3)

Si salta **solo** quando la colpa è di quella foto o di quel file, sapendolo con certezza; nel dubbio il giro si ferma
come prima (riprova ogni minuto, una riga al giorno nel registro dell'app), che non cancella niente.

| Caso | Esito | Perché |
|---|---|---|
| file che non c'è (`ENOENT`) con la cartella dell'archivio presente | salta, `file_missing` | è quel file |
| file che c'è ma non è un file normale (cartella, link), è vuoto, supera 16 MiB, o il contenuto ha un'altra impronta | salta, `file_corrupt` | è quel file |
| foto rifiutata dal processo delle immagini (`imaging.ErrImmagine`: formato, dimensioni, pixel, fotogrammi, uscita 3 del figlio) | salta, `image_rejected` | il figlio ha letto la foto e l'ha rifiutata |
| file salvato che non è JPEG, PNG o WebP | salta, `image_rejected` | è quella foto |
| cartella dell'archivio che manca, non è una cartella o non si legge | si ferma | ogni file «mancherebbe»: non è colpa di un file |
| errore di sistema cercando, aprendo o leggendo il file (permessi, `EIO`, troppi file aperti), o file cambiato a metà | si ferma | non dice niente del file; riprovare può riuscire |
| processo delle immagini che non parte, fermato dopo il suo tempo, senza memoria, ucciso, uscita fuori protocollo (`imaging.ErrRisorse`, tutte le cause) | si ferma | non è un rifiuto: il figlio non ha finito (domanda 1) |
| risultato della compressione di un altro formato | si ferma | è il processo delle immagini che sbaglia, non la foto |
| salvataggio del file nuovo (disco pieno, permessi), lucchetti (backup in corso), prova del backup, foto o file più recenti del backup | si ferma | non riguardano la foto; come prima |
| richiesta annullata | si ferma con l'errore del contesto | come prima |
| qualunque errore del database, anche nello scrivere o cercare l'avviso | si ferma, genere `database` | vincolo 3 |

`GuastoDelFile` si chiama solo dopo un `Leggi` non riuscito e rifà i passi di `Leggi` (`Lstat`, `ApriInLettura`,
`SameFile`, lettura, impronta) guardando l'errore vero, che `Leggi` nasconde dietro `ErrOggettoGuasto`. Se adesso il
file si legge, dice «no» (l'errore di prima era passeggero: si ferma e si riprova fra un minuto). `Leggi` non cambia.

## D-134 applicata: cosa cambia di D-132 e D-133

- **D-132, dubbio 3** («una foto che non si comprime ferma tutto il giro, ogni minuto, come lo standalone»): superato
  per le foto con il file mancante o rovinato, rifiutate o di un formato ignoto; resta per `ErrRisorse`, risultato di un
  altro formato, salvataggio. Il resto della D-132 (soglia «più tarda» con la coppia non valida, compressione delle foto
  in età di cancellazione sospesa, guardia sul formato del risultato) non cambia: la guardia sul formato ora distingue
  l'ingresso ignoto (salta) dal risultato diverso (si ferma).
- **D-133, dubbio 4** («file guasto nell'archivio ferma il giro degli orfani con il genere archivio»): superato per il
  file rovinato o sparito; resta per la cartella e gli errori di sistema. Il limite «avviso con il tipo del primo errore»
  della 144 si riduce: il file guasto ha ora un avviso suo, che non resta nascosto dietro un orfano recente.
- **Restano com'erano:** l'ordine del giro (blocchi, soglie, orfani scelti prima delle foto, foto nell'ordine dell'id,
  orfani nell'ordine del nome, orfani solo se le foto sono finite senza errore: una foto saltata non è un errore, quindi
  gli orfani vengono dopo), la prova del backup una volta per giro, lo stop alla prima foto o al primo file più recente
  del backup (D-131), i blocchi che chiudono il giorno, la soglia ctime/mtime con il secondo di margine (D-133), D-130.
- **D-130:** con la chiave rovinata non si cancella niente e gli orfani non si scelgono, quindi un file orfano guasto
  non riceve avvisi; la compressione va avanti e salta le sue foto guaste con il loro avviso, accanto a quello della
  D-130 (test sotto).
- **La cancellazione non cambia:** cancellare una foto non legge il suo file, quindi una foto di 24 mesi con il file
  mancante si cancella come prima (la riga va via, la chiave in coda): non c'è niente da saltare.

## Prove

`CGO_ENABLED=0 -tags nodynamic`: `internal/buste`, `internal/media`, `internal/web`, `cmd/gestrip` verdi. Rossi prima del
codice: i sette test nuovi delle buste e `TestGuastoDelFile` (log in `to-be-deleted-after-use/slice-144b/rossi.log`).

- `internal/media/guasto_test.go`: `TestGuastoDelFile` (12 casi): mancante, contenuto diverso, vuoto, oltre il massimo,
  una cartella o un link con il nome → saltabili con il motivo; file buono, chiave non valida, cartella dell'archivio
  mancante o che è un file, cartella senza permesso, file senza permesso di lettura → «no».
- `internal/buste/conservazione_foto_salta_test.go`:
  - `TestGiroConservazioneFotoSaltaLaFotoGuasta` (5 casi: file mancante, file rovinato, rifiutata dal processo delle
    immagini, non è una foto con il compressore vero, non è una foto con un compressore che risponde): la foto saltata
    resta (riga e file uguali), **la foto dopo si comprime e quella di 24 mesi si cancella**, un avviso esatto; due giri
    dopo nello stesso giorno (anche alle 23:30 di Roma) nessun avviso in più; **alle 00:30 di Roma del giorno dopo** (lo
    stesso giorno in UTC) un secondo avviso, poi niente;
  - `TestGiroConservazioneFotoSaltateUnAvvisoPerFoto` (due foto guaste nella stessa busta e una in un'altra: tre avvisi
    per giorno, uno per foto);
  - `TestGiroConservazioneFotoNonSaltaGliErroriDelSistema` (7 casi: figlio che non parte, oltre il tempo, senza memoria,
    risultato di un altro formato, cartella che non si legge, cartella sparita, file senza permesso di lettura): genere
    «compressione», niente avviso, le foto dopo restano;
  - `TestGiroConservazioneFotoAvvisoSaltataNonScritto` (**errore del database**: l'avviso rifiutato da un trigger ferma il
    giro con il genere «database», niente cambiato);
  - `TestGiroConservazioneFotoSaltataChiaveRovinata` (**D-130**: niente cancellato, nessun orfano toccato né avvisato,
    anche uno rovinato; la foto guasta saltata con il suo avviso, la buona compressa, l'avviso D-130);
  - `TestGiroConservazioneFotoAvvisiSaltatiOrologioAvanti` (le due azioni nuove non sbloccano la guardia D-110);
  - `TestGiroOrfaniSaltaIlFileGuasto` (file rovinato, file sparito fra la scelta e la transazione: avviso esatto,
    **l'orfano dopo va in coda e via**, il rovinato resta; stesso giorno niente, il giorno dopo un avviso per il rovinato,
    nessuno per lo sparito, che non c'è più);
  - `TestGiroOrfaniSaltatiUnAvvisoPerFile` (due file rovinati: un avviso per chiave);
  - `TestGiroOrfaniNonSaltaGliErroriDelSistema` (file senza permesso di lettura → genere «archivio»; avviso rifiutato →
    «database»; l'orfano dopo non va in coda).
- Test vecchi ritoccati (il comportamento di prima è quello che la D-134 cambia):
  `TestGiroConservazioneFotoCompressioneNonRiuscita` tiene i casi che fermano il giro (risorse, altro formato, richiesta
  annullata), gli altri sono passati al test nuovo; `TestGiroConservazioneFotoAvvisoUnaVoltaAlGiorno` usa ora un errore
  di risorse per far uscire il giro con errore dopo l'avviso D-130; `TestGiroOrfaniCambiaNelFrattempo` «file tolto» →
  saltato senza errore; `TestGiroOrfaniArchivioGuasto` «file guasto» → saltato con un avviso (la cartella che non si
  legge ferma ancora).
- `internal/web/registro_test.go`: `TestRegistroAvvisiFotoSaltate` (le due righe col testo, quattro righe vicine col
  nome, il filtro coi nomi); `TestRegistroAvvisoConservazioneFoto` invariato e verde.
- `CGO_ENABLED=1 -race -tags nodynamic -run 'Salta|Saltat|NonSalta|GuastoDelFile|ConservazioneFoto|Orfani|Registro'` su
  `internal/buste`, `internal/media`, `internal/web`: verde (`race.log`).

## Mutazioni

A mano con `to-be-deleted-after-use/slice-144b/muta.py` (testo cambiato, test mirati del pacchetto, file rimesso e
impronta SHA-256 confrontata dopo ognuna; alla fine i cinque file uguali a `sha-prima.txt`). Log in `muta.log`.

**33 valide: 30 uccise, 1 equivalente, 2 vive non uccidibili con un test senza iniettare guasti.** Tre al primo giro non
compilavano (G10, B4, B9: variabile o import non più usati), rifatte come G10b, B4b, B9b.

- **Uccise (30):** in `GuastoDelFile` chiave non valida accettata (G1), cartella non controllata (G2), ogni errore di
  `Lstat` preso per «mancante» (G3), file che non si apre preso per rovinato (G4), impronta diversa presa per «no» (G6),
  file buono preso per rovinato (G7), un link o una cartella col nome non rovinati (G9); nella compressione: salta sempre
  dopo un `Leggi` fallito (B1) o mai (B2), rifiuto del processo delle immagini non saltato (B3) o ogni errore del
  compressore saltato (B4b), formato ignoto non saltato (B5), risultato di un altro formato saltato (B6); nel giro: errore
  dell'avviso ignorato (B7), saltata non riconosciuta (B8), avviso a ogni giro (B9b), avviso unico senza `photo_id` (B10)
  o senza l'id della risorsa (B11), giorno in UTC invece che di Roma (B12), una delle due azioni nuove contata dalla
  guardia dell'orologio (B13, B14), esito `ok` invece di `skipped` (B15), avviso D-130 cercato con un altro id (B16);
  negli orfani: salta sempre (O1) o mai (O2), errore dell'avviso ignorato (O3), saltata non riconosciuta (O4), avviso
  con un altro id (O5); in `/audit` le due etichette tolte (W1, W2).
- **Equivalente (1):** G8 (limite di 16 MiB tolto dal primo controllo: il file più grande si legge fino a 16 MiB + 1 byte
  e l'impronta non torna, quindi «rovinato» lo stesso).
- **Vive (2), non uccidibili senza un guasto finto:** G5 (un errore di lettura o un file che cambia lunghezza a metà
  presi per «rovinato») e G10b (il controllo `SameFile` fra `Lstat` e apertura tolto: un file sostituito in quell'istante).
  Servirebbero un errore di I/O vero o una corsa con un altro processo; il codice non ha un punto per iniettarli. Tutte e
  due, se sbagliassero, **salterebbero** un file invece di fermare il giro: niente si cancella, la riga resta.

## Limiti noti

- **Cartella dell'archivio vuota o sbagliata ma presente** (per esempio un disco a parte non montato, con la cartella
  vuota sotto): ogni foto da comprimere «manca» e si salta con un avviso, una riga per foto al giorno; niente si
  cancella o si comprime, ma il registro può riempirsi. Oggi i media stanno accanto al database (`media.CartellaDi`),
  quindi il caso vuol dire che il database c'è e la cartella no; non c'è una guardia (domanda 3).
- Un errore di lettura del disco (`EIO`) su un solo file **ferma** il giro ogni minuto come prima (non si sa se è il
  file o il disco): una foto su un settore rovinato blocca ancora la conservazione (domanda 2).
- Una foto che **sempre** supera il tempo o la memoria del processo delle immagini ferma il giro come prima (domanda 1).
- L'avviso dice «una foto di questa busta», non quale: `photo_id` e `storage_key` sono nei dati della riga, che `/audit`
  non mostra.

## Domande per il coordinatore

1. **`imaging.ErrRisorse` (tempo, CPU, memoria, segnale) non si salta.** La D-134 dice «guasta, mancante o rifiutata»;
   `ErrRisorse` per definizione non è un rifiuto (voce 6 delle «Aperte»: «riprova»). Una foto che sempre supera i
   limiti (10 s, 1440 MiB) ferma la conservazione per sempre. **Raccomandazione:** lasciare così per ora (il caso con le
   foto già normalizzate al caricamento è molto raro); se serve, saltare dopo N giorni di fila con lo stesso errore sulla
   stessa foto.
2. **Errore di lettura del disco su un solo file** (`EIO`): oggi si ferma. **Raccomandazione:** tenerlo (un disco che dà
   errori va guardato, e fermarsi non cancella niente).
3. **Guardia per la cartella vuota** (limite sopra): **raccomandazione:** non aggiungerla ora; eventualmente un tetto di
   avvisi per giorno in una slice dopo.
4. **Avviso anche per un orfano sparito:** un file orfano sparito non fa danni (doveva andare via comunque); la D-134
   dice «manca o è guasto → avviso», quindi l'avviso c'è, una volta sola (il giorno dopo il file non è più fra le
   candidate). **Raccomandazione:** tenerlo, segnala che qualcuno ha toccato l'archivio a mano.
5. **Testi degli avvisi** (sopra): approvati da Stefano il 03/12/2026, D-134, così come sono.

## Per il manuale

Riga (144b) aggiunta in `docs/manuale/da-scrivere.md`, sezione del cestino e della conservazione, per il capitolo 12
(146), con i testi (approvati da Stefano il 03/12/2026, D-134).

## LSP

Nessuna chiamata a gopls: le funzioni toccate e i loro chiamanti sono nei tre file del giro e in `registro.go` (grep).
Fa fede `scripts/check`.

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **rosso al primo giro solo per gofmt** (tre file, a capo e
allineamento, nessun cambio di logica); **verde al secondo giro** (log in `to-be-deleted-after-use/slice-144b/check.log`).
Voci 353: **chiuse 59**, rosse 0, parziali 201, aperte 82, fuori v1 11 (uguali alla 144); segreti e dati veri OK; senza
`GESTRIP_BANCO_ESITO`.

## Revisione

Revisore Opus (sottoagente del coordinatore), 03/12/2026. Nessun rilievo ALTO: nessun percorso cancella o mette in coda
un file in più, un errore del database o di sistema non diventa «file guasto» (`GuastoDelFile` rifà i passi di `Leggi`
e dice sì solo per `ENOENT` con la cartella presente, file non regolare, vuoto, oltre 16 MiB o con un'altra impronta),
D-130 e D-110 restano.

- **BASSA, corretto (test):** il filtro `azione = ?3` di `avvisoGiaOggi` non era provato da nessun test (mutazione R2
  viva), eppure serve: `photo_retention.configured` (salvataggio della pagina «Foto») scrive sulla stessa risorsa
  `photo_retention` «config» dell'avviso D-130, e senza il filtro un salvataggio di oggi lo nasconderebbe. Nuovo
  `TestGiroConservazioneFotoAvvisoSospesoNonConfusoConAltreRighe`.
- **BASSA, corretto (test):** l'ordine delle due guardie sul formato (ingresso ignoto → salta, prima del risultato
  diverso → ferma) non era provato (R5 viva): caso nuovo «non è una foto, il compressore dà una foto» in
  `TestGiroConservazioneFotoSaltaLaFotoGuasta`.
- **BASSA, corretto (testo):** il commento di `TestGiroConservazioneFotoCompressioneNonRiuscita` diceva ancora che file
  guasto, rifiuto e formato ignoto fermano il giro; e la riga del manuale (`da-scrivere.md`) diceva che la foto saltata
  «non si cancella», mentre a fine conservazione si cancella come le altre (la cancellazione non legge il file).
- **BASSA, non corretto (da decidere):** `avvisoGiaOggi` guarda `max(creato_il)`. Se l'orologio torna indietro dopo un
  avviso scritto «nel futuro» (orologio prima avanti, poi corretto) e il giro esce con un errore dopo lo stesso salto
  (la pulizia riprova ogni minuto), l'avviso si riscrive a ogni giro finché la data vera non raggiunge quella vecchia.
  Vale già per l'avviso della D-130 (143). Rimedio piccolo: `AND creato_il <= adesso` nella stessa query.
- **BASSA, non corretto (nota):** la foto si legge fuori dai lucchetti senza ricontrollare la riga; se la busta viene
  eliminata definitivamente durante il giro e il suo file va via dalla coda prima della lettura, la foto riceve un
  avviso «manca» invece di un semplice salto. Niente si cancella; finestra molto stretta.

**Mutazioni del revisore** (`to-be-deleted-after-use/slice-144b/muta2.py`, log `muta2.log`): **20 valide (R6 non
compilava, rifatta come R6b): 14 uccise (R2 e R5 solo con i test nuovi), 5 equivalenti, 1 viva.**
- Equivalenti: R3 (filtro sulla risorsa tolto: azione e id la determinano già), R6b (`!fi.IsDir()` tolto: con la
  cartella che è un file `Lstat` dà `ENOTDIR`, che non è «manca»), R7 (`Size() < 1` tolto: l'impronta del vuoto non
  torna, l'archivio non salva file vuoti), R14 (`errors.Is` → `==`: il lavoratore dà `ErrImmagine` nudo), R15
  (controllo del contesto annullato tolto: l'avviso poi fallisce con lo stesso errore del contesto, niente scritto).
- Viva: R20 (lunghezza letta diversa da `Lstat` presa per «rovinato»): come G5, serve un file che cambia a metà.

`scripts/check` dopo la revisione: **verde al primo giro** (`check-revisione.log`); voci 353: chiuse 59, rosse 0,
parziali 201, aperte 82, fuori v1 11 (uguali). Circa 150k token e 75 minuti di orologio.

## 144b-bis (D-135)

- **Fonte:** **D-135** (coordinatore, 03/12/2026), dai due BASSI «non corretti» della revisione qui sopra e dalla domanda 3.
  Il resto della 144b (D-130, D-131, D-132, D-133, D-134, D-110) non cambia. **Voci:** nessuna nuova (segni RIP-S-55,
  RIP-S-57, OPS-17, ADM-16 sui test). **Migrazioni e dipendenze nuove:** nessuna. **Modelli:** implementatore Opus.

### Cosa cambia

1. **L'avviso non si ripete con l'orologio tornato indietro** (`avvisoGiaOggi`). Prima guardava `max(creato_il)`: un avviso
   scritto «nel futuro» (orologio avanti, poi corretto) non era «di oggi», quindi il giro lo riscriveva a ogni minuto se
   usciva con un errore. Ora conta solo una riga **scritta dentro il giorno del negozio di adesso** (`creato_il` fra la
   mezzanotte di Roma di oggi e quella di domani). Rispetto a `creato_il <= adesso` tiene anche «al più uno al giorno» in
   senso stretto: una riga più tardi ma dello stesso giorno (orologio tornato indietro di qualche ora) vale per oggi e non
   se ne scrive una seconda. Vale per tutti e quattro gli avvisi del giro: D-130, i due della D-134 e quello nuovo sotto.
   La query usa sempre l'indice `(risorsa, id_risorsa)`; una riga con `creato_il` illeggibile ora è ignorata invece di
   fermare il giro.
2. **Archivio vuoto o disco non montato.** Un solo avviso `photo_retention.media_missing` e il giro si ferma.
   - **Il conto:** i file che il giro si aspetta di trovare sono le chiavi delle foto candidate (da cancellare **e** da
     comprimere, ogni chiave una volta) più i file orfani scelti; i mancanti sono le chiavi che `media.Archivio.Manca`
     (nuovo: solo `Lstat`, «manca» solo con la cartella dell'archivio presente) dice assenti, più, durante il giro, le foto
     da comprimere e i file orfani saltati con il motivo `file_missing`. Un file rovinato (`file_corrupt`) o rifiutato
     non conta.
   - **Quando:** **prima di toccare qualcosa** (dopo i blocchi, le soglie, l'avviso D-130 e la scelta degli orfani, prima
     della prova del backup), e poi a ogni foto o file saltato perché manca. La foto o il file che supera la soglia non ha
     il suo avviso: al suo posto c'è quello sull'archivio. Dopo, nello stesso giro, niente: nessuna foto, nessun orfano.
   - **Il giro finisce senza errore** (il giorno vale fatto, la pulizia non riprova ogni minuto): domani riprova da capo.
     L'avviso è al più uno al giorno con la regola del punto 1. Un errore nello scriverlo ferma il giro con il genere
     `database`, come gli altri avvisi.
   - **Avviso:** risorsa `photo_retention`, id `media`, esito `skipped`, attore `retention`; dati `reason`
     (`too_many_missing_files`), `missing_files`, `expected_files`, `message`. Esclusa dalla guardia dell'orologio (D-110)
     come gli altri avvisi; in `/audit` la colonna «Azione» mostra il testo (`etichettaAzione`). Testo **approvato da
     Stefano il 03/12/2026, D-134** (`buste.MsgArchivioFotoMancante`, riga in `docs/manuale/da-scrivere.md`): «Conservazione
     delle foto: mancano molti file delle foto, come se l'archivio fosse vuoto o il disco delle foto non fosse collegato,
     quindi oggi la conservazione si è fermata e le foto restano come sono. Si riprova domani; controlla il disco e, se
     l'avviso torna, avvisa chi ti segue il programma.»

### La soglia: 5 e metà, oppure 50

Il giro si ferma quando i file mancanti sono **almeno 50**, oppure **almeno 5 e almeno la metà** dei file attesi
(`troppiMancanti`, costanti `mancantiMinimi` e `mancantiSempre`).

- **Disco non montato o archivio vuoto:** mancano tutti, quindi la metà è sempre raggiunta; basta che le candidate del
  giorno siano almeno 5. In un negozio con qualche migliaio di foto il primo giro (tutto l'arretrato) ne ha centinaia e un
  giorno normale qualche decina (le buste chiuse 12 o 24 mesi prima quel giorno, più i file orfani): il giro si ferma
  con un solo avviso invece di centinaia o migliaia.
- **Qualche file tolto a mano** con l'archivio al suo posto: sotto il 50% e sotto 50 file resta il comportamento della
  144b, un avviso per foto, e le altre vanno avanti. I file orfani contano fra gli attesi: un archivio pieno abbassa la
  frazione.
- **Il minimo di 5** evita che un solo file mancante su una o due candidate (100%) diventi un avviso «archivio» che
  nasconde quale foto; sotto 5 al massimo 4 avvisi per foto.
- **Il tetto di 50** limita gli avvisi in un giorno anche quando la frazione non scatta (arretrato grande con tanti file
  persi): oltre 50 file spariti in un giorno con l'archivio presente il problema è dell'archivio, non delle foto. Il prezzo:
  finché quei file mancano il giro si ferma ogni giorno con l'avviso sull'archivio (domanda 2).

### Il disco smontato: cosa faceva il codice della 144b e cosa fa ora

- **Prima (144b), cartella presente e vuota** (un punto di montaggio senza disco): `Oggetti()` non trova niente, quindi
  nessun orfano; le foto nell'ordine dell'id: **quelle di 24 mesi si cancellano** (la cancellazione non legge il file:
  la riga va via, la chiave in coda, la coda trova il file assente e chiude la richiesta), quelle da comprimere si
  saltano con un avviso ciascuna. Gli id più bassi sono le buste più vecchie, quindi in un negozio vero tutte le
  cancellazioni del giorno passavano **prima** della prima foto da comprimere: un conto solo durante il giro sarebbe
  arrivato tardi. Danno pratico piccolo (le righe erano comunque da cancellare, i file sul disco smontato diventano orfani
  e vanno via quando il disco torna, dopo un backup), ma è proprio il «nel dubbio no» che manca.
- **Ora:** il conto in partenza guarda anche le foto da cancellare, quindi con il disco smontato il giro si ferma **prima
  di qualunque cancellazione** e prima della prova del backup (che rilegge tutto l'archivio del backup). Durante il giro
  il conto continua per il disco che si stacca a metà: le foto lavorate prima della soglia restano lavorate (compresse o
  cancellate con un file presente, o saltate con il loro avviso), da lì in poi niente.
- **Cartella dell'archivio che non c'è proprio** (non solo vuota) — *superato dalla seconda parte, sotto*: non cambiava
  rispetto alla 144b. `Manca` dice «no»
  senza la cartella (come `GuastoDelFile`), `Oggetti()` non dà orfani, le foto da cancellare con l'id più basso **si
  cancellano**, poi la prima foto da comprimere ferma il giro con il genere «compressione» (riprova ogni minuto). Lasciato
  così per non cambiare il caso «cartella dell'archivio sparita» della 144b; proposta nella domanda 1.

### Prove

`CGO_ENABLED=0 -tags nodynamic`: `internal/media`, `internal/buste`, `internal/web`, `cmd/gestrip` verdi. Rossi prima del
codice (con le costanti e le funzioni finte, log in `to-be-deleted-after-use/slice-144b-bis/rossi.log`): `TestManca`,
`TestTroppiMancanti`, `TestGiroConservazioneFotoArchivioVuoto`, `…ArchivioSparisceDuranteIlGiro`,
`TestGiroOrfaniArchivioSparisceDuranteIlGiro`, `…AvvisoArchivioNonScritto`, 8 casi su 12 di `…AvvisoOrologioIndietro`
(i 4 «più tardi lo stesso giorno» passavano anche prima), il caso nuovo di `…AvvisiSaltatiOrologioAvanti`,
`TestRegistroAvvisiFotoSaltate`.

- `internal/media/guasto_test.go`: `TestManca` (11 casi: manca con la cartella piena o vuota → sì; file buono, guasto,
  vuoto, una cartella o un link rotto col nome, chiave non valida, cartella mancante, che è un file, senza permesso → no).
- `internal/buste/conservazione_foto_archivio_test.go` (nuovo):
  - `TestTroppiMancanti` (i bordi: 4/4, 5/5, 5/10, 5/11, 6/12, 6/13, 49/1000, 50/1000…);
  - `TestGiroConservazioneFotoArchivioVuoto`: sei candidate senza file, **le prime due da cancellare**: nessun errore, un
    avviso esatto (6 su 6), nessun avviso per foto, niente cancellato o compresso, compressore mai chiamato; stesso giorno
    (anche alle 23:30 di Roma) niente, il giorno dopo (00:30 di Roma) un avviso;
  - `TestGiroConservazioneFotoArchivioFileCondivisi`: cinque file mancanti, ognuno di due foto, più cinque foto con il
    file: 5 su 10 file (non 15 foto), il giro si ferma;
  - `TestGiroConservazioneFotoPocheMancanti`: 4 su 4, 5 su 11, 5 su 10 più un orfano, 5 rovinati su 5 → un avviso per
    foto, nessun avviso sull'archivio, le altre lavorate;
  - `TestGiroConservazioneFotoArchivioSparisceDuranteIlGiro`: i file spariscono alla prima foto; quattro avvisi per foto,
    alla quinta (5 su 10) l'avviso sull'archivio; la foto da cancellare dopo resta, l'orfano non va in coda;
  - `TestGiroOrfaniArchivioSparisceDuranteIlGiro` (sei orfani che spariscono: quattro avvisi, poi l'archivio, 5 su 6) e
    `TestGiroOrfaniRovinatiNonFermano` (cinque rovinati: cinque avvisi, nessuno sull'archivio);
  - `TestGiroConservazioneFotoAvvisoArchivioNonScritto` (trigger: genere «database», niente cambiato);
  - `TestGiroConservazioneFotoAvvisoOrologioIndietro` (punto 1; 4 avvisi × 3 casi): una riga dello stesso avviso tre giorni
    dopo o alle 00:30 di Roma del giorno dopo → oggi **una** riga nuova in tre giri; una riga alle 23:00 di Roma dello
    stesso giorno → nessuna.
- `conservazione_foto_salta_test.go`: `TestGiroConservazioneFotoAvvisiSaltatiOrologioAvanti` anche con
  `photo_retention.media_missing` (D-110). `internal/web/registro_test.go`: `TestRegistroAvvisiFotoSaltate` con la riga
  nuova e `photo_retention.media` fra le vicine che mostrano il nome.

### Mutazioni

Con `to-be-deleted-after-use/slice-144b-bis/muta.py` (test mirati del pacchetto, file rimesso e impronta confrontata dopo
ognuna; alla fine i quattro file uguali a `sha-prima.txt`), log in `muta.log`.

**23 valide: 22 uccise, 1 equivalente, 0 vive.**

- **Uccise (22):** in `Manca` chiave non controllata (M1), cartella non controllata (M2), ogni errore di `Lstat` preso per
  «manca» (M3), `Lstat` → `Stat` (un link rotto «manca», M4); in `troppiMancanti` i tre bordi `>=` → `>` (M5 tetto, M6
  minimo, M7 metà) e `||` → `&&` (M8); i file orfani tolti dagli attesi (M9) o le foto contate invece delle chiavi
  (M10b, solo con `…ArchivioFileCondivisi`); il conto in partenza ignorato (M11: con il disco vuoto le due foto di 24
  mesi si cancellavano prima della soglia); il conto durante il giro tolto per le foto (M12) o per gli orfani (M14);
  anche i file rovinati contati, per le foto (M13) o per gli orfani (M15); l'errore dell'avviso sull'archivio ignorato
  (M16); il giro fermato non riconosciuto (M17: usciva con un errore senza avviso); in `avvisoGiaOggi` il limite di fine
  giorno tolto (M18, il caso dell'orologio tornato indietro) o quello d'inizio (M19), la fine del giorno in UTC invece che
  a Roma (M22); l'azione nuova contata dalla guardia dell'orologio (M20); l'etichetta in `/audit` tolta (M21).
- **Equivalente (1):** M10 (il `continue` sulle chiavi già viste tolto: la mappa conta comunque ogni chiave una volta;
  il `continue` risparmia solo un secondo `Lstat`).

### Domande per il coordinatore

1. *(Decisa: D-135 aggiornata, seconda parte sotto.)* **Cartella dell'archivio che non c'è** (sopra): oggi le cancellazioni con l'id più basso passano, poi il giro si ferma
   alla prima compressione. **Raccomandazione:** trattarla come l'archivio vuoto (con candidate presenti, la cartella
   mancante o che non è una cartella → avviso sull'archivio, niente cancellato); cambia il caso «cartella dell'archivio
   sparita» di `TestGiroConservazioneFotoNonSaltaGliErroriDelSistema` (da genere «compressione» ad avviso). Non fatto
   perché la D-135 dice che il resto della 144b non cambia.
2. *(Superata dalla seconda parte: i file noti come persi non contano più.)* **Il tetto di 50 può fermare il giro per giorni** se più di 50 file sono davvero persi con l'archivio presente (finché
   qualcuno non rimette i file o toglie le foto: anche a 24 mesi le foto da cancellare senza file contano nel conto in
   partenza, quindi da sole non escono mai; corretto dal revisore, vedi «Revisione 144b-bis»). **Raccomandazione:** tenerlo; l'avviso dice di
   controllare il disco, ed è il caso in cui deve guardare qualcuno.
3. **Testo dell'avviso:** approvato da Stefano il 03/12/2026 insieme agli altri (D-134).

### Race e check

`CGO_ENABLED=1 -race -tags nodynamic` sui test della conservazione, di `media` e del registro: verde
(`to-be-deleted-after-use/slice-144b-bis/race.log`). `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` nel worktree:
**rosso al primo giro solo per gofmt** (allineamento di una riga in `registro_test.go`), **verde al secondo**
(`check.log`). Voci 353: chiuse 59, rosse 0, parziali 201, aperte 82, fuori v1 11 (uguali alla 144b); segreti e dati
veri OK.

### Revisione 144b-bis

Revisore Opus, 03/12/2026, nel worktree `wt-144b-bis`. Temporanei in `to-be-deleted-after-use/slice-144b-bis/`
(`muta-revisore.py`, `muta-revisore.log`, `race-revisore.log`, `check-revisore.log`).

**Verificate e giuste:** «oggi» come giorno del negozio (`creato_il` in UTC a lunghezza fissa, `FormatoIstante`, confronto
fra stringhe corretto; la mezzanotte di Roma non è mai ambigua, i giorni di 23 e 25 ore sono giusti); la soglia; il conto
in partenza prima della prova del backup e di ogni cancellazione; un errore di sistema o del database non diventa mai
«manca» (`Manca` dà «no», `GuastoDelFile` non dà `file_missing`); giro fermato = nessun errore e giorno fatto; l'avviso
fuori dalla guardia dell'orologio come gli altri; D-130, D-134, D-110 invariati. Costo del conto in partenza: due
chiamate di sistema per chiave diversa (`Stat` della cartella e `Lstat` del file), **fuori da ogni lucchetto e
transazione**; con qualche migliaio di candidate pochi millisecondi.

**Rilievi**

- **MEDIA, non corretto (scelta di prodotto):** la cartella dell'archivio che **non c'è** (per esempio `media` è un link
  a un disco non montato, o la cartella è stata spostata) non ferma il giro: provato con una sonda, 6 foto da cancellare
  e 4 da comprimere senza cartella → le 6 righe cancellate e 6 chiavi in coda, poi errore «compressione» alla prima da
  comprimere, ogni minuto. È la domanda 1 qui sopra, già scritta dall'implementatore; la confermo e la raccomando.
  (`internal/media/archivio.go` `Manca`, `conservazione_foto_cancella.go` `mancantiInPartenza`.)
- **MEDIA, non corretto (scelta di prodotto):** il blocco è **appiccicoso**. Le foto saltate perché manca il file restano
  candidate ogni giorno (da comprimere fino ai 24 mesi, poi da cancellare, e anche allora contano nel conto in partenza),
  mentre le candidate nuove sono quelle del giorno. Quindi bastano **5 file davvero persi** con l'archivio al suo posto
  perché il giro si fermi ogni giorno in cui le altre candidate sono al più 5 (in un negozio piccolo, quasi sempre), e
  **per sempre**, finché qualcuno non rimette i file o toglie le foto: niente compresso, niente cancellato, nessun orfano
  in coda. Va nella direzione sicura (non si perde niente) ma la conservazione può restare spenta in silenzio a parte
  l'avviso quotidiano. Proposte: contare nella soglia solo i mancanti che **non** erano già mancanti il giorno prima
  (serve uno stato), oppure fare la frazione sui file dell'archivio e non sulle candidate del giorno. Corretta la frase
  della domanda 2 («finché le loro foto non arrivano ai 24 mesi») che era sbagliata.
- **BASSA, non corretto:** il disco che si stacca **a metà giro** non ferma le foto da cancellare (non leggono il file):
  vengono cancellate finché non arrivano abbastanza foto da comprimere o orfani mancanti. Danno pratico nullo (righe già
  da cancellare, backup provato), detto nella ricevuta solo per le foto lavorate prima della soglia.
- **BASSA, non corretto:** con il giro fermato a metà, `GiroConservazioneFoto` restituisce il numero delle foto lavorate
  prima; nessun test lo controlla (mutazioni R8, R9 vive). Serve solo al registro della pulizia.
- **BASSA, corretto (test):** mancavano tre prove, aggiunte: `TestManca` con la cartella dell'archivio che è un link a
  una cartella vuota (il caso vero del disco montato altrove; uccide `Stat`→`Lstat` sulla cartella, R10);
  `TestAvvisoGiaOggiCambioDellOra` (giorni di 25 e 23 ore; uccide «domani = oggi + 24 h», R15);
  `TestGiroConservazioneFotoArchivioRifiutateNonFermano` (cinque foto rifiutate dal processo delle immagini non sono
  file mancanti; uccide `!= file_corrupt` al posto di `== file_missing`, R17).

**Mutazioni del revisore (16 valide):** 13 uccise (R2, R3, R4, R5, R6, R13, R18, R19, R20, R21; R10, R15, R17 solo con
i test aggiunti), 1 viva di bordo trascurabile (R1: `creato_il < fine` → `<=`, cambia solo una riga scritta al
microsecondo esatto della mezzanotte successiva), 2 vive (R8, R9: il numero restituito dal giro fermato, rilievo BASSO
sopra). File di codice rimessi uguali (impronte in `sha-revisore-prima.txt`).

**Race e check:** `-race` sui test nuovi verde (`race-revisore.log`); `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` nel worktree **verde al primo giro** (`check-revisore.log`); voci 353: chiuse 59, rosse 0, parziali 201, aperte 82, fuori v1 11 (uguali). Circa 110k token e 30 minuti di orologio.

## 144b-bis, seconda parte (D-135 aggiornata)

- **Fonte:** D-135 aggiornata dal coordinatore il 03/12/2026 sulle due MEDIE della «Revisione 144b-bis»: (a) la cartella
  dell'archivio che non c'è vale come archivio vuoto; (b) il blocco si sblocca da solo, perché i file «noti come persi»
  non contano nel conto in partenza. Le due BASSE del revisore restano solo scritte (sopra). Il resto della 144b e della
  prima parte non cambia, tranne quello scritto qui.

### (a) La cartella dell'archivio che non c'è

- **`media.Archivio.Disponibile()`** (nuovo): «sì» se la cartella c'è e ha almeno un oggetto (un file con il nome di
  una chiave, regolare, non vuoto; si ferma al primo); «no» senza errore se la cartella non c'è (`ENOENT`: anche `media`
  come link a un disco non montato, o la cartella spostata) o non ha nessun oggetto; **un errore, mai «no»**, se al
  posto della cartella c'è un file (`ErrNonCartella`), se la cartella non si apre o non si elenca, o se un nome non si
  guarda (permessi, `EIO`).
- **Il conto in partenza** (`mancantiInPartenza`): con almeno una foto candidata e l'archivio non disponibile il giro si
  ferma **anche sotto la soglia** (5 e metà, o 50): senza cartella, o con la cartella senza un solo file, non è colpa di
  nessun file e la soglia non serve. Avviso sull'archivio con `reason` **`media_unavailable`**, `missing_files` ed
  `expected_files` uguali al numero delle chiavi delle foto candidate, senza `missing_keys`; nessuna cancellazione, giro
  senza errore, al più un avviso al giorno.
- **Gli errori di sistema non diventano «manca»:** un errore di `Disponibile` non decide niente e il giro va avanti come
  nella 144b, fermandosi dove quell'errore lo ferma, con il suo genere: la cartella che è un file ferma il giro alla scelta
  degli orfani (genere «archivio») o, con la chiave della cancellazione rovinata, alla prima foto da comprimere
  («compressione»); la cartella senza permessi alla prima foto da comprimere («compressione», caso della 144b invariato).
- **Cambia un caso della 144b:** «cartella dell'archivio sparita» esce da `TestGiroConservazioneFotoNonSaltaGliErroriDelSistema`
  (era: genere «compressione», ogni minuto, con le foto da cancellare con l'id più basso già cancellate) ed entra in
  `TestGiroConservazioneFotoCartellaArchivioAssente` (avviso sull'archivio, nessuna cancellazione, nessun errore).
- **Conseguenza da sapere:** anche **una sola** foto candidata con l'archivio senza nessun file ferma il giro. In un
  negozio vero l'archivio non è mai vuoto se ci sono foto; nei test alcune prove con poche foto hanno ora una foto in più,
  non candidata, che tiene l'archivio non vuoto (`TestGiroConservazioneFotoPocheMancanti` e il caso «foto saltata» di
  `…AvvisoOrologioIndietro`).
- Durante il giro non cambia niente: la cartella che sparisce a metà fa fermare la prima foto da comprimere con
  «compressione», come nella 144b (`GuastoDelFile` dice «no» senza la cartella).

### (b) I file noti come persi

- **Quali:** `fileNotiPersi` legge le chiavi degli avvisi `photo_retention.compression_skipped` (`storage_key`) e
  `media.orphan_skipped` (l'id) con `reason` = `file_missing`, e quelle elencate in **`missing_keys`** di un avviso
  sull'archivio `too_many_missing_files`, tutti scritti **prima della mezzanotte di Roma di oggi**. Gli avvisi di oggi
  non contano: un secondo giro dello stesso giorno conta ancora i file che il primo ha trovato mancanti.
- **Perché anche `missing_keys`:** senza, cinque file persi con poche altre candidate fermano il giro il primo giorno
  **prima** di scrivere gli avvisi per foto, quindi non diventerebbero mai noti e il blocco resterebbe per sempre. Per
  questo l'avviso `too_many_missing_files` ora elenca le chiavi mancanti (in ordine); `media_unavailable` no, così un disco
  smontato non rende «noti» i suoi file.
- **Nella soglia** (raccomandazione del coordinatore, seguita): i noti escono **sia dai mancanti sia dagli attesi**; la
  metà si calcola sui file non noti. I file orfani scelti contano sempre fra gli attesi (ci sono: non sono mai «persi»).
  Durante il giro un file noto che manca non aumenta il conto e riceve il suo avviso per foto, al più uno al giorno, come
  nella 144b.
- **Il disco smontato dopo qualche file noto** si ferma lo stesso: con la cartella vuota o assente per la regola (a); con
  l'archivio presente e i file nuovi mancanti per la soglia sui non noti.
- **Errori:** un errore nel leggere gli avvisi passati è un errore del database (genere `database`), prima di toccare
  qualcosa.
- **Costo:** una lettura di `eventi_audit` per giro sulle righe di prima di oggi (indice su `creato_il`), fuori da
  lucchetti e transazioni.

### Prove (seconda parte)

Rossi prima del codice (con `Disponibile` finta che dice sempre «sì», log `slice-144b-bis/rossi-2.log`): 7 casi di
`TestDisponibile`, `…CartellaArchivioAssente` (4), `…FilePersiNoti` (2), `…DiscoSmontatoDopoFileNoti` (3),
`…NotiNonLeggibili`, e i test della prima parte con le chiavi nell'avviso.

- `internal/media/guasto_test.go`: `TestDisponibile` (11 casi: un oggetto, un oggetto fra 300 temporanei, cartella che
  manca, link a un disco non montato o montato, cartella vuota, solo nomi che non sono oggetti, cartella che è un file,
  che non si elenca, che non si attraversa).
- `internal/buste/conservazione_foto_archivio_test.go`:
  - `TestGiroConservazioneFotoCartellaArchivioAssente`: **il caso del revisore, 6 da cancellare e 4 da comprimere**, con
    la cartella spostata o con `media` come link a un disco non montato: niente cancellato, un avviso `media_unavailable`
    (10), nessun errore, nessun avviso nel secondo giro; e una sola foto da cancellare con la cartella spostata o vuota;
  - `TestGiroConservazioneFotoCartellaArchivioErrori`: la cartella che è un file ferma con «archivio» o, con la chiave
    rovinata, «compressione»; niente avviso, niente cancellato;
  - `TestGiroConservazioneFotoFilePersiNoti`: 5 file persi con 2 altre candidate (primo giorno fermo, chiavi
    nell'avviso) o con 6 (primo giorno avvisi per foto); **dal giorno dopo il giro non si ferma**, le altre foto si
    cancellano, le cinque hanno un avviso al giorno ciascuna;
  - `TestGiroConservazioneFotoDiscoSmontatoDopoFileNoti` (**il test del coordinatore**): primo giorno 5 persi su 11; il
    secondo giorno sei foto nuove da cancellare e il disco smontato (cartella vuota o assente → `media_unavailable`, 11)
    o solo i file nuovi spariti con l'archivio presente (6 su 7 non noti → `too_many_missing_files`): fermo, niente
    cancellato, l'orfano resta;
  - `TestGiroConservazioneFotoNotiSoloDeiGiorniPrima` (gli avvisi di oggi non rendono noto un file: secondo giro dello
    stesso giorno fermo) e `TestGiroConservazioneFotoNotiSoloFileMancanti` (le foto rifiutate non sono note come perse);
  - `TestGiroConservazioneFotoNotiNonLeggibili`: una riga d'audit con dati non JSON (scritta con
    `ignore_check_constraints`) → genere «database», niente cambiato.
- Ritoccati: `avvisoArchivioAtteso` ora vuole le chiavi; `TestGiroConservazioneFotoArchivioVuoto` (cartella vuota) dà ora
  `media_unavailable`; in `TestGiroConservazioneFotoNonSaltaGliErroriDelSistema` tolto il caso «cartella sparita» e
  corretto il commento.

### Mutazioni (seconda parte)

Con `to-be-deleted-after-use/slice-144b-bis/muta2.py`, log `muta2.log`, impronte `sha-prima-2.txt`.

**20 valide: 19 uccise, 1 equivalente, 0 vive.** N7 non compilava (variabile non usata), rifatta come N7b. N8 e N19
erano vive al primo giro: uccise con due test aggiunti (`…ArchivioVuotoSenzaCandidate`, `…ArchivioAssenteFileCondiviso`).

- **Uccise (19):** in `Disponibile` la cartella che manca presa per errore (N1), un nome che non si guarda saltato invece
  di dare errore (N3), un file vuoto preso per oggetto (N4), un nome che non è una chiave preso per oggetto (N5), la fine
  dell'elenco presa per «sì» (N6); nel conto in partenza l'errore di `Disponibile` preso per «archivio assente» (N7b: la
  cartella che è un file o senza permessi diventava un avviso), l'archivio vuoto che ferma anche senza candidate (N8), i
  noti contati fra gli attesi e i mancanti (N9) o durante il giro (N10), l'archivio assente ignorato (N11), l'avviso
  `media_unavailable` non distinto (N12), `missing_keys` non scritto (N13), gli avvisi per foto (N14) o sull'archivio
  (N15) di oggi presi per noti, ogni motivo e non solo `file_missing` (N16), le chiavi di `missing_keys` non lette (N17),
  l'errore della lettura degli avvisi passati ignorato (N18), le foto contate al posto delle chiavi nell'avviso
  dell'archivio assente (N19), «oggi» come l'istante e non come la mezzanotte di Roma (N20).
- **Equivalente (1):** N2 (il controllo «è una cartella» tolto da `Disponibile`: su un file `Readdirnames` dà comunque un
  errore, e un errore resta un errore).

### Race e check (seconda parte)

`CGO_ENABLED=1 -race -tags nodynamic` sui test della conservazione e di `media`: verde (`slice-144b-bis/race-2.log`).
`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` nel worktree: **verde al primo giro** (`check-2.log`); voci 353: chiuse
59, rosse 0, parziali 201, aperte 82, fuori v1 11 (uguali); segreti e dati veri OK.

### Domande (seconda parte)

1. **Testo dell'avviso:** lo stesso per `media_unavailable` e `too_many_missing_files`; approvato da Stefano il
   03/12/2026 per tutti e due i motivi (D-134).
2. **La cartella senza permessi** resta come nella 144b: le foto da cancellare con l'id più basso passano, poi la prima
   da comprimere ferma il giro con «compressione». La D-135 aggiornata chiede che resti un errore col suo genere, ed è
   così; fermare il giro prima di ogni cancellazione con il genere «archivio» sarebbe più prudente, ma cambia il genere
   di un caso della 144b. **Raccomandazione:** lasciarlo; un permesso tolto sulla cartella è raro e si vede nel registro.
3. **`missing_keys` lunghe:** l'avviso `too_many_missing_files` elenca tutte le chiavi non note che mancano (65 byte
   l'una). Con l'archivio presente sono poche; nel caso peggiore (centinaia di file persi in un giorno con l'archivio al
   suo posto) la riga d'audit pesa qualche decina di KB, una volta. **Raccomandazione:** accettarlo.

### Revisione della seconda parte

Revisore Opus, 03/12/2026, nel worktree `wt-144b-bis`. Temporanei in `to-be-deleted-after-use/slice-144b-bis/revisore-2/`
(`diff-prima.patch`, `sha-prima.txt`, `muta.py`, `muta.log`, `race.log`, `check.log`, `sonda_revisore_test.go.txt`: le
due sonde qui sotto, tolte dal pacchetto).

**Verificate e giuste:** `Disponibile` (ENOENT anche del link a un disco non montato → «no»; cartella vuota, con solo
sottocartelle, temporanei, nomi non chiave o file vuoti → «no»; file al posto della cartella, cartella che non si apre,
non si elenca o un nome che non si guarda → errore, mai «no»); un errore di `Disponibile` non decide niente; il disco
smontato **senza nessun file** ferma il giro anche con tutte le candidate note (prova aggiunta, sotto); il conto in
partenza resta prima della prova del backup e di ogni cancellazione; i noti escono da mancanti e attesi; gli avvisi di
oggi non rendono noto un file; `media_unavailable` non scrive chiavi; D-130, D-110 (azione nuova fuori dalla guardia),
avvisi della 144b e prima parte invariati. Costo di `Disponibile`: si ferma al primo oggetto (di solito il primo blocco
di 256 nomi); trascurabile accanto a `Oggetti()`, che lo stesso giro già fa su tutta la cartella.

**Rilievi**

- **ALTA, non corretta (scelta di prodotto): il disco smontato smette di bloccare dal secondo giorno se nella cartella
  c'è anche un solo file.** Con il disco staccato il programma continua a salvare le foto nuove nel punto di montaggio
  vuoto (e `Salva` fa `MkdirAll`, quindi ricrea anche la cartella «spostata»). Allora `Disponibile` dice «sì», il primo
  giorno il giro si ferma con `too_many_missing_files` ed elenca in `missing_keys` **tutte** le chiavi delle candidate;
  dal giorno dopo sono tutte «note come perse» e, senza abbastanza candidate nuove (meno di 5), il giro va avanti con il
  disco ancora staccato. Sonda (2 da cancellare e 4 da comprimere senza file, una foto nuova col file): giorno 1 un
  avviso sull'archivio; **giorno 2 le 2 foto da cancellare vengono cancellate** e le 4 da comprimere hanno il loro avviso
  per foto, e così ogni giorno (4, 8, 12 avvisi). Le chiavi restano note per sempre, quindi anche un distacco futuro
  non le conta più. Danno sui dati piccolo (righe già da cancellare, i file veri sul disco diventano orfani e vanno via
  dopo un backup), ma è proprio il caso «il disco smontato il secondo giorno deve bloccare lo stesso», e con un arretrato
  grande gli avvisi per foto tornano a centinaia al giorno. (`conservazione_foto_cancella.go` `fileNotiPersi` riga 442 e
  `fermo`; `media/archivio.go` `Disponibile` riga 396.) **Proposte:** (1) nel conto in partenza contare anche un
  campione di foto **non candidate** caricate prima di oggi (per esempio le ultime 20 con il file): con il disco staccato
  mancano anche quelle e il giro si ferma, indipendentemente dai noti e dalle candidate del giorno; (2) oppure non rendere
  note le chiavi di un avviso `too_many_missing_files` che ha superato la metà con molti file (tenere solo gli avvisi per
  foto e gli avvisi sull'archivio piccoli), accettando che un negozio piccolo con 5 file persi resti fermo più a lungo.
  Raccomando la (1).
- **BASSA, non corretta: `fileNotiPersi` legge tutto il registro di 5 anni a ogni giro.** Nessun indice su `azione`; il
  piano usa `eventi_audit_creato` con `creato_il < oggi`, cioè tutte le righe, tre volte (una per ramo dell'`UNION`).
  Sonda con 600.000 righe: circa 0,3 s a giro, a disco caldo. Una volta al giorno va bene, ma quando il giro esce con un
  errore (per esempio niente backup buono) la pulizia lo riprova ogni minuto, e la lettura viene prima della prova del
  backup. Proposte: limitare la finestra (un file perso da compressione ha un avviso nuovo ogni giorno, quindi bastano
  gli ultimi mesi; da decidere con le soglie configurabili), oppure filtrare anche per `risorsa` (usa l'altro indice,
  ma `repair` è comunque grande), oppure un indice su `azione` (migrazione). Dimensione delle righe: `missing_keys` solo
  per le chiavi non note, quindi grande una volta sola (65 byte a chiave), come dice la domanda 3.
- **BASSA, non corretta:** il ramo degli avvisi `media.orphan_skipped` in `fileNotiPersi` è quasi inutile (un file
  orfano scelto c'è per definizione; serve solo se la stessa chiave torna come foto o orfano dopo essere sparita).
  Mutazioni S2 e S4 vive per questo: le lascio come quasi equivalenti.
- **BASSA, non corretta:** un archivio davvero senza file con delle foto candidate (per esempio dopo un import senza i
  file) ferma il giro ogni giorno per sempre, con un avviso al giorno. È la direzione sicura e l'avviso dice di
  controllare il disco; scritto solo perché è un blocco permanente.
- **BASSA, corretta (test):** mancavano due prove, aggiunte.
  `TestGiroConservazioneFotoDiscoSmontatoSoloNoti` (disco smontato, vuoto o spostato, con tutte le candidate note come
  perse: deve fermarsi con `media_unavailable` sulle 5 chiavi; uccide S10, «assente solo con dei file attesi»).
  In `TestDisponibile` un link con il nome di una chiave verso un file pieno fra «i nomi che non sono oggetti» (uccide
  S13, il controllo «file regolare» tolto).

**Mutazioni del revisore (17):** 14 uccise (S3, S5, S6, S7, S8, S9, S11, S12, S14, S15, S17; S10 e S13 solo con le
prove aggiunte), 1 viva di bordo trascurabile (S1: `creato_il < oggi` → `<=`, solo una riga al microsecondo della
mezzanotte), 2 vive quasi equivalenti (S2, S4: il ramo degli orfani, rilievo BASSO sopra), 1 equivalente (S16:
`Readdirnames(256)` → `(1)`). Le prime 17 sono girate con i file rimessi e le impronte confrontate (`sha-prima.txt`,
uguali); S10 e S13 rifatte dopo le prove aggiunte.

**Race e check:** `-race` sui test della seconda parte verde (`revisore-2/race.log`);
`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` nel worktree **verde al primo giro** (`revisore-2/check.log`); voci 353:
chiuse 59, rosse 0, parziali 201, aperte 82, fuori v1 11 (uguali); segreti e dati veri OK. Circa 120k token e 25 minuti
di orologio.

## 144b-bis, terza parte (D-135 aggiornata)

- **Fonte:** D-135 aggiornata dal coordinatore il 03/12/2026 sull'**ALTA** della «Revisione della seconda parte»: con il
  disco staccato `Salva` crea la cartella e salva le foto nuove nel punto di montaggio vuoto, quindi `Disponibile` dice
  «sì»; il primo giorno `too_many_missing_files` rendeva note tutte le candidate e dal secondo, con meno di 5 candidate
  nuove, il giro ripartiva e cancellava con il disco ancora staccato. Le altre BASSE del revisore restano scritte; la
  causa a monte (`MkdirAll` sul punto di montaggio) è la **voce 22** di `docs/domande-aperte.md`, da sistemare al
  passaggio in negozio, non corretta nel codice.

### Cosa cambia

1. **Campione sparso** (`campioneSparso`, `campioneGiu`, nel conto in partenza dopo `Disponibile`): con delle foto
   candidate e l'archivio disponibile, il giro guarda anche **20 foto non candidate** (`foto_buste`, fuori dagli id delle
   candidate), **caricate prima della mezzanotte di Roma di 7 giorni fa**, scelte in ordine di id come la prima di ognuna
   delle 20 parti uguali (deterministico, una query con `row_number()`); con meno foto, tutte. Per ognuna `Manca` (solo
   `Lstat`). Se ne manca **più della metà, con almeno 5**, l'archivio è giù: avviso `media_unavailable` (con
   `sample_missing` e `sample_size` nei dati), **nessuna chiave resa nota**, nessuna cancellazione, giro senza errore, al
   più un avviso al giorno. Un errore della query del campione è del database.
   - **7 giorni esclusi:** con il disco staccato le foto nuove stanno nel punto di montaggio e risulterebbero presenti. Il
     distacco si vede al primo giro dopo (le foto vecchie mancano), e una settimana copre un fine settimana lungo o una
     chiusura senza giri. Oltre i 7 giorni le foto nuove entrano nel campione, ma sono una piccola parte di una storia
     di anni: servono 10 presenti su 20 perché il campione dica «sano».
   - **20 foto:** 20 `Lstat` a giro (niente); abbastanza per «più della metà con almeno 5» senza scattare per qualche file
     perso davvero (`TestGiroConservazioneFotoCampioneSano`: 10 su 20 non fermano).
   - **Poche foto in archivio:** con meno di 5 foto vecchie non candidate il campione non decide mai (non arriva a 5
     mancanti) e restano le regole della prima e seconda parte. È il caso di un negozio appena partito o di un archivio
     quasi tutto recente; lì il difetto dell'ALTA resta possibile (domanda 1).
2. **`media_unavailable` non rende mai note delle chiavi:** non le scrive (seconda parte), e ora `fileNotiPersi` legge
   `missing_keys` solo dagli avvisi `too_many_missing_files` (prova: `TestNotiMaiDaMediaUnavailable`, e
   `fileNotiPersi` vuota dopo ogni giorno della sonda).
3. **`fileNotiPersi` solo sugli ultimi 30 giorni** del negozio (dalla mezzanotte di Roma di 30 giorni fa a quella di
   oggi, `notiGiorni`). **Motivo:** un file noto che manca ancora riceve un avviso per foto ogni giorno in cui il giro
   lavora, quindi resta noto finché manca; la finestra limita la lettura del registro (BASSA della revisione: anni di
   righe, tre volte) e fa scadere le chiavi di un vecchio avviso sull'archivio. **Giro fermo per più di 30 giorni**
   (archivio giù, quindi nessun avviso per foto): i file tornano «non noti» e la soglia si rifà su di loro; se sono
   abbastanza il giro si ferma con `too_many_missing_files` e li elenca di nuovo, e dal giorno dopo sono noti
   (`TestGiroConservazioneFotoNotiScadutiDopoTrentaGiorni`).

### Prove (terza parte)

Rossi prima del codice con funzioni finte (`slice-144b-bis/rossi-3.log`): tutti i test nuovi tranne
`…CampioneSano` (che documenta il comportamento sano, verde anche prima).

- `internal/buste/conservazione_foto_campione_test.go` (nuovo):
  - `TestCampioneSparso` (101 foto vecchie e 10 recenti: le 20 attese, la foto un microsecondo prima del limite dentro,
    quelle dal limite fuori; con 51 candidate escluse le 20 del resto; con 95 escluse tutte le 6 rimaste) e
    `TestCampioneGiu` (bordi 4/4, 5/5, 5/9, 5/10, 10/20, 11/20);
  - `TestGiroConservazioneFotoDiscoStaccatoDaTreGiorni` (**il test del coordinatore**): 20 foto di storia, 2 da
    cancellare e 4 da comprimere, chiavi rese note tre giorni fa da un avviso `too_many_missing_files`, disco staccato
    (file tolti) e 3 o 25 foto nuove salvate nel punto di montaggio negli ultimi tre giorni: due giorni di fila
    `media_unavailable` (20 su 20), senza chiavi, niente cancellato;
  - `TestGiroConservazioneFotoSondaDiscoSmontatoConUnFileNuovo` (**la sonda del revisore**, adattata con le 20 foto di
    storia): quattro giorni, ogni giorno `media_unavailable`, le 2 da cancellare restano, nessun avviso per foto, nessun
    file noto;
  - `TestGiroConservazioneFotoCampioneSano`, `TestNotiMaiDaMediaUnavailable`, `TestNotiUltimiTrentaGiorni` (i bordi
    della finestra per i tre tipi di avviso: mezzanotte di 30 giorni fa dentro, un microsecondo prima fuori, oggi fuori),
    `TestGiroConservazioneFotoNotiScadutiDopoTrentaGiorni`.
- Senza la storia (la sonda com'era) il giro **non** si ferma dal secondo giorno: è il caso «poche foto in archivio»,
  domanda 1.

### Mutazioni (terza parte)

Con `slice-144b-bis/muta3.py`, log `muta3.log`, impronte `sha-prima-3.txt`.

**14 valide: 14 uccise, 0 equivalenti, 0 vive.** In `campioneGiu` i tre bordi (P1 `>=` → `>` sul minimo, P2 `>` →
`>=` sulla metà, P3 `&&` → `||`); nel campione le foto recenti non escluse (P4, uccisa anche dal test del disco staccato
con 25 foto nuove), le candidate non escluse (P5), la prima foto della storia saltata (P6), «oggi» al posto di «7 giorni
fa» (P8), l'id delle candidate `null` in JSON (P12, nessuna foto nel campione); il campione ignorato nel giro (P7, uccisa
dal test del coordinatore e dalla sonda); `sample_missing` e `sample_size` non scritti (P11); in `fileNotiPersi` la
finestra di 30 giorni tolta per le foto (P9) o per l'avviso sull'archivio (P14), spostata di un giorno (P13), e
`media_unavailable` letto come `too_many_missing_files` (P10).

### Race e check (terza parte)

`CGO_ENABLED=1 -race -tags nodynamic` sui test della conservazione e di `media`: verde (`slice-144b-bis/race-3.log`).
`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` nel worktree: verde (`check-3.log`); voci 353: chiuse 59, rosse 0,
parziali 201, aperte 82, fuori v1 11 (uguali); segreti e dati veri OK.

### Domande (terza parte)

1. **Poche foto in archivio** (meno di 5 foto non candidate più vecchie di 7 giorni): il campione non decide e il
   difetto dell'ALTA resta possibile (la sonda senza storia cancella dal secondo giorno). Riguarda solo un negozio quasi
   nuovo, dove le foto candidate sono poche per definizione. **Raccomandazione:** accettarlo; la vera difesa è la voce 22
   (montaggio controllato dal servizio).
2. **Solo `foto_buste` nel campione:** le foto delle vendite e i documenti stanno nello stesso archivio ma non entrano.
   **Raccomandazione:** bastano (sono le foto con anni di storia).
3. **Testo dell'avviso:** approvato da Stefano il 03/12/2026 (D-134), come prima.

### Revisione della terza parte

Revisore Opus, 03/12/2026, nel worktree `wt-144b-bis`. Temporanei in `to-be-deleted-after-use/slice-144b-bis/revisore-3/`
(`diff-prima.patch`, `sha-prima.txt`, `muta.py`, `muta.log`, `check.log`, `sonda_revisore3_test.go.txt`: le sonde qui
sotto, tolte dal pacchetto).

**Verificate e giuste:** con il disco staccato e la storia normale il campione ferma il giro ogni giorno, anche con le
candidate già note da un vecchio `too_many_missing_files`, con le foto nuove nel punto di montaggio e con le buste nel
cestino (le loro foto restano nel campione e il loro file manca); `media_unavailable` non rende note chiavi; la query
(`row_number()` sugli id, quindi i buchi negli id non contano; il limite alla mezzanotte di Roma di 7 giorni fa, stesso
formato di `creato_il`; le candidate escluse per id; l'id condiviso da più righe con la stessa chiave non cambia niente);
con l'archivio sano il campione non scatta da solo: le foto cancellate dalla conservazione escono dal campione con la
loro riga, quelle compresse ci restano con la chiave nuova e il file nuovo (sonda B: 6 cancellate e 20 compresse il
primo giorno, poi tre giorni con 2 cancellate ciascuno, nessun avviso sull'archivio); righe senza file legittime ci sono
solo dopo un import con file mancanti (l'import li copia e li segna nel report) o un file perso davvero. La finestra di 30
giorni: bordi giusti, il blocco non diventa permanente (un file noto che manca ha un avviso per foto ogni giorno in cui il
giro lavora) e l'esclusione non è permanente (scade dopo 30 giorni senza avvisi). `fileNotiPersi` ora usa l'indice su
`creato_il` per 30 giorni invece di tutto il registro (la BASSA della seconda revisione è chiusa). D-130 e D-110 invariate
(l'avviso sull'archivio è fra le azioni della guardia dell'orologio, il campione usa `adesso` e viene dopo la guardia).
Costo del campione: sonda E, 60.000 foto e 5.000 candidate escluse, circa 90 ms a giro (scansione di `foto_buste`, niente
indice su `creato_il`); una volta al giorno va bene, anche con le riprove ogni minuto dopo un errore.

**Rilievi**

- **MEDIA, non corretta (scelta di prodotto): con un distacco lungo il campione si sblocca da solo.** Le foto salvate
  nel punto di montaggio entrano nel campione dopo 7 giorni; quando superano la storia vecchia non candidata il campione
  dice «sano», il giro si ferma una volta con `too_many_missing_files` (chiavi note) e il giorno dopo cancella. Sonda A
  (storia di 20 foto, 2 foto nuove al giorno, 2 da cancellare e 4 da comprimere senza file): `media_unavailable` dal
  giorno 0 al 16, `too_many_missing_files` il 17, **le 2 foto cancellate il giorno 18**. Il tempo è circa «storia vecchia
  diviso foto al giorno, più 7 giorni»: con anni di storia importata sono anni, quindi in negozio è improbabile; in un
  negozio giovane o con poche foto sono settimane. È lo stesso confine della domanda 1 (poche foto), ma dice che la
  difesa non è «sempre» anche con la storia: la vera difesa resta la voce 22. Proposta, se si vuole chiudere anche
  questo: non rendere note le chiavi di un `too_many_missing_files` quando nello stesso giro il campione ha almeno 5
  mancanti (anche se non più della metà). **Raccomando** di accettarlo e scriverlo nella domanda 1.
- **BASSA, non corretta: lo stesso confine al rovescio.** Dopo un distacco lungo, quando il disco torna, le foto salvate
  nel punto di montaggio restano nascoste; se sono più della storia vecchia il campione dice «giù» ogni giorno finché non
  si recuperano. È la direzione sicura e l'avviso dice di controllare il disco; serve la voce 22.
- **BASSA, non corretta: `missing_files` ed `expected_files` dell'avviso fermato dal campione** sono tutte le chiavi
  delle candidate (`fermo()` con `assente`), anche se quei file ci sono: il dato dice «mancano N» quando a mancare sono
  le foto del campione (`sample_missing`). Solo un dato dell'avviso; da guardare con il testo della 146.
- **BASSA, non corretta:** un errore di `Disponibile` non salta il campione (giusto), ma nessuna prova lo dice: vedi la
  mutazione M8.
- **BASSA, corretta (test):** nessuna prova del giro controllava che le candidate si escludano per **id della foto**:
  nei test gli id delle buste coincidono con quelli delle foto, quindi `escluse[i] = f.busta` (M2) restava viva. Aggiunta
  `TestGiroConservazioneFotoCampioneSenzaCandidate` (10 buste vuote per sfasare gli id, 4 foto di storia con il file, 5
  candidate note come perse: archivio sano, 5 avvisi per foto, nessun avviso sull'archivio); uccide M2.

**Mutazioni del revisore (12, `revisore-3/muta.py`, `muta.log`):** 10 uccise al primo giro (M1 `Manca` negato nel
campione, M3 `n + 1` nella distribuzione, M4 6 giorni esclusi, M5 mezzanotte UTC, M6 minimo 4, M7 `sample_*` anche
senza campione, M9 `aggiornato_il` al posto di `creato_il`, M10 campione anche senza candidate, M11 finestra dei noti di
29 giorni, M12 minimo tolto), 1 uccisa dalla prova aggiunta (M2, candidate escluse per id della busta), 1 viva (M8:
con un errore di `Disponibile` il campione si salta; rilievo BASSO sopra). File rimessi e impronte confrontate
(`sha-prima.txt`: diversi solo questa ricevuta e il test aggiunto).

**Check:** `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` nel worktree verde (`revisore-3/check.log`); voci 353:
chiuse 59, rosse 0, parziali 201, aperte 82, fuori v1 11 (uguali); segreti e dati veri OK. Circa 90k token e 35 minuti
di orologio.
