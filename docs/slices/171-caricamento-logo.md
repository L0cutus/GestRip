# 171 — Caricamento del logo (ADM-05)

- **Decisione:** piano T4.15 `~/Condivisi/GestRip-Go/piano-T4.15-bozza.md`, approvato da Stefano il 07/12/2026 (riga 171,
  scelta tecnica 6). Via del coordinatore del 07/12, 5ª e ultima del giro del 7/12.
- **Voci:** ADM-05 chiusa (tolta da `vociDivise`, dove l'aveva messa la 170). Nessuna D nuova (ultima D-167).
- **Modelli:** implementatore Opus (~367k token / ~29 min); revisione e mutazioni Opus (~167k / ~10 min); correzioni
  dopo la revisione Opus (~141k / ~18 min). LSP: non usato (implementatore, revisore, correzioni).
- **Decisioni del coordinatore (07/12, nessuna D: casi raggiungibili solo con richieste costruite a mano, il negozio
  non li vede):**
  - figlio oltre i suoi limiti (CPU, memoria, 10 s di orologio) → lo stesso messaggio dello standalone «Il file deve
    essere un'immagine JPG, PNG o WebP (fino a 16 megapixel).»;
  - `centrato_trasparente` copia il `paste` con maschera di Pillow (bordi semitrasparenti più scuri): difetto dello
    standalone in `docs/domande-aperte.md`, il coordinatore lo porta a Stefano;
  - icone di `centrato_trasparente` sempre RGBA come Pillow;
  - margine «1e400»/«2e308» (`Float.parse` dà `:error`) → 0; margine di 309 cifre: lo standalone va in crash (500), il
    Go non lo copia e usa 0 (voce 13 di `docs/domande-aperte.md`, riga in SVILUPPO);
  - JPEG con un lato oltre 65500 px rifiutato come libjpeg; figlio che non parte → 500 come `System.cmd` con `:enoent`;
  - parametri della query uniti come Phoenix (il corpo vince); una parte file chiamata `modalita`/`sfondo`/`margine`
    riporta al predefinito;
  - guardie del solo Go (16 campi di 4 KiB prima del file, `maxParti` = 16) tenute e annotate.

## Cosa cambia

- `POST /settings/logo` (`internal/web/logo.go`, `rottaConFile`, solo titolare, CSRF): limite di Plug, 8 000 000 di
  byte contati sui contenuti delle parti, oltre 413; per ogni nome l'ultima parte; file con nome vuoto scartato.
- Disegno nel figlio `gestrip image-worker`, verbo `marchio` (`internal/imaging/marchio.go`): 512 MiB, 8 s di CPU, file
  da 1 byte a 8 MiB, JPEG/PNG/WebP dai byte, un fotogramma (MPO, APNG, WebP animati rifiutati), al massimo 16 MP e 65500
  px di lato, rotazione EXIF; logo JPEG q90 su bianco, icone PNG 192 e 512 nelle quattro modalità. Il padre controlla
  solo l'uscita del figlio (`leggiMarchio`).
- Tutto o niente (`internal/buste/marchio.go`): il disegno fuori dal lucchetto; sotto il lucchetto dei media i tre file,
  poi una transazione con tre UPSERT in `immagini_negozio`, `logo_modalita`/`logo_sfondo`/`logo_margine`,
  `branding.updated` e le chiavi vecchie in coda; un guasto annulla la transazione e mette in coda le chiavi nuove.
- Messaggi (302 a `/settings/shop`): «Logo aggiornato. Le icone PWA sono state rigenerate.», «Il file deve essere
  un'immagine JPG, PNG o WebP (fino a 16 megapixel).», «Logo non salvato: riprova.», «Nessun file selezionato.».
- Sezione «Logo e icone» (`#shop-logo`) con l'anteprima `?v=` e le ultime scelte.
- Banco: `corpo_multipart` nei passi (`tools/banco/multipart.go`, file generati dal banco: PNG e JPEG inventati,
  testo, vuoto, 8 050 000 byte); scenario HTTP `bench/scenari/branding-caricamento.json`, 24 passi, `in_fondo`.
- Il dubbio 7 (logo oltre 16 MiB) è solo teorico: stesso CHECK `1..16777216` su `branding_assets` (standalone) e
  `immagini_negozio` (Go), «Logo non salvato: riprova.» in tutti e due.

## Revisione

0 ALTA; 1 MEDIA (margini enormi, **sistemata** come sopra); BASSE: test mancanti (sotto), limite di libjpeg 65500
(**sistemato**), figlio che non parte (**sistemato**), parametri della query e parte file (**sistemati**), guardie del
solo Go (annotate), commenti vecchi su ADM-05 in `home.go:21` e `preventivo.go:42` (alla **175**). In lista: una query
codificata male il Go la scarta in silenzio, Plug risponde 400.

## Mutazioni

31 compilanti nella revisione: 25 uccise, 6 vive (ultima parte vince per file e `modalita`, limite 8 000 000 fissato con
la costante, q90, incolla con maschera, MPO). Dopo le correzioni **tutte e 6 uccise** da test nuovi
(`TestCaricaLogoParametri`, `TestCaricaLogoTroppoGrande` al byte, `TestMarchioLogoQualita90`,
`TestMarchioIncollaConMaschera`, caso Ultra HDR in `TestMarchioRifiuti`), verificate applicando la mutazione.

## Banco

Con il «memoria libera» del coordinatore (~47 GB, Qwen4 stabile, Strata spento).
- **s171a:** HTTP verde (120 scenari, 1582 passi, 0 inattese; `branding-caricamento` uguale sulle due app, 413
  compreso); browser **4 inattese** in `barra-logo` (della 170): l'attesa fissa «naturale 320x200» era il logo della
  catena, ma il livello browser gira dopo l'HTTP e `branding-caricamento` (`in_fondo`) lascia il logo ruotato 180×300;
  standalone e Go davano tutti e due 180×300. Correzione: tolto `atteso_dati` da `bench/browser/barra-logo.json` (il
  campo resta confrontato fra le due app). Rilancio approvato dal coordinatore.
- **s171b verde:** HTTP 120 scenari, 1582 passi, 0 inattese; browser 54 scenari, 108 viste, 87 attese, 0 inattese, 0
  errori. `contaRegistro: standalone 323 chiamate, 17.2 s; go 323 chiamate, 0.1 s`. Nota 8 assente in tutti e due i
  giri. Durata 1812 s; guardia mai scattata (minimo ~46 GiB). `banco giu`: «AVANZI: nessuno».
- Copertura con l'esito di s171b: voci 353, chiuse 279 (+1, ADM-05), rosse 0, parziali 18, aperte 45, fuori v1 11.

## Per il manuale

- Nelle impostazioni del negozio, sezione «Logo e icone» (solo il titolare): si sceglie un'immagine JPG, PNG o WebP
  (fino a 16 megapixel e 8 MB), il modo in cui riempire le icone, lo sfondo e il margine; «Logo aggiornato. Le icone
  PWA sono state rigenerate.» conferma. Un file che non è un'immagine dà «Il file deve essere un'immagine JPG, PNG o
  WebP (fino a 16 megapixel).»; senza file «Nessun file selezionato.».
