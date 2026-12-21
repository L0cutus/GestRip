# Ripresa: giro del 21/12, 214b, 216a e console fatte (3 su 5), prossima la 215 alla sessione nuova

> **Giro del 21/12** (via dell'Orchestratore, tetto 5, solo Opus). Fatte: **214b** (`825bc48`, D-225), **216a**
> (`5ab0740`, D-226) e **console** (`947a5b4`, `docs/slices/console-giornale.md`, **D-227**: i comandi della console rispettano il
> giornale). **3 di 5.** La sessione si è rinnovata qui per il contesto (~300k), su richiesta del coordinatore.
> **Prossima la 215** (procedura guidata nell'app per aggiornare e tornare indietro, **rischio alto**: piano
> `~/Condivisi/GestRip-Go/piano-T5.1-T5.3-bozza.md`; in lista per lei i 110 minuti di attesa vicino all'apertura e la
> data mostrata = inizio dell'aggiornamento nel giornale). **Perimetro al coordinatore prima del codice.** Poi, come 5ª
> se c'è posto, la **216b** (pagina «Aggiornamenti», perimetro già dato con la D-226: al coordinatore solo le differenze;
> dentro anche il **mutante C11** della 216a, il collegamento fra `serve` e il banner dei messi da parte).
> Coordinatore: **«GestRip GO - Coordinatore» [39f962]** (cercalo con ListAgents).
> Nessun job programmato, nessuna conferma aperta, nessun sottoagente o ciclo d'attesa attivo.
> **Temporanei:** `slice-213/esito-s213b/` si tiene finché non è decisa la voce 48; `slice-214b/` ha solo la prova della
> voce 49 (si tiene finché la voce non è chiusa); `slice-216a/` e `slice-console/` cancellate dopo la pubblicazione
> (regola A). Il vecchio `to-be-deleted-after-use/video-manuale/v5/smtpfinto/main.go` lo guarda il coordinatore: non
> toccarlo.

Questo file serve a una **sessione nuova** del porting («GestRip GO - Porting»), su pc-fisso, in `~/sviluppo/gestrip-go`.
Prima leggi `docs/SVILUPPO.md` («Modo di lavorare: via per tappa», con la regola della nota 8) e il prompt
`~/Condivisi/GestRip-Go/prompt-porting-ripresa.md`. Questo file sostituisce `2026-12-21-fine-216a.md`, che resta come
storico.

## Stato al 21/12
- **console** (`947a5b4`, ricevuta `docs/slices/console-giornale.md`, **D-227**, supera la D-220 F solo per il backup a mano):
  guardia comune (`cmd/gestrip/guardia_console.go`: root rifiutato con il proprietario della cartella dei dati nel
  messaggio, lucchetto del giornale esclusivo tenuto fino alla fine, rifiuto con giornale fermo o richiesta presente,
  uscita 1) per reset-link, primo-titolare, invito, esporta-dettati, backup, backup-remoto, prova-backup, chiave-backup,
  chiave-sftp; verifica-backup passa con il giornale fermo; prima il lucchetto del giornale poi quello dei backup;
  notturno ed «Esegui adesso» invariati. Banco intero verde al primo giro. Voci **50** (manuale) e **51** (`-db`
  attraverso un collegamento simbolico) nuove. **3 di 5.**
- **216a** (`5ab0740`, ricevuta `docs/slices/216a-pulizia-dei-resti.md`, **D-226**): l'aiutante pota `releases/` (3 versioni,
  mai corrente, Da, A o più nuove); `serve` pulisce ogni giorno fra 07:00 e 19:59 (ultime 3 `scambio-prima` e
  `prima-di`, messi da parte e `dopo-*` a max(nome+90, primo avviso+14), mai senza avviso, niente con `stato.json`
  assente), svuota i download senza indirizzo, banner al titolare dal 76° giorno; banco intero verde al primo giro.
  S-a, S-b, S-c (avviso, «tieni ancora», foto nei messi da parte e informativa) le porta il coordinatore
  a Stefano.
- **Giro del 21/12:** **214b** (`825bc48`, ricevuta `docs/slices/214b-rientro-automatico.md`, **D-225**: esiti «rientro-in-corso» e
  «rientrato», db provato in `messi-da-parte/<…>/prima-provata/` e mai in `scambio-prima`, inode di tutti i vicini,
  disfa fermato al primo errore, login non annullati, uscita 1, riprova rifiutata senza scrivere `stato.json`; banco
  intero verde al primo giro). Voce **49** nuova (`controllaCopiaIn` accetta una copia in WAL).
- **Giro del 19/12** chiuso 5 di 5: 211b, 201e-1, 221, 222, 222b (ricevute in `docs/slices/`).
- **Giro del 20/12** (via notturno dell'Orchestratore alle 00:37, ricontrollato dal coordinatore; tetto 5): **211c**
  (ricevuta `docs/slices/211c-gestrip-aggiorna.md`, **D-220**: `gestrip aggiorna` con finestra D-215, giornale con
  id, lucchetto proprio dell'aggiornamento, backup verificato sulla chiavetta, richiesta e attesa dell'esito, eccezione
  di `serve`, root rifiutato e lucchetto del giornale su restore/conferma/import; OPS-22 chiusa; banco intero verde al
  primo giro, nota 8 assente) e **201e-2** (ricevuta `docs/slices/201e2-assistente-serratura-e-conferma.md`,
  **D-221**: seconda serratura della nota 8 sulle chiavi in chiaro verso un altro computer, conferma del titolare per
  ogni indirizzo remoto con il pulsante «Conferma l'indirizzo», `remoto_confermato` solo Go; dati sintetici con
  `https://modello-importato.invalid` nell'estrazione senza modello; nota 8 chiusa; banco intero verde al primo
  giro) e **212** (ricevuta `docs/slices/212-ritorno-automatico.md`, `dd70021`, **D-222**: ritorno automatico al
  database di prima, copia fatta dal binario vecchio a servizio fermo, dati della nuova in `gestrip.db.dopo-<id>-<UTC>`,
  esiti ritorno-in-corso/ritornato/fallito-prima e `dati_nuovi`, eccezione stretta di `serve` per la vecchia che chiude
  il caso della D-220, login annullati (D-171); banco intero verde al primo giro) e **213** (ricevuta
  `docs/slices/213-aggiornamenti-da-internet.md`, `b5f4bed`, **D-223**: canale e indirizzo in `apparecchio.conf`,
  canale della macchina in `Ammissibile` anche per chiavetta e aiutante root, controllo giornaliero al minuto della
  macchina fra le 7 e le 20, spento senza indirizzo o chiavi, indice firmato per canale, tar in `os.Root`, banner solo
  titolare, nessuna installazione; banco verde al terzo giro: s213b caduto su `tentativi`, voce 48) e **214** (ricevuta
  `docs/slices/214-torna-indietro.md`, **D-224**: `gestrip torna-indietro` solo a negozio chiuso, backup verificato,
  database di prima da `scambio-prima/<id>`, quello scritto dopo e collegamenti fissi di tutti i media in
  `messi-da-parte/<AAAAMMGG-hhmmss>-<id>/`, versione di prima con `sa: torna-indietro-1`, riprova dopo un tentativo
  fallito pulito, media tolto da `ReadOnlyPaths` dell'aiutante; banco intero verde al primo giro). **5 di 5.**
- Bozza della slice del supervisore BERT mandata al coordinatore (18/12): in coda, parte solo dopo la conferma su
  dettati veri.
- **D-216** (Stefano, 18/12): BERT si conferma con l'esperienza di Stefano in negozio più una prova misurata sui
  dettati raccolti con i nomi in pseudonimi; la pianifica il coordinatore, il passo sui dati passa da una richiesta di
  conferma. Il supervisore BERT resta in attesa.
- La prova di BERT su dettati veri la chiede il coordinatore a Stefano: il porting non tocca dati veri. Il
  collegamento al supervisore (secondo tipo di ricetta, torch solo CPU sul mini PC) è una slice a parte, solo se
  BERT passa anche lì.
- **In lista dalla 212 (D-222):** comandi della console senza controllo del giornale (backup, prova-backup,
  backup-remoto, reset-link, invito, primo-titolare, esporta-dettati), slice a parte prima del cutover (non entrata nella
  214); per la T5.4 database in una sottocartella sua (stringere `ReadWritePaths`) e `Restart=`; per la 215 i 110 minuti
  di attesa vicino all'apertura; per la 217 `InaccessiblePaths`/`ReadOnlyPaths`, cambio d'utente del figlio, blackout
  fra rinomina del database e `Scambia`; per la 216 pulizia di `scambio-prima/*` e `gestrip.db.dopo-*`. (Il binario di prima della 212 è chiuso dalla 214:
  il torna-indietro vuole `sa: torna-indietro-1`.)
- **In lista dalla console (D-227), per la T5.4:** installer e tecnico mai da root, compreso `primo-titolare`; nome
  dell'utente del servizio; stesso messaggio di root (proprietario della cartella) anche per restore, import, aggiorna,
  torna-indietro e giornale risolvi; voce 50 (manuale cap. 11 e 14).
- **In lista dalla 216a (D-226):** mutante C11 (collegamento fra `serve` e il banner non provato, da coprire nella
  216b o nella 217); per la T5.4 (D-227) installer e tecnico **mai da root**, compreso `primo-titolare`: i comandi si
  lanciano con `sudo -u <utente del servizio>`.
- **In lista dalla 214b (D-225):** rifiuto dell'aiutante che il comando veda subito senza toccare `stato.json` (file a
  parte), slice futura; voce 49; per la 216 `prima-provata/`; per la 217 SIGTERM → chiusura ordinata del database.
- **In lista dalla 214 (D-224):** (214b fatta);
  per la 216 pulizia a 90 giorni di `messi-da-parte/*` e nome `gestrip.db.dopo-…` da allineare; per la 217 EXDEV vero,
  fchown/fchmod veri con uid diversi; bootstrap: la prima installazione vera deve partire da una versione con la 214.
- **In lista dalla 213 (D-223):** 213b («Aggiorna stanotte», userà il lucchetto della cartella dei download) solo con
  perimetro a parte; `tools/pacchetto` per tar, indice e firma dell'indice (217); versione scaricata che resta se si
  toglie l'indirizzo (216); download a negozio aperto senza limite di banda; indice vecchio rigiocato dal server;
  firewall della T5.4 verso il server; voci 46, 47 e 48 di `docs/domande-aperte.md` (48: scenario `tentativi`
  instabile, decide Stefano fra banco e programma; prove in `to-be-deleted-after-use/slice-213/esito-s213b/`, da
  tenere finché la 48 non è decisa). Domande per Stefano dal coordinatore: S1 indirizzo del server, S2 avviso anche
  Telegram/email (per ora vuoto e solo banner).
- In lista dalla 201e-2 (coordinatore): `provider_configured` che non guarda la conferma; mutante 30 della 201e-2.
- **Per la T5.4, dalla 211b:** `TimeoutStartSec` di gestrip.service sotto `TempoAvvio` (15 min); nome dell'utente di
  sistema del servizio; installazione delle unità di `deploy/`.
- Diagnosi BERT: voce **45** (parte 1 fatta nella 219) di `docs/domande-aperte.md` (il traduttore risponde con le chiavi lunghe, il Go legge solo
  le corte e prende un oggetto senza chiavi note per una scheda vuota valida; confermato a mano dal coordinatore, che ha
  visto anche `data_consegna` = data del giorno senza consegna nel dettato).
- **Build di llama.cpp:** la b12503 della 112 è stata cancellata; quella in `~/opt/llama.cpp-abeada3` (usata anche da
  Jarvis) non legge il Qwen 3.5. Per la corsa vera della 205 si è compilata la b12503 solo CPU nei temporanei
  (`-DGGML_CUDA=OFF -DLLAMA_CURL=OFF -DBUILD_SHARED_LIBS=OFF -DLLAMA_BUILD_UI=OFF -DLLAMA_USE_PREBUILT_UI=OFF`; senza
  l'ultima la build cade sul download dell'interfaccia web), poi cancellata. Per una nuova corsa vera va ricompilata.
- Go **1.27.5** dalla riga `toolchain` di `go.mod`; job `vulnerabilita` verde e bloccante. Dopo ogni cambio di `go.mod`
  il test di `tools/notices` cade finché non si aggiorna `tools/notices/elenco.go` e si rigenera.
- **Porting della T4.14 fermo** sulla 184 (commercialista), come prima.
- **Disco:** il 15/12 il RAID1 di pc-fisso si è piantato ed è tornato. Se nel journal compaiono errori NVMe o btrfs,
  fermarsi e avvisare coordinatore, Orchestratore e «Problemi-PC».

## Nota su Jarvis: come funziona `brain addnote` (coordinatore, 17/12)
Scrive la nota, stampa «✓ nota aggiunta a …» e poi fa un relink di tutto il wiki di circa 2 minuti **senza stampare
niente**: non è appeso. La nota è scritta appena compare «✓ nota aggiunta»: **mai rilanciarla**. Con un timeout corto,
fare il grep nella pagina (`~/jarvis/pages/gestrip-AAAA-MM.md` su otto-vps) **prima** di ogni rilancio. Interromperla
durante il relink non rovina le pagine. La nota della 201d è finita tre volte nella pagina: i doppioni li sistema
«Jarvis - Coordinatore» con il sì di Stefano, il porting non tocca la pagina.

## In lista dalla 210, per la 217 e per i test
- **Mutazioni 44 e 45 della 210** (fsync del file e della cartella tolti) non sono osservabili dai test senza toccare
  la produzione: si provano con il taglio di corrente vero della **217**.
- **Test instabile nuovo** `TestMarchioConIlBinarioIntero` (`cmd/gestrip`): caduto una volta nel check del 17/12
  sotto il carico della suite intera (figlio delle foto, CMYK 4000², «memoria, uscita 2»); 10/10 da solo, verde al
  rilancio.

## Per l'installer (T5.4), in lista dalla 206 e dalla 205
- (Dalla 205, coordinatore) fissare una build di llama.cpp **provata con il modello del catalogo**.
- Copiare `THIRD_PARTY_NOTICES` accanto al binario in `/opt/gestrip/current/`, con il LICENSE di llama.cpp e la sua
  cartella `licenses/` della build installata.
- Aggiungere il file PATENTS di libwebp (non è nella cache dei moduli).
- whisper.cpp (MIT) nell'elenco quando l'installer porterà la trascrizione.
- (Dalla 203) limiti di memoria del servizio: vedi ricevuta 203.

## Da fare, ognuno solo con il suo via
- **Porte di `serve` (47101/47102) nell'intervallo effimero** (dalla 203, coordinatore): slice a parte, senza via.
- **200b** (senza via): X-Forwarded-For solo da loopback, tetto dei reset, limitePubblico su /reset, /invito e /configura.
- In lista dalla 200: domanda per Stefano «tenere in coda le email create durante la posta bloccata»; ~363 nomi dei PC
  nei documenti del repo pubblico; «[::1]» come server di posta; proprietario di `apparecchio.conf` non controllato; test
  instabile `TestPartenzaESalute` (`internal/sidecar`). Dalla 202: copie di `rinominaSenzaSovrascrivere`, `spazioLiberoDi` e
  `bloccaCartella` in backup, importer e modelli (una slice di pulizia, se si vuole); il ripiego link+unlink di
  `internal/modelli` non si prova senza un aggancio; PIANO riga 65 senza `modelli`.
- In lista dalla 201d: B1 e B2 della ricevuta (ricarica di `lasciaCodaVuota` quando `fine.coda` ha già segnalato
  qualcosa).
- In lista dalla 203 (ricevuta `docs/slices/203-ricetta-fissa.md`): programma controllato sui bit x e non con
  `access(X_OK)` per l'utente del servizio; `ControllaCartella` non guarda le cartelle sopra; ricevuta 111 con la porta
  47391 nella corsa vera; tempo dello SHA-256 su un modello vero da misurare con la 207.
- **184** (storno ed eliminazione), quando arriva la risposta del commercialista (forse una D «Battuti sul registratore:
  annulla e chiudi»; il coordinatore chiede prima a Stefano). Con la 184: EME-10, EME-12, EME-13 escono (rotte nella
  tabella dei permessi: `TestEmergenzaPermessiConLaRotta` va aggiornato), `emergency.entry_reversal` ed
  `emergency.entry_delete` nell'audit (EME-22). **Il legame della busta resta valido un'ora:** dopo uno storno una pagina
  vecchia può riaddebitare senza riscansionare (proposta: giro di addebito dentro la firma, ricontrollato nella INSERT).
- **189b**, nello stesso giro della 184 (coordinatore): `riparazione_id` pieno confrontato sul banco. Cambia il passo
  `emergenza` della catena (`tools/banco/emergenza.go`, 3 righe invece di 2) e le attese di `emergenza-lettura`,
  `emergenza-riga` (browser), riepilogo, pacchetto e ricevute.
- **190** (manuale, cap. 15) **dopo la 184** (descrive storno e trasmissione). **Il manuale è online** (coordinatore,
  ok di Stefano 12/12, `b274b63`): ogni push che tocca `docs/manuale/**` lo pubblica su
  https://l0cutus.github.io/GestRip/ (workflow `manuale.yml`), quindi il capitolo nuovo esce da solo al push. Link fra
  capitoli `.md` relativi, niente front matter. Se una parte si può fare prima senza
  rifarla, proporlo al coordinatore, che decide.
- Ricevuta 186: in testa c'è la costante `TitoloRicevuta` (domanda al commercialista).
- In lista dal manuale (191–194), da decidere col coordinatore:
  - buste vecchie senza QR salvato con numero doppio: non entrano nella consegna (è la **D-89**, da riaprire solo se il
    caso capita in negozio);
  - testo superato in `provider.go:81` («l'iscrizione dei clienti non c'è ancora»); data «dal AAAA-MM-GG» del riquadro
    dell'attesa diversa dalle altre;
  - figure: tre ritocchi estetici (1.5, 7.4, 8.1), `docs/manuale/img/` a ~7,5 MB; 14.1 e 14.3 contengono il nome
    dell'istanza (`dipendenteman@…`); la 13.17 ha la data d'acquisto 15/10/2026 (striscia gialla dopo il 15/10/2027).
- In lista dalla 198 (ricevuta `docs/slices/198-link-pubblici.md`): testo dell'avviso monco senza `{link}` (il coordinatore
  chiede a Stefano un testo sostitutivo); domanda 43 («Riaccendi con codice nuovo» per un lotto spento per errore); figure
  del cap. 09 (storico e pagina del lotto) da rifare; trigger `buste_link_artigiano_spento` da ricreare se si ricostruisce
  `buste`.
- In lista dalla 199: le miniature restano nella memoria del browser 24 ore anche dopo «Esci» (voluto); la voce ACC-03
  dell'inventario va allineata alla D-192 (coordinatore); `TestSalvaProviderTelegram` instabile (sotto).
- In lista dalla 195: la data «aperta il 10/12» non ha l'anno; dopo un doppio invio di «Svuota» la pagina mostra l'esito
  e l'errore insieme; lettura del riquadro senza test d'errore
  (mutante M40).
- In lista dalla 187 (ragionate): importi enormi portano la tabella del riepilogo oltre il margine (anche Chromium);
  una riga più alta di una pagina andrebbe oltre il fondo (non succede con 255+255 caratteri).
- In lista dalla 189: lo scenario `emergenza-numero-scritto`, se si rompe a metà, lascia un evento aperto e fa cadere
  a cascata `emergenza-scansione-forgiata` (come la forgiata stessa); la correzione di `TestServeOptionsAsterisco` non
  si riproduce su pc-fisso (guardare la CI).
- In lista dalla 183: «Scegli» provato solo nei test Go; senza JS aliquota e pagamento nascosti restano quelli del
  disegno; lo scenario browser `emergenza-scansione` regge finché la 2/26 sta fra le 50 voci della Ricerca.

## Domande aperte e limiti
- `docs/domande-aperte.md`: 40 (D-182) e 42 (D-181) decise; 33, 34 (al cutover, con D-171), 35 (dal vivo), 36 e 37
  (accettate); 16, 22 (al cutover), 24, 25 in lista; 19 (orologio); 31 chiusa nella 201d; 18 chiusa nella 203a; 44 nuova (in lista); 32; 39 (resta); 41 fatta nella 189; 43 nuova (198,
  per Stefano).
- Test instabili (`TestNienteOrfani`, voce 18, corretto nella 203a): `TestStimaNegozioGuasto` (23), `TestLavoratoreFotoCheLoStandaloneAccetta` (32),
  `TestSalvaProviderTelegram` (cerca «AAH» in tutto il registro: un `x-request-id` casuale può contenerlo; 199, in lista),
  `TestPartenzaESalute` (`internal/sidecar`, caduto una volta il 15/12 senza righe d'errore, 20 su 20 da solo; 200),
  `TestAutenticaACostoPieno` (tempi, già noto dalla 038; caduto nella CI della 200, verde al rilancio).
  `TestNiceDelSidecarInServizio` (`internal/sidecar`): cade solo ripetuto nello stesso processo (`-count=15`), anche
  prima della 205b; con `-count=1` passa (ricevuta 205b).
  `reCodiceLotto` della 198 corretto nella 200.
- Un `scripts/check` uscito 1 senza test nominato: fermarsi e mandare al coordinatore ultime righe e `uptime`.
- Scenari HTTP nuovi: dopo `POST /login` passare da una `GET` prima di un POST con `{csrf}` (s183a); dopo il login le
  due app rimandano alla pagina chiesta prima, non a `/` (s185a); `atteso_dati` non toglie una chiave di `atteso`, e un
  campo che contiene l'ora del giro non si confronta intero (s186a).

## Da ricordare
- **Ultima D usata: D-227** (D-227 slice console, supera la D-220 F per il backup a mano, coordinatore 21/12; D-226 perimetro della 216 divisa in 216a e 216b con le aggiunte, coordinatore 21/12; D-225 perimetro della 214b con le aggiunte, coordinatore 21/12; D-224 perimetro della 214 con le aggiunte, coordinatore 20/12; D-223 perimetro della 213 con le aggiunte, coordinatore 20/12; D-222 perimetro della 212 con le aggiunte, coordinatore 20/12; D-221 perimetro della 201e-2 con le aggiunte, coordinatore 20/12; D-220 perimetro della 211c con le aggiunte, coordinatore 20/12; D-219 disco in comune 222/222b, coordinatore 19/12; D-218 porte di serve 27101/27102, coordinatore 19/12; D-217 Assistente ↔ AI del negozio, 201e-1/201e-2, coordinatore 19/12, da far vedere a Stefano; D-215 orario della 211c, D-216 conferma di BERT, Stefano 18/12; D-214 divisione della 211 in 211a/b/c e risposte del coordinatore, 18/12; D-212 perimetro della 220, D-213 perimetro della 209, estensione della D-211 sul SIGTERM unico; coordinatore 18/12) (coordinatore: D-208 soglie del candidato, D-209 versione e firma, D-210 BERT nel Go con 219 e 220, D-211 uscita del candidato dalla wait) (D-189…D-196 del piano di sicurezza, D-205 per la 200, D-206 per la 203; numeri fra D-197 e D-204 usati dal coordinatore; D-168 riservata all'informativa). Le righe nell'inventario le scrive il coordinatore.
- Coordinatore: «GestRip GO - Coordinatore» **[39f962]** (cercalo sempre con ListAgents: il ref cambia). Il sì di Stefano per azioni fuori dal porting passa
  dall'Orchestratore (regola del 10/12 in `~/.claude/CLAUDE.md`). Container e istanze: i sottoagenti li chiedono al capo-slice, che li chiede al
  coordinatore; il capo-slice legge lo script prima di lanciarlo.
- Metodo provato: revisione in sola lettura **durante** il banco, mutazioni **dopo**; se la revisione chiede cambi
  dell'app, un giro in più; dopo il giro verde solo test e documenti (controllare con il diff salvato prima delle
  mutazioni).
- **Niente file `.go` in `to-be-deleted-after-use/`**: `go vet ./...` li legge e il check cade (195). Le copie si salvano come `.go.orig`.
- Banco: un confronto di testo in uno scenario va fatto senza maiuscole se il CSS usa text-transform (`innerText`
  le rende in maiuscolo), lezione della 198.
- Script con guardia (<10 GiB): `to-be-deleted-after-use/slice-205b/giro.sh` (banco; `slice-201d/giri-ridotti.sh` per giri con pochi scenari) e `slice-201a/manuale.sh`
  (schermate; passa `-schermate`, `-uscita` e `-script` temporanei: toglierli per le figure vere; dalla 201b lo script
  del repo funziona, quindi `-script` non serve più). Si
  lanciano con `sg docker -c "…/giro.sh <istanza>"`, da copiare cambiando il percorso. Schermate del manuale: sempre
  `-nome man`; dopo un `banco manuale` l'istanza va rifatta (`banco giu`, `banco su`).
- Go: `$HOME/sdk/go1.27.3/bin/go`, che passa da solo alla **go1.27.5** di `go.mod` (`GOTOOLCHAIN=auto`); test con `CGO_ENABLED=0 -tags nodynamic`; `PATH=$HOME/sdk/go1.27.3/bin:$PATH
  scripts/check` (in background). Binari del banco: `CGO_ENABLED=0 go build -tags nodynamic -o <dir>/gestrip
  ./cmd/gestrip` e `… -o <dir>/banco ./tools/banco`; `sg docker -c "<dir>/banco su -nome <n> -immagine
  gestrip-standalone:fab-225 -gestrip <dir>/gestrip -dati sintetici-import"`; esito copiato fuori dall'istanza e passato
  a `scripts/check` (`GESTRIP_BANCO_ESITO`) prima di `banco giu`.
- Copertura: voci fatte in parte in `vociDivise` (`tools/copertura/copertura.go`); oggi OPS-27, ADM-07, ADM-23, CLI-54,
  EME-10 (più quelle della T4.14 ancora aperte).
- Nota di fine slice su Jarvis: `ssh otto-vps 'BRAIN_WHO=pc-fisso/claude-code brain addnote gestrip "…"'`.
- CI: `gh run list -R L0cutus/GestRip` e `gh run watch <id> --exit-status`.
- **Mai** un ciclo d'attesa `until ! pgrep -f "..."`.
