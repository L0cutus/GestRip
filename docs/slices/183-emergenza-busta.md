# 183 — Registro di emergenza: scansione della busta e Ricerca (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 183,
  scelte tecniche 2, 3, 4, 5, 12, 13; D-172, D-173, D-179). Via dell'Orchestratore dell'11/12 (ok diretto di Stefano),
  **1ª del giro**. Slice ad alto rischio (una busta addebitata due volte, un legame forgiato, una busta consegnata per
  errore). La 184 è **rinviata** (attesa della risposta del commercialista, coordinatore 11/12): il giro prosegue con
  185–188, che non dipendono dalla 184.
- **Voci:** EME-08 ed EME-09 chiuse; EME-10 in `vociDivise` fino alla 184 (lo storno); EME-05 tolta da `vociDivise`
  (il doppione della busta è arrivato); note di EME-11 ed EME-22 aggiornate.
- **D:** D-181 fatta qui (importo 0 → «Deve essere maggiore di 0.» sotto l'importo, campi ricompilati, riga non
  scritta). D-184 nuova (coordinatore, 11/12): la Ricerca del Go esclude le buste nel cestino (`available_repairs` dello
  standalone non le filtra: difetto dello standalone). Testi allargati dal coordinatore: D-172 (vale anche per la tendina
  della Ricerca), D-173 (numero senza anno con più buste: vince l'anno in corso — **superata dalla D-186 nella 189**: ora è un rifiuto; compro oro escluso quando si scrive il
  numero, raggiungibile solo dal QR vero), D-179 (il cambio di modalità svuota modulo e legame).
- **Modelli:** implementatore Opus (~254k token / ~52 min in due giri: lavoro e correzioni); revisione Opus in due fasi
  (sola lettura ~177k token / 5 min durante il primo giro del banco, poi mutazioni). LSP: implementatore no (grep e
  sed), revisore sì per definizioni e riferimenti.

## Cosa cambia

- `internal/emergenza/busta.go`: **scansione** con una sola UPDATE come `@scan_repair` (cestino, addebito vivo, evento
  aperto nella stessa istruzione) e i rifiuti letti dopo nell'ordine dello standalone (evento non aperto, busta non
  trovata, già in registro); stato `consegnata` (o `chiusa` per il compro oro), data di Roma e conservazione come lo
  standalone, `chiudiLottoCompleto`, audit `emergency.qr_scan` senza il cliente. Codice letto come la ricerca della home
  (prima il QR, poi il numero dell'etichetta con la regola della D-89: D-173). **Ricerca**: al massimo 50 buste pronte
  o consegnate, senza compro oro, senza addebito vivo, fuori dal cestino (D-184). **Precompilazione**: «Rip. N/AA —
  descrizione» col numero dei testi (D-172), prezzo scritto, poi centesimi col punto come `Repair.euros`, poi «?».
- `internal/web/emergenza_busta.go`: `POST /emergenza/{id}/qr` e `POST /emergenza/{id}/scegli`, registrate con
  `patternQREmergenza` e `patternScegliEmergenza` (compaiono «📷 QR rip.» e «🔎 Ricerca»). **Legame firmato** della busta
  nel modulo (HMAC su evento, busta, utente e scadenza, confronto a tempo costante): un `busta_id` mandato a mano non è
  mai letto. «✏ Libera» o un cambio di modalità sganciano la busta.
- `internal/web/emergenza.go`: la riga legata passa dalla 182 con la busta; il legame si controlla **prima** dei campi
  (rilievo MEDIA 1 della revisione): con un legame cattivo «Riga non registrata.» e modulo vuoto tranne aliquota e
  pagamento, così un secondo invio non scrive una riga libera «Rip. …» con la busta già consegnata. Doppio addebito
  (vincolo su `righe_emergenza.busta_id`) → «Riparazione già in registro emergenza.». D-181.
- `internal/buste`: la regola della D-89 e `chiudiLottoCompleto` esportate per il registro.
- Banco: scenario browser `emergenza-scansione` (in fondo: Ricerca con «(? €)», scansione della 2/26 dopo lo storno
  della catena, precompilazione, riga legata, seconda scansione rifiutata; vista PC con la busta già addebitata) e
  scenario HTTP solo Go `emergenza-scansione-forgiata` (scelte forgiate 999999, «abc», busta in lavorazione; legame
  manomesso; `busta_id` forgiato di una busta vera ignorato). `{href:…}` esteso a `<id>/<tag>`
  (`TestPercorsoDopoDentroUnElemento`). `conPuliziaEmergenza` scrive in `uscita.errori` quando la pagina non ha né
  «Chiudi evento» né il modulo di apertura (sessione scaduta o login: rilievo BASSO della 182).
- Documenti: voci 40 (D-182) e 42 (D-181) di `docs/domande-aperte.md`; sezione della 183 in `docs/SVILUPPO.md`.
- **VEN-28 e VEN-29:** prova dal vivo di Stefano del 09/12 (un vecchio QR Flask `/g/` aperto col telefono: pagina uguale
  al foglio, foto presenti e apribili). **Prova dal vivo 09/12, da ripetere al passaggio al Go.** Lo strumento della
  copertura non le aveva mai tenute parziali: l'attesa stava solo nei documenti; la nota è scritta qui, nella decisione
  10 del PIANO e nell'avanzamento (coordinatore, 11/12).

## Differenze dallo standalone accettate dal coordinatore (11/12)

- Nella Ricerca una busta senza etichetta compare come «N/26» (D-172).
- Il cambio di modalità svuota modulo e legame (testo della D-179).
- Una scelta forgiata ridisegna il modulo vuoto (tiene aliquota e pagamento); lo standalone lo lascia com'era.
- Scansione su un evento chiuso: il Go va alla pagina dell'evento con l'errore in alto, lo standalone lo mostra sotto il
  QR (ci si arriva solo da una pagina vecchia).
- Il prezzo precompilato usa il punto come `Repair.euros` (il piano diceva la virgola: piano corretto dal coordinatore).

## Revisione

Nessuna ALTA. Verificati sul codice: doppio addebito bloccato dall'indice parziale `(busta_id, giro_addebito)` con la
transazione IMMEDIATE; firma del legame; UPDATE identica a `@scan_repair`; ordine dei rifiuti, i quattro messaggi,
data e conservazione, `qr_scan` senza cliente, Ricerca, D-172, D-181.
- MEDIA 1 (legame cattivo + errore di campo perdeva la busta senza avviso): **corretto** nell'app,
  `TestEmergenzaLegameCattivoPrimaDeiCampi`.
- MEDIA 2 (legame che resta dopo un errore di campo, non provato): `TestEmergenzaLegameBuonoConErroreDiCampo`.
- MEDIA 3 (D-173): (a) resta l'anno in corso (superata dalla D-186, slice 189), domanda «rifiuto con più buste» portata a Stefano dal coordinatore;
  (b) compro oro escluso col numero scritto, `TestScansioneNumeroScritto`.
- BASSA corrette: scenario forgiato robusto (niente id fissi), EME-10 in `vociDivise`, commento di
  `TestScansioneChiudeIlLotto`.
- **In lista:** legame riusabile per un'ora dopo uno storno (da vedere nella 184: giro di addebito dentro la firma);
  «Scegli» provato solo nei test Go, non nel browser; senza JavaScript aliquota e pagamento nascosti restano quelli del
  disegno della pagina; lo scenario browser regge finché la 2/26 sta fra le 50 voci della Ricerca.

## Mutazioni

22 mutazioni che compilano (revisore Opus, dopo il banco), **19 uccise**: UPDATE della scansione (cestino nella
sottoquery del QR, addebito vivo, storno contato come vivo, evento aperto, compro oro `consegnata`, conservazione),
compro oro col numero scritto (filtro e ramo), Ricerca (limite 51, `chiusa` fra gli stati), D-172, firma del legame
(evento, utente, scadenza, confronto HMAC), ordine legame/campi (due), D-181. Sopravvissute 3: M01 **equivalente** (cestino
nella WHERE esterna della UPDATE: le due strade che danno l'id lo escludono già); M08b (ogni violazione di unicità
diventa «già in registro») e M19 (guardia della chiave vuota del legame) erano **buchi piccoli**, chiusi con due test
nuovi (indice unico di prova su un'altra colonna → `ErrRigaNonRegistrata`; legame firmato e letto con chiave vuota →
rifiutato). Solo test: l'esito del banco resta valido.

## Banco

- **s183a (rosso, non per la nota 8):** scenario forgiato caduto al passo 2 con 403 (token CSRF preso dalla pagina di
  login, già cambiato dopo l'accesso: lo scenario non passava da `GET /emergenza`); nella Ricerca il Go aveva una busta in
  più (27 contro 26): la 29/26, che lo scenario `qr-pannello` (passi solo Go, D-70) fa diventare «pronta» solo nel Go, non
  un difetto dell'app (il numero delle voci è uscito dalle attese, con un commento); attesa «(nessuno)» letta male da
  `banco.mjs`. Memoria minima 43 GB, 31 min.
- **s183b (verde al secondo giro):** HTTP 127 scenari, 1686 passi, 0 inattese, 0 errori; browser 58 scenari, 116 viste,
  0 inattese; nota 8 assente. Memoria minima 43 GB, 31 min. Copertura con l'esito: voci 353, chiuse 290, rosse 0,
  parziali 25, aperte 27, fuori v1 11.

## Per il manuale

- In «📷 QR rip.» si scansiona il QR della busta, o si scrive il numero dell'etichetta: la busta diventa consegnata e il
  modulo si riempie con «Rip. numero — descrizione» e il prezzo (se il prezzo non è scritto, «?»).
- Aliquota e pagamento già scelti restano.
- Sopra il modulo compare «🏷️ Busta …»: la riga che si registra resta legata a quella busta.
- «🔎 Ricerca» elenca fino a 50 buste pronte o consegnate non ancora addebitate (niente compro oro, niente cestino): si
  sceglie e si preme «Scegli» (col telefono basta la tendina).
- Una busta si addebita una volta sola: la seconda volta compare «Riparazione già in registro emergenza.»; dopo uno
  storno si può addebitare di nuovo.
- «✏ Libera», o il passaggio a un'altra modalità, sgancia la busta e svuota il modulo.
- Con importo 0 compare «Deve essere maggiore di 0.» sotto l'importo.
- Scrivendo il numero dell'etichetta non si prende una scheda compro oro: quella si chiude solo dal suo QR.
