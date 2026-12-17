# 205 — Provare un modello nuovo senza toccare quello in servizio (T5.1, D-208)

Slice del giro notturno del 17/12/2026 (4ª di 5, via dell'Orchestratore autorizzato da Stefano). Piano
`piano-T5.1-T5.3-bozza.md`, riga 205; perimetro tecnico approvato dal coordinatore prima del codice (D-208).

## Cosa cambia

- **Comando nuovo:** `gestrip verifica-modello -candidato NOME [-programma FILE] [-porta N] [-cartella CARTELLA]
  [-config FILE] [-casi FILE,…] [-per-categoria N]`. NOME è una voce del catalogo incorporato dei modelli (oggi vuoto,
  D-198: il comando lo dice ed esce con 2). Il comando:
  1. controlla la cartella dei modelli e il file della voce (dimensione e SHA-256), come il gancio della 203: un modello
     non verificato non parte mai;
  2. controlla la memoria: serve la dimensione del modello più 1 GiB di memoria disponibile;
  3. accende un llama-server **solo per la prova**, con la ricetta fissa della 203 (stessi argomenti), sulla porta
     `-porta` (default 27303, fuori dall'intervallo effimero, diversa dalle porte dei sidecar del file, libera);
     ambiente minimo (`CUDA_VISIBLE_DEVICES=` vuoto, niente di GestRip), priorità bassa (nice 19), muore con il comando;
  4. fa girare il banco del modello della 112 (campione `-per-categoria 10` = 300 casi), legge il picco di memoria
     (VmHWM) del server, lo spegne;
  5. stampa il resoconto di sempre più il **verdetto** con una riga per soglia.
- **Uscite:** 0 promuovibile, 3 non promuovibile, 1 corsa interrotta, server che non parte o che si ferma durante la
  corsa, memoria insufficiente, modello non verificato; 2 opzioni sbagliate. Senza `-candidato` il comando fa come prima.
- **Non tocca** il sidecar in servizio, il file dell'apparecchio (solo letto, nella sola forma), il database, i download.
  La promozione resta a mano (cambiare `sidecar_estrazione_modello`), fuori da questa slice.
- **Casi incorporati:** i quattro banchi di `bench/modello` (1720 dettati, 476 KB) sono dentro il binario
  (`bench/modello/casi.go`), perché sul PC del negozio il repo non c'è. Anche `verifica-modello` senza `-candidato` li
  usa (un'unica fonte); `-casi` resta per file in più, che compaiono nel resoconto ma **non** nel verdetto. Con
  `-candidato` un `-casi` che ripete uno dei banchi incorporati è un errore d'uso.
- `internal/sidecar`: `AvviaUnaVolta` (server acceso una volta, riusa avvio, salute e arresto del supervisore);
  `avvia` del sidecar in servizio è invariato (priorità 0, stesso codice di prima, con un test che lo controlla).

## Soglie (D-208, decise prima di qualsiasi corsa vera)

Assolute, scritte in `internal/verifica/verdetto.go` e in `docs/SVILUPPO.md`. **Sono modificabili da Stefano.** La
**f (p90) va rivista con le misure della 207** sul mini PC vero: oggi è misurata sulla macchina dove gira la prova.

| | Soglia |
|---|---|
| a | schede tutte giuste ≥ 85% del campione |
| b | nessun file (B, C, D, D2) sotto il 70% |
| c | preventivo giusto ≥ 95% e acconto giusto ≥ 95% |
| d | acconti inventati = 0 e buste inventate = 0 |
| e | risposte illeggibili ≤ 1% e rifiuti ≤ 1% |
| f | tempo per scheda p90 ≤ 3 s |
| g | picco di memoria (VmHWM) di llama-server ≤ 2 GiB |

Confronti fra interi; le stampe delle soglie «al più» sono arrotondate per eccesso (mai «3000 ms … mancata»).

## Corsa vera (17/12, «memoria libera» del coordinatore, guardia sotto 10 GB mai scattata)

- **Build di llama.cpp:** tag **b12503** (commit `4577932`), compilata solo CPU nei temporanei della slice
  (`-DGGML_CUDA=OFF -DLLAMA_CURL=OFF -DBUILD_SHARED_LIBS=OFF -DLLAMA_BUILD_UI=OFF -DLLAMA_USE_PREBUILT_UI=OFF`, Release,
  `nice 19 -j4`). La b12503 della 112 era stata cancellata; l'unica build rimasta sul PC (abeada3, del 6 ottobre) non legge
  il Qwen 3.5 0.8B («tensor blk.24.attn_norm.weight not found»): il primo tentativo è finito con uscita 1 e nessun
  processo rimasto, come deve. Senza `LLAMA_USE_PREBUILT_UI=OFF` la build cade sul download dell'interfaccia web.
- **Modello:** `gestrip-Qwen3.5-0.8B-v3-Q4_0.gguf` (500 MB), voce di catalogo iniettata dal test `TestCandidatoVero`
  (saltato di default; variabili `GESTRIP_PROVA_CANDIDATO_*`, vedi SVILUPPO).
- **Esito: non promuovibile (uscita 3)**, 300 casi in 219 s:
  - a. schede tutte giuste 81,6% (245/300): mancata;
  - b. B-difficili 62,2% (56/90): mancata; C 70,0% (21/30), D 98,0% (98/100), D2 87,5% (70/80): ok;
  - c. preventivo 91,3% (274/300) e acconto 93,0% (279/300): mancate;
  - d. acconti inventati 2: mancata; buste inventate 0: ok;
  - e. illeggibili 0/300, rifiuti 0/300: ok;
  - f. p90 868,3 ms (mediana 718, max 1075): ok;
  - g. VmHWM circa 920 MiB: ok.
- I punteggi coincidono con la corsa della 112 sugli stessi 300 casi (245/300, B 56/90, C 21/30, D 98/100, D2 70/80, 2
  acconti inventati): i casi incorporati danno lo stesso banco letto da file. Le soglie non sono state toccate dopo.
- Dopo la corsa una sola correzione di stampa: la riga g diceva «più di 920 MiB» (sembrava una stima per difetto), ora
  «920,x MiB» con un decimale per eccesso.

## Controllo dei dati dei banchi incorporati

Chiesto dal coordinatore prima di incorporarli. I quattro file sono gli stessi già nel repo pubblico dal 03/11/2026
(README di `bench/modello`): dettati inventati per costruzione, nomi combinati da elenchi comuni (675 nomi diversi),
oreficerie del generatore (14, due già rinominate «Oreficeria Inventata Alfa/Beta» con l'ok di Stefano del 03/11). Gli
80 telefoni, tutti in `B-difficili.jsonl`, cominciano tutti con il prefisso inesistente «300» (contati con un'espressione
regolare: 80 su 80). Nessun dato di clienti veri.

## Per il manuale

- Il tecnico può provare un modello nuovo dell'AI senza fermare il negozio: `gestrip verifica-modello -candidato NOME`.
- La prova accende l'AI nuova a parte, con priorità bassa, e la spegne alla fine; quella in uso continua a funzionare.
- Alla fine dice «promuovibile» o «non promuovibile» e, per ogni soglia, il valore misurato e se è passata.
- Il modello si cambia a mano solo dopo un «promuovibile».
- Serve memoria libera pari al modello più 1 GiB; se manca, la prova non parte.

## File (niente `serve`, pagine, rotte, template, JS/CSS)

`bench/modello/README.md`, `bench/modello/casi.go` (nuovo), `bench/modello/casi_test.go` (nuovo),
`cmd/gestrip/candidato.go` (nuovo), `cmd/gestrip/candidato_linux_test.go` (nuovo), `cmd/gestrip/figlio_linux_test.go`,
`cmd/gestrip/main.go` (solo il ramo `verifica-modello` e l'uso), `cmd/gestrip/verifica.go`, `cmd/gestrip/verifica_test.go`,
`docs/SVILUPPO.md`, `internal/apparecchio/apparecchio.go` (`LeggiCon` diviso, risultato invariato),
`internal/apparecchio/candidato.go` e `_test.go` (nuovi), `internal/sidecar/figlio.go`, `figlio_altri.go`,
`figlio_linux.go`, `sidecar_linux_test.go`, `internal/sidecar/unavolta.go` (nuovo), `internal/verifica/casi.go`,
`internal/verifica/verdetto.go` e `_test.go` (nuovi), `tools/notices/elenco.go` (i `.jsonl` incorporati sono nostri;
`THIRD_PARTY_NOTICES` rigenerato e identico). Senza banco docker (ok del coordinatore: la slice non cambia `serve`).

## Revisione (sottoagente Opus, sola lettura)

0 ALTA, 1 MEDIA, 6 BASSE, tutte corrette:
- **MEDIA:** Ctrl-C proprio alla fine dell'avvio poteva lasciare il server acceso (il `defer` dell'arresto veniva dopo
  il controllo del contesto). Ora l'arresto è registrato subito; test nuovo, rosso con il codice vecchio.
- BASSE: server morto durante l'ultima domanda visto solo per caso (ora `Vivo()` prima del VmHWM e `Ferma()` che dice se
  l'uscita è la nostra); «non mandati» contati come rifiuti (soglia invariata, test statico: nessuno dei 1720 casi è
  fuori misura); p90 e percentuali «al più» stampati troncati; `-config` senza `-candidato` accettato in silenzio;
  `-casi` che ripete un banco incorporato con uscita 1 invece di 2; test del nice 0 del sidecar in servizio e frase
  della documentazione sui test.

## Mutazioni (sottoagente Opus, dopo la corsa vera, `go test` dei soli pacchetti toccati, copie `.go.orig`)

- **Primo giro: 67 uccise su 89 che compilano** (91 provate, 2 non compilavano e sono state rifatte). Codice identico
  a prima alla fine (sha256 del diff controllato).
- 2 sopravvissute equivalenti o quasi (`candidato.go`, `uscito := !p.Ferma() || !vivo` nelle due forme ridotte).
- 20 buchi dei test, chiusi con test nuovi, ognuno provato rosso con la sua mutazione: righe e bordi del verdetto con
  zero casi e degli illeggibili, stampe troncate/per eccesso, margine di memoria, nice 19 scritto come numero,
  intestazione senza `-casi`, letture di `MemAvailable` e `VmHWM` da file finti (con `MemFree` e `VmRSS` diversi), pid
  del picco, codice d'uscita 3 (`codiceDUscita`), id ripetuti fra due file `-casi`, `AvviaUnaVolta` (ascolto ovunque,
  contesto annullato, porta occupata, figlio uscito da solo), `morto()` con uno zombie. Codice dell'app cambiato solo per
  renderlo provabile: `fileMeminfo` e `radiceProc` variabili, `codiceDUscita` estratta da `main`.
- Restano 2 forme della mutazione su `verifica.go:117` (`prima <= n`, `conIncorporati || prima < n`): equivalenti,
  perché un id ripetuto fra due file `-casi` lo ferma già `CaricaTutti` prima di quella riga.
- Con zero casi le soglie d e g restano «ok» (zero contro zero, picco basso): il verdetto è comunque «non promuovibile»
  per a, b, c, e, f; renderle «mancata» sarebbe un cambio di comportamento, non fatto.

## Misura di confronto: BERT v5 di produzione (coordinatore, 17/12)

Chiesta da Stefano e lanciata dal coordinatore (con il sì di Stefano nel suo pannello) contro il traduttore dello
standalone (`-indirizzo`, `-modello gestrip-bert-v5`, gli stessi 300 casi). **Il risultato non è valido:** 0/300 schede
giuste, mentre a mano lo stesso servizio risponde giusto a un caso. Il difetto è fra il modo in cui il Go costruisce la
domanda o legge la risposta e il formato del traduttore, non nel modello. Diagnosi in sola lettura dopo questa slice. Non
cambia né soglie né codice della 205.

## In lista (non fatto qui)

- **Per la T5.4 (coordinatore, 17/12):** l'installer deve fissare una build di llama.cpp **provata con il modello del
  catalogo**; la build del PC (abeada3) non legge il Qwen 3.5.
- Finestra residua di pochi microsecondi: se il server muore da solo fra il controllo di vitalità e il nostro SIGTERM,
  la sua uscita si prende per la nostra (un llama-server vero può uscire con 0 a SIGTERM).
- `/proc/<pid>/stat` illeggibile conta come «server morto» (uscita 1, via prudente).
- `TestNiceDelSidecarInServizio` distingue davvero solo con `go test` a nice 0: sotto `scripts/check` (che gira a nice 19)
  il confronto non vede niente.
- Il tempo massimo per l'avvio del candidato è quello del sidecar (3 minuti), non modificabile da riga di comando.

## Misure

- Implementatore (Opus): circa 60 minuti in quattro passaggi (codice, correzioni della revisione, stampa della g, test
  delle mutazioni), circa 300k token. LSP usato una volta (riferimenti di `verifica.Carica` per `CaricaDa`).
- Revisore (Opus): 3 minuti, circa 116k token. Mutazioni (Opus): 16 minuti, circa 99k token.
- Corsa vera: 219 s per 300 casi, VmHWM circa 920 MiB.
