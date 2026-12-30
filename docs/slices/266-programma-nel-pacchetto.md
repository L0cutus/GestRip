# Slice 266: il pacchetto senza il programma che legge i dettati (D-262, D-294)

**Problema.** Un pacchetto con il programma dell'estrazione (`llama-server`) non eseguibile passava tutti i controlli: `serve` lo rifiutava solo dopo lo
scambio, e GestRip tornava indietro da solo dopo un minuto e mezzo di fermo. Se il programma mancava del tutto non se ne accorgeva nessuno: GestRip partiva, senza estrazione dai
dettati. Riprodotto il 30/12 con verifica, `aggiorna`, installazione e scambio veri. Oggi in negozio non può capitare, perché il catalogo dei modelli è vuoto.

**Che cosa cambia**
- `gestrip aggiorna` (`programmaNelPacchetto`): se la configurazione prende quel programma da `current/`, il manifest deve averlo ed eseguibile, anche se oggi
  manca già. Il rifiuto arriva prima di chiavetta, lucchetti, backup e richiesta. Di notte la prenotazione decade.
- Nessun controllo se l'estrazione non è configurata, se il programma sta altrove o se nel percorso c'è un «..»: un pacchetto buono non va mai rifiutato.
- `tools/pacchetto crea` rifiuta, prima della password, un pacchetto senza `bin/gestrip`, con `bin/gestrip` non eseguibile o con un `llama-server` non eseguibile.
- Di notte «Non ho toccato niente» usciva due volte per ogni pacchetto rifiutato. Ora sta una volta nel messaggio e non più nel motivo in pagina.

**Limiti accettati (D-294)**
- Un pacchetto difettoso scaricato da internet risulta «pronto» in pagina e viene rifiutato la notte.
- Un percorso scritto come `releases/<versione>/…`, o un collegamento esterno che porta dentro `current/`, non si controlla.
- Il controllo sta nella versione che aggiorna: vale dal pacchetto dopo quello che contiene la 266. `posa.sh` non lo fa.
- Un percorso configurato con una barra finale (`current/llama-server/`) e il programma che oggi manca passano il controllo se il pacchetto è buono; `serve`
  nuovo poi non parte e GestRip torna indietro da solo. È un errore della configurazione, non del pacchetto. Se il programma c'è, `aggiorna` si ferma già oggi. Solo letto.
- Per togliere `llama-server` da un pacchetto futuro va prima cambiata la riga su ogni PC. Il controllo sulla copia installata è un'altra cosa, e resta della 231.

**Per il manuale.** Cap. 15, «Decaduta»: se il motivo dice che il pacchetto è difettoso, prenotare di nuovo la stessa versione non serve. La frase del rifiuto è approvata da Stefano (30/12/2026, D-294):
«il pacchetto 1.5.0 è difettoso: il programma che legge i dettati manca o non si può avviare. Chiedi un pacchetto nuovo a chi ti aiuta con GestRip».

**Revisione:** Codex, due giri in sola lettura. Primo: 6 rilievi (2 medi, 4 bassi), 5 corretti, uno medio in lista (voce 99). Secondo: 3 (1 medio, 2 bassi), i due bassi sui
documenti corretti; il medio è il limite della barra finale, qui sopra: per Codex bastava a non unire, il coordinatore l'ha accettato. Niente terzo giro.

**Prove:** `programma_nel_pacchetto_linux_test.go` (12 rifiuti, 13 pacchetti buoni, i bordi del percorso, la notte), `TestCreaProgrammiEseguibili`, `TestNotteDecade`. Mutazioni 20 su 20 uccise.
Nuovo caso in `TestComandoMortoConSystemdVero`, solo CI: versione guasta con il comando vivo, ritorno per intero, un giro solo, database di quell'aggiornamento al suo posto.
`scripts/check` 0 su `11d49f4` (559 s). **CI di prova** verde sullo stesso commit (52838684724): il ritorno per intero è finito in 116 secondi, il comando esce con 1 e dice che
GestRip è tornato alla versione di prima; tutta la prova con systemd vero dura 351 secondi, su un massimo di 10 minuti. Il coordinatore ha letto tutto il diff del codice.

**Banco:** non serve (D-294): nessuna pagina, query o rotta cambia.
