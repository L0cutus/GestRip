# 272 — Dopo un ritorno nessuna versione parte se il disco non conferma il cambio

- **Via:** coordinatore, 29/12/2026. **Decisione:** D-269 (parte A di tre). **Voce:** 55. **Rischio:** alto (aiutante, database dei clienti).
- **Modello:** Opus. Revisione: Codex, primo giro 2 alte e 1 bassa che c'erano già, 1 media e 2 basse nuove; nuove corrette. Secondo giro: «si unisce», 3 basse corrette.

## Cosa cambia
- Prima: nel ritorno automatico, nel torna-indietro e nel rientro il servizio partiva anche se il cambio di `current` non era sicuro sul disco. Dopo un blackout `current` poteva
  tornare all'altra versione, con il database già scritto da questa.
- **Ora i tre giri usano la stessa funzione** (`scambiaDopoIlDatabase`):
  - cambio sicuro: si va avanti;
  - fsync caduto: se ne prova un secondo. Riesce: si va avanti, ma l'esito e il registro dicono che il disco ha sbagliato una scrittura e va controllato. Cade: **non parte niente**;
  - cambio non fatto: fermo, come prima;
  - errore sconosciuto con `current` già cambiato: fermo, prima si andava avanti. Per contratto quell'errore vuol dire che la chiamata non ha cambiato `current`, quindi è un quadro
    che non si spiega. `current` illeggibile: fermo, come prima, ma ora l'esito dice che la versione è incerta.
- In questi dubbi l'aiutante ferma di nuovo il servizio: qualcuno può averlo avviato a mano nei secondi del cambio.
- Quando ci si ferma per un dubbio l'esito comincia con «versione corrente incerta»: `gestrip aggiorna` scrive «fallita senza ritorno» anche se in quel momento `current` è sulla versione di
  prima. Torna-indietro e rientro ci arrivavano già, perché i dati messi da parte sono nell'esito.
- `gestrip torna-indietro` riuscito con quella nota la scrive nel giornale e la mostra. Per l'aggiornamento il giornale porta già tutto il messaggio dell'aiutante.
- Il database non cambia mai per questa regola: è già quello della versione che doveva partire, e l'altro è già da parte.

## Limiti
- Con un disco che sbaglia due fsync GestRip resta fermo, dove prima partiva. Il titolare vede il fermo di sempre; il motivo è in `gestrip giornale stato`.
- Il secondo fsync può dire di sì senza che sia vero: per questo la nota resta anche quando si riparte.
- Se si blocca il disco **e** manca la corrente fra l'esito e la fine del giornale, il giornale lo chiude `serve` senza la nota: resta in `stato.json` e nel registro.
- Nel ritorno automatico lavora l'aiutante della versione di prima: la regola vale dal primo aggiornamento fatto **da** questa versione.
- **C'era già, trovato da Codex:** nei secondi fra il database rimesso e «ritorno-in-corso» un avvio esterno del servizio (root a mano, o `needrestart` dopo un aggiornamento di Ubuntu) fa partire la versione nuova sul
  database di prima, perché per lei «nessun esito» è un permesso. Nel rientro quell'avvio passa prima del cambio confermato. Serve uno stato di passaggio che non autorizzi nessuno: voce 70, primo passo della parte B.
- **C'era già:** dopo un rientro con il cambio incerto la console aggiunge che il database è nella cartella messa da parte, mentre è già tornato al suo posto (il messaggio prima lo dice giusto). In lista.
- I blackout durante l'attesa o a metà ritorno restano fermi: parti B e C.

## Prove
- un cambio riuscito e 8 guasti per ognuno dei tre giri, con un disco finto che ricorda l'ultimo `current` durevole: nessuna versione parte se quello è un altro.
- `gestrip torna-indietro`: nota nel giornale e sullo schermo; «fallita senza ritorno» dovunque punti `current`.
- Prove vecchie cambiate: tre davano un errore senza nome a cambio già fatto e si aspettavano che si andasse avanti. Ora usano l'errore vero di quel caso
  (`ErrCollegamentoVecchio`); l'errore senza nome ha la sua riga fra i guasti, e ferma.
- Mutazioni: 24 su 24 uccise.
- Banco: non serve, `serve` e le pagine non cambiano.
- `scripts/check` 0 su `4d494a1` (353 voci, 301 chiuse, 0 rosse); `-race` verde su `internal/scambio` e `internal/aggiorna`; CI di prova verde (52461904228), con systemd vero.
