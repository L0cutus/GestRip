# 276 — B2: un ritorno interrotto con il database di prima già rimesso si finisce da solo

- **Via:** coordinatore, 29/12/2026. **Decisioni:** D-269 (parte B2), D-275 e D-277 (frasi, C-137). **Voce:** 71, chiusa; 77, nuova. **Rischio:** alto.
- **Modello:** Opus. **Revisione:** Codex, 3 giri. I primi due «non si unisce» (2 alte, 6 medie, 3 basse), il terzo, solo sulle ultime correzioni, «si unisce». Non accolti, con il sì del coordinatore
  per il primo: spegnere la versione di prima se «ritornato» non si scrive (funziona e ha i dati giusti); riconoscere l'intestazione SQLite (scelta di prima). Il codice non di prova e le prove
  principali li ha letti e approvati il coordinatore; la prova dello spegnimento ordinato è venuta dopo, su sua richiesta.

## Cosa cambia
- **Ritorno automatico o torna-indietro interrotto con il database di prima già al suo posto:** alla prima accensione `serve` lo chiede e l'aiutante lo finisce (`quadroRimesso`, `finisciIlRitorno`).
  Segno del tentativo, fermata, i due lucchetti, rinomine e `current` durevoli, «ritorno-in-corso», avvio e controllo, «ritornato». Nessun dato si sposta o si cancella.
- **Il riavvio dopo «ritornato»** serve solo a far chiudere il giornale a `serve`, che lo legge quando parte.
- **Un dubbio prima di toccare `current`** è un rifiuto: niente cambiato, e il servizio si riaccende (resta spento se lo stato non si legge o la versione corrente è incerta). Dopo, è «fallito» con il
  servizio fermo.
- **Se la versione di prima risponde già** non si tocca niente e il motivo va nel registro. Con il servizio non ci si arriva: solo un `serve` o una richiesta lanciati a mano.
- **«ritornato» che non si scrive:** la versione di prima resta accesa, il motivo va nel registro, all'accensione dopo si finisce.
- **Frasi per il titolare** in `cmd/gestrip/frasi_ripresa.go`, approvate da Stefano (C-137, D-277) e confrontate parola per parola con la pagina che ha letto; `NotaDisco` passa dall'esito al giornale.
- **Voce 71:** «è rimasto com'era» e «lo sta riavviando» al posto di «è ripartito» e «l'ha già riavviato».

## Resta al tecnico
- Rinomine a metà, rientro cominciato, «fallito», un `-journal` accanto al database.
- **Torna-indietro «dati-in-movimento» con `current` già sulla versione di prima:** sul disco è uguale a un rientro appena annunciato. Nel giro normale dura millisecondi.

## Limiti
- Con `current` già sulla versione di prima la ripresa c'è solo se quella versione ha la 276.
- Al più un tentativo per accensione.
- **Solo ragionato, non provato:** se il disco mente sull'fsync di `current`, la versione di prima non apre il database e la corrente manca fra l'annuncio del rientro e `prima-provata`, `current`
  può riapparire sull'attuale e il quadro sembra un ritorno da finire. È il limite di `NotaDisco`.
- **Nei giri normali** un riavvio ordinato del PC durante il controllo diventa «fallito»: voce 77.

## Prove
- Corrente tolta a ogni passo della ripresa, e di nuovo a ogni passo della ripresa rifatta; SIGKILL vero a ogni passo; SIGTERM durante il controllo della versione di prima.
- Ogni condizione del quadro tolta da sola: rifiuto con niente toccato. Avvio da fuori tentato a ogni passo.
- Rientro vero spento a ogni passo, anche con una rinomina che non riesce: dall'annuncio in poi non si riprende mai.
- Le prove sono state scritte dopo il codice.
- **Mutazioni:** 63, 62 prese. Quella viva è equivalente: toglie «almeno un passo fatto», ma un giornale senza passi è già illeggibile. Una prova aggiunta (la nota sul disco una volta sola).
- **`-race`** (`a743ed3`) su scambio, aggiorna, giornale e cmd/gestrip: zero corse. In cmd/gestrip cadono `TestBinarioStatico` e le due con il binario intero, come su main.
- **CI di prova** verde su `a743ed3` (52533541870), con systemd vero: un ritorno interrotto con il database di prima già rimesso finisce da solo in 2,4 s.
- **Dopo `a743ed3`** cambiano solo un commento, le prove e i documenti.
- `scripts/check` 0 su `a743ed3` e su `abaefef`.
- **Banco** su `abaefef`, 29/12/2026 pomeriggio: verde. Browser 62 scenari e 124 viste, 109 differenze attese, 0 inattese, 0 errori; 29 minuti. Dopo il banco solo documenti.
  Impronta di `esito.json` (sha256): `5503afca716d1fa4bd9eee336d83e5c4ac0367a45bd7459f29ce5005ca466acf`.
