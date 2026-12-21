# Console — I comandi della console rispettano il giornale (T5.3, D-227)

- **Via:** via del 21/12/2026 dell'Orchestratore (tetto 5, solo Opus); 3ª slice del giro. Perimetro mandato al
  coordinatore prima del codice e approvato con la **D-227**.
- **Decisioni:** **D-227** (coordinatore, 21/12): supera la **D-220 F** solo per il backup **a mano** (notturno ed
  «Esegui adesso» dentro `serve` invariati); perimetro punti 1–10, scelte A–E sulla prima opzione (lucchetto del
  giornale esclusivo riusando `prendiLucchettoOperazioni`; anche chiave-backup, chiave-sftp e verifica-backup; backup
  rifiutato con il giornale fermo anche con `-cartella`; lucchetto nella cartella di `-db`). Scelte dell'implementatore
  confermate: verifica-backup passa anche con una richiesta presente; un giornale senza esito letto con il lucchetto
  preso è detto «interrotta»; la guardia sta dopo i controlli che non toccano niente; il percorso della cartella resta
  nel messaggio «occupato». Il messaggio di root mostra il proprietario vero della cartella dei dati se non è root,
  altrimenti `<utente del servizio>`. Viene dalla lista della 212 (D-222), ora fatta.
- **Voci:** nessuna voce dell'inventario si chiude.
- **Modelli:** tutto Opus. Implementazione, revisione e mutazioni sono sottoagenti; check e banco li ha rilanciati il
  capo-slice.

## Cosa cambia
Regole e testi in `docs/SVILUPPO.md`, sezione «Comandi della console e giornale (slice console, D-227)».
- **Guardia comune** (`cmd/gestrip/guardia_console.go`, `guardiaConsole`): rifiuto di root, lucchetto del giornale
  esclusivo nella cartella di `-db`, lettura del giornale, rifiuto con il giornale fermo (`Stato.Fermo()`, la stessa
  nozione di `serve` e della pulizia) o con `scambio/richiesta.json`; lucchetto tenuto fino alla fine del comando.
- **Comandi con la guardia completa:** reset-link, primo-titolare, invito, esporta-dettati, backup, backup-remoto,
  prova-backup, chiave-backup, chiave-sftp (anche con `-togli`, `-cartella`/`-chiavetta`, `-remota`).
- **verifica-backup:** rifiuto di root e lucchetto, ma passa con il giornale fermo (serve al tecnico per scegliere il
  backup da ripristinare).
- **Ordine dei lucchetti:** prima il giornale, poi quello dei backup, come aggiorna e torna-indietro.
- **Uscite:** 1 per i rifiuti, 2 per l'uso sbagliato. Testi allargati di `giornale.ErrOccupato` ed `errRoot` (con
  `sudo -u <utente> gestrip …`); messaggi «giornale fermo» e «richiesta presente» con il `-db` giusto.
- **Invariati:** versione, verifica-pacchetto, giornale stato, verifica-modello, modelli; backup notturno ed «Esegui
  adesso» dentro `serve`.

## Test
`cmd/gestrip/console_linux_test.go` (nuovo), test prima rossi (uscite nei temporanei della slice): per ognuno dei 9
comandi i rifiuti (root, lucchetto occupato, giornale in corso, interrotto, fallito senza ritorno, illeggibile,
richiesta presente: uscita 1, cartella dei dati e destinazioni identiche byte per byte, lucchetto libero dopo, e da root
**nessun file del lucchetto creato**, provato invertendo a mano l'ordine: 10 test cadono) e i passaggi (nessun giornale,
riuscita, fallita con ritorno pulito, risolta a mano); verifica-backup con il giornale fermo; ordine dei lucchetti;
backup a mano e invito che tengono il lucchetto fino alla fine (aggiorna e pulizia vedono «occupato»); comandi con un
altro collegamento aperto sul database; proprietario della cartella dei dati nel messaggio di root (normale, root,
illeggibile, utente sconosciuto); `-db` giusto nei messaggi; esporta-dettati senza percorsi. Nessun test esistente
adattato. Dopo il banco solo test (sotto, «Mutazioni»).

## Per il manuale
- I comandi della console (backup, invito, reset-link, primo-titolare, chiavi, esporta-dettati…) si lanciano come
  utente del servizio, per esempio `sudo -u <utente del servizio> gestrip backup …`; da root si rifiutano e dicono come
  lanciarli.
- Se un aggiornamento, un ritorno o un'altra operazione sta girando, il comando dice che un'altra operazione è in corso
  e di riprovare quando ha finito, e non fa niente.
- Se GestRip è fermo per il giornale delle operazioni, il comando lo dice e rimanda a `gestrip giornale stato`: va
  prima risolto il giornale.
- `gestrip verifica-backup` funziona anche con GestRip fermo: serve per scegliere il backup da ripristinare.
- Mentre gira un backup a mano, l'aggiornamento non parte: si aspetta che il backup finisca.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA; guardia giusta in tutti i 9 comandi e nei loro rami. MEDIA 1 (il test di root creava prima il file del
lucchetto, quindi un'inversione root/lucchetto non sarebbe caduta) chiusa. BASSE chiuse: 2 (lucchetto tenuto fino alla
fine provato anche per invito), 3 (`-db` giusto nei messaggi), 6 (commento sbagliato). BASSE in lista: 4 → **voce 50**
di `docs/domande-aperte.md` (manuale cap. 11 e 14, T5.4 o slice del manuale), 5 → **voce 51** (`-db` attraverso un
collegamento simbolico, c'era già prima; 217 o pulizia).

## Mutazioni
152 mutanti compilati: primo giro 120 uccisi, 29 sopravvissuti (più 3 riscritti perché compilassero). 24 erano buchi
veri dei test (rilascio del lucchetto subito dopo la guardia in 8 comandi, rami `-chiavetta`, `-remota` e backup-remoto
che configura, richiesta illeggibile o collegamento rotto, proprietario della cartella e non del file, uid e non gid,
testi dei rifiuti): chiusi con 5 test nuovi in `console_linux_test.go` e uccisi. Finale **144 uccisi, 8
sopravvissuti**, equivalenti o difensivi (lettura del giornale prima del lucchetto salvo una corsa, errori che portano
comunque al segnaposto, `Lstat` contro `Stat` non distinguibile senza root). Nessun difetto del codice.

## Banco
Giro intero verde **al primo giro** (istanza `grgo-sconsa`, 32 minuti, memoria disponibile minima 29,5 GB): HTTP 133
scenari, 0 inattese, 0 errori; browser 62 scenari, 0 inattese, 0 errori; nota 8 assente. Dopo il banco sono cambiati
solo test e documenti: impronte dei file non di test `db3ab874…` (diff) e `b09499f7…` (file nuovi) uguali prima e dopo
le mutazioni.

## Check
`scripts/check` rilanciato dal capo-slice con `GESTRIP_BANCO_ESITO` dopo le mutazioni: uscita 0, copertura 353 voci,
chiuse 298, rosse 0, parziali 23, aperte 21, fuori v1 11.

## In lista
- **T5.4 (D-227):** installer e tecnico mai da root, compreso `primo-titolare`; nome dell'utente del servizio da
  decidere (oggi il messaggio mostra il proprietario della cartella dei dati o il segnaposto).
- **T5.4 (coordinatore, 21/12), insieme alla voce 50:** il proprietario vero della cartella dei dati nel messaggio di
  root lo mostrano solo i comandi della console; restore, import, aggiorna, torna-indietro e giornale risolvi danno
  ancora il segnaposto: stesso messaggio anche per loro. esporta-dettati non mette `-db` nel comando suggerito (regola
  «nessun percorso su stderr»), voluto.
- **Voce 50** (manuale) e **voce 51** (`-db` attraverso un collegamento simbolico).
- Ragionato, non provato: l'effetto con `serve` acceso davvero (WAL e `busy_timeout`) e le riprove della pulizia
  quando il lucchetto lo tiene un comando lungo (217).

## Misure dei sottoagenti
- Bozza del perimetro (Opus): ~125k token, ~3 minuti.
- Implementatore (Opus): primo giro ~150k token, ~40 minuti. LSP: `findReferences` su `rifiutaRoot` (7 chiamate);
  su `guardiaConsole` indice non aggiornato, si è usato grep.
- Correzioni (Opus): ~60k token, ~25 minuti.
- Revisore (Opus): ~130k token, ~3 minuti.
- Mutazioni (Opus): ~60k token, ~55 minuti (152 mutanti, poi 5 test nuovi).
- Banco: 1 giro intero, verde.
