# 180 — Registro di emergenza: pagine in sola lettura e banner (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 180,
  scelte tecniche 9, 12, 13; D-175, D-176). Via dell'Orchestratore del 09/12 (ok diretto di Stefano), 3ª del giro.
- **Voci:** EME-01, EME-03, EME-04, EME-21 (banner) e la parte delle pagine di EME-23; EME-05 ed EME-23 restano in
  `vociDivise` (EME-05: «resto nelle slice 181–182»). Nessuna D nuova.
- **Modelli:** implementatore Opus (~340k token / ~27 min in tre giri: lavoro, attese del banco, correzioni della
  revisione); revisione Opus in due fasi (sola lettura durante il banco, poi mutazioni; ~196k / ~14 min). LSP:
  implementatore 2 usi (`findReferences` su `idPositivo`, 77 riferimenti, e su `guscioPer`, 3: dove leggere l'id e dove
  mettere il banner); revisore no.

## Cosa cambia

- `internal/emergenza/letture.go`: `Registro` con `EventoCorrente` (l'evento senza chiusura con l'id più alto, una sola
  lettura), `StoricoChiusi` (50, per inizio e poi id, dal più recente), `Evento` (intestazione e righe per numero,
  `ErrEventoNonTrovato`), `TotaleEuro` (somma dei lordi in `math/big`: esatta anche oltre int64, come Elixir).
- `internal/web/emergenza.go` e `pagine/emergenza.html`: `GET /emergenza` (titolo, frase, «❓ Come funziona», evento
  aperto in lettura con «📜 Vedi righe», «Storico eventi chiusi» o «Nessun evento d'emergenza registrato.») e
  `GET /emergenza/{id}` («🚨 Evento #N», inizio, «APERTO» o «Fine: …», motivo, matricola, righe con «#N», «STORNO», ora,
  importo con la virgola, «👤 cliente», pagamento con le parole del modulo (D-175), «IVA X% · importo», «📭 Nessuna riga
  registrata.», «N righe», «Totale: X €»). Id inesistente, non numerico, ≤ 0, decimale, con spazi o oltre int64:
  «Evento d'emergenza non trovato.» e ritorno all'indice; «+1» e «001» valgono (`Id.positive`). Niente moduli
  (181–184).
- **Link a rotte future:** «Pacchetto», «CSV», «📄 Ricevuta», «📲 Condividi / Stampa» e la sezione «📦 Documenti
  dell'evento» compaiono solo quando la loro rotta è registrata (`haRotta`, come il menu); le costanti dei pattern sono
  in `emergenza.go` e un test guardia vuole che le slice 185–188 registrino proprio quelle. La ricevuta, quando c'è, si
  vede anche a evento chiuso (D-176).
- **Banner** (`base.html`, `.banner-emergenza` in `app.css`): «🚨 Registro d'Emergenza ATTIVO — …  Apri registro →» con
  id e role dello standalone, in cima al body sopra la barra, su ogni pagina interna con un evento aperto, una lettura per
  pagina (l'indice riusa la sua). Mai su login, reset, invito, configura, faccia pubblica (`/r/`, `/w/`, `/g/`,
  `/stato/`, `/lotto/`, `/artigiano/`, `/m/`, `/privacy`), PDF, CSV, foto, JSON, manifest, worker, salute. Sulla pagina
  della firma compariva come nello standalone; **corretto nella 189: D-183** (Stefano via coordinatore, 09/12: sulla
  firma, che vede il cliente sul tablet, il banner non compare; sulle altre pagine interne resta). `/labels.pdf` ha il guscio: quando ridisegna una pagina HTML mostra il banner, lo standalone
  no (scritto in SVILUPPO). Registro illeggibile → 500 come lo standalone (voce 41 per le pagine del backup: esentate nella 189).
- Menu: la voce «🚨 Registro Emergenza» compare. Tabella dei permessi con le due rotte (titolare e dipendente).
  `cmd/gestrip/main.go` collega il registro (`TestDipendenzeWebColleganoIlRegistroDiEmergenza`).
- Banco: scenari HTTP `emergenza-lettura` (19 passi) ed `emergenza-lettura-dipendente` (11 passi) sull'evento chiuso
  della catena (due righe: libera e storno; la scansione della 2/26 non scrive una riga), D-175 in `deviazioni.json`.
- `docs/SVILUPPO.md`: sezione «Registro di emergenza: pagine in lettura e banner»; `docs/domande-aperte.md`: voce 41.

## Revisione

Fase 1 in sola lettura durante il banco: 0 ALTA, 2 MEDIA (pattern dei documenti che le slice future potrebbero scrivere
diversi: test guardia; buchi nei test: storico a 50 letterale, link uno per uno, due eventi aperti, firma nel test del
banner), 6 BASSE (risposte non HTML che finivano in 404 nei test: ora 200 con buste vere; `/labels.pdf` documentato;
collegamento in `main.go` provato; testi di SVILUPPO e della copertura; confronto della riga dello storno nel banco →
negli scenari della 181; pagine del backup in 500 con il registro guasto → voce 41). Correzioni solo su test e
documenti: l'esito del banco resta valido. Testi, ordine, formati, escaping e permessi confrontati con lo standalone: a
posto.

## Mutazioni

Revisore, fase 2: 35 (25 proposte + 10), 33 uccise, 0 sopravvissute vere, 2 equivalenti (transazione non di sola
lettura con sole letture; interrogare il database anche con un id non valido).

## Banco

s180a: 6 inattese, tutte errori delle attese dei due scenari nuovi («(assente)» del database vuoto che `atteso_dati` non
riscriveva; standalone e Go davano lo stesso testo) → attese tolte, si confronta solo l'uguaglianza. **s180b verde** su
istanza nuova (memoria libera del coordinatore, 03:08): HTTP 125/1640, 0 inattese; browser verde; dopo-browser 1/4;
contaRegistro standalone 19,3 s, Go 0,1 s; 1817 s; minimo ~46,4 GiB. Nota 8 assente in tutti e due i giri.
`scripts/check` con l'esito di s180b: uscita 0, copertura **353: chiuse 283, rosse 0, parziali 24, aperte 35, fuori v1
11** (conferma il conto calcolato della 179; EME-01, EME-03, EME-04, EME-21 da aperte a parziali: i moduli e il banner
con l'evento aperto nel banco arrivano con la 181).

## Per il manuale

- Nel menu ☰ c'è «🚨 Registro Emergenza»: la pagina spiega quando usarlo («❓ Come funziona»), mostra l'evento aperto e
  lo storico degli eventi chiusi.
- Aprendo un evento si vedono le righe con numero, ora, importo, descrizione, cliente, pagamento («Contanti», «POS»,
  «Bonifico», «Non riscosso») e IVA; gli storni sono segnati «STORNO»; in fondo il numero delle righe e il totale.
- Finché un evento è aperto, in cima a ogni pagina del programma c'è la fascia «🚨 Registro d'Emergenza ATTIVO» con il
  link «Apri registro →»; le pagine che vedono i clienti non la mostrano.
- Aprire e chiudere un evento e scrivere le righe arrivano con le slice successive.
