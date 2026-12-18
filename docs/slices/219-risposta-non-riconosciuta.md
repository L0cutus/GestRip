# 219 — Risposta del modello senza chiavi note: «non riconosciuta» (T5.1, D-210)

- **Via:** via notturno del 18/12/2026 dell'Orchestratore (tetto 5); 1ª slice del giro, prima della 220 e della 205b.
- **Decisioni:** **D-210** (Stefano al coordinatore, 17/12/2026, «Sì, fai pure quello che è necessario»), parte (1)
  della voce 45 di `docs/domande-aperte.md`. Chiavi maiuscole «non riconosciute», confronto esatto come la D-103
  (coordinatore, 18/12/2026).
- **Voci:** nessuna cambia stato (corregge un comportamento silenzioso dell'Assistente, voce 45).
- **Modelli:** tutto Opus. Implementatore e revisore sottoagenti; check, banco e mutazioni il capo-slice.

## Cosa cambia
- `internal/assist/scheda.go`, `decodifica`: un oggetto JSON senza **nessuna** delle chiavi `n o b d c p a x` è un
  oggetto ma non una risposta valida. Una chiave nota conta se c'è, qualunque valore abbia (anche `null` o `""`):
  un oggetto con chiavi note tutte vuote resta una scheda vuota valida, come prima. Le chiavi si confrontano esatte
  sul nome già decodificato (`"\u0064"` vale `d`, come `json.loads`); `N`, `D`, le chiavi lunghe dello standalone
  (`nome`, `descrizione`, `preventivo`…) e `{}` non contano.
- Effetto: `Estrai` chiede una seconda volta (D-19); se anche la seconda è così, `ErrRispostaIllegibile`, con lo
  stesso avviso al negozio e lo stesso audit non «ok» (`unreadable_answer`) della risposta illeggibile. Vale per
  qualunque modello, anche in `gestrip verifica-modello` (dove la risposta conta come «risposta illeggibile»).
- **Fallback fra le graffe:** se il testo intero è già un oggetto senza chiavi note la lettura si ferma lì: il pezzo
  dalla prima «{» all'ultima «}» sarebbe lo stesso testo. Un testo con due oggetti (`{"nome": …} {"d": …}`) resta
  JSON rotto, come prima: niente ricerca del «primo oggetto buono».
- Un oggetto con alcune chiavi note e le altre assenti si legge come prima (le assenti valgono vuote): è il caso di
  un LLM che ne omette, e sarà il formato del programma BERT della 220 (D-212).
- `docs/domande-aperte.md`, voce 45: parte (1) segnata come fatta.

## Test
- Nati rossi (misurato): in `TestLeggiRisposta` `{}`, chiavi lunghe dello standalone, chiavi maiuscole, oggetto senza
  chiavi note nel blocco markdown; in `TestEstraiUnSoloNuovoTentativo` e `TestNuovoTentativo` (percorso intero con
  audit e avviso) «senza chiavi note e poi buona», «due senza chiavi note», «errore e poi senza chiavi note».
- Già verdi e tenuti: chiave nota `null`, chiave nota `""`, tutte vuote, chiave nota con chiavi ignote (anche nel
  markdown); aggiunti dopo la revisione: solo `o` (`null` e piena) e chiave con escape JSON.
- I test che usavano `{}` come «risposta buona minima» ora usano `{"d": ""}` o `{"d": "fede"}`
  (`TestNomeDelModello`, `TestRispostaTroppoGrande`, privacy, `TestAttesaUnica`, compro oro, telefono).
- `cmd/gestrip/candidato_linux_test.go`: il candidato finto risponde ancora `{}` ai dettati che non conosce (porta la
  strada D-210 fino al comando); il test ora asserisce «c-1: risposta illeggibile», «risposte illeggibili: 1» e
  «casi con un nuovo tentativo: 1». Verdetto sui 30 casi del campione invariato.

## Per il manuale
- Se il modello risponde in un formato che il programma non conosce (per esempio con nomi dei campi diversi), il
  programma gli chiede la scheda una seconda volta da solo.
- Se anche la seconda risposta è così, si vede l'avviso della risposta illeggibile: «⚠ Il modello non ha risposto
  con una scheda leggibile, riprova.»
- Così non si apre in silenzio una scheda vuota con descrizione, preventivo e consegna mancanti.
- Una risposta con i campi giusti ma vuoti resta valida: la scheda si apre con la data di oggi, il telefono e il nome
  presi dal dettato, come prima.

## Revisione (sottoagente Opus, sola lettura)
- **ALTA:** nessuna.
- **MEDIA (2, corrette):** mancava un caso con la sola chiave `o` (un mutante che non la contava sopravviveva); il
  test del candidato non asseriva il nuovo esito di c-1.
- **BASSE (5, corrette):** `TestAttesaUnica` e i test di compro oro e telefono usavano `{}`; riga lunga nel commento
  di `Estrai`; commento sull'escape JSON; voce 45 da aggiornare.
- Casi limite controllati senza problemi: chiavi ripetute (vince l'ultima), valore non semplice su chiave nota, BOM,
  chiavi con spazi; chiamanti (`internal/verifica`, `web/assistente.go`, prova del modello nelle impostazioni,
  `modellofinto`, scenari del banco): tutti con chiavi corte. Le 1720 righe di `bench/modello` hanno almeno una
  chiave corta.

## Mutazioni
10 sul codice nuovo che compilano: 9 uccise. Sopravvive solo l'equivalente previsto (oggetto senza chiavi note
segnato «non oggetto»: il pezzo fra le graffe ridà lo stesso testo e lo stesso esito). Uccisa anche quella sul test
del candidato (`{}` → `{"d": ""}`).

## Banco
- s219a, **verde al primo giro**: HTTP 133 scenari / 1775 passi, 0 inattese, 0 errori; browser 60 scenari / 120
  viste, 0 inattese; aspetto verde. 1907 s, minimo 47,7 GB liberi. Nota 8 assente.
- Dopo il giro verde solo test, commenti e documenti (il binario del banco differisce solo nei commenti).

## Check
`scripts/check` verde due volte (prima della revisione e con l'esito del banco): copertura 298 chiuse su 353, 0
rosse.

## Misure
- Implementatore: Opus, circa 86k token, circa 3 minuti di tempo reale (stima sua: 60k token, 15 minuti). LSP: usato
  poco (3 chiamate: riferimenti di `LeggiRisposta`, chiamanti di `Estrai`), utile per confermare che i chiamanti
  stanno solo in `internal/assist`.
- Revisore: Opus, circa 103k token, circa 5 minuti.
