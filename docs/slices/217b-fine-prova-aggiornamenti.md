# 217b — Fine della prova vera degli aggiornamenti sulla VM di prova (T5.4): riuscita

- **Via:** sì di Stefano alla C-122 il 28/12/2026, solo sulla VM di prova e con dati inventati. Chiude anche il resto della 217a.
- **Quando:** 28/12/2026, VM accesa alle 21:01 e «stopped» alle 23:01.
- **Codice:** nessuna modifica. Pacchetti finti del commit `5694978`, ricetta e strumenti con le impronte approvate.
- **Modello:** il capo-slice, su Opus; nessun sottoagente.

## Atteso e ottenuto
Tutti i passi come attesi, senza secondi tentativi.

| Passo | Esito misurato |
|---|---|
| chiusura di A9 | giornale risolto a mano dopo il blackout del 27/12, GestRip riparte |
| A10 stesso pacchetto dopo il blackout | riuscito in 11 s; temporanea tolta |
| C1, C2 controprove | stessa versione e lancio da root rifiutati, niente cambiato |
| A8 torna indietro, la versione di prima non parte (`Restart=no`) | «rientrato» sulla versione attuale con i suoi dati; accesso ancora valido; secondo ritorno rifiutato |
| B1 corrente tolta mentre si aspetta la versione nuova | giornale «interrotta», GestRip fermo, copia del database integra; database e versione rimessi a mano, dati giusti |
| B3 come A8, con i riavvii veri dell'unità | «rientrato» dopo 15 min 5 s |
| B4 «Torna indietro stanotte» dalla pagina | prenotato, annullato, riprenotato; resta dopo un riavvio; il timer scatta alle 23:00:00, ritorno in 5 s, accessi annullati |
| B2 corrente tolta fra database rimesso e cambio di `current` | database già quello di prima, `current` ancora sulla versione rotta, giornale «interrotta»; rimesso a mano `current`, dati giusti |
| B5 aggiornamento prenotato fatto dalla notte | riuscito, prenotazione tolta |

## Che cosa non prova
- B1 e B2 fanno `sync` prima del taglio: la perdita delle ultime scritture resta non provata (voce 56).
- `/var/lib/gestrip/cache` sulla VM non c'è: la sua sola lettura per l'aiutante resta non provata.
- In B5 la prenotazione è scritta a mano: prova la notte, non il pulsante della pagina. In B4 la pagina è quella vera.
- In B2 l'aiutante è tenuto fermo apposta nel punto voluto: prova che cosa resta sul disco, non quanto è probabile.
- Non fatti: la prova della prenotazione con il giornale fermo (non nominata nel sì) e la pulizia facoltativa della VM.
- Avviso atteso: la pagina dice che sulla chiavetta non si può scrivere, perché l'unità del servizio non la monta ancora (230).

## Trovato guardando le prove
Dopo un torna-indietro la rotazione non toglie più i backup fatti dopo l'aggiornamento: voce 66 di `docs/domande-aperte.md`.

## Cosa resta sulla VM
Versione finta `0.225.19` attiva, massimo `0.225.19`: un pacchetto con un numero uguale o più basso è rifiutato. `current.prima-217` punta nel
vuoto e non va usato. Restano la chiavetta finta, il titolare inventato e le copie dei database di prova.

## Per il manuale
Niente di nuovo: nessun comportamento cambia. Conferme utili per il cap. 15: un ritorno prenotato resta valido dopo un riavvio; se la versione di
prima non parte, GestRip rientra da solo in quella attuale e intanto può restare fermo circa 15 minuti (la 258 non cambia questo caso).
