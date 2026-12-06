# 165b — Banco browser: il registro letto a pagina pronta (nota 8)

- **Decisione:** Stefano, 06/12/2026 («B dopo la 165 + regola»), sulla proposta
  `to-be-deleted-after-use/proposta-nota8/proposta.md` (opzione B). Slice piccola dello strumento di prova, fuori dal piano
  della T4.13; conta nel tetto di 5 (la 168 slitta al 7/12).
- **Voci:** nessuna voce dell'inventario; nessuna D nuova (ultima D-162).
- **Modelli:** implementatore Opus (~83k token contati dallo strumento / ~6 min); revisione Opus in sola lettura (~56k / ~1
  min), in parallelo al banco come permette il metodo. LSP: non usato.

## Perché

La nota 8 (lo standalone risponde «database is locked»/«Database busy», 500 quasi sempre su `GET /audit`, scenario browser
in timeout) faceva cadere il livello browser in 6 giri su 8 delle ultime slice, sempre su scenari estranei. Causa probabile
(proposta): `contaRegistro` apriva `/audit?action=…`, leggeva subito `#audit-total` e la pagina cambiava dopo pochi
millisecondi, mentre lo standalone faceva `AuditLog.load` (transazione `:immediate` che conta il registro e scrive
`audit.viewed`); il browser la interrompeva a metà e il permesso di scrittura restava preso fino al `busy_timeout` di 5 s.

## Cosa cambia

- `tools/banco/browser/banco.mjs`: `contaRegistro` aspetta `pronta(page, app)` dopo `page.goto` e prima di leggere
  `#audit-total`. Sullo standalone è `.phx-connected`: `AuditLog.load` sta in `handle_params`, che nel mount connesso gira
  prima della risposta al join, quindi la classe compare a transazione chiusa (verificato dal revisore a `go-baseline`). Sul
  Go `page.goto` ha già aspettato il load: nessun cambio. L'app si ricava dall'origine (`APP_DELL_ORIGINE`, riempita da
  `main`); le 82 chiamate non cambiano.
- Riga di misura a fine giro, fuori da `browser.json` e dall'esito confrontato:
  `contaRegistro: standalone N chiamate, X s di attesa; go N chiamate, Y s di attesa`.
- `tools/banco/browser_test.go`: `TestContaRegistroAspettaLaPagina` (controllo statico dell'ordine `page.goto` → `pronta`
  → `#audit-total` e della riga di misura), rosso prima della modifica.
- `docs/SVILUPPO.md`: sezione «Banco browser: il registro letto a pagina pronta (slice 165b, nota 8)».

## Revisione

0 ALTA, 0 MEDIA, 3 BASSE, nessuna da correggere:
- BASSA: ora sullo standalone si legge il totale del render connesso, qualche decina di millisecondi più tardi; un'azione
  scritta da un lavoro asincrono può comparire una riga prima di come compariva. È più vicino al Go; se un confronto cambia
  in un giro, la causa può essere questa.
- BASSA: nello scenario del profilo negozio (`banco.mjs` ~3683) il `pronta` dopo `contaRegistro` ora è ridondante; innocuo.
- BASSA: il test statico vuole la firma esatta di `contaRegistro`: rinominando un parametro cade con «non trovata».
- Il numero letto non cambia per `audit.viewed`: il totale si conta prima dell'insert, il filtro per azione lo esclude e
  nessuna chiamata conta `audit.*`.

## Mutazioni

Nessuna mutazione automatica (strumento di prova in JavaScript). Il test statico è stato visto rosso sul codice di prima.

## Banco

Con il «memoria libera» del coordinatore (Basalt a 2 slot accesa, Strata spenta, 27 GB, disco al 70%). **s165c verde al
primo giro, nota 8 non comparsa** (0 righe busy/locked nel log dello standalone):
- HTTP 117 scenari, 1551 passi, 0 inattese; browser 52 scenari, 104 viste, 77 attese, 0 inattese, 0 errori.
- **Misura:** `contaRegistro: standalone 319 chiamate, 15.8 s di attesa; go 319 chiamate, 0.2 s di attesa` (~50 ms per
  lettura sullo standalone). Durata di `banco esegui`: 1767 s (29,5 min); per 164 e 165 non era registrata (stima
  abituale 25-30 min), quindi il costo misurabile è l'attesa, circa l'1% del giro. Un giro verde da solo non prova che la
  nota 8 sia sparita: si guarda nei prossimi giri.
- Guardia mai scattata (minimo ~26,1 GiB). `banco giu`: «AVANZI: nessuno».
- Copertura con l'esito di s165c: voci 353, chiuse 275, rosse 0, parziali 17, aperte 50, fuori v1 11.

## Per il manuale

Niente di visibile a chi usa il programma: cambia solo lo strumento di prova.
