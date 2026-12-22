# deploy/

Unità systemd dell'aiutante dello scambio (slice 211b, D-214). **Non sono installate da nessuno**: le copierà in
`/etc/systemd/system/` l'installazione del sistema (T5.4). Un test (`internal/scambio/deploy_test.go`) controlla le
righe chiave e che i percorsi siano gli stessi delle costanti del codice. Regole in `docs/SVILUPPO.md`, «Aiutante dello
scambio (slice 211b, D-214)».

- `gestrip-scambio.path`: guarda `/var/lib/gestrip/scambio/richiesta.json` con `PathExists=` e avvia il servizio.
- `gestrip-scambio.service`: oneshot, root, `ExecStart=/opt/gestrip/current/bin/gestrip scambio`.
- `gestrip-notte.timer` e `gestrip-notte.service` (slice 213b, D-229): alle 23:00 `gestrip notte`, l'aggiornamento
  prenotato dal titolare con «Aggiorna stanotte»; sezione «gestrip notte» più sotto (un test in
  `cmd/gestrip/notte_deploy_test.go`).

Perché ogni riga del servizio:

- `Type=oneshot`, `User=root`: un giro e via; root serve per scrivere in `/opt/gestrip`, fermare e avviare
  `gestrip.service` e lanciare il binario nuovo come utente del servizio.
- `ExecStart` fisso, senza argomenti né `Environment=`: un binario root non prende percorsi da fuori.
- `TimeoutStartSec=105min` (`scambio.TempoMassimoAiutante`, slice 212): la copia (fino a 16 GiB), fermata (3 minuti
  al più), copia del database di prima (`TempoCopiaDatabase`, 15 minuti al più), `start --no-block` e l'attesa della
  nuova (`TempoAvvio`, 15 minuti) e, se la nuova non risponde, il ritorno: fermata, rinomine, avvio e attesa della
  vecchia (altri 15 minuti), un'eventuale fermata. Un oneshot senza tetto resterebbe appeso per sempre. Allo scadere
  systemd manda SIGTERM: prima dello scambio l'aiutante avvia la vecchia e registra «fallito-prima»; dopo, avvia la
  versione di `current` e registra «fallito: interrotto»; durante l'attesa della vecchia l'esito resta «ritornato».
- `UMask=0077`: file nuovi solo di root; l'aiutante mette a mano i permessi che servono (0755/0644 per la versione,
  0644 per lo stato, che la 211c legge).
- `LimitCORE=0`: niente core dump.
- `NoNewPrivileges=yes`: l'aiutante non guadagna privilegi con exec; il passaggio all'utente del servizio per
  `gestrip versione` è una perdita di privilegi e funziona lo stesso, `systemctl` parla con systemd via D-Bus senza
  setuid.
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
  dispositivi. Non tocca D-Bus né il cambio d'utente.
- `ProtectKernelTunables=yes`, `ProtectKernelModules=yes`, `ProtectControlGroups=yes`: `/proc/sys`, `/sys` e i cgroup
  in sola lettura, niente moduli. `systemctl` chiede a systemd via D-Bus, non scrive i cgroup; `/proc/<pid>/exe` per
  il controllo del processo resta leggibile.
- `RestrictSUIDSGID=yes`: non si possono creare file setuid/setgid; l'aiutante mette solo 0755 e 0644. Non impedisce
  di *perdere* privilegi (il cambio d'utente di `versione` è setuid/setgid all'indietro, permesso).
- `LockPersonality=yes`, `SystemCallArchitectures=native`: niente cambi di personalità né chiamate di sistema di
  un'altra architettura; il binario è nativo.
- Volutamente **non** ci sono `PrivateNetwork=` (la salute è su `127.0.0.1` dell'host), `PrivateUsers=` (il cambio
  d'utente vero di `versione`) e `DynamicUser=`. `CapabilityBoundingSet=`, `RestrictAddressFamilies=`,
  `SystemCallFilter=` e `RestrictNamespaces=` non sono vietati ma si aggiungono solo dopo la prova sulla macchina vera
  (217, T5.4): servono il cambio d'utente, la lettura della cartella del pacchetto dell'utente del servizio, D-Bus su
  socket Unix e TCP su loopback.
- **Tetto di avvii**: `PathExists=` fa riscattare l'unità finché la richiesta c'è; l'aiutante la toglie sempre (tranne
  con la cartella che è un collegamento o con il lucchetto preso), perché dopo il tetto di systemd (`StartLimitBurst`
  del servizio, `TriggerLimitBurst` della path) la path resta ferma anche per le richieste buone fino a
  `systemctl reset-failed`. La 211c deve avere un tempo massimo d'attesa dell'esito.
- **Vincolo per la T5.4**: il `TimeoutStartSec` di `gestrip.service` deve stare sotto il `TempoAvvio` dell'aiutante
  (15 minuti, `internal/scambio`).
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
l'installazione: con `ReadWritePaths=` una cartella che manca fa fallire l'avvio, apposta.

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
- `User=gestrip`: **segnaposto**. È l'utente del servizio di GestRip, il proprietario di `/var/lib/gestrip` (mai
  root: `gestrip notte` rifiuta root come `gestrip aggiorna`; giornale, lucchetti, prenotazione e richiesta dello
  scambio devono essere suoi, e l'aiutante prende come utente del servizio il proprietario della cartella dello
  scambio). Il nome vero lo decide la T5.4.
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
  `/etc/gestrip/apparecchio.conf` (qui l'esempio del file, `/media/gestrip-backup`): **la T5.4 li tiene uguali**;
  `gestrip notte` confronta `backup_chiavetta` con questa cartella (`chiavettaDellUnità`) e, se sono diverse,
  rimanda con «… può scrivere solo in /media/gestrip-backup: chiama il tecnico». Il
  `-` iniziale: una chiavetta mai montata (il punto di montaggio non c'è) non fa fallire l'avvio; il rifiuto lo dà
  `gestrip notte` («la chiavetta dei backup non si può usare») e la prenotazione resta con il motivo. Niente
  `InaccessiblePaths=` sui segreti: il backup cifra con la chiave in `/var/lib/gestrip/secrets`.
- `PrivateDevices=yes`: un `/dev` minimo. Non impedisce di usare la chiavetta già montata: il backup la apre per
  percorso, e i controlli (`backup.ControllaChiavetta`) guardano dispositivo e inode con `stat` e la sorgente
  `/dev/…` come testo in `/proc/self/mountinfo`, senza aprire il dispositivo. Il montaggio lo fa il sistema fuori
  dall'unità (T5.4); una chiavetta montata dopo l'avvio arriva nell'unità perché i montaggi dell'host si propagano
  (il risultato vero si vede nella 217).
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

1. copiare `gestrip-notte.timer` e `gestrip-notte.service` in `/etc/systemd/system/`, con `User=` cambiato nel nome
   vero dell'utente del servizio e `ReadWritePaths=` con il punto di montaggio vero di `backup_chiavetta`;
2. `systemctl daemon-reload` e `systemctl enable --now gestrip-notte.timer` (si abilita il **timer**, non il servizio:
   il servizio non ha `[Install]`);
3. controllo: `systemctl list-timers gestrip-notte.timer` mostra la prossima partenza alle 23:00;
4. il fuso del PC deve essere quello del negozio (Europe/Rome): `OnCalendar` usa l'ora del PC, la finestra della
   D-215 quella di Roma;
5. **limite in lista (217/T5.4): la sospensione.** `Persistent=false` vale per il PC spento. Con il PC **sospeso**
   alle 23:00 un timer di calendario scaduto parte al risveglio; nei giorni di apertura vicino all'apertura la
   finestra della D-215 rifiuta prima di toccare niente (la prenotazione resta con il motivo), ma **nei giorni di
   chiusura la finestra è aperta tutto il giorno**, quindi l'aggiornamento (o, dalla 215b, il ritorno prenotato)
   partirebbe di giorno, al risveglio. Il PC non deve andare in sospensione la notte; da provare nella 217 (non
   corretto nella 213b né nella 215b).

