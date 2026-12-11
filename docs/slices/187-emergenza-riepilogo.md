# 187 — Registro di emergenza: riepilogo PDF (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 187,
  scelte tecniche 8, 10, 12). Via dell'Orchestratore dell'11/12 (ok diretto di Stefano), **4ª del giro** (la 184 è
  rinviata).
- **Voci:** EME-16 chiusa; EME-19 ed EME-20 restano in `vociDivise` fino alla 188; nota di EME-04 aggiornata.
- **D:** **D-185** nuova (coordinatore, 11/12): con descrizioni o clienti lunghi il Go tiene la sua impaginazione (a capo
  solo Descrizione e Cliente, parole lunghe spezzate, niente uscita dal margine); cambio pagina, intestazioni e TOTALI
  ripetuti possono differire da Chromium, righe, importi e totali no; con testi corti resta la D-24. Decisioni del
  coordinatore senza D: TOTALI ripetuti su ogni pagina come Chromium; altezze delle righe tarate sulla fixture.
- **Modelli:** implementatore Opus (~250k token / ~30 min in tre giri: lavoro, taratura sulla fixture, test e documenti
  finali); revisione Opus in sola lettura (~113k token / 3 min), poi mutazioni. LSP: implementatore 1 chiamata
  (riferimenti di `NegozioDocumenti`), revisore no.

## Cosa cambia

- `internal/emergenza/riepilogo.go`: `Registro.Riepilogo` legge evento, righe e profilo del negozio in una sola lettura;
  testata con nome (o «Negozio») e **solo la P.IVA**; dati dell'evento (`#id — motivo`, inizio, fine o «(aperto)»,
  matricola solo se c'è, numero delle righe con gli storni); TOTALI di IVA e Lordo senza overflow; nome del file
  `riepilogo-evento-<id>.pdf` e titolo come lo standalone. `eventoConRighe`, `totale` e `negozioDocumenti` ora condivisi
  con CSV e ricevuta.
- `internal/stampe/riepilogo_emergenza.go`: A4, margini 14, tabella a 9 colonne, storni in rosso (#b91c1c) con «↶» (c'è
  in DejaVu: nessuna D come la D-174), «—» per il cliente che manca, importi col punto senza «€» nelle righe e con «€»
  nei TOTALI. **Più pagine come Chromium** (misurato sulla fixture da 120 righe: 23, 31, 31, 31, 4 righe per pagina):
  intestazione della tabella in cima a ogni pagina e **riga dei TOTALI dell'evento** dopo l'ultima riga di ogni pagina;
  una riga va alla pagina dopo se non ci sta insieme ai TOTALI. Altezze tarate: riga della tabella 30 px, righe dei
  dati in testa 24,5 px in media.
- `internal/web/emergenza_documenti.go`: `GET /emergenza/{id}/cumulativo.pdf` con la risposta comune della 185
  (`stampaEmergenza` fa il controllo `%PDF-` per ricevuta e riepilogo); pulsanti «📋 Riepilogo» e «📲 Riepilogo: Condividi
  / Stampa» nella sezione dei documenti, con la rotta.
- Fixture di Chromium su dati inventati (`internal/pdf/lettura/testdata/chromium-riepilogo-emergenza-{120,aperto}.pdf`),
  generate dal capo-slice con un container usa e getta autorizzato dal coordinatore (`--network none`, sola lettura,
  `--cap-drop ALL`, segreti finti cancellati; `gen.exs` letto prima; `docker ps -a` vuoto dopo). La revisione ha
  controllato: solo dati inventati, metadati puliti. `gen.exs` nella sezione 187 di `docs/SVILUPPO.md`.
- Banco: scenario HTTP `emergenza-riepilogo` (login che torna al riepilogo, pulsanti di `/emergenza/1`, riepilogo
  dell'evento 1 anche con `?download=1`, `%2B1`, `001`: tipo, nome del file, `pdf:formato` 210×297, `pdf:testo` fra le
  app; 404 per id non validi).

## Revisione

Nessuna ALTA. Verificati: testo uguale a `summary_html/3`, specificità di `.tot td`, fixture (5 pagine, intestazione e
TOTALI ripetuti, piè solo alla fine), risposta comune, attese del banco.
- MEDIA 1 (colonne e celle che vanno a capo con testi lunghi: Chromium distribuisce fra minimo e massimo di ogni colonna
  e non spezza le parole): **D-185**, con un test Go che fissa il comportamento su 255+255 caratteri e una parola senza
  spazi.
- MEDIA 2 (`gen.exs` della documentazione diverso da quello delle fixture): allineato.
- BASSE chiuse con test e documenti: sfondo della testata e filetto contati per pagina sulle 120 righe; testata e prima
  riga a fondo pagina; frase contraddittoria tolta da SVILUPPO.
- **In lista (ragionate):** importi enormi ma ammessi portano la tabella oltre il margine (anche Chromium va oltre, il
  testo resta lo stesso); una riga più alta di una pagina andrebbe oltre il fondo (con 255+255 caratteri non succede).

## Mutazioni

Implementatore, dopo il banco: `primo` tolto, TOTALI non ripetuti, sfondo della testata, parole non spezzate, filetti:
tutte prese dai test nuovi. Revisore Opus: **29 mutazioni**, tutte compilano, **28 uccise** (ordine e filtro della lettura,
profilo non letto, C.F. nella testata, P.IVA vuota, «(aperta)», rosso, «↺», «-», «€» fuori posto, IVA sommata
dall'imponibile, somma in int64, UTC, nome del file, titolo, soglia del salto di pagina, altezza della riga, 200 su
evento inesistente, `%PDF` senza trattino, `?download=1` nel pulsante). Quattro sopravvivevano e ora cadono con tre test
nuovi: `TestTitoloRiepilogoNomeVuoto`, `TestRiepilogoEmergenzaSenzaRighe` (0 righe, matricola `""` mostrata come in Elixir,
profilo vuoto), `TestRiepilogoEmergenzaPosizioneDellaTabella` (prima riga della tabella entro 1 mm dalla fixture).
Sopravvissuta **equivalente**: il pulsante del riepilogo legato a `haRotta(patternCSVEmergenza)` (le due rotte sono sempre
registrate insieme).

## Banco

- **s187a (verde al primo giro):** HTTP 130 scenari, 1735 passi, 0 inattese, 0 errori; browser 58 scenari, 116 viste, 0
  inattese; nota 8 assente. Memoria minima 42 GB, 31 min. Copertura con l'esito: voci 353, chiuse 293, rosse 0,
  parziali 27, aperte 22, fuori v1 11. Dopo il giro solo test e documenti.

## Per il manuale

- Nella sezione «📦 Documenti dell'evento» ci sono «📋 Riepilogo» (apre il PDF in una nuova scheda) e «📲 Riepilogo:
  Condividi / Stampa».
- Il riepilogo è un A4 con tutte le righe dell'evento, anche a evento aperto: in quel caso «Fine» dice «(aperto)».
- In testa: nome del negozio e solo la P.IVA; poi evento, motivo, inizio, fine, matricola RT (se c'è) e il numero delle
  righe.
- Gli storni sono in rosso con «↶» dopo il numero e si sottraggono dai TOTALI di IVA e Lordo.
- Con molte righe il riepilogo va su più pagine: l'intestazione della tabella e i TOTALI si ripetono su ognuna.
- Il file si chiama `riepilogo-evento-<numero>.pdf`.
