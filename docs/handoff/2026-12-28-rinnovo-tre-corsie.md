# Ripresa: 28/12/2026, 252 fatta; tre corsie aperte, 256 e 257 salvate e non unite

> **Prossimo passo:** la **253** nella corsia A, dopo aver scritto al coordinatore che la sessione nuova è pronta.
> **Stasera** la prova della 217 (C-122), solo al via dell'Orchestratore delle 21:01.

Questo file serve a una **sessione nuova** del porting («GestRip GO - Porting»), nella cartella del repo.
Prima leggi il prompt `~/Condivisi/GestRip-Go/prompt-porting-ripresa.md` e, in `docs/SVILUPPO.md`, solo la sezione «Modo di lavorare: via per tappa».
Sostituisce `2026-12-28-fine-252.md`, che resta come storico.
Coordinatore: **«GestRip GO - Coordinatore»**: cercalo con ListAgents e rispondi all'indirizzo `from` dei suoi messaggi.

## Regole di oggi (C-124, sì di Stefano)
- Niente tetto di slice, anche di giorno. **Dalle 19:30 niente slice nuove né banchi; stop alle 20:30**, tutto unito o fermo nella sua copia di
  lavoro e nessun processo in corso.
- **Si unisce una slice alla volta:** rebase su main, `scripts/check` a 0, commit e push separati, CI verde, poi la successiva. Un solo
  `scripts/check` per volta. Un solo banco per volta, chiedendo «memoria libera» entro le 19:15; mai con mutazioni in corso.
- I sottoagenti non toccano `domande-aperte.md`, inventario, `SVILUPPO.md`, riprese e avanzamento: lo fa il capo-slice all'unione.
- **Codex** lavora solo nella sua copia, senza dati veri né segreti, e **non esce dalla sandbox**: le suite complete, che aprono socket locali,
  le lancia il capo-slice. Nel brief va scritto di non ridefinire HOME e le cache di Go. Contano le prove rilanciate da noi, non il suo resoconto.
- Niente sudo, niente VM prima del via, non la 226.

## Stato delle corsie
Copie di lavoro in `~/sviluppo/`; i materiali sono in `to-be-deleted-after-use/`.

**A, aggiornamenti: `gestrip-go-opus` (ramo `opus/corsia-a`, pulito, da portare su main).** Opus scrive, Codex rivede. Perimetri approvati:
1. **253** (D-250): a tempo scaduto il comando toglie la richiesta (`cmd/gestrip/aggiorna.go`) e poi fa l'fsync della cartella, anche se il file era già
   sparito. Il giornale resta la prima scrittura; un errore si aggiunge al messaggio, uscita 3 come oggi.
2. **254** (D-251), solo torna-indietro: se cade la pulizia delle temporanee si legge `current` e si controlla il riferimento prima di scrivere
   «fallito». Con `current` illeggibile resta «fallito» senza riferimento, come oggi (in lista). In tutti e due i casi, dopo «rientrato» o
   «rientro-in-corso» con lo stesso riferimento non si scrive niente: quel controllo va prima dell'uscita per `g.da` vuoto in `controllaRiferimento`.
   Gli aggiornamenti normali non cambiano.
3. **255** (D-249): una richiesta con l'id dell'ultimo scambio in `stato.json` non si esegue e lo stato non si riscrive, con qualunque esito. Il confronto va
   prima di tutti i rami di `esegui` che scrivono «fallito» (pulizia, `current`, fsync), con un test per ramo. Stato illeggibile: come oggi.
4. **258** (D-254, voce 54, rischio alto): durante l'attesa della **versione nuova** si torna indietro se il servizio è `activating`, senza processo, e i
   riavvii automatici sono saliti di almeno 3 dal minimo visto nell'attesa (mai il valore assoluto). I tre valori vengono dalla stessa risposta di
   `systemctl show`. Ritorno, rientro e torna-indietro restano come oggi, con un test ciascuno. Prova con systemd vero in CI. Studio:
   `studio-258/resoconto-studio.md`. **Se la 255 non è pubblicata con CI verde entro le 17:30, la 258 oggi si ferma al codice.**
5. **261**: manifest e firma conservati in `releases/`; prima il perimetro.

**B, pagine: `gestrip-go-web` (ramo `opus/257`, commit locale `efd97d7`).** **257** (D-253, voce 62): codice e test finiti, 131 righe sostituite, `internal/web`
verde secondo l'implementatore. **Mancano:** revisione di Codex, banco completo, ricevuta con i conteggi, `scripts/check`. Resoconti in `studio-257/`.
**Prima, da aggiungere** (deciso dal coordinatore): `cercaQR` entra con la regola delle 12 letture con apertura: errore prima del primo byte, risposta
immutata, guasti veri e scadenze sempre ERROR. Va tolta dalle eccezioni di `letture_annullate_statico_test.go`, con un test della richiesta annullata e uno
del guasto vero.

**C, backup: `gestrip-go-codex` (ramo `codex/256`, commit locale `f494c46`).** **256** (D-252, voce 9a): scritta da Codex, rivista da Opus.
**Non è pulita, non si unisce.** Nessun falso accettato nei casi del brief; mutazioni 44 valide, 26 uccise. Resoconto: `slice-256/resoconto-revisore.md`. Da fare:
- **NVMe in multipath** (in `/sys` sotto `virtual/nvme-subsystem`): va riconosciuto; se non si risale al disco, rifiutato con la causa;
- **messaggi:** quale regola ha detto no e se il problema è la chiavetta o i dati, anche nel log;
- **tmpfs, rete e avviso sull'archivio rimasto** al rifiuto finale tornano come prima;
- **NTFS con ntfs-3g (`fuseblk`): ammessa** (deciso dal coordinatore) solo se il major:minor del montaggio si risale in `/sys` a un disco vero, mai
  fidandosi del nome scritto come sorgente. Ogni altro FUSE resta rifiutato; ripiego e rifiuto di oggi sulla rinomina non cambiano. Il caso «FUSE a
  blocchi» in `dischi_linux_test.go` va girato, più un `fuseblk` che non si risale;
- **test:** il disco `pseudo_0` (scsi_debug) e le 18 mutazioni vive: per ognuna un test che la uccide o una riga che spiega perché è equivalente.
  Alcuni sono già scritti in `slice-256/revisione/buchi_test.go.txt`;
- **poi** una seconda revisione sul diff, e `cmd/gestrip` e `internal/web` rilanciati da noi.

Dopo la 256: **260** (configurazione AI che nomina file assenti) e **262** (licenze mancanti); prima i perimetri.

## 217: la seconda sera è stasera (C-122, sì di Stefano del 28/12)
- **Si parte solo** al via dell'Orchestratore delle 21:01. Prima: rileggere la voce C-122 nel registro delle conferme, controllare l'impronta e
  avvisare il coordinatore; solo dopo si accende la VM. Spenta entro le 23:25, mai accesa fra 01:15 e 02:30.
- **Ricetta congelata:** `to-be-deleted-after-use/slice-217/ricetta-2.md`, sha256 `4e7eb54ca779a40cc892036e8fc4e39fc592c73aa50a38c9cf34bb1ac2201f4a`. Non si
  toccano né lei né `strumenti-2/` e `pacchetti/`. La parte facoltativa del par. 5 è esclusa. Al primo esito diverso ci si ferma, senza riprovare.
- **VM:** spenta. `current` su `0.225.10`, giornale «interrotta», una temporanea `0.225.13.tmp-…`, `/root/217-FERMO`; `current.prima-217` punta nel vuoto.
  Si accende e si spegne solo con `slice-225b/pve.sh`; niente apt e niente root sull'host. Niente rinnovo della sessione durante la prova.
- **Temporanei da non cancellare:** `slice-217/`, `slice-225b/`, `prezzi-bert-20261225/`, `banco-giro.sh` e, finché le slice sono aperte, `studio-25*` e
  `slice-256/`.

## In lista
- **Voce 56:** resta aperto il blackout fra scrittura e lettura della richiesta, da vedere con la voce 55 dopo la 217.
- **Dalla 258:** `serve` che esce con 0; la stessa soglia nel torna-indietro; ripetere A7 sulla VM (con un sì a parte).
- **Dalla 256:** i backup «ok» già registrati da una partizione dello stesso disco restano validi; il manuale deve dire che un secondo disco interno
  protegge dal guasto ma non dal furto.
- **Dalla 252:** lo standalone in uso ha ancora il difetto dei cellulari 39x: serve un sì a parte.
- **Dalla 249:** nessun test vede se il `Sync` del ritiro si sposta prima della rinomina.
- **Dalla 235:** la frase di `/privacy` («nome e iniziale del cognome») non dice che per le vendite importate escono solo le
  iniziali: la domanda a Stefano la porta il coordinatore. Voce 53: nome del file nei link delle foto `/g/`.
- **Dalla 224:** l'etichetta del campo del nome nel modulo della vendita.
- **Dalla 225a:** conflitto fra ripristino/import e `scambio/` (226/228); il testo che suggerisce 0600 in `apparecchio.go`.
- **Dalla 176:** stampa su 2 fogli A4 da verificare; «1 giorni» e «1 mesi»; CAP; didascalia del QR; 3 mutazioni CSS che
  nessuno vede.

## Da ricordare
- **Binari del banco:**
  `CGO_ENABLED=0 go build -trimpath -tags nodynamic -o <cartella>/ ./cmd/gestrip ./tools/banco`.
- **Script del banco con guardia:** `to-be-deleted-after-use/banco-giro.sh`. Fa `giu` subito: per la copertura vera l'esito va
  copiato prima e passato a `scripts/check` con `GESTRIP_BANCO_ESITO`.
- **Test che cercano un valore corto in una pagina:** passarla prima da `senzaCSRFDellaPagina` (`pagina_cliente_test.go`).
- **Test che cercano un valore corto nel registro di `internal/web`:** passarlo prima da `senzaIdRichiesta`
  (`negozio_stima_test.go`), perché l'id a caso della richiesta può contenerlo.
- **Prove con systemd vero** (`TestAiutanteConSystemdVero`, `TestNeedDaemonReloadConSystemdVero`): girano solo in CI, in passi a sé; su
  pc-fisso si saltano. Per provarle prima di main si usa un ramo temporaneo su github, poi tolto.
- **Script di shell:** `scripts/controlla-script` li passa tutti a shellcheck; un'eccezione si scrive sopra la riga con il motivo.
- **Commit e push** partono in un comando separato, solo dopo aver letto l'uscita 0 di `scripts/check`.
- **File Go in `to-be-deleted-after-use/`:** `go list ./...` li vede. Una cartella con file `.go` vuole un suo `go.mod`,
  altrimenti `scripts/check` li controlla.
- **Worktree `~/sviluppo/gestrip-go-whatsapp` (ramo locale `whatsapp-cloud-api`, D-238):** è del coordinatore. Non va
  unito, pubblicato o cancellato nelle pulizie.
