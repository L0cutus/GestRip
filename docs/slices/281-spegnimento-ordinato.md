# 281 — Spegnere o riavviare il PC durante il controllo di una versione

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-280, voce 77. **Rischio:** alto.
- **Modello:** Opus (la sessione). **Revisione:** Codex, quattro giri (gli ultimi due insieme alla 280); i rilievi che potevano capitare da soli sono corretti, tranne il limite scritto nella 280.
  Il coordinatore ha letto tutto il codice.

## Cosa cambia
- **Il PC che si spegne vale come un blackout.** Prima l'aiutante riceveva il segnale, scriveva «fallito» e ci voleva chi aiuta con GestRip. Adesso non scrive niente e non avvia niente: alla
  riaccensione la prova della versione nuova la finisce la 280, il ritorno e il torna-indietro la 276.
- **Come lo sa:** `systemctl is-system-running` dice «stopping». Al più 5 secondi; ogni altra risposta, o nessuna, vale «no», e tutto va come prima. Il segnale può uccidere anche questa domanda: senza risposta si rifà.
- **Anche senza segnale:** systemd può fermare GestRip un attimo prima di avvisare l'aiutante. Una versione che risulta fallita mentre il PC si spegne non è una versione guasta: niente
  ritorno e niente rientro.
- **Non cambia** chi ferma solo l'aiutante (il comando è vivo e aspetta un esito), il rientro, e tutto quello che viene prima del cambio di `current`.

## Limiti
- «stopping» provato in contenitori con systemd 252 e 255 (`is-system-running` da un'unità che ha ricevuto SIGTERM), non su un PC vero che si spegne.
- Se systemd non risponde in 5 secondi vale il comportamento di prima della 281: «fallito», oppure un ritorno o un rientro.
- Un torna-indietro verso una versione senza la 276 non si finisce da solo: alla riaccensione gira il suo aiutante. Come nella 276.

## Prove
- Segnale e versione già fermata, con il PC che si spegne: prova della nuova, ritorno automatico, torna-indietro e le due riprese; poi la riaccensione, che finisce da sola.
- Segnale prima dell'avvio e prima del cambio di `current`. Le prove di sempre valgono con il PC che non si spegne.
- **Mutazioni:** una quarantina, tutte prese tranne una equivalente.
- Suite intere, `-race`, `scripts/check` e banco: con la 280. **CI di prova** verde su `ac1504d` (52608432109), con i passi di systemd eseguiti.
