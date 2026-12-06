# 165 — Le foto dei vecchi QR Flask `/g/{id}/foto/{nome file}` (T4.13)

- **Piano:** `piano-T4.13-bozza.md` (approvato da Stefano il 05/12/2026), riga della 165; risposta **F** (D-122 e D-100
  estese alle foto `/g/`).
- **Voci:** **VEN-29** fatta nel codice (come VEN-28, resta la prova dal vivo H: se alla 168 non è fatta, resta parziale
  «in attesa della prova dal vivo»).
- **D applicate:** D-122 (limite di 600 foto al minuto e finestre delle righe come le foto `/w/`), D-100 (foto mai senza
  riga, 500 sul guasto), D-47 (tipo servito), D-160, D-138. Nessuna D nuova nel codice; la **voce 30** è diventata la **D-162** (Stefano, 06/12), da fare nella 167. Voce nuova **31**.
- **Regola nuova (Stefano, 06/12/2026):** banco caduto solo per la nota 8, in `docs/SVILUPPO.md` («Ogni slice»), in questo
  commit.
- **Riferimento dello standalone:** `go-baseline` = `302439d` (`legacy_photo`, `legacy_photos/2`,
  `read_legacy_public_photo_filename/5`, `read_legacy_public_photo/5`, `sign_sale_photo`, `positive_decimal`).
- **Modelli:** implementatore Opus (~286k token contati dallo strumento / ~25 min di orologio, più correzioni ~35k / ~15
  min); revisione Opus (~129k / ~9 min). LSP: usato poco dall'implementatore (3 chiamate, quasi inutili: indice vecchio),
  non dal revisore.

## Cosa cambia

- `internal/firmeflask`: `VerificaFotoVendita` e `FirmaFotoVendita` sul testo `vendite/<id>:<nome>:<exp>` (32
  esadecimali minuscoli); vettore dello standalone nei test.
- `internal/vendite/garanzia_flask_foto.go`: rotta delle foto con due forme. Se `sig` c'è (anche vuoto) conta solo `sig`
  e la foto si cerca per nome file (la prima in ordine di posizione); altrimenti la forma vecchia `t` con il nome letto
  come posizione (`allaPosizione` della 163). `sig[]=` vale come assente; per `t` vince l'ultimo valore, come Plug. A ogni
  lettura le condizioni di `queryFlask` della 164, poi solo le foto della revisione servita (mai la bozza né una revisione
  vecchia). Coda comune con le `/w/` in `serviFotoGaranzia` (dominio) e `rispostaFotoGaranzia` (web); ripiego sul tipo
  registrato solo per `/g/` (`image_type/2`), poi `tipoServito` (D-47). Righe `sale.public_photo_viewed`/`denied` con le
  finestre D-122; limite delle foto controllato prima di tutto.
- La pagina `/g/` ora ha la griglia: link firmati `?sig=&exp=` con scadenza adesso + 3600 secondi, id codificato con
  `segmentoPhoenix` e query come Plug. Come lo standalone, se l'id del percorso non è fatto di sole cifre (`/g/+4711`) la
  griglia non firma: `sig=` vuoto e la foto dà 404 (con `04711` firma su 4711).
- Banco: scenario HTTP **`garanzia-flask-foto`** (forma dei link, tipo e dimensioni; mai i byte), firme controllate da
  `TestFirmeScenarioGaranziaFlaskFoto`.
- `docs/SVILUPPO.md`: sezione della 165 e regola della nota 8. `docs/domande-aperte.md`: voce **30** (nomi file doppi).

## Revisione

0 ALTA, 0 MEDIA, 2 BASSE, corrette:
- BASSA: con `/g/+4711` il Go firmava la griglia sul numero e mostrava le foto; lo standalone dà `sig=` vuoto e 404
  (`positive_decimal` vuole solo cifre). Ora il Go fa come lo standalone, con test di dominio e web.
- BASSA: tre mutazioni vive (sotto), uccise con test nuovi.
- Nota senza azione: i nomi file `.` e `..` li ripulisce il mux di Go (redirect), non Phoenix; caso irrealistico.
- Domanda dell'implementatore, verificata sul sorgente dello standalone (`sale_photos.ex`, «Slice 191: photo.jpg»): con
  due o più foto caricate col programma nuovo tutti i link `/g/` mostrano la prima foto. Il Go fa come lo standalone;
  **voce 30** con la raccomandazione.

## Mutazioni

- Implementatore: 20, tutte uccise dopo tre rinforzi (`sig` vuoto con un `t` buono; nome file con il `+`; casi web senza
  `exp`).
- Revisore: **32 provate, 31 valide, 27 uccise, 1 equivalente, 3 vive poi uccise** dopo le correzioni (M16 la griglia
  firma sempre 4711: caso con `id_flask` 4799; M22 l'id del link senza `segmentoPhoenix`: pagina `/g/+4711` con
  `%2B4711`; M26 `t` letto col primo valore: `?t=<zeri>&t=<buona>` → 200, `?t[]=<buona>` → 404). Equivalente: M07
  (`c.ConSig` contro `c.Sig != ""` dopo una firma verificata).

## Banco

Con il «memoria libera» del coordinatore (Basalt a 2 slot accesa, Strata spenta, 28 GB, disco al 70%). **Verde al
secondo giro.**
- **s165a rosso:** HTTP verde (117 scenari, 1551 passi, 0 inattese, dentro `garanzia-flask-foto`); browser rosso per la
  nota 8 dello standalone (4 righe busy/locked; 500 su `/handovers/reminders`, `/repairs/89`, `/audit`; caduti
  `consegne-solleciti`, `testi-invii`, `sollecito-artigiano`) **e** 3 inattese dal lato Go in `sfondo` (meno foto contate
  del previsto, coda vuota, invii a 201): la regola della nota 8 non si applicava, rilanciato. Voce 31.
- **s165b verde:** HTTP 117 scenari, 1551 passi, 0 inattese; browser 52 scenari, 104 viste, 77 attese, 0 inattese, 0
  errori; nessuna nota 8.
- Guardia mai scattata (minimo ~25,7 GiB). `banco giu`: «AVANZI: nessuno» in tutti e due i giri.
- Copertura con l'esito di s165b: voci 353, chiuse 275, rosse 0, parziali 17, aperte 50, fuori v1 11.

## Per il manuale (168)

- Le garanzie dei vecchi QR del Flask (indirizzo `/g/…`) ora mostrano anche le foto dell'oggetto.
- I link delle foto valgono un'ora dall'apertura della pagina; dopo basta riaprire la pagina dal QR.
- Si vedono solo le foto della versione attuale del documento, mai quelle della bozza o delle versioni vecchie.
- Se la vendita è nel cestino, l'accesso storico è spento o la versione è revocata, le foto spariscono come la pagina.
- Ogni foto vista lascia una riga nel registro, al più una ogni 15 minuti per foto e indirizzo.
