# 209 — Lo strumento che prepara e firma il pacchetto (T5.3, D-213)

- **Via:** via notturno del 18/12/2026 dell'Orchestratore (tetto 5); 4ª slice del giro, dopo 219, 220 e 205b.
- **Decisioni:** **D-213** (coordinatore, 18/12/2026): perimetro della slice, con le aggiunte decise durante la slice:
  - `chiave-nuova` rifiuta dentro un repo git e su una cartella che non sta su un dispositivo rimovibile (D-201: la
    privata mai su disco fisso); stampa key id, pubblica e privata cifrata per la copia su carta; stdout deve essere un
    terminale;
  - `crea` legge la privata senza copiarla da nessuna parte, nemmeno nei temporanei; chiave dentro un repo git →
    rifiuto; chiave fuori da una chiavetta → solo un avviso;
  - password di almeno **12 caratteri**, solo dal terminale; nel README non sullo stesso foglio della chiave;
  - disco USB che si dichiara fisso → rifiuto con «usa una chiavetta vera»;
  - «programma vero» = il binario vero di `tools/pacchetto` con un pty e una password finta, più `gestrip
    verifica-pacchetto` vero che rifiuta; nessun build di `gestrip` con chiavi cambiate; niente minisign di sistema;
  - notices: sezione «strumenti non distribuiti»; `golang.org/x/term` resta v0.47.0 (la v0.49.0 vorrebbe x/sys
    v0.51.0 e cambierebbe la x/sys dentro `gestrip`);
  - dumpable=0, mlock, segnali gestiti per tutto il comando, README riordinato (correzioni della revisione);
  - niente banco docker (non tocca `serve`).
- **Voci:** nessuna cambia stato (OPS-23 «aggiornamento firmato» resta aperta fino alla 211 e alla chiave vera).
- **Modelli:** tutto Opus. Implementatore e revisore sottoagenti; check e ricontrollo delle mutazioni il capo-slice.

## Cosa cambia
- **`tools/pacchetto/`** (nuovo): un binario a parte, che non entra in `gestrip` (chi ha il programma del negozio non
  ha lo strumento di firma). Uscite: 0 riuscito, 1 rifiuto o errore (`pacchetto: …`), 2 uso sbagliato.
  - **`chiave-nuova -out CARTELLA`:** coppia Ed25519 (`minisign.GenerateEdDSAKey`), privata cifrata con la password
    (scrypt di minisign), pubblica in chiaro, nei formati di minisign. Rifiuta: stdout non terminale, dentro un repo
    git (cerca `.git` salendo; un repo bare non si riconosce, scritto nel commento), cartella non su un dispositivo
    rimovibile, file già esistenti, password sotto i 12 caratteri o diverse fra le due domande. I due file si scrivono
    in temporanei sulla chiavetta e si rinominano, prima la pubblica e poi la privata: mai una privata senza pubblica.
    Alla fine stampa key id, chiave pubblica e privata cifrata per la copia su carta.
  - **«Rimovibile»:** da `st_dev` della cartella (non da `mountinfo`, così i sottovolumi non confondono) a
    `/sys/dev/block/MAJ:MIN`; da una partizione si sale al disco; con un solo dispositivo sotto (LUKS) si scende a
    quello; passa solo con `removable == 1`. Si rifiuta tutto ciò che non si riesce a stabilire: major 0 (tmpfs,
    btrfs, rete, overlay, NTFS via FUSE), RAID o LVM su più dischi, `removable` mancante. Dischi, SSD USB e chiavette
    che si dichiarano fisse vengono rifiutati: il README dice di provare un'altra chiavetta o di formattarla
    FAT32/exFAT.
  - **`crea -versione V -da CARTELLA -chiave FILE -out CARTELLA`:** prima tutti i controlli (chiave: repo git →
    rifiuto, non su chiavetta → avviso «ATTENZIONE»; cartella che conterrà `-out` esistente; `-out` mai dentro `-da`,
    anche attraverso un collegamento; `-out` non esistente), poi la copia della cartella preparata senza seguire
    collegamenti (rifiuta collegamenti simbolici, file speciali, cartelle vuote, `manifest.json`/`.minisig` nella
    radice, la chiave privata dentro la cartella, anche come collegamento fisico; un file sostituito fra l'elenco e
    la copia si rifiuta), il `manifest.json` (formato 1, canale dalla versione, `creato` RFC 3339 UTC, ordine stabile,
    dimensione e SHA-256 dei byte copiati, `eseguibile` dai bit x), **solo dopo** password, decifratura e firma
    Ed25519 **prehashed** (`ED`, con `minisign.NewReader` + `Reader.SignWithComments`: `minisign.SignWithComments`
    fa la firma vecchia `Ed`) con commento fidato `gestrip <versione> <canale>`, e la **riverifica** con
    `pacchetto.Verifica` contro un «programma» `0.0.0-beta.1` (la più piccola versione valida: un pacchetto
    `0.0.0-beta.1` si rifiuta). I nomi che la 208 non accetta li rifiuta la riverifica, con il messaggio della 208.
    Si scrive in una temporanea accanto e si rinomina con `RENAME_NOREPLACE`; cartelle 0755, file 0644/0755 con
    qualunque umask. La privata si legge dal file in memoria e non si scrive da nessuna parte.
  - **`verifica -chiave-pubblica FILE -versione-programma V CARTELLA`:** la verifica della 208 con una chiave data.
    `gestrip` continua a usare solo le chiavi incorporate (oggi vuote).
  - **Password:** solo dal terminale senza eco (`golang.org/x/term`), mai da argomenti, ambiente o pipe; senza
    terminale il comando si rifiuta.
  - **Protezioni della memoria:** all'avvio `PR_SET_DUMPABLE=0` (niente core dump né ptrace) e
    `debug.SetTraceback("none")`; `mlock` dei buffer della chiave in chiaro e della password (se fallisce, avviso).
  - **Segnali** (SIGINT, SIGTERM, SIGQUIT, SIGHUP) per tutto il comando: terminale con l'eco rimessa, temporanei tolti,
    uscita 1.
  - **Build tag `pacchettotest`** (`prova_pacchettotest.go`): spegne il controllo «rimovibile» solo nel binario di
    prova, che a ogni avvio stampa «BINARIO DI PROVA». Il binario normale non ha né opzioni né variabili per
    spegnerlo; un test controlla i sorgenti senza tag (`go list`) e rifiuta assegnazioni a `controllaRimovibile` e
    letture dell'ambiente fuori da quel file.
  - **`README.md`:** la procedura per Stefano, da seguire da solo: preparare la chiavetta, creare la chiave vera
    (comandi esatti, percorsi fra virgolette), copia su carta (key id, pubblica, privata cifrata; la password su un
    foglio separato), firmare un pacchetto (build di `gestrip` con `-ldflags -X …versione.Versione=…`, `crea`,
    `verifica`), dove va la chiave pubblica (in `chiaviFidate` con un commit che lui vede, slice futura su sua
    richiesta), cosa fare se si perde la chiavetta e come ripristinare da carta con una prova completa (`crea` di
    prova e `verifica`). Avvisi: niente tmux/herdr con lo storico salvato mentre si crea la chiave; firmare con poca
    memoria occupata (sul PC c'è uno swap non cifrato).
- **`tools/notices`:** sezione nuova «Strumenti non distribuiti» per i moduli linkati in `./tools/pacchetto`
  (minisign, x/crypto, x/sys, x/term v0.47.0, BSD-3-Clause), controllata come quella di `gestrip` (voce mancante o in
  più → rosso). `THIRD_PARTY_NOTICES` rigenerato.
- `go.mod`/`go.sum`: `golang.org/x/term v0.47.0` (chiede x/sys v0.49.0, uguale a quella di oggi; `go mod tidy`
  pulito). **govulncheck** nella CI gira su `./...` (`.github/workflows/ci.yml`, job `vulnerabilita`), quindi copre
  anche `tools/pacchetto`.
- `docs/SVILUPPO.md`: sezione «Strumento dei pacchetti (slice 209, D-213)» e una riga nella sezione «Licenze».

## File toccati
`tools/pacchetto/main.go`, `password.go`, `luogo.go`, `chiave.go`, `crea.go`, `verifica.go`, `pulizia.go`,
`prova_pacchettotest.go`, `pacchetto_test.go`, `programma_linux_test.go`, `README.md` (nuovi);
`tools/notices/notices.go`, `elenco.go`, `notices_test.go`, `THIRD_PARTY_NOTICES`, `go.mod`, `go.sum`,
`docs/SVILUPPO.md`. `internal/pacchetto` non è toccato.

## Test
- **Non nati rossi, come scelta concordata col coordinatore:** la prima parte dello strumento è stata scritta senza
  test rossi prima del codice; al loro posto l'implementatore ha fatto girare le mutazioni (sotto). Nelle correzioni i
  test nuovi sono nati rossi: le prove della sezione strumenti di `tools/notices` (non compilavano, poi la verifica del
  repo è caduta finché non si è rigenerato) e `TestCreaPermessiConUmaskStretta` (manifest e firma uscivano 0600).
- **Unità:** manifest byte per byte; rifiuti (collegamento, FIFO, nome cattivo, `-out` esistente o dentro `-da` via
  collegamento, genitore mancante, password sbagliata, corta (0 e 11) e da 12 accettata, chiave non cifrata o
  SLH-DSA, cartella non rimovibile, chiave o cartella in un repo git, file della chiave già esistenti, stdout non
  terminale); sysfs finto (partizione, LUKS, nvme, RAID, `removable` mancante, tmpfs); beta e stabile; riverifica e
  firma rifiutata con un'altra chiave; la privata in nessun file, nemmeno nella temporanea e in `TMPDIR`; file
  scambiato prima della copia; cartella comparsa durante la scrittura; avviso per la chiave non su chiavetta; pubblica
  stampata uguale al file `.pub`; vettori di prova di aead.dev/minisign (le firme di minisign 2.0 non sono
  deterministiche: si confrontano algoritmo `ED`, key id, commenti e verifica).
- **Programma vero (D-213):** il test compila `tools/pacchetto` (con e senza tag) e lo lancia con un pty aperto da
  `/dev/ptmx` (ioctl di x/sys, nessuna libreria nuova): `chiave-nuova` col binario di prova (la seconda volta «esiste
  già»), `crea` col binario normale (senza terminale → 1, password sbagliata → 1, giusta → 0), `verifica` → 0, stessa
  versione → 1. L'eco letta dal lato padrone non contiene la password e l'eco è riaccesa all'uscita; SIGINT alla
  seconda domanda di `chiave-nuova` e SIGTERM alla domanda di `crea` (temporanea tolta); stdout di `chiave-nuova`
  fuori dal pty → rifiuto. Il binario normale rifiuta una cartella temporanea prima di chiedere la password e non
  contiene «BINARIO DI PROVA». Poi `gestrip` vero compilato con `Versione=1.0.0`: `verifica-pacchetto` sullo stesso
  pacchetto esce con 1 e «nessuna chiave di firma nel programma: aggiornamenti disattivati».

## Per il manuale
- La chiave per firmare gli aggiornamenti si crea una volta sola, su una chiavetta USB, con `pacchetto chiave-nuova`;
  la password (almeno 12 caratteri) si scrive solo nel terminale, due volte.
- Su un foglio vanno key id, chiave pubblica e privata cifrata; la password va su un foglio separato.
- A ogni versione: si costruisce `gestrip` con il numero di versione, si prepara la cartella, poi `pacchetto crea` e
  `pacchetto verifica`.
- Finché la chiave pubblica non entra in `gestrip`, ogni pacchetto si rifiuta.
- Il manuale del negozio non cambia: lo strumento lo usa solo chi prepara le versioni.

## Revisione (sottoagente Opus, sola lettura)
- **ALTA:** nessuna. Verificati senza problemi: firma `ED` (dal sorgente di minisign v0.4.0), commento fidato esatto,
  manifest coerente con la 208, impronte sui byte copiati, `RENAME_NOREPLACE`, `go mod tidy`.
- **MEDIA (7, corrette):** `crea` non guardava dove sta la chiave (ora rifiuto nel repo git, avviso fuori da una
  chiavetta); privata cifrata stampata anche su stdout non terminale; swap e core dump (dumpable=0, mlock); segnali
  solo durante la password (terminale senza eco con SIGQUIT, temporanei firmati e privata senza pubblica dopo un
  Ctrl-C); test che non provava l'eco del pty; README con la chiavetta tolta prima di usare la pubblica; ripristino da
  carta senza una prova della privata.
- **BASSE (corrette o annotate):** ordine di `crea` (password dopo la copia), genitore di `-out`, collegamenti in
  `dentro()`, permessi delle cartelle con umask, repo bare (annotato), chiavette fisse o NTFS/btrfs nel README,
  virgolette nei percorsi, guardia del build tag. La password a 16 caratteri proposta dal revisore resta a 12
  (decisione del coordinatore).

## Mutazioni
- Implementatore, prima parte: firma non prehashed (5 test rossi), controllo git tolto, controllo del collegamento
  fisico alla chiave tolto, `eseguibile` sempre falso, dalla partizione non si sale al disco: tutte uccise.
- Implementatore, correzioni: le 10 indicate dalla revisione (lettura con eco, senza `term.Restore`, senza
  `signal.Notify`, senza `SameFile`, senza i `Chmod`, privata in `os.TempDir()`, controllo spento da una variabile,
  pubblica stampata sbagliata, `Renameat2` → `syscall.Rename`) uccise; sopravvive `Renameat2` → `os.Rename`,
  equivalente nei test (in Go `os.Rename` rifiuta già una cartella esistente; resta solo la finestra di corsa).
- Capo-slice, ricontrollo: 4 (minimo 11 invece di 12, chiave nel repo git accettata in `crea`, avviso «non su
  chiavetta» tolto, controllo di stdout tolto): tutte uccise.

## Check
`scripts/check` verde due volte (prima e dopo le correzioni). Niente banco docker (D-213).

## In lista
- Fra la pulizia fatta al segnale e `os.Exit` resta una finestra di microsecondi in cui il lavoro va avanti (niente
  lucchetto generale).
- `PR_SET_DUMPABLE` non ha un test; la chiave in chiaro passata per valore alla firma lascia copie sullo stack che
  `mlock` non copre.
- L'intestazione di `THIRD_PARTY_NOTICES` parla solo di `gestrip`: da aggiornare con le sezioni BERT e strumenti.
- Il testo della 208 dice che `pacchetto.Verifica` c'è «per i test»: ora la usa anche lo strumento.
- La chiave pubblica vera in `chiaviFidate`: slice futura, su richiesta di Stefano, dopo che ha creato la chiave.

## Misure dei sottoagenti
- Implementatore: Opus, circa 186k token e 12 minuti la prima parte, circa 272k token e 12 minuti le correzioni.
  LSP: una chiamata (riferimenti di `pacchetto.Verifica`: il codice di produzione di `gestrip` non la usa).
- Revisore: Opus, circa 113k token, 4 minuti.
