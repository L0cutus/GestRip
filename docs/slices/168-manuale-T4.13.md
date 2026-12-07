# 168 — Manuale: «Cosa vede l'acquirente» (capitolo 13, chiusura della T4.13)

- **Decisione:** riga 168 del piano T4.13 approvato da Stefano il 05/12/2026 (domanda I: sezione nuova nel capitolo 13;
  nota 8: frasi sui QR da precisare). Via del 7/12 (Orchestratore, ok diretto di Stefano). Ultima slice della T4.13.
- **Voci:** nessuna voce cambia stato. **VEN-28 e VEN-29 restano parziali «in attesa della prova dal vivo»** (domanda H:
  nessun esito né fogli con un vecchio QR `/g/` trovati al 07/12; il coordinatore conferma; Stefano forse ha un foglio in
  negozio e ci torna il 09/12: se la prova va, si chiudono dopo con una riga a parte, altrimenti al passaggio al Go).
  Nessuna D nuova (ultima D-163).
- **Modelli:** implementatore Opus (~158k token / ~10 min); revisione Opus in sola lettura (~113k / ~3 min), in
  parallelo a `banco manuale` come permette il metodo. LSP: implementatore sì, 2 usi (`rifiutoDocumento`,
  `ParolaStatoVendita`); revisore no.

## Cosa cambia

- `docs/manuale/13-vendite-con-garanzia.md`: sezione nuova **«Cosa vede l'acquirente»** (la pagina «Certificato di
  garanzia» e cosa non mostra mai; la striscia verde, gialla e rossa; «Versione sostituita» con «Consulta la versione
  corrente»; quando la pagina non si apre: revocato, scaduto, cestino, eliminato, sbagliato, troppi tentativi; i QR
  stampati prima di GestRip, `/w/` e `/g/`; le righe del registro, D-160). Frasi corrette: avviso di revoca come la
  D-159; tasto «indietro» come la D-163; «I QR già spediti continuano a funzionare» e «con il suo QR di nuovo attivo»
  precisati per i link revocati o scaduti (nota 8); sei azioni pubbliche nella tabella del registro.
- `docs/manuale/99-glossario.md`: voci Cestino, Link della garanzia, Revisione, Revoca del link ritoccate; voce nuova
  «Pagina della garanzia».
- `docs/manuale/da-scrivere.md`: tolta la sezione T4.13; «Vendite: figure mancanti (slice 160 e 168)».
- Schermate: 5 voci nuove in `bench/manuale/schermate.json` (`13-garanzia-valida`, `-sostituita`, `-terminata`,
  `-chiusa`, `-rifiuto`, vista telefono) con le ricette `garanzia-*` in `tools/banco/browser/manuale.mjs`
  (`tokenDelLink`, `emettiEToken`, `preparaGaranzia`, `paginaGaranzia`; il token resta in una variabile, mai a schermo,
  e nei messaggi d'errore diventa `/w/<token>`). Le date reggono fino al 10/01/2028 (gialla) e al 15/03/2028 (verde),
  scritto in SVILUPPO «Schermate del manuale».
- `docs/manuale/img/`: le 5 schermate nuove; `13-scheda-emessa-desktop.png` rifatta perché ora mostra l'avviso D-159.

## Revisione

0 ALTA, 3 MEDIA, 4 BASSE; **tutte sistemate nel testo** tranne l'ultima:
- MEDIA: «guarda la scheda… se la vendita è nel cestino» (una vendita nel cestino non apre la scheda, e la scadenza
  non è sulla scheda) → riscritta con registro, Cestino e «finita da più di due anni».
- MEDIA: righe del registro delle foto senza indirizzo, e una sola riga durante il blocco per troppi tentativi →
  precisate.
- MEDIA: «per dei contatti nuovi serve una correzione» prometteva troppo → la correzione li aggiorna solo nella versione
  nuova, raggiungibile con «Consulta la versione corrente».
- BASSE: «circa un'ora» per le foto `/g/` (con la D-162 valgono quanto il QR); rifiuto `/g/` anche con l'accesso spento
  nel programma di prima; «non revocati né scaduti».
- BASSA lasciata: il manuale descrive i QR `/g/` come funzionanti mentre VEN-28/29 aspettano la prova dal vivo; il codice
  fa così, la nota sta qui e non nel manuale.

## Mutazioni

Nessuna: slice di testi e dello strumento delle schermate. `TestSchermateDelRepo` trova le 5 ricette nuove.

## Banco

Solo `banco manuale` per le schermate, con il «memoria libera» del coordinatore, su un'istanza sua (s168m, per ultimo):
uscito 0 in 60 s, minimo ~19,1 GiB, `banco giu` «AVANZI: nessuno». Altre 6 schermate rifatte con differenze di pochi
pixel (rumore di disegno) rimesse come prima. `13-garanzia-valida-telefono.png` è 290 KB (sopra l'avviso di 250 KB); il
totale delle immagini era già oltre 3 MB (4,1 MB). Schermate viste da Stefano prima del commit (tramite il coordinatore): ok, con una correzione: `13-garanzia-rifiuto-telefono.png` ritagliata alla cima (780×200 invece di 780×1687, il resto era bianco); la ricetta `garanzia-rifiuto` ora riduce la finestra a 100 px CSS prima dello scatto, così il prossimo `banco manuale` la rifà uguale (ragionato, non rilanciato).
Nessun giro HTTP/browser: la slice non tocca il codice del programma. Copertura invariata dalla 167b (353, chiuse 277,
rosse 0, parziali 17, aperte 48, fuori v1 11).

## Per il manuale

È la slice del manuale: il capitolo 13 ora spiega cosa vede l'acquirente aprendo il QR.
