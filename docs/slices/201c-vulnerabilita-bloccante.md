# 201c — Controllo delle vulnerabilità bloccante nella CI

- **Via:** di Stefano del 16/12/2026, scritto nel pannello del coordinatore: «sì, rendi bloccante il controllo
  vulnerabilità». Conta nel tetto di oggi.
- **Voci:** nessuna voce cambia stato. **Nessuna D nuova:** chiude la parte «non bloccante» della D-205.
- **Modelli:** lavoro fatto dal capo-slice (Opus), senza sottoagenti.

## Cosa cambia
- `.github/workflows/ci.yml`, job `vulnerabilita`: tolto `continue-on-error: true` e aggiornato il commento. Adesso un
  job rosso fa rossa tutta la CI.
- `docs/SVILUPPO.md`, «govulncheck (D-196)»: quando il job fallisce, cosa vuol dire e cosa fare.
  - Fallisce solo per una vulnerabilità nel codice chiamato. GO-2026-5932, su `x/crypto/openpgp` che non importiamo,
    compare nel testo ma non fa fallire.
  - Se diventa rosso si legge il rapporto con `-show verbose`. Se c'è la correzione, si fa una slice di aggiornamento
    come la 201a. Se non c'è, si porta il caso al coordinatore e a Stefano.
  - **Mai** rimettere `continue-on-error`, né escludere un pacchetto di nascosto.

## Prova
- La prova è la CI di questo commit: il job `vulnerabilita` deve girare **senza** `continue-on-error` ed essere verde.
  Con la 201a era già verde (go1.27.5, x/crypto 0.56.0, 0 vulnerabilità chiamate).
- Niente banco: non cambia il programma.
