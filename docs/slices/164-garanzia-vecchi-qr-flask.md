# 164 — I vecchi QR Flask della garanzia `/g/{id}?t=…&exp=…` (T4.13)

- **Piano:** `piano-T4.13-bozza.md` (approvato da Stefano il 05/12/2026), riga della 164; scelte tecniche 2, 4, 6, 9,
  10, 11.
- **Voci:** **VEN-28** fatta nel codice (resta da fare la prova dal vivo, risposta H: se alla 168 non è fatta, resta
  parziale «in attesa della prova dal vivo»); **VEN-30** per la parte `/g/` (il segreto Flask arriva anche alle vendite).
  VEN-29 (foto della `/g/`) è della 165.
- **D applicate:** D-160 (una riga «vista» per vendita, indirizzo e 15 minuti sui vecchi QR), D-138, D-100. Nessuna D
  nuova (ultima D-161).
- **Riferimento dello standalone:** `go-baseline` = `302439d` (`get_legacy_public_sale/4`, `legacy_revision/3`,
  `legacy_current_revision/1`, `verify_warranty/5`, `positive_decimal`, `Id.positive/1`, `PublicSaleController.legacy/2`).
- **Modelli:** implementatore Opus (~297k token contati dallo strumento / ~19 min di orologio); revisione Opus (~143k /
  ~8 min). LSP: non usato né dall'implementatore né dal revisore.

## Cosa cambia

- `internal/firmeflask`: `VerificaGaranzia` e `FirmaGaranzia` sul testo `garanzia:<id>:<exp>` (32 esadecimali minuscoli,
  confronto a tempo costante, id positivo), sopra la `verifica` della 064. Vettore dello standalone 4711 / 2000000000 nei
  test.
- `internal/vendite/garanzia_flask.go`: la vendita si cerca **solo** per `vendite.id_flask` (id letto come
  `Integer.parse/1`: «+4711» e «04711» valgono 4711), fuori dal cestino, con l'accesso storico acceso e la revisione
  sigillata più alta non revocata; la scadenza del token `/w/` non conta, conta l'`exp` del QR. Sempre la corrente, mai
  «Versione sostituita», nessun link alla corrente. Righe `sale.legacy_public_viewed` / `sale.legacy_public_denied` nella
  stessa transazione, con la finestra D-160 per vendita e indirizzo (`righeFlask`). Senza segreto ogni `/g/` è rifiutato.
  `ConSegretoFlask` in `vendite.go`; `cmd/gestrip` passa il segreto anche alle vendite.
- `internal/web/garanzia_flask.go`: rotta `GET /g/{id}` (HEAD senza corpo) solo sulla faccia pubblica, stessa pagina di
  `/w/` (estratta `datiProiezioneGaranzia`), rifiuto unico `RifiutoPubblico` identico al byte anche per HEAD e guasto,
  no-store, no-referrer, noindex; limite dei tentativi della famiglia `/g` (c'era già in `limiti.go`); firma mai nel
  registro né nell'audit. Sulla `/g/` per ora niente griglia delle foto (arriva con la 165).
- **Scelta tecnica 2:** test con una vendita importata con `id_flask` e la sua riga di `corrispondenze_import_flask`,
  eliminata per sempre col motore della 159 → `/g/` dà il 404 con la riga «denied», la riga di corrispondenza resta, la
  vendita nuova ha un id più alto e nessun `id_flask`; `TestRottePubblicheSenzaCorrispondenze` (controllo statico).
- **Scelta tecnica 6:** `sale.legacy_linked` non portata (a `go-baseline` nessuno la scrive), riga in `docs/SVILUPPO.md`.
- Banco: il passo `vendita` dà `legacy_id` 4711 alla vendita sintetica dentro lo standalone (`Repo.update_all`, come
  `token.go`; il trigger lo permette perché la revisione 1 è sigillata) e l'import lo porta in `id_flask`; `/g/*` nel
  Caddy; `percorsoErrore` toglie anche la query; scenari HTTP **`garanzia-flask`** e **`garanzia-flask-rifiuti`** (firme
  calcolate fuori col segreto sintetico, scadenza nel 2100, controllate da `TestFirmeScenariGaranziaFlask`).
- `docs/SVILUPPO.md`: sezione della 164. `docs/domande-aperte.md`: voce 29 estesa alla finestra `/g/`.

## Differenze dallo standalone

- Sulla `/g/` non c'è ancora la griglia delle foto (lo standalone la mostra con link `/g/<id>/foto/<file>?sig=&exp=`):
  arriva con la 165. Gli scenari non la confrontano.
- La lettura avviene dentro la transazione di scrittura invece che prima: non si vede da fuori.
- Le righe d'audit hanno lo stesso contenuto (`sale_revision`, id della revisione o `unknown`, dati `{}`, attore
  «public» e indirizzo).

## Revisione

0 ALTA, 0 MEDIA, 3 BASSE, nessuna da correggere ora:
- BASSA: se nei 15 minuti la vendita viene corretta, lo stesso indirizzo che riapre il QR non scrive una riga per la
  revisione nuova, perché la finestra è per vendita. È quello che dice la D-160 («per vendita, sui vecchi QR»): lasciato.
- BASSA: il lucchetto della finestra `righeFlask` non lo prova nessun test (mutazione viva, come per la `/w/`): voce 29
  estesa, il gancio solo-test della 167 va su tutte e due le finestre.
- BASSA: in `garanzia-flask-rifiuti` mancano cestino, revoca e accesso spento; sono coperti dai test Go.
- Dubbi dell'implementatore: l'id con il «+» davanti (`/g/+4711`) si accetta come nello standalone (la firma è sul
  numero); un `d.Sostituita = false` difensivo nel web; per la 165 la proposta di riempire `PosizioniFoto` nella
  proiezione della `/g/` e firmare i link nel web, come `legacy_photos/2`.

## Mutazioni

- Implementatore: 17, 15 uccise, 2 equivalenti (JOIN dei sigilli già coperta dalla sottoquery del massimo sigillato;
  `LinkCorrente` con «sostituita» falsa che non si disegna).
- Revisore: **46 provate, 45 valide, 40 uccise, 4 equivalenti, 1 viva** (il lucchetto della finestra, voce 29).
  Equivalenti: `LEFT JOIN` dei sigilli; `Sostituita`/`CorrenteAperta` già falsi dalla query; robots già impostato prima del
  rifiuto «vendite assenti»; `datiDellaGaranzia` uguale a `datiProiezioneGaranzia` senza foto. Uccise fra le altre:
  firma di un altro id, famiglia o lunghezza, verifica scavalcata, id ≥ 0, cestino/accesso/revoca/sigillo tolti, azioni
  d'audit scambiate, scadenza ±1 s, riga d'audit non scritta, `OR v.id = 1`, `t` letto da `sig` o `exp`, intestazioni,
  rotta tolta, segreto non passato in `serve`.

## Banco

Con il «memoria libera» del coordinatore (Basalt a 2 slot accesa, Strata spenta, 28 GB, disco al 70%). **Rosso due volte
sulla nota 8, su scenari estranei alla 164:**
- **HTTP verde in s164a e s164b:** 116 scenari, 1541 passi, 0 inattese, 0 errori; dentro i nuovi `garanzia-flask` e
  `garanzia-flask-rifiuti`.
- **Browser:** 52 scenari, 104 viste, 77 attese; lo standalone dà «database is locked» (Exqlite), 500 su `GET /audit` e
  timeout nella fase registro: in s164a `vendite-cestino`, in s164b `raccolta-esclusioni`. Il Go non ha differenze
  inattese.
- Guardia mai scattata (minimo ~26,8 GiB). `banco giu`: «AVANZI: nessuno» in tutti e due i giri.
- Prove: `to-be-deleted-after-use/slice-164/nota8-s164a.txt` e `nota8-s164b.txt` (senza token).
- Copertura senza esito del banco.
- Pubblicata per decisione di Stefano («Pubblica la 164», 06/12/2026, tramite il coordinatore), come la 159 e la 162.

## Per il manuale (168)

- I QR stampati dal vecchio programma delle garanzie (indirizzo `/g/…`) continuano ad aprire il certificato di garanzia.
- Dal vecchio QR si vede sempre la versione più recente della vendita e il suo stato attuale: una vendita resa o annullata
  appare «non attiva». Non compare mai «Versione sostituita».
- Se la vendita è nel cestino, eliminata, se la versione corrente è revocata o il link del QR è scaduto, la pagina dice
  solo «Documento non disponibile».
- Una vendita eliminata per sempre non riapre più il suo vecchio QR.
- Per ora la pagina del vecchio QR non mostra le foto: arrivano con la slice successiva (165).
