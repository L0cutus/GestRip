# 263 — Le letture rimaste fuori dalla 257 seguono la stessa regola nel registro

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia B. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-258.
- **Voce:** 62 di `docs/domande-aperte.md`. **Inventario:** nessuna voce cambia stato.
- **Modello:** implementatore Opus, revisore Codex (gpt-6.3-astra) in sola lettura.

## Cosa cambia
Solo il registro del programma; le risposte sono identiche. Annullate dal browser queste letture non sono più un errore, e un guasto lascia una riga
ERROR con messaggio fisso, tipo e codici:
- documento di cortesia: tolto il testo dell'errore, che poteva contenere percorsi;
- sessione, busta nuova, scheda, modifica e account: prima un guasto non lasciava nessuna riga;
- conferma dell'email dal link (solo il GET), etichette prima della stampa, reinvio del lotto, riletture nel pannello QR e negli avvisi Telegram;
- dettato e trascrizione: un annullamento si ignora solo se è della richiesta. Una scadenza del servizio AI ora è ERROR; prima non lasciava righe.

## File toccati
Quindici file di `internal/web`; test nuovo `letture_rimaste_annullate_test.go`, ritoccati quattro.

## Prove e mutazioni
- Quindici letture, ognuna annullata, scaduta, annullata con un guasto, con un annullamento non suo e con un guasto; testo riconoscibile nell'errore.
- 137 risposte confrontate con il commit di partenza: identiche, tolti i valori a caso.
- Mutazioni dell'implementatore: 22, tutte prese.
- Revisione di Codex: si unisce, 0 alte, 1 media e 3 basse, tutte sui test. Tre corretti: numero esatto delle righe di debug e di errore, e il token
  controllato anche prima di azzerare il registro. Il confronto completo delle risposte resta quello fatto a parte.
- Banco: verde il 28/12, insieme alla 256 (195 scenari: 133 HTTP e 62 nel browser; differenze inattese 0, errori 0, non provati 0), 31 minuti.

## Limiti, in lista (voce 62)
- Documento di cortesia: con una foto guasta il registro non dice quale.
- Ancora mute per un guasto vero: la busta ridisegnata dopo «Genera busta» (tre punti) e l'elenco degli account in `inviti.go`.

## Per il manuale
Niente: cambia solo il registro del programma.
