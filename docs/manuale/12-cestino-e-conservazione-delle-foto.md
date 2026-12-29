# Cestino e conservazione delle foto

Questo capitolo spiega due cose che servono a non tenere i dati più del necessario:

- il **cestino**, dove va una busta che non serve più: lì si ritrova e si ripristina per un certo numero di giorni,
  poi il titolare può eliminarla per sempre;
- la **conservazione delle foto**, cioè quello che il programma fa da solo, ogni giorno, con le foto delle buste chiuse
  da tanto tempo: prima le comprime, poi le cancella.

Le due cose hanno una regola in comune: **niente si cancella per sempre senza un backup verificato sulla chiavetta**,
fatto dopo il momento che conta. Il backup è spiegato nel [capitolo 11](11-backup-e-ripristino.md); qui si dice perché
serve e cosa succede se non c'è.

**Chi può fare cosa.** Buttare una busta nel cestino, aprire la pagina «🗑 Cestino» e ripristinare una busta: titolare
e dipendente. Eliminare per sempre, cambiare le due impostazioni (Impostazioni → «Cestino» e «Foto») e leggere il
registro attività: **solo il titolare**.

Le schermate sono prese con dati inventati, su un PC di prova senza chiavetta dei backup. La busta con la finestra
scaduta (figura 12.4) e l'avviso della conservazione (figura 12.7) vengono da una copia dei dati di prova preparata
apposta: una busta buttata nel cestino 45 giorni prima e una riga d'avviso nel registro.

## Buttare una busta nel cestino

In fondo alla scheda della busta c'è il pulsante **«🗑 Sposta nel cestino»**. Il programma chiede, per esempio:
«Spostare la busta #0045/26 nel cestino? Resta recuperabile per 30 giorni.» (per una busta senza etichetta il numero è
scritto «N. 45/26»; i giorni sono quelli delle impostazioni, sotto). Se rispondi sì torni alla lista con «Busta
spostata nel cestino.».

![Il pulsante «🗑 Sposta nel cestino» in fondo alla scheda](img/12-scheda-cestino-telefono.png)

*Figura 12.1 — In fondo alla scheda della busta, sul telefono, il pulsante «🗑 Sposta nel cestino».*

Da quel momento la busta **sparisce** da tutto il lavoro di ogni giorno: dalla lista e dalla ricerca, dai contatori,
dalla campanella, dai promemoria automatici. Il link del cliente non si apre più. La busta però non è cancellata: è
tutta lì, nel cestino, con foto, firme e messaggi.

Due cose vanno via subito e **non tornano** nemmeno ripristinando la busta:

- il **dettato** della busta conservato dalla raccolta dei dettati ([capitolo 10](10-dettato-ai-e-stima-dei-tempi.md));
- le **notifiche Telegram** del cliente per quella busta: se la busta torna, il cliente le deve riaccendere dalla sua
  pagina.

Le buste arrivate già nel cestino dal programma di prima perdono il loro dettato al primo giro della notte dopo il primo
backup verificato.

## La pagina «🗑 Cestino»: ritrovare e ripristinare

La pagina **«🗑 Cestino»** è nel menu ☰. In alto dice per quanti giorni una busta buttata resta recuperabile; sotto
c'è l'elenco delle buste nel cestino, dalla più recente. Per ognuna:

- il numero e la descrizione, lo stato che aveva e quando è stata buttata («cestinato il …»);
- a destra i **giorni che restano**, contati sui giorni di calendario (non sulle ore): una busta buttata oggi con la
  durata di 30 giorni mostra 30, domani 29, e così via;
- a zero compare **«Finestra scaduta»**. La busta **non sparisce da sola**: resta nel cestino, intera, finché il
  titolare non decide di eliminarla (più avanti);
- il pulsante **«↩ Ripristina»**.

Se il cestino è vuoto la pagina dice «Il cestino è vuoto.».

![La pagina «🗑 Cestino» con una busta appena buttata](img/12-cestino-telefono.png)

*Figura 12.2 — La pagina «🗑 Cestino» sul telefono con una busta appena buttata: i giorni che restano e «↩ Ripristina».*

**Ripristinare.** «↩ Ripristina» chiede «Riportare questo elemento fra quelli attivi?»; se rispondi sì la pagina dice
«Ripristinato.» e la busta torna com'era nella lista, nella ricerca e nei contatori. Si può ripristinare anche dopo
la finestra, finché la busta non è stata eliminata per sempre. Restano persi il dettato e le notifiche Telegram
(sopra). Se il ripristino non riesce (per esempio la busta è già stata ripristinata da un altro telefono), in cima alla
pagina compare in rosso «Busta non ripristinata.» e non cambia niente.

La pagina non ha il link alla scheda: per guardare la busta, prima la si ripristina.

## Per quanti giorni: Impostazioni → «Cestino»

Il titolare sceglie la durata nella scheda **«Cestino»** delle Impostazioni: il campo **«Giorni di recupero»**, da 1
a 365. Se non lo cambi vale **30**. «Salva» risponde «Impostazioni salvate.»; un numero fuori dai limiti non si salva
e sotto il campo compare «deve essere fra 1 e 365 giorni».

![La scheda «Cestino» delle Impostazioni](img/12-impostazioni-cestino-desktop.png)

*Figura 12.3 — Impostazioni → «Cestino»: «Giorni di recupero» con il valore di partenza, 30.*

- Il numero nuovo vale subito, sia nella pagina «🗑 Cestino» sia nella domanda di «Sposta nel cestino», anche per le
  buste già nel cestino: i giorni si contano sempre dal giorno in cui la busta è stata buttata.
- **Cambiare i giorni non cancella niente.** Cambia solo da quando una busta si potrà eliminare. Anche con 1 giorno,
  la busta resta nel cestino finché il titolare non la elimina.
- Ogni salvataggio resta nel registro attività, anche se il numero è lo stesso.

## Eliminare una busta per sempre

Quando una busta ha la finestra scaduta («Finestra scaduta», zero giorni), il titolare vede accanto a «↩ Ripristina»
il pulsante rosso **«Elimina definitivamente»**. Il dipendente non lo vede mai.

Il programma chiede: «Eliminare definitivamente questo elemento? Un backup verificato è obbligatorio e l'operazione non
può essere annullata.» Se rispondi sì e tutto è in regola, la riga sparisce e la pagina dice «Eliminato
definitivamente.».

![Una busta con la finestra scaduta, «Elimina definitivamente» e il rifiuto](img/12-cestino-scaduta-telefono.png)

*Figura 12.4 — Sul telefono del titolare, una busta nel cestino da 45 giorni: «Finestra scaduta» ed «Elimina
definitivamente». Qui il clic è stato rifiutato con «Serve un backup verificato dopo il cestinamento.», perché sul PC di
prova non c'è un backup verificato (vedi «Se l'eliminazione non riesce»); la busta resta nel cestino.*

Il programma **non elimina mai niente da solo** quando la finestra scade: è sempre un gesto del titolare.

### Perché serve il backup della notte

Prima di eliminare, il programma controlla che sulla **chiavetta dei backup** ci sia un **backup verificato fatto dopo**
che la busta è andata nel cestino, e che quel file sia ancora lì e identico. Il motivo: se ti sbagli, la busta esiste
ancora dentro quel backup (per quanto tempo lo dice la sezione dopo), e si può recuperare.

In pratica: **una busta buttata oggi si può eliminare solo dopo il backup di stanotte**, e comunque solo a finestra
scaduta. Con la durata di 30 giorni, se i backup della notte riescono, non c'è niente da aspettare: quando la finestra
scade il backup c'è già.

Se il backup non c'è, l'eliminazione **non si fa** e la busta resta nel cestino, intera. Basta riprovare quando il
problema è sistemato (di solito dopo il backup della notte). Non c'è niente da rimettere a posto.

- Conta solo il backup **sulla chiavetta**: un backup fatto a mano in un'altra cartella non basta.
- Se la chiavetta è stata tolta o cambiata, non si elimina niente finché non torna la stessa chiavetta o finché non c'è
  un backup nuovo.
- **Dopo il passaggio dal programma di prima** serve anche un backup fatto dopo il passaggio. Le buste arrivate già nel
  cestino tengono la data in cui erano state buttate nel programma di prima: molte saranno eliminabili subito dopo il
  primo backup verificato.
- **Dopo un ripristino** (capitolo 11) lo storico dei backup è vuoto: la copia ripristinata non elimina niente finché
  non ha fatto il suo primo backup sulla chiavetta.

### Se l'eliminazione non riesce

La busta resta sempre nel cestino. La pagina dice perché:

| La pagina dice… | Cosa vuol dire | Cosa fare |
|---|---|---|
| «La finestra non è ancora scaduta.» | Mancano ancora dei giorni. | Aspetta che la riga dica «Finestra scaduta». |
| «Serve un backup verificato dopo il cestinamento.» | Sulla chiavetta non c'è nessun backup verificato. | Controlla la pagina Impostazioni → «Backup» (capitolo 11) e riprova dopo il backup della notte. |
| «Il backup verificato precede il cestinamento.» | L'ultimo backup è di prima che la busta andasse nel cestino. | Aspetta il backup della notte e riprova. |
| «Il backup non è verificabile.» | Il file dell'ultimo backup non c'è più o è cambiato (chiavetta tolta o cambiata), oppure l'orologio del PC non torna. | Rimetti la chiavetta e premi «Esegui adesso» nella pagina Backup; se continua, chiedi assistenza. |
| «È in corso un backup: riprova fra qualche minuto.» | Il backup sta leggendo le foto proprio in quel momento. | Riprova fra qualche minuto. |
| «Questa busta ha un file con un nome non valido e non si può eliminare. Avvisa chi ti segue il programma.» | Un file della busta, arrivato con il programma di prima, ha un nome rovinato. | Avvisa chi ti segue il programma. |
| «Eliminazione non riuscita: avvisa chi ti segue il programma.» | Un guasto del programma o dei dati (per esempio dati arrivati rovinati dal programma di prima). | Avvisa chi ti segue il programma. |

### Cosa va via e cosa resta

Con l'eliminazione va via **tutto quello che riguarda la busta**: i dati, le foto, le firme, i messaggi, gli avvisi
ancora in coda, le notifiche Telegram e il dettato. Va via anche il **cliente**, se non ha altre buste (contano anche
quelle nel cestino), e con lui la sua opposizione alla raccolta dei dettati: se tornasse, sarebbe un cliente nuovo.

Restano:

- le righe del **Registro Emergenza**, senza più la busta;
- la riga del **registro attività** che dice che la busta è stata eliminata, quando e con quale backup;
- i file usati anche da qualcos'altro (per esempio una foto condivisa con un'altra busta): se ne vanno solo quando
  nessuno li usa più.

Il vecchio link del cliente di una busta eliminata non apre mai un'altra busta. Per esempio, il link di una busta
«0046/26» arrivata dal programma di prima non apre la busta «46/26» di un altro cliente: chi lo apre legge «Riparazione
non disponibile». Lo stesso per le foto e per i vecchi link degli artigiani.

## Per quanto resta nei backup una busta eliminata

Eliminare una busta non tocca i backup già fatti: la busta resta dentro i backup fatti prima dell'eliminazione. Con la
rotazione del capitolo 11 (gli ultimi **7 backup giornalieri** e un backup a settimana per le **4 settimane** prima)
quei backup se ne vanno uno dopo l'altro: dopo **circa 5 settimane** la busta non c'è più in nessun backup, né sulla
chiavetta né sulla copia remota. Fanno eccezione i backup di prima di un ritorno alla versione precedente, che restano di
solito 3 o 4 mesi (capitolo 11).

È voluto: chi elimina una busta lo fa apposta, spesso perché il cliente lo ha chiesto, e i suoi dati non devono restare
in giro per sempre. Ma vuol dire anche che **chi si accorge di un errore dopo più di un mese rischia di non ritrovare più la busta**.

Un backup fatto a mano in un'altra cartella (`gestrip backup -cartella`, capitolo 11) non si cancella mai da solo: se
c'è, la busta resta lì dentro finché qualcuno non lo toglie.

Lo stesso vale per le foto compresse o cancellate dalla conservazione (sotto): l'originale resta nei backup per qualche
settimana, poi non c'è più.

## Ripristino da un backup dopo un'eliminazione

Se un giorno si ripristinano i dati da un backup (capitolo 11), le buste tornano **come erano nel momento del
backup**. Una busta eliminata dopo quel backup quindi **torna**, con le sue foto:

- di solito torna **nel cestino**, perché per eliminarla serviva un backup fatto dopo che era stata buttata;
- se il backup ripristinato è di prima ancora che la busta finisse nel cestino, torna **fra le buste attive**.

Il programma non lo può sapere da solo: la riga che diceva «eliminata» stava nei dati più nuovi, che il ripristino non
ha. Per questo, **dopo un ripristino, il titolare controlla il cestino e la lista e rielimina quello che aveva
eliminato**, soprattutto le buste eliminate su richiesta del cliente. Dopo la conferma del ripristino e il primo backup
sulla macchina nuova, una busta tornata nel cestino con la finestra già scaduta si può eliminare di nuovo subito.

Le foto compresse o cancellate dalla conservazione tornano anche loro come erano nel backup: la conservazione le
ritratta da sola nei giorni dopo.

## Le foto vecchie: la conservazione

Le foto occupano spazio, e quelle di una busta chiusa da tanto non servono più tutti i giorni. Per questo il programma,
da solo, **una volta al giorno**, guarda le foto delle buste **consegnate, annullate o chiuse** e:

1. dopo **12 mesi** dalla chiusura le **comprime** (le rende più leggere);
2. dopo **24 mesi** dalla chiusura le **cancella** per sempre.

I mesi si cambiano nelle impostazioni (sotto). Qualche regola che vale sempre:

- contano solo le buste chiuse; **le buste ancora aperte e quelle nel cestino non si toccano**;
- **una busta riaperta riparte da zero**: i mesi si contano di nuovo dal giorno in cui si richiude;
- il giorno si conta sul calendario: una busta chiusa il 31 marzo, con 12 mesi, arriva al 31 marzo dell'anno dopo; se
  quel giorno nel mese non c'è (per esempio 29 febbraio in un anno normale), vale l'ultimo giorno del mese;
- **le firme di consegna, i documenti e le foto delle vendite non si toccano mai**: la conservazione guarda solo le foto
  delle buste;
- per le buste arrivate dal programma di prima, i mesi si contano come li contava già il programma di prima: il
  passaggio non li fa ripartire, e una foto già compressa là non si comprime di nuovo;
- dopo il passaggio dal programma di prima la conservazione non fa niente finché non c'è il primo backup verificato.

### Il backup prima di tutto

Come per il cestino, la conservazione **non comprime e non cancella niente senza un backup verificato sulla
chiavetta fatto dopo l'ultima modifica della foto e della busta**. Così l'originale resta dentro quel backup per
qualche settimana (sezione «Per quanto resta nei backup»).

Senza backup (chiavetta tolta, nessun backup recente, copia appena ripristinata) la conservazione aspetta e riprova da
sola. Non serve fare niente, se non sistemare il backup.

### La compressione (dopo 12 mesi)

La foto si riscrive **più leggera**, nello stesso formato (JPEG, PNG o WebP), con il lato lungo al massimo di **1280
pixel** e **senza i dati nascosti** che il telefono mette nella foto (la posizione, il modello del telefono). Se la foto
compressa non viene più leggera, resta com'è.

A schermo la foto si vede ancora bene, ma non si può più ingrandire come l'originale. Una foto si comprime una volta
sola. Ogni foto compressa resta nel registro attività, con il peso di prima e di dopo.

### La cancellazione (dopo 24 mesi)

La foto se ne va per sempre dalla busta e dal disco. La busta resta, con tutti i suoi dati; mancano solo le foto. Ogni
foto cancellata resta nel registro attività.

### I file che nessuno usa più (file orfani)

Quando si toglie una foto dalla scheda («Elimina foto»), la foto sparisce subito dalla busta, ma il suo **file** resta
sul disco finché sulla chiavetta non c'è un backup verificato fatto dopo che quel file era stato salvato. Poi va via da
solo, nello stesso giro di ogni giorno. Così, se ti sei sbagliato, la foto è ancora dentro quel backup per qualche
settimana.

Lo stesso vale per i file rimasti senza busta da un caricamento o da una compressione non finiti. Un file usato da
qualcos'altro (un'altra busta, una firma, una vendita, il logo del negozio, un documento) non si tocca mai. Ogni file
tolto resta nel registro attività.

### Foto e file guasti, archivio che manca

Una foto che **non si riesce a comprimere** (il file manca, è rovinato o non è una foto valida) non blocca le altre: quel
giorno si salta e resta com'è, e il registro attività lo dice con un avviso sulla busta (al massimo uno al giorno per
foto), con la riga: «Conservazione delle foto: una foto di questa busta non si è potuta comprimere (il file manca, è
rovinato o non è una foto valida), quindi oggi è stata saltata e resta com'è. Si riprova domani; se l'avviso torna,
avvisa chi ti segue il programma.»

Lo stesso per un **file non più usato** che è rovinato o sparito: non si toglie, e il registro lo dice con la riga:
«Conservazione delle foto: un file che nessuna busta usa più è rovinato o è sparito, quindi oggi non è stato tolto. Si
riprova domani; se l'avviso torna, avvisa chi ti segue il programma.»

Il giorno dopo il programma riprova. **Se l'avviso torna tutti i giorni, avvisa chi ti segue il programma.** Una foto
che non si comprime, arrivata ai mesi della cancellazione, si cancella come le altre.

Se invece **mancano tanti file insieme** (come se l'archivio delle foto fosse vuoto o il disco delle foto non fosse
collegato), il programma non scrive un avviso per ogni foto: **ferma la conservazione per quel giorno**, non comprime e
non toglie niente, e scrive un solo avviso nel registro attività, con la riga: «Conservazione delle foto: mancano molti
file delle foto, come se l'archivio fosse vuoto o il disco delle foto non fosse collegato, quindi oggi la conservazione
si è fermata e le foto restano come sono. Si riprova domani; controlla il disco e, se l'avviso torna, avvisa chi ti
segue il programma.» La riga è la stessa sia quando la cartella dell'archivio non c'è proprio, sia quando mancano troppi
file. Il giorno dopo riprova da capo. In questo caso controlla il disco e, se l'avviso torna, avvisa chi ti segue il
programma.

Questi avvisi cominciano tutti con «Conservazione delle foto:» e dicono cosa è successo, che il programma riprova
domani e quando avvisare chi ti segue il programma.

## Impostazioni → «Foto»

Il titolare sceglie i mesi nella scheda **«Foto»** delle Impostazioni, nella pagina «Ritenzione foto»:

- **«Comprimi dopo (mesi)»**: 12 se non lo cambi;
- **«Elimina dopo (mesi)»**: 24 se non lo cambi.

Tutti e due da 1 a 120 mesi, contati dalla chiusura della busta. La cancellazione deve venire **dopo** la compressione:
altrimenti sotto il campo compare «deve essere maggiore della soglia di compressione». «Salva» risponde «Politica
salvata.» e il registro attività annota ogni salvataggio, con i valori di prima e quelli nuovi.

![La scheda «Foto» delle Impostazioni](img/12-impostazioni-foto-desktop.png)

*Figura 12.5 — Impostazioni → «Foto», pagina «Ritenzione foto»: «Comprimi dopo (mesi)» 12 ed «Elimina dopo (mesi)» 24.*

- **Cambiare i mesi non fa niente subito**: le foto si comprimono o si cancellano al giro successivo della
  conservazione, di solito il giorno dopo, sempre con il backup.
- Se un giorno il valore salvato di «Elimina dopo (mesi)» risulta rovinato, il programma **non cancella nessuna foto**
  (e non toglie nessun file non più usato) finché non lo sistemi; la compressione invece va avanti. Il registro attività
  lo dice una volta al giorno con la riga: «Conservazione delle foto: il valore salvato di «Elimina dopo (mesi)» non è
  valido, quindi oggi nessuna foto è stata cancellata. Apri Impostazioni → Foto e salva di nuovo.» Basta aprire la
  pagina «Foto» e premere «Salva».

## Dove leggere gli avvisi: il registro attività

Il **registro attività** (menu ☰ → «Registro attività», solo il titolare) elenca le operazioni del programma e delle
persone: quando, chi, quale azione, su cosa e con quale esito. Si filtra per **Attore** (chi l'ha fatta), per
**Azione** e per **Periodo** (gli ultimi 7, 30, 90 o 365 giorni).

![Il registro attività filtrato sulle buste buttate nel cestino](img/12-registro-cestino-desktop.png)

*Figura 12.6 — Il registro attività con il filtro «Azione» su `repair.trashed`: la busta buttata nel cestino, chi l'ha
buttata e quando.*

Il lavoro di ogni giorno della conservazione ha come attore **`retention`**: scegliendolo in «Attore» si vede tutto
quello che la conservazione ha fatto. Gli **avvisi** della conservazione (le righe con l'esito `skipped`) nella colonna
«Azione» mostrano direttamente il loro testo, che comincia con «Conservazione delle foto:». Gli avvisi stanno solo qui:
non accendono il riquadro rosso e non mandano email né messaggi.

![Il registro attività con l'avviso della conservazione](img/12-registro-conservazione-desktop.png)

*Figura 12.7 — Il registro attività con «Attore» su `retention`: un avviso della conservazione delle foto (qui quello
del valore di «Elimina dopo (mesi)» non valido), con il suo testo nella colonna «Azione».*

Nell'elenco «Azione» le azioni hanno il loro nome tecnico. Quelle di questo capitolo:

| Azione | Cosa è successo |
|---|---|
| `repair.trashed` | Una busta è andata nel cestino. |
| `repair.restored` | Una busta è stata ripristinata dal cestino. |
| `repair.purged` | Una busta è stata eliminata per sempre (con l'impronta e l'ora del backup che lo ha permesso). |
| `trash.configured` | Sono stati salvati i «Giorni di recupero». |
| `photo_retention.configured` | Sono stati salvati i mesi della pagina «Foto». |
| `repair.photo_compressed` | Una foto è stata compressa (con il peso di prima e di dopo). |
| `repair.photo_retention_deleted` | Una foto è stata cancellata dalla conservazione. |
| `media.orphan_queued` | Un file che nessuno usava più è stato tolto. |
| `photo_retention.deletion_skipped` | Avviso: il valore di «Elimina dopo (mesi)» è rovinato, oggi nessuna cancellazione. |
| `photo_retention.compression_skipped` | Avviso: una foto non si è potuta comprimere ed è stata saltata. |
| `media.orphan_skipped` | Avviso: un file non più usato è rovinato o sparito e non è stato tolto. |
| `photo_retention.media_missing` | Avviso: mancano molti file delle foto, oggi la conservazione si è fermata. |

## Da sapere

- **Cestino e conservazione aspettano il backup** della chiavetta, come le altre cancellazioni del programma (capitolo
  11, «Da sapere»). Se la chiavetta manca da giorni, la pagina Backup e il riquadro rosso lo dicono: sistemato il
  backup, tutto riparte da solo.
- **Una busta nel cestino non è persa**: la si ripristina finché non è eliminata, anche dopo la finestra.
- **Un'eliminazione non si annulla dal programma.** L'unica strada è un backup fatto prima, entro circa 5 settimane (di
  solito 3 o 4 mesi per i backup di prima di un ritorno alla versione precedente, capitolo 11), e un ripristino di tutti i
  dati: si perderebbe tutto il lavoro fatto dopo quel backup.
