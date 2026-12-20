# 213 — Aggiornamenti da internet (T5.3, D-223)

- **Via:** via notturno del 20/12/2026 dell'Orchestratore (tetto 5), ricontrollato dal coordinatore; 4ª slice del giro.
  Perimetro mandato al coordinatore prima del codice e approvato con la **D-223**.
- **Decisioni:** **D-223** (coordinatore, 20/12): perimetro 213 punti 1–6, più:
  - canale e indirizzo in `apparecchio.conf`; un controllo al giorno a un minuto fisso per macchina, derivato da
    qualcosa di stabile della macchina;
  - il canale dichiarato nell'indice firmato coincide con quello del percorso; tetto di dimensione anche sull'indice;
  - divisione 213 / 213b («Aggiorna stanotte»: pulsante, prenotazione ed esecuzione notturna);
  - il lavoro gira in sottofondo come il backup notturno, non nel pianificatore della 094;
  - l'aiutante root rilegge il canale da `/etc/gestrip/apparecchio.conf` solo se file e cartella sono di root e non
    scrivibili da gruppo e altri; senza file o cartella vale stabile;
  - dopo il ritiro di una versione, se l'indice ne indica una ancora più nuova del programma, la si scarica e il banner
    torna;
  - banner «Per installarla chiama il tecnico.» finché non c'è la 213b.
  Usa anche **D-202** (Stefano: scarica e avvisa, installa solo con «Aggiorna stanotte», resta la chiavetta), **D-204**
  (download solo libreria standard), **D-214** (la regola provvisoria del canale finisce qui), **D-215** (finestra
  d'installazione), **D-222**. Domande per Stefano (S1 indirizzo del server, S2 avviso anche Telegram/email) aperte
  dal coordinatore: per ora indirizzo vuoto e solo banner.
- **Voci:** nessuna voce dell'inventario si chiude (gli aggiornamenti da internet sono nuovi del Go, PIANO T5.3);
  tocca **OPS-20** e **OPS-23** (canale della macchina nell'ammissione del pacchetto).
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Formato, limiti e testi in `docs/SVILUPPO.md`, sezione «Aggiornamenti da internet (slice 213, D-223)».
- **`apparecchio.conf`** (`internal/apparecchio`): `aggiornamenti_canale = stabile|beta` (predefinito stabile, altri
  valori = errore) e `aggiornamenti_indirizzo` (solo https, nessun predefinito; vuoto = nessuna connessione).
- **Canale della macchina** (`internal/aggiorna/regole.go`): `Ammissibile(programma, massimo, canale, manifest)`;
  stabile accetta solo pacchetti stabili, beta tutto. Vale per `gestrip aggiorna` da chiavetta e per l'aiutante root,
  che rilegge il canale da `/etc/gestrip/apparecchio.conf` con le regole di sshd/sudo (di root, non scrivibile da
  gruppo e altri, file normale, non collegamento; file o cartella assenti = stabile; file rifiutato = «fallito» prima
  della copia).
- **Indice per canale**: `<indirizzo>/<canale>/indice.json` + `indice.json.minisig`, JSON stretto
  `{formato, canale, versione, pacchetto "gestrip-<v>.tar", dimensione, sha256}`, commento firmato
  `gestrip-indice <canale> <versione>` (diverso da quello del manifest). Tetti: indice e firma 4 KiB, 30 s a richiesta,
  pacchetto 2 GiB. Nessun rinvio seguito. Versioni non più nuove di programma e massimo ignorate.
- **Pacchetto**: tar senza compressione, estratto dentro `os.Root` (solo cartelle e file normali, percorsi puliti, nomi
  unici, tetti di voci, dimensione e lunghezza), verifica completa (firma e `Ammissibile`) **prima** della rinomina in
  `/var/lib/gestrip/aggiornamenti/<versione>/`, che si passa così com'è a `gestrip aggiorna`. Spazio controllato prima
  (tar due volte + 64 MiB). Solo l'ultima versione valida resta; download falliti e non validi si tolgono.
- **Lavoro «controllo aggiornamenti»** (`internal/aggiornamenti/lavoro.go`, `cmd/gestrip/aggiornamenti.go`), in
  sottofondo dentro `serve`: una volta al giorno al minuto della macchina (HMAC-SHA256 con chiave `/etc/machine-id`,
  ripieghi machine-id di dbus, nome della macchina, 13:00), fascia 07:00–19:59 ora di Roma in tutti i giorni, al più 3
  tentativi a 30 minuti; un rifiuto chiude il giorno, si ritentano rete e disco. Spento senza indirizzo **o senza
  chiavi fidate** (una riga Info, nessuna richiesta). Lucchetto (flock) sulla cartella dei download, preso anche da
  `gestrip aggiorna` quando installa da lì, fino all'esito.
- **Ritiro**: se l'indice dichiara una versione più vecchia di quella pronta, la pronta si toglie (registro e audit
  `updates.withdrawn`).
- **`Riprendi`** all'avvio di `serve`: riverifica le cartelle pronte; una cartella col nome di una versione e il
  pacchetto di un'altra si rifiuta e si toglie (bug trovato dalle mutazioni, corretto nella slice).
- **Banner** solo per il titolare (`id="update-ready"`, anche senza JavaScript): «C'è un aggiornamento di GestRip» con
  versione e canale, «Per installarla chiama il tecnico.» Audit una volta per versione (annuncio e ritiro).
- **Scaricatore** (`internal/modelli/scarica.go`): opzione `SenzaRinvii`; i modelli non cambiano.
- **Firma** (`internal/pacchetto`): `VerificaFirma` per l'indice con le regole del manifest; `CiSonoChiaviDelProgramma`.

## Per il manuale
- Il canale e l'indirizzo del server si scrivono in `/etc/gestrip/apparecchio.conf`: `aggiornamenti_canale =
  stabile|beta` e `aggiornamenti_indirizzo = https://…`.
- Senza indirizzo GestRip non si collega mai al server degli aggiornamenti.
- Una volta al giorno, fra le 7 e le 20, GestRip guarda se c'è una versione nuova; se c'è la scarica e la controlla da
  solo.
- Quando una versione è pronta il titolare vede in alto un riquadro azzurro «C'è un aggiornamento di GestRip» con
  versione e canale.
- GestRip non installa niente da solo: per ora l'installazione la fa il tecnico con `gestrip aggiorna`.
- Una macchina sul canale stabile non riceve mai versioni beta, nemmeno da chiavetta.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. Quattro MEDIA, tutte chiuse: (1) controllo dentro la finestra d'installazione dopo un riavvio → fascia
07:00–19:59; (2) collegamenti quotidiani con le chiavi vuote → lavoro spento, rifiuto che chiude il giorno; (3) pulizia
durante l'installazione → lucchetto comune con `gestrip aggiorna`; (4) canale letto da root senza controllo del
proprietario → regole di sshd/sudo (aggiunta del coordinatore). BASSA 5 (versione ritirata) fatta; 6 (`-config`
diverso), 7 (requisiti del tar), 8 (testi) documentate in SVILUPPO.

## Mutazioni
Primo giro: 105 compilate, 70 uccise, 35 sopravvissute: 8 equivalenti, 26 buchi dei test, e **un bug vero** in
`Riprendi` (versione tenuta senza `Ammissibile` se il nome della cartella e il manifest non coincidono). Corretto il bug
(test visto rosso prima) e chiusi i 26 buchi con test nuovi: tutte le mutanti uccise tranne la P4 (`%` nell'indirizzo),
equivalente. Il bug cambiava codice dopo il primo banco: banco rifatto.

## Banco
- **Primo giro** (istanza `grgo-s213a`, 32 minuti, memoria libera minima 28,5 GB): verde al primo giro, HTTP 133
  scenari, 1775 passi, 0 inattese, 0 errori; browser 62 scenari, 0 inattese, 0 errori. Impronte prima e dopo uguali
  (diff `05026433…`, tutti i file cambiati `a8382cf7…`, file non di test `09b9621d…`).
- **Secondo giro** dopo la correzione di `Riprendi` (istanza `grgo-s213b`, binario `0fb0c2f9…`, file non di test
  `2b14a8e5…`): HTTP verde (133 scenari, 0 inattese, 0 errori); browser 62 scenari con **1 inattesa**:
  `tentativi[1] errore.tentativi` 4 al posto di 5 (vista del telefono). Diagnosi in sola lettura (sottoagente Opus,
  accettata dal coordinatore): la 213 non c'entra. Un tentativo è contato nella coda IndexedDB da `reserve()` prima
  dell'invio e l'invio muore al cambio di pagina del banco (ogni 2 s): gara di tempi casuale di un comportamento che
  c'era già. Voce **48** di `docs/domande-aperte.md`; prove in `to-be-deleted-after-use/slice-213/esito-s213b/`.
- **Terzo giro** (istanza `grgo-s213c`, stesso binario `0fb0c2f9…`, 32 minuti, memoria libera minima 28,3 GB): **verde**, HTTP 133
  scenari, 1775 passi, 0 inattese, 0 errori; browser 62 scenari, 0 inattese, 0 errori. Pubblicata con la causa della
  caduta di s213b scritta qui e lo scenario `tentativi` in lista come instabile (coordinatore, 20/12). Binario
  ricompilato dopo il banco identico (`0fb0c2f9…`).
- Dopo il secondo banco sono cambiati solo documenti (questa ricevuta, `docs/domande-aperte.md` voci 46, 47 e 48).

## Check
`scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO` di s213c: uscita 0, copertura 353 voci, chiuse
298, rosse 0, parziali 23, aperte 21, fuori v1 11.

## In lista
- **213b** («Aggiorna stanotte»): userà il lucchetto della cartella dei download.
- **217**: `tools/pacchetto` che prepari tar, indice e firma dell'indice (requisiti del tar in SVILUPPO); prova vera di
  rete e systemd.
- **216**: versione scaricata che resta su disco se si toglie l'indirizzo; pagina «Aggiornamenti».
- Download a negozio aperto senza limite di banda, da valutare sul mini PC vero (coordinatore).
- Un indice vecchio rigiocato dal server può nascondere gli aggiornamenti (coordinatore, D-223).
- Firewall della T5.4: deve lasciare uscire verso il server degli aggiornamenti.
- Scenario browser `tentativi` instabile (voce 48, decide Stefano fra banco e programma).
- `docs/domande-aperte.md` voce 46 (annuncio che si ritenta solo al riavvio) e voce 47 (rinvio durante la ripresa del
  download).
- Domande per Stefano S1 (indirizzo del server) e S2 (avviso anche Telegram/email), dal coordinatore.

## Misure dei sottoagenti
- Lettura dello stato (Opus): ~63k token, 1 minuto.
- Implementatore (Opus): primo giro ~230k token, ~20 minuti; correzioni ~90k token, ~12 minuti. LSP: 2 ricerche di
  riferimenti nel primo giro, poco utili (indice in parte vecchio); niente nelle correzioni.
- Revisore (Opus): ~140k token, ~3,5 minuti.
- Mutazioni (Opus): ~130k token in tutto, ~25 minuti (105 mutanti, poi correzione di `Riprendi` e test per 26).
- Diagnosi dello scenario `tentativi` (Opus, sola lettura): ~88k token, 2,5 minuti.
- Banco: 3 giri interi.
