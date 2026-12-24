# 235 — Solo le iniziali dell'acquirente per le vendite importate (D-237, C-96)

- **Via:** giro del 24/12/2026 (via dell'Orchestratore, tetto 5, solo Opus); 1ª slice del giro. Perimetro approvato dal
  coordinatore prima del codice.
- **Voci:** VEN-21 (`/w/`), VEN-22 (`/current`) e VEN-28 (`/g/`) toccate, nessuna cambia stato.
- **Modelli:** tutto Opus. Implementazione, revisione in sola lettura e mutazioni: tre sottoagenti diversi. Correzioni dopo
  la revisione, test per le mutazioni sopravvissute, check e banco: il capo-slice.

## Cosa cambia
- **Regola:** sulla pagina pubblica della garanzia l'acquirente di una vendita importata dal vecchio programma delle
  garanzie compare con le sole iniziali («Mario Rossi» → «M. R.», «Mario» → «M.»). Lì il cognome poteva essere scritto
  per primo, e la regola della 224 lo avrebbe mostrato intero.
- **Vendita importata:** `vendite.id_flask` non vuoto. L'import lo scrive sempre e nessun codice del Go lo cambia, quindi
  non serve una migrazione. Vale anche con l'accesso storico spento.
- **Se viene modificata** resta importata: solo iniziali su tutte le revisioni, vecchie e nuove, anche se cambia il nome.
- **Nome senza lettere:** la pagina esce senza errori, con il campo vuoto.
- **Codice:** `vendite.InizialiNome` in `internal/vendite/nome_pubblico.go`, scelta in `leggiProiezione`. Parole e iniziali
  stanno in un punto solo, condiviso con `AbbreviaNome`, che dà gli stessi risultati di prima.
- **Non cambiano:** scheda interna, elenco e ricerca, PDF, stampe, cestino, import, audit e database.
- **Limite accettato:** le vendite nate nello standalone (`id_flask` vuoto) restano «Mario R.», anche se il cognome era
  scritto prima.
- **Banco HTTP:** `garanzia-pagina` e `garanzia-flask` aprono la stessa vendita sintetica, che ha l'id del Flask:
  `sale-public-buyer` in `atteso_go` passa da «Acquirente S.» a «A. S.».
- **Manuale, capitolo 13:** una frase in «Cosa vede l'acquirente», figura 13.17 rifatta e la sua didascalia.

## Prove
- **`scripts/check`** con l'esito del banco: uscita 0. Voci 353: chiuse 298, rosse 0, parziali 26, aperte 18, fuori v1 11;
  segreti OK.
- **Banco a giro intero**, con la «memoria libera» del coordinatore, verde al primo giro: 32 minuti, minimo 77 GB liberi.
  - HTTP: 133 scenari e 1775 passi, 0 inattese.
  - Browser: 62 scenari, 0 inattese.
- **Figura 13.17** rifatta su una seconda istanza con la sua sola ricetta e controllata a vista: «A. S.».
- **Revisione:** nessuna ALTA e nessun difetto nel codice Go. MEDIA: figura 13.17 superata, rifatta. BASSA: sezione 224 di
  `SVILUPPO.md`, corretta. BASSA: informativa privacy, in lista qui sotto.
- **`AbbreviaNome`:** versione della 224 e nuova confrontate su 13.684.672 casi, 0 differenze.
- **Mutazioni:** 68. Al primo giro 62 uccise e 6 sopravvissute: 5 chiuse con test nuovi e riprovate (vendita chiusa,
  garanzia terminata, accesso spento senza id del Flask, lettere modificatrici, scritture senza maiuscole), 1 equivalente.

## In lista
- **Informativa `/privacy`** (testo della C-94): dice «nome e iniziale del cognome», ma per le vendite importate escono
  solo le iniziali. Dichiara più di quanto si mostra. La domanda a Stefano la porta il coordinatore.
- **Nome originale del file nei link delle foto `/g/`:** voce 53 di `docs/domande-aperte.md`.

## Per il manuale
- Chi apre la garanzia di una vendita portata dal vecchio programma vede solo le iniziali dell'acquirente («M. R.»).
- Per le altre vendite si vede ancora il nome con l'iniziale del cognome («Mario R.»).
- Correggere una vendita importata non fa ricomparire il nome: restano le iniziali.
- Nella scheda e nel documento di cortesia il nome resta intero.
