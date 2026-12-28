package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	banchi "github.com/L0cutus/gestrip/bench/modello"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/verifica"
)

// gestrip verifica-modello -candidato (slice 205, D-208). Catalogo iniettato (quello del repo è vuoto, D-198), modello
// inventato, llama-server finto: il binario dei test avviato da un collegamento chiamato llama-candidato-finto.

// nomeCandidatoFinto è il collegamento al binario dei test che fa da llama-server del candidato: TestMain lo
// riconosce dal nome.
const nomeCandidatoFinto = "llama-candidato-finto"

// File accanto al collegamento: il modo del finto (lo scrive il test), il suo stato «pid nice» (lo scrive il finto
// appena parte) e il segno che la seconda domanda è arrivata (modo «blocca»).
const (
	fileModoCandidato  = "modo"
	fileStatoCandidato = "stato"
	fileArrivata       = "arrivata"
)

// I modi del finto.
const (
	modoGiusto    = "giusto"    // risponde a ogni caso incorporato con la risposta del banco, «{}» agli altri (risposta non riconosciuta, D-210)
	modoSbagliato = "sbagliato" // risponde sempre con una scheda sbagliata
	modoMuto      = "muto"      // la salute dà sempre 503: non è mai pronto
	modoEsce      = "esce"      // esce subito con 5
	modoBlocca    = "blocca"    // risponde alla prima domanda, tiene ferma la seconda finché il chiamante se ne va
	modoMuore     = "muore"     // risponde a due domande, alla terza esce con 4
	modoUltima    = "ultima"    // risponde a 29 domande, alla trentesima (l'ultima del campione) esce con 4 senza rispondere
	// Slice 205b (D-211).
	modoUltimaZero = "ultima-zero" // come «ultima», ma esce con 0
	modoTardi      = "tardi"       // ignora SIGTERM; risponde a 29 domande, dalla trentesima chiude la connessione senza rispondere e 300 ms dopo esce con 4
	modoSordo      = "sordo"       // come «giusto», ma ignora SIGTERM: muore solo col SIGKILL
	modoPulito     = "pulito"      // come «giusto», ma al SIGTERM esce con 0 (come llama-server)
	modoAComando   = "a-comando"   // ignora SIGTERM; come «tardi», ma esce con 4 solo quando compare il file fileEsci
	modoSporco     = "sporco"      // come «giusto», ma al SIGTERM esce con 4
)

// fileEsci è il comando di uscita per il finto «a-comando» (lo scrive il test).
const fileEsci = "esci"

// datiCandidatoFinto sono i byte del modello inventato del candidato.
var datiCandidatoFinto = []byte("pesi inventati del candidato, slice 205\n")

// risposteDelBanco sono le risposte del banco incorporato per dettato (senza spazi ai bordi).
func risposteDelBanco() map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for _, f := range banchi.File {
		b, err := banchi.Leggi(f)
		if err != nil {
			return nil
		}
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			var r struct {
				Dettato  string          `json:"dettato"`
				Risposta json.RawMessage `json:"risposta"`
			}
			if json.Unmarshal(sc.Bytes(), &r) == nil {
				out[strings.TrimSpace(r.Dettato)] = r.Risposta
			}
		}
	}
	return out
}

// candidatoFinto fa da llama-server del candidato: accetta solo gli argomenti esatti della ricetta (il modello scritto
// dal test in fileModelloAtteso, la porta al posto del segnaposto) e l'ambiente con solo CUDA_VISIBLE_DEVICES vuoto,
// altrimenti esce con 6 senza ascoltare; scrive pid e nice in fileStatoCandidato e risponde a /health e a
// /v1/chat/completions come dice il modo.
func candidatoFinto(argomenti []string) int {
	dir := filepath.Dir(os.Args[0])
	modello, err := os.ReadFile(filepath.Join(dir, fileModelloAtteso))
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
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 6
	}
	campi := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:])) // dopo il nome: stato è il campo 3
	if len(campi) < 17 || os.WriteFile(filepath.Join(dir, fileStatoCandidato), []byte(strconv.Itoa(os.Getpid())+" "+campi[16]), 0o600) != nil {
		return 6
	}
	modoB, err := os.ReadFile(filepath.Join(dir, fileModoCandidato))
	if err != nil {
		return 6
	}
	modo := string(modoB)
	if modo == modoEsce {
		return 5
	}
	switch modo { // i segnali prima dell'ascolto: un finto pronto li ha già sistemati
	case modoTardi, modoSordo, modoAComando:
		signal.Ignore(syscall.SIGTERM)
	case modoPulito, modoSporco:
		codice := map[string]int{modoPulito: 0, modoSporco: 4}[modo]
		segnali := make(chan os.Signal, 1)
		signal.Notify(segnali, syscall.SIGTERM)
		go func() { <-segnali; os.Exit(codice) }()
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+porta)
	if err != nil {
		return 7
	}
	go func() { time.Sleep(2 * time.Minute); os.Exit(8) }() // un test caduto non lo lascia acceso
	var cade sync.Once
	risposte := risposteDelBanco()
	domande := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		if modo == modoMuto {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var corpo struct {
			Messages []struct{ Role, Content string } `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&corpo)
		domande++ // il client manda una domanda alla volta
		switch {
		case modo == modoBlocca && domande == 2:
			_ = os.WriteFile(filepath.Join(dir, fileArrivata), nil, 0o600)
			<-r.Context().Done()
			return
		case modo == modoMuore && domande == 3, modo == modoUltima && domande == 30:
			os.Exit(4)
		case modo == modoUltimaZero && domande == 30:
			os.Exit(0)
		case modo == modoTardi && domande >= 30:
			// La connessione si chiude subito, il processo esce da solo dopo: la corsa finisce con il server ancora vivo.
			if c, _, err := http.NewResponseController(w).Hijack(); err == nil {
				_ = c.Close()
			}
			cade.Do(func() { go func() { time.Sleep(300 * time.Millisecond); os.Exit(4) }() })
			return
		case modo == modoAComando && domande >= 30:
			if c, _, err := http.NewResponseController(w).Hijack(); err == nil {
				_ = c.Close()
			}
			cade.Do(func() {
				go func() {
					for { // aspetta il comando del test (il finto vive comunque al più 2 minuti)
						if _, err := os.Stat(filepath.Join(dir, fileEsci)); err == nil {
							os.Exit(4)
						}
						time.Sleep(5 * time.Millisecond)
					}
				}()
			})
			return
		}
		contenuto := `{"d": "risposta sbagliata"}`
		if modo != modoSbagliato {
			contenuto = "{}"
			if n := len(corpo.Messages); n > 0 {
				_, dettato, _ := strings.Cut(corpo.Messages[n-1].Content, "\nDettato: ")
				if giusta, ok := risposte[strings.TrimSpace(dettato)]; ok {
					contenuto = string(giusta)
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "finto", "choices": []map[string]any{
			{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": contenuto}}}})
	})
	_ = http.Serve(l, mux)
	return 9
}

// candidatoDiProva prepara tutto per un candidato: catalogo con la voce «candidato-0.8b», cartella dei modelli con il
// modello buono, collegamento al finto con il modo dato, porta libera, intervallo effimero lontano, memoria libera
// abbondante, cronometro fisso a 100 ms, campione di un caso per categoria (30 casi). Dà le opzioni, la cartella del
// finto e il percorso del modello.
func candidatoDiProva(t *testing.T, modo string) (opzioniVerifica, string, string) {
	t.Helper()
	s := sha256.Sum256(datiCandidatoFinto)
	cat := &modelli.Catalogo{Versione: modelli.VersioneCatalogo, Modelli: []modelli.Voce{{Nome: "candidato-0.8b",
		File: "candidato-0.8b.gguf", URL: "https://esempio.invalid/candidato-0.8b.gguf", Dimensione: int64(len(datiCandidatoFinto)),
		SHA256: hex.EncodeToString(s[:]), Licenza: "Apache-2.0"}}}
	cartella := cartellaModelli(t)
	modello := filepath.Join(cartella, "candidato-0.8b.gguf")
	if err := os.WriteFile(modello, datiCandidatoFinto, 0o400); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	prog := filepath.Join(dir, nomeCandidatoFinto)
	if err := os.Symlink(os.Args[0], prog); err != nil {
		t.Fatal(err)
	}
	for f, v := range map[string]string{fileModelloAtteso: modello, fileModoCandidato: modo} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o := opzioniVerifica{Oreficerie: oreficerieDiDefault, PerCategoria: 1, cronometro: cronometroFisso(100 * time.Millisecond)}
	o.Candidato, o.candidatoDato, o.perCategoriaData = "candidato-0.8b", true, true
	o.Programma, o.Cartella, o.Porta = prog, cartella, portaLiberaServe(t)
	o.catalogo = cat
	o.effimere = &apparecchio.Intervallo{Primo: 60000, Ultimo: 60999}
	o.memoriaLibera = func() (int64, error) { return 64 << 30, nil }
	o.tempi = sidecar.Tempi{Avvio: 20 * time.Second, PassoAvvio: 20 * time.Millisecond, Arresto: 5 * time.Second}
	return o, dir, modello
}

// cronometroFisso misura sempre d.
func cronometroFisso(d time.Duration) verifica.Cronometro {
	return func() func() time.Duration { return func() time.Duration { return d } }
}

// statoDelFinto dà pid e nice che il finto ha scritto; ok falso se non è mai partito.
func statoDelFinto(t *testing.T, dir string) (pid, nice int, ok bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, fileStatoCandidato))
	if errors.Is(err, os.ErrNotExist) {
		return 0, 0, false
	}
	if err != nil {
		t.Fatal(err)
	}
	var p, n int
	if _, err := fmt.Sscanf(string(b), "%d %d", &p, &n); err != nil {
		t.Fatalf("stato del finto %q: %v", b, err)
	}
	return p, n, true
}

// nessunOrfano controlla che il finto partito non ci sia più (niente processo, nemmeno zombie da raccogliere).
func nessunOrfano(t *testing.T, dir string) {
	t.Helper()
	pid, _, ok := statoDelFinto(t, dir)
	if !ok {
		return
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("il server del candidato (pid %d) è ancora lì: %v", pid, err)
	}
}

// memoriaMisurata è il valore della riga della memoria nel resoconto.
var memoriaMisurata = regexp.MustCompile(`\(VmHWM\): [0-9.,]+`)

// senzaSegreti controlla che nell'uscita non ci siano il percorso del modello, la cartella, l'impronta, i dettati.
func senzaSegreti(t *testing.T, o opzioniVerifica, modello, uscita string) {
	t.Helper()
	// La porta è a caso e la memoria è misurata: le loro cifre possono contenere un pezzo del telefono di prova («987»).
	uscita = strings.ReplaceAll(uscita, "sulla porta "+strconv.Itoa(o.Porta)+"\n", "sulla porta N\n")
	uscita = memoriaMisurata.ReplaceAllString(uscita, "(VmHWM): N")
	vietate := append([]string{modello, o.Cartella, "candidato-0.8b.gguf", o.catalogo.Modelli[0].SHA256}, paroleSegrete...)
	for _, p := range vietate {
		if strings.Contains(uscita, p) {
			t.Errorf("l'uscita contiene %q", p)
		}
	}
	for d := range risposteDelBanco() {
		if strings.Contains(uscita, d) {
			t.Errorf("l'uscita contiene un dettato del banco")
			return
		}
	}
}

// inventario: RIP-H-54, OPS-08
// Il candidato giusto: il finto parte con gli argomenti e l'ambiente esatti della ricetta (altrimenti non risponde e il
// comando non va avanti) e con nice 19; il resoconto è quello di oggi, i casi di -casi ci sono ma restano fuori dal
// verdetto, che è «promuovibile» con una riga per soglia; alla fine il server non c'è più. Né il percorso del modello
// né l'impronta né un dettato arrivano all'uscita.
func TestCandidatoPromuovibile(t *testing.T) {
	o, dir, modello := candidatoDiProva(t, modoGiusto)
	o.Casi = fileDiCasi(t, rigaSegreta("c-1")) // il finto non lo conosce: risponde «{}», non riconosciuta (D-210)
	var out, avanz bytes.Buffer
	if err := verificaModello(context.Background(), o, &out, &avanz); err != nil {
		t.Fatalf("%v\n%s\n%s", err, out.String(), avanz.String())
	}
	_, nice, partito := statoDelFinto(t, dir)
	if !partito || nice != 19 {
		t.Errorf("finto partito %v con nice %d", partito, nice)
	}
	nessunOrfano(t, dir)
	testo := out.String()
	for _, r := range []string{"banco del modello: candidato-0.8b, 31 casi su 31\n", "schede tutte giuste: 30/31\n",
		"  casi.jsonl: 0/1\n", "c-1: risposta illeggibile\n", "risposte illeggibili: 1\n",
		"casi con un nuovo tentativo: 1\n", "\nverdetto sui 30 casi incorporati del campione (i 1 casi di -casi restano fuori):\nVerdetto: promuovibile\n",
		"  a. schede tutte giuste: 100,0% (30/30), soglia almeno 85%: ok\n",
		"  b. schede tutte giuste in B-difficili.jsonl: 100,0% (9/9), soglia almeno 70%: ok\n",
		"  c. preventivo giusto: 100,0% (30/30), soglia almeno 95%: ok\n",
		"  d. acconti inventati: 0, soglia al più 0: ok\n",
		"  e. rifiuti: 0,0% (0/30), soglia al più 1%: ok\n",
		"  f. tempo per scheda p90: 100,0 ms, soglia al più 3000 ms: ok\n",
		"  g. memoria di llama-server a fine corsa (VmHWM): ", "soglia al più 2048 MiB: ok\n"} {
		if !strings.Contains(testo, r) {
			t.Errorf("manca %q:\n%s", r, testo)
		}
	}
	if n := strings.Count(testo, ": ok\n"); n != 13 || strings.Contains(testo, "mancata") {
		t.Errorf("%d soglie ok:\n%s", n, testo)
	}
	senzaSegreti(t, o, modello, testo+avanz.String())
	if !strings.Contains(avanz.String(), fmt.Sprintf("accendo il candidato sulla porta %d\n", o.Porta)) {
		t.Errorf("avanzamento:\n%s", avanz.String())
	}
}

// inventario: RIP-H-54, OPS-08
// Il candidato sbagliato: la corsa finisce, il verdetto è «non promuovibile» (uscita 3) e il server è fermato. Un
// picco di memoria oltre 2 GiB basta da solo a non promuovere un candidato che risponde giusto.
func TestCandidatoNonPromuovibile(t *testing.T) {
	o, dir, modello := candidatoDiProva(t, modoSbagliato)
	var out bytes.Buffer
	err := verificaModello(context.Background(), o, &out, io.Discard)
	if !errors.Is(err, errNonPromuovibile) || !strings.Contains(out.String(), "\nverdetto sui 30 casi incorporati del campione:\nVerdetto: non promuovibile\n") ||
		!strings.Contains(out.String(), "  a. schede tutte giuste: 0,0% (0/30), soglia almeno 85%: mancata\n") {
		t.Errorf("%v\n%s", err, out.String())
	}
	nessunOrfano(t, dir)
	senzaSegreti(t, o, modello, out.String())

	o, dir, _ = candidatoDiProva(t, modoGiusto)
	pidPicco := 0
	o.picco = func(pid int) (int64, error) { pidPicco = pid; return verifica.MemoriaMassima + 1<<10, nil }
	out.Reset()
	err = verificaModello(context.Background(), o, &out, io.Discard)
	if !errors.Is(err, errNonPromuovibile) || strings.Count(out.String(), "mancata") != 1 ||
		!strings.Contains(out.String(), "  g. memoria di llama-server a fine corsa (VmHWM): 2048,1 MiB, soglia al più 2048 MiB: mancata\n") {
		t.Errorf("picco oltre 2 GiB: %v\n%s", err, out.String())
	}
	if pid, _, _ := statoDelFinto(t, dir); pidPicco != pid || pid == 0 {
		t.Errorf("il picco è letto sul pid %d, il server è %d", pidPicco, pid)
	}
	nessunOrfano(t, dir)
	// Il picco non letto non promuove.
	o, dir, _ = candidatoDiProva(t, modoGiusto)
	o.picco = func(int) (int64, error) { return 0, errors.New("non letto") }
	out.Reset()
	if err := verificaModello(context.Background(), o, &out, io.Discard); !errors.Is(err, errNonPromuovibile) ||
		!strings.Contains(out.String(), "(VmHWM): non letto, soglia al più 2048 MiB: mancata\n") {
		t.Errorf("picco non letto: %v\n%s", err, out.String())
	}
	nessunOrfano(t, dir)
}

// inventario: RIP-H-54, OPS-08
// Le opzioni sbagliate sono un errore d'uso (uscita 2) e non accendono niente: -candidato vuoto, con -indirizzo o
// -modello, catalogo vuoto, nome che il catalogo non ha, programma mancante o non valido, cartella relativa, porta
// bassa, effimera o uguale a quella di un sidecar del file; senza -candidato le sue opzioni sono un errore d'uso.
func TestCandidatoOpzioniSbagliate(t *testing.T) {
	conf := configurazione(t, "sidecar_trascrizione = /usr/bin/true {porta}\nsidecar_trascrizione_porta = 27302\n")
	vuoto := &modelli.Catalogo{Versione: modelli.VersioneCatalogo}
	for _, c := range []struct {
		nome     string
		cambia   func(*opzioniVerifica)
		contiene string
	}{
		{"candidato vuoto", func(o *opzioniVerifica) { o.Candidato = " " }, "-candidato vuole il nome"},
		{"con -indirizzo", func(o *opzioniVerifica) { o.Indirizzo = "http://127.0.0.1:1" }, "-candidato e -indirizzo non vanno insieme"},
		{"con -modello", func(o *opzioniVerifica) { o.Modello = "m" }, "-candidato e -modello non vanno insieme"},
		{"per categoria negativo", func(o *opzioniVerifica) { o.PerCategoria = -1 }, "uso: gestrip verifica-modello"},
		{"catalogo vuoto", func(o *opzioniVerifica) { o.catalogo = vuoto }, "il catalogo di questo GestRip è vuoto"},
		{"nome assente", func(o *opzioniVerifica) { o.Candidato = "altro" }, "il catalogo non ha il modello «altro»"},
		{"senza programma", func(o *opzioniVerifica) { o.Programma = "" }, "manca il programma"},
		{"programma relativo", func(o *opzioniVerifica) { o.Programma = "llama-server" }, "percorso assoluto del programma"},
		{"programma che manca", func(o *opzioniVerifica) { o.Programma = filepath.Join(t.TempDir(), "manca") }, "non esiste"},
		{"cartella relativa", func(o *opzioniVerifica) { o.Cartella = "modelli" }, "-cartella vuole il percorso assoluto"},
		{"porta bassa", func(o *opzioniVerifica) { o.Porta = 80 }, "-porta: la porta deve essere un numero fra 1024 e 65535"},
		{"porta effimera", func(o *opzioniVerifica) { o.Porta = 60500 }, "-porta: la porta 60500 sta fra le porte effimere del sistema (60000-60999)"},
		{"porta del sidecar", func(o *opzioniVerifica) { o.Porta, o.Config = 27302, conf }, "la porta è quella di un sidecar del file"},
	} {
		o, dir, _ := candidatoDiProva(t, modoGiusto)
		o.Config = ""
		c.cambia(&o)
		var out bytes.Buffer
		err := verificaModello(context.Background(), o, &out, &out)
		if !errors.Is(err, errUsoVerifica) || !strings.Contains(err.Error(), c.contiene) || out.Len() != 0 {
			t.Errorf("%s: %v %q", c.nome, err, out.String())
		}
		if _, _, partito := statoDelFinto(t, dir); partito {
			t.Errorf("%s: il server è partito", c.nome)
		}
	}
	for _, o := range []opzioniVerifica{
		{Indirizzo: "http://127.0.0.1:1", Modello: "m", opzioniCandidato: opzioniCandidato{Porta: 27303}},
		{Indirizzo: "http://127.0.0.1:1", Modello: "m", opzioniCandidato: opzioniCandidato{Programma: "/x"}},
		{Indirizzo: "http://127.0.0.1:1", Modello: "m", opzioniCandidato: opzioniCandidato{Cartella: "/x"}},
		{Indirizzo: "http://127.0.0.1:1", Modello: "m", opzioniCandidato: opzioniCandidato{Config: "/x", configData: true}},
	} {
		if err := verificaModello(context.Background(), o, io.Discard, io.Discard); !errors.Is(err, errUsoVerifica) {
			t.Errorf("%+v senza -candidato: %v", o.opzioniCandidato, err)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// Il programma e la cartella vengono dal file dell'apparecchio quando le opzioni mancano (letto nella sola forma: il
// modello del file può non essere nel catalogo), -programma vale prima del file; la porta di default è 27303.
func TestCandidatoDalFileDellApparecchio(t *testing.T) {
	o, dir, _ := candidatoDiProva(t, modoGiusto)
	o.Config = configurazione(t, fmt.Sprintf("sidecar_estrazione_modello = in-servizio\nsidecar_estrazione_programma = %s\n"+
		"sidecar_estrazione_porta = %d\nmodelli_cartella = %s\n", o.Programma, 27301, o.Cartella))
	o.Programma, o.Cartella = "", ""
	if err := verificaModello(context.Background(), o, io.Discard, io.Discard); err != nil {
		t.Fatalf("dal file: %v", err)
	}
	nessunOrfano(t, dir)
	// -programma prima del file: un programma del file che non esiste non conta.
	o, dir, _ = candidatoDiProva(t, modoGiusto)
	o.Config = configurazione(t, "sidecar_estrazione_modello = in-servizio\nsidecar_estrazione_programma = /non/esiste/llama-server\n"+
		"sidecar_estrazione_porta = 27301\n")
	if err := verificaModello(context.Background(), o, io.Discard, io.Discard); err != nil {
		t.Errorf("-programma prima del file: %v", err)
	}
	nessunOrfano(t, dir)
	// Senza -programma vale quello del file: se non esiste è un errore d'uso.
	o.Programma = ""
	if err := verificaModello(context.Background(), o, io.Discard, io.Discard); !errors.Is(err, errUsoVerifica) ||
		!strings.Contains(err.Error(), "non esiste") {
		t.Errorf("programma del file che non esiste: %v", err)
	}
	// Senza -porta vale 27303: qui si guarda solo l'errore d'uso con una porta effimera iniettata che la contiene.
	o, _, _ = candidatoDiProva(t, modoGiusto)
	o.Porta = 0
	o.effimere = &apparecchio.Intervallo{Primo: 27303, Ultimo: 27303}
	if err := verificaModello(context.Background(), o, io.Discard, io.Discard); !errors.Is(err, errUsoVerifica) ||
		!strings.Contains(err.Error(), "la porta 27303 ") {
		t.Errorf("porta di default: %v", err)
	}
}

// inventario: RIP-H-54, OPS-08
// Gli errori prima di accendere (uscita 1) non avviano niente: modello assente o con un'altra impronta (motivo fisso
// della 203, senza percorsi né impronte), cartella dei modelli assente, memoria insufficiente (libera < modello + 1 GiB:
// uguale basta), porta già occupata, contesto già finito.
func TestCandidatoNonParte(t *testing.T) {
	for _, c := range []struct {
		nome     string
		cambia   func(*testing.T, *opzioniVerifica, string)
		contiene string
	}{
		{"modello assente", func(t *testing.T, o *opzioniVerifica, m string) { rimuovi(t, m) },
			"candidato-0.8b: modello non verificato: non scaricato"},
		{"impronta diversa", func(t *testing.T, o *opzioniVerifica, m string) {
			rimuovi(t, m)
			if err := os.WriteFile(m, bytes.ToUpper(datiCandidatoFinto), 0o400); err != nil {
				t.Fatal(err)
			}
		}, "candidato-0.8b: modello non verificato: impronta SHA-256 sbagliata"},
		{"cartella assente", func(t *testing.T, o *opzioniVerifica, _ string) { o.Cartella = filepath.Join(t.TempDir(), "manca") },
			"modello non verificato: cartella dei modelli assente"},
		{"memoria insufficiente", func(t *testing.T, o *opzioniVerifica, _ string) {
			o.memoriaLibera = func() (int64, error) { return int64(len(datiCandidatoFinto)) + 1<<30 - 1, nil }
		}, "memoria insufficiente"},
		{"memoria non leggibile", func(t *testing.T, o *opzioniVerifica, _ string) {
			o.memoriaLibera = func() (int64, error) { return 0, errors.New("x") }
		}, "memoria libera non leggibile"},
		{"porta occupata", func(t *testing.T, o *opzioniVerifica, _ string) {
			l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(o.Porta))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = l.Close() })
		}, "è già occupata su 127.0.0.1: il candidato non parte"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			o, dir, modello := candidatoDiProva(t, modoGiusto)
			c.cambia(t, &o, modello)
			var out, avanz bytes.Buffer
			err := verificaModello(context.Background(), o, &out, &avanz)
			if err == nil || errors.Is(err, errUsoVerifica) || errors.Is(err, errNonPromuovibile) ||
				!strings.Contains(err.Error(), c.contiene) || out.Len() != 0 {
				t.Errorf("%v %q", err, out.String())
			}
			if _, _, partito := statoDelFinto(t, dir); partito {
				t.Error("il server è partito")
			}
			senzaSegreti(t, o, modello, err.Error()+avanz.String())
		})
	}
	// Memoria uguale a modello + 1 GiB: basta.
	o, dir, _ := candidatoDiProva(t, modoGiusto)
	o.memoriaLibera = func() (int64, error) { return int64(len(datiCandidatoFinto)) + 1<<30, nil }
	if err := verificaModello(context.Background(), o, io.Discard, io.Discard); err != nil {
		t.Errorf("memoria esatta: %v", err)
	}
	nessunOrfano(t, dir)
}

// rimuovi toglie un file della cartella dei modelli del test.
func rimuovi(t *testing.T, p string) {
	t.Helper()
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
}

// inventario: RIP-H-54, OPS-08
// Un server che non diventa pronto entro il tempo d'avvio, o che esce subito, è un errore (uscita 1) a server fermato
// e raccolto; uno che esce a metà corsa anche, con il resoconto dei casi fatti e senza verdetto.
func TestCandidatoServerCheNonParte(t *testing.T) {
	for _, c := range []struct{ modo, contiene string }{
		{modoMuto, "il candidato non è partito: il server non è pronto entro 1s"},
		{modoEsce, "il candidato non è partito: il server è uscito durante l'avvio (codice 5)"},
	} {
		o, dir, _ := candidatoDiProva(t, c.modo)
		o.tempi.Avvio = time.Second
		var out bytes.Buffer
		err := verificaModello(context.Background(), o, &out, io.Discard)
		if err == nil || errors.Is(err, errUsoVerifica) || err.Error() != c.contiene || out.Len() != 0 {
			t.Errorf("%s: %v %q", c.modo, err, out.String())
		}
		if _, _, partito := statoDelFinto(t, dir); !partito {
			t.Errorf("%s: il finto non è nemmeno partito", c.modo)
		}
		nessunOrfano(t, dir)
	}
	o, dir, _ := candidatoDiProva(t, modoMuore)
	var out bytes.Buffer
	err := verificaModello(context.Background(), o, &out, io.Discard)
	if err == nil || !strings.HasPrefix(err.Error(), "il candidato si è fermato durante la corsa (codice 4), dopo ") ||
		!strings.HasPrefix(out.String(), "banco del modello: candidato-0.8b, ") || strings.Contains(out.String(), "Verdetto") {
		t.Errorf("uscito a metà: %v\n%s", err, out.String())
	}
	nessunOrfano(t, dir)
}

// inventario: RIP-H-54, OPS-08
// Ctrl-C a metà corsa (il contesto finisce mentre il server tiene ferma la seconda domanda): resoconto del caso fatto,
// niente verdetto, uscita 1, server fermato e nessun orfano. Un contesto finito durante l'avvio ferma il server.
func TestCandidatoInterrotto(t *testing.T) {
	o, dir, _ := candidatoDiProva(t, modoBlocca)
	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	go func() {
		for range 3000 {
			if _, err := os.Stat(filepath.Join(dir, fileArrivata)); err == nil {
				ferma()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	var out bytes.Buffer
	err := verificaModello(ctx, o, &out, io.Discard)
	if err == nil || err.Error() != "verifica interrotta dopo 1 casi su 30: server fermato" ||
		!strings.HasPrefix(out.String(), "banco del modello: candidato-0.8b, 1 casi su 30\n") || strings.Contains(out.String(), "Verdetto") {
		t.Errorf("%v\n%s", err, out.String())
	}
	nessunOrfano(t, dir)

	o, dir, _ = candidatoDiProva(t, modoMuto)
	ctx, ferma2 := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer ferma2()
	if err := verificaModello(ctx, o, io.Discard, io.Discard); err == nil ||
		err.Error() != "verifica interrotta durante l'avvio del candidato: server fermato" {
		t.Errorf("durante l'avvio: %v", err)
	}
	nessunOrfano(t, dir)
}

// inventario: RIP-H-54, OPS-08
// Processo vero: con il catalogo del repo (vuoto, D-198) -candidato esce con 2 e lo dice; -candidato con -indirizzo, o
// -porta o -config senza -candidato, escono con 2; nessuno avvia niente.
func TestCandidatoProcesso(t *testing.T) {
	for _, c := range []struct {
		nome   string
		args   []string
		stderr string
	}{
		{"catalogo vuoto", []string{"-candidato", "prova", "-config", ""}, "gestrip: il catalogo di questo GestRip è vuoto"},
		{"candidato vuoto", []string{"-candidato", ""}, "gestrip: -candidato vuole il nome"},
		{"con indirizzo", []string{"-candidato", "prova", "-indirizzo", "http://127.0.0.1:1"}, "gestrip: -candidato e -indirizzo non vanno insieme"},
		{"porta senza candidato", []string{"-indirizzo", "http://127.0.0.1:1", "-modello", "m", "-porta", "27303"}, "gestrip: uso: "},
		{"config senza candidato", []string{"-indirizzo", "http://127.0.0.1:1", "-modello", "m", "-config", "/etc/altro.conf"}, "gestrip: uso: "},
	} {
		var stdout bytes.Buffer
		cmd, righe := figlioCon(t, func(c *exec.Cmd) { c.Stdout = &stdout }, nil, append([]string{"verifica-modello"}, c.args...)...)
		var stderr strings.Builder
		for r := range righe {
			stderr.WriteString(r + "\n")
		}
		err := cmd.Wait()
		var ue *exec.ExitError
		if !errors.As(err, &ue) || ue.ExitCode() != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), c.stderr) {
			t.Errorf("%s: %v\nstdout:\n%s\nstderr:\n%s", c.nome, err, stdout.String(), stderr.String())
		}
	}
}

// inventario: RIP-H-54, OPS-08
// Ctrl-C proprio alla fine dell'avvio (salute buona, contesto finito appena prima che l'avvio torni): il comando esce
// con 1 e il server non resta acceso (revisione della 205, punto 1).
func TestCandidatoInterrottoAllaFineDellAvvio(t *testing.T) {
	o, dir, _ := candidatoDiProva(t, modoGiusto)
	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	o.avvia = func(c context.Context, cmd sidecar.Comando, tempi sidecar.Tempi, nice int) (*sidecar.Processo, error, error) {
		p, errNice, err := sidecar.AvviaUnaVolta(c, cmd, tempi, nice)
		ferma() // il Ctrl-C arriva adesso, con il server già pronto
		return p, errNice, err
	}
	err := verificaModello(ctx, o, io.Discard, io.Discard)
	if err == nil || err.Error() != "verifica interrotta durante l'avvio del candidato: server fermato" {
		t.Errorf("%v", err)
	}
	if _, _, partito := statoDelFinto(t, dir); !partito {
		t.Fatal("il finto non è partito")
	}
	nessunOrfano(t, dir)
}

// inventario: RIP-H-54, OPS-08
// Un server che esce durante l'ultima domanda del campione (prima che la domanda finisca) non dà mai un verdetto:
// uscita 1 «fermato durante la corsa», qualunque sia l'ordine fra la fine della corsa e la raccolta del figlio
// (revisione della 205, punto 2). Si ripete per dare a più ordini la possibilità di capitare.
func TestCandidatoMortoAllUltimaDomanda(t *testing.T) {
	for range 5 {
		o, dir, _ := candidatoDiProva(t, modoUltima)
		var out bytes.Buffer
		err := verificaModello(context.Background(), o, &out, io.Discard)
		if err == nil || errors.Is(err, errNonPromuovibile) || !strings.HasPrefix(err.Error(), "il candidato si è fermato durante la corsa") ||
			strings.Contains(out.String(), "Verdetto") {
			t.Fatalf("%v\n%s", err, out.String())
		}
		nessunOrfano(t, dir)
	}
}

// inventario: RIP-H-54, OPS-08
// Il caso della CI della 208 (slice 205b, D-211): la connessione dell'ultima domanda si chiude, la corsa finisce con il
// server ancora vivo, e qualche centinaio di ms dopo il server esce da solo con 4 (sordo al nostro SIGTERM). Non è
// l'uscita del nostro arresto: sempre «fermato durante la corsa», uscita 1, mai un verdetto. Ripetuto.
func TestCandidatoCadutoDopoLUltimaDomanda(t *testing.T) {
	for range 5 {
		o, dir, _ := candidatoDiProva(t, modoTardi)
		var out bytes.Buffer
		err := verificaModello(context.Background(), o, &out, io.Discard)
		if err == nil || errors.Is(err, errNonPromuovibile) || !strings.HasPrefix(err.Error(), "il candidato si è fermato durante la corsa (codice 4), dopo ") ||
			strings.Contains(out.String(), "Verdetto") {
			t.Fatalf("%v\n%s", err, out.String())
		}
		nessunOrfano(t, dir)
	}
}

// inventario: RIP-H-54, OPS-08
// Un server uscito da solo all'ultima domanda, con 0 o con 4, prima del nostro arresto: «fermato durante la corsa»
// anche col codice 0 (slice 205b, D-211).
func TestCandidatoUscitoPrimaDelNostroArresto(t *testing.T) {
	for _, c := range []struct{ modo, esito string }{{modoUltimaZero, "codice 0"}, {modoUltima, "codice 4"}} {
		for range 3 {
			o, dir, _ := candidatoDiProva(t, c.modo)
			var out bytes.Buffer
			err := verificaModello(context.Background(), o, &out, io.Discard)
			if err == nil || !strings.HasPrefix(err.Error(), "il candidato si è fermato durante la corsa ("+c.esito+"), dopo ") ||
				strings.Contains(out.String(), "Verdetto") {
				t.Fatalf("%s: %v\n%s", c.modo, err, out.String())
			}
			nessunOrfano(t, dir)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// I due ordini resi certi (slice 205b, D-211). Prima del nostro arresto: la corsa finisce con il server vivo, e prima
// che l'arresto cominci (nel punto in cui si legge il picco) il test fa uscire il server con 4 e aspetta che non ci sia
// più o sia zombie. Dopo il nostro SIGTERM: il server esce con 4 al segnale. Tutti e due «fermato durante la corsa».
func TestCandidatoCadutoPrimaODopoIlNostroSegnale(t *testing.T) {
	for range 3 {
		o, dir, _ := candidatoDiProva(t, modoAComando)
		letto := false
		o.picco = func(pid int) (int64, error) {
			letto = true
			if err := os.WriteFile(filepath.Join(dir, fileEsci), nil, 0o600); err != nil {
				return 0, err
			}
			for fine := time.Now().Add(20 * time.Second); time.Now().Before(fine); time.Sleep(5 * time.Millisecond) {
				b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
				if err != nil || bytes.Contains(b[bytes.LastIndexByte(b, ')')+1:], []byte(" Z ")) {
					return 1 << 20, nil
				}
			}
			t.Fatal("il finto non esce")
			return 0, nil
		}
		var out bytes.Buffer
		err := verificaModello(context.Background(), o, &out, io.Discard)
		if !letto || err == nil || !strings.HasPrefix(err.Error(), "il candidato si è fermato durante la corsa (codice 4), dopo ") ||
			strings.Contains(out.String(), "Verdetto") {
			t.Fatalf("prima: letto %v, %v\n%s", letto, err, out.String())
		}
		nessunOrfano(t, dir)

		o, dir, _ = candidatoDiProva(t, modoSporco)
		out.Reset()
		err = verificaModello(context.Background(), o, &out, io.Discard)
		if err == nil || !strings.HasPrefix(err.Error(), "il candidato si è fermato durante la corsa (codice 4), dopo 30 casi su 30") ||
			strings.Contains(out.String(), "Verdetto") {
			t.Fatalf("dopo: %v\n%s", err, out.String())
		}
		nessunOrfano(t, dir)
	}
}

// inventario: RIP-H-54, OPS-08
// Un server vivo fino al nostro arresto che esce con 0 al SIGTERM (come llama-server), o che lo ignora e muore col
// nostro SIGKILL, è fermato da noi: verdetto normale, promuovibile (slice 205b, D-211).
func TestCandidatoFermatoDaNoi(t *testing.T) {
	for _, modo := range []string{modoPulito, modoSordo} {
		o, dir, _ := candidatoDiProva(t, modo)
		if modo == modoSordo {
			o.tempi.Arresto = 300 * time.Millisecond
		}
		var out bytes.Buffer
		if err := verificaModello(context.Background(), o, &out, io.Discard); err != nil || !strings.Contains(out.String(), "Verdetto: promuovibile\n") {
			t.Errorf("%s: %v\n%s", modo, err, out.String())
		}
		nessunOrfano(t, dir)
	}
}

// inventario: RIP-H-54, OPS-08
// Con -candidato, un -casi che punta a uno dei banchi incorporati è un errore d'uso che dice che sono già inclusi
// (revisione della 205, punto 6); niente parte.
func TestCandidatoCasiGiaIncorporati(t *testing.T) {
	o, dir, _ := candidatoDiProva(t, modoGiusto)
	b, err := banchi.Leggi(banchi.File[2])
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), banchi.File[2])
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	o.Casi = p
	err = verificaModello(context.Background(), o, io.Discard, io.Discard)
	if !errors.Is(err, errUsoVerifica) || !strings.Contains(err.Error(), "i quattro banchi di bench/modello sono già inclusi") {
		t.Errorf("%v", err)
	}
	if _, _, partito := statoDelFinto(t, dir); partito {
		t.Error("il server è partito")
	}
}

// inventario: RIP-H-54, OPS-08
// Con -candidato due file di -casi che hanno un id in comune danno «id ripetuto» (uscita 1), non l'errore d'uso dei
// banchi già inclusi (revisione della 205, punto 16).
func TestCandidatoCasiRipetutiFraLoro(t *testing.T) {
	o, dir, _ := candidatoDiProva(t, modoGiusto)
	o.Casi = fileDiCasi(t, rigaSegreta("c-1")) + "," + fileDiCasi(t, rigaSegreta("c-2"), rigaSegreta("c-1"))
	err := verificaModello(context.Background(), o, io.Discard, io.Discard)
	if err == nil || err.Error() != "id ripetuto: c-1" || codiceDUscita(err) != 1 {
		t.Errorf("%v", err)
	}
	if _, _, partito := statoDelFinto(t, dir); partito {
		t.Error("il server è partito")
	}
}

// inventario: RIP-H-54, OPS-08
// Le uscite del comando: 0 senza errore, 2 opzioni sbagliate (anche con il motivo), 3 non promuovibile (anche
// avvolto), 1 tutto il resto.
func TestCodiceDUscita(t *testing.T) {
	for err, codice := range map[error]int{nil: 0, errUsoVerifica: 2, erroreDUso("x"): 2, errNonPromuovibile: 3,
		fmt.Errorf("a: %w", errNonPromuovibile): 3, errors.New("memoria insufficiente"): 1} {
		if c := codiceDUscita(err); c != codice {
			t.Errorf("%v: %d invece di %d", err, c, codice)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// MemAvailable e VmHWM si leggono dalla loro riga, in kB per 1024, non da MemFree o VmRSS; una riga assente, un
// valore negativo o non numerico sono errori.
func TestMemoriaDaProc(t *testing.T) {
	dir := t.TempDir()
	vecchi := [2]string{fileMeminfo, radiceProc}
	t.Cleanup(func() { fileMeminfo, radiceProc = vecchi[0], vecchi[1] })
	fileMeminfo, radiceProc = filepath.Join(dir, "meminfo"), dir
	scrivi := func(p, testo string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(testo), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	scrivi(fileMeminfo, "MemTotal:       16000000 kB\nMemFree:          1000 kB\nMemAvailable:    8000000 kB\nBuffers: 5 kB\n")
	scrivi(filepath.Join(dir, "4242", "status"), "Name:\tllama-server\nVmPeak:\t 3000000 kB\nVmHWM:\t  942000 kB\nVmRSS:\t  500000 kB\n")
	if n, err := memoriaDisponibile(); err != nil || n != 8000000*1024 {
		t.Errorf("MemAvailable: %d %v", n, err)
	}
	if n, err := piccoDiMemoria(4242); err != nil || n != 942000*1024 {
		t.Errorf("VmHWM: %d %v", n, err)
	}
	if _, err := piccoDiMemoria(4243); err == nil {
		t.Error("processo che non c'è: nessun errore")
	}
	for _, testo := range []string{"MemFree: 1000 kB\n", "MemAvailable: -5 kB\n", "MemAvailable: tanti kB\n", "MemAvailable: 5 MB\n"} {
		scrivi(fileMeminfo, testo)
		if n, err := memoriaDisponibile(); err == nil {
			t.Errorf("%q: %d senza errore", testo, n)
		}
	}
}

// La corsa vera con un modello vero (per il capo-slice, mai nei controlli): salta se GESTRIP_PROVA_CANDIDATO_GGUF non
// c'è. Inietta una voce di catalogo «candidato-prova» per quel file (dimensione dal disco, SHA-256 da
// GESTRIP_PROVA_CANDIDATO_SHA256) e lancia il percorso vero del comando con il llama-server di
// GESTRIP_PROVA_CANDIDATO_PROGRAMMA, la porta di GESTRIP_PROVA_CANDIDATO_PORTA (default 27303), il campione di
// GESTRIP_PROVA_CANDIDATO_PER_CATEGORIA (default 10), memoria, intervallo effimero e tempi veri; senza file
// dell'apparecchio. Stampa resoconto e verdetto con t.Log.
func TestCandidatoVero(t *testing.T) {
	gguf := os.Getenv("GESTRIP_PROVA_CANDIDATO_GGUF")
	if gguf == "" {
		t.Skip("corsa vera del candidato: serve GESTRIP_PROVA_CANDIDATO_GGUF (vedi docs/SVILUPPO.md, slice 205)")
	}
	fi, err := os.Stat(gguf)
	if err != nil {
		t.Fatal(err)
	}
	o := opzioniVerifica{Oreficerie: oreficerieDiDefault}
	o.Candidato, o.candidatoDato = "candidato-prova", true
	o.Programma, o.Cartella = os.Getenv("GESTRIP_PROVA_CANDIDATO_PROGRAMMA"), filepath.Dir(gguf)
	if p := os.Getenv("GESTRIP_PROVA_CANDIDATO_PORTA"); p != "" {
		if o.Porta, err = strconv.Atoi(p); err != nil {
			t.Fatal(err)
		}
	}
	if n := os.Getenv("GESTRIP_PROVA_CANDIDATO_PER_CATEGORIA"); n != "" {
		if o.PerCategoria, err = strconv.Atoi(n); err != nil {
			t.Fatal(err)
		}
		o.perCategoriaData = true
	}
	o.catalogo = &modelli.Catalogo{Versione: modelli.VersioneCatalogo, Modelli: []modelli.Voce{{Nome: "candidato-prova",
		File: filepath.Base(gguf), URL: "https://esempio.invalid/candidato-prova.gguf", Dimensione: fi.Size(),
		SHA256: os.Getenv("GESTRIP_PROVA_CANDIDATO_SHA256"), Licenza: "da verificare"}}}
	if err := o.catalogo.Modelli[0].Controlla(); err != nil {
		t.Fatalf("voce del catalogo di prova: %v", err)
	}
	var out bytes.Buffer
	err = verificaModello(t.Context(), o, &out, testWriter{t})
	t.Log("\n" + out.String())
	switch {
	case err == nil:
		t.Log("uscita 0: promuovibile")
	case errors.Is(err, errNonPromuovibile):
		t.Log("uscita 3: non promuovibile")
	default:
		t.Fatalf("uscita %d: %v", map[bool]int{true: 2, false: 1}[errors.Is(err, errUsoVerifica)], err)
	}
}

// testWriter manda l'avanzamento al registro del test.
type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}
