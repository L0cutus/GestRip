package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/modelli"
)

// catalogoDiProva scrive un catalogo con una voce «prova» per i byte dati, servita da url.
func catalogoDiProva(t *testing.T, url string, dati []byte) string {
	t.Helper()
	s := sha256.Sum256(dati)
	p := filepath.Join(t.TempDir(), "catalogo.json")
	testo := fmt.Sprintf(`{"versione": 1, "modelli": [{"nome": "prova", "file": "prova.gguf", "url": %q, "dimensione": %d, "sha256": %q, "licenza": "Apache-2.0"}]}`,
		url, len(dati), hex.EncodeToString(s[:]))
	if err := os.WriteFile(p, []byte(testo), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func cartellaModelli(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.Chmod(d, 0o700); err != nil {
		t.Fatal(err)
	}
	return d
}

// Le opzioni: azione, -cartella e -catalogo prima del nome, nome obbligatorio per scarica e vietato
// per elenco; tutto il resto è un uso sbagliato.
func TestOpzioniDiModelli(t *testing.T) {
	o, err := opzioniDiModelli([]string{"scarica", "-cartella", "/x", "-catalogo", "c.json", "prova"})
	if err != nil || o != (opzioniModelli{Azione: "scarica", Nome: "prova", Cartella: "/x", Catalogo: "c.json",
		Config: apparecchio.PercorsoConfigurazione}) {
		t.Errorf("%+v %v", o, err)
	}
	// Senza -cartella la cartella resta da prendere dal file dell'apparecchio (-config, di default quello vero).
	if o, err := opzioniDiModelli([]string{"verifica"}); err != nil || o.Cartella != "" || o.Nome != "" ||
		o.Config != apparecchio.PercorsoConfigurazione {
		t.Errorf("default: %+v %v", o, err)
	}
	if o, err := opzioniDiModelli([]string{"elenco", "-config", "/etc/altro.conf"}); err != nil || o.Config != "/etc/altro.conf" || o.Cartella != "" {
		t.Errorf("-config: %+v %v", o, err)
	}
	for _, args := range [][]string{
		nil, {"scarica"}, {"elenco", "prova"}, {"cancella", "prova"}, {"verifica", "a", "b"},
		{"scarica", "-chiave", "x", "prova"}, {"scarica", "-cartella", "", "prova"},
	} {
		if _, err := opzioniDiModelli(args); !errors.Is(err, errUsoModelli) {
			t.Errorf("%q: %v", args, err)
		}
	}
}

// Il comando, nel processo: elenco, scarica (dal server finto), di nuovo scarica (già presente),
// verifica; un nome sconosciuto e un catalogo sbagliato danno i loro errori.
func TestComandoModelli(t *testing.T) {
	dati := bytes.Repeat([]byte("pesi inventati "), 20000)
	var richieste atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		richieste.Add(1)
		http.ServeContent(w, r, "prova.gguf", time.Time{}, bytes.NewReader(dati))
	}))
	t.Cleanup(s.Close)
	catalogo := catalogoDiProva(t, s.URL+"/prova.gguf", dati)
	cartella := cartellaModelli(t)
	sc := &modelli.Scaricatore{Client: s.Client(), SpazioLibero: func(string) (uint64, error) { return 1 << 40, nil },
		Tentativi: 1, Attesa: time.Millisecond, Inattivita: 10 * time.Second}
	esegui := func(azione, nome string) (string, string, error) {
		var out, avvisi bytes.Buffer
		err := comandoModelli(context.Background(), opzioniModelli{Azione: azione, Nome: nome, Cartella: cartella, Catalogo: catalogo}, sc, &out, &avvisi)
		return out.String(), avvisi.String(), err
	}

	out, _, err := esegui("elenco", "")
	if err != nil || !strings.Contains(out, "prova\tprova.gguf\t") || !strings.Contains(out, "licenza Apache-2.0\tnon scaricato") {
		t.Errorf("elenco: %q %v", out, err)
	}
	out, _, err = esegui("verifica", "")
	if err != nil || out != "prova: non scaricato\n" {
		t.Errorf("verifica senza modelli scaricati: %q %v", out, err)
	}
	if _, _, err := esegui("verifica", "prova"); !errors.Is(err, errVerificaModelli) {
		t.Errorf("verifica per nome di un modello assente: %v", err)
	}
	out, avvisi, err := esegui("scarica", "prova")
	if err != nil || !strings.HasPrefix(out, "prova: scaricato e verificato (SHA-256) in "+cartella) {
		t.Fatalf("scarica: %q %v", out, err)
	}
	if !strings.Contains(avvisi, "gestrip: prova: 100%") {
		t.Errorf("avanzamento: %q", avvisi)
	}
	out, _, err = esegui("scarica", "prova")
	if err != nil || !strings.Contains(out, "già presente e verificato") || richieste.Load() != 1 {
		t.Errorf("di nuovo: %q %v, %d richieste", out, err, richieste.Load())
	}
	out, _, err = esegui("verifica", "prova")
	if err != nil || out != "prova: verificato\n" {
		t.Errorf("verifica: %q %v", out, err)
	}
	out, _, _ = esegui("elenco", "")
	if !strings.Contains(out, "presente (da verificare") {
		t.Errorf("elenco dopo: %q", out)
	}

	// Il file finale rovinato: verifica lo dice, scarica non lo sovrascrive.
	p := filepath.Join(cartella, "prova.gguf")
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	rovinato := bytes.Clone(dati)
	rovinato[0] = 'P'
	if err := os.WriteFile(p, rovinato, 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err = esegui("verifica", "")
	if !errors.Is(err, errVerificaModelli) || !strings.Contains(out, "prova: impronta SHA-256 sbagliata (non è il file del catalogo") {
		t.Errorf("verifica del rovinato: %q %v", out, err)
	}
	_, _, err = esegui("scarica", "prova")
	if !errors.Is(err, modelli.ErrFinaleDiverso) || !strings.Contains(err.Error(), "non lo sovrascrivo") {
		t.Errorf("scarica sopra il rovinato: %v", err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, rovinato) || richieste.Load() != 1 {
		t.Error("file rovinato sovrascritto o riscaricato")
	}

	// Una cartella che non si legge non è «non scaricato».
	if err := os.Chmod(cartella, 0); err != nil {
		t.Fatal(err)
	}
	out, _, err = esegui("elenco", "")
	if errChmod := os.Chmod(cartella, 0o700); errChmod != nil {
		t.Fatal(errChmod)
	}
	if os.Geteuid() != 0 && (err != nil || !strings.Contains(out, "non si legge (permission denied)")) {
		t.Errorf("elenco con la cartella illeggibile: %q %v", out, err)
	}

	if _, _, err := esegui("scarica", "altro"); !errors.Is(err, errModelloSconosciuto) {
		t.Errorf("nome sconosciuto: %v", err)
	}
	if err := os.WriteFile(catalogo, []byte(`{"versione": 1, "modelli": [{"nome": "x"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := esegui("elenco", ""); !errors.Is(err, modelli.ErrCatalogo) {
		t.Errorf("catalogo sbagliato: %v", err)
	}
}

// Uno scaricamento interrotto dice di quanto e come riprendere; il .parziale si vede in elenco e
// verifica.
func TestComandoModelliInterrotto(t *testing.T) {
	dati := bytes.Repeat([]byte("pesi inventati "), 20000)
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", fmt.Sprint(len(dati)))
			_, _ = w.Write(dati[:len(dati)/2]) // il client può aver già chiuso: non conta
		} else { // la ripresa: 206 giusto, poi la connessione cade di nuovo subito
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", len(dati)/2, len(dati)-1, len(dati)))
			w.Header().Set("Content-Length", fmt.Sprint(len(dati)-len(dati)/2))
			w.WriteHeader(http.StatusPartialContent)
		}
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(s.Close)
	o := opzioniModelli{Azione: "scarica", Nome: "prova", Cartella: cartellaModelli(t), Catalogo: catalogoDiProva(t, s.URL+"/p", dati)}
	sc := &modelli.Scaricatore{Client: s.Client(), SpazioLibero: func(string) (uint64, error) { return 1 << 40, nil },
		Tentativi: 1, Attesa: time.Millisecond, Inattivita: 10 * time.Second}
	var out, avvisi bytes.Buffer
	err := comandoModelli(context.Background(), o, sc, &out, &avvisi)
	if err == nil || !strings.Contains(err.Error(), "scaricamento interrotto a 0,1 MiB di 0,3 MiB") || !strings.Contains(err.Error(), "rilancia «gestrip modelli scarica prova»") {
		t.Errorf("errore %v", err)
	}
	out.Reset()
	o.Azione, o.Nome = "elenco", ""
	if err := comandoModelli(context.Background(), o, sc, &out, &avvisi); err != nil || !strings.Contains(out.String(), "scaricamento a metà (0,1 MiB)") {
		t.Errorf("elenco: %q %v", out.String(), err)
	}
	out.Reset()
	o.Azione = "verifica"
	if err := comandoModelli(context.Background(), o, sc, &out, &avvisi); err != nil || !strings.Contains(out.String(), "riprende") {
		t.Errorf("verifica: %q %v", out.String(), err)
	}
}

// gestrip modelli, processo vero: 2 per un uso sbagliato o un nome sconosciuto, 1 per un catalogo
// sbagliato o un modello rovinato, 0 per elenco e verifica a posto; il catalogo del binario si legge.
func TestModelliProcesso(t *testing.T) {
	dati := []byte("pesi inventati")
	catalogo := catalogoDiProva(t, "https://esempio.invalid/p", dati)
	cartella := cartellaModelli(t)
	rotto := filepath.Join(t.TempDir(), "rotto.json")
	if err := os.WriteFile(rotto, []byte(`{"versione": 3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		nome   string
		args   []string
		uscita int
		stdout string // contenuto
		stderr string // contenuto
	}{
		{"senza azione", nil, 2, "", "gestrip: uso: gestrip modelli"},
		{"azione sconosciuta", []string{"cancella"}, 2, "", "gestrip: uso: gestrip modelli"},
		{"scarica senza nome", []string{"scarica", "-cartella", cartella}, 2, "", "gestrip: uso: gestrip modelli"},
		{"nome sconosciuto", []string{"scarica", "-cartella", cartella, "-catalogo", catalogo, "altro"}, 2, "", "modello sconosciuto"},
		{"catalogo del binario", []string{"elenco", "-cartella", cartella}, 0, "il catalogo non ha modelli", ""},
		{"catalogo sbagliato", []string{"elenco", "-cartella", cartella, "-catalogo", rotto}, 1, "", "versione 3"},
		{"verifica a posto", []string{"verifica", "-cartella", cartella, "-catalogo", catalogo}, 0, "prova: non scaricato", ""},
		{"verifica per nome", []string{"verifica", "-cartella", cartella, "-catalogo", catalogo, "prova"}, 1, "prova: non scaricato", "verifica dei modelli non riuscita"},
	} {
		var stdout bytes.Buffer
		cmd, righe := figlioCon(t, func(c *exec.Cmd) { c.Stdout = &stdout }, nil, append([]string{"modelli"}, c.args...)...)
		var stderr strings.Builder
		for r := range righe {
			stderr.WriteString(r + "\n")
		}
		err := cmd.Wait()
		var ue *exec.ExitError
		codice := 0
		if errors.As(err, &ue) {
			codice = ue.ExitCode()
		} else if err != nil {
			t.Fatalf("%s: %v", c.nome, err)
		}
		if codice != c.uscita || !strings.Contains(stdout.String(), c.stdout) || !strings.Contains(stderr.String(), c.stderr) {
			t.Errorf("%s: uscita %d\nstdout:\n%s\nstderr:\n%s", c.nome, codice, stdout.String(), stderr.String())
		}
	}
}

// Senza -cartella «gestrip modelli» usa modelli_cartella del file dell'apparecchio (slice 203, C3), o la cartella di
// default se la riga o il file mancano; -cartella vince sempre. Un file dell'apparecchio rotto è un errore.
func TestModelliCartellaDalFile(t *testing.T) {
	dati := []byte("pesi inventati per la cartella del file")
	catalogo := catalogoDiProva(t, "https://esempio.invalid/p", dati)
	dalFile := cartellaModelli(t)
	if err := os.WriteFile(filepath.Join(dalFile, "prova.gguf"), dati, 0o400); err != nil {
		t.Fatal(err)
	}
	conf := configurazione(t, "modelli_cartella = "+dalFile+"\n")
	verifica := func(o opzioniModelli) (string, error) {
		var out, avvisi bytes.Buffer
		err := comandoModelli(context.Background(), o, nil, &out, &avvisi)
		return out.String(), err
	}
	o := opzioniModelli{Azione: "verifica", Nome: "prova", Catalogo: catalogo, Config: conf}
	if out, err := verifica(o); err != nil || !strings.Contains(out, "prova: verificato") {
		t.Errorf("cartella dal file: %q %v", out, err)
	}
	o.Cartella = cartellaModelli(t) // -cartella vince: lì il modello non c'è
	if out, err := verifica(o); !errors.Is(err, errVerificaModelli) || !strings.Contains(out, "prova: non scaricato") {
		t.Errorf("-cartella prima del file: %q %v", out, err)
	}
	o.Cartella = ""
	o.Config = configurazione(t, "modelli_cartella = relativa\n")
	if _, err := verifica(o); err == nil || !strings.Contains(err.Error(), "modelli_cartella") {
		t.Errorf("file rotto: %v", err)
	}
	// La ricetta dell'estrazione, con il catalogo vuoto del binario e un programma che non c'è, non ferma il comando.
	o.Config = configurazione(t, "modelli_cartella = "+dalFile+"\nsidecar_estrazione_modello = prova\n"+
		"sidecar_estrazione_programma = /non/c/e/llama-server\nsidecar_estrazione_porta = 27301\n")
	if out, err := verifica(o); err != nil || !strings.Contains(out, "prova: verificato") {
		t.Errorf("con la ricetta: %q %v", out, err)
	}
	for _, c := range []string{"", filepath.Join(t.TempDir(), "manca.conf")} {
		if d, err := cartellaDiModelli(opzioniModelli{Config: c}); err != nil || d != modelli.CartellaDiDefault {
			t.Errorf("config %q: %q %v", c, d, err)
		}
	}
	if d, err := cartellaDiModelli(opzioniModelli{Config: conf, Cartella: "/x"}); err != nil || d != "/x" {
		t.Errorf("-cartella: %q %v", d, err)
	}
}
