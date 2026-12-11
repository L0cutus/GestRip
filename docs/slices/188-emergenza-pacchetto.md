# 188 — Registro di emergenza: pacchetto PDF con il CSV (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 188,
  scelte tecniche 8, 10, 12; domanda J: prova di firma di Stefano). Via dell'Orchestratore dell'11/12 (ok diretto di
  Stefano), **5ª e ultima del giro** (la 184 è rinviata). Slice ad alto rischio (un pacchetto firmato senza i dati, o
  con dati diversi dal CSV).
- **Voci:** EME-19, EME-20 ed EME-03 escono da `vociDivise` (chiuse; EME-03 confermata dallo strumento); EME-17 in
  `vociDivise` fino alla prova di firma di Stefano; nota di EME-04 aggiornata.
- **D:** **D-187** nuova (coordinatore, 11/12, tecnica): il trailer dell'aggiornamento porta anche `/Info` scritto da
  gopdf come dizionario diretto (la regex `carried/2` dello standalone prende solo un riferimento o un array, e il titolo
  sparirebbe); prima della consegna il Go rilegge il pacchetto e, se l'allegato non torna, dà il 404 comune (lo standalone
  consegnerebbe un pacchetto rotto).
- **Modelli:** implementatore Opus (~277k token / ~23 min, più test e pacchetto della prova); revisione Opus in sola
  lettura (~124k token / 3 min), poi mutazioni. LSP: implementatore 2 chiamate (`findReferences` su `emergenza.CSV` e
  `patternPacchettoEmergenza`; l'indice non vedeva i file nuovi), revisore no.

## Cosa cambia

- `internal/pdf/allegato.go`: `AllegaCSV` porta `PdfAttachment.embed/4`: **aggiornamento incrementale sopra i byte del
  riepilogo** (EmbeddedFile con `/Length` e `/Params /Size`, Filespec, `/Names` nel catalogo aggiornato, xref a 20 byte
  con una sottosezione per oggetto, trailer con `/Size`+2, `/Root`, `/Prev`, `/Info`, `startxref`, `%%EOF`), stesso escape
  delle stringhe. **Rifiuto chiuso** (`ErrNonEstendibile` → 404 comune, mai un pacchetto parziale) per xref a flusso,
  `/Encrypt`, `/Names` già presente, numeri fuori misura; rilettura con `lettura.Allegati` prima della consegna (D-187).
- `internal/pdf/lettura/allegati.go`: `Allegati` (con FlateDecode e tetti), `Titolo` (`/Info` dell'ultimo trailer),
  `Precedente` (i byte prima dell'ultimo aggiornamento).
- `internal/web/emergenza_documenti.go`: `GET /emergenza/{id}/pacchetto.pdf`; **una sola lettura** (`Riepilogo`): lo
  stesso `x` dà il riepilogo e `emergenza.CSV(x.Righe)` (`TestEmergenzaPacchettoUnaSolaLettura`: una riga scritta durante
  la stampa non entra). Nome `pacchetto-evento-<id>.pdf`, allegato `evento-<id>.csv` (`/UF` uguale), tipo `text/csv`,
  descrizione «Corrispettivi emergenza CSV (trasmissione AdE)». Pulsanti «📦 Pacchetto completo (firma)», «📲 Pacchetto:
  Condividi / Stampa» e «Pacchetto · CSV» nello storico, con la rotta.
- Banco: campi nuovi `pdf:allegati` (aggiornamento di un PDF valido con le stesse pagine; per ogni allegato nome, `/UF`,
  tipo, descrizione, `/Size` giusto) e `pdf:allegato:<nome>` (byte dell'allegato, confrontati fra le app); scenario HTTP
  `emergenza-pacchetto`. La catena «allegato identico al CSV dello standalone» è: allegato del Go = allegato dello
  standalone (banco) = CSV dello standalone (per costruzione) = CSV del Go (scenario della 185).
- `docs/SVILUPPO.md`: sezione della 188 con le istruzioni della **prova di firma** (domanda J) per Stefano.
- **Pacchetto per la prova di firma:** `~/Condivisi/GestRip-Go/prova-firma-188/` (fuori dal repo), generato da un test Go
  temporaneo (cancellato) che passa dallo stesso gestore con dati inventati: dall'istanza del banco non si può scaricare
  (nessuna porta sull'host, nessuno strumento nel container del Go). D'accordo col coordinatore.

## Revisione

Nessuna ALTA. Verificati sul codice: una sola lettura; aggiornamento incrementale riga per riga uguale a
`pdf_attachment.ex`; uscita reale di gopdf v0.38.3 (xref classica, `/Info` dentro il trailer); rifiuto chiuso; scenario.
`/Info` diretto: più corretto dello standalone per ISO 32000-1 §7.5.6, ma non conforme a §7.5.5 (riferimento indiretto):
è il punto da guardare nella prova di firma; se va male, `/Info` come oggetto nuovo nell'aggiornamento.
- MEDIA M1 (due differenze senza D): **D-187**.
- BASSE chiuse con test e documenti: B2 (casi dei rifiuti e di `fineDizionario`), B3 (nome del caso «startxref che non
  porta a una xref»), B4 (titolo perso in silenzio se `/Info` non si chiude: solo il titolo, non i dati). B5 (lettore un
  po' indulgente) accettata.
- **In lista per la 189:** B1 (rifiutare se l'xref ha numeri `>= /Size`: oggi gopdf lo scrive giusto, lo standalone ha
  lo stesso buco); B6 (`/Prev` negativo in `lettura/oggetti.go`, probabile panico, codice della 042: prima un test che lo
  provi, poi la correzione).

## Mutazioni

Implementatore, dopo il banco, sui rifiuti di B2: 12 mutazioni, 7 uccise, 5 equivalenti (il rifiuto arriva lo stesso
dalla rilettura o dal controllo dopo; scritto nel commento di `AllegaCSV`). Revisore Opus: **32 mutazioni**, tutte
compilano, **31 uccise**: stessa lettura (seconda `Evento()`), `/Length`, `/Params /Size`, offset di catalogo e spec,
voce xref di 19 byte, `/Prev`, `/Size`+1, `/Info` (riferimento e diretto), `startxref`, `%%EOF`, escape, `/UF`, tipo,
`/Desc`, rifiuti per `/Encrypt` e `/Names`, 500 al posto del 404, ordine delle sottosezioni, FlateDecode, BOM, `Precedente`,
nome del file, link dello storico. Sei di queste sopravvivevano e ora cadono con test nuovi:
`TestAllegaCSVGenerazioneDelCatalogo`, `TestAllegatiTetto`, `TestPrecedenteSuXref`, `TestValoriAllegatiAiBordi` (allegato
vuoto, `/Size` assente, `/UF` diverso da `/F`, pagina sostituita). Sopravvissuta **equivalente**: l'ordinamento della xref
(le voci sono già in ordine in un PDF valido).

## Banco

- **s188a (verde al primo giro):** HTTP 131 scenari, 1751 passi, 0 inattese, 0 errori; browser 58 scenari, 116 viste, 0
  inattese; nota 8 assente. Memoria minima 42 GB, 31 min. Copertura con l'esito: voci 353, chiuse 296, rosse 0,
  parziali 25, aperte 21, fuori v1 11. Dopo il giro solo test e documenti.

## Per il manuale

- Nella pagina dell'evento ci sono «📦 Pacchetto completo (firma)» e «📲 Pacchetto: Condividi / Stampa».
- Il pacchetto è il riepilogo dell'evento con dentro, come allegato, il file CSV `evento-<numero>.csv`; il pacchetto si
  chiama `pacchetto-evento-<numero>.pdf`.
- Il CSV dentro il pacchetto è identico a quello di «⬇ Solo CSV».
- Nello storico, sotto ogni evento, ci sono i link «Pacchetto · CSV».
- Il pacchetto si scarica anche a evento aperto; si firma (firma digitale e marca temporale) dopo la chiusura.
- Se il pacchetto non si può fare, la pagina dice «Documento non disponibile.».
