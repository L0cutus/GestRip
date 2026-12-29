# 270 — La demo pronta da mettere su un server

- **Decisioni:** D-263 e D-267 (coordinatore, 29/12/2026), terza di tre slice (267 negozio finto, 268 modo demo).
- **Banco** (29/12/2026, `s270`, modo demo spento): verde, 133 scenari HTTP e 62 nel browser, 0 differenze inattese, 0 errori, 30 minuti; differenze attese nello
  stesso numero della 268.
- **Modello:** implementatore Opus. Revisione: Codex, primo giro 1 critica, 9 alte, 3 medie, «non si unisce»; corrette, o lasciate nei limiti da chi conduce la slice.
  Secondo giro: 1 critica e 1 alta chiuse, 8 riscontri alti o medi ancora aperti, «non si unisce»; corretti, o scartati da chi conduce la slice.
  Terzo giro: due corretti, tre nei limiti. Quarto giro: il codice va bene, un difetto alto nelle istruzioni per spegnere la demo; corrette.
  Quinto e sesto: `subito` a demo spenta la riaccendeva senza il timer; ora si rifiuta.
  Settimo: lo spegnimento prende il lucchetto del ricambio, e il messaggio senza l'area dice di riaccendere anche il timer; corretti.
  Ottavo: nemmeno la ripresa di un ricambio a metà riaccende la demo se il timer è fermo; corretto.
  Nono: demo e timer legati in systemd (`BindsTo`), e anche la riaccensione prende il lucchetto; corretti.
  Decimo: «si unisce». Riletta anche dal coordinatore, prove escluse.
- Solo file nel repo: niente è stato posato o acceso su un server.

## Cosa cambia nel programma, solo in demo
- **Durata:** `demo_ricambio = 2h` (ore intere, da 1h a 24h) in `apparecchio.conf`, obbligatoria con `demo = si`: senza, `serve` non parte. Fascia e
  `/privacy` la leggono da lì; con `2h` i testi sono quelli della 268. A demo spenta la riga non serve e non fa niente.
- **Sessioni:** al più 200 aperte insieme, di tutti gli account; la 201 chiude la più vecchia.
- **Registro delle azioni:** al più 20.000 righe di visita (circa 8 MB), contate anche dopo un riavvio. Oltre non si scrivono più, senza errore; le modifiche
  sempre, e anche gli eventi di sicurezza. Quali sono visite lo dice l'elenco in `internal/audit/visite.go`: un'azione che non c'è si scrive.
- **Moduli:** al più 64 KB di corpo, che bastano a una lavorazione di 5.500 accentate, oltre è il 413 di sempre. A demo spenta il limite resta 1 MB.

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
Un negozio nuovo può pesare al più 96 MB, (256 − 64) / 2: oltre si rifiuta prima di fermare la demo.

## Scelte diverse dal perimetro
- **Niente `demo.env`.** La durata sta solo in `apparecchio.conf` e la password solo in `/etc/gestrip-demo/password`. Il timer non contiene la durata: scatta ogni due minuti
  e il comando la legge dal file, così timer e testi non possono dire cose diverse. Prezzo: il ricambio arriva fino a due minuti dopo l'ora.
- **Il ricambio si divide in due utenti:** root per `systemctl`, l'utente della demo per i file. Un collegamento messo da chi avesse preso la demo non porta root altrove.
- **Dopo un ricambio non riuscito si aspetta cinque minuti,** anche a disco pieno: un negozio che non parte non ferma la demo ogni due minuti. Dopo uno riuscito no.
- **Il divieto di uscita si prova con UDP, non con TCP.** Il filtro di `IPAddressDeny` dà `EPERM` a chi scrive il pacchetto, ma `tcp_connect` ignora quell'errore
  e ritrasmette: un TCP rifiutato scade come uno senza risposta. Letto nei sorgenti del kernel (`tcp_output.c` e `ip_output.c` 7.0, `cgroup.c` 6.8) e di systemd 255, e
  visto in uno spazio di rete isolato, con uno scarto di nftables al posto del filtro BPF: TCP scaduto con e senza scarto, UDP `EPERM` solo con lo scarto. **Il filtro
  vero di systemd lo vede solo la CI.**

## Limiti
- Se il nuovo non risponde, la demo si ferma uno o due minuti a ogni tentativo e intanto resta su dati più vecchi di quanto dice la fascia.
- A disco pieno, o con la demo in uso oltre i 100 MB, ci si azzera prima della durata: i testi non lo dicono.
- Chi conosce la password può fare 200 accessi e chiudere quelli degli altri, che rientrano.
- Dopo un ricambio non riuscito la pausa di cinque minuti vale anche a disco pieno.
- Se l'utente della demo viene preso, la demo può restare ferma: si rifà la macchina.
- Gli eventi di sicurezza non hanno una quota: se crescono li ferma il tetto del database.
- Un firewall della macchina che scarta 192.0.2.1 in uscita fa passare la prova della rete anche senza il filtro di systemd: la posa avvisa, non si rifiuta.
- Un negozio nuovo troppo pesante, creato con l'area già quasi piena, finisce lo spazio prima di passare i 96 MB: sembra disco pieno, si toglie il vecchio e la demo
  resta ferma con l'errore del peso.
- La pausa dopo un ricambio non riuscito si conta da quando è cominciato, non da quando è fallito.
- Un firewall che scarta 192.0.2.1 solo per l'utente della demo non fa scattare nemmeno l'avviso della posa, che prova da root.
- Descrizione e note tutte di accentate, 5.500 l'una, insieme passano i 64 KB: è un 413.
- `IPAddressAllow=localhost` lascia raggiungere dalla demo ogni servizio che ascolta su loopback sulla stessa macchina, non solo il DNS. Prima di aprirla si guarda
  che cosa ascolta lì, e sul server della demo non deve starci altro di delicato.
- `posa.sh` del negozio non guarda se la macchina ha una demo.
- `posa-demo.sh` non fa backup dei programmi che sostituisce.
- Restano da decidere prima di aprire: la password e chi mette la demo in rete (contatto e testi: decisi con la D-272, slice 275).

## Prove
- `internal/accounts`, `internal/audit`, `internal/web`, `internal/apparecchio`, `cmd/gestrip`: quote al limite, ogni pagina e link sbagliato a quota piena, durata, demo spenta.
- `tools/demo-ricambio`: SIGKILL, e SIGTERM a chi conduce, in ogni punto di sei strade, guardando quale negozio resta (mai un terzo se uno dei due funzionava); due ricambi
  insieme; creazione fallita, guasta, senza segno o troppo pesante; rifiuti; il giro intero con `negoziofinto` e `serve` veri, dove l'accesso di prima non vale più e la
  durata scritta nella fascia è quella del ricambio; righe delle unità; posa in una radice finta, anche interrotta e con file non di root. Il disco pieno in locale è finto.
- **Solo in CI,** verde sul codice finale `c209c17` (corsa 52429142572, ramo di prova): `TestDemoConSystemdVero` (posa vera, area in memoria riempita davvero, area vuota dopo un riavvio, uscita
  negata con `EPERM`, demo che non parte senza il divieto, cambio di utente sotto i vincoli dell'unità, macchina pulita alla fine).

Mutazioni: 81, tutte cadute; dopo la seconda revisione rilanciate le 26 sul codice cambiato. Al primo giro (42) ne erano sopravvissute otto per un buco delle prove (quota delle visite accesa da `serve`,
cancellazione da `butta/`, negozio guasto, passi da root, comandi non da root, fermata prima dello scambio, percorso del negozio, collegamento più in alto).
