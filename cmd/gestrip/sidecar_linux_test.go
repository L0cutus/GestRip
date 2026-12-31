package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/web"
)

// argSidecarFinto: con «sidecar-finto <porta>» il binario dei test fa da sidecar (/health 200); a
// SIGTERM esce dopo 300 ms.
const argSidecarFinto = "sidecar-finto"

func sidecarFinto(porta string) int {
	l, err := net.Listen("tcp", "127.0.0.1:"+porta)
	if err != nil {
		return 7
	}
	go func() { time.Sleep(time.Minute); os.Exit(8) }() // un test caduto non lo lascia acceso
	// Un arresto che prende un po' di tempo (come un server che chiude): serve deve aspettarlo.
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	go func() { <-term; time.Sleep(300 * time.Millisecond); os.Exit(0) }()
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	// L'estrazione dell'AI del negozio (slice 201e-1): una scheda nel formato corto, solo senza chiave (una richiesta con
	// Authorization ha 401, così un test vede la chiave remota arrivata al locale).
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"model":"finto-del-sidecar","choices":[{"message":{"role":"assistant","content":"{\"d\": \"anello del sidecar\"}"}}]}`)
	})
	_ = http.Serve(l, mux)
	return 9
}

// nomeLlamaFinto è il nome del collegamento al binario dei test che fa da llama-server per la ricetta fissa
// dell'estrazione (slice 203): TestMain lo riconosce dal nome con cui è avviato (os.Args[0]).
const nomeLlamaFinto = "llama-server-finto"

// datiModelloFinto sono i byte del modello inventato del catalogo di prova.
var datiModelloFinto = []byte("pesi inventati per i test di serve, slice 203\n")

// fileModelloAtteso sta accanto al collegamento llama-server-finto e contiene il percorso del modello che il finto
// deve ricevere con -m: il test lo scrive da fuori, così né il percorso né l'ambiente del figlio dipendono dagli
// argomenti che si stanno controllando.
const fileModelloAtteso = "modello-atteso"

// llamaFinto fa da llama-server: accetta solo gli argomenti esatti della ricetta (ArgomentiEstrazione con il modello
// scritto dal test in fileModelloAtteso e la porta al posto del segnaposto) e l'ambiente che ha solo
// CUDA_VISIBLE_DEVICES vuoto, altrimenti esce con 6 (e il sidecar non è mai pronto); poi fa da sidecar finto sulla
// porta.
func llamaFinto(argomenti []string) int {
	modello, err := os.ReadFile(filepath.Join(filepath.Dir(os.Args[0]), fileModelloAtteso))
	if err != nil || len(argomenti) < 6 {
		return 6
	}
	porta := argomenti[5]
	attesi := apparecchio.ArgomentiEstrazione(string(modello))
	for i, a := range attesi {
		attesi[i] = strings.ReplaceAll(a, sidecar.SegnapostoPorta, porta)
	}
	if !slices.Equal(argomenti, attesi) || !slices.Equal(os.Environ(), []string{"CUDA_VISIBLE_DEVICES="}) {
		return 6
	}
	return sidecarFinto(porta)
}

// ricettaDiProva prepara la ricetta dell'estrazione per serve: un catalogo con una voce, la cartella dei modelli con
// il modello buono, il collegamento llama-server-finto al binario dei test e la porta. Dà il testo del file
// dell'apparecchio, il catalogo e il percorso del modello.
func ricettaDiProva(t *testing.T, porta int) (string, *modelli.Catalogo, string) {
	t.Helper()
	s := sha256.Sum256(datiModelloFinto)
	cat := &modelli.Catalogo{Versione: modelli.VersioneCatalogo, Modelli: []modelli.Voce{{Nome: "prova-0.8b",
		File: "prova-0.8b.gguf", URL: "https://esempio.invalid/prova-0.8b.gguf", Dimensione: int64(len(datiModelloFinto)),
		SHA256: hex.EncodeToString(s[:]), Licenza: "Apache-2.0"}}}
	cartella := cartellaModelli(t) // 0700, come la vuole il controllo prima dell'avvio
	modello := filepath.Join(cartella, "prova-0.8b.gguf")
	if err := os.WriteFile(modello, datiModelloFinto, 0o400); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	prog := filepath.Join(dir, nomeLlamaFinto)
	if err := os.Symlink(os.Args[0], prog); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileModelloAtteso), []byte(modello), 0o600); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("sidecar_estrazione_modello = prova-0.8b\nsidecar_estrazione_programma = %s\n"+
		"sidecar_estrazione_porta = %d\nmodelli_cartella = %s\n", prog, porta, cartella), cat, modello
}

// portaLiberaServe è una porta libera a caso fra 20000 e 32000, sotto l'intervallo effimero
// (revisione della 111, M1), senza le porte di gestrip-switch e llm-switch e senza quelle fisse dei file di prova
// (27301-27303): pescata una di quelle, la prova del candidato trova la sua porta già «di un sidecar».
func portaLiberaServe(t *testing.T) int {
	t.Helper()
	vietate := map[int]bool{43651: true, 43653: true, 43660: true, 43661: true, 43662: true, 43671: true,
		27301: true, 27302: true, 27303: true}
	for range 200 {
		p := 20000 + rand.IntN(12000)
		if vietate[p] {
			continue
		}
		l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(p))
		if err != nil {
			continue
		}
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Fatal("nessuna porta libera fra 20000 e 32000")
	return 0
}

// serveConSidecar avvia serve con il file dell'apparecchio dato e dà i supervisori, l'indirizzo
// della faccia interna e la funzione che ferma serve e ne dà l'esito.
func serveConSidecar(t *testing.T, conf string, cat *modelli.Catalogo) ([]*sidecar.Supervisore, string, func() error) {
	t.Helper()
	return serveConSidecarE(t, conf, cat, nil)
}

// serveConSidecarE è serveConSidecar che dà anche le dipendenze della faccia interna a conDip (se c'è).
func serveConSidecarE(t *testing.T, conf string, cat *modelli.Catalogo, conDip func(web.Dipendenze)) ([]*sidecar.Supervisore, string, func() error) {
	t.Helper()
	return serveConSidecarAvvisi(t, conf, cat, conDip, nil)
}

// serveConSidecarAvvisi è serveConSidecarE con gli avvisi d'avvio scritti in avvisi (nil: lo standard error).
func serveConSidecarAvvisi(t *testing.T, conf string, cat *modelli.Catalogo, conDip func(web.Dipendenze), avvisi io.Writer) ([]*sidecar.Supervisore, string, func() error) {
	t.Helper()
	ctx, ferma := context.WithCancel(context.Background())
	pronto := make(chan string, 1)
	finito := make(chan error, 1)
	var sup []*sidecar.Supervisore
	go func() {
		finito <- serve(ctx, opzioniServe{SenzaVolumeCifrato: true, DB: filepath.Join(t.TempDir(), "gestrip.db"),
			Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", Config: configurazione(t, conf),
			catalogo: cat, effimere: &effimereDiProva, conSidecar: func(s *sidecar.Supervisore) { sup = append(sup, s) },
			conDipendenze: conDip, avvisi: avvisi},
			func(i, _ net.Addr) { pronto <- i.String() })
	}()
	var interna string
	select {
	case interna = <-pronto:
	case err := <-finito:
		ferma()
		t.Fatal(err)
	case <-time.After(20 * time.Second):
		ferma()
		t.Fatal("serve non parte")
	}
	var una sync.Once
	var esito error
	chiudi := func() error {
		una.Do(func() {
			ferma()
			select {
			case esito = <-finito:
			case <-time.After(30 * time.Second):
				esito = errors.New("serve non si ferma")
			}
		})
		return esito
	}
	t.Cleanup(func() { _ = chiudi() })
	return sup, interna, chiudi
}

// inventario: OPS-15
// Con la ricetta dell'estrazione nel file dell'apparecchio e il modello verificato serve avvia llama-server (qui il
// finto, che controlla argomenti e ambiente esatti), lo tiene pronto e alla chiusura lo ferma prima di tornare: nessun
// figlio rimane.
func TestServeAvviaIlSidecar(t *testing.T) {
	porta := portaLiberaServe(t)
	conf, cat, _ := ricettaDiProva(t, porta)
	sup, _, chiudi := serveConSidecar(t, conf, cat)
	if len(sup) != 1 {
		t.Fatalf("supervisori: %d", len(sup))
	}
	var pid int
	fine := time.Now().Add(20 * time.Second)
	for {
		st := sup[0].Stato()
		if st.Fase == sidecar.FasePronto {
			pid = st.Pid
			break
		}
		if time.Now().After(fine) {
			t.Fatalf("sidecar mai pronto: %+v", st)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if sup[0].Indirizzo() != fmt.Sprintf("http://127.0.0.1:%d", porta) {
		t.Errorf("indirizzo %s", sup[0].Indirizzo())
	}
	if err := chiudi(); err != nil {
		t.Fatalf("chiusura: %v", err)
	}
	// serve è tornato: il figlio è già raccolto e il suo gruppo vuoto.
	if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) || !errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Errorf("sidecar %d ancora vivo dopo la fine di serve", pid)
	}
	if st := sup[0].Stato(); st.Fase != sidecar.FaseSpento {
		t.Errorf("dopo serve: %+v", st)
	}
}

// Un sidecar che non parte non ferma serve: le facce rispondono lo stesso.
func TestServeSenzaSidecarCheParte(t *testing.T) {
	conf := fmt.Sprintf("sidecar_trascrizione = %s {porta}\nsidecar_trascrizione_porta = %d\n",
		filepath.Join(t.TempDir(), "non-c-e"), portaLiberaServe(t))
	sup, interna, chiudi := serveConSidecar(t, conf, nil)
	if len(sup) != 1 {
		t.Fatalf("supervisori: %d", len(sup))
	}
	fine := time.Now().Add(20 * time.Second)
	for len(sup[0].Stato().Attese) < 2 {
		if time.Now().After(fine) {
			t.Fatalf("nessun nuovo tentativo: %+v", sup[0].Stato())
		}
		time.Sleep(5 * time.Millisecond)
	}
	r, err := http.Get("http://" + interna + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != 200 {
		t.Errorf("/healthz %d", r.StatusCode)
	}
	if err := chiudi(); err != nil {
		t.Errorf("chiusura: %v", err)
	}
}

// Senza righe dei sidecar (il default) serve non avvia niente.
func TestServeSenzaSidecarDiDefault(t *testing.T) {
	sup, _, chiudi := serveConSidecar(t, "indirizzo_interno = https://negozio.esempio.ts.net:8443\n", nil)
	if len(sup) != 0 {
		t.Errorf("supervisori senza configurazione: %d", len(sup))
	}
	if err := chiudi(); err != nil {
		t.Errorf("chiusura: %v", err)
	}
}

// Una faccia che cade fa tornare serve con un errore anche con un sidecar acceso: il supervisore
// segue il contesto dei lavori (non quello di serve, che qui non finisce) e il figlio è fermato
// prima che serve torni (revisione della 111, B7).
func TestServeFacciaCadutaFermaIlSidecar(t *testing.T) {
	var interna net.Listener
	var sup []*sidecar.Supervisore
	testo, cat, _ := ricettaDiProva(t, portaLiberaServe(t))
	o := opzioniServe{SenzaVolumeCifrato: true, DB: filepath.Join(t.TempDir(), "g.db"), Interna: "127.0.0.1:0",
		Pubblica: "127.0.0.1:0", Config: configurazione(t, testo), avvisi: io.Discard, catalogo: cat,
		effimere: &effimereDiProva,
		ascolta: func(rete, ind string) (net.Listener, error) {
			l, err := net.Listen(rete, ind)
			if interna == nil {
				interna = l
			}
			return l, err
		},
		conSidecar: func(s *sidecar.Supervisore) { sup = append(sup, s) }}
	finito := make(chan error, 1)
	pronto := make(chan struct{})
	go func() { finito <- serve(context.Background(), o, func(net.Addr, net.Addr) { close(pronto) }) }()
	select {
	case <-pronto:
	case err := <-finito:
		t.Fatal(err)
	}
	var pid int
	fine := time.Now().Add(20 * time.Second)
	for {
		if st := sup[0].Stato(); st.Fase == sidecar.FasePronto {
			pid = st.Pid
			break
		}
		if time.Now().After(fine) {
			t.Fatalf("sidecar mai pronto: %+v", sup[0].Stato())
		}
		time.Sleep(5 * time.Millisecond)
	}
	_ = interna.Close() // la faccia interna cade
	select {
	case err := <-finito:
		if err == nil {
			t.Error("faccia caduta senza errore")
		}
	case <-time.After(30 * time.Second):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Fatal("serve appeso dopo la caduta di una faccia, con il sidecar acceso")
	}
	if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		t.Errorf("sidecar %d ancora vivo dopo la fine di serve", pid)
	}
}

// effimereDiProva è l'intervallo effimero dei test di serve, mai quello della macchina: le porte dei test (20000-32000)
// ne stanno fuori.
var effimereDiProva = apparecchio.Intervallo{Primo: 32768, Ultimo: 60999}

// Con il modello diverso dal catalogo serve parte lo stesso, ma llama-server non parte mai: si riprova con le attese
// crescenti, e l'esito «impronta diversa» si ricorda finché il file non cambia (revisione M1). Rimesso il modello
// buono, al tentativo dopo parte: quindi il file cambiato fa rifare la verifica invece di ridare l'esito ricordato.
func TestServeModelloNonVerificato(t *testing.T) {
	conf, cat, modello := ricettaDiProva(t, portaLiberaServe(t))
	if err := os.Chmod(modello, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modello, []byte(strings.ToUpper(string(datiModelloFinto))), 0o600); err != nil {
		t.Fatal(err)
	}
	sup, interna, chiudi := serveConSidecar(t, conf, cat)
	if len(sup) != 1 {
		t.Fatalf("supervisori: %d", len(sup))
	}
	fine := time.Now().Add(20 * time.Second)
	for len(sup[0].Stato().Attese) < 2 {
		if time.Now().After(fine) {
			t.Fatalf("nessun nuovo tentativo: %+v", sup[0].Stato())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if st := sup[0].Stato(); st.Avvii != 0 {
		t.Fatalf("llama-server partito con il modello sbagliato: %+v", st)
	}
	n := len(sup[0].Stato().Attese)
	for len(sup[0].Stato().Attese) < n+1 { // un altro tentativo con il file fermo: ancora niente
		if time.Now().After(fine) {
			t.Fatalf("nessun nuovo tentativo: %+v", sup[0].Stato())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if st := sup[0].Stato(); st.Avvii != 0 {
		t.Fatalf("llama-server partito con il modello sbagliato: %+v", st)
	}
	r, err := http.Get("http://" + interna + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != 200 {
		t.Errorf("/healthz %d", r.StatusCode)
	}
	if err := os.WriteFile(modello, datiModelloFinto, 0o600); err != nil {
		t.Fatal(err)
	}
	fine = time.Now().Add(30 * time.Second)
	for sup[0].Stato().Fase != sidecar.FasePronto {
		if time.Now().After(fine) {
			t.Fatalf("sidecar mai pronto con il modello rimesso: %+v", sup[0].Stato())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := chiudi(); err != nil {
		t.Errorf("chiusura: %v", err)
	}
}

// La vecchia riga libera dell'estrazione ferma serve con un messaggio che dice cosa scrivere.
func TestServeRigaLiberaDellEstrazione(t *testing.T) {
	err := serve(context.Background(), opzioniServe{SenzaVolumeCifrato: true, DB: filepath.Join(t.TempDir(), "g.db"),
		Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", effimere: &effimereDiProva, Config: configurazione(t,
			"sidecar_estrazione = /opt/llama-server --port {porta}\nsidecar_estrazione_porta = 27301\n")}, nil)
	if err == nil || !strings.Contains(err.Error(), "sidecar_estrazione_modello") ||
		!strings.Contains(err.Error(), "sidecar_estrazione_programma") {
		t.Errorf("serve con la riga libera: %v", err)
	}
}

// serve legge il file dell'apparecchio con l'intervallo effimero iniettato, non con quello della macchina (mutazioni
// della 203: con l'intervallo di prova uguale a quello di Linux di default, perderlo per strada non si vedeva).
func TestServeIntervalloEffimeroIniettato(t *testing.T) {
	testo, cat, _ := ricettaDiProva(t, 27301)
	// Se serve partisse lo stesso, si ferma appena pronto: il test fallisce invece di restare appeso.
	ctx, annulla := context.WithTimeout(context.Background(), 30*time.Second)
	defer annulla()
	err := serve(ctx, opzioniServe{SenzaVolumeCifrato: true, DB: filepath.Join(t.TempDir(), "g.db"),
		Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard, catalogo: cat,
		effimere: &apparecchio.Intervallo{Primo: 20000, Ultimo: 30000}, Config: configurazione(t, testo)}, func(net.Addr, net.Addr) { annulla() })
	if err == nil || !strings.Contains(err.Error(), "porte effimere") || !strings.Contains(err.Error(), "20000-30000") {
		t.Errorf("serve con la porta nell'intervallo iniettato: %v", err)
	}
}
