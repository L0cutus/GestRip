# Ripresa: 235 e due slice di soli test fatte, 3 su 5 del giro del 24/12; la 217 aspetta il sì (C-108)

> **Giro del 24/12** (via dell'Orchestratore delle 00:37; tetto 5, solo Opus). Fatte:
> - **235** `75a684f` (D-237), CI verde;
> - **test** `5a9ce8f` (`TestStimaNegozioGuasto`, voce 23), solo test, CI verde. Era stato pubblicato per errore con
>   `scripts/check` rosso; rilanciato dopo, uscita 0;
> - **test** `9f8697c` (stesso difetto in altri quattro test, voce 23), solo test, `scripts/check` uscita 0 prima del commit, CI verde.
>
> **Ferma qui per decisione del coordinatore:** niente 226 finché la 217 non è fatta, perché la VM serve a tutte e due.
> **Prossima: la 217a**, solo con il sì di Stefano alla **C-108**, chiesto nel pannello del porting il 24/12 alle 02:00.
> Coordinatore: **«GestRip GO - Coordinatore»** (ref 6ee7cb): cercalo con ListAgents e rispondi all'indirizzo
> `from` dei suoi messaggi.

Questo file serve a una **sessione nuova** del porting («GestRip GO - Porting»), su pc-fisso, in `~/sviluppo/gestrip-go`.
Prima leggi `docs/SVILUPPO.md` («Modo di lavorare: via per tappa») e il prompt
`~/Condivisi/GestRip-Go/prompt-porting-ripresa.md`. Sostituisce `2026-12-24-fine-test-stima.md`, che resta come storico.

## 217: prova vera degli aggiornamenti sulla VM 110
- **Ricetta:** `to-be-deleted-after-use/slice-217/ricetta.md`, sha256 `6898d5429422`. Contenuto e divisione 217a/217b approvati
  dal coordinatore. Pacchetti e script sono già pronti nella stessa cartella. Sulla VM non è stato eseguito niente.
- **Sì che manca: C-108** (registro in `~/sviluppo/orchestratore/conferme/registro.md`). Sei azioni, solo dentro la VM:
  1. `systemctl stop gestrip` e start;
  2. spostare a mano `/opt/gestrip/current`;
  3. drop-in temporaneo su `gestrip.service`;
  4. segnali forzati (STOP all'aiutante, KILL a `gestrip`);
  5. chiavetta finta: riga in `/etc/fstab` e riga `backup_chiavetta`;
  6. rimettere a mano il database di prova (passo B1).
- **Dove arriva il sì:** Stefano lo scrive nel pannello del porting, perché `systemctl stop` è bloccato finché non lo chiede lui.
  Un sì scritto alla sessione di prima potrebbe non valere per il controllo automatico della sessione nuova: in quel caso si
  chiede di nuovo. Le sue parole testuali vanno all'Orchestratore. Se la ricetta cambia, il sì decade.
- **Se il controllo automatico blocca un comando:** ci si ferma e si scrive al coordinatore, senza strade alternative.
- **217a:** di notte solo se la VM si accende fra le 02:30 e le 03:00; altrimenti una sera dalle 21:00.
- **217b:** una sera dal 27/12 (la propone il coordinatore a Stefano), mai subito dopo la 217a senza una slice a basso rischio
  in mezzo. Alla fine la chiusura B6 della ricetta. Fra le due, la VM resta con la base a chiave finta: scriverlo qui.
- **Da confermare con la prova** (voci 54-56 di `docs/domande-aperte.md`, dedotte dal codice):
  - 54: 15 minuti di attesa anche con un crash immediato (B2);
  - 55: dopo un blackout nessun comando rimette database e versione. **Da risolvere prima del negozio**, con una slice dopo
    la 217a;
  - 56: l'aiutante che forse riparte da solo dopo un blackout.

## VM 110
- **Accesso:** `ssh tecnico@…` con la chiave di pc-fisso; indirizzo e password di sudo in `~/sviluppo/gestrip-banco`. La
  password si passa con `sudo -S` da stdin, mai stampata.
- **Accensione e spegnimento** solo con `to-be-deleted-after-use/slice-225b/pve.sh` (`GET current`,
  `POST start/shutdown/stop`; token della sola VM 110). Avvisa il coordinatore prima di accenderla.
- **Paletti** (C-92, C-95): niente qm, niente root sull'host, niente apt. Spenta dalle 01:15 alle 02:30 e a fine prova.
- **Stato:** spenta; GestRip `0.225.0` posato da `bf9f6d7`; utente del servizio `gestrip`; LUKS sbloccato dal TPM.

## In lista
- **Dalla 235:** la frase di `/privacy` («nome e iniziale del cognome») non dice che per le vendite importate escono solo le
  iniziali: la domanda a Stefano la porta il coordinatore. Voce 53: nome del file nei link delle foto `/g/`.
- **Dalla 224:** l'etichetta del campo del nome nel modulo della vendita.
- **Dalla 225a:** conflitto fra ripristino/import e `scambio/` (226/228); il testo che suggerisce 0600 in `apparecchio.go`;
  `shellcheck`.
- **Dalla 176:** stampa su 2 fogli A4 da verificare; «1 giorni» e «1 mesi»; CAP; didascalia del QR; 3 mutazioni CSS che
  nessuno vede.

## Da ricordare
- **Binari del banco:**
  `CGO_ENABLED=0 go build -trimpath -tags nodynamic -o <cartella>/ ./cmd/gestrip ./tools/banco`.
- **Script del banco con guardia:** `to-be-deleted-after-use/banco-giro.sh`. Fa `giu` subito: per la copertura vera l'esito va
  copiato prima e passato a `scripts/check` con `GESTRIP_BANCO_ESITO`.
- **Test che cercano un valore corto nel registro di `internal/web`:** passarlo prima da `senzaIdRichiesta`
  (`negozio_stima_test.go`), perché l'id a caso della richiesta può contenerlo.
- **Commit e push** partono in un comando separato, solo dopo aver letto l'uscita 0 di `scripts/check`.
- **File Go in `to-be-deleted-after-use/`:** `go list ./...` li vede. Una cartella con file `.go` vuole un suo `go.mod`,
  altrimenti `scripts/check` li controlla.
- **Worktree `~/sviluppo/gestrip-go-whatsapp` (ramo locale `whatsapp-cloud-api`, D-238):** è del coordinatore. Non va
  unito, pubblicato o cancellato nelle pulizie.
