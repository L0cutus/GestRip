# 225b — Prova della posa sulla VM di prova (T5.4, D-236, C-92, C-95)

- **Via:** giro del 23/12/2026 (via dell'Orchestratore, tetto 5, solo Opus), passato dal coordinatore; 5ª e ultima del
  giro. Il perimetro, con i comandi A1-A3 e V1-V6, l'ha approvato il coordinatore prima dell'accensione.
- **Autorizzazioni:**
  - C-92: prove della 225 sulla VM, con sudo e rinomina dell'utente dentro la VM;
  - C-95: token che accende e spegne solo quella VM; il controllo in sola lettura dei lavori dell'host prima della
    prima accensione l'ha fatto l'Orchestratore.
  - Niente host, niente qm, niente apt.
- **Voci:** nessuna cambia stato.
- **Modelli:** la prova sulla VM, la correzione e il check li ha fatti il capo-slice, su Opus.

## Cosa è stato fatto sulla VM
- **Accensione e spegnimento** solo con l'API, con il token della sola VM.
  - Stato iniziale: spenta, senza lock, 6 GiB di RAM.
  - Dall'accensione a ssh: 26 s.
  - Spegnimento ordinato: 11 s.
  - Accesa in tutto circa 5 minuti, fuori dalla fascia 01:15-02:30. A fine prova l'API dice «stopped».
- **Sistema trovato:**
  - Ubuntu Server 26.04.1, kernel 7.0;
  - `/` su LVM dentro LUKS, sbloccato dal TPM;
  - nessuna posa precedente; CUPS non installato.
- **Amministratore rinominato:** l'amministratore si chiamava `gestrip`, cioè il nome dell'utente del servizio.
  - È stato rinominato in `tecnico` (`usermod -l … -m`, `groupmod -n`), passando da un utente d'appoggio, creato e poi
    tolto.
  - Accesso ssh e sudo di `tecnico` provati prima di togliere l'appoggio.
  - Le righe di `/etc/subuid` e `/etc/subgid`, che `usermod -l` non cambia, sono state rinominate anche loro.
  - Nessun file cancellato: la home ha conservato le prove audio del 01/11.
- **Posa:** `deploy/posa.sh --avvia` con una versione di prova `0.225.0`.
  - Il primo lancio, con il solo `posa.sh` copiato, si è rifiutato perché mancavano le unità, ma solo dopo aver creato
    utente, cartelle e versione. È il difetto corretto qui sotto.
  - Con le unità accanto, la posa è andata fino in fondo.
  - La terza posa dice «niente da fare, era già tutto a posto».

## Esiti
| Prova | Esito |
|---|---|
| Utente del servizio | `gestrip` di sistema, uid 985, `/usr/sbin/nologin`, senza home |
| Volume cifrato | `serve` parte **senza** drop-in: il controllo riconosce LVM dentro LUKS. Il drop-in W1 non è mai stato scritto |
| Rete | ascolta solo su 127.0.0.1; pagina interna 302, `/privacy` 200 |
| Ripartenza dopo un crash | `kill -9`: di nuovo attivo in 31 s, NRestarts=1 |
| Sospensione | `systemctl suspend` rifiutato; i 4 target mascherati; drop-in di logind presente |
| Console da root | `gestrip backup -cartella …` rifiutato con il testo che nomina `gestrip`; `giornale stato` libero (D-227) |
| Riavvio | di nuovo su in 28 s (avvio 9,2 s), nessuna domanda sul disco, tre unità attive |
| Protezioni | nessun errore nel journal; `systemd-analyze security` 7.0 MEDIUM |
| Timer della notte | prossimo giro alle 23:00 |
| Memoria e disco | 0,5 GB usati su 5,4; `/` al 36% |

- **Tempi** (per la tempesta ACPI dell'host): 26 s da spenta e 28 s al riavvio, in linea con gli 8,3 s di avvio
  misurati il 01/11. Nessun segno di rallentamento.
- **Non provati:**
  - CUPS: non installato, e apt non era ammesso;
  - chiavetta dei backup (230);
  - llama-server (231).

## Cosa cambia nel repo
- **`deploy/posa.sh`:** le cinque unità accanto a `posa.sh` si controllano subito dopo la sorgente, prima di cambiare
  qualunque cosa. Il messaggio dice di copiare la cartella `deploy/` intera.
- **Provata solo dai test Go:** la versione corretta di `posa.sh` non è stata rilanciata sulla VM. Sulla VM è girata
  quella di `bf9f6d7`. Alla 217 si riposa con questa.
- **Test:** nuovo `TestPosaSenzaUnità`, che prova `posa.sh` da solo in una cartella. Il rifiuto deve arrivare con la
  radice identica e senza chiamate a systemctl. Rimettendo il controllo in fondo il test cade.
- **`docs/SVILUPPO.md`:** «Provato sulla VM (225b)» nella sezione della posa; il dubbio sul volume cifrato è segnato
  come superato.

## Prove
- Test della posa (`-run 'Posa|Deploy|Unità|Servizio|Tempi'`): verdi.
- `scripts/check`: uscita 0. Voci 353: chiuse 63, rosse 0, parziali 261, aperte 18, fuori v1 11; segreti OK. L'ho
  lanciato dopo la prova sul modello locale.
- **Banco:** non fatto, d'accordo con il coordinatore. Il diff non tocca `serve`, le pagine o le rotte.
- **File toccati:**
  - `deploy/posa.sh`;
  - `cmd/gestrip/posa_linux_test.go`;
  - `docs/SVILUPPO.md`;
  - `docs/PIANO.md`, una riga su WhatsApp (D-238);
  - `docs/handoff/2026-12-23-fine-176.md`;
  - questa ricevuta.

## In lista
- **CUPS** da provare quando ci sarà una stampante, o con il pacchetto installato su un'altra VM.
- **La VM resta con GestRip posato** e l'amministratore `tecnico`: va tenuto presente nella 217, che la userà.
