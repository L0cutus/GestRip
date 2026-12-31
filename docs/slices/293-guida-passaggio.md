# Slice 293: guida del passaggio e del ritorno, e voci aperte della copertura (OPS-29, D-297)

Solo documenti, segni di copertura, quattro prove nuove e il limite di tempo delle suite. Nessuna modifica al programma, niente banco.

**La guida.** `docs/guida-passaggio.md`, pubblica e generica: prima, finestra, controlli, canali, ritorno, dopo, e i campi da riempire. In cima dice che da GestRip allo standalone
non si esporta niente. I tempi del ritorno (7 e 30 giorni) e chi decide sono proposte **da confermare**. `docs/guida-import.md` ora dice, come il programma, di non cancellare i resti
di un import interrotto. Nessun comando della guida è stato provato dal vivo: è tutto confrontato con il codice.

**Che cosa ferma ancora un passaggio vero**
- La chiavetta: `gestrip.service` non può scriverci (slice 230). La guida si ferma lì apposta, al passo 1.3.
- La decifratura del database dello standalone: serve una persona esperta. Nessuno strumento nel programma (D-301, voce 103 chiusa).

**La copertura.** OPS-29 resta aperta fino al passaggio vero: una guida non è una prova.

**Il limite di tempo.** `go test` si ferma dopo 10 minuti per pacchetto, e `internal/web` è arrivato a 572 s: ora sono 30 minuti, in `scripts/check` e nella CI. È un commit a parte.

**Registro.** La voce 55 è chiusa come gruppo (D-296); le rinomine a metà sono la 102.

**Revisione.** Guida: due giri di un revisore indipendente. Primo: 6 rilievi alti, 9 medi, 4 bassi. Secondo: nessun alto, 6 medi e 6 bassi, corretti e non riletti da lui. Segni: un giro,
nessun segno falso, due medi (OPS-21, OPS-15) e altri bassi.

**Copertura**, su 353 voci: chiuse da 301 a 313, parziali da 26 a 23, aperte da 15 a 6, rosse 0, fuori dalla v1 11.
- Chiuse: CLI-03, CLI-22, CLI-26, ADM-11, RIP-H-46, OPS-05, OPS-15, OPS-22; e OPS-20, OPS-21 (prova vera della 217), ADM-23, CLI-54 (testo della 176), che erano parziali.
- OPS-15 ha una differenza dallo standalone, accettata (D-300): fermato a mano, GestRip riparte alla riaccensione del PC. Chi lo vuole fermo usa `systemctl disable`.
- Da aperta a parziale: **OPS-25**, perché mancano la 229, `TasksMax` e `CapabilityBoundingSet`. La riga di registro per richiesta resta: non ha percorso, token né indirizzo (D-300). OPS-23 aspetta solo la chiave di firma vera.
- Aperte: OPS-14 (posa guidata in pausa), OPS-24 (sostituita dall'insieme di test e CI: nessuna prova singola la dimostra), OPS-26 e OPS-29 (passaggio vero), EME-12 ed EME-13 (184).
- Prove nuove: `TestStimaSuiDueLink`, `TestLinkRinatoUnaVoltaSola`, `TestFsyncDelGiornale`, `TestEsportaDettatiSenzaToken`. Mutazioni: 35 su 35 uccise.
- Senza prova: token nei PDF (CLI-22), fsync dello storico scritto da `Risolvi` (OPS-22).

**Esito:** `scripts/check` 0 sull'albero intero (565 s), con l'esito del banco della 291.

**Per il manuale:** niente di visibile nel programma. Il capitolo 11 dice di creare la chiave dei backup all'installazione, ma il comando vuole il database già presente: da correggere a parte.
