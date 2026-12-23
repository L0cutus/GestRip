# 225a — Posa su un Ubuntu già installato: `gestrip.service` e `posa.sh` (T5.4, D-236)

- **Via:** giro del 23/12/2026 (via dell'Orchestratore, tetto 5, solo Opus), passato dal coordinatore; 2ª slice del
  giro. La 225 del piano T5.4 è divisa in due (D-236): la 225a è solo repo (rischio medio), la 225b è la prova sulla VM.
  Decisioni della tappa usate: B = sospensione spenta, C = utente del servizio `gestrip` (C-92, D-233).
- **Voci:** nessuna cambia stato; i test nuovi non portano voci d'inventario.
- **Modelli:** tutto Opus. L'implementazione e i test per i buchi delle mutazioni li ha fatti un sottoagente; la
  revisione un altro, in sola lettura; le mutazioni un terzo. Il check finale l'ha rilanciato il capo-slice.

## Cosa cambia
- **`deploy/gestrip.service`** (nuovo):
  - `User=gestrip`, `Type=exec`, `ExecStart=/opt/gestrip/current/bin/gestrip serve` senza opzioni;
  - `Restart=on-failure` ogni 30 secondi, con un tetto di 20 avvii in 5 minuti;
  - `TimeoutStartSec=10min` e `TimeoutStopSec=2min`, sotto i tempi dell'aiutante dello scambio;
  - `MemoryMax=5G`, `MemorySwapMax=0`, `OOMPolicy=continue`;
  - `UMask=0077` e `ProtectSystem=strict`, con la sola `/var/lib/gestrip` scrivibile.
- **`deploy/posa.sh`** (nuovo), da lanciare con sudo, e rilanciabile:
  - crea l'utente di sistema `gestrip` e le cartelle, con proprietari e permessi;
  - scrive `apparecchio.conf` solo se manca;
  - mette la versione in `releases/<versione>` e crea `current`;
  - installa unità, drop-in di logind e target del sonno mascherati;
  - quello che trova diverso non lo corregge: si rifiuta, dice cosa e dove, ed esce con 1;
  - abilita `gestrip.service` senza avviarlo, salvo `--avvia`, e dice di mettere prima i dati (import o ripristino,
    capitolo 11).
- **Utente del servizio:** il segnaposto `<utente del servizio>` diventa `gestrip`. Cambia nei messaggi di root
  (`utenteDelServizio` in `cmd/gestrip/aggiorna.go`), nell'uso di `main.go`, nei commenti delle unità e nei capitoli
  11, 14 e 15 del manuale.
- **`deploy/README.md`**: sezioni «gestrip.service» e «posa.sh», con il motivo di ogni riga.
- **`docs/SVILUPPO.md`**: sezione nuova «Posa su Ubuntu già installato (slice 225a, D-236)».
- **Test:**
  - `cmd/gestrip/posa_deploy_test.go`: righe esatte e uniche dell'unità, tempi, costanti di `posa.sh`, uso di
    `main.go`, nessun file di `deploy/` che nomina l'opzione del volume cifrato;
  - `cmd/gestrip/posa_linux_test.go`: la posa gira in una radice finta, con comandi di sistema finti. Prove:
    - posa doppia;
    - `--avvia`;
    - ramo BINARIO;
    - resti di una posa interrotta;
    - 28 casi di rifiuto, e dopo ognuno nessun `enable` o `mask`.

## Prove
- **`scripts/check` rilanciato dal capo-slice:** uscita 0. Voci 353: chiuse 63, rosse 0, parziali 261, aperte 18,
  fuori v1 11; segreti OK.
- **Banco:** non serve. Nessuno scenario passa dalla posa o dai messaggi della console.
- **Revisione:** nessuna ALTA. Le MEDIE M1–M4 e le BASSE B1, B3, B4 e B5 sono corrette secondo le indicazioni del
  coordinatore:
  - `current` controllato prima della copia;
  - leggibilità del conf provata come `gestrip`;
  - cartelle create come temporanea e poi rinominate;
  - pulizia dei resti di una posa interrotta;
  - `sync -f`;
  - avviso se l'unità viene riscritta mentre è attiva.
  - In più (W2): il servizio non parte da solo.
  - B2 è in lista.
- **Mutazioni, sul codice finale:** 136 mutazioni, 84 uccise, 52 sopravvissute.
  - 12 sono equivalenti, oppure si vedrebbero solo interrompendo la posa;
  - 40 erano buchi nei test, chiusi con test nuovi. Nessun test ha trovato un difetto nello script;
  - S38, S29, P04, P24d, P46a e P46b sono state riprovate a mano dopo i test, e ora vengono uccise.

## In lista
- **B2:** con `Restart=on-failure`, una versione nuova che va in crash lascia l'unità «activating» (SubState
  `auto-restart`). L'aiutante aspetta i 15 minuti interi prima di tornare alla versione vecchia. Da osservare nella
  217, misurando il tempo vero.
- **Conflitto** fra ripristino/import e la cartella `scambio/` creata dentro `/var/lib/gestrip`: da guardare con la
  226/228.
- **`internal/apparecchio/apparecchio.go`, circa riga 348:** il messaggio suggerisce 0600, ma 0600 di root renderebbe
  il conf illeggibile per `serve`.
- **`shellcheck`** non è né in CI né in `scripts/check`.
- **Test instabile:** sotto carico (7 suite in parallelo), `TestNotteTettoPrimaDellaRichiesta/backup_interrotto_dal_tetto`
  è fallito una volta. Non è stato indagato.
- **Da provare sulla VM (225b):** volume cifrato con il drop-in solo della ricetta, CUPS, chiavetta in sola lettura,
  `ProtectKernelLogs`, `runuser` e uid su Ubuntu 24.04.
