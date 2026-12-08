# 174 — Password dimenticata: invio su Telegram o email, e avviso «password cambiata» (ACC-13, ACC-14)

- **Decisione:** piano T4.15 `~/Condivisi/GestRip-Go/piano-T4.15-bozza.md`, approvato da Stefano il 07/12/2026 (riga 174,
  scelte tecniche 1 e 8, risposta A). Via dell'Orchestratore dell'08/12 (ok diretto di Stefano), 3ª del giro. **Slice ad
  alto rischio**: paletti del coordinatore (nessun invio vero, solo bot finto e SMTP finto con dati inventati; revisione
  con attenzione al token e a chi riceve il link; ogni scelta su chi riceve il link o cosa vede chi lo chiede portata a
  lui prima di decidere).
- **Voci:** ACC-13 e ACC-14 ora con l'invio (prima «chiuse» per la copertura ma senza invio, incongruenza 3 del piano).
  D-166 e D-167 applicate; nessuna D nuova (ultima D-167; il testo della D-167 allineato dal coordinatore).
- **Modelli:** implementatore Opus (~267k token / ~95 min, mutazioni ~15, check ~10); revisione e mutazioni Opus (~126k /
  ~25 min); correzioni dopo la revisione dalla sessione principale. LSP: implementatore 2 usi (implementazioni di
  `RecuperoPassword`, chiamanti di `Reimposta`), revisore 3 (riferimenti di `MandaSubitoAlNegozio` e `canaleDellAvviso`,
  chiamanti di `avvisa`).
- **Decisioni del coordinatore (08/12, nessuna D):**
  - riga «failed» senza indirizzo interno (D-167): `{"address":"not_configured","channel":"none"}`;
  - **un link della console (`gestrip reset-link`) non manda l'avviso «password cambiata»** (la console non ha canale;
    chi la usa ha l'apparecchio in mano): **decisione del coordinatore, confermata da Stefano l'08/12/2026 come D-169** (slice 177); isolata in
    `canaleDellAvviso` (`internal/accounts/recupero.go`) e fissata da `TestAvvisoPasswordCambiata`;
  - nome del negozio illeggibile prima dell'invio: errore, link aperto e non mandato (scade in 30 minuti); nell'avviso il
    nome ripiega su «Negozio»; configurazione del canale illeggibile: «refused»;
  - riga del link e riga di registro in una transazione (nello standalone due scritture);
  - bot finto del banco non svuotato a ogni giro (il banco prende il link più recente; una richiesta nuova annulla i
    vecchi): resta la nota in SVILUPPO;
  - atteso nuovo in `telegram-acceso` («Apri la scheda: https://go-telegram.invalid:8443/repairs/23»): il Go con Telegram
    del banco ora ha `indirizzo_interno`.

## Cosa cambia

- `internal/uscita/manda_subito.go`: `Coda.MandaSubitoAlNegozio`, invio subito al negozio (chat del bot o mittente SMTP),
  **mai in coda**; esiti ridotti a ""/«not_configured»/«refused», mai le parole del provider; interruttori D-03/D-166.
- `internal/accounts/recupero.go`: interfaccia `ConsegnaSubito` (così `accounts` non importa `uscita`), `ConInvio`;
  `RichiestaDallaPagina` consegna come `deliver/3` (Telegram poi email), link su `indirizzo_interno` (D-28), `canale` sulla
  riga del link, righe «ok»/«failed» con gli esiti dello standalone; D-167 senza indirizzo interno. `Reimposta` legge il
  canale e, dopo il commit, manda in disparte l'avviso sullo stesso canale (`password_reset.notice`, attore «system»).
- `cmd/gestrip`: `recuperoDiServe` cablato in `serve`.
- Banco: segnaposto `{token_reset}` (token preso dal messaggio del bot finto e coperto in risposte, differenze ed errori);
  scenario `bench/scenari/reset-telegram.json` (solo Go, istanza go-telegram) `in_fondo`, dopo gli scenari `telegram-*`
  e prima di `sessioni-tutte`, che resta l'ultimo.
- **Dove passa il token:** solo nel testo dato a `MandaSubitoAlNegozio` (corpo di `sendMessage` o `DATA` SMTP verso il
  negozio). Nel database solo l'impronta SHA-256; nel registro e negli errori mai; la pagina risponde prima del lavoro,
  quindi nemmeno il tempo rivela se un canale è configurato. `TestTokenDelResetMaiFuori` controlla tutte le tabelle, la
  coda, il registro del processo e gli errori.

## Revisione

Nessun difetto di sicurezza su token e destinatari. 1 ALTA, 3 MEDIE, 4 BASSE.
- ALTA (banco, sistemata): `reset-telegram` girava prima di `telegram-acceso` e ne spostava i conteggi dei messaggi del
  bot finto: ora `in_fondo` (e `TestScenariInFondo` aggiornato).
- MEDIE (sistemate, tre test nuovi): avviso dopo la fine della richiesta (`context.WithoutCancel`), link non mandato col
  nome del negozio illeggibile, configurazione illeggibile → «refused». Le tre mutazioni vive ora muoiono (provate a mano).
- BASSE annotate: le goroutine in disparte non recuperano un panico (quelli del provider li recupera già `provaCon`);
  link mandato ma transazione dopo fallita → niente riga «ok» né avviso, come lo standalone; testo della D-167 (allineato
  dal coordinatore); atteso di `telegram-acceso` cambiato (approvato).

## Mutazioni

- Implementatore: 37 compilanti, 35 uccise; vive la 23 (`WithoutCancel`, ora uccisa dal test nuovo) e la 26 (controllo
  `Usabile` doppio, equivalente).
- Revisore: 21 compilanti, 17 uccise; vive M01, M13, M21 (ora uccise dai test nuovi) e M16 (lucchetto `aMano` attorno
  all'invio: la concorrenza non è testata, annotata).

## Banco

s174a **verde al primo giro**: HTTP 123/1612, 0 inattese (`reset-telegram` verde: richiesta, link nel bot finto, reset,
avviso); browser 55/110, 87 attese, 0 inattese; dopo-browser 1/4, 0 inattese; contaRegistro 18,4 s; 1803 s; memoria
minima ~36 GiB. Nota 8 assente. Nessun token `/reset/<43 caratteri>` nei file dell'esito né nei log del banco (grep).
Copertura con l'esito: 353, chiuse 283, rosse 0, parziali 16, aperte 43, fuori v1 11.

## Per il manuale

- Con «Password dimenticata?» il link arriva subito sulla chat Telegram del negozio; se Telegram non va, all'indirizzo
  mittente dell'email del negozio. Vale 30 minuti e una sola volta.
- Il link parte solo se il canale è acceso nella pagina «Provider di invio»: con i canali spenti non arriva niente.
- Senza `indirizzo_interno` nel file dell'apparecchio la pagina non manda niente.
- In questi casi resta sempre il comando `gestrip reset-link` sull'apparecchio.
- La pagina risponde sempre allo stesso modo e non dice mai se il messaggio è partito: lo dice il registro delle azioni.
- Dopo il cambio arriva «✅ Password del titolare cambiata», con ora e IP, sullo stesso canale del link. Se non l'ha
  cambiata il titolare, va controllato subito chi ha accesso a quel canale. Un link creato con `gestrip reset-link` non
  manda l'avviso (D-169, confermata da Stefano l'08/12/2026).
