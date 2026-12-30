# Slice 292: il file di configurazione che manca (D-298, voce 64)

**Problema.** Un `/etc/gestrip/apparecchio.conf` che manca valeva come uno vuoto. GestRip partiva senza dirlo: niente backup notturno, inviti e link
senza indirizzo, e il testo dei dettati poteva andare all'AI esterna. Rilanciare `posa.sh` lo riscriveva con la sola riga del canale.

**Che cosa cambia**
- `apparecchio.Configurazione.Assente` distingue il file che manca da uno vuoto. `serve` senza `-senza-volume-cifrato` mostra la pagina di blocco, con
  un motivo nuovo, e non apre né crea il database. Riparte da solo quando il file ricompare.
- Prima viene il giornale: fermo ha la sua pagina, e un aggiornamento interrotto che l'aiutante ha già finito si chiude come sempre, con il suo
  controllo del database **in sola lettura**. È l'unico caso in cui senza il file il database si legge; l'avvio dopo mostra la pagina. Se l'aiutante sta aspettando proprio questa versione `serve` esce con un errore, come per il database
  rovinato, e l'aiutante torna indietro.
- Sviluppo, banco e demo passano `-senza-volume-cifrato` e possono non avere il file; la demo la ferma il segno del negozio finto, senza pagina. Anche `-config`
  vuoto resta permesso. Nessuna opzione nuova.
- `aggiorna` e `torna-indietro` si rifiutano prima di toccare qualcosa; `notte` rimanda e la prenotazione resta; `reset-link`, `invito` e `primo-titolare` dicono che
  manca il file invece di farne scrivere uno con una riga sola (`-url` vale ancora).
- `posa.sh`: con `current` presente e il file mancante si rifiuta.
- `deploy/README.md`: come rimettere il file, o riscriverlo riga per riga. Si prepara accanto e si mette al suo posto intero, perché GestRip riparte appena lo vede.

**Non cambia:** l'aiutante root (`canaleDa`: senza file vale stabile) e un file che c'è ma non si legge, che ferma l'avvio con un errore.

**In lista:** voci 100 e 101.

**Revisione:** Codex, due giri. Primo: 7 rilievi (1 alto, 4 medi, 2 bassi). Sei corretti; l'alto (la lettura del database nella chiusura di una ripresa) resta
com'era e ha una prova, e al secondo giro Codex lo dà per chiuso. Secondo: 2 rilievi sulla guida del tecnico (1 medio, 1 basso), corretti ma non riletti da Codex.

**Prove:** mutazioni 20 su 20 uccise. **Senza banco:** cambiano solo la pagina di blocco, l'avvio, i comandi e `posa.sh`, nessuna pagina normale e nessuna rotta.

Le frasi della pagina sono approvate da Stefano (D-298).
