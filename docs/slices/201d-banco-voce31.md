# 201d — Banco: scenari delle foto in coda indipendenti fra loro (voce 31)

- **Via:** via notturno del 17/12/2026 dell'Orchestratore (tetto 5, ordine 201d → 206 → 210); la correzione del banco
  della voce 31 ha il sì di Stefano (ripresa `docs/handoff/2026-12-16-fine-203.md`). Lo scenario `schede` è stato
  aggiunto dal coordinatore (17/12): stesso difetto, stessa correzione, dentro lo stesso sì.
- **Decisioni:** nessuna D nuova. **Solo il banco:** nessun cambio al programma Go né allo standalone.
- **Voci:** nessuna voce dell'inventario cambia stato. Voce 31 di `docs/domande-aperte.md` chiusa.
- **Modelli:** tutto Opus. Implementatore e revisore sono sottoagenti; il capo-slice ha fatto i giri del banco e il check.

## Cosa cambia (`tools/banco/browser/banco.mjs`, `bench/browser/sfondo.json`, `schede.json`)
La diagnosi del 16/12 (voce 31) aveva trovato la causa nel banco: gli scenari di una vista girano nello stesso
contesto del browser e condividono la coda IndexedDB delle foto.
- **`vociInCoda(page, {togli, escludi})`:** legge in IndexedDB (`gestrip-coda-foto`, magazzino `voci`) le voci «in
  attesa» o «rifiutata» dell'utente della pagina, con le stesse regole di `app.js`. Se la base non c'è (standalone) dà 0
  senza crearla; ogni altro errore d'apertura dà -1 («coda non letta» nei campi, mai «-1»). Il banco non applica la
  scadenza di 14 giorni dell'app (oggi le sole voci vecchie sono le «vecchia*», escluse).
- **`sfondo` e `schede`:** `vuota()` aspetta, a condizione, la striscia vuota **e** la coda vuota; all'inizio
  `inizio.coda` (attesa della coda vuota, campo con atteso «(nessuno)»); alla fine `lasciaCodaVuota`: aspetta al più
  60 s, altrimenti toglie le voci, ricarica la pagina, riconta e lo scrive in `fine.coda` (atteso «(nessuno)»).
- **`schede`:** `idDella(n)` prende la riga della sua busta al posto della prima della striscia; `due-schede.invii` e
  `due-schede.doppi` contano solo gli invii della sua busta (`ctx.bustaInvii`, accanto a `ctx.idInvii`).
- **`tentativi`:** la rotta che risponde 503 conta e trattiene solo i POST della busta dello scenario (id letto dalla
  sua riga nella striscia); «Riprova» e le righe guardano solo quella busta; le foto di altre buste passano al server.
  Il giro delle pagine parte dopo il primo 503 arrivato all'app (al più 10 s). Corpo in `try/finally`: la rotta si
  toglie sempre. Restano uguali i 5 tentativi, le attese 5/15/30/60 s e la tolleranza.
- **Documenti:** voce 31 («Fatto nella 201d»), SVILUPPO (punto «Banco:» della coda foto).

## Per il manuale
Niente di visibile per chi usa il programma: cambia solo lo strumento di prova.

## Revisione (sottoagente Opus, sola lettura, due letture)
- **Prima lettura:** nessuna ALTA. **MEDIA** (non verificata): in `tentativi` la prima foto si sbloccava insieme al
  primo cambio di pagina, e un invio interrotto avrebbe dato un 503 in più (attese «2 s, …», 6 tentativi) → attesa del
  primo 503 prima del giro. **BASSE:** errore d'apertura di IndexedDB letto come coda vuota; pulizia di `fine.coda` che
  la pagina poteva riscrivere; «-1» nel testo; rotta non tolta se lo scenario si ferma (c'era già); proposta
  `inizio.coda`; nota sulla scadenza. Tutto corretto.
- **Seconda lettura** (diff finale, `schede` compreso): rilievi chiusi, nessun problema nuovo ALTO o MEDIO.

## Banco
- **Giri ridotti** (`-browser-scenari` con soli `schede`, `sfondo`, `tentativi`; HTTP intero; un'istanza nuova ogni
  volta): **s201dr1, s201dr2, s201dr3** sul codice prima della revisione e **s201db1, s201db2** sul codice finale,
  **tutti verdi** (HTTP verde; browser 3 scenari, 6 viste, 0 inattese, 0 errori; circa 16 minuti l'uno; memoria minima
  circa 47 GB).
- **Giro intero s201dg** sul codice finale: **VERDE** (HTTP 133 scenari, 1775 passi, 0 inattese; browser 60 scenari,
  120 viste, 0 inattese, 0 errori; 32 minuti, memoria minima 49 GB): `inizio.coda` e `fine.coda` uguali all'atteso
  «(nessuno)» in tutte le viste.

## Mutazioni
Non fatte: la slice cambia solo lo strumento di prova (JavaScript del banco), non il programma. La prova è nei giri
ripetuti.

## In lista (non fatto qui)
- B1 della seconda lettura: se alla ricarica di `lasciaCodaVuota` la pagina sta ancora mandando una foto, la voce tolta
  può tornare senza file («foto non più disponibile»); il campo lo mostra, ma la voce resta. Succede solo quando
  `fine.coda` ha già segnalato qualcosa.
- B2: la stessa ricarica può aggiungere un «Failed to load resource» in `pagina.errori-js` (stesso caso).
- I giri ridotti non riproducono il caso originale (contaminazione da scenari precedenti): la prova è il giro intero,
  e la voce 31 si guarda di nuovo se ricompare nei giri delle prossime slice.
