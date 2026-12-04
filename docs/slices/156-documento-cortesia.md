# 156 — Il documento di cortesia (solo l'impaginazione)

- **Fonte:** piano T4.12 approvato da Stefano il 03/12/2026 (`piano-T4.12-bozza.md`, riga 156; scelta tecnica 3; rischi «PDF
  diverso da Chromium» e «QR verso una pagina che non c'è ancora»). Lo standalone a `go-baseline`:
  `SaleDocument.render_html/4`, `render_pdf/1`, `mark/1`, `address_line/2`, `city/3`, `photo_strip/1` (`@max_photos 6`),
  `SaleRevision.seller_email/1`, `OnlineSales.price_display/2` e `document_code/1`; i test di `sale_document_test.exs`.
  Confronto **sul codice**, niente banco (lo dice il piano: il confronto del PDF a scatola chiusa è della 157).
- **Voci:** VEN-20, **parziale** fino alla 157 (`vociDivise`: «impaginazione fatta (156), confronto D-24 e PDF dalla scheda
  nella 157»). **Dipendenze nuove:** nessuna (`golang.org/x/image` c'era già: `draw` per il ritaglio, `webp` per leggere).
  **Migrazioni:** nessuna. **D:** **D-145 estesa** al documento di cortesia (decisione A di Stefano), **D-154** (foto
  illeggibile); vedi «Decisioni applicate».
- **Modelli:** implementatore Opus.
- **Banco:** non serve (piano).

## Cosa fa

### 1. `internal/stampe/cortesia.go`

- **`DocumentoCortesia(c Cortesia, q QRCortesia) ([]byte, error)`**: il PDF già passato da `pdf.Controlla`.
  - `Cortesia` è una revisione sigillata già letta: le colonne di `revisioni_vendite` (anno e numero del documento, data,
    canale, descrizione, numero di serie, prezzo in centesimi o testo importato, mesi e fine della garanzia, condizioni,
    acquirente, venditore con email e email vendite), i **byte delle foto sigillate** nell'ordine e `Sostituita` (la
    revisione non è la corrente: la calcola chi chiama, come `get_current_revision(sale).id != r.id`). Nessun campo di
    stato: il foglio **non può** stampare lo stato della vendita né della garanzia.
  - `QRCortesia` si fa con `NuovoQRCortesia(pubblico, token)`: il QR va a `<pubblico>/w/<token>` (scelta tecnica 3). Il
    token sta in un campo **non esportato dietro un puntatore**: `String`, `GoString`, `Format` (ogni verbo di `fmt`, anche
    `%d` e `%x`), `LogValue` (slog) e `json` non lo mostrano; deve essere di 43 caratteri base64url, altrimenti un errore che
    **non lo cita**.
  - **Senza indirizzo pubblico il documento non esce** (`ErrCortesiaSenzaIndirizzo`, D-145 estesa); un indirizzo che non è
    già nella forma di `apparecchio.ControllaIndirizzo` (`https://host[:porta]`, senza barra finale, percorso o `:443`) è
    `ErrCortesiaIndirizzo`, così il QR non può diventare `https://x//w/…`. Un QR che non si disegna è `errQR`, mai l'errore
    del codice. Il messaggio per il personale lo fa la 157.
- **Impaginazione** (le misure del CSS dello standalone, commento in testa al file): A4, margini 12 × 14 mm;
  - intestazione a due colonne: insegna 20 pt grassetto con **la prima parola in nero e il resto in oro** (#a17b32, si
    divide al primo spazio come `mark/1`), poi ragione sociale, «via - città» (solo con la via), «P.IVA …», email, «Tel. …»;
    a destra «DOCUMENTO DI CORTESIA / GARANZIA» e la tabella «N. documento» `V-AAAA-NNNN`, «Data vendita» GG/MM/AAAA,
    «Canale» (se c'è);
  - filetto, riquadri **VENDITORE** («ragione sociale - insegna», via, «città - Italia», «P.IVA …», email) e
    **ACQUIRENTE** (nome, via, «CAP città (provincia)», «CF/P.IVA …», email, telefono), alti uguali;
  - tabella DESCRIZIONE / PREZZO (la colonna solo con un prezzo; il testo importato com'è), «Rif. …»;
  - **fino a 6 foto** 24 × 24 mm ritagliate al centro (`object-fit: cover`), niente riga senza foto;
  - GARANZIA con **«N mesi — valida fino al GG/MM/AAAA»** e le condizioni con i loro a capo (`pre-line`);
  - il QR di 30 mm e «**Inquadra il QR** per consultare…»;
  - la nota «Documento di cortesia — **NON valido ai fini fiscali**. …»;
  - **«Versione sostituita: il QR conserva questa versione originale.»** solo con `Sostituita`;
  - il piede «insegna — città» e «Grazie per l'acquisto».
- **Email del venditore** (`EmailVenditore`): quella delle vendite se non è vuota, altrimenti quella del negozio
  (`seller_email/1`), nell'intestazione e nel riquadro.
- **Foto (D-154):** decodificate con il decoder del formato (JPEG, PNG, WebP dai byte magici, come
  `MediaStore.image_type/1`; mai `image.Decode`), con i lati entro `imaging.LatoMassimo` (4096 px, il normalizzatore: una
  foto salvata dal Go passa sempre), ritagliate al centro e portate a 283 px (24 mm a 300 dpi, CatmullRom). Una foto
  davvero illeggibile ferma il documento con `ErrFotoCortesia`, «foto N» e la causa del decoder (senza il token: la 157 la
  scrive nel registro dell'applicazione). Dalla settima in poi non si guardano nemmeno.
- **Prezzo:** la colonna è al più metà del corpo; un prezzo importato lungo va a capo dentro la sua colonna (lo standalone
  ha `nowrap` e uscirebbe dal foglio).
- **Pagine:** il testo lungo (descrizione di 2000 caratteri, condizioni lunghe) continua su altre pagine A4; la nota e la
  versione sostituita si dividono fra le pagine; i due riquadri vanno interi alla pagina dopo se non ci stanno (un riquadro
  più alto di una pagina, impossibile con i limiti dei campi, è un errore).

### 2. Motore condiviso

- `internal/stampe/scheda.go`: `flussoScheda` prende `cima` e `fondo` (prima costanti della scheda), così lo usa anche il
  documento di cortesia; `paragrafo` ora usa `dividi`, che divide pezzi con peso **e colore** (l'insegna); i test della
  scheda passano senza cambi.
- `internal/pdf/pdf.go`: `DaImmagine` (un'immagine già decodificata da disegnare con `ImmaginePNG`); il commento di
  `MaxPixelPNG` corretto (fino a 128 MiB per un PNG a 16 bit).
- `tools/copertura/copertura.go`: VEN-20 in `vociDivise`.

## File toccati

- Nuovi: `internal/stampe/cortesia.go`, `internal/stampe/cortesia_test.go`, questa ricevuta.
- Cambiati: `internal/stampe/scheda.go` (flusso con cima e fondo, `dividi`, `tratti`), `internal/stampe/scheda_test.go`
  (`TestSchedaDentroIMargini`), `internal/pdf/pdf.go` (`DaImmagine`, commento di `MaxPixelPNG`), `internal/pdf/pdf_test.go`
  (`TestDaImmagine`), `tools/copertura/copertura.go` e `copertura_test.go` (VEN-20 divisa), `docs/SVILUPPO.md` («Vendite:
  il documento di cortesia»), `docs/manuale/da-scrivere.md`.

## Prove

`CGO_ENABLED=0 -tags nodynamic`. Dati tutti inventati. Le prove leggono il PDF con `internal/pdf/lettura`.

- `TestCortesiaContenutiEOrdine`: una pagina 210 × 297 mm; ordine e testo estratto di tutti i campi; l'insegna in due pezzi
  sulla stessa linea di base; suggerimento e nota interi; l'email delle vendite due volte e quella del negozio mai; **mai**
  «Versione sostituita», «Fattura», gli stati («Emessa», «Reso», «Rimborsata», «Annullata», «Bozza»), «Garanzia valida»,
  «scaduta», «disattivata», il token.
- `TestCortesiaQR`: un solo QR, letto diritto, `https://…/w/<token>`, nel suo posto di 30 mm.
- `TestCortesiaIndirizzoPubblico`: senza indirizzo `ErrCortesiaSenzaIndirizzo`; barra finale, percorso, `http`, `:443`,
  maiuscole, niente schema → `ErrCortesiaIndirizzo`; porta 8443 e IP passano. `TestCortesiaQRNonDisegnato`: un host oltre la
  capacità del QR dà `errQR` esatto.
- `TestCortesiaTokenMaiNegliErrori`: token corto, lungo, con `=`, `/`, `+`, `.`, accenti → errore senza il token; foto
  guasta senza il token; il QR con `%v %+v %#v %s %d %x %q`, da solo, dentro una struttura (campo esportato, non esportato,
  puntatore), `json.Marshal`, slog JSON e testo: mai il token, né in chiaro né in esadecimale.
- `TestCortesiaVersioneSostituita`: una volta, fra la nota e il piede.
- `TestCortesiaFoto`: da 0 a 7 foto (JPEG, PNG, WebP, orizzontali e verticali): `min(n, 6)` immagini 24 × 24 mm sulla stessa
  riga, passo 24 mm + bordo + 2 mm, fra il riferimento e la garanzia.
- `TestCortesiaFotoGuasta` (D-154, A1): vuota, testo, JPEG e PNG troncati, WebP finto, 4097 px di lato → `ErrFotoCortesia`
  con «foto 2: » e la causa; 4096 × 4096, 4096 × 3907 e 3907 × 4096 passano; la settima guasta non conta.
  `TestQuadratoRitagliaAlCentro`.
- `TestCortesiaColori`: i colori del testo letti dal flusso grezzo (operatore `rg` di ogni blocco): insegna nera e oro,
  titolo, etichette dei riquadri e «Grazie» in oro, righe del venditore, nota, «GARANZIA», «Rif.».
- `TestCortesiaFilettoSottoLaColonnaPiuAlta` (solo l'insegna: il filetto sotto «Canale»), `TestCortesiaPrezzo` (il prezzo
  sulla prima riga della descrizione; un prezzo di 120 caratteri a capo nella sua colonna, il filetto sotto),
  `TestCortesiaRiquadriDellaNota` (i bordi della nota e di «Versione sostituita» accanto a ogni riga, anche divise fra due
  pagine), `TestSchedaDentroIMargini` (la scheda della busta su più pagine: righe e rettangoli dentro i 5 mm, i bordi del
  riquadro diviso su ogni pagina).
- `TestCortesiaCampiFacoltativi`, `TestCortesiaEmailVenditore`, `TestCittaAcquirente`, `TestPreLine`,
  `TestEstremiSpaziCollassati`.
- `TestCortesiaRiquadriParti`: riquadri 89 mm, 4 mm in mezzo, alti uguali, testo dentro, la tabella sotto; troppo alti →
  errore.
- `TestCortesiaLunga` (più pagine A4, testo intero, un solo QR, date non valide → errore) e `TestCortesiaDentroIMargini`
  (70 lunghezze delle condizioni: righe e rettangoli sempre fra 12 e 285 mm).
- `internal/pdf`: `TestDaImmagine`.

## Mutazioni

A mano con `to-be-deleted-after-use/slice-156/muta.py` (testo cambiato, `go test ./internal/stampe`, e `./internal/pdf` per
il motore; file rimessi, impronte SHA-256 uguali alla fine). Log `muta-1.log` e `muta-2.log`.
**58 valide: 57 uccise, 0 equivalenti, 1 viva.**

- **Documento** (C01–C50; C46 era un segnaposto, non conta): token (lunghezza, caratteri, controllo tolto), messaggio senza
  indirizzo, date (formato, validazione), limite delle 6 foto (taglio e costante), email delle vendite (spenta, `nil` al posto
  di «vuota»), città dell'acquirente, prefissi su un campo vuoto, versione sostituita (spenta, rovesciata), percorso
  `/w/`, token tagliato nel QR, messaggio perso, insegna in un pezzo, nota non in grassetto, canale sempre, numero di serie
  vuoto, testo della garanzia e dei mesi, «- Italia», «via - città» senza via, `pre-line` tolto, limite dei pixel, WebP
  tolto, ritaglio non centrato, passo e bordo delle foto, riquadro troppo alto, altezza del solo venditore, fondo della
  pagina, larghezza delle colonne, piede, suggerimento, «QR non stampato:», ramo del QR, `String` con il token, codice con
  anno e numero scambiati, data non formattata, margini dei riquadri, posizione dopo i riquadri, foto perse, prezzo
  importato ignorato, spazi non collassati nelle larghezze.
- **Motore condiviso** (S01–S08, P01): pezzi di colore diverso uniti, colore del pezzo ignorato, sfondi oltre il fondo,
  soglie di pagina, ritorno in cima, a capo, `DaImmagine` senza pixel.
- **Primo giro:** 7 vive (C13, C45, C50, S04, S07, P01, S02). Chiuse con prove nuove o più strette: `ptr("")` nei campi
  facoltativi, il venditore più lungo in `TestCortesiaRiquadriParti`, `TestEstremiSpaziCollassati`,
  `TestCortesiaDentroIMargini`, `TestDaImmagine`.
- **Viva: S02** (in `tratti` il colore del pezzo non passa alla riga): il lettore dei PDF non legge i colori, quindi
  l'insegna in oro non si prova con un test. È il controllo a occhio del piano (i due PDF di esempio).

## Mutazioni dopo la revisione

Sul codice cambiato (`muta3.py`, `muta4.py`; log `muta-3.log`, `muta-4.log`, `muta-5.log`; impronte uguali alla fine):
**42 valide: 42 uccise, 0 equivalenti, 0 vive** (5 scritte male che non compilavano, riscritte e uccise; 1 saltata perché
gofmt aveva cambiato il testo, riscritta e uccisa).

- **Indirizzo e token** (N01–N10): controllo dell'indirizzo vuoto, della forma canonica (due modi), del token; il token in
  `String`, `Format`, `LogValue`; `LogValue` vuoto; il QR verso l'indirizzo invece del token; `PercorsoQR` senza barra.
- **QR e foto** (N11–N18): errore grezzo del QR (B7); limite per lato (solo larghezza, 16 milioni di pixel come prima,
  `>=`); causa, numero della foto e `ErrFotoCortesia` persi; errore del decoder ingoiato.
- **Prezzo, testata, riquadri, colori** (N19–N31): colonna senza tetto, prezzo senza a capo, filetto sopra il prezzo, righe
  del prezzo sovrapposte o spostate, filetto sotto l'insegna invece che sotto «Canale» (R25), riquadro della nota senza
  bordo (R03), colori di insegna, titolo, etichette, nota, «Grazie».
- **Motore condiviso** (S01–S08, R09, R04, P01): ora tutte uccise, anche **S02** (il colore del pezzo, viva nel primo giro)
  con `TestCortesiaColori`, **R09** (fondo della scheda) e **R04** (riquadro diviso) con `TestSchedaDentroIMargini`.
- Vive al primo giro e chiuse: N08 (slog con il solo QR) e N23b (righe del prezzo a passo sbagliato), con prove più strette.

## Esito

- `PATH=$HOME/sdk/go1.27.3/bin:$PATH scripts/check` (`check-1.log`, sull'albero finale dopo le mutazioni): **verde**; voci 353: chiuse 63, rosse 0, parziali 218, aperte 61, fuori v1 11 (VEN-20 da aperta a chiusa); segreti e dati veri OK; senza `GESTRIP_BANCO_ESITO`.

## Differenze dallo standalone

1. **Un solo carattere** (DejaVu Sans normale e grassetto, D-24): niente Georgia per insegna, titolo e «Grazie», niente
   Helvetica, niente corsivo per «Grazie per l'acquisto». DejaVu è più largo: con un'insegna lunga il nome e il titolo
   vanno a capo prima.
2. **Larghezza delle colonne dell'intestazione:** copia la regola della tabella automatica di Chromium (contenuto se ci
   sta, altrimenti minimo più una parte proporzionale), non il suo calcolo esatto; il suggerimento del QR è largo al più
   110 mm (`max-width` della cella, che Chromium forse ignora).
3. **Foto ricampionate** a 283 px nel PDF (Chromium incorpora il file intero, ritagliato a vista): il PDF è più leggero, la
   resa a stampa uguale.
4. **Una foto che non si legge ferma il documento** (D-154; lo standalone rifiuta solo se il file manca, con byte guasti
   Chromium disegnerebbe l'icona dell'immagine rotta).
5. **Senza indirizzo pubblico** il documento non esce (D-145 estesa; lo standalone usa sempre l'indirizzo dell'app).
6. **Più pagine:** l'intestazione della tabella non si ripete sulla pagina dopo (Chromium ripete `thead`); i due riquadri
   non si dividono fra le pagine.
7. **Prezzo lungo a capo** nella sua colonna, al più metà del corpo (lo standalone ha `nowrap`).
8. **Emoji e caratteri cinesi, giapponesi e coreani escono «�»** (nessun font Noto, decisione E): Chromium userebbe un font
   del sistema.

- Dopo le decisioni e le correzioni della revisione (`check-2.log`): **verde**; voci 353: chiuse 62, rosse 0, parziali 219,
  aperte 61, fuori v1 11 (**VEN-20 parziale** con la nota di `vociDivise`).

## Decisioni applicate (04/12/2026)

Arrivate tramite il coordinatore dopo la revisione; le righe D le scrive il coordinatore.

- **A (Stefano):** «rifiuta il PDF»: la D-145 vale anche per il documento di cortesia. Senza indirizzo pubblico
  `DocumentoCortesia` rifiuta; il ramo «QR non stampato» e il campo `SenzaIndirizzo` sono tolti.
- **B:** non serve più.
- **C:** VEN-20 resta parziale con `vociDivise` fino alla 157.
- **D-154 (Stefano):** una foto illeggibile ferma il documento, solo per byte davvero illeggibili (dopo A1); l'errore porta
  la causa, senza il token.
- **E (Stefano):** emoji e caratteri cinesi restano «�», senza font Noto (manuale e differenza 8).

## Correzioni dopo la revisione (04/12/2026)

- **A1 (alta):** il limite delle foto era 16 milioni di pixel e rifiutava una 4096 × 4096 già normalizzata: ora i lati
  entro `imaging.LatoMassimo`. Commento di `pdf.MaxPixelPNG` corretto.
- **M1:** il token dietro un puntatore non esportato con il costruttore, `Format` e `LogValue`; prove su `fmt`, struttura
  annidata, JSON, slog.
- **M2:** prove mirate per R09, R04, R25, R22, R03 e i colori (R01/S02 e simili) letti dal flusso grezzo.
- **B1:** l'indirizzo pubblico deve essere già nella forma di `apparecchio.ControllaIndirizzo` (nessun import circolare:
  `stampe` → `apparecchio`); `PercorsoQR` esportato. Nota per la 157 in `docs/SVILUPPO.md`: stesso indirizzo e stesso
  percorso del link mostrato.
- **B2:** la colonna del prezzo al più metà del corpo, il prezzo va a capo.
- **B7:** prova del QR che non si disegna (`errQR` esatto).
- **B3–B5:** annotati qui come chiesto dal coordinatore, senza correzioni:
  - **B3:** parole lunghe senza spazi nell'insegna, nelle righe del venditore o nella città del piede escono dal
    margine (`dividi` lascia sbordare). Lo fa anche Chromium e i dati li scrive il titolare.
  - **B4:** `preLine` usa `unicode.IsSpace` e collassa anche lo spazio non separabile e U+2000…; il CSS collassa solo
    spazio, tab e a capo. Effetto minimo.
  - **B5:** il suggerimento del QR è largo 110 mm, mentre Chromium ignora `max-width` sulle celle e lo terrebbe su
    140 mm (2 righe invece di 3). Sul testo normalizzato del confronto D-24 non cambia niente; da guardare nella 157.

  **B6:** tolta la vecchia differenza 7 (lo spazio dell'insegna), che non era una differenza.

## Controllo a occhio (piano, rischio «PDF diverso da Chromium»)

In `to-be-deleted-after-use/slice-156/occhio/`, dati inventati:
- `1-corrente-6-foto.pdf` e `1-corrente-6-foto-1.png`: revisione corrente, 6 foto sintetiche, QR verso
  `https://negozio.esempio.ts.net/w/<token finto>`;
- `2-sostituita.pdf` e `2-sostituita-1.png`: revisione sostituita, 2 foto, con indirizzo pubblico (rigenerati dopo le
  correzioni; i vecchi «senza indirizzo» sono tolti).
Da guardare prima di pubblicare: insegna nera e oro, foto, impaginazione. **Fatto:** il controllo a occhio richiesto dal
piano l'ha fatto Stefano il 04/12/2026 sull'immagine `1-corrente-6-foto`, con l'esito «impaginazione va bene» (riferito
dal coordinatore). Il QR non apre niente fino alla T4.13 (`/w/`).

## Per il manuale

Niente di visibile in questa slice (il pulsante arriva con la 157). Il contenuto del foglio è in
`docs/manuale/da-scrivere.md`, «Vendite: il documento di cortesia (slice 156)».

## LSP

Non usato: fanno fede `go vet`, `staticcheck` e `scripts/check`.
