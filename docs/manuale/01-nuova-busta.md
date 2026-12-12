# Nuova busta

Questo capitolo spiega come si accetta un oggetto in negozio: si apre la pagina «Nuova riparazione», si
scrivono i dati del cliente e del lavoro, si attacca l'etichetta QR e si preme «Genera busta». Da lì nasce la
**busta**, con il suo numero, il suo link per il cliente e la sua scheda.

Titolare e dipendente fanno tutto quello che c'è in questo capitolo, allo stesso modo.

Gli esempi sono fatti con dati inventati: nomi, numeri e telefoni non sono di clienti veri.

- Guarda il video: [nuova busta](video/video-1-nuova-busta.mp4).

## Aprire «Nuova riparazione»

Nella lista delle riparazioni, sopra le buste, accanto al titolo «Riparazioni», c'è il pulsante **«+ Nuova»**: apre
la pagina «Nuova riparazione».

«← Indietro» in cima alla pagina torna alla lista da cui sei partito, con i suoi filtri (capitolo 6, [La lista, la
ricerca e il QR](06-ricerca-e-qr.md)). Niente si salva.

La pagina ha in alto il riquadro del **Dettato AI** e sotto il modulo da compilare.

- Se il titolare ha configurato il Dettato AI, in alto c'è «1 · Incolla il testo dettato» e il modulo, chiamato
  «Inserimento manuale senza AI», è chiuso: si apre toccandolo, o da solo dopo «✦ Estrai con AI».
- Se il Dettato AI non è configurato, in alto c'è il riquadro «🔒 Dettato AI» e il modulo, chiamato «Inserimento
  riparazione», è già aperto.

Il Dettato AI riempie i campi da un testo scritto o dettato, ma non salva niente: lo spiega il capitolo 10,
[Dettato AI e stima dei tempi](10-dettato-ai-e-stima-dei-tempi.md). Questo capitolo spiega il modulo, che si usa in
tutti e due i casi.

## I campi del modulo

Il modulo si chiama «Accetta riparazione». I campi, nell'ordine:

- **«Nome cliente»**: obbligatorio.
- **«Telefono»**: facoltativo.
- **«Oreficeria cliente»**: c'è solo se in anagrafica c'è almeno un'oreficeria.
- **«Artigiano»**: facoltativo; la prima voce è «— Nessuno —».
- **«Data ricezione»**: obbligatoria, già scritta con la data di oggi.
- **«Consegna prevista»**: facoltativa, con il pulsante «Togli data».
- **«Etichetta (0045/26)»**: con il pulsante «📷 Scansiona».
- **«Lavorazione»**: obbligatoria.
- **«Note visibili al cliente»** e **«Note interne (non visibili)»**: facoltative.
- **«Preventivo»**: facoltativo.
- **«🪙 Scheda Compro Oro»**: una casella da segnare solo per un oggetto da valutare per l'acquisto.
- **«Foto della busta (facoltative)»**, con «Fotocamera» e «Galleria».

In fondo c'è il pulsante **«Genera busta»**, che salva.

![Il modulo «Accetta riparazione» compilato, prima di «Genera busta»](img/01-nuova-modulo-desktop.png)

*Figura 1.1 — Il modulo «Accetta riparazione» compilato con una busta inventata, prima di premere «Genera busta». Con
il Dettato AI configurato il modulo si chiama «Inserimento manuale senza AI» e va aperto; in fondo ci sono le foto.*

### Il cliente

Scrivi il nome del cliente in «Nome cliente» e il suo numero in «Telefono». Il programma non suggerisce i nomi mentre
scrivi: il nome si scrive per intero.

Se nessun cliente ha quel nome, GestRip crea un cliente nuovo con il nome e il telefono scritti.

Se c'è già **un solo** cliente con quel nome, GestRip usa quello. Per il confronto non contano le maiuscole né gli
spazi all'inizio e alla fine: «mario rossi» è lo stesso cliente di «Mario Rossi». Sulla busta va il nome come è
salvato, «Mario Rossi».

Con un cliente già noto, un telefono scritto diverso da quello salvato **sostituisce** quello salvato. Un telefono
lasciato vuoto non cancella mai quello salvato: la busta prende il telefono salvato del cliente.

Se ci sono **più clienti** con lo stesso nome (omonimi), GestRip usa quello che ha lo stesso telefono scritto. Se
nessuno ha quel telefono, o il telefono è vuoto, crea un cliente nuovo.

Il telefono si salva come lo scrivi: il programma toglie solo gli spazi all'inizio e alla fine.

Il nome può essere lungo al massimo **160 caratteri** e il telefono al massimo **40 caratteri**.

Il telefono serve per avvisare il cliente su WhatsApp. Senza telefono la busta si salva lo stesso, ma la scheda non
ha «📲 Avvisa cliente» (capitolo 7, [Messaggi](07-messaggi.md)).

### L'oreficeria e l'artigiano

Il menu «Oreficeria cliente» dice per chi è il lavoro. La prima voce è «— Diretta» seguita dal nome del negozio: se
la lasci scelta, la busta è una **busta diretta**. Se scegli un'oreficeria, la busta è di quell'oreficeria e i
messaggi vanno all'oreficeria, non al cliente finale. L'anagrafica delle oreficerie e le loro buste sono nel capitolo
9, [Oreficerie](09-oreficerie.md).

Il menu «Artigiano» dice a quale artigiano andrà la busta. Si può lasciare su «— Nessuno —» e scegliere l'artigiano
dopo, nella modifica della busta (capitolo 2, [Scheda della busta](02-scheda-della-busta.md)).

### Le date

«Data ricezione» è il giorno in cui il negozio riceve l'oggetto. La pagina la propone con la data di oggi: cambiala
se l'oggetto è arrivato un altro giorno, per esempio se registri oggi una busta ricevuta ieri.

L'anno della «Data ricezione» conta: dà l'anno al numero della busta e a un'etichetta scritta a mano (più sotto).

«Consegna prevista» è il giorno entro cui la busta deve essere pronta per il cliente. Si può lasciare vuota. «Togli
data», accanto, svuota il campo.

### L'etichetta

Ogni busta di carta ha la sua **etichetta QR**, con il numero nella forma «0045/26». Il campo «Etichetta (0045/26)»
dice a GestRip quale etichetta hai attaccato.

Il modo più comodo è leggerla: tocca «📷 Scansiona» e inquadra l'etichetta, oppure leggila con il lettore a pistola.
Il codice letto va nel campo e niente si salva finché non premi «Genera busta». Come funzionano la fotocamera e la
pistola lo spiega il capitolo 6, [La lista, la ricerca e il QR](06-ricerca-e-qr.md), sezione «In «Nuova riparazione»
e nella modifica della busta».

Si può anche scrivere a mano:

- «45» vuol dire l'etichetta 0045 dell'anno della «Data ricezione»;
- «0045/25» vuol dire l'etichetta 0045 del 2025, per un'etichetta dell'anno prima;
- il codice intero, per esempio «RIP-2026-0045», vale com'è.

Le etichette QR si stampano a fogli, già numerate: lo spiega il capitolo 4, [Stampe ed
etichette](04-stampe-ed-etichette.md).

### La lavorazione, le note e il preventivo

In «Lavorazione» scrivi l'oggetto e il lavoro da fare, per esempio «Anello oro giallo, ridimensionare taglia 14». È
il testo che il cliente legge sulla sua pagina e che va sulla ricevuta.

«Note visibili al cliente» sono note che il cliente legge sulla sua pagina, nella parte «Nota del laboratorio».

«Note interne (non visibili)» sono note solo per il negozio: il cliente non le vede mai, né sulla sua pagina né
sulla ricevuta.

In «Preventivo» scrivi il prezzo proposto, come vuoi: «120», «120,50», «400/500», «da definire». Il programma lo
salva così come lo scrivi e lo mostra uguale. Il testo può essere lungo al massimo **255 caratteri** (il simbolo € e le lettere accentate contano per più di un carattere).

Il prezzo finale non si scrive qui: si scrive nella scheda, quando il lavoro è fatto (capitolo 2).

### La scheda Compro Oro

Segna «🪙 Scheda Compro Oro» solo per un oggetto da valutare per l'acquisto. La busta diventa una **scheda Compro
Oro**: parte nello stato «In valutazione» invece di «In lavorazione», e ha i suoi stati (capitolo 2, «Gli stati»).

Se la casella resta vuota, la busta è una riparazione e parte nello stato «In lavorazione».

### Le foto

In fondo al modulo si possono scattare o scegliere le foto dell'oggetto, prima di premere «Genera busta». Le foto
salgono da sole dopo il salvataggio. Le regole (al massimo 4 foto per pulsante, i formati, la grandezza) sono nel
capitolo 3, [Foto](03-foto.md).

## «Genera busta»

«Genera busta» controlla il modulo e salva la busta. Prima di salvare può fermarsi **una volta** con un avviso: il
modulo resta com'era, con tutto quello che hai scritto, e l'avviso dice cosa fare. Gli avvisi possono essere più d'uno:
arrivano uno a ogni pressione, in quest'ordine. Gli errori dei campi (più sotto, «Quando la busta non si salva»)
arrivano dopo «Manca l'etichetta» e prima degli altri avvisi.

Toccare «Genera busta» due volte di seguito, per esempio con un doppio tocco, crea **una busta sola**: dopo il primo
tocco il pulsante si spegne.

### Manca l'etichetta

Se il campo «Etichetta (0045/26)» è vuoto, la pagina non salva e sotto il campo dice: «⚠ Manca il codice QR della
busta: scansionalo, oppure premi di nuovo «Genera busta» per salvarla senza.». Il pulsante diventa **«Genera busta
senza QR»**.

- Se leggi o scrivi l'etichetta e premi il pulsante, la busta si salva con l'etichetta.
- Se premi il pulsante con il campo ancora vuoto, la busta si salva senza etichetta.

Questo avviso arriva prima di tutti i controlli dei campi: per esempio, un nome vuoto si segnala solo alla pressione
successiva.

![L'avviso «Manca il codice QR della busta» e il pulsante «Genera busta senza QR»](img/01-nuova-senza-etichetta-desktop.png)

*Figura 1.2 — «Genera busta» con l'etichetta vuota: l'avviso sotto il campo e, in fondo, il pulsante diventato «Genera
busta senza QR». La busta non è ancora salvata.*

Una busta salvata senza etichetta ha solo il suo numero interno, per esempio «N. 45/26», e porta il segno **«⚠ senza
QR»** finché è aperta. L'etichetta si aggiunge dopo, dalla modifica della busta (capitolo 2).

### Un'etichetta scritta male

Se il testo del campo somiglia a un'etichetta ma non ha una forma riconosciuta, per esempio «45/2026» o «0045-26», la
pagina dice: «⚠ «45/2026» non è un'etichetta riconosciuta: scrivila come 0045/26 o 45, oppure premi di nuovo «Genera
busta» per salvarla così com'è.».

Correggendo il testo, la busta si salva con l'etichetta giusta. Premendo di nuovo senza cambiarlo, il testo si salva
com'è.

### Un'etichetta già usata

Può capitare di riusare una busta di carta, con la sua etichetta, dopo che il cliente di prima ha ritirato il suo
oggetto. È normale: la busta vecchia è chiusa e GestRip non dice niente.

Se invece l'etichetta è già su una busta **ancora aperta**, la pagina dice, per esempio: «⚠ Etichetta già usata dalla
busta aperta di Mario Rossi (0045/26): controlla l'etichetta, oppure premi di nuovo «Genera busta» per salvarla lo
stesso.». Con più buste aperte dice «dalle buste aperte di …» con tutti i nomi.

- Se l'etichetta era sbagliata, correggila e premi «Genera busta».
- Se è proprio quella, premi di nuovo «Genera busta»: la busta si salva lo stesso, con la stessa etichetta.

Nella scheda delle due buste compare poi l'avviso dell'etichetta in comune (capitolo 2, «Il titolo e il numero»).

![L'avviso «Etichetta già usata dalla busta aperta di …»](img/01-nuova-etichetta-usata-desktop.png)

*Figura 1.3 — L'etichetta scritta è già su una busta ancora aperta: l'avviso con il nome del cliente e il numero.
Premendo di nuovo «Genera busta» la busta si salva lo stesso.*

### Una busta senza foto

Se non hai scelto nessuna foto, la pagina chiede, in cima al riquadro «Accetta riparazione»: «Questa riparazione non ha
foto. Vuoi salvarla lo stesso?». La domanda arriva per ultima, dopo gli altri avvisi.

- **«Salva senza foto»** salva la busta.
- **«Aggiungi foto»** chiude la domanda e porta alla parte delle foto: scegli le foto e premi di nuovo «Genera busta».

![La domanda «Questa riparazione non ha foto. Vuoi salvarla lo stesso?»](img/01-nuova-senza-foto-desktop.png)

*Figura 1.4 — La domanda della busta senza foto, in cima al riquadro «Accetta riparazione», con «Aggiungi foto» e
«Salva senza foto».*

Le foto si possono aggiungere anche dopo, dalla scheda della busta (capitolo 3, [Foto](03-foto.md)).

La domanda c'è solo per una busta nuova: modificare una busta non chiede niente.

## Dopo il salvataggio

Quando la busta è salvata, GestRip torna alla lista delle riparazioni e in cima dice **«Busta 0045/26 salvata»**, con
il numero dell'etichetta; per una busta senza etichetta, «Busta N. 45/26 salvata».

Sopra la lista compare anche il **link del cliente**, nel riquadro «Link cliente, mostrato una volta» (o «Link
dell'oreficeria, mostrato una volta» per una busta di un'oreficeria). È il link della pagina che il cliente apre per
seguire la riparazione: GestRip lo mostra **una volta sola**, subito dopo il salvataggio. Non serve copiarlo: GestRip lo
mette da solo nei messaggi al cliente. Il link vale 90 giorni; tutto il resto sul link è nel capitolo 7,
[Messaggi](07-messaggi.md).

![Il messaggio «Busta 0145/26 salvata» e il riquadro «Link cliente, mostrato una volta»](img/01-nuova-salvata-desktop.png)

*Figura 1.5 — Subito dopo «Genera busta»: in cima «Busta 0145/26 salvata» e, sopra la lista, il link del cliente
mostrato una volta (l'indirizzo e il link della figura sono inventati).*

Se GestRip non ha l'indirizzo pubblico, il riquadro dice «Link cliente non mostrato:» con quello che manca e «Il link
della busta resta valido: dalla scheda se ne potrà generare uno nuovo.» (capitolo 7, «Senza indirizzo pubblico»).

Se avevi scelto delle foto, cominciano a salire sulla busta appena salvata e in basso compare la barretta della coda.
Intanto puoi già accettare la busta dopo (capitolo 3, [Foto](03-foto.md)).

Di solito, dopo il salvataggio:

- si stampano la ricevuta per il cliente e, se serve, l'etichetta della busta, dalla scheda (capitolo 4, [Stampe ed
  etichette](04-stampe-ed-etichette.md));
- si manda al cliente il primo messaggio con il link, da «📲 Avvisa cliente» della scheda (capitolo 7,
  [Messaggi](07-messaggi.md)).

La busta si ritrova nella lista e con la ricerca (capitolo 6). Toccandola si apre la sua scheda (capitolo 2,
[Scheda della busta](02-scheda-della-busta.md)).

## Il numero della busta

Ogni busta ha due numeri.

- Il **numero dell'etichetta QR**, per esempio «0045/26»: è quello che vedono tutti, personale e clienti, nella lista,
  nella scheda, sulle stampe e nei messaggi.
- Il **numero interno**, per esempio «45/26»: lo dà GestRip da solo, in ordine, ricominciando da 1 ogni anno. L'anno
  è quello della «Data ricezione». Al posto del numero dell'etichetta si vede, come «N. 45/26», solo sulle buste senza
  etichetta; nella scheda delle altre compare piccolo accanto al titolo.

Il numero interno non si sceglie e non si cambia: nella pagina non c'è un campo per scriverlo.

## Quando la busta non si salva

Se manca qualcosa, la pagina torna con tutto quello che avevi scritto e il messaggio dell'errore. La busta non è
salvata finché non correggi e premi di nuovo «Genera busta».

- «Inserisci il nome del cliente.», in cima alla pagina: «Nome cliente» è vuoto.
- «Controlla nome e telefono del cliente.», in cima alla pagina: il nome supera i 160 caratteri o il telefono i 40.
- «Campo obbligatorio.» sotto «Lavorazione»: la lavorazione è vuota.
- «Campo obbligatorio.» sotto «Data ricezione»: la data è vuota. «Valore non valido.»: la data non è una data vera.
- «Valore non valido.» sotto «Consegna prevista»: la data non è una data vera.
- «Importo troppo lungo: massimo 255 caratteri.» sotto «Preventivo»: il preventivo supera i 255 caratteri (il simbolo € e le lettere accentate contano per più di un carattere).
- «Seleziona un'oreficeria valida.» o «Seleziona un artigiano valido.», in cima alla pagina: l'oreficeria scelta non
  è più valida, o l'artigiano scelto non c'è più, per esempio perché qualcuno l'ha eliminato mentre la pagina era
  aperta.
  Ricarica la pagina e scegli di nuovo.
- «Non è stato possibile salvare la riparazione.»: un guasto del programma. Riprova; se succede ancora, avvisa chi ti
  segue il programma.

## Senza JavaScript

Se il browser non esegue gli script della pagina (raro: un browser molto vecchio o con gli script spenti), il modulo
funziona e salva lo stesso, ma:

- la parte delle foto non c'è: le foto si aggiungono dopo, dalla scheda;
- la domanda della busta senza foto ha solo «Salva senza foto» e dice «Le foto si aggiungono dalla scheda dopo il
  salvataggio.»;
- «📷 Scansiona» e «Togli data» non fanno niente: l'etichetta si scrive a mano (o con la pistola), la data si
  cancella a mano;
- «← Indietro» torna sempre alla lista completa, senza i filtri di prima;
- «Genera busta» non si spegne dopo il primo tocco, ma un doppio tocco crea lo stesso una busta sola: GestRip riconosce
  il secondo invio dello stesso modulo.
