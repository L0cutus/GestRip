# 196 — Manuale: figure dei capitoli 11 (backup) e 12 (cestino e conservazione)

- **Decisione:** via **C-42** dell'Orchestratore (Stefano, 13/12/2026 sera: «confermo»; impronta `449c8d7`), prima
  delle due slice di sole figure 196–197. Supera la decisione del coordinatore del 12/12 (figure dei capitoli 11–14 a
  parole): ora il banco le prepara.
- **Voci:** nessuna voce cambia stato. Nessuna D nuova (ultima D usata: D-188). Niente codice dell'app (`cmd/` e
  `internal/` non cambiano); solo il banco, l'elenco delle schermate e il manuale.
- **Modelli:** tutto Opus.
  - Implementazione e correzioni: ~360k token, ~20 min.
  - Review in sola lettura: ~142k token, ~4 min.
  - LSP: nessuna chiamata diretta (grep e lettura dei file).

## Cosa cambia

- **7 figure nuove**, tutte fatte. Nessuna è rimasta a parole.

  | Figura | File | Cosa mostra |
  |---|---|---|
  | 11.4 | `11-copia-remota-impronta-desktop.png` | l'impronta del server, primo passo della copia remota |
  | 11.5 | `11-copia-remota-salvata-desktop.png` | la copia remota salvata |
  | 11.6 | `11-riquadro-rosso-desktop.png` | il riquadro rosso «⚠ Backup: c'è un problema» |
  | 11.7 | `11-copia-isolata-desktop.png` | il riquadro giallo della copia isolata |
  | 11.8 | `11-conferma-ripristino-desktop.png` | la pagina «Conferma del ripristino» |
  | 12.4 | `12-cestino-scaduta-telefono.png` | «Finestra scaduta», poi il rifiuto «Serve un backup verificato dopo il cestinamento.» |
  | 12.7 | `12-registro-conservazione-desktop.png` | l'avviso della conservazione D-130 nel registro |

  Nel capitolo 12 le vecchie figure 12.4 e 12.5 diventano 12.5 e 12.6. `da-scrivere.md` è aggiornato.
- **Banco** (`tools/banco/gomanuale.go`, `sftpfinto.go`, `manuale.go`, `istanza.go` e altri):
  - Prima delle schermate `banco manuale` accende 3 container nella rete interna, senza porte sull'host, e li spegne
    alla fine anche dopo un errore. Anche `banco giu` li conosce.
  - **Server SFTP finto** (`banco sftp-finto`): fatto con il binario del banco, chiave fissa (così l'impronta della
    figura non cambia), indirizzo `sftp.esempio.invalid`.
  - **Go dei backup**: copia dei dati del Go del confronto, fatta con quel Go in pausa. La chiavetta è configurata ma
    non c'è, quindi compare il riquadro rosso. Con le funzioni del programma ci sono anche una busta nel cestino da 45
    giorni e la riga d'audit D-130, uguale a quella della conservazione vera.
  - **Copia isolata**: un ripristino vero, con `gestrip backup` e `gestrip restore` in due container senza rete.
  - `banco su` scrive in Caddy i due siti nuovi. `banco manuale` si ferma se l'istanza è stata creata da un banco
    vecchio.
  - Test nuovi: il server finto contro il codice vero della copia remota, la preparazione dei dati, l'orchestrazione e
    il controllo dell'istanza vecchia.

## Revisione

- Nessuna ALTA né MEDIA. Sicurezza e isolamento controllati: rete `--internal`, utente 1000, `--cap-drop ALL`,
  sola lettura, percorsi dentro l'istanza.
- 3 BASSE, tutte corrette:
  - il test non pretendeva il rifiuto «Serve un backup verificato…»;
  - un'istanza creata da un banco vecchio veniva bruciata, ora c'è il controllo;
  - la didascalia della 11.5 non nominava «Cambia la configurazione».

## Banco

- **Giro 1:** fermo dopo 80 s. La ricetta `copia-remota-chiave` usava una costante dentro `evaluate` senza passargliela.
  Corretta passandola come argomento.
- Check: verde (uscita 0) dopo un messaggio d'errore corretto per staticcheck.
- **Giro 2**, su un'istanza nuova: verde, 98 schermate, 81 s, memoria minima 23 GB.
  - Le 7 figure nuove le ho guardate tutte: giuste, solo dati inventati.
  - Il giro ha riscritto 5 figure vecchie (06-fotocamera, 06-lista, 06-senza-fotocamera, 09-storico-lotto,
    13-garanzia-rifiuto). Le ho rimesse come nel commit: se ne occupa la 197, che rifà le date.
- Dopo il giro sono cambiati solo i test del banco, il controllo dell'istanza vecchia (che non tocca le ricette) e la
  didascalia.

## In lista

- `docs/manuale/img/` arriva a ~7 MB, oltre la soglia di 3 MB del banco.
