# 142 — Conservazione delle foto, la cancellazione

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 142 della tabella; domanda **D**
  (a); domanda **M** chiusa dal coordinatore il 02/12/2026 con la (a); sezione «Rischi»: niente si cancella senza un
  backup verificato sulla chiavetta catturato dopo il momento che conta, ogni dubbio → non cancella). Decisioni **D-130**
  (Stefano, 02/12/2026: chiave della cancellazione rovinata → nessuna foto cancellata e un avviso), **D-110** (orologio
  avanti, blocco dopo l'import, limite dall'evento d'audit più recente), **D-55**, **D-128** (la soglia del backup
  comprende l'import). Chi decide per il resto: **lo standalone** a `go-baseline` (`PhotoRetention.run/1` per l'azione
  `:delete`: `photo_candidates/0`, `action/3`, `old_enough?/3`, `add_months/2`, `latest/1`, `require_fresh_proof/3`,
  `mutate_photo(:delete)`, `delete_transaction/3`, `current/1`, `drain_after/3`, `audit!/5`; `MediaCleanup.run_retention/3`;
  `photo_retention_test.exs`).
- **Voci:** RIP-S-55 (solo la parte «cancellazione»; la compressione è della 143, gli orfani della 144), **OPS-17
  chiusa** (segni `// inventario: OPS-17`). **Dipende da:** 141, 122. **Dipendenze nuove:** nessuna. **Migrazioni nuove:**
  nessuna.
- **Modelli:** implementatore Opus (~260k token, ~80 minuti di orologio, mutazioni e check compresi; correzioni della
  revisione e avviso in `/audit` ~60k token, ~30 minuti). Revisore Opus (~110k token, ~40 minuti): nessuna strada che
  cancelli una foto quando non deve; 27 mutazioni, 19 uccise, 3 vive (R2, R3, R18: test aggiunti), 5 equivalenti; un
  MEDIO (l'avviso D-130 illeggibile in `/audit`), deciso dal coordinatore e fatto qui.
- **Banco:** nessuno (test Go); confermato dal coordinatore, come la 139.

## Cosa c'è

- **`buste.GiroConservazioneFoto(ctx) (int64, error)`** (`internal/buste/conservazione_foto_cancella.go`): il giro della
  cancellazione, nell'ordine:
  1. fuori da transazioni e lucchetti, i **blocchi che saltano il giro senza errore** (il giorno vale fatto, si riprova
     il giorno dopo): l'orologio del negozio avanti più di `audit.MargineOrologio` (31 giorni) rispetto all'evento d'audit
     più recente, senza contare le righe di questo lavoro (D-110); il blocco dopo l'import senza un backup verificato
     dopo l'import (`db.PreparaBloccoImport` + `db.BloccatoDopoImport`, D-55, D-110); la **chiave della cancellazione
     rovinata** (D-130, sotto);
  2. le **foto candidate**: `foto_buste` delle buste chiuse (`consegnata`, `annullata`, `chiusa`), fuori dal cestino, con
     `conservazione_iniziata_il` non NULL (la riapertura lo azzera: busta riaperta = orologio azzerato), nell'ordine
     dell'id. **L'età** è quella dello standalone: giorno del negozio (Roma) dell'inizio più i mesi della soglia, con il
     giorno che non c'è portato all'ultimo del mese (29/02/2024 + 24 mesi = 28/02/2026), arrivato al giorno di
     riferimento (`aggiungiMesi`, `abbastanzaVecchia`). Il giorno di riferimento è il minimo fra adesso e l'evento
     d'audit più recente (D-110 punto 3, dubbio 3). Una foto che ha solo l'età della compressione non si tocca;
  3. **la prova del backup**, una volta per giro: `db.ProvaBackupDopo` (la 139: ultima verifica `ok` sulla chiavetta,
     archivio presente, SHA-256 ricalcolato) con la soglia più bassa fra le candidate. La **soglia di una foto** è il più
     tardo fra `foto_buste.aggiornato_il`, `buste.aggiornato_il`, `buste.conservazione_iniziata_il` (`latest/1`) e, se il
     database viene da un import, `importato_il` (come la D-128). Senza prova: errore e niente cancellato. Poi, foto per
     foto, una soglia non prima della cattura **ferma il giro** con `ErrBackupPrecedente` (come il `:halt` dello
     standalone al primo `:stale`): le foto prima restano cancellate, quelle dopo restano;
  4. per ogni foto: i lucchetti dei media nell'ordine del giro e del backup (`media.Pulizia.ConLucchettiESvuota`) e una
     **transazione immediata che ricontrolla tutto**: soglie rilette (rovinate → salta), orologio riletto, la foto ancora
     lì con la stessa busta e lo stesso file, la busta ancora chiusa, fuori dal cestino, con l'orologio e l'età; la
     soglia del backup riletta (con l'import) e `ProvaBackup.AncoraValida`. Cambiata (riaperta, nel cestino, foto tolta o
     sostituita, soglie cambiate): **saltata senza errore** (`:skipped`). Foto o busta modificate o import arrivato dopo
     il backup: `ErrBackupPrecedente`; un backup nuovo o l'archivio tolto: `ErrBackupNonVerificabile` con
     `db.ErrProvaCambiata`; tutti e due fermano il giro. Poi `DELETE` con la guardia su id, busta e chiave,
     `media.Accoda`, `repair.photo_retention_deleted`, il gancio dei test, il commit. Dopo il commit, con i lucchetti
     presi, la coda si svuota: un file usato da un'altra riga (un'altra busta, il logo, un documento, una vendita) resta;
     un errore dello svuotamento non disfa la cancellazione.
  L'errore è sempre un `*buste.ErroreConservazioneFoto` con `Genere()` (`senza_backup`, `backup_precedente`,
  `backup_non_verificabile`, `coda_media`, `database`) per il registro, mai il testo.
- **`buste.LeggiConservazioneFotoPerCancellare`**: `LeggiConservazioneFoto` (che resta com'è: la pagina
  `/settings/retention-foto` legge come lo standalone) più il segnale **rovinata** (D-130): la chiave
  `photo_retention.delete_after_months` è **salvata** e non è un intero (`ParseInt` per intero), è fuori da 1–120, non è
  maggiore della compressione letta da sola, o non è il valore che le soglie usano. **Non salvata** = base 24, si
  cancella normalmente. Una chiave della compressione rovinata non ferma la cancellazione (la compressione usa la base,
  143).
- **Avviso D-130:** una riga `photo_retention.deletion_skipped` nel registro attività (attore `retention`, risorsa
  `photo_retention`, id `config`, esito `skipped`, dati `reason: invalid_delete_after_months` e `message`), una per giorno
  (la pulizia segna il giorno). Testo approvato da Stefano (D-130, dubbio 1): «Conservazione delle foto: il valore salvato di
  «Elimina dopo (mesi)» non è valido, quindi oggi nessuna foto è stata cancellata. Apri Impostazioni → Foto e salva di
  nuovo.». La pagina `/audit` mostra questo testo nella colonna «Azione» di quella riga (sotto, «Avviso in `/audit`»).
- **`media.Pulizia.ConConservazioneFoto(o, lavoro)`** (`internal/media/pulizia.go`): `run_retention/3`. Una volta al giorno
  del negozio, **prima** della scadenza dei dettati (l'ordine di `drain/1`); riuscita (o saltata dai suoi blocchi) segna il
  giorno; un errore o un panico la fanno riprovare al giro dopo (ogni minuto, come lo standalone) senza fermare la coda.
  Nel registro al più **una riga al giorno** («conservazione delle foto non riuscita, si riprova al prossimo giro» con
  `tipo` = il genere), così senza chiavetta il registro non si riempie (dubbio 2). Allo stop niente riga.
- **`serve`** (`cmd/gestrip/main.go`): la pulizia ha `ConConservazioneFoto(clock.Sistema{}, ms.buste(d).GiroConservazioneFoto)`:
  le buste di serve hanno la pulizia dello stesso archivio (140), quindi gli stessi lucchetti.
- Gancio dei test `Buste.primaDellaFotoConservata` (fra la prova e la transazione di ogni foto).

## Avviso in `/audit` (differenza dallo standalone)

Decisione del coordinatore sul MEDIO della revisione (attua la D-130): la riga `photo_retention.deletion_skipped`, che lo
standalone non ha, mostra nella colonna «Azione» di `/audit` il testo dell'avviso, preso dalla stessa costante
`buste.MsgCancellazioneFotoSospesa` che il giro scrive nei dati (`etichettaAzione` in `internal/web/registro.go`). Tutte
le altre righe mostrano il nome dell'azione come AuditLive; il filtro «Azione» elenca sempre i nomi. È una differenza
limitata a un'azione che lo standalone non ha. Test: `TestRegistroAvvisoConservazioneFoto` (la riga dell'avviso col
testo, cinque righe vicine, comprese le altre della conservazione, invariate, il filtro con il nome; `TestPaginaRegistro`
e gli altri test del registro invariati e verdi).

## Audit

`repair.photo_retention_deleted`, risorsa `repair`, id della busta, esito `ok`, attore `retention`, senza IP, dati con le
chiavi dello standalone (`retention_metadata/3` più `byte_size` e la prova di `audit!/5`): `photo_id`, `position`,
`status`, `retention_started_at` (com'è scritta), `compress_after_months`, `delete_after_months`,
`previous_storage_key`, `byte_size`, `backup_sha256`, `backup_captured_at`. Nella stessa transazione della cancellazione.
La busta non cambia (`aggiornato_il` compreso), come «without touching the parent».

## Verifica M

Domanda M chiusa dal coordinatore il 02/12/2026 con la **(a)**, come lo standalone, senza tetto per giro. Verificato nel
codice: l'import porta `retention_started_at` → `conservazione_iniziata_il` e `retention_compressed_at` →
`compressa_il` (`internal/importer/mappa.go:220` e `:241`); lo standalone mette `retention_started_at` all'ora della
migrazione 20260918 o dell'import Flask (`retention_start`). Il giro conta l'età **solo** da `conservazione_iniziata_il`,
quindi una busta importata con l'orologio recente non si tocca anche se le sue foto sono di anni prima. **Test:**
`TestGiroConservazioneFotoDopoImport/verifica_M…`: busta consegnata nel 2019, foto del 2019, `conservazione_iniziata_il`
all'import, backup dopo l'import: nessuna cancellazione al giorno della scadenza della prova, dopo sei mesi e il giorno
prima dei 24 mesi dall'import; ai 24 mesi dall'import le due foto se ne vanno.

## Prove

`CGO_ENABLED=0 $HOME/sdk/go1.27.3/bin/go test -tags nodynamic` su `internal/buste`, `internal/media`, `internal/db`,
`internal/web`, `cmd/...`: verdi. Registro e archivi inventati come nella 139; istanti nel passato vero.

- `internal/buste/conservazione_foto_cancella_test.go`:
  - `TestGiroConservazioneFotoCancella`: consegnata, annullata e chiusa a 24 mesi esatti (o oltre) → 4 foto via, una riga
    d'audit esatta per foto nell'ordine dell'id, coda svuotata, file tolti tranne quello condiviso con una busta aperta;
    restano: un giorno prima, sola compressione, aperta vecchia, consegnata senza orologio, nel cestino, riaperta, la
    firma; buste invariate; il secondo giro non tocca niente;
  - `TestConservazioneFotoEta` (18 casi: 24 mesi esatti, un giorno prima, 29 febbraio + 12/24/48 mesi, 31 gennaio + 1,
    31 marzo + 1, dicembre → gennaio, mezzanotte di Roma, ora legale, 120 mesi);
  - `TestGiroConservazioneFoto29Febbraio` (il 27 no, il 28 sì, alla mezzanotte di Roma);
  - `TestGiroConservazioneFotoBackup` (13 casi: nessun backup, solo fallito, solo cartella, foto o busta modificate dopo
    il backup, stesso istante, backup prima della chiusura, l'ultimo prima con uno della cartella dopo, archivio sparito,
    un byte diverso, registro illeggibile, verifica nel futuro, **copia isolata** dopo `IsolaRipristino`): errore,
    genere, niente toccato, rifiuto già fuori;
  - `TestGiroConservazioneFotoSiFermaAllaFotoRecente` (la prima via, la seconda ferma il giro, la terza resta; con un
    backup nuovo il giro finisce);
  - `TestGiroConservazioneFotoDopoImport` (import senza backup, backup prima o nello stesso istante dell'import: niente e
    nessun errore; backup dopo: via; segno illeggibile: errore; **verifica M**);
  - `TestGiroConservazioneFotoOrologioAvanti` (32 giorni avanti: niente; le righe del lavoro stesso nel futuro non
    sbloccano; D-110 punto 3: evento più recente del 14/09 → il 15/09 non basta, del 15/09 sì);
  - `TestGiroConservazioneFotoChiaveRovinata` (17 coppie: non salvate, pulite, «024», 36, 23, compressione rovinata,
    compressione non salvata con 30; rovinate: testo, vuota, spazi, decimale, 0, 121, oltre i 64 bit, uguale, minore della
    compressione, minore della base della compressione rovinata → niente cancellato, un avviso esatto, la pagina legge
    12 e 24);
  - `TestGiroConservazioneFotoCambiaNelFrattempo` (16 casi fra prova e transazione: riaperta, riaperta con l'orologio
    rimasto, orologio azzerato, nel cestino, foto tolta, sostituita, spostata, soglie cambiate, chiave rovinata,
    conservazione iniziata dopo → saltata senza errore; foto o busta modificate, import dopo il backup → precede; segno
    illeggibile, backup nuovo, archivio tolto → non verificabile; niente toccato);
  - `TestGiroConservazioneFotoTuttoONiente` (guasto prima del commit, audit, cancellazione e coda rifiutate da trigger;
    senza la pulizia o con quella di un altro archivio);
  - `TestGiroConservazioneFotoFileCondivisi` (logo e documento storico con lo stesso file: righe via, file restano).
- `internal/media/pulizia_resto_test.go`: `TestPuliziaConservazioneFotoUnaVoltaAlGiorno` (prima saltato «T4.11»): una
  volta al giorno di Roma, prima dei dettati, riprova a ogni giro dopo errore o panico, una riga al giorno con il genere,
  niente testo dell'errore, la coda non si ferma, allo stop niente riga.
- Dopo la revisione: in `TestGiroConservazioneFotoCambiaNelFrattempo` il caso «orologio avanti nel frattempo» (32
  giorni fra la prova e la transazione: saltata, nessun errore, niente cambiato); `TestGiroConservazioneFotoAvvisoNonScritto`
  (l'avviso D-130 rifiutato da un trigger: errore del giro, genere `database`, niente cambiato);
  `TestPuliziaConservazioneFotoPanico` (un panico al primo giro del giorno: una riga col tipo, dettati e coda dello
  stesso giro vanno avanti, il giro dopo riprova); `internal/web/registro_test.go`: `TestRegistroAvvisoConservazioneFoto`.
- `cmd/gestrip/pulizia_test.go`: `TestServeConservazioneDelleFoto` (il giro dell'avvio di `serve` cancella la foto di
  una busta consegnata nel 2020 con un backup inventato sulla «chiavetta»; quella di una busta aperta resta).
- Ritoccati solo i commenti OPS-17 (sotto).

## Segno di copertura

`// inventario: OPS-17` sui test della 142 e al posto di «Voce OPS-17, in parte (… si chiude con la 142)» nei test
della 139 e della 140 (`internal/buste/cestino_elimina_test.go` due volte, `internal/buste/cestino_elimina_pagina_test.go`,
`internal/web/cestino_elimina_test.go`, `cmd/gestrip/pulizia_test.go`): ora `// inventario: RIP-S-53, OPS-17`.
**RIP-S-55 senza segno** («Voce RIP-S-55, in parte»): restano la compressione (143) e gli orfani (144). I commenti
«Voce OPS-17, in parte (… ricevuta della 122)» in `internal/db/registro_backup_test.go` sono della 122 e non li ho
toccati.

## Mutazioni

Fatte dall'implementatore a mano con `to-be-deleted-after-use/_slice-142/muta.py` (testo cambiato, test mirati di
`internal/buste`, `internal/media` o `cmd/gestrip`, file rimesso e impronta SHA-256 confrontata dopo ognuna; alla fine
le impronte dei tre file uguali a `sha-prima.txt`). Log in `muta.log`.

**51 valide: 41 uccise, 10 equivalenti** (doppie barriere, ognuna uccisa poi in coppia). Cinque al primo giro non
compilavano (M1, M5, M10, M24, M30: variabile non più usata): rifatte come M1b, M5b, M10b, M24b, M30b, tutte uccise.

- **Uccise** (fra le altre): chiave rovinata non guardata fuori (M1b) o dentro (M30b); coppia uguale accettata (M3) o
  senza il confronto con la compressione (M5b); età con un giorno (M6) o un mese (M8) di anticipo, senza portare il 29
  febbraio all'ultimo del mese (M7), con la data in UTC (M9); orologio avanti ignorato (M10b), età da adesso e non
  dall'evento recente (M11), le righe del lavoro contate come evento (M12); blocco dopo l'import ignorato (M13); soglia
  del backup senza l'import (M14), senza la busta (M15), senza la foto (M16); controllo della cattura dentro tolto (M18),
  `AncoraValida` tolta (M19), prova per la soglia più alta (M20), rifiuto della prova ignorato (M21); busta nel cestino
  non riletta dentro (M22); stato chiuso non riletto (M24b); età non riletta (M28) o riletta con la compressione (M29);
  niente gancio prima del commit (M31), audit (M32) o coda (M33) ignorati; archivio diverso accettato (M34); chiave non
  salvata presa per rovinata (M37); foto sparita contata come cancellata (M38); segno dell'import illeggibile = mai
  importato (M40); nella pulizia: giorno non segnato (P1), segnato anche dopo un errore (P2), ordine coi dettati
  invertito (P3), una riga a ogni giro (P4), il testo dell'errore nel registro (P5); `serve` senza la conservazione (C1).
- **Equivalenti (10), doppie barriere:** M2 e M4 (il controllo «n uguale al valore usato» copre il limite 120 e la
  coppia: insieme, M2b, uccisa); M17 (la cattura fuori: la ricontrolla la transazione; insieme, M17b, uccisa); M23 (il
  cestino fuori: lo rilegge la transazione; M23b uccisa); M25, M26, M27 (busta e chiave rilette e guardia della DELETE:
  insieme, M26b, uccisa); M35 e M36 (età fuori con la compressione: la transazione la rilegge con la cancellazione;
  M35b uccisa); M39 (righe cancellate ≠ 1: non succede dopo le righe rilette nella stessa transazione immediata).

**Dopo la revisione** (stesso script, righe «dopo la revisione» in `muta.log`, impronte in `sha-prima-rev.txt` uguali
alla fine): **R3** (niente `recover` in `conservazioneFoto`) e **R18** (errore dell'avviso D-130 ignorato) **uccise**;
**R2** (ricontrollo dell'orologio avanti dentro la transazione tolto) **resta viva ed è equivalente**: con l'orologio
avanti `riferimentoConservazione` dà l'istante zero, e l'età riletta subito dopo con quel riferimento non è mai
raggiunta, quindi la foto è saltata lo stesso (doppia barriera; R2b, con anche l'età dentro tolta, uccisa). Il caso nuovo
fissa comunque il comportamento. Avviso in `/audit`: **W1** (etichetta = nome), **W2** (tutte le `photo_retention.*`),
**W3** (tutto ciò che contiene «retention»), **W4** (etichetta mai usata): **uccise**.

Totale: **60 valide, 49 uccise, 11 equivalenti** (le 10 di prima più R2).

## LSP

4 chiamate a gopls: `findReferences` su `audit.OrologioAvanti` (chiamanti: la conservazione dell'audit, la scadenza dei
dettati e ora la 142: la stessa guardia della D-110, con le escluse); `workspaceSymbol` su `ConLucchettiESvuota` (i due
metodi, ma con la riga di prima delle modifiche a `pulizia.go`: indice non aggiornato); due `findReferences` su
`LeggiConservazioneFoto` cadute con «no identifier found» (gopls con il file vecchio). Il resto con grep e lettura;
fa fede `scripts/check`.

## Esito di check

`CGO_ENABLED=1 -tags nodynamic -race -run 'ConservazioneFoto|PuliziaConservazione|TestServeConservazione'` su
`internal/buste`, `internal/media`, `cmd/gestrip`: verdi.

`PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde al primo giro** (log in
`to-be-deleted-after-use/_slice-142/check.log`). Voci 353: **chiuse 58** (OPS-17 in più rispetto alla 141), rosse 0,
parziali 201, aperte 83, fuori v1 11; segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`.

**Dopo le correzioni della revisione e l'avviso in `/audit`:** di nuovo **verde**, stessi numeri
(`check-dopo-rev.log`).

## Dubbi

Tutti decisi: 1 e 4 da Stefano (D-130, 02/12/2026), 2, 3 e 5 dal coordinatore (**D-131**).

1. **Testo dell'avviso D-130** (lo standalone non ha il caso): «Conservazione delle foto: il valore salvato di
   «Elimina dopo (mesi)» non è valido, quindi oggi nessuna foto è stata cancellata. Apri Impostazioni → Foto e salva di
   nuovo.» (nei dati della riga `photo_retention.deletion_skipped`, una al giorno, e nella colonna «Azione» di `/audit`).
   **Deciso da Stefano (D-130):** approvato così com'è; non è più provvisorio e non passa dalla 146.
2. **Senza backup buono il giro riprova ogni minuto** (come `run_retention/3`), ma nel registro dell'app scrive una
   riga al giorno al più. Quando il registro dice che il backup c'è, l'archivio si **rilegge tutto a ogni minuto** finché
   il giro non riesce: non solo con una chiavetta rovinata, ma anche nel caso comune di una foto «recente» (modificata
   dopo l'ultimo backup) con un id più basso di una cancellabile, che ferma il giro ogni volta: circa 1440 letture fino
   al backup della notte. Lo standalone rilegge l'archivio per **ogni** foto (`verify_after/1` per candidata), quindi il
   Go non è peggio. **Deciso dal coordinatore (D-131):** lasciare così; un'attesa crescente, se servirà, in una slice
   dopo.
3. **D-110 punto 3 anche qui:** l'età si conta dal minimo fra adesso e l'evento d'audit più recente (escluse le righe
   del lavoro). Con il negozio fermo qualche giorno le foto aspettano il primo evento nuovo; oltre 31 giorni senza
   eventi il giro salta (punto 1). Il piano dice solo «orologio avanti → salta il giro (come D-110)». **Deciso dal
   coordinatore (D-131):** tenerlo (più prudente; è la stessa regola dei dettati).
4. **«Rovinata» comprende la coppia:** una chiave della cancellazione salvata che non è maggiore della compressione
   (letta da sola, con la base se rovinata) ferma la cancellazione, anche se lo standalone leggerebbe 24 (per esempio
   «30» e «24»). Una chiave della compressione salvata da sola con la cancellazione **non salvata** (non succede dalla
   pagina, che le scrive sempre tutte e due) cancella con la base 24, come chiede la regola «non salvata = base».
   **Deciso da Stefano (D-130):** la coppia non valida conta come «rovinata» (registrato nella riga D-130).
5. **Il blocco dopo l'import e l'orologio avanti segnano il giorno fatto** (niente righe, si riprova il giorno dopo),
   mentre «nessun backup» o «backup che precede» sono errori riprovati al giro dopo (come lo standalone). **Deciso dal
   coordinatore (D-131):** tenere (è la D-110 per i blocchi, lo standalone per il resto).

## Limiti noti (dalla revisione, segnalati e non corretti qui)

- **Orologio avanti di anni** (punto 5): la guardia della D-110 regge solo il primo giorno; poi gli eventi nuovi e il
  backup della notte, scritti con l'ora sbagliata, la superano e il giro vede «vecchie» foto che non lo sono. Lo
  standalone non ha nessuna guardia. Scritto in `docs/domande-aperte.md`, voce 19.
- **Orologio indietro con una foto modificata o aggiunta** (punto 6 della revisione, caso stretto ereditato dallo
  standalone): mentre l'orologio è indietro qualcuno modifica una foto, o ne aggiunge una, su una busta chiusa da
  24 mesi; poi l'orologio si corregge **prima** del backup della notte. La foto ha `aggiornato_il` più vecchio
  dell'ultimo backup, quindi quel backup vale per lei anche se non la contiene com'è ora (modificata) o non la contiene
  affatto (aggiunta): può essere cancellata senza essere nel backup. Finché l'orologio resta indietro la guardia
  «verifica nel futuro» blocca tutto. Lo standalone ha lo stesso confronto (`require_fresh_proof/3`). Si segnala, non
  si corregge qui.

## CI

Prima CI di `44c94a3` (run 46864824776) rossa sul passo «test»: è caduto `TestLavoroSiFerma` (`internal/jobs`, «3 attese,
volute 4», `jobs_test.go:914`), che la 142 non tocca. Verde al rilancio dei job falliti lo stesso giorno. Test instabile in
lista: voce 20 dei «Difetti in lista» di `docs/domande-aperte.md`.
