# 220 — BERT dei dettati servito al Go nel formato corto (T5.1, D-210, D-212)

- **Via:** via notturno del 18/12/2026 dell'Orchestratore (tetto 5); 2ª slice del giro, dopo la 219.
- **Decisioni:** **D-210** parte (2) (Stefano al coordinatore, 17/12/2026); **D-212** (coordinatore, 18/12/2026):
  perimetro della slice. Precisazioni dentro la D-212: risposta con le sole chiavi trovate e `{}` se niente (non
  otto chiavi vuote); porta 27304 (la 27303 è di `-candidato`); misura con `verifica-modello -indirizzo` senza
  modificarlo; supervisore della 203 non collegato; test Python solo libreria standard dentro `scripts/check` e CI;
  licenza del modello base verificata con la fonte; niente banco docker (il diff non tocca `serve`, pagine o rotte).
- **Voci:** nessuna cambia stato.
- **Modelli:** tutto Opus. Implementatore e revisore sottoagenti; check, misura, controllo della sovrapposizione e
  verifica delle mutazioni il capo-slice.

## Cosa cambia
- **`tools/bert-ner/servi.py`** (nuovo): server HTTP solo su 127.0.0.1 (`--host` rifiutato), `--modello CARTELLA`
  (letta, mai scritta) e `--porta N` obbligatori, torch a 4 thread, solo CPU.
  - `POST /v1/chat/completions`: dall'ultimo messaggio `user` toglie la riga «Oggi: …» e prende il testo dopo la
    riga che comincia con «Dettato:» (anche su più righe), come lo scrive `assist.Domanda`. Risposta in formato
    OpenAI con content = JSON compatto con **solo le chiavi trovate**; niente trovato → `{}` (la 219 lo segna «non
    riconosciuta»). Dettato vuoto → `{}` senza chiamare il modello. `model` = nome della cartella sopra `finale`.
  - Mappatura uguale a `chiedi()`/`unisci()` di `traduttore_ner.py` e `estrai`/`cap` di `ner.py` (confrontata riga
    per riga dal revisore): BCLI → n «busta cliente N» (prima di NOME/COGNOME), NOME+COGNOME → n con `cap`, OREF → o,
    BUSTA → b, DESCR → d con `unisci`, PREV → p (primi due numeri con «/»), ACC → a, CONS → c (**solo** dal pezzo
    CONS, mai dalla data del giorno), NOTA → x uniti con «; ».
  - Errori: senza «Dettato:», corpo non JSON, JSON annidato troppo a fondo, Content-Length non numerico (anche cifre
    Unicode) → 400; senza Content-Length → 411; corpo oltre **1 MiB** → 413; Host diverso da `127.0.0.1:<porta>` o
    `localhost:<porta>` → 403; modello rotto → 502 (come il traduttore); altro errore → 500 con il solo tipo
    dell'errore. `GET /health` → `{"status":"ok"}`; altri percorsi → 404. Una richiesta al modello alla volta
    (lucchetto), timeout sul socket.
  - Registro senza dettati: solo metodo, percorso, stato, durata.
  - **Limite di 128 token** del dettato (come nello standalone): oltre, il resto si perde. Misura sotto: oggi non
    succede mai.
- `tools/bert-ner/test_servi.py` (62 test, solo `unittest`, modello finto, dati inventati), `requirements.txt` (53
  pacchetti fissati con le versioni del venv `~/ft-gestrip/venv`, comprese le dipendenze transitive e le librerie
  NVIDIA che il torch del venv si porta dietro), `README.md`.
- **`THIRD_PARTY_NOTICES`**, sezione 7 «programma BERT (tools/bert-ner, non incluso nel binario gestrip)», generata
  con `go run ./tools/notices`. `tools/notices` controlla ogni riga del `requirements.txt` contro le voci di
  `elenco.go` (fissata con `==`, stessa versione, nomi normalizzati PEP 503, niente ripetuti, commento in fondo solo
  dopo uno spazio) e viceversa; il modello base porta licenza, fonte e data.
  - **Modello base `dbmdz/bert-base-italian-xxl-cased`: licenza MIT**, fonte https://huggingface.co/dbmdz/bert-base-italian-xxl-cased
    (`license: mit` nella scheda e nei metadati), letta il 18/12/2026. I pesi v5 sono di Stefano e restano fuori dal
    repo.
  - Licenze dai metadati installati: torch e numpy BSD-3-Clause; transformers, tokenizers, safetensors,
    huggingface-hub Apache-2.0; le altre in `elenco.go`. Le `nvidia-*-cu12` sono proprietarie NVIDIA come dichiarate.
    Due casi con nota: `cuda-toolkit` non dichiara licenza (meta-pacchetto); `nvidia-nvtx-cu12` dichiara Apache 2.0
    nel campo License ma il classificatore dice proprietaria (scritta Apache-2.0).
- `scripts/check`: passo `== test Python (tools/bert-ner)` con `python3 -I -B -m unittest discover`. CI
  (`.github/workflows/ci.yml`): stesso passo con `if: ${{ !cancelled() }}`. `docs/SVILUPPO.md`, sezione Licenze: la
  regola dei requirements.

## File toccati
`tools/bert-ner/servi.py`, `tools/bert-ner/test_servi.py`, `tools/bert-ner/requirements.txt`,
`tools/bert-ner/README.md` (nuovi); `tools/notices/elenco.go`, `tools/notices/notices.go`,
`tools/notices/notices_test.go`, `THIRD_PARTY_NOTICES`, `scripts/check`, `.github/workflows/ci.yml`,
`docs/SVILUPPO.md`.

## Un oggetto con solo alcune chiavi (D-212)
Il Go legge un oggetto con alcune chiavi note e le altre assenti come quello di un LLM che ne omette: le assenti
valgono vuote (`decodifica`, ricevuta 219). Lo conferma la misura: 0 risposte illeggibili su 300, con risposte che
hanno solo le chiavi trovate.

## Misura (18/12/2026, pc-fisso, con il «memoria libera» del coordinatore)
`gestrip verifica-modello -indirizzo http://127.0.0.1:27304 -modello gestrip-bert-v5 -per-categoria 10`: 300 casi
(lo stesso campione della 205), 7 s. BERT acceso a mano e spento per pid; servizio del negozio su :43661 non toccato.

| Soglia D-208 | Misurato | Limite | Esito |
|---|---|---|---|
| a. schede tutte giuste | 92,3% (277/300) | almeno 85% | ok |
| b. per file | B-difficili 85,6% (77/90), C 100% (30/30), D 100% (100/100), D2 87,5% (70/80) | almeno 70% | ok |
| c. preventivo / acconto | 97,7% (293/300) / 100% | almeno 95% | ok |
| d. acconti / buste inventati | 0 / 0 | al più 0 | ok |
| e. illeggibili / rifiuti | 0 / 0 (nuovi tentativi 0) | al più 1% | ok |
| f. tempo per scheda p90 | 27 ms (mediana 24, max 45), 4 thread | al più 3000 ms | ok |
| g. picco di memoria (VmHWM) | 1065 MiB, del processo Python (non llama-server) | al più 2048 MiB | ok |

Per campo: nome 299, oreficeria 300, busta 295, descrizione 300, preventivo 293, acconto 300, altre note 282,
consegna 300. Gli errori sono soprattutto nelle altre note (18) e nel preventivo di D2 (7).

**Verdetto:** promuovibile sul banco (soglie D-208 tutte rispettate, nessuna frase dell'addestramento nel banco), da
confermare su dettati nuovi non generati; banco e addestramento vengono dalla stessa famiglia di generatori
(genera → genera4 → genera_ner5), quindi il banco misura forme note in frasi nuove; f e g su pc-fisso, il mini PC è
la 207.

**Sovrapposizione con l'addestramento** (controllo in sola lettura, coordinatore 18/12): v5 è addestrata da
`bert-base-italian-xxl-cased` con `ner_train5.jsonl` (6000) e validata con `ner_val5.jsonl` (400). Confronto del
testo dopo «Dettato:» con i 6 file `ner_train5`, `ner_val5`, `ner_train4`, `ner_val4`, `ner_train`, `ner_val`: **0
coincidenze** esatte e **0** normalizzate (minuscole e spazi), per tutti e quattro i file del banco (1720 casi) e
per i 300 del campione. Il conto a–g sui casi non visti è quindi lo stesso. La prova su dettati veri la chiede il
coordinatore a Stefano.

**128 token:** nessuno dei 300 casi li supera (tokenizer della v5 sul testo dopo «Dettato:», con i token speciali:
max 37, p90 28, mediana 22; misurati con un proxy usa e getta su 127.0.0.1:27305, spento). Sui 1720 casi del banco
il massimo è 38.

## Per il manuale
- Il riconoscimento dei dettati con BERT è un programmino a parte, che oggi si accende a mano su pc-fisso e risponde
  solo dal computer stesso: GestRip non lo accende ancora da solo.
- Se BERT non trova niente nel dettato, GestRip chiede una seconda volta e poi avvisa che la risposta non è stata
  riconosciuta (come per la 219).
- La data di consegna, il telefono e il nome del cliente li ricava GestRip dai pezzi che BERT riconosce.
- I dettati non finiscono mai nel registro del programmino.

## Revisione (sottoagente Opus, sola lettura)
- **ALTA:** nessuna.
- **MEDIA (4, corrette):** Content-Length con cifre Unicode e JSON annidatissimo davano un traceback senza
  risposta; licenze delle sole dipendenze dirette (ora il requirements è completo, NVIDIA comprese); tetto del corpo
  di 64 KiB troppo basso per 5000 grafemi (ora 1 MiB).
- **BASSE (corrette):** 502 documentato; limite di 128 token nel README; passo CI con `!cancelled()`; nomi PEP 503,
  ripetuti e commenti in `tools/notices`; controllo dell'Host contro il DNS rebinding; test più forti.

## Mutazioni
- Implementatore: 14 sul programma Python, tutte uccise (le 9 proposte dal revisore più Host, RecursionError, rete
  di sicurezza, tetto di 1 MiB); test nuovi di `tools/notices` nati rossi.
- Capo-slice, ricontrollo: 8 (5 Python, 3 `tools/notices`). 7 uccise subito; sopravviveva il tetto di 1 MiB
  cambiato in 2 MiB (il test leggeva il valore dalla costante): aggiunto il controllo del valore, ora uccisa.

## Check
`scripts/check` verde due volte (prima e dopo le correzioni della revisione), con 62 test Python. Le righe «usage:»
nel passo Python vengono dai test degli argomenti sbagliati (stderr di argparse), non sono errori.

## In lista
- **Per la slice del supervisore/installer (solo se BERT passa anche su dettati nuovi):** sul mini PC torch solo
  CPU, senza le librerie NVIDIA proprietarie (coordinatore 18/12); un secondo «tipo» di ricetta della 203 per un
  interprete Python e una cartella di modello con le impronte; misure f e g sul mini PC (207).
- torch è fissato a `2.11.0` mentre il venv ha la build `2.11.0+cu128` (indice di PyTorch); il requirements vale per
  Linux x86_64, senza marcatori di piattaforma.
- Le righe «usage:» di argparse nei test Python si possono silenziare (estetico).

## Misure dei sottoagenti
- Implementatore: Opus, circa 144k token e 7,5 minuti la prima parte, circa 181k token e 7 minuti le correzioni.
  LSP: usato poco (3 chiamate, due fallite per la vista vecchia di gopls); utile per trovare i riferimenti di
  `Programmi` in `tools/notices`.
- Revisore: Opus, circa 110k token, 2,5 minuti.
