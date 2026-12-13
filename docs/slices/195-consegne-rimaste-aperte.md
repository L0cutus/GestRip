# 195 — Consegne rimaste aperte dai giorni scorsi (D-188)

- **Decisione:** D-188 (Stefano, 12/12/2026, nel pannello del coordinatore: «non mi é mai capitato ma voglio che venga
  sistemato»; «Riprendi» porta la data a oggi: sì). Scelte tecniche del coordinatore: «Svuota» lascia la consegna vuota
  alla pulizia, non tocca le buste nel cestino, nessun audit, titolare e dipendente. Via **C-33** dell'Orchestratore
  (13/12 00:37, «Sì, parti stanotte»; impronta `1713182`).
- **Non è parità:** miglioramento solo Go. Lo standalone ha la stessa trappola (`workshop.ex` 650–683, 245–278).
- **Voci:** nessuna voce cambia stato (copertura 353, invariata). I test portano ART-05/06/07/10.
- **Modelli:** tutto Opus.
  - Implementazione e correzioni: ~168k token, ~25 min.
  - Prima review in sola lettura: ~74k token, ~4 min.
  - Review delle correzioni: ~64k token, ~4 min.
  - Mutazioni: ~85k token, ~10 min.
  - LSP: nessuna chiamata diretta. Ho usato grep e la lettura dei file; dall'editor sono arrivati solo avvisi vecchi
    del momento dello stash.

## Cosa cambia

- **`internal/buste/consegne.go`**
  - `ConsegneRimasteAperte` elenca le consegne con queste condizioni:
    - sono aperte;
    - non hanno nessuna busta uscita, contando anche quelle nel cestino;
    - sono state create prima della mezzanotte del negozio;
    - hanno almeno una busta fuori dal cestino.
    
    L'ordine è per id decrescente, come per «Sessioni aperte oggi».
  - `RiprendiConsegna` porta `creato_il` ad adesso. Se la consegna è già di oggi non fa niente.
  - `SvuotaConsegna` scollega le buste non uscite e fuori dal cestino, come «Rimuovi»; non tocca `artigiano_id`. Rifiuta
    una consegna di oggi. La consegna rimasta vuota la cancella la pulizia `PulisciConsegneVuote` alla GET seguente.
  - `consegnaSenzaUscite` fa il controllo nella transazione. `condSenzaUscite` è un pezzo comune: `condInRaccolta`
    ha la stessa SQL di prima.
- **`internal/web/consegne.go` e `pagine/consegne.html`**
  - Il riquadro «Rimaste aperte dai giorni scorsi» (`#handovers-open-past`) sta fra «Sessioni aperte oggi» e «Nuova
    consegna». Ogni riga mostra l'artigiano, «N buste», «aperta il 10/12 alle 15:04», «Riprendi» e «Svuota».
  - «Svuota» chiede conferma con «Le N buste tornano libere. Continuare?», oppure «La busta torna libera. Continuare?».
  - Rotte `POST /handovers/{id}/riprendi` e `/svuota`, per il personale.
  - Esito: «Consegna di X del 10/12 svuotata: N buste di nuovo libere».
  - Errore: «Consegna non più disponibile: è stata confermata, chiusa o ripresa.». Esce anche quando non si è liberata
    nessuna busta.
  - Il CSS è in `statici/app.css`.
- **Test**
  - `internal/buste/consegne_test.go`: elenco, Riprendi, Svuota e il confine del fuso, cioè ieri 23:30 a Roma contro
    oggi 00:30. Tutti con l'orologio finto.
  - `internal/web/consegne_test.go`: HTML delle righe, redirect, messaggi al singolare e al plurale, consegna
    confermata, consegna ripresa, doppio invio, 403 senza token. Tutti con un dipendente.
  - `ruoli_test.go`: due rotte D-188.
  - `internal/db/filtro_cestino_test.go`: le eccezioni, ognuna col suo motivo.
- **Documenti**
  - `docs/manuale/08-artigiani.md`: il riquadro nuovo e la sezione «Una consegna rimasta in raccolta» riscritta. Tolto
    il «conferma o svuota lo stesso giorno». Aggiunta l'eccezione delle due consegne di oggi per lo stesso artigiano
    («Apri sessione» riapre quella nata oggi).
  - `docs/SVILUPPO.md`: un punto accanto alle consegne della 077.

## Revisione

- **Prima review**
  - Nessuna ALTA.
  - 1 MEDIA: uno «Svuota» partito da una lista vecchia poteva svuotare una consegna appena ripresa da un collega.
    Corretta: ora rifiuta le consegne di oggi.
  - 3 BASSE, tutte corrette:
    - il messaggio «svuotata: 0 buste»;
    - il manuale, che diceva «riapre la più recente», mentre `ApriConsegna` ordina per id;
    - una riga lunga del manuale.
  - Aggiunto il test del confine del fuso.
- **Review delle correzioni**
  - Corrette e complete.
  - 1 BASSA: il manuale e un commento dicevano «non più disponibile» per una consegna già svuotata. Dopo la pulizia,
    però, quella consegna non c'è più e la pagina dice «Consegna non trovata.». Corretti tutti e due.

## Mutazioni

- Ne ho fatte 41: 39 uccise e 2 sopravvissute.
- M18 è sopravvissuta: con il controllo «di oggi» scritto `>` al posto di `>=` nessun test se ne accorgeva. Ho aggiunto
  un test con una consegna aperta esattamente a mezzanotte, che la uccide.
- M40 resta sopravvissuta: un errore di lettura del riquadro, se ignorato, fa uscire la pagina senza riquadro. Per
  provarlo servirebbe iniettare un guasto su una sola query, e le altre letture della pagina non hanno test del genere.
- Alla fine ho controllato che i file di produzione fossero identici a prima delle mutazioni, con md5.

## Banco

- **s195a**, sul codice prima della review: BANCO VERDE e BANCO BROWSER VERDE, 1837 s, memoria minima 21,6 GB.
- **s195b**, sul codice corretto: BANCO VERDE e BANCO BROWSER VERDE, 1868 s, memoria minima 23,0 GB. È il suo esito
  che passa a `scripts/check`.
- Dopo s195b sono cambiati solo i test, i documenti e un commento di `svuotaConsegna`, controllati con un diff sul
  codice di produzione.
- Il banco non ha uno scenario per questa slice. Per farne uno bisogna «invecchiare» una consegna, e il banco lavora
  solo via HTTP: non ha né un orologio finto né una preparazione SQL. La prova vera sono i test Go con l'orologio
  finto, come deciso con il coordinatore.

## In lista

- La data «aperta il 10/12» non ha l'anno. Una consegna dimenticata da più di un anno mostrerebbe solo giorno e mese.
- Dopo un doppio invio di «Svuota» la pagina mostra insieme l'esito del primo invio e l'errore del secondo.
- La figura del riquadro nuovo va fatta nel prossimo giro di schermate del manuale.
