# 211a — Aggiornamento, parte libreria: copia misurata, scambio, massimo, regole (T5.3, D-214)

- **Via:** via notturno del 18/12/2026 dell'Orchestratore (tetto 5); 5ª e ultima slice del giro. Via del coordinatore
  alla 211a come 5ª, con la finestra oraria come funzione e l'orario passato da fuori, senza banco.
- **Decisioni:** **D-214** (coordinatore, 18/12/2026): la 211 divisa in 211a (libreria, medio), 211b (aiutante root
  `gestrip scambio`: unità path + oneshot root che usa il binario VECCHIO, niente polkit né sudoers; alto) e 211c
  (`gestrip aggiorna`, giornale, backup, eccezione di `serve`; alto; bloccata dalla risposta di Stefano sull'orario);
  211b e 211c mai nello stesso giro; tre slice nel tetto. Risposte del coordinatore dentro la D-214: eccezione alla
  D-207 solo con operazione = aggiornamento, passo = avvio e controllo, versione di arrivo = la sua; la versione nuova
  che non risponde resta ferma con «fallita senza ritorno» fino alla 212; prima della 213 `aggiorna` lo lancia il
  tecnico dalla console come utente del servizio, root rifiutato; backup a caldo verificato col giro esistente più la
  copia `backupPrima` prima della migrazione. Aggiunte durante la slice (coordinatore): le due ALTA chiuse come
  proposto; pavimento = il più alto fra il massimo dello stato e le versioni in `releases/` quando lo stato manca; la
  coda notturna di una fascia vale anche nel giorno dopo chiuso (lato sicuro).
- **Voci:** nessuna cambia stato (OPS-22 «sostituita» resta parziale fino alla 211c).
- **Modelli:** tutto Opus. Implementatore e revisore sottoagenti; check e ricontrollo delle mutazioni il capo-slice.

## Cosa cambia
Pacchetto nuovo **`internal/aggiorna`**: nessun comando, nessun root, nessun servizio. Lavora su una radice data (al
posto di `/opt/gestrip`) e su un file di stato dato (al posto di `/var/lib/gestrip-scambio/stato.json`).
- **`Installa(radice, sorgente, r pacchetto.Risultato, programma, fileStato)`:**
  - prima di copiare controlla la coerenza di `r` (1–5000 file, ≤4 GiB l'uno, ≤16 GiB in tutto, niente trabocco) e
    chiama **`Ammissibile`** con il massimo di `MassimoInstallato`: non si fida di chi chiama (la 211b, da root, rifà
    anche `pacchetto.Verifica` sulla cartella e non si fida di niente che arrivi dalla 211c);
  - spazio libero (`Bavail*Frsize` + `MargineSpazio` 64 MiB) e inode liberi (+ `MargineInode` 64; senza tetto se il
    file system non li conta, come btrfs);
  - copia in `releases/<v>.tmp-<cifre>`: ogni file aperto con `O_NOFOLLOW|O_NONBLOCK` dentro la cartella sorgente
    (con `os.Root`; la cartella stessa deve restare quella vista da `Lstat`), stesso file di `Lstat` (`os.SameFile`),
    letto al più fino alla dimensione firmata + 1 byte calcolando **SHA-256 e byte mentre si scrive la copia**: si
    installa la copia misurata, senza finestra fra verifica e installazione. Permessi dal manifest (0755 se
    `eseguibile`, altrimenti 0644; cartelle 0755) qualunque sia la umask. fsync di file e cartelle, rinomina **senza
    sovrascrivere** (`RENAME_NOREPLACE`) in `releases/<v>`, fsync di `releases/`. Ogni errore toglie la temporanea.
    Se fallisce solo l'fsync di `releases/` dopo la rinomina: `ErrInstallataSenzaFsync` (la versione c'è; cosa fare lo
    decide la 211b). `releases` collegamento simbolico → rifiuto. I file creati da root (211b) nascono già root:root:
    nessun chown.
- **`Scambia(radice, v)` / `Corrente(radice)`:** `current` è un collegamento simbolico relativo a `releases/<v>`.
  Collegamento temporaneo `.current.tmp-<16 esadecimali>` e poi: con `current` presente `RENAME_EXCHANGE` (se quello
  uscito non è un collegamento si riscambia e si rifiuta), con `current` assente `RENAME_NOREPLACE`; fsync della
  radice. Rifiuti: destinazione assente o non cartella, `releases` collegamento, `current` non collegamento.
  `Corrente` rifiuta destinazioni fuori da `releases/` (12 forme provate); `ErrNessunaCorrente` se manca.
- **Stato** (JSON formato 1, letto stretto come il giornale della 210; un errore di permessi è un errore comune, non
  «illeggibile»): «massimo mai installato» ed esito dell'ultimo scambio. La scrittura dello stato intero **non è
  esportata**: `AggiornaMassimo(file, v)` e `RegistraScambio(file, Scambio)` rileggono il disco e ogni scrittura tiene
  sempre il massimo più alto fra disco e nuovo (il massimo non scende mai). Temporaneo, fsync, rinomina, fsync della
  cartella, 0644 con qualunque umask. `MassimoInstallato(radice, fileStato)` = il più alto fra lo stato e i nomi-versione
  in `releases/` (ignora le temporanee e i nomi che non sono versioni): un file di stato cancellato non azzera la regola
  anti-ritorno.
- **`Ammissibile(programma, massimo, manifest)`:** versione del pacchetto > programma e > massimo; finché la 213 non
  porta il canale della macchina, un programma **stabile** accetta solo pacchetti stabili, un programma **beta**
  accetta entrambi; il manifest deve avere `bin/gestrip` con `eseguibile: true`. Rifiuti `*pacchetto.Rifiuto` in
  italiano.
- **`FuoriOrario(adesso, Regola)`** funzione pura, **nessuna regola predefinita** (quella vera arriva dalla risposta
  di Stefano, con la 211c): `Regola{Giorni [7]bool; Fasce []Fascia}`, fasce in minuti interi nel fuso di Roma, uguali
  per tutti i giorni aperti; un giorno chiuso non ha fasce sue; una fascia che attraversa la mezzanotte vale per il
  giorno in cui comincia e **anche nella coda del giorno dopo chiuso** (sabato 22:00–02:00 rende «aperta» la domenica
  fino alle 2): scelta prudente confermata dal coordinatore il 18/12/2026 dentro la D-214, si riguarda con la regola
  vera. Ore che a marzo non esistono non ci sono; quelle che a ottobre si ripetono valgono due volte. Regola non valida
  o istante zero: mai fuori orario.
- **`PulisciTemporanee(radice)`:** toglie solo i nomi esatti delle temporanee (`<v>.tmp-<cifre>`,
  `.current.tmp-<16 esadecimali>`) rimaste dopo un SIGKILL o un blackout; di un collegamento toglie il collegamento.
- `docs/SVILUPPO.md`: sezione «Aggiornamento, parte libreria (slice 211a, D-214)», con il paragrafo sulla fiducia
  fra 211c e 211b.

## File toccati
`internal/aggiorna/aggiorna.go`, `scambio.go`, `stato.go`, `regole.go`, `sistema_linux.go`, `sistema_altri.go`,
`comune_test.go`, `regole_test.go`, `installa_linux_test.go`, `scambio_linux_test.go`, `stato_linux_test.go`,
`revisione_linux_test.go` (nuovi); `docs/SVILUPPO.md`. `internal/pacchetto` non è toccato.

## Test
- Prima parte: 23 funzioni, tutte rosse con le funzioni vuote e verdi dopo (copia buona con umask 077 e ordine degli
  fsync; file che cresce, si accorcia o cambia; FIFO e collegamento al posto di un file; scambio fra `Lstat` e
  apertura; collegamento fisico che cambia prima o dopo la copia; versione già presente; spazio al bordo; ENOSPC a
  metà; scambio con `current` assente, collegamento, cartella, file; 12 destinazioni fuori da `releases/`; 26 forme di
  stato illeggibile; massimo che non scende; tutte le combinazioni di canale e versione; orario con giorni chiusi,
  bordi, mezzanotte, ora legale del 29/03 e del 25/10/2026).
- Dopo la revisione: 19 test nuovi, 15 rossi prima (giro naturale della 211b senza calo del massimo,
  `RegistraScambio`, ammissione dentro `Installa` in sei forme, risultato fuori dai tetti, `MassimoInstallato`, fsync
  di `releases/` fallito, inode, `releases` collegamento, cartella sorgente scambiata, `PulisciTemporanee`, `current`
  che cambia all'ultimo, rinomina dello scambio fallita, stato senza permessi, ordine e permessi della scrittura dello
  stato); 4 nati verdi per uccidere mutazioni (più blocchi con scritture corte, scrittura vuota, fsync della radice
  nello scambio, minuti interi).
- `-race` verde; vet anche con GOOS=darwin.

## Per il manuale
Niente di visibile per ora. Con la 211c: l'aggiornamento parte solo fuori orario; una versione tolta con il ritorno
indietro non si reinstalla (serve una versione più nuova); un programma stabile non installa una beta.

## Revisione (sottoagente Opus, sola lettura)
- **ALTA (2, corrette):** `ScriviStato` poteva abbassare il massimo (il giro naturale della 211b lo riportava al
  valore vecchio); `Installa`, che girerà da root, non controllava l'ammissibilità e accettava un risultato costruito a
  mano.
- **MEDIA (4, corrette):** stato cancellato = massimo azzerato (ora pavimento da `releases/`); commento sbagliato sul
  chown; fsync di `releases/` fallito dopo la rinomina indistinguibile da un'installazione fallita (ora errore
  tipizzato); coda notturna nel giorno chiuso (confermata dal coordinatore).
- **BASSE (corrette):** `Frsize` e inode; pulizia delle temporanee; `releases` collegamento in `Scambia`; `current`
  cambiato all'ultimo (`RENAME_EXCHANGE`); messaggio per EACCES; ciclo a più blocchi mai provato; trabocco del totale.

## Mutazioni
- Implementatore: 11 nella prima parte (una sopravviveva: con versione uguale al massimo lo stato si riscriveva →
  controllo aggiunto); 24 dopo la revisione (le 10 del revisore e 14 sue), tutte uccise. Non distinguibili e annotate:
  `O_NOFOLLOW` (coperto da `os.SameFile`), `Bsize` invece di `Frsize` (di solito uguali sullo stesso file system).
- Capo-slice, ricontrollo: 2 valide (massimo del disco ignorato nella scrittura dello stato; `Ammissibile` ignorato in
  `Installa`): uccise; una terza non compilava.

## Check
`scripts/check` verde due volte (prima e dopo le correzioni). Niente banco (D-214: solo cartelle finte).
La prima CI (50219840746) è caduta su `TestInstallaScambioFraLstatEApertura/altro_file_uguale`: il test toglieva il
file e ne creava uno uguale; su ext4 (CI) l'inode appena liberato torna subito e `os.SameFile` dice «stesso file», su
btrfs (pc-fisso) no. Difetto del test, non del codice (contenuto e impronta si ricontrollano comunque nella copia):
ora il file vecchio si sposta fuori invece di toglierlo, così il suo inode resta occupato. Commit a parte.

## In lista
- Per la 211b: cosa fare dopo `ErrInstallataSenzaFsync` (un nuovo `Installa` della stessa versione si rifiuta per il
  massimo); chiamare `PulisciTemporanee` all'inizio; rifare `pacchetto.Verifica` e passare `programma` e `fileStato`.
- Un file qualsiasi con nome di versione in `releases/` alza il massimo (prudente: blocca anche se messo a mano).
- Se il sabato ha un orario diverso dagli altri giorni, `Regola` va estesa (fasce per giorno): con la risposta di
  Stefano.

## Misure dei sottoagenti
- Implementatore: Opus, circa 146k token e 9 minuti la prima parte, circa 190k token e 6 minuti le correzioni. LSP:
  una chiamata (riferimenti di `pacchetto.Risultato`), poi non usato.
- Revisore: Opus, circa 108k token, 3 minuti.
- Bozza del perimetro della 211 (sottoagente Plan, Opus): circa 98k token, 3 minuti.
