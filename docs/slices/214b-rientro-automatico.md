# 214b — Rientro automatico all'attuale se la versione di prima non risponde (T5.3, D-225)

- **Via:** via del 21/12/2026 dell'Orchestratore (tetto 5, solo Opus), ordine fissato dal coordinatore (214b, 216,
  console, 215); 1ª slice del giro. Perimetro mandato al coordinatore prima del codice e approvato con la **D-225**.
- **Decisioni:** **D-225** (coordinatore, 21/12): perimetro punti 1–15, scelte a–i sulla prima opzione:
  - (a) esiti nuovi «rientro-in-corso» e «rientrato» (non «fallito-prima», che vuol dire «database mai toccato»);
  - (b) il database provato dalla versione di prima va in `messi-da-parte/<…>/prima-provata/` e **mai** di nuovo in
    `scambio-prima/<rif>`. **Ragione corretta dopo la prova chiesta dal coordinatore:** la sessione aveva ragionato che
    `controllaCopiaIn` lo rifiutasse; un test con SQLite vero ha mostrato il contrario (dopo una chiusura ordinata resta
    un solo `gestrip.db` in WAL e il controllo lo accetta). Quel database è stato migrato e alterato dalla versione di
    prima, non è più la copia intatta: rimesso in `scambio-prima` passerebbe il controllo e una riprova girerebbe su dati
    alterati. La riprova resta rifiutata per esito. Il rinforzo del controllo è la **voce 49** di
    `docs/domande-aperte.md` (fuori perimetro);
  - (c) un segnale durante il controllo della versione di prima resta come nella 214 (niente rientro);
  - (d) login **non** annullati: il database rimesso è lo stesso file dell'attuale, non un ripristino (D-171 non vale);
  - (e) media non toccati; (f) funzione nuova `rimettiLAttuale`, `scambiaIlDatabase` e il codice della 212 invariati;
  - (g) stesso `TempoAvvio` (15 minuti) per l'attuale; (h) uscita 1, il torna-indietro non è avvenuto;
  - (i) esito di transizione scritto **prima** delle rinomine, in deroga all'ordine della 212.
  Aggiunte del coordinatore dopo la revisione: (1) con un segnale dopo il controllo della versione di prima il rientro si
  completa, poi l'attuale si ferma ed esito «fallito»; (3) un rifiuto della riprova non scrive niente in `stato.json`;
  (6) controllo degli inode su `gestrip.db` e su tutti i vicini presenti; disfa fermato al primo errore con il punto
  esatto nel messaggio; testo «fermata non riuscita» corretto anche nella riga della 214.
- **Voci:** tocca **OPS-20** (nessuna si chiude).
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Ordine dei passi, esiti e testi in `docs/SVILUPPO.md`, sezione «Torna indietro dalla console (slice 214, D-224)».
- **Aiutante** (`internal/scambio/rientro_linux.go`, nuovo): se la versione di prima non risponde (non per segnale) e la
  sua fermata riesce, scrive «rientro-in-corso» (con `dati_nuovi` e `riferimento`), controlla gli inode dei due gruppi
  (quello provato nella cartella dei dati e quello dell'attuale in `messi-da-parte/<…>/`, vicini compresi; l'insieme
  dell'attuale deve essere esattamente quello spostato), sposta il gruppo provato in `prima-provata/` e rimette quello
  dell'attuale (prima i vicini, `gestrip.db` per ultimo), con rinomine NOREPLACE fra descrittori aperti, controllo
  dell'inode dopo ogni rinomina, disfa in ordine inverso fermato al primo errore, fsync delle tre cartelle; poi
  `current` sull'attuale, avvio e controllo, «rientrato». Con un segnale già arrivato prima dell'avvio, l'attuale non si
  avvia e l'esito è «fallito» con database e `current` dell'attuale.
- **Messaggi di «fallito»** che dicono dove sta ogni gruppo e, se il disfa si è fermato, a quale rinomina; senza «login
  annullati» quando sul disco c'è il database dell'attuale; «fermata del servizio non riuscita» quando la fermata
  fallisce (anche nella riga della 214, `torna_indietro_linux.go`, funzione `esitoFermata`).
- **Riprova** dopo «rientrato» o «rientro-in-corso» rifiutata dal comando (`aggiornamentoDaDisfare`) e dall'aiutante
  (`rifiutoDopoIlRientro`), **senza scrivere** in `stato.json`.
- **`stato.json`** (`internal/aggiorna/stato.go`): esiti `rientro-in-corso` e `rientrato`, ammessi con `dati_nuovi`;
  formato 1 invariato.
- **Eccezione di `serve`** (`cmd/gestrip/giornale.go`): l'attuale parte con i due esiti nuovi di quell'id, la versione
  di prima mai.
- **Comando** (`cmd/gestrip/torna_indietro.go`, `aggiorna.go`): `attendiEsito` non si chiude su «rientro-in-corso»;
  con «rientrato» giornale «fallita con ritorno pulito», uscita 1 e testo.

## Test
Test prima rossi (elenchi nei temporanei della slice) per l'aiutante, il comando e `stato.json`. File nuovi:
`internal/scambio/rientro_linux_test.go`, `cmd/gestrip/rientro_linux_test.go`,
`internal/aggiorna/stato_rientro_linux_test.go`; aggiornato `TestTornaIndietroVecchiaNonRisponde`. Coprono: rientro
riuscito (stessi inode per `gestrip.db`, `-wal`, `-shm`, `-journal` dell'attuale, gruppo provato in `prima-provata/`,
ordine delle rinomine, media invariati, `scambio-prima/<rif>` senza database né vicini), senza vicini, attuale che non
risponde, fermate rotte, rinomine che cadono in più punti con disfa fermato alla prima, a metà e all'ultima rimessa
(disco confrontato con il messaggio), fsync rotti, `Scambia` rotto prima e dopo, inode sostituiti della copia, del
database dell'attuale e dei vicini (anche un vicino comparso), segnali in ogni fase, esiti non scritti, riprova
rifiutata con `stato.json` identico byte per byte e l'attuale che riparte con l'eccezione di `serve`, tabella
dell'eccezione (48 combinazioni), `attendiEsito`, uscita 1 e testo. Dopo il banco solo test (sotto, «Mutazioni»).
**Prova della condizione (b)** (fuori dal repo, rossa di proposito): SQLite vero aperto come lo apre `serve`; vedi
Decisioni e voce 49.

## Per il manuale
- Se dopo `gestrip torna-indietro` la versione di prima non parte, GestRip torna da solo alla versione di adesso, con
  tutti i suoi dati: buste, vendite e foto scritte dopo l'aggiornamento ci sono ancora.
- In quel caso nessuno deve rifare il login e i link dati a clienti e artigiani funzionano tutti.
- Il comando lo dice chiaramente: il ritorno alla versione di prima non è avvenuto e non si può riprovare da soli,
  serve il tecnico.
- Il database provato dalla versione di prima resta in `/var/lib/gestrip/messi-da-parte/<data>-…/prima-provata/`, da
  non cancellare.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. MEDIA 1 (il disfa continuava dopo un errore e poteva lasciare nella cartella dei dati il database provato
con il `-wal` dell'attuale accanto): ora si ferma al primo errore e il messaggio dice dove. BASSE chiuse: 2 («login
annullati» nei rami con il database dell'attuale), 3 («servizio fermato» con la fermata fallita, anche nella 214),
4 (attuale avviata solo per fermarla dopo un segnale), 5 (rifiuto della riprova che sovrascriveva «rientrato»,
decisione 3 del coordinatore).

## Mutazioni
168 mutanti scritti, 167 compilati: primo giro 111 uccisi, 56 sopravvissuti. 45 erano buchi veri dei test
(`WithoutCancel` e contesti scambiati, controllo del segnale, cause negli errori, messaggi, fsync del disfa e delle
cartelle, controlli di dispositivo, inode e permessi, `prima-provata/` già presente, riprova con un altro riferimento,
giornale non scritto dopo «rientrato»): chiusi con soli test e uccisi. Finale **156 uccisi, 11 sopravvissuti**,
equivalenti o difensivi (stesso esito per altra via, corsa di nanosecondi, file assente con inode zero). Nessun difetto
del codice.

## Banco
Giro intero verde **al primo giro** (istanza `grgo-s214ba`, 32 minuti, memoria disponibile minima 29,3 GB): HTTP 133
scenari, 1775 passi, 0 inattese, 0 errori; browser 62 scenari, 0 inattese, 0 errori; nota 8 assente. Dopo il banco
sono cambiati solo test e documenti: impronte dei file non di test `e611d81f…` (diff) e `43e1a480…` (file nuovi) uguali
prima e dopo le mutazioni.

## Check
`scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO` dopo le mutazioni: uscita 0, copertura 353 voci,
chiuse 298, rosse 0, parziali 23, aperte 21, fuori v1 11.

## In lista
- **Slice futura (D-225):** un rifiuto dell'aiutante dopo «rientrato» non scrive niente in `stato.json`; con una
  richiesta di riprova scritta a mano (il comando rifiuta prima e non la manda mai) un comando in attesa arriverebbe al
  tetto dei 110 minuti. Serve un rifiuto che il comando veda subito senza toccare `stato.json`, per esempio un file a
  parte (scritto anche in SVILUPPO, «In lista»).
- **Voce 49** di `docs/domande-aperte.md`: `controllaCopiaIn` accetta una copia con l'intestazione in WAL (slice di
  pulizia o 217).
- **(216)** la pulizia a 90 giorni di `messi-da-parte/*` comprende `prima-provata/`; se le rinomine si disfano può
  restare una `prima-provata/` vuota.
- **(217)** prova vera sotto systemd: che SIGTERM porti a una chiusura ordinata del database, tempi reali.

## Misure dei sottoagenti
- Implementatore (Opus): prova della condizione (b) ~45k token, ~10 minuti; primo giro ~250k token, ~75 minuti;
  correzioni ~90k token, ~40 minuti. LSP: non usato (grep e letture mirate).
- Revisore (Opus): ~120k token, ~4 minuti.
- Mutazioni (Opus): ~150k token, ~75 minuti (168 mutanti, poi test per 45).
- Banco: 1 giro intero, verde.
