# 289a — L'uscita per uno `stato.json` rovinato: `gestrip ricostruisci-stato`

- **Via:** coordinatore, 30/12/2026. **Decisioni:** D-291, D-292; voce 73 (seconda parte). **Rischio:** alto: è root, e tocca lo stato da cui dipendono gli aggiornamenti.
- **Modello:** Opus, scritto dalla sessione. **Revisione:** Codex (esiti sotto).

## Cosa cambia
- **Comando nuovo per il tecnico**, da root e a servizi fermi. Senza `-conferma RICOSTRUISCI` guarda soltanto. Con la conferma mette da parte lo stato rovinato (e il registro dell'aiutante, se è rotto) e
  scrive uno stato nuovo: esito «fallito», id dal registro o dal giornale (se non c'è, uno nuovo, e lo dice), versione in uso, massimo mai installato, dati messi da parte.
- **Prima della conferma** dice che cosa si perde: il torna-indietro, fino al prossimo aggiornamento riuscito. Se nessuno dice com'è finita l'ultima operazione scrive «non posso sapere se i dati erano in movimento:
  controlla quale database è al suo posto».
- **Ogni rifiuto dice come se ne esce** e non scrive niente. Con una richiesta di scambio rimasta lì dà il comando esatto per spostarla.
- **Dopo uno spegnimento** si rilancia: i file rovinati messi da parte dicono che uno stato c'era, e il massimo si rilegge da lì.
- **`deploy/README.md`:** sezione nuova, «Se il file di stato degli aggiornamenti è rovinato».

## Per il manuale
Capitolo 15, riga «Ultimo scambio dell'aiutante»: che cosa vuol dire «non si legge» e, dopo, «sistemato a mano da chi ti aiuta con GestRip. Puoi aggiornare; non puoi tornare alla versione di prima.» **La frase è
approvata da Stefano il 30/12/2026** (nel pannello del coordinatore). Sta in `fraseStatoRicostruito` (`cmd/gestrip/aggiornamenti_pagina.go`) e nel manuale.

## Diverso dal perimetro
- `-massimo` prende il posto del valore letto nel file rovinato, anche se è più basso (mai sotto le versioni installate): un valore letto male avrebbe bloccato gli aggiornamenti per sempre.
- `current` con un programma che non parte, o che dice un'altra versione (lo si lancia come utente del servizio, come fa già l'aiutante): si chiama chi segue lo sviluppo. La posa, che diceva il perimetro, in quel caso si rifiuta.
- Uno stato «di una versione più nuova» ferma il comando solo se quella versione è ancora installata: un solo bit rovinato può dare lo stesso quadro.

## Limiti
- La protezione dei dati messi da parte dura fino al prossimo tentativo di aggiornamento, come per ogni «fallito» di oggi; dopo valgono i 90 giorni con l'avviso. Il comando lo scrive.
- Con `stato.json` **sparito** gli aggiornamenti non si rifiutano da soli: è così da prima, qui è solo scritto nel README.
- Non provati: un disco che non legge o non rinomina più il file, e il giro a mano su una macchina di prova.

## Prove
- **Mirate:** `TestRicostruisci…` (`internal/scambio`), fra cui lo spegnimento a ogni rinomina e sincronizzazione, i lucchetti, e 24 casi di richiesta vecchia rimessa lì (la sonda del perimetro).
- **Con systemd vero, in CI:** ramo «stato rovinato» di `TestProceduraConSystemdVero`, con i comandi letti dal README e, alla fine, una richiesta vecchia presa e rifiutata dall'aiutante vero.
- **Mutazioni:** 49, uccise 47. Vive: una equivalente, una (le unità attive chieste a systemd) che vede solo la prova in CI.
- **Codex:** tre giri, tutti «non si unisce»: 15 rilievi, poi 6, poi 3 (uno medio, due bassi). Accolti, tranne due già così prima di questa slice, scritti nei limiti (durata della protezione, stato sparito: voci 97 e 96). Le correzioni del terzo giro
  Codex non le ha rilette.
- **`scripts/check`** 0. **CI di prova** verde su `2e025d3` (52766736453), con `TestProceduraConSystemdVero/stato_rovinato` in 3,7 secondi. Dopo il terzo giro di Codex: verde su `dd91267`
  (52769692486) e su `127263b` (52772888420).
- **Banco** su `127263b`: verde, 1728 s. HTTP 133 scenari, 1775 passi, 1851 attese, 0 inattese; browser 62 scenari, 124 viste, 109 attese, 0 inattese.
- **Pubblicata** il 30/12/2026 con la 289b (C-153), main a `127263b`, CI di main verde (52798070491).
