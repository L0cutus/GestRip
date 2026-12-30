# Slice 291: aggiornamento con il comando morto (D-293, voce 92)

**Problema.** Se `gestrip aggiorna`, `torna-indietro` o `notte` moriva dopo la partenza dell'aiutante, `serve` mostrava la pagina di blocco e l'aiutante
aspettava due volte 15 minuti, poi scriveva «fallito»: il negozio restava fermo finché non arrivava il tecnico.

**Che cosa cambia** (`internal/scambio/flusso.go`, `restaIlBlocco`)
- L'aiutante smette di aspettare solo se, in due sguardi interi di fila sullo stesso processo del servizio, valgono insieme: servizio attivo con `/healthz`
  a 503, comando morto di sicuro, lucchetto di `serve` libero e richiesta «riprendi» di quell'operazione già scritta. L'ultima è in più rispetto alla
  D-293, dalla revisione: un `serve` di prima della 285 (torna-indietro) non prende il lucchetto, e un suo 503 passeggero sembrerebbe la pagina. Ogni errore o dubbio, anche il file del lucchetto che manca, vale «si aspetta» come prima.
- Non scrive nessun esito: resta «prova-in-corso» o «ritorno-in-corso», esce con codice 1 e non tocca il servizio. La richiesta «riprendi» scritta dalla pagina è ancora
  lì: `gestrip-scambio.path` fa ripartire l'aiutante, e finisce la ripresa di prima (`finisciLaProva`, `finisciIlRitorno`).
- Vale per l'attesa della nuova, per quella della versione di prima nel ritorno e per quella del torna-indietro. **Non** per le riprese (una sola per
  accensione: smettere non lascerebbe nessuno a finire) né per il rientro (voce 89).
- Nessuna unità di systemd cambia. Tolto «provvisorie» da due commenti sulle frasi approvate con la C-153.

**Limiti accettati**
- Comando morto e versione nuova guasta insieme: «fallito», database intatto, serve il tecnico (D-280, D-293).
- Un SIGTERM all'aiutante (non lo spegnimento del PC) con il comando morto e la nuova in attesa scrive ancora «fallito», come prima: la finestra passa da
  15 minuti a pochi secondi. Voce 98, dopo il negozio.
- Torna-indietro a una versione di prima della 285, comando morto, due 503 passeggeri di quella versione **e** un secondo `serve` lanciato a mano, che scrive la
  richiesta: l'aiutante smette lo stesso. Nessun dato perso, il giornale resta da chiudere al riavvio. Chi parte dalla 291 non ha versioni di prima della 285.

**Per il manuale.** Niente di nuovo da vedere: se il comando di aggiornamento si interrompe, la pagina «GestRip è fermo» dura molto meno e GestRip riparte da solo.

**Revisione:** Codex, due giri. Primo 4 rilievi (1 alto, 2 medi, 1 basso): 3 corretti, il SIGTERM in lista. Secondo 2 (1 alto, 1 basso): il basso corretto, l'alto è il limite qui sopra.

**Prove:** `comando_morto_linux_test.go` (il comando muore prima del lucchetto di `serve`, durante la migrazione, sulla pagina di blocco, subito prima del «sì»; ogni dubbio;
riprese e rientro); mutazioni 23 su 24 uccise (l’altra è equivalente: con l’id vuoto nessuna richiesta corrisponde). Con systemd vero, in CI: `TestComandoMortoConSystemdVero`, comando ucciso con SIGKILL, nuova buona e nuova
guasta, due giri dell'aiutante e mai di più. Verde
nella CI di prova 52810518844, su `01c4f89`: nuova buona finita da sola in 19 secondi, nuova guasta «fallito» in 2 minuti. Che il secondo giro lo avvii la path è
dedotto: nella prova nessun altro può farlo. `scripts/check` 0 sullo stesso codice.
**Check sulla punta `2835040`** (stesso codice, più i documenti): il primo giro è uscito con 1, solo per `TestLavoratoreFotoCheLoStandaloneAccetta` (voce 32: 5,69 e 5,49 s di
CPU, tetto 5 s); da sola è passata tre volte su tre, al massimo con 2,4 s. Il secondo giro intero è uscito con 0.

**Banco** su `2835040`, uno solo con la 290: verde il 30/12, 1829 s, 195 scenari. HTTP 133 scenari, 1775 passi, 1851 attese, 0 inattese; browser 62 scenari, 124 viste, 109 attese, 0 inattese. Errori e non provati: 0.
Dopo il banco cambiano solo i documenti: `git diff 2835040 <commit pubblicato> -- . ':!docs'` è vuoto. Impronta SHA-256 di `git ls-tree -r` senza `docs/`, uguale
per i due e per `01c4f89`: `0dc0db3e1e97a2255aa0f2e7729c55989ddb18301ae323ced2241ddc57434206`.
