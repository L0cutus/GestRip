# 202 — Scaricare i modelli dell'AI in modo sicuro (T5.1)

- **Via:** di Stefano del 16/12/2026, scritto nel pannello del coordinatore («1. ok 2. ok 3. ok», T5 in ordine 202, 203,
  206). Piano: `~/Condivisi/GestRip-Go/piano-T5.1-T5.3-bozza.md`, approvato il 14/12 («T5 1-8 come consigli»), riga
  della 202 e scelta tecnica 2 (download con la sola libreria standard, D-204).
- **Decisioni:** D-198 (il modello della v1 si sceglie dopo la 205 e la 207: il catalogo nasce vuoto), D-204. **Nessuna
  D nuova.**
- **Voci:** nessuna voce dell'inventario parla di scaricare modelli (OPS-20…23 sono gli aggiornamenti): nessuna voce
  cambia stato.
- **Modelli:** tutto Opus. Implementatore, revisore e mutazioni sono sottoagenti; il capo-slice ha fatto il banco, il
  check e i controlli delle impronte.

## Cosa cambia
- **Pacchetto nuovo `internal/modelli`:**
  - `catalogo.go` e `catalogo.json`, incorporato con `go:embed`;
  - `scarica.go`, `verifica.go`;
  - `sistema_linux.go`, `sistema_altri.go`.
- **Comando** `gestrip modelli elenco|scarica|verifica [-cartella C] [-catalogo F] [NOME]` (`cmd/gestrip/modelli.go`).
  - La cartella di default è `/var/lib/gestrip-models` (PIANO §1.9).
  - Codici d'uscita: 2 per l'uso sbagliato o un nome sconosciuto, 1 per gli errori, 0 altrimenti.
- **Catalogo:** JSON versionato con nome, file, indirizzo https, dimensione, SHA-256 e licenza. Una voce sbagliata fa
  rifiutare tutto, con un errore che nomina la voce e il campo.
  - **Oggi è vuoto.** Nessun modello ha indirizzo e impronta scritti nel repo, e il modello si sceglie più avanti
    (D-198). Con `-catalogo` si prova un candidato.
- **Scaricamento:**
  - **Il `.parziale`:** sta accanto alla destinazione, a 0600, aperto senza seguire collegamenti.
  - **Ripresa con Range:**
    - un 206 è accettato solo se Content-Range è coerente, e si legge solo fino alla sua fine;
    - un 200 fa ripartire da zero;
    - un 416 con lo stesso totale si ritenta senza troncare, e solo al secondo di fila si riparte;
    - un 416 con un totale diverso è un errore e lascia stare il `.parziale`.
  - **Spazio:** quello che manca più 512 MiB, controllato prima di ogni richiesta.
  - **Mai oltre la dimensione dichiarata.**
  - **A fine scaricamento:**
    1. SHA-256 calcolato dal disco;
    2. rinomina che non sovrascrive;
    3. **poi** 0400 e fsync, così un blackout non lascia mai un `.parziale` bloccato.
  - **Server e rete:**
    - solo https, anche nei rinvii, senza credenziali;
    - certificati sbagliati non ritentati;
    - 5xx, 408 e 429 ritentati;
    - si ferma dopo 5 tentativi senza progressi (progresso = oltre il massimo già raggiunto);
    - timeout di inattività di 2 minuti;
    - un solo client per scaricamento.
  - **Cartella e lucchetto:**
    - flock sulla cartella;
    - la cartella deve essere dell'utente che esegue, quindi niente sudo: lascerebbe modelli che il servizio non legge.
- **Un modello buono non si tocca mai.** Uno diverso dal catalogo non si sovrascrive: l'errore dice di spostarlo a mano.
- **`docs/SVILUPPO.md`:** sezione nuova «Modelli dell'IA: catalogo e scaricamento (slice 202, T5.1)».
- **Fuori dalla 202:**
  - voci vere nel catalogo (205 e 207);
  - collegamento con il sidecar (203, che userà `modelli.Verifica`);
  - cartella creata dall'installer (T5.4);
  - `THIRD_PARTY_NOTICES` (206, leggerà il campo `licenza`).

## Revisione (sottoagente Opus, sola lettura)
- **ALTA:** nessuna.
- **MEDIA, corrette, ciascuna con un test che senza la correzione fallisce (provato togliendola):**
  - **M1:** dopo un blackout fra il chmod 0400 e la rinomina, il `.parziale` intero restava a 0400. Un utente non root
    non lo riapriva più, e lo stesso valeva dopo il ramo «file comparso». Ora 0400 si mette dopo la rinomina. Un
    `.parziale` già a 0400 si riapre in sola lettura e si rimette a 0600 dal descrittore. Test:
    `TestParzialeA0400SiRiprende`, `TestFinaleComparsoNonSiSovrascrive` (rilancio).
  - **M2:** un 416 alla ripresa troncava tutto il `.parziale`, per esempio 6 GB persi per un nodo della CDN incoerente.
    Ora si legge `Content-Range: bytes */T`. Test: `TestRisposta416`, quattro casi.
- **BASSE, corrette:**
  - 206 letto fino alla fine del suo range (`TestRisposta206OltreIlSuoRange`, `TestRisposta206APezzi`);
  - client unico con le connessioni chiuse alla fine;
  - progresso solo oltre il massimo (`TestSenzaRangeCheCadeSempre`);
  - `Ripresi` azzerato dopo un 200 o un 416 che troncano;
  - `TestServerMuto` con 1 s di inattività;
  - il client di default provato (`TestClientDiDefault`);
  - `O_NONBLOCK` in `Verifica`, contro una FIFO.
- **Dubbi decisi:**
  - certificati sbagliati non ritentati (`TestCertificatoRifiutatoNonSiRitenta`);
  - cartella di un altro utente rifiutata (`TestCartellaDiUnAltroUtente`);
  - `elenco` mostra «non si legge» invece di «non scaricato».
- **Banco e correzioni:** le correzioni toccano solo `internal/modelli` e `cmd/gestrip/modelli*.go`, che il banco non
  esercita. Per questo il coordinatore ha accettato un solo giro di banco, a una condizione: l'impronta del diff fuori
  da quei percorsi deve restare uguale. Fra s202a e la versione finale l'md5 è
  `4f36ddfe993d5733846c614acf345fc5` prima e dopo.

## Mutazioni
Sottoagente Opus, circa 10 minuti e 124k token. 35 mutanti sul codice finale: confini di spazio e dimensione,
progresso, tetto dei tentativi, certificati, rinvii, 416 e 206, ordine rinomina-chmod, ripiego EACCES, NOREPLACE,
permessi e proprietario della cartella, catalogo, codici d'uscita.
- **Primo giro:** 26 uccisi, 9 sopravvissuti.
- **Test aggiunti, solo file `_test.go`:**
  - `TestRinvii` con una catena di rinvii;
  - `TestRisposta416/non_di_fila`;
  - `TestRispostaDiErrore/416_senza_ripresa`;
  - `.parziale` ancora a 0600 dopo un «file comparso»;
  - cartella 0770 rifiutata;
  - `.parziale` intero senza controllo di spazio;
  - URL con frammento vuoto.
- **Dopo i test nuovi:** 33 uccisi su 35.
- **I due che restano:**
  - **S22 è equivalente:** dopo il troncamento il conto dei 416 non può più servire.
  - **S30 non è raggiungibile dai test:** è il ripiego link+unlink, che parte solo se renameat2 manca. Per provarlo
    servirebbe un aggancio nel codice di produzione. Letto, è corretto.
- **Difetti veri:** nessuno. Una sola frase imprecisa: «al più 10 rinvii», mentre se ne seguono al più 9, come nel client
  di Go. Corretta nel commento e in SVILUPPO dopo le mutazioni: cambiano solo il testo e il messaggio dell'errore, i test
  sono verdi.
- **Codice di produzione:** identico prima e dopo le mutazioni (`md5sum -c` delle 8 impronte).

## Banco
- **s202a**, sul codice prima della revisione: **tutto VERDE**, 32 minuti, memoria minima 48,7 GB.
  - HTTP: 133 scenari, 1775 passi, 0 inattese.
  - Browser: 60 scenari, 120 viste, 0 inattese, 0 errori.

## Check
- Dopo le correzioni, con l'esito di s202a: `scripts/check` esce 0, nessun test caduto, copertura 298 chiuse su 353 e 0
  rosse.
- `internal/modelli` passa con `-count=20` e con `-race -count=3`.
- Build per darwin, windows e freebsd: ok.
