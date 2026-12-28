package main

// Elenco scritto a mano (slice 206): quello che lo strumento non può sapere da solo. Ogni voce si
// controlla contro lo stato vero (moduli linkati, testi di licenza, file incorporati, impronte):
// se qualcosa cambia, la generazione si ferma e dice quale voce ricontrollare.

// Elenco è l'insieme delle voci scritte a mano; i test ne costruiscono di finti.
type Elenco struct {
	Moduli    []VoceModulo
	FileTerzi []FileDiTerzi
	// FileNostri sono i file incorporati nel programma scritti per GestRip (schemi di path.Match,
	// relativi alla radice del repo). Un file incorporato che non è né qui né in FileTerzi ferma
	// la generazione.
	FileNostri []string
	Programmi  []ProgrammaSeparato
	// Python sono i programmi Python del repo che non entrano nel binario gestrip (slice 220).
	Python []ProgrammaPython
	// Strumenti sono i programmi Go del repo che non si distribuiscono (slice 209): i loro moduli si controllano
	// come quelli di gestrip, in una sezione a parte.
	Strumenti []StrumentoGo
}

// StrumentoGo è un programma Go del repo che non entra nel binario gestrip e non si distribuisce (per esempio
// tools/pacchetto, che usa Stefano per firmare). Moduli sono tutti i moduli di terzi linkati nello strumento, anche
// quelli già in gestrip: un modulo linkato senza voce, o una voce non più linkata, ferma la generazione.
type StrumentoGo struct {
	Pacchetto string // come lo si passa a go list, relativo alla radice: ./tools/pacchetto
	Uso       string
	Moduli    []VoceModulo
}

// VoceModulo è un modulo Go linkato nel programma gestrip.
type VoceModulo struct {
	Percorso string
	// Versione è quella controllata a mano: se go.mod porta un'altra versione, la licenza va
	// ricontrollata prima di rigenerare.
	Versione string
	// Licenza è l'identificativo SPDX del codice del modulo (il suo file LICENSE principale).
	Licenza string
	// Contiene descrive il codice di terzi dentro il modulo, con la sua licenza.
	Contiene []string
	// Altri sono i file di licenza fuori dalla radice del modulo da riprodurre (relativi al modulo).
	Altri []string
	// Aggiunti sono i testi da riprodurre che il modulo non porta con sé, copiati dal progetto d'origine (slice 262).
	Aggiunti []TestoAggiunto
	// Esclusi sono i file di licenza del modulo che non si riproducono, ciascuno con il motivo.
	Esclusi []Esclusione
	// Sorgenti sono i file Go compilati del modulo con dentro il testo di una licenza di terzi.
	Sorgenti []SorgenteConLicenza
	// Incorporati sono i file che il modulo incorpora nel programma (go:embed), relativi al modulo.
	Incorporati []string
	// Titolari sono i titolari di copyright attesi nei commenti dei file compilati del modulo: quelli
	// coperti dai file di licenza del modulo già riprodotti (ciascuno deve comparire in uno di quei
	// testi o nel LICENSE di Go della sezione 1, come «The Go Authors» per convert.go di sqlite). Una
	// riga «Copyright <anno> …» con un altro titolare deve stare in un commento di una voce Sorgenti.
	Titolari []string
}

// TestoAggiunto è un testo che manca nel modulo: Nome è il titolo nel file generato, Fonte l'indirizzo da cui è stato
// copiato e SHA256 l'impronta di quel file. Un testo che non ha più quell'impronta ferma la generazione.
type TestoAggiunto struct {
	Nome, Fonte, SHA256, Testo string
}

// SorgenteConLicenza è un file Go del modulo che contiene, nei commenti, il testo di una licenza
// diversa dal LICENSE del modulo (codice copiato da altri progetti).
type SorgenteConLicenza struct {
	// File è uno schema di path.Match relativo al modulo (ccgo_linux_*.go: una copia per architettura).
	File string
	// Cosa dice da dove viene il codice e con che licenza.
	Cosa string
	// Riconosci, se c'è, limita la voce ai commenti che contengono questo testo (un file può avere
	// licenze diverse in commenti diversi). Ogni commento con una licenza deve avere la sua voce.
	Riconosci string
	// Escluso è il motivo per non riprodurre il testo; vuoto: si riproduce (nel dubbio si riproduce).
	Escluso string
	// UnoSolo riproduce solo il primo dei commenti trovati, con il numero degli altri: per gli avvisi
	// ripetuti della stessa licenza che cambiano solo negli anni e nella descrizione del file (le
	// intestazioni di glibc tradotte una per una).
	UnoSolo bool
}

// Esclusione è un file di licenza di un modulo che non riguarda il programma.
type Esclusione struct {
	File   string
	Motivo string
	// SeLinkato: se questo pacchetto finisce nel programma, l'esclusione non vale più.
	SeLinkato string
}

// FileDiTerzi è un file di terzi incorporato nel programma (go:embed).
type FileDiTerzi struct {
	File       string // relativo alla radice del repo
	Componente string
	Versione   string
	Licenza    string // SPDX
	Fonte      string
	SHA256     string
	// TestoLicenza è il file del repo con il testo della licenza (riprodotto in THIRD_PARTY_NOTICES).
	TestoLicenza string
}

// ProgrammaSeparato è un programma che GestRip non contiene ma che l'installazione mette accanto.
type ProgrammaSeparato struct {
	Nome    string
	Licenza string
	Fonte   string
	Uso     string
	Testo   string
}

// ProgrammaPython è un programma Python del repo che non entra nel binario gestrip: i pacchetti che
// installa (il suo requirements.txt, che li deve fissare tutti con «==») e i modelli di terzi da cui
// vengono i suoi pesi. I pacchetti si controllano contro il requirements.txt: nome e versione.
type ProgrammaPython struct {
	Nome      string // per il titolo della sezione
	Cartella  string // relativa alla radice del repo
	Requisiti string // il requirements.txt, relativo alla radice del repo
	Uso       string
	Pacchetti []PacchettoPython
	Modelli   []ModelloDiTerzi
}

// PacchettoPython è un pacchetto del requirements.txt, con la licenza letta dai metadati installati
// (importlib.metadata: License-Expression, License o i classificatori) e dal file LICENSE della
// dist-info.
type PacchettoPython struct {
	Nome, Versione, Licenza, Fonte string
	Nota                           string // facoltativa: da dove viene la licenza quando i metadati non bastano
}

// ModelloDiTerzi è un modello pubblicato da altri da cui vengono i pesi che il programma usa (non sono
// nel repo). Verifica dice dove e quando si è letta la licenza.
type ModelloDiTerzi struct {
	Nome, Licenza, Fonte, Verifica, Uso string
}

// elencoDelRepo è l'elenco vero di GestRip.
func elencoDelRepo() Elenco {
	return Elenco{
		Moduli: []VoceModulo{
			// Slice 208 (D-200): verifica delle firme dei pacchetti. Linkati il pacchetto principale e
			// internal/slhdsa (stesso autore, nessun altro titolare); cmd/minisign non entra nel programma.
			{Percorso: "aead.dev/minisign", Versione: "v0.4.0", Licenza: "MIT", Titolari: []string{"Andreas Auernhammer"}},
			{Percorso: "filippo.io/age", Versione: "v1.3.2", Licenza: "BSD-3-Clause", Titolari: []string{"The age Authors"},
				Contiene: []string{"bech32, implementazione di riferimento di BIP173 (MIT): testo nei commenti di internal/bech32/bech32.go"},
				Sorgenti: []SorgenteConLicenza{{File: "internal/bech32/bech32.go", Riconosci: "Takatoshi Nakagawa", Cosa: "bech32 (BIP173), MIT"}}},
			{Percorso: "filippo.io/hpke", Versione: "v0.4.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
			{Percorso: "github.com/boombuler/barcode", Versione: "v1.1.0", Licenza: "MIT"},
			{Percorso: "github.com/dustin/go-humanize", Versione: "v1.1.0", Licenza: "MIT"},
			{Percorso: "github.com/gen2brain/webp", Versione: "v0.6.4", Licenza: "MIT",
				Contiene: []string{
					"libwebp 1.6.0 (Google), BSD-3-Clause: compilata in WebAssembly e tradotta in Go da wasm2go (libwebp.go; webp_wasm2go.go è solo il raccordo); testo in lib/LICENSE.libwebp",
					"wasi-libc (della wasi-sdk), collegata staticamente nello stesso WebAssembly: Apache-2.0 WITH LLVM-exception OR Apache-2.0 OR MIT, le parti prese da musl MIT, dlmalloc CC0-1.0. " +
						"Il suo testo non è nella cache dei moduli: vale la licenza MIT, il cui testo (con l'avviso di musl) è nella voce di modernc.org/libc, LICENSE-3RD-PARTY.md, sezione musl libc",
				},
				Altri: []string{"lib/LICENSE.libwebp"},
				Aggiunti: []TestoAggiunto{{Nome: "PATENTS di libwebp 1.6.0",
					Fonte:  "https://chromium.googlesource.com/webm/libwebp/+/refs/tags/v1.6.0/PATENTS",
					SHA256: "cc3273e0694ea5896145e0677699b53471b03ea43021ddc50e7923fbb9f5023c",
					Testo:  testoPatentsLibwebp}}},
			{Percorso: "github.com/google/uuid", Versione: "v1.6.0", Licenza: "BSD-3-Clause", Titolari: []string{"Google Inc."}},
			{Percorso: "github.com/kr/fs", Versione: "v0.1.0", Licenza: "BSD-3-Clause"},
			{Percorso: "github.com/phpdave11/gofpdi", Versione: "v1.0.14-0.20211212211723-1f10f9844311", Licenza: "MIT"},
			{Percorso: "github.com/pkg/errors", Versione: "v0.9.1", Licenza: "BSD-2-Clause"},
			{Percorso: "github.com/pkg/sftp", Versione: "v1.13.13", Licenza: "BSD-2-Clause"},
			{Percorso: "github.com/remyoudompheng/bigfft", Versione: "v0.0.0-20230129092748-24d4a6f8daec", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
			{Percorso: "github.com/rivo/uniseg", Versione: "v0.4.7", Licenza: "MIT"},
			{Percorso: "github.com/signintech/gopdf", Versione: "v0.38.3", Licenza: "MIT",
				Esclusi: []Esclusione{{File: "test/res/LiberationSerif-SIL-Open-Font-License.txt", Motivo: "carattere usato solo dai test del modulo"}}},
			{Percorso: "golang.org/x/crypto", Versione: "v0.56.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
			{Percorso: "golang.org/x/image", Versione: "v0.47.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
			{Percorso: "golang.org/x/sys", Versione: "v0.49.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
			{Percorso: "golang.org/x/text", Versione: "v0.43.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
			{Percorso: "modernc.org/libc", Versione: "v1.79.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Libc Authors"},
				Contiene: []string{
					"musl libc, MIT: tradotta in Go; testo in LICENSE-3RD-PARTY.md",
					"parti di Go (BSD-3-Clause), go-netdb (MIT) e NixOS/nixpkgs (MIT); testi in LICENSE-3RD-PARTY.md",
					"crypt MD5 di musl, da FreeBSD (BSD-2-Clause): testo nei commenti di ccgo_linux_*.go",
					"codice da lukechampine/uint128 (MIT): testo nei commenti di int128.go",
					"intestazioni di libuuid (BSD-3-Clause), di glibc (LGPL-2.1, solo tipi e costanti) e stddef.h di GCC (GPL-3.0 con l'eccezione per le librerie di runtime, solo tipi): testi nei commenti di uuid/uuid e sys/types",
				},
				Sorgenti: []SorgenteConLicenza{
					{File: "ccgo_linux_*.go", Riconosci: "Poul-Henning Kamp", Cosa: "crypt MD5 di musl, da FreeBSD, BSD-2-Clause (una copia per architettura)"},
					{File: "int128.go", Riconosci: "Luke Champine", Cosa: "da lukechampine/uint128, MIT"},
					{File: "libc_musl.go", Riconosci: "Linux man-pages", Cosa: "documentazione delle pagine man di Linux (Linux-man-pages-copyleft)",
						Escluso: "riguarda la documentazione nei commenti del pacchetto, che non finisce nel programma"},
					{File: "uuid/uuid/uuid_linux_*.go", Riconosci: "Theodore Ts'o", Cosa: "intestazione pubblica di libuuid, BSD-3-Clause"},
					{File: "uuid/uuid/uuid_linux_*.go", Riconosci: "GNU C Library", UnoSolo: true, Cosa: avvisoGlibc},
					{File: "uuid/uuid/uuid_linux_*.go", Riconosci: "This file is part of GCC", UnoSolo: true,
						Cosa: "intestazione stddef.h di GCC tradotta in Go, GPL-3.0-or-later WITH GCC-exception-3.1: solo tipi; " +
							"l'eccezione per le librerie di runtime di GCC toglie gli obblighi della GPL al programma che la usa; nel dubbio si riproduce l'avviso"},
					{File: "sys/types/types_linux_*.go", Riconosci: "GNU C Library", UnoSolo: true, Cosa: avvisoGlibc},
				},
				Esclusi: []Esclusione{
					{File: "testdata/nsz.repo.hu/libc-test/COPYRIGHT", Motivo: "dati dei test del modulo"},
					{File: "testdata/nsz.repo.hu/libc-test/src/math/crlibm/COPYING", Motivo: "dati dei test del modulo"},
				}},
			{Percorso: "modernc.org/mathutil", Versione: "v1.7.1", Licenza: "BSD-3-Clause", Titolari: []string{"The mathutil Authors"},
				Esclusi: []Esclusione{{File: "mersenne/LICENSE", Motivo: "il pacchetto mersenne non è nel programma", SeLinkato: "modernc.org/mathutil/mersenne"}}},
			{Percorso: "modernc.org/memory", Versione: "v1.12.1", Licenza: "BSD-3-Clause", Titolari: []string{"The Memory Authors", "Evan Shaw"},
				Contiene: []string{"parti di Go (BSD-3-Clause, LICENSE-GO) e di mmap-go (BSD-3-Clause, LICENSE-MMAP-GO)"},
				Esclusi:  []Esclusione{{File: "LICENSE-LOGO", Motivo: "riguarda logo.png, che non è nel programma"}}},
			{Percorso: "modernc.org/sqlite", Versione: "v1.61.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Sqlite Authors", "The Go Authors"},
				Contiene: []string{"SQLite, pubblico dominio: tradotta in Go (pacchetto lib); testo in LICENSE-SQLITE"},
				Esclusi: []Esclusione{
					{File: "LICENSE-3RD-PARTY.md", Motivo: "riassume l'intero grafo dei moduli di modernc.org/sqlite; i componenti linkati qui hanno ciascuno la sua voce in questo file"},
					{File: "LICENSE-SQLITE_VEC", Motivo: "l'estensione sqlite-vec non è nel programma", SeLinkato: "modernc.org/sqlite/vec"},
				}},
		},
		FileTerzi: []FileDiTerzi{
			{File: "internal/pdf/caratteri/DejaVuSans.ttf", Componente: "DejaVu Sans", Versione: "2.37",
				Licenza: "LicenseRef-DejaVu-Bitstream-Vera", Fonte: "https://dejavu-fonts.github.io/",
				SHA256: "abdc775b21b1bc470d50c97e790d276f2054b7504e56e5bd3e64f48d68582322", TestoLicenza: "internal/pdf/caratteri/LICENSE"},
			{File: "internal/pdf/caratteri/DejaVuSans-Bold.ttf", Componente: "DejaVu Sans Bold", Versione: "2.37",
				Licenza: "LicenseRef-DejaVu-Bitstream-Vera", Fonte: "https://dejavu-fonts.github.io/",
				SHA256: "0d977336a6d5fba34eab8e3199eb218327161b5143749f802982c2bc34df0c96", TestoLicenza: "internal/pdf/caratteri/LICENSE"},
			{File: "internal/web/statici/jsqr.min.js", Componente: "jsQR", Versione: "1.4.0",
				Licenza: "Apache-2.0", Fonte: "https://github.com/cozmo/jsQR",
				SHA256: "bc40c8a15196236b2314db0856f72ca0b49980cd5413b8c852a7349f5fee0859", TestoLicenza: "internal/web/statici/LICENSE-jsqr.txt"},
		},
		FileNostri: []string{
			"internal/db/migrazioni/*.sql",
			"internal/web/pagine/*.html",
			"internal/web/statici/app.css",
			"internal/web/statici/app.js",
			"internal/web/statici/demo.css",
			"internal/web/statici/icon-192.png",
			"internal/web/statici/icon-512.png",
			"internal/web/statici/privacy.css",
			"internal/web/statici/processore-audio.js",
			"internal/web/statici/pwa.js",
			"internal/web/statici/settings-tabs.css",
			"internal/web/statici/sw.js",
			"internal/web/statici/tema.js",
			"internal/importer/testdata/standalone-go-baseline-oggetti.json",
			"internal/modelli/catalogo.json",
			"bench/modello/*.jsonl", // dettati inventati del banco del modello (slice 205: dentro il binario)
		},
		Programmi: []ProgrammaSeparato{{
			Nome:    "llama.cpp (llama-server)",
			Licenza: "MIT",
			Fonte:   "https://github.com/ggml-org/llama.cpp",
			Uso: "Programma separato, avviato da GestRip come processo a sé per l'estrazione dei campi " +
				"(/opt/gestrip/current/llama-server). Non è nel repo né nel programma gestrip: si " +
				"installa a parte.",
			Testo: testoLlamaCpp,
		}},
		Python: []ProgrammaPython{programmaBERT},
		// Slice 209 (D-213): lo strumento che crea la chiave e firma i pacchetti. Non entra in gestrip e non si
		// distribuisce; golang.org/x/term (BSD-3-Clause, letta dal LICENSE del modulo) è linkato solo qui.
		Strumenti: []StrumentoGo{{
			Pacchetto: "./tools/pacchetto",
			Uso: "Programma del repo per chi firma gli aggiornamenti (crea la chiave, crea e firma i pacchetti). " +
				"Non è nel programma gestrip e non si distribuisce con GestRip: si compila dal repo.",
			Moduli: []VoceModulo{
				{Percorso: "aead.dev/minisign", Versione: "v0.4.0", Licenza: "MIT", Titolari: []string{"Andreas Auernhammer"}},
				{Percorso: "golang.org/x/crypto", Versione: "v0.56.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
				{Percorso: "golang.org/x/sys", Versione: "v0.49.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
				{Percorso: "golang.org/x/term", Versione: "v0.47.0", Licenza: "BSD-3-Clause", Titolari: []string{"The Go Authors"}},
			},
		}},
	}
}

// programmaBERT è tools/bert-ner (slice 220, D-212): tutti i pacchetti che torch e transformers si portano
// dietro su Linux (chiusura delle Requires-Dist). Licenze lette il 18/12/2026 dai metadati del venv
// dell'addestramento (~/ft-gestrip/venv di pc-fisso: License-Expression, License, classificatori) e dai file
// di licenza delle dist-info; per le librerie NVIDIA la licenza proprietaria come la dichiarano i metadati.
var programmaBERT = ProgrammaPython{
	Nome:      "programma BERT",
	Cartella:  "tools/bert-ner",
	Requisiti: "tools/bert-ner/requirements.txt",
	Uso: "Programma Python separato (servi.py) che serve il modello BERT NER dei dettati al Go nel formato " +
		"corto. Non è nel programma gestrip né nell'installazione: i pacchetti li installa pip dal " +
		"requirements.txt, ciascuno con il suo file di licenza, e i pesi addestrati non sono nel repo. Su " +
		"Linux torch porta con sé le librerie CUDA di NVIDIA (pacchetti nvidia-*-cu12, cuda-*), con la " +
		"loro licenza proprietaria; servi.py usa solo la CPU.",
	Pacchetti: []PacchettoPython{
		{Nome: "annotated-doc", Versione: "0.0.5", Licenza: "MIT", Fonte: "https://pypi.org/project/annotated-doc/"},
		{Nome: "anyio", Versione: "4.15.1", Licenza: "MIT", Fonte: "https://pypi.org/project/anyio/"},
		{Nome: "click", Versione: "8.5.0", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/click/"},
		{Nome: "cuda-bindings", Versione: "12.9.7", Licenza: "LicenseRef-NVIDIA-SOFTWARE-LICENSE", Fonte: "https://pypi.org/project/cuda-bindings/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "cuda-pathfinder", Versione: "1.6.0", Licenza: "Apache-2.0", Fonte: "https://pypi.org/project/cuda-pathfinder/"},
		{Nome: "cuda-toolkit", Versione: "12.8.1", Licenza: "non dichiarata", Fonte: "https://pypi.org/project/cuda-toolkit/", Nota: "meta-pacchetto NVIDIA senza codice né file di licenza: porta solo le librerie nvidia-*-cu12"},
		{Nome: "filelock", Versione: "3.32.3", Licenza: "MIT", Fonte: "https://pypi.org/project/filelock/"},
		{Nome: "fsspec", Versione: "2026.7.0", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/fsspec/"},
		{Nome: "h11", Versione: "0.16.0", Licenza: "MIT", Fonte: "https://pypi.org/project/h11/"},
		{Nome: "hf-xet", Versione: "1.7.0", Licenza: "Apache-2.0", Fonte: "https://pypi.org/project/hf-xet/"},
		{Nome: "httpcore2", Versione: "2.16.0", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/httpcore2/"},
		{Nome: "httpx2", Versione: "2.16.0", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/httpx2/"},
		{Nome: "huggingface-hub", Versione: "2.3.0", Licenza: "Apache-2.0", Fonte: "https://pypi.org/project/huggingface-hub/"},
		{Nome: "idna", Versione: "3.20", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/idna/"},
		{Nome: "jinja2", Versione: "3.1.6", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/jinja2/", Nota: "metadati: classificatore BSD; LICENSE.txt a tre clausole"},
		{Nome: "markdown-it-py", Versione: "4.2.0", Licenza: "MIT", Fonte: "https://pypi.org/project/markdown-it-py/"},
		{Nome: "markupsafe", Versione: "3.0.3", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/markupsafe/"},
		{Nome: "mdurl", Versione: "0.1.2", Licenza: "MIT", Fonte: "https://pypi.org/project/mdurl/"},
		{Nome: "mpmath", Versione: "1.3.0", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/mpmath/", Nota: "metadati: BSD; LICENSE a tre clausole"},
		{Nome: "networkx", Versione: "3.6.1", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/networkx/"},
		{Nome: "numpy", Versione: "2.5.4", Licenza: "BSD-3-Clause AND 0BSD AND MIT AND Zlib AND CC0-1.0", Fonte: "https://pypi.org/project/numpy/"},
		{Nome: "nvidia-cublas-cu12", Versione: "12.8.4.1", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cublas-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cuda-cupti-cu12", Versione: "12.8.90", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cuda-cupti-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cuda-nvrtc-cu12", Versione: "12.8.93", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cuda-nvrtc-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cuda-runtime-cu12", Versione: "12.8.90", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cuda-runtime-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cudnn-cu12", Versione: "9.19.0.56", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cudnn-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cufft-cu12", Versione: "11.3.3.83", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cufft-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cufile-cu12", Versione: "1.13.1.3", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cufile-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-curand-cu12", Versione: "10.3.9.90", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-curand-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cusolver-cu12", Versione: "11.7.3.90", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cusolver-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cusparse-cu12", Versione: "12.5.8.93", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cusparse-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-cusparselt-cu12", Versione: "0.7.1", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-cusparselt-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-nccl-cu12", Versione: "2.28.9", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-nccl-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-nvjitlink-cu12", Versione: "12.8.93", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-nvjitlink-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-nvshmem-cu12", Versione: "3.4.5", Licenza: "LicenseRef-NVIDIA-Proprietary", Fonte: "https://pypi.org/project/nvidia-nvshmem-cu12/", Nota: "proprietaria NVIDIA, come dichiarata nei metadati"},
		{Nome: "nvidia-nvtx-cu12", Versione: "12.8.90", Licenza: "Apache-2.0", Fonte: "https://pypi.org/project/nvidia-nvtx-cu12/", Nota: "metadati: License «Apache 2.0» (testo Apache nel License.txt), ma classificatore Other/Proprietary License"},
		{Nome: "packaging", Versione: "26.3", Licenza: "Apache-2.0 OR BSD-2-Clause", Fonte: "https://pypi.org/project/packaging/"},
		{Nome: "pygments", Versione: "2.21.0", Licenza: "BSD-2-Clause", Fonte: "https://pypi.org/project/pygments/"},
		{Nome: "pyyaml", Versione: "6.0.3", Licenza: "MIT", Fonte: "https://pypi.org/project/pyyaml/"},
		{Nome: "regex", Versione: "2026.9.29", Licenza: "Apache-2.0 AND CNRI-Python", Fonte: "https://pypi.org/project/regex/"},
		{Nome: "rich", Versione: "15.0.0", Licenza: "MIT", Fonte: "https://pypi.org/project/rich/"},
		{Nome: "safetensors", Versione: "0.8.0", Licenza: "Apache-2.0", Fonte: "https://pypi.org/project/safetensors/"},
		{Nome: "setuptools", Versione: "78.1.0", Licenza: "MIT", Fonte: "https://pypi.org/project/setuptools/"},
		{Nome: "shellingham", Versione: "1.5.4", Licenza: "ISC", Fonte: "https://pypi.org/project/shellingham/"},
		{Nome: "sympy", Versione: "1.14.0", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/sympy/", Nota: "metadati: BSD; LICENSE a tre clausole"},
		{Nome: "tokenizers", Versione: "0.23.3", Licenza: "Apache-2.0", Fonte: "https://pypi.org/project/tokenizers/"},
		{Nome: "torch", Versione: "2.11.0", Licenza: "BSD-3-Clause", Fonte: "https://pypi.org/project/torch/", Nota: "nel venv la build 2.11.0+cu128"},
		{Nome: "tqdm", Versione: "4.70.1", Licenza: "MPL-2.0 AND MIT", Fonte: "https://pypi.org/project/tqdm/"},
		{Nome: "transformers", Versione: "5.20.2", Licenza: "Apache-2.0", Fonte: "https://pypi.org/project/transformers/"},
		{Nome: "triton", Versione: "3.6.0", Licenza: "MIT", Fonte: "https://pypi.org/project/triton/"},
		{Nome: "truststore", Versione: "0.10.5", Licenza: "MIT", Fonte: "https://pypi.org/project/truststore/"},
		{Nome: "typer", Versione: "0.27.3", Licenza: "MIT", Fonte: "https://pypi.org/project/typer/"},
		{Nome: "typing-extensions", Versione: "4.16.0", Licenza: "PSF-2.0", Fonte: "https://pypi.org/project/typing-extensions/"},
	},
	Modelli: []ModelloDiTerzi{{
		Nome:    "dbmdz/bert-base-italian-xxl-cased",
		Licenza: "MIT",
		Fonte:   "https://huggingface.co/dbmdz/bert-base-italian-xxl-cased",
		Verifica: "scheda del modello su Hugging Face («license: mit» nel README e nei metadati " +
			"dell'API), letta il 18/12/2026; autore: MDZ Digital Library team (dbmdz), Bayerische Staatsbibliothek",
		Uso: "modello base da cui è addestrato il BERT NER dei dettati; i pesi addestrati non sono nel repo",
	}},
}

// avvisoGlibc spiega gli avvisi LGPL delle intestazioni di glibc che modernc.org/libc traduce in Go.
const avvisoGlibc = "intestazioni di glibc tradotte in Go, LGPL-2.1-or-later: solo tipi e costanti, che la LGPL-2.1 " +
	"(sezione 5) lascia usare senza obblighi; nel dubbio si riproduce l'avviso"

// testoPatentsLibwebp è il file PATENTS di libwebp al tag v1.6.0, identico byte per byte (l'impronta è nella voce).
const testoPatentsLibwebp = `Additional IP Rights Grant (Patents)
------------------------------------

"These implementations" means the copyrightable works that implement the WebM
codecs distributed by Google as part of the WebM Project.

Google hereby grants to you a perpetual, worldwide, non-exclusive, no-charge,
royalty-free, irrevocable (except as stated in this section) patent license to
make, have made, use, offer to sell, sell, import, transfer, and otherwise
run, modify and propagate the contents of these implementations of WebM, where
such license applies only to those patent claims, both currently owned by
Google and acquired in the future, licensable by Google that are necessarily
infringed by these implementations of WebM. This grant does not include claims
that would be infringed only as a consequence of further modification of these
implementations. If you or your agent or exclusive licensee institute or order
or agree to the institution of patent litigation or any other patent
enforcement activity against any entity (including a cross-claim or
counterclaim in a lawsuit) alleging that any of these implementations of WebM
or any code incorporated within any of these implementations of WebM
constitute direct or contributory patent infringement, or inducement of
patent infringement, then any patent rights granted to you under this License
for these implementations of WebM shall terminate as of the date such
litigation is filed.
`

// testoLlamaCpp è il LICENSE di llama.cpp (identico nelle versioni recenti).
const testoLlamaCpp = `MIT License

Copyright (c) 2023-2026 The ggml authors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`
