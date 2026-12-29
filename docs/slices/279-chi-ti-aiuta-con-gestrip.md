# 279 — «Chi ti aiuta con GestRip» al posto di «il tecnico»

- **Via:** coordinatore, 29/12/2026. **Decisione:** D-277 (C-137, sì di Stefano). **Rischio:** basso, soli testi.
- **Modello:** Opus. **Revisione:** coordinatore, su tutte le frasi e sulla riga di logica: approvata con tre ritocchi, fatti. Niente Codex.

## Cosa cambia
- **«il tecnico» e «chi ha installato GestRip»** diventano «chi ti aiuta con GestRip» in pagine, messaggi, console e manuale (capitoli 7, 9, 10, 11, 14, 15 e glossario).
  «Si fa a mano con il tecnico» diventa «si fa a mano, insieme a chi ti aiuta con GestRip».
- **Senza doppioni:** «GestRip non riparte finché non controlla chi ti aiuta»; «chiama chi ti aiuta con GestRip: deve lanciare questo comando».
- **«Aspetta un paio di minuti»** diventa «aspetta 20 minuti» nel messaggio del registro e nel manuale, come dice già la pagina di blocco.
- **La frase sulla chiavetta piena** è l'unica che il programma riconosce (`reDiPrima`): accetta anche le parole vecchie, che restano nei motivi già registrati.

## Cosa resta
- Commenti del codice, unità systemd, `deploy/README.md`; «cookie tecnici», «codice tecnico», «nome tecnico», «termine tecnico»: altro significato.
- «Chi installa» nel manuale, dove parla di chi prepara il PC la prima volta.
- I messaggi già salvati in un giornale, nello stato o nel registro dei backup si vedono con le parole con cui sono nati.

## Prove
- Prove dei pacchetti toccati verdi con le frasi nuove; prova nuova: i motivi registrati con le parole vecchie si riconoscono ancora.
- Banco: nessuno suo, la copre quello della parte C (coordinatore). Le figure 15.1-15.4 del manuale si rifanno lì (`da-scrivere.md`).
- «Aggiornamenti» e «Torna alla versione di prima» rese a 390 e 1366 pixel con dati finti: le frasi nuove non escono dai riquadri. Trovata la tabella della voce 79, che c'era già.
- `scripts/check` 0 e CI di main: vedi la ripresa.
