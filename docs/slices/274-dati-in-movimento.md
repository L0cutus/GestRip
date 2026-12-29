# 274 — B1: mentre i database si spostano non parte nessuna versione

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-269 (parte B1), D-271; D-249 cambiata per lo stato illeggibile. **Voce:** 70. **Rischio:** alto.
- **Modello:** Opus. **Revisione:** Codex, 4 giri. Giri 1-3 «non si unisce»: 6 alte in tutto; 5 corrette, 1 già su main rimandata (voce 74). Il primo tentativo del giro 3 è stato fermato
  dal servizio di Codex («possible cybersecurity risk», falso allarme) e rifatto una volta spiegando che è una revisione di affidabilità. Giro 4, sull'ultima differenza:
  ancora «non si unisce», senza alte: 2 medie e 2 basse, sistemate dopo e **non riviste da lui**. Il codice, senza le prove, l'ha letto e approvato il coordinatore.

## Cosa cambia
- **Esito nuovo «dati-in-movimento»** in `stato.json`, nei tre giri che spostano il database (ritorno automatico, torna-indietro, rientro). Ordine: ferma il servizio, scrive l'esito
  in modo durevole, ferma di nuovo, sposta, cambia `current`, e solo allora scrive l'esito che permette a una versione di partire. Se non si scrive, o la seconda fermata non riesce, non si
  sposta niente.
- **Rimasto a metà:** aggiornamento, torna-indietro e import si rifiutano finché il tecnico non risolve a mano **quella** operazione (`giornale risolvi`). `restore` avvisa e basta. Il
  torna-indietro sullo stesso aggiornamento non si riprova mai.
- **`stato.json` che non si legge**, anche riprovando: l'aiutante toglie la richiesta, non la esegue e non scrive l'esito; `aggiorna` e `torna-indietro` si rifiutano. Assente: come prima.
- **Registro dell'ultima richiesta** (`/var/lib/gestrip-scambio/ultima-richiesta.json`, di root): «cominciata» prima di toccare qualunque cosa, «rifiutata» se l'aiutante non ha toccato niente
  e non può scriverlo nello stato. Una richiesta già nel registro non si esegue più. Con «rifiutata» il comando chiude subito e GestRip riparte anche dopo un riavvio del PC.
- **Il database si apre solo sotto i lucchetti** in `aggiorna`, `torna-indietro` e `gestrip notte`, dopo giornale, stato e `current`. Prima un secondo comando poteva aprirlo mentre si spostava.
- **La potatura delle versioni** si fa solo senza una richiesta o dopo «cominciata».
- **Messaggi:** dopo un rientro o un disfacimento a metà la console non dice più che i dati sono tutti nella cartella a parte. Pagina «Aggiornamenti»: «spostamento dei dati in corso».
- **`deploy/README.md`:** procedura per ripristinare un backup dopo «dati-in-movimento».

## Limiti
- La protezione vale dal primo aggiornamento fatto **da** una versione con la 274. Una versione di prima legge lo stato nuovo come illeggibile e non parte.
- **Il giornale lo scrive l'utente del servizio**, e l'aiutante di root si fida della risoluzione che ci trova: toglie solo questo rifiuto, ogni altro controllo resta.
- **Storico del giornale rotto o perso** anche nella cartella di prima: gli aggiornamenti restano fermi.
- **Registro che non si legge**, o che non si riesce a scrivere «rifiutata»: il comando aspetta la scadenza e poi serve il tecnico.
- Una richiesta più vecchia che ricompare si toglie senza eseguirla e senza esito.
- **Rifiuti:** con due motivi insieme può uscire quello del lucchetto, del giornale o dello stato invece di «negozio aperto» e simili. Un rifiuto può lasciare i file vuoti dei lucchetti.
- **Prenotazione notturna:** se un'altra operazione si interrompe proprio mentre `gestrip notte` parte, la prenotazione decade (regola di sempre del giornale interrotto); prima restava.
- **Non corretti, già su main:** voci 71, 72, 74, 75 e 76. `stato.json` rotto per sempre non ha un'uscita: voce 73.
- **I comandi di sistema della procedura non sono provati** (voce 73). I `grep` e il `pgrep` sì, a mano su file e processi finti.

## Prove
- Avvio da fuori tentato a ogni passo dei tre giri, confrontato con le eccezioni vere di `serve`; blackout a ogni passo; SIGKILL vero solo sul torna-indietro, nei primi passi.
- Secondo comando lanciato a ogni rinomina, con il primo vivo o ucciso: rifiutato, nessun file toccato. Le rinomine le fa la prova, non l'aiutante.
- Rifiuti, `risolvi`, restore vero e aggiornamento dopo, con due e quattro file del giornale da copiare. Lì l'aiutante è finto ma fa il controllo vero.
- Registro: comando sospeso, aiutante morto dopo la prima fermata, blackout fra le scritture. Interruzioni simulate nel processo, non un PC spento.
- Prove vecchie cambiate: sequenze di chiamate ed esiti dei tre giri, rientro, stato illeggibile della D-249.
- Mutazioni: 161, 160 uccise. Quella viva allenta «è un file normale» nella lettura del registro: i collegamenti li ferma comunque il controllo dopo.
- **Banco** (29/12/2026, `s274`, codice `a07a318`): verde, 133 scenari HTTP e 62 nel browser, 0 differenze inattese, 0 errori, 0 non provati, 32 minuti. Dopo cambiano solo i documenti:
  `git diff a07a318 <commit pubblicato> -- . ':!docs'` è vuoto.
- CI di prova verde su `a07a318` (52508561763), con systemd vero: aiutante, versione in crash, NeedDaemonReload, ripresa dopo un blackout, demo.
- `scripts/check` 0 su `a07a318` (353 voci, 301 chiuse, 0 rosse) con l'esito del banco della 271; rifatto con quello nuovo prima di pubblicare.
- **`-race` su tutto il repo: nessuna corsa segnalata, ma non tutto verde.** Verdi `internal/scambio`, `aggiorna`, `pulizia`, `giornale`, `tornaindietro` e quasi tutti gli altri. Cadute:
  - `cmd/gestrip`: `TestBinarioStatico` (con `-race` il binario è dinamico per forza), `TestImageWorkerConIlBinarioIntero`, `TestMarchioConIlBinarioIntero` (limiti di CPU e memoria del
    figlio che lavora le foto). **Cadono uguali anche su main `ac96449`**, con gli stessi messaggi: non vengono dalla 274.
  - `internal/imaging` (7 prove sui limiti) e `internal/pdf/lettura` (1 prova di tempo): pacchetti non toccati, su main con `-race` non ancora provati.
  - `internal/web`, non toccato, fermato a metà per far posto al banco: da rifare.

## Per il manuale
- Se un aggiornamento o un ritorno si ferma mentre sposta i dati, GestRip resta spento e non parte nessuna versione: serve il tecnico, e non va cancellato niente. Nella pagina
  «Aggiornamenti» si legge «spostamento dei dati in corso».
- Ripristinare un backup si può sempre. Dopo un'interruzione di questo tipo, però, gli aggiornamenti ripartono solo quando il tecnico ha seguito la procedura di `deploy/README.md`.
- Due aggiornamenti insieme non si fanno: il secondo si rifiuta senza toccare niente.
