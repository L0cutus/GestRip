# 167b — La scheda della vendita ripresa dalla cache avanti/indietro si ricarica (D-163)

- **Decisione:** D-163, registrata dal coordinatore il 06/12/2026 come «D solo se serve» della scelta tecnica 7 del piano
  T4.13 approvato da Stefano il 05/12; resa necessaria dalla misura del banco s167a. Via del 7/12 (Orchestratore, ok
  diretto di Stefano). Voce 27 di `docs/domande-aperte.md` chiusa.
- **Voci:** VEN-13, VEN-14, VEN-19 (segni del test nuovo); nessuna voce cambia stato. Nessuna D nuova (ultima D-163).
- **Modelli:** implementatore Opus (~125k token / ~10 min); revisione e mutazioni Opus (~83k / ~9 min). LSP:
  implementatore sì, 2 volte (`findReferences` su `linkEmessoDaMostrare`, `workspaceSymbol` per `percorsoAsset`), utile
  per trovare subito dove si consuma il link; revisore no.

## Perché

La scheda che mostra una volta sola il riquadro «Link mostrato una volta:» e il token del PDF ha `Cache-Control: no-store`
dalla 152, ma il banco s167a ha misurato che Chrome la riprende dalla cache avanti/indietro: col tasto «indietro» link e
token ricomparivano (desktop e telefono).

## Cosa cambia

- `internal/web/pagine/vendite.html`: con il riquadro del link (`LinkEmesso`, che `linkEmessoDaMostrare` dà solo a una
  GET) la sezione è `<section class="vendita-scheda" data-ricarica-dal-ritorno>`.
- `internal/web/statici/app.js`: gestore di `pageshow`, con `event.persisted` e una pagina segnata fa `location.reload()`.
  Nessuno script inline: la CSP dello standalone non ha `script-src`.
- La ricarica rifà la GET della scheda (`?esito=<id>`) con il deposito già consumato: scheda senza link e token vuoto;
  non emette né corregge niente. Il segno non c'è mai su una pagina ridisegnata da un POST.
- Test `TestSchedaConLinkSiRicaricaDallaCacheAvantiIndietro` (`internal/web/vendita_emissione_test.go`), rosso prima del
  codice: segno dopo emissione e correzione; non su bozza, scheda ricaricata (che ha il token vuoto) e correzione
  rifiutata; gestore in `app.js`.
- Banco: in `bench/browser/vendite-emetti.json` i campi `indietro.*` da `misura_go` diventano attese `solo_go` con la
  D-163 (`indietro.prima` «link 1, token del PDF precompilato», `indietro.cache` «chiesta al server», `indietro.link` «0»,
  `indietro.token-pdf` «vuoto», `indietro.errore` «(nessuno)»). `indietroDopoEmissione` (`banco.mjs`) dopo «indietro»
  aspetta al più 10 s la pagina ricaricata. Il meccanismo `misura_go` resta, oggi senza campi.
- `docs/SVILUPPO.md`: sezione «Vendite: la scheda ripresa dalla cache avanti/indietro (slice 167b, D-163)».

## Revisione

0 ALTA, 0 MEDIA, 5 BASSE:
- B1: il controllo «correzione rifiutata» del test nuovo non prova da solo la guardia sulla GET (la copre
  `TestEmettiLinkSoloPerChiEmette`). Lasciata.
- B2: il test non controllava il token vuoto dopo la ricarica. **Sistemata.**
- B3: «chiesta al server» è uguale anche se Chrome smette di tenere le pagine `no-store` in cache: limite scritto in
  SVILUPPO. **Sistemata (doc).**
- B4: con `solo_go` lo standalone stampa 10 righe `NOTA … (assente)` a giro: rumore. Scritto in SVILUPPO.
- B5: nessuna gara vista in `indietroDopoEmissione`; caso improbabile di contesto distrutto finirebbe in `indietro.errore`.

## Mutazioni

8 provate: 6 uccise dai test Go (segno tolto, segno sempre, `persisted` tolto, controllo del segno tolto, gestore tolto,
`conLink=true` su POST, quest'ultima solo da `TestEmettiLinkSoloPerChiEmette`). 2 vive per i test Go, sul JSON del banco
(`indietro.link` 0→1; un campo tolto da `solo_go`): il giro s167ba le ucciderebbe (il Go dà «0», lo standalone
«(assente)» diventerebbe inattesa), **ragionato dall'esito, non rilanciato**.

## Banco

Con il «memoria libera» del coordinatore (~20 GB, carico ~1,1). **s167ba verde al primo giro:**
- HTTP 117 scenari, 1551 passi, 0 inattese; browser 52 scenari, 104 viste, 79 attese, 0 inattese, 0 errori.
- Le attese `indietro.*` della D-163 vere sul Go in tutte e due le viste: la ricarica funziona nel Chromium completo.
- `contaRegistro: standalone 319 chiamate, 16.2 s di attesa; go 319 chiamate, 0.1 s`. Nota 8 assente (quarto giro di
  fila). Durata 1752 s; guardia mai scattata (minimo ~18,8 GiB).
- Copertura con l'esito di s167ba: voci 353, chiuse 277, rosse 0, parziali 17, aperte 48, fuori v1 11 (invariata).
- `scripts/check` con l'esito: il primo giro è uscito 1 **senza nessun test nominato** fra i caduti (il rilancio
  leggibile dentro lo script era tutto `ok`); rifatto intero, verde (carico ~2-3). Causa non capita: probabilmente un
  pacchetto caduto senza un test (il file dei risultati `-json` è temporaneo e lo script lo cancella). Pubblicata con il
  check intero verde, come chiesto dal coordinatore.

## Per il manuale

- Dopo aver emesso o corretto una vendita, se si torna sulla scheda col tasto «indietro» del browser la pagina si
  ricarica: il link della garanzia e il codice del PDF non si rivedono più (si vedono una volta sola, come prima).
