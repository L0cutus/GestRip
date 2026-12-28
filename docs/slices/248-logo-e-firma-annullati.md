# 248 — Logo e firma annullati dal browser non sono un guasto (D-246, voce 62)

- **Via:** giro del 28/12/2026 (1ª slice). Perimetro approvato dal coordinatore prima del codice.
- **Voci dell'inventario:** nessuna cambia stato.
- **Modello:** implementatore e revisore su Opus.

## Difetto
Come le foto prima della D-245: se il browser cambia pagina mentre carica il logo, le icone del negozio o l'immagine della firma, nel
registro restava una riga ERROR come per un guasto. Per la firma c'era anche il testo dell'errore, che può contenere un percorso.

## Cosa cambia
- L'aiuto `fotoNonLetta` diventa generale, `letturaNonRiuscita`, con la stessa regola: solo se la richiesta è annullata **e** l'errore viene
  da lì resta una riga di debug, «lettura annullata dal browser», che in produzione non si vede. Tutto il resto è ERROR.
- Logo e icone (`marchio.go`): «tipo» resta quale immagine; il tipo dell'errore va in `errore_tipo`.
- Firma (`firma.go`, solo l'immagine): nel registro il tipo dell'errore al posto del testo, anche per i guasti veri.
- Le risposte non cambiano: 500 per il negozio, 404 per la firma, 503 per l'immagine guasta.

## File toccati
- `internal/web`: `foto.go`, `marchio.go`, `firma.go`; solo il nome dell'aiuto negli altri sette file delle foto. Test nuovo:
  `marchio_firma_annullate_test.go`; ritoccato `foto_annullata_test.go`.
- Documenti: voce 62, `docs/SVILUPPO.md`, questa ricevuta e la ripresa. Nello stesso commit l'esito della 217a del 27/12 (ricevuta 217a, voci
  54-57) e una nota nella ricevuta 247.

## Prove, revisione e mutazioni
- Rossi prima: 4 test su 5; il quinto (immagine guasta) era giustamente già verde.
- La firma non esce mai senza la riga d'audit: provato prima della lettura, in attesa e a metà della scrittura, e con l'audit guasto.
- Review: 0 alti, 0 medi, 3 bassi: un controllo di un test che non poteva fallire (corretto), i documenti (aggiornati), un limite qui sotto.
- Il revisore ha confrontato 105 risposte con il codice di prima: identiche, tolti data e id. 32.000 richieste annullate a caso: 0 righe ERROR
  (con il codice di prima, 8.845).
- Mutazioni: 38 valide, 36 uccise dal revisore. Delle 2 vive una cade con il test corretto (riprovata), l'altra è equivalente.
- **Banco:** giro s248 verde, 32 minuti, 0 differenze inattese e 0 errori, HTTP e browser (62 scenari). Serve a vedere che le risposte non
  cambiano, non a provare la correzione.

## Limiti
- Se l'annullamento arriva a riga d'audit appena scritta, la riga resta anche se l'immagine non parte (come prima). Il contrario non succede.
- Se la richiesta della firma si annulla durante il controllo della sessione la risposta è 500, non 404, senza riga ERROR (come prima).
- Le pagine hanno ancora lo stesso schema (voce 62).

## Per il manuale
Niente: nessun comportamento visibile cambia.
