// Comando banco: il banco a scatola chiusa (PIANO §4). Gli stessi scenari girano sullo
// standalone (istanza isolata e sintetica) e sul Go, e si confrontano le risposte.
//
// Sull'host (docker senza sudo: lanciare sotto `sg docker -c '…'`):
//
//	banco su       -nome N -immagine gestrip-standalone:fab-225 -gestrip BIN [-dati sintetici-import]
//	banco esegui   -nome N -banco BIN [-scenari DIR] [-deviazioni FILE] [-browser-scenari DIR] [-senza-browser]
//	banco giu      -nome N
//	banco controlla                 # avanzi con il prefisso grgo-, rc=1 se ce ne sono
//
// Con -dati sintetici-import le due istanze partono dagli stessi dati sintetici (catena.go):
// cattura Flask sintetica → legacy import dello standalone → decifratura → gestrip import.
//
// Dentro il container del banco, sulla rete interna:
//
//	banco confronta -standalone URL -go URL -ca FILE -scenari DIR -deviazioni FILE [-inventario FILE] [-dati sintetici-import]
//	banco attendi URL…
//
// Con -dati sintetici-import confronta riceve anche il Go con il canale Telegram acceso e il bot finto
// (slice 074b, gotelegram.go): -go-telegram URL -bot URL, per gli scenari con "istanza": "go-telegram".
// Il bot finto è un sottocomando dello stesso binario, nel suo container della rete interna:
//
//	banco bot-finto [-ascolta :8081]
//
// Il modello finto (slice 106, modellofinto.go) è un altro sottocomando, per le slice 107-108:
//
//	banco modello-finto [-ascolta :8082]
//
// Il server SFTP finto delle schermate del manuale (slice 196, sftpfinto.go), acceso solo da banco manuale:
//
//	banco sftp-finto [-ascolta :23]
//
// Il livello browser (browser.go) gira alla fine di esegui, nel container grgo-<nome>-browser;
// sull'host si può rifare il solo confronto da un file di osservazioni:
//
//	banco immagine-browser          # costruisce grgo-banco-browser con l'impronta dei suoi file
//	banco confronta-browser -osservazioni FILE [-scenari DIR] [-deviazioni FILE] [-inventario FILE] [-dati sintetici-import] [-esito FILE]
//
// Le schermate del manuale (manuale.go), sul solo Go di un'istanza nuova con i dati sintetici:
//
//	banco manuale -nome N [-schermate FILE] [-script FILE] [-uscita DIR]
package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: banco su|esegui|giu|controlla|confronta|attendi|confronta-browser|immagine-browser|manuale|bot-finto|modello-finto|sftp-finto …")
		os.Exit(2)
	}
	var err error
	args := os.Args[2:]
	switch os.Args[1] {
	case "su":
		err = cmdSu(args)
	case "esegui":
		err = cmdEsegui(args)
	case "giu":
		err = cmdGiu(args)
	case "controlla":
		err = cmdControlla()
	case "confronta":
		err = cmdConfronta(args)
	case "attendi":
		err = cmdAttendi(args)
	case "confronta-browser":
		err = cmdConfrontaBrowser(args)
	case "immagine-browser":
		err = cmdImmagineBrowser(args)
	case "manuale":
		err = cmdManuale(args)
	case "bot-finto":
		err = cmdBotFinto(args)
	case "modello-finto":
		err = cmdModelloFinto(args)
	case "sftp-finto":
		err = cmdSFTPFinto(args)
	default:
		err = fmt.Errorf("comando sconosciuto %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "banco:", err)
		os.Exit(1)
	}
}

func clientCon(ca string) (*http.Client, error) {
	pool := x509.NewCertPool()
	if ca != "" {
		pem, err := os.ReadFile(ca)
		if err != nil {
			return nil, err
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("CA non valida")
		}
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}},
	}, nil
}

func cmdConfronta(args []string) error {
	fs := flag.NewFlagSet("confronta", flag.ExitOnError)
	su := fs.String("standalone", "", "URL di base dello standalone isolato")
	gx := fs.String("go", "", "URL di base del Go")
	ca := fs.String("ca", "", "CA dell'istanza sintetica")
	dir := fs.String("scenari", "/banco/scenari", "cartella degli scenari")
	devf := fs.String("deviazioni", "/banco/deviazioni.json", "deviazioni attese")
	inv := fs.String("inventario", "", "inventario (per controllare che ogni D-xx sia approvata)")
	esito := fs.String("esito", "", "file JSON con l'esito per scenario, per tools/copertura -banco")
	credDir := fs.String("credenziali", "", "cartella con email e password del titolare e del dipendente sintetici")
	dati := fs.String("dati", "", "i dati da cui sono partite le istanze, come in banco su: vuoto (account seminati) o "+
		datiSinteticiImport+"; sceglie le attese atteso_dati degli scenari")
	goTg := fs.String("go-telegram", "", "URL di base del Go con il canale Telegram acceso (slice 074b), con -bot")
	bot := fs.String("bot", "", "URL di base del bot finto (slice 074b), con -go-telegram")
	_ = fs.Parse(args) // ExitOnError: con un errore esce da sola
	if fs.NArg() > 0 {
		return fmt.Errorf("argomenti in più non riconosciuti: %v", fs.Args())
	}
	if _, err := modalitaDati(*dati); err != nil {
		return err
	}
	c, err := clientCon(*ca)
	if err != nil {
		return err
	}
	tg, err := istanzeDaFlag(*goTg, *bot, c)
	if err != nil {
		return err
	}
	ss, err := leggiScenari(*dir)
	if err != nil {
		return err
	}
	f, err := leggiFile(*devf)
	if err != nil {
		return err
	}
	devs, err := leggiDeviazioni(f)
	if err != nil {
		return err
	}
	if err := controllaApprovate(devs, deviazioniSoloGo(ss), *inv); err != nil {
		return err
	}
	var cred credenziali
	if *credDir != "" {
		for nome, dest := range map[string]*string{"email": &cred.Email, "password": &cred.Password,
			"dipendente_email": &cred.EmailDipendente, "dipendente_password": &cred.PasswordDipendente} {
			b, err := os.ReadFile(filepath.Join(*credDir, nome))
			if err != nil {
				return err
			}
			*dest = strings.TrimSpace(string(b))
		}
		// Il token della vendita sintetica (slice 161): c'è solo con un'istanza della catena; senza, gli scenari che lo
		// usano danno un errore che lo dice.
		tk, err := leggiTokenVendita(filepath.Join(*credDir, "token_vendita"))
		switch {
		case err == nil:
			cred.TokenVendita = tk
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	fmt.Println("dati:", datiDi(*dati != ""))
	rap := eseguiScenariTutti(ss, devs, istanza{"standalone", *su, c}, istanza{"go", *gx, c}, tg, cred, *dati)
	for _, r := range rap.Righe {
		fmt.Println(r)
	}
	for _, e := range rap.Errori {
		fmt.Println("ERRORE", e)
	}
	fmt.Printf("scenari %d, passi %d, differenze attese %d, inattese %d, errori %d, non provati con questi dati %d\n",
		rap.Scenari, rap.Passi, rap.Attese, rap.Inattese, len(rap.Errori), len(rap.NonProvati))
	if *esito != "" {
		// dati: con quali dati ha girato, perché la copertura conti solo gli scenari che lì provano
		// qualcosa (prova_con); non_provati non hanno un esito.
		b, _ := json.MarshalIndent(map[string]any{"verde": rap.ok(), "dati": datiDi(*dati != ""), "scenari": rap.Verdi,
			"non_provati": nonNil(rap.NonProvati), "inventario_controllato": *inv != "",
			"quando": time.Now().UTC().Format(time.RFC3339)}, "", "  ")
		if err := os.WriteFile(*esito, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	if !rap.ok() {
		return errors.New("banco rosso")
	}
	fmt.Println("BANCO VERDE")
	return nil
}

// nonNil scrive [] e non null in JSON.
func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// deviazioniSoloGo sono le deviazioni dei passi solo_go e solo_standalone (e dei normalizzatori) degli scenari, senza
// ripetizioni.
func deviazioniSoloGo(ss []scenario) []string {
	var out []string
	for _, s := range ss {
		for _, p := range s.Passi {
			for _, id := range append([]string{p.SoloGo, p.SoloStandalone}, idNormalizzatori(p.Normalizza)...) {
				if id != "" && !slices.Contains(out, id) {
					out = append(out, id)
				}
			}
		}
	}
	return out
}

func leggiScenari(dir string) ([]scenario, error) {
	nomi, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(nomi)
	if len(nomi) == 0 {
		return nil, fmt.Errorf("nessuno scenario in %s", dir)
	}
	var ss []scenario
	visti := map[string]bool{}
	for _, n := range nomi {
		f, err := leggiFile(n)
		if err != nil {
			return nil, err
		}
		s, err := leggiScenario(filepath.Base(n), f)
		if err != nil {
			return nil, err
		}
		if visti[s.Nome] {
			return nil, fmt.Errorf("scenario %q duplicato", s.Nome)
		}
		visti[s.Nome] = true
		ss = append(ss, s)
	}
	// Quelli con in_fondo dopo tutti gli altri; l'ordine dei nomi resta dentro ogni gruppo.
	slices.SortStableFunc(ss, func(a, b scenario) int {
		switch {
		case a.InFondo == b.InFondo:
			return 0
		case b.InFondo:
			return -1
		}
		return 1
	})
	return ss, nil
}

// cmdAttendi aspetta che ogni URL risponda 200 (al massimo 3 minuti).
func cmdAttendi(args []string) error {
	fs := flag.NewFlagSet("attendi", flag.ExitOnError)
	ca := fs.String("ca", "", "CA dell'istanza sintetica")
	_ = fs.Parse(args) // ExitOnError: con un errore esce da sola
	c, err := clientCon(*ca)
	if err != nil {
		return err
	}
	c.Timeout = 3 * time.Second
	fine := time.Now().Add(3 * time.Minute)
	for _, u := range fs.Args() {
		for {
			res, err := c.Get(u)
			if err == nil {
				_ = res.Body.Close() // risposta letta solo per il codice
				if res.StatusCode == 200 {
					break
				}
			}
			if time.Now().After(fine) {
				return fmt.Errorf("%s non risponde 200 (ultimo errore: %v)", u, err)
			}
			time.Sleep(2 * time.Second)
		}
	}
	return nil
}

// leggiFile legge tutto il file: niente da chiudere, quindi nessun errore di chiusura ignorato.
func leggiFile(p string) (*bytes.Reader, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(b), nil
}
