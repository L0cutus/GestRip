# 222 — Disco in comune: spazio libero, lucchetto della cartella e rinomina in un posto solo (D-219)

- **Via:** via del 19/12/2026 dell'Orchestratore (tetto 5), 4ª slice del giro. È una pulizia in lista dalla 202,
  autorizzata dal coordinatore, che ha approvato il perimetro prima del codice.
- **Decisione:** **D-219** (coordinatore, 19/12/2026).
  - Nome del pacchetto: `internal/disco`.
  - In questa slice solo il **primo taglio**, senza cambi di comportamento; unica eccezione approvata, il ripiego su
    `f_bsize` aggiunto allo spazio di `aggiorna`.
  - Il secondo taglio diventa la **222b**: ripiego link+unlink in comune, deriva (c) di `modelli`, mutazione S30.
  - `tools/pacchetto` resta com'è.
  - **Niente banco**, a condizione che la ricevuta riporti le impronte md5 dei file non toccati e le build darwin,
    windows e freebsd.
- **Voci:** nessuna cambia stato.
- **Modelli:** tutto Opus. Bozza del perimetro, implementatore e revisore sono sottoagenti; check, confronto md5 e
  ricontrollo delle mutazioni li fa il capo-slice.

## Cosa cambia
- **`internal/disco`** (nuovo) contiene:
  - **`SpazioLibero(dir)`**: Bavail × Frsize, con `f_bsize` se Frsize è 0.
  - **`Spazio(dir)`**: byte calcolati come sopra, più gli inode liberi; con `Files == 0` (btrfs) non c'è tetto.
  - **`BloccaCartella(p)`**: apre con `O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC` e prende `LOCK_EX|LOCK_NB`; chiude il file se
    non riesce. Gli errori:
    - occupata → `ErrOccupata`;
    - errore di apertura → `*os.PathError` così com'è;
    - altro errore del lucchetto → `ErrLucchetto`, con lo stesso testo dell'errore di sistema.
  - **`RinominaSenzaSovrascrivere(da, a)`**: `renameat2` con `RENAME_NOREPLACE`, senza ripiego, errore
    `*os.LinkError`.
  - `disco_altri.go` rifiuta tutto, ma fuori da Linux non lo chiama nessun pacchetto: i `sistema_altri.go` non sono
    toccati.
- **Involucri di una riga** nei `sistema_linux.go`, che tengono nomi, agganci dei test e sentinel di ogni pacchetto:
  - `spazioLiberoDi` di backup, importer e modelli;
  - `spazioDisponibile` di aggiorna, che ora ha anche il ripiego su `f_bsize`;
  - `bloccaCartella` di backup e modelli. Il backup traduce in `ErrDestinazioneOccupata` e mette il suo prefisso
    «backup: lucchetto della destinazione» solo agli errori `ErrLucchetto`; ora decide con `errors.Is`, non più con
    `errors.As(*os.PathError)`. Modelli traduce in `ErrOccupata`. Testi uguali a prima in ogni ramo;
  - la rinomina di importer;
  - la rinomina di aggiorna, che toglie `*os.LinkError` e restituisce l'errno nudo come prima. Il ramo
    ENOTEMPTY→EEXIST resta, scritto come solo difensivo: con `NOREPLACE` non si raggiunge.
- `internal/importer/sorgente.go`: commento corretto (diceva «Bavail × Bsize»).
- `internal/aggiorna/stato.go`: la variabile locale `disco` diventa `suDisco`, per non coprire il pacchetto. Cambia
  solo il nome.
- **Restano fuori:**
  - il ripiego link+unlink del backup e la rinomina di `modelli` (222b);
  - `tools/pacchetto` (D-219);
  - tutti i `sistema_altri.go`;
  - le 9 copie di `sincronizzaCartella`;
  - `bloccaFile` e gli altri lucchetti su file;
  - `tools/banco`.
- `docs/SVILUPPO.md`: sezione «Disco in comune (slice 222, D-219)» e frase dello spazio di aggiorna corretta.

## Prove che il comportamento non cambia
- **Nessun `_test.go` esistente è modificato:** `git diff --stat -- '*_test.go'` è vuoto. I test nuovi stanno tutti in
  file nuovi.
- **Impronte md5** di tutti i 971 file `.go` tracciati, prese prima del lavoro e riconfrontate dopo: **965 identici**.
  Cambiati solo i 6 file previsti (md5 di prima):
  - `806e90ee1e630d891679af987a98061a` `internal/aggiorna/sistema_linux.go`
  - `8921229c5195578d08df3802753ca1fc` `internal/aggiorna/stato.go` (solo il nome della variabile)
  - `92125a31c0bb5ddf865618e4416767e7` `internal/backup/sistema_linux.go`
  - `60b8cc0c763f86346a550178281765d7` `internal/importer/sistema_linux.go`
  - `ae03b55cf5a98a0653cf56e9aad21059` `internal/importer/sorgente.go` (solo il commento)
  - `f3ec9ed370ad08589774eddb522f03a2` `internal/modelli/sistema_linux.go`

  Nuovi: `internal/disco/{disco.go, disco_linux.go, disco_altri.go, disco_linux_test.go}`,
  `internal/aggiorna/rinomina_disco_linux_test.go`, `internal/backup/lucchetto_disco_linux_test.go`.
- **Test dei pacchetti toccati:**
  - con `-race`: disco, backup, importer, modelli, aggiorna, scambio e clock tutti verdi;
  - `cmd/gestrip` senza `-race` verde. Con `-race` tre test del binario statico cadono, uguali al HEAD, perché
    `-race` rende il binario dinamico.
- **Build fuori da Linux** (`CGO_ENABLED=0 -trimpath -tags nodynamic`):
  - **darwin e freebsd**: `go build` e `go vet` di disco, backup, importer, modelli, aggiorna, scambio e `cmd/gestrip`
    verdi;
  - **windows**: verdi disco, backup, importer e modelli. aggiorna, scambio e `cmd/gestrip` cadono su
    `internal/pacchetto` (`syscall.O_NOFOLLOW`), **uguali al HEAD**.
  - `go build ./...` cade per tutti e tre già al HEAD, con gli stessi pacchetti (tools/pacchetto, tools/banco,
    internal/pacchetto): non c'entra con la 222.
- `scripts/check` verde due volte (prima e dopo le correzioni della revisione).

## Test nuovi
- **In `disco`**, tutti rossi con le funzioni vuote:
  - byte con Frsize e con Bsize (statfs finto);
  - inode liberi;
  - spazio sulla cartella vera, con confronto esatto di byte e inode con lo statfs letto nel test;
  - percorso inesistente;
  - lucchetto preso due volte → `ErrOccupata`, con tempo massimo, nessun descrittore lasciato aperto e lucchetto
    ripreso dopo la chiusura;
  - collegamento simbolico e file normale → ENOTDIR;
  - rinomina su file e su cartella vuota esistenti → `fs.ErrExist`, e rinomina riuscita;
  - `ErrLucchetto` per un errore del flock iniettato (ENOLCK), mentre l'apertura dà `*os.PathError`.
- **In aggiorna:** `rinominaNoReplace` restituisce esattamente `unix.EEXIST` e `unix.ENOENT`.
- **Nel backup:** occupata → `ErrDestinazioneOccupata`; l'apertura non prende il prefisso.

## Per il manuale
Niente.

## Revisione (sottoagente Opus, sola lettura)
Ha confrontato riga per riga con `git show HEAD`: nessun cambio di comportamento oltre al ripiego voluto. Niente
ALTA.
- **MEDIA, corrette:**
  - il patto implicito `errors.As(*os.PathError)` del backup, ora `ErrLucchetto` con `errors.Is`;
  - il ramo ENOTEMPTY irraggiungibile, ora scritto come difensivo;
  - lo sbucciamento di `*os.LinkError` in aggiorna, che non era provato: ora c'è un test.
- **BASSE, corrette:** O_DIRECTORY non provato; `Spazio` controllato solo con `!= 0`; la variabile locale che copriva
  il pacchetto.

## Mutazioni
- **Implementatore:** 13 uccise (Frsize→Bsize, ripiego tolto, `LOCK_NB`, `O_NOFOLLOW`, `O_DIRECTORY`, chiusura,
  EWOULDBLOCK, `RENAME_NOREPLACE`→0, sbucciamento in aggiorna, `ErrOccupata` nel backup, `Spazio` con `Ffree` diretto,
  `ErrLucchetto` non avvolto, sentinel tolto da `Unwrap`). La mutazione su `Ffree` muore solo perché la cartella
  temporanea sta su un file system senza tetto di inode; su uno con il tetto sarebbe equivalente.
- **Sopravvivono, annotate:**
  - il ramo ENOTEMPTY in aggiorna, irraggiungibile con `NOREPLACE`;
  - `case errors.Is(err, disco.ErrLucchetto)` tolto nel backup. Un errore vero del flock diverso da «occupata» non si
    provoca, e il backup non vede l'aggancio di `disco`: il prefisso «backup: lucchetto della destinazione» resta senza
    test.
- **Capo-slice, ricontrollo:** 3 su 3 uccise (Frsize→Bsize, Bavail→Bfree, `LOCK_EX`→`LOCK_SH`).

## In lista
- **222b** (5ª di oggi, con il perimetro prima del codice): `disco.RinominaConRipiego` con gli agganci dentro `disco`,
  usata da backup e modelli; si spostano i test della nota 6c, si chiudono la deriva (c) di modelli e la S30. In
  ricevuta vanno elencati i messaggi d'errore che cambiano.
- Le 9 copie di `sincronizzaCartella`: un taglio a parte, se si vuole.
- `internal/pacchetto` non compila per windows (`syscall.O_NOFOLLOW`), già al HEAD: in lista, non urgente (il
  programma è solo Linux).

## Misure dei sottoagenti
- **Bozza del perimetro** (Plan, Opus): circa 71k token, 2 minuti.
- **Implementatore** (Opus): circa 103k token e 25 minuti, quasi tutti per i test con `-race`; poi circa 122k token
  e 8 minuti per le correzioni. LSP: 1 chiamata (`findReferences` su `disco.BloccaCartella`, indice non aggiornato;
  chiamanti trovati con grep).
- **Revisore** (Opus): circa 70k token, 1 minuto.
