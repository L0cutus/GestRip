# 175 — Chiusura del lato tecnico della T4.15

- **Decisione:** piano T4.15 `~/Condivisi/GestRip-Go/piano-T4.15-bozza.md`, approvato da Stefano il 07/12/2026 (riga 175,
  domande D ed E, incongruenze). Via dell'Orchestratore dell'08/12 (ok diretto di Stefano), 4ª del giro.
- **Voci:** nessuna chiusa; ADM-23 e CLI-54 in `vociDivise` («testo da riscrivere prima del cutover (D-168, slice 176
  spostata nella T5)»): la 176 non si fa perché il testo dell'informativa (D-168) non è ancora approvato. ADM-07 resta in
  `vociDivise` (prova dell'app installata su HTTPS nella T5). Nessuna D nuova.
- **Modelli:** implementatore Opus (~109k token / ~15 min); revisione Opus in sola lettura, in parallelo al banco (~83k /
  ~2 min). LSP: implementatore 2 usi (riferimenti di `vociDivise` e `impostazioni`), revisore no.

## Cosa cambia

- `tools/copertura`: ADM-23 e CLI-54 in `vociDivise`; `TestVociDiviseRestanoParziali` vuole 4 voci e controlla la nota.
- Segni ADM-23 sui quattro test della pagina `/privacy` (`portale_privacy_test.go`) e sullo scenario `portale-privacy`;
  `TestPrivacyTesto` resta solo CLI-54.
- Il `</section>` che la 169 credeva in più chiude `#settings-panel`, aperto da `{{template "schede"}}` in `base.html`
  (stesso schema in tutte le pagine con le schede): **non tolto**; test nuovo `TestNegozioSezioniBenChiuse`.
- Tabella dei permessi: tutte le rotte delle slice 169–174 ci sono (niente da aggiungere).
- ACC-06…ACC-11 riconfrontate con `go-baseline` (`302439d`): nessuna differenza dai file usati nelle 010 e 012, nessun
  codice. Note «Go (slice …)» per l'inventario passate al coordinatore (010: ACC-06, ACC-10, ACC-11; 012: ACC-07,
  ACC-08, ACC-09).
- Commenti vecchi corretti: `internal/web/home.go`, `internal/buste/preventivo.go`, `internal/web/guscio.go`.
- `docs/domande-aperte.md`: lista 3 chiusa dalla 174 per ACC-13 e ACC-14 (aperta per CLI-14, RIP-S-20, CLI-15); voce 35
  nuova (ACC-07: forse lo standalone mostra anche l'errore sotto il campo email dell'invito; da misurare dal vivo).
- `docs/PIANO.md`: riga T4.15 allineata al PIANO condiviso.
- Tolto da `TestPaginaNegozio` un controllo vecchio («la sezione degli accessi non c'è ancora»).
- **Test instabile della 172 corretto:** `TestAspettoNegozioGuasto` cercava «61» nel registro del processo, che compare a
  caso in un orario o in una durata (6 cadute su 40). Ora cerca `=61`, `:61`, `"61"` e `navbar_logo_size`: 60 su 60
  verdi. Il primo `scripts/check` della slice era uscito 1 per questo.

## Revisione

0 ALTA, 0 MEDIA, 2 BASSE: la nota della lista 3 resa chiara (sistemata); un 61 dentro un messaggio d'errore non sarebbe
più trovato (teorico: l'errore finto non contiene valori; annotata). Un commento andato a capo male sistemato.

## Mutazioni

Implementatore: 7 su 7 uccise (`vociDivise`, `negozio.html`, tabella dei permessi).

## Banco

s175a **verde al primo giro**: HTTP 123/1612, browser 55/110, 87 attese, dopo-browser 1/4, 0 inattese; contaRegistro
17,2 s; 1802 s; memoria minima ~37 GiB. Nota 8 assente. Copertura con l'esito: 353, chiuse 282 (CLI-54 parziale per
`vociDivise`), rosse 0, parziali 18 (ADM-23 da aperta a parziale), aperte 42, fuori v1 11.

## Per il manuale

Nessun cambiamento visibile (commenti, test, copertura e documenti).
