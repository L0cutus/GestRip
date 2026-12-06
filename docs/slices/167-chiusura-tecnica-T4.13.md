# 167 — Chiusura tecnica della T4.13 «Garanzie pubbliche»

- **Piano:** `piano-T4.13-bozza.md` (approvato da Stefano il 05/12/2026), riga della 167; scelte tecniche 7 e 8, domanda A.
- **Voci:** **VEN-26** fuori da `vociDivise` (la revoca della corrente chiude anche `/g/`, test già presenti con il segno);
  **VEN-27** e **VEN-32** con una prova unica (rifiuti di tutte le rotte; una riga per ogni lettura pubblica).
- **D applicate:** **D-159** (testo dell'avviso di revoca della revisione corrente, di Stefano), **D-162** (foto `/g/` con
  nome file ripetuto: forma `?t=` con la posizione; Stefano 06/12). Nessuna D nuova (ultima D-162).
- **Domande aperte:** voci 27 (misura), 28 (chiusa), 29 (chiusa con un limite accettato dal coordinatore), 30 (chiusa con
  la D-162), 32 (ricaduta, causa misurata).
- **Modelli:** implementatore Opus (~285k token contati dallo strumento / ~20 min, più correzioni ~23k / ~8 min);
  revisione Opus (~143k / ~11 min). LSP: non usato.

## Cosa cambia

- **D-159:** in `pagine/vendite.html` l'avviso sopra «Revoca link», solo sulla revisione corrente, con il testo del Go
  parola per parola (virgolette dritte); `TestRevocaModuli`. Nel banco le attese `visibile:revoke-current-1` e
  `modulo.avviso` diventano deviazioni D-159 in `bench/deviazioni.json`.
- **D-162:** nella griglia `/g/`, quando il nome file si ripete fra le foto della revisione servita, il link è
  `/g/<id>/foto/<posizione>?t=<firma della garanzia>&exp=<adesso+3600>`; le foto con nome unico restano `?sig=`; con `+`
  nell'id nessuna firma (come la 165). La rotta della 165 accettava già la forma `t`. `TestFotoGaranziaFlaskNomiDoppi` (due
  `photo.jpg` e una col nome proprio: posizioni 1 e 2 con `t`, byte tutti diversi, la terza con `sig`).
- **Barra finale:** a `go-baseline` Phoenix serve tutte e sei le rotte `/w/` e `/g/` anche con la barra finale e con le
  barre doppie; il Go lo faceva già con `percorsoPhoenix` (`faccia.go`): la nota della 161 era sbagliata, nessun cambio di
  codice. `TestGaranziaBarraFinale` (sei rotte, buone e rifiutate, GET e HEAD, risposta uguale al byte).
- **VEN-27 / VEN-32:** `TestRifiutoUnicoDiTutteLeRotte` (11 rifiuti di pagina e 13 di foto su `/w/`, `/current`, `/g/`,
  più la vendita nel cestino, tutti identici al byte; mai token né firme nel registro) e
  `TestOgniLetturaPubblicaScriveLaSuaRiga` (le sei azioni pubbliche, una riga per lettura).
- **Voce 27, solo misura:** meccanismo `misura_go` in `tools/banco/browser.go` (campi non confrontati, stampati come
  `MISURA go …`, mai rosso; `TestCampoMisuraGo`); in fondo a `vendite-emetti`, solo sul Go, `indietroDopoEmissione` emette
  una vendita sua (2017), va al registro e torna «indietro», e registra se link e token del PDF ricompaiono. Playwright
  spegne la cache avanti/indietro e la shell headless non la ha: la misura usa un Chromium completo a parte
  (`channel:'chromium'`).
- **Voce 28:** `banco esegui` col livello browser rifiuta anche un'istanza con `manuale_girato` (il solo HTTP resta
  possibile), messaggio distinto per i due casi; sottotest «dopo il manuale rifiutato».
- **Voce 29, senza ganci nel codice di produzione** (vincolo del coordinatore): `internal/vendite/garanzia_lucchetto_test.go`,
  test white-box che tengono il lucchetto delle finestre `/w/` e `/g/`. Togliere il lucchetto li fa fallire; **limite
  accettato dal coordinatore** (equivalente oggi, come nella 163): la mutazione «lucchetto lasciato subito» (Unlock senza
  defer) resta viva su `/w/` e sulla `/g/` muore solo con `-race`, perché il punto da colpire sta fra il Commit e
  `scritta = adesso` e senza un gancio un test non lo apre.
- `docs/SVILUPPO.md`: sezione della 167, nota della 161 corretta, puntatore D-162 nella 165. `docs/domande-aperte.md`:
  voci 27-30 e 32.

## Revisione

0 ALTA, 2 MEDIA, 7 BASSE:
- MEDIA M1 (lucchetto): variante con 8 aperture e la riga non scritta → una riga sola; limite sopra, accettato dal
  coordinatore.
- MEDIA M2: mancavano la prova unica dei rifiuti (VEN-27) e il controllo delle sei azioni pubbliche (VEN-32): aggiunti.
- BASSE corrette: commento superato in `vendita_correzione_test.go`; messaggio della voce 28. BASSE annotate: la misura 27
  può fallire in silenzio (si legge `indietro.errore`); la vendita in più sul solo Go non cambia nessun confronto
  (verificato scenario per scenario); il secondo Chromium usa ~340 MB su 2 GB; la `t` delle foto doppie apre anche la
  pagina `/g/` per un'ora, a chi ha già la pagina; **per la 168:** `docs/manuale/13-vendite-con-garanzia.md:236` parafrasa
  ancora il vecchio avviso.

## Mutazioni

- Implementatore: 11 su 11 uccise, più 2 sui test nuovi di M2.
- Revisore: 22 provate, 19 compilate, **17 uccise, 2 vive** (M1, sopra), 3 non compilano.
- Test del lucchetto ripetuti 20 volte, anche con `-race` e `-cpu=1,4` in parallelo: mai caduti.

## Check e test instabile

`scripts/check` rosso **solo** per `TestLavoratoreFotoCheLoStandaloneAccetta` (voce 32), ricaduto due volte con pc-fisso a
load average 17-19 su 24 core (Basalt al 92-1500% di CPU): tetto di 5 s di CPU del figlio superato di pochi decimi. Il
coordinatore ha considerato verde il check per la 167 (la 167 non tocca `internal/imaging`); la conferma è la CI su
GitHub, su una macchina scarica. Il tetto non si tocca.

## Banco

Con il «memoria libera» del coordinatore (Basalt acceso e carico, Strata spenta, 23 GB, disco al 71%). **s167a verde al
primo giro, nota 8 non comparsa** (terzo giro di fila dopo la 165b):
- HTTP 117 scenari, 1551 passi, 0 inattese; browser 52 scenari, 104 viste, 79 attese, 0 inattese, 0 errori;
- `contaRegistro: standalone 319 chiamate, 20.4 s di attesa; go 319 chiamate, 0.1 s di attesa`; `banco esegui` 1822 s;
- guardia mai scattata (minimo ~21,4 GiB); `banco giu`: «AVANZI: nessuno»;
- `scripts/check` con l'esito verde (anche il test della voce 32, con il carico sceso); copertura: voci 353, chiuse 277,
  rosse 0, parziali 17, aperte 48, fuori v1 11.

**Misura della voce 27** (desktop e telefono uguali, `indietro.errore` «(nessuno)»): con la cache avanti/indietro accesa,
tornando «indietro» dopo l'emissione la scheda è ripresa dalla cache (`indietro.cache` «avanti/indietro»), **il link
ricompare** (`indietro.link` 1) e **il token del PDF resta precompilato**, nonostante `Cache-Control: no-store`. Proposta
D-163 chiesta al coordinatore (ricarica della scheda all'evento `pageshow` con `persisted`); non fatta in questa slice.

## Per il manuale (168)

- Sopra «Revoca link» della versione più recente c'è un avviso: dice che smettono di funzionare anche il collegamento
  «versione aggiornata» e il QR del vecchio programma, finché non si emette una correzione.
- Nei vecchi QR del programma di prima, ogni foto si apre giusta anche quando più foto hanno lo stesso nome.
- Un indirizzo della garanzia con una «/» in più in fondo funziona lo stesso.
