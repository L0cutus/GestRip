# 218b — Figure del capitolo 15 «Aggiornamenti e modelli» (T5.3, D-232)

- **Via:** giro del 22/12/2026 (via dell'Orchestratore alle 00:37, tetto 5, solo Opus), passato dal coordinatore; 5ª
  e ultima slice del giro. Il perimetro è nella D-232. Con l'**ampiezza A** del coordinatore la slice usa solo il Go dei
  backup che c'è già in `banco manuale`: niente Go nuovo e niente binari versionati.
- **Decisioni del coordinatore:** la riga «Controllo giornaliero» dice il vero di oggi; per `gestrip notte` vanno bene
  i container di passo, come bkman e ripman della 196. Le figure della pagina piena vanno nella «218c, Go con i lavori
  automatici», da decidere in un via a parte. La figura 1 si toglie se allarga la slice (tolta, vedi sotto).
- **Voci:** nessuna voce cambia stato. Niente codice di prodotto.
- **Modelli:** tutto Opus. Progetto, implementazione e correzioni li ha fatti un sottoagente; la revisione un altro
  sottoagente, in sola lettura. Check, banco e controllo delle immagini li ha fatti il capo-slice.

## Cosa cambia
- **4 figure nuove** in `docs/manuale/img/`, citate nel capitolo 15 come figure 15.1–15.4:
  - `15-giornale-risolto-desktop.png`: «Risolta a mano dal tecnico il 15/03/2026 alle 09:10 (era: aggiornamento da
    1.3.0 a 1.4.0)». Il giornale è lasciato interrotto, poi viene chiamato `giornale.Risolvi` con un orologio fisso.
    Non si usa il comando, perché scriverebbe l'ora del giro.
  - `15-decaduta-desktop.png`: «Decaduta: la cartella dei download degli aggiornamenti non c'è più…». La prenotazione
    è scritta con `prenotazione.Scrivi` per la 1.4.1; poi gira `gestrip notte` **vero** nel container di passo senza
    rete `-notteman`. L'ora del giro nella pagina si scrive fissa.
  - `15-ritorno-automatico-desktop.png`: «tornato da solo alla versione di prima, perché la nuova non rispondeva». Lo
    stato dell'aiutante è scritto con `aggiorna.RegistraScambio` (esito ritornato, messaggio nella forma vera) e montato
    in sola lettura su `/var/lib/gestrip-scambio`.
  - `15-niente-da-disfare-desktop.png`: «Adesso non c'è un aggiornamento da disfare.», con il motivo per il tecnico.
- **Banco:**
  - `tools/banco/goaggiornamenti.go` (nuovo) prepara gli stati sul Go dei backup e controlla l'esito di
    `gestrip notte`: deve uscire con 1 e la prenotazione deve decadere proprio per la cartella dei download;
    altrimenti il banco si ferma.
  - `gomanuale.go` monta la cartella dello stato; `catena.go` aggiunge il passo nuovo a `giu`.
  - In `manuale.mjs` ci sono 4 ricette, con il controllo dell'etichetta della riga e dell'ora sostituita.
  - In `schermate.json` ci sono 4 voci.
- **Documenti:**
  - capitolo 15: figure e didascalie;
  - `da-scrivere.md`: sezione «218c» con la pagina piena, le prenotazioni, «Non partito», il torna-indietro con la
    tabella e la parola, «Annulla», «C'è già prenotato…» e il banner dei dati messi da parte; restano a parole, con il
    motivo, la versione pronta e il banner «⬆» (non c'è ancora una chiave fidata, D-201) e «copia cambiata durante la
    lettura» (non si può preparare prima);
  - `SVILUPPO.md`, «Schermate del manuale»: come si preparano gli stati.
- **Figura 1 tolta** (pagina Aggiornamenti intera). Il Go dei backup è «sviluppo» e ha i lavori automatici spenti, quindi
  le righe in alto non direbbero quello che vede il negozio. Passa alla 218c.

## Commit a parte nello stesso push
- **`7a70cde`**, solo test: TestNotteAttesaFuoriDalTetto aveva un tetto di prova di 30 ms, superato sotto carico dai
  controlli prima della richiesta. Era caduta in CI su `62ea379`; la causa era il tetto della prova, non il codice. Ora
  il tetto è di 2 s, l'esito arriva a inizio + tetto + 500 ms e il test controlla che arrivi davvero dopo il tetto, come
  TestNotteRitornoTetto della 215b. Prove: 20 su 20 da solo e 20 su 20 sotto carico di CPU su tutti i core. Ok del
  coordinatore.

## File toccati
`tools/banco/goaggiornamenti.go` e `goaggiornamenti_test.go` (nuovi), `tools/banco/gomanuale.go`, `gomanuale_test.go`,
`catena.go`, `tools/banco/browser/manuale.mjs`, `bench/manuale/schermate.json`, `docs/manuale/15-aggiornamenti-e-modelli.md`,
`docs/manuale/da-scrivere.md`, `docs/SVILUPPO.md`, 4 PNG in `docs/manuale/img/`, questa ricevuta. Nessun file di prodotto.

## Per il manuale
Questa slice è il manuale: quattro figure nel capitolo 15. Non cambia niente nel programma.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA.
- **MEDIA**, corrette:
  - `gestrip notte` era accettato con qualsiasi uscita e qualsiasi motivo di decadenza;
  - la ricetta di «Decaduta» non si accorgeva se l'ora non veniva sostituita.
- **BASSE**, corrette:
  - stato dell'aiutante senza messaggio;
  - commento sulla riga d'audit che la prenotazione seminata non scrive;
  - tre protezioni del passo non controllate nel test;
  - didascalia della 15.2.
- La revisione **non** ha visto il selettore sbagliato (`main > dl.backup-dati`): l'ha trovato il primo giro del banco.

## Mutazioni
Non fatte: cambia solo il banco delle schermate, e i suoi casi di errore nuovi hanno test propri, con l'uscita 0 e il
motivo diverso.

## Banco
`banco manuale` con il solo elenco delle 4 voci `15-`, su istanze nuove, dopo il «memoria libera» del coordinatore e
con la guardia sotto i 10 GB (minimo circa 75 GB liberi).
1. **Giro 1** (`man218b`): 2 figure su 4. La 15.1 e la 15.3 sono andate in timeout perché la lista sta in
   `#settings-panel`, non direttamente sotto `main`. Selettore corretto.
2. **Giro 2** (`man218b2`): 4 su 4.
3. **Giro 3** (`man218b3`, dopo le correzioni della revisione): 4 su 4, con i PNG identici byte per byte a quelli del
   giro 2.

Le immagini le ha guardate il capo-slice e i testi sono quelli giusti. Niente `banco esegui`: le modifiche toccano
solo `manuale` e `giu` (coordinatore).

## Check
`scripts/check` sul codice finale: uscita 0, «voci 353: chiuse 63, rosse 0, parziali 261, aperte 18, fuori v1 11»,
segreti e dati veri OK.

## In lista
- Nei ritagli 15.1 e 15.3 si vedono in alto e in basso mezze righe delle righe vicine, per il margine del ritaglio
  (accettato dal coordinatore).
- La 218c (Go con i lavori automatici): da decidere in un via a parte.
- TestNotteTettoPrimaDellaRichiesta ha ancora un tetto di 20 ms, ma con uno schema diverso: il backup finto aspetta la
  scadenza. 30 su 30 sotto carico. Da guardare solo se cade in CI.
