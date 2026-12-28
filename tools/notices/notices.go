package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/L0cutus/gestrip/internal/modelli"
)

// NomeFile è il file generato, nella radice del repo.
const NomeFile = "THIRD_PARTY_NOTICES"

// comeRigenerare chiude i messaggi d'errore: cosa fare dopo aver sistemato l'elenco.
const comeRigenerare = "poi rigenera con `go run ./tools/notices` dalla radice del repo"

// architetture per cui si guarda il programma: l'apparecchio è Linux; si prendono le due
// architetture plausibili e si uniscono i moduli (oggi sono gli stessi).
var architetture = []string{"amd64", "arm64"}

// Dati è quello che lo strumento raccoglie dal repo, dalla cache dei moduli e da Go.
type Dati struct {
	Radice      string
	GoVersione  string
	GoLicenze   []string // file di licenza di Go (percorsi assoluti)
	Moduli      []ModuloLinkato
	Pacchetti   map[string]bool // pacchetti di terzi linkati in gestrip
	Incorporati []string        // file incorporati (go:embed) nel programma, relativi alla radice
	LicenzeRepo []string        // file di licenza nel repo (tracciati o nuovi), relativi alla radice
	Catalogo    modelli.Catalogo
	// Strumenti sono i moduli linkati in ogni strumento non distribuito (chiave: il pacchetto, ./tools/…).
	Strumenti map[string][]ModuloLinkato
}

// ModuloLinkato è un modulo di terzi con almeno un pacchetto nel programma gestrip.
type ModuloLinkato struct {
	Percorso, Versione, Dir string
	// Compilati sono i file Go del modulo compilati nel programma, relativi al modulo.
	Compilati []string
	// Incorporati sono i file che il modulo incorpora (go:embed), relativi al modulo.
	Incorporati []string
}

// licenzeDiGo dà LICENSE e PATENTS della toolchain: senza uno dei due è un errore (una sezione
// di Go vuota non deve passare).
func licenzeDiGo(goroot string) ([]string, error) {
	var out []string
	for _, n := range []string{"LICENSE", "PATENTS"} {
		p := filepath.Join(goroot, n)
		if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
			return nil, fmt.Errorf("manca il file %s di Go in %q (go env GOROOT): serve per la sezione 1 di %s", n, goroot, NomeFile)
		}
		out = append(out, p)
	}
	return out, nil
}

// frasiDiLicenza sono le frasi dei testi di licenza che chiedono di riprodurre l'avviso (MIT, BSD,
// ISC) o che portano una licenza a sé (Apache, (L)GPL, MPL, SPDX). Si cercano nei commenti dei
// sorgenti compilati dei moduli di terzi: un file che ne contiene una ha dentro codice con una
// licenza propria, da riprodurre o da escludere con il motivo (VoceModulo.Sorgenti).
//
// Le intestazioni corte di Go e di quasi tutti i moduli («Use of this source code is governed by a
// BSD-style license that can be found in the LICENSE file») apposta non contengono nessuna di
// queste frasi: rimandano al LICENSE del modulo, che è già riprodotto, e non si elencano.
var frasiDiLicenza = []string{
	"permission notice shall be included",
	"redistributions of source code must retain",
	"redistributions in binary form must reproduce",
	"permission to use, copy, modify",
	"this permission notice appear",   // X11, Unicode, HPND: «…and this permission notice appear in all copies»
	"permission notice are preserved", // Linux man-pages copyleft
	"licensed under the apache license",
	"gnu general public license",
	"gnu lesser general public license",
	"gnu library general public license",
	"mozilla public license",
	"spdx-license-identifier",
}

// frasiTrovate dà le frasiDiLicenza del commento, nell'ordine dell'elenco (spazi e a capo non contano).
func frasiTrovate(commento string) []string {
	t := strings.ToLower(strings.Join(strings.Fields(commento), " "))
	var out []string
	for _, f := range frasiDiLicenza {
		if strings.Contains(t, f) {
			out = append(out, f)
		}
	}
	return out
}

// haTestoDiLicenza: il commento contiene una delle frasiDiLicenza.
func haTestoDiLicenza(commento string) bool { return len(frasiTrovate(commento)) > 0 }

// rigaCopyright riconosce un'attribuzione: «Copyright», «Copyright (c)» o «©» seguiti da un anno.
// Le righe senza anno («the above copyright notice…», nomi di campi) non sono attribuzioni.
var rigaCopyright = regexp.MustCompile(`(?i)(?:\bcopyright\b\s*(?:\(c\)|©)?|©)\s*\d{4}`)

// versioneDiLicenza: «version 2.1», «Version 3» (per confrontare gli avvisi ripetuti).
var versioneDiLicenza = regexp.MustCompile(`(?i)\bversion\s+(\d+(?:\.\d+)?)`)

// copyrightInattesi dà le righe di attribuzione del commento con un titolare che non è fra i titolari.
func copyrightInattesi(commento string, titolari []string) []string {
	var out []string
	for r := range strings.Lines(commento) {
		if rigaCopyright.MatchString(r) && !slices.ContainsFunc(titolari, func(t string) bool { return strings.Contains(r, t) }) {
			out = append(out, strings.TrimSpace(r))
		}
	}
	return out
}

// firma riassume la licenza di un commento: le frasi trovate e le versioni nominate. Due commenti
// con la stessa firma portano la stessa licenza (cambiano anni, titolari, descrizioni).
func firma(commento string) string {
	var versioni []string
	for _, m := range versioneDiLicenza.FindAllStringSubmatch(commento, -1) {
		versioni = append(versioni, m[1])
	}
	slices.Sort(versioni)
	return strings.Join(frasiTrovate(commento), " + ") + "; versioni: " + strings.Join(slices.Compact(versioni), ", ")
}

// schemaValido: uno schema di path.Match malformato è un errore, non un file che non corrisponde.
func schemaValido(schema string) error {
	if _, err := path.Match(schema, ""); err != nil {
		return fmt.Errorf("lo schema %q di tools/notices/elenco.go è malformato (%v): correggilo, %s", schema, err, comeRigenerare)
	}
	return nil
}

// commenti dà i commenti di un sorgente Go o assembly, senza i segni di commento: un blocco per
// ogni gruppo di righe // consecutive e uno per ogni commento /* */ che apre la riga.
func commenti(src string) []string {
	righe := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var out []string
	chiudi := func(b []string) {
		for len(b) > 0 && strings.TrimSpace(b[0]) == "" {
			b = b[1:]
		}
		for len(b) > 0 && strings.TrimSpace(b[len(b)-1]) == "" {
			b = b[:len(b)-1]
		}
		if len(b) > 0 {
			out = append(out, strings.Join(b, "\n"))
		}
	}
	for i := 0; i < len(righe); i++ {
		t := strings.TrimSpace(righe[i])
		switch {
		case strings.HasPrefix(t, "//"):
			var b []string
			for ; i < len(righe) && strings.HasPrefix(strings.TrimSpace(righe[i]), "//"); i++ {
				r := strings.TrimPrefix(strings.TrimSpace(righe[i]), "//")
				b = append(b, strings.TrimRight(strings.TrimPrefix(r, " "), " \t"))
			}
			i--
			chiudi(b)
		case strings.HasPrefix(t, "/*"):
			var b []string
			r := strings.TrimPrefix(t, "/*")
			for {
				fine := strings.Contains(r, "*/")
				if fine {
					r = r[:strings.Index(r, "*/")]
				}
				r = strings.TrimSpace(r)
				if r == "-" || r == "*" {
					r = ""
				}
				r = strings.TrimPrefix(strings.TrimPrefix(r, "* "), "*")
				b = append(b, r)
				if fine || i+1 >= len(righe) {
					break
				}
				i++
				r = strings.TrimSpace(righe[i])
			}
			chiudi(b)
		}
	}
	return out
}

// èFileDiLicenza riconosce dal nome i file di licenza: con LICENSE o LICENCE nel nome
// (LICENSE.txt, LICENSE-GO, Font-License.txt…) o che si chiamano COPYING, NOTICE, PATENTS,
// COPYRIGHT con un'eventuale estensione. Mai i .go; AUTHORS e CONTRIBUTORS non sono licenze.
func èFileDiLicenza(nome string) bool {
	n := strings.ToUpper(nome)
	if strings.HasSuffix(n, ".GO") {
		return false
	}
	if strings.Contains(n, "LICENSE") || strings.Contains(n, "LICENCE") {
		return true
	}
	for _, p := range []string{"COPYING", "NOTICE", "PATENTS", "COPYRIGHT"} {
		if resto, ok := strings.CutPrefix(n, p); ok && (resto == "" || strings.ContainsRune(".-_", rune(resto[0]))) {
			return true
		}
	}
	return false
}

// èLicenzaPrincipale: il file che porta la licenza del codice del modulo stesso.
func èLicenzaPrincipale(nome string) bool {
	n := strings.ToUpper(nome)
	return n == "LICENSE" || n == "LICENSE.TXT" || n == "LICENSE.MD" || n == "LICENCE" || n == "COPYING"
}

// riconosci dà l'identificativo SPDX di un testo di licenza dalle sue frasi tipiche ("" se non la
// riconosce). Serve solo a controllare l'elenco scritto a mano, non a deciderlo.
func riconosci(testo string) string {
	t := strings.Join(strings.Fields(testo), " ")
	switch {
	case strings.Contains(t, "Apache License") && strings.Contains(t, "Version 2.0"):
		return "Apache-2.0"
	case strings.Contains(t, "Permission is hereby granted, free of charge"):
		return "MIT"
	case strings.Contains(t, "Redistributions in binary form") && strings.Contains(t, "Neither the name"):
		return "BSD-3-Clause"
	case strings.Contains(t, "Redistributions in binary form"):
		return "BSD-2-Clause"
	case strings.Contains(t, "Permission to use, copy, modify, and/or distribute"):
		return "ISC"
	}
	return ""
}

// leggiTesto legge un file di licenza e lo normalizza: a capo Unix, niente spazi in fondo alle
// righe, una sola riga vuota finale.
func leggiTesto(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	righe := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	for i, r := range righe {
		righe[i] = strings.TrimRight(r, " \t\r")
	}
	return strings.TrimRight(strings.Join(righe, "\n"), "\n") + "\n", nil
}

func impronta(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// fileDiLicenzaDelModulo dà i file di licenza del modulo (relativi alla sua radice, con /),
// in ordine. Si saltano solo le cartelle nascoste (.github e simili).
func fileDiLicenzaDelModulo(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if de.IsDir() {
			if p != dir && strings.HasPrefix(de.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if de.Type().IsRegular() && èFileDiLicenza(de.Name()) {
			r, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(r))
		}
		return nil
	})
	slices.Sort(out)
	return out, err
}

// testoModulo è un modulo pronto da scrivere.
type testoModulo struct {
	voce     VoceModulo
	testi    [][2]string // nome del file, testo
	sorgenti [][]string  // per ogni voce di VoceModulo.Sorgenti, i testi trovati (senza doppioni)
}

// leggiSorgenti cerca nei commenti dei file compilati del modulo i testi di licenza e le righe di
// copyright con un titolare non atteso, e li confronta con VoceModulo.Sorgenti: ogni commento così
// deve avere una voce (la prima che corrisponde a file e Riconosci), ogni voce deve trovare almeno
// un commento, e i commenti di una voce devono portare la stessa licenza (firma) se la voce non ha
// Riconosci o ne riproduce uno solo. Ogni titolare atteso deve comparire almeno una volta.
func leggiSorgenti(m ModuloLinkato, v VoceModulo, dove string) ([][]string, []error) {
	var errs []error
	for _, s := range v.Sorgenti {
		if err := schemaValido(s.File); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dove, err))
		}
	}
	if len(errs) > 0 {
		return make([][]string, len(v.Sorgenti)), errs
	}
	testi := make([][]string, len(v.Sorgenti))
	titolariVisti := map[string]bool{}
	for _, f := range m.Compilati {
		b, err := os.ReadFile(filepath.Join(m.Dir, filepath.FromSlash(f)))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dove, err))
			continue
		}
		for _, c := range commenti(string(b)) {
			for r := range strings.Lines(c) {
				if rigaCopyright.MatchString(r) {
					for _, t := range v.Titolari {
						if strings.Contains(r, t) {
							titolariVisti[t] = true
						}
					}
				}
			}
			inattesi := copyrightInattesi(c, v.Titolari)
			if !haTestoDiLicenza(c) && len(inattesi) == 0 {
				continue
			}
			i := slices.IndexFunc(v.Sorgenti, func(s SorgenteConLicenza) bool {
				ok, _ := path.Match(s.File, f)
				return ok && strings.Contains(c, s.Riconosci)
			})
			switch {
			case i >= 0:
				if !slices.Contains(testi[i], c) {
					testi[i] = append(testi[i], c)
				}
			case haTestoDiLicenza(c):
				errs = append(errs, fmt.Errorf("%s: il file compilato %s contiene il testo di una licenza («%s»): leggilo e aggiungilo a Sorgenti nella voce di tools/notices/elenco.go, da riprodurre o con il motivo in Escluso, %s", dove, f, taglia(strings.Join(strings.Fields(c), " ")), comeRigenerare))
			default:
				errs = append(errs, fmt.Errorf("%s: il file compilato %s ha un copyright di un titolare non previsto («%s»): se quel codice è coperto dai file di licenza del modulo aggiungi il titolare a Titolari, se no aggiungi una voce a Sorgenti, nella voce di tools/notices/elenco.go; %s", dove, f, taglia(inattesi[0]), comeRigenerare))
			}
		}
	}
	for i, s := range v.Sorgenti {
		if len(testi[i]) == 0 {
			errs = append(errs, fmt.Errorf("%s: la voce %s di Sorgenti non ha più un testo di licenza in un file compilato (il testo è sparito o il file non è più nel programma): ricontrolla e togli la voce da tools/notices/elenco.go, %s", dove, s.File, comeRigenerare))
			continue
		}
		if !s.UnoSolo && s.Riconosci != "" {
			continue
		}
		firme := map[string]bool{}
		for _, c := range testi[i] {
			firme[firma(c)] = true
		}
		if len(firme) > 1 {
			elenco := slices.Sorted(maps.Keys(firme))
			if s.UnoSolo {
				errs = append(errs, fmt.Errorf("%s: la voce %s ha UnoSolo ma i commenti raccolti hanno licenze o versioni diverse (%s): togli UnoSolo o dividi la voce con Riconosci in tools/notices/elenco.go, %s", dove, s.File, strings.Join(elenco, " | "), comeRigenerare))
			} else {
				errs = append(errs, fmt.Errorf("%s: la voce %s non ha Riconosci e raccoglie commenti con licenze diverse (%s): dividila con Riconosci in tools/notices/elenco.go, %s", dove, s.File, strings.Join(elenco, " | "), comeRigenerare))
			}
		}
	}
	for _, t := range v.Titolari {
		if !titolariVisti[t] {
			errs = append(errs, fmt.Errorf("%s: il titolare atteso %q non compare più nei file compilati: toglilo da Titolari in tools/notices/elenco.go, %s", dove, t, comeRigenerare))
		}
	}
	return testi, errs
}

// controllaIncorporatiDelModulo: i file che il modulo incorpora sono quelli dell'elenco.
func controllaIncorporatiDelModulo(m ModuloLinkato, v VoceModulo, dove string) []error {
	var errs []error
	for _, f := range m.Incorporati {
		if !slices.Contains(v.Incorporati, f) {
			errs = append(errs, fmt.Errorf("%s: incorpora nel programma il file %s (go:embed): controlla di chi è e con che licenza, poi aggiungilo a Incorporati nella voce di tools/notices/elenco.go, %s", dove, f, comeRigenerare))
		}
	}
	for _, f := range v.Incorporati {
		if !slices.Contains(m.Incorporati, f) {
			errs = append(errs, fmt.Errorf("%s: il file %s di Incorporati non è più incorporato nel programma: toglilo da tools/notices/elenco.go, %s", dove, f, comeRigenerare))
		}
	}
	return errs
}

// controllaModuli confronta i moduli linkati con l'elenco e legge i testi da riprodurre.
func controllaModuli(d Dati, e Elenco, goTesti [][2]string) ([]testoModulo, []error) {
	return controllaModuliDi(d, e.Moduli, d.Moduli, d.Pacchetti, goTesti, "gestrip", "tools/notices/elenco.go")
}

// controllaModuliDi confronta i moduli linkati in un programma (gestrip o uno strumento) con le sue voci; programma e
// dove entrano nei messaggi.
func controllaModuliDi(d Dati, vociElenco []VoceModulo, moduliLinkati []ModuloLinkato, pacchetti map[string]bool,
	goTesti [][2]string, programma, dove string) ([]testoModulo, []error) {
	var errs []error
	voci := map[string]VoceModulo{}
	for _, v := range vociElenco {
		voci[v.Percorso] = v
	}
	linkati := map[string]bool{}
	var out []testoModulo
	for _, m := range moduliLinkati {
		linkati[m.Percorso] = true
		v, ok := voci[m.Percorso]
		if !ok {
			errs = append(errs, fmt.Errorf("il modulo %s %s è linkato in %s ma non ha una voce in %s: controlla la sua licenza e aggiungila, %s", m.Percorso, m.Versione, programma, dove, comeRigenerare))
			continue
		}
		if v.Versione != m.Versione {
			errs = append(errs, fmt.Errorf("il modulo %s è passato da %s a %s: ricontrolla la licenza e i file di licenza della nuova versione, aggiorna la voce in %s, %s", m.Percorso, v.Versione, m.Versione, dove, comeRigenerare))
			continue
		}
		tm, e2 := leggiModulo(m, v, pacchetti, goTesti)
		errs = append(errs, e2...)
		out = append(out, tm)
	}
	for _, v := range vociElenco {
		if !linkati[v.Percorso] {
			errs = append(errs, fmt.Errorf("la voce %s di %s non è più linkata in %s: toglila, %s", v.Percorso, dove, programma, comeRigenerare))
		}
	}
	slices.SortFunc(out, func(a, b testoModulo) int { return strings.Compare(a.voce.Percorso, b.voce.Percorso) })
	return out, errs
}

func leggiModulo(m ModuloLinkato, v VoceModulo, pacchetti map[string]bool, goTesti [][2]string) (testoModulo, []error) {
	tm := testoModulo{voce: v}
	dove := m.Percorso + " " + m.Versione
	trovati, err := fileDiLicenzaDelModulo(m.Dir)
	if err != nil {
		return tm, []error{fmt.Errorf("%s: lettura dei file di licenza: %w", dove, err)}
	}
	var errs []error
	esclusi := map[string]Esclusione{}
	for _, x := range v.Esclusi {
		esclusi[x.File] = x
		if !slices.Contains(trovati, x.File) {
			errs = append(errs, fmt.Errorf("%s: il file escluso %s non c'è più: togli l'esclusione da tools/notices/elenco.go, %s", dove, x.File, comeRigenerare))
		}
		if x.SeLinkato != "" && pacchetti[x.SeLinkato] {
			errs = append(errs, fmt.Errorf("%s: il file %s era escluso perché il pacchetto %s non era nel programma, ma ora c'è: togli l'esclusione da tools/notices/elenco.go, %s", dove, x.File, x.SeLinkato, comeRigenerare))
		}
	}
	for _, a := range v.Altri {
		if !slices.Contains(trovati, a) {
			errs = append(errs, fmt.Errorf("%s: il file di licenza %s indicato in Altri non c'è: correggi tools/notices/elenco.go, %s", dove, a, comeRigenerare))
		}
	}
	principale := ""
	for _, f := range trovati {
		if _, ok := esclusi[f]; ok {
			continue
		}
		if strings.Contains(f, "/") && !slices.Contains(v.Altri, f) {
			errs = append(errs, fmt.Errorf("%s: il file di licenza %s non è classificato: mettilo in Altri (da riprodurre) o in Esclusi (con il motivo) nella voce di tools/notices/elenco.go, %s", dove, f, comeRigenerare))
			continue
		}
		t, err := leggiTesto(filepath.Join(m.Dir, filepath.FromSlash(f)))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", dove, err))
			continue
		}
		if principale == "" && èLicenzaPrincipale(f) {
			principale = f
			if r := riconosci(t); r != v.Licenza {
				errs = append(errs, fmt.Errorf("%s: tools/notices/elenco.go dice %s ma il testo di %s sembra %q: ricontrolla la licenza, %s", dove, v.Licenza, f, r, comeRigenerare))
			}
		}
		tm.testi = append(tm.testi, [2]string{f, t})
	}
	if principale == "" {
		errs = append(errs, fmt.Errorf("%s: nessun file LICENSE nella radice del modulo: controlla a mano la licenza", dove))
	}
	for _, t := range v.Titolari {
		inUnTesto := func(x [2]string) bool { return strings.Contains(x[1], t) }
		if !slices.ContainsFunc(tm.testi, inUnTesto) && !slices.ContainsFunc(goTesti, inUnTesto) {
			errs = append(errs, fmt.Errorf("%s: il titolare atteso %q non compare nei testi di licenza riprodotti del modulo né nel LICENSE di Go: il suo codice non è coperto, usa una voce Sorgenti invece di Titolari in tools/notices/elenco.go, %s", dove, t, comeRigenerare))
		}
	}
	// Dopo i titolari: un testo aggiunto non è una licenza e non copre il codice di nessuno.
	for _, a := range v.Aggiunti {
		h := sha256.Sum256([]byte(a.Testo))
		if a.Nome == "" || a.Fonte == "" || hex.EncodeToString(h[:]) != a.SHA256 {
			errs = append(errs, fmt.Errorf("%s: il testo aggiunto %q (da %s) non ha l'impronta %s o è senza nome o fonte: ricopialo dal progetto d'origine in tools/notices/elenco.go, %s", dove, a.Nome, a.Fonte, a.SHA256, comeRigenerare))
			continue
		}
		tm.testi = append(tm.testi, [2]string{a.Nome, a.Testo})
	}
	var e2 []error
	tm.sorgenti, e2 = leggiSorgenti(m, v, dove)
	errs = append(errs, e2...)
	errs = append(errs, controllaIncorporatiDelModulo(m, v, dove)...)
	return tm, errs
}

// controllaIncorporati: ogni file incorporato nel programma è nostro o ha una voce di terzi.
func controllaIncorporati(d Dati, e Elenco) []error {
	var errs []error
	incorporati := map[string]bool{}
	for _, f := range d.Incorporati {
		incorporati[f] = true
	}
	testiLicenza := map[string]bool{}
	for _, t := range e.FileTerzi {
		testiLicenza[t.TestoLicenza] = true
		if !incorporati[t.File] {
			errs = append(errs, fmt.Errorf("il file di terzi %s non è più incorporato nel programma: togli la voce da FileTerzi in tools/notices/elenco.go, %s", t.File, comeRigenerare))
			continue
		}
		h, err := impronta(filepath.Join(d.Radice, filepath.FromSlash(t.File)))
		if err != nil {
			errs = append(errs, err)
		} else if h != t.SHA256 {
			errs = append(errs, fmt.Errorf("il file di terzi %s è cambiato (impronta %s, l'elenco dice %s): aggiorna versione, licenza e impronta della voce in tools/notices/elenco.go, %s", t.File, h, t.SHA256, comeRigenerare))
		}
		if !strings.HasPrefix(t.Licenza, "LicenseRef-") {
			if testo, err := leggiTesto(filepath.Join(d.Radice, filepath.FromSlash(t.TestoLicenza))); err != nil {
				errs = append(errs, err)
			} else if r := riconosci(testo); r != t.Licenza {
				errs = append(errs, fmt.Errorf("il file di terzi %s: l'elenco dice %s ma il testo in %s sembra %q", t.File, t.Licenza, t.TestoLicenza, r))
			}
		}
	}
	for _, s := range e.FileNostri {
		if err := schemaValido(s); err != nil {
			errs = append(errs, err)
		}
	}
	for _, f := range d.Incorporati {
		if slices.ContainsFunc(e.FileTerzi, func(t FileDiTerzi) bool { return t.File == f }) || testiLicenza[f] {
			continue
		}
		nostro := slices.ContainsFunc(e.FileNostri, func(s string) bool { ok, _ := path.Match(s, f); return ok })
		if !nostro {
			errs = append(errs, fmt.Errorf("il file %s è incorporato nel programma (go:embed) ma non è classificato: se è di terzi aggiungilo a FileTerzi con la sua licenza, se è scritto per GestRip a FileNostri, in tools/notices/elenco.go; %s", f, comeRigenerare))
		}
	}
	for _, f := range d.LicenzeRepo {
		if f != "LICENSE" && !testiLicenza[f] {
			errs = append(errs, fmt.Errorf("il file di licenza %s del repo non appartiene a nessuna voce: se accompagna un file di terzi incorporato aggiungi la voce a FileTerzi in tools/notices/elenco.go, %s", f, comeRigenerare))
		}
	}
	return errs
}

// Genera costruisce THIRD_PARTY_NOTICES dai dati e dall'elenco scritto a mano. Si ferma, con
// tutti i motivi insieme, se l'elenco non corrisponde allo stato vero.
func Genera(d Dati, e Elenco) ([]byte, error) {
	var errs []error
	if len(d.GoLicenze) == 0 {
		errs = append(errs, errors.New("mancano i file di licenza di Go (LICENSE e PATENTS della toolchain)"))
	}
	var goTesti [][2]string
	for _, p := range d.GoLicenze {
		t, err := leggiTesto(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		goTesti = append(goTesti, [2]string{filepath.Base(p), t})
	}
	moduli, e2 := controllaModuli(d, e, goTesti)
	errs = append(errs, e2...)
	errs = append(errs, controllaIncorporati(d, e)...)
	for _, v := range d.Catalogo.Modelli {
		if strings.TrimSpace(v.Licenza) == "" {
			errs = append(errs, fmt.Errorf("il modello %s del catalogo non ha la licenza: aggiungila in internal/modelli/catalogo.json, %s", v.Nome, comeRigenerare))
		}
	}
	errs = append(errs, controllaPython(d, e)...)
	strumenti := make([][]testoModulo, len(e.Strumenti))
	conVoce := map[string]bool{}
	for i, s := range e.Strumenti {
		conVoce[s.Pacchetto] = true
		linkati, ok := d.Strumenti[s.Pacchetto]
		if !ok {
			errs = append(errs, fmt.Errorf("lo strumento %s non è stato raccolto (go list): controlla il percorso in Strumenti di tools/notices/elenco.go", s.Pacchetto))
			continue
		}
		var e2 []error
		strumenti[i], e2 = controllaModuliDi(d, s.Moduli, linkati, nil, goTesti, s.Pacchetto, "tools/notices/elenco.go (Strumenti, "+s.Pacchetto+")")
		errs = append(errs, e2...)
	}
	for _, p := range slices.Sorted(maps.Keys(d.Strumenti)) {
		if !conVoce[p] {
			errs = append(errs, fmt.Errorf("lo strumento %s è raccolto ma non ha una voce in Strumenti di tools/notices/elenco.go", p))
		}
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	var b strings.Builder
	riga := strings.Repeat("=", 78)
	trattino := strings.Repeat("-", 78)
	titolo := func(s string) { fmt.Fprintf(&b, "\n%s\n%s\n%s\n", riga, s, riga) }
	testo := func(nome, t string) { fmt.Fprintf(&b, "\n--- %s ---\n\n%s", nome, t) }

	b.WriteString(`GestRip: componenti di terzi e loro licenze (THIRD_PARTY_NOTICES)

GestRip è software libero, distribuito con la licenza GNU Affero General Public
License, versione 3 (AGPL-3.0; testo nel file LICENSE). Questo file elenca i
componenti di terzi che stanno dentro il programma gestrip o che l'installazione
mette accanto a lui: ciascuno resta con la sua licenza, riportata qui sotto con
gli avvisi di copyright che la licenza chiede di riprodurre.

Il file si genera con ` + "`go run ./tools/notices`" + ` dalla radice del repo: non
modificarlo a mano. Un test (tools/notices) controlla che sia aggiornato rispetto
ai moduli Go linkati nel programma (CGO_ENABLED=0, -tags nodynamic), ai file
incorporati e al catalogo dei modelli.

Indice
  1. Go: compilatore, runtime e libreria standard
  2. Moduli Go linkati nel programma gestrip
  3. Codice di terzi contenuto nei moduli Go
  4. File di terzi incorporati nel programma (caratteri, file statici)
  5. Programmi separati installati accanto a GestRip
  6. Modelli dell'IA del catalogo
`)
	for i, p := range e.Python {
		fmt.Fprintf(&b, "  %d. %s\n", 7+i, titoloPython(p))
	}
	for i, s := range e.Strumenti {
		fmt.Fprintf(&b, "  %d. %s\n", 7+len(e.Python)+i, titoloStrumento(s))
	}

	titolo("1. Go: compilatore, runtime e libreria standard")
	// La versione è quella della riga toolchain di go.mod, non quella della toolchain che sta
	// girando: così il file generato è lo stesso su tutte le macchine e in CI.
	fmt.Fprintf(&b, "\nGo %s, https://go.dev/\nLicenza: BSD-3-Clause\n", strings.TrimPrefix(d.GoVersione, "go"))
	for _, t := range goTesti {
		testo(t[0], t[1])
	}

	titolo("2. Moduli Go linkati nel programma gestrip")
	b.WriteString("\n")
	for _, m := range moduli {
		fmt.Fprintf(&b, "  %-50s %-12s %s\n", m.voce.Percorso, versioneCorta(m.voce.Versione), m.voce.Licenza)
	}
	for _, m := range moduli {
		fmt.Fprintf(&b, "\n%s\n%s %s\nLicenza: %s\n", trattino, m.voce.Percorso, m.voce.Versione, m.voce.Licenza)
		for _, c := range m.voce.Contiene {
			fmt.Fprintf(&b, "Contiene: %s\n", c)
		}
		for _, f := range m.voce.Incorporati {
			fmt.Fprintf(&b, "Incorporato nel programma: %s\n", f)
		}
		for _, x := range m.voce.Esclusi {
			fmt.Fprintf(&b, "Non riprodotto: %s (%s)\n", x.File, x.Motivo)
		}
		for _, s := range m.voce.Sorgenti {
			if s.Escluso != "" {
				fmt.Fprintf(&b, "Non riprodotto: il testo nei commenti di %s, %s (%s)\n", s.File, s.Cosa, s.Escluso)
			}
		}
		for _, t := range m.testi {
			testo(t[0], t[1])
		}
		for i, s := range m.voce.Sorgenti {
			if s.Escluso != "" {
				continue
			}
			trovati := m.sorgenti[i]
			if s.UnoSolo && len(trovati) > 1 {
				trovati = []string{trovati[0] + fmt.Sprintf("\n\n(Se ne riporta uno: ci sono altri %d avvisi con la stessa licenza, che cambiano negli anni e nella descrizione del file.)", len(trovati)-1)}
			}
			testo("dai commenti di "+s.File+": "+s.Cosa, strings.Join(trovati, "\n\n")+"\n")
		}
	}

	titolo("3. Codice di terzi contenuto nei moduli Go")
	b.WriteString("\nI testi delle licenze sono nella voce del modulo, nella sezione 2.\n\n")
	for _, m := range moduli {
		for _, c := range m.voce.Contiene {
			fmt.Fprintf(&b, "- dentro %s: %s\n", m.voce.Percorso, c)
		}
	}

	titolo("4. File di terzi incorporati nel programma (caratteri, file statici)")
	terzi := slices.Clone(e.FileTerzi)
	slices.SortFunc(terzi, func(a, b FileDiTerzi) int { return strings.Compare(a.File, b.File) })
	scritti := map[string]bool{}
	for _, t := range terzi {
		fmt.Fprintf(&b, "\n%s\n  %s %s\n  Licenza: %s\n  Fonte: %s\n  SHA-256: %s\n  Testo della licenza: %s\n",
			t.File, t.Componente, t.Versione, t.Licenza, t.Fonte, t.SHA256, t.TestoLicenza)
	}
	for _, t := range terzi {
		if scritti[t.TestoLicenza] {
			continue
		}
		scritti[t.TestoLicenza] = true
		tl, err := leggiTesto(filepath.Join(d.Radice, filepath.FromSlash(t.TestoLicenza)))
		if err != nil {
			return nil, err
		}
		b.WriteString("\n" + trattino + "\n")
		testo(t.TestoLicenza, tl)
	}

	titolo("5. Programmi separati installati accanto a GestRip")
	for _, p := range e.Programmi {
		fmt.Fprintf(&b, "\n%s\nLicenza: %s\nFonte: %s\n%s\n", p.Nome, p.Licenza, p.Fonte, aCapo(p.Uso, 78))
		testo("LICENSE di "+p.Nome, strings.TrimRight(p.Testo, "\n")+"\n")
	}

	titolo("6. Modelli dell'IA del catalogo")
	b.WriteString(`
I pesi dei modelli non sono nel repo né nel programma: GestRip li scarica e li
verifica dal catalogo (internal/modelli/catalogo.json). Per ogni modello si
indicano il file, l'indirizzo da cui GestRip lo scarica e l'identificativo della
licenza dei pesi; il testo intero della licenza lo pubblica chi distribuisce il
modello, insieme ai pesi.
`)
	if len(d.Catalogo.Modelli) == 0 {
		b.WriteString("\nIl catalogo dei modelli è vuoto: oggi GestRip non scarica nessun modello.\n")
	}
	for _, v := range d.Catalogo.Modelli {
		fmt.Fprintf(&b, "\n%s\n  File: %s\n  Indirizzo: %s\n  Licenza: %s\n", v.Nome, v.File, v.URL, v.Licenza)
	}

	for i, p := range e.Python {
		titolo(fmt.Sprintf("%d. %s", 7+i, titoloPython(p)))
		fmt.Fprintf(&b, "\n%s\n\nPacchetti Python (%s):\n\n", aCapo(p.Uso, 78), p.Requisiti)
		for _, k := range p.Pacchetti {
			fmt.Fprintf(&b, "  %-26s %-11s %s\n  %-26s %s\n", k.Nome, k.Versione, k.Licenza, "", k.Fonte)
			if k.Nota != "" {
				fmt.Fprintf(&b, "  %-26s (%s)\n", "", k.Nota)
			}
		}
		for _, m := range p.Modelli {
			rientra := func(s string) string { return "    " + strings.ReplaceAll(aCapo(s, 74), "\n", "\n    ") }
			fmt.Fprintf(&b, "\n%s\n  Licenza: %s\n  Fonte: %s\n  Licenza verificata su:\n%s\n  Uso:\n%s\n",
				m.Nome, m.Licenza, m.Fonte, rientra(m.Verifica), rientra(m.Uso))
		}
	}
	inGestrip := map[string]bool{}
	for _, m := range moduli {
		inGestrip[m.voce.Percorso+" "+m.voce.Versione] = true
	}
	for i, s := range e.Strumenti {
		titolo(fmt.Sprintf("%d. %s", 7+len(e.Python)+i, titoloStrumento(s)))
		fmt.Fprintf(&b, "\n%s\n\n", aCapo(s.Uso, 78))
		for _, m := range strumenti[i] {
			fmt.Fprintf(&b, "  %-50s %-12s %s\n", m.voce.Percorso, versioneCorta(m.voce.Versione), m.voce.Licenza)
		}
		for _, m := range strumenti[i] {
			fmt.Fprintf(&b, "\n%s\n%s %s\nLicenza: %s\n", trattino, m.voce.Percorso, m.voce.Versione, m.voce.Licenza)
			if inGestrip[m.voce.Percorso+" "+m.voce.Versione] {
				b.WriteString("Stessa versione linkata in gestrip: testo nella sezione 2.\n")
				continue
			}
			for _, t := range m.testi {
				testo(t[0], t[1])
			}
			for j, so := range m.voce.Sorgenti {
				if so.Escluso == "" {
					testo("dai commenti di "+so.File+": "+so.Cosa, strings.Join(m.sorgenti[j], "\n\n")+"\n")
				}
			}
		}
	}
	return []byte(b.String()), nil
}

// titoloStrumento è il titolo della sezione di uno strumento Go non distribuito.
func titoloStrumento(s StrumentoGo) string { return "Strumenti non distribuiti: " + s.Pacchetto }

// titoloPython è il titolo della sezione di un programma Python.
func titoloPython(p ProgrammaPython) string {
	return p.Nome + " (" + p.Cartella + ", non incluso nel binario gestrip)"
}

// sepPip sono le sequenze di separatori che PEP 503 riduce a un «-».
var sepPip = regexp.MustCompile(`[-_.]+`)

// nomePip è il nome normalizzato di un pacchetto Python (PEP 503): minuscole, ogni sequenza di «-», «_» e
// «.» un solo «-».
func nomePip(s string) string {
	return strings.ToLower(sepPip.ReplaceAllString(strings.TrimSpace(s), "-"))
}

// controllaPython confronta i pacchetti di ogni programma Python con il suo requirements.txt: ogni riga
// fissata con «==» (un commento in fondo va dopo uno spazio, come vuole pip), con una voce della stessa
// versione, e ogni voce nel file; nessun nome ripetuto, né nel file né fra le voci. Pacchetti e modelli
// devono avere la licenza.
func controllaPython(d Dati, e Elenco) []error {
	var errs []error
	for _, p := range e.Python {
		testo, err := os.ReadFile(filepath.Join(d.Radice, filepath.FromSlash(p.Requisiti)))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.Requisiti, err))
			continue
		}
		fissati := map[string]string{}
		for _, grezza := range strings.Split(string(testo), "\n") {
			riga := strings.TrimSpace(grezza)
			if i := strings.Index(riga, " #"); i >= 0 {
				riga = strings.TrimSpace(riga[:i])
			}
			if i := strings.Index(riga, "\t#"); i >= 0 {
				riga = strings.TrimSpace(riga[:i])
			}
			if riga == "" || strings.HasPrefix(riga, "#") {
				continue
			}
			if strings.Contains(riga, "#") {
				errs = append(errs, fmt.Errorf("%s: nella riga %q il commento va dopo uno spazio (pip non lo riconoscerebbe)", p.Requisiti, strings.TrimSpace(grezza)))
				continue
			}
			nome, versione, ok := strings.Cut(riga, "==")
			if !ok || strings.TrimSpace(versione) == "" || strings.ContainsAny(versione, "<>=!~;, ") {
				errs = append(errs, fmt.Errorf("%s: la riga %q non fissa la versione con «==»", p.Requisiti, riga))
				continue
			}
			n := nomePip(nome)
			if _, gia := fissati[n]; gia {
				errs = append(errs, fmt.Errorf("%s: il pacchetto %s è ripetuto", p.Requisiti, n))
				continue
			}
			fissati[n] = strings.TrimSpace(versione)
		}
		voci := map[string]bool{}
		for _, k := range p.Pacchetti {
			n := nomePip(k.Nome)
			if voci[n] {
				errs = append(errs, fmt.Errorf("il pacchetto Python %s ha due voci in tools/notices/elenco.go: è ripetuto", k.Nome))
				continue
			}
			voci[n] = true
			if strings.TrimSpace(k.Licenza) == "" {
				errs = append(errs, fmt.Errorf("il pacchetto Python %s non ha la licenza: aggiungila in tools/notices/elenco.go", k.Nome))
			}
			v, ok := fissati[n]
			switch {
			case !ok:
				errs = append(errs, fmt.Errorf("il pacchetto Python %s ha una voce ma non è in %s: togli la voce da tools/notices/elenco.go", k.Nome, p.Requisiti))
			case v != k.Versione:
				errs = append(errs, fmt.Errorf("il pacchetto Python %s è %s in %s ma la voce dice %s: ricontrolla la licenza e aggiorna tools/notices/elenco.go, %s",
					k.Nome, v, p.Requisiti, k.Versione, comeRigenerare))
			}
		}
		for _, n := range slices.Sorted(maps.Keys(fissati)) {
			if !voci[n] {
				errs = append(errs, fmt.Errorf("il pacchetto Python %s di %s non ha una voce: controlla la licenza e aggiungila in tools/notices/elenco.go, %s",
					n, p.Requisiti, comeRigenerare))
			}
		}
		for _, m := range p.Modelli {
			if strings.TrimSpace(m.Licenza) == "" || strings.TrimSpace(m.Verifica) == "" {
				errs = append(errs, fmt.Errorf("il modello %s non ha la licenza o la sua verifica: aggiungile in tools/notices/elenco.go", m.Nome))
			}
		}
	}
	return errs
}

// versioneCorta accorcia le pseudo-versioni per la tabella (la versione intera è nella voce).
func versioneCorta(v string) string {
	if len(v) > 12 {
		return v[:12] + "…"
	}
	return v
}

// aCapo spezza un testo in righe di al più n caratteri.
func aCapo(s string, n int) string {
	var righe []string
	r := ""
	for _, p := range strings.Fields(s) {
		if r != "" && len([]rune(r))+1+len([]rune(p)) > n {
			righe = append(righe, r)
			r = ""
		}
		if r != "" {
			r += " "
		}
		r += p
	}
	return strings.Join(append(righe, r), "\n")
}

// primaDifferenza descrive la prima riga diversa fra due versioni del file.
func primaDifferenza(a, b []byte) string {
	ra, rb := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	for i := 0; i < max(len(ra), len(rb)); i++ {
		x, y := "(fine del file)", "(fine del file)"
		if i < len(ra) {
			x = ra[i]
		}
		if i < len(rb) {
			y = rb[i]
		}
		if x != y {
			return fmt.Sprintf("prima differenza alla riga %d: nel repo %q, generato %q", i+1, taglia(x), taglia(y))
		}
	}
	return "differiscono solo per l'ultimo a capo"
}

func taglia(s string) string {
	if r := []rune(s); len(r) > 100 {
		return string(r[:100]) + "…"
	}
	return s
}

// comandoGo è il programma go da usare: $GO se c'è, se no quello nel PATH (go test e go run
// mettono in testa al PATH la cartella bin della toolchain che sta girando).
func comandoGo() string {
	if g := os.Getenv("GO"); g != "" {
		return g
	}
	return "go"
}

// ambienteProduzione è la configurazione con cui si costruisce gestrip (scripts/check, CI).
func ambienteProduzione(goarch string) []string {
	return append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+goarch, "GOFLAGS=-tags=nodynamic", "GOWORK=off")
}

type pacchettoGo struct {
	ImportPath string
	Dir        string
	Standard   bool
	EmbedFiles []string
	GoFiles    []string
	SFiles     []string
	Module     *struct {
		Path, Version, Dir string
		Main               bool
		Replace            *struct{ Path, Version, Dir string }
	}
}

// Raccogli legge lo stato vero: moduli linkati, file incorporati, licenze nel repo, catalogo.
func Raccogli(radice string) (Dati, error) {
	d := Dati{Radice: radice, Pacchetti: map[string]bool{}}
	goBin := comandoGo()

	out, err := esegui(radice, ambienteProduzione(architetture[0]), goBin, "env", "GOROOT")
	if err != nil {
		return d, err
	}
	goroot := strings.TrimSpace(string(out))
	if d.GoLicenze, err = licenzeDiGo(goroot); err != nil {
		return d, err
	}
	if d.GoVersione, err = versioneDiGo(filepath.Join(radice, "go.mod")); err != nil {
		return d, err
	}

	moduli := map[string]*ModuloLinkato{}
	incorporati := map[string]bool{}
	// relativi dà i file del pacchetto relativi alla radice del suo modulo, con /.
	relativi := func(p pacchettoGo, base string, nomi []string) ([]string, error) {
		var out []string
		for _, f := range nomi {
			r, err := filepath.Rel(base, filepath.Join(p.Dir, f))
			if err != nil {
				return nil, err
			}
			out = append(out, filepath.ToSlash(r))
		}
		return out, nil
	}
	for _, arch := range architetture {
		out, err := esegui(radice, ambienteProduzione(arch), goBin, "list", "-deps",
			"-json=ImportPath,Dir,Standard,EmbedFiles,GoFiles,SFiles,Module", "./cmd/gestrip")
		if err != nil {
			return d, err
		}
		dec := json.NewDecoder(bytes.NewReader(out))
		for {
			var p pacchettoGo
			if err := dec.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return d, fmt.Errorf("go list: %w", err)
			}
			if p.Standard || p.Module == nil {
				continue
			}
			if p.Module.Main {
				fs, err := relativi(p, radice, p.EmbedFiles)
				if err != nil {
					return d, err
				}
				for _, f := range fs {
					incorporati[f] = true
				}
				continue
			}
			if p.Module.Replace != nil {
				return d, fmt.Errorf("il modulo %s è sostituito (replace in go.mod): tools/notices non lo gestisce ancora, va aggiornato", p.Module.Path)
			}
			d.Pacchetti[p.ImportPath] = true
			m := moduli[p.Module.Path]
			if m == nil {
				m = &ModuloLinkato{Percorso: p.Module.Path, Versione: p.Module.Version, Dir: p.Module.Dir}
				moduli[p.Module.Path] = m
			}
			comp, err := relativi(p, p.Module.Dir, append(slices.Clone(p.GoFiles), p.SFiles...))
			if err != nil {
				return d, err
			}
			inc, err := relativi(p, p.Module.Dir, p.EmbedFiles)
			if err != nil {
				return d, err
			}
			m.Compilati = append(m.Compilati, comp...)
			m.Incorporati = append(m.Incorporati, inc...)
		}
	}
	for _, m := range moduli {
		slices.Sort(m.Compilati)
		m.Compilati = slices.Compact(m.Compilati)
		slices.Sort(m.Incorporati)
		m.Incorporati = slices.Compact(m.Incorporati)
		d.Moduli = append(d.Moduli, *m)
	}
	slices.SortFunc(d.Moduli, func(a, b ModuloLinkato) int { return strings.Compare(a.Percorso, b.Percorso) })
	for f := range incorporati {
		d.Incorporati = append(d.Incorporati, f)
	}
	d.Strumenti = map[string][]ModuloLinkato{}
	for _, s := range elencoDelRepo().Strumenti {
		if d.Strumenti[s.Pacchetto], err = moduliDiStrumento(radice, goBin, s.Pacchetto); err != nil {
			return d, err
		}
	}
	slices.Sort(d.Incorporati)

	// I file che git potrebbe committare (tracciati e nuovi non ignorati), come scripts/githooks.
	out, err = esegui(radice, nil, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return d, err
	}
	for f := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		if f != "" && èFileDiLicenza(path.Base(f)) {
			if _, err := os.Stat(filepath.Join(radice, filepath.FromSlash(f))); err == nil {
				d.LicenzeRepo = append(d.LicenzeRepo, f)
			}
		}
	}
	slices.Sort(d.LicenzeRepo)
	d.LicenzeRepo = slices.Compact(d.LicenzeRepo)

	cat, err := os.ReadFile(filepath.Join(radice, "internal", "modelli", "catalogo.json"))
	if err != nil {
		return d, err
	}
	d.Catalogo, err = modelli.Leggi(bytes.NewReader(cat))
	return d, err
}

// versioneDiGo è la toolchain di go.mod (la riga toolchain, se no la riga go).
func versioneDiGo(gomod string) (string, error) {
	b, err := os.ReadFile(gomod)
	if err != nil {
		return "", err
	}
	v := ""
	for r := range strings.Lines(string(b)) {
		c := strings.Fields(r)
		if len(c) == 2 && c[0] == "toolchain" {
			return c[1], nil
		}
		if len(c) == 2 && c[0] == "go" {
			v = "go" + c[1]
		}
	}
	if v == "" {
		return "", fmt.Errorf("%s: manca la riga go", gomod)
	}
	return v, nil
}

func esegui(dir string, env []string, nome string, arg ...string) ([]byte, error) {
	c := exec.Command(nome, arg...)
	c.Dir, c.Env = dir, env
	var errOut bytes.Buffer
	c.Stderr = &errOut
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", nome, strings.Join(arg, " "), err, taglia(strings.TrimSpace(errOut.String())))
	}
	return out, nil
}

// moduliDiStrumento dà i moduli di terzi linkati in uno strumento Go del repo (le due architetture, come gestrip).
func moduliDiStrumento(radice, goBin, pacchetto string) ([]ModuloLinkato, error) {
	moduli := map[string]*ModuloLinkato{}
	for _, arch := range architetture {
		out, err := esegui(radice, ambienteProduzione(arch), goBin, "list", "-deps",
			"-json=ImportPath,Dir,Standard,EmbedFiles,GoFiles,SFiles,Module", pacchetto)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(out))
		for {
			var p pacchettoGo
			if err := dec.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, fmt.Errorf("go list %s: %w", pacchetto, err)
			}
			if p.Standard || p.Module == nil || p.Module.Main {
				continue
			}
			if p.Module.Replace != nil {
				return nil, fmt.Errorf("il modulo %s è sostituito (replace in go.mod): tools/notices non lo gestisce ancora, va aggiornato", p.Module.Path)
			}
			m := moduli[p.Module.Path]
			if m == nil {
				m = &ModuloLinkato{Percorso: p.Module.Path, Versione: p.Module.Version, Dir: p.Module.Dir}
				moduli[p.Module.Path] = m
			}
			for _, nomi := range [][]string{append(slices.Clone(p.GoFiles), p.SFiles...), p.EmbedFiles} {
				for _, f := range nomi {
					r, err := filepath.Rel(p.Module.Dir, filepath.Join(p.Dir, f))
					if err != nil {
						return nil, err
					}
					if slices.Contains(p.EmbedFiles, f) {
						m.Incorporati = append(m.Incorporati, filepath.ToSlash(r))
					} else {
						m.Compilati = append(m.Compilati, filepath.ToSlash(r))
					}
				}
			}
		}
	}
	var out []ModuloLinkato
	for _, m := range moduli {
		slices.Sort(m.Compilati)
		m.Compilati = slices.Compact(m.Compilati)
		slices.Sort(m.Incorporati)
		m.Incorporati = slices.Compact(m.Incorporati)
		out = append(out, *m)
	}
	slices.SortFunc(out, func(a, b ModuloLinkato) int { return strings.Compare(a.Percorso, b.Percorso) })
	return out, nil
}
