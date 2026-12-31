# Slice 295: l'aspetto delle pagine prima dell'accesso (D-307)

Solo classi e stile. Testi, id, name, action, autocomplete, token, rotte e JavaScript non cambiano.

**Perché.** Il 31/12/2026 Stefano ha trovato «Crea il titolare» scarna, con etichette e campi in fila. La richiesta supera il «vanno bene così» dell'8/12 scritto nella ricevuta della 177.

- `configura.html`, `login.html`, `invito.html` e `reset.html`, con tutte le varianti (link non valido, errore, richiesta inviata): classe `accesso` su `<main>`, che diventa un
  riquadro stretto con l'etichetta sopra il campo e un campo per riga. Campi, pulsanti e link alti almeno 44 pixel.
- Riusati `.gs-btn-applica` e `.gs-btn-nuova` per i pulsanti e `.flash-errore` per gli errori. Il resto è un blocco in fondo ad `app.css`.
- **Tema scuro:** segue il dispositivo, con `prefers-color-scheme`, solo su queste pagine. È in più rispetto allo standalone, dove sono sempre chiare. Sta in un blocco a sé, facile da togliere. Un
  browser che non conosce `:has()` le mostra chiare.

**Prove.** `TestAspettoPrimaDellAccesso`: classi in ogni variante, e moduli con gli stessi campi e attributi di prima. Tre controlli già esistenti fissavano il paragrafo dell'errore
senza classe: aggiornati. Foto prima e dopo di 13 varianti, telefono e PC, chiaro e scuro, con Chrome e dati inventati; nessuna pagina scorre di lato.

**Revisione.** Codex, un giro: 2 medi e 2 bassi. Corretti: bordo scuro ai pulsanti, due commenti superati (uno in `guscio.go`) e la prova, che ora guarda anche etichette, link e token. La prova legge pagine e foglio, non lo
stile disegnato: quello si è guardato a occhio nelle foto. Non corretto, perché c'era già e vale per tutte le pagine: nel modo demo, con lo zoom al 400%, la fascia in alto può coprire il controllo
attivo (letto nel CSS, non provato).

**Banco e figure:** insieme alla 296, nella sua ricevuta. Rifatte le cinque figure del capitolo 14 che mostrano queste pagine. La fascia demo è la voce 105 di `docs/domande-aperte.md`.

**Per il manuale:** solo le figure.
