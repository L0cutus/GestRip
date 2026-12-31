# deploy/

Unità systemd di GestRip e lo script che le posa. Dalla slice 225a (D-236) le copia in `/etc/systemd/system/` e le
accende `posa.sh` (sezione «posa.sh» più sotto). Un test (`internal/scambio/deploy_test.go`) controlla le righe chiave
dell'aiutante e che i percorsi siano gli stessi delle costanti del codice; `cmd/gestrip/posa_deploy_test.go` fa lo
stesso per `gestrip.service` e `posa.sh`. Regole in `docs/SVILUPPO.md`, «Aiutante dello scambio (slice 211b, D-214)» e
«Posa su Ubuntu già installato (slice 225a, D-236)».

- `gestrip.service` (slice 225a): `gestrip serve`, il programma del negozio, come utente `gestrip`; sezione
  «gestrip.service» più sotto.

- `gestrip-scambio.path`: guarda `/var/lib/gestrip/scambio/richiesta.json` con `PathExists=` e avvia il servizio.
- `gestrip-scambio.service`: oneshot, root, `ExecStart=/opt/gestrip/current/bin/gestrip scambio`.
- `gestrip-notte.timer` e `gestrip-notte.service` (slice 213b, D-229): alle 23:00 `gestrip notte`, l'aggiornamento
  prenotato dal titolare con «Aggiorna stanotte»; sezione «gestrip notte» più sotto (un test in
  `cmd/gestrip/notte_deploy_test.go`).

Perché ogni riga del servizio:

- `Type=oneshot`: un giro e via.
- **Nessun `User=`, nemmeno `User=root`** (D-239): senza, un servizio di sistema gira comunque da root, che serve per
  scrivere in `/opt/gestrip`, fermare e avviare `gestrip.service` e lanciare il binario nuovo come utente del servizio.
  Con `User=` indicato (anche root) e almeno un vincolo che usa seccomp (qui `PrivateDevices`, `ProtectKernel*`,
  `RestrictSUIDSGID`, `LockPersonality`, `SystemCallArchitectures`) systemd toglie CAP_SETUID al processo, e con
  `NoNewPrivileges=yes` l'aiutante non la riprende: ogni lancio come utente del servizio dà «operation not permitted»
  (cosa è misurato e cosa letto nel sorgente di systemd: `docs/slices/217a-prova-aggiornamenti-vm.md`). Un
  test vieta anche `Group=`, `SupplementaryGroups=`, `DynamicUser=` e `AmbientCapabilities=`; la prova con systemd vero
  gira in CI (`docs/SVILUPPO.md`, «Aiutante dello scambio»).
- `ExecStart` fisso, senza argomenti né `Environment=`: un binario root non prende percorsi da fuori.
- `TimeoutStartSec=105min` (`scambio.TempoMassimoAiutante`, slice 212): la copia (fino a 16 GiB), fermata (3 minuti
  al più), copia del database di prima (`TempoCopiaDatabase`, 15 minuti al più), `start --no-block` e l'attesa della
  nuova (`TempoAvvio`, 15 minuti) e, se la nuova non risponde, il ritorno: fermata, rinomine, avvio e attesa della
  vecchia (altri 15 minuti), un'eventuale fermata. Un oneshot senza tetto resterebbe appeso per sempre. Allo scadere
  systemd manda SIGTERM: prima dello scambio l'aiutante avvia la vecchia e registra «fallito-prima»; dopo, avvia la
  versione di `current` e registra «fallito: interrotto»; durante l'attesa della vecchia ferma il servizio, registra «fallito» e lo
  riaccende, oppure, se il comando non aspetta più, lo riaccende e lascia «ritorno-in-corso», che finisce la ripresa. Se è il PC che si
  spegne, dal cambio di versione in poi non scrive nessun esito: si finisce alla prossima accensione.
  Se il comando muore durante una di queste due attese e `serve` mostra la pagina di blocco, l'aiutante smette subito, con codice 1 e senza
  esito: nel giornale di systemd risulta «failed», ed è normale. `gestrip-scambio.path` lo fa ripartire una volta per la ripresa (slice 291).
- `UMask=0077`: file nuovi solo di root; l'aiutante mette a mano i permessi che servono (0755/0644 per la versione,
  0644 per lo stato, che la 211c legge).
- `LimitCORE=0`: niente core dump.
- `NoNewPrivileges=yes`: l'aiutante non guadagna privilegi con exec. Il passaggio all'utente del servizio per
  `gestrip versione` e per la copia del database vuole CAP_SETUID già fra i permessi effettivi: c'è solo perché manca
  `User=` (riga sopra). `systemctl` parla con systemd via D-Bus senza setuid.
- `PrivateTmp=yes`, `ProtectHome=yes`: l'aiutante non ha niente da fare in `/tmp` né nelle home; un pacchetto lì non
  si vede (la cartella sorgente deve stare altrove, di norma sotto `/var/lib/gestrip`).
- `ProtectSystem=strict` con `ReadWritePaths=` solo `/opt/gestrip` (versioni e `current`; dalla 216a l'aiutante a inizio
  giro toglie anche le versioni vecchie, `aggiorna.PotaVersioni`: nessun permesso in più), `/var/lib/gestrip-scambio`
  (stato e lucchetto) e `/var/lib/gestrip` (dalla 212; prima solo `/var/lib/gestrip/scambio`, per togliere la
  richiesta). La cartella dei dati intera è il minimo per il ritorno: rinominare `gestrip.db`, `-wal`, `-shm` e
  `-journal` e portare la copia al posto del database cambia le voci della cartella, quindi la vuole scrivibile (un
  `ReadWritePaths=` sul solo file sarebbe un montaggio, e un punto di montaggio non si rinomina: EBUSY); e la copia
  la fa un figlio dell'aiutante (stesso spazio dei montaggi) che scrive in `scambio-prima/` e apre il database in WAL
  (crea `-wal` e `-shm` accanto). Root non apre mai SQLite. Dentro la cartella dei dati `InaccessiblePaths=-/var/lib/gestrip/secrets` e
  `ReadOnlyPaths=-/var/lib/gestrip/cache`: né l'aiutante né la copia del database li usano (la copia apre solo
  `gestrip.db` e scrive solo in `scambio-prima/`; la chiave che rinnova è nella tabella `segreti` del database, non in
  `secrets/`); il `-` iniziale tollera una cartella che non c'è. **`/var/lib/gestrip/media` non è più in sola lettura
  (214):** `gestrip torna-indietro` mette da parte l'archivio media con collegamenti fissi in
  `messi-da-parte/<data>-<id>/media/`, e `link()` da un montaggio in sola lettura (quello che `ReadOnlyPaths` fa con
  un bind mount) fallisce con EXDEV anche sullo stesso disco. Si perde la garanzia del kernel che un aiutante
  compromesso o sbagliato non scriva nei media; resta quella del codice (dentro media solo lettura dei nomi, `fstatat`
  senza seguire e `linkat` senza `AT_SYMLINK_FOLLOW`, mai aperture per scrittura né creazioni; un test confronta
  l'archivio prima e dopo) ed è accettabile perché l'aiutante gira già da root con tutta la cartella dei dati
  scrivibile (database compreso), quindi la sola lettura su media non proteggeva i dati più importanti. Il resto è in sola lettura, compreso
  `/run`: il collegamento al socket di systemd per `systemctl` funziona lo stesso (un socket non è un file che si
  scrive), e `--no-ask-password` evita gli agenti delle password.
- `PrivateDevices=yes`: un `/dev` minimo (`/dev/null` per lo stdin di `versione` c'è); niente dischi né altri
  dispositivi. Non tocca D-Bus; il cambio d'utente funziona solo perché manca `User=` (sopra).
- `ProtectKernelTunables=yes`, `ProtectKernelModules=yes`, `ProtectControlGroups=yes`: `/proc/sys`, `/sys` e i cgroup
  in sola lettura, niente moduli. `systemctl` chiede a systemd via D-Bus, non scrive i cgroup; `/proc/<pid>/exe` per
  il controllo del processo resta leggibile.
- `RestrictSUIDSGID=yes`: non si possono creare file setuid/setgid; l'aiutante mette solo 0755 e 0644. Da
  solo non impedisce il cambio d'utente di `versione`, ma con `User=` sì (sopra).
- `LockPersonality=yes`, `SystemCallArchitectures=native`: niente cambi di personalità né chiamate di sistema di
  un'altra architettura; il binario è nativo.
- Volutamente **non** ci sono `PrivateNetwork=` (la salute è su `127.0.0.1` dell'host), `PrivateUsers=` (il cambio
  d'utente vero di `versione`), `User=`, `DynamicUser=` e le altre righe sull'utente (vedi sopra).
  `CapabilityBoundingSet=`, `RestrictAddressFamilies=`, `SystemCallFilter=` e `RestrictNamespaces=` non sono vietati ma
  si aggiungono solo dopo la prova sulla macchina vera (217, T5.4): servono il cambio d'utente, la lettura della
  cartella del pacchetto dell'utente del servizio, D-Bus su socket Unix e TCP su loopback.
- **Tetto di avvii**: `PathExists=` fa riscattare l'unità finché la richiesta c'è; l'aiutante la toglie sempre (tranne
  con la cartella che è un collegamento o con il lucchetto preso), perché dopo il tetto di systemd (`StartLimitBurst`
  del servizio, `TriggerLimitBurst` della path) la path resta ferma anche per le richieste buone fino a
  `systemctl reset-failed`. La 211c deve avere un tempo massimo d'attesa dell'esito.
- **Vincolo per la T5.4**: il `TimeoutStartSec` di `gestrip.service` deve stare sotto il `TempoAvvio` dell'aiutante
  (15 minuti, `internal/scambio`); dalla 225a è 10 minuti, con un test.
- **Vincolo per la T5.4 (porte, slice 221, D-218)**: `tailscale serve` punta a `http://127.0.0.1:27101` (faccia
  interna) e `tailscale funnel` a `http://127.0.0.1:27102` (faccia pubblica), le porte di default di `serve`. Stanno
  fuori dall'intervallo effimero di Linux (32768-60999), come i sidecar (27301 estrazione e 27302 trascrizione negli
  esempi; 27303 è di `-candidato`, 27304 del programma BERT della 220); `serve` rifiuta all'avvio una faccia dentro
  l'intervallo letto da `/proc/sys/net/ipv4/ip_local_port_range`, quindi un intervallo che copre tutto (1024-65535)
  blocca ogni avvio finché non si restringe. La salute che aspetta l'aiutante è
  `127.0.0.1:27101` fissa (`scambio.IndirizzoSalute`): se la riga `ExecStart` cambia `-interna`, cambia anche la
  costante.

Le cartelle `/var/lib/gestrip-scambio` (root, 0755: lo stato lo legge la 211c), `/var/lib/gestrip` (dell'utente del
servizio, non scrivibile da gruppo e altri: dalla 212 l'aiutante lo controlla prima della copia e del ritorno, e
`gestrip aggiorna` prima del backup) e `/var/lib/gestrip/scambio` (dell'utente del servizio, 0700) le crea
l'installazione (dalla 225a `posa.sh`): con `ReadWritePaths=` una cartella che manca fa fallire l'avvio, apposta.

## gestrip notte (slice 213b, D-229)

Regole in `docs/SVILUPPO.md`, «Aggiorna stanotte (slice 213b, D-229)» e, dalla 215b (D-231), «Torna indietro stanotte
(slice 215b, D-231)»: le stesse due unità fanno anche il ritorno alla versione di prima prenotato dalla pagina, con il
percorso di `gestrip torna-indietro -conferma`. Perché ogni riga del timer:

- `OnCalendar=*-*-* 23:00:00`: ogni giorno alle 23:00 dell'ora del PC (in negozio quella di Roma). È dentro la
  finestra d'installazione della D-215 anche nei giorni di apertura (dalle 21:00) e lascia più di 7 ore prima delle
  06:30; la finestra la ricontrolla comunque `gestrip notte`, con `MargineApertura`. Un test la lega a
  `prenotazione.Ora` (il testo della pagina) e la fa normalizzare da `systemd-analyze calendar`, se c'è.
- `Persistent=false`: con il PC spento alle 23:00 quella notte si salta (con il PC sospeso no: vedi il limite al
  punto 5 della T5.4); all'accensione non si recupera, perché
  potrebbe essere mattina a negozio aperto (la finestra rifiuterebbe, ma un avvio con backup a quell'ora non serve).
  La prenotazione resta e parte la notte dopo; la pagina dice al titolare di lasciare il PC acceso.
- Nessun `RandomizedDelaySec=`: l'ora la dice la pagina, e c'è un PC per negozio (nessun server da proteggere da una
  folla: il download è già fatto di giorno, al minuto della macchina).
- `Unit=gestrip-notte.service`, `WantedBy=timers.target`.

Perché ogni riga del servizio:

- `Type=oneshot`: un giro e via; senza prenotazione `gestrip notte` esce subito con 0 senza scrivere niente.
- `User=gestrip`: l'utente del servizio di GestRip (decisione C della T5.4, slice 225a), il proprietario di
  `/var/lib/gestrip` (mai root: `gestrip notte` rifiuta root come `gestrip aggiorna`; giornale, lucchetti, prenotazione
  e richiesta dello scambio devono essere suoi, e l'aiutante prende come utente del servizio il proprietario della
  cartella dello scambio). Lo crea `posa.sh`; è lo stesso di `gestrip.service`.
- `ExecStart=/opt/gestrip/current/bin/gestrip notte`, senza argomenti né `Environment=`: i percorsi sono fissi nel
  codice (`gestrip aggiorna` rifiuta anche i segreti nell'ambiente), e il binario è quello della versione corrente
  (`gestrip aggiorna` vuole che `current` sia la versione lanciata).
- `TimeoutStartSec=300min` (`tempoMassimoNotte`, dalla 215b il massimo fra `tempoMassimoAggiornaNotte` e
  `tempoMassimoRitornoNotte`, oggi uguali: aggiorna e torna-indietro hanno lo stesso tetto e la stessa attesa; il
  controllo del marcatore della versione di prima, al più 5 secondi, sta dentro il tetto): 3 ore di tetto dall'avvio
  alla richiesta di scambio
  (`tettoPrimaDellaRichiestaNotte`: controlli e backup verificato sulla chiavetta; oltre, il backup si ferma, il
  giornale si chiude «fallita con ritorno pulito» e la richiesta non si scrive) + 110 minuti d'attesa dell'esito
  (`tempoAttesaEsito`) + 10 di margine. Il SIGTERM di systemd allo scadere non può quindi arrivare durante l'attesa,
  dove lascerebbe il giornale senza esito e GestRip fermo la mattina. Un test tiene la riga uguale alla costante, la
  costante uguale al massimo dei due giri e ciascun giro uguale a tetto + attesa + margine. Il backup del negozio oggi dura minuti; il tetto lascia posto a un archivio molto più grande.
- `UMask=0077`: file nuovi solo dell'utente del servizio (giornale, prenotazione, richiesta 0600 come la vuole
  l'aiutante, archivi del backup).
- `LimitCORE=0`: niente core dump (il processo tiene in memoria i segreti del negozio, come `serve`).
- `NoNewPrivileges=yes`: nessun guadagno di privilegi con exec; `gestrip notte` non lancia programmi setuid.
- `PrivateTmp=yes`, `ProtectHome=yes`: niente da fare in `/tmp` (le cartelle temporanee del backup stanno nella
  cartella dei dati) né nelle home.
- `ProtectSystem=strict` con `ReadWritePaths=/var/lib/gestrip -/media/gestrip-backup`: tutto in sola lettura tranne la
  cartella dei dati (database e `-wal`, giornale e lucchetti, `prenotazione.json`, la cartella dei download con il
  suo lucchetto, le cartelle temporanee del backup e, dentro, la cartella della richiesta dello scambio
  `/var/lib/gestrip/scambio`) e la chiavetta dei backup. `/opt/gestrip`, `/etc/gestrip` e lo stato dell'aiutante
  `/var/lib/gestrip-scambio` si leggono soltanto. **La chiavetta deve stare in `ReadWritePaths`:** con
  `ProtectSystem=strict` ogni montaggio presente all'avvio viene rimontato in sola lettura, e il backup lo rifiuterebbe
  («montata in sola lettura», letto da `/proc/self/mountinfo`). Il percorso è quello di `backup_chiavetta` in
  `/etc/gestrip/apparecchio.conf` (qui l'esempio del file, `/media/gestrip-backup`): **li tiene uguali `chiavetta.sh`**;
  `gestrip notte` confronta `backup_chiavetta` con questa cartella (`chiavettaDellUnità`) e, se sono diverse,
  rimanda con «… può scrivere solo in /media/gestrip-backup: chiama il tecnico». Il
  `-` iniziale: una chiavetta mai montata (il punto di montaggio non c'è) non fa fallire l'avvio; il rifiuto lo dà
  `gestrip notte` («la chiavetta dei backup non si può usare») e la prenotazione resta con il motivo. Niente
  `InaccessiblePaths=` sui segreti: il backup cifra con la chiave in `/var/lib/gestrip/secrets`.
- `PrivateDevices=yes`: un `/dev` minimo. Non impedisce di usare la chiavetta già montata: il backup la apre per
  percorso, e i controlli (`backup.ControllaChiavetta`) guardano dispositivo e inode con `stat` e la sorgente
  `/dev/…` come testo in `/proc/self/mountinfo`, senza aprire il dispositivo. Il montaggio lo fa il sistema fuori
  dall'unità (`chiavetta.sh`); una chiavetta montata dopo l'avvio arriva nell'unità perché i montaggi dell'host si propagano
  (provato nella 230).
- `ProtectKernelTunables=yes`, `ProtectKernelModules=yes`, `ProtectControlGroups=yes`, `RestrictSUIDSGID=yes`,
  `LockPersonality=yes`, `SystemCallArchitectures=native`: come l'aiutante, niente di tutto questo serve a
  `gestrip notte`.
- Volutamente **non** ci sono `Restart=` (un giro solo per notte: un fallimento resta nel giornale e nella
  prenotazione), `DynamicUser=` (l'utente deve essere il proprietario dei dati), `Requires=`/`After=` su
  `gestrip.service` (lo ferma e lo riavvia l'aiutante). `PrivateNetwork=`, `CapabilityBoundingSet=`,
  `SystemCallFilter=` e simili si aggiungono solo dopo la prova sulla macchina vera (217).
- **Misurato** (22/12/2026, pc di sviluppo): `systemd-analyze verify` sulle due unità segnala solo che
  `/opt/gestrip/current/bin/gestrip` non c'è (niente su `User=` o sulle altre righe); per questo non è un test.

**Per la T5.4:**

1. copiare `gestrip-notte.timer` e `gestrip-notte.service` in `/etc/systemd/system/` (fatto da `posa.sh` dalla 225a;
   `User=gestrip` è già il nome vero); il punto di montaggio di `backup_chiavetta` lo prepara `chiavetta.sh`;
2. `systemctl daemon-reload` e `systemctl enable --now gestrip-notte.timer` (si abilita il **timer**, non il servizio:
   il servizio non ha `[Install]`; fatto da `posa.sh`);
3. controllo: `systemctl list-timers gestrip-notte.timer` mostra la prossima partenza alle 23:00;
4. il fuso del PC deve essere quello del negozio (Europe/Rome): `OnCalendar` usa l'ora del PC, la finestra della
   D-215 quella di Roma;
5. **limite in lista (217/T5.4): la sospensione.** `Persistent=false` vale per il PC spento. Con il PC **sospeso**
   alle 23:00 un timer di calendario scaduto parte al risveglio; nei giorni di apertura vicino all'apertura la
   finestra della D-215 rifiuta prima di toccare niente (la prenotazione resta con il motivo), ma **nei giorni di
   chiusura la finestra è aperta tutto il giorno**, quindi l'aggiornamento (o, dalla 215b, il ritorno prenotato)
   partirebbe di giorno, al risveglio. Il PC non deve andare in sospensione la notte; da provare nella 217 (non
   corretto nella 213b né nella 215b). **Dalla 225a** `posa.sh` maschera i target del sonno e scrive il drop-in di
   logind che ignora tasti e coperchio (domanda B); la prova vera resta alla 225b.

## gestrip.service (slice 225a, D-236)

Regole in `docs/SVILUPPO.md`, «Posa su Ubuntu già installato (slice 225a, D-236)». Il nome del file è
`scambio.NomeServizio` (l'aiutante fa `stop` e `start --no-block` di questa unità) e quello di
`apparecchio.ComandoRiavvio` (`sudo systemctl restart gestrip`): un test li tiene uguali. Perché ogni riga:

- `StartLimitIntervalSec=5min`, `StartLimitBurst=20` (in `[Unit]`, dove systemd li vuole): un tetto che il giro dei
  riavvii non raggiunge mai. Con un riavvio ogni 30 secondi in 5 minuti ci stanno al più 11 avvii, 13 con i due
  dell'aiutante (la nuova versione e, nel ritorno, la vecchia). Se il tetto si raggiungesse, l'unità resterebbe
  «failed» e systemd rifiuterebbe anche lo `start` della versione vecchia nel ritorno automatico fino a
  `systemctl reset-failed`: il ritorno fallirebbe e il negozio resterebbe senza GestRip. Il tetto ferma solo una
  tempesta di avvii da fuori. Un test controlla che `StartLimitBurst` stia sopra intervallo / `RestartSec` + 3.
- `Type=exec`: systemd dà l'avvio per fatto quando il binario è partito; un binario che manca (un `current` rotto) è un
  avvio fallito e non un servizio «attivo» che muore subito. `serve` non manda `READY=1` (nessun `sd_notify` nel
  codice), quindi non `Type=notify`; che risponda lo controlla l'aiutante su `/healthz`.
- `User=gestrip`, `Group=gestrip`: l'utente del servizio (decisione C della T5.4), di sistema e senza login, creato da
  `posa.sh`; il proprietario di `/var/lib/gestrip`, lo stesso di `gestrip-notte.service`. Mai root.
- `ExecStart=/opt/gestrip/current/bin/gestrip serve`, senza argomenti né `Environment=`: i valori predefiniti di
  `serve` sono quelli del negozio (database `/var/lib/gestrip/gestrip.db`, configurazione
  `/etc/gestrip/apparecchio.conf`, facce `127.0.0.1:27101` e `127.0.0.1:27102`). La faccia interna è la salute che
  aspetta l'aiutante (`scambio.IndirizzoSalute`). Nessuna opzione che salti il controllo del volume cifrato: in negozio i dati stanno su LUKS
  (226), e senza volume cifrato `serve` non parte.
- `Restart=on-failure`, `RestartSec=30s`: un'uscita con errore o un segnale (anche il processo principale ucciso per
  memoria) riparte dopo 30 secondi, senza fine. Un guasto passeggero si ripara da solo, per esempio una porta presa per
  un attimo. Con il giornale fermo `serve` resta acceso con la pagina di blocco (slice 277) ed esce con errore appena il
  giornale cambia, e comunque ogni 10 minuti, così riparte da solo dopo che il tecnico l'ha risolto. Perciò «active» da solo non dice che GestRip
  lavora: lo dice `/healthz` («ok»). Uno stop (dell'aiutante, del tecnico, di systemd) non
  è un errore e non riparte. Per l'aiutante un servizio che si riavvia è «activating», non «failed». Nell'attesa della
  versione nuova dopo un aggiornamento, se systemd conta 3 riavvii (`NRestarts`, `scambio.RiavviiMassimi`) da quando
  l'aiutante aspetta e in quel momento il servizio aspetta il riavvio dopo (`auto-restart`) senza un processo vivo, l'aiutante fa subito il ritorno: circa un minuto e mezzo
  invece dei 15 minuti di `TempoAvvio` (D-254). Se in quella risposta c'è un processo vivo non scatta: potrebbe migrare il
  database. In ogni altra attesa (la vecchia nel ritorno, la versione di prima nel torna-indietro, l'attuale nel rientro) e
  se systemd non dice il conto, si aspetta fino al `TempoAvvio`. Un test controlla che 3 volte `RestartSec` stia ben sotto
  il `TempoAvvio`. A decidere è l'aiutante della versione **installata**: vale dall'aggiornamento dopo quello che porta
  questa regola.
- `TimeoutStartSec=10min`: sotto il `TempoAvvio` dell'aiutante (15 minuti, vincolo della 211b), così quando
  l'aiutante smette di aspettare e ferma, systemd ha già rinunciato all'avvio. Con `Type=exec` copre solo la partenza
  del binario (la migrazione del database avviene dopo, dentro l'attesa dell'aiutante); il vincolo resta vero anche se
  un giorno `serve` dirà `READY` dopo le migrazioni. Un test lo tiene sotto `scambio.TempoAvvio`.
- `TimeoutStopSec=2min`: sotto i 3 minuti di ogni comando `systemctl` dell'aiutante (`scambio.TempoSystemctl`): uno
  `stop` finisce sempre, al più con il SIGKILL di systemd, prima che l'aiutante rinunci al comando. Un test lo controlla.
- `MemoryMax=5G`, `MemorySwapMax=0`, `OOMPolicy=continue`: i limiti della slice 203 (D-206) per `serve`, il sidecar
  dell'estrazione e i figli delle foto, che stanno tutti in questa cgroup (`KillMode` resta quello predefinito,
  `control-group`). Con `continue` un figlio ucciso per memoria non ferma tutta l'unità.
- `UMask=0077`, `LimitCORE=0`: file nuovi solo dell'utente del servizio, niente core dump (il processo tiene i segreti
  del negozio), come `gestrip-notte.service`.
- `NoNewPrivileges=yes`, `PrivateTmp=yes`, `ProtectHome=yes`: `serve` non lancia programmi setuid, non usa le home e
  le sue cartelle temporanee stanno nella cartella dei dati.
- `ProtectSystem=strict` con `ReadWritePaths=/var/lib/gestrip -/media/gestrip-backup`: tutto in sola lettura tranne la cartella dei
  dati (database e `-wal`, media, cache, secrets, giornale e lucchetti, `prenotazione.json`, download, la richiesta dello
  scambio in `scambio/`) e la chiavetta dei backup. `/opt/gestrip` (dell'aiutante), `/etc/gestrip`, `/var/lib/gestrip-scambio` e la
  cartella dei modelli si leggono soltanto (i modelli li scarica `gestrip modelli` dalla console, fuori da questa unità). La
  chiavetta (slice 230): senza quel percorso, una già inserita all'avvio sarebbe in sola lettura e il backup la rifiuterebbe. Il `-`:
  senza la cartella GestRip parte lo stesso. Il resto in «chiavetta.sh».
- **Niente `PrivateDevices=`** (slice 230): con e senza, la chiavetta si vede uguale. Qui dentro gira anche l'AI del negozio, e un
  `/dev` minimo le nasconderebbe una scheda grafica (dedotto, non provato).
- `ProtectKernelTunables=yes`, `ProtectKernelModules=yes`, `ProtectKernelLogs=yes`, `ProtectControlGroups=yes`,
  `RestrictSUIDSGID=yes`, `LockPersonality=yes`, `SystemCallArchitectures=native`: `serve` legge da `/proc/sys` solo
  l'intervallo delle porte effimere e da `/sys` solo i dispositivi a blocchi per il controllo del volume cifrato, e non
  ne scrive nessuno.
- Volutamente **non** ci sono `PrivateNetwork=` (le facce su loopback, posta, Telegram, aggiornamenti),
  `PrivateUsers=`, `DynamicUser=` (l'utente deve essere il proprietario dei dati), `InaccessiblePaths=` (`serve` usa
  `secrets/`), `After=` su Tailscale (229) o sulla rete (posta e Telegram riprovano da soli). `CapabilityBoundingSet=`,
  `RestrictAddressFamilies=`, `SystemCallFilter=` e simili solo dopo la prova sulla VM (225b).
- `WantedBy=multi-user.target`: parte all'avvio della macchina.
- **Misurato** (23/12/2026, pc di sviluppo): `systemd-analyze verify deploy/gestrip.service` segnala solo che
  `/opt/gestrip/current/bin/gestrip` non c'è.

## posa.sh (slice 225a, D-236)

Posa GestRip su un Ubuntu già installato a mano. Regole in `docs/SVILUPPO.md`, «Posa su Ubuntu già installato (slice
225a, D-236)».

**Come si lancia** (dalla cartella del repo o da una copia di `deploy/`, perché le unità le prende accanto a sé):

```
sudo deploy/posa.sh [--avvia] CARTELLA   # una versione già estratta: bin/gestrip e i file accanto, come releases/<versione>
sudo deploy/posa.sh [--avvia] BINARIO    # il solo programma: diventa releases/<versione>/bin/gestrip
```

Senza `--avvia` (il caso normale) `gestrip.service` si abilita ma **non si avvia**: prima vanno messi i dati (import,
`docs/guida-import.md`, o ripristino da un backup, capitolo 11 del manuale), poi `sudo systemctl start gestrip`. La
posa lo dice alla fine. Con `--avvia` il servizio parte subito (per esempio rilanciando la posa quando i dati ci sono
già).

**Unità cambiate** (per esempio la correzione D-239): `gestrip aggiorna` non porta le unità. Su un PC già posato arrivano
rilanciando la posa con la cartella `deploy/` nuova e, come argomento, la **stessa versione** a cui punta `current`: le
unità diverse si riscrivono e systemd si ricarica.

**Cosa fa**, in quest'ordine, con una riga per ogni cosa fatta o già a posto («già fatto») e un riassunto alla fine:

1. l'utente di sistema `gestrip` (gruppo `gestrip`, shell `/usr/sbin/nologin`, home `/nonexistent` non creata), solo
   se manca;
2. le cartelle: `/opt/gestrip` e `/opt/gestrip/releases` root 0755, `/etc/gestrip` root 0755, `/var/lib/gestrip`
   `gestrip:gestrip` 0750, `/var/lib/gestrip/scambio` `gestrip:gestrip` 0700, `/var/lib/gestrip-scambio` root 0755.
   Una cartella nuova nasce come `<nome>.posa-tmp` con proprietario e permessi giusti e poi prende il nome con una
   rinomina: una posa interrotta non lascia mai la cartella vera di root (resta al più la temporanea vuota, che la
   posa dopo toglie). È più semplice di un messaggio che riconosca «cartella di root perché la posa si è fermata»: quel
   caso non può nascere. `secrets/` non si crea (la crea GestRip) e, se c'è, si controlla soltanto;
3. `/etc/gestrip/apparecchio.conf` (root 0644) solo se manca, con la sola riga `aggiornamenti_canale = stabile` e dei
   commenti: niente indirizzi (228, 229), niente chiavetta (la aggiunge `chiavetta.sh`), niente AI del negozio (231), nessun segreto. Uno che
   c'è si controlla soltanto, anche che l'utente `gestrip` lo possa leggere (`runuser -u gestrip -- test -r`). Se manca ma
   `current` c'è già, la posa si rifiuta (slice 292, D-298): uno nuovo, quasi vuoto, nasconderebbe che il file è sparito;
4. toglie i resti di una posa interrotta: `releases/.posa.tmp-*`, `.current.tmp-posa` e i file `*.posa-tmp` che la
   posa scrive, con una riga di log ciascuno (nomi solo della posa: `aggiorna` non li conosce e non li conta);
5. **`current` prima di tutto**: se c'è, deve puntare a `releases/<versione>` con lo stesso contenuto della versione
   data (è la stessa posa di prima: già fatto, niente si copia). Se punta a un'altra versione (o a un contenuto
   diverso) la posa si rifiuta **senza copiare niente**: non è un aggiornamento, per cambiare versione c'è
   `gestrip aggiorna`. In questo confronto, e in quello con una `releases/<versione>` che c'è già (punto 6),
   `manifest.json` e `manifest.json.minisig` **nella radice della versione** non contano (slice 261, D-256): li lascia
   lì l'aiutante quando installa un pacchetto, e la cartella data alla posa può non averli o averne altri. In una
   sottocartella, o se non sono file normali, contano come tutto il resto. Un errore del confronto è un rifiuto;
6. se `current` manca, la versione: copiata in una cartella temporanea dentro `releases/`, con i permessi
   dell'aiutante (cartelle ed eseguibili 0755, il resto 0644, tutto di root). Il numero lo dice il programma stesso
   (`gestrip versione`, prima riga), lanciato come `gestrip` e non come root. Poi `sync -f`, una rinomina in
   `releases/<versione>` e `sync -f` di `releases`. Se il nome della cartella è una versione deve essere la stessa.
   Una build di sviluppo («sviluppo») si rifiuta. La cartella si copia com'è: se contiene un manifest e una firma la posa
   li copia **senza verificarli**, quindi trovarli in `releases/<versione>` non prova che la versione sia stata
   verificata. Poi `current` → `releases/<versione>`: collegamento relativo sul
   nome temporaneo `.current.tmp-posa`, `sync -f` di `/opt/gestrip`, un controllo che `current` manchi ancora subito
   prima di `mv -T`, e un altro `sync -f`. **Limite:** `mv` non sa fare `RENAME_NOREPLACE` come `aggiorna.Scambia`,
   quindi fra il controllo e la rinomina resta una finestra in cui un `current` comparso verrebbe sostituito. È
   accettabile perché in quel momento nessun altro scrive `current`: senza `current` le unità non sono ancora
   installate da questa posa e l'aiutante dello scambio non può girare;
7. le cinque unità in `/etc/systemd/system/` (root 0644) solo se diverse, un solo `systemctl daemon-reload` se ne è
   cambiata una o se per una già uguale systemd risponde `NeedDaemonReload=yes` (di solito una posa interrotta l'aveva
   scritta senza ricaricare; nessuna risposta o un errore valgono «no»); `gestrip-scambio.path` e `gestrip-notte.timer`
   con `enable --now` se non sono già abilitate e attive, `gestrip.service` con `enable` (con `--avvia`:
   `enable --now`). Se `gestrip.service` viene riscritta, o ricaricata così, mentre è attiva, un avviso: vale dal
   prossimo riavvio del servizio (la posa non la riavvia);
8. sospensione spenta: `systemctl mask` di `sleep.target`, `suspend.target`, `hibernate.target` e
   `hybrid-sleep.target` se non sono già mascherati, e `/etc/systemd/logind.conf.d/gestrip.conf` (tasti di sospensione
   e ibernazione, coperchio e inattività: `ignore`) se diverso. Il drop-in vale dal prossimo avvio: logind non si
   riavvia, perché chiuderebbe le sessioni; intanto i target mascherati bastano;
9. `gestrip versione` del programma di `current`, come utente `gestrip`, con `runuser` (fatto per root: niente
   password, niente PAM interattivo, non dipende da `sudoers`; i comandi del tecnico invece si danno con
   `sudo -u gestrip`). Poi la riga di stato vera: «gestrip.service abilitato, non avviato» (con il prossimo passo)
   quando è così; se il servizio non è `active` il suo stato, con «controlla con journalctl -u gestrip». Se è `active` non
   basta (slice 287): la posa chiede `/healthz` ogni secondo, per circa un minuto, e smette subito solo con «ok». Se no
   decide l'ultima risposta: «unavailable» vuol dire che GestRip è fermo o non legge i dati, nessuna risposta che può stare
   ancora preparando i dati, altro che su quella porta c'è un altro programma. «Non avviato» lo dice solo se systemd risponde
   `inactive`: un servizio in riavvio o fallito è già partito, e si guarda il registro. La posa esce con 0 anche così: è riuscita lei.

**Cosa non fa:** non aggiorna; non tocca mai un `apparecchio.conf` che c'è né `secrets/`; **senza `--avvia` non crea
il database** (lo crea `serve` al primo avvio, se prima non arrivano import o ripristino); non lancia `primo-titolare`
(lo fa il tecnico, `sudo -u gestrip …`); non installa llama.cpp né i modelli (231), la cartella dei modelli, Tailscale
(229), mDNS (228); la chiavetta la prepara `chiavetta.sh`; non cifra il disco (226).

**Cosa rifiuta** (codice d'uscita 1, `posa: RIFIUTO: …` con cosa e dove, niente corretto; uso sbagliato: 2):

- lanciato non da root;
- un utente `gestrip` che c'è ma non è di sistema (uid fuori da 1-999), con un gruppo principale diverso dal gruppo
  `gestrip` (o root), o con una shell di login; un gruppo `gestrip` senza utente;
- una cartella che c'è con proprietario, gruppo o permessi diversi da quelli attesi, o che è un collegamento simbolico;
  `secrets/` che non è una cartella di `gestrip:gestrip` senza permessi per gruppo e altri; una `<nome>.posa-tmp` non
  vuota;
- un `apparecchio.conf` che è un collegamento, non è un file di root, è scrivibile da gruppo e altri (GestRip e
  l'aiutante lo rifiuterebbero) o non è leggibile dall'utente `gestrip` (per esempio root 0600: `serve` non partirebbe);
- un `apparecchio.conf` che manca quando `current` c'è già («Se manca il file di configurazione», in fondo);
- un `current` che non è un collegamento simbolico, che punta fuori da una versione installata, o a un'altra versione;
  un `current` comparso durante la posa;
- una versione senza `bin/gestrip`, con collegamenti simbolici o file speciali, che non risponde a `versione` o non dice
  una versione; `releases/<versione>` che c'è già ed è diversa (stesso numero, contenuto o permessi diversi);
- un'unità in `/etc/systemd/system/` che è un collegamento (per esempio mascherata).

I controlli si fanno nell'ordine dei passi: quello che è già stato fatto prima del rifiuto resta (per esempio
l'utente), e rilanciare dopo aver sistemato a mano finisce il lavoro.

**Prove:** le variabili `POSA_RADICE` (un prefisso per tutti i percorsi assoluti), `POSA_UID` (al posto di `id -u`),
`POSA_SYSTEMCTL`, `POSA_USERADD`, `POSA_GETENT`, `POSA_RUNUSER`, `POSA_CHOWN`, `POSA_STAT`, `POSA_SALUTE` e `POSA_ATTESA` servono **solo** alla prova
in una cartella finta (`cmd/gestrip/posa_linux_test.go`); in negozio non si usano. Il test fa due pose di fila (la
seconda non cambia niente, non chiama `useradd` e chiama systemctl solo per chiedere), controlla che senza `--avvia`
`gestrip.service` non parta e con `--avvia` sì, l'avviso dell'unità riscritta, il `daemon-reload`
recuperato dopo una posa interrotta, la pulizia dei resti, e una tabella di rifiuti (root, utente, cartelle,
`secrets/`, configurazione, versione, `current`). Il proprietario, che da non root non si può
cambiare, lo tiene un registro per inode scritto dal `chown` finto e letto dallo `stat` finto. Un altro test controlla
che nessun file di `deploy/` nomini l'opzione che salta il controllo del volume cifrato.
Che systemd risponda davvero «yes» a un'unità riscritta e non ricaricata lo prova `TestNeedDaemonReloadConSystemdVero`,
solo in CI, con un'unità sua.
`posa.sh` passa anche da `shellcheck`, in `scripts/check` e in CI (`scripts/controlla-script`).

## chiavetta.sh (slice 230, D-303)

Prepara il montaggio fisso della chiavetta dei backup in `/media/gestrip-backup`. Si lancia dopo `posa.sh`, con la chiavetta inserita e **già
formattata**: lo script non formatta e non cancella niente.

```
sudo deploy/chiavetta.sh          # elenca i file system che vede, e non cambia niente
sudo deploy/chiavetta.sh UUID     # prepara quella chiavetta
```

**Cosa fa il tecnico:** riconosce la chiavetta nell'elenco dalla grandezza e dal modello, rilancia con il suo UUID, mette da parte una copia di
`apparecchio.conf` se la riga è stata aggiunta, riavvia GestRip a negozio chiuso e preme «Esegui adesso» nella pagina Backup. Per una chiavetta nuova:
`sudo systemctl stop 'media-gestrip\x2dbackup.mount'`, si toglie la vecchia, si inserisce la nuova e si rilancia con il suo UUID.

**Perché l'UUID e non il nome.** Una chiavetta qualunque con la stessa etichetta non deve diventare quella dei backup. Limite: una copia
identica, bit per bit, ha lo stesso UUID e verrebbe montata al suo posto; con tutte e due inserite lo script si rifiuta.

**Formati**

| Formato | Driver | Di chi sono i file |
|---|---|---|
| exFAT (consigliato: si legge anche da Windows) | `exfat` | tutto dell'utente `gestrip`, dalle opzioni del montaggio |
| ext4 | `ext4` | solo la cartella principale passa a `gestrip`; i file che ci sono restano come sono |

**NTFS è rifiutato.** Provato in CI il 31/12/2026 con il driver del kernel (`ntfs3`): il backup riesce, ma sfilata e rimessa la chiavetta un archivio già confermato
non si trovava più, e la rotazione si fermava. La stessa prova con exFAT passa. `ntfs-3g` non è stato provato.

Una chiavetta ext4 portata da un altro PC può avere archivi di un utente con un altro numero: per leggerli serve root.

**L'unità di montaggio**, `media-gestrip\x2dbackup.mount`, riga per riga:

- `WantedBy=` del **dispositivo**, non dell'avvio: si monta ogni volta che la chiavetta compare. Se manca non aspetta nessuno. All'accensione da solo non basta: vedi il servizio qui sotto.
- `Before=gestrip.service gestrip-notte.service`: allo spegnimento l'ordine si inverte, quindi prima finiscono GestRip e la notte e poi si smonta.
  Provato il 31/12/2026 spegnendo un systemd isolato durante le scritture: con questa riga nessuna persa, senza 27 su 67 hanno trovato la chiavetta già staccata.
- `TimeoutSec=30s`: con quell'ordine, un montaggio che non finisce tiene fermo anche GestRip. **Al massimo 60 secondi** (30 per fermarlo, 30 per ucciderlo;
  misurato con un montaggio che ignora lo stop; 30 se si lascia fermare, come in CI), poi GestRip parte senza chiavetta e la pagina Backup lo dice. Se il
  comando è bloccato dentro il kernel e non si lascia nemmeno uccidere, systemd aspetta altri 30 secondi (letto nel codice, non provato). Resta sotto i 3 minuti che l'aiutante degli aggiornamenti dà a `systemctl`.
- `nofail`: il resto del sistema non aspetta la chiavetta. Senza, `local-fs.target` aspetta gli stessi 60 secondi.
- `LazyUnmount=yes`: una chiavetta sfilata mentre un file è aperto si stacca lo stesso; senza, `umount` risponde «busy» e quella rimessa non si vedrebbe.
- `nosuid,nodev,noexec`: sulla chiavetta ci sono solo archivi.

**Il servizio dell'accensione**, `gestrip-chiavetta-avvio.service` (slice 230b, D-304). Con il disco cifrato la chiavetta c'è già mentre il PC aspetta la password. Quando poi
parte il sistema vero, per systemd passa da «in attivazione» ad «attiva», e l'aggancio al dispositivo scatta solo da «inattiva»: la chiavetta non si montava e i backup
fallivano finché qualcuno non la toglieva e rimetteva. Provato il 31/12/2026 in una macchina virtuale con Ubuntu 26.04 e disco cifrato.

- `ConditionPathExists=` sul collegamento con l'UUID: senza chiavetta il servizio finisce subito e GestRip parte. `WantedBy=multi-user.target` messo sul montaggio, invece,
  farebbe aspettare il dispositivo che manca.
- `systemctl start --no-block`: mette in coda **lo stesso** montaggio e finisce. GestRip lo aspetta per il `Before=` del montaggio. Se l'aggancio al dispositivo l'ha già
  chiesto non ne parte un secondo: il massimo resta quello del montaggio. Limite: una chiavetta sfilata nell'attimo fra il controllo e il montaggio fa aspettare il dispositivo
  fino a 90 secondi (il tempo predefinito di systemd; dedotto, non provato).
- `Before=gestrip.service gestrip-notte.service`: il montaggio va in coda prima che partano.
- **Se la chiavetta compare un attimo dopo il controllo** non si perde: se non era stata vista nella fase della password parte da «inattiva», e scatta l'aggancio al
  dispositivo. Se era stata vista, il collegamento c'era già (udev lo crea prima di annunciarla). Provata inserendola da 1,5 a 5 secondi dopo la password: 7 volte su 7 montata.
  Montata tardi, GestRip può essere già partito, e il montaggio gli arriva lo stesso.

**Un PC preparato prima della 230b:** si rilancia `chiavetta.sh` con lo stesso UUID. Aggiunge il servizio e lascia il resto com'è.

**Per togliere tutto:**

```
sudo systemctl disable --now 'media-gestrip\x2dbackup.mount' gestrip-chiavetta-avvio.service
sudo rm '/etc/systemd/system/media-gestrip\x2dbackup.mount' /etc/systemd/system/gestrip-chiavetta-avvio.service
sudo systemctl daemon-reload
```

Poi si toglie la riga `backup_chiavetta` da `apparecchio.conf` e si riavvia GestRip: senza quella riga i backup non si fanno.

**Senza chiavetta** la cartella resta vuota, di `root:root` 0755. Conta: se GestRip parte senza chiavetta, `ReadWritePaths` la rende scrivibile
dentro il servizio, e solo il proprietario impedisce a GestRip di scrivere sul disco interno. In più il backup controlla ogni volta che lì sia montato un disco diverso da quello dei dati.

**Cosa rifiuta** (uscita 1, «RIFIUTO», niente cambiato): posa mancante o con unità vecchie; UUID assente o doppio; NTFS e altri formati; disco del sistema o dei
dati, o che non si riconosce; sola lettura; kernel senza il driver del formato; chiavetta già montata altrove; un'altra già lì; `/media/gestrip-backup` non
vuota o di un altro proprietario; un'unità di montaggio o un servizio con quei nomi non scritti dallo script; un altro lancio in corso; una riga in `/etc/fstab` per lo stesso posto; `backup_chiavetta` con un altro percorso, vuota o doppia; configurazione troppo lunga. Anche una lettura che fallisce è un rifiuto. **Se fallisce dopo**
(«NON RIUSCITO») dice che cosa ha lasciato e i comandi per toglierlo; `apparecchio.conf` cambia solo alla fine, con una rinomina che tiene proprietario e permessi.

**Rilanciato** con la chiavetta già montata: se formato e opzioni sono quelli dell'unità non la tocca, altrimenti la rimonta (anche dopo un lancio interrotto a metà).

**Provato e non provato.** `TestChiavetta…` in una cartella finta; `TestChiavettaConSystemdVero` in CI con systemd, udev e un disco USB finto: backup veri in
exFAT ed ext4, tolto e rimesso, anche con un file aperto, e già presente quando systemd avvia GestRip. L'accensione con il disco cifrato è provata a mano in una macchina
virtuale, con una chiavetta finta: 11 volte su 11 con la chiavetta, 6 su 6 senza. **Mai provati:** una chiavetta vera sfilata, il disco che sparisce mentre il montaggio è in coda all'avvio (i 60 secondi valgono per il comando di montaggio), un blackout durante la scrittura, archivi di grandezza vera, un Ubuntu con la scrivania, che potrebbe montare la chiavetta da solo in un altro posto.

## Dati in movimento e ripristino da un backup (slice 274, D-271)

Se un aggiornamento, un ritorno automatico o un torna-indietro si ferma con «dati-in-movimento» in
`/var/lib/gestrip-scambio/stato.json`, non si sa quale database è al suo posto: GestRip resta fermo, e aggiornamento,
torna-indietro e import si rifiutano finché il tecnico non ha controllato e risolto **quell'operazione** a mano. `restore` non
si rifiuta: avvisa e scrive nella cartella nuova.

**Il servizio può essere acceso anche con il giornale fermo**, per la sola pagina di blocco (slice 277 e 278), e appena il giornale è
risolto riparte da solo in circa mezzo minuto. Quindi ogni intervento sui file comincia fermando tutto, aiutante compreso (può
riaccendere il servizio quando finisce), e `giornale risolvi` è l'ultimo passo prima di riaccendere: l'ordine è nel capitolo 15 del
manuale, «gestrip giornale stato e gestrip giornale risolvi». La procedura qui sotto ferma tutto al punto 1 e risolve al punto 5
sulla cartella di prima, già spostata, che il servizio non apre.

Se i dati si rimettono da un backup, la cartella dei dati diventa un'altra e il giornale con la risoluzione resta in quella di
prima. Senza copiarlo GestRip riparte, ma ogni aggiornamento si rifiuta.

**Se il messaggio dice «un altro gestrip serve, avviato a mano, sta usando i dati»** (slice 285, D-287), qualcuno ne ha lanciato uno da un
terminale mentre l'operazione era in corso: l'aiutante non ha spostato il database che quello sta usando, e ha scritto «fallito». Prima
si chiude quel programma, con Ctrl+C nel suo terminale. `pgrep -af 'gestrip serve'` li elenca tutti, **compreso quello del servizio**, che
dopo «fallito» tiene accesa la pagina di blocco: il suo numero è quello di `systemctl show -p MainPID --value gestrip.service`, e quello
da chiudere è l'altro. Poi si segue la procedura qui sotto come per ogni altro «fallito». Quello che ha scritto è nel database che c'è adesso nella cartella dei dati.

**Se `stato.json` non si legge più**, gli aggiornamenti restano rifiutati. **Se è sparito** no, ed è peggio: GestRip crede che non ce ne
sia mai stato uno, quindi non se ne fanno finché non è ricostruito. Il file non si sposta e non si cancella a mano: si segue
«Se il file di stato degli aggiornamenti è rovinato», più sotto. Se è rovinato anche il database, da questa procedura si fanno i punti 1, 2, 3, 4, 7 e
8 (il 5 e il 6 non servono: vogliono l'id scritto in `stato.json`), poi si ricostruisce lo stato, e solo dopo si fa il punto 9.

**Che cosa è stato provato** (slice 289b, 30/12/2026): i comandi di questa procedura, letti da questa pagina, girano a ogni modifica del
programma su una macchina virtuale di GitHub con systemd e root veri, dopo una posa vera. Gli spegnimenti sono solo simulati, fermandosi fra
una riga e l'altra. **Non ancora provati:** il volume cifrato, una corrente tolta davvero, la chiave dei backup scritta su un terminale
vero, il caso con un'altra operazione cominciata dopo la risoluzione (punto 5). Serve ancora un giro a mano su una macchina di prova prima
di usarla in negozio.

**Se la pagina di blocco dice che il database risulta rovinato** (slice 288, D-290), l'errore di SQLite è in `journalctl -u gestrip`. `serve`
controlla il database a ogni avvio, in sola lettura; rovinato, non lo apre per lavorarci e non lo migra. È rovinato anche un file di zero byte, se il negozio ha già
lavorato. Appena i file cambiano la pagina si chiude da sola e systemd riavvia `serve`, che ricontrolla. Mentre l'aiutante aspetta una
versione, invece, `serve` esce con un errore: se era la versione nuova, e il ritorno è permesso, l'aiutante torna indietro dopo circa un
minuto e mezzo più la durata dei controlli; se era un ritorno aspetta comunque 15 minuti.

**Se la pagina di blocco dice che il database non è al suo posto** (slice 290, D-293), `gestrip.db` manca da una cartella dove il negozio ha già
lavorato: accanto c'è `.lucchetto-backup`, la cartella `media` o un `gestrip.db-wal` non vuoto. `serve` non ne crea uno nuovo. **Non si
cancella niente**: in `media` ci sono le foto dei clienti, in un `gestrip.db-wal` possono esserci le ultime scritture. Prima si cerca il file (spostato o
rinominato da qualcuno, un disco non montato). Se si trova:
- **non si copia direttamente al suo posto**: la pagina se ne accorge entro cinque secondi e GestRip partirebbe con una copia a metà. Prima si ferma tutto, come al
  punto 1 della procedura qui sotto; si riaccende come al punto 9;
- deve essere proprio l'ultimo database del negozio, non una copia vecchia (`gestrip.db.prima-di-…`, `scambio-prima/`). Se non è certo, si rimettono i dati da un backup;
- il suo `-wal` va con lui. Un `gestrip.db-wal` di un altro database, lasciato accanto, lo rovina. Se non si sa di chi è, non si prova: si mettono tutti i file
  al sicuro in un'altra cartella e si chiama chi segue lo sviluppo;
- proprietario `gestrip:gestrip`, permessi 0600.

**Se al primo avvio `journalctl -u gestrip` dice «il segno del negozio che lavora (.lucchetto-backup) non si scrive»**, GestRip non parte e systemd riprova
ogni 30 secondi: quel file vuoto serve a riconoscere, un domani, un database sparito. Si guarda il resto della riga (disco pieno, permessi della cartella
dei dati); sistemata la causa, parte da solo. In un negozio che ha già lavorato il file c'è e non si riscrive.

Se non si trova, si rimettono i dati da un backup. Per ricominciare davvero da zero, o per rifare un import, serve una cartella dei dati nuova e vuota.

Se il database è rovinato, o manca e non si ritrova, se ne esce con la procedura qui sotto. Di solito però non c'è nessuna operazione in sospeso, e allora i punti 5 e 6 si saltano. Per
saperlo, dopo il punto 1:

```
runuser -u gestrip -- /opt/gestrip/current/bin/gestrip giornale stato -db /var/lib/gestrip/gestrip.db
python3 -c 'import json; print(json.load(open("/var/lib/gestrip-scambio/stato.json"))["ultimo_scambio"]["esito"])'     # «No such file» se non c'è mai stato un aggiornamento: va bene
```

I punti 5 e 6 si saltano solo se il primo comando dice «non blocca l'avvio di GestRip» oppure «nessuna operazione (il giornale non
c'è)», **e** il secondo dice che il file non esiste, oppure un esito diverso da «dati-in-movimento». Se non dice niente, o dà un altro
errore, lo stato è rovinato: vale quello che c'è scritto qui sopra per `stato.json` che non si legge. In ogni altro caso la procedura si segue tutta. Saltandoli:
- si fanno i punti 1, 2, 3, 4, 7, 8 e 9. Un giornale già concluso («riuscita», «risolta a mano»…) resta in `gestrip-prima` e non si copia;
- al punto 8 non ci sono file copiati da controllare: `ls` mostra il database e dice che `giornale*.json` non c'è (esce con un errore), ed è giusto così;
  `giornale stato` deve dire «nessuna operazione (il giornale non c'è): niente in sospeso»;
- con la cartella nuova non si può più fare `torna-indietro` dell'ultimo aggiornamento: la sua copia è in `gestrip-prima`.

Il database rovinato resta in `gestrip-prima`, con le foto: non si cancella finché i dati ripristinati non sono stati controllati.

**Prima di `gestrip giornale risolvi`, i dati messi da parte che si vogliono tenere vanno copiati altrove** (voce 97). Dopo la risoluzione un
tentativo nuovo di aggiornamento toglie loro la protezione: passati 90 giorni dalla data nel nome si cancellano, con almeno 14 giorni di avviso.

La procedura intera, da root, sul PC del negozio:

1. **Tutto fermo, anche dopo un riavvio del PC.** Da qui al punto 9 non si avvia niente. L'ordine conta: prima si toglie quello
   che può far partire un'operazione nuova, poi si aspetta che finisca quella eventualmente in corso, e solo alla fine si ferma
   GestRip. Fermarlo prima farebbe credere all'aiutante che la versione che sta provando non risponda.

   ```
   systemctl disable --now gestrip-notte.timer gestrip-scambio.path
   systemctl is-active gestrip-scambio.service gestrip-notte.service     # se uno dice «activating» o «active» si aspetta e si ripete
   ```

   Quando nessuno dei due è più attivo:

   ```
   systemctl disable --now gestrip.service
   systemctl is-active gestrip.service gestrip-notte.service gestrip-notte.timer gestrip-scambio.service gestrip-scambio.path
   systemctl is-enabled gestrip.service gestrip-notte.timer gestrip-scambio.path
   pgrep -u gestrip -a
   ```

   Si va avanti solo se le cinque righe di `is-active` dicono «inactive» o «failed», le tre di `is-enabled` dicono «disabled» e
   `pgrep` non mostra nessun `gestrip` (per esempio un `gestrip aggiorna` lanciato a mano in un'altra finestra: si aspetta che finisca).
   Se il PC si spegne qui o al punto 2, si ricomincia da questo punto.

2. **Il programma che ripristina è quello di `current`**, lo stesso che poi leggerà i dati. Prima si guarda qual è: dopo
   un'operazione ferma a metà può essere la versione nuova o quella di prima. Un backup con il database di una versione più
   nuova, che questa non conosce, si rifiuta; uno più vecchio si migra. Se non è la versione voluta, o non risponde, ci si ferma e si chiama chi segue lo sviluppo.

   ```
   readlink /opt/gestrip/current
   runuser -u gestrip -- /opt/gestrip/current/bin/gestrip versione
   ```

   Poi si guarda che non ci sia niente di un ripristino di prima, che più sotto si scambierebbe per quello di adesso:
   `ls -ld /var/lib/gestrip-prima /var/lib/gestrip-ripristino` deve dire per tutte e due che non esistono. Se una c'è, non si cancella: si
   guarda di quando è, le si dà un altro nome con la data, per esempio `gestrip-prima-20261230`, e si rifà il controllo. Al punto 3 si passa
   solo quando mancano tutte e due; da lì in poi, dopo uno spegnimento, questo controllo non si rifà e vale quello che dice il punto 4.

3. **Il ripristino in una cartella nuova.** `restore` rifiuta root e scrive accanto alla cartella nuova prima di darle il nome,
   quindi serve una cartella di appoggio di `gestrip`, sullo stesso disco di `/var/lib/gestrip` (i due `stat` devono dare lo stesso
   numero). L'archivio deve essere leggibile da `gestrip`. La chiave la chiede il comando.

   ```
   install -d -o gestrip -g gestrip -m 0700 /var/lib/gestrip-ripristino
   stat -c %d /var/lib/gestrip /var/lib/gestrip-ripristino
   runuser -u gestrip -- /opt/gestrip/current/bin/gestrip restore -archivio /percorso/gestrip-backup-….tar.age -cartella /var/lib/gestrip-ripristino/dati
   ```

4. **Lo scambio delle cartelle.** Quella di prima si sposta, non si cancella mai: ha i dati messi da parte e il giornale. La
   nuova prende proprietario e permessi che vuole `posa.sh`, con la cartella `scambio/` (la crea solo la posa). Una riga alla volta:
   se una non riesce ci si ferma lì.

   ```
   test ! -e /var/lib/gestrip-prima && mv -T /var/lib/gestrip /var/lib/gestrip-prima
   test ! -e /var/lib/gestrip && mv -T /var/lib/gestrip-ripristino/dati /var/lib/gestrip
   chown gestrip:gestrip /var/lib/gestrip && chmod 0750 /var/lib/gestrip
   install -d -o gestrip -g gestrip -m 0700 /var/lib/gestrip/scambio
   sync -f /var/lib/gestrip && sync -f /var/lib
   rmdir /var/lib/gestrip-ripristino
   ```

   **Se il PC si spegne qui in mezzo, o durante il punto 3,** non si ricomincia dal punto 1: si rifanno solo i controlli del punto 1 (`is-active` e
   `is-enabled`) e si guarda che cosa c'è, con `ls -ld /var/lib/gestrip /var/lib/gestrip-prima /var/lib/gestrip-ripristino/dati /var/lib/gestrip-ripristino/dati/gestrip.db`.
   I dati ripristinati ci sono solo se c'è anche `gestrip-ripristino/dati/gestrip.db`: `dati` senza quel file è un ripristino non finito.
   - c'è `gestrip`, e non ci sono né `gestrip-prima` né `gestrip-ripristino/dati/gestrip.db`: il ripristino non è finito, e **lo scambio non si comincia**.
     Se c'è `/var/lib/gestrip-ripristino` si mette da parte
     (`test ! -e /var/lib/gestrip-ripristino-a-meta && mv -T /var/lib/gestrip-ripristino /var/lib/gestrip-ripristino-a-meta`), poi si rifà il
     punto 3; se `gestrip-ripristino-a-meta` c'è già, si usa un altro nome. Quella cartella può avere dentro dati dei clienti: si cancella quando i dati ripristinati sono stati controllati;
   - c'è `gestrip`, non c'è `gestrip-prima` e c'è `gestrip-ripristino/dati/gestrip.db`: lo scambio non è cominciato, si riparte dalla prima riga;
   - c'è `gestrip-prima`, non c'è `gestrip` e c'è `gestrip-ripristino/dati/gestrip.db`: si riparte dalla **seconda** riga;
   - ci sono `gestrip-prima` e `gestrip`, e non c'è `gestrip-ripristino/dati`: si riparte dalla **terza** riga; se l'ultima (`rmdir`) dice
     «No such file or directory» (in italiano «File o directory non esistente»), la cartella era già stata tolta: va bene;
   - qualunque altro caso, per esempio `gestrip-prima` senza `gestrip` e senza `gestrip-ripristino/dati/gestrip.db`: ci si ferma e si chiama chi segue lo sviluppo.

5. **La risoluzione, sulla cartella di prima.** Solo adesso, così la cartella risolta non è più quella che il servizio aprirebbe.
   `risolvi` rifiuta root e vuole il `-db` della cartella di prima. Stampa il nome dello storico
   («conservato così com'era in …/giornale-storico-….json»): serve al punto 6. Se risponde che non c'è niente da risolvere, l'operazione
   è già stata risolta prima: i nomi si cercano come spiegato sotto.

   ```
   runuser -u gestrip -- /opt/gestrip/current/bin/gestrip giornale stato -db /var/lib/gestrip-prima/gestrip.db
   runuser -u gestrip -- /opt/gestrip/current/bin/gestrip giornale risolvi -db /var/lib/gestrip-prima/gestrip.db -conferma RISOLTO -nota "dati ripristinati da un backup"
   ```

   **Quali file copiare, e il controllo che siano quelli giusti.** L'operazione ferma è quella con l'`id` scritto in `ultimo_scambio` di
   `stato.json`. Si guarda quell'id e si cercano i due file che servono, al posto di `ID` e di `giornale-storico-AAAAMMGG-hhmmss.json`:

   ```
   cat /var/lib/gestrip-scambio/stato.json
   cd /var/lib/gestrip-prima
   grep -El '"id": *"ID"' giornale.json giornale-storico-*.json                                             # il giornale di quell'operazione
   grep -El '"storico": *"giornale-storico-AAAAMMGG-hhmmss.json"' giornale.json giornale-storico-*.json     # la sua risoluzione, che lo nomina
   cd /
   ```

   Si cerca il campo intero, non il solo id: il messaggio di un'operazione rifiutata può nominare l'id di un'altra.
   Il primo `grep` deve dare uno storico, il secondo il file che lo nomina: di solito è `giornale.json`. Se dopo la risoluzione è
   cominciata un'altra operazione, la risoluzione è anche lei in uno storico: allora si copiano i due storici e `giornale.json`.
   **In più**, se `giornale.json` ha a sua volta una riga `"storico": "…"` (anche l'altra operazione è stata risolta a mano), si copia
   pure lo storico che nomina, se non è già fra quelli trovati: `grep '"storico"' /var/lib/gestrip-prima/giornale.json`. Se uno dei due `grep` non trova niente, o trova più file, ci si ferma e si chiama chi segue lo sviluppo.

   **Se il PC si è spento durante `risolvi`** si rilancia. Allora il primo `grep` può trovare due storici: sono due copie dello stesso giornale.
   Si confrontano con `cmp`: se sono uguali si usa quello nominato da `giornale.json`, se sono diversi ci si ferma come sopra.

6. **La copia dei file del punto 5**, fatta come utente `gestrip`: solo file ordinari, mai sopra uno che c'è già, e al primo errore si
   ferma. Alla fine del comando vanno i nomi trovati al punto 5, gli storici
   prima e `giornale.json` per ultimo. Si va avanti solo se alla fine esce «COPIATI».

   ```
   runuser -u gestrip -- bash -euc '
   umask 077
   for f in "$@"; do
       da=/var/lib/gestrip-prima/$f a=/var/lib/gestrip/$f
       [ -f "$da" ] && [ ! -L "$da" ] || { echo "FERMATI: $da non è un file ordinario"; exit 1; }
       set -o noclobber
       cat -- "$da" > "$a" || { echo "FERMATI: $a non copiato"; exit 1; }
       cmp -- "$da" "$a" || { echo "FERMATI: $a è diverso"; exit 1; }
       sync -- "$a"
   done
   sync -f /var/lib/gestrip
   echo COPIATI' copia giornale-storico-AAAAMMGG-hhmmss.json giornale.json
   ```

   **Se esce «FERMATI», o il PC si spegne qui in mezzo**, si confronta ogni file che c'è già in `/var/lib/gestrip` con quello di
   prima, per esempio `cmp /var/lib/gestrip-prima/giornale.json /var/lib/gestrip/giornale.json`:
   - uguale: è già copiato, si rilancia il comando solo con i nomi che mancano. Se sono tutti uguali e non ne manca nessuno, la copia è finita: si dà
     `sync -f /var/lib/gestrip` e si va avanti;
   - `cmp` dice che quello nuovo finisce prima («EOF on», in italiano «EOF su», con il nome di quello in `/var/lib/gestrip`): è una copia a metà.
     Si sposta, senza cancellarlo (`runuser -u gestrip -- mv -n /var/lib/gestrip/giornale.json /var/lib/gestrip/giornale.json.a-meta`; se quel nome c'è già,
     un altro), e si rilancia il comando;
   - diverso in un altro modo: è un giornale di qualcun altro, ci si ferma e si chiama chi segue lo sviluppo.

7. **La conferma**, come nel capitolo 11 del manuale («La conferma: questa è ora la macchina vera»): i dati ripristinati sono una
   copia isolata, e una copia isolata non si aggiorna. Dalla console, oppure dopo il punto 9 dalla pagina del titolare (poi si
   riavvia il servizio):

   ```
   runuser -u gestrip -- /opt/gestrip/current/bin/gestrip conferma-ripristino -db /var/lib/gestrip/gestrip.db
   ```

   Se il PC si spegne qui, si rilancia. «questa non è una copia ripristinata da confermare» vuol dire che la conferma era già riuscita: si va avanti.

8. **Il controllo prima di riaccendere.** Il database c'è e non è vuoto, i file copiati al punto 6 ci sono, e il giornale dice
   «risolta a mano» (o l'esito dell'operazione dopo, se ce n'è stata un'altra). Se `giornale.json` nomina uno storico, quel file è
   fra quelli elencati da `ls`. Se manca qualcosa non si riaccende niente.

   ```
   runuser -u gestrip -- test -s /var/lib/gestrip/gestrip.db && echo "database c'è"
   ls -l /var/lib/gestrip/gestrip.db /var/lib/gestrip/giornale*.json     # tutti di gestrip:gestrip
   runuser -u gestrip -- /opt/gestrip/current/bin/gestrip giornale stato -db /var/lib/gestrip/gestrip.db
   ```

9. **Si riparte:**

   ```
   systemctl enable --now gestrip.service gestrip-notte.timer gestrip-scambio.path
   systemctl is-active gestrip.service
   curl -sS http://127.0.0.1:27101/healthz     # dopo qualche secondo: «ok»; se dice «unavailable» GestRip è fermo e il motivo è in journalctl -u gestrip
   ```

   Se il PC si spegne al punto 8 o qui, si rifà il punto 8 e poi questo.

Se la copia del punto 6 è stata saltata, il rifiuto dell'aggiornamento lo dice («Se è stato ripristinato un backup in una cartella
nuova, vanno copiati qui…»): si fa allora, a servizio fermo. **Limite accettato:** se lo storico è rotto o perso anche nella cartella
di prima, gli aggiornamenti restano fermi e serve chi segue lo sviluppo.

**Prova:** `TestAggiornamentoDopoUnRipristino` (`cmd/gestrip/dati_in_movimento_linux_test.go`) fa lo stesso giro con i comandi veri di
GestRip in cartelle temporanee. `TestProceduraConSystemdVero` (`cmd/gestrip/procedura_systemd_linux_test.go`) dà i comandi di questa pagina da
root, solo in CI: li legge da qui, quindi chi cambia un comando cambia la prova. `TestProceduraDelREADME` gira ovunque e cade se cambiano
forma, segnaposto o frasi su cui la prova si appoggia.

## Se il file di stato degli aggiornamenti è rovinato

`/var/lib/gestrip-scambio/stato.json` dice com'è finito l'ultimo cambio di versione. Se non si legge più, la pagina «Aggiornamenti» dice «il file di
stato dell'aiutante degli aggiornamenti non si legge» e ogni aggiornamento si rifiuta; GestRip intanto lavora. `gestrip ricostruisci-stato` (slice
289a, D-292) mette da parte il file rovinato e ne scrive uno nuovo con quello che si sa dal registro dell'aiutante, dal giornale e dalle versioni
installate. **Che cosa si perde:** `torna-indietro`, fino al prossimo aggiornamento riuscito. Da root, sul PC del negozio:

1. **Tutto fermo**, con il punto 1 della procedura qui sopra.

2. **Il database giusto al suo posto.** Lo stato era anche l'unico a dire se un'operazione si era fermata mentre spostava i dati. Si guarda il giornale:

   ```
   runuser -u gestrip -- /opt/gestrip/current/bin/gestrip giornale stato -db /var/lib/gestrip/gestrip.db
   ```

   Se dice che GestRip è fermo, si controlla quale database è al suo posto e si risolve, come spiega il comando stesso.

3. **Prima si guarda.** Senza conferma il comando non scrive niente:

   ```
   /opt/gestrip/current/bin/gestrip ricostruisci-stato
   ```

   Dice la versione in uso, l'ultima operazione che conosce e i dati messi da parte. Se scrive «non posso sapere se i dati erano in movimento: controlla
   quale database è al suo posto», si controlla davvero: le date di `gestrip.db` e dei dati messi da parte, e se serve si ripristina un backup con la
   procedura qui sopra. Se si rifiuta, dice perché e come se ne esce: una richiesta di scambio rimasta lì, per esempio, si sposta con il comando che scrive.
   Se la «versione più alta mai installata» è sbagliata (la legge anche dal file rovinato) si aggiunge `-massimo VERSIONE`; se ci sono più gruppi di dati
   messi da parte, `-dati-da-parte NOME`: quello scelto resta al sicuro dalla pulizia solo fino al prossimo tentativo di aggiornamento.

4. **Poi si conferma**, con le stesse opzioni del punto 3:

   ```
   /opt/gestrip/current/bin/gestrip ricostruisci-stato -conferma RICOSTRUISCI
   ```

   Se il PC si spegne qui, si rifà il punto 1 e si rilancia, con le stesse opzioni. «lo stato è già stato ricostruito» vuol dire che era riuscito: si va
   avanti. Con «non c'è niente da ricostruire» invece ci si ferma e si legge il perché. Il file rovinato resta in `/var/lib/gestrip-scambio`, con `.rovinato-` e la data nel nome.

5. **Si riaccende**, con il punto 9 della procedura qui sopra.

**Prova:** le prove `TestRicostruisci…` di `internal/scambio`, e un ramo di `TestProceduraConSystemdVero` che dà questi comandi da root in CI e poi
rimette lì una richiesta vecchia: l'aiutante vero la toglie e non fa niente. Un disco che non legge o non rinomina più il file non è provato.

## Se manca il file di configurazione

Senza `/etc/gestrip/apparecchio.conf` GestRip non lavora e mostra la pagina «GestRip è fermo» (slice 292, D-298): non farebbe i backup, e il testo dei
dettati potrebbe andare all'AI esterna. Il file non è dentro i backup di GestRip: **dopo ogni modifica se ne mette da parte una copia fuori dal PC**.
Non contiene password.

**GestRip se ne accorge entro 5 secondi e riparte da solo circa mezzo minuto dopo**, con quello che c'è scritto in quel momento. Quindi il file non si scrive mai al
suo posto riga per riga: si prepara accanto, si controlla, e si mette al suo posto intero. Da root, sul PC del negozio:

1. **Si prepara il file accanto.** Prima si guarda la cartella:

   ```
   stat -c '%F %U:%G %a' /etc/gestrip     # deve dire «directory root:root 755»
   ```

   Se non esiste si crea con `install -d -o root -g root -m 0755 /etc/gestrip`. Se dice altro (per esempio un collegamento, o permessi diversi)
   qualcuno l'ha cambiata: ci si ferma e si capisce perché, prima di scriverci dentro.

   Con la copia messa da parte:

   ```
   install -o root -g root -m 0644 COPIA /etc/gestrip/apparecchio.conf.nuovo
   ```

   Senza copia si scrive `/etc/gestrip/apparecchio.conf.nuovo` a mano, una riga `chiave = valore` per volta. Una riga che in quel negozio non c'era
   non si mette; una chiave sconosciuta o un valore sbagliato fermano l'avvio.

   | Riga | Che cos'è | Da dove si ricava |
   |---|---|---|
   | `indirizzo_interno = https://…` | indirizzo di chi lavora in negozio, per inviti e reset | `tailscale serve status`: quello che porta a `127.0.0.1:27101`, con la porta |
   | `indirizzo_pubblico = https://…` | indirizzo dei link dei clienti | `tailscale funnel status`: quello che porta a `127.0.0.1:27102`; è lo stesso dei link già mandati |
   | `backup_chiavetta = /media/gestrip-backup` | dove è montata la chiavetta dei backup | è sempre questa; se manca la aggiunge `chiavetta.sh` |
   | `aggiornamenti_canale = stabile` | `stabile` o `beta` | `stabile`, se il negozio non provava le versioni beta |
   | `aggiornamenti_indirizzo = https://…` | server degli aggiornamenti | dalle note dell'installazione; senza, il controllo resta spento |
   | `sidecar_estrazione_modello = NOME` | modello dell'AI del negozio per i dettati | dalle note dell'installazione; il comando qui sotto dice quali modelli ci sono sul disco, non quale era in uso |
   | `sidecar_estrazione_programma = /percorso/llama-server` | il suo programma | il percorso di `llama-server` sul PC |
   | `sidecar_estrazione_porta = 27301` | la sua porta | 27301, se non era stata cambiata |
   | `sidecar_estrazione_salute = /health` | facoltativa | solo se era stata cambiata |
   | `modelli_cartella = /var/lib/gestrip-models` | facoltativa, cartella dei modelli | solo se era un'altra |
   | `sidecar_trascrizione = /percorso/programma {porta}` | programma che trascrive la voce, con i suoi argomenti | il percorso del programma sul PC |
   | `sidecar_trascrizione_porta = 27302` | la sua porta | 27302, se non era stata cambiata |
   | `sidecar_trascrizione_salute = /health` | facoltativa | solo se era stata cambiata |

   I modelli sul disco (senza `-cartella` si guarda `/var/lib/gestrip-models`):

   ```
   /opt/gestrip/current/bin/gestrip modelli elenco -cartella CARTELLA
   /opt/gestrip/current/bin/gestrip modelli verifica -cartella CARTELLA NOME
   ```

   Se ce n'è più di uno e le note non dicono quale, ci si ferma e si chiede a chi segue lo sviluppo.

   Le tre righe obbligatorie dell'estrazione (modello, programma, porta) vanno insieme, e così le due della trascrizione. **Se il negozio usava l'AI del
   negozio e quelle righe mancano, il testo dei dettati può andare all'AI esterna**: se non si ricavano, prima si chiede a chi segue lo sviluppo.
   `demo` e `demo_ricambio` sul PC del negozio non ci sono mai.

2. **Si controlla**, riga per riga con la tabella, e si danno proprietario e permessi giusti:

   ```
   chown root:root /etc/gestrip/apparecchio.conf.nuovo
   chmod 0644 /etc/gestrip/apparecchio.conf.nuovo
   cat /etc/gestrip/apparecchio.conf.nuovo
   ```

3. **Si mette al suo posto**, e dopo circa mezzo minuto si guarda se GestRip lavora:

   ```
   mv /etc/gestrip/apparecchio.conf.nuovo /etc/gestrip/apparecchio.conf
   curl -sS http://127.0.0.1:27101/healthz     # «ok»; se no il motivo è in journalctl -u gestrip
   ```

4. **Si guarda nel programma**: un backup con «Esegui adesso» (se dice che la chiavetta è in sola lettura le unità sono di una
   versione vecchia: si rilancia `posa.sh`), Impostazioni → «Assistente» e un link di un cliente. Poi si mette da parte una copia del file.

Rilanciare `posa.sh` non serve: senza il file si rifiuta. **Prove:** `TestConfigurazioneMancante…` (`cmd/gestrip`) e `TestPosaSenzaConfigurazione`. I
comandi di questa sezione non sono provati da una macchina.
