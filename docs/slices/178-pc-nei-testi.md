# 178 — «apparecchio» → «PC» nei testi del programma, bordi delle icone (D-170, D-180)

- **Decisione:** D-170 (Stefano, 08/12/2026: «con "apparecchio" si possono intendere tante cose tipo cellulare,
  tablet») e D-180 (Stefano, 08/12/2026: «sistemali», bordi delle icone in `centrato_trasparente`). Slice corta fuori
  tappa, prima del giro della T4.14. Via dell'Orchestratore del 09/12 alle 00:37 (ok diretto di Stefano), 1ª del giro.
- **Voci:** nessuna chiusa né parziale. D-170 e D-180 fatte; D-171 annotata nella voce 34; voce 38 nuova, nata chiusa.
- **Modelli:** implementatore Opus (~169k token / ~24 min, due giri: lavoro e correzioni della revisione); revisione
  Opus con mutazioni (~126k / ~28 min). LSP: implementatore 1 uso (riferimenti di `componiAlfa`, utile solo come
  conferma di grep); revisore no.

## Cosa cambia

- **Testi (D-170):** «PC» al posto di «apparecchio» in tutto quello che legge una persona: pagine `backup.html`,
  `base.html`, `configura.html`, `ripristino.html`; messaggi di `internal/web/backup.go`, `backup_remoto.go`,
  `raccolta_pagina.go`; `internal/backup/stato.go`, `notturno.go`, `remoto.go`; uscite e avvisi della console
  (`cmd/gestrip/main.go`, `backup_remoto.go`). Esempi: «Crea la chiave del PC», «Chiave pubblica del PC», «I dettati
  raccolti restano solo su questo PC». Gli avvisi delle opzioni di sviluppo dicono «… solo per lo sviluppo e il banco, mai
  sul PC del negozio» (chi sviluppa lavora anche lui su un PC). Dopo la revisione: «file del PC» → «file di
  configurazione del PC», «Chiedi a chi ha installato GestRip di configurare la chiavetta…».
- **Non cambiano:** pacchetto `internal/apparecchio`, identificatori, flag, `/etc/gestrip/apparecchio.conf`, chiavi
  di configurazione, JSON, e il commento `gestrip-apparecchio` della chiave SFTP (si vede in coda alla chiave pubblica,
  ma è un identificativo e le chiavi già nella Storage Box lo hanno: cambiarlo sarebbe una scelta di prodotto, in lista).
- **Icone (D-180):** `incollaConMaschera` diventa `componiAlfa` (`internal/imaging/marchio.go`), la formula di
  `Image.alpha_composite` di Pillow (`AlphaComposite.c`, interi a 7 bit). Sulla tela vuota di `centrato_trasparente`: il
  pixel con alfa > 0 resta quello dell'originale, alfa 0 dà (0,0,0,0). Misurato con Pillow 10.2: (200,100,50,128) resta
  tale (lo standalone dava (100,50,25,64)); (10,20,30,1) resta (lo standalone lo cancellava). Il revisore l'ha
  confrontata su 1 048 576 pixel, anche con tele non vuote: 0 differenze. Banco: nessuna deviazione da annotare
  (`branding-caricamento` non usa `centrato_trasparente`, `branding-lettura` confronta byte importati, non ridisegnati).
- **Test:** 7 frasi attese cambiate; `TestTestiDiconoPC` nuovo; `TestPaginaCopiaRemotaChiaveIlleggibile` nuovo;
  `TestMarchioIncollaConMaschera` → `TestMarchioComponiAlfa` e `TestComponiAlfaComePillow` (13 casi misurati con Pillow);
  controlli in più sui testi della console (`chiave-sftp`, `backup-remoto`, avvisi dei lavori spenti e dell'import) e
  sugli errori del backup.
- **Banco:** `bench/deviazioni.json` (testo «go» della D-07), `bench/manuale/schermate.json` (descrizioni), commenti di
  `tools/banco/browser/manuale.mjs`.
- **Documenti:** manuale cap. 11 (citazioni dei testi allineate, tolte le parentesi «(nella pagina: …)») e glossario
  (tolta «Chiave dell'apparecchio»; «File di configurazione del PC» resta l'unica voce); `docs/SVILUPPO.md` (D-170, D-180
  nella sezione del logo, avvisi di sviluppo); `docs/domande-aperte.md` (voce 34 con la D-171, voce 38 nata chiusa).

## Revisione

0 ALTA. 2 MEDIA: figure del manuale con il testo vecchio (rifatte, sotto); 10 testi nuovi senza test (aggiunti). 3 BASSE:
«file del PC» ambiguo e «chi ha installato il PC» (corretti); commento `gestrip-apparecchio` della chiave (lasciato, voce 39 di
`docs/domande-aperte.md`). Grammatica di tutte le frasi cambiate riletta: a posto. Nessun identificatore, flag o nome di file cambiato.

## Mutazioni

Revisore: 34, tutte compilano; 23 uccise, 11 sopravvissute (1 equivalente: il `continue` per alfa 0, che con la formula
dà comunque il pixel della tela). Le 10 vere, sui testi nuovi, rifatte dall'implementatore dopo i test aggiunti: 13 su 13
uccise (comprese tre in più).

## Banco

s178a **verde al primo giro** (memoria libera del coordinatore, 01:24): HTTP 123/1612, 0 inattese; browser 55/110, 87
attese, 0 inattese; dopo-browser 1/4; contaRegistro standalone 16,9 s, Go 0,2 s; 1797 s; memoria minima ~46,7 GiB. Nota 8
assente. `scripts/check` con l'esito: uscita 0, copertura 353, chiuse 282, rosse 0, parziali 18, aperte 42, fuori v1 11
(invariata).

`banco manuale -nome man` su un'istanza sua: 68 schermate, 65 s, minimo ~47 GiB, guardia mai scattata. Cambiano davvero
4 figure (`10-raccolta-dettati-desktop`, `11-backup-pagina-desktop`, `11-copia-remota-desktop`,
`11-copia-remota-chiave-desktop`); altre 5 diverse solo per date, numeri o rumore (`06-*`, `09-storico-lotto`,
`13-garanzia-rifiuto`), rimesse come prima. **Le 4 figure nuove non sono in questo commit**: pagina per Stefano in
bacheca (`https://otto-vps.tail37c945.ts.net/docs/pagine/gestrip-178-figure.html`), commit a parte dopo il suo ok (come la
160, d'accordo col coordinatore). Fino ad allora il testo del cap. 10–11 cita i testi nuovi e le figure mostrano quelli
vecchi.

## Per il manuale

- Nelle pagine e nei messaggi del programma la parola «apparecchio» non c'è più: si dice «PC» («Chiave del PC», «Crea la
  chiave del PC», «I dettati raccolti restano solo su questo PC»).
- I messaggi del backup parlano del «file di configurazione del PC» e dicono di chiedere «a chi ha installato GestRip».
- Le icone dell'app fatte dal logo con lo sfondo trasparente hanno i bordi uguali al logo, non più scuri.
