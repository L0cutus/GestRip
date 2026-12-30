# Sviluppo

## Strumenti a versione fissata

| Strumento | Versione | Verifica |
|---|---|---|
| Go | 1.27.5 (linux/amd64), riga `toolchain go1.27.5` di `go.mod` (slice 201a) | Go 1.27.3 in `~/sdk/go1.27.3` (sha256 `65efbc80fdc1fa2cd2631cad5b481777a68e8725f34e89f50fc6ac714e379b40` da go.dev/dl) lo scarica da solo con `GOTOOLCHAIN=auto` nella cache dei moduli (`~/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64`), verificato sul checksum database; la CI lo prende da `go-version-file` |
| gitleaks | 8.30.1 (linux_x64), in `~/.local/bin/gitleaks-8.30.1` | sha256 `551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb` dal file checksums della release |
| shellcheck | 0.12.0 (linux.x86_64), in `~/.local/bin/shellcheck-0.12.0` | archivio `shellcheck-v0.12.0.linux.x86_64.tar.gz` della release GitHub `koalaman/shellcheck`, sha256 `11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e`: la release non ha un file di checksum, l'impronta è il `digest` dell'asset nell'API di GitHub (letto il 25/12/2026), uguale a quella calcolata sull'archivio scaricato. La CI scarica e verifica lo stesso archivio |
| staticcheck | 2026.2.2 (`honnef.co/go/tools` v0.8.2) | dichiarato come `tool` in `go.mod`: `go tool staticcheck` |
| errcheck | v1.30.0 (`github.com/kisielk/errcheck`) | dichiarato come `tool` in `go.mod` (hash in `go.sum`): `go tool errcheck` |
| govulncheck | v1.11.0 (`golang.org/x/vuln`) | `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0` (job `vulnerabilita` della CI, slice 200): il modulo scaricato dal proxy è verificato sul checksum database di Go; non è un `tool` di `go.mod` per non spostare le versioni condivise con staticcheck |
| Playwright (livello browser del banco) | 1.58.2, con il Chromium della base | immagine `grgo-banco-browser:1.58.2` da `tools/banco/browser/Dockerfile`, sotto |
| jsQR (nel binario, lettore QR della fotocamera) | 1.4.0, Apache-2.0 | `internal/web/statici/jsqr.min.js`, sha256 `bc40c8a15196236b2314db0856f72ca0b49980cd5413b8c852a7349f5fee0859`: `dist/jsQR.js` di `jsqr@1.4.0` (https://github.com/cozmo/jsQR), lo stesso file dello standalone a `go-baseline` (`assets/vendor/jsqr.min.js`); licenza e origine in `internal/web/statici/LICENSE-jsqr.txt`; `TestJsQRNelBinario` fissa l'impronta |

**Immagine del livello browser del banco** (slice 040a). Base
`mcr.microsoft.com/playwright:v1.58.2-noble@sha256:65cefd09a5e943921ecd3a6e5414c603db2eb161e9eb48f2e2ccc63486dc7dc0`
(linux/amd64, Ubuntu 24.04, Node 24, Chromium di Playwright 1.58.2: la stessa dello standalone,
`browser/Dockerfile` a `go-baseline`). Il pacchetto npm `playwright` 1.58.2 (con `playwright-core`
1.58.2) si installa con `npm ci --ignore-scripts` dal `package-lock.json`, con le impronte
`sha512` del registro; nessun browser scaricato. `libnss3-tools` (per `certutil`) è fissato a
`2:3.98-1build1`, la versione del pocket della release di noble, che non sparisce dall'archivio ed è
la stessa di `libnss3` nella base (senza la versione apt prenderebbe `-updates` e aggiornerebbe
anche `libnss3`). Si costruisce da pc-fisso, nel repo, scaricando prima la base per digest:

    sg docker -c "docker pull mcr.microsoft.com/playwright:v1.58.2-noble@sha256:65cefd09a5e943921ecd3a6e5414c603db2eb161e9eb48f2e2ccc63486dc7dc0"
    sg docker -c "<banco> immagine-browser"      # docker build --pull=false con l'etichetta dell'impronta

`banco immagine-browser` mette sull'immagine l'etichetta `grgo.banco.impronta`, lo SHA-256 di
`Dockerfile`, `package.json`, `package-lock.json` ed `entrypoint.sh`; `banco esegui` la confronta
con i file di adesso e, se l'immagine manca o è stata costruita da altri file, si ferma e dice di
ricostruirla. Il container parte con `--pull never`. L'immagine contiene solo le dipendenze e
`entrypoint.sh` (CA dell'istanza nel database NSS di Chromium, `DEBUG` e affini tolti: l'uscita di
debug di Playwright contiene indirizzi e valori dei moduli; `node --check` dello script prima del
giro). Lo script degli scenari, `tools/banco/browser/banco.mjs`, si monta in sola lettura a ogni
giro, quindi cambiarlo non vuole una nuova immagine.

Il binario si compila senza CGO e con il tag `nodynamic`:
`CGO_ENABLED=0 go build -tags nodynamic ./...` (anche `go test`, `go vet` e il banco; basta
`GOFLAGS=-tags=nodynamic`). Senza il tag `gen2brain/webp` (miniature WebP, tema H) porta il
caricamento di libwebp di sistema e il binario diventa dinamico: `internal/imaging` allora non
compila (`serveIlTagNodynamic`), apposta.

## Dopo il clone

    git config core.hooksPath scripts/githooks

Serve anche l'elenco delle parole vietate, **fuori dal repo**:
`~/.config/gestrip-go/parole-vietate.txt` (permessi 0600). Una parola o frase per riga, senza
maiuscole: nomi veri di negozi, clienti, persone, indirizzi email o percorsi privati. Senza
l'elenco i commit si fermano. Si può indicare un altro percorso con `GESTRIP_PAROLE_VIETATE`.

Per il banco serve anche `~/.config/gestrip-go/percorsi-produzione.txt` (0600): i percorsi
dell'installazione di produzione sulla macchina, uno per riga, che `tools/banco` non tocca mai
(`/opt/gestrip` è già compreso). Sta fuori dal repo perché contiene il nome del negozio
(`GESTRIP_PERCORSI_PRODUZIONE` per un altro percorso).

## Controlli

- **Ogni commit** (`scripts/githooks/pre-commit` e `commit-msg`): gitleaks sulle modifiche in
  staging, parole vietate nelle righe aggiunte e nel messaggio.
- **Ogni slice** (`scripts/check`, l'equivalente di `mix precommit`): shellcheck, gofmt, vet, staticcheck,
  errcheck, build senza CGO, test con la sola CPU, copertura dell'inventario, gitleaks e parole vietate su
  tutto il repo e la sua history.
- **shellcheck** (`scripts/controlla-script`, in `scripts/check` e in CI): controlla ogni script di shell del repo, trovato
  per estensione o dalla prima riga, hook di git compresi. Se manca, se la versione è diversa o se non trova nessuno script
  è un errore, mai un salto. `SHELLCHECK` indica un altro percorso. Un'eccezione si scrive sopra la riga, con il motivo
  (`# shellcheck disable=SCnnnn # perché`). Non guarda i comandi dentro i workflow e i Dockerfile.
- Tutto passa da `scripts/limiti.sh` (`systemd-run --user --scope`, CPU 800%, RAM 16G,
  `nice 19`), perché pc-fisso fa girare il dettato del negozio. I limiti si cambiano con
  `GESTRIP_CPU_QUOTA` e `GESTRIP_MEMORY_MAX`.

## Copertura dell'inventario

Ogni test che chiude una voce dell'inventario porta il segno nel commento di documentazione:

```go
// inventario: RIP-S-48, RIP-S-47
// Ristampa 12–12 a contatore 300: il contatore resta 300.
func TestEtichetteRistampaNonAbbassaIlContatore(t *testing.T) { … }
```

Il segno vale solo sopra un `func TestXxx`; altrove è un errore. Comandi:

    go run ./tools/copertura                       # riepilogo
    go run ./tools/copertura -tabella              # una riga per voce
    go test -tags nodynamic -json ./... > /tmp/r.json && go run ./tools/copertura -risultati /tmp/r.json -verifica
    go run ./tools/copertura -risultati /tmp/r.json -rilascio   # blocca se una voce v1 non è chiusa

L'inventario completo si legge da `~/Condivisi/GestRip-Go/inventario-funzioni.md` (o
`GESTRIP_INVENTARIO`, o `-inventario`) ed è privato. Nel repo c'è solo `docs/inventario-elenco.tsv`
(ID, titolo, destino), che la CI legge al posto dell'inventario (PIANO §8.3, A2). Dove l'inventario
c'è, la copertura controlla che l'elenco sia allineato; dopo una modifica all'inventario:

    go run ./tools/copertura -scrivi-elenco

Lo scrive solo se nessun titolo contiene una parola di `~/.config/gestrip-go/parole-vietate.txt`
(o `GESTRIP_PAROLE_VIETATE`); senza quell'elenco rifiuta.

## Errori ignorati

`errcheck` blocca ogni errore non guardato, anche nei test. Un errore che non serve si scarta con
`_ =` esplicito e una parola sul perché, così si vede in review. Le uniche eccezioni globali sono
in `scripts/errcheck-escluse.txt`, ognuna motivata (`Rows.Close`, `Tx.Rollback` in defer).

## Rotte

- Le rotte si registrano nel mux della faccia (`internal/web`) e passano da `faccia`, che legge il
  percorso come Phoenix e risponde il 404 dello standalone a tutto il resto.
- **Niente pattern a sottoalbero** (che finiscono con `/`, come `GET /r/`): darebbero redirect;
  `faccia` li tratta come 404. Si usa `GET /r/{token}`.
- I gestori leggono i segmenti con `r.PathValue(...)`, **mai** `r.URL.Path`: dopo la riscrittura
  contiene i `%2F` decodificati.
- Sulla faccia interna ogni rotta si registra con `f.rotta(mux, "METODO /percorso", permesso, h)`
  (`internal/web/ruoli.go`): `aperta`, `personale` o `soloTitolare`. La catena (pagina, sessione,
  CSRF per i POST, accesso, ruolo) la mette `rotta`, nell'ordine dello standalone; `f.speciale`
  solo per le rotte con una catena loro (`/healthz`, `POST /login`).
- Sulla faccia pubblica ogni rotta si registra con `f.rottaPubblica(mux, "METODO /percorso", h)`
  (intestazioni delle pagine e, per i POST, il CSRF della faccia pubblica, per costruzione), o con
  `f.speciale` se sta fuori dal pipeline `:browser` dello standalone (`/healthz`). Mai
  `mux.Handle` diretto, su nessuna delle due facce (`TestNessunaRottaFuoriDallaTabella`): i test di
  CSRF, intestazioni e registro iterano sull'elenco `f.rotte`.
- Ogni rotta nuova va nella **tabella dei permessi** (`tabellaPermessi` in
  `internal/web/ruoli_test.go`) con il permesso dello standalone, altrimenti il test fallisce.
  Un'azione «solo titolare» dentro una pagina comune (EME-12/13/14, CLI-24/25, vendite, cestino)
  ha già la sua riga con il messaggio dello standalone: la slice che la porta scrive la rotta Go e
  un test con il POST forgiato dal dipendente. La rotta si registra con
  `f.azioneDelTitolare(mux, "POST /…", rifiuto, torna, h)` (slice 035): il dipendente torna alla
  pagina (`torna`) con il messaggio della riga, non a `/` con «Operazione riservata al titolare.»
  (`TestAzioniDelTitolareConIlLoroRifiuto`).
- **Scheda della busta: aperture e mostre** (slice 037b, D-44 come applicata). Ogni risposta che
  mostra i dati della scheda scrive la riga della propria azione o `repair.viewed`, a meno che la
  richiesta porti un segno monouso valido del server (`internal/web/segni.go`, legato a utente,
  nonce e busta). Regole:
  - la GET legge con `f.mostraOApri` (segno nel parametro `mostra`); ogni disegno della scheda
    passa da `f.disegnaScheda`, che mette il segno della pagina nei link «Modifica» e «Annulla» e,
    come campo nascosto `mostra`, in **ogni modulo** della scheda;
  - ogni azione della scheda chiama una volta `f.segnoDelModulo(r, id)` e consuma il segno della
    pagina;
  - un'azione riuscita, che ha scritto la sua riga, torna con `f.allaScheda(r, id, esito)`;
  - un rifiuto, un'azione che non cambia niente o un guasto (nessuna riga sua) torna con
    `f.dopoRifiuto(r, id, conSegno)` e ridisegna leggendo con `f.leggiDopoRifiuto`: senza il segno
    della pagina la scheda mostrata è un'apertura vera, con la riga e il segno «letto»;
  - un'azione del titolare della scheda torna con `f.tornaAllaScheda`;
  - la catena dei segni dura al più un'ora (`durataCatena`) dall'ultima riga scritta da quella
    sessione per quella busta (apertura vera con `f.apri`, o azione riuscita con `f.allaScheda`): un
    segno emesso da una pagina mostrata senza riga ne eredita l'inizio. Al più 64 segni per
    sessione, nessuno per una HEAD;
  - mai `"/repairs/<id>"` scritto a mano in un gestore della scheda. La lettura senza audit
    `buste.Scheda` ha i chiamanti fissati da `TestLetturaSenzaAuditSoloDaiChiamantiNoti`: un
    chiamante nuovo si aggiunge lì, con il perché nel commento di `buste.Scheda`.
- **Guscio delle pagine** (`internal/web/guscio.go`, slice 015). La superficie la decide la rotta,
  in modo esplicito come `:staff_shell` dello standalone: il guscio interno (menu ☰, tavolozze,
  «🏠 Lista», manifest e worker) solo per le rotte registrate con
  `f.rottaConGuscio(mux, pattern, permesso, h)`, che non accetta `aperta`. Va usata per ogni rotta
  che disegna una pagina interna, anche per un POST che la ridisegna (l'elenco è fissato da
  `TestRotteConGuscio`). Le rotte aperte di login e reset (`rotteIngresso`) hanno solo manifest e
  worker. Ogni altra rotta è pubblica (niente manifest, niente tavolozza), anche se è del
  personale: è il caso dell'anteprima del cliente. Il menu e le schede delle Impostazioni
  sono tabelle con tutte le voci dello standalone (`vociMenu`, `schedeImpostazioni`): una voce
  compare da sola quando la sua rotta `GET` è registrata. Una pagina nuova delle Impostazioni
  mette `{{template "schede" .}}` dopo `<main class="gs-page">`, chiude con `</section>` e si
  aggiunge a `schedaDelModello`.
- Foglio, script e icone stanno in `internal/web/statici/`, incorporati nel binario. Le pagine li
  collegano con `{{asset "app.css"}}`: l'indirizzo ha un pezzo dell'hash del contenuto ed è in
  cache un anno, e si serve solo così com'è scritto (niente barre in più né caratteri codificati).
  Il worker mette in cache solo `/assets/…` senza query e la lista del precache: nessuna rotta
  nuova deve ricadere in quella regola (`TestNessunaRottaNellaCacheDelWorker`).
- **Link storici della vecchia app Flask (slice 064):** sulla faccia pubblica `GET /stato/{busta}/{anno}`,
  `GET /stato/{busta}/{anno}/poll`, `POST /stato/{busta}/{anno}/messaggio`, `GET /foto/{slug}/{file}` e
  `GET /thumb/{slug}/{file}` (`internal/web/pagina_storica.go`, regole in `internal/buste/storica.go`).
  La credenziale è `pw`, oppure `t` ed `exp`, lette come `param/2` (solo un testo; nel poll dalla query,
  nel messaggio dai campi del modulo: la query del POST non conta) e rimandate nell'ordine `pw`, `t`,
  `exp` nel poll, nei campi nascosti del modulo e nel redirect (`legacy_credential/1`). Gli indirizzi
  si scrivono come Phoenix (`segmentoPhoenix`: tutto tranne lettere, cifre e `-_.~` diventa `%XX`) e
  Plug (`queryPlug`: le coppie nell'ordine dato, `URI.encode_www_form/1`), misurati nell'immagine
  dello standalone. Le email-optin/optout del link storico sono della 070 (sezione «Avviso email della
  pagina del cliente»), le telegram-optin/optout della 072 (sezione «Iscrizione Telegram della pagina del
  cliente»). La pagina riusa `pagina_cliente.html`: gli indirizzi delle foto, del poll e del modulo li
  prepara il gestore (`FotoPagina[i].Src`, `IndirizzoPoll`, `IndirizzoMessaggio`, `Credenziale`).
- **Portale ritirato e informativa (slice 065):** sulla faccia pubblica `GET /m/{codice}` e
  `GET /m/{codice}/{resto...}` (410 «Portale non più attivo», `rottaPubblica`), `GET /m/{codice}/sw.js`
  (`f.speciale`: fuori dal pipeline delle pagine, niente sessione, `text/javascript`, `no-cache`) e
  `GET /privacy` (`internal/web/portale_privacy.go`). Nessuna conta nel limite (`famigliaDi` non le ha);
  `{codice}` e `{resto}` non si leggono mai. Il QR dell'informativa è `qrSVG` sull'indirizzo pubblico
  configurato (mai l'`Host`); senza `indirizzo_pubblico` non c'è. Il profilo del negozio si legge con
  `buste.LeggiProfiloNegozio`. Una pagina pubblica i cui dati hanno `titoloPagina()` ha il titolo
  «… · Laboratorio» anche fuori dal guscio (`mostraPubblica`).
- **Anteprima del cliente (slice 065):** sulla faccia interna `GET /repairs/{id}/anteprima-cliente`
  (`f.rotta`, `personale`, senza guscio: la pagina è del cliente), `internal/web/anteprima_cliente.go`
  e `buste.AnteprimaCliente` (`paginaDove` per id, fuori dal cestino, più la riga
  `repair.customer_preview_viewed`). Disegna `pagina_cliente.html` con `Anteprima`: barra
  `#customer-preview-banner`, `fieldset` spento, nessun modulo con `action` né token CSRF, niente
  `data-poll-url`, foto dalla rotta del personale (`/repairs/<id>/photos/<foto>`, che scrive la sua riga),
  🏠 e ← di `public_fabs/1`, l'informativa sull'indirizzo pubblico (la faccia interna non ha
  `/privacy`). Il messaggio del personale nella sessione si toglie (`clear_flash/1`).
- **Popup «📲 Avvisa cliente» (slice 066):** sulla faccia interna `GET /repairs/{id}/avviso` e
  `POST /repairs/{id}/avviso` (`rottaConGuscio`, `personale`: il POST ridisegna il popup dopo un testo
  vuoto) e `POST /repairs/{id}/azzera-avviso` (`f.rotta`, `personale`), in `internal/web/avvisi.go`, con
  il dominio in `internal/buste/avvisi.go` (bozza, invio, link, avviso di ritiro), `modelli.go` (le nove
  famiglie `wa_*`, i predefiniti, `ErroreModello` = `format_error/2`) e `whatsapp.go` (`NumeroWhatsApp`,
  `IndirizzoWaMe`). Regole:
  - la GET **non scrive niente** (nemmeno il link: `{link}` resta il segnaposto) ed è la pagina del popup
    (`pagine/avviso.html`, `#notice-popup`); da dove si parte lo dice la query: dalla scheda il segno
    della scheda in `mostra` (non si consuma: lo usano «Annulla», che torna alla scheda senza
    `repair.viewed`, e il modulo), dalla lista `da=lista` con i filtri in `lista` (riscritti come
    `listaDelModulo`), dopo «Rispondi» `scopo=risposta`. Dalla lista una busta chiusa torna alla lista
    con «La busta è chiusa: niente è stato inviato.»;
  - il modulo rimanda nei campi nascosti ciò per cui il popup era disegnato (`buste.Disegnata`: scopo,
    tipo, canale, numero, controparte); `InviaAvviso` rilegge la busta e rifiuta senza scrivere se è
    cambiato qualcosa (i motivi e i testi di `NoticePopup.refusal/1`), poi il link in una transazione sua
    (`garantisciLink` = `ensure_public_link/2`), poi la riga WhatsApp (`registraConsegna`, con il timbro
    `link_inviato_il`) o, per l'avviso di ritiro, il blocco `avviso_pronta_il` con la riga, l'evento e
    `ready_notice.sent` in una transazione (`avvisaRitiro`). Senza `indirizzo_pubblico` un testo con
    `{link}` non parte (`ErrLinkNonSalvato`, prima di emettere il link);
  - riuscito: senza JavaScript il redirect a `wa.me` (la pagina stessa va a WhatsApp); con
    `Accept: application/json` il JSON `{"url": …}` con `no-store`. **D-74 (fatta per il popup):**
    `app.js` apre la scheda vuota al tocco, manda il modulo con `fetch`, e solo con il JSON (cioè dopo le
    scritture) manda la scheda vuota a wa.me e questa pagina alla lista ricordata (`gestrip:list-return`
    di `#list-return`); un rifiuto chiude la scheda vuota e mostra la pagina della risposta. Il link del
    pannello QR è della 068 (sotto); il lotto inviato della 091 e il reinvio del lotto della 093 (sezione dei lotti); gli
    altri link wa.me della D-74 (preventivo) arrivano con le loro slice; i solleciti agli artigiani con la 083 (sezione
    «Solleciti all'artigiano»);
  - il canale è sempre WhatsApp: `sceglieTelegram` è il punto che la 074 completa. Dalla 072 l'avviso del
    popup sul link Telegram che non porta a niente (`TelegramSpento`) segue `TelegramDisponibile`. Il numero dei
    testi è quello visibile (D-64);
  - con JavaScript il 📲 e «📲 Avvisa cliente» (`data-avviso`) chiedono la pagina del popup e ne mettono il
    riquadro sopra la pagina (`avviso-sopra`); «Annulla», Esc e un tocco fuori lo tolgono senza richieste.
  - **differenze dichiarate dallo standalone:** dopo l'invio la lista non mostra «Messaggio registrato in
    lista: WhatsApp si apre con il testo.» (come lo standalone dalla sua slice 225, dove il messaggio si
    perde con la navigazione); dopo «Rispondi» il popup è una pagina intera (`/repairs/{id}/avviso?scopo=
    risposta`), non un riquadro sopra la scheda: Esc e un tocco fuori non lo chiudono, «Annulla» sì (torna
    alla scheda con il segno);
  - il tipo rimandato dal modulo è controllato: uno di `ready`, `update`, `reply`, e `reply` solo con
    `scopo=risposta` (altrimenti il rifiuto di «tipo cambiato»).
- **«📲 Salva e avverti cliente» (slice 068, RIP-S-04, CLI-29):** nessuna rotta nuova. Il modulo di modifica
  (`POST /repairs/{id}/modifica`) ha il pulsante `#save-and-notify` (`name="then" value="notify"`) dopo
  «Salva modifiche», solo su una **riparazione** `pronta` con un numero WhatsApp della controparte
  (`datiModulo.SalvaEAvverti` = `@repair.status == "pronta" && @send_address`; la compro oro valutata no, come lo
  standalone). Salvato, `dopoSalvaEAvverti` (= `then_notify/2`) rilegge la bozza con `ApriAvviso` (non scrive) e,
  se la busta è ancora pronta e ha un numero, va al popup `/repairs/{id}/avviso?mostra=<segno>` con «Riparazione
  aggiornata.»; altrimenti (un `then` forgiato, una busta lasciata senza numero) è un salvataggio semplice. Un
  rifiuto ridisegna il modulo, mai il popup. Il popup è la pagina intera della 066, come dopo «Rispondi» (lo
  standalone lo apre sopra la scheda: differenza già dichiarata per la risposta, Dubbio della 068). Con
  JavaScript `data-invio-unico` spegne i pulsanti al primo invio e un pulsante spento non manda il suo valore:
  `app.js` copia nome e valore del pulsante premuto in un campo nascosto (`data-copia-pulsante`, tolto da
  `pageshow`) prima di spegnerlo.
- **Avviso di ritiro dal pannello del QR (slice 068, RIP-H-26, D-74):** dopo «✅ Valutata» (`DopoAvviso`,
  `POST /repairs/{id}/qr-avanza` con la conferma) `avvisaDopoValutazione` = `qr_announce/2`: lo stato è già
  avanzato; `buste.AnnunciaRitiro` = `ReadyNotice.announce/3` (numero → `ErrNessunRecapito`, testo della famiglia
  d'avviso → `ErrModelloRitiro`, link con `mettiLink` → D-46 estesa senza `indirizzo_pubblico`, poi il blocco
  `avvisaRitiro` di «Invia»). **Differenza dichiarata, senza D:** `AnnunciaRitiro` controlla subito anche il
  numero presente ma non componibile («n/d»), prima del testo e del link; lo standalone lo scopre dopo, dentro
  `notify/4`, quando ha già emesso il link della busta. Il messaggio è lo stesso («(no WA, telefono
  mancante)»), il Go non emette un link inutile. Registrato: la pagina della scansione (200, `no-store`, `data-qr-esito="ok"`) con
  «✓ valutata» e il riquadro `#qr-opening` («· avviso registrato», `#qr-send-opening` «↗ Apri WhatsApp»
  `target="_blank"` `data-qr-apertura`, `#qr-opening-consulta`), senza il pannello delle azioni. Non registrato:
  la lista di «Chiudi» con il messaggio dello standalone («✓ valutata (no WA, telefono mancante)» come info; «—
  già stata avvisata: …», «— è in un lotto ancora aperto: …», «— testo «…» non valido: …. Avviso non
  registrato.», «— avviso non registrato.» come errore) e, senza `indirizzo_pubblico`, «✓ valutata — avviso non
  registrato: manca «indirizzo_pubblico = …» …» (D-46 estesa, Dubbio della 068). Il secondo invio dello stesso
  modulo (busta già valutata) non avvisa di nuovo: «✓ valutata» e la lista. **D-74:** con JavaScript il tocco su
  «↗ Apri WhatsApp» apre wa.me nella scheda nuova e porta la pagina alla lista di «Chiudi»; «Chiudi» ed Esc su
  un riquadro con `#qr-opening` vanno alla lista vera (ricaricata) invece di togliere il riquadro (lo
  standalone ricarica la lista sotto il popup). Senza JavaScript il link resta com'è (scheda nuova).
- **«📨 Invii registrati» e «Togli dalla lista» (slice 067, CLI-37, RIP-S-21):** sulla faccia interna
  `POST /repairs/{id}/togli-invio` (`f.rotta`, `personale`, campo `invio`), in `internal/web/invii.go`, con
  il dominio in `internal/buste/invii.go` (`Scheda.Invii`, `TogliInvio`). La lista è il `<details
  id="repair-send-history">` chiuso sotto «Rispondi al cliente», solo con degli invii (anche senza più il
  numero): conteggio, una didascalia per canale presente (WhatsApp, email, Telegram, in quest'ordine), le righe
  dalla più recente per id con canale (« · all'artigiano»), stato e ora (`accettato_il`, o `accodato_il`),
  indirizzo (mai la chat di Telegram cliente; «contatto scelto sul telefono»), testo (link dell'email
  mascherati come `mask_links/1`, Telegram senza HTML come `plain_text/1`). «Togli dalla lista» solo su una riga
  WhatsApp senza avviso di ritiro; il dominio rifiuta in transazione una riga di un altro canale o di un'altra
  busta (`ErrInvioNonInLista`) e la riga di un avviso di ritiro (`ErrInvioAvvisoPronta`), poi `DELETE` e
  `outgoing.handoff_discarded` (canale, parte, busta; mai il testo). Il timbro «link inviato» resta. Messaggi
  dello standalone: «Messaggio tolto dalla lista.», «Questo messaggio non è più in lista.», «Questo è l'avviso
  di pronta: si annulla con «azzera avviso», non da qui.».
- **«Testi dei messaggi» (slice 067, CLI-38, ADM-13):** sulla faccia interna `GET /settings/templates`,
  `POST /settings/templates` («Salva il testo») e `POST /settings/templates/ripristina` («Ripristina
  predefinito», `formaction` dello stesso modulo, con `data-confirm`), tutte `rottaConGuscio` e
  `soloTitolare` (`internal/web/testi.go`, `pagine/testi.html`; scheda «Messaggi WhatsApp» delle
  Impostazioni, che dalla 067 è la prima scheda del Go: `/settings` va lì). Il dominio è in
  `internal/buste/modelli.go`: le **quindici** famiglie della pagina dello standalone (nove `wa_*`, due `tg_*`,
  quattro `email_*`) con etichette, campi, predefiniti ed esempi dell'anteprima; `ErroreModello` =
  `format_error/2` con le due regole delle email (`{link_conferma}` obbligatorio, oggetto su una riga);
  `SalvaModello` = `put/3` (casella vuota = predefinito, più di 4000 grafemi = `ErrModelloTroppoLungo`, testo non
  valido = `*ModelloRifiutato`, poi impostazione e `outgoing.template_saved` con `family`, `default`, `valid`
  in una transazione, mai il testo). I testi Telegram ed email si salvano già ma li compongono la T4.7 e la 069.
  Il modulo manda `\r\n`: il gestore lo fa `\n` prima di tutto (LiveView manda allo standalone il valore della
  casella con `\n`). **Differenza dichiarata:** l'anteprima è quella del testo disegnato (salvato, o rifiutato),
  non si aggiorna mentre si scrive (lo standalone la rifà a ogni tasto, `phx-change`): dubbio della 067.
- **«Provider di invio» (slice 069b, ADM-09, CLI-52 parte email, D-03, D-27):** `GET /settings/providers`, `POST
  /settings/providers/smtp` (`rottaConGuscio`), `POST /settings/providers/prova`, `POST /settings/providers/accensione`,
  `POST /settings/providers/sospese/{id}/scarta` e `…/manda` (`f.rotta`), tutte `soloTitolare`; scheda «Provider»
  delle Impostazioni (`schedaDelModello["provider"]`). Regole nella sezione dell'email, sotto. **Parte Telegram
  (slice 071, ADM-10):** `POST /settings/providers/telegram` (`rottaConGuscio`), `POST /settings/providers/prova-telegram`,
  `POST /settings/providers/notifiche-clienti`, `POST /settings/providers/accensione-telegram` (`f.rotta`), tutte
  `soloTitolare`; scarta e manda dei messaggi Telegram in coda sono le due rotte `sospese/{id}` di sopra. Regole
  nella sezione Telegram, sotto.
- **Popup senza `indirizzo_pubblico` (D-46 estesa, slice 067):** il popup ha `#notice-link-missing` («{link} e
  {telegram_optin} non si possono usare: manca «indirizzo_pubblico = …» in <file>, poi riavvia gestrip serve
  con «…». Togli {link} dal testo per mandarlo senza link.», `f.linkMancante`; l'ultima frase dalla 069c, e dalla
  071 nomina quello che il testo contiene: «Togli {telegram_optin} …» o «Togli {link} e {telegram_optin} …»); un testo con `{link}` o `{telegram_optin}` è `buste.ErrSenzaIndirizzoPubblico`
  (avvolge `ErrLinkNonSalvato`, prima di emettere il link) e il popup si ridisegna con il testo e «Messaggio
  non inviato: manca …», come dopo un testo vuoto. Niente si scrive.
- **Link Telegram dei messaggi (slice 066, completato con la 072):** sulla faccia pubblica
  `GET /r/{token}/telegram` (`rottaPubblica`, famiglia `/r/` del limite), quello che `{telegram_optin}`
  diventa all'invio, come `telegram_link/2`: link che non apre niente o busta dell'oreficeria (anche chiusa)
  il 404 «Riparazione non disponibile»; busta chiusa la sua pagina con «Questa riparazione non riceve più
  avvisi.»; canale non disponibile 503 `text/plain; charset=utf-8` «Servizio notifiche temporaneamente non
  disponibile.» con le intestazioni pubbliche, senza scrivere niente; oltre il limite 429 in testo semplice;
  altrimenti un token nuovo di 60 minuti e il 302 a t.me (sezione «Iscrizione Telegram della pagina del
  cliente», sotto).
- **Popup «📲 Notifica Telegram al cliente» (slice 074, CLI-47, RIP-H-18):** sulla faccia interna
  `POST /repairs/{id}/notifica-telegram` (`f.rotta`, `personale`; campi `notifica`, il gettone del popup, e
  `azione`, `invia` o `annulla`), in `internal/web/telegram_avvisi.go`. Il popup non ha una rotta sua: lo
  disegna `mostraConInfo` sulla pagina dopo il cambio di stato (sezione «Avvisi Telegram», sotto).
- **Anagrafica degli artigiani (slice 076, ART-01…04):** sulla faccia interna `GET /settings/anagrafiche`,
  `POST /settings/anagrafiche/artigiani` e `POST /settings/anagrafiche/artigiani/{id}` (`rottaConGuscio`: ridisegnano la
  pagina dopo un rifiuto, con i valori scritti) e `POST /settings/anagrafiche/artigiani/{id}/elimina` (`f.rotta`, sempre
  un redirect alla pagina), tutte `personale` come la live_session dello standalone (`internal/web/anagrafiche.go`,
  dominio in `internal/buste/artigiani.go`). «Profilo negozio» (ADM-02) compare solo al titolare quando
  `GET /settings/shop` è registrata (dalla 087 lo è sempre: sotto); le oreficerie clienti sono della 086 (sotto). Il
  telefono si normalizza con `telefono.Normalizza` (`internal/telefono`, dalla slice 104; prima `buste.NormalizzaTelefono`) (= `normalizza_telefono`, cifre di Python);
  il doppione è a maiuscole esatte alla creazione e con `LOWER` (solo ASCII) alla modifica, come lo standalone.
- **Oreficerie clienti nella stessa pagina (slice 086, ORE-01…03):** `POST /settings/anagrafiche/oreficerie` e
  `POST /settings/anagrafiche/oreficerie/{id}` (`rottaConGuscio`, `personale`, `internal/web/anagrafiche.go`, dominio in
  `internal/buste/oreficerie.go`: `Oreficerie`, `CreaOreficeria`, `ModificaOreficeria`, tipo `OreficeriaCliente` perché
  `Oreficeria` è già quella della scheda). Il riquadro `#oreficerie` sta **sopra** quello degli artigiani, come nello
  standalone; i campi sono `oreficeria[name]` e `oreficeria[phone]` (stessi ID dello standalone: `oreficerie-<id>`,
  `edit-oreficeria-<id>`, `oreficeria-name-<id>`, `new-oreficeria-form`, `oreficerie-empty`). La riga 1 («il negozio
  stesso», portata dall'import) non si elenca e non si modifica: per la modifica è un id che non c'è, «Oreficeria non
  trovata o non modificabile.». Il doppione in creazione è l'indice unico (a maiuscole esatte, vede anche la riga 1);
  in modifica è `LOWER` (solo ASCII) fra le sole esterne (id > 1), poi l'indice unico per il nome esatto, negozio
  compreso. **Non c'è nessuna rotta di eliminazione** (ORE-03: quella voluta dopo la v1 è un'altra funzione) e le
  oreficerie create dal banco restano nei menu delle altre pagine fino alla fine del giro: lo scenario browser
  `anagrafica-oreficerie` usa nomi propri per vista che cadono in fondo («Zz Banco 086 desktop» e «… telefono»).
  La riga 1 («Negozio», senza telefono) la semina la migrazione `0020_negozio_oreficeria.sql` con
  `INSERT OR IGNORE`, come quella dello standalone: su un database nuovo la prima oreficeria creata prende l'id 2; su un
  database che ha già l'id 1 (un import, o un'altra riga) non cambia niente. L'import (`importer.Importa`) toglie la
  riga seminata prima di copiare quella dello standalone (nome e telefono suoi), altrimenti l'INSERT dell'id 1
  andrebbe in conflitto. Nei test la riga 1 con un nome proprio si scrive con `INSERT OR REPLACE`.
- **Profilo del negozio (slice 087, ADM-02):** sulla faccia interna `GET /settings/shop` e `POST /settings/shop`
  (`rottaConGuscio`, `soloTitolare`, `internal/web/negozio.go`, `pagine/negozio.html`; dominio in `internal/buste/profilo.go`:
  `ProfiloPerModulo`, `SalvaProfilo`). La POST è l'evento `save` di ShopLive: campi `shop_profile[<campo>]` con i nomi dello
  standalone (`shop_name`, `subtitle`, `legal_name`, `fiscal_id`, `tax_code`, `address`, `postal_code`, `city`, `province`,
  `phone`, `email`, `sales_email`, `opening_hours`, `instagram`, `facebook`, `website`, `warranty_terms`; id `shop_profile_<campo>`,
  form `#shop-form`). Riuscito: 302 alla pagina con «Impostazioni salvate. I documenti emessi restano invariati.»; rifiutato: pagina
  ridisegnata (200) con l'errore sotto il campo (`Campo obbligatorio.`, `Troppo lungo (massimo N caratteri).`, «codice fiscale non
  valido: 16 caratteri, o 11 cifre per una società») e i valori del changeset; un modulo senza `shop_profile[…]` è «Richiesta non
  riconosciuta: nessuna impostazione salvata.»; un guasto del database «Impostazioni non salvate: riprova.» (e una riga nel
  registro senza il testo del profilo). `SalvaProfilo` porta il changeset di Ecto com'è (`ShopProfile.changeset/2`): `cast` (campo che
  non arriva = non cambia; vuoto o di soli spazi = NULL; è un cambio solo se diverso dal salvato), `trim_strings` solo sui cambi,
  `validate_required` di nome e garanzia, `validate_length` in grafemi solo sui cambi (255 per nome, ragione sociale, indirizzo,
  email, sottotitolo, social e sito; 20 CAP e provincia; 120 città; 80 telefono; 40 identificativo fiscale; 500 orari; la garanzia
  senza limite), codice fiscale senza spazi e in maiuscole (`String.upcase`: ß → SS). Crea la riga `default` la prima volta, poi la
  riscrive solo nei campi cambiati (senza cambi niente UPDATE e `aggiornato_il` resta); la riga d'audit `shop_profile.updated` (risorsa
  `shop_profile`) c'è a ogni salvataggio, anche alla creazione, nella stessa transazione. Le righe della garanzia arrivano con «\r\n»
  e si salvano con «\n» (`aCapoUnix`, come le altre caselle di LiveView). **Chi legge il profilo** lo legge dalla tabella
  `profilo_negozio` e vede subito il salvato: `LeggiProfiloNegozio` (`/m/`, `/privacy`), `nomeNegozio` (intestazione della home, della
  nuova busta, delle scelte), `leggiProfiloAvviso` (`{negozio}`, `{citta}`, `{orari}`, `{social}` dei messaggi), ricevuta, scheda PDF e
  report. Il manifest e il titolo sotto l'icona (`apple-mobile-web-app-title`) leggono il nome dal profilo dalla slice 170
  (ADM-07). La pagina ha il profilo, dalla slice 102 la stima dei tempi e dalla 169 l'operatività: logo, colori della barra e
  accessi (ADM-05…07 e gli accessi all'installazione) sono di altre slice. `/settings` va alla prima scheda, che ora è «Negozio». Banco: HTTP
  `negozio` e `negozio-dipendente`; browser `profilo-negozio`, che cambia il profilo e **alla fine lo rimette com'era** (i 17 valori
  riscritti dal modulo e riletti), perché gli altri scenari lo leggono; sul database vuoto guarda solo la pagina.
- **Consegne all'artigiano (slice 077, ART-05…08, 10, 11):** sulla faccia interna `GET /handovers` (pulisce le
  consegne vuote dei giorni prima, poi la lista), `POST /handovers` («Apri sessione»), `GET /handovers/{id}` e
  `POST /handovers/{id}/aggiungi` (`rottaConGuscio`: la lista e la pagina si ridisegnano dopo un rifiuto, con la scelta
  o il codice scritto), `POST /handovers/{id}/buste/{busta}/togli` e `POST /handovers/{id}/conferma` (`f.rotta`, sempre
  un redirect), tutte `personale` (`internal/web/consegne.go`, dominio in `internal/buste/consegne.go`). «Oggi» è il
  giorno del negozio dalla sua mezzanotte (`clock.Data.Inizio`). Il numero scritto è quello dell'etichetta (D-64,
  `LeggiRicercaEtichetta` e `RicercaEtichetta.Trova`, il numero interno solo per le buste senza etichetta), poi il QR
  (`righeConCodice`, fra più buste la più recente). Fra più buste con il numero scritto contano solo quelle che si
  possono dare all'artigiano; con più e senza anno, quella dell'anno in corso; se ne restano più d'una, il rifiuto
  solo del Go «Più buste corrispondono a «X»: …» (`ErrPiuBuste`; Dubbio 1 della ricevuta 077). Le stampe della consegna (078), lo scanner (079) e i link a
  storico e solleciti (082, 083, compaiono quando le loro rotte ci sono) arrivano dopo. Banco: HTTP `consegne`,
  browser `sessioni-consegna` (gira dopo `pannello-qr`: la busta confermata resta fuori bottega).
- **Consegne rimaste aperte dai giorni scorsi (slice 195, D-188, solo Go):** nello standalone una consegna in raccolta
  (aperta, nessuna busta uscita) si vede solo il giorno in cui è aperta e dal giorno dopo blocca le sue buste («Busta già
  in raccolta in altra consegna»). `GET /handovers` ha il riquadro `#handovers-open-past` dopo «Sessioni aperte oggi»
  (`ConsegneRimasteAperte`: di prima di oggi, senza buste uscite anche nel cestino, con almeno una busta fuori dal
  cestino) con «Riprendi» (`POST /handovers/{id}/riprendi`, `RiprendiConsegna`: `creato_il` ad adesso, poi la pagina
  della consegna) e «Svuota» (`POST /handovers/{id}/svuota`, `SvuotaConsegna`: solo per una consegna di prima di oggi,
  così una lista vecchia non svuota quella appena ripresa da un collega; scollega le buste fuori dal cestino come ✕; la
  consegna vuota la cancella `PulisciConsegneVuote` alla GET dopo; nessuna busta liberata è un errore, non «0 buste»).
  `f.rotta`, `personale`, nessuna riga d'audit.
  Nessun confronto sul banco: lo provano i test di `internal/buste` e `internal/web`.
- **Scanner continuo della consegna (slice 079, ART-09):** «📷 Scansiona» (`#handover-scan-button`, solo a sessione
  aperta) usa il lettore QR di `app.js` della home e di «Nuova riparazione» nel **modo continuo** (`data-scansione`):
  nessuna seconda finestra, nessun secondo caricamento di jsQR. Ogni codice letto va a `POST /handovers/{id}/scansione`
  (`f.rotta`, `personale`, `internal/web/consegne_scansione.go`), che risponde in JSON `{ok, message, count, info}` (la
  reply di `add_scanned`, più `info` per il tipo del messaggio): prima il QR e poi il numero (`buste.LetturaScansione`),
  `ok` solo per una busta appena aggiunta (il suono), nessun messaggio nella sessione e nessuna riga d'audit. Le
  regole del modo continuo (stesso codice non ripetuto finché inquadrato, un codice alla volta, rete che non risponde)
  sono quelle di `qr_scanner.js` della 186 dello standalone. Alla chiusura, dopo almeno una scansione, `app.js`
  aspetta la scansione ancora senza risposta (al più 5 s), rilegge la pagina di `data-ricarica` e la mette al posto
  di questa (`mostraPagina`) con sopra solo l'ultimo errore (o quello che la pagina aveva già) e i campi di testo
  com'erano: in LiveView la pagina sotto la finestra si ridisegna da sé, e il flash verde si chiude al tocco su
  «Chiudi» (`FlashAutoClose`), il rosso resta. Login o 403 durante le scansioni: una navigazione alla pagina della
  sessione. Una risposta tardiva suona comunque (`qr-outcome` dello standalone). Lo stesso modo lo usa lo scanner del lotto (ORE-07, sotto, slice 090). Banco: la prova `scanner` di `lettore-qr` con la fotocamera finta `consegna.y4m`.
- **Rientro dall'artigiano dalla scheda (slice 080, ART-13, RIP-S-16):** `buste.RientraDallArtigiano`
  (`internal/buste/rientro.go`, = `return_from_artisan/4`) fa l'atto intero in una transazione: esito (`fatto`,
  `da_rifare`, ""; un'altra parola è «Esito lavoro non valido.» prima di ogni scrittura), timbro con la condizione di
  fuori bottega nel `WHERE` (fuori dal cestino; due rientri insieme: uno timbra, l'altro «La riparazione non risulta
  fuori bottega.»), nota senza spazi ai bordi (vuota: cancellata), esito controllato sul grafo («Da «X» non si passa a
  «Y»: scegli un altro esito lavoro.», `*EsitoNonConsentito`, tutto torna indietro; lo stesso stato scrive solo la data
  di pronta vuota), chiusura della consegna con l'ultima busta fuori (`chiudiConsegnaSeCompleta`, la stessa del
  rientro automatico dal QR della 054), una riga `repair.returned_from_artisan` (`handover_id`, `handover_closed`,
  `outcome`, `status`, `artisan_notes` vero/falso, mai la nota) e nessuna `repair.status_changed`. **L'email di pronta
  parte nella stessa transazione** (`avvisaPronta`, sezione 070b) solo se la busta non era già «pronta» prima del
  rientro; lo standalone la accoda dopo il commit. Una busta nel cestino non tiene aperta la consegna, né nel rientro
  manuale né in quello automatico (come `Repo.prepare_query/3` dello standalone; prima della 080 il QR la contava).
  Scheda: `#repair-handed-over` dopo i dati (`internal/web/rientro.go`, `scheda.html`), il modulo in un `<details>`,
  l'avviso `return_warning/1` da `buste.EsitiApplicabili`, «🖨 Ristampa» e «📤 Condividi» (`data-share-pdf`)
  dell'etichetta; dopo il rientro `#repair-artisan-notes`. `POST /repairs/{id}/rientro` (`personale`,
  `return[stato_lavoro]`, `return[note_artigiano]` con `aCapoUnix`): un rifiuto o un errore ridisegnano la scheda con
  il messaggio e il modulo aperto con l'esito e la nota mandati (`rientroRifiutato`). Nessun popup Telegram dopo il
  rientro, come lo standalone. Banco: HTTP `rientro-scheda` (la 4/26 fuori e la 1/26 in bottega, solo lettura: nello
  standalone il rientro è un evento LiveView), browser `sessioni-rientro` (dati propri: una busta nuova per vista, del
  2025, una consegna di «Incastonatore Sintetico», rientro con «Fatto», la consegna chiusa; alla fine la busta senza
  artigiano, così il conto delle buste dell'artigiano che `anagrafica-artigiani` guarda sul telefono non cambia).
- **Lotti d'avviso alle oreficerie (slice 088, ORE-04, ORE-05, D-94):** sulla faccia interna `GET /ready-lots` (pulisce
  i lotti aperti vuoti dei giorni prima, poi la lista) e `POST /ready-lots` («Apri lotto», campo `lot[oreficeria_id]`),
  tutte e due `rottaConGuscio` e `personale` (`internal/web/lotti.go`, dominio in `internal/buste/lotti.go`). «Oggi» è il
  giorno del negozio dalla sua mezzanotte (`inizioDiOggi`, come le consegne); aperto = né inviato né chiuso. La pulizia
  risparmia ogni lotto con una busta, anche nel cestino (`NOT EXISTS`, non `NOT IN`); il conto delle buste nella lista
  esclude il cestino. Apertura: id ≤ 1 «…oreficeria principale.», id che non c'è «Oreficeria non trovata.», poi il lotto
  aperto di oggi più recente o uno nuovo (gettone di 24 byte casuali, base64 url-safe senza «=», 32 caratteri; riga
  `ready_lot.opened` con `oreficeria_id`) **nella stessa transazione di scrittura** (D-94: due aperture insieme danno un
  lotto solo). Riuscita: redirect a `/ready-lots/{id}` (la pagina del lotto, dalla 089); rifiuto: la lista
  ridisegnata (il valore rifiutato non è mai nel menu); guasto: la pagina d'errore con la riga nel registro. Il link «Storico dei lotti
  inviati» compare con la sua rotta (093). Banco: HTTP `lotti` e `lotti-dipendente`, browser `lotti-apertura` (oreficeria
  propria per vista, lotto lasciato aperto e vuoto; dalla 089 l'apertura arriva alla pagina vera del lotto).
- **Pagina del lotto (slice 089, ORE-06, ORE-08, ORE-09):** sulla faccia interna `GET /ready-lots/{id}`,
  `POST /ready-lots/{id}/aggiungi` («Numero busta», `bag[numero_busta]`), `POST /ready-lots/{id}/qr` (il campo `qr`),
  `POST /ready-lots/{id}/buste/{busta}/aggiungi` («Aggiungi» di una candidata), tutte `rottaConGuscio` (un rifiuto
  ridisegna la pagina con il numero scritto), e `POST /ready-lots/{id}/buste/{busta}/togli` («Rimuovi», `f.rotta`, sempre
  un redirect); tutte `personale` (`internal/web/lotto.go`, dominio in `internal/buste/lotto_buste.go`). Un lotto che non
  c'è torna alla lista con «Lotto non trovato.». L'aggiunta legge il QR (codice normalizzato, la più recente), poi il
  numero (D-64, come la consegna: fra più buste contano quelle che possono entrare nel lotto, poi l'anno in corso, poi
  il rifiuto solo del Go «Più buste corrispondono a «X»: …»), poi l'id; **una sola scrittura decide**: l'UPDATE
  condizionato chiede insieme busta da avvisare (`condizioneDaAvvisare`, la stessa dell'avviso singolo), in nessun
  lotto, di questa oreficeria, non compro oro, fuori dal cestino e lotto ancora aperto; i rifiuti si chiedono solo
  dopo, nell'ordine dello standalone («già avvisata» prima dei due del lotto). Riga `ready_lot.bag_added` /
  `ready_lot.bag_removed` (`repair_id`) nella stessa transazione. «Busta già in questo lotto.» è un esito, non un
  errore. Un lotto inviato o chiuso è in sola lettura (niente aggiunte, «Rimuovi», candidate) con «Questo lotto è
  partito il …» e il link pubblico `indirizzo_pubblico + /lotto/<gettone>` (la pagina pubblica è della 092), o «Link
  storico non riattivato durante l'importazione.». Dalla scheda, «Apri il lotto» nel riquadro dell'avviso di una busta
  in un lotto aperto. Lo scanner continuo è sotto (090), «📤 Chiudi e invia» sotto (091). Banco: HTTP `lotto-pagina`
  (lotto che non c'è, id non valido, il lotto inviato e chiuso della catena degli stati), browser `lotti-buste`.
- **Scanner continuo del lotto (slice 090, ORE-07):** «📷 Scansiona» (`#ready-lot-scan-button`, solo a lotto aperto, fra il
  campo del codice e «Aggiungi dal QR») usa lo stesso lettore di `app.js` della consegna nel modo continuo
  (`data-scansione="/ready-lots/{id}/scansione"`, `data-ricarica="/ready-lots/{id}"`, `data-count-label="nel lotto"`): nessun
  JavaScript nuovo. Ogni codice letto va a `POST /ready-lots/{id}/scansione` (`f.rotta`, `personale`,
  `internal/web/lotto_scansione.go`), l'evento `scan_continuous` di ReadyLotLive, che risponde in JSON `{ok, message, count,
  info}` come la consegna (`rispondiEsito`). L'aggiunta è quella del campo (`AggiungiAlLotto`, con il rifiuto «già avvisata»
  che vince, la D-95 e la riga `ready_lot.bag_added` con l'utente): prima il QR e poi il numero (solo «Riparazione non
  trovata.» passa alla seconda lettura). `ok` solo per una busta appena aggiunta («✓ Aggiunta busta #0045/26», `info`
  vero, D-64); «↻ Busta già in questo lotto» ha `ok` e **`info` falsi** (nello standalone il flash di `scan_continuous` è
  sempre rosso, a differenza del campo: alla chiusura la pagina lo mostra come ultimo errore); un codice di nessuna busta
  «Riparazione non trovata. («X»)»; gli altri rifiuti il testo del campo senza il codice; `count` le buste del lotto
  rilette (anche dopo un rifiuto; 0 per il lotto che non c'è, «Lotto non disponibile.»). Un id non valido è 404. La lista e il conto sotto la
  finestra si rileggono solo alla chiusura (D-98, gemella della D-90); la gemella della D-91 non serve (nel lotto dello
  standalone `add` e `add_scanned` non mandano `qr-outcome`: il campo non suona in nessuna delle due app). Banco: la
  prova `scansione` di `lettore-qr` con `lotto.y4m`, che ha la sua oreficeria e la sua busta («Zz Banco 090», QR
  `SINT-LOTTO-090`, `CODICE_LOTTO` in `banco.mjs`).
- **«📤 Chiudi e invia» del lotto (slice 091, ORE-10):** il riquadro `#ready-lot-send` (solo a lotto aperto con almeno
  una busta fuori dal cestino, dopo «Buste nel lotto») ha un modulo `POST /ready-lots/{id}/invia` (`rottaConGuscio`,
  `personale`, `internal/web/lotto_invio.go`, dominio in `internal/buste/lotto_invio.go`) con la domanda dello
  standalone in `data-confirm` e, senza un numero WhatsApp dell'oreficeria, `#ready-lot-send-no-number`.
  `buste.InviaLotto` = `send_lot/2`, **tutto in una transazione di scrittura**: prima l'UPDATE condizionato che segna il
  lotto inviato (aperto, con una busta visibile, nessuna busta di un'altra oreficeria o di nessuna, **cestino
  compreso**; riaccende `accesso_pubblico_spento_il`), poi il testo `wa_oreficeria_lotto` (`{oref_nome}`, `{n_buste}`,
  `{link}` = `indirizzo_pubblico + /lotto/<gettone>`, `{negozio}`), poi ogni busta fuori dal cestino, dalla più
  recente, con la porta dell'avviso singolo (`avvisaRitiroIn`, la parte in transazione di `avvisaRitiro`): testo
  «Avviso oreficeria» con il link **del lotto** (nessun link della busta, niente `repair.public_link_issued`), riga
  WhatsApp all'oreficeria con il suo numero o `contatto-scelto`, evento «notified», `ready_notice.sent`; infine
  `ready_lot.sent` (`{"bags": N}`). Il lotto si segna prima delle buste (l'avviso singolo rifiuta una busta di un
  lotto aperto); un rifiuto o un errore, anche a metà (gancio di prova `dopoAvvisoNelLotto`), annulla tutto. Rifiuti
  (i testi di `refusal_message/1` e `member_refusal_message/1`): «Lotto vuoto: aggiungi almeno una busta.», «Lotto
  già inviato.» (anche chiuso), «Busta #0045/26: non è più di questa oreficeria / non è più pronta / è già stata avvisata.
  Niente è partito.» (il numero visibile della busta, D-99; lo standalone scrive l'id), «Il testo «…» non è valido: …. Niente è partito.»
  (`ErrModelloLotto`, prima il testo del lotto), e senza `indirizzo_pubblico` un testo con `{link}` «Lotto non
  inviato: manca … Niente è partito.» (D-46 estesa; senza `{link}` il lotto parte e il link è il solo percorso). Un
  lotto che non c'è torna alla lista con «Lotto non trovato.». Riuscito: la pagina (200, non un redirect, come la
  LiveView con `@sent`) con «Lotto inviato: apri WhatsApp per mandarlo all'oreficeria.» e `#ready-lot-sent` (il testo
  in `#ready-lot-sent-message`, «Apri WhatsApp» `#ready-lot-sent-whatsapp` solo con un numero, «👥 Scegli contatto»
  `#ready-lot-sent-choose` sempre verso `wa.me/?text=`, `#ready-lot-sent-no-number`, il link). **D-74:** i due link
  hanno `target="_blank"` e `data-wa-lista`: con JavaScript il tocco apre WhatsApp e porta la pagina alla lista
  ricordata (`gestrip:list-return`), come `wa_home.js` dello standalone; le scritture sono già fatte quando i link si
  vedono, quindi niente coda in uscita al tocco. Riaperta, la pagina dice «Questo lotto è partito il …». Guasto: la
  pagina d'errore con «lotto non inviato». Banco: browser `lotti-invio` (dati propri «Zz Banco 091 <vista>», i due
  testi senza `{link}` per tutta la durata, rimessi predefiniti alla fine) e i due campi dell'invio nel passo del
  lotto inviato di `lotto-pagina`.
- **Pagina pubblica del lotto (slice 092, ORE-14, ORE-15, ORE-16):** sulla faccia pubblica `GET /lotto/{token}` e
  `GET /lotto/{token}/buste/{busta}/foto/{foto}` (`rottaPubblica`, `internal/web/lotto_pubblico.go`,
  `pagine/lotto_pubblico.html`, `app.css` `.lotto-pubblico*`; dominio in `internal/buste/lotto_pubblico.go`). Il lotto
  si cerca per **uguaglianza esatta** del gettone, solo inviato e con `accesso_pubblico_spento_il IS NULL`
  (`get_public_lot/1`; domanda G, 17/11/2026): nessun controllo di lunghezza o alfabeto oltre «non vuoto», così i
  gettoni di 32 caratteri del Flask importati funzionano e i `disabled-import-…` (accesso spento) danno 404. Ogni
  rifiuto della pagina è il 404 «Lotto non disponibile» di `RifiutoPubblico` (famiglia `lotto` del limite: 30 falliti
  in un minuto da un indirizzo, 15 minuti di blocco); la pagina ha `no-store` e `no-referrer`, niente audit (dalla slice
  198 X-Robots-Tag «noindex, nofollow», solo Go, e il codice vale solo come impronta e per 90 giorni: «Link pubblici
  spegnibili» in fondo). Mostra il nome del negozio, «Buongiorno <oreficeria>», «N riparazioni pronte al ritiro · lotto del
  <giorno del negozio>», «Totale lotto» con la somma dei soli importi esatti (se almeno una busta ne ha uno, anche
  zero) e «(1 senza importo)» / «(N senza importo esatto)», lo stato («✓ Lotto completato…», «N ancora da ritirare
  su M», «Il lotto non è ancora completato.», «Nessuna busta in questo lotto.»), le buste ancora dell'oreficeria del
  lotto e fuori dal cestino dalla più recente (numero D-64, «pronta <data>», prima foto per l'oreficeria come
  miniatura `?size=thumb`, descrizione oltre 100 grafemi tagliata, «✓ Pronta» / «✓ Ritirata <data>», prezzo finale
  con `Money.label` o preventivo com'è scritto) e il piè col profilo del negozio (087: nome, indirizzo CAP città,
  telefono `tel:`). **Leggere la pagina chiude il lotto completo** (ORE-15): `chiudiLottoCompleto` della slice 212 in
  una transazione di scrittura, una volta sola, con le buste nel cestino che contano; il riquadro segue `chiuso_il`
  riletto. È una scrittura su una GET (anche HEAD), come lo standalone; solo del Go, senza effetti visibili, una
  lettura prima dice se il lotto si chiuderebbe, e solo allora si prende la connessione di scrittura. Le foto: la busta dev'essere del lotto, ancora
  della sua oreficeria e fuori dal cestino (`member/2`), la foto visibile alla colonna dell'oreficeria (mai quella del
  cliente); `?size=thumb` esatto dà la miniatura; ogni rifiuto il 404 «Foto non disponibile» (non contato dal limite);
  la riga `repair.public_photo_viewed` (`audience` «orefice») solo quando la busta è del lotto. Banco: HTTP
  `lotto-pubblico` (`in_fondo`, gettone `lottoBanco` del passo `token`).
- **Storico dei lotti e reinvio (slice 093, ORE-11, ORE-12, ORE-13):** sulla faccia interna `GET /ready-lots/history`,
  `GET /ready-lots/history/{id}`, `POST /ready-lots/history/{id}/prepara` e `POST /ready-lots/history/{id}/reinvia`, tutte
  `rottaConGuscio` e `personale` (`internal/web/lotti_storico.go`, `pagine/lotti_storico.html`; dominio in
  `internal/buste/lotti_storico.go`). La lista (`StoricoLotti` = `list_sent_lots/0`): gli ultimi 100 lotti inviati, chiusi
  compresi, **per id decrescente** (non per data di invio), con «lotto #N · N buste · inviato …» (buste fuori dal
  cestino, «buste» anche per una), «Completato il …» o «N da ritirare» (fuori dal cestino, non consegnate), «Apri»;
  «Nessun lotto inviato.»; nessuna eliminazione. Il link «Storico dei lotti inviati» di `/ready-lots` segue `haRotta`.
  Il dettaglio (`LottoDelloStorico` = `fetch_sent_lot/1`): «Lotto #N · inviato … · completato …», il link pubblico
  (`indirizzo_pubblico + /lotto/<gettone>`, lo stesso dell'invio e della pagina del lotto; senza indirizzo il solo
  percorso) o «Link storico non riattivato durante l'importazione.», le buste (`BusteDelLotto`, che dalla 093 legge anche
  `Ritirata`) con il numero D-64, la descrizione oltre 60 grafemi tagliata, «Ritirata», «Apri busta». Un lotto aperto,
  che non c'è o un id non valido: redirect allo storico con «Lotto non trovato nello storico.». Il reinvio (riquadro
  `#ready-lot-resend` solo con `Reinviabile`: inviato, non chiuso, link acceso): «Prepara di nuovo il messaggio»
  (`PreparaReinvio` = `resend_message/1`, **non scrive**) rifiuta con «Lotto non disponibile.», «Tutte le buste del lotto
  sono state ritirate.» (nessuna busta fuori dal cestino da consegnare, comprese quelle passate a un'altra oreficeria),
  «Nessuna busta del lotto è ancora di questa oreficeria: niente da reinviare.», «Il testo «…» non è valido: … Niente è
  partito.» e senza `indirizzo_pubblico` con `{link}` «Messaggio non inviato: manca …» (D-46 estesa, la frase del
  popup); riuscito ridisegna il dettaglio (200) con «Messaggio pronto: …», il testo `wa_oreficeria_lotto` (buste di
  `public_members/1`), «↗ Apri WhatsApp» (solo con un numero) e «👥 Scegli contatto», moduli `data-avviso-invio` con
  `reinvio` (la chiave) e `via`. Il testo preparato sta nel **deposito in memoria** `depositoReinvii` (il
  `resend_pending` del socket): chiave casuale legata a utente, accesso (nonce) e lotto, 30 minuti, al più 500. Il tocco
  (`reinviaLotto`): la prima volta `RegistraReinvio` = `record_resend/4` in una transazione che rilegge il lotto (gli
  stessi rifiuti), la riga WhatsApp «accepted» all'oreficeria **senza busta** (`busta_id` NULL, `registraConsegna` con
  `repair_id: null` in `outgoing.handed_off`) col testo preparato e il numero, o `contatto-scelto` da «Scegli contatto» o
  senza numero, e `ready_lot.resent` (`{"bags","message_id"}`); non tocca lotto, gettone, data di invio né avvisi. Poi
  wa.me: con JavaScript il JSON `{"url"}` (D-74, la pagina va alla lista), senza il redirect. Un secondo tocco sulla
  stessa chiave (anche insieme: decide il deposito) riapre WhatsApp e non registra; un rifiuto al tocco consuma la
  chiave e ridisegna il dettaglio; una chiave che il deposito non ha (inventata, di un'altra sessione, persa con un
  riavvio, scaduta) ridisegna il dettaglio con «Prepara di nuovo il messaggio: niente è stato registrato.» (D-101,
  ricevuta 093). Banco: HTTP `lotti-storico` (lotto 1 della catena, prima di `lotto-pubblico`), browser
  `lotti-reinvio` (i lotti della 091).
- **Promemoria e job (slice 098, JOB-05, JOB-06):** sulla faccia interna `GET /settings/promemoria` e `POST
  /settings/promemoria` (evento `save`, `rottaConGuscio`: un rifiuto ridisegna) e `POST /settings/promemoria/esegui` (evento
  `run`, `f.rotta`, sempre redirect alla pagina), tutte `soloTitolare` (`internal/web/promemoria.go`,
  `pagine/promemoria.html`; dominio in `internal/jobs/pagina.go`). Scheda «Promemoria». Dettagli nella sezione «Pagina
  Promemoria e job».
- **Backup (slice 124, D-115):** sulla faccia interna `POST /settings/backup/esegui` («Esegui adesso», `f.rotta`,
  `soloTitolare`, sempre redirect a `/settings/backup`; `internal/web/backup.go`). **Slice 126:** `GET /settings/backup`
  (`f.rottaConGuscio`, `soloTitolare`, scheda «Backup» in `schedeSoloGo`) e il banner rosso del titolare nel guscio.
  Dettagli in «Backup: lavoro notturno, lucchetto e pulizia» e «Backup: banner e pagina Impostazioni → Backup».
- Sulla faccia pubblica una rotta rifiuta **solo** con `RifiutoPubblico(w, r, testo, robots)`
  (`internal/web/limiti.go`), con il testo della sua famiglia: così il 404 di un indirizzo
  bloccato è identico a quello normale (D-05). Le famiglie che contano i 404 sono in
  `famigliaDi`, copiate da `PublicAttempts.family/1`; le foto non contano.

## Segreto Flask (slice 064)

- **Dove:** `secrets/segreto_flask` nella cartella del database (PIANO §1.9): con `-db
  /var/lib/gestrip/gestrip.db` è `/var/lib/gestrip/secrets/segreto_flask`. Lo legge `gestrip serve`
  all'avvio, prima di aprire il database (`firmeflask.Leggi`, `percorsoSegretoFlask` in
  `cmd/gestrip/main.go`).
- **Regole:** quelle di `segreti.LeggiFile` (file regolare, non un link, 0600 o 0400, al più 4096 byte,
  UTF-8), poi senza gli spazi ai bordi come `String.trim/1` di `config/runtime.exs` dello standalone,
  e almeno 16 byte. **File assente** = nessun segreto: ogni firma della vecchia app (`/stato?t=`,
  `/foto`, `/thumb`) è rifiutata, i codici brevi `?pw=` funzionano lo stesso (come lo standalone senza
  `LEGACY_WARRANTY_SECRET_FILE`). **File presente ma sbagliato** = l'avvio si ferma con «segreto Flask:
  …», un errore che non riporta il contenuto.
- **Nel codice:** `internal/firmeflask` (riusabile da `/artigiano`, `/g/` e foto delle vendite nelle
  tappe dopo: `firma`/`verifica` con le parti della famiglia). Il segreto sta in `firmeflask.Segreto`,
  che non si stampa: `String`, `Format` (ogni verbo), `LogValue` e `MarshalText` danno «[segreto
  Flask]», e i byte stanno dentro una funzione, così anche un `fmt.Printf("%+v")` di una struttura che
  lo contiene non li mostra. Mai nei log, mai nell'audit. Le buste lo ricevono con `ConSegretoFlask`.
- **Firme:** HMAC-SHA256 esadecimale minuscolo troncato a 32 (16 per l'artigiano), messaggio = parti
  unite da «:» più la scadenza riscritta senza zeri davanti; scadenza solo cifre ASCII, valida se
  `exp ≥ adesso` (un numero oltre int64 è sempre dopo); confronto a tempo costante. Vettori sintetici
  dello standalone in `internal/firmeflask/firmeflask_test.go`.
- **Installer e cutover (T5, da fare):** l'installer crea `secrets/` (0700) e il cutover copia il file
  del segreto dello standalone (quello di `LEGACY_WARRANTY_SECRET_FILE`) in `secrets/segreto_flask`,
  0600, proprietario l'utente del servizio; poi controlla che `gestrip serve` parta. Il file va nel
  backup cifrato (PIANO §2.4). Prima del cutover va controllato che il segreto vero abbia almeno 16
  byte (lo standalone ne vuole solo uno): altrimenti serve parte solo senza il file.

## Segreto dello standalone e link dell'artigiano (slice 084, D-87)

- **Dove:** `secrets/segreto_standalone` accanto al database (`/var/lib/gestrip/secrets/segreto_standalone`
  sull'apparecchio): il `secret_key_base` dello standalone, letto da `gestrip serve` all'avvio
  (`firmephoenix.Leggi`, `percorsoSegretoStandalone`). Regole di `segreti.LeggiFile`, poi senza gli spazi ai
  bordi e almeno 64 byte (come `SECRET_KEY_BASE_FILE` di `runtime.exs`). **Assente** = ogni Phoenix.Token è
  rifiutato (i link `/artigiano/<id>?t=` già mandati dallo standalone danno il 404); **presente ma sbagliato** =
  l'avvio si ferma con «segreto dello standalone: …», senza il contenuto; assente, all'avvio un avviso «segreto dello
  standalone assente (<percorso>): i link Phoenix degli artigiani saranno rifiutati». Serve **solo** ai link degli
  artigiani (D-87): per conferma e disiscrizione email la D-02 resta.
- **Nel codice:** `internal/firmephoenix` (Plug.Crypto 2.2.0: PBKDF2-SHA256 1000 giri 32 byte, `SFMyNTY.<payload>.<firma>`,
  `{dato, firmato_ms, max_age}` in External Term Format letto in modo rigoroso; rifiutato se firmato dopo adesso o
  oltre i 90 giorni); `firmephoenix.Segreto` non si stampa, come `firmeflask.Segreto`. I vettori dei test sono veri,
  generati con Plug.Crypto dell'immagine dello standalone (ricevuta della 084).
- **Gettoni del Go:** `buste.GettoneArtigiano` firma «g1.<firmato_ms>.<HMAC>» con `db.SottoChiave(chiave,
  "artigiano")` e un prefisso di dominio; 90 giorni, uno nuovo a ogni lettura della scheda. Dalla slice 198 (D-190)
  si revoca con un contatore sulla busta («g2.<versione>.…» dalla versione 1) e i link Phoenix valgono solo alla
  versione 0: «Link pubblici spegnibili» in fondo.
- **Cutover (T5, da fare):** copiare il `secret_key_base` dello standalone (quello di `SECRET_KEY_BASE_FILE`) in
  `secrets/segreto_standalone`, 0600, proprietario l'utente del servizio; nel backup cifrato come il segreto
  Flask. Dopo 90 giorni dal passaggio nessun link dello standalone è più valido e il file si può togliere.
  Al cutover si apre con il Go un link `/artigiano/<id>?t=` vero già mandato dallo standalone.
- **404 pubblici senza tipo:** `RifiutoPubblico` toglie il `Content-Type` e fa `Flush` prima del corpo (dalla 084,
  come `rispostaSenzaTipo` della 078): se intestazioni e corpo partono insieme il Caddy davanti mette `text/plain`.

## Moduli

- Una rotta che riceve un modulo è `POST` e passa da `csrf.Modulo` (`internal/web/modulo.go`),
  con il `*web.CSRF` della sua faccia; la pagina mette `csrf.Token(w, r)` nel campo nascosto
  `_csrf_token` e nel meta `csrf-token`, **prima** di scrivere la risposta.
- Ordine con le intestazioni delle pagine: `csrf.Modulo(web.Pagina(h))`: il 403 dello
  standalone non le ha.
- Il modulo ha sempre un `action` esplicito; i campi si leggono da `r.PostForm` (la query non
  conta).
- Solo `application/x-www-form-urlencoded`, tranne i moduli con dei file (slice 038): la rotta si
  registra con `f.rottaConFile(mux, "POST /…", permesso, limite, h)`, che usa
  `csrf.ModuloConFile`. Il modulo `multipart/form-data` mette `_csrf_token` (e `mostra`) **prima**
  dei campi file; il server legge solo i campi di testa, controlla il token (il campo se c'è,
  altrimenti `x-csrf-token`, come Plug) e solo dopo il gestore riceve i file con
  `fileDelModulo(r)`. Un `_csrf_token` dopo un file non conta. Prima del token il corpo si legge al
  più fino a `LimiteModulo` (intestazioni delle parti comprese); dopo, fino a `limite`, e il
  `Content-Length` dichiarato non decide niente: decide il gestore leggendo. Dopo token e sessione
  il gestore sposta la scadenza di lettura a ogni pezzo di 64 000 byte (chunk_timeout di LiveView),
  perché il `ReadTimeout` del server vale per tutto il corpo; letto il corpo fino in fondo la
  scadenza si toglie (`togliScadenzaLettura`, slice 118b, nota 10), perché la lettura di fondo del
  server non cancelli la richiesta durante la normalizzazione delle foto. Se la lettura si ferma al
  limite per una violazione (`arrivo.interrotto`) la scadenza resta: un client fermo ha la risposta
  dopo il tempo del pezzo (`TestCaricamentoOltreIlLimiteClienteFermo`). I file in arrivo vanno nella cartella
  dei caricamenti (`Dipendenze.Caricamenti`, accanto al database, mai `/tmp`, 0700 controllata
  all'avvio), in una cartella della richiesta 0700, a 0600, e si tolgono sempre. Nessun gestore usa
  `ParseMultipartForm`, `FormValue`, `FormFile` o `MultipartReader`
  (`TestNessunaLetturaDelModuloFuoriDalCSRF`). Il nome del file dal browser passa da
  `buste.PulisciNomeFile` (`clean_name/1`).
- Un POST il cui corpo **non è un modulo** (la coda delle foto, `POST /repairs/{id}/photos`, slice
  039: il corpo è la foto) si registra con `f.rotta` come gli altri: `csrf.Modulo` non legge un
  corpo che non è `application/x-www-form-urlencoded` e prende il token da `x-csrf-token`. Il
  gestore legge `r.Body` solo dopo token, sessione e permesso, e dopo i suoi controlli che non
  leggono (busta, tipo, lunghezza dichiarata), con `lettoreLimitato` (limite contato leggendo) e
  `allungaLettura` per la scadenza per pezzo; il file va nei caricamenti come sopra. Finito il corpo
  la scadenza si toglie (`togliScadenzaLettura`, slice 118b, nota 10): se la lettura che arriva alla
  fine chiudeva anche un MiB, la scadenza tornava dopo che il server l'aveva tolta per la sua lettura
  di fondo, e l'attesa del figlio o la normalizzazione oltre il tempo del pezzo cancellavano la
  richiesta (`TestCodaFotoNormalizzazioneOltreIlPezzo`, `TestCaricamentoNormalizzazioneOltreIlPezzo`).

- **Righe delle caselle (slice 068, Dubbio 3 della 067):** senza JavaScript il browser manda una `<textarea>` con
  `\r\n`, LiveView manda allo standalone `\n`. Le caselle che nello standalone sono di LiveView si leggono con
  `aCapoUnix` (`internal/web/a_capo.go`, solo `\r\n` → `\n`): `reply[body]`, descrizione e note della modifica
  e di «Nuova riparazione» (`campiConRighe`), `notice[body]` e `template[text]`. **Non** `reason` e `testo` della
  pagina pubblica (`/r/`, `/stato/`): lì lo standalone ha un modulo vero (anche con `public_thread.js`, che
  manda `FormData`) e salva `\r\n` come il Go (Dubbio della 068). Sono tutte le `<textarea>` delle pagine
  (controllo della 069c): `TestCaselleDiPiuRigheNormalizzate` legge `pagine/*.html` e cade per una casella di
  più righe nuova che non sia fra le normalizzate o fra le due pubbliche.

## Coda in uscita (slice 068, CLI-51)

- **Dove:** `internal/uscita` (`Coda`, `Accoda`, `Giro`, `Lavoro`, l'interfaccia `Provider`), sulla tabella
  `messaggi_in_uscita` della 0008 (quella dello standalone, `outgoing_messages`). Stati `queued` → `accepted` o
  `failed` (nessun «consegnato»: il CHECK del database lo impedisce); WhatsApp non passa di qui (nasce `accepted`,
  `buste.registraConsegna`).
- **Accoda** = `Outgoing.enqueue/3`: solo `email` e `telegram` (WhatsApp `ErrSoloAMano`), solo un canale con un
  provider (`ErrNonConfigurato`), indirizzo `\A\S+\z` e al più 320 caratteri, parte fra shop, customer,
  oreficeria, artisan, testo senza spazi ai bordi e non vuoto (`ErrMessaggioNonValido`); la riga con zero
  tentativi e il prossimo tentativo adesso, e `outgoing.queued` (canale, parte, busta; mai testo né indirizzo)
  nella stessa transazione.
- **Giro** = `dispatch_once/1`: le righe `queued` col momento venuto **dei canali che hanno un provider**
  (`canale IN (…)`, review della 068), per id, al più 50. Le righe di un canale senza provider restano `queued`
  senza tentativi né scritture (dalla 071 ogni canale ha il suo provider in `serve`: restano ferme le righe di un
  canale spento, D-03); una riga uscita dalla
  coda nel frattempo non parte (`still_queued?`); l'esito si scrive solo su una riga ancora `queued`. Accettata:
  `accepted`, l'ora, il riferimento, nessun errore. Rifiutata: un tentativo, l'errore e l'attesa 10 s, 60 s,
  5 min, 30 min; al quinto `failed`. Un provider che manca al momento del tentativo (non succede in `serve`)
  dà `not_configured` e costa il tentativo, come lo standalone. Anche il riferimento del provider passa dalla
  pulizia dei segreti.
- **Errore senza dati:** si salva solo il motivo che il provider dichiara con `uscita.Rifiuto` (senza i suoi
  `Segreti()`, al più 500 caratteri); ogni altro errore è `provider_error`, un panico `raised` (lo standalone
  aggiunge il messaggio dell'eccezione: qui no). Nel registro del server solo canale, id e tipo.
- **Lavoro** = `Outgoing.Dispatcher`: un giro all'avvio (riprende le righe rimaste in coda prima del riavvio, con
  i tentativi già fatti) e poi ogni 30 s; un panico o un errore di un giro non lo ferma. `gestrip serve` lo
  avvia **solo con almeno un provider** (`opzioniServe.provider`; nil = `providerDiServe`): dalla 069 c'è sempre
  SMTP, quindi la coda gira, ma legge solo i canali accesi (sezione sotto): le righe `queued` importate dallo
  standalone restano com'erano finché il loro canale non è acceso (D-03). Le regole di Telegram (429, 400, 403,
  notifiche ai clienti spente) sono della 071 (sezione Telegram, sotto).
- **AccodaIn (slice 070b):** `Coda.AccodaIn(ctx, tx, …)` è `Accoda` nella transazione di chi chiama: stessi
  rifiuti (prima di scrivere: WhatsApp, messaggio non valido, canale senza provider o spento), poi la riga e
  `outgoing.queued` in `tx`, che si scrivono con il commit di chi chiama o mai. Il canale si chiede al provider
  (SMTP lo legge con il collegamento di **lettura**): dentro `tx` niente deve usare il collegamento di
  scrittura, che è uno solo (`SetMaxOpenConns(1)`) e la tiene già, altrimenti si blocca. `Accoda` resta con la
  sua transazione. L'interfaccia `buste.Posta` ha anche `AccodaIn`.
- **Formato e tastiera (slice 071, era il vincolo per la T4.7):** `uscita.Messaggio` porta `Formato` e `Tastiera`
  (le colonne `formato` e `tastiera` della 0008, `parse_mode` e `reply_markup` dello standalone, che l'import già
  copia); `Contenuto` porta `Formato` (`FormatoHTML` o "") e `Tastiera` (`*PulsanteURL`: un pulsante con un link,
  scritto come `{"inline_keyboard":[[{"text":…,"url":…}]]}`). Solo su una riga Telegram, e il solo formato è
  HTML, altrimenti `ErrMessaggioNonValido` (`Message.changeset/2`).
- **Provider nei test:** finti (`providerFinto` in `internal/uscita`, `providerServe` in `cmd/gestrip`) o SMTP contro un server finto (sezione sotto),
  mai la rete.
- **Migrazione 0018** (`0018_indice_invii_busta.sql`): l'indice `messaggi_in_uscita_busta` su `busta_id` (la
  lista degli invii della scheda e l'avviso di ritiro; Dubbio 5 della 067). Solo del Go: `IndiciSoloGo`.

## Email: provider SMTP e configurazione (slice 069, CLI-43, CLI-52 parte email, ADM-09, D-03, D-16)

- **Provider** (`internal/uscita/smtp.go`, `uscita.SMTP`) = `Outgoing.Providers.Smtp` e `Smtp.Tcp` dello
  standalone: una conversazione per riga della coda, solo libreria standard (`net`, `crypto/tls`). Saluto 220,
  `EHLO <dominio del mittente>` (o `localhost`), con `starttls` `STARTTLS` → 220 → TLS → di nuovo `EHLO`, con
  `tls` il TLS dal primo byte (465); `AUTH LOGIN` (utente e password in base64) **solo su una sessione cifrata e
  solo con utente e password**; una password su una sessione mai cifrata è `smtp:auth_requires_tls` senza
  mandare niente; `MAIL FROM`, `RCPT TO`, `DATA`, il messaggio, il 250 (la sua riga è il riferimento), `QUIT`
  senza leggere la risposta. Se il server rifiuta STARTTLS il tentativo finisce lì: mai in chiaro. TLS: le
  radici del sistema, il nome del server come SNI e come nome del certificato, almeno TLS 1.2; dopo STARTTLS
  il lettore riparte da zero (niente di quello che il server aveva mandato in chiaro). Tempi (review della 069):
  15 s per collegarsi e per ogni passo (TLS, ogni risposta, ogni scrittura), mai oltre la **scadenza
  complessiva di 2 minuti** della conversazione; una risposta con più di 512 righe di continuazione o una riga
  oltre i 64 KiB è `:protocol`; il contesto annullato (serve che si ferma) chiude subito la connessione.
- **Messaggio** = `payload/2`: `From` («nome <indirizzo>», solo l'indirizzo senza nome; un nome che non è
  `^[A-Za-z0-9 .'\-]+$` è sempre `=?utf-8?B?…?=`, D-83), `To`, `Subject` (vuoto senza oggetto), `Date` (RFC 2822 in
  UTC, dall'orologio), `MIME-Version`, `Content-Type: text/plain; charset=utf-8`,
  `Content-Transfer-Encoding: base64`; **nessun `Message-ID`** (lo standalone non lo mette); il testo in base64
  a righe di 76 (nessun punto da raddoppiare). `encode_word/1`: un testo di soli caratteri 32-126 resta com'è,
  ogni altro diventa `=?utf-8?B?…?=` (un a capo non può aprire un'intestazione): vale per l'oggetto. **D-83
  (slice 069c, differenza voluta):** il nome del mittente non semplice si codifica sempre
  (`parolaSempreCodificata`), anche tutto ASCII; lo standalone lo passa com'è e «Rossi, Mario» diventerebbe due
  indirizzi.
- **Rifiuti:** ogni codice inatteso è `smtp:<codice>` e basta (mai il testo del server, che può ripetere
  l'indirizzo o la credenziale); ogni errore del trasporto `smtp:transport:<genere>` con un genere fisso
  (`:timeout`, `:econnrefused`, `:econnreset`, `:nxdomain`, `:closed`, `:protocol`, `:tls`, `:error`; lo
  standalone scrive `inspect/1` del motivo di `:inet`/`:ssl`, qui per ogni errore TLS `:tls`). **Come lo
  standalone, 4xx e 5xx non si distinguono:** sono tutti un tentativo della coda, fino al quinto. Il riferimento
  e il motivo passano dalla pulizia della password (`***`) anche nel provider.
- **Configurazione** (`internal/uscita/config_smtp.go`) = `Outgoing.Config` dello standalone, **nel database**
  come lì: le chiavi `outgoing.smtp.host`, `port`, `security`, `username`, `from_address`, `from_name` in
  `impostazioni` (l'import le porta come sono) e la password `outgoing.smtp.password` in `segreti_provider`
  (D-03, migrazione 0006: mai tra le impostazioni, mai in un export). `LeggiSMTP` = `Config.get(:email)`: una
  chiave che manca o di soli spazi è assente, un valore presente resta com'è; porta 587 se manca o non è un
  intero, sicurezza `starttls` se manca. `Usabile` = `usable?/1`: server e mittente (la password no: relay
  locale con `none`). Si rilegge **a ogni tentativo** (`attempt/1`): niente da riavviare dopo un cambio.
  Una configurazione sbagliata non ferma l'avvio (lo standalone la rifiuta al salvataggio e alla consegna
  fallisce): una password con una sessione in chiaro è `smtp:auth_requires_tls`.
- **Seconda serratura (solo Go, review della 069, differenza senza D):** `Usabile` è falso anche con una sicurezza
  fuori da `starttls`, `tls`, `none` (anche «STARTTLS» maiuscolo: lo standalone non la può salvare, il suo
  changeset la rifiuta, e alla consegna parlerebbe in chiaro) e con un server, un mittente o un utente che
  contengono spazi, a capo, `<` o `>` (finirebbero in `EHLO`, `MAIL FROM`, `AUTH`): il canale resta non
  configurato, `not_configured`, invece di parlare col server.
- **Password:** `uscita.Password`, che non si stampa (`String`, `GoString`, `Format` con ogni verbo, `LogValue`,
  `MarshalText` danno `***`; il valore sta in una funzione). Il provider non scrive niente nel registro; la coda
  scrive solo canale, id e tipo.
- **Canale acceso (D-03, solo Go):** l'email è attiva solo con la configurazione usabile **e**
  `canale_email_acceso = 1` in `impostazioni` (`uscita.ChiaveEmailAcceso`, in `importer.ChiaviSoloGo`: una riga
  così nella sorgente blocca l'import). Senza, il canale è spento come senza configurazione: `Consegna` dà
  `not_configured` senza aprire niente, `Accoda` `ErrNonConfigurato`, il giro non legge le righe email. Così
  la configurazione e le righe email importate dallo standalone restano ferme (D-03, D-27) finché il titolare
  non accende il canale. Lo accende (e lo spegne) la pagina dei provider (slice 069b, sotto).
- **D-16:** `uscita.EmailAttiva(ctx, q)` è la domanda «email attiva?» (configurazione usabile e canale acceso):
  la pagina del cliente la fa con `Coda.CanaleAttivo` (`buste.EmailDisponibile`, slice 070, sotto).
- **Coda:** un provider può dire se il suo canale è acceso (`Attivo`, interfaccia `conAccensione` di
  `coda.go`); `Coda.CanaleAttivo` = `configured?/1`. Il giro lo richiede anche riga per riga, prima del
  provider: una riga di un canale che si è spento durante il giro resta com'è, senza tentativo (review della
  069). `gestrip serve` registra sempre il provider SMTP
  (`providerDiServe`), quindi la coda gira sempre (un giro ogni 30 s); con l'email spenta un giro non tocca
  niente. Le righe Telegram restano `queued` senza tentativi finché l'invio Telegram è spento (slice 071).
- **Prove:** server SMTP finto in processo su 127.0.0.1 e porta casuale (`smtp_finto_test.go`), certificato di
  prova generato nel test; relay finto in `cmd/gestrip/coda_uscita_test.go`. Mai un server vero, mai la rete.
- **Pagina «Provider di invio» (slice 069b, ADM-09, CLI-52 parte email):** `internal/web/provider.go`,
  `pagine/provider.html`, dominio in `internal/uscita/pagina_smtp.go` (metodi di `Coda`, interfaccia
  `web.ProviderInvio`, `Dipendenze.Uscita`: in `serve` è la **stessa** coda del lavoro in sottofondo). Rotte, tutte
  `soloTitolare`: `GET /settings/providers` e `POST /settings/providers/smtp` (`rottaConGuscio`: un rifiuto
  ridisegna), `POST /settings/providers/prova`, `POST /settings/providers/accensione`,
  `POST /settings/providers/sospese/{id}/scarta` e `…/manda` (`f.rotta`, poi redirect alla pagina col messaggio).
  - **Modulo** = `Smtp.changeset/3` e `Config.put/3`: `SalvaSMTP` legge i campi `smtp[…]` mandati (un campo che
    manca resta il salvato, come `cast/3`); casella della password vuota o di spazi = tiene quella salvata
    (`keep_secret/3`); `smtp[clear_secret]` («true», «1», «on») toglie password **e** utente; una casella vuota è
    nil (salvata ""; la porta vuota torna 587). Le validazioni guardano **solo i campi cambiati** (come
    `validate_*` di Ecto: un mittente importato non valido si risalva com'è): porta intera (`Integer.parse`
    intero: segno facoltativo, cifre ASCII) «Deve essere maggiore di 0.» / «Al massimo 65535.» / «Valore non
    valido.», sicurezza fra `starttls`, `tls`, `none`, mittente `^[^@\s]+@[^@\s]+\.[^@\s]{2,}$` e nome
    `^[^\r\n]*$` letti come PCRE senza «u» (sui byte, `$` passa un solo «\n» finale: `mittenteValido`,
    `nomeValido`), lunghezze in grafemi (255 server, utente e password; 254 mittente; 200 nome); poi, sui valori
    finali, «serve una password per questo utente» e «le credenziali non viaggiano su una connessione in chiaro».
    Più errori di un campo dal più recente, come `changeset.errors`. Salvato: in una transazione le sei
    impostazioni `outgoing.smtp.*`, la password in `segreti_provider` (nil la cancella) e
    `outgoing.provider_configured` (`outgoing_provider`, `email`) con `channel`, `changed` (i soli nomi, nell'ordine
    di `keys(:email)`) e `configured` (`Usabile`, con la seconda serratura). Rifiutato: niente scritto, la pagina
    con i valori mandati e gli errori sotto i campi (`p.field-error`).
  - **Password mai nella pagina:** l'input è sempre `value=""`, con il segnaposto «salvata — lascia vuoto per non
    cambiarla» se ce n'è una (vuoto altrimenti, come lo standalone); `PaginaSMTP.Valori` e `RifiutoSMTP.Valori` non
    la portano mai. Come `core_components`, un campo vuoto non ha l'attributo `value`.
  - **Messaggio di prova «subito» (slice 069c, decisione dell'11/11; differenza voluta da
    `enqueue_test_message(:email)`, che lo accoda):** `MandaProva` manda al mittente stesso (parte `shop`, nessuna
    busta) «GestRip — prova del provider di posta» con il testo dello standalone **dentro la richiesta, senza riga
    nella coda, anche con l'invio delle email spento** (D-03): `SMTP.ConsegnaAMano` con i suoi tempi massimi e il
    contesto della richiesta (niente riga, niente doppio invio), passando da `provaCon` (panico, pulizia dei
    segreti). Senza configurazione usabile «Posta SMTP non è configurato: niente è stato accodato.» (come lo
    standalone; il banco `provider-posta` lo confronta). Esito: «Messaggio di prova accettato da Posta SMTP: guarda
    se è arrivato nella casella del mittente.» o «Messaggio di prova non partito (smtp:535): controlla i dati del
    server e riprova.» (solo il genere, come la coda lo salverebbe). Audit `outgoing.test_sent` (`outgoing_provider`,
    `email`), esito `ok`/`error`, dati `channel`, `party` («shop»), `status` (`accepted`/`failed`): mai indirizzo,
    testo o errore, come `outgoing.queued_sent_by_hand`; scritto con `context.WithoutCancel` (una richiesta chiusa
    a metà lo lascia lo stesso), se non si scrive va nel registro (solo il tipo). Lo standalone scrive invece
    `outgoing.queued` della riga.
  - **Email da guardare (069c):** ogni riga con una busta mostra «Busta 0045/26» o «Busta N. 7/26»
    (`buste.NumeroVisibile`, D-64; `RigaCoda.NumeroBusta` e `CodiceQRBusta`); senza busta niente.
  - **Acceso ma non configurato (069c):** con `canale_email_acceso` = 1 e la configurazione non `Usabile`,
    `#smtp-switch-unusable` dice «L'invio delle email è acceso ma Posta SMTP non è configurato: nessuna email parte
    finché non completi i dati del server qui sopra.».
  - **Acceso senza indirizzo pubblico (070b, Dubbio 1 della 070):** con `canale_email_acceso` = 1 e
    `indirizzo_pubblico` che manca, `#smtp-switch-no-public` dice che il riquadro «avvisami via email» della
    pagina del cliente non compare e l'email di pronta non parte, con la riga da scrivere nel file e il riavvio
    (`comeConfigurare`, la frase della D-46). Testo solo del Go.
  - **Coda uscente** = `list_recent(20)` e `counts_by_status/0`: solo email e Telegram, dalla più recente; ora del
    negozio (`clock.Timbro`); «↻ Aggiorna» è un link alla pagina. Niente scarta/riprova: lo standalone non li ha.
  - **Telegram (ADM-10):** il riquadro dello standalone sta fra la posta e la coda (slice 071, sezione Telegram
    sotto).
- **D-03 fatta (email; Telegram con la 071) e D-27 fatta (email; Telegram con la 071), slice 069b, solo Go:** nel riquadro della posta
  `#smtp-switch` «Invio delle email» «Spento»/«Acceso». `ImpostaEmail` (= POST `accensione`, campo `acceso`: «1»
  accende, ogni altro valore spegne; il pulsante porta lo stato che chiede, così un doppio clic o una seconda
  scheda non tornano indietro; lo stesso stato non scrive niente) scrive `canale_email_acceso` «1» o «0» e
  `outgoing.channel_enabled` / `outgoing.channel_disabled` (`outgoing_provider`, `email`, `{"channel":"email"}`).
  **Non accende** senza configurazione usabile né con **una qualunque email `queued`** (importata o rimasta da un
  periodo acceso): «Prima di accendere guarda le email rimaste in coda: mandale o scartale una per una.». Con
  l'invio spento la pagina elenca le email in coda dalla più vecchia (`#smtp-pending`: destinatario, oggetto,
  testo con i link firmati mascherati come `mask_links/1`, accodato, tentativi, errore) con:
  - «Manda adesso» = `MandaInSospeso`: **una** email, subito, nella richiesta: `SMTP.ConsegnaAMano` (Consegna
    senza l'interruttore, la configurazione deve essere usabile), l'esito sulla riga come un giro (`salva`:
    accettata, o tentativo, errore senza dati e attesa, al quinto fallita) e `outgoing.queued_sent_by_hand`
    (canale, parte, busta e lo stato dopo; mai testo, indirizzo né errore), esito `ok`/`error`. Messaggi: «Email
    accettata dal provider.», «Email non partita (smtp:550): resta in coda, tentativi 1 di 5.», «… segnata come
    fallita.»;
  - «Scarta» (con `data-confirm` «Scartare questa email? Non partirà più.») = `ScartaInSospeso`: `DELETE` della
    riga e `outgoing.queued_discarded` (canale, parte, busta) in una transazione; «Email scartata: non partirà.».
  Con l'invio acceso le due azioni rispondono «L'invio delle email è acceso: le email in coda le manda la
  coda.»; una riga che non è un'email in coda «Questa email non è più in coda.». Il lucchetto `Coda.aMano` mette
  in fila nel processo ogni riga del giro (`unaRiga`: rilettura, canale acceso, tentativo, esito), accensione,
  scarta e manda (review della 069b): un'email non parte due volte (giro e «Manda adesso» dopo uno «Spegni» a
  metà invio, o un doppio clic) e l'email non si accende né si spegne a metà di un invio. «Manda adesso» usa
  `context.WithoutCancel`: una richiesta chiusa dal browser non ferma l'invio né la scrittura dell'esito
  (restano i tempi massimi dell'SMTP); un audit che non si scrive dopo l'invio va nel registro del server
  (solo id e tipo) e la pagina mostra l'esito vero.
  **Perché «qualunque email in coda» e non solo le importate (D-27):** l'import non lascia un segno per riga
  (`import_standalone` ha solo `importato_il`), gli id sono quelli dello standalone e nessuno scrive il massimo
  al momento dell'import; confrontare `accodato_il` con `importato_il` dipende dall'orologio della macchina dello
  standalone, e un errore in quella direzione farebbe partire le importate tutte insieme. Le email nate nel Go
  che restano in coda con l'invio spento sono solo quelle accodate mentre era acceso: guardarle prima di
  riaccendere è la stessa regola, senza migrazioni (Dubbio della 069b per Stefano). Tutti i testi dell'interruttore e della revisione sono del Go (Dubbi della 069b).

## Telegram: provider, configurazione e riquadro della pagina (slice 071, ADM-10, CLI-51 e CLI-52 parte Telegram, D-03, D-27)

- **Provider** (`internal/uscita/telegram.go`, `uscita.Telegram`) = `Outgoing.Providers.Telegram`: per ogni riga
  della coda un `POST <endpoint>/bot<token>/sendMessage` con `chat_id` (l'indirizzo della riga, com'è), `text` e, solo
  se la riga li porta, `parse_mode` e `reply_markup` (il JSON salvato, com'è); `ok: true` è accettato e il riferimento
  è il `message_id`. Rifiuti: `telegram:http:<stato>:<descrizione>` con le parole di Telegram (le legge la coda),
  `telegram:http:<stato>` senza descrizione, `telegram:<descrizione>` per un 200 con `ok: false`,
  `telegram:risposta non riconosciuta`. `ChiediNome` = `get_me/1` (`GET …/getMe`): l'`username`, o
  `telegram:http:<stato>` / `telegram:getMe senza username`. Il token sta nel percorso: **mai** l'errore di
  `net/http` (porta l'indirizzo), solo `telegram:transport:<genere>` con i generi dell'SMTP
  (`genereTrasporto`: `::timeout`, `::econnrefused`, …), e ogni testo passa dalla pulizia del token (`***`).
  Tempi: 15 s per richiesta tutta compresa; contesto annullato = richiesta chiusa; nessun redirect seguito (come
  hackney); al più 1 MiB di risposta letta (solo Go); trasporto proprio senza proxy dell'ambiente (review della 071:
  un proxy vedrebbe il token); `Segreti()` dà il token, così lo toglie anche `pulisci` della coda. `Consegna` legge la configurazione a ogni tentativo; con
  l'invio spento o la configurazione non usabile `not_configured` senza richiesta; la riga di un **cliente** con
  «Notifiche Telegram ai clienti» spente `telegram:notifiche ai clienti spente`, senza richiesta (`attempt/1`,
  slice 137). `ConsegnaAMano` salta solo l'interruttore della D-03 (revisione D-27 e prova).
- **Indirizzo del Bot API:** solo dall'ambiente, `TELEGRAM_API_ENDPOINT` (come `config/runtime.exs`), letto da
  `gestrip serve` prima del database (`uscita.EndpointDaAmbiente`): assente è `https://api.telegram.org`; presente
  (anche vuoto) deve essere `http(s)://host…`, senza «/» finale; solo Go, niente utente, query o frammento.
  Sbagliato = l'avvio si ferma con un messaggio che nomina la variabile, mai il valore. Nessuna pagina lo mostra.
- **Configurazione** (`internal/uscita/config_telegram.go`) = `Config.get(:telegram)`: la chat in `impostazioni`
  (`outgoing.telegram.chat_id`), il token in `segreti_provider` (`outgoing.telegram.bot_token`, D-03, migrazione
  0006), dove l'import già li mette; il token è una `Password` (non si stampa). `Usabile` = `usable?/1` (token e
  chat presenti) più una **seconda serratura** solo Go: token esattamente `\A[0-9]+:[A-Za-z0-9_-]+\z` e chat
  esattamente un numero o `@nome` (un token importato con «/», «?» o un a capo cambierebbe l'indirizzo).
- **Interruttore dell'invio Telegram (D-03, solo Go):** `canale_telegram_acceso` = 1 (`uscita.ChiaveTelegramAcceso`,
  in `importer.ChiaviSoloGo`). Spento come senza configurazione: `Accoda` `ErrNonConfigurato`, il giro non legge le
  righe Telegram (anche quelle importate restano com'erano), `Consegna` `not_configured`. **Scelta della 071:** la
  D-03 dice «email e Telegram spenti finché il titolare non li accende», ma lo standalone ha solo «Notifiche
  Telegram ai clienti» (ferma le righe dei clienti e il lettore; le righe del **negozio** partono con il bot
  configurato): per tenere fermo anche il negozio serve un interruttore del canale, come «Invio delle email».
  Restano due interruttori nel riquadro (Dubbio della 071).
- **Regole della coda per Telegram** (`coda.go`, `salva` e `Giro`) = `record/2` e `dispatch_once/1` (slice 137 e
  160 dello standalone):
  - **429** (`telegram:http:429`, lo stato intero: «4291» no): la riga prende il tentativo e aspetta il più lungo
    fra il suo gradino e «retry after N» (al più un giorno; senza numero la prima attesa, 10 s); le **altre righe
    Telegram dello stesso giro** non vanno al provider, non prendono tentativi, non si contano e aspettano fino a
    adesso + N (`trattieni`, guardia `queued`); le email del giro partono. Anche un quinto rifiuto trattiene;
  - **400** (`telegram:http:400` o `…400:…`): fallita subito, del negozio come del cliente, niente spento;
  - **403 sulla riga di un cliente** (`telegram:http:403…`, ha bloccato il bot): fallita subito e, nella stessa
    transazione, spente tutte le iscrizioni attive della chat (`iscrizioni_telegram`: consenso 0, `fermata_il`,
    motivo `blocked`) con `repair.telegram_stop` (attore `telegram`, `bag_number`, `subscription_id`, via
    `blocked`; mai la chat) per ognuna = `TelegramSubscriptions.block_chat/1`. Sul negozio un 403 è un rifiuto come
    gli altri;
  - **notifiche ai clienti spente:** la riga del cliente fallisce al primo tentativo.
- **Pagina** (`internal/uscita/pagina_telegram.go`, `internal/web/provider.go`, `pagine/provider.html`, riquadro
  `#telegram-card` fra la posta e la coda):
  - **Modulo** = `Config.put(:telegram)` e `Telegram.changeset/2`: `telegram[bot_token]` (password, sempre vuota; il
    segnaposto «salvato — lascia vuoto per non cambiarlo» se c'è), `telegram[chat_id]` con l'aiuto
    `#telegram-chat-help`, «Cancella il token salvato» (`telegram[clear_secret]`: solo il token). Casella vuota =
    tiene il token. Validazioni solo dei campi cambiati: token `^\d+:[A-Za-z0-9_\-]+$`, chat
    `^-?\d+$|^@[A-Za-z0-9_]+$` (PCRE senza «u»: un solo a capo finale passa, come lo standalone; la seconda
    serratura lo rende poi non usabile), 200 e 64 grafemi, «Formato non valido.», «Troppo lungo (massimo N
    caratteri).». Salvato in una transazione: chat, token, **stato del bot dimenticato** se il token è cambiato
    (`forget_bot_state/2`: `outgoing.telegram.bot_username`, `telegram_inbound.offset`, `last_error`,
    `last_error_at`, `failing_update` a ""), `outgoing.provider_configured` (`telegram`, `changed`, `configured`).
  - **Prova** (`MandaProvaTelegram`, `POST …/prova-telegram`): senza configurazione «Telegram non è configurato:
    niente è stato accodato.»; poi `getMe` e, se il bot non risponde, «Il bot non risponde a getMe (<motivo>):
    niente è stato accodato.» (frasi dello standalone); se risponde il nome si salva (`outgoing.telegram.bot_username`,
    mostrato «Bot: @nome») e il messaggio di prova dello standalone va alla chat del negozio **subito, senza coda,
    anche con l'invio spento** (come la posta della 069c; lo standalone lo accoda). Esiti «Messaggio di prova
    accettato da Telegram: guarda se è arrivato nella chat del negozio.» o «Messaggio di prova non partito (<motivo>):
    controlla il token e la chat e riprova.». Audit `outgoing.test_sent` (`telegram`, parte `shop`, `accepted` o
    `failed`).
  - **Notifiche Telegram ai clienti** (`POST …/notifiche-clienti`, campo `enabled`, «true» accende) =
    `TelegramInbound.set_enabled/2`: `outgoing.telegram.customer_notifications` «1» o "", audit
    `outgoing.telegram_customer_notifications` con `enabled` (scrive anche se lo stato è già quello, come lo
    standalone). Il riquadro (testi dello standalone): «Accese»/«Spente», «Il bot non è configurato: niente viene
    letto finché non lo è.», «Risposte fisse date a chat sconosciute: N.», e l'**ultimo errore del lettore**
    (`#telegram-inbound-error`, da `telegram_inbound.last_error` e `last_error_at`; per un errore che comincia con
    «409» la frase sul webhook). Li scrive il lettore della 073 (sezione «Bot Telegram», sotto).
  - **Invio Telegram (D-03, D-27, solo Go):** `#telegram-switch` con «Accendi l'invio Telegram»/«Spegni …»
    (`POST …/accensione-telegram`, campo `acceso`); non si accende senza bot configurato né con **un qualunque
    messaggio Telegram in coda**; da spento `#telegram-pending` elenca i messaggi in coda (testo senza i tag HTML,
    come gli invii della scheda) con «Manda adesso» e «Scarta» (le rotte `sospese/{id}` della 069b, ora per i due
    canali: `ScartaInSospeso` dà il canale, `EsitoAMano.Canale`; una riga è «in sospeso» solo se il suo canale ha un
    provider nella coda). Con l'invio acceso e il bot non più configurato `#telegram-switch-unusable` (come
    la posta della 069c). Testi solo del Go.
- **Prove:** Bot API finto in processo (`httptest`, `telegram_finto_test.go`; `botWeb` nei test della pagina;
  `TestServeTelegram` con `TELEGRAM_API_ENDPOINT` puntato a lui). Mai Telegram, mai un token vero.
- **Fuori dalla 071:** iscrizioni e riquadro della pagina del cliente (fatti con la 072, sezione sotto),
  lettore `getUpdates` e comandi del bot (073), avvisi di cambio stato e nuovo messaggio (fatti con la 074,
  sezione «Avvisi Telegram»), risposte e pulizia (fatte con la 075, sezione «Risposte del cliente e pulizia
  Telegram»), il reset della password via Telegram (ACC-13: fatto con la 174, sezione «Password dimenticata: invio
  del link e avviso»; usa `Consegna`, con l'interruttore, non `ConsegnaAMano`: D-166).

## Iscrizione Telegram della pagina del cliente (slice 072, CLI-44, CLI-45, CLI-19, D-16)

- **Dove:** dominio in `internal/buste/telegram_cliente.go` (= `TelegramSubscriptions.box/2`, `issue_link/4`,
  `revoke/3`), pagine in `internal/web/telegram_cliente.go` e `pagine/pagina_cliente.html` (riquadro
  `#public-telegram`, **sopra** `#public-email`, anche nella pagina storica e nell'anteprima). Nessuna migrazione:
  `token_telegram` e `iscrizioni_telegram` ci sono dalla 0008 (i trigger della 0014 le spengono e tolgono i token alla
  chiusura, nel cestino e al passaggio a un'oreficeria) e l'import le riempie da `telegram_link_tokens` e
  `telegram_subscriptions`.
- **Rotte** (faccia pubblica, `rottaPubblica`): `POST /r/{token}/telegram-optin` e `…/telegram-optout`,
  `POST /stato/{busta}/{anno}/telegram-optin` e `…/telegram-optout` (credenziale `pw` o `t`+`exp` nei campi del
  modulo, redirect con la credenziale come `legacy_page/3`), e `GET /r/{token}/telegram` della 066 (sopra, Rotte).
- **Canale disponibile (D-16 come per l'email, solo Go):** `TelegramDisponibile(ctx, base)` = coda con il canale
  Telegram attivo (`CanaleAttivo("telegram")` = `uscita.TelegramAttivo`: «Invio Telegram» della D-03 acceso e bot
  usabile), «Notifiche Telegram ai clienti» accese (`uscita.NotificheClientiAccese`), il nome del bot noto
  (`outgoing.telegram.bot_username`, che salva la prova della 071 e che un token nuovo dimentica) e
  `indirizzo_pubblico` (gli avvisi Telegram della 074 hanno il pulsante con il link della pagina). Lo standalone
  chiede solo notifiche, bot configurato e nome (`available?/0`): i due interruttori sono quelli che la 073 chiederà
  per il lettore. **Seconda serratura del nome (solo Go):** un nome che non è `\A[A-Za-z0-9_]+\z` è ignoto (finisce
  nell'indirizzo t.me). Senza canale: nessun riquadro (anche nell'anteprima), nessun token; un vecchio modulo torna
  alla pagina con «⚠️ Servizio non disponibile. Riprova più tardi.» in cima, come lo standalone.
- **Token** (= `issue_link/4`): 24 byte di `crypto/rand` in base64url senza «=» (32 caratteri), nel database solo
  `sha256(token)` con la busta e `scade_il`: 24 ore dal pulsante (via `page`), 60 minuti dal link WhatsApp (via
  `whatsapp`). Nella transazione: busta riletta fuori dal cestino, prima la controparte (conto terzi =
  `ErrTelegramNascosto`, anche chiusa), poi chiusa (`ErrTelegramChiusa`), lo storico revocato dopo la verifica della
  rotta (`link_alive/2`), il canale, il limite, il token e `repair.telegram_optin` (`bag_number`, `link` «token» o
  «legacy», `via`; mai il token). **Limite:** 6 righe all'ora per busta **per via** (una riga senza via, di prima della
  slice 136 dello standalone, è della pagina): un'anteprima di WhatsApp non consuma il pulsante. Il redirect è
  `https://t.me/<bot>?start=<token>`. Aprirlo non iscrive nessuno: il token lo consuma `/start` nel bot (073).
- **Riquadro** (= `box/2`): stato A «Vuoi essere avvisato in tempo reale?» con «Attiva su Telegram →»; stato B
  «Notifiche Telegram attive» (un'iscrizione con consenso 1 e non fermata) con «⚙️ Modifica preferenze» (lo stesso
  modulo, un token nuovo) e «Disattiva» (`data-confirm`). Solo buste del cliente diretto, non chiuse, fuori dal
  cestino, e sul link storico non revocato. Esiti nella riga `#public-telegram-feedback` (sessione `InfoTelegram`,
  `ErroreTelegram`), una volta. Nell'anteprima i moduli non hanno `action` né token.
- **Risposte** (`telegram_linked/3`, `telegram_followed/3`, `telegram_revoked/3`): riuscito il 302 a t.me
  (`no-store`, `no-referrer`); link morto e conto terzi il 404 della pagina (il link storico con
  `repair.legacy_public_denied`); chiusa la pagina con «Questa riparazione non riceve più avvisi.» in cima; limite
  del pulsante «⚠️ Troppe richieste nell'ultima ora: riprova più tardi o contatta il negozio.» nel riquadro
  (`#public-telegram`); dal link WhatsApp, senza riquadro, 503 e 429 in testo semplice.
- **Disattiva** (= `revoke/3`): solo il cliente diretto (conto terzi = 404), anche su una busta chiusa, senza
  limite (come lo standalone): ogni iscrizione ancora attiva della busta prende consenso 0, `fermata_il`, motivo
  `page` e una riga `repair.telegram_stop` (`bag_number`, `subscription_id`, `via` «page», attore `public`; mai la
  chat); poi «Notifiche Telegram disattivate.» nel riquadro. `spegniIscrizioni` è anche il ciclo di `tagliaTelegram`
  (motivo e via «link»).
- **Popup (066):** `ApriAvviso` dice `TelegramSpento` quando `TelegramDisponibile` (con l'indirizzo pubblico delle
  buste) è falso; un errore nel leggerlo vale «spento» e mette `TelegramNonLetto`, che `f.apriAvviso` scrive nel
  registro (review della 072): il popup WhatsApp si apre lo stesso.
- **Dopo l'import (cutover, Dubbio 6 della 072):** «Invio Telegram» è spento (D-03), quindi i link
  `/r/<token>/telegram` già mandati via WhatsApp rispondono 503 e il riquadro non compare finché il titolare non lo
  accende (dopo la revisione D-27). `HEAD /r/{token}/telegram` crea un token come la GET (come `Plug.Head`): un'anteprima
  che fa HEAD e GET consuma 2 dei 6 posti.
- **Banco:** `bench/scenari/telegram-cliente.json` (pagina, link WhatsApp, pulsante, Disattiva, link storico, rifiuti):
  nel banco il Go ha i canali spenti (D-16) e lo standalone non ha il bot, quindi si confrontano le risposte a canale
  spento; il riquadro, il token e lo spegnimento riusciti li provano i test Go.

## Bot Telegram: lettore `getUpdates` e comandi del cliente (slice 073, CLI-46)

- **Dove:** il lettore in `internal/uscita/lettore_telegram.go` (= `TelegramInbound.poll_once/0`, `TelegramPoller`,
  `TelegramInbound.ReplyLimit`), le iscrizioni in `internal/buste/telegram_bot.go` (= `TelegramSubscriptions.start/2`,
  `consent/3`, `stop_chat/1`, `OnlineSales.shop_name/0`), che soddisfano `uscita.IscrizioniTelegram`. `gestrip serve`
  lo avvia con gli altri lavori quando il provider Telegram è quello vero (`*uscita.Telegram`: i test con i provider
  finti non lo avviano) e lo aspetta all'arresto. Nessuna migrazione.
- **Quando legge (vincolo di Stefano, Dubbio 1 della 071):** solo con «Invio Telegram» (D-03) **e** «Notifiche
  Telegram ai clienti» accese e il bot `Usabile`, riletti a ogni giro. Altrimenti la lettura è «inattiva»: nessuna
  richiesta, e il lavoro riguarda dopo 30 s (accendere non vuole un riavvio). Lo standalone chiede solo le notifiche e
  il bot. Prima lettura subito all'avvio (lo standalone aspetta prima i 30 s).
- **Lettura:** `POST <endpoint>/bot<token>/getUpdates` con `allowed_updates` `message` e `callback_query`, `timeout` 25
  e l'`offset` salvato se c'è; endpoint, trasporto senza proxy e niente redirect della 071 (`richiestaPer`), 35 s di
  tempo e al più 8 MiB letti (solo Go). Attese (`ProssimaAttesa` = `next_delay/3`): con aggiornamenti subito, lettura
  vuota 1 s, inattivo 30 s, errore o 409 5 s → 15 s → 1 min → 5 min. All'arresto la lettura lunga si chiude e niente
  si salva come errore; un aggiornamento iniziato si finisce (contesto senza annullamento), fra uno e l'altro si
  guarda l'arresto.
- **Offset e fallimenti:** `telegram_inbound.offset` = id + 1 dopo **ogni** aggiornamento; uno dietro l'offset o senza
  `update_id` intero non si gestisce. **Solo Go (D-85, slice 075):** un offset la cui riga non è stata scritta da più
  di sei giorni (`aggiornata_il`; sette fino alla slice 077) si dimentica e la lettura parte senza. Un aggiornamento che fallisce (errore delle iscrizioni o panico) ferma la lettura
  con l'offset su di lui, `telegram_inbound.failing_update` = `id:volte`, motivo `telegram:update <id> non gestito`; al
  terzo si salta. Nel registro il numero dell'aggiornamento e il genere (`%T`), mai il messaggio.
- **Errore e 409:** `telegram_inbound.last_error` (al più 500 caratteri) e `last_error_at` (RFC 3339); un 409 è
  `409: <descrizione>` (o `Conflict`), che la pagina della 071 mostra come conflitto. Il bot non chiama mai
  `deleteWebhook`. Una lettura riuscita pulisce l'errore, e scrive solo se c'era.
- **Comandi** (solo chat private; fuori dal flusso gruppi, canali, altri bot e la chat del negozio per numero o
  `@nome`): `/start <token>` (anche `/START@bot`, spazi ASCII come `\s+`) → `AvviaTelegram`: token di al più 64 byte,
  SHA-256 non scaduto (`scade_il > adesso`), cancellato nella stessa transazione; busta riletta fuori dal cestino, del
  cliente diretto e non chiusa, altrimenti rifiuto (il token si consuma lo stesso, come lo standalone); iscrizione
  nuova o riaperta con consenso 0, `consenso_il`, `fermata_il` e `motivo_fermata` a NULL; `repair.telegram_linked`.
  Risposta: il benvenuto HTML dello standalone (nome del negozio con `Plug.HTML.html_escape`) e la tastiera
  `cli:tx:1:<id>` / `cli:tx:0:<id>`. Il pulsante → `answerCallbackQuery` e `ConsensoTelegram` (solo la chat
  dell'iscrizione, solo non fermata; stessa risposta già data = niente; `repair.telegram_consent`). `/stop` e
  `/disattiva` → `FermaChatTelegram` (motivo `stop`, `repair.telegram_stop` via `bot`). `/privacy` → indirizzo
  pubblico + `/privacy` (**solo Go:** senza indirizzo pubblico la risposta fissa). Il resto → la risposta fissa, che
  conta `telegram_inbound.unknown_chats`. Audit con attore `telegram`, mai chat, token o testo.
- **Risposte subito, non dalla coda** (come `send_text/4` dello standalone): `sendMessage` dentro la lettura, nessuna
  riga in `messaggi_in_uscita`; una risposta rifiutata va nel registro (solo il motivo) e si lascia.
- **Limiti in memoria** (`limiteRisposte` = `ReplyLimit`, sull'orologio del lettore): risposta fissa 1 ogni 10 minuti
  per chat e 20 al minuto in tutto; le altre 8 al minuto per chat e 30 al minuto in tutto; un pulsante oltre il limite
  non riceve nemmeno `answerCallbackQuery`. Niente oltre 10 minuti, niente nel database.
- **Risposte a una notifica e pulizia oraria:** fatte con la 075 (sezione «Risposte del cliente e pulizia Telegram»,
  sotto).
- **Import:** `telegram_inbound.*` arrivano con le altre impostazioni, così come sono (provato in
  `TestImportCompletoRiconciliato`): stesso token, stesso bot, quindi l'offset importato è giusto e il Go riprende da
  dove lo standalone si era fermato. Con lo standalone ancora acceso sullo stesso bot, il Go vede un 409.
- **Prove:** Bot API finto in processo (`lettore_telegram_test.go` con iscrizioni finte, `telegram_bot_test.go` di
  `buste` con il giro completo pagina → `/start` → «Sì» → `/stop`, `TestServeLettoreTelegram*`). Mai Telegram.
- **Banco:** nel Go del confronto il Telegram è spento (D-03), quindi il lettore resta inattivo e non fa richieste;
  nel Go con Telegram della 074b legge il bot finto (sezione «Banco con il canale Telegram acceso»).

## Avvisi Telegram al cliente e al negozio (slice 074, CLI-47, CLI-48, RIP-H-18, CLI-14, CLI-08, CLI-13)

- **Dove:** dominio in `internal/buste/telegram_avvisi.go` (= `TelegramNotices`, `TelegramNotices.Pending`,
  `QuoteDecision.notify_shop/3`, `PublicMessage.notify_shop/3`), il congelamento in `passaStato` (`stati.go`,
  campo `congela` di `passaggio`), le pagine in `internal/web/telegram_avvisi.go` (= `TelegramStatusPopup`),
  `lista_azioni.go`, `stati.go`, `conversazione.go` e il modello `popupTelegram` di `pagine/base.html`. Nessuna
  migrazione: `versioni_stato_buste` e il suo trigger ci sono dalla 0007/0014, le iscrizioni dalla 0008.
- **Canale degli avvisi al cliente** (`telegramClienti`, solo Go): la coda con Telegram attivo (D-03 e bot
  usabile), «Notifiche Telegram ai clienti» accese e `indirizzo_pubblico` delle buste (il pulsante porta il link
  `/r/`). Lo standalone chiede solo notifiche e bot (`TelegramInbound.active?/0`). Il nome del bot non serve.
- **Cambio di stato con il popup (CLI-47, RIP-H-18):** solo `CambiaStato` (scheda), `CambiaStatoDallaLista` (menu
  della lista) e `PassoRapido` («✓ Pronta», «✓ Consegnata») congelano: nella transazione del cambio, **prima**
  dell'UPDATE, le chat iscritte con il consenso e non fermate (il trigger della 0014 spegne le iscrizioni nella
  stessa scrittura che consegna); dopo il commit `preparaNotifica` (= `prepare/3`) dà `Cambio.Telegram`
  (`*NotificaTelegram`: busta, numero D-64, stato, versione, anteprima HTML, pulsante; le chat restano in un
  campo non esportato, e `String`/`GoString` non le scrivono) o `Cambio.TelegramNonPreparata` (un
  `*ModelloNonValido`, o un errore: il cambio resta). Nessun avviso senza chat, su una busta conto terzi o con il
  canale spento. Pannello del QR, lotti, import, lavori e riapertura non congelano niente.
- **«Invia»** = `AutorizzaNotificaTelegram` (= `authorize/2`), una transazione: la versione
  (`ErrTelegramSuperata` se un cambio dopo, da qualunque scrittura, l'ha superata; il 📌 no), la busta fuori dal
  cestino, il canale (`ErrTelegramSpento`), il cliente diretto (`ErrTelegramNonCliente`), poi `accodaTelegram`.
  Il testo è quello del popup, parola per parola, anche se il testo salvato è cambiato dopo.
- **Righe** (`accodaTelegram` = `queue_messages/4`): le chat tagliate con il link (`motivo_fermata = 'link'`, un
  `/start` nuovo lo toglie) restano fuori, senza nessuna `ErrTelegramLinkRevocato`; il link stabile
  (`garantisciLinkIn`); una riga per chat con `Posta.AccodaIn` (`customer`, la chat come indirizzo, formato HTML,
  il pulsante «📂 Apri scheda riparazione» su `indirizzo_pubblico + /r/<token>`). Tutte o nessuna.
- **Testi** (`componiCambioStato`, `componiNuovoMessaggio` = `compose_status/2`, `compose_message/2`): `{nome}` la
  prima parola del nome, `{numero}` come la D-82, `{negozio}` = `NomeNegozio`, `{emoji}`/`{titolo_stato}` da
  `visivoStati` (🔔 e il nome con la maiuscola per uno stato sconosciuto), `{stato}` con gli spazi, `{descrizione}`
  la prima riga tagliata a 100 code point con «…», `{testo}` tagliato a 400; ogni valore con `&`, `<`, `>` come
  entità. Un testo salvato che non si compone è il suo `*ModelloNonValido` (mai il predefinito).
- **Popup nella pagina (solo Go, senza LiveView):** `dopoCambio` mette l'avviso nel deposito del server
  (`depositoNotifiche`: in memoria, un'ora, al più 256, legato a utente e nonce della sessione) e nella sessione
  solo il gettone (`datiSessione.Telegram`, 16 byte casuali): le chat non vanno mai nel cookie né nella pagina. La
  prima pagina del personale dopo il redirect lo disegna (`popupTelegram`, in `mostraConInfo`) e toglie il
  gettone dalla sessione: ricaricarla è «Annulla». Un cambio dopo toglie il popup di prima. Anteprima senza tag
  (`testoInvio`), `#telegram-status-popup`, `#telegram-status-bag`, `#telegram-status-preview`,
  `#telegram-status-button`, `#telegram-status-send`, `#telegram-status-cancel`. `app.js`: fuoco su «Invia», Esc e
  un tocco sullo sfondo mandano «Annulla».
- **Risposta del popup:** il modulo è `data-invio-unico`; il deposito dà l'avviso una volta sola e lo tiene
  `risposto` per 5 minuti: un secondo invio dello stesso popup (il doppio tocco) torna dove torna il primo, senza
  errore e senza accodare (review della 074); un gettone che non c'è va alla lista con «Notifica Telegram non
  inviata: il popup non è più valido.»; «Invia» riuscito «📲 Notifica Telegram accodata per il
  cliente», rifiutato le frasi di `TelegramStatusPopup.refusal/1`; «Annulla» tace. Dopo: la scheda con un segno
  nuovo (il seguito di un'azione della scheda), la lista, o il prezzo finale dopo «✓ Pronta» (`?edit=prezzo`, che
  con il popup aspetta la risposta; senza popup ci si va subito). Un testo che non si compone: «Notifica Telegram
  non preparata: il testo «…» non è valido (…).».
- **Nuovo messaggio del negozio (CLI-48, CLI-14):** dopo `RispondiAlCliente` la scheda chiama
  `NotificaNuovoMessaggio` (= `notify_new_message/3`): con delle righe «Risposta inviata. 📲 Notifica Telegram
  accodata per il cliente» e la scheda, senza popup WhatsApp; con zero righe (conto terzi, canale spento, nessun
  iscritto con il consenso) il popup WhatsApp della 066 come prima; un testo che non si compone «Notifica Telegram
  non accodata: il testo «…» non è valido (…).» e il popup WhatsApp. Busta chiusa: le iscrizioni sono già spente
  e il popup WhatsApp rimanda alla scheda (066), quindi nessun avviso.
- **Avvisi alla chat del negozio (CLI-08, CLI-13):** `avvisaNegozio` = `destination_for_shop(:telegram)` ed
  `enqueue/3`: testo semplice, parte `shop`, la chat di `outgoing.telegram.chat_id`, nessuna busta, in una
  transazione sua dopo il commit; senza coda o configurazione `uscita.ErrNonConfigurato`, un panico è un errore.
  Preventivo (`rispondi`): «🤝 Preventivo APPROVATO — busta N» / «🚫 Preventivo RIFIUTATO — busta N», «Importo: …»
  (il testo scritto com'è o i centesimi «€ 12,50»), «La busta è passata in lavorazione.» o «Motivo: …» / «Nessun
  motivo indicato.»; un mancato avviso non lascia righe, come lo standalone. Messaggio del cliente o
  dell'oreficeria (`scriviMessaggioPubblico`, anche dalla pagina storica): «💬 Messaggio dal cliente|dall'orefice —
  busta N», i primi 400 grafemi con «…», «Apri la scheda: <indirizzo_interno>/repairs/<id>» (la scheda del Go;
  senza `indirizzo_interno` il solo percorso); un mancato avviso è `repair.message_notice_not_queued` con
  `not_configured` (senza coda, configurazione, canale spento) o `error`. Il numero nei due testi come la D-82; mai
  il nome del cliente. `gestrip serve` dà alle buste `ConIndirizzoInterno(conf.IndirizzoInterno)`. **Dalla 075
  (D-86, solo Go)** anche il mancato avviso del preventivo lascia una riga, `repair.quote_notice_not_queued`, con
  lo stesso motivo (`registraAvvisoMancato`).
- **Convivenza:** come lo standalone, il cambio di stato non apre il popup WhatsApp (solo «Rispondi», «Salva e
  avverti» e il QR lo fanno) e l'email di pronta (070b) parte da sola nella transazione del cambio: popup Telegram
  ed email di pronta sono indipendenti. Il popup «📲 Avvisa cliente» resta solo WhatsApp: l'invio via Telegram
  da lì (`queue_text/4`, slice 145 dello standalone) non è della 074.
- **Prove:** test di dominio con la coda vera e il provider finto (`telegram_avvisi_test.go` di `buste`), pagine
  con la faccia interna vera (`telegram_avvisi_test.go` di `web`). Mai la rete.
- **Banco:** nel Go del confronto Telegram è spento (D-03), quindi nessun popup, nessun avviso e, nel Go, il mancato
  avviso dei messaggi `not_configured` come prima. Il flusso con il canale acceso lo prova, solo sul Go, lo scenario
  `telegram-acceso` della 074b (sotto, «Banco con il canale Telegram acceso»).

## Risposte del cliente e pulizia Telegram (slice 075, CLI-49, CLI-50, D-85, D-86)

- **Dove:** il lettore in `internal/uscita/lettore_telegram.go` (`messaggio`, `bustaRisposta`, `rispostaDelCliente`,
  `scriviRisposta`, `Pulisci`, `puliziaProtetta`), la busta e la conversazione in `internal/buste/telegram_risposte.go`
  (= `TelegramReplies.bag/2` e `post/3`) e `conversazione.go` (`scriviMessaggio`, il `write/6` di `PublicMessage` con
  il link `:telegram` e l'`also`). `uscita.IscrizioniTelegram` ha due metodi in più (`BustaDellaRisposta`,
  `RispostaTelegram`) e i rifiuti `uscita.ErrRisposta…`. In `gestrip serve` il lettore ha le buste di serve (`ms.buste`,
  con la coda e gli indirizzi pubblico e interno), non un `buste.Nuove` nudo: senza la coda l'avviso al negozio della
  risposta sarebbe sempre `not_configured` (banco della 075, giro s075p; `TestServeRispostaTelegramAvvisaIlNegozio`). **Nessuna migrazione:** l'indice
  `messaggi_in_uscita_risposte_telegram` (= `20261013160000`) e i trigger dello spegnimento (0014) c'erano già.
- **Risposta a una notifica (CLI-49):** un messaggio di una chat privata (non un bot, non la chat del negozio) con
  `reply_to_message.message_id` intero e che non è un comando del bot (`reComandoBot` = `command?/1`:
  `^\s*/(start|stop|disattiva|privacy)(@\S+)?(\s|$)` con `iu`, quindi spazi Unicode) cerca la busta: la riga Telegram
  del cliente accettata con quel riferimento, a quella chat, accodata da non più di 90 giorni (`accodato_il >=`), con
  la busta, la più recente; niente se la chat è tagliata con il link di quella busta (`chatTagliate`). Un `/stop` non
  conta. Senza busta il messaggio è un comando o testo libero, come prima.
- **Il messaggio** (`rispostaDelCliente` = `answer/5`): senza testo o di soli spazi → «❌ Solo risposte di testo per
  ora.» senza contarlo; oltre 8 al minuto per chat (`limiteRisposte`, genere `rispostaIngresso`, in memoria) → «⏳ Hai
  inviato troppi messaggi: attendi qualche minuto e riprova.»; il resto si conta e va a `RispostaTelegram`: la busta
  fuori dal cestino prima del testo (`Repo.get/2`), poi `testoMessaggio` (vuoto, 1000 code point), poi nella
  transazione della pagina chiusa → «Questa riparazione non riceve più messaggi.», di un'oreficeria → «❌ Riparazione
  non trovata.» (anche cestino e busta sparita), dieci all'ora per busta con i messaggi della pagina → «⏳ Hai già
  inviato molti messaggi nell'ultima ora: riprova più tardi.»; troppo lungo «❌ Risposta troppo lunga (N/1000),
  accorcia.» (N in code point del testo ripulito); riuscito «✅ Messaggio inviato al negozio.». La riga è del cliente,
  senza canale, la busta non letta, `repair.message_appended` e l'avviso alla chat del negozio (CLI-13) con l'attore
  `telegram`. **L'offset (id + 1) si scrive nella transazione della riga** (`dopo`); un rifiuto non scrive niente e
  l'offset lo salva il lettore come sempre. La risposta del bot cita il messaggio (`reply_parameters` con
  `message_id` e `allow_sending_without_reply: true`) e consuma i limiti delle risposte come le altre. Un errore del
  database fa fallire l'aggiornamento (si riprova, al terzo si salta).
- **Pulizia (CLI-50)** (`Pulisci` = `purge/1`, in una transazione): via le iscrizioni fermate da più di 90 giorni e i
  token scaduti (`scade_il <= adesso`); le righe Telegram dei clienti non più in coda e accodate da più di 90 giorni
  prendono l'indirizzo `cancellato`. Il lavoro del lettore la fa **prima di ogni lettura se è passata un'ora**
  (la prima subito), anche con il canale spento (`purge_due?/2`); un errore o un panico vanno nel registro col solo
  genere. Lo spegnimento automatico (trigger della 0014) e il 403 sulle iscrizioni della chat (071) c'erano già; una
  busta riaperta, tolta dal cestino o tornata al cliente non riaccende niente (`TestTelegramNonSiRiaccende`).
- **Offset vecchio (D-85, solo Go, Dubbio 1 della 073):** vedi «Bot Telegram» sopra. A sei giorni esatti vale ancora;
  un `aggiornata_il` che non si legge non decide niente; un offset non intero vale come nessuno. Senza offset Telegram
  ridà solo i non confermati. Telegram conta la settimana dall'arrivo dell'ultimo aggiornamento, il Go da quando ha
  scritto l'offset (fino a circa 24 ore di differenza): per questo sei giorni e non sette (Stefano, 14/11/2026,
  Dubbio 6 della ricevuta 075; fatto con la slice 077).
- **Risposta di `getUpdates` oltre 8 MiB (solo Go, Dubbio 7 della 073):** `richiestaPer` dà
  `errRispostaTroppoGrande` (per le altre richieste resta «non riconosciuta», come prima); il lettore rilegge subito con
  `limit: 1` e continua così (al più 100 letture) finché una lettura torna vuota, poi di nuovo senza limite. Un
  aggiornamento solo oltre 8 MiB resta l'errore «telegram:risposta non riconosciuta» di prima.
- **Mancato avviso del preventivo (D-86, solo Go):** `repair.quote_notice_not_queued` (`bag_number` salvato, `reason`
  `not_configured` o `error`) con il contesto di chi ha risposto, come `repair.message_notice_not_queued`.
- **Banco:** lo scenario `telegram-acceso` (sezione «Banco con il canale Telegram acceso») ha in più la risposta del
  negozio dalla scheda con l'avviso CLI-48, la risposta del cliente con «Rispondi» (comando `rispondi` del bot
  finto), la conferma, l'avviso alla chat del negozio (CLI-13) e il messaggio nella scheda.

## Avviso email della pagina del cliente (slice 070, CLI-39, CLI-40, CLI-41, CLI-19, D-02, D-16)

- **Dove:** dominio in `internal/buste/email_cliente.go` (= `EmailNotice` e `Workshop.EmailConsent`), pagine in
  `internal/web/email_cliente.go`, `pagine/pagina_cliente.html` (riquadro `#public-email`), `pagine/email_azione.html`
  (= `email_action`, anche la pagina di ripiego) ed `esito_pubblico.html` (= `email_outcome`, con «Torna alla tua
  riparazione»). Le buste ricevono la coda e la chiave con `ConPosta(posta, chiave)` (`buste.Posta`: `Accoda` e
  `CanaleAttivo`); in `serve` è la stessa `uscita.Coda` del lavoro in sottofondo e della pagina dei provider, e la
  chiave è `db.SottoChiave(chiave, "email")` (`mediaServe.posta`, `mediaServe.chiaveEmail` in `cmd/gestrip`).
  Nessuna migrazione: le colonne `email_cliente`, `email_confermata_il`, `email_pronta_inviata_il` ci sono dalla 0007.
- **Rotte** (faccia pubblica, `rottaPubblica`): `POST /r/{token}/email-optin` e `…/email-optout`,
  `POST /stato/{busta}/{anno}/email-optin` e `…/email-optout` (credenziale `pw` o `t`+`exp` nei campi del modulo,
  redirect con la credenziale come `legacy_page/3`), `GET`/`POST /stato/email-conferma`, `GET`/`POST
  /stato/email-disattiva` (il `t` dalla query nella GET, dal modulo nel POST) e, solo Go, `POST /stato/email-ripiego`.
  Le `/stato/email-…` hanno due segmenti: il limite ai tentativi non le conta (`famigliaDi`), come lo standalone.
- **D-16 (solo Go):** il riquadro e la richiesta solo con `EmailDisponibile(ctx, base)`: coda con l'email accesa e
  configurata (`CanaleAttivo("email")` = `uscita.EmailAttiva` per lo SMTP), chiave dei link e `indirizzo_pubblico`
  (senza non si scrivono i link dell'email, D-46). Senza: la pagina non ha il riquadro (anche nell'anteprima) e una
  richiesta (anche «Reinvia», anche senza consenso) è `ErrEmailNonDisponibile` prima di scrivere, con la frase
  «⚠️ L'invio dell'email non è al momento disponibile. Riprova più tardi.» **in cima** alla pagina (non c'è il
  riquadro dove metterla). «Disattiva», la conferma e i link nel piè funzionano anche con l'email spenta.
- **Richiesta** (= `request/5`, `resend/3`): con l'email disponibile consenso (`1`, `on`, `true` senza spazi ai bordi)
  e indirizzo (`NormalizzaEmail` = `normalize_address/1`: senza spazi ai bordi, minuscolo, al più 254 caratteri,
  `\A[^@\s]+@[^@\s]+\.[^@\s]{2,}\z` con lo spazio Unicode), poi in una transazione: busta riletta fuori dal
  cestino, `visibile` (link storico di una busta revocata = 404, busta chiusa = «Questa riparazione non riceve più
  avvisi.» in cima, link storico di una busta conto terzi = 404 con `repair.legacy_public_denied`), «Reinvia» solo
  per l'indirizzo **proprio** in attesa, il limite di 6 righe `repair.email_optin_requested` all'ora per busta (anche
  i «Reinvia»), le email in coda dell'indirizzo sostituito `failed` («Avvisi email disattivati dal destinatario»),
  le tre colonne e la riga (`party`, `oreficeria_id` su una busta conto terzi, `bag_number`, `resend`; mai
  l'indirizzo; `audit.ScriviConID` dà l'id della riga, che va nel link). Dopo il commit l'email di conferma va in
  coda: testi dell'editor `email_conferma_oggetto`/`_testo` (067), `{nome}` di chi ha il link («cliente» senza),
  `{numero}` come la D-82 (`NumeroNeiTesti`), oggetto su una riga, il piè dello standalone con il link per
  disattivare. Una coda che rifiuta o un testo salvato che non si compone (mai il predefinito): l'indirizzo resta
  in attesa, riga `repair.email_optin_not_queued` con `reason` (`not_configured`, `invalid_template`, `error`).
- **Di chi è l'indirizzo** (`richiedente` = `address_party/1`): della parte dell'ultima richiesta che non è un
  «Reinvia» (`json_extract(dati,'$.resend') = 0`), il cliente per un indirizzo importato; un'oreficeria con il suo id
  (una riga di oreficeria senza id è di nessuno). L'indirizzo dell'altra parte si disegna come nessuno e non si
  rimanda né si spegne dalla pagina (`proprio`).
- **Riquadro** (= `box/2`): `none`, `pending` con la consegna dell'email di conferma dell'ultima richiesta
  (`queued`, `accepted`, `failed`, `not_queued`; `unknown` senza richieste), `confirmed`. La riga della coda si
  trova per id: dopo `Accoda` `mandaConferma` scrive `repair.email_optin_queued` (solo Go: `bag_number`,
  `message_id`); una richiesta senza quella riga (importata) si legge come `delivery/1` ma solo fra le email con il
  link di conferma, così l'email di ripiego non cambia il riquadro (review della 070). Moduli veri con il
  CSRF della faccia pubblica, esiti nella riga `#public-email-feedback` (sessione: `InfoEmail`, `ErroreEmail`), una
  volta; redirect a `…#public-email`. Nell'anteprima i moduli non hanno `action` né token, dentro il fieldset spento.
- **Link firmati dal Go** (`firmaLink`, `leggiLink`): `base64url(dati).base64url(HMAC-SHA256)` con `dati` = scopo
  (`conf` o `stop`), busta, impronta dell'indirizzo (HMAC con la stessa chiave e il prefisso `repair email
  address:`, mai l'indirizzo) e, per la conferma, l'id della riga della richiesta, più l'istante della firma in
  millisecondi; conferma 48 ore, disattivazione 10 anni, valido fino all'istante compreso. Rinnovare la chiave del
  server (`RinnovaChiaveServer`) fa scadere tutti i link delle email. **D-02:** un `Phoenix.Token` dello standalone
  (`FormaPhoenix`: `SFMyNTY.` più due parti base64url) non si verifica mai: `ErrLinkEmailVecchio`.
- **Conferma** (= `check_confirmation/1`, `confirm/2`): la GET non scrive; il POST, una volta, `email_confermata_il` e
  `repair.email_optin_confirmed`; poi «Email confermata ✅» con il link della busta solo se ha il testo, non è revocato
  né scaduto (`linkStabile`: mai un link emesso qui). Rifiuti 410: «Link non valido o scaduto» (anche il vecchio
  Phoenix.Token: dura 48 ore e la frase dice di chiedere «Reinvia conferma»), «Link non più valido» con
  «L'indirizzo email di questa riparazione è cambiato.» (indirizzo diverso o tolto, busta nel cestino o sparita) o con
  «Per questa riparazione è stata fatta una richiesta più recente…» (una richiesta non «Reinvia» o una disattivazione
  dopo la riga del link).
- **Disattivazione:** dalla pagina (= `revoke/3`) solo l'indirizzo proprio, anche su una busta chiusa, 6 all'ora con
  `via` `page`; dal piè (= `stop/2`) la busta anche nel cestino, solo se porta ancora l'indirizzo del link (altrimenti
  lo stesso successo senza cambiare niente), `via` `footer`, 503 «Disattivazione non riuscita» se la scrittura
  fallisce. Le due svuotano le tre colonne, fanno `failed` le email in coda per l'indirizzo e scrivono
  `repair.email_optout` senza l'indirizzo (`togliEmail` = `clear/4`; «Revoca link» e «Genera nuovo link» lo fanno già
  con `via` `link`, `tagliaEmail` della 061).
- **Pagina di ripiego (D-02, solo Go):** un link di disattivazione non valido (GET o POST: un vecchio Phoenix.Token e,
  dalla 070c, ogni altro link che non si verifica) dà 200 e
  `email_azione` con il modulo «scrivi la tua email» (`#email-fallback-address`) verso `POST /stato/email-ripiego`.
  Quel POST risponde **sempre la stessa pagina** («Controlla la tua email»; con l'email spenta «Avvisi email», senza
  promettere un'email), e il lavoro parte dopo la risposta
  (`Dipendenze.Sottofondo`; in `serve` legato al `WaitGroup` dei lavori, che all'arresto lo aspetta, e un lavoro
  chiesto dopo l'inizio dell'arresto non parte), con `context.WithoutCancel` e al più 2 minuti, così né il testo né
  il tempo dicono se l'indirizzo è iscritto. Un panico del lavoro resta nel lavoro (`recover`): nel registro solo
  «lavoro del ripiego andato in panico» con il tipo del valore. Limiti: `ratelimit.RipiegoEmail`, ogni invio conta,
  5 in 15 minuti per indirizzo IP, poi 15 minuti di blocco; al più 4 lavori in corso o in attesa
  (`postiLavoriRipiego`, un semaforo): oltre, il lavoro si scarta; sempre con la stessa risposta. Il lavoro
  (`MandaLinkDisattivazione`): solo con l'email disponibile, le ultime 10 buste con `lower(trim(email_cliente))`
  uguale all'indirizzo (anche in attesa e nel cestino; un indirizzo importato con maiuscole o spazi si ricontrolla
  sull'impronta dell'indirizzo salvato e normalizzato, e il link si firma per l'indirizzo com'è salvato). Per ogni
  busta, in una transazione IMMEDIATE e **prima** dell'accodamento, i due tetti (3 all'ora per busta, 3 al giorno
  per indirizzo, contati sull'impronta con chiave) e la riga `repair.email_stop_link_sent` (`bag_number`, `party`,
  `address_digest`: l'impronta con chiave, mai l'indirizzo); poi un'email con un testo del Go (non nell'editor) e un
  link di disattivazione nuovo. Se l'indirizzo non è di chi ha il link adesso, l'email va alla parte che l'ha
  chiesto con `{nome}` «cliente» (mai il nome dell'oreficeria al cliente finale, CLI-28). Un errore va nel registro
  del server senza dati.
- **Banco:** `bench/scenari/email-cliente.json` con le righe D-16 (riquadro e redirect delle richieste) e D-02
  (pagina di ripiego) in `bench/deviazioni.json`: nel banco il Go non ha `indirizzo_pubblico` né l'email accesa,
  quindi il riquadro, la conferma e lo spegnimento riusciti li provano i test Go.
- **L'email «pronta per il ritiro» e lo stato dell'avviso nella scheda:** sezione sotto (slice 070b).

## Email «pronta per il ritiro» e avviso email nella scheda (slice 070b, CLI-42, D-16)

- **Dove:** `internal/buste/email_pronta.go` (= `EmailNotice.notify_ready/2`, `sheet/1`), chiamata da `passaStato`
  (`internal/buste/stati.go`: scheda, lista con «✓ Pronta» e il menu, pannello del QR) e da `Riapri`
  (`riapertura.go`) quando la busta arriva a «pronta» da un altro stato. **Il rientro dall'artigiano (T4.8, RIP-S-16)
  chiama `avvisaPronta` nella sua transazione** quando l'esito porta a «pronta» da un altro stato (lo standalone lo
  fa in `return_from_artisan/4`; fatto con la slice 080, `rientro.go`). Nessuna migrazione: `email_pronta_inviata_il` c'è dalla 0007, l'indice
  `messaggi_in_uscita_busta` dalla 0018.
- **Nella transazione del cambio di stato (solo Go):** lo standalone accoda dopo il commit, in una transazione sua.
  Qui `avvisaPronta(ctx, tx, …)` lavora nella transazione del cambio, dentro `SAVEPOINT email_pronta`:
  `notificaPronta` rilegge la busta in `tx`, poi link stabile (`garantisciLinkIn`, la parte di
  `garantisciLink` che lavora in una `tx` data), riga della coda (`Posta.AccodaIn`), segno
  `email_pronta_inviata_il` (con `aggiornato_il`) e `repair.email_ready_queued` (`bag_number`, `party`,
  `message_id`). Il nuovo stato e l'email si scrivono insieme o niente; un'email che non parte (testo salvato che
  non si compone, coda che rifiuta, un errore del database a metà) fa `ROLLBACK TO` il SAVEPOINT (via anche il
  link nuovo) e scrive `repair.email_ready_not_queued` (`bag_number`, `reason`: `invalid_template`,
  `not_configured`, `error`), senza togliere il nuovo stato. Solo un SAVEPOINT che non si può disfare annulla
  tutto il cambio (database rotto). Dentro la transazione niente usa il collegamento di scrittura (le letture di
  testi, nome del negozio, oreficeria e canale vanno sul collegamento di lettura).
- **Condizioni** (`ready_bag/1`, rilette in `tx`, nell'ordine dello standalone): busta fuori dal cestino, stato
  «pronta», indirizzo confermato, indirizzo della controparte (`richiedente` = `address_party/1` uguale a
  `chiTieneIlLink`: un indirizzo importato su una busta conto terzi, il cliente di una busta passata a
  un'oreficeria, l'oreficeria di una busta tornata al cliente non ricevono niente), non già detta (`giaDetto` =
  `told?/1`: il segno, a meno che l'ultima `repair.email_ready_queued` dopo l'ultima richiesta non «Reinvia» o
  disattivazione nomini una riga `failed`; un segno importato senza righe del Go, o una riga scartata dal titolare
  con D-27, è «detta»). Poi la **D-16 (solo Go):** solo con `PostaDisponibile` (canale acceso e configurato,
  chiave dei link, `indirizzo_pubblico` delle buste); senza, niente si scrive (lo standalone scrive il mancato
  invio `not_configured`) e il «pronta» dopo riprova, come lì.
- **Testi:** `email_pronta_oggetto`/`email_pronta_testo` dell'editor (067), un testo salvato rotto è un mancato invio
  (mai il predefinito), `{nome}` di chi ha il link («cliente» senza), `{numero}` come la D-82, `{link_stato}` =
  `indirizzo_pubblico + /r/<token>` del link stabile (`ensure_public_link/2`: un link scaduto o revocato si
  rinnova con `repair.public_link_issued`), oggetto su una riga, il piè con il link per disattivare.
- **Indirizzo pubblico nelle buste:** `Buste.ConIndirizzoPubblico(base)`, in `serve` da `conf.IndirizzoPubblico`
  (`dipendenzeWeb`), lo stesso della pagina del cliente; `PostaDisponibile(ctx)` = `EmailDisponibile(ctx, base)`.
- **Disattivazione e indirizzo nuovo:** come la 070 (`togliEmail`, `ritiraInCoda`): una disattivazione (pagina, piè,
  «Revoca link») o un indirizzo nuovo fanno `failed` anche l'email di pronta ancora in coda per l'indirizzo di
  prima, e le righe dell'email di pronta di prima non contano più (`ultimaPronta`).
- **Scheda** (`Scheda.Email`, `buste.EmailDellaScheda` = `sheet/1`; `internal/web/email_pronta.go`, riquadro
  `#repair-email-notice` in `scheda.html` dopo `#repair-notice`): solo con un indirizzo; indirizzo, «In attesa di
  conferma»/«Confermato»; per un indirizzo confermato della controparte, prima di ogni email di pronta e fuori da
  «pronta», «Email di pronta: partirà da sola al passaggio a «pronta», una volta.» (`#repair-email-ready-pending`)
  o, **solo Go (D-16)** con l'email non disponibile, «Email di pronta: l'email non è disponibile (Impostazioni › Provider): al passaggio a «pronta» non partirà.» (`#repair-email-ready-off`); poi `#repair-email-ready` con
  `email_ready_text/1`: «In coda dal», «Accettato dal provider il», «Fallito il … Riparte al prossimo passaggio a
  «pronta».», «non accodata: <motivo>. Riparte…», «inviata dal gestionale precedente il» (il segno importato). Solo Go: una riga tolta dalla coda dal titolare (D-27) è «Email di pronta: tolta dalla coda dal titolare.» e niente promessa (`discarded`; per `giaDetto` è detta).
  Ore del negozio (`clock.Timbro`). Lo vedono titolare e dipendenti.
- **Prove:** test di dominio con la coda vera e un provider finto, mai la rete; la transazione con il gancio di prova
  `Buste.primaDelCommit` (nil fuori dai test), un errore del database con un trigger `RAISE(ABORT)`.
- **Banco:** il Go del banco non ha l'email accesa né indirizzi confermati (D-16), quindi l'email di pronta non si
  confronta; il giro browser `whatsapp` (la 39/26 portata a «pronta» dalla scheda nelle due app) conta anche
  `repair.email_ready_queued` e `repair.email_ready_not_queued` (0 nelle due) e guarda che la scheda non abbia
  `#repair-email-notice` (`pronta.email`).

## Coda delle foto in background (slice 044b, D-58, D-59)

- **La coda vive nel browser, in IndexedDB** (base `gestrip-coda-foto`, magazzini `voci` e `file`:
  i file a parte, così un cambio di stato non riscrive la foto). Ogni foto scelta in «Nuova
  riparazione» è subito una voce, con l'utente della pagina, la scheda del browser (`sessionStorage`)
  e la chiave del modulo. «Genera busta» annota in `sessionStorage` la chiave del modulo mandato e
  aspetta al più 5 s le scritture e le cancellazioni non finite (poi quelle foto restano in memoria);
  l'avviso della busta salvata si annota in `sessionStorage` (sincrono) e poi, in una transazione, le
  voci del modulo mandato passano in attesa (o si tolgono se la chiave dell'avviso è un'altra): rifatto
  non trova più niente, quindi vale una volta. Un modulo con un'altra chiave toglie le foto scelte della
  stessa scheda, ma prima chiede sul canale se una pagina aperta tiene ancora quella chiave (una scheda
  duplicata ha lo stesso `sessionStorage`). Ogni pagina interna (quella con `#photo-queue`) manda le
  voci in attesa dell'utente della pagina, una alla volta; con più schede ne manda una sola (Web Locks
  `gestrip-coda-foto`, o un affitto in `localStorage`), le altre ridisegnano la striscia
  (BroadcastChannel). Quando una foto entra in coda si chiede `navigator.storage.persist()`. Le voci
  in attesa o rifiutate scadono dopo 14 giorni (`QUEUE_MAX_MS`, da confermare con Stefano), le scelte
  mai salvate dopo un giorno. Niente rotte nuove e niente nella cache del worker; mai `innerHTML`.
- **Utente della pagina:** il guscio interno mette `<meta name="gestrip-utente" content="<id>">`
  (`guscio.Utente`). È l'id, non un segreto; il login e le pagine pubbliche non lo hanno. Le voci di
  un altro utente non partono; con «Esci» restano.
- **Identificativo degli invii:** ogni voce ha 16 byte casuali in base64url (22 caratteri) e li
  manda in `x-upload-id` (conta la prima intestazione). `POST /repairs/{id}/photos` usa
  `buste.AllegaFotoConInvio`: un invio riuscito scrive la traccia in `invii_foto` (migrazione 0015)
  nella stessa transazione della foto (se la traccia non si scrive, niente foto: 500); un nuovo invio
  con lo stesso identificativo per la stessa busta risponde 201 con la foto già salvata, senza righe
  né audit. Se quella foto è stata poi tolta, la traccia resta senza foto (`ON DELETE SET NULL`) e la
  risposta è **201 `{"ok":true,"photo_id":null}`**: già fatto, la foto non torna, e la coda la toglie
  come salita. Ricerca e scrittura stanno sotto il lucchetto dell'archivio (un `AllegaFoto` alla
  volta), e la chiave primaria (busta, identificativo) tiene comunque. La traccia se ne va con la busta;
  la tabella è in `TabelleSoloGo` (chiavi esterne in `EsterneSoloGo`) e l'import la lascia vuota. Un
  valore malformato si ignora, come lo standalone ignora un'intestazione che non conosce, con una
  riga nel registro senza il valore.
- **Errori:** 413, 415, 422 sono definitivi come nello standalone (la foto resta nella striscia finché
  la si chiude); gli altri, 404 compreso, si riprovano. Tentativi e momento del prossimo stanno nella
  voce (valgono per ogni pagina e scheda): 5 s, 15 s, 30 s, 1 min, e dopo 5 errori di fila la coda si
  ferma fino a «Riprova». Un invio interrotto perché la pagina se ne va non conta come errore.
- **Nessuna conferma all'uscita**, tranne per le voci rimaste in memoria quando IndexedDB non c'è o
  non scrive: solo per quelle restano `beforeunload` e il giro lista ↔ «Nuova riparazione» senza
  ricaricare della 040b (`attiva()`).
- **D-59:** al più `buste.MaxFotoPerVolta` (4) foto per fonte, «Massimo 4 foto per volta.»; il tetto
  del caricamento dalla scheda è `MaxFotoPerVolta × 25 MiB + 1 MiB` (Fotocamera e Galleria sono due
  moduli con un campo ciascuno).
- **Banco:** scenari browser `sfondo` (4 foto e le pagine che cambiano a metà invio, la ricarica a
  metà invio, due buste di fila, l'altro utente, le scadenze), `schede` (scheda duplicata, due schede
  con una sola che manda) e `tentativi` (503 fisso: 5 tentativi alle loro attese, fermo anche
  cambiando pagina, «Riprova»); le differenze dallo standalone sono deviazioni D-58 e D-59 o campi
  `solo_go`. Il container del browser ha anche le credenziali sintetiche del dipendente. Gli scenari di
  una vista girano nello stesso contesto, quindi con la stessa coda (voce 31, slice 201d): una striscia
  vuota non basta (app.js la disegna dopo le sue transazioni), `schede` e `sfondo` aspettano anche la
  coda vuota in IndexedDB (`vociInCoda`), prendono l'id dalla riga della loro busta, all'inizio aspettano la
  coda vuota (`inizio.coda`) e alla fine non lasciano voci (`fine.coda`); `schede` conta solo gli invii della sua busta; `tentativi` dà il 503,
  conta e preme «Riprova» solo per la sua busta.
- **Conto alla rovescia (slice 055d, D-58):** finché i tentativi automatici continuano, la riga rossa
  ha accanto a «Riprova» «nuovo tentativo tra N s…» (`.attesa-coda`, su una riga sua), aggiornato ogni
  secondo; dopo il quinto errore di fila resta solo «Riprova». Nel banco `banco.mjs` scrive «N» al
  posto dei secondi in `salva-2.striscia` (righe D-58 di `bench/deviazioni.json`).
- **«Massimo 4 foto per pulsante»** è il testo di «Nuova riparazione» (frase e errore, slice 055d); la
  scheda resta «Massimo 4 foto per volta.».

## Testi degli errori dei campi

- Un errore di un campo si scrive con il testo che lo standalone mostra **in italiano**: i suoi
  testi scritti a mano, o quelli di Ecto come li traduce il catalogo `it` dello standalone
  (`priv/gettext/it/LC_MESSAGES/errors.po` a `go-baseline`, slice 220), parola per parola e con il
  plurale del conteggio («Troppo lungo (massimo 160 caratteri).»). Mai un msgid inglese («can't be
  blank»), mai un testo inventato. Le costanti stanno nel pacchetto del dominio
  (`buste.MsgObbligatorio`, `buste.MsgNonValido`, …) con il msgid accanto, e un test le fissa
  (`TestTestiDegliErroriDelCatalogo`).

## Numero di busta (slice 037d)

- Ogni numero di busta **scritto a mano o letto da un link** passa da `buste.NormalizzaNumero`
  (`Repair.normalize_bag_number/1` della slice 220) prima di cercare o salvare: «012/26» è «12/26».
  Chi lo legge da un modulo o da un percorso toglie prima gli spazi ai bordi, se lo standalone lo
  fa. Oggi la usano la creazione (numero e contatore) e, dalla 064, `/stato/<busta>/<anno>` con il
  poll e il messaggio (dopo il numero com'è scritto, vedi sotto); dovranno usarla, quando arrivano, la
  ricerca della home (`RepairIndex`, anche dentro il `LIKE`), la consegna all'artigiano e il lotto
  (numero scritto) e l'esclusione dell'assistente. Una busta nuova vuole un numero che, senza zeri, comincia con una cifra diversa da
  zero.
- **Non** si normalizza: i link firmati dal server sul numero com'è scritto (`/artigiano/<busta>/<anno>`,
  foto storiche `/foto` e `/thumb`). **L'import sì, una volta (D-77, slice 057):** un numero con zeri
  davanti si riscrive senza (`internal/importer/riscritture.go`), tranne quando il numero senza zeri
  è già di un'altra busta o lo darebbero due buste importate (avviso `buste/numero_senza_zeri_occupato`,
  scelta provvisoria). **Per chi porta `/stato/<busta>/<anno>`, `/artigiano/…` e le foto storiche
  `/foto/<slug>/…` e `/thumb/<slug>/…` (slug «0046_26», `get_legacy_public_repair_by_slug/1`):** la
  firma Flask (`verify_status`, `verify_artisan`, `verify_repair_photo` sullo slug) e l'impronta del
  codice (`repair_code_digest`) sono sul numero com'era nello standalone («0046/26»); dopo la D-77 la
  busta ha «46/26». La rotta trova la busta con `NormalizzaNumero` e deve verificare la firma e il
  codice con il numero **scritto nell'indirizzo**, non con quello salvato (vedi i Dubbi della 057).
  **Fatto nella 064 (`internal/buste/storica.go`):** la busta si cerca prima con il numero (o lo slug)
  **com'è scritto**, poi senza gli zeri; una busta nel cestino trovata così ferma la ricerca. Prima
  com'è: una busta rimasta «0046/26» all'import (numero senza zeri già occupato) risponde al suo link,
  mai a quello dell'altra. Firma e codice si verificano sul numero scritto **e** su quello salvato (lo
  standalone verifica su quello salvato, quindi «/stato/046/26» di una busta «46/26» si apre come lì);
  le foto della pagina si firmano con lo slug del numero scritto.
  **Ristretto nella 135 (D-120, risposta F (a)):** il numero scritto vale solo se è il numero salvato o
  **esattamente** il `numero_import` della busta (slice 134); per ogni altra busta, anche con
  `numero_import` NULL, vale solo il numero salvato, come lo standalone. Lo stesso per lo slug di
  `/foto` e `/thumb` (slug del salvato o del `numero_import`) e per il gettone Flask di
  `/artigiano/<busta>/<anno>` (e le sue foto). Così il vecchio link di una «0046/26» eliminata non apre
  la «46/26» di un altro cliente. Le foto della pagina si firmano con lo slug del numero scritto solo se
  è della busta, altrimenti con quello del salvato (come `legacy_photo_src/1`). Il cestino ferma come
  prima; i link nuovi per id (gettoni `g1.`, D-118) non guardano il numero.
- **Ricerca per numero d'etichetta (D-64, slice 052):** un testo cercato di 1-4 cifre, con o senza
  «/AA», è un numero d'etichetta (`buste.LeggiRicercaEtichetta`): trova le buste che **mostrano** quel
  numero (`RicercaEtichetta.Trova`, la stessa regola di `NumeroVisibile`: l'etichetta, o il numero
  interno solo per le buste senza etichetta), di tutti gli anni senza «/AA», e toglie ogni altro filtro
  (`Filtri.Effettivi`). Chi cerca o seleziona buste dai filtri della home passa da `Lista` o
  `Selezione`, che lo fanno già. Dalla slice 055d (Stefano 06/11/2026, risposta b alla 052) nella
  lista di una ricerca per numero una busta trovata **per il numero interno** porta sempre «⚠ senza
  QR», anche chiusa o con un codice di altro formato, con il titolo «Busta senza etichetta: trovata con
  il numero interno» (`rigaDellaLista`, `NumeroInterno`); lo «storico di questa etichetta» della scheda
  è la stessa lista. Il suggerimento sotto il campo non dice «telefono» quando il testo è un numero
  d'etichetta (`campoRicerca.Suggerimento`, e `app.js` mentre si scrive): D-63.
- **Numero visibile (D-64, slice 050):** ogni pagina, PDF o testo che **mostra** il numero di una
  busta lo prende da `buste.NumeroVisibile(codiceQR, numero)`: «0045/26» con un'etichetta
  `RIP-AAAA-NNNN` (esattamente la forma di `CodiceEtichetta` dopo `NormalizzaCodice`, vedi sotto), altrimenti
  «N. 45/26». Il numero interno resta il dato di registro, link, ordine e ricerca tecnica. Oggi la
  usano la lista della home, la scansione (052), la scheda e «Busta 0045/26 salvata» (053), i PDF e
  la pagina della firma (058); i testi per il cliente e la pagina del cliente usano invece
  `buste.NumeroNeiTesti`, senza «N.» (D-82, estesa alla pagina del cliente con la 074c). Il
  «#» va davanti solo nei titoli (della scheda, «Busta #0045/26»; della pagina della firma, «Firma
  busta #0045/26» e «✍️ Consegna busta #0045/26»), nella lista («#0045/26») e nei PDF dove lo
  standalone scrive «#N/AA» (il numero grande dell'etichetta 76×127 e di ogni scheda del report), e
  solo con un'etichetta: mai davanti a «N. 45/26», e non nei messaggi («Busta 0045/26 salvata»),
  negli avvisi, nei campi («0045/26»), sulla ricevuta («Busta 0045/26») e sotto «N° BUSTA» della
  scheda PDF («0045/26»), che nello standalone non l'hanno.
- **Numero visibile nei PDF e nella firma (D-64, slice 058):** i dati dei documenti
  (`DatiRicevuta`, `DatiEtichetta`, `DatiSchedaPDF`, `SchedaReport`, `PaginaFirma`) portano
  `Visibile` (`buste.Mostrato`, da `NumeroMostrato` sul codice salvato, letto nella stessa query);
  `Mostrato.Titolo()` mette il «#» solo davanti a un'etichetta. `Numero` resta il numero interno: nome
  del file (`ricevuta-45-26.pdf`, `etichetta_busta_45_26.pdf`, `busta_45_26.pdf`), titolo del
  lavoro di stampa CUPS e `bag_number` delle righe d'audit (`repair.receipt_generated`,
  `label_generated`, `label_printed`, `sheet_generated`, `report_generated`), come lo standalone. Il
  QR dell'etichetta 76×127 non cambia (`ValoreQR`: il codice salvato com'è, o il numero interno senza
  codice). Le etichette QR 57×32 scrivono già «0045/26» dalla 045 (è il numero dell'etichetta, non
  di una busta). Sull'etichetta 76×127 «N. 1000/26» e oltre non sta nei 46 mm accanto al QR e va a
  capo dopo «N.», come farebbe Chromium; le due righe stanno nell'altezza del QR.
- **Etichetta scritta (D-64, slice 053):** il campo «Etichetta (0045/26)» di «Nuova riparazione» e
  della modifica passa da `buste.EtichettaScritta(testo, anno)`, con `anno` quello della data di
  accettazione (`AnnoDiAccettazione`): il codice intero letto resta (spazi ai bordi tolti), un numero
  nelle forme di `LeggiRicercaEtichetta` diventa `CodiceEtichetta` (l'anno scritto vince), ogni altro
  testo resta com'è (dalla 055d con gli spazi ai bordi tolti). Il numero interno di una busta nuova lo assegna sempre il contatore: nessun
  modulo manda più `bag_number`, e quello di un invio vecchio o forgiato si ignora (risposta 8).
  Le gemelle (stesso codice, fuori dal cestino) le legge `righeConCodice`, la stessa query della
  scansione: la creazione avvisa una volta solo per le **aperte** (`GemelleAperte`), dopo tutti gli
  altri errori; la scheda le mostra in `Scheda.Gemelle`. Gemelle e scansione confrontano i codici
  normalizzati da tutte e due le parti (`NormalizzaCodice`, slice 055d; lo standalone toglie gli
  spazi solo al codice letto). Nella modifica il campo mostra «0045/26» (`EtichettaNelModulo`) solo
  se, rimandato così, ridà esattamente il codice salvato.
- **Codice normalizzato (D-64, slice 055d, Stefano 06/11/2026, risposte 1 e 2 alla 053):**
  `buste.NormalizzaCodice` è il codice come si salva e si confronta in ogni lettura (modulo,
  scansione, ricerca, gemelle, numero visibile): spazi ai bordi sempre tolti; «rip-» minuscolo e gli
  spazi **accanto ai trattini** tolti solo se così il codice diventa esattamente un'etichetta
  («rip-2026- 0045» → «RIP-2026-0045»); ogni altro codice resta com'è dentro («ABC 12», «RIP 2026
  0045», «4 5»). `EtichettaScritta` toglie anche gli spazi accanto alla barra di un numero scritto
  («0045 / 26»). La modifica normalizza anche un codice rimandato uguale al salvato, ma senza leggerlo
  come numero scritto («45» importato resta «45»). I dati già salvati non si riscrivono: la
  normalizzazione vale alla lettura, e alla prossima modifica della busta. **Tranne all'import (D-76,
  slice 057):** un codice che `NormalizzaCodice` cambia (spazi ai bordi, «rip-» minuscolo, spazi
  accanto ai trattini di un'etichetta) si riscrive normalizzato, con l'avviso
  `buste/codice_qr_normalizzato`; un codice di soli spazi resta com'è.
- **Forma non riconosciuta (D-64, slice 055d):** un codice da salvare che somiglia a un'etichetta
  senza esserlo (`SembraEtichetta`: comincia con «RIP», o è un numero di al più 6 cifre con o senza
  anno in un'altra forma: «45/2026», «0045-26», «#45», «00045», «4 5») avvisa una volta in «Nuova
  riparazione» e nella modifica (`*FormaNonRiconosciuta`, campo nascosto `forma_avvisata` come
  `gemelle_avvisate`); rimandato uguale salva com'è. Viene dopo gli errori dei campi e prima delle
  gemelle; nella modifica solo per un testo cambiato.
- **Contatore rimasto indietro (rischio della 053, rimedio della 055a, Stefano 06/11/2026):** senza
  «N° Busta» il numero di una busta nuova lo dà solo `sequenze_buste`. Se il contatore di un anno è
  dietro a un numero già usato (un dato vecchio o scritto a mano nel database), l'INSERT della busta
  trova il numero occupato. Allora `Crea`, nella stessa transazione (un UNIQUE fallito in SQLite
  annulla solo l'istruzione: `TestVincoloUnicoAnnullaSoloLIstruzione`), porta il contatore al massimo
  dei numeri dell'anno (`riallineaContatore` in `internal/buste/contatore.go`) e riprova **una
  volta** con il numero dopo. Il massimo guarda tutte le buste dell'anno, **cestino compreso** (l'indice
  unico lo copre), e legge i numeri in modo largo (`numeroDellAnno`): spazi ai bordi tolti, zeri
  davanti ignorati («0045/26» vale 45), al più cinque cifre e le due cifre dell'anno; ogni altra forma
  («45/2026», «A45/26», «123456/26») non conta. Il contatore non scende mai (`MAX`). Riga d'audit
  `bag_sequence.realigned`, risorsa `bag_sequence`, id l'anno, dati `year`, `previous` (il valore di
  prima della creazione, 0 per un anno senza riga), `new` (il massimo) e `bag_number_taken` (il numero
  trovato occupato); solo del Go. Se anche il secondo tentativo trova il numero occupato (o il numero
  dopo il massimo supera le cinque cifre) resta «Numero busta già esistente.» e la transazione annulla
  tutto, riallineamento compreso. Un numero scritto (`Accettazione.Numero`, solo dal dominio) già usato
  resta rifiutato senza riallineamento.

## Date della busta (slice 055a, D-71, D-72)

- **D-71:** la data di accettazione (`data_accettazione`, `repair[accepted_on]`) si chiama **«Data
  ricezione»** dappertutto la veda l'utente: scheda («Dati riparazione» e modulo della modifica),
  «Nuova riparazione» (era «Data accettazione»), scheda PDF (era «Data accettazione») e report (era
  «Data riparazione»). Resta precompilata con oggi e modificabile; i dati e i nomi dei campi non
  cambiano. **Dalla slice 056 (Stefano, 07/11/2026) vale anche per il filtro e la pillola della
  home:** nel cassetto la scelta «Filtra il periodo per data di» dice «Ricezione» (era
  «Accettazione»; il valore resta `accettazione`) e la pillola «📅 Ricezione: … → …» (era «📅
  Accettazione: …»). Non cambiano: le etichette «Data da» e «Data a», il 📅 senza etichetta del
  pannello QR, la ricevuta per il cliente («ACCETTATA»).
- **D-72:** nella scheda «Registrata il» (il `creato_il` della busta) si vede solo quando il suo giorno
  **in negozio** (`clock.DataDi`, Roma) è diverso dalla data di ricezione; altrimenti la riga non c'è.
- **Date nei PDF (verificate con la slice 058):** la D-71 vale nella scheda PDF («DATA RICEZIONE») e
  nel report («DATA RICEZIONE»); la ricevuta tiene «ACCETTATA» (Stefano, 07/11/2026) e l'etichetta
  76×127 non ha la data di ricezione. Nessun PDF dello standalone stampa «Registrata il», quindi la
  D-72 nei PDF non ha niente da togliere. I formati sono quelli dello standalone: ricevuta
  AAAA-MM-GG (ACCETTATA e PREVISTA, `escape(date)`), scheda PDF e report gg/mm/aaaa
  (`Clock.format`), etichetta 76×127 gg/mm/aaaa per la data di stampa e AAAA-MM-GG per «Scad.:» (vedi
  i Dubbi della 058).
- **Nel banco:** due normalizzatori in `tools/banco/confronto.go`. `D-71` cambia nello standalone la
  riga `<dt>Data</dt>`, l'etichetta del campo `repair_accepted_on` («Data», «Data accettazione») e,
  nel testo dei PDF, «DATA ACCETTAZIONE» e «DATA RIPARAZIONE» in «Data ricezione»/«DATA RICEZIONE».
  `D-72` toglie dalla scheda dello standalone la riga «Registrata il» dello stesso giorno della data.
  Li usano `scheda` (`D-64+D-71+D-72`, con l'attesa «05/01/2026 10:00» ora assente), `nuova`,
  `scheda-pdf`, `etichetta-scheda-dipendente`, `report`, `report-dipendente` e `report-filtri`
  (`D-71`); le attese dei PDF dicono «DATA RICEZIONE». Dalla slice 056 `D-71` cambia anche, nella
  home dello standalone, la scelta `<option value="accettazione">Accettazione</option>` e la pillola
  «📅 Accettazione: »: tutti i passi di `home-filtri` hanno `D-64+D-71` (il testo intero del menu
  del periodo si confronta a ogni passo) e le attese dicono «📅 Ricezione:» (anche la riga D-69 del
  passo 53 in `bench/deviazioni.json`).

## Deviazioni annotate (06/11/2026; D-75 fatta con la 055d)

- **D-73 (RIP-S-43): fatta con la 058.** Sull'etichetta 76×127 «Consegna:» diventa «All'artigiano:»
  (`stampe.EtichettaDataArtigiano`); la data resta quella di stampa e «Scad.:» resta. Nel banco il
  normalizzatore `D-73` cambia «Consegna: gg/mm/aaaa» del testo del PDF dello standalone (i passi
  delle etichette hanno `D-64+D-73`), e `lettura.PosizioniEtichetta` riconosce la riga della data
  nelle due forme.
- **D-75 (RIP-S-38, slice 055d, Stefano 06/11/2026, punto 4 della 049): fatta.** Dopo la firma di
  una scheda Compro Oro il messaggio è «Firma registrata: pratica chiusa.» al posto di «Firma
  registrata: riparazione consegnata.» dello standalone (che resta per le riparazioni). Lo sceglie
  `messaggioFirma` rileggendo la busta appena firmata. Il banco non la vede: gli scenari `firma` e
  `firma-riquadro` firmano solo riparazioni.
- **D-74 (T4.6):** dopo ogni invio WhatsApp la pagina torna alla home da sola, per tutti i link e
  pulsanti wa.me (avviso di pronta, preventivo, link al cliente, pannello QR, oreficerie, artigiani).
  Con JavaScript GestRip apre WhatsApp e porta la propria scheda alla home con i filtri di prima;
  l'audit e «già avvisata» si salvano prima di lasciare la pagina. Senza JavaScript resta come oggi.
  **Fatta con la 066 per il popup «📲 Avvisa cliente»** (scheda, lista, dopo «Rispondi»; vedi «Rotte») e con
  la **068 per «↗ Apri WhatsApp» del pannello del QR** dopo «✅ Valutata»: con la **083 per i solleciti agli
  artigiani** («📱 WhatsApp sollecito», «👥 Scegli contatto») e con la **091 per «Apri WhatsApp» e «👥 Scegli
  contatto» del lotto inviato** (`data-wa-lista`) e con la **093 per il reinvio del lotto** (moduli
  `data-avviso-invio`: la riga si registra al tocco); gli altri punti wa.me non ci sono ancora nel Go e la prendono con
  le loro slice.

## Decisioni di Stefano del 07/11/2026 (registrate con la slice 056)

Le risposte ai Dubbi delle slice 053, 055 e 055d. Prima di ognuna è stato guardato lo standalone a
`go-baseline` (`302439d`): una D-xx solo dove il Go farà diverso da lui.

- **D-76 (RIP-H-22, import; slice 057, fatta).** All'import dallo standalone, una volta sola, i codici QR
  salvati con spazi ai bordi o con «rip-» minuscolo si riscrivono nella forma normalizzata
  (`buste.NormalizzaCodice`), con un avviso nel report d'import. Lo standalone salva il codice
  come è scritto (`qr_code` è testo libero, `Repair.blank_qr?/1` toglie gli spazi solo per dire
  «vuoto») e l'import di oggi lo copia uguale. Va con la lettura del QR che già confronta anche il
  codice salvato normalizzato (slice 055d, versione (a) confermata da Stefano il 07/11/2026).
- **D-77 (RIP-H-30, numero di busta, import; slice 057, fatta).** All'import i numeri interni vecchi con
  zeri davanti («0046/26») si riscrivono senza zeri («46/26»), con un avviso nel report d'import. Lo
  standalone tiene il numero importato com'era (`@bag_number_format` accetta gli zeri, solo il
  numero scritto a mano li perde con `normalize_bag_number/1`) e il suo indice unico confronta il
  testo esatto, quindi lì «0046/26» e «46/26» possono stare insieme. È il difetto 1 di
  `docs/domande-aperte.md` («Difetti in lista»). Cosa fare quando il numero senza zeri è già di
  un'altra busta: la 057 non lo riscrive e lo dice in un avviso a parte del report
  (`buste/numero_senza_zeri_occupato`). **Scelta definitiva** (Stefano, 09/11/2026; registrata con
  la 060).
- **Come si fanno D-76 e D-77 (slice 057):** `internal/importer/riscritture.go`, dopo la copia di tutte
  le tabelle e nella stessa transazione, prima i numeri e poi i codici. Il report ha un avviso per
  riscrittura (`buste/numero_senza_zeri`, `buste/numero_senza_zeri_occupato`,
  `buste/codice_qr_normalizzato`) con quante buste (`righe`) e quali (`buste`: id, numero interno,
  il numero di prima o quello occupato), mai il codice né un dato del cliente; `aggiornato_il` non si
  tocca.
- **D-78 (RIP-H-28, lettore con la fotocamera): fatta con la 059.** La finestra della fotocamera ha una
  linea di mira. Lo standalone non la disegna (`qr_scanner.js`: video, riga di stato, «🔄 Cambia
  fotocamera», «Chiudi»). Il Go ne ha una dalla slice 055 (`.gs-lettore-mira`, riga rossa a metà
  del video, Dubbio 2 della 055); la 059 la rende un po' più visibile (3 px con un bordo scuro, stesso
  comportamento: non cambia la lettura), la mostra solo sopra un video acceso (`s.mira`, nascosta senza
  fotocamera) e la mette nel manuale (capitolo 06) e nella schermata
  `06-fotocamera-telefono.png`. Il banco non la confronta: è dentro la finestra.
- **D-79 (RIP-H-03, RIP-H-12, segno «⚠ senza QR»): fatta con la 059, estesa con la 060.** «⚠ senza QR» anche sulle buste
  con un QR di altro formato (per esempio «SINT-QR-0045»), cioè senza un'etichetta `RIP-…`. Lo
  standalone marca solo le buste aperte senza nessun codice (`Repair.missing_qr?/1`). Nel Go, dalla
  059, il riquadro della lista porta il segno anche sulla busta **aperta** con un codice che non è
  un'etichetta (`buste.QRAltroFormato`: non vuoto e non `EtichettaDi`, quindi anche «RIP-2026-45»),
  con il titolo «Busta senza etichetta RIP: il suo QR è di un altro formato» (`rigaHome.AltroFormato`);
  la busta senza codice tiene «Busta senza codice QR: aggiungilo dalla scheda». Nella ricerca per
  numero d'etichetta resta la regola della 055d: ogni busta trovata per il numero interno ha il segno,
  anche chiusa, con «Busta senza etichetta: trovata con il numero interno» (vince sulle altre due).
  **Estesa con la 060** (Stefano, 09/11/2026, Dubbi 1 e 3 della 059): anche il riquadro «⚠ Senza QR»
  in alto, il filtro `senza_qr` e la sua pillola contano le buste aperte con un QR di altro formato,
  oltre a quelle senza codice (lo standalone: solo queste, `missing_qr_query/1`). In SQL la forma
  dell'etichetta non si riscrive: `senzaQRSQL` chiama la funzione Go `gestrip_senza_etichetta`
  (`internal/buste/senza_qr_sql.go`, registrata nel driver SQLite: `EtichettaDi` sul codice). Anche
  la scheda porta «⚠ senza QR» accanto al titolo su quelle buste, con il titolo «Busta senza etichetta
  RIP: il suo QR è di un altro formato» (`datiScheda.AltroFormato`). Nel banco: 291 righe D-79 in
  `bench/deviazioni.json` (108 della 059; 183 della 060: il riquadro «⚠ Senza QR» e le liste dei
  filtri `senza_qr` dei dati importati), generate dalle inattese di un giro e controllate una per una;
  le attese di quei campi sono uscite dagli scenari (il banco non ammette righe sulle attese).
- **Senza D (come lo standalone), fatte con la slice 059:**
  - il lettore a pistola con un codice che non è di nessuna busta suona i due bip gravi del
    fallimento (RIP-H-27). Nello standalone la pistola scrive nel campo «Cerca per QR busta» e lo
    scanner suona il fallimento; nel Go, con il campo unico (D-63), era una ricerca scritta senza
    suono. La regola (Dubbio 1 della 055): dal POST del campo unico un testo con la forma esatta di
    un'etichetta (`buste.EtichettaDi`: anche minuscolo o con gli spazi che `NormalizzaCodice` toglie)
    per cui la ricerca scritta non trova nessuna busta disegna la lista con `#repair-search-outcome`
    (`data-qr-esito="ko"`, `esitoRicercaScritta` in `cerca.go`); `app.js` la mette al posto della
    pagina e suona `suonoQR.suona(false)`, quindi con lo sblocco nel tocco su 📷, l'interruttore
    `gs-qr-sound` e la vibrazione della 055. Un nome, un numero, un «RIP-2026-45» o un'etichetta che
    la ricerca testuale trova restano muti; senza JavaScript non suona niente;
  - il 📷 accanto a «Etichetta» («Nuova riparazione» e modifica) apre la fotocamera, come lo
    standalone (`#repair-qr-code-scan`, slice 193 dello standalone), senza il ripiego della 053 che
    metteva il cursore nel campo al tocco (Dubbio 3 della 055). Dalla 059, solo quando la fotocamera
    non si apre (contesto non sicuro, browser senza fotocamera, `getUserMedia` rifiutato: nessuna
    fotocamera o permesso negato) la finestra dice il messaggio come nella home e, chiusa con «Chiudi» o
    Esc (`chiudiDaUtente`), rimette il cursore nel campo per la pistola (`senzaFotocamera`,
    `s.ripiego`). Lo standalone non sposta il cursore: è un'estensione della D-63 (Stefano,
    09/11/2026; Dubbio 2 della 059).
- **Nota, senza D:** i segnaposto delle opzioni di stampa (slice 055d) si rivedono alla T5.5, con la
  stampante MUNBYN vera. L'indirizzo della pagina non cambia con una ricerca scritta (slice 055,
  Dubbio 4), come oggi.

## Decisioni di Stefano del 09/11/2026 (registrate con la slice 060)

Le risposte ai Dubbi delle slice 056–059.

- **D-80 (RIP-S-42, RIP-S-43: ricevuta ed etichetta 76×127; slice 060, fatta).** Sulla ricevuta le
  date di «ACCETTATA» e di «PREVISTA», e sull'etichetta 76×127 quella di «Scad.:», sono gg/mm/aaaa
  («05/09/2026»). Lo standalone le scrive AAAA-MM-GG (`receipt.ex`, `bag_label.ex`: la data com'è nel
  database). Un testo scritto al posto della data («fine mese», «Da concordare») resta com'è. Nel Go:
  `DatiRicevuta.Accettata` e `DatiRicevuta.Prevista`, `DatiEtichetta.Scadenza` con
  `dataGiornoMeseAnno` (`internal/buste`). Nel banco: normalizzatore `D-80` (`tools/banco/confronto.go`,
  solo una data AAAA-MM-GG subito dopo «ACCETTATA», «PREVISTA» o «Scad.:») sui passi PDF di
  `ricevuta`, `ricevuta-dipendente` (`D-64+D-80`), `etichetta` e delle etichette di
  `etichetta-scheda-dipendente` (`D-64+D-73+D-80`).
- **«✓ Consegnata» senza JavaScript chiede conferma (slice 060, fatta; riserva della D-70).** Senza
  JavaScript il pulsante manda il modulo senza `conferma=1` e il server risponde con la pagina
  `conferma_consegna` (`#quick-delivered-confirm`: la frase della conferma col numero visibile, «Sì»
  che rimanda il modulo con `conferma=1`, «Annulla» verso la lista), come il pannello del QR; niente
  si scrive. Con JavaScript resta `data-confirm`: dopo «OK» `app.js` mette `conferma=1` nel campo
  `data-conferma-js` e il server non chiede di nuovo. Su una busta che non è pronta o non c'è, la lista
  con «Transizione non consentita.». Lo standalone non ha il caso (è un evento LiveView).
- **«Cambia stato» (slice 060, fatta, senza D):** il pulsante del menu dello stato senza JavaScript si
  chiama «Cambia stato» (era «Cambia»). Lo standalone non ha il pulsante.
- **D-77, numero senza zeri già di un'altra busta:** non si riscrive e c'è un avviso a parte nel
  report; la scelta è definitiva (vedi la riga D-77).
- **Galleria della home, una riga d'audit per visita** (`repair.staff_gallery_viewed`, slice 057):
  è un'estensione della D-68, non una D nuova.
- **Il cursore che torna nel campo «Etichetta»** quando la fotocamera non si apre (slice 059): è
  un'estensione della D-63.
- **I messaggi della fotocamera** (quelli inglesi del browser, come lo standalone) si tradurranno più
  avanti, in una slice di rifinitura.
- **I nomi dei file** dei PDF e il titolo del lavoro di stampa restano sul numero interno
  (`ricevuta-45-26.pdf`, con dentro «Busta 0045/26»), come lo standalone.

## Decisioni di Stefano del 10/11/2026 (registrate con la slice 067)

Le risposte ai Dubbi delle slice 062, 064, 065 e 066 («ok a tutto» alle raccomandazioni, tramite il
coordinatore).

- **D-81 (CLI-09, RIP-S-22: revoca del rifiuto; slice 067, fatta).** La revoca del rifiuto, che riporta una
  busta `annullata` a `preventivo`, non chiede il motivo (come lo standalone), ma scrive nello storico
  della busta la riga del cambio di stato `repair.status_changed`. Lo standalone non la scrive: lo
  stato è solo nei dati di `quote.*` (Dubbio 2 della 062). L'approvazione resta com'è. Nel Go:
  `RevocaRisposta` legge lo stato di prima nella sua transazione e, se l'UPDATE lo ha cambiato, scrive dopo
  `quote.rejection_revoked` anche `repair.status_changed` con `{"status": "preventivo"}` (i dati dei cambi
  di `passaStato`), nella stessa transazione. Una revoca su una busta già in preventivo e la revoca
  dell'approvazione non la scrivono. Il banco non passa di lì (nessuno scenario revoca un rifiuto): nessuna
  riga di deviazione.
- **D-82 (CLI-33: `{numero}` nei testi per il cliente; slice 067, fatta).** Nei testi dei messaggi per il
  cliente o per l'oreficeria (WhatsApp, e poi email e Telegram) il segnaposto `{numero}` è il numero
  visibile della D-64 **senza** l'«N.» davanti: una busta senza etichetta è «45/26», non «N. 45/26»;
  con l'etichetta resta «0045/26». Le pagine del negozio (la scheda, le stampe) non cambiano; dal 13/11/2026
  (Stefano) **anche la pagina del cliente** (`/r/`, `/stato`, l'anteprima del negozio) mostra il numero senza
  «N.», nel riquadro scuro come ovunque (estensione fatta con la 074c: `PaginaCliente.Numero` da
  `NumeroNeiTesti`; lo standalone scrive il numero interno, quindi su una busta senza etichetta la pagina del Go
  è uguale e restano le righe D-64 delle buste con l'etichetta). Nel Go:
  `buste.NumeroNeiTesti` (accanto a `NumeroVisibile`), usato da `ApriAvviso` per i segnaposto; il popup
  («Busta N. 45/26») resta D-64. Nel banco il livello HTTP non vede i testi (il popup dello standalone è un
  evento LiveView), quindi nessun normalizzatore `D-82` in `confronto.go`; nel livello browser
  `leggiPopup` scrive «N» al posto del numero anche senza «N.» (come fa per la D-64).
- **D-46 estesa ai testi con `{link}` (slice 066-067): fatta con la 067.** Senza `indirizzo_pubblico` un
  testo che contiene `{link}` (o `{telegram_optin}`) non parte, e la pagina dice cosa configurare, con la
  stessa frase della D-46. Nel Go: il popup ha la riga `#notice-link-missing` e, all'«Invia», si ridisegna con
  il testo e «Messaggio non inviato: manca «indirizzo_pubblico = https://host[:porta]» in <file>, poi riavvia
  gestrip serve con «…».» (`ErrSenzaIndirizzoPubblico`, prima di emettere il link: niente scritto). Nel banco
  il Go non ha `indirizzo_pubblico`: gli scenari mandano testi senza link e la riga non si confronta.
  **Porta del lotto (slice 091):** «📤 Chiudi e invia» senza `indirizzo_pubblico`, con `{link}` nel testo del lotto
  («Avviso lotto pronte oreficeria») o in quello delle buste («Avviso oreficeria»), ridisegna la pagina del lotto con
  «Lotto non inviato: manca «indirizzo_pubblico = https://host[:porta]» in <file>, poi riavvia gestrip serve con «…».
  Niente è partito.» (prima di ogni scrittura: il lotto resta aperto). Con i due testi senza `{link}` il lotto parte, e
  «Link pubblico» del riquadro (come «Questo lotto è partito il …» riaprendo la pagina) mostra il solo percorso
  relativo `/lotto/<gettone>`. Lo scenario browser `lotti-invio` salva per questo i due testi senza `{link}`.
- **Numero del link storico (slice 064, si tiene):** la credenziale di `/stato` vale sul numero
  scritto nel link o su quello salvato.
- **Numero di prima della D-77:** va salvato all'import prima della T4.11 (cancellazioni
  definitive), così un vecchio link «0046/26» non apre mai la busta di un'altra. È un prerequisito
  della T4.11 nel PIANO.
- **Segreto Flask di almeno 16 byte:** lo controlla il coordinatore al cutover.
- **Informativa privacy:** resta uguale allo standalone fino al cutover; prima del cutover si riscrive
  tutta con un testo deciso da Stefano (nota della T5 nel PIANO).
- **Senza JavaScript «Invia» va diretto a `wa.me`** (Dubbio 1 della 066): confermato.
- **`{telegram_optin}` è nei testi WhatsApp del negozio:** il segnaposto va gestito bene già nella
  T4.6 (il link porta a `/r/<token>/telegram`, che a canale spento risponde come lo standalone, mai un
  404 su un link valido) e si completa con la T4.7.
- **Inventario, CLI-17 e CLI-28:** testo corretto, sulla pagina storica di una busta conto terzi
  nessuna foto (come il codice dello standalone e il Go).

## Decisioni di Stefano dell'11/11/2026 (risposte ai Dubbi di 067, 068, 069, 069b)

«Ok a tutto» alle raccomandazioni, tramite il coordinatore. Le cose da fare entrano nelle prossime slice
dentro il tetto: la **069c** (rifiniture) e la **070** (email lato cliente, chiude la T4.6).

- **D-83 (CLI-43: nome del mittente delle email; fatta con la 069c).** Il nome del mittente si codifica
  sempre (RFC 2047, «=?utf-8?B?…?=») quando non è «semplice» (`@plain_name` dello standalone: lettere ASCII,
  cifre, spazio, punto, apostrofo, trattino): una virgola, delle virgolette, `<`, `>` o altri segni non
  devono mai cambiare l'indirizzo o il nome mostrato. **Differenza voluta** dallo
  standalone, che passa senza codifica un nome tutto ASCII (Dubbio 4 della 069). Nel Go: `intestazioneMittente`
  usa `parolaSempreCodificata` per il nome non semplice; l'oggetto resta su `parolaCodificata`.
- **Prova «subito» a email spenta (Dubbio 2 della 069b; fatta con la 069c).** «Invia prova» manda il
  messaggio al mittente stesso dentro la richiesta, senza passare dalla coda, anche con l'invio delle email
  spento: serve a controllare i dati del server prima di accendere. Nel Go: `Coda.MandaProva` (al posto di
  `AccodaProva`), audit `outgoing.test_sent` senza dati sensibili.
- **Lista delle email da guardare (Dubbi 3 e 4 della 069b; fatta con la 069c):** mostra il numero di busta (D-64, come
  nelle altre pagine, se la riga ne ha una); con l'email accesa ma la configurazione non più usabile la pagina dice «acceso ma non
  configurato». Nel Go: «Busta …» con `buste.NumeroVisibile` e la riga `#smtp-switch-unusable`.
- **Popup senza `indirizzo_pubblico` (Dubbio 2 della 067; fatta con la 069c):** la riga del popup aggiunge «Togli {link}
  dal testo per mandarlo senza link.». Nel Go: in fondo a `f.linkMancante`.
- **A capo `\r\n` (Dubbio 3 della 067; fatta con la 069c):** si completa la normalizzazione a `\n` in tutti i moduli
  interni senza JavaScript dove manca; la pagina pubblica resta com'è (come lo standalone, Dubbio 1 della 068).
  Nel Go: le sei caselle interne avevano già `aCapoUnix` dalla 067/068; la 069c aggiunge il controllo
  `TestCaselleDiPiuRigheNormalizzate` su tutte le `<textarea>` delle pagine.
- **Si tengono come sono:** configurazione SMTP nel database; accensione solo con la revisione (D-27); coda
  sempre attiva; oggetto senza limite di lunghezza; blocco dell'accensione con qualunque email in coda;
  «Scarta» che cancella la riga; «Ripristina predefinito» senza conferma; popup a pagina intera; frase
  «avviso non registrato: manca …»; doppio «Valutata» senza secondo avviso.
- **Più avanti:** l'anteprima dal vivo dell'editor dei testi in una slice di rifinitura dopo la T4.6; i
  testi solo del Go (pannello, popup, accensione e revisione delle email) li rivede il coordinatore con le
  schermate del manuale: per ora restano.

## Decisioni di Stefano del 12/11/2026 (risposte ai Dubbi di 069c, 070, 070b)

«Ok a tutto» alle raccomandazioni, tramite il coordinatore; le cose da fare sono nella **070c**.

- **D-02 estesa: ripiego per ogni link di disattivazione non valido (Dubbio 9 della 070; fatta con la 070c).**
  `GET` e `POST /stato/email-disattiva` con un link che non si verifica (inventato, senza `t`, della vecchia app
  Flask con `?e=`, firmato con una chiave di prima del rinnovo, oltre al vecchio `Phoenix.Token`) aprono la pagina
  di ripiego «scrivi la tua email»; lo standalone risponde 410 «Link non valido». Il link di conferma vecchio o non
  valido resta il 410 (Dubbio 3 della 070). Nel Go: il ramo `default` di `disattivaEmail` e `disattivaEmailPost`
  è `mostraRipiego`; nel banco le righe D-02 dei passi 10 e 11 di `email-cliente`.
- **Ripiego a email spenta (Dubbio 10 della 070; fatta con la 070c):** le frasi non promettono un'email; testo
  neutro provvisorio («…per chiedere di disattivarli.», pulsante «Invia richiesta», risposta «Al momento il negozio
  non manda email…», perché a email spenta il lavoro del ripiego non manda niente). Quello definitivo, e gli altri
  testi solo Go, li prepara il coordinatore con il manuale. Nel Go: `msgRipiegoSpenta`, `titoloRipiegoSpentaOK`,
  `msgRipiegoSpentaOK`, scelti con `emailAccesa` (stato di tutto il negozio, non dell'indirizzo).
- **Compro oro (Dubbio 4 della 070b; fatta con la 070c):** la scheda di una busta compro oro non promette «partirà da
  sola» né dice «non partirà», perché quelle buste a «pronta» non arrivano. Lo standalone la promette.
- **Si tengono come sono:** lo scarto dalla coda (D-27) conta come email di pronta «già detta» (Dubbio 3 della 070b);
  le raccomandazioni 1–5 della 069c; `{telegram_optin}` nella frase del popup va con la T4.7.
- **Banco con l'email accesa:** una seconda istanza Go con l'email accesa e un SMTP `.invalid`, se costa poco;
  dove metterla lo decide la sessione del porting.
- **Via:** T4.7 (Telegram) → T4.8 (Artigiani); finita la T4.8 ci si ferma.

## Decisioni di Stefano del 13/11/2026 (risposte ai Dubbi di 072, 073, 074)

Via del coordinatore del 13/11: «ok a tutto» alle raccomandazioni delle ricevute 072, 073 e 074. In particolare:
- **074b prima della 075:** banco con il canale Telegram acceso (Bot API finto nella rete interna), con il piano
  della ricevuta 074. **Fatta con la 074b** (sezione «Banco con il canale Telegram acceso»).
- **«📲 Avvisa cliente» anche su Telegram** (come lo standalone, slice 145): una slice piccola dopo la 075.
- **Mancato avviso del preventivo alla chat del negozio:** sì alla riga d'audit `repair.quote_notice_not_queued`,
  solo nel Go (una D nuova, numerata dalla slice che la fa), con lo stesso motivo di `repair.message_notice_not_queued`.
- **Con la 075:** l'offset vecchio dopo una settimana di silenzio e la rilettura con `limit: 1` quando la risposta di
  `getUpdates` supera gli 8 MiB (Dubbi 1 e 7 della 073).
- **Testi del popup** («Notifiche Telegram ai clienti spente…» e gli altri solo Go): si rivedono con il manuale.
- **Si tengono come sono:** canale disponibile con i due interruttori e l'indirizzo pubblico (072, 074), seconda
  serratura del nome del bot, «Disattiva» senza limite, `/privacy` senza indirizzo pubblico con la risposta fissa,
  limiti sull'ora del sistema, numero D-82 nei testi Telegram, popup di un'ora nella memoria del server.
- **Cutover** (le note le tiene il coordinatore nel promemoria): spegnere lo standalone prima di accendere «Invio
  Telegram» nel Go; accenderlo subito dopo la revisione D-27.

Risposte del 13/11 ai Dubbi ancora aperti di 055–063 (via del coordinatore): ok alle raccomandazioni mandate il 12/11,
con queste scelte, da fare in una slice piccola dentro il tetto:
- **Date della pagina del cliente** (`/r/<token>` e `/stato`): gg/mm/aaaa come i PDF della D-80, non AAAA-MM-GG dello
  standalone (Dubbio 1 della 061; D nuova, numerata dalla slice che la fa). **Fatta con la 074c: D-84** (sotto).
- **Numero della busta senza «N.» anche sulla pagina del cliente:** il cliente legge «45/26» ovunque, come nei
  messaggi della D-82 (Dubbio 2 della 061; D nuova o estensione della D-82, da scegliere nella slice). **Fatta con
  la 074c, come estensione della D-82** (vedi la riga D-82).
- **D-84 (CLI-01, CLI-16, CLI-27: date della pagina del cliente; fatta con la 074c).** Sulla pagina del cliente
  (`/r/<token>`, la pagina storica `/stato/<busta>/<anno>` e l'anteprima del negozio) «Accettata», «Consegna
  prevista», «Pronta dal» e «Consegnata» sono gg/mm/aaaa («05/11/2026»), come i PDF della D-80; lo standalone le
  scrive AAAA-MM-GG, com'è nel database. Un testo scritto al posto della data di consegna («fine mese») resta
  com'è. Le altre date che il cliente vede (risposta al preventivo, ore della conversazione) erano già
  gg/mm/aaaa hh:mm (`Clock.stamp/1`, come lo standalone). Nel Go: `paginaDove` (`internal/buste/pagina_cliente.go`)
  con `dataGiornoMeseAnno`. Nel banco: normalizzatore `D-84` (`tools/banco/confronto.go`, solo una data
  AAAA-MM-GG da sola nel `<dd>` di quelle quattro righe) sui passi di `pagina-cliente` (0-2), `anteprima-cliente`
  e `anteprima-cliente-dipendente` (3-8) che confrontano `.space-y-7@1/dl`.
- **Banner d'emergenza** sulle pagine pubbliche (Dubbio 5 della 061): si decide al cutover; la nota la tiene il
  coordinatore nel promemoria.

Risposte del 13/11 ai Dubbi della 071 (via del coordinatore): ok a tutte le raccomandazioni. Si tengono i due
interruttori Telegram (il lettore legge solo con tutti e due accesi), la prova subito senza coda, la descrizione di
Telegram nell'errore salvato (senza token, tagliata a 500), l'audit di «Notifiche Telegram ai clienti» anche a stato
invariato; il banco con i canali accesi è la 074b; i testi solo Go si rivedono con il manuale. **Reset della password
via Telegram (ACC-13):** una slice piccola dopo la T4.7, insieme all'email del reset (fatta con la 174).

**Ordine al prossimo via:** slice piccola della pagina del cliente (date e numero, sopra; fatta con la 074c), poi 074b, poi 075.

## Decisioni di Stefano del 14/11/2026 (risposte ai Dubbi di 075 e 076)

Via del coordinatore del 14/11, «ok a tutto» di Stefano:
- **075, Dubbio 6:** il lettore del bot dimentica l'offset dopo **6 giorni** senza scriverlo, non 7 (Telegram conta la
  settimana dall'arrivo dell'ultimo aggiornamento, il Go da quando ha scritto l'offset). Aggiornare la D-85 e i testi
  collegati nella prima slice utile. **Fatto con la slice 077** (`offsetDimenticato`, test e testi).
- **075, Dubbio 7:** una busta tornata da un'oreficeria a un cliente diretto riapre le risposte Telegram della vecchia
  chat, come lo standalone. Nessuna modifica.
- **076, Dubbio 3: eccezione alla D-02 solo per gli artigiani.** Il Go accetta anche i link Phoenix.Token
  `/artigiano/:repair_id?t=` dello standalone, verificati con il suo segreto, oltre ai vecchi link Flask (ART-26): i
  link già mandati agli artigiani non si rompono. D nuova (**D-87**) nell'inventario; si fa con la slice dei link
  pubblici dell'artigiano (084 nel piano della 076). Per conferma e disiscrizione email la D-02 resta com'è.
- **076, Dubbio 5:** con l'eccezione l'elenco delle buste da rimandare agli artigiani non serve; niente promemoria.
- **076, Dubbio 6 (banco s076p, `crea.campo-nome`): D-88.** Dopo un «+ Aggiungi» riuscito nell'anagrafica degli
  artigiani il Go svuota il modulo, come vuole il codice dello standalone (`assign` di un modulo nuovo); nello
  standalone il nome scritto resta nel campo per un effetto di LiveView (il valore del server resta `nil`, nessuna
  differenza mandata), salvo subito dopo un rifiuto. Così un secondo tocco non dà il falso «Esiste già un artigiano…».
  Fatta con la slice 076 (il Go già svuotava); nel banco due righe D-88 di livello browser in `bench/deviazioni.json`.

## Decisioni di Stefano del 15/11/2026 (risposte ai Dubbi di 077, 078, 079 e 080)

Via del coordinatore del 15/11, «ok a tutto» di Stefano: tutto resta com'è, come raccomandato nelle ricevute (la
riga «Deciso da Stefano il 15/11/2026» sotto ogni dubbio, registrata con la slice 081). I punti della 078 e della 080
non sono deviazioni. Tre deviazioni nuove, numerate dal coordinatore nell'inventario privato:
- **D-89 (ART-08, ART-09; slice 077 e 079).** Il numero scritto o la scansione nella consegna all'artigiano che vale per
  più buste (con la D-64 il numero scritto è quello dell'etichetta): il Go tiene solo le buste aggiungibili, poi l'anno
  in corso, e se ne resta più d'una rifiuta con «Più buste corrispondono a «X»: scrivi il numero con l'anno o usa il
  QR.» senza aggiungere niente, anche con la pistola nel caso «numero interno contro etichetta»; lo standalone cerca il
  numero interno, che è unico. L'alternativa (la busta senza etichetta per la forma «N/AA») solo se il caso capita in
  negozio. Nessuna riga nel banco: nessuno scenario scrive un numero che vale per più buste.
- **D-90 (ART-09; slice 079).** Mentre lo scanner della consegna è aperto il Go mostra esito e conto nella finestra e
  rilegge la lista sotto solo alla chiusura; lo standalone (LiveView) la ridisegna a ogni scansione. Nessuna riga nel
  banco: `sessioni-consegna` confronta la lista dopo la chiusura, dove le due app sono uguali.
- **D-91 (ART-08; slice 079).** Nel Go «Aggiungi» del campo «Numero busta» ricarica la pagina e la pistola resta muta;
  nello standalone, dopo un tocco su 📷, anche l'aggiunta dal campo suona. Nessuna riga nel banco: il suono non si
  confronta.
- **D-92 (RIP-H-30, RIP-H-31; slice 082; Stefano 15/11/2026).** Una busta nuova prende il numero dell'anno della sua
  data di accettazione. Lo standalone precompila «N° Busta» con il prossimo numero dell'anno in corso
  (`peek_next_bag_number/0`) e usa l'anno della data solo a campo vuoto (`accepted_on_year/1`); il Go, che per la
  D-64 non ha il campo, usa sempre l'anno della data. Nessuna riga nel banco: gli scenari scrivono nello standalone un
  numero del 2025 (`numeroDel2025`).

## Decisioni di Stefano del 17/11/2026 (risposte ai Dubbi della 091)

Via del coordinatore del 17/11, tutto approvato:
- **D-99 (ORE-10; slice 091).** Nel rifiuto dell'invio del lotto per una busta il Go nomina il numero visibile della busta
  (D-64): «Busta #0045/26: non è più pronta. Niente è partito.» («N. 45/26» senza etichetta), anche per una busta letta
  dal cestino; lo standalone scrive l'id interno («Busta #137: …»). `RifiutoMembro.Numero`, `rifiutoMembro` in
  `internal/buste/lotto_invio.go`. Nel banco `lotti-invio` scrive «#ID» per l'id e «#N» per il numero: due righe D-99 in
  `bench/deviazioni.json` (campo `rifiuto.errore`, PC e telefono).
- **D-46 estesa anche all'invio del lotto (ORE-10):** decisa; vedi il punto della D-46 estesa (porta del lotto).
- **Conferma senza JavaScript prima dell'invio del lotto:** non per la v1, fra le idee per dopo (PIANO, «Idee per
  l'interfaccia»).
- **D-100 (ORE-16, CLI foto, ART foto; slice 092, Stefano 17/11/2026).** Se la riga `repair.public_photo_viewed` non si
  scrive, le foto di `/r/`, `/artigiano/` e `/lotto/` rispondono la pagina d'errore 500 senza byte, invece del 404 «Foto
  non disponibile» dello standalone: nessuna foto esce senza la sua riga. Per `/r/` (062) e `/artigiano/` (084) il Go
  faceva già così senza una D: omissione sanata. Nessuna riga nel banco: il caso non si provoca da HTTP.
- **D-245 (voci 12 e 25, slice 245, 27/12/2026).** Nei gestori delle foto (`letturaNonRiuscita` in `internal/web/foto.go`) una
  richiesta annullata dal browser non lascia una riga ERROR nel registro; ogni altro errore sì, con il tipo dell'errore e mai il
  suo testo. La risposta non cambia: resta il 500 della D-100. Le pagine no (voce 62).
- **D-246 (voce 62, slice 248, 28/12/2026).** La regola della D-245 vale anche per le immagini del negozio (logo e icone) e per
  l'immagine della firma: annullata dal browser, nessuna riga ERROR. I guasti veri restano ERROR, con il tipo dell'errore; per la firma
  non c'è più il testo dell'errore nel registro. Le risposte non cambiano: 500 per il negozio, 404 per la firma, che non esce mai senza la sua
  riga d'audit.
- **D-247 (voce 56, slice 250, 28/12/2026).** L'aiutante degli aggiornamenti rende durevole la cancellazione di `richiesta.json` (un
  solo fsync della cartella) prima di verifica, installazione, `current`, database e servizio; la pulizia delle temporanee resta
  prima (la potatura no, dalla 274). Se fallisce solo l'fsync: niente scambio e «fallito» con il motivo. Per il torna-indietro l'esito porta l'aggiornamento di
  riferimento, così si può riprovare; dopo «rientrato» o «rientro-in-corso» non si scrive niente (D-225).
- **D-248 (CLI-34, slice 252, 28/12/2026).** Nel link WhatsApp un numero di esattamente 10 cifre che comincia per 39 e ha la terza cifra
  diversa da 0, scritto senza «+» né «00», è un cellulare senza prefisso: si mette +39. Il Go si stacca dallo standalone, che prendeva
  quel 39 per il prefisso e apriva un numero sbagliato. Un 390 di 10 cifre resta com'era, perché può essere 39 più un fisso.
- **D-250 (voce 56, slice 253, 28/12/2026).** `gestrip aggiorna` e `gestrip torna-indietro`, quando l'aiutante non risponde in tempo,
  chiudono il giornale, tolgono `richiesta.json` e poi fanno un solo fsync della cartella, anche se il file era già sparito. Se la rimozione
  fallisce, niente fsync; se fallisce l'fsync, il motivo si aggiunge al messaggio. L'uscita resta 3. È la D-247 dal lato del comando.
- **D-253 (voce 62, slice 257, 28/12/2026).** La regola della D-245 vale per tutte le letture delle pagine e dei PDF approvate (131 righe) e per
  la ricerca con il QR: annullate dal browser, nessuna riga ERROR. Un guasto o una scadenza sono sempre ERROR, anche uniti all'annullamento,
  con tipo e codici e mai il testo dell'errore. Vale anche per le letture che scrivono la loro riga d'audit e per la pagina pubblica del
  lotto, che può chiuderlo: annullate a metà, la transazione torna indietro. Le risposte non cambiano.
- **D-252 (voce 9a, slice 256, 28/12/2026).** La chiavetta dei backup e i dati devono stare su dischi fisici noti e tutti diversi. Il programma
  risale in `/sys` da partizioni, LVM, LUKS, RAID e btrfs; un disco in comune, o un disco che non si riesce a trovare, è un rifiuto che dice
  quale lato e perché. Loop, zram e FUSE sono rifiutati, tranne `fuseblk` (NTFS) quando il numero del dispositivo porta a un disco vero.
  NVMe in multipath solo se via PCIe. Un secondo disco interno passa. `-cartella` e la regola della cifratura non cambiano.
- **D-258 (voce 62, slice 263, 28/12/2026).** La regola della D-253 vale anche per il documento di cortesia (via il testo dell'errore), cinque
  letture che prima non lasciavano righe, la conferma dell'email dal link (solo il GET), le etichette prima della stampa, il reinvio del
  lotto, due riletture (pannello QR, avvisi Telegram), dettato e trascrizione. Una scadenza del servizio AI è ERROR; gli altri suoi
  rifiuti restano solo nel registro attività. Nel registro mai testo dettato, trascritto, risposta dell'AI o testo dell'errore.
- **D-257 (slice 262, 28/12/2026).** `THIRD_PARTY_NOTICES` riporta anche il PATENTS di libwebp 1.6.0, copiato dal repo ufficiale e controllato con
  l'impronta. Le licenze che accompagnano llama.cpp si decidono con la 231: il file non promette più una cartella `licenses/` che oggi non c'è.
- **D-260 (voce 56, slice 264, 28/12/2026).** La prenotazione della notte, di un aggiornamento o di un ritorno, parte dalla prima volta che a Roma sono
  le 23:00 dopo che è stata fatta; fatta alle 23:00 o dopo parte la sera dopo, come dice la pagina. Prima `gestrip notte` esce con 0 e non scrive
  niente, anche lanciato a mano. Se risulta fatta più di un giorno dopo adesso decade, con il
  motivo nella pagina. Rifatta mentre `gestrip notte` parte (byte diversi sotto il lucchetto): in quel giro niente, vale dal giro dopo.
- **D-259 (voce 56, slice 264, 28/12/2026).** Senza il lucchetto della cartella dei download `gestrip notte` non scrive mai una prenotazione
  attiva, né dell'aggiornamento né del ritorno: chi ha il lucchetto può toglierla in quel momento, e riscriverla la farebbe ripartire la notte
  dopo. Un file sparito in una lettura è «nessuna prenotazione». Con la cartella dei download non vera (un collegamento) decade anche il ritorno,
  con il motivo nella pagina: non passa da sola; gli errori di disco o permessi sì. Prezzo: a lucchetto occupato il motivo è solo nel giornale di systemd.
- **D-251 (voce 56, slice 254, 28/12/2026).** Solo torna-indietro, nell'aiutante: se la pulizia delle temporanee non riesce si legge `current` e si
  controlla il riferimento prima di scrivere «fallito», che così si può riprovare. Con `current` illeggibile il «fallito» resta senza
  riferimento. Dopo «rientrato» o «rientro-in-corso» con lo stesso riferimento non si scrive niente, anche senza `current` (D-225).
- **D-249 (voce 56, slice 255, 28/12/2026).** L'aiutante non esegue una richiesta con l'id dell'ultimo scambio registrato in stato.json, con
  qualunque esito, anche di transizione: la toglie, non riscrive lo stato e lascia il motivo nel giornale di systemd. Il confronto viene prima
  di ogni «fallito». Con lo stato assente si va avanti come prima. **Con lo stato illeggibile, anche riprovando, no** (cambiata dalla
  D-271, slice 274): la richiesta si toglie, non si esegue e non si scrive niente, perché un «dati-in-movimento» potrebbe tornare leggibile
  e un esito lo coprirebbe, e perché non si sa nemmeno se la richiesta è già stata eseguita.
- **D-263 (slice 267 e 268, 28/12/2026).** Il modo demo vuole due chiavi: `demo = si` in `apparecchio.conf` e il segno del negozio finto nel database
  (`db.SegnoNegozioFinto`). Con una sola `serve` non parte, prima di aprire o migrare; un segno rimasto nel `-wal` lo trova un secondo controllo prima
  delle migrazioni. Acceso, `serve` spegne quello che spegne la copia isolata (stessi punti, `spento`) e in più stampanti, assistente e sidecar; la
  faccia pubblica resta aperta. In `internal/web/demo.go`: `scrittureInDemo` elenca ogni POST (permesso o chiuso), `lettureConEffetti` i GET che
  scrivono e `lettureSenzaEffetti` gli altri; **una rotta non elencata è chiusa**, GET compresi, e fa cadere una prova. Le chiuse danno 403 prima di
  corpo, sessione, database e limite della faccia pubblica. I link WhatsApp si compongono
  solo con `indirizzoWaMe`/`senzaNumero`. Oltre il freno degli accessi passa solo la password giusta del dipendente; le verifiche
  insieme sono al più quattro (due sotto il freno, due oltre) con dieci richieste in attesa per coda, poi 429. Un accesso annullato rende i posti.
  I testi sono in `demo_testi.go`, il foglio della fascia in `demo.css` (a parte: `app.css` e il suo indirizzo non cambiano).
- **D-267 (slice 270, 29/12/2026).** La demo sul server. Con `demo = si` è obbligatoria `demo_ricambio` (ore intere, 1h-24h), unica fonte della durata: la
  leggono i testi e `tools/demo-ricambio`; il timer scatta ogni due minuti e non la contiene. Solo in demo: 200 sessioni aperte al più
  (`ConTettoSessioni`) e 20.000 righe di visita nel registro delle azioni (`audit.LimitaVisite`); le modifiche si scrivono sempre. **Una lettura nuova che scrive una
  riga d'audit va aggiunta a `internal/audit/visite.go`**, se no `TestDemoTettoDelleVisite` cade. Il ricambio cancella, crea e rinomina solo `negozio/`, `nuovo/` e
  `butta/` dentro `/var/lib/gestrip-demo`, mai da root, e si rifiuta davanti a un database senza il segno. A disco pieno si toglie prima il vecchio. Moduli
  fino a 64 KB. La demo non parte se il divieto di uscita non funziona (`demo-ricambio rete`: UDP ed `EPERM`, perché un TCP rifiutato scade e basta). File in
  `deploy/demo/`, mai sulla macchina di un negozio; prova con systemd in CI (`GESTRIP_PROVA_DEMO=1`).
- **D-261 (slice 265, 28/12/2026).** Prenotare e annullare per la notte, aggiornamento o ritorno: se il cambio del file o il commit dell'audit non
  riesce si rimettono i byte di prima; se non riesce neanche quello, o il suo fsync, la pagina dice che lo stato non è sicuro e va riletta. L'ora si
  legge una volta, con il lucchetto dei download e quello di scrittura del database in mano, e vale per il file, l'audit e la conferma. Se alla
  conferma le 23:00 di quella sera sono già passate la pagina non promette «stasera»: dice che può partire stasera o domani sera.
- **D-255 (voce 63, slice 260, 28/12/2026).** Il programma dell'estrazione dai dettati che non c'è sul disco (anche un collegamento rotto o una cartella
  che manca) non ferma più `serve`: il motore locale resta configurato e «giù», mai tolto, così il testo dei dettati non passa all'AI esterna. Il
  titolare ha un avviso nelle pagine finché il motore non è pronto; la causa è nel registro. Il candidato resta severo, e restano i rifiuti per
  permessi, chiavi sconosciute, percorso relativo, file non eseguibile e porte.
- **D-264 e D-266 (slice 269, 28/12/2026, voci 55 e 56).** Un aggiornamento o un ritorno interrotto si chiude da solo in due casi: l'esito finale era già in
  `stato.json`, oppure il database non è mai stato toccato. Nel secondo `serve` chiede («riprendi», una volta per accensione: `ripresa.json` con id e
  boot_id) e l'aiutante certifica con `fallito-prima`, tenendo il lucchetto dell'aggiornamento; il giornale lo chiude sempre `serve`. Ogni dubbio è un
  rifiuto. Perché il quadro sia sicuro la versione nuova non parte mai con un cambio di `current` non durevole (`ErrScambioNonDurevole`), e con
  un'operazione senza esito `serve` parte solo se è la versione di `current`.
- **D-269 (slice 272 per la parte A, 29/12/2026, voce 55).** Con il database già rimesso (ritorno, torna-indietro, rientro) nessuna versione si avvia se il cambio
  di `current` non è durevole: un secondo fsync, poi «fallito» che comincia con `InizioCurrentIncerto`. Non si annulla, perché il database dell'altra versione è già da
  parte. Un secondo fsync riuscito può mentire: `NotaDisco` resta nell'esito e nel giornale. La parte B2 è la voce della slice 276, la C
  quella della 280.
- **D-269 parte B1 e D-271 (slice 274, 29/12/2026, voce 70).** Prima di spostare un database l'aiutante scrive, durevole, «dati-in-movimento» e ferma di nuovo il servizio
  (`annunciaLoSpostamento`, una sola per ritorno, torna-indietro e rientro). Finché c'è non parte nessuna versione; gli esiti che ne autorizzano una si scrivono solo con `current`
  durevole. Rimasto lì, aggiornamento, torna-indietro e import si rifiutano (`scambio.DatiInMovimento`) finché il giornale o il suo storico non dicono «risolta a mano» per quello
  stesso id. Ogni comando che apre il database della macchina deve prendere prima i lucchetti e guardare il giornale (quelli delle voci 75 e 76 dalla slice 283).
- **D-269 parte B2 e D-275 (slice 276, 29/12/2026).** Un ritorno (automatico o torna-indietro) interrotto con il database di prima già rimesso lo finisce l'aiutante alla
  prima accensione (`quadroRimesso` e `finisciIlRitorno`, `internal/scambio/ripresa_ritorno_linux.go`): segno del tentativo, fermata, i due lucchetti, `current` durevole,
  «ritorno-in-corso», avvio e controllo, «ritornato», riavvio. Il riavvio serve solo a far chiudere il giornale a `serve`. Un dubbio prima di toccare `current` è un rifiuto e il
  servizio si riaccende, mai con la versione corrente incerta; dopo è «fallito» con il servizio fermo. Se la versione di prima risponde già non si tocca niente. La ripresa
  della 269 non ferma il servizio: può trovarlo acceso, se è morto solo il comando. Restano al tecnico le rinomine a metà, il rientro e un torna-indietro
  «dati-in-movimento» con `current` già sulla versione di prima: sul disco è uguale a un rientro appena annunciato. Le frasi stanno in
  `cmd/gestrip/frasi_ripresa.go`.
- **D-269 parte C e D-280 (slice 280, 29/12/2026).** Un aggiornamento interrotto con la versione nuova già corrente e il database non spostato lo finisce l'aiutante
  (`quadroInProva` e `finisciLaProva`, `internal/scambio/ripresa_prova_linux.go`), con i passi e i lucchetti della 276. **Nessun esito:** riavvia la nuova e la controlla; se risponde
  è «riuscito» e nessun dato si sposta. **«Dati-in-movimento» e niente spostato:** finisce il ritorno senza riavviarla, se il database non è stato scritto dopo quell'esito.
  Finire si può sempre; **tornare indietro solo con il permesso**, valutato prima di ogni riavvio della nuova e, negato una volta, negato per sempre: segno di quell'operazione,
  versione nuova mai aperta (`prova-aperta.json`, scritto da `serve` prima di `apriFacce`: può solo vietare), accensione del PC diversa, ora non nel futuro, database scritto al più 20 minuti dopo quell'ora, copia di prima ancora quella del segno, versione di prima installata. Il segno è `prova.json` (di root, accanto a `ripresa.json`): l'aiutante lo
  scrive prima di cambiare `current`, e la ripresa prima di ogni riavvio. Tre riavvii interrotti, poi si torna indietro o ci si ferma. Un segnale mentre la ripresa aspetta una versione non lascia
  un esito; durante le rinomine aspetta che siano finite.
  **Prima di scrivere «i dati ci sono tutti»** `serve` controlla il database (`db.Integro`: `quick_check` in sola lettura, al più 60 s, in `riprendiAllAvvio`); se non è «ok» chiude con la frase di sempre e lo scrive nel registro.
- **D-285 (slice 283, 30/12/2026, voci 72 e 74).** Anche il giro in avanti dice a `serve` chi può partire. «**cambio-in-corso**», durevole prima di toccare `current`: nessuna
  versione parte, quindi fra la rinomina di `current` e il suo fsync nessuno può migrare il database. «**prova-in-corso**», solo con `current` durevole sulla nuova: parte solo lei. Se il
  primo non si scrive è «fallito-prima» e non cambia niente; se non si scrive il secondo si fa il ritorno intero con la copia, perché lo stato può dirlo lo stesso e la nuova essere già
  partita. Sono transizioni senza `dati_nuovi`: `aggiorna` aspetta. **Dopo un blackout:** «cambio-in-corso» con `current` sulla partenza è «database mai toccato» (`quadroIntatto`); tutti e due
  con `current` sulla nuova sono la prova della 280 (`quadroInProva`), con lo stesso conto dei tentativi e lo stesso permesso di tornare; «prova-in-corso» con `current` sulla partenza non
  dovrebbe esistere e resta fermo. `finisciLaProva`, a servizio fermo e con `current` durevole, riscrive «cambio-in-corso» prima di prendere i lucchetti (mai sopra «dati-in-movimento»):
  mentre decide non parte nessuno, nemmeno a tentativi finiti; «prova-in-corso» torna solo prima di ogni riavvio della nuova. Quindi «cambio-in-corso» vuol dire solo «non parte nessuno», e
  «database mai toccato» vale solo con `current` sulla partenza. Una versione di prima della 283 leggerebbe lo stato come illeggibile: da
  nuova non parte e l'aiutante torna indietro; non capita, perché `Ammissibile` accetta solo versioni più nuove di quella dell'aiutante. Una nuova avviata da un aiutante di prima della 283
  non trova esiti e parte come prima.
  **`serve` parte solo se è la versione di `current`**, sul database della macchina, anche a giornale chiuso o senza giornale (`versioneFuoriPosto`). `current` che manca: parte con una riga negli avvisi, ma
  mai con un'operazione senza esito. `current` che non si legge: non parte. Lanciare a mano da `releases/` una versione diversa sui dati del negozio non si può più. Nel ritorno, un segnale durante il
  controllo della versione di prima **ferma** il servizio prima di scrivere «fallito»; poi lo riaccende `dopoIlFallito`.
  Se la fermata riesce e il comando di sicuro non aspetta più, «fallito» lascerebbe il negozio fermo: resta «ritorno-in-corso», il servizio si riaccende e chiede la ripresa (276). La cartella della macchina si riconosce anche
  da un collegamento (`èLaCartellaDellaMacchina`); per `giornale risolvi` conta solo lei, per il resto anche il nome `gestrip.db`.
  **Che cosa copre:** gli avvii con `systemctl`, che l'aiutante ferma con l'unità, e quelli a mano che arrivano ai controlli dopo il cambio. **Non copre** un `serve` a mano, fuori dall'unità, che i controlli
  li ha già passati (chiuso con la D-287).
- **D-286 (slice 284, 30/12/2026, parte della voce 86).** `-db` passa da `percorsoDelDatabase` appena letti gli argomenti, in tutti i comandi che ce l'hanno: assoluto e ripulito, così giornale,
  lucchetti e segreti sono nella cartella del file che si apre. Un relativo parte dalla cartella corrente vera (`unix.Getwd`), non da `PWD`. Vuoto o una cartella: uscita 2 con il motivo, anche per
  `gestrip giornale`, che prima con «cartella/» funzionava e con «cartella» rispondeva «niente in sospeso» guardando la cartella sopra. Un comando nuovo con `-db` deve passare di lì
  (`comandiConDb` nelle prove). La cartella di `restore` e i percorsi di `import` usano la stessa base (`percorsoAssoluto`): dallo stesso posto scelgono la stessa
  cartella di `serve`. `esporta-dettati` toglie dagli errori il percorso del database, che adesso è sempre intero (`senzaPercorso`).
- **D-287 (slice 285, 30/12/2026, voce 87).** `.lucchetto-serve` nella cartella dei dati. `serve` lo prende **condiviso** subito prima di `db.Apri` e lo tiene finché vive; con il lucchetto in
  mano rifà i controlli su giornale e versione, perché può essere rimasto sospeso per tutto un aggiornamento. Condiviso, così un `serve` a mano dimenticato non impedisce al servizio di partire.
  L'aiutante lo prende **esclusivo** dopo la fermata (`fermaPerIDati`) e lo lascia prima di ogni avvio (`avviaServizio`, l'unico modo di avviare). Occupato alla prima fermata: «fallito-prima» con
  `aggiorna.MotivoAltroServe`, e `gestrip notte` rimette la prenotazione (`rimettiSeAltroServe`). Occupato più avanti (ritorno automatico, rientro): «fallito», niente spostato, pagina di blocco;
  nelle riprese un rifiuto. **Nessuna eccezione alla D-280 per questo caso** (coordinatore, 30/12/2026): per arrivarci bisogna lanciare `serve` da un terminale in quei minuti.
  L'aiutante non crea mai il file: lo creano `serve`, `aggiorna`, `torna-indietro` e la richiesta di ripresa. Se manca rifiuta, perché non sa se un altro `serve` c'è. La pagina di blocco non lo tiene.
  Root non lo crea nella cartella di un altro utente: il servizio non potrebbe più aprirlo.
- **D-288 (slice 286, 30/12/2026, voce 84).** La scelta della 283 per un segnale durante il controllo della versione di prima sta in una funzione sola, `lasciaAllaRipresa`, usata dal ritorno
  automatico e dal torna-indietro. Fermata riuscita e comando di sicuro morto: nessun esito, resta «ritorno-in-corso», il servizio si riaccende e la ripresa (`finisciIlRitorno`, non cambiata)
  arriva a «ritornato», se la versione di prima ha almeno la 276: una più vecchia non sa chiederla. Fermata non riuscita, comando vivo o non si sa: «fallito». Il rientro resta com'era: nessuna ripresa lo finisce (voce 89).
- **D-289 (slice 287, 30/12/2026, voci 78, 79 e 82).** `posa.sh` alla fine chiede `/healthz` (con `/dev/tcp` di bash: curl può mancare) ogni secondo per al più 60 secondi. Smette solo con
  «ok»; se no decide l'ultima risposta avuta, perché «unavailable» lo dà sia la pagina di blocco sia un `serve` non ancora pronto. Esce con 0 anche con GestRip fermo: la posa è riuscita.
  Le prove usano `POSA_SALUTE` e `POSA_ATTESA`. Nelle figure `fissaOra` mette la stessa data ovunque: dove due date devono essere diverse la ricetta corregge la seconda (`storico-lotto`).
  `banco manuale` con un'istanza che non si chiama `man` cambia le figure con le email di prova: il nome dell'istanza finisce lì dentro.
- **D-280, voce 77 (slice 281, 29/12/2026).** Il PC che si spegne o si riavvia mentre l'aiutante aspetta una versione vale come un blackout: `siSpegne` chiede a systemd
  (`systemctl is-system-running` = «stopping»; esce con 1, conta il testo) e, se è così, non si scrive nessun esito e non si avvia niente. Si chiede quando arriva un segnale **e** quando la versione
  aspettata risulta fallita, perché systemd può averla fermata prima. Se non si sa vale il comportamento di sempre. Il rientro e i passi prima del cambio di `current` non cambiano.
- **D-298 (slice 292, 30/12/2026, voce 64).** `apparecchio.Configurazione.Assente`: il file di configurazione che manca non è più uguale a uno vuoto. `serve` senza
  `-senza-volume-cifrato` mostra la pagina di blocco (dopo il giornale, prima di `controllaDemo` e del database), o esce con un errore se l'aiutante aspetta proprio questa versione. Solo la chiusura di una ripresa già finita legge il database
  prima di questo controllo. **Ogni
  prova che lancia `serve` come in negozio deve dargli un file**, anche vuoto. L'aiutante root resta com'era: senza file il canale è stabile. `posa.sh` lo scrive solo se `current` non c'è ancora.
- **D-274 (slice 277, 29/12/2026).** Con il giornale «interrotta», «fallita senza ritorno» o illeggibile `serve` non esce: tiene aperte le due facce con la pagina di
  blocco (`cmd/gestrip/pagina_blocco.go`, `web.PagineDiBlocco`), 503 a tutto, `/healthz` compreso. Quindi **«servizio attivo» non vuol dire più «GestRip lavora»**: conta solo
  `/healthz` 200 «ok». Non apre il database, non prende lucchetti e non scrive. Ogni 5 secondi confronta i byte di `giornale.json` e `stato.json` con quelli letti prima
  della ripresa: se cambiano, e comunque ogni 10 minuti (`sguardiDelBlocco`), esce con errore e systemd riavvia dopo 30 secondi. Mai `giornale.Leggi` in quel giro: prova i lucchetti. Con «in corso», la versione fuori
  posto, la demo, la configurazione illeggibile o una ripresa da ritentare (`daRifare`) esce come prima. Chi rimette a posto qualcosa senza cambiare quei due file
  (`current`, il database) aspetta quei 10 minuti o riavvia il servizio. Parole approvate: C-137, D-277.
- **D-279 (slice 278, 29/12/2026).** Dopo un «fallito» che lascia il servizio fermo l'aiutante lo riaccende (`dopoIlFallito` in `internal/scambio/flusso.go`), così si vede la
  pagina di blocco. Un punto solo, alla fine del giro e della ripresa: i rami non riaccendono da sé, e le fermate e gli avvii di un giro passano da `g.ferma` e `g.avvia`, che
  tengono il conto. Mai con l'esito non scritto, non durevole o sparito dallo stato, la fermata non riuscita, `current` incerto o illeggibile (`riaccendi`). Lo stato non si riscrive dopo: la pagina lo guarda.
  **Dopo «fallito» `serve` non è sempre bloccato:** se il ritorno automatico è finito e la versione di prima non risponde, `gestrip aggiorna` chiude «fallita con ritorno pulito» e
  la versione di prima parte davvero, come dopo un riavvio del PC. «Servizio fermo» nei messaggi di `stato.json` vale per quando si scrivono. Chi tocca i file ferma prima l'aiutante e il servizio e
  risolve per ultimo: dopo la risoluzione GestRip riparte da solo.
- **Registro dell'ultima richiesta (slice 274, D-271).** `/var/lib/gestrip-scambio/ultima-richiesta.json`, di root: `id`, `fase` e `motivo` (`internal/scambio/registro.go`).
  «cominciata» si scrive, durevole, prima di toccare qualunque cosa per quella richiesta, potatura compresa. «rifiutata» solo quando l'aiutante non ha toccato
  niente e non può scriverlo nello stato (stato illeggibile, o `dati-in-movimento` di un'altra operazione): `aggiorna` e `torna-indietro` chiudono
  subito «fallita con ritorno pulito», se `current` è ancora sulla partenza e lo stato non ha mai parlato di quell'id; se no aspettano la scadenza. **Un id
  che è già nel registro non si esegue più**, e da «cominciata» non si passa mai a «rifiutata». Un registro che non si legge si riscrive «cominciata» con l'id della richiesta,
  che non si esegue (se il suo comando aspetta; se no resta com'è): il comando aspetta la scadenza, la richiesta dopo passa. La ripresa della 269 non lo guarda e non lo scrive.
- **D-265 e D-268 (slice 271, 29/12/2026, voce 66).** Gli archivi di backup fatti fra un aggiornamento e il suo ritorno perdono la riga in `verifiche_backup`
  e la rotazione non li toglieva mai. Il lavoro notturno, prima del suo primo giro, ne copia le righe da **tutti** i database messi da parte nella tabella
  `archivi_solo_rotazione` (0032): mai una colonna in `verifiche_backup`, perché chi sblocca le cancellazioni (D-11) o sceglie i 7 + 4 (D-114) non deve vederle.
  Il database messo da parte non si apre: se ne apre una copia temporanea con il suo `-wal`. `Ruota` e `ruota` tolgono un archivio di quelli solo se
  sono passati 90 giorni dal ritorno, `verifiche_backup` non ha righe con quel percorso, e percorso, byte e SHA-256 ricalcolato combaciano. Uno per backup
  sulla chiavetta, uno per turno sul server (connessione a parte, per ultima, al più due ore). Prima servono al loro posto, con i byte giusti, tutti i 7 + 4
  scelti da `daTenere` sul **registro** (`settePiuQuattro`), e il backup appena fatto. `tolto_il` si scrive prima di cancellare: quel percorso non si tocca più.
  Un'ora nel futuro nel registro ferma tutto. Ogni dubbio è un avviso e l'archivio resta. `esecuzioni_backup` non si sfoltisce: servono i 90 turni.
  La rilettura può durare ore: prima del segno e subito prima di cancellare si rifà tutto (elenco e 7 + 4, ora e scadenza, stop, backup appena fatto; sul
  server anche la cartella e la configurazione della copia remota).
  **Orologio:** oltre alla data servono 90 turni diversi con un backup **riuscito** nello storico dopo il ritorno, così un orologio andato avanti non fa scadere niente
  prima; le notti a PC spento o con il backup fallito allungano l'attesa. Non parte in demo, su una copia isolata, con `-senza-lavori-automatici` e senza chiavetta.
- **D-256 (slice 261, 29/12/2026).** Il manifest e la firma di un pacchetto restano nella radice della versione installata, `releases/<v>`, 0644: sono i byte
  già letti e verificati (`pacchetto.Risultato`), mai riletti dalla sorgente. Contano nello spazio e negli inode; senza quei byte `Installa` non installa niente.
  `posa.sh` non li guarda quando confronta due versioni, ma solo nella radice e solo se sono file normali. Nessuno li pretende e nessuno li legge:
  le versioni di prima non li hanno, e la posa copia la sorgente com'è. **Quindi la loro sola presenza non prova che la versione sia stata verificata.**
- **D-254 (slice 258, 28/12/2026, voce 54).** Nell'attesa della versione nuova dopo un aggiornamento l'aiutante torna indietro prima dei 15 minuti se in
  una stessa risposta di systemd il servizio è `activating`/`auto-restart`, senza processo, e `NRestarts` è salito di almeno 3 dal minimo visto in quell'attesa
  (92 secondi nello studio). Mai il valore assoluto, che uno stop durante l'attesa del riavvio non azzera; mai con un processo vivo. Con
  `auto-restart-queued` il riavvio è già contato ma non ancora partito: si aspetta. Conto o `SubState` illeggibili:
  si aspetta come prima. Non vale nel ritorno, nel torna-indietro e nel rientro. Unità e tempi invariati.
- **D-101 (ORE-13, slice 093, Stefano 17/11/2026).** Il messaggio del reinvio preparato con «Prepara di nuovo il
  messaggio» vale 30 minuti e per l'accesso che l'ha preparato; dopo un riavvio, la scadenza, da un'altra sessione, dopo
  un rifiuto al tocco o dopo un nuovo accesso, il tocco su «Apri WhatsApp» / «Scegli contatto» non registra e mostra
  «Prepara di nuovo il messaggio: niente è stato registrato.». Lo standalone tiene il testo nella pagina aperta.
- **D-46 estesa al reinvio del lotto (ORE-13) e D-74 estesa ai lotti** (senza JavaScript il tocco registra e porta a
  wa.me): approvate da Stefano il 17/11/2026 (slice 093).
- **D-102 (JOB-02, JOB-05; slice 094, Stefano 15/11 e 18/11/2026).** Precisa la D-17: sette caselle dei giorni di apertura
  nella pagina Promemoria (chiave solo Go `jobs.giorni_apertura`, giorni ISO separati da virgole; se manca o non si legge
  vale martedì–sabato). I lavori automatici partono solo nei giorni spuntati, «Esegui adesso» sempre; i festivi
  infrasettimanali contano come aperti; la 098 rifiuta il modulo senza nessun giorno.

## Giri dall'artigiano (slice 081, ART-19, tema H)

- **Tabella `giri_artigiani`** (migrazione 0019) al posto della ricostruzione dall'audit di `HandoverHistory.cycles/1`:
  con la conservazione di 5 anni (D-14) la ricostruzione perderebbe i giri vecchi. Le regole sono quelle dello
  standalone, scritte una volta in `internal/buste/giri.go` (`sqlRientriNeiGiri`, `sqlGiriAperti`) e copiate uguali nella
  migrazione (`TestMigrazioneGiriComeIlCodice`): un giro chiuso per ogni `repair.returned_from_artisan*` (consegna di
  `handover_id` solo se intero, nota presente solo con `artisan_notes: true`), uscita = l'ultima `handover.confirmed`
  della stessa consegna che nomina la busta in `repair_ids` e non è dopo il rientro (nessuna: sconosciuta),
  `sganciata` da `handover.bag_detached` (per le «riaperte» della 082). Un giro aperto per ogni busta timbrata da una
  conferma porta l'uscita che il rientro copierà: dopo la pulizia dell'audit il giro non perde l'uscita.
- **Chi scrive:** la conferma (`confermaNellaTransazione`, anche la stampa e conferma della 078: `usciteNeiGiri`), il
  rientro (080) e il rientro automatico dal QR (054) (`rientroNeiGiri`), nella transazione della riga d'audit e a
  partire da quella riga (`audit.ScriviConID`). Dalla 082 anche lo sgancio (`SganciaDalloStorico`); l'eliminazione dallo storico non tocca i giri (la
  consegna resta un numero senza chiave esterna, come nell'audit).
- **Chi ricostruisce:** la migrazione stessa (rieseguibile: tabella e indici solo se mancano, poi da vuota), su un
  database già in uso o già importato; l'import dopo aver copiato audit e buste (`buste.RicostruisciGiri`, nella sua
  transazione), perché la migrazione gira sul database ancora vuoto. Tabella, indici e chiave esterna solo Go in
  `importer.TabelleSoloGo`, `IndiciSoloGo`, `EsterneSoloGo`.
- **Chi legge:** `buste.GiriDellArtigiano` (= `Workshop.artisan_cycles/1`): il giro attuale dalle colonne della busta,
  poi i giri chiusi con il rientro prima della sua uscita, dal più recente (a pari istante nell'ordine dell'audit). I
  giri aperti non si mostrano mai. Il riquadro sulla scheda è della 082.
- **Prova di equivalenza** (`internal/buste/giri_test.go`): `cicliDallAudit` è `cycles/1` riscritta in Go senza SQL
  in comune; a ogni passo dei test dal vivo e sui casi inventati i giri della tabella sono quelli dell'audit, e la
  tabella scritta dal vivo è quella che `RicostruisciGiri` e il file della migrazione rifarebbero.

## Storico delle consegne (slice 082, ART-15…18, ART-19 riquadro)

- **Pagine** (`internal/web/storico.go`, `pagine/storico.html`; dominio `internal/buste/storico.go`): l'elenco
  `GET /handovers/history` (personale; filtri GET artigiano, stato, `data_da`, `data_a`, `p` come `normalize/1`; 30
  per pagina, una pagina oltre la fine è l'ultima; `handover.history_viewed` con i soli nomi dei filtri, scritta prima
  della lettura: se non si scrive, niente pagina) e il dettaglio (`handover.history_detail_viewed` per ogni id
  leggibile, anche uno che non c'è; poi «Consegna non trovata.» all'elenco).
- **Rotta del dettaglio:** `GET /handovers/{storico}/{id}` (registrata con `rottaConGuscioSe`: un primo segmento che
  non è «history» è il 404 prima della catena, anche per chi non è entrato; `percorsoDi` dei test mette «history» al
  posto di `{storico}`), non `/handovers/history/{id}`: il mux di Go rifiuta quel
  modello accanto a `GET /handovers/{id}/labels.pdf` (tutti e due prendono `/handovers/history/labels.pdf`, nessuno è
  più preciso). Anche il gestore vuole `storico = "history"`;
  `/handovers/history/labels.pdf` resta il PDF della consegna «history» (404), come nello standalone dove
  `HandoverLabelController` viene prima nel router. Una rotta nuova a tre segmenti sotto `/handovers` deve tenerne conto.
- **Correzioni del titolare** (`POST /handovers/history/{id}/delete` e `…/detach`): rotte `soloTitolare` come
  `:require_owner_user` dello standalone (il dipendente va a `/` con «Operazione riservata al titolare.»; la tabella dei
  permessi le aveva già così), **non** `f.azioneDelTitolare`: lo standalone non le tratta come eventi di una pagina
  comune. I pulsanti si disegnano solo al titolare e solo su una consegna chiusa, con la domanda dello standalone.
- **Elimina dallo storico:** nella transazione sgancia le buste (anche nel cestino), poi i solleciti
  (`solleciti_artigiani.consegna_artigiano_id` è `ON DELETE RESTRICT`: restano, con busta e artigiano, ART-22), poi
  cancella la consegna e scrive `handover.deleted` (`bags_detached`, `discarded_bags_detached`, `reminders_unlinked`).
  **I giri non cambiano** (la consegna vi è un numero senza chiave, come nell'audit). Nessuna delle due correzioni
  tocca `aggiornato_il` (come `update_all/3`).
- **Sgancia:** la busta fuori dal cestino lascia la consegna chiusa, `handover.bag_detached` con `repair_id`, e i giri
  chiusi della coppia consegna-busta diventano `sganciata = 1` nella stessa transazione: è quello che la ricostruzione
  della 081 legge dalla stessa riga d'audit (`stessiGiri` lo prova).
- **Riaperte** dalla tabella dei giri, non dall'audit: giri chiusi della consegna, non sganciati, di buste fuori dal
  cestino ora in un'altra consegna o in nessuna, dal rientro più recente. `riaperteDallAudit` (test) è `reopened/1`
  riscritta in Go: uguale a ogni passo, tranne un rientro con `handover_id` decimale (7.0), che `reopened/1` prende
  (SQLite: 7.0 = 7) e `cycles/1` no; la tabella segue `cycles/1` (ricevuta 082, Dubbio 2).
- **Riquadro dei giri sulla scheda** (`#repair-artisan-cycles`, dopo la nota dell'ultimo rientro): solo con un giro
  passato; letto in `disegnaScheda` con `GiriDellArtigiano`.
- **Banco:** HTTP `storico-consegne` e `storico-consegne-dipendente` (consegna 1 della cattura, aperta: le correzioni
  sono rifiutate, nessun dato cambia); browser `storico-correzioni` con dati suoi (due buste del 2025 per vista, una
  consegna di «Incastonatore Sintetico» chiusa dai rientri «Nessun cambio di stato», poi sganciata ed eliminata; alla
  fine l'artigiano tolto alle buste). Le letture dello storico non si contano nel browser: la LiveView le scrive due
  volte (primo disegno e collegamento).

## Solleciti all'artigiano (slice 083, ART-20…22, ART-07 contatore)

- **Dominio** `internal/buste/solleciti.go` (= `Workshop.ArtisanReminders` e `record_artisan_reminder/4`): una busta è in
  ritardo se le sue colonne la dicono fuori (`consegnata_artigiano_il` senza `rientrata_artigiano_il`), con consegna e
  artigiano, uscita da almeno N giorni (limite compreso, confine = adesso − N·86 400 s; le buste nel cestino si escludono, come lo
  standalone con `Repo.prepare_query/3`: 097b). Giorni fuori interi di 86 400 s, troncati: **non** dipendono dall'ora del negozio. Gruppi per
  artigiano **della consegna**. La soglia (`SogliaSolleciti`): parametro `giorni` non vuoto, altrimenti
  `solleciti_artigiano_giorni`, poi `Integer.parse/1` per intero e `max(1, n)`; un testo illeggibile è 14 anche con
  l'impostazione. È la soglia che servirà a JOB-09 (T4.9): `ContaSollecitiPendenti` e `sqlRitardo` sono il punto da
  riusare.
- **Pagina** `GET /handovers/reminders` (personale) con `handover.reminders_viewed`; `POST /handovers/reminders`
  (`artigiano`, `giorni`, `wa`) registra il sollecito (una riga `solleciti_artigiani` e `repair.artisan_reminded` per
  busta, buste rilette nella transazione). Dopo il sollecito (o il rifiuto) la pagina torna con il segno di sessione
  `DopoSollecito`: niente riga di lettura, come l'evento LiveView che non rifà `handle_params`.
- **WhatsApp (D-74):** «📱 WhatsApp sollecito» e «👥 Scegli contatto» sono moduli `data-avviso-invio`
  `data-channel="whatsapp"` (lo stesso gestore di «Invia» del popup): con JavaScript il JSON `{"url": …}` dopo la
  scrittura, la scheda aperta al tocco a wa.me, la pagina alla lista; senza, il redirect a wa.me. Niente coda in uscita.
- Contatore `#artisan-reminders-count` nella lista consegne (solo sopra zero); riquadro `#repair-artisan-reminders`
  sulla scheda dopo i giri. Il link «⏰ Solleciti pendenti» della lista, dello storico e del menu segue `haRotta`.
- **Banco:** HTTP `solleciti` (legge e basta); browser `consegne-solleciti` sulla 4/26 della cattura, solo sul PC e
  prima di `pannello-qr`: **eccezione ai dati propri** (una busta nuova non può essere in ritardo), motivata nel
  commento dello scenario in `banco.mjs` e nella ricevuta 083 (Dubbio 1).

## Lavori automatici: il pianificatore (slice 094, JOB-01…04, D-16, D-17)

- **Dove:** `internal/jobs` (`Pianificatore`, `Config`, `Lavoro`); lo fa partire `gestrip serve` (`cmd/gestrip/main.go`)
  fra i lavori in sottofondo, sulla stessa coda in uscita. I lavori veri si registrano in `lavoriAutomatici()`
  (`main.go`): ritardi (095), solleciti (096) e briefing (097), ognuno con il suo registro `lavoro=<nome>`. Un nome senza lavoro registrato non è mai
  dovuto e non lascia righe.
- **Giro al minuto** (`jobs.OgniQuanto`, `Pianificatore.Lavoro`): prima l'attesa, poi il giro, come lo standalone (il
  primo giro un minuto dopo l'avvio). Un giro che va in panico o non riesce si scrive nel registro (solo il tipo) e
  non ferma niente; allo stop `serve` lo ferma e lo aspetta prima di chiudere il database.
- **Dovuto** (`Dovuto`, `due?/2`): lavoro registrato, giorno aperto (D-17), attivo, ora del negozio raggiunta
  (confronto sull'ora del muro di Roma: con il salto delle 02:00 un lavoro delle 02:30 parte alle 03:00), almeno un
  destinatario (D-16), nessuna esecuzione automatica `ok` nel giorno del negozio e meno di 3 in tutto. Lo stato è nel
  database: un riavvio non rifà un lavoro riuscito oggi; un giorno con l'apparecchio spento non si recupera.
- **Impostazioni** (`LeggiConfig`): le chiavi dello standalone `jobs.<lavoro>_enabled` e `jobs.<lavoro>_hour`
  (predefiniti 09:00 e 10:00 accesi, briefing 08:00 spento; letture «spento/acceso» di JOB-05; ora `HH:MM` o
  `HH:MM:SS`, altrimenti la predefinita) e la chiave **solo Go** `jobs.giorni_apertura` (D-17, D-102): giorni ISO separati
  da virgole, «1» lunedì … «7» domenica; senza riga, vuota o illeggibile → martedì–sabato. La scrive la pagina della 098.
- **Destinatari** (`Destinazioni`): il negozio stesso (`Destinatario: "shop"`) su ogni canale attivo per la coda
  (`CanaleAttivo`: configurato e acceso, D-03), email al mittente SMTP e Telegram alla chat del negozio, in
  quest'ordine; il briefing solo Telegram. **D-16:** senza destinatari il lavoro non è dovuto, il giro non lo esegue
  e `EseguiAMano` dà `ErrSenzaCanali` senza scrivere niente (nessuna riga «Saltato»).
- **Storico** (`esecuzioni_lavori`, migrazione 0011): una riga per esecuzione, mai modificata, con `jobs.ran`
  (`risorsa` `job`, `id_risorsa` il lavoro, esito, dati `job`, `trigger`, `notices`, `messages`) nella stessa
  transazione; firmata `scheduler` se automatica. Un lavoro che va in panico o torna con un errore è `failed` con
  «Il job si è interrotto. Il dettaglio è nel log dell'applicazione.» e zero conteggi; nel registro `nome` e tipo,
  più lo stack per un panico (ACC-19), mai il valore né il testo dell'errore. Dettaglio tagliato a 500 grafemi,
  vuoto → NULL; conteggi negativi → 0. Uno stop mentre il lavoro gira: se il lavoro torna con l'errore dello stop
  niente riga (il giorno resta da fare); se torna con un risultato, anche fallito, la riga si scrive con i conteggi.
- **Mai due esecuzioni insieme:** giro, `Dovuto` ed `EseguiAMano` passano dallo stesso lucchetto del pianificatore
  (uno per processo); un'esecuzione a mano aspetta il giro in corso. Fra due processi sullo stesso database non c'è
  blocco, come nello standalone: sull'apparecchio `serve` è uno solo.
- **Banco:** i due Go del banco partono con `-senza-lavori-automatici` (il pianificatore non parte), anche quello
  con Telegram acceso (074b), dove ritardi e solleciti sarebbero dovuti. Lo scheduler dello standalone del banco
  parte con l'applicazione; dalla slice 100 i tre lavori sono **spenti nei suoi dati** e non scrive più righe «Saltato» né audit
  (sezione «Banco: lavori automatici spenti nello standalone»).

## Lavoro «Buste in ritardo» (slice 095, JOB-07, JOB-08)

- **Dove:** `internal/jobs/ritardi.go` (`LavoroRitardi`, `NuoviRitardi(d, coda)`), registrato come `jobs.Ritardi` in
  `lavoriAutomatici` di `serve`, sulla stessa coda (`AccodaIn`). La soglia è `Config.GiorniRitardi()` (chiave dello
  standalone `jobs.overdue_days`, da 1 a 365, altrimenti 1); la chiave del silenziamento `jobs.overdue.silenced_history`
  la porta l'import. Gli stati chiusi vengono da `buste.StatiChiusi()`.
- **In ritardo:** `data_prevista` presente e al più oggi (negozio) meno la soglia, stato non chiuso (consegnata,
  annullata, chiusa), non nel cestino, `ritardo_avvisato_il` vuoto. La riapertura dopo una data nuova (slice 211) è
  in `buste.Modifica`, non qui.
- **Timbro e messaggi:** una transazione per busta: `UPDATE … SET ritardo_avvisato_il WHERE id AND <tutto il
  predicato> RETURNING` (slice 213: il messaggio si compone dalla riga timbrata; numero dei testi, D-64/D-82, dalla
  096 anche nei motivi del dettaglio), poi un messaggio per destinatario
  (negozio, email poi Telegram, `busta_id` NULL) nella stessa transazione. `aggiornato_il` non cambia (come
  `update_all`). Un rifiuto della coda (`ErrMessaggioNonValido`, `ErrSoloAMano`: «la coda ha rifiutato il messaggio
  della busta N»; `ErrNonConfigurato`: «il canale X non è più configurato») annulla timbro e messaggi di quella busta
  e il lavoro va avanti: esito `failed` con «<frase> N non riuscite: <primo motivo>»; nel registro id della busta e
  motivo. Anche una data promessa illeggibile (`2026-02-31`, che la colonna accetta) è un rifiuto della busta («data
  promessa non valida della busta N»). Ogni altro errore (database) ferma il lavoro come l'eccezione dello standalone
  (`DettaglioInterrotto`). Chiamato senza destinatari il lavoro dà `ErrSenzaCanali` e non timbra niente.
- **Silenziamento (JOB-08):** senza la chiave, in una transazione, le buste in ritardo da 7 giorni o più si timbrano
  senza messaggi e la chiave si scrive «1»; la frase aggiunge «N buste storiche silenziate alla prima esecuzione.»
  (con 1: «1 busta storiche…», come lo standalone); dopo il commit una riga Info nel registro con il numero. Succede alla prima esecuzione che arriva al lavoro: con un canale
  e il lavoro acceso, anche «Esegui adesso»; non senza canali (D-16), non con il lavoro spento, non nei giorni chiusi.
- **Stop:** con il contesto finito il lavoro torna con l'errore del contesto (niente riga, il giorno resta da fare);
  le buste già timbrate non si ripetono dopo il riavvio. Recupero D-17: il primo giorno aperto trova da solo le buste
  diventate in ritardo nei giorni chiusi.

## Lavoro «Solleciti artigiano» (slice 096, JOB-09)

- **Dove:** `internal/jobs/solleciti.go` (`LavoroSolleciti`, `NuoviSolleciti(d, coda)`), registrato come
  `jobs.Solleciti` in `lavoriAutomatici` di `serve` (registro con `lavoro=solleciti`), sulla stessa coda (`AccodaIn`).
  Il lato del dominio è `buste.TimbraSollecitiDelGiro` (`internal/buste/solleciti_giro.go`), che riusa la soglia e
  la query della pagina dei solleciti (083: `sogliaSolleciti`, `busteInRitardoDove` con `sqlRitardo`): **una sola
  definizione** di «busta da sollecitare» per pagina, contatore e lavoro.
- **Buste e soglia:** quelle della pagina (fuori bottega con consegna e artigiano, uscite da almeno N·86 400 s,
  fuori dal cestino: 097b), soglia `solleciti_artigiano_giorni` letta come `threshold_days/1` (14 di default, nessun
  tetto). I giorni sono blocchi di 86 400 s dall'uscita, **non** giorni del calendario del negozio, come la pagina.
- **Per giro:** `sollecito_avvisato_il` vale solo se è uguale o dopo `consegnata_artigiano_il` (l'uscita del giro in
  corso). Nessun percorso azzera il timbro: una nuova consegna lo rende vecchio da sola. Una busta nominata e ancora
  fuori non si nomina più; rientrata e mandata di nuovo, si nomina quando passa la soglia del giro nuovo.
- **Tutto o niente:** una transazione per esecuzione: elenco (dentro la transazione), timbri con la guardia del giro,
  un riepilogo per destinatario (negozio, email poi Telegram, `busta_id` NULL, oggetto «Solleciti artigiano»,
  testo «🧰 Solleciti artigiano» / «N buste fuori bottega da oltre <soglia> giorni.» / «<artigiano>: <numero>
  (Ngg), …»; numero dei testi, D-64/D-82). Un rifiuto della coda annulla timbri e riepiloghi già accodati: esito
  `failed`, conteggi zero, «La coda ha rifiutato il riepilogo dei solleciti.» o «Il canale X non è più
  configurato.»; nel registro solo il motivo. Un altro errore (database) annulla lo stesso e la riga è
  `DettaglioInterrotto`. Niente da nominare: «Nessuna busta oltre soglia.» (`ok`, nessun messaggio).
- **Non registra un sollecito:** nessuna riga `solleciti_artigiani` né `repair.artisan_reminded`; la pagina continua a
  dire «mai sollecitata». Senza destinatari `ErrSenzaCanali` senza timbri; con lo stop l'errore del contesto, niente
  riga, tutto annullato. Recupero D-17: il primo giorno aperto trova da solo le buste passate oltre soglia nei giorni
  chiusi.

## Lavoro «Briefing del mattino» (slice 097, JOB-10, JOB-11)

- **Dove:** `internal/jobs/briefing.go` (`LavoroBriefing`, `NuovoBriefing(d, coda)`), registrato come `jobs.Briefing` in
  `lavoriAutomatici` (registro `lavoro=briefing`), sulla stessa coda (`AccodaIn`). Le cinque query sono in
  `internal/buste/briefing.go` (`LeggiBriefing`), che riusa `condizionePronta` (Repair.ready_query, ora anche dentro
  `condizioneDaAvvisare`), `statiChiusiSQL` e, per fuori bottega, `busteInRitardo` della pagina dei solleciti (il cestino è già fuori in `sqlRitardo`, 097b).
  Spento di default alle 08:00 (094); destinatario solo Telegram (D-16: senza Telegram non parte e non scrive righe).
- **Sezioni** (al più 20 righe, se ne legge una in più: «(21+)» e «…e altre ≥1»): pronte da avvisare, compro oro da
  avvisare, in ritardo, in scadenza 3gg (oggi … oggi+3), fuori bottega da ≥N giorni (`Config.GiorniBriefing()`, chiave
  del Flask `briefing_alert_fuori_bottega_giorni`, 0–365, 0 toglie la sezione, altrimenti 14). **Senza le buste del
  cestino**, in tutte e cinque (nello standalone le filtra `Repo.prepare_query/3`). Numero dei testi (D-64/D-82).
  Niente da dire: «🌅 Briefing gg/mm — nulla all'orizzonte ☕», mandato lo stesso. Nessun timbro sulle buste.
- **Divisione (JOB-11):** misura in unità UTF-16 (`unitaUTF16`), parti fino a 4000 (`MassimoMessaggio`). `dividi` =
  `pack/1`: blocchi uniti con «\n\n» finché stanno; un blocco oltre il limite si divide fra le righe (almeno una per
  parte), le parti dopo la prima con «<titolo> (segue)»; dentro un blocco troppo lungo una riga oltre 3900 unità si
  taglia fra due grafemi con «…» (`accorcia`, uniseg: mai una coppia surrogata o un'emoji composta a metà). Le parti
  di un blocco diviso si uniscono ai blocchi vicini come blocchi qualunque.
- **Tutto o niente:** lettura e accodamento di tutte le parti, nell'ordine, in una transazione; un rifiuto della coda
  annulla anche le parti già accodate: `failed`, zero conteggi, «La coda ha rifiutato il briefing.» (anche
  `ErrSoloAMano`) o «Il bot Telegram non è più configurato.»; nel registro solo il motivo. Un altro errore annulla lo
  stesso (`DettaglioInterrotto`). Riuscito: «N voci in M messaggi.» o «Nessuna voce: inviato il briefing vuoto in 1
  messaggio.». Stop: errore del contesto, niente riga, niente in coda. Le parti sono righe separate: dopo un errore
  temporaneo dell'invio possono arrivare fuori ordine (come lo standalone).

## Pagina Promemoria e job (slice 098, JOB-05, JOB-06)

- **Dove:** `internal/web/promemoria.go` e `pagine/promemoria.html` (come JobsLive dello standalone, senza LiveView); il
  dominio in `internal/jobs/pagina.go` (`LeggiValori`, `Pianificatore.SalvaConfig`, `Pianificatore.Pagina`). La faccia lo
  riceve in `web.Dipendenze.Lavori`: `serve` crea il pianificatore **sempre** e lo passa alla pagina; con
  `-senza-lavori-automatici` (sviluppo e banco) parte solo il giro al minuto in meno, «Esegui adesso» resta.
- **Valori del modulo** (`Config.get/0`): «Attivo» con le letture «spento/acceso» della 094, l'ora com'è scritta (senza
  riga o di soli spazi la predefinita; un'ora salvata illeggibile si mostra com'è), le soglie lette (ritardi 1–365,
  briefing 0–365, altrimenti le predefinite; solleciti con `buste.SogliaSollecitiCon`, la lettura della pagina dei
  solleciti). Campi `jobs[<lavoro>_enabled|hour|days]`, id `jobs_<campo>`, con il nascosto «false» prima della casella.
- **Salvataggio** (`Config.put/2`): un campo non mandato resta com'è; vuoto o di soli spazi «Campo obbligatorio.»; un
  vero/falso diverso da `true/1/false/0` o una soglia che non è un intero (`Integer.parse` per intero) «Valore non
  valido.»; l'ora `HH:MM` o `HH:MM:SS` (Dubbio 3 della 094: anche al salvataggio più stretta dello standalone, che con
  `Time.from_iso8601` prende anche `07:45:00.5`; il Go lo rifiuta), altrimenti «Orario non valido: usare HH:MM.», controllata
  **anche quella salvata** (`validate_hour` guarda il campo del changeset: un'ora salvata illeggibile ferma ogni
  salvataggio finché non la si riscrive, come lo standalone); le soglie cambiate con i messaggi dello standalone
  (ritardi 1–365, solleciti almeno 1 senza massimo, anche oltre i 64 bit, briefing 0–365). Poi, in una transazione, le
  **sole chiavi cambiate** (vero «1», falso «0», l'ora com'è, la soglia come intero; solleciti in
  `solleciti_artigiano_giorni`, briefing in `briefing_alert_fuori_bottega_giorni`) e `jobs.configured` (risorsa `jobs`,
  id `config`, esito `ok`) con `{"changed": [...]}`, i soli nomi dei campi, anche vuoto. Un rifiuto non scrive niente e
  ridisegna con i valori mandati; un modulo senza la mappa `jobs[…]` «Richiesta non riconosciuta: nessuna impostazione
  salvata.»; un guasto «Impostazioni non salvate: riprova.» (nel registro solo il tipo).
- **Giorni di apertura (D-102, solo Go):** sette caselle `jobs[giorni_apertura][]` (valori 1…7) con un nascosto vuoto,
  così il campo c'è anche senza caselle spuntate: senza nessun giorno «Scegli almeno un giorno di apertura.», un valore
  che non è un giorno «Valore non valido.», campo assente = giorni invariati. Si scrive `jobs.giorni_apertura` in
  ordine («1,3,7») solo se cambia; nel `changed` dell'audit il nome `giorni_apertura`.
- **«▶ Esegui adesso»** (`run`): solo i tre nomi (`jobs.Nomi`); un altro nome torna alla pagina senza fare niente.
  `EseguiAMano` con il contesto della richiesta senza la sua cancellazione (il lavoro finisce anche se il browser chiude).
  Riuscito «Job eseguito.»; l'esito è nello storico (un lavoro spento è «Saltato» «Job disattivato dal titolare.», JOB-06,
  e non conta per il giorno).
- **Resa della D-16** (risposta B del piano T4.9): la pagina c'è e si salva anche senza canali, con la riga «I promemoria
  partono solo con email o Telegram attivi…» (`#jobs-no-channels`) e **nessun** «▶ Esegui adesso»; il pulsante c'è solo
  per un lavoro con un destinatario adesso (`Pianificatore.Destinazioni`): con la sola email il briefing non lo ha e ha
  la riga «Il briefing parte solo con Telegram attivo.». Un «Esegui adesso» mandato lo stesso dà `ErrSenzaCanali`: nessuna
  riga e «Niente è stato eseguito: …». L'ordine dei controlli è quello di `EseguiAMano` (prima i canali, poi
  l'interruttore, Dubbio 6 della 094): senza canali un lavoro spento non scrive «Saltato» (lo standalone sì). Le righe
  importate (anche «Saltato») restano nello storico. **Testi solo Go approvati da Stefano il 19/11/2026** (Dubbio 1 della
  ricevuta 098; nessuna D nuova): la riga senza canali, «Il briefing parte solo con Telegram attivo.», «Niente è stato
  eseguito: …», «Scegli almeno un giorno di apertura.», i nomi dei giorni da «Lunedì» a «Domenica» e, con un solo
  cambio chiesto da lui, «Non è stato possibile avviare il promemoria: riprova.» al posto di «…eseguire il job: riprova.»
  (`msgEseguiNonRiuscito`, slice 100).
- **Storico:** le ultime 20 righe (`jobs.VociPagina`), la più recente prima, con l'ora del negozio (`clock.Timbro`),
  «Automatico»/«A mano», «buste N · messaggi N» e il dettaglio; sotto ogni lavoro «Ultima esecuzione: <ora> · <esito>» o
  «mai».
- **Banco:** HTTP `promemoria` (due app: pagina, campi e valori; D-16 «▶ Esegui adesso» e la riga senza canali, D-102 i
  giorni in `bench/deviazioni.json`; passi `solo_go` per «Esegui adesso» senza canali, l'ora non valida, nessun giorno,
  un salvataggio e il ripristino), `promemoria-dipendente` (302 a /), e `telegram-promemoria` sul Go con Telegram (074b,
  dopo `telegram-acceso`): «Esegui adesso» dei tre lavori, i testi in `/_prova/mandati` della chat del negozio solo per
  presenza (il numero delle buste in ritardo dipende dalla data del giro), il briefing acceso e rispento. Lo storico dello
  standalone non si confronta (scelta della 098, quando il suo scheduler scriveva «Saltato» dalle 09:00/10:00): dalla
  slice 100 lo scheduler del banco non scrive più, le tre caselle «Attivo» sono spente nei dati delle due app e
  `promemoria` lo fissa nel primo passo, solo con `-dati sintetici-import` (`atteso_dati`: `jobs_overdue_enabled:checked` e
  `jobs_chases_enabled:checked` «senza attributo»). Lo storico e «Ultima esecuzione» di ritardi e solleciti sarebbero ora stabili; confrontarli è una
  decisione del coordinatore.

## Stima dei tempi sulla scheda (slice 101, RIP-S-03, RIP-H-55 parte negozio)

- **Un solo modello.** La scheda usa lo stesso modello della pagina del cliente (slice 061, `internal/buste/pagina_cliente.go`:
  `modelloStima`, campione di 365 giorni, durata 0-90, almeno 20 buste di bottega, supplemento artigiano misurato da 10 buste
  oppure 7-8 dalle impostazioni). Il dominio è `stimaDellaScheda` (`internal/buste/stima_scheda.go`, `RepairEstimate.for_shop/2`),
  chiamata da `leggiScheda`: sta in `Scheda.Stima`, `nil` per una busta che non è una riparazione aperta (in lavorazione,
  preventivo, in attesa materiali; mai un compro oro). Leggere la scheda non scrive altro che `repair.viewed`, come prima.
- **Il negozio la vede sempre**, anche con l'interruttore `stima_tempi_attiva` spento o con una consegna scritta (data o testo non
  vuoto, `Consegna.esiste` = `date_source/2 != :none`); il cliente no (`stimaPerIlCliente`, 061). Per questo `StimaScheda.Nascosta` dice
  `spenta` (guardata per prima, come `hidden_reason/2`), `consegna` o niente.
- **Testi dello standalone**, nel riquadro `#repair-time-estimate` (dopo «Consegna entro», prima di «Pronta dal»):
  «Pronta di solito in N-M giorni dal ritiro · su X buste» (X = buste di bottega più quelle passate dall'artigiano); senza base «Dati
  insufficienti: servono almeno 20 buste pronte (ora N)» (N = solo quelle di bottega); «Giorni in più: N» solo se N > 0, con o senza
  stima; «non mostrata ai clienti: stima spenta nelle impostazioni» o «… c'è una data di consegna» solo accanto a un intervallo.
  L'apostrofo esce come `&#39;`, come in Phoenix.
- **Banco:** scenario `scheda-stima` (RIP-S-03; RIP-H-55 si chiude con la 102; buste 1, 5, 10, 24 aperte, 2 chiusa, 34 compro oro; titolare e dipendente).
  La catena ha probabilmente meno di 20 buste pronte nel campione (ragionato, non misurato: dipende anche dalle date del giro, perché
  molte buste del banco sono accettate il 02/03/2026 e diventano pronte il giorno del giro, e oltre 90 giorni non contano): le due app
  devono dire lo stesso «Dati insufficienti (ora N)», qualunque sia N. Lo
  scenario gira con l'interruttore com'è nei dati (spento: la catena non lo scrive); con meno di 20 buste l'interruttore non cambia
  niente sulla scheda, e il caso pieno (intervallo, «su X buste», i due perché) è coperto dai test Go
  (`internal/buste/stima_scheda_test.go`, `internal/web/scheda_stima_test.go`). Accendere la stima nelle due app arriva con la 102
  (`/settings/shop`, LiveView nello standalone: non è HTTP semplice).

## Stima dei tempi nelle impostazioni (slice 102, ADM-04, RIP-H-55)

- **Dove:** sezione «Stima tempi» (`#shop-estimate`) di `/settings/shop`, dopo il profilo, solo titolare. Dominio:
  `internal/buste/stima_impostazioni.go` (`PaginaStima`, `SalvaStima`, `Settings.Estimate`); pagina: `internal/web/negozio.go`,
  `pagine/negozio.html`. Il modulo `#estimate-form` manda `POST /settings/shop/stima` (nello standalone è l'evento `save_estimate`,
  senza URL: la rotta è solo del Go) con `estimate[enabled]` (il nascosto «false» e poi la casella, vale l'ultimo valore),
  `estimate[artisan_min]` e `estimate[artisan_max]`; `data-invio-unico` e il token come le altre forme.
- **Le chiavi sono quelle della 061 e della 101** (`stima_tempi_attiva`, `stima_tempi_artigiano_min`, `stima_tempi_artigiano_max`,
  `internal/buste/pagina_cliente.go`): la lettura riparata (`leggiImpostazioniStimaDa`) è una sola, la pagina del cliente, la scheda e questa
  sezione leggono lo stesso. Interruttore acceso solo con «1»; niente riga vale spenta.
- **Regole di `Settings.Estimate.put/2`, copiate:** accesa solo se `enabled` è «true», «1» o «on» (senza il campo o con un campo che non è un
  testo: spenta); i giorni **non si rifiutano**, si riportano in 0-90 (un testo che non dà un intero, con spazi, con la virgola o vuoto, vale
  il valore di partenza 7 o 8; il segno e gli zeri davanti vanno bene), e **il massimo sotto il minimo si alza al minimo** (non si scambiano, non
  si rifiuta). Un campo dei giorni **assente** dal modulo lascia quello che c'è; uno che c'è ma non è un testo (lista o mappa) vale il valore di
  partenza. Un modulo senza la mappa `estimate` è «Richiesta non riconosciuta: nessuna impostazione salvata.» (come il catch-all di
  `handle_event`).
- **Esito:** riuscito, ritorno alla pagina (302, come `push_navigate`) con «Stima tempi salvata.»; la pagina mostra i valori tenuti (già riportati), non
  quelli scritti. Un guasto del database ridisegna la pagina (200) con «Stima tempi non salvata: riprova.» e i valori letti di nuovo, una riga nel
  registro senza i valori. Una lettura che fallisce è la pagina d'errore (500).
- **Audit:** un'unica riga `settings.estimate_updated` su `settings/estimate`, esito `ok`, dati `{"changed": [<chiavi>]}` con i **nomi** delle
  chiavi il cui testo salvato è diverso (una riga che non c'è è cambiata: la prima volta sono tutte e tre; una conferma identica scrive
  `{"changed":[]}`), mai i valori; nella stessa transazione delle tre chiavi.
- **«Oggi»** (`#estimate-today`): «Oggi: Pronta di solito in N-M giorni dal ritiro» oppure «Dati insufficienti: servono almeno 20 buste pronte (ora N)»,
  poi «— X buste in bottega, Y passate dall'artigiano; supplemento artigiano A-B giorni (misurato sui dati | dalle impostazioni).» Il modello è
  quello della 061 (`modelloStima`, con il nuovo campo `misurato`); leggere non scrive.
- **Spenta anche dopo un import:** l'import copia le chiavi `impostazioni` dello standalone com'erano e non ne scrive di sue
  (`internal/importer/stima_test.go`): senza le righe la stima è spenta e il supplemento 7-8.
- **Banco:** HTTP `negozio-stima` (la sezione letta dalle due app: testi, etichette, attributi, valori di partenza; il salvataggio **non si
  può fare in HTTP nello standalone**, è un evento LiveView, come per le altre pagine di impostazioni); browser `stima-negozio` (cinque salvataggi con giorni
  fuori campo, massimo sotto il minimo, testo non intero, campi vuoti e stima spenta; poi la stima **accesa** con la scheda delle buste 10 e 5; alla
  fine **interruttore e giorni rimessi com'erano**, sette righe `settings.estimate_updated` per vista). Il browser rifiuta `min` e `max`
  del campo: lo scenario spegne la convalida del modulo (`noValidate`) e per il testo cambia il tipo del campo in `text`. Il rifiuto del dipendente
  è `negozio-dipendente` (la pagina del titolare lo manda alla home, nelle due app) e `TestStimaNegozioSoloTitolare`. Con meno di 20 buste pronte
  la scheda dice «Dati insufficienti» sia accesa sia spenta: il banco non può distinguere l'interruttore, che lo provano i test Go
  (`TestStimaNegozioInterruttoreSullaScheda`, `TestStimaImpostazioniEPaginaDelCliente`).

## Date di consegna dal dettato (slice 103, D-18)

- **Dove:** `internal/assist/consegna.go`, `DataConsegna(frase, oggi) (time.Time, bool)`: porting parola per parola di
  `consegna.py`, il traduttore di produzione di pc-fisso (Stefano, 19/11/2026, domanda D del piano T4.10: «uguale a
  `consegna.py`; ogni ritocco va fra le idee»). Riceve la **frase di consegna** che il modello ha già separato dal dettato
  (formato corto, D-103), non tutto il dettato: le date da incidere restano fuori perché il modello non le mette in «c»,
  `DataConsegna` non ne sa niente (come `consegna.py`). Il collegamento alla scheda arriva con la 104.
- **«Oggi» è un parametro:** conta solo il giorno di `oggi` nel suo fuso (il chiamante passa l'ora del negozio,
  `clock.Roma`); la data esce a mezzanotte dello stesso fuso. `false` e la data zero = frase non riconosciuta, data vuota.
- **Cosa riconosce, nell'ordine di `consegna.py`** (vince la prima regola che scatta): data con il mese («il 5 novembre»,
  «15 dicembre 2026»; senza anno e già passata → l'anno dopo); «dopodomani»; «domani»/«domattina»; «oggi»/«stasera»;
  «Natale» (il 24/12, dell'anno dopo se passato); «N giorni/settimane/mesi» con N in cifre o in parole (solo la prima
  coppia della frase; «e mezzo» aggiunge 3 giorni alle settimane e 15 ai mesi); «fine» + «settimana» (il sabato, della
  settimana dopo con «prossima»); «fine» + «mese» (l'ultimo del mese corrente); un giorno della settimana (il primo
  nell'ordine lunedì…domenica, non nella frase; detto lo stesso giorno è fra 7 giorni; con un numero dopo, «lunedì 2»,
  vale il giorno del mese); «il N» (questo mese se non è passato, altrimenti il primo dei due mesi dopo che lo ha).
  Orari e parole in più si ignorano; minuscole come Python, solo à è é ì ò ù perdono l'accento (con «í» o «ó» la parola
  non si riconosce), ogni altro segno è uno spazio.
- **Unica differenza voluta:** dove `consegna.py` solleva un'eccezione («lunedì 0», «il 00», «il 29 febbraio» detto
  dopo il 29 di un bisestile, numeri che portano oltre l'anno 9999) il Go dà la data vuota.
- **Test:** `internal/assist/consegna_test.go`, 135 frasi inventate con l'atteso preso da `consegna.py` (fine mese, anno
  nuovo, bisestile, «venerdì» detto di venerdì, orari, maiuscole e accenti, casi negativi). Confronto una tantum con una
  copia di `consegna.py` (slice 103): le 135 frasi e 50 000 frasi a caso (più 1,3 milioni nella revisione), nessuna differenza oltre alle eccezioni.
  RIP-H-42 e RIP-H-46 restano parziali: il segno `// inventario:` si mette quando si chiudono (104-108), perché lo
  strumento di copertura conta chiusa una voce che ha il segno su un test verde.

## Dalla risposta del modello alla scheda (slice 104, D-19, D-20, D-103, D-104)

- **Dove:** `internal/assist/scheda.go` e `telefono.go`. Con il formato corto (D-103) il Go fa il lavoro che in
  produzione fa il traduttore di pc-fisso (`traduttore.py`) prima dello standalone. Dove decide il traduttore il
  comportamento è il suo; dove decide lo standalone (lettura della risposta, campi come testo, telefono normalizzato,
  compro oro) è quello dello standalone.
- **`LeggiRisposta(risposta) (Risposta, bool)`** dice «valida / non valida» (D-19), come `Assist.decode/1`: il testo
  intero, altrimenti il pezzo dalla prima «{» all'ultima «}» (blocco ```json o testo intorno). Non valida: niente
  oggetto, JSON rotto, una chiave `n o b d c p a x` che è un oggetto o una lista (anche vuota), un numero fuori dal
  float64, «c» o «x» vere che non sono testo (lì il traduttore si ferma con un errore). Le altre chiavi si ignorano.
- **`PropostaDa(r, dettato, oggi, negozio) Proposta`**: i campi del modulo della busta nuova (`negozio` dalla
  slice 105). Data di accettazione = oggi
  (il giorno nel fuso di `oggi`); consegna = `DataConsegna` della sola frase «c» (D-18); note = «Busta N — Acconto N € —
  x» (D-20, valori «falsi» per Python esclusi, numeri scritti come Python: lì scrive il traduttore); gli altri campi
  copiati come `to_string/1` dello standalone (null vuoto, `true`/`false`, decimali come `Float.to_string/1` di Elixir:
  la forma più corta fra «1000.0» e «1.0e3», a parità senza esponente, da 2^53 sempre con l'esponente; misurato con
  Elixir 1.18/OTP 27 su 40 386 numeri); telefono = `TelefonoDalDettato` (D-104, `trova_telefono`, con `\d`, `\s`,
  `\b` e `re.I` di Python resi a mano) normalizzato con `telefono.Normalizza` (`internal/telefono`, pacchetto foglia
  condiviso con le anagrafiche);
  compro oro solo da «oro vecchio» / «scheda compro oro» nel dettato (la regola dello standalone, con lo spazio Unicode
  di PCRE). Nome e oreficeria: vedi la sezione della 105.
- **Date da incidere:** la consegna si calcola solo da «c», mai dal dettato o dalla descrizione, come nel traduttore:
  «fede da incidere con la data 12 dicembre 2026» non diventa la consegna (test espliciti). Se il modello mette la data
  da incidere proprio in «c», il Go si comporta come oggi in produzione (la prende per consegna): la regola che la
  escluderebbe è fra le idee (coordinatore, 20/11/2026).
- **`Estrai(chiedi, dettato, oggi, negozio)`**: un solo nuovo tentativo se la risposta non è valida (D-19, domanda F), poi
  `ErrRispostaIllegibile`; dalla 106 anche dopo un errore di `chiedi`, e vale l'esito del secondo. `Domanda(dettato,
  oggi)` scrive il messaggio per il modello («Oggi: venerdì 23/10/2026\nDettato: …», dalla 106 con il dettato senza
  spazi ai bordi). Rete, attesa di 90 s e rifiuti: sezione della 106.
- **Differenze volute dal traduttore:** risposta non JSON → nuovo tentativo e poi errore (il traduttore dava una scheda
  vuota); busta o acconto annidati o infiniti → non valida (il traduttore scriveva «Busta [12]» o «Busta inf»); anche
  `[]` e `{}` vuoti in «b», «a», «c», «x» (il traduttore li ignorava come falsi) e `NaN` → non valida.
- **Test:** `internal/assist/scheda_test.go`, con risposte finte dai banchi `bench/modello/`. Confronto una tantum con
  una copia del traduttore (slice 104): i 1720 casi dei banchi, 20 000 risposte a caso, 100 000 dettati a caso per il
  telefono e 30 000 per il compro oro, nessuna differenza oltre a quelle dette sopra e allo spazio di PCRE per il
  compro oro (U+180E sì, U+001C-U+001F no). RIP-H-42 e RIP-H-43 restano parziali (105-108), senza segno `// inventario:`.

## Nome del cliente e oreficeria dal dettato (slice 105, RIP-H-43)

- **Dove:** `internal/assist/nome.go`, chiamato da `PropostaDa`. Chi decide: **lo standalone**. Il traduttore di
  produzione passa «n» e «o» com'erano (verificato su una copia di `traduttore.py`); le regole sono `read_answer/3`,
  `shape/3`, `person_name/3`, `opening_name/2`, `recognise/2`, `match_oreficeria/2` di `Assist` e
  `assign_customer_pair/3`, `assist_summary/1` di `WorkshopLive`, nello stesso ordine.
- **`Negozio{Clienti []Cliente; Oreficerie []Oreficeria}`**: quello che il negozio conosce, letto dal chiamante (la
  pagina della 108: tutti i clienti come `list_customers/0`, le oreficerie esterne `id > 1`), così `assist` non importa
  `buste`. `Cliente{ID, Nome, Telefono}`, `Oreficeria{ID, Nome}`. L'ordine lo rifà `assist`: per nome e id, confronto
  dei byte come l'`ORDER BY nome, id` di SQLite.
- **Ordine delle regole:** (1) nome dall'apertura del dettato («Cliente/Signora/Signor/Sig.ra/Sig.» + fino alla prima
  punteggiatura o cifra, 1–4 parole con una lettera, nessuna parola come «tel», «anello», «busta»…, nessuna oreficeria
  del negozio dentro), che vince sul nome del modello se questo è vuoto, ha cifre o, senza articoli e particelle davanti,
  è la coda dell'apertura («Lana» di «dalla lana»); (2) maiuscole come `title_case/1` su nome e oreficeria;
  (3) il nome deve essere una persona: vuoto se segnaposto («Cliente», «n/d»…), se comincia con la parola
  «Oreficeria»/«Gioielleria», o se è **uguale** (a parte accenti, spazi, apostrofi e maiuscole) all'oreficeria
  estratta o a una del negozio; (4) `OreficeriaID`: la prima oreficeria per nome e id il cui nome in minuscolo contiene
  quello detto o vi è contenuto, 0 nessuna; (5) riconoscimento solo nei casi certi: un solo nome fra i clienti con
  quel telefono (almeno 7 cifre dopo aver tolto «0039», o «39» davanti a più di 10 cifre), altrimenti un solo nome
  fra i clienti con lo stesso nome confrontabile; più schede con lo stesso nome scritto uguale contano come uno;
  nessuna somiglianza approssimata; (6) coppia del modulo: vince il telefono dettato, se manca quello dei
  clienti con lo stesso nome confrontabile, solo se hanno tutti lo stesso telefono (D-106, dalla 108; lo standalone prende
  il primo per nome e id con lo stesso nome a parte maiuscole e spazi, anche fra omonimi).
- **Correzione:** `NomeCorretto` e `NomeCorrettoDa` (anche vuoto: nome svuotato dalla regola della persona e poi trovato
  dal telefono). `Proposta.Messaggio()` dà «✓ Nome cliente corretto da «X» a «Y». Verifica i dati prima di salvare.» solo
  con `NomeCorrettoDa` non vuoto, altrimenti «✓ Dati estratti. Verifica e correggi prima di salvare.». Lo mostra la 108.
- **Come Elixir:** `String.trim/1` (spazi Unicode), `String.split/1` (non divide su U+00A0, U+2007, U+202F: misurato su
  tutti i caratteri), `String.downcase/1` («İ» → «i̇»), `String.upcase/1` completo («ß» → «SS», con
  `golang.org/x/text/cases`), NFKD con `golang.org/x/text/unicode/norm` (dipendenza nuova della 105, già nella cache dei
  moduli), `\s`, `\d` e `\b` del flag `u` di PCRE scritti per esteso.
- **Test:** `internal/assist/nome_test.go`, tabelle da `assist_test.exs` (go-baseline) con il telefono nel dettato
  (D-104), più i casi di sicurezza (omonimi: dalla 108 telefono proposto solo se è lo stesso per tutti, D-106; telefono corto, «0039»/«39»,
  nomi uguali a parte accenti e spazi, nome che non è una persona, cliente senza telefono o senza nome). Confronto una tantum con una copia delle funzioni di
  `assist.ex` in Elixir 1.18/OTP 27 (docker, senza rete): 200 000 casi a caso senza differenze; un carattere per volta
  (1 112 064) differiscono solo i caratteri che le tabelle Unicode di PCRE di OTP 27 non conoscono come lettere o cifre
  (scritture aggiunte dopo, da U+0560 in su) e quelli non assegnati in Unicode 15: nessuno usato in un nome italiano.

## Collegamento al modello e modello finto (slice 106, D-19, D-103)

- **Dove:** `internal/assist/modello.go`. Chi decide: **lo standalone** (`LocalChat.exchange/3`,
  `Assist.extract_with_model/3`, `assist_refusal/2` di `WorkshopLive`), con il formato corto del traduttore (D-103) e
  l'attesa unica della domanda F.
- **`Collegamento{Config, Attesa}`**, `Config` = `Configurazione{Indirizzo, Modello, Chiave}` (le
  impostazioni `assist.ai.*` della 107). `Usabile()`: indirizzo e modello non vuoti a parte gli spazi.
- **`Chiedi(ctx, istruzioni, testo)`**: POST `<indirizzo senza spazi e senza «/» finali>/v1/chat/completions`, JSON
  `{model, temperature: 0, stream: false, messages}`; le istruzioni come messaggio `system` **solo se non sono vuote**,
  il testo come messaggio `user`; `Authorization: Bearer <chiave senza spazi>` solo se la chiave non è vuota; niente
  proxy dall'ambiente, niente redirect (la chiave va solo all'indirizzo configurato), niente keep-alive (vedi
  Riservatezza), al più 1 MiB di risposta. Solo il 200 vale; il contenuto è `choices[0].message.content` (testo; le
  chiavi con le loro maiuscole, come Jason), il nome del modello è il campo `model` se, senza spazi
  ai bordi, non è vuoto, ha al più 120 caratteri e nessun `\p{C}`, altrimenti quello configurato (`with_model/2`).
- **`(*Collegamento).Estrai(ctx, dettato, oggi, negozio, reg, chi)`** → `Estrazione{Proposta, Modello}`. Nell'ordine:
  `ErrNonConfigurato`; dettato senza spazi ai bordi (`String.trim/1`) contato in grafemi, `ErrTestoCorto` sotto 10 e
  `ErrTestoLungo` sopra 5000 (nessuna richiesta, nessun audit, come lo standalone); poi la sola `Domanda` (formato
  corto, «Oggi: …\nDettato: …») come messaggio dell'utente, **senza messaggio di sistema** (come il traduttore manda al
  modello addestrato; correzione del piano del coordinatore, 20/11/2026); `assist.Estrai` fa al più **un nuovo tentativo**, dopo una risposta illeggibile **o dopo un
  errore** (rete, HTTP, risposta non riconosciuta), e vale l'esito del secondo; tutto dentro **una sola scadenza di
  90 s** (`AttesaModello`; `Attesa` la accorcia nei test): a tempo finito il secondo tentativo non parte.
- **Rifiuti:** `ErrNonConfigurato`, `ErrTestoCorto`, `ErrTestoLungo`, `ErrRispostaIllegibile`, `ErrModello{Motivo}`
  con un motivo fisso: `ai:http:<stato>`, `ai:transport:<genere>` (`:timeout`, `:econnrefused`, `:econnreset`,
  `:ehostunreach`, `:enetunreach`, `:nxdomain`, `:closed`, `:error`, come `inspect/1` di hackney) o
  `ai:risposta non riconosciuta`. `MessaggioDiRifiuto(err)` dà le frasi dello standalone: «Nessun modello è
  configurato: non è stato chiesto niente a nessuno.», «⚠ Testo troppo corto: servono almeno 10 caratteri.», «⚠ Testo
  troppo lungo: al massimo 5000 caratteri.», «⚠ Il modello non ha risposto con una scheda leggibile, riprova.», «⚠ AI
  temporaneamente non disponibile, riprova fra qualche minuto.».
- **Audit `assist.extract`** (risorsa `assist`, id `ai`, attore dal chiamante) con **soli conteggi**, come lo
  standalone: `ok` con `{"characters": N}`, `error` con `{"characters": N, "reason": <motivo>}` (`unreadable_answer`
  per la risposta illeggibile). L'esito della scrittura non si guarda (come `audit/5`). `Registratore` è l'interfaccia
  di `*audit.Registro`.
- **Riservatezza (RIP-H-47):** il collegamento non scrive log, e il trasporto è senza keep-alive perché net/http, con
  una connessione tenuta aperta, scrive nel log standard i byte che un server manda oltre il Content-Length
  («Unsolicited response…»), che possono ripetere il dettato (revisione della 106). Errori, audit e messaggi non
  contengono mai il dettato, la risposta del modello, la chiave o l'indirizzo: niente testo di un errore di rete,
  niente corpo di una risposta. Chiamante andato via = `::closed`, scadenza passata = `::timeout`.
  Lo prova `TestPrivacyDettatoEChiave` (nome, telefono e chiave inventati; 500 che ripete dettato e chiave, attesa
  scaduta, risposta illeggibile che li ripete, busta rotta, rete giù, server spento, byte oltre il Content-Length; log
  `slog` e `log` catturati).
- **Spazi del dettato (correzione portata dalla 105):** `Domanda` toglie gli spazi ai bordi come `.strip()` di Python
  (spazi Unicode più U+001C-U+001F, misurato con Python 3.12 su tutti i caratteri).
- **Modello finto:** `tools/banco/modellofinto` (pacchetto, usabile dai test Go con `httptest`) e
  `banco modello-finto [-ascolta :8082]` (`tools/banco/modellofinto.go`). Risposte in coda con `Programma(...)` o
  `POST /_prova/risposte` (`stato`, `contenuto`, `modello`, `grezzo`, `ritardo_ms`, `chiudi`); a coda vuota una scheda
  buona inventata; uno `stato` fuori da 200-599 si rifiuta con 400; `Richieste()` / `GET /_prova/richieste` per i
  controlli (anche Authorization, Content-Type e Accept); `GET /_prova/salute`. Dalla 107 è un
  container dell'istanza del banco e lo usa lo scenario browser `assistente-salva` (sezione «Assistente: configurazione»).
- **Test:** `internal/assist/modello_test.go`; RIP-H-45, RIP-H-46 e RIP-H-47 restano parziali (pagine e trascrizione
  nelle 107-108), senza segno `// inventario:`.

## Assistente: configurazione (slice 107, ADM-11)

- **Dove:** `internal/assist/config.go` (chiavi, lettura, glossario, indirizzo), `internal/assist/impostazioni.go` (`Impostazioni`:
  pagina, salvataggio, prova), `internal/web/assistente.go`, `pagine/assistente.html`. Chi decide: **lo standalone**
  (`AssistLive`, `Assist.Config`, `Assist.Glossary`); la raccolta dei dettati della stessa pagina è della 114 (sezione
  «Raccolta dei dettati dalla pagina dell'assistente»).
- **Dati:** `assist.ai.endpoint`, `assist.ai.model`, `assist.stt.endpoint`, `assist.stt.glossary` in `impostazioni` (le chiavi
  dello standalone, l'import le porta); `assist.ai.api_key`, `assist.stt.api_key` in `segreti_provider` (D-03, migrazione 0006).
  `LeggiEstrazione` è il punto da cui il client della 106 (`Collegamento`) prende la configurazione salvata (prova; busta nuova
  dalla 108); `LeggiTrascrizione` per la 109. Si rileggono a ogni uso. Un valore che manca o di soli spazi vale assente.
- **Rotte** (tutte `soloTitolare`, con il guscio): `GET /settings/assistente`; `POST /settings/assistente/estrazione` (`save_ai`)
  e `…/trascrizione` (`save_stt`): salvato → 302 con «Impostazione salvata.», rifiutato → la pagina (200) con gli errori sotto i
  campi e i valori mandati (mai la chiave); `POST /settings/assistente/prova` (`test`) → la pagina (200) con l'esito in
  `#ai-probe` (`text-error` sugli errori). Un guasto del database è la pagina d'errore, con una riga nel registro senza valori.
- **Regole di `Config.put/3`, copiate:** campi del modulo `ai[…]`/`stt[…]`, uno che manca resta il salvato; casella della chiave
  vuota o di spazi = tiene; `clear_secret` `true`/`1` la toglie e vince su una chiave scritta; `on` e ogni altro valore
  fuori da `true/1/false/0/vuoto` è «Valore non valido.» (salvataggio rifiutato); obbligatori sui valori finali indirizzo e modello (estrazione) e indirizzo
  (trascrizione) «non può essere vuoto»; indirizzo come `URI.parse/1` di Elixir (`partiIndirizzo`, misurato): schema
  `http`/`https` («deve cominciare con http:// oppure https://») e host non vuoto («manca l'indirizzo del server»); una chiave
  presente con un indirizzo `http` verso un host che non è `127.0.0.1`, `localhost`, `::1`, `[::1]`, `0:0:0:0:0:0:0:1`
  (confronto esatto) è «una chiave non viaggia in chiaro verso un host remoto» (sui valori finali: anche la chiave tenuta);
  glossario cambiato → una voce per riga (virgola e a capo separano, spazi interni a uno), rifiutato se la forma a una riga
  («, ») supera 2000 caratteri; lunghezze 255/120/255/4000 («Troppo lungo (massimo N caratteri).») solo sui campi cambiati.
  Più errori di un campo dal più recente. Salvato: in una transazione i campi della famiglia (nil = ""), la chiave (nil toglie
  la riga) e `assist.provider_configured` (`assist_provider`, `ai`/`stt`, `ok`) con `family`, `changed` (solo i nomi) e
  `configured`.
- **Prova:** `assist.FraseDiProva` (quella dello standalone, senza clienti) con `Collegamento.Estrai` della 106 (attesa,
  nuovo tentativo D-19, audit `assist.extract` con soli conteggi) e un negozio vuoto. «Il modello ha risposto: «<80 grafemi
  della descrizione>».», «Il modello non è configurato: non è stato chiesto niente.», «Il modello ha rifiutato: <motivo>.»,
  «Il modello ha risposto qualcosa che non è un oggetto JSON.».
- **Chiave e indirizzo non si stampano:** `Configurazione` e `ConfigTrascrizione` hanno `Format` (ogni verbo di fmt) e
  `LogValue` con «***» al posto di chiave e indirizzo (che può portare utente e password).
- **Banco:** con `-dati sintetici-import` `banco su` avvia anche il **modello finto** (`grgo-<nome>-modello`, `banco modello-finto
  -ascolta :8082` dal binario del banco, alias `modello.invalid`, niente porte sull'host; `runtime.json` `modello`; `banco giu`
  lo toglie) e il browser riceve `MODELLO_URL`. HTTP `assistente` (la pagina nelle due app) e `assistente-dipendente`; browser
  `assistente-salva` (rifiuti, prova senza configurazione, e con i dati salvataggio sul modello finto, prova con una risposta
  programmata e con due 500, glossario, chiave verso localhost poi cancellata). **Gira in fondo** (`IN_FONDO` in `banco.mjs`, dopo
  `lettore-qr`): lo standalone non lascia togliere indirizzo e modello, quindi alla fine le due app restano configurate sul
  modello finto (chiavi e glossario sì, tolti nel `finally`; scelta approvata dal coordinatore il 20/11/2026). Per questo
  **un secondo `banco esegui` sulla stessa istanza non è confrontabile:** prima di ripetere il giro l'istanza va rifatta
  (`banco giu` + `banco su`), come già vuole il segno `browser_girato`. `banco giu` toglie `grgo-<nome>-modello` anche dopo un
  giro fermato a metà o un `su` caduto dopo averlo creato (toglie tutti i suffissi di `suffissiContainer`, ignorando quelli
  che non ci sono); la guardia della memoria (sotto 10 GB, sull'host) lo conta come ogni altro container (al più 256 MB).

## Nuova busta con il «Dettato AI» (slice 108, RIP-H-42, RIP-H-43, D-106)

- **Dove:** `internal/web/dettato.go` (pagina), `internal/web/pagine/nuova.html` (riquadro), `internal/assist/dettato.go`
  (`Impostazioni.EstrazioneConfigurata`, `EstraiDettato`), `internal/buste/scelte.go` (`ClientiNoti`), `statici/app.js` e
  `app.css`. Chi decide: **lo standalone** (`#assist-card`, `assist_extract`, `repair_form/1`, `assign_customer_pair/3`,
  `assist_summary/1`, `assist_refusal/2` di `WorkshopLive`), con le D-18, D-20, D-103, D-104 delle 103-106 e la D-106.
- **Riquadro:** con l'estrazione configurata (`LeggiEstrazione(...).Usabile()`, riletta a ogni pagina come il mount dello
  standalone) «1 · Incolla il testo dettato» (`#assist-card`) con «Descrizione libera» (`assist[text]`), il segnaposto dello
  standalone e «✦ Estrai con AI» (`#assist-estrai`), il messaggio in `#assist-status` (`text-error` sui rifiuti); il modulo
  diventa «Inserimento manuale senza AI», chiuso. Senza estrazione (o senza `Dipendenze.Assistente`) «🔒 Dettato AI» come
  prima. Un guasto nella lettura della configurazione è la pagina d'errore anche per `GET /nuova`. Il microfono arriva con le
  109-110.
- **`POST /nuova/estrai`** (personale, con il guscio): un modulo a parte (`#assist-form`, `data-dettato`); **app.js ci copia
  prima dell'invio i campi del modulo della busta** com'è (repair[…], invio, chiave delle foto, avvisi) e `intake_aperto=1`
  se è aperto; al contrario «Genera busta» porta con sé la casella del dettato, che un salvataggio rifiutato rimostra. Con
  delle foto che si stanno ancora salvando nel browser l'estrazione le aspetta come «Genera busta» (`WRITE_WAIT_MS`), e nel
  «giro» con le foto solo in memoria va con fetch (la cronologia resta su `/nuova`). Il negozio (tutti i clienti, oreficerie
  esterne) lo legge la pagina da `buste`, ma solo dopo i rifiuti che non costano: `assist.EstraiDettato` riceve una funzione
  e la chiama dopo «non configurata», «troppo corto», «troppo lungo» (client della 106: D-19, 90 s, audit `assist.extract`
  con soli conteggi; un guasto del negozio è `assist.ErrNegozio`). Il dettato passa per `aCapoUnix` come la casella di
  LiveView; la domanda al modello usa il contesto della richiesta: un browser che se ne va la ferma.
  - **Riuscita:** la pagina torna con il modulo della proposta (`repair_form/1`: nome, telefono, oreficeria segnata se c'è,
    data di oggi, consegna D-18, descrizione, «Busta N — Acconto N € — x» nelle note D-20, preventivo, compro oro; artigiano,
    note interne e codice QR vuoti come in un modulo nuovo; l'avviso del QR azzerato), aperto, con `Proposta.Messaggio()`.
    Invio e chiave delle foto restano: le foto scelte prima restano della busta. Non si salva niente.
  - **Rifiuto:** il messaggio dello standalone e il modulo **com'è arrivato** (valori, invio, chiave), aperto se lo era;
    gli avvisi delle etichette con la regola di «Genera busta»: il codice simile a un'etichetta se è ancora nel campo, le
    buste aperte con il codice di `gemelle_avvisate` (rilette, `buste.GemelleAperteDi`), l'avviso del QR mancante solo
    senza di loro. Senza JavaScript non arriva nessun campo e torna il modulo nuovo con la data di oggi. Con l'estrazione
    tolta dopo aver aperto la pagina la pagina resta com'era all'apertura (riquadro, «Inserimento manuale senza AI»,
    chiuso se non era aperto) con «Nessun modello è configurato: …».
  - Un errore che non è un rifiuto (database) è la pagina d'errore con «dettato: estrazione non riuscita» o «dettato:
    clienti e oreficerie non letti» nel registro: mai dettato, nomi, telefoni o l'errore.
- **D-106** (Stefano, 20/11/2026, aggiornata lo stesso giorno; `assist/nome.go`, `telefonoDellUnico`): senza telefono
  dettato contano i clienti con lo stesso **nome confrontabile** (la chiave del riconoscimento: a parte accenti, spazi,
  apostrofi e maiuscole); se hanno **tutti lo stesso telefono** (`telefono.Normalizza` e poi senza «0039»/«39», così
  «333 1234567» e «+393331234567» sono uguali) si propone quello del primo per nome e id com'è salvato, e il salvataggio
  trova la scheda con quel telefono; con telefoni diversi il campo resta vuoto. Il riconoscimento del nome (105) non cambia.
- **Banco:** browser `dettato-nuova` (`IN_FONDO` in `banco.mjs`, dopo `assistente-salva`, che lascia le due app sul modello
  finto; nell'ordine dei nomi). Senza dati guarda solo «🔒 Dettato AI»; con i dati il riquadro nelle due viste e, sul PC, un
  rifiuto che non tocca il modulo scritto a mano, un'estrazione con una risposta programmata con le chiavi dei due formati
  (corto del Go e lungo dello standalone) e il salvataggio di una busta propria del 2025 (8108/25 nello standalone,
  `SINT-DETTATO-108-desktop`). Differenze attese: D-18 `estratto.consegna` e D-20 `estratto.note` (`bench/deviazioni.json`).
  Il microfono dello standalone (trascrizione configurata da `assistente-salva`) non si guarda. Il livello HTTP non vede
  il riquadro: gira prima del browser, quando le app non sono ancora configurate; `nuova.json` resta com'è (deviazione dal
  piano approvata dal coordinatore il 20/11/2026).

## Trascrizione, parte server (slice 109, RIP-H-44, RIP-H-46, RIP-H-47)

- **Dove:** `internal/assist/trascrizione.go` (interfaccia, motori, rifiuti, `Impostazioni.Trascrivi`),
  `internal/assist/silenzio.go` (`ConSilenzio`), `internal/web/trascrizione.go` (`POST /nuova/trascrivi`),
  `tools/banco/modellofinto` (trascrittore finto su `/stt`). Chi decide: **lo standalone** (`Assist.transcribe/3`,
  `Assist.Transcriber`, `Assist.Audio`, `Providers.LocalWhisper`, l'upload `:dictation` e `handle_dictation/3` di
  `WorkshopLive`). Il microfono e la pagina arrivano con la 110.
- **`Transcriber`** (`Trascrivi(ctx, audio, tipo, cfg) (string, error)`): il testo come l'ha scritto il motore, oppure
  `ErrTrascrittore{Motivo}`. Due motori: **`ServerEsterno`** (`LocalWhisper`: POST `<indirizzo senza spazi e «/» finali>/stt`
  con la clip nuda nel corpo, `Content-Type` il tipo normalizzato, `Accept: application/json`, **`X-Gestrip-Glossario`
  sempre, anche vuota**, più `Accept-Encoding: gzip` e `User-Agent` che Go aggiunge da sé, con `GlossarioPerLaRete` (la forma a una riga; i 2000 caratteri li fa rispettare il salvataggio
  della 107, l'invio non taglia, come lo standalone), `Authorization: Bearer` solo con una chiave; niente proxy, redirect o
  keep-alive (`trasportoModello` della 106); **attesa 35 s** (`AttesaTrascrizione`, scadenza di tutta la richiesta; lo
  standalone la dà a hackney come `recv_timeout`); solo il 200 con `{"text": <stringa>}` vale, al più 1 MiB) e
  **`TrascrittoreFinto`** (il motore finto dei test: testo, errore o panic, conta le chiamate).
- **`Impostazioni.Trascrivi(ctx, audio, tipo, chi)`** → `Trascrizione{Testo, NienteVoce}`. Nell'ordine, senza chiedere niente e
  senza audit: `ErrTrascrizioneNonConfigurata` (`LeggiTrascrizione(...).Usabile()`, riletta a ogni clip), `ErrClipCorta` sotto
  **2000 byte** (`ClipMinima`), `ErrFormatoAudio` se il tipo, senza parametri, spazi e maiuscole (`TipoAudio`), non è
  `audio/webm`, `audio/ogg`, `audio/mp4`, `audio/mpeg`, `audio/wav`, `audio/x-wav`. Poi il motore (`i.Trascrittore`, il server
  esterno se nil; un panic o un errore che non è `ErrTrascrittore` è `stt:provider non raggiungibile`, il rescue di `ask/3`), il
  testo senza spazi ai bordi, vuoto = **niente voce**, e la riga **`assist.transcribe`** (risorsa `assist`, id `stt`):
  `ok` con `{"bytes", "no_speech"}`, `error` con `{"bytes", "reason"}`. Motivi: `stt:http:<stato>`, `stt:transport:<genere>`
  (come la 106: `::timeout`, `::closed`, `::econnrefused`…), `stt:risposta non riconosciuta`, `stt:provider non raggiungibile`.
- **Messaggi** (`MessaggioDiTrascrizione`, `Trascrizione.Messaggio`): «Nessuna trascrizione è configurata: scrivi a mano e premi
  Estrai.», «⚠ Registrazione troppo breve.», «⚠ Questo browser ha registrato in un formato che non so inoltrare.», «⚠ Trascrizione
  non disponibile, scrivi a mano e premi Estrai.», «🔇 Non ho sentito nulla, riprova.», «✓ Trascritto. Controlla e premi «✦ Estrai
  con AI».».
- **`POST /nuova/trascrivi`** (personale come `/nuova`, `rottaConFile` con `csrf.ModuloConFile`: token in testa al corpo o in
  `x-csrf-token`, prima di un byte della clip; corpo al più 25 MiB + 1 MiB): una sola parte con un file, il campo **`dictation`**
  (il suo `Content-Type` è il tipo della clip, `application/octet-stream` se manca); un file di un altro campo o altre parti dopo
  la clip → 400; **oltre 25 MiB** (`ClipMassima`) la lettura si ferma → **413** (lo standalone non dice niente nella pagina); un
  modulo senza file è una clip vuota («troppo breve»). Tempo per pezzo come le foto; **finita la clip la scadenza di lettura
  si toglie** (`togliScadenzaLettura`, dalla 118b comune con le foto), altrimenti scadeva durante l'attesa del trascrittore e cancellava la
  richiesta dopo 10 s invece di 35 (revisione della 109). **Al più 2 clip per istanza e 1 per account** (`clipInCorso`, dalla
  ricezione alla fine della trascrizione); oltre, subito «⚠ Trascrizione non disponibile…» senza leggere la clip. Arrivata la
  clip, **la sessione si ricontrolla** (revocata → `/login`, la clip non parte; non riletta → pagina d'errore). Risposta **JSON, sempre 200, `Cache-Control: no-store`**:
  `{"tipo":"ok","messaggio":"✓ Trascritto…","testo":…}` o `{"tipo":"error","messaggio":…}` (anche «🔇 Non ho sentito nulla…»).
  Il testo lo aggiunge in fondo alla casella la pagina della 110 (`append_dictated/2`: casella senza spazi ai bordi, uno spazio,
  il testo). Un guasto del database è la pagina d'errore con «dettatura: trascrizione non riuscita» nel registro.
- **Riservatezza (RIP-H-47):** la clip sta solo in memoria (letta dalla parte multipart, mai `ParseMultipartForm`, quindi niente
  file temporanei; il test lo prova con un `TMPDIR` vuoto), in un buffer che raddoppia azzerando quelli lasciati indietro
  (`leggiClip`), e si azzera dopo l'uso (restano i pochi KiB dei buffer di lettura di net/http e mime/multipart); un motore
  in panic lascia nel registro solo famiglia e tipo («assist: il motore della trascrizione è andato in panic», `famiglia=stt
  tipo=…`, `Impostazioni.Registro`); testo, glossario, chiave e byte mai in log,
  audit, errori o messaggi (`TestPrivacyTrascrizione`: 500 e 200 che ripetono testo, glossario e chiave, attesa scaduta, rete giù,
  motore in panic o con un errore che li porta, byte oltre il Content-Length; `slog` e `log` catturati).
- **Silenzio ai bordi (`ConSilenzio`):** mezzo secondo di campioni a zero prima e dopo un WAV PCM a 16 bit (qualunque frequenza e
  canali; gli altri pezzi del RIFF non si copiano; un `data` più lungo del file vale per i byte che ci sono). Accetta al più 48 kHz,
  8 canali e `ClipMassima` byte di campioni: alloca dalla dimensione vera, al più `ClipMassima` più i due silenzi. Serve al motore
  locale della T5.1 con il WAV della 110 (D-25); **il server esterno riceve la clip com'è**, come lo standalone (domanda G).
- **Trascrittore finto:** lo stesso server del modello finto (stesso container del banco, `modello.invalid:8082`): `POST /stt`
  (`{"text": …}`, a coda vuota `TestoTrascritto`), `POST /_prova/risposte-stt` (stessi campi delle risposte del modello;
  `contenuto` è il testo), `GET /_prova/richieste-stt` (intestazioni, `con_glossario`, `byte`, `multipart`; mai la clip);
  `ProgrammaSTT` e `RichiesteSTT` per i test Go. Dopo `assistente-salva` le due app hanno la trascrizione puntata lì.
- **Banco:** nessuno scenario in questa slice (deviazione dal piano approvata dal coordinatore il 20/11/2026): lo standalone
  riceve la clip solo con l'upload LiveView (niente HTTP da confrontare) e al livello HTTP le app non hanno ancora la
  trascrizione configurata. Il confronto lo fa uno scenario browser della 110, dopo `assistente-salva`.
- **Test:** `internal/assist/trascrizione_test.go`, `internal/web/trascrizione_test.go`, `tools/banco/modellofinto`
  (`TestTrascrittoreFinto`). RIP-H-44, RIP-H-46, RIP-H-47 restano parziali (microfono e pagina nella 110), senza segno.

## Microfono nella nuova busta (slice 110, RIP-H-44, D-25)

- **Dove:** `internal/web/statici/app.js` (il blocco «🎤 Detta a voce»), `pagine/nuova.html`, `internal/web/dettato.go`
  (`microfonoConfigurato`), `internal/assist/dettato.go` (`Impostazioni.TrascrizioneConfigurata`), `app.css`. Chi decide: **lo
  standalone** (`#assist-mic` e l'upload `:dictation` di `WorkshopLive`, il hook `assets/js/dictation.js`) con la **D-25**.
- **Pagina:** con l'estrazione **e** la trascrizione configurate (`assist_stt?`, `LeggiTrascrizione(...).Usabile()` riletta a ogni
  pagina, letta solo se c'è il riquadro) `#assist-form` ha `<button id="assist-mic" type="button" aria-label="Detta a voce">🎤 Detta
  a voce</button>` prima di «✦ Estrai con AI» e `<input id="assist-clip" type="file" hidden data-trascrivi="/nuova/trascrivi">`
  (senza nome: non va a `/nuova/estrai`; è il campo dell'upload LiveView dello standalone). Un guasto nella lettura è la pagina
  d'errore, come per l'estrazione. Senza JavaScript il pulsante non fa niente.
- **Registrazione (app.js), regole di `dictation.js`:** contesto non sicuro → «⚠ Microfono non disponibile: contesto non sicuro
  (HTTP o certificato non valido), il browser non espone il microfono.»; senza `navigator.mediaDevices.getUserMedia` (e, nel Go,
  senza AudioWorklet) → «⚠ Microfono non disponibile su questo dispositivo o browser.»; un secondo tocco mentre si chiede il
  permesso non fa niente; `getUserMedia({audio: true})` rifiutato → «⚠ Microfono negato: <messaggio del browser> — scrivi a mano.»;
  in ascolto «🔴 Sto ascoltando… (tocca per fermare)»; sotto **600 ms** «⚠ Troppo breve, riprova.» e niente invio. I messaggi
  vanno in `#assist-status` (al più 200 grafemi, `text-error` sui rifiuti).
- **D-25:** niente MediaRecorder. Un **AudioWorklet** (codice in app.js, caricato da un indirizzo `blob:`) copia il canale (il nodo
  mescola gli altri: `channelCount: 1`, `explicit`) a pezzi di 4096 campioni; la pagina li **ricampiona a 16 kHz mentre
  arrivano** (`Ricampionatore`: media dei campioni che cadono nell'intervallo di ogni campione d'uscita, un filtro a scatola; con un
  ingresso più lento il campione si ripete) in PCM a 16 bit, così in memoria restano 32 KB al secondo. Al secondo tocco il flusso
  si ferma, il processore manda l'ultimo pezzo (o si va avanti dopo 1 s) e `wav()` scrive **RIFF/WAVE, fmt di 16 byte (PCM, 1
  canale, 16000 Hz, 32000 byte/s, blocco 2, 16 bit), data**. Arrivata a 25 MiB (`assist.ClipMassima`, circa 13 minuti) la
  registrazione si ferma da sola. La clip («dettato», `audio/wav`) va in `#assist-clip` con un DataTransfer e un `change`.
- **Invio:** il `change` di `#assist-clip` (registrata o scelta come file) manda un FormData con **`_csrf_token` per primo** e poi
  `dictation` a `POST /nuova/trascrivi` (slice 109, risposta invariata), mostra «⏳ Trascrivo…», svuota il campo. Una fetch finita
  su `/login` (sessione revocata, redirect seguito) porta a `/login`; una risposta che non è il JSON della 109 (413 oltre 25 MiB,
  pagina d'errore, rete giù) è «⚠ Trascrizione non disponibile, scrivi a mano e premi Estrai.» (lo standalone non dice niente per
  il 413). Con `tipo: "ok"` il testo va in fondo alla casella come `append_dictated/2` (casella vuota: il testo; altrimenti la
  casella senza spazi ai bordi, uno spazio, il testo), poi il messaggio.
- **Riservatezza:** niente audio in IndexedDB, localStorage o sul server (109); i campioni restano in memoria fino alla clip, il
  campo si svuota appena la clip è nel modulo da mandare.
- **Revisione:** `gs:pagina` butta la registrazione di un pulsante che non c'è più (`scarta`, senza invio) e libera l'avvio;
  una traccia che finisce da sé (`ended`) ferma e manda la clip; mentre una clip è al server (`trascrivendo`) pulsante e campo
  non fanno niente.
- **Banco:** due scenari browser in fondo (`IN_FONDO`, dopo `assistente-salva`, che lascia la trascrizione sul trascrittore
  finto), con `RIP-H-44`: **`dettato-clip`** (il confronto del caricamento di una clip spostato dalla 109: un file sintetico sul
  campo file di `#assist-form` delle due app; troppo corta, formato di testo, niente voce, trascrittore a 500, riuscita in una
  casella con gli spazi ai bordi; messaggio, rosso, casella, richieste e tipo al finto, righe `assist.transcribe`) e
  **`dettato-microfono`**, con il **microfono finto di Chromium** (`--use-fake-device-for-media-stream`,
  `--use-fake-ui-for-media-stream`, `--use-file-for-fake-audio-capture=/banco/fotocamere/microfono.wav`, `ARGOMENTI_IN_FONDO`;
  provato con l'immagine `grgo-banco-browser:1.58.2` il 21/11/2026): `microfono.wav` lo scrive `scriviFotocamere` (`microfono.go`:
  3 s di un tono a 440 Hz, mono, 16 kHz). Uno script prima di quelli della pagina tiene flussi e contesti audio e dopo ogni caso
  si guarda che siano spenti (`*.rilascio`). Tocco breve, registrazione di 2 s (testo in fondo alla casella) e seconda ripresa
  sulla stessa pagina, un tocco dopo il microfono negato, microfono negato,
  contesto non sicuro e browser senza microfono (questi tre cambiando la pagina prima del tocco). Il trascrittore finto descrive
  la clip WAV che riceve (`modellofinto.DescriviWAV`: formato e **tono** stimato dai passaggi per lo zero con isteresi; `wav` e
  `tono_hz` in `/_prova/richieste-stt`, mai i byte): differenza attesa **D-25** su `detta.clip` (standalone `audio/webm`, Go
  `audio/wav, PCM 16000 Hz, 1 canale, 16 bit, tono di 440 Hz circa`), che prova anche il ricampionamento (un WAV a 16 kHz con i
  campioni di un'altra frequenza darebbe un altro tono).
- **Test:** `internal/web/microfono_test.go` (pulsante e campo, guasto della lettura, righe di app.js), `internal/assist/dettato_test.go`
  (`TestTrascrizioneConfigurata`), `tools/banco/modellofinto/wav_test.go`, `tools/banco/fotocamera_test.go` (`TestMicrofonoFinto`).
  Il comportamento di app.js nel browser lo provano i due scenari (il repo non fa girare JavaScript nei test Go).

## Sidecar dell'IA (slice 111, PIANO §1.8)

- **Dove:** `internal/sidecar` (`sidecar.go`: `Comando`, `Tempi`, `Supervisore`; `figlio.go`, `figlio_linux.go`:
  avvio e arresto del processo), `internal/apparecchio` (le righe `sidecar_*`), `cmd/gestrip/main.go` (`serve`). Chi
  decide: **PIANO §1.8** e il piano della T4.10 (riga 111, risposte A e G, nota 8): lo standalone non avvia processi
  del modello (parla solo con un server già acceso, `LocalChat`).
- **Supervisore generico:** programma assoluto, argomenti (`{porta}` diventa la porta), porta da 1024 a 65535 su
  `127.0.0.1`, percorso di salute (di default `/health`, controllato anche con `url.Parse`); `{porta}` deve stare in
  almeno un argomento. Il sidecar dell'estrazione può non essere `llama-server`
  (risposta A). Il figlio parte con **solo l'ambiente del `Comando`** (di default vuoto: l'ambiente di GestRip non passa),
  cartella `/`, senza standard input né output (`/dev/null`), in un **gruppo di processi suo** e con **Pdeathsig
  SIGKILL** (la goroutine che fa `Start` resta sul suo thread fino a `Wait`, come in `imaging` e `figlitest`).
- **Ciclo (`Lavoro`):** porta già occupata → il figlio non parte (la salute risponderebbe per un altro server); avvio
  → GET di salute ogni `PassoAvvio` finché dà **200** (llama-server dà 503 mentre carica) **e** la porta è del figlio
  (`ascolto_linux.go`: in `/proc/net/tcp` e `tcp6` sulla porta ascoltano solo socket su 127.0.0.1, ognuno aperto da un
  processo del gruppo del figlio secondo `/proc/<pid>/fd`; revisione della 111, M2), al più `Avvio`; un 302 non vale; pronto →
  GET ogni `Controllo` (con lo stesso controllo della porta), `Malato` fallite di fila lo riavviano; figlio uscito (anche durante l'avvio) → si riprova.
  Attese prima di ogni nuovo avvio: `AttesaMinima`, poi il doppio, fino a `AttesaMassima`; un figlio rimasto pronto
  almeno `Stabile` riporta l'attesa al minimo. Non si arrende mai e non torna errori: **GestRip resta su**. Default
  (`TempiDiDefault`): avvio 3 min, passo 0,5 s, controllo 10 s, risposta 5 s, malato 3, attese da 1 s a 5 min,
  stabile 10 min, arresto 10 s.
- **Arresto (fine del contesto):** SIGTERM al gruppo e al figlio, SIGKILL dopo `Arresto`, e a figlio raccolto SIGKILL al
  gruppo per i nipoti rimasti (anche quando il figlio cade da solo). `Lavoro` torna solo a figlio raccolto. Un nipote
  che si fa un gruppo suo (Setsid) sfugge, come in `figlitest`; sull'apparecchio lo prende il cgroup del servizio
  systemd. Se GestRip muore di colpo (SIGKILL) il figlio muore per Pdeathsig, i nipoti no (stesso limite).
- **Registro (RIP-H-47):** solo `sidecar=<nome>`, pid, esito (`codice N`, `segnale killed`), attese, porta occupata,
  genere dell'errore d'avvio (`non trovato`, `permesso negato`, `errore`); mai argomenti, ambiente, percorsi o quello
  che il figlio scrive (`TestRegistroSenzaDati`).
- **Configurazione, spenta di default:** nel file dell'apparecchio (sezione «Configurazione della macchina»).
  L'estrazione ha **la ricetta fissa** della slice 203 (sezione qui sotto); la trascrizione (fuori dalla v1) ha ancora la
  riga libera: `sidecar_trascrizione = <programma assoluto> <argomenti…>` (separati da spazi, niente virgolette),
  `sidecar_trascrizione_porta = N`, `sidecar_trascrizione_salute = /percorso` (facoltativa); le due prime righe vanno
  insieme. La stessa porta per le due famiglie è rifiutata, e così una porta fra quelle effimere del sistema (slice
  203); una riga sbagliata ferma l'avvio come ogni altra del file. Senza righe `serve` non avvia
  niente. `serve` fa girare un supervisore per sidecar fra i lavori in sottofondo e lo aspetta all'uscita, prima di
  chiudere il database. **Collegamento all'assistente:** dalla slice 201e-1 (D-217) il sidecar dell'estrazione è
  l'AI del negozio dell'assistente (sezione «Assistente e AI del negozio» più sotto); la trascrizione parla ancora solo
  con l'indirizzo delle impostazioni (107).
- **Test:** `internal/sidecar/sidecar_linux_test.go` con il **figlio finto** (il binario dei test con
  `sidecar-finto <modo> <porta>`: sano, lento, malato, singhiozzo, muto, mai, sordo, nonno, ambiente, chiacchierone,
  appeso, rinvia, ovunque, cede) e
  il **supervisore finto** (`sidecar-supervisore`, per Pdeathsig); `cmd/gestrip/sidecar_linux_test.go` (serve avvia,
  ferma, sopravvive a un sidecar che non parte e lo ferma quando cade una faccia); `internal/apparecchio` (`TestSidecar`). Attese di prova di 10-40 ms
  vere; i test aspettano condizioni (al più 20 s), mai una durata fissa come prova. **Porte dei test a caso fra 20000 e
  32000** (provate con Listen), mai con la porta 0: una porta effimera sotto carico può andare a una connessione in
  uscita prima che il figlio la apra (revisione della 111, M1). Le asserzioni esatte sulle attese contano solo le cadute
  volute; uno zombie conta come morto.
- **Corsa vera:** `TestSidecarVero` (`vero_linux_test.go`) parte solo con `GESTRIP_SIDECAR_VERO` e
  `GESTRIP_SIDECAR_VERO_PORTA` (dalla slice 203 sopra 1024 e sotto 32768, fuori dall'intervallo effimero di default come
  le porte dei sidecar; mai le porte di gestrip-switch e llm-switch): mai in `scripts/check` né in CI. Il comando, sotto
  `systemd-run --user --scope` con limiti, è nella ricevuta 111 (porta d'esempio 27391 dalla slice 221; la ricevuta dice
  perché allora era 47391).

## Ricetta fissa dell'estrazione (slice 203, D-206)

- **Dove:** `internal/apparecchio/estrazione.go` (ricetta, controllo del programma, porte effimere, controllo prima
  dell'avvio), `internal/modelli/ricordo.go` (`Ricordo`), `internal/modelli/verifica.go` e `scarica.go`
  (`ControllaCartella`), `internal/sidecar` (`Comando.PrimaDiAvviare`, `Motivo`, `FaseControllo`). Chi decide: D-206
  (coordinatore, 16/12/2026, con le aggiunte dopo la revisione) e il piano della T5.1 (riga 203). Lo standalone non avvia
  il modello: niente da copiare.
- **Righe del file dell'apparecchio:** `sidecar_estrazione_modello = NOME` (una voce del catalogo **incorporato** della
  202: un nome che non c'è ferma la lettura, e con il catalogo vuoto di oggi, D-198, lo dice), `sidecar_estrazione_programma
  = /percorso/assoluto/llama-server`, `sidecar_estrazione_porta = N` (le tre insieme: il messaggio dice quale manca),
  `sidecar_estrazione_salute` facoltativa, `modelli_cartella = /cartella` facoltativa (di default `/var/lib/gestrip-models`;
  assoluta, pulita, non la radice; la usa anche `gestrip modelli` senza `-cartella`). La vecchia riga libera
  `sidecar_estrazione = …` della 111 si **rifiuta** e il messaggio dice di usare `_modello` e `_programma`.
- **Chi controlla cosa alla lettura:** `serve` (e `apparecchio.Leggi`) controlla tutto: forma delle righe, programma sul
  disco, nome nel catalogo, porte fuori dall'intervallo effimero. I comandi che non avviano sidecar (i link della console
  con `IndirizzoInterno`, `gestrip modelli` con `CartellaModelli`) leggono con `Regole.SoloForma`: solo la forma, niente
  disco, `/proc` o catalogo, e nessun sidecar composto (revisione B2).
- **Programma:** assoluto, **file regolare ed eseguibile** (almeno un bit x), controllato alla lettura del file; un
  messaggio per ciascun caso (non esiste, non è un file regolare, non è eseguibile). **Un collegamento si segue** (`os.Stat`):
  va bene se porta a un file regolare eseguibile, perché `/opt/gestrip/current/` sarà probabilmente un collegamento alla
  versione installata; nel `Comando` resta il percorso scritto. Se l'utente del servizio non può eseguirlo, lo dice il
  supervisore a ogni tentativo («permesso negato»).
- **Argomenti, sempre gli stessi** (`ArgomentiEstrazione`, quelli della corsa vera della 112): `-m <cartella>/<file della
  voce> --host 127.0.0.1 --port {porta} --device none -ngl 0 -t 4 -c 2048 -np 1 --jinja --reasoning off -n 256
  --cache-ram 0`. `-t` è `ThreadEstrazione` (4, come le prove: **si rivede con le misure della 207 sul mini PC**), `-c` è
  `ContestoEstrazione`. Ambiente del figlio: solo `CUDA_VISIBLE_DEVICES=` vuoto (`AmbienteEstrazione`).
- **Solo con un modello verificato:** prima di **ogni** avvio il supervisore chiama `Comando.PrimaDiAvviare` (gancio
  generico: `sidecar` non conosce `modelli`). Per l'estrazione il gancio fa, nell'ordine:
  1. `modelli.ControllaCartella` (lo stesso controllo della 202, in sola lettura: la cartella stessa deve essere una
     cartella vera e non un collegamento, non scrivibile dal gruppo né dagli altri, dell'utente del processo; le cartelle
     sopra non si guardano). Assente → `cartella dei modelli assente`, altrimenti → `cartella dei modelli non sicura`;
  2. la verifica del file della voce (`Ricordo.Verifica`): non scaricato, non un file regolare (anche un collegamento),
     dimensione o SHA-256 diverse, illeggibile.

  Se uno dei due non passa il figlio **non parte**, il registro scrive `motivo="modello non verificato: <motivo>"` (testi
  fissi: `non scaricato`, `dimensione sbagliata`, `impronta SHA-256 sbagliata`, `non è un file normale`, `file
  illeggibile`, `cartella dei modelli assente`, `cartella dei modelli non sicura`; mai percorsi né impronte; un errore del
  gancio che non è un `sidecar.Motivo` diventa `motivo=errore`) e si riprova con le attese crescenti, come un avvio
  fallito. GestRip resta su.
- **Ricordo della verifica solo in memoria** (`modelli.Ricordo`, mai su file): alla prima verifica di ogni processo lo
  SHA-256 si calcola sempre; dopo, solo se cambia uno fra dispositivo, inode, dimensione, ora di modifica e ora di cambio
  (ctime: `Chtimes` non lo rimette indietro), o la voce o la cartella. La chiave viene da `f.Stat()` del file aperto che
  si legge, prima e dopo il calcolo (revisione B3): si ricorda solo se le due sono uguali, con la chiave di dopo. Si
  ricordano `Buono` **e** `ImprontaDiversa` (revisione M1: un file rovinato e fermo non si ricalcola a ogni tentativo);
  gli altri esiti costano uno stat e si guardano ogni volta. Fuori da Linux non ricorda niente.
- **Non blocca:** il gancio gira nel supervisore (lavoro in sottofondo di `serve`, fase `controllo`), con il contesto
  dei lavori: `serve` è su prima che finisca, e l'arresto interrompe lo SHA-256 fra un MiB e l'altro.
- **Finestra scoperta:** fra la verifica e l'apertura del file da parte di llama-server (pochi millisecondi) il file può
  cambiare. Il codice garantisce solo questo: subito prima della verifica la cartella dei modelli non è un collegamento, è
  dell'utente del servizio e il gruppo e gli altri non possono scriverci (le cartelle sopra non si guardano). Quindi
  entrare nella finestra può solo l'utente del servizio, root o chi controlla una cartella sopra; il primo può comunque
  cambiare il programma o il database, root può tutto, e le cartelle sopra le crea l'installer per root. La verifica
  protegge da un file rovinato o sbagliato, non da loro.
- **Porte fuori dall'intervallo effimero:** `sidecar_*_porta` (estrazione e trascrizione) fra le porte che il sistema dà
  alle connessioni in uscita si rifiuta: si legge `/proc/sys/net/ipv4/ip_local_port_range` (se non si legge,
  32768-60999). Il messaggio dice l'intervallo e gli spazi liberi da 1024 a 65535 che non sono vuoti («scegline una fra
  1024 e 32767 o fra 61000 e 65535»); se non ce n'è nessuno, dice di allargare o spostare `ip_local_port_range`
  (revisione B1). Porte d'esempio: **27301** (estrazione) e **27302** (trascrizione), sopra 1024, sotto 32768, assenti da
  `/etc/services` e diverse da quelle di GestRip. Le facce di `serve` stanno fuori dall'intervallo effimero dalla slice 221
  (27101 e 27102, sotto).
- **Test:** `internal/apparecchio/estrazione_test.go` (ricetta e argomenti esatti, righe mancanti, riga libera
  rifiutata, programma relativo/assente/cartella/non eseguibile/collegamento, nome fuori catalogo e catalogo vuoto,
  cartella dei modelli, porte effimere con l'intervallo iniettato e gli estremi del messaggio, lettura dell'intervallo,
  gancio con cartella insicura/collegamento/assente e modello assente/diverso/buono/illeggibile, registro senza percorsi né
  impronte con il supervisore vero, `SoloForma` con `IndirizzoInterno` e `CartellaModelli`),
  `internal/modelli/ricordo_linux_test.go` (ricordo di `Buono` e `ImprontaDiversa`, file cambiato durante il calcolo,
  `ControllaCartella`), `internal/sidecar/controllo_linux_test.go` (gancio che rifiuta, errore con percorso, gancio che
  passa con fase e avvii controllati dentro il gancio, gancio lungo e arresto), `cmd/gestrip/sidecar_linux_test.go`
  (`serve` con la ricetta: il llama-server finto è un collegamento `llama-server-finto` al binario dei test, che legge il
  modello atteso da un file accanto e accetta solo gli argomenti e l'ambiente esatti; modello diverso → mai partito anche
  a file fermo, poi rimesso → parte; riga libera rifiutata) e `modelli_linux_test.go` (`modelli_cartella` usata senza
  `-cartella`, `-cartella` prima). Catalogo e intervallo effimero di prova si passano con `apparecchio.LeggiCon` e
  `Regole` (in `serve` con i campi dei test `opzioniServe.catalogo` ed `effimere`), mai con una riga del file né
  dalla macchina.

## Assistente e AI del negozio (slice 201e-1, D-217)

- **Priorità (D-197, D-217):** con il sidecar dell'estrazione configurato (righe `sidecar_estrazione_*`) l'estrazione
  del dettato e «✦ Prova il modello» vanno solo a lui; l'indirizzo della pagina Assistente vale solo senza sidecar
  («spento» della D-197 = non configurato). Il sidecar in avvio o giù dà `assist.ErrLocaleInAvvio` o
  `assist.ErrLocaleGiu` (tutti e due `ErrLocaleNonPronto`), con le frasi di `MessaggioDiRifiuto`, **mai** il remoto:
  nessuna richiesta, nessun audit. `EstrazioneConfigurata` è vera con il sidecar configurato (il riquadro del dettato
  resta). Sul locale la chiave è sempre vuota (quella remota non ci va mai) e `SoloLocale` è acceso (solo loopback).
- **Interfaccia per un modello qualsiasi (D-198):** `assist.MotoreLocale` (`Stato() StatoLocale`, `Indirizzo()`,
  `Modello()`) nel campo `Impostazioni.Locale`; la scelta sta nel punto unico `Impostazioni.estrazione()`, usato da
  `EstrazioneConfigurata`, `EstraiDettato` e `Prova`. Il contratto è lo stesso per ogni modello: `POST
  /v1/chat/completions` con la scheda nel formato corto (D-103) e `GET /health` per il supervisore; niente rami per un
  programma o un modello.
- **Adattatore:** `cmd/gestrip/motore_locale.go` (`motoreDelSidecar`) avvolge il `*sidecar.Supervisore` dell'estrazione
  con `apparecchio.Configurazione.ModelloEstrazione` (il nome della voce del catalogo della ricetta fissa, senza righe
  nuove). `serve` prepara i supervisori prima delle facce, collega quello con `Nome == apparecchio.SidecarEstrazione` e
  li fa partire con gli altri lavori: `Locale` è già fissato quando le facce servono la prima richiesta. Fasi:
  `pronto` → pronta; `controllo`, `avvio` e `spento` → in avvio; `attesa`, `arresto` (e una fase sconosciuta) → giù.
  Perché: `spento` in serve c'è solo fra l'apertura delle facce e la partenza del supervisore (pochi istanti
  all'accensione) o alla chiusura, e non è un guasto da far chiamare il tecnico; `attesa` segue sempre un avvio fallito
  o una caduta, con il motivo nella pagina, quindi «giù» anche se il supervisore riprova da solo (la frase del dettato
  dice prima di riprovare fra qualche minuto).
- **Pagina:** con il sidecar configurato la spia `#ai-state` dice «Usa l'AI del negozio» (verde da pronta) al posto
  di «Configurato»/«Non configurato», che varrebbero per il server indicato, non usato; la riga `#ai-local` «AI del
  negozio: pronta / in avvio / giù» solo con il sidecar configurato, letta
  all'apertura (link «Aggiorna», niente polling, niente JavaScript), con `sidecar.Stato.UltimoMotivo` tra parentesi
  quando non è pronta: testi fissi del supervisore (il testo di un `Motivo`, «controllo prima dell'avvio non riuscito»
  per ogni altro errore del controllo, «porta occupata», «il programma non parte (…)», «il server non è pronto entro 3
  minuti» con la durata in italiano, «il server è uscito…», «il server non risponde alla salute»), mai percorsi,
  impronte o PID; si azzera quando il figlio è pronto e non cambia alla chiusura di GestRip. Niente interruttore della trascrizione locale (D-199).
- **Audit:** `assist.extract` ha `motore: locale|remoto` (etichetta fissa): `locale` è il sidecar dell'estrazione,
  `remoto` è l'indirizzo della pagina Assistente, anche quando punta a questa macchina (127.0.0.1, localhost).
- **Testi:** l'introduzione e il testo dell'estrazione dicono dell'AI del negozio e che il server indicato deve servire
  un modello addestrato per GestRip (D-103, nota 7); i segnaposto non nominano più Ollama né qwen2.5. Banco: deviazioni
  D-217 su `assistente` (HTTP, passo 2) e `assistente-salva` (browser, `pagina.intro`, `pagina.ai.campi`); lo scenario
  solo Go `assistente-ai-negozio` guarda che senza sidecar `#ai-local` non ci sia (senza sidecar la spia resta quella
  di prima). Gli stati pronta, in avvio e giù non si
  vedono nel banco (catalogo vuoto, D-198): li provano `internal/assist/locale_test.go`,
  `internal/web/assistente_locale_test.go` e `cmd/gestrip/motore_locale*_test.go` (il llama-server finto risponde
  anche a `/v1/chat/completions`, 401 con una chiave).

## Seconda serratura e conferma degli indirizzi remoti (slice 201e-2, D-221)

Solo Go (nota 8 di `docs/domande-aperte.md`, ora fra le risposte). Lo standalone controlla gli indirizzi dell'assistente
solo al salvataggio della pagina; l'import copia `assist.ai.*` e `assist.stt.*` come sono. Un database sorgente ritoccato
a mano potrebbe quindi portare nel Go una chiave con un indirizzo `http` remoto, o un indirizzo che il titolare non ha mai
scelto in questa installazione.

- **Dove:** `internal/assist/remoto.go`. `Impostazioni.indirizzoInUso`, chiamato da `estrazione()` e `trascrizione()`,
  svuota l'indirizzo (famiglia non configurata: niente richieste, niente audit). Da lì seguono `EstrazioneConfigurata`,
  `TrascrizioneConfigurata`, `Prova`, `EstraiDettato` e `Trascrivi`, quindi il riquadro del dettato e il microfono
  spariscono come con `SoloLocale`. Con il sidecar dell'estrazione (201e-1) non cambia niente: il remoto
  dell'estrazione non si legge e la pagina non chiede la conferma dell'estrazione.
- **(A) Seconda serratura**, come quella dell'SMTP della 069: una famiglia con la chiave e un indirizzo `http` verso un
  altro computer (`inChiaroAltrove`) non si usa, anche se è confermata. Serve `https` o un indirizzo di questa macchina.
- **(B) Conferma:** un indirizzo remoto (host che non è 127.0.0.1, localhost o ::1; `https` compreso; anche un indirizzo
  senza schema o senza host) si usa solo se è uguale, a parte gli spazi ai bordi e gli a capo (`normaleIndirizzo`), a quello in
  `assist.<famiglia>.remoto_confermato` (`assist.ChiaveConferma`). La conferma la scrivono:
  - `Salva`, nella stessa transazione, **solo** quando l'indirizzo cambia con uno remoto (`confermaDelSalvataggio`).
    «Cambia» vuol dire diverso dopo `normaleIndirizzo`, la stessa forma del confronto con la conferma: il browser toglie
    spazi ai bordi e a capo (anche in mezzo) da una casella di una riga, quindi un indirizzo importato con un `\n`,
    risalvato senza toccarlo, non si conferma da solo (revisione della 201e-2).
    Risalvare il modulo con l'indirizzo invariato non conferma; un indirizzo nuovo di questa macchina toglie la conferma
    vecchia. La riga `assist.provider_configured` resta quella di prima (il suo `configured` guarda i soli campi);
  - il pulsante «Conferma l'indirizzo» (`Impostazioni.Conferma`, `POST /settings/assistente/conferma`, solo titolare,
    con il CSRF): manda la famiglia e l'indirizzo che la pagina mostrava, e conferma solo se è ancora quello salvato,
    remoto, non confermato e non fermato da (A). Altrimenti `ErrNienteDaConfermare` e ritorno alla pagina senza
    scrivere. Riuscito: «Indirizzo confermato.» (D-221) e la riga `assist.remote_confirmed` (risorsa `assist_provider`, id la
    famiglia, dati `{"family": …}`): mai l'indirizzo.
- **Pagina:** sotto la spia della famiglia, `#ai-remote` o `#stt-remote` (un `div` con il testo in uno `span`, così il
  primo paragrafo del riquadro resta il testo della famiglia). Non confermato: «Indirizzo remoto importato: non viene
  usato finché non lo confermi.» e il pulsante (`#ai-confirm`, `#stt-confirm`). Fermato da (A), in rosso e senza
  pulsante: «La chiave verrebbe inviata in chiaro (http) a un altro computer: questo servizio resta spento finché non usi
  https o un indirizzo di questo computer.». La spia dice «Non configurato» in tutti e due i casi. `SoloLocale` non
  cambia la pagina.
- **Limite voluto (perimetro D-221):** la serratura A riguarda solo la chiave. Un indirizzo `http` remoto **senza**
  chiave si può confermare, e da lì dettati e audio viaggiano in chiaro verso quel computer.
- **Import:** le due chiavi `remoto_confermato` sono in `importer.ChiaviSoloGo`: una riga così nella sorgente ferma
  l'import (`settings/chiave_solo_go`, senza il valore nel report).
- **Banco:** il passo `assistente-remoto` della catena (`tools/banco/assistente_remoto.go`, nello standalone prima della
  copia, subito prima dei lavori spenti) scrive con `Settings.put/3` `assist.ai.endpoint =
  https://modello-importato.invalid`, senza modello. Il nome `.invalid` non si risolve: nessuna uscita in rete. Si è scelta
  l'estrazione senza modello e non la trascrizione perché così le due app mostrano lo stesso: estrazione «Non
  configurato» nelle due (lo standalone vuole indirizzo e modello), «🔒 Dettato AI» e niente microfono nella busta nuova,
  la prova «non configurato». Con la trascrizione lo standalone direbbe «Configurato» e, dopo `assistente-salva`, mostrerebbe
  il microfono, il Go no. Restano diversi solo `#ai-remote-text` e `#ai-confirm` nello scenario HTTP `assistente` (D-221
  in `bench/deviazioni.json`); l'indirizzo importato entra in `atteso_dati` di `assistente` e di `assistente-salva`. Lo
  scenario browser solo Go `assistente-conferma` (prima degli scenari in fondo) sul PC tocca «Conferma l'indirizzo» e
  guarda il messaggio «Indirizzo confermato.», il riquadro sparito, spia ancora «Non configurato» (manca il modello) e una riga
  `assist.remote_confirmed` in più; sul telefono, dopo, il riquadro non c'è. `assistente-salva` poi salva il modello
  finto (indirizzo cambiato: confermato) e il suo ripristino resta sul modello finto, che serve agli scenari del dettato
  dopo di lui.

## Limiti di memoria del servizio per l'installer (slice 203)

- Il sidecar dell'estrazione gira **dentro l'unità systemd di gestrip** (figlio di `serve`; con `KillMode=control-group`,
  il default, all'arresto systemd prende anche un nipote sfuggito). L'unità vera la scrive la T5.4: nel repo non c'è.
- **Proposta:** `MemoryMax=5G` (per systemd 5 GiB) e `MemorySwapMax=0` sull'unità. Il calcolo, dai numeri di oggi:
  - llama-server con il modello da 0.8B e `-c 2048`: **1,13 GB** di VmHWM (corsa vera della 112, `--cache-ram 0`), circa
    1,05 GiB;
  - figli delle foto: al più due insieme (`imaging.MaxFigli`), ognuno con RLIMIT_DATA = dati dell'avvio (`base` in
    `internal/imaging/limiti_linux.go`, il VmData all'avvio del figlio: un centinaio di MiB) + **1440 MiB**
    (`imaging.LimitiDelFiglio`), cioè circa 1540 MiB l'uno e 3,0 GiB i due;
  - `gestrip serve`: qualche decina di MB; contiamo 0,2 GiB con le cache.

  Caso peggiore circa **4,3 GiB**; 5 GiB lasciano circa 0,7 GiB, cioè circa il 15% del limite. Il conto è prudente:
  RLIMIT_DATA conta anche la memoria riservata e non toccata, che non è nella cgroup. La cgroup conta invece anche la
  cache dei file letti dal servizio (il modello, il database), che il kernel libera prima di uccidere.
- `MemorySwapMax=0`: un modello che finisce in swap rende la nuova busta lentissima invece di fallire; meglio un errore
  visibile.
- **Da rivedere con la 207** (misure sul mini PC, col modello della v1): i numeri valgono per il 0.8B e per le foto di oggi.
- **Per l'installer (T5.4), decisioni del coordinatore (D-206):**
  - `OOMPolicy=continue` sull'unità: con la `OOMPolicy` di default di systemd (`stop`) un processo ucciso dal kernel per
    memoria fermerebbe tutta l'unità, GestRip compreso; con `continue` GestRip resta su, il supervisore riavvia il
    sidecar e il figlio delle foto caduto è già un errore gestito;
  - l'installer **non scrive la ricetta dell'estrazione prima della 205**: con il catalogo incorporato vuoto (D-198) la
    ricetta ferma `serve` (nome fuori catalogo). I comandi dei link e `gestrip modelli` leggono il file solo nella forma e
    non si fermano.

## Banco del modello (slice 112, RIP-H-54, OPS-08)

- **Dove:** `internal/verifica` (casi, punteggio, riassunto, corsa), `cmd/gestrip/verifica.go` (il comando), casi in
  `bench/modello/` (README). Chi decide: **lo standalone** (`mix assist.bench`, `Assist.Bench`) per il punteggio, il Go
  (D-103, domanda F) per la richiesta.
- **Comando:** `gestrip verifica-modello -indirizzo URL -modello NOME [-casi FILE,…] [-oreficerie NOMI] [-per-categoria N]`.
  Senza `-casi` usa i quattro banchi di `bench/modello/` (B, C, D, D2, 1720 casi), che dalla slice 205 sono dentro il
  binario (pacchetto `bench/modello`, `go:embed`): il comando non li cerca più nella cartella corrente. Gli 84 casi dello standalone **non sono nel repo** finché Stefano non dà l'ok: si rigenerano in locale
  (README di `bench/modello/`) e si aggiungono con `-casi`. `-per-categoria N` ne tiene al più N per categoria di
  ogni file, distribuiti uniformi (10 → 300 casi dei banchi, 330 con gli 84); `-oreficerie` sono le oreficerie che il negozio conosce (default
  «Bottari,Bianchi Gioielli», come lo standalone). Uscita 0 dopo la corsa (qualunque punteggio), 2 per un'opzione
  sbagliata (anche un indirizzo con utente o password), 1 per un file di casi sbagliato o una corsa interrotta (Ctrl-C, `timeout`: stampa quello che ha fatto).
- **Come la nuova busta:** ogni caso passa per `assist.Collegamento.Estrai` della 106 (un solo messaggio utente
  «Oggi: <giorno> GG/MM/AAAA\nDettato: …», `temperature 0`, un solo nuovo tentativo dentro i 90 s) e per la lettura delle
  104-105 (proposta con nome dall'apertura, oreficerie note, telefono dal dettato, consegna dalla frase «c», note
  «Busta N — Acconto N €»). Nessuna chiave (il comando non ne prende), nessun registro dell'audit, nessun database,
  nessun cliente noto. Un caso alla volta, nell'ordine.
- **Punteggio** (sulla proposta, cioè quello che vedrebbe il negozio): casi dello standalone su data, nome, telefono,
  preventivo, data_consegna, oreficeria, compro_oro (dal testo, non dal modello), più busta e parola se il caso le dice;
  banchi su nome, oreficeria, busta, descrizione, data_consegna, preventivo, acconto, altre_note (le chiavi `n o b d c p a
  x`; una chiave assente vuol dire «vuoto», e un valore inventato è un errore). Busta, acconto e altre note si rileggono
  dalle note (nei banchi il primo pezzo «Busta N»; nei casi dello standalone `\bbusta\s+N\b` in qualsiasi punto, come
  `right?("busta")`). Acconti e buste inventati (attesi vuoti, proposta piena) contati a parte. Si perdonano solo maiuscole e spazi; nel preventivo «400-500» = «400/500»; il telefono atteso passa per
  `telefono.Normalizza`. Senza proposta (illeggibile, rifiuto) ogni campo del caso è sbagliato.
- **Resoconto:** schede tutte giuste (in tutto e per file), per campo, risposte illeggibili, rifiuti per motivo fisso,
  casi con un nuovo tentativo, tempo per scheda (dalla domanda alla proposta, nuovo tentativo compreso) mediana/p90/max
  al rango più vicino; poi una riga per caso sbagliato con l'id e i nomi dei campi. Su stderr l'avanzamento ogni 25 casi.
  **Mai** il dettato, la risposta, il nome che il server dice di sé, l'indirizzo: un file di casi sbagliato si rifiuta
  tutto con il solo numero della riga.
- **Test:** `internal/verifica/verifica_test.go` (modello finto, cronometro finto) e `cmd/gestrip/verifica_test.go`,
  `verifica_linux_test.go` (processo vero, codici d'uscita); `TestVerificaModelloNonStampaIlDettato` cattura anche `log` e `slog`.
- **Corsa vera:** solo CPU e solo con il «memoria libera»; comando e stime nella ricevuta `docs/slices/112-verifica-modello.md`.
  **Parametri del server:** le misure sono con llama-server `--reasoning off -n 256 --cache-ram 0` (la richiesta resta quella della
  busta); il sidecar della T5.1 deve usare gli stessi perché valgano (scelta aperta per la T5.1).

## Candidato del modello (slice 205, D-208)

- **Dove:** `cmd/gestrip/candidato.go` (il comando), `internal/verifica/verdetto.go` (soglie e verdetto),
  `internal/sidecar/unavolta.go` (il server acceso una volta sola), `internal/apparecchio/candidato.go` (righe del file
  dell'apparecchio, controlli di programma, porta e modello della 203), `bench/modello/casi.go` (i banchi incorporati).
- **Comando:** `gestrip verifica-modello -candidato NOME [-programma /percorso/assoluto/llama-server] [-porta N]
  [-cartella CARTELLA] [-config FILE] [-casi FILE,…] [-oreficerie NOMI] [-per-categoria N]`. Prova un modello del
  catalogo incorporato (`internal/modelli/catalogo.json`) senza toccare quello in servizio e dice se è promuovibile.
  `-candidato` con `-indirizzo` o `-modello` è un errore d'uso; `-programma`, `-porta`, `-cartella` e `-config` senza
  `-candidato` anche. Senza `-candidato` il comando è quello della slice 112, identico. Il catalogo non si sceglie da riga di comando
  né da file: i test lo iniettano come per serve (D-198: oggi è vuoto, e il comando lo dice con uscita 2).
- **Uscite:** 0 promuovibile, 3 non promuovibile, 1 corsa interrotta (Ctrl-C, SIGTERM), server che non parte o che esce
  durante la corsa, memoria insufficiente, modello non verificato, porta già occupata, file dell'apparecchio
  illeggibile o file di casi sbagliato; 2 opzioni sbagliate (catalogo vuoto, nome che il catalogo non ha, programma
  mancante o non valido, porta non valida, un file di `-casi` che ripete uno dei banchi incorporati).
- **Prima di accendere,** nell'ordine: i casi (un file di `-casi` sbagliato non accende niente), la voce del catalogo,
  il file dell'apparecchio (`-config`, di default `/etc/gestrip/apparecchio.conf`, letto solo nella forma come
  `gestrip modelli`: il modello in servizio può essere un altro; mai scritto), il programma (`-programma` vale prima di
  `sidecar_estrazione_programma`; percorso assoluto di un file regolare eseguibile, come la 203), la cartella
  (`-cartella`, poi `modelli_cartella`, poi `/var/lib/gestrip-models`), la porta, la memoria e infine la verifica del
  modello: `modelli.ControllaCartella` e dimensione più SHA-256 del file, sempre ricalcolato, con il motivo fisso della
  203 («modello non verificato: impronta SHA-256 sbagliata»), mai percorsi né impronte.
- **Porta:** `-porta`, di default 27303, su 127.0.0.1: da 1024 a 65535, fuori dall'intervallo effimero del sistema
  (lo stesso controllo e lo stesso messaggio della 203), diversa dalle porte `sidecar_*_porta` del file; se qualcuno ci
  ascolta già il comando esce con 1 prima di partire.
- **Memoria:** `MemAvailable` di `/proc/meminfo` deve essere almeno la dimensione del file della voce più 1 GiB;
  altrimenti «memoria insufficiente», uscita 1, nessun processo.
- **Server:** llama-server con esattamente `apparecchio.ArgomentiEstrazione` (la ricetta fissa della 203) sulla porta del
  candidato e con il solo ambiente `AmbienteEstrazione` (`CUDA_VISIBLE_DEVICES=`): niente PATH, HOME, TMPDIR né variabili
  di GestRip, come il sidecar in servizio, che non ne ha bisogno. Cartella `/`, uscite del server perse, gruppo di
  processi suo, SIGKILL se gestrip muore (Pdeathsig), nice 19: il thread che lo avvia abbassa la sua priorità e il
  figlio la eredita dalla nascita, con tutti i thread che crea dopo; se non si può lo dice su stderr e va avanti. Pronto
  quando `/health` dà 200 e sulla porta ascolta solo il suo gruppo, entro 3 minuti; altrimenti uscita 1 a server fermato
  e raccolto. Alla fine (anche con Ctrl-C, un errore, un server che esce a metà) il server si ferma sempre (SIGTERM al
  gruppo, SIGKILL dopo 10 s) e non resta nessun processo.
- **Corsa:** il banco della 112 contro `http://127.0.0.1:PORTA` con `-modello` uguale al nome della voce; campione di
  default `-per-categoria 10` (300 casi dei banchi). I casi di `-casi` si aggiungono dopo i banchi, con lo stesso
  campione, e compaiono nel resoconto ma **non** nel verdetto, che si calcola solo sui casi incorporati del campione; un
  file di `-casi` che ripete uno dei quattro banchi (già inclusi) è un errore d'uso.
  Prima di fermare il server si legge `VmHWM` di `/proc/<pid>/status`: il picco della memoria residente di llama-server.
  Un server che non è più vivo a fine corsa (raccolto, o zombie non ancora raccolto) o quando comincia l'arresto vuol
  dire una corsa interrotta (uscita 1), qualunque sia l'ordine fra la fine della corsa e la sua uscita.
- **Verdetto** (soglie in `internal/verifica/verdetto.go`, costanti con nome, «D-208, modificabili da Stefano»):
  a. schede tutte giuste almeno 85%; b. nessun banco (B, C, D, D2) sotto il 70%; c. preventivo giusto e acconto giusto
  almeno 95% ciascuno; d. acconti inventati 0 e buste inventate 0; e. risposte illeggibili al più 1% e rifiuti al più
  1%; f. tempo per scheda p90 al più 3 s (da rivedere con le misure della 207); g. VmHWM al più 2 GiB (non letto vale
  mancata). I confronti sono fra interi (giusti·100 contro soglia·contati): 84,9% non passa. Le percentuali delle soglie
  «almeno» sono stampate troncate a un decimale, quelle «al più», il p90 (in ms con un decimale) e il VmHWM (in MiB
  con un decimale, per esempio «920,4 MiB») arrotondati per eccesso: una soglia mancata non stampa mai il valore
  della soglia. I rifiuti contano anche i casi «non mandati»
  (testo troppo corto o lungo), che non dipendono dal modello: un test (`TestBanchiIncorporatiTuttiMandati`) controlla
  che nei quattro banchi non ce ne sia nessuno. Dopo il resoconto di oggi il comando stampa «Verdetto: promuovibile» o «Verdetto: non
  promuovibile» e una riga per soglia con il valore misurato, la soglia e «ok» o «mancata».
- **Riservatezza:** come la 112, mai dettati, risposte, percorsi dei modelli o impronte, né su stdout né su stderr.
- **Test:** `internal/verifica/verdetto_test.go` (ogni soglia al bordo: al bordo passa, un caso oltre no),
  `internal/apparecchio/candidato_test.go`, `bench/modello/casi_test.go` e `cmd/gestrip/candidato_linux_test.go` con un
  llama-server finto (il binario dei test avviato dal collegamento `llama-candidato-finto`) che parte solo con argomenti
  e ambiente esatti, scrive pid e nice e risponde come dice il test: giusto (le risposte del banco), sbagliato, mai
  pronto, uscito subito, fermo alla seconda domanda (Ctrl-C a metà), uscito a metà corsa o all'ultima domanda; c'è
  anche il Ctrl-C proprio alla fine dell'avvio. Ogni test che accende il server controlla che non resti acceso; quelli
  delle opzioni sbagliate e degli errori prima di accendere controllano che non sia mai partito.
  `internal/sidecar` controlla che il sidecar in servizio parta con nice 0 anche dopo un candidato con nice 19.
- **Corsa vera** (solo il capo-slice, mai nei controlli; con il «memoria libera»): `TestCandidatoVero` salta senza
  `GESTRIP_PROVA_CANDIDATO_GGUF`. Con il file GGUF (in una cartella dell'utente, non scrivibile da gruppo e altri),
  `GESTRIP_PROVA_CANDIDATO_PROGRAMMA` (llama-server) e `GESTRIP_PROVA_CANDIDATO_SHA256` inietta la voce
  «candidato-prova» e lancia il percorso vero del comando; facoltative `GESTRIP_PROVA_CANDIDATO_PORTA` e
  `GESTRIP_PROVA_CANDIDATO_PER_CATEGORIA`:
  `GESTRIP_PROVA_CANDIDATO_GGUF=… GESTRIP_PROVA_CANDIDATO_PROGRAMMA=… GESTRIP_PROVA_CANDIDATO_SHA256=… CGO_ENABLED=0
  go test -tags nodynamic -count=1 -run TestCandidatoVero -v -timeout 60m ./cmd/gestrip/`.

## Raccolta dei dettati al salvataggio (slice 113, RIP-H-48)

- **Dove:** `internal/buste/raccolta.go` (la riga, dentro `Crea`), `internal/assist/raccolta.go` (la proposta della riga),
  `internal/web/raccolta.go` (la cattura della pagina). Chi decide: **lo standalone** (`Training.capture/3` e
  `record/3`, `Workshop.create_repair/4`). Interruttore, nuovo lotto ed esclusioni dalla pagina sono della 114.
- **Quando nasce una riga:** solo nel salvataggio di una busta (`buste.Accettazione.Dettato` non nil), nella sua
  transazione; con `assist.training.collect` = «1» (spenta di default), cliente non in `dettati_esclusioni` (niente riga,
  lotto intero) e un'unità di `assist.training.remaining` presa con `UPDATE … WHERE CAST(valore AS INTEGER) > 0` (due
  salvataggi sull'ultima unità: una riga). L'ultima unità spegne subito; un interruttore acceso su un lotto finito (o senza
  lotto) si spegne al salvataggio dopo. Lo spegnimento scrive `assist.training_collect` con attore `system` e
  `{"on":false,"remaining":0}`. `Creata.Raccolta` dice che cosa è successo.
- **Un errore non blocca mai la busta (D-108):** tutto quello che la raccolta legge e scrive sta nel `SAVEPOINT
  raccolta_dettato` dentro la transazione della busta; un errore torna al savepoint (riga, unità e spegnimento annullati:
  l'unità non si consuma) e la busta si salva (`RaccoltaNonScritta`, nel registro «dettato: riga della raccolta non
  scritta»). Lo standalone tiene l'unità consumata e, con un guasto nelle letture o nel lotto, perde la busta.
- **Import (D-105):** l'import copia `assist.training.collect` con il valore «0» (`importer.ValoriAllImport`) e
  `assist.training.remaining` com'è. La raccolta si accende solo dalla pagina (114); nel binario `gestrip` nessun altro
  percorso la scrive. Il banco la accende nelle due app (`tools/banco/raccolta.go`) dopo l'import, solo sulle sue copie.
- **La cattura:** l'estrazione riuscita la mette in memoria (`depositoCatture`) per sessione (utente e nonce) e chiave del
  modulo (`intake_key`), al posto di quella di prima; un rifiuto non la tocca. «Genera busta» la prende prima di `Crea` e la
  rimette se la busta non si salva (anche con un panic di `Crea`). Vale `durataCattura` (2 ore); un riavvio la perde. Al
  più `maxCatture` in tutto e `maxCattureSessione` per sessione (oltre, si toglie la più vecchia della sessione; a deposito
  pieno la cattura nuova non si tiene e la busta si salverà senza riga). Il browser manda solo la
  chiave: testo, proposta e modello non passano mai dal client.
- **La riga:** `testo` è il dettato senza spazi ai bordi (`Estrazione.Testo`), `modello` quello che ha risposto (NULL se
  vuoto), `proposta` con le chiavi dello standalone (`@kept`: data, nome, telefono, descrizione, note, preventivo,
  data_consegna, oreficeria, compro_oro, oreficeria_id, nome_corretto_da solo se corretto; date GG/MM/AAAA, compro_oro
  0/1, oreficeria_id intero o ""), così import, correzioni ed esportazione leggono le righe nuove come le importate.
- **Riservatezza:** `buste.Dettato` si nasconde in `%v`, `%+v`, `%#v` e slog; mai testo, proposta o modello in registro,
  audit o errori.
- **Test:** `internal/buste/raccolta_test.go`, `internal/web/raccolta_test.go`, `internal/assist/raccolta_test.go`.

## Raccolta dei dettati dalla pagina dell'assistente (slice 114, RIP-H-49, RIP-H-50, ADM-12)

- **Dove:** `internal/buste/raccolta_pagina.go` (stato, interruttore, nuovo lotto, esclusioni), `internal/web/raccolta_pagina.go`
  e la sezione `#training` di `pagine/assistente.html`. Chi decide: **lo standalone** (`Training.status/0`, `set_collect/2`,
  `refill/1`, `exclude/2`, `exclude_customer/2`, gli eventi `training_*` di `AssistLive`), salvo la D-07.
- **Pagina** (solo titolare, `/settings/assistente`): «Dettati per l'addestramento» con «Accesa»/«Spenta», il testo dello
  standalone e, in un paragrafo a parte (`#training-privacy`), le tre frasi della **D-07**; il conteggio
  `#training-remaining` (buste rimaste su 500, dettati raccolti, clienti esclusi: solo numeri, mai un dettato); «Accendi la
  raccolta» (spenta e lotto non finito), «Spegni la raccolta» (accesa), a lotto finito «Budget esaurito: la raccolta è
  finita.» e «Avvia un nuovo lotto di 500 buste»; i moduli «Escludi» (`exclude[bag_number]`) ed «Escludi il cliente»
  (`exclude_customer[bag_number]`).
- **Rotte** (`soloTitolare`, CSRF): `POST /settings/assistente/raccolta/accendi`, `…/spegni`, `…/lotto`, `…/escludi`,
  `…/escludi-cliente`; ognuna torna alla pagina (302) con il messaggio dello standalone. Un modulo senza il campo del numero
  non fa niente (come l'evento senza parametri). Un guasto è la pagina d'errore con una riga fissa nel registro, senza il
  numero scritto.
- **Regole copiate:** la prima accensione scrive `assist.training.remaining` = 500; spegnere e riaccendere non lo ricarica;
  l'accensione con il lotto a 0 (o illeggibile, o negativo: `remaining/0`) è rifiutata («Budget esaurito: la raccolta non si
  riaccende.»); spegnere si può sempre. Il nuovo lotto solo se il lotto salvato è esattamente «0» (anche prima del primo
  lotto è rifiutato: «Il lotto in corso ha ancora buste: niente da ricaricare.»): 500 e raccolta accesa. L'esclusione di una
  busta cerca, fra **tutte** le buste (cestino compreso), il numero scritto senza spazi ai bordi e cancella il suo dettato (la
  busta resta). L'esclusione del cliente lo trova dal numero di una sua busta, lo mette in `dettati_esclusioni` (una volta) e
  cancella i dettati di tutte le sue buste; le buste future le salta la raccolta della 113.
- **D-109 (Stefano, 22/11/2026), il numero scritto:** è quello dell'**etichetta** («0045/26», «0045», «45»); il numero interno
  vale solo per le buste senza etichetta `RIP-…`. Stessa regola della consegna e del lotto (D-89, D-95): il codice è
  `bustaPerNumeroScelta` di `consegne.go` (`bustaPerNumeroCon` con il cestino), con tutte le buste trovate buone, qualunque
  sia lo stato. **Più buste sono sempre un rifiuto** (D-109 aggiornata, Stefano 22/11/2026), anche senza l'anno scritto e con
  una sola dell'anno in corso: niente scelta dell'anno (parametro `sceltaAnno` falso; consegna e lotto lo tengono vero).
  Il rifiuto è «Più buste corrispondono a «X»: scrivi il numero con l'anno o usa il QR.» (`RifiutoPiuBuste`) e niente si
  cancella. Gli esiti nominano il numero visibile
  (`NumeroVisibile`): «Busta 0045/26 esclusa: il suo dettato è stato cancellato.», «La busta 0045/26 non ha un dettato
  raccolto.», «Cliente della busta 0045/26 escluso: cancellati N dettati; le sue buste future non saranno raccolte.» (senza
  etichetta «N. 45/26»); «Nessuna busta con questo numero.» resta. Lo standalone cerca il numero interno e dice «Busta
  esclusa», «Questa busta», «Cliente escluso».
- **Audit** (dal dominio, soli numeri): `assist.training_collect` `{"on","remaining"}`, `assist.training_refill`
  `{"on":true,"remaining":500}`, `assist.training_excluded` sulla busta con `{}`, `assist.training_customer_excluded` sul
  cliente con `{"cancellati":N}`.
- **Tutto o niente:** ogni azione è una transazione, ricerca della busta compresa (lo standalone la cerca prima): un errore,
  anche dell'audit, non lascia una cancellazione a metà.
- **Conferme:** nuovo lotto ed esclusione del cliente hanno il `data-confirm` dello standalone; `app.js` mette `conferma=1`
  (campo `data-conferma-js`). Senza JavaScript il server risponde con la pagina e la conferma nella sezione
  (`#training-confirm`: «Sì» rimanda il modulo con `conferma=1`, «Annulla» torna alla pagina) e non scrive niente, come la
  conferma di «✓ Consegnata» (D-70).
- **D-105** resta: dopo un import la raccolta è spenta e il lotto conservato; la pagina mostra le buste rimaste.
- **Banco:** HTTP `assistente-raccolta` (`in_fondo`, la sezione nelle due app; con i dati accesa con una busta nel lotto, dal
  comando `banco`), con la D-07 in `bench/deviazioni.json` solo per `#training-privacy`. Le azioni nello standalone sono
  eventi LiveView, quindi stanno nel browser: `raccolta-interruttore` (tutte e due le viste, tocca l'interruttore due volte
  e rimette stato e conteggio) e `raccolta-esclusioni` (`IN_FONDO`, dopo `dettato-lotto`, solo con i dati e sul PC: pagina a
  lotto finito, esclusioni per numero e del cliente con i rifiuti, nuovo lotto con la conferma, raccolta rispenta). Le buste
  di `dettato-lotto` non hanno un'etichetta `RIP-…`: nel Go si cercano con il numero interno, letto dalla scheda; gli esiti
  con il numero (mascherato in «<numero>») sono quattro righe D-109 in `bench/deviazioni.json`. Gemelle e numero
  d'etichetta uguale al numero interno di un'altra busta stanno nei test Go (i dati del banco non li hanno).
  `dettato-lotto` guarda anche stato e conteggio della pagina prima e dopo le due buste.
- **Test:** `internal/buste/raccolta_pagina_test.go`, `internal/web/raccolta_pagina_test.go`.

## Messaggio del cliente dalla pagina pubblica (slice 114, CLI-12)

- `app.js` mandava il modulo `#public-thread-form` con `new FormData(form)` (multipart, come `public_thread.js` dello
  standalone, dove Plug legge il token anche dal multipart); `CSRF.Modulo` legge `_csrf_token` solo da un modulo
  urlencoded, quindi `POST /r/{token}/messaggio` era il 403 e il cliente leggeva «Errore durante l'invio.». Ora manda
  `new URLSearchParams(new FormData(form))`, come gli altri fetch. `TestScriptMessaggioClienteURLEncoded` vuole che nessun
  fetch dello script mandi un modulo multipart diretto: le foto della scheda (`corpoInvio`) e la clip del dettato (`dati`)
  hanno un file e vanno a rotte con `ModuloConFile` o che leggono il multipart, quindi restano così.
- Banco: browser `messaggio-cliente` (`IN_FONDO`, con i dati, tutte e due le viste) manda un messaggio dalla pagina della
  28/26 e guarda esito, riga e riga dopo la ricarica.

## CI: i test caduti nel primo giro (slice 114)

- Se il primo `go test -json` della CI fallisce, `go run ./tools/testfalliti go-test.json` stampa i pacchetti non
  compilati, i test e i pacchetti caduti con le loro righe di output, prima del secondo giro leggibile; il passo
  «go-test.json del giro caduto» (`if: failure()`) carica `go-test.json` come artefatto per 7 giorni. Il resto della CI non
  cambia.

## Registro e panic (ACC-19)

- Nel registro mai l'indirizzo della richiesta: né `r.URL` e i suoi campi, né `RequestURI`,
  `PathValue`, `Referer`, né la richiesta intera, nemmeno in un ramo d'errore. La rotta la scrive
  `faccia`, come pattern del mux. Lo controlla `TestNessunPercorsoNeiRegistriDelCodice`, che legge i
  sorgenti di `internal/web` e `cmd/gestrip`.
- Un panic in un gestore finisce nel registro con il tipo del valore e lo stack, mai il valore.
  Nello stack gli argomenti compaiono come parole in esadecimale: di una stringa o di una slice
  solo il puntatore e la lunghezza, ma un intero o un array passato per valore si legge. **Mai
  passare un segreto per valore come intero o array** (per esempio `[32]byte`) a una funzione che
  può andare in panic: va passato come slice o stringa.

## Processo figlio delle foto (slice 037c)

- `imaging.ErrImmagine` è **solo** un rifiuto della foto. Un figlio fermato dopo il suo tempo,
  ucciso da un segnale (anche al limite di CPU), senza memoria, che non parte o che esce fuori dal
  protocollo è `imaging.ErrRisorse`, con la causa (`imaging.CausaDi`): per chi carica
  `buste.MsgFotoNonElaborata`, nel registro la causa e mai la foto, la chiave o un percorso. Per la
  miniatura si ripiega sulla foto intera come per un rifiuto, ma non è una foto guasta.
- Il figlio esce con i codici di `imaging.Uscita…`; mai 1 o 2 (2 è il runtime di Go: errore fatale o
  panic). Un panic della conversione si recupera ed è un rifiuto.
- I test che fanno girare foto grandi nel figlio vero danno al `Lavoratore` un `Tempo` largo
  (`tempoFotoGrandi`, 2 minuti): provano la memoria e la CPU, che non dipendono dal carico, mentre i
  10 s di `TempoMassimo` sono di orologio e li prova solo `TestFiglioUccisoDopoIlTempo`. Un errore
  in quei test scrive la causa.
- Limite di CPU del figlio (slice 037e): il padre lo manda come argomento
  (`gestrip image-worker <operazione> <secondi>`); il figlio accetta solo da `MinCPUFiglio` (1 s) a
  `MaxCPUFiglio` (60 s), senza argomento usa `LimitiDelFiglio` (8 s), altrimenti esce con
  `UscitaOperazione`. In produzione è sempre 8 s: `Lavoratore.CPU` lo cambiano solo i test,
  `NuovoLavoratore` (quindi `serve`) lo lascia a 0 e il codice del pacchetto non legge l'ambiente
  (`TestLimitiSenzaAmbiente`).
- `GESTRIP_TEST_CPU_FIGLIO` (secondi, letta solo dal codice dei test) alza il limite di CPU del
  figlio nei test delle foto grandi. La CI la mette a 30 (`.github/workflows/ci.yml`): sul runner
  di GitHub la foto più pesante ha usato fino a 7,92 s di CPU. Con la variabile la soglia di 5 s di
  CPU per foto (`cpuMassimaFotoGrande`, tarata su pc-fisso) non si controlla: la CPU di ogni foto
  si scrive comunque nel log. `scripts/check` non la mette: su pc-fisso la soglia vale.
- **Il logo del negozio (slice 171):** il verbo `marchio` dello stesso figlio (`imaging.OpMarchio`,
  `Lavoratore.Marchio`, `internal/imaging/marchio.go`) ha la memoria di `render_branding.py`,
  **512 MiB** oltre l'avvio (`MemoriaMarchio`), e la CPU di sempre (8 s). Sullo standard input una riga
  «modalità sfondo margine» e i byte; in uscita tre parti con la lunghezza (4 byte big endian).

## Archivio media e pulizia (slice 041)

- Ogni colonna che nomina un oggetto dell'archivio sta in `media.Riferimenti` (`referenced?/1`):
  la pulizia non cancella un oggetto che una di quelle righe usa. Una tabella nuova con una colonna
  che ha «chiave» nel nome va lì o tra le escluse di `TestRiferimentiCopronoLoSchema`, con il perché.
- Un oggetto si mette in coda (`media.Accoda`, nella transazione che toglie le righe) **solo** dove
  lo standalone chiama `queue_deletions/1`: cestino definitivo, sostituzione del logo, conservazione
  delle foto. Togliere una foto da una busta non lo fa: quel file lo raccoglie la pulizia degli
  orfani dopo un backup verificato (RIP-S-55).
- Dopo un import dallo standalone, finché non c'è un backup verificato catturato dopo l'import
  (`db.BloccatoDopoImport`, lo stesso controllo della conservazione dell'audit; dalla slice 122 legge il
  registro dei backup, con `db.PreparaBloccoImport` prima del lucchetto, vedi «Backup: registro dei backup
  verificati»), la pulizia non tocca la coda e lo
  dice una volta per avvio nel registro; i temporanei li toglie comunque (via prudente in attesa della
  domanda aperta 20).
- Chi scrive o cancella file nell'archivio tiene il lucchetto dell'archivio (`ConLucchetto`, uno
  per processo): la pulizia, che gira ogni 60 s in `serve`, toglie i temporanei `.upload-` che
  trova con il lucchetto preso.

## Backup: contenuto dell'archivio (slice 119, OPS-16 parte, OPS-27 parte, D-10, D-113)

- `backup.Scrivi(ctx, sorgente, w)` (`internal/backup`) scrive in `w` il tar del backup, **in chiaro**:
  `data/gestrip.db`, `media/<chiave>`, `secrets/<nome>`, poi `inventory.json` (nome → SHA-256 di ogni file
  tranne i due json) e `snapshot.json` (`formato`, `versione` del binario, `catturato_il`, `migrazioni`,
  `conteggi`). Solo file normali 0600, nomi controllati da `nomeSicuro` (niente percorsi assoluti, `..`,
  sottocartelle o caratteri fuori da `[A-Za-z0-9_./-]`). `w` non si chiude: la 120 ci mette davanti la
  cifratura age, così il tar in chiaro non tocca mai il disco.
- Ordine: spazio libero nel volume dei dati (database + WAL + 10 GiB, come lo standalone; uno spazio che non si
  legge è un rifiuto) → `Archivio.SenzaCancellazioni` per tutta la durata → copia con `db.CopiaACaldo`
  (`VACUUM INTO`, la stessa di `backupPrima`) in `<dati>/.backup-XXXX/` (0700, mai `/tmp`, tolta sempre) →
  migrazioni e conteggi **sulla copia**, tutte le tabelle tranne `sqlite_*` ed `eventi_audit` → elenco dei
  media e lettura dei segreti, con ogni rifiuto **prima** di scrivere un byte → tar con gli SHA-256 calcolati
  mentre si copia.
- **Pulizia dei media durante il backup:** la coda delle cancellazioni (D-55) aspetta su un `RWMutex`
  dell'archivio (`cancellazioni`): il backup lo tiene in lettura, `Pulizia.CancellaInCoda` in scrittura,
  **prima** del lucchetto dei salvataggi, così il salvataggio dei file dei media non aspetta il backup. Le scritture
  nel database invece aspettano la fine di `VACUUM INTO`, che usa l'unica connessione di scrittura (pochi secondi
  con un database piccolo). I media si
  elencano dopo la copia: ogni oggetto che la copia nomina c'è; un file salvato dopo è un orfano innocuo.
- Media: entrano solo i file con nome a indirizzo di contenuto; i temporanei `.upload-` restano fuori; un
  collegamento, una sottocartella o un altro nome fermano il backup (`ErrFileInatteso`). I file si aprono con
  `O_NOFOLLOW`.
- **`secrets/` e la chiave dei backup (D-113).** Entrano solo i file in `segretiNellArchivio`
  (`segreto_flask`, `segreto_standalone`); restano fuori quelli in `segretiFuori`, oggi solo
  `NomeChiaveBackup` = `chiave_backup`. Un altro file in `secrets/` ferma il backup finché non si decide da che
  parte sta: la chiave SFTP dell'apparecchio (128) va aggiunta a `segretiNellArchivio`. Un segreto ammesso che
  contiene `AGE-SECRET-KEY-` ferma il backup (`ErrChiaveBackupNellArchivio`) prima di scrivere. **Regole per la
  120:** la chiave privata si salva in `secrets/chiave_backup` (0600) con questo nome e nessun altro; non si
  copia altrove nella cartella dei dati; la cifratura legge la sola chiave pubblica (ricavata dall'identità o
  salvata accanto con un nome da aggiungere a `segretiFuori` o `segretiNellArchivio`); il test
  `TestArchivioChiaveDeiBackupFuori` resta verde.
- Lo spazio della destinazione non lo controlla `Scrivi`: lo fa `Cifra` (120) e lo farà la chiavetta (123).
  Ogni scrittura di `Scrivi` guarda il ctx (`scrittoreConContesto`), anche dentro la copia di un file grande.

## Backup: chiave e cifratura age (slice 120, OPS-16 parte, D-10, D-113)

- **Dipendenza:** `filippo.io/age` v1.3.2 (BSD-3; porta con sé `filippo.io/hpke` v0.4.0 e `golang.org/x/crypto`
  v0.55.0, BSD-3), ok del coordinatore. Stesso formato del comando `age`: un archivio si apre anche a mano con
  `age -d -i chiave_backup`.
- **Chiave:** `gestrip chiave-backup [-db FILE]` → `backup.CreaChiave`: identità X25519 in
  `secrets/chiave_backup` (`NomeChiaveBackup`, 0600, cartella 0700), nel formato di `age-keygen` (righe
  `# created:` e `# public key:`, poi la privata). Temporaneo `.chiave_backup-*` 0600 con fsync, pubblicato con
  `renameat2(RENAME_NOREPLACE)`, fsync della cartella; una chiave che c'è già (anche rovinata) dà
  `ErrChiaveEsistente` e non si tocca. Il comando rifiuta **prima di creare** se stdout non è un terminale (come i
  link di D-04), stampa la privata una volta sola e, se la stampa fallisce, toglie la chiave appena creata. Nessun
  altro comando la stampa: `backup` dice solo nome, byte e SHA-256 dell'archivio.
- **Lettura:** `backup.LeggiChiave` vuole un file normale (niente collegamenti), dell'utente del programma, senza
  permessi per gruppo e altri (`private_file` dello standalone), con una sola identità X25519; gli errori non
  riportano il contenuto. La cifratura usa la pubblica ricavata dall'identità: nessun file nuovo in `secrets/`.
- **Cifratura:** `backup.Cifra(ctx, sorgente, cartella)`: chiave → destinazione (cartella esistente, **fuori** dalla
  cartella dei dati, collegamenti risolti) → spazio della destinazione (`spazioDestinazione`: database e WAL, ogni
  media e segreto con 2,3 KB di tar ciascuno, 256 KiB fissi, 16 byte di age ogni 64 KiB, più
  `MargineDestinazione` = 64 MiB; uno spazio che non si legge è un rifiuto) → `<nome>.pending` (0600, `O_EXCL`) →
  `age.Encrypt` → `Scrivi` in flusso (il tar in chiaro passa solo in memoria) → chiusura di age, fsync del file e
  della cartella → `renameat2(RENAME_NOREPLACE)` nel nome finale → fsync della cartella. Con un errore il `.pending`
  si toglie; un archivio con lo stesso nome dà `ErrArchivioEsistente` e resta com'è. Nome:
  `gestrip-backup-AAAAMMGGTHHMMSSZ.tar.age` (UTC, `NomeArchivio`). `Cifra` non cancella mai un archivio (la
  rotazione è `Destinazione.Ruota`, slice 123, D-114). Dalla 123 dopo l'fsync chiede `posix_fadvise(DONTNEED)` sul
  file (nota 7b) e la rinomina ha un ripiego per EINVAL (nota 6c): vedi «Backup: chiavetta, rotazione e pulizia». Il
  risultato porta SHA-256 e byte dell'archivio cifrato per la 122.
- **Comando:** `gestrip backup -cartella DIR [-db FILE]` (uscita 2 per l'uso, 1 per un errore; Ctrl-C/SIGTERM
  fermano e tolgono il `.pending`). Stampa `archivio scritto`, `byte`, `sha256`, `media`; dalla 121 poi verifica
  l'archivio e solo allora dice `backup riuscito` (vedi «Backup: verifica completa»).
- **Backup in un processo separato da `serve`.** Il RWMutex `cancellazioni` vale solo nel processo; dalla 120 la
  coda delle cancellazioni e il backup prendono anche un `flock` sul file `<dati>/.lucchetto-cancellazioni-media`
  (`media.LucchettoCancellazioni`, 0600, fuori da `media/`): condiviso per il backup, esclusivo per la coda. Il
  flock vale per descrizione di file aperto, quindi due backup insieme passano (dalla 124 li ferma prima il lucchetto
  dei backup, vedi «Backup: lavoro notturno, lucchetto e pulizia»), e la coda di `serve` aspetta il
  backup di `gestrip backup` (provato con due `Archivio` sulla stessa cartella, che si comportano come due
  processi). Il kernel lo toglie se il processo muore. Fuori da Linux c'è solo il RWMutex (il backup lì rifiuta
  comunque).
- **Stesso utente di `serve`:** `chiave-backup` e `backup` si lanciano come l'utente di `serve` (gestrip), mai come
  root: altrimenti `.lucchetto-cancellazioni-media` nasce di root 0600 e ogni giro della pulizia di `serve` fallisce
  con EACCES (nel registro «causa=lucchetto», `media.ErrLucchetto`), e la chiave sarebbe di root.
- **Attese interrompibili (difetto 5a della review della 119, chiuso qui):** RWMutex e flock si prendono con
  `TryLock`/`LOCK_NB` riprovati ogni 50 ms finché il ctx non finisce (`aspettaFinche`): lo stop di `serve` non resta
  appeso a un backup, e un backup interrotto non resta appeso alla coda. `SenzaCancellazioni` ora prende il ctx.

## Backup: verifica completa (slice 121, OPS-16 parte, OPS-18 parte, D-113)

- `backup.VerificaArchivio(ctx, dati, file)` (`internal/backup/verifica.go`): **solo un errore nil vuol dire
  verificato**; ogni errore (di age, di lettura, del ctx, di SQLite) è «non verificato». Nell'ordine: chiave con
  `LeggiChiave` → archivio aperto con `O_NOFOLLOW`, solo un file normale → cartella `<dati>/.verifica-backup-XXXX/`
  (0700, mai `/tmp`, tolta sempre) → age in flusso (rifiuta chiave sbagliata, testo toccato o troncato, byte dopo la
  fine) con lo SHA-256 del file cifrato calcolato mentre si legge → tar voce per voce → fine del tar → inventario →
  fotografia → database.
- **Intestazioni (`controllaIntestazione`), cosa si controlla davvero:** tipo `'0'` nel **blocco grezzo** (il lettore
  di Go trasforma il vecchio `'\x00'` in `TypeReg`: lo vede solo il blocco, tenuto da `lettoreCoda`), `TypeReg`,
  `Linkname` vuoto, formato USTAR, permessi 0600, uid e gid 0 senza nomi, nessun dispositivo, **nessun campo PAX**
  (così restano fuori attributi estesi, file sparsi PAX, nomi lunghi) tranne uno: per `data/gestrip.db` oltre 8 GiB
  `tar.Writer` scrive la dimensione nel campo PAX `size` (formato PAX), ammesso solo da solo e uguale alla dimensione.
  Tutte le voci hanno la stessa ora, uguale all'ora di cattura di `snapshot.json` al secondo. **Non** si controllano
  `AccessTime`/`ChangeTime` (USTAR non li ha) né il prefisso del nome oltre `nomeSicuro`. Il contenuto si controlla
  sempre con lo SHA-256.
- **Nomi:** quelli che passano `nomeSicuro` e che Scrivi scrive davvero: `data/gestrip.db`, `media/<chiave
  valida>`, `secrets/<nome in segretiNellArchivio>` (lista bianca: un segreto sconosciuto o la chiave dei backup
  sono rifiutati anche al loro posto nell'ordine), i due json. Un segreto con `AGE-SECRET-KEY-` (in qualunque
  maiuscola) è un rifiuto.
- **Destinatari:** l'archivio deve avere un solo destinatario, X25519 (`identitaSola`, `ErrDestinatari`): uno cifrato
  anche per un'altra chiave non è nostro.
- **Ordine di Scrivi obbligatorio:** database, media in ordine di nome, segreti in ordine, `inventory.json`,
  `snapshot.json`, con nomi strettamente crescenti in ogni gruppo: niente duplicati, niente voci dopo `snapshot.json`,
  l'inventario arriva dopo i file che descrive. **Se Scrivi cambia ordine, la verifica va cambiata insieme** (e
  `Formato` alzato).
- **Fine:** dopo il tar non ci deve essere niente (nemmeno byte zero), il tar deve finire con due blocchi vuoti
  esatti (il lettore di Go si fermerebbe anche con uno solo o nessuno: lo controlla `lettoreCoda`), e il file cifrato
  si legge fino in fondo.
- **JSON canonici:** `inventory.json` e `snapshot.json` devono essere byte per byte `json.Marshal` di quello che si
  legge (`canonico`): chiavi doppie, campi sconosciuti, spazi, numeri scritti in un altro modo o JSON in coda sono un
  rifiuto. `snapshot.json`: `formato` = `Formato` (1), versione non vuota, ora di cattura in `db.FormatoIstante`,
  migrazioni 1…n, conteggi non vuoti e non negativi. Inventario: stesse voci del tar (né in più né in meno), impronte
  di 64 cifre minuscole, uguali a quelle calcolate.
- **Database:** estratto (0600, `O_EXCL`) solo se nel volume dei dati ci sono la sua dimensione più `MargineSpazio`
  (10 GiB, come il backup; uno spazio che non si legge è un rifiuto); aperto `mode=ro` con `trusted_schema(0)` (`dsnVerifica`; il driver oggi non ha funzioni non innocue, è una
  difesa in più);
  `PRAGMA integrity_check` deve dare la sola riga `ok`; poi `fotografaCon` (la stessa del backup) e migrazioni e
  conteggi uguali alla fotografia, senza tabelle in più o in meno.
- **Limiti** (variabili solo per i test): `maxVoci` 200 000 voci, `maxInventario` 32 MiB, `maxFotografia` 1 MiB,
  media fino a `media.MaxByte`, segreti fino a `maxSegreto`. L'intestazione age la limita la libreria (2 MiB, 1024
  destinatari), le intestazioni PAX il lettore tar di Go (1 MiB, `ErrFieldTooLong`). Il tar decifrato non supera il
  file cifrato.
- **`gestrip backup`** dopo `Cifra` chiama la verifica sullo stesso file e vuole lo stesso SHA-256 e gli stessi byte
  (`ErrImpronta` se no): solo allora stampa `backup riuscito`. Se la verifica non passa stampa `BACKUP NON RIUSCITO`,
  dice dove resta l'archivio (non si cancella mai) ed esce con 1.
- **`gestrip verifica-backup [-db FILE] ARCHIVIO`**: stessa verifica su un archivio già scritto (stesso utente di
  `serve`, come gli altri comandi del backup); stampa file, byte, SHA-256, ora di cattura, versione, media; con un
  errore «NON verificato» e uscita 1. **Non scrive nel registro** (slice 122): un archivio qualsiasi, magari di un
  altro database, non deve sbloccare le cancellazioni di questo.

## Backup: registro dei backup verificati (slice 122, OPS-17 parte, D-11, D-55, D-110)

- **Tabella `verifiche_backup`** (migrazione 0021; nel PIANO era `backup_verifications`, qui in italiano come le
  altre; solo Go, in `importer.TabelleSoloGo`, l'import la lascia vuota): esito `ok`/`fallita` (con `errore` solo per
  `fallita`, al massimo 1000 byte), destinazione `cartella`/`chiavetta`/`sftp`, archivio (percorso assoluto pulito),
  `sha256`, `byte`, `catturato_il` (da `snapshot.json`), `verificato_il` (fine della verifica), `conteggi` (oggetto
  JSON della fotografia). Le righe non si modificano; il ripristino (130) la svuota.
- **Chi scrive:** `gestrip backup` e dalla 124 il backup notturno e «Esegui adesso», tutti da `backup.Giro`
  (`Giro.registra`, prima `registraVerifica` in `cmd/gestrip/backup.go`; `db.RegistraVerificaBackup`),
  con la destinazione di `Destinazione.DestinazioneDaRegistrare` (`cartella`, o `chiavetta` dalla 123): una riga `ok` dopo la verifica, una `fallita` (con il motivo e quello che `Cifra` ha
  scritto) se la verifica non passa. Se il registro non si scrive, il comando dice «BACKUP NON RIUSCITO» ed esce con
  1, e l'archivio resta. `verifica-backup` non scrive mai.
- **Solo la chiavetta sblocca (risposta F, Stefano).** Una riga `cartella` o `sftp` non sblocca niente: fino alla
  123 dopo un import non si sblocca mai niente (fallisce chiusa, accettato). Dalla 123 `chiavetta` si scrive solo con
  `-chiavetta` e solo se i controlli della chiavetta passano all'inizio e di nuovo alla fine (vedi «Backup: chiavetta,
  rotazione e pulizia»), mai per una cartella qualsiasi.
- **`db.BackupVerificatoDopo(ctx, q, t)`** (in `internal/db/registro_backup.go`, non in `internal/backup`: la usa
  `BloccatoDopoImport`, e audit, media e buste non possono dipendere da `internal/backup`, che dipende da media).
  Solo `(true, nil)` è sì. **Ricalcola sempre lo SHA-256**, quindi va chiamata fuori da transazioni e lucchetti (il
  cestino della T4.11). Regole:
  - conta **solo l'ultima** verifica `ok` per ora di cattura sulla `chiavetta`; se è catturata prima di `t` o nello
    stesso istante è no, anche se ce ne fossero di più vecchie;
  - **orologio:** una cattura o una verifica nel futuro in **qualunque** riga (anche fallita, `cartella` o `sftp`), una
    verifica prima della sua cattura, `t` zero → `ErrOrologioBackup`; `t` nel futuro → no senza errore. L'orologio è
    quello del sistema (`adessoRegistro` = `clock.Sistema`), non quello dei chiamanti: nei test con un orologio finto
    l'import va messo nel passato vero;
  - **archivio:** `Lstat` sul percorso registrato; assente → no senza errore (la chiavetta tolta); non un file normale
    (anche un collegamento a una copia identica) o byte diversi → `ErrArchivioCambiato`; poi aperto, controllato con
    `os.SameFile` che sia lo stesso del `Lstat`, e SHA-256 ricalcolato leggendo tutto il file (la lettura guarda il
    ctx); impronta diversa → `ErrArchivioCambiato`; ogni altro errore di lettura è un errore. Sempre no.
- **Blocco dopo l'import: due funzioni.**
  - `db.PreparaBloccoImport(ctx, q)`: **fuori** da ogni transazione e lucchetto. Con un import, ricontrolla l'ultimo
    backup sulla chiavetta dopo `importato_il` e riempie la memoria del processo (`memoriaImport`: riga del registro,
    `FileInfo`, ora). Rilegge l'archivio solo se la memoria non è della stessa riga, dello stesso file (inode e
    dispositivo, byte, ora di modifica) o ha più di `ValiditaRicontrollo` − `AnticipoRicontrollo` (24 h − 1 h). **Un
    ricalcolo alla volta** per processo (mutex `calcolo`): chi arriva durante un ricalcolo aspetta e usa la memoria
    appena riempita (l'ora si rilegge dopo l'attesa). Un ricalcolo fallito svuota la memoria; un errore che arriva
    prima del ricalcolo (registro, orologio, `Lstat`, ctx) la lascia com'era, anche fresca, ma non sblocca niente di
    sbagliato: `BloccatoDopoImport` rifà gli stessi controlli prima di fidarsi. L'errore torna al chiamante.
    **Attesa dopo un fallimento (nota 8c, slice 123):** un ricalcolo non riuscito (non per il ctx) si ricorda per riga
    e file (inode e dispositivo, byte, ora di modifica); per `AttesaDopoFallimento` (10 min, poi il doppio a ogni
    fallimento della stessa riga sullo stesso file, fino a `MaxAttesaDopoFallimento`, 6 h) prepara non rilegge e dà lo
    stesso errore («non riletto fino alle …»), e la memoria resta vuota: `BloccatoDopoImport` dice bloccato. Una riga
    nuova, un file cambiato, un orologio indietro o un ricalcolo riuscito fanno rileggere o dimenticano l'attesa.
  - `db.BloccatoDopoImport(ctx, q)`: **dentro** la transazione o il lucchetto; **non rilegge mai l'archivio**:
    registro, `Lstat`, byte e memoria (stessa riga, stesso file, meno di 24 h). Senza memoria fresca dice bloccato
    `(true, nil)`. Con un errore qualsiasi `(true, err)`.
  - Chiamanti (gopls, `findReferences`), ognuno con `PreparaBloccoImport` prima: `audit.Conservazione.Applica` (prima
    dei lotti; `bloccataDopoImport` in ogni transazione di lotto, `(true, err)` con un errore), `buste.ScadenzaDettati`
    (prima della transazione; un errore di prepara è l'errore del giro), `media.Pulizia.cancellaInCoda` (prima
    dell'attesa del backup e del lucchetto dell'archivio; un errore di prepara va unito a quello del giro, i
    temporanei si tolgono comunque e la coda resta), `media.Pulizia.ConLucchettiESvuota` (l'eliminazione definitiva
    dal cestino, slice 139: prepara prima dei lucchetti, un errore di prepara torna come errore dello svuotamento).
    Nel registro della pulizia la causa è `registro_backup`. (`CancellaInCodaConLucchetto` non c'è più dalla 139:
    invertiva l'ordine dei lucchetti, difetto 6a.)
- **Costo, com'è davvero.** Un archivio di ~3,6 GB (stima, non misurata: secondi da disco interno, 1-2 minuti da una
  chiavetta) si rilegge **solo** in `PreparaBloccoImport`, fuori da transazioni e lucchetti: al primo giro dopo ogni
  avvio di `serve` (la memoria è del processo), poi circa ogni 23 ore, e quando cambiano la riga o il file. Mentre
  rilegge, salvataggi e caricamenti non aspettano; aspetta solo il giro che ha chiamato prepara (e un secondo giro che
  prepara insieme). Limite: un contenuto cambiato con la stessa ora di modifica e lo stesso inode (bit rot, un
  `touch` a mano) si vede al ricalcolo dopo, entro un giorno.
- **Cosa non c'è dello standalone:** la firma HMAC e la sua chiave (il registro sta nel database, nel volume cifrato:
  chi può scriverci può già cancellare i dati), l'immagine e la generazione (al loro posto: archivio al suo percorso e
  registro svuotato dal ripristino, 130).

## Backup: chiavetta, rotazione e pulizia (slice 123, OPS-16 parte, OPS-28 parte, D-11, D-114)

- **Comando:** `gestrip backup -chiavetta DIR [-db FILE]` (una sola fra `-cartella` e `-chiavetta`). Dalla 124 la
  sequenza è `backup.Giro`, la stessa del backup notturno (con `DIR` dalla riga `backup_chiavetta` del file
  dell'apparecchio, non dalla pagina: vedi «Backup: lavoro notturno, lucchetto e pulizia»). Nell'ordine:
  `backup.ApriChiavetta` (controlli e lucchetto) → `PulisciPending` → `Cifra` → `VerificaArchivio` →
  `DestinazioneDaRegistrare` → riga nel registro → `Ruota`. Stampa ogni `.pending` tolto, ogni archivio tolto dalla
  rotazione e ogni archivio con il nostro nome lasciato perché il registro non lo conosce; un errore della rotazione dà
  «ROTAZIONE NON RIUSCITA» e uscita 1 dopo «backup riuscito» (il backup è buono). `-cartella` non pulisce e non ruota.
- **Controlli della chiavetta** (`controllaChiavetta`, ognuno un rifiuto con il suo errore): fuori dalla cartella dei
  dati (come `Cifra`), non la radice; **punto di montaggio**: `st_dev` diverso da quello della cartella sopra **e** una
  riga di `/proc/self/mountinfo` con quel punto esatto (sequenze `\040` tolte; con più montaggi sullo stesso punto vale
  l'ultima riga) → `ErrNonMontata`; **dispositivo diverso dai dati**: `st_dev`, maggiore:minore e sorgente del
  montaggio diversi da quelli del montaggio che contiene la cartella dei dati (un bind mount di una cartella del disco
  dei dati non passa) → `ErrStessoDisco`; **sorgente `/dev/…`** (niente tmpfs, rete, overlay) → `ErrNonChiavetta`;
  non `ro` e scrivibile (statfs `ST_RDONLY`, `access(W_OK|X_OK)`) → `ErrChiavettaSolaLettura`. Lo spazio lo
  controlla `Cifra` con la stima dell'archivio; se manca il backup fallisce e **non si cancella niente per fare
  spazio** (risposta D). Il percorso registrato è quello vero (collegamenti risolti). Lo strato stat/mountinfo/permessi
  (`sistemaMontaggi`) è una variabile: i test simulano i casi senza montare niente.
- **Lucchetto della destinazione** (`Destinazione`): flock esclusivo **sulla cartella** (aperta `O_DIRECTORY`), preso
  senza aspettare (`ErrDestinazioneOccupata`), per tutto il giro, con `-cartella` e con `-chiavetta`. Con
  `-chiavetta` la cartella aperta e bloccata dev'essere sul dispositivo controllato (fstat del descrittore, dallo
  strato `sistemaMontaggi`; revisione della 123): una chiavetta smontata fra il controllo e l'apertura lascerebbe
  bloccare la cartella vuota del punto di montaggio sul disco dei dati → `ErrChiavettaCambiata`. Dopo il flock si
  tiene il descrittore: elenchi (`openat(".")`), `fstatat(AT_SYMLINK_NOFOLLOW)` e `unlinkat` lavorano sulla cartella
  bloccata, non sul percorso. Non è la regola «mai due backup insieme» (6b, 124): due backup in due cartelle diverse
  passano ancora.
- **Registro:** `DestinazioneDaRegistrare` dà `chiavetta` solo per una destinazione aperta con `ApriChiavetta` che,
  alla fine (`ConfermaChiavetta`), ripassa tutti i controlli con lo stesso percorso, dispositivo e sorgente, con la
  cartella bloccata (fstat del descrittore) ancora sul dispositivo controllato e l'archivio dentro, file normale dello stesso dispositivo; altrimenti `cartella`
  (anche per la verifica fallita), e con `-chiavetta` il comando dice «BACKUP NON RIUSCITO sulla chiavetta», non ruota
  ed esce con 1.
- **Pulizia dei `.pending`** (`PulisciPending`): solo con `-chiavetta`, solo nella sua cartella, con il lucchetto
  preso (ogni backup del Go che scrive lì lo tiene), solo i nomi esatti `gestrip-backup-AAAAMMGGTHHMMSSZ.tar.age.pending`
  con una data vera, solo file normali (collegamenti e cartelle restano). Un errore ferma il backup.
- **Rotazione 7 + 4** (`Destinazione.Ruota`, `daTenere`; fallisce chiusa, `ErrRotazione`):
  - parte solo su una chiavetta e solo se l'**ultima riga `ok` sulla chiavetta** del registro (`db.UltimoVerificatoSullaChiavetta`,
    quella che sblocca) è proprio il nuovo archivio (percorso, SHA-256, byte) e il file c'è con quei byte;
  - guarda solo i nomi esatti di `NomeArchivio`, file normali dello stesso dispositivo; un collegamento o una cartella
    con quel nome, o un file su un altro dispositivo, si lascia; un nome **registrato** dopo `adesso` o dopo il nuovo
    ferma tutto (orologio); uno senza riga si lascia e la rotazione va avanti (una copia a mano da una macchina con
    l'orologio avanti non deve bloccarla per sempre);
  - **cancella solo archivi che il registro conosce** (`db.ArchiviNellaCartella`: una riga, di qualunque esito e
    destinazione, con lo stesso percorso e gli stessi byte); uno senza riga (copiato a mano, di un'altra macchina, di
    prima di un ripristino) si lascia e si dice;
  - **cosa si tiene**, fra i verificati (riga `ok` con gli stessi byte; lo SHA-256 dei vecchi non si ricalcola), con
    giorni e settimane nel fuso del negozio (`clock.Roma`; il nome è in UTC): l'ultimo archivio di ognuno dei 7 giorni
    più recenti che ne hanno uno; poi l'ultimo di ognuna delle 4 settimane ISO più recenti **prima** della settimana
    del più vecchio giornaliero (fino a 11). Un giorno di 23 o 25 ore conta come uno; la settimana ISO va a cavallo
    dell'anno. Il nuovo non si toglie mai. Gli archivi registrati solo come falliti non contano fra i 7 + 4: restano
    finché sono dal giorno del più vecchio giornaliero in poi (una verifica caduta per un errore passeggero lascia
    comunque un punto di ripristino), poi si tolgono;
  - prima di ogni `unlinkat` si riguarda il nome (stesso inode, dispositivo, byte, tipo, ora di modifica e di cambio
    di stato: ext4 riusa subito un inode tolto): un cambio, un errore o il ctx
    finito fermano la rotazione (quello già tolto resta tolto); alla fine fsync della cartella.
- **Nota 6c, `RENAME_NOREPLACE`:** con EINVAL o ENOSYS (FUSE senza rename2 come ntfs-3g, CIFS, 9p)
  `rinominaSenzaSovrascrivere` ripiega su `link` + `unlink` del vecchio nome: link non sovrascrive mai (EEXIST). Un
  blackout fra i due lascia due nomi dello stesso file: il `.pending` lo toglie la pulizia, ma se la rinomina era della
  chiavetta e il processo muore dopo il link il nome finale **non ha una riga nel registro**: la rotazione non lo
  tocca mai e va tolto a mano (lo dice «lasciato …» nell'uscita). Se anche
  link non va (FAT sotto FUSE), `ErrRinominaNonSupportata` dice di formattare in exFAT o ext4 con il driver del kernel.
  exFAT, vfat, ext4 e ntfs3 del kernel accettano `RENAME_NOREPLACE`: il ripiego serve solo a FUSE e rete.
- **Nota 7b:** dopo l'fsync `Cifra` chiede `posix_fadvise(DONTNEED)` sul file (`scaricaCache`): la verifica rilegge
  dal supporto, non dalla cache delle pagine. Solo un aiuto (il kernel può ignorarlo, la cache del dispositivo resta);
  un errore non ferma niente.
- **Fuori da Linux** la chiavetta, il lucchetto e la rotazione rifiutano (`sistema_altri.go`).

## Backup: lavoro notturno, lucchetto e pulizia (slice 124, OPS-28 parte, D-115, note 6b e 7(e))

- **Il giro intero** è `backup.Giro.Esegui` (`internal/backup/giro.go`): la sequenza che fino alla 123 stava in
  `faiBackup`, ora la stessa per `gestrip backup`, il lavoro notturno e «Esegui adesso». Vuole il lucchetto dei
  backup già preso (`ErrSenzaLucchetto`), poi: cartelle temporanee rimaste → destinazione con il suo lucchetto →
  `.pending` della chiavetta → `Cifra` → verifica → destinazione da registrare → registro → rotazione. Le righe per
  chi guarda (`Dire`) sono quelle del comando della 123, più «tolta <dati>/.backup-…, cartella temporanea rimasta da
  un backup interrotto». `Riuscito` vuol dire riga `ok` con la destinazione giusta; riuscito con un errore è la
  rotazione non riuscita. **La riga della verifica fallita si scrive anche dopo lo stop** (`context.WithoutCancel`):
  l'archivio scritto resta sulla destinazione, e senza una riga la rotazione non lo toglierebbe mai. Questa scrittura e
  la riga dello storico durano al più `TempoScritturaStorico` (30 s): un database bloccato non tiene fermo lo stop.
- **Lucchetto dei backup** (nota 6b): `backup.PrendiLucchetto(dati)`, flock esclusivo su `<dati>/.lucchetto-backup`
  (0600, `O_NOFOLLOW`, non entra nell'archivio), senza aspettare: occupato è `ErrBackupInCorso`. Lo prendono il
  backup notturno, «Esegui adesso», `gestrip backup` e `gestrip verifica-backup` (che estrae il database nel volume
  dei dati: anche i controlli dello spazio non si sovrappongono). Il flock vale per descrizione di file aperto,
  quindi esclude anche due prese nello stesso processo. **Ordine dei lucchetti:** 1. questo; 2. la cartella della
  destinazione (123); 3. dentro `Scrivi` le cancellazioni dei media (condiviso, con l'attesa interrompibile). I
  primi due non aspettano mai; la pulizia dei media prende solo il 3. Il comando va lanciato come l'utente di
  `serve`, come gli altri comandi del backup (il file del lucchetto di root 0600 fermerebbe `serve`).
- **Pulizia delle cartelle temporanee** (nota 7(e), decisa dal coordinatore): `Lucchetto.PulisciResti`, solo con il
  lucchetto preso, solo i nomi esatti `.backup-<1-10 cifre>` e `.verifica-backup-<1-10 cifre>` (il suffisso di
  `os.MkdirTemp`), solo cartelle vere (un file o un collegamento con quel nome restano), tolte con
  `os.Root.RemoveAll` dentro la cartella dei dati (i collegamenti dentro si tolgono, non si seguono). All'avvio di
  `serve` (`backup.PulisciAllAvvio`, prima delle facce, anche con `-senza-lavori-automatici`; con un backup in
  corso in un altro processo non tocca niente e lo scrive nel registro) e all'inizio di ogni giro.
- **Backup notturno** (`backup.Notturno`, `internal/backup/notturno.go`), dentro `serve` fra i lavori in sottofondo:
  - **dove:** solo la chiavetta della riga `backup_chiavetta = /punto/di/montaggio` del file dell'apparecchio
    (percorso assoluto e pulito, non la radice). Scelta della 124: è una proprietà della macchina, la decide
    l'installer (T5.4) insieme al montaggio, e non viaggia con il database: una copia ripristinata altrove non
    scrive sulla chiavetta della macchina vecchia. Senza la riga il backup non è configurato: il lavoro lo scrive
    una volta nel registro ed esce, «Esegui adesso» dà `ErrNonConfigurato`, nessuna riga nello storico (dalla 126 lo
    dicono il banner e la pagina Backup);
  - **quando:** ogni giorno, anche nei giorni di chiusura (D-115: `jobs.giorni_apertura` qui non conta), all'ora
    della chiave solo Go `backup.ora` («HH:MM» o «HH:MM:SS», altrimenti 02:30; dalla 133b la scrive il titolare
    nella pagina Backup, sezione «Backup: ora del backup dalla pagina»). Ogni esecuzione ha un **turno**, il giorno del negozio dell'ultima ora del backup passata
    (`backup.Turno`, sull'ora del muro di Roma come la 094: alle 01:00 è ancora il turno di ieri; il 29/03 le 02:30
    arrivano alle 03:00; il 25/10 nell'ora ripetuta, fra le 02:00 e le 02:29 CET, il turno torna quello di ieri: se
    ieri è fatto non succede niente, ma se il turno di ieri non era fatto e ha ancora tentativi lì si rifà, e si ha
    un backup in più a un'ora di distanza, innocuo). Un turno è da fare finché non ha un'esecuzione **automatica** `ok` o
    `avviso`, con al più 3 tentativi (`TentativiPerTurno`) a distanza di almeno 30 minuti (`AttesaFraTentativi`;
    con l'orologio tornato indietro si riprova). «Esegui adesso» non conta per il turno;
  - **recupero:** il lavoro aspetta 10 minuti dall'avvio di `serve` (`AttesaDopoAvvio`, risposta C), poi fa un giro
    al minuto; se l'apparecchio era spento all'ora del backup il turno (anche quello di ieri) si fa allora;
  - **mai due insieme:** con il lucchetto occupato (un «Esegui adesso», il comando, una verifica) il giro non fa
    niente e riprova al minuto dopo, senza righe;
  - **stop:** il backup gira con il contesto dei lavori di `serve`; allo stop `Cifra` e la verifica si fermano
    (`.pending` e cartelle temporanee tolti), nessuna riga nello storico (il turno resta da fare), il lucchetto si
    rilascia, e `serve` aspetta il lavoro prima di chiudere il database. Un panico è un'esecuzione `fallito` con
    `DettaglioPanico` (tipo e stack solo nel registro);
  - **peso sull'app:** come la 119: le scritture nel database aspettano solo `VACUUM INTO` (secondi), la coda delle
    cancellazioni dei media aspetta il backup, i salvataggi no. Niente priorità di CPU o disco più bassa (una
    goroutine non ha un suo nice): di notte non serve; il recupero di giorno e «Esegui adesso» pesano come un
    `gestrip backup` lanciato a mano.
- **Storico** (`esecuzioni_backup`, migrazione 0022, solo Go): una riga per esecuzione arrivata in fondo, mai
  modificata (se la riga non si scrive, l'esecuzione automatica si conta in memoria per il suo turno, così un
  database guasto non fa ripartire un backup intero a ogni giro: al più 3 per turno, e un backup riuscito senza riga
  chiude il turno; dopo un riavvio la memoria è vuota): avvio (`automatico`, `a_mano`), turno, inizio e fine, esito (`ok`, `avviso` = backup buono ma
  rotazione non riuscita, `fallito`), motivo (al più 1000 byte, solo per avviso e fallito), archivio. Perché una
  tabella nuova: `verifiche_backup` ha righe solo per gli archivi scritti e verificati (un backup che non parte non
  lascerebbe traccia, e il lavoro riproverebbe ogni minuto); `esecuzioni_lavori` viene dallo standalone, il suo CHECK
  ha solo i tre lavori e la pagina «Promemoria e job», confrontata dal banco, la mostra. Nel registro del server
  solo esito e tipo dell'errore; il motivo intero nello storico. Il comando `gestrip backup` non scrive qui (scrive
  il registro dei backup, come prima). `Notturno.Storico` la legge (per la 126).
- **«Esegui adesso»** (`POST /settings/backup/esegui`, `internal/web/backup.go`, solo titolare, CSRF dalla catena di
  `f.rotta`): `Notturno.EseguiAdesso` prende subito il lucchetto (occupato: «Un backup è già in corso: riprova
  quando ha finito.», niente parte) e fa il backup in sottofondo (`lancia` di `serve`, che con l'arresto iniziato
  dice no, o con il contesto dei lavori già finito: `ErrFermato`); torna a `/settings/backup` con «Backup avviato: …». Il pulsante e
  il messaggio stanno nella pagina `GET /settings/backup` (126). Funziona anche con `-senza-lavori-automatici`.

## Backup: prova di ripristino settimanale e media rovinati (slice 125, OPS-28 parte, D-15, D-116)

- **La prova** (`backup.Prova`, `internal/backup/prova.go`, risposta G): sull'ultimo backup verificato sulla
  chiavetta **del registro** (`db.UltimoVerificatoSullaChiavetta`, quello da cui si ripartirebbe e che sblocca D-11),
  con il lucchetto dei backup già preso: cartelle temporanee rimaste → `ApriChiavetta` (controlli e lucchetto della
  chiavetta, stesso ordine dei lucchetti del giro) → età dell'archivio (ora di cattura del registro contro l'inizio
  della prova: **più di 8 giorni**, `EtaMassimaProva`, è `ErrProvaVecchio`; otto giorni esatti passano; nel futuro è
  `db.ErrOrologioBackup`) → l'archivio sta nella chiavetta configurata (`ErrProvaFuoriChiavetta`) ed è ancora un file
  della chiavetta (`ConfermaChiavetta`) → la verifica completa della 121 (`VerificaArchivio`: chiave dei backup di
  `secrets/`, integrity_check e conteggi sul database estratto in `<dati>/.verifica-backup-…`, poi tolta) → stessi
  byte, SHA-256 e ora di cattura del registro (`db.ErrArchivioCambiato`). Fallisce anche senza chiavetta configurata
  o montata e senza un backup verificato nel registro (`ErrProvaSenzaBackup`). Non scrive archivi né tocca la
  rotazione.
- **Quando:** nel lavoro notturno (`Notturno.Lavoro`), nello stesso giro dopo il backup. Ogni prova ha una
  **settimana**, la domenica del turno del backup (`backup.SettimanaDi(Turno(adesso, ora))`). La prova della
  settimana è dovuta (`Notturno.ProvaDovuta`) appena il turno del backup di adesso è **chiuso** (un'esecuzione
  automatica `ok`/`avviso`, o i 3 tentativi finiti): la domenica alle 02:30 parte subito dopo il backup della
  domenica, sull'archivio appena scritto. Con l'apparecchio spento la domenica notte parte al primo giro utile della
  settimana, dopo il backup di recupero (10 minuti dall'avvio). Tentativi come il backup (`daRifare`): al più 3 per
  settimana, a 30 minuti l'uno dall'altro, fino alla prima riuscita; le prove a mano non contano. Con il lucchetto
  occupato il giro non fa niente. Uno stop a metà non lascia righe; un panico è una prova fallita con
  `DettaglioPanico`; una riga che non si scrive si conta in memoria (come il backup, revisione della 124).
- **Registro delle prove** (`prove_ripristino`, migrazione 0023, solo Go, `internal/db/prove_ripristino.go`): una
  riga per prova arrivata in fondo: avvio (`automatico`, `a_mano`), settimana, inizio e fine, esito (`ok`,
  `fallita`), motivo (≤ 1000 byte, solo per `fallita`), archivio, SHA-256 e ora di cattura (sempre per `ok`), media
  rovinati. Tabella nuova e non `verifiche_backup` (una seconda riga `ok` cambierebbe «l'ultimo verificato» di D-11 e
  farebbe righe doppie nella rotazione) né `esecuzioni_backup` (il suo CHECK e i turni sono del backup). **Per la
  126:** `db.ProvaSettimanaleFallita` (l'ultima prova, automatica o a mano, è fallita: allarme acceso; una riuscita
  dopo lo spegne) e `db.UltimaProvaRipristino` (per dire «mai fatta» o da quando).
- **`gestrip prova-backup -chiavetta CARTELLA [-db FILE]`**: la stessa prova a mano, con il lucchetto dei backup
  (occupato: rifiuta subito, senza righe); scrive la riga `a_mano` (spegne o accende l'allarme, non conta per il
  calendario); esce con 1 se la prova non riesce. Stesso utente di `serve`, come gli altri comandi del backup.
- **Media rovinati (D-116, scelta A di Stefano):** la verifica (`VerificaArchivio`, quindi ogni backup, la prova e
  `verifica-backup`) confronta lo SHA-256 di ogni `media/<chiave>` (già calcolato per l'inventario) con il nome. Un
  media rovinato sul disco entra nell'archivio così com'è, con l'impronta vera nell'inventario: l'archivio è
  coerente, quindi **non** è un rifiuto. `Verificato.MediaRovinati` dà le chiavi in ordine; il giro lo dice
  («ATTENZIONE: N media con il contenuto diverso dal nome…») e la riga del registro resta `ok` (vale per D-11 e la
  rotazione) con `media_rovinati` (il numero) e `media_rovinati_nomi` (i primi 100, `MaxNomiRovinati`, array JSON),
  colonne nuove di `verifiche_backup` (0 e `[]` per le righe di prima). **Per la 126:** `db.MediaRovinati` (quelli
  dell'ultimo backup verificato sulla chiavetta: lo stato resta finché un backup nuovo non li trova più). Costo:
  nessuno SHA-256 in più, un confronto di 64 byte per media.

## Backup: banner e pagina Impostazioni → Backup (slice 126, OPS-28 parte, tema E, risposta H)

- **Stato** (`backup.Stato`, `Notturno.Stato`, `internal/backup/stato.go`): configurazione, controlli della chiavetta
  della 123 senza aprirla né prenderne il lucchetto (`backup.ControllaChiavetta`: stat, statfs, access,
  `/proc/self/mountinfo`), ora del backup e prossimo giro (`ProssimoGiro`), turno da fare, ultime 10 esecuzioni
  (`Storico`), ultime 10 righe del registro (`db.UltimeVerificheBackup`), ultimo backup verificato sulla chiavetta,
  primo backup sulla chiavetta e istante più avanti del registro (`db.IstantiRegistroBackup`), ultima prova
  (`db.UltimaProvaRipristino`), media rovinati (`db.MediaRovinati`). Niente letture degli archivi.
- **Problemi** (`Stato.Problemi`, codici fissi per gli avvisi della 127): senza `backup_chiavetta` solo
  `non_configurato`; altrimenti `chiavetta` (i controlli non passano), `backup_fallito` (l'ultima esecuzione, a mano
  o automatica, è `fallito`; un `avviso` no), `backup_vecchio` (nessun backup verificato sulla chiavetta, o l'ultimo
  catturato **più di 26 ore** fa, `EtaMassimaBackup`), `orologio` (un istante del registro nel futuro, nota 8(a)),
  `prova_fallita` (`db.ProvaSettimanaleFallita`), `prova_mancante` (l'ultima prova riuscita finita più di 8 giorni
  fa, o mai una prova con il primo backup sulla chiavetta di più di 8 giorni: nota 10(c)), `media_rovinati` (D-116).
  I testi dicono cosa fare, senza percorsi né chiavi (solo date).
- **Banner** (`allarmeBackup`, `internal/web/backup.go`, template `allarmeBackup` in `base.html`: un `<aside>`
  etichettato, senza `role="alert"` e senza heading prima dell'`h1`; classe `.allarme-backup`, fuori da `.flash` che
  `app.js` toglie e rimette): solo sulle pagine con il guscio interno (`guscioPer`), solo per il titolare, mai sulla
  pagina Backup (che ha gli stessi problemi nel riquadro) né sulla firma (`senzaAllarmeDelModello`: il tablet va al
  cliente). Lo stato si legge al più una volta al minuto per faccia (`durataAllarme`, cache con l'orologio della
  faccia; un orologio tornato indietro rilegge), **una lettura alla volta** in una goroutine (`avviaLettura`,
  senza la cancellazione della richiesta) aspettata al più 5 s (`tempoStatoBackup`): scaduto il tempo «non si
  legge»; con una lettura già in corso le altre pagine non aspettano e mostrano l'ultimo banner o «non si legge»
  (una chiavetta appesa non ferma le pagine e non accumula goroutine). La pagina Backup legge sempre e rinnova la
  cache. Lo stato illeggibile accende il banner, mai lo spegne. **Con `-senza-lavori-automatici`**
  (`Notturno.ConLavoroSpento` da `serve`) tacciono solo `non_configurato`, `backup_vecchio` e `prova_mancante`
  (nessun backup automatico è atteso); chiavetta, esecuzione fallita (anche da «Esegui adesso»), prova fallita,
  media rovinati, orologio e «non si legge» suonano. Nel banco (nessuna chiavetta configurata) c'è solo
  `non_configurato`, quindi il banner tace. L'apparecchio non usa mai l'opzione (avviso all'avvio; regola per la
  guida della T5.4).
- **Pagina** `GET /settings/backup` (solo titolare, sola lettura, senza JavaScript): stato e problemi, chiavetta
  («inserita e pronta» / «non risponde» / «non configurata», mai il percorso), ora del backup notturno (dalla
  133b con il campo e «Salva», nota 10(a) chiusa), prossimo backup, modulo «Esegui adesso» (POST
  della 124, CSRF), ultime esecuzioni con avvio, esito, durata e motivo, backup verificati con destinazione, esito,
  dimensione e **solo il nome** del file, ultima prova di ripristino, media rovinati (numero e nomi in un
  `<details>`). Il «Motivo» è il testo grezzo dell'errore (può avere percorsi): solo per questa pagina, **gli avvisi
  della 127 non lo riusano** (usano `Problema.Testo`).
- **Testo della chiavetta** (`testoChiavetta`): «non c'è» solo per `ErrNonMontata`/`ErrDestinazione`; sola lettura e
  altro disco hanno il loro; un errore della cartella dei dati o della tabella dei montaggi dice «problema
  del PC, chiedi assistenza».

## Backup: avvisi dell'allarme al negozio (slice 127, OPS-28 parte, tema E, risposta H, D-16)

- **Cosa** (`backup.Avvisi`, `internal/backup/avvisi.go`): i problemi del banner (`Stato.Allarme`, con la stessa regola
  di `-senza-lavori-automatici`) detti al negozio su email (al mittente dell'SMTP) e Telegram (alla chat del negozio),
  come i lavori della 094, **solo sui canali attivi** (configurati e accesi, D-16): con i canali spenti solo il banner.
  Righe della coda in uscita (`uscita.Coda.AccodaIn`, destinatario `shop`, audit `outgoing.queued` con attore
  `scheduler`), mai invii diretti.
- **Regola** (`decidiAvviso`): un problema per **codice** (`Problema.Codice`). Un giro manda al più un messaggio per
  canale: «problema nuovo» se nasce almeno un codice (con i risolti e gli ancora aperti), altrimenti «risolto» se se
  ne risolve almeno uno (con gli ancora aperti, o «tutto a posto»), altrimenti il **promemoria**: al primo giro dalle
  **09:00 del negozio** (Europe/Rome, `OraPromemoria`) di un giorno in cui nessun messaggio ha ancora elencato
  problemi aperti; tutti i giorni, anche di chiusura. Nascita e risoluzione partono subito, a ogni ora. Lo stesso
  codice con un testo diverso (chiavetta assente → in sola lettura) è lo stesso problema. **Isteresi** (revisione):
  un codice aperto che manca è «risolto» solo dopo 30 minuti di fila (`AttesaRisolto`); se torna prima non parte
  niente e resta aperto con la sua data di nascita; l'inizio dell'assenza è nello stato durevole. Senza configurazione
  gli altri codici sono nascosti, non risolti.
- **Testi:** solo `Problema.Testo` (codici fissi e date) e i titoli fissi `titoliAvviso` per il «risolto»; mai il
  «Motivo» grezzo né percorsi (nota 11(b) chiusa). L'email ha l'oggetto, Telegram testo semplice.
- **Stato durevole:** `backup.avvisi` in `impostazioni` (solo Go, `importer.ChiaviSoloGo`): JSON con i codici
  avvisati (e quando) e il giorno dell'ultimo messaggio con problemi aperti, scritto **nella stessa transazione**
  delle righe della coda: un riavvio non rimanda e non perde. Uno stato illeggibile vale «niente avvisato» (si ridice).
- **Lavoro:** in `serve`, primo giro 30 minuti dopo l'avvio (`AttesaAvvisiDopoAvvio`: dopo il recupero del backup),
  poi ogni 5 minuti (`OgniQuantoAvvisi`); un panico o un errore non lo fermano. **Non parte con
  `-senza-lavori-automatici`** (banco e sviluppo: niente accodato). Canali spenti: non legge lo stato dei backup e
  non tocca `backup.avvisi`. Stato dei backup illeggibile: niente messaggio e niente «risolto» (il banner lo mostra).
  La lettura dello stato gira in una goroutine, una alla volta, aspettata al più 5 s (`TempoStatoAvvisi`): una
  chiavetta appesa vale «illeggibile» e lo stop di `serve` non la aspetta.

## Backup: copia remota SFTP (slice 128, OPS-16 destinazione remota, OPS-28, §8.2 n. 15, risposte E e F)

- **Cosa** (`backup.Remoto`, `internal/backup/remoto.go`): dopo il backup riuscito sulla chiavetta (riga `ok`
  «chiavetta» e rotazione), nello stesso giro e con gli stessi lucchetti, lo stesso archivio già cifrato e verificato
  va sul server SFTP (la Storage Box, un sottoaccount con la sua cartella). Solo con `-chiavetta` e con il giro
  notturno/«Esegui adesso» (tutti e tre `backup.Giro`), mai con `-cartella`. Dipendenze: `golang.org/x/crypto/ssh`
  (già nel go.mod per age, BSD-3) e `github.com/pkg/sftp` v1.13.13 (BSD-2, con `github.com/kr/fs` v0.1.0, BSD-3).
- **Configurazione:** `backup.remoto` in `impostazioni` (solo Go, `importer.ChiaviSoloGo`): JSON con host, porta,
  utente, cartella (assoluta, come la dà il server, non la radice), tipo e impronta SHA-256 della chiave del server
  (`ConfigRemota.Controlla`). Sta nel database e **viaggia con il backup**: la 130 deve spegnerla al ripristino
  (risposta I). Comando `gestrip backup-remoto -host H [-porta 23] -utente U -cartella C [-impronta SHA256:…]` e
  `-togli`; la pagina è della 129 (sezione sotto), con le stesse funzioni.
- **Impronta del server, mai accettata in silenzio:** senza `-impronta` il comando si collega solo fino alla chiave del
  server (`Remoto.ChiaveDelServer`: si ferma prima dell'autenticazione), ne stampa tipo e impronta ed esce con 1 senza
  scrivere; con `-impronta` scrive solo se il server si presenta con quella (confrontata da chi configura con quella
  pubblicata dal fornitore), se la chiave dell'apparecchio entra e se la cartella c'è (`Remoto.Prova`, `RealPath`). A
  ogni collegamento `controllaChiaveServer` vuole lo stesso tipo e la stessa impronta (niente known_hosts, niente
  «prima volta buona»), e l'handshake chiede solo gli algoritmi di quel tipo: un'altra chiave, o un server che non ha
  più quel tipo, è `ErrImprontaServer`, codice `impronta`, prima di autenticarsi.
- **Chiave dell'apparecchio:** ed25519 in `secrets/chiave_sftp` (formato OpenSSH, 0600, file normale del programma),
  creata da `gestrip chiave-sftp` (con il lucchetto dei backup; se c'è già la rilegge e non la cambia), che stampa la
  riga pubblica `ssh-ed25519 … gestrip-apparecchio` da incollare nel pannello. **Entra nell'archivio**
  (`segretiNellArchivio`, risposta B).
- **Caricamento** (`Remoto.Copia`): cartella remota con `Lstat` (una cartella vera) → pulizia dei `.pending` remoti
  (solo i nomi esatti `rePending`, solo file normali) → nessun file con il nome finale né con il `.pending` →
  spazio libero se il server lo dice (`statvfs@openssh.com`: meno dell'archivio più 64 MiB è `spazio`, senza
  l'estensione si prova) → `<nome>.pending` aperto con `O_EXCL`, scritto con `ReadFrom` (scritture concorrenti) da
  una pipe: la lettura dalla chiavetta (`openat` sulla cartella bloccata, `O_NOFOLLOW`, file normale con i byte
  verificati) gira in una goroutine a parte; lo SHA-256 dei byte mandati si ricalcola mentre vanno e deve essere
  quello della verifica → dimensione del `.pending` sul server → di nuovo nessun nome finale → rinomina
  `SSH_FXP_RENAME` (come OpenSSH non sovrascrive; prima il controllo nostro, perché un server che sovrascrivesse non
  ci schiacci un file) → dimensione del nome finale. Lo SHA-256 sul server **non si chiede**: SFTP non ha un comando
  per farlo (l'estensione `check-file` non c'è in OpenSSH); il download completo mensile della risposta E non è in
  questa slice. Un errore prima della rinomina toglie il `.pending` se la connessione c'è ancora, altrimenti lo toglie
  la copia dopo.
- **Registro:** la copia riuscita è una riga **`sftp`** `ok` di `verifiche_backup` (percorso sul server, SHA-256 e
  byte dell'archivio, conteggi e media rovinati della verifica). **Non sblocca niente** (D-11, risposta F): le letture
  che sbloccano guardano solo `chiavetta`; `ArchiviNellaCartella` (rotazione della chiavetta) ora esclude le righe
  `sftp`, e la rotazione remota usa solo quelle (`db.ArchiviRemotiNellaCartella`, `db.UltimoVerificatoRemoto`). Un
  nome finale con la dimensione sbagliata dopo la rinomina si toglie subito (`togliTroncato`, riguardandolo prima);
  se il server non lo lascia togliere ha una riga `fallita` con i byte visti sul server, così la rotazione lo toglie
  poi (revisione).
- **Rotazione remota 7 + 4:** `daTenere` della 123, solo nella cartella configurata (le righe del registro valgono
  anche con la stessa cartella vista dall'altra porta, `db.StessaCartellaRemota`, slice 133c), con le stesse regole di
  `Destinazione.Ruota`: parte solo se l'ultima riga `sftp` `ok` è la copia appena fatta; solo nomi esatti e file
  normali; cancella solo archivi con una riga `sftp` con gli stessi byte (un file con una riga solo `chiavetta` resta);
  un nome registrato nel futuro ferma tutto; prima di ogni `Remove` si riguarda il nome (tipo, byte, ora di modifica:
  su SFTP non c'è l'inode). Un errore è `avviso` (codice `rotazione`): la copia resta buona.
- **Tempi** (`TempoConnessioneRemota` 30 s, `TempoHandshakeRemoto` 30 s con autenticazione e avvio di SFTP,
  `TempoSenzaRisposteRemoto` 2 minuti, `TempoMassimoCopiaRemota` 6 ore): un sorvegliante segna «vivo» a ogni byte che
  arriva dal server e allo scadere, o allo stop di serve (il contesto del giro), chiude la connessione e la pipe della
  lettura: ogni operazione finisce con un errore e il giro esce. Lo stop durante la copia non lascia righe in
  `copie_remote` e l'esecuzione è `avviso` (il backup sulla chiavetta è fatto).
- **Storico delle copie** (`copie_remote`, migrazione 0024, solo Go, `internal/db/copie_remote.go`): una riga per copia
  arrivata in fondo, scritta dal giro anche dopo lo stop (staccato, 30 s): avvio, inizio e fine, esito (`ok`,
  `avviso`, `fallita`), codice fisso (`configurazione`, `chiave`, `rete`, `impronta`, `accesso`, `cartella`,
  `spazio`, `esistente`, `caricamento`, `controllo`, `registro`, `rotazione`, `altro`), motivo grezzo (≤ 1000 byte,
  solo per la pagina; gli errori di rete sono senza host, `senzaIndirizzo`), archivio sul server.
- **Il giro:** la copia non cambia `Riuscito`; un suo errore è un errore con `Riuscito`, quindi l'esecuzione è
  `avviso` e il turno è chiuso (non si rifà il backup per la copia remota; ci riprova la notte dopo). Righe per chi
  guarda: «copia remota: caricamento sul server», «tolto … dal server remoto …», «copia remota riuscita: <nome>
  (archivi sul server: N)», «COPIA REMOTA NON RIUSCITA: il backup sulla chiavetta è buono, la copia fuori sede no.»,
  «ROTAZIONE REMOTA NON RIUSCITA …».
- **Stato e avvisi:** `Stato` legge configurazione, ultima copia e ultima copia riuscita. Problemi (codici fissi, anche
  negli avvisi della 127 con i loro titoli): `remoto` (l'ultima copia è `fallita`, o la configurazione non si legge;
  testo per codice, `testoRemoto`, senza host, utente, cartella né impronta; un `avviso` no) e `remoto_vecchio`
  (nessuna copia riuscita da più di 26 ore, contate dalla configurazione se non ce n'è mai stata una; tace se c'è già
  `backup_vecchio` e con `-senza-lavori-automatici`). Senza configurazione nessuno dei due; spenta la copia remota, gli
  avvisi chiudono in silenzio i due problemi aperti (`chiudiRemotoSpento`: niente «risolto» falso, revisione).
- **Prove:** server SFTP finto `internal/sftpfinto` (SSH e SFTP veri, nello stesso processo, su un socket Unix in una
  cartella temporanea: niente porte né rete; `net.Pipe` no, perché client e server SSH scrivono insieme la versione e
  restano fermi), con guasti: spazio pieno, connessione che cade, server zitto, rinomina che sovrascrive, byte persi,
  spazio dichiarato.

## Backup: pagina della copia remota (slice 129, OPS-16 destinazione remota, risposta E)

- **Dove:** sezione «Copia remota (fuori dal negozio)» della pagina Impostazioni → Backup (`internal/web/backup_remoto.go`,
  `pagine/backup.html`), solo titolare, CSRF della catena. Dipendenza `Dipendenze.CopiaRemota`
  (`web.CopiaRemotaDelNegozio`), in serve `backup.NuovaConfigurazioneRemota` (`internal/backup/configura_remoto.go`);
  nil: niente sezione, azioni con l'errore. Rotte: `POST /settings/backup/chiave-sftp`, `…/remoto/impronta` (primo
  passo, ridisegna), `…/remoto` (conferma, ridisegna sugli errori, 302 se salva), `…/remoto/prova`, `…/remoto/togli`
  (con la spunta `remoto[conferma]`, anche con la configurazione illeggibile). Tutto con moduli normali, senza
  JavaScript. In serve `ConStop(ctx)`: lo stop interrompe la prova in corso (lo spegnimento HTTP dà 10 s).
- **Regole comuni a comando e pagina** (`configura_remoto.go`): `NuovaConfigRemota` controlla host, porta, utente e
  cartella **prima** di collegarsi (`*ErrCampoRemoto` con il campo, che la pagina segna con `aria-invalid`);
  `FissaRemoto` vuole l'impronta riscritta ben formata (`ErrImprontaMalScritta`), rilegge la chiave del server e la
  vuole uguale (`*ErrImprontaDiversa`, codice `impronta`, con l'impronta vista), poi `Prova` con quella chiave fissata
  e scrive solo se riesce, con la cartella vera del server (la radice è `cartella`). Il comando `backup-remoto` della
  128 usa le stesse funzioni. Dopo un errore il secondo passo torna solo con l'impronta riletta dal server (impronta
  diversa); nessun campo nascosto con l'impronta.
- **Tempi:** `Prova`, `ChiaveDelServer` e tutta `FissaRemoto` (un solo tempo) durano al più `TempoMassimoProvaRemota`
  (60 s, campo `Remoto.TempoProva`);
  allo scadere `ErrTempoRemoto` codice `rete` (`tempoDellaProva`); lo stop di chi chiede resta il contesto, senza
  codice. Una scadenza dell'handshake di `ChiaveDelServer` è anche lei `ErrTempoRemoto` (nota 13 chiusa).
- **Una alla volta:** `ConfigurazioneRemota` fa le operazioni di rete con un `TryLock`: la seconda è subito
  `ErrProvaInCorso` (non aspetta, non si collega); anche `Togli` passa dallo stesso turno. Nessun lucchetto che le altre pagine aspettano; la creazione della
  chiave prende il lucchetto dei backup (`ErrBackupInCorso`), come `gestrip chiave-sftp`.
- **Testi:** `testoErroreRemoto` traduce in parole del titolare (impronta diversa o cambiata, chiave non autorizzata,
  cartella che non c'è, porta chiusa `ECONNREFUSED`, nome non trovato `backup.ErrNomeServer`, tempo scaduto, chiave
  mancante, prova in corso); mai il testo grezzo dell'errore. Nel registro del server solo codice e tipo. La chiave
  privata non esce mai: la pagina mostra solo la riga pubblica (casella `input` in sola lettura, copiabile). Host, utente
  e cartella si vedono solo nella pagina del titolare (mai nel banner né negli avvisi, come nella 128).

## Backup: prova mensile della copia remota (slice 129c, OPS-28, risposta E)

- **Cosa:** `internal/backup/prova_remota.go`. Una volta al mese il lavoro notturno scarica dal server SFTP l'ultima
  copia remota del registro (`db.UltimoVerificatoRemoto`, riga «sftp» 'ok', nella cartella configurata o nella stessa
  vista dall'altra porta, slice 133c: si scarica dalla cartella configurata con il nome del registro) in
  `<dati>/.scarica-backup-<cifre>` (tolta sempre; dopo un blackout la toglie `PulisciResti`), confronta byte e
  SHA-256 con il registro, la verifica per intera (`VerificaArchivio`) e riconfronta SHA-256, byte e ora di cattura.
  Prima del collegamento: età della copia (`EtaMassimaCopiaProvata` = 8 giorni, come la prova settimanale; nel futuro:
  `orologio`), chiave dell'apparecchio, spazio locale (byte della copia + `MargineSpazio`). Sessione, sorvegliante e
  tempi della copia notturna (`collega`, `TempoMassimo` 6 ore, 2 minuti senza risposte, stop di serve); il download
  usa `sftp.File.WriteTo` (letture in parallelo) con un tetto ai byte del registro.
- **Calendario:** `MeseDi(turno)` = mese della `SettimanaDi(turno)`: il mese comincia con la **prima domenica**. La
  prova del mese è dovuta quando il turno del backup è chiuso **e** la prova settimanale di quella settimana è chiusa
  (riuscita o tre tentativi), nello stesso giro dopo di loro (`Lavoro`: backup → prova settimanale → prova remota).
  Finché il mese non ha una prova automatica riuscita (spento quella notte, o prove fallite) si **riprova ogni
  notte** dopo il backup, fino alla prima domenica del mese dopo; dentro ogni notte (colonna `turno`) `daRifare` (3, a
  30 minuti), anche dopo un riavvio; righe non scritte contate in memoria (`chiaveProvaRemota`, `chiaveMeseRemoto`).
  Una prova riuscita chiude `prova_remota_fallita` (revisione della 129c). Solo con chiavetta **e** copia remota
  configurate; configurata da meno di 26 ore senza copie registrate: aspetta la prima copia notturna.
- **Lucchetti:** solo quello dei backup (la chiavetta non serve). Non scrive nel registro dei backup (D-11 invariato) e
  non tocca la rotazione locale né remota.
- **Registro:** tabella `prove_remote` (migrazione 0025, solo Go, `db.RegistraProvaRemota`, `TentativiProvaRemota`,
  `UltimaProvaRemota`) con mese `aaaa-mm` e un **codice** fisso (`db.CodiciProvaRemota`: quelli della copia che
  valgono per il download più `nessuna`, `vecchia`, `orologio`, `assente`, `scaricamento`, `verifica`; `spazio` qui è
  lo spazio locale). Non `prove_ripristino`: ogni sua lettura (calendario, ultima prova, allarme) andrebbe filtrata.
- **Stato e avvisi:** `prova_remota_fallita` (ultima prova, automatica o a mano, non riuscita; testo per codice in
  `testoProvaRemota`, mai host, utente o cartella; suona anche con `-senza-lavori-automatici`) e
  `prova_remota_mancante` (nessuna prova da più di `EtaMassimaProvaRemota` = 36 giorni, contati dalla configurazione
  se mai fatta; tace con `-senza-lavori-automatici`, come `prova_mancante`). Solo con la copia remota configurata; la
  copia spenta li chiude in silenzio (`chiudiRemotoSpento`). Titoli in `titoliAvviso`.
- **Comando:** `gestrip prova-backup -remota [-db FILE]` (alternativo a `-chiavetta`): stessa prova, riga «a mano» (conta
  per l'allarme, non per il calendario), esce con 1 se non riesce; senza copia remota configurata non scrive niente.
- **Test:** sempre il server finto `internal/sftpfinto`, che dalla 129c ha anche i guasti delle letture
  (`LetturaCadeDopo`, `FermoAllaLettura`, `AllaPrimaLettura`).

## Backup: ripristino isolato (slice 130, OPS-18, OPS-19, D-12, risposta I)

- **Comando:** `gestrip restore -archivio FILE -cartella CARTELLA-NUOVA [-chiave FILE]` (`cmd/gestrip/ripristino.go`;
  uscita 2 per l'uso, 1 per un errore, che comincia con «RIPRISTINO NON RIUSCITO» e dice se la cartella non è stata
  creata). Senza `-chiave` chiede sullo standard error di incollare la riga `AGE-SECRET-KEY-…` del foglio e la legge
  (una riga) dallo standard input; con `-chiave` il file ha le regole di `LeggiChiave` (`backup.LeggiFileChiave`:
  file normale dell'utente, 0600). La chiave non si stampa mai. Stesso utente di `serve`, come gli altri comandi del
  backup. Stampa le righe della verifica (come `verifica-backup`), la cartella e il database, «COPIA ISOLATA: …», cosa
  il ripristino ha spento (email, Telegram, copia remota: solo quelli accesi nel backup), «registro dei backup
  svuotato» e la riga `gestrip serve -db …`.
- **`backup.Ripristina`** (`internal/backup/ripristino.go`), nell'ordine: chiave (`ChiaveDaTesto`, una sola identità
  X25519) → cartella (`controllaCartellaNuova`: assoluta e pulita; che non c'è, con la cartella sopra che c'è, o una
  cartella vera **vuota**, anche senza file nascosti; un collegamento, un file o una cartella con dentro qualcosa sono
  `ErrCartellaRipristino` / `ErrCartellaNonVuota`, prima di decifrare) → archivio (`O_NOFOLLOW`, file normale) →
  spazio nel volume della cartella sopra: byte dell'archivio + `MargineSpazio` (il tar decifrato non è più grande),
  altrimenti `ErrSpazio` → `.ripristino-XXXX` accanto alla destinazione (0700, stesso volume) con `media/` e
  `secrets/` → **la verifica completa della 121, la stessa funzione** (`verificaFile`, che `VerificaArchivio` usa
  per ogni backup, la prova settimanale e la prova mensile) con l'estrazione di tutto: database, ogni media e ogni
  segreto, file nuovi 0600 (`O_EXCL`) con fsync (`lettoreTar.radice`; la sola verifica estrae il solo database, senza
  fsync, come prima) → `secrets/chiave_backup` con la chiave data (la copia potrà fare i suoi backup) → migrazioni
  del programma (un backup di un programma più nuovo è un rifiuto; uno più vecchio si migra, e la riga lo dice) e
  `db.IsolaRipristino` → chiusura del database (checkpoint del WAL) → fsync delle cartelle → **pubblicazione**
  (`pubblicaCartella`): se la destinazione non c'è la si crea vuota con `Mkdir`, poi `rename(2)` (via
  `syscall.Rename`: `os.Rename` rifiuta sempre una cartella come destinazione), che mette una cartella al posto di
  un'altra **solo se questa è vuota** (`EEXIST`/`ENOTEMPTY` → `ErrCartellaNonVuota`: un file arrivato intanto non si
  perde mai) → fsync della cartella sopra. Con un errore, lo stop (Ctrl-C/SIGTERM) o un controllo che fallisce la
  temporanea si toglie e la destinazione resta com'era: mai una cartella dei dati a metà. Un blackout a metà lascia
  `.ripristino-XXXX` accanto alla destinazione: si toglie a mano (nessun lavoro la conosce: non sta nella cartella
  dei dati di nessuno).
- **Punto di montaggio:** una destinazione che è il punto di montaggio di un disco non si può rinominare
  (`EBUSY`/`EXDEV`): il messaggio dice di scegliere una cartella nuova al suo interno (`-db` di `serve` la segue).
- **Stato isolato nei dati** (`internal/db/ripristino.go`, decisione del capo-slice): `db.IsolaRipristino`, in una
  transazione sola, toglie `canale_email_acceso`, `canale_telegram_acceso` e `backup.remoto`
  (`backup.ImpostazioniSpenteDalRipristino`) mettendone il valore del backup in `Isolamento.Spento`, toglie
  `backup.avvisi` (e dalla 133b `backup.ora_cambiata`), svuota `verifiche_backup`, `esecuzioni_backup`, `prove_ripristino`, `copie_remote`,
  `prove_remote` e, dalla 271, `archivi_solo_rotazione` (`db.TabelleSvuotateDalRipristino`, nota 13(a) e (c)), rinnova la chiave del server tenendo la
  vecchia in `segreti` come `chiave_server_del_backup` (mai usata da `serve`; vedi i dubbi della ricevuta) e scrive
  `ripristino.isolato` in `impostazioni` (solo Go, `importer.ChiaviSoloGo`): JSON con formato (1), ora del
  ripristino, nome dell'archivio (mai il percorso), SHA-256, ora di cattura e `spento`. Un backup fatto da una copia
  ancora isolata, ripristinato di nuovo, tiene i valori e la chiave della macchina vera (quelli già messi da parte).
  Nessuna migrazione nuova.
- **`serve` legge lo stato a ogni avvio**, dopo le migrazioni (`db.LeggiIsolamento`); uno stato che non si legge
  (JSON rovinato, campi sconosciuti, formato diverso) ferma l'avvio prima delle facce (`db.ErrIsolamento`). Con la
  copia isolata: avviso «COPIA ISOLATA …» sullo stderr; **nessun provider** nella coda in uscita, anche con gli
  interruttori riaccesi a mano (la coda non gira e le righe restano `queued`, il lettore Telegram non parte, le prove
  delle pagine dei provider non trovano il canale); **nessuna chiavetta** anche con `backup_chiavetta` nel file
  dell'apparecchio («Esegui adesso» dà «non configurato»; il banner tace come con `-senza-lavori-automatici`); niente
  sezione della copia remota (`Dipendenze.CopiaRemota` nil); pianificatore, backup notturno e avvisi dei backup non
  partono; la faccia pubblica è `web.PubblicaInManutenzione`: `/healthz` com'è, ogni altra richiesta un 503 «Questa pagina è
  momentaneamente in manutenzione. Riprova più tardi o contatta il negozio.» (parole della C-137) in testo semplice, `no-store`, `Retry-After: 3600`, prima di ogni filtro (le
  pagine dei clienti non si registrano). La faccia interna funziona: si entra e si guarda. Conservazione dell'audit,
  pulizia dei media, miniature e sidecar restano (locali).
- **Chiave incollata, resti, permessi (revisione della 130):** con lo standard input su un terminale l'eco si toglie
  mentre si legge la riga (`senzaEco`, `golang.org/x/sys/unix`, `TCGETS`/`TCSETS`) e si rimette sempre, anche con un
  errore o con Ctrl-C (la lettura gira in una goroutine; con il contesto finito il comando esce e rimette l'eco). Prima
  di ripristinare il comando cerca cartelle `.ripristino-*` accanto alla destinazione e le **dice** con il percorso da
  togliere a mano (non le tocca: potrebbe essere un ripristino in corso). Una chiave con permessi larghi (per esempio
  su una chiavetta FAT o exFAT) dà `ErrChiavePermessi` con la frase «copia il file in una cartella tua … chmod 600».
- **Comandi da console sulla copia isolata** (`rifiutaCopiaIsolata`, `errCopiaIsolata`): `gestrip backup`
  (`-cartella` e `-chiavetta`: ruoterebbe gli archivi della chiavetta del posto dove gira la copia), `gestrip
  backup-remoto` (anche `-togli`) e `gestrip prova-backup` (`-remota` e anche `-chiavetta`, che scriverebbe una riga
  nel registro delle prove e prenderebbe il lucchetto della chiavetta) rifiutano un database con `ripristino.isolato`
  con «copia isolata: conferma prima che questa è la macchina vera …», dopo il lucchetto dei backup e prima di ogni
  scrittura; uno stato rovinato è un rifiuto anche lui. Restano `verifica-backup` (non apre il database dei dati e non
  scrive nel registro), `chiave-backup` e `chiave-sftp` (scrivono solo in `secrets/` della copia).
- **Uscita dall'isolamento:** la conferma della slice 131 (sezione sotto).
- **Test:** `internal/backup/ripristino_linux_test.go` (archivio inventato: cartella nuova, cartella vuota, piena,
  collegamento, file, spazio, chiave di un'altra macchina, archivio toccato, database rovinato dopo l'estrazione,
  stop, file arrivato prima della rinomina), `internal/db/ripristino_test.go`, `internal/web/manutenzione_test.go`,
  `cmd/gestrip/ripristino_linux_test.go` (`TestServeCopiaIsolata`: `serve` di prova avviato due volte sulla copia, con
  il bot configurato e gli interruttori riaccesi a mano, Bot API finto che conta le richieste, lavori iniettabili che
  segnano se partono).

## Backup: conferma del ripristino (slice 131, OPS-19, D-12, D-118)

- **Dove:** pagina **Impostazioni → Backup → ripristino** (`GET`/`POST /settings/backup/ripristino`, solo titolare,
  CSRF della catena, scheda «backup»; `internal/web/ripristino.go`, `pagine/ripristino.html`) e dalla console
  **`gestrip conferma-ripristino [-db FILE]`** (`cmd/gestrip/conferma_ripristino.go`; nome come gli altri comandi del
  backup in italiano, verbo e cosa; uscita 2 per l'uso, 1 per un rifiuto o un errore). Tutte e due chiamano
  **`backup.ConfermaRipristino`** (`internal/backup/conferma.go`). `restore` ha l'alias **`ripristina`** (D-118 (f)).
- **Prima della parola:** la pagina e la console dicono per prime di **spegnere la macchina vecchia** (o staccarla
  dalla rete), poi archivio, ora della copia e del ripristino, cosa si riaccende (`backup.ParoleRiaccese`: email e
  Telegram se valevano «1», copia remota se c'era) e **i messaggi in coda** (`stato = 'queued'`, ogni canale), con
  canale, destinatario, indirizzo, busta, oggetto e testo (dati del cliente: solo lì). Per ognuno «Scarta» (già
  scelto, la proposta della D-118 (b); un messaggio senza scelta nel modulo è scarta) o «Manda». La console chiede
  per ognuno «manda o scarta? [Invio = scarta, m = manda]» (una risposta non capita si richiede) e poi la parola.
- **La parola:** `backup.ParolaDiConferma` = `CONFERMO`, senza spazi ai bordi, maiuscole o minuscole.
- **La conferma, in una transazione sola** (lo scrittore è IMMEDIATE): copia isolata (`ErrNonIsolata`), parola
  giusta (`ErrParolaSbagliata`), una scelta per **ogni** messaggio in coda adesso e nessun altro id
  (`ErrCodaCambiata`: un messaggio accodato dopo che la pagina li ha mostrati, uno sparito, uno ripetuto o in tutte e
  due le scelte), tutto prima di scrivere; poi gli scartati vanno via dalla coda con `outgoing.queued_discarded`
  (canale, parte, busta, `reason: restore_confirmed`; mai testo né indirizzo, come lo scarto a mano della D-27), i
  «manda» restano `queued`; le impostazioni di `Isolamento.Spento` tornano con il valore del backup **solo se
  mancano** (`ON CONFLICT DO NOTHING`: un interruttore toccato dal titolare durante l'isolamento resta com'è, scelta
  prudente); si toglie `ripristino.isolato`; riga **`backup.restore_confirmed`** (risorsa `backup`, id l'archivio;
  dati `archive`, `sha256`, `captured_at`, `restored_at`, `reenabled` con le chiavi rimesse, `queued_kept`,
  `queued_discarded`; attore l'email del titolare o `console`). Un errore in un passo annulla tutto: mai canali
  accesi con la riga isolata ancora lì, né il contrario.
- **Riavvio, non a caldo:** il `serve` che è partito isolato **resta isolato fino al riavvio** anche dopo la
  conferma (nessun provider, pianificatore e backup fermi, faccia pubblica in manutenzione, «Esegui adesso» che
  rifiuta). È la via più semplice e sicura: niente si accende dentro un processo che gira, e il primo giro della coda
  lo fa il serve nuovo, quando gli scartati non ci sono più. La pagina, il banner e la console dicono di riavviare
  GestRip. I comandi `backup`, `backup-remoto`, `prova-backup` (`rifiutaCopiaIsolata`) funzionano subito dopo la
  conferma: leggono lo stato dal database.
- **Sottochiavi (D-118 (a)):** `db.SottoChiaviDiServe` (`internal/db/chiave.go`): sessione, CSRF e galleria dalla
  `chiave_server` di questa macchina (dopo un ripristino è quella nuova: sessioni e moduli vecchi non valgono); link
  email (conferma e disattivazione) e gettoni `g1.` degli artigiani da **`chiave_server_del_backup`** se c'è (così i
  link già mandati dalla macchina vecchia valgono), altrimenti dalla `chiave_server` come prima. Vale già durante
  l'isolamento (le email accodate nella copia e «mandate» alla conferma hanno link che valgono dopo). La chiave del
  backup non si cancella alla conferma; un altro ripristino la tiene (`INSERT OR IGNORE` della 130).
- **Copia isolata, cose nuove della 131:** `jobs.Pianificatore.ConCopiaIsolata` → «Esegui adesso» dei promemoria e
  dei job dà `jobs.ErrCopiaIsolata` («Niente è stato eseguito: questa è una copia isolata…»), prima di ogni lettura,
  niente righe; `assist.Impostazioni.SoloLocale` → estrazione e trascrizione con un indirizzo che non è questa
  macchina (`diQuestaMacchina`: http/https verso 127.0.0.1, localhost, ::1) valgono come non configurate (niente
  richieste, niente audit; la pagina dell'assistente mostra lo stesso quello che è salvato), i sidecar locali
  restano (D-118 (c)); **banner «Questa è una copia isolata»** (`web.Dipendenze.CopiaIsolata`, `guscio.CopiaIsolata`,
  modello `copiaIsolata` in `base.html`, `id="isolated-copy"`) su ogni pagina interna con un utente, per **tutto il
  personale**: al titolare il link alla conferma, agli altri «chiama il titolare»; dopo la conferma, finché serve non
  riparte, «Ripristino confermato: bisogna riavviare GestRip». Non sulla firma (tablet del cliente) né sulla pagina
  della conferma. Lo stato del banner si rilegge a ogni pagina con il solo `db.LeggiIsolamento`
  (`RipristinoDelNegozio.Isolata`; mai la coda con testi e indirizzi), solo nella copia isolata; uno stato che non si
  legge mostra il banner della copia isolata.
- **Revisione della 131:** nella copia isolata il client dell'assistente (estrazione e trascrizione) usa
  `trasportoSoloLocale`: il nome si risolve nel client e ci si collega solo se **ogni** IP risolto è di loopback
  (`IsLoopback`), verso il primo; così un `localhost` dirottato da `/etc/hosts` non esce. Un POST di conferma su una
  copia già confermata (dalla console o da un'altra scheda) mentre serve è ancora isolato dice «Ripristino già
  confermato: riavvia GestRip.». Un id di riga che non si legge o che non è in coda è un rifiuto (coda cambiata).
  Pagina e console dicono, accanto a «Manda», che con il canale spento il messaggio resta in coda finché non lo si
  riaccende. Lavori del giorno rifatti dopo la conferma: voce 15 di `docs/domande-aperte.md` (decisa: D-119, slice 133).
- **Nessuna migrazione nuova.** Nessuna dipendenza nuova.
- **Test:** `internal/backup/conferma_test.go` (conferma, rifiuti, conferma a metà con l'audit rotto da un trigger,
  interruttore toccato a mano, macchina mai ripristinata), `internal/db/chiave_test.go` (`TestSottoChiaviDiServe`),
  `internal/jobs/ritardi_test.go` (`TestEseguiAManoNellaCopiaIsolata`), `internal/assist/config_test.go`
  (`TestSoloLocaleNellaCopiaIsolata`), `internal/web/ripristino_test.go` (pagina, banner per titolare e dipendente,
  CSRF, parola, coda cambiata, promemoria), `cmd/gestrip/conferma_ripristino_linux_test.go` (comando, stop, e
  **`TestConfermaRipristinoFinoAlServeNormale`**: ripristino → serve isolato → conferma dalla console con serve
  acceso → serve riavviato; il Bot API finto riceve solo il messaggio «manda», solo dopo il riavvio; link artigiano
  ed email firmati prima del backup valgono, sessione no).

## Backup: ora del backup dalla pagina (slice 133b, OPS-28, D-115, voce 16 di domande-aperte)

- **Dove:** pagina Impostazioni → Backup, dentro «Stato», campo `backup[ora]` (`type="time"`, `#backup-hour-input`) e
  «Salva» (`POST /settings/backup/ora`, solo titolare, CSRF dalla catena di `f.rotta`, `internal/web/backup.go`,
  `salvaOraBackup`); torna sempre alla pagina con il messaggio (PRG). Il campo c'è anche senza chiavetta configurata
  (non con lo stato illeggibile).
- **`backup.Notturno.SalvaOra`** (`internal/backup/ora.go`): solo «HH:MM» con quattro cifre, 00:00–23:59
  (`ErrOraNonValida`; nessun limite sull'orario del negozio, scelta da confermare della 133b). La stessa ora di prima
  non scrive niente. Altrimenti, in una transazione: `backup.ora` («HH:MM»), `backup.ora_cambiata` (JSON `il`, `dal`,
  `previsto`; solo Go, `importer.ChiaviSoloGo`) e l'audit **`backup.schedule_updated`** (risorsa `backup`, id `ora`;
  `from`, `to`, `first_turn`, `due_now`). Non prende il lucchetto e non fa partire niente; sulla copia isolata salva e
  basta (chiavetta assente e lavoro spento: `EsitoOra.Acceso` false, il messaggio non promette backup).
- **Regola del passaggio** (`CambioOra`), solo per il cambio: **coperto** se la prima ora nuova dopo il cambio
  (`ProssimoGiro`, strettamente dopo: un cambio fatto alle 03:00 in punto per le 03:00 guarda le 03:00 di domani) cade
  al più `LimiteDopoCambio` (25 ore: le 26 dell'allarme meno `TempoPerIlBackup`, un'ora per partire, cifrare e
  verificare) dopo la cattura dell'ultimo backup verificato sulla chiavetta. Coperto: `previsto` = quell'ora, `dal` =
  il suo turno; i turni prima di `dal` valgono chiusi. Non coperto (o nessun backup verificato): `dal` = il turno di
  adesso all'ora nuova, da fare subito (recupero, anche di giorno). Così un cambio non lascia mai più di 26 ore fra due
  backup. Per i turni da `dal` in poi contano solo le esecuzioni iniziate dal cambio in poi (`statoTurno`); i tentativi
  contati solo in memoria li toglie `SalvaOra` (`dimenticaTentativiBackup`, non quelli delle prove). Senza cambi il
  calendario è quello della 124; una riga `backup.ora_cambiata` illeggibile vale «nessun cambio». Il ripristino la toglie
  (`ImpostazioniTolteDalRipristino`: parla dei backup della macchina vecchia, che il registro vuoto non ha più); l'ora
  resta.
- **Allarme:** invariato. Suona oltre le 26 ore dall'ultimo backup verificato anche dopo un cambio (la prima versione
  della 133b lo zittiva fino al primo backup previsto + 2 ore: tolto in revisione).
- **Prove settimanale e mensile:** restano agganciate al turno chiuso (`provaDovuta`, `provaRemotaDovuta` usano
  `statoTurno`), quindi al backup della domenica all'ora nuova.
- **Test:** `internal/backup/ora_linux_test.go` (valori, audit, bordi, ora legale 28-29/03, copia isolata, riga
  rovinata), `internal/web/backup_ora_test.go`, `TestServeCopiaIsolata`.

## Backup: porta 23 e archivi riconosciuti cambiando porta (slice 133c, OPS-16, voce 19 di domande-aperte)

- **Porta proposta 23** (`backup.PortaRemotaPredefinita`, comando `-porta` e pagina): sulla Storage Box è OpenSSH con
  la chiave ED25519 pubblicata da Hetzner; la 22 è ProFTPD con sola RSA (prova vera della 129b). Testi d'aiuto e
  manuale dicono «23» e di confrontare l'impronta ED25519.
- **Stessa cartella dalle due porte** (`db.StessaCartellaRemota`, `internal/db/copie_remote.go`): la cartella vera
  del server (`RealPath`) è `/home/<cartella>` dalla 23 e `/<cartella>` dalla 22. Due cartelle sono la stessa se sono
  uguali, oppure se tutte e due sono percorsi assoluti e puliti e una è l'altra con **un solo** `/home` davanti.
  Nient'altro: `/home/y` con `/x`, `/x/sub` con `/x`, `/homex` con `/x`, `/home/home/x` con `/x` sono diverse.
- **Dove vale:** `db.ArchiviRemotiNellaCartella` (le righe «sftp» che la rotazione remota può togliere) e la prova
  mensile (`ProvaRemota`: l'ultima copia del registro si riconosce, e `scarica` la cerca nella cartella configurata
  con il nome del registro). La rotazione confronta poi il nome e i byte del file sul server con quelli delle righe
  già filtrate; tutte le altre regole della 128 restano (solo nomi esatti e file normali, mai la copia appena fatta,
  un nome registrato nel futuro ferma tutto, riguardare prima di ogni `Remove`). La riga della prova
  (`prove_remote.archivio`) tiene il percorso del registro.
- **Cartelle rifiutate (revisione della 133c):** la regola non sa da quale porta arriva ciascun percorso, quindi
  `ConfigRemota.campoSbagliato` (`cartellaAmbigua`) rifiuta la cartella vera `/home` (la radice della box dalla 23, o
  una cartella `home` dalla 22) e `/home/home` con tutto quello che c'è dentro (una cartella `home` dalla 23); la
  pagina dice «non la radice «/» e non una cartella chiamata «home»». **Ambiguità rimasta, accettata:** una cartella
  `home` creata a mano nel sottoaccount e usata dalla 22 (`/home/backup` dalla 22) si confonderebbe con `/backup`
  dalla 22; nella rotazione conta solo per un file con lo stesso nome e gli stessi byte di un archivio registrato
  nell'altra cartella (un duplicato), la prova mensile resta sicura. Dalla 23 la stessa cartella è `/home/home/backup`
  e si rifiuta.
- **Test:** `db.TestStessaCartellaRemota`, `TestRotazioneRemotaDopoIlCambioDiPorta`,
  `TestProvaRemotaDopoIlCambioDiPorta`, `TestConfigRemota` (cartelle ambigue rifiutate, simili accettate),
  `TestPaginaCopiaRemotaErrori` («cartella home», «cartella home/home»), `TestOpzioniBackupRemoto` (aiuto di `-porta`).

## Busta senza foto e lavori dopo il ripristino (slice 133, D-117, D-119)

- **D-117, la domanda della busta senza foto** (solo Go; lo standalone salva senza chiedere): `POST /nuova`
  (`internal/web/nuova.go`, `generaBusta`) passa a `buste.Crea` `Accettazione.FotoDaConfermare` quando il browser non
  dice di avere foto (`intake_photos` assente, 0 o non un intero positivo: anche ogni modulo senza JavaScript) e non
  c'è `senza_foto=1`. Crea fa tutti i suoi controlli e, **per ultima**, dopo forma e gemelle dell'etichetta, dà
  `buste.ErrSenzaFoto` e annulla la transazione (nessuna busta, nessun numero consumato, nessun `repair.created`; la
  cattura del dettato torna alla pagina). L'avviso del QR mancante e gli errori dei campi vengono prima. La pagina torna
  con tutto quello che era scritto (stesso `invio`, stessa `intake_key`: le foto scelte dopo vanno alla busta), senza
  ripetere l'avviso del QR già risposto, e il riquadro `#intake-no-photos` (in cima al riquadro sullo schermo, classe
  `con-domanda-foto`; con JavaScript scorrimento e fuoco) «Questa riparazione non ha foto. Vuoi salvarla lo stesso?» **dopo** il modulo, con
  «Aggiungi foto» (`#intake-no-photos-add`, `aggiungi_foto=1`) e «Salva senza foto» (`#intake-no-photos-save`,
  `senza_foto=1`), legati al modulo con l'attributo `form`: «Genera busta» resta il primo pulsante (Invio) e il solo
  dentro `#new-repair-form`. «Salva senza foto» rimanda lo stesso invio: un doppio tocco è una busta sola (esiti.go).
  Dopo la risposta il modulo la ricorda (campo nascosto `senza_foto`) se un altro avviso o un errore lo ridisegnano;
  anche il rifiuto del dettato la tiene, un'estrazione riuscita no (come gli altri avvisi). «Aggiungi foto»: c'è
  solo con JavaScript (nasce `hidden`, `app.js` lo mostra a ogni `gs:pagina`): toglie la domanda e porta alle foto,
  senza richieste. **Senza JavaScript** (voce 17(c), Stefano 27/11/2026, slice 133b) la domanda ha solo «Salva senza
  foto» e la riga `#intake-no-photos-later` «Le foto si aggiungono dalla scheda dopo il salvataggio.»
  (un `<div>` `data-solo-senza-js`, che `app.js` nasconde; non un `<p>`: lo scenario `domanda-foto` legge l'unico `<p>`
  della domanda): le foto prima del salvataggio vogliono JavaScript dalla 040b. `.pulsante-contorno` mette `display:
  inline-flex`, che vince su `[hidden]`: per questo `#intake-no-photos-add[hidden] { display: none; }` (revisione 133b).
  `aggiungi_foto=1`, se arriva lo stesso, ridisegna ancora il modulo senza salvare (innocuo). Il
  salvataggio che app.js manda con fetch (foto ancora in memoria) riceve la stessa pagina e la mostra; app.js non
  rimanda mai un POST da solo. Solo la creazione: la modifica della scheda non chiede niente.
- **Banco (D-117):** `banco.mjs` e `manuale.mjs` aggiungono `senza_foto=1` a ogni `POST /nuova` che non ha già
  `senza_foto` o `aggiungi_foto` (`senzaFotoGiaDetto`), così le ricette che creano buste senza foto restano uguali sulle
  due app e le schermate del manuale non cambiano. Lo scenario browser `domanda-foto` (solo Go, per ultimo fra gli
  `IN_FONDO`) non lo fa (`ctx.domandaVera`): prova la domanda con una foto in memoria nella coda, il doppio tocco su
  «Salva senza foto» e «Aggiungi foto» senza richieste. Gli scenari HTTP con `POST /nuova` (`busta-etichetta`) finiscono
  prima della domanda (errori e avvisi dell'etichetta).
- **D-119, i lavori del giorno alla conferma del ripristino:** `backup.ConfermaRipristino`, nella sua transazione, dopo
  aver tolto lo stato isolato chiama `jobs.SegnaDovutiComeFatti` (`internal/jobs/ripristino.go`) con l'ora della
  conferma: per ogni lavoro (ordine di `jobs.Nomi`) per cui il giro direbbe «dovuto» **senza le domande sui canali**
  (spenti nella copia isolata) — giorno d'apertura (D-17), lavoro attivo, ora del negozio raggiunta (`nellOra`, la stessa
  funzione del giro, con l'ora legale), nessuna esecuzione automatica riuscita oggi e meno di `TentativiAlGiorno`
  (`tentativiRimasti`, la stessa) — una riga `esecuzioni_lavori` automatica `ok`, 0 avvisi, 0 messaggi, dettaglio
  `jobs.DettaglioDopoRipristino`; niente `jobs.ran` (il lavoro non è partito). `EsitoConferma.LavoriSegnati` e
  `jobs_marked_done` in `backup.restore_confirmed`; console e pagina dicono quali (`jobs.FraseSegnati`) e di usare
  «Esegui adesso» dopo il riavvio se la macchina vecchia non li aveva fatti (voce 17 di `docs/domande-aperte.md`). Un lavoro non ancora dovuto parte alla sua ora dopo il riavvio.
  Un errore annulla tutta la conferma.
- **Per i test:** `opzioniServe.orologioLavori` (l'orologio del pianificatore di serve; nil: quello vero) e
  `serveIsolatoCon` nei test di `cmd/gestrip`.
- **Nessuna migrazione nuova.** Nessuna dipendenza nuova.
- **Test:** `internal/web/senzafoto_test.go`, `internal/jobs/ripristino_test.go`, `internal/backup/conferma_test.go`
  (conteggio, rifiuti e conferma a metà senza righe dei lavori), `TestConfermaRipristinoFinoAlServeNormale` (dopo il
  riavvio il pianificatore di serve non rifà briefing e ritardi segnati e fa i solleciti alla loro ora).

## Cestino: spostamento e filtro (slice 136, RIP-S-49, RIP-S-50, RIP-H-51 parte «cestino», D-110)

- **Dove:** `internal/buste/cestino.go` (`SpostaNelCestino`, `GiorniCestino`), `internal/web/cestino.go` (POST
  `/repairs/{id}/cestino`), la sezione `cestinoBusta` in fondo a `scheda.html`. Chi decide: **lo standalone**
  (`Trash.discard/4`, `Trash.Config.retention_days/0`, `Training.forget_repair/2`, l'evento `trash` di `RepairLive`).
- **Spostamento:** titolare e dipendente; la sola scrittura `UPDATE buste SET cancellata_il … WHERE id = ? AND
  cancellata_il IS NULL` decide (già nel cestino = «non trovata»). Nella stessa transazione: il dettato raccolto della busta
  cancellato e `repair.trashed` senza dati; un errore (anche l'audit, o un attore vuoto) non sposta niente. Le iscrizioni
  Telegram le spegne il trigger della 0014. La campanella si legge a ogni pagina con il filtro, quindi non serve avvisarla.
  Riuscita: la home con «Busta spostata nel cestino.»; busta che non c'è o già nel cestino: la home con «Busta non spostata
  nel cestino.»; guasto: la scheda con lo stesso messaggio. La conferma: «Spostare la busta N nel cestino? Resta
  recuperabile per X giorni.» con il numero visibile (D-64) e `trash.retention_days` (assente o fuori da 1–365: 30; la
  pagina che la cambia è della 138, sotto).
- **Dettati (domanda L del piano T4.11, nota 11):** lo spostamento cancella il dettato subito, anche dopo un import senza
  backup (è un'azione di una persona, come l'esclusione di un cliente); il giro giornaliero `ScadenzaDettati` cancella anche
  i dettati delle buste già nel cestino (le importate), **sotto gli stessi blocchi** della D-110: dopo un import niente
  finché non c'è un backup verificato sulla chiavetta, e niente con l'orologio andato avanti. Una sola riga
  `assist.training_expired` con il numero di tutti. Il dettato non torna con il ripristino.
- **Regola del filtro (incongruenza 1 del piano):** ogni query sulle buste (e, dalla slice 148, sulle vendite: nota 4 del
  piano T4.12) scrive a mano `cancellata_il IS NULL`. Il test
  statico `TestFiltroDelCestinoInOgniQuery` (`internal/db/filtro_cestino_test.go`) legge il sorgente di `internal/` e
  `cmd/` (non i test) e fallisce se un pezzo SQL ha più riferimenti a `buste` (FROM, JOIN, UPDATE, DELETE FROM) che
  filtri. Risolve le variabili locali (l'assegnazione con meno filtri), i parametri (la chiamata con meno filtri), le
  costanti del pacchetto e le funzioni del pacchetto che costruiscono il WHERE (come `Buste.dove`). Una query senza filtro
  voluta va in `eccezioniFiltroCestino` con il numero esatto di pezzi della funzione e il **motivo** (i ripetuti:
  busta già letta nella stessa transazione, frammento, genitore da non cancellare per il ripristino, import, numerazione);
  un'eccezione che non serve più fa fallire il test. **Una query nuova sulle buste o ha il filtro o ha la sua riga lì.**
  Le funzioni che ricevono il WHERE da chi chiama (`funzioniConWhere`: `leggiBustaEmail`, `paginaDove`,
  `bustaStoricaDove`, `righeDellEtichettaCon`, `bustaPerNumeroScelta`) hanno la query fra le eccezioni, quindi il test
  controlla **ogni loro chiamata**: un argomento senza il filtro (o `true` per la scelta del cestino) va nell'elenco con la
  chiave «file:Chiamante→funzione» e il motivo. Una funzione nuova di questo tipo va aggiunta a `funzioniConWhere`.
- **Pagina e ripristino (slice 137, RIP-S-51, RIP-S-52):** `internal/buste/cestino_pagina.go` (`Cestino`,
  `RipristinaDalCestino`, `FamigliaCestino.SoloTitolare`), `internal/web/cestino_pagina.go` e `pagine/cestino.html`.
  Chi decide: **lo standalone** (`Trash.list/1`, `Trash.restore/4`, `Trash.owner_only?/1`, `TrashLive`). La pagina
  `GET /cestino` è di titolare e dipendente; la voce del menu compare da sola con la rotta. **Giorni rimasti:**
  `max(finestra − max(oggi − giorno del cestinamento, 0), 0)` con le date del negozio (`clock.DataDi`, Roma), mai
  periodi di 24 ore: mai negativi né oltre la finestra, l'ora legale non conta; la finestra si legge **una volta** per
  pagina (`GiorniCestino`, come la 136). **Ripristino:** `POST /cestino/<famiglia>/{id}/ripristina`, la sola scrittura
  `… SET cancellata_il = NULL, aggiornato_il = adesso WHERE id = ? AND cancellata_il IS NOT NULL` decide, con
  `<famiglia>.restored` nella stessa transazione; niente da ripristinare (id malformato, che non c'è, fuori dal cestino) e
  i guasti tornano a `/cestino` con «Busta non ripristinata.» o «Vendita non ripristinata.» nel riquadro rosso degli errori
  (**D-136**, dalla 158; prima D-126 nel flash di «Ripristinato.»; lo standalone ignora l'evento), i guasti anche con una
  riga fissa nel registro. Lo stato si scrive con `etichettaStato`
  come nella scheda (**D-125**). Nessun limite di tempo. **Mai il token del link del cliente** nella pagina: la lettura non lo prende.
  **Famiglie (domanda K):** il cestino è l'elenco `famiglieCestino` (nome dello standalone, lettura, scrittura del
  ripristino, ruolo); la faccia web fa una rotta di ripristino per famiglia con il permesso di `SoloTitolare` (che decide
  anche il pulsante) e prende il cartellino da `tipiCestino`. **Le vendite (T4.12, VEN-18)** aggiungono la famiglia
  `"sale"` (solo titolare) lì, «Vendita» in `tipiCestino` e la riga `POST /cestino/sale/{id}/ripristina` in
  `tabellaPermessi`; ordine, giorni e pagina non cambiano. Le due query del cestino sono eccezioni del test statico
  (leggono e scrivono proprio le righe con `cancellata_il IS NOT NULL`).
- **Durata del cestino (slice 138, RIP-S-54, ADM-14):** `internal/buste/cestino_durata.go` (`SalvaGiorniCestino`),
  `internal/web/cestino_durata.go` e `pagine/cestino_durata.html`. Chi decide: **lo standalone** (`Trash.Config.put/2`,
  `TrashConfigLive`). `GET` e `POST /settings/cestino`, `rottaConGuscio`, `soloTitolare`; scheda «Cestino» (compare da sola
  con la rotta). **Una sola lettura:** `GiorniCestino` (la 136) per la pagina delle impostazioni, la conferma della scheda e
  `/cestino`, a ogni richiesta: il valore nuovo vale dalla pagina dopo. **Salvataggio:** campo `trash[retention_days]`
  (l'ultimo valore); non mandato = il valore di adesso; vuoto o di soli spazi «Campo obbligatorio.»; non un intero
  (`\A[+-]?[0-9]+\z`, quindi niente spazi ai bordi) o una lista «Valore non valido.»; fuori da 1–365, anche oltre i 64
  bit, «deve essere fra 1 e 365 giorni». Un rifiuto ridisegna (200) con il valore mandato e l'errore sotto il campo, niente
  scritto. Accettato: la chiave **solo se cambia** (scritta come intero: «+007» → «7») e **sempre** `trash.configured`
  (risorsa `trash`, id `config`, `{"changed": ["retention_days"]}` o `{"changed": []}`), nella stessa transazione; poi la
  pagina con «Impostazioni salvate.». Un valore salvato rovinato si legge 30 e salvare 30 sopra non lo riscrive (come lo
  standalone). Un modulo senza la mappa `trash[…]` (o con `trash`/`trash[]`) torna alla pagina senza scrivere né dire niente
  (il catch-all dello standalone); un guasto «Impostazioni non salvate: riprova.» (solo Go, il testo dei promemoria), nel
  registro solo il tipo. **Banco:** browser `cestino-durata` (con qualunque dato: vista, 45, 45 di nuovo, `/cestino` con 45,
  366 e 0 rifiutati, tre righe d'audit) che **rimette 30** alla fine; HTTP `cestino-durata-dipendente` (302 a /).
- **Eliminazione definitiva, il motore (slice 139, RIP-S-53 parte «motore», OPS-17 parte «chi la usa», D-11,
  D-121):** `internal/buste/cestino_elimina.go` (`EliminaDefinitivamente`, `ConPulizia`, `MessaggioEliminazione`,
  `figlieBusta`), `db.ProvaBackupDopo` e `ProvaBackup.AncoraValida` in `internal/db/registro_backup.go`,
  `media.Pulizia.ConLucchettiESvuota`. Chi decide: **lo standalone** (`Trash.purge/4`, `purge_transaction/6`,
  `purge_dependents(:repair)`, `purge_orphan_parent/2`, i messaggi dell'evento `purge` di `TrashLive`). La pagina è
  della 140. Regole:
  - **ordine:** fuori da transazioni e lucchetti conferma, famiglia, busta nel cestino, finestra scaduta (giorni di
    calendario del negozio: oggi − giorno del cestinamento ≥ `GiorniCestino`), poi `db.ProvaBackupDopo(soglia)`
    (le regole di `BackupVerificatoDopo`, con la riga usata: rilegge tutto l'archivio). **La soglia (D-128)** è
    `max(cancellata_il, importato_il)`: dopo un import il backup va catturato anche dopo l'import (D-55), con l'ora letta
    da `db.IstanteImport`, la stessa del blocco dopo l'import; segno illeggibile o nel futuro → non cancella; si ricalcola
    anche dentro la transazione. Poi i lucchetti dei media
    (cancellazioni, poi archivio: lo stesso ordine del giro e del backup, difetto 6a chiuso) e una transazione immediata
    che **ricontrolla** la busta con la stessa data del cestino, la finestra riletta e la prova
    (`AncoraValida`: la stessa riga ancora l'ultima verifica sulla chiavetta e ancora dopo il cestinamento, l'archivio
    ancora lo stesso file, inode, byte e ora di modifica, senza rileggerlo). Dopo il commit, con i lucchetti ancora
    presi, la coda dei media si svuota; un suo errore non disfa l'eliminazione (`Eliminazione.Svuotamento`);
  - **ogni dubbio è un no, con il suo errore:** `ErrFinestraNonScaduta`, `ErrSenzaBackupVerificato` (nessuna verifica
    riuscita sulla chiavetta, anche sulla copia isolata dopo un ripristino), `ErrBackupPrecedente` (l'ultima catturata
    prima del cestinamento o nello stesso istante), `ErrBackupNonVerificabile` (archivio sparito o cambiato, registro
    illeggibile, orologio che non torna, la prova non più valida dentro la transazione; la causa è unita, per esempio
    `db.ErrProvaCambiata`), `ErrCambiataNelFrattempo`, `ErrNienteDaEliminare`, `ErrConfermaEliminazione`,
    `ErrSenzaCodaMedia`. `MessaggioEliminazione` dà i quattro testi dello standalone (gli altri niente, come lo
    standalone che li ignora);
  - **tabelle figlie (D-121):** `figlieBusta` è l'elenco di **tutte** le colonne con una chiave esterna verso `buste`,
    con cosa se ne fa: si cancellano tutte (anche invii delle foto, giri, Telegram, versioni dello stato, dettati, e i
    messaggi in uscita invece del `SET NULL` dello schema), tranne `righe_emergenza`, che si **staccano** (`busta_id`
    a NULL, i dati fiscali restano). **Una tabella nuova con una chiave esterna verso le buste (o una colonna con
    «bust», «repair», «ripar» o «scheda» nel nome, o una colonna `…_id`/`id_…` senza chiave esterna) va aggiunta a `figlieBusta`** (o, se non è un riferimento o resta apposta, a
    `escluseDaFiglie` del test con il perché): `TestFiglieBustaCopronoLoSchema` legge lo schema delle migrazioni e
    fallisce, e `TestEliminaDefinitivamente` fallisce se la tabella nuova non è seminata nella prova. Restano apposta
    `eventi_audit` (l'audit dura, D-14) e `corrispondenze_import_flask` (solo id; gli id delle buste non si riusano);
  - **il cliente** se ne va se non ha altre buste, **anche nel cestino** (`purge_orphan_parent/2`); con lui la sua
    opposizione alla raccolta dei dettati (`dettati_esclusioni`, chiave esterna in cascata), come lo standalone;
  - **media:** le chiavi delle foto, della firma attuale e degli eventi di firma vanno in coda con `media.Accoda` nella
    stessa transazione; i file se ne vanno allo svuotamento solo se nessun'altra riga li usa, e dopo un import solo con
    il backup verificato dopo l'import (D-55);
  - **audit** `repair.purged` con `deleted_at`, `retention_days`, `backup_sha256`, `backup_captured_at`,
    `media_objects_queued` (le chiavi dello standalone), nella stessa transazione: un guasto qualsiasi non cancella niente
    e non scrive niente.
- **Eliminazione definitiva, la pagina (slice 140, RIP-S-53 «pagina», D-129; OPS-17 resta parziale fino alla 142):** `internal/web/cestino_pagina.go`
  (`eliminaDalCestino`, `azioneEliminazione`), `buste.EliminaDalCestino` e `buste.ConAttesaEliminazione` in
  `internal/buste/cestino_elimina.go`, `media.Pulizia.ConLucchettiESvuotaEntro`. Regole:
  - **pulsante:** «Elimina definitivamente» (classe `pulsante-cestino`, id `purge-repair-<id>`) solo per il titolare e solo
    a finestra scaduta (lo zero dei giorni rimasti che disegna «Finestra scaduta», come `days_left == 0 and
    Accounts.owner?`), con la conferma dello standalone «Eliminare definitivamente questo elemento? Un backup verificato
    è obbligatorio e l'operazione non può essere annullata.»;
  - **rotta:** `POST /cestino/<famiglia>/{id}/elimina`, `soloTitolare` per **ogni** famiglia (il dipendente e il titolare
    retrocesso vanno a / con «Operazione riservata al titolare.»), CSRF, `confirm=1`; il motore ricontrolla tutto, quindi
    un modulo falso del titolare prima della scadenza è «La finestra non è ancora scaduta.»;
  - **esiti:** «Eliminato definitivamente.» (flash info); i rifiuti con `MessaggioEliminazione` nel blocco degli errori: i
    quattro dello standalone più i due della D-129; senza messaggio (conferma mancante, id malformato, busta non più nel
    cestino o cambiata) solo la pagina, come lo standalone; un guasto anche la riga fissa «elemento non eliminato dal
    cestino» nel registro; uno svuotamento della coda non riuscito resta una riuscita, con un avviso nel registro;
  - **D-129:** (a) `EliminaDalCestino` rifà **una volta** l'eliminazione da capo se la prova è cambiata
    (`db.ErrProvaCambiata`), poi l'errore del secondo tentativo; (b) l'attesa del lucchetto delle cancellazioni dei media
    (un backup che legge l'archivio, anche da un altro processo) è al massimo `AttesaEliminazione` (30 s) **in tutto**:
    il secondo tentativo di (a) ha solo il tempo che il primo non ha aspettato (con niente rimasto, subito
    `ErrBackupInCorso`: `ConLucchettiESvuotaEntro` con zero vorrebbe dire «senza limite»); conta solo l'attesa del
    lucchetto, non la lettura dell'archivio per la prova; poi `ErrBackupInCorso` → «È in corso un backup: riprova fra qualche minuto.» (la prova di ripristino non prende quel
    lucchetto e non la si aspetta: legge solo l'archivio sulla chiavetta e lo estrae in una cartella temporanea); (c) una chiave dei media malformata che `media.Accoda` rifiuta → `ErrFileNonValido` →
    «Questa busta ha un file con un nome non valido e non si può eliminare. Avvisa chi ti segue il programma.». In tutti
    i casi la busta resta nel cestino;
  - **serve** dà alle buste la pulizia dei media dello stesso archivio (`ConPulizia`, dubbio 7 della 139): i lucchetti
    sono dell'archivio, condivisi con il giro della pulizia;
  - **banco:** nello scenario `cestino` la busta è appena buttata, quindi si confrontano il pulsante assente e il modulo
    falso rifiutato («La finestra non è ancora scaduta.»); la riuscita e gli altri rifiuti li provano i test Go.
- **Conservazione delle foto, l'impostazione (slice 141, RIP-S-56, ADM-15):** `internal/buste/conservazione_foto.go`
  (`LeggiConservazioneFoto`, `SalvaConservazioneFoto`), `internal/web/conservazione_foto.go` e
  `pagine/conservazione_foto.html`. Chi decide: **lo standalone** (`PhotoRetention.Config`, `PhotoRetentionLive`). `GET` e
  `POST /settings/retention-foto`, `soloTitolare`, scheda «Foto», titolo «Ritenzione foto». **Lettura** (la sola, anche per
  i giri della 142 e della 143: `LeggiConservazioneFoto(ctx, q)` va bene sul database di lettura e dentro una
  transazione): chiavi `photo_retention.compress_after_months` e `photo_retention.delete_after_months`; ognuna assente,
  non un intero o fuori da 1–120 vale la sua base (12, 24); se la cancellazione non è maggiore della compressione valgono
  **tutte e due** le basi. **Salvataggio:** nella stessa transazione legge le soglie, campi `photo_retention[…]` (l'ultimo
  valore; non mandato = il valore di adesso); errori sotto il campo: «Campo obbligatorio.», «Valore non valido.»,
  «Almeno 1.», «Al massimo 120.» e, sotto la cancellazione e **prima** del suo errore di numero, «deve essere maggiore
  della soglia di compressione» (il confronto usa il valore di adesso per un campo non mandato o con un cast fallito,
  non c'è con un campo vuoto). Accettato: **sempre** le due chiavi (come interi) e **sempre** `photo_retention.configured`
  (risorsa `photo_retention`, id `config`, dati `changed`, `previous`, `accepted`), poi la pagina con «Politica salvata.».
  Un modulo senza la mappa `photo_retention[…]` (o con `photo_retention`/`photo_retention[]`) torna alla pagina con
  «Richiesta non valida.» (flash d'errore), niente scritto; un guasto «Impostazioni non salvate: riprova.» (come D-127),
  nel registro solo il tipo. **Banco:** browser `conservazione-foto` (che **rimette 12 e 24** alla fine) e HTTP
  `conservazione-foto-dipendente` (302 a /).
- **Limiti noti del test statico:** non vede le query costruite con `fmt.Sprintf` (o altri modi che non sono stringhe e
  `+`), prende per buono un filtro scritto dentro un commento SQL, e non guarda le query solo sulle tabelle figlie
  (`foto_buste`, `dettati_addestramento`, `messaggi_in_uscita`…): quelle ricevono l'id della busta da una lettura già
  filtrata.

## Vendite: il registro (slice 148, VEN-01, VEN-02)

- **Dove:** il pacchetto del dominio `internal/vendite` (scelta tecnica 5 del piano T4.12: `Vendite`, `Registro`,
  `CodiceDocumento`, `PrezzoDaMostrare`, `EtichettaStato`), `internal/web/vendite.go` e `pagine/vendite.html`. Chi decide:
  **lo standalone** (`SalesLive` :index, `OnlineSales.SaleIndex`, `document_code/1`, `price_display/2`). `internal/buste`
  non importa `internal/vendite` e viceversa: il cestino delle vendite (158) resta in `internal/buste`.
- **Rotte:** `GET /sales` (`rottaConGuscio`, `personale`: la voce «Vendite» del menu compare da sola) e `GET /sales/filtra`
  (`personale`), il modulo dei filtri al posto dell'evento `filter`: un 302 a `SaleIndex.address/1` (i soli filtri letti e
  non vuoti, nell'ordine cerca, stato, canale, data_da, data_a, senza la pagina). I campi si chiamano `filters[…]` e gli
  id sono quelli dello standalone (`register-…`, `sale-<id>`, `filters_…`). `Dipendenze.Vendite` nil: il registro è il 500.
- **Link:** la riga è sempre un link alla sua scheda `/sales/{id}` (dalla 149) con i filtri e la pagina (`selection/1`);
  «Nuova bozza» porta a `/sales/nuova` con i filtri (dalla 150, senza più `haRotta`).
- **Lettura dell'indirizzo:** `filtriVendite` (normalize/1): cerca, stato e canale senza spazi ai bordi (un valore che
  non è un testo vale vuoto), date con `buste.DataISO` dopo il trim, pagina con `idPositivo`. Ricerca con l'escape di
  `\`, `%` e `_`; stato e canale sono uguaglianze (uno sconosciuto non trova niente); il codice `V-AAAA-NNNN` si compone
  con `printf` solo per le vendite con il numero.
- **Banco:** HTTP `vendite-registro` e `vendite-registro-dipendente` (ricevuta 148).

## Vendite: la scheda (slice 149, VEN-03)

- **Dove:** `Vendite.Dettaglio` e il tipo `Scheda` in `internal/vendite/scheda.go` (`OnlineSales.get_sale/1` con le
  revisioni e le loro revoche), `internal/web/vendita_scheda.go` e la stessa pagina `pagine/vendite.html`. Chi decide:
  **lo standalone** (`SalesLive` :show e il riquadro della vendita di `render/1`).
- **Il metodo si chiama `Dettaglio`, non `Scheda`:** `TestLetturaSenzaAuditSoloDaiChiamantiNoti` (`internal/web`) conta
  ogni chiamata `.Scheda(ctx, id)` come la lettura senza audit della busta.
- **Rotta:** `GET /sales/{id}` (`rottaConGuscio`, `personale`). Come lo standalone è **una pagina sola**: in cima
  «← Indietro» (`#sale-back`) al registro con i filtri e la pagina mostrata, poi il registro con i filtri dell'indirizzo,
  poi la vendita in sola lettura (`#sale-detail`, `#sale-detail-…`, `#sale-revisions` con `revision-<id>`). Una riga
  facoltativa si disegna quando il campo **non è NULL** (anche vuoto), come il `:if` dello standalone; la riga
  dell'indirizzo con la via o la città (`Scheda.RigaIndirizzo`, `buyer_address/1`).
- **Non trovata:** un id che non è un intero positivo (`idPositivo`, come `Id.positive/1`), una vendita che non c'è o nel
  cestino: 302 al registro con «Vendita non trovata.» nel riquadro degli errori, **con i filtri dell'indirizzo** (lo
  standalone torna a `/sales` senza filtri: D-141). Un guasto del database è il 500. Nessuna riga d'audit.
- **Arrivano dopo, sulla stessa pagina:** foto (151, fatte), modulo della correzione (153; la bozza è della 150), emissione (152),
  chiusura e riapertura (154), revoca (155), PDF (157), cestino (158). Il modulo dei filtri dalla scheda porta al
  registro senza la vendita aperta (nello standalone la vendita resta sotto; D-140).
- **Banco:** HTTP `vendite-scheda` e `vendite-scheda-dipendente` (ricevuta 149), con la loro prova di coerenza delle
  attese `TestScenariSchedaVenditaAtteseCoerenti`.

## Vendite: la bozza (slice 150, VEN-04…VEN-07)

- **Dove:** `internal/vendite/bozza.go` (`CreaBozza`, `ModificaBozza`, `EliminaBozza`, `ValoriNuovaBozza`, `ValoriBozza`,
  `IngressoEuro`, `Centesimi`, i messaggi `Msg…`) e `internal/web/vendita_bozza.go`, sulla stessa pagina `pagine/vendite.html`.
  Chi decide: **lo standalone** (`Sale.draft_changeset/2`, `create_draft/2`, `update_draft/3`, `delete_draft/2`, gli eventi
  `new`, `save` e `delete` di `SalesLive`). `Vendite` ha ora l'orologio e il registro delle azioni (`vendite.Nuove(d, o)`).
- **Il changeset di Ecto 3.14.2 com'è** (come il profilo del negozio, 087): un campo che non arriva non cambia; vuoto o di
  soli spazi Unicode è NULL; è un cambio solo se diverso dal salvato; i soli cambi di testo si ripuliscono e, ripuliti
  uguali al salvato, non sono più cambi; obbligatori sul valore che resterebbe; lunghezze in grafemi e numeri solo sui cambi;
  data come `cast_date/1` (`Date.from_iso8601/1`, poi l'istante di `NaiveDateTime.from_iso8601/1` tenendo il giorno, o
  la mappa `sale[sale_on][year|month|day]`: diverso dalle date delle buste); interi come `cast_integer/1` (meno di 32 byte,
  `Integer.parse/1` letto per intero); il modulo di `/sales` porta `da_registro=1` e ridisegnato non ha la barra; senza cambi niente UPDATE, ma la riga d'audit sì. Il prezzo in euro
  (`price_euros`) passa da `Money.cents/1` (`vendite.Centesimi`, la stessa regola di `buste.Centesimi`, fissata da
  `TestCentesimiDelleVenditeComeLeBuste`): un prezzo nuovo o svuotato toglie il testo importato, uno non toccato lo lascia.
- **Messaggi:** il catalogo `it` dello standalone; l'anno oltre il 9987 ha «Data fuori dall'intervallo consentito (al
  massimo il 31/12/9987).» (**D-142**: lo standalone mostra il testo inglese «is outside the supported range», fuori dal
  catalogo). L'etichetta della città è «Città» (**D-97** estesa). Dopo il salvataggio la scheda `/sales/<id>` (**D-143**).
  Gli errori si mostrano solo sotto i campi arrivati (`used_input?/1`).
- **Rotte:** `GET /sales/nuova` e `POST /sales/nuova` (creazione), `POST /sales/{id}/modifica` (personale, `rottaConGuscio`:
  ridisegnano dopo un rifiuto), `POST /sales/{id}/elimina` (`azioneDelTitolare` con «Operazione riservata al titolare.»).
  L'azione dei moduli porta i filtri del registro nell'indirizzo; riuscito, 302 alla scheda con «Vendita salvata.»;
  l'eliminazione torna al registro senza messaggio. `GET /sales` ha sotto il registro lo stesso modulo vuoto.
- **Una vendita non più in bozza:** la scheda non ha il modulo; il save del dipendente ha «Operazione riservata al
  titolare.», quello del titolare torna alla scheda senza messaggio finché la 153 non porta la correzione.
- **Banco:** HTTP `vendite-nuova` e `vendite-nuova-dipendente` (sola lettura, `TestScenariBozzaVenditaAtteseCoerenti`),
  browser `vendite-bozza` (crea, rifiuta, modifica ed elimina le sue bozze; nessuna resta).

## Vendite: le foto (slice 151, VEN-08…VEN-10)

- **Dove:** `internal/vendite/foto.go` (`FotoAllegata`, `RimuoviFoto`, `FotoVisibili`, `LeggiFotoPersonale`, `ConFoto`;
  `Scheda.Foto` in `Dettaglio`) e `internal/web/vendita_foto.go`, sulla stessa pagina `pagine/vendite.html`. Chi decide:
  **lo standalone** (`SalePhotos.attach/3`, `remove/3`, `visible/2` con `:staff`, `read_staff/4`; gli eventi `save-photo` e
  `remove-photo` e la griglia `#staff-photos` di `SalesLive`; `SalePhotoController.show/2`). Il pacchetto delle vendite non
  importa `internal/buste`: ha il suo `Normalizzatore` (in serve `imaging.Lavoratore`, lo stesso processo delle buste) e lo
  stesso archivio `media.Archivio` (`mediaServe.vendite` in `cmd/gestrip`).
- **Una regola sola per le foto che si vedono** (`fotoPerStato`): di una bozza `foto_vendite`; di una vendita emessa o
  chiusa le foto della **revisione corrente** (la più alta con il sigillo), **mai** quelle della bozza, che l'emissione
  copia e lascia nella tabella; senza revisione sigillata nessuna. La usano la griglia della scheda e la rotta dei byte,
  sempre con lo stato e le foto letti nella stessa transazione di sola lettura.
- **Caricamento** (`POST /sales/{id}/foto`, `rottaConFile`, personale): un campo `photo`, una voce (`max_entries: 1`),
  letto come le foto della busta (`riceviUna`: misura, poi formato per estensione o tipo dichiarato; con più voci niente
  si salva, `too_many_files`); la foto si
  normalizza in JPEG (come le buste e lo standalone dalla sua 191) fuori dal lucchetto, poi con il lucchetto
  dell'archivio e in una transazione: bozza fuori dal cestino, prima posizione libera fra 1 e 6, file per SHA-256, riga
  «photo.jpg» e `sale.photo_added` con la posizione. Gli errori di LiveView sotto il campo, una volta, nella sessione
  (`ErroriFoto` con `ErroriFotoVendita`; `ErroriFoto` è uno solo per buste e vendite, quindi ogni caricamento azzera l'id
  dell'altra famiglia): con le frasi della busta senza prefisso (**D-144**: «Foto oltre il limite di 25 MiB.»,
  «Formato non supportato.», «Una foto per volta.»; lo standalone stampa «Caricamento non valido: » con la parola inglese
  di LiveView). Riuscito «Foto salvata.»; altrimenti «Foto rifiutata: massimo sei immagini valide, solo su bozza salvata.»
  (sul registro se la vendita non c'è o è nel cestino), o «Foto non elaborata adesso: riprova tra poco.» se il processo
  delle foto non ce l'ha fatta adesso (**D-48** estesa alle vendite). Con un errore del caricamento (formato, misura, più
  file) niente si salva e **nessun messaggio in alto**, solo gli errori sotto il campo: lo standalone non manda il modulo
  (misurato sul banco s151a2).
- **Rimozione** (`POST /sales/{id}/foto/{posizione}/rimuovi`, personale, conferma «Rimuovere la foto dalla bozza?»): la
  posizione scritta come `to_string/1` («01» non è la 1); via la riga con `sale.photo_removed`, **il file resta** alla
  raccolta degli orfani (144: `media.Riferimenti` conta `foto_vendite` e `foto_revisioni_vendite`, quindi un file usato
  anche da una revisione non è mai orfano). Riuscita senza messaggio; altrimenti «Rimozione non consentita.».
- **Lettura** (`GET /sales/{id}/photos/{posizione}`, `f.rotta`, personale, niente guscio): `no-store` e `no-referrer`
  sempre; id illeggibile 404 senza riga; ogni altra richiesta una riga `sale.staff_photo_viewed` «ok» o «denied» (dati
  `{}`, solo l'attore), scritta **prima** di mandare i byte; se non si scrive la pagina d'errore 500 senza byte (**D-100**
  estesa, come le foto delle buste). Il tipo è quello dei byte (`media.TipoImmagine`), senza miniature né `x-photo-variant`.
- **Banco:** HTTP `vendite-foto` e `vendite-foto-dipendente` (sola lettura sulla foto della vendita sintetica,
  `TestScenariFotoVenditaAtteseCoerenti`), browser `vendite-foto-bozza` (crea la sua bozza, carica, rifiuta, rimuove e la
  toglie; confronta numero, posizioni, tipo e dimensioni delle foto, mai i byte).

## Vendite: l'emissione (slice 152, VEN-11…VEN-13)

- **Dove:** `internal/vendite/emissione.go` (`Emetti`, `Emissione`, `AggiungiMesi`, `ImprontaToken`, `controllaCatena`, gli
  errori `ErrSenzaProfilo`, `ErrCatenaNonValida`, `ErrRevisioneNonValida`) e `internal/web/vendita_emissione.go`, sulla stessa
  pagina `pagine/vendite.html`. Chi decide: **lo standalone** (`OnlineSales.issue_sale/3`, `next_document_number/2`,
  `revision_attrs/8`, `copy_draft_photos/4`, `add_months/2`, `generate_token/0`, `hash_token/1`; l'evento `issue`, `finish/2` e
  `#issued-public-link` di `SalesLive`).
- **Una transazione** (BEGIN IMMEDIATE, una connessione di scrittura): vendita fuori dal cestino e in bozza, profilo del
  negozio, numero (`INSERT … ON CONFLICT (anno) DO UPDATE … RETURNING` per l'anno della **data di vendita**), la vendita
  «issued» (UPDATE condizionato a bozza e fuori dal cestino), la revisione 1, il controllo della catena, le foto copiate, il
  sigillo, `sale.issued` con `{"document","revision"}`. Qualunque errore annulla tutto: **il numero non si consuma**.
  Articolo, acquirente, nome del negozio e condizioni di garanzia vuoti o di soli spazi (dati importati) sono
  `ErrRevisioneNonValida`, come `validate_required` dello standalone.
- **Catena delle revisioni (D-146, scelta tecnica 2 del piano T4.12):** il WHEN del trigger `sale_revisions_validate_chain` dello
  standalone (con `price_text`) è la query `queryCatena`, eseguita **sulla riga già scritta** nella stessa transazione
  (`controllaCatena`, che userà anche la 153). **Nessun trigger nel database**: l'import scrive revisioni storiche con un
  profilo vecchio, di vendite poi chiuse o corrette, e i sigilli dopo le revisioni (tabella per tabella), quindi anche la
  sola parte «numero e precedente sigillata» lo farebbe cadere; e le prove esistenti scrivono revisioni a mano. Nota in
  `importer.Trigger`.
- **Token:** 32 byte casuali in base64url senza riempimento (43 caratteri); nel database solo `ImprontaToken` (SHA-256 del
  testo). `Emissione.String`/`GoString` non lo stampano. Scadenza del link: fine garanzia + 24 mesi alle 23:59:59.999999Z.
- **Rotta:** `POST /sales/{id}/emetti` (`f.rotta`, personale; «Emetti dati salvati» `#issue-sale` con la conferma dello
  standalone, prima di «Elimina bozza» nello stesso riquadro `.vendita-azioni`). Riuscita: 302 alla scheda con i filtri e
  `esito=<22 caratteri casuali>`; il deposito `linkVendite` (un `depositoEsiti` **a parte** da quello delle buste) tiene in
  memoria link e messaggio per 5 minuti, legati a utente, accesso e vendita, consumati dalla prima GET (scelta tecnica 1)
  e **solo dopo** che il registro della pagina è letto (un guasto non li perde).
  **D-145:** senza `indirizzo_pubblico` l'emissione si rifiuta prima di toccare qualunque cosa (come la D-46 delle buste):
  la scheda con «Documento non emesso: manca «indirizzo_pubblico = …» in <file>, poi riavvia … .», nessun numero.
  **D-147:** la seconda di due emissioni (anche un doppio invio senza JavaScript) è «Operazione non consentita.».
  Rifiuti: «Configura prima il profilo negozio.» sulla scheda; vendita assente, nel cestino o id illeggibile: il registro con
  «Operazione non consentita.»; non più bozza o guasto: la scheda con lo stesso messaggio (i guasti nel registro
  dell'applicazione, mai il token).
- **Banco:** HTTP `vendite-emissione` e `vendite-emissione-dipendente` (sola lettura, `TestScenariEmissioneVenditaAtteseCoerenti`),
  browser `vendite-emetti`. **Il Go del confronto non ha `indirizzo_pubblico`** (solo il Go con Telegram della 074b ce
  l'ha). Nella 152 lì l'emissione era il rifiuto della D-145 (campi `solo_go`); **dalla 153** lo scenario, con i dati, sul
  Go gira sul Go con Telegram (vedi «Vendite: la correzione», voce 26) e l'emissione riuscita si confronta. Nelle due app
  restano quattro vendite emesse del 2025, fino al cestino della 158.

## Vendite: la correzione (slice 153, VEN-14, VEN-15)

- **Dove:** `internal/vendite/correzione.go` (`Correggi`, `ErrNonEmessa`, `ErrSenzaRevisioneCorrente`, `MsgAnnoDocumento`;
  `scriviRevisione` in `emissione.go`, la stessa INSERT dell'emissione) e `internal/web/vendita_correzione.go`, sulla stessa
  pagina. Chi decide: **lo standalone** (`OnlineSales.revise_sale/3`, `current_revision/2`, `corrected_sale/2`,
  `maybe_clear_imported_price_text/3`, `copy_revision_photos/4`, `Sale.project_revision_changeset/2`; l'evento `save` di
  `SalesLive` su un'emessa, solo del titolare).
- **Aggiunge, non riscrive:** una transazione (BEGIN IMMEDIATE) con la vendita emessa fuori dal cestino, la revisione
  corrente (la più alta **sigillata**), il profilo, i dati corretti (il changeset della bozza sui campi **della revisione**,
  non della riga della vendita, senza le note interne), la vendita che prende i campi corretti (con `aggiornato_il` solo se
  qualcosa cambia), la revisione N+1 con la precedente, lo stesso documento e un **token nuovo**, la catena
  (`controllaCatena`, D-146), le foto della revisione corrente copiate, il sigillo, `sale.revised` con
  `{"document","revision"}`. La revisione corrente, le sue foto, il suo sigillo e il suo token restano: i QR già nei pacchi
  aprono ancora la loro revisione. Due correzioni insieme si mettono in fila: N+1 e N+2.
- **Regole dei dati:** la data resta nell'anno del documento («Deve restare nell'anno del documento.», solo con il resto
  valido); `price_euros` nuovo o svuotato toglie il testo importato (come la bozza); `price_cents` forgiato che cambia i
  centesimi (o vuoto con un testo) lo toglie (`maybe_clear_imported_price_text/3`).
- **Rotta:** `POST /sales/{id}/correggi` (`azioneDelTitolareConGuscio`: il dipendente ha «Operazione riservata al
  titolare.»). Il modulo `#sale-form` sta sulla scheda di un'emessa **solo per il titolare**, con i valori salvati, senza le
  note interne, con «Emetti correzione» e la conferma «Emettere una nuova revisione immutabile?». Riuscita: come
  l'emissione (302 con `esito`, il deposito `linkVendite`, «Documento emesso. Conserva subito il link pubblico.» e il link
  della revisione nuova una volta). Modulo rifiutato: la scheda ridisegnata con gli errori (**D-148**: «Deve restare nell'anno del
  documento.» sotto la data solo nel Go; lo standalone non disegna l'errore di un changeset senza azione). **D-145 estesa:**
  senza `indirizzo_pubblico` «Correzione non salvata: …» prima di toccare qualunque cosa, dopo aver guardato lo stato (bozza o
  chiusa forgiate: la scheda senza messaggio). Senza profilo, D-145 e guasti ridisegnano la scheda con i valori scritti; non
  più emessa: la scheda senza messaggio; non trovata: il registro con «Operazione non consentita.». **D-150:** la rotta
  resta separata; il save della bozza (`/modifica`) su un'emessa resta com'era nella 150 (nessuna correzione da lì).
- **Immutabilità (VEN-15) al confine del database:** `TestImmutabilitaAlConfine` (UPDATE di ogni colonna, UPSERT, DELETE
  su revisioni, foto, sigilli e revoche; la vendita con revisioni non si cancella) e, nell'import,
  `TestTriggerDiImmutabilitaDopoLImport` (i tredici trigger con lo stesso testo del database migrato, e che fermano le righe
  importate). **D-149:** `INSERT OR REPLACE` passava i trigger di cancellazione (SQLite non li fa scattare con
  `recursive_triggers` spento); la migrazione 0027 aggiunge quattro trigger `BEFORE INSERT` (`*_nessuna_riscrittura`) che
  rifiutano una riga già presente per id o chiave naturale (revisione: vendita e numero, impronta del token; foto: revisione
  e posizione; sigillo e revoca: revisione). Anche `INSERT OR IGNORE` e `ON CONFLICT DO NOTHING` su una riga già presente
  vanno in ABORT invece di non fare niente (il trigger scatta prima del conflitto): su queste tabelle non si usano. Sono solo
  Go (`importer.TriggerSoloGo`). Prove: `TestNessunaRiscritturaConReplace`
  (le prove del revisore) e, come rete, `TestNessunReplaceSulleTabelleImmutabili`.
- **Banco:** HTTP `vendite-correzione` e `vendite-correzione-dipendente` (sola lettura sulla vendita sintetica,
  `TestScenariCorrezioneVenditaAtteseCoerenti`), browser `vendite-correggi` (una vendita sua del 2024: emissione, modulo,
  data fuori dall'anno, correzione riuscita, ricarica, dipendente).
- **Il Go con l'indirizzo pubblico nel banco browser (voce 26 di `docs/domande-aperte.md`):** con i dati `banco.mjs` riceve
  `GO_TELEGRAM_URL` (`comandoBrowser`) e fa girare gli scenari di `SUL_GO_CON_INDIRIZZO` (`vendite-emetti`,
  `vendite-correggi`) sul **Go con Telegram** della 074b invece che sul Go del confronto, in un contesto suo con il suo
  accesso. È lo stesso binario sugli stessi dati subito dopo l'import, con `indirizzo_pubblico`; lì girano solo
  `telegram-acceso` (HTTP, sulle buste) e questi due. Sul database vuoto non c'è e gli scenari girano sul Go del confronto
  (solo `/sales/nuova`). `TestScenariSulGoConIndirizzo` tiene allineati l'elenco e gli scenari.

## Vendite: la chiusura e la riapertura (slice 154, VEN-16, VEN-17)

- **Dove:** `internal/vendite/chiusura.go` (`Chiudi`, `Riapri`, `StatiChiusi`, `ChiusuraRifiutata`, `ErrNonChiusa`,
  `ErrMotivoRiapertura`) e `internal/web/vendita_chiusura.go`, sulla stessa pagina. Chi decide: **lo standalone**
  (`OnlineSales.return_sale/4`, `refund_sale/4`, `annul_sale/4`, `close_sale/6`, `reopen_sale/3`, `require_reason/1`;
  `Sale.close_changeset/2`; gli eventi `close` e `reopen` di `SalesLive`, `closure_options/1`).
- **Chiusura:** una transazione (BEGIN IMMEDIATE) con la vendita emessa fuori dal cestino, poi il changeset (data con il
  cast `:date`, obbligatoria, **non prima della data di vendita**; motivo obbligatorio, ripulito, 1–2000 grafemi; stato
  fra i chiusi), l'UPDATE con la guardia «emessa e fuori dal cestino» (`scriviChiusura`, una riga) e `sale.returned`,
  `sale.refunded` o `sale.annulled` con `{"document"}` e, solo nel Go, `{"closed_on", "reason"}` (**D-151**: la riapertura li
  toglie dalla vendita, l'audit li conserva). Revisioni, foto, sigilli e revoche non si toccano.
- **Riapertura:** prima il motivo (`ErrMotivoRiapertura`), poi **un solo UPDATE** con la guardia «stato chiuso e fuori dal
  cestino», senza letture prima: è l'unica autorità, quindi di due riaperture insieme ne riesce una
  (`TestRiapertureConcorrenti`, anche con `-race`); poi `sale.reopened` con `{"reason"}`. La riga della chiusura resta.
- **Rotte:** `POST /sales/{id}/chiudi` (personale; il gestore ferma rimborso e annullamento del dipendente con
  «Operazione riservata al titolare.»: nella tabella dei permessi è una delle `azioniDelTitolareDentro`, **D-152**, l'unico modo per
  una voce di avere una riga del titolare e una di tutti) e `POST /sales/{id}/riapri` (`azioneDelTitolareConGuscio`).
  Riuscite: 302 alla scheda con «Vendita salvata.» (il `finish/2` dello standalone) o «Vendita riaperta.». Rifiuti: la
  scheda ridisegnata con «Chiusura non consentita: verifica data e motivo obbligatori.», «Operazione non consentita.»
  (operazione sconosciuta), «Scrivi il motivo della riapertura.» o «Riapertura non consentita.» e i valori scritti; una
  vendita che non c'è più porta al registro con lo stesso messaggio. **D-139:** la domanda della chiusura è «Confermare la
  chiusura?» (lo standalone «… definitiva?»).
- **Banco:** HTTP `vendite-chiusura` e `vendite-chiusura-dipendente` (sola lettura sulla vendita sintetica,
  `TestScenariChiusuraVenditaAtteseCoerenti`; la domanda è una deviazione D-139), browser `vendite-chiudi` (una vendita sua
  del 2023, sul Go con l'indirizzo pubblico: modulo, data prima della vendita, rimborso, riapertura senza e con motivo, reso
  del dipendente; le domande della chiusura sono deviazioni D-139).

## Vendite: la revoca del link di una revisione (slice 155, VEN-26 parte interna)

- **VEN-26 resta parziale** fino alla T4.13 (decisione del coordinatore): parte interna fatta (155), effetto pubblico nella
  T4.13. La copertura la tiene parziale con `vociDivise` in `tools/copertura/copertura.go`; la T4.13 toglie la riga.

- **Dove:** `internal/vendite/revoca.go` (`Revoca`, `scriviRevoca`, `ErrRevocaNonConsentita`, `ErrMotivoRevoca`,
  `ErrGiaRevocata`) e `internal/web/vendita_revoca.go`, sulla stessa pagina. Chi decide: **lo standalone**
  (`OnlineSales.revoke_public_access/3`, `SaleRevisionRevocation.changeset/2`, l'evento `revoke` di `SalesLive` e
  `current_revision?/1`). La parte pubblica (la pagina `/w/…` che rifiuta il link revocato) è della T4.13; il PDF della 157
  dovrà rifiutare una revisione revocata.
- **Dominio:** una transazione (BEGIN IMMEDIATE): prima la revisione **della vendita** con la vendita **fuori dal cestino**
  (`ErrRevocaNonConsentita`), poi il motivo (ripulito, 1–2000 grafemi: `ErrMotivoRevoca`), poi l'INSERT con le guardie
  (revisione della vendita, fuori dal cestino, nessuna revoca già scritta; una riga, altrimenti `ErrGiaRevocata`), poi
  `sale.public_access_revoked` sulla risorsa `sale_revision` con l'id della revisione e **nessun dato** (mai il token né
  l'impronta). Lo stato della vendita non conta (emessa o chiusa), come lo standalone. Due revoche insieme: una sola
  (`TestRevocheConcorrenti`, anche con `-race`). La revoca non si annulla: i trigger della 0009 e della 0027.
- **Pagina:** solo per il titolare, sotto ogni revisione con il link non revocato, `#revoke-form-<id>` (id nascosto,
  l'avviso `#revoke-current-<id>` sulla revisione con il numero più alto, «Motivo della revoca», «Revoca link» con la
  domanda «Revocare il link della revisione N? L'azione non si annulla: il QR già stampato smetterà di aprire il
  documento.»). `POST /sales/{id}/revoca` (`azioneDelTitolareConGuscio`): 302 con «Link revocato.»; rifiuti sulla scheda
  ridisegnata con «Link già revocato.», «Scrivi il motivo della revoca (al massimo 2000 caratteri).» (il motivo resta nel
  campo) o «Revoca non consentita.» (id scritto diverso da come lo scrive la pagina, revisione d'altri, guasto; anche la
  riga d'audit che non si scrive, con la riga nel registro dell'applicazione: **D-153**); vendita
  che non c'è più o nel cestino: il registro con «Revoca non consentita.».
- **Banco:** HTTP `vendite-revoca` e `vendite-revoca-dipendente` (sola lettura sulla revisione 1 della vendita sintetica,
  `TestScenariRevocaVenditaAtteseCoerenti`), browser `vendite-revoca-link` (una vendita sua del 2022 emessa e corretta, sul
  Go con l'indirizzo pubblico: moduli, motivo di spazi, revoca della 1, «Link già revocato.» da una seconda pagina, il
  dipendente).

## Vendite: il documento di cortesia (slice 156; VEN-20 chiusa dalla 157)

- **Dove:** `internal/stampe/cortesia.go` (`DocumentoCortesia`, `Cortesia`, `QRCortesia` con `NuovoQRCortesia`,
  `EmailVenditore`, `PercorsoQR`, `ErrCortesiaSenzaIndirizzo`, `ErrCortesiaIndirizzo`, `ErrFotoCortesia`). Chi decide: **lo
  standalone** (`SaleDocument.render_html/4`, `render_pdf/1`, `mark/1`, `address_line/2`, `city/3`, `photo_strip/1`;
  `SaleRevision.seller_email/1`; `OnlineSales.price_display/2`, `document_code/1`). Solo l'impaginazione: lettura della
  revisione, token, audit e rotta sono della 157 (sezione sotto), che toglie VEN-20 da `vociDivise`.
- **Ingresso:** una revisione già letta (le colonne di `revisioni_vendite`), i byte delle foto sigillate nell'ordine, se è
  sostituita (la calcola chi chiama) e il QR (`NuovoQRCortesia(pubblico, token)`). Il token sta in un campo non esportato
  dietro un puntatore: `fmt` con ogni verbo (`Format`), `json` e `slog` (`LogValue`) non lo vedono; deve essere di 43
  caratteri base64url e non finisce mai in un errore.
- **QR:** `<indirizzo pubblico>/w/<token>` (scelta tecnica 3), 30 mm, con `pdf.QR`; un QR che non si disegna è `errQR`.
  **D-145 estesa:** senza indirizzo pubblico il documento non esce (`ErrCortesiaSenzaIndirizzo`); un indirizzo che non è già
  nella forma di `apparecchio.ControllaIndirizzo` (`https://host[:porta]`, niente barra finale né percorso) è
  `ErrCortesiaIndirizzo`. Il link mostrato (`linkVendita`, `percorsoPubblicoGaranzia`) e il QR restano uguali: stesso
  `f.pubblico`, `PercorsoQR` = `percorsoPubblicoGaranzia` (fissato da `TestDocumentoPDFTokenDopoLEmissione`, 157).
- **Foto (D-154):** al più 6, decodificate in memoria con il decoder del formato (JPEG, PNG, WebP; mai `image.Decode`), con i
  lati entro `imaging.LatoMassimo` (4096, come il normalizzatore), ritagliate al centro e portate a 283 px (24 mm a 300 dpi).
  Una foto davvero illeggibile ferma il documento con `ErrFotoCortesia`, il numero della foto e la causa (da scrivere nel
  registro dell'applicazione).
- **Prezzo:** la colonna è al più metà del corpo; un prezzo importato lungo va a capo.
- **Caratteri:** DejaVu Sans; emoji e caratteri cinesi escono «�» (nessun font Noto, decisione E del 04/12/2026).
- **Motore:** il flusso della scheda (`flussoScheda`) con cima e fondo per documento; `dividi` divide i paragrafi con pezzi in
  grassetto **e** colorati (l'insegna in nero e oro), `paragrafo` lo usa.

## Vendite: il documento di cortesia dalla scheda (slice 157, VEN-19 e VEN-20)

- **Dove:** `internal/vendite/documento.go` (`DocumentoCortesia`, `RevisioneDocumento`, `NomeFileCortesia`,
  `ErrDocumentoNonDisponibile`, `ErrFotoDocumento`), `internal/web/vendita_documento.go` (rotta e modulo
  `#sale-pdf-form`). Chi decide: **lo standalone** (`SaleDocumentController.create/2`, `SaleDocument.generate/5`,
  `authorized/3`, `photo_data/1`, il modulo di `SalesLive`).
- **Rotta:** `POST /sales/{id}/document.pdf`, tutto il personale, CSRF. `revision_id`, `public_token` e `inline` si leggono
  **solo dal corpo** (lo standalone li prende anche dalla query; `inline` anche dalla query per il solo «inline»): un token
  nell'indirizzo si ignora.
- **Controllo (dominio):** token di 43 byte; una sola SELECT con vendita (non nel cestino), sigillo, scadenza
  (`token_pubblico_scade_il > adesso`) e nessuna revoca; poi `subtle.ConstantTimeCompare` delle impronte. Foto lette
  dall'archivio fuori dalla transazione, PDF fatto da `fai` (la closure del web: `vendite` non importa `stampe`), controllo
  «%PDF-», poi una transazione di scrittura **ricontrolla** tutto (stesso stato della vendita) e scrive `sale.pdf_generated`
  (`sale_revision`, id della revisione, dati `{}`, solo l'attore). Nessun rifiuto scrive l'audit.
- **Risposte:** 200 `application/pdf; charset=utf-8`, `attachment` o `inline`, `filename="cortesia-V-AAAA-NNNN.pdf"`;
  ogni rifiuto 404 «Documento non disponibile: verifica revisione e token originale.» senza Content-Type; tutte con
  `Cache-Control: no-store` e `Referrer-Policy: no-referrer` (eccezione in `sicurezza_test`).
- **D-145 estesa:** il token si controlla prima; un token giusto senza indirizzo pubblico dà 404 «Documento non
  generato: » + `comeConfigurare()` + «.» (la stessa parte dell'emissione e della correzione). **D-154:** con il token
  giusto, una foto della revisione illeggibile (`stampe.ErrFotoCortesia`) o che non si legge dall'archivio
  (`vendite.ErrFotoDocumento`) dà 404 «Documento non generato: una foto della revisione non si legge.». **Altri guasti**
  (database, audit, vendite senza archivio): il 404 di sempre. In tutti i casi la causa nel registro dell'applicazione
  (gli errori non portano mai il token); stessi header degli altri 404.
- **Token precompilato:** solo dal deposito `linkVendite` della 152 (`linkMostrato.Token`), cioè sulla prima GET dopo
  l'emissione o la correzione; dopo un ricaricamento il campo è vuoto. Il deposito toglie gli scaduti anche quando si legge
  (`prendiPer` chiama `pulisci`): il token non resta in memoria oltre i 5 minuti. Il campo resta `type="password"`
  (domanda aperta 16: Chrome propone di salvarlo?). Il modulo sceglie la revisione con il numero più alto.
- **Il token mai visibile:** il registro delle richieste scrive il pattern della rotta; audit, errori, pagine e indirizzi non
  lo portano (`tokenMaiVisto` nei test web, `nessunTokenNelDatabase` nei test di dominio).
- **Banco:** HTTP `vendite-documento` e `vendite-documento-dipendente` (sola lettura del modulo, POST con token inventati: solo
  404, 302, 403); browser `vendite-pdf` (anno 2021, `SUL_GO_CON_INDIRIZZO`). Un PDF scaricato nel browser va in
  «<passo>:pdf» (base64) con «<passo>:pdf-link» (SHA-256 del link mostrato): `espandiPDF` (`tools/banco/pdfbrowser.go`) li
  sostituisce con `:pdf:formato`, `:pdf:testo` e `:pdf:qr` («= link mostrato», mai il testo del QR). Il link mostrato si
  legge dal **testo** del riquadro (lo standalone ha nell'href solo `/w/<token>`). Il file grezzo delle osservazioni porta
  il PDF, quindi il QR con il token della vendita inventata: è un temporaneo del giro.

## Vendite: il cestino, spostamento, pagina e ripristino (slice 158, VEN-18 senza l'eliminazione definitiva)

- **Dove:** `internal/buste/cestino_vendite.go` (`SpostaVenditaNelCestino`, `venditeNelCestino`, la famiglia
  `FamigliaVendite` = `"sale"` in `famiglieCestino`), `internal/web/vendita_cestino.go` (pulsante `#trash-sale` e
  `POST /sales/{id}/cestino`), `internal/web/cestino_pagina.go` (riga «Vendita», `tipiCestino`). Il cestino resta nelle
  buste (buste non importa vendite). Chi decide: **lo standalone** (`Trash.discard/4`, `Trash.restore/4`, l'evento `trash`
  di `SalesLive`, `TrashLive`).
- **Spostamento:** solo il titolare (`azioneDelTitolare`: il dipendente torna alla scheda con «Operazione riservata al
  titolare.»), solo una vendita non in bozza. La sola scrittura `UPDATE vendite SET cancellata_il … WHERE id = ? AND
  cancellata_il IS NULL AND stato <> 'draft'` decide; `sale.trashed` (risorsa `sale`, dati `{}`) nella stessa transazione.
  Riuscita: il registro con i filtri e «Vendita spostata nel cestino.»; bozza: la scheda con «Operazione riservata al
  titolare.» (senza D: come l'evento dello standalone); già nel cestino, assente, id malformato: il registro con «Vendita
  non spostata nel cestino.» (**D-156**: lo standalone resta sulla scheda in memoria); guasto: la scheda con lo stesso
  messaggio e una riga fissa nel registro dell'applicazione, senza la causa. Domanda: quella dello standalone più «Finché
  resta nel cestino il QR del pacco non apre la garanzia.» (**D-138**).
- **Filtro:** ogni lettura e scrittura di `internal/vendite` ha `cancellata_il IS NULL` (controllo di
  `TestFiltroDelCestinoInOgniQuery`): registro, scheda, foto del personale (riga «denied»), PDF (404 unico), revoca,
  chiusura, riapertura, correzione, bozza. Revisioni, foto, sigilli e revoche non si toccano (trigger 0009 e 0027).
  L'inventario delle query è nella ricevuta `docs/slices/158-cestino-vendite.md`. Le **tabelle figlie** delle vendite
  (revisioni, foto della bozza e della revisione, sigilli, revoche) hanno il loro controllo statico,
  `TestFiltroDelCestinoNelleFiglie`: ogni pezzo SQL che le legge vuole nello stesso pezzo la vendita con il filtro, o
  un'eccezione in `eccezioniFiglieCestino` (oggi solo query che vengono dopo la lettura filtrata della vendita nella stessa
  transazione). Le figlie delle buste no (decine di query per id di una busta già letta; il loro inventario è della 136).
  `buste.StatoVenditaBozza` è legata a `vendite.StatoBozza` da `TestStatoBozzaUgualeNeiDuePacchetti` (internal/web).
- **Pagina:** riga «Vendita» con `V-AAAA-NNNN · descrizione`, acquirente e stato in italiano (**D-137**); «↩ Ripristina» solo
  del titolare (la rotta è `soloTitolare`: il dipendente che la forgia va a `/` con «Operazione riservata al titolare.»,
  **D-155**; lo standalone ignora l'evento); `sale.restored` come le buste. «Elimina definitivamente» dalla 159 (sotto).
- **Banco:** browser `vendite-cestino` (anno 2020, `SUL_GO_CON_INDIRIZZO`), che alla fine ripristina la sua vendita
  (lo scenario «cestino» legge `#trash-empty`).

## Vendite: l'eliminazione definitiva dal cestino (slice 159, VEN-18, D-138, D-157)

- **Dove:** `internal/buste/cestino_elimina_vendite.go` (`cancellaVendita`, `figlieVendita`, il permesso), dentro il motore
  della 139 (`cestino_elimina.go`): ogni famiglia di `famiglieCestino` porta la sua lettura della riga nel cestino
  (`leggiNelCestino`) e le sue cancellazioni (`cancella`); il motore fa il resto uguale per tutte (conferma, finestra,
  prova del backup verificato **dopo** il cestinamento fuori dalla transazione e riletta dentro, lucchetti dei media,
  `media.Accoda`, la riga `<famiglia>.purged` con `deleted_at`, `retention_days`, `backup_sha256`, `backup_captured_at`,
  `media_objects_queued`). Chi decide: **lo standalone** (`purge_dependents(:sale)`, migrazioni `20260917210000` e
  `20260918140000`).
- **Il permesso temporaneo** (migrazione **0028**): tabella `permessi_eliminazione_definitiva (famiglia, id_risorsa)`, solo
  `'sale'`; i trigger di cancellazione di revisioni, foto delle revisioni, sigilli e revoche (stessi nomi e messaggi della
  0009) lasciano passare solo le righe della vendita che ha il permesso. `cancellaVendita` lo scrive dopo aver controllato
  che la tabella sia vuota, cancella, lo toglie (una riga, se no `ErrPermessoRimasto`) e ricontrolla la tabella vuota
  **prima** di cancellare la vendita e di fare il commit: il permesso non esce mai dalla transazione (un errore lo porta
  via con il rollback). Il trigger delle **modifiche** delle revisioni resta senza eccezione (differenza dallo standalone,
  che stacca il legame con un UPDATE): il Go cancella le revisioni dalla più recente (`sqlRevisioniFoglie`, a giri finché
  ne resta), e una revisione nominata da un'altra vendita ferma tutto.
- **D-157** (coordinatore, 05/12/2026): il permesso apre solo le DELETE (le modifiche restano chiuse dalla 0009, le
  riscritture con INSERT OR REPLACE dalla 0027); `CHECK (famiglia IN ('sale'))`; un permesso rimasto ferma ogni
  eliminazione di vendite, con una riga fissa nel registro.
- **Guasto:** un errore del motore senza messaggio suo (una catena di revisioni rovinata, `ErrPermessoRimasto`, un
  guasto del database) dà sulla pagina il rosso `msgEliminazioneGuasta` («Eliminazione non riuscita: avvisa chi ti segue
  il programma.», **provvisorio**, aspetta la conferma di Stefano: una sola costante in `internal/web/cestino_pagina.go`)
  e nel registro la riga fissa «elemento non eliminato dal cestino». Vale per tutte le famiglie.
- **Ordine:** chiavi dei media (foto della bozza e delle revisioni), permesso, revoche, foto delle revisioni, sigilli,
  revisioni, foto della bozza, via il permesso, la vendita (`cancellata_il = ?` della transazione). Restano l'audit della
  vendita (D-14) e il contatore dell'anno (il numero non si riusa, risposta E del piano T4.12).
- **Tabelle nuove:** una colonna con una chiave esterna verso `vendite` o `revisioni_vendite`, o con un nome da vendita
  (`vendita_id`, `revisione_…_id`, `sale_id`…), va in `figlieVendita` o fra le escluse con il perché:
  `TestFiglieVenditaCopronoLoSchema` legge lo schema delle migrazioni (prende anche `vendita`, `vendita_…`, `sale_…`
  senza chiave esterna). I riferimenti «tabella + id» (`corrispondenze_import_flask.id_standalone`,
  `eventi_audit.id_risorsa`) restano come nello standalone e sono fra le escluse; uno nuovo di quel tipo il test non lo
  riconosce dal nome.
- **Pagina:** lo stesso pulsante e la stessa rotta delle buste (`POST /cestino/sale/{id}/elimina`, `soloTitolare`, CSRF,
  `confirm=1`), gli stessi messaggi; la domanda ha in fondo «Il QR del pacco non funzionerà mai più.» (**D-138**,
  `tipiCestino`).
- **Banco:** browser `vendite-elimina` (anno 2019, `SUL_GO_CON_INDIRIZZO`): il rifiuto del modulo falso a finestra aperta
  («La finestra non è ancora scaduta.»), poi il ripristino. La riuscita la provano i test Go.

## Vendite: la pagina pubblica della garanzia (slice 161, VEN-21 in parte, VEN-23, VEN-27 per `/w/`)

- **Dove:** `internal/vendite/garanzia_pubblica.go` (le regole: `PaginaGaranzia`, `FormaToken`, la query unica, lo stato
  della garanzia, la finestra della D-160) e `internal/web/garanzia_pubblica.go` con `pagine/garanzia.html` (rotta,
  intestazioni, testi). Chi decide: **lo standalone** (`get_public_revision/2`, `public_projection/3`, `warranty_status`,
  `PublicSaleController.show/2`, `PublicSaleHTML`).
- **Una query sola:** la revisione dall'impronta del token, con il sigillo, senza revoca, con la scadenza del link nel
  futuro e la vendita **non nel cestino** (`v.cancellata_il IS NULL`, D-138) nella stessa SQL; lo stato attuale della
  vendita e il numero della revisione sigillata più alta (per «Versione sostituita») vengono dalla stessa lettura. Lo
  stato della garanzia (valida, terminata, non attiva) è sul giorno di Roma (`clock.DataDi`) e sullo stato **attuale**
  della vendita: anche il QR vecchio di una vendita resa mostra la striscia rossa.
- **Audit nella stessa transazione di scrittura:** `sale.public_viewed` (risorsa `sale_revision`, id della revisione,
  `{"revision": <numero>}`) o `sale.public_access_denied` (`unknown`, `denied`), attore `public` e indirizzo del cliente.
  La pagina non esce mai senza la riga dovuta: se la riga non si scrive la risposta è il rifiuto (come lo standalone, che
  annulla la transazione), con la riga fissa «pagina della garanzia non letta» nel registro.
- **D-160, finestra in memoria:** una riga `sale.public_viewed` per revisione, indirizzo e 15 minuti
  (`FinestraRigaGaranzia`), con la chiave impronta del token + indirizzo (l'impronta è UNIQUE, quindi è la revisione). La
  finestra si prende **prima** della transazione (ordine fisso dei lucchetti) e si segna solo dopo il commit. Sta in
  memoria come quella delle foto (D-122): un riavvio la azzera, al più una riga in più, mai una in meno; anche l'orologio
  tornato indietro dà una riga in più. La pulizia (al più una volta al minuto) toglie solo le finestre finite e non in uso.
  I rifiuti scrivono sempre la loro riga.
- **`FormaToken`:** 43 caratteri base64url, come i token di `issue_sale`; un token di forma sbagliata non tocca il database
  ma dà lo stesso rifiuto con la sua riga `denied` (scelta tecnica 9).
- **Rotta solo sulla faccia pubblica:** `GET /w/{token}` (`patternGaranzia`, uguale a `stampe.PercorsoQR` + token:
  `TestRottaGaranziaUgualeAlQR`); sulla interna risponde il 404 di sempre senza righe. Intestazioni no-store,
  no-referrer, `X-Robots-Tag: noindex, nofollow`; ogni rifiuto è `RifiutoPubblico` «Documento non disponibile»,
  identico al byte, e il limite ai tentativi lo conta nella famiglia `/w`. Il registro delle richieste scrive solo il
  pattern, mai il token. Il link «Consulta la versione corrente» dalla 162, le foto dalla 163 (sezioni sotto).
- **Barra finale (controllata nella 167):** lo standalone serve `/w/<token>/` (e tutte le rotte `/w/` e `/g/`) con la
  barra finale, e il Go fa già lo stesso con `percorsoPhoenix` (`faccia.go`): la nota «il Go dà 404» non era giusta.
  Sezione della slice 167.
- **Banco, `{token_vendita}`:** il passo `vendita` della catena fa scrivere a `issue_sale` il token in
  `/catena/token_vendita`, cioè il file dell'istanza `catena/vendita/token`, creato vuoto con permessi 0600 e montato in
  scrittura solo in quel passo; il token **non** passa mai dalla riga `GR_VENDITA` (che il banco stampa) e la catena lo
  rilegge con `leggiTokenVendita` (forma di `FormaToken`, errore senza il contenuto). `banco esegui` lo monta in **sola
  lettura** come `/banco/cred/token_vendita`, solo con i dati della catena e se il file c'è. Nello scenario il segnaposto
  sta solo nel percorso e solo con `prova_con: ["sintetici-import"]` (`controllaTokenVendita`); nelle risposte, nelle
  intestazioni e negli errori del client il token torna segnaposto, così né le differenze né gli errori lo stampano.
- **Scenari:** `garanzia-pagina` (200 con id, intestazioni e testi; il corpo intero no, perché lo standalone ha già le
  foto) e `garanzia-pagina-rifiuti`. La vendita sintetica ha la data fissa 15/10/2026 (`tools/banco/vendita.go`) e 12 mesi:
  la striscia «valida» cambia dopo il 15/10/2027 (per questo non è fra le attese), e l'attesa 200 vale fino alla scadenza
  del link, il **15/10/2029**: dopo, la data della vendita sintetica va spostata.
- **`-race` obbligatorio** per `TestRigheGaranziaConcorrenti` (e gli altri test della slice):
  `CGO_ENABLED=1 go test -race -tags nodynamic -run Garanzia ./internal/vendite/ ./internal/web/`.

## Vendite: la versione aggiornata `/w/{token}/current` e l'effetto pubblico della revoca (slice 162, VEN-22, VEN-26 su `/w/`)

- **Dove:** `VersioneCorrente` e `queryCorrente` in `internal/vendite/garanzia_pubblica.go`, `versioneCorrente` e
  `patternCorrente` (= `patternGaranzia` + `/current`) in `internal/web/garanzia_pubblica.go`. Chi decide: **lo
  standalone** (`get_public_revision/2` con `current_public_revision/2`, `PublicSaleController.document/3` con `:current`).
- **La corrente:** la revisione **sigillata più alta** della vendita, mostrata solo se non è revocata, non è scaduta e la
  vendita è fuori dal cestino (la `queryCorrente` ha la sua JOIN filtrata, D-138). **Nessun ripiego** su una revisione più
  vecchia: revocata o scaduta la corrente, le `/current` di **tutti** i QR della vendita sono il rifiuto unico, e la
  pagina di ogni QR resta («sostituita», senza il link). Una correzione nuova le riapre sulla revisione nuova. La
  proiezione dice solo `CorrenteAperta` (sì/no): il token della corrente non esce mai.
- **Il link** «Consulta la versione corrente» (`<a class="garanzia-corrente">` dentro `#replaced-notice`) c'è solo se la
  revisione del token è sostituita **e** la corrente è aperta; l'href è `/w/<token della pagina>/current`, come
  `current_href` dello standalone.
- **Audit, come lo standalone:** `/current` scrive la **stessa riga** della pagina del token (`sale.public_viewed` della
  revisione del token, non della corrente) con la **stessa finestra** della D-160 (chiave impronta + indirizzo): pagina e
  `/current` dello stesso QR dallo stesso indirizzo in 15 minuti fanno una riga. Se il token è buono ma la corrente è
  chiusa, resta la riga «vista» e la risposta è il rifiuto (get_public_revision/2 scrive prima che document/3 scelga); un
  token cattivo scrive `sale.public_access_denied` come la pagina.
- **Banco:** scenario browser `garanzia-pubblica` (in `SUL_GO_CON_INDIRIZZO`), con l'anno **2018** suo per il contatore e
  120 mesi: la striscia verde «fino al 14/03/2028» va cambiata dopo quella data, e dopo il **14/03/2030** (fine garanzia + 24
  mesi: il link scade alle 23:59:59.999999 UTC di quel giorno) le pagine dei token sono il rifiuto: allora la data della
  vendita dello scenario va spostata. Nelle risposte d'errore del browser (`pagina.risposte-errore`) il token dopo `/w/`
  diventa `<token>` (`percorsoErrore`, per tutti gli scenari). Il token si legge dal testo del riquadro
  «Link mostrato una volta:», non si scrive mai (href e percorsi per forma); i rifiuti si leggono con la richiesta del
  contesto, così i 404 col token nel percorso non finiscono in `pagina.risposte-errore`.

## Vendite: le foto pubbliche della garanzia e la scadenza del link (slice 163, VEN-24, VEN-25)

- **Dove:** `FotoGaranzia` in `internal/vendite/garanzia_foto.go`; `immagineGaranzia`, `patternFotoGaranzia` e
  `patternFotoCorrente` in `internal/web/garanzia_pubblica.go`; la griglia in `pagine/garanzia.html`. Chi decide: **lo
  standalone** (`read_public_photo/4`, `SalePhotos.read_public/5`, `visible/2` con `:buyer`, `public_photo_positions/1`,
  `PublicSaleController.image/3`, `token_photos/3`), più le D-100 e D-122 estese (risposta F del piano T4.13).
- **Rotte:** `GET /w/{token}/photos/{posizione}` e `GET /w/{token}/current/photos/{posizione}`, solo sulla faccia pubblica.
  Ogni lettura ricontrolla token e revisione con **le stesse query** della pagina e della corrente (`queryGaranzia`,
  `queryCorrente`: sigillo, revoca, scadenza, cestino), in una transazione di sola lettura; la foto è fra quelle della
  **revisione** (`foto_revisioni_vendite`, mai `foto_vendite` della bozza), alla posizione scritta come `to_string/1`
  (`allaPosizione`: «01», «+1», «0» sono il rifiuto). I byte si leggono fuori dalla transazione; un file guasto è un
  rifiuto; il tipo è quello dei byte (`media.TipoImmagine`, senza il ripiego sul tipo della riga).
- **Risposte:** 200 con il tipo dei byte, `no-store` e `no-referrer`, **senza** `X-Robots-Tag` (`media_headers/1`); ogni
  rifiuto è `RifiutoPubblico(…, rifiutoDocumento, false)`, identico al byte; il limite ai tentativi non conta le foto
  (`famigliaDiSegmenti`). Oltre il limite delle foto (D-122, `fotoGaranziaConcessa`, stesso conto di `fotoConcessa`) lo
  stesso 404, senza riga. **Un errore** (la riga d'audit che non si scrive, il database, l'archivio assente) è la pagina
  500 senza byte (D-100), con la riga fissa «foto della garanzia non letta» e il tipo dell'errore nel registro; nessuna riga
  ERROR se il browser ha annullato la richiesta (D-245).
- **Audit, come lo standalone ma con la D-122:** `sale.public_photo_viewed` (`sale_revision`, id della revisione
  **servita**, `{"position": N}`) o `sale.public_photo_denied` (`sale_revision`, `unknown`, `{}`), attore `public`
  **senza indirizzo** (lo standalone passa `%{actor: "public"}` alle foto). La riga si scrive prima di dare i byte. Finestra
  di 15 minuti in memoria (`FinestraRigaFotoGaranzia` = `buste.FinestraRigaFoto`, tenute uguali da `TestRotteFotoGaranzia`):
  una riga «viewed» per revisione servita, posizione e indirizzo; **una riga «denied» per indirizzo**, qualunque token o
  posizione (la riga dice solo `unknown`). La finestra delle pagine (D-160) è un'altra: `finestreRighe` è generica sulla
  chiave, con la sua durata.
- **Griglia della pagina:** `PosizioniFoto` nella proiezione (dalla stessa tabella dei byte); il riquadro «Foto» con
  `#public-photos` sta fra l'oggetto e le condizioni solo se la revisione ha foto; i link hanno il token del percorso,
  con `/current/photos/` sulla versione aggiornata (mai il token della corrente).
- **Scadenza (VEN-25):** chiusa all'istante esatto `token_pubblico_scade_il` su pagina, corrente, foto e foto della
  corrente (`TestScadenzaLinkGaranzia`); il PDF dalla 157.
- **Test che toccano le revisioni sigillate:** `mettiFotoRevisione` (test di `internal/vendite`) toglie e rimette il
  trigger `foto_revisioni_vendite_solo_aperte` per scrivere una correzione con foto diverse dalla revisione di prima, che
  nessun programma scrive.
- **Banco:** scenario HTTP `garanzia-foto` (`{token_vendita}`): griglia della pagina e della corrente (numero di link,
  `href`, `src`, `alt`), foto 1 (codice, lunghezza, dimensioni, intestazioni; mai il corpo), HEAD, rifiuti (posizioni che
  non ci sono o scritte in un altro modo, token inventati). Le righe d'audit delle foto non si confrontano (D-122: il Go ne
  scrive meno).
- **`-race`:** `CGO_ENABLED=1 go test -race -tags nodynamic -run 'Garanzia|FinestreGaranzia' ./internal/vendite/ ./internal/web/`.

## Vendite: i vecchi QR della garanzia del Flask `/g/{id}?t=…&exp=…` (slice 164, VEN-28, VEN-30 per `/g/`)

- **Dove:** `PaginaGaranziaFlask`, `IdFlask`, `queryFlask` e `ConSegretoFlask` in `internal/vendite/garanzia_flask.go`;
  `paginaGaranziaFlask` e `patternGaranziaFlask` (`GET /g/{id}`) in `internal/web/garanzia_flask.go`, con la stessa
  `pagine/garanzia.html`; `VerificaGaranzia` e `FirmaGaranzia` in `internal/firmeflask`. Chi decide: **lo standalone**
  (`get_legacy_public_sale/4`, `legacy_revision/3`, `legacy_current_revision/1`, `LegacyPublicLinks.verify_warranty/5`,
  `Id.positive/1`, `PublicSaleController.legacy/2`).
- **Firma:** HMAC-SHA256 con il segreto Flask su `garanzia:<id>:<exp>`, primi 32 esadecimali **minuscoli** (una maiuscola
  è il rifiuto), confronto a tempo costante; `exp` solo cifre, gli zeri davanti non contano (si firma il numero), valido
  finché `exp ≥ adesso` in secondi Unix (il secondo della scadenza vale, quello dopo no). L'id si legge come
  `Id.positive/1`: `+4711`, `04711` e `+004711` sono 4711 (misurato con `Integer.parse/1` nell'immagine Elixir dello
  standalone), zero, negativi, spazi, punto, `_`, esadecimale e numeri oltre int64 sono il rifiuto. La firma si legge
  **solo** da `t` (un `sig=` non apre la pagina), con `parametroQuery` come Plug: vince l'ultima assegnazione, `t[]=…` vale
  come assente. Vettore fisso nei test: id 4711, exp 2000000000, segreto `synthetic-legacy-secret` →
  `be1ef8346aa9e1af8b075773dfe98b1a`.
- **Segreto:** quello dei link storici (`secrets/segreto_flask`, slice 064), dato anche alle vendite in `serve`
  (`mediaServe.vendite`). Senza segreto ogni `/g/` è il rifiuto (`TestServeSegretoFlaskGaranzia`).
- **La vendita:** si cerca **solo** per `vendite.id_flask` (scelta tecnica 2), fuori dal cestino (D-138), con
  `accesso_flask_spento_il` vuoto, e la sua revisione **sigillata più alta** se non è revocata (nessun ripiego su una
  più vecchia: revocata la corrente, il vecchio QR è chiuso finché una correzione non ne sigilla una nuova). La
  scadenza del token `/w/` non conta: conta l'`exp` del QR. Nessuna query prima che la firma sia buona. Il codice delle
  rotte pubbliche non nomina la tabella delle corrispondenze dell'import (`TestRottePubblicheSenzaCorrispondenze`):
  dopo un'eliminazione definitiva (motore della 159) la riga di corrispondenza resta, la vendita no, e il QR dà il
  rifiuto per sempre; l'id della vendita non torna (AUTOINCREMENT) e una vendita nuova non ha `id_flask`
  (`TestPaginaGaranziaFlaskVenditaEliminata`).
- **La pagina:** la proiezione pubblica della revisione corrente e lo stato **attuale** della vendita (chiusa e
  riaperta si vede subito); mai «Versione sostituita», mai il link alla versione corrente. A parità di revisione il
  corpo è identico a quello di `/w/<token della corrente>` per una vendita senza foto (`TestPaginaGaranziaFlaskPubblica`).
  Dalla 165 il riquadro delle foto ha i link firmati `/g/<id>/foto/<file>?sig=&exp=` (sezione sotto).
- **Audit nella stessa transazione:** `sale.legacy_public_viewed` (`sale_revision`, id della revisione mostrata, `{}`) o
  `sale.legacy_public_denied` (`sale_revision`, `unknown`, `{}`), attore `public` e indirizzo, come lo standalone. **D-160:**
  una riga «vista» per vendita, indirizzo e 15 minuti (`righeFlask`, chiave `id_flask` + indirizzo: l'`id_flask` è uno per
  vendita, indice unico `vendite_id_flask`), finestra presa solo con la firma buona; ogni rifiuto scrive la sua riga. La
  finestra è separata da quella di `/w/` (azioni diverse). Né la firma né la scadenza finiscono in errori, query o audit.
- **Rotta solo sulla faccia pubblica** (scelta tecnica 10): sulla interna il 404 di sempre senza righe. Intestazioni
  no-store, no-referrer, `X-Robots-Tag: noindex, nofollow`; ogni rifiuto, guasto compreso (riga fissa «pagina del vecchio
  QR non letta»), è `RifiutoPubblico` «Documento non disponibile», identico al byte, anche con HEAD; il limite ai
  tentativi lo conta nella famiglia `/g` (era già in `famigliaDiSegmenti`). Il registro delle richieste scrive solo il
  pattern.
- **`sale.legacy_linked` (scelta tecnica 6): non portata.** A go-baseline la scrive solo `put_legacy_id/3`, che non ha
  chiamanti; l'`id_flask` lo scrive l'import storico. Il Go non ha né la funzione né l'azione, come lo standalone non la
  scrive mai.
- **Banco (scelta tecnica 4):** il passo `vendita` dà alla vendita sintetica `legacy_id` 4711 (`idFlaskBanco`) con
  `Repo.update_all` dentro lo standalone (come `token.go`; il trigger dello standalone lo permette perché la revisione 1 è
  sigillata) e lo riconferma rileggendo la vendita, senza aprire la `/g/` (che scriverebbe audit). L'import lo porta in
  `id_flask`. `/g/*` è fra i `percorsiPubblici` del Caddy. Scenari HTTP `garanzia-flask` (pagina e HEAD: id, intestazioni
  e testi, niente corpo intero per le foto della 165) e `garanzia-flask-rifiuti` (firma maiuscola, firma di zeri, exp
  passato firmato giusto, id non numerico, id che nessuna vendita ha, senza `t`, firma in `sig`, HEAD), con le firme
  calcolate fuori col segreto sintetico del banco e scadenza nel 2100 (`TestFirmeScenariGaranziaFlask`). Nessuna pagina
  delle due app mostra `legacy_id`/`id_flask` (scheda, registro, cestino, revoca: lette a go-baseline e nel Go), quindi
  gli scenari delle vendite già esistenti non cambiano. `percorsoErrore` del livello browser toglie anche la query.
- **`-race`:** `CGO_ENABLED=1 go test -race -tags nodynamic -run 'Flask' ./internal/vendite/ ./internal/web/`.

## Vendite: le foto dei vecchi QR del Flask `/g/{id}/foto/{nome}` (slice 165, VEN-29)

- **Dove:** `FotoGaranziaFlask`, `CredenzialeFotoFlask`, `FotoFlask`, `DurataFotoFlask` in
  `internal/vendite/garanzia_flask_foto.go` (la coda comune con le `/w/` è `serviFotoGaranzia` in `garanzia_foto.go`);
  `fotoGaranziaFlask`, `patternFotoGaranziaFlask` (`GET /g/{id}/foto/{nome}`) e `fotoDellaPaginaFlask` in
  `internal/web/garanzia_flask.go`, con `rispostaFotoGaranzia` comune alle `/w/`; `VerificaFotoVendita` e
  `FirmaFotoVendita` in `internal/firmeflask`. Chi decide: **lo standalone** (`PublicSaleController.legacy_photo/2` e
  `legacy_photos/2`, `read_legacy_public_photo_filename/5`, `read_legacy_public_photo/5`, `SalePhotos.read_public_filename/5`
  e `read_public_file/5`, `LegacyPublicLinks.verify_sale_photo/6` e `sign_sale_photo/4`), più D-100 e D-122 estese (F).
- **Due forme sulla stessa rotta.** Se `sig` c'è come testo (`parametroQuery`, anche vuoto: `if param(params, "sig")`)
  conta **solo** `sig`: HMAC-SHA256 con il segreto Flask su `vendite/<id>:<nome file>:<exp>` (l'id senza zeri né segno,
  il nome com'è), 32 esadecimali minuscoli, `exp ≥ adesso`, e la foto si cerca per **nome del file** originale (la prima
  nell'ordine delle posizioni se due hanno lo stesso nome, come `Enum.find/2`). Altrimenti la forma vecchia `?t=&exp=`:
  la firma della garanzia (`VerificaGaranzia`) e il nome letto come **posizione** (`allaPosizione`, come le `/w/`: «01»,
  «+1», «0» sono il rifiuto). `sig[]=…` vale come assente, quindi passa alla forma `t`, come Plug. L'id si legge come
  `Id.positive/1` (`IdFlask`); nessuna query prima che la firma sia buona. Vettore fisso nei test: vendita 4711,
  `ring.png`, exp 2000000000, segreto `synthetic-legacy-secret` → `452b22abd305edfe3ef9b04db47862c4`.
- **Condizioni:** a ogni lettura `queryFlask` della 164 (vendita per `id_flask`, fuori dal cestino, accesso storico
  acceso, revisione corrente sigillata e non revocata, nessun ripiego), in una transazione di sola lettura; solo le foto
  di quella revisione (`foto_revisioni_vendite`), mai la bozza né una revisione vecchia. La scadenza del token `/w/` non
  conta. Senza segreto ogni foto `/g/` è il rifiuto.
- **Risposte e audit come le foto `/w/` (163):** tipo dei byte **con il ripiego sul tipo della riga** (`image_type/2`,
  poi `tipoServito` della D-47), `no-store` e `no-referrer` senza `X-Robots-Tag`, limite delle foto (D-122,
  `fotoGaranziaConcessa`, lo stesso conto delle `/w/`, 600 al minuto) prima di tutto, rifiuto unico
  `RifiutoPubblico(…, rifiutoDocumento, false)`; un errore (riga d'audit, database, archivio assente) è la pagina 500
  senza byte (D-100) con la riga fissa «foto del vecchio QR non letta» e il tipo dell'errore (D-245). Le righe sono quelle dello standalone per le foto
  legacy: `sale.public_photo_viewed` (`sale_revision`, revisione servita, `{"position": N}`) o `sale.public_photo_denied`
  (`unknown`), attore `public` senza indirizzo, **con le stesse finestre** delle `/w/` (la stessa foto della stessa
  revisione dallo stesso indirizzo è una riga ogni 15 minuti, da `/w/` o da `/g/`). Il limite ai tentativi non conta le
  foto (`famigliaDiSegmenti` escludeva già `/g/<id>/foto/<nome>`).
- **Griglia della pagina `/g/` (`legacy_photos/2`):** `PaginaGaranziaFlask` legge le foto della revisione mostrata nella
  stessa transazione e le firma con scadenza **adesso + 3600 secondi** (`FotoFlask`, `ScadenzaFotoFlask`); il link è
  `/g/<id del percorso com'è>/foto/<nome>?sig=…&exp=…`, segmenti scritti come `~p` (`segmentoPhoenix`: tutto tranne
  lettere, cifre e `-._~` in `%XX`), query come Plug; nella pagina `&` diventa `&amp;`. Né `sig`, né `t`, né `exp` vanno
  in errori, query, audit o nel registro delle richieste (solo il pattern). Come lo standalone, un id del percorso con il
  segno (`/g/+4711?t=…`) apre la pagina (`Id.positive/1`) ma non dà firme (`sign_sale_photo/4` vuole solo cifre): i link
  escono `/g/%2B4711/foto/<nome>?sig=&exp=…` e le foto sono il rifiuto (`soloCifre`, `TestPaginaGaranziaFlaskFoto`).
- **D-162 (slice 167):** nella griglia, una foto il cui nome si ripete nella revisione ha il link
  `/g/<id>/foto/<posizione>?t=…&exp=…` invece di `?sig=` sul nome (sezione della slice 167).
- **Banco:** scenario HTTP `garanzia-flask-foto`: la pagina `/g/4711` (numero e forma dei link — `conteggio` di
  `/g/4711/foto/photo.jpg?sig=` e di `exp=`, `rel`, `target`, `alt`, `loading` —, non `href`/`src`, che cambiano a ogni
  giro), la foto con `sig` (GET con lunghezza e dimensioni, HEAD), la foto con `t` e posizione 1, i rifiuti (rotta nuda,
  `sig` maiuscola, `t` con il nome, `sig` col nome «1», posizione 2, `t` messa in `sig` con HEAD). Firme calcolate fuori
  col segreto sintetico del banco, scadenza nel 2100 (`TestFirmeScenarioGaranziaFlaskFoto`). `percorsoErrore` toglie la
  query anche dalle foto (`TestPercorsoErroreSenzaToken`).
- **`-race`:** `CGO_ENABLED=1 go test -race -tags nodynamic -run 'Flask' ./internal/vendite/ ./internal/web/`.

## Vendite: accesso storico dei vecchi QR dopo l'import (slice 166, VEN-31, D-161) e segreto Flask (OPS-27)

- **Chi decide:** lo standalone (`activate_imported_legacy_access/1`, `finalize_imported_revision/2`,
  `revision_photo_metadata/3` in `online_sales.ex`; trigger `sales_legacy_access_requires_seal_insert` e `_update` della
  migrazione 20260919120000). Il Go non rifà la procedura (sigillare la revisione 1 e poi accendere l'accesso): importa
  dati dove è già fatta, e controlla.
- **Nell'import (D-161, come la catena della D-146):** `controllaAccessoFlask` (`internal/importer/importa.go`, query
  `queryAccessoFlask`), dopo la copia e le chiavi esterne, nella transazione dell'import. Ogni vendita con `id_flask` e
  `accesso_flask_spento_il` vuoto deve avere la revisione **1** sigillata con le foto **uguali** a quelle della vendita:
  le stesse righe, campo per campo, di `revision_photo_metadata/3` (posizione, chiave, nome del file, tipo, byte,
  SHA-256; la data della foto no), cioè le due differenze d'insieme vuote (la posizione è unica per vendita e per
  revisione). Altrimenti una differenza bloccante per vendita con il **solo id** (`Tabella` «sales», `Colonna`
  «legacy_id»): `vendite/accesso_flask_senza_sigillo` (revisione 1 che non c'è o non sigillata) o
  `vendite/accesso_flask_foto_diverse` (sigillata, foto diverse: una in più, una in meno, un campo diverso). L'import si
  ferma come per ogni differenza: la transazione si annulla, il database nuovo non resta. Accesso spento o niente
  `id_flask`: la vendita non si guarda. Conta anche le vendite nel cestino (eccezione `motivoAccessoFlask` in
  `internal/db/filtro_cestino_test.go`), come lo standalone. Le foto di una vendita cambiano solo in bozza e la
  correzione copia quelle della revisione corrente, quindi una vendita emessa e poi corretta resta uguale alla sua
  revisione 1.
- **Nel database (migrazione 0029):** `vendite_accesso_flask_richiede_sigillo`, `BEFORE UPDATE OF id_flask,
  accesso_flask_spento_il`, è `sales_legacy_access_requires_seal_update` con i nomi del Go: rifiuta la modifica che dà o
  cambia un `id_flask`, o riaccende l'accesso, a una vendita senza revisione 1 sigillata; scatta solo sul passaggio e
  lascia a `vendite_id_flask` il rifiuto di un doppione. Niente trigger sugli INSERT (l'import scrive le vendite prima
  di revisioni e sigilli). Nessun codice del Go cambia quelle colonne: è una rete. `importer.Trigger` lo dice.
- **Non portato (differenza da guardare):** la guardia della migrazione dello standalone che rifiuta di installare il
  trigger su un database già con vendite «accese» senza sigillo. Nel Go la 0029 arriva prima del passaggio, e ogni
  import la sostituisce con `controllaAccessoFlask`.
- **`sale.legacy_linked`:** non portata, scritto nella sezione della slice 164 (scelta tecnica 6).
- **Banco:** nessun cambio. Il passo `vendita` emette la vendita sintetica nello standalone (`issue_sale` copia le foto
  della bozza nella revisione 1 con gli stessi campi e la sigilla) e poi le dà `legacy_id` 4711 con l'accesso acceso:
  il controllo la accetta; la catena lo prova a ogni giro (un import bloccato ferma la catena).
- **Prove:** `TestAccessoFlaskImportBuono`, `TestAccessoFlaskImportFermo`, `TestTriggerAccessoFlask`
  (`internal/importer/accesso_flask_test.go`): vendite fuori e dentro il cestino, corretta più volte (revisioni 2 e 3
  sigillate), impronte nel formato vero dello standalone (TEXT di 32 byte in `sale_photos` e `sale_revision_photos`,
  D-42: lo schema dice BLOB, `attach/3` passa il binario a `Repo.query` e `copy_draft_photos/4` copia con INSERT … SELECT,
  che tiene il tipo) e miste TEXT/BLOB (lo standalone non le produce, provate lo stesso): l'import le scrive BLOB in
  tutte e due, quindi il confronto è dopo la traduzione; un byte dell'impronta cambiato ferma l'import. Il confronto di `sha256` non si vede da solo nei test: il CHECK
  `chiave = lower(hex(sha256))` lo lega alla chiave, già confrontata. `TestPaginaGaranziaFlaskCorrenteEStato` (vendita con
  `id_flask` e la sola revisione 1 non sigillata) ora crea quella vendita con un INSERT, perché la UPDATE la rifiuta il
  trigger; `TestMigrazioneGiriSuUnDatabaseInUso` e `TestMigrazioniSuDatabaseVuotoEDopoIlRiavvio` contano la 0029.
- **`-race`:** `CGO_ENABLED=1 go test -race -tags nodynamic -run 'AccessoFlask' ./internal/importer/`.
- **OPS-27 (segreto Flask):** i segni sui test che già c'erano: lettura (`firmeflask.TestLeggi`: assente, permessi,
  16–4096 byte, UTF-8, link; `TestServeSegretoFlask`, `TestServeSegretoFlaskGaranzia`: senza file ogni `/g/` e
  `/stato` firmato è il rifiuto), archivio (`TestArchivioContenuto`: il segreto è **dentro** il backup, come vuole il
  destino Go) e ripristino (`TestRipristinoInCartellaNuova`: torna uguale, 0600). **OPS-27 resta in `vociDivise`**
  (`tools/copertura/copertura.go`, scelta del coordinatore, incongruenza 6 del piano T4.13) finché l'installer e il
  cutover della T5 non copiano il segreto vero e non rifiutano un valore diverso da quello installato prima di fermare
  il servizio.

## Vendite: chiusura del lato tecnico della T4.13 (slice 167, VEN-26, D-159, D-162, voci 27-30)

- **VEN-26 fuori da `vociDivise`** (`tools/copertura/copertura.go`): la parte interna è della 155, l'effetto pubblico
  delle 162 (`/w/`), 163 (foto) e 164-165 (`/g/`). I test che revocano la corrente e trovano chiusi il vecchio QR e le
  sue foto (`TestPaginaGaranziaFlaskRifiuti`, `TestFotoGaranziaFlaskRifiuti` in `internal/vendite`;
  `TestPaginaGaranziaFlaskRifiutoUnico`, `TestFotoGaranziaFlaskRifiutoUnico` in `internal/web`) hanno ora anche il segno
  VEN-26. `TestVociDiviseRestanoParziali` vuole solo OPS-27.
- **D-159, l'avviso sopra «Revoca link» della corrente** (`#revoke-current-<id>`, `pagine/vendite.html`): il testo del
  Go della riga D-159 dell'inventario, parola per parola, con le virgolette dritte di «"versione aggiornata"». Solo sulla
  revisione corrente (il numero più alto), solo al titolare: `TestRevocaModuli` con `avvisoRevocaCorrente`. Banco: il
  campo `visibile:revoke-current-1` di `vendite-revoca` (passo 2) e `modulo.avviso` di `vendite-revoca-link` non sono più
  attese, si confrontano con le righe D-159 di `bench/deviazioni.json` (`TestScenariRevocaVenditaAtteseCoerenti`,
  `TestScenariBrowserDelRepo`).
- **D-162, foto dei vecchi QR con lo stesso nome** (`fotoDellaPaginaFlask` in `internal/vendite/garanzia_flask_foto.go`
  e `internal/web/garanzia_flask.go`): quando il nome del file si ripete fra le foto della revisione servita, la foto ha
  `PerPosizione` e il link è `/g/<id>/foto/<posizione>?t=<firma della garanzia>&exp=<adesso + 3600>` (la firma
  `garanzia:<id>:<exp>` sull'id letto, la stessa scadenza degli altri link); le foto col nome unico (quelle importate dal
  Flask) restano `?sig=` sul nome. La rotta delle foto accettava già la forma `t` con la posizione (slice 165), quindi
  nessun cambio lì. Con il segno nel percorso (`/g/+4711`) nessuna firma, né `sig` né `t`, come per le altre.
  **Differenza dallo standalone (D-162):** lo standalone firma sempre sul nome e, con due `photo.jpg`, tutti i link
  mostrano la prima. Prova: `TestFotoGaranziaFlaskNomiDoppi` (due `photo.jpg` e una col nome suo: le doppie hanno `t` e
  posizioni diverse e danno byte diversi, la terza ha `sig`). Il banco non cambia: la vendita sintetica ha una foto sola.
- **Prove riassuntive (riga del piano):** `TestRifiutoUnicoDiTutteLeRotte` (`internal/web/garanzia_rifiuti_test.go`,
  VEN-27): tutte le rotte `/w/`, `/current`, foto `/w/` e della corrente, `/g/` e foto `/g/`, in ogni modo di fallire e
  poi con la vendita nel cestino, danno lo stesso rifiuto al byte (le pagine con `X-Robots-Tag`, le foto senza). Prima
  le prove c'erano rotta per rotta (161-165), ma i test `/g/` non avevano il segno VEN-27. `TestOgniLetturaPubblicaScriveLaSuaRiga`
  (VEN-32): una lettura per ognuna delle sei azioni pubbliche (`sale.public_viewed`, `sale.public_access_denied`,
  `sale.public_photo_viewed`, `sale.public_photo_denied`, `sale.legacy_public_viewed`, `sale.legacy_public_denied`), da
  `/w/`, `/current`, foto `/w/` e `/g/` e pagina `/g/`, scrive la sua riga (con l'indirizzo le pagine, senza le foto).
  Prima le righe le provavano i test delle 161-165, senza il segno VEN-32.
- **Barra finale (nota della 161):** a go-baseline Phoenix serve tutte e sei le rotte (`/w/:token`, `/current`,
  `/photos/:position`, `/current/photos/:position`, `/g/:id`, `/g/:id/foto/:filename`) anche con la barra finale e con
  le barre doppie, perché confronta `path_info`, che non ha segmenti vuoti (`attempt_limits_bypass_test.exs`: «double
  slashes and a trailing slash count as the plain path»). Il Go lo fa già per tutte le rotte con `percorsoPhoenix`
  (`faccia.go`, toglie i segmenti vuoti prima del mux): nessun cambio di codice. `TestGaranziaBarraFinale` lo tiene fermo
  per le sei rotte, buone e rifiutate, GET e HEAD: risposta uguale al byte (salvo il token CSRF mascherato), pattern nel
  registro, mai token né firma.
- **Banco, livello browser dopo `banco manuale` (voce 28):** `esegui` guarda `segnoManuale` (`browser_girato` o
  `manuale_girato`) invece del solo `browser_girato` e rifiuta l'istanza prima di lanciare qualunque cosa; il solo HTTP
  (`-senza-browser`) si può ancora fare. `browserGirato` tolta. Prova: `TestEseguiOrchestrazione/dopo_il_manuale_rifiutato`.
- **Banco, `misura_go` (voce 27):** campi di uno scenario browser che solo il Go osserva, per una misura il cui valore
  atteso non è ancora deciso: non si confrontano, il valore del Go si stampa come `MISURA go <scenario>[<vista>] <campo>`
  e non fa rosso; non possono avere attese, né essere da decidere o solo_go (`TestCampoMisuraGo`). Quando la misura è
  letta il campo diventa un'attesa (o una D) e la riga si toglie. **Dalla 167b** nessuno scenario usa più `misura_go`
  (i campi `indietro.*` sono attese della D-163); il meccanismo resta per le misure future.
- **Banco, misura della cache avanti/indietro (voce 27):** in fondo a `vendite-emetti`, solo sul Go e dopo il conto di
  `sale.issued`, `indietroDopoEmissione` (`banco.mjs`) apre un Chromium a parte **completo** (`channel: 'chromium'`,
  headless nuovo) senza `--disable-back-forward-cache` (che Playwright mette di suo), con un contesto semplice senza le
  rotte del banco; emette una vendita sua («Anello banco 167 <vista>», 2017, 120 mesi: il link scade a maggio 2029, poi
  la data va spostata), legge la scheda (`indietro.prima`), mette un segno nella pagina, va al registro e torna
  «indietro»: `indietro.cache` (`avanti/indietro` se il segno c'è ancora, `chiesta al server` se no), `indietro.link`,
  `indietro.token-pdf`, `indietro.errore` (un errore della misura non ferma lo scenario). Nella 167 tutti `misura_go`;
  **dalla 167b sono attese solo Go della D-163** (sezione sotto). Provato a
  parte nell'immagine del banco (non nel giro): la shell headless di Chromium che Playwright usa di solito non ha la
  cache avanti/indietro (`BackForwardCacheDisabledForDelegate`), il Chromium completo sì, e su una pagina di prova senza
  cookie ha ripreso dalla cache anche una pagina `no-store`.
- **Voce 29, il lucchetto delle finestre della D-160:** provato **senza ganci** nel codice di produzione (decisione del
  coordinatore nella 163) da `internal/vendite/garanzia_lucchetto_test.go`, dentro il pacchetto, in due varianti. (1) Il
  test prende lui la finestra (`righeGaranzia` o `righeFlask`) e ne tiene il lucchetto; l'apertura fatta partire intanto
  non deve finire entro 300 ms; poi il test segna la riga scritta e lascia il lucchetto, e l'apertura non scrive
  un'altra riga. (2) Il test tiene il lucchetto con la riga non scritta, fa partire otto aperture, lo lascia: una riga
  sola. **Limite (revisione della 167):** la (1) uccide la mutazione che **toglie** il lucchetto, su tutte e due le
  finestre. La mutazione che lo **lascia subito** (`defer fin.mu.Unlock()` → `fin.mu.Unlock()`) resta viva per
  `garanzia()` (`/w/`), anche con `-race` e 32 aperture, ed è uccisa per `PaginaGaranziaFlask` (`/g/`) solo con `-race`.
  La finestra da colpire è fra il `Commit` e `fin.scritta = adesso`, e l'apertura che aspetta la connessione di
  scrittura arriva al controllo sempre dopo: senza un punto d'arresto lì dentro (un gancio, escluso) nessun test la apre
  in modo certo.
- **`-race`:** `CGO_ENABLED=1 go test -race -tags nodynamic -run 'Lucchetto|Flask|Garanzia' ./internal/vendite/ ./internal/web/`.

## Vendite: la scheda ripresa dalla cache avanti/indietro (slice 167b, D-163)

- **Il problema (voce 27, misura del banco s167a):** la scheda che mostra una volta sola il riquadro «Link mostrato una
  volta:» e il token precompilato del modulo del PDF ha `Cache-Control: no-store` dalla 152, ma Chrome la riprende dalla
  cache avanti/indietro: col tasto «indietro» link e token ricomparivano (desktop e telefono).
- **D-163:** con il riquadro del link (`LinkEmesso`, che `linkEmessoDaMostrare` dà solo a una GET) la sezione della
  scheda in `vendite.html` è `<section class="vendita-scheda" data-ricarica-dal-ritorno>`. `app.js` ha un gestore di
  `pageshow`: con `event.persisted` e una pagina segnata fa `location.reload()`. Lo script sta in `app.js` (il file
  statico della testa, come gli altri gestori di `pageshow`): la CSP dello standalone non ha `script-src`.
- **Perché la ricarica è sicura:** ricarica l'indirizzo della pagina, che è la GET della scheda dopo il redirect
  dell'emissione o della correzione (`?esito=<id>`); il segno non c'è mai su una pagina ridisegnata da un POST (un
  rifiuto della correzione), dove la ricarica rimanderebbe il modulo. Il deposito del link è già consumato: la GET
  ridà la scheda senza link e con il token vuoto, e non emette né corregge niente.
- **Test:** `TestSchedaConLinkSiRicaricaDallaCacheAvantiIndietro` (VEN-13, VEN-14, VEN-19): il segno dopo l'emissione
  e dopo la correzione; non sulla bozza, sulla scheda ricaricata e sulla correzione rifiutata; il gestore in `app.js`.
  Il comportamento nel browser lo prova il banco.
- **Banco:** in `vendite-emetti` i campi `indietro.*` sono attese di `atteso_dati` (`sintetici-import`, desktop e
  telefono) e `solo_go` con la D-163, come i campi della D-117 in `domanda-foto`: lo standalone non ha la D e non fa la
  misura. Attese: `indietro.prima` «link 1, token del PDF precompilato», `indietro.cache` «chiesta al server» (il segno
  messo nella pagina sparisce con la ricarica), `indietro.link` «0», `indietro.token-pdf` «vuoto», `indietro.errore`
  «(nessuno)». `indietroDopoEmissione` dopo «indietro» aspetta al più 10 s una pagina completa senza il segno (la
  ricarica); se non arriva legge la pagina che c'è e le attese fanno rosso.
- **Limiti (revisione della 167b):** «chiesta al server» è uguale se la scheda è stata ripresa dalla cache e poi
  ricaricata e se Chrome non l'ha mai messa in quella cache: se un giorno Chrome smette di tenere le pagine `no-store`,
  le attese restano verdi senza mettere alla prova il gestore. Con `solo_go` lo standalone stampa a ogni giro 10 righe
  `NOTA standalone … (assente)` (5 campi per 2 viste), solo rumore. Le mutazioni del gestore in `app.js` le prende il
  confronto del testo nel test Go; il comportamento vero nel browser solo il banco.

## Amministrazione: operatività della home e grandezza della galleria (slice 169, ADM-03, D-164)

- **Dove:** sezione «Operatività» (`#shop-operator`) di `/settings/shop`, fra il profilo e la stima come in ShopLive, solo
  titolare. Dominio: `internal/buste/operativita.go` (`SalvaOperativita`, `ModuloOperativita`); pagina: `internal/web/negozio.go`,
  `pagine/negozio.html`. Il modulo `#operator-form` manda `POST /settings/shop/operativita` (nello standalone è l'evento
  `save_operator`, senza URL: la rotta è solo del Go, riga nella tabella dei permessi) con `operator[due_days]` (numero, `min="1"`,
  senza massimo come lo standalone), `operator[show_ready]` e `operator[show_delivered]` (il nascosto «false» e poi la casella),
  `operator[gallery_size]` (Piccole/Medie/Grandi, `S`/`M`/`L`).
- **Regole di `Settings.Operator.put/2`, copiate con le funzioni della lettura** (`indice.go`, T4.2: `giorniScadenza`,
  `galleriaDim`, una sola funzione per lettura e scrittura come `due_days/1`): giorni interi letti per intero (segno e zeri
  davanti ammessi; «7abc», spazi, virgola, vuoto → 7), portati fra 1 e 365; **un campo dei giorni che manca vale 7** (non tiene
  il salvato, diverso dalla stima); interruttore acceso solo con «true», «1» o «on» (una casella che manca è spenta); galleria
  «S», «M» o «L» esatti, altrimenti «M». Un campo scritto come lista o mappa vale come mancante. Niente si rifiuta.
- **Esito:** riuscito, 302 alla pagina con «Impostazioni di operatività salvate.»; un modulo senza la mappa `operator` è il
  catch-all «Richiesta non riconosciuta: nessuna impostazione salvata.» (come la 087 e la 102); un guasto del database
  ridisegna la pagina (200) con «Impostazioni non salvate: riprova.» e le impostazioni rilette, una riga nel registro senza i
  valori; una lettura che fallisce è la pagina d'errore (500).
- **Audit:** una riga `settings.operator_updated` su `settings/operator`, esito `ok`, dati `{"changed": [<chiavi>]}` con i
  nomi delle chiavi il cui **testo salvato** è diverso (`changed_keys/1`: «abc» e «7» si leggono uguali ma sono un cambio;
  una riga che non c'è è cambiata), mai i valori, nella stessa transazione delle quattro chiavi.
- **D-164 (Stefano, 07/12/2026):** «Operatività», «non è attivo», «Salva operatività», «Impostazioni di operatività
  salvate.» con gli accenti; lo standalone li scrive senza.
- **Test:** `internal/buste/operativita_test.go` (`TestOperativita*`), `internal/web/negozio_operativita_test.go`
  (`TestPaginaNegozioOperativita`, `TestSalvaOperativitaNegozio`, `TestOperativitaNegozio*`, anche la home che legge le
  consegnate spente), la riga in `ruoli_test.go`, la rotta in `TestRotteConGuscio`.
- **Banco:** HTTP `negozio-operativita` (la sezione letta dalle due app: testi, etichette, attributi, opzioni, valori di
  partenza: 7/accese/Medie sul vuoto, 12/consegnate spente/Medie con i dati, la semina della home) e `negozio-dipendente`
  (con ADM-03: la pagina rifiutata). **Il salvataggio non si fa in HTTP**: nello standalone è un evento LiveView, e un passo
  `solo_go` vorrebbe una D che non c'è; i valori limite li prova il browser `operativita-negozio` (solo con i dati): giorni 0
  e 366, «7abc» (campo cambiato in testo), la casella delle consegnate tolta dal modulo con il suo nascosto, «X» aggiunta
  alla tendina; alla fine **i valori di partenza rimessi** (`finally`), sei righe `settings.operator_updated` per vista.
  Le differenze di testo sono deviazioni D-164 (3 HTTP, 4 per vista nel browser).

## Amministrazione: logo e icone in lettura, app installabile (slice 170, ADM-05, ADM-07, D-165)

- **Dove:** dominio `internal/buste/immagini_negozio.go` (`LeggiImmagineNegozio`, `VersioneLogo`, `ErrImmagineGuasta`), web
  `internal/web/marchio.go` (`registraMarchio`, chiamata da tutte e due le facce: `guscio.go` e `pagina_cliente.go`, scelta
  tecnica 10 del piano T4.15). Le rotte `GET /branding/logo.jpg`, `/branding/icon-192.png`, `/branding/icon-512.png` sono
  `f.speciale`, aperte e senza sessione, fuori da `Pagina` come nello standalone (nessuna intestazione delle pagine, nemmeno
  `nosniff`), fuori dal limite dei tentativi. Righe nella tabella dei permessi tutte e tre sotto ADM-07 (la voce ADM-05 ha anche il caricamento del titolare e `TestUnaVoceUnPermesso` vuole un permesso per voce); le tre sono le
  rotte comuni delle due facce in `TestFacceConElenchiSeparati`.
- **Lettura (Branding.read/1 e verify/1):** la riga di `immagini_negozio` per tipo; i byte **solo per chiave** dall'archivio dei
  media (`media.Archivio.Leggi`: forma della chiave, file regolare senza seguire link, dimensione, SHA-256 uguale alla chiave),
  poi confrontati anche con `byte` e `sha256` della riga, a ogni richiesta. Il nome del file della riga e la query non contano:
  nessun percorso dal client. Rovinati, mancanti o buste senza archivio → **503 senza corpo e senza tipo**, con la cache di Plug
  (`max-age=0, private, must-revalidate`) e una riga `Warn` nel registro con il solo tipo; un guasto del database → 500.
- **Risposta:** il tipo salvato con il charset (`image/jpeg; charset=utf-8`, come `put_resp_content_type`), `Cache-Control:
  public, max-age=300, must-revalidate`. **Senza riga** le icone di ripiego del binario (gli stessi byte dello standalone) e, per
  il logo, **l'icona di GestRip da 192** (`image/png`): **D-165** (Stefano, 07/12/2026, risposta B), lo standalone serve
  `images/logo.svg`, il marchio di Phoenix. `VersioneLogo` = primi 12 caratteri della chiave del logo («» senza): il `?v=` della
  sezione del logo (slice 171); la barra usa l'indirizzo senza versione, come lo standalone.
- **Dove si vede il logo:** nella barra di ogni pagina interna (`pagine/base.html`, `<img src="/branding/logo.jpg" alt=""
  class="navbar-logo">` dentro il link a «/», nella barra normale prima di «GestRip» e in quella della bottega prima dei testi,
  come `layouts.ex:62-66` e `workshop_live.ex:1962`); `.navbar-logo` in `app.css`: `--navbar-logo-size` (2rem di partenza, i
  colori della barra della 172 lo metteranno nello `style`), tondo, sfondo bianco, `object-fit: contain`. Nella conversazione
  della pagina del cliente (`data-logo-url` e l'icona delle righe del negozio) al posto di `icon-192.png`: chiude il dubbio 4
  della slice 063.
- **Manifest e iOS (ADM-07):** `name` del manifest e `apple-mobile-web-app-title` dal profilo (`nomeDelNegozio`, «Negozio» senza
  profilo o con il nome vuoto). Il manifest con il profilo che non si legge è il 500 (shop_name/0 solleva); anche una pagina
  interna con il profilo che non si legge è il 500 con una riga nel registro, come lo standalone (shop_name/0 solleva
  nel layout; deciso dal coordinatore nella revisione della 170, nessuna D; `TestPaginaInternaProfiloIlleggibile`). ADM-07 resta parziale: la prova dell'app
  installata su HTTPS si fa alla T5 (domanda E del piano).
- **Test:** `internal/buste/immagini_negozio_test.go` (`TestImmagineNegozio*`: senza riga, letta, guasta con byte cambiati, file
  tolto, link, dimensione diversa, senza archivio; solo per chiave), `internal/web/marchio_test.go` (`TestImmaginiNegozioSenzaLogo`,
  `TestImmaginiNegozioDalLogo`, `TestImmaginiNegozioGuaste`, `TestBarraConIlLogo`, `TestManifestConIlNomeDelNegozio`), le
  attese della conversazione in `conversazione_test.go`, le tre rotte in `sicurezza_test.go`, `guscio_test.go` e `ruoli_test.go`.
- **Banco:** passo **`logo`** della catena (`tools/banco/logo.go`, scelta tecnica 3): nello standalone fermo, dopo i token e
  prima dei lavori spenti, un PNG inventato di 320×200 (un tondo oro e una barra blu su trasparente, generato a ogni giro) passa
  da `Branding.replace/3` con le scelte predefinite; la riga `GR_LOGO:` deve dire `centrato_sfondo` e le tre immagini; l'import
  Go deve leggere e scrivere le 3 righe (`branding_assets` → `immagini_negozio`). Le due app hanno quindi lo stesso logo con i
  dati. HTTP **`branding-lettura`** (senza accesso): logo, logo con `?v=`, icone; codice, impronta, lunghezza, dimensioni, tipo,
  cache, nessun cookie, nessun `nosniff`; con i dati il logo è 320×200 JPEG; senza dati 8 righe D-165 in `bench/deviazioni.json`
  (impronta, lunghezza, dimensioni e tipo del marchio di Phoenix contro l'icona di GestRip, passi 0 e 1). **Il 503 di un file
  rovinato non è nel banco**: un passo `solo_go` vuole una D, e il banco non ha un modo per rovinare un file di una sola app (lo
  provano i test Go). `pwa-guscio` (con ADM-07) controlla anche `name`, `short_name` e le icone del manifest («Negozio» in tutti e
  due i dati: è il nome del profilo sintetico). Browser **`barra-logo`** (`banco.mjs`, `barraLogo`): nella barra della bottega
  (`/`) e in quella di `/settings/shop` un solo logo, indirizzo, alt vuoto, link a «/», caricato davvero, 32×32, tondo, bianco,
  `contain`; con i dati anche la grandezza naturale 320×200.

## Amministrazione: caricamento del logo (slice 171, ADM-05)

- **Dove:** disegno `internal/imaging/marchio.go` (`DisegnaMarchio`, il verbo `marchio` del figlio), dominio
  `internal/buste/marchio.go` (`SostituisciLogo`, `PreferenzeLogo`, `ConMarchio`), web `internal/web/logo.go` (`POST
  /settings/logo` con `rottaConFile`, solo titolare, riga ADM-05 nella tabella dei permessi; la sezione «Logo e icone»
  `#shop-logo` dopo la stima in `pagine/negozio.html`). `serve` collega il lavoratore delle foto (`main.go`, `ConMarchio`).
- **Il corpo (BrandingController.update/2):** il limite di `Plug.Parsers`, 8 000 000 di byte contati sui contenuti delle
  parti (token e campi compresi; intestazioni e separatori hanno 64 KiB in più nel lettore): oltre è il **413**. I parametri
  come quelli di Phoenix: `modalita`, `sfondo` e `margine` nella query valgono come nel corpo, e il corpo vince
  (`Plug.Parsers` fonde i parametri del corpo sopra la query). Per ogni nome l'ultima parte (anche per il file); un file con
  il nome vuoto si scarta; `logo` come testo non è un file → «Nessun file selezionato.»; `modalita`, `sfondo` o `margine`
  mandati come file (un `%Plug.Upload{}` nello standalone) tornano al predefinito.
- **Differenza voluta, guardie del solo Go (decisione del coordinatore, 07/12/2026):** prima del file al più 16 campi di
  testo (`maxCampiTesta`) di 4 KiB l'uno (`maxCampoTesta`, di `ModuloConFile`), dal primo file in poi al più `maxParti` (16)
  parti: lo standalone non ha questi limiti, ma li supera solo una richiesta costruita a mano (la pagina manda il token, un
  file e tre campi); oltre è il 400.
- **Il disegno (`render_branding.py`, scelta tecnica 6):** file 1 byte … 8 MiB, JPEG/PNG/WebP riconosciuti dai byte, un
  fotogramma, ≤ 16 000 000 di pixel, rotazione EXIF; logo JPEG q90 alle dimensioni della sorgente piatto su bianco (oltre
  65500 px di lato è un rifiuto, `JPEG_MAX_DIMENSION` di libjpeg: l'encoder di Go arriverebbe a 65535); icone PNG 192 e
  512 nelle quattro modalità (`stira`, `crop` con il margine,
  le due `centrato` nel riquadro interno senza ingrandire); CatmullRom a righe sui colori premoltiplicati
  (`ridimensionaConAlfa`, la memoria non dipende dall'altezza). In `centrato_trasparente` l'immagine va sulla tela
  trasparente con l'alfa corretto, come `Image.alpha_composite` di Pillow (`componiAlfa`, **D-180**, slice 178): i bordi
  semitrasparenti restano quelli dell'originale, i pixel pieni restano, quelli ad alfa 0 escono (0, 0, 0, 0); lo
  standalone fa `paste` con la maschera e li scurisce (voce 38 di `domande-aperte.md`). Le icone sono
  **sempre PNG RGBA** (tipo di colore 6) anche se vengono tutte opache, come Pillow; nelle altre modalità RGB. Nel figlio: 512 MiB
  e 8 s di CPU; le immagini da 16 MP più pesanti (JPEG progressivo CMYK e 4:4:4, PNG RGBA a 16 bit) stanno sotto 1 s di CPU
  su pc-fisso (`TestMarchioNeiLimiti`).
- **La scelta:** mai rifiutata (`mode/1`, `background/1`, `margin/1`): modalità sconosciuta → `centrato_sfondo`, colore non
  `#rrggbb` → `#FFFFFF` (le maiuscole restano), margine `Float.parse` per intero, troncato, in 0-30, altrimenti 0; un numero
  oltre il massimo dei float («1e400», «2e308») è 0 come il `:error` di `Float.parse`. Le stesse regole per i valori
  salvati (`PreferenzeLogo`).
- **Differenza voluta, margine di 309 cifre senza esponente:** nello standalone `Float.parse` solleva `ArgumentError` e la
  richiesta è un 500 (domande-aperte, bug dello standalone); il Go non copia il crash e lo tratta come gli altri numeri
  fuori dai float: margine 0, il logo si carica.
- **Tutto o niente:** disegno fuori dal lucchetto; sotto `archivio.ConLucchetto` i tre file, poi una transazione con le tre
  righe di `immagini_negozio` (sostituite per tipo, nomi `logo.jpg`, `icon-192.png`, `icon-512.png`), `logo_modalita`,
  `logo_sfondo`, `logo_margine`, `branding.updated` su `branding/logo` con le tre scelte e in coda di cancellazione le chiavi
  vecchie che il logo nuovo non usa. Un guasto annulla la transazione e mette in coda le tre chiavi nuove (`queue_deletions`):
  la pulizia toglie quelle che nessuna riga usa.
- **Messaggi:** «Logo aggiornato. Le icone PWA sono state rigenerate.», «Il file deve essere un'immagine JPG, PNG o WebP (fino
  a 16 megapixel).» (ogni cosa che il figlio non dà, **anche i suoi limiti**: lo script esce con 1, la D-48 è delle foto; la
  causa va nel registro), «Logo non salvato: riprova.» (archivio o database, con una riga nel registro), «Nessun file
  selezionato.»; sempre `302` a `/settings/shop`. Solo il figlio che **non parte** (l'eseguibile manca:
  `buste.ErrLogoFiglioNonPartito`, `imaging.NonPartito`) è il **500** come `System.cmd` con `:enoent` nello standalone, senza
  scrivere niente. L'anteprima `#logo-preview` porta `?v=` con `VersioneLogo`.
- **Test:** `internal/imaging/marchio_test.go` (modalità, EXIF, rifiuti, sorgente sottile, figlio, limiti di memoria e CPU,
  16 MP nei limiti, uscita del figlio), `cmd/gestrip` `TestMarchioConIlBinarioIntero`, `internal/buste/marchio_test.go`
  (`TestLogo*`: salvato, scelte riportate, chiavi vecchie in coda, rifiuti, figlio non partito, tutto o niente con la
  pulizia), `internal/web/logo_test.go` (`TestSezioneLogo`, `TestCaricaLogo*`: anche i parametri come Phoenix, il limite
  esatto di 8 000 000 di byte, il 500 del figlio non partito). In `marchio_test.go` anche `TestMarchioLatoMassimoJPEG`,
  `TestMarchioTrasparenteSempreRGBA`, `TestMarchioComponiAlfa` e `TestComponiAlfaComePillow` (D-180: i valori di `alpha_composite` misurati con Pillow
  10.2, anche su una tela non vuota),
  `TestMarchioLogoQualita90` (le tabelle di quantizzazione di q90) e l'MPO fra i rifiuti.
- **Banco:** i passi HTTP hanno `corpo_multipart` (`tools/banco/multipart.go`): parti testo o file generati dal banco
  (`logo-inventato` PNG 300×180, `logo-ruotato` JPEG 300×180 con EXIF 6, `testo`, `vuoto`, `grande` di 8 050 000 byte). Lo
  scenario **`branding-caricamento`** gira **in fondo** (cambia il logo, che `branding-lettura` confronta byte per byte):
  sezione e modulo, due caricamenti riusciti (messaggio, scelte ricordate, tipo e dimensioni delle tre immagini: 300×180,
  poi 180×300; mai i byte), un file non immagine, uno vuoto, un modulo senza file, uno troppo grande (413).

## Amministrazione: colori della barra e grandezza del logo (slice 172, ADM-06)

- **Dove:** dominio `internal/buste/aspetto.go` (`LeggiAspetto`, `SalvaAspetto`, `Aspetto.CSS`, `Aspetto.Colorata`,
  `ErrColoriNonValidi`: `Branding.Appearance` dello standalone), pagina `internal/web/negozio.go` e `pagine/negozio.html`
  (sezione «Colori della barra» `#shop-appearance` dopo «Logo e icone», solo titolare), barra in `guscio.go`
  (`StileBarra`, `BarraColorata`) e `pagine/base.html`. Il modulo `#appearance-form` manda `POST /settings/shop/aspetto`
  (nello standalone l'evento `save_appearance`, senza URL: rotta solo del Go, riga nella tabella dei permessi) con
  `appearance[navbar_bg]`, `appearance[navbar_text]` (colori) e `appearance[navbar_logo_size]` (cursore 24-64). Chiavi di
  `impostazioni` uguali allo standalone (`navbar_bg`, `navbar_text`, `navbar_logo_size`): l'import le porta già.
- **Regole di `Appearance.put/2`:** i due colori `#RRGGBB` dopo il trim (maiuscole tenute) o niente; un colore che manca
  o scritto come lista vale non valido. Grandezza intera letta per intero dopo il trim (segno ammesso), portata in 24-64,
  altrimenti 40. Le tre chiavi e `branding.appearance_updated` su `branding/appearance` (`{"bg","size","text"}`) nella
  stessa transazione.
- **Esito:** riuscito, 302 alla pagina con «Aspetto della barra aggiornato.»; colori non validi, pagina (200) con «Colori
  non validi (formato #RRGGBB richiesto).» e i valori salvati; guasto, «Aspetto non salvato: riprova.»; modulo senza la
  mappa `appearance`, il catch-all della pagina. Una lettura che fallisce è la pagina d'errore (500), anche nella barra di
  ogni pagina interna (come `Appearance.read/0` nel layout).
- **Barra:** lo `style` di `Appearance.css/1` (`background-color`, `--navbar-text`, `--navbar-logo-size`) e la classe
  `navbar-tinted` di `tinted?/1`, fatti solo dei valori riletti con lo stesso controllo della scrittura (un valore
  importato che non è un colore o un numero si scarta); finché il titolare non sceglie, `style=""` vuoto, come LiveView
  stampa uno `style` nil (test dello standalone `shop_appearance_test.exs:223`; banco s172a, coordinatore 08/12). L'inchiostro va
  sul marchio, sul nome e sul sottotitolo della bottega, su ☰ e sulla campanella (le classi `navbar-ink` dello
  standalone), con un selettore del foglio sotto `.navbar-tinted`: il markup della barra non cambia.
- **Anteprima (scelta tecnica 7):** `app.js` aggiorna `#navbar-mockup` e l'etichetta della grandezza a ogni `input` del
  modulo, senza richieste; un valore che non si legge tiene quello salvato (`data-sfondo`, `data-testo`,
  `data-grandezza`), come `from_params/2`. Senza JavaScript niente anteprima, il salvataggio funziona.
- **Test:** `internal/buste/aspetto_test.go` (`TestAspetto*`), `internal/web/negozio_aspetto_test.go`
  (`TestPaginaNegozioAspetto`, `TestSalvaAspettoNegozio`, `TestAspettoNegozio*`, `TestAspettoBarraLettaRicontrollata`,
  `TestAspettoFoglioEScript`), la riga in `ruoli_test.go`, la rotta in `TestRotteConGuscio`;
  `tools/banco/aspetto_test.go`.
- **Banco:** HTTP `aspetto-barra` (sola lettura: sezione, attributi, anteprima, barra con `style` vuoto su `/settings/shop`,
  `/` e `/audit`). **Il salvataggio non si fa in HTTP** (evento LiveView, come la 169): i valori li prova il browser
  `colori-barra`, IN_FONDO dopo `domanda-foto` (`ULTIMI`), prima il telefono e poi il PC: anteprima (#00ff00, #000000,
  60, niente salvato), salvataggio valido, «#12345» e «red» rifiutati, grandezze 10/100/«abc» (24/64/40), di nuovo il
  valido alla fine; cinque righe `branding.appearance_updated` per vista. Finito il browser, `tools/banco/aspetto.go`
  toglie le tre chiavi dalle due app (standalone con lo script della sua immagine e Exqlite sulla chiave, Go dall'host) e
  fa girare con il livello HTTP gli scenari di `bench/dopo-browser` (`aspetto-barra-tolto`: barra con `style` vuoto), con
  l'esito in `esito-dopo.json`; un rosso rende rosso `esito.json` (`dopo_browser`, `colori-barra`).

## Password dimenticata: invio del link e avviso (slice 174, ACC-13, ACC-14)

- **Dove:** `internal/accounts/recupero.go` (`RichiestaDallaPagina` con `consegna`, `deliver/3`; `Reimposta` con `avvisa`,
  `notify_changed/2`), l'interfaccia `accounts.ConsegnaSubito` implementata da `uscita.Coda.MandaSubitoAlNegozio`
  (`internal/uscita/manda_subito.go`: `destination_for_shop/1` con `deliver_now/2`; scelta tecnica 1, `accounts` non
  importa `uscita`), cablata in `serve` da `recuperoDiServe` (`cmd/gestrip/main.go`) con `indirizzo_interno`.
- **Richiesta:** dopo i limiti e il titolare (invariati), il link `indirizzo_interno + /reset/<token>` (D-28) va prima su
  Telegram (chat del bot del negozio) e, se non va, per email (mittente dell'SMTP del negozio), **subito e mai in coda**,
  con i testi dello standalone e il nome del profilo («Negozio» senza). Preso: `canale` sulla riga del link e
  `password_reset.requested` «ok» `{"channel":…}`. Nessuno: link annullato e «failed» con
  `{"telegram":…,"email":…,"channel":"none"}` (`not_configured` o `refused`, mai le parole del provider). Un canale
  spento è «non configurato» perché passa da `Consegna` con l'interruttore (D-166); nella copia isolata non ci sono
  provider. Senza `indirizzo_interno` niente invio, link annullato e `{"address":"not_configured","channel":"none"}`
  (D-167). La pagina risponde sempre uguale e prima (`inDisparte` di `web/reset.go`).
- **Avviso:** dopo il commit di `Reimposta`, in disparte (`Recupero.disparte`), «✅ Password del titolare cambiata» sul
  canale del link (oggetto solo per l'email), con l'ora del negozio e l'IP («?» senza);
  `password_reset.notice` dell'attore «system» «ok» o «failed» `{"channel":…}`. Un link della console (D-04) non avvisa.
- **Token:** solo nel testo dato al provider. Mai nel registro delle azioni, nel database (solo l'impronta), nella coda,
  nel registro del processo (un panico del provider scrive solo il canale), negli errori (l'esito è una parola).
- **Test:** `internal/accounts/recupero_invio_test.go` (invio finto: canali, testi, esiti, D-166/D-167, avviso,
  `TestTokenDelResetMaiFuori` su tutte le tabelle e il registro), `internal/uscita/manda_subito_test.go` (Bot API finto e
  SMTP finto: chat e mittente del negozio, spento, rifiuti, panico, nessuna riga in coda),
  `cmd/gestrip/recupero_serve_test.go`, `tools/banco/tokenreset_test.go`.
- **Banco:** scenario `reset-telegram` (solo Go, `go-telegram`, D-166): richiesta, link nel bot finto sulla chat del
  negozio, pagina del link, reset con la password sintetica di sempre (gli scenari dopo accedono come prima), link speso
  (400), avviso senza link. Il token preso dal messaggio del bot è `{token_reset}`: solo nel percorso, coperto in risposte,
  differenze ed errori (`credenziali.copri`). Il Go con Telegram ha ora anche `indirizzo_interno` (lo stesso sito; cambia
  il link intero della scheda nell'avviso al negozio di `telegram-acceso`). Limiti: l'IP è nuovo per ogni scenario
  (`ipCasuale`); il tetto di 5 al giorno conta solo le righe del Go con Telegram, dove solo questo scenario chiede un link:
  un giro per istanza (il browser rifiuta un secondo giro); più di cinque `esegui -senza-browser` sulla stessa istanza in
  24 ore lo fanno scattare (serve un `banco su` nuovo).

## Documenti PDF (slice 042)

- Ogni PDF si fa con il motore `internal/pdf` (sopra `github.com/signintech/gopdf` v0.38.3, MIT; QR
  con `github.com/boombuler/barcode` v1.1.0, MIT), mai con Chromium né con un altro motore. I
  documenti stanno in `internal/stampe` (uno per file, come la ricevuta), il dominio dà i dati già
  pronti (testi, importi con `Money.label`, date) e la rotta solo i byte.
- **Misure:** millimetri, origine in alto a sinistra; il corpo dei caratteri in pt, come il CSS dello
  standalone. Il formato della pagina è quello del documento dello standalone (`paperWidth`,
  `paperHeight` di ChromicPDF); i margini sono quelli che Chromium applica davvero: se il foglio dice
  `@page { margin: 0 }` vince quello (la ricevuta parte dal bordo, misurato).
- **Font:** solo DejaVu Sans normale e grassetto incorporati (`internal/pdf/caratteri/`, file
  dell'immagine dello standalone, licenza in `caratteri/LICENSE`, impronte fissate da
  `TestFontIncorporati`). Un carattere che il font non ha esce come «�» (anche fuori dal piano di
  base: gopdf scrive solo codici a 16 bit); i caratteri di controllo non si stampano.
- **Testo:** `pdf.Casella` copia il CSS: interlinea `normal` = ascesa + discesa (0 nel campo
  `Interlinea`), `Spazi: Collassati` (HTML) o `Conservati` (pre-wrap), `SpezzaParole` per
  `overflow-wrap: anywhere`, `MaxRighe` per il taglio. `text-transform: uppercase` si scrive già in
  maiuscolo nel Go (il testo estratto di Chromium è in maiuscolo).
- **Consegna:** `Documento.Byte` passa sempre da `pdf.Controlla`, che rilegge il PDF; un errore vuol
  dire niente PDF e niente riga d'audit. La riga d'audit del documento si scrive solo dopo il PDF
  fatto (`buste.Ricevuta` riceve la funzione che lo fa). Un PDF non è un'apertura della scheda: scrive
  solo la riga della sua azione, come lo standalone (`repair.receipt_generated`), non `repair.viewed`.
- **Risposta:** `Content-Type: application/pdf` senza charset, `Cache-Control: private, no-store`,
  `Content-Disposition` con `disposizioneAllegato` (codifica di `send_download/3`, misurata),
  `Content-Length`. Una rotta di un PDF si registra con `f.rotta` (niente guscio) e va nella tabella
  dei permessi.
- **Come si prova un PDF:** con `internal/pdf/lettura` (nostro, senza dipendenze), che legge i PDF del
  motore e quelli di Chromium dello standalone: formato delle pagine (`Formato`, mm interi), righe di
  testo con posizione (mm) e corpo (pt), rettangoli pieni (per i QR), `TestoNormalizzato` (spazi
  ridotti, legature sciolte). Non legge stream xref, filtri diversi da FlateDecode né font senza
  ToUnicode: allora dà errore, non indovina. I test di dominio e di pagina confrontano le righe
  esatte; il confronto con lo standalone usa il testo normalizzato (D-24). Un PDF di Chromium dello
  standalone sui dati sintetici si può tenere come fixture in `internal/pdf/lettura/testdata/`.
- **Font e documenti con Helvetica (slice 043):** la scheda PDF dello standalone chiede Helvetica
  Neue/Helvetica/Arial e Chromium la stampa in Liberation Sans (misurato nel PDF di fab-220); il Go la
  stampa in DejaVu come gli altri documenti. Il testo estratto è lo stesso (D-24), cambiano dove va a
  capo e l'altezza delle righe: una scheda lunghissima può passare alla seconda pagina prima di quella
  di Chromium (domanda nella ricevuta della 043).
- **Spaziatura e immagini (slice 043):** `Casella.Spaziatura` è la `letter-spacing` del CSS in pt
  (conta per l'a capo e per l'allineamento); `Documento.Immagine` disegna un PNG (decodificato con la
  libreria standard e riscritto in RGBA, con la trasparenza; oltre `MaxPixelPNG` o non decodificabile
  è un errore) e `DimensioniPNG` ne legge i pixel senza decodificarlo. Per scegliere fra immagine e
  ripiego si usa `LeggiPNG` (decodifica intera), mai `DimensioniPNG`: un IHDR giusto con i dati guasti
  passa la seconda e non la prima; `ImmaginePNG` disegna il PNG già letto. Le misure di un'immagine in
  linea sono quelle del CSS: un px (1/96") per pixel.
- **Banco:** i campi `pdf:formato` e `pdf:testo` confrontano i PDF delle due app; un corpo che non è
  un PDF vale «(non un PDF)».
- **QR e posizioni nel banco (slice 043, il resto di D-24):**
  - `pdf:qr` è il contenuto dei QR di ogni pagina (« | » fra le pagine; «(nessun QR)», «(QR
    illeggibile)»), decodificato da `lettura.CodiciQR` dai rettangoli pieni: Chromium disegna l'SVG
    dello standalone come un rettangolo `re … f` per modulo scuro, il motore Go un rettangolo per
    tratto di riga. Il decodificatore è nostro (ISO/IEC 18004: formato dalle due copie, maschera,
    blocchi, modi numerico, alfanumerico, byte ed ECI), controlla che ogni blocco sia una parola di
    Reed-Solomon senza correggere niente (rettangoli esatti: un modulo diverso è un codice diverso) e
    prova anche il codice trasposto, come i telefoni: **il QR dello standalone è trasposto** (QRCode
    3.2.0 mette la riga della matrice sull'asse x) e si legge solo così. Conta il testo; il Go stampa
    il QR diritto. Attenzione: `pdf:qr` confronta **solo il testo**, quindi un QR del Go che uscisse
    specchiato il banco non lo vedrebbe; lo ferma il test di `internal/stampe` che controlla
    `!Specchiato` (`TestEtichettaContenutiEOrdine`). Anche i bit di formato non si correggono: almeno
    una delle due copie deve essere esatta.
  - `pdf:posizioni` sono le posizioni chiave dell'etichetta busta (`lettura.PosizioniEtichetta`): il
    riquadro dei moduli del QR, la riga del numero, l'inizio di «Consegna:», la casella FATTO (il
    primo riquadro di solo tratto). **Dalla slice 058** della riga del numero conta solo la y: la riga
    è centrata accanto al QR e il suo inizio dipende dal testo, che con la D-64 nelle due app è diverso
    («#5/26» e «N. 5/26»); si riconosce nelle forme «#…», «N. …» e «N.» (a capo). La data di stampa si
    riconosce come «Consegna:» o «All'artigiano:» (D-73). L'inizio della riga del numero, a testo
    uguale, lo confronta `TestEtichettaComeQuellaDiChromium`. Si confrontano **entro ±0,5 mm**, fra le app e con le attese
    (`lettura.PosizioniVicine`), mai al centesimo: Chromium arrotonda il layout ai px (pagina di 76 mm
    larga 75,86, margine di 3 mm 2,91). Una pagina nuova di etichette (le prenumerate, il foglio della
    consegna) che vuole posizioni sue le aggiunge lì, con il perché.
  - Un test in `internal/stampe` confronta il documento del Go con il PDF di Chromium della stessa
    busta salvato in `internal/pdf/lettura/testdata/` (formato, testo, QR e, per le etichette,
    posizioni): il controllo D-24 gira anche senza banco.

- **Documenti di più pagine con il piè (slice 044, report A4):** un documento che numera le pagine
  («Pagina N / M») rimanda i disegni alla fine come la scheda (`opera` con pagina e strato) e scrive il
  piè di ogni pagina dopo il corpo, quando conosce il totale: nel testo estratto di Chromium il piè di
  `displayHeaderFooter` viene dopo il corpo di ogni pagina, e nel Go deve stare nello stesso punto
  (D-24 confronta il testo nell'ordine). Una busta per pagina vuol dire una pagina nuova prima di ogni
  scheda tranne la prima; una scheda più lunga continua sulla pagina dopo e il totale la conta.
- **Parti di un documento tolte da una D-xx (slice 044):** nel banco una deviazione con `"togli"` e
  `"copie"` (solo `pdf:testo`, livello HTTP, `standalone` e `go` vuoti) copre la differenza se il testo
  dello standalone contiene la frase esattamente `copie` volte (una per scheda del passo: una nota
  uguale alla frase sarebbe una copia in più) e, tolte e normalizzati gli spazi, è esattamente quello
  del Go: il resto del testo si confronta ancora tutto, anche quello che cambia ogni giorno (le date).
  La usa D-01 (la sezione delle foto del report, «📷 FOTO Nessuna foto allegata.» su ogni scheda), un
  passo per riga di `bench/deviazioni.json`. Il test di `internal/stampe` contro la fixture di Chromium
  toglie la stessa frase.

## Parametri della query come Plug (slice 044)

- Un parametro che lo standalone legge da `conn.params` e che può arrivare come lista o mappa
  (`ids[]=`, `ids[a]=`) si legge come `Plug.Conn.Query.decode/1`, misurato nell'immagine: coppie
  separate solo da «&», «+» è uno spazio, la chiave si decodifica prima, la radice fino alla prima «[»
  e le sottochiavi divise su «][» solo se la chiave finisce con «]» (altrimenti è un'altra chiave);
  vale l'ultima assegnazione, che sostituisce anche un valore di un altro tipo. Oggi lo fa
  `idsDellaQuery` (`internal/web/report.go`); un secondo parametro così lo generalizza lì.
- Un messaggio che stampa `inspect/1` di un valore di Plug usa `valorePlug.inspect`: escape e
  limiti misurati (50 elementi, uno in meno per ogni livello e per ogni elemento prima, 50 byte di un
  testo non stampabile, 4096 caratteri), chiavi delle mappe in ordine (fino a 32 chiavi: oltre
  l'ordine di Erlang è quello dell'hash e non si copia).

## Banco: scenari che cambiano i dati (slice 047)

- Gli scenari HTTP girano nell'ordine dei nomi. Uno scenario che cambia dati letti da altri scenari
  (la firma consegna la 15/26 e azzera la firma importata della 3/26) ha `"in_fondo": true` e gira
  dopo tutti gli altri (`TestScenariInFondo`). Il livello browser gira dopo tutto il livello HTTP:
  le sue buste non devono essere quelle che uno scenario HTTP cambia.
- **Dati propri (regola dalla slice 080):** uno scenario browser **nuovo** che cambia dati (stati, consegne, artigiani
  delle buste) lavora su dati che crea lui, con nomi e codici univoci per vista (es. la busta «SINT-RIENTRO-080-desktop»
  / «-telefono» di `sessioni-rientro`), non su buste della catena scelte a mano: con l'ordine «prima tutte le viste
  del PC, poi tutte quelle del telefono» una busta «libera» per il PC può essere già cambiata (o consegnata) da una
  vista del telefono che gira prima (banco s080q: la 6/26, consegnata da `firma-riquadro` sul telefono). Le buste nuove
  si accettano nel **2025**, così stanno dopo tutte quelle del 2026 nella lista (gli altri scenari leggono la prima
  pagina) e non toccano la numerazione del 2026. **Il «trucco del 2025» vale da solo solo per il Go**, che numera con
  l'anno della data di accettazione (e non ha «N° Busta», D-64): lo standalone precompila «N° Busta» con il numero
  dell'anno in corso e lo usa com'è, quindi lo scenario scrive anche un numero del 2025 in quel campo
  (`numeroDel2025` in `banco.mjs`: 8080/25 e 8081/25 per `sessioni-rientro`, 8082/25…8085/25 per
  `storico-correzioni`, 8136/25 e 8137/25 per `cestino`; un numero nuovo per ogni scenario nuovo). Senza, nel banco s082p le buste dello standalone
  presero 52/26…69/26 e spostarono la prima pagina che `riquadro-azioni` legge sul telefono. Se lo scenario deve usare dati condivisi (un artigiano della catena),
  alla fine li rimette come li ha trovati e lo scrive nel commento d'ordine in `banco.mjs` (chi guarda quel dato e
  quando); prima di sceglierli si cerca chi li tocca anche nelle attese (`bench/browser/*.json`, `/repairs/N`), non
  solo nei numeri scritti in `banco.mjs`, dove molte buste sono variabili per vista.
- Livello browser sul telefono: un tratto col dito si fa con `Input.dispatchTouchEvent` (CDP) e
  finisce con il dito fermo prima di alzarsi (`firma` in `banco.mjs`); senza, Chromium legge il
  tratto come una spinta e il tocco dopo serve solo a fermarla, senza clic (misurato su tutte e due
  le app).
- Il PNG che il riquadro di firma produce dipende dalla larghezza del riquadro, che nelle due app non
  è la stessa (impaginazione diversa): `firma-riquadro` ne confronta il formato, il tratto, il colore
  più frequente, l'altezza, i pixel per px CSS e che i byte serviti da `firma.png` siano quelli
  mandati, mai i byte.

- **Normalizzatori (slice 050):** un passo con `"normalizza": "D-xx"` passa il corpo dello
  standalone dal normalizzatore di quella deviazione (`normalizzatori` in `tools/banco/confronto.go`)
  prima di confrontare e di guardare le attese; un campo diverso che normalizzato è uguale al Go è
  una differenza attesa («ATTESA (D-64, normalizzata)»). Serve alle deviazioni che toccano ogni busta
  di una pagina (D-64: «#21/26» dello standalone diventa il numero dell'etichetta, dalla tabella
  scritta a mano `numeriVisibiliBanco` di `tools/banco/home.go`), al posto di centinaia di righe in
  `bench/deviazioni.json`. Un campo che il Go dà uguale al valore **grezzo** dello standalone, dove
  il normalizzato è diverso, è inatteso («D-64 non applicata dal Go»). La D-xx deve essere approvata
  nell'inventario come quelle dei passi `solo_go`; un passo `solo_go` o `solo_standalone` non
  normalizza.
  Dalla slice 055a: più normalizzatori si scrivono uniti da «+» (`"D-64+D-71+D-72"`) e si applicano
  in quell'ordine, e ogni D-xx si controlla nell'inventario; per i campi del PDF (`pdf:testo`…) il
  normalizzatore passa sul **testo letto** dal PDF, non sul corpo. Una differenza che resta anche
  normalizzata porta lo standalone normalizzato, così una riga di `bench/deviazioni.json` si scrive su
  quello (la D-01 del report, con `togli`, copre il report anche sopra la D-71).
- **Ordine degli scenari della home (slice 050, 051, 052):** `home-cerca.json`, `home-contatori.json`,
  `home-dipendente.json` e `home-filtri.json` girano prima di `home.json` (ordine dei nomi: «-» viene
  prima di «.»), e contano su un messaggio non letto della 27/26 («💬 Messaggi: 1»); l'ultimo passo di
  `home` apre la 27/26 e lo segna letto, così la campanella dello standalone torna a zero prima del
  livello browser. `TestOrdineScenariHome` lo controlla: uno scenario nuovo che legge la home dopo
  `home.json` vede «Messaggi: 0». `cerca-qr.json` gira prima di tutti gli scenari della home e non
  cambia dati: le sue scansioni non aprono la scheda (niente `repair.viewed` in più, che lo scenario
  `registro` confronta) e non toccano la 27/26.
- **Campo unico della home (slice 052, D-63):** il modulo `#repair-search-form` del Go è un POST a
  `/cerca-qr` con «🔍» e «📷», lo standalone ha un GET con la sola casella (e la scansione è un evento
  LiveView). Il token del Go sta **fuori** dal modulo (`form="repair-search-form"`), così i campi
  `input@N` (i nascosti di `search_hidden/1`, poi `cerca`) sono quelli dello standalone e
  `home-filtri` li confronta ancora; metodo, azione e testo del modulo, e l'azione del cassetto (GET a
  `/cerca` nel Go, a `/` nello standalone), non si confrontano e li fissa `home-cerca` con passi
  `solo_go` D-63. Lo stesso per `GET /cerca`, `POST /cerca-qr` (scenario `cerca-qr`) e la ricerca per
  numero d'etichetta nella lista (passi `solo_go` D-64): un passo che cerca un numero da 1 a 4 cifre,
  con o senza «/AA», nello standalone è un «contiene» e nel Go no. I passi di quella forma che danno
  le stesse buste nelle due app (`home-filtri` 9 e 12, `report-filtri` 7 e 9) restano confrontati
  finché i risultati coincidono: una differenza lì vuol dire che è cambiata la semina, non il Go.
- **Il codice letto non va in un indirizzo (slice 052, D-63):** dal POST del campo unico una ricerca
  scritta che non apre una sola scheda disegna la lista nella risposta (`no-store`, nessun redirect);
  nei link della lista (paginazione, «⧉ Schede PDF») e nel campo del cassetto, che è un GET, un
  `cerca` con la forma esatta di un'etichetta (`buste.EtichettaDi`) non c'è (`parametriLink`).

- **PDF e firma con la D-64 e la D-73 (slice 058):** il normalizzatore `D-64` riconosce anche
  «Busta N/AA» (ricevuta) e «N° BUSTA N/AA» (scheda PDF) nel testo dei PDF; «#N/AA» di etichetta,
  report e pagina della firma è la forma di sempre. I passi dei PDF di `ricevuta`,
  `ricevuta-dipendente` (`D-64`), `scheda-pdf`, `report`, `report-dipendente`, `report-filtri`,
  `etichetta-scheda-dipendente` (`D-64+D-71`) ed `etichetta` (`D-64+D-73`) sono normalizzati, e le
  attese dicono «Busta N. 1/26», «N° BUSTA N. 1/26». In fondo a `ricevuta`, `etichetta` e
  `scheda-pdf` quattro passi sulle buste della semina 22/26 (0045/26), 25/26 (0045/25), 35/26 (senza
  QR) e 36/26 (codice di altro formato), e in fondo a `report` il report `ids=22,35,25,36` (con la
  sua riga D-01). Nello scenario `firma` i passi della pagina hanno `D-64` e confrontano «Firma busta
  N. 15/26 · Laboratorio» e «✍️ Consegna busta N. 15/26»; nel livello browser il titolo di
  `firma-riquadro` (`pagina.titolo`) è una riga D-64 di `bench/deviazioni.json` per vista.
- **Scheda e «Nuova riparazione» con la D-64 (slice 053):** i passi delle schede di `scheda`, `numeri`
  e `busta-etichetta` hanno `"normalizza": "D-64"` e il titolo del Go («Busta N. 1/26 · Laboratorio»,
  «Busta #0045/26 · Laboratorio»); i campi tolti o rinominati di `GET /nuova` («N° Busta», «busta #»,
  `bag_number`, «Codice QR busta» → «Etichetta (0045/26)») sono righe D-64 in
  `bench/deviazioni.json`. `busta-etichetta` è `in_fondo`: i suoi passi `solo_go` aprono la scheda
  sul solo Go (una `repair.viewed` in più), quindi deve girare dopo `registro` e `viste`, che contano
  le righe; i POST a `/nuova` hanno l'artigiano 1, che c'è solo nei dati importati, così sul database
  vuoto il modulo si ferma prima e nessun dato crea una busta.
- **Pannello delle azioni del QR (slice 054, D-70):** lo scenario HTTP `qr-pannello` (passi `solo_go`
  D-70) è `in_fondo` e gira dopo `firma` (`TestScenariInFondo`): avanza solo nel Go la 29/26
  (pronta, poi consegnata) e la 33/26 (preventivo, poi di nuovo in lavorazione), che nessuno
  scenario dopo legge; la 30/26 e la 34/26 le legge senza cambiarle. Lo scenario browser
  `pannello-qr` usa invece la 4/26 (le dà l'etichetta RIP-2026-0058 dalla modifica della scheda,
  poi il rientro dall'artigiano), la 32/26, la 34/26 e la 31/26, nelle due app; lì il confronto è
  su quello che si vede (pulsanti, frase della conferma, avviso), su dove porta l'azione e sul
  messaggio, mai sull'indirizzo della pagina della scansione (`/cerca-qr` nel Go) né sul numero del
  titolo (D-64). Nel modulo del pannello lo stato mostrato si chiama `stato_visto`: `stato` è il
  filtro della lista, che il modulo porta con gli altri.
- **Pannello del QR, regola (slice 054):** le azioni del pannello passano da `buste.AvanzaDaQR` e
  `buste.PreventivoDaQR`, che usano lo stesso cambio di stato della scheda (`passaStato` in
  `internal/buste/stati.go`): grafo, date, conservazione, lotto e audit non si duplicano. Una
  conferma nuova si scrive con il modulo e due blocchi (`data-qr-scelte` e `data-qr-conferma`, il
  secondo `hidden`): `app.js` scambia i blocchi senza passare dal server, e il server disegna la
  conferma (solo il secondo blocco, visibile) quando il modulo arriva senza `conferma=1`.

- **Lettore QR, suono e pannello sopra la lista (slice 055, RIP-H-22, RIP-H-27, RIP-H-28, D-52,
  D-70):** il lettore è in `app.js` (`lettoreQR`): jsQR si carica solo al primo tocco su 📷,
  dall'indirizzo con l'hash che `guscio.go` scrive al posto di `"__JSQR__"` (niente CDN: il negozio
  lavora anche senza internet). jsQR 1.4.0 legge da sé i QR a specchio sulla diagonale delle etichette
  dello standalone (D-52: `decode` riprova la griglia trasposta), quindi `app.js` non trasforma i
  fotogrammi. Il suono (`suonoQR`) lo decide il server: `data-qr-esito="ok|ko"` su `#qr-lookup`
  della pagina della scansione (`datiCercaQR.Esito`, `mostraQRKO` per le azioni rifiutate; assente
  per la scelta di una gemella e per la conferma disegnata dal server, che lo standalone non suona),
  e il redirect di un'azione riuscita. Sulla lista (`#repairs` nella pagina) il campo unico e i moduli
  del pannello partono con `fetch`: la pagina della scansione dà il riquadro, che va sopra la lista
  senza il suo campo unico; un redirect passa da `mostraPagina` (con la cronologia); il codice non va
  mai nell'indirizzo (`TestScriptDelPannelloSopraLaLista`). Senza JavaScript resta il POST della 052.
  Una regola nuova del pannello va provata anche con il riquadro dentro la lista: gli ascoltatori sono
  delegati dal documento e quello del doppio invio (054) deve restare prima di quello del `fetch`.
- **Pistola, fotocamera assente e due fotocamere (slice 059):** lo scenario browser `lettore-qr` ha tre
  prove in più, ognuna nel suo Chromium (`argomentiFotocamera` in `banco.mjs`): `vuota` (la fotocamera
  finta di Chromium senza file, un disegno senza QR) per la **pistola** sulla home: il tocco su 📷 e
  «Chiudi» sbloccano l'audio, poi il codice scritto con Invio nel campo unico del Go o in «Cerca per QR
  busta» dello standalone; `nessuna` (nessuna opzione: `getUserMedia` dà «Requested device not found»)
  per il 📷 di «Etichetta» su «Nuova riparazione», con «Chiudi» e con Esc; `due`
  (`--use-fake-device-for-media-stream=device-count=2`, le fotocamere `fake_device_0` e
  `fake_device_1`) per «🔄 Cambia fotocamera» avanti e indietro, la scelta ricordata e la fotocamera
  spenta alla chiusura. I campi solo del Go (`solo_go`): il nome scritto nella pistola, che lo
  standalone suona come un QR sconosciuto (D-63), e il cursore nel campo dopo una fotocamera assente.
- **Fotocamera finta del banco (slice 055):** lo scenario browser `lettore-qr` gira dopo gli altri,
  con un Chromium per fotocamera (`--use-fake-device-for-media-stream`,
  `--use-fake-ui-for-media-stream`, senza il quale il Chromium senza finestra risponde «Not
  supported», e `--use-file-for-fake-video-capture`). I tre video Y4M (`diritto`, `trasposto`,
  `etichetta`) li scrive `banco esegui` in `fotocamere/` dell'istanza (`tools/banco/fotocamera.go`),
  montata in sola lettura in `/banco/fotocamere`: il QR di `RIP-2026-0056` (la 37/26 consegnata dei
  dati importati) diritto e trasposto, e il QR dell'etichetta 5 di Chromium dello standalone
  (`internal/pdf/lettura/testdata/chromium-etichetta-5.pdf`, opzione `-etichetta-qr`), ridisegnato
  dai suoi rettangoli. Il suono si osserva dagli oscillatori Web Audio e da `navigator.vibrate`. Lo
  scenario legge e non cambia niente: la 37/26 e le gemelle 5/26 e 10/26 (SINT-QR-0005) restano come
  sono per `pannello-qr` e gli altri. **Tranne la prova `scanner` (slice 079)**, l'ultima, che cambia i dati
  apposta: con `consegna.y4m` (2,5 s di bianco, poi la 26/26, `RIP-2026-0047`, e `SINT-NIENTE-079` di nessuna
  busta, 320×240, 160 fotogrammi) apre una sessione dell'artigiano 1 sul PC, aggiunge la 26/26 e la toglie; sul telefono riprende la
  stessa sessione, aggiunge la 26/26 e conferma. Dopo non gira niente sulla stessa app. **La prova `scansione` (slice 090, ORE-07)** cambia i dati con `lotto.y4m` (la
  stessa sequenza, con il QR di `SINT-LOTTO-090`): crea l'oreficeria «Zz Banco 090» e una sua busta pronta del 2025 con quel QR,
  apre il suo lotto e la scansiona; sul PC «Rimuovi» la rimette fra le candidate, sul telefono resta nel lotto. Gli script che `banco.mjs`
  mette nelle pagine sono stringhe template: ogni barra rovescia va scritta doppia (`\\s`), altrimenti sparisce
  (banco s079p: le righe di stato arrivavano senza le «s»); lo controlla `TestScriptDellePagineSenzaEscapePersi`.
- **Azioni del riquadro della lista (slice 056, RIP-H-14, 15, 16, 20):** nel livello HTTP la home
  (`home` passo 2, `home-contatori` passi 2 e 6, `home-filtri` passi 3 e 22) confronta il markup che
  le due app disegnano già alla prima GET: «✓ Pronta» e «✓ Consegnata» (testo, `title`, la frase di
  `data-confirm`), il 📌 (`aria-label`, `title`), il menu dello stato (`name`, `aria-label`,
  `disabled`, i valori e la scelta delle opzioni) e `#list-return` (`data-path`). La conferma e
  l'`aria-label` del menu portano il numero interpolato («Segnare la busta 32/26 come consegnata?»,
  «Stato 22/26»): il normalizzatore D-64 li riconosce come «Apri busta …». Le azioni vere le fa lo
  scenario browser `riquadro-azioni` nelle due app (nello standalone sono eventi LiveView, senza
  HTTP): menu sulla 36/26 e 28/26 (rimesse in lavorazione alla fine), 📌 sulla 35/26 e 33/26 (tolto
  alla fine), «✓ Pronta» e «✓ Consegnata» sulla 22/26 e 23/26, che restano consegnate; nessuna è
  di un altro scenario browser. Lì la frase della conferma ha il numero scritto «N» (la D-64 la
  confronta il livello HTTP). Il `data-path` di `#list-return` si confronta solo su liste con
  parametri validi: lo standalone scrive i parametri dell'indirizzo come sono (anche «p=99» o
  «stato=boh»), il Go quelli dei filtri letti, in ordine di nome come Plug.
- **Moduli del riquadro e JavaScript (slice 056):** i moduli `data-azione-lista` di `home.html`
  portano il campo `lista` (la query della lista di adesso, `ritornoLista`); il server non la segue
  com'è, la rilegge con `buste.LeggiFiltri` e ne riscrive l'indirizzo (`listaDelModulo`). Con
  JavaScript `app.js` li manda con `fetch` e mette la risposta al posto della pagina con lo stesso
  scorrimento (`mostraPagina(…, true)`), con il messaggio fisso in cima (`flash-sospesa`); il menu
  parte all'evento `change` (`requestSubmit`) e il pulsante «Cambia» (`data-solo-senza-js`) si
  nasconde. Un elemento solo per chi non ha JavaScript si segna `data-solo-senza-js`, mai con
  `<noscript>`: le pagine cambiate senza ricaricare passano da `DOMParser`, che lo leggerebbe come
  HTML normale.
- **Galleria della home (slice 057, RIP-H-13):** lo scenario HTTP `home-galleria` (prima di `home`,
  `TestOrdineScenariHome`; legge e non apre schede) confronta, con il normalizzatore D-64, le celle
  di ogni busta (link della foto e della scheda, `alt`, `loading`, «+N», i dati), il riassunto, il
  messaggio della galleria vuota, le linguette e `vista=galleria` nei link, nei campi nascosti, in
  `#list-return` e nei redirect di `GET /cerca`. Il `src` delle miniature non si confronta: il
  gettone è diverso nelle due app. D-64 riconosce anche il testo alternativo «Foto N/AA»
  (`reNumeroStandalone`). Lo scenario browser `galleria-home` apre la galleria nelle due app, guarda
  che le miniature abbiano il gettone e arrivino (nessuna risposta 4xx o 5xx), apre il visualizzatore
  dalla foto, torna con «← Indietro» e passa fra le linguette; legge e non cambia niente.
- **Gettone della galleria (slice 057):** la galleria (`internal/web/galleria.go`) scrive una riga
  `repair.staff_gallery_viewed` per visita con gli id delle foto della pagina (`buste.RegistraGalleria`,
  in autocommit come le altre letture), e solo se la riga c'è firma ogni miniatura con il gettone di
  `foto.go` (utente, busta, foto, inizio del giorno UTC). Senza riga la pagina si mostra senza gettoni.
  Lo standalone riscrive la riga solo quando cambiano le foto o il giorno durante la vita del socket
  LiveView; il Go non ha socket e ne scrive una per visita, come `repair.index_viewed` (D-68).

- **«Salva e avverti» e avviso dal pannello (slice 068):** lo scenario browser `salva-avverti`, nelle due app,
  sulla 40/26 (10000/25, di nessun altro scenario): pronta dal menu, il modulo con i due pulsanti, un rifiuto
  (descrizione vuota, `noValidate`) senza popup, poi il prezzo con «📲 Salva e avverti cliente»: sul PC il popup e
  «Annulla», sul telefono «Invia» con un testo senza link e «Azzera l'avviso»; alla fine la busta torna in
  lavorazione e le righe del registro si contano. In `pannello-qr` (telefono) «✅ Valutata» della 34/26 ora
  registra l'avviso: lo scenario salva prima, nelle due app, un testo «Pronta — Compro oro» senza `{link}` (il Go
  del banco non ha `indirizzo_pubblico`) e lo ripristina alla fine; legge `#qr-opening` e il link wa.me, lo
  tocca (catturato, mai aperto) e conta `ready_notice.sent`.
- **Testi e invii registrati (slice 067):** gli scenari HTTP `testi` (titolare, confronta tutta la pagina:
  sezioni, titoli, segnaposto, caselle con le righe, anteprime, conferma) e `testi-dipendente` (302 a `/`)
  leggono e basta. Lo scenario browser `testi-invii`, nelle due app: sul desktop un testo di `wa_pronta`
  rifiutato, uno salvato e «Ripristina predefinito» (il testo torna quello di prima per `whatsapp`, che gira
  dopo); sulle due viste un messaggio senza link dal popup della 24/26 (0046/26, di nessun altro scenario),
  la lista «📨 Invii registrati» e «Togli dalla lista» con la conferma, contando le righe del registro.
- **Provider di invio (slice 069b):** gli scenari HTTP `provider` (titolare: titolo, frase, riquadro della posta,
  «Non configurato», etichette, nomi, valori e segnaposto dei campi, le tre sicurezze, «✉ Invia messaggio di prova»,
  la coda vuota con i conteggi) e `provider-dipendente` (302 a `/`) leggono e basta. Lo scenario browser
  `provider-posta`, nelle due app, sul desktop: due salvataggi rifiutati (gli errori del changeset sotto i campi,
  letti con `p.text-error, p.field-error` del `div` che contiene il campo, i valori mandati, la password vuota),
  uno valido («Provider salvato.», «Configurato», il segnaposto della password, la password mai nella pagina),
  «Cancella le credenziali salvate», poi la configurazione **rimessa vuota** (come all'inizio: «Non configurato»,
  porta 587) e «✉ Invia messaggio di prova» senza configurazione (niente accodato); conta
  `outgoing.provider_configured` (3) e `outgoing.queued` (0). Solo server `.invalid` e mai una prova con la
  posta configurata: nessuna connessione verso fuori, in nessuna delle due app. La password finta è
  `PAROLA_BANCO`, scritta a pezzi (gitleaks). L'interruttore e la revisione delle email in coda (D-03, D-27) sono
  solo del Go e li provano i test Go. Dalla 069c la prova con la posta configurata parte subito (nel Go) e
  aprirebbe una connessione: il banco continua a non farla mai.
- **Popup WhatsApp (slice 066):** lo scenario HTTP `avvisi-whatsapp` (`in_fondo`, prima di `firma`, legge e basta) confronta il 📲
  della lista (`aria-label` con il numero, che il normalizzatore D-64 riconosce anche in «Avvisa per la
  busta N/AA»), «📲 Avvisa cliente|oreficeria» e il riquadro `#repair-notice` della scheda. Lo scenario
  browser `whatsapp` fa il resto nelle due app: popup dalla lista (25/26) e dalla scheda (2/26
  dell'oreficeria, 39/26), «Annulla», Esc, «Invia» con il ritorno alla lista con i filtri (D-74), dopo
  «Rispondi», avviso di ritiro e «Azzera l'avviso»; il contesto annota gli indirizzi `wa.me` e li
  interrompe (`ctx.waMe`), mai raggiunti. Nei testi il numero della busta si scrive «N» (D-64), il link
  «<link>», le date «<data>»; le righe del registro si contano prima e dopo.
- **Link storici /stato (slice 064):** il banco dà alle due app lo stesso segreto Flask **sintetico**
  (`segretoFlaskBanco` in `tools/banco/storica.go`, chiaramente finto): allo standalone con
  `LEGACY_WARRANTY_SECRET_FILE` (file `legacy_warranty_secret` dei segreti dell'istanza), al Go in
  `go-data/secrets/segreto_flask`. Il Caddy manda alla faccia pubblica del Go `/r/*`, `/stato/*`,
  `/foto/*` e `/thumb/*` (dalla 065 anche `/m/*` e `/privacy`, dalla 084 `/artigiano/*`, dalla 092 `/lotto/*`). Dalla 084 il
  `secret_key_base` dello standalone del banco è fisso e sintetico (`segretoStandaloneBanco`), dato anche al Go in
  `go-data/secrets/segreto_standalone`; `{phoenix_artigiano:<id>:<secondi fa>}` nel percorso di un passo è il
  Phoenix.Token dell'artigiano firmato a ogni richiesta (scenario `pagina-artigiano`). Il passo `token` dà il codice breve `SINT-4` alla 4/26 (aperta, diretta) e
  `SINT-3` alla 3/26 (revocata dal passo del link), tutte e due della cattura (la scheda non cambia).
  Gli scenari `pagina-storica-rifiuti` (rifiuti, 410, foto, conteggi del registro) e `pagina-storica`
  (pagine, zeri nel numero, poll, messaggio, B2B, consegnata) hanno le firme calcolate con quel segreto
  e la scadenza fissa 4102444800 (`TestFirmeScenariStorici` le ricontrolla); ognuno resta sotto i 10
  404 di `/stato` del suo indirizzo. La 1/26, l'unica diretta con foto, ha il link storico revocato dal
  passo del link: la foto servita con la firma giusta la provano i test Go; il banco prova i rifiuti e,
  dal registro, che la firma giusta di una foto della 2/26 (B2B) arrivi fino alla riga `denied`. I
  messaggi vanno sulla 27/26 (già al limite di 10 all'ora dopo `pagina-cliente-conversazione`: il banco
  confronta il rifiuto del limite). Il passo `solo_go` D-77 (firma di Flask su «04/26» per la busta
  «4/26») è l'ultimo, dopo i conteggi del registro.

## Banco: lavori automatici spenti nello standalone (slice 100)

Il banco confronta le due app a ogni giro, e lo scheduler dei job dello standalone (`GestripStandalone.Jobs.Scheduler`,
al tag `go-baseline`) gira per conto suo ogni minuto. Senza canali, ogni lavoro acceso che ha raggiunto la sua ora
(ritardi 09:00, solleciti 10:00; il briefing è spento di suo) scrive una riga «Saltato» in `job_runs` e una riga di audit
(`Jobs.run/3`, fino a tre tentativi al giorno, solo dopo l'ora del lavoro). **Scopo dello spegnimento: togliere le righe
«Saltato» e l'audit che dipendono dall'ora del giro, per un confronto più stabile. Non è il rimedio della nota 8** di
`docs/domande-aperte.md` (i «Database busy» e «database is locked» a caso): quattro comparse su nove cadono prima delle
09:00, quando lo scheduler non scrive; la causa resta aperta.

- **Come si spegne, e perché così.** Spegnendo i **lavori** nei dati: con `jobs.<lavoro>_enabled` a «0» `Jobs.due?/2`
  risponde no alla prima domanda (`Config.enabled?/2`) e il giro non scrive niente; restano le letture del tick, ogni
  minuto. È lo stesso gesto della casella «Attivo» della pagina e non tocca file generati della release. Esiste anche
  una via per fermare l'intero scheduler (misurata sulla fab-225): montare in sola lettura una copia di
  `releases/0.1.0/sys.config` con `tick_interval_ms` a `nil` e `RELEASE_SYS_CONFIG=/run/syscfg/sys`.
- **Il passo** `lavori` (`tools/banco/lavori.go`, `lavoriSpentiStandalone`): ultimo della catena dello standalone, prima
  della copia del database, con le funzioni dello standalone (`Settings.put/3` per `jobs.overdue_enabled`,
  `jobs.chases_enabled`, `jobs.briefing_enabled` a «0») e un controllo (`Config.get/0` dice spento per i tre,
  `Jobs.due?/2` falso); senza rete come gli altri passi, riga `GR_LAVORI:ok`, container `grgo-<nome>-lavori` tolto da
  `banco giu`. Cambia solo `banco su` con `-dati sintetici-import`.
- **Il Go riceve le stesse impostazioni con l'import** (le `jobs.*_enabled` non sono tra le chiavi solo Go): le tre
  caselle «Attivo» di `/settings/promemoria` sono spente nelle due app e il confronto non ha differenze. Il **Go con
  Telegram** invece, nella sua copia, **riaccende ritardi e solleciti** (`seminaTelegramGo`): `telegram-promemoria`
  li esegue a mano e aspetta «Job eseguito.»; il briefing resta spento come prima.
- **Non toglie** gli altri processi periodici dello standalone: `Outgoing.Dispatcher` (30 s), `MediaCleanup` (60 s;
  alla partenza e una volta al giorno la ritenzione delle foto) e `TelegramPoller`. Se la nota 8 si ripresenta con i
  lavori spenti, il sospetto passa a loro; le comparse vanno confrontate con l'ora di quei giri.

## Banco browser: il registro letto a pagina pronta (slice 165b, nota 8)

Opzione B della proposta sulla nota 8 (Stefano, 06/12/2026). Lo standalone, aprendo `/audit`, fa `AuditLog.load` in una
transazione `:immediate` (conta il registro e scrive `audit.viewed`), una volta per la pagina HTTP e una per la
connessione LiveView. `contaRegistro` di `tools/banco/browser/banco.mjs` leggeva `#audit-total` e cambiava pagina
pochi millisecondi dopo, prima del collegamento: la transazione interrotta teneva il permesso di scrittura fino al
`busy_timeout` (5 s) e la richiesta successiva prendeva un 500 «database is locked»/«Database busy».

- **Cosa cambia:** dopo `page.goto` di `/audit?action=…` `contaRegistro` chiama `pronta(page, app)` (standalone:
  `.phx-connected`; Go: `load`, che `page.goto` ha già aspettato) e solo dopo legge il totale. L'app la ricava
  dall'origine (`APP_DELL_ORIGINE`, riempita da `main`, Go con l'indirizzo pubblico compreso). Scenari JSON, copia e
  configurazione dello standalone e confronto non cambiano; il numero letto è lo stesso.
- **Misura:** a fine giro il container del browser stampa, prima di «osservazioni scritte», la riga
  `contaRegistro: standalone N chiamate, X s di attesa; go N chiamate, Y s di attesa` (solo il tempo dentro la nuova
  attesa). Non entra in `browser.json` né nell'esito confrontato.
- **Come si vede se funziona:** giri delle slice normali senza «locked/busy» nel log dello standalone; se restano cadute
  senza un `/audit` vicino, la causa è un'altra.
- Test: `TestContaRegistroAspettaLaPagina` (`tools/banco/browser_test.go`, controllo statico del sorgente).

## Banco con il canale Telegram acceso (slice 074b)

Lo standalone del banco non ha il bot e la sua immagine non cambia: il flusso Telegram con il canale acceso si prova
**solo sul Go**, su un secondo Go dell'istanza. Codice in `tools/banco/gotelegram.go` (istanza), `botfinto.go` (bot
finto), `esegui.go` e `confronto.go` (scenari).

- **Cosa crea `banco su -dati sintetici-import`** (senza `-dati` niente di questo):
  - `grgo-<nome>-bot`: il **bot finto**, `banco bot-finto -ascolta :8081` dal binario del banco che fa `su`
    (`os.Executable`, montato in sola lettura; deve essere statico come gli altri), alias `bot.invalid` sulla rete
    interna. Nessuna porta sull'host, nessuna rete esterna. **`banco su` mai con `go run`:** il binario di
    `go run` è temporaneo e sparisce, e il bot finto gira proprio da lì; si usa sempre il `banco` compilato;
  - `grgo-<nome>-gotg`: il **Go con Telegram**, sullo stesso binario del Go del confronto, con i dati in
    `go-telegram-data/` dell'istanza: una copia di `go-data/` fatta subito dopo l'import, prima di avviare qualunque
    container. Nella copia `su` accende Telegram con le funzioni della pagina dei provider (`SalvaTelegram`,
    `ImpostaNotificheClienti`, `ImpostaTelegram`, attore `console`): token `4242:banco-finto-SINTETICO`, chat del
    negozio `-4242000`, «Notifiche Telegram ai clienti» e «Invio Telegram» accesi (rifiutato con un messaggio Telegram
    in coda: D-27), più il nome del bot `BancoSinteticoBot`, che la prova di getMe salverebbe, e (dalla slice 100) ritardi
    e solleciti riaccesi, perché i dati del banco hanno i lavori spenti. Ambiente
    `TELEGRAM_API_ENDPOINT=http://bot.invalid:8081`, configurazione `go-telegram.conf` dell'istanza con
    `indirizzo_pubblico = https://go-telegram.invalid:8443`, lo stesso segreto Flask sintetico;
  - nel Caddy il sito `https://go-telegram.invalid:8443` (stesse facce del Go del confronto) e il suo alias.
  `runtime.json` porta `go_telegram` e `bot`; `banco esegui` li legge, li aspetta con `attendi` e li passa a
  `confronta` con `-go-telegram` e `-bot`. `banco giu` toglie anche `-bot` e `-gotg`; i dati sono nella cartella
  dell'istanza. Il Go del confronto non cambia (Telegram spento) e gli scenari di sempre nemmeno.
- **Bot finto** (`botfinto.go`): `getMe`, `sendMessage` e `answerCallbackQuery` (registrati: solo il corpo, mai il
  token), `getUpdates` con la coda come Telegram (un aggiornamento resta finché una richiesta porta un offset dopo di
  lui; nessuna lettura lunga). Un token diverso da quello seminato è 401. Rotte di prova: `POST /_prova/aggiornamenti`
  (`{"comando":"start","token":…}`, `{"comando":"si"|"no"}` = il pulsante del consenso dell'ultimo benvenuto
  mandato, `{"comando":"stop"}`, dalla 075 `{"comando":"rispondi","testo":…}` = «Rispondi» all'ultima notifica con un
  link mandata al cliente), `GET /_prova/mandati[?metodo=…][&chat=…][&indice=N]` (`in_attesa`, `totale`, `ultimo`),
  `GET /_prova/salute`. Il cliente sintetico è la chat privata `4242001`.
- **Scenari** con `"istanza": "go-telegram"` (`bench/scenari/telegram-acceso.json`): girano tutti sul Go con
  Telegram (il loro cookie jar) e mai sulle due app; vogliono `prova_con` e solo passi `solo_go`; con dati che non
  li provano non girano (non provati), e senza `-go-telegram`/`-bot` sono un errore. Due cose nuove dei passi:
  - **passo «bot»** (`"bot": true`, solo lì, con `solo_go` e le attese): va al bot finto su `/_prova/…`; nel corpo
    `{start}` è il token del redirect a `https://t.me/…?start=` della risposta di prima del Go; non cambia né la
    pagina di prima né il token CSRF del Go. `"attendi": N` (solo su una GET «bot», al più 120 s) rifà la richiesta
    ogni mezzo secondo finché le attese tornano: il Go legge il bot e gira la coda (30 s) per conto suo;
  - nel corpo di un passo `solo_go`, `{campo:<nome>}` è il campo nascosto `<input name="<nome>" type="hidden" …>`
    della pagina di prima del Go (il gettone `notifica` del popup Telegram); se manca è un errore;
  - il campo **`json:<percorso>`** (in ogni passo) legge un valore di un corpo JSON: chiavi separate da «.», un
    numero è l'indice di una lista (`json:ultimo.reply_markup.inline_keyboard.0.0.url`).
- **Il flusso** di `telegram-acceso` (busta 23/26, del cliente diretto, in lavorazione, link `/r/` del banco):
  riquadro «Vuoi essere avvisato…», «Attiva su Telegram» (302 a t.me), `/start` nel bot, benvenuto con i due
  pulsanti, ancora «Vuoi essere avvisato…» (consenso non dato), «Sì», «✅ Notifiche attive…» e
  `answerCallbackQuery`, riquadro «Notifiche Telegram attive», login, scheda, «pronta», popup (titolo, numero,
  anteprima, pulsante), «Invia», «📲 Notifica Telegram accodata per il cliente», `sendMessage` della coda alla chat
  del cliente con testo HTML, `parse_mode` e il pulsante su `https://go-telegram.invalid:8443/r/<token>`; dalla 075 la
  risposta del negozio dalla scheda («Risposta inviata. 📲 Notifica Telegram accodata per il cliente», l'avviso CLI-48),
  «Rispondi» del cliente a quell'avviso, «✅ Messaggio inviato al negozio.» con `reply_parameters`, l'avviso alla chat
  del negozio `-4242000` (CLI-13) e le due righe nella scheda; poi `/stop`,
  «🔕 Notifiche disattivate…», riquadro di nuovo «Vuoi essere avvisato…». Il D dei passi è la D-03 (il canale
  acceso è l'interruttore solo del Go).

## Schermate del manuale (slice 049)

Le schermate di `docs/manuale/img/` non si fanno a mano: le rifà il banco, sul solo Go, con i dati
sintetici, nelle due viste del livello browser (desktop 1440×1000, telefono 390×844 a 2 pixel per px).

    B=to-be-deleted-after-use/<cartella>/bin      # gestrip e banco compilati come per il banco
    sg docker -c "$B/banco su -nome man -immagine gestrip-standalone:fab-225 -gestrip $B/gestrip -dati sintetici-import"
    sg docker -c "$B/banco manuale -nome man"     # scrive i PNG in docs/manuale/img
    sg docker -c "$B/banco giu -nome man"

- **Elenco dichiarativo:** `bench/manuale/schermate.json`, una voce per PNG: `file` (nome stabile
  `NN-nome-desktop.png` o `NN-nome-telefono.png`, con NN il capitolo), `vista`, `ricetta`, `busta`
  (se la ricetta ne vuole una), `elemento` (selettore CSS: il ritaglio contiene tutti gli elementi che trova, per esempio `.flash-info, main`; senza, la finestra intera) e
  `descrizione`. `banco` lo legge in modo stretto (`leggiSchermate`); `TestSchermateDelRepo` vuole
  ogni ricetta presente nello script.
- **Script:** `tools/banco/browser/manuale.mjs`, montato al posto di `banco.mjs` nella stessa immagine
  `grgo-banco-browser` (niente immagine nuova: l'impronta non cambia). Container `grgo-<nome>-manuale`
  con le protezioni del livello browser, solo gli indirizzi dei due Go (sotto), solo l'accesso del titolare
  sintetico; scrive solo in `esito/manuale` dell'istanza. Ogni voce gira in un contesto nuovo (login
  compreso), nell'ordine dell'elenco: l'ordine conta, perché alcune ricette cambiano i dati (sceglie le
  code finte in «Stampanti», crea una busta con le foto, carica tre foto sulla 5/26, manda un foglio
  di etichette alla coda finta, firma la 6/26, butta nel cestino una busta nuova del manuale per il capitolo 12). Le
  foto sono disegni generati nello script.
- **Vendite (capitolo 13, slice 160):** le ricette in `SUL_GO_CON_INDIRIZZO` di `manuale.mjs` girano sul Go con
  l'indirizzo pubblico (il Go con Telegram della 074b, `GO_TELEGRAM_URL`, che `banco manuale` passa al container): il
  Go del confronto non ha `indirizzo_pubblico` e per la D-145 non emette. Una vendita del manuale fa tutto il giro, una
  ricetta dopo l'altra (bozza con due foto, emissione, chiusura con «Reso», cestino), quindi l'ordine delle voci `13-`
  conta. Il link «mostrato una volta» si riscrive con indirizzo e token inventati prima della foto: il token vero
  cambia a ogni giro e non va in un'immagine.
- **Cosa vede l'acquirente (capitolo 13, slice 168):** le ricette `garanzia-*` fotografano la pagina pubblica `/w/…` sul
  Go con l'indirizzo pubblico, dopo `vendite-cestino` (registro e cestino delle figure 13.1 e 13.10 non vedono le loro
  vendite): una vendita del 15/03/2026 emessa e corretta (verde fino al 15/03/2028, «Versione sostituita» sulla
  Revisione 1, poi chiusa con «Reso» per la rossa), una del 10/01/2025 con 12 mesi per la gialla (il link scade il
  10/01/2028: da lì la data va spostata) e il rifiuto dal link della vendita del manuale nel cestino. I token si leggono
  dal link mostrato una volta e restano nello script; nei messaggi d'errore `/w/<token>`.
- **Amministrazione (capitolo 14, slice 177):** `utenti-invito` e `invito-pagina` girano sul Go con l'indirizzo pubblico,
  l'unico del banco con `indirizzo_interno` (senza, il Go non crea il link d'invito): il link «mostrato una volta» si
  riscrive con un indirizzo e un token inventati, il token vero resta nello script per aprire «Scegli la tua password»;
  l'email del titolare sintetico (con il nome dell'istanza) si scrive fissa. Le ricette che cambiano il Go del confronto
  stanno in fondo all'elenco, dopo tutte le altre: `negozio-logo` (carica un logo inventato), `negozio-colori` (salva i
  colori della barra), `barra-telefono` (li fotografa) e, per ultima, `sessioni-terminate` (chiude tutte le sessioni).
  Nei messaggi d'errore `/invito/<token>` e `/reset/<token>`.
- **Busta, scheda, messaggi e artigiani (capitoli 01, 02, 07, 08, slice 194):** 23 voci fra `barra-telefono` e
  `sessioni-terminate`, che resta l'ultima: aprire la 9/26 o la 23/26 segna lette le loro notifiche e cambierebbe la
  campanella della figura 14.12, e tutte le figure nuove sono ritagli senza la barra (dopo `negozio-colori`). Aiuti nuovi:
  `compilaNuova` (scrive «Nuova riparazione» senza salvare; `bustaNuova` ora la usa e accetta telefono, note, preventivo,
  consegna e un codice scelto), `apriDaCodice` (la scheda dal codice dell'etichetta) e `fissaGiorni`, che sposta sul
  giorno fisso le date a ±60 giorni dal giro (gg/mm/aaaa, aaaa-mm-gg, anche nei campi data) tenendo le distanze e lascia
  com'erano quelle fisse dei dati sintetici (06/01/2026); i giorni dei solleciti si contano dallo stesso giorno fisso.
  Gli avvisi di «Genera busta» non salvano; `nuova-senza-foto` manda il POST senza il `senza_foto` del contesto (rotta
  della pagina, che viene prima). Sul Go con l'indirizzo pubblico (`SUL_GO_CON_INDIRIZZO`) la busta del manuale
  0145/26 si salva una volta (`nuova-salvata`, il link si riscrive con `LINK_CLIENTE`, il token resta nello script) e
  le ricette 07 la portano in «Preventivo» per l'avviso WhatsApp e la pagina del cliente; provider e promemoria si
  fotografano lì perché Telegram è acceso. La pagina dell'artigiano usa il vecchio link firmato della 4/26 dei dati
  sintetici. Nei messaggi d'errore anche `/r/<token>`.
- **Backup, cestino e conservazione (capitoli 11 e 12, slice 196):** prima del container delle schermate `banco manuale`
  accende tre container in più, e li toglie alla fine (anche dopo un errore; `banco giu` li conosce): il server SFTP
  finto `grgo-<nome>-sftp` (`banco sftp-finto`, alias `sftp.esempio.invalid`, porta 23, chiave del server fissa,
  utente `u000000-sub1`, cartella in memoria `/home/backup`), dove le ricette `copia-remota-impronta` e
  `copia-remota-salvata` configurano la copia remota del Go del confronto (dopo `copia-remota-chiave`); il Go dei
  backup `grgo-<nome>-gobk` (`https://go-backup.invalid:8443`, ricette in `SUL_GO_BACKUP`), su una copia di `go-data`
  fatta con il Go in pausa, con `backup_chiavetta = /media/gestrip-backup` (che nel container non c'è: riquadro
  rosso), una busta buttata 45 giorni prima con `buste.SpostaNelCestino` e l'orologio indietro e la riga
  `photo_retention.deletion_skipped` (D-130) scritta con il registro del programma; la copia isolata
  `grgo-<nome>-goiso` (`https://go-isolata.invalid:8443`, `SUL_GO_ISOLATO`), da un ripristino vero: sulla copia di
  `go-telegram-data` `backup.CreaChiave`, poi `gestrip backup -cartella` e `gestrip restore -chiave` nei container
  senza rete `-bkman` e `-ripman`. Caddy ha i due indirizzi da `banco su` (502 finché i Go non ci sono: `contesto`
  di `manuale.mjs` riprova il login). Codice in `tools/banco/gomanuale.go` e `sftpfinto.go`.
- **Capitoli 08, 13 e 14 sui Go delle schermate (slice 197):** sempre prima dell'avvio e con le funzioni del programma,
  il Go dei backup riceve una consegna aperta il 12/03/2026 alle 15:04 con due buste e mai confermata
  (`ApriConsegna`/`AggiungiAllaConsegna` con l'orologio di quel giorno: «Rimaste aperte dai giorni scorsi»), un account
  Staff invitato e disattivato (`Invita`, `Disattiva`) e un link della password dimenticata (`LinkDallaConsole`, come
  `gestrip reset-link`), il cui token va solo nel file privato `go-backup-reset` dell'istanza, montato in
  `/banco/cred/reset` del container delle schermate e tolto alla fine (vale 30 minuti; `reset-nuova` gira prima di
  `reset-inviata`, che lo annulla). La copia sorgente della copia isolata riceve, prima del backup, una vendita emessa
  e buttata nel cestino 45 giorni prima (sul Go dei backup cambierebbe la figura 12.4, che fotografa tutto il
  cestino). Sul Go con l'indirizzo pubblico `vendita-correzione` e `vendita-revoca` (revoca la Revisione 1 della vendita
  della garanzia) stanno fra `garanzia-terminata` e `garanzia-chiusa`; `garanzia-vecchio-qr` apre sul Go del confronto
  il percorso `/g/` dello scenario `garanzia-flask`. Il Chromium delle schermate parte con `LANGUAGE`, `LC_ALL` e
  `LANG` italiani: su Linux i campi data, ora e file non guardano `--lang` né il locale del contesto.
- **Aggiornamenti (capitolo 15, slice 218b):** sul Go dei backup, sempre prima dell'avvio e con le funzioni del
  programma (`tools/banco/goaggiornamenti.go`): una prenotazione dell'aggiornamento alla 1.4.1 scritta con
  `prenotazione.Scrivi`, poi `gestrip notte` vero nel container di passo senza rete `-notteman`, con i dati montati in
  `/var/lib/gestrip` (i percorsi fissi del comando): la cartella dei download non c'è, quindi la fa decadere ed esce con
  1 (atteso: `banco` controlla che il file dica «decaduta»); il giornale con l'aggiornamento da 1.3.0 a 1.4.0 lasciato a
  metà (`giornale.IniziaConId` fino al passo dell'avvio, lucchetto lasciato) e sbloccato con `giornale.Risolvi`, come
  `gestrip giornale risolvi`, con l'orologio delle figure (14/03/2026 23:00 e 15/03/2026 09:10); lo stato dell'aiutante
  con il ritorno automatico (`aggiorna.AggiornaMassimo` e `RegistraScambio`, esito «ritornato») nella cartella
  dell'istanza `go-backup-scambio`, montata in sola lettura in `/var/lib/gestrip-scambio`. `/opt/gestrip` non c'è: la
  pagina «Torna alla versione di prima» dice «Adesso non c'è un aggiornamento da disfare.». Le ricette `aggiornamenti-*`
  e `torna-indietro-niente` (`SUL_GO_BACKUP`) fotografano solo ritagli (le righe in alto direbbero «sviluppo» e «lavori
  automatici spenti»); le due righe del giornale e dell'aiutante si prendono per posizione
  (`#settings-panel > dl.backup-dati > dt:nth-of-type(n)`) e la ricetta controlla l'etichetta; l'ora di «Decaduta» (quella del
  giro) si scrive fissa, il giorno fisso alle 23:00. Le figure con le prenotazioni, il torna-indietro con i conteggi e
  il riquadro dei dati messi da parte vogliono un Go con i lavori automatici accesi (218c, `docs/manuale/da-scrivere.md`).
- **Una volta per istanza:** come il livello browser, `banco manuale` vuole un'istanza nuova con
  `-dati sintetici-import` e rifiuta se in `runtime.json` c'è `browser_girato` o `manuale_girato`.
  Così lo stesso comando dà le stesse schermate.
  **`banco manuale` per ultimo, su un'istanza sua** (revisione della 160): il livello browser di `banco esegui` non
  guarda `manuale_girato` e partirebbe sui dati cambiati dalle schermate (voce 28 di `docs/domande-aperte.md`).
- **Stabilità:** l'ora del timbro della firma si scrive fissa nella pagina (15/03/2026 10:30) prima
  della foto; il cursore e le animazioni sono spenti. Restano legati al giorno del giro solo l'anno
  (etichette QR, numeri «/26») e il numero della busta nuova. Nei ritagli i pulsanti flottanti si
  nascondono e la barra «← Indietro» non resta ferma in alto (coprirebbero l'elemento); il ritaglio
  prende anche quello che esce di lato dall'elemento.
- **Misure:** `banco manuale` copia i PNG solo se ci sono tutti e sono PNG veri, e stampa misure e
  peso. Sopra 250 KB per file o 3 MB in tutto stampa un avviso (non fallisce). Un PNG in
  `docs/manuale/img` che l'elenco non nomina si segnala, non si cancella.
- Chromium della base Playwright ha solo l'interfaccia inglese: i campi file nativi della scheda
  dicono «Choose Files» anche con `--lang=it-IT`, e i messaggi della fotocamera sono quelli inglesi del
  browser («Requested device not found»).
- **Fotocamera (slice 059):** il Chromium delle ricette non ha nessuna fotocamera (la ricetta
  `senza-fotocamera`). Le ricette in `CON_FOTOCAMERE` di `manuale.mjs` (oggi `fotocamera`) girano in un
  secondo Chromium con due fotocamere finte (`device-count=2`, il disegno di Chromium, senza QR, così
  la finestra resta aperta) e il permesso già dato. Nella foto il video cambia a ogni giro (il disegno
  si muove e ha il contatore del tempo).

## Parola «PC» nei testi (slice 178, D-170)

Nelle pagine, nei messaggi della console, nelle email, su Telegram e nel manuale il Go dice «PC», mai «apparecchio»
(«Crea la chiave del PC», «Chiave pubblica del PC», «controlla data e ora del PC»): «apparecchio» può far pensare
a un telefono o a un tablet. Lo standalone non usa la parola: nessuna differenza nuova. Restano «apparecchio» solo
nomi interni (il pacchetto `internal/apparecchio`, `/etc/gestrip/apparecchio.conf`, il commento `gestrip-apparecchio`
della chiave SFTP) e la prosa tecnica dei documenti. I test che guardano i testi cercano «PC» e, dove leggono un
testo intero (pagina Backup, problemi dei backup, copia remota), controllano che «apparecchio» non ci sia.

## Registro di emergenza: regole fiscali (slice 179, EME-05, EME-06, EME-23)

Il pacchetto `internal/emergenza` (`regole.go`) ha le regole del registro come funzioni pure, senza database né
pagine, copiate dallo standalone a `go-baseline` (`entry.ex`, `event.ex`, `emergency_register.ex`,
`emergency_documents.ex`):

- **Scorporo** (`Scorpora`): centesimi interi; aliquota 0 → tutto imponibile; altrimenti imponibile =
  lordo×100/(100+aliquota) arrotondato con la metà **lontano da zero** (al 4% i lordi 13, 39, 65… sono metà esatte),
  IVA = lordo − imponibile, così la somma torna sempre. **Overflow:** il prodotto si fa a 128 bit (`math/bits`) sul
  valore assoluto, poi torna il segno: anche il massimo int64 e il suo negativo (lo storno) sono giusti. Il test
  confronta ogni caso con la stessa regola scritta in `math/big`.
- **Importo scritto** (`LeggiImporto`): al massimo 20 byte, forma `\A[0-9]+(?:[.,][0-9]{1,2})?\z` (niente spazi, segno,
  migliaia), ×100 esatto, fino al massimo int64 («Importo non valido.»); vuoto o di spazi «Importo obbligatorio.»;
  zero passa la forma e cade sul campo dei centesimi con «Deve essere maggiore di 0.», come Ecto. Il campo
  `gross_cents` mandato a mano non si legge (scelta tecnica 11 del piano T4.14).
- **Aliquote** 22, 10, 4, 0 e **pagamenti** `contanti`, `pos`, `bonifico`, `non_riscosso` con le etichette del modulo;
  il campo che non arriva, vuoto o di soli spazi prende il predefinito dello struct (22, `contanti`: così fa il cast
  di Ecto 3.14.2), ogni altro valore «Valore non ammesso.»; un'aliquota che non è un intero (`cast_integer`) «Valore
  non valido.». Gli spazi ai bordi sono tutti quelli Unicode (anche U+00A0, U+3000, U+2028).
- **Testi:** descrizione obbligatoria («Campo obbligatorio.»), cliente facoltativo, motivo e matricola dell'evento:
  ripuliti ai bordi e al massimo **255 grafemi** (`uniseg`, «Troppo lungo (massimo 255 caratteri).»); motivo
  predefinito dell'evento «Registratore telematico non disponibile» (D-178). Il motivo dello storno: ripulito,
  obbligatorio, al massimo **255 byte** (non grafemi), come lo standalone.
- **Formati:** `Euro` con la virgola (pagine), `Importo` con il punto (ricevuta, riepilogo, CSV): meno davanti, niente
  migliaia, due decimali. Date e ore a Roma: `Timbro` «gg/mm/aaaa hh:mm», `Ora` «hh:mm», `DataCSV`, `OraCSV`,
  `IstanteCSV`; `AnnoDocumento` è l'anno di Roma della numerazione.

EME-05 e EME-23 sono in `vociDivise` di `tools/copertura` fino alle slice che fanno pagine, scritture e documenti.

## Registro di emergenza: pagine in lettura e banner (slice 180, EME-01, EME-03, EME-04, EME-21)

- **Letture** (`internal/emergenza/letture.go`, `Registro`): `EventoCorrente` (l'evento senza chiusura con l'id più
  alto, l'unica domanda «il registro è aperto?»), `Storico` (solo i chiusi, dal più recente per inizio, a parità l'id
  più alto, al massimo `MassimoStorico` = 50), `Evento` (evento e righe per numero in una transazione di sola lettura;
  `ErrEventoNonTrovato`). Nessuna riga d'audit. `TotaleEuro` somma i lordi in `math/big`: in Elixir la somma non ha
  limite, quindi anche oltre int64 la pagina stampa il numero giusto, mai uno girato (scelta tecnica 6 del piano).
- **Pagine** (`internal/web/emergenza.go`, `pagine/emergenza.html`): `GET /emergenza` e `GET /emergenza/{id}` per tutto
  il personale, con il guscio. Niente moduli: apertura e chiusura nella 181, righe dalla 182. Il pagamento si scrive con
  le parole del modulo (D-175, `EtichettaPagamento`). Id come `Id.positive/1` (`idPositivo`: «+5» e «007» valgono):
  zero, negativi, testo e un id oltre il massimo int64 sono l'indice con «Evento d'emergenza non trovato.». Oltre i 64
  bit non c'è deviazione: `Id.positive/1` rifiuta già un intero oltre il massimo, e il Go fa lo stesso.
- **Link a rotte future:** come le voci del menu (`haRotta`), «Pacchetto» e «CSV» dello storico, «📄 Ricevuta» e «📲
  Condividi / Stampa» delle righe e la sezione «📦 Documenti dell'evento» compaiono ognuno solo quando la sua rotta è
  registrata. I pattern sono già scritti in `emergenza.go` (`patternRicevutaEmergenza`, `patternRiepilogoEmergenza`,
  `patternPacchettoEmergenza`, `patternCSVEmergenza`): le slice 185–188 registrano proprio quelli e i link compaiono
  da soli. La ricevuta, quando c'è, si mostra anche a evento chiuso (D-176). **Le slice 185–188 registrano i documenti
  proprio con queste costanti** (stessi nomi dei segnaposto `{evento}` e `{id}`, anche se il piano ne scrive altri): un
  pattern diverso non lo vedrebbe `haRotta` e il link non comparirebbe. Lo controlla
  `TestEmergenzaDocumentiConIPatternDellePagine`.
- **Banner** (`bannerEmergenza`, `{{template "bannerEmergenza"}}` in `base.html`): id, role e testo di
  `Layouts.emergency_banner/1`, in cima al body sopra la barra; le classi di Tailwind riscritte in `.banner-emergenza`.
  Lo mette `mostraConInfo` solo sulle pagine interne (superficie del guscio), una lettura dell'evento corrente per pagina;
  l'indice gli passa l'evento che ha già letto (`conEventoCorrente`). Pagine pubbliche, login, reset, invito, PDF, CSV,
  foto e JSON non passano di lì: nessun banner e nessuna lettura (`TestBannerEmergenzaMaiFuoriDalleaPagineInterne`). Un
  registro che non si legge dà l'errore 500, come lo standalone (`current_event/0` solleva nel pipeline), tranne sulle due
  pagine del backup (voce 41, slice 189). **Sulla
  pagina della firma il banner non c'è (D-183, fatta nella 189;** lo standalone lo mostra, è nel guscio interno). Differenza minima: `GET /labels.pdf` è
  registrata con il guscio, quindi quando ridisegna una pagina HTML (il modulo con l'errore delle 100 etichette, la
  domanda «Nuovo anno» della D-66) mostra il banner; lo standalone no, perché quella rotta è fuori dal pipeline
  `:emergency_banner`. Segue la scelta del guscio su quella rotta (il PDF non ha mai il banner).
- **Banco:** scenari HTTP `emergenza-lettura` e `emergenza-lettura-dipendente` (`prova_con: sintetici-import`): indice,
  dettaglio dell'evento della catena (evento 1 chiuso, la riga 1 e il suo storno 2: la scansione della 2/26 non scrive
  righe) e i rifiuti (id inesistente, non numerico, zero, negativo, decimale, oltre 64 bit) con il messaggio sull'indice.
  Il pagamento è la D-175 in `bench/deviazioni.json`. Non si confrontano (arrivano dopo): il modulo di apertura (181), i
  link dei documenti dello storico e la sezione dei documenti (185–188). Il banner con un evento aperto lo prova lo
  scenario browser della 181.
- EME-01, EME-03, EME-04 ed EME-21 sono in `vociDivise` fino alle slice che le finiscono; la nota di EME-23 dice che le
  pagine usano i formati.

## Registro di emergenza: apertura e chiusura (slice 181, EME-02, EME-14, EME-22 in parte)

- **Scritture** (`internal/emergenza/scritture.go`, `Registro.Apri` e `Registro.Chiudi`; `NuovoRegistro(d, orologio)`):
  la scrittura è la decisione, come lo standalone. L'apertura è un INSERT e il secondo evento aperto lo rifiuta l'indice
  unico parziale (`ErrGiaAperto`, riconosciuto dalla colonna `eventi_emergenza.blocco_aperto` nel messaggio di SQLite:
  `TestDoppioneDelBloccoDalMessaggio` cade se il messaggio cambia); nessun controllo prima. La chiusura è `UPDATE …
  WHERE id = ? AND chiuso_il IS NULL`; se non scrive, il perché si legge dopo la transazione (`ErrGiaChiuso` se l'evento
  c'è, `ErrEventoNonTrovato` se no). `emergency.event_open` (dati: solo `recorder_serial_present`) ed
  `emergency.event_close` (senza dati), risorsa `emergency_event`, nella stessa transazione: se la riga d'audit non si
  scrive non si apre né si chiude niente. `aperto_da` e `chiuso_da` sono l'attore dell'audit.
- **Avviso al titolare** (`ConPosta`, in `serve` la coda in uscita): se apre chi non è il titolare (lo decide la pagina,
  come `notify_owner`), dopo il commit, in coda per la chat del negozio, con il testo dello standalone («🚨 Registro
  d'Emergenza aperto da staff.\nMotivo: …\nEvento #N»), come `buste.avvisaNegozio`: senza coda, Telegram non
  configurato o una coda che rifiuta non tolgono l'evento (`Aperto.Avviso` dice il perché; la pagina scrive nel registro
  solo il genere, e niente per «non configurato»). Come per ogni altro messaggio del Go, con l'invio Telegram spento
  (D-03) `Accoda` non scrive la riga (`ErrNonConfigurato`).
- **Pagine** (`internal/web/emergenza.go`): `POST /emergenza/apri` (tutto il personale) legge `event[reason]` ed
  `event[recorder_serial]` con `LeggiEvento` (motivo vuoto → D-178; un modulo senza campi `event[…]` non fa niente);
  un errore ridisegna l'indice (200) con i valori mandati e l'errore sotto il campo (`erroriCampo`); il doppione torna
  all'indice con «Esiste già un evento aperto. Chiudilo prima di aprirne un altro.»; aperto, redirect a
  `/emergenza/<id>` con «Evento d'emergenza aperto.» (il banner si ridisegna). `POST /emergenza/{id}/chiudi` è
  `azioneDelTitolare`: il dipendente (o il titolare retrocesso: ruolo riletto) torna all'indice con «Solo il titolare può
  chiudere l'evento d'emergenza.» senza scrivere; chiusa, l'indice con «Evento d'emergenza chiuso.»; i rifiuti sull'indice
  (un id che non è un intero positivo è «non trovato»). Le due righe stanno nella tabella dei permessi.
- **Indice:** il modulo «Apri nuovo evento» solo senza evento aperto, il motivo della D-178 già scritto; «🔒 Chiudi
  evento» nel riquadro dell'evento aperto solo per il titolare. Le conferme sono `data-confirm` (apertura: il testo dello
  standalone; chiusura: quello della D-177, senza la checklist dello standalone): senza JavaScript i pulsanti mandano il
  modulo senza chiedere, come le altre conferme `data-confirm` del Go.
- **Banco:** scenario browser `emergenza-evento` (IN_FONDO in `banco.mjs`; gli IN_FONDO che non sono ULTIMI girano
  nell'ordine dei nomi, quindi anche prima di `messaggio-cliente` e `raccolta-esclusioni`, e prima degli ULTIMI
  `domanda-foto` e `colori-barra`):
  per vista il titolare vede il modulo, prova un motivo di 256 caratteri (rifiutato), apre con il motivo vuoto, vede
  il banner sulla pagina dell'evento e sulla home, una seconda pagina aperta prima prova il secondo «Apri» (rifiutato),
  il dipendente vede il riquadro e il banner ma non «🔒 Chiudi evento», il titolare chiude e il banner sparisce; due righe
  d'audit per vista. **Ogni vista chiude l'evento che apre**; se lo scenario cade a metà, la pulizia
  (`conPuliziaEmergenza`, slice 182) lo chiude e lo scrive fra gli errori. Id e ore non si confrontano. D-178 (motivo) e D-177 (conferma) in `bench/deviazioni.json`. Scenario HTTP
  `emergenza-evento-avviso` sul Go con Telegram (`istanza: go-telegram`, in fondo, solo Go): apre il dipendente, l'avviso
  nel bot finto, la chiusura forgiata del dipendente rifiutata, la chiude il titolare, una seconda chiusura «già chiuso».
  La D-175 ha ora un normalizzatore del banco (`normalizzaD175`) al posto delle righe di `deviazioni.json`: negli
  scenari `emergenza-lettura` si confronta anche la riga intera dello storno (`visibile:emergency-entry-2`), che porta
  l'ora della catena, diversa a ogni giro.
- **Differenze accettate dallo standalone** (coordinatore, 09/12; il piano T4.14 si corregge): un errore SQL in apertura
  o in chiusura dà la pagina d'errore (500), mentre lo standalone fa `rollback(:refused)` e mostra «già chiuso» o «non
  trovato» (scelta del Go); senza JavaScript la chiusura non chiede conferma, come tutte le conferme del Go; con l'invio
  Telegram spento (D-03) l'avviso al titolare non si accoda, come tutti i messaggi del Go.
- EME-01, EME-02, EME-14 ed EME-21 finite; EME-22 in `vociDivise` fino alle righe d'audit delle righe (182–184) e al
  controllo della 189.

## Registro di emergenza: riga libera e numerazione (slice 182, EME-05, EME-07, EME-11, EME-22 in parte)

- **Scrittura** (`internal/emergenza/righe.go`, `Registro.Registra`): `create_entry/5` di una riga libera già letta con
  `LeggiRiga`. **Una sola istruzione**, come `@insert_entry`:

  ```sql
  INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione, lordo_centesimi, aliquota_iva,
    imponibile_centesimi, iva_centesimi, pagamento, nome_cliente, busta_id, attore, creato_il, giro_addebito)
  SELECT ?, ?, COALESCE(MAX(numero), 0) + 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
         (SELECT COUNT(*) FROM righe_emergenza AS fatto JOIN righe_emergenza AS annullo ON annullo.storno_di_id = fatto.id
          WHERE fatto.busta_id = ? AND fatto.storno_di_id IS NULL)
  FROM righe_emergenza WHERE anno_documento = ?
  HAVING EXISTS (SELECT 1 FROM eventi_emergenza WHERE id = ? AND chiuso_il IS NULL)
  RETURNING id, numero
  ```

  Il numero è il massimo **dell'anno** più uno (continua da un evento all'altro, riparte da 1 ogni anno); l'anno è quello
  **di Roma** al momento della scrittura (`AnnoDocumento` sull'orologio del negozio: alle 00:01 del 1° gennaio, ancora
  31 dicembre in UTC, è già l'anno nuovo). Transazione `IMMEDIATE` (la connessione di scrittura): nessun altro scrittore
  fra il `MAX` e l'`INSERT` (`TestRigheInGara`: 20 scritture, numeri 1–20). Il giro di addebito è contato nella stessa
  istruzione come lo standalone; la riga libera non ha busta (`NULL`) e il conto è 0; la riga legata a una busta è della 183 (sezione dopo). Se
  l'istruzione non scrive, il perché si legge **dopo**: `ErrNonAperto` (evento chiuso) o `ErrEventoNonTrovato`; un
  errore dell'istruzione è `ErrRigaNonRegistrata` (`write_refused`). Un rifiuto non consuma numeri.
  `emergency.entry_create` (risorsa `emergency_entry`) nella stessa transazione con `emergency_event_id`,
  `document_year`, `number`, `gross_cents`, `vat_rate_percent`, `payment_method`, `repair_id` (null): mai cliente né
  descrizione; se la riga d'audit non si scrive non si scrive niente e la pagina dà 500 (lo standalone solleva).
- **Pagina** (`internal/web/emergenza.go`, `pagine/emergenza.html`): con l'evento aperto la sezione «➕ Aggiungi riga»
  dopo i documenti. Le modalità sono link `?modo=` (D-179) e **ognuna compare solo con la sua rotta**, come i link dei
  documenti: nella 182 c'era solo «✏ Libera» (attiva) con il pannello «Vendita generica, non legata a una riparazione.»;
  «📷 QR rip.» e «🔎 Ricerca» compaiono, prima di «✏ Libera», dalla 183, che registra **`patternQREmergenza`** (`POST
  /emergenza/{id}/qr`) e **`patternScegliEmergenza`** (`POST /emergenza/{id}/scegli`); `?modo=` sceglie il pannello. Il modulo: Descrizione *, Importo lordo
  € * (`inputmode="decimal"`), IVA %, Pagamento, Cliente (opz.), «➕ Registra riga», con gli id e i nomi dello standalone
  (`entry_description`, `entry[description]`…).
- **`POST /emergenza/{id}/righe`** (tutto il personale, nella tabella dei permessi): `entry[…]` letti con l'ultimo
  valore (Plug); senza nessun campo `entry[…]` torna alla pagina senza fare niente (`save` senza `entry`). **Busta,
  numero, anno, evento, autore, imponibile e IVA non si leggono mai dal modulo**: `busta_id`, `entry[repair_id]`,
  `entry[gross_cents]` e gli altri si ignorano (scelte tecniche 2 e 11: i soli centesimi danno «Importo obbligatorio.»).
  Esiti: errori dei campi → la pagina dell'evento (200) con i valori mandati e l'errore sotto il campo, le tendine con
  l'opzione uguale al valore mandato (nessuna per un valore forgiato, come `options_for_select`); scritta → redirect alla
  pagina dell'evento con «Riga #N registrata.» e il modulo vuoto; evento chiuso → la pagina dell'evento con «L'evento è
  chiuso: non accetta altre righe.» (e senza modulo); evento che non c'è o id che non è un intero positivo → l'indice con
  «Evento d'emergenza non trovato.» (come la pagina dello standalone); errore dell'istruzione → la pagina con «Riga non
  registrata.» e il modulo pieno.
- **Lo zero**: lo standalone mette «Deve essere maggiore di 0.» sul campo `gross_cents`, che il modulo non disegna
  (`<.input>` mostra solo gli errori del suo campo): chi usa la pagina vede il modulo tornare con i valori e **nessun
  errore**. La 182 lo copiava; dalla 183 il Go mostra l'errore sotto l'importo (**D-181**, voce 42 di
  `docs/domande-aperte.md`; sul banco `zero.errori` di `emergenza-riga` è una differenza della D-181).
- **Importo forgiato in centesimi:** un modulo con il solo `entry[gross_cents]` dà «Importo obbligatorio.» (lo standalone
  lo accetterebbe). Decisione del coordinatore (09/12): succede solo con una richiesta costruita a mano, nessuna D.
- **Doppione della busta:** nell'istruzione il giro di addebito c'è già (provato in `TestGiroDiAddebito` con la scrittura
  interna e una busta); il riconoscimento del doppione (codice 2067 sulla colonna `righe_emergenza.busta_id` →
  «Riparazione già in registro emergenza.») è della 183, insieme alla busta (sezione dopo).
- **Differenze minime** (da confermare dal coordinatore): un modulo sbagliato mandato su un evento chiuso nel frattempo
  mostra «L'evento è chiuso: non accetta altre righe.» (nello standalone, sulla pagina vecchia, prima gli errori dei
  campi e poi lo stesso messaggio); dopo un errore dei campi l'indirizzo è `/emergenza/<id>/righe` (una POST, come
  l'apertura della 181).
- **Banco:** scenario browser `emergenza-riga` (IN_FONDO; ogni vista apre il suo evento con un motivo scritto e lo chiude):
  la sezione e il modulo, un importo non valido («12,345») con i valori ripresentati, lo zero, una riga con la virgola
  («12,20», 10%, POS, cliente) e una col punto («7.5», 4%), riga, conteggio, totale, modulo vuoto. Il numero si confronta
  fra le app (`virgola.messaggio`, `punto.messaggio`); con i dati della catena (righe 1 e 2 dell'anno, scritte dallo
  standalone e importate uguali) sono #3/#4 al telefono e #5/#6 al PC (`atteso_dati`): valgono solo se la catena e il
  giro del browser cadono nello stesso anno di Roma (un banco a cavallo di Capodanno ripartirebbe da #1). Pagamento e ore non si guardano.
  `conPuliziaEmergenza` avvolge `emergenza-evento` ed `emergenza-riga`: se l'indice del titolare ha ancora
  `#emergency-close-form`, chiude l'evento e scrive in `uscita.errori` «… (pulizia): evento d'emergenza rimasto aperto,
  chiuso dalla pulizia». Gli scenari IN_FONDO ricevono `uscita`. Scenario HTTP `emergenza-evento-avviso` (Go con
  Telegram, D-03): con l'evento aperto dal dipendente, i POST forgiati (aliquota 7 e pagamento «carta» → «Valore non
  ammesso.», i soli `gross_cents`, lo zero, `busta_id`/`entry[repair_id]`/numero/anno/centesimi forgiati ignorati: «Riga
  #3 registrata.», IVA 2,20 €); dopo la chiusura una riga rifiutata («è chiuso») e un evento inesistente. `{location}`
  dove si segue un redirect; i POST restano su `/emergenza/2` (l'evento che lo scenario apre: il banco non ha un
  segnaposto per l'id dentro un percorso dopo una pagina 200), come i GET con le sole attese sull'id.
- EME-05, EME-07, EME-11 in `vociDivise` fino alle slice della busta (183), dello storno e dell'eliminazione (184); EME-04,
  EME-22 ed EME-23 con le note aggiornate. Dalla 183 EME-05 è chiusa (sezione dopo).

## Registro di emergenza: scansione della busta e Ricerca (slice 183, EME-08, EME-09, EME-10 in parte)

- **Scansione** (`internal/emergenza/busta.go`, `Registro.Scansiona`; `POST /emergenza/{id}/qr`, tutto il personale):
  `scan/4` con `@scan_repair`. Il codice si legge come la ricerca della home (`buste.NormalizzaCodice`); vuoto → «QR non
  fornito». **Una sola istruzione** `UPDATE buste … RETURNING`: la busta è quella col codice esatto (la più recente se
  più d'una), fuori dal cestino, **senza addebito vivo** (un addebito stornato non conta, slice 218 dello standalone) e
  con l'evento **aperto** nella stessa `WHERE`. Scrive stato `consegnata` (`chiusa` per una scheda compro oro), la data
  di consegna di oggi a Roma solo se vuota, l'inizio della conservazione se la busta non era già
  consegnata/annullata/chiusa, `aggiornato_il`; nella stessa transazione `chiudiLottoCompleto` (close_after_delivery) e
  `emergency.qr_scan` (risorsa `repair`, `bag_number` = numero interno). Se non scrive, il perché si legge **dopo** e
  nell'ordine dello standalone: evento non aperto («L'evento è chiuso: non accetta altre righe.») o inesistente →
  codice di nessuno o busta nel cestino («Nessuna riparazione trovata per questo QR») → già addebitata («Riparazione
  già in registro emergenza.»). Un rifiuto non tocca la busta né scrive l'audit. La scansione non scrive la riga.
- **Numero scritto (D-173):** se nessuna busta ha quel codice, il testo si legge come numero dell'etichetta con la regola
  della D-89 (`buste.BustaDelNumeroScritto`): contano le buste fuori dal cestino, non compro oro e senza addebito vivo;
  con più buste valide dello stesso numero scritto senza anno il rifiuto «Più buste corrispondono a «X»: scrivi il
  numero con l'anno o usa il QR.» e niente scritto, anche se una sola è dell'anno in corso (**D-186**, Stefano 11/12/2026,
  come la D-109; fatta nella 189: prima vinceva l'anno in corso).
  Il **compro oro** non si trova mai dal numero scritto, nemmeno come ripiego della D-89: solo dal suo QR vero (b).
- **Ricerca (D-179):** `Registro.Disponibili`, `available_repairs/0`: buste `pronta`/`consegnata` senza addebito vivo,
  dalla più recente, al massimo 50 (il compro oro non ha questi stati). Voce «numero — cliente (prezzo €)» o «?» senza
  prezzo; vuota «Nessuna riparazione disponibile.». La scelta è `POST /emergenza/{id}/scegli` col pulsante «Scegli»
  (con JavaScript la tendina manda da sola, come phx-change): la busta si lega solo se è nell'elenco riletto adesso;
  una scelta forgiata o fuori elenco ridisegna la Ricerca col modulo vuoto (restano aliquota e pagamento). La scelta
  non cambia lo stato della busta. **D-184** (coordinatore, 11/12/2026): la Ricerca esclude il cestino; lo standalone
  (`available_repairs`) no, ed è un difetto dello standalone.
- **Precompilazione** (`prefill/1`): descrizione «Rip. <numero> — <descrizione>», importo = prezzo scritto dal negozio se
  c'è, altrimenti i centesimi in euro **col punto** come `Repair.euros` (es. «35.5»), altrimenti vuoto; cliente della
  busta; **aliquota e pagamento già scelti restano** (`@kept_on_bind`: campi nascosti nei moduli della scansione e della
  scelta, che `app.js` aggiorna dalle tendine all'invio). Sopra il modulo «🏷️ Busta <numero>». Il numero è quello
  dell'etichetta come nei testi (**D-172**, `buste.NumeroNeiTesti`: «0045/26»; una busta senza etichetta «45/26»).
- **Legame firmato** (scelta tecnica 2, `internal/web/emergenza_busta.go`): la busta legata va nel modulo della riga come
  campo nascosto `legame`, HMAC-SHA256 con la sottochiave `legame-busta-emergenza` su evento, busta, utente, scadenza
  (1 ora) e numero. `POST /emergenza/{id}/righe` lo controlla **prima dei campi**: manomesso, inventato, di un altro
  evento o utente, scaduto → «Riga non registrata.», niente scritto e modulo vuoto (restano aliquota e pagamento), senza
  valutare i campi. Con un legame buono un errore di campo ridisegna il modulo col legame e «🏷️ Busta»; la riga
  passa da `RegistraBusta` (la stessa istruzione della 182 con la busta). `busta_id`, `entry[repair_id]` e simili del
  modulo si ignorano sempre. Il doppione è riconosciuto **per colonna** (2067 su `righe_emergenza.busta_id`, scelta
  tecnica 5) → «Riparazione già in registro emergenza.», col legame tenuto; un altro indice unico rotto resta «Riga non
  registrata.» (`TestDoppioneDiUnAltroIndice`).
- **Modalità (D-179):** «📷 QR rip.», «🔎 Ricerca», «✏ Libera» sono link `?modo=`: il cambio di modalità ricarica la
  pagina e **svuota** modulo e legame (lo standalone li tiene, tranne passando a «✏ Libera»). Il 📷 del pannello apre
  il lettore della home (`#emergency-qr-scan`).
- **D-181:** importo 0 → «Deve essere maggiore di 0.» sotto l'importo, campi ricompilati, riga non scritta.
- **Differenze accettate** (coordinatore): una busta senza etichetta è «N/26» nella Ricerca e nei testi (D-172, non
  «N. N/26»); la scelta forgiata svuota il modulo (lo standalone lo lascia com'era); la scansione su un evento chiuso
  da una pagina vecchia porta alla pagina dell'evento con l'errore in alto (nello standalone sotto il QR); l'importo
  precompilato dai centesimi col punto, come `Repair.euros` (il piano diceva la virgola).
- **Banco:** scenario browser `emergenza-scansione` (IN_FONDO, solo con i dati): la busta 2/26 della catena, consegnata e
  senza addebito vivo. Al telefono Ricerca col prezzo «?», scansione (busta, valori, aliquota 10% e POS tenuti), riga
  legata, seconda scansione rifiutata, la 2/26 sparita dalla Ricerca; al PC la busta è già addebitata. Il numero delle
  voci della Ricerca non si guarda: il Go ha la 29/26 pronta che `qr-pannello` fa avanzare solo nel Go (D-70).
  Scenario HTTP `emergenza-scansione-forgiata` (Go con Telegram, D-03): scelte forgiate (999999, «abc», una busta vera
  fuori elenco), legame manomesso, riga legata con un `busta_id` forgiato (una busta vera, poi ancora sceglibile),
  seconda scansione rifiutata. Nessun id fisso: l'evento viene da `{location}` dell'apertura e dal segnaposto
  `{href:emergency-banner/a}` (l'href del link nel banner; il banco accetta ora `{href:<id>/<tag>}`).
  `conPuliziaEmergenza` scrive un errore anche quando la pagina non è l'indice del titolare (sessione scaduta, login).
- EME-05 chiusa; EME-08 ed EME-09 senza nota; EME-10 in `vociDivise` fino alla 184 (lo storno dalla pagina); EME-11 ed
  EME-22 con le note aggiornate.

## Registro di emergenza: CSV e regole comuni dei documenti (slice 185, EME-18, EME-19)

- **CSV come dati** (`internal/emergenza/documenti.go`): `CSV(righe)` è `csv/1` con `csv_values/1` e `csv_row/1` dello
  standalone: l'intestazione esatta a 14 colonne, `;`, **ogni** riga chiusa da `\r\n`, niente BOM; data `AAAA-MM-GG`,
  ora `HH:MM:SS` e `created_at` dallo stesso istante a Roma; importi con `Importo` (punto, due decimali, `-`);
  aliquota intera; pagamento grezzo; cliente, `riparazione_id` (la `busta_id`) e `storno_di_id` vuoti se mancano;
  virgolette solo con `;`, `"`, `\r` o `\n`, quelle interne raddoppiate. `NomeCSV(id)` = `evento-<id>.csv`. Le righe
  vengono da `Registro.Evento` (load/1), che ora legge anche `anno_documento`, `imponibile_centesimi` (dalla colonna)
  e `busta_id`: una sola lettura per la pagina e per il CSV, per numero (a parità l'id: un evento a cavallo di
  Capodanno; lo standalone ordina solo per numero). Il pacchetto della 188 deve mettere dentro proprio questi byte.
- **Rotta** (`internal/web/emergenza_documenti.go`): `GET /emergenza/{evento}/export.csv` con `patternCSVEmergenza`,
  tutto il personale, **senza guscio** (niente banner, nessuna lettura dell'evento corrente) e senza righe d'audit.
  200 con `text/csv; charset=utf-8` (`put_resp_content_type/2`), sempre `attachment; filename="evento-<id>.csv"` (il
  CSV non guarda `?download=`), `Content-Length`; anche a evento aperto.
- **Risposta comune dei documenti** (per 186–188): `mandaDocumentoEmergenza(w, r, disposizione, documento, err)` mette
  `Cache-Control: no-store` e `Referrer-Policy: no-referrer` su ogni risposta (`headers/1`); `ErrEventoNonTrovato` o
  `errDocumentoEmergenza` (le slice dopo: riga di un altro evento, generatore guasto, pacchetto impossibile, PDF che
  non inizia con `%PDF-`) danno **lo stesso** 404 «Documento non disponibile.» senza Content-Type (`rifiutaDocumento`,
  come `send_resp/3`); ogni altro errore (database guasto) è il 500, perché nello standalone `load/1` solleva.
  `idDocumentoEmergenza` legge l'evento come `Id.positive/1`. `disposizioneEmergenza` è `disposition/1` per i PDF:
  `attachment` solo con `?download=` non vuoto (con la chiave ripetuta vale l'ultima, come Plug). Il nome del file va
  nel `Content-Disposition` così com'è, come lo standalone (niente `filename*`).
- **Test vecchi adattati:** il CSV ora c'è sempre, quindi il link «CSV» dello storico e la sezione «📦 Documenti
  dell'evento» con «⬇ Solo CSV» compaiono anche senza le altre rotte (`sezioneSoloCSV`); `rotteDocumentiEmergenza`
  non riregistra le rotte vere; la guardia dei pattern usa un riepilogo con `{event_id}` come esempio sbagliato;
  `TestIntestazioniDiSicurezzaSuOgniRotta` sa che il CSV riscrive `Referrer-Policy`.
- **Banco:** scenario HTTP `emergenza-csv` (solo con i dati): senza accesso a `/login`; da titolare il CSV dell'evento
  1 della catena (la riga e il suo storno, istanti importati) **confrontato byte per byte** con lo standalone (`corpo`),
  con tipo, disposizione, no-store e no-referrer attesi, anche con `?download=`, `%2B1` e `001`; poi i 404 (evento
  999999, testo, 0, -1, 1.5, oltre 64 bit) con il testo esatto e senza Content-Type. La «riga di un altro evento» non
  riguarda il CSV: arriva con la ricevuta (186).
- EME-18 chiusa; EME-19 in `vociDivise` fino ai PDF (186–188); note di EME-03 ed EME-23 aggiornate.

## Registro di emergenza: ricevuta PDF e Condividi / Stampa (slice 186, EME-15, EME-20)

- **Lettura** (`internal/emergenza/ricevuta.go`): `Registro.Ricevuta(evento, riga)` è `load_entry/2`, in una
  transazione di sola lettura: la riga si cerca **con** l'evento (`WHERE id = ? AND evento_emergenza_id = ?`), quindi la
  riga di un altro evento, una riga o un evento che non ci sono danno `ErrRigaNonTrovata`; poi l'evento e il profilo del
  negozio (`NegozioDocumenti`, nil senza profilo). `leggiRiga`/`colonneRiga` sono comuni con `Evento`.
- **Testi della testa:** `NomeNegozioDocumenti` («Negozio» senza profilo o con il nome vuoto), `RigaIndirizzoDocumenti`
  («via - città», niente senza la via), `RigaFiscaleRicevuta` («P.IVA x · C.F. y», la P.IVA al posto del C.F. mancante o
  vuoto, niente senza P.IVA). `NomeRicevuta` = `ricevuta-em-AAAA-NNNN.pdf` (zeri fino a 4 cifre, oltre com'è).
- **Intestazione in un punto solo:** `emergenza.TitoloRicevuta` («Documento commerciale d'emergenza», senza l'emoji per
  la D-174), `AvvisoRicevuta` e `PiedeRicevuta`, fissati da `TestTitoloRicevuta`. È oggetto di una domanda al
  commercialista: un cambio è una riga lì più il test (e la fixture/D-24 se cambia anche lo standalone).
- **PDF** (`internal/stampe/ricevuta_emergenza.go`): A4, margini 18×16, le misure del CSS di `receipt_html/3` nel
  commento; DejaVu (D-53); testo disegnato nell'ordine del DOM; colonne degli importi larghe quanto il loro testo, la
  descrizione il resto (Chromium distribuisce diversamente: cambia la posizione, non il testo).
- **Fixture di Chromium** `internal/pdf/lettura/testdata/chromium-ricevuta-emergenza-riga.pdf` e `-storno.pdf`, fatte
  l'11/12/2026 con il motore dello standalone (immagine `gestrip-standalone:fab-225` = `go-baseline`,
  `EmergencyDocuments.receipt_html/3` + `render_pdf/1`) su dati inventati in memoria, senza database né rete: container
  usa e getta con le protezioni del banco, segreti finti generati sul momento (`SQLCIPHER_KEY_FILE`,
  `SECRET_KEY_BASE_FILE`), `bin/gestrip_standalone eval` che avvia `:tzdata` e `ChromicPDF.start_link` con la
  configurazione dell'app. Per rigenerarle (chiedere prima al coordinatore: il container occupa la memoria del banco),
  con `<segreti>` una cartella privata (0700) con `sqlcipher_key` (64 cifre esadecimali casuali, 0600) e `skb` (64 byte
  casuali in base64, 0600) creati al momento e cancellati dopo, e `<seccomp>` il `deploy/chromium-seccomp.json` del tag:

  ```
  docker run --rm --network none --init --user 1000:1000 --cap-drop ALL --security-opt no-new-privileges:true \
    --read-only --security-opt seccomp=<seccomp> --shm-size 256m \
    --tmpfs /tmp:uid=1000,gid=1000,mode=1777,size=256m --tmpfs /home/app:uid=1000,gid=1000,mode=0700,size=32m \
    -v <segreti>:/run/secrets:ro -v <gen.exs>:/gen.exs:ro -e SECRET_KEY_BASE_FILE=/run/secrets/skb \
    -e DATABASE_PATH=/tmp/x.db gestrip-standalone:fab-225 bin/gestrip_standalone eval 'Code.eval_file("/gen.exs")'
  ```

  con `gen.exs` (i dati sono quelli di `ricevutaFixture`; ogni PDF esce in base64 su una riga `GR_PDF:<nome>:`):

  ```elixir
  alias GestripStandalone.EmergencyDocuments
  alias GestripStandalone.EmergencyRegister.{Entry, Event}
  for app <- [:tz, :tzdata], Application.spec(app) != nil, do: {:ok, _} = Application.ensure_all_started(app)
  {:ok, _} = Application.ensure_all_started(:chromic_pdf)
  {:ok, _} = ChromicPDF.start_link(Application.fetch_env!(:gestrip_standalone, ChromicPDF))
  ev = %Event{id: 3, started_at: ~U[2026-11-20 14:05:00Z]}
  casi = [
    {"chromium-ricevuta-emergenza-riga.pdf",
     %Entry{id: 7, number: 12, document_year: 2026, inserted_at: ~U[2026-11-20 15:10:00Z],
       customer_name: "Cliente <Sintetico> & 7", description: "Riparazione sintetica \"anello\" & <catenina>",
       taxable_cents: 2910, vat_cents: 640, gross_cents: 3550, vat_rate_percent: 22, payment_method: "non_riscosso"},
     %{shop_name: "Bottega Sintetica", address: "Via Inventata 1", city: "Cittàfinta", fiscal_id: "00000000000",
       tax_code: "SNTBTG00A01H501X"}},
    {"chromium-ricevuta-emergenza-storno.pdf",
     %Entry{id: 8, number: 13, document_year: 2026, inserted_at: ~U[2026-11-20 15:20:00Z], customer_name: nil,
       reversal_of_id: 7, description: "STORNO Batteria sintetica", taxable_cents: -455, vat_cents: -45,
       gross_cents: -500, vat_rate_percent: 10, payment_method: "contanti"}, nil}
  ]
  for {nome, riga, profilo} <- casi do
    {:ok, pdf} = EmergencyDocuments.render_pdf(EmergencyDocuments.receipt_html(ev, riga, profilo))
    IO.puts("GR_PDF:" <> nome <> ":" <> Base.encode64(pdf))
  end
  ```
  Chromium scrive l'emoji «📋» (NotoSansSymbols2); `TestRicevutaEmergenzaComeQuellaDiChromium` la toglie (D-174) e poi
  pretende formato e testo normalizzato uguali.
- **Rotta** (`internal/web/emergenza_documenti.go`): `GET /emergenza/{evento}/riga/{id}/ricevuta.pdf` con
  `patternRicevutaEmergenza`, tutto il personale, senza guscio, senza audit, con la risposta comune della 185. 200 con
  `application/pdf; charset=utf-8` (`put_resp_content_type/2`, come il documento di cortesia: ragionato sul codice e
  confrontato dal banco), `inline` salvo `?download=` non vuoto. 404 comune per: id non validi, riga di un altro evento,
  generatore guasto o che non dà `%PDF-` (la causa nel registro dell'applicazione). `pdfRicevutaEmergenza` è il punto
  dove i test sostituiscono il generatore.
- **Pulsanti** «📄 Ricevuta» e «📲 Condividi / Stampa» (`data-share-pdf`, ripiego `?download=1`) su ogni riga e storno,
  anche a evento chiuso (D-176); i link compaiono solo perché la rotta è registrata (`haRotta`).
- **Banco:** scenario HTTP `emergenza-ricevuta` (solo con i dati): login che torna alla ricevuta; `/emergenza/1` con i
  pulsanti delle righe 1 e 2 (D-176 in `deviazioni.json`: lo standalone non li ha a evento chiuso); ricevuta della riga
  1, dello storno 2 (anche con `?download=1`), `%2B1`/`001`, con `pdf:formato` 210x297 e `pdf:testo` confrontati (D-174
  con `togli` «📋»); 404 per la riga 1 sotto l'evento 2 (stessa risposta che l'evento esista o no), evento 999999, riga
  3 e 999999 sotto l'evento 1, id non validi. **La «riga di un altro evento» vera è provata solo dai test Go**
  (`TestRicevutaLetta`, `TestEmergenzaRicevutaNonDisponibile`): la catena ha un solo evento, quindi sul banco la riga 1
  sotto l'evento 2 è un evento che di solito non c'è. Anno e numero del nome del file non hanno attese (dipendono dal giorno del
  giro): si confrontano fra le app.
- **Titolo del PDF** «Ricevuta emergenza #N/AAAA» nei metadati (`/Title` di `/Info`), come il `<title>` che Chromium
  copia: `pdf.Documento.Titolo` (gopdf `SetInfo`, UTF-16BE con il BOM; un carattere fuori dal piano base non sarebbe
  scritto in coppie surrogate: qui il titolo è solo ASCII). Il pacchetto della 188 dovrà portare `/Info` nel trailer.
- **Scenari della 180 cambiati (banco s186a):** in `emergenza-lettura[3,17,18]` ed `emergenza-lettura-dipendente[3]`
  `visibile:emergency-entry-2` (la riga dello storno intera) è diventato `visibile:.emergency-reversal-tag@1` («STORNO»):
  con la D-176 il Go aggiunge i pulsanti anche sulla riga dell'evento chiuso, e una riga di deviazione non si può
  scrivere perché il testo intero contiene l'ora della riga, che cambia a ogni giro. Numero, ora, importo, descrizione,
  cliente, pagamento e IVA della riga 2 restano confrontati dai loro sotto-campi.
- EME-15 chiusa; EME-20 in `vociDivise` fino alla 188 (coordinatore, 11/12: i «Condividi» di riepilogo e pacchetto
  arrivano con le loro rotte); EME-19 resta in `vociDivise` (riepilogo e pacchetto, 187–188); note di EME-04 ed EME-23
  aggiornate.

## Registro di emergenza: riepilogo PDF (slice 187, EME-16)

- **Lettura** (`internal/emergenza/riepilogo.go`): `Registro.Riepilogo(id)` è `load/1`: in una transazione di sola
  lettura evento, righe per numero (`eventoConRighe`, la stessa query di `Evento`) e profilo del negozio
  (`negozioDocumenti`, comune con la ricevuta). Il pacchetto della 188 deve partire da questa lettura, per avere
  riepilogo e CSV dagli stessi dati.
- **Testi:** `TitoloRiepilogo` («<negozio> — Riepilogo evento emergenza»), `RigaPartitaIVARiepilogo` (solo «P.IVA …»,
  mai il C.F.), `FineRiepilogo` («(aperto)»), `PiedeRiepilogo`, `NomeRiepilogo` (`riepilogo-evento-<id>.pdf`) e
  `TotaleImporto` (somma in `math/big` con il punto: `TotaleEuro` e `TotaleImporto` condividono `totale`).
- **PDF** (`internal/stampe/riepilogo_emergenza.go`): A4, margini 14, le misure del CSS di `summary_html/3` nel
  commento; tabella a 9 colonne a 9 pt (colonne larghe quanto il testo, lo spazio in più diviso in proporzione; se non
  ci stanno, Descrizione e Cliente vanno a capo), storni in #b91c1c con «↶» (U+21B6 è in DejaVu Sans: niente D come la
  D-174), TOTALI di IVA e Lordo (il `padding-top: 4mm` di `.tot td` perde per specificità, come nella ricevuta). **Più pagine, misurato sulla fixture:** Chromium ripete su ogni pagina l'intestazione (thead) in cima
  e i TOTALI di tutto l'evento (tfoot) subito dopo l'ultima riga della pagina; il Go fa lo stesso (una riga va alla pagina
  dopo se con i TOTALI non ci sta; la testata non resta da sola in fondo). **Tarato sulla fixture:** una riga della
  tabella su una riga di testo è alta 30 px (`altoRigaRiepilogo`), una riga dei dati con lo spazio 24,5 px in media
  (`altoMetaRiepilogo`): con DejaVu e il padding del CSS il Go faceva righe più alte e cambiava pagina una riga prima. Con
  120 righe le pagine sono 5 (23, 31, 31, 31, 4 righe) in tutti e due. Titolo del PDF «Riepilogo evento emergenza #<id>» (`pdf.Documento.Titolo`).
- **Fixture di Chromium** `internal/pdf/lettura/testdata/chromium-riepilogo-emergenza-120.pdf` (evento chiuso con la
  matricola, 120 righe con 12 storni, 5 pagine) e `-aperto.pdf` (evento aperto, senza profilo), dati inventati di
  `riepilogoFixture`; si generano con il comando `docker run` della 186 (stesse protezioni, stessa richiesta al
  coordinatore prima) e questo `gen.exs` (le righe sono calcolate come in `rigaRiepilogoFixture`: ogni decima è lo
  storno della precedente):

  ```elixir
  alias GestripStandalone.EmergencyDocuments
  alias GestripStandalone.EmergencyRegister.{Entry, Event}
  for app <- [:tz, :tzdata], Application.spec(app) != nil, do: {:ok, _} = Application.ensure_all_started(app)
  {:ok, _} = Application.ensure_all_started(:chromic_pdf)
  {:ok, _} = ChromicPDF.start_link(Application.fetch_env!(:gestrip_standalone, ChromicPDF))

  pagamenti = {"contanti", "pos", "bonifico", "non_riscosso"}
  aliquote = {22, 10, 4, 5}

  # La riga i (1..n) non stornata: id 100+i, numero i, 7 minuti dopo l'altra, importi in centesimi.
  base = fn i ->
    lordo = 100 + i * 13
    aliquota = elem(aliquote, rem(i, 4))
    iva = div(lordo * aliquota, 100 + aliquota)
    %Entry{id: 100 + i, number: i, document_year: 2026,
      inserted_at: DateTime.add(~U[2026-11-20 08:00:00Z], i * 7 * 60, :second),
      customer_name: if(rem(i, 3) == 0, do: nil, else: "Cl. #{i}"),
      description: if(i == 1, do: "Rip. & <1>", else: "Rip. #{i}"),
      taxable_cents: lordo - iva, vat_cents: iva, gross_cents: lordo, vat_rate_percent: aliquota,
      payment_method: elem(pagamenti, rem(i, 4)), reversal_of_id: nil}
  end

  # Ogni decima riga è lo storno della riga prima: importi col meno, stesso cliente, stesso pagamento e aliquota.
  # Testi corti: le nove colonne ci stanno senza andare a capo, in Chromium e nel Go (le righe hanno tutte la stessa altezza).
  riga = fn i ->
    if rem(i, 10) == 0 do
      p = base.(i - 1)
      %Entry{p | id: 100 + i, number: i, inserted_at: DateTime.add(~U[2026-11-20 08:00:00Z], i * 7 * 60, :second),
        description: "STORNO #{i - 1}", taxable_cents: -p.taxable_cents, vat_cents: -p.vat_cents,
        gross_cents: -p.gross_cents, reversal_of_id: p.id}
    else
      base.(i)
    end
  end

  casi = [
    {"chromium-riepilogo-emergenza-120.pdf",
     %Event{id: 5, started_at: ~U[2026-11-20 07:55:00Z], closed_at: ~U[2026-11-21 18:00:00Z],
       reason: "Blackout sintetico & <prova>", recorder_serial: "RT-SINT-0001"},
     Enum.map(1..120, riga),
     %{shop_name: "Bottega Sintetica", address: "Via Inventata 1", city: "Cittàfinta", fiscal_id: "00000000000",
       tax_code: "SNTBTG00A01H501X"}},
    {"chromium-riepilogo-emergenza-aperto.pdf",
     %Event{id: 6, started_at: ~U[2026-07-01 22:30:00Z], closed_at: nil, reason: "Guasto sintetico",
       recorder_serial: nil},
     [riga.(9), riga.(10)],
     nil}
  ]

  for {nome, ev, righe, profilo} <- casi do
    {:ok, pdf} = EmergencyDocuments.render_pdf(EmergencyDocuments.summary_html(ev, righe, profilo))
    IO.puts("GR_PDF:" <> nome <> ":" <> Base.encode64(pdf))
  end
  ```
- **Rotta** (`internal/web/emergenza_documenti.go`): `GET /emergenza/{evento}/cumulativo.pdf` con
  `patternRiepilogoEmergenza`, tutto il personale, senza guscio né audit, risposta comune della 185; `stampaEmergenza` è
  `print/2` per ricevuta e riepilogo (generatore guasto o uscita senza `%PDF-` → 404 comune, causa nel registro).
  `pdfRiepilogoEmergenza` è il punto dove i test sostituiscono il generatore. I pulsanti «📋 Riepilogo» e «📲 Riepilogo:
  Condividi / Stampa» della sezione «📦 Documenti dell'evento» c'erano già: compaiono ora che la rotta è registrata. La
  guardia dei pattern usa ora `{event_id}/pacchetto.pdf` come esempio sbagliato (la 188 dovrà cambiarlo ancora).
- **Banco:** scenario HTTP `emergenza-riepilogo` (solo con i dati): login che torna al riepilogo; i due pulsanti di
  `/emergenza/1`; il riepilogo dell'evento 1 della catena (anche `?download=1`, `%2B1`, `001`) con `pdf:formato`
  210x297 e `pdf:testo` confrontati fra le app (istanti importati: niente ora del giro); 404 per 999999, testo, 0, -1,
  1.5, oltre 64 bit.
- **D-185** (coordinatore, 11/12/2026): con descrizioni o clienti lunghi il Go tiene la sua impaginazione: vanno a capo
  solo Descrizione e Cliente, le parole più lunghe della colonna si spezzano, niente esce dal margine. Cambio pagina,
  intestazioni e TOTALI ripetuti possono essere diversi da Chromium (che divide le colonne in un altro modo); righe,
  importi e totali no. Con testi corti, che non vanno a capo, resta la D-24 (fixture). Fissata da
  `TestRiepilogoEmergenzaTestiLunghiD185` (descrizione e cliente di 255 caratteri con una parola senza spazi: ogni riga
  una volta, importi e TOTALI giusti, tutto dentro i margini anche a destra).
- **Altri test:** `TestRiepilogoEmergenzaRettangoliPerPagina` (per pagina uno sfondo #f4f4f4 e un filetto #ccc per riga
  della tabella, il filetto nero solo sulla prima), `TestRiepilogoEmergenzaTestataNonDaSola` (la testata non resta da sola
  in fondo alla pagina). Mutazioni provate e cadute: testata senza la prima riga, TOTALI non ripetuti, sfondo della
  testata tolto, parole lunghe non spezzate, filetti mancanti.
- EME-16 chiusa; EME-19 ed EME-20 in `vociDivise` fino alla 188 (pacchetto); nota di EME-04 aggiornata.

## Registro di emergenza: pacchetto PDF con il CSV (slice 188, EME-17)

- **Rotta** (`internal/web/emergenza_documenti.go`): `GET /emergenza/{evento}/pacchetto.pdf` con
  `patternPacchettoEmergenza`, tutto il personale, senza guscio né audit, risposta comune della 185, anche a evento
  aperto. È `package/2`: **una lettura sola** (`Registro.Riepilogo`, cioè `load/1`), il riepilogo stampato come per
  `cumulativo.pdf` (`stampaEmergenza`, «%PDF-» in testa), poi `pdf.AllegaCSV` aggiunge i byte di `emergenza.CSV` delle
  **stesse** righe (`x.Righe`): mai una seconda lettura fra pagina e CSV (`TestEmergenzaPacchettoUnaSolaLettura`: una
  riga scritta mentre il riepilogo si stampa non entra né nella pagina né nell'allegato). 200 con `application/pdf;
  charset=utf-8`, `inline` salvo `?download=` non vuoto, `filename="pacchetto-evento-<id>.pdf"`
  (`emergenza.NomePacchetto`). Allegato `evento-<id>.csv` (`NomeCSV`), descrizione `emergenza.DescrizioneCSV`
  («Corrispettivi emergenza CSV (trasmissione AdE)»), tipo `text/csv`.
- **Aggiornamento incrementale** (`internal/pdf/allegato.go`, `PdfAttachment.embed/4`): i byte del riepilogo sono il
  prefisso esatto; in coda lo stream `EmbeddedFile` (`/Subtype /text#2Fcsv`, `/Length`, `/Params /Size`), la
  `Filespec` (`/F`, `/UF`, `/Desc`, `/EF`), il catalogo riscritto con `/Names << /EmbeddedFiles … >>`, una xref con una
  sottosezione per oggetto e il trailer con `/Size`, `/Root`, `/Info` e `/ID` portati e `/Prev`. Byte per byte come lo
  standalone sul documento di `PdfFixture.classic/1` (`TestAllegaCSVComeLoStandalone`, **ragionato sul codice
  Elixir**, non misurato con un pacchetto vero dello standalone: lo misura il banco). **Rifiuto chiuso**
  (`ErrNonEstendibile` → 404 comune): startxref che non porta a una xref classica (xref a flusso), `/Encrypt` nel
  trailer, `/Names` già nel catalogo, numeri fuori misura.
- **Verificato sul motore:** gopdf scrive una xref classica, catalogo `1 0 obj` senza `/Names`, niente `/ID` e `/Info`
  come **dizionario diretto dentro il trailer** (`/Info << /Title <FEFF…> >>`). La regex di `carried/2` dello standalone
  prende solo un riferimento o un array: copiata così, il titolo sparirebbe dall'ultimo trailer. Il Go porta anche il
  dizionario diretto (`portato`). Differenza dallo standalone solo per un documento che lo standalone non produce
  (Chromium scrive `/Info 1 0 R`, portato uguale); il pacchetto fatto sul riepilogo di Chromium è provato anche lui.
- **In più dello standalone:** prima di consegnarlo il pacchetto si rilegge (`lettura.Allegati`): un allegato solo,
  con nome, `/UF`, descrizione, tipo, `/Size` e byte uguali a quelli dati; altrimenti è il rifiuto. Cambia solo un caso
  che lo standalone consegnerebbe rotto.
- **D-187** (tecnica, coordinatore, 11/12/2026): il Go porta nel trailer nuovo anche `/Info` scritto come dizionario
  diretto (gopdf), non solo come riferimento o array come `carried/2`, e rilegge il pacchetto prima di consegnarlo: se
  l'allegato riletto non è quello scritto, il 404 comune. Le condizioni della rilettura sono mutanti equivalenti finché
  lo scrittore è giusto (scritto nel commento di `AllegaCSV`), come alcuni controlli di `leggiPianoAllegato`
  (sottosezione illeggibile, testa del catalogo, catalogo senza `endobj`, `/Size` oltre int64) che la rilettura o il
  controllo successivo coprono comunque.
- **`/Info` che non si chiude:** se il dizionario diretto di `/Info` nel trailer non si chiude (`fineDizionario` dà 0),
  `portato` dà "" e il trailer nuovo non porta `/Info`: si perde solo il titolo nella scheda, mai i dati (pagina e
  allegato restano). Fissato da `TestFineDizionario`.
- **Lettore** (`internal/pdf/lettura/allegati.go`): `Allegati` (albero dei nomi `/EmbeddedFiles` con `/Names` e
  `/Kids`, profondità e numero limitati, stream decompressi con FlateDecode, stringhe di testo UTF-16BE o a byte),
  `Titolo` (`/Title` di `/Info` dell'ultimo trailer, diretto o come oggetto), `Precedente` (i byte prima dell'ultimo
  aggiornamento incrementale, fino al `%%EOF` della sezione di `/Prev`).
- **Pulsanti:** «📦 Pacchetto completo (firma)», «📲 Pacchetto: Condividi / Stampa», la frase del pacchetto e
  «Pacchetto · CSV» nello storico c'erano già e compaiono ora che la rotta è registrata (`haRotta`). La guardia dei
  pattern usa come esempio sbagliato `GET /emergenza/{event_id}/registro.pdf` (con le quattro rotte vere registrate, un
  pattern con lo stesso percorso e un altro segnaposto farebbe andare in panico il mux). `TestEmergenzaLinkDeiDocumentiUnoPerUno`
  è diventato `TestEmergenzaLinkDeiDocumenti` (non ci sono più rotte da togliere una per una).
- **Banco:** campi nuovi (`tools/banco/confronto.go`, `TestValoriAllegati`): `pdf:allegati` (com'è scritto il PDF:
  «scritto una volta» o «aggiornamento di un PDF valido con le stesse pagine», cioè `Precedente` si legge con formato e
  testo uguali al pacchetto; poi per ogni allegato nome, `/UF`, tipo, descrizione e `/Size giusto|sbagliato|assente`;
  non dipende dai dati, va nelle attese) e `pdf:allegato:<nome>` (i byte dell'allegato: dipendono dagli istanti del
  giro, si confrontano solo fra le app). Scenario HTTP `emergenza-pacchetto` (solo con i dati): login che torna al
  pacchetto; storico `/emergenza` («Pacchetto · CSV» e i due indirizzi); i pulsanti di `/emergenza/1`; il pacchetto
  dell'evento 1 della catena (`?download=1`, senza, `%2B1`, `001`) con tipo, disposizione, no-store, no-referrer,
  `pdf:formato` 210x297, `pdf:testo`, `pdf:allegati` atteso e `pdf:allegato:evento-1.csv` **identico** a quello dello
  standalone (che per costruzione è il suo `export.csv`); 404 per 999999, testo, 0, -1, 1.5, oltre 64 bit.
- **In lista dalla 185, non fatto:** `riparazione_id` pieno sul banco. La catena (`tools/banco/emergenza.go`) scrive
  solo una riga libera e il suo storno; servirebbe una terza riga legata alla busta scansionata (`create_entry/5` con il
  legame della scansione), che cambia `righeRegistro`, i conteggi della catena, i totali e le righe di
  `emergenza-lettura*`, `-csv`, `-ricevuta`, `-riepilogo` e degli avvisi d'import: una slice a sé (o la 189), con un
  giro del banco per rifare le attese. Il valore pieno resta provato dai test Go del CSV (185).
- EME-19 ed EME-20 finite (escono da `vociDivise`), ed EME-03 con loro (mancava solo il link «Pacchetto»); EME-17 in
  `vociDivise` fino alla prova di firma; nota di EME-04 aggiornata.

### Prova di firma del pacchetto (domanda J del piano T4.14, la fa Stefano)

Il banco prova che dentro il pacchetto ci sono i dati giusti, non che il programma di firma lo accetti. Prova con dati
inventati, **senza trasmettere niente**:

1. Il pacchetto con i dati sintetici è in `~/Condivisi/GestRip-Go/prova-firma-188/` (`pacchetto-sintetico.pdf` ed
   `export-sintetico.csv`, con un README): l'ha generato l'11/12/2026 un test Go temporaneo, poi cancellato, che passa
   dallo stesso gestore `GET /emergenza/{id}/pacchetto.pdf?download=1` con dati inventati (dall'istanza del banco non si
   può scaricare: nessuna porta sull'host, nessuno strumento nel container del Go).
2. Aprirlo con il lettore PDF di sempre: deve mostrare il riepilogo e, nel pannello degli allegati, `evento-1.csv` con
   la descrizione «Corrispettivi emergenza CSV (trasmissione AdE)».
3. Firmarlo con il programma di firma digitale del negozio, **con la marca temporale**, come si farebbe davvero (firma
   PAdES dentro il PDF, oppure CAdES `.p7m`: quella che si usa per la trasmissione).
4. Controllare sul file firmato: (a) il programma lo ha accettato senza errori né avvisi sul PDF; (b) la verifica della
   firma dice «valida» con la marca temporale; (c) l'allegato `evento-1.csv` c'è ancora, si apre e ha gli stessi byte
   di `export.csv` (per esempio confrontandoli con `cmp`); (d) il titolo nella scheda è «Riepilogo evento emergenza #1».
5. Se c'è ancora un pacchetto firmato dello standalone, confrontare che il programma si comporti allo stesso modo.
6. Dire l'esito al coordinatore: se tutto va, EME-17 esce da `vociDivise`; se il programma rifiuta il file o perde
   l'allegato, si guarda prima il trailer (`/Info` scritto dentro il trailer, vedi sopra) e non si firma niente di vero
   finché non è chiarito.

## Registro di emergenza: chiusura del lato tecnico (slice 189, EME-22, EME-17, EME-23; D-182, D-183, D-186)

Riga 189 del piano T4.14, senza la 184 (storno ed eliminazione, rinviata dal coordinatore l'11/12/2026): le parti che
dipendono dalla 184 restano in `vociDivise` (EME-04, EME-07, EME-10, EME-11, EME-22).

- **D-186** (Stefano, 11/12/2026, C-10 dell'Orchestratore, «b»; aggiorna la D-173): nella scansione del registro il
  numero dell'etichetta scritto **senza anno** con più buste valide (non addebitate, fuori dal cestino, non compro oro)
  è il rifiuto «Più buste corrispondono a «X»: scrivi il numero con l'anno o usa il QR.» e non si scrive niente (né la
  busta né l'audit), **anche se una sola è dell'anno in corso**, come la D-109. `buste.BustaDelNumeroScritto` chiama
  `bustaPerNumeroScelta` senza la scelta dell'anno. Col numero con l'anno («0045/26») si sceglie come prima. **Vale solo
  per il registro:** consegne, lotti e ritiri (`consegne.go`, `sceltaAnno` vero) continuano a scegliere l'anno in corso
  (D-89); la raccolta rifiutava già. Test:
  `TestScansioneNumeroScritto` (0045/25 e 0045/26), `TestEmergenzaScansioneRifiuti` (pagina). È una deviazione da una
  cosa che lo standalone non ha (lì la scansione trova solo il codice QR esatto): sul banco gira solo sul Go.
- **D-183** (Stefano via coordinatore, 09/12/2026): sulla pagina della firma (`/repairs/{id}/firma`, quella che il
  cliente vede sul tablet) il banner del registro **non** compare e l'evento corrente non si legge
  (`senzaBannerEmergenza` in `internal/web/emergenza.go`); sulle altre pagine interne resta. Lo standalone lo mostra
  (è nel guscio interno). Corrette la sezione 180 qui sopra e la ricevuta 180. Test: `TestBannerEmergenzaSullePagineInterne`
  (la firma senza banner e senza lettura, con e senza evento aperto, per titolare e dipendente). Il banco non la vede
  (nessuno scenario con un evento aperto apre la firma): nessuna riga in `bench/deviazioni.json`.
- **D-182** (coordinatore su delega di Stefano, 09/12/2026, voce 40 di `domande-aperte.md`): nella bozza della vendita i
  mesi della garanzia vuoti o di soli spazi restano il rifiuto «Campo obbligatorio.» sotto il campo
  (`internal/vendite/bozza_test.go`, `internal/web/vendita_bozza_test.go`); lo standalone, dedotto dal sorgente di Ecto
  3.14.2 e non misurato, prenderebbe in silenzio il predefinito 24. Il Go non cambia; il banco scrive sempre «12», quindi
  non la vede: nessuna riga in `bench/deviazioni.json`.
- **Voce 41** (coordinatore, 09/12/2026, raccomandazione accettata): un registro illeggibile non manda in errore le due
  pagine del backup (`/settings/backup`, `/settings/backup/ripristino`, `emergenzaIlleggibileTollerata`): lì, se la
  lettura fallisce, niente banner (l'errore va nel log); se riesce, il banner c'è come altrove. Tutte le altre pagine
  interne restano al 500 come lo standalone. Test: `TestEmergenzaRegistroGuasto`.
- **EME-22 controllata tutta** (per le azioni che il Go ha oggi): `TestAuditDelRegistroTutto` fa un giro intero (apertura
  con matricola, riga libera col cliente, scansione, riga legata alla busta, chiusura) e controlla le cinque righe
  d'audit: azione, risorsa, id, attore, esito «ok» ed **esattamente** le chiavi dei dati di `Audit.insert` dello
  standalone; mai cliente (della riga o della busta), descrizione, motivo o matricola. `TestRigaLegataSenzaAuditNonScrive`:
  se la riga d'audit non si scrive, la riga legata alla busta non si scrive e la busta resta addebitabile (le altre
  scritture lo avevano già: `TestRigaSenzaAuditNonScrive`, `TestApriEChiudiSenzaAuditNonScrivono`,
  `TestScansioneSenzaAuditOGuasta`). `emergency.entry_reversal` ed `emergency.entry_delete` arrivano con la 184.
- **Tabella dei permessi:** `TestEmergenzaPermessiConLaRotta`: le sole righe EME- senza rotta sono EME-12 ed EME-13
  (184); la 184 le toglie dal test.
- **Ricontrollo EME-01…23** contro il codice: testi, nomi dei file, intestazione del CSV e regole dell'inventario
  ritrovati; differenze tutte già scritte come D (D-172…D-187) o qui sopra. Note «Go (slice …)» proposte al
  coordinatore (le scrive lui nell'inventario).
- **EME-17 chiusa** (esce da `vociDivise`): la prova di firma J l'ha fatta Stefano l'11/12/2026 («prova di firma è tutta
  ok»); il coordinatore ha verificato la firma CAdES valida e l'allegato uguale all'export. `/Info` diretto (D-187) non
  ha dato problemi. **EME-23 chiusa**: i formati sono usati da pagine, CSV, ricevuta, riepilogo (187) e pacchetto; la
  nota di `vociDivise` diceva ancora «resto nel riepilogo (187)».
- **`stampanti_test.go`:** commenti aggiornati; `TestCondividiPDFSullePagine` non si salta più e vuole proprio le quattro
  pagine con `data-share-pdf` (scheda, storico, consegne, registro).
- **`docs/PIANO.md`:** `internal/emergenza` al posto di `internal/emergency` (incongruenza 1 del piano T4.14).
- **B1** (revisione della 188): `pdf.AllegaCSV` rifiuta (`ErrNonEstendibile`, quindi il 404 comune) una xref con voci
  (anche libere) di numero `>= /Size`: gli oggetti nuovi partono da `/Size` e le avrebbero sovrascritte. gopdf scrive
  giusto, lo standalone ha lo stesso buco. Test in `TestAllegaCSVRifiuti` (tre casi; due cadono togliendo il controllo).
- **B6** (revisione della 188): in `internal/pdf/lettura` (`apri`, `leggiXref`) un `/Prev` negativo mandava il lessico a
  una posizione negativa: **panico** (`index out of range [-1]`), provato prima della correzione da `TestPrevFuoriDalFile`.
  Ora `/Prev` `<= 0` o oltre la fine del file è un errore («/Prev fuori dal file»), e `leggiXref` controlla l'offset.
- **`TestServeOptionsAsterisco`** (instabile in CI su `cb444b6`): difetto **del test**, non del server: finiva senza
  fermare e aspettare `serve`, e la pulizia della TempDir correva mentre i lavori di `serve` (miniature, database)
  scrivevano ancora. `serve` aspetta già i suoi lavori (`lavori.Wait()`); il test ora annulla il contesto e aspetta la
  fine di `serve` prima della pulizia (provato 20 volte di fila).
- **Banco:** scenario HTTP nuovo `emergenza-numero-scritto` (solo Go, `istanza: go-telegram`, in fondo, `solo_go:
  "D-186"`, `prova_con: sintetici-import`): apre un evento, scansiona `RIP-2026-0045` (la 22/26, la più recente) e la
  addebita con una riga; poi «0045» e «45» danno il rifiuto della D-186 (restano valide la 21/26, «0045/26», e la 25/26,
  «0045/25»: col codice di prima vinceva la 21/26), «0045/25» lega la 25/26; chiude l'evento. Le buste 21, 22 e 25 sono
  quelle del passo della home (`tools/banco/home.go`). Nessuna riga nuova in `bench/deviazioni.json`.
- **Rimandati alla 189b** (indicazione del coordinatore): `riparazione_id` pieno confrontato sul banco (una riga legata a
  una busta nell'evento della catena: cambia il passo `emergenza` della catena e le attese di `emergenza-lettura`,
  `emergenza-riga`, riepilogo, pacchetto e ricevute; serve un giro del banco).

## Link pubblici spegnibili (slice 198, D-189, D-190, D-191)

Tre link pubblici che prima valevano per sempre (o per 90 giorni senza modo di fermarli) ora si spengono. Tutto solo
Go: lo standalone non ha niente di questo, e il banco lo dice con le D-189…D-191.

**Lotto delle oreficerie (D-189).**

- Migrazione `0031_link_pubblici.sql`: `lotti_avviso.token` diventa `hash_token`, l'impronta SHA-256 esadecimale del
  codice (la stessa forma di `buste.hash_token_pubblico`, `ImprontaToken`). La migrazione converte i codici già in
  chiaro con la funzione SQL `gestrip_sha256_esadecimale` (`internal/db/sha256_sql.go`, registrata in `init()` come
  funzione deterministica di modernc: le migrazioni girano in una transazione e non possono chiamare Go). Il codice in
  chiaro esiste solo nella risposta all'invio (`InviaLotto`), nel wa.me che apre WhatsApp e nel deposito in memoria
  del reinvio (`depositoReinvii`, 30 minuti): nessuna pagina interna lo rimostra. Anche i testi degli invii registrati
  (`messaggi_in_uscita.testo`, la lista «📨 Invii registrati» della scheda, che vede anche il dipendente) lo hanno
  mascherato: `registraConsegna` salva `db.MascheraLinkLotto(testo)` («…/lotto/<codice>» → «…/lotto/…»; il link /r/
  del cliente resta), la migrazione maschera le righe già scritte con la funzione SQL `gestrip_maschera_link_lotto`, e
  l'import maschera `outgoing_messages.body` con la traduzione `SenzaCodiceLotto`. `#ready-lot-gone` (pagina del lotto) e
  `#ready-lot-history-link` (storico) restano con lo stesso id e dicono come sta il link (`buste.StatoLinkLotto`):
  vale fino al …, scaduto, completato, spento dal titolare il ….
- Colonne nuove `link_inviato_il` (l'ultimo reinvio; NULL = vale `inviato_il`) e `link_spento_il` («Spegni il link»).
  La lettura pubblica (`lottoPubblico`) vuole il lotto inviato, non spento all'import (`accesso_pubblico_spento_il`),
  non chiuso, non spento dal titolare e con `coalesce(link_inviato_il, inviato_il)` più recente di 90 giorni
  (`DurataLinkLotto`; a 90 giorni esatti è già scaduto). Ogni rifiuto è il 404 «Lotto non disponibile» di un codice
  inesistente. La visita che chiude il lotto completo (ORE-15) mostra ancora «✓ Lotto completato»: il controllo è
  prima della chiusura; dalla visita dopo è il rifiuto. Quella pagina non disegna le miniature (`FotoID` nil quando
  `Completato`): il browser le chiederebbe dopo la chiusura e avrebbero il 404.
- Reinvio: `PreparaReinvio` genera il codice nuovo e lo mette nel testo; `RegistraReinvio` scrive l'impronta nuova e
  `link_inviato_il`: da lì il codice vecchio non vale. Un lotto spento non si reinvia; uno scaduto sì. Un secondo
  tocco su un messaggio già registrato riapre WhatsApp solo se il suo codice è ancora quello del lotto
  (`ReinvioInVigore`); dopo un altro reinvio o «Spegni il link» risponde «Prepara di nuovo il messaggio».
- «Spegni il link»: `POST /ready-lots/{id}/spegni-link` (pagina del lotto) e `POST
  /ready-lots/history/{id}/spegni-link` (dettaglio dello storico), `azioneDelTitolare` (CSRF, accesso, titolare; il
  dipendente torna alla sua pagina con «Solo il titolare può spegnere il link del lotto.»), `SpegniLinkLotto` con la
  riga `ready_lot.link_disabled`. Un lotto spento non si riaccende (domanda aperta per Stefano in
  `docs/domande-aperte.md`).
- Import: `token` → `hash_token` con la traduzione nuova `Impronta` (`importa.go`); le due colonne nuove sono solo Go
  (`ColonneSoloGo`). Un lotto importato chiuso o inviato da più di 90 giorni è spento dalla lettura stessa, senza
  scrivere niente all'import.

**Link dell'artigiano (D-190).**

- Colonna `buste.versione_link_artigiano` (INTEGER, 0 all'inizio, solo Go: `ColonneSoloGo`, `ValoriSoloGo` 0) e
  trigger `buste_link_artigiano_spento` (solo Go, `TriggerSoloGo`) che la alza quando `rientrata_artigiano_il` prende
  un valore nuovo e quando `artigiano_id` cambia da un artigiano a un altro o a nessuno. La prima assegnazione (da
  nessuno a un artigiano), la consegna al cliente e il rientro tolto non la alzano. «Revoca il link» (`POST
  /repairs/{id}/revoca-link-artigiano`, `azioneDelTitolare`, riga `repair.artisan_link_revoked` con `{"version":N}`)
  la alza a mano.
- Compatibilità: alla versione 0 il gettone del Go resta «g1.<ms>.<mac>» con lo stesso MAC di prima, e i link
  Phoenix dello standalone (D-87) e quelli Flask valgono come prima; dalla versione 1 il Go firma «g2.<v>.<ms>.<mac>»
  con la versione dentro il MAC, e i link Phoenix/Flask/g1 sono rifiutati. La versione si controlla nella stessa
  query della pagina (`proiezioneArtigiano`, `AND versione_link_artigiano = ?`): un gettone di una versione vecchia è
  il 404 «Riparazione non disponibile» di sempre. Così non serve sapere quando lo standalone ha firmato un link: basta
  che la busta non sia mai stata revocata, rientrata o passata ad altri.

**Link del cliente revocato (D-191).**

- `token_pubblico_revocato_il` lo scrivono «Revoca link» del titolare, la revoca per il cambio di controparte
  (`revocaPerControparte`) e l'import. Solo la prima deve fermare la rinascita, quindi la migrazione aggiunge
  `buste.token_pubblico_revocato_dal_titolare` (0/1, solo Go, l'import scrive 0): 1 solo da `RevocaLink`, 0 da
  `NuovoLink` e dalla rinascita in `garantisciLinkIn`. Il cambio di controparte su un link già revocato dal titolare
  non la tocca (scelta prudente).
- Con la colonna a 1 `garantisciLinkIn` dà `ErrLinkRevocato` invece di un link nuovo; con 0 (controparte, import) e
  per un link solo scaduto il link rinasce come prima. `mettiLink` toglie «{link}» e «{telegram_optin}» dal testo e
  l'avviso (popup, `AnnunciaRitiro`, pannello QR) parte senza link, con `AvvisoInviato.LinkRevocato`: chi lo manda
  vede «Avviso senza link: link revocato dal titolare.». Solo «Genera nuovo link» del titolare riaccende il link.
- Email di pronta e Telegram: `RevocaLink` chiude già i due canali (`tagliaCanali`, cut_off/2 dello standalone:
  l'indirizzo email si toglie, le iscrizioni Telegram si spengono) e con il link revocato il cliente non ha una pagina
  da cui iscriversi di nuovo. Quindi dopo la revoca del titolare né l'email di pronta né la notifica Telegram hanno un
  destinatario; i rami `link_revoked` / `ErrTelegramLinkRevocato` per `ErrLinkRevocato` restano solo a difesa.
- La scheda dice «revocato dal titolare: gli avvisi partono senza link finché il titolare non genera un nuovo link»
  con la colonna a 1, e «revocato: al prossimo invio ne nasce uno nuovo» (come lo standalone) con 0.

**noindex.** `conNoindex` (`internal/web/limiti.go`) mette `X-Robots-Tag: noindex, nofollow` su ogni risposta della
faccia pubblica il cui primo segmento decodificato è `r`, `stato` o `lotto` (anche 404 e rotte che non esistono), ma
non sulle foto (un segmento `foto`), come per artigiano e garanzie.

**Banco.**

- `coperturaD191` (`tools/banco/confronto.go`), stretta come `coperturaD192`: copre solo `intestazione:x-robots-tag`
  con standalone vuoto e Go «noindex, nofollow» su un percorso `/r/…`, `/stato/…` o `/lotto/…` che non sia una foto.
  Per questo `differenza` ha ora il campo `Percorso` (quello del passo). Test `TestCoperturaD191`.
- `lotto-pubblico`: tolte le attese «x-robots-tag vuoto»; la seconda visita al lotto chiuso è `solo_standalone`
  D-189 (lo standalone mostra ancora «completato») più un passo `solo_go` D-189 che vuole il 404. Sulla pagina 200
  (passo 3) `atteso_go` vuole «noindex, nofollow» dal Go: il campo nuovo `atteso_go` di un passo sulle due app guarda
  solo il Go, perché una regola di copertura da sola non vede un Go che dà il valore dello standalone (`TestAttesoGo`).
- `link`: invariato. Le revoche del passo del link sono fatte nello standalone e arrivano con l'import (colonna del
  titolare a 0), quindi la scheda del Go dice come lo standalone «revocato: al prossimo invio ne nasce uno nuovo».
- Browser: righe D-189 per `lotti-invio` (`dopo.partito`) e `lotti-reinvio` (`dettaglio.link`, ora con la data come
  `<data>`, e `dettaglio.frase`). Scenario nuovo `link-pubblici` (solo Go, con i dati, in `SUL_GO_CON_INDIRIZZO`):
  invio e reinvio del lotto (il codice vecchio dà il rifiuto), «Spegni il link» dal dettaglio dello storico, raggiunto
  dall'interfaccia, chiusura alla consegna, «Revoca il
  link» dell'artigiano (vecchio 404, nuovo «g2.1.» 200), avviso dal popup dopo la revoca del link del cliente.
- Le figure del manuale `09-storico-lotto` e la pagina del lotto non mostrano più il link: vanno rifatte al prossimo
  giro del manuale.

## Sicurezza: posta, CSP, freni e CSV (slice 200, D-194, D-195, D-196)

Piano di sicurezza, punti 4.2, 4.4, 4.7, 4.10, 4.12, 4.13 e 4.14 (ok di Stefano «per A-F» del 14/12/2026). Tutte
differenze volute dallo standalone, coperte nel banco (sotto).

**Posta in chiaro (D-194).** `uscita.ConfigSMTP.InChiaroFuori()`: sicurezza «none» con un server che non è di questo PC.
«Di questo PC» è lo stesso elenco dell'assistente per l'http (`assist.HostDiQuestaMacchina`: `localhost`, `127.0.0.1`,
`::1`, `[::1]`, `0:0:0:0:0:0:0:1`, scritti così; `127.0.0.2` o `LOCALHOST` sono «fuori», scelta prudente). `SalvaSMTP`
lo rifiuta sui valori finali, con l'errore sotto «Sicurezza» (così un salvataggio che lascia com'è una configurazione
importata è rifiutato anch'esso). `Usabile()` è falso con la posta in chiaro verso fuori: il canale si comporta come
spento-per-configurazione (stessa strada della 068/069): `Accoda` dà `ErrNonConfigurato`, il giro lascia le righe in
coda, «Manda adesso»/invio subito al negozio danno `not_configured`, la prova `ErrNonConfigurato`, l'accensione è
rifiutata. La pagina dei provider mostra la riga rossa `#smtp-plaintext` (al posto di «acceso ma non configurato»).
Corretta la sicurezza, la coda riparte da sola. Le email che nel frattempo non si sono accodate non partono
più (giro 200a: scelta del testo, non del comportamento; in pratica l'import lascia l'invio spento e con la posta in
chiaro non si riaccende, quindi il caso è quello del canale spento; tenere le email nuove in coda avrebbe mostrato al
cliente il riquadro email della D-16 senza che niente possa partire).

**Content-Security-Policy.** `cspPagine` (`internal/web/faccia.go`) sulle risposte **HTML** che passano da `Pagina`:
`default-src`, `script-src`, `style-src` solo `'self'`, `img-src 'self' data: blob:` (QR in data:, anteprime delle foto
in blob:), `media-src 'self' blob:`, `object-src 'none'`, più le due direttive di Phoenix (`base-uri`,
`frame-ancestors`). Niente `form-action`: l'iscrizione Telegram della pagina del cliente è un POST che risponde 302 a
t.me, e Chrome applica `form-action` anche ai redirect. Spostati in file statici (asset con l'impronta, come app.js):

- la registrazione del worker → `pwa.js`; lo script delle tavolozze → `tema.js` (sincrono nella testa, tavolozze scure
  e chiave negli attributi `data-scure` e `data-chiave` del tag letti con `document.currentScript`; non «data-scuri»:
  `html/template` legge un attributo con «uri» nel nome come un indirizzo e lo codifica); il `<style>` delle tavolozze
  → `temi.css`, generato da `cssTemi()` all'avvio (`caricaAsset` ha ora gli asset generati); la stampa della privacy
  → `privacy.css`;
- `onchange="this.form.requestSubmit()"` del ruolo (utenti) → `data-invia-al-cambio`; `onsubmit=confirm(…)` di
  «Disattiva» → `data-confirm` sul pulsante (già gestito da app.js); `onclick="history.back()"` di «←» dell'anteprima
  del cliente → `data-indietro`; i due gestori nuovi sono in app.js, delegati dal documento;
- il processore dell'AudioWorklet del dettato, che nasceva da un `Blob` (`blob:` non è in `script-src`) →
  `processore-audio.js`, il cui indirizzo app.js riceve dal segnaposto `"__PROCESSORE__"` come jsQR.

Solo HTML (giro 200a): `Pagina` mette la CSP dello standalone (`cspStandalone`) e `rispostaConCSP` la sostituisce con
`cspPagine` quando partono le intestazioni, se il Content-Type è `text/html` (o, se manca e net/http lo indovinerà,
se il primo pezzo del corpo è HTML). PDF (ricevuta, etichette, scheda, report, documenti d'emergenza), CSV, immagini,
JSON, redirect senza corpo e il rifiuto pubblico (testo senza tipo) tengono la CSP di prima: `object-src 'none'` su un
PDF può lasciare bianco il visore di Chrome ed Edge. L'involucro ha `Unwrap`, così `http.NewResponseController`
(scadenze, Flush) arriva ancora alla connessione. Test `TestCSPSoloSulleRisposteHTML`, `TestCSPDelPDFEDellaPagina`.

Gli attributi `style="…"` restano (`style-src-attr 'unsafe-inline'`) solo per i colori scelti dal titolare (la barra
della 172 e la sua anteprima) e i campioni delle tavolozze; uno stile in un attributo non esegue codice. Le misure
fisse della pagina della firma sono classi `firma-…` di app.css dal giro 200a (`TestFirmaSenzaStiliNegliAttributi`). Le modifiche da script (`elemento.style.x = …`) non sono toccate dalla CSP.
`TestModelliSenzaScriptInline` scorre tutti i modelli: un `<script>` senza `src="{{asset …}}"`, un attributo `on…=` o
un `<style>` lo fanno fallire.

**nosniff.** `X-Content-Type-Options: nosniff` lo mette `faccia()` su ogni risposta: logo, icone, asset, worker,
manifest, 404 e pagine d'errore compresi (prima solo le pagine).

**Server web.** `WriteTimeout` = `web.TempoScrittura`, 5 minuti, misurato dalla fine della testa: l'assistente aspetta
il modello fino a 90 s dentro la richiesta, la trascrizione 35 s, e un PDF o una foto intera arrivano a
un telefono lento in meno di cinque minuti (25 MiB, il caricamento più grande, a 1 Mbit/s sono circa 3,5 minuti). I caricamenti lunghi (`allungaLettura`: foto, coda delle
foto, logo, clip del dettato, foto della vendita) spostano a ogni pezzo anche la scadenza di scrittura, così contano
dall'ultimo pezzo arrivato. Non c'è streaming. Login: si prenota prima il posto dell'indirizzo; con l'indirizzo
bloccato il posto dell'account non si prenota (si legge con `Bloccato`), così uno spray di email da un indirizzo
bloccato non crea chiavi nel limitatore (`TestIndirizzoBloccatoNonCreaVoci`).

**CSV del registro di emergenza.** `testoCSV` (`internal/emergenza/documenti.go`) mette un apostrofo davanti alle
celle di testo (descrizione, pagamento, cliente) che cominciano con `=`, `+`, `-`, `@` dopo eventuali spazi, tab, CR o
LF, o che cominciano con un tab o un CR: Excel e LibreOffice le leggerebbero come formula. L'apostrofo è il segno che i
fogli di calcolo già capiscono come «testo» e la cella resta leggibile. Gli importi (scritti dal programma, anche
negativi negli storni) non si toccano mai. Differenza dallo standalone solo per celle che iniziano così.

**Molti errori di password (solo Go).** `accounts.Recupero.PasswordSbagliata`, chiamata dal login a ogni password
davvero controllata e sbagliata (non dai rifiuti del limitatore): in memoria, per account attivo con password (un'email
inventata non conta e non resta), finestra che scorre di un'ora; al 20º errore parte un avviso al negozio (Telegram,
poi email, come l'avviso «password cambiata» della 174), al più uno all'ora per account, con l'account e il numero di
indirizzi diversi. Riga `security.login_failures_notice` dell'attore `system` (canale, errori, indirizzi: mai gli
indirizzi stessi). Non blocca niente. Un riavvio azzera i conti.

**Vecchi link `?pw=` (D-195).** `buste.frenoCodici`: per busta, 5 codici sbagliati in un'ora (finestra che scorre,
da qualunque indirizzo) fermano i codici `?pw=` di quella busta per un'ora; fermata, il codice non si verifica nemmeno
e la risposta è quella di uno sbagliato (404 «Riparazione non disponibile», riga `repair.legacy_public_denied` senza
busta; su una busta revocata il codice giusto non mostra più «Link non più attivo»). Vale per pagina, poll, messaggio e
iscrizioni email/Telegram (tutte passano da `credenzialeValida`). I link firmati `?t=&exp=` non si indovinano e non
sono frenati. Durante il blocco gli sbagliati non contano; all'inizio una riga `security.legacy_code_blocked` con la
busta, scritta in disparte (`Buste.disparte`, come il recupero: il quinto errore non aspetta la scrittura). In memoria;
un riavvio azzera.

Dal giro 200a ogni verifica è un posto prenotato sotto un solo lucchetto, come `ratelimit.Prenota`: posti = errori
della finestra + verifiche in corso, al più 5; il posto torna libero se il codice è giusto (o se apre una firma) e
diventa un errore se è sbagliato. Senza posto la richiesta ha la risposta dello sbagliato senza verifica: richieste
mandate insieme non verificano più di cinque codici per blocco (`TestFrenoCodiciInParallelo`). La pulizia delle buste
finite (senza blocco, senza errori nella finestra, senza verifiche in corso) gira al più una volta al minuto.

**Nome della tailnet.** Tolto dai documenti con `<server>.<tailnet>.ts.net`; la storia di git resta com'è (D-196).

**govulncheck (D-196).** Job `vulnerabilita` della CI, a sé (vedi «Strumenti a versione fissata»). **Bloccante dalla
201c** (Stefano, 16/12/2026: «sì, rendi bloccante il controllo vulnerabilità»): senza `continue-on-error`, quindi un job
rosso fa rossa la CI. Fallisce solo per una vulnerabilità nel codice che il programma **chiama davvero** (uscita 3).
Quelle che stanno solo in un modulo richiesto e non toccano il nostro codice, come GO-2026-5932 (`x/crypto/openpgp`, non
importato), compaiono nel testo ma non lo fanno fallire. **Se diventa rosso:**
1. si legge il rapporto (`go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 -tags nodynamic -show verbose ./...`) per
   vedere quale funzione nostra arriva al codice vulnerabile;
2. se c'è la correzione (Go o modulo più nuovo) si fa una slice di aggiornamento, come la 201a;
3. se non c'è o il caso non ci riguarda davvero, si porta al coordinatore e a Stefano con le prove, e la decisione si
   scrive.

**Non** si rimette `continue-on-error`, e non si esclude un pacchetto di nascosto per far tornare verde il job.

**Banco.**

- `coperturaD205` (`tools/banco/confronto.go`), stretta come `coperturaD192`: copre solo la CSP dello standalone →
  `cspGo` (copia di `cspPagine`: se cambia una, va cambiata l'altra), `x-content-type-options` vuota → «nosniff»,
  `presenza:x-content-type-options` «assente» → «presente», e `attributo:fab-back:onclick` «history.back()» →
  «(senza attributo)». La CSP è coperta solo se la risposta del Go è HTML: `differenza.TipoGo` porta il Content-Type
del Go (giro 200a). `TestCoperturaD205`, `TestDifferenzaConIlTipoDelGo`. La regola si presenta come «D-205 (CSP e nosniff)»: la D-205 (coordinatore,
  15/12/2026) raccoglie le differenze volute della slice 200.
- `branding-lettura`: «nosniff assente» passa da `atteso` ad `atteso_go` «presente».
- Scenario nuovo `codici-storici-freno` (in fondo, con i dati importati): la busta revocata 3/26, cinque codici
  sbagliati, poi il giusto: lo standalone dà 410 «Link non più attivo», il Go 404 (righe D-195 in
  `bench/deviazioni.json`); il link firmato della stessa busta e il codice della 4/26 non sono toccati.
- Giro 200a, righe D-205 in `bench/deviazioni.json`: `guscio-titolare` passi 0, 2, 3 (`testo:/sw.js`, e
  `testo:data-tema` su 2 e 3: standalone «presente», Go «assente») con `atteso_go` che la pagina carichi
  `/assets/pwa-`, `/assets/tema-` e `data-scure="crepuscolo notte ambra"`; `portale-privacy` passo 8 (`testo:@page
  { size: A4; margin: 10mm; }` e `testo:@media print`) con `atteso_go` `/assets/privacy-`; `firma` passi 20, 22, 26,
  52: i quattro `attributo:…:style` (valore dello standalone → «(senza attributo)»), tolti da `atteso_dati`.
- Browser `provider-posta`: passo `chiaro` (server esterno con «Nessuna»): lo standalone salva, il Go rifiuta (righe
  D-194).

## Modelli dell'IA: catalogo e scaricamento (slice 202, T5.1)

- **Dove:** `internal/modelli` (`catalogo.go` e `catalogo.json`, `scarica.go`, `verifica.go`, `sistema_linux.go`),
  `cmd/gestrip/modelli.go` (il comando). Chi decide: **PIANO §1.9** (`/var/lib/gestrip-models/`, modelli verificati
  per SHA-256, fuori dal backup) e il piano della T5.1 (riga 202, scelta tecnica 2 / D-204: rete solo con la libreria
  standard). Lo standalone non scarica modelli: niente da copiare.
- **Catalogo:** `internal/modelli/catalogo.json`, dentro il binario (`//go:embed`), JSON
  `{"versione": 1, "modelli": [{"nome", "file", "url", "dimensione", "sha256", "licenza"}]}`. Si rifiuta **tutto** per una
  voce sbagliata: campi sconosciuti, versione diversa da 1, nome fuori da `[a-z0-9][a-z0-9._-]{0,63}`, file con cartelle,
  nascosto o che finisce con `.parziale`, indirizzo non `https`, senza host, con utente/password o frammento, dimensione
  fuori da 1 byte-1 TiB, SHA-256 che non è di 64 cifre esadecimali **minuscole**, licenza vuota o su più righe, nome o
  file doppi. **Oggi è vuoto:** nel repo non ci sono indirizzo e impronta verificati di un modello, e il modello della v1
  si sceglie con la 205 e la 207 (D-198). Una voce nuova si scrive solo con l'impronta presa da una fonte verificata (la
  pagina del file sul sito del modello, o lo SHA-256 di un file già provato sul banco), mai calcolata da un download non
  controllato. `-catalogo FILE` usa un altro file (per provare un candidato prima che entri nel repo).
- **Comando:** `gestrip modelli elenco|scarica|verifica [-cartella CARTELLA] [-config FILE] [-catalogo FILE] [NOME]` (le
  opzioni prima del nome; senza `-cartella`, dalla slice 203, la riga `modelli_cartella` del file dell'apparecchio
  `-config`, di default `/etc/gestrip/apparecchio.conf`, letto solo nella forma; senza riga né file
  `/var/lib/gestrip-models`; un file dell'apparecchio rotto è un errore, uscita 1). `elenco` dice per ogni voce file, dimensione, licenza e se
  il file c'è (senza verificarlo), se c'è uno scaricamento a metà o se il file non si legge (per esempio «permesso
  negato»: mai «non scaricato» per un errore); `scarica NOME` scarica e verifica (avanzamento ogni
  10% su stderr); `verifica [NOME]` ricalcola dimensione e SHA-256 senza scrivere. Uscita **2** per un uso sbagliato o
  un nome che il catalogo non ha, **1** per un catalogo sbagliato, uno scaricamento non riuscito o interrotto (il
  messaggio dice di quanto e come riprendere), una verifica con un file diverso dal catalogo (o, chiesto per nome, un
  modello assente), **0** altrimenti. Non apre il database e non legge segreti.
- **Scaricamento (`Scaricatore.Scarica`):**
  1. cartella creata 0700 se manca; un collegamento, un file o una cartella scrivibile dal gruppo o da altri si rifiutano
     (`ErrCartella`), e così una cartella **di un altro utente**: il comando va lanciato come il proprietario (l'utente
     del servizio), non con `sudo`, che lascerebbe modelli di root illeggibili dal servizio. È un rifiuto e non un
     avviso, come per le chiavi del backup (file dell'utente del programma). Flock esclusivo della cartella, senza
     aspettare (`ErrOccupata`: uno scaricamento alla volta);
  2. il file finale: **buono → non si tocca** (né byte, né permessi, né ora: `GiaPresente`); **diverso** (impronta,
     dimensione, collegamento, cartella) → `ErrFinaleDiverso` «non lo sovrascrivo; spostalo o cancellalo a mano», senza
     rete;
  3. `<file>.parziale` accanto (0600, `O_NOFOLLOW`): i byte che ci sono si tengono, più lunghi del catalogo si buttano;
     un .parziale rimasto senza scrittura (0400) si apre in sola lettura, si rimette a 0600 dal descrittore e si riapre
     (revisione M1);
     spazio libero (statfs, iniettabile) ≥ parte che manca + `Margine` (512 MiB di default), altrimenti `ErrSpazio`
     prima di ogni richiesta;
  4. GET con `Accept-Encoding: identity` (e trasporto senza compressione) e, se c'è un .parziale, `Range: bytes=N-`.
     **200** → il server non riprende: si tronca e si riparte da zero (Content-Length, se c'è, deve essere la dimensione
     del catalogo; `Esito.Ripresi` torna 0). **206** → solo con `Content-Range: bytes N-B/T` dove N è il punto di
     ripresa, T la dimensione del catalogo, B dentro il file, Content-Length (se c'è) = B-N+1; si legge **fino a B e non
     oltre** (un 206 più corto del resto del file va bene: si chiede il pezzo dopo), e se il corpo ne ha di più
     `ErrTroppoLungo` senza toccare quello scritto. **416** alla ripresa (revisione M2): con `Content-Range: bytes */T`
     e T del catalogo si ritenta senza troncare, e solo al secondo 416 di fila si riparte da zero; con un altro T è
     `ErrRisposta`, senza ritentare né toccare il .parziale; senza Content-Range leggibile si riparte da zero. Altro →
     `ErrRisposta` (5xx, 408 e 429 si ritentano, gli altri no). Un certificato TLS rifiutato non si ritenta. Si scrive
     con `WriteAt` e **mai oltre la dimensione** del catalogo; se con un 200 dopo l'ultimo byte il server ne ha altri,
     `ErrTroppoLungo` e il .parziale si svuota;
  5. tentativi: uno che porta il file **oltre il massimo già raggiunto** azzera il conto (un server senza Range che cade
     sempre allo stesso punto non fa progressi); `Tentativi` di fila senza progressi (5) con attese 2 s, 4 s, …
     (`clock.Aspetta`), poi `*Interrotto` con i byte fatti (il .parziale resta e il prossimo `scarica` riprende); `fsync`
     a fine tentativo. Senza un byte per `Inattivita` (2 min) il tentativo si chiude (`ErrInattivo`); niente timeout
     totale (un modello può volere ore), timeout di handshake TLS 30 s e delle intestazioni 1 min; un client per chiamata,
     con le connessioni inattive chiuse alla fine. Contesto annullato
     (Ctrl-C, SIGTERM) → `*Interrotto` subito;
  6. **rinvii** solo verso `https` senza credenziali, al più 9: la richiesta dopo il decimo rinvio non parte (`ErrRinvio`, senza altri tentativi): il Range passa;
  7. a file intero **SHA-256 ricalcolato dal disco**: diverso → il .parziale si toglie, `ErrImpronta`; uguale → fsync,
     rinomina che non sovrascrive (renameat2 `RENAME_NOREPLACE`, ripiego link+unlink come il backup:
     `disco.RinominaConRipiego` dalla 222b), **poi** 0400 e fsync sul descrittore ancora aperto, fsync della
     cartella. Fino alla rinomina il .parziale resta 0600: dopo un blackout, o se il file finale è comparso nel
     frattempo (`ErrFinaleDiverso`, «spostato o tolto l'altro, rilancia»), il giro dopo lo riverifica e lo
     pubblica senza rete. Un blackout fra la rinomina e il chmod lascia il modello 0600, buono lo stesso (`Verifica`
     non guarda i permessi). Un .parziale vuoto lasciato da un errore si toglie. `Verifica` apre il file con
     `O_NONBLOCK` (una FIFO comparsa fra lo stat e l'apertura non lo blocca).
- **Permessi:** come i media (file 0400, cartella 0700). Sull'apparecchio la cartella la crea l'installer (T5.4) per
  l'utente del servizio, che è anche quello che avvia i sidecar.
- **Test:** `internal/modelli/catalogo_test.go` (catalogo del repo, voci malformate una per una) e
  `scarica_linux_test.go` con server `httptest` TLS (mai rete esterna): taglio a metà e ripresa con Range (anche nella
  stessa chiamata), server senza Range, nove Content-Range sbagliati, file più lungo (con e senza Content-Length),
  impronta sbagliata, .parziale intero, oltre la dimensione o collegamento, spazio insufficiente (giusto al byte),
  modello buono intatto, finale diverso non sovrascritto (anche comparso prima della rinomina), annullamento, server
  muto, rinvio verso http (il server in chiaro non riceve niente), rinvii in giro, 503/404/416, lucchetto, cartelle
  insicure; dopo la revisione: .parziale a 0400 ripreso (M1), 416 con e senza totale e due di fila (M2), 206 oltre il
  suo Content-Range e 206 a pezzi (B1), server senza Range che cade sempre (B3), client di default con il solo
  certificato di httptest aggiunto (`ritocca`, B6), certificato rifiutato non ritentato, cartella di un altro utente;
  `cmd/gestrip/modelli_linux_test.go`
  (opzioni, comando nel processo, processo vero con i codici d'uscita).

## Configurazione della macchina

`/etc/gestrip/apparecchio.conf` (`-config` per un altro percorso), scritto dall'installer, fuori
dal database e dal backup (`internal/apparecchio`). Righe `chiave = valore`, commenti con `#`:

- `indirizzo_interno = https://host[:porta]`: link di reset e inviti (slice 011b);
- `indirizzo_pubblico = https://host[:porta]`: link cliente `/r/<token>` di una busta nuova
  (slice 031). Se manca, `serve` parte e la home, dopo il salvataggio, dice che il link non si
  può mostrare.
- `backup_chiavetta = /punto/di/montaggio`: la chiavetta del backup notturno (slice 124; percorso assoluto e pulito,
  non la radice). Senza la riga il backup notturno non è configurato.
- `aggiornamenti_canale = stabile|beta` e `aggiornamenti_indirizzo = https://host[:porta][/percorso]`: il canale e il
  server degli aggiornamenti da internet (slice 213, sezione «Aggiornamenti da internet»). Senza il canale vale
  `stabile`; senza l'indirizzo (nessun valore predefinito) il controllo è spento e non c'è nessuna connessione. Esempio,
  da scrivere solo quando il server c'è:

  ```
  # aggiornamenti_canale = stabile
  # aggiornamenti_indirizzo = https://server-degli-aggiornamenti.example/gestrip
  ```
- `demo = si|no`: il modo demo, solo con il database del negozio finto (slice 268, D-263). Sul PC del negozio la riga non c'è.
- `demo_ricambio = 2h`: ogni quanto la demo si azzera, obbligatoria con `demo = si` (slice 270, D-267).
- `sidecar_estrazione_modello`, `sidecar_estrazione_programma`, `sidecar_estrazione_porta`, `sidecar_estrazione_salute`
  e `modelli_cartella` (la ricetta fissa dell'estrazione, slice 203), `sidecar_trascrizione`, `sidecar_trascrizione_porta`,
  `sidecar_trascrizione_salute` (riga libera, slice 111): i sidecar dell'IA che `serve` avvia (sezioni «Sidecar
  dell'IA» e «Ricetta fissa dell'estrazione»); senza righe nessuno. La vecchia riga `sidecar_estrazione = …` si rifiuta.
  Le regole di forma dei due indirizzi qui sotto non valgono per queste righe.

Stesse regole di forma per le due righe (https, host valido, porta 1-65535, niente percorso né
query, 443 omessa). Una chiave sconosciuta o ripetuta, o un indirizzo sbagliato, ferma l'avvio.
Il file si legge solo all'avvio. I link non si costruiscono mai sull'`Host` della richiesta.
Dalla slice 200 il file deve essere il file stesso (aperto senza seguire link e senza restare appeso su una FIFO, come
i segreti), regolare, e **non scrivibile dal gruppo né dagli altri** (`Perm()&0o022`): chi lo cambia sceglie gli
indirizzi dei link e i programmi dei sidecar. Leggibile da tutti va bene (0644). L'errore dice il comando
(`sudo chmod go-w …`); «non un link» solo quando l'apertura fallisce per il link (ELOOP di O_NOFOLLOW), altrimenti
l'errore vero (permesso negato, …); un file vuoto è una configurazione valida senza righe, uno che
manca è `Assente`: sul PC del negozio `serve` si ferma con la pagina di blocco (slice 292, D-298).

## Opzioni di `gestrip serve` solo per sviluppo e banco

Sull'apparecchio `serve` rifiuta di partire se i dati non stanno su un volume cifrato LUKS (OPS-12)
o se una faccia (`-interna`, `-pubblica`) non ascolta su loopback. I messaggi di rifiuto **non
nominano** le opzioni che spengono i controlli (decisione di Stefano, 30/10/2026): sono scritte
solo qui. Chi le usa riceve un avviso «ATTENZIONE … mai sul PC del negozio» a ogni avvio.

- `-senza-volume-cifrato`: salta il controllo del volume cifrato. Per lo sviluppo su un disco in
  chiaro, per il banco (`tools/banco/istanza.go`) e per gli import di prova in tmpfs.
- `-ascolto-non-locale`: lascia le facce ascoltare fuori da loopback. Serve al banco, dove Caddy
  raggiunge il Go da un altro container (`0.0.0.0:27101`, `0.0.0.0:27102`). Senza l'opzione si
  accettano solo un IP scritto in 127.0.0.0/8 o `::1`, oppure `localhost` (nessun nome si
  risolve; dopo l'apertura `serve` controlla anche l'indirizzo vero). La sola porta (`:27101`)
  vuol dire tutte le interfacce, quindi è rifiutata.

- `-comandi-stampa <cartella assoluta>` (slice 046): la cartella di `lp`, `lpstat` e `lpoptions`
  della stampa diretta, al posto di `/usr/bin`. Il banco la fa puntare ai comandi finti di
  `tools/banco/stampa.go`, montati in sola lettura in `/stampa-finta`; il container del Go non ha
  CUPS. Non spegne nessun controllo, quindi niente avviso.

- `-senza-lavori-automatici` (slice 094): il pianificatore dei lavori automatici (ritardi, solleciti, briefing) non
  parte, così nessuna riga di `esecuzioni_lavori` né messaggio nasce da solo a seconda dell'ora del giro. Dalla 124
  non parte nemmeno il backup notturno (nel banco comunque non configurato: nessun `backup_chiavetta`); la pulizia
  delle cartelle temporanee all'avvio e «Esegui adesso» del backup restano. Il banco la
  passa ai due Go (`tools/banco/istanza.go`, `gotelegram.go`). «Esegui adesso» (098) resta. Avviso «ATTENZIONE …
  mai sul PC del negozio» a ogni avvio.

Le due opzioni dei controlli compaiono in `gestrip serve -h` e negli errori delle opzioni (li scrive il pacchetto
`flag`), non nella riga d'uso. È voluto: il repository è pubblico, quindi nasconderle non
servirebbe; conta che i messaggi di rifiuto non le nominino.

Uno stop (SIGTERM, SIGINT) che arriva mentre `serve` si avvia, prima di «in ascolto», chiude
pulito: riga `gestrip: fermato durante l'avvio` ed esce con 0. È uno stop solo se l'errore viene
**soltanto** dal contesto: lo stop insieme a un errore vero (per esempio una copia di backup
«da togliere a mano») resta un'uscita 1 con l'errore stampato, e così ogni altro errore dell'avvio.
Nel percorso d'avvio gli errori che possono venire dal contesto si avvolgono con `%w`, mai `%v`,
altrimenti lo stop diventa un errore. I test fermano l'avvio a metà con `inAvvio` (in processo) o
con `GESTRIP_TEST_AVVIO_FERMO=1` (processo figlio, `cmd/gestrip/figlio_linux_test.go`).

I limiti di vita e le attese dei figli dei test (`internal/figlitest`) si misurano sulla lettura
monotona del sistema (`clock.Parti`, `Partenza.Trascorso`, `clock.Resta`; slice 055d, dubbio 2 della
051b): un salto dell'ora (timesyncd all'avvio) non li accorcia né li allunga. `clock.Sistema.Adesso`
resta sull'ora del muro in UTC, che è quella da salvare e mostrare.

Un SIGTERM che arriva nei primissimi istanti (circa i primi 70 ms, mentre si inizializzano i
pacchetti, prima di `signal.NotifyContext`) non passa da `serve`: il processo muore per il segnale
(stato 143, nessuna riga). Per systemd, che lo ha mandato, è comunque una fine pulita.

## Stampa diretta CUPS (slice 046)

- Tutto passa da `internal/printing`: l'interfaccia `Printer` (`List`, `Print`), `CUPS` con i comandi
  e `Finta` per i test. Nessun altro pacchetto lancia `lp`.
- I comandi si lanciano **senza shell**, con il percorso assoluto (`/usr/bin`, o `-comandi-stampa`),
  gli argomenti separati, l'ambiente fisso (`LC_ALL=C`, `LANG=C`, `PATH=/usr/bin:/bin`, niente
  `HOME`) e un tempo massimo (10 s per gli elenchi, 30 s per `lp`). Il PDF va a `lp` sullo standard
  input: nessun file temporaneo con i dati.
- Una coda si passa a `lp` solo se `printing.CodaValida` (niente `-` in testa, niente spazi né `/`);
  le opzioni solo dopo `printing.LeggiOpzioni` (una per `-o`, `PageSize` e simili vietati: il formato
  lo calcola `FormatoPagina` dai millimetri del documento).
- «A buon fine» vuol dire `lp` uscito con 0 **e** la riga `request id is <coda>-<n> (… file(s))`; ogni
  altra risposta è un `Rifiuto`. Il lavoro non sta mai dentro una transazione: si manda prima, e solo
  un lavoro accettato scrive contatore e audit (in una transazione sola).
- **Un `gestrip serve` senza `-comandi-stampa` usa i comandi CUPS veri di `/usr/bin`**: su una
  macchina di sviluppo con stampanti vere (pc-fisso) va sempre avviato con `-comandi-stampa` verso
  una cartella di comandi finti (per esempio quelli di `tools/banco/stampa.go`), altrimenti
  «Stampanti» elenca e «🖨 Stampa» manda lavori alle code vere.
- Il tempo scaduto uccide tutto il gruppo di processi del comando (`Setpgid` e `Cancel` con
  `kill(-pid)`), anche i figli e i nipoti.
- **Nei messaggi per chi usa GestRip si dice «stampante», mai «CUPS»** (slice 055d, punto 5 della 049):
  «la stampante non risponde.», «Le stampanti non rispondono», «(non trovata nel computer)». CUPS resta
  nei registri, nel codice e nel glossario del manuale. Il segnaposto del campo «Opzioni» cambia con la
  stampante (`segnapostoOpzioni`): le prime due opzioni che la stampante scelta dichiara, con il loro
  valore di adesso; senza, un esempio per tipo («MediaTracking=Gap Darkness=8» per le etichette QR,
  «Darkness=12 PrintSpeed=3» per l'etichetta busta).
- **Le etichette della consegna all'artigiano (slice 078, D-09)** vanno alla stampante dell'etichetta busta, con
  le sue opzioni: sono la stessa 76×127, una pagina per busta, in un lavoro solo. «🖨 Stampa e conferma» conferma la
  consegna solo se il lavoro è accettato (`handover.labels_printed` con gli id stampati e `handover.confirmed` in una
  transazione; mai una conferma da 0: una consegna senza buste da timbrare non stampa); senza stampante scelta il
  pulsante è il link al PDF e conferma, come lo standalone. Il modulo porta il modo con cui la pagina è stata
  disegnata: se la stampante è cambiata intanto, né stampa né conferma. Un lavoro accettato e una conferma non
  scritta lasciano la traccia `handover.labels_printed` con esito `not_confirmed`.
- **Mai una coda CUPS vera nei test né nel banco.** I test di `internal/printing` scrivono comandi
  finti (sh) in una cartella temporanea e controllano che `CUPS` punti lì; i test web usano
  `printing.Finta`; il banco monta i comandi finti. Su pc-fisso ci sono stampanti vere: niente prove a
  mano con `/usr/bin/lp`.

## Modo di lavorare: via per tappa

Stefano dà il via a una **tappa** (o a una parte di tappa), non alla singola slice. Nel via ci sono
cosa è autorizzato e dove fermarsi. Dentro la tappa si lavora una slice dopo l'altra, senza aspettare.

### Ogni slice

- Test prima rossi, poi il codice; `scripts/check` verde prima della review.
- Review indipendente, mutazioni (contano come uccise solo quelle che compilano).
- Ricevuta in `docs/slices/`, ripresa in `docs/handoff/` già committata, nota su Jarvis, push su origin.
- Nella ricevuta una sezione **«Per il manuale»** (Stefano, 03/11/2026): 3-8 righe in frasi semplici
  con i comportamenti visibili a chi usa il programma, introdotti o cambiati dalla slice (per
  esempio «al massimo 4 foto per volta», «Riprova»). È la base della slice del manuale a fine tappa
  (PIANO, «Manuale d'uso»). Se la slice non cambia niente di visibile, lo si scrive.
- Copie dell'inventario privato: solo come rete di sicurezza durante la slice, cancellate a fine
  slice (Stefano, 03/11/2026).
- Una riga in `~/Condivisi/GestRip-Go/avanzamento.md`: data e ora, slice, commit, voci chiuse e
  parziali, mutazioni, esito della review in breve, temporanei eliminabili.
- **Banco e revisione (coordinatore, 15/11/2026, dopo il banco s085p):** il banco non si lancia mentre il revisore fa
  girare le mutazioni o altri `go test` (CPU occupata, tempi falsati, giro da rifare: in s085p una corsa dello script
  in `anagrafica-artigiani`); in parallelo alla revisione va bene solo quando il revisore legge soltanto. Il banco si
  lancia solo con il «memoria libera» del coordinatore e la guardia sotto 10 GB, e a giro finito si scrive «banco
  finito» prima del commit.
- **Esito del banco e copertura (coordinatore, 15/11/2026):** l'esito del giro finale del banco si salva fuori
  dall'istanza e si passa a `scripts/check` (`GESTRIP_BANCO_ESITO`) **prima** di `banco giu`, così la copertura del
  resoconto è quella vera.
- **Slice senza banco (coordinatore, 16/11/2026):** se all'ora del banco il coordinatore non ha dato il «memoria
  libera», la slice si committa solo in locale con «banco da fare» nella ricevuta, senza push; push, copertura e riga
  di avanzamento dopo il giro verde (una correzione è un commit in più prima del push). Al massimo una slice in questo
  stato: alla seconda ci si ferma e lo si dice al coordinatore.
- **Banco caduto solo per la nota 8 (Stefano, 06/12/2026):** il giro cade «solo per la nota 8» quando valgono tutte
  insieme: HTTP verde; Go conforme alle attese (nessuna differenza inattesa né errore dal lato Go); «database is
  locked»/«Database busy» nel log dello standalone dentro l'intervallo dello scenario caduto; scenario estraneo alla
  slice. Allora si rilancia una volta su un'istanza nuova. Se ricade così, gli estratti (righe del log, senza token) vanno
  al coordinatore: se lui conferma le condizioni, la slice si pubblica senza chiedere a Stefano e la caduta va in lista
  (riga di avanzamento e ricevuta). Se manca anche una sola condizione, decide Stefano come prima.
- I temporanei usa e getta della slice si cancellano dopo il commit. Restano `history-backup/` e
  tutto ciò che contiene dati o copie di documenti; il README della cartella si aggiorna sempre.

### Chi fa cosa

- La sessione principale **coordina**: scrive i brief, decide le correzioni, scrive ricevuta e
  ripresa, fa commit e push.
- I sottoagenti lavorano, uno alla volta per slice, mai in parallelo sullo stesso codice:
  - **implementazione**: brief che sta in piedi da solo (voci, file da leggere, regole del metodo e
    del repo pubblico, cosa restituire: file toccati, test, dubbi, comportamenti misurati e solo
    ragionati);
  - **review**: un agente diverso, che riceve il codice e le voci, non le conclusioni;
  - **mutazioni e banco**: si possono affidare, l'esito si controlla.
- La sessione principale **rilancia di persona** `scripts/check` e il banco, legge `git diff --stat`
  e i punti critici. Un «verde» riportato da un sottoagente non basta.
- Le decisioni di prodotto non le prende mai un sottoagente.

### Quando ci si ferma comunque

- **Decisione di prodotto**: un comportamento non scritto nell'inventario, una differenza dallo
  standalone che non è una D-xx approvata, un caso dubbio. La domanda va in
  `docs/domande-aperte.md` con la raccomandazione; se il resto non dipende dalla risposta, si va
  avanti con il resto.
- **Bug dello standalone**: il caso, con la prova se misurata, va in `docs/domande-aperte.md`; non si
  copia e non si corregge nel Go senza decisione. Se tocca la sicurezza in produzione ci si ferma
  subito.
- **Sempre prima chiedere**: dati veri, produzione, otto-vps fuori da `~/git/gestrip-go.git`,
  servizi di pc-fisso, sudo, pacchetti di sistema, repo GitHub o pubblicazione.
- Una review con un problema **ALTA** che non si chiude nella stessa slice.
- `scripts/check` o il banco rossi senza una causa capita dopo un tentativo serio di diagnosi.
- Contesto oltre circa 600k: si finisce la slice in corso, si scrive la ripresa e si chiede una
  sessione nuova.
- Fine della tappa autorizzata.

### Resoconto quando ci si ferma

Breve, in italiano semplice: cosa è chiuso (voci e commit), cosa è parziale e perché, le domande
aperte con la raccomandazione, cosa serve da Stefano, percentuale delle voci v1 chiuse.
Niente controlli programmati e niente messaggi automatici da parte della sessione del porting.

## Licenze dei componenti di terzi (slice 206)

- `THIRD_PARTY_NOTICES` (radice del repo) elenca le licenze di tutto ciò che sta nel binario `gestrip` (moduli Go
  linkati con `CGO_ENABLED=0 -tags nodynamic`, la toolchain di Go, il codice di terzi dentro i moduli, caratteri e
  jsQR), di llama.cpp e dei modelli del catalogo. Si genera con `go run ./tools/notices` dalla radice; **non si
  modifica a mano**.
- Dopo ogni cambio di `go.mod`, di un file incorporato o del catalogo: se il test di `tools/notices` è rosso,
  ricontrolla la licenza del componente, aggiorna `tools/notices/elenco.go` e rigenera. Il test cade anche quando
  cambia solo la versione di un modulo (coordinatore, 17/12/2026): le licenze possono cambiare fra una versione e
  l'altra.
- Qualunque file del repo con LICENSE o LICENCE nel nome, o che si chiama COPYING, NOTICE, PATENTS o COPYRIGHT
  (anche con un'estensione o un suffisso: `NOTICE.txt`, `COPYING-x`), tracciato o nuovo non ignorato, fa cadere il
  test finché non ha una voce in `tools/notices/elenco.go` (il testo di licenza di un file di terzi). Fa eccezione
  solo il `LICENSE` della radice.
- Gli strumenti Go del repo che non si distribuiscono (oggi `tools/pacchetto`, slice 209) hanno una sezione a parte:
  i loro moduli linkati vanno in `Strumenti` di `tools/notices/elenco.go`, con gli stessi controlli di gestrip.
- I programmi Python del repo fuori dal binario (oggi `tools/bert-ner`, slice 220) hanno una sezione a parte: ogni
  riga del loro `requirements.txt` va fissata con `==` e deve avere una voce in `tools/notices/elenco.go` con la
  stessa versione (licenza letta dai metadati del pacchetto installato), e viceversa; il modello base porta la
  fonte e la data della verifica della licenza.

## Giornale delle operazioni (slice 210, D-207)

Un'operazione sul programma alla volta (aggiornamento, ritorno indietro), e niente pasticci dopo un blackout. Codice in
`internal/giornale`; voce OPS-22, che chiude con `gestrip aggiorna` (211).

- **Dove:** nella cartella dei dati, accanto al database (la cartella di `-db`): `giornale.json` e il file del
  lucchetto `.lucchetto-giornale` (flock esclusivo senza attesa, come `.lucchetto-backup`: un secondo comando esce
  subito con «un'altra operazione … è in corso adesso»; il kernel lo libera se il processo muore). Mai in `/opt`.
- **Scrittura:** intenzione (operazione, versione da/a, passi), poi il passo che sta per cominciare, poi l'esito. Ogni
  volta: temporaneo `.giornale-*.tmp` nella stessa cartella, fsync, rinomina, fsync della cartella. Un temporaneo
  rimasto (blackout prima della rinomina) non si usa mai: vale il `giornale.json` che c'era (senza giornale: nessuna
  operazione era iniziata); `stato` e l'avvio di `serve` lo segnalano, nessuno lo toglie da solo. Se la rinomina
  riesce ma l'fsync della cartella fallisce, `Inizia`/`Passo`/`Fine` danno errore e il giornale può già dire il
  passo nuovo: senza esito resta «interrotta», che ferma. `Inizia` archivia sempre il giornale chiuso (riuscita,
  fallita con ritorno pulito, risolta a mano) nello storico, come `risolvi`, prima di sostituirlo. L'API (`Inizia`, `Passo`, `Fine`) la usa
  `gestrip aggiorna` (211c). **Correzione della D-207 (D-220 F):** `restore` e `import`
  prendono solo il lucchetto (211c), e così `conferma-ripristino` fino alla slice 283; il backup a mano e il notturno **non** lo prendono (hanno il loro lucchetto dei
  backup, e il notturno gira dentro `serve`). **Dalla slice console (D-227)** la D-220 F vale solo per il notturno ed
  «Esegui adesso» dentro `serve`: il backup a mano e gli altri comandi della console che scrivono nella cartella dei
  dati prendono il lucchetto e rifiutano un giornale fermo (sezione «Comandi della console e giornale»).
- **Stati** (`giornale.Stato`, `Stato.Fermo()`):

  | Stato | Quando | Ferma l'avvio |
  |---|---|---|
  | nessuna operazione | `giornale.json` non c'è | no, e `serve` fa esattamente come prima |
  | riuscita | esito «riuscita» | no, una riga negli avvisi |
  | fallita con ritorno pulito | esito «fallita_ritorno_pulito» | no, una riga ATTENZIONE negli avvisi |
  | risolta a mano | dopo `giornale risolvi` | no, una riga negli avvisi |
  | in corso | intenzione senza esito, lucchetto tenuto da un processo vivo | **sì** («aspetta e riprova») |
  | interrotta | intenzione senza esito, lucchetto libero (blackout, SIGKILL, disco pieno sull'esito) | **sì** |
  | fallita senza ritorno pulito | esito «fallita_senza_ritorno» | **sì** |
  | giornale illeggibile | troncato, vuoto, JSON non valido, campi sconosciuti, formato o passo fuori posto, non un file normale | **sì** |

- **All'avvio di `serve`**, prima di tutto il resto (configurazione, volume cifrato, database): se ferma, esce con 1 e
  un messaggio per il titolare (cosa era in corso, a che passo, che GestRip non tocca i dati, chiamare il tecnico, il
  comando `gestrip giornale stato`). Non crea né il giornale né il lucchetto.
- **Come si risolve** (il tecnico, dopo aver controllato e rimesso a posto a mano):
  `gestrip giornale stato [-db FILE]` (sola lettura, esce con 0), poi
  `gestrip giornale risolvi -conferma RISOLTO [-nota "cosa hai fatto"] [-db FILE]`. Con una parola diversa non fa
  niente ed esce con 1. Con RISOLTO prende il lucchetto, controlla che l'aiutante non stia lavorando (sotto), conserva il giornale di prima byte per byte (collegamento
  fisso, mai sovrascritto) in `giornale-storico-AAAAMMGG-hhmmss[-N].json` accanto e scrive in `giornale.json` la
  risoluzione (data, nota, stato di prima). Non cancella niente, non tocca i dati né i temporanei. Su un giornale che
  non ferma risponde «niente da risolvere». Se `giornale.json` è una cartella o un collegamento non lo tocca e dice di
  spostarlo a mano. Se lo storico è fatto ma la scrittura dopo fallisce, il giornale resta fermo e un secondo
  `risolvi` fa un altro storico. La nota non accetta caratteri di controllo, di formato (bidi) e separatori di riga;
  i testi letti dal giornale escono con quei caratteri resi visibili (`\u202e`).
- **`risolvi` e l'aiutante (slice 283, voce 76, D-285):** il comando può essere morto e l'aiutante no, e senza il giornale fermo passerebbero
  i comandi della console e un aggiornamento nuovo mentre sposta i dati. `aiutanteFermo` (`cmd/gestrip/giornale.go`), con il lucchetto delle
  operazioni preso e solo sul database della macchina, rifiuta se il lucchetto dell'aggiornamento è tenuto (la ripresa) o se systemd dice che
  `gestrip-scambio.service` non è né «inactive» né «failed» (`scambio.AiutanteAlLavoro`, giro normale). systemd che non risponde entro 5
  secondi: rifiuto. PC non avviato con systemd (manca `/run/systemd/system`): si guarda solo il lucchetto. Una richiesta rimasta non
  ferma `risolvi`: con la path spenta non ci sarebbe uscita, e senza il comando l'aiutante fa solo la ripresa.

## Versione e firma dei pacchetti (slice 208, D-209)

La versione del programma e la verifica di un pacchetto di aggiornamento prima di qualsiasi installazione. Codice in
`internal/versione` e `internal/pacchetto`; la firma usa `aead.dev/minisign` v0.4.0 (D-200, licenza MIT). Installazione,
giornale dell'aggiornamento (211), strumento che crea e firma i pacchetti (209) e download (213) sono fuori.

- **Versione.** `internal/versione.Versione` si mette al build con
  `-ldflags "-X github.com/L0cutus/gestrip/internal/versione.Versione=1.3.0"`; senza vale `sviluppo`. `gestrip versione`
  la stampa (uscita 0; con argomenti 2). Il formato è `MAJOR.MINOR.PATCH` con, facoltativo, `-beta.N` (N ≥ 1): solo cifre
  ASCII, nessuno zero iniziale (lo zero da solo va bene), niente spazi, niente `v`, nessun altro suffisso. Il confronto è
  quello di semver: `1.2.0-beta.3` < `1.2.0`, `beta.2` < `beta.10`.
- **Pacchetto.** Una cartella con `manifest.json`, `manifest.json.minisig` e i file elencati, nient'altro. Il manifest è
  un solo oggetto JSON (letto con `encoding/json/v2`: campi sconosciuti, ripetuti o con maiuscole diverse, UTF-8 non
  valido e dati dopo l'oggetto si rifiutano; spazi intorno vanno bene). Tutti i campi sono obbligatori, nel manifest e
  in ogni voce: un campo assente o `null` si rifiuta.

      {"formato":1,"versione":"1.3.0","canale":"stabile","creato":"2026-12-17T10:00:00Z",
       "file":[{"percorso":"bin/gestrip","dimensione":123,"sha256":"<64 cifre esadecimali minuscole>","eseguibile":true}]}

  Il canale è `beta` se e solo se la versione è `-beta.N`, altrimenti `stabile`; `creato` è RFC 3339. I percorsi sono
  relativi, con `/`, in forma pulita (`path.Clean` uguale all'originale), fatti solo di lettere e cifre ASCII, `.`, `-`
  e `_`; nessun nome comincia con `.` o `-` (quindi niente `.`, `..` e file nascosti); al più 1024 byte in tutto e 255
  byte per nome. Non possono comparire due volte, differire solo per maiuscole e minuscole (anche in una cartella),
  essere un file e insieme la cartella di un altro, né chiamarsi `manifest.json` o `manifest.json.minisig` o avere una
  cartella con quei nomi (a meno di maiuscole e minuscole). `eseguibile` è firmato ma oggi non si confronta con i
  permessi su disco: lo usa chi installa (211).
- **Firma.** Solo minisign Ed25519 **prehashed** (algoritmo `ED`, il default del minisign classico; D-209). Si rifiutano
  la firma vecchia non prehashed (`Ed`) e quella SLH-DSA di minisign 2.0, che in v0.4.0 è anche il tipo delle chiavi di
  `minisign.GenerateKey`: D-209 vuole solo Ed25519 prehashed, il formato maturo e compatibile con il minisign classico.
  Per la chiave vera con minisign 2.0 serve quindi una chiave Ed25519 (`-E`). Il file della firma deve essere byte per
  byte nella forma che scrive minisign (niente `\r`, righe spezzate o in più). Si provano tutte le chiavi fidate con lo
  stesso key id (è solo un'etichetta) prima di dire che la firma non è valida. La firma si verifica sui byte del
  manifest letti una volta sola, e il JSON si decodifica da quegli stessi byte. Il **commento fidato** deve essere
  esattamente `gestrip <versione> <canale>` del manifest (per esempio `gestrip 1.3.0 stabile`), confrontato sui byte
  veri: un manifest non si può spacciare con la firma di un altro.
- **Chiavi.** Le chiavi del programma (`chiaviFidate`, non esportata) sono oggi vuote: la chiave vera la crea Stefano,
  la parte privata non sta mai su disco (D-201) e la parte pubblica entrerà con una slice futura. Con l'elenco vuoto ogni
  pacchetto si rifiuta. Il programma usa solo `pacchetto.VerificaConChiaviDelProgramma(cartella, versioneCorrente)`, che
  passa una copia delle chiavi; `pacchetto.Verifica(cartella, chiavi, versioneCorrente)` con le chiavi come parametro c'è
  per i test, che usano una chiave FINTA generata in memoria a ogni corsa (`minisign.GenerateEdDSAKey`). Nel repo non c'è
  nessuna chiave privata, e nessuna opzione o variabile cambia le chiavi del programma.
- **Ordine dei controlli**, fisso: (1) chiavi non vuote, programma non `sviluppo` e versione del programma valida, prima
  di guardare la cartella; (2) lettura con i limiti del solo manifest e della firma (file normali, non collegamenti) e
  verifica della firma; (3) JSON stretto, campi presenti, formato 1 e data; (4) commento fidato; (5) versione e canale
  del pacchetto, poi confronto con la versione del programma: uguale rifiuta, più vecchia rifiuta, solo una versione
  strettamente più nuova passa (da `1.3.0-beta.2` a `1.3.0` sì, da `1.3.0` a `1.3.0-beta.2` no); (6) tetti, percorsi e
  impronte scritte bene; (7) inventario esatto della cartella con `fs.WalkDir` su `os.Root`, senza seguire
  collegamenti: un file in più o in meno, una cartella in più (anche vuota), un collegamento simbolico o un file non
  regolare rifiutano; (8) per ogni file, nell'ordine del manifest, la dimensione e poi lo SHA-256 letto a pezzi (mai più
  della dimensione firmata più un byte: un file che cresce o si accorcia si rifiuta). Prima che i passi 1–6 siano buoni
  nessun file del pacchetto, a parte manifest e firma, si apre o si elenca.
- **Cartella e file.** La cartella si pulisce con `filepath.Clean` (così `/link/` non passa) e non può essere un
  collegamento simbolico; dopo l'apertura con `os.Root` deve essere la stessa vista da `Lstat` (`os.SameFile`). Ogni
  file si apre solo se è lo stesso file normale visto un attimo prima da `Lstat` (`os.SameFile` dopo l'apertura), con
  `O_NONBLOCK` perché una FIFO scambiata all'ultimo non blocchi. **Non** si rifiutano qui: collegamenti fisici, punti di
  montaggio dentro il pacchetto, cartelle o file scrivibili da altri utenti, proprietari e permessi. Per questo chi
  installa (211) deve ricontrollare dimensione e impronta sulla copia che installa davvero.
- **Tetti** (costanti di `internal/pacchetto`): manifest al più 1 MiB (`LimiteManifest`), firma al più 16 KiB
  (`LimiteFirma`), al più 5000 file (`MassimoFile`: 5000 voci con percorsi di qualche decina di caratteri stanno sotto
  1 MiB), al più 4 GiB per file (`MassimoPerFile`) e 16 GiB in tutto (`MassimoTotale`), sui numeri del manifest e
  prima di guardare la cartella.
- **Risultato per la 211.** La verifica restituisce il manifest (con dimensioni e SHA-256 firmate), la versione e, dalla
  261, i byte verificati di `manifest.json` e della firma. Chi
  installa deve ricontrollare dimensione e impronta sulla copia che installa davvero: fra la verifica e l'installazione
  non deve restare una finestra in cui i file possono cambiare.
- **Comando.** `gestrip verifica-pacchetto CARTELLA` verifica con le chiavi del programma e la sua versione e non
  installa né scrive niente. Con il pacchetto buono stampa versione, canale, numero di file ed esito ed esce con 0. Con
  un rifiuto stampa su stderr `gestrip: pacchetto rifiutato: <motivo>` (niente dati del manifest, che non è affidabile)
  ed esce con 1; un altro errore (per esempio la stampa dell'esito che fallisce) esce con 1 e
  `gestrip: verifica-pacchetto: <errore>`. Con argomenti sbagliati (nessuno, più di uno, un'opzione) esce con 2. Oggi,
  con le chiavi vuote, esce sempre con 1.
- **Messaggi di rifiuto, tutti** (i percorsi del pacchetto compaiono fra virgolette, con i caratteri strani resi visibili
  e accorciati a 1024 byte; versione e canale letti dal manifest o dal programma escono anch'essi resi visibili):
  - passo 1: `nessuna chiave di firma nel programma: aggiornamenti disattivati`; `programma di sviluppo: niente
    aggiornamenti`; `la versione del programma «…» non è valida: niente aggiornamenti`;
  - cartella: `la cartella del pacchetto non c'è o non si legge`; `la cartella del pacchetto è un collegamento simbolico:
    indica la cartella vera`; `la cartella del pacchetto non è una cartella`; `la cartella del pacchetto è cambiata
    durante la verifica`;
  - manifest e firma (il nome è `manifest.json` o `manifest.json.minisig`): `manca <nome> nella cartella del pacchetto`;
    `<nome> non è un file normale (collegamento, cartella o altro)`; `<nome> è più grande di N byte`; `non riesco a
    leggere <nome> nella cartella del pacchetto`; `manifest.json.minisig non è una firma minisign nella forma attesa`;
    `firma nel formato vecchio di minisign (non prehashed): non si accetta`; `firma con un algoritmo diverso da Ed25519
    prehashed: non si accetta`; `firma fatta con una chiave che il programma non conosce (key id …)`; `firma non
    valida: manifest.json o la sua firma sono stati cambiati`;
  - contenuto del manifest: `manifest.json non è nel formato atteso (un solo oggetto JSON, nessun campo sconosciuto o
    ripetuto, niente dopo)`; `nel manifest manca il campo «…»`; `nella voce N del manifest manca il campo «…»`;
    `formato del manifest N sconosciuto: questo programma conosce solo il formato 1`; `la data di creazione del
    manifest non è nel formato RFC 3339`; `il commento fidato della firma non corrisponde al manifest: deve essere
    «gestrip 1.3.0 stabile»`; `la versione del pacchetto «…» non è valida`; `il canale «…» non esiste: stabile o beta`;
    `la versione 1.3.0 sta sul canale «stabile», il manifest dice «beta»`; `il programma è già questa versione (1.3.0)`;
    `il pacchetto 1.2.0 è più vecchio del programma 1.3.0: non si torna indietro`;
  - tetti: `il manifest non elenca nessun file`; `il manifest elenca N file, il massimo è 5000`; `"…" dichiara una
    dimensione negativa`; `"…" dichiara N byte, il massimo per un file è 4294967296`; `i file del manifest fanno N byte
    in tutto, il massimo è 17179869184`;
  - percorsi: `percorso non accettato nel manifest: "…": <motivo>`, con motivo `è vuoto`, `è assoluto`, `è più lungo di
    1024 byte`, `caratteri non ammessi (solo lettere e cifre ASCII, punto, trattino, trattino basso e / fra i nomi)`,
    `contiene «..»`, `non è in forma pulita`, `un nome non può cominciare con un punto o un trattino`, `un nome è più
    lungo di 255 byte`, `è il nome del manifest o della firma`, `compare due volte`, `differisce solo per maiuscole e
    minuscole da "…"`, `sta dentro o sopra "…"`; `impronta SHA-256 di "…" scritta male nel manifest (servono 64 cifre
    esadecimali minuscole)`;
  - inventario: `collegamento simbolico nel pacchetto: "…"`; `cartella in più nel pacchetto: "…"`; `file non regolare
    (dispositivo, FIFO o socket) nel pacchetto: "…"`; `file in più nella cartella del pacchetto: "…"`; `non riesco a
    leggere la cartella del pacchetto per intero`; `manca nella cartella del pacchetto: "…"`;
  - file: `"…" è cambiato durante la verifica (non è più un file normale)`; `non riesco a leggere "…" nella cartella del
    pacchetto`; `dimensione sbagliata per "…": N byte invece di M`; `impronta SHA-256 sbagliata per "…"`.
- **Test** (`internal/versione`, `internal/pacchetto`, `cmd/gestrip/pacchetto*_test.go`): analisi e confronto delle
  versioni ai bordi; ogni rifiuto con il suo messaggio esatto; firma valida, di un'altra chiave, con key id falsificato,
  legacy, SLH-DSA, non canonica, manifest con un byte cambiato, commento fidato diverso, cambiato o con caratteri di
  controllo, firme scambiate fra due manifest firmati, due chiavi fidate con lo stesso key id; JSON stretto e campi
  obbligatori; un percorso cattivo per tipo, anche cartelle con il nome del manifest o della firma; tetti al bordo
  esatto e un passo oltre; inventario (file in più e in meno, cartella vuota, collegamenti, FIFO); dimensione e
  impronta sbagliate, file che cresce o si accorcia durante la lettura; cartella-collegamento anche con la barra
  finale; file scambiato fra `Lstat` e apertura con una FIFO senza scrittore (rifiuto entro un tempo massimo) o con un
  altro file normale dallo stesso contenuto (rifiuto per `os.SameFile`), con un aggancio dei test in `cartellaOS`;
  chiavi vuote, programma `sviluppo` e versione del programma non valida anche su una cartella che non c'è, stessa
  versione, più vecchia, beta→stabile e stabile→beta. Che niente si apra prima della firma buona lo prova il registro
  degli accessi intorno alla cartella vera: con programma `sviluppo` o versione non valida zero accessi (nemmeno la
  cartella), con firma, commento, versione o percorso sbagliati solo la cartella, il manifest e la firma. La FIFO senza
  scrittore al posto di un file elencato cattura in più un'apertura bloccante fatta fuori dall'interfaccia; un file
  senza permessi di lettura fa rifiutare per la firma e non per i permessi. Il comando distingue il rifiuto da una
  stampa fallita; il processo vero esce con 1 e il messaggio delle chiavi vuote, con 2 per l'uso sbagliato, e
  `versione` stampa `sviluppo`.

## Strumento dei pacchetti (slice 209, D-213)

`tools/pacchetto` è un programma a parte (non entra in `gestrip`) per la chiave di firma e i pacchetti; procedura per
Stefano in `tools/pacchetto/README.md`. Uscite 0 riuscito, 1 rifiuto o errore (`pacchetto: …`), 2 uso sbagliato.

- **`chiave-nuova -out CARTELLA`:** coppia Ed25519 (`minisign.GenerateEdDSAKey`) in `minisign.key` (cifrata con la
  password, scrypt «sensitive» di minisign, 1 GiB) e `minisign.pub`, i file del minisign classico. Prima di chiedere
  la password rifiuta: stdout che non è un terminale (la privata cifrata finirebbe in un file o in un `tee`), cartella
  dentro un repo git (`.git` cercato salendo; un repo bare non si riconosce), cartella non su un dispositivo
  rimovibile, file della chiave già presenti. Password di almeno 12 caratteri, chiesta due volte. I due file si
  scrivono in temporanei sulla chiavetta e si rinominano con `RENAME_NOREPLACE`, prima la pubblica e poi la privata:
  con un errore o un segnale non resta mai una privata senza pubblica, né temporanei, né la cartella creata. Rilegge
  la privata con la password e stampa key id, pubblica e privata cifrata per la carta.
- **«Rimovibile»:** `st_dev` della cartella (o di quella che la conterrà) → `/sys/dev/block/MAJ:MIN` → dalla
  partizione al disco padre, da un dispositivo con un solo `slaves/` (LUKS) a quello sotto → `removable` deve valere
  `1`. Si rifiuta tutto ciò che non si stabilisce (tmpfs, btrfs, rete, RAID/LVM su più dischi, `removable` mancante),
  anche i dischi USB che si dichiarano fissi («usa una chiavetta vera»).
- **`crea -versione V -da CARTELLA -chiave FILE -out CARTELLA`:** passo 1, prima di tutto: versione, cartella
  preparata, cartella che conterrà `-out` (deve esistere), `-out` che non esiste, `-out` e chiave fuori da `-da`
  (cartelle risolte dai collegamenti simbolici), chiave non in un repo git (rifiuto) e su un dispositivo rimovibile
  (se no solo un avviso `ATTENZIONE`). Passo 2: copia senza seguire collegamenti (rifiuta collegamenti simbolici, file
  speciali, cartelle vuote, `manifest.json` e la firma nella radice, la chiave come collegamento fisico, un file
  cambiato fra l'elenco e la copia) in una temporanea `.<nome>.tmp-*` accanto, con cartelle 0755 e file 0644/0755
  qualunque sia la umask, e il manifest. Dalla 266 (D-262), prima della password, rifiuta anche se `bin/gestrip` manca o non è
  eseguibile, o se un file di nome `llama-server`, dovunque sia, non è eseguibile. Passo 3: password, decifratura, firma. Passo 4: riverifica con
  `pacchetto.Verifica`, la pubblica derivata dalla privata e versione del programma `0.0.0-beta.1` (la più piccola
  valida, quindi `0.0.0-beta.1` non si può creare); i nomi che la 208 non accetta li rifiuta qui, con il messaggio
  della 208. Passo 5: rinomina con `RENAME_NOREPLACE`. Con un errore o un segnale la temporanea si toglie. Manifest:
  JSON con rientro di due spazi e a capo finale, file in ordine di byte, `eseguibile` se c'è almeno un bit x,
  `creato` RFC 3339 UTC al secondo. Firma prehashed (`minisign.NewReader` + `Reader.SignWithComments`: la
  `SignWithComments` del pacchetto fa la firma vecchia `Ed`), commento fidato `gestrip <versione> <canale>`. La
  privata si legge dal file in memoria (al più 4 KiB, solo cifrata, solo Ed25519) e non si copia.
- **`verifica -chiave-pubblica FILE -versione-programma V CARTELLA`:** la verifica della 208 con quella chiave (solo
  Ed25519). `gestrip` continua a usare solo `chiaviFidate`.
- **Password e memoria:** password solo dallo standard input se è un terminale (`golang.org/x/term`), senza eco. Il
  programma vero all'avvio fa `prctl(PR_SET_DUMPABLE, 0)` e `debug.SetTraceback("none")`; password, file della chiave
  e chiave in chiaro stanno in memoria bloccata (`mlock`, con un avviso se non si può) e si azzerano dopo l'uso (le
  copie `string` dentro minisign no). A SIGINT, SIGTERM, SIGQUIT e SIGHUP rimette il terminale, toglie i file a metà
  ed esce con 1.
- **Test:** unità con agganci non esportati (password, stdout terminale, controllo rimovibile, cifratura leggera dallo
  stesso formato, ora, prima della copia, dopo la scrittura); sysfs finto; umask 077; `TMPDIR` spiato; vettori di prova
  di aead.dev/minisign letti dalla cache dei moduli. Il test del programma vero compila `tools/pacchetto` normale e
  con il tag `pacchettotest` (che spegne solo il controllo rimovibile e stampa un avviso) e `gestrip` con
  `-X …Versione=1.0.0`, e li lancia con la password su un pty: eco mai con la password ed eco riaccesa all'uscita,
  segnali alla domanda della password, `chiave-nuova` → `crea` → `verifica` → 0, `gestrip verifica-pacchetto` → 1
  «nessuna chiave di firma nel programma». Un test guarda nei sorgenti del binario normale che nessuno assegni
  `controllaRimovibile` né legga l'ambiente.
- **Licenze:** `THIRD_PARTY_NOTICES` ha una sezione «Strumenti non distribuiti» per i moduli linkati in
  `tools/pacchetto` (fra cui `golang.org/x/term`, BSD-3-Clause, che è solo lì), dalle voci `Strumenti` di
  `tools/notices/elenco.go`: un modulo linkato senza voce, una voce non più linkata o una versione cambiata fermano
  la generazione, come per gestrip.

## Aggiornamento, parte libreria (slice 211a, D-214)

`internal/aggiorna`: le funzioni che useranno l'aiutante root `gestrip scambio` (211b) e il comando `gestrip aggiorna`
(211c). Nessun comando, nessun root, nessun servizio: tutto lavora su una radice data (in produzione `/opt/gestrip`) e
su un file di stato dato (in produzione `/var/lib/gestrip-scambio/stato.json`); i test usano cartelle temporanee.

- **Cartelle.** `releases/<versione>` per ogni versione installata e `current`, collegamento simbolico relativo
  `releases/<versione>` alla versione attiva. `releases/` deve esistere (la crea l'installazione del sistema).
- **`Installa(radice, sorgente, r pacchetto.Risultato, programma, fileStato)`**. Non si fida di chi chiama: prima
  controlla che `r` sia coerente (versione e manifest uguali) e nei tetti della 208 (da 1 a 5000 file, ogni file fino a
  4 GiB, 16 GiB in tutto, niente trabocchi), poi rifà `Ammissibile` con la versione del programma data e con
  **`MassimoInstallato(radice, fileStato)`**, il più alto fra il massimo dello stato e le versioni presenti in
  `releases/` (solo i nomi che sono esattamente una versione). Così uno stato perso non rende installabile una versione
  tolta dal ritorno, e una versione già in `releases/` si rifiuta come «non più nuova». Poi lo spazio libero
  (`f_bavail × f_frsize`, `f_bsize` se `f_frsize` è 0: `disco.Spazio`, dalla 222) deve bastare per i file più `MargineSpazio` (64 MiB) e gli inode liberi per file, cartelle,
  la temporanea e `MargineInode` (64; un file system senza tetto di inode, come btrfs, non si controlla). Poi copia in
  `releases/<v>.tmp-<cifre>`: cartella del pacchetto aperta come nella 208 (non un collegamento, `os.Root`,
  `os.SameFile`), ogni file aperto con `O_NOFOLLOW|O_NONBLOCK` solo se è lo stesso file normale visto da `Lstat`,
  letto al più per la dimensione firmata più un byte, con SHA-256 e conteggio **mentre si scrive la copia**: così la
  copia installata è proprio quella misurata e non resta una finestra fra verifica e installazione (un file che cambia
  prima o durante la copia si rifiuta; un collegamento fisico che cambia dopo non tocca la copia, che è un file nuovo).
  Dalla 261 (D-256) scrive nella temporanea anche `manifest.json` e la sua firma, dai byte verificati di `r` (creati
  nuovi, contati nello spazio e negli inode; `r` senza quei byte è un errore).
  Permessi 0755 per `eseguibile`, 0644 gli altri, cartelle 0755, qualunque sia la umask. fsync di ogni file, di ogni
  cartella (dalla più profonda) e della temporanea, poi rinomina con `RENAME_NOREPLACE` (una cartella comparsa nel
  frattempo non si sostituisce) e fsync di `releases/`. Con un errore o un rifiuto prima della rinomina la temporanea si
  toglie. Se fallisce solo l'fsync di `releases/` dopo la rinomina, l'errore avvolge **`ErrInstallataSenzaFsync`**: la
  versione c'è per intero ma potrebbe sparire con un blackout, e la 211b non deve scambiare `current` verso di lei.
  Niente chown: l'aiutante della 211b gira da root, quindi i file nascono già root:root. I rifiuti sono
  `*pacchetto.Rifiuto`; disco pieno, stato illeggibile e simili sono errori comuni.
- **Fiducia fra 211c e 211b.** L'aiutante root (211b) non si fida di niente che arrivi dalla 211c (cartella, versione,
  risultato): rifà da root `pacchetto.VerificaConChiaviDelProgramma` sulla cartella e passa a `Installa` il risultato
  di quella verifica, con la versione del suo programma e il suo file di stato (`Installa` rifà `Ammissibile`).
- **`PulisciTemporanee(radice)`** toglie le temporanee rimaste dopo un SIGKILL o un blackout: in `releases/` solo i nomi
  esatti `<versione>.tmp-<cifre>`, nella radice solo `.current.tmp-<16 cifre esadecimali>`; un collegamento con quei
  nomi si toglie lui, mai quello a cui punta. Solo quando nessun `Installa` o `Scambia` è in corso.
- **`Scambia(radice, versione)`**: collegamento temporaneo `.current.tmp-<casuale>` nella radice che prende il posto di
  `current` in modo atomico, poi fsync della radice. Senza `current` la rinomina è `RENAME_NOREPLACE`; con `current` i
  due nomi si scambiano con `RENAME_EXCHANGE` e, se quello uscito non è un collegamento simbolico (un file o una
  cartella messi lì nel frattempo), si riscambia e si rifiuta: un `current` che non è un collegamento non si
  sostituisce mai. Rifiuta anche una versione scritta male, `releases/` che non è una cartella (o è un collegamento),
  `releases/<v>` che non c'è o non è una cartella (anche un collegamento a una cartella), un `current` che non è un
  collegamento simbolico (non si tocca, va spostato a mano). Non guarda se la versione è più nuova (serve anche al ritorno della 212). **`Corrente(radice)`**
  dà la versione di `current`; `ErrNessunaCorrente` se manca, un errore se non è un collegamento o non punta
  esattamente a `releases/<versione>`.
- **Stato** (`LeggiStato`, `AggiornaMassimo`, `RegistraScambio`; la scrittura dello stato intero non è esportata): JSON formato 1, sempre con tutti i campi,
  `{"formato":1,"massimo":"1.3.0","ultimo_scambio":{"esito":"riuscito","id":"<32 cifre esadecimali>","da":"1.2.0","a":"1.3.0","quando":"…RFC 3339…","messaggio":""}}`
  (il campo `id`, l'id della richiesta, l'ha aggiunto la 211b dentro il formato 1: nessuna macchina aveva ancora
  scritto uno stato; con un esito è obbligatorio e valido, `aggiorna.IdValido`, senza esito è "");
  `massimo` è "" o una versione, `esito` è "", `riuscito` o `fallito` (con "" gli altri campi sono vuoti). Letto stretto
  come il giornale e il manifest (`encoding/json/v2`): vuoto, `null`, campi sconosciuti, ripetuti, con maiuscole
  diverse, mancanti o `null`, dati dopo, UTF-8 non valido, più di 64 KiB, valori non validi, non un file normale →
  `ErrStatoIlleggibile`; un file che non si apre per i permessi è un errore comune. File assente: stato vuoto, nessun
  errore. Scrittura con temporaneo 0644 (qualunque sia la umask), fsync, rinomina, fsync della cartella; ogni
  scrittura rilegge lo stato su disco e tiene il massimo più alto, quindi **il massimo non scende mai**, qualunque cosa
  passi chi chiama. `AggiornaMassimo` alza il massimo solo con una versione più alta e con una uguale o più vecchia non
  scrive niente; `RegistraScambio(file, Scambio)` cambia solo l'esito dell'ultimo scambio. Senza lucchetto (l'aiutante
  gira una volta alla volta).
- **`Ammissibile(programma, massimo, canale, manifest)`**: canale della macchina valido, versioni valide (programma
  `sviluppo` rifiutato) e canale del manifest coerente con la sua versione; poi il canale **della macchina** (dalla 213,
  `aggiornamenti_canale` del file dell'apparecchio, al posto della regola provvisoria della 211a che guardava il canale
  del programma): una macchina stabile accetta solo pacchetti stabili, una beta tutti; poi il pacchetto deve essere strettamente più
  nuovo del programma e del massimo mai installato (così una versione tolta con il ritorno non si reinstalla: serve
  una versione nuova); infine `bin/gestrip` con `eseguibile: true`.
- **`FuoriOrario(adesso, Regola)`**: funzione pura, l'orario arriva da fuori. `Regola` ha i giorni d'apertura
  (indicizzati da `time.Weekday`, come D-17) e una o più `Fascia{Da, A}` (dalla mezzanotte, ora di `clock.Roma`, da
  compreso ad escluso, minuti interi, `A` = 24h per «fino a mezzanotte», `Da > A` attraversa la mezzanotte e vale per
  il giorno in cui comincia). Un giorno chiuso non ha fasce sue, ma la coda notturna del giorno prima vale anche lì:
  nella coda il negozio conta come aperto (scelta prudente, confermata dal coordinatore il 18/12/2026 e aggiunta alla D-214: il lato sicuro vince sul «giorno chiuso tutto il giorno»; si riguarda con la regola vera dell'orario). Si guarda l'orologio di Roma: le ore che a marzo non
  esistono non ci sono, quelle che a ottobre si ripetono valgono due volte. Regola non valida (nessun giorno, nessuna
  fascia, fascia vuota o fuori dalla giornata) o istante zero: mai fuori orario. **Nessuna regola predefinita** nel
  codice: la decide Stefano, arriva con la 211c.
- **Resta alla 211b:** l'unità systemd (path + oneshot root) che usa il binario vecchio, la verifica rifatta da root,
  `PulisciTemporanee`, `Installa`, `AggiornaMassimo`, `Scambia`, `RegistraScambio`. **Alla 211c:** il comando `gestrip aggiorna` (verifica,
  `Ammissibile` con il massimo letto dallo stato, `FuoriOrario` con la regola vera, giornale della 210, backup,
  eccezione di `serve`).

## Aiutante dello scambio (slice 211b, D-214)

`gestrip scambio` (`internal/scambio`, unità in `deploy/`): l'aiutante root che installa e attiva una versione nuova.
Lo avvia `gestrip-scambio.service` (oneshot, root) quando `gestrip-scambio.path` vede la richiesta. Gira il binario
**vecchio** (`/opt/gestrip/current/bin/gestrip scambio`): la versione nuova non si autorizza da sola (D-204).

- **Percorsi fissi nel codice** (costanti di `internal/scambio`; i test li cambiano solo in una struttura non
  esportata, mai da opzioni, argomenti o ambiente; nessun argomento accettato, uscita 2): radice `/opt/gestrip`, stato
  `/var/lib/gestrip-scambio/stato.json`, lucchetto `/var/lib/gestrip-scambio/lucchetto`, richiesta
  `/var/lib/gestrip/scambio/richiesta.json`. La salute è `http://127.0.0.1:27101/healthz`, la faccia interna di
  default di `serve` (un test in `cmd/gestrip` le tiene uguali): l'indirizzo vero sta nella riga `ExecStart` di
  `gestrip.service`, che l'aiutante non legge; se la T5.4 lo cambia, si cambia anche la costante.
- **Richiesta** (la scrive la 211c come utente del servizio), JSON formato 1 stretto, al più 4 KiB:
  `{"formato":1,"id":"<32 cifre esadecimali minuscole>","versione":"1.3.0","sorgente":"/cartella/assoluta/pulita"}`.
  Campi sconosciuti, ripetuti, con maiuscole diverse, mancanti o `null`, dati dopo, UTF-8 non valido → illeggibile.
- **Utente del servizio**: il proprietario della cartella della richiesta (aperta con `O_DIRECTORY|O_NOFOLLOW`, fstat
  sul descrittore: non root, non scrivibile da gruppo e altri), con il **gruppo principale preso dal database degli
  utenti** (`/etc/passwd`, non dalla cartella), che non deve essere root. Il PIANO non dà ancora il nome dell'utente di
  sistema: **domanda per la T5.4** (con il nome, il codice lo può fissare e confrontare con il proprietario).
- **Lettura**: la richiesta si apre relativa al descrittore della cartella con `O_NOFOLLOW|O_NONBLOCK`, fstat sul
  descrittore (file normale, stesso proprietario, non scrivibile da gruppo e altri, non oltre il tetto), si legge una
  volta sola e poi si **toglie sempre** con `unlinkat` sul descrittore (mai per percorso), anche se illeggibile o se la
  cartella ha proprietario o permessi sbagliati, e anche quando il lucchetto non si apre. Restano solo due casi: la
  cartella è un collegamento simbolico (non si apre e non si tocca) e il lucchetto è preso da un altro aiutante (la
  richiesta aspetta il giro dopo). Il motivo è il **tetto di avvii di systemd**: con `PathExists=` una richiesta
  rimasta fa riscattare l'unità a ogni uscita, e dopo il tetto (`StartLimitBurst` del servizio, `TriggerLimitBurst`
  della path) la path resta ferma anche per le richieste buone, fino a un `systemctl reset-failed`. Richiesta assente →
  uscita 0, niente. Illeggibile → uscita 1 e **nessun esito** (non c'è un id di cui fidarsi).
- **Per la 211c**: deve avere un **tempo massimo d'attesa dell'esito** col suo id (una richiesta illeggibile, un
  aiutante ucciso o una path ferma non rispondono mai) e trattarlo come «fallito».
- **Passi**: root (euid 0) → lucchetto `flock` senza attesa → `PulisciTemporanee` → richiesta → `Corrente` (il «da»)
  → `pacchetto.VerificaConChiaviDelProgramma(sorgente, versione del programma)` da root → versione della richiesta
  uguale a quella del manifest (ridondante con `Installa`, tenuto per il messaggio) → `aggiorna.Installa` con quel
  risultato → `releases/<v>/bin/gestrip versione` **come utente del servizio** (nessun gruppo supplementare, ambiente
  vuoto, cartella `/`, stdin da `/dev/null`, gruppo di processi suo con `Pdeathsig`, uscita al più 256 byte, 10 s poi
  SIGKILL al gruppo; deve stampare esattamente `V\n`; con uid o gid 0 non si lancia) → `systemctl --no-ask-password
  stop gestrip.service` (percorso fisso `/usr/bin/systemctl`, solo `PATH` nell'ambiente, 3 minuti per comando) →
  `Scambia` → `start --no-block` → **attesa della nuova** → `AggiornaMassimo` → esito.
- **Attesa della nuova**, un solo tempo massimo, `TempoAvvio` = 15 minuti (la migrazione all'avvio ci sta dentro): ogni
  2 s `systemctl show -p ActiveState -p SubState -p MainPID -p NRestarts` (il ciclo di riavvii della versione nuova: D-254); con `active` e un processo, `/healthz` (5 s a prova) deve dare 200
  con corpo esatto `ok` e poi `/proc/<MainPID>/exe` deve essere **lo stesso file** (dispositivo e inode, `os.SameFile`)
  di `releases/<v>/bin/gestrip`: un altro processo dell'utente del servizio potrebbe aver preso la porta mentre
  `gestrip` era fermo. `failed` o un processo che non è il binario nuovo → subito «non risponde». Se al tempo massimo il
  servizio è ancora `activating`, il messaggio lo dice e il servizio si ferma lo stesso. **Vincolo per la T5.4**: il
  `TimeoutStartSec` di `gestrip.service` deve stare sotto `TempoAvvio`, così quando l'aiutante ferma, systemd ha già
  rinunciato all'avvio e non si uccide `serve` a metà di una migrazione che systemd aspetta ancora.
- **Manifest firmato = manifest confrontato.** La 208 legge `manifest.json` una volta sola, controlla la firma su quei
  byte e decodifica il `Risultato` dagli stessi byte; `Installa` confronta dimensioni e impronte solo con
  `r.Manifest`, mai con il file sul disco. Già così nella 208/211a, nessuna correzione; un test cambia manifest
  (rifirmato, quindi valido) e un file fra verifica e copia: rifiuto, niente installato, servizio mai toccato.
- **`ErrInstallataSenzaFsync`**: un solo nuovo fsync di `releases/` (`aggiorna.SincronizzaReleases`); se cade ancora,
  «fallito» senza toccare il servizio.
- **Versione mai diventata corrente**: se il giro fallisce dopo `Installa` ma prima che `current` passi alla nuova
  (`versione` sbagliata, fermata o scambio falliti, fsync, segnale), `releases/<v>` si toglie con
  `aggiorna.TogliVersione` (mai quella a cui punta `current`, mai un collegamento: prima una rinomina atomica in
  `releases/<v>.tmp-<cifre>` con fsync, poi la rimozione senza seguire collegamenti; un resto lo toglie
  `PulisciTemporanee`). Altrimenti `MassimoInstallato` la conterebbe e un utente del servizio compromesso potrebbe
  «bruciare» ogni versione firmata.
- **Esiti** (sempre `aggiorna.RegistraScambio` con l'id della richiesta; il giornale lo scrive solo l'utente del
  servizio, l'aiutante non lo tocca). Nello stato (0644, leggibile da tutti) va il motivo con i rifiuti del pacchetto e
  i messaggi dell'aiutante; un errore di sistema (con i suoi percorsi interni) diventa «errore di sistema (dettagli nel
  giornale di systemd)», e l'errore intero va su stderr.
  - riuscito → `AggiornaMassimo(v)` e «riuscito» (se il massimo non si scrive: «riuscito» col messaggio e uscita 1);
  - ogni rifiuto prima della fermata → «fallito», **zero chiamate** al servizio;
  - fermata fallita → niente scambio, si prova ad avviare la vecchia, «fallito»;
  - scambio fallito → si rilegge `current`: se punta ancora alla vecchia si riavvia la vecchia, «fallito»; se punta
    già alla nuova (`Scambia` fallisce anche dopo `RENAME_EXCHANGE`, togliendo il collegamento vecchio o nell'fsync
    della radice) si va avanti con la nuova come nel giro normale e l'esito è «riuscito» con la nota dell'errore;
  - **la nuova non parte o non risponde** → dalla 212 il **ritorno automatico** (sezione «Ritorno automatico (slice
    212, D-222)»): la vecchia torna solo con il database di prima (D-214 risposta 5: la vecchia sui dati già migrati
    è vietata); fermata, copia del database o scambio falliti prima dello scambio danno «fallito-prima»;
  - **segnale** (SIGTERM, SIGINT, SIGHUP: `systemctl stop` dell'aiutante, il suo `TimeoutStartSec`) fra la fermata e
    la fine dell'attesa → si avvia la versione a cui punta `current` e si registra «fallito: interrotto». **SIGKILL e
    OOM restano scoperti**: il servizio può restare fermo senza esito fino al riavvio della macchina, quando
    `gestrip.service`, abilitato, riparte con la versione di `current`.
- **«La nuova non risponde» nella 211b** (superato dalla 212, che fa il ritorno): la 211b fermava la nuova e lasciava
  `current` su di lei. Resta vero per i ritorni che non riescono: niente `systemctl disable`, quindi il servizio resta
  fermo **solo fino al primo riavvio della macchina**, quando riparte la versione di `current`; la 211c scrive «fallita
  senza ritorno» nel giornale prima di ogni altra cosa, e `serve` legge il giornale prima di configurazione e database
  (`cmd/gestrip/main.go`, avvio di `serve`), quindi non parte e non migra finché un tecnico non risolve.
- **Formato dello stato**: il campo `id` è entrato nel formato 1 perché nessuna macchina aveva ancora scritto uno
  stato. **Regola per il futuro**: un campo nuovo obbligatorio cambia il numero del formato.
- **Unità** in `deploy/` (non installate; motivi riga per riga in `deploy/README.md`, un test ne controlla le righe
  chiave e i percorsi).
- **Prova con systemd vero, in CI (slice 239, D-239)**: `TestAiutanteConSystemdVero` lancia con `sudo systemd-run`
  un'unità passeggera con le righe di `[Service]` di `deploy/gestrip-scambio.service` (tutte meno `ExecStart`, `Type` e
  `TimeoutStartSec`), e lì dentro, da root, `versioneVera` e `copiaVera` lanciano un programma finto come l'utente del
  runner. Due giri: con l'unità com'è devono riuscire tutte e due; con in più `User=root` devono fallire tutte e due con
  EPERM e senza CAP_SETUID, altrimenti quel systemd non mostra il difetto e la prova non vale (rosso). Si accende con
  `GESTRIP_PROVA_AIUTANTE=1`, nel passo «aiutante degli aggiornamenti con systemd vero» di `ci.yml`, che pretende la riga
  del PASS. **Su un PC di sviluppo si salta**: vuole sudo senza password e crea `/opt/gestrip`, `/var/lib/gestrip` e
  `/var/lib/gestrip-scambio` (se una c'è già si ferma senza toccarla), quindi va bene solo su una macchina usa e getta.
  Non prova il giro intero (path, `systemctl`, scambio, ritorno): quello resta alla 217a.
- **Stato dell'aiutante ricostruito a mano (slice 289a, D-292)**: `gestrip ricostruisci-stato` (`internal/scambio/ricostruisci_linux.go`) scrive «fallito» con
  un messaggio che comincia con `aggiorna.InizioStatoRicostruito`: niente esiti nuovi, quindi anche una versione più vecchia lo legge. Mette da parte prima
  il registro rotto e poi lo stato, senza mai sovrascrivere: chi cambia l'ordine rompe il rilancio dopo uno spegnimento (`TestRicostruisciSpento`).
- **Prova della procedura di ripristino con systemd vero, in CI (slice 289b, D-291)**: `TestProceduraConSystemdVero` posa GestRip con
  `deploy/posa.sh` e dà da root i comandi letti da `deploy/README.md`. Si accende con `GESTRIP_PROVA_PROCEDURA=1` e rifiuta fuori da GitHub Actions.
- **Prova del comando morto con systemd vero, in CI (slice 291, D-293)**: `TestComandoMortoConSystemdVero` uccide `gestrip aggiorna` con la versione nuova in
  prova e conta i giri dell'aiutante: due, mai di più. Dalla 266 c'è anche il comando lasciato vivo con una versione guasta: un giro solo, ritorno da sé,
  database di quell'aggiornamento al suo posto e massimo installato che non scende. I binari hanno una chiave fidata generata dalla prova e accettano un disco loop come chiavetta
  (`go build -overlay`). Si accende con `GESTRIP_PROVA_COMANDO_MORTO=1` e rifiuta fuori da GitHub Actions.
- **Prova di `NeedDaemonReload` con systemd vero, in CI (slice 241, D-241)**: `TestNeedDaemonReloadConSystemdVero`
  (`cmd/gestrip`) scrive in `/etc/systemd/system` un'unità sua, la riscrive senza ricaricare e controlla che systemd dica
  «no», «yes» e, dopo il `daemon-reload`, di nuovo «no»: è la risposta su cui si appoggia `deploy/posa.sh`. Si accende con
  `GESTRIP_PROVA_RICARICA=1` in un passo a sé di `ci.yml`; su un PC di sviluppo si salta.
- **In lista per la 211c**: la richiesta (`scambio.CodificaRichiesta`), l'attesa dell'esito col suo id e con il tempo
  massimo, il giornale, l'eccezione di `serve` (D-214); e l'eccezione della D-207 deve leggere anche l'esito in
  `stato.json` e non valere se è «fallito» (buco del blackout fra lo scambio e la scrittura del giornale).
- **In lista per la 212** (fatto, vedi «Ritorno automatico»): il ritorno automatico; un binario vecchio rimesso dal
  ritorno non legge uno stato scritto in un formato più nuovo (con la regola qui sopra): il ritorno deve tenerne conto.
- **Resta** alla 217 la prova vera su una macchina di prova (systemd, protezioni, versione rotta); alla T5.4
  l'installazione delle unità e delle cartelle (`/var/lib/gestrip-scambio` root 0755, `/var/lib/gestrip/scambio`
  dell'utente del servizio 0700), il `TimeoutStartSec` di `gestrip.service` sotto `TempoAvvio` e il nome dell'utente
  del servizio.

## gestrip aggiorna (slice 211c, D-220)

`gestrip aggiorna CARTELLA` (`cmd/gestrip/aggiorna.go`): l'aggiornamento lanciato dal tecnico dalla console, **come
utente del servizio** (D-214). Usa il giornale (210), il backup di sempre (124) e l'aiutante root (211b). Chiude la
voce OPS-22 in parte (la prova vera è della 217).

- **Percorsi fissi** (nessuna opzione `-db`/`-config`: il giornale deve essere quello che legge `serve`, la richiesta
  quella che guarda `gestrip-scambio.path`): database `/var/lib/gestrip/gestrip.db` (giornale e lucchetti nella sua
  cartella), configurazione `/etc/gestrip/apparecchio.conf`, radice, stato e richiesta dalle costanti di
  `internal/scambio`. I test li cambiano nella struttura `ambienteAggiorna`.
- **Orario (D-215):** `aggiorna.Regola{Giorni, Fasce: [{06:30, 21:00}]}` = orario di **apertura**; si installa
  21:00–06:30 nei giorni aperti e a qualsiasi ora nei giorni chiusi. I giorni sono quelli della D-17
  (`jobs.giorni_apertura`, letti con `jobs.LeggiConfig`). Se la riga manca, è vuota o illeggibile
  (`Config.GiorniLetti()` falso) **per aggiorna sono aperti tutti i giorni** (si installa solo di notte); il ripiego
  martedì–sabato dei lavori automatici non cambia. La fascia non attraversa la mezzanotte: la coda oltre la
  mezzanotte della D-214 (211a) qui non ha effetto. Nessuna impostazione nuova.
- **Ordine dei passi:**
  1. rifiuti che non toccano niente: root (euid 0); segreti nell'ambiente; la cartella
     `/var/lib/gestrip/scambio` con gli stessi controlli dell'aiutante della 211b: cartella vera (non un
     collegamento), **di chi lancia il comando** (l'aiutante prende come utente del servizio il proprietario di quella
     cartella), non scrivibile da gruppo e altri, gruppo principale dell'utente (dal database degli utenti) diverso da
     root; `current` deve essere la versione del binario lanciato («lancia il gestrip di /opt/gestrip/current»;
     `current` illeggibile → rifiuto); verifica completa del pacchetto
     (`pacchetto.VerificaConChiaviDelProgramma`: oggi le chiavi del programma sono vuote, quindi ogni pacchetto vero
     si rifiuta; i test usano la chiave finta); `aggiorna.Ammissibile` con `MassimoInstallato(scambio.Radice,
     scambio.FileStato)`; dalla 266 (D-262, D-294) il programma dell'estrazione: se la configurazione lo prende da `current/`, il
     manifest deve averlo ed eseguibile, anche se oggi manca già (`programmaNelPacchetto`; altrove, o con un «..» nel percorso, non si
     controlla niente); chiavetta dei backup non configurata, o configurata ma non utilizzabile
     (`backup.ControllaChiavetta`: non montata, stesso dispositivo dei dati, non scrivibile). Il database non si apre;
  2. lucchetto del giornale (tenuto **per tutto il giro, attesa compresa**), poi il **lucchetto dell'aggiornamento**
     `.lucchetto-aggiornamento` (`giornale.PrendiAggiornamento`, tenuto solo da aggiorna, lasciato per primo), poi
     lucchetto dei backup: occupati → rifiuto, prima di `Inizia`. Dalla 274 **il database si apre solo qui**, con i lucchetti presi,
     il giornale non fermo, lo stato dell'aiutante letto e senza dati in movimento, `current` riletto e ancora uguale al programma:
     prima l'aiutante di un altro comando poteva spostarlo in quel momento. Poi, ancora prima di `Inizia`, i rifiuti che lo leggono
     (copia isolata, negozio aperto) e una richiesta già presente. Il database si chiude prima di lasciare i lucchetti. Lo stesso in
     `torna-indietro` e in `gestrip notte`, che usa gli stessi due giri;
  3. `giornale.IniziaConId` (operazione «aggiornamento», da = versione del programma, a = versione del pacchetto,
     passi «backup a caldo verificato», «avvio e controllo», **id = l'id della richiesta**); passo 1: `backup.Giro`
     sulla chiavetta configurata con la verifica completa (senza copia remota); poi lucchetto dei backup e database
     lasciati;
  4. **ricontrollo dell'orario**: se nel frattempo il negozio è aperto, niente richiesta, il backup resta, giornale
     «fallita con ritorno pulito» (niente è cambiato: è l'esito onesto fra i tre esistenti, e non ferma `serve`). Il
     testo, a schermo e nell'errore del giornale, comincia con **«rimandato: negozio aperto, nulla cambiato»** (il
     backup fatto resta; si può riprovare a negozio chiuso): non deve sembrare un guasto (coordinatore, D-220);
  5. passo 2, «avvio e controllo», scritto **prima** della richiesta (da lì l'aiutante può avviare la nuova in ogni
     momento); da qui **SIGHUP e SIGINT sono ignorati** (Ctrl-C, terminale chiuso) e lo dice a schermo; SIGTERM no.
     Subito dopo si ricontrolla il contesto: se è già chiuso (un segnale arrivato prima), niente richiesta e «fallita
     con ritorno pulito»;
  6. richiesta `{"formato":1,"id","versione","sorgente"}` (`scambio.CodificaRichiesta`): temporaneo 0600 nella
     cartella, fsync, collegamento fisso su `richiesta.json` (mai sopra una che c'è), fsync della cartella;
  7. attesa dell'esito con **quell'id** in `stato.json`, ogni 2 s, al più **110 minuti** (dalla 212; 65 nella 211c)
     misurati con l'orologio monotono (`clock.Parti`, come l'attesa della 211b: un cambio dell'ora di sistema non la
     allunga né la accorcia; `tempoAttesaEsito`: `TimeoutStartSec=105min` di `gestrip-scambio.service`
     (`scambio.TempoMassimoAiutante`) contiene copia del database, le due attese da 15 min (nuova e, nel ritorno,
     vecchia) e i `TempoSystemctl` 3 min per chiamata; 5 minuti in più per la unit path e la scrittura dell'esito; un
     test lo tiene sopra il tetto). Un esito con un altro id non conta.
- **Dall'esito al giornale:**
  - «riuscito» → «riuscita», uscita 0;
  - «fallito», «fallito-prima» o «ritornato» (212) con `current` sulla versione di prima → «fallita con ritorno
    pulito», uscita 1 (il messaggio suggerisce di riavviare il servizio se non risponde; con «ritornato» dice dove
    sono i dati della nuova e che tutti devono rifare il login);
  - un esito che non è «riuscito» con `current` sulla nuova (anche «interrotto» o un ritorno non riuscito) o `current`
    illeggibile → **«fallita senza ritorno» per prima cosa**, prima di ogni altra azione, uscita 3: dopo un riavvio la
    nuova si ferma sul giornale senza migrare;
  - nessun esito entro il tempo → «fallita senza ritorno», uscita 3, con l'ultimo errore di lettura del file di stato
    nel messaggio; **dopo** il giornale la richiesta rimasta (mai letta) si toglie, così non fa partire uno scambio
    più tardi;
  - SIGTERM durante l'attesa → nessun esito scritto: il giornale diventa «interrotta» e ferma `serve`, uscita 3.
- **Codici d'uscita:** 0 riuscito; 1 rifiuto o fallimento con GestRip sulla versione di prima; 2 uso sbagliato; 3
  fallito dopo lo scambio, esito mancante o attesa interrotta: GestRip fermo, serve il tecnico (`gestrip giornale
  stato`).
- **Eccezione della D-207 per `serve`** (`eccezioneDellAggiornamento` in `cmd/gestrip/giornale.go`): con il giornale
  «in corso» `serve` parte solo se insieme: stato `InCorso` **e lucchetto dell'aggiornamento tenuto**
  (`giornale.AggiornamentoInCorso`: il lucchetto delle operazioni da solo non basta, perché lo tengono anche restore,
  import, conferma-ripristino e risolvi; senza questo, dopo un aggiorna ucciso un restore in corso farebbe passare
  `serve`); operazione «aggiornamento»; passo corrente «avvio e
  controllo»; versione di arrivo = `versione.Versione` del binario; id valido nel giornale; `stato.json` per quell'id
  non dice «fallito» (assente → vale; illeggibile o senza permessi → non vale; «fallito» con un altro id → non conta).
  Dalla 283 la nuova passa con «prova-in-corso» e nessuna delle due con «cambio-in-corso» (D-285).
  Dalla 212 la nuova non passa neanche con «ritorno-in-corso», «ritornato» o «fallito-prima» per quell'id, e c'è l'eccezione della
  **vecchia** (sezione «Ritorno automatico»).
  Dopo un blackout il giornale è «interrotta» (lucchetto libero) e l'eccezione non vale. Una riga negli avvisi dice
  che è partita per l'eccezione.
- **Campo `id` del giornale:** facoltativo, 32 cifre esadecimali minuscole, entrato nel formato 1 (nessuna macchina ha
  ancora un giornale); con una risoluzione a mano è illeggibile.
- **Lucchetto del giornale su altri comandi** (solo il lucchetto, mai `Inizia`, nessun rifiuto per un giornale fermo):
  `restore` e `import` nella cartella dei dati della macchina (`/var/lib/gestrip`: la cartella nuova del ripristino non
  c'è ancora, e un import rifiutato non deve lasciare niente accanto alla destinazione); `conferma-ripristino`, nella
  cartella di `-db`, dalla slice 283 ha la guardia intera della console. Nei test `datiDellaMacchina` è una cartella temporanea (`TestMain` di `cmd/gestrip`, passata ai
  figli con `GESTRIP_TEST_DATI_MACCHINA`): nessun test tocca `/var/lib/gestrip`. Una cartella che non c'è: niente lucchetto (non c'è niente da escludere).
  Occupato → «un'altra operazione sul programma … è in corso adesso … non ho fatto niente». Il notturno non lo prende
  (correzione della D-207); il backup a mano sì **dalla slice console (D-227)**, con reset-link, primo-titolare,
  invito, esporta-dettati, backup-remoto, prova-backup, chiave-backup, chiave-sftp e verifica-backup, che in più
  (tranne verifica-backup) rifiutano un giornale fermo: sezione «Comandi della console e giornale (slice console,
  D-227)».
- **Root rifiutato** (giornale e lucchetto sono dell'utente del servizio): `aggiorna`, `giornale risolvi`, `restore`,
  `conferma-ripristino`, `import` («questo comando non si lancia come root (né con sudo)…»); dalla slice console
  (D-227) anche i comandi della console che scrivono nella cartella dei dati e `verifica-backup`, e il messaggio dice
  come lanciarli: `sudo -u gestrip gestrip …` (fino alla 225a c'era il segnaposto `<utente del servizio>`). `giornale
  stato` resta libero (sola lettura).
- **Messaggi** principali: «adesso non si aggiorna: il negozio è aperto (martedì 06:30–21:00): si aggiorna dalle 21:00
  alle 06:30 nei giorni di apertura, a qualsiasi ora nei giorni di chiusura. Non ho toccato niente»; «la chiavetta dei
  backup non è configurata …»; «pacchetto rifiutato: …»; «Richiesta di scambio scritta … Aspetto il suo esito, al più
  65 minuti. Non spegnere il computer: Ctrl-C e la chiusura del terminale adesso sono ignorati.»; «Aggiornamento
  riuscito: GestRip ora è alla versione …». (Dalla 212: «… al più 110 minuti …».)
- **Fuori:** ritorno automatico (212), canale e download (213: fatti, sezione «Aggiornamenti da internet»), torna-indietro (214: fatto, sezione «Torna indietro dalla console»), procedura guidata (215), systemd
  e blackout veri (217), utente di sistema, unità e `TimeoutStartSec` (T5.4), pagina di blocco nel browser, fasce
  diverse per giorno.
- **Test:** `cmd/gestrip/aggiorna_linux_test.go` (giro riuscito con la nuova che parte durante l'attesa, esiti
  fallito con current vecchia/nuova/interrotto/illeggibile e `serve` che non parte, attesa scaduta, 13 rifiuti prima
  del giornale, backup fallito finto e vero su una chiavetta non montata, ricontrollo dell'orario, richiesta non
  scritta, regola dell'orario con giorni chiusi e ora legale, tabella dell'eccezione, `serve` vero con l'eccezione,
  root, lucchetto occupato, SIGHUP/SIGINT ignorati in un processo figlio); `internal/giornale/id_test.go`;
  `internal/jobs/giorni_letti_test.go`.

## Ritorno automatico (slice 212, D-222)

Se la versione nuova non risponde, l'aiutante dello scambio (211b) rimette **la versione di prima con il database di
prima**: mai la vecchia sui dati già cambiati (D-204, D-214 risposta 5). I dati scritti dalla nuova restano su disco,
messi da parte con una rinomina, mai cancellati.

- **Copia del database di prima, sempre** (anche senza migrazioni: l'aiutante non sa se la nuova migrerà), a servizio
  fermo, dopo la fermata e prima di `Scambia`. La fa il binario **vecchio** (`releases/<da>/bin/gestrip`, mai il
  nuovo) come utente del servizio, come `versione`: `gestrip copia-per-il-ritorno ID` (`scambio.ComandoCopia`,
  `cmd/gestrip/copia_ritorno.go`; ambiente vuoto, cartella `/`, gruppo di processi suo, `TempoCopiaDatabase` 15
  minuti, stderr con un tetto nell'errore). Il sottocomando rifiuta root, vuole un id valido, quell'aggiornamento
  «in corso» nel giornale con il lucchetto dell'aggiornamento tenuto (slice 283, voce 75: a mano non parte) e il database file
  normale (non lo crea), crea `/var/lib/gestrip/scambio-prima/` e `scambio-prima/<id>/` (0700; quella dell'id non deve
  esistere) e chiama `db.CopiaPerIlRitorno`: `VACUUM INTO` (`CopiaACaldo`, file 0600 creato in modo esclusivo), poi
  sulla copia la chiave del server rinnovata (sotto, D-171), journal **DELETE** (un file solo, niente `-wal` da portare
  con lei; `serve` la rimette in WAL), `quick_check` e stesso numero di migrazioni dell'originale, fsync del file e
  delle cartelle. **Root non apre mai SQLite.**
- **Prima della fermata** (`controllaSpazio`, rifiuto con «fallito» e servizio mai toccato): la cartella dei dati
  dell'utente del servizio (aperta `O_DIRECTORY|O_NOFOLLOW`, proprietario, non scrivibile da gruppo e altri), il
  database file normale suo (un collegamento simbolico si rifiuta), e spazio libero (`disco.SpazioLibero`) per
  database + `-wal` + `MargineSpazio` (64 MiB). Lo spazio per la copia della migrazione della nuova (`backupPrima`) non
  si conta: se manca, la nuova non migra e non parte, e il ritorno sono solo rinomine.
- **Dopo la copia** root la controlla senza aprirla: `scambio-prima/<id>/gestrip.db` file normale dell'utente del
  servizio, nessun permesso per gruppo e altri (anche 0640 si rifiuta), non vuoto, nessun `-wal` o `-journal` accanto
  (un collegamento lì ha il suo messaggio) e, dalla slice 223 (D-230, voce 49), l'intestazione **non in WAL**
  (`copiaNonInWAL`: root legge solo i primi 20 byte con `O_NOFOLLOW|O_NONBLOCK`, dallo stesso dispositivo e inode, e
  rifiuta se comincia come un database SQLite e il byte 18 o 19 vale 2, `scambio.IntestazioneInWAL`, la stessa
  funzione di `controllaCopiaDiPrima` della console e della pagina della 215a: la copia nasce in journal DELETE, in WAL vuol
  dire aperta da un programma dopo la copia, anche chiusa in modo ordinato senza `-wal` accanto; un file che non
  comincia come SQLite non si giudica lì). Vale in tutti i chiamanti di `controllaCopiaIn`: dopo la copia, nei
  ricontrolli del ritorno (`scambiaIlDatabase`) e nei controlli del torna-indietro della 214. Se no, «fallito-prima». Dispositivo, inode e dimensione della copia
  controllata si ricordano: il ritorno la rimette solo se è ancora la stessa, altrimenti «fallito» («non è più quella
  controllata»), database della nuova lasciato com'è.
- **Ordine del ritorno** (`ritorno` in `internal/scambio/flusso.go`, `rimettiIlDatabase` in `ritorno_linux.go`):
  1. stop della nuova (se non riesce: niente ritorno, database non toccato, «fallito», `current` sulla nuova);
  2. **prima il database**: ricontrolli (copia, database e `-wal`, `-shm`, `-journal` file normali dell'utente del
     servizio, mai collegamenti); il database e i vicini presenti vanno da parte con rinomine a
     `gestrip.db.dopo-<id>-<UTC>` (+ `-wal`, `-shm`, `-journal`: il gruppo si apre ancora come un database); poi la
     copia va al posto di `gestrip.db`; poi fsync della cartella dei dati e di quella della copia. Tutte rinomine
     `renameat2 RENAME_NOREPLACE` relative alle cartelle aperte con `O_NOFOLLOW` (una rinomina non segue mai un
     collegamento: al peggio sposta il collegamento). Se una rinomina fallisce, quelle fatte si disfano in ordine
     inverso; se anche il disfare non riesce, o se l'fsync dopo le rinomine non riesce, l'esito porta comunque il
     percorso dei dati messi da parte. Il `-wal` va via **prima** che la copia entri: un `-wal` della nuova accanto
     alla copia verrebbe applicato a lei;
  3. **poi `current`** alla vecchia (`scambiaDopoIlDatabase`, che non guarda le versioni); se non riesce o non è durevole, «fallito» con il
     database di prima già al posto, servizio fermo (slice 272, D-269);
  4. «**ritorno-in-corso**» in `stato.json` **prima** di avviare la vecchia (esito di transizione: l'eccezione di
     `serve` per la vecchia lo accetta, gestrip aggiorna no e continua ad aspettare; D-222, aggiunta del coordinatore);
  5. start e lo stesso controllo della nuova (`aspettaLaVersione`: attivo, `/healthz` «ok», `/proc/<pid>/exe` = binario
     **vecchio**); solo dopo che la vecchia ha risposto, «**ritornato**». Se la vecchia non risponde: stop e «fallito»
     («ritorno fatto … ma la versione di prima non risponde»), con database di prima e `current` sulla vecchia.
  I passi 1-4 non si fermano per un segnale (pochi secondi, `context.WithoutCancel`; un test lo fa cadere se si
  toglie); un segnale durante il passo 5 lo tronca: il servizio si ferma, poi «fallito» («interrotto da un segnale durante il controllo della
  versione di prima: servizio fermato»), e lo riaccende `dopoIlFallito` (slice 283, voce 74). Se la fermata riesce e il comando di sicuro non aspetta più non si scrive «fallito»: resta «ritorno-in-corso», il
  servizio si riaccende e finisce la ripresa della 276. `releases/<nuova>` resta installata (è stata corrente); il massimo non cambia.
  Ogni esito scritto dopo lo spostamento dei dati porta il loro percorso nel campo `dati_nuovi`.
- **Esiti nuovi** in `stato.json` (`aggiorna.EsitoRitornoInCorso`, `aggiorna.EsitoRitornato`,
  `aggiorna.EsitoFallitoPrima`):
  - «**ritorno-in-corso**»: database di prima rimesso, `current` sulla vecchia, che si sta avviando e controllando; se
    resta lì (aiutante morto) la vecchia parte lo stesso (il database è quello di prima) e aggiorna, allo scadere,
    fa come con l'attesa scaduta («fallita senza ritorno», uscita 3), dicendo dove sono i dati nuovi;
  - «**ritornato**»: come sopra e la vecchia ha risposto; dati della nuova in
    `/var/lib/gestrip/gestrip.db.dopo-<id>-<UTC>`;
  - «**fallito-prima**»: fallito dopo la fermata e prima dello scambio (fermata, copia del database, scambio con
    `current` ancora sulla vecchia, segnale): database mai toccato; scritto **prima** di riavviare la vecchia, e se
    l'avvio non riesce lo si aggiunge al messaggio. I rifiuti prima della fermata restano «fallito» (il servizio non è
    mai stato fermato);
  - «fallito»: tutto il resto (anche un ritorno non riuscito).
  Dalla 214b il torna-indietro ha altri due esiti, «rientro-in-corso» e «rientrato» (sezione «Torna indietro dalla
  console (slice 214, D-224)», paragrafo «La versione di prima non risponde»); il ritorno della 212 non li usa.
  **Formato di stato.json**: il formato resta 1 (nessuna macchina ha ancora uno stato); un solo campo nuovo,
  **facoltativo**, `dati_nuovi` (percorso assoluto pulito dei dati della nuova messi da parte): si scrive solo se non è
  vuoto e solo con «ritorno-in-corso», «ritornato» o «fallito» (dalla 214b anche con «rientro-in-corso» e
  «rientrato», dalla 274 con «dati-in-movimento», dove è obbligatorio), quindi uno stato senza ritorno è uguale byte per byte a
  quello della 211b. aggiorna prende il percorso dal campo, non dal testo del messaggio. Un
  programma di prima della 212 legge uno stato con questi esiti come **illeggibile**: aggiorna rifiuta e l'eccezione di
  `serve` non vale, cioè il verso prudente; non capita col ritorno, perché chi rilegge è la versione dell'aiutante (la
  vecchia, che ha già la 212), ma capiterebbe tornando a mano (214) a una versione di prima della 212: la 214 lo esclude (la versione di prima deve dire «sa: torna-indietro-1», quindi ha anche la 212).
- **Eccezione di `serve` per la vecchia** (D-220 stretta, `eccezioneDellAggiornamento`): con il giornale «in corso» la
  versione di prima parte solo se valgono tutte: le condizioni di sempre (stato `InCorso` e lucchetto
  dell'aggiornamento tenuto, operazione «aggiornamento», passo «avvio e controllo», id valido), **`Da` del giornale =
  questo programma**, e `stato.json` per **quell'id** dice esplicitamente «ritorno-in-corso», «ritornato» o
  «fallito-prima». Con «fallito»,
  «riuscito», un altro id, stato assente, illeggibile o senza permessi non parte. La nuova, per il suo id, passa solo
  senza esito, con «riuscito» o, dalla 283, con «prova-in-corso». Riga negli avvisi: «parto, sono la versione di prima (…)».
- **gestrip aggiorna**: «ritorno-in-corso» non è un esito, si aspetta. «ritornato», «fallito-prima» e «fallito» con
  `current` sulla versione di prima → «fallita con ritorno pulito», uscita 1; se l'esito ha `dati_nuovi` (anche
  «fallito» con la vecchia caduta subito dopo il ritorno) il messaggio dice dove sono i dati della nuova (non
  cancellarli) e che tutti devono rifare il login. Con `current` sulla nuova resta «fallita senza ritorno» per prima
  cosa, uscita 3 (con i dati nuovi nel messaggio, se ci sono). La corsa della prima versione (aggiorna chiudeva su
  «ritornato» scritto prima del controllo della vecchia) è chiusa da «ritorno-in-corso».
- **Cartella dei dati**: l'aiutante la vuole dell'utente del servizio e non scrivibile da gruppo e altri; gestrip
  aggiorna fa lo stesso controllo subito dopo quello della cartella dello scambio, **prima del backup**
  (`controllaCartellaDati`), così il rifiuto arriva prima di toccare qualcosa. Requisito per la T5.4 in
  `deploy/README.md`.
- **Regola per le migrazioni**: una migrazione tocca **solo il database**, mai file fuori (media, `secrets/`,
  configurazione, cache): il ritorno rimette solo il database, quindi un cambiamento fuori non tornerebbe indietro.
  Oggi è vero: le migrazioni sono file `.sql` incorporati eseguiti in una transazione, e `controllaIstruzioni` vieta
  `ATTACH`, `DETACH`, `VACUUM` e `PRAGMA`; l'unico file fuori è la copia `gestrip.db.prima-di-NNNN-*` di
  `backupPrima`, accanto al database, che il ritorno lascia dov'è.
- **Login annullati (D-171)**: il ritorno è un ripristino; nella copia la chiave del server si rinnova con lo stesso
  meccanismo del ripristino isolato (`rinnovaChiaveTenendoQuellaDelBackup`, condivisa con `IsolaRipristino`): la
  chiave di prima resta come chiave del backup (o resta quella più vecchia di un ripristino precedente), così
  sessioni, CSRF e galleria non valgono più e i link di clienti e artigiani sì. Si fa sulla copia al momento della
  copia (dall'utente del servizio, root non apre SQLite): se la copia non si usa, non cambia niente.
- **Permessi dell'unità**: dentro la cartella dei dati `InaccessiblePaths=-/var/lib/gestrip/secrets` e
  `ReadOnlyPaths=-/var/lib/gestrip/cache` (verificato: né l'aiutante né la copia li usano; la chiave rinnovata è nella
  tabella `segreti` del database). Fino alla 214 c'era anche `-/var/lib/gestrip/media`: tolto perché il torna-indietro
  ne fa collegamenti fissi (sezione «Torna indietro dalla console»). `ReadWritePaths=/opt/gestrip /var/lib/gestrip-scambio
  /var/lib/gestrip` (prima
  `/var/lib/gestrip/scambio`). Minimo: le rinomine del database cambiano le voci della cartella dei dati, quindi la
  vogliono scrivibile (un `ReadWritePaths` sul solo file è un montaggio, e un punto di montaggio non si rinomina); e il
  figlio della copia, nello stesso spazio dei montaggi, scrive in `scambio-prima/` e crea `-wal`/`-shm` accanto al
  database aprendolo in WAL. `TimeoutStartSec=105min` (`scambio.TempoMassimoAiutante`: l'ora della 211b + 15 min di
  copia del database + 15 min d'attesa della vecchia + 3 chiamate a systemctl, arrotondato; con «ritorno-in-corso»
  aggiorna aspetta anche l'attesa della vecchia, che ci sta dentro); `tempoAttesaEsito` di
  aggiorna 110 minuti. Due test li tengono coerenti.
- **Blackout (per la 217)**: uno spegnimento fra la rinomina del database e `Scambia` lascia `current` sulla nuova con
  il database di prima: al riavvio la nuova ripartirebbe sul database vecchio e lo rimigrerebbe, ma il giornale
  («interrotta», aggiorna è morto anche lui) la ferma prima del database. Uno spegnimento dopo `Scambia` e prima di
  «ritornato» lascia la vecchia sul suo database con il giornale «interrotta»: ferma anche lei finché il tecnico non
  risolve. SIGKILL e OOM dell'aiutante restano scoperti come nella 211b.
- **Bootstrap**: sa tornare indietro solo un aiutante che contiene già la 212 (l'aiutante è il binario **vecchio**).
  Un aggiornamento da una versione di prima della 212 si comporta come la 211b (la nuova che non risponde resta
  ferma, «fallita senza ritorno»); la prima installazione vera deve partire da una versione con la 212.
- **Fuori**: `gestrip torna-indietro` (214: fatto, sezione «Torna indietro dalla console (slice 214, D-224)»), `Restart=` e installazione delle unità (T5.4), prova vera (217), pulizia
  automatica di `gestrip.db.dopo-*` e `scambio-prima/*` (216a: fatta, sezione «Pulizia dei resti degli aggiornamenti
  (slice 216a, D-226)»). Le copie in `scambio-prima/` restano anche dopo un giro riuscito, fino alla pulizia (le
  ultime 3).
- **Test**: `internal/scambio/ritorno_linux_test.go` (ritorno riuscito con `-wal`, `-shm` e `-journal` e la sequenza
  «ritorno-in-corso» → «ritornato», rinomine non disfatte, fsync fallito, copia cambiata dopo il controllo, segnale
  durante il ritorno, vecchia che non risponde,
  spazio insufficiente o non misurabile, rinomina che fallisce a metà in tre punti con le rinomine disfatte, copia
  sempre anche nel giro riuscito, collegamenti simbolici al posto del database prima della fermata, della copia, del
  database o del `-wal` al momento del ritorno, copia leggibile da altri, fermata della nuova rotta, scambio verso la
  vecchia rotto); `flusso_linux_test.go` (fallito-prima scritto prima dell'avvio); `sistema_linux_test.go`
  (`copiaVera` con uno script: argomenti, ambiente, errore, tempo, mai root); `deploy_test.go` (righe dell'unità,
  tempi); `internal/db/ritorno_test.go`; `internal/aggiorna/stato_linux_test.go` (esiti nuovi);
  `cmd/gestrip/copia_ritorno_linux_test.go` (sottocomando e rifiuti); `aggiorna_linux_test.go` (eccezione: tutte le
  combinazioni per la vecchia e la nuova, `serve` vero per la vecchia; aggiorna con i nuovi esiti); `scambio_test.go`
  (percorso del database e attesa sopra il tetto dell'aiutante).

## Aggiornamenti da internet (slice 213, D-223)

GestRip controlla una volta al giorno se sul server c'è una versione nuova, la scarica, la verifica e lo dice al
titolare con un banner; **non la installa** (D-202: l'installazione resta `gestrip aggiorna` dalla console; il pulsante
«Aggiorna stanotte», la prenotazione e l'esecuzione notturna sono la 213b: fatte, sezione «Aggiorna stanotte (slice
213b, D-229)»). Codice in `internal/aggiornamenti`, il
lavoro in `serve` in `cmd/gestrip/aggiornamenti.go`.

- **Chiavi di `apparecchio.conf`** (sezione «Configurazione della macchina»): `aggiornamenti_canale` (`stabile` o
  `beta`, predefinito `stabile`; un altro valore, anche `Beta`, ferma la lettura con un messaggio che dice i due
  ammessi) e `aggiornamenti_indirizzo` (`apparecchio.ControllaIndirizzoAggiornamenti`: solo `https`, un host o un IP,
  porta facoltativa, percorso facoltativo fatto di pezzi `[A-Za-z0-9_-][A-Za-z0-9._-]*`, niente utente, `?`, `#`, `%`
  o `\`; la barra finale si toglie). **Nessun indirizzo predefinito**: vuoto vuol dire controllo spento, nessun lavoro e
  nessuna connessione. Sono proprietà della macchina: fuori dal database e dal backup.
- **Il canale della macchina vale per tutte le installazioni** (`aggiorna.Ammissibile`, sezione 211a): `gestrip
  aggiorna` da chiavetta lo legge dal file dell'apparecchio prima dell'ammissione; l'aiutante della 211b lo rilegge da
  root dal percorso fisso (`scambio.canaleDa`: come sshd e sudo, `/etc/gestrip` e `apparecchio.conf` devono essere di
  root, non scrivibili da gruppo e altri, il file un file normale e non un link; poi `apparecchio.LeggiCon` nella sola
  forma; file o cartella che mancano = stabile; file rifiutato o illeggibile = «fallito» prima di copiare, con il
  motivo, senza fidarsi della richiesta). **Limite:** `gestrip aggiorna -config X` legge il canale da X, l'aiutante
  sempre da `/etc/gestrip/apparecchio.conf`: se i due dicono cose diverse vince il più stretto, perché l'aiutante rifà
  l'ammissione (verso prudente, «fallito» dopo il backup). I download della 213 lo usano per l'indice e per
  l'ammissione. Il canale del programma non conta più: un programma beta su una macchina tornata stabile aspetta la
  stabile.
- **Indice per canale** sul server: `<indirizzo>/<canale>/indice.json` e `indice.json.minisig`, firmato con le stesse
  chiavi dei pacchetti (`pacchetto.VerificaFirmaConChiaviDelProgramma`: Ed25519 prehashed, forma canonica, key id
  noto; con le chiavi vuote fino alla D-201 ogni indice si rifiuta). Formato 1, JSON stretto come il manifest (un solo
  oggetto, tutti i campi, nessuno sconosciuto o ripetuto):

  ```
  {"formato":1,"canale":"stabile","versione":"1.3.0","pacchetto":"gestrip-1.3.0.tar",
   "dimensione":48234496,"sha256":"<64 cifre esadecimali minuscole>"}
  ```

  Commento fidato **vincolante** `gestrip-indice <canale> <versione>` (diverso da quello del manifest: la firma di un
  manifest non vale come indice). Controlli, in quest'ordine: firma sui byte letti, JSON, formato, `canale` uguale a
  quello del percorso (cioè della macchina), versione valida, commento fidato, nessuna beta nell'indice del canale
  stabile (l'indice del canale beta può indicare anche una stabile), `pacchetto` esattamente `gestrip-<versione>.tar`,
  `dimensione` da 1 byte a `MassimoPacchetto` (2 GiB), `sha256`. Tetti: indice e firma al più 4 KiB ciascuno
  (`Content-Length` più grande o corpo più lungo: rifiuto), 30 s per richiesta.
- **Niente indietro pilotato dal server:** una versione non strettamente più nuova del programma, del massimo mai
  installato (`aggiorna.MassimoInstallato` sullo stato dell'aiutante) o di quella già pronta si ignora senza
  scaricare. **Versione ritirata:** se l'indice indica una versione più vecchia di quella pronta, la pronta si toglie
  (cartella e banner), con una riga `updates.withdrawn` nell'audit (una per versione) e una nel registro. La cartella
  prende subito il nome `.ritirata-<versione>` e si svuota; il nome resta finché la riga non è scritta, e i ritiri rimasti
  a metà si finiscono al controllo o all'avvio dopo (slice 243, D-243; limiti nella voce 61 di `domande-aperte.md`). Se è
  ancora piena, `gestrip aggiorna` con quel percorso la rifiuta (slice 244, D-244). Poi la
  versione dell'indice si scarica se è ancora più nuova di programma e massimo. Con la stessa versione non cambia
  niente.
- **Rinvii:** **nessun rinvio si segue**, né per l'indice né per il pacchetto, nemmeno verso lo stesso host in https
  (scelta più prudente della sola regola «mai verso http»: il pacchetto si scarica solo dall'indirizzo che dice la
  configurazione più il nome dell'indice firmato). Per lo scaricatore dei modelli c'è l'opzione nuova
  `modelli.Scaricatore.SenzaRinvii`; i modelli continuano a seguire i rinvii https come prima.
- **Contenitore:** un **tar semplice** della cartella del pacchetto (quella che `tools/pacchetto crea` produce e
  `gestrip aggiorna` accetta: `manifest.json`, la firma e i file), senza compressione: niente bombe di decompressione,
  i byte estratti non superano il tar, che ha già la SHA-256 dell'indice. Estrazione (`estraiTar`, solo libreria
  standard, dentro un `os.Root`): solo cartelle e file normali (collegamenti simbolici o fisici, dispositivi, FIFO e
  ogni altro tipo: rifiuto), percorsi relativi e puliti (niente `/` iniziale, `..`, `./`, `//`, `\`, controllo, UTF-8
  non valido, tetti di lunghezza della 208), ogni nome una volta, al più 10002 voci, ogni file al più 4 GiB e tutti al
  più la dimensione del tar; file nuovi (`O_EXCL`) 0600, 0700 se nel tar hanno un bit x, cartelle 0700. Poi la verifica
  completa di `gestrip aggiorna` (`pacchetto.Verifica` con inventario esatto e impronte, versione uguale a quella
  dell'indice, `Ammissibile` con il canale della macchina). **Requisito per lo strumento che preparerà il tar (per la
  217):** voci con i nomi relativi senza `./` davanti (`bin/gestrip`, non `./bin/gestrip`, e niente voce `.`) e senza
  intestazioni pax globali: `git archive` (che ne scrive una) e `tar -C dir .` (che scrive `./…`) così come sono non
  vanno bene; per esempio `tar -C dir -cf p.tar --format=ustar $(cd dir && ls -A)` o `archive/tar` in Go.
- **Cartella dei download:** `<cartella del database>/aggiornamenti`, in negozio `/var/lib/gestrip/aggiornamenti`
  (utente del servizio, 0700, controllata come la cartella dei modelli: cartella vera, dell'utente del processo, non
  scrivibile da gruppo e altri; flock sulla cartella per tutto il controllo). Dentro: `scaricamento/` (la cartella
  dello scaricatore dei modelli: `gestrip-<v>.tar.parziale` mentre scarica) e `<versione>/`, **il pacchetto pronto**,
  che si passa così com'è a `gestrip aggiorna`. Si tiene **solo l'ultima versione valida**: una nuova pronta toglie la
  vecchia; una versione installata intanto (massimo salito) si toglie al controllo dopo; le temporanee
  `.estrazione-<v>-<casuale>` e i tar si tolgono sempre. Un download **non valido** (SHA-256 sbagliata, risposta che
  non torna, pacchetto rifiutato) si cancella; uno **interrotto** (rete caduta, server giù, stop di `serve`) lascia il
  `.parziale` e il controllo dopo riprende con `Range`.
- **Lucchetto della cartella dei download** (`aggiornamenti.BloccaCartella`, flock sulla cartella, senza aspettare): lo
  tiene il controllo per tutto il giro, e `gestrip aggiorna` quando la sorgente sta sotto quella cartella (percorsi
  risolti dai link), preso prima della verifica e tenuto fino alla fine, attesa dell'esito compresa (come gli altri
  suoi lucchetti; occupato: rifiuto «la cartella dei download … è in uso», niente toccato). Subito dopo il lucchetto
  `gestrip aggiorna` rifiuta una versione ritirata (`aggiornamenti.SottoRitirata`, D-244). Con il lucchetto occupato
  il controllo salta il giro senza richieste né pulizie e riprova al tentativo dopo. **La 213b userà lo stesso
  lucchetto** per la prenotazione e l'installazione notturna (fatto: sezione «Aggiorna stanotte»). L'aiutante root non lo prende (la sua copia misurata in
  `releases/` è già al sicuro dalla pulizia).
- **Spazio:** prima di scaricare lo scaricatore vuole libera la parte che manca più il margine, e il margine qui è il
  tar intero più `aggiorna.MargineSpazio` (64 MiB, quello della 212), perché poi il tar si estrae accanto; prima
  dell'estrazione si ricontrolla (tar più 64 MiB). Disco pieno: nessuna richiesta del pacchetto, niente resta.
- **Quando:** un lavoro in sottofondo di `serve` (come il backup notturno, non il pianificatore della 094: quello ha i
  tre lavori del negozio nel CHECK di `esecuzioni_lavori` e i canali della D-16, che qui non c'entrano). All'avvio
  `Riprendi` (nessuna connessione): la versione già scaricata più alta (solo cartelle vere: una voce collegamento si
  toglie, il link e non quello a cui punta), se ancora più nuova di programma e massimo, si riverifica per intero e
  torna pronta, il resto si toglie. Poi un giro al minuto; il controllo è dovuto una volta al giorno dal **minuto
  della macchina** in poi e **solo fra le 07:00 e le 19:59** (ora di Roma, tutti i giorni). Un rifiuto (indice o
  pacchetto non validi, rinvio, impronta o lunghezza che non tornano: `controlloChiuso`) chiude il giorno; solo rete,
  server giù, disco e cartella occupata si ritentano, al più 3 volte al giorno a 30 minuti di distanza, e un tentativo
  che cadrebbe dopo le 19:59 salta al giorno dopo. Lo stato sta in memoria: dopo un riavvio di `serve` nella fascia e
  passato il minuto si controlla di nuovo (una richiesta in più); un riavvio fuori fascia (per esempio alle 23:00 o
  alle 06:00) aspetta il minuto del giorno, quindi mai dentro la finestra d'installazione della D-215. Non parte
  senza `aggiornamenti_indirizzo`, con il programma di sviluppo, **senza chiavi fidate nel programma** (oggi, fino
  alla D-201: nessuna richiesta, una riga Info «controllo spento: nessuna chiave di firma»), con
  `-senza-lavori-automatici` (sviluppo e banco) e nella copia isolata. Lo stop di `serve` ferma richieste e download (contesto dei lavori); `serve` aspetta il lavoro.
- **Minuto della macchina** (`MinutoDellaMacchina`): HMAC-SHA256 con chiave l'identificativo della macchina su
  un'etichetta fissa, ridotto alla fascia **07:00–19:59** (ora di Roma). L'identificativo è uno che l'installazione ha
  già: `/etc/machine-id` (systemd, creato con il sistema), poi `/var/lib/dbus/machine-id`, poi il nome della macchina;
  senza niente, le 13:00. Niente di nuovo da scrivere o da mostrare; l'HMAC non lascia risalire al `machine-id` (come
  gli id per applicazione di systemd). Stessa macchina, stesso minuto; le macchine dei colleghi sparse sulla fascia.
  La fascia sta fuori dalla finestra d'installazione della D-215 (21:00–06:30 nei giorni d'apertura): la versione è
  già scaricata quando la finestra si apre. Nei giorni di chiusura il minuto resta quello.
- **Avviso:** banner solo per il titolare, sulle pagine interne dove c'è quello dei backup (non su Backup e firma),
  sul modello di `AllarmeBackup`, in HTML semplice (si vede senza JavaScript): «⬆ C'è un aggiornamento di GestRip — La
  versione 1.3.0 (canale stabile) è già scaricata e controllata. Per installarla apri la pagina Aggiornamenti e premi
  «Aggiorna stanotte».» (dalla 213b, D-229; prima «Per installarla chiama il tecnico.») (`id="update-ready"`;
  il canale è quello della versione). Legge la versione pronta in memoria, mai il disco. Nell'audit una riga
  `updates.ready` (attore `scheduler`, risorsa `update`, id la versione, dati versione e canale) **una volta per
  versione**: prima di scriverla si guarda se l'audit ne ha già una (vale anche dopo un riavvio). Nessun Telegram né
  email (risposta S2: solo banner per ora).
- **Registro del server:** esito di ogni controllo; il motivo di un rifiuto per intero (contiene al più l'indirizzo
  del server e le versioni, niente dati del negozio).
- **Test:** `internal/aggiornamenti` con chiave finta in memoria e server finto `httptest` TLS (indice e pacchetto
  validi → pronto e un annuncio; firma sbagliata di indice e pacchetto; commento fidato sbagliato; canale dell'indice
  diverso dal percorso; macchina stabile con una beta; versione vecchia o uguale a programma e massimo; indice e firma
  oltre il tetto; pacchetto oltre il tetto e server che manda più byte; disco pieno con l'aggancio dello spazio;
  download interrotto e ripreso con `Range`; SHA-256 sbagliata; rinvio di indice e pacchetto; indirizzo vuoto senza
  richieste; nessuna richiesta senza chiavi; cartella sotto lucchetto; versione ritirata; http rifiutato; pulizia delle versioni vecchie e dei download falliti; `Riprendi`; cartella non sicura;
  estrazione con i casi cattivi; minuto stabile e sparso; turni del giorno; annuncio una volta per versione su un
  database vero); `internal/apparecchio` (chiavi nuove), `internal/aggiorna` e `internal/scambio` (canale della
  macchina; `canaleDa` vero con proprietario, permessi e link di file e cartella), `cmd/gestrip` (`gestrip aggiorna`
  con il canale e con il lucchetto dei download tenuto fino all'esito o occupato; il controllo di `serve` spento senza
  indirizzo, in sviluppo o senza chiavi), `internal/web` (banner per ruolo e canale).
- **Fuori:** pulsante «Aggiorna stanotte», prenotazione ed esecuzione notturna (213b: fatti); pagina «Aggiornamenti» con
  versione, canale ed esito (216b); chiave vera (D-201); indirizzo vero del server (S1); lo strumento che prepara tar,
  indice e firma dell'indice per il server (`tools/pacchetto` oggi fa solo la cartella: in lista); Telegram/email.
- **In lista:** un indice vecchio rigiocato dal server (o da chi sta in mezzo con un certificato valido) può nascondere
  gli aggiornamenti: l'indice non ha una data e il programma non ricorda l'ultimo visto (limite accettato nella D-223);
  il firewall della T5.4 deve lasciare uscire `serve` verso il server degli aggiornamenti (https, porta
  dell'indirizzo); una versione scaricata restava su disco se poi l'indirizzo si toglieva dal file (il lavoro non
  parte più e non la pulisce): dalla 216a la svuota la pulizia dei resti, all'avvio di `serve` e ogni giorno.

## Torna indietro dalla console (slice 214, D-224)

`gestrip torna-indietro [-conferma TORNA-INDIETRO]` (`cmd/gestrip/torna_indietro.go`, lato root in
`internal/scambio/torna_indietro_linux.go`): rimette la versione di prima dell'**ultimo** aggiornamento riuscito con
il database com'era prima di quell'aggiornamento, cioè la copia `/var/lib/gestrip/scambio-prima/<id>/gestrip.db` che
l'aiutante fa in ogni giro (212), con la chiave del server già rinnovata (D-171): tutti rifanno il login, i link dati
a clienti e artigiani prima dell'aggiornamento restano validi, quelli dati dopo no. Quello scritto dopo l'aggiornamento
va da parte, mai cancellato. Un passo solo indietro, niente catene; un tentativo fallito pulito si può riprovare
(sotto, «Riprova»).

- **Comando**: come `gestrip aggiorna` (utente del servizio, percorsi fissi, nessuna opzione `-db`). Senza `-conferma`
  fa i controlli che dicono cosa si disferebbe (sotto, fino alla copia) e mostra: versione attuale → di prima, data
  dell'aggiornamento, «quello scritto dopo il … va da parte in /var/lib/gestrip/messi-da-parte/…», ripristini e import
  fatti dopo che finiscono da parte anche loro, «tutti devono rifare il login», «i link dati a clienti e artigiani dopo
  il … non funzioneranno più»; uscita 0, niente toccato (anche a negozio aperto: l'orario conta solo per farlo). Con
  `-conferma` e una parola diversa da `TORNA-INDIETRO` (anche vuota o minuscola): niente, uscita 1. La parola è
  `tornaindietro.Parola`, dalla 215b la stessa del campo della pagina (scelta provvisoria, S-d). Uscite come
  aggiorna: 0 riuscito, 1 rifiuto o niente cambiato, 2 uso sbagliato, 3 senza ritorno pulito (GestRip fermo sul
  giornale, serve il tecnico).
- **Rifiuti che non toccano niente** (uscita 1, prima del giornale): quelli di aggiorna (root, segreti nell'ambiente,
  cartella dello scambio e cartella dei dati, `current` ≠ binario lanciato, chiavetta dei backup non configurata o non
  utilizzabile, database assente, copia isolata, negozio aperto, richiesta già presente, lucchetti occupati) **più**
  (`aggiornamentoDaDisfare`): il giornale non ferma; la sua ultima operazione è un «aggiornamento» con esito
  «riuscita», A = questo programma e un id (o la catena della riprova, sotto); `stato.json` dice «riuscito» per
  quell'id, con gli stessi Da e A (o l'esito di un tentativo pulito, sotto);
  `releases/<da>` è una cartella vera; la copia `scambio-prima/<id>/gestrip.db` passa i controlli della 212 (cartelle
  vere, file normale di chi lancia, nessun permesso per gruppo e altri, non vuota, niente `-wal`/`-journal` accanto,
  nessun collegamento; dalla slice 223 anche l'intestazione non in WAL, `copiaDiPrimaNonInWAL` con
  `scambio.IntestazioneInWAL` come l'aiutante: anteprima, comando e pagina della 215a rifiutano prima di scrivere la
  richiesta, «la copia del database di prima … è in modalità WAL…»). Dopo aver preso i lucchetti (giornale, aggiornamento, backup) l'aggiornamento da disfare si
  rilegge: se è cambiato, rifiuto.
- **Ordine** (come aggiorna, D-220): backup verificato sulla chiavetta (stesso `backup.Giro` con verifica completa,
  passo 1); giornale `torna-indietro`, da = attuale, a = di prima, id nuovo = quello della richiesta, passi «backup a
  caldo verificato» e «ritorno e controllo»; ricontrollo dell'orario dopo il backup («rimandato: negozio aperto, nulla
  cambiato», fallita con ritorno pulito); passo 2 scritto **prima** della richiesta; SIGHUP e SIGINT ignorati; richiesta;
  attesa dell'esito con lo stesso tempo massimo (110 minuti; «ritorno-in-corso» e «rientro-in-corso» non sono esiti:
  si aspetta).
- **Richiesta**: il formato 1 con un campo nuovo, `tipo`:
  `{"formato":1,"tipo":"torna-indietro","id":"<id>","versione":"<di prima>","riferimento":"<id dell'aggiornamento>"}`
  (niente `sorgente`). Senza `tipo` è l'aggiornamento della 211b, uguale byte per byte. Il parser resta stretto
  (4 KiB, campi sconosciuti o dell'altra forma rifiutati, `tipo` sconosciuto, `"aggiornamento"` esplicito compreso,
  rifiutato, riferimento uguale all'id rifiutato).
- **Aiutante** (il binario corrente, cioè l'attuale), in quest'ordine:
  1. controlli da root, tutti prima di toccare il servizio («fallito», zero chiamate al servizio): c'è `current` (il
     «da» del giro); `stato.json` ha come ultimo esito quello del riferimento, «riuscito», con A = `current` e Da =
     la versione della richiesta (è **l'eccezione al «mai una versione più vecchia»**, solo per questo tipo e solo
     verso il «da» di quell'id; per l'aggiornamento resta `Installa`/`Ammissibile`), oppure l'esito di un tentativo
     pulito con quel riferimento (sotto, «Riprova»); da qui il riferimento va in ogni esito del giro (campo
     facoltativo `riferimento` di `stato.json`); `releases/<di prima>` cartella
     vera; cartella dei dati, database e vicini dell'utente del servizio; la copia (come la 212, poi dispositivo,
     inode e dimensione ricordati); l'archivio media, se c'è, cartella vera dell'utente del servizio sullo **stesso
     dispositivo** della cartella dei dati (`st_dev`); `messi-da-parte/`, se c'è, cartella vera dell'utente 0700.
     Il giornale non lo legge (è dell'utente del servizio). Niente verifica della firma: la versione di prima è già
     installata e verificata alla 211b;
  2. **la versione di prima deve contenere la 214**: `releases/<di prima>/bin/gestrip versione` come utente del
     servizio (come per la nuova nella 211b) deve dare la versione nella prima riga e la riga `sa: torna-indietro-1`;
     senza → «fallito» con «il ritorno a questa versione si fa a mano con il tecnico», servizio non toccato;
  3. stop dell'attuale (se non riesce: «fallito-prima», si riavvia l'attuale);
  4. **media da tenere**: crea `messi-da-parte/` (se manca) e `messi-da-parte/<AAAAMMGG-hhmmss>-<id>/` (UTC, id del
     torna-indietro) e dentro `media/` con le sottocartelle dell'archivio; collegamenti fissi (`linkat` senza
     `AT_SYMLINK_FOLLOW`, mai copie) dei soli file normali dell'utente del servizio; collegamenti simbolici, file di
     altri, FIFO e altri tipi si saltano con una riga nel registro dell'aiutante (giornale di systemd) e si contano: il
     numero va nel messaggio dell'esito («N voci dell'archivio media saltate …»); dopo ogni
     collegamento si controlla che il nome nuovo sia lo stesso inode visto. Dentro `media/` l'aiutante non apre niente
     per scrittura e non crea né cambia niente (un test confronta elenco, dimensioni, mtime e inode prima e dopo).
     Le cartelle nuove le crea root 0700 e le dà all'utente del servizio con `fchown` sul descrittore (aperte con
     `O_NOFOLLOW`, controllate dopo l'apertura). Un collegamento che fallisce (anche EXDEV) o un archivio cambiato →
     «fallito-prima»: database e `current` non toccati, l'attuale riparte, la cartella con i collegamenti già fatti
     **resta** (nessuna cancellazione) e il messaggio la nomina;
  5. **prima il database** (`scambiaIlDatabase`, lo stesso codice di `rimettiIlDatabase` della 212): `gestrip.db`,
     `-wal`, `-shm`, `-journal` in `messi-da-parte/<…>/gestrip.db` (stessi suffissi) con rinomine `RENAME_NOREPLACE`
     verso il **descrittore** della cartella aperto nel passo dei media, mai riaperta per nome (se
     `messi-da-parte/<nome>` non è più quella cartella, stesso dispositivo e inode, rifiuto: «fallito-prima»),
     la copia al posto del database, fsync delle tre cartelle; disfa se a metà. Non disfatto o fsync mancato →
     «fallito» con `dati_nuovi`, servizio fermo, e il messaggio dice che i dati possono essere da parte solo in parte
     (`NotaDatiIncerti`, slice 274: la console allora non aggiunge frasi sue); disfatto → «fallito-prima», l'attuale riparte;
  6. **poi `current`** alla versione di prima (`scambiaDopoIlDatabase`, slice 272, D-269; se non riesce o non è durevole: «fallito»
     con `dati_nuovi`, servizio fermo; se è durevole ma il collegamento vecchio è rimasto, o l'fsync è riuscito solo la
     seconda volta, si va avanti e lo dice una nota nei messaggi di «ritorno-in-corso» e «ritornato»);
  7. «ritorno-in-corso» con `dati_nuovi` = la cartella messa da parte, poi start e lo stesso controllo della 212
     (attivo, `/healthz` «ok», `/proc/<pid>/exe` = binario di prima) → «ritornato» (uscita 0 dell'aiutante).
  Dallo stop a «ritorno-in-corso» nessun segnale ferma i passi (`context.WithoutCancel`, un test lo fa cadere se si
  toglie); un segnale durante il controllo lo tronca e la versione di prima si ferma, come quando non risponde.
  **Segnale durante il controllo della versione di prima**: stop, «fallito» con `dati_nuovi`, database di prima e
  `current` sulla versione di prima, servizio fermo, niente rientro. Il massimo non cambia, `releases/<attuale>` resta.
- **La versione di prima non risponde** (slice 214b, D-225; `internal/scambio/rientro_linux.go`): se l'avvio fallisce
  o il controllo dà errore (non per un segnale) e la sua fermata riesce, l'aiutante torna da solo all'attuale con i
  **suoi** dati (se la fermata non riesce: «fallito» come sopra, servizio da controllare). Passi:
  1. «**dati-in-movimento**» con `dati_nuovi` (la cartella messa da parte) e `riferimento`, subito dopo la fermata e
     **prima** di ogni rinomina, poi una seconda fermata (slice 274, D-269): la versione di prima perde l'eccezione di
     «ritorno-in-corso» e l'attuale non ha ancora la sua. Fino alla 274 qui si scriveva già «rientro-in-corso». Se
     l'esito non si scrive o il servizio non si ferma: niente rientro, «fallito» come sopra;
  2. il database (`rimettiLAttuale`, funzione nuova: `scambiaIlDatabase` e il ritorno della 212 non cambiano).
     Controlli: `messi-da-parte/<…>` è ancora la cartella aperta nel passo dei media; `gestrip.db` della cartella dei
     dati è ancora la copia rimessa (dispositivo e inode ricordati nei controlli; il contenuto può essere cambiato,
     la versione di prima l'ha aperto); in `messi-da-parte/<…>/` ci sono **esattamente** `gestrip.db` e i vicini
     spostati dal torna-indietro (dispositivo e inode letti nei controlli e subito dopo lo spostamento, ricordati nel
     giro: un vicino cambiato, sparito o comparso è un rifiuto); tutti file normali dell'utente del servizio; i
     vicini del provato (li ha creati la versione di prima) si ricordano adesso e, come ogni file, dopo la rinomina il
     nome nuovo deve essere proprio il file controllato.
     Poi `messi-da-parte/<…>/prima-provata/` (creata da root 0700 e data all'utente del servizio, come le altre); il
     gruppo **provato** dalla versione di prima (`gestrip.db` e i vicini che ci sono) va lì; il gruppo
     **dell'attuale** torna nella cartella dei dati attraverso il descrittore già aperto, prima i vicini e
     `gestrip.db` per ultimo; rinomine `RENAME_NOREPLACE`, disfatte in ordine inverso se una fallisce, fermandosi al
     **primo** errore del disfa (il disco resta un prefisso della sequenza, mai i due gruppi mescolati); fsync delle tre
     cartelle (dati, cartella messa da parte, `prima-provata`). Il database provato **non torna mai** in
     `scambio-prima/<rif>`: è stato aperto e magari migrato, non è più la copia intatta (D-225; misurato: una copia
     aperta da `serve` e chiusa in ordine torna un file solo e passerebbe i controlli della copia, quindi non sono
     loro a escluderla);
  3. `current` all'attuale (`scambiaDopoIlDatabase`, con le stesse regole del passo 6 qui sopra: senza un cambio durevole
     l'attuale non si avvia), e solo allora «**rientro-in-corso**», che le permette di partire;
  4. avvio e lo stesso controllo, con lo stesso `TempoAvvio` (15 minuti), sul binario dell'attuale → «**rientrato**»
     (`dati_nuovi` = la cartella messa da parte, che contiene `prima-provata/` e i collegamenti dei media).
  Nessun login da rifare: il database è quello dell'attuale com'era prima del torna-indietro. L'archivio media non si
  tocca, i suoi collegamenti in `messi-da-parte/<…>/media/` restano. Dalla fermata della versione di prima alle
  rinomine nessun segnale ferma i passi (`context.WithoutCancel`); un segnale arrivato fin lì lascia l'attuale **non
  avviata** («fallito» subito: «rientro fatto, attuale non avviata per il segnale», database e `current`
  dell'attuale, servizio fermo); uno durante il controllo dell'attuale lo tronca. Nei messaggi con il database
  dell'attuale nella cartella dei dati non c'è «tutti i login annullati»; se una fermata non riesce il messaggio dice
  «fermata del servizio non riuscita» e non «servizio fermato» (vale anche per la fermata della versione di prima
  nella 214). Se anche il rientro non va:
  - controlli o rinomine disfatte: «fallito» con `dati_nuovi` come sopra (database provato e `current` sulla versione
    di prima, servizio fermo; una `prima-provata/` vuota può restare);
  - disfa non riuscito: «fallito» con un messaggio che dice a quale rimessa si è fermato il disfa (file, gruppo, da
    dove a dove) e in quale cartella sta ogni file dei due gruppi, `current` sulla versione di prima, servizio fermo;
  - fsync dopo le rinomine non riuscito: «fallito», database dell'attuale al suo posto ma non durevole (dopo un blackout
    può essere altrove: `NotaDatiIncerti`), `current` non
    toccato (sulla versione di prima), servizio fermo;
  - `Scambia` non riuscito con `current` ancora sulla versione di prima: «fallito» che dice dove sono i due database,
    servizio fermo;
  - l'attuale non risponde (o segnale durante il suo controllo): la si ferma, «fallito» con il database e `current`
    dell'attuale.
- **Esiti del torna-indietro** in `stato.json` (tutti con `riferimento` dopo il controllo dello stato):
  - «fallito» senza `dati_nuovi`: rifiuto prima della fermata, servizio non toccato (si può riprovare);
  - «fallito-prima»: fermata, collegamenti dei media o database non riusciti con niente cambiato, l'attuale riparte
    (si può riprovare);
  - «ritorno-in-corso» (transizione) e «ritornato»: database di prima e versione di prima, che risponde;
  - «dati-in-movimento» (transizione, 274): l'aiutante sta spostando i database, nel torna-indietro o nel rientro;
    non parte nessuna versione;
  - «rientro-in-corso» (transizione, 214b): la versione di prima non rispondeva ed è ferma; database e `current`
    dell'attuale sono di nuovo al loro posto (dalla 274) e l'aiutante la avvia e la controlla;
  - «rientrato» (214b): GestRip di nuovo sull'attuale con i suoi dati, database provato in
    `messi-da-parte/<…>/prima-provata/`; non si riprova;
  - «fallito» con `dati_nuovi`: tutto il resto (rinomine non disfatte, `current` non scambiato, rientro non riuscito):
    servizio fermo, serve il tecnico.
  Costanti in `internal/aggiorna` (`EsitoRientroInCorso`, `EsitoRientrato`), ammesse con `dati_nuovi`; formato 1
  invariato.
- **Dove va da parte** (domanda 7a del piano): `/var/lib/gestrip/messi-da-parte/<AAAAMMGG-hhmmss>-<id>/` con
  `gestrip.db` (e i vicini che c'erano) e `media/`. Il nome `gestrip.db.dopo-…` del ritorno automatico (212) non
  cambia. La pulizia a 90 giorni è della 216a (sezione «Pulizia dei resti degli aggiornamenti (slice 216a, D-226)»). **Avvertenza**: un ripristino o un import fatti dopo l'aggiornamento
  sono nel database di adesso, quindi finiscono anche loro da parte (niente si perde, ma per riaverli serve il
  tecnico).
- **Dall'esito al giornale** (`aspettaEsitoTornaIndietro`): «ritornato» con `current` sulla versione di prima →
  «riuscita», uscita 0 («Torna indietro riuscito … Tutti devono rifare il login … sono in …, non cancellarli»);
  `current` ancora sull'attuale e nessun `dati_nuovi` («fallito» di un rifiuto, «fallito-prima») → «fallita con
  ritorno pulito», uscita 1; «rientrato» con `current` sull'attuale (214b) → «fallita con ritorno pulito», uscita 1,
  con il testo: la versione di prima non risponde, GestRip è di nuovo sulla versione attuale con i suoi dati, nessun
  login da rifare, il torna-indietro non si riprova (serve il tecnico), il database provato è in
  `…/prima-provata` (i collegamenti dei media nella cartella messa da parte); tutto il resto (`current` sulla versione di prima senza «ritornato», `current`
  illeggibile, database già rimesso) → «fallita senza ritorno» per prima cosa, uscita 3, con il percorso dei dati messi
  da parte. Attesa scaduta e SIGTERM come aggiorna. Dopo un torna-indietro riuscito l'ultima operazione del giornale è
  «torna-indietro»: un secondo torna-indietro si rifiuta (un passo solo).
- **Riprova** (revisione della 214): dopo un tentativo chiuso «fallita con ritorno pulito» (orario ricontrollato dopo
  il backup, backup fallito, rifiuto dell'aiutante, «fallito-prima») si può rifare il torna-indietro. Il comando
  accetta come ultimo aggiornamento da disfare anche la catena: ultima operazione del giornale un «torna-indietro»
  «fallita con ritorno pulito» da questo programma, e nello storico del giornale (`giornale.Storico`, dal più
  recente) solo altri torna-indietro uguali (stesse versioni, stesso esito) e poi l'aggiornamento riuscito verso
  questo programma dalla stessa versione di prima; qualsiasi altra operazione o esito in mezzo, o uno storico
  illeggibile, è un rifiuto. Lo stato può dire ancora «riuscito» per l'aggiornamento (l'aiutante non è stato
  chiamato) o «fallito»/«fallito-prima» con `riferimento` = quell'aggiornamento, da questo programma alla versione di
  prima e senza `dati_nuovi`. L'aiutante accetta lo stesso esito solo con quel riferimento, senza `dati_nuovi` e con
  `current` ancora sull'attuale; con `dati_nuovi` o con `current` spostato rifiuta (serve il tecnico). Il campo
  `riferimento` di `stato.json` è facoltativo come `dati_nuovi` (formato 1 invariato: uno stato senza torna-indietro
  resta uguale byte per byte; vuoto, non valido o uguale all'id rende lo stato illeggibile). Un rifiuto
  dell'aiutante **prima** del controllo dello stato (nessuna `current`, stato di un altro aggiornamento)
  scrive «fallito» senza riferimento: da lì la riprova non passa più e serve il tecnico; con lo stato illeggibile invece
  non scrive nessun esito (slice 269 e 274). Dopo «rientrato» (o
  «rientro-in-corso» rimasto) con quel riferimento la riprova si rifiuta sia nel comando (`aggiornamentoDaDisfare`,
  anche nell'anteprima, con un messaggio che lo dice) sia nell'aiutante (prima di toccare il servizio): la copia non
  c'è più e la versione di prima non ha risposto (214b). Questo rifiuto **non scrive niente** in `stato.json` (né
  l'aiutante né il comando): «rientrato» resta con il suo riferimento, perché l'eccezione di `serve` per l'attuale
  dipende da lui (D-225, decisione 3); l'aiutante esce con l'errore e senza esito. Gli altri rifiuti non cambiano.
- **Eccezione di `serve`** (`eccezioneDelTornaIndietro` accanto a `eccezioneDellAggiornamento`): con il giornale
  «torna-indietro» in corso parte solo la versione di prima (A del giornale = questo programma), con il lucchetto
  dell'aggiornamento tenuto, id valido, passo «ritorno e controllo» e `stato.json` per quell'id «ritorno-in-corso» o
  «ritornato». L'attuale (Da) per quell'id riparte **solo** se `stato.json` di quell'id dice esplicitamente
  «fallito-prima» (database e `current` mai toccati, la riavvia l'aiutante; D-224 corretta) oppure, dalla 214b,
  «rientro-in-corso» o «rientrato» (la versione di prima non rispondeva, l'aiutante ha rimesso il database
  dell'attuale e `current`; la versione di prima non parte mai con questi due); con «ritorno-in-corso»,
  «ritornato», «fallito», «riuscito», stato assente, illeggibile o di un altro id resta ferma. Con «fallito-prima» il
  comando chiude il giornale «fallita con ritorno pulito» e dice che l'aiutante sta riavviando GestRip (se non
  risponde, `sudo systemctl restart gestrip.service`) e che si può riprovare. Le regole dell'aggiornamento non
  cambiano. La riga negli avvisi dice il passo vero del giornale e chi parte (versione attuale o di prima).
- **Accettato** (come per aggiorna): l'aiutante non controlla orario, backup né giornale (li controlla il comando,
  come utente del servizio). Una richiesta scritta a mano da un utente del servizio compromesso fa il torna-indietro
  senza giornale aperto: la versione di prima non trova il giornale «torna-indietro» e non parte, quindi il negozio si
  ferma; ma non dà root (l'aiutante rifà da root tutti i controlli su stato, `releases`, copia e media) e non perde dati
  (tutto va in `messi-da-parte/`).
- **`gestrip versione`** stampa dalla 214 la versione e poi le capacità, una riga `sa: <nome>` ciascuna
  (`scambio.UscitaVersione`; `sa: torna-indietro-1` e, dalla 215b, `sa: torna-indietro-2`, il marcatore del ritorno
  prenotato). Chi legge l'uscita: l'aiutante (prima riga = versione,
  dopo solo righe `sa: …` fatte di minuscole, cifre e trattini, tutto con l'a capo finale) e i test di `cmd/gestrip` e
  `tools/pacchetto`, aggiornati. Un aiutante di prima della 214 vuole esattamente `V\n` e rifiuterebbe una versione
  nuova con la 214 («non dice la sua versione»): vedi bootstrap.
- **Bootstrap**: si torna indietro solo **verso** una versione che contiene già la 214 (l'eccezione di `serve` per il
  torna-indietro sta nella versione di prima, che deve ripartire sul giornale aperto); verso una versione più vecchia
  la 214 rifiuta e il ritorno si fa a mano con il tecnico. E un aggiornamento **da** una versione di prima della 214
  **a** una con la 214 non passa (l'aiutante vecchio vuole `versione` di una riga sola): la prima installazione vera
  (217, T5.4) parte già da una versione con la 214, come per la 212.
- **Unità**: in `gestrip-scambio.service` `ReadOnlyPaths=-/var/lib/gestrip/cache` (prima anche
  `-/var/lib/gestrip/media`): un montaggio in sola lettura sopra media fa fallire `link()` con EXDEV anche sullo stesso
  disco. Restano `InaccessiblePaths=-/var/lib/gestrip/secrets` e `ReadWritePaths` com'era. Si perde la garanzia del
  kernel che l'aiutante non scriva nei media; resta quella del codice (sopra) ed è accettabile perché l'aiutante gira
  già da root con tutta la cartella dei dati scrivibile, database compreso. Motivi in `deploy/README.md`; il test
  dell'unità vieta ogni riga che monti l'archivio media. Il `TimeoutStartSec=105min` basta (stop, collegamenti,
  rinomine, attesa della vecchia 15 minuti, stop; con il rientro della 214b rinomine, avvio e attesa dell'attuale
  altri 15 minuti, stop: due `TempoAvvio` e sei chiamate a systemctl, come il giro dell'aggiornamento senza la copia
  del pacchetto e del database).
- **213**: il controllo da internet confronta già con `aggiorna.MassimoInstallato`, che dopo un torna-indietro resta la
  versione lasciata (stato e `releases/`): non la ripropone, né una fra le due; un test lo tiene.
- **Fuori**: la procedura nell'app (215), la pulizia a 90 giorni di `messi-da-parte/` (216a: fatta), la prova vera (217), i
  comandi della console che non guardano il giornale (lista della 212; fatto nella slice console, sezione «Comandi
  della console e giornale (slice console, D-227)»).
- **In lista**: (214b, fatto) ritorno automatico all'attuale con i suoi dati se la versione di prima non risponde.
  (216a, fatto) la pulizia a 90 giorni di `messi-da-parte/` tiene conto di `prima-provata/` (si cancella con la sua
  cartella). (Slice futura, D-225) un
  rifiuto dell'aiutante dopo «rientrato» non scrive niente in `stato.json` (l'eccezione di `serve` dipende da
  quell'esito): con una richiesta di riprova scritta a mano, che il comando non manda mai perché rifiuta prima, un
  comando in attesa arriverebbe al tetto dei 110 minuti; serve un rifiuto che il comando veda subito senza toccare
  `stato.json`, per esempio in un file a parte. (Voce 49, fatto nella slice 223) `controllaCopiaIn` rifiuta una copia
  con l'intestazione in WAL. (217) da provare sul vero: `fchown`/`fchmod` veri delle cartelle nuove e il controllo
  «creata da root» di `creaCartella` con uid diversi (i test girano senza root, con un `chown` finto).
- **Test**: `internal/scambio/torna_indietro_linux_test.go` (riuscito con `-wal`/`-shm`/`-journal` e media in
  sottocartelle con gli stessi inode, collegamenti simbolici e FIFO saltati e nel registro, archivio media identico;
  senza media; versione di prima senza la 214; 23 rifiuti prima della fermata fra copia assente/alterata/collegamenti,
  stato, `releases`, media su un altro dispositivo, `messi-da-parte`; collegamento che fallisce a metà con EXDEV e
  EPERM; fermata fallita; rinomine fallite con e senza disfare; vecchia che non risponde; scambio rotto; segnale
  durante i passi con la vecchia fermata; errore di `Scambia` dopo lo scambio in nota; voci saltate contate nel
  messaggio; cartella messa da parte sostituita fra media e database; riprova dopo «fallito» e «fallito-prima» e
  rifiuti con `dati_nuovi`, `current` spostato, altro riferimento; due tentativi falliti puliti e poi il terzo
  riuscito; «mai più vecchia» ancora valido per l'aggiornamento), `richiesta_torna_linux_test.go`,
  `sistema_linux_test.go` (capacità di `versione`), `deploy_test.go`; `cmd/gestrip/torna_indietro_linux_test.go`
  (anteprima, parola sbagliata, opzioni, giro riuscito con ordine e eccezione durante l'attesa, esiti e uscite, 29
  rifiuti, orario dopo il backup, tabella dell'eccezione con tutte le combinazioni compresa l'attuale con
  «fallito-prima», `serve` vero, cartella media, riprova dopo orario, backup fallito, rifiuto, «fallito-prima» e
  catene di due e tre tentativi, riprova rifiutata con `dati_nuovi`, `current` spostato, riferimento sbagliato o
  assente e catene con altro in mezzo); `internal/aggiornamenti/torna_indietro_linux_test.go`;
  `internal/aggiorna/stato_linux_test.go` (campo `riferimento`); `internal/giornale/storico_test.go`. Dalla 214b:
  `internal/scambio/rientro_linux_test.go` (rientro riuscito con stessi inode del database dell'attuale e dei vicini,
  provato in `prima-provata`, ordine delle rinomine, media invariati, `scambio-prima/<rif>` senza database; senza
  vicini; attuale che non risponde; fermata della versione di prima rotta; rinomine che falliscono in sette punti con
  e senza disfa, confrontando il messaggio con il disco; fsync rotto; `Scambia` rotto prima e dopo lo scambio; inode
  sostituiti della copia e del database dell'attuale e vicini sostituiti o comparsi dei due gruppi; disfa fermato
  alla prima rimessa rotta, a metà e all'ultima, con il disco confrontato con il messaggio; fermate non riuscite nel
  messaggio; segnali nel controllo della versione di prima, nella sua fermata (attuale non avviata) e nel controllo
  dell'attuale; esiti non scritti; riprova rifiutata dopo «rientrato» e «rientro-in-corso» con `stato.json` uguale
  byte per byte),
  `cmd/gestrip/rientro_linux_test.go` (uscita 1 e testo, eccezione di `serve` a ogni passo del rientro, riprova
  rifiutata nell'anteprima e con la conferma con `stato.json` invariato e l'eccezione per l'attuale che vale ancora, «rientro-in-corso» che non chiude l'attesa, altri esiti con uscita 3,
  tabella dell'eccezione con i due esiti nuovi), `internal/aggiorna/stato_rientro_linux_test.go`;
  `TestTornaIndietroVecchiaNonRisponde` ora fa il rientro (con l'attuale che non risponde).

## Pulizia dei resti degli aggiornamenti (slice 216a, D-226)

Quello che aggiornamenti, ritorni, torna-indietro, rientri e download lasciano sul disco non si accumula più per
sempre. Regole di Stefano (D-203): le scritture messe da parte si tengono **90 giorni** e poi si cancellano con
avviso; si tengono le **ultime 3** copie del database fatte prima delle migrazioni; si tengono le **ultime 3**
versioni. La pagina «Aggiornamenti» è la 216b.

- **Chi fa cosa.** Le versioni in `/opt/gestrip/releases` (di root) le pota l'**aiutante root** dello scambio
  (`aggiorna.PotaVersioni`, chiamata in `esegui` senza una richiesta, oppure dopo averla segnata «cominciata» nel
  registro (slice 274) e prima di `Installa`: mai prima di un rifiuto senza esito o di una ripresa). Tutto il resto, nella cartella dei dati, lo fa **`serve`** come utente del servizio con
  un lavoro in sottofondo (`internal/pulizia`, `cmd/gestrip/aggiornamenti.go` `puliziaDeiResti`), con le stesse
  condizioni dei lavori automatici (mai nella copia isolata né con `-senza-lavori-automatici`).
- **Versioni (aiutante).** Restano sempre: `current`; il `Da` e l'`A` dell'ultimo scambio in `stato.json` (il `Da`
  dell'ultimo aggiornamento riuscito serve al torna-indietro; dopo un torna-indietro fallito pulito l'`A` è la
  versione verso cui si riprova); **ogni versione più nuova della corrente** (toglierla abbasserebbe il pavimento di
  `MassimoInstallato`). Poi le più alte fra le più vecchie della corrente finché le tenute sono 3 in tutto
  (`aggiorna.VersioniDaTenere`, la corrente compresa); le altre si tolgono una alla volta con `TogliVersione`
  (rinomina atomica in `releases/<v>.tmp-<cifre>`, fsync di `releases`, rimozione: un giro interrotto lo finisce
  `PulisciTemporanee`). `stato.json` illeggibile o assente, `current` mancante o illeggibile: niente potatura. Solo
  cartelle vere con il nome esattamente di una versione; un collegamento o un altro nome non si tocca. Un errore è
  una riga nel registro dell'aiutante (giornale di systemd) e il giro va avanti. Nessun campo nuovo in `stato.json`.
- **Il lavoro di `serve`.** All'avvio: svuota i download se l'indirizzo è vuoto (sotto) e rilegge i dati messi da
  parte per il banner (senza lucchetti, senza cancellare; scrive gli avvisi dovuti). Poi un giro al minuto; la pulizia è dovuta **una volta al
  giorno fra le 07:00 e le 19:59** (ora di Roma, fuori dalla finestra d'installazione della D-215, come il controllo
  della 213: non tiene il lucchetto del giornale quando il tecnico aggiorna). Stato in memoria: dopo un riavvio nella
  fascia rigira (innocuo). Con il **lucchetto del giornale occupato** il giorno non si perde: al più 6 riprove a 10
  minuti l'una dall'altra (`RiproveOccupato`, `AttesaRiprova`), sempre dentro la fascia, poi il giorno si salta. Il
  giro **si salta per quel giorno** (riga Info con il motivo) se il giornale ferma (in corso, interrotto, fallito
  senza ritorno, illeggibile), se c'è `scambio/richiesta.json` (o non si riesce a guardare) o se `stato.json` è illeggibile. Altrimenti, **tenendo il
  lucchetto del giornale**:
  1. le temporanee `.pulizia-<16 cifre esadecimali>` rimaste nella cartella dei dati, in `scambio-prima/` e in
     `messi-da-parte/`;
  2. `scambio-prima/<id>`: le **ultime 3** (ordine dall'ora d'inizio dell'operazione con quell'id nel giornale e nel
     suo storico; senza, dalla data di modifica della cartella) più, sempre, quella dell'**ultimo aggiornamento
     riuscito** del giornale (il torna-indietro la vuole, anche dietro i tentativi falliti puliti) e quelle degli id
     dell'ultimo scambio di `stato.json` (`id` e `riferimento`). Storico del giornale illeggibile: `scambio-prima` non
     si tocca quel giorno;
  3. `gestrip.db.prima-di-NNNN-<UTC>` (copie di `backupPrima`): le **ultime 3** per ora nel nome;
  4. `messi-da-parte/<AAAAMMGG-hhmmss>-<id>/` (con `media/` e `prima-provata/`, anche vuota) e i gruppi
     `gestrip.db.dopo-<id>-<UTC>` (con `-wal`, `-shm`, `-journal`; anche i vicini rimasti senza il database): si
     cancellano solo quando sono passati **tutti e due**: 90 giorni compiuti dall'ora nel **nome** (mai dalla data di
     modifica) e 14 giorni dal **primo avviso** (sotto): data di cancellazione = max(nome + 90 giorni, primo avviso +
     14 giorni). Così l'avviso resta visibile almeno 14 giorni anche dopo un PC spento per settimane o con una data nel
     nome già vecchia (orologio indietro): al primo giro si scrive l'avviso e si cancella 14 giorni dopo. Il primo
     avviso è la prima riga `aggiornamenti.messi_da_parte_in_scadenza` di quella voce che c'è nell'audit (ora del giro
     nel campo `notice_at`); se non si trova (per esempio tolta dalla conservazione dell'audit, o audit che non si
     scrive) la voce **non si cancella mai** in quel giro: l'avviso si riscrive e diventa il nuovo primo avviso. Nel
     gruppo dopo-… prima il database, poi i vicini. Con `stato.json` **assente** (come illeggibile) questa parte non
     gira (né avvisi né cancellazioni): non si saprebbe quali `dati_nuovi` tenere; `scambio-prima` e `prima-di` sì.
  **Mai** i `dati_nuovi` di `stato.json` con esito «fallito», «ritorno-in-corso», «rientro-in-corso» o
  «dati-in-movimento» (serve il tecnico o l'aiutante sta ancora lavorando): confronto sul nome finale, quindi né la
  cartella né il gruppo (anche se il nome è solo quello di un vicino del database). Con
  «ritornato» e «rientrato» vale la regola dei 90 giorni.
- **Come si cancella.** Solo nomi esatti (riconoscimento stretto: `scambio.LeggiNomeDopo`,
  `scambio.LeggiNomeMessiDaParte`, `db.LeggiNomePrimaDi`, `aggiorna.IdValido`; un nome simile ma non valido resta).
  Le cartelle si aprono con `O_DIRECTORY|O_NOFOLLOW` e tutto è relativo ai loro descrittori: `fstatat` senza seguire
  (una voce che non è una cartella vera o un file normale, per esempio un collegamento simbolico, non si tocca; una
  `scambio-prima` o `messi-da-parte` che è un collegamento non si apre: errore nel registro e niente toccato dentro),
  rinomina `renameat2 RENAME_NOREPLACE` in `.pulizia-<16 cifre>` nella stessa cartella, fsync della cartella, poi
  rimozione ricorsiva con `unlinkat` (un collegamento dentro si toglie lui, mai quello a cui punta). Uno stop a metà
  lascia solo una temporanea, che non sembra più valida a nessuno e si toglie al giro dopo. Un errore su una voce non
  ferma le altre. Una voce con un nome valido che non è una cartella vera o un file normale (per esempio un
  collegamento simbolico) non si tocca mai e dà **una** riga Warn nel registro con il solo nome relativo, una volta per
  nome finché `serve` resta acceso (in memoria: dopo un riavvio la riga torna una volta, che basta perché il tecnico
  la veda senza riempire il registro ogni giorno).
- **Formati dei nomi** (costanti comuni): `scambio.PrefissoDopo`, `scambio.FormatoTimbroDopo`,
  `scambio.FormatoTimbroMessiDaParte` (usata ora anche dal torna-indietro), `scambio.SuffissiVicini`,
  `db.PrefissoPrimaDi`, `db.FormatoTimbroPrimaDi` (usate da `backupPrima`). Il codice del ritorno della 212 non è
  cambiato: un test controlla che il nome che scrive (e la sua lista dei vicini) si legga con queste costanti.
- **Download senza indirizzo.** Con `aggiornamenti_indirizzo` vuoto, all'avvio di `serve` e a ogni giro del giorno,
  la cartella dei download (`<dati>/aggiornamenti`) si svuota tenendo il suo lucchetto
  (`aggiornamenti.BloccaCartella`; occupato: niente, si riprova; cartella assente: niente). Resta la cartella. Con
  l'indirizzo la pulizia la lascia al controllo della 213.
- **Avviso dei 90 giorni.** Banner **solo per il titolare**, sulle pagine interne di quello dei backup
  (`id="set-aside-expiring"`). Compare quando il primo avviso è scritto: al primo giro (o alla lettura all'avvio di
  `serve`) da **nome + 76 giorni compiuti** in poi, oppure più tardi se il PC era spento. Per ogni voce cartella o
  file, versione (dal giornale: il `Da` di un torna-indietro, l'`A` di un aggiornamento; omessa se non si trova),
  data della cancellazione e «chiama il tecnico prima del <data>». La data mostrata è quella vera della cancellazione,
  max(nome + 90 giorni, primo avviso + 14 giorni), scritta come giorno di Roma (gg/mm/aaaa); la cancellazione avviene
  al primo giro da quell'istante. Nessun pulsante «tieni ancora». Legge la lista in memoria (`InScadenza`), mai il
  disco; i dati protetti non compaiono (non hanno una data).
- **Audit** (attore `scheduler`, risorsa `update`): `aggiornamenti.pulizia` una riga per tipo cancellato
  (`scambio_prima`, `prima_di_migrazione`, `messi_da_parte`, `dopo_ritorno`, `temporanea`) con `count` e, per i dati
  messi da parte, i nomi (ora e id casuale: niente dati del negozio); `aggiornamenti.messi_da_parte_in_scadenza` una
  volta per voce (id = il nome, dati tipo, versione, `notice_at` e data di cancellazione), guardando l'audit prima di
  scriverla (riscritta solo se la prima non c'è più);
  `aggiornamenti.download_svuotati` con quante voci. Nessuna lista delle azioni da aggiornare (non c'è).
- **Foto e dati messi da parte**: le foto cancellate dal programma (scadenza o cestino) dopo un torna-indietro restano
  leggibili attraverso i collegamenti fissi in `messi-da-parte/…/media/` finché quella cartella non si cancella, al
  più 90 giorni (un test lo documenta).
- **Fuori**: pagina «Aggiornamenti» (216b); prova vera sul disco del negozio (217).
- **Test**: `internal/aggiorna/pota_linux_test.go` (tre tenute, Da tenuto, mai più nuove della corrente con il
  massimo invariato, A della riprova, stato illeggibile/assente e senza `current`, collegamenti e nomi strani, errore
  che non ferma e temporanea tolta al giro dopo); `internal/scambio/pota_linux_test.go` (giro dell'aiutante che pota
  prima di installare, errore nel registro); `internal/scambio/nomi_linux_test.go`; `internal/db/migra_test.go`
  (nome di `backupPrima`); `internal/pulizia/pulizia_linux_test.go` (ultime 3 di `scambio-prima` dal giornale e dalla
  data di modifica con quella da disfare tenuta, ultime 3 copie prima delle migrazioni, 89 giorni no e 90 sì dal nome,
  `dati_nuovi` protetti per ogni esito, collegamenti simbolici al posto di cartelle e file, giro saltato per lucchetto,
  giornale in corso, interrotto, fallito senza ritorno, richiesta e stato illeggibile, stop a metà e ripresa, foto
  cancellata leggibile, banner dal 76° giorno, audit, download con e senza indirizzo e con il lucchetto occupato,
  lavoro una volta al giorno nella fascia; dalla revisione: PC spento dal 75° al 96° giorno, data nel nome già
  vecchia, riga del primo avviso mancante, stato assente, riprove con il lucchetto occupato, una riga sola per un
  collegamento con nome valido, id e riferimento dello stato fuori dalle ultime 3 copie); `internal/web/aggiornamento_test.go` (banner solo titolare);
  `cmd/gestrip/pulizia_resti_linux_test.go` (`serve` che svuota i download senza indirizzo, operazioni del giornale).

## Comandi della console e giornale (slice console, D-227)

I comandi della console che scrivono nella cartella dei dati rispettano il giornale delle operazioni come restore,
import, aggiorna e torna-indietro: prima potevano girare durante un aggiornamento, un ritorno o
un torna-indietro e scrivere in un database poi messo da parte (lista della 212). Supera la D-220 F **solo per il
backup a mano**: il backup notturno ed «Esegui adesso» dentro `serve` non cambiano.

- **Guardia comune** `guardiaConsole` (`cmd/gestrip/guardia_console.go`), in quest'ordine: rifiuto di root (`errRoot`,
  aggancio `uidEffettivo`); rifiuto di un `-db` il cui ultimo elemento è un collegamento simbolico (`dbNonCollegamento`,
  slice 223, D-230, voce 51: `Lstat`; un collegamento nelle cartelle sopra passa, un `-db` che non c'è passa come
  prima; «-db FILE è un collegamento simbolico: indica il file vero del database. Non ho fatto niente»); lucchetto del giornale **esclusivo** nella cartella di `-db` (`prendiLucchettoOperazioni`,
  come restore e import; una cartella che non c'è: niente lucchetto, e il comando si ferma poi sul database che
  manca); `giornale.Leggi`; rifiuto se il giornale ferma (`Stato.Fermo()`, la nozione di `serve` e della pulizia: in
  corso, interrotta, fallita senza ritorno, illeggibile) o se c'è `scambio/richiesta.json` nella cartella dei dati (o
  non si riesce a guardare). Il lucchetto resta tenuto fino alla fine del comando. Con il lucchetto preso da noi un
  giornale senza esito si legge «in corso» (Leggi vede il lucchetto tenuto): la guardia lo dice «interrotta», perché
  un'altra operazione in corso avrebbe tenuto il lucchetto (rifiuto «occupato»).
- **Chi la usa:** guardia completa per `reset-link`, `primo-titolare`, `invito`, `esporta-dettati`, `backup`,
  `backup-remoto` (anche `-togli`), `prova-backup` (`-chiavetta` e `-remota`), `chiave-backup`, `chiave-sftp`; dalla slice 283
  (voce 75, D-285) anche `conferma-ripristino`, che cerca il database solo dopo la guardia. Non guarda «dati-in-movimento» nello stato: la
  D-271 resta. La procedura di `deploy/README.md` ci passa: risolve prima di confermare, e la cartella nuova ha `scambio/` appena creata, vuota.
  `verifica-backup` solo root e lucchetto: passa con il giornale fermo e con una richiesta rimasta (è lo strumento del
  tecnico per scegliere il backup da ripristinare; non apre il database). La guardia viene dopo i controlli che non
  toccano niente (segreti nell'ambiente, indirizzo del link, database esistente) e prima di aprire il database.
- **Restano liberi:** `versione`, `verifica-pacchetto`, `giornale stato`, `verifica-modello`, `modelli`.
- **`-db` collegamento (slice 223):** `dbNonCollegamento` anche in `giornale stato` e `giornale risolvi` (in `stato` prima di tutto: con un collegamento si leggerebbe o
  sbloccherebbe il giornale della cartella sbagliata; in `risolvi` dopo il rifiuto di root, come nella guardia comune:
  da root con un `-db` collegamento esce il rifiuto di root). `serve` non cambia: `db.Apri` (`privato`, OPS-12) rifiuta già
  un database che è un collegamento («è un link, deve essere il file stesso»), e così il controllo del volume cifrato.
  `restore` e `import` non prendono `-db` (cartella dei dati fissa).
- **Ordine dei lucchetti:** prima il giornale, poi quello dei backup (come aggiorna), mai il contrario; il giornale si
  lascia per ultimo. Con tutti e due tenuti da altri il rifiuto è quello del giornale.
- **Uscite:** 1 per tutti i rifiuti; 2 resta per l'uso sbagliato. Testi: root «questo comando non si lancia come root
  (né con sudo): lancialo come utente del servizio di GestRip, il proprietario della cartella dei dati (sudo -u NOME
  gestrip …), così database, secrets, giornale delle operazioni e lucchetti restano suoi», dove NOME è il
  **proprietario vero della cartella dei dati** (`Lstat` → uid → `user.LookupId`; agganci `proprietarioDi` e
  `cercaUtente`) se non è root; se è root, se la cartella non si legge o l'utente non si trova, il segnaposto
  `<utente del servizio>`; **dalla slice 225a** (decisione C della T5.4) al suo posto c'è il nome dell'utente del
  servizio dell'installazione, `gestrip` (`utenteDelServizio` in `cmd/gestrip/aggiorna.go`). Gli altri comandi che
  rifiutano root (restore, import, aggiorna…) danno sempre quel nome (`errRoot`). Root si rifiuta **prima** di creare il file del lucchetto;
  occupato «un'altra operazione sul programma (aggiornamento,
  ritorno, torna-indietro, ripristino, import, risoluzione del giornale, pulizia dei resti o un comando della console
  come backup o invito) è in corso adesso: riprova quando ha finito (lucchetto delle operazioni in …): non ho fatto
  niente»; giornale fermo «GestRip è fermo per il giornale delle operazioni (<stato>): prima va risolto (gestrip
  giornale stato). Non ho fatto niente.»; richiesta «c'è una richiesta di scambio (o non si riesce a guardare se c'è):
  un'operazione la sta aspettando o è rimasta; controlla con gestrip giornale stato. Non ho fatto niente». In questi
  due il comando è quello esatto (`comandoStato`, come il messaggio di `serve`): con un `-db` non predefinito
  «gestrip giornale stato -db FILE». `esporta-dettati` li dice dopo «Esportazione non fatta:» e senza percorsi (né la
  cartella del lucchetto né il `-db`: su stderr non va nessun percorso).
- **Con `serve` acceso** non cambia niente: `serve` non tiene il lucchetto del giornale; il database è SQLite in WAL
  con `busy_timeout`. La pulizia dei resti della 216a, se trova il lucchetto tenuto da un comando della console,
  riprova già (al più 6 volte a 10 minuti). Un aggiornamento o un torna-indietro lanciato durante un backup a mano si
  rifiuta con «occupato».
- **Fuori:** backup notturno nella finestra d'installazione; azioni dalle pagine web; `serve` lanciato da root;
  `modelli` e `verifica-modello -candidato`; controllo della copia isolata (resta quello della 130); prova vera (217).
- **In lista (T5.4):** l'installer e il tecnico non lanciano mai questi comandi da root, compreso `primo-titolare`
  all'installazione: `sudo -u gestrip gestrip …` (nome deciso nella 225a).
- **Test:** `cmd/gestrip/console_linux_test.go` (per ognuno dei nove comandi: root, lucchetto occupato, giornale in
  corso, interrotto, fallito senza ritorno, illeggibile, richiesta presente → errore, uscita vuota, cartella dei dati e
  destinazioni identiche byte per byte, lucchetto di nuovo libero, con root nessun file del lucchetto creato (cade se
  il lucchetto si prende prima del controllo di root), comando del giornale con il `-db` vero; nessun giornale, riuscita, fallita con ritorno
  pulito, risolta a mano → passa; verifica-backup con il giornale fermo e la richiesta passa, da root e con il
  lucchetto tenuto no; ordine dei lucchetti; aggiorna e pulizia «occupato» durante un backup a mano bloccato sulla
  verifica; backup e invito con un altro collegamento aperto sul database; proprietario nel messaggio di root
  (normale, root, cartella illeggibile, utente sconosciuto); lucchetto tenuto durante il lavoro di invito
  (aggancio `inInvito`); rifiuti di esporta-dettati senza percorsi); `cmd/gestrip/db_collegamento_linux_test.go` (slice
  223: ogni comando con `-db` collegamento si rifiuta senza toccare né la cartella del collegamento né quella vera;
  collegamento nelle cartelle sopra → passa; `-db` che non c'è → passa, cartella → passa, collegamento pendente → rifiuto; da root con un `-db` collegamento esce il rifiuto di root).

## Torna alla versione di prima: la pagina del titolare (slice 215a, D-228)

Prima metà della procedura guidata della D-13: la pagina **guarda soltanto**. Il ritorno lo fa il tecnico con
`gestrip torna-indietro -conferma TORNA-INDIETRO`; dalla **215b** (D-231) la pagina ha anche il pulsante con la parola
scritta, che prenota il ritorno per la notte (lo fa `gestrip notte`, fuori da `serve`, con il meccanismo di «Aggiorna
stanotte»): sezione «Torna indietro stanotte (slice 215b, D-231)». L'anteprima ha ora anche il `Riferimento` (l'id
dell'aggiornamento da disfare), che la pagina non mostra.

- **Rotta:** `GET /settings/aggiornamenti/torna-indietro`, solo titolare (`rottaConGuscio` + `soloTitolare`); la
  pagina «Aggiornamenti» della 216b la collega (solo quando c'è un aggiornamento da disfare) e dalla 216b apre la
  scheda «Aggiornamenti» del menu (prima «Backup», D-228).
- **Cosa mostra** (`cmd/gestrip/torna_indietro_pagina.go`, `anteprimaDiServe`, con gli stessi controlli della console
  senza `-conferma`: `aggiornamentoDaDisfare`, versione corrente uguale al programma): versione di adesso e di prima;
  «aggiornamento iniziato il …» (`Registrazione.Iniziata` del giornale, un po' prima della copia vera); «cosa si
  perde»; dove finiranno le cose messe da parte (`<dati>/messi-da-parte/`: ora e codice della cartella non si
  conoscono prima, perché sono quelli della richiesta del torna-indietro); gli avvisi della D-171 con data **e ora**
  come la console; se adesso si può fare (finestra con il margine) e il comando per il tecnico con il motivo.
  Quando non c'è niente da disfare, o nella copia isolata, un messaggio e mai un 500.
- **Cosa si perde** (`internal/tornaindietro`, `ContaPerdite`): righe di adesso e della copia
  `scambio-prima/<id>/gestrip.db` per buste, vendite, foto (buste + vendite), righe del registro di emergenza, clienti
  e consegne agli artigiani (`backup.ContaRighe`, lo stesso conto dei backup), più gli eventi di `eventi_audit` con id
  maggiore del `max(id)` della copia (così si vedono anche i cambi di stato). La copia si apre con
  `mode=ro&immutable=1`: con il solo `mode=ro` una copia con l'intestazione WAL senza `-wal` accanto fa nascere `-wal` e
  `-shm` (misurato; voce 49). Il database di adesso si legge dal collegamento in sola lettura di `serve`.
- **Copia cambiata durante la lettura** (slice 223, D-230, voce 52, ripiego semplice): `ContaPerdite` fa `Lstat` della
  copia prima di aprirla (se non è un file normale, per esempio un collegamento, `ErrCopiaCambiata` senza aprirla) e
  dopo i conteggi, anche quando non sono riusciti (salvo il contesto scaduto); se dispositivo e inode (`os.SameFile`),
  dimensione o ora di modifica sono diversi, niente numeri (`ErrCopiaCambiata` → `ConteggiCopiaCambiata`) e la pagina dice «I conteggi non si mostrano:
  la copia di prima è cambiata durante la lettura…» (`id="rollback-counts-changed"`). L'apertura resta
  `mode=ro&immutable=1`; niente `/proc/self/fd`. Agganci dei test `fraILstat` e, in cmd, `contaPerdite`. **Limite
  rimasto:** il confronto non vede una scrittura sul posto che lascia uguali dimensione e ora di modifica (per esempio
  `touch -r` dopo la scrittura, o una scrittura nello stesso secondo su un file system con l'ora al secondo). Una copia
  con l'intestazione in WAL non arriva ai conteggi: la ferma prima `controllaCopiaDiPrima` (sezione 214).
- **Tempo massimo** `TempoMassimoConteggi` = 5 s: i conteggi si fanno solo quando la pagina si apre, con un contesto che
  arriva a ogni query; se scade la pagina dice «conteggi scaduti» e mostra il resto.
- **Sola lettura:** niente scritto sul disco o nel database, nessuna `richiesta.json`, nessuna riga d'audit (D-228 T6).
  Leggere il giornale prende un attimo il suo flock: se proprio in quel momento parte `gestrip aggiorna`, il comando
  dice «un'altra operazione» e non tocca niente.
- **Margine prima dell'apertura** (`internal/aggiorna/finestra.go`, `FinestraDiScambio`, `MargineApertura` = 125
  minuti = 110 di attesa dell'esito + 15 del rientro): uno scambio parte solo a negozio chiuso **e** se il negozio non
  apre prima di adesso+margine, in tempo vero (la notte del cambio d'ora conta l'ora che c'è davvero). Con l'orario
  standard, nei giorni aperti dalle 21:00 alle 04:25 (04:25:00 sì, 04:25:01 no). Vale in `gestrip aggiorna` e
  `gestrip torna-indietro`, all'avvio e dopo il backup; il rifiuto dice da quando si potrà rifare. «Aggiorna stanotte»
  (213b) dovrà partire in questa finestra (02:00 sì, 04:30 no).

## Pagina Aggiornamenti (slice 216b, D-226)

Il titolare vede in una pagina sola lo stato degli aggiornamenti. **Guarda soltanto**: nessun pulsante, niente
scritto sul disco o nel database, nessuna richiesta all'aiutante, nessuna riga d'audit per la visita. Dalla 213b
(D-229) c'è una sola azione, «Aggiorna stanotte» con il suo annullamento, e la pagina legge anche la prenotazione:
sezione «Aggiorna stanotte (slice 213b, D-229)».

- **Rotta:** `GET /settings/aggiornamenti`, solo titolare (`rottaConGuscio` + `soloTitolare`); scheda nuova del menu
  «Aggiornamenti», solo Go, subito dopo «Backup» (`schedeSoloGo`). La sottopagina della 215a
  (`/settings/aggiornamenti/torna-indietro`) apre ora questa scheda; rotta e contenuto invariati. I banner «c'è un
  aggiornamento» (213) e dei dati messi da parte (216a) hanno in fondo il link «Apri Impostazioni → Aggiornamenti»;
  il testo non cambia.
- **Codice:** `internal/web/aggiornamenti_pagina.go` e `pagine/aggiornamenti.html` (la vista, `web.StatoAggiornamenti`),
  `cmd/gestrip/aggiornamenti_pagina.go` (`paginaAggiornamentiDiServe`, lo stato). C'è anche nella copia isolata (con
  il controllo spento «copia isolata», senza pulizia e senza link al torna-indietro); lì le versioni e il file di
  stato dell'aiutante, che sono della macchina e non della copia, non si leggono: quelle parti dicono «non si guarda da
  una copia isolata»; giornale e spazio sono quelli della copia. Senza la dipendenza la pagina dice che qui non si
  guarda. La riga del registro «controllo spento» di `serve` resta quella di prima della slice.
- **Cosa mostra:**
  1. versione di adesso (il programma che gira) e canale della macchina;
  2. il server degli aggiornamenti solo come «impostato» o «non impostato» (mai l'indirizzo, S-e);
  3. controllo giornaliero acceso, o spento con il motivo in parole (`spentoPerLaPagina`: senza indirizzo, programma
     di sviluppo, senza chiavi, copia isolata, lavori automatici spenti), come lo decide la 213;
  4. ultimo controllo: ora ed esito in tre categorie (`aggiornamenti.UltimoControllo`, `Controllore.Ultimo`: fatto,
     rifiutato, non riuscito), mai il motivo, che può contenere l'indirizzo. Sta in memoria: il lavoro lo scrive dopo
     ogni controllo senza cambiare il resto; dopo un riavvio di `serve` «non ancora fatto da quando GestRip è partito»;
  5. versione nuova pronta (`Controllore.Pronto`), come il banner;
  6. ultima operazione del giornale (`giornale.Leggi`, che non crea niente: operazione, versioni, ora di fine o
     d'inizio, stato in parole; un giornale risolto a mano, dalla slice 223, dice «Risolta a mano dal tecnico il
     <data e ora>» da `Risolta.Quando`, più «(era: <operazione> da X a Y)» se il giornale di prima conservato nello
     storico si legge con `giornale.LeggiStorico`, ha un nome e non è a sua volta una risoluzione; mai la nota del
     tecnico, mai «operazione senza nome») e ultimo scambio di `stato.json` (`aggiorna.LeggiStato`: aggiornamento o
     torna-indietro dal `riferimento`, versioni, ora, esito in parole);
  7. versioni tenute in `releases/` in una riga, con «(quella in uso)» accanto a `current`
     (`aggiorna.VersioniInstallate`: lo stesso riconoscimento della potatura, solo cartelle vere con il nome di una
     versione);
  8. spazio: copie di `scambio-prima/<id>` e `gestrip.db.prima-di-…` (numero e MB), e ogni gruppo messo da parte
     (`messi-da-parte/<…>`, gruppi `gestrip.db.dopo-…` con i vicini) con MB e data: la stessa del banner
     (`messaDaParteDi`, la conversione del banner, su `pulizia.Voce.Cancellazione`); un gruppo non ancora avvisato
     dice «non prima del» nome + 90 giorni (`Voce.NonPrimaDel`, da cui ora parte anche `Cancellazione`); con la pulizia
     accesa, un gruppo che non conosce ancora (primo giro non fatto, stato assente, dati protetti) dice «data non ancora
     calcolata: la pulizia passa ogni giorno fra le 07:00 e le 19:59» (`pulizia.FasciaInParole`); con la pulizia spenta
     «nessuna data di cancellazione: per ora non si cancella da solo». La frase sulle regole (ultime 3 copie, 90 giorni,
     avviso 14 giorni prima) viene dalle costanti di `internal/pulizia` e c'è solo con la pulizia accesa. Le voci vengono da `Pulitore.Voci` (in memoria, tutte, anche quelle non avvisate); i
     byte dal disco. Solo i nomi esatti della pulizia; i collegamenti simbolici non si seguono (`Lstat`, `WalkDir`,
     una cartella `messi-da-parte` o `scambio-prima` che è un collegamento non si apre e non conta, con una riga nel
     registro; un collegamento dentro non conta; un `prima-di` o un `dopo-…` che non è un file normale non conta). Un
     file o una cartella che spariscono durante il conto (pulizia, torna-indietro) non contano e non sono un errore. I
     file con più collegamenti fissi (per esempio le foto messe da parte dal torna-indietro, legate all'archivio in
     uso) non entrano nei byte: si contano a parte come «N file in comune con altri file (non occupano spazio in
     più)», per i gruppi e per le copie;
  9. il link «Torna alla versione di prima» solo quando c'è un aggiornamento da disfare, con il controllo della sua
     pagina senza conteggi (versione corrente uguale al programma e `aggiornamentoDaDisfare`: giornale, stato,
     versione di prima, copia).
- **Tempo massimo:** `tornaindietro.TempoMassimoConteggi` (5 s) per tutte le letture dal disco insieme. Ogni parte
  (giornale, stato, versioni, spazio, link) gira in sottofondo (`entro`) e la pagina non la aspetta oltre la scadenza;
  il conto dello spazio si ferma anche da sé al contesto; il canale di ogni parte ha posto, così una parte finita dopo
  la scadenza non resta bloccata. Una parte scaduta dice «ci ha messo troppo… riprova più tardi» e il resto si vede;
  se scade il controllo del torna-indietro la pagina dice «non controllato» invece di togliere il link in silenzio. Un
  panico in una parte è una riga Error nel registro (con lo stack) e quella parte dice «non si è potuta leggere per
  un errore del programma»: `serve` non si ferma.
- **Parti che mancano:** giornale illeggibile, stato illeggibile, `releases` che non si legge, una cartella che non si
  apre: un messaggio fisso per quella parte, senza percorsi (l'errore intero solo nel registro), mai un 500. Giornale o stato assenti: «nessuna operazione / nessuno
  scambio registrato»; cartelle assenti contano zero.
- **Aggancio per i test (mutante C11 della 216a):** `opzioniServe.fileStato` sostituisce `scambio.FileStato` per la
  pulizia dei resti e per le due pagine del titolare; vuoto il percorso fisso. Un test fa partire `serve` con un dato
  messo da parte di 80 giorni e controlla che banner e pagina abbiano la stessa voce e la stessa data.
- **Fuori:** pulsanti («Aggiorna stanotte» 213b: fatto; torna-indietro prenotato 215b: fatto, con il suo riquadro
  `updates-rollback-night` in questa pagina); prova vera (217).
- **Test:** `internal/web/aggiornamenti_pagina_test.go` (pagina piena, vuota, parti mancanti, senza dipendenza, solo
  titolare, nessuna POST, contesto della richiesta, link dei banner, scheda della 215a); `internal/web/guscio_test.go`
  e `ruoli_test.go` (scheda e rotta); `cmd/gestrip/aggiornamenti_pagina_linux_test.go` (stato con aggiornamento da
  disfare senza scritture né audit, senza aggiornamenti, illeggibili, tempo scaduto, conto che si ferma, motivi,
  C11 con `serve`, percorsi fissi in `serve`); `cmd/gestrip/ripristino_linux_test.go` (copia isolata);
  `internal/aggiornamenti/lavoro_test.go` (ultimo controllo); `internal/pulizia` (`Voci`, `NonPrimaDel`);
  `internal/aggiorna/pota_linux_test.go` (`VersioniInstallate`).

## Aggiorna stanotte (slice 213b, D-229)

Il titolare installa la versione scaricata dalla 213 senza tecnico: la prenota dalla pagina «Aggiornamenti» e alle
23:00 `gestrip notte` fa lo stesso giro di `gestrip aggiorna`. Supera la D-223 sulla `.path` (niente unità che guarda
un file scritto da `serve`: un timer). Codice in `internal/prenotazione` (il file), `cmd/gestrip/notte.go` (il
comando), `cmd/gestrip/notte_pagina.go` (prenotare e annullare in `serve`, la parte della pagina),
`internal/web/notte.go` e `pagine/aggiornamenti.html` (pulsanti e testi), `deploy/gestrip-notte.*` (unità).
Scritture che cadono a metà e ora della conferma: D-261 (slice 265).

- **Pulsante** «Aggiorna stanotte» nella pagina Aggiornamenti (sezione `id="updates-night"`), solo titolare, POST con
  CSRF (`POST /settings/aggiornamenti/stanotte`, campo `versione`): c'è solo con una versione scaricata e controllata
  (`Controllore.Pronto`, quella del banner) e se `serve` offre la prenotazione (controllo degli aggiornamenti acceso:
  mai nella copia isolata né con `-senza-lavori-automatici`). Con una prenotazione valida: «Prenotato per stasera
  alle 23:00: aggiornamento alla versione X (prenotato da … il …)», «**Lascia il PC acceso stanotte**: …» e il
  pulsante «Annulla la prenotazione» (`POST /settings/aggiornamenti/stanotte/annulla`); dalle 23:00 di Roma in poi
  (minuto esatto compreso) la pagina dice «domani sera» (quella sera non la prende: D-260). Non «stanotte»:
  fra mezzanotte e l'alba non si capirebbe quale notte. Se la versione pronta è un'altra (più nuova)
  il pulsante resta e la nuova prenotazione sostituisce quella vecchia. Dalla 215b con il ritorno prenotato (valido)
  il pulsante non c'è e `Prenota` rifiuta (`ErrAltraOperazione`): una prenotazione alla volta, senza sostituzioni
  silenziose dell'altra operazione; `Annulla` toglie solo l'aggiornamento. Il banner della 213 rimanda alla pagina invece
  di dire di chiamare il tecnico. Il risultato la mattina è nella riga «Ultima operazione del giornale».
- **Audit:** `updates.booked` (prenotazione) e `updates.booking_cancelled` (annullamento), risorsa `update`, id la
  versione, attore l'email del titolare, dati `version` e `sha256` (o `lapsed` per l'annullamento). Nessuna lista o
  CHECK delle azioni da aggiornare (la tabella `eventi_audit` accetta ogni azione). Riga d'audit e file nella stessa
  transazione: prima la riga, poi il file, poi il commit; se il cambio o il commit non riesce si rimettono i byte di prima del file (D-261).
  Non è un'operazione sola per il disco: un arresto fra il file e il commit lascia il file cambiato senza la riga. Dalla
  282 (`synchronous=FULL`) un blackout dopo il commit non perde più la riga.
- **Il file** `prenotazione.json` nella cartella dei dati (in negozio `/var/lib/gestrip/prenotazione.json`), non nel
  database: lo legge e lo toglie anche `gestrip notte` prima di aprire il database, e non viaggia con i backup (un
  ripristino altrove non si porta dietro una prenotazione di un'altra macchina). Dell'utente del servizio, 0600,
  scritto con temporaneo nella stessa cartella, fsync, rinomina e fsync della cartella. Formato 1:

  ```
  {"formato":1,"operazione":"aggiorna","versione":"1.6.0","sha256":"<64 cifre>","utente":"<email>",
   "prenotata":"<RFC 3339 UTC>","ultimo_tentativo":{"quando":"…","motivo":"…"},"decaduta":{"quando":"…","motivo":"…"}}
  ```

  `ultimo_tentativo` e `decaduta` sono facoltativi. Una sola prenotazione alla volta. `operazione` è `aggiorna` o, dalla
  215b, `torna-indietro` con i suoi campi (sezione «Torna indietro stanotte (slice 215b, D-231)»): la lettura vuole i
  campi giusti per ciascuna operazione.
  `sha256` è l'impronta del **manifest firmato** del pacchetto in `<dati>/aggiornamenti/<versione>/manifest.json`
  (`prenotazione.ImprontaManifest`): il tar con la SHA-256 dell'indice non c'è più dopo l'estrazione, e il manifest
  firmato elenca ogni file con la sua impronta, che la verifica completa di aggiorna ricontrolla; stessa impronta più
  verifica = stesso pacchetto. **Lettura rigorosa** come `stato.json`: un solo oggetto, nessun campo sconosciuto o
  ripetuto, campi obbligatori non null, formato e operazione noti, versione, impronta, utente e motivi validi, file
  normale (non un collegamento), dell'utente del processo, non scrivibile da gruppo e altri, al più 16 KiB. Un file
  che non va è **illeggibile**: `gestrip notte` non esegue niente e non lo tocca (uscita 1), la pagina dice «la
  prenotazione … non si legge: finché resta così non parte niente. Chiedi al tecnico» senza pulsanti, e `serve` non la
  sovrascrive né la toglie (la guarda il tecnico).
- **Lucchetto:** prenotare e annullare prendono senza aspettare il lucchetto della cartella dei download (213); occupato
  → «un'operazione sugli aggiornamenti è in corso (di notte è l'aggiornamento prenotato stesso…): riprova più tardi». `gestrip notte` lo tiene per tutto il giro, attesa dell'esito compresa: mentre
  l'aggiornamento parte il titolare non può cambiare né annullare la prenotazione, e il controllo della 213 non pulisce
  la cartella. `esegui` con `downloadBloccato` non lo riprende.
- **`gestrip notte`**, senza argomenti (uno qualsiasi: uscita 2), percorsi fissi come `aggiorna`, root rifiutato:
  1. prenotazione assente: «Nessuna operazione prenotata per stanotte» (dalla 215b; prima «Nessun aggiornamento prenotato»), uscita 0, **niente scritto** (nemmeno
     cartelle); decaduta: uscita 0 senza scrivere; illeggibile: uscita 1 senza toccarla;
     fatta dopo le ultime 23:00: «parte dal <data> 23:00», uscita 0 senza scrivere (264, D-260);
     cambiata fra le due letture del file, o prima del lucchetto: uscita 1 senza toccarla (264);
  2. lucchetto dei download (occupato: rifiuto passeggero, senza scrivere niente dalla 264) e **rilettura** della prenotazione sotto il lucchetto;
  3. il pacchetto `<download>/<versione>` c'è (cartella vera) e l'impronta del manifest è quella prenotata;
  4. il giro di `gestrip aggiorna` nello stesso processo (`ambienteAggiorna.esegui` su una copia dell'ambiente: stessa
     finestra D-215 con `MargineApertura`, stessa verifica e ammissione, backup verificato sulla chiavetta, giornale,
     richiesta all'aiutante, attesa dell'esito). Tre agganci nuovi in `ambienteAggiorna`, zero per aggiorna:
     `downloadBloccato`, `dopoInizia` (chiamata subito dopo `giornale.IniziaConId`, prima del backup) e
     `tettoPrimaDellaRichiesta`.
- **Destino della prenotazione:**
  - **rifiuto passeggero prima dell'inizio del giornale** (lucchetto dei backup o del giornale occupato,
    negozio aperto o che apre fra poco, chiavetta non configurata o non utilizzabile, `backup_chiavetta` diversa dalla
    chiavetta che l'unità rende scrivibile (`chiavettaDellUnità`, `/media/gestrip-backup`: «la chiavetta dei backup è
    configurata in <x>, ma l'aggiornamento notturno può scrivere solo in /media/gestrip-backup: chiama il tecnico»),
    richiesta già presente, manifest che non si legge per un errore del disco o dei permessi (EIO, EACCES…), contesto
    chiuso (SIGTERM, tetto: il motivo è in italiano, `inParole`, mai «context canceled»), ogni errore che non è un
    rifiuto del pacchetto): la prenotazione **resta** con `ultimo_tentativo` (ora e
    motivo, il messaggio di aggiorna senza caratteri di controllo, al più 2000 byte); uscita 1; si ritenta la notte
    dopo. La pagina: «Non partito stanotte: <motivo> (tentativo del …). La prenotazione resta: si riprova la notte
    dopo alle 23:00.»;
  - **decadenza**: cartella dei download o pacchetto della versione spariti (installato, ritirato, sostituito da una
    più nuova), cartella che non è vera (anche un collegamento al posto della cartella dei download), manifest che è
    un collegamento o non è un file normale, impronta diversa, pacchetto rifiutato dalla verifica, non ammissibile
    o senza il programma dell'estrazione (`*pacchetto.Rifiuto`, anche «il programma è già questa versione»: non cambierebbe la notte dopo), e il **giornale
    fermo** (ogni stato che ferma l'avvio, controllato sotto il lucchetto e anche come `*giornale.ErrFermo` di
    `IniziaConId`): motivo «il giornale delle operazioni è fermo: serve il tecnico; dopo, prenota di nuovo». Così una
    prenotazione rimasta attiva dopo un blackout fra l'inizio del giornale e il suo togli non riparte da sola dopo la
    sistemazione del tecnico. Uscita 1, niente toccato. **Dove sta il motivo:** nello stesso file, campo `decaduta` (ora e motivo); una prenotazione decaduta
    non si esegue mai. Scelta della 213b, più semplice e robusta di un secondo file `prenotazione-esito.json` o
    dell'audit: una sola scrittura atomica (nessun momento con la prenotazione tolta e il motivo non ancora scritto, né
    due file da tenere d'accordo), `gestrip notte` non deve aprire il database per dirlo, e la pagina legge un file solo.
    La pagina: «Decaduta: <motivo> (il …). Non si aggiorna: per aggiornare va prenotato di nuovo.», con il pulsante se
    c'è una versione pronta; una prenotazione nuova sostituisce la decaduta. La pagina **non** offre l'annullamento di
    una decaduta (decisione del coordinatore): l'avviso resta finché il titolare non prenota di nuovo. `Annulla` di
    `serve`, chiamato a mano, la toglierebbe lo stesso;
  - **appena il giornale è iniziato** la prenotazione **si toglie sempre**, prima del backup, anche se poi
    l'aggiornamento fallisce: l'esito sta nel giornale e in `stato.json` come per `aggiorna`. Se non si riesce a
    toglierla, il giornale si chiude subito «fallita con ritorno pulito» senza backup né richiesta (meglio rifarla la
    notte dopo che rischiare un secondo aggiornamento non voluto). Una sola eccezione (D-287): torna, con il motivo, se
    l'aiutante non ha toccato niente perché un altro `gestrip serve` teneva il database;
  - **Senza il lucchetto dei download** (slice 264, D-259) `gestrip notte` non scrive mai una prenotazione attiva: se è
    occupato o non si prende, il motivo sta solo nel giornale di systemd, la prenotazione resta com'è e la pagina non
    mostra quel tentativo. Un file sparito in una qualunque lettura è «nessuna prenotazione» e non si riscrive mai.
    Senza lucchetto si scrive solo «decaduta», dove la cartella non c'è o non è vera: non fa partire niente; al peggio
    copre una prenotazione rifatta in quell'istante, che va fatta di nuovo.
- **Tetto prima della richiesta** (`tettoPrimaDellaRichiestaNotte`, 3 ore): dall'avvio di `esegui` alla richiesta di
  scambio. Passato il tetto il backup si ferma (contesto con causa), il giornale si chiude «fallita con ritorno pulito»
  e la richiesta non si scrive, con il testo del tetto nel giornale («passato il tempo massimo prima della richiesta
  di scambio…», mai «context deadline exceeded»); l'attesa dell'esito usa il contesto di prima, senza tetto (un test:
  esito arrivato dopo il tetto → riuscita). Il tetto lo mette sempre `notte` (`tettoNotte`, un test guarda la scadenza
  vera di 3 ore nel backup). Serve a
  `TimeoutStartSec=300min` (tetto + `tempoAttesaEsito` 110 min + 10 di margine): il SIGTERM di systemd non arriva mai
  durante l'attesa, dove lascerebbe GestRip fermo sul giornale. `gestrip aggiorna` non ha tetto.
- **Codici d'uscita** quelli di `aggiorna`: 0 riuscito, senza prenotazione o decaduta; 1 rifiuto, decadenza,
  illeggibile o fallimento con GestRip sulla versione di prima; 2 argomenti; 3 come aggiorna (esito mancante o attesa
  interrotta).
- **Unità** (`deploy/`, motivi riga per riga in `deploy/README.md`): `gestrip-notte.timer` (`OnCalendar=*-*-*
  23:00:00`, `Persistent=false`: un PC spento salta la notte, nessun recupero all'accensione; niente
  `RandomizedDelaySec`) e `gestrip-notte.service` (oneshot, `User=gestrip` **segnaposto** per la T5.4, `ExecStart`
  senza argomenti né ambiente, `TimeoutStartSec=300min`, `ProtectSystem=strict` con
  `ReadWritePaths=/var/lib/gestrip -/media/gestrip-backup`: la chiavetta deve esserci perché `ProtectSystem=strict`
  rimonta in sola lettura ogni montaggio, e il percorso deve essere quello di `backup_chiavetta`; `PrivateDevices=yes`
  non toglie la chiavetta già montata, i controlli leggono `stat` e `/proc/self/mountinfo` senza aprire il
  dispositivo). L'ora `23:00` è `prenotazione.Ora`, la stessa nella pagina e nel timer (un test). Installazione e
  abilitazione del timer, nome utente e punto di montaggio veri: T5.4.
- **Fuori:** torna-indietro prenotato (fatto nella 215b), installazione delle unità e utente vero (T5.4), prova sotto systemd
  vero (217), Telegram/email per l'esito, più tentativi per notte, aggiornamento immediato di domenica. Il banner
  della 213 dice «premi Aggiorna stanotte» anche con la versione già prenotata: per dirlo dovrebbe leggere il file a
  ogni pagina, e il banner per scelta non legge il disco.
- **In lista (per la 217 e la T5.4):**
  - **sospensione**: `Persistent=false` vale per il PC spento; con il PC **sospeso** alle 23:00 un timer di calendario
    scaduto parte al risveglio, e nei giorni di chiusura la finestra della D-215 è aperta tutto il giorno, quindi
    l'aggiornamento partirebbe di giorno (con il negozio chiuso, ma non quando il titolare se lo aspetta). Da provare
    nella 217; la T5.4 deve impedire la sospensione notturna (o si aggiunge un controllo d'orario in `notte`);
  - `Prenota` non ricontrolla `pronto()` dopo aver preso il lucchetto: se intanto il controllo della 213 cambia la
    versione pronta, la prenotazione può riferirsi a una versione appena tolta. Innocuo: la notte `gestrip notte` non
    trova il pacchetto o l'impronta e la prenotazione decade con il motivo.
- **Test:** `internal/prenotazione` (scrittura e lettura, scrittura atomica con la rinomina rotta, lettura rigorosa,
  file storti (anche scrivibile dal gruppo, a DimensioneMassima+1 byte), impronta del manifest, motivi); `cmd/gestrip/notte_linux_test.go` (senza prenotazione niente scritto,
  giro riuscito con il lucchetto tenuto e la prenotazione tolta prima del backup, 7 rifiuti passeggeri, 9 decadenze
  (anche collegamento al posto della cartella dei download o del manifest e giornale fermo) e la notte dopo, giornale
  fermato durante il giro (`*giornale.ErrFermo` da esegui), chiavetta con spazi intorno, prenotazione tolta anche
  con il backup fallito e con l'esito mancante, togli non riuscito, tetto prima della richiesta con il suo testo, tetto
  vero di 3 ore, attesa dell'esito fuori dal tetto, manifest non leggibile (EIO) passeggero, contesto chiuso in
  italiano, chiavetta diversa da quella dell'unità, annullata prima del lucchetto, prenotazione nuova non coperta,
  illeggibile, root, argomenti); `cmd/gestrip/notte_pagina_linux_test.go` (prenota e annulla con file, audit e
  impronta nei dati, rifiuti senza scritture (anche una versione non pronta con la sua cartella nei download), file rimesso com'era se il commit non riesce, prenotazione non apribile
  per i permessi non sovrascritta, dalla prenotazione alla notte, la pagina che la legge);
  `cmd/gestrip/notte_deploy_test.go` (righe delle unità, tempi legati alle costanti, `systemd-analyze calendar` se
  c'è); `internal/web/notte_test.go` (pulsante, CSRF, solo titolare, messaggi, prenotata, non partita, decaduta,
  illeggibile, «stasera»/«domani sera» con le 23:00 esatte, pulsante che resta con una versione più nuova, banner);
  `internal/web/ruoli_test.go` (le due rotte).

## Torna indietro stanotte (slice 215b, D-231)

Il titolare torna alla versione di prima senza tecnico: prenota il ritorno dalla pagina «Torna alla versione di prima»
(215a) e alle 23:00 `gestrip notte` fa nello stesso processo il giro di `gestrip torna-indietro -conferma`. Stesso
file, stesso lucchetto, stesse unità e stesso destino della prenotazione di «Aggiorna stanotte» (sezione 213b). Codice
in `internal/prenotazione` (l'operazione nuova), `cmd/gestrip/notte_ritorno.go` (la notte, il marcatore, la regola
dell'orario), `cmd/gestrip/notte_pagina.go` (`ritornoDiServe`: prenotare, annullare, stato), `internal/web/ritorno_notte.go`
e `pagine/torna_indietro.html`, `pagine/aggiornamenti.html` (pulsante, riquadri, testi).

- **Scelte provvisorie, ciascuna in un punto solo** (domande S-d e S-a di Stefano ancora aperte): la **parola** è
  `tornaindietro.Parola` (`TORNA-INDIETRO`, in `internal/tornaindietro/anteprima.go`), usata da `gestrip torna-indietro
  -conferma`, dal campo della pagina, dai testi e dal confronto al POST; la **regola «solo di notte»** è
  `finestraDelRitornoPrenotato` in `cmd/gestrip/notte_ritorno.go`: si prenota a qualsiasi ora, il ritorno parte solo
  con `gestrip notte` alle `prenotazione.Ora` e solo dentro la finestra della D-215 con `MargineApertura` (all'avvio e
  dopo il backup, tramite l'aggancio `finestra` di `ambienteAggiorna`). Cambiare l'una o l'altra è una correzione
  piccola.
- **Pulsante** «Torna indietro stanotte» (sezione `id="rollback-night"`), solo titolare, POST con CSRF
  (`POST /settings/aggiornamenti/torna-indietro/stanotte`, campi `parola`, `riferimento` e `di_prima`). C'è solo se
  `serve` offre il ritorno (`prenotazioniDiServe`: mai nella copia isolata né con `-senza-lavori-automatici`, ma
  **anche con il controllo degli aggiornamenti spento**, perché l'aggiornamento da disfare non dipende da lui; lì
  «Aggiorna stanotte» non prenota niente, perché non c'è una versione pronta, ma c'è: un aggiornamento prenotato prima
  resta visibile nella pagina Aggiornamenti con il suo «Annulla», e la cartella dei download si crea per il suo
  lucchetto. La pagina Aggiornamenti mostra sempre una prenotazione che c'è, di qualsiasi operazione; l'annullamento
  solo dove `serve` lo offre), se l'anteprima
  dice che c'è un aggiornamento da disfare (giornale non fermo, copia di prima valida e non in WAL: gli stessi
  controlli della console) **con i conteggi fatti** (scaduti, non riusciti o copia cambiata: niente pulsante, «il
  pulsante … c'è solo quando i conteggi qui sopra si vedono»), se la prenotazione si legge e se non ce n'è una valida.
  Il testo ripete gli avvisi della D-171 (la tabella di «cosa si perde» per tipo e gli avvisi restano sopra), dice
  quando parte («stasera alle 23:00» / «domani sera alle 23:00», `quandoParte` della 213b) e «Lascia il PC acceso
  stanotte». La parola si scrive in un campo: diversa da `tornaindietro.Parola` (anche minuscola o con spazi) → niente
  arriva a `serve`, nessuna scrittura, «Per prenotare il ritorno scrivi TORNA-INDIETRO …: niente prenotato».
  Prenotato: «Prenotato per stasera alle 23:00: ritorno dalla versione A alla B (prenotato da … il …)», il PC acceso,
  l'eventuale «Non partito stanotte: …» e «Annulla la prenotazione»
  (`POST /settings/aggiornamenti/torna-indietro/stanotte/annulla`). Il comando per il tecnico resta come alternativa.
- **Marcatore `sa: torna-indietro-2`** (`scambio.CapacitaPrenotazione`): `gestrip versione` lo stampa dopo
  `sa: torna-indietro-1`. Vuol dire «questa versione conosce `prenotazione.json` e sa mostrare l'esito di un ritorno
  prenotato». La versione di prima lo deve dichiarare, controllato **al POST** (mai a una visita della pagina: la via
  più semplice, il pulsante si vede e il POST rifiuta con «La versione di prima non sa ancora mostrare l'esito di un
  ritorno prenotato: il ritorno lo fa il tecnico dalla console, con il comando gestrip torna-indietro -conferma
  TORNA-INDIETRO. Niente prenotato.») **e di notte** sotto i lucchetti, prima del giornale. Il controllo è
  `scambio.ControllaVersioneQui`: lo stesso di quello dell'aiutante (`versioneVera`: ambiente vuoto, «/», stdin da
  `/dev/null`, uscita con un tetto, gruppo ucciso allo scadere) lanciato come l'utente del processo (serve e notte sono
  già l'utente del servizio; mai da root), al più `tempoMarcatore` = 5 s, sul programma `releases/<di prima>/bin/gestrip`
  (`scambio.BinarioDi`). L'aiutante accetta l'uscita nuova (dopo la prima riga solo righe `sa: …` con minuscole, cifre e
  trattini; un test).
- **Prenotazione** (`ritornoDiServe.Prenota`), con il lucchetto della cartella dei download (creata 0700 se non c'è:
  l'aggiornamento da disfare può non venire da lì): prenotazione illeggibile → rifiuto; una valida del ritorno →
  «Il ritorno è già prenotato»; una valida dell'aggiornamento → «C'è già prenotato l'aggiornamento: si fa una cosa per
  notte…» (`prenotazione.ErrAltraOperazione`); l'anteprima della 215a ricalcolata adesso (aggiornamento da disfare e
  conteggi, se no `ErrNonDisfacibile`); **il ritorno che il titolare ha visto**: i campi nascosti `riferimento` e
  `di_prima` del modulo devono essere uguali a quelli dell'anteprima di adesso, se no `ErrNonDisfacibile` («la
  situazione è cambiata … ricarica la pagina»), senza file né audit; il marcatore (senza: «non sa ancora…»; programma
  che manca, che dice un'altra versione, che risponde fuori formato o che non si lancia: `ErrDiPrimaNonVa`, «La
  versione di prima non può tornare da sola: il ritorno lo fa il tecnico» con il comando; tempo scaduto: un errore
  semplice, «riprova»); poi file e audit nella stessa
  transazione della 213b. **Limite:** il lucchetto della cartella dei download resta preso per tutta la prenotazione
  (fino a 5 s di conteggi più 5 s di marcatore): se il POST coincide con le 23:00, `gestrip notte` trova il lucchetto
  occupato e rimanda di un giorno (la prenotazione resta; dalla 264 il motivo sta solo nel giornale di systemd). Il file:

  ```
  {"formato":1,"operazione":"torna-indietro","riferimento":"<id di 32 cifre>","attuale":"1.5.0","di_prima":"1.4.0",
   "utente":"<email>","prenotata":"<RFC 3339 UTC>","ultimo_tentativo":{…},"decaduta":{…}}
  ```

  `riferimento` è l'id dell'aggiornamento da disfare (giornale e `stato.json`, lo stesso di `torna-indietro -conferma`).
  **Lettura rigorosa per operazione** (`campiDellOperazione`): ciascuna vuole tutti i suoi campi non null e nessuno
  dell'altra, nemmeno null (`versione`/`sha256` solo per `aggiorna`; `riferimento`/`attuale`/`di_prima` solo per
  `torna-indietro`, con id valido e due versioni canoniche diverse). Il formato resta 1.
- **Audit:** `updates.rollback_booked` e `updates.rollback_booking_cancelled`, risorsa `update` come
  `updates.booked`, id la **versione attuale** (quella dell'aggiornamento che si disfa), dati `version`,
  `previous_version`, `reference` e, alla prenotazione, i conteggi mostrati al titolare (`counts`: per tipo `what`,
  `now`, `before`; `events_after`), ricalcolati al POST (sono quelli del momento della prenotazione); all'annullamento
  `lapsed`.
- **Una prenotazione alla volta:** con l'aggiornamento prenotato (valido) il pulsante del ritorno non c'è e la pagina
  dice «C'è già prenotato l'aggiornamento alla versione X… annulla prima l'aggiornamento dalla pagina Aggiornamenti»;
  con il ritorno prenotato la sezione «Aggiorna stanotte» non ha il pulsante e dice «C'è il ritorno alla versione di
  prima prenotato… Per aggiornare annulla prima il ritorno». Anche lato `serve`: `Prenota` dell'aggiornamento rifiuta
  con un ritorno valido (prima lo sostituiva in silenzio), il ritorno rifiuta con un aggiornamento valido; una
  prenotazione **decaduta** dell'altra operazione si sostituisce. `Annulla` toglie solo la propria operazione
  (`ErrAltraOperazione` se no), anche decaduta.
- **`gestrip notte`** (`notteRitorno`), se l'operazione è `torna-indietro`:
  1. lucchetto della cartella dei download (creata se non c'è) per tutto il giro; occupato: rifiuto passeggero, senza
     scrivere niente (264); non vera (un collegamento): decade (264);
     rilettura sotto il lucchetto (cambiata in quell'istante, anche solo rifatta: niente stanotte, non la tocca, 264);
  2. giornale fermo → decade; `aggiornamentoDaDisfare` con un rifiuto strutturale (una `*decadenza`) o diverso da
     quello prenotato (id, attuale, di prima) → decade; con una lettura non riuscita per permessi o I/O → rimanda;
  3. chiavetta dell'unità (`chiavettaDellaNotte`, la stessa della 213b);
  4. `tornaIndietro` con la parola su una copia dell'ambiente, con gli agganci: `tettoPrimaDellaRichiesta`
     (`tettoNotte`, come aggiorna), `dopoInizia` (toglie la prenotazione), `finestra` (la regola sopra) e
     `controlloDelRitorno` (sotto i lucchetti, prima di `IniziaConId`: ricontrolla il ritorno prenotato e il marcatore
     della versione di prima dentro il tetto). Per farlo `tornaIndietro` ha ora `ctxPrima` con il tetto, come `esegui`
     (backup fermato dal tetto con il suo testo), e i rifiuti di `aggiornamentoDaDisfare` sono una `*decadenza` con lo
     stesso testo. Dalla console gli agganci sono vuoti e il comportamento non cambia (un test).
- **Destino** (come la 213b), deciso con errori tipizzati e non dal testo: `aggiornamentoDaDisfare` e i suoi controlli
  danno una `*decadenza` per i rifiuti strutturali e un errore semplice per le letture che possono andare a posto da
  sole (`passeggero`: `fs.ErrPermission` o `EIO`; `rifiutoDi`). **Resta** con `ultimo_tentativo` e il motivo in
  italiano: negozio aperto o che apre fra poco, chiavetta, lucchetti dei backup e del giornale, richiesta presente, `versione` della versione di
  prima che non si lancia o scade, `stato.json` o storico del giornale che non si leggono per permessi o I/O (lo
  storico ora avvolge l'errore con `%w`), `Lstat`/`OpenFile` della copia di prima, della sua cartella o della release
  con `EACCES`/`EIO` («… adesso non si legge»). **Decade:** riferimento o versione di prima cambiati (un aggiornamento
  nuovo o un altro ritorno, l'ultima operazione cambiata sotto i lucchetti), copia o release che non ci sono
  (`fs.ErrNotExist`) o non sono cartelle vere, copia in WAL o con `-wal`/`-journal` accanto, permessi o proprietario
  della copia sbagliati, copia cambiata durante il controllo, rientro della 214b, stato dell'aiutante che non conferma
  o è rotto, storico rotto, giornale fermo (anche `*giornale.ErrFermo`; un giornale illeggibile per I/O conta come
  fermo), versione di prima senza programma, senza marcatore o che dice un'altra versione
  (`scambio.ErrVersioneDiversa`), che non si può lanciare (EACCES, ENOEXEC), che esce con un errore
  (`*exec.ExitError`) o che risponde fuori formato (`scambio.ErrUscitaVersione`). Del controllo del marcatore restano
  passeggeri solo il tempo scaduto (`scambio.ErrTempoVersione`), il contesto chiuso e un errore di I/O
  (`marcatorePasseggero`). **Giornale «in corso»** (un'altra operazione tiene il lucchetto alle 23:00): passeggero,
  rimanda, per tutte e due le operazioni (`giornaleFermo`, `motivoOperazioneInCorso`); gli altri stati che fermano
  (interrotta, fallita senza ritorno, illeggibile) fanno decadere. `stato.json` cambiato durante la lettura (la
  rinomina dell'aiutante, `aggiorna.ErrStatoCambiato`) è passeggero. Giornale iniziato → tolta sempre, anche se poi
  fallisce. Motivi senza «Non ho toccato niente» in coda. Una `*decadenza` può avere un motivo solo per la notte:
  l'ultima operazione cambiata sotto i lucchetti dice «riprova» dalla console, dove rilanciare ha senso, e nel motivo
  della prenotazione decaduta no (`giornaleCambiato`).
  Uscita: «Ritorno prenotato non partito stanotte…» / «La prenotazione del ritorno è decaduta…».
- **Se la prenotazione non si toglie** (`togliPrenotazione` in `dopoInizia` non riesce), per tutte e due le
  operazioni: il giornale appena iniziato si chiude «fallita con ritorno pulito» («prenotazione notturna non tolta,
  niente aggiornato» o «… niente cambiato»), niente è cambiato, e la prenotazione resta valida (se il
  file è già tolto e cade solo l'fsync della cartella, può non esserci più: va rifatta). La notte dopo si riprova: per l'aggiornamento come una prenotazione nuova, per il ritorno con il percorso «riprova» della 214 (un torna-indietro «fallita con
  ritorno pulito» dietro l'aggiornamento da disfare).
- **TimeoutStartSec** resta `300min`: ora `tempoMassimoNotte = max(tempoMassimoAggiornaNotte,
  tempoMassimoRitornoNotte)`, ciascuno tetto + `tempoAttesaEsito` + margine (oggi uguali); il marcatore (5 s) sta nel
  tetto. Un test (`TestTempiDelRitornoNotteVeri`) lega `tempoMassimoRitornoNotte` al tetto e all'attesa
  dell'ambiente che `notteRitorno` usa davvero (`ambienteDelRitornoNotte`), il massimo dei due giri e la riga
  `TimeoutStartSec` dell'unità (`deploy/README.md`).
- **Testi comuni:** senza prenotazione `gestrip notte` dice «Nessuna operazione prenotata per stanotte (né
  aggiornamento né ritorno)»; con il file illeggibile «la prenotazione notturna non si legge». «Aggiorna stanotte» e
  il suo annullamento con un ritorno prenotato dicono «C'è il ritorno alla versione di prima prenotato … annulla prima
  il ritorno», senza errore nel registro.
- **Pagina Aggiornamenti** (216b): il riquadro `id="updates-rollback-night"` «Torna indietro stanotte» con prenotato
  (versioni, chi, quando parte, PC acceso), non partito, decaduto («Decaduta: … Non si torna indietro: se serve ancora,
  va prenotato di nuovo.») e l'annullamento verso la rotta del ritorno. Una prenotazione illeggibile resta il problema
  della sezione «Aggiorna stanotte» («la prenotazione per la notte (aggiornamento o ritorno) non si legge…»).
- **Fuori:** T5.4 (installazione delle unità, utente vero), 217 (prova sotto systemd vero), banner «già prenotata»,
  ritorno di giorno. Manuale: nel capitolo 15, slice 218a.
- **Test:** `internal/prenotazione/ritorno_test.go` (scrittura e lettura, lettura rigorosa per operazione nei due
  versi, scrittura rifiutata); `internal/scambio/marcatore_linux_test.go` (uscita con il marcatore letta
  dall'aiutante, `ControllaVersioneQui` con e senza marcatore, binario assente, tempo massimo);
  `cmd/gestrip/notte_ritorno_linux_test.go` (riuscita con il lucchetto tenuto e la prenotazione tolta prima del
  backup, 8 rifiuti passeggeri, 9 decadenze e la notte dopo, tolta anche con il backup fallito e l'esito mancante,
  togli non riuscito, tetto e attesa fuori dal tetto, console senza agganci); `cmd/gestrip/notte_ritorno_pagina_linux_test.go`
  (prenota e annulla con file, cartella, audit con i conteggi; 8 rifiuti senza scritture; una alla volta nei due
  versi con le decadute sostituite; il marcatore solo al POST; dalla prenotazione alla notte; la pagina Aggiornamenti
  che lo legge); `cmd/gestrip/notte_deploy_test.go` (`TestTempiDellaNotteConIlRitorno`);
  `internal/web/ritorno_notte_test.go` (pulsante, parola giusta e sbagliata, CSRF, solo titolare, rifiuti in parole,
  pulsante presente o assente nei vari casi, annullamento, riquadro nella pagina Aggiornamenti);
  `internal/web/ruoli_test.go` (le due rotte).

## Porte di serve fuori dalle effimere (slice 221, D-218)

- **Perché:** le vecchie porte di default, 47101 e 47102, stavano nell'intervallo effimero di Linux (di solito
  32768-60999): mentre `serve` è fermo (riavvio, scambio della 211b) una connessione in uscita poteva prendersi la
  porta e `serve` non ripartiva. È lo stesso rischio dei sidecar della 203.
- **Cosa:** default **27101** (faccia interna, dietro `tailscale serve`) e **27102** (pubblica, dietro `tailscale
  funnel`), costanti `portaInternaDiDefault` e `portaPubblicaDiDefault` in `cmd/gestrip/main.go`.
  `scambio.IndirizzoSalute` è `127.0.0.1:27101` (`TestIndirizzoDellaSaluteDelloScambio` li tiene uguali).
- **Rifiuto all'avvio** (non un avviso): `controllaPorteDelleFacce`, dopo il controllo dell'ascolto locale e prima
  del volume cifrato, del database e delle facce; vale anche con `-ascolto-non-locale` (il banco). L'intervallo si
  legge da `/proc/sys/net/ipv4/ip_local_port_range` sotto `radiceSistema` (`apparecchio.IntervalloEffimeroIn`;
  32768-60999 se non si legge; `opzioniServe.effimere` lo sostituisce nei test). Il messaggio è quello dei sidecar
  (`apparecchio.ControllaFuoriDalleEffimere`, usata anche dal candidato e dal controllo dei sidecar), con la faccia e
  l'opzione davanti: «faccia interna (-interna 127.0.0.1:47101): la porta 47101 sta fra le porte effimere del sistema
  (32768-60999), che il sistema dà alle connessioni in uscita: scegline una fra 1024 e 32767 o fra 61000 e 65535».
  Un intervallo che copre tutto (1024-65535) blocca ogni avvio. Un nome di servizio si risolve con `net.LookupPort`;
  un indirizzo che non si scompone lo rifiuta poi l'apertura (l'altra faccia si controlla lo stesso).
- **Porta vuota e porta 0:** la porta vuota (`-interna 127.0.0.1:`) è rifiutata («manca la porta»): il sistema ne
  sceglierebbe una effimera a caso. La porta 0 scritta passa, ma **serve solo ai test**: in negozio non va usata
  (tailscale serve e funnel puntano a una porta fissa).
- **Sidecar:** una faccia sulla porta di un sidecar del file dell'apparecchio (`conf.Sidecar`) è rifiutata con il
  nome del sidecar (revisione della 221). La porta di `-candidato` non si confronta: gira in un altro comando.
- **Banco:** dentro i container il Go ascolta su `0.0.0.0:27101` e `0.0.0.0:27102` e Caddy punta lì
  (`tools/banco/istanza.go`, `gomanuale.go`, `gotelegram.go`); dall'host non cambia niente.
- **T5.4:** il vincolo delle porte di `tailscale serve` e `funnel` è in `deploy/README.md`.
- **Test:** `cmd/gestrip/porte_serve_test.go` (default fuori dall'intervallo, estremi 32767/32768/60999/61000 per
  le due facce, `-ascolto-non-locale`, intervallo iniettato senza porte possibili, porta vuota, indirizzo non
  scomponibile, porte dei sidecar, rifiuto prima del volume cifrato, del database e delle facce, `/proc` finto sotto
  la radice, ripiego e `/proc` vero) e `porte_serve_linux_test.go` (sidecar del file in `serve`).

## Disco in comune (slice 222, D-219)

- **Perché:** backup, import, modelli e aggiorna avevano ciascuno la sua copia delle stesse chiamate al file system.
  Primo taglio della pulizia: le copie uguali vanno in `internal/disco`, **senza cambiare comportamento** (unica
  eccezione approvata: aggiorna ora ripiega su `f_bsize` se `f_frsize` è 0, come gli altri).
- **Cosa c'è in `disco`** (solo Linux; `disco_altri.go` rifiuta tutto, ma fuori da Linux nessuno lo chiama):
  `SpazioLibero(dir)` (byte liberi: `Bavail × Frsize`, `Bsize` se `Frsize` è 0); `Spazio(dir)` (gli stessi byte più
  gli inode liberi, `math.MaxUint64` se `f_files` è 0, come btrfs); `BloccaCartella(p)` (apre la cartella con
  `O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC`, flock `LOCK_EX|LOCK_NB`, la richiude se il lucchetto non si prende; occupato →
  `disco.ErrOccupata`; errore dell'apertura com'è, `*os.PathError`; altro errore del flock avvolto in modo che
  risponda a `disco.ErrLucchetto` con il testo dell'errore di sistema); `RinominaSenzaSovrascrivere(da,
  a)` (renameat2 `RENAME_NOREPLACE`, **senza ripiego**, errore `*os.LinkError`); dalla **222b**
  `RinominaConRipiego(da, a, c Chiamate)` (vedi sotto, «Secondo taglio»).
- **Chi lo usa:** con involucri di una riga che tengono nomi, agganci dei test ed errori di ogni pacchetto:
  `spazioLiberoDi` di backup, importer e modelli; `spazioDisponibile` di aggiorna (`disco.Spazio`); `bloccaCartella`
  di backup (occupato → `ErrDestinazioneOccupata`, `disco.ErrLucchetto` con il prefisso «backup: lucchetto
  della destinazione», l'apertura com'è; un errore del flock diverso da «occupata» non si provoca nei test) e di modelli (`ErrOccupata`); `rinominaSenzaSovrascrivere` di importer; `rinominaNoReplace` di
  aggiorna (toglie l'`*os.LinkError` e traduce ENOTEMPTY in EEXIST, come prima; con `RENAME_NOREPLACE` ENOTEMPTY non
  arriva, la traduzione è solo difensiva). Le variabili d'aggancio
  (`spazioLibero`, `rinominaSenzaSostituire`, `Scaricatore.SpazioLibero`) restano nei pacchetti.
- **Cosa resta fuori e perché:** `bloccaFile` del backup (lucchetto su un file, non su una cartella); `tools/pacchetto` (strumento a
  parte, con le sue copie); tutte le copie di `sincronizzaCartella`; `tools/banco`. I `sistema_altri.go` dei pacchetti
  restano com'erano: le differenze fuori da Linux sono volute (il backup rifiuta, modelli apre senza lucchetto).
- **Test:** `internal/disco/disco_linux_test.go` (errore del flock iniettato con la variabile `flock` → `ErrLucchetto`, byte con `Frsize` e ripiego su `Bsize` su uno statfs finto, inode
  senza tetto, spazio su una cartella vera e su un percorso inesistente, lucchetto preso due volte → `ErrOccupata`
  senza aspettare e senza descrittori lasciati aperti, lucchetto rifiutato attraverso un collegamento simbolico,
  file normale → ENOTDIR, `ErrLucchetto` solo per il flock, rinomina su un file e su una cartella vuota →
  `fs.ErrExist`, rinomina riuscita); `internal/backup/lucchetto_disco_linux_test.go` e
  `internal/aggiorna/rinomina_disco_linux_test.go` (errno nudo EEXIST e ENOENT). I test di prima non cambiano.
- **Secondo taglio (slice 222b, D-219): la rinomina con ripiego.** `disco.RinominaConRipiego(da, a, c)` è la logica
  della nota 6c del backup: renameat2 `RENAME_NOREPLACE`; un errore diverso da EINVAL ed ENOSYS → `*os.LinkError`
  «rename» (link non si tenta); con EINVAL o ENOSYS `link` e poi `os.Remove(da)`. Link su un nome che c'è →
  `*os.LinkError` «link» con `fs.ErrExist`; link con un altro errore → `*disco.ErroreRinominaNonSupportata`
  (risponde a `disco.ErrRinominaNonSupportata`, porta le due cause); vecchio nome che non si toglie →
  `*disco.ErroreNomeVecchioRimasto` (`disco.ErrNomeVecchioRimasto`, con la causa). `c Chiamate` porta
  `Renameat2` e `Linkat` con la firma di `x/sys/unix` (`unix.Renameat2`, `unix.Linkat`): i pacchetti passano le
  **loro** variabili `renameat2`/`linkat`, che i test sostituiscono. Link senza `AT_SYMLINK_FOLLOW` (un `da`
  collegamento simbolico si collega lui, come con renameat2); `disco` non ripete `Linkat` su EINTR. Fuori da Linux
  rifiuta, come il resto di `disco`.
  - **Backup:** `rinominaSenzaSovrascrivere` è un involucro che traduce gli errori di `disco` nei suoi, con i
    testi di prima parola per parola (`ErrRinominaNonSupportata` del backup con «(renameat2: …; link: …)», «backup:
    archivio pubblicato con un collegamento, ma … non si toglie: …»); nessun test di prima cambia. Come prima, ogni
    errore di link diverso da EEXIST è `ErrRinominaNonSupportata` e linkat non si ripete su EINTR.
  - **Modelli:** ora fa davvero il ripiego «come il backup» (prima `os.Link` + `os.Remove` senza errori suoi);
    l'involucro ripete linkat su EINTR, come faceva `os.Link`. Cambiano solo due messaggi, e solo su un file system
    senza renameat2: link non supportato (EPERM di vfat ed exFAT, EOPNOTSUPP, ENOSYS di FUSE e rete) →
    `modelli.ErrRinominaNonSupportata` («…: sposta la cartella dei modelli su un disco locale (renameat2: …; link:
    …)»); `.parziale` che non si toglie dopo il link → «modelli: modello pubblicato con un collegamento, ma
    <nome>.parziale non si toglie: …», sempre un errore come prima. Gli altri errori di link (ENOSPC, EDQUOT,
    EROFS, EACCES, ENOENT, EIO…) restano l'`*os.LinkError` «link» di prima; link su un nome che c'è: invariato
    (`ErrFinaleDiverso`). La mutazione S30 della 202 ora si uccide (agganci `renameat2`/`linkat` di modelli).
  - **Test:** `internal/disco/rinomina_linux_test.go`, `internal/backup/rinomina_disco_linux_test.go`,
    `internal/modelli/rinomina_ripiego_linux_test.go`.

## Nome abbreviato sulla pagina della garanzia (slice 224, D-234)

- **Cosa:** sulla pagina pubblica della garanzia (`/w/{token}`, `/w/{token}/current` e i vecchi QR `/g/`) il nome
  dell'acquirente compare abbreviato: la prima parola intera, delle altre l'iniziale maiuscola col punto («Maria
  Grazia De Luca» → «Maria G. D. L.»). È l'attuazione della D-168 decisa con la D-234. **Dalla slice 235** le vendite
  importate dal vecchio programma, quindi tutti i QR `/g/`, mostrano solo le iniziali (sezione sotto).
- **Dove:** `vendite.AbbreviaNome` (`internal/vendite/nome_pubblico.go`), applicata in `leggiProiezione`
  (`internal/vendite/garanzia_pubblica.go`), da cui passano tutte le strade che riempiono `PaginaGaranzia`
  (`PaginaGaranzia`, `VersioneCorrente`, `PaginaGaranziaFlask`): il nome intero non arriva mai alla faccia pubblica,
  il web e il template (`#sale-public-buyer`) non cambiano.
- **Regola:** il nome si normalizza in NFC (un accento staccato resta sulla sua lettera); spazi ai bordi tolti;
  qualsiasi spazio (`unicode.IsSpace`, anche ripetuto, tab, a capo), «,», «;», «/» e i caratteri invisibili U+180E,
  U+200B-U+200D, U+2060, U+FEFF (`separatoreNome`: un nome copiato da un marketplace non resta intero) separano le
  parole; la prima parola resta esattamente com'è scritta (anche minuscola: «mario rossi» → «mario R.»); di ogni
  parola che segue si prende la prima lettera (`unicode.IsLetter` ma non le lettere modificatrici Lm come l'apostrofo U+02BC, `inizialeNome`; anche dopo segni come «(» o l'apostrofo) in
  maiuscolo; una parola senza lettere si salta. Trattino e apostrofo fanno parte della parola («Anna-Maria Rossi» →
  «Anna-Maria R.», «Luca D'Angelo» → «Luca D.»). Una parola sola resta com'è; vuoto o soli spazi → "".
- **Cosa non cambia:** scheda interna, elenco e ricerca, PDF col QR (documento di cortesia), stampe, cestino,
  import, audit e database tengono il nome intero, così come è scritto.
- **Differenza voluta con lo standalone**, che sulla pagina pubblica mostra il nome intero: nel banco HTTP
  (`garanzia-pagina`, `garanzia-flask`) `visibile:sale-public-buyer` non si confronta più e sta in `atteso_go`
  («Acquirente S.»; «A. S.» dalla slice 235, perché la vendita del banco ha l'id del Flask).
- **Manuale:** capitolo 13, campo del nome nella bozza (prima il nome, poi il cognome) e «Cosa vede l'acquirente».
- **Test:** `internal/vendite/nome_pubblico_test.go` (tabella di `AbbreviaNome`; `/w/` e `/current` danno il nome
  abbreviato, `/g/` le iniziali dalla 235; scheda interna e revisione del PDF il nome intero) e `TestPaginaGaranziaNomeAbbreviato` in
  `internal/web/garanzia_pubblica_test.go` (l'HTML delle tre pagine non ha mai il nome intero).
- **In lista:** l'etichetta o il placeholder del campo del nome nel modulo della vendita non dicono ancora «nome e
  cognome» in quest'ordine. Le vendite importate dal vecchio programma delle garanzie, dove il cognome poteva essere
  scritto prima, sono chiuse dalla slice 235 (D-237, sotto): mostrano solo le iniziali.

## Solo iniziali per le vendite importate (slice 235, D-237)

- **Cosa:** sulla pagina pubblica della garanzia (`/w/{token}`, `/w/{token}/current`, vecchi QR `/g/`) il nome
  dell'acquirente di una vendita importata dal vecchio programma delle garanzie (Flask) compare con le sole iniziali:
  «Mario Rossi» → «M. R.», «Rossi Mario» → «R. M.», «Mario» → «M.». Per le altre vendite resta «Mario R.» (slice 224).
- **Importata** è la vendita con `vendite.id_flask` pieno, anche con l'accesso storico spento
  (`accesso_flask_spento_il`), e lo resta per sempre: solo iniziali su tutte le revisioni, vecchie e nuove, anche se una
  correzione cambia il nome. Nessuna migrazione.
- **Dove:** `vendite.InizialiNome` (`internal/vendite/nome_pubblico.go`), scelta in `leggiProiezione` con l'ultima
  colonna di `colonneGaranzia`; il segno «importata» è una variabile locale e non entra in `PaginaGaranzia`. Parole e
  iniziali hanno le regole della 224 e un punto solo, `paroleNome` e `inizialiDi`, condiviso con `AbbreviaNome`. Un nome
  senza lettere dà "" e la pagina esce con il campo vuoto.
- **Cosa non cambia:** scheda interna, elenco, ricerca, PDF, stampe, cestino, import, audit e database tengono il nome
  intero.
- **Limite accettato:** le vendite nate nello standalone (`id_flask` vuoto) restano «Mario R.», anche se il cognome era
  scritto prima.
- **Banco HTTP:** `garanzia-pagina` e `garanzia-flask` aprono la stessa vendita sintetica, che ha l'id del Flask 4711
  (`tools/banco/vendita.go`): `atteso_go` di `visibile:sale-public-buyer` è «A. S.» in tutti e due.
- **Test:** `internal/vendite/nome_pubblico_test.go` (tabella, strade della proiezione, accesso storico spento,
  correzioni) e `internal/web/garanzia_pubblica_test.go` (HTML delle tre pagine, nome senza lettere).

## Posa su Ubuntu già installato (slice 225a, D-236)

- **Cosa:** la prima parte della 225 della T5.4 (il piano della tappa sta fuori dal repo): l'unità `deploy/gestrip.service` e lo script `deploy/posa.sh`, che posa GestRip su un Ubuntu già installato a
  mano. L'utente del servizio si chiama **`gestrip`** (decisione C): il segnaposto `<utente del servizio>` dei messaggi
  di root (`errRoot`, `utenteDeiDati`) e del manuale diventa `gestrip` (`utenteDelServizio` in `cmd/gestrip/aggiorna.go`).
  Sospensione spenta (domanda B).
- **Dove:** `deploy/gestrip.service`, `deploy/posa.sh` (motivi riga per riga e comportamento in `deploy/README.md`,
  sezioni «gestrip.service» e «posa.sh»); test `cmd/gestrip/posa_deploy_test.go` (righe dell'unità, tempi, nomi di
  `posa.sh` uguali alle costanti) e `cmd/gestrip/posa_linux_test.go` (posa in una radice finta).
- **Regole:**
  - `gestrip.service`: `User=gestrip`, `ExecStart=/opt/gestrip/current/bin/gestrip serve` senza argomenti (i valori
    predefiniti di `serve` sono quelli del negozio), `Type=exec`, `MemoryMax=5G`, `MemorySwapMax=0`,
    `OOMPolicy=continue` (D-206), `Restart=on-failure` ogni 30 secondi con un tetto di avvii (20 in 5 minuti) che il
    giro dei riavvii più i due avvii dell'aiutante non raggiunge mai: altrimenti lo `start` della vecchia nel ritorno
    automatico verrebbe rifiutato. `TimeoutStartSec=10min` sotto `scambio.TempoAvvio` (15 minuti),
    `TimeoutStopSec=2min` sotto `scambio.TempoSystemctl` (3 minuti). `ProtectSystem=strict` con la sola
    `/var/lib/gestrip` scrivibile; niente `PrivateDevices=` e niente chiavetta (230). Il nome del file è
    `scambio.NomeServizio`, e `apparecchio.ComandoRiavvio` lo riavvia (test).
  - `posa.sh`: lanciato con sudo, rilanciabile (una riga «già fatto» per quello che è a posto, la seconda posa non
    cambia niente). Utente di sistema `gestrip` senza login e senza home, cartelle con i proprietari e i permessi che
    controllano l'aiutante e `gestrip aggiorna` (create come temporanea e poi rinominate: mai una cartella vera di root
    dopo un'interruzione), `apparecchio.conf` scritto solo se manca e, se c'è, leggibile dall'utente `gestrip`, resti di
    una posa interrotta tolti. `current` si guarda **prima** di copiare: se punta a un'altra versione la posa si
    rifiuta senza copiare niente (non è un aggiornamento: `gestrip aggiorna`). Versione in `releases/<versione>` con il
    numero detto dal programma stesso (lanciato come `gestrip`) e `sync -f`; `current` solo se manca ancora subito
    prima della rinomina. Unità solo se diverse (avviso se `gestrip.service` è riscritta mentre è attiva); la path e il
    timer con `enable --now`, **`gestrip.service` abilitato ma non avviato** salvo `--avvia`: prima vanno messi i dati
    (import o ripristino), poi `sudo systemctl start gestrip`, e la posa lo dice con la riga di stato vera. Target del
    sonno mascherati e drop-in di logind. Quello che c'è ma è diverso (utente non di sistema, cartella con altri
    proprietari o permessi, versione diversa con lo stesso numero, `current` su un'altra versione) **non si corregge**:
    rifiuto con cosa e dove, uscita 1. Le variabili `POSA_*` sono solo per le prove; nessun file di `deploy/` nomina
    l'opzione che salta il controllo del volume cifrato (test).
  - I comandi del tecnico si danno con `sudo -u gestrip gestrip …`, mai da root; lo script usa `runuser` (è root e non
    deve dipendere da `sudoers`).
- **Fuori:** la prova sulla VM (225b: riavvio, servizio che riparte da solo, protezioni, timer, console che rifiuta root);
  `autoinstall` e LUKS (226); TPM (227); `gestrip.local` (228); Tailscale e gli indirizzi in `apparecchio.conf` (229);
  chiavetta dei backup, `-/media/gestrip-backup` in `ReadWritePaths` di `gestrip.service`, `PrivateDevices=` e UPS
  (230); llama.cpp, la cartella dei modelli e la ricetta dell'estrazione (231).
- **Dubbi da provare sulla VM (225b):**
  - **volume cifrato:** `serve` non parte senza LUKS sotto `/var/lib/gestrip` (OPS-12) e la VM della 225 è senza
    cifratura. Deciso: un drop-in con `-senza-volume-cifrato` esiste solo nella ricetta della 225b (mai in `deploy/`,
    mai in negozio), si toglie alla fine e si controlla che senza di lui il servizio rifiuti di partire. Superato: la
    VM ha LUKS (vedi «Provato sulla VM»);
  - **stampa CUPS** con `ProtectSystem=strict` e `ProtectHome=yes`: `lp` e `lpstat` parlano con il socket di CUPS in
    `/run/cups` (un socket si apre anche in sola lettura) e non dovrebbero scrivere nella home (`/nonexistent`); da
    vedere con una stampante vera o finta;
  - **chiavetta dei backup** prima della 230: un montaggio presente all'avvio diventa in sola lettura dentro l'unità, e
    il backup notturno di `serve` lo rifiuta («montata in sola lettura»); uno montato dopo forse no (propagazione);
  - **sidecar llama-server** (231; il controllo sul manifest prima dello scambio c'è già dalla 266, quello sulla copia
    installata è un'altra cosa e resta della 231) dentro `ProtectSystem=strict`, `MemoryMax=5G`, `PrivateTmp`: non dovrebbe scrivere
    fuori dalla sua memoria; il modello sta fuori da `ReadWritePaths` e si legge soltanto;
  - `ProtectKernelLogs=yes` (l'aiutante e la notte non l'hanno): `serve` non legge `/dev/kmsg`;
  - il controllo del volume cifrato legge `/proc/self/mountinfo` e `/sys/dev/block` con `ProtectKernelTunables=yes`
    (sola lettura, non nascosti) e su btrfs i link in `/dev`, che senza `PrivateDevices=` ci sono;
  - il drop-in di logind al primo riavvio (tasti e coperchio ignorati) e i target del sonno mascherati
    (`systemctl suspend` rifiutato);
  - `runuser` presente su Ubuntu Server (pacchetto `util-linux`) e `useradd --system` con uid fra 100 e 999.
- **Provato sulla VM (225b, 23/12):** Ubuntu Server 26.04.1 con `/` su LVM dentro LUKS sbloccato dal TPM.
  - Posa con `--avvia`: utente di sistema `gestrip` (uid 985), cartelle e permessi come previsto. La seconda posa dice
    «niente da fare».
  - **Volume cifrato:** `serve` parte **senza** drop-in. Il controllo riconosce LVM dentro LUKS, quindi il drop-in W1
    non è servito e non è mai stato scritto.
  - Il servizio ascolta solo su 127.0.0.1. La pagina interna risponde 302 e `/privacy` risponde 200.
  - `kill -9` del processo: riparte da solo in 31 s, con NRestarts=1.
  - `systemctl suspend` è rifiutato («Access denied»), i target del sonno sono mascherati e il drop-in di logind è al
    suo posto.
  - Console da root: `gestrip backup -cartella …` è rifiutato con il testo che nomina `gestrip`; `giornale stato`
    resta libero, come vuole la D-227.
  - `runuser` c'è.
  - Riavvio: la VM torna su in 28 s (avvio 9,2 s) senza domande sul disco, con le tre unità attive.
  - Nessun errore delle protezioni nel journal. `systemd-analyze security`: 7.0 MEDIUM.
  - **Non provati:** CUPS (non installato, e niente apt), la chiavetta (230) e llama-server (231).
  - **Difetto trovato e corretto:** con il solo `posa.sh` copiato, senza le unità accanto, la posa si rifiutava solo
    dopo aver creato utente, cartelle e versione. Ora le unità si guardano prima di cambiare qualunque cosa (test
    `TestPosaSenzaUnità`).
- **In lista:**
  - conflitto fra ripristino/import e la cartella `scambio/` che la posa crea dentro `/var/lib/gestrip` (un import o un
    ripristino che vogliono la cartella dei dati vuota o la ricreano): da guardare con la 226/228;
  - l'aiutante scopre in ritardo una versione nuova che va in crash: con `Restart=on-failure` l'unità è «activating»
    (SubState `auto-restart`), non «failed», e l'aiutante aspetta tutti i 15 minuti di `TempoAvvio` prima del ritorno;
    da osservare nella 217 (si potrebbe guardare il SubState);
  - il messaggio di `internal/apparecchio/apparecchio.go` (circa riga 348) per un `apparecchio.conf` scrivibile da
    gruppo e altri suggerisce «vanno bene 0644 o 0600», ma 0600 di root lo renderebbe illeggibile per `serve`, che gira
    come `gestrip` (la posa lo rifiuta); non cambiato nella 225a;
  - `shellcheck`: fatto il 25/12/2026, vedi «Controlli».
- **Differenza dal piano, decisa nella D-236:** il piano diceva «`/var/lib/gestrip` con il database in una
  sottocartella sua», ma il codice ha il database in `/var/lib/gestrip/gestrip.db` (`-db` predefinito,
  `scambio.CartellaDati`, `scambio.NomeDatabase`) e l'aiutante e `gestrip aggiorna` lo vogliono lì: la posa segue il
  codice e il piano è stato corretto.

## Informativa privacy nel programma (slice 176, D-235, C-94)

- **Cosa:** `/privacy` mostra il testo dell'informativa approvato da Stefano: le sezioni 1-8 della bozza
  (`bozza-informativa-privacy-testo.html`, sha256 `776f1058af94…`) parola per parola, con le quattro frasi sostitutive
  della C-94 (link della pagina, eliminazioni, traccia delle visite, link all'artigiano); senza i riquadri solo di OTTO,
  il paragrafo su WhatsApp Cloud API, la nota sul nome intero (superata dalla 224) e le righe «Come leggerla». Il testo
  resta fisso anche dove descrive fatti veri solo al passaggio in negozio (P2). Data di aggiornamento 2026-12-23
  (`aggiornamentoPrivacy`). Gli apostrofi persi nella bozza («l indirizzo») sono rimessi.
- **Dove:** `internal/web/portale_privacy.go` (`fraseTitolare`, `fraseContatti`, `privacy`) e
  `internal/web/pagine/privacy.html`; stampa in `statici/privacy.css` (pulsante, A4 e QR come prima).
- **Graffe:** titolare = ragione sociale, poi nome, poi «il negozio», minuscolo perché in mezzo alla frase (D-235;
  `titolareDelTrattamento`, controller_name/1); spazi ai bordi tolti, un campo di soli spazi è vuoto;
  indirizzo = indirizzo e città uniti da «, » (seat/1, senza CAP); P.IVA, email e telefono dal profilo; giorni del
  cestino da `buste.GiorniCestino`, mesi delle foto da `buste.ConservazioneFoto` (valori veri, con le basi 30/12/24).
- **P1:** un campo vuoto accorcia la frase: niente «P.IVA » vuota né virgole doppie; con la sola email o il solo
  telefono resta un solo modo di contatto; senza nessuno dei due la frase dei contatti non c'è e la sezione 8 comincia
  da «Ti rispondiamo»; una ragione sociale che finisce col punto non ne prende un secondo (`chiudiFrase`).
- **Differenza voluta con lo standalone**, che resta col testo vecchio: banco HTTP `portale-privacy`, i campi del testo
  non si confrontano più e le attese stanno in `atteso_go` (titoli, frasi della C-94, data, link al Garante); banco
  browser `profilo-negozio`, `legge.privacy-titolare` in `solo_go`.
- **Manuale:** capitolo 14, «L'informativa privacy» (nessuna figura della pagina).
- **Test:** `internal/web/portale_privacy_test.go`: `TestPrivacyTestoCompleto` (tutto il testo con il profilo pieno e
  impostazioni non di base), `TestPrivacyNumeriDiBase`, `TestPrivacyCampiAssenti` e `TestFrasiTitolareEContatti` (P1),
  `TestPrivacyFrasiC94` (frasi nuove sì, vecchie no, niente OTTO né Cloud API, la data).

## Regole del repository pubblico

- Nessun segreto, chiave o token, nemmeno di prova se sembra vero.
- Nessun dato reale: clienti, buste, foto, dettati, nomi di persone o negozi.
  Nei test e negli esempi solo dati inventati.
- Nei messaggi di commit nessun riferimento a dati veri.
- Autore dei commit: `Stefano Zamprogno <90012+L0cutus@users.noreply.github.com>`.
