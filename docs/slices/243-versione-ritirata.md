# 243 — Una versione ritirata non torna installabile (T5.3, D-243, voce 61)

- **Via:** giro del 26/12/2026 (5ª e ultima slice). Perimetro approvato dal coordinatore prima del codice.
- **Voci dell'inventario:** nessuna cambia stato.
- **Modello:** implementatore e revisore su Opus. **Banco:** non serve, nessuna pagina o rotta cambia.

## Difetti
Quando l'indice indica una versione più vecchia di quella pronta, la pronta è ritirata. Misurati:
- se il programma si fermava prima della pulizia, la cartella restava, al riavvio la versione tornava pronta e `gestrip notte` la
  poteva installare;
- se la riga d'audit `updates.withdrawn` non si scriveva, si perdeva per sempre.

## Cosa cambia
- La cartella prende **per prima cosa** il nome `.ritirata-<versione>`, con fsync della cartella madre. Poi la versione esce dalla
  memoria, la cartella si svuota, si scrive la riga e solo allora sparisce il nome.
- Un ritiro rimasto a metà si finisce all'inizio di ogni controllo, anche con il server giù, e a ogni avvio di `serve`. La riga resta
  una sola, uguale a quella del primo colpo.
- Se la rinomina fallisce: avviso, versione tolta dalla memoria, annuncio e cancellazione come prima.
- Una prenotazione fatta prima del ritiro decade con «non c'è più»: l'aiutante non viene chiamato e il giornale non inizia (provato).

## File toccati
- `internal/aggiornamenti/aggiornamenti.go`: l'unico file del programma. Nessun gancio per i test.
- Test: `internal/aggiornamenti/ritiro_linux_test.go` (nuovo), `cmd/gestrip/notte_linux_test.go`, `cmd/gestrip/aggiorna_download_linux_test.go`.
- Documenti: voce 61, `docs/SVILUPPO.md`, questa ricevuta e la ripresa.

## Prove, revisione e mutazioni
- Test rossi prima sui due difetti, con un database vero che rifiuta la scrittura. L'arresto è un panico durante l'annuncio, oppure lo
  stato del disco preparato a mano e un controllore nuovo.
- Review: nessun rilievo alto, 2 medi e 7 bassi. I due medi (blackout subito dopo l'annuncio; percorso `.ritirata-…` dato a mano a
  `gestrip aggiorna`) sono scritti come limiti, con il commento sbagliato corretto. Dai bassi: limiti completati e un test in più, due
  ritiri insieme.
- Mutazioni: 27 valide, 21 uccise dal revisore. Una delle 6 vive cade con il test nuovo. Restano: il solo `Sync` tolto, l'ordine fra
  rinomina e memoria, il fsync fallito trattato da rinomina fallita, una equivalente e una su una riga di prima.

## Limiti
Elenco completo nella voce 61. I principali:
- pochi istanti fra la lettura dell'indice e la rinomina: un arresto lì lascia la versione installabile fino al controllo riuscito dopo;
- `gestrip aggiorna` con il percorso `.ritirata-…` scritto a mano, se la cartella è ancora piena, la installa. In lista;
- un blackout subito dopo l'annuncio può far perdere la riga d'audit, non il ritiro.

**Non provati:** blackout vero, disco pieno, aiutante vero.

## Per il manuale
Niente: nessun comportamento visibile cambia.
