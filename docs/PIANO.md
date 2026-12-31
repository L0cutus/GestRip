# Piano del porting di GestRip in Go

- **Stato:** **approvato da Stefano il 30/10/2026** con le risposte di `risposte-piano-30-10.md`,
  riportate nella sezione 8. Si lavora a slice, a partire da T0.
- **Data:** 30/10/2026, sessione Claude Code su pc-fisso.
- **Fonti vincolanti:** `prompt-porting-go-v2.md` (prevale), `inventario-funzioni.md` (checklist
  di accettazione, 353 voci, decisioni A–G, deviazioni D-01…D-31), standalone Elixir al tag
  `go-baseline` = **`302439d`** (slice 225, spostato l'08/11/2026; prima `d3778df`, slice 224,
  dal 07/11/2026, `f80f191`, slice 222, dal 04/11/2026, `12d6e7f`, slice 220, dal 01/11/2026,
  `6eb93ed`, slice 219, dal 30/10/2026, `d3bab62` dopo il riallineamento delle slice 214-218, e
  `5c80347`; registro dell'inventario). Il banco usa l'immagine `gestrip-standalone:fab-225`
  (slice 056; prima `fab-224`, slice 055b, `fab-222`, slice 045b, e `fab-220`, slice 037d).
- **Ambiente già pronto (passo 0):** Go **1.27.5** (riga `toolchain` di `go.mod`, scaricato da Go stesso
  con `GOTOOLCHAIN=auto` a partire da `~/sdk/go1.27.3`, sha256 verificato da go.dev; slice 201a), repo `~/sviluppo/gestrip-go` con remote `origin` = otto-vps `~/git/gestrip-go.git`,
  controllo dei segreti gitleaks 8.30.1 nel precommit. Dettagli in `docs/SVILUPPO.md`.

Le **decisioni di Stefano** (30/10/2026) sono nella sezione 8, insieme alle poche domande
ancora aperte.

---

## Indice

1. [Architettura](#1-architettura)
2. [Tema H: scelte tecniche](#2-tema-h-scelte-tecniche)
3. [Slice ordinate](#3-slice-ordinate)
4. [Banco a scatola chiusa](#4-banco-a-scatola-chiusa)
5. [Copertura dell'inventario](#5-copertura-dellinventario)
6. [Pubblicazione e dono ai colleghi](#6-pubblicazione-e-dono-ai-colleghi)
7. [Rischi, ambiguità e contraddizioni](#7-rischi-ambiguità-e-contraddizioni)
8. [Decisioni per Stefano](#8-decisioni-per-stefano)
9. [Metodo di lavoro](#9-metodo-di-lavoro)

---

## 1. Architettura

### 1.1 In una frase

Un solo programma (`gestrip`) che contiene il sito, il database, i PDF e le regole.
L'intelligenza artificiale gira in programmi separati (i *sidecar*) che `gestrip` avvia e
sorveglia. Tutto gira su un mini PC Ubuntu 26.04 con il disco cifrato.

```
 telefoni / PC del negozio ──Tailscale──▶ tailscale serve :8443 ─▶ gestrip faccia INTERNA (127.0.0.1:porta-A)
 clienti, artigiani, acquirenti ─Internet─▶ Tailscale Funnel :443 ─▶ gestrip faccia PUBBLICA (127.0.0.1:porta-B)
                                                                      │
                     gestrip (un binario Go, niente CGO) ─────────────┤
                       ├─ SQLite (modernc, file sul disco LUKS)       │
                       ├─ cartella media (foto, firme, PDF)           │
                       ├─ job interni (ritardi, solleciti, backup…)   │
                       └─ sorveglia i sidecar su 127.0.0.1:           │
                            llama-server (estrazione campi)           │
                            whisper.cpp / sherpa-onnx (facoltativo)   │
                          CUPS (`lp`) per la MUNBYN                    │
```

### 1.2 Pacchetti Go

La regola è un pacchetto per area di dominio. Le pagine web stanno separate dalle regole, così
le regole si provano senza browser.

| Pacchetto | Cosa fa |
|---|---|
| `cmd/gestrip` | il binario con i suoi comandi: `serve`, `import`, `backup` (`-cartella` slice 120, `-chiavetta` slice 123), `chiave-backup` (slice 120), `verifica-backup` (slice 121), `restore`, `torna-indietro` (slice 214, D-224), `reset-link` (D-04), `verifica-modello`, `image-worker` |
| `internal/clock` | l'unico orologio del negozio, Europe/Rome (vedi 1.7) |
| `internal/db` | apertura di SQLite, migrazioni, transazioni, filtro «vivo» del cestino |
| `internal/apparecchio` | configurazione della macchina, `/etc/gestrip/apparecchio.conf` (la scrive l'installer, fuori dal database e dal backup): l'indirizzo della faccia interna su cui si costruiscono i link (slice 011b), la chiavetta dei backup notturni (slice 124) |
| `internal/audit` | registro delle azioni, conservazione di 5 anni (D-14) |
| `internal/accounts` | utenti, ruoli titolare e dipendente, sessioni, inviti, reset, password PBKDF2 |
| `internal/repairs` | buste, numerazione N/AA, stati e transizioni, clienti, compro oro, stima dei tempi, cestino |
| `internal/media` | archivio a indirizzo di contenuto (SHA-256), foto, firme, miniature, conservazione |
| `internal/imaging` | normalizzazione delle foto e miniature WebP, in un processo figlio con limiti |
| `internal/pdf` | motore di impaginazione e i documenti: ricevuta, scheda, etichette, report, vendite, emergenza |
| `internal/printing` | interfaccia `Printer`, implementazione CUPS e una finta per i test |
| `internal/publiclinks` | token `/r/`, `/w/`, `/lotto`, password brevi `?pw=`, firme Flask (HMAC) |
| `internal/ratelimit`, `internal/clientip` | limite ai tentativi falliti e indirizzo vero del cliente |
| `internal/artisans`, `internal/lots` | artigiani, consegne, solleciti, oreficerie, lotti |
| `internal/sales` | vendite, garanzie, numerazione `V-AAAA-NNNN`, revisioni sigillate, revoche |
| `internal/emergenza` | registro dei corrispettivi di emergenza: regole, scritture, letture, CSV (i PDF in `internal/stampe`, l'allegato del pacchetto in `internal/pdf`; nome corretto nella slice 189, incongruenza 1 del piano T4.14) |
| `internal/outgoing` | coda in uscita, email SMTP, Telegram, i 9 testi WhatsApp |
| `internal/jobs` | pianificatore interno: orario di negozio, recupero, D-16 e D-17 |
| `internal/assist` | estrazione dei campi, date relative (nuovo, da `consegna.py`), trascrizione |
| `internal/sidecar` | avvio, controllo di salute e riavvio dei sidecar |
| `internal/backup` | backup a caldo, cifratura age, verifica, il giro intero (`Giro`, slice 124) con il lucchetto dei backup, il backup notturno e «Esegui adesso» (`Notturno`, slice 124), ripristino isolato (il registro dei backup verificati sta in `internal/db`, slice 122: lo usa `db.BloccatoDopoImport`) |
| `internal/update` | manifest firmato, download, applicazione, ritorno indietro |
| `internal/importer` | import dallo standalone, con report di riconciliazione |
| `internal/web/internal`, `internal/web/public` | le due facce, ognuna con le sue rotte |
| `internal/web/ui` | template `html/template`, CSS e JS incorporati con `embed` |
| `tools/copertura`, `bench/` | strumenti di sviluppo: copertura dell'inventario e banco a scatola chiusa |

### 1.3 Binario unico

- `CGO_ENABLED=0`, compilazione riproducibile (`-trimpath`, versione e commit scritti nel
  binario). Il prototipo del tema H produce un ELF **statico** di 16 MB.
- Template, CSS, JS (htmx, jsQR), font dei PDF, icone e migrazioni sono incorporati con
  `embed`. Sul disco non serve nient'altro.
- Il binario è per Linux. Si compila anche per macOS, solo per lo sviluppo. **Per Windows oggi non si compila**: `cmd/gestrip` cade su
  `internal/pacchetto` (`syscall.O_NOFOLLOW`), come dice già la ricevuta della slice 222 (riprovato il 29/12/2026).

### 1.4 Database e migrazioni

- SQLite in puro Go `modernc.org/sqlite` (licenza BSD-3, niente CGO), in chiaro sul disco
  cifrato. Modalità WAL, `foreign_keys=ON`, `busy_timeout`. Un solo collegamento scrive, gli
  altri leggono, così le scritture non si pestano i piedi.
- **Migrazioni proprie**, piccole: file `.sql` numerati incorporati nel binario e una tabella
  `schema_migrations`. Si va solo avanti, mai indietro. Prima di ogni migrazione si fa un
  backup a caldo. Niente libreria esterna (goose e migrate fanno molto più del necessario).
- **Segreti del server** nella tabella `segreti` (`db.TabelleSegrete`): export, copie per prove e
  pagine d'elenco la escludono per nome. La chiave del server firma sessioni e CSRF, quindi **il
  backup è una credenziale**: un ripristino isolato o una macchina di prova chiamano
  `RinnovaChiaveServer` (slice 008a).
- **Ricostruzione di una tabella con righe figlie** (chiavi esterne spente fuori dalla
  transazione, `foreign_key_check` prima del commit): **slice dedicata** appena una migrazione ne
  ha bisogno, mai dentro una slice di funzione (Stefano, 30/10/2026). Fino ad allora le migrazioni
  non possono contenere `PRAGMA` (slice 005).
- Lo schema copia le **regole** dello standalone: CHECK, indici unici, trigger. Per esempio le
  revisioni di garanzia immutabili e i contatori `repair_status_versions`. Non copia per forza
  i nomi Ecto. L'import traduce.
- Un **filtro «vivo» unico** per buste e vendite nel cestino (RIP-S-50), messo in `internal/db`
  dalla prima slice, così nessuna pagina dimentica il cestino.

### 1.5 Le due facce di rete

- Due server HTTP nello stesso processo, **ognuno con il suo elenco di rotte**, in ascolto
  solo su `127.0.0.1`. La faccia interna non può servire una rotta pubblica e viceversa. Un
  test confronta i due elenchi e fallisce se si toccano, a parte asset e `/healthz`.
- **Faccia pubblica:** `/r/`, `/stato`, `/foto` e `/thumb` legacy, `/artigiano`, `/lotto`,
  `/w/`, `/g/`, `/m/` (pagina «ritirato» e `sw.js`), `/privacy`. Pubblicata da
  `tailscale funnel` sulla **443**. Pagine che funzionano senza JavaScript, CSRF senza login,
  `no-store`, `no-referrer`, nessun log dei percorsi.
- **Faccia interna:** tutto il resto, compresi `/invito` (tema C), `/login` e il reset
  password (deciso il 30/10/2026, D-28). Pubblicata da `tailscale serve` solo nella tailnet.
- **Attenzione, conseguenza tecnica:** Funnel e Serve usano la stessa configurazione per porta.
  Se il pubblico sta sulla 443, l'interno **non** può stare sulla 443. Propongo l'interno sulla
  **8443** della tailnet (`https://negozio.tailnet.ts.net:8443`). Il personale lo vede una volta
  sola, perché l'app si installa come PWA. Va verificato con un prototipo sulla macchina di prova
  (slice 1).
- Se Funnel è spento, le funzioni pubbliche si spengono in modo pulito e l'app propone il testo
  WhatsApp al posto del link (v2).

### 1.6 Indirizzo vero del cliente dietro Funnel (CLI-21)

- Lo standalone legge `X-Forwarded-For` solo se la connessione arriva da un indirizzo privato,
  e prende la voce più a destra che non è privata.
- Con Funnel la connessione arriva da `tailscaled` su `127.0.0.1`. Secondo la documentazione
  e i casi pubblici, Funnel aggiunge `X-Forwarded-For` con l'indirizzo del visitatore e
  `Tailscale-Funnel-Request: ?1`. Le fonti sono in fondo al documento.
- **Regola proposta, la stessa dello standalone:**
  - la faccia pubblica ascolta **solo** su loopback, quindi l'unico vicino possibile è
    `tailscaled`;
  - si prende la voce più a destra di `X-Forwarded-For`;
  - IPv6 conta per `/64`, un IPv4-mapped si legge come IPv4;
  - gli indirizzi `100.64.0.0/10` della tailnet **non** contano come privati, come oggi
    (né 127/8, né 10/8, né 172.16/12, né 192.168/16): un membro della tailnet conta come un
    visitatore qualunque. Lo stesso per la tailnet IPv6 (`fd7a:115c:a1e0::/48`), che starebbe dentro
    fc00::/7: non è privata e conta per indirizzo intero, perché tutti i nodi di una tailnet hanno
    lo stesso /64 (slice 009, review).
- **Da provare dal vivo nella slice 1**, sulla macchina di prova e non sulla produzione: si
  registra quale intestazione arriva davvero, da IPv4 e da IPv6. Il limitatore non si dichiara
  chiuso senza questa prova.

### 1.7 Orologio unico Europe/Rome (JOB-01)

- `internal/clock` dà `Now()` e `Today()` nel fuso Europe/Rome. Il fuso viene dai dati
  `time/tzdata` incorporati nel binario, quindi non dipende dal fuso del sistema.
- Nessun altro pacchetto chiama `time.Now()`: un test sul codice lo vieta. Nei test l'orologio
  è finto e si sposta a mano (giorni di chiusura, cambio dell'ora, fine anno).
- Le eccezioni dichiarate dello standalone si copiano come sono. Esempio: la scadenza dei token
  `/w/` alle 23:59:59.999999 **UTC** (VEN-25).

### 1.8 Sidecar dell'IA

- `internal/sidecar` avvia `llama-server` (e, se installata, la trascrizione) come processi
  figli su `127.0.0.1` con una porta fissa **fuori dall'intervallo effimero** del sistema (per esempio 27301:
  sopra 1024, sotto 32768). Controlla `/health` e lo riavvia con attese
  crescenti se cade. GestRip resta in piedi anche se il sidecar non parte.
- **Ricetta fissa dell'estrazione (slice 203, D-206):** nel file dell'apparecchio solo il nome del modello (una voce del
  catalogo dentro il binario, §1.9), il percorso di `llama-server` (file regolare eseguibile; un collegamento va bene) e
  la porta. Gli argomenti li compone GestRip, quelli provati sul banco della 112: `-m <modello> --host 127.0.0.1
  --port N --device none -ngl 0 -t 4 -c 2048 -np 1 --jinja --reasoning off -n 256 --cache-ram 0`, ambiente con solo
  `CUDA_VISIBLE_DEVICES=` vuoto. Prima di ogni avvio il modello si verifica (dimensione e SHA-256 del catalogo; il
  ricordo della verifica sta solo in memoria): con un modello assente o diverso llama-server non parte e si riprova.
  `-t 4` si rivede con le misure della 207.
- **Limiti di memoria (per l'installer, T5.4):** il sidecar sta nell'unità systemd di gestrip; proposta `MemoryMax=5G`
  e `MemorySwapMax=0` (llama-server 1,13 GB col modello da 0.8B, due figli delle foto da circa 1540 MiB ciascuno con i
  dati dell'avvio, gestrip qualche decina di MB: circa 4,3 GiB nel caso peggiore, margine circa 15%), da rivedere con la
  207; `OOMPolicy=continue` (decisione D-206: GestRip resta su anche se un figlio è ucciso per memoria); la ricetta
  dell'estrazione l'installer non la scrive prima della 205 (catalogo vuoto). Il calcolo è in SVILUPPO, «Limiti di
  memoria del servizio per l'installer».
- L'estrazione dei campi parla l'API compatibile OpenAI: `temperature 0`, timeout 90 s. Il
  titolare può indicare un server esterno (tema G). Il codice Go fa le regole deterministiche:
  date relative, telefono, nome, validazione JSON e un nuovo tentativo (deviazioni D-18, D-19 e D-20,
  approvate il 30/10/2026).
- Interfaccia `Transcriber` con due motori: Parakeet su CPU con 4 thread, scelto con riserva il
  02/11/2026 (decisione 3, §7.1), e whisper.cpp su Vulkan come alternativa da riprovare.
  **Lacuna trovata:** il browser registra in webm, ogg o mp4, mentre whisper.cpp e
  sherpa-onnx vogliono audio PCM. Proposta: il browser registra direttamente WAV mono a
  16 kHz (AudioWorklet), così non serve ffmpeg. Alternativa: ffmpeg come sidecar in più.
- La trascrizione **aggiunge mezzo secondo di silenzio prima e dopo l'audio** prima di passarlo al
  motore. Misurato il 03/11/2026: con Parakeet gli errori scendono dal 32,1% al 28,3% sulle clip vere
  e dal 5,8% al 4,4% sui testi letti (decisione 3, §7.1).
- Nei test i sidecar sono finti (server HTTP di prova). Le prove con i modelli veri girano con
  `-ngl 0` (solo CPU) e sotto `systemd-run` con limiti, su porte sotto 32768 (fuori dall'intervallo effimero, slice
  203), senza mai usare i
  modelli o le porte di gestrip-switch, gestrip-e2b, llama-text e llama-embed.

### 1.9 Dove stanno i file sull'apparecchio

```
/var/lib/gestrip/           (dentro il volume LUKS; all'avvio si controlla che lo sia)
  gestrip.db                database
  media/                    foto, firme, PDF, logo (indirizzo SHA-256, permessi 0400)
  cache/thumbnails/         miniature, fuori dal backup
  secrets/                  segreto Flask, segreto dello standalone, chiave privata dei backup
                            age (D-113: serve a verificare ogni backup; mai dentro l'archivio,
                            copia su carta), segreti dell'apparecchio (0600)
/opt/gestrip/releases/<v>/  binari e sidecar per versione; `current` punta a quella attiva
/var/lib/gestrip-models/    modelli GGUF verificati per SHA-256 (fuori dal backup)
/etc/gestrip/apparecchio.conf  configurazione della macchina, scritta dall'installer, fuori dal
                            backup: «indirizzo_interno = https://…:8443» (slice 011b) e
                            «indirizzo_pubblico = https://…» (slice 031, link cliente /r/) e
                            «backup_chiavetta = /media/…» (slice 124, il punto di montaggio
                            della chiavetta dei backup notturni; lo sceglie l'installer, T5.4)
/etc/systemd/system/gestrip.service  il servizio di «gestrip serve» (installer, T5): il nome
                            «gestrip» è già nel messaggio della pagina utenti (slice 013b)
```

---

## 2. Tema H: scelte tecniche

Per ogni scelta indico 2 o 3 opzioni, i pro e i contro, la raccomandazione, la licenza, lo stato
di manutenzione al 30/10/2026 (ultimo aggiornamento su GitHub) e se serve CGO. Le scelte
segnate con ✅ sono state provate nel prototipo usa e getta, che è fuori dal repo.

### 2.1 PDF senza Chromium

**Documenti da fare** (misure dallo standalone):

| Documento | Formato |
|---|---|
| ricevuta | 80×297 mm |
| scheda | 100×230 mm |
| etichetta busta e foglio di consegna | 76×127 mm, margine 3 mm |
| report | A4, una pagina per busta, massimo 50 buste |
| etichette prenumerate | 16–200 mm, preset 57×32, QR di lato min(l,a)−4 mm |
| documento di garanzia | A4 con QR da 30 mm e fino a 6 foto |
| ricevuta di emergenza | A4 |
| riepilogo di emergenza | A4 |
| pacchetto di emergenza | il riepilogo con il CSV allegato in aggiornamento incrementale |

| Opzione | Pro | Contro | Licenza · manutenzione · CGO |
|---|---|---|---|
| **A. `signintech/gopdf` + un piccolo motore di impaginazione nostro** (righe, caselle con a capo, tabelle) + QR vettoriale `boombuler/barcode` | basso livello, controllo al millimetro; font TTF incorporati (€ e accenti); output con xref classica, utile per il pacchetto con CSV; ✅ etichetta 57×32 = 161,57×90,71 pt esatti, QR vettoriale | il motore delle caselle va scritto e testato (qualche centinaio di righe) | MIT · attivo (25/10/2026) · no CGO. QR: MIT · attivo (18/10/2026) |
| B. `johnfercher/maroto` v2 (griglia a righe e colonne sopra fpdf) | layout tabellare pronto | meno controllo sulle misure fini (etichette); dipende dal motore fpdf, il cui originale `go-pdf/fpdf` è archiviato | MIT · attivo · no CGO |
| C. `tdewolff/canvas` (grafica vettoriale con impaginazione del testo) | testo di ottima qualità, molte uscite | libreria grande, API meno stabile, più del necessario | MIT · attivo · no CGO |

**Raccomandazione: A.** Per i test si usa `pdfcpu` (Apache-2.0, attivo, no CGO) solo nei test:
estrae il testo e controlla dimensioni della pagina e allegati. Il pacchetto di emergenza si fa
come nello standalone: aggiornamento incrementale scritto a mano (`/Prev`, EmbeddedFile
`text/csv`), che rifiuta in modo chiuso ciò che non sa estendere.

Font proposto: **DejaVu Sans** (licenza Bitstream Vera, libera, già usata nell'immagine dello
standalone) o Noto Sans (OFL). Helvetica-Bold per il numero delle etichette è uno dei font
standard del PDF, quindi non va incorporato.

**Cosa conta come «uguale» nei PDF** (approvato il 30/10/2026, deviazione D-24):
- stesso formato della pagina;
- stesso testo estratto, normalizzato;
- stesso contenuto del QR;
- stesse posizioni chiave entro ±0,5 mm dove la misura è una regola (le etichette).

Non contano i byte né la resa grafica fine di Chromium.

### 2.2 Foto e miniature senza Python

Regole da rispettare, dallo standalone:
- **Ingresso:** JPEG, PNG o WebP a fotogramma singolo, al massimo 25 MiB e 60 MP.
- **Normalizzazione:** rotazione secondo l'EXIF, poi via EXIF, GPS e ICC; lato lungo massimo
  4096; JPEG qualità 90; uscita massima 16 MiB.
- **Miniatura:** WebP dentro un riquadro di 400 px, qualità 70.
- **Conservazione:** compressione a 1280 px nello stesso formato (JPEG q80, PNG, WebP q80).
- **Limiti di esecuzione:** 512 MiB di memoria e 8–10 s di tempo.

| Opzione | Pro | Contro | Licenza · manutenzione · CGO |
|---|---|---|---|
| **A. Libreria standard Go** (JPEG, PNG) + `golang.org/x/image` (decodifica WebP, ridimensionamento CatmullRom) + `gen2brain/webp` per **scrivere** WebP (libwebp trasformato in Go puro), compilato con `-tags nodynamic` | ✅ provato: binario statico, miniatura 400 px in circa 3 KB; legge anche l'orientamento EXIF; WebP con perdita come oggi | binario più grande; più lento di libwebp nativo (0,14 s per miniatura nel prototipo, accettabile) | MIT (libwebp BSD-3 dentro) · attivo (15/08/2026) · no CGO con `nodynamic` |
| B. Come A, ma WebP **senza perdita** con `HugoSmits86/nativewebp` | Go puro e semplice | miniature molto più pesanti; formato diverso da oggi | MIT · attivo · no CGO |
| C. Miniature JPEG invece di WebP | solo libreria standard | è una **deviazione** (cambia il tipo servito) e servirebbe una riga D | — |

**Raccomandazione: A.** Le misure di memoria contano: una foto da 60 MP decodificata occupa
circa 240 MB. La conversione gira quindi in un **processo figlio** dello stesso binario
(`gestrip image-worker`) con limite di memoria e di tempo, come gli script Python di oggi. Se
una foto malevola fa esplodere la memoria, cade il figlio, non il negozio.

La libreria standard non ha l'opzione `optimize` di Pillow né il trucco `draft()` per i JPEG
enormi. Cambiano un po' le dimensioni in byte, non il comportamento: va scritto nei test.

`chai2010/webp` è scartata perché richiede CGO.

### 2.3 Stampa CUPS dietro l'interfaccia `Printer`

```go
type Printer interface {
    List(ctx) ([]Queue, error)                  // code CUPS disponibili
    Print(ctx, queue string, pdf []byte, opt Options) (JobID, error)  // un solo lavoro
}
```

| Opzione | Pro | Contro | Licenza · CGO |
|---|---|---|---|
| **A. Comandi `lp`, `lpstat -e`, `lpoptions -p X -l` lanciati con `LC_ALL=C`** | come `stampa-etichette` oggi; l'uscita in inglese fisso risolve il problema italiano o inglese; «a buon fine» = `lp` esce con 0 e risponde `request id is …` | dipende dal pacchetto `cups-client` sull'apparecchio (va comunque installato) | nessuna dipendenza Go |
| B. Protocollo IPP diretto verso `localhost:631` (`phin1x/go-ipp`) | niente comandi esterni, stato del lavoro più ricco | più codice e più casi; driver ed eccezioni meno collaudati | Apache-2.0 · attivo · no CGO |

**Raccomandazione: A**, con la stampante finta per i test e una prova vera sulla MUNBYN
ITPP130 a fine slice etichette.
- `PageSize=Custom.<w>x<h>` si calcola dai millimetri, mai scritto fisso.
- Le altre opzioni (`MediaTracking=Gap`, `Darkness=8`) si configurano per stampante.
- Un solo `lp` per tutto il gruppo (D-08, D-09). Il contatore si salva nella stessa transazione
  dell'audit, solo se `lp` ha accettato il lavoro. Con il solo PDF il contatore si salva alla
  generazione, come lo standalone (D-08 cambiata da Stefano il 04/11/2026: niente domanda «Etichette
  stampate correttamente?»; un buco nella numerazione non fa danni, un doppione sì).

### 2.4 Firme Flask (HMAC) per i link vecchi

Questa scelta non ha alternative serie: si usa la libreria standard (`crypto/hmac`,
`crypto/sha256`, `crypto/subtle`).

**Algoritmo, letto dallo standalone:**
- HMAC-SHA256 con il segreto Flask, in esadecimale minuscolo;
- messaggio = parti unite con `:` più la scadenza;
- `stato:<busta>:<exp>`, troncato a 32 caratteri, nel parametro `t`;
- foto `<slug>:<file>:<exp>` nel parametro `sig`; il Go **firma** di nuovo con validità
  1 ora, perché la pagina `/stato` le serve ancora;
- `garanzia:<id>:<exp>` e `vendite/<id>:<file>:<exp>`;
- `artigiano:<busta>:<exp>`, troncato a 16, nella forma `t=<exp>.<16hex>`;
- `exp` fatto solo di cifre, normalizzato; valido se `exp ≥ adesso`.

**Regole sul file del segreto:**
- file regolare, non un link, permessi 0600, da 16 a 4096 byte;
- senza il segreto si rifiuta tutto;
- si confronta a tempo costante;
- il segreto non finisce mai nei log;
- va nel backup cifrato.

**Test:** i vettori sintetici dello standalone (`synthetic-legacy-secret`, exp 2000000000),
per esempio `garanzia:4711` → `be1ef8346aa9e1af8b075773dfe98b1a`.

I link `Phoenix.Token` non si accettano (D-02). Il Go riconosce però la loro forma: un vecchio
link di disattivazione apre la pagina di ripiego («scrivi la tua email»), un vecchio link di
conferma (valido 48 ore) risponde 410 «Link non valido o scaduto», che dice di chiedere un link
nuovo con «Reinvia conferma» (slice 070).

### 2.5 Backup a caldo, cifratura age, registro dei backup verificati

| Parte | Opzioni | Raccomandazione |
|---|---|---|
| Copia del database a caldo | A. `VACUUM INTO` (✅ provato: copia coerente con l'app accesa, integrità `ok`); B. API di backup online di SQLite tramite il driver; C. fermare l'app (lo fa oggi, 2-6 minuti) | **A**: un'istruzione SQL, copia già compattata. C è esclusa da D-10 |
| Cifratura | A. libreria `filippo.io/age` dentro il binario; B. comando `age` esterno | **A**: BSD-3, attiva (29/08/2026), no CGO, stesso formato del comando `age`, quindi si decifra anche a mano |
| Contenuto | tar con database, media, impostazioni, segreti (compreso il segreto Flask, D-10) e `inventory.json` con gli SHA-256 | come lo standalone, più i segreti |
| Verifica | decifra in flusso (il tar non tocca il disco), rifiuta percorsi, link, duplicati, voci inattese o mancanti, controlla ogni SHA-256, estrae il database in una cartella temporanea del volume dei dati, `PRAGMA integrity_check` completo, conteggi per tabella uguali a `snapshot.json` | **a ogni backup**, più severa dello standalone (D-113, slice 121): il backup è «riuscito» solo dopo |
| Registro dei backup verificati (D-11) | tabella `verifiche_backup` (migrazione 0021, slice 122; qui prima `backup_verifications`, in italiano come le altre tabelle): ora di cattura e di verifica, archivio, impronta, byte, destinazione, conteggi, esito; `db.BackupVerificatoDopo` fallisce chiusa (ultima verifica riuscita **sulla chiavetta**, risposta F: la cartella e l'SFTP non sbloccano; archivio presente con lo stesso SHA-256) | sblocca il cestino definitivo e la pulizia delle foto solo con un backup verificato **dopo** il cestinamento; dal primo dopo un import ripartono conservazione dell'audit, coda dei media e scadenza dei dettati |
| Destinazioni | chiavetta USB sempre inserita; remoto: A. SFTP (`golang.org/x/crypto/ssh`, Go puro); B. S3 compatibile; C. WebDAV | **USB + SFTP nella v1** (deciso il 30/10/2026; prova su una Storage Box come quella dello standalone, dettagli alla T5.2), S3 più avanti se un collega lo chiede. Chiavetta (slice 123): `gestrip backup -chiavetta DIR`, solo un punto di montaggio di un dispositivo `/dev/…` diverso dal disco dei dati, scrivibile; solo lì si registra «chiavetta». Copia remota SFTP (slice 128, `golang.org/x/crypto/ssh` e `github.com/pkg/sftp`): dopo la chiavetta, nello stesso giro; configurazione `backup.remoto` (host, porta, utente, cartella, impronta del server fissata da `gestrip backup-remoto` solo se riscritta uguale, mai accettata in silenzio), chiave ed25519 dell'apparecchio in `secrets/chiave_sftp` (entra nell'archivio); caricamento in `.pending`, SHA-256 dei byte mandati e dimensione controllati, rinomina che non sovrascrive; riga `sftp` nel registro (non sblocca), rotazione 7 + 4 solo nella sua cartella e solo archivi con una riga `sftp`; storico in `copie_remote` (migrazione 0024); un fallimento è «avviso» (il backup sulla chiavetta resta) e accende `remoto` nel banner e negli avvisi |
| Calendario | ogni notte fuori dall'orario di negozio; 7 giornalieri e 4 settimanali; allarme oltre 26 ore; prova di ripristino settimanale (D-15) | come deciso nel tema E. La rotazione 7 + 4 la fa il Go (D-114, slice 123): sulla chiavetta, solo dopo la verifica e la riga «chiavetta» del nuovo archivio, solo archivi che il registro conosce. Backup notturno dentro `serve` (slice 124, D-115): ogni giorno anche di chiusura, alle 02:30 del negozio se il titolare non la cambia nella pagina Backup (`backup.ora`, slice 133b), recupero 10 minuti dopo l'avvio, al più 3 tentativi per turno, mai due backup insieme (lucchetto `<dati>/.lucchetto-backup`, anche con il comando), storico in `esecuzioni_backup` (migrazione 0022), «Esegui adesso» del titolare; spento con `-senza-lavori-automatici`. Prova di ripristino settimanale (slice 125, risposta G): nel lavoro notturno, dopo il backup del turno della domenica (recupero al primo giro utile della settimana), sull'ultimo backup verificato sulla chiavetta, verifica completa della 121, fallisce se l'archivio ha più di 8 giorni; esito in `prove_ripristino` (migrazione 0023), `gestrip prova-backup` a mano. Media rovinati (D-116) annotati in `verifiche_backup`, senza far fallire. Allarme (slice 126, risposta H): banner rosso solo per il titolare sulle pagine interne (non configurato, chiavetta, ultimo backup fallito, ultimo buono oltre 26 ore, orologio nel futuro, prova fallita o mancante da 8 giorni, media rovinati), spento con `-senza-lavori-automatici`; pagina Impostazioni → Backup con «Esegui adesso» e, dalla 133b, l'ora del backup. Avvisi al negozio (slice 127, risposta H, D-16): su email e Telegram solo se attivi, un messaggio quando nasce un problema (per codice), un promemoria al giorno alle 09:00 del negozio finché resta, uno quando si risolve; stato in `backup.avvisi` scritto con le righe della coda; spenti con `-senza-lavori-automatici` |

**Media grandi:** con molte foto, un tar completo ogni notte può pesare diversi GB.

Si parte con archivi completi, che sono più semplici e si ripristinano da soli. Le dimensioni
vere si misurano sulla copia dei dati nella slice 2. Se servono, si passa a «completo
settimanale più solo i file nuovi»: i media sono già a indirizzo SHA-256, quindi un incrementale
è semplice da verificare.

### 2.6 Aggiornamenti firmati e ritorno indietro

| Opzione | Pro | Contro |
|---|---|---|
| **A. Cartelle per versione** (`/opt/gestrip/releases/<v>`) + collegamento `current` + servizio systemd + comando `gestrip aggiorna` (nel piano di allora `gestrip update`) | ritorno indietro = rimettere il collegamento; facile da spiegare e da provare; lo stesso pacchetto vale da internet e da chiavetta USB | il controllo d'avvio e il giornale (OPS-22) vanno scritti |
| B. Pacchetti `.deb` da un repository apt firmato | strumenti standard di Ubuntu | apt non torna indietro da solo; serve gestire un repository |
| C. Sostituzione del binario sul posto (`minio/selfupdate`) | pochissimo codice | non copre sidecar e modelli; ritorno indietro debole |

**Raccomandazione: A.**
- **Manifest:** JSON con versione, canale (beta o stabile), file e SHA-256, firmato con
  minisign (ed25519). La chiave pubblica sta nel binario. Libreria `aead.dev/minisign` (MIT) o
  `jedisct1/go-minisign` (MIT, più aggiornata): si sceglie alla slice.
- **Applicazione:** solo fuori dall'orario di negozio.
  1. Backup a caldo.
  2. Si scrive il giornale `transaction.json` con fsync, che resiste a un blackout (nel Go: `giornale.json` nella
     cartella dei dati, slice 210, D-207).
  3. Si sposta il collegamento e si riavvia.
  4. `/healthz` deve rispondere `ok` entro un tempo fissato, altrimenti si torna indietro da
     soli.
- **Migrazioni:** vanno solo avanti. Tornare a una versione precedente dopo una migrazione vuol
  dire anche ripristinare il backup fatto prima dell'aggiornamento. Per questo la procedura
  guidata (D-13) mostra cosa si perde, fa prima un backup dello stato attuale e chiede una
  parola di conferma. Resta anche il comando da console.

**Com'è fatta nel Go (T5.3, slice 208–216b, 223 e console del giornale; dettagli in `docs/SVILUPPO.md`, dalla sezione
«Giornale delle operazioni» in poi; testo per chi usa GestRip nel capitolo 15 del manuale):**
- **Pacchetto firmato** (208, 209): cartella con `manifest.json` e firma minisign (`aead.dev/minisign`), versione semver
  con `-beta.N`, canale `stabile`/`beta`; mai una versione uguale o più vecchia, né più vecchia del massimo già
  installato; una macchina stabile non accetta beta. `gestrip versione`, `gestrip verifica-pacchetto` e lo strumento
  `pacchetto` per chi prepara le versioni. La chiave pubblica vera non è ancora nel binario: oggi ogni pacchetto si
  rifiuta.
- **Giornale delle operazioni** (210): `giornale.json` con lucchetto nella cartella dei dati; un'operazione interrotta o
  fallita senza ritorno pulito ferma `serve` finché il tecnico non usa `gestrip giornale stato` / `risolvi`. I comandi
  della console rifiutano root, un'operazione in corso, il giornale fermo e un `-db` collegamento (console, 223).
- **`gestrip aggiorna CARTELLA`** (211a–211c) al posto di `gestrip update`: come utente del servizio, solo a negozio
  chiuso con il margine prima dell'apertura (215a), backup verificato sulla chiavetta, poi la richiesta all'**aiutante
  dello scambio** (`gestrip scambio`, root, avviato da systemd), che installa in `releases/<v>`, sposta `current`,
  riavvia e controlla `/healthz`.
- **Ritorno automatico** (212): se la nuova non risponde, l'aiutante rimette la versione di prima con il database di
  prima; le scritture della nuova restano in `gestrip.db.dopo-…`.
- **Aggiornamenti da internet** (213): controllo una volta al giorno sul canale, download e verifica, banner per il
  titolare; niente installazione da sola.
- **Prenotazioni notturne** (213b, 215b): «Aggiorna stanotte» e «Torna indietro stanotte» dalle pagine del titolare,
  eseguite alle 23:00 da `gestrip notte` (timer), una per notte, annullabili, con decadenza.
- **Torna indietro** (214, 214b, 215a, 215b): `gestrip torna-indietro -conferma …` dalla console e la procedura guidata
  della D-13 nella pagina «Torna alla versione di prima» (cosa si perde, backup prima, parola di conferma); quello
  scritto dopo va in `messi-da-parte/`; se la versione di prima non parte, **rientro automatico** in quella di adesso.
  Le regole su quando si torna indietro (S-a) e sulla parola (S-d) sono ancora provvisorie (D-231, D-232).
- **Pulizia** (216a) e **pagina «Aggiornamenti»** (216b): ultime 3 versioni e 3 copie, dati messi da parte 90 giorni con
  avviso.

---

## 3. Slice ordinate

Le slice sono piccole e verticali, come nello standalone (vedi 9). Qui sotto ci sono le
**tappe**: ognuna si spezza in più slice da una sessione. Gli ID tra parentesi sono le voci
dell'inventario che la tappa chiude. Ho tenuto l'ordine proposto da Stefano. Ho cambiato una
cosa sola: l'import parte presto ma **cresce con le aree** (vedi T2).

Legenda del rischio: 🟢 basso · 🟡 medio · 🔴 alto.

### T0 — Banco e strumenti (prima di tutto, piccola)
- **Obiettivo:** CI locale, script di copertura dell'inventario (sezione 5), scheletro del banco
  a scatola chiusa con un primo scenario banale (`/healthz`).
- **Voci:** nessuna, è infrastruttura.
- **Test:** lo script di copertura legge le 353 voci dell'inventario e trova gli ID nei test.
- **Prova a scatola chiusa:** `/healthz` risponde sia sullo standalone isolato sia sul Go.
- **Rischio:** 🟢.

### T1 — Scheletro
- **Obiettivo:**
  - binario, configurazione, le due facce con elenchi di rotte separati;
  - SQLite e migrazioni, orologio unico;
  - login e ruoli, sessioni e «chiudi tutte», CSRF, intestazioni di sicurezza;
  - limitatore e indirizzo del cliente, audit, `/healthz`;
  - configurazione guidata del primo titolare su database vuoto.
- **Voci:** ACC-01…05, ACC-15, ACC-16 (sostituita dalla procedura guidata), ACC-17…20,
  CLI-21 (parte limitatore), ADM-01, ADM-08 (parte guscio PWA), ADM-16, ADM-17 (D-14),
  ADM-20, ADM-22, JOB-01, OPS-12 (controllo del volume cifrato), OPS-13.
- **Test:**
  - password PBKDF2 compatibili con gli hash dello standalone (vettore sintetico);
  - rifiuto degli hash sotto 600.000 iterazioni;
  - tabella dei permessi di ACC-05;
  - parametri del limitatore (10/15 min, 30/min, 5 e 20 sul login, blocco di 15 minuti);
  - 404 di blocco identico al 404 normale (D-05);
  - orologio finto;
  - divieto di `time.Now()` fuori da `internal/clock`.
- **Prova a scatola chiusa:** login giusto e sbagliato, ruoli, blocco dopo N tentativi,
  intestazioni.
- **Prova dal vivo:** indirizzo vero dietro Funnel (1.6) e porta interna 8443, su una macchina di
  prova con un account Tailscale di prova, **mai la produzione**. Nella stessa prova: quale `Host`
  arriva da `tailscale serve` e da Funnel (con `127.0.0.1` il Go non manderebbe HSTS, slice 006) e
  cosa succede a un percorso con `%zz`.
- **Rischio:** 🟡 (Funnel e porte da verificare).

### T2 — Import, primo giro, e poi a ogni area
- **Deciso (Stefano, 30/10/2026, slice 018):** la riga 1 di `oreficerie` la porta l'import (su un'installazione nuova la crea la slice delle oreficerie); `legacy_import_mappings` e `legacy_import_captures` si tengono come dati; la riconciliazione non conta acconti (lo schema dello standalone non li ha); dopo un import la conservazione dell'audit non cancella finché non c'è un backup verificato.
- **Obiettivo:** `gestrip import` dal SQLite in chiaro dello standalone. Lo schema Go di
  **tutte** le tabelle si scrive subito, perché l'import deve rifiutare una tabella sconosciuta
  (OPS-01…05). La logica delle aree arriva dopo.
  - Il primo giro porta utenti, impostazioni e audit, più le altre tabelle «come dati», con
    riconciliazione completa: conteggi, totali, media mancanti o in più, righe scartate con il
    motivo, verdetto. Se qualcosa non torna, non attiva nulla.
  - A ogni tappa successiva l'import di quell'area si arricchisce (token, timbri, impostazioni)
    e il banco lo controlla.
- **Voci:** OPS-01…05, OPS-07, OPS-10 (sostituita da `gestrip import`), OPS-29, OPS-02 (D-03,
  canali spenti), JOB-08 (`jobs.overdue.silenced_history`), CLI-22 (token in chiaro e hash).
  OPS-06: **no** nel Go (deciso il 30/10/2026).
- **Regole dei dati utenti** (dalla 008a e da Stefano, 30/10/2026):
  - un'email con maiuscole o spazi ai lati si **normalizza** (minuscolo, spazi tolti) e si
    **segnala nel report**, senza fermare l'import. Se due account attivi diventano uguali dopo la
    normalizzazione, il report lo dice e serve una scelta;
  - `owner` e `staff` diventano `titolare` e `dipendente`;
  - gli istanti si traducono nella forma fissa `db.FormatoIstante`;
  - `sqlite_sequence` di `utenti` va a max(seq dello standalone, max id), così un id non si riusa
    mai.
- **Test:**
  - import di un database sintetico con la struttura dello standalone, con riconciliazione a
    zero differenze;
  - secondo import identico al primo;
  - database corrotto o incompleto che fallisce senza attivare nulla;
  - tabella sconosciuta che blocca l'import.
- **Prova su una copia dei dati veri:** su **pc-fisso, dentro un tmpfs** (disco in RAM), così il
  database decifrato e le foto (circa 4 GB) non toccano mai il disco, che su pc-fisso non è cifrato
  (deciso il 30/10/2026). Prima si controlla la RAM libera. La copia la preparo io **solo con l'ok
  esplicito di Stefano, nel momento che dice lui**; la decifratura con `sqlcipher` si fa su una
  copia, il tmpfs si smonta alla fine. Nel repo vanno solo il report anonimo (conteggi)
  e i casi che fanno emergere, trasformati in dati inventati.
  **Decisioni di Stefano del 31/10/2026:** la prova si fa prima della T4, in due passi: prima il
  piano (`docs/prova-dati-veri.md`), poi la prova con il suo ok. Dopo la prova: T4.1 → T4.3 →
  T4.4 → T4.2, con il livello browser del banco alla prima funzione con JavaScript, poi ci si
  ferma per l'ordine del resto. Il repo resta privato fino a un nuovo controllo della history e
  al suo ok.
- **Rischio:** 🔴 (dati veri, casi inattesi). Proprio per questo va fatto presto.

### T3 — Banco a scatola chiusa, prima versione
- **Obiettivo:** il banco della sezione 4 gira su standalone isolato e Go con gli **stessi dati
  sintetici**, ottenuti con la catena «cattura Flask sintetica → standalone → import Go».
- **Voci:** nessuna voce di prodotto. Chiude invece le voci già fatte sul lato scatola chiusa.
- **Dove:** su pc-fisso (deciso il 30/10/2026), vedi 4.2.
- **Rischio:** 🟡 (istanza dello standalone isolata da tenere separata dalla produzione).

### T4 — Funzioni per aree
- **Da ricordare (Stefano, 30/10/2026):**
  - i moduli pubblici dei clienti avranno un test con `Origin: null` senza `Sec-Fetch-Site` (Safari vecchio): se serve, sulla faccia pubblica vale il solo token CSRF;
  - VEN-18 rifà i trigger di cancellazione delle vendite con l'eccezione del permesso (fatto: 159);
  - la slice dei canali in uscita (email, Telegram) scrive lo spegnimento di D-03 e il fermo della coda importata di D-27: l'import (022) porta chiavi e righe `queued` come sono, e il segno «database importato» è la riga di `import_standalone`;
  - i messaggi verdi che si chiudono da soli.

Ogni area è una serie di slice e alla fine di ogni area il banco deve essere verde. L'ordine
segue le dipendenze.

| Tappa | Obiettivo | Voci | Dipende da | Rischio |
|---|---|---|---|---|
| **T4.1 Nucleo della busta** | nuova busta da modulo, numerazione N/AA, clienti, oreficeria, artigiano, preventivo, consegna prevista, compro oro, QR incentivato, stati e transizioni, scheda e modifica, riapertura, cestino «vivo» | RIP-H-29…39, 41, 56; RIP-S-01, 02, 04…15, 18, 24 | T1 | 🟡 |
| **T4.2 Home e QR** | lista, ricerca, filtri, contatori, ordinamento, paginazione, galleria, pulsanti rapidi, 📌, ricerca per codice QR, pannello QR, lettore con la fotocamera (legge anche i QR a specchio, D-52); campo di ricerca unico con il 📷 (D-63, «Idee per l'interfaccia»); numero visibile e cercato = numero dell'etichetta «0045/26» (D-64); link «⧉ Schede PDF» e report senza `ids` dai filtri della home, con il 422 «Nessuna riparazione da stampare…» (completa RIP-S-46, slice 044). Codice e manuale della tappa finiti con la 059 (08/11/2026: slice 050–059, capitolo 06 del manuale con le schermate, D-78 e D-79 fatte); restano la grandezza della galleria (`galleria_dim`) nella pagina delle impostazioni (oggi vale quella importata, T4.15), il numero visibile nei messaggi e nella pagina di stato (T4.5–T4.7), i dubbi delle slice 056–059 per Stefano | RIP-H-01…16, 19, 20…28; RIP-S-46 (variante dai filtri) | T4.1, T4.4 | 🟢 |
| **T4.3 Foto e media** | archivio SHA-256, normalizzazione e miniature (tema H), visibilità per canale, caricamento in background, cache, pulizia | RIP-H-40; RIP-S-28…35, 57 | T4.1 | 🟡 |
| **T4.4 Stampe, etichette e firma** | motore PDF, ricevuta, scheda, etichetta 76×127, report con `ids=` (D-01; la variante dai filtri della home e RIP-H-19 con la T4.2), etichette 57×32 con contatore `max` e limite di 100 (buste prestampate: vedi «Idee future»), contatore salvato con il PDF come lo standalone o quando CUPS accetta il lavoro (D-08, cambiata il 04/11/2026: niente conferma «Etichette stampate correttamente?»), azzeramento del titolare e proposta del nuovo anno (D-22, D-66; slice 045 e 046), CUPS (slice 046), firma di consegna con il riquadro in JavaScript e il livello browser del banco (slice 047); alla fine la prima slice del manuale d'uso, su T4.3 e T4.4 («Manuale d'uso»). Codice della tappa finito con la 047 (04/11/2026); manuale di T4.3 e T4.4 con la 049 (05/11/2026); resta la prova sulla stampante vera (T5.5) | RIP-S-36…48 (RIP-S-46 parziale fino alla T4.2, RIP-S-44 finché una pagina non usa «Condividi / Stampa») | T4.1, T4.3 | 🟡 |
| **T4.5 Pagina cliente e link** | numero visibile = numero dell'etichetta «0045/26» (D-64); `/r/`, `/stato` con firme Flask e password brevi, preventivo approva/rifiuta e revoca, conversazione e aggiornamento automatico, foto pubbliche, `/m/` ritirato e `sw.js`, `/privacy`, anteprima cliente | CLI-01…07, 09…12, 15…28, 53, 54; RIP-S-19…25, 27 | T4.1, T4.3 | 🔴 (link già mandati) |
| **T4.6 WhatsApp, coda in uscita, email** | numero visibile = numero dell'etichetta «0045/26» (D-64); 9 testi `wa.me` con l'editor e il validatore dei segnaposto, coda durevole con tentativi, SMTP, iscrizione, conferma e disiscrizione con la pagina di ripiego (D-02), riquadro email solo con SMTP (D-16) | CLI-29…43, 51, 52; RIP-H-17; RIP-S-20, 21, 23; ADM-09, ADM-13 | T4.5 | 🟡 |
| **T4.7 Telegram** | numero visibile = numero dell'etichetta «0045/26» (D-64); collegamento del bot, long polling, risposte, avvisi, popup dopo il cambio di stato, pulizia | CLI-08, 13, 14, 44…50; RIP-H-18; ADM-10 | T4.6 | 🟡 |
| **T4.8 Artigiani** | anagrafica, consegne con etichette e stampa CUPS (D-09), storico e giri (tema H, ART-19), rientri, solleciti, pagina artigiano pubblica e link Flask | ART-01…26; RIP-H-24; RIP-S-16, 17 | T4.4, T4.5 | 🟡 |
| **T4.9 Oreficerie, lotti e lavori automatici** | anagrafiche, lotti e `/lotto`, pianificatore con orario di negozio (D-17) e canali spenti (D-16), ritardi, solleciti, briefing | ORE-01…16; JOB-02…11; ADM-02 | T4.6, T4.7, T4.8 | 🟡 |
| **T4.10 Dettato AI e stima** | estrazione dei campi, regole del codice, date relative (nuovo, banco di `consegna.py`), sidecar finto e vero, trascrizione facoltativa, raccolta dei dettati spenta di default (D-07), banco modello (cosa deve contenere: «T4.10, banco del modello e modello di estrazione»), stima dei tempi | RIP-H-42…52, 54, 55; RIP-S-03, 26; CLI-03; ADM-04, ADM-11, ADM-12 | T4.1 | 🔴 (deviazioni D-18…D-20 e D-25 nuove) |
| **T4.11 Cestino e conservazione** | cestino, ripristino, eliminazione definitiva legata al registro dei backup (D-11), conservazione delle foto | RIP-S-49…56; RIP-H-51; ADM-14, ADM-15 | T4.3, T5.2 (registro backup); l'import salva il numero di busta di prima della D-77 (Stefano, 10/11/2026: un vecchio link «0046/26» non deve mai aprire un'altra busta) | 🔴 (cancellazioni irreversibili) |
| **T4.12 Vendite con garanzia** | registro delle vendite, bozza ed emissione `V-AAAA-NNNN`, revisioni sigillate e revocabili, PDF col QR, cestino delle vendite, chiusura e riapertura | VEN-01…20, 32, 33 (32 e 33 fatto: 160, con il controllo che nessuna riga delle vendite resti senza rotta nella tabella dei permessi, tranne la D-152; le azioni pubbliche dell'audit di VEN-32 restano alla T4.13; `shop_profile.updated` della lista di VEN-32 è coperto da ADM-02); VEN-26 (parte interna, 155) | T4.3, T4.4, ADM-02 | 🟡 |
| **T4.13 Garanzie pubbliche** | `/w/`, `/w/current`, foto, `/g/` Flask, rifiuto unico; la /w/ deve escludere le vendite nel cestino (D-138); un vecchio QR Flask che arriva a una vendita eliminata deve dare 404 (i vecchi QR cercano la vendita per `vendite.id_flask`, il `legacy_id` dello standalone, non passano da `corrispondenze_import_flask`: lo prova un test); le righe d'audit delle letture pubbliche (`sale.public_viewed`, `public_access_denied`, `legacy_public_viewed`, `legacy_public_denied`, `public_photo_viewed`, `public_photo_denied`: la parte pubblica di VEN-32, chiusa per il resto nella 160; `sale.legacy_linked` dello standalone a go-baseline non lo scrive nessuno) | VEN-21…31 (VEN-23 fatto: 161; VEN-22 fatto: 162; VEN-21 fatto: 161–163, con la griglia delle foto della 163; VEN-24 e VEN-25 fatti: 163 (foto `/w/…/photos/N` e `/w/…/current/photos/N` con D-100 e D-122 estese; scadenza chiusa su pagina, corrente e foto, il PDF dalla 157); VEN-27 per `/w/`, `/w/…/current` e le loro foto fatto: 161–163, il resto con `/g/`; VEN-26: effetto pubblico della revoca su `/w/` e `/w/…/current` fatto: 162, restano il vecchio QR `/g/` (164) e il testo dell'avviso (167, D-159); la parte interna è chiusa nella T4.12, slice 155); OPS-27 | T4.12 | 🔴 (QR già nei pacchi; decisione aperta 10) |
| **T4.14 Registro di emergenza** | eventi, righe, storni, scorporo IVA, numerazione, ricevute, riepilogo, CSV e pacchetto PDF | EME-01…23 | T4.1, T4.4 | 🔴 (regole fiscali da copiare esatte) |
| **T4.15 Amministrazione** | utenti e inviti (sulla faccia interna), reset con il comando locale (D-04), logo e colori, PWA, testi, impostazioni (il profilo del negozio, ADM-02, è chiuso nella slice 087 della T4.9) | ACC-06…14; ADM-03, 05…07, 23 | T1 | 🟢 |

### T5 — Apparecchio
- **Deciso (Stefano, 10/11/2026):** prima del cutover l'informativa `/privacy` si riscrive tutta con un testo deciso da Stefano (oggi è quella dello standalone, che parla di «server in Germania», falso col Go in negozio; slice 065).
- **Da ricordare (slice 023):** `gestrip import` scrive database e media (0400) con l'utente che lo lancia: sull'apparecchio l'import gira come l'utente del servizio, e l'installer lo fissa.
- **Deciso (Stefano, 30/10/2026):** il servizio systemd si chiama `gestrip` (`sudo systemctl restart gestrip`, già nel messaggio della pagina utenti) e ha anche `LimitCORE=0` e `UMask=0077`; l'installer usa ext4 su LUKS2.
- **Da misurare (Stefano, 01/11/2026, domande 10 e 13 della T4.3):** la RAM sull'apparecchio con
  2 processi delle immagini insieme, ciascuno con la memoria dell'avvio più 1440 MiB, accanto al
  servizio e ai modelli. Se non ci sta, si abbassa il limite con una D-xx.
- **Da misurare, obbligatorio (Stefano, 01/11/2026):** la CPU usata dal processo delle immagini
  con le foto più grandi che lo standalone accetta (le foto di `TestLavoratoreFotoCheLoStandaloneAccetta`),
  una alla volta e due insieme, sull'apparecchio. Limite di produzione 8 s di CPU (come lo
  standalone): se una foto accettata dallo standalone lo supera, si riapre la domanda 6 della 037c
  e il limite si cambia con una D-xx.
- **T5.1 Sidecar e modelli:**
  - supervisore;
  - download con SHA-256 e ripresa;
  - `THIRD_PARTY_NOTICES` (fatto nella 206: si genera con `go run ./tools/notices`, il test di `tools/notices`
    controlla moduli linkati, file incorporati e catalogo);
  - verifica di un modello candidato sul banco dei dettati.
- **T5.2 Backup:**
  - backup a caldo cifrato e verificato, su USB e SFTP;
  - registro dei backup verificati, allarme, prova settimanale e prova mensile della copia remota (129c);
  - ripristino isolato fino alla conferma (D-10, D-11, D-12, D-15).
  - Voci: OPS-16…19, OPS-28.
  - Questa parte va anticipata prima di T4.11, perché il cestino definitivo ne dipende.
- **T5.3 Aggiornamenti e ritorno indietro:** manifest minisign, canali, pacchetto USB, ritorno
  automatico e procedura guidata (D-13), fatti nel Go come `gestrip aggiorna`, aiutante dello scambio, giornale delle
  operazioni, ritorno e rientro automatici, `gestrip torna-indietro` e pagina «Torna alla versione di prima»,
  prenotazioni notturne (2.6, «Com'è fatta nel Go»; manuale nel capitolo 15, slice 218a). Voci: OPS-20…23.
  - **T5.3 fatta, compresa la 217** (prova vera sulla VM di prova, finita il 28/12/2026: `docs/slices/217b-fine-prova-aggiornamenti.md`).
    OPS-22 è chiusa (211c); OPS-20 e OPS-21, che aspettavano la 217, sono chiuse nella copertura con la slice 293; OPS-23 resta parziale fino alla
    chiave di firma vera (D-232). Restano le voci 56, 66 e 102 di `domande-aperte.md`.
- **T5.4 Installer:**
  - **PC tipo degli altri negozi e macchina virtuale (29/12/2026, D-278, D-282 e D-283).** Il mini PC dedicato non è più l'unica strada: la
    configurazione di riferimento per gli altri orefici è il PC che hanno già.
    - **PC tipo:** Windows 10 o 11 con 16 GB di memoria, usato tutti i giorni, spento ogni sera, usato anche per altro. Sistema e memoria
      sono un'ipotesi di Stefano, e anche che si usi per altro è un'ipotesi di lavoro; le prime risposte dei negozi, ancora poche, dicono
      Windows 11 e spento ogni sera, e niente sulla memoria. Windows 10: il supporto normale è finito nel 2025 e gli aggiornamenti estesi
      per privati non valgono per uso commerciale. Testo approvato da Stefano per la guida, da usare quando si scriverà (D-282):
      «Consigliato Windows 11 con 16 GB. Con Windows 10 può funzionare, ma il PC non riceve più i normali aggiornamenti di sicurezza».
      Con 8 GB: da vedere nella prova, non promesso.
    - **Come ci gira GestRip:** in una macchina virtuale Linux, che si accende e si spegne con il negozio. Un programma Windows nativo è
      escluso, anche come ripiego (D-283). Per gli altri negozi le strade sono due: la macchina virtuale sul PC che hanno già, o un mini PC
      dedicato comprato da loro.
    - **Conseguenze:** all'accensione si recuperano il backup e le code saltati a PC spento; l'aggiornamento delle 23:00 lì non partirebbe
      mai, quindi serve un pulsante «aggiorna e poi spegni» oppure l'aggiornamento all'accensione (da scegliere); la password del disco si
      scrive a ogni accensione (D-278).
    - **Perché non Docker:** su Windows usa comunque una macchina Linux sotto, quindi non toglie un pezzo; chiede Docker Desktop; da solo non
      cifra il disco con una password; aggiornamenti e ritorno indietro, fatti per systemd, sarebbero in buona parte da rifare.
    - **Ordine (D-302, 31/12/2026):** solo per il primo negozio la prova della macchina virtuale viene **prima** del passaggio, con la password del
      disco scritta a ogni accensione e una chiavetta dei backup da 128 GB o più sempre inserita. Per gli altri negozi niente cambia: prima il
      passaggio nel primo negozio, poi una prova piccola da approvare a parte, e fino ad allora la T5.4 resta in pausa. Fa eccezione il
      montaggio fisso della chiavetta, fatto con la slice 230 (`deploy/chiavetta.sh`, D-303). Le parti 6.3 e 6.4 (mini PC, costi) si rivedono dopo quella prova.
  - la guida d'installazione è a prova di principiante, con le schermate di ogni passaggio generate
    in automatico dall'installer (come il video demo), così non invecchiano; va provata da qualcuno
    che non ha mai installato niente;
  - chiavetta o immagine, LUKS2 e TPM2, chiave di recupero e foglio da stampare;
  - ri-registrazione del TPM dopo gli aggiornamenti del kernel;
  - Tailscale serve e Funnel, servizio systemd, NUT e UPS.
  - Voci: OPS-14, OPS-15, OPS-25, OPS-26.
  - **Rischio 🔴.** Si prova solo su macchine di prova (pc-fiacco, N150, UDOO), mai su pc-fisso.
  - **Foglio di recupero (Stefano, 01/11/2026):** si stampa al **primo accesso a GestRip dal
    browser**, con la stampante normale del negozio, ed è un passo obbligatorio:
    - un PDF con la chiave di recupero, il suo QR e le istruzioni;
    - per confermare, il titolare riscrive un pezzo della chiave; solo dopo la chiave si cancella
      dal mini PC;
    - di riserva la chiave si legge anche sullo schermo, se c'è;
    - **no** alla stampante termica: la carta sbiadisce.
  - **Mini PC senza monitor né tastiera (Stefano, 01/11/2026):**
    - installazione da chiavetta senza domande: `autoinstall` sulla riga del kernel, nel menu di
      avvio della ISO;
    - la chiave di recupero la genera l'installer (`systemd-cryptenroll --recovery-key`), poi
      registra il TPM;
    - alla fine dell'installazione il mini PC si spegne;
    - il primo contatto è dalla rete del negozio su `http://gestrip.local` (mDNS): prima il foglio
      di recupero, poi Tailscale, poi il resto;
    - da verificare: che il mini PC parta da USB con il disco vuoto.
  - **Prove sulla UDOO (01/11/2026):** VM di prova «gestrip-banco» (Ubuntu Server 26.04.1, 4 core,
    6 GB, Secure Boot e TPM 2.0 virtuale). Appunti completi fuori dal repo, sulla macchina di
    sviluppo.
    - **autoinstall:**
      - senza `autoinstall` sulla riga del kernel l'installer chiede comunque la conferma «yes»;
      - il layout `lvm` con `password` (ESP, `/boot` in chiaro, LUKS con LVM) lascia `/` a **metà**
        del gruppo LVM: l'installer dovrà estenderlo o descrivere il disco in modo esplicito;
      - Ubuntu 26.04 usa dracut per l'initramfs;
      - a riposo 488 MiB di RAM usati.
    - **TPM2:** lo sblocco senza domande funziona con
      `systemd-cryptenroll --tpm2-device=auto --tpm2-pcrs=7`, l'opzione `tpm2-device=auto` in
      `/etc/crypttab` e il modulo dracut `tpm2-tss`; la password resta in uno slot di riserva.
      **Da decidere** quali PCR usare (il solo 7 resiste agli aggiornamenti del kernel ma protegge
      meno); **da provare** un aggiornamento del kernel e un cambio del firmware.
    - **Trascrizione su CPU**, con 3 dettati sintetici e inventati (4, 12 e 26 s; nessun dettato
      vero): misure e decisione nella decisione 3 (§7.1).
- **Da misurare, Funnel (Stefano, 01/11/2026):** Tailscale Funnel, cioè la faccia pubblica, ha una
  banda limitata che non si può alzare (dalla documentazione di Tailscale). Misurare se le pagine dei
  link con le foto ci stanno. Le porte di Funnel sono solo 443, 8443 e 10000.
- **Prezzi (Stefano, 01/11/2026):** ricontrollare alla T5 i prezzi del README (mini PC circa 300 €,
  circa 500 € con la trascrizione in locale; Tailscale 8 $ al mese per persona; Storage Box) e fissare
  i requisiti esatti con le misure sull'apparecchio.
- **T5.5 Stampa vera:** collaudo sulla MUNBYN ITPP130, driver CUPS su Ubuntu 26.04 o raster
  generico.

### T6 — README e pagina di presentazione
README tecnico, guida d'installazione per un collega, pagina per orefici e orologiai (bozza in
6.3), `THIRD_PARTY_NOTICES` completo.

### T4.10, banco del modello e modello di estrazione (03/11/2026)

- **Il banco del modello di estrazione** deve contenere, oltre ai dettati «nome prima», anche:
  - dettati con **l'oggetto prima e il cliente in fondo**, che è l'ordine in cui detta Stefano;
  - **acconti detti a parole** («ha versato 20 euro»);
  - **correzioni a voce** («busta 7, no scusa, 241»);
  - **prezzi introdotti da un verbo**, anche al futuro («gli ho detto», «spenderà»);
  - **date d'incisione** dentro la descrizione, che non sono la consegna.

  Il banco di ottobre (69 casi) passava al 100% e non vedeva nessuno di questi errori. I banchi B, C,
  D e D2 della prova del 03/11/2026 (1720 dettati, tutti inventati) sono in `bench/modello/`, con un
  README che spiega formato e sostituzioni.
- **Modello di estrazione, misure del 03/11/2026:**
  - Sui 15 dettati letti da Stefano, con l'oggetto prima, **BERT NER v3** (oggi in produzione)
    estrae bene. Qwen3.5 0.8B v3 e v4 invece scambiano l'oggetto per il nome del cliente o per
    l'oreficeria, perché nei dati di addestramento il dettato comincia quasi sempre con il nome.
  - La **v4 di BERT** (forme nuove) migliora il banco difficile da 432 a 632 su 720, ma introduce
    errori sui soldi («spenderà N euro» letto come acconto).
  - La **v5 di BERT** aggiunge ai dati di addestramento l'oggetto prima, i prezzi al futuro e le date
    d'incisione a parole. È addestrata sul processore in 28 minuti.

    | Banco | v3 (produzione) | v4 | v5 |
    |---|---|---|---|
    | Dettati normali | 997 | 997 | 997 /1000 |
    | Difficili | 432 | 632 | 610 /720 |
    | Acconto a parole | 456 | 600 | 600 /600 |
    | Prezzi con verbo | 133 | 188 | **200** /200 |
    | Prezzi con verbo, forme nuove | 125 | 169 | **176** /200 |
    | Acconti inventati, su tutti i banchi | 0 | 12 | **0** |

  - Sui 15 dettati di Stefano la v5 estrae gli stessi campi della v3, data d'incisione compresa.
    L'unica differenza: nella descrizione perde la punteggiatura tra i pezzi («rotto Sostituire»),
    perché la funzione che compone la scheda unisce i pezzi della descrizione con uno spazio. Si
    corregge prendendo il testo originale tra i pezzi.

### Manuale d'uso (Stefano, 03/11/2026)

Decisione registrata qui. Primi capitoli (foto, stampe ed etichette, firma di consegna, sommario e
glossario) con la slice 049 (05/11/2026); schermate rifatte da `banco manuale` (`docs/SVILUPPO.md`,
«Schermate del manuale»).

- **Per chi:** titolare e dipendenti del negozio, in italiano semplice, con le schermate. Fa da base
  anche alla guida d'installazione della T5.4 e, più avanti, a un aiuto «?» dentro GestRip.
- **Dove:** nel repo, in `docs/manuale/`, un capitolo per argomento: nuova busta, scheda, foto, stampe
  ed etichette, ricerca e QR, messaggi, artigiani, oreficerie, backup, amministrazione… Solo dati
  inventati.
- **Quando:** una **slice di manuale alla fine di ogni tappa**, che descrive quella parte del
  programma. Conta nel tetto delle 4 slice al giorno.
  - La prima arriva alla fine della T4.4 e copre T4.3 e T4.4.
  - Le tappe già finite (T1-T4.1) si recuperano quando c'è margine di token.
- **Schermate:** prese in automatico dal livello browser del banco, con i dati sintetici, da desktop e
  da telefono. Così si rifanno da sole quando l'interfaccia cambia.
- **Deve diventare un libro stampabile**, requisito di Stefano. Per questo:
  - Markdown semplice e regolare, senza HTML grezzo né trucchi che un convertitore non capisce;
  - capitoli numerati in file ordinati (`01-…md`, `02-…md`…), con titoli coerenti (un solo `#` per
    capitolo);
  - immagini con percorsi relativi in `docs/manuale/img/`;
  - un sommario (`00-sommario.md`) e un glossario (ultimo capitolo).
- **Deve leggerlo bene anche un LLM**, requisito di Stefano: per esempio un futuro assistente «?»
  dentro GestRip che risponde agli utenti. Per questo:
  - una regola per paragrafo;
  - frasi precise del tipo «se succede X, il programma fa Y»;
  - termini sempre uguali, definiti nel glossario;
  - numeri e limiti scritti esplicitamente («al massimo 4 foto per volta», non «poche foto»).
- **Cosa ci va:** soprattutto i comportamenti che interessano chi usa il programma (limiti, cosa
  succede da solo, cosa fare quando qualcosa non va). Perché non si perdano, ogni ricevuta di slice ha
  la sezione «Per il manuale» (`docs/SVILUPPO.md`); quelli decisi prima di questa regola stanno in
  `docs/manuale/da-scrivere.md`, da cui parte la prima slice del manuale.
- **Estrazione del PDF (da fare più avanti, non adesso):** un comando del repo, per esempio
  `scripts/manuale-pdf`. Concatena i capitoli in ordine e lancia pandoc con
  `--toc --resource-path=docs/manuale` e un motore PDF senza Chromium (per esempio Typst o
  LaTeX). Il PDF esce in una cartella ignorata da git e non si committa. Gli strumenti da usare si
  scelgono quando si fa la prima estrazione.

### Idee per l'interfaccia
Le proposte di Stefano sull'interfaccia, decise per la v1 o da tenere per dopo.

- **Campo di ricerca unico nella home** (decisa per la v1, D-63, Stefano, 03/11/2026; si fa con la
  T4.2). Un solo campo «Cerca nome, n° busta o QR…» con il pulsante 📷 dentro, al posto della
  ricerca testuale (RIP-H-03) e di «Cerca per QR busta» (RIP-H-22), per risparmiare spazio.
  - Scansione con il 📷 (o lettore a pistola): confronto esatto con `qr_code` come oggi; 1 risultato
    → pannello azioni (RIP-H-23…26, invariato); più risultati → la scelta fra le buste gemelle.
  - Testo scritto a mano: ricerca come oggi (contiene, con `NormalizzaNumero`); 1 risultato → la
    scheda in consultazione; più risultati → la lista filtrata; nessuno → il messaggio di lista vuota.
  - Restano: audit `repair.qr_lookup` per la scansione (mai il codice), filtri mantenuti, QR a
    specchio (D-52), assente su /nuova; sul telefono la barra compatta diventa il campo unico.
  - Il banco dichiara la differenza voluta: niente confronto 1:1 con i due campi dello standalone.

- **Tutto intorno al numero dell'etichetta QR** (decisa per la v1, D-64, Stefano, 03/11/2026, terza
  versione). Il numero interno N/AA e il suo contatore restano come oggi ma diventano solo tecnici;
  il numero visibile a personale e clienti (lista, scheda, nuova busta, PDF, etichette, messaggi,
  `/stato`, `/r/`) è quello dell'etichetta, «0045/26», anche sotto il QR delle 57×32; il contenuto del
  QR resta `RIP-AAAA-NNNN`. Senza etichetta `RIP-AAAA-NNNN` si mostra il numero interno. La ricerca
  (D-63) cerca il numero dell'etichetta e non più quello interno. Codice nelle tappe che toccano
  lista, scheda, PDF, etichette e testi per il cliente.
- **Dopo la v1:** l'IA potrebbe leggere dalla foto il seriale stampato sulla busta di carta (per
  esempio 2879), per trovare la busta anche dal tagliando senza scriverlo a mano.
- **Ritorno alla home dopo ogni invio WhatsApp** (decisa per la v1, D-74, Stefano, 06/11/2026; si fa
  con la T4.6). Vale per tutti i link e pulsanti wa.me: avviso di pronta, preventivo, link al cliente,
  pannello QR, oreficerie, artigiani. Con JavaScript GestRip apre WhatsApp e porta la propria scheda
  alla home con i filtri di prima; l'audit e «già avvisata» si salvano **prima** di lasciare la
  pagina. Senza JavaScript resta come oggi. Il motivo: tornando da WhatsApp ci si ritrova sulla scheda
  con il campo prezzo a fuoco e la tastiera aperta.
- **WhatsApp automatico (Cloud API) resta v2, dopo il passaggio in negozio.** Il 23/12/2026 si è deciso di anticipare il
  solo modulo `internal/whatsapp`, spento e scollegato, su un ramo a parte (D-238).
  **Direzione: WhatsApp dentro ogni busta** (Stefano, 30/12/2026, C-155, D-295). Tutto per dopo il passaggio in negozio; per ora non cambia nessun codice.
  - **Numero:** la Cloud API si collega al numero fisso del negozio. Il cellulare del titolare resta fuori.
  - **Una conversazione per busta:** i messaggi del cliente si leggono nella sua busta e si risponde da GestRip. La busta si trova dal numero di chi scrive; se
    ne ha più di una aperta, gli si chiede quale. Le domande che non riguardano una busta stanno in un elenco a parte.
  - **Che cosa resta:** la pagina del cliente, dove si conferma ancora il preventivo, e la messaggistica di oggi come riserva, per chi non ha WhatsApp, per i
    guasti di Meta e per gli altri orefici che non hanno il collegamento.
  - **Limiti di Meta:** passate 24 ore dall'ultimo messaggio del cliente si possono mandare solo testi approvati da Meta. Dal 1/10/2026 anche le risposte libere
    sono a pagamento, con 1.000 gratis al mese per numero (pagina dei prezzi di Meta, letta il 30/12/2026): da ricontrollare prima di costruire.
  - **Ordine:** GestRip Go in negozio; il fisso collegato; i messaggi nelle buste; per ultimo un assistente per le domande generiche.
  - **Un sì a parte per ognuno:** codice, unione del ramo `whatsapp-cloud-api`, numero, webhook, testi da mandare a Meta, informativa, invii veri.
- **Dopo la v1:** un lotto d'avviso aperto ieri con delle buste e mai inviato sparisce dalla lista «Lotti aperti oggi» e
  resta raggiungibile solo dal suo indirizzo (ORE-04): nella v1 resta così, come lo standalone (Stefano, 15/11/2026,
  slice 088). Un'idea: elencare anche i lotti non vuoti dei giorni prima, o avvisare quando ce n'è uno.
- **Dopo la v1:** conferma disegnata dal server prima dell'invio del lotto senza JavaScript, come «✓ Consegnata» della
  060 (Stefano, 17/11/2026, slice 091): oggi la domanda è solo `data-confirm`, che senza JavaScript non c'è.
- **Dopo la v1:** l'estrazione dal dettato (T4.10) potrebbe riempire «Data ricezione» quando il
  dettato la dice («lasciato martedì»), con le date relative calcolate dal codice e non dal modello.

### Idee future
- **Buste prestampate in tipografia** (stampa a dati variabili), al posto della stampante: funzionano
  come le etichette prenumerate 57×32 (T4.4, RIP-S-47/48). Il QR deve contenere lo stesso codice delle
  etichette, `RIP-AAAA-NNNN` (anno e numero progressivo a 4 cifre con zeri; verificato nello standalone,
  `lib/gestrip_standalone/label_sheet.ex`). GestRip prepara per la tipografia il file con i codici di un
  intervallo (CSV o PDF) e porta il contatore oltre l'ultimo numero ordinato, con conferma (come D-22),
  così la stampante non ristampa numeri già usati. Funzione piccola, dopo la v1. Stefano oggi usa le
  etichette stampate con la MUNBYN, perché le sue buste non hanno il QR.
- **Centralino Headscale** gestito su un VPS esterno, al posto di Tailscale, da valutare con 3-4
  negozi. Non va sul mini PC del negozio, perché servirebbero una porta aperta sul router, un IP
  pubblico e il mini PC esposto su internet. Headscale non ha Funnel: servirebbe un ponte per i link
  pubblici. Fino ad allora GestRip non deve dipendere da funzioni che ha solo Tailscale, oltre a
  Funnel e serve.
- **Emoji nei PDF** (D-57, Stefano, 03/11/2026: per la v1 resta «�»). Emoji come piccole immagini a
  colori incorporate (per esempio Twemoji, CC-BY 4.0, eventualmente solo un sottoinsieme), messe al
  posto del carattere con l'altezza della riga: più semplice di un secondo font e a colori come nello
  standalone. Da valutare le sequenze composte (ZWJ, toni della pelle, bandiere). Ideogrammi esclusi.

### Voci fuori dalle tappe v1
- **dopo-v1:** STA-01…05, ADM-18, ADM-19 (D-06), RIP-H-53. I loro dati si importano comunque.
  Dentro voci v1 restano dopo-v1 solo due parti: il pulsante «Riattiva» di ACC-10 e
  l'eliminazione dell'oreficeria di ORE-03 (correzione del 30/10/2026: le due voci intere sono v1).
- **mai:** ADM-21, OPS-06, OPS-11.
- Le voci «sostituita» si chiudono con il test della funzione che le sostituisce (per esempio
  OPS-16 → test del backup age).

### Ordine riassunto

```
T0 ─ T1 ─ T2(primo giro) ─ T3 ─┬─ T4.1 ─┬─ T4.2
                               │        ├─ T4.3 ─ T4.4 ─┬─ T4.5 ─ T4.6 ─ T4.7 ─ T4.8 ─ T4.9
                               │        │               └─ T4.12 ─ T4.13
                               │        ├─ T4.10            T4.14
                               │        └─ T4.15
                               └─ T5.2 (backup) prima di T4.11 ─ T5.1 ─ T5.3 ─ T5.4 ─ T5.5 ─ T6
         (T2 cresce a ogni tappa T4: l'import di ogni area si chiude con l'area)
```

---

## 4. Banco a scatola chiusa

### 4.1 Cosa è

Un programma separato dal prodotto (`bench/`) che parla con l'app solo via HTTP e browser, senza
guardare dentro il codice. Gli stessi scenari girano due volte, contro lo standalone e contro
il Go, e alla fine si confrontano i risultati.

### 4.2 Come gira

- **Stessi dati sintetici dalle due parti**, per costruzione:
  1. una cattura Flask **sintetica** generata da `test/fixtures/legacy_import/synthetic_capture.py`
     dello standalone (solo dati inventati);
  2. si importa nello standalone isolato con il suo `legacy_import`;
  3. si copia il suo database, lo si decifra (`sqlcipher`, chiave di prova) e lo si importa nel
     Go con `gestrip import`.

  Così il banco prova anche l'import a ogni giro.
- **Standalone isolato:** l'immagine al tag `go-baseline`, in una rete Docker `--internal`, CA
  propria, nessuna porta sull'host, come fa oggi la skill `gestrip-browser-gate`. La skill
  **non è su pc-fisso**: sta su **pc-lab** (`~/.claude/skills/gestrip-browser-gate`) e pilota
  pc-fisso via ssh. **Deciso il 30/10/2026:** l'istanza gira su pc-fisso, isolata e sintetica, con
  l'immagine di `go-baseline`, rete Docker interna e nessuna porta sull'host, con un prefisso dei
  nomi tutto suo (`grgo-`, non `gbg-` che è della skill). Prima di partire si controlla lo spazio
  su disco. Mai la produzione.
- **Go isolato:** il binario sulle porte 27101 e 27102, fuori dall'intervallo effimero (slice 221, D-218; prima
  sopra 47000), con una cartella dati temporanea.
- **Orologio:** lo standalone non si può fermare nel tempo, quindi gli scenari usano date
  relative («oggi meno 10 giorni») e il confronto normalizza le date.

### 4.3 Due livelli

1. **HTTP**, scritto in Go: client con cookie, CSRF letto dalle pagine, HTML analizzato. È
   veloce e deterministico, gira in CI, e copre la maggior parte dei casi: stati, testi,
   numeri, date, link, intestazioni, PDF scaricati.
2. **Browser** (Playwright con Chromium a versione fissata, come lo standalone): solo per ciò che
   ha bisogno di JavaScript, cioè lettore QR, coda delle foto, firma, aggiornamento automatico
   dei messaggi, PWA. Viewport desktop 1440×1000 e telefono 390×844.

### 4.4 Cosa confronta

| Cosa | Come |
|---|---|
| stato HTTP e redirect | uguali, con il percorso normalizzato rispetto all'host |
| intestazioni | `cache-control`, `referrer-policy`, `x-robots-tag`, `content-type`, `content-disposition` |
| testi | testo visibile delle zone principali, normalizzato (spazi); niente confronto dell'HTML intero |
| numeri e date | estratti e confrontati come valori |
| link | elenco degli `href` e dei `wa.me` con i testi decodificati, host normalizzato |
| PDF | formato della pagina, testo estratto, contenuto dei QR, allegati (pacchetto) |
| effetti | ciò che si vede dopo: audit consultabile, contatori, stato della busta |

### 4.5 Deviazioni D-xx

- Il file `bench/deviazioni.json` lega ogni D-xx agli scenari e alle asserzioni dove la
  differenza è attesa. Per esempio D-01: nel report Go manca «Nessuna foto allegata».
- Ogni differenza che non è scritta lì fa fallire il banco: è un bug.
- Una riga del file senza una D-xx approvata nell'inventario fa fallire il banco.

### 4.6 Dove vivono gli scenari

Nel repo, in `bench/scenari/` (file JSON), con **solo dati inventati**. Nomi di
fantasia evidenti (es. «Oreficeria Esempio», «Mario Prova»), numeri di telefono di finzione,
nessuna foto vera: le immagini si generano nei test. Gitleaks e un controllo nel precommit
cercano email e telefoni che non stanno in un elenco di valori finti ammessi.

---

## 5. Copertura dell'inventario

- **Segno nel test:** un commento sopra ogni test, `// inventario: RIP-S-48`. Un test può
  coprire più voci. Gli scenari del banco portano lo stesso campo (`inventario: [RIP-S-48]`).
- **Script `tools/copertura`** (Go, nel repo):
  1. legge `inventario-funzioni.md` dal percorso indicato (`-inventario`, default
     `~/Condivisi/GestRip-Go/inventario-funzioni.md`) e ricava ID e destino. **L'inventario non va
     nel repo**: contiene il nome reale del negozio e il nome del manutentore, mentre il repo è
     pubblico. Nel repo c'è solo `docs/inventario-elenco.tsv` (ID, titolo, destino), generato da
     `tools/copertura -scrivi-elenco` con il controllo delle parole vietate; la CI legge quello (risposta A2);
  2. trova i segni nei test e negli scenari;
  3. incrocia con l'esito di `go test -json` e del banco;
  4. stampa una tabella per voce, con questi stati:
     - **chiusa**: test Go tutti verdi e, se la voce ha scenari, banco verde (esito letto da
       `banco confronta -esito`);
     - **rossa**: almeno un test Go rosso (un rosso non viene mai coperto da un verde
       successivo);
     - **parziale**: ha test, ma manca un esito, un test è saltato o il banco non è verde;
     - **aperta**;
     - **fuori v1**.
- **Controlli automatici:**
  - un segno che punta a un ID inesistente blocca il precommit;
  - a ogni tappa il report va nella ricevuta della slice;
  - per l'uscita della v1 tutte le voci `v1` devono essere chiuse, altrimenti il rilascio non
    parte.
- **Allineamento:** quando il tag `go-baseline` si sposta, lo script mostra le voci toccate nel
  registro di allineamento. I loro test tornano «da ricontrollare» finché una slice non li
  conferma.

---

## 6. Pubblicazione e dono ai colleghi

### 6.1 Licenza

Lo scopo dichiarato da Stefano: «lo regalo ai colleghi e non voglio che qualcuno lo rivenda
chiuso».

| Licenza | Chi la riceve può… | Rivendita chiusa | Servizio online chiuso (SaaS) | Note |
|---|---|---|---|---|
| **MIT** | fare tutto, basta citare | **sì, possibile** | sì | la più semplice, non protegge dallo scopo |
| **Apache-2.0** (scritta oggi nel v2) | come MIT, più una clausola sui brevetti | **sì, possibile** | sì | non protegge dallo scopo |
| **GPL-3.0** | modificare e ridistribuire, ma chi distribuisce deve dare il sorgente con la stessa licenza | no | **sì, possibile**: chi lo offre online senza distribuirlo non deve dare il sorgente | protegge dalla rivendita di copie chiuse |
| **AGPL-3.0** | come GPL, e in più chi lo fa usare **via rete** deve offrire il sorgente | no | no | protegge anche dal «GestRip in abbonamento» chiuso |

**Raccomandazione: AGPL-3.0.** È l'unica che copre anche il caso di chi ne fa un servizio online
a pagamento senza dare le modifiche. Per i colleghi che lo usano in negozio non cambia nulla: non
devono pubblicare niente se non lo modificano. Se lo modificano, la pagina pubblica dell'app
deve offrire un link al sorgente, e il Go lo mette già di default (un piè di pagina «codice
sorgente»).

Compatibilità:
- Le librerie Go scelte sono MIT, BSD o Apache-2.0, tutte compatibili con (A)GPL-3.0.
- I sidecar (llama.cpp e whisper.cpp MIT, sherpa-onnx Apache-2.0) sono **programmi separati**,
  quindi la licenza di GestRip non li tocca e loro non toccano GestRip.
- I **pesi** hanno licenze proprie e si distribuiscono con il loro testo e la scheda modello:
  Qwen3.5 0.8B Apache-2.0, LoRA GestRip come opera derivata Apache-2.0 (v2), Parakeet CC-BY-4.0
  con attribuzione. Una licenza AGPL del codice non cambia quella dei pesi.

**Contraddizione da risolvere:** il v2 dice «licenza Apache 2.0». Se l'obiettivo è che nessuno lo
rivenda chiuso, Apache non basta. **Deciso il 30/10/2026: AGPL-3.0**, con il piè di pagina «codice
sorgente» di default sulle pagine pubbliche (D-29). Il v2 è stato corretto.

Il nome «GestRip» si può proteggere a parte, con una regola d'uso del marchio nel README
(«le versioni modificate non si chiamano GestRip»). È facoltativo.

### 6.2 Quando renderlo pubblico

| Momento | Pro | Contro |
|---|---|---|
| Subito | trasparenza; la CI di GitHub è gratuita per i repo pubblici | si espone codice incompleto; un errore (un dato vero in un commit) resta pubblico per sempre |
| **Dopo l'import di prova sui dati veri (fine T2/T3)** | è il momento in cui è più facile che un dato vero scappi; dopo si è visto e ripulito | — |
| Alla v1 | prodotto completo da mostrare | mesi di storia mai controllata da occhi esterni |
| Alla prima installazione di un collega | — | troppo tardi per raccogliere aiuto |

**Raccomandazione:** repo GitHub **privato** appena Stefano lo crea, per avere la CI. Poi
**pubblico alla fine di T3**, dopo un controllo completo della history con gitleaks e una lettura
dei messaggi di commit. La pagina di presentazione va pubblicata alla v1. **Deciso così il
30/10/2026.** Il repo GitHub lo crea Stefano.

### 6.3 Pagina di presentazione (bozza dei contenuti)

Su `gestrip.app`, il dominio tenuto apposta, con GitHub Pages o una pagina statica. In italiano,
per orefici e orologiai, senza tecnicismi.

1. **Titolo:** «GestRip — le riparazioni del tuo negozio, in ordine. I dati restano in bottega.»
2. **Cosa fa** (con 3-4 immagini fatte su dati inventati):
   - buste con numero, foto e QR;
   - il cliente vede lo stato dal telefono e approva il preventivo;
   - consegne agli artigiani con etichette e solleciti;
   - avvisi su WhatsApp, email e Telegram;
   - firma alla consegna;
   - garanzie delle vendite online;
   - registro di emergenza dei corrispettivi.
3. **Il dettato:** scrivi o detta «anello oro rotto, signora Bianchi, pronto sabato» e GestRip
   compila la busta da solo. L'intelligenza artificiale gira nel negozio.
4. **L'apparecchio:** un mini PC silenzioso, sempre acceso (circa 10 W), da mettere sotto il
   banco, con la stampante di etichette. Si riaccende da solo dopo un blackout. Con un piccolo
   UPS si spegne pulito.
5. **I tuoi dati non escono dal negozio:**
   - disco cifrato;
   - backup cifrati sulla chiavetta e, se vuoi, altrove;
   - nessun abbonamento e nessuna nuvola di terzi;
   - una nota onesta sul microfono della tastiera del telefono e su quello locale.
6. **Requisiti e costi indicativi:**
   - mini PC (fascia N150 da circa 150-250 €, consigliato Ryzen 7 5825U da circa 300-400 €);
   - stampante di etichette termica (circa 100-150 €);
   - UPS piccolo (circa 60-80 €);
   - Tailscale gratuito per un negozio.

   I prezzi vanno verificati quando si scrive la pagina. GestRip è gratuito e libero.
7. **Come averlo:** installalo da solo seguendo la guida, oppure scrivi a Stefano per una mano
   (contatto da decidere alla T6).
8. **Chi lo fa:** un orefice che l'ha scritto per il suo negozio e lo regala ai colleghi.
9. Licenza, codice sorgente, privacy della pagina (nessun tracciamento).

### 6.4 Cosa serve a un collega per installarlo da solo, e cosa resta a Stefano

**Al collega:**
- il mini PC compatibile;
- la chiavetta d'installazione, da scaricare o ricevere;
- un account Tailscale;
- la stampante con driver CUPS;
- 30-60 minuti seguendo la procedura guidata dal browser;
- stampare e conservare il foglio con la chiave di recupero e la chiave dei backup.

Poi si aggiorna da solo.

**A Stefano (manutentore):**
- la chiave privata di firma degli aggiornamenti, offline e con una copia di sicurezza: se si
  perde, non si possono più spedire aggiornamenti;
- la promozione da beta a stabile;
- l'aiuto ai colleghi nei casi difficili (TPM dopo un cambio della scheda madre, ripristino);
- il modello addestrato e il banco dei dettati.

---

## 7. Rischi, ambiguità e contraddizioni

### 7.1 Decisioni aperte del v2 e impatto sul piano

| N. | Decisione | Impatto |
|---|---|---|
| 3 | motore di trascrizione locale | non blocca: T4.10 fa l'interfaccia `Transcriber` con il motore finto; il motore vero si sceglie dopo le misure su N150 e UDOO. **Misure sulla UDOO (01/11/2026, solo CPU, dettati sintetici):** Parakeet tdt 0.6b v3 int8 (sherpa-onnx) con 4 thread, uno per core fisico, RTF 0,17 (26 s di dettato in 4,4 s), 1,3 GB di RAM, numeri, prezzi e misure già in cifre; con 8 thread va peggio (RTF 0,22); sbaglia qualche parola del mestiere. whisper su CPU è troppo lento (small q5_1 RTF 0,8, large-v3-turbo RTF 3,1); Vulkan non provato. **Decisa (Stefano, 02/11/2026, «ok per adesso teniamo quello»): Parakeet tdt 0.6b v3 int8 su CPU tramite sherpa-onnx, 4 thread**, con riserva: si rivede dopo i dettati letti da voci vere e la misura sulla N150 o sul mini PC di prova della T5 (decisione 9). whisper.cpp resta solo come alternativa da riprovare su Vulkan. L'interfaccia `Transcriber` della T4.10 resta com'è. **Misure con voci vere (03/11/2026, pc-fisso, solo CPU):** *15 testi inventati letti da Stefano*: Parakeet int8 (sherpa-onnx, 4 thread) sbaglia il 5,8% delle parole, il **4,4% con mezzo secondo di silenzio prima e dopo** l'audio (il silenzio corregge quasi tutte le prime parole storpiate, «Oologio» → «Orologio»; restano le parole del mestiere: «griffe» → «gri»/«griff», «Ciondolo» → «Pondolo»). *30 clip vere del negozio* (corpus privato di clip vere, fuori dal repo; verità corretta a mano, 22 clip verificate): whisper large-v3-turbo di produzione sbaglia il **18,2%** delle parole (cifre esatte 27/28, 4,8 s per clip); Parakeet con il silenzio il **28,3%** (cifre 26/28, 0,6 s per clip), senza silenzio il 32,1%. **Conseguenza:** Parakeet resta la scelta per il mini PC solo per la velocità (whisper sulla UDOO ha RTF 3,1), ma sui dettati veri sbaglia molto più di whisper: **la riserva si rafforza**. Da provare prima della T5: le parole suggerite (hotwords) di sherpa-onnx per il vocabolario del mestiere, whisper.cpp su Vulkan, la misura sul mini PC di prova |
| 9 | modelli di mini PC e UPS | blocca solo T5.4 e T6 (README e pagina); servono le macchine di prova |
| 10 | prova dal vivo dei QR `/g/` sullo standalone di produzione | blocca la **chiusura** di T4.13 (VEN-28, 29). Il codice si fa coi vettori sintetici. La prova la fa Stefano, o io solo con un suo permesso esplicito, guardando solo l'esito. Prova dal vivo 09/12, da ripetere al passaggio al Go |
| 12 | soglie (95%, 3 s, 5 s) | non blocca il codice; blocca il collaudo finale. Il 30/10: 3 s soglia di collaudo, 2 s obiettivo, da confermare alla T5 (risposta A3) |

### 7.2 Contraddizioni trovate

Stato al 30/10/2026: i punti 1, 2, 3, 5 e 7 sono **risolti** (documenti corretti), il 4 è annotato nel
v2, il 6 e l'8 si chiudono nelle slice.

1. **Licenza:** il v2 dice Apache 2.0, ma lo scopo «non rivenduto chiuso» chiede (A)GPL (6.1). → **Risolto:** AGPL-3.0, v2 corretto.
2. **Commit di riferimento:** l'Obiettivo del v2 cita ancora `3415e90` su otto-vps. La testa
   del v2 e l'inventario usano `go-baseline` = `5c80347` su pc-fisso. Propongo `go-baseline`. → **Risolto:** `go-baseline`, v2 corretto.
3. **Link `/artigiano` nel criterio d'import:** il v2 vuole che «un campione di link
   `/artigiano` già mandati» si apra uguale. Per D-02 i link artigiano nuovi (Phoenix.Token) non
   si accettano, quindi funzionano solo i vecchi Flask `/artigiano/<busta>/<anno>`. Va precisato. → **Risolto:** solo i vecchi link Flask, v2
   precisato.
4. **Utenti con la loro password:** l'import Flask→Elixir ha portato i dipendenti senza password.
   Nel Go entrerà con la sua password solo chi ha già un hash (di fatto il titolare). Gli altri
   vanno reinvitati. → Annotato nel v2.
5. **Deviazioni non registrate** che il v2 chiede ma lo standalone non fa (servono righe D-18 e
   seguenti): **approvate in blocco il 30/10/2026** e scritte nell'inventario come D-18…D-29.
   «Anno proposto e modificabile» coincide già con lo standalone, quindi non è una deviazione (D-23
   resta un numero vuoto):
   - date relative calcolate dal codice Go invece che dal modello (RIP-H-42 e 46);
   - un nuovo tentativo se la risposta del modello non è valida;
   - acconto e busta nelle note;
   - numero «sotto» il QR delle etichette 57×32 (lo standalone lo stampa a destra);
   - azzeramento manuale del contatore delle etichette con conferma (nello standalone non c'è);
   - ~~l'«anno proposto e modificabile»~~: coincide con lo standalone;
   - resa grafica diversa dei PDF senza Chromium (cosa conta come uguale, 2.1);
   - registrazione WAV dal browser per la trascrizione locale (1.8);
   - porta 8443 dell'interfaccia interna (1.5);
   - in più, dalle risposte: coda importata ferma (D-27), `/login`, reset e `/invito` interni
     (D-28), piè di pagina «codice sorgente» (D-29).
6. **Acconto:** la sezione «Fuori area» dice che compare in tre moduli, RIP-S-05 dice che non
   esiste un campo acconto, e il v2 vuole «totali di preventivi e acconti» nella riconciliazione.
   Lo verifico sullo schema in T2.
7. **Voci dell'inventario non riallineate** dopo le decisioni del 29/10: il corpo dice ancora
   «Da decidere» ma la testa le ha decise. Sono: RIP-H-13, 22, 38, 46, 49, 55; RIP-S-03, 11, 43,
   46, 47, 53, 55; CLI-03, 16, 31, 39, 40, 53; ART-05, 08, 12, 23, 26; ORE-03, 15; JOB-01, 02, 03,
   07, 08; STA-05; VEN-18, 30; ACC-09, 10, 13, 14; ADM-06, 17, 19, 23; OPS-02, 16, 17, 19, 21, 28.
   - Il riepilogo conta 352 voci, ma sono 353 (manca RIP-H-56).
   - Restano ancora «7 testi WhatsApp» in RIP-H-17 e ADM-13.
   - Restano ancora «nessun limite di frequenza» in ART-24, ORE-14 e ACC-01, superato dalla
     slice 208.

   → **Risolto il 30/10/2026:** riallineate in un passaggio solo, annotato nel registro di
   allineamento dell'inventario. Le decisioni restano nelle voci come «Deciso (…)», con la domanda
   di allora in corsivo.
8. **Glossario:** 4000 caratteri salvati (ADM-11) contro 2000 nella forma a una riga (tema G).
   Sembrano due limiti diversi, salvataggio e invio. Va confermato.

### 7.3 Probabili bug dello standalone: copiarli o correggerli prima?
- **Annotato (slice 017, Stefano 30/10/2026):** il `request_log_level` dello standalone non esclude `/m/:code`, e un prefisso scritto in codice aggira l'esclusione. Nessun rischio: i codici del portale sono ritirati, e il token finisce nel log solo se chi lo ha già lo scrive così. Il Go non ha il problema; nello standalone si corregge solo se si fa un'altra slice lì.

> **Arrivate su `main` il 30/10/2026** come slice 214-218 (`6ab9010`, `ce7331d`, `cf97ce3`,
> `65eb21a`, `d3bab62`): voci riallineate, CLI-17 e CLI-28 annotate come «comportamento voluto»
> nella matrice di parità, tag `go-baseline` spostato a `d3bab62`. La 218 ha una migrazione: in
> produzione non c'è ancora finché Stefano non decide il deploy; il porting segue il codice al tag.

Per la regola «nessun miglioramento non scritto» li copio **uguali** e li segno nei test come
«comportamento dello standalone», a meno che Stefano non chieda di correggerli prima nello
standalone, come ha fatto con le slice 208-213.

**Deciso il 30/10/2026:** si **correggono prima nello standalone** (prompt
`prompt-slice-bug-dal-piano.md`, cinque slice di altre sessioni). EME-13 e CLI-24 diventano solo
del titolare. **CLI-17 e CLI-28 non sono un bug** e si copiano. Le voci si allineano quando le slice
arrivano su `main`; nell'inventario ogni voce ha già la nota.
- RIP-H-12: busta annullata o chiusa con data passata segnata «urgente».
- RIP-H-04: i filtri `scadenza` e `notifiche` si perdono premendo «Applica».
- RIP-H-03: ricerca `LIKE` senza escape di `%` e `_`.
- RIP-H-33: cliente e busta in due transazioni (cliente orfano possibile).
- RIP-S-42: preventivo «12.50 EUR» e prezzo «€ 12,50» sulla stessa ricevuta.
- EME-10 e 12: dopo lo storno di una riga legata a una busta, la busta resta bloccata per sempre.
- EME-13: un dipendente può eliminare una riga fiscale entro 5 minuti, senza controllo di ruolo.
- CLI-24: «Revoca link» e «Genera nuovo link» senza controllo di ruolo.
- VEN-20 e 21: email del venditore «se non nulla» nel PDF, «se non vuota» sulla pagina.
- CLI-17 e 28: `/stato` di una busta conto terzi mostra stato e foto «cliente». È voluto?

### 7.4 Punti tecnici aperti che chiudo io nelle slice
- Algoritmo e forma canonica del **sigillo** delle revisioni (`sale_revision_seals`): non sono
  nell'inventario, li leggo nel sorgente in T4.12.
- Gettoni della galleria dello staff (RIP-S-25, 33): oggi Phoenix.Token. Nel Go serve un gettone
  proprio, solo interno. **Fatto:** HMAC-SHA256 con la sottochiave «galleria» della chiave del server
  (slice 037, `internal/web/foto.go`), firmato dalla galleria della home dopo la sua riga d'audit
  (slice 057, `internal/web/galleria.go`).
- Coda in uscita importata con i canali spenti (D-03): le righe `queued` restano ferme, non
  partono alla prima accensione senza conferma. **Deciso il 30/10/2026:** alla conferma il titolare
  vede i messaggi in sospeso e li scarta o li manda uno per uno (D-27).
- Orario di negozio e job (D-17): rispettano i **giorni** di apertura. Il briefing delle 08:00
  parte comunque prima dell'apertura nei giorni aperti. Il «recupero» vuol dire che il primo
  giorno aperto i job girano normalmente e trovano da soli ciò che è rimasto. Da confermare
  **Deciso il 30/10/2026:** solo i giorni, non le ore; il briefing parte all'ora impostata nei
  giorni aperti.
- ~~Faccia di rete di `/login` e reset~~ → interna (D-28).
- `/stato/email-disattiva`: rientra nel limite di `/stato`? Lo leggo nel codice della slice 208.

### 7.5 Rischi principali

| Rischio | Effetto | Contromisura |
|---|---|---|
| un dato vero entra nel repo | non si cancella più da un repo pubblico | gitleaks e controllo dei valori finti nel precommit; repo pubblico solo dopo T3 e un controllo della history; dati veri mai in `~/sviluppo/gestrip-go` fuori da `to-be-deleted-after-use` |
| link già mandati che smettono di funzionare | clienti e acquirenti con QR morti | vettori sintetici, banco su ogni famiglia di link, campione reale in T2 con permesso, prova `/g/` (decisione 10) |
| Funnel non passa l'indirizzo vero o le porte non si combinano | limitatore inutile o interfaccia esposta | prototipo in T1 su una macchina di prova; test che la porta interna non risponde dal Funnel |
| PDF diversi da come li conosce il negozio | etichette che non stanno sulla MUNBYN | prova di stampa vera in T4.4 e T5.5; confronto al millimetro delle etichette |
| rallentare il dettato in negozio su pc-fisso | il negozio se ne accorge | ogni build e test sotto `systemd-run` con CPU e RAM limitate e `nice 19`; test solo CPU; mai le porte o i modelli in uso |
| TPM e LUKS su hardware vario | il PC non riparte da solo | solo su macchine di prova, ri-registrazione testata, chiave di recupero stampata |
| piano troppo lungo | stanchezza, slice che si allargano | tappe con banco verde; ogni slice una sessione; copertura misurata |

---

## 8. Decisioni per Stefano

Risposte di Stefano del **30/10/2026** (`~/Condivisi/GestRip-Go/risposte-piano-30-10.md`). Con
queste il piano è **approvato**.

### 8.1 Per approvare il piano

| N. | Domanda | Decisione (30/10/2026) | Dove è applicata |
|---|---|---|---|
| 1 | Licenza | **AGPL-3.0**. Piè di pagina «codice sorgente» di default sulle pagine pubbliche | v2 corretto; D-29; 6.1 |
| 2 | Quando pubblico | repo GitHub privato appena Stefano lo crea, per la CI; **pubblico a fine T3**, dopo il controllo completo della history con gitleaks e la lettura dei messaggi di commit; pagina di presentazione alla v1 | 6.2 |
| 3 | Ordine delle tappe | **sì**, con T5.2 (backup) anticipato prima di T4.11 | 3 |
| 4 | App interna su `…ts.net:8443` | **sì**, da verificare in T1 su una macchina di prova | 1.5; D-26 |
| 5 | Banco contro lo standalone | su **pc-fisso**, istanza isolata e sintetica con l'immagine di `go-baseline`, rete Docker interna, nessuna porta sull'host; prefisso dei nomi proprio (`grgo-`, non `gbg-`); controllo dello spazio su disco prima; mai la produzione | 4.2; T3 |
| 6 | Import di prova sui dati veri | su pc-fisso **in un tmpfs** (il disco di pc-fisso non è cifrato); database piccolo, foto circa 4 GB: verificare prima la RAM libera; copia preparata da me **solo con l'ok esplicito di Stefano, nel momento che dice lui**; nel repo solo il report anonimo | T2 |
| 7 | Deviazioni D-18 e seguenti | **approvate in blocco**, compreso il criterio «PDF uguali» | inventario D-18…D-29; 2.1 |
| 8 | Probabili bug dello standalone | **correggerli prima nello standalone** (`prompt-slice-bug-dal-piano.md`, cinque slice); EME-13 e CLI-24 solo del titolare; CLI-17 e CLI-28 **non sono un bug** | 7.3; note nell'inventario |
| 9 | Identità dei commit | `Stefano Zamprogno <90012+L0cutus@users.noreply.github.com>`, **anche nei commit già fatti** | fatto il 30/10/2026: history riscritta (2 commit) e inviata a otto-vps; nessuna traccia del vecchio indirizzo |
| 10 | Nome del modulo Go | **`github.com/L0cutus/gestrip`** | `go.mod` |

### 8.2 Da chiudere alla tappa indicata

| N. | Domanda | Decisione (30/10/2026) |
|---|---|---|
| 11 | Riferimento | **`go-baseline`**; v2 corretto dove citava `3415e90` |
| 12 | Riallineamento dell'inventario | **sì**, fatto in un passaggio solo prima di T0, annotato nel registro di allineamento |
| 13 | `/login` e reset | **faccia interna**, come `/invito` (D-28) |
| 14 | Criterio d'import dei link `/artigiano` | **solo i vecchi link Flask**; i Phoenix.Token seguono D-02; v2 precisato |
| 15 | Copia remota dei backup | **SFTP nella v1**; prova su una Storage Box come quella dello standalone; dettagli alla T5.2. Fatta nella slice 128 (copia, impronta fissata, rotazione, allarme); pagina di configurazione nella 129; prova vera sulla Storage Box nella 129b (con Stefano); download mensile con verifica intera nella 129c (fatto: la prima domenica del mese, dopo la prova settimanale) |
| 16 | Pagina di ripiego per la disiscrizione | **modulo «scrivi la tua email»** che manda un nuovo link se l'indirizzo è iscritto; risposta identica in ogni caso (D-02 aggiornata) |
| 17 | Coda dei messaggi importata | **non parte da sola**: alla conferma il titolare vede i messaggi in sospeso e li scarta, o li manda uno per uno (D-27) |
| 18 | Job e orario di negozio | **solo i giorni di apertura**, non le ore; il briefing parte all'ora impostata nei giorni aperti (D-17 aggiornata) |
| 19 | OPS-06 | **no** nel Go (destino «mai») |
| 20 | Contatto sulla pagina di presentazione | si decide alla T6 |

### 8.3 Risposte alle domande A1-A3 (Stefano, 30/10/2026)

| Domanda | Risposta |
|---|---|
| A1. Colori della barra e dimensione del logo (ADM-06) | **v1**, già deciso il 29/10; testa dell'inventario aggiornata |
| A2. Inventario nel repo pubblico | nel repo va **solo l'elenco ID, titolo e destino**, `docs/inventario-elenco.tsv`, generato da `go run ./tools/copertura -scrivi-elenco` con il controllo delle parole vietate; l'inventario completo resta privato. La copertura in CI legge l'elenco |
| A3. Soglia dei tempi | **3 s soglia di collaudo, 2 s obiettivo**; si conferma misurando sull'apparecchio alla T5. Il v2 è corretto |
| `/healthz` con metodi diversi da GET | il Go **copia il 404** dello standalone, nessuna deviazione |

Nessuna domanda aperta al 30/10/2026.

### 8.4 Decisioni dopo la slice 006 (Stefano, 30/10/2026)

| Tema | Decisione |
|---|---|
| Differenze di Phoenix e Plug su richieste che nessun browser, modulo o link produce | **D-30**, deviazione di categoria approvata in blocco: il banco le registra come attese, non si inseguono (`_format` o `_method` nel corpo, `OPTIONS *`, `%zz`, 400 su corpo illeggibile) |
| Slice 006b | solo quello che serve ai moduli Go: lettura dei form, CSRF, `_method` solo se serve; meglio solo POST |
| `x-request-id` | sì: generato dal Go, nei log e nell'intestazione; sul banco si controlla la presenza, non il valore |

### 8.5 Revoca delle sessioni (nata con la 008b, decisa da Stefano il 30/10/2026)

- **Deciso (30/10/2026): D-31.** Ogni sessione dura **al massimo 30 giorni dall'accesso**. La durata
  è assoluta, non si rinnova con l'uso; dopo i 30 giorni si rifà il login. Le sessioni sul server,
  con l'elenco dei dispositivi, sono **dopo-v1**. Fatta nella slice 008c.
- *Domanda di allora.* Come nello standalone, il cookie di sessione vale finché l'account è
  attivo e la sua versione non cambia: una copia del cookie presa prima dell'uscita continua a
  valere anche dopo l'uscita da quel browser. Oggi l'unica revoca è disattivare l'account o «chiudi
  tutte» (ACC-12, che arriva con l'amministrazione). Alternative:
  - **parità** (com'è ora);
  - **durata massima** della sessione (per esempio 30 giorni, poi si rientra);
  - **tabella delle sessioni** sul server: l'uscita revoca quella sessione, il titolare vede e
    chiude i dispositivi.

---

## 9. Metodo di lavoro

Riuso il metodo dello standalone (`AGENTS.md`, «Work Guidance»), adattato al Go:

Da T1 il lavoro procede per tappa, non per singola slice: il modo di lavorare (chi fa cosa, quando
ci si ferma, cosa si registra dopo ogni slice) è in `docs/SVILUPPO.md`, «Modo di lavorare: via per
tappa». Le tappe autorizzate di volta in volta le dice Stefano nel via
(`~/Condivisi/GestRip-Go/prompt-via-area.md`, solo per l'elenco).

- **Una slice per sessione**, con fonte, confine di accettazione e voci dell'inventario dichiarati
  all'inizio, in `docs/slices/NNN-nome.md`.
- **TDD:** prima il test che fallisce, poi il codice. La ricevuta dice quanti test erano rossi.
- **Due livelli:**
  - *completo* per dati e schema, privacy, soldi, ruoli, autenticazione, audit, rotte pubbliche,
    link e cancellazioni: controllo delle mutazioni, review indipendente da un'altra sessione,
    ricevuta;
  - *leggero* per layout, CSS e testi: TDD e precommit.
- **Precommit:** `gofmt`, `go vet`, `staticcheck` a versione fissata, test, gitleaks, script di
  copertura. Tutto sotto
  `systemd-run --user --scope -p CPUQuota=800% -p MemoryMax=16G nice -n 19`.
- **Ricevuta di completamento** in fondo al file della slice, con commit, test, mutazioni,
  review, copertura e prove a scatola chiusa. Un commit per slice, poi push su `origin`.
- **Handoff** in `docs/handoff/` quando serve, committato con la slice.
- **Mai:** toccare lo standalone (solo `git show go-baseline:…`), la produzione, i servizi di
  pc-fisso o i dati veri senza permesso; usare `sudo` o installare pacchetti di sistema senza
  chiedere.

---

### Fonti esterne consultate

- Tailscale, «Tailscale Serve» (intestazioni d'identità solo per la tailnet, non per Funnel):
  https://tailscale.com/kb/1312/serve
- Caso pubblico su `X-Forwarded-For` e `Tailscale-Funnel-Request` dietro Funnel (da verificare
  dal vivo in T1): https://github.com/akashnaren/raspberry-pi-fun/pull/111
- Stato delle librerie: API di GitHub, letta il 30/10/2026.
