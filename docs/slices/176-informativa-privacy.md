# 176 — Informativa privacy nel programma (/privacy) (D-168, D-235, C-91, C-94)

- **Via:** giro del 23/12/2026 (via dell'Orchestratore, tetto 5, solo Opus), passato dal coordinatore; 4ª del giro.
  - Il perimetro è nella D-235.
  - Il controllo dei fatti ha trovato 5 frasi della bozza non vere rispetto al codice. La slice si è fermata e le
    differenze sono andate a Stefano, che ha risposto con la C-94: sì alle frasi 1-4 come proposte, nessuna frase
    nuova per la 5.
- **Voci:** CLI-54 e ADM-23 toccate, nessuna cambia stato.
- **Modelli:** tutto Opus.
  - Implementazione e correzioni: un sottoagente.
  - Revisione parola per parola, in sola lettura, con un confronto indipendente: un altro.
  - Mutazioni: un terzo.
  - Check, banco e 3 mutazioni sul codice finale: il capo-slice.

## Cosa cambia
- **Testo:** la pagina `/privacy` mostra il testo della bozza approvata (sha256 776f1058af94), sezioni 1-8 parola per
  parola.
  - **Le 4 frasi della C-94:**
    1. il link della pagina;
    2. il cestino;
    3. la traccia delle visite;
    4. l'artigiano.
  - **La frase della dettatura** resta invariata.
  - **Esclusi:**
    - i riquadri solo di OTTO;
    - il paragrafo WhatsApp Cloud API;
    - la nota sul nome intero;
    - le righe «Come leggerla».
  - **Data:** 2026-12-23.
- **Graffe:** si riempiono dal profilo del negozio e dalle impostazioni.
  - Il titolare è la ragione sociale; se manca, il nome; se manca anche quello, «il negozio».
  - Seguono «indirizzo, città», «P.IVA …», l'email e il telefono.
  - I giorni del cestino e i mesi delle foto sono letti con le stesse funzioni dei lavori veri.
  - Un campo vuoto, o di soli spazi, accorcia la frase senza lasciare buchi (P1).
- **Scostamenti di forma accettati dal coordinatore** (in D-235):
  - apostrofi rimessi: la bozza li aveva persi;
  - «il negozio» minuscolo in mezzo alla frase;
  - la frase 2 sostituisce anche la coda sulle copie, perché la contiene già;
  - il titolo in h1 e le sezioni in h2;
  - il link al Garante;
  - pulsante di stampa, data e didascalia del QR invariati.
- **File:**
  - `internal/web/portale_privacy.go`;
  - `pagine/privacy.html`;
  - `statici/privacy.css`: regole di stampa per la struttura nuova, e un commento onesto sui fogli.
- **Banco:** il testo nuovo è una differenza voluta con lo standalone, che resta col testo vecchio.
  - `bench/scenari/portale-privacy.json`: il testo è in `atteso_go`.
  - `bench/browser/profilo-negozio.json`: `legge.privacy-titolare` è in `solo_go`.
- **Documenti:**
  - manuale, capitolo 14, sezione «L'informativa privacy» riscritta;
  - `docs/manuale/da-scrivere.md` aggiornato;
  - `docs/SVILUPPO.md`, sezione «Informativa privacy nel programma (slice 176, D-235, C-94)».

## Prove
- **`scripts/check` rilanciato dal capo-slice:** uscita 0. Voci 353: chiuse 63, rosse 0, parziali 261, aperte 18,
  fuori v1 11; segreti OK.
- **Banco a giro intero**, con la «memoria libera» del coordinatore: 32 minuti, minimo 73 GB liberi, nessun avanzo.
  - HTTP: 133 scenari e 1775 passi, 0 inattese.
  - Browser: 62 scenari, 0 inattese.
  - Banco manuale non fatto: nel manuale non ci sono figure della pagina privacy.
- **Numeri verificati contro il codice**, dall'implementatore e dal revisore in modo indipendente:
  - link della pagina e dell'artigiano: 90 giorni;
  - garanzia: 24 mesi;
  - Telegram: 90 giorni;
  - conferma email: 48 ore;
  - dettati: 12 mesi;
  - registro: 5 anni;
  - cookie: 30 giorni;
  - copie: 7+4, circa 5 settimane;
  - foto viste: una riga ogni 15 minuti.
- **Revisione:** nessuna ALTA.
  - Una MEDIA, corretta: «il negozio» minuscolo.
  - BASSE corrette:
    - spazi nei campi del profilo (TrimSpace);
    - test dell'escaping;
    - commento della stampa.
- **Mutazioni:** 66 prove, 58 uccise.
  - 4 buchi chiusi con test: escaping (G28-G30) e id `privacy-norma` (T19).
  - 1 equivalente.
  - 3 CSS (margini di stampa): **non le vedono né i test Go né il banco**, che guarda solo `@page` e `@media print`.
    Restano scoperte.
  - Sul codice finale il capo-slice ha provato 3 mutazioni (TrimSpace del campo, TrimSpace del nome, maiuscola del
    ripiego): tutte uccise.

## Fatti da rendere veri al passaggio in negozio (P2, C-94; per l'ESITO della C-91)
Il testo li afferma già: il giorno del passaggio devono essere veri.
- GestRip gira su un computer **nel negozio, con il disco cifrato**.
- **Copia notturna cifrata su una chiavetta** che resta in negozio.
- **Copia dello stesso file, già cifrato, su uno spazio di archiviazione in Germania** (Hetzner Online GmbH).
- **7 copie giornaliere e 4 settimanali**, così un dato cancellato sparisce dalle copie in circa 5 settimane.
- **Trascrizione dei dettati ed estrazione AI sul computer del negozio**, senza servizi esterni (frase 5 della C-94).
- **Le email partono dalla casella di posta del negozio.**
- **Bot Telegram** del negozio, con la chat del personale soltanto.
- **Profilo del negozio compilato:** ragione sociale, indirizzo, P.IVA, email e telefono, altrimenti la pagina mostra
  le frasi accorciate.

## In lista
- **Stampa:** con un PDF di Chrome headless va su 2 fogli A4 (con HEAD erano già 2, ma per meno). Va verificata con
  una stampa vera, insieme alla «stampa A4» già in lista.
- **Singolari:** con 1 giorno o 1 mese impostato la pagina scrive «1 giorni» o «1 mesi».
- **CAP:** non c'è nell'indirizzo del titolare, come prima.
- **Didascalia del QR:** dice «per l'informativa completa online», ma il foglio ora è già completo.
- **Frase 3:** chi apre un vecchio link `/stato` del programma vecchio lascia una riga anche senza foto. La frase
  corta l'ha approvata Stefano sapendolo, quindi non si cambia.
- **Data della pagina:** resta 2026-12-23 anche quando cambiano i giorni del cestino o i mesi delle foto.
