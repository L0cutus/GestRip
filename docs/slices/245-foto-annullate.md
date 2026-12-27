# 245 — Una foto annullata dal browser non è un guasto (D-245, voci 12 e 25)

- **Via:** giro del 27/12/2026 (2ª slice). Perimetro approvato dal coordinatore prima del codice.
- **Voci dell'inventario:** nessuna cambia stato.
- **Modello:** indagine, implementatore e revisore su Opus.

## Difetto
Se il browser cambia pagina mentre chiede una foto, la richiesta si annulla. Il programma lo trattava come un guasto: ERROR «foto non
letta» nel registro, senza la causa. Nel giro s213b le righe erano 9, tutte accanto a un cambio di pagina. Per la voce 12 la causa è
**dedotta** dalla stessa sequenza di richieste: il registro di quel giro non c'è più.

## Cosa cambia
- Un aiuto comune, `fotoNonLetta`, per gli otto gestori delle foto (buste, vendite, cliente, link storici, artigiano, lotto, garanzie
  `/w/` e `/g/`).
- Richiesta annullata **e** errore che viene da lì: nessuna riga ERROR, solo una di debug, che in produzione non si vede.
- Ogni altro errore resta ERROR, con il messaggio di prima e in più il tipo dell'errore; mai il testo, token, nomi o percorsi.
- Stati, testi, intestazioni, righe d'audit e limiti sono quelli di prima: anche l'annullata resta 500 (D-100 compresa).

## File toccati
- `internal/web`: `foto.go` (l'aiuto) e una riga in `artigiano.go`, `lotto_pubblico.go`, `pagina_cliente.go`, `pagina_storica.go`,
  `vendita_foto.go`, `garanzia_pubblica.go`, `garanzia_flask.go`. Test nuovo: `foto_annullata_test.go`.
- Documenti: voci 12, 25 e 62 (nuova), `docs/SVILUPPO.md`, questa ricevuta e la ripresa.

## Prove, revisione e mutazioni
- Rossi prima su tutte e nove le rotte, durante la miniatura, in attesa della scrittura, a metà di una query e con un client vero.
- Misurato sul driver di SQLite: un annullamento dà sempre `context.Canceled`, mai un codice suo.
- Restano ERROR e 500: scadenza, audit guasto, guasto diverso su una richiesta annullata, annullamento che non è della richiesta.
- Review: 0 alti, 0 medi, 6 bassi. Rafforzato il test sulla riga di debug; gli altri sono limiti scritti. 21.600 richieste annullate a
  istanti casuali: nessuna riga ERROR.
- Mutazioni: 31 valide, 28 uccise dal revisore. Delle 3 vive, 2 cadono con il test rafforzato (riprovate), 1 è equivalente.
- **Banco:** giro s245 verde, 30 minuti: HTTP 133 scenari e browser 62, 0 differenze inattese, 0 errori. Serviva a vedere che le risposte
  non cambiano, non a provare la correzione. Nel registro del Go: 6 foto con 500, 0 righe «foto non letta» e 0 righe ERROR in tutto.

## Limiti
- Se l'annullamento arriva mentre SQLite scrive la riga d'audit, la riga può restare anche se la foto non parte (come prima).
- Se il database è bloccato e il browser rinuncia ad aspettare, la richiesta conta come annullata: la riga ERROR di prima non c'è più.
- Il tipo dell'errore non dice il codice di SQLite.
- Il logo, l'immagine della firma e le pagine hanno ancora lo stesso schema (voce 62).

## Per il manuale
Niente: nessun comportamento visibile cambia.
