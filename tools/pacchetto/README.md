# pacchetto: la chiave di firma e i pacchetti di aggiornamento

`pacchetto` è un programma a parte (non sta dentro `gestrip`). Serve a tre cose:

1. creare **una volta** la chiave con cui si firmano gli aggiornamenti (`chiave-nuova`);
2. creare e firmare un pacchetto di aggiornamento (`crea`);
3. controllare un pacchetto con una chiave pubblica data (`verifica`).

Le regole del pacchetto sono in `docs/SVILUPPO.md`, «Versione e firma dei pacchetti (slice 208, D-209)». La chiave
privata non sta mai su un disco fisso (D-201): sta solo su una chiavetta USB e su carta.

Tutti i comandi qui sotto si lanciano su **pc-fisso**, in un terminale normale, dalla cartella del repo:

    cd ~/sviluppo/gestrip-go

Regole per il terminale:

- La password si scrive sempre a mano nel terminale (non si vede mentre la scrivi). Il programma non la accetta da
  altre parti: niente opzioni, variabili o `echo … |`.
- Per creare la chiave usa un terminale semplice (quello di Mint), **non** tmux o herdr o altri programmi che salvano
  lo storico dello schermo: la chiave privata cifrata compare a schermo e resterebbe salvata lì. Il programma rifiuta
  anche di scrivere la chiave in un file o in una pipe (`>`, `|`, `tee`).
- Firma con poca memoria occupata, per esempio **con il modello locale spento**: su pc-fisso lo swap non è cifrato e,
  se la memoria è piena, la chiave in chiaro o la password potrebbero finirci (il programma prova a impedirlo, ma non
  sempre ci riesce: in quel caso lo dice con un avviso).

## 1. Preparare la chiavetta

1. Prendi una chiavetta USB nuova o vuota, che userai **solo** per questo. Va bene formattata FAT32 o exFAT (come
   arrivano dal negozio).
2. Inseriscila. Linux Mint la apre da solo in `/media/$USER/<NOME>`, dove `<NOME>` è il nome della chiavetta.
   Per vederlo: `ls /media/$USER/`.
3. Se `pacchetto` più avanti dice che la cartella «non è rimovibile» o che «non riesce a stabilire» se lo è:
   - alcune chiavette e quasi tutti i dischi USB si presentano come dischi fissi: prova un'altra chiavetta;
   - una chiavetta formattata NTFS o btrfs può non essere riconosciuta: prova un'altra chiavetta o formattala FAT32 o
     exFAT (con «Dischi» di Mint; cancella tutto quello che c'è sopra).

## 2. Creare la chiave vera (una volta sola)

1. Costruisci il programma (fuori dal repo, per esempio nella home):

       go build -o ~/pacchetto ./tools/pacchetto

2. Crea la chiave sulla chiavetta:

       ~/pacchetto chiave-nuova -out "/media/$USER/<NOME>/gestrip-firma"

3. Ti chiede la password due volte. Deve avere **almeno 12 caratteri**: per esempio quattro o cinque parole a caso.
   Scrivila su un foglio **a parte** (vedi il passo 3): senza password la chiave non serve a niente, e nessuno la può
   recuperare.
4. Aspetta qualche secondo (cifra la chiave e poi la rilegge per controllo). Alla fine stampa:
   - il **key id** (16 caratteri),
   - la **chiave pubblica** (una riga che comincia con `RW`),
   - la **chiave privata cifrata** (due righe: `untrusted comment: …` e una riga lunga).

   Sulla chiavetta, nella cartella `gestrip-firma`, ci sono ora `minisign.key` (privata, cifrata) e `minisign.pub`
   (pubblica).

Il programma si rifiuta se la cartella sta dentro un repo git, se non sta su un dispositivo rimovibile, se i file
della chiave ci sono già (non sovrascrive mai una chiave), se la password è troppo corta o se l'uscita non è il
terminale.

## 3. Copia su carta

Copia a mano su **un** foglio:

- il key id;
- la chiave pubblica;
- la chiave privata cifrata, tutte e due le righe, carattere per carattere.

La password va su un **secondo** foglio, separato: **mai sullo stesso foglio della chiave**.

Conserva i due fogli in due posti diversi e sicuri (per esempio la cassaforte del negozio e casa). La chiavetta
tienila in un posto ancora diverso. Chi ha la chiave cifrata ma non la password non può firmare; chi ha la password
ma non la chiave nemmeno.

Dopo la copia: chiudi il terminale (la chiave cifrata è rimasta scritta lì) e togli la chiavetta.

## 4. Firmare un pacchetto (a ogni versione)

1. Costruisci `gestrip` con il numero di versione (per esempio 1.3.0; per una prova sul canale beta
   `1.3.0-beta.1`):

       mkdir -p ~/gestrip-1.3.0-preparata/bin
       CGO_ENABLED=0 go build -tags nodynamic -ldflags "-X github.com/L0cutus/gestrip/internal/versione.Versione=1.3.0" -o ~/gestrip-1.3.0-preparata/bin/gestrip ./cmd/gestrip

2. Metti nella cartella preparata (`~/gestrip-1.3.0-preparata`) gli altri file del pacchetto. Regole: niente
   collegamenti, niente cartelle vuote, nomi solo con lettere e cifre senza accenti, `.`, `-` e `_`, nessun nome che
   comincia con `.` o `-`, nessun file `manifest.json` o `manifest.json.minisig` (li scrive il programma).
   `bin/gestrip` ci deve essere ed essere eseguibile, e così `llama-server`, se c'è (`chmod +x`): se no `crea` si rifiuta.
3. Inserisci la chiavetta e firma:

       ~/pacchetto crea -versione 1.3.0 -da ~/gestrip-1.3.0-preparata -chiave "/media/$USER/<NOME>/gestrip-firma/minisign.key" -out ~/gestrip-1.3.0

   Il programma prima copia i file e scrive l'elenco con le impronte (`manifest.json`), poi chiede la password una
   volta e firma (`manifest.json.minisig`), poi ricontrolla tutto. La chiave privata si legge dalla chiavetta e non
   viene copiata da nessuna parte. La cartella `-out` non deve esistere: la crea il programma. Se la chiave non sta
   su una chiavetta, il programma avvisa (ATTENZIONE) ma firma lo stesso; se sta dentro un repo git si rifiuta.
4. **Con la chiavetta ancora inserita**, controlla il pacchetto con la chiave pubblica e la versione che hanno oggi i
   negozi (per esempio 1.2.0):

       ~/pacchetto verifica -chiave-pubblica "/media/$USER/<NOME>/gestrip-firma/minisign.pub" -versione-programma 1.2.0 ~/gestrip-1.3.0

   Deve uscire «firma e contenuto validi». (Se preferisci, copia prima `minisign.pub` nella home, con
   `cp "/media/$USER/<NOME>/gestrip-firma/minisign.pub" ~/`: la chiave pubblica non è segreta.)
5. Togli la chiavetta.

## 5. Dove va la chiave pubblica

Il programma `gestrip` accetta un aggiornamento solo se è firmato con una delle chiavi scritte **dentro** il
programma, nell'elenco `chiaviFidate` di `internal/pacchetto/pacchetto.go`. Oggi l'elenco è vuoto: `gestrip
verifica-pacchetto` rifiuta qualunque pacchetto con «nessuna chiave di firma nel programma: aggiornamenti
disattivati». Non c'è nessuna opzione o variabile che lo cambi.

Quando vorrai attivare gli aggiornamenti, chiedi una slice apposta: la chiave **pubblica** (la riga `RW…`) entrerà in
`chiaviFidate` con un commit che vedrai prima del merge. La parte **privata** non va mai nel repo, né su un disco
fisso, né in una chat o in una mail.

## 6. Se perdi la chiavetta

**Hai i due fogli:** rifai la chiavetta dalla carta.

1. Prendi una chiavetta nuova (passo 1) e inseriscila. Crea la cartella `gestrip-firma` **sulla chiavetta**, non
   nella home.
2. Apri l'editor di testo di Mint (Xed, «Editor di testo» nel menu). Scrivi le due righe della chiave privata cifrata
   come sul foglio (la prima è `untrusted comment: minisign encrypted secret key`), vai a capo dopo la seconda, e
   salva come `minisign.key` dentro `gestrip-firma` sulla chiavetta.
3. Con l'editor, nuovo file: `untrusted comment: minisign public key <KEY ID>` (il key id del foglio, in maiuscolo)
   sulla prima riga, la riga `RW…` della chiave pubblica sulla seconda, a capo, e salva come `minisign.pub` nella
   stessa cartella.
4. Prova che la chiave ricopiata funziona, con una cartella di prova con un file solo:

       mkdir -p ~/prova-chiave/bin && echo prova > ~/prova-chiave/bin/gestrip && chmod +x ~/prova-chiave/bin/gestrip
       ~/pacchetto crea -versione 0.0.1 -da ~/prova-chiave -chiave "/media/$USER/<NOME>/gestrip-firma/minisign.key" -out ~/prova-chiave-pacchetto
       ~/pacchetto verifica -chiave-pubblica "/media/$USER/<NOME>/gestrip-firma/minisign.pub" -versione-programma 0.0.0 ~/prova-chiave-pacchetto

   Se `crea` dice «password sbagliata o file rovinato», c'è un carattere copiato male: ricontrolla la riga lunga
   (attenzione a `0` e `O`, `l` e `I`). Se `verifica` dice che la firma è di una chiave che non conosce, è sbagliata
   la chiave pubblica. Alla fine cancella `~/prova-chiave` e `~/prova-chiave-pacchetto`.

**Hai perso anche il foglio della chiave o la password:** quella chiave non si recupera. Crea una chiave nuova
(passo 2) e chiedi una slice che metta la nuova chiave pubblica nel programma. I negozi accetteranno i pacchetti
firmati con la chiave nuova solo dopo aver installato (a mano o con un pacchetto firmato con la chiave vecchia) un
programma che la contiene.

**Pensi che qualcuno abbia chiavetta e password:** smetti di usare quella chiave e avvisa: va tolta dal programma con
una slice, e va messa una chiave nuova.

## Per chi sviluppa

- I test generano chiavi finte a ogni corsa in cartelle temporanee: nel repo non c'è nessuna chiave.
- Il test del programma vero compila `pacchetto` con il tag `pacchettotest`, che spegne il controllo del dispositivo
  rimovibile (file `prova_pacchettotest.go`, stampa un avviso a ogni avvio). Il binario normale non contiene quel
  file e non ha nessun modo di spegnere il controllo (un test lo guarda nei sorgenti). Non usare mai il tag per la
  chiave vera.
- All'avvio il programma vero si toglie la possibilità di core dump e di lettura della memoria da altri processi
  (`PR_SET_DUMPABLE`), non stampa le goroutine in caso di errore grave e prova a tenere fuori dallo swap password e
  chiave (`mlock`). A SIGINT, SIGTERM, SIGQUIT e SIGHUP rimette il terminale con l'eco e toglie i file a metà.
- Uscite: 0 riuscito, 1 rifiuto o errore (`pacchetto: …`), 2 uso sbagliato.
