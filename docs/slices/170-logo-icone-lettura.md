# 170 — Logo e icone in lettura, e app installabile (ADM-05 lettura, ADM-07 in parte, D-165)

- **Decisione:** piano T4.15 `~/Condivisi/GestRip-Go/piano-T4.15-bozza.md`, approvato da Stefano il 07/12/2026; D-165
  (logo predefinito = icona GestRip; il coordinatore aggiunge «icon-192» alla riga dell'inventario). Via del coordinatore
  del 07/12, 4ª del giro.
- **Voci:** ADM-05 (la lettura; il caricamento è della 171), ADM-07 **resta parziale** (prova dell'app installata su
  HTTPS alla T5, domanda E). Nessuna D nuova (ultima D-167).
- **Modelli:** implementatore Opus (~283k token / ~29 min); revisione e mutazioni Opus (~125k / ~8 min). LSP:
  implementatore sì, 2 chiamate (implementazione dell'interfaccia, riferimenti di `nomeDelNegozio`, che però erano
  vecchi); revisore no.
- **Riga 170 del piano cambiata (coordinatore, 07/12, nessuna D):** il 503 con un file rovinato «solo sul Go» non è nel
  banco (il banco non sa rovinare il file di una sola app, e `solo_go` vuole una D): lo provano i test Go.
- **Decisioni tecniche del coordinatore (07/12, nessuna D):** ripiego del logo = `icon-192` (servita come `image/png`,
  fissato da `TestImmaginiNegozioSenzaLogo`); niente `nosniff` sulle tre rotte, come lo standalone; la riga
  `GET /branding/logo.jpg` dei permessi sotto ADM-07 (`TestUnaVoceUnPermesso`); il commento vecchio di `home.go:21` alla
  175; **pagina interna con il profilo illeggibile = 500** come lo standalone (`shop_name/0` solleva nel layout) e come
  il manifest, al posto del ripiego «Negozio» che la prima versione della slice usava.

## Cosa cambia

- `internal/buste/immagini_negozio.go`: riga di `immagini_negozio` cercata per tipo, byte letti **solo per chiave** con
  `Archivio.Leggi` (forma della chiave, niente link, dimensione, SHA-256), poi confrontati con `byte` e `sha256` della
  riga a ogni lettura; `VersioneLogo()` (primi 12 caratteri della chiave, per la 171).
- `internal/web/marchio.go`: `GET /branding/logo.jpg`, `icon-192.png`, `icon-512.png` con `f.speciale` su tutte e due le
  facce, senza sessione; risposta buona col tipo salvato e `public, max-age=300, must-revalidate`; rovinato, mancante o
  senza archivio → 503 senza corpo con una riga nel registro; DB guasto → 500; senza logo → `icon-192` (D-165).
- Logo nella barra normale e in quella della bottega (`navbar-logo`, 32 px, tondo) e nella conversazione della pagina
  del cliente (chiude il dubbio 4 della 063). Manifest e `apple-mobile-web-app-title` col nome del profilo
  («Negozio» se vuoto).
- `internal/web/guscio.go`: `guscioPer` dà il falso se il profilo non si legge su una pagina interna; `mostra` e
  `mostraPubblica` rispondono con la pagina d'errore 500.
- Banco: passo `logo` della catena (`tools/banco/logo.go`: un PNG inventato 320×200 passa da `Branding.replace/3`,
  riga `GR_LOGO`, l'import copia tre righe `branding_assets` → `immagini_negozio`); HTTP `branding-lettura` (4 passi),
  `pwa-guscio` col manifest; browser `barra-logo`; 8 deviazioni D-165 (senza dati).
- Test: `TestImmagineNegozio{SenzaRiga,Letta,Guasta,SoloPerChiave}`, `TestImmaginiNegozio{SenzaLogo,DalLogo,Guaste}`,
  `TestBarraConIlLogo`, `TestManifestConIlNomeDelNegozio`, `TestPaginaInternaProfiloIlleggibile`; nel banco
  `TestComandoLogo`, `TestScriptLogoComeIlCaricamento`, `TestLeggiEsitoLogo`, `TestLogoSintetico`,
  `TestScenarioBrandingLettura` e 5 casi in `TestSuLaCatenaSiFerma`.

## Revisione

0 ALTA; 1 MEDIA **sistemata**: nessun test provava lo SHA-256 (tutti i file rovinati cambiavano anche la lunghezza);
aggiunto «un byte cambiato, stessa lunghezza» in `TestImmagineNegozioGuasta`, che uccide la mutazione «controllo SHA
tolto». BASSE: confronti SHA doppioni voluti (schema + archivio); `Content-Type = nil` sul 503 forse inutile; profilo
illeggibile nella testa delle pagine (**sistemato**, sopra); «GestRip» nella barra senza lo `span` dello standalone
(c'era già, conta per la 172); nessun test HEAD sulle tre rotte; `pwa-guscio` vede sempre «Negozio».

## Mutazioni

24 che compilano, 20 uccise. Vive: 3 sui confronti SHA doppioni (voluti), 1 «tutti gli SHA tolti» uccisa dopo il test
nuovo; la riga «503 senza tipo» è equivalente. La mutazione «ripiego "Negozio" col profilo illeggibile» è uccisa da
`TestPaginaInternaProfiloIlleggibile`.

## Banco

Con il «memoria libera» del coordinatore (~48 GB, Qwen4 512K acceso e stabile, carico ~1). **s170a verde al primo giro:**
- HTTP 119 scenari, 1558 passi, 0 inattese; browser 54 scenari, 108 viste, 87 attese, 0 inattese, 0 errori.
  `branding-lettura` e `barra-logo` uguali sulle due app con i dati.
- `contaRegistro: standalone 323 chiamate, 15.6 s; go 323 chiamate, 0.1 s`. Nota 8 assente (sesto giro di fila).
  Durata 1757 s; guardia mai scattata (minimo ~46 GiB). `banco giu`: «AVANZI: nessuno».
- Copertura con l'esito di s170a: voci 353, chiuse 278, rosse 0, parziali 19 (+2: ADM-05 e ADM-07), aperte 45 (−2),
  fuori v1 11. **ADM-05 e ADM-07 in `vociDivise`** (decisione del coordinatore, 07/12): senza la riga sarebbero
  risultate chiuse (280). ADM-05 la toglie la 171; ADM-07 resta fino alla prova su HTTPS della T5.

## Per il manuale

- Il logo del negozio compare piccolo e tondo nella barra in alto di ogni pagina e nella conversazione della pagina del
  cliente; senza un logo caricato si vede l'icona di GestRip.
- L'app installata sul telefono prende il nome del negozio dal profilo («Negozio» se il nome è vuoto).
