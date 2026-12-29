# 261 — Il manifest e la firma restano con la versione installata

- **Via:** coordinatore, 29/12/2026, perimetro approvato prima del codice. **Decisione:** D-256. **Rischio:** non alto (è il codice degli aggiornamenti).
- **Voce:** nessuna dell'inventario. **Banco:** non serve, il diff non tocca `serve`, pagine, rotte o database.
- **Modello:** Opus. Revisione: Codex, primo giro «non si unisce»: tre rilievi medi sulla posa (nomi strani, errore dell'elenco dei permessi ignorato) e due
  bassi sulle prove, tutti corretti. Secondo giro: «si unisce»,
  con due rilievi bassi: una frase qui, corretta, e una cartella sorgente chiamata «(», lasciata com'è (la posa si rifiuta, non sbaglia).

## Cosa cambia
- Prima: dopo un aggiornamento niente diceva con quale manifest era entrata la versione. Ora `manifest.json` e `manifest.json.minisig` stanno in `releases/<v>`.
- **Verifica** (`internal/pacchetto`): `Risultato` porta anche i byte di manifest e firma, gli stessi letti una volta sola e controllati.
- **Installazione** (`aggiorna.Installa`): li scrive nella temporanea dopo gli altri file, 0644, solo se il nome è libero, con fsync, prima della rinomina. Mai riletti
  dalla sorgente. Contati nello spazio e negli inode (+2). Un risultato senza quei byte è un errore. Se qualcosa cade, la temporanea si toglie come sempre.
- **Posa** (`deploy/posa.sh`): nei due confronti fra versioni quei due nomi non contano, neanche nei permessi, ma solo nella radice e solo se sono file normali.
  Si confrontano prima nomi e tipi della radice, poi `diff` voce per voce. Del `diff` conta solo l'uscita: niente testo da leggere, quindi lingua e nomi
  strani non contano, e un suo errore è un rifiuto.
- Un pacchetto che elenca uno dei due nomi nella radice si rifiutava già nella verifica (`motivoPercorso`): aggiunto alla prova il nome esatto della firma, che mancava.

## Chi guarda il contenuto di `releases/<v>`
Cercato in tutto il repo prima di scrivere. **Solo i due confronti di `posa.sh`** cambiano comportamento con due file in più. Gli altri:
- `MassimoInstallato`, `PotaVersioni`, `VersioniInstallate`, `PulisciTemporanee`: guardano solo i nomi in `releases/`. `TogliVersione` rinomina e toglie tutta la cartella.
- `Scambia`, l'aiutante (ripresa, ritorno, torna-indietro) e `gestrip torna-indietro`: guardano solo che la cartella ci sia, e il programma in `bin/gestrip`.
- Pagina Aggiornamenti: nomi delle versioni; lo spazio che conta è quello della cartella dei dati, non di `releases/`. La pulizia dei resti lavora solo sui dati.
- `prenotazione.ImprontaManifest` legge il manifest del pacchetto **scaricato**, non di quello installato.
- Prove dell'aiutante con systemd e `deploy/demo/`: nessuna guarda l'elenco dei file di una versione.
- `tools/pacchetto` rifiuta una cartella preparata che ha già uno dei due nomi nella radice: una versione installata non si può ridare così com'è per farne un
  pacchetto. È giusto, e il messaggio lo dice.

## Limiti
- Le versioni già installate restano senza i due file.
- Il primo aggiornamento verso la 261 non li conserva: lo installa l'aiutante della versione di prima. Da quello dopo sì.
- Nessuno li pretende e nessuno li legge: controllare una versione installata è un'altra slice.
- **Per chi farà quella slice:** la posa copia la sorgente com'è, manifest compreso, senza verificarlo. La sola presenza dei due file non prova che la versione sia
  stata verificata: vanno ricontrollate la firma e le impronte.
- La posa con una versione già uguale non aggiunge e non aggiorna i due file: resta quello che c'è.

## File toccati
`internal/pacchetto/pacchetto.go`, `internal/aggiorna/aggiorna.go`, `deploy/posa.sh`, `deploy/README.md`, `docs/SVILUPPO.md`. Prove: `conserva_linux_test.go` in
`internal/aggiorna`, `posa_manifest_linux_test.go` in `cmd/gestrip`, e ritocchi a quelle che c'erano (spazio e inode, verifica, costanti della posa).

## Prove e mutazioni
- Installazione: byte identici a quelli verificati e 0644 anche con umask stretta; sorgente cambiata, sparita o diventata una FIFO dopo la verifica; scrittura e fsync
  che falliscono su ognuno dei due; nome già preso; risultato senza byte; spazio e inode giusti al limite e uno in meno.
- Cinque versioni con i due file: scambio, ritorno, potatura e rimozione come le altre.
- Posa, ognuno nei due confronti: due file mancanti, in più o diversi → uguale; stesso nome in una sottocartella, un altro file, un file in più, un nome con spazi e
  a capo, un file diventato cartella, un collegamento a un file uguale, un nome non UTF-8, `diff` o l'elenco della radice in errore → rifiuto. In ogni caso la versione installata non cambia.
  Permessi diversi in una sottocartella, o l'elenco dei permessi in errore: rifiuto nel solo confronto che li guarda (`releases/<v>` già presente).
- Mutazioni: 38, uccise 37, più 3 sulle correzioni della revisione, tutte uccise. Resta viva una, equivalente: togliere `O_NOFOLLOW` alla creazione dei due file, perché con `O_EXCL` un collegamento non si segue mai.
  Al primo giro ne passavano altre tre della posa (permessi e collegamenti più in basso): aggiunti i casi che mancavano. Tolto un controllo che non serviva.
- Passate, solo mirate (sulla macchina girava un banco): installazione e potatura in `internal/aggiorna`; percorsi e pacchetto buono in `internal/pacchetto`; giro
  dell'aiutante, guasti, blackout e ritorno in `internal/scambio`; posa, aggiornamento e ritorno riusciti in `cmd/gestrip`. `go vet`, `staticcheck` ed `errcheck` puliti
  su `internal/pacchetto`, `internal/aggiorna` e `cmd/gestrip`; `shellcheck` su tutti gli script.
- `tools/pacchetto` verde, con i temporanei fuori dalla cartella del repo.
- Su `cbb039f`: `scripts/check` a 0 (suite intere comprese); `go test -race` verde su `internal/aggiorna` e `internal/pacchetto`; CI di prova verde
  (52457391027), con l'aiutante, la versione in crash e la ripresa dopo un blackout su systemd vero. Codice riletto dal coordinatore, prove escluse.

## Per il manuale
Niente: il titolare non vede niente.
