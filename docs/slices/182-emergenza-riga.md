# 182 — Registro di emergenza: riga libera e numerazione (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 182,
  scelte tecniche 2, 3, 5, 6, 9, 11, 13; D-179 per le modalità). Via dell'Orchestratore del 09/12 (ok diretto di
  Stefano), **5ª e ultima del giro**. Slice ad alto rischio (numerazione fiscale).
- **Voci:** EME-05 resta in `vociDivise` (manca il doppione della busta, 183); EME-07 ed EME-11 entrano in `vociDivise`
  (le stesse regole valgono per storni, eliminazione e scansione, 183–184); note di EME-04, EME-22, EME-23 aggiornate.
  Nessuna D nuova.
- **Modelli:** implementatore Opus (~346k token / ~27 min in due giri: lavoro e correzioni); revisione Opus in due fasi
  (sola lettura durante il banco, poi mutazioni). LSP: implementatore 2 usi (`goToImplementation` fallito,
  `findReferences` su `Emergenza` con gopls partito su un'altra cartella), poi grep; revisore no.

## Cosa cambia

- `internal/emergenza/righe.go`: una sola istruzione nella transazione immediata, uguale a `@insert_entry` dello
  standalone (14 colonne nello stesso ordine):

      INSERT INTO righe_emergenza (…) SELECT ?, ?, COALESCE(MAX(numero), 0) + 1, …,
        (SELECT COUNT(*) FROM righe_emergenza AS fatto JOIN righe_emergenza AS annullo ON annullo.storno_di_id = fatto.id
         WHERE fatto.busta_id = ? AND fatto.storno_di_id IS NULL)
      FROM righe_emergenza WHERE anno_documento = ?
      HAVING EXISTS (SELECT 1 FROM eventi_emergenza WHERE id = ? AND chiuso_il IS NULL)
      RETURNING id, numero

  Numero = massimo dell'**anno di Roma** + 1 (riparte ogni anno, continua fra gli eventi dello stesso anno); giro di
  addebito contato nella stessa istruzione (con la busta NULL vale 0, come lo standalone); audit
  `emergency.entry_create` nella transazione con evento, anno, numero, lordo, aliquota, pagamento e `repair_id` null,
  **mai cliente né descrizione**; rifiuti letti dopo il rollback: evento chiuso «L'evento è chiuso: non accetta altre
  righe.», inesistente, altro errore «Riga non registrata.»; un rifiuto non consuma numeri.
- `POST /emergenza/{id}/righe` (tutto il personale; tabella dei permessi EME-05) e il modulo «➕ Aggiungi riga» con
  l'evento aperto: Descrizione *, Importo lordo € * (`inputmode="decimal"`), IVA %, Pagamento, Cliente (opz.), «➕
  Registra riga»; «Riga #N registrata.»; errori sotto i campi con i valori ripresentati. Busta, numero, anno, evento,
  autore, imponibile, IVA e `gross_cents` mai dal modulo. Modalità: solo «✏ Libera» (`?modo=libera`); «📷 QR rip.» e
  «🔎 Ricerca» compaiono quando la 183 registra le loro rotte (`patternQREmergenza`, `patternScegliEmergenza`).
- **Come lo standalone, accettato dal coordinatore (09/12):** importo zero → nessun errore visibile (l'errore sta sul
  campo dei centesimi che il modulo non disegna; **voce 42**, la porta il coordinatore a Stefano); solo `gross_cents`
  forgiato → «Importo obbligatorio.» (solo richieste costruite a mano, nessuna D); un modulo sbagliato su un evento chiuso
  nel frattempo mostra «L'evento è chiuso…» invece degli errori dei campi; evento inesistente → indice con «Evento
  d'emergenza non trovato.»; dopo un errore dei campi l'indirizzo resta `/righe`. Finché non arriva la 183, un secondo
  addebito vivo della stessa busta dà «Riga non registrata.» (il doppione «Riparazione già in registro emergenza.» arriva
  con la 183).
- Test: Capodanno (23:59 e 00:01 di Roma), orologio in `Europe/Rome`, numerazione fra due eventi, anno scorso che non
  conta, dopo un 7 viene l'8, evento chiuso o inesistente senza numeri consumati, 20 scritture in gara (numeri 1–20),
  audit senza cliente e rollback, trigger che fa fallire l'istruzione, giro di addebito con busta, storni, storno di
  storno, storno senza busta e riga libera stornata, evento/riga/numero con valori diversi, pagina (virgola e punto,
  rifiuti, campi forgiati, totale, CSRF, 500 con l'audit guasto).
- **Correzioni rimaste dalla 181:** `conPuliziaEmergenza` in `banco.mjs` (se l'evento resta aperto lo scenario lo chiude
  e lo scrive in `uscita.errori`), `{location}` nello scenario dell'avviso dove si segue un redirect (i POST restano su
  `/emergenza/2`, nota in SVILUPPO), test con `Accoda` in panico (l'evento resta aperto, la pagina risponde 200).
- Banco: scenario browser `emergenza-riga` (in fondo, telefono e PC, ogni vista apre e chiude il suo evento: «12,345»
  rifiutato, zero, «12,20» al 10% con POS e cliente, «7.5» al 4%, messaggio, riga, conteggio, totale); POST forgiati
  nello scenario `emergenza-evento-avviso` (aliquota 7, «carta», solo `gross_cents`, `busta_id`/`repair_id`/numero/anno
  forgiati ignorati, evento chiuso, inesistente).
- `docs/SVILUPPO.md`: sezione «Registro di emergenza: riga libera e numerazione»; `docs/domande-aperte.md`: voce 42.

## Revisione

Fase 1 in sola lettura durante il banco: l'istruzione confrontata riga per riga con `@insert_entry` (colonne, ordine dei
15 parametri, `MAX` sull'anno, `HAVING EXISTS` senza `GROUP BY` che SQLite accetta dalla 3.39, giro con la busta NULL,
formato di `creato_il`), audit, rifiuti, modulo e tendine: a posto. 0 ALTA. 2 MEDIA corrette prima del banco s182b: test
con evento, riga e numero tutti a 1 (tre scambi non presi); giro di addebito mai provato (`IS ?` al posto di `= ?`
sarebbe stato un difetto vero, perché la catena importa lo storno di una riga libera). 7 BASSE: orologio di Roma, gara
(limite dichiarato: lo scrittore ha una connessione sola), ramo 500, note in SVILUPPO (fatte); `conPuliziaEmergenza`
che non vede un evento aperto se la sessione è scaduta → nella 183; i numeri #3–#6 del browser valgono solo se catena e
giro sono nello stesso anno (scritto).

## Mutazioni

Implementatore: 6 su `righe.go`, tutte uccise. Revisore, fase 2: 37 (3 riscritte perché le uccideva solo la
compilazione), 34 uccise, 3 sopravvissute, tutte buchi dei test (app invariata): `emergency_event_id` con l'id della
riga (evento e riga valevano ancora tutti e due 2), campo `entry[…]` mandato due volte, prefisso `entry[`. Chiuse con due
righe del 2025 prima della scrittura (evento 2, riga 3, numero 1) e `TestRigaEmergenzaChiaviDelModulo`: le tre
mutazioni ora cadono (7, 4 e 4 fallimenti).

## Banco

s182a (memoria libera del coordinatore, 06:25): browser verde (57/114, `emergenza-riga` compreso), HTTP 1 inattesa
dello scenario nuovo: al passo 7 di `emergenza-evento-avviso` (aliquota 7 e «carta») l'attesa «`registrata.` assente»
trovava «📭 Nessuna riga registrata.»; il Go aveva rifiutato giustamente. Attesa corretta su «Riga #». **s182b verde**
su istanza nuova: HTTP 126/1667, 0 inattese; browser 57/114, 93 attese, 0 inattese; dopo-browser 1/4; contaRegistro
standalone 19,2 s, Go 0,2 s; 1847 s; minimo ~46 GiB. Nota 8 assente in tutti e due i giri.
`scripts/check` con l'esito di s182b: uscita 0, copertura **353: chiuse 289, rosse 0, parziali 25, aperte 28, fuori v1
11**.

## Per il manuale

- Con un evento aperto, sotto le righe c'è «➕ Aggiungi riga»: descrizione, importo con l'IVA dentro (virgola o punto,
  al massimo due decimali), aliquota (22% se non la cambi), pagamento («Contanti» se non lo cambi) e cliente
  facoltativo; «➕ Registra riga».
- Il programma calcola l'imponibile e l'IVA e dà alla riga il numero dell'anno («Riga #N registrata.»): i numeri
  continuano da un evento all'altro e ripartono da 1 a Capodanno.
- Se un campo è sbagliato il modulo resta pieno e l'errore compare sotto il campo. Oggi un importo 0 non scrive la riga
  ma non dice niente (voce 42).
- Le modalità «📷 QR rip.» e «🔎 Ricerca» (legare la riga a una busta) arrivano con la slice successiva.
