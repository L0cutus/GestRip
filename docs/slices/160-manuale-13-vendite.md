# 160 — Manuale, capitolo 13 «Vendite con garanzia» (chiude la T4.12)

- **Piano:** `piano-T4.12-bozza.md`, riga della 160 e risposta **F** (capitolo nuovo 13; «Amministrazione» diventa 14 e
  il glossario 15, senza rinominare file: bastano sommario e rimandi, come nella 146).
- **Voci:** **VEN-32** (registro delle azioni) e **VEN-33** (permessi) chiuse; le azioni **pubbliche** dell'audit
  (`sale.public_*`, `legacy_public_*`, `public_photo_*`) restano alla T4.13 (scritto nel PIANO).
- **D applicate:** **D-158** (Stefano, 05/12/2026): «Eliminazione non riuscita: avvisa chi ti segue il programma.» è il
  testo approvato, per vendite e buste; commento di `msgEliminazioneGuasta` aggiornato (non è più «provvisorio»).
  Decisioni del coordinatore (05/12): VEN-32 chiusa come dice il piano; riga di D-136 nel capitolo 12; scadenza del token
  (2 anni dopo la fine della garanzia, `mesiConservazioneToken = 24`) tenuta nel capitolo.
- **Modelli:** implementatore Opus (~314k token contati dallo strumento / ~15 min, più correzioni ~45k / ~20 min);
  revisione Opus (~196k / ~10 min). LSP: non usato (grep e `sed` mirati, più diretti per testi e tabelle).
- **Banco: schermate da fare.** Il coordinatore non ha dato il «memoria libera» (profilo del modello locale da ~59 GB in
  caricamento): commit solo in locale, senza push, come la 146. Le schermate e il push dopo il «memoria libera».

## Cosa cambia

- **Nuovo `docs/manuale/13-vendite-con-garanzia.md`:** registro e scheda, bozza e foto, emissione e perché il link va
  copiato subito, PDF e ristampa con il token, correzione, revoca, chiusura e riapertura, cestino ed eliminazione
  definitiva (cosa va via e cosa resta), tabella dei rifiuti con D-158, azioni nel registro attività, «Da sapere».
  - Riga approvata da Stefano (05/12): per le vendite venute dal **vecchio programma delle garanzie** (Flask, nome fisso
    del manuale; «programma di prima» resta lo standalone) l'eliminazione definitiva lascia i documenti storici e il
    collegamento col vecchio numero.
- `00-sommario.md` (13, poi 14 e 15), `10-…` (rimando al capitolo 14), `12-…` (riga D-158 nella tabella dei rifiuti; «Busta
  non ripristinata.» in rosso, D-136), `99-glossario.md` (Documento di cortesia, Link della garanzia, Numero della
  vendita, Revisione, Revoca del link, Sigillo, Token, Vendita; estese Cestino, Eliminazione definitiva, Titolare),
  `da-scrivere.md` (tolte le sezioni 148–156; resta la pagina della garanzia della T4.13 con il punto «ricontrollare alla
  T4.13» le frasi sulla pagina pubblica).
- **Schermate (definite, non fatte):** 8 voci `13-` in `bench/manuale/schermate.json`, in quest'ordine (una sola vendita del
  manuale fa tutto il giro): `13-bozza-desktop`, `13-bozza-foto-desktop`, `13-bozza-azioni-telefono`,
  `13-link-emesso-desktop`, `13-scheda-emessa-desktop`, `13-chiusa-desktop`, `13-registro-desktop`, `13-cestino-telefono`.
  Girano sul Go con l'indirizzo pubblico (`SUL_GO_CON_INDIRIZZO` in `manuale.mjs`; `comandoManuale` passa
  `GO_TELEGRAM_URL`). Il link mostrato si riscrive prima della foto con un indirizzo e un token inventati; il campo del
  token del PDF (tipo password) resta fuori dal ritaglio: nessun token nei PNG. **Solo a parole:** riga a finestra scaduta
  con «Elimina definitivamente», modulo della correzione, revisione revocata, foglio PDF, domande di conferma.
  Finché il banco non gira, gli 8 `img/13-*.png` mancano (unico avviso del controllo dei link).
- **VEN-33:** `TestVenditeNessunaRigaSenzaRotta` (`internal/web/ruoli_test.go`, `rigaDelleVendite`, `venditeSenzaRotta`):
  nessuna riga delle vendite (voce `VEN-`, oppure SalesLive, SalePhotoController, SaleDocumentController, TrashLive su
  una vendita) senza rotta Go, tranne `azioniDelTitolareDentro` (D-152), che deve esistere nella tabella. Caso negativo
  con quattro righe finte; rosso misurato con una riga finta nella tabella vera. Eventi di `sales_live.ex` e
  TrashLive a go-baseline (`302439d`) confrontati: tutti con la loro riga. Marcatori VEN-33 anche su
  `TestOgniRottaHaIlSuoPermesso`, `TestDipendenteForzaLeRotteDelTitolare`, `TestChiusuraDelDipendente`,
  `TestRuoloRilettoAOgniRichiesta` e `TestSessioneRicontrollata` (con il commento sul perché).
- **VEN-32:** marcatori sui test «audit guasto = niente cambia» di emissione, correzione, chiusura, riapertura, revoca,
  cestino, ripristino ed eliminazione delle vendite. Nel PIANO: «32 e 33 fatto: 160»; `shop_profile.updated` coperto da
  ADM-02; `sale.legacy_linked` a go-baseline non lo scrive nessuno.
- `docs/SVILUPPO.md`, «Schermate del manuale»: «`banco manuale` per ultimo, su un'istanza sua» (voce 28).

## Revisione

0 ALTA, 3 MEDIA, 6 BASSE, tutte corrette o messe in lista:
- MEDIA: messaggi delle foto (errori sotto il campo contro «Foto rifiutata: …»); il capitolo diceva che «indietro» non fa
  ricomparire il link, ma la scheda non è `no-store` (frase tolta, voce **27**); «programma di prima» usato anche per Flask.
- BASSE: frasi sulla pagina pubblica da ricontrollare alla T4.13; linguaggio tecnico («%» e «_», `/sales/12`); piccole
  imprecisioni; il livello browser non rifiuta un'istanza dove ha girato `banco manuale` (voce **28**); il test
  riconosceva solo la voce `VEN-` (M10); commenti sui marcatori VEN-33.
- Domande aperte nuove: **27** (`no-store` sulla scheda dopo emissione e correzione; avviso tecnico «vecchi QR /g/» da
  rivedere alla T4.13), **28** (controllo mancante del banco). La 26 non si riusa.

## Mutazioni

Revisore, su `TestVenditeNessunaRigaSenzaRotta`/`venditeSenzaRotta`: **12 provate, 12 valide, 10 uccise, 1 equivalente
(M4 `"VEN-"` → `"VEN"`), 1 viva (M10, riga di SalesLive con voce ACC-05)**, chiusa allargando il riconoscimento delle righe
(rosso misurato).

## Controlli

`scripts/check` verde (rilanciato dal capo-slice dopo le correzioni): copertura senza esito del banco «voci 353: chiuse
62, rosse 0, parziali 221, aperte 59, fuori v1 11» (senza `GESTRIP_BANCO_ESITO` le voci che vogliono il banco restano
parziali); segreti e dati veri OK. `node --check manuale.mjs`, `TestSchermate*`, `TestComandoManuale` verdi.

## Per il manuale

La slice è il manuale (capitolo 13). Resta da scrivere la pagina della garanzia per l'acquirente (T4.13).

## Schermate da fare (dopo il «memoria libera»)

    B=to-be-deleted-after-use/slice-160/banco-bin
    sg docker -c "$B/banco su -nome man -immagine gestrip-standalone:fab-225 -gestrip $B/gestrip -dati sintetici-import"
    sg docker -c "$B/banco manuale -nome man"
    sg docker -c "$B/banco giu -nome man"

con la guardia sotto 10 GB, poi controllo a occhio dei PNG nuovi (link «GestRip: da guardare»), commit delle immagini,
push e CI.
