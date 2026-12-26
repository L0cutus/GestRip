# 239 — L'aiutante degli aggiornamenti senza `User=` (T5.4, D-239, voce 57)

- **Via:** giro del 26/12/2026 (1ª slice su 5). Perimetro approvato dal coordinatore il 25/12.
- **Voci:** nessuna cambia stato: OPS-20, OPS-21 e OPS-23 restano parziali fino alla 217.
- **Modello:** implementatore e revisore su Opus.

## Cosa cambia
- `deploy/gestrip-scambio.service` non ha più `User=root`. Gira da root lo stesso; `NoNewPrivileges` e tutti gli altri vincoli
  restano, niente `AmbientCapabilities`. **Nessun file Go del programma cambia.** Il perché: `217a-prova-aggiornamenti-vm.md`.
- `internal/scambio/deploy_test.go` vieta `User=`, `Group=`, `SupplementaryGroups=`, `DynamicUser=` e `AmbientCapabilities=`, anche
  scritti con gli spazi, e le chiavi ripetute (una seconda riga potrebbe annullare un vincolo).
- `deploy/README.md`: corrette le righe che davano per riuscito il cambio d'utente; aggiunto come una correzione alle unità arriva a
  un PC già posato.
- `posa.sh` non cambia: un test nuovo mostra che, rilanciata con l'unità vecchia al suo posto, la riscrive e poi fa un solo
  `daemon-reload`, senza toccare altro.

## Prova con systemd vero, in CI
`TestAiutanteConSystemdVero` (passo a sé del job `test`) lancia con `systemd-run`, da root, `versioneVera` e `copiaVera` con le
proprietà lette dal file dell'unità. Due giri nella stessa esecuzione, e tutti e due contano:

| Giro | CapEff | CapBnd | versione | copia |
|---|---|---|---|---|
| unità com'è | `000001fff7fcffff` | `000001fff7fcffff` | riuscita | riuscita |
| con `User=root` | `000001fff7fcff7f` (senza CAP_SETUID) | `000001fff7fcffff` | «operation not permitted» | «operation not permitted» |

- **Versione di systemd misurata:** 259 (259.9-0ubuntu0.1), quella del runner. La VM ha la 259.5: i valori con `User=root` sono gli
  stessi visti lì nella diagnosi. La conferma sulla VM resta la 217a rifatta.
- **Rosso con l'unità vecchia:** run 51866344793 (ramo temporaneo). **Verde con la nuova:** run 51866359066. Rilanci per errori di
  montaggio del test: nessuno.
- Se con `User=root` il cambio d'utente riuscisse, il test sarebbe rosso: quel systemd non mostrerebbe il difetto.
- Su un PC di sviluppo la prova si salta e lo dice: vuole sudo e crea cartelle in `/opt` e `/var/lib`.

## Revisione e mutazioni
- Nessun rilievo alto. Due medi, corretti: due righe del README ancora sbagliate; il test sul passo della CI non vedeva un `if: false`
  o un `exit 0`, ora confronta il passo intero.
- Mutazioni: 21 che compilano, 16 uccise dal revisore. Delle 5 sopravvissute, 4 riguardavano i due buchi poi chiusi (passo della CI
  e chiavi ripetute): dopo la correzione ne ho riprovate 2, una per buco, e cadono. La quinta (controprova senza `User=root`) si vede solo in CI, dove i due
  giri sarebbero uguali e il test cadrebbe: ragionato, non provato.

## Cosa non prova
Il giro intero (path, `systemctl`, scambio, ritorno) e il programma vero: il figlio è un programma finto che controlla di girare con
l'utente giusto. Resta alla 217a rifatta. In lista: voci 58 e 59 di `docs/domande-aperte.md`.

## Per il manuale
Niente: nessun comportamento visibile cambia.
