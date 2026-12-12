# 189 — Registro di emergenza: chiusura del lato tecnico (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md` (riga 189), approvato da Stefano l'08/12/2026;
  via dell'Orchestratore del 12/12 («ok per stanotte», dalla 189). Il coordinatore ha deciso: oggi solo la 189; la 190
  (manuale) dopo la 184; il controllo di `riparazione_id` pieno sul banco nella **189b** (giro con la 184).
- **Voci:** EME-17 (prova di firma J fatta: Stefano 11/12 «prova di firma è tutta ok»; firma CAdES valida e allegato
  uguale all'export, verificati dal coordinatore) ed EME-23 (formati di pagine, CSV e PDF fatti e confrontati 180–188,
  ok del coordinatore) escono da `vociDivise`; nota di EME-22 aggiornata. EME-12 ed EME-13 restano senza rotta fino
  alla 184 (fissato da `TestEmergenzaPermessiConLaRotta`, ok del coordinatore).
- **D:** applicate D-186, D-183, D-182 (nessuna nuova). Nessuna riga in `bench/deviazioni.json` per le tre: il banco
  non le vede (la D-186 ha uno scenario solo Go, `solo_go: "D-186"`); ok del coordinatore.
- **Modelli:** implementatore Opus (~249k token / ~60 min); revisione Opus in sola lettura (~118k token / 3 min), poi
  mutazioni (~32k token in più). LSP: nessuna chiamata (implementatore e revisore).

## Cosa cambia

- **D-186** (`internal/buste/consegne.go`, `BustaDelNumeroScritto`): nella scansione del registro il numero
  dell'etichetta senza anno con più buste valide è il rifiuto «Più buste corrispondono a «X»: scrivi il numero con
  l'anno o usa il QR.» e non si scrive niente, anche se una sola è dell'anno in corso. **Solo nel registro:** consegne,
  lotti e ritiri scelgono ancora l'anno in corso (D-89). Scenario nuovo `bench/scenari/emergenza-numero-scritto.json`
  (solo Go, buste sintetiche 0045/25 e 0045/26); testo della D-173 aggiornato in SVILUPPO; ricevuta 183 annotata.
- **D-183** (`senzaBannerEmergenza` in `internal/web/emergenza.go`, usata da `accesso.go`): sulla pagina della firma
  niente banner e nessuna lettura dell'evento. Ricevuta 180 e SVILUPPO corretti.
- **D-182**: «Campo obbligatorio.» per i mesi della garanzia vuoti, scritta in SVILUPPO e in `domande-aperte.md` (voce 40).
- **Voce 41**: con il registro illeggibile `/settings/backup` e `/settings/backup/ripristino` non danno 500 e non
  mostrano il banner; se il registro si legge, il banner c'è (`TestEmergenzaRegistroGuasto`).
- **Riga del piano:** EME-22 controllata tutta (`internal/emergenza/audit_test.go`: chiavi dei dati come
  `emergency_register.ex`, mai cliente, descrizione, motivo o matricola; nessuna riga se l'audit non si scrive);
  `TestEmergenzaPermessiConLaRotta`; segni ricontrollati; commenti di `stampanti_test.go` e `TestCondividiPDFSullePagine`
  che vuole le quattro pagine con `data-share-pdf`; `docs/PIANO.md` con `internal/emergenza` (incongruenza 1). Note
  «Go (slice …)» proposte al coordinatore per l'inventario.
- **B1** (revisione 188, `internal/pdf/allegato.go`): rifiuto di una xref con voci `>= /Size`.
- **B6** (`internal/pdf/lettura/oggetti.go`, `apri` e `leggiXref`): con `/Prev` negativo il codice di prima **andava in
  panico** (`index out of range [-1]`, provato col test prima della correzione); ora è un errore. **Scelta voluta**
  (ok del coordinatore): anche `/Prev 0` è un errore (prima valeva «nessun /Prev»; a 0 c'è `%PDF`, mai una xref; nel Go
  scrive `/Prev` solo `AllegaCSV`, mai 0).
- **`TestServeOptionsAsterisco`** (`cmd/gestrip/main_test.go`): difetto del test, non del server (che aspetta già i suoi
  lavori): ora il test ferma `serve` e lo aspetta prima che la TempDir si pulisca.

## Revisione

Nessuna ALTA, nessuna MEDIA. Verificato sul codice: `BustaDelNumeroScritto` ha un solo chiamante (il registro), consegne
e raccolta invariate; lo scenario nuovo discrimina (col codice vecchio «45» darebbe la 21/26) e non disturba gli scenari
dopo; la firma è disegnata solo da `firma.go`; backup e ripristino sono gli unici render esentati.
- BASSA 1 (`/Prev 0`): caso aggiunto al test, scelta scritta qui.
- BASSA 2 (ricevuta 183 superata): annotata.
- BASSA 3 (scenario fragile se si rompe a metà, come la forgiata): accettata, dà fallimenti a cascata, mai un falso verde.
- BASSA 4 (D-186 solo nel registro): scritta in SVILUPPO.

## Mutazioni

Revisore Opus, dopo il banco: **27**, tutte compilano, **24 uccise** (D-186 4 su 6, banner/firma/backup 6 su 6, B1 7 su
7 di cui 3 solo con test nuovi, B6 3 su 4, `copertura.go` 3 su 3). Test nuovi: caso `/Prev 0` in
`TestPrevFuoriDalFile`, `TestLeggiXrefFuoriDalFile`, tre casi di `TestAllegaCSVRifiuti` (sottosezione più alta in testa,
oltre int64, sottosezione vuota oltre `/Size` accettata). **Sopravvissute equivalenti (3):** il codice normalizzato
nel rifiuto (i `RIP-…` hanno l'anno, non arrivano al rifiuto); «nessuna scrittura» forzata a vero (senza busta la UPDATE
non trova righe; il test guarda comunque buste e audit); `off <= 0` → `off < 0` in `leggiXref` (a 0 c'è `%PDF`).
**Non misurabile:** la correzione di `TestServeOptionsAsterisco` (il difetto compare solo in CI: senza l'attesa il test
resta verde 150 volte su pc-fisso); giusta a ragionamento, passa 20 su 20.

## Banco

- **s189a (verde al primo giro):** HTTP 132 scenari, 1765 passi, 0 inattese, 0 errori; browser 58 scenari, 116 viste,
  0 inattese; nota 8 assente. Memoria minima 46 GB, 31 min. Copertura con l'esito: voci 353, chiuse 298, rosse 0,
  parziali 23, aperte 21, fuori v1 11. Dopo il giro solo test e documenti (confrontato col diff salvato prima).

## Per il manuale

- Nel registro di emergenza, se scrivi il numero dell'etichetta senza l'anno (es. «45») e ci sono più buste con quel
  numero, il programma chiede di scrivere il numero con l'anno («0045/26») o di usare il QR.
- Sulla pagina della firma del cliente il banner rosso del registro di emergenza non compare.
