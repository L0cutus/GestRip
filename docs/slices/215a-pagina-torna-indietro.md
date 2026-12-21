# 215a — La pagina «Torna alla versione di prima» del titolare (T5.3, D-228)

- **Via:** via del 21/12/2026 dell'Orchestratore (tetto 5, solo Opus); 4ª slice del giro. Perimetro mandato al
  coordinatore prima del codice e approvato con la **D-228**.
- **Decisioni:** **D-228** (coordinatore, 21/12). La 215 del piano (procedura guidata della D-13) si divide:
  - **215a**, questa: la pagina in sola lettura;
  - **215b**: il pulsante con la parola scritta, dopo, insieme a «Aggiorna stanotte» (213b) e alla T5.4, con un solo
    meccanismo.

  Il motivo: l'aiutante ferma GestRip, quindi chi lancia il ritorno, ne aspetta l'esito e chiude il giornale deve stare
  fuori da `serve`.

  Punti del perimetro:
  - T2: margine comune prima dell'apertura in `internal/aggiorna`.
  - T3: copia aperta con `immutable=1`.
  - T4: il marcatore `sa: torna-indietro-2` arriva solo con la 215b.
  - T5: questa pagina è una sottopagina che la 216b collegherà.
  - T6: nessuna riga d'audit per l'anteprima.
  - Conteggi solo all'apertura della pagina, con un tempo massimo.

  Confermati dopo la revisione (P1, P2, P4):
  - il comando completo con `-conferma TORNA-INDIETRO` mostrato al titolare;
  - la scheda «Backup» del menu fino alla 216b;
  - i percorsi interni nel motivo per il tecnico.

  P3 è in lista (voce 52). Le domande di prodotto S-a…S-d le porta il coordinatore a Stefano; la slice segue le
  raccomandazioni: solo a negozio chiuso, numeri per tipo, per ora niente pulsante, parola uguale alla console.
- **Voci:** nessuna voce dell'inventario si chiude.
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Regole e testi in `docs/SVILUPPO.md`, sezione «Torna alla versione di prima: la pagina del titolare (slice 215a,
D-228)».

**Pagina** `GET /settings/aggiornamenti/torna-indietro`, solo titolare.
- File: `internal/web/torna_indietro.go`, `pagine/torna_indietro.html`, `cmd/gestrip/torna_indietro_pagina.go`
  (`anteprimaDiServe`). L'anteprima la fa la console senza `-conferma`, con gli stessi controlli
  (`aggiornamentoDaDisfare`, la versione corrente deve essere il programma che gira).
- Mostra:
  - le due versioni;
  - l'inizio dell'aggiornamento letto dal giornale;
  - «cosa si perde»;
  - dove finiscono le cose messe da parte;
  - gli avvisi della D-171, con data e ora;
  - se adesso si può fare, e il comando per il tecnico.
- Copia isolata e casi «niente da disfare»: un messaggio, mai un 500.

**Cosa si perde** (`internal/tornaindietro`): `ContaPerdite` e `ApriCopia`.
- Confronta il database di adesso con `scambio-prima/<id>/gestrip.db`: buste, vendite, foto, righe del registro di
  emergenza, clienti, consegne agli artigiani.
- Usa `backup.ContaRighe`, cioè `fotografaCon` esportata.
- Conta gli eventi d'audit con id oltre il `max(id)` della copia.
- Ha un tempo massimo di 5 s (`TempoMassimoConteggi`); quando scade, la pagina dice «conteggi scaduti».

**Margine prima dell'apertura** (`internal/aggiorna/finestra.go`: `FinestraDiScambio`, `MargineApertura` = 125 min,
`TestoDurata`).
- Vale in `gestrip aggiorna` e in `gestrip torna-indietro`, all'avvio e dopo il backup.
- Il rifiuto dice da quando si potrà rifare.
- Un test tiene il margine uguale ai 110 minuti dell'attesa più i 15 del rientro.

**«Aggiorna stanotte» (213b):** nessun orario è scritto (né nel piano T5, né nelle ricevute 211c e 213, né nella D-223).
Per stare nel margine deve partire fra le 21:00 e le 04:25 dei giorni aperti (02:00 sì, 04:30 no). Il coordinatore lo
mette nel perimetro della 213b.

## Test
Test nuovi, scritti prima del codice. I rossi prima del codice sono stati: i test dei comandi (5 visti cadere) e quelli
dei conteggi e della pagina (rossi in compilazione).

`internal/aggiorna/finestra_test.go`:
- margine esatto: 04:25:00 sì, 04:25:01 no;
- lunedì chiuso;
- tempo vero contro ora d'orologio nella notte del cambio d'ora;
- regola non valida, margine zero e margine lungo;
- testo delle durate.

`internal/tornaindietro/perdite_test.go`:
- conteggi sullo schema vero; tabella nuova;
- id con buchi nella copia;
- tempo scaduto prima del registro, e a metà di una lettura (tabella da 200.000 righe);
- copia intatta (inode, dimensione, mtime, ctime, cartella), anche con l'intestazione WAL senza `-wal`;
- copia assente; scritture rifiutate.

`cmd/gestrip/finestra_scambio_linux_test.go`:
- il margine è uguale all'attesa più il rientro;
- rifiuti all'avvio e dopo il backup, in aggiorna e in torna-indietro;
- testi dei rifiuti.

`cmd/gestrip/torna_indietro_pagina_linux_test.go`:
- anteprima piena senza scritture e senza righe d'audit;
- margine; conteggi scaduti a metà;
- orario illeggibile; contesto chiuso;
- lettura dal collegamento in sola lettura;
- quattro casi «niente da disfare»;
- `serve` collega la pagina.

`internal/web/torna_indietro_test.go`:
- solo titolare, solo GET;
- data e ora nell'avviso dei link; margine preso dal codice;
- testi chiave; contesto della richiesta;
- nessuna riga d'audit.

Altri: una riga in `ruoli_test.go` e in `guscio_test.go`; in `ripristino_linux_test.go`, niente anteprima nella copia
isolata.

Misurato con una copia in WAL senza `-wal` accanto:
- con il solo `mode=ro` nascono `gestrip.db-wal` e `gestrip.db-shm`;
- con `immutable=1` la copia resta identica.

## Per il manuale
- In «Impostazioni › Aggiornamenti › Torna alla versione di prima» il titolare vede la versione di adesso, quella di
  prima e quando è iniziato l'aggiornamento.
- La pagina dice quante buste, vendite, foto, righe del registro di emergenza, clienti e consegne ci sono adesso e
  prima, e quante azioni sono state registrate dopo l'aggiornamento. Tornando indietro quei dati non si buttano: vengono
  messi da parte e un tecnico li può recuperare.
- Se i conteggi ci mettono più di 5 secondi la pagina lo dice e mostra il resto.
- Dopo il ritorno tutti, titolare compreso, rifanno il login, e i link dati dopo l'inizio dell'aggiornamento (data e
  ora) non funzionano più.
- Aggiornare e tornare indietro si può solo a negozio chiuso e con almeno 2 ore e 5 minuti prima dell'apertura (con
  l'orario standard, nei giorni aperti dalle 21:00 alle 04:25). Se è troppo tardi, il comando dice da quando si potrà
  rifare.
- Dalla pagina si guarda soltanto: il ritorno per ora lo fa il tecnico con
  `gestrip torna-indietro -conferma TORNA-INDIETRO`.

## Revisione (sottoagente Opus, sola lettura)
**Nessun rilievo ALTA.**

MEDIA, tutte chiuse:
1. Comando con la parola: confermato (P1).
2. Avviso dei link con la sola data: ora data e ora, come la console.
3. Test del tempo massimo con un contesto già scaduto: sostituiti da test che scadono a metà.
4. `max(id)` senza id con buchi: test aggiunto.

BASSE chiuse:
- 5: il margine viene dal codice;
- 6: test del ramo d'errore dell'orario;
- 7: tempo vero contro ora d'orologio;
- 11: nessuna riga d'audit.

BASSE confermate: 9 (scheda «Backup», P2) e 12 (percorsi per il tecnico, P4).

BASSE in lista:
- 8: TOCTOU fra `Lstat` e apertura della copia → **voce 52**;
- 10: l'anteprima usa l'orologio di sistema come la console.

## Mutazioni
- **111** mutanti compilati (uno non compila). Al primo giro **91 uccisi**, 20 sopravvissuti.
- **13** sopravvissuti erano buchi dei test, chiusi con test nuovi:
  - `TestTestoDurata`, `TestFinestraDiScambioMargineZero`, `TestTestoFinestra`;
  - `TestAnteprimaTornaIndietroContestoChiuso`, `TestAnteprimaTornaIndietroNonAspettaLoScrittore`;
  - `TestPaginaTornaIndietroContestoDellaRichiesta`, `TestPaginaTornaIndietroTestiChiave`.

  I buchi erano: contesto sostituito con `context.Background` in due punti della pagina e nella richiesta;
  collegamento in scrittura al posto di quello in sola lettura; testi chiave del modello; voce del guscio; confini nei
  testi delle durate.
- Al secondo giro i 13 sono stati tutti uccisi. **Finale: 104 uccisi, 7 equivalenti:**
  - il ciclo che parte dal minuto troncato;
  - l'uscita anticipata per orologio zero o regola non valida;
  - l'arrotondamento per eccesso;
  - `!Si &&`;
  - `mode=ro&` tolto (`immutable=1` da solo rifiuta le scritture: c'è il test);
  - `SetMaxOpenConns(1)` sulla copia;
  - il ramo `Niente` del modello (la pagina esce identica).
- Nessun difetto del codice.

## Banco
Giro intero verde **al primo giro**: istanza `grgo-s215a`, 32 minuti, memoria disponibile minima 28,9 GiB.
- HTTP: 133 scenari, 0 inattese, 0 errori.
- Browser: 62 scenari, 0 inattese, 0 errori.
- Nota 8 assente.

Il giro è stato fatto dopo le correzioni della revisione. Dopo il banco sono cambiati solo test e documenti: le
impronte dei file non di test sono uguali prima e dopo le mutazioni, `3e57c7a8…` (diff, `docs` escluso) e
`c01af1c1…` (file nuovi).

## Check
- Implementatore, 1° giro: caduto solo `TestCandidatoUscitoPrimaDelNostroArresto` (slice 205, non toccata; 10 su 10 da
  solo, verde al rilancio). Il coordinatore l'ha aggiunto ai **test instabili**.
- Dopo le correzioni: verde al primo giro.
- `scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO` dopo le mutazioni: uscita 0, copertura 353 voci,
  chiuse 299, rosse 0, parziali 23, aperte 20, fuori v1 11.

## In lista
- **215b** (con 213b e T5.4): pulsante con la parola scritta; prenotazione in un file a parte; un'unità come utente del
  servizio lancia `gestrip torna-indietro -conferma` e chiude il giornale; marcatore `sa: torna-indietro-2` perché la
  versione di prima sappia mostrare l'esito; riga d'audit per la prenotazione.
- **216b:** il link alla pagina da «Aggiornamenti» (e la scheda giusta del menu).
- **Voce 52** (TOCTOU della copia).
- Il test del tempo a metà lettura lavora in millisecondi: sotto carico forte potrebbe diventare instabile (sempre
  verde nei giri fatti).
