# 169 — Operatività della home e grandezza della galleria (ADM-03, D-164)

- **Decisione:** piano T4.15 `~/Condivisi/GestRip-Go/piano-T4.15-bozza.md`, approvato da Stefano il 07/12/2026 (A
  opzione (a); B–G come raccomandato); D-164 (accenti della sezione Operatività) registrata dal coordinatore il 07/12.
  Via del coordinatore del 07/12 (ok diretto di Stefano), prima slice della T4.15, 3ª del giro del 7/12.
- **Voci:** ADM-03. Nessuna D nuova (ultima D-167; D-168 in attesa del testo dell'informativa).
- **Modelli:** implementatore Opus (~258k token / ~18 min); revisione e mutazioni Opus (~116k / ~6 min). LSP:
  implementatore no; revisore sì, una volta (`findReferences` su `giorniScadenza`), utile per confermare che lettura e
  scrittura usano la stessa funzione.
- **Riga 169 del piano cambiata (decisione del coordinatore, 07/12, nessuna D):** il piano metteva i valori limite nello
  scenario HTTP `negozio-operativita`, ma lo standalone salva con l'evento LiveView `save_operator`, che in HTTP non ha
  un indirizzo: i valori limite stanno nello scenario browser `operativita-negozio` (solo con i dati, ripristino in
  `finally`, come la 102); lo scenario HTTP prova la lettura della sezione.

## Cosa cambia

- `internal/buste/operativita.go`: `SalvaOperativita` con le regole di `Settings.Operator.put/2` (le stesse funzioni
  della lettura in `indice.go`: `giorniScadenza`, `galleriaDim`): giorni interi fra 1 e 365, «7abc», vuoto o campo
  mancante valgono 7 (non il valore salvato); interruttori accesi solo con «true», «1», «on», casella mancante spenta;
  galleria S/M/L, altrimenti M; un campo lista o mappa vale come mancante. Una transazione con le quattro chiavi e
  `settings.operator_updated` (`{"changed":[…]}`, chiavi confrontate sul testo salvato, `[]` se niente cambia).
- `internal/web/negozio.go`, `pagine/negozio.html`, `app.css`: sezione «Operatività» di `/settings/shop`
  (`#operator-form`), `POST /settings/shop/operativita` solo titolare (riga `save_operator` nella tabella dei
  permessi), 302 con «Impostazioni di operatività salvate.», guasto 200 con «Impostazioni non salvate: riprova.» e i
  valori riletti, catch-all «Richiesta non riconosciuta: nessuna impostazione salvata.».
- **D-164:** «Operatività» (titolo), «…quando non è attivo nessun filtro…», «Salva operatività», «Impostazioni di
  operatività salvate.». Etichette e opzioni (Piccole, Medie, Grandi) come lo standalone.
- Test (`// inventario: ADM-03`, rossi prima del codice): `TestOperativitaSalvaEAudit`, `…GiorniRiportati`,
  `…InterruttoriEGalleria`, `…CambiateSulTestoSalvato`, `…TuttoONiente` (buste); `TestPaginaNegozioOperativita`,
  `TestSalvaOperativitaNegozio`, `TestOperativitaNegozioValoriLimite`, `…ModuliForgiati`, `…SoloTitolare`, `…Guasto`,
  `…SullaHome` (web).
- Banco: HTTP `bench/scenari/negozio-operativita.json` (lettura della sezione, vuoto e con i dati); browser
  `bench/browser/operativita-negozio.json` (0 → 1, 366 → 365, «7abc» → 7, casella tolta → spenta, «X» → M; ripristino
  12/sì/no/M); deviazioni D-164 (3 HTTP, 4 per vista browser); `negozio-dipendente` con il segno ADM-03.
- `docs/SVILUPPO.md`, sezione della slice; `docs/manuale/da-scrivere.md`: «Galleria» diventa «Operatività e galleria
  (slice 057 e 169, D-164) *(per il capitolo 14)*», che scrive la 177.

## Revisione

0 ALTA; 1 MEDIA (lo scenario HTTP non salva: è il cambio della riga 169 deciso dal coordinatore, sopra); 3 BASSE
annotate (coordinatore: «vanno bene annotate»):
- il segno ADM-03 su `negozio-dipendente` dice un po' più di quello che lo scenario prova (solo la pagina rifiutata; il
  salvataggio forzato del dipendente lo prova `TestOperativitaNegozioSoloTitolare`);
- il ripristino del browser riscrive le quattro chiavi e lascia 6 righe `settings.operator_updated` per vista (una
  chiave che mancava diventa scritta, la lettura non cambia); come la stima della 102;
- le chiavi cambiate si decidono dentro la transazione, lo standalone prima: invisibile da fuori, più corretto.
Fedeltà confrontata con `operator.ex` e `shop_live.ex` di `go-baseline`: coincidono, salvo i testi della D-164.

In lista (coordinatore): `pagine/negozio.html` ha già un `</section>` in più dopo la stima; si toglie nella **175**.

## Mutazioni

18 su 18 uccise (limiti 1/365, «on» e «1» tolti, galleria predefinita, registro con tutte le chiavi, confronto sul
valore riparato, solo titolare, messaggio di guasto, catch-all, giorni mancanti = valore salvato, commit anticipato,
casella mancante accesa, nascosto «false» tolto, guasto con 302, accento tolto, `changed` null, opzione scelta fissa).

## Banco

Con il «memoria libera» del coordinatore (~20 GB, carico ~2). **s169a verde al primo giro:**
- HTTP 118 scenari, 1554 passi, 0 inattese; browser 53 scenari, 106 viste, 87 attese, 0 inattese, 0 errori.
- D-164 vista come attesa in `negozio-operativita` (3) e `operativita-negozio` (4 per vista); i valori limite nel
  browser uguali sulle due app.
- `contaRegistro: standalone 323 chiamate, 14.4 s di attesa; go 323 chiamate, 0.1 s`. Nota 8 assente (quinto giro di
  fila). Durata 1752 s; guardia mai scattata (minimo ~16,2 GiB). `banco giu`: «AVANZI: nessuno».
- Copertura con l'esito di s169a: voci 353, chiuse 278 (+1, ADM-03), rosse 0, parziali 17, aperte 47, fuori v1 11.

## Per il manuale

- Nelle impostazioni del negozio, sezione «Operatività» (solo il titolare): i giorni di preavviso delle buste in
  scadenza (da 1 a 365; un valore non valido diventa 7, uno fuori dai limiti il limite più vicino), se la home mostra le
  buste pronte e quelle consegnate quando non è attivo nessun filtro, e la grandezza delle foto nella galleria (Piccole,
  Medie, Grandi). «Salva operatività» conferma con «Impostazioni di operatività salvate.».
