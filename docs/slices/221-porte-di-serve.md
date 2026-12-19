# 221 — Porte di `serve` fuori dalle porte effimere (D-218)

- **Via:** via del 19/12/2026 dell'Orchestratore (tetto 5), 3ª slice del giro. È una slice tecnica in lista dalla 203,
  autorizzata dal coordinatore, che ha approvato il perimetro prima del codice.
- **Decisione:** **D-218** (coordinatore, 19/12/2026). Le porte predefinite diventano 27101 (interna) e 27102
  (pubblica). Una porta delle facce dentro l'intervallo effimero si **rifiuta**, come per i sidecar della 203. Si
  corregge anche la 47391 della ricevuta 111. Il PIANO in Condivisi l'ha corretto il coordinatore. Nessuna macchina ha
  `tailscale serve` puntato sulle porte vecchie e il Go non gira come servizio da nessuna parte.
- **Voci:** nessuna cambia stato.
- **Modelli:** tutto Opus. Implementatore, revisore e bozza del perimetro sono sottoagenti; check, banco e ricontrollo
  delle mutazioni li ha fatti il capo-slice.

## Il problema
47101 e 47102 stavano dentro l'intervallo delle porte effimere di Linux (`ip_local_port_range`, di solito
32768–60999). Mentre `serve` è fermo, per esempio a un riavvio o durante lo scambio della 211b, una connessione in
uscita di `tailscaled` o della prova di salute può ricevere dal kernel proprio quella porta, e `serve` non riparte.
I sidecar erano già su 27301–27304 con il rifiuto della 203.

## Cosa cambia
- **Porte predefinite:** 27101 e 27102, come costanti (`cmd/gestrip/main.go`). `internal/scambio.IndirizzoSalute`
  passa a `127.0.0.1:27101`; il test che lega le due porte c'era già.
- **Controllo all'avvio** (`controllaPorteDelleFacce`). Viene dopo segreti, giornale, configurazione e ascolto locale,
  e prima di volume cifrato, database e facce. Vale anche con `-ascolto-non-locale`. L'intervallo si legge da `/proc`
  sotto la radice di sistema (`apparecchio.IntervalloEffimeroIn`), con ripiego su 32768–60999; nei test si può
  iniettare. Si rifiuta in quattro casi:
  - una porta di `-interna` o `-pubblica` dentro l'intervallo: «faccia interna (-interna 127.0.0.1:47101): la porta
    47101 sta fra le porte effimere del sistema (32768-60999), …: scegline una fra 1024 e 32767 o fra 61000 e 65535»;
  - un intervallo senza porte libere, con la variante della 203 «nessuna porta possibile»;
  - una porta vuota: «… manca la porta: scrivi HOST:PORTA, per esempio 127.0.0.1:27101»;
  - una porta uguale a quella di un sidecar del file dell'apparecchio: «… è quella del sidecar estrazione …: cambia
    una delle due».

  La porta 0 scritta passa: serve ai test, e SVILUPPO dice che in negozio non va usata.
- **`apparecchio.ControllaFuoriDalleEffimere`** è esportata. La usano `serve`, il controllo dei sidecar (stesso
  messaggio e comportamento di prima) e `ControllaPortaCandidato`.
- **Banco:** dentro i container il Go ascolta su `0.0.0.0:27101/27102` e il Caddyfile punta lì
  (`tools/banco/{istanza,gomanuale,gotelegram}.go`). Sull'host non è pubblicata nessuna porta.
- **Documenti:**
  - SVILUPPO: riferimenti aggiornati più la sezione «Porte di serve fuori dalle effimere (slice 221, D-218)»;
  - `docs/prova-dal-vivo-T1.md` e `docs/PIANO.md:773`;
  - `deploy/README.md`: vincolo per la T5.4 (tailscale serve su 127.0.0.1:27101, funnel su 27102). Dice anche che un
    intervallo effimero che copre tutto blocca ogni avvio, e quali sono le porte dei sidecar: 27301/27302, la 27303 di
    `-candidato`, la 27304 di BERT;
  - ricevuta 111: il comando usa la 27391, con una nota della 221. L'esito storico resta su 47391.

  Le altre ricevute storiche non sono toccate. Gli esempi 47xxx in `rete_test.go` e `faccia_test.go` restano: provano
  loopback e HSTS, non i valori predefiniti.

## Test
- **Rossi prima, con uno stub:**
  - `TestPorteDiServeDiDefaultFuoriDalleEffimere`;
  - `TestControllaPorteDelleFacce`: estremi 32767, 32768, 60999 e 61000 su tutte e due le facce,
    `-ascolto-non-locale`, intervallo 1024–65535, porta 0 anche con Primo 0, spazi liberi nel messaggio;
  - `TestServeRifiutaLeFacceDentroLeEffimere`: 6 casi, nessuna faccia aperta e nessun database creato.
- **Dopo la revisione**, rossi con la sola firma nuova:
  - porta vuota, interna non scomponibile con pubblica effimera;
  - `TestControllaPorteDelleFacceControISidecar`;
  - `TestServeControllaLePortePrimaDelVolume`: volume in chiaro finto, l'errore è quello della porta;
  - `TestServeLeggeLeEffimereDelSistema`: `/proc` finto, ripiego, `/proc` vero;
  - `TestServeRifiutaUnaFacciaSullaPortaDiUnSidecar`.
- **Test ritoccati:**
  - `rete_test.go:125`: porte 27101/27102 con l'intervallo iniettato;
  - `TestServeRifiutaLeFacceSullaStessaPorta`: resta su 47999 con l'intervallo 61000–61999 iniettato.

## Per il manuale
Niente: il manuale non cita le porte di `serve`.

## Revisione (sottoagente Opus, sola lettura)
- **ALTA:** nessuna.
- **MEDIA, corrette:**
  - la porta vuota passava;
  - mancavano i test dell'ordine rispetto al volume e della lettura vera di `/proc`.
- **Nota fuori perimetro, fatta perché banale:** la collisione fra un sidecar e una faccia.
- **BASSE, corrette:**
  - il controllo dei sidecar non duplica più la condizione;
  - il messaggio nomina l'opzione;
  - porte dei sidecar giuste nel README di `deploy/`;
  - ricevuta 111 ripulita.

## Mutazioni
- **Implementatore:** 11 su 11 nel primo giro. Poi le 6 del revisore e 3 sue, tutte uccise.
- **Capo-slice, ricontrollo:** 3 su 3 uccise (estremo basso, estremo alto, porta 0).

## Banco (giro ridotto, con il «memoria libera» del coordinatore)
- **Scenari:** 5 HTTP (accesso, healthz, assistente, telegram-acceso, garanzia-pagina) e 2 browser
  (assistente-ai-negozio, assistente-salva). Servono a vedere che Caddy instrada sulle porte nuove anche per Telegram e
  per la faccia pubblica.
- **s221a**, prima della revisione: 101 s, 0 inattese.
- **s221b**, dopo le correzioni: 110 s, 54 passi HTTP e 4 viste, 0 inattese.
- Memoria disponibile minima 24 GiB. Il diff del codice è identico prima e dopo il banco.

## Check
`scripts/check` verde.

## In lista
- La configurazione vera di `tailscale serve`/`funnel` e l'unità `gestrip.service` vanno alla T5.4, sulle porte
  nuove.
- Una macchina con `ip_local_port_range` che contiene 27101 rifiuta i valori predefiniti; il messaggio lo spiega.

## Misure dei sottoagenti
- **Bozza del perimetro** (Plan, Opus): circa 63k token, 2 minuti.
- **Implementatore** (Opus): circa 106k token e 8 minuti, poi circa 138k token e 6 minuti per le correzioni. LSP: 0
  chiamate.
- **Revisore** (Opus): circa 80k token, 2 minuti.
