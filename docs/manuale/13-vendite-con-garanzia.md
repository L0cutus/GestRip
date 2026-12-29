# Vendite con garanzia

Questo capitolo spiega le **vendite**: gli oggetti che il negozio vende fuori dal banco (eBay, Vinted, Etsy, Subito, il
sito o altro) e che partono con un **documento di cortesia** con la garanzia. Il documento è un foglio A4 da mettere nel
pacco: porta il numero della vendita, i dati del negozio e dell'acquirente, l'articolo con le foto, la garanzia e un
**codice QR** che apre la pagina della garanzia dell'acquirente. Il documento **non è fiscale**: la fattura o lo
scontrino restano quelli di sempre.

Il giro di una vendita è questo:

1. si scrive una **bozza**, con le foto dell'oggetto, e la si corregge quante volte serve;
2. si **emette**: la vendita prende il suo numero **V-AAAA-NNNN** (per esempio V-2026-0002) e il link della garanzia,
   che **si vede una volta sola e va copiato subito**;
3. si stampa il **documento di cortesia** e lo si mette nel pacco;
4. se serve, il titolare **corregge** la vendita (nasce una revisione nuova) o **revoca** il link di una revisione;
5. se l'oggetto torna indietro, la vendita si **chiude** (reso, rimborso, annullamento) e, se ci si è sbagliati, si
   **riapre**;
6. una vendita che non serve più va nel **cestino** e, passata la finestra, il titolare la può **eliminare per sempre**.

**Chi può fare cosa.**

- **Titolare e dipendente:** aprire il registro e le schede, scrivere e salvare una bozza, caricare e togliere le foto
  della bozza, emettere, stampare il documento di cortesia, chiudere una vendita con «Reso».
- **Solo il titolare:** eliminare una bozza, correggere una vendita emessa, chiudere con «Rimborso totale» o
  «Annullamento», riaprire una vendita chiusa, revocare un link, spostare una vendita nel cestino, ripristinarla ed
  eliminarla per sempre, leggere il registro attività.

Il dipendente non vede i pulsanti del titolare. Se un'azione riservata arriva lo stesso da un dipendente (per esempio
da una pagina rimasta aperta da quando aveva ancora il ruolo di titolare), il programma non fa niente e scrive
«Operazione riservata al titolare.».

Le schermate sono prese con dati inventati: il negozio, l'acquirente e il link della garanzia non sono veri.

## Il registro delle vendite

Dal menu ☰ **«Vendite»** si apre il **«Registro vendite»**. In alto ci sono «Nuova bozza» e i filtri; sotto i filtri
il numero delle vendite («12 vendite», «1 vendita») e poi una riga per vendita: il numero del documento (o «Bozza» se non è ancora emessa), la data di vendita,
lo stato, il prezzo, l'articolo, 👤 l'acquirente e 🏷 il canale.

![Il registro vendite con una bozza, una vendita chiusa e una emessa](img/13-registro-desktop.png)

*Figura 13.1 — Il registro vendite: «Nuova bozza», i filtri, il contatore e le righe, con la bozza in cima.*

- **Ordine:** prima le bozze, poi le altre (emesse e chiuse), dalla più recente per numero del documento. Le righe sono 30 per
  pagina, con «‹ Precedente», «Pagina 1 di 3» e «Successiva ›».
- **Ricerca:** il campo «Cerca cliente, articolo, matricola o documento» guarda il nome dell'acquirente, l'articolo, la
  matricola e il numero del documento, anche solo un pezzo (per esempio «2026-00»).
- **Filtri:** lo stato, il canale e «Vendute dal / al» (i due giorni sono compresi). Si preme **«Filtra»**. L'indirizzo
  della pagina tiene i filtri: la si può salvare fra i preferiti o mandare a un collega.
- Senza vendite la pagina dice «Nessuna vendita registrata.»; con un filtro che non trova niente «Nessuna vendita per
  questi filtri.».
- Le vendite nel cestino non compaiono nel registro.

## La scheda di una vendita

Si tocca una riga e la vendita si apre **sotto il registro**, sulla stessa pagina. Anche l'indirizzo della pagina diventa quello
della vendita, quindi si può salvare fra i preferiti o mandare a un collega.

Il riquadro della vendita mostra il numero del documento (o «Bozza non emessa»), lo stato con la data e il canale,
l'articolo, la matricola, il prezzo, «Garanzia: N mesi», l'acquirente con indirizzo, email, telefono e identificativo
fiscale, le note interne e, per una vendita chiusa, la data e il motivo della chiusura. Sotto ci sono le foto e, in
fondo alla pagina, l'elenco delle **revisioni** («Revisione 1 · data · articolo»).

«← Indietro» in cima riporta al registro con gli stessi filtri e la stessa pagina. Una vendita che non c'è più (o che
è nel cestino) non si apre: si torna al registro con «Vendita non trovata.».

## Una vendita nuova: la bozza

Sotto il registro c'è sempre il modulo **«Nuova vendita»**; «Nuova bozza» in alto apre la stessa pagina con
«← Indietro» in cima.

![Il modulo «Nuova vendita» compilato](img/13-bozza-desktop.png)

*Figura 13.2 — Il modulo «Nuova vendita» compilato, prima di premere «Salva bozza».*

- **Obbligatori:** la data di vendita (c'è già quella di oggi), il canale (eBay, Vinted, Etsy, Subito, Sito, Altro),
  l'articolo e il nome dell'acquirente.
- **Il nome dell'acquirente:** scrivi prima il nome e poi il cognome, perché sulla pagina della garanzia che
  l'acquirente apre con il QR compare il nome con l'iniziale del cognome (per esempio «Mario R.»). Se scrivi prima il
  cognome, sulla pagina si vede il cognome intero. Nella scheda, nel registro e sul documento di cortesia il nome resta
  intero, così come l'hai scritto.
- **La garanzia** è in mesi, da 0 a 120, ed è obbligatoria anche lei (vuota: «Campo obbligatorio.»): c'è già scritto
  24.
- **Il prezzo** si scrive in euro: «150», «150,50» o «150.50». Niente simbolo dell'euro e niente punti delle migliaia:
  altrimenti sotto il campo compare «Prezzo non valido: scrivi l'importo in euro, per esempio 150 oppure 150,50.». Il
  prezzo si può lasciare vuoto.
- Gli spazi all'inizio e alla fine dei testi si tolgono da soli.
- **Le note interne** restano nel negozio: non finiscono mai sul documento di cortesia.

Poi si preme **«Salva bozza»**. Se un campo è sbagliato la pagina resta con quello che hai scritto e il messaggio sotto
il campo: niente si salva. Quando è tutto a posto il programma dice **«Vendita salvata.»** e apre la bozza sotto il
registro. Una bozza si corregge e si risalva quante volte si vuole.

Una vendita arrivata dal **vecchio programma delle garanzie** (quello che il negozio usava per le vendite prima ancora
del programma di prima) con il prezzo scritto a parole (per esempio «120 circa») tiene quel testo finché non si cambia
il campo del prezzo; scrivendo un prezzo nuovo il testo vecchio sparisce.

**Eliminare una bozza (solo il titolare).** «Elimina bozza» chiede «Eliminare questa bozza?» e la cancella davvero: una
bozza non va nel cestino. Una vendita già emessa non si elimina così (vedi «Il cestino delle vendite»).

## Le foto della bozza

Le foto si aggiungono a una bozza **già salvata**. Sotto il modulo della bozza c'è il riquadro con **«Foto salvate: N /
6»**: si sceglie una foto e si preme **«Salva foto»**.

![Le foto di una bozza salvata](img/13-bozza-foto-desktop.png)

*Figura 13.3 — Una bozza salvata con due foto: ognuna ha sotto «Rimuovi foto N».*

![Il riquadro delle foto e i pulsanti della bozza, sul telefono](img/13-bozza-azioni-telefono.png)

*Figura 13.4 — Sul telefono, sotto il modulo della bozza: «Foto salvate: 2 / 6», «Salva foto», «Emetti dati salvati» e
«Elimina bozza» (quest'ultimo solo per il titolare).*

- Una foto per volta, al massimo **6**. Vanno bene JPEG, PNG e WebP, fino a **25 MiB**.
- La foto si salva come JPEG **senza i dati nascosti** del telefono (la posizione, il modello, la data): il programma
  dice «Foto salvata.» e la foto compare nella griglia.
- Un file che non è JPEG, PNG o WebP, una foto oltre 25 MiB o più file insieme non si caricano: niente si salva e sotto
  il campo compare solo il perché, «Formato non supportato.», «Foto oltre il limite di 25 MiB.» o «Una foto per volta.».
- Un'immagine rovinata, la settima foto o una bozza intanto emessa: il programma dice «Foto rifiutata: massimo sei
  immagini valide, solo su bozza salvata.». Se invece compare «Foto non elaborata adesso: riprova tra poco.» la foto non
  è sbagliata: basta riprovare.
- **«Rimuovi foto N»** chiede «Rimuovere la foto dalla bozza?». Il posto liberato si riusa: la foto dopo va lì.
- Dopo l'emissione la scheda mostra le foto **del documento emesso**: non si tolgono e non si aggiungono più.

Ogni volta che qualcuno del negozio apre una foto di una vendita, resta una riga nel registro attività.

## Emettere il documento

Quando la bozza è a posto si preme **«Emetti dati salvati»**. Il programma chiede «Emettere i dati salvati? Non saranno
modificabili.». Si emettono i dati **salvati**: se hai appena cambiato un campo, prima premi «Salva bozza».

Con l'emissione:

- la vendita prende il suo numero **V-AAAA-NNNN**. L'anno è quello della **data di vendita**, non quello di oggi: una
  vendita del 2025 emessa a gennaio del 2026 prende un numero del 2025. I numeri vanno in ordine e **non si riusano
  mai**, nemmeno quelli di una vendita eliminata;
- nasce la **Revisione 1** con i dati del negozio di quel momento e le foto della bozza, chiusa da un **sigillo**:
  un'impronta di tutti i suoi dati, che il programma ricontrolla e che dice che la revisione non è più stata toccata;
- la vendita diventa **«Emessa»**: i dati e le foto non si toccano più (le correzioni del titolare fanno una revisione
  nuova, più avanti).

### Il link si vede una volta sola: copialo subito

Dopo l'emissione la pagina dice **«Documento emesso. Conserva subito il link pubblico.»** e mostra il riquadro **«Link
mostrato una volta:»** con il link della garanzia per l'acquirente.

![Il riquadro «Link mostrato una volta:» subito dopo l'emissione](img/13-link-emesso-desktop.png)

*Figura 13.5 — Subito dopo l'emissione: il riquadro «Link mostrato una volta:» e la vendita «Emessa» con il suo numero.
Indirizzo e codice del link sono inventati.*

**Va copiato subito** e conservato (per esempio nel messaggio all'acquirente sul marketplace, o in un posto sicuro del
negozio). Ricaricando la pagina o aprendo un'altra vendita il riquadro sparisce, e il programma **non lo può più
ricostruire**: conserva solo un'impronta del link, non il link. Premere «indietro» nel browser non emette di nuovo e
non fa rivedere il link: tornando sulla scheda la pagina si ricarica e il riquadro non c'è più.

L'ultimo pezzo del link, dopo `/w/`, è il **token**: un codice di 43 caratteri fra lettere, cifre, «-» e «_». Serve per ristampare il
documento più avanti (sotto). Il token è la chiave della garanzia: chi lo ha apre la pagina della garanzia
dell'acquirente. Non va mandato a nessuno che non sia l'acquirente.

Se il link non è stato copiato, l'unica strada è una **correzione** del titolare, che crea una revisione nuova con un
link nuovo (più avanti).

### Se l'emissione non riesce

La bozza resta com'era e **nessun numero si perde**.

- «Configura prima il profilo negozio.»: mancano i dati del negozio (Impostazioni → «Negozio», solo il titolare). Si
  compilano e si riprova.
- «Documento non emesso: …», con il nome di una riga e di un file: al PC manca l'**indirizzo pubblico**, cioè
  l'indirizzo internet a cui l'acquirente apre la garanzia. Senza, il QR sarebbe sbagliato. Avvisa chi ti segue il
  programma.
- «Operazione non consentita.»: la vendita era già stata emessa (per esempio da un'altra scheda aperta) o c'è stato un
  guasto. Riapri la vendita dal registro e guarda il suo stato.

## Il documento di cortesia (PDF)

Sotto una vendita emessa (e anche sotto una chiusa) c'è il riquadro **«Documento PDF con QR»**, per titolare e
dipendente:

- **«Revisione da stampare»**: è già scelta la più recente;
- **«Token originale della revisione»**: il token di quella revisione;
- **«Scarica PDF»**: il documento si scarica come `cortesia-V-AAAA-NNNN.pdf` e si stampa come ogni altro PDF.

**Subito dopo l'emissione** (o dopo una correzione) il token è già scritto nel campo: basta premere «Scarica PDF». Come
il link, si vede una volta sola: ricaricando la pagina, o tornandoci con «indietro», il campo è vuoto.
**Più avanti**, per ristampare, si incolla nel campo il token conservato: l'ultimo pezzo del link, dopo `/w/`. Il
programma non rigenera mai un token.

![La scheda di una vendita emessa, ricaricata](img/13-scheda-emessa-desktop.png)

*Figura 13.6 — Una vendita emessa vista dal titolare, a pagina ricaricata: la chiusura, il documento PDF con il campo
del token vuoto e la revisione con «Revoca link».*

Se la revisione o il token non tornano (token sbagliato o di un'altra revisione, link revocato, vendita nel cestino) il
programma risponde solo «Documento non disponibile: verifica revisione e token originale.», senza dire quale delle cose
non va. Il token vale fino a **due anni dopo la fine della garanzia**: dopo, il documento non si ristampa più.

**Cosa c'è sul foglio.** In alto il nome del negozio con i suoi dati e, a destra, «DOCUMENTO DI CORTESIA / GARANZIA» con
il numero, la data di vendita e il canale. Sotto i riquadri VENDITORE e ACQUIRENTE, l'articolo con il prezzo, fino a 6
foto, la garanzia («24 mesi — valida fino al GG/MM/AAAA») con le condizioni, il QR della garanzia e la nota «NON valido
ai fini fiscali».

- Il foglio stampa sempre i dati **di quando la revisione è stata emessa**, anche se dopo cambia il profilo del negozio.
- Il foglio non dice mai se la vendita è chiusa o se la garanzia è ancora valida: quello lo dice la pagina che si apre
  con il QR (vedi «Cosa vede l'acquirente»).
- Una revisione vecchia, dopo una correzione, porta in fondo «Versione sostituita: il QR conserva questa versione
  originale.».
- Emoji e caratteri cinesi, giapponesi o coreani escono sul foglio come «�»: meglio scrivere articolo e nomi senza.
- Senza l'indirizzo pubblico il documento non si genera (come l'emissione), e nemmeno se una foto della revisione è
  rovinata («Documento non generato: una foto della revisione non si legge.»): avvisa chi ti segue il programma.

La pagina della garanzia che l'acquirente apre con il QR è spiegata più avanti, in «Cosa vede l'acquirente».

## Correggere una vendita emessa (solo il titolare)

Sotto una vendita emessa il titolare vede il modulo con i dati della vendita (senza le note interne) e il pulsante
**«Emetti correzione»**, che chiede «Emettere una nuova revisione immutabile?». Il dipendente non lo vede.

![Il modulo della correzione sotto una vendita emessa, con «Emetti correzione»](img/13-correzione-desktop.png)

*Figura 13.7 — Il modulo della correzione di una vendita emessa: gli stessi campi della bozza, senza le note interne,
e «Emetti correzione».*

La correzione **non cambia il documento già spedito**: crea una **revisione nuova** (Revisione 2, 3…) con lo stesso
numero V-AAAA-NNNN, le stesse foto e un **link nuovo**. Il link nuovo si vede una volta sola, come all'emissione, e va
copiato subito; anche qui il token è già scritto nel riquadro del PDF per stampare subito il foglio nuovo. Il QR già nel
pacco continua ad aprire la sua revisione, che diventa «sostituita», con il collegamento alla versione più recente
(vedi «Cosa vede l'acquirente»); se però il suo link era stato revocato, resta spento.

- La data di vendita si può cambiare solo **dentro lo stesso anno** del documento: altrimenti «Deve restare nell'anno del
  documento.» e niente cambia. Anche gli altri errori (mesi oltre 120, articolo vuoto, prezzo scritto male) fermano la
  correzione senza creare revisioni.
- Un prezzo arrivato come testo resta finché non si cambia il prezzo.
- Le note interne non fanno parte del documento: la correzione non le mostra e non le cambia.
- Senza indirizzo pubblico («Correzione non salvata: …») o senza profilo del negozio («Configura prima il profilo
  negozio.») niente cambia e i dati scritti restano nel modulo.

Una vendita chiusa non si corregge: prima si riapre.

## Revocare il link di una revisione (solo il titolare)

Se un QR è finito nel pacco sbagliato, o un link è arrivato a chi non doveva, il titolare può **spegnere il link di una
revisione**. Sotto ogni revisione con il link ancora attivo c'è il campo **«Motivo della revoca»** (obbligatorio, al
massimo 2000 caratteri) e il pulsante **«Revoca link»**, che chiede: «Revocare il link della revisione N? L'azione non si
annulla: il QR già stampato smetterà di aprire il documento.».

Sotto la revisione **corrente** (l'ultima), sopra il campo del motivo, c'è anche un avviso: «Questa è la versione più
recente del documento. Se revochi il suo link, smettono di funzionare anche il collegamento "versione aggiornata" che
l'acquirente vede aprendo i QR delle versioni precedenti, e il QR del vecchio programma delle garanzie, se la vendita
viene da lì. Tornano a funzionare quando emetti una correzione.».

![Le revisioni di una vendita: la Revisione 1 revocata e la Revisione 2 con l'avviso e «Revoca link»](img/13-revoca-desktop.png)

*Figura 13.8 — Le revisioni di una vendita corretta: la Revisione 1 con «Link revocato il …» e il motivo, la Revisione
2 (la più recente) con l'avviso, «Motivo della revoca» e «Revoca link».*

- Dopo: «Link revocato.» e, sotto la revisione, «Link revocato il GG/MM/AAAA hh:mm · motivo». Il QR di quella revisione
  mostra solo «Documento non disponibile»; le altre revisioni restano valide.
- La revoca **non si annulla**. Se serve un link nuovo, si emette una correzione.
- Se qualcun altro l'ha già revocato: «Link già revocato.». Senza motivo: «Scrivi il motivo della revoca (al massimo 2000
  caratteri).».
- Il dipendente vede la riga della revoca, ma non il pulsante.

## Chiudere una vendita: reso, rimborso, annullamento

Sotto una vendita emessa c'è il riquadro **«Chiudi vendita e disattiva garanzia»**: si sceglie l'**operazione**, la
**data** (c'è già quella di oggi) e il **motivo**, poi **«Conferma chiusura»**, che chiede «Confermare la chiusura?».

- Il dipendente può registrare solo un **«Reso»**. **«Rimborso totale»** e **«Annullamento»** sono del titolare.
- Data e motivo sono obbligatori, e la data non può essere prima della data di vendita: altrimenti «Chiusura non
  consentita: verifica data e motivo obbligatori.» e niente cambia.
- Riuscita: «Vendita salvata.». La scheda mostra lo stato («Reso», «Rimborsata» o «Annullata») e la riga «data: motivo».

![Una vendita chiusa con «Reso»](img/13-chiusa-desktop.png)

*Figura 13.9 — Una vendita chiusa con «Reso»: lo stato, la riga della chiusura e, per il titolare, «Riapri la
vendita».*

Chiudere una vendita **disattiva la garanzia** e la vendita non si corregge più. Il documento di cortesia si può
ancora ristampare con il suo token. Data e motivo della chiusura restano nel registro attività, anche dopo una
riapertura.

### Riaprire una vendita chiusa (solo il titolare)

Se una chiusura è stata registrata per sbaglio (per esempio un rimborso sulla vendita sbagliata), il titolare la
riapre: nel riquadro **«Riapri la vendita»** scrive il **motivo della riapertura** (obbligatorio: senza, «Scrivi il
motivo della riapertura.») e preme **«Riapri»**, che chiede «Riportare la vendita a emessa?». Il programma dice
«Vendita riaperta.» e la vendita torna «Emessa». La chiusura non si cancella: nel registro attività restano sia la
chiusura sia la riapertura.

## Il cestino delle vendite (solo il titolare)

Una vendita **emessa o chiusa** che non serve più (per esempio emessa per errore) si butta con **«🗑 Sposta nel
cestino»**, sulla sua scheda. Il pulsante c'è solo per il titolare e non sulle bozze (una bozza si elimina e basta). Il
programma chiede: «Spostare questa vendita nel cestino? Resta recuperabile. Finché resta nel cestino il QR del pacco non
apre la garanzia.». Se rispondi sì torni al registro con «Vendita spostata nel cestino.».

Da quel momento la vendita **sparisce** dal registro e dalla ricerca, la sua scheda non si apre, le sue foto e il suo
documento di cortesia non escono più, e **il QR del pacco non apre la garanzia**: l'acquirente vede solo «Documento
non disponibile». La vendita però non è cancellata: è tutta lì, nel cestino.

Nella pagina **«🗑 Cestino»** (menu ☰, capitolo 12) le vendite compaiono come **«Vendita»**, con il numero davanti
all'articolo (per esempio «V-2026-0002 · Anello in oro giallo con zaffiro»), il nome dell'acquirente, lo stato in
italiano, quando è stata buttata e i giorni che restano. I giorni sono gli stessi delle buste: i «Giorni di recupero» di
Impostazioni → «Cestino» (30 se non li cambi).

![La pagina «🗑 Cestino» con una vendita appena buttata](img/13-cestino-telefono.png)

*Figura 13.10 — La pagina «🗑 Cestino» sul telefono con una vendita appena buttata: «Vendita», il numero, lo stato, i
giorni che restano e «↩ Ripristina».*

**Ripristinare.** Solo il titolare vede **«↩ Ripristina»** accanto a una vendita (il dipendente vede la riga, ma non il
pulsante). La domanda è «Riportare questo elemento fra quelli attivi?»; se rispondi sì la pagina dice «Ripristinato.» e
la vendita torna com'era, nel registro, e i suoi QR tornano ad aprire la garanzia (non quelli con il link revocato o
scaduto, che restano spenti). Si può ripristinare anche dopo la finestra,
finché la vendita non è stata eliminata per sempre. Se il ripristino non riesce (per esempio perché un'altra persona
l'ha già ripristinata) la pagina lo dice in rosso: «Vendita non ripristinata.».

## Eliminare una vendita per sempre

Funziona come per le buste (capitolo 12, «Eliminare una busta per sempre»): quando la vendita ha la finestra scaduta
(«Finestra scaduta», zero giorni), il titolare vede **«Elimina definitivamente»**. La domanda è «Eliminare
definitivamente questo elemento? Un backup verificato è obbligatorio e l'operazione non può essere annullata. Il QR del
pacco non funzionerà mai più.». Se rispondi sì e tutto è in regola, la riga sparisce e la pagina dice «Eliminato
definitivamente.».

![Una vendita nel cestino con «Finestra scaduta» ed «Elimina definitivamente»](img/13-cestino-scaduta-telefono.png)

*Figura 13.11 — Una vendita nel cestino da più dei giorni della finestra: zero giorni, «Finestra scaduta», «↩ Ripristina»
ed «Elimina definitivamente».*

- Il programma **non elimina mai niente da solo**: è sempre un gesto del titolare.
- Serve un **backup verificato sulla chiavetta, fatto dopo** che la vendita è andata nel cestino (il backup della notte
  basta): se ti sbagli, la vendita è ancora dentro quel backup per circa 5 settimane, o di solito 3 o 4 mesi se è un
  backup di prima di un ritorno alla versione precedente (capitolo 12, «Per quanto resta nei backup una busta eliminata»).
- Si può eliminare anche una vendita con la garanzia ancora in corso, per esempio una vendita fatta per errore o su
  richiesta dell'acquirente per la sua privacy. Il suo numero V-AAAA-NNNN resta un **buco** nella numerazione e non
  viene mai riusato: il documento di cortesia non è fiscale, quindi il buco non crea problemi.

### Cosa va via e cosa resta

Con l'eliminazione vanno via la vendita, tutte le sue revisioni, le foto (della bozza e dei documenti), i sigilli e le
revoche. Il QR del pacco e ogni link della vendita **non funzioneranno mai più**, compreso il QR del vecchio programma
delle garanzie: mostrano solo «Documento non disponibile».

Restano:

- le righe del **registro attività** della vendita, compresa quella che dice che è stata eliminata, quando e con quale
  backup;
- il **numero** V-AAAA-NNNN, che non torna libero;
- per una vendita **arrivata dal vecchio programma delle garanzie**, i **documenti storici** di quel programma (i PDF
  che aveva fatto lui) e il **collegamento fra il vecchio numero della vendita e quello di GestRip**: restano com'erano,
  come nel programma di prima;
- i file usati anche da qualcos'altro: se ne vanno solo quando nessuno li usa più.

### Se l'eliminazione non riesce

La vendita resta sempre nel cestino, intera. La pagina dice perché, con gli stessi messaggi delle buste:

| La pagina dice… | Cosa vuol dire | Cosa fare |
|---|---|---|
| «La finestra non è ancora scaduta.» | Mancano ancora dei giorni. | Aspetta che la riga dica «Finestra scaduta». |
| «Serve un backup verificato dopo il cestinamento.» | Sulla chiavetta non c'è nessun backup verificato. | Controlla Impostazioni → «Backup» (capitolo 11) e riprova dopo il backup della notte. |
| «Il backup verificato precede il cestinamento.» | L'ultimo backup è di prima che la vendita andasse nel cestino. | Aspetta il backup della notte e riprova. |
| «Il backup non è verificabile.» | Il file dell'ultimo backup non c'è più o è cambiato, oppure l'orologio del PC non torna. | Rimetti la chiavetta e premi «Esegui adesso» nella pagina Backup; se continua, chiedi assistenza. |
| «È in corso un backup: riprova fra qualche minuto.» | Il backup sta leggendo i file proprio in quel momento. | Riprova fra qualche minuto. |
| «Eliminazione non riuscita: avvisa chi ti segue il programma.» | Un guasto: per esempio i dati di una vendita arrivata dal vecchio programma delle garanzie non tornano. | Avvisa chi ti segue il programma. |

## Cosa vede l'acquirente

L'acquirente inquadra il QR del documento di cortesia con il telefono (o apre il link che gli hai mandato) e vede la
pagina **«Certificato di garanzia»**. Non serve nessuna password: basta il QR. La pagina si apre solo da internet,
all'indirizzo pubblico del negozio.

![La pagina della garanzia valida, sul telefono](img/13-garanzia-valida-telefono.png)

*Figura 13.12 — La pagina della garanzia che si apre con il QR: la striscia verde, l'oggetto con il nome e l'iniziale del
cognome dell'acquirente, le foto, le condizioni e i contatti del negozio. Negozio, acquirente e oggetto sono inventati.*

Dall'alto in basso:

- il **nome del negozio**, «Certificato di garanzia» e la riga «Documento V-AAAA-NNNN · acquisto del GG/MM/AAAA»;
- la **striscia dello stato** (sotto);
- **«Oggetto»**: la descrizione, il «Riferimento» (la matricola, se c'è), l'acquirente e i mesi di garanzia.
  Dell'acquirente compare **il nome e l'iniziale del cognome** (per esempio «Mario R.»): la prima parola che hai scritto
  nel campo del nome resta intera, delle altre resta solo l'iniziale con il punto (le parole senza lettere, come un
  numero, non compaiono). Per le vendite portate dal vecchio programma delle garanzie compaiono **solo le iniziali**
  (per esempio «M. R.»), anche se poi le correggi;
- **«Foto»**: le foto del documento, in una griglia; toccandone una si apre grande in un'altra scheda del browser;
- **«Condizioni di garanzia»**;
- **«Per assistenza contatta il venditore»**: il nome del negozio, la ragione sociale con la partita IVA, l'indirizzo, il
  telefono (📞, si chiama toccandolo) e l'email (✉: quella delle vendite, se c'è, altrimenti quella del negozio). Le
  righe vuote non compaiono;
- in fondo, «Pagina di consultazione garanzia — non è un documento fiscale.».

La pagina mostra i dati **di quando la revisione è stata emessa**, come il foglio: se poi cambi il profilo del negozio,
il QR già spedito continua a mostrare i contatti di allora; una correzione li aggiorna solo nella versione nuova, che
dal vecchio QR si apre con «Consulta la versione corrente». Il prezzo,
l'indirizzo, l'email e il telefono dell'acquirente e le note interne **non ci sono mai**.

### La striscia: verde, gialla, rossa

La striscia dice lo stato della garanzia **di oggi**, anche quando la pagina è di una revisione vecchia:

| La striscia dice… | Colore | Quando |
|---|---|---|
| «✅ Garanzia valida fino al GG/MM/AAAA» | verde | La vendita è «Emessa» e la garanzia non è finita (il giorno scritto è ancora compreso). |
| «⏳ Garanzia terminata il GG/MM/AAAA» | gialla | La vendita è «Emessa» ma la garanzia è finita. |
| «❌ Vendita resa — garanzia non attiva» (o «rimborsata», «annullata») | rossa | La vendita è stata chiusa con «Reso», «Rimborso totale» o «Annullamento». |

Se il titolare **riapre** una vendita chiusa, la striscia torna verde (o gialla, se intanto la garanzia è finita).

![La striscia gialla di una garanzia finita](img/13-garanzia-terminata-telefono.png)

*Figura 13.13 — Una garanzia finita: la striscia gialla «⏳ Garanzia terminata il …».*

![La striscia rossa di una vendita resa](img/13-garanzia-chiusa-telefono.png)

*Figura 13.14 — Una vendita chiusa con «Reso»: la striscia rossa «❌ Vendita resa — garanzia non attiva».*

### Dopo una correzione: «Versione sostituita»

Il QR di una revisione vecchia continua ad aprire **la sua** revisione, con i dati di allora. Sotto la striscia compare
il riquadro **«Versione sostituita»**, con «Questo documento conserva i dati originali.» e il collegamento **«Consulta la
versione corrente»**, che apre la revisione più recente con i suoi dati, le sue foto e lo stato di oggi. Il QR della
revisione più recente non ha il riquadro.

![Una revisione sostituita, con il collegamento alla versione corrente](img/13-garanzia-sostituita-telefono.png)

*Figura 13.15 — Il QR della Revisione 1 dopo una correzione: «Versione sostituita» e «Consulta la versione corrente».*

Se il titolare **revoca il link della revisione più recente**, il collegamento «Consulta la versione corrente» sparisce
da tutti gli altri QR della vendita (che continuano ad aprire la loro revisione) e chi l'aveva salvato riceve «Documento
non disponibile». Con una correzione nuova il collegamento torna su tutti i QR non revocati né scaduti.

### Quando la pagina non si apre

In tutti questi casi l'acquirente vede una pagina bianca con la sola scritta **«Documento non disponibile»**, sempre
la stessa, senza dire il perché:

- il **link è stato revocato** dal titolare;
- il **link è scaduto**: vale fino a **due anni dopo la fine della garanzia** (per esempio, garanzia fino al 15/03/2028,
  link fino al 15/03/2030);
- la vendita è **nel cestino** (torna a funzionare con il ripristino) o è stata **eliminata per sempre** (non torna
  più);
- il link è sbagliato o incompleto.

Lo stesso vale per le foto e per «Consulta la versione corrente». Anche chi prova tanti link sbagliati di fila riceve
per un po' solo questa risposta. Se un acquirente ti dice che vede «Documento non disponibile», guarda la scheda della
vendita: se c'è una revoca, lì la vedi; se la vendita non si trova nel registro, guarda nel 🗑 Cestino; se la garanzia
è finita da più di due anni, il link è scaduto. Se il link è andato perso o è revocato, l'unica strada per dargliene
uno nuovo è una correzione.

![La risposta «Documento non disponibile»](img/13-garanzia-rifiuto-telefono.png)

*Figura 13.16 — Quello che vede l'acquirente con un link revocato, scaduto o di una vendita nel cestino.*

### I QR stampati prima di GestRip

- **I QR del programma di prima** (quelli con l'indirizzo «…/w/…», come i nuovi) funzionano come i QR di GestRip: le
  vendite, le revisioni, le revoche e le scadenze sono state portate così come erano.
- **I QR del vecchio programma delle garanzie** (quelli con l'indirizzo «…/g/…», sui fogli più vecchi) aprono la stessa
  pagina «Certificato di garanzia», ma sempre con **la revisione più recente** della vendita e lo stato di oggi: non
  compare mai «Versione sostituita». Le foto sono quelle della revisione più recente; i loro collegamenti valgono
  **circa un'ora** dall'apertura della pagina: dopo basta riaprire la pagina dal QR.
- Un vecchio QR «…/g/…» dà «Documento non disponibile» se la vendita è nel cestino o eliminata, se il link della
  revisione più recente è revocato (torna con una correzione), se è passata la scadenza scritta nel QR stesso dal
  vecchio programma, o se l'accesso era stato spento nel programma di prima.

![La pagina aperta da un QR del vecchio programma delle garanzie](img/13-garanzia-vecchio-qr-telefono.png)

*Figura 13.17 — Un QR del vecchio programma delle garanzie: la stessa pagina «Certificato di garanzia», con la revisione
più recente, senza «Versione sostituita» e con le sole iniziali dell'acquirente.*

### Nel registro attività

Ogni volta che qualcuno apre la pagina resta una riga nel registro attività, con l'indirizzo internet da cui è
arrivato; per non riempire il registro, la stessa revisione aperta dallo stesso indirizzo lascia **una riga ogni 15
minuti**, non una per apertura. Per le foto la riga c'è, ma senza l'indirizzo: una ogni 15 minuti per foto e
indirizzo. Un «Documento non disponibile» della pagina lascia invece la sua riga ogni volta (per le foto, al più una
ogni 15 minuti per indirizzo), tranne quando l'indirizzo è bloccato per troppi tentativi: allora c'è una sola riga
all'inizio del blocco. Il link e il token non finiscono mai nel
registro.

## Il registro attività

Ogni operazione sulle vendite resta nel **registro attività** (menu ☰ → «Registro attività», solo il titolare;
capitolo 12): quando, chi, quale azione, su quale vendita. Se la riga del registro non si riesce a scrivere,
l'operazione non si fa: niente cambia senza la sua riga. Il link e il token **non** finiscono mai nel registro.

Le azioni delle vendite nell'elenco «Azione»:

| Azione | Cosa è successo |
|---|---|
| `sale.draft_created` | È stata salvata una bozza nuova. |
| `sale.draft_updated` | È stata cambiata una bozza. |
| `sale.draft_deleted` | Il titolare ha eliminato una bozza. |
| `sale.photo_added` | È stata aggiunta una foto alla bozza. |
| `sale.photo_removed` | È stata tolta una foto dalla bozza. |
| `sale.staff_photo_viewed` | Qualcuno del negozio ha aperto una foto della vendita. |
| `sale.issued` | Una vendita è stata emessa (con il numero e la revisione). |
| `sale.revised` | Il titolare ha emesso una correzione. |
| `sale.pdf_generated` | È stato scaricato il documento di cortesia. |
| `sale.public_access_revoked` | Il titolare ha revocato il link di una revisione. |
| `sale.returned` | Vendita chiusa con «Reso». |
| `sale.refunded` | Vendita chiusa con «Rimborso totale». |
| `sale.annulled` | Vendita chiusa con «Annullamento». |
| `sale.reopened` | Il titolare ha riaperto una vendita chiusa (con il motivo). |
| `sale.trashed` | Una vendita è andata nel cestino. |
| `sale.restored` | Una vendita è stata ripristinata dal cestino. |
| `sale.purged` | Una vendita è stata eliminata per sempre (con l'impronta e l'ora del backup che lo ha permesso). |
| `sale.public_viewed` | Qualcuno ha aperto la pagina della garanzia con il QR o il link (una riga ogni 15 minuti per revisione e indirizzo). |
| `sale.public_access_denied` | Qualcuno ha aperto un link della garanzia che dà «Documento non disponibile». |
| `sale.public_photo_viewed` | Qualcuno ha aperto una foto dalla pagina della garanzia (una riga ogni 15 minuti). |
| `sale.public_photo_denied` | Una foto della pagina della garanzia ha dato «Documento non disponibile». |
| `sale.legacy_public_viewed` | Qualcuno ha aperto la garanzia con un QR del vecchio programma delle garanzie. |
| `sale.legacy_public_denied` | Un QR del vecchio programma delle garanzie ha dato «Documento non disponibile». |

## Da sapere

- **Il link si copia subito**, all'emissione e a ogni correzione: dopo non si rivede più.
- **Il token è la chiave della garanzia**: serve per ristampare e apre la pagina dell'acquirente. Si conserva come una
  password.
- **Una correzione non riscrive niente**: aggiunge una revisione. I QR già spediti continuano ad aprire la loro
  versione, con «Versione sostituita» e il collegamento alla più recente; un link revocato o scaduto resta spento.
- **Una revoca non si annulla**; un'eliminazione nemmeno. Una chiusura sì: il titolare la riapre.
- **Nel cestino il QR del pacco non apre la garanzia**; torna a funzionare con il ripristino, se il suo link non è
  revocato o scaduto.
- **Il link della garanzia dura due anni dopo la fine della garanzia**: dopo, la pagina dell'acquirente non si apre più.
- **I numeri V-AAAA-NNNN non si riusano mai**, nemmeno dopo un'emissione non riuscita o un'eliminazione.
