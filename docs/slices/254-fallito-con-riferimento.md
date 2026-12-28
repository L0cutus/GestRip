# 254 — Un ritorno indietro fermato dalla pulizia si può riprovare e non copre un «rientrato»

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia A. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-251.
- **Voce:** 56 di `docs/domande-aperte.md`. **Banco:** non serve, il diff non tocca `serve`, pagine o rotte.
- **Modello:** implementatore Opus, revisore Codex (gpt-6.3-astra) in sola lettura.

## Cosa cambia
Solo per il torna-indietro, nell'aiutante. Se la pulizia delle cartelle temporanee non riesce, si legge `current` e si controlla l'aggiornamento di
riferimento prima di scrivere «fallito»: l'esito lo porta e il comando si può ripetere. Con `current` illeggibile il «fallito» resta senza riferimento.
Dopo «rientrato» o «rientro-in-corso» con lo stesso riferimento non si scrive niente, in nessuno dei casi, nemmeno se `current` manca.
Cambio di comportamento: con `current` assente dopo «rientrato» prima si scriveva «fallito», ora niente, e il motivo resta nel giornale di systemd.
Gli aggiornamenti normali non cambiano.

## File toccati
In `internal/scambio`: `flusso.go`, `torna_indietro_linux.go`, `sistema_altri.go`; test nuovo `torna_indietro_pulizia_linux_test.go`.

## Prove e mutazioni
- Tre guasti per dieci stati precedenti, con fsync riuscito o caduto. Gli aggiornamenti normali passano identici anche sul codice di prima.
- Mutazioni dell'implementatore: 16 valide, 16 uccise.
- Revisione: 1 alta, 2 medie, 2 basse. L'alta (la stessa richiesta ricomparsa potrebbe rimettere il database vecchio) la chiude la 255, pubblicata
  insieme. Corretti i test che riprovavano con lo stesso id e i casi mancanti. In lista, voce 56, l'errore passeggero di lettura dello stato.

## Correzione alla 253
La voce 56 diceva che l'attesa del comando è di 60 minuti: sono 110 (`tempoAttesaEsito`). 60 è solo il valore dei test.

## Per il manuale
Niente.
