# 139 — Eliminazione definitiva dal cestino, il motore

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 139 della tabella; domande **C**
  (niente eliminazione automatica) ed **E**; sezione «Rischi»: niente si cancella per sempre senza un backup verificato
  sulla chiavetta catturato dopo il cestinamento, con l'archivio presente e lo stesso SHA-256; ogni dubbio → non
  cancella). Decisioni **D-11** (registro dei backup verificati) e **D-121** (tutte le tabelle figlie, i messaggi in
  uscita compresi). Chi decide per il resto: **lo standalone** a `go-baseline` (`Trash.purge/4`, `eligible_row/3`,
  `purge_transaction/6`, `purge_dependents(:repair)`, `purge_orphan_parent/2`, `drain_media/1`, l'evento `purge` di
  `TrashLive` per i quattro messaggi, `trash_test.exs` ultimi dieci test).
- **Voci:** RIP-S-53 (parte «motore»; la pagina è della 140), OPS-17 (parte «chi la usa»). **Dipende da:** 136, 122.
  **Dipendenze nuove:** nessuna. **Migrazioni nuove:** nessuna.
- **Modelli:** implementatore Opus (~400k token, ~95 minuti di orologio, mutazioni comprese; correzioni della revisione ~90k token, ~40 minuti). Revisore: _(da compilare)_.
- **Banco:** nessuno, test Go (come da piano: la riuscita non si confronta, il rifiuto si confronta con la 140).

## Cosa c'è

- **`buste.EliminaDefinitivamente(ctx, famiglia, id, contesto, confermata)`** (`internal/buste/cestino_elimina.go`), solo
  il motore, senza pagina né rotta. Nell'ordine dello standalone:
  1. **fuori da transazioni e lucchetti:** la conferma, la famiglia (solo `repair`; le vendite con la T4.12), la busta nel
     cestino (`cancellata_il` non NULL), la **finestra scaduta** in giorni di calendario del negozio (`clock.DataDi`, Roma:
     oggi − giorno del cestinamento ≥ `GiorniCestino`, come `eligible?/3`), poi la **prova del backup**
     `db.ProvaBackupDopo(cancellata_il)`: le regole di `BackupVerificatoDopo` della 122 (solo l'ultima verifica `ok` sulla
     chiavetta, catturata strettamente dopo, guardia sull'orologio, archivio al suo percorso, file normale, SHA-256
     ricalcolato leggendo tutto l'archivio), più la riga usata e il motivo del no;
  2. i **lucchetti dei media** nell'ordine del giro (`media.Pulizia.ConLucchettiESvuota`: cancellazioni, poi archivio) e una
     **transazione immediata che ricontrolla**: busta ancora nel cestino con la stessa data e lo stesso cliente, finestra
     riletta, la prova con `ProvaBackup.AncoraValida` (stessa riga ancora l'ultima sulla chiavetta, stessa ora di cattura,
     ancora dopo il cestinamento, archivio ancora lo stesso file: inode, byte, ora di modifica; senza rileggerlo);
  3. nella transazione: le chiavi dei media (foto, firma attuale, eventi di firma), **ogni** tabella figlia
     (`figlieBusta`), la busta con la guardia `cancellata_il = ?`, il **cliente orfano** (`NOT EXISTS` su tutte le buste,
     anche nel cestino), `media.Accoda`, `repair.purged`, il gancio dei test, il commit. Un errore qualsiasi: niente;
  4. dopo il commit, con i lucchetti ancora presi, la coda si svuota; un suo errore o panico non disfa l'eliminazione
     (`Eliminazione.Svuotamento`), la coda la finisce il giro dopo («a cleaner crash cannot undo a committed purge»).
- **`db.ProvaBackupDopo`, `db.EsitoProva`, `db.ProvaBackup.AncoraValida`, `db.ErrProvaCambiata`**
  (`internal/db/registro_backup.go`): la parte del registro di `backupVerificatoDopo` è ora `ultimaVerificaDopo`, usata
  da tutti e due; `BackupVerificatoDopo` e il blocco dopo l'import non cambiano comportamento (i test della 122 verdi).
- **`media.Pulizia.ConLucchettiESvuota`** e **`Pulizia.Archivio`** (`internal/media/pulizia.go`). Tolta
  `CancellaInCodaConLucchetto` (nessun chiamante fuori dai test): **chiude il difetto 6a** della 120 (chi la chiamava
  teneva `mu` e poi prendeva le cancellazioni, al contrario del giro e del backup). Il suo commento è passato a
  `cancellaInCodaConLucchetto`.
- **`Buste.ConPulizia`**: senza la pulizia (o con una di un altro archivio) l'eliminazione rifiuta (`ErrSenzaCodaMedia`).
  `serve` non la collega ancora: lo fa la 140 con la rotta.

## Tabelle figlie (D-121)

| Colonna | Cosa | Nello standalone |
|---|---|---|
| `invii_foto.busta_id` | cancella | no (solo Go) |
| `giri_artigiani.busta_id` | cancella | no (solo Go) |
| `eventi_avviso_pronta.busta_id` | cancella (prima dei messaggi in uscita che nomina) | `ready_notice_events` |
| `messaggi_in_uscita.busta_id` | cancella, **non** il `SET NULL` dello schema (D-121) | `outgoing_messages` |
| `messaggi_buste.busta_id` | cancella | `repair_messages` |
| `solleciti_artigiani.busta_id` | cancella | `artisan_reminders` |
| `eventi_preventivo.busta_id` | cancella | `quote_decision_events` |
| `eventi_firma_consegna.busta_id` | cancella (chiavi in coda) | `delivery_signature_events` |
| `iscrizioni_telegram.busta_id` | cancella | via con la chiave esterna |
| `token_telegram.busta_id` | cancella | via con la chiave esterna |
| `versioni_stato_buste.busta_id` | cancella | no (solo Go) |
| `dettati_addestramento.busta_id` | cancella (di solito già via al cestino, 136) | via con la chiave esterna |
| `foto_buste.busta_id` | cancella (chiavi in coda) | `repair_photos` |
| `righe_emergenza.busta_id` | **stacca** (`busta_id` NULL; descrizione, importi, nome restano) | `emergency_entries` |
| `buste.firma_chiave` | chiave in coda | sì |
| `clienti` | cancellato se non ha altre buste, anche nel cestino; con lui `dettati_esclusioni` (cascata) | sì |

Restano apposta (in `escluseDaFiglie` del test, con il perché): `eventi_audit.id_risorsa` (l'audit dura, D-14),
`corrispondenze_import_flask.id_standalone` (solo id, gli id delle buste sono AUTOINCREMENT), `foto_buste.foto_busta`
(un segno 0/1), `buste.numero_import`.

## Errori per la 140

| Errore | Quando | Messaggio (`MessaggioEliminazione`) |
|---|---|---|
| `ErrFinestraNonScaduta` | finestra non passata, anche riletta dentro (`:not_eligible`) | «La finestra non è ancora scaduta.» |
| `ErrSenzaBackupVerificato` | nessuna verifica `ok` sulla chiavetta (anche la copia isolata, `:missing`) | «Serve un backup verificato dopo il cestinamento.» |
| `ErrBackupPrecedente` | l'ultima catturata prima o nello stesso istante (`:stale`) | «Il backup verificato precede il cestinamento.» |
| `ErrBackupNonVerificabile` | archivio sparito o cambiato, registro illeggibile, orologio che non torna, prova non più valida dentro; causa unita (`db.ErrArchivioCambiato`, `db.ErrOrologioBackup`, `db.ErrProvaCambiata`) (`:unverifiable`) | «Il backup non è verificabile.» |
| `ErrCambiataNelFrattempo` | ripristinata, ributtata o eliminata fra il controllo e la transazione (`:changed`) | nessuno |
| `ErrNienteDaEliminare` | famiglia sconosciuta, id non positivo, busta che non c'è o fuori dal cestino (`:not_found`) | nessuno |
| `ErrConfermaEliminazione` | senza conferma (`:confirmation_required`) | nessuno |
| `ErrSenzaCodaMedia` | buste senza la pulizia dei media | nessuno |

## Audit

`repair.purged`, risorsa `repair`, id della busta, esito `ok`, attore e IP, dati con le chiavi dello standalone:
`deleted_at` (la data del cestino), `retention_days`, `backup_sha256`, `backup_captured_at`, `media_objects_queued`. Nella
stessa transazione: mai senza eliminazione, mai eliminazione senza la riga.

## Il test statico

`TestFiltroDelCestinoInOgniQuery` verde con **quattro eccezioni nuove**, volute, tutte in `cestino_elimina.go`:
`sqlBustaDaEliminare` (legge la busta proprio nel cestino), `sqlChiaviMediaBusta` (la firma della busta già riletta),
`sqlEliminaBusta` (guardia `cancellata_il = ?`), `sqlClienteOrfano` (conta anche le buste nel cestino, RIP-S-50).

## Prove

`CGO_ENABLED=0 $HOME/sdk/go1.27.3/bin/go test -tags nodynamic` su `internal/buste`, `internal/db`, `internal/media`,
`internal/web`, `internal/jobs`, `cmd/...`: verdi. Con `-race` (`CGO_ENABLED=1 -tags nodynamic -run …`) i test
dell'eliminazione, dei lucchetti e della prova: verdi. Registro e archivi inventati in cartelle temporanee; istanti nel
passato vero (il registro guarda l'orologio del sistema).

- `internal/buste/cestino_elimina_test.go`:
  - `TestEliminaDefinitivamente`: ogni colonna con chiave esterna verso `buste` **letta dallo schema delle migrazioni**
    (`pragma_foreign_key_list`), seminata (il test cade se una tabella nuova non lo è) e vuota dopo; messaggio in uscita
    non lasciato senza busta; riga di emergenza staccata con i suoi dati; cliente via; `repair.purged` esatta; coda
    svuotata, file via tranne la chiave usata da un'altra busta; l'altra busta intatta; la seconda volta
    `ErrNienteDaEliminare`;
  - `TestEliminaDefinitivamenteClienteConAltreBuste` (l'altra viva o nel cestino: cliente e opposizione restano);
  - `TestEliminaDefinitivamenteFinestra` (12 casi: un giorno prima, il giorno stesso, appena scaduta, un anno dopo,
    mezzanotte di Roma con l'ora legale di mezzo nei due sensi, finestra 1, 365, rovinata = 30, cestinata nel futuro);
  - `TestEliminaDefinitivamenteProvaDelBackup` (11 casi: nessun backup, solo fallite/cartella/sftp, prima, stesso
    istante, l'ultimo prima con uno della cartella dopo, archivio sparito, un byte diverso, un collegamento, registro
    illeggibile, verifica nel futuro, **copia isolata** dopo `IsolaRipristino`): errore, causa, messaggio, niente toccato,
    rifiuto già fuori dalla transazione;
  - `TestEliminaDefinitivamenteCambiaNelFrattempo` (la corsa, con il gancio fra prova e transazione: ripristinata, cliente cambiato,
    ripristinata e ributtata, finestra allungata, backup nuovo, archivio tolto, archivio sostituito da uno identico, riga del
    registro cambiata, orologio del registro avanti);
  - `TestEliminaDefinitivamenteDueInsieme` (due goroutine: una riesce, una riga d'audit);
  - `TestEliminaDefinitivamenteTuttoONiente` (trigger sul cliente e sulle righe di emergenza, audit guasto, gancio prima
    del commit, attore vuoto: database, coda e file uguali);
  - `TestEliminaDefinitivamenteRifiuti`, `TestEliminaDefinitivamenteBackupDopoImport` (D-128, sotto; ha preso il posto di
    `…CodaDopoImport`, il cui caso «eliminata con il backup prima dell'import, file in coda» ora è un rifiuto),
    `TestEliminaDefinitivamenteOrologioDelNegozioAvanti`, `TestMessaggioEliminazione`,
    `TestEliminaDefinitivamenteProvaValoreZero` (dalla revisione);
  - `TestFiglieBustaCopronoLoSchema`: ogni chiave esterna verso `buste` in `figlieBusta`; ogni colonna con «bust»,
    «repair», «ripar» o «scheda» nel nome, e ogni `…_id`/`id_…` senza chiave esterna, in `figlieBusta` o in
    `escluseDaFiglie`; niente voci in più; righe di
    emergenza staccate, il resto cancellato; eventi dell'avviso prima dei messaggi in uscita.
- `internal/db/registro_backup_test.go`: `TestProvaBackupDopoEsiti` (assente, precedente, futura, t zero, valida con i
  campi, ricalcola sempre, archivio tolto), `TestProvaBackupAncoraValida` (11 casi, mai un ricalcolo dentro),
  `TestProvaBackupDopoArchivioCambiato` (dalla revisione).
- `internal/media/lucchetto_linux_test.go`: `TestConLucchettiESvuotaOrdineDeiLucchetti` (mentre aspetta un backup non
  tiene `mu`: un caricamento passa; con l'ordine invertito resterebbe fermo), `…TieneILucchetti`, `…Errori` (errore di
  dentro, panico dello svuotamento, dopo un import); `TestAttesaDellaPuliziaSiInterrompe` ritoccato (la variante tolta).
- Ritoccato: `internal/db/filtro_cestino_test.go` (le quattro eccezioni).

## Mutazioni

Fatte dall'implementatore a mano con uno script sui **controlli di sicurezza** (testo cambiato, test mirati, file rimesso
e impronta SHA-256 confrontata; impronte finali uguali a quelle di prima). Script e log in
`to-be-deleted-after-use/_slice-139/` (`muta.py`, `muta.log`, `muta2.log`, `muta3.log`).

**45 valide, 40 uccise, 5 equivalenti** prima della revisione; dopo, E1 (valore zero dell'esito) e P4 rifatta: uccise. Cinque al primo giro non compilavano (M3, M7, M8, M14, R4): rifatte come M3b,
M7b, M8b, M14b, R4b e R4c. Quattro vive al primo giro, uccise dopo un test in più: M18 e M8b (il rifiuto deve arrivare
**fuori**, non solo dalla seconda barriera dentro: controllo che non sia `ErrProvaCambiata`, e la finestra prima del
backup), M28 (la firma attuale senza il suo evento nella semina), R4c (l'ora di cattura cambiata nella stessa riga).

- **Uccise** (fra le altre): conferma ignorata, famiglia non controllata, busta fuori dal cestino accettata, altro
  archivio accettato, `>=` → `>` e `>= finestra−1`, finestra in periodi di 24 ore, finestra non controllata fuori o
  dentro, finestra dentro non riletta, data del cestino dentro non confrontata (insieme alla guardia della DELETE),
  prova non ricontrollata dentro, nessun backup / precedente / archivio assente / cestinamento nel futuro = sì, errore
  della prova ignorato, messaggi in uscita lasciati, righe di emergenza cancellate, invii delle foto lasciati, cliente
  cancellato con altre buste, cliente tenuto solo per buste vive, file o firma non in coda, audit senza impronta o con
  l'ora sbagliata, niente gancio prima del commit; nel registro stesso istante che conta, niente ricalcolo, archivio
  assente = sì, `AncoraValida` senza riga, ora, `stessoFile`, con `Lstat` che fallisce o un errore del registro = sì; nella
  pulizia svuota anche con dentro fallito, **ordine dei lucchetti invertito (6a)**, senza recover, senza il lucchetto delle
  cancellazioni (P4: un test resta appeso, preso dal limite di 90 s).
- **Equivalenti (5), lasciate:** M12 e M14b (la guardia della DELETE e il conteggio delle righe: la transazione immediata
  ha già riletto la stessa data; doppia barriera), M21 (esito sconosciuto: non si produce), R6 e R8 in `AncoraValida`
  (esito non valido e prova vuota: li prende comunque il confronto con la riga).

## Per il manuale

Una riga in `docs/manuale/da-scrivere.md` per il capitolo 12 (146): quando si può eliminare, i quattro messaggi, cosa va
via e cosa resta (righe di emergenza), il cliente e la sua opposizione, la copia ripristinata che non elimina niente fino
al suo primo backup.

## LSP

3 chiamate a gopls: `findReferences` su `backupVerificatoDopo` (chiamata da `BackupVerificatoDopo` e da
`verificatoDopoImport`: la parte del registro si poteva separare senza toccare il blocco dopo l'import) e su
`Archivio.ConLucchetto` (firma e foto prendono `mu` e poi la transazione: lo stesso ordine dell'eliminazione, niente
inversioni nuove). Una terza su `ConLucchetto` dopo le modifiche ha dato righe vecchie (indice di gopls non aggiornato):
lì grep. Il resto con grep e lettura.

## Segno di copertura

**Nessun `// inventario:` nuovo** (come la 122 per OPS-17): con i segni, `tools/copertura` dava RIP-S-53 e OPS-17
**chiuse** (test verdi, nessuno scenario), ma la pagina è della 140. I test portano «Voce RIP-S-53 …, in parte»; i segni
li mette la 140 con la pagina e lo scenario del rifiuto.

## Esito di check

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde** al primo giro (con i segni: voci 353, chiuse 59, aperte 85);
tolti i segni (sopra), di nuovo **verde**: voci 353, chiuse 57, rosse 0, parziali 198, aperte 87, fuori v1 11 (come dopo
la 138); segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`. Dopo le correzioni della revisione: rosso due volte su
`<-giro` nel test di P4 (errcheck, poi staticcheck S1005 su `_ =`; ora l'errore si scrive nel log del test), poi
**verde**, con gli stessi numeri.

## Revisione

Revisore Opus (~150k token, ~35 minuti): **0 ALTA, 0 MEDIA, 4 BASSE, corrette.** Mutazioni del revisore: 29, 23 uccise,
6 sopravvissute (Q7, Q8 e Q10b doppie barriere, Q13 senza una via nota, Q20 equivalente, S3). Dopo le correzioni
rifatte con il suo script (`to-be-deleted-after-use/_slice-139/rev-opus/`, `muta-dopo-rev.log`): **Q7, Q8, Q10b, Q13 e S3
uccise**, Q20 resta (equivalente: `AncoraValida` riceve la stessa data del cestino già confrontata, spostarla indietro
non cambia niente).

1. **BASSA, il valore zero di `EsitoProva` era `ProvaValida`.** **Corretta:** l'enum parte da `ProvaInvalida`, che danno
   tutti gli errori; `rifiutoProva` rifiuta ogni esito che non conosce. `TestEliminaDefinitivamenteProvaValoreZero`;
   mutazione E1 (ProvaValida di nuovo zero): uccisa.
2. **BASSA, `TestFiglieBustaCopronoLoSchema` non vedeva `riparazione_id` senza chiave esterna (S3).** **Corretta:** i
   nomi da busta sono ora `bust|repair|ripar|scheda`, e in più **ogni** colonna `…_id` o `id_…` senza chiave esterna va
   classificata (oggi 6, in `escluseDaFiglie` con il perché). Il commento dice cosa resta scoperto: un riferimento con un
   altro nome e senza chiave esterna (un numero in un testo) o dentro un JSON (l'audit, che resta apposta). S3: uccisa.
3. **BASSA, P4 aspettava il limite di `go test`.** **Corretta:** in `TestConLucchettiESvuotaTieneILucchetti` il giro
   gira in una goroutine con un tempo massimo di 2 s, e l'eliminazione si libera anche quando il test cade. P4 rifatta:
   uccisa subito.
4. **BASSA, file che cambia fra `Lstat` e apertura.** **Corretta:** `TestProvaBackupDopoArchivioCambiato` (in
   `internal/db`): più lungo e collegamento della stessa lunghezza rifiutati **senza ricalcolo**; sostituito da uno
   identico o tolto durante il ricalcolo (gancio `duranteRicalcolo`): `ErrArchivioCambiato`. Q7, Q8, Q10b: uccise. In
   più il caso «cliente cambiato» in `TestEliminaDefinitivamenteCambiaNelFrattempo`: Q13 uccisa.

**Note del revisore (nessuna correzione):**
- con il registro vuoto il Go dice «Serve un backup verificato dopo il cestinamento.» dove lo standalone direbbe «Il
  backup non è verificabile.» (lì `:missing` è solo la cartella delle prove o la chiave che mancano);
- il Go conta solo l'**ultima** prova valida sulla chiavetta, lo standalone ne accetta una qualsiasi: il Go è più severo;
- per la D-124 non c'è una guardia sull'orologio avanti nell'eliminazione, ma il backup dopo il cestinamento è comunque
  obbligatorio (e la guardia del registro rifiuta righe nel futuro);
- le righe d'audit della busta restano, come nello standalone.

## Aggiunta D-128 (regola del backup dopo l'import)

Decisione del coordinatore (D-128, dubbio 2 sotto): la regola è ora **esplicita**. Il backup che sblocca va catturato
strettamente dopo `max(cancellata_il, importato_il)`: `sogliaBackup` in `internal/buste/cestino_elimina.go` legge l'ora
dell'import con **`db.IstanteImport`** (`internal/db/dopoimport.go`), estratta da `verificatoDopoImport`: è la **stessa
lettura** del blocco dopo l'import (D-55, D-110), non una nuova. La soglia si calcola fuori (`ProvaBackupDopo(soglia)`) e
di nuovo **dentro la transazione** (`AncoraValida(tx, soglia)`). Caso reale: una busta importata dal cestino dello
standalone ha `cancellata_il` prima dell'import.

- **Errori, senza testi nuovi:** backup fra cestinamento e import (o nello stesso istante dell'import) →
  `ErrBackupPrecedente`; segno dell'import illeggibile o tabella che non si legge → `ErrBackupNonVerificabile`; import nel
  futuro → `ErrBackupNonVerificabile` con `db.ErrOrologioBackup` (`ProvaFutura`); dentro la transazione un import cambiato
  → `ErrBackupNonVerificabile` con `db.ErrProvaCambiata`. Database mai importato: come prima.
- **Test:** `TestEliminaDefinitivamenteBackupDopoImport` (12 casi: mai importato, import prima del cestinamento, backup
  dopo tutti e due → eliminata e coda dei media **svuotata**; backup fra i due, nello stesso istante dell'import, import
  un microsecondo dopo il backup, import a +1h+500ms con il backup a +1h o a +1h+250ms, backup prima di tutti e due →
  «precede»; ora illeggibile, tabella che non si legge,
  ora nel futuro → «non verificabile», niente toccato, rifiuto già fuori); in `TestEliminaDefinitivamenteCambiaNelFrattempo`
  tre casi nuovi (import dopo il backup, nel futuro, illeggibile, arrivati fra prova e transazione).
- **Mutazioni** (`to-be-deleted-after-use/_slice-139/muta-d128.py`, `muta-d128.log`): **10, 10 uccise**, impronte finali
  uguali. Al primo giro tre vive (errore della soglia ignorato fuori e dentro, errore di lettura del segno = mai
  importato): le prime due rifiutavano lo stesso per la guardia dell'istante zero; uccise con il controllo della causa
  («segno dell'import», non `ErrOrologioBackup`) e con il caso «tabella che non si legge».
- **LSP:** `findReferences` su `IstanteImport`: due chiamanti, `verificatoDopoImport` e `sogliaBackup`.
- **Revisione** (Opus, ~45k token, ~7 minuti; `to-be-deleted-after-use/_slice-139/rev-d128/`): 0 ALTA, 0 MEDIA, solo
  BASSE; 10 mutazioni, 7 uccise. **R3** (`IstanteImport` troncato al secondo) e **R6** (soglia di `verificatoDopoImport`
  spostata indietro di un'ora, lacuna già della 122) uccise dopo due test nuovi (`muta-r3-r6.log`): import a +1h+500ms
  con backup a +1h+250ms (quello a +1h chiesto non basta, resta «precede» anche troncato) e, in
  `TestBloccatoDopoImportEBackup`, un backup a mezz'ora prima dell'import che resta bloccato. **R8** (soglia dentro letta
  da `b.d.Lettura` invece della transazione) lasciata: nessun test la distingue senza un import scritto proprio fra
  l'apertura della transazione immediata e la lettura, che la transazione immediata non permette; vale la lettura nella
  `tx`.

## Dubbi

Tutti decisi con la **D-128** (coordinatore; 1 e 5 da Stefano il 29/11/2026).

1. **Opposizione ai dettati persa** (rischio del piano): eliminando il cliente rimasto senza buste se ne va anche la sua
   riga in `dettati_esclusioni` (chiave esterna in cascata), come nello standalone. Se torna è un cliente nuovo, senza
   opposizione. **Deciso (D-128, Stefano):** come lo standalone, sparisce con il cliente.
2. **Blocco dopo l'import:** l'eliminazione chiede solo un backup dopo il cestinamento (come lo standalone e il brief),
   non anche dopo `importato_il` (D-55). Oggi nel registro ci sono solo righe del Go, quindi ogni backup sulla chiavetta è
   per forza dopo l'import, salvo un orologio storto. Se si vuole la regola scritta, è un controllo in più. **Deciso
   (D-128):** fatto qui, vedi «Aggiunta D-128».
3. **`ErrProvaCambiata` dentro la transazione** (per esempio il backup della notte che arriva fra la lettura dell'archivio e
   la transazione) dà «Il backup non è verificabile.»: riprovando passa. **Deciso (D-128):** nella 140, un nuovo
   tentativo automatico.
4. **Chiave dei media malformata** (dati importati): `media.Accoda` la rifiuta e l'eliminazione non riesce mai per quella
   busta (fallisce chiusa). Lo standalone la accoderebbe. **Deciso (D-128):** resta così; la 140 lo dice con un
   messaggio chiaro.
5. **Messaggi in uscita senza busta** che nominano il cliente (per esempio avvisi al negozio con `busta_id` NULL) non si
   possono trovare e restano. **Deciso (D-128, Stefano):** restano, come lo standalone (da rivedere al cutover).
6. **Attesa del backup:** l'eliminazione aspetta, con il contesto della richiesta, un backup che sta leggendo l'archivio
   (minuti, di notte). **Deciso (D-128):** nella 140, un'attesa con un limite e un messaggio.
