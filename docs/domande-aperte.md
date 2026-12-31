# Domande aperte per Stefano

Raccolte durante il lavoro per tappa (`docs/SVILUPPO.md`, «Modo di lavorare: via per tappa»). Ogni domanda ha la raccomandazione
della sessione; il lavoro che non ne dipende va avanti. Quando Stefano risponde, la domanda passa
nell'inventario o nel piano e qui si toglie.

## Aperte

Slice 037c (CI instabile, errori di risorse del processo delle immagini). Nessuna blocca il lavoro.

6. **Memoria e CPU danno anch'esse «riprova»,** anche se per la stessa foto si ripeterebbero.
   Misurato: con le foto che si accettano il tetto ha almeno 125 MiB di margine e la CPU usata è
   circa 2,5 s su 8. **Raccomandazione:** tenerlo così.
   Va rivista alla T5 con la misura della CPU sull'apparecchio (Stefano, 01/11/2026).

Slice 108 (revisione della nuova busta con il dettato). Nessuna blocca il lavoro (coordinatore, 20/11/2026).

9. **Test instabili sotto carico: `TestPaginaClienteMostra` e `TestStimaNegozioGuasto` (`internal/web`).** Visti cadere dal
   revisore della 108 con la macchina carica (mutazioni in parallelo), verdi da soli e in `scripts/check`. Non toccati dalla
   108. **Raccomandazione:** guardare dove aspettano tempi fissi o l'orologio vero; in lista, non corretti.
   - `TestStimaNegozioGuasto` chiuso il 24/12/2026 (voce 23, sotto).
   - **`TestPaginaClienteMostra`: Fatto nella slice 246 (27/12/2026, solo test).** Non era il carico: il test cercava il
     telefono «333» in tutta la pagina, che contiene valori a caso in base64url, il token CSRF (86 caratteri) e quello della
     busta negli indirizzi (43). Misura su 538.282 pagine: «333» nel token CSRF 176 volte (attese 170), in quello della busta
     88 (attese 82), cioè una caduta ogni 2.100 giri circa. Il test vecchio, ripetuto 7.200 volte con la macchina carica, è
     caduto una volta, proprio su «333»; nessuna caduta per tempi o orologio. Ora i valori si cercano nella pagina senza quei
     due token (`senzaCSRFDellaPagina`); se «333» compare altrove il test cade.
   - **Stesso schema in altri otto test: Fatto nella slice 247 (27/12/2026, solo test).** `TestPaginaStoricaHTTP` («333», una caduta
     ogni 3.200 giri circa, calcolata), `TestPaginaGaranziaNomeAbbreviato` («De», una ogni 6.000 circa) e sei con valori di 4
     caratteri, molto più rari. Con il valore forzato nel token i test di prima cadono tutti, quelli nuovi no.
     **Voce chiusa**, salvo casi scritti in un modo che la ricerca non vede.
   - **`TestCandidatoPromuovibile` (`cmd/gestrip`): corretto il 28/12/2026 (solo test).** Caduto una volta nella CI della 253: cerca un pezzo del
     telefono di prova («987») in tutta l'uscita, che contiene la porta a caso del candidato e la memoria misurata. Con la porta 39871 il test
     di prima cade sempre, quello nuovo no; un «987» scritto davvero nell'uscita lo fa cadere ancora. Quale dei due numeri fosse nella CI non
     si vede. Le altre due prove con la stessa lista non stampano porte; una stampa i tempi in ms, dove un 987 vuole quasi un secondo.

Slice 115 (raccolta dei dettati: scheda e durata). Nessuna blocca il lavoro (coordinatore, 24/11/2026).

12. **La busta «N. 45/26» senza etichetta non si esclude dalla pagina se esiste l'etichetta «0045/26».** Misurato con un
   test (`TestRaccoltaEscludiClienteDallaSchedaSenzaEtichetta`): nella pagina «Assistente e dettatura» «45/26», «0045/26» e
   «45» trovano tutte e due le buste, quindi la D-109 rifiuta con «Più buste corrispondono a…» e non cancella niente;
   «N. 45/26» non è un numero che la pagina legge («Nessuna busta con questo numero.»). Il blocco vale per tutte e due le
   buste, anche per quella con l'etichetta. Dalla scheda (115) il cliente di ognuna si esclude, ma l'esclusione di una sola
   busta (senza il cliente) resta impossibile. **Raccomandazione:** se serve escludere una busta sola, aggiungere alla
   pagina il numero interno scritto come lo mostra la scheda («N. 45/26»), che indica una sola busta; altrimenti basta la
   scheda.

Slice 116 (pseudonimi dell'esportazione dei dettati). Nessuna blocca il lavoro (coordinatore, 24/11/2026).

13. **Prezzi in fila riscritti come un telefono quando il telefono del cliente è nel testo.** Misurato (implementatore
   della 116): «prezzi 350 400 450 euro» e «preventivo 340 350 400» hanno la forma di un telefono anche per lo
   standalone (cifre unite da un solo spazio, prima cifra 3). Senza il telefono del cliente la riga si scarta
   (`telefono_dubbio`); con il telefono del cliente nel testo lo standalone, e il Go come lui, riscrivono quei numeri con
   un telefono inventato: nessun dato vero esce, ma i prezzi del file di addestramento si rovinano senza scarto.
   **Raccomandazione:** lasciare così (i prezzi in fila sono rari nei dettati); in alternativa, con il telefono del
   cliente nel testo, scartare invece di riscrivere un secondo numero fatto di gruppi di 3 cifre separati da spazi.
14. **La 117 deve leggere il JSON dei dettati con `UseNumber`.** I pseudonimi (116) leggono come testo stringhe,
   `json.Number`, interi e `float64` interi esatti; un decimale dà `valore_illeggibile`. Con `UseNumber` nessun numero
   passa da `float64`. Da applicare nella 117 (ok del coordinatore, 24/11/2026).
15. **Pseudonimi: due casi lasciati come lo standalone (116).** (a) Un segno ASCII dentro un nome («Ros-si», «Ros.si») lo
   spezza e il nome passa, come nello standalone: la pulizia della D-111 tocca solo i segni non ASCII, perché il
   trattino serve («porta-anelli») e una trascrizione così è poco realistica. (b) Nei campi, un telefono che le forme
   dello standalone riconoscono («0423 52.12.34») si sostituisce invece di scartare la riga; non esce in chiaro.
   **Raccomandazione:** lasciare così.

Slice 157 (documento di cortesia dalla scheda). Nessuna blocca il lavoro (coordinatore, 04/12/2026).

16. **Q4 157: Chrome propone di salvare il token?** Il campo «Token originale della revisione» resta `type="password"` come
   nello standalone (decisione del 04/12/2026): un browser può proporre di salvarlo come password del negozio, e allora il
   token di una garanzia finirebbe nel gestore delle password. **Prova di Stefano al negozio:** stampare un documento dalla
   scheda con il Chrome del negozio e guardare se compare la proposta di salvataggio. **Raccomandazione:** se compare,
   decidere allora (per esempio `autocomplete="new-password"` o un campo di testo nascosto a vista); finché non compare,
   lasciare così.

Slice 198 (link pubblici spegnibili, D-189). Nessuna blocca il lavoro (coordinatore, 14/12/2026).

43. **«Spegni il link» del lotto toccato per errore: serve «Riaccendi con codice nuovo»?** Oggi un lotto spento dal
   titolare non si riaccende e non si reinvia: l'oreficeria non apre più la pagina del lotto e il negozio non ha modo di
   mandarle un link nuovo per quel lotto; le sue buste non entrano in un lotto nuovo (sono già in un lotto inviato). Il
   pulsante chiede conferma prima di spegnere. **Raccomandazione:** no per ora; se succede, all'oreficeria si manda
   l'avviso delle singole buste dalla scheda (ognuna con il suo link). Se capita spesso, un «Riaccendi» del solo
   titolare che genera un codice nuovo (mai il vecchio) e va a WhatsApp come il reinvio.

## Difetti in lista

Difetti vecchi trovati nelle review, rari e senza danno oggi: da correggere più avanti, nella slice
dove cadono meglio (coordinatore, 07/11/2026).

1. **Numero con zeri e numero del contatore insieme (review 055a).** Un «0046/26» importato non
   blocca il «46/26» dato dal contatore, perché l'indice unico di `buste.numero` confronta il testo
   esatto: nascono due buste che per il negozio hanno lo stesso numero. **Deciso da Stefano il
   07/11/2026 (D-77, `docs/SVILUPPO.md`):** all'import i numeri con zeri davanti si riscrivono senza
   zeri, con un avviso nel report. **Fatto nella slice 057** (`internal/importer/riscritture.go`):
   dopo l'import «0046/26» è «46/26» e il contatore che dà «46/26» trova il numero occupato e si
   riallinea (055a). Resta aperto, come domanda per Stefano, il caso del numero senza zeri già di
   un'altra busta: per ora non si riscrive e il report lo dice in un avviso a parte
   (`buste/numero_senza_zeri_occupato`), quindi lì il difetto resta finché non si decide.
2. **Esiti quando l'audit di una lettura fallisce (review 055b).** Lo standalone risponde 404 per una
   riga rifiutata e 500 per un errore SQL; il Go risponde 500 per la foto e 404 per la firma con
   qualunque errore. Non escono mai byte; ci si arriva solo con un guasto del database. Il commento
   di `internal/web/firma.go` («lo standalone risponde lo stesso 404») vale solo per la riga
   rifiutata. Lo stesso vale per le foto storiche `/foto` e `/thumb` della slice 064 (500 dove lo
   standalone risponde 404).
3. **Copertura che chiude voci ancora parziali (review 063).** Lo strumento di copertura
   (`tools/copertura`, lanciato da `scripts/check`) chiude una voce quando tutti i suoi test sono
   verdi. Per questo CLI-14 e RIP-S-20 risultano chiuse, anche se mancano gli avvisi
   WhatsApp/Telegram dopo la risposta del negozio (T4.6/T4.7), e lo stesso vale per CLI-15, a cui
   manca l'aggiornamento in tempo reale della campanella. Serve un modo per tenere una voce
   «parziale» finché manca un pezzo. Nell'inventario privato queste voci sono segnate «Parziale».
   **Chiusa nella 174** (`1210176`) per ACC-13 e ACC-14, lo stesso caso (incongruenza 3 del piano T4.15): la
   password dimenticata ora manda il link su Telegram o per email e l'avviso «password cambiata».
   Per CLI-14, RIP-S-20 e CLI-15 la voce resta aperta come scritto sopra.

4. **Comando `esporta-dettati`: quattro difetti BASSI della 117 (revisione Opus indipendente, 24/11/2026).** Solo in lista,
   niente correzioni senza un nuovo ok di Stefano (coordinatore, ok di Stefano del 24/11).
   - `cmd/gestrip/esporta_dettati.go:51-58`: `senzaPercorso` toglie il percorso solo da un `*fs.PathError`, ma `db.Apri`
     restituisce «apertura di %s: %w»: con un database rovinato il messaggio contiene il percorso del database (che può
     contenere un nome), contro il commento.
   - `cmd/gestrip/esporta_dettati.go:70-74`: se la stampa del resoconto su stdout fallisce dopo un'esportazione riuscita,
     il comando dice «Esportazione non riuscita» ed esce con 1, ma le righe sono già cancellate e il file c'è.
   - `internal/buste/esporta_dettati.go:127`: se `os.Remove` del file a metà fallisce, l'errore è ignorato in silenzio: il
     file resta e il giro dopo è rifiutato come «file esiste già».
   - Decimali con `UseNumber`: «35.50» resta «35.50», lo standalone scrive «35.5» («1e2» diventa «100.0»); in casi rari
     cambia `campi_corretti`. Differenza da annotare, non da correggere.

5. **Backup: tre difetti BASSI della 119 (revisione Opus, 25/11/2026).** (a) Il giro della pulizia aspetta
   `cancellazioni.Lock()` senza guardare il ctx: con il backup dentro serve, lo stop resta appeso finché il backup
   non finisce; il backup guarda il ctx solo fra un file e l'altro. **Chiuso nella 120:** attese interrompibili
   (`aspettaFinche`) e ogni scrittura del tar legata al ctx. (b) Il lucchetto in `CancellaInCodaConLucchetto` non ha
   un test (oggi nessun chiamante fuori dal pacchetto). **Chiuso nella 120:** `TestAttesaDellaPuliziaSiInterrompe`
   lo prova (senza lucchetto la funzione non aspetterebbe). (c) La guardia `AGE-SECRET-KEY-` non ha un test con la chiave in minuscolo.
   Dettagli in `docs/slices/119-contenuto-archivio.md`, «Revisione».
6. **Backup: difetti BASSI latenti della 120 (revisione Opus, 25/11/2026).** (a) Ordine dei lucchetti invertito:
   `cancellaInCoda` prende RWMutex+flock e poi `mu` (senza ctx), `CancellaInCodaConLucchetto` prende `mu` e poi
   RWMutex+flock. Oggi nessun chiamante in produzione della seconda: da sistemare quando arriva il primo
   (probabilmente T4.11, cestino). (b) Due backup insieme passano tutti e due (flock condiviso, controlli dello
   spazio non sommati): **124**, escludere anche il processo da console. **Chiuso nella 124:** il lucchetto dei
   backup (`backup.PrendiLucchetto`, flock esclusivo su `<dati>/.lucchetto-backup`, senza aspettare) lo prendono il
   backup notturno, «Esegui adesso», `gestrip backup` e `gestrip verifica-backup`; il secondo rifiuta con
   `ErrBackupInCorso`, anche fra processi (`TestLucchettoFraProcessi`), quindi anche i controlli dello spazio non si
   sovrappongono. (c) `renameat2(RENAME_NOREPLACE)` dà EINVAL
   su CIFS, 9p e FUSE senza rename2 (per esempio una chiavetta con ntfs-3g): il backup fallisce sempre, chiuso ma
   senza un messaggio chiaro. **123:** prova sul file system vero della chiavetta e messaggio chiaro. **In parte
   chiuso nella 123:** con EINVAL/ENOSYS ripiego su `link` + `unlink` (non sovrascrive mai) e, se nemmeno link va, un
   messaggio chiaro (`ErrRinominaNonSupportata`: formattare in exFAT o ext4). Provato solo con errori simulati: la
   prova sulla chiavetta vera (exFAT, e NTFS con ntfs-3g) resta a Stefano (T5.4, vedi la ricevuta della 123). **230:** in CI, su un
   disco finto, il backup passa su exFAT ed ext4. NTFS con il driver del kernel (`ntfs3`) perde un archivio già confermato se la chiavetta è sfilata: `chiavetta.sh` lo rifiuta. **230b:** già inserita all'accensione con il disco cifrato ora si monta. Una chiavetta vera non è ancora provata. (d) Un
   temporaneo `.chiave_backup-*` rimasto da un'interruzione bloccava i backup con un messaggio muto: **corretto
   nella 120** (il messaggio dice di toglierlo a mano; `TestTemporaneoDellaChiaveRimasto`). (e) La chiave non
   mostrata si toglieva senza fsync della cartella: **corretto nella 120** (fsync dopo la rimozione; il test vede la
   rimozione, non l'fsync). Dettagli in `docs/slices/120-chiave-cifratura-backup.md`, «Revisione».
7. **Backup: difetti BASSI e domande della 121 (revisione Opus e implementatore, 25/11/2026).** (a) Lo **schema** del
   database estratto non si confronta: un database con le stesse migrazioni e gli stessi conteggi ma uno schema
   diverso passa, e age non autentica chi ha scritto l'archivio (chiunque abbia la chiave pubblica può cifrarne
   uno). **130:** il ripristino confronti lo schema con quello delle migrazioni. (b) `gestrip backup` rilegge
   l'archivio subito dopo l'fsync, dalla cache delle pagine: non prova che i byte siano sul supporto. **123:**
   `posix_fadvise(DONTNEED)` dopo l'fsync, prima di rileggere. **Chiuso nella 123** (solo un aiuto: il kernel può
   ignorarlo e la cache del dispositivo resta; un errore non ferma il backup). (c) `mode=ro` su un database con l'intestazione WAL
   crea `-wal`/`-shm` accanto alla copia temporanea: innocuo, si tolgono con la cartella. (d) **Domanda per
   Stefano:** la verifica non controlla che l'impronta di un media sia uguale al suo nome (le chiavi dei media sono
   lo SHA-256 del contenuto). Controllarlo troverebbe un media già rovinato nei dati, ma da quel giorno ogni backup
   fallirebbe finché qualcuno non lo toglie. Raccomandazione: sì, insieme all'allarme della 126, con un messaggio
   che dice quale foto. (e) **Domanda per Stefano:** cartelle temporanee rimaste dopo un blackout
   (`<dati>/.backup-*`, `<dati>/.verifica-backup-*`, con il database in chiaro dentro il volume cifrato): nessuno le
   toglie. Raccomandazione: le toglie il lavoro notturno (124) prima di partire, solo se nessun backup è in corso.
   **Deciso dal coordinatore, 124** (25/11/2026, con la 122): la pulizia di queste cartelle va nella 124, all'avvio di
   `serve` e prima di ogni backup, solo con il lucchetto preso e solo per le cartelle che hanno il nostro schema di
   nome (`.backup-*`, `.verifica-backup-*` nella cartella dei dati). **Chiuso nella 124:** `Lucchetto.PulisciResti`
   all'avvio di `serve` (`backup.PulisciAllAvvio`: con un backup in corso in un altro processo non tocca niente) e
   all'inizio di ogni giro (`backup.Giro`, anche del comando); solo i nomi esatti `.backup-<cifre>` e
   `.verifica-backup-<cifre>` (il suffisso di `os.MkdirTemp`), solo cartelle vere (un collegamento con quel nome
   resta), tolte con `os.Root.RemoveAll` senza seguire i collegamenti dentro (`TestPulisciResti`).
   (f) `fotografa` esclude le tabelle con `NOT LIKE 'sqlite_%'`, dove `_` è un jolly e il confronto ignora le
   maiuscole: esclude anche una tabella `sqliteX…`. Oggi nessuna; innocuo, meglio `substr(name, 1, 7) <> 'sqlite_'`.
   Dettagli in `docs/slices/121-verifica-backup.md`, «Revisione» e «Dubbi».
8. **Backup: difetti BASSI della 122 (revisione Opus e implementatore, 25/11/2026).** (a) Una riga di
   `verifiche_backup` con un istante nel futuro (orologio andato avanti e poi corretto) blocca per sempre lo sblocco
   dopo l'import (`ErrOrologioBackup`) finché l'ora vera non la raggiunge; oggi l'unica uscita è correggere il
   database a mano. **126:** la pagina e l'allarme devono dirlo e offrire una via d'uscita (per esempio segnare la
   riga come non valida, solo titolare). **In parte nella 126:** banner e pagina lo dicono (problema `orologio`:
   «controlla data e ora; finché l'orologio non arriva a quell'ora le cancellazioni restano ferme; se manca molto,
   chiedi assistenza»). **Resta aperta la via d'uscita:** segnare la riga come non valida è una scrittura sul registro
   che sblocca D-11, fuori dalla pagina in sola lettura della 126; va in una slice sua (Opus, con revisione). (b) Con un errore del controllo la pulizia dei media scrive due righe nel
   registro: l'avviso «manca un backup verificato» (una volta per avvio) e la riga d'errore con causa
   `registro_backup`. Corretto ma ridondante: **126**, insieme all'allarme. **Non fatta nella 126** (non chiesta nel suo
   brief): resta aperta, innocua. (c) **Seconda revisione:** un archivio
   che non passa il ricalcolo (bit rot, errori di I/O) si rilegge per intero a ogni giro della pulizia (ogni 60 s, e
   due volte per giro) e a ogni controllo della conservazione: resta chiuso, ma consuma la chiavetta e rallenta il
   backup della 123. Correzione: ricordare il fallimento per riga e file, con un'attesa che cresce, nella **123 o
   124**. **Chiuso nella 123:** `PreparaBloccoImport` ricorda il fallimento per riga e file e non rilegge per 10
   minuti, poi 20, 40… fino a 6 ore; intanto dà lo stesso errore e il blocco resta. `BackupVerificatoDopo` (cestino)
   ricalcola sempre. (d) Facoltativo: confrontare anche il ctime nella memoria, che chiuderebbe la riscrittura sul posto con
   `touch -r` prima del ricalcolo delle 23-24 h. Dettagli in `docs/slices/122-registro-backup.md`, «Revisione» e
   «Seconda revisione».
9. **Backup: difetti BASSI della 123 (revisione Opus, 25/11/2026).** (a) Una seconda partizione o un LV dello stesso
   disco dei dati, `/dev/loop*` e `/dev/zram*` passano i controlli della chiavetta (sorgenti `/dev/…` diverse):
   correzione leggendo `/sys/dev/block/M:m` (disco padre, `removable`). (b) `-cartella` ora vuole il flock sulla
   cartella: su NFS senza lockd fallirebbe sempre (oggi nessuno lo usa così). (c) Proposta del revisore per la **130**:
   invece di svuotare il registro, declassare le righe a una destinazione che non sblocca, così la rotazione le
   conosce ancora (è il Dubbio 1 della 123; resta la regola «solo archivi con una riga del registro»). Dettagli in
   `docs/slices/123-chiavetta-rotazione.md`, «Revisione».
   **Chiuso il punto (a)** (D-252, slice 256, 28/12/2026). **Restano in lista:** due namespace dello stesso NVMe passano come dischi diversi;
   bcache, md con nome e btrfs con sorgente `/dev/root` sono rifiutati; i backup «ok» già registrati da una partizione dello stesso disco
   restano validi; il manuale deve dire che un secondo disco interno protegge dal guasto ma non dal furto.
10. **Backup: difetti BASSI della 124 (revisione Opus, 25/11/2026), per la 126.** (a) Spostare `backup.ora` a
   un'ora più presto durante il giorno (per esempio alle 15:00 da 02:30 a 11:00) fa partire subito il backup del
   turno di oggi, in orario di negozio: il turno nuovo risulta da fare. La pagina che scrive l'ora dovrà dirlo o
   valere dal giorno dopo. **Resta aperta:** la pagina Backup della 126 mostra l'ora ma non la scrive (nessuna
   pagina scrive `backup.ora`); vale per chi farà quella modifica. (b) «Esegui adesso» (`POST /settings/backup/esegui`) torna con un 302 a `/settings/backup`,
   che è un 404 finché la 126 non porta la pagina, e il messaggio resta nella sessione fino alla pagina dopo.
   **Chiusa nella 126:** la pagina c'è e il messaggio si vede lì.
   Dettagli in `docs/slices/124-backup-notturno.md`, «Revisione».
   (c) **Dalla 125, per la 126:** lo stato «prova settimanale fallita» è `db.ProvaSettimanaleFallita` (l'ultima
   prova, automatica o a mano, non riuscita); i media rovinati (D-116) sono `db.MediaRovinati` (ultimo backup
   verificato sulla chiavetta). Una prova **mai fatta** (apparecchio nuovo, o lavoro notturno mai partito) oggi non
   accende niente: la 126 decida se dirlo con `db.UltimaProvaRipristino` (per esempio nessuna prova da più di 8
   giorni). Dettagli in `docs/slices/125-prova-settimanale.md`. **Chiusa nella 126:** prova settimanale fallita e
   media rovinati nel banner; «prova mancante» se l'ultima prova riuscita ha più di 8 giorni o se non c'è nessuna
   prova e il primo backup sulla chiavetta ha più di 8 giorni (un apparecchio nuovo non suona subito).
11. **Backup: da ricordare dopo la 126 (revisione Opus, 25/11/2026).** (a) **Guida della T5.4:** l'apparecchio non
   usa mai `-senza-lavori-automatici` (con l'opzione il banner non segnala backup mancanti o vecchi né la
   configurazione); dalla 127 con l'opzione non partono nemmeno gli avvisi dei backup al negozio. (b) **127:** il
   «Motivo» della pagina Backup è il testo grezzo dell'errore (può avere percorsi): gli avvisi Telegram/email non lo
   riusano, usano `Problema.Testo`. **Chiusa nella 127** (`backup.Avvisi`: solo `Problema.Testo` e titoli fissi per
   codice; `TestAvvisiTestiSenzaPercorsi` con il punto di montaggio nell'errore e nel motivo). (c) `promemoria.html` non chiude la
   `<section id="settings-panel">` aperta da `schede` (le altre pagine delle impostazioni sì): innocuo per il
   browser, trovato contando le section della pagina Backup.

12. **Foto interna con 500 nel banco (s126a e s126b, 25/11/2026, trovata nella 126).** In tutti e due i giri, anche in
   quello verde, il registro del Go ha una riga `level=ERROR msg="foto non letta" faccia=interna` con 500 su
   `GET /repairs/{id}/photos/{foto}` (`internal/web/foto.go:57`), subito dopo una pagina di firma e una scheda. Non è
   la D-100: quella riguarda solo le foto delle facce pubbliche (`/r/`, `/artigiano/`, `/lotto/`). Il banco non la
   conta come differenza, quindi la pagina confrontata non dipende da quella foto. Il registro non dice il motivo
   (file mancante nei dati sintetici? variante non generata?). Da capire: scenario che la chiede, e se il registro
   deve dire la causa. Non toccata dalla 126. **Fatto nella slice 245 (D-245)**, insieme alla voce 25. La causa è
   **dedotta**, non vista: il registro originale della 126 non c'è più, ma la sequenza di richieste è la stessa della voce 25
   (una foto chiesta e subito dopo un'altra pagina), e nel giro s213b le righe erano 9, tutte accanto a un cambio di pagina.
   Ora una riga `foto non letta` è un guasto vero e dice il tipo dell'errore (`tipo=…`), mai il suo testo.

13. **Backup: dalla 128 (copia remota SFTP, 26/11/2026), per le slice dopo.** (a) **130 (ripristino):** la
   configurazione `backup.remoto` e la chiave `secrets/chiave_sftp` viaggiano con il backup: il ripristino deve
   spegnere la copia remota (togliere o mettere da parte `backup.remoto`, risposta I) e svuotare `copie_remote` con
   il registro, altrimenti la copia di prova caricherebbe sulla Storage Box vera e ne ruoterebbe gli archivi
   (le righe `sftp` svuotate fanno lasciare gli archivi remoti, ma le copie nuove li affiancherebbero). La 131 la
   riaccende. **Chiusa nella 130:** `gestrip restore` toglie `backup.remoto` mettendolo da parte nello stato isolato
   (`ripristino.isolato`, per la 131), svuota `copie_remote` e gli altri registri dei backup, e `serve` sulla copia
   isolata non ha la sezione della copia remota né una chiavetta. `secrets/chiave_sftp` resta nella copia (serve alla
   131 per riaccendere la copia remota): senza `backup.remoto` non si usa. (b) **129b (prova vera, con Stefano):** misurare la durata del caricamento (il tetto è 6 ore,
   `TempoMassimoCopiaRemota`), controllare che la Storage Box dia `statvfs@openssh.com` e che il `RealPath` della
   cartella del sottoaccount sia assoluto; la porta predefinita di comando e pagina è 22 (la Storage Box risponde
   anche sulla 23): si sceglie dopo la prova. Passi ed esito atteso nella ricevuta 129. La 129 ha dato il tempo
   massimo a `ChiaveDelServer` e `Prova` (`TempoMassimoProvaRemota`, 60 s), che prima ne erano senza. (c) **Risposta
   E, download mensile:** «una volta al mese un download completo di notte con la verifica intera»: assegnato alla
   **129c**. **Chiusa nella 129c:** la prima domenica del mese, dopo la prova settimanale, il lavoro notturno scarica
   l'ultima copia remota e la verifica per intera (un mese non riuscito si riprova ogni notte) (registro `prove_remote`, problemi `prova_remota_fallita` e
   `prova_remota_mancante`, comando `gestrip prova-backup -remota`). Per la **130**: il ripristino svuoti anche
   `prove_remote` (insieme a `copie_remote` e al registro, punto (a)). **Fatto nella 130.** (d) Un nome finale caricato e rinominato la cui riga `sftp` non si scrive (codice `registro`)
   resta sul server per sempre (la rotazione remota tocca solo archivi registrati), come il caso della chiavetta
   nella nota 6c: va tolto a mano. (e) Il rischio «chiavetta appesa» del lavoro notturno (124) resta: la copia remota
   legge la chiavetta in una goroutine a parte e non lo peggiora (vedi la ricevuta 128).

14. **Ripristino isolato: da decidere per la 131 (slice 130, 26/11/2026).** **Tutto deciso il 26/11 (D-118):** (a), (b), (d) approvate da Stefano come raccomandato, (c), (e), (f) dal coordinatore. **Fatto nella 131 (27/11/2026):** (a)–(f) come deciso (vedi `docs/SVILUPPO.md`, «Backup: conferma del ripristino»); la chiave del backup resta dopo la conferma (serve ai link già mandati).
   (a) **Chiave del server vecchia e link già mandati.** Il ripristino rinnova `chiave_server` (piano, riga 130), ma da
   lei vengono anche le firme dei link email di conferma e disiscrizione (sottochiave «email») e dei link artigiano
   `g1.` (sottochiave «artigiano»): sulla copia i link mandati dalla macchina vecchia non valgono più (le garanzie
   `/g/` sì: segreto Flask, identico). La vecchia è tenuta in `segreti` come `chiave_server_del_backup`, mai usata.
   **Raccomandazione:** alla conferma separare le sottochiavi: sessione, CSRF e galleria dalla chiave nuova, email e
   artigiano dalla vecchia; se Stefano accetta la rottura, la 131 cancella la vecchia.
   (b) **Righe in coda e «Esegui adesso» durante l'isolamento.** La coda in uscita non gira, ma le righe accodate
   (già nel backup, o fatte dalla faccia interna: «Esegui adesso» dei promemoria, avvisi a mano, email ai clienti)
   restano `queued` e partirebbero tutte alla conferma: avvisi doppi o vecchi ai clienti. **Raccomandazione:** la 131
   prima di riaccendere mostra le righe in coda e chiede «manda» o «scarta» (scarta come proposta); in più, durante
   l'isolamento, «Esegui adesso» dei promemoria rifiuta.
   (c) **IA e sidecar non spenti.** Partono solo da azioni del personale, ma con un fornitore remoto la copia
   userebbe la chiave del negozio (lo standalone isolato non aveva rete, quindi nemmeno l'IA). **Raccomandazione:**
   nella copia isolata spegnere il client del modello remoto (i sidecar locali possono restare).
   **Deciso (coordinatore, 26/11/2026):** nella copia isolata si spegne il client del modello remoto; i sidecar locali possono restare. Da fare nella 131.
   (d) **Nessun banner «copia isolata» nella faccia interna:** solo l'avviso sullo stderr di `serve`.
   **Raccomandazione:** la 131 aggiunge il banner per tutti (non solo il titolare) con il link alla pagina di
   conferma.
   (e) **Nessuna riga di audit del ripristino** (lo standalone non ne scriveva; la verifica aggiungeva righe
   escluse dai conteggi). **Raccomandazione:** alla conferma una riga `backup.restore_confirmed` con archivio e ora del
   ripristino (dallo stato isolato); al ripristino niente, il database è appena verificato.
   **Deciso (coordinatore, 26/11/2026):** alla conferma una riga `backup.restore_confirmed` con l'archivio e l'ora del ripristino; al ripristino niente.
   (f) **Nome del comando:** `restore` come nel piano, mentre gli altri comandi del backup sono in italiano
   (`verifica-backup`, `prova-backup`). **Raccomandazione:** tenere `restore` e aggiungere l'alias `ripristina` (costo
   minimo), da decidere con il capitolo 11 del manuale (132).
   **Deciso (coordinatore, 26/11/2026):** resta `restore`, si aggiunge l'alias `ripristina` (nella 131).
   **Note della 131 (scelte prudenti dell'implementatore, da confermare):** la parola è `CONFERMO`, maiuscole o
   minuscole; alla conferma un interruttore che manca torna com'era nel backup, ma uno toccato a mano durante
   l'isolamento (per esempio Telegram spento, «0») resta com'è; dopo la conferma va riavviato GestRip, e le righe
   accodate fra conferma e riavvio (fatte dopo la conferma) partono al riavvio senza chiedere: da dire nel manuale
   (132) e nella guida della T5.4; nella copia isolata estrazione e trascrizione verso un indirizzo non locale
   valgono come «non configurate» (il dettato dice «Nessun modello è configurato»): un messaggio apposta per la
   copia isolata si può aggiungere se Stefano lo vuole.

15. **Lavori del giorno rifatti dopo la conferma (slice 131, 27/11/2026).** Dopo la conferma e il riavvio il
   pianificatore legge `esecuzioni_lavori` dal backup: i lavori del giorno che la macchina vecchia ha fatto **dopo**
   il backup (ritardi, solleciti, briefing) risultano non fatti e il primo giro li rifà. Vanno solo al negozio
   (`Destinatario: "shop"`), non ai clienti, quindi il danno è un avviso doppio al negozio. **Raccomandazione:** alla
   conferma segnare come già fatti oggi i lavori già dovuti a quell'ora, così il primo giro non li rifà; da decidere
   con Stefano (oggi la 131 non lo fa).
   **Deciso da Stefano il 27/11/2026 («15 ok», D-119).** **Fatto nella slice 133:** `backup.ConfermaRipristino`, nella
   stessa transazione, chiama `jobs.SegnaDovutiComeFatti`: per ogni lavoro già dovuto a quell'ora (giorno d'apertura,
   lavoro attivo, ora del negozio raggiunta con l'ora legale, nessuna esecuzione automatica riuscita oggi e meno di tre
   tentativi; i canali non contano, nella copia isolata sono spenti) una riga automatica «ok» con 0 avvisi e la frase
   «Segnato come già fatto alla conferma del ripristino…»; il conteggio va in `backup.restore_confirmed`
   (`jobs_marked_done`). Un lavoro non ancora dovuto parte alla sua ora dopo il riavvio.

16. **Ora del backup notturno non modificabile dalla pagina (slice 132, 27/11/2026).** Il piano (risposta C) la
   voleva «modificabile dal titolare nella pagina», ma la pagina Backup la mostra soltanto (02:30); il manuale dice
   «non si cambia dalla pagina». Raccomandazione: chiederlo a Stefano; se la vuole, slice corta dopo la T5.2,
   altrimenti si aggiorna il piano.
   **Deciso da Stefano il 27/11/2026 («16 a», D-115: «alle 02:30 di default, con l'ora modificabile dal titolare»).**
   **Fatto nella slice 133b:** campo «Ora del backup notturno» con «Salva» nella pagina Backup (solo titolare, «HH:MM»,
   audit `backup.schedule_updated`); il calendario passa all'ora nuova senza un backup subito se l'ultimo è recente e
   senza saltare la notte (`backup.ora_cambiata`, regola in `docs/SVILUPPO.md`, «Backup: ora del backup dalla pagina»);
   manuale cap. 11 aggiornato («alle 02:30 se non la cambi»).

17. **Busta senza foto e lavori dopo il ripristino: tre dubbi della revisione della 133 (27/11/2026).** (a) **Lavori
   mai fatti dalla macchina vecchia.** La conferma segna come già fatti tutti i lavori già dovuti a quell'ora (D-119),
   anche quelli che la macchina vecchia non aveva fatto (per esempio si è rotta alle 8, prima del briefing): il Go non
   può saperlo. Console e pagina della conferma li nominano e dicono di usare «Esegui adesso» dopo il riavvio.
   **Raccomandazione:** tenere così (un avviso doppio al negozio è il danno che la D-119 evita; uno mancato si recupera
   con un tocco). (b) **Lavori senza destinatari.** Si segnano anche i lavori che dopo il riavvio non avrebbero nessun
   canale acceso (nella copia isolata i canali sono spenti e la conferma non guarda come torneranno): la pagina
   «Promemoria e job» mostra allora un «Eseguito» con la frase della conferma per un lavoro che non sarebbe partito
   comunque. **Raccomandazione:** tenere così (nessun messaggio perso; la frase spiega la riga); se disturba, segnare
   solo i lavori con un canale fra quelli che la conferma riaccende. (c) **«Aggiungi foto» senza JavaScript.** Senza
   JavaScript le foto prima del salvataggio non si scelgono (dalla 040b): «Aggiungi foto» ridisegna la scheda, che al
   prossimo «Genera busta» richiede la domanda, e così in tondo finché non si sceglie «Salva senza foto».
   **Raccomandazione:** senza JavaScript mostrare solo «Salva senza foto» con una riga «Le foto si aggiungono dalla
   scheda dopo il salvataggio», oppure lasciare così (l'apparecchio del negozio ha sempre JavaScript); da decidere con
   Stefano.
   **Deciso da Stefano il 27/11/2026:** (a) e (b) tenere così; (c) corretta. **Fatto nella slice 133b:** senza
   JavaScript la domanda ha solo «Salva senza foto» e la riga «Le foto si aggiungono dalla scheda dopo il salvataggio»;
   con JavaScript resta «Aggiungi foto» (vedi «Risposte già registrate»).

18. **Test instabile sul runner della CI: `TestNienteOrfani` (`internal/sidecar`, CI della 138, 28/11/2026).** Caduto
   nel primo giro della CI di `3aa0da1` (run 46195423205) con «aspettavo il pid del nipote»
   (`sidecar_linux_test.go:594`, 20,27 s); il file non è toccato dalla 111. Verde in locale due volte con le condizioni
   della CI (senza CGO, 4 CPU) e verde al rilancio della CI il 01/12/2026. **Raccomandazione:** guardare l'attesa del pid
   del nipote (tempo fisso sotto carico); in lista, non corretto.
   **Fatto nella 203a (16/12/2026):** la causa era il test. Dopo il SIGKILL al figlio, il supervisore riavvia in 10 ms e il
   «nonno» nuovo scrive subito il pid del nipote. Se il test vedeva la morte del nipote più tardi, la `os.Remove` cancellava
   il file già nuovo e `leggiPid` aspettava fino ai 20 s (riprodotto sotto carico, 1 caduta in 1280 giri; con 100 ms
   forzati prima della `Remove`, 3 su 3 in 20,3 s come in CI). Ora il file non si cancella: si aspetta il figlio nuovo
   pronto e si controlla che il nipote sia nel **suo** gruppo. Nello stesso giro: `portaLiberaPerTest` prova la porta
   anche su tutte le interfacce (un programma in ascolto sulla stessa porta ma su un altro indirizzo la lasciava
   scegliere, e il supervisore rifiutava la salute: 2 cadute in circa 9000 giri sul PC di sviluppo).

19. **Orologio avanti di anni e la conservazione delle foto (revisione della 142, 02/12/2026).** Se l'orologio
   dell'apparecchio salta avanti di anni (per esempio senza batteria e senza rete all'avvio), la guardia della D-110
   (evento d'audit più recente più di 31 giorni prima di adesso → il giro salta) regge **solo il primo giorno**: appena
   il negozio lavora, gli eventi nuovi e il backup della notte vengono scritti con l'ora sbagliata e la superano, e il
   giro dopo vede «vecchie» foto che non lo sono. Lo standalone non ha nessuna guardia. Lo stesso limite vale per la
   scadenza dei dettati e la conservazione dell'audit. **Raccomandazione:** segnalato, non corretto nella 142; da
   guardare insieme all'orologio dell'apparecchio (NTP prima dei lavori, o un'ora minima salvata che non torna indietro).

20. **Test instabile sul runner della CI: `TestLavoroSiFerma` (`internal/jobs`, CI della 142, 02/12/2026).** Caduto
   nella prima CI di `44c94a3` (run 46864824776) con «3 attese, volute 4» (`jobs_test.go:914`); il pacchetto non è
   toccato dalla 142 (ultimo cambio: 133). Dopo `ferma()` la quarta chiamata all'attesa finta può arrivare o no, secondo
   quando il ciclo vede il contesto finito: il test conta un numero esatto. Verde al rilancio della CI lo stesso giorno.
   **Raccomandazione:** il test accetti 3 o 4 attese dopo `ferma()`, o aspetti la quarta prima di fermare; in lista,
   non corretto. **Ricaduto il 03/12/2026** due volte (CI di `e593030`, run 47042936627, e di `e314f32`, run
   47058528203), stesso messaggio, verde al rilancio: sta diventando frequente. **Fatto nella 147 (03/12/2026):** il
   test aspetta la quarta attesa prima di fermare e chiede ancora esattamente 4 attese (`docs/slices/147-test-lavoro-si-ferma.md`).

21. **Una foto che non si comprime ferma la conservazione delle foto per sempre (slice 143, D-132, 02/12/2026).** Se il
   processo delle immagini non riesce a comprimere una foto (file guasto o mancante, foto rifiutata), il giro giornaliero
   si ferma lì ogni minuto, come lo standalone (`:compression_failed` → `:halt`): anche le foto dopo, da comprimere o da
   cancellare, aspettano; il registro dice «compressione» una volta al giorno. **Decisione di prodotto per più avanti:**
   saltare quella foto con un avviso nel registro attività e andare avanti. Per ora come lo standalone (coordinatore).
   **Stesso caso per i file orfani (slice 144, D-133):** un file guasto nell'archivio (contenuto diverso dalla chiave, o
   sparito fra la scelta e la transazione) ferma il giro degli orfani con il genere «archivio», ogni minuto, finché
   qualcuno non lo toglie a mano, come lo standalone (`read_object/1` → `:halt`). La decisione «salta con un avviso»
   vale per tutti e due i casi.
   **Deciso da Stefano (D-134, 02/12/2026, modifica D-132 e D-133):** la foto o il file che non si comprime, manca o è
   guasto si **salta**, con un avviso nel registro attività, e il giro va avanti con gli altri. **Fatto nella 144b
   (03/12/2026):** foto saltata con `photo_retention.compression_skipped`, file orfano con `media.orphan_skipped`, al più
   un avviso al giorno del negozio per foto o per file, leggibili in `/audit`; gli errori del database e quelli che non
   riguardano quel file (cartella, permessi, disco, processo delle immagini che non parte o non ce la fa, salvataggio,
   lucchetti, backup) fermano ancora il giro. Testi degli avvisi approvati da Stefano il 03/12/2026, D-134; domande in
   `docs/slices/144b-conservazione-salta-guasti.md`.
   **D-135 (coordinatore, 03/12/2026), fatta nella 144b-bis:** (1) gli avvisi del giro (D-130 e D-134) contano solo se
   scritti dentro il giorno del negozio di adesso, quindi con l'orologio tornato indietro non si riscrivono a ogni giro;
   (2) con troppi file mancanti nello stesso giro (almeno 5 e almeno la metà dei file attesi, o almeno 50: archivio vuoto,
   disco non montato) il giro si ferma **prima di qualunque cancellazione** con un solo avviso
   `photo_retention.media_missing` (al più uno al giorno, testo approvato da Stefano il 03/12/2026, D-134) e riprova
   domani. **D-135 aggiornata
   (coordinatore, 03/12/2026, seconda parte della 144b-bis):** la cartella dell'archivio che non c'è (o senza un solo
   file) con delle foto candidate ferma il giro anche sotto la soglia (`media_unavailable`), mentre la cartella che è un
   file o non si legge resta un errore col suo genere; i file «noti come persi» (avviso `file_missing` o chiave in
   `missing_keys` di un giorno precedente) non contano né fra i mancanti né fra gli attesi, quindi il blocco si sblocca
   da solo dal giorno dopo. **Terza parte (D-135 aggiornata, 03/12/2026):** un campione di 20 foto non candidate, sparse su
   tutta la storia e senza quelle degli ultimi 7 giorni, ferma il giro con `media_unavailable` se ne manca più della
   metà (almeno 5), anche quando il punto di montaggio vuoto contiene le foto nuove; i noti sono solo quelli degli
   avvisi degli ultimi 30 giorni. Aperto: il testo dell'avviso; sezioni «144b-bis» della ricevuta; causa a monte nella
   voce 22.

22. **Con il disco delle foto staccato le foto nuove finiscono nel punto di montaggio vuoto (revisione della 144b-bis,
   03/12/2026).** `media.Archivio.Salva` (`SalvaConLucchetto`) crea la cartella se manca (`MkdirAll`) e salva dove
   trova: con l'archivio su un disco a parte non montato, il programma continua a caricare foto nel punto di montaggio
   (o ricrea la cartella spostata), il negozio non se ne accorge, e quando il disco torna quelle foto restano «sotto» il
   montaggio, invisibili. La conservazione delle foto ora se ne difende (campione sparso, voce 21), ma la causa resta.
   **Da sistemare al passaggio in negozio:** il montaggio controllato dal servizio (per esempio `RequiresMountsFor=` in
   systemd, o un file segno sul disco che il programma controlla prima di salvare), così che senza disco i caricamenti
   diano un errore chiaro invece di salvare altrove. Non corretto nel codice (decisione del coordinatore).

23. **Test instabile in locale: `TestStimaNegozioGuasto` (`internal/web`, primo `scripts/check` della 148, 03/12/2026).**
   Caduto una volta in locale, al primo `scripts/check` della 148, con «non doveva esserci "=61"»; il test non è toccato
   dalla 148. Poi verde 5 volte su 5 (`-count=5`) e ai check successivi. Probabilmente un numero a caso del registro del
   processo che contiene «=61». **Raccomandazione:** guardare cosa scrive il registro in quel test (un valore casuale che
   può contenere la cifra cercata); è un test instabile da indagare, intanto si rilancia; in lista, non corretto.
   - **Chiusa il 24/12/2026 (solo test):** era l'id a caso della richiesta (`id=61…`). Il test toglie dal registro l'ora e
     l'id prima di cercare i valori, e vuole la riga d'errore esatta. Con un id forzato a «61…» il test vecchio cade e il
     nuovo no; se i valori finiscono nel registro il nuovo cade.
   - **Stesso difetto in altri quattro test, corretto il 24/12/2026 (solo test):** `TestAspettoNegozioGuasto` e
     `TestOperativitaNegozioGuasto` («61»), `TestSalvaProviderTelegram` («AAH»), `TestRaccoltaErroreDallaPagina` («0113»).
     Usano la stessa pulizia del registro. Con l'id forzato i vecchi cadono e i nuovi no. Gli altri controlli sul registro di
     `internal/web` cercano testi lunghi o con segni che l'id non può contenere: non toccati.

24. **`GET /sales/` con la barra finale: 404 nel Go, il registro nello standalone (revisione della 149, 03/12/2026).**
   Phoenix mostra il registro delle vendite anche con la barra in fondo all'indirizzo; il Go risponde con il suo 404
   (`faccia` non accetta i percorsi con la barra finale, come per le altre pagine). Viene dalla 148, non dalla 149.
   **Raccomandazione:** controllare se lo stesso vale per le altre pagine dello standalone (`/handovers/`, `/settings/`…)
   e decidere una regola unica (redirect alla pagina senza barra o la pagina stessa); in lista, non corretto.
   **Chiusa con la misura 259 (29/12/2026): non è così.** `percorsoPhoenix` toglie le barre in più dalla slice 006, prima della 149. Provate tutte le rotte delle due facce tranne
   `/logout` (201 dell'interna, 46 della pubblica), con dati finti: l'indirizzo con «/» in fondo, con «//» in fondo o con una barra in più all'inizio dà sempre lo stesso codice. Nove
   pagine cambiano nel corpo, ma cambiano anche ricaricando lo stesso indirizzo (avvisi mostrati una volta, codice dell'invio). Lo standalone non è stato acceso: per lui vale il
   confronto dei percorsi del router di Phoenix già scritto nella 167. Unica eccezione, voluta e con la sua prova: gli asset (`/assets/…`) si servono solo dall'indirizzo esatto. Niente da correggere.

25. **500 «foto non letta» su una richiesta annullata dal browser (banco s150b, 03/12/2026, trovata nella 150).** Nello
   scenario browser `firma-riquadro` il Go ha risposto 500 a `GET /repairs/{id}/photos/{foto}` con
   `msg="foto non letta"`, ma la pagina aveva già cambiato indirizzo 16 ms dopo: la richiesta era stata annullata dal
   browser. Il confronto non ha differenze. Causa: il Go trattava come guasto l'errore del contesto annullato, che esce dalla
   lettura della busta o della foto o dalla riga d'audit. La scrittura sulla connessione chiusa, l'altra ipotesi di prima, non
   c'entra: quell'errore è ignorato. **Fatto nella slice 245 (D-245)**, riprodotto con i test: negli otto gestori delle foto una
   richiesta annullata non lascia più righe ERROR; la risposta resta il 500, che il browser non legge. Una scadenza, un altro
   guasto o un audit che non si scrive restano ERROR e 500, con il tipo dell'errore. **Limite, uguale a prima:** se
   l'annullamento arriva mentre SQLite sta già scrivendo la riga d'audit, la riga può restare anche se i byte non partono
   (misurato sul driver); mai il contrario. **Effetto nuovo:** se il database resta bloccato e il browser rinuncia ad aspettare, la
   richiesta conta come annullata e la riga ERROR che prima c'era non c'è più. E `*sqlite.Error` non dice il codice.

27. **Link della garanzia e token del PDF che ricompaiono con il tasto «indietro» (revisione della 160, 05/12/2026;
   corretta il 05/12 con la bozza del piano T4.13).** Il riquadro «Link mostrato una volta:» e il token precompilato del
   modulo del PDF si consumano alla prima GET della scheda dopo l'emissione o la correzione. Quella risposta ha **già**
   `Cache-Control: no-store` dalla slice 152 (`linkEmessoDaMostrare` in `internal/web/vendita_emissione.go`, provato dai
   test): la revisione della 160 aveva guardato solo `cacheBase` in `faccia.go`. Resta un dubbio solo: la cache
   avanti/indietro di Chrome in certi casi tiene anche le pagine `no-store`, e allora «indietro» potrebbe rimostrare il
   link e il token. Non riemette niente. Il capitolo 13 del manuale non promette che «indietro» non lo fa ricomparire.
   **Raccomandazione:** misurarlo nella T4.13 (slice 167 della bozza); solo se serve, una ricarica della scheda ripresa
   da quella cache (D proposta nel piano).
   Nella stessa scheda, **testo da rivedere:** l'avviso sotto la revisione corrente (`#revoke-current-…` in
   `internal/web/pagine/vendite.html`) cita i percorsi tecnici «(/w/…/current)» e «i vecchi QR /g/», che il negozio non
   conosce. **Raccomandazione:** riscriverlo a parole quando la T4.13 porta le pagine pubbliche (per esempio «le pagine
   "versione aggiornata" dei QR di questa vendita e i QR del vecchio programma delle garanzie»); è il testo dello
   standalone, quindi sarebbe una D nuova.
   **Slice 167:** il testo dell'avviso è **chiuso** con la D-159 (il testo di Stefano, parola per parola). Per il link e il
   token del PDF lo stato resta quello scritto sopra: `no-store` sulla scheda c'è dalla 152; resta solo la cache
   avanti/indietro. **Misura in corso:** nel banco browser, in fondo a `vendite-emetti`, solo sul Go, un Chromium
   completo con la cache avanti/indietro accesa emette una vendita, va al registro e torna «indietro» (campi `indietro.*`,
   stampati come `MISURA`, senza attese né rosso). Provato a parte nell'immagine del banco: su una pagina di prova `no-store`
   senza cookie il Chromium completo la riprende dalla cache. Il valore atteso, e se serve una D, si decidono dopo il giro
   del banco della 167.

   **Misura del banco s167a (06/12/2026):** con la cache avanti/indietro accesa (Chromium completo), tornando «indietro»
   dopo l'emissione la scheda è ripresa dalla cache, il link ricompare e il token del PDF resta precompilato (desktop e
   telefono). Il `no-store` non basta. D-163 proposta al coordinatore (ricarica all'evento `pageshow` con `persisted`), da
   fare in una slice dopo la 167.
   **Decisa: D-163** (coordinatore, 06/12/2026; «D solo se serve» della scelta tecnica 7 del piano T4.13 approvato da
   Stefano, resa necessaria dalla misura): la scheda ripresa dalla cache avanti/indietro (`pageshow` con `persisted`) si
   ricarica, così link e token non ricompaiono. Da fare nella **167b**, prima slice del giro del 7/12, prima della 168; la
   misura del banco diventa un'attesa «link 0».
   **Slice 167b:** fatta, voce **chiusa**. La sezione della scheda con il link ha `data-ricarica-dal-ritorno` e `app.js`
   la ricarica all'evento `pageshow` con `persisted` (una GET: il link è già consumato, niente si riemette); nel banco i
   campi `indietro.*` di `vendite-emetti` sono attese solo Go della D-163 (link 0, token vuoto, «chiesta al server»).
28. **Il livello browser non rifiuta un'istanza su cui è già girato `banco manuale` (revisione della 160, 05/12/2026).**
   `banco manuale` rifiuta un'istanza con `browser_girato` o `manuale_girato` (`segnoManuale`), ma `banco esegui` con il
   livello browser guarda solo `browser_girato` (`browserGirato` in `tools/banco/istanza.go`): dopo le schermate, che
   cambiano i dati (dalla 160 anche sul Go con l'indirizzo pubblico: vendita emessa, chiusa, nel cestino), il livello
   browser partirebbe su dati diversi da quelli attesi e darebbe differenze false. Per ora la regola è scritta in
   `docs/SVILUPPO.md` («Schermate del manuale»: `banco manuale` per ultimo, su un'istanza sua). **Raccomandazione:** far
   rifiutare anche al livello browser un'istanza con `manuale_girato`, con un test. Non corretto nella 160.
   **Chiusa nella 167:** `banco esegui` guarda `segnoManuale` e rifiuta il livello browser anche con `manuale_girato`
   (`TestEseguiOrchestrazione/dopo_il_manuale_rifiutato`); il solo HTTP resta possibile.

29. **Il lucchetto della finestra D-160 delle pagine `/w/` non lo prova nessun test (revisione della 163, 05/12/2026).**
   Il lucchetto `fin.mu` in `garanzia()` (`internal/vendite/garanzia_pubblica.go`) tiene una sola riga
   `sale.public_viewed` per revisione, indirizzo e 15 minuti anche con aperture simultanee. Toglierlo non fa fallire
   nessun test, nemmeno con 50 aperture fatte partire insieme e `-race`: la transazione passa dall'unica connessione di
   scrittura e `scritta` si segna subito dopo il Commit, quindi oggi il lucchetto è ridondante in pratica, ma non
   garantito (basta segnare `scritta` più tardi). Per le foto (`rigaFotoGaranzia`) il test c'è dalla 163 e uccide la
   stessa mutazione. **Raccomandazione:** un gancio solo per i test fra il Commit e la riga che segna `scritta`
   (nil in produzione, come `provaDopoIlPermesso` della 159), con un test che lo usa; nella 167, che chiude il lato
   tecnico della T4.13. Non corretto nella 163.
   **Slice 164:** lo stesso vale per la finestra dei vecchi QR `/g/` (`righeFlask` in
   `internal/vendite/garanzia_flask.go`): la mutazione che toglie il lucchetto resta viva (revisione della 164). Il
   gancio della 167 va messo su tutte e due le finestre.
   **Chiusa nella 167, senza gancio** (il coordinatore nella 163: niente ganci solo-test nel codice di produzione): un test
   dentro il pacchetto (`internal/vendite/garanzia_lucchetto_test.go`) prende lui la finestra e ne tiene il lucchetto;
   l'apertura deve aspettare e poi non scrive un'altra riga; una seconda variante lascia il lucchetto con otto aperture in
   attesa e vuole una riga sola. **Limite:** togliere il lucchetto fa fallire i test su tutte e due le finestre; lasciarlo
   subito (`fin.mu.Unlock()` invece di `defer`) resta vivo su `/w/` e cade solo con `-race` su `/g/`, perché la finestra
   fra il Commit e `fin.scritta = adesso` non si apre in modo certo senza un gancio (escluso). Resta così, scritto.

30. **Foto dei vecchi QR `/g/` con lo stesso nome file (slice 165, 06/12/2026).** Lo standalone dà a ogni foto caricata
   il nome `photo.jpg` (`sale_photos.ex`, dalla sua slice 191; prima `photo.png`) e la pagina `/g/` firma i link
   `?sig=` sul nome file, poi cerca la foto per nome (la prima che lo porta). Su una vendita con un vecchio QR e due o più
   foto caricate col programma nuovo, tutti i link della griglia puntano a `photo.jpg` e mostrano sempre la prima foto.
   Le foto importate dal Flask hanno i loro nomi originali e non hanno il problema. Il Go fa come lo standalone (c'è un
   test sui nomi doppi). **Raccomandazione:** una D per far usare alla griglia `/g/`, quando il nome si ripete, la forma
   `?t=…&exp=…` con la posizione (che lo standalone accetta già), così ogni foto si vede; da decidere prima della 168.
   **Decisa (Stefano, 06/12/2026, «Correggere nel Go»): D-162.** Quando il nome file si ripete nella vendita, la griglia
   `/g/` usa la forma `?t=…&exp=…` con la posizione; le foto importate dal Flask restano come oggi. Da fare nella 167
   (chiusura tecnica della T4.13).
   **Chiusa nella 167:** fatta (`TestFotoGaranziaFlaskNomiDoppi`; sezione della slice 167 in `docs/SVILUPPO.md`).

31. **Scenario browser `sfondo`: il Go ha contato meno foto in un giro (banco della 165, 06/12/2026).** Nel giro s165a,
   insieme alla nota 8 dello standalone su altri scenari, i controlli «solo Go» di `sfondo` hanno visto «Foto (1)» al
   posto di «Foto (2)» (`due-buste.foto-seconda`, desktop e telefono) e di «Foto (4)» (`naviga.foto`, telefono), con la
   coda del browser vuota e tutti gli invii a 201; nel log del Go nessuna foto rifiutata (solo un «foto non letta», voce
   25). Il giro dopo (s165b) è verde. La 165 non tocca buste né foto delle buste. Ipotesi ragionata, non misurata: la
   scheda conta le foto prima che il server abbia finito di salvarle. **Raccomandazione:** se ricompare, salvare l'esito
   e i log del Go di quel giro e misurare i tempi fra la risposta 201 e la lettura della scheda; finché non ricompare,
   resta in lista. Nel giro s135a (slice 135) `sfondo` era caduto ed era stato classificato nota 8; stavolta la
   differenza era **dal lato Go**: se ricompare si guarda sul serio, **non** rientra nella regola della nota 8
   (coordinatore, 06/12/2026). Prova del giro s165a conservata fuori dal repo (`to-be-deleted-after-use/slice-165/esito-s165a/`).
   **Ricomparsa nel giro s198b (slice 198, 14/12/2026)**, solo sul desktop: in `sfondo` «Foto (0)» e «Foto (1)» al posto di
   «Foto (1)» e «Foto (2)», striscia della scadenza non vuota con 2 inviate; per la prima volta anche in `tentativi`: 8
   tentativi al posto di 5, attese irregolari (3 s, 2 s, 15 s, 13 s, 17 s, 43 s, 17 s). Nel giro s198a, con lo stesso
   codice dell'app, i due scenari erano verdi; la 198 non tocca la coda delle foto, gli handler delle foto delle buste né
   il limitatore (ricevuta 198). Esito, log del banco e log di tutti i container conservati fuori dal repo in
   `to-be-deleted-after-use/slice-198/esito-s198b/` (da non cancellare). La misura raccomandata sopra è un lavoro a parte,
   una diagnosi sul banco senza codice nel programma, dopo la 200 e prima della T5 (coordinatore, 14/12/2026).
   **Diagnosi del 16/12/2026 (sola lettura sulle prove di s198b, accettata dal coordinatore): la causa è nel banco, non
   nel programma.** Tutti gli scenari di una vista girano nello stesso contesto del browser (`banco.mjs` 8636-8660),
   quindi con la stessa coda IndexedDB, in ordine alfabetico (`sfondo` … `tentativi`).
   - **`sfondo`:** le schede sono state lette **prima** dei POST delle foto mancanti, quindi l'ipotesi «il server conta
     prima di salvare» è smentita (`caricaFotoCoda` risponde 201 dopo il salvataggio). Dal log del Go (UTC):
     - due buste: fab-home alle 21:47:06.017, scheda alle 06.148, la foto 2 sale alle 13.483;
     - altro utente: scheda alle 13.225, foto a 13.236, 13.290, 13.483 e 13.599.

     Causa: `vuota()` (`banco.mjs` 960) prende per buona una striscia vuota al primo sguardo. La striscia però esce dal
     server `hidden` e la disegna `app.js` dopo una catena di transazioni IndexedDB, che può finire dopo `load`. Il
     telefono, verde, aveva aspettato.
   - **`tentativi`:** le pause 3, 2, 15, 13, 17, 43, 17 s si dividono esattamente in due serie:
     - 0, 5, 20, 50, 110 s: la sua foto, 5 tentativi alle attese giuste;
     - 3, 33, 93 s: una foto rimasta da `sfondo`, ai suoi tentativi 3, 4 e 5.

     La rotta che risponde 503 conta **tutti** i `POST /repairs/N/photos` del contesto (`banco.mjs` 1299-1305), e l'id
     e «Riprova» vengono dalla prima riga della striscia (riga 1318), cioè dalla busta rimasta. Le attese del
     programma (`RETRY_MS`, `MAX_TRIES`) erano rispettate. Limitatore, 429 o 5xx del Go e orologio non c'entrano. Il
     carico della macchina (modello locale acceso) spiega forse perché proprio quel giro: è un'ipotesi.
   - **Non verificato:**
     - gli id delle buste dei singoli POST: il log non li registra, quindi «la foto rimasta è di B3» è dedotto, coerente
       al decimo di secondo;
     - il log del Go di s165a, che non c'è.
   - **Correzione proposta, solo nel banco** (slice nuova, **non fatta**: il coordinatore la chiede a Stefano):
     - `vuota()` deve leggere IndexedDB, come fa già `contaVecchie`;
     - `tentativi` deve contare e premere solo la sua busta, oppure svuotare o aspettare la coda all'inizio;
     - lo stesso alla fine di `sfondo`.
   - **Fatto nella 201d (17/12/2026), solo nel banco (sì di Stefano):** `vociInCoda` (`banco.mjs`) legge in IndexedDB
     le voci in attesa o rifiutate dell'utente della pagina; `vuota()` di `sfondo` aspetta, a condizione, striscia vuota
     **e** coda vuota; alla fine `sfondo` aspetta (al più 60 s) che la sua coda sia vuota, altrimenti toglie le voci
     rimaste e lo dice nel campo nuovo `fine.coda` (atteso «(nessuno)»); in `tentativi` la rotta risponde 503 e conta
     solo i POST della busta dello scenario (id dalla sua riga della striscia, cercata col numero della busta salvata;
     la prima foto si trattiene finché l'id non è letto), e la riga, «Riprova» e la striscia finale sono quelle della
     sua busta. Scelta il filtro per busta, non lo svuotare all'inizio: lo scenario non dipende da cosa c'è prima e non
     butta le foto degli altri. Attese e 5 tentativi invariati. Stessa correzione in `schede` (gira prima di `sfondo`,
     decisione del coordinatore): `vuota()` aspetta anche la coda in IndexedDB, l'id è quello della riga della sua
     busta (non la prima della striscia), `due-schede.invii` conta solo i POST della sua busta (`ctx.bustaInvii`) e
     alla fine `fine.coda` come in `sfondo`. Dopo la revisione: `sfondo` e `schede` aspettano anche all'inizio la coda
     vuota (campo `inizio.coda`); `fine.coda`, se toglie voci, ricarica la pagina e riconta; `vociInCoda` dà -1
     («coda non letta») per una base che non si apre; `tentativi` parte col giro delle pagine solo dopo il primo 503
     arrivato alla pagina e toglie la sua rotta in un `finally`. `tentativi` non aspetta la coda all'inizio: col
     filtro per busta non dipende da quello che c'è prima. Tre giri ridotti verdi (prima della revisione); da
     confermare con giri ripetuti del banco.
   - L'imperfezione del programma emersa qui è la voce 44.

32. **Test instabile `TestLavoratoreFotoCheLoStandaloneAccetta` (`internal/imaging`, slice 166, 06/12/2026).** In un giro
   di `scripts/check` dell'implementatore della 166 il test è caduto; rilanciato da solo è passato, e anche nei giri
   completi dopo (compreso quello del capo-slice). La 166 non tocca `internal/imaging`. Come le voci 18 e 23: si
   rilancia; se ricade, salvare l'uscita del test (`go test -run TestLavoratoreFotoCheLoStandaloneAccetta -count=20`) e
   capire da cosa dipende.
   **Ricaduto nella 167 (06/12/2026, 14:50), due volte di fila (check intero e test da solo):** è il tetto di 5 s di CPU
   del processo figlio sulle foto grandi (`lavoratore_test.go:509`): «progressivo CMYK 8640×6480» 5,10 s e 5,51 s, «CMYK di
   base 8944×6708» 5,14 s e 5,34 s, con pc-fisso a load average 17-19 su 24 core (Basalt acceso al 92% di CPU, più le
   altre sessioni). Causa capita: il tempo di CPU del figlio cresce con il carico della macchina e il margine sotto 5 s è di
   pochi decimi. Non dipende dalle slice. **Raccomandazione:** decidere se alzare il tetto del test o misurarlo in un altro
   modo (decisione del coordinatore: il tetto è un requisito delle foto, non solo del test). Uscite in
   `to-be-deleted-after-use/slice-167/voce32/`.

33. **Doppio clic su «Termina tutte le sessioni» fa perdere il messaggio (slice 173, 08/12/2026).** Il modulo è un
   `.form` normale nello standalone e nel Go (senza `data-invio-unico`, come lo standalone). Con un doppio clic vero la
   seconda richiesta arriva con la sessione già chiusa e il browser mostra il login con «Devi accedere per continuare.»
   (con un doppio clic davvero concorrente anche «Sessioni non terminate: riprova dopo un nuovo accesso.») invece di
   «Sessioni terminate. Ogni utente deve rifare il login.». Le sessioni si chiudono lo stesso (una sola riga di
   registro). Difetto non grave che vale per tutte e due le app (coordinatore, 08/12): se un giorno si vuole togliere, si
   toglie in tutte e due.

34. **Un database vecchio ripristinato fa rivivere i cookie revocati (revisione 173, 08/12/2026).** «Termina tutte le
   sessioni» alza la generazione di sessione degli account; se poi si ripristina un backup di prima, le generazioni
   tornano indietro e un cookie revocato con meno di 30 giorni (stessa chiave dei cookie) torna valido. Lo standalone lo
   scrive come avvertenza (`docs/packaging.md`, «Session-revocation downgrade boundary»); nel Go non è documentato.
   **Raccomandazione:** una riga nel manuale del ripristino (cap. 11) e nella pagina di conferma di `gestrip restore`,
   o un rinnovo della chiave dei cookie al ripristino; da decidere prima del cutover.
   **Stefano, 08/12/2026:** il ripristino annulla tutti i login (D-171); la slice è nella T5, prima del cutover, con il
   modo tecnico a scelta della slice.

35. **Errore sotto il campo email dell'invito (ACC-07, slice 175, 08/12/2026), da misurare dal vivo.** Lo standalone,
   con un'email non valida nell'invito, probabilmente mostra anche l'errore sotto il campo (`<.input>` con il changeset
   dopo `Multi.insert`: «Formato non valido.», «Troppo lungo (massimo 120 caratteri).», in italiano dalla sua slice 220);
   il Go mostra solo «Email non valida.» in alto. Differenza ragionata, non misurata: va vista sulle due app prima di
   decidere se copiarla (coordinatore, 08/12: in lista).
36. **Un dipendente che dimentica la password non ha una strada (slice 177, 08/12/2026).** La pagina «Hai dimenticato la
   password?» vale solo per il titolare, e «Nuovo link» nella pagina Utenti compare solo per un account che non ha ancora
   scelto la password. Il manuale (cap. 14) dice solo «lo dice al titolare». Forse il titolare può disattivare l'account e
   invitare di nuovo la stessa email (il controllo dell'email già usata guarda solo gli account attivi), ma non è
   verificato. Raccomandazione: misurare cosa fa lo standalone; se è uguale, lasciare così e scrivere nel manuale la
   strada che funziona; una strada nuova sarebbe una D.
   **Stefano, 08/12/2026: raccomandazione accettata** (misurare prima lo standalone).
   **Chiusa (slice 251, 28/12/2026):** la strada è quella, uguale nei due programmi (standalone letto in codice e test, Go provato con un
   test). Il cap. 14 dice i passaggi; nessuna D.
37. **Nome sotto l'icona dell'app sul telefono (slice 177, 08/12/2026), da verificare nella T5.** Nel manifest il nome
   lungo è quello del negozio, il nome breve è fisso «GestRip»: su Android sotto l'icona di solito compare il nome breve.
   La ricevuta 170 dice che si vede il nome del negozio; il manuale usa una frase prudente. Da guardare con la prova HTTPS
   di ADM-07. **Stefano, 08/12/2026: raccomandazione accettata** (si verifica nella T5).
38. **Bordi delle icone più scuri in `centrato_trasparente` (slice 171, 08/12/2026).** Lo standalone mette l'immagine
   sulla tela trasparente con `canvas.paste(fitted, offset, fitted)` di Pillow: con la maschera alfa si miscela anche
   l'alfa, e i bordi semitrasparenti escono più scuri e più trasparenti dell'originale (un pixel (200, 100, 50, 128)
   esce (100, 50, 25, 64); uno con alfa 1 sparisce). La 171 l'ha copiato com'era. Difetto dello standalone, non grave.
   **Stefano, 08/12/2026: "sistemali" → D-180, fatto nella 178** (il Go compone come `Image.alpha_composite`: bordi
   uguali all'originale, pixel pieni e vuoti invariati, icone sempre RGBA).
39. **Commento `gestrip-apparecchio` della chiave SFTP (revisione della 178, 09/12/2026).** La chiave pubblica mostrata
   nella pagina della copia remota, e incollata nel pannello della Storage Box, finisce con il commento
   `gestrip-apparecchio` (`internal/backup/remoto.go`): la D-170 non l'ha cambiato perché è un identificativo e le chiavi
   già nel pannello hanno quello. Si vede (figura 11.3). **Raccomandazione:** lasciarlo; se si vuole «gestrip-pc», vale
   solo per le chiavi nuove e non tocca quelle esistenti.
   **Coordinatore, 09/12/2026: resta com'è** (il negozio non lo vede).
40. **Mesi della garanzia svuotati nella bozza della vendita (revisione della 179, 09/12/2026).** Nello standalone
   `warranty_months` ha `default: 24` nello struct ed è nei campi della bozza; con Ecto 3.14.2 un valore vuoto o di soli
   spazi prende il predefinito dello struct (`changeset.ex:787-791`, `:921-923`), quindi «mesi vuoti» darebbe 24 senza
   errore (e svuotare una bozza da 12 la riporterebbe a 24). Il Go risponde «Campo obbligatorio.»
   (`internal/vendite/bozza_test.go:187`, `internal/web/vendita_bozza_test.go:248`). Dedotto dal sorgente di Ecto, non
   misurato: il test dello standalone manda un nil esplicito e il banco scrive sempre «12». Altri campi con un
   predefinito nello struct (porta 587, sicurezza «starttls», telefono "") non sono stati controllati. Nel registro di
   emergenza (179) la regola è già quella di Ecto (aliquota e pagamento vuoti → 22 e «contanti»).
   **Raccomandazione:** misurarlo sullo standalone con uno scenario del banco; se è così, decidere se copiarlo (24 in
   silenzio) o tenere il rifiuto del Go come D (più chiaro per chi scrive). In lista.
   **Coordinatore su delega di Stefano, 09/12/2026: D-182.** Resta il rifiuto «Campo obbligatorio.» del Go sotto il
   campo dei mesi (chi li svuota lo vede e sceglie); nessuna misura sul banco. Il Go non cambia. Scritta in SVILUPPO
   nella 189.
41. **Registro di emergenza illeggibile: 500 anche sulle pagine del backup (revisione della 180, 09/12/2026).** Il banner
   legge l'evento aperto su ogni pagina interna; se la lettura fallisce (tabella guasta) la pagina risponde 500, come lo
   standalone. Così vanno in 500 anche `/settings/backup` e `/settings/backup/ripristino`, che esistono solo nel Go e
   servono proprio a rimettere a posto i dati. C'è già il precedente del profilo del negozio e di
   `senzaAllarmeDelModello`. **Raccomandazione:** esentare dalla lettura le due pagine del backup (niente banner lì se
   il registro non si legge); in lista, da fare con la T5 o quando capita una slice che tocca il guscio.
   **Coordinatore, 09/12/2026: raccomandazione accettata** (decisione tecnica): le due pagine del backup si esentano;
   si fa nella 189 (chiusura tecnica della T4.14). **Fatta nella 189** (`emergenzaIlleggibileTollerata`: lì, se il
   registro non si legge, niente banner e niente 500; `TestEmergenzaRegistroGuasto`).
42. **Importo zero nel registro di emergenza: nessun errore visibile (slice 182, 09/12/2026).** Nello standalone «0» o
   «0,00» passano la forma e cadono su «Deve essere maggiore di 0.» sul campo dei centesimi (`gross_cents`), che il
   modulo non disegna: chi scrive 0 non vede nessun messaggio e la riga non si scrive. Il Go copia (coordinatore,
   09/12). **Raccomandazione:** mostrare l'errore sotto l'importo (sarebbe una D di Stefano); la porta il coordinatore.
   **Coordinatore su delega di Stefano, 09/12/2026: D-181. Fatta nella slice 183:** «Deve essere maggiore di 0.» sotto
   l'importo, con i campi ricompilati come per gli altri errori; la riga non si scrive, come nello standalone. Sul banco
   `zero.errori` di `emergenza-riga` è una differenza della D-181.

44. **Una foto già salvata può restare nella coda del browser (diagnosi della voce 31, 16/12/2026).** Se la pagina
   cambia subito dopo il 201, la voce della coda IndexedDB a volte non viene tolta, e la foto si rimanda. Il server non
   crea doppioni (`x-upload-id`), quindi nessuna foto si perde né si raddoppia. Però la voce accumula tentativi e
   attese, e se il server poi desse errore la striscia mostrerebbe «❌ … Riprova» per una foto che è già sulla scheda.
   Il commento in `app.js` (2057-2059) mette in conto il reinvio senza doppioni, ma non i tentativi che si accumulano.
   Visto nel banco s198b (voce 31). **In lista, senza correzione** (coordinatore, 16/12/2026).

45. **BERT v5 di produzione non arriva al Go: chiavi lunghe contro chiavi corte (misura di confronto della 205,
   17/12/2026).** Il «traduttore» dello standalone che serve BERT v5 (`traduttore.py` del servizio `gestrip-e2b`)
   risponde con le chiavi lunghe che legge lo standalone (`nome`, `descrizione`, `preventivo`, `note`, `oreficeria`…;
   `assist.ex`, `read_answer`). Il Go legge solo le chiavi corte del modello addestrato, `n o b d c p a x` (D-103,
   `internal/assist/scheda.go`, `decodifica`): una chiave assente vale «vuota» e un oggetto senza nessuna chiave
   conosciuta passa come risposta **valida e vuota**, senza nuovo tentativo né avviso.
   - **Misura:** `gestrip verifica-modello` contro il traduttore, 300 casi: 0/300 schede giuste (nome 16, descrizione
     0, preventivo 90: solo i casi con il campo atteso vuoto). Con un server finto che dà la risposta perfetta del banco
     in chiavi lunghe si ottengono gli **stessi numeri**, uno per uno; in chiavi corte 300/300. Il modello non entra
     nel conto.
   - **Conferma a mano (coordinatore, 17/12):** la stessa richiesta del Go (un solo messaggio utente «Oggi: …\nDettato:
     …», senza messaggio di sistema) riceve solo chiavi lunghe, nessuna corta; nome e descrizione puliti. In più
     `data_consegna` vale la data del giorno anche se il dettato non dice nessuna consegna: il traduttore prende la data
     dal messaggio di sistema, che il Go non manda.
   - **Effetto:** con l'indirizzo esterno dell'Assistente puntato sul traduttore, la nuova busta col «Dettato AI»
     uscirebbe con descrizione, preventivo, note, oreficeria e consegna vuoti, **in silenzio** (audit
     `assist.extract` «ok»). L'import copia `assist.ai.*` così com'è (voce 8): non è verificato quale indirizzo abbia
     oggi lo standalone. Oggi BERT non è raggiungibile dal Go in nessun modo: gira dentro il traduttore e nessun
     indirizzo dà le chiavi corte.
   - **Due parti, da chiedere a Stefano (coordinatore, 17/12):** (1) codice: una risposta senza nessuna delle chiavi
     corte deve essere «non riconosciuta» (nuovo tentativo, messaggio al negozio), non una scheda vuota; (2) come
     servire BERT al Go: un adattatore in formato corto davanti al traduttore, oppure il Go che legge anche le chiavi
     lunghe (contraddice la D-103). **Fino alla sua risposta non si costruisce niente.**
   **Decisa (Stefano al coordinatore, 17/12/2026, «Sì, fai pure quello che è necessario»): D-210.** Al prossimo via,
   prima del resto: **219** (risposta senza chiavi note = «risposta non riconosciuta», per qualunque modello) e **220**
   (programmino BERT nel repo del Go che parla il formato corto della D-103; il servizio del negozio non si tocca).
   **Parte (1) fatta nella slice 219 (18/12/2026):** un oggetto senza nessuna delle chiavi `n o b d c p a x` è «risposta
   non riconosciuta» (nuovo tentativo, poi l'avviso della risposta illeggibile, audit `unreadable_answer`); chiavi
   maiuscole comprese (confronto esatto, coordinatore 18/12). **Parte (2) fatta nella slice 220 (18/12/2026, D-212):**
   `tools/bert-ner/servi.py` serve BERT v5 nel formato corto; misura «promuovibile sul banco, da confermare su dettati
   nuovi non generati» (ricevuta 220). Il collegamento al supervisore è una slice a parte.
46. **Annuncio dell'aggiornamento pronto che non si ritenta (mutazioni della 213, 20/12/2026).** Se la riga d'audit
   «versione pronta» non si scrive (`Annuncia` fallisce), il commento in `internal/aggiornamenti` dice «si riprova al
   prossimo controllo», ma `Controlla` con la versione già pronta esce prima di chiamare l'annuncio: il nuovo tentativo
   arriva solo con `Riprendi`, cioè al riavvio di `serve`. Il banner c'è lo stesso; manca solo la riga d'audit fino al
   riavvio. **Corretta nella slice 242 (D-242):** anche il controllo che trova la versione già pronta ritenta l'annuncio, finché
   riesce; la riga resta una sola. Un controllo riuscito chiude la giornata, quindi il nuovo tentativo arriva il giorno dopo (o al
   riavvio di `serve`). **Limiti:** serve l'indice letto e valido; e se intanto l'indice passa a una versione più nuova che non si
   scarica, l'annuncio di quella già pronta non si ritenta, e si perde quando la più nuova diventa pronta.
47. **Rinvio durante la ripresa di un download dell'aggiornamento (mutazioni della 213, 20/12/2026).** La voce diceva che
   un rinvio arrivato durante una ripresa (`Range`) vale come un'interruzione e lascia il `.parziale` su disco. **Non è così:
   descriveva male il codice.** Misurato il 26/12/2026: con 302, 307 e 302 senza `Location` il `.parziale` viene
   tolto (con 302 e 307 il controllo del giorno si chiude, senza `Location` si ritenta in giornata); nel codice non
   risultano cambi che l'abbiano chiusa dopo la 213. **Chiusa nella slice 242 (D-242):** ora un test lo fissa per 302 e 307
   (`TestRinvioAllaRipresa`). **Limite:** con una `Location` illeggibile (per esempio
   «http://[::1») Go dà un errore generico, lo scaricatore lo tratta da interruzione e il `.parziale` resta fino a una ripresa
   riuscita o rifiutata, o alla pulizia.
48. **Scenario browser `tentativi`: un tentativo contato ma mai inviato (banco s213b, 20/12/2026).** Nella vista del
   telefono il Go ha dato 4 tentativi al posto di 5, con le attese «rispettate» e nessun invio dopo il fermo; nel giro
   s213a, con lo stesso codice della coda, lo scenario era verde. La 213 non tocca la coda delle foto.
   - **Misurato** (prove in `to-be-deleted-after-use/slice-213/esito-s213b/`, fuori dal repo): i 503 li fabbrica la
     rotta di Playwright e non arrivano al Go; la vista dura 134,5 s come quella del desktop, una pagina ogni 2,07 s,
     tutte 200; nessun POST di foto di altre buste (non è la voce 31).
   - **Ragionato:** si è perso il **quinto** tentativo (con uno mancante in mezzo le attese non sarebbero
     «rispettate»), e l'app considerava già la foto ferma (dopo-fermo 0). `reserve()` in `app.js` scrive `tries+1` nella
     coda IndexedDB **prima** dell'invio; se il banco cambia pagina in quel momento, l'invio muore e il ritorno
     indietro di `finish()` non fa in tempo a scriversi (lo dichiara il commento). Gara di tempi casuale: per chi usa il
     programma, in un caso raro «Riprova» compare un tentativo prima.
   - **Due strade:** (a) **solo nel banco**: contare anche gli invii interrotti (`request`/`requestfailed` sulle POST
     della busta) e prendere `errore.tentativi` da `tries` della coda, letto come fa `vociInCoda`; (b) **nel
     programma**: incrementare `tries` in `finish()` quando arriva una risposta, non in `reserve()`.
   - **Raccomandazione del coordinatore (20/12):** lasciare il programma com'è, perché contare in `reserve()` evita
     tentativi senza fine quando l'invio muore sempre, e sistemare solo il banco in una slice piccola. **Decide
     Stefano.** Fino ad allora lo scenario `tentativi` è in lista come instabile.
49. **`controllaCopiaIn` accetta una copia del database già aperta e chiusa da un `serve` (prova della 214b,
   21/12/2026).** Il controllo della copia in `scambio-prima/<id>` (212) guarda proprietario, permessi, dimensione e
   l'assenza di `-wal`/`-journal` accanto, ma non la modalità del journal nell'intestazione né il contenuto.
   - **Misurato** (test con SQLite vero, `db.Apri` + `Migra` + una scrittura + `Chiudi`, prove in
     `to-be-deleted-after-use/slice-214b/`, fuori dal repo): la copia appena fatta passa (giusto); aperta da serve, con
     `-wal`/`-shm` accanto, è rifiutata; **dopo una chiusura ordinata resta solo `gestrip.db` con l'intestazione in WAL
     (byte 18-19) e già scritta, e il controllo la accetta**; con il processo morto di colpo è rifiutata.
   - **Oggi non fa danni:** la 214b non rimette mai il database provato dalla versione di prima in `scambio-prima` (va in
     `messi-da-parte/<…>/prima-provata/`, D-225) e la riprova è rifiutata per esito.
   - **Proposta (coordinatore, 21/12):** rifiutare in `controllaCopiaIn` una copia con l'intestazione in WAL, fuori
     perimetro perché tocca il codice della 212: in una slice di pulizia o nella 217. In lista.
   - **Fatto nella slice 223 (D-230):** `controllaCopiaIn` rifiuta una copia con l'intestazione in WAL (`copiaNonInWAL`).
50. **Manuale non allineato alla slice console (revisione della console, 21/12/2026).** Il cap. 11
   (`docs/manuale/11-backup-e-ripristino.md`, righe ~9-10) dà già `gestrip` come nome dell'utente del servizio, che
   invece si decide nella T5.4; i cap. 11 e 14 non dicono che backup, invito, reset-link, primo-titolare, chiavi ed
   esporta-dettati ora si rifiutano da root, con il giornale fermo o con un'altra operazione in corso (D-227). In lista
   (coordinatore, 21/12): da sistemare con la T5.4 o con la slice del manuale.
   - **Fatto nella slice 223 (D-230):** cap. 11 e 14 senza il nome dell'utente del servizio, con i rifiuti della console e il `-db` collegamento.
51. **`-db` attraverso un collegamento simbolico (revisione della console, 21/12/2026; c'era già prima).** I comandi
   prendono la cartella dei dati con `filepath.Dir(-db)`: se `-db` è un collegamento simbolico, lucchetto del giornale,
   giornale e `secrets/` vengono cercati nella cartella del collegamento e non in quella vera, e la guardia potrebbe
   lasciar passare. Vale anche per conferma-ripristino. In lista (coordinatore, 21/12): per la 217 o una slice di pulizia
   (risolvere il percorso o rifiutare un `-db` che è un collegamento).
   - **Fatto nella slice 223 (D-230):** un `-db` che è un collegamento si rifiuta (`dbNonCollegamento`) nei comandi della console, conferma-ripristino e giornale.
52. **Copia di prima: intervallo fra il controllo e l'apertura (revisione della 215a, 21/12/2026).** La pagina «Torna
   alla versione di prima» controlla `scambio-prima/<id>/gestrip.db` con `Lstat` (`controllaCopiaDiPrima`) e poi la
   apre per i conteggi: nel frattempo il file potrebbe essere sostituito, e SQLite segue i collegamenti simbolici. Lì
   scrivono solo l'utente del servizio e root, e la copia si apre in sola lettura (`mode=ro&immutable=1`): al massimo si
   contano i numeri di un altro database. In lista (coordinatore, 21/12), nessuna correzione.
   - **Fatto nella slice 223 (D-230), ripiego semplice:** `Lstat` prima e dopo i conteggi; se la copia è cambiata, niente numeri.
53. **Nome originale del file nei link delle foto dei vecchi QR `/g/` (revisione della 235, 24/12/2026; c'era già dalla
   165).** I link delle foto della pagina `/g/` portano il nome originale del file (`/g/<id>/foto/<nome>?sig=…`), come lo
   standalone. Se nel vecchio programma un file avesse il nome del cliente, quel nome si leggerebbe nell'HTML, anche se
   la pagina mostra solo le iniziali (D-237). Letto nel codice; nessun dato vero guardato, quindi non si sa se succede.
   Possibile correzione: usare per tutte le foto il link per posizione (`?t=…&exp=…`), che la rotta accetta già e che la
   D-162 usa per i nomi ripetuti; i link già aperti col nome continuerebbero a valere. **In lista, senza correzione**
   (coordinatore, 24/12/2026).
54. **Versione in crash: l'aiutante aspetta 15 minuti (B2; ricetta della 217, 24/12/2026). Misurato sulla VM di prova il
   27/12/2026.** Se la versione nuova esce con errore a ogni avvio, `Restart=` la riavvia ogni 30 secondi e `gestrip.service` resta
   «activating», mai «failed». L'aiutante guarda solo «failed», quindi torna indietro dopo tutto il `TempoAvvio`: negozio
   fermo a lungo invece di pochi minuti. **Misurato nella 217a:** 15 minuti e 7 secondi in tutto, 30 avvii falliti, mai «failed», poi
   ritorno automatico pulito alla versione e al database di prima.
   **Corretta nel codice (D-254, slice 258, 28/12/2026), da riprovare sulla VM:** nell'attesa della versione nuova dopo un aggiornamento si
   torna indietro appena systemd conta 3 riavvii da quando si aspetta (`NRestarts` meno il minimo visto), con il servizio
   «activating» (`SubState=auto-restart`) e senza processo: 92 secondi nello studio, con un'unità utente e `RestartSec=30s`. Mai se in quella
   risposta c'è un processo vivo, che potrebbe migrare il database. Il motivo nell'esito è «la versione nuova non resta in funzione: N riavvii in … secondi». Nel ritorno, nel
   torna-indietro e nel rientro si aspetta ancora fino a 15 minuti: lì non si toglie a una versione buona il tempo di riprendersi.
   **Restano:**
   - l'aiutante che decide è quello della versione installata: il primo aggiornamento verso questa versione aspetta ancora 15 minuti;
   - se `serve` uscisse senza errore, `Restart=on-failure` non lo riavvierebbe: servizio «inactive» e attesa di 15 minuti;
   - una versione che cade solo dopo qualche minuto a ogni avvio arriva a 3 riavvii tardi, o ai 15 minuti.
55. **Chiusa come gruppo (D-296, 30/12/2026): slice 269, 272, 276 e 280; le rinomine a metà sono la voce 102.**
   **Dopo un blackout in attesa o a metà ritorno nessun comando rimette database e versione (ricetta della 217,
   24/12/2026). Dedotto dal codice, da provare.** Al riavvio il giornale è «interrotta» e `serve` non parte. `giornale
   risolvi` toglie il blocco ma non rimette né `gestrip.db` né `current`: oggi lo fa un tecnico a mano. **Da risolvere prima
   del negozio** (coordinatore, 24/12/2026): una slice dopo la 217a.
   **Misurato nella 217a (27/12/2026), solo per il blackout durante la copia del pacchetto:** versione e database restano intatti, ma il
   giornale è «interrotta» e GestRip non parte finché qualcuno non dà `giornale risolvi`.
   **Misurati nella 217b (28/12/2026) anche i tagli in attesa e a metà ritorno:** come dedotto. In attesa: `current` sulla versione nuova, copia del
   database integra in `scambio-prima/`. Fra database rimesso e cambio di versione: `gestrip.db` già giusto, `current` ancora sulla nuova. In
   tutti e due GestRip resta fermo e un tecnico rimette a posto a mano, con i dati giusti.
   **Parere (28/12/2026), letto nel codice:** in quel caso solo potrebbe sbloccarsi da sé, se sono vere tutte insieme: aggiornamento
   interrotto con identificativo X, `current` sulla versione di partenza, nessuna copia `scambio-prima/X`, nessun `gestrip.db.dopo-X`,
   nessun esito X in stato.json, nessuna `richiesta.json`, aiutante fermo. stato.json da solo non basta: è uguale in tutti i tagli.
   Il torna-indietro resta escluso, e al titolare va lasciato un avviso. **Prima va chiusa la voce 56**; lo sblocco si decide dopo il resto
   della 217 (coordinatore, 28/12/2026).
   **Chiusi con la slice 269 (D-264, D-266) i casi in cui il database non è mai stato toccato** e quelli in cui l'esito era già scritto: GestRip riparte da
   solo. **Restano fermi** i tagli in attesa della versione nuova e a metà ritorno, torna-indietro o rientro.
   **Da fare con quei tagli (coordinatore, 28/12/2026; letto nel codice, c'era già prima della 269):** anche nel ritorno, nel torna-indietro e nel rientro il
   servizio si avvia pure se il cambio di `current` non è durevole. Dopo un blackout `current` può tornare all'altra versione, con il database usato da
   questa. A giornale interrotto si resta fermi (la 269 vuole `current` dove dice l'esito); a giornale già chiuso l'altra versione parte, e dopo un rientro è una versione vecchia sui dati della
   nuova, fermata solo se lo schema è più nuovo. **Proposta:** la stessa regola dell'andata, niente avvio senza cambio durevole, con un secondo
   tentativo di fsync e poi «fallita senza ritorno».
   **Chiuso con la slice 272 (D-269, 29/12/2026).** Restano fermi i blackout in attesa e a metà ritorno: parti B e C della D-269.
   **Parte C chiusa con la slice 280 (D-280):** dopo un blackout durante la prova della versione nuova l'aggiornamento si finisce da solo, o si torna indietro se la nuova non si era
   mai aperta. Restano fermi: la nuova che si era aperta e poi non risponde, le rinomine a metà, il rientro.
56. **Aiutante che riparte da solo dopo un blackout (ricetta della 217, 24/12/2026). Dedotto dal codice, da provare.** Se la
   corrente manca fra la scrittura di `richiesta.json` e la sua lettura, al riavvio la path unit vede ancora la richiesta e
   potrebbe avviare lo scambio con il giornale «interrotta»: circa 30 minuti a vuoto con il servizio fermo.
   **Chiusa la prima parte (D-247, slice 250, 28/12/2026):** anche una richiesta già letta poteva ricomparire dopo un blackout, perché
   la sua cancellazione non aveva l'fsync della cartella. Ora c'è, prima di toccare versioni, database e servizio; se fallisce il giro
   finisce con «fallito». La 217a non lo prova: prima del taglio la ricetta fa scrivere tutto su disco.
   **Chiusa anche la parte del comando (D-250, slice 253, 28/12/2026):** a tempo scaduto `aggiorna` e `torna-indietro` fanno l'fsync della
   cartella dopo aver tolto la richiesta.
   **Chiusa la pulizia delle temporanee non riuscita (D-251, slice 254, 28/12/2026):** il «fallito» di un torna-indietro porta il riferimento, quindi
   si può riprovare, e non copre più un «rientrato».
   **Chiusa la richiesta ripetuta (D-249, slice 255, 28/12/2026):** una richiesta con l'id dell'ultimo scambio registrato non si esegue più.
   **Chiusi con la slice 269 (D-266):** la richiesta letta quando il comando non aspetta più (resta una finestra di millisecondi prima della fermata), il
   blackout fra la scrittura della richiesta e la sua lettura, il «fallito» che copriva un «rientrato».
   **Restano aperti**, letti nel codice:
   - con `current` illeggibile un torna-indietro scrive ancora «fallito» senza l'aggiornamento di riferimento: non si può riprovare;
   - la richiesta ripetuta si riconosce solo dall'ultimo scambio registrato: se la corrente manca dopo l'fsync fallito e prima che «fallito»
     sia scritto, o se intanto se n'è registrato un altro, quella ricomparsa si esegue (slice 255).
57. **L'aiutante degli aggiornamenti non riesce a lanciare la versione nuova (217a, 24/12/2026). Misurato sulla VM di prova.**
   Dentro `gestrip-scambio.service` il lancio di `gestrip versione` come utente del servizio dà «operation not permitted»: ogni
   aggiornamento finisce «fallito» e GestRip resta sulla versione di prima. **Blocca gli aggiornamenti: da risolvere prima del
   negozio.** **Causa provata** (diagnosi C-109, 25/12/2026, ricevuta 217a): con `NoNewPrivileges` e almeno un altro vincolo
   dell'unità l'aiutante parte senza CAP_SETUID, quindi non può cambiare utente. **Meccanismo letto nel sorgente di systemd:** lo
   toglie systemd quando c'è `User=`, anche `root`, insieme a un vincolo seccomp. **Corretta nella
   slice 239 (D-239):** l'unità non ha più `User=` e tiene tutti i vincoli; provata in CI con systemd vero (259.9): con `User=root` il
   cambio d'utente fallisce, senza riesce. **Chiusa il 27/12/2026:** nella 217a rifatta sulla
   VM, con systemd vero, l'aggiornamento e il ritorno riescono.
58. **Gli aggiornamenti non portano le unità di systemd (slice 239, 26/12/2026). Letto nel codice.** `gestrip aggiorna` cambia solo la
   versione in `releases/`: un'unità corretta arriva a un PC già posato solo rilanciando `posa.sh` con la `deploy/` nuova. Oggi non ci
   sono PC in negozio con la posa; da decidere prima che ce ne siano.
59. **`posa.sh` interrotta fra la scrittura di un'unità e il `daemon-reload` (slice 239, 26/12/2026). Dedotto dal codice.** Rilanciata,
   trova il file già uguale e non ricarica: systemd tiene l'unità vecchia fino al prossimo ricaricamento o riavvio. **Corretta
   nella slice 241 (D-241):** per ogni unità già uguale la posa chiede a systemd `NeedDaemonReload`; se è «yes» ricarica, e se è
   `gestrip.service` attiva ridà l'avviso del riavvio. Provata con un systemctl finto, posa interrotta compresa; la prova della
   risposta di systemd vero (`TestNeedDaemonReloadConSystemdVero`) gira in CI. **Limiti:** systemd dice «yes» solo se il file è più
   recente di quello in memoria, quindi non se l'orologio è tornato indietro; e se la posa si rifiuta a metà delle unità (per
   esempio una è mascherata) la ricarica arriva solo al rilancio dopo aver sistemato quella.
60. **Importi che BERT legge ancora male (slice 240, D-240, 26/12/2026). Limiti tenuti uguali allo standalone.** La regola è `importi()`
   di `tools/bert-ner/servi.py`. Provati sulla regola: da 100.000 in su con il punto l'importo si spezza («150.000» → 150/000,
   «1.200.000» → 1/200), e così «1 200» con lo spazio; «80,20» detto come coppia diventa 80,20 euro; «18 euro e 50» resta 18/50. Visto negli esiti dello
   standalone (C-113, modello vero): «1.250,50 euro» esce 1250, senza avviso. La regola da sola dà 1250,50, quindi i centesimi si
   perdono prima, forse nel pezzo che BERT riconosce: causa non misurata, vuole il modello vero.
61. **Annuncio del ritiro di un aggiornamento che non si ritentava (slice 242, D-242, 26/12/2026).** Quando l'indice indica una
   versione più vecchia di quella pronta, la pronta è ritirata. Due difetti, misurati: se la riga d'audit `updates.withdrawn` non
   si scriveva, si perdeva per sempre; se il programma si fermava prima della pulizia, la cartella restava, `Riprendi` la ridava
   pronta e `gestrip notte` la poteva installare (`gestrip aggiorna` anche: letto nel codice, non provato). **Corretta nella slice 243 (D-243):** la cartella
   prende per prima cosa il nome `.ritirata-<versione>` (con fsync), si svuota e resta come segno finché la riga non è scritta;
   ogni controllo, anche con il server giù, e ogni avvio di `serve` finiscono i ritiri rimasti a metà. La riga resta una sola.
   **Limiti sull'installazione** (nei primi due una prenotazione già fatta resta valida, anche senza riavviare `serve`):
   - il ritiro non è ancora su disco: arresto fra la lettura dell'indice e la rinomina (pochi istanti), oppure blackout quando il
     fsync della cartella è fallito. La versione resta installabile fino al prossimo controllo riuscito;
   - falliscono sia la rinomina sia la cancellazione: la cartella resta e, dopo un riavvio, torna pronta;
   - arresto fra la rinomina e lo svuotamento, o svuotamento non riuscito: `.ritirata-<versione>` è ancora un pacchetto intero e
     `gestrip aggiorna` **con quel percorso scritto a mano** la installava (riprodotto con l'aiutante finto). `gestrip notte` no.
     **Corretta nella slice 244 (D-244):** `gestrip aggiorna` la rifiuta prima della verifica, comunque si scriva il percorso.
     **Limiti** (riprodotti in revisione): una copia o una rinomina fatta a mano non si riconosce e si installa, anche dentro i
     download; il percorso `.ritirata-…` scritto un istante prima che il ritiro lo crei; un collegamento nel percorso cambiato
     fra il controllo e l'installazione.

   Se `gestrip notte` sta già installando quando arriva il ritiro, il controllo trova la cartella occupata e l'installazione
   finisce. **Limiti sulla riga d'audit**, che in questi casi si può perdere (il ritiro vale lo stesso):
   - blackout subito dopo l'annuncio: il database non fa fsync a ogni scrittura (WAL, `synchronous=NORMAL`), quindi può sparire la
     riga insieme al segno (ragionato, non provato);
   - rinomina fallita: la riga si tenta una volta sola;
   - versione scaricata ma non in memoria (`Riprendi` aveva trovato la cartella occupata): si toglie senza riga, come già prima;
   - controllo spento (`aggiornamenti_indirizzo` vuoto) o ritorno a un programma più vecchio della 243: i segni si tolgono senza
     annuncio.

   La riga ritentata porta l'ora in cui si scrive, non quella del ritiro. Con un segno presente anche l'inizio del controllo e
   l'avvio aspettano il database, tenendo occupata la cartella dei download.
   Dalla slice 249 un test cade se il `Sync` della cartella sparisce; se si sposta prima della rinomina non se ne accorge nessuno.
62. **Le pagine trattano ancora la richiesta annullata come un guasto (slice 245, 27/12/2026).** Se il browser cambia pagina durante
   una lettura, resta una riga ERROR («pagina dell'artigiano non letta» e simili). **Chiusa per logo, icone e immagine della firma**
   (D-246, slice 248). **Chiusa per 131 letture delle pagine e dei PDF e per la
   ricerca con il QR** (D-253, slice 257). **Chiuse nella slice 263** (D-258) le letture rimaste
   fuori: documento di cortesia, cinque letture mute, conferma dell'email dal link, etichette, reinvio del lotto, pannello QR, avvisi
   Telegram, dettato e trascrizione. **Per una slice dopo:** ancora mute per un guasto vero la busta nuova ridisegnata dopo «Genera
   busta», lo stesso ridisegno in due punti di `dettato.go` e l'elenco degli account in `inviti.go`; nel documento di cortesia con una
   foto guasta manca la posizione della foto (un numero, mai il nome del file). **Resta in lista:** un annullamento che cade durante
   il commit può dare `sql.ErrTxDone`, che è ancora ERROR (raro, visto in `/audit`).
63. **Un modello configurato che non è nel catalogo ferma `serve` (slice 260, D-255, 28/12/2026). Da decidere PRIMA di riempire il
   catalogo dei modelli.** Oggi il catalogo è vuoto; quando avrà delle voci, un aggiornamento che ne toglie o ne rinomina una
   fermerebbe tutto il gestionale all'avvio, come faceva il programma dell'estrazione assente prima della 260.
64. **CHIUSA con la slice 292 (D-298).** Senza `apparecchio.conf` `serve` partiva con la configurazione vuota e nessun avviso: niente backup notturno,
   link senza indirizzo, e il testo dei dettati poteva tornare all'AI esterna. Ora sul PC del negozio si ferma con la pagina di blocco e riparte da
   solo quando il file torna; `posa.sh` non lo riscrive più quasi vuoto; `aggiorna`, `torna-indietro`, `notte` e i comandi dei link dicono che manca.
   Restano in lista la 100 e la 101.
65. **Ritorno a una versione precedente alla 260 con il programma dell'estrazione assente (revisione della 260, 28/12/2026).
   Da chiudere prima della seconda versione in negozio.** `gestrip torna-indietro` (e quello prenotato per la notte) lo autorizza,
   se quella versione ha il marcatore richiesto, ma poi la versione di prima rifiuta di partire senza quel programma: l'aiutante se ne accorge dopo lo scambio e deve rientrare
   nella versione attuale. Letto nel codice, non provato.
66. **Dopo un torna-indietro restano backup che la rotazione non toglie mai (217b, 28/12/2026). Visto sulla VM di prova e letto nel codice.**
   Il registro dei backup (`verifiche_backup`) sta nel database, quindi il ritorno lo riporta a com'era all'inizio dell'aggiornamento. Gli archivi
   fatti dopo restano senza riga, e `Ruota` cancella solo quelli che il registro conosce: resta sempre il backup fatto appena prima del
   ritorno, più quelli delle notti in mezzo ancora presenti (al massimo una decina a ritorno). Letto nel codice, vale anche per la copia
   remota. Nessun dato si perde, ma la chiavetta può riempirsi e allora il backup fallisce con l'allarme. È lo stesso limite del
   ripristino (slice 123, dubbio 1), ma il ritorno è più comune e finora non era in lista. **Deciso (D-265, D-268) e fatto con la
   slice 271 (29/12/2026; banco e CI da fare):** le righe mancanti si copiano dai database messi da parte in una tabella a parte che serve solo alla
   rotazione, e gli archivi si tolgono 90 giorni dopo il ritorno se percorso, byte e impronta combaciano. La rotazione parte solo
   dopo un backup riuscito, e così resta (coordinatore, 29/12/2026): con la chiavetta già piena nemmeno gli archivi scaduti si tolgono da soli, e il messaggio
   dice di mettere una chiavetta più grande (voce 67).
   **In lista, difetto di prima della 271:** la rotazione ordinaria toglie un archivio che il registro conosce per percorso e byte, senza ricalcolarne
   l'impronta. Se lo stesso percorso è stato riusato con gli stessi byte e un contenuto diverso, può togliere il file sbagliato. Il ripristino da un backup resta com'era: i suoi archivi senza riga non si toccano.
67. **La chiavetta dei backup può riempirsi e il titolare lo sa solo a backup fallito (misura della 271, 29/12/2026). Da fare prima di dare il
   programma ad altri negozi, dove il tecnico non c'è; non urgente.** Un archivio pesa quanto i dati (3,6 GB con 3.400 foto da 1 MiB e 34 MB di
   database: la cifratura non comprime). Senza ritorni a una versione precedente sulla chiavetta ce ne sono al massimo 12 insieme, 43 GB. Un ritorno
   ne lascia senza riga al massimo 11 (voce 66), che con la 271 restano 90 giorni, o di più se qualche notte il backup manca. I due
   massimi, e la tabella, valgono con le verifiche riuscite: un archivio con la verifica fallita resta in più.

   | Ritorni in 90 giorni | Archivi al massimo | 3,6 GB l'uno | 7 GB l'uno (foto raddoppiate) |
   |---|---|---|---|
   | nessuno | 12 | 43 GB | 84 GB |
   | 1, dopo 7 notti | 19 | 68 GB | 133 GB |
   | 1, dopo 30 notti o più | 23 | 83 GB | 161 GB |
   | 2, dopo 7 notti | 26 | 94 GB | 182 GB |
   | 3, dopo 14 notti | 36 | 130 GB | 252 GB |

   Con i 128 GB del manuale (capitolo 11) e i dati di oggi un ritorno solo non basta a riempirla; con 64 GB sì, e con le foto raddoppiate anche su 128.
   Una slice sola, in ordine di importanza per il titolare:
   - **avviso in anticipo** quando sulla chiavetta non ci stanno più due backup come l'ultimo: oggi suona solo l'allarme del backup già fallito;
   - **grandezza della chiavetta:** oggi il programma non la guarda. Va detta troppo piccola quando lo dicono i dati del negozio, non con un numero fisso;
   - **pulsante per il titolare** che libera il posto occupato dagli archivi di prima di un ritorno, senza chiamare il tecnico.

   **Chiavetta nuova senza tecnico.** Solo in lista.
   - **Fatto con la 230 (D-303, 31/12/2026):** il montaggio fisso, con `deploy/chiavetta.sh`. Una chiavetta nuova la prepara ancora il tecnico, dalla console:
     i punti qui sotto restano aperti.
   - Una chiavetta nuova in exFAT o ext4 si inserisce e si usa senza console e senza configurazione, ma non in silenzio: GestRip la mostra al titolare e
     chiede se usarla per i backup. Una chiavetta qualunque infilata nel PC non diventa mai da sola quella dei backup.
   - GestRip non formatta e non cancella niente di quello che c'è sopra. Se il formato non va bene lo dice in parole semplici.
   - Allora si aggiorna anche il messaggio della chiavetta piena (`codaDiPrima` in `internal/backup/dopo_ritorno.go`) e il capitolo 11 del manuale.
68. **CHIUSA con la 275 (D-273, C-133): valgono le frasi della pagina, non le proposte scritte qui sotto.** **L'informativa privacy dice «circa 5 settimane» anche per i backup di prima di un ritorno (revisione della 271, 29/12/2026). Aspetta una
   decisione di Stefano.** Perché: dopo un ritorno a una versione precedente quelle copie restano oltre le 5 settimane, e prima della 271
   restavano per sempre. Finché non risponde `internal/web/pagine/privacy.html` resta com'è. Due **proposte**, non testi approvati:
   - punto 2, dopo «in circa 5 settimane»: «Se torniamo a una versione precedente del programma, le copie fatte prima di quel momento possono
     restare più a lungo, di solito 3 o 4 mesi.»
   - punto 6: «di solito in circa 5 settimane».
69. **La copia remota spenta durante un backup già partito si fa lo stesso (revisione della 271, 29/12/2026). Difetto di prima, solo in lista.**
   La configurazione si legge all'inizio del giro: se il titolare la spegne o la cambia mentre il backup sulla chiavetta è ancora in corso, il caricamento e
   la rotazione 7 + 4 sul server partono con quella di prima, anche se la pagina ha appena detto che gli archivi sul server restano. Si perde al più
   quello che la rotazione avrebbe tolto comunque, per esempio il backup della notte sostituito da uno nuovo dello stesso giorno. La 271 allunga la finestra
   del tempo di una rilettura sulla chiavetta, solo quando c'è un archivio scaduto. Rimedio: rileggere la configurazione prima del caricamento e prima della
   rotazione remota, come fa già `TogliDiPrima`.
70. **CORRETTA con la 274 (`docs/slices/274-dati-in-movimento.md`; quello che resta è nelle voci 72 e 74).** **Un avvio esterno di GestRip nei secondi di un ritorno può far partire la versione sbagliata (revisione della 272, 29/12/2026). Difetto di
   prima della 272, da correggere come primo passo della parte B della D-269: prima di qualunque ripresa automatica e prima del negozio.** Fra il database di prima rimesso e l'esito «ritorno-in-corso» la versione nuova trova il giornale
   «in corso» e nessun esito, e per lei è un permesso: un `systemctl start` dato da root in quei secondi la fa partire sul database di prima, che può migrare. Nel
   rientro «rientro-in-corso» autorizza l'attuale prima che il cambio di versione sia confermato; lì dalla 272 l'aiutante, se si ferma, ferma di nuovo il servizio. Serve uno
   stato di passaggio, scritto prima di spostare i dati, che non autorizzi nessuna versione. Minore, nello stesso punto: dopo un rientro con il cambio incerto la console
   aggiunge che il database è nella cartella messa da parte, mentre è già tornato al suo posto.
   **Senza una persona alla tastiera (letto, non provato, 29/12/2026): uno solo può farlo, `needrestart`.** Dopo un aggiornamento di Ubuntu cerca i processi che usano librerie
   vecchie e dà `systemctl restart` alla loro unità, che avvia anche un servizio fermo. Il programma è statico e non lo riguarda, ma il motore locale (`llama-server`) gira dentro
   `gestrip.service` e può usare librerie di sistema. Deve però aver visto il motore acceso e dare il riavvio proprio fra il database rimesso e «ritorno-in-corso» (rinomine e
   fsync), durante un aggiornamento di GestRip che sta fallendo. Che cosa succede: la versione nuova può migrare il database di prima, che non ha altre copie in `scambio-prima`;
   poi l'aiutante trova il binario sbagliato, la ferma e scrive «fallito». Nel torna-indietro non succede: senza esito nessuna delle due versioni ha il permesso.
   **Non possono:** `Restart=` (uno `stop` lo annulla), il timer e `gestrip notte` (non avviano il servizio), `gestrip-scambio.path` (avvia solo l'aiutante), le dipendenze fra unità
   (non ce ne sono), `posa.sh` (suggerisce il comando), un riavvio del PC (il giornale diventa «interrotta» e nessuna versione parte).
71. **CORRETTA con la 276 (`docs/slices/276-finire-un-ritorno.md`).** **La console e la pagina dicono «già ripartito» prima che GestRip sia ripartito (revisione della 274, 29/12/2026).
   Difetto di prima, da correggere con la B2, che tocca gli stessi testi.** L'aiutante scrive «fallito-prima» e solo dopo
   chiede l'avvio del servizio. `gestrip aggiorna` e `torna-indietro` possono leggere l'esito in mezzo e dire «L'aiutante
   l'ha già riavviato»; la pagina degli aggiornamenti dice «GestRip è ripartito com'era». Se l'aiutante muore fra le due
   cose, o l'avvio non riesce, non è vero.
72. **Chiusa con la slice 283 (D-285).** **Un avvio esterno durante il cambio verso la versione nuova poteva farla partire prima del tempo (revisione della 274,
   29/12/2026).** Nello scambio iniziale, fra la rinomina di `current` e il suo fsync, la nuova passava il giornale se qualcuno avviava
   il servizio in quell'istante, e poteva migrare il database. Se poi l'fsync falliva, l'aiutante rimetteva `current` sulla
   vecchia dando per scontato che la nuova non fosse mai partita. Lo stesso con un blackout in quell'istante, che riportava `current` alla vecchia. Adesso
   «cambio-in-corso» ferma tutte e due le versioni finché il cambio non è durevole, e «prova-in-corso» lascia partire solo la nuova.
73. **CHIUSA nel codice con la slice 289a (D-292).** **Con `stato.json` dell'aiutante rotto per sempre gli aggiornamenti restano rifiutati e non c'è un'uscita (slice 274, 29/12/2026). Da
   chiudere prima del negozio.** Dalla 274 uno stato che non si legge ferma aggiornamento e torna-indietro (D-271): GestRip funziona, ma non si
   aggiorna più. Il messaggio dice quale file è, che serve il tecnico e di non cancellarlo. Spostarlo da parte oggi farebbe perdere:
   «dati-in-movimento» (resta solo il giornale, che in una cartella ripristinata può mancare); il confronto con l'ultimo id, quindi una richiesta
   ricomparsa si eseguirebbe; il segno «versione corrente incerta» che guarda la ripresa; la protezione dei dati messi da parte, dal primo stato
   nuovo in poi (restano i 90 giorni e l'avviso); il torna-indietro, che si rifiuta. Il massimo installato si ricava da `releases/`, salvo versioni
   tolte a mano. Serve un'uscita che non perda questi controlli.
   **Fatto con la 289b (D-291), 30/12/2026:** i comandi di sistema della procedura dopo un ripristino (`deploy/README.md`), nei due rami «dati in movimento» e
   «database rovinato», girano in CI con systemd vero (`TestProceduraConSystemdVero`).
   **Fatto con la 289a (D-292):** `gestrip ricostruisci-stato`, da root e a servizi fermi, mette da parte lo stato rovinato e ne scrive uno nuovo. Si perde il
   torna-indietro fino al prossimo aggiornamento riuscito. Se il giornale non dice com'è finita l'ultima operazione, il comando lo scrive prima della conferma. **Resta, prima del negozio:** un
   giro a mano su una macchina di prova con volume cifrato, spegnimento vero e chiave scritta sul terminale.
74. **Chiusa con la slice 283 (D-285).** **Un avvio esterno in ritardo poteva superare il controllo dopo la chiusura del giornale (revisione della 274, 29/12/2026).** Nel ritorno automatico la versione nuova, avviata da fuori
   dopo la seconda fermata, può restare sospesa prima di leggere il giornale. Se intanto un segnale interrompe il controllo della versione di prima,
   l'aiutante scriveva «fallito» e lasciava il servizio avviato; il comando trova `current` sulla partenza e chiude «fallita con ritorno». Quando la nuova
   riprende trova il giornale chiuso: `versioneFuoriPosto` confrontava la versione con `current` solo con un'operazione senza esito, quindi poteva aprire e
   migrare il database di prima. Molto raro: servono un avvio da fuori, un processo in ritardo e un segnale. Riprodotto in parte (la nuova a giornale chiuso); la sospensione no.
   Adesso sul database della macchina il programma si confronta sempre con `current`, anche a giornale chiuso, e nel ramo interrotto
   il servizio si ferma.
75. **Chiusa con la slice 283 (D-285).** **`conferma-ripristino` poteva aprire il database mentre l'aiutante lo spostava (elenco della 274, 29/12/2026).** Prendeva solo il lucchetto
   delle operazioni e non guardava il giornale (`conferma_ripristino.go`). Con il comando di un aggiornamento ucciso e l'aiutante ancora al lavoro il
   lucchetto è libero: può aprire il database che si sta spostando, o crearne uno vuoto al suo posto. Gli altri comandi della console guardano anche
   giornale e richiesta (`guardiaConsole`). La copia per il ritorno (`copia_ritorno.go`, comando interno) lanciata a mano non la fermava niente.
   Adesso `conferma-ripristino` ha la stessa guardia, e la copia parte solo dentro il suo aggiornamento. Riprodotto con le prove, prima della correzione.
76. **Chiusa con la slice 283 (D-285).** **`giornale risolvi` non controllava se l'aiutante stava ancora lavorando (elenco della 274, 29/12/2026).** Se il comando è stato ucciso
   e il tecnico risolve a mano proprio mentre l'aiutante sposta i dati, il giornale non ferma più: passano i comandi della console e, dalla 274, anche
   `aggiorna`, che riconosce l'operazione come risolta. Adesso, nella cartella della macchina, rifiuta se l'aiutante tiene il lucchetto
   dell'aggiornamento o se systemd dice che sta lavorando. Riprodotto con una prova, prima della correzione.
77. **Un riavvio ordinato del PC durante il controllo di una versione voleva il tecnico, un blackout nello stesso punto no (lettura della 276, 29/12/2026). Chiusa con
   la slice 281.** Se il PC si sta spegnendo l'aiutante non scrive l'esito e non avvia niente, nel ritorno automatico, nel torna-indietro e nella prova della versione nuova: alla
   riaccensione si finisce come dopo un blackout. Resta com'era il rientro, che non si riprende da solo. Provato con systemd in un contenitore, non su un PC che si spegne davvero.
78. **CHIUSA con la slice 287 (D-289).** `deploy/posa.sh` diceva «active» anche con GestRip fermo sulla pagina di blocco. Adesso chiede `/healthz` per al più 60 secondi e dice se GestRip lavora.
79. **CHIUSA con la slice 287 (D-289).** Tabella tagliata sul telefono in «Torna alla versione di prima»: a 390 pixel si vede tutta, con l'intestazione «Prima» e margini più stretti; sotto
   scorre dentro il riquadro.
80. **Dopo un blackout potevano mancare le ultime operazioni già confermate (letto nel codice con la slice 280, 29/12/2026). Chiusa con la slice 282 (D-281, D-284).** Il database usava
   WAL con `synchronous=NORMAL`: restava coerente, ma le ultime transazioni potevano non essere ancora sul disco. Adesso `FULL` per ogni scrittura. Misura e limiti in
   `docs/slices/282-scritture-durevoli.md`.
81. **CHIUSA con la slice 288 (D-290).** Che cosa fare con un database rovinato dopo un blackout: GestRip lo controlla a ogni avvio e prima di ogni backup. Rovinato, o di zero byte in un negozio
   che ha già lavorato, non ci lavora e mostra la pagina «GestRip è fermo»; il backup non si fa e quelli vecchi restano.
82. **CHIUSA con la slice 287 (D-289).** Undici figure del manuale diverse dalle pagine: cinque rifatte (`04-stampanti`, `09-storico-lotto`, `12-impostazioni-cestino`, `12-impostazioni-foto`,
   `14-utenti`), sei lasciate perché cambiavano solo per il nome dell'istanza di prova, il fotogramma della fotocamera finta, o niente a occhio. La data doppia della 09 veniva dallo script.
83. **Due nomi di file non resi durevoli in modo esplicito (letto nel codice con la slice 282, 29/12/2026). Bassa.** Alla prima foto in assoluto `SalvaConLucchetto` (`internal/media`) crea la
   cartella `media` senza fsync della cartella sopra; `backupPrima` (`internal/db/migra.go`) non fa fsync della cartella dopo la copia `.prima-di-…`. Il contenuto dei file è sincronizzato,
   il loro nome no: dopo un blackout in quell'istante la cartella o la copia potrebbe mancare. Non provato.
84. **CHIUSA con la slice 286 (D-288).** Torna-indietro con il comando morto e un segnale durante il controllo della versione di prima: l'aiutante scriveva «fallito», il giornale restava
   interrotto e il negozio restava fermo anche dopo un riavvio. Riprodotto. Adesso resta «ritorno-in-corso», il servizio si riaccende e la ripresa finisce il torna-indietro.
85. **L'aiutante lanciato a mano da root non si vede (revisione della 283, 30/12/2026). Bassa.** `giornale risolvi` chiede a systemd se `gestrip-scambio.service` lavora: un `gestrip scambio`
   lanciato da un terminale non risulta. Fuori dall'uso previsto.
86. **Altri comandi della console guardano il database prima della guardia (letto con la slice 283, 30/12/2026). Bassa.** `conferma-ripristino` adesso controlla prima giornale e richiesta; gli
   altri controllano prima che il database ci sia, e mentre l'aiutante lo sposta danno il messaggio sbagliato. Non toccano dati.
   **La parte di `-db` è chiusa con la slice 284 (D-286):** il percorso diventa assoluto e ripulito una volta sola, alla lettura degli argomenti. Prima `serve` lanciato a mano poteva aprire
   un database guardando il giornale di un'altra cartella («gestrip.db/.» con il database che manca; un relativo con «..» da una cartella raggiunta con un collegamento).
87. **CHIUSA con la slice 285 (D-287).** Un `gestrip serve` lanciato a mano teneva o apriva il database durante un aggiornamento: riprodotto, con l'aggiornamento «riuscito» e il vecchio
   `serve` ancora sul database, e con le sue scritture perse dopo un ritorno. Adesso `serve` tiene un lucchetto finché vive e l'aiutante lo controlla prima di toccare `current` e i dati.
   Resta fuori il primo aggiornamento che parte da una versione di prima della 285.
88. **Torna-indietro interrotto da un blackout, e la versione di prima non risponde: serve il tecnico (letto nel codice con la slice 285, 30/12/2026). Da decidere dopo la 84 se va prima del
   negozio.** Senza blackout l'aiutante rientra da solo nella versione di adesso; la ripresa (`finisciIlRitorno`) no, e scrive «fallito». Sono due guasti insieme. Non riprodotto.
89. **Rientro interrotto da un segnale, con il comando già morto: serve il tecnico (riprodotto con una sonda nella slice 286, 30/12/2026). Da decidere se va prima del negozio.** La versione
   di prima non risponde, l'aiutante sta rimettendo quella di adesso e arriva un segnale, durante la fermata o durante il controllo. Il database e `current` sono già quelli di adesso, ma l'esito è
   «fallito»: la ripresa lo rifiuta e resta la pagina di blocco. Sono tre cose insieme: versione di prima che non risponde, segnale senza spegnimento del PC, comando morto. La correzione della 84
   qui non basta, perché nessuna ripresa finisce un rientro. Si guarda insieme alla 88, dopo la 81: un perimetro solo, in sola lettura (coordinatore, 30/12/2026).
90. **Un file in più accanto alla copia del database ferma la ripresa del torna-indietro (revisione della 286, 30/12/2026). Solo letto, c'era già.** Comando e aiutante accettano la copia in
   `scambio-prima/<id>/` anche se nella cartella c'è altro (un `-shm` rimasto, una nota); `quadroRimesso` invece la vuole vuota. Dopo un blackout o un segnale la ripresa rifiuta e serve il
   tecnico. Non si conosce un modo normale in cui quel file nasca. Provato il 30/12/2026: con un file in più il giro intero finisce bene, la ripresa rifiuta.
   **Deciso (D-293), dopo il passaggio al negozio:** la ripresa guarda solo `gestrip.db`, `-wal` e `-journal`; un `-shm` o una nota non contano. Rifiutare prima di spostare i dati, come
   si proponeva qui, toglierebbe un torna-indietro che oggi riesce.
91. **Dopo una ripresa l'esito non dice più quante voci dei media sono state saltate (revisione della 286, 30/12/2026). Bassa, solo letto, c'era già.** `finisciIlRitorno` riscrive il
   messaggio e tiene solo la nota sul disco. L'elenco resta nel giornale di systemd.
92. **CHIUSA con la slice 291 (D-293).** L'aiutante smette di aspettare appena è sicuro che il comando è morto e che c'è
   solo la pagina di blocco, e la ripresa finisce il lavoro. Resta al tecnico il caso con anche la versione nuova guasta (D-280). Com'era: se il
   comando (`gestrip aggiorna`, `torna-indietro` o `notte`) muore dopo che l'aiutante ha cominciato lo scambio e prima che la versione nuova sia partita, il giornale risulta «interrotta» e `serve` mostra la pagina di blocco. L'aiutante vede la
   salute a 503, aspetta 15 minuti, torna indietro, ne aspetta altri 15 (anche la versione di prima mostra la pagina) e scrive «fallito», che la ripresa rifiuta. In un `torna-indietro` prova prima la versione di prima e poi rientra nell'attuale. Se il comando muore prima, l'aiutante non tocca il servizio. Provato con tempi corti,
   non sui 30 minuti veri. Si guarda nel perimetro unico con 88, 89 e 90. Come può morire il comando dopo la richiesta:
   - *letto nel codice e nelle unità:* un SIGTERM lo ferma (Ctrl+C e la chiusura del terminale no: da lì SIGINT e SIGHUP sono ignorati, `aggiorna.go`), quindi per esempio `systemctl stop` su
     `gestrip-notte.service`; i suoi tempi massimi no, perché l'attesa (110 minuti) e l'unità (300) sono più lunghi dell'aiutante (105);
   - *ragionato, non provato:* il kernel che lo ferma per memoria finita (`gestrip-notte.service` non ha limiti suoi, ma tutto il PC può restare senza), un `kill -9`, un panico del programma,
     una sessione SSH che systemd chiude uccidendone i processi (`KillUserProcesses=yes`, di solito spento). Un blackout ferma anche l'aiutante: è il caso già coperto dalla ripresa.
93. **CHIUSA con la slice 290 (D-293).** Se `gestrip.db` mancava, senza foto GestRip ripartiva da nuovo e vuoto; con le foto non partiva, senza pagina, e consigliava di togliere «i resti», cioè le foto. Adesso,
   dove il negozio ha già lavorato, c'è la pagina di blocco. Se il file sparisce **mentre `serve` lavora** (provato): il backup fallisce, nessun archivio nuovo, quelli vecchi restano. Prima però una scrittura
   interrotta faceva rinascere un file vuoto, che al riavvio sarebbe passato per buono: chiuso. Restano: il motivo del backup fallito nello storico è tecnico («dimensione del database: stat …»), e quello che si scrive
   dopo la sparizione si perde alla fermata di `serve`.
94. **`gestrip torna-indietro` non serve con il database rovinato (slice 288, 30/12/2026). Slice a parte, senza posto.** Prima vuole un backup verificato, che con il database rovinato si rifiuta: «niente
   cambiato» (di zero byte: si ferma ancora prima, senza aprirlo). La copia controllata di prima dell'aggiornamento resta in `scambio-prima/<id>/`, ma nessun comando la usa in questo caso. La strada resta il ripristino da un backup
   (`deploy/README.md`).
95. **Orologio del PC tornato indietro: nello storico dei backup una riga può comparire nel posto sbagliato (revisione della 288, 30/12/2026). Bassa, solo letto.** Riguarda solo il tentativo
   fermato dal database rovinato e tenuto in memoria perché la sua riga non si è scritta: si mette in ordine per ora, le altre per numero.
96. **Con `stato.json` dell'aiutante sparito gli aggiornamenti non si fermano (revisione della 289a, 30/12/2026). Solo letto, era così da prima.** `aggiorna.LeggiStato` dà «mai
   aggiornato» senza errore, e comando e aiutante vanno avanti: si perde un eventuale «dati-in-movimento» e il massimo mai installato, salvo quello che c'è in `releases/`. Se è solo
   rovinato invece si rifiutano. Tracce per accorgersene: il registro dell'aiutante (`ultima-richiesta.json`, di root: la più affidabile), un `stato.json.rovinato-*` accanto, un
   aggiornamento o un torna-indietro nel giornale o nel suo storico (li scrive l'utente del servizio, e in una cartella ripristinata possono mancare). Su una macchina appena posata non c'è
   nessuna delle tre. Sono le stesse che guarda `gestrip ricostruisci-stato`. Per ora `deploy/README.md` dice di ricostruirlo prima di aggiornare.
97. **CHIUSA senza codice con la slice 290 (D-293): `deploy/README.md` dice di copiarli altrove prima di risolvere.** **I dati messi da parte e ricordati da un «fallito» perdono la protezione al tentativo di aggiornamento dopo (revisione della 289a, 30/12/2026). Solo letto, era così da prima.** La
   pulizia tiene fuori dai 90 giorni solo i `dati_nuovi` dell'ultimo scambio: un tentativo nuovo, anche fallito subito, scrive il suo esito senza. Da lì valgono i 90 giorni dalla data nel
   nome, con almeno 14 giorni di avviso al titolare. `gestrip ricostruisci-stato` lo dice prima della conferma.
98. **Aiutante fermato mentre aspetta la versione nuova, con il comando morto: scrive ancora «fallito» (revisione della 291, 30/12/2026). Media, dopo il negozio. Solo letto, era così da prima.**
   Se il comando è morto e arriva un SIGTERM all'aiutante (non lo spegnimento del PC) prima che si accorga della pagina di blocco, `interrotto` avvia `current` e scrive «fallito», che la ripresa
   rifiuta: serve chi interviene. Prima della 291 la finestra durava 15 minuti, adesso pochi secondi. Nel ritorno e nel torna-indietro c'è già `lasciaAllaRipresa` (283, 286).
99. **Pacchetto rifiutato e chiavetta notturna configurata in un altro posto, insieme: la prenotazione non decade (revisione della 266, 30/12/2026). Bassa. Solo letto, era così da prima.**
   `notte` controlla che `backup_chiavetta` sia quella dell'unità prima di guardare il pacchetto, e quel rifiuto rimanda alla notte dopo. Finché la riga è sbagliata
   il pacchetto non si guarda; sistemata quella, la prenotazione decade con il suo motivo. Vale per ogni pacchetto rifiutato, non solo per quello della 266. Niente viene toccato.
100. **`apparecchio.conf` non è dentro i backup (slice 292, 30/12/2026).** Se si perde il disco si riscrive a mano: la ricetta è in `deploy/README.md`,
   «Se manca il file di configurazione». Da decidere se metterne una copia accanto ai backup: è una proprietà della macchina, e su un'altra non deve valere da sola.
101. **`apparecchio.conf` che c'è ma ha perso delle righe (slice 292, 30/12/2026).** Per GestRip è una configurazione valida: senza le righe dell'AI del negozio il
   testo dei dettati può andare all'AI esterna, se il titolare ne ha confermata una. Della chiavetta che manca avvisa già la pagina dei backup.
102. **Blackout a metà delle rinomine del database, nel ritorno automatico o nel torna-indietro (staccata dalla 55 con la D-296, 30/12/2026). Alta; prima di altri negozi, non prima del
   primo; insieme a 88 e 89. Solo letto.** I file del database (`gestrip.db`, `-wal`, `-journal`) possono restare divisi fra la cartella dei dati e quella dei messi da parte. GestRip
   resta fermo con la pagina di blocco e i dati sono tutti su disco, ma li rimette a posto un tecnico. Il database non va mai aperto finché accanto c'è il `-wal` dell'altra versione.
103. **Manca uno strumento per decifrare il database dello standalone (OPS-29, 31/12/2026).** La guida del passaggio dice che serve una persona esperta. Lo script c'è solo
   dentro il banco (`tools/banco/catena.go`, `decifraStandalone`). **Chiusa (D-301, 31/12/2026):**
   nessuno strumento nel programma. Per il primo passaggio lo script si prepara e si prova a parte. Si riapre se un altro negozio che usa lo standalone vuole passare al Go.
104. **Archivio intero ma non registrato dopo uno spegnimento (letto nella 230, 31/12/2026). Bassa. Solo letto.** Se il PC si spegne fra la rinomina
   dell'archivio sulla chiavetta e la sua riga nel registro, l'archivio è buono ma non conta come backup, e la rotazione non lo toglie: occupa posto finché
   qualcuno non lo cancella a mano. Nessun rischio per i dati. Rimedio possibile: al giro dopo verificarlo e registrarlo, o proporre di toglierlo (con la 67).
105. **Fascia della demo e zoom al 400% (revisione della 295, 31/12/2026). Bassa. Solo letto nel CSS, non provato.** Nel modo demo la fascia in alto resta fissa mentre si
   scorre: con lo zoom al 400% può coprire il pulsante o il campo attivo per chi si muove con la tastiera. C'era già e vale per tutte le pagine della demo; il programma del negozio non ha
   la fascia. Non corretta. Rimedio possibile: `scroll-padding-top` pari all'altezza della fascia, dopo averlo provato.
106. **Prova instabile del banco: scenario browser `whatsapp` da PC (primo giro del banco di 295 e 296, 31/12/2026).** Caduto una volta sul Go, nella fase «invio»: l'apertura di
   `/repairs/25` interrotta da un'altra navigazione verso `/?stato=in_lavorazione`. **Ipotesi, letta nel codice e non riprodotta:** `inviaPopup` (`tools/banco/browser/banco.mjs`) aspetta il percorso `/`, ma
   lo scenario da PC è già su `/?stato=in_lavorazione`; l'attesa finisce subito, e la scheda si può aprire mentre `app.js` ricarica ancora la lista. Il banco non è stato corretto. Log in
   `to-be-deleted-after-use/slice-296/banco/giro-1-rosso/esegui.log`. Rimedio possibile: aspettare la ricarica vera, non il solo percorso.

## Note per lo standalone

1. **Impronte salvate come TEXT (slice 024, D-42).** Verificato dalla sessione dello standalone il
   31/10/2026: oltre a `historical_documents.sha256` anche `sale_photos.sha256` e
   `sale_revision_photos.sha256`. Domanda di allora: Lo standalone confronta o
   cerca mai `historical_documents.sha256` (controllo d'integrità, deduplica, pulizia dei file)? Se
   sì, con il valore salvato come TEXT quel confronto con un BLOB fallisce già oggi in produzione
   per ogni PDF storico arrivato da Flask. Da verificare dalla sessione dello standalone (Stefano,
   31/10/2026); il Go non ne dipende.

2. **Tipo servito per una foto che non si riconosce (slice 037, D-47).** Senza urgenza (Stefano,
   01/11/2026). La rotta delle foto del personale, se i byte non sono un'immagine riconosciuta,
   ripiega sul `tipo_mime` della riga qualunque sia: una riga con `text/html` (database manomesso,
   import strano) verrebbe servita come HTML sull'origine interna. Il Go ripiega solo su `image/*`,
   altrimenti `application/octet-stream`. Oggi non succede: nessuna scrittura mette un tipo così.

3. **Scrittura del file temporaneo senza controllo (slice 039, D-50).** Senza urgenza (Stefano,
   02/11/2026). In `RepairPhotoUploadController` l'esito di `IO.binwrite` non si guarda: con il disco
   pieno il file resta troncato e il caricamento finisce come «Foto rifiutata.» (422), come se la
   foto fosse sbagliata. Il Go risponde 500 «Foto non salvata.».

4. **500 «database is locked» sulle miniature mentre si caricano foto (slice 040a).** Misurato sul
   banco con i dati sintetici, immagine `fab-220`. `RepairPhotoController.show/2`
   (`repair_photo_controller.ex:15`) scrive la riga d'audit della lettura in un `BEGIN IMMEDIATE`:
   se la scheda chiede insieme diverse miniature mentre nella stessa busta si caricano foto, le
   richieste aspettano i 5 s del busy timeout e rispondono 500 (`Exqlite.Error database is locked`),
   e la miniatura resta rotta. Su 5 giri completi del banco è successo in 1; ripetendo lo scenario
   sulla stessa istanza, su quasi tutte le miniature delle buste coinvolte. Il Go, con le stesse
   azioni, non ha mai risposto 4xx o 5xx. Non tocca la sicurezza; nel banco il campo è solo sul Go
   (`solo_go`). Da passare alla sessione dello standalone.

5. **500 su un id di busta oltre i 64 bit (slice 042).** Misurato sul banco, immagine `fab-220`:
   `GET /repairs/9223372036854775808/receipt.pdf` (e `99999999999999999999`) risponde 500
   «Internal Server Error», mentre `9223372036854775807` risponde 404. Causa probabile (letta, non
   misurata): l'id diventa un intero che SQLite non sa confrontare. Non tocca la sicurezza: è solo un
   errore del server al posto del 404. Da passare alla sessione dello standalone (domanda 21, decisa:
   nel Go 404, D-56).

6. **QR dell'etichetta busta trasposto (slice 043).** Misurato sui PDF di `fab-220`
   (`/repairs/:id/label.pdf`): il QR è lo specchio sulla diagonale della matrice giusta (versione 1,
   livello M, maschera 0): differisce in 2 moduli dalla trasposta e in 104-168 da ogni rotazione
   diritta. Causa probabile (ragionata, non
   misurata): righe e colonne scambiate nel disegno dell'SVG. Non tocca la sicurezza. Da passare
   alla sessione dello standalone (domanda 23, decisa: D-52). Senza urgenza (Stefano, 03/11/2026).
7. **Foto JPEG «Ultra HDR» rifiutate (produzione, 03/11/2026). Risolta dallo standalone con la
   slice 222** (`9a40f1f`, immagine `fab-222`, pacchetto 2026.11.03-1). Una foto di un Oppo Find X9
   Ultra (Android) era stata rifiutata con «Foto rifiutata.» (422): il JPEG ha un APP2 MPF e una
   gain map `hdrgm` (due immagini), Pillow 9.4 lo apre come MPO con `n_frames` 2 e
   `normalize_image.py` rifiutava i file con più fotogrammi. La 222 usa il fotogramma 0 (la foto
   principale) e rifiuta ancora PNG e WebP animati. Il Go si è allineato nella mini-slice 045b
   (D-65, `docs/studio-heic.md` sezione 0). Gli HEIC danno ancora 415 «Formato non supportato.»
   (resto dello studio).

8. **500 «Database busy» all'apertura di una scheda (banco s087a, 16/11/2026, slice 087).** Misurato sul banco con i
   dati sintetici, vista telefono, scenario `sollecito-artigiano`, fase «fine»: `GET /repairs/71` (02:48:13) risponde 500
   dopo 5017 ms, cioè il busy timeout di 5 s: `Exqlite.Error Database busy` sull'INSERT in `audit_events` nel `mount/3`
   di `RepairLive` (`repair_live.ex:50`), mentre il mount LiveView di `/audit` (aperto 100 ms prima, nel conto delle righe
   del registro) non era ancora finito. Una volta sola in quel giro (le due aperture di `/repairs/71` di pochi secondi
   prima erano andate bene, e lo stesso scenario sulla vista PC); il Go, con gli stessi passi, non ha risposto 5xx. Chi
   teneva la scrittura non si vede dal log (nessuna traccia delle query). È dello stesso tipo della nota 4. Non tocca la
   sicurezza. Da passare alla sessione dello standalone, solo in lista.
   **Di nuovo nel banco s089a (16/11/2026, slice 089):** vista PC, scenario `whatsapp`, fase «registro»: il sesto `GET /audit`
   di fila (05:44:25, il conto delle righe prima dell'invio) risponde 500 dopo 5020 ms con `Exqlite.Error database is
   locked` su `BEGIN IMMEDIATE TRANSACTION` in `AuditLive.handle_params/3` (`audit_live.ex:13`), mentre le cinque aperture
   di `/audit` dei 400 ms prima erano andate bene; poi lo scenario va in timeout. Nessuno scenario della 089 in corso (le
   pagine dei lotti di quella vista erano finite alle 05:38). Il Go, con gli stessi passi, non ha risposto 5xx.
   **Terza volta nel banco s089f (17/11/2026, giro finale della 089):** vista telefono, scenario `storico-correzioni`,
   fase «fine»: `GET /repairs/82` (10:54:58) risponde 500 dopo 5018 ms con `Exqlite.Error Database busy`; poi lo scenario
   va in timeout (30 s su `locator.waitFor`). Il Go, con gli stessi passi, non ha risposto 5xx. Il giro identico s089g
   subito dopo (11:08-11:30) è verde.
   **Quarta volta nel banco s091a (17/11/2026, primo giro della 091):** vista PC, scenario `testi-invii`, fase «inizio»:
   `GET /audit` (14:24:38) risponde 500 dopo 5015 ms con `Exqlite.Error database is locked` su `BEGIN IMMEDIATE
   TRANSACTION` in `AuditLive.handle_params/3` (`audit_live.ex:13`); poi lo scenario va in timeout (30 s su
   `locator.innerText`): 1 errore e 57 differenze inattese, tutte dello standalone in quello scenario. Il Go non ha
   risposto 5xx. Il giro identico s091b subito dopo è verde.
   **Quinta volta nel banco s094a (18/11/2026, primo giro della 094):** vista telefono, scenario `whatsapp`, fase
   «risposta»: lo standalone risponde «500 GET /» con `Exqlite.Error Database busy` (08:19:32), poi lo scenario va in
   timeout (30 s su `locator.waitFor`): 1 errore e 52 differenze inattese, tutte dello standalone in quello scenario. Il
   Go non ha risposto 5xx. **Ipotesi da verificare (coordinatore, 18/11/2026):** lo scheduler dei job dello standalone è
   acceso durante il giro (nessun canale: scrive righe «Saltato» e audit) e la sua scrittura può tenere il database
   mentre una pagina scrive l'audit; da confrontare l'ora delle comparse con i giri dello scheduler. Il banco non cambia
   nella 094.
   **Sesta e settima volta nel banco s097b (18/11/2026, primo giro della 097b):** vista telefono, scenario
   `sessioni-rientro`, fase «fine» («500 GET /repairs/81») e scenario `whatsapp`, fase «registro» («500 GET /audit»);
   nel log dello standalone `Database busy` (12:56:42) e `database is locked` (13:00:02); 2 errori e 8 inattese, tutte
   dello standalone. Il Go non ha risposto 5xx. Giro identico s097c con l'ok del coordinatore.
   **Ottava e nona volta nel banco s098a (19/11/2026, primo giro della 098):** vista telefono, scenario
   `storico-correzioni`, fase «fine» (`TimeoutError`, «500 GET /repairs/88» dopo 5018 ms) e scenario `testi-invii`, fase
   «inizio» (`TimeoutError`, «500 GET /audit»); nel log dello standalone `Database busy` (01:46:56) e `database is
   locked` (01:49:44); 2 errori e 40 inattese, tutte dello standalone. HTTP verde. Il Go non ha risposto 5xx. Giro
   identico s098b con l'ok del coordinatore (una sola ripetizione per la nota 8): verde.
   **Slice 100 (19/11/2026): l'ipotesi dello scheduler non regge.** Lo scheduler dello standalone scrive solo dopo
   l'ora del lavoro (09:00 i ritardi, 10:00 i solleciti, ora di Roma) e al massimo 3 tentativi al giorno, ma 4 comparse
   su 9 cadono prima delle 09:00 italiane (le ore del log sono UTC): s087a 02:48, s089a 05:44, s098a 01:46 e 01:49 del
   log. Dal banco della 100 i tre lavori sono comunque spenti nei dati dello standalone (passo `lavori` di `banco su`,
   `Settings.put` a «0»): serve a togliere le righe «Saltato» e l'audit che dipendono dall'ora del giro, non è il
   rimedio. Restano attivi `Outgoing.Dispatcher` (30 s), `MediaCleanup` (60 s) e `TelegramPoller`. **Ipotesi nuova,
   solo ragionata:** `default_transaction_mode: :immediate` in `config/runtime.exs:187` dello standalone: anche una
   transazione di sola lettura (`AuditLive.handle_params`, il mount di `RepairLive`) prende il blocco di scrittura e,
   con un'altra scrittura in corso, aspetta il busy timeout di 5 s. **Prova proposta (coordinatore, non ancora fatta):**
   contare le comparse in giri con lo standalone in modalità `deferred`, solo nel banco, mai come modifica dello
   standalone usato per il confronto. Giro s100a: verde, nessuna comparsa.
   **Decima volta nel banco s101b (19/11/2026, secondo giro della 101), la prima con i lavori dello standalone spenti:**
   vista telefono, scenario `sessioni-rientro`, fase «registro»: «500 GET /audit» dopo 5019 ms (10:06:51 del log),
   `database is locked`; 1 errore e 10 inattese, tutte dello standalone. Il Go non ha risposto 5xx. Conferma che lo
   scheduler non è la causa; ancora una volta coinvolto `/audit`, coerente con l'ipotesi `:immediate`. Giro identico
   s101c con l'ok del coordinatore: verde.
   **Undicesima volta nel banco s107a (20/11/2026, primo giro della 107):** vista PC, scenario `sollecito-artigiano`, fase
   «scheda»: «500 GET /repairs/62» subito dopo un `GET /audit`; poi 48 inattese a catena, tutte dello standalone
   (`sollecito-artigiano`, `anagrafica-artigiani`, `sessioni-consegna`). Il Go non ha risposto 5xx. Ancora una volta
   accanto a `/audit`, coerente con l'ipotesi `:immediate`.
   **Dodicesima e tredicesima volta nei banchi s109a e s109b (20/11/2026, slice 109, due giri di fila):** in s109a vista
   telefono di `sessioni-rientro`, fase «registro»: `GET /audit` alle 20:46:42.933 → «Sent 500 in 5017ms», «database is
   locked» (log dello standalone, riga 6909), 6 inattese e 1 errore. In s109b vista PC di `storico-correzioni`, fase
   «fine»: `GET /audit` alle 21:08:41.559, poi `GET /repairs/63` → «Sent 500 in 5020ms», «Database busy» (riga 4360), 4
   inattese più 2 a catena in `anagrafica-artigiani[1]`. HTTP verde in tutti e due, nessuna inattesa lato Go. Stefano ha
   deciso di pubblicare la 109 così (eccezione per questa slice; la regola della sola ripetizione non cambia).
   **Quattro volte nello stesso giro, banco s114a (22/11/2026, primo giro della 114):** sempre un `GET /audit` con 200
   subito prima, poi un 500 dopo circa 5 s; ore UTC del log dello standalone. Vista PC di `consegne-solleciti`, fase
   «pagina»: `GET /handovers/reminders` alle 11:47:01 → «Database busy» sull'audit (37 inattese). Vista PC di
   `storico-correzioni`, fase «fine»: `GET /repairs/63` alle 11:48:59 → «Database busy» (4 inattese più 2 a catena in
   `anagrafica-artigiani[1]`). Vista telefono di `storico-correzioni`, fase «fine»: `GET /repairs/88` alle 11:53:53 (4
   inattese). Vista telefono di `whatsapp`, fase «inizio»: un secondo `GET /audit` di fila alle 11:56:48 → «database is
   locked» su `BEGIN IMMEDIATE` (52 inattese). Sono le uniche richieste dello standalone oltre 300 ms nel giro. Il Go
   non ha mai risposto 500 in questi scenari, e nessuno dei tre scenari colpiti è cambiato nella 114. Quattro comparse
   in un giro solo sono il massimo finora (prima al più due).
   **Di nuovo in due giri di fila, banchi s115a e s115b (24/11/2026, slice 115):** in s115a vista PC di `salva-avverti`,
   fase «registro»: `GET /audit` → «Sent 500 in 5015ms», «database is locked» (log dello standalone, riga 3553), 6
   inattese e 1 errore. In s115b vista telefono di `pannello-qr`, fase «inizio»: un `GET /audit` con 200 alle 00:52:38
   UTC e subito dopo un secondo `GET /audit` → «Sent 500 in 5016ms», «database is locked» (riga 6364), 93 inattese a
   catena, tutte «(assente)» dalla parte dello standalone, e 1 errore. Parte HTTP verde in tutti e due (0 inattese),
   nessuna inattesa dalla parte del Go; nessuno dei due scenari è cambiato nella 115. Decisione a Stefano.
   **Accanto, prima comparsa di un'oscillazione dello standalone (s097b):** passo HTTP `pagina-storica-rifiuti[15]`,
   `GET /foto/2_26/b.jpg?sig=…&exp=…` (foto firmata che non esiste): codice 404 e corpo «Foto non disponibile» uguali,
   ma lo standalone risponde **senza** `content-type` (il Go `text/plain; charset=utf-8`). Verde in tutti i giri
   precedenti (s094a…s097a); la 097b non tocca le foto; nel log dello standalone la richiesta non compare. Trattata dal
   coordinatore come oscillazione dello standalone; se ricapita, da guardare insieme alla nota 8.
9. **Nota del banco: minuto della firma che oscilla (banco s096a, 18/11/2026, slice 096).** Scenario HTTP `firma`, passi
   28, 31, 42 e 50, campi `repair-signature/p` e `repair-signature-stamp`: lo standalone mostra «Firmata il 18/11/2026
   10:38 — ritirata da Banco Sintetico», il Go «… 10:39 …». Le due app firmano in momenti diversi e le firme sono
   cadute a cavallo di un cambio di minuto: testo uguale, 8 differenze inattese, nessun difetto. Prima comparsa; il giro
   identico s096b è stato rilanciato con l'ok del coordinatore. **Idea (coordinatore, 18/11/2026):** se ricapita,
   normalizzare il minuto dell'ora della firma in una slice del banco; per ora il banco non cambia.

10. **Chiave dell'assistente rifiutata in silenzio (banco s107a, 20/11/2026, slice 107).** In «Impostazioni › Assistente»
   una chiave scritta con un indirizzo `http` verso un'altra macchina fa rifiutare il salvataggio, ma sotto la casella della
   chiave non compare «una chiave non viaggia in chiaro verso un host remoto»: il titolare vede il modulo tornare indietro
   senza sapere perché. Causa (standalone a `go-baseline`): `blank_secret/1` in `lib/gestrip_standalone/assist/config.ex`
   (righe 281-287) toglie `api_key` anche dai `params` del changeset rifiutato, quindi `Phoenix.Component.used_input?/1` è
   falso e `core_components.ex:193` scarta gli errori del campo. Lo stesso vale per «Troppo lungo (massimo 255
   caratteri).» sulla chiave. Il Go mostra il messaggio (differenza attesa, D in arrivo dal coordinatore). Non tocca la
   sicurezza (la chiave non è salvata). Da passare alla sessione dello standalone, solo in lista.

11. **Pseudonimi: nomi e telefoni veri che escono dall'esportazione (review 116, 24/11/2026).** Nello standalone a
   `go-baseline` (`lib/gestrip_standalone/assist/pseudonym.ex`), con test temporanei sul Go che lo copiava:
   (a) un telefono che non è di un cliente noto esce in chiaro se è scritto con separatori che la regola non ammette
   («0423/521234», spazio non separabile, spazi doppi, «+41 79 123 45 67»); (b) un nome vero esce se è unito o spezzato
   da caratteri invisibili o simili all'apostrofo («dellʼRossi» con U+02BC, ZWJ, trattino morbido). Nel Go chiusi con la
   **D-111** (più severa dello standalone: più righe scartate, nessun dato in chiaro). Tocca la privacy dei dati che
   escono dall'apparecchio: da passare alla sessione dello standalone.
12. **Foto pubbliche senza limite di richieste e con una riga d'audit a ogni lettura (coordinatore, 26/11/2026).**
   Le foto delle pagine pubbliche (`/artigiano/…/foto/…`, `/r/…/foto/…`, `/w/…/photos/…`, `/g/…/foto/…`) sono escluse
   dal limite ai tentativi (`famigliaDiSegmenti` in `internal/web/limiti.go`, come PublicAttempts.family/1 dello
   standalone), e ogni lettura, anche rifiutata, scrive `repair.public_photo_viewed` (`fotoPubblicaLetta` in
   `internal/buste/artigiano_link.go`, come audit_public_read/6). Chi ha un link valido può chiedere la stessa foto a
   raffica: righe d'audit senza fine, carico e disco. Nessuna fuga di dati (serve un token valido). Il Go copia lo
   standalone. **Stefano 26/11: da correggere, non solo da tenere in lista**; quando e come (limite generoso per
   indirizzo sulle foto, oppure una riga d'audit sola per foto e indirizzo in una finestra) si decide con una riga D,
   al più tardi prima del cutover.
   **Deciso (D-122, Stefano 27/11/2026: tutte e due) e fatto nella 145** (`docs/slices/145-foto-pubbliche-limite-audit.md`):
   600 richieste di foto al minuto per indirizzo, oltre il 404 «Foto non disponibile» senza byte né righe; una riga
   `repair.public_photo_viewed` per foto, variante, indirizzo e 15 minuti, una sola riga «denied» per busta, indirizzo
   e 15 minuti; nessuna foto esce senza la sua riga (D-100). Numeri proposti dalla slice, confermati dal
   coordinatore il 03/12/2026. Lo standalone resta com'è: la nota serve solo se si volesse correggere anche lì.
13. **Logo: margine di 309 cifre e crash (slice 171, coordinatore 07/12/2026).** Nello standalone a `go-baseline`,
   `margin/1` in `lib/gestrip_standalone/branding.ex` passa il campo `margine` a `Float.parse/1`, che con un numero di 309
   cifre senza esponente solleva `ArgumentError` invece di dare `:error`: `POST /settings/logo` risponde 500 e il logo non
   si carica («1e400» e «2e308» invece danno `:error`, margine 0). Si arriva solo con una richiesta costruita a mano (il
   campo della pagina è un numero 0-30). Il Go non copia il crash: margine 0, il logo si carica (differenza voluta,
   `docs/SVILUPPO.md`, sezione della 171). Da passare alla sessione dello standalone, solo in lista.

## Risposte già registrate

Voce 7 della slice 107 (testi dell'estrazione dopo la D-103). **Decisa dal coordinatore nella D-217 (19/12/2026),**
dentro la D-197 di Stefano. **Fatta nella slice 201e-1:** spariti «Ollama, llama.cpp, vLLM», `11434` e «qwen2.5:7b»; il
testo dice che il server indicato deve servire un modello addestrato per GestRip (un modello qualsiasi non basta) e che,
se il PC ha l'AI del negozio, il dettato va solo a lei. La voce 8 (seconda serratura) è fatta nella 201e-2: qui sotto.

Voce 8 della slice 107 (seconda serratura nel client del modello). **Decisa dal coordinatore nella D-221 (20/12/2026),**
dentro la D-217. **Fatta nella slice 201e-2:** estrazione, prova, dettato, trascrizione e microfono trattano come non
configurata una famiglia con la chiave e un indirizzo `http` verso un altro computer (come la seconda serratura dell'SMTP
della 069: niente richieste, niente audit), e usano un indirizzo remoto (anche `https`) solo se il titolare l'ha confermato
in questa installazione: cambiandolo con «Salva» o con il pulsante «Conferma l'indirizzo» della pagina Assistente (audit
`assist.remote_confirmed` con la sola famiglia). La conferma non si importa (`importer.ChiaviSoloGo`).

Voce 11 della slice 115 (una busta nel cestino tiene il suo dettato raccolto). **Deciso da Stefano il 27/11/2026**
(piano T4.11, domanda L, come raccomandata). **Fatto nella slice 136:** «🗑 Sposta nel cestino» cancella il dettato della
busta nella stessa transazione (anche dopo un import senza backup: è un'azione di una persona); il giro giornaliero
`ScadenzaDettati` cancella anche i dettati delle buste già nel cestino (le importate), sotto gli stessi blocchi della
D-110 (dopo un import solo con il backup verificato sulla chiavetta; niente con l'orologio avanti). Il dettato non torna
con il ripristino.

Voce 19 della slice 129b (copia remota: porta 22 o 23, archivi orfani cambiando porta). **Deciso da Stefano il
27/11/2026**, come raccomandata. **Fatto nella slice 133c:** la porta proposta è la **23** (comando e pagina; testi
d'aiuto e manuale cap. 11 dicono di confrontare l'impronta ED25519 pubblicata da Hetzner); rotazione e prova mensile
riconoscono gli archivi già caricati anche se la cartella del registro differisce da quella salvata solo per un
`/home` davanti (`/home/backup` e `/backup`, `db.StessaCartellaRemota`), mai una cartella davvero diversa. Resta la
guida della T5.4, che dirà anche lei «porta 23, impronta ED25519».

Voce 17 della revisione della 133 (Stefano, 27/11/2026): (a) lavori mai fatti dalla macchina vecchia segnati lo
stesso e (b) lavori senza destinatari segnati lo stesso, **tenere così**; (c) «Aggiungi foto» senza JavaScript
**corretta nella 133b** (D-117): senza JavaScript la domanda mostra solo «Salva senza foto» con la riga «Le foto si
aggiungono dalla scheda dopo il salvataggio»; con JavaScript «Aggiungi foto» chiude la domanda e porta alle foto senza
richieste, come nella 133.

Voce 18 della revisione della 133b (Stefano, 27/11/2026, tramite il coordinatore): (a) cambiando l'ora, se la
prima ora nuova cadrebbe oltre 25 ore dall'ultimo backup verificato, il backup parte subito anche a negozio aperto:
«ok, tenere così»; (c) di domenica, spostando l'ora prima, la prova settimanale parte subito dopo quel backup:
«teniamo così». Nessuna D nuova (D-115).

Nota 10 della review 109 (scadenza di lettura delle foto; approvata da Stefano come mini-slice): **chiusa con la 118b**
(24/11/2026). Provato con due test su un server vero: la scadenza dell'ultimo pezzo cancellava davvero il salvataggio
dalla scheda (`POST /repairs/{id}/foto`) e, con una foto la cui ultima lettura chiude un MiB, anche dalla coda
(`POST /repairs/{id}/photos`). Finito il corpo la scadenza si toglie (`togliScadenzaLettura`, anche per la clip della 109).

Domanda 28 della slice 105 (Stefano, 20/11/2026, tramite il coordinatore: «concordo»): con clienti omonimi e nessun
telefono dettato il telefono non si propone, il campo resta vuoto → D-106 (RIP-H-43), da fare nella 108; la 105 resta
uguale allo standalone.

Le domande 1–15 (slice 013b–018) sono state approvate da Stefano il 30/10/2026 e
registrate: deviazioni D-34…D-41, note nell'inventario (ACC-16, ADM-17, ADM-20, ADM-22, OPS-12) e
nel piano (T2, T4, T5, §7.3).

La domanda 1 della slice 020 (dettagli di ACC-16) è stata approvata da Stefano il 31/10/2026,
con tutte e quattro le raccomandazioni: il link di `gestrip primo-titolare` vale 60 minuti; alla
creazione del link si scrive la riga d'audit `administrator.bootstrap_requested` con attore
`console`; `/` e `/login` su un database vuoto non dicono niente di nuovo; nessun limite ai
tentativi su `/configura` (codice da 256 bit). Registrata nell'inventario (ACC-16).

Le domande 1–7 delle slice 022–024 sono state approvate da Stefano il 31/10/2026, tutte come
raccomandate; per la 7 solo la (a), senza correggere lo standalone per ora:
- righe nel cestino importate, righe incoerenti che bloccano: nota in OPS-03, che si chiude;
- spazio libero prima di copiare (2 × sorgente + media + 1 GiB), resti di un import interrotto
  da togliere a mano (scritto in `docs/guida-import.md`), `-senza-media` solo con `-sintetico`:
  nota in OPS-07;
- file media non nominati come avviso, coda delle cancellazioni prudente: nota in OPS-02;
- impronta TEXT di 32 byte riscritta BLOB con avviso nel report: deviazione D-42. Estesa lo stesso
  giorno a `sale_photos` e `sale_revision_photos` dopo la verifica della sessione dello standalone
  (causa unica: le scritture con `Repo.query` e un binario semplice salvano TEXT); lo standalone
  non verrà corretto, il banco sintetico copre foto di vendita caricate dall'interfaccia e una
  revisione di vendita.

La domanda su trigger e viste della sorgente (giro di mutazioni della 022c) è stata approvata da
Stefano il 31/10/2026 come raccomandata: un elenco di trigger e viste diverso dal riferimento
blocca l'import con `schema/oggetto_diverso`. Nota in OPS-01; si fa nella slice 025.

Le domande 1–2 della slice 025–026 sono state approvate da Stefano il 31/10/2026 come raccomandate:
- gli indici della sorgente non si confrontano (nota in OPS-01);
- in `sale_revision_photos.inserted_at` un istante senza zona si accetta come UTC, si scrive con
  la `Z` e il report dà l'avviso `traduzione/istante_senza_zona` per tabella con il numero di
  righe; ogni altra forma o colonna blocca. Registrata nella D-42 (stessa causa: scritture a mano
  con exqlite 0.40); si fa nella slice 027. La sessione dello standalone sta cercando tutte le
  colonne scritte a mano con lo stesso problema: quando arriva l'elenco si estende in una volta.
- elenco arrivato lo stesso giorno dalla sessione dello standalone (sola lettura, database
  sintetico): la regola vale per tutte e sole `sale_revision_photos.inserted_at`,
  `emergency_entries.inserted_at`, `emergency_events.closed_at` e `updated_at`,
  `repairs.retention_started_at` e `updated_at`; una colonna può avere righe con e senza `Z`,
  l'avviso conta solo quelle senza. Registrato nella D-42. Nella catena del banco si aggiunge il
  registro d'emergenza fatto con le funzioni dello standalone (slice 028).

Domande 1–4 delle slice 030 e 032 (Stefano, 31/10/2026): 1–2 difetti dello standalone, corretti
dalla slice 220 dello standalone (`12d6e7f`, `go-baseline` dal 01/11/2026) e allineati nel Go con la
slice 037d (testi del catalogo `it`, `buste.NormalizzaNumero`; la nota per lo standalone è tolta);
3 → D-43; 4 → D-44 (inventario).

Domande 1–14 delle slice 033–037 (Stefano, 01/11/2026):
- 1, 6, 9 (righe `repair.viewed`): non come raccomandato; una riga solo per un'apertura vera della
  scheda, nessuna dopo il redirect di un'azione (rifiuti compresi), per «Modifica» e per «Annulla».
  Il segno del redirect non si può forgiare. D-44 estesa; nota in RIP-S-01.
- 2, 3, 4, 7: accettate; RIP-S-04, 11, 07, 14 restano parziali fino al livello browser del banco.
- 5: tacere anche sulla scheda (D-45, RIP-S-13).
- 8: rifiutare «Genera nuovo link» senza `indirizzo_pubblico` prima di toccare qualunque cosa, sul
  modello D-32; la creazione della busta resta com'è (D-46, RIP-S-24).
- 10 e 13: 1440 MiB e al più 2 processi delle immagini insieme; alla T5 la misura della RAM
  sull'apparecchio, e se non ci sta si abbassa con una D-xx (nota in RIP-S-30 e nel piano, T5).
- 11: accettate come scritte nei test, senza D-xx (nota in RIP-S-30).
- 14: ripiego sul tipo della riga solo se `image/*`, altrimenti `application/octet-stream` (D-47,
  RIP-S-33); nota 2 per lo standalone (era la 3 fino alla slice 037d).
Le parti di codice (1, 5, 6, 8, 9, 13, 14) le porta la slice 037b.

Domande 1–4 della slice 037b e 5, 7, 8, 9 della 037c (Stefano, 01/11/2026, tramite il revisore
della 037b), tutte come raccomandate:
- 1: un rifiuto senza il segno della pagina conta come apertura (nota in RIP-S-01, D-44);
- 2: il ripiego sul tipo della riga esclude anche `image/svg+xml` (D-47);
- 3: durate dei segni 2 minuti e 1 ora, catena al più un'ora dall'ultima riga, 10 000 in memoria;
- 4: `?edit=prezzo` e `?edit=preventivo` restano aperture con la riga;
- 5: errori di risorse del processo delle foto distinti dai rifiuti → D-48;
- 7: `POST /repairs/{id}/photos` (039) risponde 503 per un errore di risorse;
- 8: i 10 s di orologio con due figli si misurano alla T5;
- 9: la miniatura rimandata la fa la prima pagina che la chiede.
La 6 resta aperta fino alla misura della CPU alla T5. CPU sul runner della CI: slice 037e.

Domanda 15 della slice 038 (Stefano, 02/11/2026): il nome del file delle foto caricate dalla
scheda si ripulisce come nel caricamento JSON (`buste.PulisciNomeFile`, `clean_name/1`) → D-49
(RIP-S-29).

Domande 16 e 17 della slice 039 (Stefano, 02/11/2026): un guasto del server nel caricamento della
coda (disco che non scrive, errore del database) risponde 500 «Foto non salvata.»; «Foto rifiutata.»
resta per le foto non valide. La 16 come raccomandata (D-50, nota per lo standalone), la 17 diversa
dalla raccomandazione (era 422) → D-51 (RIP-S-35).

Domande 23 e 24 della slice 043 (Stefano, 03/11/2026, tramite il coordinatore), come raccomandate:
- 23: le etichette di oggi con il QR a specchio si leggono senza problemi con il telefono del negozio;
  il Go stampa il QR diritto e con la T4.2 il suo lettore QR legge anche quelli a specchio → D-52
  (RIP-S-43, nota in RIP-H-28); la nota 6 per lo standalone resta, senza urgenza;
- 24: la scheda PDF in DejaVu Sans come gli altri PDF → D-53 (RIP-S-45).

Domande 18-22 (Stefano, 03/11/2026, tramite il coordinatore):
- 18: come raccomandata, il Go tiene visibile «Massimo 2 foto per volta.» → D-54 (RIP-S-29);
- 20: come raccomandata, la coda delle cancellazioni importata aspetta il primo backup verificato →
  D-55 (RIP-S-57);
- 21: come raccomandata, 404 per un id oltre i 64 bit nelle rotte dei PDF con `{id}` → D-56 (il
  report con `ids=` risponde già 422 come lo standalone); codice nella 044;
- 22: «�» per i caratteri che il font non ha → D-57; le emoji come piccole immagini a colori
  incorporate (Twemoji o simili) vanno fra le idee future del PIANO (Stefano, 03/11/2026);
- 19: **non approvata.** La coda delle foto della nuova busta deve lavorare davvero in background:
  premuto «Genera busta» si continua a lavorare dove si vuole (schede, menu), anche una busta dietro
  l'altra; nessuna conferma all'uscita; nessuna foto persa nemmeno ricaricando, se possibile → D-58
  (RIP-H-40), slice subito dopo la 044, con il livello browser del banco.
- D-58: la barretta in basso con lo stato delle foto va bene, disegno come proposto (slice 044b).
- Nuova deviazione D-59 (Stefano, 03/11/2026): al massimo 4 foto per volta, «Massimo 4 foto per
  volta.», in «Nuova riparazione» e dalla scheda (slice 044b); D-54 aggiornata con il testo nuovo.
- Le note per lo standalone restano solo in lista: si correggono solo se gravi.

Domande 25-27 della slice 044b (Stefano, 03/11/2026, tramite il coordinatore), come raccomandate:
- 25: nuovi tentativi automatici con attesa crescente, dopo 5 errori di fila «Riprova» → D-60;
- 26: la barretta sotto il menu ☰ aperto → D-61;
- 27: foto scelte e mai salvate tolte dal telefono dopo 24 ore, in attesa o rifiutate dopo 14 giorni
  → D-62.
