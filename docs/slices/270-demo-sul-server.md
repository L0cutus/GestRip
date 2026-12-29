# 270 — La demo pronta da mettere su un server

- **Decisioni:** D-263 e D-267 (coordinatore, 29/12/2026), terza di tre slice (267 negozio finto, 268 modo demo).
- **Banco:** da fare: a demo spenta le pagine devono restare identiche al byte.
- **Modello:** implementatore Opus.
- Solo file nel repo: niente è stato posato o acceso su un server.

## Cosa cambia nel programma, solo in demo
- **Durata:** `demo_ricambio = 2h` (ore intere, da 1h a 24h) in `apparecchio.conf`, obbligatoria con `demo = si`: senza, `serve` non parte. Fascia e
  `/privacy` la leggono da lì; con `2h` i testi sono quelli della 268. A demo spenta la riga non serve e non fa niente.
- **Sessioni:** al più 200 aperte insieme, di tutti gli account; la 201 chiude la più vecchia.
- **Registro delle azioni:** al più 20.000 righe di visita (circa 8 MB), contate anche dopo un riavvio. Oltre non si scrivono più, senza errore; le modifiche
  sempre. Quali sono visite lo dice l'elenco in `internal/audit/visite.go`: un'azione che non c'è si scrive.

## Cosa c'è fuori dal programma
- **`tools/demo-ricambio`:** controllo ogni due minuti, azzeramento a mano, negozio creato prima di `serve`. Come funziona: `deploy/demo/README.md`.
- **`deploy/demo/`:** servizio, controllo con il suo timer, area in memoria, `posa-demo.sh`.

## Misure
| Che cosa | Peso |
|---|---|
| Un negozio finto (database 0,75 MB, 16 foto 0,25 MB) | 1,0 MB |
| Il massimo visto durante la creazione | 5,5 MB |
| 20.000 righe di visita | 7,7 MB |

L'area è di **256 MB**, non i 512 previsti: tiene il vecchio cresciuto fino alla soglia (100 MB), la riserva (64 MB) e il posto per il nuovo (32 MB).

## Scelte diverse dal perimetro
- **Niente `demo.env`.** La durata sta solo in `apparecchio.conf` e la password solo in `/etc/gestrip-demo/password`. Il timer non contiene la durata: scatta ogni due minuti
  e il comando la legge dal file, così timer e testi non possono dire cose diverse. Prezzo: il ricambio arriva fino a due minuti dopo l'ora.
- **Il ricambio si divide in due utenti:** root per `systemctl`, l'utente della demo per i file. Un collegamento messo da chi avesse preso la demo non porta root altrove.
- **Fra due tentativi automatici passano cinque minuti,** anche a disco pieno: un negozio che non parte non ferma la demo ogni due minuti.

## Limiti
- Se il nuovo non risponde, la demo si ferma uno o due minuti a ogni tentativo e intanto resta su dati più vecchi di quanto dice la fascia.
- A disco pieno, o con la demo in uso oltre i 100 MB, ci si azzera prima della durata: i testi non lo dicono.
- Chi conosce la password può fare 200 accessi e chiudere quelli degli altri, che rientrano.
- Righe di visita e blocchi degli indirizzi hanno una quota sola: a quota piena anche i blocchi non si registrano.
- `IPAddressDeny` non ferma le domande DNS a un risolutore su loopback.
- `posa.sh` del negozio non guarda se la macchina ha una demo.
- `posa-demo.sh` non fa backup dei programmi che sostituisce.
- Restano da decidere prima di aprire: il contatto nella `/privacy`, i testi della 268, la password, chi mette la demo in rete.

## Prove
- `internal/accounts`, `internal/audit`, `internal/web`, `internal/apparecchio`, `cmd/gestrip`: quote al limite, ogni pagina e link sbagliato a quota piena, durata, demo spenta.
- `tools/demo-ricambio`: SIGKILL in ogni punto di quattro strade (normale, disco pieno, nuovo che non risponde, ripresa); creazione fallita, guasta o senza segno; rifiuti; il giro
  intero con `negoziofinto` e `serve` veri, dove l'accesso di prima non vale più; righe delle unità; posa in una radice finta. Il disco pieno in locale è finto.
- **Solo in CI, mai girata finché non si fa il push:** `TestDemoConSystemdVero` (posa vera, area in memoria riempita davvero, area vuota dopo un riavvio, uscita negata,
  cambio di utente sotto i vincoli dell'unità).

Mutazioni: 42, tutte cadute. Al primo giro ne erano sopravvissute otto per un buco delle prove (quota delle visite accesa da `serve`, cancellazione da `butta/`, negozio
guasto, passi da root, comandi non da root, fermata prima dello scambio, percorso del negozio, collegamento più in alto) e ora cadono.
