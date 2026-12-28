# 257 — Le pagine chiuse a metà dal browser non lasciano più un errore nel registro

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia B. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-253.
- **Voce:** 62 di `docs/domande-aperte.md`. **Inventario:** nessuna voce cambia stato.
- **Modello:** implementatore Opus, revisore Codex (gpt-6.3-astra) in sola lettura, due giri.

## Cosa cambia
La regola della D-245 (foto) e della D-246 (logo, icone, firma) vale ora per le pagine, i PDF e la ricerca con il QR: 131 righe ERROR di lettura più
quella di `cercaQR` passano da `letturaNonRiuscita`. Se il browser ha annullato la richiesta e l'errore viene solo da lì, resta una riga di debug.
Tutto il resto è ERROR: guasti, scadenze, e anche un annullamento unito a un guasto. La riga porta il messaggio, il tipo e i codici (SQLite, errore di
sistema), mai il testo dell'errore. Le risposte non cambiano.
Dentro la regola ci sono anche le letture che scrivono la loro riga d'audit e la pagina pubblica del lotto, che può chiudere il lotto: annullate a
metà, la transazione torna indietro. La chiusura del lotto si rifà alla lettura dopo.

## File toccati
Circa 65 file di `internal/web` (quasi tutti una chiamata al posto di un'altra); l'aiuto in `foto.go`. Test nuovi:
`letture_annullate_statico_test.go` (nessuna lettura con ERROR diretto, eccezioni motivate riga per riga) e `pagine_annullate_test.go`.

## Prove e mutazioni
- Risposte prima e dopo confrontate su 45 richieste: identiche, tolti data, id e cookie.
- Prova casuale: 14.000 GET, 11.429 annullate. Restano ERROR solo le due pulizie dentro `/handovers` e `/ready-lots`, volute, e pochissime di `/audit`.
- Database vero: un trigger annulla dentro la scrittura. Non resta la riga `repair.qr_lookup`; `chiuso_il` resta vuoto e la lettura dopo chiude il lotto.
- Mutazioni: 17 provate nei tre giri, tutte prese.
- Revisione: il primo giro ha trovato il guasto unito all'annullamento, che spariva dal registro (corretto), e due test poco fedeli (corretti). Il
  secondo solo casi che nessun punto del programma produce; ne è stato chiuso uno con un confronto più stretto.
- Banco: verde il 28/12 (195 scenari: 133 HTTP e 62 nel browser; differenze inattese 0, errori 0, non provati 0), 32 minuti.

## Limiti, in lista (voce 62)
- Fuori dal perimetro, alla slice 263: documento di cortesia (scrive il testo dell'errore), conferma dell'email dal link, etichette, reinvio del
  lotto, avvisi Telegram, dettato e trascrizione, e cinque letture che non lasciano nessuna riga nemmeno per un guasto vero.
- Un annullamento proprio durante il commit può dare `sql.ErrTxDone`, che resta ERROR (visto in `/audit`).
- La guardia vede gli ERROR diretti, non una lettura che non registra niente.

## Per il manuale
Niente: cambia solo il registro del programma.
