# 258 — Una versione nuova che cade a ogni avvio torna indietro in un minuto e mezzo

- **Via:** lavoro di giorno del 28/12/2026 (C-124). Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-254. **Voce:** 54.
- **Rischio:** alto (aiutante degli aggiornamenti). **Banco:** non serve, deciso con il coordinatore. Il diff non tocca `serve`, pagine o rotte, e la
  pagina Aggiornamenti non mostra il motivo dell'aiutante: solo l'esito, con parole fisse (`esitiInParole`), che qui non cambiano.
- **Modello:** implementatore Opus (~217k token, 17 min). Revisione: Codex (gpt-6.3-astra), primo giro 2 alte, 3 medie, 1 bassa. Le alte, verificate nei sorgenti di systemd 255 e 259.9: il conto sale prima
  che il riavvio parta (aggiunto `SubState`, approvato dal coordinatore) e la prova in CI cadeva con systemd 259. Bassa in lista. Secondo giro: 1 media e 2 basse, solo
  su prova e testi, corrette. Terzo giro: si unisce. Altri tre giri
  solo sulla prova con il systemd dell'utente (4 medie e 1 bassa, chiuse), ultimo «si unisce».

## Cosa cambia
- Prima: versione nuova che esce con errore, systemd la riavvia ogni 30 secondi, l'aiutante aspettava 15 minuti (misurato nella 217a: 15 minuti e 7 secondi).
- Ora, solo nell'attesa della versione nuova dopo un aggiornamento, dopo 3 riavvii, se il servizio aspetta il prossimo (`SubState=auto-restart`) senza un processo vivo, si fa subito il ritorno di sempre.
- Motivo nell'esito: «la versione nuova non resta in funzione: N riavvii in S secondi».
- Ritorno, torna-indietro e rientro aspettano come prima: un test per ciascuno.

## Limiti
- Decide l'aiutante della versione installata: il beneficio parte dall'aggiornamento successivo.
- Un guasto esterno di oltre 90 secondi fa tornare indietro una versione buona, in modo pulito.
- Fra la risposta di systemd e lo stop può partire un altro tentativo, che lo stop colpirebbe: c'era già allo scadere dei 15 minuti.
- Se `serve` esce senza errore systemd non lo riavvia: si aspettano ancora 15 minuti.

## In lista
- `chiudi` perde la catena degli errori (`errors.New(completo)`): c'era già, nessuno oggi la legge.

## Prove e mutazioni
- `internal/scambio` e `cmd/gestrip` interi verdi sopra `efc9000`; dopo il rebase su main, a codice identico, `scripts/check` uscito con 0 e la
  prova con il systemd dell'utente di nuovo verde (22 secondi). Dopo il check sono cambiati solo i documenti. Mutazioni: 30 valide, 30 uccise (24 dell'implementatore, 6 sulle correzioni).
- **Prova con systemd vero (`TestRiavviiConSystemdVero`): verde il 28/12 su pc-fisso con systemd 255**, nel systemd dell'utente e senza sudo
  (`GESTRIP_PROVA_RIAVVII=utente`), quattro casi in 22 secondi. Nel terzo il conto dopo lo stop è ripartito da 4 e la versione sana è passata.
  Con le unità di sistema e systemd 259 gira la prima volta in CI: un salto lì è rosso.
  La CI usa Ubuntu 26.04 (systemd 259), che all'avvio dopo uno stop azzera il conto; Ubuntu 24.04 (systemd 255) no: la prova vale con tutti e due.
- **Prima CI rossa (28/12, corsa 52396391800), solo quel passo:** con systemd 259 il caso 1, cioè la regola, è passato. È caduta l'attesa che prepara il caso 3,
  un difetto della prova: una lettura fatta mentre il processo ripartiva mostrava il conto già salito e faceva scartare l'attesa buona. Riprodotto su pc-fisso
  (systemd 255) con un programma che cade dopo due decimi; corretta con `appenaCaduto`, che ha un suo test. Nessun file del programma cambiato.
- **Da fare con un sì a parte:** ripetere la prova A7 sulla VM (attesi circa 2 minuti più la copia).

## Per il manuale
Se il manuale dice quanto dura un aggiornamento andato male, aggiungere che di solito bastano pochi minuti.
