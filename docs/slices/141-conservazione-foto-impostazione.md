# 141 — Conservazione delle foto, l'impostazione

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 141 della tabella; domanda **D**
  (a): compressione dopo 12 mesi, cancellazione dopo 24, modificabili fra 1 e 120; domanda **B**: le impostazioni solo al
  titolare). Chi decide: **lo standalone** a `go-baseline` (`PhotoRetention.Config` in
  `lib/gestrip_standalone/photo_retention/config.ex`, `PhotoRetentionLive`, la scheda «Foto» di `Layouts.settings/1`,
  `photo_retention_test.exs` «defaults to twelve and twenty-four months and records only accepted changes»,
  `photo_retention_live_test.exs`, il catalogo `errors.po`). Modello nel Go: la 138 (durata del cestino).
- **Voci:** RIP-S-56, ADM-15. **Dipende da:** niente. **Dipendenze nuove:** nessuna. **Migrazioni nuove:** nessuna (le
  chiavi `photo_retention.*` stanno in `impostazioni`; l'import copia tutte le chiavi dello standalone).
- **Non è di questa slice:** la compressione e la cancellazione vere delle foto (142, 143). Qui ci sono solo
  l'impostazione e la sua lettura, `buste.LeggiConservazioneFoto`, che la 142 userà.
- **Modelli:** implementatore Opus (~170k token, ~60 minuti di orologio, mutazioni e check compresi; correzioni della
  revisione ~15k token, ~10 minuti). Revisore Opus (~75k token, ~25 minuti): 0 ALTA, 1 MEDIA, 1 BASSA (due test aggiunti,
  codice invariato), più un punto lasciato al coordinatore.
- **Banco:** verde al primo giro (s141a, 02/12/2026): HTTP 93 scenari e 1379 passi, browser 42 scenari e 84 viste, 0
  inattese; `scripts/check` con l'esito del banco verde, rosse 0.

## Cosa c'è

- **Lettura** (`internal/buste/conservazione_foto.go`, `LeggiConservazioneFoto(ctx, q)` e `Buste.ConservazioneFoto`):
  `get/0` dello standalone. Ogni chiave assente, non un intero (`strconv.ParseInt` = `Integer.parse` preso per intero:
  niente spazi, «_», decimali) o fuori da 1–120 vale la sua base, 12 o 24; se poi la cancellazione **non è maggiore**
  della compressione valgono **tutte e due** le basi (`valid_pair?/2`: «30» e «24» si leggono 12 e 24, anche se ognuno
  da solo era buono). Funziona sul database di lettura e dentro una transazione (`*sql.Tx`), così la 142 può leggere le
  soglie nella stessa transazione in cui decide. Una lettura non riuscita è un errore, mai le basi.
- **Salvataggio** (`Buste.SalvaConservazioneFoto`): `put/2`. Nella transazione di scrittura legge le soglie di adesso,
  poi per ciascun campo: non mandato = il valore di adesso; vuoto o di soli spazi «Campo obbligatorio.»; non un intero o
  una lista/mappa «Valore non valido.»; sotto 1 «Almeno 1.», sopra 120 «Al massimo 120.» (anche oltre i 64 bit). Poi
  il confronto `validate_delete_after_compression/1`: se la cancellazione non è maggiore della compressione, «deve essere
  maggiore della soglia di compressione» sotto la **cancellazione**, **prima** del suo eventuale errore di numero (Ecto
  mette l'ultimo errore aggiunto in testa). Il confronto usa il valore di adesso per un campo non mandato o con un cast
  fallito (come `get_field`), e non c'è se un campo è vuoto. Un rifiuto non scrive niente.
- **Accettato** (`write/3`): **sempre** le due chiavi, scritte come interi («+018» → «18»), anche senza cambi, e
  **sempre** `photo_retention.configured` nella stessa transazione. Un attore vuoto, un audit rifiutato, una chiave
  rifiutata o un guasto prima del commit non lasciano niente. Un valore salvato rovinato viene quindi sostituito dal
  primo salvataggio accettato (diverso dalla 138, dove la chiave si scrive solo se cambia: qui lo standalone le scrive
  sempre).
- **Pagina** (`internal/web/conservazione_foto.go`, `pagine/conservazione_foto.html`, tre regole in `app.css`): `GET` e
  `POST /settings/retention-foto`, `rottaConGuscio`, `soloTitolare`, CSRF. Scheda «Foto» aperta, titolo «Ritenzione foto ·
  Laboratorio». Il modulo `#photo-retention-form` con `photo_retention[compress_after_months]` e
  `photo_retention[delete_after_months]` (number, min 1, max 120), «Salva», `data-invio-unico`. Accettato: 302 alla
  pagina con «Politica salvata.» (anche senza cambi). Rifiutato: la pagina (200) con i valori mandati (un campo non
  mandato con il valore di adesso, una lista vuota) e gli errori sotto ciascun campo. Modulo senza la mappa
  `photo_retention[…]`, o con `photo_retention`/`photo_retention[]` testo o lista (anche insieme ai campi): ritorno alla
  pagina con il flash d'errore «Richiesta non valida.», niente scritto (la seconda clausola di `handle_event("save")`).
  Un guasto: la pagina con «Impostazioni non salvate: riprova.», nel registro solo il tipo dell'errore.
- **Scheda nelle impostazioni:** c'era già in `schedeImpostazioni`; ora compare perché la rotta c'è, fra «Cestino» e le
  schede solo Go. Il dipendente non la vede.

## Testi (dallo standalone)

| Dove | Testo | Da |
|---|---|---|
| titolo | «Ritenzione foto» (page_title «Ritenzione foto») | `photo_retention_live.ex` load/1, render/1 |
| frase | «Le foto delle riparazioni concluse vengono compresse alla prima soglia e rimosse alla seconda, soltanto dopo un backup verificato. Riparazioni attive o riaperte, firme, documenti e foto delle vendite non fanno parte di questa politica.» | `:subtitle` |
| etichette | «Comprimi dopo (mesi)», «Elimina dopo (mesi)» | `<.input label=…>` |
| pulsante | «Salva» | `<.button>` |
| conferma | «Politica salvata.» | `put_flash(:info, …)` |
| modulo falso | «Richiesta non valida.» (flash d'errore) | `handle_event("save", _params, …)` |
| sotto 1 / sopra 120 | «Almeno 1.» / «Al massimo 120.» | `validate_number`, catalogo it |
| cancellazione non maggiore | «deve essere maggiore della soglia di compressione» (senza punto) | `validate_delete_after_compression/1` |
| vuoto | «Campo obbligatorio.» | catalogo it, `can't be blank` |
| non un intero | «Valore non valido.» | catalogo it, `is invalid` |
| guasto | «Impostazioni non salvate: riprova.» | **solo Go** (come la 138, D-127); vedi il dubbio 1 |
| scheda | «Foto» | `Layouts.settings/1` |

## Audit

`photo_retention.configured`, risorsa `photo_retention`, id `config`, esito `ok`, attore e IP dell'utente, dati
`{"accepted":{…},"changed":[…],"previous":{…}}`: `changed` sono i campi cambiati nell'ordine compressione,
cancellazione (anche vuoto), `previous` le soglie lette prima (già normalizzate: con valori rovinati, le basi),
`accepted` quelle salvate. A **ogni** salvataggio accettato, mai sui rifiuti, sui moduli falsi o sui guasti. Le chiavi
del JSON sono in ordine alfabetico (Go), come per gli altri audit.

## Prove

`CGO_ENABLED=0 $HOME/sdk/go1.27.3/bin/go test -tags nodynamic` su `internal/buste`, `internal/web`, `internal/importer`,
`tools/banco`: verdi.

- `internal/buste/conservazione_foto_test.go`: `TestSalvaConservazioneFoto` (basi 12 e 24; «+018» e «030» → «18» e «30»
  con l'ora, la lettura, l'audit esatto con `changed`, `previous`, `accepted`, autore, IP, risorsa, esito; gli stessi
  valori: chiavi riscritte con l'ora nuova e `changed` vuoto; un campo solo; nessun campo; i bordi 1/2, 119/120, 1/120),
  `TestSalvaConservazioneFotoRifiuti` (25 casi: bordi, oltre i 64 bit, vuoti, spazi, non interi, lista, il confronto
  con il valore di adesso dopo un cast fallito o un campo non mandato, l'ordine dei due errori sotto la cancellazione;
  niente scritto), `TestConservazioneFotoRovinata` (20 coppie salvate rovinate, anche la coppia non valida → 12 e 24;
  la stessa lettura dentro una transazione; il primo salvataggio riscrive le chiavi pulite),
  `TestSalvaConservazioneFotoTuttoONiente` (senza attore, audit guasto, chiave guasta, guasto prima del commit, lettura
  non riuscita; la scrittura mai lasciata occupata).
- `internal/web/conservazione_foto_test.go`: `TestPaginaConservazioneFoto` (pagina, scheda aperta, campi con 12 e 24,
  6 e 36 salvati, cinque coppie rovinate), `TestSalvaConservazioneFotoWeb` (18/30: redirect, messaggio, campi, riga
  d'audit esatta dell'utente; di nuovo; un campo; nessun campo; l'ultimo valore vince; bordi),
  `TestSalvaConservazioneFotoRifiutiWeb` (8 rifiuti con valori ed errori sotto i campi giusti, la mappa di un campo che
  vince sul testo, ricaricando 12 e 24), `TestConservazioneFotoFalsiEPermessi` (403 senza CSRF o con CSRF falso; sette
  moduli falsi con «Richiesta non valida.» una volta sola e consumato alla pagina dopo; dipendente GET e POST a / con
  «Operazione riservata al titolare.», nessun link alla scheda; titolare retrocesso), `TestSalvaConservazioneFotoGuasto`
  (trigger `RAISE(ABORT, 'guasto-prova-141')`: messaggio nel suo blocco, campi con le soglie salvate, una sola riga
  d'errore nel registro, col solo tipo).
- Ritoccati: `ruoli_test.go` (la riga «live /settings/retention-foto» ora ha la rotta Go; riga nuova «evento save
  (PhotoRetentionLive)», `soloTitolare`), `guscio_test.go` (la scheda «Foto» nelle impostazioni, le due rotte fra quelle
  con il guscio; `TestSchedeCresconoConLeRotte` usava la rotta finta `/settings/retention-foto`, che ora c'è davvero:
  il test aggiunge per sé una scheda finta «Prova» e controlla che compaia solo con la sua rotta), `nuova_test.go`
  (`busteFinte`), `tools/banco/browser_test.go` (voce dello scenario nuovo), `internal/importer/correzioni_test.go`
  (`TestChiaviSoloGoComplete`: il file nuovo tocca `impostazioni`, solo con chiavi dello standalone).

## Mutazioni

Fatte dall'implementatore con `to-be-deleted-after-use/_slice-141/muta.py` (testo cambiato, test mirati di
`internal/buste` o `internal/web`, file rimesso e impronta SHA-256 confrontata: sempre uguale, e uguale a
`sha-prima.txt` alla fine). **33 mutazioni: 31 uccise, 1 equivalente, 1 che non compilava (rifatta, uccisa).** Al primo
giro M20 (un errore di lettura preso per le basi) è sopravvissuta: aggiunto il caso «lettura non riuscita» a
`TestSalvaConservazioneFotoTuttoONiente`, poi uccisa.

**Dopo la revisione** (revisore Opus: 18 mutazioni, 15 uccise e 3 vive; il codice non cambia, si aggiungono due test):
- **R1** (MEDIA): l'errore della **seconda** lettura (la chiave della cancellazione) ignorato. Il caso «lettura non
  riuscita» usava un contesto annullato e cadeva già alla prima lettura. Aggiunto a `TestSalvaConservazioneFotoTuttoONiente`
  un lettore finto (`secondaGuasta`) che sbaglia solo alla seconda query: **uccisa**.
- **S2** (BASSA): la cancellazione sotto 1 senza il confronto (nel Go: `castMesiFoto` che dà nil invece dello 0). Aggiunto a
  `TestSalvaConservazioneFotoRifiuti` il caso 12/0 → sotto «Elimina» «deve essere maggiore della soglia di compressione» e
  poi «Almeno 1.», nell'ordine dello standalone: **uccisa**.
- **W1 del revisore** (BASSA 3: gli errori nascosti sotto un campo non mandato, `used_input?`): il coordinatore ha scelto
  di tenere il Go com'è (vedi «Differenza nota»). Fissato con `TestConservazioneFotoErroreSottoCampoNonMandato`; rifatta
  come **RW1** (nel Go: `mostraConservazioneFoto` che toglie gli errori del campo non mandato): **uccisa**.
Rifatte con lo stesso script (righe «dopo la revisione» in `muta.log`), impronte SHA-256 uguali.

| # | Mutazione | Uccisa da |
|---|---|---|
| M1 | coppia letta valida con cancellazione = compressione | `TestConservazioneFotoRovinata` |
| M2 | coppia non valida: tenuta la compressione salvata | `…Rovinata` |
| M3 | lettura senza il limite di 120 | `…Rovinata` |
| M4 | 0 accettato | `TestSalvaConservazioneFotoRifiuti` |
| M5 | 120 rifiutato | `TestSalvaConservazioneFoto` |
| M6 | cancellazione uguale alla compressione accettata | `…Rifiuti` |
| M7 | errore del confronto dopo quello di numero | `…Rifiuti` |
| M8 | lista: niente confronto | `…Rifiuti` |
| M9 | campo vuoto: confronto con il valore di adesso | `…Rifiuti` |
| M10 | campo non mandato preso per vuoto | tre test del dominio |
| M11 | non intero: niente confronto | `…Rifiuti` |
| M12 | `changed` della cancellazione confrontato con la compressione | `TestSalvaConservazioneFoto` |
| M13 | `previous` con i valori nuovi | `TestSalvaConservazioneFoto` |
| M14 → M14b | ora fissa nella riga (M14 non compilava; M14b uccisa) | `TestSalvaConservazioneFoto`, `…Rovinata` |
| M15 | senza il gancio prima del commit | `…TuttoONiente` |
| M16 | soglie di adesso lette fuori dalla transazione | **equivalente**: c'è una sola connessione di scrittura, che la transazione tiene; nessuno può scrivere fra la lettura e la scrittura |
| M17 | azione `photo_retention.configure` | tre test del dominio |
| M18 | «Al massimo 120» senza punto | `…Rifiuti` |
| M19 | `changed` null invece di lista vuota | `TestSalvaConservazioneFoto` |
| M20 | errore di lettura preso per le basi | `…TuttoONiente` (dopo il caso nuovo) |
| W1 | `photo_retention[]` non ferma il modulo | `TestConservazioneFotoFalsiEPermessi` |
| W2 | modulo falso senza «Richiesta non valida.» | `…FalsiEPermessi` |
| W3 | lista/mappa di un campo presa per testo | `TestSalvaConservazioneFotoRifiutiWeb` |
| W4 | vince il primo valore | `TestSalvaConservazioneFotoWeb` |
| W5 | lista mandata ridisegnata con il valore di adesso | `…RifiutiWeb` |
| W6 | «Impostazioni salvate.» | `TestSalvaConservazioneFotoWeb` |
| W7 | POST a `personale` | `…FalsiEPermessi`, `TestOgniRottaHaIlSuoPermesso` |
| W8 | rifiuto ridisegnato con i valori di adesso | `…RifiutiWeb` |
| W9 | l'errore intero nel registro | `TestSalvaConservazioneFotoGuasto` |
| T1 | errori della compressione sotto la cancellazione | `…RifiutiWeb` |
| T2 | titolo «Conservazione foto» | `TestPaginaConservazioneFoto`, `…RifiutiWeb` |
| G1 | scheda «Cestino» aperta al posto di «Foto» | `TestPaginaConservazioneFoto` |

## Banco

Controllato con `node --check` e i test di `tools/banco` (`TestScenariBrowserDelRepo` con la voce nuova), poi lanciato
dal capo-slice (esito in fondo alla sezione).

- **Scenario browser nuovo `conservazione-foto`** (`bench/browser/conservazione-foto.json`, ricetta `conservazioneFoto` in
  `tools/banco/browser/banco.mjs`), senza `prova_con` (la pagina non dipende dalle buste). **Tutti i passi confrontati**
  nelle due app, PC e telefono: la pagina (percorso, titolo, scheda aperta, frase, etichette, i due campi
  `…:number:1:120`, 12/24, nessun errore, «Salva»); 18/30 salvati («Politica salvata.», riletti ricaricando); gli stessi
  di nuovo; tre rifiuti con la convalida del browser spenta: 24/12, 130/125 (sotto «Elimina» i due errori **nell'ordine**
  «deve essere maggiore… | Al massimo 120.»), 0/vuoto («Almeno 1.» e «Campo obbligatorio.»); un **modulo falso** (i due
  campi rinominati `photo_retention`, quindi un testo e non la mappa: «Richiesta non valida.» nel flash d'errore);
  ricaricando 18/30; alla fine **12/24 rimessi** (in un `finally`) e tre righe `photo_retention.configured` per vista.
  **Nessun `solo_go`.**
- **Scenario HTTP nuovo `conservazione-foto-dipendente`** (`bench/scenari/`): il dipendente su
  `GET /settings/retention-foto` → 302 a `/`, come `cestino-durata-dipendente`.
- **Da guardare al primo giro:** (a) l'ordine dei due errori sotto «Elimina» (130/125) l'ho **dedotto** da Ecto (l'ultimo
  errore aggiunto va in testa), non provato sullo standalone: se il banco lo dà al contrario, va corretto il Go
  (`castMesiFoto`/`SalvaConservazioneFoto`) e il test, non lo scenario. (b) Il modulo falso nello standalone passa per
  `phx-submit` con i nomi cambiati: Plug fa di `photo_retention` un testo, quindi la seconda clausola; se lo standalone
  rispondesse diversamente, il passo `falso` lo dice. (c) Dopo lo scenario le due chiavi esistono con «12» e «24»
  (prima, nei dati, non c'erano): si leggono come prima.

Esito: **verde al primo giro** (s141a, 02/12/2026). Configurazione: `gestrip-standalone:fab-225`, `sintetici-import`,
binari `gestrip` e `banco` compilati dal working tree (`CGO_ENABLED=0 -tags nodynamic`), «memoria libera» del
coordinatore; guardia sotto 10 GB mai scattata, minimo 29 714 848 kB (28,3 GiB) di `MemAvailable`. Circa 30 minuti.

- **s141a, HTTP:** 93 scenari, 1379 passi, 0 inattese, 0 errori, «BANCO VERDE». `conservazione-foto-dipendente` verde.
- **s141a, browser:** 42 scenari, 84 viste, 49 differenze attese, **0 inattese**, 0 da decidere, 0 errori,
  «BANCO BROWSER VERDE».
- **`conservazione-foto` verde** sulle due viste: tutti i campi uguali nelle due app e alle attese. Punto (a): lo
  standalone dà sotto «Elimina» **lo stesso ordine** del Go, «deve essere maggiore della soglia di compressione | Al
  massimo 120.», e «Al massimo 120.» sotto «Comprimi»; Go e test non cambiano. Punto (b): il modulo falso dà «Richiesta non
  valida.» anche nello standalone, senza messaggio, restando su `/settings/retention-foto`. Punto (c): **12/24 rimessi**
  alla fine, tre `photo_retention.configured` per vista. Ricetta e scenari nuovi non sono stati corretti.
- **`scripts/check` con `GESTRIP_BANCO_ESITO` (esito s141a, salvato fuori dall'istanza prima di `banco giu`):** verde;
  voci 353, chiuse 242, **rosse 0**, parziali 16 (aperte 84, fuori v1 11).
- **`banco giu`** di s141a senza avanzi: nessun container, rete o volume (`banco controlla`: «AVANZI: nessuno»),
  cartella dell'istanza tolta.
- Nessuna PNG del manuale toccata (impronte uguali prima e dopo).

## Per il manuale

Una riga in `docs/manuale/da-scrivere.md` per il capitolo 12 (146): la scheda «Foto», i due numeri, il vincolo, il
messaggio, che valgono solo per le buste chiuse e mai senza un backup verificato, e che cambiare i mesi non comprime né
cancella niente subito.

## LSP

gopls usato per 4 chiamate: `findReferences` su `reInteroCestino` (la regex del cast di `:integer` della 138: ora la
usano `cestino_durata.go` e `conservazione_foto.go`, nessun'altra copia), `goToImplementation` sull'interfaccia
`web.Buste` (17 implementazioni, tutte di test: le finte incorporano l'interfaccia, solo `busteFinte` ha dovuto avere i
due metodi nuovi), `documentSymbol` su `conservazione_foto.go` e `findReferences` su `LeggiConservazioneFoto` (usata da
`ConservazioneFoto`, dal salvataggio e dal test della transazione). Una prima `findReferences` è caduta con «no
identifier found» perché gopls aveva ancora il file prima di `gofmt`. Il resto con grep e lettura.

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde al primo giro** (log in
`to-be-deleted-after-use/_slice-141/check.log`). Voci 353: chiuse 57, rosse 0, parziali 201, aperte 84, fuori v1 11
(RIP-S-56 e ADM-15 hanno ora i loro segni sui test della 141);
segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`. **Dopo le correzioni della revisione:** di nuovo verde, stessi numeri
(`check-dopo-rev.log`).

## Dubbi (decisi dal coordinatore, 02/12/2026)

1. **Guasto del database.** Lo standalone, quando la riga delle impostazioni o quella dell'audit viene rifiutata,
   mostra sotto «Elimina dopo (mesi)» «politica non salvata: impostazioni rifiutate» o «politica non salvata: audit
   rifiutato»; con un guasto vero lancia un'eccezione. Il Go mostra «Impostazioni non salvate: riprova.» nel flash
   d'errore, come la durata del cestino (D-127). **Raccomandazione:** tenere il testo del Go, per coerenza con la D-127
   (i due rifiuti dello standalone nel Go sono guasti: lo schema non ha changeset che rifiutano).
   **Deciso:** testo del Go; il coordinatore ha esteso la **D-127** a `/settings/retention-foto`.
2. **«Audit solo dei cambi accettati» del piano.** La riga del piano si può leggere come «audit solo quando i valori
   cambiano». Lo standalone scrive `photo_retention.configured` a **ogni** salvataggio accettato, anche senza cambi
   (con `changed` vuoto), e mai sui rifiuti: è il senso del titolo del suo test «records only accepted changes». Ho
   seguito lo standalone. **Raccomandazione:** tenere così (come la 138, `trash.configured` anche senza cambi).
   **Deciso:** audit a ogni salvataggio accettato, come lo standalone; la riga del piano va letta come «audit solo dei
   salvataggi **accettati**», non «solo quando i valori cambiano».
3. **Modulo falso con un messaggio, cestino senza.** Qui un modulo falso dice «Richiesta non valida.» (lo standalone lo
   fa per questa pagina); la durata del cestino (138) torna alla pagina senza dire niente (lo standalone non ha la
   clausola). Due comportamenti diversi in due schede vicine, tutti e due come lo standalone. **Raccomandazione:**
   lasciarli così; è solo da sapere.
   **Deciso:** tutte e due come lo standalone. La differenza resta: `/settings/retention-foto` risponde a un modulo falso
   con «Richiesta non valida.», `/settings/cestino` torna alla pagina senza messaggio.
4. **Valori salvati rovinati e la 142 (deciso da Stefano nella D-130).** Con una chiave rovinata la 141 legge le basi
   12 e 24, come lo standalone, e resta così. La 142 invece, con la chiave rovinata, **non cancella** e scrive un avviso
   (D-130): è una regola della 142, non di questa slice.
