# 211c — `gestrip aggiorna` (T5.3, D-214, D-215, D-220)

- **Via:** via notturno del 20/12/2026 dell'Orchestratore (tetto 5), ricontrollato dal coordinatore; 1ª slice del giro.
  Perimetro mandato al coordinatore prima del codice e approvato con la **D-220**.
- **Decisioni:** **D-220** (coordinatore, 20/12): perimetro 211c punti 1–11 con le raccomandazioni A–M, più:
  - (H) giorni di apertura illeggibili **o assenti** = tutti aperti, **solo** per la regola di aggiorna; il ripiego
    martedì–sabato dei lavori (JOB-02, D-17) non cambia;
  - (J) se al ricontrollo dopo il backup il negozio è aperto, aggiorna esce senza scrivere la richiesta, il backup
    resta; giornale «fallita con ritorno pulito» con testo «rimandato: negozio aperto, nulla cambiato»;
  - (K) chiavetta non configurata o non utilizzabile = rifiuto prima di Inizia, come il lucchetto dei backup occupato;
  - (F) il lucchetto del giornale **non** va sui backup a mano e notturno: **corregge la D-207**;
  - la vecchia che non riparte quando l'aiutante fallisce prima dello scambio va alla **212** (opzione a), vedi «In
    lista».
  Usa anche D-207 (giornale), D-214 (divisione della 211 e legame con la 211b), D-215 (orario di Stefano), D-17
  (giorni d'apertura), D-218 (porta della salute).
- **Voci:** chiude **OPS-22** (`gestrip aggiorna` con giornale, backup verificato e scambio); tocca **OPS-20** (backup
  verificato prima dell'aggiornamento; il ritorno automatico resta alla 212).
- **Modelli:** tutto Opus. Perimetro, implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha
  rilanciati il capo-slice.

## Cosa cambia
- **`gestrip aggiorna <cartella del pacchetto>`** (`cmd/gestrip/aggiorna.go`): lo lancia il tecnico dalla console come
  utente del servizio. Percorsi fissi (niente `-db`/`-config`), così il giornale è quello che legge `serve`.
  Ordine dei passi e testi in `docs/SVILUPPO.md`, sezione «gestrip aggiorna (slice 211c, D-220)».
  - **Rifiuti prima del giornale** (niente cambia, uscita 1): root; chi lancia non è il proprietario della cartella
    dello scambio, o la cartella è un collegamento, scrivibile da gruppo/altri o con gruppo root (stessi controlli
    dell'aiutante della 211b); `current` illeggibile o diversa dal binario lanciato; pacchetto non verificato con le
    chiavi del programma, versione non ammissibile o non più nuova del massimo installato; chiavetta non configurata o
    non utilizzabile (`backup.ControllaChiavetta`); negozio aperto; richiesta già presente; lucchetto del giornale o
    dei backup occupato.
  - **Finestra (D-215):** `aggiorna.Regola` con i giorni d'apertura di `jobs.giorni_apertura` e la fascia d'apertura
    06:30–21:00: si installa dalle 21:00 alle 06:30 nei giorni aperti, a qualsiasi ora nei giorni chiusi. La coda
    oltre la mezzanotte qui non ha effetto. `jobs.Config.GiorniLetti()` dice se i giorni sono stati letti davvero.
  - **Giornale:** `giornale.IniziaConId` (operazione «aggiornamento», passi «backup a caldo verificato», «avvio e
    controllo», id = l'id della richiesta; campo `id` facoltativo nel formato 1). Lucchetto del giornale **e**
    lucchetto nuovo `.lucchetto-aggiornamento` tenuti per tutto il giro, attesa compresa.
  - **Passo 1:** backup a caldo verificato sulla chiavetta (giro esistente, senza copia remota).
  - **Ricontrollo** dell'orario e dell'annullamento subito prima della richiesta: niente richiesta, «fallita con
    ritorno pulito».
  - **Passo 2**, poi la richiesta per l'aiutante; da qui SIGHUP e SIGINT sono ignorati (lo dice a schermo), SIGTERM no.
  - **Attesa dell'esito** in `stato.json` per id, misurata con il cronometro monotono, al massimo poco più di un'ora
    (costante nel codice); l'ultimo errore di lettura finisce nel messaggio.
  - **Esito → giornale:** riuscito → riuscita; fallito con `current` = vecchia → fallita con ritorno pulito; fallito
    con `current` = nuova (anche «interrotto») o attesa scaduta → **fallita senza ritorno, scritta per prima cosa**
    (prima di togliere la richiesta rimasta); `serve` poi non parte.
  - **Codici d'uscita:** 0 riuscito, 1 niente è cambiato, 2 uso sbagliato, 3 GestRip fermo e serve il tecnico.
- **Eccezione per `serve`** (D-207/D-214, `eccezioneDellAggiornamento` in `cmd/gestrip/giornale.go`): con il
  giornale in corso `serve` parte solo se insieme: lucchetto dell'aggiornamento tenuto (non basta quello del giornale,
  che tengono anche restore e import); operazione «aggiornamento»; passo «avvio e controllo»; versione di arrivo = la
  sua; `stato.json` con lo stesso id che non dice «fallito» (assente = vale, illeggibile = non vale). Dopo un blackout
  il giornale è «interrotta» e l'eccezione non vale.
- **Lucchetto del giornale** (solo il lucchetto, niente Inizia né rifiuto se fermo) su `restore` e `import` (cartella
  dati della macchina; se non c'è, niente lucchetto) e su `conferma-ripristino` (cartella di `-db`). Non sui backup.
- **Root rifiutato** anche in `giornale risolvi`, `restore`, `conferma-ripristino` e `import` (chiude la MEDIA della
  210: giornale e lucchetti sono dell'utente del servizio).
- **Test:** `TestMain` di `cmd/gestrip` mette i dati della macchina in una cartella temporanea (nessun test tocca
  `/var/lib/gestrip` vera).
- **Documenti:** sezione nuova di SVILUPPO; correzione della D-207 nella sezione 210; nella sezione 211b «D-215» →
  «D-214»; ricevuta 211b porta 47101 → 27101 (D-218).

## Test
- `internal/giornale`: id nel giornale (`id_test.go`), lucchetto dell'aggiornamento (`aggiornamento_test.go`).
- `internal/jobs`: `GiorniLetti` (`giorni_letti_test.go`).
- `cmd/gestrip/aggiorna_linux_test.go`: giro riuscito; fallito con `current` vecchia, nuova, «interrotto», illeggibile
  e `serve` vero che poi non parte; attesa scaduta (anche con esito di un altro id, con l'orologio di sistema spostato
  di 48 ore, con `stato.json` troncato); ordine «fallita senza ritorno» prima di ogni altra azione; tutti i rifiuti
  prima di Inizia; backup fallito; ricontrollo dell'orario e del contesto; regola dell'orario (giorni chiusi, giorni
  assenti o illeggibili, ora legale 29/03 e 25/10); tabella dell'eccezione (12 combinazioni) più `serve` vero; root sui
  5 comandi; lucchetto occupato su restore, conferma e import; SIGHUP e SIGINT ignorati in un figlio vero, SIGTERM no;
  `TestDatiDellaMacchinaNeiTest`.

## Per il manuale
- L'aggiornamento lo lancia il tecnico dal computer del negozio con `gestrip aggiorna CARTELLA`, come utente di
  GestRip, mai con sudo.
- Si fa solo a negozio chiuso: dalle 21:00 alle 06:30 nei giorni di apertura, a qualsiasi ora nei giorni di chiusura.
  A negozio aperto il comando rifiuta e non tocca niente; se il negozio apre mentre fa il backup, scrive «rimandato:
  negozio aperto, nulla cambiato».
- Prima di tutto fa un backup verificato sulla chiavetta: senza chiavetta configurata e inserita non aggiorna.
- Durante l'attesa (al più circa un'ora) non va spento il computer; Ctrl-C e la chiusura del terminale sono ignorati.
- Se la versione nuova non risponde, GestRip resta fermo e mostra «chiama il tecnico» finché il tecnico non controlla
  con `gestrip giornale stato`.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. 4 MEDIA e 7 BASSA; corrette tutte tranne due.
- MEDIA 1: l'eccezione prendeva «in corso» = qualcuno tiene il lucchetto del giornale, che ora tengono anche restore,
  import e conferma → lucchetto proprio dell'aggiornamento, caso nuovo nella tabella.
- MEDIA 2: controlli della cartella dello scambio meno severi dell'aiutante (un 0770 portava a 65 minuti d'attesa e
  a un fermo inutile) → stessi controlli, due rifiuti nuovi.
- MEDIA 3: chiavetta non montata scoperta dopo Inizia → `ControllaChiavetta` fra i rifiuti iniziali.
- MEDIA 4: la vecchia che non riparte → **212** (decisione del coordinatore), vedi «In lista».
- BASSA corrette: cronometro monotono; ricontrollo del contesto prima della richiesta; rifiuto se `current` ≠
  binario lanciato; ultimo errore di `LeggiStato` nel messaggio; test isolati dalla cartella vera; test sull'ordine.
- BASSA lasciata: commento con nome e data nel codice (stesso uso degli altri file).

## Mutazioni
- **Implementatore:** 26 mutazioni nel primo giro (25 uccise subito, l'ultima con un test aggiunto) e 12 nel secondo
  (una per correzione della revisione, tutte uccise).
- **Revisore delle mutazioni (Opus), dopo il banco:** 54 mutazioni che compilano, **50 uccise**. Sopravvissute 4:
  - stato InCorso non controllato nell'eccezione (il codice è giusto, mancava il caso «fallita senza ritorno con i
    lucchetti ancora presi»), controllo del contesto prima del passo 2, errore di lettura di `current` ignorato: tre
    test nuovi (`TestEccezioneDellAggiornamento` caso nuovo, `TestAggiornaAnnullatoDuranteIlBackup`,
    `TestAggiornaFallitoCorrenteNonLetta`), ciascuno verificato a mano contro il suo mutante;
  - 45, equivalente: il ramo `fermo` di `chiudi` non si raggiunge (chiamata sempre con «con ritorno»), in lista.
- Nel primo giro la 45 era caduta per `TestCandidatoFermatoDaNoi`, che con la slice non c'entra: sembra instabile (in
  lista).

## Banco
Giro intero verde **al primo giro** (istanza `grgo-s211c`, 32 minuti, memoria libera minima 29 GB): HTTP 133 scenari,
1775 passi, 0 inattese, 0 errori; browser 61 scenari, 0 inattese, 0 errori; nota 8 assente. Impronta del diff prima
del banco `6b0b5537…`, dopo le mutazioni identica (`6b0b5537…`).
Dopo il banco sono cambiati solo test (`cmd/gestrip/aggiorna_linux_test.go`): l'impronta dei file non di test
(`e85df28a…`) è uguale prima e dopo.

## Check
`scripts/check` verde (rilanciato dal capo-slice tre volte, l'ultima con l'esito del banco): voci 353, chiuse 298,
rosse 0, parziali 23, aperte 21, fuori v1 11; segreti e dati veri OK.

## In lista
- **Per la 212 (D-220, coordinatore):** se l'aiutante fallisce **prima** dello scambio e riavvia la vecchia (fermata
  non riuscita, interrotto prima dello scambio), la vecchia vede il giornale «in corso» (il lucchetto ce l'ha
  aggiorna, che sta ancora aspettando) e non parte; aggiorna poi chiude «fallita con ritorno pulito» ma nessuno riavvia
  il servizio. Il messaggio d'uscita suggerisce `sudo systemctl restart gestrip.service`. Rischio oggi zero (nessuna
  installazione vera prima di 212 e 217); dipende anche dal `Restart=` della T5.4.
- `AggiornamentoInCorso` prende il flock per un istante: se aggiorna parte proprio allora riceve «occupato» e va
  rilanciato (stesso limite accettato nella 210).
- Import senza cartella dati della macchina (pc-fisso, CI) non prende il lucchetto del giornale.
- Mutante 45: ramo `fermo` di `chiudi` irraggiungibile (si può semplificare).
- `TestCandidatoFermatoDaNoi` caduto una volta durante le mutazioni, verde al rilancio.
- Per la 217: systemd, unit path, permessi veri fra utente del servizio e root, blackout vero.

## Misure dei sottoagenti
- Perimetro: Opus, ~118k token, 40 strumenti, ~3 minuti.
- Implementatore: Opus, ~340k token in due giri (~31 + ~26 minuti). LSP: usato sì, poco (un `documentSymbol` su
  `cmd/gestrip/main.go`), utile per trovare `serve`, `importa` e i sottocomandi senza leggere 1476 righe.
- Revisore: Opus, ~141k token, ~4,5 minuti.
- Mutazioni: Opus, ~92k token, ~36 minuti.
