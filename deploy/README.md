# deploy/

Unità systemd dell'aiutante dello scambio (slice 211b, D-214). **Non sono installate da nessuno**: le copierà in
`/etc/systemd/system/` l'installazione del sistema (T5.4). Un test (`internal/scambio/deploy_test.go`) controlla le
righe chiave e che i percorsi siano gli stessi delle costanti del codice. Regole in `docs/SVILUPPO.md`, «Aiutante dello
scambio (slice 211b, D-214)».

- `gestrip-scambio.path`: guarda `/var/lib/gestrip/scambio/richiesta.json` con `PathExists=` e avvia il servizio.
- `gestrip-scambio.service`: oneshot, root, `ExecStart=/opt/gestrip/current/bin/gestrip scambio`.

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
