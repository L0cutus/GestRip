# 216a — Pulizia dei resti degli aggiornamenti (T5.3, D-226)

- **Via:** via del 21/12/2026 dell'Orchestratore (tetto 5, solo Opus); 2ª slice del giro. Perimetro della 216 mandato al
  coordinatore prima del codice e approvato con la **D-226**, divisa in **216a** (pulizia, questa) e **216b** (pagina
  «Aggiornamenti», più avanti).
- **Decisioni:** **D-203** (Stefano, 14/12): messi da parte 90 giorni poi cancellati con avviso, ultime 3 copie prima
  delle migrazioni, ultime 3 versioni. **D-226** (coordinatore, 21/12): perimetro 1–7 della 216a, scelte sulla prima
  opzione (3 versioni compresa la corrente; `releases/` la pota l'aiutante root, `/var/lib/gestrip` la pulisce `serve`
  ogni giorno; `dopo-*` a 90 giorni come i messi da parte; versione scaricata cancellata se si toglie l'indirizzo;
  versioni più nuove della corrente mai toccate; errori solo nel registro; banner dal 76° giorno; niente «tieni
  ancora»). Scelte dell'implementatore confermate: protetti anche l'A dell'ultimo scambio (riprova) e id/riferimento
  dell'ultimo scambio in `scambio-prima`; con `stato.json` assente non si pota; l'aiutante pota a ogni avvio; storico del
  giornale illeggibile → `scambio-prima` intatta; download svuotati anche con lo stato illeggibile; fascia 07:00–19:59.
  Dopo la revisione (coordinatore): cancellazione = **max(nome + 90 giorni, primo avviso + 14 giorni)**, mai senza la
  riga del primo avviso (si rimanda e si riscrive); `stato.json` assente → niente 90 giorni; riprove limitate con il
  lucchetto occupato; collegamento simbolico con nome valido segnalato una volta nel registro.
  Le domande di prodotto S-a (canale dell'avviso), S-b («tieni ancora») e S-c (foto che restano nei messi da parte,
  informativa D-168) le porta il coordinatore a Stefano; la slice non le aspetta.
- **Voci:** nessuna voce dell'inventario si chiude (la T5 non ha voci dello standalone per la pulizia).
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Regole, ordine e testi in `docs/SVILUPPO.md`, sezione «Pulizia dei resti degli aggiornamenti (slice 216a, D-226)».
- **Potatura delle versioni** (`internal/aggiorna/pota.go`, `PotaVersioni`, `VersioniDaTenere = 3`), fatta
  dall'aiutante root a ogni giro dopo `PulisciTemporanee` e prima di `Installa` (`internal/scambio/flusso.go`): si
  tengono la corrente, il Da e l'A dell'ultimo scambio e ogni versione più nuova della corrente, fino a 3 in tutto;
  niente con `stato.json` illeggibile o assente o con `current` mancante; rimozione con `TogliVersione`; errori nel
  registro, il giro continua. `MassimoInstallato` non cambia. L'unità non cambia.
- **Pulizia giornaliera in `serve`** (pacchetto nuovo `internal/pulizia`): una volta al giorno fra le 07:00 e le 19:59,
  solo con il lucchetto del giornale preso (fino a 6 riprove a 10 minuti se è occupato), giornale non fermo né in corso
  e nessuna richiesta in `scambio/`. Tiene le ultime 3 `scambio-prima/*` (ordine dal giornale) più quella dell'ultimo
  aggiornamento da disfare e quelle di id e riferimento in `stato.json`; le ultime 3 `gestrip.db.prima-di-*`; cancella
  `messi-da-parte/*` (con `prima-provata/`) e i gruppi `gestrip.db.dopo-*` alla data max(nome + 90, primo avviso + 14),
  mai quelli indicati da `dati_nuovi` con esito fallito, ritorno-in-corso o rientro-in-corso, e niente di questo con
  `stato.json` assente o illeggibile. Nomi riconosciuti in modo stretto (`internal/scambio/nomi.go`, costanti di
  `internal/db/migra.go`), niente collegamenti seguiti, rinomina in `.pulizia-…` e poi rimozione, ripresa al giro dopo.
- **Download senza indirizzo:** all'avvio e a ogni giro si svuota `aggiornamenti/` tenendo il suo lucchetto.
- **Banner** `set-aside-expiring` al solo titolare quando l'avviso è scritto (da nome + 76 giorni compiuti), con la data
  della cancellazione e «chiama il tecnico prima del …», senza pulsanti.
- **Audit:** `aggiornamenti.messi_da_parte_in_scadenza` (con `notice_at`), `aggiornamenti.pulizia` (una riga per tipo),
  `aggiornamenti.download_svuotati`; nessun percorso con dati personali.
- Il codice della 212 non cambia: il nome `dopo-…` si legge con le costanti comuni.

## Test
Test prima rossi (per il pacchetto `internal/pulizia`, scritto prima come scheletro, verificati con 10 modifiche mirate
tutte rosse; nel giro di correzioni firme senza logica e 11 test caduti). File nuovi: `internal/aggiorna/
pota_linux_test.go`, `internal/scambio/pota_linux_test.go`, `nomi_linux_test.go`, `internal/pulizia/
pulizia_linux_test.go`, `regole_linux_test.go`, `cmd/gestrip/pulizia_resti_linux_test.go`; aggiornati `internal/db/
migra_test.go` e `internal/web/aggiornamento_test.go`. Coprono: versioni tenute (corrente, Da, A, più nuove, 3),
niente potatura con stato illeggibile o assente o `current` mancante; ultime 3 `scambio-prima` in ordine di giornale
più quelle protette (anche id e riferimento fuori dalle ultime 3); ultime 3 `prima-di`; 89 giorni no e 90 sì dal nome,
anche per `prima-provata` e i gruppi `dopo-`; **avviso garantito** (PC spento 3 settimane, data nel nome già vecchia,
riga del primo avviso mancante); `dati_nuovi` protetti; `stato.json` assente; collegamenti simbolici (mai seguiti,
riga unica nel registro); giro saltato con lucchetto occupato, giornale in corso, interrotto, fallito senza ritorno o
illeggibile, richiesta presente; riprove limitate; stop a metà e ripresa; fascia 07:00–19:59 d'inverno e d'estate;
download svuotati senza indirizzo; banner al 75° no e al 76° sì, solo titolare; audit; **S-c**: una foto cancellata
dall'archivio resta leggibile dal collegamento fisso in `messi-da-parte/…/media/` finché la cartella non è cancellata.
Dopo il banco solo test (sotto, «Mutazioni»).

## Per il manuale
- Le copie e i dati che GestRip mette da parte durante gli aggiornamenti non restano per sempre: ogni giorno, fra le 7
  e le 20, GestRip fa pulizia da solo.
- Restano le ultime 3 versioni del programma e le ultime 3 copie del database fatte prima degli aggiornamenti.
- I dati messi da parte da un ritorno o da un torna-indietro si cancellano solo dopo 90 giorni **e** dopo che l'avviso
  al titolare è stato visibile almeno 14 giorni: se il PC è rimasto spento, l'avviso compare alla riaccensione e la
  cancellazione arriva 14 giorni dopo.
- L'avviso dice la data: se quei dati servono, chiama il tecnico prima di quella data.
- Le foto cancellate dal programma (scadenza o cestino) restano sul disco nei dati messi da parte fino alla loro
  cancellazione.
- Se togli l'indirizzo degli aggiornamenti, la versione già scaricata si cancella.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA; nessun modo di cancellare qualcosa che serve (corrente, Da/A, copia da disfare, database vivo, `media/`,
`dati_nuovi`). MEDIA 1 (si cancellava anche senza che l'avviso fosse mai stato visibile: PC spento, orologio indietro)
e MEDIA 2 (con `stato.json` assente cadevano le protezioni di `dati_nuovi`) chiuse con le decisioni del coordinatore.
BASSE chiuse: 3 (giornata persa con il lucchetto occupato), 4 (collegamento simbolico senza traccia), 5 (test troppo
larghi), 6 (soglia del banner scritta in SVILUPPO).

## Mutazioni
234 mutanti compilati: primo giro 139 uccisi, 95 sopravvissuti. 69 erano buchi veri dei test (soglie e numeri fissati,
fascia ai bordi, primo avviso dall'audit, ordine e data del banner, storico illeggibile, cancellazioni non riuscite,
temporanee, nomi con lo stesso istante o millesimi, tipo sbagliato, collegamenti, potatura con releases/ illeggibile o
senza richiesta, collegamento fra serve e banner): chiusi con soli test e uccisi. Finale **208 uccisi, 26
sopravvissuti**: 25 equivalenti o difensivi; **1 buco aperto (C11)**: in `serve` il passaggio delle voci messe da parte
al banner (`dip.MessiDaParte`) non è provato da un test, perché il percorso di `stato.json` è fisso; in lista. Nessun
difetto del codice.

## Banco
Giro intero verde **al primo giro** (istanza `grgo-s216aa`, 32 minuti, memoria disponibile minima 29,9 GB): HTTP 133
scenari, 0 inattese, 0 errori; browser 62 scenari, 0 inattese, 0 errori; nota 8 assente. Dopo il banco sono cambiati
solo test e documenti: impronte dei file non di test `90246c97…` (diff) e `dc4d5bc7…` (file nuovi) uguali prima e dopo
le mutazioni.

## Check
`scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO` dopo le mutazioni: uscita 0, copertura 353 voci,
chiuse 298, rosse 0, parziali 23, aperte 21, fuori v1 11.

## In lista
- **216b:** pagina «Aggiornamenti» (perimetro già dato con la D-226).
- **(217)** rinomine, fsync, permessi veri da utente del servizio e potatura su `/opt/gestrip` vera.
- **Mutante C11:** il collegamento fra `serve` e il banner dei messi da parte non ha un test (percorso fisso di
  `stato.json`); da coprire nella 216b (la pagina legge le stesse voci) o nella 217.
- Senza riga d'audit scritta non compare il banner e non si cancella niente (voluto, verso prudente).

## Misure dei sottoagenti
- Bozza del perimetro (Opus): ~140k token, ~4 minuti.
- Implementatore (Opus): primo giro ~200k token, ~45 minuti più tre check; correzioni ~60k token. LSP: usato poco (due
  `findReferences`, utili per trovare chiamanti e costruttori dei test).
- Revisore (Opus): ~150k token, ~5 minuti.
- Mutazioni (Opus): ~150k token, ~42 minuti (234 mutanti, poi test per 69).
- Banco: 1 giro intero, verde.
