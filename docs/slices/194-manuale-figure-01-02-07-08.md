# 194 — Manuale: figure dei capitoli 01, 02, 07 e 08

- **Decisione:** via **C-28** dell'Orchestratore (Stefano, 12/12/2026: «si procedi»; impronta `8e277f0`), quarta e
  ultima delle slice di solo manuale 191–194. Il coordinatore ha deciso (12/12): le figure dei capitoli 11–14 che il banco
  non sa preparare restano a parole ed elencate in da-scrivere; le ricette in `tools/banco/browser/manuale.mjs` e le voci
  in `bench/manuale/schermate.json` rientrano nella C-28 (strumenti del banco, non codice del programma).
- **Voci:** nessuna voce cambia stato. Nessuna D nuova (ultima D usata: D-187).
- **Modelli:** implementatore Opus (~322k token / ~12 min); controllo visivo delle PNG Opus (~75k / ~1 min). LSP:
  nessuna chiamata. Nessun file di `internal/` o `cmd/` toccato.

## Cosa cambia

- 23 figure nuove in `docs/manuale/img/` (01: 5, 02: 6, 07: 6, 08: 6), voci in `bench/manuale/schermate.json` fra
  `barra-telefono` e `sessioni-terminate` (che resta ultima: aprire la 9/26 o la 23/26 segna lette le loro notifiche e
  cambierebbe la figura 14.7); le ricette che cambiano i dati (busta 0145/26 del manuale, attesa, preventivo, consegna in
  raccolta) stanno dopo quelle che non li cambiano.
- `tools/banco/browser/manuale.mjs`: ricette nuove; aiuti `compilaNuova` (modulo «Nuova riparazione» senza salvare;
  `bustaNuova` lo usa, stesso comportamento per le ricette vecchie), `apriDaCodice`, `fissaGiorni` (date a ±60 giorni dal
  giro spostate sul 15/03/2026 tenendo le distanze), link del cliente riscritto con uno inventato (`LINK_CLIENTE`) prima
  della foto. Ricette del Go con l'indirizzo in `SUL_GO_CON_INDIRIZZO`. Una voce in `docs/SVILUPPO.md` («Schermate del
  manuale»).
- Capitoli 01, 02, 07, 08: riferimenti alle figure nello stile dei capitoli 13 e 14. `da-scrivere.md`: tolta la nota
  della figura della domanda senza foto (ora c'è, 1.4).

## Banco

- `banco manuale -nome man`, un giro, riuscito al primo colpo: memoria minima 24 GB, 80 s, istanza spenta, nessun
  avanzo. 4 figure vecchie riscritte dal giro (`06-fotocamera-telefono`, `06-lista-telefono`,
  `06-senza-fotocamera-telefono`: solo data del giro e fotogramma finto; `13-garanzia-rifiuto-telefono`: pixel
  identici) rimesse come nel commit.

## Revisione

Tutte le 23 PNG guardate una per una contro le didascalie: mostrano quello che dicono, nessuna pagina d'errore, solo
dati sintetici, nessun token (il link del cliente è quello inventato, il token Telegram non si vede). Le ricette nuove
non disturbano le figure vecchie (contatori e lista identici). `go vet`, `go test ./tools/banco/...` e `node --check`
verdi.

## In lista

- Ritocchi estetici delle figure, con un altro giro del banco: 1.5 inquadrata più stretta (oggi 1432 px quasi vuota),
  7.4 ritagliata dal titolo, nome dell'artigiano tagliato nel campo di 8.1.
- I campi data e ora delle figure escono in formato americano (Chromium headless ignora `locale: 'it-IT'`): passare
  `--lang=it-IT` all'avvio, in una slice che rigenera anche le figure vecchie.
- Il totale di `docs/manuale/img/` è 6,7 MB (era già 5,2 MB, sopra l'avviso di 3 MB del banco).
