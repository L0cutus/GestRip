# 286 — Torna-indietro interrotto da un segnale, con il comando già morto

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-288, voce 84. **Rischio:** alto per dove tocca, piccolo per quanto.
- **Modello:** Opus (la sessione). LSP non usato.
- **Revisione:** il coordinatore ha letto e approvato il diff. Codex, un giro: «si unisce», nessuna ALTA. Due MEDIA e una BASSA c'erano già prima e non sono regressioni: il limite della 276,
  aggiunto qui sotto, e le voci nuove 90 e 91. Una BASSA corretta: le prove dipendevano da un margine di tempo, adesso aspettano l'annullamento del contesto.

## Cosa cambia
Durante un torna-indietro, mentre l'aiutante controlla la versione di prima, può arrivare un segnale senza che il PC si stia spegnendo. Se `gestrip torna-indietro` (o `gestrip notte`) era già morto,
l'aiutante scriveva «fallito», nessuno chiudeva il giornale e il negozio restava fermo anche dopo un riavvio. Adesso, se la fermata riesce e il comando è di sicuro morto, resta «ritorno-in-corso»,
il servizio si riaccende e la ripresa finisce il torna-indietro. Negli altri casi «fallito», come prima. La scelta è quella del ritorno automatico della 283, in una funzione sola per i due giri.

La ripresa non è cambiata. Il lucchetto di `serve` (285) è libero prima dell'avvio.

## Per il manuale
Niente di nuovo da scrivere: in quel caso raro GestRip finisce da solo, come già dopo un blackout.

## Limiti
- La ripresa si chiede una volta per accensione del PC, come nella 283.
- La ripresa la chiede la versione di prima: se è di prima della 276 non lo sa fare, e il negozio resta fermo come adesso. È il limite già scritto nella 276.
- Un file in più accanto alla copia del database fa rifiutare la ripresa (voce 90, c'era già).
- Se poi la versione di prima non risponde la ripresa scrive «fallito» (voce 88).
- Un segnale durante il rientro lascia ancora fermo il negozio: riprodotto con una sonda, voce 89 nuova.

## Prove
- Difetto riprodotto prima del codice: la prova arrivava a «fallito». Adesso va fino in fondo: «ritorno-in-corso», servizio riacceso, ripresa, «ritornato».
- Con un comando vivo vero, con uno di cui non si sa e con la fermata non riuscita resta «fallito».
- **Mutazioni:** 9 uccise su 10. Quella viva è equivalente: senza segnale, in quel punto, la fermata è già fallita e la funzione rinuncia lo stesso.
- **`scripts/check`** su `04c2a21`: 0 in 571 s, con l'esito del banco della 285. **CI di prova** sullo stesso commit: verde (52691177505). Dopo ci sono solo documenti.
- **Banco:** non fatto, deciso dal coordinatore: il diff sta in `internal/scambio` e nei documenti.
