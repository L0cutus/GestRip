# 208 — Versione e firma dei pacchetti (T5.3, D-209)

Slice del giro del 17/12/2026 (5ª di 5, via dell'Orchestratore autorizzato da Stefano). Rischio **alto**. Piano
`piano-T5.1-T5.3-bozza.md`, riga 208; D-200 (libreria `aead.dev/minisign`), D-201 (la chiave vera la crea Stefano e
non sta mai su disco); perimetro approvato dal coordinatore prima del codice (D-209, con le risposte ai tre dubbi).

## Cosa cambia

- **Versione del programma** (`internal/versione`): scritta al build con `-ldflags -X …/internal/versione.Versione=…`;
  senza vale «sviluppo». Formato `MAJOR.MINOR.PATCH` con un facoltativo `-beta.N` (N ≥ 1), lettura stretta (niente «v»,
  zeri iniziali, spazi, altri suffissi), confronto alla semver (1.2.0-beta.3 < 1.2.0, beta.2 < beta.10). Comando
  `gestrip versione`.
- **Pacchetto firmato** (`internal/pacchetto`): cartella con `manifest.json`, `manifest.json.minisig` e i file elencati
  (`percorso`, `dimensione`, `sha256`, `eseguibile`; in testa `formato`, `versione`, `canale`, `creato`; tutti i campi
  obbligatori, campi sconosciuti rifiutati). La verifica restituisce il manifest e l'elenco dei file con le impronte
  firmate, per la 211.
- **Ordine dei controlli, rigido:** (1) chiavi non vuote, programma non «sviluppo», versione del programma valida; (2)
  lettura del solo manifest e della firma, con limiti; firma; (3) JSON stretto dagli stessi byte firmati; (4) commento
  fidato; (5) versione e canale; (6) tetti; (7) inventario esatto della cartella; (8) per ogni file dimensione, poi
  SHA-256. **Nessun file del pacchetto si apre prima che la firma sia buona:** un test registra ogni accesso e
  confronta la sequenza esatta.
- **Firma:** solo **Ed25519 prehashed** (minisign), key id uguale a una chiave fidata (si provano tutte quelle con lo
  stesso id), forma canonica byte per byte, commento fidato **esattamente** «gestrip <versione> <canale>» come nel
  manifest. Si rifiutano la firma legacy (non prehashed) e **SLH-DSA**: in `aead.dev/minisign` v0.4.0 `GenerateKey` crea
  chiavi SLH-DSA (il «minisign 2.0» post-quantistico), ma la D-209 vuole solo Ed25519 prehashed, il formato maturo e
  compatibile con il minisign classico. Con minisign 2.0 la chiave vera va quindi creata Ed25519 (`-E`): il comando
  esatto della procedura (209) va **provato sul programma vero con una chiave finta** prima di scriverlo (coordinatore).
- **Chiavi fidate nel programma: oggi nessuna.** Ogni pacchetto si rifiuta con «nessuna chiave di firma nel programma:
  aggiornamenti disattivati» finché la parte pubblica della chiave vera di Stefano non entra con una slice futura. La
  variabile non è esportata; la funzione di produzione (`VerificaConChiaviDelProgramma`) passa una copia; `Verifica`
  con le chiavi come parametro è solo per i test, che usano una **chiave FINTA generata in memoria** a ogni corsa.
  Nessuna chiave privata nel repo.
- **Mai una versione più vecchia:** si accetta solo una versione strettamente maggiore di quella del programma; la
  stessa versione si rifiuta («il programma è già questa versione»); dalla beta alla stabile della stessa versione sì,
  dalla stabile alla beta no.
- **Tetti** (costanti con nome): manifest 1 MiB, firma 16 KiB, **5000 file** (10 000 non entrano in 1 MiB di JSON),
  4 GiB per file, 16 GiB in tutto, percorso 1024 byte, nome 255 byte.
- **Percorsi:** relativi e puliti, solo lettere e cifre ASCII, `.`, `-`, `_` e `/` fra i nomi; nessun nome che comincia
  con `.` o `-`; niente doppioni, collisioni di maiuscole (anche fra cartelle), un percorso che è file e cartella di un
  altro, `manifest.json`/`manifest.json.minisig` come file o cartelle in qualsiasi forma di maiuscole.
- **Inventario esatto:** file in più o in meno, cartelle vuote in più, collegamenti simbolici, FIFO e file non regolari
  rifiutano il pacchetto; la cartella data non può essere un collegamento (anche scritta con la barra finale); fra
  `Lstat` e apertura `O_NOFOLLOW|O_NONBLOCK` e `SameFile` (un file scambiato durante la verifica si rifiuta).
- **Comando** `gestrip verifica-pacchetto CARTELLA`: verifica con le chiavi del programma, stampa versione, canale e
  numero di file; non scrive niente. Uscite: 0 buono, 1 rifiutato («gestrip: pacchetto rifiutato: …») o altro errore
  (messaggio suo), 2 uso sbagliato. **Oggi risponde sempre 1**, perché le chiavi sono vuote.
- `aead.dev/minisign` v0.4.0 in `go.mod` (MIT, Andreas Auernhammer), in `tools/notices/elenco.go` e in
  `THIRD_PARTY_NOTICES` rigenerato; nessun'altra dipendenza nuova (usa `x/crypto`, già presente). govulncheck: 0
  vulnerabilità nel codice chiamato.

## Per il manuale

- `gestrip versione` dice la versione del programma.
- `gestrip verifica-pacchetto CARTELLA` controlla un pacchetto di aggiornamento senza installarlo: firma, versione e
  file; dice «pacchetto rifiutato» con il motivo, oppure versione, canale e numero di file.
- Un pacchetto con una versione uguale o più vecchia di quella installata si rifiuta sempre.
- Oggi tutti i pacchetti si rifiutano: la chiave di firma non è ancora nel programma.

## File (niente `serve`, pagine, rotte, template, JS/CSS; niente banco docker)

`internal/versione/versione.go` e `_test.go`, `internal/pacchetto/pacchetto.go` e `_test.go`,
`cmd/gestrip/pacchetto.go`, `pacchetto_test.go`, `pacchetto_linux_test.go` (nuovi); `cmd/gestrip/main.go` (comandi
`versione` e `verifica-pacchetto`), `docs/SVILUPPO.md` (sezione «Versione e firma dei pacchetti»), `go.mod`, `go.sum`,
`tools/notices/elenco.go`, `THIRD_PARTY_NOTICES`.

## Revisione (due sottoagenti Opus, sola lettura, fuochi diversi)

Nessuna ALTA. Firma e ordine: 1 MEDIA (programma «sviluppo» e versione non valida controllati al passo 5 invece che al
primo), 6 BASSE. File system: 3 MEDIE (cartella-collegamento accettata con la barra finale e corsa fra `Lstat` e
`OpenRoot`; cartelle con il nome del manifest a meno di maiuscole; difese fra `Lstat` e apertura senza test), 8 BASSE
(percorsi non accorciati nei messaggi, versione e canale non puliti nel messaggio del commento, uscita del comando per
una stampa fallita, file che si accorcia senza test, campi mancanti accettati, chiavi fidate esportate, chiavi con lo
stesso id, documentazione dei messaggi incompleta). Tutte corrette con test nati rossi o provati con una mutazione.

## Mutazioni (sottoagente Opus, `go test` dei soli pacchetti toccati, copie `.go.orig`)

- **111 uccise su 139 che compilano** (144 provate, 5 rifatte perché non compilavano); **ordine dei controlli 18/21**;
  firma 13/15, versioni 15/18, chiavi 2/3, percorsi e inventario 26/37, tetti 14/20, campi, messaggi e uscite 23/29.
  Codice identico alla fine (sha256 del diff controllato).
- 16 buchi dei test (nessun difetto del codice), chiusi con test nuovi ognuno provato rosso con la sua mutazione: JSON
  prima della firma, dimensione prima dell'impronta, data prima del formato, algoritmo della chiave, «1.2.0-1» come beta,
  maiuscole nella stessa cartella, `manifest.json` in una sottocartella, errori della scansione, cartella scambiata dopo
  `OpenRoot`, lettura del manifest oltre il limite, impronta diversa solo nell'ultima cifra, pulizia e taglio di versione
  e canale nei messaggi, «non riesco a leggere» come rifiuto, copia delle chiavi.
- Equivalenti: F14, V12, V15, P27, P29, T13, T20 (un altro controllo copre lo stesso caso); X6, X11 (versione del
  programma nel comando) e la copia delle chiavi diventano osservabili solo con una chiave fidata nel programma.

## In lista (non fatto qui)

- **211:** chi installa deve **ricontrollare le impronte sulla copia che installa davvero**, senza una finestra fra la
  verifica e l'installazione in cui i file possono cambiare (la verifica restituisce già l'elenco firmato). Qui non si
  rifiutano collegamenti fisici, punti di montaggio, cartelle o file scrivibili da altri, proprietari: li copre il
  ricontrollo della 211. `eseguibile` è firmato ma non si confronta con i permessi su disco (211). Il «massimo mai
  installato» contro chi rimette un binario vecchio sta nel giornale (211).
- **211/213:** un programma stabile accetta un pacchetto `1.3.0-beta.1` più nuovo: il passaggio di canale è della 213, la
  211 non deve installare una beta su una macchina stabile.
- **209:** comando per creare la chiave vera provato sul programma vero con una chiave finta (Ed25519, prehashed).
- `manifest.json` e `manifest.json.minisig` sono nomi riservati solo nella radice: un `bin/manifest.json` elencato nel
  manifest è accettato (il test fissa il comportamento di oggi); da decidere se riservarli a ogni livello.
- La corsa fra `Lstat` e `OpenRoot` sulla cartella è coperta dal confronto `SameFile` dopo l'apertura, e ora ha un test
  con un aggancio fra le due chiamate.

## Misure

- Implementatore (Opus): circa 85 minuti in due passaggi (codice; 12 correzioni della revisione), circa 240k token. LSP
  non usato (grep e `go doc`).
- Revisori (Opus): circa 3 minuti ciascuno, circa 117k e 91k token.
