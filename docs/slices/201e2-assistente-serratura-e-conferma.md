# 201e-2 — Seconda serratura e conferma degli indirizzi remoti dell'Assistente (T5.1, D-217, D-221)

- **Via:** via notturno del 20/12/2026 dell'Orchestratore (tetto 5); 2ª slice del giro, dopo la 211c (alta), come
  deciso dal coordinatore. Perimetro mandato al coordinatore prima del codice e approvato con la **D-221**.
- **Decisioni:** **D-221** (coordinatore, 20/12): perimetro A–D con le raccomandazioni 1–5 e i testi proposti, più le
  aggiunte dopo l'implementazione:
  - scelta dei dati sintetici del banco lasciata al capo-slice (quella con zero differenze nelle viste fuori dalla
    pagina Assistente): **estrazione senza modello** (sotto);
  - il ripristino di `assistente-salva` **non** rimette il valore importato (corregge la frase della D-221);
  - il dipendente sulla rotta di conferma torna alla home con «Operazione riservata al titolare.», come le altre
    rotte solo titolare;
  - dopo la conferma il testo nuovo «Indirizzo confermato.»;
  - un indirizzo senza schema o senza host conta come remoto e va confermato.
  Nessun sì nuovo di Stefano: la serratura è nel piano T5 approvato (D-197) e nella D-217.
- **Voci:** nessuna cambia stato (la pagina è ADM-11 e RIP-H-46). Si chiude la **nota 8** di `docs/domande-aperte.md`.
- **Modelli:** tutto Opus. Perimetro, implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha
  rilanciati il capo-slice.

## Cosa cambia
- **Seconda serratura (A, nota 8).** In `Impostazioni.estrazione()` e `trascrizione()` (`internal/assist/impostazioni.go`,
  `indirizzoInUso`) una famiglia con una chiave e un indirizzo `http` verso un altro computer vale **non
  configurata** anche se è già nel database (import, ritocco a mano, copia ripristinata): niente richieste e niente
  audit, come la seconda serratura dell'SMTP (069). Da lì seguono `EstrazioneConfigurata`, `TrascrizioneConfigurata`,
  Prova, dettato e microfono. Prima la regola valeva solo al Salva (`inChiaroAltrove`).
- **Conferma degli indirizzi remoti (B)** (`internal/assist/remoto.go`). Un indirizzo che porta fuori da questo
  computer (127.0.0.1, localhost e ::1 no), anche `https`, viene usato solo se è uguale a quello in
  `assist.<famiglia>.remoto_confermato`, dopo la stessa normalizzazione (`normaleIndirizzo`: `\r` e `\n` tolti
  ovunque, spazi ai bordi). Altrimenti la famiglia vale non configurata.
  - `Salva` scrive la conferma nella stessa transazione **solo** quando il titolare cambia l'indirizzo con un valore
    remoto; risalvare il modulo con l'indirizzo importato invariato non conferma (neanche se il browser ha tolto un
    a capo nascosto).
  - Pulsante «Conferma l'indirizzo» nella pagina Assistente, rotta `POST /settings/assistente/conferma` (CSRF, solo
    titolare): conferma l'indirizzo che la pagina mostrava, ricontrollato nella transazione. Dopo: «Indirizzo
    confermato.».
  - Audit `assist.remote_confirmed` con la sola famiglia, mai l'indirizzo.
  - Le chiavi `remoto_confermato` sono solo del Go (`ChiaviSoloGo`): un database sorgente che le contiene ferma
    l'import con `settings/chiave_solo_go`.
  - Testi vicino alla spia: «Indirizzo remoto importato: non viene usato finché non lo confermi.» con il pulsante;
    per la serratura A, in rosso e senza pulsante, «La chiave verrebbe inviata in chiaro (http) a un altro computer:
    questo servizio resta spento finché non usi https o un indirizzo di questo computer.».
  - **Limite voluto (perimetro D-221):** la serratura A riguarda solo la chiave; un indirizzo `http` remoto senza
    chiave si può confermare, e da lì dettati e audio viaggiano in chiaro (scritto in SVILUPPO).
- **Banco (C).** Passo nuovo della catena `assistente-remoto` (`tools/banco/assistente_remoto.go`): scrive nello
  standalone, senza rete e prima della copia, `assist.ai.endpoint = https://modello-importato.invalid` (nome che non
  si risolve). Scenario solo Go `bench/browser/assistente-conferma.json` (pulsante → «Indirizzo confermato.»,
  riquadro sparito, spia ancora «Non configurato» perché manca il modello, +1 riga `assist.remote_confirmed`). Due
  voci D-221 in `bench/deviazioni.json` per lo scenario HTTP `assistente` (`visibile:ai-remote-text`,
  `visibile:ai-confirm`). L'indirizzo importato è in `atteso_dati` di `assistente` e `assistente-salva`.
  - **Perché l'estrazione senza modello e non la trascrizione:** lo standalone considera configurata l'estrazione
    solo con indirizzo **e** modello (`usable?`). Così nelle due app la spia dice «Non configurato», la busta nuova
    mostra «🔒 Dettato AI» e il microfono non c'è: zero differenze fuori dalla pagina Assistente. Con la trascrizione
    lo standalone direbbe «Configurato» e il Go no, e dopo `assistente-salva` il microfono comparirebbe solo nello
    standalone.
- **Documenti:** sezione nuova in SVILUPPO (tolto «Resta (201e-2)»), nota 8 fra le risolte in `domande-aperte.md`,
  manuale cap. 10. Nessuna figura diventa falsa (la 10.6 usa 127.0.0.1).

## Test
- `internal/assist/remoto_test.go`: `TestChiaveInChiaroMaiInUso`, `TestRemotoSoloConfermato`,
  `TestSalvaConfermaSoloSeCambia` (anche `\n` finale, spazi ai bordi, `\n` e `\r\n` in mezzo), `TestQuestaMacchinaSenzaConferma`,
  `TestConLocaleNonCambiaNiente`, `TestChiaveDiSpaziNonEInChiaro` e `TestConfermaRegeSpaziEACapo` (aggiunti dopo le mutazioni). Il server «remoto» dei test ascolta su 127.0.0.2 (un altro computer per
  GestRip, le richieste si contano senza uscire dal PC); se non si apre, su Linux il test fallisce.
- `internal/web/assistente_remoto_test.go`: `TestAssistenteConfermaRemoto` (solo titolare, CSRF, «Indirizzo
  confermato.», audit senza indirizzo), `TestAssistenteChiaveInChiaro`, `TestAssistenteTestiRemoto`, `TestAssistenteChiaveInChiaroTrascrizione` (aggiunto dopo le mutazioni).
- importer: `TestConfermaRemotoNonSiImporta`. Banco: test del passo e casi in `su_test`, tabelle aggiornate.
- Rossi prima del codice, misurato (tranne `TestConLocaleNonCambiaNiente`, controllo di non regressione).

## Per il manuale
(Già scritto nel cap. 10.)
- Un indirizzo che porta a un altro computer GestRip lo usa solo se il titolare l'ha confermato; quelli di questo
  computer non chiedono niente.
- Un indirizzo nuovo salvato con «Salva» è già confermato. Uno arrivato con l'importazione dal vecchio programma no:
  sotto la spia compare «Indirizzo remoto importato: non viene usato finché non lo confermi.» con il pulsante
  «Conferma l'indirizzo»; dopo, «Indirizzo confermato.».
- Risalvare il modulo senza cambiare l'indirizzo non basta. Finché non lo confermi, niente riquadro del dettato e
  niente microfono.
- Con una chiave e un indirizzo «http://» verso un altro computer compare in rosso il testo della serratura, senza
  pulsante: correggi l'indirizzo e salva.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. Verificato che ogni strada che manda una chiave passa da `estrazione()`/`trascrizione()`, che i client
non seguono i redirect e che gli indirizzi «strani» (maiuscole, `localhost.`, 127.0.0.2, 0.0.0.0, barra finale,
`user@host`, `#` e `?`, barra rovesciata) finiscono sempre dalla parte del blocco.
- MEDIA 1, corretta: un indirizzo importato con `\n` o spazi, risalvato dal browser senza, era preso per «cambiato» e
  confermato da solo → «cambiato» si decide dopo la stessa normalizzazione della conferma; 4 casi nel test, rossi
  prima.
- BASSA corrette: il test senza 127.0.0.2 saltava in silenzio (ora fallisce su Linux); limite «http senza chiave»
  scritto in SVILUPPO; l'a capo in mezzo all'indirizzo risolto con la MEDIA 1.
- BASSA lasciate: `assist.provider_configured` guarda ancora solo il modulo; le due voci D-221 resterebbero inutili
  se `assistente-conferma` girasse prima di `assistente`.

## Mutazioni
- Revisore delle mutazioni (Opus), dopo il banco: 54 che compilano, **48 uccise**. Sopravvissute 6:
  - 07 (chiave di soli spazi), 10 (confronto grezzo con la conferma), 45 e 46 (blocco della trascrizione nella
    pagina): test aggiunti, ciascuno verificato a mano contro il suo mutante (la 07 la uccide la chiamata diretta a
    `statoRemotoDi`: la lettura dal database trasforma già una chiave di soli spazi in "");
  - 09, equivalente (un indirizzo remoto non è mai vuoto dopo la normalizzazione);
  - 30, solo percorso d'errore (lettura della conferma che fallisce nella trascrizione): in lista.

## Banco
Giro intero verde **al primo giro** (istanza `grgo-s201e2`, 32 minuti, memoria libera minima 28,9 GB): HTTP 133
scenari, 1775 passi, 1851 differenze attese (+2 D-221), 0 inattese, 0 errori; browser 62 scenari (+1), 0 inattese, 0
errori; nota 8 assente. Impronta del diff prima del banco e dopo le mutazioni `f02d746b…` (uguale). Dopo il banco sono
cambiati solo test: impronta dei file non di test `74f371f8…` uguale prima e dopo.

## Check
`scripts/check` verde (rilanciato dal capo-slice, l'ultima volta con l'esito del banco): voci 353, chiuse 298, rosse 0,
parziali 23, aperte 21, fuori v1 11; segreti e dati veri OK.

## In lista
- `assist.provider_configured` guarda solo i campi del modulo, non la conferma.
- Errore di lettura della conferma nella trascrizione senza test (mutante 30).
- Le voci D-221 di `deviazioni.json` non danno avviso se un giorno non scattano.

## Misure dei sottoagenti
- Perimetro: Opus, ~101k token, ~2,5 minuti.
- Implementatore: Opus, ~325k token in tre giri (~33 + ~7 + ~7 minuti). LSP: usato sì, 2 `findReferences`
  (`LeggiEstrazione`, `LeggiTrascrizione`), utile per confermare che nessun chiamante salta `estrazione()`/
  `trascrizione()`.
- Revisore: Opus, ~104k token, ~2 minuti.
- Mutazioni: Opus, ~95k token, ~30 minuti.
