# 173 — «Termina tutte le sessioni» (ACC-12)

- **Decisione:** piano T4.15 `~/Condivisi/GestRip-Go/piano-T4.15-bozza.md`, approvato da Stefano il 07/12/2026 (riga 173,
  scelte tecniche 2 e 5). Via dell'Orchestratore dell'08/12 (ok diretto di Stefano), 2ª del giro.
- **Voci:** ACC-12 chiusa. Nessuna D nuova (ultima D-167).
- **Modelli:** implementatore Opus (~200k token / ~50 min, di cui ~20 di mutazioni); revisione e mutazioni Opus (~144k /
  ~30 min). LSP: implementatore 1 uso (`goToImplementation` su `Utenti`), revisore 2 (definizione e riferimenti di
  `ErrSessioniNonTerminate`).
- **Decisioni del coordinatore (08/12, nessuna D):**
  - niente broadcast «disconnect» di LiveView: nel Go ogni richiesta ricontrolla già la generazione di sessione (ACC-04);
  - modulo senza `data-invio-unico`, come lo standalone: il doppio clic fa perdere il messaggio in tutte e due le app
    (voce 33 di `docs/domande-aperte.md`);
  - titolare declassato nel frattempo: alla pagina dopo il rifiuto «Operazione riservata al titolare.», come
    `require_owner`.

## Cosa cambia

- `internal/accounts/sessioni.go`: `TerminaSessioni`, una UPDATE su tutti gli account (`versione_sessione + 1`,
  `aggiornato_il`) con dentro la condizione «chi chiede è titolare attivo con la stessa versione»; nella stessa
  transazione `sessions.terminated_all` (`installation`/`sessions`, `{"accounts":n}`); nessuna riga cambiata →
  `ErrSessioniNonTerminate`; un errore del registro annulla tutto (500).
- `POST /settings/sessions/terminate-all` (stesso percorso dello standalone, `soloTitolare`, CSRF, tabella dei permessi):
  riuscito, sessione riscritta col solo messaggio, segreto CSRF rinnovato, 302 a `/login` con «Sessioni terminate. Ogni
  utente deve rifare il login.»; rifiuto, `/settings/shop` con «Sessioni non terminate: riprova dopo un nuovo accesso.».
- Sezione «Accessi all'installazione» (`#installation-sessions`) in fondo alla scheda Negozio, con la conferma del
  browser.
- Banco: scenario HTTP `sessioni-tutte` `in_fondo`, ultimo del livello HTTP (`TestScenariInFondo` lo tiene ultimo).
  Ogni scenario HTTP parte coi cookie vuoti e fa il suo login; il browser e `bench/dopo-browser` rifanno il login: il
  comando non tocca gli scenari dopo.

## Revisione

0 ALTA, 0 MEDIA, 4 BASSE: commento sul caso limite del registro (nello standalone un `{:error, changeset}` darebbe il
rifiuto; non raggiungibile); doppio clic concorrente (voce 33); **voce 34 nuova**: un database vecchio ripristinato fa
rivivere i cookie revocati, avvertenza che lo standalone scrive e il Go no (il coordinatore la porta a Stefano, da
decidere prima del cutover); due test HTTP diretti (anonimo, dipendente) non aggiunti, coperti dalla tabella dei permessi e
dal banco.

## Mutazioni

- Implementatore: 24, tutte compilano, tutte uccise (la 6, `aggiornato_il`, dopo un test con un orologio diverso).
- Revisore: 16, tutte compilano, tutte uccise (la 7, registro fuori dalla transazione, blocca il test in un deadlock:
  uccisa per timeout).

## Banco

s173a **verde al primo giro**: HTTP 122/1605, 0 inattese (`sessioni-tutte` ultimo); browser 55/110, 87 attese, 0
inattese; dopo-browser 1/4, 0 inattese; contaRegistro 16,5 s; 1798 s; memoria minima ~36 GiB. Nota 8 assente.
Copertura con l'esito: 353, chiuse 281, rosse 0, parziali 18, aperte 43, fuori v1 11.

## Per il manuale

- In Impostazioni → Negozio, in fondo, c'è «Accessi all'installazione» con il pulsante «Termina tutte le sessioni»: si usa
  per esempio quando si perde un telefono.
- Il browser chiede conferma: «Terminare tutte le sessioni, compresa questa? Ogni utente dovrà rifare il login.»
- Dopo, tutti i dispositivi, compreso quello del titolare, tornano alla pagina di accesso alla prima azione, con «Sessioni
  terminate. Ogni utente deve rifare il login.».
- Password, account, inviti ancora da accettare e link dei clienti non cambiano: basta rientrare con la propria password.
- Solo il titolare può farlo. Se nel frattempo il suo ruolo o la sua sessione sono cambiati, non succede niente e compare
  «Sessioni non terminate: riprova dopo un nuovo accesso.».
- Ogni volta resta una riga nel registro con il numero di account coinvolti.
