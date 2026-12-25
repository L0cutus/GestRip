# Ripresa: diagnosi C-109 fatta, causa della voce 57 trovata; prossimo passo la correzione (D-239), col via del 26/12

> **Fatto il 25/12:** diagnosi sulla VM 110, un lancio solo, 34 giri su 34 validi. Solo documenti, nessun codice. L'esito
> all'Orchestratore l'ha già mandato il coordinatore.
>
> **Prossimo passo: la correzione**, qui sotto. Il perimetro è approvato dal coordinatore e registrato come D-239, ma il codice
> parte **solo col via delle 00:37 del 26/12**. Coordinatore: **«GestRip GO - Coordinatore»** (ref b740f2): cercalo con
> ListAgents e rispondi all'indirizzo `from` dei suoi messaggi.

Questo file serve alla sessione del porting («GestRip GO - Porting»), su pc-fisso, in `~/sviluppo/gestrip-go`.
Prima leggi `docs/SVILUPPO.md` («Modo di lavorare: via per tappa») e il prompt
`~/Condivisi/GestRip-Go/prompt-porting-ripresa.md`. Sostituisce `2026-12-25-fine-shellcheck.md`, che resta come storico.

## Causa della voce 57
- **Provato sulla VM:** nell'unità l'aiutante parte da root senza CAP_SETUID e non può passare all'utente `gestrip`. Senza
  `NoNewPrivileges` il rifiuto sparisce; `NoNewPrivileges` da solo non lo dà.
- **Letto nel sorgente:** lo toglie systemd quando c'è `User=` (anche `root`) insieme a un vincolo seccomp.
- **Ipotesi, da provare:** basta togliere `User=root`. Un secondo ostacolo più avanti lo esclude solo la 217a rifatta.
- Tabella e dettagli: `docs/slices/217a-prova-aggiornamenti-vm.md`. Prove: `slice-217/prove/diagnosi-c109-20261225.txt` in
  `to-be-deleted-after-use/`, da tenere fino alla 217a rifatta.

## Correzione (D-239): perimetro approvato
1. `deploy/gestrip-scambio.service`: via `User=root`, con il motivo in un commento. `NoNewPrivileges` e tutti gli altri vincoli
   restano; niente `AmbientCapabilities`; il Go del programma non cambia.
2. `internal/scambio/deploy_test.go`: oggi pretende `User=root`; deve vietare `User=`, `Group=`, `SupplementaryGroups=` e
   `DynamicUser=` e dire perché.
3. `deploy/README.md`: correggere le righe su `User=root` e `NoNewPrivileges`, e ogni altra riga che dice il contrario.
4. Prova vera in CI per `versioneVera` **e** `copiaVera`, da root con `systemd-run` e le proprietà lette dal file dell'unità. Deve
   fallire con `User=root` e passare senza; la controprova rossa resta nel test. In CI, se sudo o systemd mancano è un errore, non
   un salto; su pc-fisso si salta dicendolo. Se il runner non lo permette: fermarsi e scrivere al coordinatore, niente ripieghi.
   - Il verde vale solo se **nello stesso giro**, sullo stesso systemd, la controprova con `User=root` cade con «operation not
     permitted» sul cambio d'utente. Se non cade, il test esce rosso: quel systemd non mostra il difetto. Allora fermarsi e
     scrivere al coordinatore, senza adattare il test.
   - Il test stampa la versione di systemd del runner e CapEff e CapBnd nei due casi. Nella ricevuta: su quale versione è stato
     misurato. La conferma sulla 259.5 della VM resta la 217a rifatta.
5. `deploy/posa.sh`: rilanciato su un'installazione con l'unità vecchia deve riscriverla e fare `daemon-reload`, con un test.
6. Guardare se `gestrip aggiorna` porta mai unità nuove: se no, solo una voce in lista, non costruirlo. Controllare HOME, USER e
   LOGNAME, che senza `User=` possono cambiare (una prima ricerca non ha trovato usi).

## Dopo la correzione
- **Ricetta della 217a** (`slice-217/ricetta.md`) da aggiornare: chiavetta in ext4, copia con `tar`, un aggiornamento per script
  con stop al primo fallimento, posa della nuova unità sulla VM, pulizia dei resti. Senza `strace` il passo B2 della 217b non si
  può fare. Poi la sua sha256 al coordinatore, che manda lui la richiesta di conferma.
- **Permessi:** il sì alla C-109 è consumato, quello alla C-108 anche: la 217a rifatta vuole un sì nuovo di Stefano.
- **Ordine:** correzione, 217a rifatta, una slice a basso rischio, 217b. La 217b **non** parte il 27/12; niente 226 prima della 217.
- **Un comando di aggiornamento per script**, e il successivo solo dopo aver letto l'esito del primo.
- **Dentro la VM** si lavora con `slice-217/strumenti/vm.sh` (script da stdin, eseguito da root) e `funzioni.sh`.
- Voci 54-56: ancora da provare.

## VM 110
- **Accesso:** `ssh tecnico@…` con la chiave di pc-fisso; indirizzo e password di sudo in `~/sviluppo/gestrip-banco`. La
  password si passa con `sudo -S` da stdin, mai stampata.
- **Accensione e spegnimento** solo con `to-be-deleted-after-use/slice-225b/pve.sh` (`GET current`,
  `POST start/shutdown/stop`; token della sola VM 110). Avvisa il coordinatore prima di accenderla.
- **Paletti** (C-92, C-95): niente qm, niente root sull'host, niente apt. Spenta dalle 01:15 alle 02:30 e a fine prova.
- **Stato:** spenta (25/12, 02:37), i due file della diagnosi tolti. `current` su `0.225.10`, base di prova **con la chiave finta**; accanto `0.225.0` e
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
