# 250 — La richiesta tolta dall'aiutante non ricompare dopo un blackout (voce 56, prima parte)

- **Via:** giro del 28/12/2026 (3ª slice). Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-247.
- **Voci dell'inventario:** nessuna cambia stato. **Banco:** non serve, il programma cambia solo in `internal/scambio`.
- **Modello:** Opus. Implementatore 181k token, circa 11 minuti; revisore indipendente 155k token, circa 6 minuti.

## Cosa cambia
L'aiutante legge `richiesta.json` e la toglie, ma non sincronizzava la cartella: dopo un blackout una richiesta già letta poteva ricomparire e
farlo ripartire. Ora c'è un solo `fsync` della cartella, prima di verifica, installazione, `current`, database e servizio.
- **Se fallisce solo l'`fsync`:** niente scambio, tutto come prima, esito «fallito» con il motivo; chi aspetta si chiude subito.
- **Torna-indietro:** l'esito porta l'aggiornamento di riferimento, così si può riprovare davvero. Dopo «rientrato» o «rientro-in-corso»
  non si scrive niente, per non coprire quell'esito (D-225).
- **Come prima:** con richiesta illeggibile, cartella che non va bene o richiesta che non si toglie non c'è esito; con il lucchetto occupato la
  richiesta resta.

## File toccati
- Programma, in `internal/scambio/`: `sistema_linux.go`, `flusso.go`, `scambio.go`, `torna_indietro_linux.go`, `sistema_altri.go`.
- Test: `internal/scambio/richiesta_durevole_linux_test.go` (nuovo), `ritorno_linux_test.go`, `ritorno_controlli_linux_test.go`,
  `cmd/gestrip/notte_linux_test.go`.
- Documenti: D-247, voce 56, questa ricevuta, la ripresa.

## Prove e revisione
- Test scritti prima e visti rossi. Verdi `internal/scambio` e `cmd/gestrip`; `internal/scambio` anche con `-race`, 3 ripetizioni.
- Revisione: 0 alte, 1 media fuori dalla D-247 (primo limite qui sotto), 4 basse. Corretto un commento; il resto è nei limiti o nella voce 56.
- Mutazioni: 33 valide. Al primo giro 25 uccise e 8 vive; rafforzati i test, 31 uccise e 2 equivalenti.
- `fsync` su una cartella aperta in sola lettura: provato dal revisore con quasi tutti i vincoli della unit, non da root con quella vera.

## Limiti
- `fsync` fallito e poi un blackout: la richiesta può ancora ricomparire ed essere eseguita (voce 56). Servono due guasti insieme.
- Dopo «rientrato» la console rifiuta prima di scrivere la richiesta. Se ne arrivasse una lo stesso e l'`fsync` fallisse, il comando
  aspetterebbe fino al tempo massimo, 110 minuti: accettato dal coordinatore.
- Se nemmeno lo stato si può scrivere (disco in sola lettura) non c'è esito, come per ogni altro.
- Un blackout vero non è provato. Il blackout fra scrittura e lettura della richiesta resta aperto (voce 56).

## Per il manuale
Niente: chi usa il programma vede un aggiornamento non riuscito, come già descritto.
