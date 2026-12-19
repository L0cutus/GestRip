# 222b — Rinomina con ripiego in comune per backup e modelli (D-219)

- **Via:** via del 19/12/2026 dell'Orchestratore (tetto 5). È la 5ª e ultima slice del giro. Il coordinatore ha approvato il perimetro breve prima del codice.
- **Decisione:** **D-219** (coordinatore, 19/12/2026). È il secondo taglio della pulizia della 222 e chiude due cose:
  - la deriva (c) di `modelli`: SVILUPPO diceva «ripiego come il backup» e non era vero;
  - la mutazione S30 della 202, che sopravviveva.

  Il coordinatore ha deciso anche questi punti:
  - con un unlink fallito resta un errore come oggi, con un testo più chiaro, e il comportamento non cambia;
  - in ricevuta vanno elencati i messaggi che cambiano;
  - niente banco;
  - la build windows che cade su `internal/pacchetto` resta in lista, perché il mini PC è Linux.
- **Voci:** nessuna cambia stato.
- **Modelli:** tutto Opus. Implementatore e revisore sono sottoagenti; check, confronto md5 e ricontrollo delle mutazioni li fa il capo-slice.

## Cosa cambia
- **`disco.RinominaConRipiego(da, a, Chiamate)`**, dove `Chiamate` contiene le chiamate di sistema `Renameat2` e `Linkat` passate da chi chiama. Fa così:
  1. prova `renameat2` con NOREPLACE;
  2. se l'errore non è EINVAL né ENOSYS, restituisce `*os.LinkError` «rename» e non prova il link;
  3. se l'errore è EINVAL o ENOSYS (FUSE, CIFS, 9p) fa `linkat`, poi `os.Remove(da)`;
  4. se il link dà EEXIST, restituisce `*os.LinkError` «link» (`fs.ErrExist`);
  5. se il link dà un altro errore, restituisce `ErrRinominaNonSupportata`, con le due cause nel tipo `*ErroreRinominaNonSupportata`;
  6. se la rimozione del nome vecchio fallisce, restituisce `ErrNomeVecchioRimasto` (`*ErroreNomeVecchioRimasto`).

  Fuori da Linux rifiuta, come la 222.
- **Backup:** `rinominaSenzaSovrascrivere` diventa un involucro che passa le **sue** variabili `renameat2` e `linkat`, cioè quelle dei test della nota 6c. Traduce gli errori con testi **identici a prima** in ogni ramo. Nessun test esistente cambia.
- **Modelli:** l'involucro passa le variabili nuove `renameat2` e `linkat`, così i test possono iniettare gli errori. Ora fa davvero «come il backup», con due differenze motivate:
  - traduce in `ErrRinominaNonSupportata` (sentinel nuovo in `scarica.go`) **solo** se la causa del link è EPERM (vfat, exFAT), EOPNOTSUPP o ENOSYS (FUSE, CIFS); ogni altro errore del link torna `*os.LinkError` «link» come prima;
  - ripete `linkat` su EINTR, come faceva `os.Link`; il backup non ripete, come già prima.
- `docs/SVILUPPO.md`: sezione della 222 aggiornata con il secondo taglio fatto; la frase sui modelli ora rimanda a `disco.RinominaConRipiego`.

## Messaggi d'errore che cambiano
Solo in `modelli`, e solo su un file system senza `renameat2` con NOREPLACE:

| Caso | Prima | Dopo |
|---|---|---|
| Link non supportato (EPERM, EOPNOTSUPP, ENOSYS) | `link <da> <a>: <errno>` (`*os.LinkError` di `os.Link`) | «modelli: il file system della cartella dei modelli non sa rinominare un file senza rischiare di sovrascriverne un altro (renameat2 RENAME_NOREPLACE e link non supportati, per esempio una condivisione di rete o un file system FUSE): sposta la cartella dei modelli su un disco locale (renameat2: <errno>; link: <errno>)», con `errors.Is(err, modelli.ErrRinominaNonSupportata)` |
| Link fatto, ma il nome vecchio non si toglie | `remove <da>: <errno>` (`*os.PathError`) | «modelli: modello pubblicato con un collegamento, ma <nome>.parziale non si toglie: remove <da>: <errno>»; **resta un errore, come prima** |
| Link EEXIST | invariato | `*os.LinkError` «link», `fs.ErrExist`, poi `ErrFinaleDiverso` in `scarica.go` |
| Link con ENOSPC, EDQUOT, EROFS, EACCES, ENOENT, EIO | invariato | `*os.LinkError` «link», come prima |

Nel backup **non cambia nessun messaggio**.

## Prove che il resto non cambia
- **Nessun `_test.go` esistente modificato:** `git diff --stat -- '*_test.go'` è vuoto. I test nuovi sono in tre file nuovi.
- **Impronte md5** di tutti i 977 file `.go` tracciati, prese prima del lavoro: **971 identici**. Cambiati solo i 6 file previsti; questi sono i loro md5 di prima:
  - `e22570c9b789cab8a67ecf9b86f58353` `internal/backup/sistema_linux.go`
  - `404822dad09c95e1eb1299397cc1c683` `internal/disco/disco.go`
  - `1f2c7ba93389f67b58f126c0207009f4` `internal/disco/disco_altri.go`
  - `8abd8034df099e2b6e1867b2dd005b2f` `internal/disco/disco_linux.go`
  - `f485aa1bb43da5e549d79340c709e55d` `internal/modelli/scarica.go` (solo il sentinel nuovo)
  - `786c6fed43936a6dc4a76df5e563bb1a` `internal/modelli/sistema_linux.go`
- File nuovi:
  - `internal/disco/rinomina_linux_test.go`
  - `internal/backup/rinomina_disco_linux_test.go`
  - `internal/modelli/rinomina_ripiego_linux_test.go`
- **Test con `-race`:** disco, backup, modelli, importer e aggiorna verdi. `cmd/gestrip` senza race è verde.
- **Build e vet** di disco, backup e modelli verdi per darwin, freebsd e windows. Per windows `internal/aggiorna` e `internal/scambio` cadono su `internal/pacchetto` (`syscall.O_NOFOLLOW` in `pacchetto.go:643`): il problema **c'era già dalla 208**, uguale al HEAD, e resta in lista perché il mini PC è Linux.
- `scripts/check` verde due volte, prima e dopo le correzioni della revisione.

## Test nuovi
I test di disco e di modelli erano rossi prima del codice (il pacchetto non compilava senza i simboli nuovi).
- **disco:**
  - renameat2 riuscito, con chiamate finte e vere;
  - EACCES, EEXIST, EXDEV, EPERM: `*os.LinkError` «rename», senza mai chiamare linkat;
  - EINVAL ed ENOSYS: link fatto e nome vecchio tolto;
  - link EEXIST;
  - EPERM ed EOPNOTSUPP: sentinel con le due cause;
  - cartella 0500: `ErrNomeVecchioRimasto`;
  - testi esatti dei due `Error()`;
  - `da` collegamento simbolico: si collega il collegamento, non il bersaglio.
- **modelli:**
  - `Scarica` con EINVAL ed ENOSYS pubblica: la **S30** ora è uccisa;
  - link EPERM: sentinel, testo esatto, `.parziale` che resta;
  - ENOSPC, EDQUOT, EROFS, EACCES, ENOENT, EIO restano `*os.LinkError`;
  - EINTR ripetuto;
  - EEXIST;
  - `.parziale` rimasto;
  - da capo a fondo, `Scarica` con ENOSYS e un file comparso: `ErrFinaleDiverso`.
- **backup:** testi esatti dei due rami tradotti e `.pending` rimasto. Prima la traduzione dell'unlink non la copriva nessun test.

## Per il manuale
Niente.

## Revisione (sottoagente Opus, sola lettura)
Il backup risulta identico a HEAD in ogni ramo. Niente ALTA.
- **MEDIA, corretta:** modelli traduceva in «file system non supportato» ogni errore del link, anche disco pieno o sola lettura. Era oltre il perimetro e SVILUPPO lo diceva in modo falso. Ora traduce solo EPERM, EOPNOTSUPP ed ENOSYS.
- **BASSE, corrette:**
  - EINTR non ripetuto in modelli;
  - `ChiamateDiSistema` esportata senza uso (tolta);
  - testi di `Error()` senza test;
  - manca la prova da capo a fondo con EEXIST;
  - flag di `linkat` senza test (`AT_SYMLINK_FOLLOW`).
- **Accettata:** la traduzione via `errors.As` sui tipi esportati di disco. I test sui testi esatti, in backup e in modelli, la coprono.

## Mutazioni
- **Implementatore:** 10 nel primo giro e 6 dopo la revisione, tutte uccise. Le 9 di prima sono state rifatte sul codice finale e sono uccise anche quelle.
  - Tra le mutazioni: ENOSYS tolto, `os.Remove` tolto, EEXIST non riconosciuto, linkat per ogni errore, S30, traduzioni tolte in modelli e backup, classificazione tolta, EINTR, `AT_SYMLINK_FOLLOW`, testi di `Error()`.
  - EEXIST non riconosciuto ora la uccide solo il test di disco; in modelli è equivalente.
- **Capo-slice, ricontrollo:** 3 su 3 uccise. Le mutazioni erano: EOPNOTSUPP tolto dalla classificazione, classificazione sempre vera, ripiego solo su EINVAL senza ENOSYS.

## Check
`scripts/check` verde. Niente banco (D-219).

## In lista
- `internal/pacchetto` non compila per windows (`syscall.O_NOFOLLOW`) dalla 208: non urgente, perché il mini PC è Linux.
- Le 9 copie di `sincronizzaCartella`: un taglio a parte, se si vuole.
- Il prefisso «backup: lucchetto della destinazione» per un errore del flock diverso da «occupata» resta senza test (vedi 222).

## Misure dei sottoagenti
- **Implementatore** (Opus): circa 111k token e 15 minuti, più circa 131k token e 8 minuti per le correzioni. LSP non usato.
- **Revisore** (Opus): circa 74k token, 1 minuto.
- Il perimetro l'ha scritto il capo-slice, senza sottoagente.
