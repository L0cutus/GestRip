# 224 — Nome dell'acquirente abbreviato sulla pagina pubblica della garanzia (D-168, D-234)

- **Via:** giro del 23/12/2026 (via dell'Orchestratore, tetto 5, solo Opus), passato dal coordinatore; 1ª slice del
  giro. Il perimetro è nella D-234: R = (a), abbreviazione dentro `internal/vendite`, frase nel capitolo 13, figure
  rifatte con le ricette invariate (F = a).
- **Voci:** VEN-21 (`/w/`), VEN-22 (`/current`) e VEN-28 (`/g/`) toccate, nessuna cambia stato.
- **Modelli:** tutto Opus. L'implementazione l'ha fatta un sottoagente; la revisione un altro, in sola lettura; due giri
  di mutazioni altri due. Le correzioni dopo la revisione, check, banco e controllo delle figure li ha fatti il
  capo-slice.

## Cosa cambia
- **`vendite.AbbreviaNome`** (`internal/vendite/nome_pubblico.go`), applicata in `leggiProiezione`. Da lì passano
  `/w/{token}`, `/w/{token}/current` e i vecchi QR `/g/`, quindi il nome intero non arriva mai alla faccia pubblica.
- **Regola:**
  - il nome si normalizza in NFC;
  - separano le parole gli spazi unicode, «,», «;», «/» e i caratteri invisibili U+180E, U+200B–U+200D, U+2060 e
    U+FEFF;
  - la prima parola resta com'è scritta («mario rossi» → «mario R.»);
  - di ogni parola che segue si scrive la prima lettera in maiuscolo con il punto. Le lettere modificatrici (Lm), come
    l'apostrofo U+02BC, non fanno da iniziale;
  - le parole senza lettere si saltano;
  - vuoto o soli separatori → "";
  - il punto fa parte della parola («M.Rossi Bianchi» → «M.Rossi B.»).
- **Non cambiano:** scheda interna, elenco e ricerca, PDF col QR, stampe, cestino, importazione, audit e database.
- **Banco HTTP:** negli scenari `garanzia-pagina` e `garanzia-flask`, `sale-public-buyer` non si confronta più e sta in
  `atteso_go` («Acquirente S.»). È una differenza voluta: lo standalone mostra il nome intero.
- **Manuale, capitolo 13:**
  - nel campo del nome si scrive prima il nome e poi il cognome;
  - «Cosa vede l'acquirente» dice che compaiono il nome e l'iniziale del cognome;
  - didascalia della figura 13.12;
  - 5 figure rifatte: `13-garanzia-{valida,sostituita,terminata,chiusa,vecchio-qr}-telefono.png`.
- **`docs/SVILUPPO.md`:** sezione nuova «Nome abbreviato sulla pagina della garanzia (slice 224, D-234)».

## Prove
- **`scripts/check`:** uscita 0. Voci 353: chiuse 63, rosse 0, parziali 261, aperte 18, fuori v1 11; segreti OK.
- **Banco a giro intero**, con la «memoria libera» del coordinatore, partito alle 00:41 e durato 31 minuti, minimo
  73 GB liberi, nessun avanzo:
  - HTTP: 133 scenari e 1775 passi, 0 inattese;
  - browser: 62 scenari, 0 inattese;
  - banco manuale di tutto il capitolo 13 (17 figure): cambiano solo le 5 figure della pagina pubblica, controllate a
    vista dal capo-slice. La figura del rifiuto aveva solo byte diversi ed è stata lasciata com'era.
- **Revisione:** nessuna ALTA.
  - MEDIA 1, le figure: rifatte.
  - MEDIA 2, le vendite importate col cognome scritto prima: in lista, domanda a Stefano.
  - 4 BASSE corrette: separatori, NFC, Lm e una frase del manuale. Il riferimento D-168 nel commento è giusto (la
    D-168 contiene il nome abbreviato).
- **Mutazioni:**
  - 1° giro, sul codice di prima: 34 mutazioni, 31 uccise, 3 equivalenti;
  - 2° giro, sul codice finale: 44 mutazioni, 40 uccise. Delle 4 sopravvissute, 3 sono chiuse con test nuovi (ToTitle,
    NFKC, punto come separatore) e 1 è equivalente (TrimSpace sulla prima parola).
- Dopo il banco sono cambiati solo `AbbreviaNome`, i suoi test e due frasi dei documenti; go.mod e go.sum sono
  invariati. Per questo il coordinatore ha detto che il banco non va rifatto.

## In lista
- **Vendite importate dal vecchio programma delle garanzie (vecchi QR `/g/`):** se il nome era scritto col cognome
  prima, si vede il cognome intero. La domanda a Stefano la porta il coordinatore, perché riguarda dati veri.
- **Modulo della vendita:** l'etichetta e il placeholder del campo del nome non dicono «nome e cognome» in
  quest'ordine.
- **Nomi delle ricette del banco manuale** («Terzo acquirente del manuale» → «Terzo A. D. M.»): lasciati così (F = a).
