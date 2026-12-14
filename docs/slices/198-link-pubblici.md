# 198 — Link pubblici: lotto che si spegne, link dell'artigiano revocabile, revoca del titolare che resta, noindex (D-189, D-190, D-191)

- **Decisioni:** D-189, D-190 e D-191 (Stefano, 14/12/2026, nel pannello del coordinatore: «ok per A-F» sul piano di
  sicurezza, cioè i consigli). Via **C-49** dell'Orchestratore (14/12, ordine 199 → 198 → 200). Piano:
  `~/Condivisi/GestRip-Go/piano-sicurezza-bozza.md`, punti 4.1, 4.5, 4.6 e 4.8 dell'analisi di Basalt / Hot Rod. Scelte
  tecniche e di dettaglio approvate dal coordinatore il 14/12 (sotto).
- **Non è parità:** è un indurimento solo del Go. Lo standalone non spegne mai il link del lotto, non revoca il link
  dell'artigiano, fa rinascere il link del cliente a ogni avviso e non manda X-Robots-Tag su /r/, /stato/ e /lotto/.
- **Voci:** nessuna voce cambia stato. Copertura col banco: 298 chiuse, 23 parziali, 21 aperte, 11 fuori v1, 0 rosse.
- **Modelli:** tutto Opus.
  - Implementazione e giro di correzioni (sottoagente): ~1,45M token in tutto, ~5 ore.
  - Review in sola lettura (sottoagente): ~200k token, ~5 min.
  - Mutazioni (sottoagente): vedi sotto.
  - Capo-slice (sessione del porting, ripresa su Opus 5.5): check, banco (tre giri completi e due prove del solo
    scenario nuovo), correzione dello scenario, ricevuta.
  - LSP: l'implementatore ha fatto 3 ricerche di riferimenti (link dell'artigiano), per il resto grep.

## Cosa cambia

### Lotto delle oreficerie (D-189)
- Il link `/lotto/<codice>` si spegne alla chiusura del lotto e comunque 90 giorni dopo l'ultimo invio (a 90 giorni
  esatti è già spento).
- A ogni reinvio il codice è nuovo e il vecchio smette di valere.
- **«Spegni il link»** per il titolare, sulla pagina del lotto e nel dettaglio dello storico, con conferma e riga d'audit
  `ready_lot.link_disabled`. Il dipendente non vede il pulsante. Un lotto spento a mano non si riaccende e non si
  reinvia; uno solo scaduto si reinvia con un codice nuovo (domanda 43 per Stefano: «Riaccendi con codice nuovo»?).
- Un link spento, scaduto o vecchio risponde con lo stesso 404 «Lotto non disponibile» di un codice che non esiste.
- **Solo l'impronta SHA-256** del codice nel database (`lotti_avviso.hash_token`). Il codice in chiaro esiste solo nella
  risposta all'invio e, nel reinvio, nel deposito in memoria fra «Prepara» e la registrazione. Le pagine interne del lotto
  non rimostrano più il link: dicono solo come sta («vale fino al …», «scaduto…», «spento dal titolare il …»).
- **Messaggi già registrati:** nel testo salvato dei messaggi WhatsApp il link del lotto diventa `…/lotto/…`
  (`db.MascheraLinkLotto`). Vale per le righe nuove, per quelle **già nel database** (la migrazione cambia il loro testo)
  e per quelle importate dallo standalone. Si cambia **solo il link del lotto e nient'altro**: il resto del testo e il link
  `/r/` del cliente restano com'erano (D-196). Prima il codice valido si rileggeva dagli «📨 Invii registrati» della
  scheda di ogni busta del lotto, anche da un dipendente.
- **Reinvio toccato due volte:** se nel frattempo un altro ha già reinviato, il secondo tocco risponde «Prepara di nuovo
  il messaggio: niente è stato registrato.» invece di riaprire WhatsApp con un codice morto (`buste.ReinvioInVigore`).
- La visita che chiude un lotto completo mostra «Lotto completato» senza miniature (sarebbero 404).
- **Link vecchi importati (cambiamento visibile):** i lotti importati seguono le stesse regole. Un lotto chiuso o inviato
  più di 90 giorni prima arriva già spento: il link che l'oreficeria ha ricevuto dallo standalone smette di aprirsi
  (coordinatore, 14/12/2026).

### Link dell'artigiano (D-190)
- Contatore nuovo `buste.versione_link_artigiano` (solo Go). Il trigger `buste_link_artigiano_spento` lo alza quando la
  busta rientra (data di rientro nuova) e quando cambia artigiano o l'artigiano viene tolto; la prima assegnazione no.
- **«Revoca il link»** (titolare, scheda della busta) lo alza a mano, riga d'audit `repair.artisan_link_revoked`.
- Compatibilità: finché il contatore è 0 il Go firma ancora «g1.» con lo stesso MAC, e i link Phoenix (D-87) e Flask
  valgono come prima. Dalla versione 1 firma «g2.<v>.…» con la versione dentro il MAC (`hmac.Equal`), e i link Phoenix,
  Flask e g1 vengono rifiutati. La versione si controlla nella stessa query della pagina.
- Al rientro smettono di valere i link già mandati; la scheda ne mostra subito uno nuovo, della versione dopo.
- La consegna al cliente e un rientro cancellato non spengono il link.

### Link del cliente revocato dal titolare (D-191)
- Colonna nuova `buste.token_pubblico_revocato_dal_titolare` (0/1, solo Go), scritta a 1 solo da «Revoca link» del
  titolare e riportata a 0 da «Genera nuovo link».
- Con 1, un avviso (popup, annuncio di ritiro, pannello QR) parte **senza link** e chi lo manda vede «Avviso senza
  link: link revocato dal titolare.». Il segnaposto `{link}` sparisce senza testo al suo posto (in lista sotto).
- **Revoche che non sono del titolare:** quella automatica per cambio di controparte (`revocaPerControparte`) e **le
  revoche importate dallo standalone non contano come revoche del titolare** (colonna a 0): il link rinasce al prossimo
  avviso, come prima. La scheda dice «revocato: al prossimo invio ne nasce uno nuovo». Un cambio di controparte su un
  link già revocato dal titolare lascia il segno a 1.
- Email «pronta» e Telegram: la revoca del titolare taglia già i due canali del cliente (`tagliaCanali`, cioè
  `cut_off/2` dello standalone: email del cliente tolta, iscrizioni Telegram spente), quindi dopo la revoca non hanno
  destinatario. I due rifiuti (`link_revoked`, `ErrTelegramLinkRevocato`) restano come difesa (coordinatore, 14/12/2026:
  la sua richiesta di farli partire senza link era superata da questo).
- Un link solo scaduto si rinnova come prima.

### noindex
- `X-Robots-Tag: noindex, nofollow` su tutte le risposte di `/r/`, `/stato/` e `/lotto/`, compresi i 404 e i redirect
  (filtro `conNoindex` in `internal/web/limiti.go`). Le foto (un segmento «foto») restano con le intestazioni dei media,
  come per l'artigiano e le garanzie.

### Migrazione `0031_link_pubblici.sql`
- `lotti_avviso.token` → `hash_token`, con i codici già salvati convertiti in impronta da una funzione SQL registrata
  da Go (`internal/db/sha256_sql.go`); testo dei messaggi mascherato con `gestrip_maschera_link_lotto`.
- Colonne nuove `link_inviato_il` e `link_spento_il` sui lotti, `versione_link_artigiano` e
  `token_pubblico_revocato_dal_titolare` sulle buste, trigger `buste_link_artigiano_spento`. Le colonne e il trigger sono
  registrati come solo Go nella mappa dell'import; l'import ha le traduzioni `Impronta` e `SenzaCodiceLotto`.

## Test
- `internal/db/link_pubblici_test.go`: migrazione (impronte, maschera, colonne, trigger).
- `internal/buste/link_pubblici_test.go`: 90 giorni prima e dopo, chiusura alla consegna (`TestLinkLottoSpentoAllaChiusura`)
  e alla visita (`TestLinkLottoChiusoAllaVisita`), spegnimento, reinvio; versione dell'artigiano, rientro, cambio di
  artigiano, link Phoenix, Flask e g1 dopo la revoca; avviso dopo la revoca del titolare, dopo il cambio di controparte
  (`TestAvvisoDopoIlCambioDiControparte`) e dopo la scadenza; `TestInvioLottoMascheraIlCodice`.
- `internal/web/link_pubblici_test.go`: dipendente rifiutato sui pulsanti, 403 senza CSRF, audit, flash dell'avviso
  senza link, noindex sì e no; `TestSpegniLinkLottoDalloStorico`; `TestReinvioLotto` (tocco su un codice superato).
- Importer `TestTraduzioniDeiLinkDeiLotti`; banco `TestCoperturaD191`, `TestAttesoGo`.
- Circa 30 file di test adattati (colonna rinominata, testo del lotto, link che rinasceva, permessi delle rotte nuove).
- Alcuni test web del primo giro e `TestTraduzioniDeiLinkDeiLotti`, `TestAttesoGo` e i casi in più di `TestCoperturaD191`
  sono stati scritti dopo il codice e non si sono visti rossi; gli altri sì.

## Review (sottoagente Opus, sola lettura, sul codice del primo giro)
- **ALTA, corretta:** la revoca per cambio di controparte scriveva la stessa colonna di «Revoca link»: dopo un cambio di
  controparte il link non rinasceva più e l'avviso diceva falsamente «revocato dal titolare». Adesso c'è la colonna del
  titolare.
- **MEDIA, corretta:** il codice del lotto restava in chiaro nel testo dei messaggi e si vedeva nella scheda. Adesso è
  mascherato.
- **MEDIA, corretta:** «Spegni il link» non si raggiungeva dall'interfaccia per un lotto già inviato. Adesso è anche nello
  storico.
- **BASSE, corrette:** miniature rotte alla visita che chiude il lotto; test della chiusura che accettava due rami;
  secondo tocco sul reinvio con un codice morto; testo del manuale 07 su Telegram; attesa del Go sul noindex nel banco.
- **BASSA, in lista:** testo dell'avviso monco senza link (sotto).

## Mutazioni
- 25 in tutto, tutte compilano e tutte uccise alla fine (sottoagente Opus, ~182k token, ~75 min quasi tutti di test).
  Le scrive e le annulla lo script `mutazioni/muta.py` nella cartella della slice; i file di produzione sono tornati
  identici, controllati con md5 del diff e dei due file nuovi.
- Toccano: confini dei 90 giorni (query e `StatoLink`), chiusura, spegnimento, reinvio e sua impronta, `ReinvioInVigore`,
  maschera (codice, migrazione, import), trigger del contatore, versione dell'artigiano nella query e nella firma, segno
  della revoca del titolare, esclusione delle foto dal noindex, `coperturaD191` e `atteso_go`.
- Al primo giro ne sono sopravvissute 3, tutti buchi dei test e non difetti del codice:
  - M09, `ReinvioInVigore` che ignora lo spegnimento: la uccide `TestReinvioInVigore` (nuovo);
  - M18, la versione fuori dall'HMAC, e M19, un `g2.0.` accettato: le uccide `TestVersioneArtigianoNellaFirma` (nuovo),
    che riscrive un `g1.` valido come `g2.1.` dopo la revoca e come `g2.0.` a versione 0.

## Banco
- **s198a** (codice prima della review, 33 min, memoria minima 22,7 GB): HTTP verde. Browser rosso solo sullo scenario
  nuovo `link-pubblici`, fase «cliente», per un errore dello scenario: cercava «mostrato una volta», ma il titoletto è in
  maiuscolo per il CSS e `innerText` lo restituisce così. Corretto il confronto in `banco.mjs` (senza maiuscole), provato
  da solo su un'istanza pulita (s198e): verde.
- **s198b** (codice finale, 33 min): HTTP verde. Browser con 11 differenze inattese, solo in `sfondo` e `tentativi` sul
  desktop: è la **voce 31** di `docs/domande-aperte.md`, dal lato Go, ricomparsa e per la prima volta anche su
  `tentativi` (8 tentativi al posto di 5). Prove conservate in `to-be-deleted-after-use/slice-198/esito-s198b/`.
- **Prova che non viene dalla 198** (richiesta del coordinatore): `git diff --stat` e un grep sul diff mostrano che la
  slice non tocca la coda delle foto, gli handler delle foto delle buste, le loro attese né il limitatore. L'unico file
  vicino, `internal/web/limiti.go`, aggiunge solo il filtro `conNoindex`, che mette un'intestazione sulle risposte di
  /r/, /stato/ e /lotto/ e lascia passare tutto il resto senza cambiarlo. In `banco.mjs` cambiano solo `lottiReinvio`, la
  funzione nuova `linkPubblici` e l'elenco degli scenari; `sfondo` e `tentativi` non sono toccati. In s198a, con lo
  stesso codice dell'app, i due scenari erano verdi.
- **s198c** (codice finale, istanza nuova, 31 min, memoria minima 22,7 GB): BANCO VERDE (132 scenari, 1766 passi, 0
  inattese) e BANCO BROWSER VERDE (60 scenari, 0 inattese, 0 errori). È il suo esito che passa a `scripts/check`.
- Pubblicata con il via C-49 e l'ok del coordinatore (14/12): s198c verde, voce 31 aggiornata, la misura della voce 31
  è un lavoro a parte dopo la 200.
- Dopo s198c sono cambiati solo test e documenti, controllati con un md5 del diff del codice di produzione.

## Per il manuale
- Il link mandato all'oreficeria vale 90 giorni e si spegne da solo quando il lotto si chiude. Il titolare può spegnerlo
  prima con «Spegni il link», dalla pagina del lotto o dallo storico.
- Reinviare un lotto crea un link nuovo: quello mandato prima smette di valere. GestRip non rimostra il link dopo l'invio.
- Il link dell'artigiano smette di valere quando la busta rientra o passa a un altro artigiano; il titolare può spegnerlo
  con «Revoca il link» nella scheda.
- Se il titolare revoca il link del cliente, gli avvisi partono senza link finché lui non tocca «Genera nuovo link».
- Le pagine pubbliche chiedono ai motori di ricerca di non comparire fra i risultati.
- Capitoli 07, 08 e 09 aggiornati. Le figure del cap. 09 (storico del lotto, pagina del lotto) sono da rifare (in lista).

## In lista
- Testo dell'avviso senza link: il segnaposto `{link}` sparisce senza un testo al suo posto, e una frase come «da questo
  link: {link}» resta monca. Il coordinatore chiederà a Stefano se vuole un testo sostitutivo («chiedi in negozio»).
- Domanda 43 (`docs/domande-aperte.md`): «Riaccendi con codice nuovo» per un lotto spento per errore.
- Figure del manuale `09-storico-lotto` e della pagina del lotto da rifare.
- Al reinvio il link vecchio muore al tocco su «Apri WhatsApp», anche se poi il messaggio non parte; «Togli dalla lista»
  non lo ripristina (il manuale lo dice).
- `LinkArtigiano` e `RisolviLinkArtigiano` leggono la versione fuori dalla transazione del sollecito: una corsa con la
  revoca è possibile ma trascurabile.
- Il trigger `buste_link_artigiano_spento` va ricreato se una migrazione futura ricostruisce la tabella `buste`.
- Voce 31 (`sfondo`, ora anche `tentativi`): misura a parte dopo la 200, prove in `slice-198/esito-s198b/`.
