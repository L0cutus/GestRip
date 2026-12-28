# GestRip

> **⚠ In sviluppo, non ancora utilizzabile.** Questo è il rifacimento in Go di GestRip. La maggior
> parte delle funzioni per il lavoro di tutti i giorni è scritta: buste, foto, stampe, messaggi ai
> clienti, artigiani, oreficerie, vendite con garanzia, backup. Ora si lavora soprattutto
> sull'installazione e sugli aggiornamenti. **Non c'è ancora nessuna versione da installare**, e il
> negozio per cui nasce usa ancora l'altra versione del programma.
>
> Mancano ancora, tra l'altro: l'installazione da chiavetta, una parte del registro d'emergenza (per
> esempio l'annullamento di una riga sbagliata) e i suggerimenti dei clienti già registrati mentre si
> scrive una nuova busta.

📖 **Manuale d'uso online** (con i video; manca il capitolo sul registro d'emergenza): **https://l0cutus.github.io/GestRip/**

Così funziona oggi la versione in uso in negozio; questa versione Go farà lo stesso.

https://github.com/user-attachments/assets/e4c18c23-e67b-4cfd-8fc4-ca87e9e6c453

## Per i negozi

GestRip serve a chi ha un'oreficeria o un'orologeria e vuole tenere in ordine le riparazioni:
buste, clienti, preventivi, stati, foto, stampe ed etichette, link per i clienti e per le
oreficerie, registro d'emergenza.

**L'obiettivo** è che il titolare del negozio lo installi **da solo**, da una chiavetta USB, seguendo
una guida a prova di principiante, con le immagini di ogni passaggio. Oggi non è ancora possibile:
il programma è in sviluppo e non si installa. Questo è il traguardo verso cui si lavora.

Come sarà:

- **I dati restano in negozio**, su un piccolo computer (un mini PC) con il disco cifrato.
- **I backup sono cifrati e verificati.** La chiavetta USB basta per la copia in negozio; una copia
  fuori sede è facoltativa.
- **L'intelligenza artificiale lavora sul computer del negozio**, senza mandare i dati in giro.
- **Nessun servizio esterno**, a parte Tailscale, che collega in modo sicuro i computer del negozio.
- **GestRip è gratuito e open source** (licenza AGPL-3.0).

### Il manuale e i video

Il manuale d'uso, a cui manca il capitolo sul registro d'emergenza, si legge online su **https://l0cutus.github.io/GestRip/**, dove i video
si guardano direttamente nel browser; i file stanno in [`docs/manuale/`](docs/manuale/00-sommario.md). Alcuni
brevi video mostrano il programma con dati inventati (qui sotto i file nel repo, che GitHub fa solo scaricare):

- [Nuova busta](docs/manuale/video/video-1-nuova-busta.mp4)
- [La lista, la ricerca, il QR e i filtri](docs/manuale/video/video-2-home-ricerca-qr-filtri.mp4)
- [Avviso di ritiro su WhatsApp](docs/manuale/video/video-3-avviso-whatsapp.mp4)
- [La pagina del cliente](docs/manuale/video/video-4-pagina-cliente.mp4)
- [Configurazione della posta con email di prova](docs/manuale/video/video-5-posta.mp4)

### Cosa serve e quanto costa

Prezzi di novembre 2026, da ricontrollare quando l'installazione sarà pronta.

| Voce | Quando | Costo |
|---|---|---|
| Mini PC | una tantum | circa 300 €; circa 500 € se si vuole anche la trascrizione del parlato in locale |
| Stampante di etichette con QR | una tantum, facoltativa | circa 85 € |
| Tailscale | ogni mese | 8 $ al mese per ogni persona che usa il servizio |
| Backup fuori sede (per esempio una Storage Box) | ogni mese, facoltativo | pochi euro al mese |

Note:

- Tailscale: il piano gratuito Personal è solo per uso non commerciale e non va usato in negozio.
  Per provare ci sono 14 giorni gratuiti registrandosi con l'email del dominio del negozio, poi il
  piano Standard (8 $ al mese a persona). Fonte: <https://tailscale.com/pricing/faq> (novembre 2026).
- Il mini PC non conta come persona, e nemmeno i clienti e le oreficerie che aprono i link pubblici.
- La stampante delle etichette con il QR serve solo se le buste non sono già prestampate con il QR.
- Per la copia di sicurezza in negozio basta la chiavetta USB.
- I requisiti esatti del mini PC (memoria, processore, disco) si fisseranno con le misure fatte
  sull'apparecchio.

## Per chi sviluppa

### Com'è fatto

- **Un solo programma** (`gestrip`), scritto in Go senza CGO, che contiene sito, database
  SQLite, PDF e regole. Template, CSS e JavaScript stanno dentro il binario.
- **L'intelligenza artificiale gira in locale**, in programmi separati (estrazione dei campi dal
  dettato, trascrizione facoltativa) che `gestrip` avvia e sorveglia. Nessun servizio esterno è
  necessario.
- **Due facce:**
  - quella **interna**, per chi lavora in negozio, raggiungibile solo dalla rete Tailscale del
    negozio;
  - quella **pubblica**, per clienti, oreficerie e artigiani, esposta con Tailscale Funnel e
    limitata alle pagine dei link.
- **I dati restano in negozio**, su un mini PC con il disco cifrato. I backup sono cifrati con
  [age](https://age-encryption.org) prima di uscire dalla macchina e ogni backup viene
  verificato.

Il piano completo, con l'architettura, le scelte tecniche e le tappe, è in
[`docs/PIANO.md`](docs/PIANO.md).

### Per sviluppare

Requisiti:
- Linux amd64;
- Go 1.27.5 (riga `toolchain` di `go.mod`: un Go 1.27 più vecchio la scarica da solo con `GOTOOLCHAIN=auto`);
- [gitleaks](https://github.com/gitleaks/gitleaks) 8.30.1 per i controlli dei commit;
- Docker, solo per il banco di confronto.

Le versioni esatte e le verifiche sono in [`docs/SVILUPPO.md`](docs/SVILUPPO.md).

    git config core.hooksPath scripts/githooks
    CGO_ENABLED=0 go build -trimpath -tags nodynamic -o gestrip ./cmd/gestrip
    scripts/check

`scripts/check` fa il controllo completo: shellcheck, formato, vet, staticcheck, errcheck, build, test,
copertura dell'inventario, segreti e parole vietate su tutta la history.

Per i commit servono anche alcuni file di configurazione locali, fuori dal repo, descritti in
[`docs/SVILUPPO.md`](docs/SVILUPPO.md) insieme al metodo di lavoro.

Il repository contiene solo codice e **dati inventati**: niente segreti e niente dati veri di
clienti, buste, foto, dettati, persone o negozi.

### Contributi

Per ora non si accettano contributi: issue e pull request non verranno prese in carico finché
il programma non arriva a una prima versione.

## Sicurezza

Le vulnerabilità si segnalano in privato, come spiegato in [`SECURITY.md`](SECURITY.md).

## Licenza

GNU Affero General Public License v3.0 ([`LICENSE`](LICENSE)). Chi offre GestRip modificato
ad altri, anche solo via rete, deve offrire anche il sorgente delle modifiche.

I componenti di terzi (librerie Go, caratteri, jsQR, llama.cpp, modelli) hanno le loro licenze, elencate in
[`THIRD_PARTY_NOTICES`](THIRD_PARTY_NOTICES).
