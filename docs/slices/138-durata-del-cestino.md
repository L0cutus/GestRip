# 138 — Durata del cestino

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 138 della tabella; domande
  **A** (30 di base, modificabile dal titolare fra 1 e 365) e **B** (le impostazioni solo al titolare)). Chi decide: **lo
  standalone** a `go-baseline` (`Trash.Config` in `lib/gestrip_standalone/trash/config.ex`, `TrashConfigLive`, la scheda
  «Cestino» di `Layouts.settings/1`, `trash_test.exs` «the window is the owner's», `trash_live_test.exs`).
- **Voci:** RIP-S-54, ADM-14. **Dipende da:** 137. **Dipendenze nuove:** nessuna. **Migrazioni nuove:** nessuna (la
  chiave `trash.retention_days` in `impostazioni` c'è già, l'import la copia).
- **Modelli:** implementatore Opus (~250k token, ~45 minuti di orologio). Revisore Opus (~110k token, ~17 minuti): 0 ALTA, 1 MEDIA, 4 BASSE, tutte corrette o spiegate.

## Cosa c'è

- **Dominio** (`internal/buste/cestino_durata.go`): `Buste.SalvaGiorniCestino` è `Trash.Config.put/2`. Legge il valore di
  adesso con `GiorniCestino` (la lettura della 136, **la sola**: la usano anche la conferma della scheda e `/cestino`, a ogni
  richiesta, quindi il valore nuovo vale dalla pagina dopo). Il campo non mandato tiene il valore; vuoto o di soli spazi
  «Campo obbligatorio.» (`empty_trimmed_string?`); non un intero (`\A[+-]?[0-9]+\z`, il cast di `:integer`: niente spazi
  ai bordi, decimali, «1_0») o una lista/mappa «Valore non valido.»; fuori da 1–365, anche oltre i 64 bit o negativo, «deve
  essere fra 1 e 365 giorni». Un rifiuto non scrive niente. Accettato: la chiave **solo se cambia**, scritta come intero
  («+007» → «7», `Integer.to_string`), e **sempre** `trash.configured` nella stessa transazione; un audit rifiutato, un
  attore vuoto o un guasto prima del commit non lasciano il valore nuovo.
- **Valore salvato rovinato** (non un numero, 0, 366, « 7», vuoto): si legge 30 dappertutto; salvare 30 sopra di lui non è
  un cambio (30 = 30), quindi non lo riscrive e l'audit ha `changed` vuoto, come lo standalone; salvare un altro numero lo
  sostituisce.
- **Pagina** (`internal/web/cestino_durata.go`, `pagine/cestino_durata.html`, tre regole in `app.css`): `GET` e `POST
  /settings/cestino`, `rottaConGuscio`, `soloTitolare`, CSRF. Scheda «Cestino» aperta (`schedaDelModello`), titolo «Cestino
  · Laboratorio». Il modulo `#trash-form` con `trash[retention_days]` (id `trash_retention_days`, number, min 1, max 365),
  «Salva» e `data-invio-unico`. Accettato: 302 alla pagina con «Impostazioni salvate.» (anche senza cambi). Rifiutato: la
  pagina (200) con il valore mandato e l'errore sotto il campo (`erroriCampo`). Modulo senza la mappa `trash[…]`, o con
  `trash`/`trash[]` testo o lista: ritorno alla pagina senza scritture né messaggi (il catch-all di `handle_event`). Un
  guasto: la pagina con «Impostazioni non salvate: riprova.», nel registro solo il tipo dell'errore.
- **Scheda nelle impostazioni:** compare da sola con la rotta (era già in `schedeImpostazioni`), fra «Utenti» e le schede
  solo Go; il dipendente non la vede (non vede le impostazioni).

## Testi (dallo standalone)

| Dove | Testo | Da |
|---|---|---|
| titolo | «Cestino» (page_title «Cestino») | `trash_config_live.ex` render/1, load/1 |
| frase | «Per quanti giorni un elemento cestinato resta contrassegnato come recuperabile. Scaduta la finestra non viene cancellato da solo: resta nel cestino, intero, e diventa soltanto candidato a una cancellazione definitiva, che è un atto del titolare.» | `:subtitle` |
| etichetta | «Giorni di recupero» | `<.input label=…>` |
| pulsante | «Salva» | `<.button>` |
| rimando | «Il cestino è in 🗑 Cestino.» (link a `/cestino`) | render/1 |
| conferma | «Impostazioni salvate.» | `put_flash(:info, …)` |
| fuori limite | «deve essere fra 1 e 365 giorni» (senza punto) | `validate_number(message: "deve essere fra #{@min_days} e #{@max_days} giorni")` |
| vuoto | «Campo obbligatorio.» | catalogo it, `can't be blank` |
| non un intero | «Valore non valido.» | catalogo it, `is invalid` |
| guasto | «Impostazioni non salvate: riprova.» | **solo Go** (il testo dei promemoria, 098); lo standalone scrive sotto il campo «non salvata: …» |
| scheda | «Cestino» | `Layouts.settings/1` |

## Audit

`trash.configured`, risorsa `trash`, id `config`, esito `ok`, attore e IP dell'utente, dati `{"changed":["retention_days"]}`
se il valore cambia, `{"changed":[]}` se no (anche con il campo non mandato). A **ogni** salvataggio accettato, mai sui
rifiuti, sui moduli falsi o sui guasti. Come `write/2` dello standalone.

**IP nell'audit (B4 della revisione, solo informazione):** il Go scrive anche l'IP di chi salva, lo standalone no. È così
per tutte le pagine portate (`audit.Contesto`); qui non cambia niente.

## Prove

`CGO_ENABLED=0 $HOME/sdk/go1.27.3/bin/go test -tags nodynamic` su `internal/buste`, `internal/web`, `tools/banco`: verdi.

- `internal/buste/cestino_durata_test.go`: `TestSalvaGiorniCestino` («+007» → «7», ora della riga, lettura nuova, audit
  con autore, IP, risorsa ed esito; lo stesso valore e il campo non mandato: niente riscritto, audit con `changed` vuoto;
  i bordi 1, 365, 30), `TestSalvaGiorniCestinoRifiuti` (0, 366, −1, ±20 cifre, vuoto, spazi, tab, « 45», «45 », «4.5»,
  «abc», «1_0», «0x1f», «+», lista: testo esatto e nessuna scrittura), `TestSalvaGiorniCestinoSopraRovinato` (cinque valori
  rovinati: letti 30, 30 sopra non riscrive, 9 sostituisce), `TestSalvaGiorniCestinoTuttoONiente` (senza attore, audit
  guasto, guasto prima del commit).
- `internal/web/cestino_durata_test.go`: `TestPaginaDurataCestino` (pagina, scheda aperta, campo con 30, 12 salvato,
  quattro rovinati → 30), `TestSalvaDurataCestino` (45: redirect, messaggio, campo, riga d'audit dell'utente; `/cestino`
  e la conferma della scheda del dipendente con 45 subito; lo stesso valore senza riscrivere; modulo senza il campo; 1, 365,
  30), `TestSalvaDurataCestinoRifiuti` (0, 366, −3, vuoto, spazi, «dieci», « 12 », «4.5», lista, lista + testo: 200, valore
  e errore sotto il campo, niente scritto; ricaricando 30), `TestDurataCestinoFalsiEPermessi` (senza CSRF e CSRF falso 403;
  moduli senza mappa, `trash` testo con il campo; dipendente GET e POST con il suo token → `/` con «Operazione riservata al
  titolare.», niente scritto, nessun link alla scheda; titolare retrocesso non salva), `TestSalvaDurataCestinoGuasto`
  (trigger `RAISE(ABORT, 'guasto-prova-138')`: messaggio, niente scritto, nel registro una sola riga d'errore, esatta, con
  il solo tipo; al primo `scripts/check` il controllo «niente "77" nel registro» era caduto per un id casuale di una
  richiesta: ora guarda solo la riga d'errore).
- Ritoccati: `ruoli_test.go` (righe «live /settings/cestino» e «evento save (TrashConfigLive)», `soloTitolare`),
  `guscio_test.go` (la scheda «Cestino» nelle impostazioni, le due rotte fra quelle con il guscio; `TestSchedeCresconoConLeRotte`
  ora usa la rotta finta `/settings/retention-foto`), `nuova_test.go` (`busteFinte`), `tools/banco/browser_test.go`
  (voce dello scenario nuovo), `internal/importer/correzioni_test.go` (`TestChiaviSoloGoComplete`: il file nuovo tocca
  `impostazioni`, ma solo con `trash.retention_days`, chiave dello standalone: nessuna chiave in `ChiaviSoloGo`).

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** (vedi sotto, «Esito di check»).

## Mutazioni

Fatte dall'implementatore con uno script (testo cambiato, test mirati di `internal/buste` o `internal/web`, file rimesso
e impronta SHA-256 confrontata): **35, tutte uccise**, più 6 dopo la revisione (R-W1, R-W2, R-W4, R-A6, W12b uccise;
R-W8 equivalente; W2 della prima lista non si applica più al codice nuovo, la sostituisce W12b). Al primo giro 31 uccise, 2 non compilavano (M11, W3: rifatte, uccise)
e 2 sopravvissute (W1, W12): aggiunti due casi ai test (`trash` testo insieme al campo; lista e testo dello stesso campo),
poi uccise. Dopo la revisione la lettura del modulo è deterministica (prima le forme lista/mappa del campo, poi il
testo): W12 non si applica più ed è diventata **W12b** (la lista non vista), uccisa con un solo invio. Script e log in
`to-be-deleted-after-use/_slice-138/`.

| # | Mutazione | Uccisa da |
|---|---|---|
| M1, M2 | bordi 1 o 365 esclusi | `TestSalvaGiorniCestino` |
| M3 | minimo non controllato | `TestSalvaGiorniCestinoRifiuti` |
| M4 | spazi non «Campo obbligatorio.» | `…Rifiuti` |
| M5 | lista presa per testo | `…Rifiuti` |
| M6 | la chiave scritta anche senza cambi | `TestSalvaGiorniCestino`, `…SopraRovinato` |
| M7 | la chiave mai scritta | tre test del dominio |
| M8 | `changed` sempre pieno | `TestSalvaGiorniCestino`, `…SopraRovinato` |
| M9 | azione `trash.configure` | tre test del dominio |
| M10 | senza il gancio prima del commit | `…TuttoONiente` |
| M11 | scritto il testo mandato («+007») | `TestSalvaGiorniCestino` |
| M12 | campo non mandato trattato come vuoto | `TestSalvaGiorniCestino` |
| M13 | risorsa `jobs` | `TestSalvaGiorniCestino` |
| M14 | sempre 30 | tre test del dominio |
| M15 | «tra» al posto di «fra» | `TestSalvaDurataCestinoRifiuti` |
| M16 | audit solo dei cambi | `TestSalvaGiorniCestino`, `…SopraRovinato` |
| W1 | `trash` testo non ferma il modulo | `TestDurataCestinoFalsiEPermessi` |
| W2 | lista presa per testo nel modulo | `TestSalvaDurataCestinoRifiuti` |
| W3 | modulo senza mappa salvato | `TestDurataCestinoFalsiEPermessi` |
| W4 | dopo il salvataggio alla home | `TestSalvaDurataCestino` |
| W5 | rifiuto senza il valore mandato | `…Rifiuti` |
| W6 | rifiuto senza l'errore | `…Rifiuti` |
| W7, W8 | POST o GET a `personale` | `TestDurataCestinoFalsiEPermessi`, `TestOgniRottaHaIlSuoPermesso` (W8 anche `TestMenuESchedeComeIPermessi`) |
| W9 | «Impostazione salvata.» | `TestSalvaDurataCestino` |
| W10 | guasto senza messaggio | `TestSalvaDurataCestinoGuasto` |
| W11 | l'errore nel registro | `TestSalvaDurataCestinoGuasto` |
| W12b | la lista del campo non vista (dopo la revisione; prima W12, il testo vince sulla lista) | `…Rifiuti` |
| T1 | `min="0"` | tre test web |
| T2 | valore fisso 30 | tre test web |
| T3 | frase cambiata | `TestPaginaDurataCestino`, `…Rifiuti` |
| T4 | rimando a `/settings/cestino` | `TestPaginaDurataCestino` |
| T5 | errori non disegnati | `…Rifiuti` |
| G1 | scheda non aperta | `TestPaginaDurataCestino` |
| G2 | titolo della pagina mancante | `TestPaginaDurataCestino` |

## Banco

- **Scenario browser nuovo `cestino-durata`** (`bench/browser/cestino-durata.json`, ricetta `cestinoDurata` in
  `tools/banco/browser/banco.mjs`), senza `prova_con` (la pagina non dipende dalle buste: stesse attese con e senza dati,
  quindi niente `atteso_dati` e nessuna chiave da ripetere lì). **Tutti i passi confrontati** nelle due app, PC e telefono:
  la pagina (percorso, titolo, scheda aperta, frase, etichetta, campo `trash[retention_days]:number:1:365`, 30, nessun
  errore, «Salva», rimando e link), il salvataggio di 45 («Impostazioni salvate.», nessun errore, resta su
  `/settings/cestino`, 45 anche ricaricando), 45 di nuovo (stesso messaggio), `/cestino` con la frase dei 45 giorni, 366 e 0
  (con la convalida del browser spenta: decide il server) con «deve essere fra 1 e 365 giorni», il valore mandato nel campo,
  nessun messaggio, stesso percorso; ricaricando 45; alla fine **30 rimesso** (in un `finally`, con la fase dell'errore
  conservata) e tre righe `trash.configured` per vista. **Nessun `solo_go`:** lo standalone salva con un evento LiveView e
  resta sulla pagina, il Go con un POST e il redirect (o la pagina ridisegnata): stesso percorso, stessi testi.
- **Scenario HTTP nuovo `cestino-durata-dipendente`** (`bench/scenari/`): il dipendente su `GET /settings/cestino` → 302 a
  `/`, come `promemoria-dipendente`.
- **Da guardare al primo giro:** dopo lo scenario la chiave `trash.retention_days` esiste con «30» (prima, nei dati, non
  c'era): si legge 30 come prima, `cestino` non cambia. Il guasto e i moduli falsi non sono nel banco (test Go).
- Controllato con `node --check` e i test di `tools/banco` (`TestScenariBrowserDelRepo` con la voce nuova).

Esito: **verde al primo giro** (s138a, 28/11). Configurazione: `gestrip-standalone:fab-225`, `sintetici-import`,
binari `gestrip` e `banco` compilati dal working tree (`CGO_ENABLED=0 -tags nodynamic`), «memoria libera» del
coordinatore; guardia sotto 10 GB mai scattata, minimo 17 413 104 kB (16,6 GiB) di `MemAvailable`. Circa 30 minuti.

- **s138a, HTTP:** 92 scenari, 1376 passi, 0 inattese, 0 errori, «BANCO VERDE». `cestino-durata-dipendente` verde.
- **s138a, browser:** 41 scenari, 82 viste, 49 differenze attese, **0 inattese**, 0 da decidere, 0 errori,
  «BANCO BROWSER VERDE».
- **`cestino-durata` verde** sulle due viste: tutti i campi uguali nelle due app e alle attese (45 salvato e riletto,
  `/cestino` con 45 giorni, 366 e 0 rifiutati, **30 rimesso** alla fine, tre `trash.configured` per vista). Nessuna nota
  né differenza dello scenario. Ricetta e scenari nuovi non sono stati corretti.
- **`cestino` dopo `cestino-durata`:** nelle due app e nelle due viste la frase di `/cestino` dice di nuovo **30 giorni**;
  le sole differenze restano i `solo_go` della 137 (`cestino.stato`, D-125; `di-nuovo.percorso`).
- **`scripts/check` con `GESTRIP_BANCO_ESITO` (esito s138a, salvato fuori dall'istanza prima di `banco giu`):** verde;
  voci 353, chiuse 239, **rosse 0**, parziali 16 (aperte 87, fuori v1 11).
- **`banco giu`** di s138a senza avanzi: nessun container, rete o volume (`banco controlla`: «AVANZI: nessuno»),
  cartella dell'istanza tolta.
- Nessuna PNG del manuale toccata (impronte uguali prima e dopo).

## Per il manuale

Una riga in `docs/manuale/da-scrivere.md` per il capitolo 12 (146): la scheda, i limiti, il messaggio, il valore nuovo
subito, e che cambiare i giorni non cancella niente.

## LSP

2 chiamate a gopls, tutte e due utili: `findReferences` su `Buste.GiorniCestino` (la lettura sta in `scheda.go` e in
`cestino_pagina.go`, quindi una sola lettura condivisa basta perché scheda e `/cestino` usino subito il valore nuovo) e
`findReferences` sulla stessa funzione dopo le modifiche (nessuna lettura nuova di `trash.retention_days` fuori da lì). Il
resto con grep e lettura.

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** al terzo giro (il primo per `gofmt` sul test del dominio,
il secondo per `TestChiaviSoloGoComplete` e per il controllo del registro di `TestSalvaDurataCestinoGuasto`, tutti e due
corretti). Voci 353: chiuse 57, rosse 0, parziali 198, aperte 87, fuori v1 11 (RIP-S-54 e ADM-14 da aperte a parziali);
segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`.

## Revisione

Revisore Opus indipendente (~110k token, ~17 minuti): **0 ALTA, 1 MEDIA, 4 BASSE, tutte corrette o spiegate.** Mutazioni
del revisore: 18, 14 uccise; W8 equivalente (rimette «30» quando il valore è già 30); W1, W2 e W4, sopravvissute, ora
uccise dalle correzioni (rifatte dall'implementatore come R-W1, R-W2, R-W4: uccise; R-W8 sopravvive, equivalente).
Script e log del revisore in `to-be-deleted-after-use/_slice-138/rev-opus/`.

1. **MEDIA, `moduloCestinoDurata`:** con lista e testo dello stesso campo l'esito dipendeva dall'ordine casuale della mappa
   del modulo, e il test ripetuto 5 volte prendeva il difetto circa una volta su due (16 su 30 senza la guardia).
   **Corretta:** lettura deterministica in due passi (prima `trash[retention_days][…]`, che vince sempre, poi il testo
   `trash[retention_days]`); il test ora fa un solo invio e controlla campo vuoto ed errore insieme.
2. **BASSA, l'ultimo valore:** nessun test che vincesse l'ultimo. **Corretta:** `trash[retention_days]` mandato due volte
   (12 poi 45 → 45; 45 poi 12 → 12) in `TestSalvaDurataCestino` (uccide R-W1).
3. **BASSA, `trash[]`:** la condizione non era provata. **Corretta:** `trash[]=1` con `trash[retention_days]=12` non
   salva (`TestDurataCestinoFalsiEPermessi`, uccide R-W2).
4. **BASSA, il guasto:** il test guardava solo che il testo ci fosse. **Corretta:** il blocco intero
   `<div role="alert" class="flash flash-errore">Impostazioni non salvate: riprova.</div>`, una volta sola e prima delle
   impostazioni (uccide R-W4).
5. **BASSA, informazione (B4):** l'IP nell'audit, vedi «Audit»; niente cambiato.
6. **A6 del revisore:** senza `defer tx.Rollback()` il test si bloccava fino ai 10 minuti di `go test`. **Corretto:**
   `TestSalvaGiorniCestinoTuttoONiente` dopo ogni errore chiede la connessione di scrittura con un limite di 2 secondi e
   cade subito («la scrittura è ancora occupata»); rifatta come R-A6: uccisa in 4 secondi.

**Domanda (a) del revisore:** lo standalone mostra «non salvata: …» sotto il campo solo quando un changeset rifiuta (la
riga delle impostazioni o quella dell'audit); con un guasto vero del database lancia un'eccezione e non mostra nessun
messaggio. Il Go in quel caso dice «Impostazioni non salvate: riprova.» (D-127).

## Dubbi

Decisi nella **D-127**: restano tutte e tre le scelte qui sotto. La (1) l'ha decisa Stefano il 28/11/2026, la (2) e la (3)
il coordinatore.

1. **Guasto del database:** il Go ridisegna con «Impostazioni non salvate: riprova.» (il testo dei promemoria, 098);  lo
   standalone con un guasto vero lancia un'eccezione senza messaggio («non salvata: …» sotto il campo solo quando un
   changeset rifiuta). Resta il testo del Go (D-127).
2. **Modulo falso senza la mappa `trash`:** nessun messaggio, come lo standalone (`{:noreply, socket}`); i promemoria del
   Go invece dicono «Richiesta non riconosciuta: nessuna impostazione salvata.». Ho seguito lo standalone.
3. **Valore rovinato e 30:** come lo standalone, salvare 30 sopra un valore rovinato non lo riscrive (resta rovinato, si
   legge 30). Innocuo, ma lo segnalo.

## CI

Prima CI di `3aa0da1` (run 46195423205) rossa sul passo «test»: nel primo giro è caduto `TestNienteOrfani`
(`internal/sidecar`, «aspettavo il pid del nipote», `sidecar_linux_test.go:594`), che la 138 non tocca. Il passo esce con
1 anche se il secondo giro passa: è voluto (dal commit `010ff0f`, il secondo giro serve solo a leggere l'errore). Verde in
locale due volte con le condizioni della CI; verde al rilancio del 01/12/2026. Test instabile in lista: voce 18 dei
«Difetti in lista» di `docs/domande-aperte.md`.
