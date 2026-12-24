# Ripresa: giro del 24/12 chiuso (5 su 5); prossimo passo la diagnosi C-109 sulla VM, con il via del coordinatore

> **Giro del 24/12** (tetto 5, solo Opus), finito: **235** `75a684f`; **test** `5a9ce8f` e `9f8697c`; **217a** `c4f7911` (prova
> sulla VM non riuscita, voce 57); **shellcheck** `854faaa` (CI verde). Nessun'altra slice prima della diagnosi.
>
> **Prossimo passo: diagnosi C-109**, qui sotto. Parte **solo dopo il via del coordinatore a questa sessione nuova**.
> Coordinatore: **«GestRip GO - Coordinatore»** (ref b740f2): cercalo con ListAgents e rispondi all'indirizzo
> `from` dei suoi messaggi.

Questo file serve a una **sessione nuova** del porting («GestRip GO - Porting»), su pc-fisso, in `~/sviluppo/gestrip-go`.
Prima leggi `docs/SVILUPPO.md` («Modo di lavorare: via per tappa») e il prompt
`~/Condivisi/GestRip-Go/prompt-porting-ripresa.md`. Sostituisce `2026-12-24-fine-217a.md`, che resta come storico.

## Diagnosi C-109 (VM 110 di prova)
- **Permesso:** Stefano ha detto sì il 24/12. La voce si rilegge nel registro prima di agire:
  `grep -A14 '^## C-109 ' ~/sviluppo/orchestratore/conferme/registro.md`.
- **Impronte da ricontrollare**, in `to-be-deleted-after-use/slice-217/diagnosi/` (se una è cambiata, fermarsi):
  - `BOZZA.md` `01268584cc36f1e4141988a2271a0643af730928c57e3b25f56a1638b2a10472`
  - `diagnosi.sh` `d890d60c1a6088fa8e51cfd48eddea1a95cc10cb52286b1f92e0a5c083821082`
  - `sonda217` `162c568b219742fba41d7d929d1d8a568a85743dfb5dc5fb4bcbd12d8b624911`
  - `sonda.go` `c8a6f58e75ac797cd29445c04a59d008fe1554db40c52f5b0e82bd1b0273234d`
- **Quando:** fra le 02:35 e le 23:00 del 25/12; la VM non è mai accesa fra le 01:15 e le 02:30. Prima di accenderla deve
  risultare «stopped» e l'albero di git pulito.
- **Cosa:** solo i passi 1-4 di `BOZZA.md`, **un lancio solo**. Con uscita 3 o 4, errore o altro: nessun secondo tentativo.
- **Comando bloccato:** ci si ferma e si scrive al coordinatore, senza aggirarlo. Se è bloccato lo spegnimento, subito.
- **Alla fine:** esito salvato, tolti dalla VM `/media/gestrip-backup/sonda217` e `~tecnico/217/diagnosi.sh`, VM «stopped».
  Al coordinatore: uscita dello script, tabella dei giri, causa provata o ipotesi, file tolti, stato e ora. All'Orchestratore:
  `ESITO C-109`. **Nessuna correzione al codice**, poi ci si ferma.

## 217: ferma sul difetto della voce 57
- **Difetto:** dentro `gestrip-scambio.service` l'aiutante non può lanciare la versione nuova come utente del servizio
  (`versioneVera`, `internal/scambio/sistema_linux.go`). Causa non trovata; prove e ipotesi in
  `docs/slices/217a-prova-aggiornamenti-vm.md`.
- **Ordine:** diagnosi, correzione in una slice (anche `copiaVera` in `ritorno_linux.go`; prima il perimetro al
  coordinatore), 217a rifatta, una slice a basso rischio, 217b. La 217b **non** parte il 27/12; niente 226 prima della 217.
- **Permessi:** il sì alla C-108 è consumato dal fallimento: la 217a rifatta vuole un sì nuovo.
- **Ricetta** (`slice-217/ricetta.md`, `6898d5429422`), da aggiornare prima di rifarla: chiavetta in ext4, copia con `tar`,
  e senza `strace` il passo B2 della 217b non si può fare.
- **Un comando di aggiornamento per script**, e il successivo solo dopo aver letto l'esito del primo.
- **Dentro la VM** si lavora con `slice-217/strumenti/vm.sh` (script da stdin, eseguito da root) e `funzioni.sh`.
- Voci 54-56: ancora da provare.

## VM 110
- **Accesso:** `ssh tecnico@…` con la chiave di pc-fisso; indirizzo e password di sudo in `~/sviluppo/gestrip-banco`. La
  password si passa con `sudo -S` da stdin, mai stampata.
- **Accensione e spegnimento** solo con `to-be-deleted-after-use/slice-225b/pve.sh` (`GET current`,
  `POST start/shutdown/stop`; token della sola VM 110). Avvisa il coordinatore prima di accenderla.
- **Paletti** (C-92, C-95): niente qm, niente root sull'host, niente apt. Spenta dalle 01:15 alle 02:30 e a fine prova.
- **Stato:** spenta (24/12, 21:04). `current` su `0.225.10`, base di prova **con la chiave finta**; accanto `0.225.0` e
  `current.prima-217`. Restano la chiavetta finta (`/etc/fstab`, `backup_chiavetta`, file da 4 GiB) e un titolare inventato.
  Utente del servizio `gestrip`; LUKS sbloccato dal TPM.

## In lista
- **Dalla 235:** la frase di `/privacy` («nome e iniziale del cognome») non dice che per le vendite importate escono solo le
  iniziali: la domanda a Stefano la porta il coordinatore. Voce 53: nome del file nei link delle foto `/g/`.
- **Dalla 224:** l'etichetta del campo del nome nel modulo della vendita.
- **Dalla 225a:** conflitto fra ripristino/import e `scambio/` (226/228); il testo che suggerisce 0600 in `apparecchio.go`.
- **Dalla 176:** stampa su 2 fogli A4 da verificare; «1 giorni» e «1 mesi»; CAP; didascalia del QR; 3 mutazioni CSS che
  nessuno vede.

## Da ricordare
- **Binari del banco:**
  `CGO_ENABLED=0 go build -trimpath -tags nodynamic -o <cartella>/ ./cmd/gestrip ./tools/banco`.
- **Script del banco con guardia:** `to-be-deleted-after-use/banco-giro.sh`. Fa `giu` subito: per la copertura vera l'esito va
  copiato prima e passato a `scripts/check` con `GESTRIP_BANCO_ESITO`.
- **Test che cercano un valore corto nel registro di `internal/web`:** passarlo prima da `senzaIdRichiesta`
  (`negozio_stima_test.go`), perché l'id a caso della richiesta può contenerlo.
- **Script di shell:** `scripts/controlla-script` li passa tutti a shellcheck; un'eccezione si scrive sopra la riga con il motivo.
- **Commit e push** partono in un comando separato, solo dopo aver letto l'uscita 0 di `scripts/check`.
- **File Go in `to-be-deleted-after-use/`:** `go list ./...` li vede. Una cartella con file `.go` vuole un suo `go.mod`,
  altrimenti `scripts/check` li controlla.
- **Worktree `~/sviluppo/gestrip-go-whatsapp` (ramo locale `whatsapp-cloud-api`, D-238):** è del coordinatore. Non va
  unito, pubblicato o cancellato nelle pulizie.
