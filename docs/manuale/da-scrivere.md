# Da scrivere nel manuale

Elenco una tantum (03/11/2026) dei comportamenti visibili a chi usa GestRip, decisi prima della regola
«Per il manuale» nelle ricevute (D-49…D-64 e la T4.3). Da qui parte la prima slice del manuale (fine
della T4.4). Ogni riga dice dove è decisa; quelle segnate *(da fare)* descrivono come sarà il programma
quando la tappa indicata sarà fatta: nel manuale vanno solo quando il codice c'è.

Si toglie una riga quando è passata in un capitolo; il file sparisce quando è vuoto. Le sezioni «Foto
(T4.3)» e «Stampe (T4.4)» sono passate nei capitoli 03, 04 e 05 con la slice 049, «Ricerca e QR» nel
capitolo 06 con la slice 055, la lista e la galleria (slice 056 e 057) nel capitolo 06 con la slice 059.
Le oreficerie e i lotti (slice 086–093) sono passati nel capitolo 09 con la slice 099 (il profilo del negozio, slice 087,
è passato nel capitolo 14). Il backup e il ripristino (slice
119–131) sono nel capitolo 11 con la slice 132, scritto dalle note di fine lavoro delle slice: qui non avevano righe; le
sue figure mancanti (i due passi della copia remota, il riquadro rosso, la copia isolata e la conferma del ripristino)
sono passate con la slice 196. Il cestino e la conservazione delle foto (righe 135–144b-bis, slice 134–144b)
sono passati nel capitolo 12 con la slice 146, e le loro figure mancanti (la riga a finestra scaduta con il rifiuto,
l'avviso della conservazione nel registro) con la slice 196; resta la nota sulle domande di conferma. Le vendite (slice 148–159) sono passate nel capitolo 13 con la slice 160, la pagina della garanzia
(T4.13, slice 161–167b) con la slice 168; le loro figure mancanti (la correzione, la revoca, la vendita a finestra
scaduta, il vecchio QR «…/g/…») con la slice 197, e restano le due della sezione «Vendite: figure mancanti».
L'amministrazione (profilo e impostazioni del negozio, accesso, utenti e inviti, password dimenticata, «Termina tutte
le sessioni», app sul telefono, informativa privacy, comandi da dare sul PC, import; slice 087, 117, 169–174 e la
sezione «Accesso (T1)») è passata nel capitolo 14 con la slice 177; dalla slice 197 ha anche le figure degli account
disattivati e della password dimenticata, e restano quelle della sezione «Amministrazione: figure mancanti». La pagina del cliente, gli avvisi su WhatsApp, email e Telegram, i testi dei messaggi, i provider di invio e
i promemoria automatici (slice 061–075 e 094–098, e le righe per il capitolo 07 delle sezioni «Numero della busta
ed etichette» e «Oreficerie») sono passati nel capitolo 07 con la slice 191; resta la riga dell'informativa privacy
(testo da riscrivere). Le sezioni «Numero della busta ed etichette» e «Oreficerie, per i capitoli 01 e 02», con
la nuova busta e la scheda delle tappe T1–T4.1 (slice 030–035, 053, 055a, 133), sono passate nei capitoli 01 e 02 con
la slice 192. Gli artigiani (anagrafica, consegne, etichette della consegna, rientro, giri, storico, solleciti e link
dell'artigiano; slice 076–085, 096 e 097b) sono nel capitolo 08 con la slice 193, scritto dalle ricevute e dal codice:
qui non avevano righe. Gli aggiornamenti e i modelli dell'AI (versione e pacchetto firmato, canali, pagina
«Aggiornamenti», «Aggiorna stanotte», ritorno e rientro automatici, «Torna alla versione di prima», «Torna indietro
stanotte», comandi del tecnico e dei modelli; slice 202–216b, 223 e console del giornale) sono passati nel capitolo 15
con la slice 218a, scritto dalle note «Per il manuale» delle ricevute e dal codice: qui non avevano righe. Restano la
riga delle due regole provvisorie e le figure (sotto).

## Aggiornamenti: regole da confermare (slice 218a) *(capitolo 15)*

- S-a/S-d da confermare (D-231, D-232): il ritorno alla versione di prima solo di notte, e la parola di
  conferma. Stanno tutte e due **solo** nel riquadro «Quando si può tornare indietro e con quale parola» del
  [capitolo 15](15-aggiornamenti-e-modelli.md#quando-e-con-quale-parola): se cambiano, si cambia quel riquadro e questa
  riga, nient'altro.

## Aggiornamenti: figure mancanti (218b) *(capitolo 15)*

*Decisione del coordinatore (22/12/2026, D-232, 218b ridotta): la 218b fa sul Go dei backup di `banco manuale` (lavori
automatici spenti) le figure 15.1–15.4: «Risolta a mano da chi ti aiuta con GestRip», «Decaduta: …», «Ultimo scambio dell'aiutante»
dopo un ritorno automatico e «Adesso non c'è un aggiornamento da disfare.». Le altre restano qui sotto.*

*Da rifare (slice 279, D-277), insieme al banco della parte C della D-269: le figure 15.1–15.4 mostrano ancora «il tecnico», mentre le
pagine adesso dicono «chi ti aiuta con GestRip».*

### 218c: Go con i lavori automatici, da decidere in un via a parte

Si possono fare con il programma vero, ma servono un Go del banco acceso **senza** `-senza-lavori-automatici` (senza,
la pagina non offre né «Annulla» né il modulo del ritorno e la pulizia non parte), una versione vera (un `gestrip`
compilato con `-ldflags …versione.Versione=…`, più quello della versione di prima per il controllo del marcatore),
`/opt/gestrip` e lo stato dell'aiutante montati, la copia di prima fatta con `db.CopiaPerIlRitorno`:

- la pagina «Aggiornamenti» intera senza versione nuova (righe in alto, «Versioni tenute», riquadro dello spazio): sul Go
  dei backup le righe direbbero «sviluppo» e «i lavori automatici sono spenti», e lo spazio «La pulizia automatica qui è
  spenta»;
- la pagina con l'aggiornamento prenotato («Prenotato per stasera alle 23:00…», «Lascia il PC acceso stanotte»,
  «Annulla la prenotazione») e il riquadro con «Non partito stanotte: …»;
- il riquadro «⚠ Dati messi da parte da un aggiornamento: cancellazione vicina» (lo scrive la pulizia all'avvio);
- la pagina «Torna alla versione di prima» con la tabella dei conteggi, «Da sapere», «Quando si può fare» e il riquadro
  «Torna indietro stanotte» con il campo della parola;
- la stessa pagina con il ritorno prenotato e «Annulla la prenotazione», e con «C'è già prenotato l'aggiornamento…»;
- il riquadro «Torna indietro stanotte» nella pagina «Aggiornamenti».

Da decidere anche: «stasera»/«domani sera» e «Quando si può fare» dipendono dall'ora del giro.

### Restano a parole

- la pagina con una versione pronta e il riquadro «Aggiorna stanotte» con il pulsante, e il riquadro azzurro «⬆ C'è un
  aggiornamento di GestRip»: il controllo degli aggiornamenti non parte senza una chiave fidata nel programma
  (`pacchetto.chiaviFidate` è vuota fino alla D-201, e nessuna opzione la cambia);
- «I conteggi non si mostrano: la copia di prima è cambiata durante la lettura…»: succede solo se la copia cambia mentre
  si contano le righe, e non si prepara prima;
- il messaggio «GestRip non parte: …» del giornale fermo e i comandi della console: non sono pagine.

## Informativa privacy (slice 065) *(fatta: testo nuovo con la slice 176, D-235)*

- Informativa privacy (065): il link «Informativa privacy» in fondo alla pagina del cliente apre
  l'informativa con i dati del negozio (ragione sociale, P.IVA, sede e contatti presi dalle impostazioni
  del negozio, solo quelli scritti). «🖨 Stampa per esporre in negozio» la stampa su un foglio A4 con il
  QR che porta alla pagina *(passata nel capitolo 14 con la slice 177; testo nuovo con la slice 176, D-235; resta da provare la stampa su un solo foglio A4)*.

## Cestino e conservazione: figure mancanti (slice 146) *(capitolo 12)*

*Decisione del coordinatore (12/12/2026, slice 193–194; aggiornata il 13/12/2026 con la slice 196, via C-42): le figure
che il banco non sa preparare restano a parole. Dalla 196 il banco prepara quelle dei capitoli 11 e 12, con il programma
vero, su due Go in più accesi solo da `banco manuale` (una copia dei dati con la chiavetta configurata che manca, una
busta buttata 45 giorni prima con le funzioni del programma e la riga d'avviso della D-130 scritta con il registro del
programma; una copia ripristinata da un backup vero) e un server SFTP finto: docs/SVILUPPO.md, «Schermate del manuale».
Dalla 197 (13/12/2026, via C-42) gli stessi due Go preparano anche figure dei capitoli 08, 13 e 14 (una consegna rimasta
aperta, una vendita a finestra scaduta, un account disattivato, un link della password dimenticata); restano a parole
solo le figure elencate sotto, ognuna con il motivo.*

Le domande di conferma («Spostare la busta…», «Riportare questo elemento…», «Eliminare definitivamente…») sono finestre
del browser e non si fotografano: il capitolo le cita.

## Vendite: figure mancanti (slice 160 e 168) *(capitolo 13)*

Figure del capitolo 13 che restano a parole: il foglio del documento di cortesia (è un PDF scaricato, non una pagina:
il browser delle schermate fotografa solo pagine); le domande di conferma, che sono finestre del browser.

## Amministrazione: figure mancanti (slice 177) *(capitolo 14)*

Figure del capitolo 14 che restano a parole: l'avviso «✅ Password del titolare cambiata» (è un messaggio Telegram o
email, non una pagina di GestRip: sul banco arriva solo al bot finto, che non ha uno schermo da fotografare);
l'app installata sul telefono (serve l'indirizzo HTTPS del PC vero, T5); la pagina dell'informativa privacy (il testo è
da riscrivere, D-168); i comandi da dare sul PC, che non sono pagine; le domande di conferma, che sono finestre del
browser.

## Non per il manuale

D-50, D-51 (messaggi d'errore del server per le foto), D-55 (pulizia dopo un import), D-56 (indirizzi
non validi): dettagli tecnici, non cambiano l'uso di tutti i giorni.

Dalla slice 191 (capitolo 07), righe non passate nel capitolo:

- Slice 068, le righe scritte senza JavaScript nella descrizione, nelle note e nella risposta al cliente che si
  salvano come quelle con JavaScript: la riga stessa dice che non c'è niente da sapere per chi usa GestRip.
- Slice 071, l'indirizzo del servizio Telegram che si cambia solo dall'ambiente del servizio
  (`TELEGRAM_API_ENDPOINT`): riguarda chi installa, non chi usa le pagine.
- Slice 074, i nomi delle righe del registro (`repair.message_notice_not_queued`, `repair.quote_notice_not_queued`):
  il capitolo dice solo che nel registro attività resta una riga quando l'avviso al negozio non parte.
- Slice 075, D-85: il bot rimasto più di sei giorni senza messaggi riparte da capo con la lettura; non serve fare
  niente.
- Promemoria (slice 094–098), difetti non gravi copiati dal programma di prima, da tenere in lista e non spiegare:
  «1 busta storiche silenziate»; «da oltre N giorni» con il limite compreso; la descrizione del briefing tagliata
  con due misure diverse (emoji); «(21+)» e «…e altre ≥1»; un'ora salvata illeggibile che blocca ogni salvataggio
  finché non la si riscrive.

Dalla slice 192 (capitoli 01 e 02), righe e note non passate nei capitoli:

- Slice 055a, il contatore dei numeri interni rimasto indietro (dati vecchi): «Genera busta» passa da solo al primo
  numero libero, e «Numero busta già esistente.» resta solo se anche quel numero è occupato, un caso che con un solo
  programma che scrive non succede. Il capitolo 01 dice solo che il numero interno lo dà GestRip.
