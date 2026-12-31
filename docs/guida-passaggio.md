# Guida del passaggio a GestRip Go, e del ritorno

Questa guida accompagna un negozio dal programma di prima (lo «standalone») a GestRip Go, chiamato qui «GestRip».
Spiega anche come tornare indietro. Vale per qualunque negozio: le parole in MAIUSCOLO sono segnaposto, da sostituire
con i valori della tabella in fondo.

> ## Da leggere prima di tutto
>
> **I comandi di questa guida non sono mai stati provati dal vivo, uno dopo l'altro, in un passaggio vero.** Sono stati confrontati con il programma.
> Prima della data si fa una prova intera su una macchina che non è quella del negozio. Se un passo non risponde come scritto, ci si ferma.
>
> **Da GestRip al programma di prima non si esporta niente.** Non esiste un comando che riporti indietro i dati.
>
> - **Prima di aprire al pubblico** si può tornare indietro senza perdere niente: i dati veri sono ancora tutti nel
>   programma di prima, che resta intatto.
> - **Una piccola eccezione:** da quando gli indirizzi pubblici portano a GestRip (passo 3.6), i clienti possono già
>   scrivere o rispondere dai loro link, anche a negozio chiuso. In quel caso c'è qualcosa da riportare a mano.
> - **Dopo l'apertura** tornare indietro vuol dire **riscrivere a mano** nel programma di prima tutto ciò che si è
>   scritto in GestRip: buste, clienti, cambi di stato, foto, firme, vendite, messaggi.
>
> **Serve una persona esperta.** Il database del programma di prima è cifrato, e GestRip **non ha un comando per
> decifrarlo**. Lo fa una persona che sa usare il programma di prima e Docker (passi 1.8 e 2.5). Se non ce l'hai, non
> cominciare.
>
> **Nei primi giorni stampa o annota ogni busta nuova e ogni modifica importante** (sezione 6).

**Proposte da confermare.** Questi tempi e questi ruoli sono consigli, non regole del programma. Il titolare li conferma
o li cambia prima di cominciare, e li scrive nella tabella in fondo.

| Che cosa | Proposta (da confermare) |
|---|---|
| Fino a quando si può tornare indietro | 7 giorni dall'apertura; poi si corregge andando avanti |
| Chi dice «si va» | il titolare, dopo i controlli della sezione 3 |
| Chi dice «si torna» | il titolare, con una decisione separata dalla prima |
| Quando si spegne del tutto il programma di prima | dopo 30 giorni, con un altro sì del titolare |

**Le altre guide.** Qui c'è l'ordine dei passi. I dettagli stanno in:

- [guida dell'import](guida-import.md): il comando che porta i dati;
- [installazione e ripristino](../deploy/README.md): posa del programma, file di configurazione, guasti;
- manuale, capitolo 7 ([messaggi](manuale/07-messaggi.md)), 11 ([backup](manuale/11-backup-e-ripristino.md)) e
  14 ([amministrazione](manuale/14-amministrazione.md)).

**I comandi.** Se non è scritto altro, si danno sul PC di GestRip, da un utente che può usare `sudo`. Quelli
di GestRip girano sempre come utente `gestrip`, mai da root. Quando un passo dice di fermarsi, non si passa al successivo.

## 1. Prima: nei giorni precedenti

Il negozio lavora ancora con il programma di prima. Niente di questa sezione lo ferma.

**1.1 Installa GestRip senza avviarlo.** Segui «posa.sh» in [deploy/README.md](../deploy/README.md), **senza** `--avvia`.
Poi impedisci che parta da solo se il PC si riavvia: creerebbe un database vuoto, e l'import si rifiuterebbe.

```
sudo systemctl disable gestrip.service
/opt/gestrip/current/bin/gestrip versione
sudo ls -la /var/lib/gestrip
```

- *Come si controlla:* il secondo comando dice la versione scelta; in `/var/lib/gestrip` non ci sono né `gestrip.db` né
  `media`.
- *Se non torna:* non cancellare niente. Segui «Rifare l'import», dopo il passo 2.6, poi torna qui.

**1.2 Completa il file di configurazione,** `/etc/gestrip/apparecchio.conf`. La posa ci scrive solo il canale degli
aggiornamenti; il resto si aggiunge a mano. Le righe sono spiegate in «Se manca il file di configurazione» di
deploy/README.md. L'indirizzo interno si scrive con la porta, se il proxy del passo 1.7 ne usa una: `https://NOME:8443`.
Metti da parte una copia **fuori dal PC**: questo file non è nei backup.

- *Come si controlla:* ci sono `indirizzo_interno` e `indirizzo_pubblico`. La riga `backup_chiavetta` la aggiunge il passo 1.3.
- *Se non torna:* senza il file GestRip si ferma. Se il negozio usa l'AI interna e le sue righe mancano, il testo dei
  dettati può andare all'AI esterna: completale prima di andare avanti.

**1.3 Prepara la chiavetta dei backup** (capitolo 11, «La chiavetta», e «chiavetta.sh» in [deploy/README.md](../deploy/README.md)). La chiavetta
è già formattata: lo script non lo fa. Il primo comando mostra l'elenco; nel secondo, al posto di UUID va il codice della chiavetta giusta.

```
sudo deploy/chiavetta.sh
sudo deploy/chiavetta.sh UUID
findmnt /media/gestrip-backup
```

- *Come si controlla:* il secondo comando dice «GestRip ci può scrivere», il terzo mostra la chiavetta. Se lo script ha aggiunto la riga
  `backup_chiavetta`, rifai la copia del file di configurazione del passo 1.2.
- *Se non torna:* con «RIFIUTO» non è cambiato niente e il messaggio dice il motivo. **Finché questo passo non riesce, la data non si fissa.**

**1.4 Controlla il disco cifrato.** Durante il passaggio i dati in chiaro stanno in tre cartelle vicine: `gestrip`,
`gestrip-prova` e `gestrip-arrivo`, tutte in `/var/lib`. Deve quindi essere cifrato il disco intero, o il volume (la parte
di disco) che contiene **tutta** `/var/lib`. L'import controlla solo la cartella in cui scrive, non quella da cui legge.

```
findmnt -T /var/lib
findmnt -T /var/lib/gestrip
lsblk -s -o NAME,TYPE,MOUNTPOINTS SORGENTE
```

`SORGENTE` è ciò che i primi due comandi scrivono sotto SOURCE, senza l'eventuale parte fra parentesi quadre.

- *Come si controlla:* i primi due danno la stessa riga, e nel terzo c'è una riga di tipo `crypt`.
- *Se non torna:* non copiare nessun dato. Il disco va preparato prima.
- *Database e foto stanno insieme,* in `/var/lib/gestrip`. Non montare un altro disco in `/var/lib/gestrip/media`: quella
  cartella esisterebbe già, e l'import si rifiuterebbe.

**1.5 Controlla lo spazio.** In `/var/lib` servono, tutti insieme:

- i dati di partenza: database in chiaro, foto e documenti;
- per l'import: due volte il database, più foto e documenti, più 1 GiB;
- per i backup, sempre: la dimensione del database più **10 GiB** liberi.

- *Come si controlla:* confronta `df -h /var/lib` con `du -sh` delle cartelle `data` e `media` di prima.
- *Se non torna:* libera spazio adesso. I controlli del programma ti fermerebbero durante la finestra.

**1.6 Metti al sicuro i segreti dei link vecchi.** Servono ad aprire i link già mandati. Sono due file del programma di
prima, nella sua cartella `secrets/`. Non mandarli per email o in chat.

| File del programma di prima | Diventa, in GestRip | A che cosa serve | Minimo |
|---|---|---|---|
| `session_key` | `segreto_standalone` | link già mandati agli artigiani | 64 byte |
| `legacy_warranty_secret`, se c'è | `segreto_flask` | link firmati e QR di garanzia del programma ancora precedente | 16 byte |

- *Come si controlla:* `wc -c FILE` dice quanti byte ha. Il contenuto non si stampa.
- *Se non torna:* se il secondo file non c'è, di solito il negozio non viene da un programma ancora precedente. Se è più
  corto di 16 byte non copiarlo, perché GestRip non partirebbe: quei link non funzioneranno.

**1.7 Prepara i due indirizzi.** GestRip ascolta solo dentro il suo PC: `127.0.0.1:27101` per chi lavora in negozio,
`127.0.0.1:27102` per i clienti. Davanti serve un proxy, cioè un programma che riceve le visite in `https` e le passa a
GestRip. Senza `https` l'accesso non funziona. Il proxy deve:

- portare `indirizzo_interno` a `http://127.0.0.1:27101`, raggiungibile **solo** dal negozio;
- portare `indirizzo_pubblico` a `http://127.0.0.1:27102`;
- lasciare intatti il nome del sito, il percorso e ciò che segue il `?`;
- aggiungere l'intestazione `X-Forwarded-For` con l'indirizzo del visitatore (Tailscale lo fa da solo). Se manca, per
  GestRip i clienti sono tutti la stessa persona, e pochi link sbagliati possono fermarli tutti per un quarto d'ora.

Adesso accendi quello interno. Quello pubblico provalo per un minuto e poi spegnilo: si riaccende al passo 3.6. Con
Tailscale, ogni PC e telefono del negozio deve avere l'app Tailscale accesa e collegata alla rete del negozio. L'esempio:

```
sudo tailscale serve --bg --https=8443 http://127.0.0.1:27101
tailscale serve status
sudo tailscale funnel --bg --https=443 http://127.0.0.1:27102
sudo tailscale funnel --https=443 off
```

L'ultimo comando spegne l'indirizzo pubblico: dallo dopo averlo provato con un telefono fuori dalla rete del negozio.

- *Come si controlla:* per tutti e due il certificato è valido, e il proxy risponde con un errore (di solito 502): è
  giusto, GestRip è ancora spento. Alla fine l'indirizzo pubblico non risponde più.
- *Se non torna:* sistemalo prima di fissare la data. Le porte di GestRip non si aprono mai direttamente sulla rete.

**Se davanti a Tailscale c'è un altro proxy che inoltra le visite,** Tailscale può scrivere in `X-Forwarded-For` l'indirizzo
di quel proxy al posto di quello del cliente. Per GestRip i clienti sarebbero di nuovo una persona sola. Va provato adesso,
con l'indirizzo pubblico acceso e GestRip spento. Questo comando risponde al suo posto e scrive gli indirizzi che arrivano:

```
python3 -c 'from http.server import *
class H(BaseHTTPRequestHandler):
    def do_GET(s): s.send_response(204); s.end_headers(); print(s.headers.get("X-Forwarded-For"), flush=True)
    def log_message(s, *a): pass
HTTPServer(("127.0.0.1", 27102), H).serve_forever()'
```

Apri l'indirizzo pubblico, passando dall'altro proxy, con due telefoni su reti diverse: per esempio uno con la rete mobile
e uno con il Wi-Fi di casa. Poi ferma il comando con Ctrl+C e spegni l'indirizzo pubblico.

- *Come si controlla:* le righe dei due telefoni finiscono con due indirizzi diversi.
- *Se non torna:* se finiscono con lo stesso indirizzo, o c'è scritto «None», **la data non si fissa** finché non è
  sistemato. La strada più semplice è togliere il proxy in più: dal vecchio indirizzo basta un rinvio (passo 3.6).

**1.8 Fai una prova dell'import su una copia.** Prendi un backup recente e verificato del programma di prima. La persona
esperta apre il backup e ne decifra il database. Un esempio completo è in [prova-dati-veri.md](prova-dati-veri.md), passi
3a-4; lo script è `decifraStandalone`, in `tools/banco/catena.go`. Nomi e percorsi vanno adattati. Il database in chiaro
si scrive solo su un disco cifrato.

```
sudo install -d -o gestrip -g gestrip -m 0700 /var/lib/gestrip-prova
sudo install -d -o gestrip -g gestrip -m 0700 /var/lib/gestrip-prova/arrivo /var/lib/gestrip-prova/dati
```

Metti in `arrivo` il database in chiaro, con il nome `standalone.db`, e la cartella `media`. Poi:

```
sudo chown -R gestrip:gestrip /var/lib/gestrip-prova/arrivo
sudo -u gestrip sha256sum /var/lib/gestrip-prova/arrivo/standalone.db
sudo -u gestrip /opt/gestrip/current/bin/gestrip import -autorizzato -riferimento "CHI E QUANDO, PROVA" \
  -sorgente /var/lib/gestrip-prova/arrivo/standalone.db -sha256 IMPRONTA \
  -destinazione /var/lib/gestrip-prova/dati/gestrip.db -report /var/lib/gestrip-prova/report.json \
  -media /var/lib/gestrip-prova/arrivo/media
```

`IMPRONTA` è il codice lungo scritto dal secondo comando.

- *Come si controlla:* l'ultima riga dice «verdetto riconciliato». Segna quanto tempo ci è voluto.
- *Se non torna:* **non fissare la data**. Il report dice tabella, colonna e riga: passalo a chi segue lo sviluppo. Un
  programma di prima non aggiornato può far fallire l'import.
- *Alla fine* cancella la prova, che contiene i dati dei clienti: `sudo rm -rf /var/lib/gestrip-prova`. Cancella subito
  anche la cartella dove il backup è stato aperto, il database in chiaro e le **copie** delle chiavi usate per decifrare.

**1.9 Raccogli i link veri da provare,** uno per tipo: cliente, artigiano, lotto di un'oreficeria, garanzia. Il lotto deve
essere ancora da ritirare, e mandato da meno di 90 giorni. Aprili prima con il programma di prima.

**1.10 Annota le impostazioni da ricontrollare:** ore dei promemoria, giorni di apertura, giorni «Fuori bottega»,
stampanti, indirizzo dell'assistente.

**1.11 Prepara il ritorno.** Scrivi com'erano indirizzi e lavori automatici, e chi sa riaccendere il programma di prima.
Fissa giorno e ora: meglio a negozio chiuso, con mezza giornata di margine. Avvisa il personale.

- *Come si controlla:* la tabella in fondo non ha righe vuote.
- *Se non torna:* rimanda. Prima della finestra rimandare non costa niente.

## 2. La finestra: il negozio è chiuso

Da qui nessuno scrive più nel programma di prima. I passi 2.1-2.5 si fanno **sul PC del programma di prima**, con l'utente
che l'ha installato e **senza `sudo`**.

**2.1 Guarda la coda dei messaggi del programma di prima.** Meglio aspettare che sia vuota. I messaggi ancora in coda
arrivano anche in GestRip, fermi. In caso di ritorno, quelli rimasti nel programma di prima ripartono da soli.

**2.2 Sospendi i lavori automatici che lo riguardano:** backup notturno, controlli, riavvii. Il suo comando di backup,
quando finisce, **riaccende il programma** anche se era fermo: una notte dopo ce ne sarebbero due accesi insieme.

- *Come si controlla:* nessun lavoro programmato lo nomina più. Tieni una copia di com'erano, per il ritorno.

**2.3 Fai il backup finale, poi fermalo.** L'ordine è questo, perché il backup lo riaccende. Dalla cartella del suo
pacchetto:

```
./scripts/backup.sh --root CARTELLA_DI_PRIMA --recipients-file FILE_DESTINATARI --identity-file FILE_IDENTITA
./scripts/stop.sh --root CARTELLA_DI_PRIMA
```

- *Come si controlla:* i due comandi finiscono senza errori, e l'indirizzo di prima non risponde più.
- *Se non torna:* se il backup non riesce, fermati. Se non si risolve, riaccendilo (passo 5.5), riattiva i
  lavori sospesi al passo 2.2 e rimanda.

**2.4 Prendi l'impronta di tutti i dati fermi.** In caso di ritorno dimostra che nessuno li ha toccati. La cartella dei
dati in uso è scritta alla voce `generation` di `state.json`, e contiene `data` e `media`. `ELENCO` è un file nuovo,
**fuori** da quella cartella, con il percorso intero.

```
cd CARTELLA_DATI_DI_PRIMA
find data media -type f -print0 | sort -z | xargs -0 sha256sum > ELENCO
find data media -type f | wc -l
wc -l ELENCO
```

- *Come si controlla:* gli ultimi due comandi danno lo stesso numero. Copia `ELENCO` anche fuori da quel PC.

**2.5 Copia tutti i dati e decifra la copia, mai l'originale.** Si copiano le cartelle intere: accanto a
`data/gestrip.db` possono esserci `gestrip.db-wal` e `gestrip.db-shm`, e nel primo le ultime scritture. `COPIA` è una
cartella nuova, su un disco cifrato.

```
mkdir -m 700 COPIA
cp -a CARTELLA_DATI_DI_PRIMA/data CARTELLA_DATI_DI_PRIMA/media COPIA/
cd COPIA && sha256sum -c --quiet ELENCO && echo COPIA GIUSTA
```

Solo dopo «COPIA GIUSTA» la persona esperta decifra il database di `COPIA/data`, lasciandogli accanto gli altri due file,
come nella prova. Poi, **sul PC di GestRip**, prepara la cartella d'arrivo:

```
sudo install -d -o gestrip -g gestrip -m 0700 /var/lib/gestrip-arrivo
```

Mettici il database in chiaro, con il nome `standalone.db`, e la cartella `media` della copia. Alla fine:

```
sudo chown -R gestrip:gestrip /var/lib/gestrip-arrivo
sudo ls -la /var/lib/gestrip-arrivo
```

- *Come si controlla:* ci sono `standalone.db` e `media`. Accanto al database **in chiaro** non ci sono file `-wal`,
  `-shm` o `-journal`.
- *Se non torna:* se ci sono, la decifratura non si è chiusa bene. Non cancellarli: rifai la copia e la decifratura.

**2.6 Fai l'import,** sul PC di GestRip. `IMPRONTA` è il codice scritto dal primo comando:

```
sudo -u gestrip sha256sum /var/lib/gestrip-arrivo/standalone.db
sudo -u gestrip /opt/gestrip/current/bin/gestrip import -autorizzato -riferimento "CHI E QUANDO" \
  -sorgente /var/lib/gestrip-arrivo/standalone.db -sha256 IMPRONTA \
  -destinazione /var/lib/gestrip/gestrip.db -report /var/lib/gestrip-arrivo/report-1.json \
  -media /var/lib/gestrip-arrivo/media
```

- *Come si controlla:* l'ultima riga dice «verdetto riconciliato».
- *Se dice «bloccato»:* non si è attivato niente. **Non cambiare i dati a mano per farlo passare.** Se la causa non è
  chiara, fai il ritorno (sezione 5).
- *Per riprovare* serve un nome nuovo per il report: `report-2.json`, e così via. Se il programma parla di resti o di file
  che esistono già, segui «Rifare l'import», qui sotto.

**Rifare l'import in una cartella dei dati nuova.** Non si cancella niente: la cartella di prima cambia nome. `VERSIONE` è
quella del passo 1.1, `DATA` è giorno e ora. `deploy/` è la stessa cartella usata per la posa.

```
sudo systemctl disable --now gestrip-notte.timer gestrip-scambio.path
systemctl is-active gestrip-scambio.service gestrip-notte.service
sudo systemctl disable --now gestrip.service
sudo mv -T /var/lib/gestrip /var/lib/gestrip-tentativo-DATA
sudo deploy/posa.sh /opt/gestrip/releases/VERSIONE
sudo systemctl disable gestrip.service
```

- *Prima del terzo comando:* il secondo deve dire «inactive» o «failed» per tutti e due.
- *Come si controlla:* fra le ultime righe della posa c'è «gestrip.service abilitato, non avviato», e `/var/lib/gestrip`
  contiene solo `scambio`. **Non dare lo `start` che la posa suggerisce:** prima l'import.
- *Poi* riparti dal 2.6 e rifai anche il 2.8. Se avevi già fatto il 2.10, rifai anche quello: la chiave dei backup nuova è
  diversa. Scrivi un foglio nuovo con la data, e conserva il vecchio, che apre i backup di prima.

**2.7 Leggi il report riga per riga,** con `sudo less /var/lib/gestrip-arrivo/report-1.json`. Le `differenze` devono essere
vuote. Gli `avvisi` possibili sono questi:

| Codice | Che cosa vuol dire | Che cosa fare |
|---|---|---|
| `buste/numero_senza_zeri` | «0046/26» è diventato «46/26» | avvisa il personale |
| `buste/numero_senza_zeri_occupato` | il numero senza zeri era già di un'altra busta | guarda a mano le buste elencate |
| `buste/codice_qr_normalizzato` | un codice QR è stato scritto nella forma giusta | niente |
| `traduzione/istante_senza_zona` | un'ora senza fuso, letta come ora UTC | niente |
| `tipo/impronta_testo` | un codice di controllo riscritto nella forma giusta | niente |
| `utenti/email_normalizzata` | un'email di accesso in minuscolo e senza spazi | niente: si entra anche scrivendola come prima |
| `media/in_piu` | file che nessuna busta nomina, non copiati | segna quanti sono; restano nel programma di prima |

- *Se non torna:* per un codice diverso, chiedi prima di andare avanti. Il report non contiene dati dei clienti, ma ha
  numeri di busta e incassi totali: conservalo, e non pubblicarlo.

**2.8 Metti i segreti dei link vecchi al loro posto.** La seconda e la terza riga si danno solo per i file che hai:

```
sudo install -d -o gestrip -g gestrip -m 0700 /var/lib/gestrip/secrets
sudo install -o gestrip -g gestrip -m 0600 COPIA_DI_SESSION_KEY /var/lib/gestrip/secrets/segreto_standalone
sudo install -o gestrip -g gestrip -m 0600 COPIA_DI_LEGACY_WARRANTY_SECRET /var/lib/gestrip/secrets/segreto_flask
```

- *Come si controlla:* `sudo ls -l /var/lib/gestrip/secrets` mostra i file con `-rw-------` e `gestrip gestrip`.

**2.9 Accendi GestRip e i suoi lavori automatici:**

```
sudo systemctl enable --now gestrip.service gestrip-notte.timer gestrip-scambio.path
curl -sS http://127.0.0.1:27101/healthz
sudo journalctl -u gestrip -n 50
```

- *Come si controlla:* dopo qualche secondo la risposta è «ok». L'indirizzo interno, da un telefono del negozio, mostra
  «Accesso laboratorio». Nel registro non c'è «segreto dello standalone assente». Per `segreto_flask` non c'è un avviso: la
  prova è aprire un link (passo 3.6).
- *Se non torna:* il motivo è nel registro. Un segreto troppo corto o con permessi sbagliati ferma l'avvio: correggi il
  file e aspetta mezzo minuto.

**2.10 Crea la chiave dei backup e fai il primo backup.** La chiave si crea solo adesso, perché il comando vuole il
database al suo posto. Si vede **una volta sola**: scrivila su carta, ricontrollala lettera per lettera, poi **chiudi il
terminale** e aprine un altro per il secondo comando.

```
sudo -u gestrip /opt/gestrip/current/bin/gestrip chiave-backup
sudo -u gestrip /opt/gestrip/current/bin/gestrip backup -chiavetta /media/gestrip-backup
```

Poi entra come titolare, apri Impostazioni → «Backup» e premi **«Esegui adesso»**: prova che ci riesca anche il servizio,
che fa il backup di ogni notte.

- *Come si controlla:* il comando dice «backup riuscito», e nella pagina «Esegui adesso» risulta «riuscito».
- *Se dice che un backup è già in corso:* aspetta che finisca e riprova.
- *Se non torna:* **non aprire senza un backup verificato.** Se la pagina parla di sola lettura, è il problema del passo
  1.3: fai il ritorno.

## 3. I controlli prima di aprire

I clienti non arrivano ancora a GestRip. Fai i controlli 1-5 dal PC del negozio e da un telefono, con l'indirizzo
interno. Apri ciò che c'è già: non serve inventare buste di prova.

1. **Accesso.** Il titolare entra con la password di prima, e così un dipendente. *Se non torna:* per il titolare
   `sudo -u gestrip /opt/gestrip/current/bin/gestrip reset-link`; per gli altri la pagina «Utenti» (capitolo 14).
2. **Buste.** Apri una busta recente, una vecchia e una di un'oreficeria. Confronta numero, stato e prezzo con un foglio
   stampato prima.
3. **Foto.** Apri le foto di quelle buste. Poi aggiungi una foto di prova a una busta e toglila.
4. **Stampe.** Apri una scheda PDF e stampa un'etichetta. Leggi il QR dell'etichetta con il telefono.
5. **Impostazioni.** Controlla il profilo del negozio, che finisce anche nell'informativa privacy, e le voci annotate al
   passo 1.10. In particolare Impostazioni → «Promemoria»: «Giorni fuori bottega» e «Fuori bottega (0 = escludi)». Se il
   negozio veniva da un programma ancora precedente, quest'ultimo valore può essersi perso già nel passaggio di allora.
6. **Link vecchi.** Accendi adesso l'indirizzo pubblico di GestRip, **per ultimo**. Con Tailscale:
   `sudo tailscale funnel --bg --https=443 http://127.0.0.1:27102`. Se il vecchio indirizzo è diverso, fallo rinviare a
   quello nuovo, conservando tutto ciò che viene dopo il nome del sito, `?` compreso. Con un rinvio il telefono va da solo al nuovo
   indirizzo, e la prova dei due telefoni del passo 1.7 non serve. Poi apri i link del passo 1.9, con un
   telefono fuori dalla rete del negozio. Dallo stesso telefono, con Tailscale spento, l'indirizzo interno **non** deve aprirsi.

| Link | Se non si apre |
|---|---|
| cliente (`/r/…` o `/stato/…`) | controlla gli indirizzi; per un `/stato/…` firmato controlla `segreto_flask` |
| artigiano (`/artigiano/…`) | controlla `segreto_standalone`; per i link più vecchi `segreto_flask` |
| lotto di un'oreficeria (`/lotto/…`) | il link vale 90 giorni dall'ultimo invio, e solo finché il lotto non è tutto ritirato |
| garanzia (`/w/…` o `/g/…`) | per un `/g/…` controlla `segreto_flask` |

**Sono normali, non guasti:**

- i vecchi link delle email, per confermare o disattivare gli avvisi, non valgono più: il cliente ne chiede uno nuovo;
- sono spenti l'invio di email e Telegram e la raccolta dei dettati;
- un indirizzo dell'assistente su un altro computer aspetta la conferma del titolare, in Impostazioni → «Assistente»;
- se nel programma di prima avevi eliminato dei clienti per sempre, possono restare vecchi messaggi che li nominano, non
  legati a una busta. Se la cosa ti riguarda, parlane con chi ti segue: è una decisione sulla privacy.

**La decisione.** Se tutto torna, chi deve decidere dice **«si va»**, e si annota l'ora. Da quel momento il ritorno costa
lavoro a mano. Se un controllo importante non torna e non si risolve in fretta, si fa il ritorno adesso.

## 4. I canali: email, Telegram, WhatsApp

L'import porta le configurazioni, ma lascia **spenti** gli invii. Li accende il titolare in Impostazioni → «Provider».

**4.1 Controlla che il programma di prima sia spento.** Vale soprattutto per Telegram: con lo stesso bot, due programmi si
rubano i messaggi, e Telegram risponde con l'errore 409, cioè «c'è già un altro che legge».

**4.2 Svuota la coda.** I messaggi arrivati dal programma di prima si guardano uno per uno: «Manda adesso» o «Scarta». Nel
dubbio, «Scarta». Finché ce ne sono, l'invio di quel canale non si accende.

**4.3 Accendi Telegram, presto.** Premi prima «✈ Invia messaggio di prova», poi «Accendi l'invio Telegram». Guarda anche
«Notifiche Telegram ai clienti»: il bot legge le risposte solo con **tutti e due** gli interruttori accesi.

- *Perché presto:* Telegram conserva i messaggi non letti al massimo **24 ore**. Contale da quando hai spento il programma
  di prima. Intanto i link Telegram già mandati ai clienti rispondono che il servizio non è disponibile.
- *Come si controlla:* dopo mezzo minuto scrivi al bot da un account che non è la chat del negozio: deve rispondere.
- *Se non torna:* con l'errore 409 c'è un altro programma che legge lo stesso bot. Spegnilo: GestRip riprova da solo.
- *Se passano più di 6 giorni* dall'ultima lettura, GestRip ricomincia a leggere da capo. È voluto, non devi fare niente.

**4.4 Accendi le email.** Premi prima «✉ Invia messaggio di prova», poi «Accendi l'invio delle email».

- *Se non torna:* il capitolo 7 spiega gli errori. Una posta senza cifratura verso un server esterno resta ferma.

**4.5 WhatsApp non si accende.** I messaggi si preparano in GestRip e li manda una persona. Prova con «{link}» nel testo, e
controlla che il link cominci con l'indirizzo pubblico giusto.

## 5. Il ritorno

**Quando:** se un controllo prima dell'apertura non torna, oppure se lo decide chi deve dire «si torna», entro i giorni
fissati (proposta: 7, da confermare).

**Che cosa si perde:** prima dell'apertura, niente, salvo ciò che i clienti hanno scritto dai link. Dopo, tutto ciò che è
stato scritto in GestRip, finché non lo riscrivi. In più i link e i QR nati in GestRip non si apriranno: vanno rimandati
dal programma di prima.

**5.1 Togli prima gli indirizzi pubblici,** se li avevi spostati: così nessun cliente scrive mentre raccogli i dati. Spegni
il rinvio dal vecchio indirizzo e quello pubblico di GestRip. Con Tailscale: `sudo tailscale funnel --https=443 off`.

- *Come si controlla:* da un telefono fuori dal negozio i link non si aprono più. L'indirizzo interno funziona ancora.

**5.2 Salva ciò che è nuovo.** Guarda la campanella 🔔: i clienti possono avere scritto anche prima dell'apertura. Se avevi
già aperto, stampa le schede PDF delle buste nuove o cambiate, e annota vendite, firme, risposte ai preventivi e messaggi.
Annota anche **chi ha disattivato gli avvisi**: il programma di prima non lo sa e gli scriverebbe ancora. Poi fai un ultimo
backup, con il secondo comando del passo 2.10.

- *Se GestRip non funziona più:* usa gli appunti dei primi giorni e l'ultimo backup. Non cancellare niente.

**5.3 Spegni GestRip,** e con lui email e Telegram. Prima si tolgono i lavori automatici:

```
sudo systemctl disable --now gestrip-notte.timer gestrip-scambio.path
systemctl is-active gestrip-scambio.service gestrip-notte.service
sudo systemctl disable --now gestrip.service
systemctl is-active gestrip.service
```

- *Come si controlla:* il secondo e il quarto comando dicono «inactive» o «failed». Se il secondo dice «active» o
  «activating», aspetta che finisca prima di dare il terzo.
- *Se non torna:* non riaccendere il programma di prima finché GestRip non è fermo.

**5.4 Controlla che i dati di prima siano intatti.** Sul PC del programma di prima, con il suo utente:

```
cd CARTELLA_DATI_DI_PRIMA
sha256sum -c --quiet ELENCO && echo INTATTI
find data media -type f | wc -l
wc -l ELENCO
```

- *Come si controlla:* c'è scritto «INTATTI», e gli ultimi due numeri sono uguali.
- *Se non torna:* fermati. Qualcuno ha riacceso il programma o toccato i dati: decidi con chi ti segue, usando il backup
  finale.

**5.5 Riaccendi il programma di prima.** Stesso PC e stesso utente, senza `sudo`, dalla cartella del suo pacchetto:

```
./scripts/start.sh --root CARTELLA_DI_PRIMA
```

- *Come si controlla:* si entra, e si vede l'ultima busta scritta prima della finestra.
- *Attenzione:* i messaggi che erano in coda ripartono da soli. Se in GestRip ne avevi già mandato qualcuno, il cliente lo
  riceve due volte.

**5.6 Rimetti gli indirizzi com'erano,** poi riattiva i lavori automatici sospesi al passo 2.2.

- *Come si controlla:* un link vecchio si apre da un telefono fuori dal negozio, e la notte dopo il backup riesce.

**5.7 Riscrivi a mano ciò che manca,** in ordine di data. Il programma di prima riparte dalla sua numerazione: controlla
che il numero di ogni busta coincida con quello dell'etichetta già stampata. Se è diverso, ristampa l'etichetta.

**5.8 Non cancellare i dati di GestRip** finché non hai riscritto e ricontrollato tutto. Per riprovare un altro giorno segui
«Rifare l'import», dopo il passo 2.6, con dati copiati e decifrati di nuovo. Prima cambia nome alla cartella d'arrivo, se
c'è ancora: `sudo mv -T /var/lib/gestrip-arrivo /var/lib/gestrip-arrivo-DATA`. Usa nomi nuovi anche per `COPIA` ed `ELENCO`.

## 6. Dopo

**I primi giorni (proposta: 7, da confermare).**

- Ogni sera stampa o annota le buste nuove e quelle cambiate. Tieni i fogli in ordine di data.
- Lascia il programma di prima spento e intatto. Non aprirlo «solo per guardare»: potrebbe mandare messaggi.
- Non fare aggiornamenti di GestRip, se non servono a risolvere un guasto.

**La mattina dopo.** Apri Impostazioni → «Backup»: deve esserci il backup della notte, riuscito. *Se non torna,* leggi il
motivo nella pagina e sistemalo in giornata.

**Appena il primo backup è riuscito e hai detto «si va»,** cancella le copie in chiaro. Prima metti il report in un posto
sicuro. Rileggi ogni percorso prima di premere Invio: `/var/lib/gestrip`, senza niente dopo, è la cartella del negozio e
**non si tocca**. Sul PC di GestRip:

```
sudo rm -rf /var/lib/gestrip-arrivo
sudo rm -rf /var/lib/gestrip-prova
sudo rm -rf /var/lib/gestrip-arrivo-DATA
sudo rm -rf /var/lib/gestrip-tentativo-DATA
sudo rm COPIA_DI_SESSION_KEY
sudo rm COPIA_DI_LEGACY_WARRANTY_SECRET
```

Le righe di ciò che non hai si saltano. La cartella `gestrip-tentativo-DATA` può contenere lavoro vero, se avevi già aperto:
cancellala solo se hai finito il passo 5.7. Gli ultimi due file sono le copie del passo 1.6, mai quelli dentro
`CARTELLA_DI_PRIMA/secrets/`: senza, il ritorno non è più possibile.

Dove si è decifrato il database cancella `COPIA`, con `rm -rf COPIA`, il database in chiaro, la cartella del backup aperto
per la prova, se c'è ancora, e le **copie** delle chiavi usate per decifrare. Le chiavi originali e il backup finale
restano: servono al ritorno.

- *Come si controlla:* `ls -d /var/lib/gestrip-*` mostra solo `gestrip-scambio` e, se c'è, `gestrip-models`: sono del
  programma e restano.

**Nella prima settimana.** Fai una prova di ripristino, e guarda la prova automatica della domenica nella stessa pagina:

```
sudo -u gestrip /opt/gestrip/current/bin/gestrip prova-backup -chiavetta /media/gestrip-backup
```

**Finito il tempo del ritorno,** non si torna più indietro: i problemi si correggono in GestRip.

**Dopo 30 giorni (da confermare),** con un altro sì del titolare, si può togliere del tutto il programma di prima. Prima
conserva il suo backup finale con le chiavi per aprirlo, e decidi per quanto tempo: contiene dati dei clienti. Il
rinvio dal vecchio indirizzo resta invece acceso: i link e i QR già dati ai clienti passano da lì.

**Dopo 90 giorni** i link mandati agli artigiani dal programma di prima sono tutti scaduti.

## I campi da riempire

Copia questa tabella in un documento **privato** e riempila prima di fissare la data. Non scriverci password, chiavi o
segreti: scrivi solo **dove** sono custoditi.

| Campo | Valore del negozio |
|---|---|
| PC e versione del programma di prima | |
| PC e versione di GestRip | |
| `CARTELLA_DI_PRIMA` (installazione) e cartella del suo pacchetto, con `scripts/` | |
| `CARTELLA_DATI_DI_PRIMA` (dati in uso, da `state.json`) | |
| `FILE_DESTINATARI` e `FILE_IDENTITA` del suo backup | |
| Lavori automatici da sospendere, e dove sono scritti | |
| Come si decifra il suo database, e chi lo fa | |
| Disco o volume cifrato che contiene `/var/lib` | |
| Dimensione del database e delle foto; spazio libero | |
| Chiavetta dei backup: quale, e chi la controlla | |
| Dove sono: copia di `apparecchio.conf`, foglio della chiave dei backup di GestRip | |
| Dove sono: chiavi dei backup e del database di prima, i due segreti dei link vecchi | |
| Indirizzo interno e pubblico di GestRip; quale proxy, e chi lo gestisce | |
| Vecchio indirizzo pubblico, come porta a GestRip, com'era prima e chi lo gestisce | |
| Bot Telegram e chat del negozio (solo i nomi); casella che manda gli avvisi | |
| AI del negozio: usata o no, con quale modello | |
| Link da provare: cliente, artigiano, lotto, garanzia | |
| Impostazioni da ricontrollare (passo 1.10) | |
| Data della prova dell'import, esito e durata | |
| Giorno e ora della finestra; ora limite per rimandare | |
| Dov'è `ELENCO`, l'impronta dei dati fermi (passo 2.4), e la sua copia | |
| Riferimento da scrivere nell'import (chi e quando) | |
| Chi esegue i passi, e chi chiamare se qualcosa non torna | |
| Chi dice «si va» e chi dice «si torna» (da confermare) | |
| Ultimo giorno per tornare indietro (proposta: 7 giorni, da confermare) | |
| Giorno per spegnere del tutto il programma di prima (proposta: 30 giorni, da confermare) | |
| Chi stampa o annota le buste dei primi giorni, e dove le tiene | |
