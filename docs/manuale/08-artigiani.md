# Artigiani

Alcuni lavori il negozio non li fa in bottega: li manda a un **artigiano** esterno (un incassatore, un
laboratorio di galvanica, un incisore…) che li fa e li riporta. In GestRip un artigiano è una voce dell'anagrafica
con un nome e, se serve, un numero WhatsApp.

Non confondere gli artigiani con le oreficerie del capitolo 9, [Oreficerie](09-oreficerie.md): un'oreficeria
**porta** lavori al negozio, un artigiano **riceve** lavori dal negozio. Le due cose hanno pagine simili (una
sessione al giorno, un numero scritto o letto con il QR, uno storico) ma sono separate: un lotto è per un'oreficeria,
una consegna è per un artigiano.

Questo capitolo spiega:

- l'**anagrafica** degli artigiani;
- la **consegna all'artigiano**: si raccolgono le buste da dargli, si conferma, e le buste diventano **fuori bottega**;
- le **etichette della consegna**, da attaccare alle buste anonime;
- il **rientro**, quando la busta torna dall'artigiano;
- lo **storico delle consegne** e i **giri dall'artigiano** sulla scheda;
- i **solleciti**, per ricordare all'artigiano le buste che tiene da troppo tempo;
- il **link dell'artigiano**, la pagina che l'artigiano apre dal telefono.

**Chi può fare cosa.**

- **Titolare e dipendente:** l'anagrafica degli artigiani (aggiungere, modificare, eliminare), le consegne, le
  stampe della consegna, il rientro, lo storico, i solleciti e «🔧 Sollecita artigiano».
- **Solo il titolare:** «✕ Elimina dallo storico» e «✕ Sgancia» nello storico delle consegne, il testo del messaggio
  «Sollecito artigiano» (Impostazioni → «Messaggi WhatsApp»), la soglia dei giorni dei solleciti e il promemoria
  «Solleciti artigiano» (Impostazioni → «Promemoria»), la stampante delle etichette (Impostazioni → «Stampanti»).

Gli esempi sono fatti con dati inventati: nomi, numeri e telefoni non sono di persone vere.

## Gli artigiani in anagrafica

Dal menu ☰ tocca «Anagrafiche». Il riquadro «Artigiani» sta sotto quello delle oreficerie. Sopra l'elenco c'è la
frase «Modificare il nome aggiorna anche le riparazioni passate associate (sono collegate per ID, non per nome).».

Ogni artigiano ha una riga con il suo «Nome», il suo «Telefono» e i pulsanti «Salva» ed «Elimina». Le righe sono in
ordine di nome. Se non c'è nessun artigiano, il riquadro dice «Nessun artigiano registrato.».

![Il riquadro «Artigiani» dell'anagrafica](img/08-anagrafica-artigiani-desktop.png)

*Figura 8.1 — Il riquadro «Artigiani» di «Anagrafiche»: una riga per artigiano con «Nome», «Telefono», «Salva» ed
«Elimina», e sotto il modulo per aggiungerne uno.*

### Aggiungere un artigiano

Scrivi il nome in «Nuovo artigiano *» e, se vuoi, il numero in «Telefono WhatsApp», poi tocca «+ Aggiungi». In alto
compare «Artigiano "…" aggiunto.» con il nome che hai scritto.

Il nome è obbligatorio. Se il campo è vuoto, il browser non manda il modulo e chiede di riempirlo. Se il nome è fatto
solo di spazi, la pagina dice «Il nome è obbligatorio.» e sotto il campo «Campo obbligatorio.»; non si aggiunge
niente.

Del telefono GestRip tiene solo le cifre e l'eventuale «+» iniziale: spazi, trattini e parentesi si tolgono. Per
esempio «+39 000 000 0001» diventa «+390000000001». Se nel telefono non resta nessuna cifra, l'artigiano si salva senza
telefono.

Il telefono serve per i messaggi WhatsApp all'artigiano: «🔧 Sollecita artigiano» sulla scheda e «📱 WhatsApp
sollecito» nella pagina dei solleciti. Senza telefono questi messaggi si mandano scegliendo il contatto a mano, o non si
mandano (più sotto).

### Modificare un artigiano

Per cambiare il nome o il telefono scrivi nella sua riga e tocca «Salva»: compare «Artigiano aggiornato.». Se cambi il
nome, cambia anche sulle buste passate di quell'artigiano, perché le buste sono collegate all'artigiano e non al suo
nome.

Due artigiani non possono avere lo stesso nome. Se ne scrivi uno già in elenco, la pagina dice «Esiste già un
artigiano con il nome "…".» e non salva. Quando aggiungi un artigiano contano anche le maiuscole: «Rossi» e «ROSSI» sono
due nomi diversi. Quando modifichi un artigiano che c'è già non contano: «rossi» è lo stesso nome di «Rossi».

Se compare «Artigiano non trovato.», la riga che volevi cambiare non c'è più, per esempio perché qualcuno l'ha
eliminata nel frattempo: ricarica la pagina.

### Eliminare un artigiano

«Elimina» chiede «Eliminare …?» con il nome dell'artigiano. Con OK l'artigiano sparisce e compare «Artigiano
eliminato.».

Un artigiano che ha lavorato con il negozio non si può eliminare:

- se ha delle buste, anche nel cestino, la pagina dice «Impossibile eliminare: questo artigiano ha N riparazioni
  associate.» («1 riparazione associata» se è una sola);
- se ha delle consegne, anche vuote, dice «Impossibile eliminare: questo artigiano ha N sessioni di consegna.» («1
  sessione di consegna» se è una sola).

Un artigiano non si può disattivare: o resta in elenco, o si elimina. Se un nome è scritto male, correggilo.

Un caso raro: un artigiano senza buste e senza consegne, ma con dei solleciti registrati (per esempio se le sue buste
sono passate a un altro artigiano e le sue consegne sono state eliminate dallo storico), non si elimina e GestRip mostra
la pagina d'errore. Lascialo in elenco.

## Consegnare le buste a un artigiano

Una **consegna** (la pagina la chiama anche «sessione») è il gruppo di buste che parte insieme verso un artigiano.
Funziona in due tempi:

1. **la raccolta**: apri la consegna e ci metti le buste, una alla volta. Finché non confermi, le buste sono ancora in
   bottega e si possono togliere;
2. **la conferma**: con «✓ Conferma senza stampare» o «🖨 Stampa e conferma» le buste diventano **fuori bottega**,
   cioè dall'artigiano.

La consegna resta aperta finché tutte le sue buste non sono rientrate; con il rientro dell'ultima si chiude da sola.

### Aprire una consegna

Dal menu ☰ tocca «📤 Consegne». La pagina si chiama «📤 Consegna ad artigiano» e dice «Crea una sessione di consegna e
aggiungi le buste da portare all'artigiano.».

1. Nel menu «Artigiano» del riquadro «Nuova consegna» scegli l'artigiano. Accanto al nome, «(sessione aperta)» dice
   che quell'artigiano ha già una consegna non ancora chiusa, di oggi o dei giorni prima.
2. Tocca «Apri sessione».
3. Si apre la pagina della consegna.

Un artigiano ha **una sola consegna in raccolta al giorno**. Se per oggi c'è già una consegna in raccolta per
quell'artigiano (aperta e non ancora confermata), «Apri sessione» riapre quella e non ne crea un'altra. Dopo la
conferma, «Apri sessione» per lo stesso artigiano ne apre una nuova. «Oggi» è il giorno del negozio, da mezzanotte.
Unica eccezione: se riprendi una consegna rimasta aperta da un giorno passato (vedi «Una consegna rimasta in
raccolta», più avanti) e quell'artigiano ne ha già una di oggi, restano due consegne separate; «Apri sessione» riapre
quella nata oggi, non quella ripresa. Quella ripresa la apri da «Sessioni aperte oggi».

Se non scegli nessun artigiano, la pagina dice «Seleziona un artigiano.» e non apre niente. Se l'artigiano scelto non
c'è più, dice «Artigiano non trovato.». Se in anagrafica non c'è nessun artigiano, la pagina dice «Nessun artigiano in
anagrafica. Aggiungine uno», e «Aggiungine uno» porta ad «Anagrafiche».

Sopra «Nuova consegna», il riquadro «Sessioni aperte oggi» elenca le consegne di oggi ancora in raccolta: l'artigiano,
quante buste ha («1 busta», «3 buste») e l'ora di apertura. Un tocco sulla riga apre la consegna. Il riquadro non c'è
se non ce ne sono.

Sotto, il riquadro «Rimaste aperte dai giorni scorsi» elenca le consegne dei giorni prima con delle buste ma mai
confermate, con il giorno e l'ora di apertura e i pulsanti «Riprendi» e «Svuota» (più sotto, «Una consegna rimasta in
raccolta»). Anche questo riquadro non c'è se non ce ne sono.

In alto ci sono i link «📋 Storico consegne» e «⏰ Solleciti pendenti» (più sotto). Accanto a «⏰ Solleciti pendenti»
un numero dice quante buste sono dall'artigiano da troppi giorni; se non ce ne sono, il numero non c'è.

Quando apri la pagina «📤 Consegna ad artigiano», GestRip cancella da solo le consegne rimaste aperte nei giorni prima
senza nessuna busta.

### Aggiungere le buste

La pagina della consegna ha in alto «📤 Consegna a» e il nome dell'artigiano, e sotto «Sessione #N aperta il» con la
data e l'ora (N è il numero della consegna). «← Indietro» torna alla pagina delle consegne.

Una busta si aggiunge in due modi:

- scrivi il numero dell'etichetta nel campo «Numero busta» (per esempio «0045/26» o «45») e tocca «Aggiungi», o premi
  Invio;
- con il **lettore a pistola**: tocca il campo e spara sull'etichetta; il lettore scrive il codice e preme Invio da
  solo.

Quando la busta entra, in alto compare «✓ Aggiunta busta #0045/26» (per una busta senza etichetta QR «✓ Aggiunta busta
N. 45/26»), il campo si svuota e il cursore torna nel campo, pronto per la busta dopo. «Buste in consegna» elenca le
buste con il numero e l'inizio della lavorazione, e accanto al titolo dice quante sono. Se non ce n'è nessuna, dice
«Nessuna busta. Aggiungi il numero busta.».

![La pagina di una consegna in raccolta sul telefono](img/08-consegna-telefono.png)

*Figura 8.2 — Una consegna in raccolta sul telefono: il campo «Numero busta» con «Aggiungi» e «📷 Scansiona», le buste
con ✕, «👁 Anteprima», «📤 Condividi» e i due pulsanti di conferma.*

Se la busta è già in questa consegna, compare «↻ Busta #0045/26 già in lista» e non succede altro.

Quando una busta entra nella consegna, il suo «Artigiano» diventa l'artigiano della consegna, anche se nella busta ne
era scelto un altro.

### Le buste che non entrano

Una busta non entra nella consegna, e la pagina dice perché, in questi casi. Al posto di «…» i messaggi riportano il
codice che hai scritto, e il codice resta nel campo, così puoi correggerlo.

- «Numero busta o QR richiesto»: hai toccato «Aggiungi» con il campo vuoto.
- «Riparazione non trovata: nessuna busta con numero o QR «…»»: nessuna busta ha quel numero o quel QR, oppure la
  busta è nel cestino.
- «Buste compro oro non possono essere date ad un artigiano («…»)»: è una scheda Compro Oro.
- «Stato 'consegnata' non adatto («…»)» o «Stato 'annullata' non adatto («…»)»: la busta è chiusa. Una busta in
  qualunque altro stato si può dare all'artigiano, anche in «Preventivo» o «Pronta».
- «Busta già fuori bottega in altra consegna («…»)»: la busta è già da un artigiano. Prima va registrato il suo
  rientro.
- «Busta già in raccolta in altra consegna («…»)»: la busta è in un'altra consegna non ancora confermata. Toglila da
  lì con ✕, poi riprova.

Una busta già tornata da un artigiano si può dare di nuovo: entra nella consegna nuova e comincia un **giro** nuovo
(più sotto, «I giri sulla scheda»). La nota del rientro di prima sparisce dalla scheda; il giro di prima resta nei
«🔁 Cicli dall'artigiano».

### Lo stesso numero su più buste

Il numero che scrivi è quello dell'etichetta QR, e lo stesso numero può valere per più buste: per esempio «45» vale
per l'etichetta 0045 di quest'anno e per quella dell'anno scorso, o una busta di carta riusata ha la stessa etichetta
di una busta già consegnata.

In questi casi GestRip guarda solo le buste che si possono dare all'artigiano: non compro oro, né consegnate né
annullate. Poi:

- se ne resta una, prende quella;
- se ne restano più d'una e non hai scritto l'anno («45», «0045»), prende quella dell'anno in corso;
- se ne restano ancora più d'una, non aggiunge niente e dice «Più buste corrispondono a «…»: scrivi il numero con
  l'anno o usa il QR.».

Scrivi il numero con l'anno («0045/26») per essere sicuro, oppure usa «📷 Scansiona» (sotto). Questa regola vale anche
per il lettore a pistola. Le buste vecchie senza etichetta QR hanno sull'etichetta della busta un QR con il numero
interno («123/26»): se lo stesso numero è anche quello di un'etichetta QR di un'altra busta che si può consegnare, la
pistola, la fotocamera e il numero scritto ricevono tutti lo stesso rifiuto: quella busta non entra nella consegna
finché l'altra busta con lo stesso numero si può consegnare.

### Aggiungere le buste con la fotocamera

«📷 Scansiona», accanto ad «Aggiungi», apre la finestra della fotocamera (capitolo 6, [La lista, la ricerca e il
QR](06-ricerca-e-qr.md)) in modo continuo: la fotocamera resta accesa e ogni etichetta inquadrata entra subito nella
consegna, senza altri tocchi. La fotocamera legge prima il QR e, se non trova una busta, prova il codice come numero.

Sotto il video una riga dice come è andata: «✓ Aggiunta busta #0045/26 · 3 in consegna», dove 3 è il numero di buste
che la consegna ha adesso. Anche le altre righe finiscono con « · N in consegna». Alla riuscita suona un bip acuto.

Se la busta è già nella lista, se il codice non è di nessuna busta o se la busta non può entrare, la riga dice perché,
con i messaggi della sezione sopra, e suonano due bip gravi.

Se tieni la stessa etichetta ferma davanti alla fotocamera, GestRip non la rilegge ogni momento: per rileggerla,
toglila dall'inquadratura per due secondi e inquadrala di nuovo.

«Chiudi» chiude la finestra e torna alla consegna con l'elenco aggiornato. Se durante la scansione c'è stato un
errore, la pagina mostra l'ultimo. Quello che stavi scrivendo nel campo resta.

I suoni funzionano come nel capitolo 6: partono solo dopo che hai toccato il 📷 almeno una volta, e l'interruttore
🔊/🔇 del capitolo 6 vale anche qui. Le buste aggiunte scrivendo nel campo non suonano.

### Togliere una busta

Il ✕ accanto a una busta chiede «Rimuovere la busta dalla consegna?». Con OK la busta esce dalla consegna e compare
«Busta rimossa dalla consegna.». La busta tiene l'artigiano della consegna. Il ✕ c'è solo prima della conferma.

### Confermare la consegna

In fondo alla pagina la frase spiega quale pulsante usare: «"Conferma senza stampare" se dai le buste originali col
tuo logo. "Stampa e conferma" se usi buste anonime e attacchi le etichette QR.».

- **«✓ Conferma senza stampare»** chiede «Confermare la consegna di N busta/e senza stampare etichette?». Con OK le
  buste diventano fuori bottega e GestRip apre la lista con le sole buste fuori bottega, con in alto «Consegna
  confermata: N buste fuori bottega.».
- **«🖨 Stampa e conferma»** stampa le etichette della consegna e conferma (più sotto, «Le etichette della consegna»).

Se la consegna non ha buste, tutti e due i pulsanti dicono «Aggiungi almeno una busta.» e non confermano niente.

Dopo la conferma la pagina della consegna dice «· Confermata» accanto alla data: non ha più il campo «Numero busta», né
il ✕, né i pulsanti di conferma. Per dare altre buste allo stesso artigiano apri una consegna nuova.

Nella lista, il riquadro «📤 Fuori bottega» conta le buste che sono dall'artigiano, e il filtro «📤 Solo riparazioni
fuori bottega» le mostra (capitolo 6).

### Una consegna rimasta in raccolta

Una consegna con delle buste ma non confermata si riprende, lo stesso giorno, da «Sessioni aperte oggi» o con «Apri
sessione» per lo stesso artigiano: da lì si conferma, o si tolgono le buste con ✕.

Dal giorno dopo la consegna non è più in «Sessioni aperte oggi», e «Apri sessione» per lo stesso artigiano ne apre una
nuova. Finché resta lì, le sue buste sono legate a lei: in una consegna nuova danno «Busta già in raccolta in altra
consegna» e non entrano. La trovi nel riquadro **«Rimaste aperte dai giorni scorsi»** della pagina «📤 Consegna ad
artigiano», con il giorno e l'ora in cui è stata aperta (per esempio «aperta il 10/12 alle 15:04»). Hai due scelte:

- **«Riprendi»**: la consegna si riapre e la data di apertura diventa quella di adesso. Si apre la sua pagina, dove
  puoi aggiungere o togliere buste e confermare come al solito. Da quel momento è una consegna di oggi: compare in
  «Sessioni aperte oggi» e nello storico finisce sotto la data di oggi.
- **«Svuota»**: chiede «Le N buste tornano libere. Continuare?» («La busta torna libera. Continuare?» se è una sola).
  Con OK tutte le buste escono dalla consegna e tornano libere, pronte per una consegna nuova, anche di un altro
  artigiano; in alto compare per esempio «Consegna di Rossi del 10/12 svuotata: 3 buste di nuovo libere». La consegna,
  rimasta vuota, sparisce da sola la prossima volta che apri la pagina «📤 Consegna ad artigiano».

![Il riquadro «Rimaste aperte dai giorni scorsi» con una consegna e i pulsanti «Riprendi» e «Svuota»](img/08-rimaste-aperte-desktop.png)

*Figura 8.3 — «Rimaste aperte dai giorni scorsi»: una consegna di un giorno passato, con l'artigiano, le buste, «aperta
il 12/03 alle 15:04», «Riprendi» e «Svuota».*

Se nel frattempo un collega ha confermato quella consegna, i due pulsanti non fanno niente e la pagina dice «Consegna
non più disponibile: è stata confermata, chiusa o ripresa.». Lo stesso dice «Svuota» se un collega l'ha appena ripresa
(ora è una consegna di oggi, con le sue buste). Se invece l'hai già svuotata da un'altra scheda o da un altro
telefono, la consegna vuota è già sparita e la pagina dice «Consegna non trovata.». In tutti e due i casi aggiorna la
pagina e guarda di nuovo.

Le buste nel cestino non si toccano: restano legate alla consegna, così se le ripristini la ritrovano. Una consegna che
ha solo buste nel cestino non compare in «Rimaste aperte dai giorni scorsi» e non sparisce da sola.

## Le etichette della consegna

Le etichette della consegna sono le **etichette della busta** di 76×127 mm (capitolo 4, [Stampe ed
etichette](04-stampe-ed-etichette.md)), una per ogni busta della consegna, in un solo PDF, in ordine alfabetico del numero interno: per esempio «10/26» viene
prima di «2/26». In
alto c'è «→» con il nome dell'artigiano della consegna; «All'artigiano:» ha la data del giorno in cui si stampa. In
fondo all'etichetta l'artigiano trova la casella «FATTO», «Note:» e le righe per scrivere a mano.

Nella pagina della consegna, sopra i pulsanti di conferma:

- **«👁 Anteprima»** apre il PDF delle etichette in una scheda nuova, senza confermare niente. Dopo la conferma
  diventa **«🖨 Ristampa»**.
- **«📤 Condividi»** dal telefono manda il PDF a WhatsApp, all'email o alla stampa; dal computer lo scarica.

### «🖨 Stampa e conferma»

Chiede «Stampare N etichetta/e e confermare la consegna?». Quello che succede dopo dipende dalla stampante scelta dal
titolare per l'etichetta busta (Impostazioni → «Stampanti», capitolo 4).

**Senza stampante** («Nessuna (solo PDF)»): il PDF delle etichette si apre in una scheda nuova, da stampare a mano, e
la consegna si conferma come con «✓ Conferma senza stampare».

**Con la stampante**: GestRip manda le etichette direttamente alla stampante e conferma la consegna **solo se la
stampante accetta il lavoro**. Allora la lista delle buste fuori bottega dice «Consegna confermata: N buste fuori
bottega. Etichette inviate a … (lavoro …).».

Se la stampa non riesce, la consegna **non** si conferma e la pagina dice «Etichette non stampate:» con il motivo e
«Consegna non confermata.». I motivi sono quelli della stampa diretta del capitolo 4. Puoi riprovare, oppure usare
«👁 Anteprima» e «✓ Conferma senza stampare».

Altri messaggi possibili:

- «Stampa già in corso: aspetta l'esito prima di riprovare.»: un'altra stampa di questa consegna non ha ancora
  risposto.
- «Nessuna busta da confermare: le buste di questa consegna sono già fuori bottega. Per rifare le etichette usa «🖨
  Ristampa».»: la consegna era già confermata.
- «La stampante delle etichette è cambiata: controlla e riprova.»: il titolare ha cambiato la stampante mentre la
  pagina era aperta. Ricarica la pagina e tocca di nuovo il pulsante.
- «Etichette inviate a … (lavoro …), ma la consegna non è stata confermata:» con il motivo: la stampante ha preso le
  etichette, ma nel frattempo la consegna è cambiata. Ricarica la pagina e controlla.

Premuto uno dei due pulsanti di conferma, l'altro si spegne finché la pagina non risponde.

## Il rientro

### La busta fuori bottega

Nella scheda di una busta che è dall'artigiano c'è il riquadro **«🔧 Fuori bottega presso»** con il nome
dell'artigiano, e sotto «Consegnata il» con la data e l'ora della conferma. Nel riquadro ci sono anche:

- **«🖨 Ristampa»**, che apre l'etichetta della busta (capitolo 4), con la data di oggi in «All'artigiano:»;
- **«📤 Condividi»**, che manda o scarica la stessa etichetta;
- **«✓ Segna rientrata»**, per registrare il rientro.

### Registrare il rientro

Quando la busta torna dall'artigiano:

1. apri la sua scheda e tocca «✓ Segna rientrata»: si apre il riquadro «Rientro da» con il nome dell'artigiano;
2. in «Stato lavoro» scegli l'esito;
3. in «Note artigiano (trascritte dall'etichetta)» copia quello che l'artigiano ha scritto a mano sull'etichetta, se
   ha scritto qualcosa;
4. tocca «Conferma rientro»: chiede «Confermare il rientro della busta dall'artigiano?»; con OK la scheda dice
   «Rientro registrato.».

Gli esiti di «Stato lavoro» sono tre:

- **«Fatto → passa a "pronta"»**, già scelto: la busta passa a «Pronta». Se la busta era già pronta, resta pronta;
- **«Da rifare → torna "in lavorazione"»**: la busta torna «In lavorazione»;
- **«Nessun cambio di stato»**: la busta resta nello stato che ha.

![Il riquadro «Fuori bottega presso» con il rientro aperto](img/08-rientro-desktop.png)

*Figura 8.4 — Una busta fuori bottega con «✓ Segna rientrata» aperto: «Stato lavoro» su «Fatto», la nota copiata
dall'etichetta e «Conferma rientro»; sotto «🖨 Ristampa» e «📤 Condividi».*

Il passaggio a «Pronta» con «Fatto» fa quello che fa ogni passaggio a «Pronta» (capitolo 2, [Scheda della
busta](02-scheda-della-busta.md)): la prima volta scrive «Pronta dal», e manda l'email di pronta al cliente che l'ha
chiesta dalla sua pagina, una volta sola per busta (capitolo 7, [Messaggi](07-messaggi.md), «L'email «pronta per il
ritiro»»). Se la busta era già pronta, l'email non riparte. L'avviso di ritiro su WhatsApp invece non parte da solo:
si manda dalla scheda come sempre (capitolo 7). Dopo il rientro la scheda non propone nemmeno la notifica Telegram al
cliente, che invece compare dopo un cambio di stato fatto dalla scheda o dalla lista (capitolo 7).

Dopo il rientro la busta non è più fuori bottega: il riquadro «🔧 Fuori bottega presso» sparisce. Se hai scritto una
nota, la scheda mostra il riquadro **«📝 Note ultimo rientro da artigiano:»** con la nota.

Quando rientra l'ultima busta fuori di una consegna, la consegna si chiude da sola.

### Quando un esito non si può scegliere

L'esito segue gli stati del capitolo 2. Per esempio da «Preventivo» una busta non passa direttamente a «Pronta». In
questi casi, prima che tu confermi, il riquadro del rientro avvisa:

- «Da «Preventivo» l'esito «Fatto» non è applicabile: il rientro con quell'esito viene rifiutato per intero.»;
- «Da «…» nessun esito è applicabile: il rientro può solo lasciare lo stato invariato.», per esempio su una busta
  annullata mentre era fuori.

Se confermi lo stesso un esito che non si può applicare, non si registra niente: la scheda dice per esempio «Da
«preventivo» non si passa a «pronta»: scegli un altro esito lavoro.», e il riquadro del rientro resta aperto con
quello che avevi scritto. Scegli un altro esito, o «Nessun cambio di stato», e conferma di nuovo.

Se compare «La riparazione non risulta fuori bottega.», il rientro l'ha già registrato qualcun altro: ricarica la
scheda. Se compare «Rientro non riuscito. Nessuna modifica applicata.», riprova.

### Il rientro dal QR

Una busta fuori bottega rientra anche dal riquadro che si apre leggendo l'etichetta nella lista (capitolo 6): se il
passo dopo è «✅ Pronta» o «✅ Consegnata», la conferma dice «La busta risulta fuori bottega: viene segnata anche
rientrata dall'artigiano.». In questo caso la busta risulta rientrata senza esito e senza nota. Anche questo rientro
chiude la consegna, se era l'ultima busta fuori.

Il cambio di stato dalla scheda («Cambia stato») e dai pulsanti della lista non registra il rientro: la busta resta
fuori bottega finché non usi «✓ Segna rientrata».

## Lo storico delle consegne

Dal menu ☰ tocca «📋 Storico consegne» (o il link in cima alla pagina delle consegne). La pagina elenca tutte le
consegne, dalla più recente, 30 per pagina. «← Precedenti» e «Successive →» cambiano pagina.

Ogni riga dice «Consegna del» e il giorno di apertura, l'artigiano, lo stato, quante buste ha e, se è chiusa, «chiusa
il» con il giorno. Gli stati sono:

- «in raccolta»: la consegna è aperta e non è ancora confermata;
- «in corso»: almeno una busta è ancora fuori; la riga dice anche «N ancora fuori»;
- «chiusa»: tutte le buste sono rientrate.

In alto si filtra per «Artigiano», per «Stato» («Aperte» sono quelle non chiuse, «Chiuse» quelle chiuse) e per giorno
di apertura con «Dal» e «Al» (i due giorni compresi). «Filtra» applica i filtri, «× Azzera» li toglie. Se nessuna
consegna corrisponde, la pagina dice «Nessuna consegna trovata.».

![La pagina «Storico consegne» con i filtri e due consegne](img/08-storico-consegne-desktop.png)

*Figura 8.5 — «📋 Storico consegne»: i filtri in alto, una consegna «in raccolta» e una «in corso» con «1 ancora fuori».*

Le buste nel cestino non si contano.

### Il dettaglio di una consegna

Un tocco su «Consegna del …» apre il dettaglio, «Consegna #N —» e il nome dell'artigiano, con «Sessione aperta il» e,
se è chiusa, «chiusa il». Se la consegna ha buste, ci sono «🖨 Ristampa» e «📤 Condividi» delle sue etichette.

«Buste» elenca le buste della consegna: il numero (un tocco apre la scheda), lo stato nella consegna («in raccolta»,
«📤 fuori bottega» o «✓ rientrata»), l'inizio della lavorazione, «Uscita» e «rientro» con data e ora («—» se non ci
sono) e la nota del rientro con 📝, se c'è.

«Buste riaperte in un ciclo nuovo» elenca le buste che erano in questa consegna, sono rientrate e poi sono ripartite
con un'altra consegna: per ognuna l'uscita e il rientro di questa consegna, e «📝 nota registrata» se al rientro era
stata scritta una nota.

### Correggere lo storico (solo il titolare)

Su una consegna **chiusa** il titolare vede due pulsanti per correggere gli errori. Il dipendente non li vede. Su una
consegna non chiusa non ci sono.

- **«✕ Elimina dallo storico»**, nell'elenco e nel dettaglio, chiede «Eliminare questa consegna dallo storico? Le N buste
  verranno sganciate ma restano in archivio.». Con OK la consegna sparisce dallo storico e compare «Consegna #N
  eliminata dallo storico (N buste sganciate).». Le buste non si cancellano: perdono solo il collegamento con la
  consegna. I solleciti già registrati restano sulle buste. Nella scheda i giri passati restano con il loro «Consegna
  #N», ma al posto del nome dell'artigiano dicono «artigiano»; il giro più recente dice «Consegna senza sessione».
- **«✕ Sgancia»**, accanto a ogni busta del dettaglio, chiede «Sganciare la busta … da questa consegna? La busta resta
  in archivio.». Con OK la busta esce dalla consegna e compare «Busta sganciata dalla consegna.». Serve per una busta
  finita per sbaglio nella consegna sbagliata.

I messaggi «Solo le consegne chiuse possono essere eliminate dallo storico.» e «Solo le consegne chiuse permettono
questa rimozione.» in pratica non compaiono, perché i pulsanti ci sono solo sulle consegne chiuse. Se compare
«Consegna non trovata.», un altro l'ha già eliminata: ricarica la pagina.

## I giri sulla scheda

Un **giro dall'artigiano** è un viaggio della busta: dall'uscita con la conferma della consegna al rientro. Una busta
può fare più giri, per esempio quando torna con «Da rifare» e riparte.

Quando una busta già rientrata entra in una consegna nuova, anche prima della conferma, la scheda mostra il riquadro
**«🔁 Cicli dall'artigiano»**, con un giro per riga, dal più recente:

- «Consegna #N» (o «Consegna senza sessione» per i giri del programma di prima senza consegna) e l'artigiano;
- «ciclo corrente» sul giro di adesso;
- «Uscita» e «rientro» con data e ora, «—» se non si sanno (per esempio le buste che erano fuori quando i dati sono
  arrivati dal programma di prima);
- «📝 nota registrata», se al rientro di un giro passato era stata scritta una nota. Il testo della nota si vede solo
  per l'ultimo rientro, nel riquadro «📝 Note ultimo rientro da artigiano:».

Finché la busta ha fatto un giro solo e non è in una consegna nuova, il riquadro non c'è: quel giro è già nei riquadri
«🔧 Fuori bottega presso» o «📝 Note ultimo rientro da artigiano:».

## I solleciti

Un **sollecito** ricorda all'artigiano le buste che tiene da troppi giorni. GestRip lo registra sulle buste, con il
giorno, chi l'ha fatto e da quanti giorni la busta era fuori.

### La pagina «⏰ Solleciti pendenti»

Dal menu ☰ tocca «⏰ Solleciti pendenti» (o il link della pagina delle consegne). La pagina elenca le buste **fuori
bottega da almeno N giorni**, divise per artigiano, in ordine di nome; in ogni gruppo dalla busta uscita prima. Le
buste nel cestino non ci sono.

N è la **soglia dei solleciti**: di fabbrica **14 giorni**. Il titolare la cambia in Impostazioni → «Promemoria», nel
campo «Giorni fuori bottega» del promemoria «Solleciti artigiano» (capitolo 7). È la stessa soglia del promemoria e del
numero accanto a «⏰ Solleciti pendenti».

In alto, «Fuori da almeno (giorni)» con «Aggiorna» cambia la soglia solo per questa visita, da 1 a 120 giorni; la
soglia salvata non cambia. I giorni fuori sono giorni interi di 24 ore dalla conferma della consegna.

Se nessuna busta è in ritardo, la pagina dice «Nessun sollecito pendente. Tutto in regola. ✓».

Ogni gruppo ha in testa «🔧» con il nome dell'artigiano, quante buste («2 buste fuori bottega») e il telefono, e
«Ultimo sollecito:» con la data e l'ora, se ce n'è stato uno. Per ogni busta: il numero (un tocco apre la scheda),
l'inizio della lavorazione, «Sollecitata il» se è già stata sollecitata, e i giorni fuori («18gg»).

![La pagina «Solleciti pendenti» con il gruppo di un artigiano](img/08-solleciti-desktop.png)

*Figura 8.6 — «⏰ Solleciti pendenti»: la soglia in giorni con «Aggiorna» e il gruppo di un artigiano, con i tre
pulsanti e la busta fuori da troppi giorni.*

### Registrare un sollecito

Ogni gruppo ha tre pulsanti. Tutti e tre registrano un sollecito per **tutte** le buste del gruppo:

- **«📱 WhatsApp sollecito»**, solo se l'artigiano ha un telefono: registra il sollecito e apre WhatsApp con il numero
  dell'artigiano e il messaggio pronto;
- **«👥 Scegli contatto»**: registra il sollecito e apre WhatsApp con il messaggio pronto, senza numero; il contatto lo
  scegli tu in WhatsApp;
- **«⏰ Registra sollecito»**: chiede «Registrare il sollecito per queste buste?» e registra il sollecito senza
  messaggio, per esempio quando hai telefonato. La pagina dice «Sollecito registrato per N buste.».

Il messaggio WhatsApp è sempre lo stesso: «Ciao …, ti ricordo che hai ancora N buste fuori bottega. Buste:» seguito
dai numeri delle buste. Il messaggio **va mandato a mano** da WhatsApp: GestRip non sa se lo mandi davvero. Dopo
l'apertura di WhatsApp, GestRip torna alla lista.

Se l'artigiano non ha un telefono, il gruppo dice «Telefono artigiano non impostato: scegli tu il contatto. Salva il
numero in Anagrafiche per la prossima volta.» e il pulsante «📱 WhatsApp sollecito» non c'è.

Se nel frattempo le buste sono rientrate, la pagina dice «Nessuna busta da sollecitare per questo artigiano.» e non
registra niente.

### Il riquadro sulla scheda

Nella scheda di una busta sollecitata c'è il riquadro **«⏰ Solleciti all'artigiano»**, con un sollecito per riga, dal
più recente: data e ora, «fuori da Ngg» e chi l'ha registrato. I solleciti restano sulla busta anche dopo il rientro.

### Il promemoria «Solleciti artigiano»

Ogni giorno GestRip può mandare da solo al negozio, per email e Telegram, un messaggio con le buste fuori bottega da
troppi giorni: è il promemoria «🧰 Solleciti artigiano», spiegato nel capitolo 7, [Messaggi](07-messaggi.md). Ogni
busta compare una volta per ogni giro dall'artigiano: se resta fuori, non si ripete ogni giorno. Il promemoria arriva al
negozio, **non all'artigiano**, e non registra nessun sollecito: per sollecitare l'artigiano e registrare il sollecito
si usa la pagina «⏰ Solleciti pendenti»; «🔧 Sollecita artigiano» della scheda manda un messaggio all'artigiano ma non
registra il sollecito (più sotto).

## Il messaggio all'artigiano dalla scheda

Nella scheda di una busta con un artigiano che ha il telefono c'è **«🔧 Sollecita artigiano»**. Non c'è su una busta
chiusa (consegnata, annullata o chiusa). Il pulsante c'è anche se la busta non è ancora uscita.

Il pulsante apre il riquadro «🔧 Sollecita l'artigiano», come quello dell'avviso al cliente (capitolo 7, «Avvisare su
WhatsApp»), con il messaggio già scritto per l'artigiano. Il testo di fabbrica dice il numero della busta (senza «N.»,
per esempio «0045/26»), la lavorazione, lo stato, la consegna prevista, le note visibili e «Dettagli e foto:» con il
link dell'artigiano. Il nome e il telefono del cliente non ci sono mai, e nemmeno i prezzi. Il testo si può correggere
prima di toccare «Invia»; il titolare cambia il testo di fabbrica in Impostazioni → «Messaggi WhatsApp», «Sollecito
artigiano».

Nel testo, «{link}» diventa il link dell'artigiano solo quando tocchi «Invia». «Invia» registra il messaggio in «📨
Invii registrati» con « · all'artigiano» e apre WhatsApp. Il messaggio va mandato a mano da WhatsApp.

Questo messaggio **non** conta come sollecito: non compare in «⏰ Solleciti all'artigiano» e non cambia la pagina «⏰
Solleciti pendenti». Per registrare un sollecito usa quella pagina.

Se nel frattempo è cambiato l'artigiano della busta, il suo telefono, o la busta si è chiusa, il messaggio non parte e
GestRip lo dice, per esempio «L'artigiano della busta è cambiato mentre il messaggio era aperto: niente è stato inviato.
Riaprilo.». Senza indirizzo pubblico un testo con «{link}» non parte (capitolo 7, «Senza indirizzo pubblico»).

## Il link dell'artigiano

Il **link dell'artigiano** apre una pagina, senza accesso, con i dati della busta che servono all'artigiano. Lo
trovi nella scheda, nel riquadro **«🔧 Link per l'artigiano»**, sotto i pulsanti: «Busta, lavorazione, stato e le foto
autorizzate all'artigiano. Nessun dato del cliente. Vale novanta giorni.», e sotto il link, da copiare o toccare.

Il riquadro c'è su ogni busta con un artigiano che non è consegnata, solo se GestRip ha l'indirizzo pubblico. Se
l'artigiano della busta non ha il telefono e la busta è aperta, il riquadro dice anche «Nessun telefono per
l'artigiano: il sollecito su WhatsApp non può partire.».

### Cosa vede l'artigiano

La pagina si chiama «Lavorazione in corso» e mostra:

- il numero della busta, senza «N.» («0045/26», o «45/26» senza etichetta QR);
- «Stato attuale», con le parole della pagina del cliente;
- «Lavorazione», la descrizione del lavoro;
- «Foto (N)», solo le foto che il personale ha reso visibili all'artigiano con il pulsante «Artigiano» sotto ogni foto
  (capitolo 3, [Foto](03-foto.md)); se non ce ne sono, «Nessuna foto disponibile.»;
- in fondo, «Pagina di sola consultazione riservata all'artigiano. Per ogni variazione contatti il negozio.».

![La pagina «Lavorazione in corso» che vede l'artigiano sul telefono](img/08-pagina-artigiano-telefono.png)

*Figura 8.7 — La pagina del link dell'artigiano sul telefono: il numero della busta, «Stato attuale», «Lavorazione»,
la parte delle foto e la frase in fondo.*

L'artigiano non vede mai il nome, il telefono o l'email del cliente, né i prezzi, né le note interne, né la firma. Dalla
pagina non può fare niente: solo guardare.

### Scadenza e revoca

Il link **vale 90 giorni** da quando è stato creato. Ogni volta che apri la scheda GestRip ne crea uno nuovo; quelli
creati prima continuano a valere fino alla loro scadenza.

Il link smette di valere anche prima, da solo, in due casi:

- quando la busta **rientra** dall'artigiano (la data di rientro viene segnata): i link già mandati all'artigiano non
  aprono più la pagina. Se la busta ha ancora l'artigiano, la scheda mostra subito un link nuovo, che vale, da mandare
  se la busta torna da lui;
- quando la busta **passa a un altro artigiano**, o le togli l'artigiano: il primo artigiano non la vede più. La scheda
  mostra subito il link nuovo, per il nuovo artigiano.

Il titolare può anche spegnerlo a mano: nel riquadro «🔧 Link per l'artigiano» c'è **«Revoca il link»**. Chiede
conferma e poi dice «Link dell'artigiano revocato: i link mandati prima non valgono più.»: tutti i link di quella
busta mandati fino a quel momento smettono di funzionare, e il riquadro mostra subito un link nuovo, che vale. Usalo
se hai mandato il link alla persona sbagliata. Il dipendente non vede il pulsante.

Un link scaduto, revocato, sbagliato o di una busta nel cestino mostra solo «Riparazione non disponibile». I link degli
artigiani mandati dal programma di prima si aprono ancora finché sono validi, ma smettono di valere come gli altri al
rientro, al cambio di artigiano o con «Revoca il link».

## Senza JavaScript

Se il browser non esegue gli script della pagina (raro: un browser molto vecchio o con gli script spenti), le pagine
degli artigiani funzionano lo stesso, ma:

- i pulsanti che chiedono conferma («Elimina», ✕, «✓ Conferma senza stampare», «Conferma rientro», «⏰ Registra
  sollecito», «✕ Elimina dallo storico», «✕ Sgancia») eseguono subito, senza la domanda. Toccali solo quando sei sicuro;
- «📷 Scansiona» non fa niente: per leggere le etichette si usa il lettore a pistola nel campo «Numero busta»;
- dopo «Aggiungi» il cursore non torna da solo nel campo «Numero busta»: toccalo prima della busta dopo;
- **senza stampante, «🖨 Stampa e conferma» apre solo il PDF delle etichette e non conferma la consegna**: dopo aver
  stampato tocca «✓ Conferma senza stampare»;
- «📤 Condividi» scarica il PDF;
- «📱 WhatsApp sollecito» e «👥 Scegli contatto» aprono WhatsApp nella stessa scheda, invece di aprirlo in una scheda
  nuova e tornare alla lista.
