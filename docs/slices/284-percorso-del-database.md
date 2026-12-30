# 284 — `-db` assoluto e ripulito una volta sola

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-286, parte della voce 86. **Rischio:** medio: poche righe, ma toccano `serve`.
- **Modello:** Opus (la sessione). LSP non usato.

## Cosa cambia
- La cartella da cui i comandi prendono giornale, lucchetti e segreti è sempre quella del file che aprono. Prima veniva dal percorso scritto, che `db.Apri` poi ripuliva.
- **Due casi chiusi in `serve` lanciato a mano:** «gestrip.db/.» con il database che manca ne creava uno vuoto accanto a un giornale fermo; un relativo con «..», da una cartella raggiunta con un collegamento,
  apriva un database e leggeva il giornale di un'altra cartella.
- **Un `-db` vuoto o che è una cartella** è un uso sbagliato (uscita 2), con il motivo. Riguarda anche `gestrip giornale`: con «cartella» rispondeva «niente in sospeso» guardando la cartella sopra.
- `gestrip.service`, la demo e i comandi di `deploy/README.md` usano già il percorso intero del file: per loro non cambia niente.

## Per il manuale
Capitoli 14 e 15: con `-db` si indica il file, non la cartella.

## Limiti
- «link/../gestrip.db»: i «..» dopo un collegamento si tolgono dal testo, quindi può essere un file diverso da quello che mostra `ls`. Giornale e database restano nella stessa cartella.
- Il resto della voce 86 (la guardia prima del controllo che il file ci sia) resta in lista.

## Prove
- Rosse prima del codice: i due casi di `serve` e la tabella dei comandi, lanciando il programma vero. **Mutazioni:** 4 su 4.
