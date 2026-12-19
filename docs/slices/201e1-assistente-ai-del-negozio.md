# 201e-1 — Assistente ↔ AI del negozio: l'estrazione usa il sidecar, la pagina lo dice (T5.1, D-217)

- **Via:** via del 19/12/2026 dell'Orchestratore (tetto 5); 2ª slice del giro. È la slice 201 del piano T5 («Assistente
  ↔ AI del PC»); si chiama 201e nei file perché 201a–d erano altre cose (coordinatore). Perimetro approvato prima del
  codice.
- **Decisioni:**
  - **D-197:** Stefano, 14/12.
  - **D-198:** modello qualsiasi.
  - **D-217** (coordinatore, 19/12/2026). È approvata dal coordinatore, che **la fa vedere a Stefano**: se lui
    preferisce il ripiego sul remoto, si cambia dopo. Contiene:
    - la 201 è divisa in 201e-1 (questa) e 201e-2 (la seconda serratura, in un altro giro);
    - con il sidecar configurato ma in avvio o giù: errore chiaro con cosa fare, niente remoto. Lo «spento» della D-197
      vuol dire non configurato;
    - niente interruttore della trascrizione locale (D-199);
    - per la 201e-2: la serratura vale per tutti gli indirizzi remoti importati, https compresi, con un pulsante a parte
      riservato al titolare, e con i dati sintetici del banco che hanno un indirizzo importato;
    - test obbligatorio: con il sidecar giù, nessuna richiesta parte verso il remoto configurato.
- **Voci:** nessuna cambia stato. La nota 7 di `docs/domande-aperte.md` è spostata fra le risolte.
- **Modelli:** tutto Opus. Implementatore, revisore e bozza del perimetro sono sottoagenti; check, banco e ricontrollo
  delle mutazioni li fa il capo-slice.

## Cosa cambia
- **`assist.MotoreLocale`** (`internal/assist/locale.go`) ha `Stato()`, `Indirizzo()` e `Modello()` e va in
  `Impostazioni.Locale`. Vale per un modello qualsiasi: il contratto è `/v1/chat/completions` con il formato corto D-103
  più `/health`, che llama-server e `tools/bert-ner/servi.py` parlano già. Non ci sono rami per BERT.
- **La scelta del motore** sta tutta in `estrazione()`:
  - **sidecar configurato:** comanda il locale, con chiave vuota (la chiave remota non va mai al locale) e
    `SoloLocale`;
  - **locale non pronto:** `ErrLocaleInAvvio` o `ErrLocaleGiu` (tutti e due `ErrLocaleNonPronto`). Non parte nessuna
    richiesta, non si scrive l'audit e il remoto non si legge nemmeno;
  - **senza sidecar:** il remoto come prima.
- Nel dettato i rifiuti del testo (corto o lungo) vengono prima di «non pronto». `EstrazioneConfigurata` è vera con il
  sidecar configurato. L'audit `assist.extract` ha `motore: locale|remoto`, dove «remoto» vuol dire l'indirizzo della
  pagina anche se punta a 127.0.0.1.
- **Frasi al negozio:**
  - «L'AI del negozio si sta avviando: riprova fra un minuto.»
  - «L'AI del negozio non risponde: riprova fra qualche minuto e, se resta così, chiama il tecnico.»
- **Adattatore** `cmd/gestrip/motore_locale.go`: avvolge `*sidecar.Supervisore` con il nome della voce del catalogo
  (`apparecchio.Configurazione.ModelloEstrazione`, nessuna riga nuova nel file di configurazione). `serve` prepara i
  supervisori prima delle facce, così `Locale` è fissato prima che servano.
  - Fasi: `pronto` → pronta; `controllo`, `avvio`, `spento` → in avvio (lo spento c'è solo nei primi istanti o alla
    chiusura); `attesa`, `arresto` → giù (l'attesa segue sempre un avvio fallito o una caduta).
- **`sidecar.Stato.UltimoMotivo`** usa solo testi fissi: il testo del `Motivo`, «controllo prima dell'avvio non
  riuscito», «porta occupata», «il server non è pronto entro 3 minuti» (durate in italiano), «il server non risponde
  alla salute»… Si azzera quando torna pronto e non si scrive alla chiusura di GestRip.
- **Pagina Assistente:** la riga `#ai-local` «AI del negozio: **pronta** · Aggiorna» compare solo con il sidecar
  configurato. Quando non è pronta mostra «(ultimo problema: …)». Niente JavaScript, niente polling.
  - Con il sidecar la spia `#ai-state` dice «Usa l'AI del negozio» invece di «Configurato»/«Non configurato».
  - Niente interruttore della trascrizione.
- **Testi riscritti:** sono spariti «Ollama, llama.cpp, vLLM», `11434` e «qwen2.5:7b». Il testo dice che il server
  indicato deve servire un modello addestrato per GestRip, e che se il PC ha l'AI del negozio il dettato va solo a lei.
  Segnaposto: `http://127.0.0.1:8080` e «nome del modello addestrato per GestRip». Il manuale (cap. 10) è aggiornato e
  la figura 10.6 è rifatta.
- `docs/SVILUPPO.md`: la «scelta aperta» fra sidecar e assistente è chiusa, con una sezione nuova.

## File toccati
- **Nuovi:**
  - `internal/assist/locale.go` (+ test);
  - `cmd/gestrip/motore_locale.go` (+ test e test linux);
  - `internal/web/assistente_locale_test.go`;
  - `bench/browser/assistente-ai-negozio.json`;
  - questa ricevuta.
- **Modificati:**
  - `internal/assist/{impostazioni,dettato,modello}.go`;
  - `internal/sidecar/sidecar.go`;
  - `internal/apparecchio/{apparecchio,estrazione}.go`;
  - `cmd/gestrip/main.go`;
  - `internal/web/assistente.go`, `pagine/assistente.html`;
  - i test esistenti;
  - `bench/{deviazioni.json, scenari/assistente.json, browser/assistente-salva.json}`;
  - `tools/banco/{browser/banco.mjs, browser_test.go}`;
  - `docs/SVILUPPO.md`, `docs/domande-aperte.md`;
  - manuale cap. 10 e `img/10-assistente-desktop.png`.

## Test
- **Rossi prima del codice:**
  - **`TestLocaleNonProntoMaiIlRemoto`** (obbligatorio): in avvio e giù, con il remoto configurato con chiave, zero
    richieste per estrazione e Prova;
  - `TestLocaleProntoSenzaChiave`, `TestLocaleSoloLoopback`, `TestLocaleDaAvvioAPronto`, `TestSenzaLocaleComePrima`;
  - `TestPaginaConLocale`, `TestMessaggiDelLocale`;
  - `UltimoMotivo` del sidecar;
  - `TestFaseLocale`, `TestMotoreDelSupervisore`;
  - `TestServeAssistenteSulSidecar` (llama-server finto: 401 se arriva una chiave, il remoto conta 0 richieste);
  - `TestServeSoloTrascrizioneNienteLocale`;
  - `TestAssistenteRigaAIDelNegozio`, `TestAssistenteSenzaAIDelNegozio` (Ollama, qwen2.5, 11434 e vLLM assenti),
    `TestAssistenteProvaAIDelNegozioNonPronta`.
- **Dopo la revisione:**
  - `TestLocaleRifiutiDelTestoPrima`;
  - `TestDettatoAIDelNegozioNonPronta` (POST `/nuova/estrai`: frase in rosso, modulo intatto, niente 500, zero
    richieste al remoto);
  - il caso «pronta con un motivo rimasto»;
  - la spia con il sidecar;
  - `TestChiusuraSenzaMotivo`, `TestDurataItaliana`;
  - `TestFiglioMalatoRiparte`, che aspetta il motivo della salute invece di controllarlo subito (era una corsa);
  - `TestServeAssistenteSulSidecar`, che verifica che `Locale` sia fissato prima delle facce.

## Banco (istanza `s201e1a`, verde al primo giro)
- 1917 s, memoria disponibile minima 23,2 GiB; il modello di Stefano era acceso e non è stato toccato.
- **HTTP:** 133 scenari, 1775 passi, 0 differenze inattese.
- **Browser:** 61 scenari, 122 viste, 109 differenze attese, 0 inattese, 0 da decidere.
- **Deviazioni D-217 nuove (8):**
  - HTTP `assistente`, passo 2: introduzione, testo dell'estrazione, i due segnaposto;
  - browser `assistente-salva`, passi 0 e 1: `pagina.intro` e `pagina.ai.campi`.
- Scenario nuovo solo-Go `assistente-ai-negozio`: senza sidecar la riga non c'è.
- Gli stati pronta, in avvio e giù non si vedono nel banco: col catalogo vuoto (D-198) la ricetta fissa ferma `serve`.
  Si provano nei test Go con il figlio finto e il llama-server finto.
- Il diff del codice è identico prima e dopo il banco.
- **Figura 10.6:** rifatta con `banco manuale -nome man` sulla sola voce `10-assistente-desktop.png` e guardata prima
  del commit. Ha solo dati inventati: 127.0.0.1, «estrattore-buste», «Oreficeria del manuale».

## Per il manuale
- Cap. 10 aggiornato: configurazione, Prova, messaggi del dettato e spia «Usa l'AI del negozio».
- Figura 10.6 rifatta, perché introduzione e testo dell'estrazione sono cambiati.

## Revisione (sottoagente Opus, sola lettura)
- **ALTA:** nessuna. Ha controllato tutti i percorsi verso il remoto: `Collegamento{` si costruisce solo nella scelta
  e nel comando `verifica-modello`, che ha l'indirizzo esplicito. Se il sidecar cade fra il controllo e la richiesta, si
  ottiene un errore del modello con `motore:locale`, mai il remoto.
- **MEDIA (3, corrette):**
  - la spia «Non configurato» sopra «AI del negozio: pronta»;
  - la corsa nel test sul motivo;
  - i test che mancavano sull'ordine dei rifiuti e sul POST web con il locale non pronto.
- **BASSE (corrette):** durata in italiano; «errore» diventato una frase fissa; spento → in avvio; significato di
  `motore:"remoto"` scritto in SVILUPPO; controllo del banco sul conteggio di `#ai-local`.
- **Check:** il primo `scripts/check` è caduto su gitleaks: una chiave finta letterale accanto ad `"api_key"` in
  `motore_locale_linux_test.go`. Ora sta in una costante.

## Mutazioni
- **Implementatore:** 13 su 13 nel primo giro, poi le 8 del revisore, tutte uccise.
- **Capo-slice, ricontrollo:** 3 su 3 uccise (`SoloLocale` spento sul locale; «in avvio» trattato come pronto; una
  chiave sul locale).

## Check
`scripts/check` rosso la prima volta (gitleaks, sopra), poi verde dopo le correzioni e il banco.

## In lista
- **201e-2** (in un altro giro): seconda serratura (A) e (B), cioè la nota 8; dati sintetici con un indirizzo
  importato; scenario della conferma.
- Ricetta d'avvio per un modello non llama (BERT come sidecar), quando la D-216 lo conferma.
- Il comando `verifica-modello` resta con il suo indirizzo esplicito: è fuori dal perimetro.

## Misure dei sottoagenti
- **Bozza del perimetro** (Plan, Opus): circa 119k token, 3 minuti.
- **Implementatore** (Opus): circa 271k token e 24 minuti il primo giro, circa 295k token e 9 minuti le correzioni.
  LSP: 2 chiamate (`findReferences` su `estrazione`, `goToImplementation` su `MotoreLocale`).
- **Revisore** (Opus): circa 139k token, 3 minuti.
