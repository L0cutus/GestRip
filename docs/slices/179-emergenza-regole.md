# 179 — Registro di emergenza: regole fiscali, senza pagine (T4.14)

- **Decisione:** piano T4.14 `~/Condivisi/GestRip-Go/piano-T4.14-bozza.md`, approvato da Stefano l'08/12/2026 (riga 179,
  scelte tecniche 1, 6, 11, 12; D-178 per il motivo predefinito). Via dell'Orchestratore del 09/12 (ok diretto di
  Stefano), 2ª del giro. Slice ad alto rischio (conti fiscali).
- **Voci:** EME-06 chiusa; EME-05 ed EME-23 in parte, in `vociDivise` («resto nelle slice 180–182»; EME-23 anche «nei
  documenti (185–187)»). Nessuna D nuova.
- **Modelli:** implementatore Opus (~183k token / ~24 min, due giri); revisione Opus con mutazioni (~121k / ~5 min).
  LSP: implementatore 2 usi (`documentSymbol` su `internal/clock` per trovare `Timbro`/`Formatta`/`DataDi`, `hover` su
  `buste.Grafemi`, che non serviva: conta i grafemi `uniseg.GraphemeClusterCount`, come `internal/vendite`); revisore no.

## Cosa cambia

- Pacchetto nuovo **`internal/emergenza`** (`regole.go`), solo funzioni pure:
  - `Scorpora(lordo, aliquota)`: imponibile = arrotondamento di lordo×100/(100+aliquota) con la metà lontano da zero, IVA
    = lordo − imponibile, aliquota 0 → imponibile = lordo; conto a 128 bit (`math/bits`), giusto fino a ±int64.
  - `LeggiImporto`: ≤ 20 byte senza trim, forma `\A[0-9]+(?:[.,][0-9]{1,2})?\z`, ×100 esatto, massimo int64; «Importo
    obbligatorio.», «Importo non valido.»; zero → «Deve essere maggiore di 0.» sul campo dei centesimi, come lo standalone
    (che nel modulo non lo mostra: lo vede la 182).
  - `LeggiAliquota` (22, 10, 4, 0) e `LeggiPagamento` (contanti, pos, bonifico, non_riscosso): altro valore → «Valore non
    ammesso.», aliquota non intera → «Valore non valido.»; **vuoto o di soli spazi → il predefinito** (22, «contanti»),
    come Ecto 3.14.2 (correzione della revisione).
  - `LeggiRiga`, `LeggiEvento` (motivo vuoto → «Registratore telematico non disponibile», D-178; matricola vuota =
    nessuna), `LeggiMotivoStorno` (255 **byte** dopo il trim, messaggi fissi dello standalone); descrizione, cliente,
    motivo e matricola a 255 **grafemi**; trim degli spazi Unicode (White_Space, come `String.trim` di Elixir).
  - Formati: `Euro` (virgola, pagine), `Importo` (punto, documenti e CSV), `Timbro`, `Ora`, `DataCSV`, `OraCSV`,
    `IstanteCSV`, `AnnoDocumento` (anno di Roma, anche a Capodanno).
- Test a tabella (~200 casi + giri da −400 a 400 per le quattro aliquote confrontati con `math/big`): tutti gli esempi
  dei test dello standalone (`Entry.split/2`, «create_entry/4 arithmetic» e «refusals», `Entry.euros/1`, timbri e ore
  di `emergency_live_test` e `emergency_documents_test`, eventi di `open_event`) più i casi limite (metà esatte, ±int64,
  «0,5», «1.234,56», «12,», «+5», 20/21 byte, 255/256 grafemi con l'accento combinante, 128 «é» = 256 byte, Capodanno).
  `TestMessaggiLetterali` (testi scritti per esteso) e `TestSpaziUnicode` (U+00A0, U+3000, U+2028). Copertura delle
  istruzioni del pacchetto 100%.
- `tools/copertura`: EME-05 ed EME-23 in `vociDivise` (6 voci; il test controlla le note).
- `docs/SVILUPPO.md`: sezione «Registro di emergenza: regole fiscali (slice 179, EME-05, EME-06, EME-23)».
- `docs/domande-aperte.md`: voce 39 decisa dal coordinatore (il commento `gestrip-apparecchio` resta); **voce 40 nuova**:
  nelle vendite i mesi della garanzia vuoti danno «Campo obbligatorio.» mentre lo standalone, per la stessa regola di
  Ecto, darebbe probabilmente 24 (dedotto, non misurato; in lista).

## Revisione

Il revisore ha controllato sui sorgenti pubblici di Ecto 3.14.2 (la versione di `mix.lock`), Elixir 1.18.4 e Decimal
3.1.2. **1 ALTA** (corretta): aliquota e pagamento vuoti venivano rifiutati, lo standalone prende il predefinito dello
struct. **2 MEDIA** (corrette): messaggi confrontati con le costanti stesse (un refuso passava); trim Unicode non
provato. 1 BASSA (corretta): forma scritta `^…$` nei commenti invece di `\A…\z`. Nota per la 180: il totale delle righe
in Elixir non ha limiti, in Go la somma dei lordi va controllata contro l'overflow. I 5 dubbi dell'implementatore: 4
confermati sul sorgente, 1 sbagliato (quello dell'ALTA).

## Mutazioni

Implementatore: 18, 17 uccise, 1 equivalente (`aliquota == 0` → `== -1`). Revisore: 47 che compilano, 41 uccise, 2
equivalenti (`^…$` = `\A…\z` senza flag `m`; `TrimSpace` = `TrimFunc(IsSpace)`), 4 vere (trim solo ASCII e 3 testi);
dopo le correzioni 11 su 11 uccise (comprese le 4 vere e il ritorno al vecchio vuoto).

## Banco

Nessuno: la slice non aggiunge rotte né pagine (piano, riga 179). `scripts/check` verde (uscita 0) dell'implementatore e
della sessione principale. Copertura: senza l'esito di un banco lo strumento dà 65 chiuse (le voci provate dal banco
contano come parziali); rispetto all'ultima copertura col banco (s178a: 282 chiuse, 18 parziali, 42 aperte) la 179 porta
EME-06 a chiusa ed EME-05 ed EME-23 a parziali: **353, chiuse 283, rosse 0, parziali 20, aperte 39, fuori v1 11**
(calcolato, si conferma col prossimo giro del banco, nella 180).

## Per il manuale

Niente di visibile: la slice prepara i conti del registro di emergenza, che si vedono dalla 180. Da ricordare per il
capitolo 15: l'importo si scrive con la virgola o il punto e al massimo due decimali, senza punti delle migliaia; l'IVA
la calcola il programma dal totale; se si lasciano vuoti, l'aliquota è 22% e il pagamento «Contanti».
