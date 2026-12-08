# 172 — Colori della barra e grandezza del logo (ADM-06)

- **Decisione:** piano T4.15 `~/Condivisi/GestRip-Go/piano-T4.15-bozza.md`, approvato da Stefano il 07/12/2026 (riga 172,
  scelte tecniche 1, 2, 4, 7, 9). Via dell'Orchestratore dell'08/12 (ok diretto di Stefano «ok x stanotte»), 1ª del giro.
- **Voci:** ADM-06 chiusa. Nessuna D nuova (ultima D-167).
- **Modelli:** implementatore Opus (~315k token / ~20 min); revisione e mutazioni Opus (~186k / ~11 min); correzioni
  dopo la revisione e dopo il banco s172a fatte dalla sessione principale. LSP: implementatore no, revisore 5 chiamate
  (3 utili: chiamanti di `guscioPer`, definizione di `rottaConGuscio`; 2 fallite su un file non tracciato).
- **Decisioni del coordinatore (08/12, nessuna D):**
  - **riga 172 del piano cambiata** (come la 169): lo standalone salva con un evento LiveView, quindi lo scenario HTTP
    `aspetto-barra` è di sola lettura; salvataggio e valori limite (`#12345`, `red`, 10/100/«abc») li prova il browser
    `colori-barra`;
  - colori non validi: 200 su `POST /settings/shop/aspetto` con la pagina e il messaggio (stessa forma della 169);
  - inchiostro della barra con selettori sotto `.navbar-tinted`, markup della barra come lo standalone;
  - `strings.TrimSpace` al posto di `String.trim/1` (differenze solo su spazi Unicode rari, commento nel codice);
  - controllo dopo la pulizia limitato a `bench/dopo-browser` (un solo scenario);
  - **`style=""` vuoto** sulla barra senza scelta (banco s172a): LiveView stampa uno `style` nil come attributo vuoto
    (`shop_appearance_test.exs:223` a `go-baseline`); il Go fa lo stesso, il confronto del banco non si tocca.

## Cosa cambia

- Dominio `internal/buste/aspetto.go`: `LeggiAspetto`, `SalvaAspetto`, `Aspetto.CSS`, `Aspetto.Colorata` come
  `Branding.Appearance` (colori `#RRGGBB` dopo il trim o niente; grandezza 24–64, illeggibile 40; valori letti
  ricontrollati, mai riparati). Tre chiavi e `branding.appearance_updated` (`{"bg","size","text"}`) in una transazione.
- `POST /settings/shop/aspetto` solo titolare (tabella dei permessi, CSRF); sezione «Colori della barra» in
  `/settings/shop` con anteprima in `app.js` (nessuna richiesta; senza JavaScript il salvataggio funziona).
- Barra di ogni pagina interna (`guscio.go`, `base.html`): `style` e `navbar-tinted` solo da valori ricontrollati;
  `style=""` vuoto finché il titolare non sceglie.
- Banco: HTTP `aspetto-barra` (sola lettura), browser `colori-barra` per ultimo, e dopo il browser
  `tools/banco/aspetto.go` toglie le tre chiavi dalle due app e rilancia `bench/dopo-browser/aspetto-barra-tolto`;
  con una cartella di scenari diversa dal solito il controllo si salta con un messaggio (le chiavi si tolgono lo stesso).

## Revisione

0 ALTA, 1 MEDIA, 3 BASSE.
- MEDIA (sistemata): il test «verde» di `TestAspettoDopoIlBrowser` ritoglieva le chiavi del Go invece di contarle; ora
  conta `navbar_%` e vuole 0.
- BASSE: casi 23 e 65 della grandezza aggiunti; cartella `dopo-browser` mancante gestita con un test; tre letture in
  più per pagina interna come lo standalone (annotata).

## Mutazioni

- Implementatore: 27; 25 uccise, 1 non compila, 1 viva (pulizia del Go saltata), poi uccisa dal test corretto.
- Revisore: 25, tutte compilano; 23 uccise, 2 vive (limite 65, pulizia del Go) poi uccise dai test nuovi (rifatte a mano).

## Banco

- s172a: HTTP 121 scenari, 6 inattese tutte in `aspetto-barra` più 4 in `aspetto-barra-tolto`: `style=""` dello
  standalone contro l'attributo assente del Go; browser verde (55/110, 0 inattese). Corretto il Go (decisione del
  coordinatore).
- s172b **verde**: HTTP 121/1587, 0 inattese; browser 55/110, 87 attese, 0 inattese; dopo la pulizia 1/4, 0 inattese;
  contaRegistro 17,5 s; 1807 s; memoria minima ~36 GiB. Nota 8 assente in tutti e due i giri.
- Copertura con l'esito s172b: 353, chiuse 280, rosse 0, parziali 18, aperte 44, fuori v1 11.

## Per il manuale

- In «Impostazioni del negozio» il titolare trova la sezione «Colori della barra»: colore di sfondo, colore del testo e
  grandezza del logo (da 24 a 64 px).
- Mentre sceglie, l'anteprima sotto il modulo mostra subito la barra, senza salvare.
- «Salva colori» applica i colori a tutte le pagine e conferma con «Aspetto della barra aggiornato.».
- Un colore non valido non salva niente e mostra «Colori non validi (formato #RRGGBB richiesto).».
- Una grandezza fuori misura si porta al limite più vicino; una grandezza illeggibile vale 40.
- Finché non si salva nessuna scelta, la barra resta quella di sempre. Il dipendente vede i colori ma non la sezione.
