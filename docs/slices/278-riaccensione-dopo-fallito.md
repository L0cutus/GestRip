# 278 — L'aiutante riaccende GestRip dopo un «fallito», per la pagina di blocco

- **Via:** coordinatore, 29/12/2026. **Decisioni:** C-134, D-274, D-276, D-279. **Rischio:** alto.
- **Modello:** Opus. **Revisione:** Codex, primo giro «non si unisce» (1 alta e 1 media sulla procedura per il tecnico, 1 media sullo stato che sparisce, 3 basse): tutte corrette. Secondo giro «non si unisce» (1 alta: lo stato letto due volte; 1 media e 2 basse su procedura e prove): corrette. Terzo giro «si unisce» con 2 basse sulle prove, corrette. Coordinatore: letti codice e documenti, approvata; chieste due righe in più nella procedura, aggiunte.

## Cosa cambia
- **Dopo un «fallito» a servizio fermo** l'aiutante lo riaccende: la mattina dopo un aggiornamento non riuscito il browser mostra «GestRip è fermo» invece di «impossibile connettersi».
- **Un punto solo** (`dopoIlFallito`), alla fine del giro e della ripresa della 276, a lucchetti lasciati. Il giro tiene il conto delle fermate e degli avvii (`g.ferma`, `g.avvia`).
- **Resta spento** se l'esito non è scritto in modo durevole o non c'è più quando si rilegge, se l'ultima fermata non è riuscita, se `current` è incerto, non si legge o non si rende durevole.
- **La versione di prima che non risponde dopo un ritorno automatico finito** riparte davvero: il comando chiude «fallita con ritorno pulito». È quello che succede già riavviando il PC.
- **Il messaggio di `gestrip aggiorna`** in quel caso dice che l'aiutante può averlo già riacceso.
- **Manuale e `deploy/README.md`:** chi tocca i file ferma prima tutto, aiutante compreso, mette al sicuro sul disco e risolve per ultimo, perché dopo la risoluzione riparte da solo.

## Procedure controllate
- `deploy/README.md`, «Dati in movimento e ripristino da un backup»: ferma e disabilita tutto al punto 1; risolve al punto 5 sulla cartella già spostata. L'ordine va bene, aggiunta la spiegazione.
- Manuale cap. 15, `giornale risolvi`: non diceva di fermare il servizio. Aggiunto l'ordine in sei passi, con i comandi; la prova in CI (sotto) lo segue, senza il timer della notte.
- Manuale cap. 11 e `docs/guida-import.md`: scrivono in una cartella nuova, non in quella in uso.

## Limiti
- Se l'aiutante muore fra «fallito» e l'avvio il servizio resta spento fino al riavvio del PC.
- «fallito-prima» con lo stato non scritto lascia il servizio spento, come prima.
- I messaggi in `stato.json` dicono «servizio fermo»: è vero quando si scrivono (accettato).
- Un `systemctl stop gestrip-scambio` o lo spegnimento durante un torna-indietro porta a «fallito», e poi alla riaccensione; con il PC che si spegne systemd può rifiutarla.

## Prove
- Aiutante: tutti i giri che finiscono con «fallito», riacceso o no, una volta sola e con quale `current`; esito non scritto o non durevole, fermata non riuscita, `current` che manca o non durevole, avvio non riuscito;
  mai se il servizio non era stato fermato.
- `serve` su ogni «fallito» (aggiornamento e torna-indietro, `current` su una o l'altra versione, comando vivo, morto o che ha già chiuso): database uguale e mai aperto, nessuna seconda ripresa.
- `gestrip aggiorna` vivo mentre l'aiutante riaccende: `serve` aspetta la chiusura del giornale, il messaggio non dice che GestRip è spento, poi la versione di prima parte davvero.
- **systemd vero** (`TestRipresaConSystemdVero`, punto 5, solo in CI): un ritorno che non può cambiare `current`, l'aiutante vero scrive «fallito» e compare la pagina; poi la procedura del manuale. Eseguito e verde in CI su `d9ad877` (52563798992).
- **Mutazioni:** 20 su questo codice. Due vive all'inizio (il segnale dopo «fallito», il ritorno ripreso con `current` non cambiato): aggiunte le prove, adesso prese tutte.
- **`-race`** su scambio, cmd/gestrip e la pagina di blocco: zero corse. In cmd/gestrip cadono `TestBinarioStatico` e le due con il binario intero, come su main.
- **CI di prova** verde su `d9ad877` (52563798992). Dopo cambiano solo prove e documenti. `scripts/check` 0 su `d9ad877`.
- **Giro finale** su `27c65b7`: `scripts/check` 0, CI di prova verde con il punto 5 eseguito (52572691632).
- **Banco**, uno solo per 277 e 278, su `27c65b7`, 29/12/2026 sera: verde. Browser 62 scenari e 124 viste, 109 differenze attese, 0 inattese, 0 errori; 32 minuti. Dopo il banco solo documenti.
  Impronta di `esito.json` (sha256): `f7f3cffcd80992e7ce754487db05e90b88a238a405d8e974b5acb6edc6237ba5`.
