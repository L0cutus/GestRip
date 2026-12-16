# 201b — `banco manuale` di nuovo funzionante con la CSP della 200

- **Via:** di Stefano del 16/12/2026, scritto nel pannello del coordinatore («1. ok 2. ok 3. ok»): prima slice del
  giro di oggi, dopo il via dell'Orchestratore («proviamo a riprendere le slice»).
- **Perché:** dalla slice 200 le pagine del Go hanno `style-src 'self'`. Lo script delle schermate
  (`tools/banco/browser/manuale.mjs`) inietta un po' di CSS con `page.addStyleTag`, per nascondere il pulsante flottante
  e fermare la barra «indietro». Il browser lo bloccava, e `banco manuale` si fermava su ogni schermata (trovato nella
  201a).
- **Voci:** nessuna voce cambia stato. **Nessuna D nuova.** Il programma non cambia.
- **Modelli:** lavoro fatto dal capo-slice (Opus), senza sottoagenti.

## Cosa cambia
- `tools/banco/browser/manuale.mjs`: `bypassCSP: true` nel `newContext` di Playwright (l'unico dello script), con una
  riga di commento. Solo lì. Il banco del confronto (`banco.mjs`) non cambia: lì la CSP resta applicata, come per un
  utente vero.

## Prova
- **`banco manuale`** su un'istanza `man` nuova, con due schermate in una cartella temporanea:
  - `03-foto-scheda-desktop.png`;
  - `03-foto-nuova-telefono.png`, quella con il pulsante flottante che il CSS iniettato nasconde.
- **Esito:** uscita 0, 15 s, memoria minima 48 GB. Le 2 PNG sono **identiche al byte** a quelle di `docs/manuale/img`.
- Nella 201a la stessa modifica, provata su una copia, aveva rifatto identiche al byte le 4 schermate della copia
  remota.
- **Test Go dello script:** `go test -run Manuale ./tools/banco` è verde. `TestSchermateDelRepo` legge `manuale.mjs`
  solo per i nomi delle ricette. Il check completo non l'ho rilanciato in locale perché il codice Go non cambia; lo fa
  la CI al push.
