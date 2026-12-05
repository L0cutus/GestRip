# 161 — La pagina pubblica della garanzia `/w/{token}` (T4.13)

- **Piano:** `piano-T4.13-bozza.md` (approvato da Stefano il 05/12/2026, A–I come raccomandato), riga della 161; scelte
  tecniche 1, 3, 9, 10, 11; risposte B (campi come lo standalone, nome dell'acquirente compreso), C (striscia rossa per
  vendita chiusa, torna verde se riaperta), E (rifiuto unico «Documento non disponibile»), G.
- **Voci:** **VEN-23** fatta; **VEN-21** in parte (mancano il link alla versione corrente, 162, e le foto, 163);
  **VEN-27** per `/w/` fatta.
- **D applicate:** **D-138** (la `/w/` esclude le vendite nel cestino, nello stesso SQL), **D-160** (una riga
  `sale.public_viewed` per revisione, indirizzo e 15 minuti). Nessuna D nuova (ultima D-161). Decisioni del coordinatore
  (05/12) sulle domande dell'implementatore: `mailto:` codificato da `html/template` accettato (scelta tecnica); guasto
  del database = stesso 404 dello standalone più una riga fissa nel registro (risposta E; la D-100 col 500 vale solo per
  le foto); finestra della D-160 legata all'impronta del token più l'indirizzo, che equivale a «per revisione».
- **Riferimento dello standalone:** `go-baseline` = `302439d`.
- **Modelli:** implementatore Opus (~127k token contati dallo strumento / ~21 min, più correzioni ~60k / ~25 min);
  revisione Opus (~186k / ~10 min). LSP: non usato.

## Cosa cambia

- `internal/vendite/garanzia_pubblica.go`: una sola query per impronta del token (sigillo, nessuna revoca,
  `token_pubblico_scade_il > adesso`, vendita con `cancellata_il IS NULL`), la proiezione pubblica coi soli campi di
  `public_projection/3`, lo stato verde/giallo/rosso sul giorno di Roma e sullo stato attuale della vendita, l'audit
  `sale.public_viewed` / `sale.public_access_denied` nella stessa transazione (la pagina non esce mai senza la sua riga).
  La finestra della D-160 sta in memoria: un riavvio o un orologio tornato indietro danno al più una riga in più.
- `internal/web/garanzia_pubblica.go`, `pagine/garanzia.html`: rotta solo sulla faccia pubblica (sulla interna il 404 di
  sempre), stile di `/r/`, intestazioni no-store, no-referrer, noindex; ogni rifiuto (token assente, forma sbagliata,
  revocato, scaduto, nel cestino, guasto) passa da `RifiutoPubblico` ed è identico al byte, anche con HEAD.
  «Versione sostituita» senza link (arriva con la 162).
- Il token non finisce mai in log, audit o errori.
- Banco: `/w/*` nel Caddy del banco; il passo `vendita` fa scrivere allo standalone il token della vendita sintetica
  in un file 0600 dell'istanza, mai in `GR_VENDITA`; `banco esegui` lo monta in sola lettura come
  `/banco/cred/token_vendita` e il segnaposto `{token_vendita}` lo copre in risposte ed errori. Scenari HTTP nuovi
  `garanzia-pagina` e `garanzia-pagina-rifiuti`. La data della vendita sintetica è fissa: l'attesa 200 vale fino al
  15/10/2029 (nota in `tools/banco/vendita.go` e in SVILUPPO).
- `docs/SVILUPPO.md`: sezione «Vendite: la pagina pubblica della garanzia (slice 161…)», con la nota «da controllare
  nella 167: lo standalone serve anche `/w/<token>/` con la barra finale, il Go dà 404».

## Revisione

0 ALTA, 2 MEDIA, 6 BASSE:
- MEDIA: il test della D-160 non provava il confine dei 15 minuti (due mutazioni vive): ora conta le righe a ogni passo;
  mancava la sezione in SVILUPPO: scritta.
- BASSE corrette: id delle revisioni uguali ai numeri nei test (ora un'altra vendita emessa prima); pulizia delle finestre
  in uso e orologio tornato indietro senza test (aggiunti); data fissa dello scenario (annotata). Il lucchetto della
  finestra lo prova solo `-race`, che resta obbligatorio. Barra finale: nota per la 167.

## Mutazioni

Revisore: **54 provate, 50 valide, 40 uccise, 3 equivalenti, 7 vive**. Le vive (finestra `<=`, finestra a 16 minuti,
orologio indietro, id della revisione al posto del numero, pulizia senza `inUso`) sono state rifatte dopo le correzioni
e muoiono tutte; il lucchetto tolto muore solo con `-race`.

## Banco

Con il «memoria libera» del coordinatore (Strata spenta, ~29 GB disponibili). Il primo `banco su` è stato rifiutato per il
disco (92% pieno); il coordinatore, con l'ok di Stefano, ha svuotato la cache di compilazione di Go (90%, 101 GiB liberi).
**s161a verde al primo giro:** HTTP 113 scenari, 1518 passi, 0 inattese, 0 errori; browser 51 scenari, 102 viste, 77
attese, 0 inattese; nota 8 non comparsa; guardia mai scattata (minimo ~28,1 GiB). Copertura con `GESTRIP_BANCO_ESITO`:
voci 353, chiuse 269, rosse 0, parziali 17, aperte 56, fuori v1 11. `banco giu`: «AVANZI: nessuno».

## Per il manuale (168)

- Il QR del pacco apre la pagina «Certificato di garanzia» della vendita.
- La striscia è verde se la garanzia è valida, gialla se è finita, rossa se la vendita è resa, rimborsata o annullata,
  anche quando la si apre dal QR vecchio; torna verde se la vendita viene riaperta.
- Dopo una correzione, il QR vecchio mostra «Versione sostituita» con i dati di allora.
- Sulla pagina ci sono solo il nome dell'acquirente e i contatti del negozio: niente prezzo, indirizzo o email
  dell'acquirente.
- Un link revocato, scaduto, di una vendita nel cestino o sbagliato mostra sempre «Documento non disponibile».
