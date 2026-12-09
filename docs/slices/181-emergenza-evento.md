# 181 — Registro di emergenza: apertura e chiusura dell'evento (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 181,
  scelte tecniche 5, 7, 9, 13; domande G e H; D-177, D-178, D-03). Via dell'Orchestratore del 09/12 (ok diretto di
  Stefano), 4ª del giro.
- **Voci:** EME-02 ed EME-14 fatte; EME-01 ed EME-21 escono da `vociDivise` (finite con il banco di questa slice);
  EME-22 entra in `vociDivise` (in parte: le azioni delle righe arrivano con 182–184). Nessuna D nuova.
- **Modelli:** implementatore Opus (~92k token nell'ultimo giro, ~37 min in due giri: lavoro e correzioni della
  revisione); revisione Opus in due fasi (sola lettura durante il banco, poi mutazioni). LSP: implementatore 1 uso
  (`findReferences` su `NuovoRegistro`: 3 riferimenti, mancava `main.go`), poi grep; revisore no.

## Cosa cambia

- `internal/emergenza/scritture.go`: `Apri` e `Chiudi` (una sola istruzione per scrittura, transazione `IMMEDIATE`
  della connessione, audit `emergency.event_open` con `{recorder_serial_present}` ed `emergency.event_close` con `{}`
  nella stessa transazione; se l'audit fallisce non si scrive niente). Il doppione lo decide l'indice unico parziale
  dell'evento aperto, riconosciuto dal codice 2067 e dalla colonna `blocco_aperto` (scelta tecnica 5): «Esiste già un
  evento aperto. Chiudilo prima di aprirne un altro.». La chiusura fa `UPDATE … WHERE id = ? AND chiuso_il IS NULL` e
  legge dopo il perché del rifiuto: «L'evento d'emergenza è già chiuso.» o «Evento d'emergenza non trovato.».
- **Avviso Telegram** (`ConPosta`, `TestoAvvisoApertura`): solo quando apre un dipendente, dopo il commit, alla chat del
  negozio, testo dello standalone «🚨 Registro d'Emergenza aperto da staff.\nMotivo: …\nEvento #N»; un errore o
  Telegram non configurato non fermano l'apertura.
- `internal/web/emergenza.go`, `pagine/emergenza.html`: `POST /emergenza/apri` (titolare e dipendente; campi
  `event[reason]` e `event[recorder_serial]`, l'ultimo valore vince come Plug; errori sotto i campi con i valori
  ripresentati; poi `/emergenza/<id>` con «Evento d'emergenza aperto.») e `POST /emergenza/{id}/chiudi` (solo titolare,
  ruolo riletto; dipendente forgiato → «Solo il titolare può chiudere l'evento d'emergenza.» senza scrivere; poi
  `/emergenza` con «Evento d'emergenza chiuso.»). Modulo «Apri nuovo evento» con il motivo della D-178 e la conferma
  dello standalone; «🔒 Chiudi evento» solo al titolare, con la conferma della D-177 (risposta G: la conferma con il
  testo giusto al posto della checklist).
- **Differenze accettate** (coordinatore, 09/12; scritte in SVILUPPO): un errore SQL in apertura o chiusura dà 500 (lo
  standalone fa `rollback(:refused)` e mostra «già chiuso»/«non trovato»); senza JavaScript la chiusura non chiede
  conferma, come tutte le conferme del Go; con Telegram spento (D-03) l'avviso non si accoda, come tutti i messaggi del Go
  (la scelta tecnica 7 del piano diceva «resta in coda»: il coordinatore corregge il piano).
- Banco: scenario browser `emergenza-evento` (in fondo, telefono e desktop: apre, banner su due pagine, secondo «Apri»
  rifiutato, il dipendente non vede «🔒 Chiudi», il titolare chiude e il banner sparisce; D-178 e D-177 attese);
  scenario HTTP `emergenza-evento-avviso` (solo Go con la D-03, istanza con Telegram finto, in fondo: chiusura forgiata
  dal dipendente, messaggio nel bot finto, chiusura e seconda chiusura); `visibile:emergency-entry-2` negli scenari
  `emergenza-lettura`; normalizzatore `D-175` in `tools/banco/confronto.go` al posto delle 12 righe di `deviazioni.json`
  (l'ora cambia a ogni giro).
- Test: apertura del titolare e del dipendente (avviso dopo il commit), motivo vuoto → D-178, 256 grafemi, secondo
  «Apri», chiusura e seconda chiusura, inesistente, dipendente forgiato, audit che fallisce → niente scritto, banner,
  nessun avviso se apre il titolare, un altro vincolo unico che non è il doppione, chiave doppia nel modulo, due «Apri»
  in gara. Tabella dei permessi e `TestDipendenteForzaLeRotteDelTitolare` (eccezione solo per la chiusura, che torna
  all'indice; il confronto del messaggio ora è escapato, più severo per tutte le rotte).
- `docs/SVILUPPO.md`: sezione «Registro di emergenza: apertura e chiusura»; `docs/domande-aperte.md`: voce 41 con la
  decisione del coordinatore (esenzione delle pagine del backup nella 189).

## Revisione

Fase 1 in sola lettura durante il banco: testi, ordine dei controlli, id, campi, audit, avviso, concorrenza, CSRF,
normalizzatore D-175 confrontati con lo standalone: a posto. 0 ALTA. 1 MEDIA: se lo scenario browser cade fra apertura e
chiusura l'evento resta aperto e il banner sporca gli scenari dopo → la pulizia nel `finally` di `banco.mjs` entra nella
**182** (che rifà il banco), così questo commit è quello provato; SVILUPPO lo dice. 6 BASSE: differenze accettate
scritte in SVILUPPO; test sull'altro vincolo unico, sulla chiave doppia e sulla gara (fatti); ordine degli IN_FONDO
(corretto); `/emergenza/2` fisso nello scenario dell'avviso (nella 182, con `{location}`); `event[reason][]=x` forgiato
apre con il motivo predefinito, lo standalone darebbe un errore del changeset (trascurabile, lasciato). Il ramo nil di
`attore` non si raggiunge (l'audit rifiuta un attore vuoto): lasciato com'è, ricalca `actor/1`.

## Mutazioni

Implementatore: 5 sul codice, tutte uccise. Revisore, fase 2: 30, 26 uccise, 4 sopravvissute: 1 vera e bassa (senza il
`recover` intorno ad `Accoda` nessun test va in panico: il danno sarebbe un 500 dopo un evento già aperto; test nella
182), 3 equivalenti o quasi (`attore` con `""` invece di nil, `Warn` dell'avviso perso tolto, regex della D-175 con
`(?i)`: lo standalone scrive sempre in minuscolo).

## Banco

s181a **verde al primo giro** (memoria libera del coordinatore, 05:05): HTTP 126/1657, 0 inattese; browser 56/112, 93
attese, 0 inattese; dopo-browser 1/4; contaRegistro standalone 16,9 s, Go 0,1 s; 1863 s; minimo ~46,5 GiB. Nota 8
assente. Le correzioni dopo il banco toccano solo test e documenti.
`scripts/check` con l'esito di s181a: uscita 0, copertura **353: chiuse 287, rosse 0, parziali 23, aperte 32, fuori v1
11**.

## Per il manuale

- Nella pagina «🚨 Registro d'Emergenza», se non c'è un evento aperto, il modulo «Apri nuovo evento»: il motivo è già
  scritto («Registratore telematico non disponibile») e si può cambiare; la matricola del registratore è facoltativa;
  prima di aprire il programma chiede conferma.
- Può aprire l'evento anche un dipendente: allora il titolare riceve un messaggio su Telegram (se Telegram è acceso).
- Solo un evento alla volta: se ce n'è già uno aperto, il programma lo dice.
- Solo il titolare vede «🔒 Chiudi evento»; la conferma ricorda l'ordine: chiudere, poi scaricare il pacchetto dallo
  storico, firmarlo e trasmettere i corrispettivi sul portale dell'Agenzia.
- Dopo la chiusura la fascia gialla sparisce da tutte le pagine.
