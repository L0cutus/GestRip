# Backup e ripristino

Il **backup** è una copia di tutti i dati del negozio: buste, clienti, foto, documenti e impostazioni. Serve
quando il PC si rompe, si perde o viene rubato: con il backup e la chiave dei backup i dati tornano su
un PC nuovo. Questo capitolo spiega cosa fa il programma da solo ogni notte, cosa controlla il
titolare, cosa fare quando qualcosa non va e come si ripristinano i dati, passo passo.

**Solo il titolare** vede la pagina Impostazioni → «Backup», il riquadro rosso dei backup e la pagina della
conferma del ripristino. I comandi scritti nei riquadri grigi (per esempio `gestrip backup`) si lanciano dalla
**console** del PC (la finestra dove si scrivono i comandi): li lancia chi gestisce l'installazione, con l'utente
del servizio, `gestrip` (`sudo -u gestrip gestrip …`), mai come root (vedi «Quando i comandi si rifiutano», più sotto).
Il personale non deve fare niente: il backup gira mentre il negozio lavora.

Le schermate sono prese con dati inventati, su un PC di prova senza chiavetta. Il server della copia fuori sede
delle figure 11.4 e 11.5 è un server di prova; il riquadro rosso (figura 11.6) viene da una copia dei dati di prova
con la chiavetta configurata ma non inserita, la copia isolata e la sua conferma (figure 11.7 e 11.8) da un ripristino
vero di un backup dei dati di prova.

## Cosa si salva e dove

Ogni backup è un file solo, cifrato, con il nome fatto di data e ora (in ora UTC, l'ora di riferimento
internazionale: un'ora o due indietro rispetto all'ora italiana), per esempio `gestrip-backup-20261125T013000Z.tar.age`. Dentro ci sono:

- il database, cioè buste, clienti, messaggi, impostazioni, con dentro anche le chiavi dei servizi (bot
  Telegram, posta, assistente);
- tutte le foto e i documenti;
- il segreto che firma i link delle vecchie garanzie e quello del programma di prima;
- la chiave con cui il PC entra nel server della copia fuori sede.

**Non** c'è dentro la chiave dei backup: quella sta sul PC e sul foglio di carta (vedi sotto).

Il backup va in due posti:

- sulla **chiavetta dei backup**, inserita nel PC, ogni notte;
- sulla **copia remota** (fuori dal negozio), su un server SFTP (un server che riceve file
  attraverso un collegamento protetto) come la Storage Box di Hetzner, se è
  configurata: lo stesso file, già cifrato, subito dopo quello sulla chiavetta.

Chi trova la chiavetta o entra nel server senza la chiave dei backup non legge niente.

**Il backup è una credenziale.** Chi ha un backup **e** la chiave può aprire tutto: i dati dei clienti, il bot
Telegram, la posta del negozio, i link firmati. E siccome nel backup c'è anche la chiave con cui il PC
entra nella Storage Box, può anche **entrare nella copia fuori sede e cancellarne i backup**. Tieni la chiavetta in
un posto sicuro come le chiavi del negozio, e non dare a nessuno né i file del backup né la chiave.

**Se vengono rubati il PC, oppure la chiavetta insieme al foglio della chiave, chiedi subito
assistenza:** bisogna togliere la chiave del PC dal pannello della Storage Box, così chi ha rubato non può più
entrare nella copia fuori sede.

## La chiave dei backup e il foglio da conservare

La **chiave dei backup** apre i backup. Si crea una volta sola, all'installazione:

```
gestrip chiave-backup
```

Il comando mostra sullo schermo la chiave privata (una riga che comincia con `AGE-SECRET-KEY-`) **una volta
sola**. Va scritta subito sul **foglio della chiave**, controllata lettera per lettera, e il foglio va tenuto
fuori dal negozio, in un posto sicuro. Poi si chiude o si pulisce il terminale.

- Senza la chiave i backup non si aprono più: nessuno, nemmeno l'assistenza, la può ricostruire.
- Il comando funziona solo davanti a un terminale (non scrive la chiave in un file né nei registri). Se la
  chiave c'è già rifiuta e non la mostra di nuovo.
- La chiave resta anche sul PC, perché serve per controllare ogni backup. Chi ruba solo la chiavetta
  non apre niente; chi ruba il PC acceso ha già i dati, quindi la chiave lì non toglie protezione.

## Ogni notte: il backup sulla chiavetta

Ogni notte alle **02:30** (ora italiana) se non la cambi, **tutti i giorni**, anche quelli di chiusura, il programma:

1. fa il backup sulla chiavetta, con il programma acceso: se qualcuno lavora a quell'ora, può continuare;
2. **riapre e controlla tutto il backup**: lo decifra, controlla ogni file, controlla che il database sia
   integro e che abbia le stesse righe del momento del backup. Solo allora il backup conta come buono;
3. tiene sulla chiavetta gli ultimi **7 backup giornalieri** e, per le **4 settimane** prima, un backup a
   settimana; gli altri suoi archivi li cancella. Cancella solo dopo che il backup nuovo è controllato, mai
   l'ultimo buono, mai file messi lì da altri. Vuol dire che una busta eliminata per sempre resta nei backup per
   circa 5 settimane, poi non c'è più (capitolo 12). Fanno eccezione i backup di prima di un ritorno alla versione
   precedente (capitolo 15): restano in più rispetto agli altri, di solito **3 o 4 mesi**, poi si tolgono da soli, al
   massimo uno per ogni backup riuscito. Servono 90 giorni dal ritorno e 90 notti con un backup riuscito: ogni notte
   con il PC spento, o con il backup non riuscito, allunga l'attesa di un giorno;
4. se la copia remota è configurata, manda lo stesso backup sul server (vedi più avanti).

Cosa succede quando qualcosa non va per il verso giusto:

- **PC spento all'ora del backup:** il backup parte 10 minuti dopo la riaccensione.
- **Backup non riuscito** (per esempio la chiavetta non c'è): il programma riprova dopo mezz'ora, al massimo tre
  tentativi in tutto per notte, poi aspetta la notte dopo. Intanto il titolare vede il riquadro rosso.
- **Database rovinato:** prima di ogni backup GestRip controlla il database, cioè l'archivio di clienti e riparazioni. Se è
  rovinato il backup non si fa e quelli vecchi restano tutti, perché tra loro può esserci l'ultimo buono. La pagina Backup dice
  «Il database, cioè l'archivio di clienti e riparazioni, risulta rovinato. Chiama chi ti aiuta con GestRip.»: chiamalo subito.
  Alla prossima accensione GestRip può fermarsi con la pagina «GestRip è fermo» (capitolo 15).
- **Poco spazio sulla chiavetta:** il backup non parte e non cancella niente per fare spazio. Se sulla chiavetta ci
  sono backup di prima di un ritorno alla versione precedente, il riquadro rosso dice quanti sono, quanto occupano e da
  che giorno cominciano a togliersi da soli. Per avere posto prima serve una chiavetta più grande, preparata da chi ti
  aiuta con GestRip. Conserva quella piena e non cancellare i file a mano.
- **Poco spazio sul disco dei dati:** il backup non parte se sul disco del PC restano meno di 10 GB
  liberi oltre al database.
- **Blackout o chiavetta tolta a metà:** nessun file resta a metà; i pezzi rimasti si tolgono da soli al backup
  dopo (o alla partenza del programma).
- **Foto mentre il backup gira:** caricare foto nuove si può; le foto da cancellare aspettano la fine del backup.

### Cambiare l'ora del backup

L'ora è alle 02:30 se non la cambi. Il titolare la cambia nella pagina Backup: nel campo **«Ora del backup notturno
(ora italiana)»** scrive ore e minuti (per esempio 23:00) e preme **«Salva»**. Conviene un'ora in cui il negozio è
chiuso e il PC resta acceso. La pagina conferma con «Ora del backup notturno salvata: 23:00, tutti i giorni.
Il primo a quest'ora: …» e il giorno e l'ora del primo backup all'ora nuova.

- Cambiare l'ora **non salta il backup della notte**: il primo backup si fa alla prima ora nuova dopo il cambio
  (stasera o stanotte, o domani se l'ora nuova di oggi è già passata).
- Cambiare l'ora **non fa partire un backup subito** se quella prima ora nuova arriva al più **25 ore** dopo l'ultimo
  backup buono. Se arriverebbe più tardi (per esempio spostando l'ora più avanti nella giornata), il backup parte
  **entro pochi minuti**, anche di giorno, e poi ogni giorno alla nuova ora: così fra due backup non passano mai più
  di 26 ore e il riquadro rosso non si accende per il cambio. La pagina dice quale dei due casi vale.
- Può capitare un backup in più a poche ore dall'ultimo (per esempio spostando le 23:00 alle 01:00 subito dopo il
  backup delle 23:00): non fa danni.
- Il riquadro rosso «più di 26 ore» resta quello di sempre: suona se l'ultimo backup buono ha più di 26 ore, anche
  subito dopo un cambio d'ora.
- La prova settimanale resta legata al backup della domenica, alla nuova ora.
- Un'ora scritta male (per esempio «24:00») non si salva: la pagina risponde «Ora non valida: scrivi ore e minuti,
  per esempio 02:30. L'ora del backup non è cambiata.»
- Il cambio resta nel registro delle attività (chi, da che ora a che ora).

### La chiavetta

La chiavetta la prepara una volta chi installa, e da quel momento GestRip riconosce **quella** chiavetta: un'altra, anche dello stesso modello, non viene
usata finché chi installa non la prepara. Se non è stata preparata il backup notturno non parte e la pagina Backup dice «non configurata». Consigli:

- una chiavetta da **almeno 128 GB**: 11 backup da circa 3,6 GB fanno circa 40 GB, più il margine per le foto
  che crescono;
- formattata in **exFAT** (consigliato: si legge anche da Windows), oppure in ext4. **NTFS non va bene**: se la chiavetta viene sfilata si può perdere un backup già fatto. GestRip non la formatta e non cancella quello che c'è sopra;
- sempre inserita nel PC, anche la notte. Se la togli e la rimetti riprende da sola, senza riavviare niente.

Il programma controlla ogni volta che lì ci sia davvero una chiavetta montata, diversa dal disco dei dati e
scrivibile.

## La copia fuori dal negozio (copia remota)

Se il PC e la chiavetta si perdono insieme (incendio, furto), resta la **copia remota**: ogni notte,
dopo il backup sulla chiavetta, lo stesso backup, già cifrato, va sul server SFTP fuori dal negozio. Sul server
il programma tiene la stessa scelta della chiavetta (7 giorni più una copia per ognuna delle 4 settimane prima) e
non tocca mai i file che non sono backup suoi.

- Dopo ogni caricamento il programma controlla che il file arrivato sia completo.
- Se la copia remota non riesce, il backup sulla chiavetta resta buono: il riquadro rosso dice cosa è successo
  (server che non risponde, chiave rifiutata, spazio finito…).
- Se per più di 26 ore non riesce nessuna copia fuori sede, il riquadro rosso lo dice.
- Un server che un giorno si presenta con un'impronta diversa da quella configurata non riceve niente (vedi
  «Configurare la copia remota»).

## Le prove di ripristino

Un backup che non si sa riaprire non serve. Per questo il programma fa da solo due prove, senza toccare i dati
del negozio:

- **Ogni settimana**, subito dopo il backup della domenica (con l'ora delle 02:30, la notte fra sabato e domenica): riapre l'ultimo backup della
  chiavetta come in un ripristino vero (lo decifra con la chiave dei backup e controlla database e foto). La
  prova non riesce anche se l'ultimo backup buono ha più di 8 giorni, se la chiavetta non c'è o se il file è
  rovinato.
- **Ogni mese**, la notte della prima domenica, dopo il backup e la prova della chiavetta: scarica l'ultima copia
  dal server fuori sede e la riapre allo stesso modo. Non tocca i file sul server.

Se il PC era spento quella notte, la prova si fa appena si riaccende, dopo il backup. Se la prova
settimanale non riesce, il programma riprova dopo mezz'ora, al massimo tre tentativi in tutto, poi la rifà la
domenica dopo. La prova mensile della copia remota che non riesce, invece, si riprova ogni notte, dopo il
backup, finché non riesce. Se una prova non
riesce, parte l'allarme.

## La pagina Impostazioni → Backup

In Impostazioni, la scheda «Backup» (solo il titolare) mostra:

- **Stato:** «✓ Tutto a posto: l'ultimo backup è recente e verificato.» oppure «C'è un problema:» con l'elenco
  dei problemi, gli stessi del riquadro rosso. Mentre un backup gira c'è «Backup in corso…» con l'ora in cui è
  cominciato, e sotto solo i problemi che quel backup non può risolvere;
- **Chiavetta:** «inserita e pronta», «non risponde (vedi sopra)» oppure «non configurata»;
- **Ora del backup notturno** e **Prossimo backup**, con il campo per cambiare l'ora e «Salva»;
- il pulsante **«Esegui adesso»**;
- **Ultimi backup:** quando, se automatico o a mano, la durata, l'esito («riuscito», «riuscito, con un avviso»,
  «non riuscito») e il motivo;
- **Backup verificati:** quando, la destinazione («chiavetta», «cartella (a mano)», «copia remota»), la
  dimensione, il nome del file e l'esito;
- **Prova di ripristino settimanale:** l'ultima prova e il suo esito;
- **Media rovinati**, solo se l'ultimo backup ha trovato foto o file rovinati sul disco;
- **Copia remota (fuori dal negozio):** la configurazione del server (sezione più avanti).

![La pagina Impostazioni → Backup su un PC senza chiavetta configurata](img/11-backup-pagina-desktop.png)

*Figura 11.1 — La pagina «Backup» di un PC dove la chiavetta non è ancora configurata: lo stato con il
problema, l'ora del backup notturno con il campo per cambiarla, «Esegui adesso», nessun backup e nessuna prova ancora.*

**«Esegui adesso»** fa subito un backup sulla chiavetta, senza aspettare la notte: il programma resta usabile e
ci vogliono alcuni minuti. La pagina risponde «Backup avviato: ci vuole qualche minuto. L'esito compare nello
storico dei backup.» e lo stato diventa «Backup in corso…»: quando il backup finisce la pagina mostra da sola
l'esito, senza toccare quello che stai scrivendo nei campi. Se sotto «Backup in corso…» compare «Per vedere com'è
andata, ricarica la pagina.», l'aggiornamento da solo non riesce: ricaricala tu. Se un backup è già in corso risponde
«Un backup è già in corso: riprova quando ha finito.» e non ne fa partire un altro; senza chiavetta configurata
risponde «Il backup non è configurato: manca la chiavetta nel file di configurazione del PC.»

Dopo aver sistemato un problema (per esempio rimessa la chiavetta) basta aprire la pagina Backup: il riquadro
rosso si aggiorna subito; altrimenti si aggiorna da solo entro un minuto.

## Configurare la copia remota

La copia remota si configura una volta, dalla sezione «Copia remota (fuori dal negozio)» della pagina Backup.
Serve un **sottoaccount** della Storage Box solo per i backup di questo PC, con la sua cartella.

![La sezione «Copia remota» prima della configurazione](img/11-copia-remota-desktop.png)

*Figura 11.2 — La sezione «Copia remota (fuori dal negozio)» su un PC che non ha ancora la sua chiave:
«Crea la chiave del PC» e, sotto, i campi del primo passo.*

1. **La chiave del PC.** Se il PC non ha ancora la sua chiave per il server, premi «Crea la chiave del PC».
   La pagina mostra la **chiave pubblica del PC** (nella casella «Chiave pubblica del PC»): una riga che
   comincia con `ssh-ed25519`. Copiala (clic nella casella, Ctrl+A, Ctrl+C) e incollala nel pannello della
   Storage Box, nelle chiavi SSH (le chiavi che il server accetta per entrare) del sottoaccount dei backup.
   Questa riga non è segreta.

   ![La chiave pubblica del PC pronta da copiare](img/11-copia-remota-chiave-desktop.png)

   *Figura 11.3 — Dopo «Crea la chiave del PC»: la casella con la chiave pubblica da copiare nel
   pannello (nella figura la riga è inventata) e i campi del primo passo.*

2. **Primo passo: l'impronta del server.** Scrivi «Server (host)» (per la Storage Box è del tipo
   `uXXXXXX.your-storagebox.de`), «Porta» (per la Storage Box la **23**, già proposta), «Utente» (il
   sottoaccount, del tipo `uXXXXXX-sub1`) e «Cartella sul server» (per esempio `backup`, non la radice `/`),
   poi premi «Mostra l'impronta del server». Il programma si collega solo per leggere l'**impronta** del server
   (il suo «documento d'identità») e te la mostra. Non salva niente.
3. **Secondo passo: la conferma.** Confronta l'impronta mostrata con quella pubblicata dal fornitore (per la
   Storage Box, sulla porta 23: l'impronta **ED25519** nella documentazione di Hetzner, quella del tipo
   `ssh-ed25519`; le altre impronte pubblicate, RSA ed ECDSA, qui non valgono). Se è uguale, scrivi o incolla
   nel campo «Impronta pubblicata dal fornitore» quella **del fornitore** (comincia con `SHA256:`) e premi
   «Prova collegamento e salva». La configurazione si salva solo se il server si presenta con quell'impronta,
   accetta la chiave del PC e ha la cartella. **Se l'impronta è diversa, non andare avanti e chiedi assistenza.**

   ![Il secondo passo: l'impronta del server e il campo per quella del fornitore](img/11-copia-remota-impronta-desktop.png)

   *Figura 11.4 — Dopo «Mostra l'impronta del server»: il tipo e l'impronta della chiave del server, il campo
   «Impronta pubblicata dal fornitore» e «Prova collegamento e salva» (nella figura server, utente e cartella sono
   inventati).*

Se qualcosa non va la pagina lo dice: impronta diversa, chiave non ancora nel pannello, cartella che non c'è,
porta chiusa, nome del server sbagliato, server che non risponde. Se tutto va bene: «Copia remota configurata:
impronta del server fissata, chiave del PC accettata, cartella trovata. Da stanotte, dopo il backup
sulla chiavetta, il backup va anche sul server.»

Dopo la configurazione la sezione mostra server, porta, utente, cartella e la chiave del server, più due
pulsanti:

- **«Prova collegamento»** controlla in ogni momento la configurazione salvata (impronta, chiave e cartella),
  senza caricare niente;
- **«Spegni la copia remota»**, con la spunta «Sì, spegni la copia remota», la ferma. I backup già sul server
  restano: se non servono più si tolgono dal pannello della Storage Box.

![La copia remota configurata](img/11-copia-remota-salvata-desktop.png)

*Figura 11.5 — La sezione dopo «Prova collegamento e salva»: la configurazione salvata (la cartella «backup» è
diventata `/home/backup`, come dalla porta 23 della Storage Box), «Prova collegamento», «Spegni la copia remota» e
sotto «Cambia la configurazione», con i campi già compilati.*

Se un giorno rifai la configurazione con l'altra porta della Storage Box (la 22 invece della 23, o il contrario),
la stessa cartella si chiama in un altro modo (`/backup` o `/home/backup`): il programma riconosce lo stesso gli
archivi già caricati, li conserva e li toglie con le stesse regole di sempre. Gli archivi di una cartella davvero
diversa non li tocca mai.

## Il riquadro rosso e gli avvisi

Quando qualcosa non va con i backup, **il titolare** vede in cima a ogni pagina un riquadro rosso «⚠ Backup:
c'è un problema», con l'elenco dei problemi, cosa fare e il link «Apri Impostazioni → Backup». Il personale non
lo vede. Il riquadro non compare nella pagina Backup stessa (lì i problemi sono nel riquadro «Stato») né nella
pagina della firma, che si passa al cliente. Resta finché il problema non è sistemato.

Il testo del riquadro è quello dei problemi della pagina Backup (Figura 11.1).

![Il riquadro rosso «⚠ Backup: c'è un problema»](img/11-riquadro-rosso-desktop.png)

*Figura 11.6 — Il riquadro rosso in cima a una pagina del titolare, su un PC dove la chiavetta è configurata ma non è
inserita.*

Se **email o Telegram del negozio** sono accesi, arriva anche un messaggio:

- «⚠ Backup del negozio: c'è un problema nuovo.» quando nasce un problema, a qualunque ora;
- «⚠ Backup del negozio: promemoria, c'è ancora un problema da sistemare.» ogni mattina verso le 9, finché resta;
- «✅ Backup del negozio: di nuovo tutto a posto.» quando è sistemato, cioè dopo mezz'ora di fila senza il
  problema (oppure «✅ Backup del negozio: un problema
  è risolto, ma non tutti.»).

Il messaggio non contiene mai percorsi né chiavi: i dettagli sono nella pagina Backup. Con email e Telegram
spenti c'è solo il riquadro rosso.

## Cosa fare quando c'è un allarme

| Il riquadro dice… | Cosa fare |
|---|---|
| Il backup automatico non è configurato | Chiedi a chi ti aiuta con GestRip di configurare la chiavetta dei backup. |
| La chiavetta dei backup non c'è o non risponde | Controlla che sia inserita bene nel PC, poi premi «Esegui adesso». |
| La chiavetta è inserita ma non si può scrivere | Controllala (protezione, sola lettura) e reinseriscila. |
| Al posto della chiavetta c'è qualcos'altro | Chiedi assistenza. |
| L'ultimo backup non è riuscito | Leggi il motivo nella pagina Backup; sistemato, premi «Esegui adesso». |
| Sulla chiavetta non c'è ancora nessun backup buono, o l'ultimo è di più di 26 ore fa | Controlla che il PC resti acceso la notte e che la chiavetta sia inserita, poi «Esegui adesso». |
| Nel registro dei backup c'è un'ora nel futuro | Controlla data e ora del PC; se manca molto, chiedi assistenza. |
| La prova di ripristino non è riuscita | Leggi il motivo nella pagina Backup e fai controllare la chiavetta. |
| La prova settimanale non si fa da più di 8 giorni | Controlla che il PC resti acceso la notte fra sabato e domenica. |
| L'ultimo backup ha trovato foto o file rovinati | Il backup vale lo stesso: fai controllare il disco dall'assistenza. |
| La copia remota non è riuscita | Il testo dice il motivo (connessione, chiave, spazio sul server…). Il backup sulla chiavetta non cambia. Se si ripete, controlla la connessione o chiedi assistenza. |
| Nessuna copia fuori dal negozio da più di 26 ore | Controlla la connessione a internet e la pagina Backup. |
| La prova mensile della copia remota non è riuscita, o non si fa da più di 36 giorni | Segui il testo; controlla la connessione e che il PC resti acceso la prima domenica del mese. |
| Lo stato dei backup non si riesce a leggere | Apri la pagina Backup; se il problema resta, chiedi assistenza. |

Il backup e le prove si ripetono da soli (vedi «Ogni notte» e «Le prove di ripristino»). Dopo aver sistemato si possono anche rifare subito dalla console
(sezione sotto).

## Backup e controlli a mano dalla console

Questi comandi li lancia chi gestisce l'installazione. Nessuno mostra la chiave dei backup.

Un backup a mano sulla chiavetta (con controllo, rotazione e, se configurata, copia remota), anche con il
programma acceso:

```
gestrip backup -chiavetta /punto/della/chiavetta
```

Un backup in un'altra cartella (non cancella mai archivi vecchi e non conta come backup sulla chiavetta):

```
gestrip backup -cartella /percorso/della/cartella
```

Il comando dice «backup riuscito» solo dopo il controllo completo. Se il controllo non passa scrive **BACKUP NON
RIUSCITO**, dice dove è rimasto il file (non lo cancella) ed esce con un errore. Mai due backup insieme: se un
backup è in corso, anche quello della notte, il comando rifiuta.

Controllare un file di backup già scritto (dice quando è stato fatto, quanti file contiene e «verificato»,
oppure «NON verificato» e il motivo):

```
gestrip verifica-backup /punto/della/chiavetta/gestrip-backup-AAAAMMGGTHHMMSSZ.tar.age
```

Rifare subito la prova di ripristino dopo aver sistemato un problema:

```
gestrip prova-backup -chiavetta /punto/della/chiavetta
gestrip prova-backup -remota
```

La copia remota si può configurare anche dalla console: `gestrip chiave-sftp` stampa la chiave pubblica
del PC; `gestrip backup-remoto -host … -porta 23 -utente … -cartella …` mostra l'impronta del server,
e lo stesso comando con in più `-impronta SHA256:…` (quella del fornitore) la fissa e salva.

### Quando i comandi si rifiutano

`gestrip backup`, `gestrip prova-backup`, `gestrip chiave-backup`, `gestrip chiave-sftp`, `gestrip backup-remoto` e
`gestrip conferma-ripristino` (e così i comandi della console del [capitolo 14](14-amministrazione.md)) non fanno niente e lo dicono se:

- si lanciano **da root**: vanno lanciati con l'utente del servizio, e il messaggio dice con quale;
- è in corso **un'altra operazione** sui dati (un aggiornamento, un ritorno alla versione di prima, un ripristino o un
  altro di questi comandi): si riprova quando è finita;
- il **giornale delle operazioni è fermo** (un'operazione si è interrotta a metà o è fallita senza tornare indietro
  pulita) o c'è una richiesta di aggiornamento rimasta in attesa: prima chi ti aiuta con GestRip controlla con `gestrip giornale
  stato`, che dice anche cosa fare.

`gestrip verifica-backup` si rifiuta solo da root o con un'altra operazione in corso: serve a chi ti aiuta con GestRip per scegliere il
backup da ripristinare anche con il giornale fermo.

In tutti i comandi l'opzione `-db` deve indicare **il file vero del database**: se è un collegamento simbolico il
comando si rifiuta con «-db … è un collegamento simbolico: indica il file vero del database». Vale anche per
`gestrip conferma-ripristino` e `gestrip giornale`.

## Se il PC si rompe: il ripristino passo passo

Il ripristino rimette i dati di un backup su un PC nuovo (o riparato). Di solito lo fa chi
ti aiuta con GestRip, con il titolare accanto per la conferma finale.

### Cosa serve

- il **file del backup**: dalla chiavetta, o scaricato dalla copia remota;
- il **foglio della chiave dei backup**;
- un PC con GestRip installato. Sulla macchina nuova chi installa deve scrivere nel **file di
  configurazione del PC** dov'è la chiavetta dei backup: altrimenti, dopo la conferma, la pagina Backup dice «non
  configurato» e il backup non parte.

### 1. Ripristinare i dati

```
gestrip restore -archivio /punto/della/chiavetta/gestrip-backup-AAAAMMGGTHHMMSSZ.tar.age -cartella /cartella/dei/dati/nuova
```

(`gestrip ripristina` è lo stesso comando, con il nome italiano.) Il comando chiede: «Incolla la chiave dei
backup (la riga AGE-SECRET-KEY-… del foglio) e premi Invio». Mentre la incolli o la scrivi non si vede niente
sullo schermo: è normale. In alternativa si dà un file con la chiave con `-chiave FILE`: il file deve essere
leggibile solo da chi lancia il comando. Un file su una chiavetta exFAT di solito non lo è: il comando lo
rifiuta e spiega come copiarlo in una cartella propria con i permessi giusti.

- Il ripristino scrive solo in una **cartella nuova o vuota**: se dentro c'è già qualcosa si rifiuta e non tocca
  niente.
- Prima di dire «riuscito» controlla tutto il backup; se qualcosa non va scrive **RIPRISTINO NON RIUSCITO** e non
  lascia dati a metà.
- Alla fine dice cosa ha controllato, dove sono i dati, quali canali ha spento (email, Telegram, copia remota) e
  come avviare il programma su quei dati.

### 2. La copia isolata

I dati ripristinati partono **isolati**, perché la macchina vecchia potrebbe essere ancora accesa da qualche
parte (o potrebbe essere solo una prova):

- niente email né Telegram, niente promemoria automatici, niente backup né copia fuori sede, nemmeno dai comandi
  della console;
- chi apre il link di una busta o di una garanzia vede «Questa pagina è momentaneamente in
  manutenzione. Riprova più tardi o contatta il negozio.»;
- il personale può entrare e guardare; in cima a ogni pagina c'è un riquadro giallo «⚠ Questa è una copia
  isolata». Il titolare ha il link «Conferma che questa è ora la macchina vera»; gli altri leggono «Se questa
  deve diventare la macchina vera, chiama il titolare.»;
- l'isolamento resta anche se si riavvia il programma, finché il titolare non conferma.

![Il riquadro giallo «⚠ Questa è una copia isolata»](img/11-copia-isolata-desktop.png)

*Figura 11.7 — Il riquadro giallo della copia isolata come lo vede il titolare, con il link «Conferma che questa è ora
la macchina vera».*

Mentre la copia è isolata, la pagina Backup dice che il backup non è configurato e non mostra la sezione della
copia remota: è normale. «Esegui adesso» dei promemoria non parte e l'assistente usa solo un modello di questa
macchina.

### 3. La conferma: questa è ora la macchina vera

**Prima di confermare: spegni la macchina vecchia**, o staccala dalla rete, e assicurati che non si riaccenda da
sola. Se restano accese tutte e due, i clienti riceverebbero avvisi doppi e il bot Telegram litigherebbe fra le
due.

Il titolare apre la pagina «Conferma del ripristino» dal link del riquadro giallo. La pagina mostra da quale
backup vengono i dati, di quando è la copia dei dati, quando è stato fatto il ripristino e cosa si riaccende
alla conferma. Poi i **messaggi rimasti in coda**, cioè quelli che non erano ancora partiti:

- per ognuno si sceglie **«Scarta»** (già scelto) o **«Manda»**. La macchina vecchia potrebbe averli già
  mandati: **nel dubbio lascia «Scarta»**;
- un messaggio con «Manda» parte dopo il riavvio; se il suo canale è spento, resta in coda, e il canale non si
  riaccende finché i messaggi fermi in coda non sono stati guardati uno per uno con «Manda adesso» o «Scarta» in
  Impostazioni → «Provider» (capitolo 7, [Messaggi](07-messaggi.md)).

![La parte alta della pagina «Conferma del ripristino»](img/11-conferma-ripristino-desktop.png)

*Figura 11.8 — La parte alta della pagina «Conferma del ripristino»: l'avviso di spegnere la macchina vecchia, da quale
backup vengono i dati, le ore e cosa si riaccende alla conferma. Sotto (fuori dalla figura) ci sono i messaggi in coda e
la casella per CONFERMO.*

Alla conferma email, Telegram e copia remota tornano come erano nel backup. Se però durante l'isolamento il
titolare ha acceso o spento email o Telegram, resta la sua scelta.

Per confermare scrivi **CONFERMO** nella casella e premi «Conferma: questa è ora la macchina vera». Una parola
sbagliata non cambia niente («Conferma non data…»). Se nel frattempo la coda dei messaggi è cambiata, la pagina
chiede di ricontrollare e confermare di nuovo.

La stessa conferma si può dare dalla console:

```
gestrip conferma-ripristino -db /cartella/dei/dati/nuova/gestrip.db
```

Il comando ricorda di spegnere la macchina vecchia, poi per ogni messaggio in coda chiede «manda o scarta?
[Invio = scarta, m = manda]», poi la parola CONFERMO. Se in quella cartella dei dati il giornale delle operazioni è fermo si rifiuta,
come gli altri comandi («Quando i comandi si rifiutano»): prima si risolve il giornale, poi si conferma.

### 4. Riavvio e primo backup

Dopo la conferma **bisogna riavviare GestRip** (o spegnere e riaccendere il PC): il riquadro giallo
diventa «Ripristino confermato: bisogna riavviare GestRip». Solo dopo il riavvio ripartono email, Telegram,
promemoria automatici e backup, e i messaggi lasciati con «Manda» partono.

Fra la conferma e il riavvio «Esegui adesso» dei promemoria non parte ancora. I messaggi che si mettono in coda
in quel tempo (per esempio un avviso mandato a mano) sono fatti dopo la conferma: partono al riavvio, senza
altre domande.

Dopo il riavvio:

- lo storico dei backup è vuoto e il riquadro rosso dice che sulla chiavetta non c'è ancora nessun backup buono.
  Se la chiavetta è configurata, un backup nuovo parte da solo 10 minuti dopo il riavvio, seguito dalla prova
  di ripristino; quando è riuscito il riquadro si spegne;
- i link già mandati ai clienti (conferma o disattivazione dell'email) e agli artigiani continuano a funzionare,
  e anche i QR delle garanzie;
- chi era collegato deve rientrare;
- **il titolare controlla il cestino e la lista:** le buste eliminate per sempre dopo il backup ripristinato
  tornano (di solito nel cestino) e vanno eliminate di nuovo, soprattutto quelle eliminate su richiesta del
  cliente ([capitolo 12](12-cestino-e-conservazione-delle-foto.md), «Ripristino da un backup dopo
  un'eliminazione»).

## Da sapere

- **Le cancellazioni aspettano un backup.** Dopo il passaggio dal programma di prima il
  programma non cancella niente (registro delle azioni oltre i 5 anni, foto in coda da togliere, dettati oltre i
  12 mesi) finché non c'è un backup controllato **sulla chiavetta** fatto **dopo**. Un backup a mano in un'altra
  cartella non basta. Conta l'ultimo backup controllato sulla chiavetta, e solo finché il suo file è ancora lì e
  identico: se la chiavetta viene tolta o cambiata, le cancellazioni si fermano di nuovo. Il ripristino svuota
  lo storico dei backup: dopo un ripristino di quei dati le cancellazioni aspettano il primo backup sulla
  chiavetta della macchina nuova.
- **Cestino e foto vecchie.** La stessa regola vale per eliminare per sempre una busta dal cestino e per la
  compressione e la cancellazione delle foto vecchie: perché serve il backup della notte, per quanto una busta
  eliminata resta nei backup e cosa controllare dopo un ripristino sono nel
  [capitolo 12](12-cestino-e-conservazione-delle-foto.md).
- **Un file portato da fuori non sblocca niente:** `gestrip verifica-backup` controlla un file ma non lo segna fra
  i backup.
- **Foto rovinate:** se il backup trova sul disco una foto il cui contenuto non è più quello salvato, il backup
  vale lo stesso, ma il programma lo segnala (riquadro rosso e pagina Backup).
