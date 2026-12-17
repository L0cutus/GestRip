# 210 — Giornale delle operazioni: un'operazione alla volta e niente pasticci dopo un blackout (T5.3)

- **Via:** via notturno del 17/12/2026 dell'Orchestratore (tetto 5, ordine 201d → 206 → 210); 3ª slice del giro.
- **Decisioni:** **D-207** (coordinatore, 17/12/2026): perimetro della slice. Pacchetto `internal/giornale` con
  lucchetto e `giornale.json` nella cartella dei dati; `serve` non parte se il giornale è «fermo»; comando
  `gestrip giornale stato|risolvi -conferma RISOLTO`; restore, backup e import non prendono il lucchetto (211, 214);
  nessun aggiornamento vero. Precisazioni del coordinatore dentro la D-207:
  - bloccano solo l'operazione interrotta, il giornale illeggibile e la «fallita senza ritorno pulito»; riuscita e
    fallita con ritorno pulito danno solo un avviso;
  - il messaggio di `serve` fermo dice chi chiamare (il tecnico) e il comando esatto;
  - `Inizia` archivia sempre il giornale chiuso nello storico;
  - testi dei messaggi visti e approvati dal coordinatore (sotto).
- **Voci:** OPS-22 («sostituita») in parte: lucchetto, giornale e recupero ci sono; l'operazione che li usa nasce con
  la 211. Nessuna voce cambia stato.
- **Modelli:** tutto Opus. Implementatore, revisore e mutazioni sono sottoagenti; il capo-slice ha fatto check e banco.

## Cosa cambia
- **`internal/giornale`** (nuovo):
  - **lucchetto** `.lucchetto-giornale` con flock senza attesa (`O_NOFOLLOW|O_CLOEXEC`), stesso stile del lucchetto
    dei backup: un secondo comando esce subito con «un'altra operazione sul programma … è in corso adesso»;
  - **`giornale.json`** con intenzione (operazione, versione da/a, passi), passo corrente, esito e date; ogni
    scrittura passa da un temporaneo nella stessa cartella, fsync, rinomina e fsync della cartella;
  - **stati:** `Nessuna`, `RisoltaAMano`, `Riuscita`, `FallitaConRitorno` non fermano; `InCorso` (operazione senza
    esito con il lucchetto tenuto da un processo vivo), `Interrotta`, `FallitaSenzaRitorno`, `Illeggibile` fermano,
    e fermano anche il valore zero e i valori sconosciuti (`Stato.Fermo()`);
  - **illeggibile:** file troncato, vuoto, `null`, JSON non valido, dati in coda, campi sconosciuti, formato diverso
    da 1, passo fuori elenco, esito sconosciuto o incoerente con le date, collegamento simbolico, cartella, oltre
    1 MiB, e ogni errore di lettura diverso da «non esiste» (permessi, EIO): mai «nessuna operazione»;
  - **temporaneo rimasto** (blackout prima della rinomina): non si usa mai; si segnala in `stato` e negli avvisi di
    `serve`; nessuno lo cancella;
  - **`Inizia`/`Passo`/`Fine`:** l'API per la 211; `Inizia` rifiuta se il giornale è fermo e archivia sempre il
    giornale chiuso nello storico prima di sostituirlo. Se la rinomina riesce ma l'fsync della cartella fallisce,
    torna un errore e il giornale può restare fermo (scritto nei commenti);
  - **`Risolvi`:** parola **RISOLTO** (maiuscole esatte) controllata prima del lucchetto; il giornale di prima va
    nello storico `giornale-storico-AAAAMMGG-hhmmss[-N].json` con un collegamento fisso, identico byte per byte e
    mai sovrascritto; poi il giornale dice «risolta a mano» con data, nota facoltativa (al più 500 caratteri, una
    riga, niente caratteri di controllo, di formato, U+2028/U+2029), stato di prima e nome dello storico. Non
    cancella niente. Se lo storico riesce e la scrittura dopo no, il messaggio dice che il giornale è ancora fermo e
    di rilanciare. Se `giornale.json` è una cartella o un collegamento, non lo tocca (`ErrNonFileNormale`).
- **`gestrip serve`:** subito dopo il controllo dei segreti, prima di configurazione, volume cifrato e database,
  legge il giornale. Se è fermo esce con 1 e il messaggio per il titolare; altrimenti al più una riga negli avvisi.
  **Senza giornale non cambia niente:** nessuna riga, nessun file creato (`TestServeSenzaGiornale`,
  `TestLeggiNonCreaNiente`). Le 4 righe che preparano `avvisi` sono solo spostate più in alto.
- **`gestrip giornale stato [-db FILE]`** (sola lettura, esce sempre con 0) e **`gestrip giornale risolvi -conferma
  RISOLTO [-nota "…"] [-db FILE]`** (1 se rifiuta, 2 per un uso sbagliato). I testi letti dal giornale passano da
  `visibile()` (caratteri nascosti scritti come `\u202e`, byte non UTF-8 come `\xHH`).
- **Documenti:** SVILUPPO, sezione nuova «Giornale delle operazioni (slice 210, D-207)»; PIANO §2.6, nota «nel Go:
  `giornale.json` nella cartella dei dati».

## Testi (approvati dal coordinatore il 17/12)
`serve` fermo, operazione interrotta (le altre varianti cambiano la prima riga e le righe dell'operazione):

```
GestRip non parte: un'operazione di manutenzione del programma si è interrotta a metà, per esempio per un blackout o uno spegnimento improvviso.
Cosa era in corso: aggiornamento da 1.4.0 a 1.5.0, iniziato il 17/12/2026 alle 21:30.
A che punto si è fermato: passo 2 di 3, «cambio di versione».
Da allora GestRip non riparte da solo e non tocca i dati finché il tecnico non controlla.
Spegnere e riaccendere non serve: il messaggio resterà questo.
Cosa fare: chiama il tecnico e fagli lanciare questo comando sul computer del negozio:
    gestrip giornale stato
Non cancellare né spostare file nella cartella di GestRip.
Sarà lui a decidere come rimettere a posto.
```

- **Fallita senza ritorno pulito:** «…non è riuscita e il ritorno alla versione di prima non si è concluso del
  tutto.»
- **Illeggibile:** «…il giornale delle operazioni (il file dove GestRip annota gli aggiornamenti) è rovinato o
  incompleto, quindi non posso sapere se un aggiornamento si è interrotto a metà.»
- **In corso:** «…in questo momento è in corso un'operazione di manutenzione del programma.» e «Cosa fare: non
  spegnere il computer. Aspetta qualche minuto (per esempio 10 minuti) e riprova. Se il messaggio resta uguale,
  chiama il tecnico…».
- **Collegamento al posto del giornale** (`risolvi`): «giornale.json è un collegamento (punta a "…"): non lo tocco.
  Guarda prima cosa contiene e dove punta; se non sai cosa sia, non spostarlo e chiama il tecnico.»

## Per il manuale
- Se un aggiornamento si interrompe (per esempio per un blackout), GestRip non riparte e mostra un messaggio che
  dice cosa era in corso, di chiamare il tecnico e il comando da fargli lanciare; spegnere e riaccendere non serve.
- Non bisogna cancellare né spostare file nella cartella di GestRip.
- Il tecnico guarda lo stato con `gestrip giornale stato` e, dopo aver rimesso a posto, sblocca con
  `gestrip giornale risolvi -conferma RISOLTO`; il giornale di prima resta conservato.
- Oggi nessuna operazione scrive il giornale: arriverà con gli aggiornamenti (211).

## In lista (non fatto qui)
- **Per la 211, MEDIA (revisione, coordinatore):** giornale e lucchetto sono 0600 e appartengono a chi li crea. Se
  `aggiorna` gira come root e `serve` come utente del servizio, dopo un aggiornamento riuscito `serve` legge
  «illeggibile» (falso blocco) e durante l'aggiornamento dice «interrotta» invece di «in corso»; con
  `protected_hardlinks` lo storico di un giornale di root non si collega. Non c'è falso via libera. Da decidere:
  proprietario, permessi, utente di `aggiorna`.
- **Per la 211/T5.4 (coordinatore):** quando è fermo, mostrare il messaggio anche nel browser (pagina di blocco che
  non tocca i dati). In negozio `serve` gira come servizio: il messaggio oggi finisce solo nel registro e il titolare
  vede «impossibile connettersi». Ne parla il coordinatore con Stefano.
- **Per la 211/214:** `restore`, `conferma-ripristino`, `import`, backup a mano non guardano ancora il giornale né
  prendono il lucchetto (D-207). Un binario di prima della 210 rimesso a mano ignora il giornale.
- Il controllo «lucchetto tenuto?» prende il flock per un istante: chi chiede il lucchetto in quel momento riceve
  «occupato» e deve riprovare (accettato).
- Lo storico cresce di circa 1 KB per ogni `Inizia` su un giornale chiuso e per ogni `risolvi`, senza pulizia
  (trascurabile; da ricordare con la 216).
- **Per la 217:** gli fsync del file e della cartella non sono osservabili dai test (mutazioni 44 e 45).
- Disco pieno e rinomina mancata sono simulati con sostituzioni nel codice (ENOSPC, EIO), non con un disco vero; la
  durabilità dopo un taglio di corrente vero si prova con la 217.
- **Test instabile nuovo:** `TestMarchioConIlBinarioIntero` (`cmd/gestrip`) è caduto una volta nel check del
  17/12 (figlio delle foto, CMYK 4000², «memoria, uscita 2») sotto il carico della suite intera; 10 su 10 da solo.
  La 210 non tocca le foto.

## Revisione (sottoagente Opus, sola lettura, due letture)
- **Prima lettura:** nessuna ALTA. **MEDIA:** la frase «Dopo l'interruzione GestRip non è più ripartito, quindi non
  ha fatto altre modifiche ai dati» non era sempre vera (→ «Da allora GestRip non riparte da solo e non tocca i dati
  finché il tecnico non controlla.», approvata dal coordinatore); permessi con utenti diversi (→ lista 211).
  **BASSE:** commenti di `Inizia`/`Passo` sull'fsync fallito; `risolvi` fallito dopo lo storico senza test;
  `giornale.json` cartella senza indicazioni; avviso sbagliato con il solo temporaneo; caratteri bidi e U+2028 nella
  nota e nei testi letti; funzioni finte dei test senza `t.Cleanup`, test mancanti (serve «in corso», permessi).
  Tutto corretto con test nati rossi, tranne la finestra del lucchetto (accettata).
- **Seconda lettura:** rilievi chiusi, nessuna ALTA né MEDIA. **BASSE:** il messaggio per un collegamento al posto
  del giornale consigliava di spostarlo (→ testo del coordinatore, sotto); un test che con una regressione sarebbe
  rimasto appeso (→ timeout di 30 s, provato con una mutazione che fa partire `serve`).

## Banco
- **s210a**, sul codice dopo il secondo giro di correzioni: **tutto VERDE al primo giro**, 32 minuti, memoria minima
  47 GB. HTTP: 133 scenari, 1775 passi, 0 inattese. Browser: 60 scenari, 120 viste, 0 inattese, 0 errori. Nota 8
  assente.
- **Correzione dopo il banco senza rifarlo** (decisione del coordinatore, 17/12): solo il messaggio del collegamento
  in `Risolvi` (`internal/giornale/giornale.go`) e test. Il banco non usa `gestrip giornale`. Impronta SHA-256 del
  codice di produzione fuori da `internal/giornale` (diff di `main.go` e documenti, più `cmd/gestrip/giornale.go`),
  prima e dopo: `b9c39bd4a5b94f003b6dcffc072fa60f7d77c885d9b5dfbb377b3a396475722b`, identica. Fuori da
  `internal/giornale` sono cambiati solo `cmd/gestrip/giornale_linux_test.go` e `giornale_test.go`.

## Check
- Con l'esito di s210a: `scripts/check` esce 0, copertura 298 chiuse su 353 e 0 rosse.

## Mutazioni (sottoagente Opus, `go test` dei soli `internal/giornale` e `cmd/gestrip`, copie `.go.orig`)
- **Primo giro:** 45 mutazioni che compilano (una 46ª non compilava ed è stata rifatta), su `giornale.go`,
  `lucchetto_linux.go`, `cmd/gestrip/giornale.go` e la riga di `serve`: **38 uccise**. Sopravvissute: file non normale
  accettato in lettura (una FIFO bloccherebbe `Leggi`), risoluzione a mano senza data, lucchetto già rilasciato
  accettato da `Risolvi` (e da `Inizia`), `O_NOFOLLOW` tolto dal lucchetto e da `apriSenzaSeguire`, fsync del file e
  della cartella tolti.
- **Test aggiunti** (solo `internal/giornale/*_test.go`): 3 casi in `TestLeggiStati` (risoluzione senza data, data
  zero, senza storico), `TestGiornaleFIFOECartellaNonFileNormale`, `TestLucchettoRilasciatoNonScrive` (Inizia e
  Risolvi), `TestLucchettoCollegamento`, `TestLeggiApriSenzaSeguireCollegamento`.
- **Finale: 43 uccise su 45.** Restano la 44 e la 45 (fsync del file e della cartella tolti): **non osservabili dai
  test** senza rendere sostituibili le due chiamate nel codice di produzione, che dopo il banco verde non si tocca. In
  lista per la 217 (taglio di corrente vero sulla macchina di prova). **Difetti veri: nessuno.** Codice di
  produzione identico prima e dopo (impronte SHA-256).

## Misure
- Implementatore: Opus, ~225k token in tre giri, ~39 minuti misurati (compresi i suoi check). LSP: usato poco (1
  `documentSymbol` su `cmd/gestrip/main.go`, utile per trovare `serve` e gli altri sottocomandi senza leggere 1357
  righe); il resto con grep mirato.
- Revisore: Opus, due letture (~94k e ~123k token).
- Mutazioni: Opus, ~119k token, ~31 minuti in due giri.
- Test: 24 in `internal/giornale` (20 + 4 dalle mutazioni), 13 in `cmd/gestrip` per il giornale; `scripts/check` verde al capo-slice
  (una caduta instabile di `TestMarchioConIlBinarioIntero`, sopra, verde al rilancio).
