# 285 — Un `serve` lanciato a mano non resta sui dati durante un aggiornamento

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-287, voce 87. **Rischio:** alto: tocca `serve`, l'aiutante e la prenotazione della notte.
- **Modello:** Opus (la sessione). LSP non usato.
- **Revisione:** Codex, un giro. Due ALTE corrette: fuori da Linux non compilava; `serve` con la cartella dei dati che manca poteva andare avanti senza lucchetto. Corrette anche due MEDIA (root creava
  il file in una cartella non sua; il messaggio quando la prenotazione forse è già scritta) e due BASSE (una prova che poteva restare appesa, il manuale). Una MEDIA non corretta: vedi i limiti.

## Cosa cambia
- **`serve` tiene un lucchetto finché vive** (`.lucchetto-serve`, condiviso) e con quello in mano ricontrolla giornale e versione prima di aprire il database.
- **L'aiutante lo vuole tutto per sé** dopo aver fermato il servizio e prima di toccare `current` o i dati. Se un altro `serve` lo tiene non cambia niente, riavvia la versione di prima e lo dice.
- **Di notte la prenotazione resta**, con il motivo, e si riprova la notte dopo. Vale solo per questo rifiuto, per l'aggiornamento e per il ritorno. Si ferma prima della copia in `scambio-prima`,
  quindi i tentativi ripetuti non lasciano copie; i backup sono quelli della rotazione di sempre.
- **Altro `serve` comparso a operazione cominciata** (ritorno automatico, rientro): «fallito», niente spostato, pagina di blocco, e il messaggio dice al tecnico cosa fare. Nelle riprese dopo un
  blackout: rifiuto, niente toccato.
- **Mentre l'aiutante lavora `serve` non parte** e systemd riprova dopo 30 secondi: al più 11 avvii in 5 minuti, il limite dell'unità è 20.

## Per il manuale
Capitolo 15: che cosa succede con un secondo `gestrip serve`. Le frasi per il titolare sono provvisorie fino al sì di Stefano.

## Limiti
- **Il primo aggiornamento che parte da una versione di prima della 285 non è protetto:** l'aiutante che gira è il suo. Lo stesso dopo un torna-indietro a una di quelle.
- Un `serve` di prima della 285 lanciato a mano non prende il lucchetto, quindi non si vede.
- Un'interruzione fra la chiusura del giornale e la riscrittura perde la prenotazione; non la raddoppia.
- Se il giornale diventa «fermo» proprio fra i due controlli di `serve`, la pagina di blocco arriva all'avvio dopo, in 30 secondi, e non subito.
- File del lucchetto tolto a mano mentre un `serve` è acceso: quel `serve` non si vede più.

## Prove
- Difetto riprodotto prima del codice con quattro sonde, tutte rosse; il caso del processo sospeso è diventato una prova.
- **Mutazioni:** 22 su 22 sul codice, 5 su 5 sulle correzioni della revisione. Cinque in tutto erano vive al primo giro: aggiunte le prove (i comandi che creano il file prima della richiesta; la
  cartella dei dati che manca; il giornale che si ferma mentre `serve` è sospeso).
- **`scripts/check`** su `0ddf6c5`: 0 in 563 s. **CI di prova** sullo stesso commit: verde (52682584753), con il secondo `serve` e systemd vero (`TestRipresaConSystemdVero`, punto 1b, 263 s in tutto).
- **Banco** unico per 284 e 285, verde su `0ddf6c5`: 133 scenari HTTP (1775 passi) e 62 nel browser (124 viste), inattese 0. 1936 secondi contro i 1940 della 283; memoria disponibile mai sotto 70 GB.
  Esito uguale a quello della 283 tranne gli orari; impronta di `esito.json`: `812e52c8d6dd`.
