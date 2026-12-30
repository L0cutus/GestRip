# 287 — La posa dice se GestRip lavora, tabella sul telefono, figure del manuale

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-289, voci 78, 79 e 82. **Rischio:** basso.
- **Modello:** Opus (la sessione). LSP non usato.
- **Revisione:** Codex, due giri. Primo: due ALTE (risposte strane prese per «ok»; un servizio in riavvio detto «non avviato», già così prima), due MEDIE e due BASSE, tutte corrette. Secondo: «non si
  unisce» per un programma estraneo che risponde «ok» con un a capo o un corpo tagliato a 4096 byte. Non corretto: è il limite qui sotto, e su quella porta non c'è motivo di difendersi da chi imita GestRip.

## Cosa cambia
- **`deploy/posa.sh` (78):** se il servizio è attivo aspetta al più 60 secondi che `/healthz` dica «ok», poi scrive una riga sola: GestRip lavora; non lavora; non risponde ancora; risponde un altro
  programma. Prima scriveva «active» anche con la pagina «GestRip è fermo». L'uscita resta 0. Un servizio in riavvio
  o fallito non è più descritto come «non avviato».
- **«Torna alla versione di prima» (79):** a 390 pixel la tabella «Cosa è stato scritto dopo l'aggiornamento» si vede tutta. L'intestazione «Prima dell'aggiornamento» è diventata «Prima».
- **Figure (82):** rifatte cinque, lasciate sei. Nella 09 il link scade 90 giorni dopo l'invio.

## Per il manuale
Capitolo 15: nella tabella la colonna si chiama «Prima» (sì di Stefano, 30/12/2026, C-146).

## Limiti
- Sotto i 390 pixel la tabella scorre dentro il suo riquadro, non ci sta tutta.
- Se un altro programma sulla porta di GestRip risponde 200 e «ok», anche con un a capo in fondo, la posa gli crede.
- I 60 secondi possono diventare circa 65: l'ultima domanda può aspettare la risposta per altri 5.

## Prove
- Tabella misurata con Chrome sulla pagina vera, dati inventati: a 390 pixel 324 su 324 (prima 450, e la pagina larga 483); a 360 e 320 scorre e la pagina non si allarga.
- `posa.sh` provata anche contro un `serve` vero: nessuna risposta mentre parte, poi «ok».
- **Mutazioni** di `posa.sh`: 20 uccise su 21; quella viva è equivalente (la risposta è già ridotta a quattro valori).
- **`scripts/check`:** 0 in 593 s sul codice. **CI di prova:** corsa 52697423410 verde su `f370932`.
- **Banco:** verde, 1905 s, 62 scenari, 0 differenze inattese; figure in altri 2 minuti; memoria minima 70 GB.
- **Figure:** 110 rifatte, diverse 9: le cinque della voce 82, tre delle sei già spiegate e `08-solleciti-desktop`, che dice 67 giorni e non 68. Non è un difetto: `GiorniFuori` conta blocchi di 24 ore,
  quindi di mattina ne segna uno in meno che di sera. Lasciata com'era.
