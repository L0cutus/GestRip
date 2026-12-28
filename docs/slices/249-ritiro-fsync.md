# 249 — Un test vede se il ritiro non sincronizza più la cartella (solo test, resto della 243)

- **Via:** giro del 28/12/2026 (2ª slice). Perimetro approvato dal coordinatore prima del codice.
- **Voci dell'inventario:** nessuna cambia stato. **Codice di produzione:** nessuna riga. **Banco:** non serve.
- **Modello:** capo-slice su Opus, senza sottoagenti: un test solo. Nessun revisore separato.

## Cosa cambia
Quando una versione è ritirata la sua cartella cambia nome e la cartella dei download si sincronizza (`fsync`): senza, un blackout può
farla tornare installabile. Nessun test vedeva se si toglieva il solo `Sync`.

`TestRitiroSincronizzaLaCartella` rilancia sé stesso in un processo figlio dove ogni `fsync` fallisce, per un filtro seccomp che non chiede
permessi. Lì il ritiro deve riuscire lo stesso e lasciare un avviso, che c'è solo se il `Sync` è stato chiesto.
- **Non passa a vuoto:** prima di usarlo il figlio controlla che `fsync` dia errore. Il filtro tocca solo `fsync`, non `fdatasync` (controllato).
- **Solo nel figlio:** nel processo dei test il filtro non si installa.
- **Dove il filtro non è ammesso** il test si salta e dice perché.

## File toccati
`internal/aggiornamenti/ritiro_fsync_linux_test.go` (nuovo), questa ricevuta e la ripresa. In `.github/workflows/ci.yml` un passo in più, come quelli della
239 e della 241; voce 61.

## Prove e mutazioni
- Mutazioni sul programma: 5 valide, 4 uccise: `Sync` tolto (in due modi), `fsync` fallito che annulla il ritiro (viva dalla 243), avviso tolto.
- Provato anche il test stesso: filtro senza effetto o sulla chiamata sbagliata = rosso, filtro rifiutato = saltato con il messaggio.
- 20 ripetizioni con `-race` verdi.
- **In CI:** un passo suo lancia solo questo test e pretende la riga del PASS: un salto è rosso. Quindi CI verde vuol dire eseguito.

## Limiti
- Viva la mutazione che sposta il `Sync` prima della rinomina: il filtro non vede l'ordine.
- Un blackout vero non è provato.

## Per il manuale
Niente: nessun comportamento cambia.
