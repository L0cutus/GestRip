# 241 — `posa.sh` rilanciata ricarica systemd se serve (T5.4, D-241, voce 59)

- **Via:** giro del 26/12/2026 (3ª slice su 5). Perimetro e prova in CI approvati dal coordinatore prima del codice.
- **Voci dell'inventario:** nessuna cambia stato.
- **Modello:** implementatore e revisore su Opus.

## Cosa cambia
- **Difetto (voce 59):** se la posa si fermava dopo aver scritto un'unità e prima del `daemon-reload`, il rilancio trovava il file
  uguale e non ricaricava. Si perdeva anche l'avviso del riavvio di `gestrip.service`.
- **Ora:** per ogni unità già uguale `deploy/posa.sh` chiede `systemctl show -p NeedDaemonReload --value`. Con «yes» fa un solo
  `daemon-reload`, dopo tutte le scritture e prima degli `enable`, e scrive il perché. «no», risposta vuota o errore: non ricarica e
  prosegue.
- Se l'unità è `gestrip.service` ed è attiva, esce l'avviso del riavvio, con parole sue: non dice «riscritta» se in quel giro non lo
  è stata. La posa non riavvia mai il servizio.
- **Nessun file Go del programma cambia**, e nemmeno le unità. La 217a prende `deploy/` da `ce242e3`: per lei non cambia niente.

## Prove
- **Con il `systemctl` finto:** tre test nuovi, visti rossi con lo script vecchio. Uno interrompe davvero la posa sul `daemon-reload` e
  poi la rilancia.
- **Con systemd vero, in CI:** `TestNeedDaemonReloadConSystemdVero` (passo a sé del job `test`) scrive un'unità sua, la carica, la
  riscrive con una rinomina come fa la posa e legge «no», «yes» e, dopo il `daemon-reload`, «no». Verde al primo giro su systemd 259
  (259.9-0ubuntu0.1), run 51876061943 (ramo temporaneo, poi tolto). Su un PC di sviluppo si salta: vuole sudo e scrive in
  `/etc/systemd/system`.

## Revisione e mutazioni
- Nessun rilievo alto. Uno medio, corretto: nessun test proteggeva il passo nuovo della CI, ora `TestPassoDellaRicaricaInCI` lo confronta
  riga per riga. Fra i bassi, corretti i messaggi, il finto `systemctl` e i documenti.
- Mutazioni di `posa.sh`: 24 valide, 22 uccise dal revisore; le 2 sopravvissute, riprovate dopo le correzioni, cadono. Cadono anche il
  passo della CI con `if: false` e l'avviso con le parole sbagliate.

## Limiti
- systemd dice «yes» solo se il file è **più recente** di quello in memoria (letto nel sorgente dal revisore, non provato): se l'orologio
  è tornato indietro la posa non ricarica.
- Se la posa si rifiuta a metà delle unità (per esempio una è mascherata), la ricarica arriva solo al rilancio dopo aver sistemato
  quella. Il rifiuto a metà c'era già.
- `posa.sh` intera con systemd vero non è stata provata in questa slice.

## Per il manuale
Niente: nessun comportamento visibile a chi usa il programma cambia.
