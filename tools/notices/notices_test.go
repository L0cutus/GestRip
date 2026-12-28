package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/modelli"
)

const mitFinto = `MIT License

Copyright (c) 2020 Autori di prova

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software, to deal in the Software without restriction.
`

const bsd3Finto = `Copyright (c) 2020 Autori di prova. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:
   * Redistributions in binary form must reproduce the above copyright notice.
   * Neither the name of the authors nor the names of its contributors may be used.
`

func scrivi(t *testing.T, p, testo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(testo), 0o644); err != nil {
		t.Fatal(err)
	}
}

func improntaDi(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// intestazioneCorta è quella dei file di Go e di x/*: rimanda al LICENSE del modulo, già riprodotto.
const intestazioneCorta = `// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

`

// sorgenteConMIT è un file Go con dentro il testo intero di una licenza MIT (come bech32.go di age).
const sorgenteConMIT = `// Copyright (c) 2017 Autore Inventato
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software").
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.

// Package copiato viene da un altro progetto.
package copiato

/*
 * Copyright (c) 2003 Altro Autore Inventato
 * 1. Redistributions of source code must retain the above copyright
 *    notice, this list of conditions and the following disclaimer.
 */
var x = 1 /* commento in coda */
`

// casoDiProva prepara un repo, un modulo e Go finti, coerenti fra loro: Genera deve riuscire.
func casoDiProva(t *testing.T) (Dati, Elenco) {
	t.Helper()
	base := t.TempDir()
	radice, mod, goroot := filepath.Join(base, "repo"), filepath.Join(base, "mod"), filepath.Join(base, "go")
	scrivi(t, filepath.Join(radice, "LICENSE"), "GNU AFFERO GENERAL PUBLIC LICENSE\n")
	scrivi(t, filepath.Join(radice, "statici", "terzi.js"), "contenuto di terzi\n")
	scrivi(t, filepath.Join(radice, "statici", "LICENSE-terzi.txt"), mitFinto)
	scrivi(t, filepath.Join(radice, "statici", "nostro.js"), "nostro\n")
	scrivi(t, filepath.Join(radice, "py", "requirements.txt"), "# commento\npaccuno==1.2.3\nPacc_Due==4.5\n\n")
	scrivi(t, filepath.Join(mod, "LICENSE"), mitFinto)
	scrivi(t, filepath.Join(mod, "sotto", "LICENSE.libx"), bsd3Finto)
	scrivi(t, filepath.Join(mod, "modulo.go"), intestazioneCorta+"package modulo\n")
	scrivi(t, filepath.Join(goroot, "LICENSE"), strings.Replace(bsd3Finto, "Autori di prova", "The Go Authors", 1))
	d := Dati{
		Radice:      radice,
		GoVersione:  "go1.99.0",
		GoLicenze:   []string{filepath.Join(goroot, "LICENSE")},
		Moduli:      []ModuloLinkato{{Percorso: "esempio.invalid/modulo", Versione: "v1.2.3", Dir: mod, Compilati: []string{"modulo.go"}}},
		Pacchetti:   map[string]bool{"esempio.invalid/modulo": true},
		Incorporati: []string{"statici/LICENSE-terzi.txt", "statici/nostro.js", "statici/terzi.js"},
		LicenzeRepo: []string{"LICENSE", "statici/LICENSE-terzi.txt"},
		Catalogo:    modelli.Catalogo{Versione: 1},
	}
	e := Elenco{
		Moduli: []VoceModulo{{Percorso: "esempio.invalid/modulo", Versione: "v1.2.3", Licenza: "MIT", Titolari: []string{"The Go Authors"},
			Contiene: []string{"libx, BSD-3-Clause"}, Altri: []string{"sotto/LICENSE.libx"}}},
		FileTerzi: []FileDiTerzi{{File: "statici/terzi.js", Componente: "Terzi", Versione: "1.0", Licenza: "MIT",
			Fonte: "https://esempio.invalid/terzi", SHA256: improntaDi("contenuto di terzi\n"), TestoLicenza: "statici/LICENSE-terzi.txt"}},
		FileNostri: []string{"statici/nostro.*"},
		Programmi:  []ProgrammaSeparato{{Nome: "programma-ia", Licenza: "MIT", Fonte: "https://esempio.invalid/ia", Uso: "accanto", Testo: mitFinto}},
		Python: []ProgrammaPython{{Nome: "programma py", Cartella: "py", Requisiti: "py/requirements.txt", Uso: "a parte",
			Pacchetti: []PacchettoPython{
				{Nome: "paccuno", Versione: "1.2.3", Licenza: "BSD-3-Clause", Fonte: "https://esempio.invalid/uno"},
				{Nome: "pacc-due", Versione: "4.5", Licenza: "Apache-2.0", Fonte: "https://esempio.invalid/due"},
			},
			Modelli: []ModelloDiTerzi{{Nome: "autore/modello-base", Licenza: "MIT", Fonte: "https://esempio.invalid/modello",
				Verifica: "scheda del modello, 18/12/2026", Uso: "base dell'addestramento"}}}},
	}
	return d, e
}

// erroreCon controlla che Genera fallisca con un messaggio che contiene tutte le parti.
func erroreCon(t *testing.T, d Dati, e Elenco, parti ...string) {
	t.Helper()
	out, err := Genera(d, e)
	if err == nil {
		t.Fatalf("Genera doveva fallire, invece ha prodotto %d byte", len(out))
	}
	for _, p := range parti {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("il messaggio non contiene %q:\n%v", p, err)
		}
	}
}

func TestGeneraCasoCoerente(t *testing.T) {
	d, e := casoDiProva(t)
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	for _, atteso := range []string{
		"AGPL-3.0", "Go 1.99.0", "indirizzo da cui GestRip lo scarica",
		"esempio.invalid/modulo v1.2.3", "Licenza: MIT", "libx, BSD-3-Clause", "sotto/LICENSE.libx",
		"Autori di prova", "statici/terzi.js", "Terzi 1.0", improntaDi("contenuto di terzi\n"),
		"programma-ia", "Il catalogo dei modelli è vuoto",
		"7. programma py (py, non incluso nel binario gestrip)", "paccuno", "1.2.3", "pacc-due", "https://esempio.invalid/due",
		"autore/modello-base", "scheda del modello, 18/12/2026",
	} {
		if !bytes.Contains(out, []byte(atteso)) {
			t.Errorf("manca %q nel file generato", atteso)
		}
	}
	if bytes.Contains(out, []byte("Go go")) {
		t.Error("la versione di Go è scritta con «go» due volte")
	}
	if bytes.Contains(out, []byte("nostro.js")) {
		t.Error("un file nostro non deve comparire fra quelli di terzi")
	}
	// Deterministico: due generazioni uguali.
	if out2, _ := Genera(d, e); !bytes.Equal(out, out2) {
		t.Error("due generazioni danno file diversi")
	}
}

func TestModuloLinkatoSenzaVoce(t *testing.T) {
	d, e := casoDiProva(t)
	d.Moduli = append(d.Moduli, ModuloLinkato{Percorso: "esempio.invalid/nuovo", Versione: "v0.1.0", Dir: d.Moduli[0].Dir})
	erroreCon(t, d, e, "esempio.invalid/nuovo", "tools/notices/elenco.go")
}

func TestVersioneDelModuloCambiata(t *testing.T) {
	d, e := casoDiProva(t)
	d.Moduli[0].Versione = "v1.3.0"
	erroreCon(t, d, e, "esempio.invalid/modulo", "v1.3.0", "v1.2.3", "ricontrolla la licenza")
}

func TestVoceDiUnModuloNonPiuLinkato(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli = append(e.Moduli, VoceModulo{Percorso: "esempio.invalid/vecchio", Versione: "v1.0.0", Licenza: "MIT"})
	erroreCon(t, d, e, "esempio.invalid/vecchio", "non è più")
}

func TestLicenzaDichiarataDiversaDalTesto(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli[0].Licenza = "Apache-2.0"
	erroreCon(t, d, e, "esempio.invalid/modulo", "Apache-2.0", "MIT")
}

func TestFileDiLicenzaNelModuloNonClassificato(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Moduli[0].Dir, "altro", "COPYING"), bsd3Finto)
	erroreCon(t, d, e, "altro/COPYING", "Altri", "Esclusi")
}

func TestEsclusioneDiUnPacchettoOraLinkato(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Moduli[0].Dir, "vec", "LICENSE"), mitFinto)
	e.Moduli[0].Esclusi = []Esclusione{{File: "vec/LICENSE", Motivo: "non linkato", SeLinkato: "esempio.invalid/modulo/vec"}}
	if _, err := Genera(d, e); err != nil {
		t.Fatalf("con il pacchetto non linkato l'esclusione vale: %v", err)
	}
	d.Pacchetti["esempio.invalid/modulo/vec"] = true
	erroreCon(t, d, e, "vec/LICENSE", "esempio.invalid/modulo/vec")
}

func TestFileIncorporatoNonClassificato(t *testing.T) {
	d, e := casoDiProva(t)
	d.Incorporati = append(d.Incorporati, "statici/libreria.min.js")
	erroreCon(t, d, e, "statici/libreria.min.js", "FileTerzi", "FileNostri")
}

func TestFileDiTerziCambiato(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "statici", "terzi.js"), "versione nuova\n")
	erroreCon(t, d, e, "statici/terzi.js", "impronta")
}

func TestFileDiTerziNonPiuIncorporato(t *testing.T) {
	d, e := casoDiProva(t)
	d.Incorporati = []string{"statici/LICENSE-terzi.txt", "statici/nostro.js"}
	erroreCon(t, d, e, "statici/terzi.js", "non è più")
}

func TestFileDiLicenzaNelRepoSenzaVoce(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "docs", "COPYING-altro"), mitFinto)
	d.LicenzeRepo = append(d.LicenzeRepo, "docs/COPYING-altro")
	erroreCon(t, d, e, "docs/COPYING-altro", "FileTerzi")
}

// Il catalogo dei modelli oggi è vuoto (D-198): il controllo deve valere anche con delle voci.
func TestCatalogoConModelli(t *testing.T) {
	d, e := casoDiProva(t)
	d.Catalogo.Modelli = []modelli.Voce{
		{Nome: "estrattore-0.8b", File: "estrattore-0.8b.gguf", URL: "https://esempio.invalid/e.gguf", Dimensione: 1, SHA256: strings.Repeat("a", 64), Licenza: "Apache-2.0"},
		{Nome: "trascrittore", File: "trascrittore.bin", URL: "https://esempio.invalid/t.bin", Dimensione: 1, SHA256: strings.Repeat("b", 64), Licenza: "MIT"},
	}
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	for _, atteso := range []string{"estrattore-0.8b", "estrattore-0.8b.gguf", "https://esempio.invalid/e.gguf", "Apache-2.0", "trascrittore", "trascrittore.bin"} {
		if !bytes.Contains(out, []byte(atteso)) {
			t.Errorf("manca %q nella sezione dei modelli", atteso)
		}
	}
	if bytes.Contains(out, []byte("Il catalogo dei modelli è vuoto")) {
		t.Error("con dei modelli il catalogo non è vuoto")
	}
	// Una voce senza licenza non passa (il catalogo vero la rifiuta già, qui si ricontrolla).
	d.Catalogo.Modelli[1].Licenza = ""
	erroreCon(t, d, e, "trascrittore", "licenza")
}

// TestFileNelRepoAggiornato confronta THIRD_PARTY_NOTICES con quello generato dallo stato vero:
// moduli linkati in gestrip (CGO_ENABLED=0, -tags nodynamic), file incorporati, catalogo.
func TestFileNelRepoAggiornato(t *testing.T) {
	radice, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	nonInCache(t, radice)
	d, err := Raccogli(radice)
	if err != nil {
		t.Fatal(err)
	}
	// I file di licenza del repo si raccolgono davvero: senza, un LICENSE nuovo non fermerebbe niente.
	for _, f := range append([]string{"LICENSE"}, testiDeiFileTerzi(elencoDelRepo())...) {
		if !slices.Contains(d.LicenzeRepo, f) {
			t.Errorf("Raccogli non trova il file di licenza %s del repo (trovati: %v)", f, d.LicenzeRepo)
		}
	}
	atteso, err := Genera(d, elencoDelRepo())
	if err != nil {
		t.Fatal(err)
	}
	if len(atteso) == 0 {
		t.Fatal("il file generato è vuoto")
	}
	nelRepo, err := os.ReadFile(filepath.Join(radice, NomeFile))
	if err != nil {
		t.Fatalf("%v: generalo con `go run ./tools/notices` dalla radice del repo", err)
	}
	if !bytes.Equal(nelRepo, atteso) {
		t.Fatalf("%s non è aggiornato (%s): rigenera con `go run ./tools/notices` dalla radice del repo e committalo",
			NomeFile, primaDifferenza(nelRepo, atteso))
	}
}

func TestTestoDiLicenzaNelSorgenteNonClassificato(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Moduli[0].Dir, "copiato", "copiato.go"), sorgenteConMIT)
	d.Moduli[0].Compilati = append(d.Moduli[0].Compilati, "copiato/copiato.go")
	erroreCon(t, d, e, "copiato/copiato.go", "Sorgenti", "tools/notices/elenco.go")
}

func TestTestoDiLicenzaNelSorgenteRiprodotto(t *testing.T) {
	d, e := casoDiProva(t)
	for _, f := range []string{"copiato/copiato_amd64.go", "copiato/copiato_arm64.go"} {
		scrivi(t, filepath.Join(d.Moduli[0].Dir, filepath.FromSlash(f)), sorgenteConMIT)
		d.Moduli[0].Compilati = append(d.Moduli[0].Compilati, f)
	}
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{
		{File: "copiato/copiato_*.go", Riconosci: "2017 Autore Inventato", Cosa: "codice copiato, MIT e BSD-2-Clause"},
		{File: "copiato/copiato_*.go", Riconosci: "Altro Autore", Cosa: "parte BSD"},
	}
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	for _, atteso := range []string{"copiato/copiato_*.go", "codice copiato, MIT e BSD-2-Clause",
		"Copyright (c) 2017 Autore Inventato", "this permission notice shall be included in",
		"Copyright (c) 2003 Altro Autore Inventato"} {
		if !bytes.Contains(out, []byte(atteso)) {
			t.Errorf("manca %q", atteso)
		}
	}
	// Lo stesso testo in due file (una copia per architettura) si scrive una volta sola.
	if n := bytes.Count(out, []byte("2017 Autore Inventato\n")); n != 1 {
		t.Errorf("il testo MIT compare %d volte, atteso 1", n)
	}
	if bytes.Contains(out, []byte("Package copiato")) || bytes.Contains(out, []byte("commento in coda")) {
		t.Error("si riproducono solo i commenti con il testo di una licenza")
	}
}

func TestTestoDiLicenzaNelSorgenteEscluso(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Moduli[0].Dir, "copiato", "copiato.go"), sorgenteConMIT)
	d.Moduli[0].Compilati = append(d.Moduli[0].Compilati, "copiato/copiato.go")
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{
		{File: "copiato/copiato.go", Riconosci: "2017 Autore", Cosa: "x", Escluso: "motivo di prova"},
		{File: "copiato/copiato.go", Riconosci: "Altro Autore", Cosa: "y", Escluso: "motivo di prova"},
	}
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("motivo di prova")) || bytes.Contains(out, []byte("Autore Inventato")) {
		t.Error("un sorgente escluso si nomina con il motivo, senza il testo")
	}
}

func TestSorgenteElencatoSenzaPiuIlTesto(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{{File: "modulo.go", Cosa: "x"}}
	erroreCon(t, d, e, "modulo.go", "non ha più")
}

func TestFileIncorporatoDaUnModulo(t *testing.T) {
	d, e := casoDiProva(t)
	d.Moduli[0].Incorporati = []string{"dati/tabella.bin"}
	erroreCon(t, d, e, "esempio.invalid/modulo", "dati/tabella.bin", "Incorporati")
	e.Moduli[0].Incorporati = []string{"dati/tabella.bin"}
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("dati/tabella.bin")) {
		t.Error("il file incorporato dal modulo va nominato nella sua voce")
	}
	d.Moduli[0].Incorporati = nil
	erroreCon(t, d, e, "dati/tabella.bin", "non è più")
}

func TestGoSenzaFileDiLicenza(t *testing.T) {
	dir := t.TempDir()
	scrivi(t, filepath.Join(dir, "LICENSE"), bsd3Finto)
	if _, err := licenzeDiGo(dir); err == nil || !strings.Contains(err.Error(), "PATENTS") {
		t.Errorf("senza PATENTS serve un errore che lo nomina, invece: %v", err)
	}
	scrivi(t, filepath.Join(dir, "PATENTS"), "patents\n")
	if l, err := licenzeDiGo(dir); err != nil || len(l) != 2 {
		t.Errorf("con LICENSE e PATENTS: %v %v", l, err)
	}
	d, e := casoDiProva(t)
	d.GoLicenze = nil
	erroreCon(t, d, e, "LICENSE e PATENTS della toolchain")
}

// Un file con due licenze in due commenti: ogni commento va alla voce che lo riconosce.
func TestSorgenteConDueLicenzeInDueCommenti(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Moduli[0].Dir, "copiato", "copiato.go"), sorgenteConMIT)
	d.Moduli[0].Compilati = append(d.Moduli[0].Compilati, "copiato/copiato.go")
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{{File: "copiato/copiato.go", Riconosci: "2017 Autore Inventato", Cosa: "parte MIT"}}
	erroreCon(t, d, e, "copiato/copiato.go", "Altro Autore Inventato")
	e.Moduli[0].Sorgenti = append(e.Moduli[0].Sorgenti,
		SorgenteConLicenza{File: "copiato/copiato.go", Riconosci: "Altro Autore", Cosa: "parte BSD"})
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("parte MIT ---\n\nCopyright (c) 2017")) || !bytes.Contains(out, []byte("parte BSD ---\n\nCopyright (c) 2003")) {
		t.Error("ogni commento deve stare sotto la sua voce")
	}
}

// Gli avvisi ripetuti (glibc) si riportano una volta, con il numero degli altri.
func TestSorgenteUnoSolo(t *testing.T) {
	d, e := casoDiProva(t)
	for i, anni := range []string{"1991-2020", "1996-2020", "2002-2020"} {
		f := fmt.Sprintf("tipi/tipi_%d.go", i)
		scrivi(t, filepath.Join(d.Moduli[0].Dir, filepath.FromSlash(f)),
			"// Copyright (C) "+anni+" Fondazione Inventata.\n// This file is part of the GNU C Library.\n// under the terms of the GNU Lesser General Public License.\npackage tipi\n")
		d.Moduli[0].Compilati = append(d.Moduli[0].Compilati, f)
	}
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{{File: "tipi/tipi_*.go", Riconosci: "GNU C Library", UnoSolo: true, Cosa: "intestazioni"}}
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(out, []byte("Fondazione Inventata")) != 1 || !bytes.Contains(out, []byte("altri 2 avvisi")) {
		t.Error("serve un solo avviso con il numero degli altri")
	}
}

// nonInCache fa entrare nella chiave della cache di go test tutto il repo. La cache conosce solo i
// file e le variabili d'ambiente letti dal processo del test: non vede quello che legge go list né
// i file nuovi (misurato: con un LICENSE nuovo in una sottocartella il test restava «(cached)»).
// Un file nuovo nella radice invece rifà il test anche senza questa funzione: per lanciare go e git
// con c.Dir = radice, os.StartProcess fa os.Stat della radice, che entra nella chiave con la sua
// data, e la data della cartella cambia quando ci si aggiunge un file. Le sottocartelle no. Qui il test
// guarda ogni file che git potrebbe committare (dimensione e data entrano nella chiave) e legge ogni
// sua cartella (l'elenco dei nomi entra nella chiave): un file cambiato o nuovo rifà il test.
func nonInCache(t *testing.T, radice string) {
	t.Helper()
	c := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	c.Dir = radice
	out, err := c.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	cartelle := map[string]bool{".": true}
	for f := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		if f == "" {
			continue
		}
		_, _ = os.Stat(filepath.Join(radice, filepath.FromSlash(f))) // un file tracciato può mancare dal disco
		for d := path.Dir(f); !cartelle[d]; d = path.Dir(d) {
			cartelle[d] = true
		}
	}
	for d := range cartelle {
		_, _ = os.ReadDir(filepath.Join(radice, filepath.FromSlash(d)))
	}
}

// aggiungiSorgente scrive un file compilato del modulo finto.
func aggiungiSorgente(t *testing.T, d *Dati, f, testo string) {
	t.Helper()
	scrivi(t, filepath.Join(d.Moduli[0].Dir, filepath.FromSlash(f)), testo)
	d.Moduli[0].Compilati = append(d.Moduli[0].Compilati, f)
}

// Un'attribuzione di una riga non ha le frasi di una licenza: la prende il controllo dei titolari.
func TestCopyrightDiUnaRigaConTitolareNonAtteso(t *testing.T) {
	d, e := casoDiProva(t)
	aggiungiSorgente(t, &d, "copiato/uno.go", "// Copyright (c) 2015 Mario Inventato. MIT License\npackage copiato\n")
	erroreCon(t, d, e, "copiato/uno.go", "Mario Inventato", "Titolari", "Sorgenti")

	// Un titolare atteso deve comparire in un testo di licenza riprodotto.
	e.Moduli[0].Titolari = append(e.Moduli[0].Titolari, "Mario Inventato")
	erroreCon(t, d, e, "Mario Inventato", "testi di licenza")

	// Coperto da un file di licenza del modulo: titolare atteso.
	scrivi(t, filepath.Join(d.Moduli[0].Dir, "LICENSE-UNO"), strings.Replace(mitFinto, "Autori di prova", "Mario Inventato", 1))
	if _, err := Genera(d, e); err != nil {
		t.Fatalf("con il titolare atteso: %v", err)
	}

	// Oppure coperto da una voce Sorgenti, che lo riproduce.
	e.Moduli[0].Titolari = []string{"The Go Authors"}
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{{File: "copiato/uno.go", Riconosci: "Mario Inventato", Cosa: "attribuzione MIT"}}
	out, err := Genera(d, e)
	if err != nil {
		t.Fatalf("con la voce Sorgenti: %v", err)
	}
	if !bytes.Contains(out, []byte("Copyright (c) 2015 Mario Inventato. MIT License")) {
		t.Error("la riga coperta da Sorgenti va riprodotta")
	}
}

func TestTitolareAttesoNonPiuTrovato(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli[0].Titolari = append(e.Moduli[0].Titolari, "Autori Spariti")
	erroreCon(t, d, e, "Autori Spariti", "Titolari")
}

// Le varianti X11/Unicode della MIT non dicono «shall be included».
func TestFraseX11(t *testing.T) {
	d, e := casoDiProva(t)
	aggiungiSorgente(t, &d, "copiato/x11.go", `// Permission to deal in the Software is granted, provided that the above
// copyright notice(s) and this permission notice appear in all copies.
package copiato
`)
	erroreCon(t, d, e, "copiato/x11.go", "Sorgenti")
}

func avvisoGNU(anni, licenza, versione string) string {
	return "// Copyright (C) " + anni + " Fondazione Inventata.\n// This file is part of the GNU C Library.\n// under the terms of the " +
		licenza + " as published; either version " + versione + " of the License.\npackage tipi\n"
}

// UnoSolo non deve nascondere un avviso con un'altra licenza o un'altra versione.
func TestUnoSoloConTestiDiversi(t *testing.T) {
	for _, caso := range []struct{ nome, licenza, versione string }{
		{"altra versione", "GNU Lesser General Public License", "3"},
		{"altra licenza", "GNU General Public License", "2.1"},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			d, e := casoDiProva(t)
			aggiungiSorgente(t, &d, "tipi/tipi_0.go", avvisoGNU("1991-2020", "GNU Lesser General Public License", "2.1"))
			aggiungiSorgente(t, &d, "tipi/tipi_1.go", avvisoGNU("1996-2020", "GNU Lesser General Public License", "2.1"))
			e.Moduli[0].Sorgenti = []SorgenteConLicenza{{File: "tipi/tipi_*.go", Riconosci: "GNU C Library", UnoSolo: true, Cosa: "intestazioni"}}
			if _, err := Genera(d, e); err != nil {
				t.Fatalf("avvisi uguali a meno degli anni: %v", err)
			}
			aggiungiSorgente(t, &d, "tipi/tipi_2.go", avvisoGNU("2002-2020", caso.licenza, caso.versione))
			erroreCon(t, d, e, "tipi/tipi_*.go", "UnoSolo")
		})
	}
}

// Una voce senza Riconosci non può raccogliere licenze diverse senza dirlo.
func TestVoceSenzaRiconosciConLicenzeDiverse(t *testing.T) {
	d, e := casoDiProva(t)
	aggiungiSorgente(t, &d, "copiato/a.go", "// Copyright (c) 2015 Mario Inventato\n// The above copyright notice and this permission notice shall be included.\npackage copiato\n")
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{{File: "copiato/*.go", Cosa: "codice copiato"}}
	if _, err := Genera(d, e); err != nil {
		t.Fatalf("una licenza sola: %v", err)
	}
	aggiungiSorgente(t, &d, "copiato/b.go", "// Copyright (c) 2016 Lucia Inventata\n// Redistributions of source code must retain the above copyright notice.\npackage copiato\n")
	erroreCon(t, d, e, "copiato/*.go", "Riconosci")
}

func TestSchemaMalformato(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli[0].Sorgenti = []SorgenteConLicenza{{File: "copiato/[", Cosa: "x"}}
	erroreCon(t, d, e, "copiato/[", "schema")
	// Con uno schema malformato ci si ferma lì: niente messaggi a cascata sulla stessa voce.
	if _, err := Genera(d, e); err != nil && strings.Contains(err.Error(), "non ha più un testo") {
		t.Errorf("con lo schema malformato non serve dire che la voce non trova testi:\n%v", err)
	}
	d, e = casoDiProva(t)
	e.FileNostri = append(e.FileNostri, "statici/[")
	erroreCon(t, d, e, "statici/[", "schema")
}

// testiDeiFileTerzi dà i file con i testi di licenza dei file di terzi dell'elenco.
func testiDeiFileTerzi(e Elenco) []string {
	var out []string
	for _, t := range e.FileTerzi {
		out = append(out, t.TestoLicenza)
	}
	return out
}

// Ogni frase di frasiDiLicenza va riconosciuta da sola, in un testo vero (a capo e maiuscole non contano).
func TestFrasiDiLicenza(t *testing.T) {
	casi := map[string]string{
		"permission notice shall be included":           "The above copyright notice and this permission notice shall be included in\nall copies or substantial portions of the Software.",
		"redistributions of source code must retain":    "1. Redistributions of source code must retain the above copyright\n   notice, this list of conditions and the following disclaimer.",
		"redistributions in binary form must reproduce": "2. Redistributions in binary form must reproduce the above copyright\n   notice in the documentation.",
		"permission to use, copy, modify":               "Permission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted.",
		"this permission notice appear":                 "provided that the above copyright notice(s) and this permission notice\nappear in all copies of the Software.",
		"permission notice are preserved":               "provided the copyright notice and this permission notice are preserved\non all copies.",
		"licensed under the apache license":             "Licensed under the Apache License, Version 2.0 (the \"License\");",
		"gnu general public license":                    "under the terms of the GNU General Public License as published by",
		"gnu lesser general public license":             "under the terms of the GNU Lesser General Public License as published by",
		"gnu library general public license":            "under the terms of the GNU Library General Public License as published by",
		"mozilla public license":                        "This Source Code Form is subject to the terms of the Mozilla Public\nLicense, v. 2.0.",
		"spdx-license-identifier":                       "SPDX-License-Identifier: MIT",
	}
	if len(casi) != len(frasiDiLicenza) {
		t.Errorf("frasiDiLicenza ha %d frasi, il test %d: aggiungi un caso per ogni frase nuova", len(frasiDiLicenza), len(casi))
	}
	for frase, testo := range casi {
		if !slices.Contains(frasiTrovate(testo), frase) {
			t.Errorf("la frase %q non è riconosciuta in %q (trovate: %v)", frase, testo, frasiTrovate(testo))
		}
	}
}

// Un testo MIT nei commenti senza nessuna riga Copyright va fermato per la frase, non per il titolare.
func TestTestoMITSenzaCopyright(t *testing.T) {
	d, e := casoDiProva(t)
	aggiungiSorgente(t, &d, "copiato/mit.go", `// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software. The above copyright notice and this permission notice shall
// be included in all copies or substantial portions of the Software.
package copiato
`)
	erroreCon(t, d, e, "copiato/mit.go", "contiene il testo di una licenza")
}

// Un titolare atteso che sta nei testi di licenza ma in nessun file compilato va tolto.
func TestTitolareNeiTestiMaNonNeiSorgenti(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli[0].Titolari = append(e.Moduli[0].Titolari, "Autori di prova")
	erroreCon(t, d, e, "Autori di prova", "non compare più nei file compilati")
}

// I moduli escono in ordine di percorso anche se arrivano in un altro ordine.
func TestModuliInOrdine(t *testing.T) {
	d, e := casoDiProva(t)
	altro := filepath.Join(filepath.Dir(d.Moduli[0].Dir), "primo")
	scrivi(t, filepath.Join(altro, "LICENSE"), mitFinto)
	scrivi(t, filepath.Join(altro, "primo.go"), "package primo\n")
	d.Moduli = append(d.Moduli, ModuloLinkato{Percorso: "aaa.invalid/primo", Versione: "v0.1.0", Dir: altro, Compilati: []string{"primo.go"}})
	d.Pacchetti["aaa.invalid/primo"] = true
	e.Moduli = append(e.Moduli, VoceModulo{Percorso: "aaa.invalid/primo", Versione: "v0.1.0", Licenza: "MIT"})
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	a, b := bytes.Index(out, []byte("aaa.invalid/primo v0.1.0")), bytes.Index(out, []byte("esempio.invalid/modulo v1.2.3"))
	if a < 0 || b < 0 || a > b {
		t.Errorf("i moduli devono uscire in ordine di percorso (aaa.invalid/primo a %d, esempio.invalid/modulo a %d)", a, b)
	}
}

func TestFileEsclusoCheNonCePiu(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli[0].Esclusi = []Esclusione{{File: "vecchio/LICENSE", Motivo: "non serve"}}
	erroreCon(t, d, e, "vecchio/LICENSE", "non c'è più")
}

func TestFileInAltriCheNonCe(t *testing.T) {
	d, e := casoDiProva(t)
	e.Moduli[0].Altri = append(e.Moduli[0].Altri, "sotto/LICENSE.manca")
	erroreCon(t, d, e, "sotto/LICENSE.manca", "indicato in Altri non c'è")
}

// Un testo che il modulo non porta si riproduce dopo i suoi, solo con l'impronta, il nome e la fonte giusti.
func TestTestoAggiunto(t *testing.T) {
	buono := TestoAggiunto{Nome: "PATENTS di libx", Fonte: "https://esempio.invalid/PATENTS", SHA256: improntaDi("brevetti di prova\n"),
		Testo: "brevetti di prova\n"}
	d, e := casoDiProva(t)
	e.Moduli[0].Aggiunti = []TestoAggiunto{buono}
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	i, j := strings.Index(s, "--- sotto/LICENSE.libx ---"), strings.Index(s, "--- PATENTS di libx ---\n\nbrevetti di prova\n")
	if i < 0 || j < i {
		t.Fatalf("testo aggiunto assente o fuori posto (%d, %d)", i, j)
	}
	for nome, rompi := range map[string]func(*TestoAggiunto){
		"testo cambiato": func(a *TestoAggiunto) { a.Testo += "x" },
		"senza impronta": func(a *TestoAggiunto) { a.SHA256 = "" },
		"senza nome":     func(a *TestoAggiunto) { a.Nome = "" },
		"senza fonte":    func(a *TestoAggiunto) { a.Fonte = "" },
	} {
		t.Run(nome, func(t *testing.T) {
			d, e := casoDiProva(t)
			a := buono
			rompi(&a)
			e.Moduli[0].Aggiunti = []TestoAggiunto{a}
			erroreCon(t, d, e, "esempio.invalid/modulo", "testo aggiunto", "ricopialo")
		})
	}
}

// Un titolare nominato solo in un testo aggiunto non è coperto.
func TestTestoAggiuntoNonCopreITitolari(t *testing.T) {
	d, e := casoDiProva(t)
	testo := "Brevetti di Tizio Inventato\n"
	e.Moduli[0].Titolari = append(e.Moduli[0].Titolari, "Tizio Inventato")
	e.Moduli[0].Aggiunti = []TestoAggiunto{{Nome: "PATENTS", Fonte: "https://esempio.invalid/PATENTS", SHA256: improntaDi(testo), Testo: testo}}
	erroreCon(t, d, e, "Tizio Inventato", "non compare nei testi di licenza")
}

func TestModuloSenzaLicenzaPrincipale(t *testing.T) {
	d, e := casoDiProva(t)
	if err := os.Remove(filepath.Join(d.Moduli[0].Dir, "LICENSE")); err != nil {
		t.Fatal(err)
	}
	erroreCon(t, d, e, "esempio.invalid/modulo", "nessun file LICENSE")
}

func TestFileDiTerziConLicenzaDiversaDalTesto(t *testing.T) {
	d, e := casoDiProva(t)
	e.FileTerzi[0].Licenza = "Apache-2.0"
	erroreCon(t, d, e, "statici/terzi.js", "Apache-2.0", `sembra "MIT"`)
}

// Se go list fallisce, Raccogli deve fermarsi con l'errore e non andare avanti senza moduli.
func TestGoListCheFallisce(t *testing.T) {
	vero, err := exec.LookPath(comandoGo())
	if err != nil {
		t.Fatal(err)
	}
	finto := filepath.Join(t.TempDir(), "go-finto")
	scrivi(t, finto, "#!/bin/sh\nif [ \"$1\" = list ]; then echo \"go finto: list rotto\" >&2; exit 1; fi\nexec \""+vero+"\" \"$@\"\n")
	if err := os.Chmod(finto, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO", finto)
	radice, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Raccogli(radice); err == nil || !strings.Contains(err.Error(), "list rotto") {
		t.Errorf("con go list che fallisce serve il suo errore, invece: %v", err)
	}
}

// Il comando con -verifica passa sul repo vero (THIRD_PARTY_NOTICES è aggiornato).
func TestEsegueVerifica(t *testing.T) {
	if err := esegue(true); err != nil {
		t.Errorf("go run ./tools/notices -verifica sul repo: %v", err)
	}
}

// I pacchetti dei programmi Python (slice 220) si controllano contro il loro requirements.txt: stessi nomi
// (normalizzati come pip: maiuscole, «_» e «.» come «-») e stesse versioni fissate con «==».
func TestPythonRequisitoSenzaVoce(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "paccuno==1.2.3\npacc-due==4.5\nnuovo==0.1\n")
	erroreCon(t, d, e, "nuovo", "py/requirements.txt")
}

func TestPythonVoceSenzaRequisito(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "paccuno==1.2.3\n")
	erroreCon(t, d, e, "pacc-due", "py/requirements.txt")
}

func TestPythonVersioneCambiata(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "paccuno==1.2.4\npacc-due==4.5\n")
	erroreCon(t, d, e, "paccuno", "1.2.4", "1.2.3")
}

func TestPythonRequisitoNonFissato(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "paccuno>=1.2.3\npacc-due==4.5\n")
	erroreCon(t, d, e, "paccuno>=1.2.3", "==")
}

func TestPythonSenzaRequisiti(t *testing.T) {
	d, e := casoDiProva(t)
	if err := os.Remove(filepath.Join(d.Radice, "py", "requirements.txt")); err != nil {
		t.Fatal(err)
	}
	erroreCon(t, d, e, "py/requirements.txt")
}

func TestPythonVoceIncompleta(t *testing.T) {
	d, e := casoDiProva(t)
	e.Python[0].Modelli[0].Licenza = ""
	erroreCon(t, d, e, "autore/modello-base", "licenza")
	d, e = casoDiProva(t)
	e.Python[0].Pacchetti[1].Licenza = ""
	erroreCon(t, d, e, "pacc-due", "licenza")
}

// Nomi come li normalizza pip (PEP 503): maiuscole, e ogni sequenza di «-», «_» e «.» vale un «-».
func TestPythonNomiNormalizzati(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "PaccUno==1.2.3\nPacc._-Due==4.5\n")
	if _, err := Genera(d, e); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"Pacc.Due", "pacc-due"}, {"a__b", "a-b"}, {"A-_.B", "a-b"}, {" x ", "x"}} {
		if got := nomePip(c[0]); got != c[1] {
			t.Errorf("nomePip(%q) = %q, atteso %q", c[0], got, c[1])
		}
	}
}

func TestPythonRequisitoRipetuto(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "paccuno==1.2.3\npacc-due==4.5\nPaccUno==1.2.3\n")
	erroreCon(t, d, e, "paccuno", "ripetuto", "py/requirements.txt")
}

func TestPythonVoceRipetuta(t *testing.T) {
	d, e := casoDiProva(t)
	e.Python[0].Pacchetti = append(e.Python[0].Pacchetti, PacchettoPython{Nome: "PaccUno", Versione: "1.2.3", Licenza: "MIT", Fonte: "x"})
	erroreCon(t, d, e, "PaccUno", "ripetut")
}

func TestPythonCommentoInFondo(t *testing.T) {
	d, e := casoDiProva(t)
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "paccuno==1.2.3  # nota\npacc-due==4.5\t# altra\n")
	if _, err := Genera(d, e); err != nil {
		t.Fatal(err)
	}
	scrivi(t, filepath.Join(d.Radice, "py", "requirements.txt"), "paccuno==1.2.3# attaccato\npacc-due==4.5\n")
	erroreCon(t, d, e, "paccuno==1.2.3# attaccato", "commento")
}

func TestPythonNotaNelFile(t *testing.T) {
	d, e := casoDiProva(t)
	e.Python[0].Pacchetti[0].Nota = "dal file LICENSE a tre clausole"
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("dal file LICENSE a tre clausole")) {
		t.Error("manca la nota del pacchetto")
	}
}

// Strumenti non distribuiti (slice 209, D-213): i moduli linkati in uno strumento del repo (tools/pacchetto) hanno
// una loro sezione, controllata come quella di gestrip.
func casoConStrumento(t *testing.T) (Dati, Elenco) {
	t.Helper()
	d, e := casoDiProva(t)
	altro := filepath.Join(t.TempDir(), "term")
	scrivi(t, filepath.Join(altro, "LICENSE"), bsd3Finto)
	scrivi(t, filepath.Join(altro, "term.go"), "package term\n")
	d.Strumenti = map[string][]ModuloLinkato{"./tools/finto": {
		d.Moduli[0],
		{Percorso: "esempio.invalid/term", Versione: "v0.4.7", Dir: altro, Compilati: []string{"term.go"}},
	}}
	e.Strumenti = []StrumentoGo{{Pacchetto: "./tools/finto", Uso: "strumento di prova, non distribuito", Moduli: []VoceModulo{
		e.Moduli[0],
		{Percorso: "esempio.invalid/term", Versione: "v0.4.7", Licenza: "BSD-3-Clause"},
	}}}
	return d, e
}

func TestStrumentoGenerato(t *testing.T) {
	d, e := casoConStrumento(t)
	out, err := Genera(d, e)
	if err != nil {
		t.Fatal(err)
	}
	for _, atteso := range []string{"8. Strumenti non distribuiti: ./tools/finto", "strumento di prova, non distribuito",
		"esempio.invalid/term v0.4.7", "esempio.invalid/modulo", "testo nella sezione 2"} {
		if !bytes.Contains(out, []byte(atteso)) {
			t.Errorf("manca %q nel file generato", atteso)
		}
	}
	if !bytes.Contains(out, []byte("  8. Strumenti non distribuiti: ./tools/finto\n")) {
		t.Error("lo strumento non è nell'indice")
	}
}

func TestStrumentoModuloSenzaVoce(t *testing.T) {
	d, e := casoConStrumento(t)
	e.Strumenti[0].Moduli = e.Strumenti[0].Moduli[:1]
	erroreCon(t, d, e, "il modulo esempio.invalid/term v0.4.7 è linkato in ./tools/finto ma non ha una voce in tools/notices/elenco.go (Strumenti, ./tools/finto)")
}

func TestStrumentoVoceInPiu(t *testing.T) {
	d, e := casoConStrumento(t)
	d.Strumenti["./tools/finto"] = d.Strumenti["./tools/finto"][:1]
	erroreCon(t, d, e, "la voce esempio.invalid/term di tools/notices/elenco.go (Strumenti, ./tools/finto) non è più linkata in ./tools/finto")
}

func TestStrumentoVersioneCambiata(t *testing.T) {
	d, e := casoConStrumento(t)
	d.Strumenti["./tools/finto"][1].Versione = "v0.5.0"
	erroreCon(t, d, e, "il modulo esempio.invalid/term è passato da v0.4.7 a v0.5.0")
}

func TestStrumentoNonRaccolto(t *testing.T) {
	d, e := casoConStrumento(t)
	delete(d.Strumenti, "./tools/finto")
	erroreCon(t, d, e, "lo strumento ./tools/finto non è stato raccolto")
	d, e = casoConStrumento(t)
	e.Strumenti = nil
	erroreCon(t, d, e, "lo strumento ./tools/finto è raccolto ma non ha una voce in Strumenti")
}
