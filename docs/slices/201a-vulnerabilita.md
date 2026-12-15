# 201a — Vulnerabilità: Go 1.27.5 e golang.org/x/crypto 0.56.0

- **Via:** **C-56** dell'Orchestratore. Parole di Stefano: «ok fai la slice per le vulnerabilità di GestRip» (15/12/2026
  alle 07:57). Il capo-slice l'ha controllato nel registro: stato «sì», impronta main `80d7906`. Il via è arrivato dal
  coordinatore il 15/12.
- **Perché:** il job `vulnerabilita` della CI (slice 200, D-205) trovava 9 vulnerabilità nel codice chiamato:
  - libreria standard di go1.27.3: GO-2026-7052, 7051, 7049, 7039, 7038, 7037, 6859, corrette in 1.27.4 e 1.27.5;
  - golang.org/x/crypto v0.55.0: GO-2026-6355, 6354, corrette in v0.56.0.
- **Numero:** 201 non era usato da nessun piano. Su indicazione del coordinatore è «201a».
- **Voci:** nessuna voce cambia stato. **Nessuna D nuova.**
- **Modelli:** lavoro fatto dal capo-slice (Opus) senza sottoagenti: sono due righe di `go.mod` e i documenti.

## Cosa cambia
- **`go.mod`:**
  - `toolchain go1.27.3` diventa `toolchain go1.27.5`;
  - `golang.org/x/crypto v0.55.0` diventa `v0.56.0`.

  `go mod tidy` cambia solo le due righe di x/crypto in `go.sum`. Nessun altro modulo si sposta.
- **Go 1.27.5:** lo scarica Go stesso con `GOTOOLCHAIN=auto`, partendo dal Go 1.27.3 di `~/sdk`. Finisce nella cache dei
  moduli dell'utente ed è verificato sul checksum database. Niente sudo e niente installazioni di sistema. Anche
  `scripts/check`, che parte da `~/sdk/go1.27.3/bin/go`, passa da solo alla 1.27.5 (`go version` → go1.27.5).
- **CI:** non toccata. Legge `go-version-file: go.mod`, quindi usa la 1.27.5 da sola. Il job `vulnerabilita` resta con
  `continue-on-error`. Renderlo bloccante è una decisione a parte, che il coordinatore chiede a Stefano. Adesso il job
  sarebbe verde (sotto).
- **Immagine del banco:** non toccata. Il banco usa il binario Go costruito sull'host, ora con go1.27.5.
- **Documenti:** il riferimento a 1.27.3 è aggiornato in `README.md`, `docs/SVILUPPO.md` (tabella degli strumenti),
  `docs/PIANO.md` (passo 0) e `docs/prova-dati-veri.md` (commento sopra il build). Le ricevute vecchie restano come sono.

## govulncheck (v1.11.0, in locale, come il job della CI)
- **Uscita 0.**
  - Codice chiamato: **0 vulnerabilità**.
  - Pacchetti importati: 0.
- **Ne resta 1 solo a livello di modulo:** **GO-2026-5932**. Riguarda `golang.org/x/crypto/openpgp`, un pacchetto
  dichiarato non mantenuto e insicuro per come è fatto. GestRip non lo importa. La correzione c'è solo in una versione di
  sviluppo di x/crypto, successiva alla v0.58.0. Non serve inseguirla, perché il pacchetto non entra nel binario.

## Prova della copia SFTP (x/crypto/ssh)
- **Prova sul banco con l'SFTP finto della 196.** Ho lanciato `banco manuale` con le sole 4 schermate della copia remota
  (`11-copia-remota*.png`), in una cartella temporanea e non nel manuale. Il programma:
  1. crea la chiave del PC;
  2. legge l'impronta del server con un collegamento SSH vero a `sftp.esempio.invalid`;
  3. salva la configurazione con «Prova collegamento e salva».

  Le 4 PNG sono **identiche al byte** a quelle del manuale, fatte con go1.27.3 e x/crypto 0.55.0.
- **Nessun invio vero di backup nel banco.** La ricetta del manuale si ferma alla prova di collegamento, e il banco non
  prevede di mandare un archivio vero all'SFTP finto. Come chiesto dal coordinatore, al suo posto contano i test Go della
  copia remota, verdi in `scripts/check`:
  - `TestCopiaRemotaRiuscita` e gli altri `TestCopiaRemota*` (`internal/backup`), con SSH e SFTP veri di x/crypto
    contro `internal/sftpfinto`: un archivio di 200 kB arriva sul server con gli stessi byte, più i casi di guasto
    (caricamento interrotto, spazio pieno, server lento, impronta sbagliata);
  - `TestSFTPFintoConLaCopiaRemota` (tools/banco): il server finto del banco contro i due passi della configurazione;
  - `backup_remoto_linux_test.go` in `internal/web`.
- **Difetto trovato per strada, dalla 200 e non dalla 201a.** La CSP più stretta della slice 200 (`style-src 'self'`)
  blocca il CSS che `tools/banco/browser/manuale.mjs` inietta con `page.addStyleTag`. Così `banco manuale` oggi si ferma
  su ogni schermata. Non l'ho corretto: è fuori dalla 201a, ed è segnalato al coordinatore. Per la prova ho usato una
  copia temporanea della cartella `tools/banco/browser` con `bypassCSP: true` nel contesto del browser, senza toccare il
  repo. La correzione vera (per esempio `bypassCSP` nello script del manuale) va in una slice sua, prima delle prossime
  schermate.

## Test e check
- `scripts/check`: uscita 0 al primo giro, senza cadute di test.
- `scripts/check` con l'esito del banco s201a: uscita 0, copertura 298 chiuse su 353, 0 rosse.

## Banco
Due giri, uno dopo l'altro, con il «memoria libera» del coordinatore e la guardia sotto 10 GB:
- **`banco manuale`, istanza `man`, solo le 4 schermate SFTP:** verde al terzo tentativo.
  - Il primo si è fermato per la CSP (sopra).
  - Il secondo ha trovato l'istanza già usata.
  - Il terzo, con l'istanza rifatta e la copia dello script, ha fatto le 4 schermate: 10 s, memoria minima 23,4 GB.
- **s201a, giro completo:** **tutto VERDE**, 33 minuti, memoria minima 22,1 GB.
  - HTTP: 133 scenari, 1775 passi, 0 inattese.
  - Browser: 60 scenari, 120 viste, 0 inattese, 0 errori.

## CI
L'esito della CI di questo commit, job `vulnerabilita` compreso, è in `~/Condivisi/GestRip-Go/avanzamento.md` e nel
resoconto al coordinatore. Un commit non può contenere il proprio esito.
