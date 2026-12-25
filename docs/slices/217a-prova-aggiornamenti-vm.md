# 217a — Prova vera degli aggiornamenti sulla VM di prova, prima parte (T5.4, C-108): NON riuscita, ferma ad A5

- **Via:** giro del 24/12/2026 (4ª slice su 5). Sì di Stefano alla C-108 il 24/12, per sei azioni solo dentro la VM di prova.
- **Quando:** 24/12/2026, accesa alle 21:01 circa e «stopped» alle 21:04:54.
- **Codice:** nessuna modifica. **Voci:** nessuna cambia stato.
- **Modello:** il capo-slice, su Opus; nessun sottoagente.

## Atteso e ottenuto
| Passo | Esito |
|---|---|
| A0 accensione e strumenti | come atteso (ssh dopo 23 s); mancano `strace`, `mkfs.exfat`, `rsync` |
| A1 copia | come atteso, con `tar`; impronte buone |
| A2 base con la chiave finta | come atteso: posa sopra `current` rifiutata, poi `0.225.10` posata, salute 200 |
| A3 chiavetta finta e backup | come atteso, in ext4: backup scritto e verificato |
| A4 titolare inventato | come atteso |
| A5 aggiornamento buono | **atteso** uscita 0 e `current` su `0.225.11`; **ottenuto** uscita 1, stato «fallito», `current` su `0.225.10` |
| A6-A10 | non eseguiti |
| A11 chiusura | prove copiate, VM spenta |

## Il difetto
- `gestrip-scambio.service` installa la versione nuova e la lancia come utente del servizio per leggerne il numero
  (`versioneVera`, `internal/scambio/sistema_linux.go`). Il sistema rifiuta: `fork/exec …: operation not permitted`.
- GestRip è rimasto sulla versione di prima, attivo; la cartella della versione nuova è stata tolta; il giornale dice «fallita
  con ritorno indietro pulito».
- **Provato:** fuori dall'unità lo stesso binario risponde, da root e da `gestrip`. L'unità sulla VM è uguale al repo, senza
  aggiunte (systemd 259, kernel 7.0). In un contenitore, da root, con NoNewPrivileges e senza cap_mknod e cap_sys_rawio, lo
  stesso cambio d'utente riesce.
- La copia del database (`copiaVera`, `ritorno_linux.go`) usa lo stesso schema e potrebbe cadere allo stesso modo.
- **Causa:** trovata il 25/12 con la diagnosi C-109, qui sotto.

## Diagnosi del 25/12/2026 (C-109)
Un lancio solo sulla VM, dalle 02:36:27 alle 02:37:04; VM «stopped» alle 02:37:24. Una sonda fa 8 passi (dal solo exec al lancio come lo
fa l'aiutante) in unità passeggere con i vincoli di `gestrip-scambio.service`. 34 giri su 34 validi.

| Vincoli | Passi rifiutati |
|---|---|
| tutti e 16 | 3: tutti e soli quelli con setuid |
| nessuno | 0 |
| tutti meno `NoNewPrivileges` | 0 |
| tutti meno uno qualunque degli altri 15 | 3, ogni volta |
| uno solo per volta (16 giri, anche il solo `NoNewPrivileges`) | 0, ogni volta |

- **Provato sulla VM:** con tutti i vincoli il processo parte da root ma senza CAP_SETUID fra i permessi effettivi, mentre
  l'insieme limite (CapBnd) ce l'ha ancora. Serve `NoNewPrivileges` insieme ad almeno un altro vincolo. Il kernel non registra
  rifiuti.
- **Letto nel sorgente** (systemd v259.5, `src/core/exec-invoke.c`, righe 6083-6160; lo stesso codice c'è in v255 e nel ramo
  principale): se `User=` è indicato, anche `root`, e c'è almeno un vincolo che usa seccomp, systemd toglie CAP_SETUID e mette
  CAP_SYS_ADMIN e CAP_SETPCAP fra gli ereditabili, che nel primo giro si vedono. Senza `NoNewPrivileges` root riprende i permessi
  all'exec; con `NoNewPrivileges` no.
- **Ipotesi, da provare:** basta togliere `User=root` dall'unità, che gira comunque da root (D-239). Nessun giro era senza
  `User=`. La sonda lanciava il programma di `current`, non uno appena installato: un secondo ostacolo più avanti lo esclude solo
  la 217a rifatta.

## Errore nella prova
Dopo un «fallito» non si doveva rilanciare niente. La controprova di A5 (lo stesso pacchetto una seconda volta) era già in coda
nello stesso script, quindi è partita da sola 1 secondo dopo la fine del primo giro. Stesso esito, nessun altro effetto visto. Da qui in poi:
un comando di aggiornamento per script, e il successivo solo dopo aver letto l'esito.

## Cosa resta sulla VM
Base `0.225.10` con la chiave finta, `current.prima-217`, la chiavetta finta (riga in `/etc/fstab`, riga `backup_chiavetta`, file
da 4 GiB), un titolare inventato, i pacchetti di prova. Servono per rifare la prova.

## Dubbi
Voce 57 di `docs/domande-aperte.md`. Le voci 54-56 restano dedotte dal codice: B2 non è stata misurata.

## Per il manuale
Niente: nessun comportamento cambia.
