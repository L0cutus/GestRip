# 253 — A tempo scaduto la richiesta di scambio tolta dal comando non ricompare dopo un blackout

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia A. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-250.
- **Voce:** 56 di `docs/domande-aperte.md`, parte del comando. **Banco:** non serve, il diff non tocca `serve`, pagine o rotte.
- **Modello:** implementatore Opus, revisore Codex (gpt-6.3-astra) in sola lettura.

## Cosa cambia
`gestrip aggiorna` e `gestrip torna-indietro` aspettano l'esito dell'aiutante. A tempo scaduto chiudevano il giornale e toglievano `richiesta.json`,
ma senza rendere durevole la cancellazione: dopo un blackout il file poteva ricomparire e far ripartire lo scambio. Ora, dopo la rimozione, c'è un
solo fsync della cartella, anche se il file era già sparito. La funzione è una sola per i due comandi (`attendiEsito`).
Se la rimozione fallisce non si fa l'fsync e il messaggio è quello di prima. Se fallisce l'fsync, il motivo si aggiunge in coda. L'uscita resta 3.

## File toccati
`cmd/gestrip/aggiorna.go`; test `attesa_durevole_linux_test.go` (nuovo), `aggiorna_linux_test.go`, `torna_indietro_linux_test.go`; D-250, voce 56,
questa ricevuta.

## Prove e mutazioni
- Test per tutti e due i comandi: richiesta presente, già sparita, rimozione fallita, fsync fallito, giornale e fsync falliti insieme, esito in
  tempo, attesa interrotta. Controllano ordine, uscita e testo intero.
- Mutazioni dell'implementatore: 14 valide, 14 uccise.
- Revisione di Codex, solo lettura (la sandbox non lascia compilare): 0 alte, 2 medie, 3 basse. Corretta: il test dell'attesa interrotta ora
  vuole uscita 3 e giornale ancora aperto. In lista (voce 56): la corsa con un aiutante che ha già aperto la richiesta, che c'era già.
  Non corrette: la cartella `scambio/` sostituita fra rimozione e fsync (la crea l'installazione, nessuno la cambia da sé) e il `Sync` dentro
  `sincronizzaCartella`, che nessun test vede se sparisce.

## Limiti
- Gli errori sono finti: la tenuta a un blackout vero è ragionata, non provata.
- Fsync fallito e subito dopo un blackout: la richiesta può ancora ricomparire (voce 56; il rimedio è la D-249, slice 255).

## Per il manuale
Niente: cambia solo la coda di un messaggio per il tecnico, in un caso di guasto.
