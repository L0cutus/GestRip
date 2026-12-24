# shellcheck sugli script, in `scripts/check` e in CI

- **Via:** giro del 24/12/2026 (5ª e ultima slice), via dell'Orchestratore il 25/12 alle 00:37, perimetro del coordinatore.
- **Voci dell'inventario:** nessuna cambia stato. Nessun file Go toccato, niente banco.
- **Modello:** il capo-slice, su Opus; nessun sottoagente e nessuna revisione indipendente.

## Cosa
- `scripts/controlla-script`: passa shellcheck 0.12.0 su tutti gli script di shell del repo, trovati per estensione o dalla
  prima riga (9, compreso sé stesso). Lo chiamano `scripts/check`, come primo passo, e la CI.
- Binario mancante, versione diversa o elenco vuoto sono errori, mai un salto. Le opzioni personali (`SHELLCHECK_OPTS`,
  `~/.shellcheckrc`) non contano.
- La CI scarica l'archivio della release e ne verifica l'impronta, senza usare lo shellcheck del runner. Origine
  dell'impronta in `docs/SVILUPPO.md`, «Strumenti a versione fissata».

## Avvisi trovati: 7, in tre script
| Dove | Avviso | Cosa si è fatto |
|---|---|---|
| `scripts/check`, `VAR= ` (3 volte) | SC1007 | `VAR=''`, stesso valore vuoto |
| `scripts/check`, elenco dei `.go` per gofmt | SC2046 | deroga: un argomento per file, è voluto |
| `scripts/check`, `$B` della copertura | SC2086 | deroga: vuoto o due argomenti, è voluto |
| `deploy/posa.sh`, `A && B \|\| rifiuta` | SC2015 | deroga: `rifiuta` esce, vale per tutte e due le condizioni |
| `tools/schema-standalone/rigenera.sh`, `ls \| wc -l` | SC2012 | deroga: è solo un conteggio |

In `posa.sh` e `rigenera.sh` è cambiato solo un commento. Nessun difetto vero trovato.

## Prove
- Percorso inesistente, versione diversa ed elenco vuoto (in un repo di prova): uscita 1 con il messaggio.
- Un difetto in uno script senza estensione e con uno spazio nel nome: trovato, uscita 1.
- I comandi del passo della CI, lanciati su pc-fisso come sono scritti: uscita 0.

## Limiti
- Non guarda i comandi scritti dentro i workflow e i Dockerfile.
- `$B` si divide sugli spazi: un `GESTRIP_BANCO_ESITO` con uno spazio nel percorso non funziona, come prima.
