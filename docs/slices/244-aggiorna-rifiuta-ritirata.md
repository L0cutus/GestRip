# 244 — `gestrip aggiorna` rifiuta una versione ritirata (T5.3, D-244, voce 61)

- **Via:** giro del 27/12/2026 (1ª slice). Perimetro approvato dal coordinatore prima del codice.
- **Voci dell'inventario:** nessuna cambia stato.
- **Modello:** implementatore e revisore su Opus. **Banco:** non serve, nessuna pagina o rotta cambia.

## Difetto
Un arresto fra il ritiro di una versione e lo svuotamento lascia `.ritirata-<versione>` come pacchetto intero: `gestrip aggiorna`,
con quel percorso scritto a mano, la installava. Era il resto della voce 61, lasciato in lista dalla 243.

## Cosa cambia
- Subito dopo il lucchetto dei download, e prima di verifica, giornale, backup e richiesta all'aiutante, `gestrip aggiorna` si ferma:
  «la versione in … è stata ritirata e non si installa. Aspetta il prossimo aggiornamento. Non ho toccato niente».
- Vale con barra finale, percorso relativo, «..», sottocartella e collegamenti simbolici: il confronto usa il percorso risolto, lo
  stesso del lucchetto.
- Come prima: pacchetti fuori dai download (anche con quel nome), versioni non ritirate, percorsi che non esistono, lucchetto
  occupato, `gestrip notte`.
- Un collegamento diretto a una ritirata, prima rifiutato come «collegamento simbolico», ora dice che è ritirata.

## File toccati
- `internal/aggiornamenti/aggiornamenti.go` (`SottoRitirata`; il prefisso resta in un posto solo), `cmd/gestrip/aggiornamenti.go`,
  `cmd/gestrip/aggiorna.go`.
- Test nuovi: `cmd/gestrip/aggiorna_ritirata_linux_test.go`, `internal/aggiornamenti/ritirata_test.go`.
- Documenti: voce 61, `docs/SVILUPPO.md`, manuale cap. 15, questa ricevuta e la ripresa.

## Prove, revisione e mutazioni
- Test rossi prima: in 7 forme del percorso su 8 l'installazione arrivava fino all'aiutante finto; l'ottava era rifiutata con un
  altro messaggio.
- Review: 0 alti, 0 medi, 5 bassi. Corretti limiti, documenti e un test mancante; le due corse restano scritte come limiti.
- Mutazioni: 15 valide, 13 uccise dal revisore. Delle 2 vive una è equivalente; l'altra (dati raggiunti da un collegamento) cade con
  il test nuovo, riprovata.

## Limiti
- Una copia o una rinomina fatta a mano non si riconosce e si installa, anche dentro i download.
- Il percorso `.ritirata-…` scritto un istante prima che il ritiro lo crei, o un collegamento cambiato fra controllo e installazione,
  passano (riprodotti; il secondo vuole un'azione voluta dell'utente del servizio).

**Non provato:** aiutante vero.

## Per il manuale
- Una versione scaricata da internet e poi ritirata non si installa con `gestrip aggiorna`: il comando lo dice e si aspetta il prossimo
  aggiornamento (già nel cap. 15).
