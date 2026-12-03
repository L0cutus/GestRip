# 145 — Foto pubbliche: limite per indirizzo e una riga d'audit per finestra

- **Fonte:** piano T4.11 approvato da Stefano il 27/11/2026 (`piano-T4.11-bozza.md`, riga 145; risposta **I**: (a) con
  (3)). Decisione **D-122** (Stefano, 26/11 «da correggere» e 27/11/2026): limite generoso per indirizzo sulle rotte
  delle foto pubbliche e **una** riga d'audit per foto, indirizzo e finestra; nessuna foto esce senza la sua riga
  (**D-100**). I numeri li propone la slice: **confermati dal coordinatore il 03/12/2026** (sotto, scritti nella riga D-122). Restano **D-14** (audit di 5
  anni: meno righe, stessa conservazione), **D-05** (un rifiuto per limite è identico a quello di una cosa che non c'è).
  In più il **ritrovamento del coordinatore** (esame di sicurezza del 30/11/2026): firma prima del database nei link
  storici. Nessuna D nuova.
- **Voci:** nota 12 delle «Note per lo standalone» in `docs/domande-aperte.md`, **chiusa** («fatto nella 145»). Segni sui
  test nuovi: CLI-21 (limite), CLI-04, CLI-20, ART-25, ART-26, ORE-16 (foto delle pagine pubbliche). Nessuna voce cambia
  stato. **Dipendenze nuove:** nessuna. **Migrazioni:** nessuna.
- **Modelli:** implementatore Opus.
- **Banco:** **rosso due volte solo per la nota 8 (s145a, s145b; il Go mai 5xx, foto pubbliche verdi); pubblicata per
  decisione di Stefano del 03/12/2026 (tramite il coordinatore).** Dettagli in «Banco»; una riga di deviazione nuova,
  sotto «Cosa deve vedere il banco».

## Cosa cambia

### 1. Limite delle foto pubbliche (D-122, numeri proposti)

- **600 richieste di foto al minuto per indirizzo** (finestra scorrevole di 60 s), `ratelimit.RichiesteFoto` e
  `ratelimit.FinestraFoto`, metodo nuovo `Limitatore.Foto(ip)` nello stesso limitatore dei tentativi (stesso orologio,
  stessa pulizia una volta al minuto; in memoria, un riavvio lo azzera).
- Contano **tutte** le richieste (non solo i falliti, a differenza del limite ai tentativi): serve contro il carico,
  non contro chi indovina. Le rifiutate **non** contano: appena la più vecchia esce dalla finestra ne passa una. **Niente
  blocco** di 15 minuti: chi sfora aspetta al più un minuto.
- Vale per ogni rotta di una foto pubblica: `/r/{token}/foto/{id}`, `/foto/{slug}/{file}` e `/thumb/{slug}/{file}`
  (pagine `/stato`), `/artigiano/{id}/foto/{foto}`, `/artigiano/{busta}/{anno}/foto/{file}`,
  `/lotto/{token}/buste/{busta}/foto/{foto}`; **un solo conto per indirizzo su tutte**. `/w` e `/g` non ci sono ancora nel
  Go: le loro foto useranno lo stesso `fotoConcessa` quando arrivano.
- **Dove:** `facciaWeb.fotoConcessa` (`internal/web/limiti.go`), chiamato da ogni gestore di foto pubblica subito dopo le
  sue intestazioni e prima di guardare token, firme o database. Non nel filtro `limitePubblico`: così la risposta oltre
  il limite passa dalle stesse intestazioni della rotta (`Pagina`, `intestazioniPubbliche`) ed è identica **per
  costruzione** al 404 di una foto che non c'è. Le famiglie di `famigliaDiSegmenti` non cambiano: le foto restano fuori
  dal limite ai tentativi falliti (un 404 di foto è normale), il commento ora rimanda al limite nuovo.
- **Risposta oltre il limite:** il 404 «Foto non disponibile» della rotta (niente Content-Type, `no-store`,
  `no-referrer`, intestazioni di sicurezza), **senza byte e senza riga d'audit**, come fa oggi il blocco dei tentativi
  (D-05: un indirizzo bloccato non si distingue da una cosa che non c'è). Non un 429: le foto stanno in `<img>`, il
  browser non mostra il testo in nessun caso, e un 429 direbbe a chi prova che è un limite. Il primo rifiuto di un
  indirizzo (dopo una richiesta accettata) lascia **una** riga `Warn` nel registro del processo, «limite delle foto
  pubbliche raggiunto da un indirizzo», senza l'indirizzo; nessuna riga nel registro attività (il disco è il problema
  che la slice toglie).
- **Perché 600:** una pagina del cliente con 40 foto chiede 80 immagini (miniature e foto grandi del visualizzatore; le
  foto sono `Cache-Control: no-store`, quindi ogni ricarica le richiede tutte); la pagina del lotto chiede una
  miniatura per busta (100 per un lotto da 100 buste). Molti clienti condividono l'indirizzo dell'operatore mobile
  (scelta di Stefano del 29/10/2026 sul limite ai tentativi): tre clienti dietro lo stesso indirizzo che aprono e
  ricaricano una pagina da 40 foto nello stesso minuto, più un lotto da 100, fanno 580. Il test lo misura
  (`TestFotoGalleriaRealisticaSottoIlLimite`). Dieci al secondo per un minuto intero è più di quanto fa una persona;
  chi va oltre è un programma. Il disco lo protegge l'audit (sotto), non questo numero.

### 2. Una riga d'audit per foto, indirizzo e finestra (D-122, numeri proposti)

`internal/buste/foto_righe.go`, usato da tutte le letture pubbliche: `fotoPubblicaLetta` ora serve anche
`LeggiFotoCliente` e `LeggiFotoStorica` (prima avevano ognuna la sua copia dello stesso codice), quindi le cinque letture
(`/r`, `/stato`, artigiano per id e per numero, lotto) scrivono la riga da un solo posto.

- **Finestra: 15 minuti** (`buste.FinestraRigaFoto`), come le finestre del limite ai tentativi. Parte dalla riga
  scritta: chi guarda la stessa foto per un'ora lascia quattro righe; dopo un quarto d'ora di silenzio la prossima
  lettura scrive.
- **Foto servita:** una riga `repair.public_photo_viewed` «ok» per **busta, foto (id della riga), variante scritta nella
  riga, pubblico e indirizzo**. La miniatura e la foto intera sono due righe (fanno uscire due cose diverse, e la riga
  dice quale: senza la variante nella chiave, una riga «miniatura» coprirebbe la foto intera). La stessa foto vista da
  `/r` e da `/stato` (stesso pubblico) è una riga.
- **Lettura rifiutata con una credenziale buona** (foto che non c'è, di un'altra busta, nascosta a quel pubblico, id non
  valido, file guasto): una riga «denied» per **busta, pubblico e indirizzo**, qualunque foto o variante, con i dati della
  prima. **Proposta per il coordinatore:** l'id della foto rifiutata è scelto da chi chiama; con la chiave «per foto» un
  link valido potrebbe scrivere una riga per ogni numero inventato, al ritmo del limite (600 al minuto, 860 000 al
  giorno). Così invece un link valido non scrive più di una riga «denied» ogni 15 minuti per indirizzo: si perde quali
  altre foto rifiutate ha chiesto nello stesso quarto d'ora, che non sono uscite. Un link che non apre niente (token
  sbagliato, firma sbagliata, busta revocata) non scriveva niente e continua a non scrivere niente.
- **D-100 resta valida, così:** la riga si scrive **prima** che i byte arrivino al gestore (i byte si leggono in memoria,
  poi la riga, poi la risposta, come prima). La finestra si apre solo dopo una `Registra` riuscita (definitiva: una
  INSERT da sola); se la scrittura fallisce l'errore torna com'era (pagina 500, niente byte) e la finestra resta chiusa,
  quindi la lettura dopo riprova a scrivere. Una foto si serve senza scrivere **solo** se questo processo ha già scritto,
  dentro la finestra, la riga di quella stessa foto, variante, pubblico e indirizzo. Il «controllo» è in memoria e non
  può fallire.
- **Concorrenza:** un lucchetto per chiave tiene insieme controllo e scrittura: cinquanta letture insieme della stessa
  foto scrivono una riga. La pulizia (al più una volta al minuto, alla lettura dopo) toglie solo le finestre finite e non
  in uso.
- **In memoria:** un riavvio dimentica le finestre (al più una riga in più per foto, mai una in meno). Un ripristino
  passa da un riavvio (`conferma-ripristino` lo chiede), quindi nessuna finestra sopravvive a un database cambiato.
  Orologio tornato indietro: la riga «nel futuro» non copre, se ne scrive una nuova.
- **Disco, il conto:** per indirizzo, al più 4 righe all'ora per ogni foto e variante che il link mostra davvero, più 4
  righe «denied» all'ora per busta. Prima: una riga per richiesta.

### 3. Firma prima del database nei link storici (esame di sicurezza del 30/11, ritrovamento del coordinatore)

- `LeggiFotoStorica` (`/foto` e `/thumb`, la stessa funzione): `VerificaFotoBusta(slug, file, …)` **prima** di
  `cercaPerSlug`; `slugDellaBusta` resta dopo la ricerca (serve la busta). La firma è sullo slug e sul file come
  arrivano, quindi non serve il database per verificarla.
- `apriArtigianoStorica` (pagina e foto di `/artigiano/{busta}/{anno}`, quindi anche `LeggiFotoArtigianoStorica`):
  `VerificaArtigiano(scritto, …)` **prima** di `cercaStorica`; `numeroDellaBusta` resta dopo.
- Risposte uguali a prima (firma sbagliata, busta che non c'è, revocata o slug non suo: sempre nil senza righe; la
  pagina dell'artigiano scrive ancora `repair.legacy_artisan_denied`), ma una firma sbagliata non tocca più il database.
  Test: `TestFirmaSbagliataNonToccaIlDatabase` (database chiuso: firma sbagliata = rifiuto senza errore, firma giusta =
  errore). Nessuna D nuova (la slice è della D-122).

### 4. Cosa non cambia

Link storici della 135 (`numero_import`, slug della busta), firme e scadenze, cestino, revoca, gettoni `g1.` e
Phoenix.Token (D-87), tipi serviti e intestazioni delle foto, D-100 (pagina 500 con la riga che non si scrive), le
famiglie e i numeri del limite ai tentativi.

## Prove

`CGO_ENABLED=0 -tags nodynamic`; prima rossi sul codice di prima (log in `to-be-deleted-after-use/slice-145/rossi.log`:
10 righe dove ne serviva una, 8 «denied» dove ne serviva una, foto non servita con la riga già scritta, 50 righe dalla
concorrenza, «database is closed» con la firma sbagliata).

- `internal/ratelimit/foto_test.go`: `TestFotoLimitePerIndirizzo` (600 passano, la 601ª no, solo il primo rifiuto lo
  dice, altro indirizzo libero, la più vecchia esce e ne passa una sola, le rifiutate non contano, dopo il minuto si
  riparte), `TestFotoGalleriaRealisticaSottoIlLimite` (580 richieste in un minuto), `TestFotoRichiesteInsieme` (1200
  insieme, ne passano 600, un solo «primo»), `TestFotoPuliziaEOrologioIndietro`.
- `internal/buste/foto_pubbliche_righe_test.go`, su `/r`, artigiano per id e per numero, `/stato`:
  `TestRigaFotoUnaPerFinestra` (dieci letture una riga; miniatura una sua; un secondo prima della fine della finestra
  niente, alla fine una nuova; altro indirizzo e altra foto una nuova), `TestRigaFotoNegataUnaPerBusta`,
  `TestRigaFotoNonScrittaNienteByte` (riga che non si scrive: errore e niente byte, la finestra non si apre; con la riga
  già scritta si serve; un'altra foto no), `TestRigaFotoInsieme` (50 letture, 11 righe), `TestRigaFotoPulizia`,
  `TestRigaFotoOrologioIndietro`, `TestFirmaSbagliataNonToccaIlDatabase`.
- `internal/web/foto_limite_test.go`: `TestFotoPubblicheOltreIlLimite` (le sette rotte delle foto, anche con credenziali
  giuste e foto mai lette da quell'indirizzo: risposta byte per byte uguale al 404 di una foto che non c'è, intestazioni
  comprese, nessuna riga d'audit; una riga sola nel registro del processo, senza indirizzo; altro indirizzo passa; dopo
  il minuto passa e scrive).
- Test esistenti aggiornati al comportamento nuovo (non indeboliti): `buste.TestFotoLottoPubblico` e
  `web.TestPaginaClienteFoto` spostano l'orologio di una finestra fra un rifiuto e l'altro, così ogni caso controlla
  ancora la sua riga «denied» (in `TestPaginaClienteFoto` le righe attese passano da 10 a 5 e «id malformato» da 2 a 1:
  la miniatura dello stesso caso cade nella stessa finestra); `web.TestFotoLottoPubblico` 8 → 2 righe «ok» (otto letture,
  foto intera e miniatura); `web.TestPaginaStoricaHTTP` 2 → 1 riga della miniatura (`/foto?size=thumb` e `/thumb` sono
  la stessa foto).
- Pacchetti `internal/buste`, `internal/web`, `internal/ratelimit`, `tools/banco`: verdi (`pacchetti.log`).
- `-race` (`CGO_ENABLED=1`): vedi «Esito».

## Mutazioni

A mano con `to-be-deleted-after-use/slice-145/muta.py` (testo cambiato, test mirati del pacchetto, file rimessi e impronte
SHA-256 confrontate alla fine: uguali). Log in `muta.log`, `muta-2.log`, `muta-3.log`. **33 valide: 30 uccise, 3
equivalenti, 0 vive.** Due al primo giro non compilavano (R7, W2: variabile non più usata), rifatte in forma che compila:
uccise. **B8** (controllo e scrittura senza il lucchetto della chiave) era **viva** al primo giro: il test della
concorrenza ora fa partire le 50 letture insieme (un canale), rifatta: **uccisa** (12 righe invece di 11); la stessa
mutazione la vede anche `-race`.

- **Uccise:** limite «>» invece di «>=» (R1); «primo» sempre vero (R2) o mai rimesso (R3); rifiutate contate (R4);
  richieste «future» tenute con l'orologio indietro (R5); finestra chiusa invece che aperta al bordo (R6); pulizia degli
  indirizzi tolta (R7); finestra d'audit «<=» (B1); orologio indietro ignorato (B2); finestra aperta prima della
  scrittura (B3, D-100: foto servita senza riga dopo un guasto); chiave senza indirizzo (B4), senza foto (B5), senza
  variante (B6); rifiuti per foto invece che per busta (B7); lucchetto della chiave tolto (B8); pulizia delle finestre
  tolta (B10); finestra mai guardata (B11); rifiuti con la chiave «ok» (B12); firma della foto storica di nuovo dopo la
  ricerca (S1) o tolta (S3); `slugDellaBusta` tolto (S2, test della 135); firma dell'artigiano storico dopo la ricerca
  (A1); limite mai applicato (W1); riga nel registro a ogni rifiuto (W2); limite per tutti invece che per indirizzo (W3);
  `fotoConcessa` tolto da ognuna delle rotte: `/r` (W4), `/foto` e `/thumb` (W5), `/lotto` (W6), artigiano per id
  (W7) e per numero (W8).
- **Equivalenti (3):**
  - **B9** (la pulizia toglie anche le finestre in uso): l'effetto è al più una riga in più se la pulizia capita fra la
    presa di una finestra scaduta e la sua scrittura (la lettura in corso scrive comunque prima di servire); mai una foto
    senza riga. Non provocabile da un test senza un gancio dentro il lucchetto.
  - **W9** (il controllo del limite dopo la scelta della variante in `fotoCliente`): la scelta non fa lavoro né
    scrive niente.
  - **W10** (`RifiutoPubblico` con «Foto non disponibile» al posto di `rispostaFotoPubblica(nil)`): le due risposte
    sono uguali byte per byte su queste rotte (stesse intestazioni dopo `Pagina` e `intestazioniPubbliche`, stesso
    corpo); il test confronta proprio questo.

## Esito

- `-race` (`CGO_ENABLED=1 -tags nodynamic`) su `TestFoto|TestRigaFoto|TestFirmaSbagliata` in `internal/ratelimit` e
  `internal/buste` e su `TestFotoPubblicheOltreIlLimite` in `internal/web`: verde (`race.log`).
- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check`: **verde al primo giro** (`check.log`): voci 353, chiuse 59, rosse 0,
  parziali 201, aperte 82, fuori v1 11; segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`.

## Cosa deve vedere il banco

- Rigiro con `sintetici-import`. Nessuno scenario manda più di una decina di foto da un indirizzo (ogni scenario ha il
  suo `{ip_cliente}`), quindi il limite non scatta mai: **tutte le risposte delle foto uguali allo standalone**.
- **Una differenza attesa, coperta da una riga nuova D-122 in `bench/deviazioni.json`:** `pagina-storica-rifiuti`, passo
  18 (`/audit?action=repair.public_photo_viewed`), `visibile:audit-total`: standalone «19 eventi», Go «9 eventi» (calcolati; **misurati nel banco s145a: 17 e 8**, vedi «Banco»).
  Conto (scenari HTTP prima di questo nell'ordine dei nomi; `lotto-pubblico` è `in_fondo` e gira dopo):
  `pagina-artigiano` 7 → 3 (passi 4, 5, 7; i rifiuti 8–11 sono della busta del 7), `pagina-cliente-foto` 7 → 4 (passi
  1–4), `pagina-storica-rifiuti` 5 → 2 (passi 9 e 11). **Ipotesi da verificare col banco:** la busta «1/26» dei vecchi
  link dell'artigiano è la busta 1 (altrimenti i rifiuti 8–11 sono una riga in più, Go «10 eventi»), e il passo 11
  (`%2E%2E`) scrive la sua riga nello standalone. Se i numeri misurati sono diversi, si corregge la riga con quelli
  misurati dopo aver capito la differenza.
- Le pagine `/audit` filtrate su `repair.legacy_public_denied` e `repair.legacy_public_viewed` (passi 19 e 20) non
  cambiano: l'ordine della firma non tocca quelle righe.

## Limiti

- Finestre e conteggi in memoria, per processo (come il limite ai tentativi): un riavvio li azzera.
- Il limite è per indirizzo (con le regole di `clientip`: un IPv6 per /64): un indirizzo condiviso da molti clienti
  divide le 600 richieste; un attaccante con molti indirizzi no (come per il limite ai tentativi).
- La riga «denied» tiene la foto e la variante del primo rifiuto della finestra: gli altri rifiuti dello stesso quarto
  d'ora non lasciano traccia (scelta proposta, sopra).
- Righe «ok» con la stessa foto da `/r` e da `/stato`: la seconda rotta non lascia la sua riga (stesso pubblico) e la
  riga dice `photo_id` della prima.

## Domande (per il coordinatore)

1. **Numeri:** 600 richieste al minuto per indirizzo e finestra d'audit di 15 minuti. **Raccomandazione:** tenerli.
2. **Rifiuti:** una riga «denied» per busta, pubblico e indirizzo ogni 15 minuti (non per foto). **Raccomandazione:**
   tenerla: è l'unico modo per cui il disco non dipenda da quanti id inventa chi ha un link valido.
3. **Variante nella chiave:** foto intera e miniatura due righe. **Raccomandazione:** tenerla (la riga dice cosa è
   uscito).
4. **Risposta oltre il limite:** il 404 «Foto non disponibile», senza riga d'audit, con una sola riga nel registro del
   processo per indirizzo e sforamento. **Raccomandazione:** tenerla (D-05).

## Per il manuale

Riga (145) aggiunta in `docs/manuale/da-scrivere.md`, sezione della pagina del cliente: al più 600 foto al minuto dallo
stesso indirizzo, oltre «Foto non disponibile» per quel minuto; nel registro attività una riga per foto vista ogni quarto
d'ora per chi la guarda, non a ogni apertura.

## Revisione

Revisore Opus (sottoagente del coordinatore), 03/12/2026. **Nessun rilievo ALTO né MEDIO.** D-100 tiene: la finestra si
apre solo dopo una `Registra` riuscita, il lucchetto per chiave tiene insieme controllo e scrittura, la pulizia non toglie
finestre in uso, l'orologio indietro non copre (riga in più), un riavvio dimentica (riga in più); la chiave «ok» ha busta,
foto (AUTOINCREMENT: nessun id riusato), variante **servita**, pubblico e indirizzo, quindi due foto o due uscite diverse
non condividono la riga. L'indirizzo è `clientip.Di` sia nel limite sia nella riga (X-Forwarded-For solo dietro un vicino
privato, come il resto dell'app). Tutte e sette le rotte delle foto pubbliche passano da `fotoConcessa`; il rifiuto è
identico al 404 di una foto che non c'è. Firma prima del database: in `LeggiFotoStorica` e in `apriArtigianoStorica`
non c'è più nessuna lettura prima della verifica. Banco: la riga D-122 è coerente con gli scenari (passi contati da 0;
conti 7→3, 7→4, 5→2 rifatti a mano; il livello browser gira alla fine e non tocca il passo 18); restano le due ipotesi
già scritte sopra.

- **BASSA, corretto (test):** il limite per *indirizzo del cliente* non era provato: con `r.RemoteAddr` al posto di
  `clientip.Di(r)` il test restava verde (ogni browser di prova ha la sua connessione, quindi la sua porta). In
  `TestFotoPubblicheOltreIlLimite` un secondo browser con lo stesso X-Forwarded-For, altra connessione: rifiutato.
- **BASSA, corretto (test):** pubblico e variante servita nella chiave non erano provati (mutazioni vive). Nuovo
  `TestRigaFotoChiavePubblicoEVariante`: la stessa foto dallo stesso indirizzo come cliente e come artigiano lascia due
  righe; una miniatura chiesta quando non è pronta esce intera (riga «full») e, quando poi esce davvero, scrive la sua
  riga «thumb» (con la variante *chiesta* nella chiave la miniatura uscirebbe senza la sua riga).
- **BASSA, non corretto (nota):** con il database guasto e una firma sbagliata la risposta passa da 500 a 404 (prima la
  ricerca falliva prima della firma). È l'effetto voluto dell'ordine nuovo; nessun'altra risposta cambia.
- **BASSA, non corretto (nota):** le finestre d'audit e le voci del limite crescono col numero di indirizzi diversi, non
  senza fine: durano al più 15 minuti (righe) e un minuto (limite). Chi ha un link valido e molti indirizzi (molti /64
  IPv6) crea una finestra e una riga per richiesta, come prima della slice; il limite per indirizzo non lo frena (stesso
  limite dichiarato del limite ai tentativi).
- **BASSA, non corretto (da allineare):** l'inventario (riga D-122) registra già i numeri come decisi dal coordinatore
  il 03/12, mentre questa ricevuta, la nota 12 di `docs/domande-aperte.md` e i commenti di `ratelimit.go` e
  `foto_righe.go` dicono ancora «da confermare dal coordinatore».

**Mutazioni del revisore** (`to-be-deleted-after-use/slice-145/muta-rev.py`, log `rev-muta.log`; file rimessi, impronte
uguali): **19 valide, 18 uccise, 1 equivalente, 0 vive** (3 vive al primo giro, uccise dai due test sopra).

- **Uccise:** finestra d'audit accorciata (V1); finestra aperta anche quando la riga non si scrive (V3, D-100); variante
  chiesta invece che servita nella chiave (V4) e pubblico tolto dalla chiave (V5), uccise dal test nuovo; busta tolta
  dalla chiave (V6); finestra del limite a 30 s (V7); limite senza pulizia propria (V8); `RemoteAddr` invece di
  `clientip` (V9, uccisa dal test rafforzato); `http.NotFound` al posto del 404 della rotta (V10, D-05); busta revocata
  servita (V11); numero scritto non della busta (V12, 135); `inUso` mai segnato, finestre mai pulite (V13); pulizia
  delle finestre ogni ora (V14); pubblico artigiano sui link storici del cliente (V15); pulizia del limite che toglie
  indirizzi ancora sotto il limite (V16); rifiuto di una foto trovata ma nascosta scritto «ok» (V17); `slugDellaBusta`
  tolto (V18); indirizzo nel registro del processo (V19).
- **Equivalente:** V2 (`!scritta.IsZero()` tolto da `nellaFinestra`): con l'ora zero `adesso.Sub` satura al massimo e
  la riga non copre comunque.

Dopo le correzioni: `-race` su `TestFoto|TestRigaFoto|TestFirmaSbagliata` (`ratelimit`, `buste`) e
`TestFotoPubblicheOltreIlLimite` (`web`) verde; `scripts/check` verde (`rev-check.log`): voci 353, chiuse 59, rosse 0,
parziali 201, aperte 82, fuori v1 11; segreti e dati veri OK.

## Banco (03/12/2026)

- **s145a**: HTTP 93 scenari, 1379 passi, 1 inattesa (`pagina-storica-rifiuti[18]`: misurati standalone «17 eventi», Go
  «8 eventi», non i 19/9 calcolati); browser 42 scenari, 4 inattese e 1 errore, tutte su `storico-correzioni`
  (telefono), `500 GET /repairs/90` dello standalone con `Database busy` (nota 8).
- **s145b** (unico rigiro, dopo aver corretto la riga D-122 di `bench/deviazioni.json` con i valori misurati): HTTP
  verde (93 scenari, 0 inattese); browser 55 inattese e 1 errore, tutte di `provider-telegram` (desktop), `500 GET
  /audit` dello standalone con `database is locked` (nota 8).
- In tutti e due i giri: **il Go mai 5xx**, nessuna differenza inattesa sugli scenari delle foto pubbliche, nessuna foto
  rifiutata dal limite.
- Passo 18 misurato: `pagina-artigiano` 7 → 3 e `pagina-cliente-foto` 7 → 4 come calcolato; `pagina-storica-rifiuti`
  **3 → 1** (non 5 → 2): i passi 9 e 10 (`/foto/1_26`, `/thumb/1_26`) non scrivono righe in nessuna delle due app,
  perché la busta 1 ha il codice Flask revocato dalla preparazione dei dati. Le due ipotesi sono confermate: «1/26» è la
  busta 1, e il passo 11 `%2E%2E` scrive una riga nello standalone (dedotto dall'ordine degli orari).
- Copertura con l'esito s145b: chiuse 242, rosse 0. Memoria minima ~28,6 GiB, guardia mai scattata.
