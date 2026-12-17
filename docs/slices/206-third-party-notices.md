# 206 — `THIRD_PARTY_NOTICES` (T5.1)

- **Via:** via notturno del 17/12/2026 dell'Orchestratore (tetto 5, ordine 201d → 206 → 210); 2ª slice del giro.
  Confermato dal coordinatore alla sessione nuova dopo il rinnovo.
- **Decisioni:** nessuna D nuova. Risposte del coordinatore (17/12) ai dubbi dell'implementatore: il test cade anche
  quando cambia solo la versione di un modulo; DejaVu come `LicenseRef-DejaVu-Bitstream-Vera`; le icone
  `icon-192.png` e `icon-512.png` sono nostre (standalone, slice 029 `cf38050` del 16/09 → Go, slice 015 `52989d7`,
  copiate uguali); whisper.cpp e i file per l'installer in lista per la T5.4.
- **Voci:** nessuna voce dell'inventario cambia stato (PIANO §T5.1, «`THIRD_PARTY_NOTICES`», fatto).
- **Modelli:** tutto Opus. Implementatore, revisore e mutazioni sono sottoagenti; il capo-slice ha rilanciato
  `scripts/check` a ogni giro.
- **Senza banco** (coordinatore, 17/12): la slice non tocca il programma `gestrip`. Condizione: il diff tocca solo
  `THIRD_PARTY_NOTICES`, `tools/`, file `_test.go` e documenti. **File cambiati:**
  - `THIRD_PARTY_NOTICES` (nuovo, generato);
  - `tools/notices/elenco.go`, `tools/notices/notices.go`, `tools/notices/main.go`, `tools/notices/notices_test.go`
    (nuovi);
  - `README.md`, `docs/PIANO.md`, `docs/SVILUPPO.md`, `docs/slices/206-third-party-notices.md`, ripresa in
    `docs/handoff/`.

## Cosa cambia
- **`THIRD_PARTY_NOTICES`** nella radice: intestazione in italiano (GestRip è AGPL-3.0, i componenti hanno le loro
  licenze), poi sei sezioni con il testo intero delle licenze: Go (toolchain di `go.mod`, LICENSE e PATENTS), moduli
  linkati in `./cmd/gestrip` (21, configurazione di produzione `CGO_ENABLED=0 -tags nodynamic`, linux amd64 e arm64),
  codice di terzi dentro i moduli (SQLite pubblico dominio, musl, libwebp 1.6.0 e wasi-libc nel WASM di
  gen2brain/webp, testi presi dai sorgenti), file incorporati (DejaVu 2.37, jsQR 1.4.0), llama.cpp (llama-server, MIT,
  programma separato), catalogo dei modelli (oggi vuoto, D-198).
- **Generatore `go run ./tools/notices`** (`-verifica` non scrive ed esce 1 se il file non è aggiornato):
  `Raccogli` legge lo stato vero (`go list -deps -json`, GOROOT, `git ls-files`, `internal/modelli/catalogo.json`),
  `Genera` lo confronta con l'elenco scritto a mano (`elenco.go`) e riporta tutti gli errori insieme.
- **Cosa fa cadere il test** (`tools/notices`, dentro `go test ./...`, quindi in `scripts/check` e in CI):
  - il file nel repo diverso da quello generato;
  - un modulo linkato senza voce, con versione cambiata, o una voce di un modulo non più linkato;
  - una licenza dichiarata diversa dal testo; un file di licenza annidato non classificato; un'esclusione
    condizionata («finché il pacchetto X non è linkato») che non vale più;
  - un file incorporato (nostro, di terzi, o di un modulo di terzi) non classificato, cambiato o non più incorporato;
  - un LICENSE/COPYING/NOTICE nel repo senza voce;
  - un testo di licenza nei commenti dei sorgenti compilati (frasi tipiche di MIT, BSD, ISC, X11, Apache, (L)GPL,
    MPL, SPDX, pagine man) non riprodotto né escluso con motivo; una riga «Copyright <anno>» di un titolare non atteso
    per il modulo; un titolare atteso che non compare in un testo riprodotto o non più nei sorgenti;
  - avvisi raggruppati (`UnoSolo`, glibc e GCC: un avviso riprodotto più «altri N») con firme diverse (frasi o
    versione della licenza);
  - Go senza LICENSE o PATENTS nel GOROOT; uno schema malformato in elenco.go; una voce del catalogo senza licenza.
- **Cache di `go test`:** `nonInCache` fa entrare nella chiave i file tracciati del repo (stat e cartelle, ~5 ms),
  così un LICENSE nuovo fa rigirare il test anche senza `-count=1` (misurato prima e dopo).
- **Testi trovati nei sorgenti e riprodotti:** bech32 di age (Takatoshi Nakagawa, MIT), `int128.go` di libc (Luke
  Champine, MIT), crypt MD5 di FreeBSD in `ccgo_linux_*.go` (Poul-Henning Kamp, BSD-2), libuuid (Theodore Ts'o,
  BSD-3), avvisi di glibc (LGPL-2.1, una volta più «altri 29» e «altri 25»: solo tipi e costanti), stddef.h di GCC
  (GPL-3.0 con eccezione di runtime). Escluso con motivo: la licenza delle pagine man nel commento di `libc_musl.go`
  (documentazione, non finisce nel programma).
- **Documenti:** README (§Licenza, rimando al file), PIANO §T5.1 (fatto), SVILUPPO (sezione nuova «Licenze dei
  componenti di terzi (slice 206)»: come si rigenera, mai a mano, il test che cade sulla versione, i nomi di file di
  licenza nel repo).

## Per l'installer (T5.4), in lista
- Copiare `THIRD_PARTY_NOTICES` accanto al binario in `/opt/gestrip/current/`, con il LICENSE di llama.cpp e la sua
  cartella `licenses/` della build installata (il testo MIT di llama.cpp nel file è scritto a mano, «2023-2026 The
  ggml authors»).
- Il file PATENTS di libwebp (concessione di brevetti di Google) non è nella cache dei moduli: va aggiunto.
- whisper.cpp (MIT) entra quando l'installer porterà la trascrizione.

## Per il manuale
Niente di visibile per chi usa il programma: il file delle licenze sta nel repo (e con l'installer accanto al
programma), nessuna pagina o comando nuovo.

## Revisione (sottoagente Opus, sola lettura, due letture)
- **Prima lettura:** **ALTA**: due licenze MIT scritte dentro sorgenti linkati (bech32 di age, `int128.go` di libc)
  mancavano, e il generatore guardava solo i nomi dei file. **MEDIA:** go:embed dei moduli di terzi non guardati;
  wasi-libc nel WASM di webp non nominata; cartella `licenses/` di llama.cpp solo promessa (→ lista T5.4). **BASSE:**
  LICENSE di Go mancante senza errore, «Go go1.27.5», frase sbagliata sull'indirizzo dei modelli, risultato dalla
  cache di `go test`, nome del file tradotto da wasm2go, intestazioni di libc da citare, nota in SVILUPPO. Tutto
  corretto con test nati rossi.
- **Seconda lettura:** rilievi chiusi. **MEDIA:** attribuzioni di una riga e varianti X11 non prese dalle frasi
  (→ rete sulle righe Copyright con `Titolari`); `UnoSolo` poteva nascondere un testo diverso (→ firma). **BASSA:**
  schema malformato ignorato. Tutto corretto con test nati rossi; la rete ha trovato la licenza delle pagine man.

## Mutazioni (sottoagente Opus, solo `go test ./tools/notices/`, copie `.go.orig`)
- **Primo giro:** 45 mutazioni su `notices.go`, `elenco.go`, `main.go`, tutte compilano: **31 uccise**. Sopravvissute
  14: frasi ISC, LGPL e MIT senza test proprio; titolari attesi che non compaiono più; ordinamento dei moduli; file
  escluso o di `Altri` sparito; LICENSE principale mancante; licenza del file di terzi non confrontata; licenze di Go
  vuote (asserzione troppo larga); errore di `go list` ignorato; licenze del repo non raccolte; `-verifica` invertita;
  ritorno anticipato dopo uno schema malformato.
- **Test aggiunti** (solo `notices_test.go`): `TestFrasiDiLicenza` (tutte le frasi), `TestTestoMITSenzaCopyright`,
  `TestTitolareNeiTestiMaNonNeiSorgenti`, `TestModuliInOrdine`, `TestFileEsclusoCheNonCePiu`,
  `TestFileInAltriCheNonCe`, `TestModuloSenzaLicenzaPrincipale`, `TestFileDiTerziConLicenzaDiversaDalTesto`,
  `TestGoListCheFallisce` (GO finto in una cartella temporanea), `TestEsegueVerifica`; rinforzati
  `TestGoSenzaFileDiLicenza`, `TestFileNelRepoAggiornato`, `TestSchemaMalformato`. Commento di `nonInCache` precisato:
  vale per i file nelle sottocartelle; nella radice il test si rifà comunque perché `os.StartProcess` guarda la
  cartella di lavoro di `go` e `git`.
- **`nonInCache` svuotata**, provata senza `-count=1` con un `LICENSE-PROVA` in una sottocartella: «(cached)» al terzo
  giro, quindi la funzione serve; intatta, il test si rifà e cade.
- **Finale: 45 uccise su 45**, nessuna equivalente. **Difetti veri: nessuno.** Codice di produzione e
  `THIRD_PARTY_NOTICES` identici prima e dopo (impronte SHA-256).

## Misure
- Implementatore: Opus, ~240k token in tre giri (lavoro iniziale e due giri di correzioni), ~33 minuti. LSP: usato
  poco (2 chiamate, `findReferences` e `workspaceSymbol` per orientarsi nel catalogo); utile solo per trovare
  `Leggi`, il resto con `go list -json` e grep.
- Revisore: Opus, due letture (~124k e ~163k token).
- Mutazioni: Opus, ~112k token, ~10 minuti in due giri.
- Test del pacchetto: 37 (27 più 10 dalle mutazioni); `scripts/check` verde al capo-slice quattro volte (dopo ogni giro di correzioni e dopo i test delle mutazioni),
  copertura invariata (353 voci: 63 chiuse, 0 rosse).
