# 269 — Dopo un blackout GestRip riparte da solo, se il database non è mai stato toccato

- **Via:** coordinatore, 28/12/2026. **Decisioni:** D-264, D-266. **Voci:** 55 e 56 (in parte). **Rischio:** alto (aiutante e avvio di `serve`).
- **Modello:** Opus. Revisione: Codex, primo giro 5 alte, 8 medie, 2 basse, «non si unisce»; corrette o dichiarate nei limiti.
  Secondo giro: 7 alte e 6 medie, «non si unisce»; corrette tranne il rientro (voce 55, con il coordinatore) e le voci nei limiti.
  Terzo giro: 2 alte e 2 medie, «non si unisce»; corrette tutte. Quarto giro: 1 alta e 1 media, corrette. Quinto giro: si unisce.

## Cosa cambia
- Prima: corrente mancata durante un aggiornamento o un ritorno = GestRip fermo finché un tecnico non dà `giornale risolvi`, anche con i dati intatti.
- **`serve`, all'avvio con il giornale «interrotta»:**
  - se l'aiutante aveva già scritto l'esito finale di quell'operazione, e versioni, riferimento e `current` combaciano, scrive la fine nel giornale e parte;
  - se `current` è ancora la versione di partenza scrive la richiesta «riprendi» (solo l'id), al più una per accensione del PC.
- **L'aiutante, con «riprendi»,** guarda il disco e, solo se riconosce il quadro per intero, scrive `fallito-prima` e riavvia GestRip. Il quadro: giornale interrotto con quell'id,
  `current` sulla partenza, database al suo posto, nessun suo pezzo messo da parte, nessun esito di transizione; per il ritorno anche la copia da rimettere ancora intera.
  Lo guarda prima e dopo aver preso il lucchetto dell'aggiornamento, che tiene fino all'esito scritto. Ogni dubbio è un rifiuto e GestRip resta fermo come prima.
- La versione copiata e mai usata si toglie, altrimenti lo stesso aggiornamento sarebbe rifiutato: solo se l'aiutante ha segnato in `installazione.json` che l'ha copiata
  quell'operazione. La prenotazione della notte decade solo se è di quell'operazione.
- **Resto della voce 56:** una richiesta il cui comando non c'è più non si esegue; il controllo si ripete subito prima di fermare il servizio; con lo stato illeggibile un
  torna-indietro non scrive niente.
- **La versione nuova non parte se il cambio di `current` non è durevole** (chiesto dal coordinatore). Prima, con l'fsync caduto, partiva lo stesso: dopo un blackout `current` poteva
  tornare alla vecchia con il database già scritto dalla nuova. Ora si rimette la vecchia; se nemmeno quello è durevole l'esito comincia con
  «versione corrente incerta», non parte niente e `gestrip aggiorna` scrive «fallita senza ritorno» dovunque punti `current`.
- Con un'operazione senza esito `serve` non parte se non è la versione di `current`. `gestrip aggiorna` ricontrolla la versione massima sotto i lucchetti.
  `aggiorna` e `torna-indietro` si fermano su un giornale interrotto prima di prendere il lucchetto dell'aggiornamento.
- La pagina «Aggiornamenti» dice «Si è interrotto, di solito perché è mancata la corrente» e com'è finita. Unità di systemd invariate.

## Limiti
- Il primo aggiornamento **verso** questa versione, interrotto prima del cambio, non è coperto: decide ancora l'aiutante vecchio. Lo stesso per un ritorno a una versione di prima
  della 269 interrotto fra l'esito e la fine del giornale.
- Restano fermi: attesa della versione nuova, metà ritorno, metà rientro (slice dopo). Resta fermo anche il primo torna-indietro interrotto mentre crea `messi-da-parte`, ancora di root.
- Fra l'ultimo controllo «il comando aspetta ancora» e la fermata del servizio passano millisecondi.
- «I dati non sono stati toccati» riguarda l'aggiornamento: il backup fatto prima può aver aggiunto la sua riga nel database.
- Se il segno del tentativo non si può scrivere, `serve` chiede ogni 30 secondi e l'aiutante rifiuta ogni volta.
- La ripresa fa comunque la pulizia delle temporanee in `/opt/gestrip`, anche se poi rifiuta; la potatura delle versioni no.
- Un aggiornamento fatto a mano verso la stessa versione prenotata per la notte fa decadere anche quella prenotazione, se si interrompe.
- Un disco che dà errore a un fsync e poi dice di sì al successivo può mentire: il motivo nell'esito dice di controllarlo.

## In lista (c'erano già)
- Una richiesta rimasta mentre un altro aiutante ha il lucchetto fa ripartire la path unit fino al suo tetto.
- Il segno del tentativo che non si scrive (vedi limiti): una richiesta rifiutata ogni 30 secondi.
- Ritorno, torna-indietro e rientro avviano il servizio anche con un cambio di `current` non durevole: voce 55, con la proposta. La 269 non lo peggiora.

## Prove e mutazioni
- Processo ucciso con SIGKILL in 13 punti del giro e della ripresa, poi la ripresa «alla nuova accensione»: riparte solo dove deve, dati identici byte per byte.
- Tabella dei quadri: ogni condizione tolta da sola è un rifiuto che non cambia niente. 25 combinazioni di guasti del cambio di `current`, avanti e indietro.
- Mutazioni: ogni condizione del quadro, delle chiusure e del cambio non durevole tolta da sola; tutte uccise (le sopravvissute hanno portato una prova nuova), tranne una
  equivalente, poi sparita con il codice.
- `TestRipresaConSystemdVero` (solo CI): `serve`, path unit e aiutante veri con le unità di `deploy/`. Verde due volte in
  un ramo di prova (corse 52403489189 e 52404994542): ripartito da solo in 0,7 e 0,4 secondi; dopo un rifiuto nessuna seconda richiesta.
- Banco: vedi avanzamento.

## Per il manuale
Nel capitolo degli aggiornamenti: se manca la corrente durante un aggiornamento, riaccendere e aspettare un paio di minuti; la pagina «Aggiornamenti» dice com'è finita.
