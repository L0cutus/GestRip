# tools/bert-ner: il BERT dei dettati per il Go (slice 220, D-212)

`servi.py` serve il modello BERT NER dei dettati (v5, addestrato con `ner.py` dello standalone) al Go nel
**formato corto della D-103**, così `gestrip verifica-modello -indirizzo` e l'Assistente possono parlarci. Il
«traduttore» dello standalone (`traduttore_ner.py`) risponde con le chiavi lunghe, che il Go non legge (voce 45
di `docs/domande-aperte.md`): questo programma fa lo stesso lavoro di BERT, ma si ferma alle chiavi corte e la data
di consegna, il telefono e il resto li ricava il Go.

**Non è collegato al supervisore dei programmi della 203**: si lancia a mano. Collegarlo sarà una slice a parte,
solo se la misura con `gestrip verifica-modello` passa le soglie della D-208.

## Avvio

Serve un Python con `torch` e `transformers`: `requirements.txt` fissa tutti i pacchetti che si portano dietro su
Linux, con le versioni del venv dell'addestramento (su pc-fisso si usa quel venv). Comprende le librerie CUDA di
NVIDIA, con licenza proprietaria, che il torch del venv si porta dietro anche se qui si usa solo la CPU. Dalla radice del repo:

```sh
~/ft-gestrip/venv/bin/python -I tools/bert-ner/servi.py --modello ~/ft-gestrip/out-ner-bert-v5/finale --porta 27304
```

- `--modello`: la cartella `finale` dell'addestramento (`config.json`, `model.safetensors`, tokenizer). Si apre
  in sola lettura e senza rete (`local_files_only`, `HF_HUB_OFFLINE`).
- `--porta`: la porta. Ascolta **solo su 127.0.0.1**: non c'è un'opzione per l'host.
- Solo CPU, 4 thread di torch. In memoria circa 1,2 GB.
- BERT vede al più **128 token** del dettato: il resto si perde, come nello standalone. Misura del 18/12/2026: nei
  1720 casi del banco il dettato più lungo è di 38 token.
- **I pesi non stanno nel repo** (né quelli addestrati né il modello base `dbmdz/bert-base-italian-xxl-cased`,
  licenza MIT: vedi `THIRD_PARTY_NOTICES`, sezione 7).

## Formato

- `POST /v1/chat/completions`, come un server compatibile OpenAI. Si legge l'**ultimo** messaggio con ruolo `user`,
  quello che scrive `assist.Domanda`:

  ```
  Oggi: giovedì 17/12/2026
  Dettato: <testo del dettato, anche su più righe>
  ```

  A BERT va solo il testo dopo `Dettato: ` (senza spazi ai bordi); la riga `Oggi:` e i messaggi di sistema non
  contano. Il campo `model` della richiesta si ignora.
- Risposta: `id`, `object`, `created`, `model` (il nome della cartella del modello, quella sopra `finale`),
  `choices[0].message.content`, `finish_reason` `stop`, `usage` (a zero). Il `content` è un oggetto JSON compatto
  con **solo le chiavi che BERT trova**, come `chiedi()` di `traduttore_ner.py`:

  | etichetta di BERT | chiave | valore |
  |---|---|---|
  | BCLI (vince su NOME) | `n` | `busta cliente N` (il primo numero) |
  | NOME, COGNOME | `n` | il primo di ciascuno, con le iniziali maiuscole |
  | OREF | `o` | il primo pezzo |
  | BUSTA | `b` | il primo numero |
  | DESCR | `d` | i pezzi ricuciti (con la punteggiatura originale se fra due pezzi c'è solo quella) |
  | PREV | `p` | i primi due importi, `N/M`: «18,50» e «18.50» → `18,50`, «1.200» → `1200` (D-240) |
  | ACC | `a` | il primo importo, scritto allo stesso modo |
  | CONS | `c` | il primo pezzo, com'è (la data la ricava il Go); mai la data di oggi |
  | NOTA | `x` | i pezzi uniti con `; ` |

  Se BERT non trova niente il `content` è `{}`: il Go lo segna «risposta non riconosciuta» (slice 219) e chiede
  una seconda volta. Un dettato vuoto dà `{}` senza chiamare il modello.
- Errori (JSON `{"error": ...}`, mai con il testo del dettato):
  - 400: senza la riga `Dettato:`, corpo non JSON (anche annidato troppo a fondo) o senza messaggi dell'utente,
    `Content-Length` che non è un numero di sole cifre;
  - 403: intestazione `Host` diversa da `127.0.0.1:<porta>` o `localhost:<porta>` (contro il DNS rebinding: una
    pagina web aperta sul computer non può usarlo);
  - 404: ogni altro percorso; 411: senza `Content-Length`; 413: corpo oltre 1 MiB (il Go manda dettati fino a
    5000 grafemi);
  - 502: il modello si è rotto, come nel traduttore (solo il tipo dell'errore); 500: ogni altro errore imprevisto
    (solo il tipo).
- `GET /health` → `{"status":"ok"}`: il server ascolta solo dopo aver caricato il modello.
- Più richieste insieme si accettano, ma il modello ne fa una alla volta. Un client che non manda il corpo viene
  chiuso dopo 15 s.
- **Log**: una riga per richiesta su stderr con ora, metodo, percorso (`(altro)` se non è uno dei due), stato e
  durata. Mai il testo del dettato né la query.

## Test

Solo libreria standard, con un modello finto (una funzione che dà i pezzi per etichetta): girano in
`scripts/check` e nella CI.

```sh
python3 -I -B -m unittest discover -s tools/bert-ner -p 'test_*.py'
```
