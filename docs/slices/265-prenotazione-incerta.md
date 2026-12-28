# 265 — Una prenotazione fallita a metà non resta attiva di nascosto

- **Via:** lavoro di giorno del 28/12/2026 (C-124). Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-261. **Voce:** nessuna.
- **Banco:** verde il 28/12, unico per 260 e 265 (codice `2bd363f`): 133 scenari HTTP e 62 nel browser, 0 inattese, 0 errori, 0 non provati, 1938 s.
- **Modello:** implementatore Opus (~276k token, 50 min con le correzioni). Revisione: Codex (gpt-6.3-astra) in sola lettura, primo giro 2 alte, 4 medie, 2 basse: corrette, o scritte nei limiti. Secondo giro 1 alta, 2 medie, 1 bassa: corrette o nei limiti. Terzo giro 1 alta e 1 media, corrette. Quarto giro: si unisce.

## Il difetto
Trovato nella revisione finale di 254, 255 e 264; c'era già. Se il disco dava errore subito dopo la rinomina del file, la pagina diceva «non riuscita» ma la
prenotazione restava attiva, senza riga nel registro delle attività. E una prenotazione delle 22:59:59 confermata dopo le 23:00 poteva dire una sera e partire l'altra.

## Cosa cambia
- Prenota e annulla, aggiornamento e ritorno: se il cambio o il commit cade tornano i byte di prima.
- Se non si riesce a rimetterli, o cade il loro fsync: «Non è sicuro se la prenotazione è cambiata o no: ricarica la pagina e guarda che cosa risulta
  prenotato. Se non è quello che vuoi, prenota o annulla di nuovo; se succede ancora chiedi al tecnico.» Le cause vanno solo nel registro del programma.
- Una sola ora, presa con i lucchetti in mano, per file, audit e conferma.
- Un browser che chiude mentre si aspetta il database lascia tutto com'era; a cambio cominciato la richiesta arriva in fondo.
- Con il file illeggibile la pagina dice «finché resta così non parte niente», non più «stanotte non parte niente».
- Se alla conferma le 23:00 sono già passate: «… prenotato proprio mentre passavano le 23:00: può partire già stasera, se no parte domani sera alle 23:00.
  Lascia il PC acceso tutte e due le sere.» Gli altri testi non cambiano.
- Quando parte una prenotazione non cambia (D-259 e D-260).
- Approvati dal coordinatore durante la slice, dentro la D-261: il browser che chiude, il testo del file illeggibile, la frase che dice di prenotare o
  annullare di nuovo.

## Limiti
- Nel caso a cavallo delle 23:00 non si sa quale delle due sere: il timer può avere fino a un minuto di ritardo.
- Con lo stato incerto il file può restare cambiato senza riga nel registro delle attività: lo dice solo il registro del programma.
- File e registro delle attività non sono un'operazione sola: un arresto del PC o di `serve` fra il file e il commit lascia il file cambiato senza la riga, e un blackout
  subito dopo può perdere l'ultima riga (SQLite in WAL con `synchronous=NORMAL`). C'era già.
- Se dopo il cambio del file cade l'fsync o il commit, o passano gli 8 secondi di tempo massimo prima del commit, il file torna com'era: una pagina letta in quell'attimo può aver
  mostrato l'altro stato.
- Se passa la mezzanotte fra la conferma e la pagina che la mostra, la conferma dice ancora «domani sera» e il riquadro «stasera». C'era già.
- Gli 8 secondi non fermano un fsync, un ripristino o un commit già cominciato: con il disco bloccato `serve` può chiudersi prima, come per un arresto del PC.
- Un orologio che salta di un giorno, avanti o indietro, nell'attimo della prenotazione può far dire la sera sbagliata.
- Un commit che dà errore ma è riuscito lascerebbe la riga con il file rimesso: non verificato, c'era già.

## In lista
- Il riquadro «Prenotato per…» usa l'ora della visita: subito dopo le 23:00 dice «domani sera» anche se il giro di stasera sta per partire. C'era già.

## File toccati
`cmd/gestrip/notte_pagina.go`, `internal/prenotazione/prenotazione.go`, `internal/web/notte.go`, `internal/web/ritorno_notte.go`. Test nuovi:
`notte_incerta_linux_test.go`, `durevole_test.go`, `notte_istante_test.go`; cinque file di test adattati alle firme.

## Prove e mutazioni
- `cmd/gestrip` e `internal/prenotazione` interi verdi. Mutazioni: 52 valide, 52 uccise (29, più 23 sulle correzioni).
- Non provati: un blackout vero, due processi veri in gara.

## Codice provato dal banco e codice pubblicato
Dopo il banco cambiano solo i documenti: `git diff 2bd363f <commit pubblicato> -- . ':!docs'` è vuoto. Impronta SHA-256 di `git ls-tree -r` senza `docs/`, uguale
per i due: `027df4ad5ad2db4e1c8c22c98bb976f7c3c3eb79e0c761f7f579b893e0ef7896`.

## Per il manuale
Se la pagina dice «Non è sicuro…», ricaricarla, guardare che cosa risulta prenotato e, se serve, prenotare o annullare di nuovo.
