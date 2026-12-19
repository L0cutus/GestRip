# 211b — Aiutante root dello scambio: `gestrip scambio` (T5.3, D-214)

- **Via:** via del 19/12/2026 dell'Orchestratore (tetto 5); 1ª slice del giro. Perimetro approvato dal coordinatore
  prima del codice.
- **Decisioni:** **D-214** (coordinatore), con le risposte del 19/12:
  - `versione` del binario nuovo lanciato come utente del servizio, con ambiente vuoto e tempo massimo;
  - dopo `ErrInstallataSenzaFsync` un solo nuovo fsync, poi «fallito» senza fermare niente;
  - richiesta in `/var/lib/gestrip/scambio/`, letta con O_NOFOLLOW più fstat sul descrittore;
  - una slice sola;
  - il manifest confrontato nella copia è lo stesso blocco di byte firmato, con test;
  - niente `systemctl disable`.

  Dopo la revisione il coordinatore ha approvato le correzioni e ha messo in lista per la T5.4 il vincolo sul
  `TimeoutStartSec`.
- **Voci:** nessuna cambia stato. OPS-22 resta parziale fino alla 211c.
- **Modelli:** tutto Opus. Implementatore e revisore sono sottoagenti; check e ricontrollo delle mutazioni li fa il
  capo-slice.

## Cosa cambia
- **`gestrip scambio`** (codice in `internal/scambio`, comando in `cmd/gestrip/main.go`) è l'aiutante root. Lo lancia
  `gestrip-scambio.service` (oneshot, root), attivato da `gestrip-scambio.path`, che guarda
  `/var/lib/gestrip/scambio/richiesta.json`. Gira il binario VECCHIO di `/opt/gestrip/current/bin/gestrip`.
  - **Percorsi fissi nel codice**: radice, stato `/var/lib/gestrip-scambio/stato.json`, lucchetto e richiesta. Si
    cambiano solo nei test, mai con argomenti o variabili d'ambiente.
  - Il comando rifiuta chi non è root e non accetta argomenti.
- **Passi:**
  1. flock, poi `PulisciTemporanee`.
  2. Lettura della richiesta: O_NOFOLLOW e O_NONBLOCK, fstat sul descrittore (file normale, proprietario uguale
     all'utente del servizio, non scrivibile da altri), al più 4 KiB, JSON stretto
     `{"formato":1,"id":"<32 hex>","versione":"…","sorgente":"/assoluta"}`. La richiesta si toglie sempre con
     unlinkat sul descrittore della cartella, anche se illeggibile o con la cartella sbagliata. Restano due eccezioni:
     cartella che è un collegamento, o lucchetto preso da un altro aiutante. Altrimenti systemd riscatterebbe fino al
     tetto di avvii e la .path resterebbe ferma.
  3. Verifica completa da root con `pacchetto.VerificaConChiaviDelProgramma(sorgente)`; la versione della richiesta
     deve essere quella del manifest.
  4. `aggiorna.Installa`, che rifà `Ammissibile` con il massimo. Su `ErrInstallataSenzaFsync` si fa un solo nuovo
     fsync di `releases/` (`aggiorna.SincronizzaReleases`).
  5. Si lancia `releases/<v>/bin/gestrip versione` come utente del servizio, con queste condizioni:
     - `Credential` con uid e gid dal database degli utenti, gid mai 0, gruppi supplementari vuoti;
     - ambiente vuoto, cartella di lavoro `/`, stdin chiuso, uscita con un tetto, `Pdeathsig`, gruppo di processi
       suo;
     - tempo massimo `TempoVersione` (10 s).

     Deve stampare V. Il binario nuovo non gira mai come root.
  6. `systemctl --no-ask-password stop gestrip.service`, poi `aggiorna.Scambia`, poi `start --no-block`. Segue
     un'unica attesa `TempoAvvio` (15 min) su tre condizioni: `systemctl show -p ActiveState -p MainPID`, `/healthz`
     su `127.0.0.1:47101` che risponde esattamente `ok`, e `/proc/<MainPID>/exe` uguale a `releases/<v>/bin/gestrip`
     (`os.SameFile`). Così un processo dell'utente del servizio che occupa la porta non basta.
  7. Esiti con l'id della richiesta, scritti con `RegistraScambio` (campo `id` nuovo in `Scambio`). Se tutto va bene
     si chiama `AggiornaMassimo` e l'esito è «riuscito».
- **Esiti non riusciti:**
  - Rifiuto prima della fermata: nessuna chiamata al servizio.
  - Errore dopo `Installa` ma prima che la nuova sia corrente: `releases/<v>` si toglie (`aggiorna.TogliVersione`:
    rinomina atomica in temporanea, fsync, rimozione; mai la corrente, mai un collegamento). Così non blocca le
    versioni ≤ v attraverso `MassimoInstallato`.
  - Fermata fallita: si riavvia la vecchia.
  - `Scambia` fallito: si rilegge `current`. Se punta già alla nuova si prosegue nel giro normale (esito «riuscito»
    con la nota dell'errore); altrimenti si riavvia la vecchia.
  - SIGTERM, SIGINT o SIGHUP nella finestra del servizio: si avvia la versione di `current` e si registra
    «fallito: interrotto». SIGKILL e OOM restano scoperti.
  - **La nuova non risponde:** si ferma la nuova, `current` resta sulla nuova, servizio fermo, «fallito». È un
    **limite fino alla 212**, perché la vecchia sui dati già migrati è vietata. Niente `systemctl disable`:
    `gestrip.service` è abilitato, quindi al primo riavvio della macchina riparte la nuova. Il legame con la 211c è
    scritto qui sotto.
- Il giornale l'aiutante non lo tocca: lo scrive solo l'utente del servizio.
- Nel messaggio in `stato.json` (0644) vanno solo i rifiuti del pacchetto e i messaggi dell'aiutante. Gli errori di
  sistema diventano «errore di sistema (dettagli nel giornale di systemd)».
- **`deploy/`** (nuova, non installata: la installa la T5.4) contiene `gestrip-scambio.path`,
  `gestrip-scambio.service` e un README che motiva ogni riga.
  - L'unità è oneshot, root, `TimeoutStartSec=1h`.
  - Protezioni: NoNewPrivileges, PrivateTmp, ProtectHome, ProtectSystem=strict con ReadWritePaths solo sulle tre
    cartelle, PrivateDevices, ProtectKernelTunables/Modules, ProtectControlGroups, RestrictSUIDSGID, LockPersonality,
    SystemCallArchitectures=native.
  - Un test Go controlla il testo delle unità e i percorsi uguali alle costanti.
- **Manifest firmato = manifest confrontato:** era già così nella 208, che legge una volta i byte del manifest,
  verifica la firma e decodifica `Risultato` da quegli stessi byte. `Installa` confronta solo con `r.Manifest`. Il
  test obbligatorio cambia manifest (rifirmato) e file fra verifica e copia: rifiuto, niente installato, servizio
  mai toccato.
- `internal/aggiorna`: campo `Id` in `Scambio` (formato 1, nessuna macchina ha ancora scritto uno stato),
  `IdValido`, `SincronizzaReleases`, `TogliVersione`, `ErrVersioneCorrente`. Regola scritta in SVILUPPO: un campo nuovo
  obbligatorio cambia il numero del formato.
- `docs/SVILUPPO.md`: sezione «Aiutante dello scambio (slice 211b, D-214)».

## Legame con la 211c (coordinatore, 19/12)
- `serve` legge il giornale prima della configurazione e del database (`cmd/gestrip/main.go:639`). Quando l'esito è
  «fallito» dopo lo scambio, la 211c scrive nel giornale «fallita senza ritorno» **prima di ogni altra cosa**. Così,
  dopo un riavvio, la nuova si ferma sul giornale (D-207) senza migrare. Il test è della 211c.
- Resta un buco: un blackout fra lo scambio e la scrittura del giornale lascia il giornale «in corso» al passo «avvio
  e controllo», e l'eccezione della D-207 farebbe partire la nuova. Per questo l'eccezione della 211c deve leggere
  anche l'esito in `stato.json`: con «fallito» non vale.
- La 211c deve avere un tempo massimo d'attesa dell'esito, perché una richiesta illeggibile si toglie senza esito.

## Test
- Primo giro, rossi sullo scheletro:
  - `TestGiroRiuscito` (ordine esatto delle chiamate);
  - `TestGuastoAOgniPasso`, `TestBlackoutAOgniPasso`;
  - `TestManifestEFileCambiatiFraVerificaECopia`, `TestVersioneDellaRichiestaDiversaDalManifest`;
  - `TestRifiutiDellaVerifica` (`sviluppo` e chiavi vuote), `TestErrInstallataSenzaFsync`;
  - `TestNonRoot`, `TestLucchettoPreso`;
  - `TestRichiestaIlleggibileSuDisco` (collegamento, FIFO, permessi, proprietario, troppo grande),
    `TestRichiestaAssente`;
  - `TestControlloVersione*`, `TestSaluteVera`, `TestServizioSystemctlVero`, `TestUnitàDiDeploy`, `TestUscita`.

  Non rossi prima: `TestDecodificaRichiesta`, `TestCartellaDellaRichiestaSbagliata` e i test dell'id in `aggiorna`.
- Secondo giro, dopo la revisione: `TestScambioAMeta`, `TestAttesaDellaNuova`, `TestSegnaleNellaFinestraDelServizio`,
  `TestMessaggioRidottoNelloStato`, `TestLucchettoNonApribile`, `TestRichiestaToltaDallaCartellaAperta`,
  `TestComandoDellaVersione` (costruisce il comando senza lanciarlo; uid ≠ gid), `TestLeggiShow`,
  `TestStessoBinarioVero`, `TestGidDalDatabase`, `TestTogliVersione`.
  - **Questi test sono stati scritti dopo il codice.** Al posto del rosso prima, ogni correzione è stata riportata
    indietro una per volta, e i test nuovi diventavano rossi.
- I test di `internal/scambio` saltano se girano da root. Non dipendono dal riuso degli inode (lezione della 211a).

## Per il manuale
Niente di visibile al titolare.

## Revisione (sottoagente Opus, sola lettura)
Non ha trovato nessuna scalata a root: richiesta, sorgente, credenziali di `versione`, systemctl e lucchetto
reggono.
- **ALTA (1, corretta):** `Scambia` che fallisce dopo il RENAME_EXCHANGE faceva partire la nuova con un esito falso
  «riavviata la vecchia».
- **MEDIA (5, corrette):**
  - richiesta non tolta: la .path si fermava sul tetto di avvii;
  - `releases/<v>` lasciata dopo un errore bloccava ogni versione ≤ v;
  - `/healthz` non provava che rispondesse la nuova: ora c'è il controllo su MainPID ed exe;
  - tempi di systemctl più corti della migrazione: ora `--no-block` e un'unica attesa;
  - SIGTERM fra fermata e avvio lasciava il servizio fermo senza esito.
- **BASSE (corrette o scritte):** gid dal database degli utenti; protezioni in più nell'unità; messaggio ridotto nello
  stato; regola del formato; frase sul riavvio; salto da root.
- Il primo `scripts/check` è caduto su `TestNessunOrologioFuoriDaClock` (`time.Now` in `internal/scambio`): ora usa
  `internal/clock`.

## Mutazioni
- Implementatore:
  - primo giro, 14 su 14 uccise;
  - secondo giro, 20 su 20 uccise: le 7 del revisore e 13 che riportano indietro le correzioni.
  - Ridondanti, solo annotate: la versione del manifest rispetto alla richiesta (coperta da `Installa`), il controllo
    `st.Size` (coperto dal LimitReader) e `utf8.ValidString` (coperto da jsonv2).
- Capo-slice, ricontrollo: 3 valide su 3 uccise (rilettura di `current` dopo uno scambio a metà, versione non tolta
  dopo un fallito, gruppi supplementari della Credential); una quarta non compilava.

## Check
`scripts/check` rosso la prima volta (orologio, sopra), poi verde dopo le correzioni. Niente banco: `serve` non si
tocca, l'eccezione della D-207 è della 211c.

## In lista
- **Per la T5.4:**
  - `TimeoutStartSec` di gestrip.service sotto `TempoAvvio` (15 min, scelta dell'implementatore da allineare);
  - nome dell'utente di sistema del servizio (il PIANO non lo dice);
  - installazione delle unità e proprietari delle cartelle;
  - CapabilityBoundingSet, SystemCallFilter e simili da provare con la 217.
- **Per la 211c:** i tre punti del legame qui sopra.
- **Per la 212:** un binario vecchio, dopo il ritorno, non legge uno stato con un formato più nuovo.
- Uno scambio a metà esce con 0 («riuscito»): la nota sta solo in `stato.json`.
- Una richiesta illeggibile si toglie senza esito, perché manca un id affidabile.

## Misure dei sottoagenti
- Implementatore: Opus, circa 184k token e 14 minuti il primo giro, circa 259k token e 10 minuti le correzioni. LSP:
  2 chiamate (riferimenti di `Scambio` e `Risultato`).
- Revisore: Opus, circa 128k token, 4 minuti.
