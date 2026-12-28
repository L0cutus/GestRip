# 267 — Il negozio finto per la demo

- **Via:** C-127 (Stefano, 28/12/2026), solo programma. **Decisione:** D-263, prima di tre slice (268 modo demo, 270 file del server).
- **Banco:** non serve: nessun file di `internal/` o `cmd/` è cambiato.
- **Modello:** implementatore Codex; revisione Opus con una correzione (ritardi).

## Cosa fa
`tools/negoziofinto` crea una cartella dei dati nuova con 40 buste in tutti gli stati, 4 artigiani, 3 oreficerie, 8 vendite, 10 disegni al posto delle foto e due utenti. Uso nel
suo `README.md`. I dati passano dalle funzioni vere con un orologio finto che va solo avanti: nessun `INSERT` diretto. Stesso `-adesso`, stesse righe, esclusi token e hash.

- Nomi inventati, email solo su `example.invalid`, **telefoni tutti vuoti**: la convalida non è cambiata.
- La password del titolare è casuale e non si stampa né si scrive: nella demo quell'account non si usa.
- Poche buste in ritardo (da 1 a 5, una prova lo controlla): la prima versione ne aveva 12.
- Il segno «negozio finto» è `PRAGMA application_id = 0x46494E54`: niente migrazioni. Lo leggerà la 268.
- Interrotto a metà: resta `media/` senza `gestrip.db`, e `serve` si ferma già su quello.

## Limiti
- Il segno distingue i dati creati da questo comando. Non è una protezione: chi scrive il database lo può cambiare.
- Le foto sono disegni. Con `-foto` si usano altre immagini; il comando non può sapere se sono vere.
- Senza il modo demo della 268 questi dati **non** vanno messi in linea: invii, caricamenti e impostazioni sono quelli del programma normale.

## Prove
`go test ./tools/negoziofinto/` (3,5 s): integrità e chiavi esterne, tutti gli stati, due creazioni uguali, email e telefoni in ogni colonna, password mai in chiaro, cartella
occupata lasciata intatta, foto guasta, pagine del dipendente e del cliente con risposta 200. A mano, sette valori di `-adesso`: 29 febbraio, cambi d'ora, Capodanno, fine mese.
