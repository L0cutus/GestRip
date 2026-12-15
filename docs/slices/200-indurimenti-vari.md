# 200 — Indurimenti vari: posta, CSP, freni, CSV, permessi, tempi del server, govulncheck (D-194, D-195, D-196, D-205)

- **Decisioni:** D-194 (posta), D-195 (vecchi link `?pw=`), D-196 (cose accettate, tailnet, govulncheck) di Stefano del
  14/12/2026 («ok per A-F» sul piano di sicurezza); **D-205** (coordinatore, 15/12/2026): le differenze volute dallo
  standalone di questa slice (CSP, nosniff ovunque, WriteTimeout di 5 minuti, CSV senza formule, avviso dopo 20 errori di
  password, permessi di `apparecchio.conf`, «questo PC» solo loopback, freno `?pw=` a 5 errori in un'ora con la busta
  ferma un'ora, govulncheck non bloccante). Via **C-49** dell'Orchestratore (ordine 199 → 198 → 200), via della 200 dal
  coordinatore il 15/12. Piano: `~/Condivisi/GestRip-Go/piano-sicurezza-bozza.md`, punti 4.2, 4.4, 4.7, 4.10, 4.12, 4.13
  e 4.14 dell'analisi di Basalt / Hot Rod.
- **Fuori dalla 200** (coordinatore): X-Forwarded-For solo da loopback, tetto dei reset, limitePubblico su /reset,
  /invito e /configura: vanno in una 200b senza via.
- **Non è parità:** sono indurimenti solo del Go.
- **Voci:** nessuna voce cambia stato.
- **Modelli:** tutto Opus.
  - Implementazione e giro di correzioni (sottoagente): ~650k token, ~4 ore.
  - Review in sola lettura (sottoagente): ~190k token, ~7 min.
  - Mutazioni (sottoagente): vedi sotto.
  - LSP: non usato dall'implementatore (grep, sed e il compilatore).

## Cosa cambia

### Posta (D-194)
- «Nessuna» cifratura SMTP è ammessa solo verso un server di questo PC: lo stesso elenco esatto dell'assistente
  (`assist.HostDiQuestaMacchina`), senza risolvere nomi; `127.0.0.2` o `LOCALHOST` contano come esterni (scelta prudente).
  Verso un server esterno la pagina non salva e l'errore compare sotto «Sicurezza».
- Una configurazione **importata** in chiaro verso un server esterno (`ConfigSMTP.InChiaroFuori`) non è usabile: la
  pagina dei provider lo dice in rosso (`#smtp-plaintext`), nessuna email parte, la prova e l'accensione sono rifiutate.
- **Email nuove durante il blocco (scelta del capo-slice, ok del coordinatore 15/12):** quelle già in coda aspettano;
  quelle nuove **non vengono create**, come con l'invio spento, e il testo rosso e il manuale lo dicono chiaro. Non le
  teniamo ferme in coda perché l'import lascia comunque l'invio spento (in pratica il caso è già «invio spento»), perché
  `EmailAttiva` vera farebbe comparire al cliente il riquadro email della D-16 senza che niente possa partire, e perché
  servirebbe separare «accodabile» da «spedibile» nella coda. **In lista come domanda per Stefano.**
- Corretta la sicurezza, la coda riparte da sola.

### Regole del browser (CSP) e nosniff
- Sulle risposte HTML: `base-uri 'self'; frame-ancestors 'self'; default-src 'self'; script-src 'self'; style-src
  'self'; style-src-attr 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; object-src 'none';`.
- **Solo sulle pagine HTML** (correzione della review): PDF, CSV, immagini, JSON, redirect senza corpo e rifiuti in testo
  semplice tengono la CSP di prima (`base-uri 'self'; frame-ancestors 'self';`), perché in Chrome ed Edge `object-src
  'none'` su un PDF può dare la pagina bianca. L'involucro `rispostaConCSP` (`internal/web/faccia.go`) sceglie quando
  partono le intestazioni.
- Script e stili scritti nelle pagine spostati in file: `pwa.js` (registrazione del worker), `tema.js` (identico a prima,
  tavolozze da `data-scure`/`data-chiave`), `temi.css` generato, `privacy.css`, `processore-audio.js` (il processore del
  dettato, prima un Blob). Gli attributi `on…` sono diventati `data-invia-al-cambio`, `data-confirm` e `data-indietro`,
  gestiti da `app.js`.
- Gli stili fissi della firma sono classi di `app.css`. Negli attributi `style` restano solo i colori del titolare, i
  campioni e le misure del logo: su Safari prima della 15.4 si perdono solo quelli.
- Niente `form-action`: l'iscrizione Telegram è un POST che risponde 302 a t.me.
- `X-Content-Type-Options: nosniff` su ogni risposta: logo, icone, asset, `sw.js`, manifest, 404, healthz.

### Server web e limitatore
- `WriteTimeout` di 5 minuti (`web.TempoScrittura`): copre i 90 s del modello, i 35 s della trascrizione e i download su
  rete lenta. Non ci sono streaming né download del backup via web. `allungaLettura` sposta anche la scadenza di
  scrittura a ogni pezzo caricato.
- Login: si prenota prima l'indirizzo; se è bloccato, l'account si legge con `Bloccato` senza creare voci nuove.

### File di configurazione del PC
- `/etc/gestrip/apparecchio.conf` si apre senza seguire link (O_NOFOLLOW) e senza bloccarsi su una FIFO, e si controlla
  il file già aperto. È rifiutato se non è un file regolare o se gruppo o altri possono scriverlo, con il comando per
  correggerlo (`sudo chmod go-w …`); «link» si dice solo con ELOOP, altrimenti esce l'errore vero. Se manca, la
  configurazione resta vuota come prima. `serve` non parte con il file sbagliato.

### CSV del registro di emergenza
- Le celle di **testo** (descrizione, pagamento, cliente) che iniziano con `=`, `+`, `-`, `@`, anche dopo spazi, tab, CR o
  LF, o che iniziano con tab o CR, prendono un apostrofo davanti. Gli importi, anche negativi, non si toccano.
  L'apostrofo finisce anche nel CSV del pacchetto (accettato).

### Molti errori di password
- Dopo 20 password sbagliate in un'ora (finestra che scorre) sullo stesso account attivo con password, anche da un solo
  indirizzo, parte un avviso «⚠️ Molti errori di password» al titolare: Telegram, poi email; al massimo uno all'ora per
  account. Non blocca niente. Riga d'audit `security.login_failures_notice` (canale, errori, numero di indirizzi, mai gli
  indirizzi). I conti stanno in memoria.

### Vecchi link Flask `/stato/…?pw=` (D-195)
- Freno per busta: 5 codici sbagliati in un'ora fermano i codici di quella busta per un'ora. Durante il blocco anche il
  codice giusto ha la risposta di uno sbagliato (404 «Riparazione non disponibile»). Vale per pagina, poll, messaggio e
  iscrizioni. I link firmati non sono frenati.
- **Atomico** (correzione della review): `prenota`, `restituisci` e `fallito` sotto un solo lucchetto, come
  `ratelimit.Prenota`; i posti sono gli errori più le verifiche in corso, al massimo 5. Senza posto la risposta è quella
  del codice sbagliato, senza verifica.
- La riga `security.legacy_code_blocked` si scrive in disparte, così il quinto errore non è più lento degli altri; la
  pulizia della mappa al più una volta al minuto. I conti stanno in memoria: un riavvio li azzera.
- Chi conosce il numero di una busta può tenerne fermi i vecchi link con 5 richieste l'ora: accettato dalla D-195.

### Tailnet e govulncheck
- Il nome della tailnet è sostituito da `<server>.<tailnet>.ts.net` in `docs/slices/178-pc-nei-testi.md` e
  `docs/handoff/2026-12-09-fine-182.md`, le uniche occorrenze. La storia di git non si riscrive (D-196).
- Job nuovo `vulnerabilita` nella CI con `govulncheck@v1.11.0`, separato dai test e per ora **non bloccante**
  (`continue-on-error`, D-205): diventa bloccante dopo la slice che aggiorna Go e x/crypto, che il coordinatore porta a
  Stefano per il sì. In locale (DB del 11/12/2026) trova **9 vulnerabilità** chiamate davvero dal codice:
  - libreria standard di go1.27.3 (net/http, http2, mime/multipart, encoding/json), corrette in **go1.27.4/go1.27.5**:
    GO-2026-7052, GO-2026-7051, GO-2026-7049, GO-2026-7039, GO-2026-7038, GO-2026-7037, GO-2026-6859;
  - `golang.org/x/crypto` v0.55.0 (ssh, la copia remota SFTP), corrette in **v0.56.0**: GO-2026-6355, GO-2026-6354.

## Test
- Nuovi: `csp_test.go` (anche `TestCSPSoloSulleRisposteHTML`, `TestCSPDelPDFEDellaPagina`), `scadenze_test.go`
  (`TestNuovoServer` esteso, `TestCaricamentoLungoSpostaLaScadenzaDiScrittura`), `posta_in_chiaro_test.go`,
  `errori_password_test.go`, `freno_codice_test.go` (`TestFrenoCodiciInParallelo` con 50 goroutine: 5 posti esatti,
  `TestFrenoCodiciStoriciInParallelo`, `TestFrenoCodiciPulizia`), `TestPermessiDelFile`, `TestIndirizzoBloccatoNonCreaVoci`,
  `TestCSVSenzaFormule`, `TestLoginSbagliatoContaPerLAvviso`, `TestFirmaSenzaStiliNegliAttributi`; banco
  `TestCoperturaSlice200`, `TestCoperturaD205`, `TestDifferenzaConIlTipoDelGo`.
- Quasi tutti visti rossi prima del codice (a runtime o per un simbolo mancante); i test del punto della posta sono stati
  scritti dopo e visti rossi mutando `InChiaroFuori`; `TestCoperturaSlice200` non è stato visto rosso.
- Aggiornati i test con le attese di prima: CSP per tipo (`cspPer`), nosniff fuori dalle pagine, guscio e tema da file,
  microfono, fab-back, privacy, firma, SMTP «none» con host locale, `TestFotoStoricheELimite`.
- Corretto un test instabile della 198: `reCodiceLotto` (`internal/web/lotto_invio_test.go`) finiva con `\b`, che non
  trova il confine quando il codice finisce con «-»; cadeva circa 1 volta su 27 (`TestReinvioLotto`,
  `TestInviaLottoSenzaNumeroDallaPagina`). Dopo: 30 su 30.

## Review (sottoagente Opus, sola lettura, sul codice del primo giro)
- **ALTA probabile, corretta:** la CSP nuova arrivava anche sui PDF. Ora solo sulle pagine HTML.
- **MEDIA, corretta:** il freno `?pw=` si superava con richieste in parallelo. Ora è atomico.
- **MEDIA, corretta nel testo:** il testo rosso diceva «restano in coda» anche per le email nuove (sopra, «Posta»).
- **MEDIA, già corretta:** govulncheck senza `continue-on-error` (D-205).
- **BASSE, corrette:** stili fissi della firma; riga d'inizio blocco più lenta; pulizia a ogni errore; messaggio «link»
  per ogni errore d'apertura del conf; regola del banco non legata a una D (ora `D-205`).
- **BASSA, in lista:** «[::1]» passa il controllo «questo PC» ma come server di posta non si può usare (non apre buchi).

## Mutazioni
Sottoagente Opus, circa 85 minuti e 155k token. Ha scritto 56 mutanti a mano, tutti sulle righe nuove o cambiate del
codice di produzione: posta in chiaro, CSP e nosniff, WriteTimeout, login, avviso delle password sbagliate, freno dei
`?pw=`, permessi di `apparecchio.conf`, CSV di emergenza e regola `coperturaD205` del banco. Ne compilano 55.
- **Primo giro:** 45 uccisi e 10 sopravvissuti (M11, M13, M21, M29, M34, M39, M44, M53, M54, M56).
- **Test aggiunti, solo file `_test.go`:**
  - `TestContaErroriInsieme`, per il lucchetto degli errori di password;
  - `TestFrenoCodiciConfineDellaFinestra` e `TestFrenoCodiciFirmaGiustaRestituisceIlPosto`;
  - casi nuovi di Content-Type in `TestCSPSoloSulleRisposteHTML`;
  - quattro casi «non coperti» in `TestCoperturaD205`;
  - controllo del messaggio «deve essere un file regolare» in `TestPermessiDelFile`.
- **Dopo i test nuovi:** 54 uccisi su 55.
- **M21 resta vivo, ma è equivalente.** M21 toglie la lettura del blocco dell'account quando l'indirizzo è già
  bloccato. I due limiti durano tutti e due 15 minuti, e ogni errore sull'account conta anche per l'indirizzo. Così il
  blocco dell'account non finisce mai dopo quello dell'indirizzo, e oggi nessuna risposta cambia. Conterebbe solo con
  durate diverse.
- **Difetti veri trovati:** nessuno.
- **Codice di produzione:** identico prima e dopo le mutazioni (impronta md5 del diff e dei 6 file nuovi controllate
  dal capo).

## Banco
- **s200a** (codice prima della review, 32 min, memoria minima 22,9 GB): BANCO BROWSER VERDE (60 scenari, 0 inattese,
  0 errori): la CSP non rompe nessun pulsante, compresi dettato, tema e firma. HTTP con 7 inattese, tutte attese di testo
  inline spostato in file (`/sw.js` e `data-tema` in `guscio-titolare`, `@page` e `@media print` in `portale-privacy`):
  coperte con righe D-205 in `bench/deviazioni.json` e attese `atteso_go` che il Go carichi `pwa.js`, `tema.js` e
  `privacy.css`.
- Regola `coperturaD205` in `tools/banco/confronto.go`, stretta: CSP di Phoenix → CSP del Go solo se il Go risponde HTML
  (campo nuovo `TipoGo`); nosniff vuoto → «nosniff»; presenza di nosniff; `onclick` di fab-back tolto. Firma: 16 righe
  D-205 per gli attributi `style` diventati classi.
- Scenario HTTP nuovo `codici-storici-freno` (busta revocata 3/26: codice giusto, 5 sbagliati, codice giusto fermato, link
  firmato, altra busta che risponde) e passo `chiaro` nello scenario browser `provider-posta` (righe D-194).
- **s200b** (codice finale, 32 min, memoria minima 22,6 GB): BANCO VERDE (133 scenari, 1775 passi, 0 inattese) e BANCO
  BROWSER VERDE (60 scenari, 0 inattese, 0 errori), al primo giro sul codice finale. È il suo esito che passa a
  `scripts/check`.
- Dopo s200b sono cambiati solo test e documenti, controllati con un md5 del diff del codice di produzione e dei file nuovi.

## Per il manuale
- Nella posta «Nessuna» cifratura si può scegliere solo per un server su questo PC; per un server esterno serve STARTTLS o
  TLS diretto, altrimenti la pagina non salva.
- Se una configurazione arrivata dal programma di prima manda in chiaro a un server esterno, la pagina dei provider lo
  dice in rosso e nessuna email parte; quelle nuove non vengono create finché non si corregge.
- Dopo 20 password sbagliate in un'ora sullo stesso account arriva al titolare un avviso «⚠️ Molti errori di password»,
  al massimo uno all'ora. Non blocca nessuno.
- I vecchi link «/stato/…?pw=»: dopo 5 password sbagliate in un'ora su una busta, quei link restano fermi per un'ora, anche
  con la password giusta.
- Il CSV del registro di emergenza mette un apostrofo davanti ai testi che iniziano con = + - @, così Excel non li legge
  come formule.
- Il file `/etc/gestrip/apparecchio.conf` non deve poter essere scritto da altri utenti, altrimenti GestRip non parte.
- Capitoli 07 e 14 aggiornati. Il registro di emergenza non ha ancora un capitolo (arriva con la 190).

## In lista
- Domanda per Stefano: tenere in coda le email create durante la posta bloccata (servono uno stato «fermo» del provider e
  una decisione sul riquadro della D-16).
- Slice «Go 1.27.5 + x/crypto 0.56.0» (il coordinatore la porta a Stefano); dopo, il job `vulnerabilita` diventa
  bloccante.
- La 200b (X-Forwarded-For solo da loopback, tetto dei reset, limitePubblico su /reset /invito /configura), senza via.
- Circa 363 nomi dei PC (otto-vps, pc-fisso…) nei documenti e in `ci.yml` del repo pubblico.
- «[::1]» ammesso come server di posta locale ma inutilizzabile; allineare l'elenco della D-205.
- Il proprietario di `apparecchio.conf` non si controlla: un file 0644 di un altro utente passa.
- Test instabile nuovo: `TestPartenzaESalute` (`internal/sidecar`, pacchetto non toccato) è caduto una volta nel primo
  giro di `scripts/check` del 15/12 senza righe d'errore registrate; 20 su 20 verdi da solo.
