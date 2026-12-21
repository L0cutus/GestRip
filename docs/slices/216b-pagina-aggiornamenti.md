# 216b — La pagina «Aggiornamenti» del titolare (T5.3, D-226)

- **Via:** via del 21/12/2026 dell'Orchestratore (tetto 5, solo Opus); 5ª e ultima slice del giro. Il perimetro è
  quello della **D-226** (216 divisa in 216a e 216b). Le differenze sono state mandate al coordinatore prima del codice
  e approvate, registrate nella D-226:
  1. link alla 215a solo con un aggiornamento da disfare;
  2. la sottopagina della 215a passa alla scheda nuova;
  3. mutante C11;
  4. i banner portano alla pagina;
  5. tempo massimo.
- **Decisioni:**
  - **D-226**, con le aggiunte del coordinatore del 21/12:
    - controllo acceso o spento con il motivo;
    - ultimo controllo, un campo solo in memoria;
    - spazio di copie e messi da parte, con la data di cancellazione.
  - S-e (indirizzo del server solo «impostato / non impostato») e S-f (versioni tenute in una riga): seguono la
    raccomandazione; il coordinatore le porta a Stefano.
  - Confermate dal coordinatore:
    - una `messi-da-parte` o `scambio-prima` che non è una cartella vera non si conta;
    - per quella c'è una riga Warn nel registro, una sola volta per nome finché `serve` resta acceso.
- **Voci:** nessuna voce dell'inventario si chiude.
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Regole e testi in `docs/SVILUPPO.md`, sezione «Pagina Aggiornamenti (slice 216b, D-226)».

**Rotta e menu.** `GET /settings/aggiornamenti`, solo titolare, in sola lettura: nessun pulsante, nessuna scrittura,
nessuna richiesta all'aiutante, nessuna riga d'audit per la visita. Scheda nuova del menu «Aggiornamenti», solo Go,
dopo «Backup»; la sottopagina della 215a apre ora questa scheda.

**Cosa mostra:**
- la versione e il canale;
- il server: solo «impostato / non impostato»;
- se il controllo giornaliero è acceso, o perché è spento;
- l'ultimo controllo, in tre categorie e mai con il messaggio d'errore (`Controllore.Ultimo`, in memoria);
- la versione nuova pronta;
- l'ultima operazione del giornale e l'ultimo scambio di `stato.json`, in parole;
- le versioni tenute in `releases/`, con quella in uso;
- lo spazio di copie e messi da parte, con la data di cancellazione uguale a quella del banner (`messaDaParteDi`);
- il link «Torna alla versione di prima», solo se c'è un aggiornamento da disfare.

**Banner.** I banner dell'aggiornamento disponibile e dei messi da parte hanno in fondo il link alla pagina; il testo
resta uguale.

**Letture a tempo** (`entro`, stessa costante della 215a). Ogni parte gira con il suo tempo massimo e un `recover`: un
panic dà «non riuscita» per quella parte e una riga nel registro, e non ferma `serve`. Se il tempo scade, la pagina lo
dice (anche «Torna alla versione di prima: non controllato») e mostra il resto.

**Spazio:**
- non segue i collegamenti simbolici;
- ignora i file che spariscono durante il conto;
- i file con più collegamenti fissi si contano a parte («N file in comune con altri file»);
- nei messaggi non mette mai percorsi: l'errore intero va solo nel registro.

**Copia isolata.** La pagina c'è, con il controllo spento «copia isolata». Releases e `stato.json` della macchina non si
leggono, e non c'è il link al torna-indietro.

**C11** (dalla 216a). L'aggancio `opzioniServe.fileStato` vale solo nei test; un test prova che `serve` passa davvero le
voci dei messi da parte a banner e pagina.

**Fuori dalla pagina, comportamento invariato:**
- `UltimoControllo` è scritto dal lavoro dopo `segna`;
- `Pulitore.Voci()` e `Voce.NonPrimaDel()` (da cui parte `Cancellazione`, stesso risultato);
- `aggiorna.VersioniInstallate` usa lo stesso riconoscimento della potatura;
- la riga di registro «controllo spento» di `serve` è identica a prima.

## Test
Rossi prima del codice:
- web: `TestPaginaAggiornamenti`, `…Vuota`, `…PartiMancanti`, `…SenzaDipendenza`, `…SenzaGruppi`,
  `TestBannerPortanoAllaPaginaAggiornamenti`;
- cmd: `TestPaginaAggiornamentiDiServe` (nessuna scrittura né riga d'audit, date uguali al banner),
  `…SenzaAggiornamenti`, `…Illeggibili` (nessun percorso nella pagina), `…TempoScaduto`, `…ScadeConAttesa` (attesa
  vera e goroutine finita), `…Panico`, `…CopiaIsolata`, `…UnaRigaPerNome`, `TestSpazioSiFermaAlTempo`,
  `TestSpazioFileCheSpariscono`, `TestSpazioCollegamentiEVociStrane`, `TestSpentoPerLaPagina`,
  `TestServeDaIMessiDaParteABannerEPagina` (C11), `TestServeDaLaPaginaAggiornamenti`;
- altri pacchetti: `TestUltimoControlloInMemoria`, `TestVociPerLaPagina`, `TestVersioniInstallate`,
  `TestFasciaInParole`.

Contro le mutazioni: `…CorrenteDiversa`, `…TornaIndietroEOre`, `TestEsitoDelControlloInParole`,
`TestUltimoControlloConVersionePronta`.

Test esistenti adattati: `guscio_test`, `ruoli_test` (riga OPS-20, come la 215a), `torna_indietro_test` (scheda
«Aggiornamenti»), `ripristino_linux_test` (copia isolata).

## Per il manuale
- In Impostazioni c'è una scheda nuova, «Aggiornamenti», che vede solo il titolare. Dalla pagina si guarda soltanto.
- Mostra la versione in uso, il canale, se il server degli aggiornamenti è impostato (senza indirizzo), e se il
  controllo giornaliero è acceso o perché è spento.
- Dice quando è stato fatto l'ultimo controllo, se c'è una versione nuova già scaricata e come sono andati l'ultimo
  aggiornamento o ritorno.
- Elenca le versioni tenute sul PC e quale è in uso.
- Mostra lo spazio occupato dalle copie e dai dati messi da parte, con il giorno in cui ciascun gruppo si cancella.
- Il link «Torna alla versione di prima» compare solo se c'è un aggiornamento da disfare.
- I banner «c'è un aggiornamento» e «dati messi da parte» portano a questa pagina.

## Revisione (sottoagente Opus, sola lettura)
**Nessun rilievo ALTA.**

MEDIA, tutte chiuse:
1. Goroutine senza `recover` (un panic avrebbe fermato `serve`): aggiunto il recover.
2. Percorsi assoluti nel messaggio dello spazio: ora c'è un testo fisso.
3. Un ENOENT durante il conto faceva cadere tutto: ora si ignora.
4. La riga di registro «controllo spento» era cambiata senza decisione: rimessa com'era.

BASSE chiuse:
- 5: «non controllato» quando il tempo scade;
- 6: «data non ancora calcolata»;
- 7: testo neutro sui collegamenti fissi, anche per le copie;
- 8: nella copia isolata non si mescolano le fonti;
- 9: numeri presi dalle costanti.

In lista: 10 (`giornale.Leggi` prova per un attimo il lucchetto, c'era già prima, come nella 215a).

## Mutazioni
**142** mutanti compilati (2 riscritti perché compilassero). Primo giro **109 uccisi**, 31 sopravvissuti, quasi tutti
buchi dei test: contesto della richiesta già finito, nomi giusti con voci sbagliate, altro database, cartelle e file che
spariscono o diventano collegamenti, tempo scaduto a metà, giornale risolto, ultimo controllo e versione pronta,
motivo sconosciuto, `serve` senza lavori, conti delle copie legati al loro id, data di Roma a cavallo della mezzanotte
UTC, testi vuoti. Chiusi con `cmd/gestrip/aggiornamenti_pagina_bordi_linux_test.go` e
`internal/web/aggiornamenti_pagina_bordi_test.go`. Finale **135 uccisi, 7 equivalenti** (`Lstat`→`Stat` su una voce
già regolare, ordinamento stabile sotto i 12 gruppi, ramo «Nessuna» del giornale, ramo `visibile` irraggiungibile,
Store prima di `segna`, `Voci` senza lucchetto visibile solo con `-race`, `IsDir()` sulle voci di ReadDir). Nessun
difetto del codice. Trovato un difetto di un test: in `TestSpazioCollegamentiEVociStrane` i nomi `dopo-…` avevano il
formato sbagliato, quindi quei casi non si provavano; ora li coprono i test nuovi con i nomi giusti. Impronte dei file
non di test uguali prima e dopo (`3f247952…`, `cd37658f…`).

## Banco
Giro intero verde **al primo giro**: istanza `grgo-s216b`, 32 minuti, memoria disponibile minima 24,2 GiB.
- HTTP: 133 scenari, 0 inattese, 0 errori.
- Browser: 62 scenari, 0 inattese, 0 errori.
- Nota 8 assente.

Il giro è stato fatto dopo le correzioni della revisione e il ritocco della riga Warn.

## Check
- Implementatore: verde al primo giro, sia prima sia dopo le correzioni.
- `scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO` dopo le mutazioni: uscita 0, copertura 353 voci,
  chiuse 299, rosse 0, parziali 23, aperte 20, fuori v1 11.

## In lista
- Un giornale risolto a mano compare come «operazione senza nome: risolta a mano» senza l'ora della risoluzione
  (mutazioni; da chiarire, non è un errore).
- Lucchetto provato da `giornale.Leggi` durante la visita (revisione, punto 10).
- Una lettura bloccata dal sistema (disco appeso): la pagina non la aspetta oltre il tempo massimo, ma la goroutine
  resta finché la lettura non torna (solo ragionato).
- **215b** (con 213b e T5.4): il pulsante del torna-indietro; la pagina lo collegherà da qui.
