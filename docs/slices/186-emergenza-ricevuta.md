# 186 — Registro di emergenza: ricevuta PDF e «Condividi / Stampa» (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 186,
  scelte tecniche 8, 10, 12; D-174 per l'emoji del riquadro, D-176 per i pulsanti a evento chiuso). Via
  dell'Orchestratore dell'11/12 (ok diretto di Stefano), **3ª del giro** (la 184 è rinviata).
- **Voci:** EME-15 chiusa; EME-20 in `vociDivise` fino alla 188 (i pulsanti «Condividi» di riepilogo e pacchetto
  arrivano con 187 e 188; coordinatore, 11/12); EME-19 resta in `vociDivise`. Nessuna D nuova.
- **Modelli:** implementatore Opus (~339k token / ~38 min in tre giri: lavoro, ritocchi del coordinatore, correzioni
  della revisione); revisione Opus in sola lettura (~147k token / 3 min), poi mutazioni. LSP: implementatore 2 chiamate
  (implementazioni dell'interfaccia `Emergenza`, riferimenti di `leggiRiga`), revisore no.

## Cosa cambia

- `internal/emergenza/ricevuta.go`: `Registro.Ricevuta` cerca la riga **insieme all'evento** (`WHERE id = ? AND
  evento_emergenza_id = ?`): una riga di un altro evento, una riga o un evento che non ci sono danno `ErrRigaNonTrovata`.
  Testata del negozio come `shop_name`, `address_line`, `fiscal_line` (le tre varianti di P.IVA e C.F.). **Titolo, avviso
  e piè in costanti** (`TitoloRicevuta`, `AvvisoRicevuta`, `PiedeRicevuta`) fissate da `TestTitoloRicevuta`: la scritta
  di testa è nella domanda al commercialista e un cambio è di una riga (coordinatore, 11/12).
- `internal/stampe/ricevuta_emergenza.go`: A4, margini 18×16, riquadro senza l'emoji «📋» (D-174), tabella, TOTALE, piè;
  importi col punto e il meno sullo storno, data e ora di Roma, «Cliente» solo se c'è. Titolo del PDF «Ricevuta emergenza
  #N/AAAA» come lo standalone (`pdf.Documento.Titolo`, nuova, una riga in `internal/pdf/pdf.go`; la 188 deve portare
  `/Info` nel pacchetto). Nome del file `ricevuta-em-AAAA-NNNN.pdf`.
- `internal/web/emergenza_documenti.go`: `GET /emergenza/{id}/riga/{riga}/ricevuta.pdf` con la risposta comune della 185
  (`application/pdf; charset=utf-8`, inline o attachment con `?download=`, no-store, no-referrer, 404 «Documento non
  disponibile.» anche con generatore guasto o uscita che non inizia con `%PDF-`; la causa va nel registro
  dell'applicazione). Pulsanti «📄 Ricevuta» e «📲 Condividi / Stampa» (`data-share-pdf`, ripiego `?download=1`) su righe
  e storni, anche a evento chiuso (D-176).
- Fixture di Chromium dello standalone su dati inventati (`internal/pdf/lettura/testdata/chromium-ricevuta-emergenza-
  {riga,storno}.pdf`), generate dall'implementatore con un container una tantum dell'immagine `gestrip-standalone:fab-225`
  senza rete (accettato dal coordinatore per questa volta; d'ora in poi container e istanze solo su richiesta). La
  revisione ha controllato: solo dati inventati, nei metadati solo il Creator di HeadlessChrome. Snippet per rigenerarle
  nella sezione della 186 di `docs/SVILUPPO.md`.
- Banco: scenario HTTP `emergenza-ricevuta`: pulsanti di `/emergenza/1` (D-176), ricevuta della riga 1, dello storno 2
  (anche `?download=1`) e di `%2B1/riga/001` con `pdf:formato` 210×297 e `pdf:testo` (D-174: «📋» tolta); 404 per evento
  inesistente, righe inesistenti, id non validi. La «riga di un altro evento» è provata solo nei test Go: la catena ha un
  solo evento.

## Differenze dallo standalone accettate (coordinatore, 11/12)

- Generatore guasto: stesso 404 dello standalone, ma la causa finisce nel registro dell'applicazione.
- Importi oltre i mille miliardi: le colonne si sovrappongono invece di rifiutare la ricevuta (dal modulo non ci si
  arriva). Solo ricevuta.
- Spazi doppi e a capo in descrizione e cliente: Chromium li compatta (HTML), il Go li disegna come sono; solo visivo,
  solo con dati forzati (rilievo BASSO della revisione, ragionato).

## Revisione

Nessuna ALTA. Verificati sul codice: testi identici a `receipt_html/3`, testata fiscale, ricerca della riga con l'evento,
404 unico, intestazioni, pulsanti, scenario e righe D-174/D-176, fixture pulita.
- MEDIA (TOTALE con 4 mm sopra invece di 3: `.tot` perde contro `table.det td` per specificità): confermata sulla
  fixture (11,38 mm fra le linee di base), **corretta** prima del banco; `TestRicevutaEmergenzaPaddingDelTotale`.
- BASSE chiuse: `TestRicevutaEmergenzaDentroIMargini` misura anche il bordo destro e cima/discesa;
  `TestRicevutaEmergenzaStili` (corpi, grassetti, colori e i 7 rettangoli, con i valori scritti per esteso); frase sulla
  riga di un altro evento e snippet delle fixture in SVILUPPO.

## Mutazioni

Revisore Opus, prima del giro finale del banco: **26 mutazioni**, tutte compilano, **25 uccise** (riga cercata senza
l'evento, «vuoto = assente», C.F. ignorato, riga fiscale senza P.IVA, separatore, città senza via o vuota, «Negozio»,
zeri del nome del file, titolo/avviso/piè, «Cliente» sempre, data in UTC, meno dello storno, TOTALE con l'imponibile,
titolo del PDF, padding del TOTALE, margine destro, margini in basso, sempre inline, `%PDF` senza trattino, 500 al posto
del 404, pulsanti solo a evento aperto). Sopravvissute: margine in basso spostato a 287 mm, **buco vero** (la ricevuta
normale non arriva in fondo alla pagina), chiuso con `TestRicevutaEmergenzaMargineInBasso` (nome del negozio lunghissimo
su più pagine: righe fra 18 e 279 mm, salto di pagina giusto); `haRotta` della ricevuta sostituito da `true`,
**equivalente** (la rotta c'è sempre, la garantisce la riga di `tabellaPermessi`).

## Banco

- **s186a (rosso, non per la nota 8, 8 inattese):** negli scenari della 180 (`emergenza-lettura[3,17,18]`,
  `emergenza-lettura-dipendente[3]`) la riga di storno era confrontata intera e nel Go conteneva i pulsanti a evento
  chiuso (D-176: lo standalone li nasconde con `:if={is_nil(@event.closed_at)}` su tutte le righe,
  `emergency_live.ex:535`). Una riga di deviazione non si può scrivere, perché il testo contiene l'ora che cambia a ogni
  giro: il campo diventa il tag «STORNO» (`.emergency-reversal-tag@1`), con i sotto-campi della riga già tutti confrontati
  (scelta tecnica del capo-slice, comunicata al coordinatore). In `emergenza-ricevuta` era rimasta l'attesa
  `pdf:testo=(non un PDF)` del database vuoto (`atteso_dati` non toglie una chiave): tolta. Memoria minima 43 GB, 31 min.
- **s186b (verde al secondo giro):** HTTP 129 scenari, 1720 passi, 0 inattese, 0 errori; browser 58 scenari, 116 viste,
  0 inattese; nota 8 assente. Memoria minima 42 GB, 31 min. Copertura con l'esito: voci 353, chiuse 292, rosse 0,
  parziali 27, aperte 23, fuori v1 11.

## Per il manuale

- Su ogni riga del registro, anche sugli storni, ci sono «📄 Ricevuta» (apre il PDF in una nuova scheda) e «📲 Condividi /
  Stampa» (sul telefono apre il menu di condivisione, altrimenti scarica il file).
- I due pulsanti restano anche dopo la chiusura dell'evento, per dare una copia al cliente giorni dopo.
- La ricevuta è un A4 con i dati del negozio (P.IVA e C.F.; se il C.F. manca si ripete la P.IVA), il riquadro
  «Documento commerciale d'emergenza», numero e anno, data e ora, cliente, la riga con imponibile, IVA e totale, il
  pagamento.
- Gli importi usano il punto (35.50 €); uno storno ha gli importi col meno.
- Il file si chiama `ricevuta-em-AAAA-NNNN.pdf`.
- Se la riga non esiste o è di un altro evento, la pagina dice solo «Documento non disponibile.».
