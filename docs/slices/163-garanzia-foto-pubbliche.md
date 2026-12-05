# 163 — Le foto pubbliche della garanzia e la scadenza del link (T4.13)

- **Piano:** `piano-T4.13-bozza.md` (approvato da Stefano il 05/12/2026), riga della 163; risposta **F** (D-100 e D-122
  estese alle foto `/w` e `/g`).
- **Voci:** **VEN-24** (foto pubbliche) e **VEN-25** (scadenza su pagina, corrente e foto; il PDF dalla 157) fatte;
  **VEN-21** completa (la griglia delle foto era l'ultimo pezzo).
- **D applicate:** **D-122** (limite di 600 foto al minuto, oltre lo stesso 404 senza riga; una riga «viewed» per revisione
  servita, posizione e indirizzo ogni 15 minuti; la riga «denied» una per indirizzo ogni 15 minuti qualunque token o
  posizione, annotata dal coordinatore nella D-122 il 05/12), **D-100** (foto mai senza riga; 500 sul guasto invece del
  404 dello standalone, con il Cache-Control di base come le foto di `/r`: decisione del coordinatore), D-138, D-160.
  Nessuna D nuova (ultima D-161).
- **Riferimento dello standalone:** `go-baseline` = `302439d` (`read_public_photo/4`, `authorized/4`, `media_headers`).
- **Modelli:** implementatore Opus (~293k token contati dallo strumento / ~20 min, più correzioni ~40k / ~20 min);
  revisione Opus (~157k / ~60 min, quasi tutti di test sotto mutazione). LSP: non usato.

## Cosa cambia

- `internal/vendite/garanzia_foto.go`: `FotoGaranzia` ricontrolla token e revisione a ogni lettura con `queryGaranzia` e
  `queryCorrente` (sigillo, revoca, scadenza, cestino) e legge solo le foto della revisione servita, mai la tabella della
  bozza; la posizione si confronta come testo con `FormatInt` («01», «+1», «1.0» rifiutate), la chiave del file viene dal
  database; tipo dai byte; righe `sale.public_photo_viewed` / `sale.public_photo_denied` con attore «public» senza IP
  (come lo standalone; l'IP serve solo alla finestra in memoria). `finestreRighe` ora è generica sulla chiave e ha la sua
  durata; campo `PosizioniFoto` nella proiezione.
- `internal/web`: rotte `GET /w/{token}/photos/{pos}` e `/w/{token}/current/photos/{pos}` solo sulla faccia pubblica,
  `immagineGaranzia`, griglia «Foto» nella pagina (2 colonne, 3 da 640px); `fotoGaranziaConcessa` e `limiteFotoPassa` in
  `limiti.go` (riusati da `fotoConcessa`); i 404 delle foto non contano per i tentativi.
- Banco: scenario HTTP **`garanzia-foto`** (numero, posizioni, tipo, dimensioni, intestazioni, rifiuti; mai i byte) sulla
  foto della vendita sintetica.
- `docs/SVILUPPO.md`: sezione della 163. `docs/domande-aperte.md`: voce **29**.

## Revisione

0 ALTA, 1 MEDIA, 2 BASSE, tutte corrette:
- MEDIA: il lucchetto della finestra delle righe foto non era provato (il revisore ha misurato 22–50 righe invece di 1
  senza lucchetto): `TestRigaFotoGaranziaLucchetto` (white-box, 51 goroutine).
- BASSE: indirizzo di chi guarda e Content-Type dai byte non visti dai test web: un secondo client con un altro IP e una
  foto PNG in `TestFotoGaranziaPubblica`.
- Note senza azione: una revoca in parallelo può lasciar uscire un'ultima foto già controllata (anche nello standalone);
  con il database guasto e la finestra «denied» già aperta un rifiuto dà 404 invece di 500, senza rivelare niente.

## Mutazioni

Revisore: **40 provate, 38 valide, 32 uccise, 3 equivalenti, 3 vive**; le tre vive (lucchetto delle foto, IP, tipo fisso)
rifatte dopo le correzioni: uccise. **Una mutazione resta viva, equivalente oggi:** il lucchetto della finestra D-160
delle pagine `/w/` (161/162) non lo uccide nessun test, nemmeno 50 aperture simultanee con `-race`, perché la transazione
passa dall'unica connessione di scrittura e `scritta` si segna subito dopo il Commit. Ridondante oggi, non garantito:
voce 29 delle domande aperte (gancio solo-test, raccomandato nella 167). Il coordinatore ha deciso di non toccare il
codice di produzione nella 163.

## Banco

Con il «memoria libera» del coordinatore (Strata spenta, 28 GB, disco al 77%). **s163a verde al primo giro:** HTTP 114
scenari, 1531 passi, 0 inattese, 0 errori; browser 52 scenari, 104 viste, 77 attese, 0 inattese; nota 8 non comparsa;
guardia mai scattata (minimo ~26,5 GiB). Copertura con `GESTRIP_BANCO_ESITO`: voci 353, chiuse 272, rosse 0, parziali
17, aperte 53, fuori v1 11. `banco giu`: «AVANZI: nessuno».

## Per il manuale (168)

- Sulla pagina della garanzia ci sono le foto della vendita, in una griglia; un tocco le apre grandi.
- La versione aggiornata mostra le foto della correzione più recente.
- Le foto si vedono solo con il link del QR: se il link è revocato o scaduto, o se la vendita è nel cestino, anche le foto
  rispondono «Documento non disponibile».
- Il link (pagina, versione aggiornata e foto) smette di funzionare 24 mesi dopo la fine della garanzia.
- Nel registro attività c'è una riga per foto vista ogni quarto d'ora per chi la guarda, non a ogni apertura.
