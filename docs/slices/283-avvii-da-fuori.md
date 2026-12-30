# 283 — Avvii e comandi da fuori durante un aggiornamento

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-285. **Voci chiuse:** 72, 74, 75, 76. **Rischio:** alto (aggiornamento, ritorno, ripresa).
- **Modello:** Opus (la sessione), con un sottoagente per il codice delle due parti (43 minuti, circa 353.000 token). LSP non usato.
- **Revisione:** codice letto dal coordinatore. Codex, tre giri. I primi due «non si unisce»: difetti della slice corretti. Anche il terzo dice «non si unisce», per due difetti di `serve` lanciato a mano
  che erano già in main: messi in lista (voce 86) per decisione del coordinatore.

## Cosa cambia
- **Durante il cambio di versione non parte nessuno (72).** L'aiutante scrive «cambio-in-corso» prima di toccare `current` e «prova-in-corso» solo quando il cambio è sicuro sul disco: da lì parte solo la
  versione nuova. Anche la ripresa dopo un blackout riscrive «cambio-in-corso» mentre decide.
- **`serve` parte solo se è la versione in uso (74)**, sui dati della macchina, anche a giornale chiuso. In un ritorno interrotto da un segnale il servizio si ferma prima di scrivere «fallito»; se il comando
  non aspetta più, il ritorno resta da riprendere e GestRip lo finisce da solo.
- **`conferma-ripristino` e la copia per il ritorno (75)** non toccano più il database mentre l'aiutante lo sposta.
- **`giornale risolvi` (76)** rifiuta se l'aiutante sta lavorando, qualunque sia il modo in cui è scritto `-db`.
- **Pagina «Aggiornamenti»:** «… in corso» solo se il giornale ha ancora quell'operazione aperta; altrimenti «interrotto prima della fine».

## Per il manuale
Capitoli 11 e 15 aggiornati: rifiuti di `conferma-ripristino` e `risolvi`, versione diversa da quella in uso, mai un secondo `gestrip serve` a mano sui dati del negozio.

## Che cosa copre e che cosa no
- Copre gli avvii con `systemctl` e quelli a mano che arrivano ai controlli dopo il cambio. **Non copre** un `serve` a mano, fuori dal servizio, che i controlli li ha già passati (voce 87).
- **Primo aggiornamento da una versione di prima della 283:** l'aiutante che lavora è ancora quello vecchio e non scrive i due esiti. Per quel passaggio la finestra della 72 resta.
- **Torna-indietro dopo un'interruzione risolta a mano:** se lo stato è rimasto a «cambio-in-corso» o «prova-in-corso», il torna-indietro si rifiuta e dice perché.
- **Ripresa chiesta una volta per accensione:** dopo un secondo segnale si resta fermi fino al riavvio del PC.
- **Comando che muore fra la domanda «aspetta ancora?» e la scrittura di «fallito»:** resta «fallito», e serve il tecnico.
- **Due guasti insieme** (segnale durante il controllo della versione di prima e fsync della cartella di stato caduto): il servizio resta spento con il giornale chiuso. Basta avviarlo a mano.
- **«prova-in-corso» che non si scrive** per un errore di disco: il tentativo è già contato, anche se la nuova non è partita.

## Prove
- Le quattro voci riprodotte prima del codice: 7 prove rosse su 7. Rosse prima anche le correzioni delle revisioni, tranne il collegamento di cartella: lì il rosso si è visto togliendo la correzione.
- **Mutazioni:** parte A 15 su 15; parte B 30 su 31 (la viva, `!torna` in `quadroIntatto`, è equivalente); prime correzioni 19 su 20 (la viva era un controllo superfluo, tolto).
- Blackout a ogni passo della ripresa, rifatto con la scrittura in più.
- **`scripts/check`** 0 in 571 secondi su `dc5922e`.
- **CI di prova** verde su `dc5922e` (52656622105), con le cinque prove di systemd eseguite. La nuova avviata durante «cambio-in-corso» si ferma da sola; una richiesta di ripresa scritta mentre l'aiutante lavora
  viene raccolta quando ha finito. Quella richiesta la scrive la prova, durante una ripresa: non `serve` dopo un segnale vero.
- **Banco** verde su `dc5922e`: 133 scenari HTTP (1775 passi) e 62 nel browser (124 viste), inattese 0. 1940 secondi contro i 1930 della 282; memoria disponibile mai sotto 70 GB.
