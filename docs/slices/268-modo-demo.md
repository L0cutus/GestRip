# 268 — Il modo demo

- **Via:** C-127 (Stefano, 28/12/2026). **Decisione:** D-263, seconda di tre slice (267 negozio finto, 270 file del server).
- **Banco** (29/12/2026, `s268`, modo demo spento): verde, 133 scenari HTTP e 62 nel browser, 0 differenze inattese, 0 errori, 32 minuti; differenze attese nello
  stesso numero della 269.
- **Modello:** implementatore Opus.

## Cosa cambia
- **Accensione doppia.** `demo = si` in `apparecchio.conf` e il segno della 267 nel database. Con una sola `serve` non parte e dice quale manca, leggendo solo
  l'intestazione del file; un segno rimasto nel `-wal` lo trova un secondo controllo, prima delle migrazioni.
- **Spenti per tutti, titolare compreso:** email, Telegram (invio e lettura), pianificatore, backup, copia remota, aggiornamenti e ritorno, negli stessi punti
  della copia isolata; in più stampanti, AI, trascrizione e sidecar. La faccia pubblica resta aperta.
- **Rotte.** Tre elenchi in `internal/web/demo.go`: ogni POST, i GET che scrivono, i GET senza effetti. Una rotta che non c'è è chiusa, GET compresi. Le
  chiuse danno 403 con una frase, prima di corpo, sessione e database, anche a un indirizzo bloccato dal limite della faccia pubblica (e con il suo
  `noindex`). Aperte: buste, consegne, avvisi alle oreficerie, vendite fino all'emissione, cestino delle buste, risposta e messaggi del cliente.
- **GET che scrivono,** trovati contando le modifiche al database: quasi tutti aggiungono solo la visita al registro delle azioni. Chiusi `/labels.pdf`
  (consuma i numeri delle etichette) e `/r/{token}/telegram` (crea un gettone per il bot).
- **WhatsApp senza numero e nessun `tel:`,** anche con un numero scritto da un visitatore. La convalida non cambia.
- **Accessi.** Le sessioni dello stesso dipendente convivevano già. Oltre il freno, solo in demo, entra la password giusta del dipendente; chi sbaglia e il
  titolare restano fermi al 429. Solo in demo le password verificate insieme sono al più quattro (due sotto il freno, due oltre), con dieci richieste in
  attesa per coda: la successiva è subito un 429 e non conta come errore. Un accesso annullato dal browser rende i suoi posti; a demo spenta le prenotazioni
  restano occupate, come sempre.
- **Busta nuova.** La domanda «busta senza foto» si salta: in demo le foto non si caricano.
- **Fascia** in cima a ogni pagina, senza pulsante per chiuderla, e `/privacy` apposta.

## Chiuse per prudenza
Registro di emergenza (lo chiude solo il titolare: il primo visitatore lascerebbe il banner a tutti), anagrafiche (sono sotto `/settings`), azioni del
solo titolare, azzeramento delle etichette, iscrizioni a email e Telegram, vecchi indirizzi `/stato`.

## Insieme a questa slice
- **Seguito della 269:** la ripresa dopo un blackout vale solo per `/var/lib/gestrip/gestrip.db` (percorso ripulito una volta sola), non per un altro file della
  stessa cartella, e mai con `demo = si`: un negozio finto non tocca il giornale né l'aiutante del negozio.
- **Messaggio di GestRip fermo:** con un aggiornamento o un torna-indietro interrotto sul database della macchina dice di aspettare un paio di minuti; in ogni altro
  caso resta «Spegnere e riaccendere non serve». Una prova lega ogni caso alla sua frase.

## Limiti
- Con `demo = si`, `-db` rimasto su quello del negozio e un aggiornamento interrotto, il messaggio invita ad aspettare anche se lì la ripresa è spenta.
- **Da chiudere nella 270, prima di qualunque apertura:** sessioni e registro delle azioni crescono senza quota (ogni visita aggiunge righe).
- **Da completare prima di aprire:** il contatto nella `/privacy` e le «due ore» dei testi, vere solo con la 270.
- Demo giusta ma segno rimasto solo nel `-wal`: rifiutata, il segno deve stare nel file. `negoziofinto` chiude il database prima di dargli il suo nome, e
  una prova controlla che il segno sia nel file e che il `-wal` non ci sia. Nel caso opposto il database si apre e si chiude: non si migra, ma il
  `-wal` passa nel file.
- Senza fascia: i redirect (hanno un corpo HTML di una riga), le frasi d'errore senza pagina (404, 500), i PDF e le immagini.
- `demo.css` è servito anche a demo spenta: nessuna pagina lo richiama.
- Restano attività locali: la pulizia dei file temporanei dei backup, le miniature con i loro processi, la conservazione del registro delle azioni e dei
  media. Nessuna parla con l'esterno.
- «Apri WhatsApp» resta anche se poi chiede il contatto. I controlli delle foto sono nascosti con il CSS: il
  rifiuto vero è il 403.
- Con le code delle password piene anche chi ha la password giusta riceve il 429 e deve riprovare.
- I comandi della console (`backup`, `aggiorna`…) non guardano il modo demo.

## Prove
`internal/web/demo_test.go` lavora sul negozio finto vero con un numero in ogni posto che tiene un telefono: tutte le rotte contro un elenco scritto nella
prova, ogni POST permessa con la sessione e su righe vere, una vendita dalla bozza al PDF, tutte le pagine delle due facce, i PDF nel testo e nei QR
decodificati, WhatsApp, freno e tetto delle verifiche, accessi insieme, cestino, privacy, demo spenta. `cmd/gestrip/demo_linux_test.go`: accensione, segno nel
`-wal`, SMTP e Bot API finti con tutto configurato e acceso (zero richieste, righe ancora in coda) e la stessa configurazione fuori dalla demo, dove i finti
ricevono invio, lettura e connessione.

Mutazioni: 61. Cadute tutte tranne cinque equivalenti (chiavetta e controllo degli aggiornamenti sono spenti da due blocchi ciascuno: tolto uno basta l'altro; il
backup notturno da solo esce subito senza chiavetta). Tre erano sopravvissute per un buco delle prove (riquadri email e Telegram del cliente, controllo degli
aggiornamenti) e ora cadono.

Guardata in Chrome il 29/12/2026, 390 e 1366 pixel: la fascia sta in cima anche scorrendo, non copre niente e la pagina non scorre di lato.

## Testi in bozza
**Approvati il 29/12/2026 (D-272) e completati con la 275:** il contatto è il gruppo Telegram. Allora erano da approvare, tutti in `internal/web/demo_testi.go`: la fascia (`testoFasciaDemo`), la pagina `/privacy` (`testoPrivacyDemo`, con il contatto ancora da
decidere) e la frase del rifiuto (`msgSpentoInDemo`).
