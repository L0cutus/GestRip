# Messaggi

Questo capitolo spiega come GestRip parla con chi sta fuori dal negozio:

- la **pagina del cliente**, che il cliente apre con il link della sua busta: lo stato, le foto, il preventivo da
  confermare e la conversazione con il negozio;
- l'**avviso su WhatsApp**, che il personale prepara in GestRip e manda a mano da WhatsApp;
- i **testi dei messaggi**, che il titolare può cambiare;
- l'**avviso email**, che il cliente chiede dalla sua pagina e che parte da solo quando la busta è pronta;
- **Telegram**: le notifiche al cliente con il **bot del negozio** e gli avvisi alla **chat del negozio**;
- i **provider di invio**, cioè la configurazione della posta e di Telegram;
- i **promemoria automatici**, i messaggi che GestRip manda da solo al negozio ogni giorno.

I **canali di invio** sono tre. **WhatsApp** non parte mai da solo: GestRip prepara il testo e apre WhatsApp, e il messaggio lo
manda chi è al banco. L'**email** e **Telegram** partono da soli dalla **coda uscente**, ma solo dopo che il titolare
li ha configurati e accesi.

**Chi può fare cosa.**

- **Titolare e dipendente:** avvisare il cliente o l'oreficeria su WhatsApp, rispondere nella conversazione,
  mandare la notifica Telegram dopo un cambio di stato, «Azzera l'avviso», «Togli dalla lista», revocare la
  risposta a un preventivo, aprire l'«👁 Anteprima cliente», leggere i riquadri dell'avviso email e degli invii.
- **Solo il titolare:** «Revoca link» e «Genera nuovo link», i testi dei messaggi (Impostazioni → «Messaggi
  WhatsApp»), i provider di invio (Impostazioni → «Provider») e i promemoria (Impostazioni → «Promemoria»).

Le schermate e gli esempi sono fatti con dati inventati: nomi, numeri, indirizzi e link non sono veri.

## La pagina del cliente

### Il link del cliente

Ogni busta ha un **link del cliente**, un indirizzo nella forma «…/r/…». Chi ha il link apre la pagina «La tua
riparazione» senza accesso e senza password: per questo il link va dato solo al cliente.

Il link nasce quando si salva la busta nuova, e vale **90 giorni**. Un link scaduto, o una busta che non ha ancora un
link (per esempio una busta del programma di prima), ne riceve uno nuovo, di altri 90 giorni, al **prossimo invio**,
per esempio un messaggio WhatsApp con «{link}» o l'email di pronta. Lo stesso vale per il link spento da solo quando
la busta passa a un'altra oreficeria (o torna al cliente diretto). Un link **revocato dal titolare** con «Revoca link»
invece non rinasce da solo: lo rimette solo il titolare, con «Genera nuovo link» (più sotto).

Nella scheda della busta, in fondo, la riga «🔗 Link cliente …» dice come sta il link:

- «attivo fino al 05/02/2027», con il giorno in cui scade;
- «non ancora emesso: nasce al primo invio»;
- «revocato dal titolare: gli avvisi partono senza link finché il titolare non genera un nuovo link»;
- «revocato: al prossimo invio ne nasce uno nuovo», per un link spento dal cambio di oreficeria o arrivato già
  revocato dal programma di prima;
- «scaduto: al prossimo invio ne nasce uno nuovo»;
- «attivo fino al 05/02/2027, emesso prima dei link stabili: al prossimo invio ne nasce uno nuovo», per un link
  arrivato dal programma di prima: funziona fino a quel giorno, ma il prossimo invio ne crea uno nuovo.

Se il vecchio link del programma di prima («…/stato/…») è stato revocato, la riga aggiunge «· link storico revocato».
Se il link è già stato mandato, la riga aggiunge «· inviato il …» con il giorno. Su una busta di un'oreficeria la
riga dice «🔗 Link dell'oreficeria …»: il link è dell'oreficeria, non del cliente finale.

Solo il titolare vede, accanto alla riga, il menu «⋯» con due comandi. Il dipendente vede solo la riga.

- **«Revoca link»** (solo con un link attivo) chiede conferma e spegne il link: il cliente non apre più la pagina.
  Da quel momento i messaggi alla busta partono **senza link**, chiunque li mandi: al posto di «{link}» non c'è
  niente, e chi manda l'avviso vede «Avviso senza link: link revocato dal titolare.». «Revoca link» chiude anche gli
  avvisi email e Telegram del cliente: l'indirizzo email si toglie e le iscrizioni Telegram si spengono, quindi
  l'email di pronta e le notifiche Telegram non partono più, finché il cliente non si iscrive di nuovo dalla pagina
  con un link nuovo. Per ridare il link al cliente, il titolare tocca «Genera nuovo link».
- **«Genera nuovo link»** chiede «Generare un nuovo link? Il link attuale smette di funzionare.» e crea un link
  nuovo. Il link nuovo si vede **una volta sola**, nel riquadro «Nuovo link cliente, mostrato una volta»: copialo
  subito se ti serve.

«Genera nuovo link» non funziona se GestRip non ha l'**indirizzo pubblico** (più sotto, «Senza indirizzo
pubblico»). «Revoca link» funziona sempre.

### Cosa vede il cliente

La pagina mostra in alto il nome del negozio, «La tua riparazione» e il numero della busta. Il numero è scritto senza
«N.»: «0045/26» se la busta ha l'etichetta QR, «45/26» se non ce l'ha. Le pagine del negozio continuano a scrivere
«N. 45/26».

Sotto ci sono, nell'ordine:

- «Stato attuale»;
- i riquadri di Telegram e dell'email, quando ci sono (più sotto in questo capitolo);
- le date: «Accettata» (sempre), poi «Consegna prevista», «Tempo indicativo», «Pronta dal» e «Consegnata», ognuna
  solo se c'è;
- «Lavorazione», con la descrizione della busta;
- «Nota del laboratorio», con le note pubbliche della busta (mai le note interne);
- «Preventivo» e «Prezzo finale», se ci sono;
- il preventivo da confermare, le foto e la conversazione, in quest'ordine, quando ci sono;
- in fondo «Per informazioni contattare …» con il nome del negozio e il link «Informativa privacy».

La pagina non mostra mai il nome né il telefono del cliente.

![La pagina del cliente sul telefono: testata, stato e riquadro Telegram](img/07-pagina-cliente-telefono.png)

*Figura 7.1 — La pagina del cliente sul telefono: il nome del negozio, «La tua riparazione» con il numero della busta,
«Stato attuale» e il riquadro «📲 Vuoi essere avvisato in tempo reale?» (c'è con Telegram acceso).*

Le date sono scritte come sulla ricevuta, per esempio «05/11/2026». Una consegna scritta a parole nella busta, per
esempio «fine mese», resta scritta così.

«Tempo indicativo» («Pronta di solito in 5-8 giorni dal ritiro») compare solo se la stima dei tempi è accesa, la busta
è aperta e il negozio non ha scritto una data di consegna (capitolo 10, [Dettato AI e stima dei
tempi](10-dettato-ai-e-stima-dei-tempi.md)).

- Guarda il video: [la pagina del cliente](video/video-4-pagina-cliente.mp4).

### Le foto

Il cliente vede solo le foto che nella scheda hanno «Cliente ✓». Su una busta di un'oreficeria la pagina la apre
l'oreficeria, che vede le foto con «Orefice ✓» (capitolo 3, [Foto](03-foto.md), «Chi vede le foto»).

Toccando una foto, la foto si apre a tutto schermo: «‹» e «›» passano alla foto prima e dopo, «← Indietro» torna
alla pagina. Se nella scheda nascondi una foto al cliente, la foto sparisce subito anche dalla sua pagina.

Le pagine pubbliche (la pagina del cliente, i vecchi link, la pagina dell'artigiano, la pagina del lotto) chiedono ai
motori di ricerca di non metterle fra i risultati: anche se un link finisse in giro, Google e simili non lo mostrano.
Mostrano al massimo **600 foto al minuto** allo stesso indirizzo internet: molto più di quante ne servono a chi sfoglia la pagina.
Oltre, per quel minuto la foto non si vede e al suo posto c'è «Foto non disponibile»; basta aspettare un minuto.

Nel registro attività una foto vista dalla pagina pubblica lascia **una riga ogni quarto d'ora** per chi la guarda (la
foto intera e la miniatura hanno righe separate), non una riga a ogni apertura. Chi guarda la stessa foto dieci volte in
cinque minuti lascia una riga sola.

### Il preventivo

Quando la busta è in «Preventivo» e il negozio ha scritto l'importo, la pagina mostra «Approva il preventivo» con
l'importo e due scelte:

- **«✓ Confermo il preventivo»**: la busta passa da sola in «In lavorazione».
- **«✗ Non procedo»**: la pagina chiede «Confermi di NON voler procedere con la riparazione?», con un motivo
  facoltativo (al massimo 300 caratteri), e «✗ Confermo: non procedo» o «Annulla». Il rifiuto **non cambia lo
  stato** della busta: decide il negozio.

![Il riquadro «Approva il preventivo» con i due pulsanti](img/07-preventivo-cliente-telefono.png)

*Figura 7.2 — Sulla pagina del cliente, «Approva il preventivo» con l'importo, «✓ Confermo il preventivo» e «✗ Non
procedo».*

Se la busta è in «Preventivo» ma l'importo non c'è ancora, la pagina dice «ℹ️ Preventivo in corso di definizione»
e non ci sono pulsanti.

Il cliente risponde **una volta sola**. Dopo, la pagina mostra «🤝 Preventivo confermato» o «🤝 Hai dichiarato di non
procedere» con il giorno e l'ora, e per cambiare idea il cliente deve contattare il negozio.

Nella scheda, il riquadro «🤝 Preventivo» mostra la risposta («Confermato dal cliente il …» o «Il cliente ha
dichiarato di NON procedere il …»), il motivo del rifiuto se c'è e la storia delle risposte.

Il pulsante «Revoca» del riquadro annulla la risposta, dopo una conferma; la risposta resta nella storia.

- Dopo la revoca di una **conferma**, la busta resta nello stato in cui è (di solito «In lavorazione»). Per far
  rispondere di nuovo il cliente, rimetti la busta in «Preventivo».
- Dopo la revoca di un **rifiuto**, il cliente rivede i pulsanti; una busta che nel frattempo era stata annullata
  torna in «Preventivo».

Una risposta del cliente compare nella campanella 🔔 e, se Telegram è acceso, arriva anche alla chat del negozio
(più sotto, «Telegram per il negozio»).

### La conversazione

Sotto le foto la pagina ha «💬 Lascia un messaggio»: i messaggi della busta dal più vecchio e il campo per scriverne
uno nuovo, con «Invia messaggio». Accanto a ogni messaggio c'è chi l'ha scritto: il logo del negozio per il negozio,
👤 per il cliente (o l'oreficeria), 👤 con il segno di WhatsApp per un messaggio arrivato su WhatsApp e trascritto.

Un messaggio è lungo al massimo **1000 caratteri**. Per ogni busta il cliente scrive al massimo **10 messaggi
all'ora**; oltre, la pagina dice «Ha già inviato molti messaggi nell'ultima ora: riprovi più tardi o contatti il
negozio.».

Con la pagina aperta i messaggi nuovi del negozio arrivano da soli **ogni 30 secondi**, con un bip e, se il telefono
lo permette, una notifica. Senza la pagina aperta, basta ricaricarla.

Una busta consegnata, annullata o chiusa non mostra la conversazione e non riceve messaggi.

Nella scheda il riquadro «💬 Conversazione con il cliente» (o «con l'oreficeria») mostra tutti i messaggi. Aprire la
scheda li segna come letti. Un messaggio arrivato mentre la scheda è aperta si vede ricaricando la pagina.

Per rispondere scrivi nel campo «Rispondi al cliente» (o «Rispondi all'oreficeria») e tocca «Invia 🏪». La risposta
compare sulla pagina del cliente. Poi:

- se il cliente è iscritto alle notifiche Telegram, la notifica parte da sola e la scheda dice «Risposta inviata. 📲
  Notifica Telegram accodata per il cliente»;
- altrimenti la scheda dice «Risposta inviata.» e si apre il riquadro dell'avviso su WhatsApp, con il messaggio di
  aggiornamento già scritto (più sotto, «Avvisare su WhatsApp»).

Su una busta chiusa la risposta resta nella conversazione del negozio, ma la pagina del cliente non la mostra e non si
propone nessun avviso.

### La campanella

La campanella 🔔 in alto su ogni pagina conta i messaggi dei clienti non letti e le risposte ai preventivi non lette.
Toccandola si vedono le cinque più recenti e «Vedi tutte →», che apre la lista con le buste che hanno notifiche.
Senza niente da leggere la campanella non c'è.

Il numero si aggiorna cambiando pagina, e compare anche nel titolo della scheda del browser.

### «👁 Anteprima cliente»

«👁 Anteprima cliente», l'ultimo pulsante delle azioni della scheda, apre la pagina come la vede chi ha il link: il
cliente, o l'oreficeria per le sue buste, con le foto che vede lui. In cima c'è la barra «👁 Anteprima: così la vede
il cliente. Nulla qui viene inviato.» con «← Indietro», che torna alla scheda.

Nell'anteprima i pulsanti e i campi sono spenti: non si manda niente e non si segna letto niente. L'anteprima funziona
anche con il link revocato o scaduto. Una busta consegnata non ha il pulsante.

Ogni apertura dell'anteprima lascia una riga nel registro attività.

### Quando il link non apre la pagina

Un link revocato, scaduto o sostituito da «Genera nuovo link», o il link di una busta passata a un'altra oreficeria
o nel cestino, apre solo la frase «Riparazione non disponibile». La frase è sempre la stessa, così nessuno capisce
perché il link non va.

Dopo **30 link sbagliati in un minuto** dallo stesso indirizzo internet, quell'indirizzo è fermo per **15 minuti**:
in quel tempo anche un link giusto risponde «Riparazione non disponibile».

### I vecchi link del programma di prima

I link mandati ai clienti dal programma di prima continuano a funzionare finché non scadono.

I vecchi link della forma «…/stato/…» (con la password breve o con il link firmato) aprono la pagina del cliente
ridotta: niente preventivo da confermare, solo le foto con «Cliente ✓». La password si può scrivere con gli spazi o in
minuscolo, e il numero anche con gli zeri davanti («0046/26»).

Su una busta di un'oreficeria il vecchio link, che può essere finito in mano al cliente finale, non mostra i prezzi,
la conversazione né le foto.

Dopo «Revoca link» o «Genera nuovo link» anche il vecchio link non apre più la pagina. Chi ha la password giusta legge
«Link non più attivo. Chiedi a <negozio> il link nuovo della tua riparazione.»; chi ha la password sbagliata legge
«Riparazione non disponibile». Dopo **10 tentativi sbagliati in 15 minuti** dallo stesso indirizzo internet,
quell'indirizzo è fermo per **15 minuti**.

Le password brevi dei vecchi link hanno un freno in più, per busta: dopo **5 password sbagliate in un'ora** sulla
stessa busta, da qualunque indirizzo, i vecchi link con la password di quella busta sono fermi per **un'ora**. In
quell'ora anche la password giusta mostra «Riparazione non disponibile», come una sbagliata; poi il link torna a
funzionare da solo. I vecchi link firmati non hanno questo freno.

I vecchi link firmati funzionano solo se chi ha installato GestRip ha copiato il segreto del programma di prima.
Senza, funzionano solo quelli con la password breve.

I vecchi indirizzi del portale delle oreficerie («…/m/…») mostrano «Il portale non è più attivo.» con il nome e il
telefono del negozio. Un telefono che aveva installato il portale come app ne cancella le pagine salvate.

## Avvisare su WhatsApp

### Il riquadro dell'avviso

Il riquadro dell'avviso si apre da tre punti:

- **«📲 Avvisa cliente»** nella scheda, o **«📲 Avvisa oreficeria»** su una busta di un'oreficeria;
- il **📲** di ogni busta aperta nella lista;
- dopo «Invia 🏪» di una risposta, se il cliente non è iscritto a Telegram (sopra, «La conversazione»).

Il riquadro ha un titolo («📲 Avvisa il cliente», «📲 Avvisa l'oreficeria» o, per una busta pronta da avvisare, «📲
Avviso di ritiro»), il numero «Busta 0045/26», la riga «WhatsApp» con il numero di telefono, il messaggio già scritto
in «Messaggio (puoi correggerlo)» e i pulsanti «Invia» e «Annulla».

![Il riquadro «Avvisa il cliente» con il messaggio del preventivo](img/07-avviso-whatsapp-telefono.png)

*Figura 7.3 — Il riquadro dell'avviso su WhatsApp di una busta in «Preventivo», sul telefono: il titolo, la busta, il
numero di telefono, il messaggio da correggere, «Invia» e «Annulla».*

Aprire il riquadro e chiuderlo con «Annulla», con Esc o con un tocco fuori non registra niente.

Il testo lo sceglie GestRip, secondo la busta:

- il **preventivo**, se la busta è in «Preventivo» (con o senza importo);
- **pronta per il ritiro**, se la busta è pronta;
- **compro oro pronta per la firma**, se la scheda Compro Oro è valutata;
- il **primo messaggio con il link** per seguire la riparazione, se il link non è mai stato mandato;
- l'**aggiornamento**, in tutti gli altri casi e sempre dopo una risposta nella conversazione.

Su una busta di un'oreficeria il messaggio va **sempre all'oreficeria**, mai al cliente finale, con il testo
«Aggiornamento oreficeria».

Nei messaggi il numero della busta è scritto senza «N.»: «0045/26» con l'etichetta QR, «45/26» senza.

Nel testo, «{link}» diventa il link della busta solo quando tocchi «Invia».

### «Invia»

«Invia» registra il messaggio e apre WhatsApp in una scheda nuova, con il numero e il testo già pronti. GestRip intanto
torna alla lista, con i filtri che avevi prima. **Il messaggio va comunque mandato a mano da WhatsApp**: GestRip non sa
se lo mandi davvero.

Se il messaggio è vuoto, il riquadro dice «Il messaggio è vuoto: niente è stato inviato.» e resta aperto.

Se nel frattempo la busta è cambiata (per esempio è diventata pronta, ha cambiato oreficeria o telefono), il messaggio
non parte e GestRip dice cosa è successo, per esempio «La busta è diventata pronta mentre il messaggio era aperto:
niente è stato inviato. Riaprilo per l'avviso di ritiro.». Basta riaprire il riquadro.

- Guarda il video: [avviso di ritiro su WhatsApp](video/video-3-avviso-whatsapp.mp4).

### L'avviso di ritiro, una volta sola

L'avviso di ritiro (il messaggio «pronta per il ritiro») si manda **una volta sola**. Nella scheda di una busta pronta
il riquadro «🔔 Avviso di ritiro» dice «Non ancora avvisata. L'avviso singolo si manda una volta sola.» oppure, dopo
l'invio, «📲 Avvisato il 05/11/2026 10:30», con sotto la storia degli avvisi.

Per mandarlo di nuovo tocca **«Azzera l'avviso»**: chiede «Azzerare l'avviso? La busta potrà essere avvisata di nuovo e
lo storico resta.» e, con OK, la scheda dice «Fatto: la busta può essere avvisata di nuovo.».

Se la busta è già avvisata e provi a rimandare l'avviso, GestRip dice «Questa busta è già stata avvisata: azzera
l'avviso per rifarlo.».

Una busta di un'oreficeria che è in un lotto ancora aperto riceve l'avviso con il lotto: il riquadro dice «In un lotto
ancora aperto: l'avviso parte con il lotto.» con il link «Apri il lotto» (capitolo 9, [Oreficerie](09-oreficerie.md)).

### «📲 Salva e avverti cliente»

Nella modifica di una busta pronta, se il cliente (o l'oreficeria) ha un numero, c'è il pulsante **«📲 Salva e avverti
cliente»**. Salva come «Salva modifiche» e subito dopo apre il riquadro dell'avviso di ritiro, con il prezzo appena
scritto.

Se il salvataggio non va (per esempio la descrizione è vuota), il modulo resta aperto con l'errore e il riquadro non si
apre.

### «✅ Valutata» dal riquadro del QR

Su una scheda Compro Oro, «✅ Valutata» nel riquadro della busta aperto dalla lettura del QR (capitolo 6, [La lista, la
ricerca e il QR](06-ricerca-e-qr.md)) registra subito anche l'avviso «pronta per la firma». Il riquadro mostra «↗ Apri
WhatsApp», con il messaggio già pronto, e «👁 Consultazione».

WhatsApp si apre solo toccando «↗ Apri WhatsApp»; GestRip intanto torna alla lista.

Se l'avviso non può partire, la scheda passa lo stesso a «Valutata» e la lista dice perché:

- «(no WA, telefono mancante)», se il cliente non ha un numero;
- «già stata avvisata: azzera l'avviso dal dettaglio per rifarlo.»;
- «è in un lotto ancora aperto: l'avviso parte col lotto.»;
- un testo dei messaggi da correggere, con il suo nome;
- l'indirizzo pubblico mancante.

### Senza numero di telefono

Se il cliente (o l'oreficeria) non ha un numero, nella scheda il pulsante «📲 Avvisa cliente» non c'è. Il 📲 della
lista apre il riquadro con «Nessun recapito per il cliente: avvisalo in un altro modo.» (o «… per l'oreficeria …») e
il solo pulsante «Chiudi».

### Senza indirizzo pubblico

L'**indirizzo pubblico** è l'indirizzo internet con cui i clienti raggiungono GestRip. Lo scrive chi installa, nel
file di configurazione del PC, nella riga «indirizzo_pubblico = https://…». Senza, GestRip non sa scrivere i link per i
clienti.

Se l'indirizzo pubblico manca, un messaggio con «{link}» non parte. Il riquadro dice che cosa manca e come rimediare:
aggiungere la riga «indirizzo_pubblico» nel file di configurazione e riavviare GestRip. Aggiunge anche «Togli {link}
dal testo per mandarlo senza link.» (o «Togli {telegram_optin}…», o «Togli {link} e {telegram_optin}…» se il testo ha
anche il link Telegram).

### «📨 Invii registrati»

Nella scheda, sotto «Rispondi al cliente», **«📨 Invii registrati (N)»** si apre con un tocco e mostra tutto quello
che è stato registrato per la busta, dal più recente: il canale di invio, lo stato, l'ora, il destinatario e il testo. N è
quante righe ci sono. Senza invii il riquadro non c'è.

«Registrato» non vuol dire «ricevuto»:

- per **WhatsApp** la riga dice che hai aperto WhatsApp con quel messaggio, non che il cliente l'abbia ricevuto o
  letto;
- per l'**email** dice che l'email è in coda o che il server di posta l'ha accettata;
- per **Telegram** («Telegram cliente», senza la chat) dice che la notifica è in coda o che Telegram l'ha accettata.

Nelle email registrate i link di conferma e di disattivazione non si vedono: restano solo nell'email del cliente.

**«Togli dalla lista»** toglie dalla lista una riga WhatsApp, per esempio un messaggio preparato e poi non mandato.
C'è su ogni riga WhatsApp che non è l'avviso di ritiro. Chiede «Togliere questo messaggio dalla
lista? Non cambia ciò che hai già inviato su WhatsApp.». L'avviso di ritiro non si toglie da qui: si azzera con
«Azzera l'avviso».

## I testi dei messaggi

Il titolare cambia i testi in Impostazioni → **«Messaggi WhatsApp»**. La pagina si chiama «Testi dei messaggi» e ha
tre parti: i messaggi WhatsApp, le notifiche Telegram al cliente e gli avvisi email al cliente.

Ogni riquadro è un tipo di messaggio, con il suo nome, i **segnaposto** che il testo può usare, la casella del testo,
«Salva il testo», «Ripristina predefinito» e un'anteprima con dati inventati. I segnaposto sono le parole fra
graffe, per esempio «{nome}» o «{numero}»: GestRip le sostituisce con i dati della busta.

![Il riquadro del testo «Pronta — con link» nella pagina «Testi dei messaggi»](img/07-testi-desktop.png)

*Figura 7.4 — Il riquadro del testo «Pronta — con link»: i segnaposto, la casella del testo, «Salva il testo»,
«Ripristina predefinito» e l'anteprima con dati inventati.*

I testi WhatsApp sono:

- «Preventivo (con importo)» e «Preventivo (senza importo)»;
- «Pronta — Compro oro» e «Pronta — con link»;
- «Invia link stato cliente», il primo messaggio con il link;
- «Aggiornamento link al cliente», l'aggiornamento, usato anche dopo una risposta nella conversazione;
- «Aggiornamento oreficeria», il messaggio a un'oreficeria per una sua busta, che ogni busta di un lotto registra al
  momento dell'invio del lotto, con il link del lotto al posto di «{link}»;
- «Avviso lotto pronte oreficeria», il messaggio unico del lotto, con i segnaposto «{oref_nome}», «{n_buste}»,
  «{link}» e «{negozio}» (capitolo 9);
- «Sollecito artigiano».

I testi Telegram sono «Cambio stato riparazione» e «Nuovo messaggio dal negozio». I testi email sono l'oggetto e il
testo dell'email di conferma e dell'email di pronta.

«{telegram_optin}» in un testo per il cliente diventa il link per attivare le notifiche Telegram (più sotto,
«Telegram per il cliente»). Vale solo per il cliente diretto, non per un'oreficeria.

«Salva il testo» salva e la pagina dice «Testo salvato: <nome del testo>.». Un testo è lungo al massimo **4000
caratteri**.

Un testo con un segnaposto che quel tipo di messaggio non può usare (per esempio «{password}») **non si salva**: la
pagina dice «Testo non salvato:» e quale segnaposto non va.

Due testi hanno regole in più:

- il testo dell'email di conferma deve contenere «{link_conferma}»; senza, non si salva e la pagina dice «Manca il
  segnaposto obbligatorio {link_conferma}»;
- l'oggetto delle due email deve stare su una riga sola; su più righe non si salva e la pagina dice «L'oggetto deve
  stare su una riga».

«Ripristina predefinito» chiede «Rimettere il testo predefinito al posto di quello salvato?» e rimette il testo di
fabbrica. Anche salvare la casella vuota rimette il testo di fabbrica.

Se un testo salvato non vale più, il suo riquadro dice «⚠️ Questo testo non è valido.» e nessun messaggio di quel tipo
parte finché non lo correggi o ripristini il predefinito. Il riquadro dell'avviso WhatsApp, in quel caso, non propone
nessun testo: puoi scrivere il messaggio a mano.

## L'avviso email al cliente

### Il riquadro sulla pagina del cliente

Con l'invio delle email acceso (più sotto, «I provider di invio») e l'indirizzo pubblico configurato, la pagina del
cliente ha il riquadro **«📧 Preferisci un avviso via email?»**. Con l'invio spento il riquadro non c'è.

Il cliente scrive la sua email, spunta il consenso («Acconsento a ricevere l'avviso via email per questa riparazione»,
con il link all'informativa privacy) e tocca **«Attiva avviso email →»**. Senza il consenso la pagina dice «⚠️ Serve il
consenso per attivare l'avviso.»; con un indirizzo sbagliato «⚠️ Controlla l'indirizzo email.».

Al cliente arriva l'email «Conferma avviso email — busta 0045/26» con un **link di conferma che vale 48 ore**. Il link
apre una pagina con il pulsante «Conferma»: l'email è confermata solo quando il cliente tocca il pulsante, così un
programma che apre da solo i link delle email non conferma niente. Dopo, la pagina dice «Email confermata ✅» con il link
«Torna alla tua riparazione».

Finché il cliente non conferma, il riquadro dice **«📬 Conferma la tua email»**, cosa è successo all'email di conferma
(in invio, mandata, non riuscita o non partita) e il pulsante «Reinvia conferma».

Dopo la conferma il riquadro dice **«✅ Avviso email attivo»** con l'indirizzo e il pulsante «Disattiva», che chiede
conferma.

Ogni email al cliente finisce con «Per disattivare gli avvisi:» e un link. Il link apre una pagina con il pulsante
«Disattiva» e vale **10 anni**.

Per ogni busta valgono al massimo **6 richieste** e **6 «Disattiva» all'ora**; oltre, la pagina dice «⚠️ Troppe
richieste nell'ultima ora: riprova più tardi o contatta il negozio.».

Su una busta di un'oreficeria il riquadro è dell'oreficeria, sulla pagina aperta con il suo link. Il vecchio link
«…/stato/…» di una busta di un'oreficeria non ha il riquadro. Una busta consegnata, annullata o chiusa non ha il
riquadro.

Nell'«👁 Anteprima cliente» il riquadro si vede come lo vede il cliente, con i pulsanti spenti.

I testi delle email sono quelli di Impostazioni → «Messaggi WhatsApp», nella parte «Avvisi email cliente».

### L'email «pronta per il ritiro»

Quando la busta passa a «Pronta», al cliente con l'email confermata parte da sola l'email «La tua riparazione è pronta
— busta 0045/26», con il link della sua pagina. Vale per ogni passaggio a «Pronta»: dalla scheda, dalla lista con «✓
Pronta» o con il menu dello stato, dal riquadro del QR con «✅ Pronta», dal rientro dall'artigiano con l'esito «Fatto», o riaprendo in «Pronta» una busta
consegnata.

L'email di pronta parte **una volta sola**. Se la busta torna in lavorazione e poi di nuovo pronta, non ne parte
un'altra. Ne parte un'altra solo se la prima non è riuscita (la coda l'ha data per fallita).

L'email va a chi l'ha chiesta: su una busta di un'oreficeria, all'oreficeria. Se nel frattempo la busta è passata a
un'altra oreficeria o al cliente diretto, l'email non parte.

Con l'invio delle email spento l'email di pronta non parte; al prossimo passaggio a «Pronta» con l'invio acceso, sì.

Una scheda Compro Oro non arriva mai a «Pronta» e non ha l'email di pronta.

### Il riquadro «📧 Avviso email» nella scheda

Nella scheda, sotto «🔔 Avviso di ritiro», il riquadro **«📧 Avviso email»** mostra l'indirizzo che il cliente ha
scritto e «In attesa di conferma» o «Confermato». Il riquadro c'è solo se il cliente ha chiesto l'avviso email, e lo
vedono titolare e dipendente.

Sotto c'è l'email di pronta:

- «Email di pronta: partirà da sola al passaggio a «pronta», una volta.»;
- «Email di pronta: l'email non è disponibile (Impostazioni › Provider): al passaggio a «pronta» non partirà.», con
  l'invio spento o senza indirizzo pubblico;
- «… In coda dal …», «… Accettato dal provider il …» (il server di posta l'ha presa: non vuol dire che sia arrivata) o
  «… Fallito il …. Riparte al prossimo passaggio a «pronta».»;
- «Email di pronta non accodata:» con il motivo, per esempio «testo dell'email non valido nelle Impostazioni»;
- «Email di pronta inviata dal gestionale precedente il …», per quelle mandate dal programma di prima;
- «Email di pronta: tolta dalla coda dal titolare.», per un'email scartata nella pagina dei provider: non ne parte
  un'altra.

### I vecchi link delle email del programma di prima

I link di conferma e di disattivazione mandati dal programma di prima non valgono più.

Un vecchio link di conferma dice «Link non valido o scaduto»: il cliente ne chiede uno nuovo con «Reinvia conferma»
dalla sua pagina.

Un vecchio link di disattivazione (e ogni link di disattivazione non valido) apre la pagina «Disattiva gli avvisi
email», dove il cliente scrive la sua email e tocca «Mandami il link». Se l'indirizzo riceve gli avvisi, gli arriva
un'email con un link nuovo per disattivarli. La pagina risponde sempre allo stesso modo, così nessuno può scoprire
quali email sono iscritte.

Con l'invio delle email spento la stessa pagina ha il pulsante «Invia richiesta» e risponde «Al momento il negozio non
manda email. Per disattivare gli avvisi o per qualunque dubbio chiedi al negozio.».

## Telegram per il cliente

Il cliente può ricevere su Telegram le notifiche della sua riparazione: quando cambia stato e quando il negozio gli
scrive. Le notifiche arrivano dal **bot del negozio**, un account Telegram automatico che il titolare collega in
Impostazioni → «Provider».

Tutto quello che segue funziona solo con «Invio Telegram» e «Notifiche Telegram ai clienti» accesi, il bot
configurato e l'indirizzo pubblico. Vale solo per il cliente diretto: una busta di un'oreficeria non ha notifiche
Telegram.

### Il riquadro sulla pagina del cliente

Sopra il riquadro dell'email, la pagina del cliente (anche quella aperta con il vecchio link «…/stato/…») ha il
riquadro **«📲 Vuoi essere avvisato in tempo reale?»** con il pulsante **«Attiva su Telegram →»**.

Il riquadro c'è solo su una busta del cliente diretto non chiusa, con Telegram acceso e con il nome del bot già letto
(lo legge «✈ Invia messaggio di prova» nella pagina dei provider). Nell'«👁 Anteprima cliente» si vede, spento.

Il pulsante apre Telegram sulla chat del bot, con il pulsante «Avvia». Il link vale **24 ore** e una volta sola. Aprirlo
non iscrive ancora nessuno: l'iscrizione la fa il bot.

Anche un messaggio WhatsApp con «{telegram_optin}» porta lo stesso link; quel link vale **60 minuti**.

Per ogni busta valgono al massimo **6 link all'ora** dal pulsante e altri **6 all'ora** dai messaggi WhatsApp. Oltre
il limite del pulsante, il riquadro dice «⚠️ Troppe richieste nell'ultima ora: riprova più tardi o contatta il
negozio.». Oltre il limite dei messaggi WhatsApp, il link apre una pagina con il solo testo «Troppe richieste
nell'ultima ora: riprova più tardi o contatta il negozio.».

Se Telegram è spento, il link dei messaggi WhatsApp risponde «Servizio notifiche temporaneamente non disponibile.». Per
questo il riquadro dell'avviso WhatsApp avvisa quando il testo ha il link Telegram e le notifiche ai clienti sono
spente.

Quando il cliente è iscritto e ha detto sì, il riquadro diventa **«✅ Notifiche Telegram attive»** con due pulsanti:

- «⚙️ Modifica preferenze», che crea un link nuovo (per esempio per iscrivere un altro telefono);
- «Disattiva», che chiede conferma e spegne le notifiche Telegram di quella riparazione per tutte le chat iscritte.

### Il bot e l'iscrizione

Quando il cliente tocca «Avvia», il bot risponde «👋 Sei stato collegato alla tua riparazione presso <negozio>» e
chiede, con due pulsanti, **«✅ Sì, notifiche sulla riparazione»** o **«🔕 No grazie»**.

Solo il «sì» accende le notifiche: il bot risponde «✅ Notifiche attive. Ti avviserò quando ci sono aggiornamenti.» e il
riquadro della pagina passa a «Notifiche Telegram attive». Con «No grazie» il bot risponde «🔕 Notifiche disattivate
per questa riparazione.».

Un link già usato, scaduto o di una riparazione chiusa riceve «❌ Link di collegamento non valido o scaduto. Rigenera un
nuovo link.».

Un nuovo «Avvia» dalla pagina rimette la scelta a «no», finché il cliente non tocca di nuovo «sì».

Il cliente può scrivere al bot due comandi:

- **/stop** (o **/disattiva**): il bot spegne tutte le sue notifiche e risponde «🔕 Notifiche disattivate per N
  iscrizione/i. Grazie!»;
- **/privacy**: il bot manda il link dell'informativa privacy del negozio. Serve l'indirizzo pubblico: senza, il bot
  dà la risposta fissa.

A qualunque altra cosa il bot risponde «Questo è il bot di <negozio>. Per le notifiche apri il link della tua
riparazione.», al massimo **una volta ogni 10 minuti** per chat. La pagina dei provider conta queste chat («Risposte
fisse date a chat sconosciute»).

Il bot non risponde ai gruppi, ai canali Telegram, agli altri bot né alla chat del negozio.

Il bot legge i messaggi solo con «Invio Telegram» e «Notifiche Telegram ai clienti» accesi tutti e due e il bot
configurato. Con uno dei due spento il bot non legge e non risponde a nessuno; riacceso, riprende da solo entro
**30 secondi**, senza riavviare GestRip.

### La notifica dopo un cambio di stato

Quando cambi lo stato di una busta dalla scheda o dalla lista (il menu dello stato, «✓ Pronta», «✓ Consegnata») e il
cliente è iscritto con il «sì», compare il riquadro **«📲 Notifica Telegram al cliente»**. Il riquadro mostra il testo
come lo leggerà il cliente e il pulsante che il cliente troverà sotto il messaggio, «📂 Apri scheda riparazione», che
apre la sua pagina.

Il testo non si cambia nel riquadro: si cambia in Impostazioni → «Messaggi WhatsApp», nel testo «Cambio stato
riparazione».

- **«Invia»** mette la notifica in coda e la pagina dice «📲 Notifica Telegram accodata per il cliente».
- **«Annulla»**, Esc, un tocco fuori dal riquadro o ricaricare la pagina non mandano niente.

Un riquadro lasciato aperto vale **un'ora**; dopo, «Invia» dice «Notifica Telegram non inviata: il popup non è più
valido.».

Dopo «✓ Pronta», con un cliente iscritto, prima rispondi al riquadro e poi GestRip apre il prezzo finale.

La notifica di «Consegnata» arriva al cliente anche se la consegna spegne le sue notifiche.

I cambi di stato fatti dal riquadro del QR, dai lotti o dall'import non aprono il riquadro e non mandano notifiche.

Se intanto la busta cambia ancora stato (anche dal QR), «Invia» dice «Notifica Telegram non inviata: superata da un
cambio di stato successivo della busta.» e non manda niente: vale il riquadro del cambio nuovo. Allo stesso modo la
notifica non parte se nel frattempo le notifiche ai clienti sono state spente, se la busta è passata a un'oreficeria o
se il link della busta è stato revocato o rigenerato; la pagina dice il motivo.

### La notifica di un messaggio del negozio

Quando rispondi nella conversazione a un cliente iscritto, la notifica «Nuovo messaggio dal negozio» parte da sola,
senza riquadro e senza aprire WhatsApp (sopra, «La conversazione»). Il messaggio arriva al cliente tagliato a **400
caratteri**; il testo intero è sulla sua pagina.

Se un testo Telegram salvato non è valido, non parte niente e la pagina lo dice in cima: dopo un cambio di stato
«Notifica Telegram non preparata: il testo «Cambio stato riparazione» non è valido (…).», dopo una risposta «Notifica
Telegram non accodata: il testo «Nuovo messaggio dal negozio» non è valido (…).». Si corregge nei testi dei messaggi.
Dopo una risposta, in quel caso, si apre il riquadro dell'avviso WhatsApp come per un cliente non iscritto.

Le notifiche messe in coda si vedono in «📨 Invii registrati» della scheda come «Telegram cliente».

### Le risposte del cliente su Telegram

Il cliente che risponde con «Rispondi» a una notifica della riparazione (un cambio di stato o un messaggio del
negozio) scrive nella conversazione della busta, come dalla sua pagina. Il messaggio compare nella scheda, la busta
diventa «non letta», la chat del negozio riceve l'avviso e il bot risponde al cliente «✅ Messaggio inviato al
negozio.».

Valgono le regole della pagina, più una:

- al massimo **1000 caratteri**: oltre, «❌ Risposta troppo lunga (N/1000), accorcia.»;
- al massimo **10 messaggi all'ora** per busta, contati insieme a quelli della pagina: oltre, «⏳ Hai già inviato
  molti messaggi nell'ultima ora: riprova più tardi.»;
- al massimo **8 messaggi al minuto** dalla stessa chat: oltre, «⏳ Hai inviato troppi messaggi: attendi qualche minuto
  e riprova.».

Il bot accetta solo testo: una foto o un messaggio vocale ricevono «❌ Solo risposte di testo per ora.».

Una riparazione consegnata, annullata o chiusa risponde «Questa riparazione non riceve più messaggi.». Una passata a
un'oreficeria o nel cestino risponde «❌ Riparazione non trovata.».

Una notifica più vecchia di **90 giorni** non porta più alla busta: rispondendo, il cliente riceve la risposta fissa
del bot.

Il cliente che ha scritto /stop può ancora rispondere a una notifica. Dopo «Revoca link» o «Genera nuovo link» non può
più, finché non si iscrive di nuovo dalla pagina con il link nuovo.

### La pulizia delle iscrizioni

Ogni ora, anche con Telegram spento, GestRip cancella le iscrizioni spente da più di **90 giorni** e i link Telegram
scaduti, e toglie la chat dalle notifiche più vecchie di 90 giorni. Le righe in «📨 Invii registrati» restano.

Una busta riaperta o tolta dal cestino non riaccende le notifiche Telegram: il cliente si iscrive di nuovo.

## Telegram per il negozio

La **chat del negozio** è la chat (o il gruppo) Telegram scritta in Impostazioni → «Provider» come «Chat di
destinazione». Con l'invio Telegram acceso il bot ci scrive:

- **«🤝 Preventivo APPROVATO — busta 0045/26»**, con l'importo e «La busta è passata in lavorazione.», quando un
  cliente conferma un preventivo;
- **«🚫 Preventivo RIFIUTATO — busta 0045/26»**, con l'importo e il motivo (o «Nessun motivo indicato.»), quando un
  cliente rifiuta;
- **«💬 Messaggio dal cliente — busta 0045/26»** (o «dall'orefice»), con i primi 400 caratteri del messaggio e il link
  «Apri la scheda», quando un cliente o un'oreficeria scrive dalla pagina o da Telegram;
- i promemoria automatici (più sotto);
- il link per la password dimenticata del titolare (capitolo 14, [Amministrazione](14-amministrazione.md)).

Gli avvisi delle risposte ai preventivi e dei messaggi non dicono mai il nome del cliente; i promemoria «Buste in
ritardo» e «Briefing del mattino» sì: tienine conto se la chat del negozio è un gruppo.

Senza Telegram la risposta al preventivo e il messaggio del cliente valgono lo stesso: arrivano nella scheda e nella
campanella. Nel registro attività resta una riga che dice che l'avviso al negozio non è partito.

## I provider di invio

Il titolare configura i canali di invio in Impostazioni → **«Provider»**. La pagina si chiama «Provider di invio» e ha tre
riquadri: «Posta SMTP», «Telegram» e «Coda uscente».

GestRip manda i messaggi con gli account del negozio: nessun servizio centrale, nessun bot condiviso con altri negozi.

### La posta

Il riquadro **«Posta SMTP»** ha i dati del server di posta del negozio: «Server», «Porta», «Sicurezza» («STARTTLS
(consigliato)», «TLS diretto» o «Nessuna (relay locale, senza credenziali)»), «Utente», «Password», «Indirizzo
mittente» e «Nome mittente», con «Salva provider posta». In alto c'è «Configurato» o «Non configurato».

La password non si rivede mai. La casella vuota vuol dire «tieni quella salvata», come dice il suo segnaposto
«salvata — lascia vuoto per non cambiarla». Per toglierla spunta «Cancella le credenziali salvate (utente e
password)» e salva.

Gli errori compaiono sotto i campi, per esempio «Al massimo 65535.» per la porta, «serve una password per questo
utente» o «le credenziali non viaggiano su una connessione in chiaro».

**«Nessuna» vale solo per un server sullo stesso PC** (per esempio «localhost»). Con un server di posta esterno la
pagina non salva e sotto «Sicurezza» dice ««Nessuna» vale solo per un server su questo PC (localhost): per un server
esterno scegli STARTTLS o TLS diretto.»: senza cifratura le email viaggerebbero leggibili su internet.

Se i dati della posta arrivano dal programma di prima con «Nessuna» verso un server esterno, la pagina lo dice in
rosso: «Posta senza cifratura verso un server esterno: nessuna email parte. Quelle già in coda aspettano; quelle nuove non vengono create (come con l'invio spento) finché non scegli STARTTLS o TLS diretto (o un server su questo PC) e salvi.». Finché non si corregge, nessuna email parte, nemmeno la prova. Quelle già in coda aspettano e
partono dopo la correzione; quelle nuove (avvisi ai clienti, promemoria) **non vengono create** e non partiranno
nemmeno dopo, come quando l'invio è spento. Il riquadro dell'avviso email sulla pagina del cliente non compare.

**«✉ Invia messaggio di prova»** manda subito un'email di prova all'indirizzo del mittente stesso, mai a un cliente,
con l'oggetto «GestRip — prova del provider di posta». Parte **anche con l'invio delle email spento**: serve a
controllare i dati del server prima di accendere. La pagina dice «Messaggio di prova accettato da Posta SMTP: guarda se
è arrivato nella casella del mittente.» o, se non è partito, il codice dell'errore (per esempio «smtp:535»: utente o
password rifiutati). La prova non passa dalla coda uscente.

- Guarda il video: [configurazione della posta con email di prova](video/video-5-posta.mp4).

Sotto, **«Invio delle email»** dice «Spento» o «Acceso». Le email ai clienti partono solo con l'invio acceso.

- **«Accendi l'invio delle email»** funziona solo con la posta configurata e senza email ferme in coda (dal programma
  di prima o rimaste da uno spegnimento): quelle si guardano una per una con «Manda adesso» o «Scarta».
- **«Spegni l'invio delle email»** lo spegne: le email restano in coda e, per riaccendere, vanno guardate una per una.

Dopo l'import dal programma di prima l'invio è spento, anche se la posta era configurata.

Le **email rimaste in coda** si vedono una per una, con la busta («Busta 0045/26», o «Busta N. 45/26» per una busta
senza etichetta), il destinatario, l'oggetto, il
testo (con i link di conferma nascosti) e i tentativi. Ognuna ha:

- **«Manda adesso»**: un solo invio, subito; la pagina dice se il server l'ha presa o il codice dell'errore;
- **«Scarta»**: chiede «Scartare questa email? Non partirà più.».

Le email rimaste in coda non si mandano mai tutte insieme.

Se l'invio è acceso ma i dati del server non bastano più (per esempio il server cancellato), la pagina dice «L'invio
delle email è acceso ma Posta SMTP non è configurato: nessuna email parte…».

Se l'invio è acceso ma manca l'indirizzo pubblico, la pagina dice che il riquadro dell'avviso email sulla pagina del
cliente non compare e che l'email di pronta non parte, e cosa scrivere nel file di configurazione.

La password del server di posta non si vede mai, né sulle pagine né nei registri. Un errore dice solo il codice del
server, per esempio «smtp:535».

### Telegram

Il riquadro **«Telegram»** ha due campi e «Salva provider Telegram»; in alto c'è «Configurato» o «Non configurato».

- **«Token del bot»**: il codice che Telegram dà quando si crea il bot con BotFather, nella forma «numero:testo». Il
  token non si rivede mai: la casella vuota vuol dire «tieni quello salvato» («salvato — lascia vuoto per non
  cambiarlo»). Per toglierlo spunta «Cancella il token salvato».
- **«Chat di destinazione»**: il numero della chat o del gruppo del negozio, oppure «@nome».

Un token o una chat scritti male dicono «Formato non valido.».

Sotto la chat la pagina ricorda: «Usa un gruppo o una chat diversa da quella con cui provi il bot da cliente: i
messaggi da questa chat sono ignorati.».

La chat del negozio riceve anche il link della password dimenticata del titolare: se è un gruppo con dentro i
dipendenti, il link lo vedono anche loro (capitolo 14).

**«✈ Invia messaggio di prova»** chiede al bot il suo nome e, se il bot risponde, manda subito un messaggio di prova alla
chat del negozio, mai a un cliente, **anche con l'invio Telegram spento**. La pagina mostra «Bot: @nome» e dice
«Messaggio di prova accettato da Telegram: guarda se è arrivato nella chat del negozio.». Se il bot non risponde la
pagina dice «Il bot non risponde a getMe (…): niente è stato accodato.», per esempio con «telegram:http:401» quando il
token è sbagliato.

**«Notifiche Telegram ai clienti»** dice «Accese» o «Spente», con «Accendi» o «Spegni». Di partenza sono spente. Spente,
le notifiche ai clienti non partono, quelle già in coda falliscono e il bot non legge i messaggi.

Se il bot ha un problema a leggere i messaggi, qui compare l'errore con l'ora. Un **conflitto** (errore 409) vuol dire
che sullo stesso token c'è un webhook attivo o un altro programma che legge il bot, per esempio il programma di prima
ancora acceso. Il bot riprova da solo, sempre più di rado, fino a una volta ogni **5 minuti**. GestRip non toglie mai
il webhook da solo: lo deve togliere il titolare, o va spento l'altro programma.

**«Invio Telegram»** dice «Spento» o «Acceso». I messaggi Telegram, al negozio e ai clienti, partono solo con l'invio
acceso.

- **«Accendi l'invio Telegram»** funziona solo con il bot configurato e senza messaggi Telegram fermi in coda (dal
  programma di prima o rimasti da uno spegnimento): quelli si guardano uno per uno con «Manda adesso» o «Scarta», come
  le email.
- **«Spegni l'invio Telegram»** lo spegne: i messaggi restano in coda e, per riaccendere, vanno guardati uno per uno.

Dopo l'import l'invio Telegram è spento.

![Il riquadro «Telegram» della pagina «Provider di invio»](img/07-provider-telegram-desktop.png)

*Figura 7.5 — Il riquadro «Telegram» configurato: il token che non si rivede, la chat del negozio, «✈ Invia messaggio
di prova», il nome del bot, le notifiche ai clienti accese e l'invio acceso (bot e chat di prova).*

### La coda uscente

Il riquadro **«Coda uscente»**, con «↻ Aggiorna», mostra le email e i messaggi Telegram con il loro stato:

- «In coda»: aspetta di partire;
- «Accettato dal provider»: il server di posta o Telegram l'ha preso; non vuol dire che sia stato consegnato o letto;
- «Fallito»: non è partito, con l'ultimo errore.

Se un invio non riesce, GestRip lo riprova: al massimo **5 tentativi**, il secondo dopo 10 secondi, poi dopo 1 minuto,
5 minuti e 30 minuti. Dopo il quinto il messaggio è «Fallito».

Se Telegram chiede di rallentare (troppi messaggi), GestRip aspetta quanto chiesto prima di mandare gli altri. Un
messaggio che Telegram rifiuta (testo non valido, chat che non c'è) fallisce subito. Un cliente che ha bloccato il bot
non riceve più niente su quella chat.

## I promemoria automatici

I **promemoria** sono messaggi che GestRip manda da solo, una volta al giorno, al **negozio** e mai ai clienti: per
email all'indirizzo del mittente della posta e su Telegram alla chat del negozio, secondo i canali di invio accesi. Sono tre.

### «Buste in ritardo»

Per ogni busta la cui consegna prevista è passata, un messaggio per canale di invio con «🕒 Busta in ritardo», il numero, il
cliente, «Consegna prevista: 05/11/2026 (3gg fa)» e la descrizione (al massimo 200 caratteri).

Una busta si segnala **una volta sola**. Se cambi la data prevista, la busta si segnala di nuovo quando passa la data
nuova.

Non si segnalano le buste consegnate, annullate, chiuse (Compro Oro) o nel cestino.

«Giorni di ritardo» (di fabbrica **1**, da 1 a 365) dice dopo quanti giorni dalla data prevista una busta è in
ritardo.

La prima volta che il promemoria parte davvero, le buste in ritardo da **7 giorni o più** si mettono a tacere senza
messaggi, per non ricevere tutto lo storico insieme. Lo storico delle esecuzioni lo dice, per esempio «12 buste
storiche silenziate alla prima esecuzione.». Chi arriva dal programma di prima ha già fatto questo passo.

Di fabbrica è **acceso** e parte alle **09:00**.

### «Solleciti artigiano»

Un solo messaggio per canale di invio con le buste fuori bottega da troppo tempo, divise per artigiano. Comincia con
«🧰 Solleciti artigiano», poi «N buste fuori bottega da oltre N giorni.».

«Giorni fuori bottega» (di fabbrica **14**, almeno 1) è la stessa soglia della pagina «Solleciti pendenti».

Ogni busta compare una volta per ogni giro dall'artigiano: se resta fuori, non si ripete ogni giorno. Le buste nel
cestino non si nominano.

Il messaggio **non sollecita l'artigiano** e non conta come sollecito: per sollecitare l'artigiano e registrare il
sollecito si usa la pagina «⏰ Solleciti pendenti»; «🔧 Sollecita artigiano» della scheda manda un messaggio
all'artigiano ma non registra il sollecito ([Artigiani](08-artigiani.md)).

Di fabbrica è **acceso** e parte alle **10:00**.

### «Briefing del mattino»

Il briefing parte **solo su Telegram** (con la sola email non parte), una volta al giorno. Ha cinque parti:

- «✅ Pronte da avvisare»;
- «🪙 Compro oro da avvisare»;
- «⚠ In ritardo»;
- «📅 In scadenza 3gg», le buste che scadono nei prossimi 3 giorni;
- «🛠 Fuori bottega da ≥14gg», con i giorni di «Fuori bottega (0 = escludi)» (di fabbrica **14**; con 0 la parte non
  c'è).

Ogni parte elenca al massimo **20 buste**; se ce ne sono di più, il titolo lo dice («21+») e in fondo c'è «…e altre».

Il briefing non segna niente sulle buste: la stessa busta torna ogni mattina finché non cambia stato. Se non c'è niente
da dire, il messaggio dice «nulla all'orizzonte ☕».

Un briefing lungo arriva in più messaggi, al massimo **4000 caratteri** ciascuno; quelli dopo il primo possono avere
«(segue)» nel titolo.

Di fabbrica è **spento** e parte alle **08:00**.

### Quando partono

Ogni promemoria parte una volta al giorno, dall'ora scelta dal titolare (ora d'Italia) in poi. Se il PC è spento a
quell'ora, il promemoria parte appena il PC si riaccende, nello stesso giorno. Un giorno intero a PC spento non si
recupera.

I promemoria partono da soli solo nei **giorni di apertura**: di fabbrica da martedì a sabato. Un festivo che cade in
un giorno di apertura conta come giorno aperto. In un giorno chiuso i promemoria non partono e non lasciano righe; il
primo giorno aperto trovano da soli quello che era rimasto.

I promemoria partono solo se è acceso almeno un canale di invio, l'email o Telegram. Senza canali di invio non partono e non lasciano
righe.

Se un promemoria non riesce, GestRip ci riprova al minuto dopo, al massimo **3 volte al giorno**.

Se un messaggio non si può mettere in coda:

- per «Buste in ritardo» le altre buste partono lo stesso; quella rifiutata resta da segnalare e si segnala al giro
  dopo, e lo storico dice «Fallito» con il motivo;
- per «Solleciti artigiano» e per il briefing non parte niente di quel promemoria: lo storico dice «Fallito» con il
  motivo, e se ne riparla al giro dopo.

### La pagina «Promemoria»

Il titolare regola i promemoria in Impostazioni → **«Promemoria»**. La pagina si chiama «Promemoria e job» e in alto ha
il link «Solleciti», che porta alla pagina dei solleciti.

Per ogni promemoria la pagina mostra la frase che lo spiega, «Ultima esecuzione», la spunta «Attivo», «Ora
(Europe/Rome)» e la soglia in giorni.

Sotto, **«Giorni di apertura»** ha sette caselle, da «Lunedì» a «Domenica». Serve almeno un giorno: senza, la pagina
dice «Scegli almeno un giorno di apertura.».

**«Salva cadenze e soglie»** salva tutto e la pagina dice «Impostazioni salvate.». Se un campo non è valido, l'avviso è
sotto il campo e non si salva niente.

![La pagina «Promemoria e job»: i tre promemoria e i giorni di apertura](img/07-promemoria-desktop.png)

*Figura 7.6 — I tre promemoria, ognuno con la frase, «Ultima esecuzione», «Attivo», l'ora e la soglia, poi i giorni di
apertura e «Salva cadenze e soglie». Lo storico delle esecuzioni sta più sotto.*

**«▶ Esegui adesso»** fa partire subito un promemoria, anche in un giorno chiuso. La pagina dice «Job eseguito.» e
l'esito si legge nello storico. Il briefing ha il pulsante solo con Telegram attivo. Un promemoria spento, eseguito a
mano, risulta «Saltato» con «Job disattivato dal titolare.».

Un'esecuzione a mano non prende il posto di quella del giorno: il promemoria automatico parte lo stesso all'ora
scelta.

Senza email né Telegram la pagina dice «I promemoria partono solo con email o Telegram attivi: finché non ne accendi
uno in Provider non partono e non lasciano righe. Le impostazioni si salvano lo stesso.» e non mostra «▶ Esegui
adesso».

**«Storico delle esecuzioni»** mostra le ultime **20** esecuzioni. Ognuna ha il nome del promemoria, l'esito
(«Eseguito», «Saltato» o «Fallito»), quando, come è partita («Automatico» o «A mano»), quante buste e quanti messaggi,
e il dettaglio.

Se un promemoria si interrompe a metà (per esempio per un guasto del database), la riga dice «Il job si è
interrotto…» e il giro dopo riprova.
