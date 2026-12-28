# 251 — Il dipendente che dimentica la password: la strada è nel manuale (voce 36)

- **Via:** giro del 28/12/2026 (4ª slice). Perimetro approvato dal coordinatore prima del codice. Nessuna decisione nuova.
- **Voci dell'inventario:** nessuna cambia stato. **Codice di produzione:** nessuna riga. **Banco:** non serve.
- **Modello:** capo-slice su Opus, senza sottoagenti e senza revisore separato: un test e un paragrafo.

## Cosa cambia
Il manuale diceva solo «lo dice al titolare». La strada c'era già: il titolare disattiva l'account e invita di nuovo la stessa email; il
dipendente apre il link e sceglie una password nuova. Funziona perché l'email è unica solo fra gli account attivi.
- **Standalone** (commit `302439d`): stesso comportamento, letto nel codice e nel suo test «an address freed by a deactivation can be given to
  somebody again».
- **Go:** `TestDipendenteDimenticaLaPassword` fa tutto dalle pagine: invito rifiutato finché l'account è attivo, disattivazione, invito,
  password nuova, accesso. La sessione e la password di prima non valgono più; l'account di prima resta fra i disattivati.
- **Lavoro già fatto:** la storia delle buste e il registro delle attività tengono l'email come testo, non il numero dell'account: resta tutto
  sotto la stessa email. Letto nelle migrazioni e nel codice.

## File toccati
`docs/manuale/14-amministrazione.md`, `internal/web/password_dipendente_test.go` (nuovo), voce 36, questa ricevuta e la ripresa.

## Prove e mutazioni
Mutazioni 4 valide, 4 uccise: l'invito guarda anche i disattivati, l'accesso anche, «Disattiva» non chiude, la sessione di un disattivato vale.

## Limiti
Nel registro le righe di prima e di dopo portano la stessa email: i due account lì non si distinguono.

## Per il manuale
Fatto: cap. 14, «La password dimenticata».
