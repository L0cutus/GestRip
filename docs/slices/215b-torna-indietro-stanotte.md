# 215b — «Torna indietro stanotte»: il ritorno alla versione di prima prenotato dal titolare (T5.3, D-231)

- **Via:** via del 22/12/2026 dell'Orchestratore (00:37, tetto 5, solo Opus), passato dal coordinatore; 3ª slice del
  giro. Perimetro mandato al coordinatore prima del codice e approvato come **D-231** (meccanismo unico con la 213b,
  D-228/D-229).
- **Decisioni (D-231):** A una prenotazione alla volta (aggiornamento o ritorno; una decaduta si sostituisce, una attiva
  dell'altra operazione no); B marcatore `sa: torna-indietro-2` controllato al POST e di notte; C audit
  `updates.rollback_booked` / `updates.rollback_booking_cancelled`; D ritorno solo di notte; E riquadro anche nella
  pagina Aggiornamenti. **S-a (solo di notte) e S-d (parola TORNA-INDIETRO) restano provvisorie** in attesa di
  Stefano: la parola sta solo in `tornaindietro.Parola`, la regola in `finestraDelRitornoPrenotato`
  (`cmd/gestrip/notte_ritorno.go`). Dubbi decisi dal coordinatore: parola esatta come in console; pulsante solo con i
  conteggi riusciti; ritorno offerto anche con il controllo degli aggiornamenti da internet spento; errori passeggeri
  rimandano, errori di forma fanno decadere; marcatore solo al POST e di notte.
- **Voci:** nessuna voce dell'inventario si chiude.
- **Modelli:** tutto Opus. Implementazione (tre giri), due revisioni indipendenti e mutazioni sono sottoagenti; check e
  banco li ha rilanciati il capo-slice.

## Cosa cambia
Regole in `docs/SVILUPPO.md`, sezione «Torna indietro stanotte (slice 215b, D-231)».

- **Pagina «Torna alla versione di prima»** (215a): solo titolare, POST con CSRF. Pulsante «Torna indietro stanotte»
  con il campo per la parola, solo quando l'anteprima dice che si può e i conteggi di cosa si perde sono riusciti; il
  modulo porta in campi nascosti il riferimento e la versione di prima visti dal titolare, e il POST rifiuta se sono
  cambiati («la situazione è cambiata: ricarica la pagina»). Avvisi della D-171, «stasera/domani sera alle 23:00», PC
  acceso, «Annulla la prenotazione». Se la versione di prima non dichiara il marcatore -2, il POST rifiuta con «il
  ritorno lo fa il tecnico» e il comando.
- **Prenotazione** `prenotazione.json` con operazione `torna-indietro` (riferimento, versione attuale e di prima, chi e
  quando); audit con i conteggi ricalcolati al POST.
- **`gestrip notte`** con l'operazione `torna-indietro` segue il percorso di `gestrip torna-indietro -conferma` nello
  stesso processo (`notteRitorno`, `ambienteDelRitornoNotte`): tetto prima della richiesta, prenotazione tolta appena il
  giornale è iniziato. Gli agganci nuovi (`finestra`, `controlloDelRitorno`, `dopoInizia`, `tettoPrimaDellaRichiesta`)
  restano vuoti per la console, che conserva testi e codici d'uscita (con «riprova» dove dalla console ha senso).
- **Destino:** decadono i rifiuti strutturali (`*decadenza`: riferimento o versione cambiati, file mancanti, WAL o
  `-wal`, permessi o proprietario della copia, rientro 214b, giornale fermo, copia cambiata durante il controllo,
  versione di prima che non si lancia, esce con errore, risponde in modo strano o con un'altra versione); rimandano le
  letture non riuscite per I/O o permessi, il marcatore lento, lo `stato.json` cambiato durante la lettura e un giornale
  «in corso».
- **Marcatore** `sa: torna-indietro-2` in `gestrip versione`; `scambio.ControllaVersioneQui` lo controlla come utente del
  processo, mai da root, al massimo 5 s; l'aiutante accetta la riga nuova e una versione che stampa solo -1 funziona
  ancora con la console.
- **Pagina Aggiornamenti:** mostra sempre una prenotazione attiva di qualsiasi operazione (anche con il controllo da
  internet spento), con «Annulla» dove serve lo offre; «Aggiorna stanotte» riconosce un ritorno già prenotato.
- **Ritocchi alla 213b (dentro la D-231):** un giornale «in corso» alle 23:00 rimanda invece di far decadere, anche per
  l'aggiornamento; `prenotazioneDiServe.blocca` crea la cartella dei download (0700) se manca: con il controllo da
  internet spento «Annulla» di «Aggiorna stanotte» falliva con «no such file or directory» (difetto trovato dai test).
- **Unità:** `TimeoutStartSec` = massimo fra aggiorna e ritorno (oggi 300min, invariato), legato alle costanti vere
  da `TestTempiDelRitornoNotteVeri`.

## File toccati
- Nuovi: `cmd/gestrip/notte_ritorno.go`, `internal/web/ritorno_notte.go`; test `cmd/gestrip/notte_ritorno_linux_test.go`,
  `cmd/gestrip/notte_ritorno_pagina_linux_test.go`, `cmd/gestrip/notte_ritorno_destino_linux_test.go`,
  `cmd/gestrip/notte_ritorno_mutanti_linux_test.go`,
  `internal/prenotazione/ritorno_test.go`, `internal/scambio/marcatore_linux_test.go`, `internal/web/ritorno_notte_test.go`;
  `docs/slices/215b-torna-indietro-stanotte.md`.
- Modificati, codice: `cmd/gestrip/{aggiorna,main,notte,notte_pagina,pacchetto,torna_indietro,torna_indietro_pagina}.go`,
  `internal/aggiorna/stato.go`, `internal/giornale/giornale.go`, `internal/prenotazione/prenotazione.go`,
  `internal/scambio/{scambio,sistema_linux,sistema_altri}.go`, `internal/tornaindietro/anteprima.go`,
  `internal/web/{aggiornamenti_pagina,notte,salute,torna_indietro}.go`,
  `internal/web/pagine/{torna_indietro,aggiornamenti}.html`.
- Modificati, test: `cmd/gestrip/{notte_deploy_test,notte_linux_test,pacchetto_test,pacchetto_linux_test,torna_indietro_wal_linux_test}.go`,
  `internal/prenotazione/prenotazione_test.go`, `internal/scambio/sistema_linux_test.go`, `internal/web/ruoli_test.go`,
  `internal/web/torna_indietro_test.go`, `tools/pacchetto/programma_linux_test.go`.
- Unità e documenti: `deploy/gestrip-notte.service` (commento), `deploy/README.md`, `docs/SVILUPPO.md`.

## Per il manuale
Se dopo un aggiornamento qualcosa non va, il titolare apre Impostazioni → Aggiornamenti → «Torna alla versione di
prima», legge cosa si perde, scrive TORNA-INDIETRO nel campo e preme «Torna indietro stanotte». Il ritorno parte alle
23:00 (stasera, o domani sera se è già tardi): prima un backup verificato sulla chiavetta, che deve restare inserita,
poi la versione di prima. Il PC deve restare acceso. Finché non parte si annulla con «Annulla la prenotazione». Si
prenota una cosa per notte: se c'è già «Aggiorna stanotte», va annullato prima. Se la pagina dice che la versione di
prima non può tornare da sola, il ritorno lo fa il tecnico. Se nel frattempo la situazione cambia, la pagina chiede di
ricaricarla. La mattina il risultato è nella pagina Aggiornamenti.

## Revisione (due sottoagenti Opus, sola lettura)
- **Prima:** nessuna ALTA. MEDIA corrette: il POST prenotava il ritorno calcolato al momento e non quello visto (campi
  nascosti); ogni errore faceva decadere (ora rimandano quelli passeggeri); ritorno offerto solo con il controllo da
  internet acceso (ora sempre). BASSE corrette: parola anche nel testo d'uso dalla costante, «Aggiorna stanotte» con un
  ritorno prenotato, versione diversa → decade, test dei tempi legato al tetto vero, testi validi per tutte e due le
  operazioni, limite del lucchetto alle 23:00 in SVILUPPO.
- **Seconda (sulle correzioni):** nessuna ALTA; codici d'uscita della console invariati. MEDIA corrette: binario di
  prima che non si lancia o risponde male rimandato per sempre (ora decade); prenotazione dell'aggiornamento invisibile
  e non annullabile con il controllo da internet spento. BASSE corrette: giornale «in corso» e stato cambiato
  passeggeri, messaggio del POST per una versione di prima che non va, testo senza i conteggi, «riprova» solo in
  console, test tautologico tolto, togli della prenotazione non riuscito documentato.
- `TestNotteRitornoTetto` caduto una volta nel check del capo-slice lanciato mentre l'implementatore cambiava i file:
  tetto di prova portato da 20 ms a 2 s; 20 su 20 da solo e sotto carico.

## Mutazioni
Sottoagente Opus, dopo il banco, 38 prove (più una rifatta perché non compilava): **33 uccise**, 5 sopravvissute.
Codice tornato identico (diff e file nuovi confrontati; il capo-slice ha ricontrollato che il codice dell'app sia lo
stesso passato al banco).
- Coperte con test nuovi dopo il banco (solo test, `cmd/gestrip/notte_ritorno_mutanti_linux_test.go` e
  `internal/web/ritorno_notte_test.go`): giornale «in corso» in `aggiornamentoDaDisfare` non decade; `ritornoUguale`
  guarda la versione di prima; `controlloDelRitorno` controlla il riferimento prima del marcatore; prenotazione
  diventata «aggiorna» sotto il lucchetto (`errCambiataAdesso`); ritorno non annullabile dove serve non lo offre.
- Accettata: il rifiuto di root in `ControllaVersioneQui` (equivalente: `versioneVera.Controlla` rifiuta già uid o gid
  0, e senza root non si osserva).

## Banco
Istanza `s215c`, giro intero sul codice finale, **verde al primo giro**: browser 62 scenari, 124 viste, 0 inattese,
0 errori; HTTP verde. Minimo di memoria libera 74 GiB, durata 32 minuti. Un giro precedente (`s215b`) è stato fermato
a metà dal capo-slice perché la seconda revisione chiedeva cambi dell'app: non conta. Nessuno scenario nuovo.

## Check
`scripts/check` con l'esito del banco: verde; copertura 299 chiuse su 353, 0 rosse.

## In lista
- **S-a e S-d** (solo di notte, parola TORNA-INDIETRO) aspettano Stefano: un cambio è una correzione piccola.
- Un giornale illeggibile per I/O conta ancora come fermo e fa decadere (per distinguere andrebbe cambiato
  `giornale.Leggi`).
- Il lucchetto dei download resta preso durante la prenotazione (fino a 5+5 s): un POST alle 23:00 in punto fa
  rimandare `notte` di un giorno.
- Il marcatore si controlla al POST, non alla visita: il pulsante si vede anche quando poi il POST rifiuta.
- Per la 217: prova sotto systemd vero del ritorno prenotato.
