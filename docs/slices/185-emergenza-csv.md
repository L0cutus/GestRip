# 185 — Registro di emergenza: CSV e regole comuni dei documenti (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 185,
  scelte tecniche 10 e 12). Via dell'Orchestratore dell'11/12 (ok diretto di Stefano), **2ª del giro** (la 184 è rinviata:
  le 185–188 non ne dipendono). Slice ad alto rischio (un byte diverso nel file per l'Agenzia).
- **Voci:** EME-18 chiusa; EME-19 in `vociDivise` fino ai PDF (186–188); note di EME-03 ed EME-23 aggiornate. Nessuna D
  nuova.
- **Modelli:** implementatore Opus (~214k token / ~19 min); revisione Opus in due fasi (sola lettura ~108k token / 2 min
  durante il primo giro del banco, poi due test e mutazioni). LSP: implementatore no (grep, sed ed errori del
  compilatore), revisore no.

## Cosa cambia

- `internal/emergenza/documenti.go`: `CSV` e `NomeCSV` copiano `csv_values`/`csv_row`/`csv_field` dello standalone: 14
  colonne con gli stessi nomi, `;`, ogni riga chiusa da `\r\n`, nessun BOM, virgolette solo con `;`, `"`, `\r` o `\n` (le
  interne raddoppiate), importi col punto e il meno davanti (`Importo`), data e ora di Roma dallo stesso istante, cliente
  vuoto se nullo, `riparazione_id` = busta, `storno_di_id` vuoto se non è uno storno.
- `internal/emergenza/letture.go`: `Registro.Evento` legge anche anno, imponibile e busta; pagina e CSV escono da una sola
  lettura; righe dell'evento in ordine di numero e, a parità, di id (coordinatore, 11/12: senza D, lo standalone lascia
  l'ordine al database; da segnalare se il banco ne mostrasse uno diverso a cavallo d'anno).
- `internal/web/emergenza_documenti.go`: `GET /emergenza/{evento}/export.csv` (costante `patternCSVEmergenza`), per tutto
  il personale, senza guscio quindi senza banner, senza riga d'audit, come lo standalone. **Risposta comune dei documenti**
  per 186–188: 404 «Documento non disponibile.» uguale per ogni rifiuto (id come `Id.positive`: «+N» e «00N» valgono,
  zero, negativi e oltre 64 bit no), `no-store`, `no-referrer`, `inline`/`attachment` con `?download=` (con la chiave
  ripetuta vale l'ultima, come Plug); il CSV è sempre `attachment; filename="evento-<id>.csv"`,
  `text/csv; charset=utf-8`.
- Test dei permessi (`ruoli_test.go`, riga EME-18) e della sicurezza (eccezione `no-referrer`); `docs/SVILUPPO.md`,
  sezione della 185.
- Banco: scenario HTTP `emergenza-csv`: il CSV dell'evento 1 della catena confrontato **byte per byte** con lo standalone
  (il campo `corpo` non ha normalizzatori), anche con `?download=`, `%2B1` e `001`; 404 per 999999, testo, 0, -1, 1.5,
  oltre 64 bit. La «riga di un altro evento» del piano non riguarda il CSV: **passa alla 186** (ricevuta), d'accordo col
  coordinatore.

## Differenze dallo standalone accettate (coordinatore, 11/12)

- Il 404 dei documenti esce senza `Content-Length` (`rifiutaDocumento` fa il Flush), come già il documento di cortesia
  delle vendite; lo standalone lo manda. Solo ricevuta.
- Ordine per id a parità di numero (sopra).
- Ragionate dal revisore, già di tutto il Go: con `Accept: text/csv` senza `*/*` lo standalone risponderebbe 406 (`plug
  :accepts`), il Go dà il CSV; nessun browser lo vede.

## Revisione

Nessuna ALTA, nessuna MEDIA. Verificati sul codice a `go-baseline` (302439d): colonne, separatore, virgolette, importi,
Roma, campi vuoti, filtro e ordine, risposta comune, `disposition/1`, scenario davvero byte per byte. BASSE:
- spareggio per id non provato e ritorno all'ora solare non provato: due test aggiunti dopo il primo giro (sotto);
- **in lista per la 188 o la 189:** `riparazione_id` pieno mai confrontato sul banco (la catena ha solo righe libere):
  una riga legata a una busta nell'evento della catena;
- lo scenario gira solo da titolare; il dipendente è provato nei test Go.

## Mutazioni

Revisore Opus, dopo il primo giro del banco: prima due test nuovi (`TestEventoAParitaDiNumeroPerId`: spareggio per id a
parità di numero; ritorno all'ora solare del 25/10/2026 in `TestCSVComeLoStandalone`: 00:30 e 01:30 UTC escono entrambe
02:30, come `Clock.format`), poi **39 mutazioni**, tutte compilano, **36 uccise** (virgolette e raddoppio, `\r\n`, `;`,
segno e punto degli importi, Roma, secondi, `T`, campi vuoti, filtro sull'evento, ordine, «+N», ultima chiave di
`?download=`, no-store, no-referrer, charset, Content-Type sul 404, 500 e 404 scambiati, audit, guscio). Sopravvissute 3,
**equivalenti**: id zero accettato (l'evento 0 non esiste: stesso 404); esito di `ParseInt` ignorato (un id non numerico
dà 0, stesso 404; oltre 64 bit resta rifiutato); `Content-Length` tolto sul 200 (net/http lo rimette). Anche `ORDER BY
numero` senza `id` è equivalente su SQLite (l'indice `(evento, numero)` tiene le chiavi uguali in ordine di rowid); lo
spareggio è comunque fissato dal test (cade con `id DESC` e con `anno_documento`).

## Banco

- **s185a (rosso per una sola attesa dello scenario nuovo):** dopo il login entrambe le app tornano a
  `/emergenza/1/export.csv`, lo scenario si aspettava `/`. Corretta l'attesa. HTTP 128 scenari, 1 inattesa, 0 errori;
  browser verde. Memoria minima 43 GB, 31 min.
- **s185b (verde al secondo giro):** HTTP 128 scenari, 1701 passi, 0 inattese, 0 errori; browser 58 scenari, 116 viste,
  0 inattese; nota 8 assente. Memoria minima 43 GB, 31 min. Copertura con l'esito: voci 353, chiuse 291, rosse 0,
  parziali 26, aperte 25, fuori v1 11.

## Per il manuale

- Il pulsante «⬇ Solo CSV» scarica sempre un file chiamato `evento-<numero>.csv`.
- È il file da caricare sul portale dell'Agenzia delle Entrate: contiene tutte le righe dell'evento, storni compresi.
- Gli importi usano il punto (12.20); date e ore sono quelle italiane.
- Si può scaricare anche con l'evento ancora aperto, sia dal titolare sia dal dipendente.
- Se l'evento non esiste, la pagina dice solo «Documento non disponibile.».
