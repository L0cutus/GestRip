# 280 — Finire da soli un aggiornamento interrotto durante la prova della versione nuova

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-269 parte C, D-280. **Rischio:** alto.
- **Modello:** Opus (la sessione). **Revisione:** Codex, otto giri in tutto (sei sulla 280, due finali insieme alla 281), più uno sul solo controllo del database: «si unisce».
  Il coordinatore ha letto tutto il codice. Non accolti: la contraddizione fra segno e giornale quando il database di prima è già al suo posto (servono file di root alterati a mano);
  il tentativo consumato da un segnale mentre si scrive il segno (nei limiti).
- **Due frasi nuove:** approvate da Stefano parola per parola, `fraseProvaFinita` (C-142) e `fraseProvaTornata` (C-144).

## Cosa cambia
- **Blackout mentre si prova la versione nuova:** alla riaccensione l'aiutante la riavvia e la controlla. Se risponde l'aggiornamento è riuscito e nessun dato si sposta. Prima restava fermo.
- **Se non risponde** torna alla versione di prima, con la copia, solo se la nuova **non si era mai aperta** prima dell'interruzione. Se no resta fermo, con la pagina di blocco.
- **`prova-aperta.json`**, nella cartella dei dati: la versione nuova in prova ci scrive l'id, durevole, subito prima di aprire le porte. Se non ci riesce non si apre. È dell'utente del servizio,
  quindi può solo vietare il ritorno: se c'è per quell'id, o non si legge, è vietato. Prima di quel punto nel database scrivono solo le migrazioni e la chiave del server.
- **I 20 minuti** dall'inizio della prova restano come secondo controllo sulle scritture nel database.
- **«Dati-in-movimento» e niente ancora spostato:** finisce il ritorno, senza riavviare la nuova. Se il database è stato scritto più di 5 secondi dopo quell'esito resta fermo.
- **`prova.json`**, di root: operazione, versioni, accensione, ora, riprese fatte, ritorno permesso, e la copia di prima (inode, byte, ora) com'era appena controllata: se è cambiata non si torna. Se le versioni non sono quelle del giornale non si finisce niente. Un segno incompleto o che non si legge nega il ritorno, anche quello già deciso. Se non si scrive durante un aggiornamento normale l'aggiornamento va avanti, con una riga nel registro.
- **Tre riavvii** interrotti; la quarta volta si torna indietro se è permesso, se no fermo. Se la nuova non risponde senza interruzioni il tentativo è uno solo.
- **Segnale durante la ripresa:** se la versione aspettata non ha ancora risposto non resta nessun esito, e si finisce all'accensione dopo; fra le rinomine il ritorno va avanti.

## I due casi della notte
Comando e aiutante morti, PC acceso con la versione nuova fino al mattino, poi blackout, e la nuova non riparte:
- **la nuova si era aperta**, quindi si resta fermi, che il backup delle 2:30 abbia scritto nel database o no. Nel dubbio fermo (deciso dal coordinatore, 29/12/2026).

## Conseguenza da sapere
La versione nuova si apre subito dopo le migrazioni. Quasi ogni blackout durante la prova trova quindi il segno: se dopo la nuova risponde l'aggiornamento finisce, se non risponde si resta fermi. Si torna
indietro da soli solo se non era arrivata ad aprirsi. Vale anche alla quarta interruzione. Se la nuova si apre durante la ripresa ma non risponde, con l'aiutante vivo, il ritorno è quello di sempre.

## Dal primo aggiornamento
Finire la prova usa solo `serve` e aiutante della versione nuova: vale già dal primo aggiornamento verso una versione che ha la 280. Tornare indietro no: il segno lo scrive l'aiutante della
versione di prima. Fa eccezione un ritorno già deciso («dati-in-movimento»), che si finisce anche senza segno.

## «I dati ci sono tutti»: che cosa è controllato
- **Dall'aiutante, prima di riavviare la nuova:** `gestrip.db` c'è, non è vuoto ed è dell'utente giusto; niente messo da parte per quell'operazione; la copia di prima c'è.
- **Dalla versione nuova, prima di rispondere «ok»:** il database si apre (SQLite rilegge da solo il suo `-wal`), l'elenco delle migrazioni è completo e con le impronte giuste, `SELECT 1` risponde.
- **L'integrità no**: né l'aiutante né `/healthz` la guardano.
- **Da `serve`, quando chiude il giornale e prima di aprirsi:** un `quick_check` in sola lettura (`db.Integro`), al più 60 secondi. Solo se è «ok» si scrive «i dati ci sono tutti».
  Database rovinato, tempo scaduto o controllo non riuscito: il giornale si chiude lo stesso con la frase di sempre («era già finito bene»), e il registro del servizio dice perché.
  Un database rovinato non ferma GestRip: che cosa farne vale per ogni blackout (voce 81). `quick_check` non confronta gli indici con le tabelle.
  Il database non cambia; accanto SQLite può creare o aggiornare lo `-shm` anche in sola lettura: è previsto, e l'apertura normale subito dopo lo riusa.
- **Uno stop durante il controllo:** niente è chiuso, si rifà al prossimo avvio.
- **Le ultime scritture:** con `synchronous=NORMAL` e WAL, un blackout può togliere le ultime operazioni confermate poco prima. Il database resta coerente. Vale per ogni blackout, non solo qui.

## Diverso dal perimetro
- Il programma della versione nuova non si interroga prima di riavviarla: l'ha già fatto il giro normale, e se non parte lo dice l'attesa.

## Limiti
- Un segnale proprio mentre si scrive `prova.json` consuma uno dei tre tentativi, anche se la nuova non è stata riavviata. Si conta prima di avviare apposta, per contare anche i blackout.
- Orologio spostato indietro dopo l'inizio della prova: il secondo controllo può non accorgersi di niente; resta il primo.
- Un segno rovinato **e** un giornale con altre versioni, insieme: la contraddizione non si vede, e se la nuova risponde l'aggiornamento si chiude «riuscito». Servono due file guasti.
- Un disco montato con `lazytime` può perdere l'ora dell'ultima scrittura in un blackout. Non è la scelta di serie.
- Nel caso peggiore la ripresa aspetta due versioni, fino a 15 minuti l'una: più dei «20 minuti» detti a chi usa GestRip. Una versione che esce subito si riconosce prima.
- Rinomine a metà e rientro restano fermi. Un avvio da fuori rimasto sospeso è la voce 74.
- Provato con processi finti e, in CI, con systemd vero. Mai con un taglio di corrente vero.

## Prove
- **Mutazioni** su ripresa, segno, frasi e controllo del database: un centinaio. Vive alla fine solo righe ridondanti: tre controlli di `provaDaFinire` che si coprono a vicenda e un ramo
  d'errore che rifiuta comunque.
- **Suite intere** di scambio, aggiorna, db e cmd/gestrip verdi; **`-race`** su scambio, db e le prove della ripresa e del giornale in cmd/gestrip: zero corse.
- **`scripts/check`:** il primo, su `27f7847`, è uscito 1 per `TestNessunOrologioFuoriDaClock`: l'ora di scrittura dei file si leggeva con `time.Unix`, vietato fuori da `internal/clock`.
  Corretto con `clock.DaUnix`, che dà l'ora in UTC; il comportamento non cambia. Poi 0 su `ac1504d` (cima della 281).
- **CI di prova** verde su `aa27fc1` (52608432594). Con systemd vero il punto 4b di `ripresa_systemd_linux_test.go` è stato eseguito: prova finita da sola in 2,4 secondi, con «i dati ci sono tutti» nel giornale.
- **Banco** unico di 279, 280 e 281 su `ac1504d`, verde: 133 scenari HTTP e 62 nel browser, differenze inattese 0. Dopo cambiano solo documenti e figure.
