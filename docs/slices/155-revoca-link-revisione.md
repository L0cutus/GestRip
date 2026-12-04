# 155 — Revoca del link di una revisione (parte interna)

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 155; risposta **G** = revoca
  interna nella 155; incongruenza 1). Lo standalone a `go-baseline`: `OnlineSales.revoke_public_access/3`,
  `SaleRevisionRevocation.changeset/2`, `SaleRevision` (`has_one :revocation`); `SalesLive` (evento `revoke` e la sua
  clausola di ripiego, `current_revision?/1`, `owner_denied/1`, `reload_revisions/1`, i moduli `#revoke-form-<id>` con
  `#revoke-current-<id>` e `#revoke-reason-<id>` dentro `#sale-revisions`); i test di `online_sales_test.exs` («public token
  reads and revocation are audited and fail closed», «a sale in the trash takes no revocation») e di `sales_live_test.exs`
  (il blocco «revoking one revision's link (slice 207)»: «the owner revokes one revision with a reason and only that link
  stops», «revoking the current revision closes /current, the older page stays», «a reason is required and is at most 2000
  characters», «staff sees no button and a forged event is refused», «a second revocation from another open page is refused
  without a crash», «a sale moved to the trash meanwhile is not revoked»). Confronto **sul codice**, niente banco.
- **Voci:** VEN-26 (solo la parte interna: l'effetto sulle pagine pubbliche `/w/…` è della T4.13). **Dipendenze nuove:**
  nessuna. **Migrazioni:** nessuna (la tabella `revoche_revisioni_vendite` e i suoi trigger ci sono dalla 0009 e dalla 0027).
  **D:** **D-153** (coordinatore, 04/12/2026: l'audit guasto dà «Revoca non consentita.» con la riga nel registro
  dell'applicazione); vedi «Decisioni applicate». **VEN-26 resta parziale:** parte interna fatta (155), effetto pubblico
  nella T4.13.
- **Modelli:** implementatore Opus.
- **Banco:** **fatto, verde al primo giro** (`s155a`, 04/12/2026); vedi «Banco (04/12/2026)» in fondo. Scenari HTTP nuovi `vendite-revoca` e `vendite-revoca-dipendente`,
  browser nuovo `vendite-revoca-link` (sul Go con l'indirizzo pubblico, `SUL_GO_CON_INDIRIZZO`).

## Cosa fa

### 1. Il dominio: `internal/vendite/revoca.go`

- **`Revoca(ctx, vendita, revisione, motivo, contesto)`** è `revoke_public_access/3`: una transazione di scrittura (BEGIN
  IMMEDIATE) con, nell'ordine dello standalone,
  1. la revisione **della vendita** (SalesLive la cerca fra le revisioni della pagina) con la vendita **fuori dal cestino**
     (`repo.get(Sale, …)` sotto il filtro di `prepare_query/3`): altrimenti `ErrRevocaNonConsentita`, prima di guardare il
     motivo;
  2. il changeset: motivo `String.trim/1`, obbligatorio, da 1 a 2000 **grafemi** (`ErrMotivoRevoca`);
  3. l'INSERT con le **guardie** nella stessa istruzione (`scriviRevoca`: revisione della vendita, vendita fuori dal cestino,
     nessuna revoca già scritta), che deve prendere una riga; se non la prende: `ErrGiaRevocata` se la revoca c'è
     (`unique_constraint(:sale_revision_id)`), altrimenti `ErrRevocaNonConsentita`;
  4. la riga d'audit `sale.public_access_revoked` sulla risorsa `sale_revision` con l'id della revisione, esito `ok` e
     **nessun dato** (`{}`), come `Audit.insert/5` dello standalone: mai il token né la sua impronta.
- Lo **stato della vendita non conta** (come lo standalone): si revoca una revisione di un'emessa o di una chiusa; una bozza
  non ha revisioni. Le «guardie su stato e cestino» del brief sono: stato della **revoca** (già revocata) e cestino.
- Un errore in qualunque passo (anche la riga d'audit) annulla tutto. Di due revoche insieme ne riesce una sola. Revisioni,
  foto e sigilli non si toccano; la revoca non si modifica, non si cancella e non si riscrive (trigger della 0009 e della
  0027).

### 2. La pagina: `internal/web/vendita_revoca.go`, `vendita_scheda.go`, `pagine/vendite.html`

- Nell'elenco `#sale-revisions`, **solo per il titolare** e solo sotto una revisione con il link **non revocato**, il modulo
  `#revoke-form-<id>` (classe `vendita-revoca-modulo`): `revoke[revision_id]` nascosto; sulla revisione **corrente** (il
  numero più alto, `current_revision?/1`) l'avviso `#revoke-current-<id>` «È la revisione corrente: revocandola smettono di
  funzionare anche le pagine «versione aggiornata» (/w/…/current) dei QR di questa vendita, finché non ne emetti una nuova
  revisione, e i vecchi QR /g/.»; «Motivo della revoca» (`#revoke-reason-<id>`, `revoke[reason]`, `maxlength="2000"`,
  `required`); «Revoca link» con la domanda **«Revocare il link della revisione N? L'azione non si annulla: il QR già
  stampato smetterà di aprire il documento.»**. Sotto una revisione revocata resta la riga «Link revocato il … · motivo»
  (149) e nessun modulo. Il dipendente vede le righe, non i moduli.
- **`POST /sales/{id}/revoca`** (`azioneDelTitolareConGuscio`: il dipendente torna alla scheda con «Operazione riservata al
  titolare.», `owner_denied/1`):
  - senza la mappa `revoke`, senza `revoke[revision_id]` o senza `revoke[reason]`: la scheda senza messaggio (la clausola
    `handle_event("revoke", _params)`);
  - `revoke[revision_id]` deve essere scritto come la pagina scrive un id (`to_string(&1.id) == id`: niente «+», zeri davanti,
    spazi, liste): altrimenti «Revoca non consentita.»;
  - il motivo con «\r\n» → «\n» (069c), poi `vendite.Revoca`;
  - riuscita: 302 alla scheda con i filtri e **«Link revocato.»**;
  - `ErrGiaRevocata`: la scheda ridisegnata (200) con le revisioni di adesso e **«Link già revocato.»** (`reload_revisions/1`);
  - `ErrMotivoRevoca` (anche un motivo che non è un testo): **«Scrivi il motivo della revoca (al massimo 2000 caratteri).»**
    con il motivo scritto nel campo di quella revisione (LiveView non tocca il campo);
  - `ErrRevocaNonConsentita` e i guasti (con la riga «revoca del link non riuscita» nel registro dell'applicazione; anche la
    riga d'audit che non si scrive, **D-153**): **«Revoca non consentita.»** sulla scheda; se la vendita non c'è più o è nel cestino, sul registro con lo stesso messaggio.
- **Tabella dei permessi:** la riga «evento revoke (SalesLive, revisione)» (VEN-26, solo titolare, «Operazione riservata al
  titolare.») prende la rotta. È un evento suo, quindi nessuna eccezione della D-152.
- Il token non passa mai di qui: il modulo non lo porta, l'indirizzo nemmeno, il registro dell'applicazione e l'audit
  neanche (provato con un'emissione vera).

### 3. Il banco (scritto, non lanciato)

- HTTP `vendite-revoca` e `vendite-revoca-dipendente` (sola lettura su `/sales/1`, la vendita sintetica emessa con la sola
  revisione **1**): avviso, nome, `maxlength` e `required` del campo, pulsante e domanda, «Motivo della revoca» e
  `name="revoke[revision_id]"` nel corpo, nessun «Link revocato il»; il dipendente niente. Sul vuoto 302 a `/sales`.
  `TestScenariRevocaVenditaAtteseCoerenti`.
- Browser `vendite-revoca-link` (in `SUL_GO_CON_INDIRIZZO`: emette e corregge, quindi sul Go gira sul Go con l'indirizzo
  pubblico): una vendita sua del **2022** per vista (`V-2022-0001` desktop, `0002` telefono), emessa e corretta (revisioni 1 e
  2); i due moduli, l'avviso solo sulla 2, campo, id nascosto, pulsante e domanda della 1; un motivo di soli spazi
  rifiutato; una **seconda pagina** aperta prima della revoca; la revoca della 1 («Link revocato.», la riga con l'ora come
  «GG/MM/AAAA hh:mm», il modulo della 1 sparito e quello della 2 no); la stessa revoca dalla seconda pagina («Link già
  revocato.»); il dipendente (la riga sì, i moduli no); `sale.issued`, `sale.revised`, `sale.public_access_revoked` +1. Il
  nome non è `vendite-revoca` perché un nome non può essere sia HTTP sia browser. Le vendite restano nelle due app (la
  revisione 2 con il link attivo) fino al cestino della 158.

## File toccati

- Nuovi: `internal/vendite/revoca.go`, `internal/vendite/revoca_test.go`, `internal/web/vendita_revoca.go`,
  `internal/web/vendita_revoca_test.go`, `bench/scenari/vendite-revoca.json`, `bench/scenari/vendite-revoca-dipendente.json`,
  `bench/browser/vendite-revoca-link.json`, questa ricevuta.
- Cambiati dopo la revisione: `tools/copertura/copertura.go`, `tools/copertura/main.go`, `tools/copertura/copertura_test.go`
  (`vociDivise`), `docs/PIANO.md` (righe T4.12 e T4.13).
- Cambiati: `internal/web/vendite.go` (interfaccia con `Revoca`, la rotta), `internal/web/vendita_scheda.go` (campo `Revoca`
  della riga, `conRevoche`), `internal/web/pagine/vendite.html`, `internal/web/statici/app.css` (`.vendita-revoca-modulo`,
  `.vendita-revoca-avviso`), `internal/web/vendite_test.go` (i finti), `internal/web/ruoli_test.go` (la riga VEN-26 con la
  rotta), `internal/web/guscio_test.go` (la rotta con il guscio), `internal/web/a_capo_test.go` (la casella
  `revoke[reason]`), `internal/web/vendita_scheda_test.go` (il titolare ha il modulo sotto la revisione corrente),
  `internal/web/vendita_correzione_test.go` (l'avviso nomina «/w/…/current», che non è un link), `tools/banco/browser/banco.mjs`
  (`venditeRevoca`, `SCENARI`, `SUL_GO_CON_INDIRIZZO`), `tools/banco/browser_test.go`, `tools/banco/dati_test.go`,
  `docs/SVILUPPO.md` («Vendite: la revoca del link di una revisione»), `docs/manuale/da-scrivere.md`.

## Prove

`CGO_ENABLED=0 -tags nodynamic`; le concorrenti anche con `-race`. Dati tutti inventati.

- `internal/vendite/revoca_test.go`:
  - `TestRevocaLink` (vendita emessa e corretta: revoca della 1 con il motivo ripulito e l'ora; istantanea di vendita,
    revisioni, foto, sigilli e contatori uguale tranne una riga d'audit; audit `sale.public_access_revoked`/`sale_revision`/id
    della revisione/`ok`/`{}`/attore; **nessun token in nessuna tabella e nessuna impronta nell'audit**; `Dettaglio` con la
    revoca solo sulla 1; seconda revoca `ErrGiaRevocata` senza cambi; la 2 si revoca a parte);
  - `TestRevocaSuUnaChiusa` (lo stato non conta, la vendita resta com'era);
  - `TestRevocaRifiuti` (revisione d'altri, assente, zero, vendita assente o d'altri, cestino — anche con il motivo vuoto o
    mancante; motivo mancante, vuoto, di spazi Unicode, 2001 grafemi, anche su una già revocata; già revocata; ogni volta
    niente cambia; 2000 grafemi da 4000 caratteri passano);
  - `TestScriviRevocaGuardia` (la guardia dell'INSERT da sola: d'altri, cestino dentro la transazione, già revocata);
  - `TestRevocaFallitaNonLasciaNiente` (guasto dell'INSERT o della riga d'audit);
  - `TestRevocheConcorrenti` (otto revoche insieme della stessa revisione: **una** riuscita, sette `ErrGiaRevocata`, una
    revoca e una riga d'audit);
  - `TestRevocaNonSiAnnulla` (UPDATE, DELETE e INSERT OR REPLACE sulla revoca rifiutati dai trigger).
- `internal/web/vendita_revoca_test.go`: `TestRevocaMotivoSoloNelSuoModulo` (dopo la revisione: due revisioni, il motivo
  rifiutato torna solo nel modulo della revisione mandata, l'altra casella resta vuota), `TestRevocaModuli` (i moduli **byte per byte**: tre revisioni inserite fuori ordine,
  la 1 revocata senza modulo, l'avviso solo sulla 3; anche su una chiusa; il dipendente niente), `TestRevocaDallaScheda`
  (emissione vera: 302, «Link revocato.», la riga con «\n», revoca e audit; token e impronta assenti da pagina, indirizzo,
  registro dell'applicazione e audit; la seconda revoca dalla pagina vecchia «Link già revocato.»), `TestRevocaRifiuti`,
  **`TestRevocaSoloTitolare`** (chi può revocare), **`TestRevocaCSRF`** (senza token o con un token sbagliato 403 per titolare
  e dipendente, senza accesso nessuna riuscita, niente cambia), `TestRevocaGuasti`.
- Adattate: `TestSchedaVenditaCompleta`, `TestCorreggiRifiuti`, `TestRotteConGuscio`, `TestCaselleDiPiuRigheNormalizzate`,
  `TestOgniRottaHaIlSuoPermesso`, `TestUnaVoceUnPermesso`; `tools/banco`: `TestScenariBrowserDelRepo`,
  `TestScenariSulGoConIndirizzo`, `TestOgniScenarioBrowserHaLaSuaFunzione`, nuovo `TestScenariRevocaVenditaAtteseCoerenti`.
- `-race`: `CGO_ENABLED=1 go test -race -count=3 -tags nodynamic -run 'Revoche|Revoca' ./internal/vendite` verde.

## Mutazioni

A mano con `to-be-deleted-after-use/slice-155/muta.py` (testo cambiato, test mirati: `./internal/vendite` per il dominio,
`./internal/web` con `-run 'Revoca|SchedaVendita|Permesso|UnaVoce|Guscio|Correggi|Caselle'` per la pagina, il modello e la
tabella dei permessi, `./tools/banco` per il banco; file rimessi e impronte SHA-256 confrontate alla fine: uguali). Log
`muta-1.log` e `muta-2.log`. **49 valide: 48 uccise, 1 equivalente, 0 vive.**

- **Dominio** (D01–D21): la revisione d'altri e il cestino tolti dalla lettura, `n != 1` con `>`, 2000 con `>=` o contato in
  byte, motivo non ripulito o nil accettato, le tre guardie dell'INSERT tolte (doppione, cestino, vendita), righe prese `>= 0`,
  doppione contato `> 1`, azione, risorsa, id e dati dell'audit, Rollback al posto del Commit, ora fissa, errore dell'audit
  ignorato, motivo scritto sbagliato, motivo non guardato.
- **Pagina** (W01–W25): moduli al dipendente, sotto le revoche, avviso su tutte o su due, id della revisione non canonico
  accettato, campi mancanti non guardati, «\r\n» non normalizzato, messaggi scambiati, motivo perso dopo il rifiuto, riga del
  registro tolta, vendita sparita non portata al registro, rotta di tutti, `required` e `maxlength` tolti, domanda cambiata,
  id nascosto sbagliato, moduli tolti dalla scheda, motivo nella revisione sbagliata, messaggio dell'id illeggibile, ritorno
  senza messaggio, messaggio di «non consentita».
- **Banco** (B01–B03): lo scenario tolto da `SUL_GO_CON_INDIRIZZO` o da `SCENARI`, un'attesa HTTP cambiata.
- **Equivalente:** W06 (`n > 0` tolto da `idRevisione`: «0» o «-1» arrivano al dominio, che li rifiuta con lo stesso
  messaggio e senza cambi).
- **Primo giro:** 3 scritte male (non compilavano: D05, W07, W08), riscritte e uccise; 1 viva (D15: l'audit con l'id della
  vendita invece che della revisione passava perché nella prova erano tutti e due 1), chiusa in `TestRevocaLink` con una bozza
  creata prima, così i due id sono diversi.

## Mutazioni dopo la revisione

Giro completo sul codice di adesso (`muta-3.log` e `muta-4.log`, impronte uguali), con W26 (`x.ID == revisione` tolto in
`ridisegnaRevoca`, BASSA 1) e C01–C03 (`vociDivise`: la regola spenta, VEN-26 tolta, la nota persa): **53 valide, 52 uccise,
1 equivalente (W06), 0 vive.** C03 al primo giro non compilava (la nota non più usata) ed è stata riscritta e uccisa.

## Esito

- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` (`check-1.log`, prima delle mutazioni): **verde**; voci 353: chiuse 62,
  rosse 0, parziali 218, aperte 62, fuori v1 11; segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`. VEN-26 passa da chiusa
  (la chiudeva un test della 151 sulla riga della revoca) a **parziale**, e ci resta anche con il banco verde (decisione 1).
- Sull'albero finale (`check-2.log`, dopo le mutazioni e la prova cambiata): **verde**, stessi numeri.

- Dopo le correzioni della revisione (`check-3.log`): **verde**, stessi numeri.

## Decisioni applicate (04/12/2026)

Arrivate tramite il coordinatore dopo la revisione; le righe D le scrive il coordinatore nell'inventario.

1. **VEN-26 resta parziale fino alla T4.13**, senza dividerla in due voci: parte interna fatta (155), effetto pubblico nella
   T4.13. La copertura chiudeva una voce con i test e gli scenari verdi: ora `vociDivise` in `tools/copertura/copertura.go`
   la tiene parziale con quella nota (stampata da `-tabella`), anche con l'esito del banco; la T4.13 toglie la riga. Prova
   `TestVociDiviseRestanoParziali`. `docs/PIANO.md`: nella riga T4.12 «VEN-26 (parte interna, 155)», nella T4.13 «VEN-26:
   effetto pubblico della revoca; la parte interna è chiusa nella T4.12, slice 155».
2. **L'avviso** resta identico allo standalone (nessuna D).
3. **L'audit della revoca** resta `{}` come lo standalone (nessuna D).
4. **D-153:** con la riga d'audit che non si scrive la pagina dice «Revoca non consentita.» e scrive nel registro
   dell'applicazione (lo standalone direbbe «Scrivi il motivo della revoca …»). Citata in `vendita_revoca.go`, qui e in
   `docs/SVILUPPO.md`.
5. **La revoca su una vendita chiusa** resta permessa come lo standalone (nessuna D).

## Correzioni dopo la revisione (04/12/2026)

1. BASSA 1: togliere `x.ID == revisione` in `ridisegnaRevoca` non rompeva nessun test. Prova nuova
   `TestRevocaMotivoSoloNelSuoModulo`; la mutazione W26 ora muore.
2. BASSA 2: `docs/PIANO.md` allineato (vedi decisione 1).

## Scelte

1. **Una rotta sola, `/revoca`, con l'id della revisione nel modulo**, come l'evento `revoke` con `revoke[revision_id]`: la
   vendita è nell'indirizzo, la revisione nel corpo, e il dominio controlla che la revisione sia di quella vendita (la
   pagina dello standalone lo fa cercandola fra le sue revisioni).
2. **L'id della revisione si legge come lo confronta lo standalone** (testo uguale a `to_string(id)`): «+1» o «01» non sono
   la revisione 1.
3. **Le guardie stanno anche nell'INSERT** (`INSERT … SELECT … WHERE … AND NOT EXISTS`), non solo nella lettura prima: è la
   regola del piano e la prova `TestScriviRevocaGuardia` la controlla da sola. Senza la guardia il doppione cadrebbe sul
   trigger della 0027 con un errore generico invece di «Link già revocato.».
4. **Il motivo scritto resta nel campo** dopo un rifiuto del motivo (la scheda ridisegnata, 200), come la 153 e la 154.

## Differenze dallo standalone

- **Senza LiveView:** riuscita con 302 e GET; i rifiuti ridisegnano la scheda (200).
- **Vendita che non c'è più o nel cestino:** il Go porta al registro con «Revoca non consentita.»; lo standalone lo dice
  sulla pagina vecchia ancora aperta.
- **Modulo forgiato del dipendente senza i campi:** il Go dice «Operazione riservata al titolare.» (il ruolo si guarda prima,
  come la 154); lo standalone ignora l'evento. Niente cambia in nessuno dei due.
- **Riga d'audit che non si scrive (D-153):** nello standalone l'errore è un changeset dell'audit e la pagina dice «Scrivi il
  motivo della revoca (al massimo 2000 caratteri).»; nel Go è un guasto: «Revoca non consentita.» e la riga nel registro
  dell'applicazione.
- **Il modulo del Go ha il campo `_csrf_token`** (quello di LiveView non ce l'ha, il CSRF passa dal socket): il banco legge i
  campi per id e nome, mai per posizione.

## Domande (con la mia raccomandazione) — risposte nelle «Decisioni applicate»

1. **Incongruenza 1 del piano (VEN-26 in due tappe).** Con la G la parte interna è qui; la pagina pubblica che rifiuta un link
   revocato resta alla T4.13 e il PDF della 157 dovrà rifiutare una revisione revocata. VEN-26 resta **parziale** dopo il
   banco della 155? → **Raccomando** di chiuderla per la parte interna e di aggiungere nel PIANO, alla T4.13, «VEN-26 effetto
   pubblico» (riga del PIANO da aggiornare dal coordinatore, come chiede l'incongruenza).
2. **L'avviso nomina pagine che il Go non ha ancora** («/w/…/current» e «i vecchi QR /g/», T4.13). → **Raccomando** di
   lasciarlo uguale allo standalone: è vero per il negozio dopo la T4.13 e il Go non va in negozio prima.
3. **L'audit della revoca senza il motivo.** Lo standalone non scrive dati (`{}`); per la chiusura la D-151 ha aggiunto data e
   motivo. → **Raccomando** di restare come lo standalone: la revoca è una riga immutabile con il suo motivo e la sua ora, non
   si perde come la chiusura dopo una riapertura.
4. **Il messaggio di un guasto della riga d'audit** (vedi «Differenze»). → **Raccomando** «Revoca non consentita.» del Go:
   chiedere di riscrivere il motivo quando il motivo va bene confonde; il caso non capita in negozio (l'attore c'è sempre).
5. **Revoca su una vendita chiusa.** Lo standalone la permette (nessuna guardia sullo stato) e il Go fa lo stesso. Il brief
   parla di «guardie su stato e cestino»: l'ho letta come stato della revoca. → **Raccomando** come lo standalone: chiudere una
   vendita non spegne il QR (lo dirà la T4.13), quindi il titolare deve poterlo spegnere anche dopo.
6. **Chi può revocare:** solo il titolare, come lo standalone e come il piano (domanda B). Nessuna differenza.

## Ipotesi da confermare al banco

1. HTTP: nello standalone la revisione della vendita sintetica `/sales/1` ha l'**id 1** (l'import tiene gli id).
2. HTTP: sullo standalone, per il titolare, `#revoke-current-1` ha il testo dell'avviso uguale a quello del Go dopo la
   normalizzazione degli spazi (nel HEEx è su quattro righe); `#revoke-reason-1` ha `name="revoke[reason]"`,
   `maxlength="2000"` e `required` (dal `@rest` di `<.input type="textarea">`); il bottone di `#revoke-form-1` è «Revoca link»
   con la domanda «Revocare il link della revisione 1? L'azione non si annulla: …»; nel corpo c'è «Motivo della revoca» e
   `name="revoke[revision_id]"`; nessun «Link revocato il». Il dipendente niente di tutto questo.
3. Browser: nello standalone il primo rigo di ogni `#sale-revisions > li` resta «Revisione N · data · articolo» anche con il
   modulo dentro (lo usano anche `vendite-emetti` e `vendite-correggi`).
4. Browser: l'avviso solo sotto la revisione 2; il campo della 1 vuoto, `required` vero, l'id nascosto uguale all'id del `li`.
5. Browser: un motivo di tre spazi passa il `required` del browser e lo standalone risponde «Scrivi il motivo della revoca (al
   massimo 2000 caratteri).» senza «Link revocato.», con ancora due moduli.
6. Browser: dopo la revoca lo standalone mostra «Link revocato.» (riquadro delle informazioni), la riga «Link revocato il
   GG/MM/AAAA hh:mm · QR sbagliato banco 155» nel `p` della revisione 1, nessun modulo sotto la 1 e ancora quello sotto la 2.
7. Browser: la seconda pagina LiveView, aperta prima della revoca, ha ancora il modulo della 1; inviarlo dà «Link già
   revocato.» e la pagina ricaricata dalle revisioni non ha più quel modulo («0,1»), con la riga della revoca della prima
   pagina.
8. Browser: il dipendente vede la riga della revoca e nessun modulo.
9. Il registro: `sale.issued`, `sale.revised`, `sale.public_access_revoked` +1 per vista nelle due app; il contatore del 2022 è
   solo di questo scenario (`V-2022-0001` desktop, `V-2022-0002` telefono).
10. Gli altri scenari delle vendite non cambiano attese: il modulo della revoca è solo del titolare e sta dentro il `li`.

## Banco (04/12/2026)

Con il «memoria libera» del coordinatore (28 GB disponibili, Strata spento), dopo le correzioni della revisione. Binari
statici in `to-be-deleted-after-use/slice-155/banco-bin/`, immagine `gestrip-standalone:fab-225`, dati `sintetici-import`;
guardia della memoria ogni 5 s (`guardia.sh`, sotto 10 GB ferma tutto), mai scattata: minimo disponibile **~26,6 GiB**
(27 884 248 kB).

- **s155a** (giro completo): HTTP 109 scenari, 1489 passi, **0 inattese, 0 errori**; browser 48 scenari, 96 viste, **0
  inattese, 0 da decidere, 0 errori** (65 differenze attese, nessuna nuova). `vendite-revoca`, `vendite-revoca-dipendente` e
  `vendite-revoca-link` verdi. Nel log dello standalone nessun «Database busy» né «database is locked»: la nota 8 non è
  tornata, nessun s155b. Nessun timeout da ripetere.
- **Ipotesi:** tutte confermate dal giro verde (gli scenari ne confrontano i valori nelle due app con le attese scritte).
- **Copertura con l'esito** (`GESTRIP_BANCO_ESITO`, prima di `banco giu`, `check-4.log`): voci 353, chiuse **263**, rosse 0,
  parziali **17**, aperte 62, fuori v1 11; segreti e dati veri OK. VEN-26 resta **parziale** con il banco verde
  (`vociDivise`): rispetto alla 154 (264 e 16) è lei la voce in meno fra le chiuse.
- `banco giu`: «AVANZI: nessuno»; nessun container `grgo-*`, guardia fermata. Esito in
  `to-be-deleted-after-use/slice-155/esito-s155a.json` (osservazioni in `browser-s155a.json`).

## Per il manuale

Sezione «Vendite: la revoca del link (slice 155)» in `docs/manuale/da-scrivere.md` (per il capitolo 13 della 160).

## LSP

Non usato: fanno fede `go vet`, `staticcheck` e `scripts/check`.
