# deploy/demo/: la demo pubblica

Un GestRip con un negozio finto, aperto a chiunque, che si azzera da solo (D-263, D-267). **Mai sulla macchina di un
negozio:** `posa-demo.sh` si rifiuta, e `deploy/posa.sh` non conosce questi file.

| File | Che cosa fa |
|---|---|
| `posa-demo.sh` | crea utente, cartelle e configurazione, copia i programmi e le unità; accende solo con `--avvia` |
| `gestrip-demo.service` | `gestrip serve` sul negozio finto, su `127.0.0.1:27111` (interna) e `27112` (pubblica) |
| `gestrip-demo-ricambio.timer` e `.service` | ogni due minuti `demo-ricambio controllo` |
| `gestrip-demo-area.mount` | l'area in memoria da 256 MB su `/var/lib/gestrip-demo` (installata come `var-lib-gestrip\x2ddemo.mount`) |

## Posa

```sh
CGO_ENABLED=0 go build -tags nodynamic -o programmi/ ./cmd/gestrip ./tools/negoziofinto ./tools/demo-ricambio
sudo deploy/demo/posa-demo.sh programmi             # posa, non accende
sudo install -o gestrip-demo -g gestrip-demo -m 0400 /dev/stdin /etc/gestrip-demo/password
sudo deploy/demo/posa-demo.sh --avvia programmi
```

La password (almeno 12 caratteri, una riga) è quella che si dà ai visitatori con `demo@example.invalid`: sta solo in quel
file, leggibile solo dalla demo, e resta la stessa a ogni ricambio.

La posa si rilancia con i programmi nuovi per aggiornarli: azzera la demo e finisce solo quando risponde. Se si interrompe resta
`/etc/gestrip-demo/posa-incompiuta`, e basta rilanciarla con `--avvia`. Se c'è un ricambio in corso lo aspetta, fino a venti minuti. Si rifiuta se cartelle, programmi, unità o configurazione che
trova non sono di root o li può scrivere qualcun altro: vuol dire che qualcuno li ha toccati, e si guarda prima di andare avanti.

Le facce ascoltano solo su loopback: chi le espone in rete, con il TLS, non è in questi file.

## Uso

- **Azzerare adesso:** `sudo /opt/gestrip-demo/bin/demo-ricambio subito`. Solo con la demo accesa: se il suo timer è fermo si rifiuta,
  perché la demo resterebbe aperta senza più azzeramenti. Allora prima **Riaccendere**, qui sotto.
- **Cambiare la durata:** `demo_ricambio` in `/etc/gestrip-demo/apparecchio.conf` (ore intere, da `1h` a `24h`), poi `subito`. È
  l'unico posto: da lì la leggono il ricambio, la fascia e la `/privacy`.
- **Cambiare la password:** riscrivere il file, poi `subito`.
- **Spegnere:** un comando solo, che aspetta la fine di un ricambio in corso e non ne lascia partire altri:

  ```
  sudo flock /etc/gestrip-demo/ricambio.lock systemctl disable --now gestrip-demo-ricambio.timer gestrip-demo.service
  ```

  Senza `flock`, un ricambio già partito potrebbe riaccenderla.
- **Riaccendere:** anche qui con il lucchetto, per non partire mentre un ricambio scambia le cartelle. Poi `subito`, se intanto si è
  cambiata la durata o la password.

  ```
  sudo flock /etc/gestrip-demo/ricambio.lock systemctl enable --now gestrip-demo-ricambio.timer gestrip-demo.service
  ```

  La demo e il suo timer vanno sempre insieme (`BindsTo=`): fermare il timer ferma la demo, avviare la demo avvia il timer.
- **Vedere che cosa è successo:** `journalctl -u gestrip-demo -u gestrip-demo-ricambio`.

## Come funziona il ricambio

In `/var/lib/gestrip-demo` ci sono `negozio/` (in uso), `nuovo/` (in preparazione) e `butta/` (da cancellare). Si crea e si
controlla `nuovo/` con la demo accesa, si ferma, si scambiano le due cartelle con una sola chiamata, si riavvia, si aspetta
`/healthz` e si cancella il vecchio. Se la creazione non riesce la demo non si ferma. Se il nuovo non risponde entro un minuto
si rimette il vecchio. Se il nuovo non ci sta, si toglie prima il vecchio e il nuovo nasce all'avvio. Un negozio nuovo sopra i
96 MB si rifiuta prima di fermare la demo: due non starebbero nell'area con la riserva. Con i disegni pesa circa 1 MB.

Si azzera quando è passata la durata, quando restano meno di 64 MB liberi o quando il database supera i 100 MB. Dopo un
ricambio non riuscito il controllo aspetta cinque minuti prima di riprovare. Un ricambio interrotto lascia `in-corso`, e il
controllo dopo lo finisce: se il negozio in uso non risponde prova con l'altro, e ne crea uno solo se non risponde nemmeno quello.
Se invece non riesce un comando (fermare, avviare, scambiare) si ferma lì senza creare né cancellare, e riprova al giro dopo.

Il comando gira da root solo per `systemctl`: i file della demo li tocca un figlio con l'utente `gestrip-demo`, e i passi si
rifiutano da root. Tutti si rifiutano se `/var/lib/gestrip-demo` non è il montaggio in memoria. Ogni passo si rifiuta se la cartella è quella del negozio, se passa da un collegamento o se contiene un
database senza il segno del negozio finto.

## Perché queste righe

- **In memoria:** un visitatore non riempie il disco del server, e dopo un riavvio la demo rinasce (`ExecStartPre`). Senza il
  montaggio non parte (`AssertPathIsMountPoint`). Quello che ci si scrive conta nel `MemoryMax` di chi lo scrive.
- **`-senza-volume-cifrato`:** i dati sono inventati. Solo qui: una prova controlla che il negozio non lo usi.
- **`IPAddressDeny=any` con `localhost`:** niente connessioni in uscita. La demo raggiunge però ogni servizio che ascolta su loopback
  sulla stessa macchina, non solo il DNS: prima di aprirla si guarda che cosa ascolta lì (`ss -ltnup`), e su questo server non deve
  starci altro di delicato.
- **`ExecStartPre=… demo-ricambio rete`:** dove il kernel non ha i filtri BPF per i cgroup, systemd salta il divieto con un avviso
  e avvia lo stesso. Il comando manda un datagramma a un indirizzo di documentazione (192.0.2.1) e pretende il rifiuto del filtro,
  `EPERM`; con ogni altro esito la demo non parte e si vede nel journal. Usa UDP perché un TCP rifiutato dal filtro scade come uno
  senza risposta. Un firewall della macchina che scarta quell'indirizzo in uscita dà lo stesso errore: per
  questo la posa con `--avvia` lo lancia anche fuori dall'unità, e avvisa se lì il pacchetto è già bloccato.
- **Nessun `User=` nel ricambio:** D-239, come `gestrip-scambio.service`.
