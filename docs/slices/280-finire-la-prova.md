# 280 — Finire da soli un aggiornamento interrotto durante la prova della versione nuova

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-269 parte C, D-280. **Rischio:** alto.
- **Modello:** Opus (la sessione). **Revisione:** DA SCRIVERE.
- **Due frasi nuove** (`fraseProvaFinita` e `fraseProvaTornata`): bozze. La pubblicazione aspetta il sì di Stefano.

## Cosa cambia
- **Blackout mentre si prova la versione nuova:** alla riaccensione l'aiutante la riavvia e la controlla. Se risponde l'aggiornamento è riuscito e nessun dato si sposta. Prima restava fermo.
- **Se non risponde** torna alla versione di prima con la copia, se nessuno ha scritto nel database oltre 20 minuti dall'inizio della prova. Se no resta fermo, con la pagina di blocco.
- **«Dati-in-movimento» e niente ancora spostato:** finisce il ritorno, senza riavviare la nuova. Se il database è stato scritto più di 5 secondi dopo quell'esito resta fermo.
- **`prova.json`**, di root: operazione, accensione, ora, riprese fatte, ritorno permesso, e la copia di prima (inode, byte, ora) com'era appena controllata: se è cambiata non si torna. Un segno incompleto nega il ritorno. Se non si scrive durante un aggiornamento normale l'aggiornamento va avanti, con una riga nel registro.
- **Tre riavvii** interrotti; la quarta volta si torna indietro se è permesso, se no fermo. Se la nuova non risponde senza interruzioni il tentativo è uno solo.
- **Segnale durante la ripresa:** aspettando una versione non resta nessun esito, e si finisce all'accensione dopo; fra le rinomine il ritorno va avanti.

## I due casi della notte
Comando e aiutante morti, PC acceso con la versione nuova fino al mattino, poi blackout, e la nuova non riparte:
- **nessuno ha scritto niente:** si torna indietro. Nel database non c'è niente di più recente della prova, quindi non si perde lavoro;
- **alle 2:30 è passato il backup:** scrive nel database, e dall'ora non si capisce se c'è anche lavoro del negozio. Ritorno vietato, si resta fermi.

## Dal primo aggiornamento
Finire la prova usa solo `serve` e aiutante della versione nuova: vale già dal primo aggiornamento verso una versione che ha la 280. Tornare indietro no: il segno lo scrive l'aiutante della
versione di prima. Fa eccezione un ritorno già deciso («dati-in-movimento»), che si finisce anche senza segno.

## Diverso dal perimetro
- Il programma della versione nuova non si interroga prima di riavviarla: l'ha già fatto il giro normale, e se non parte lo dice l'attesa.

## Limiti
- **Lavoro nei primi 20 minuti.** Se comando e aiutante muoiono subito dopo aver avviato la nuova, che però funziona, il negozio può lavorarci. Se entro 20 minuti manca la corrente e poi la
  nuova non riparte, quel lavoro finisce da parte: non è perso, e la frase nella pagina dice a chi chiederlo. È la soglia della D-280.
- Orologio spostato indietro dopo l'inizio della prova: ore di lavoro potrebbero sembrare dentro i 20 minuti. I dati restano comunque da parte, almeno 90 giorni.
- Un disco montato con `lazytime` può perdere l'ora dell'ultima scrittura in un blackout. Non è la scelta di serie.
- Nel caso peggiore la ripresa aspetta due versioni, fino a 15 minuti l'una: più dei «20 minuti» detti a chi usa GestRip. Una versione che esce subito si riconosce prima.
- Rinomine a metà e rientro restano fermi. Un avvio da fuori rimasto sospeso è la voce 74.
- Provato con processi finti e, in CI, con systemd vero. Mai con un taglio di corrente vero.

## Prove
DA SCRIVERE: mutazioni, `-race`, `scripts/check`, CI, banco.
