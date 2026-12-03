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

**Testi (provvisori, scelta di prodotto: li decide Stefano, al più tardi con la 146):**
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
5. **Testi degli avvisi** (sopra): provvisori, da confermare da Stefano, come per la D-130.

## Per il manuale

Riga (144b) aggiunta in `docs/manuale/da-scrivere.md`, sezione del cestino e della conservazione, per il capitolo 12
(146), con i testi provvisori.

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
