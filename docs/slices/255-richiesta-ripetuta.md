# 255 — L'aiutante non esegue due volte la stessa richiesta

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia A. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-249.
- **Voce:** 56 di `docs/domande-aperte.md`. **Banco:** non serve, il diff non tocca `serve`, pagine o rotte. Pubblicata insieme a 254 e 264.
- **Modello:** implementatore Opus, revisore Codex (gpt-6.3-astra) in sola lettura, sul diff della 254 e della 255 insieme.

## Cosa cambia
Dopo un blackout `richiesta.json` può ricomparire anche a operazione chiusa. Ora l'aiutante confronta il suo id con quello dell'ultimo scambio in
stato.json, subito dopo averla letta: se è lo stesso, con qualunque esito, la toglie e si ferma. Servizio, database, `current` e stato restano come sono;
il motivo va nel giornale di systemd e l'uscita è 1. La unit non riparte da sola: è oneshot, senza `Restart`, e il file non c'è più.
Con lo stato assente o illeggibile si va avanti come prima. Letto nel codice: nessuna ripresa usa una seconda esecuzione con lo stesso id, e i due
comandi creano un id nuovo a ogni lancio.

## File toccati
`internal/scambio/flusso.go`; test nuovo `richiesta_ripetuta_linux_test.go`, ritoccati cinque (le riprove usano un id nuovo, come i comandi veri).

## Prove e mutazioni
- Due tipi di richiesta, sette esiti, cinque rami (tutto a posto, pulizia, `current`, fsync, pulizia e fsync): stato identico byte per byte.
- Il caso della revisione della 254: pulizia e fsync falliti, la stessa richiesta ricompare con la pulizia a posto. Non si esegue; con un id nuovo sì.
- Mutazioni dell'implementatore: 17 valide, 17 uccise.
- Revisione finale di Codex sulle tre slice insieme (254, 255, 264): si unisce. I giri sono nella ricevuta della 264.

## Limiti
- systemd e blackout veri non provati qui.
- Si confronta solo l'ultimo scambio registrato (voce 56). Pulizia e potatura girano prima della lettura, come a ogni giro.

## Per il manuale
Niente.
