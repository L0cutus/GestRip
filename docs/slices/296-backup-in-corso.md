# Slice 296: «Backup in corso…» nella pagina Backup (D-308)

**Perché.** Dopo «Esegui adesso» la pagina Impostazioni → Backup mostrava ancora il riquadro rosso di prima, e per vedere l'esito bisognava ricaricarla.

- **Il segno.** `Notturno.InCorso()` dice quando è cominciato il backup che gira in questo processo, automatico o a mano. Si accende con il lucchetto preso, prima di rispondere a «Esegui adesso», e si
  spegne appena scritta la riga dello storico, o a ogni altra uscita (stop, panico, storico che non si scrive). La pulizia del server che segue può durare ore e non conta. È solo informativo: una prova elenca
  chi lo legge nel programma, cioè lo stato e la pagina.
- **Che cosa si nasconde.** Mentre gira, solo «ultimo backup non riuscito» e «backup vecchio». Chiavetta, orologio, prova di ripristino, media rovinati e copia remota restano rossi sotto «Backup in corso…». Con il
  database rovinato resta tutto. `Problemi` e `Allarme` non cambiano: banner e avvisi sono quelli di prima.
- **I rimandi.** Sulla pagina «Il motivo è nella pagina Backup» diventa «Il motivo è qui sotto, in «Ultimi backup»», e così gli altri rimandi. È un metodo (`TestoDellaPagina`), non un campo in più in `Problema`. Vale
  anche per i motivi già scritti nello storico.
- **L'aggiornamento.** `app.js` rilegge la pagina ogni 3 secondi, una lettura alla volta, e all'esito cambia solo stato, dati e storico. I moduli e il fuoco restano dove sono. `aria-live` sta sul solo riquadro dello
  stato. Si ferma se la risposta non è la pagina Backup; senza rete, o con lo stato che non si legge, riprova, e dopo 5 volte di fila mostra «Per vedere com'è andata, ricarica la pagina.». La stessa riga si vede senza JavaScript.
- **I messaggi.** La rilettura manda `X-GestRip-Rilettura`: il server non consuma i messaggi che aspettano la pagina di un'altra scheda.

**Limiti.**
- `gestrip backup` lanciato da console è un altro processo: la pagina non lo vede in corso.
- Durante la pulizia del server dopo l'esito, «Esegui adesso» risponde ancora «Un backup è già in corso», come prima.
- Una lettura dello stato partita dal banner prima del clic può essere usata dalla pagina. Se il backup comincia e finisce tutto dentro quella lettura, la pagina mostra lo stato vecchio finché non la si ricarica. C'era già.

**Prove.** `in_corso_linux_test.go`, `TestPaginaBackupInCorso`, un controllo in più in `TestDiPrimaDopoAverRegistratoTutto`. Mutazioni: 20 su 20 uccise. In Chrome vero, con un backup finto e dati inventati, 30 verifiche: esito buono e
cattivo, moduli scritti a metà, risposta lenta, rete assente, sessione scaduta, pagina di blocco, senza JavaScript. Nella suite `app.js` è controllato solo per tre righe del sorgente: il comportamento l'ha provato Chrome, a mano.

**Revisione.** Codex, un giro: 2 alti, 2 medi e 2 bassi. Corretti cinque, non riletti; il quarto è il terzo limite qui sopra.

**Da fare prima di main:** la figura `11-backup-pagina-desktop`, insieme a quelle della 295. Serve il banco.

**Per il manuale:** capitolo 11, lo stato e «Esegui adesso».
