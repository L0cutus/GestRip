# 260 — Senza il programma dell'estrazione GestRip parte lo stesso

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia C. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-255.
- **Voce:** 63 di `docs/domande-aperte.md` (nuova, il catalogo dei modelli). **Banco:** verde il 28/12, unico per 260 e 265 (codice `2bd363f`): 133 scenari HTTP e 62 nel browser, 0 inattese, 0 errori, 0 non provati, 1938 s.
- **Modello:** implementatore Opus, revisore Codex (gpt-6.3-astra) in sola lettura.

## Cosa cambia
- Prima, se mancava il programma del motore locale che estrae i dati dal testo dei dettati, `serve` non partiva. Ora parte: il motore resta
  configurato e «giù», e il testo non viene mandato all'AI esterna. L'audio va al trascrittore confermato dal titolare, se c'è, come prima.
- Il titolare vede «L'estrazione automatica dai dettati non è disponibile. Il resto di GestRip funziona. Chiama il tecnico.» finché il motore non è
  pronto. Se il file torna, il supervisore lo trova al tentativo dopo, senza riavviare.
- `aggiorna`, `torna-indietro` e `gestrip notte` vanno avanti anche col programma assente. `verifica-modello -candidato` lo rifiuta, come prima.

## File toccati
`internal/apparecchio/{apparecchio,estrazione,candidato}.go`; `cmd/gestrip/{main,motore_locale,aggiorna,notte,torna_indietro}.go`;
`internal/web/{assistente,guscio,salute}.go`, `pagine/base.html`; tre file di test nuovi, due ritoccati.

## Prove e mutazioni
- `serve` vero con il programma assente e un'AI esterna finta, configurata e confermata: zero richieste di estrazione. Tolto apposta il motore locale, le
  riceve.
- Programma che parte e muore, pronto, ucciso dopo: avviso acceso, spento, acceso. Mai a chi non è titolare, né nelle pagine pubbliche.
- Mutazioni dell'implementatore: 30 valide, 30 uccise.
- Suite intere di `internal/web`, `cmd/gestrip`, `apparecchio`, `assist` e `sidecar`: verdi il 28/12.
- Revisione di Codex: si unisce, al secondo giro. Primo giro: 3 alte, 2 medie, 3 basse. Due alte c'erano già (trascrizione remota confermata: decisa,
  D-199; voce 64), una è nella 266; corrette la media sull'avviso e le tre basse, l'altra media è la voce 65.

## Limiti
- Col catalogo dei modelli vuoto di oggi, un modello configurato ferma comunque `serve` (voce 63): in negozio si vedrà dopo quella decisione.
- L'avviso non compare se il file sparisce con `serve` già acceso: lo dice la pagina Assistente.
- Un pacchetto con il programma non eseguibile passa i controlli di `aggiorna`: c'era già, la 260 toglie solo il fermo che capitava col programma
  attuale assente. Riprodotto; si chiude con la 266 (D-262), prima del primo pacchetto vero.
- `apparecchio.conf` che manca (voce 64) e ritorno a una versione precedente alla 260 (voce 65).

## Per il manuale
Cap. 15, «La ricetta fissa»: che cosa succede e che cosa si vede se il programma manca. Da scrivere.
