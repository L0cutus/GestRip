# 289b — La procedura di ripristino di `deploy/README.md` provata davvero

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-291, voce 73 (prima parte). **Rischio:** basso: prove, CI e README; il programma non cambia.
- **Modello:** Opus. Sottoagente per la prima stesura: circa 246 mila token e 10 minuti, LSP non usato; le correzioni le ha scritte la sessione.
- **Revisione:** Codex, due giri, tutti e due «non si unisce». I rilievi accolti sono corretti; le correzioni del secondo giro Codex non le ha rilette.

## Cosa cambia
- **`TestProceduraConSystemdVero`**, solo sulla macchina usa e getta di GitHub: posa vera, backup vero, e i comandi letti dal README dati da root. Due giri: «database rovinato, nessuna
  operazione in sospeso» (senza i punti 5 e 6) e «dati in movimento» intero, con gli spegnimenti simulati.
- **`TestProceduraDelREADME`** gira ovunque, senza root: cade se il README cambia forma.
- **README, errori trovati e corretti:**
  - spento durante il ripristino, si cominciava lo scambio senza i dati nuovi, anche con la cartella `dati` creata ma vuota;
  - una cartella rimasta da un ripristino di prima poteva essere scambiata per quella nuova;
  - mancava che cosa fare se il PC si spegne ai punti 1, 2, 7, 8 e 9, durante `risolvi`, e a copia finita senza «COPIATI»;
  - messaggi di `cmp` e `rmdir` anche in italiano; un backup si rifiuta per la versione del database, non del programma.

## Per il manuale
Niente di visibile per chi usa il programma.

## Limiti
- Non provati: volume cifrato (in CI `serve` parte con l'opzione di sviluppo), corrente tolta davvero, chiave scritta su un terminale, messaggi in italiano, un'altra operazione cominciata dopo la
  risoluzione. Serve un giro a mano sulla macchina di prova, che chiede il coordinatore.
- Due esecuzioni insieme sulla stessa macchina si disturberebbero: non succede su GitHub, che ne dà una a testa.
- Se la prova supera i 10 minuti viene uccisa senza pulizia e può cadere anche la demo dopo; la CI è comunque rossa.
- `stato.json` rovinato: resta senza uscita fino alla 289a.

## Prove
- **CI di prova:** 52746303302 su `4dd3374` rossa (la prova cercava il messaggio di `cmp` senza virgolette), 52751006045 su `689ad12` verde. Il passo nuovo dura circa 13 secondi. 52755239674
  verde su `d33711e`, il commit finale, dopo le correzioni del secondo giro di revisione.
- **Mutazioni:** sei modifiche al README, tutte viste da `TestProceduraDelREADME` (prima stesura).
- **`scripts/check`:** 0, con l'esito del banco della 288. **Banco:** non serve, il programma non cambia (quello della 289a la comprende).
- **Pubblicata** il 30/12/2026 con la 289a (C-153), main a `127263b`, CI di main verde (52798070491).
