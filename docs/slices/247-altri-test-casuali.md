# 247 — Altri otto test che potevano cadere per caso (solo test, voce 9)

- **Via:** giro del 27/12/2026 (4ª e ultima slice). Perimetro approvato dal coordinatore.
- **Voci dell'inventario:** nessuna cambia stato. **Codice di produzione:** nessuna riga. **Banco:** non serve.
- **Modello:** capo-slice su Opus, senza sottoagenti: una riga per test, con l'aiuto della 246. Nessun revisore
  separato durante la slice; il coordinatore ha riletto il diff dopo il commit e l'ha approvato (nota del 28/12/2026).

## Cosa cambia
Come nella 246, questi test cercavano un valore corto in tutta la pagina, anche nel token CSRF, che è a caso. Ora lo cercano nella pagina
senza il token (`senzaCSRFDellaPagina`); i valori cercati sono gli stessi.

| Test | Valore | Caduta per caso (calcolata) |
|---|---|---|
| `TestPaginaStoricaHTTP` | «333» | 1 su 3.200 giri circa |
| `TestPaginaGaranziaNomeAbbreviato` | la parola «De», 5 pagine | 1 su 6.000 circa |
| `TestPaginaGaranziaPubblica` | «9876» | rarissima, meno di 1 su 100.000 |
| `TestAssistenteRaccoltaPagina` | «0114» | come sopra |
| `TestHomeVuota`, `TestCercaQRScansione` | «phx-» | come sopra |
| `TestSegnapostoOpzioni` | «CUPS» | come sopra |
| `TestAssistenteSenzaAIDelNegozio` | «vLLM» | come sopra |

I primi due erano nella voce 9; gli altri sei vengono dalla ricerca con grep e hanno lo stesso schema.

## Prove
Su due copie del repo il token è stato rifatto finché conteneva il valore cercato, restando un token valido:
- test di prima: tutti e otto cadono, proprio su quel valore;
- test nuovi: tutti e otto verdi;
- con il valore scritto davvero nella pagina i primi due cadono ancora. Per gli altri vale `TestSenzaCSRFDellaPagina` (246).

## Limiti
La ricerca copre gli elenchi scritti dentro il test (`nonContiene` e cicli) con valori fino a 4 caratteri: un caso scritto in un altro
modo può essere sfuggito.

## Per il manuale
Niente: cambiano solo i test.
