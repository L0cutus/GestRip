# 199 — Sessioni sul server, «Esci» vero, no-store, reset che non annulla un link recente (D-192)

- **Decisione:** D-192 (Stefano, 14/12/2026, nel pannello del coordinatore: «ok per A-F» sul piano di sicurezza; aggiorna
  la D-31). D-193: nessuna uscita per inattività, resta il massimo di 30 giorni. Via **C-49** dell'Orchestratore (14/12,
  «si a entrambe» delle 18:27; impronta del piano `039f57eb…`, main `23c3ffe`). Piano:
  `~/Condivisi/GestRip-Go/piano-sicurezza-bozza.md`, punti 4.3, 4.9 e 4.11 dell'analisi di Basalt / Hot Rod.
- **Non è parità:** è un indurimento solo del Go. Nello standalone la sessione sta solo nel cookie: una copia presa
  prima di «Esci» entra ancora, come conferma il banco.
- **Voci:** nessuna voce cambia stato (copertura 353, invariata). I test portano ACC-01, ACC-03 e ACC-04.
- **Modelli:** tutto Opus.
  - Implementazione, correzioni, banco e mutazioni (sessione del porting): ~180k token, ~2 ore e 40 minuti, di cui
    ~63 minuti per i due giri del banco.
  - Review in sola lettura (sottoagente): ~109k token, ~6 min.
  - LSP: nessuna chiamata diretta. Ho usato grep, la lettura dei file e il compilatore.

## Cosa cambia

- **Migrazione `0030_sessioni.sql`.** Tabella nuova `sessioni`: l'impronta SHA-256 del codice casuale del cookie (mai il
  codice), l'account e la scadenza. È solo del Go: l'import la lascia vuota (motivi in `TabelleSoloGo`, `EsterneSoloGo`
  e `IndiciSoloGo` di `internal/importer/mappa.go`).
- **`internal/accounts/sessioni_server.go`.**
  - `ApriSessione` scrive la riga a ogni accesso riuscito e, nella stessa transazione, toglie le righe scadute di tutti.
  - `ChiudiSessione` cancella la riga; una riga che non c'è più non è un errore.
- **`DiSessione`** (`internal/accounts/utenti.go`) vuole anche la riga, non scaduta. Restano tutti i controlli di prima:
  account attivo e stessa `versione_sessione`. «Termina tutte», disattivazione e reset funzionano come prima.
- **Login e «Esci»** (`internal/web/accesso.go`).
  - Il codice casuale del cookie passa da 16 a 32 byte ed è la chiave della riga. Se la riga non si scrive, il login
    risponde 500 e non dà nessuna sessione.
  - «Esci» chiude prima la riga e poi cancella il cookie. Se la riga non si chiude, risponde 500 e lascia il cookie: un
    nuovo «Esci» la chiude.
  - Anche i due controlli dopo un lavoro lungo (`trascrizione.go`, `foto_scheda.go`) passano il codice.
- **no-store.** `richiedeAccesso` mette `Cache-Control: no-store` su ogni risposta con l'accesso. Un gestore può
  sceglierne un altro: le miniature delle foto tengono `private, max-age=86400`. Le pagine d'errore e quelle senza
  accesso restano con il Cache-Control di Plug.
- **Reset della password** (`internal/accounts/recupero.go`).
  - Una richiesta dalla pagina non annulla un link aperto creato meno di 15 minuti prima (`resetRecente`). Non crea un
    link e non manda niente, risponde «recent_link» e scrive una riga d'audit «skipped» `{"reason":"recent_link"}` al
    massimo una volta l'ora per indirizzo (`unaVoltaLOra`, che adesso serve anche a `limitato`). La pagina risponde
    come sempre «Richiesta inviata».
  - Il comando locale `gestrip reset-link` annulla sempre.
  - Un link che non parte per un errore si annulla subito, così non conta come «recente».
- **Al passaggio** tutti rifanno l'accesso una volta: i cookie di prima, dello standalone o del Go fino alla 198, non
  hanno una riga sul server. È voluto (piano, punto 199).
- **Manuale:** capitolo 14 («Esci» chiude anche nel programma, il tasto «indietro», la regola dei 15 minuti sul reset).
- **Banco.**
  - Scenario browser nuovo `esci-indietro` (`bench/browser/esci-indietro.json`), per il titolare e il dipendente: «Esci»,
    «indietro» e il cookie copiato prima dell'uscita, in contesti nuovi senza l'intercettazione delle richieste. Con
    l'intercettazione Playwright spegne la memoria del browser.
  - Regola `coperturaD192` in `tools/banco/confronto.go`: copre solo «no-store» del Go al posto del Cache-Control di
    Plug, sull'intestazione `cache-control`.
  - Tolte 4 attese della firma (`firma.json`) e cambiata quella solo Go di `cerca-qr.json`: aspettavano il Cache-Control
    di Plug su pagine con l'accesso.

## Test

- `internal/accounts`:
  - `TestDiSessione`: codice di un altro account, mai aperto, vuoto; «Esci» chiude solo la sua.
  - `TestSessioniScadute`: scadenza esclusa, pulizia al login, niente codice in chiaro.
  - `TestRichiestaNonAnnullaUnLinkRecente`: confine dei 15 minuti, una riga «skipped», console.
  - `TestLinkNonPartitoNonERecente`.
  - Adattati `TestTerminaSessioni`, `TestLimitiDelReset`, `TestLinkDallaConsole`,
    `TestLinkNonMandatoSenzaTitolareOOltreIlLimite` e `TestDisattivaUnDipendente`: aprono la sessione prima, o spostano l'orologio
    di 15 minuti fra due richieste.
- `internal/web`:
  - `TestEsciChiudeLaSessioneSulServer`: copia del cookie, altra sessione che resta, chiusura guasta e secondo «Esci».
  - `TestAccessoApreLaSessioneSulServer`: scadenza a 30 giorni, login con la riga che non si scrive.
  - `TestPagineInterneNoStore`.
  - Aggiornati i test della coda delle foto e degli invii, `TestPaginaNuovoLinkMostratoUnaVolta` e
    `TestSessioneSenzaAccessoValido`.
- Adattati `cmd/gestrip` (`TestRecuperoDiServe`), `internal/buste` (`TestMigrazioneGiriSuUnDatabaseInUso`, migrazione
  0030) e i conteggi di importer e banco.

## Review (sottoagente Opus, sola lettura, sul codice di s199a)

- **MEDIA, corretta:** «Esci» cancellava il cookie prima di chiudere la riga. Con la DELETE fallita il secondo «Esci»
  non avrebbe più saputo quale riga chiudere e la copia sarebbe rimasta valida 30 giorni. Adesso si chiude prima la
  riga, e il cookie resta finché non si chiude.
- **BASSA, corretta:** un link rimasto aperto per un errore di consegna bloccava per 15 minuti ogni nuova richiesta del
  titolare. Adesso si annulla.
- **BASSA, accettata:** la regola `coperturaD192` del banco non sa se il passo ha l'accesso. Copre solo esattamente
  «no-store» contro il Cache-Control di Plug. Le pagine senza accesso le controllano `TestPagineInterneNoStore` (/login)
  e le attese esplicite degli scenari pubblici, che la regola non tocca.
- **Da sapere:** al passaggio tutti rifanno l'accesso (sopra).

## Mutazioni

- 19 in tutto, tutte uccise alla fine. Le scrive e le annulla lo script `mutazioni/muta.py` nella cartella della slice;
  i file di produzione sono tornati identici, controllati con md5.
- Al primo giro ne sono sopravvissute 2 (M15, un errore di `ApriSessione` ignorato; M19, la scadenza della riga
  sbagliata): il test finto non guardava né l'errore né la scadenza. Le uccide `TestAccessoApreLaSessioneSulServer`.

## Banco

- **s199a**, sul codice prima della review: rosso per motivi del banco, non del Go.
  - HTTP: 5 attese esplicite del Cache-Control di Plug su pagine con l'accesso (firma, cerca-qr).
  - Browser: lo scenario nuovo nello standalone aspettava LiveView sulla pagina di accesso. Il Go era già giusto.
  - Memoria minima 21,0 GB, 32 min.
- **s199b**, sul codice finale: BANCO VERDE (132 scenari, 1765 passi, 0 inattese) e BANCO BROWSER VERDE (59 scenari, 0
  inattese, 0 errori). Memoria minima 21,6 GB, 31 min. È il suo esito che passa a `scripts/check`.
- **Cosa dice `esci-indietro`**, sia sul PC sia sul telefono e sia per il titolare sia per il dipendente:
  - nel Go la copia del cookie torna a /login;
  - nello standalone la copia entra («/»);
  - il tasto «indietro» in tutte e due le app finisce su /login, perché la pagina viene richiesta al server. Il
    Chromium del banco non ha mostrato una pagina dalla memoria nemmeno con lo standalone. Quindi la protezione del
    no-store sul «indietro» la provano i test Go dell'intestazione, non un confronto fra le due app.
- Dopo s199b sono cambiati solo i test e i documenti, controllati con un md5 del diff del codice di produzione.
- **Nessuna prova su una copia dei dati veri:** la C-49 copre solo banco e repo. La prova vale con `sintetici-import`,
  che è un import dello standalone.

## In lista

- `TestSalvaProviderTelegram` (`internal/web/provider_telegram_test.go:167`) fallisce per caso. Cerca «AAH» in tutto il
  registro, e il 14/12 un `x-request-id` casuale conteneva «AAH». Basterebbe cercare il token intero
  («AAH-senza-numero»). C'era già prima: non l'ho toccato.
- Le miniature delle foto restano nella memoria del browser per 24 ore anche dopo «Esci» (`private, max-age=86400`):
  è voluto, per la velocità sui tablet.
- La voce ACC-03 dell'inventario (`~/Condivisi/GestRip-Go/inventario-funzioni.md`) dice ancora che «Esci» chiude solo
  il cookie: va allineata alla D-192 dal coordinatore.
