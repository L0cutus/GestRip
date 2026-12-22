# 223 — Pulizia della T5.3: voci 49–52 e giornale risolto a mano (T5.3, D-230)

- **Via:** via del 22/12/2026 dell'Orchestratore (00:37, tetto 5, solo Opus), passato dal coordinatore; 2ª slice del
  giro. Perimetro mandato al coordinatore prima del codice e approvato come **D-230**.
- **Decisioni (D-230):** punti 1, 2, 4, 5 come proposti (manuale online: sì del coordinatore); punto 3 solo con il
  ripiego semplice (Lstat prima e dopo i conteggi), niente `/proc/self/fd` con `immutable=1`. Dubbi
  dell'implementatore decisi dal coordinatore: controllo WAL anche in `controllaCopiaDiPrima` (anteprima ed esecuzione
  dicono lo stesso; fatto prima del banco); una copia che non comincia come SQLite non è giudicata dal controllo WAL;
  `giornale stato` con `-db` collegamento si rifiuta; testo «Risolta a mano dal tecnico il … (era: …)».
- **Voci:** nessuna voce dell'inventario si chiude; chiuse le voci 49, 50, 51, 52 di `docs/domande-aperte.md`.
- **Modelli:** tutto Opus. Implementazione (due giri), revisione e mutazioni sono sottoagenti; check e banco li ha
  rilanciati il capo-slice.

## Cosa cambia
- **Voce 49 — copia di prima in WAL.** `scambio.IntestazioneInWAL` (byte 18 o 19 dell'intestazione SQLite = 2) usata
  da `controllaCopiaIn` dell'aiutante (ritorno della 212, torna-indietro della 214) e da `controllaCopiaDiPrima`
  (anteprima della console, `torna-indietro -conferma`, pagina della 215a). Lettura di 20 byte senza seguire
  collegamenti e senza bloccarsi, sullo stesso file visto da Lstat. La copia fatta dal binario vecchio
  (`db.CopiaPerIlRitorno`, journal DELETE) passa; una copia aperta e chiusa da `serve` (resta in WAL) si rifiuta prima
  di scrivere la richiesta, con «il ritorno si fa a mano con il tecnico. Non ho toccato niente».
- **Voce 51 — `-db` collegamento.** `dbNonCollegamento` (Lstat dell'ultimo elemento; un `-db` che non c'è passa come
  oggi; un collegamento nelle cartelle sopra no) nella guardia comune della console (dopo root, prima del lucchetto:
  reset-link, primo-titolare, invito, esporta-dettati, backup, backup-remoto, prova-backup, chiave-backup, chiave-sftp,
  verifica-backup), in conferma-ripristino e in `giornale stato`/`risolvi` (in `risolvi` root prima). `serve` non
  cambia: `db.Apri` rifiuta già un collegamento (OPS-12). restore, import, aggiorna, notte e torna-indietro usano
  percorsi fissi.
- **Voce 52 — copia cambiata durante i conteggi (215a).** Lstat prima e dopo i conteggi (inode, dimensione, mtime);
  se diversi, o se la copia non è un file normale, niente numeri e «copia cambiata durante la lettura»; il confronto si
  fa anche quando i conteggi falliscono. Apertura invariata (`mode=ro&immutable=1`).
- **Giornale risolto a mano.** La pagina Aggiornamenti dice «Risolta a mano dal tecnico il <data> alle <ora> (era:
  <operazione>)», con l'operazione presa dallo storico (`giornale.LeggiStorico`) solo se si legge; mai la nota del
  tecnico.
- **Voce 50 — manuale** cap. 11 e 14: l'utente del servizio senza nome fisso; i comandi della console si rifiutano da
  root, con il giornale fermo o con un'altra operazione in corso (D-227); `-db` non può essere un collegamento. Nessun
  capitolo parla ancora della pagina Aggiornamenti: «Aggiorna stanotte» resta alla 218.

## File toccati
- Codice: `cmd/gestrip/aggiornamenti_pagina.go`, `cmd/gestrip/conferma_ripristino.go`, `cmd/gestrip/giornale.go`,
  `cmd/gestrip/guardia_console.go`, `cmd/gestrip/torna_indietro.go`, `cmd/gestrip/torna_indietro_pagina.go`,
  `internal/giornale/giornale.go`, `internal/scambio/scambio.go`, `internal/scambio/ritorno_linux.go`,
  `internal/tornaindietro/anteprima.go`, `internal/tornaindietro/perdite.go`, `internal/web/aggiornamenti_pagina.go`,
  `internal/web/torna_indietro.go`, `internal/web/pagine/torna_indietro.html`.
- Test: `cmd/gestrip/aggiornamenti_pagina_bordi_linux_test.go`, `cmd/gestrip/db_collegamento_linux_test.go` (nuovo),
  `cmd/gestrip/torna_indietro_wal_linux_test.go` (nuovo),
  `cmd/gestrip/torna_indietro_wal_bordi_linux_test.go` (nuovo), `internal/giornale/storico_test.go`,
  `internal/scambio/copia_wal_linux_test.go` (nuovo), `internal/tornaindietro/perdite_test.go`,
  `internal/web/aggiornamenti_pagina_test.go`, `internal/web/torna_indietro_test.go`.
- Documenti: `docs/SVILUPPO.md`, `docs/domande-aperte.md`, `docs/manuale/11-backup-e-ripristino.md`,
  `docs/manuale/14-amministrazione.md`, `docs/slices/223-pulizia-T5.3.md`.

## Per il manuale
I comandi della console per backup, chiavi, inviti, link e dettati si lanciano con l'utente del servizio, mai da root:
da root, con un'altra operazione in corso o con il giornale fermo non fanno niente e dicono perché. L'opzione `-db`
deve indicare il file vero del database: con un collegamento simbolico il comando si rifiuta. Nella pagina «Torna alla
versione di prima», se la copia di prima cambia mentre si contano i dati, i numeri non compaiono e la pagina invita a
riprovare; se la copia è stata riaperta da GestRip, la pagina dice che il ritorno si fa con il tecnico. Nella pagina
Aggiornamenti un giornale sbloccato dal tecnico dice «Risolta a mano dal tecnico il …» con data e ora.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA; nessun falso rifiuto (la copia vera è in journal DELETE dalla 212). MEDIA corrette: test del
collegamento fra `ErrCopiaCambiata` e il messaggio della pagina (aggancio `contaPerdite` in cmd); primo Lstat che non
controllava il file normale. BASSE corrette: confronto anche con i conteggi falliti; ordine root/`-db` in `giornale
risolvi`; controllo WAL dell'anteprima (dubbio 1); test dei bordi dell'intestazione; limite del confronto per
dimensione e mtime scritto in SVILUPPO (una scrittura sul posto che lascia uguali dimensione e mtime non si vede).
Non cambiato: il testo «(era: …)», approvato dal coordinatore.

## Mutazioni
Sottoagente Opus, dopo il banco, 36 prove (2 rifatte perché non compilavano): **27 uccise**, 9 sopravvissute. Codice
tornato identico (diff e file nuovi confrontati).
- Coperte con test nuovi dopo il banco (solo test): SameFile e Size del confronto della 215a (ora di modifica rimessa
  com'era, così ogni confronto si prova da solo); `O_NOFOLLOW` in `copiaNonInWAL` e in `copiaDiPrimaNonInWAL`;
  `SameFile` in `copiaDiPrimaNonInWAL`. Aggiunto anche un caso con uno storico che ha insieme risoluzione e operazione
  (guardia per il futuro).
- Accettate: `S_IFREG` in `copiaNonInWAL` (una FIFO o una cartella fanno comunque fallire la lettura); `errL != nil` in
  perdite.go, `filepath.Base` nel nome dello storico e `prima.Risolta == nil` nella pagina Aggiornamenti (mutanti
  equivalenti: la lettura del giornale rifiuta già una registrazione con risoluzione e operazione insieme).

## Banco
Istanza `s223a`, giro intero sul codice finale (con il controllo WAL dell'anteprima e le correzioni della revisione),
**verde al primo giro**: browser 62 scenari, 124 viste, 0 inattese, 0 errori; HTTP verde. Minimo di memoria libera
74 GiB, durata 32 minuti. Nessuno scenario nuovo.

## Check
`scripts/check` con l'esito del banco: verde; copertura 299 chiuse su 353, 0 rosse.

## In lista
- Il confronto di inode, dimensione e mtime della 215a non vede una scrittura sul posto con dimensione e mtime uguali
  (limite accettato del ripiego, D-230).
- Una copia che non comincia come SQLite non è giudicata dal controllo WAL (la fermano gli altri controlli e
  l'apertura).
