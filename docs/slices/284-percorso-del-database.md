# 284 — `-db` assoluto e ripulito una volta sola

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-286, parte della voce 86. **Rischio:** medio: poche righe, ma toccano `serve`.
- **Modello:** Opus (la sessione). LSP non usato.
- **Revisione:** Codex, un giro: nessuna ALTA. Due MEDIA nate dalla slice, corrette: `esporta-dettati` avrebbe scritto il percorso intero del database in un errore; `restore` e `serve` con lo stesso relativo
  potevano scegliere cartelle diverse. Due BASSE corrette (motivo del rifiuto in `giornale`, tempi fissi nelle prove).

## Cosa cambia
- La cartella da cui i comandi prendono giornale, lucchetti e segreti è sempre quella del file che aprono. Prima veniva dal percorso scritto, che `db.Apri` poi ripuliva.
- **Due casi chiusi in `serve` lanciato a mano:** «gestrip.db/.» con il database che manca ne creava uno vuoto accanto a un giornale fermo; un relativo con «..», da una cartella raggiunta con un collegamento,
  apriva un database e leggeva il giornale di un'altra cartella.
- **Un `-db` vuoto o che è una cartella** è un uso sbagliato (uscita 2), con il motivo. Riguarda anche `gestrip giornale`: con «cartella» rispondeva «niente in sospeso» guardando la cartella sopra.
- **`restore` e `import`** con un percorso relativo scelgono la stessa cartella di `serve` lanciato dallo stesso posto.
- **`esporta-dettati`** continua a non scrivere percorsi negli errori, anche adesso che quello del database è sempre intero.
- `gestrip.service`, la demo e i comandi di `deploy/README.md` usano già il percorso intero del file: per loro non cambia niente.

## Per il manuale
Capitoli 14 e 15: con `-db` si indica il file, non la cartella.

## Limiti
- «link/../gestrip.db»: i «..» dopo un collegamento si tolgono dal testo, quindi può essere un file diverso da quello che mostra `ls`. Giornale e database restano nella stessa cartella.
- In `import` la barra finale si toglie: «-media cartella/» con cartella che è un collegamento prima passava, ora è rifiutata («un link non vale»). Più severo e accettato; dedotto leggendo, non provato.
- Il resto della voce 86 (la guardia prima del controllo che il file ci sia) resta in lista.

## Prove
- Rosse prima del codice: i due casi di `serve` e la tabella dei comandi, lanciando il programma vero. Per le correzioni della revisione il rosso non è stato visto prima del codice:
  solo dopo, con le mutazioni. **Mutazioni:** 10 su 10.
- **Primo `scripts/check` rosso** per una prova che la slice non tocca, `TestRotazioneRemotaDiPrimaConUnDubbio/dura_troppo` (`internal/backup`, limite di 20 ms): sotto carico il tempo scade in un altro punto e
  l'avviso è diverso. Da sola passa 8 volte su 8. Non corretta qui: segnalata al coordinatore.
- **Secondo `scripts/check`** su `efb8a31`: 0 in 592 s, con l'esito del banco della 283. **CI di prova** sullo stesso commit: verde (52670965812).
- **Banco** unico per 284 e 285, verde su `0ddf6c5`: 133 scenari HTTP (1775 passi) e 62 nel browser (124 viste), inattese 0. 1936 secondi contro i 1940 della 283; memoria disponibile mai sotto 70 GB.
  Esito uguale a quello della 283 tranne gli orari; impronta di `esito.json`: `812e52c8d6dd`.
