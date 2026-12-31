# Aggiornamenti e modelli dell'AI

Questo capitolo spiega come GestRip passa a una versione nuova e come si torna a quella di prima:

- la **versione del programma** e il **pacchetto firmato** con cui arriva una versione nuova, da internet o da chiavetta;
- la pagina **Impostazioni → «Aggiornamenti»**, dove il titolare vede tutto e prenota **«Aggiorna stanotte»**;
- cosa succede **di notte** e cosa fa GestRip da solo **se qualcosa va storto**;
- come si **torna alla versione di prima**, dalla pagina «Torna alla versione di prima» o dalla console;
- i **comandi da dare sul PC** per gli aggiornamenti e per i **modelli dell'AI**, per chi gestisce l'installazione.

**Chi può fare cosa.**

- **Solo il titolare:** la pagina «Aggiornamenti», il riquadro azzurro «C'è un aggiornamento di GestRip», il riquadro
  dei dati messi da parte, la pagina «Torna alla versione di prima», «Aggiorna stanotte», «Torna indietro stanotte» e i
  loro annullamenti. Il dipendente non vede la voce «Impostazioni» nel menu ☰ e non vede questi riquadri.
- **Chi ti aiuta con GestRip** (chi gestisce l'installazione): i comandi da dare sul PC (in fondo al capitolo). Si lanciano dalla
  **console** con l'utente del servizio, mai da root, come quelli del [capitolo 11](11-backup-e-ripristino.md).
- **Il personale** non deve fare niente: gli aggiornamenti si fanno a negozio chiuso.

Le schermate di questo capitolo sono poche: mostrano alcune righe e riquadri della pagina «Aggiornamenti» e della pagina
«Torna alla versione di prima», fotografati su un PC di prova. Le altre (la pagina intera, le prenotazioni, il riquadro
azzurro e quello dei dati messi da parte) arriveranno con un aggiornamento del manuale.

## La versione del programma e il pacchetto firmato

Ogni GestRip ha un numero di **versione**, per esempio `1.3.0`. Le versioni di prova hanno in fondo `-beta.` e un
numero, per esempio `1.3.0-beta.2`. La versione in uso si legge nella pagina «Aggiornamenti», alla riga «Versione di
adesso».

Una versione nuova arriva in un **pacchetto firmato**: una cartella con il programma nuovo, l'elenco dei suoi file e
una firma fatta da chi prepara le versioni. Prima di installare qualsiasi cosa GestRip controlla la firma e ogni file:
un pacchetto toccato da qualcuno, anche di un solo byte, si rifiuta.

Alcune regole valgono sempre, da internet come da chiavetta:

- **non si torna mai a una versione più vecchia con un aggiornamento.** Un pacchetto con la stessa versione di quella
  installata, o più vecchio, si rifiuta. Si rifiuta anche una versione che era già stata installata e poi tolta
  tornando indietro: per riprovare serve una versione ancora più nuova. Per tornare indietro c'è solo la strada
  apposta, spiegata più sotto in «Tornare alla versione di prima»;
- **il canale.** Ogni PC sta su un canale, **stabile** o **beta**, che sceglie chi installa. Un PC sul canale stabile
  installa solo versioni stabili, mai una beta, nemmeno da chiavetta; un PC sul canale beta le accetta tutte e due;
- **solo a negozio chiuso.** L'installazione non parte mai mentre il negozio è aperto (vedi «Cosa succede di notte»).

### Da internet o da chiavetta

**Da internet.** Se chi installa ha scritto l'indirizzo del server degli aggiornamenti, una volta al giorno, fra le
07:00 e le 20:00, GestRip guarda se c'è una versione nuova sul suo canale. Se c'è, la scarica e la controlla da solo,
ma **non la installa**: la tiene pronta e lo dice al titolare. Senza l'indirizzo GestRip non si collega mai al server
degli aggiornamenti.

**Da chiavetta.** Chi ti aiuta con GestRip può portare il pacchetto su una chiavetta e installarlo dalla console con
`gestrip aggiorna` (più sotto, «Per chi ti aiuta con GestRip: i comandi degli aggiornamenti»). Valgono le stesse regole.

### L'avviso «C'è un aggiornamento»

Quando una versione nuova è scaricata e controllata, il titolare vede in alto, sulle pagine interne, il riquadro
azzurro **«⬆ C'è un aggiornamento di GestRip»**: «La versione … (canale …) è già scaricata e controllata. Per
installarla apri la pagina Aggiornamenti e premi «Aggiorna stanotte».», con il link «Apri Impostazioni →
Aggiornamenti». Il riquadro resta finché la versione pronta c'è; non ha pulsanti.

## La pagina «Aggiornamenti» (solo il titolare)

Dal menu ☰ tocca «Impostazioni» e la scheda **«Aggiornamenti»**. La pagina dice come stanno gli aggiornamenti di
questo PC; l'unica cosa che si fa da qui è prenotare (o annullare) l'aggiornamento notturno. In fondo lo ricorda: «Da
qui si prenota soltanto l'aggiornamento notturno: il resto si guarda e non cambia.».

Le righe in alto:

- **«Versione di adesso»**: la versione in uso;
- **«Canale»**: `stabile` o `beta`;
- **«Server degli aggiornamenti»**: «impostato» o «non impostato». L'indirizzo non si mostra;
- **«Controllo giornaliero»**: «acceso», oppure «spento:» con il motivo, per esempio «manca l'indirizzo del server
  degli aggiornamenti (lo imposta chi ti aiuta con GestRip)» o «il programma non ha ancora le chiavi per controllare le firme degli
  aggiornamenti»;
- **«Ultimo controllo»**: quando GestRip ha guardato l'ultima volta e com'è andata («fatto, c'è la versione …», «fatto,
  nessuna versione nuova», «non riuscito (rete, server o disco): si riprova più tardi»), oppure «non ancora fatto da
  quando GestRip è partito»;
- **«Versione nuova»**: «nessuna», oppure la versione pronta con il suo canale, «già scaricata e controllata.»;
- **«Ultima operazione del giornale»**: l'ultimo aggiornamento o ritorno, con le versioni, la data e l'esito, per
  esempio «riuscita» o «fallita con ritorno indietro pulito»; «nessuna operazione registrata» se non ce ne sono state.
  Qui, la mattina dopo, si legge com'è andata la notte;
- **«Ultimo scambio dell'aiutante»**: lo stesso visto dal programma che cambia la versione (l'**aiutante**), per esempio
  «riuscito», «tornato da solo alla versione di prima, perché la nuova non rispondeva» o «non riuscito: serve
  chi ti aiuta con GestRip». Se dice «il file di stato dell'aiutante degli aggiornamenti non si legge: chiedi a chi ti aiuta con GestRip», GestRip
  lavora ma non si aggiorna finché quel file non è stato sistemato. Dopo, la riga dice «sistemato a mano da chi ti aiuta con GestRip. Puoi aggiornare;
  non puoi tornare alla versione di prima.»: resta così fino al prossimo aggiornamento, e non c'è niente da fare;
- **«Versioni tenute»**: le versioni rimaste sul PC, con «(quella in uso)» accanto a quella in uso.

**«Risolta a mano da chi ti aiuta con GestRip».** Se un'operazione si era fermata a metà e chi ti aiuta con GestRip l'ha sbloccata (più sotto, «Se
GestRip non parte: il giornale fermo»), la riga «Ultima operazione del giornale» dice «Risolta a mano da chi ti aiuta con GestRip il …
alle …» con la data e l'ora, e tra parentesi, se si sa, l'operazione che era rimasta a metà: «(era: aggiornamento da …
a …)». Vuol dire che chi ti aiuta con GestRip ha controllato e rimesso a posto: non c'è niente da fare.

![La riga «Ultima operazione del giornale» con «Risolta a mano da chi ti aiuta con GestRip»](img/15-giornale-risolto-desktop.png)

*Figura 15.1 — La riga «Ultima operazione del giornale» dopo l'intervento di chi ti aiuta con GestRip: «Risolta a mano da chi ti aiuta con GestRip il
15/03/2026 alle 09:10», e tra parentesi l'aggiornamento rimasto a metà la sera prima, «(era: aggiornamento da 1.3.0 a
1.4.0)». Le versioni sono di prova.*

Sotto ci sono, quando servono, i riquadri **«Aggiorna stanotte»** e **«Torna indietro stanotte»** (le prossime
sezioni) e il link **«Torna alla versione di prima»**: compare solo se c'è un aggiornamento da disfare.

### Lo spazio delle copie e dei dati messi da parte

Il riquadro **«Spazio occupato da copie e dati messi da parte»** dice quanto disco occupano le copie del database
fatte prima degli aggiornamenti e delle migrazioni, e i **dati messi da parte** (quelli scritti da una versione che poi
è stata tolta: più sotto, «Cosa succede di notte»). Per ogni gruppo di dati messi da parte c'è il giorno in cui si
cancella, per esempio «si cancella il 15/03/2027». Finché l'avviso non è partito la data non è ancora fissata e la
riga dice «si cancella non prima del … (l'avviso arriva 14 giorni prima)».

Le versioni vecchie del programma le toglie l'aiutante dello scambio all'inizio di ogni aggiornamento o ritorno: ne
tiene **3**, compresa quella in uso (più sotto, «La pulizia delle versioni vecchie»). Il resto lo pulisce GestRip da
solo una volta al giorno, fra le 07:00 e le 20:00:

- tiene le ultime **3** copie del database fatte prima degli aggiornamenti;
- i dati messi da parte li tiene **90 giorni**. Si cancellano solo dopo che l'avviso al titolare è stato visibile per
  almeno **14 giorni**: se il PC è rimasto spento, l'avviso compare alla riaccensione e la cancellazione arriva 14
  giorni dopo.

Dal 14° giorno prima, sulle pagine interne il titolare vede il riquadro **«⚠ Dati messi da parte da un aggiornamento:
cancellazione vicina»**, con una riga per gruppo: «I dati … saranno cancellati il …. Se servono, chiama chi ti aiuta con GestRip prima
del ….». **Se quei dati servono, chiama chi ti aiuta con GestRip prima di quella data.** Il riquadro ha solo il link alla pagina
«Aggiornamenti», nessun pulsante.

Le foto cancellate dal programma (per la conservazione o dal cestino, capitolo 12) restano sul disco nei dati messi da
parte finché quei dati non si cancellano.

Se chi installa toglie l'indirizzo del server degli aggiornamenti, la versione già scaricata si cancella.

## «Aggiorna stanotte» e «Annulla la prenotazione»

Quando c'è una versione nuova già scaricata, la pagina «Aggiornamenti» ha il riquadro **«Aggiorna stanotte»**:
«Installa la versione … stasera alle 23:00, a negozio chiuso: prima un backup verificato sulla chiavetta, poi
l'installazione. Lascia il PC acceso stanotte: se è spento, quella notte l'aggiornamento non parte e si riprova la notte
dopo.» Dalle 23:00 in poi, al posto di «stasera» la pagina dice «domani sera».

1. Premi **«Aggiorna stanotte»**. La pagina conferma: «Aggiornamento alla versione … prenotato per stasera alle 23:00.
   …».
2. Nel riquadro compare «Prenotato per stasera alle 23:00: aggiornamento alla versione … (prenotato da … il … alle …).»
   e, in grassetto, **«Lascia il PC acceso stanotte»**.
3. **Lascia il PC acceso** e **la chiavetta dei backup inserita**: alle 23:00 GestRip fa prima un backup verificato
   sulla chiavetta, poi installa. Se il PC è spento, quella notte salta e si riprova la notte dopo.
4. La mattina dopo il risultato è nella riga «Ultima operazione del giornale».

Finché l'aggiornamento non è partito si può premere **«Annulla la prenotazione»**: «Prenotazione annullata:
l'aggiornamento non parte.».

Si prenota **una cosa per notte**. Se c'è già il ritorno alla versione di prima prenotato, il riquadro dice «C'è il
ritorno alla versione di prima prenotato: si fa una cosa per notte. Per aggiornare annulla prima il ritorno.».

**«Non partito stanotte».** Se una notte l'aggiornamento non è partito (per esempio perché mancava la chiavetta o
un'altra operazione era in corso), il riquadro dice «Non partito stanotte:» con il motivo e «La prenotazione resta: si
riprova la notte dopo alle 23:00.». Non serve fare niente, a parte togliere il motivo (per esempio rimettere la
chiavetta).

**«Decaduta».** La prenotazione decade, e non riparte più da sola, se nel frattempo la versione è cambiata o il
pacchetto non c'è più, o se GestRip è fermo e serve chi ti aiuta con GestRip («il giornale delle operazioni è fermo: serve chi ti aiuta con GestRip;
dopo, prenota di nuovo»). Il riquadro dice «Decaduta:» con il motivo e «Non si aggiorna: per aggiornare va prenotato di
nuovo.». Se la versione è ancora pronta, il pulsante «Aggiorna stanotte» torna e si prenota di nuovo. Se
invece il motivo dice che il pacchetto è difettoso, prenotare di nuovo la stessa versione non serve: ne va chiesta una
corretta a chi ti aiuta con GestRip.

![Il riquadro «Aggiorna stanotte» con una prenotazione decaduta](img/15-decaduta-desktop.png)

*Figura 15.2 — Il riquadro «Aggiorna stanotte» con una prenotazione decaduta: alle 23:00 il pacchetto della versione
prenotata non c'era più, quindi «Decaduta:» con il motivo, il giorno e l'ora, e «Non si aggiorna: per aggiornare va
prenotato di nuovo.». Qui non c'è il pulsante «Aggiorna stanotte» perché sul PC di prova non si prenota.*

## Cosa succede di notte e se qualcosa va storto

### L'aggiornamento

All'ora prenotata (o quando chi ti aiuta con GestRip lancia `gestrip aggiorna`) GestRip:

1. controlla di nuovo il pacchetto;
2. fa un **backup verificato sulla chiavetta** (capitolo 11): senza chiavetta configurata e inserita non aggiorna;
3. passa il lavoro all'aiutante dello scambio, che controlla che ci sia posto sul disco per una copia del database (se
   manca, non tocca niente e GestRip resta com'era), poi ferma GestRip per qualche minuto, mette da parte la copia del
   database com'è adesso e avvia la versione nuova;
4. aspetta che la versione nuova risponda. Se risponde, l'aggiornamento è riuscito.

Se il negozio apre mentre fa il backup, si ferma lì e lo dice: «rimandato: negozio aperto, nulla cambiato (il backup
fatto resta; si può riprovare a negozio chiuso)». Se dopo il backup il negozio apre fra poco, dice «rimandato: il negozio
apre fra poco, nulla cambiato (il backup fatto resta; si può riprovare a negozio chiuso)».

Ogni passo è scritto nel **giornale delle operazioni**, un file in cui GestRip annota cosa sta facendo, così dopo un
blackout sa dove si era fermato.

### Se manca la corrente durante un aggiornamento o un ritorno

Se all'accensione il PC chiede la **password del disco**, scrivila: finché nessuno la scrive GestRip resta spento, e i 20 minuti qui sotto si contano da quel momento.

**Riaccendi il PC e aspetta 20 minuti**, senza dare comandi e senza spostare file. Intanto nel browser si può vedere la pagina
«GestRip è fermo», o per qualche momento niente. GestRip controlla da solo a che punto era:

- se i dati non erano ancora stati toccati, **riparte da solo** con la versione di prima;
- se stava provando la versione nuova, la riavvia e la controlla. Se risponde, l'aggiornamento è finito e i dati ci sono tutti. Se
  non risponde, torna da sola alla versione di prima solo se la nuova non si era mai aperta prima dell'interruzione: se si
  era aperta qualcuno può averci lavorato, e GestRip resta fermo;
- se aveva già deciso di tornare alla versione di prima, finisce il ritorno, tranne quando si è fermato proprio mentre spostava i dati;
- se l'operazione era già finita, riparte e tiene il risultato: la versione nuova, o quella a cui era tornato;
- in tutti gli altri casi, o se ha anche un solo dubbio, **resta fermo** e non tocca niente (sezione «Se GestRip non parte:
  il giornale fermo»).

Vale lo stesso se il PC viene spento o riavviato normalmente mentre GestRip controlla la versione nuova, o quella di prima dopo un
ritorno. Se invece stava rimettendo la versione nuova dopo un ritorno non riuscito, o se la versione di prima è troppo vecchia per saperlo
fare, resta fermo: chiama chi ti aiuta con GestRip.

Quando riparte, nella pagina «Aggiornamenti» la riga «Ultima operazione del giornale» dice «Si è interrotto, di solito
perché è mancata la corrente.» e com'è finita. Se l'operazione non è stata fatta, dice anche se si può riprovare. Se era
prenotata per la notte, **non riparte da sola**: se serve ancora, prenotala di nuovo.

### Il ritorno automatico alla versione di prima

Se la versione nuova **non risponde**, GestRip **torna da solo alla versione di prima**, con il database com'era prima
dell'aggiornamento. Il negozio la mattina trova il programma di sempre; la pagina «Aggiornamenti» dice, nella riga
«Ultimo scambio dell'aiutante», «tornato da solo alla versione di prima, perché la nuova non rispondeva».

- Le scritture fatte dalla versione nuova nel frattempo **non si perdono**: restano in un file `gestrip.db.dopo-…` nella
  cartella dei dati, **da non cancellare**. Se servono, le recupera chi ti aiuta con GestRip.
- Dopo il ritorno **tutti devono rifare il login**. I link già dati a clienti e artigiani continuano a funzionare.

![La riga «Ultimo scambio dell'aiutante» dopo il ritorno automatico](img/15-ritorno-automatico-desktop.png)

*Figura 15.3 — La riga «Ultimo scambio dell'aiutante» la mattina dopo un ritorno automatico: l'aggiornamento da 1.3.0 a
1.4.0 della sera prima, con il giorno e l'ora, e «tornato da solo alla versione di prima, perché la nuova non
rispondeva».*

### Se GestRip non parte: il giornale fermo

Se un aggiornamento o un ritorno si interrompe a metà e GestRip non può rimettersi a posto da solo, oppure non riesce e non
torna indietro pulito, GestRip **non riparte** finché non controlla chi ti aiuta.

**Nel browser**, al posto del programma, chi lavora in negozio vede la pagina **«GestRip è fermo»**. Dice che cosa è successo
(interrotto, non riuscito, o non si sa perché il giornale è rovinato), che cosa fare, e in fondo una riga per chi interviene.
Non ci sono dati dei clienti. «Riprova» ricarica la pagina; quando GestRip riparte, al suo posto torna il programma. I
clienti, dai loro link, leggono solo: «Questa pagina è momentaneamente in manutenzione. Riprova più tardi o contatta il
negozio.»

La pagina si vede dopo un blackout, riaccendendo il PC, e anche la mattina dopo un aggiornamento notturno non riuscito: GestRip
si riaccende solo per mostrarla, senza toccare i dati. Se nel browser non si vede nemmeno la pagina («impossibile connettersi»),
GestRip è spento del tutto: chiama lo stesso chi ti aiuta.

C'è un caso in cui la pagina non compare: l'aggiornamento non è riuscito, GestRip è tornato alla versione di prima con i suoi
dati, ma nemmeno quella rispondeva. Allora GestRip riprova a partire davvero, e se ci riesce si lavora come sempre.

La stessa pagina compare, anche senza nessun aggiornamento, se manca il file con le impostazioni del computer: «Il file con le
impostazioni di questo computer non è al suo posto.» GestRip si ferma apposta, perché senza quel file non farebbe i backup e i
dettati potrebbero uscire dal negozio. I dati non sono stati toccati: chi ti aiuta rimette il file e GestRip riparte da solo.

**Nel registro del PC**, se il guasto è di un aggiornamento o di un ritorno, il messaggio, che comincia con «GestRip non parte:», dice cosa era in corso, a che punto si è fermato e il comando che
deve lanciare chi ti aiuta, e finisce con:

- se è rimasto a metà un aggiornamento o un ritorno: «Se è appena mancata la corrente aspetta 20 minuti: GestRip
  controlla da solo se può ripartire. Se il messaggio resta questo, chiama chi ti aiuta con GestRip: continuare a spegnere e
  riaccendere di solito non serve.»; in tutti gli altri casi: «Spegnere e riaccendere non serve: il messaggio resterà
  questo.»
- «Cosa fare: chiama chi ti aiuta con GestRip: deve lanciare questo comando sul computer del negozio:»
- «Non cancellare né spostare file nella cartella di GestRip.»

Che cosa fare:

1. se è appena mancata la corrente, riaccendi il PC e aspetta 20 minuti, poi premi «Riprova»: può ripartire da solo;
2. se GestRip non torna, **chiama chi ti aiuta con GestRip**. Non serve continuare a spegnere e riaccendere;
3. **non cancellare né spostare file** nella cartella di GestRip.

Chi ti aiuta con GestRip **ferma tutto**, guarda lo stato, rimette a posto e per ultimo sblocca il giornale (più sotto, «Per chi ti aiuta con GestRip»).
Dopo, la pagina «Aggiornamenti» dice «Risolta a mano da chi ti aiuta con GestRip il …».

**Se la pagina dice che il database risulta rovinato** il motivo è quello, non il giornale. A ogni avvio GestRip controlla il database,
cioè l'archivio di clienti e riparazioni, e se è rovinato si ferma apposta, senza scriverci, per non peggiorare il danno. Può
succedere quando manca la corrente, anche mentre si faceva un aggiornamento. Aspettare o riaccendere non serve: chiama chi ti aiuta con GestRip, che rimette i dati
dall'ultimo backup buono. Quello che è stato scritto dopo quel backup potrebbe mancare. Con i dati rimessi GestRip riparte, e al posto
della pagina torna il programma. Per chi interviene: il dettaglio è in `journalctl -u gestrip`, e la procedura per rimettere i dati è in
`deploy/README.md`.

**Se la pagina dice che il database non è al suo posto** il file con clienti e riparazioni non c'è più dove GestRip lo cerca: può averlo
spostato qualcuno, o può essersi guastato il disco. GestRip si ferma apposta, invece di ripartire vuoto come se fosse nuovo. Non cancellare
niente, nemmeno le foto, e chiama chi ti aiuta con GestRip: lo ritrova, oppure rimette i dati dall'ultimo backup buono. Quello che è stato
scritto dopo quel backup potrebbe mancare. Per chi interviene: `journalctl -u gestrip` e `deploy/README.md`.

Una prenotazione notturna che trova il giornale fermo decade: dopo l'intervento di chi ti aiuta con GestRip va prenotata di nuovo.

## Tornare alla versione di prima

Se dopo un aggiornamento qualcosa non va, si può tornare alla versione di prima, **una sola volta per aggiornamento**:
si torna indietro dell'ultimo aggiornamento, non di più. Tornando indietro anche il **database torna com'era all'inizio
dell'aggiornamento**: quello scritto dopo (buste, vendite, foto) non si butta, ma viene messo da parte, e per riaverlo
serve chi ti aiuta con GestRip.

### La pagina «Torna alla versione di prima» (solo il titolare)

Si apre dalla pagina «Aggiornamenti» con il link **«Torna alla versione di prima»**, che compare solo se c'è un
aggiornamento da disfare. La pagina mostra:

- **«Versione di adesso»**, **«Versione di prima»** e **«Aggiornamento iniziato il»**;
- il riquadro **«Cosa è stato scritto dopo l'aggiornamento»**: una tabella con «Adesso», «Prima» (com'era
  prima dell'aggiornamento) e «Differenza» per buste, vendite, foto, righe del registro di emergenza, clienti e consegne agli artigiani, e quante
  «Azioni registrate dopo l'aggiornamento» ci sono (comprese quelle che non cambiano i conteggi, come i cambi di stato
  delle buste). Sotto: «Questi dati non si buttano: vengono messi da parte e chi ti aiuta con GestRip li può recuperare.», con la
  cartella dove andranno (una cartella nuova dentro `messi-da-parte/`, con un nome come `AAAAMMGG-hhmmss-…`);
- il riquadro **«Da sapere»**: dopo il ritorno tutti, titolare compreso, devono rifare il login; i link dati a clienti e
  artigiani dopo l'inizio dell'aggiornamento non funzioneranno più, quelli dati prima sì; prima del ritorno si fa un
  backup verificato sulla chiavetta (il **backup di adesso**) e GestRip resta fermo per qualche minuto;
- il riquadro **«Quando si può fare»**, con «Adesso si potrebbe fare» o «Adesso non si può fare:» e il motivo
  (vedi il riquadro [«Quando si può tornare indietro e con quale parola»](#quando-e-con-quale-parola)).

**Quando i conteggi non si vedono.** I conteggi si fanno quando apri la pagina, con un tempo massimo. Se ci mettono
troppo, la pagina dice «I conteggi ci hanno messo troppo e si sono fermati, per non rallentare il programma. Riprova
più tardi, magari a negozio chiuso.». Se la copia di prima cambia mentre si contano, i numeri non compaiono: «I
conteggi non si mostrano: la copia di prima è cambiata durante la lettura e i numeri potrebbero non essere i suoi.
Riprova fra poco; se succede ancora, chiedi a chi ti aiuta con GestRip.». Senza i conteggi il pulsante per prenotare il ritorno non c'è.

**Quando il ritorno si fa insieme a chi ti aiuta con GestRip.** Se la pagina dice «Adesso non c'è un aggiornamento da disfare.» con
«Motivo, per chi ti aiuta con GestRip:», da qui non si torna indietro. Per esempio, se la copia di prima è stata riaperta da GestRip
dopo l'aggiornamento, il motivo finisce con «il ritorno si fa a mano, insieme a chi ti aiuta con GestRip»: chiama chi ti aiuta con GestRip.

![«Adesso non c'è un aggiornamento da disfare.» con il motivo per chi ti aiuta con GestRip](img/15-niente-da-disfare-desktop.png)

*Figura 15.4 — La pagina «Torna alla versione di prima» quando non c'è niente da disfare: «Adesso non c'è un
aggiornamento da disfare.» e il motivo, per chi ti aiuta con GestRip. Sul PC di prova il motivo è che le versioni installate non ci
sono; sul PC del negozio sarà un altro, ma la riga è la stessa.*

### «Torna indietro stanotte»

In fondo alla pagina c'è il riquadro **«Torna indietro stanotte»**:

1. Leggi cosa si perde nella tabella e il riquadro «Da sapere».
2. Nel campo «Per confermare scrivi …» scrivi la parola di conferma (vedi il
   [riquadro qui sotto](#quando-e-con-quale-parola)).
3. Premi **«Torna indietro stanotte»**. La pagina conferma la prenotazione con la versione e l'ora del ritorno
   (vedi il [riquadro](#quando-e-con-quale-parola)).
4. **Lascia il PC acceso** e **la chiavetta dei backup inserita**: quando il ritorno parte (vedi il
   [riquadro](#quando-e-con-quale-parola)) GestRip fa prima un backup verificato sulla chiavetta, poi rimette la
   versione di prima. Se il PC è spento quella notte salta e si riprova la notte dopo.
5. La mattina dopo il risultato è nella pagina «Aggiornamenti», in «Ultima operazione del giornale».

Il ritorno prenotato si vede anche nella pagina «Aggiornamenti», nel riquadro «Torna indietro stanotte». Finché non
parte si annulla con **«Annulla la prenotazione»** (in tutte e due le pagine): «Prenotazione del ritorno annullata:
stanotte non si torna indietro.».

- **Una cosa per notte.** Se c'è già «Aggiorna stanotte» prenotato, la pagina dice «C'è già prenotato l'aggiornamento
  alla versione …: si fa una cosa per notte. Per prenotare il ritorno annulla prima l'aggiornamento dalla pagina
  Aggiornamenti.».
- **Il ritorno lo fa chi ti aiuta con GestRip.** In due casi la pagina non prenota niente e il ritorno va fatto dalla console:
  chiama chi ti aiuta con GestRip.
  - Se la versione di prima è troppo vecchia per un ritorno prenotato: «La versione di prima non sa ancora mostrare
    l'esito di un ritorno prenotato: il ritorno lo fa chi ti aiuta con GestRip dalla console, …».
  - Se il programma della versione di prima manca o non funziona: «La versione di prima non può tornare da sola: il
    ritorno lo fa chi ti aiuta con GestRip dalla console, …».
- **La situazione è cambiata.** Se nel frattempo c'è stato un altro aggiornamento o un altro ritorno, la pagina dice «…
  la situazione è cambiata: ricarica la pagina.».
- **«Non partito stanotte»** e **«Decaduta»** funzionano come per «Aggiorna stanotte»: nel primo caso si riprova la notte
  dopo, nel secondo («Non si torna indietro: se serve ancora, va prenotato di nuovo.») si prenota di nuovo.

<!-- S-a e S-d provvisorie (D-231, D-232): se il titolare le cambia, cambiare solo questo riquadro e la riga in da-scrivere.md. -->
<a id="quando-e-con-quale-parola"></a>

> **Quando si può tornare indietro e con quale parola**
>
> - **La parola.** Per tornare indietro si scrive **TORNA-INDIETRO**, in maiuscolo e senza spazi: nel campo della pagina
>   «Torna alla versione di prima» per prenotare, oppure dalla console nel comando
>   `gestrip torna-indietro -conferma TORNA-INDIETRO`. Con una parola diversa non si prenota e non si fa niente.
> - **Il ritorno prenotato si fa solo di notte.** Il titolare prenota a qualsiasi ora, ma il ritorno parte solo alle
>   23:00: «stasera», o «domani sera» se si prenota dalle 23:00 in poi.
> - **Solo a negozio chiuso e con tempo prima dell'apertura.** Il ritorno (prenotato o dalla console) parte solo se il
>   negozio è chiuso e mancano almeno **2 ore e 5 minuti** all'apertura, così se qualcosa va storto c'è il tempo di
>   rimettere tutto com'era. Con l'orario di GestRip (negozio aperto dalle 06:30 alle 21:00) vuol dire: nei giorni di
>   apertura dalle 21:00 alle 04:25; nei giorni di chiusura a qualsiasi ora, fino a 2 ore e 5 minuti prima
>   dell'apertura del giorno dopo. Se una notte non si può, il ritorno prenotato resta e riprova la notte dopo; dalla
>   console il comando dice da quando si potrà rifare.
>
> Sono ancora provvisorie, e possono cambiare con un aggiornamento del programma, solo la parola di conferma e la regola
> «il ritorno prenotato si fa solo di notte». La regola del negozio chiuso con il margine prima dell'apertura non è
> provvisoria: vale anche per gli aggiornamenti.

### Cosa succede dopo il ritorno

Se il ritorno riesce, GestRip è alla versione di prima con il database com'era all'inizio dell'aggiornamento:

- **tutti devono rifare il login**, titolare compreso;
- i link dati a clienti e artigiani **dopo** l'aggiornamento non funzionano più; quelli dati prima sì;
- quello scritto dopo l'aggiornamento è nella cartella `messi-da-parte/<data>-…/` dei dati, **da non cancellare**: per
  riaverlo serve chi ti aiuta con GestRip. Resta 90 giorni (vedi «Lo spazio delle copie e dei dati messi da parte»);
- i backup fatti fra l'aggiornamento e il ritorno che ci sono ancora, sulla chiavetta e nella copia remota, restano almeno 90 giorni, poi
  si tolgono da soli un po' alla volta (capitolo 11).

**Il rientro automatico.** Se dopo il ritorno la versione di prima **non parte**, GestRip torna da solo alla versione
di adesso, con tutti i suoi dati: buste, vendite e foto scritte dopo l'aggiornamento ci sono ancora, nessuno deve rifare
il login e i link funzionano tutti. La pagina «Aggiornamenti» dice «tornato alla versione attuale, perché quella di
prima non rispondeva». Il ritorno non si riprova da soli: **serve chi ti aiuta con GestRip**. Il database provato dalla versione di
prima resta in `messi-da-parte/<data>-…/prima-provata/`, da non cancellare.

## Per chi ti aiuta con GestRip: i comandi degli aggiornamenti

Questi comandi si danno dalla console del PC del negozio, con l'utente del servizio, che si chiama `gestrip`,
**mai da root (nemmeno con sudo)**; va bene `sudo -u gestrip`. Dove c'è, l'opzione `-db` deve indicare il file vero del database, non
un collegamento simbolico.

### `gestrip versione` e `gestrip verifica-pacchetto`

    gestrip versione
    gestrip verifica-pacchetto CARTELLA

`gestrip versione` stampa la versione del programma. `gestrip verifica-pacchetto` controlla un pacchetto senza
installarlo (firma, versione, file): dice «pacchetto rifiutato» con il motivo, oppure versione, canale, numero di file e
«esito: pacchetto buono …».

Finché la chiave pubblica di firma vera non è dentro il programma, **ogni pacchetto si rifiuta** e il controllo
giornaliero resta spento («il programma non ha ancora le chiavi per controllare le firme degli aggiornamenti»).

### Il canale e il server degli aggiornamenti

Si scrivono nel file di configurazione del PC (`/etc/gestrip/apparecchio.conf`):

    aggiornamenti_canale = stabile
    aggiornamenti_indirizzo = https://…

Il canale è `stabile` o `beta`. Senza `aggiornamenti_indirizzo` GestRip non si collega mai al server degli
aggiornamenti; se lo togli, la versione già scaricata si cancella.

### `gestrip aggiorna`: installare un pacchetto

    gestrip aggiorna CARTELLA

Installa il pacchetto nella cartella (per esempio sulla chiavetta). Se il nome della cartella comincia con «-», si
scrive `./-NOME`.

- Si fa **solo a negozio chiuso**: con l'orario di GestRip (06:30–21:00, uguale per tutti i giorni di apertura) dalle
  21:00 alle 04:25 nei giorni di apertura, e nei giorni di chiusura fino a 2 ore e 5 minuti prima dell'apertura del
  giorno dopo. A negozio aperto il comando rifiuta, non tocca niente e dice da quando si potrà rifare.
- Se il pacchetto è difettoso lo rifiuta subito, prima del backup, e non tocca niente: ne va chiesto uno corretto a chi ti
  aiuta con GestRip.
- Poi fa un **backup verificato sulla chiavetta**: senza chiavetta configurata e inserita non aggiorna.
- Dopo il backup passa il lavoro all'**aiutante dello scambio**, un programma del sistema che ferma GestRip, mette da parte una
  copia del database, installa la versione nuova e la avvia; il comando aspetta l'esito, **al più 110 minuti**. In
  quel tempo **non spegnere il computer**; Ctrl-C e la chiusura del terminale non fermano l'aggiornamento.
- Se finisce bene: «Aggiornamento riuscito: GestRip ora è alla versione … e risponde.».
- Se la versione nuova non risponde e GestRip è tornato da solo a quella di prima, il comando lo dice e indica dove
  sono le scritture della versione nuova (il file `gestrip.db.dopo-…`), da non cancellare.
- Se non riesce a tornare indietro pulito, GestRip resta fermo: nel browser c'è la pagina «GestRip è fermo», e si guarda con
  `gestrip giornale stato`.
- Mentre gira un backup a mano, l'aggiornamento non parte: si aspetta che il backup finisca.
- Una versione scaricata da internet e poi ritirata non si installa: il comando lo dice e si aspetta il prossimo
  aggiornamento.

L'aggiornamento prenotato dal titolare con «Aggiorna stanotte» fa lo stesso giro, alle 23:00, lanciato dal PC stesso.

### `gestrip torna-indietro`: la versione di prima dalla console

    gestrip torna-indietro
    gestrip torna-indietro -conferma PAROLA

Senza `-conferma` il comando **mostra soltanto** cosa farebbe: le versioni, cosa va messo da parte, i login e i link,
e la riga per farlo davvero. Con `-conferma` e la parola di conferma (quella del
[riquadro](#quando-e-con-quale-parola)) lo fa davvero:

1. fa un backup verificato sulla chiavetta;
2. l'aiutante ferma GestRip, mette da parte il database e i media di adesso in `messi-da-parte/<data>-…/` e rimette la
   versione di prima con il database di prima dell'aggiornamento;
3. alla fine dice «Torna indietro riuscito: GestRip ora è alla versione …» e «Tutti devono rifare il login.».

Quando si può fare lo dice il [riquadro](#quando-e-con-quale-parola). Si torna indietro di un solo aggiornamento. Se un
tentativo non riesce senza aver toccato niente (per esempio il negozio si è aperto durante il backup), si può
riprovare. Se invece la versione di prima non risponde e GestRip è rientrato da solo nella versione di adesso, il
comando dice «torna-indietro non riuscito: …», che nessuno deve rifare il login e che il torna-indietro **non si
riprova**: serve chi ti aiuta con GestRip.

### `gestrip giornale stato` e `gestrip giornale risolvi`

    gestrip giornale stato [-db FILE]
    gestrip giornale risolvi -conferma RISOLTO [-nota "COSA HAI FATTO"] [-db FILE]

`gestrip giornale stato` dice cosa c'è nel giornale delle operazioni, se GestRip è fermo e cosa fare; non cambia
niente. Quando GestRip non parte per il giornale, è il comando che il messaggio chiede di lanciare. Con `-db` si indica il file del
database, non la sua cartella.

**Prima di toccare i file di GestRip si ferma tutto, e si risolve per ultimo.** Anche con il giornale fermo il servizio può
essere acceso, per mostrare la pagina «GestRip è fermo»; appena il giornale è risolto riparte da solo, in circa mezzo minuto, e
lavora sui dati che trova. Fermare solo GestRip non basta: se l'aiutante dello scambio sta ancora lavorando può riaccenderlo.
Se un comando dà un errore, o non risponde quello che è scritto qui, ci si ferma lì. **Chi si ferma a metà lascia GestRip e gli
aggiornamenti spenti, anche dopo un riavvio del PC, finché non fa il passo 6.** L'ordine è questo:

1. Si toglie quello che può far partire un'operazione, e si aspetta che finisca quella in corso (anche un'ora e più):

   ```
   sudo systemctl disable --now gestrip-notte.timer gestrip-scambio.path
   systemctl is-active gestrip-scambio.service gestrip-notte.service
   ```

   Si va avanti solo quando le due righe dicono «inactive» o «failed». Con qualunque altra risposta, anche «deactivating», si
   aspetta e si ripete il secondo comando.

2. Si ferma GestRip. Così resta spento anche se il PC si riavvia:

   ```
   sudo systemctl disable --now gestrip.service
   systemctl is-active gestrip.service gestrip-scambio.service gestrip-notte.service
   pgrep -u gestrip -a
   ```

   Le tre righe devono dire «inactive» o «failed», e `pgrep` non deve mostrare nessun `gestrip`: se non mostra niente va bene.

3. Si guarda il giornale, si controlla e si rimette a posto. Il database e la versione in uso devono andare insieme:

   ```
   sudo -u gestrip /opt/gestrip/current/bin/gestrip giornale stato
   ```

4. Si mette tutto al sicuro sul disco **prima** di risolvere, e si ricontrolla la versione in uso:

   ```
   sudo sync -f /opt/gestrip
   sudo sync -f /var/lib/gestrip
   readlink /opt/gestrip/current
   ```

5. Si risolve. Si va avanti solo se risponde «GestRip può ripartire»:

   ```
   sudo -u gestrip /opt/gestrip/current/bin/gestrip giornale risolvi -conferma RISOLTO
   ```

6. Si riaccende tutto, e nel browser si controlla che torni il programma:

   ```
   sudo systemctl enable --now gestrip.service gestrip-notte.timer gestrip-scambio.path
   curl -sS http://127.0.0.1:27101/healthz
   ```

   L'ultimo comando deve rispondere «ok» (all'inizio può volerci qualche secondo). Non basta che systemd dica «active»: lo dice
   anche quando c'è solo la pagina «GestRip è fermo».

Per rimettere i dati da un backup c'è una procedura a parte, in `deploy/README.md`.

`gestrip giornale risolvi`, **solo dopo aver controllato e rimesso a posto**, sblocca GestRip: «Giornale risolto a mano
il …», «Ora nessuna operazione è in sospeso: GestRip può ripartire.». Il giornale di prima resta conservato. La nota
facoltativa (una riga) dice cosa hai fatto; non compare nella pagina del titolare, che dice solo «Risolta a mano da
chi ti aiuta con GestRip il …».

### La pulizia delle versioni vecchie

Non c'è un comando: la pulizia la fa GestRip da solo (vedi «Lo spazio delle copie e dei dati messi da parte»). Le
versioni vecchie le toglie l'aiutante dello scambio all'inizio di ogni aggiornamento o ritorno, tenendone 3 compresa
quella in uso;
non toglie mai la versione in uso, quella di prima dell'ultimo aggiornamento (serve per tornare indietro) né una più
nuova di quella in uso. Le copie del database e i dati messi da parte li pulisce GestRip una volta al giorno fra le
07:00 e le 20:00, saltando il giorno se il giornale è fermo o un'operazione è in corso.

### I comandi della console quando c'è un aggiornamento

I comandi della console dei capitoli 11 e 14 che scrivono nella cartella dei dati (backup, chiavi, inviti, link,
dettati) non fanno niente e dicono perché se:

- si lanciano **da root**: il messaggio dice di lanciarli come utente del servizio, per esempio
  `sudo -u gestrip gestrip …`;
- è in corso un aggiornamento, un ritorno o un'altra operazione: si riprova quando è finita;
- GestRip è fermo per il **giornale delle operazioni**: il comando dice «GestRip è fermo per il giornale delle operazioni
  (…): prima va risolto (…). Non ho fatto niente.»; prima si guarda `gestrip giornale stato`;
- l'opzione `-db` è un collegamento simbolico: «-db … è un collegamento simbolico: indica il file vero del database. Non
  ho fatto niente».

`gestrip verifica-backup` si rifiuta solo da root o con un'altra operazione in corso: funziona anche con il giornale
fermo, perché serve per scegliere il backup da ripristinare (capitolo 11, «Quando i comandi si rifiutano»).

I comandi di questo capitolo:

- `gestrip aggiorna` e `gestrip torna-indietro` si rifiutano da root, con un'altra operazione in corso e con il giornale
  fermo; non hanno l'opzione `-db`;
- `gestrip giornale risolvi` funziona con il giornale fermo, perché serve proprio a sbloccarlo. Si rifiuta da root, con un `-db`
  collegamento, con un'altra operazione in corso e se l'aiutante dello scambio sta ancora lavorando: «l'aiutante dello scambio sta
  ancora lavorando, anche per più di un'ora: non ho fatto niente…». Si aspetta che finisca (passo 1 qui sopra) e si ricontrolla il
  giornale;
- `gestrip versione`, `gestrip verifica-pacchetto`, `gestrip giornale stato`, `gestrip modelli` e
  `gestrip verifica-modello` funzionano sempre, anche con il giornale fermo o un'operazione in corso.

Sui dati del negozio parte solo la versione in uso. Una versione diversa lanciata a mano dalla cartella delle versioni si ferma prima di
aprire i dati: «questa è la versione …, ma quella in uso è la …: GestRip non parte, per non aprire i dati con la versione sbagliata. Si
avvia con «sudo systemctl start gestrip»».

**Mai un secondo `gestrip serve` lanciato a mano sui dati del negozio**: aggiornamenti e ritorni fermano il servizio, non un programma
avviato da un terminale. Se quando cominciano ne trovano uno acceso non fanno niente: «un altro GestRip, avviato a mano su questo computer, sta usando i
dati: non ho cambiato niente. Spegni e riaccendi il computer, poi riprova». Di notte la prenotazione resta e si riprova la notte dopo.
Se invece qualcuno lo avvia a operazione già cominciata, il ritorno alla versione di prima può non riuscire: GestRip mostra la pagina
«GestRip è fermo» e serve chi ti aiuta. Al contrario, mentre un aggiornamento sposta i dati GestRip non parte: «è in corso un aggiornamento o un ritorno: GestRip non parte
adesso. Riprova quando è finito».

## Per chi ti aiuta con GestRip: i modelli dell'AI

L'**AI del negozio** (capitolo 10) è un programma che gira sul PC e usa un **modello**, un file grande scaricato una
volta. Il programma dell'AI lo avvia GestRip, con una ricetta fissa.

### `gestrip modelli`: scaricare e controllare i modelli

    gestrip modelli elenco|scarica|verifica [-cartella CARTELLA] [-config FILE] [-catalogo FILE] [NOME]

- `gestrip modelli elenco` mostra i modelli che il programma conosce (il **catalogo**, scritto dentro GestRip) con
  file, grandezza, licenza e se sono già sul PC. Oggi il catalogo è vuoto: «il catalogo non ha modelli: il modello
  della v1 si sceglie più avanti (D-198)».
- `gestrip modelli scarica NOME` scarica il modello e ne controlla l'impronta (SHA-256): «scaricato e verificato
  (SHA-256) in …». Se lo scaricamento si interrompe, si rilancia lo stesso comando e riparte da dove era arrivato. Un
  modello già buono non si tocca («già presente e verificato in …, non lo tocco»); un file diverso da quello del
  catalogo non si sovrascrive: va spostato o cancellato a mano.
- `gestrip modelli verifica [NOME]` controlla i modelli già scaricati, uno per riga.

La cartella dei modelli è `/var/lib/gestrip-models`, se non si sceglie un'altra con `-cartella` o con la riga
`modelli_cartella` del file di configurazione. Deve essere dell'utente che lancia il comando: **niente sudo**, se no il
servizio non legge i modelli.

### La ricetta fissa del programma dell'AI

GestRip avvia da solo il programma dell'AI solo se nel file di configurazione del PC ci sono le tre righe:

    sidecar_estrazione_modello = NOME
    sidecar_estrazione_programma = /percorso/del/programma
    sidecar_estrazione_porta = 27301

- Il nome è uno di quelli di `gestrip modelli elenco`.
- La porta va scelta **sotto 32768** (per esempio 27301): GestRip rifiuta le porte che il sistema usa per le
  connessioni in uscita, e lo dice all'avvio.
- Prima di ogni avvio GestRip controlla che il modello scaricato sia quello giusto e che la sua cartella sia protetta.
  Se non lo è, l'AI non parte, nel registro compare «modello non verificato» e GestRip riprova da solo più tardi; tutto
  il resto funziona normalmente. Con un modello grande il controllo completo all'avvio può durare qualche minuto.
- La vecchia riga `sidecar_estrazione = …` non vale più: GestRip si ferma all'avvio e indica le righe nuove.

### Provare un modello nuovo

    gestrip verifica-modello -candidato NOME [-programma PERCORSO] [-porta N] [-cartella CARTELLA] [-config FILE]

Prova un modello nuovo del catalogo **senza fermare il negozio**: accende l'AI nuova a parte, con priorità bassa, le
fa compilare una serie di dettati di prova e la spegne alla fine; quella in uso continua a funzionare. Alla fine dice
«Verdetto: promuovibile» o «Verdetto: non promuovibile» e, per ogni soglia, il valore misurato e se è passata. Se l'AI
nuova si ferma da sola durante la prova, il comando dice «il candidato si è fermato durante la corsa …» e non dà
verdetto.

- Serve memoria libera pari al modello più 1 GiB: se manca, la prova non parte.
- Il modello in uso si cambia a mano, nel file di configurazione, **solo dopo un «promuovibile»**.
