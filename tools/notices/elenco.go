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
				Altri: []string{"lib/LICENSE.libwebp"}},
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
				"(/opt/gestrip/current/llama-server). Non è nel repo né nel programma gestrip: lo mette " +
				"l'installazione. Insieme al programma vanno il suo LICENSE e i file della cartella licenses/ " +
				"della versione installata.",
			Testo: testoLlamaCpp,
		}},
	}
}

// avvisoGlibc spiega gli avvisi LGPL delle intestazioni di glibc che modernc.org/libc traduce in Go.
const avvisoGlibc = "intestazioni di glibc tradotte in Go, LGPL-2.1-or-later: solo tipi e costanti, che la LGPL-2.1 " +
	"(sezione 5) lascia usare senza obblighi; nel dubbio si riproduce l'avviso"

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
