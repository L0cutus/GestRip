# 205b — Uscita del candidato decisa dallo stato della wait, e un solo SIGTERM (T5.1, D-211)

- **Via:** via notturno del 18/12/2026 dell'Orchestratore (tetto 5); 3ª slice del giro, dopo 219 e 220. Conta nel
  tetto.
- **Decisioni:** **D-211** (coordinatore, 17/12/2026): l'«uscita nostra» del candidato si decide dallo stato della
  wait, non da `Vivo()`; niente attese fisse come correzione. **Estensione della D-211** (coordinatore, 18/12/2026,
  dopo il rilievo ALTA della revisione): il SIGTERM parte una volta sola, al gruppo; al processo solo se il gruppo dà
  ESRCH; il SIGKILL resta com'è. Vale anche per il supervisore di `serve`. Limite accettato dal coordinatore: un
  llama-server che allo spegnimento esce con un codice ≠0 dà un falso «interrotta» (sbaglia dalla parte prudente,
  mai un falso «promuovibile»).
- **Motivo:** nella CI della 208 (run 50009682194) `TestCandidatoMortoAllUltimaDomanda` è caduto con uscita 3
  (non promuovibile) invece di 1: il finto server era uscito da solo a fine corsa, ma `Vivo()` letto un attimo prima
  non lo mostrava ancora. Verde al rilancio.
- **Voci:** nessuna cambia stato.
- **Modelli:** tutto Opus. Implementatore e revisore sottoagenti; check, banco e ricontrollo delle mutazioni il
  capo-slice.

## Cosa cambia
- **`internal/sidecar`:**
  - `figlio.ferma` segna `termine` e `ucciso` subito prima del SIGTERM e del SIGKILL (scritti e letti dalla stessa
    goroutine; il supervisore non li legge).
  - `uscitaNostra(ws, termine, ucciso)`: nostra se il figlio è morto per il SIGTERM o il SIGKILL che gli abbiamo
    mandato, o è uscito con codice 0 dopo il nostro SIGTERM (llama-server si chiude pulito al SIGTERM). Ogni altro
    codice o segnale = caduto da solo, compresi un SIGSEGV/SIGABRT o un codice ≠0 nella pulizia allo spegnimento
    (voluto: prudente). `nostraDa(prima, …)`: mai nostra se il figlio stava già uscendo quando è partito l'arresto.
  - `inUscita(pid)` (Linux): una sola lettura di `/proc/<pid>/stat`; vero se il processo non c'è più, è zombie o ha
    il flag PF_EXITING (0x4, campo 9, letto dopo l'ultima «)» del nome del comando, funzione pura `uscitaDaStat`).
    Altri errori di lettura (EACCES con hidepid, EMFILE) = «non so» → falso: decide la wait. Fuori da Linux sempre
    falso.
  - **`Processo.FermaNostra()`** (API nuova): stesso arresto di `Ferma`, una volta sola, e dice se l'uscita è nostra
    secondo D-211. `Ferma()` invariato; il suo commento ora dice solo che il valore è «il figlio era vivo all'inizio
    dell'arresto».
  - **`segnala`:** il SIGTERM una volta sola al gruppo (di cui il figlio è leader); `kill(pid)` solo se `kill(-pid)`
    dà ESRCH. Prima partiva due volte (gruppo e processo) e llama-server, al secondo, stampa «Received second
    interrupt, terminating immediately.» ed esce con 1. **In `serve` l'arresto di llama-server cambia: diventa pulito,
    non più «immediato».** Il SIGKILL resta doppio (gruppo e processo).
- **`cmd/gestrip/candidato.go`:** `uscito := !p.FermaNostra()`; `Vivo()` decide solo se leggere il picco di memoria.

## File toccati
`internal/sidecar/figlio.go`, `figlio_linux.go`, `figlio_altri.go`, `unavolta.go`, `sidecar_linux_test.go`,
`unavolta_linux_test.go`; `cmd/gestrip/candidato.go`, `candidato_linux_test.go`.

## Test
- **Nato rosso, il caso della CI:** `TestCandidatoCadutoDopoLUltimaDomanda` (il finto chiude la connessione
  dell'ultima domanda, aspetta qualche centinaio di ms ed esce da solo con codice ≠0; 5 ripetizioni): prima uscita 3
  come nella CI, dopo sempre «il candidato si è fermato durante la corsa», uscita 1.
- `TestCandidatoCadutoPrimaODopoIlNostroSegnale` (3 giri, deterministico): «prima» con il finto fatto uscire dentro
  l'aggancio del picco e atteso finché è sparito o zombie; «dopo» con un finto che esce con 4 al SIGTERM (col vecchio
  codice: «promuovibile»). `TestCandidatoUscitoPrimaDelNostroArresto` (codice 0 e 4), `TestCandidatoFermatoDaNoi`
  (codice 0 al SIGTERM; sordo al SIGTERM e morto col nostro SIGKILL).
- `internal/sidecar`: `TestUscitaNostra` (16 combinazioni), `TestNostraDa`, `TestUscitaDaStat` (nome del comando
  con «) (» e spazi, bit acceso e spento, Z e X, campi mancanti), `TestFermaNostra`, `TestFermaNostraFiglioGiaInUscita`
  (figlio vivo con `inUscita` finta), `TestSegnalaUnaVolta` (kill finta), `TestFermaNostraUnSoloSIGTERM` (10 giri) e
  `TestSupervisoreUnSoloSIGTERM` (5 giri) con un finto «llama» che esce con 1 al secondo SIGTERM.
- Ripetizioni dell'implementatore: test della CI `-count=20` verde; sotto carico (3 binari di test in parallelo,
  24 processi sulla CPU, load ~17) 30/30; `-race` verde su `internal/sidecar` e sui test del candidato.

## Per il manuale
Niente di visibile: stessi messaggi e codici d'uscita. Un candidato che cade da solo a fine corsa ora dà sempre «il
candidato si è fermato durante la corsa…» (uscita 1), mai un verdetto. In negozio, quando GestRip si ferma o
riavvia il programma dell'AI, lo chiude in modo pulito.

## Revisione (sottoagente Opus, sola lettura)
- **ALTA (1, corretta con l'estensione della D-211):** doppio SIGTERM → llama-server esce con 1 → falso «interrotta»
  (prima della 205b il codice non contava).
- **MEDIA (2, corrette):** il ramo «stava già uscendo» e il ramo PF_EXITING non erano davvero provati (ora funzioni
  pure a tabella e stat finti); uscite sporche allo spegnimento da scrivere nel commento e in ricevuta.
- **BASSE (corrette):** commento di `Ferma`; errori di `/proc` diversi da «non esiste»; una sola lettura di `/proc`;
  modo «tardi» che cambiava copertura col carico (ora un caso deterministico per ordine).
- Verificati senza problemi: campo e parsing di `/proc/<pid>/stat`, PF_EXITING sul thread principale prima della
  chiusura dei socket, pid riciclato dopo la raccolta (nessun segnale, non nostra), nessuna lettura concorrente di
  `termine`/`ucciso`, niente stop/continued dalla wait.

## Mutazioni
- Implementatore: 8 indicate dalla revisione e dalla correzione, tutte uccise.
- Capo-slice, ricontrollo: 7 (`!prima` tolto, `termine` e `ucciso` mai segnati, PF_EXITING ignorato, SIGTERM di nuovo
  anche al processo senza condizione o su qualunque errore del gruppo, `FermaNostra` → `Ferma` nel candidato): tutte
  uccise.

## Banco
s205ba, **verde al primo giro** (ok del coordinatore perché `figlio.ferma` è nel percorso di `serve`): HTTP 133 scenari
/ 1775 passi, 0 inattese, 0 errori; browser 60 / 120 viste, 0 inattese; aspetto verde. 1908 s, minimo 45,8 GiB liberi.
Nota 8 assente.

## Check
`scripts/check` verde tre volte (prima della revisione, dopo le correzioni, con l'esito del banco): copertura 298
chiuse su 353, 0 rosse.

## In lista
- **Prima corsa vera con un candidato, o la 207:** controllare che llama-server al SIGTERM esca con 0 (con D-211 un
  codice ≠0 darebbe «interrotta»).
- Limiti scritti nel codice: un SIGKILL dell'OOM killer dopo il nostro non si distingue dal nostro; un'uscita
  spontanea con codice 0 che comincia nei microsecondi fra il controllo e il nostro SIGTERM passa per nostra.
- **Test instabile già esistente** `TestNiceDelSidecarInServizio` (`internal/sidecar`): cade con «nice 0 invece di
  19» quando si ripete nello stesso processo (`-count=15`), **anche sul codice di prima della 205b** (provato su HEAD
  in una copia); con `-count=1`, come in `scripts/check` e in CI, passa. Ipotesi dell'implementatore: il thread a
  nice 19 di `avviaCon`, quando capita sul thread principale, non si chiude e falsa la base.

## Misure dei sottoagenti
- Implementatore: Opus, circa 109k token e 15 minuti la prima parte, circa 144k token e 13 minuti le correzioni.
  LSP: 3 chiamate (riferimenti di `figlio.ferma`, `Processo.Ferma` e `segnala`), utile per controllare che il
  supervisore non cambi.
- Revisore: Opus, circa 81k token, 6 minuti.
