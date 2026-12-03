# 147 — Test instabile `TestLavoroSiFerma` (voce 20)

- **Fonte:** voce 20 di `docs/domande-aperte.md` (caduto in tre CI su quattro, «3 attese, volute 4»). Si corregge solo
  il test; il codice di produzione (`Pianificatore.Lavoro`) non cambia.
- **Modelli:** implementatore Opus (~60k token, ~15 minuti di orologio, ripetizioni e mutazioni comprese).
  `scripts/check` verde.

## Causa

Il ciclo è `for aspetta(ctx) { if ctx.Err() != nil { return }; giro }`. Il terzo `manda` torna appena la terza attesa
ha preso il valore; il test fa i suoi controlli e chiama `ferma()` mentre il lavoro può essere ancora fra l'attesa e
`ctx.Err()`. Se il lavoro arriva al controllo dopo lo stop, torna senza il terzo giro e senza la quarta attesa: 3
attese. Se arriva prima, fa il terzo giro ed entra nella quarta attesa: 4. Più facile con un solo processore (come sul
runner sotto carico). Il codice è giusto: dopo lo stop non fa giri; il test contava un numero che dipende dal caso.
Anche il controllo «dopo tre giri» poteva girare prima che il terzo giro fosse fatto.

## Correzione (`internal/jobs/jobs_test.go`)

- `aspettaFinta` ha un canale `entrate` (facoltativo, con buffer): ogni chiamata ci lascia un segno appena entrata.
- Il test, dopo i tre `manda`, **aspetta la quarta entrata** prima dei controlli e di `ferma()`: a quel punto il terzo
  giro è finito e il lavoro è fermo nella quarta attesa. Dopo lo stop chiede ancora **esattamente 4** attese e nessuna
  entrata in più nel canale.
- Scelta fra le due strade della voce: «aspettare la quarta» è più solida di «3 o 4», perché lascia il conteggio
  esatto (un'attesa o un giro in più dopo lo stop si vede sempre, non a volte) e rende veri i controlli «dopo tre giri».
- Altri test nello stesso file con lo stesso schema: **nessuno** (`aspettaFinta` si usa solo qui; `TestArrestoDuranteUnLavoro`
  e il test del briefing non contano attese). Gli `aspettaFinta` di `internal/backup` sono un'altra cosa (giri a numero
  fisso, senza `ferma()` concorrente), non toccati.

## Numeri

| | prima | dopo |
|---|---|---|
| `-count=500 -cpu=1` | 9 cadute | — |
| `-count=500 -cpu=2` / `-cpu=4` | 0 / 0 | — |
| `-count=2000 -cpu=1` | **71 cadute** (3,6 %) | 0 |
| `-count=2000 -cpu=2` / `-cpu=4` | — | 0 / 0 |
| `GOMAXPROCS=1 -count=2000` | — | 0 |
| `-race -count=300 -cpu=1,4` | — | 0 |

## Mutazioni (su `Lavoro`, ripristinato dopo ognuna)

Tutte e sei prese dal test corretto: giri all'infinito dopo lo stop («il lavoro non si ferma»); un'attesa in più dopo
lo stop («5 attese, volute 4»); un giro e un'attesa in più dopo lo stop («5 attese»); lavoro che non torna («non si
ferma»); lavoro che smette da solo dopo due giri (il terzo `manda` resta senza nessuno); giro prima della prima attesa
(seconda parte del test).

## Voce 18 (`TestNienteOrfani`, non corretta)

Non è la stessa causa. Lì non si conta niente: il test aspetta fino a 20 s che il figlio finto «nonno» scriva il pid
del nipote in un file (`aspettaChe` con tempo fisso), e alla CI il file non è arrivato in 20 s. Resta un'attesa a
tempo fisso sotto carico (o un nonno che non riesce ad avviare il nipote ed esce senza dirlo); la voce 18 resta aperta.
