# Scheda della busta

La **scheda della busta** è la pagina con tutto quello che riguarda una busta: i dati, lo stato, le foto, i
messaggi, le stampe e la firma di consegna. Da qui si cambia lo stato della busta, si modificano i suoi dati e la si
riapre quando è chiusa.

Questo capitolo spiega i dati, gli stati e la modifica. Le altre parti della scheda hanno il loro capitolo, indicato
nella sezione «Gli altri riquadri della scheda».

**Chi può fare cosa.** Titolare e dipendente fanno tutto quello che c'è in questo capitolo, compresi il cambio di
stato, la modifica e la riapertura. Nella scheda solo il titolare ha:

- «↺ Rifai firma» (capitolo 5, [Firma di consegna](05-firma-di-consegna.md));
- il menu «⋯» del link del cliente, con «Revoca link» e «Genera nuovo link» (capitolo 7, [Messaggi](07-messaggi.md));
- «🎙️ Escludi dalla raccolta dettati» (capitolo 10, [Dettato AI e stima dei
  tempi](10-dettato-ai-e-stima-dei-tempi.md)).

Gli esempi sono fatti con dati inventati: nomi, numeri e telefoni non sono di clienti veri.

## Aprire la scheda

La scheda si apre toccando una busta nella lista o nella galleria, cercandola nel campo di ricerca, leggendo la sua
etichetta e scegliendo «👁 Consultazione» (capitolo 6, [La lista, la ricerca e il QR](06-ricerca-e-qr.md)), o dalla
campanella 🔔 (capitolo 7).

«← Indietro» in cima alla scheda torna alla lista da cui sei partito, con i suoi filtri.

Se la busta non c'è, o è nel cestino, GestRip torna alla lista con «Riparazione non trovata.». Una busta nel cestino si
riapre solo dopo averla ripristinata (capitolo 12, [Cestino e conservazione delle
foto](12-cestino-e-conservazione-delle-foto.md)).

## Il titolo e il numero

Il titolo della scheda è il numero dell'etichetta QR: **«Busta #0045/26»**, con accanto, piccolo, il numero interno
«N. 45/26».

Una busta senza etichetta ha come titolo il numero interno, **«Busta N. 45/26»**. Se è aperta, accanto c'è il segno
**«⚠ senza QR»**: l'etichetta si aggiunge dalla modifica (più sotto). Il segno c'è anche su una busta aperta con un QR
di un altro formato (capitolo 6, «Il numero delle buste»).

Una scheda Compro Oro ha accanto al titolo il segno **«🪙 Compro Oro»**.

Se l'etichetta della busta è anche su un'altra busta ancora aperta, sotto il titolo c'è «⚠ Un'altra busta ha la stessa
etichetta:» con il link all'altra busta, scritto con il nome del cliente, la data ricezione e lo stato, per esempio
«Mario Rossi · 02/03/2026 · In lavorazione». Con più buste dice «⚠ Altre 2 buste hanno la stessa etichetta:» e un link
per ognuna. Succede quando una busta di carta è stata riusata prima di chiudere quella di prima (capitolo 1, [Nuova
busta](01-nuova-busta.md), «Un'etichetta già usata»).

![Il titolo della scheda con l'avviso «Un'altra busta ha la stessa etichetta»](img/02-scheda-gemelle-desktop.png)

*Figura 2.1 — Il titolo «Busta #0046/26» con il numero interno piccolo accanto e, sotto, l'avviso dell'altra busta
aperta con la stessa etichetta: nome del cliente, data ricezione e stato.*

Se l'etichetta è stata usata anche da buste ormai chiuse, sotto il titolo c'è il link **«storico di questa
etichetta»**: apre la lista con tutte le buste che hanno avuto quell'etichetta, anche consegnate.

## I dati della busta

Il riquadro «Dati riparazione» mostra, nell'ordine:

- **«Data ricezione»**: il giorno in cui il negozio ha ricevuto l'oggetto.
- **«Cliente»**: il nome scritto sulla busta.
- **«Telefono»**: il numero a cui vanno i messaggi. Toccandolo, il telefono lo chiama. Se manca, la riga dice «—
  Nessun recapito per il cliente: nessun canale può partire.».
- **«Stato»**: lo stato della busta (più sotto, «Gli stati»).
- **«Oggetti e lavorazioni»**: la lavorazione scritta in «Nuova riparazione».
- **«Note (visibili al cliente)»** e **«Note interne»**: solo se ci sono.
- **«Artigiano»**: l'artigiano scelto, o «—».
- **«Preventivo»** e **«Prezzo finale»**: come sono stati scritti, o «-» se mancano.
- **«Oreficeria cliente»**: il nome dell'oreficeria, o «Diretta» con il nome del negozio.
- **«Consegna entro»**: la data di consegna, o «-», con il pulsante «Togli data» quando c'è.
- **«Stima tempi»**: solo per una riparazione in «In lavorazione», «Preventivo» o «In attesa materiali» (capitolo
  10, [Dettato AI e stima dei tempi](10-dettato-ai-e-stima-dei-tempi.md)).
- **«Pronta dal»** e **«Consegnata il»**: solo dopo che la busta è stata pronta o consegnata.
- **«Registrata il»**: il giorno e l'ora in cui la busta è stata salvata in GestRip, solo se è un giorno diverso dalla
  data ricezione.
- **«Codice QR busta»**: il codice dell'etichetta, per esempio «RIP-2026-0045», o «—» senza etichetta.

![La scheda di una busta appena salvata: titolo, «Dati riparazione», pulsanti e «Cambia stato»](img/02-scheda-dati-desktop.png)

*Figura 2.2 — La scheda di una busta inventata appena salvata: il titolo, il riquadro «Dati riparazione», «⏳ Metti in
attesa risposta cliente», i pulsanti delle azioni e, in fondo, «Cambia stato» con «Aggiorna stato».*

Le date sono scritte come giorno/mese/anno, per esempio «05/11/2026». Una consegna scritta a parole nel programma di
prima, per esempio «fine mese», resta scritta così.

Su una busta di un'oreficeria il «Telefono» è quello dell'oreficeria, con sotto «Oreficeria» e il suo nome, e c'è in
più la riga «Telefono cliente finale», con la frase «Solo anagrafica: su busta B2B si scrive all'oreficeria.» (capitolo
9, [Oreficerie](09-oreficerie.md)).

«Togli data», accanto a «Consegna entro», toglie la data di consegna senza aprire la modifica: la scheda dice «Data di
consegna tolta.». Se non riesce dice «Data non tolta. Nessuna modifica applicata.».

## Gli stati

Lo **stato** dice a che punto è la busta. Una riparazione e una scheda Compro Oro hanno stati diversi.

Gli stati di una **riparazione**, e dove può andare la busta da ognuno:

- **«In lavorazione»**, lo stato di partenza: può passare a «Preventivo», «Pronta», «In attesa materiali» o
  «Annullata».
- **«Preventivo»**: può passare a «In lavorazione» o «Annullata».
- **«In attesa materiali»**: può passare a «In lavorazione», «Preventivo», «Pronta» o «Annullata».
- **«Pronta»**: può passare a «In lavorazione», «Consegnata» o «Annullata».
- **«Consegnata»** e **«Annullata»**: la busta è chiusa e non passa a nessun altro stato.

Gli stati di una **scheda Compro Oro**:

- **«In valutazione»**, lo stato di partenza: può passare a «Valutata» o «Annullata».
- **«Valutata»**: può passare a «In valutazione», «Perfezionata» o «Annullata».
- **«Perfezionata»**: può passare a «Chiusa» o «Annullata».
- **«Chiusa»** e **«Annullata»**: la busta è chiusa e non passa a nessun altro stato.

Una busta in «Consegnata», «Annullata» o «Chiusa» è una **busta chiusa**; in ogni altro stato è una **busta aperta**.
Una busta chiusa torna al lavoro solo con la riapertura (più sotto). Fa eccezione una busta annullata dopo il rifiuto
del preventivo: con «Revoca» nel riquadro «🤝 Preventivo» torna in «Preventivo» (capitolo 7, [Messaggi](07-messaggi.md)).

Da «Preventivo» una riparazione non passa direttamente a «Pronta»: prima torna «In lavorazione».

### Cambiare lo stato

In fondo al riquadro dei dati c'è **«Cambia stato»**: il menu offre solo gli stati in cui la busta può passare da
quello di adesso. Scegli lo stato e tocca **«Aggiorna stato»**: la scheda dice «Stato aggiornato.».

Su una busta chiusa «Cambia stato» non c'è: al suo posto c'è «Riapri la busta».

Se nel frattempo qualcuno ha già cambiato lo stato della busta e il passaggio non è più consentito, la scheda dice
«Transizione non consentita.» e la busta resta com'è. Ricarica la scheda e scegli di nuovo.

Scegliere lo stato che la busta ha già non cambia niente e non dà messaggi.

Lo stato si cambia anche dalla lista, con «✓ Pronta», «✓ Consegnata» e il menu di ogni busta, e dal riquadro che si apre
leggendo l'etichetta (capitolo 6, [La lista, la ricerca e il QR](06-ricerca-e-qr.md)). Cambia da solo anche quando il
cliente conferma il preventivo dalla sua pagina (capitolo 7) e con il rientro dall'artigiano con «Fatto» (capitolo 8,
[Artigiani](08-artigiani.md)).

### Cosa succede da solo con il cambio di stato

- La prima volta che la busta passa a «Pronta», GestRip scrive la data di oggi in «Pronta dal». Se la busta torna
  pronta una seconda volta, la data resta quella della prima.
- La prima volta che la busta passa a «Consegnata», GestRip scrive la data di oggi in «Consegnata il». Allo stesso modo,
  una seconda consegna non la cambia.
- Il passaggio a «Pronta» manda da solo l'email di pronta, se il cliente l'ha chiesta dalla sua pagina. L'email parte
  una volta sola per busta: se la busta torna pronta una seconda volta, non riparte (capitolo 7, «L'email «pronta per
  il ritiro»»).
- Dopo il cambio, se il cliente è iscritto alle notifiche Telegram, la scheda propone di mandargli la notizia
  (capitolo 7, «La notifica dopo un cambio di stato»).
- La consegna dell'ultima busta da ritirare di un lotto chiude il lotto (capitolo 9, [Oreficerie](09-oreficerie.md)).

Il cambio di stato **non** manda da solo il messaggio WhatsApp: l'avviso di ritiro si manda con «📲 Avvisa cliente»
(capitolo 7).

La consegna con la firma del cliente si fa con «✍️ Consegna con firma», nel riquadro «Firma di consegna» (capitolo 5,
[Firma di consegna](05-firma-di-consegna.md)). «Cambia stato» porta a «Consegnata» senza firma; la firma si può
aggiungere dopo.

### Riaprire una busta chiusa

Su una busta chiusa, al posto di «Cambia stato» c'è il riquadro **«Riapri la busta»**, per titolare e dipendente.

1. In «Riapri in stato» scegli lo stato in cui riaprirla: per una riparazione «In lavorazione», «Preventivo», «Pronta»
   o «In attesa materiali»; per una scheda Compro Oro «In valutazione», «Valutata» o «Perfezionata».
2. In «Motivo» scrivi perché la riapri. Il motivo è obbligatorio, al massimo **255 caratteri**.
3. Tocca **«Riapri busta»**: il programma chiede «Riaprire questa busta chiusa? Il motivo resta nel registro.» e, con
   OK, la scheda dice «Busta riaperta.».

Il motivo non va sulla busta: resta nel registro attività, con chi ha riaperto.

![Il riquadro «Riapri la busta» di una busta consegnata](img/02-scheda-riapri-desktop.png)

*Figura 2.3 — Su una busta consegnata, al posto di «Cambia stato», il riquadro «Riapri la busta» con «Riapri in
stato», «Motivo» e «Riapri busta».*

Riaprire non tocca le date già registrate: «Pronta dal» e «Consegnata il» restano come sono, anche dopo una seconda
consegna.

Una busta riaperta in «Pronta» manda l'email di pronta, se il cliente l'ha chiesta e l'email non è già partita per
quella busta.

Se il motivo manca, sotto il campo compare «Motivo obbligatorio.»; se è troppo lungo, «Motivo troppo lungo: massimo 255
caratteri.». Se la riapertura non riesce per un altro motivo, la scheda dice «Riapertura non riuscita.».

## In attesa della risposta del cliente

A volte il lavoro si ferma perché serve una risposta del cliente, per esempio la scelta del colore di una pietra. Per
segnarlo, tocca **«⏳ Metti in attesa risposta cliente»**, scrivi il «Motivo» se vuoi (è facoltativo) e tocca **«⏳
Metti in attesa»**. La scheda dice «Busta messa in attesa risposta cliente.».

L'attesa non è uno stato: la busta resta nel suo stato, per esempio «In lavorazione», e in più ha l'attesa.

Una busta in attesa ha nella scheda il riquadro **«⏳ In attesa risposta cliente»**, con il giorno in cui è cominciata
l'attesa scritto come anno-mese-giorno (per esempio «dal 2026-11-05») e il motivo, se c'è. Nella lista le buste in
attesa si contano nel riquadro «In attesa» (capitolo 6).

![Il riquadro «In attesa risposta cliente» con il motivo e «Risposta arrivata»](img/02-scheda-attesa-desktop.png)

*Figura 2.4 — Il riquadro «⏳ In attesa risposta cliente» con il giorno di inizio, il motivo scritto e «✓ Risposta
arrivata».*

Quando il cliente ha risposto, tocca **«✓ Risposta arrivata»**: l'attesa si toglie e la scheda dice «Attesa
rimossa.».

## Modificare la busta

Il pulsante **«Modifica»**, sotto i dati, apre il modulo **«Modifica riparazione»** al posto del riquadro dei dati.
Le foto, la firma, il link, «🎙️ Escludi dalla raccolta dettati» (solo per il titolare) e «🗑 Sposta nel cestino»
restano sotto il modulo; i pulsanti delle stampe, dei messaggi e degli stati tornano dopo
il salvataggio.

I campi del modulo, nell'ordine:

- **«Nome cliente»** (obbligatorio) e **«Telefono»**;
- **«Data ricezione»** (obbligatoria);
- **«Oggetti e lavorazioni»** (obbligatorio);
- **«Note (visibili al cliente)»** e **«Note interne (non visibili)»**;
- **«Preventivo»** e **«Prezzo finale»**;
- **«Consegna entro»**, con «Togli data»;
- **«Giorni in più (stima tempi)»**, da 0 a 90 (capitolo 10);
- **«Etichetta (0045/26)»**, con «📷 Scansiona»;
- **«Oreficeria cliente»**, solo se in anagrafica c'è almeno un'oreficeria;
- **«Artigiano»**;
- la casella **«🪙 Scheda Compro Oro»**.

Sotto ci sono **«Salva modifiche»**, che salva, e **«Annulla»**, che torna alla scheda senza salvare. Su una busta
pronta con un numero di telefono c'è anche «📲 Salva e avverti cliente» (capitolo 7, [Messaggi](07-messaggi.md)).

![Il modulo «Modifica riparazione» con i campi della busta](img/02-scheda-modifica-desktop.png)

*Figura 2.5 — Il modulo «Modifica riparazione» aperto al posto dei dati, con i campi già compilati, «Salva modifiche»
e «Annulla».*

Quando il salvataggio riesce, la scheda dice «Riparazione aggiornata.».

### Il nome e il telefono

«Nome cliente» e «Telefono» sono quelli scritti **su questa busta**: cambiarli qui cambia solo la busta, non il cliente
salvato né le altre buste dello stesso cliente. Una busta nuova con lo stesso nome riprende il telefono salvato del
cliente, non quello scritto qui (capitolo 1, [Nuova busta](01-nuova-busta.md), «Il cliente»).

Il nome può essere lungo al massimo 160 caratteri e il telefono al massimo 40. Il programma toglie gli spazi all'inizio
e alla fine.

Su una busta di un'oreficeria il telefono del cliente finale è spento, con la frase «Busta conto terzi: si scrive solo
all'oreficeria, il telefono del cliente finale non si modifica.» (capitolo 9).

### Il preventivo e il prezzo finale

«Preventivo» e «Prezzo finale» si scrivono come si vuole: «120», «120,50», «400/500», «da definire». Il programma li
salva e li mostra così come sono scritti. Ognuno può essere lungo al massimo **255 caratteri** (il simbolo € e le lettere accentate contano per più di un carattere).

Il prezzo finale si scrive di solito quando il lavoro è fatto. «✓ Pronta» nella lista segna la busta pronta e apre
proprio questo modulo con il cursore nel «Prezzo finale» (capitolo 6).

### L'etichetta

Nella modifica si aggiunge o si cambia l'etichetta della busta, per esempio per una busta salvata senza QR. Il campo
funziona come in «Nuova riparazione»: si legge con «📷 Scansiona» o con la pistola, o si scrive a mano «45», «0045/26»
o il codice intero. «45» vuol dire l'etichetta 0045 dell'anno della «Data ricezione».

Se il testo somiglia a un'etichetta ma non ha una forma riconosciuta, il modulo avvisa una volta: «⚠ «45/2026» non è
un'etichetta riconosciuta: scrivila come 0045/26 o 45, oppure premi di nuovo «Salva modifiche» per salvarla così
com'è.».

Nella modifica GestRip non avvisa se l'etichetta è già su un'altra busta aperta: dopo il salvataggio lo dice la scheda,
sotto il titolo (sopra, «Il titolo e il numero»).

Svuotando il campo, la busta resta senza etichetta e, se è aperta, riprende il segno «⚠ senza QR».

### L'oreficeria

Cambiare l'«Oreficeria cliente» cambia a chi vanno i messaggi: passare da «— Diretta» a un'oreficeria, da
un'oreficeria a un'altra, o da un'oreficeria a «— Diretta».

Quando cambia, il link della busta si **revoca** da solo: chi aveva il link di prima (il cliente o l'altra oreficeria)
non apre più la pagina. Al prossimo invio nasce un link nuovo per chi segue la busta adesso (capitolo 7, «Il link del
cliente»). La conversazione sulla pagina pubblica riparte da quel momento: i messaggi di prima non si vedono più lì.

### Cambiare il tipo: riparazione o Compro Oro

La casella «🪙 Scheda Compro Oro» cambia il tipo della busta. Cambiando il tipo cambia anche lo stato, perché i due tipi
hanno stati diversi:

- una busta aperta passa allo stato di partenza del tipo nuovo: «In valutazione» per una scheda Compro Oro, «In
  lavorazione» per una riparazione. La scheda dice, per esempio, «Riparazione aggiornata. Tipo busta cambiato: stato
  riallineato a «In valutazione».»;
- una busta «Annullata» resta «Annullata»;
- una busta chiusa («Consegnata» o «Chiusa») non cambia tipo: il modulo dice «Per cambiare il tipo di una busta chiusa
  riaprila prima: riportarla al lavoro richiede un motivo.»;
- una riparazione che è dall'artigiano non diventa una scheda Compro Oro: il modulo dice «Impossibile marcare come
  compro oro: la busta è fuori bottega presso un artigiano. Registrare il rientro prima.».

Il tipo cambia solo se tocchi la casella. Se qualcuno ha cambiato il tipo da un'altra pagina mentre il tuo modulo era
aperto, salvando senza toccare la casella non lo rimetti com'era.

### Quando la modifica non si salva

Se qualcosa non va, il modulo resta aperto con tutto quello che avevi scritto e il messaggio sotto il campo o in cima:

- «Campo obbligatorio.» sotto «Nome cliente», «Data ricezione» o «Oggetti e lavorazioni»: il campo è vuoto.
- «Valore non valido.» sotto una data: non è una data vera.
- «Troppo lungo (massimo 160 caratteri).» sotto il nome, «Troppo lungo (massimo 40 caratteri).» sotto il telefono.
- «Importo troppo lungo: massimo 255 caratteri.» sotto il preventivo o il prezzo finale (il simbolo € e le lettere accentate contano per più di un carattere).
- «Giorni in più: da 0 a 90.» sotto «Giorni in più (stima tempi)».
- «Seleziona un artigiano valido.»: l'artigiano scelto non c'è più. Ricarica la scheda e scegli di nuovo.
- «Salvataggio non riuscito. Nessuna modifica applicata.»: l'oreficeria scelta non c'è più, o un guasto del
  programma. Niente è cambiato: ricarica la scheda e riprova.

## Il preventivo

Quando il lavoro va prima approvato dal cliente:

1. scrivi l'importo in «Preventivo», nella modifica;
2. porta la busta in «Preventivo» con «Cambia stato» (o con «💰 Preventivo» dal riquadro dell'etichetta, capitolo 6);
3. avvisa il cliente con «📲 Avvisa cliente»: GestRip propone il messaggio del preventivo (capitolo 7).

Il cliente risponde dalla sua pagina. Se conferma, la busta passa da sola in «In lavorazione». Se dice di non procedere,
lo stato **non** cambia: decide il negozio, per esempio con «Annullata».

Nella scheda la risposta si vede in due punti:

- accanto al «Preventivo» dei dati, «✅ ACCETTATO dal cliente il …» o «❌ RIFIUTATO dal cliente il …», con il giorno e
  l'ora;
- nel riquadro «🤝 Preventivo», con la storia delle risposte e il pulsante «Revoca».

![Il riquadro «Preventivo» con la conferma del cliente, «Revoca» e la storia](img/02-scheda-preventivo-desktop.png)

*Figura 2.6 — Il riquadro «🤝 Preventivo» di una busta con il preventivo confermato dal cliente: il giorno e l'ora,
«Revoca» e la storia delle risposte.*

Come risponde il cliente, il riquadro «🤝 Preventivo» e la revoca sono spiegati nel capitolo 7, [Messaggi](07-messaggi.md),
«Il preventivo».

## Gli altri riquadri della scheda

La scheda ha altre parti, ognuna spiegata nel suo capitolo.

- **Le stampe**: «⧉ Anteprima PDF», «Ricevuta PDF», «🖨 Etichetta busta», «📤 Scarica etichetta» e, se il titolare ha
  scelto una stampante, «🖨 Stampa etichetta» (capitolo 4, [Stampe ed etichette](04-stampe-ed-etichette.md)).
- **I messaggi**: «📲 Avvisa cliente» (o «📲 Avvisa oreficeria»), «👁 Anteprima cliente», la conversazione con «Invia
  🏪», «📨 Invii registrati», «🔔 Avviso di ritiro», «📧 Avviso email» e la riga «🔗 Link cliente …» in fondo
  (capitolo 7, [Messaggi](07-messaggi.md)).
- **Le foto**: il riquadro «Foto (N)» con «Fotocamera» e «Galleria» (capitolo 3, [Foto](03-foto.md)).
- **La firma di consegna**: il riquadro «Firma di consegna» (capitolo 5, [Firma di consegna](05-firma-di-consegna.md)).
- **La stima dei tempi** e **«🎙️ Escludi dalla raccolta dettati»** (capitolo 10, [Dettato AI e stima dei
  tempi](10-dettato-ai-e-stima-dei-tempi.md)).
- **L'artigiano**: il riquadro «🔧 Fuori bottega presso …» con «✓ Segna rientrata», le «📝 Note ultimo rientro da
  artigiano», i «🔁 Cicli dall'artigiano», i «⏰ Solleciti all'artigiano», «🔧 Sollecita artigiano» e il «🔧 Link per
  l'artigiano» (capitolo 8, [Artigiani](08-artigiani.md)).
- **Il cestino**: «🗑 Sposta nel cestino», in fondo alla scheda (capitolo 12, [Cestino e conservazione delle
  foto](12-cestino-e-conservazione-delle-foto.md)).

## La storia della busta

La scheda non ha una cronologia unica di tutto quello che è successo alla busta. Le date principali sono nei dati
(«Data ricezione», «Pronta dal», «Consegnata il», «Registrata il»), e alcune parti hanno la loro storia: le risposte
al preventivo nel riquadro «🤝 Preventivo», gli avvisi di ritiro nel riquadro «🔔 Avviso di ritiro», i messaggi in
«📨 Invii registrati», i giri dall'artigiano in «🔁 Cicli dall'artigiano».

Ogni apertura della scheda, modifica, cambio di stato, attesa e riapertura lascia una riga nel **registro attività**,
con chi l'ha fatta e quando. Il registro attività è una pagina del menu ☰ che vede solo il titolare.

## Senza JavaScript

Se il browser non esegue gli script della pagina (raro: un browser molto vecchio o con gli script spenti), la scheda
funziona lo stesso, ma:

- i pulsanti che chiedono conferma («Riapri busta», «🗑 Sposta nel cestino» e gli altri) eseguono subito, senza la
  domanda;
- nella modifica «📷 Scansiona» e «Togli data» non fanno niente: l'etichetta si scrive a mano (o con la pistola), la
  data si cancella a mano;
- «← Indietro» torna sempre alla lista completa, senza i filtri di prima.
