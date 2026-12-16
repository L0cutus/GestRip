# 203 — Ricetta fissa del programma dell'AI (T5.1)

- **Via:** di Stefano del 16/12/2026, scritto nel pannello del coordinatore («1. ok 2. ok 3. ok», T5 senza hardware);
  5ª slice del giro, confermata dal coordinatore alla sessione nuova del porting. Piano:
  `~/Condivisi/GestRip-Go/piano-T5.1-T5.3-bozza.md`, approvato il 14/12 («T5 1-8 come consigli»), riga della 203.
- **Decisioni:** **D-206** (coordinatore, 16/12/2026: forma della ricetta, verifica del modello con ricordo solo in
  memoria, programma regolare ed eseguibile, porte fuori dall'intervallo effimero, limiti per l'installer; aggiunte dopo
  la prima stesura: `OOMPolicy=continue` per l'installer, `gestrip modelli` legge `modelli_cartella`, niente ricetta
  scritta dall'installer prima della 205). Applicate anche D-198 (catalogo vuoto) e D-204 (porta d'esempio 47301
  cambiata). Righe dell'inventario scritte dal coordinatore.
- **Voci:** nessuna voce dell'inventario cambia stato (la ricetta è infrastruttura della T5.1).
- **Modelli:** tutto Opus. Implementatore, revisore e mutazioni sono sottoagenti; il capo-slice ha fatto check, banco,
  il controllo delle impronte e la correzione di `portaLiberaPerTest`.
- **Commit:** 203a (`447ae3e`, test) e 203b (questo).

## 203a — `TestNienteOrfani` stabile (voce 18)
- **Causa:** il test. Dopo il SIGKILL al figlio il supervisore riavvia in 10 ms e il «nonno» nuovo scrive subito il pid
  del nipote; se il test vedeva tardi la morte del nipote, la sua `os.Remove` cancellava il file già nuovo e `leggiPid`
  aspettava fino ai 20 s. Riprodotto sotto carico (1 caduta su 1280 giri `-race`); con 100 ms forzati prima della
  `Remove`, 3 cadute su 3 in 20,3 s, come in CI (20,27 s).
- **Correzione:** niente `Remove`; si aspetta il figlio nuovo pronto e si controlla che il nipote sia nel suo gruppo
  (`nipoteNelGruppo`, anche per la prima generazione). Circa 9000 giri sotto carico senza più quella caduta.
- **Seconda causa trovata per strada:** `portaLiberaPerTest` provava solo 127.0.0.1; una porta occupata da un altro
  programma su un altro indirizzo (sul PC di sviluppo Syncthing su 22000) passava, e il supervisore rifiutava la salute
  («in ascolto anche fuori da 127.0.0.1»): 2 cadute su circa 9000 giri. Ora la porta si prova anche su tutte le
  interfacce.

## 203b — Cosa cambia
- **File dell'apparecchio, estrazione:** `sidecar_estrazione_modello` (nome del catalogo incorporato),
  `sidecar_estrazione_programma` (assoluto, file regolare con almeno un bit x; i collegamenti si seguono, nel comando
  resta il percorso scritto, per `/opt/gestrip/current/…`), `sidecar_estrazione_porta`, `_salute` facoltativa; chiave
  nuova facoltativa `modelli_cartella` (default `/var/lib/gestrip-models`). Le tre righe vanno insieme; un nome fuori
  catalogo si rifiuta alla lettura (oggi: «il catalogo di questo GestRip è vuoto»). La riga libera della 111
  `sidecar_estrazione = …` si rifiuta e il messaggio indica le righe nuove. La trascrizione resta a riga libera (D-199).
- **Argomenti fissi** (`apparecchio.ArgomentiEstrazione`), quelli della 112: `-m <cartella>/<file> --host 127.0.0.1
  --port {porta} --device none -ngl 0 -t 4 -c 2048 -np 1 --jinja --reasoning off -n 256 --cache-ram 0`; ambiente del
  figlio solo `CUDA_VISIBLE_DEVICES=`. `ThreadEstrazione = 4` e `ContestoEstrazione = 2048` **si rivedono con le
  misure della 207** sul mini PC (scritto anche nel PIANO).
- **Verifica prima di ogni avvio:** gancio generico `sidecar.Comando.PrimaDiAvviare` (fase nuova `controllo`; `sidecar`
  non importa `modelli`). Per l'estrazione: `modelli.ControllaCartella` (sola lettura, lo stesso controllo della 202,
  ora tirato fuori da `preparaCartella`), poi `modelli.Ricordo.Verifica`. Se non va, il figlio non parte, il registro
  scrive un `sidecar.Motivo` fisso (per esempio «modello non verificato: impronta SHA-256 sbagliata», «cartella dei
  modelli non sicura»; ogni altro errore diventa «errore», mai percorsi né impronte) e si riprova con le attese
  crescenti. GestRip resta su.
- **Ricordo solo in memoria:** la prima verifica di ogni processo è completa; si ricordano Buono e ImprontaDiversa per
  chiave del file (dispositivo, inode, dimensione, mtime, ctime) presa con `f.Stat()` sul descrittore che si legge,
  prima e dopo il calcolo; un file cambiato durante il calcolo non si ricorda. La verifica gira nel contesto dei lavori:
  non ritarda `serve` e l'arresto la interrompe.
- **Porte:** `sidecar_*_porta` (tutte e due le famiglie) dentro l'intervallo effimero
  (`/proc/sys/net/ipv4/ip_local_port_range`, altrimenti 32768–60999) si rifiutano; il messaggio elenca gli spazi
  liberi o dice di allargare l'intervallo. Porte d'esempio **27301** (estrazione) e **27302** (trascrizione): sotto
  32768, non in `/etc/services`, non di GestRip. `TestSidecarVero` ora vuole la porta sotto 32768.
- **`Regole.SoloForma`:** `IndirizzoInterno` (comandi dei link) e `CartellaModelli` controllano solo la forma delle
  righe, senza disco, `/proc` né catalogo: un programma assente o il catalogo vuoto non fermano i comandi dei link.
- **`gestrip modelli`:** `-config` (default `/etc/gestrip/apparecchio.conf`); la cartella è `-cartella`, poi
  `modelli_cartella` del file, poi il default.
- **Documenti:** SVILUPPO, sezioni nuove «Ricetta fissa dell'estrazione (slice 203, D-206)» e «Limiti di memoria del
  servizio per l'installer (slice 203)»; sezioni 111 e 202 aggiornate. PIANO §1.8: ricetta, porte, limiti.
- **Per l'installer (T5.4):** `MemoryMax=5G`, `MemorySwapMax=0`, `KillMode=control-group`, **`OOMPolicy=continue`**
  (D-206). Conto: llama-server circa 1,05 GiB + due figli delle foto circa 1540 MiB ciascuno + gestrip circa 0,2 GiB,
  caso peggiore circa 4,3 GiB, margine circa 15%; si rivede con la 207. L'installer **non scrive la ricetta prima
  della 205** (con il catalogo vuoto fermerebbe `serve` e i comandi che leggono il file). Nessun file systemd nel repo.

## Per il manuale
- GestRip avvia da solo il programma dell'AI del PC solo se nel file dell'apparecchio ci sono tre righe: il nome del
  modello (uno di quelli che mostra `gestrip modelli elenco`), il percorso del programma e la porta.
- La porta va scelta sotto 32768 (per esempio 27301): GestRip rifiuta le porte che il sistema usa per le connessioni
  in uscita, e lo dice all'avvio.
- Prima di ogni avvio GestRip controlla che il modello scaricato sia quello giusto e che la sua cartella sia protetta.
  Se non lo è, l'AI non parte, nel registro compare «modello non verificato» e GestRip riprova da solo più tardi; tutto
  il resto funziona normalmente.
- Il controllo completo del modello si fa a ogni avvio di GestRip e, con un modello grande, può durare qualche minuto;
  dopo si rifà solo se il file cambia.
- La vecchia riga `sidecar_estrazione = …` non vale più: GestRip si ferma all'avvio e indica le righe nuove.
- Oggi il catalogo dei modelli è vuoto: l'AI del PC del negozio arriverà con la scelta del modello (slice 205 e 207).

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. Tutto corretto prima del banco:
- **M1:** con l'impronta diversa lo SHA-256 si rifaceva a ogni tentativo, per sempre → ora ricordata.
- **M2:** `serve` non controllava la cartella dei modelli (e SVILUPPO lo dava per garantito); `gestrip modelli` non
  leggeva `modelli_cartella` → `ControllaCartella` nel gancio, decisione C3 del coordinatore.
- **B1** messaggio delle porte; **B2** `IndirizzoInterno` che cadeva per i controlli d'ambiente (`SoloForma`); **B3**
  chiave del ricordo dal descrittore aperto; **B4** quattro test più forti (file cambiato durante il calcolo, ordine
  gancio→avvio, percorso del modello nel finto, rifacimento dopo il cambio); **B5** intervallo effimero iniettato nei
  test di `serve`; **B6** porta della corsa vera; avvisi di gopls (`errors.AsType`, un solo ricevitore di `Motivo`).
- **S2** (memoria di base dei figli delle foto): conto rifatto, 5G basta ancora.

## Mutazioni
Sottoagente Opus, circa 20 minuti. **40 mutanti** che compilano, sul codice finale: confini delle porte e spazi
liberi, argomenti e ambiente, gancio e contesto, programma, chiave e confronto del ricordo, `ControllaCartella`,
Motivo nel registro, `SoloForma`, priorità di `-cartella`, `Effimere` da `serve`.
- **Primo giro:** 35 uccisi. Sopravvissuti: M05 non raggiungibile (intervallo che finisce sotto 1023), M25 e M26
  equivalenti (ricordo non azzerato a chiave identica; mtime coperto dal ctime su Linux), M18 e M53 buchi dei test.
- **Test aggiunti** (solo `_test.go`): `TestProgrammaEseguibileSoloDaGruppoOAltri`, `TestServeIntervalloEffimeroIniettato`.
- **Finale:** 37 uccisi, 3 equivalenti o non raggiungibili, 0 buchi. **Difetti veri: nessuno.**
- **Codice di produzione identico** prima e dopo le mutazioni (`md5sum -c`, 10 file) e identico al diff del banco
  (confronto del diff senza i `_test.go` e dei file nuovi).

## Banco
- **s203a**, sul codice finale (correzioni della revisione e C1–C4 comprese): **tutto VERDE al primo giro**, 32 minuti,
  memoria minima 49 GB. HTTP: 133 scenari, 1775 passi, 0 inattese. Browser: 60 scenari, 120 viste, 0 inattese,
  0 errori.

## Check
- Con l'esito di s203a: `scripts/check` esce 0, copertura 298 chiuse su 353 e 0 rosse.

## In lista (non fatto qui)
- Le porte di `serve` (47101 e 47102) cadono nell'intervallo effimero di default: slice a parte (coordinatore).
- Il controllo del programma guarda i bit x, non `access(X_OK)` per l'utente del servizio: se quell'utente non può
  eseguirlo, lo dice il supervisore a ogni tentativo («permesso negato»).
- `ControllaCartella` controlla la cartella dei modelli, non quelle sopra.
- La ricevuta 111 ha ancora la porta 47391 nel comando della corsa vera (SVILUPPO avverte).
- Il tempo dello SHA-256 su un modello vero di qualche GB non è misurato (207).
