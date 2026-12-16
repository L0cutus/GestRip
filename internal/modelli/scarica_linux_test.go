package modelli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// datiDiProva sono i byte di un modello inventato (non compressibili, così nessun livello li
// accorcia), sempre uguali.
func datiDiProva(n int) []byte {
	r := rand.New(rand.NewPCG(202, 202))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

const dimensioneProva = 300 << 10 // più blocchi da 256 KiB: il taglio a metà cade dentro il file

func improntaDiByte(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// serverDiProva è un server https finto (httptest, mai rete esterna) che conta le richieste e i
// Range ricevuti; gestore decide la risposta.
type serverDiProva struct {
	*httptest.Server
	richieste atomic.Int32
	mu        sync.Mutex
	ranges    []string
}

func nuovoServer(t *testing.T, gestore http.HandlerFunc) *serverDiProva {
	t.Helper()
	s := &serverDiProva{}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.richieste.Add(1)
		s.mu.Lock()
		s.ranges = append(s.ranges, r.Header.Get("Range"))
		s.mu.Unlock()
		gestore(w, r)
	}))
	s.Config.ErrorLog = log.New(io.Discard, "", 0) // le chiusure volute e i certificati rifiutati non sporcano l'uscita
	s.StartTLS()
	t.Cleanup(s.Close)
	return s
}

func (s *serverDiProva) rangeRicevuti() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.ranges...)
}

// serviTutto risponde come un server vero (Range compreso) con http.ServeContent.
func serviTutto(dati []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "modello.gguf", time.Time{}, bytes.NewReader(dati))
	}
}

// voceDi è la voce del catalogo per i byte dati, servita da s.
func voceDi(s *serverDiProva, dati []byte) Voce {
	return Voce{Nome: "prova", File: "prova.gguf", URL: s.URL + "/prova.gguf", Dimensione: int64(len(dati)),
		SHA256: improntaDiByte(dati), Licenza: "Apache-2.0"}
}

// scaricatoreDi è uno scaricatore per i test: il client del server finto, spazio abbondante,
// nessun margine, un solo tentativo senza progressi, attese brevi.
func scaricatoreDi(s *serverDiProva) *Scaricatore {
	return &Scaricatore{Client: s.Client(), SpazioLibero: func(string) (uint64, error) { return 1 << 40, nil },
		Tentativi: 1, Attesa: time.Millisecond, Inattivita: 10 * time.Second}
}

func leggi(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func scrivi(t *testing.T, p string, b []byte, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(p, b, perm); err != nil {
		t.Fatal(err)
	}
}

func nonCe(t *testing.T, p string) {
	t.Helper()
	if _, err := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s c'è (%v)", filepath.Base(p), err)
	}
}

// controllaBuono vuole il file finale verificato, 0400, e niente .parziale.
func controllaBuono(t *testing.T, cartella string, v Voce) {
	t.Helper()
	st, err := Verifica(context.Background(), cartella, v)
	if err != nil || st != Buono {
		t.Fatalf("verifica: %v %v", st, err)
	}
	fi, err := os.Stat(Percorso(cartella, v))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o400 {
		t.Errorf("permessi del modello %04o, voluti 0400", fi.Mode().Perm())
	}
	nonCe(t, Percorso(cartella, v)+EstensioneParziale)
}

// Scaricamento pulito: cartella creata 0700, file 0400 verificato, nessun .parziale, una richiesta
// senza Range e con Accept-Encoding identity.
func TestScaricaEVerifica(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	var codifica atomic.Value
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		codifica.Store(r.Header.Get("Accept-Encoding"))
		serviTutto(dati)(w, r)
	})
	v := voceDi(s, dati)
	cartella := filepath.Join(t.TempDir(), "modelli")
	var massimo atomic.Int64
	sc := scaricatoreDi(s)
	sc.Avanzamento = func(fatti, totale int64) {
		if totale != v.Dimensione || fatti > totale {
			t.Errorf("avanzamento %d/%d", fatti, totale)
		}
		massimo.Store(fatti)
	}
	es, err := sc.Scarica(context.Background(), cartella, v)
	if err != nil {
		t.Fatal(err)
	}
	if es.GiaPresente || es.Ripresi != 0 || es.Scaricati != v.Dimensione || es.Tentativi != 1 {
		t.Errorf("esito %+v", es)
	}
	controllaBuono(t, cartella, v)
	if fi, err := os.Stat(cartella); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("cartella: %v %v", fi.Mode(), err)
	}
	if r := s.rangeRicevuti(); len(r) != 1 || r[0] != "" {
		t.Errorf("range: %q", r)
	}
	if codifica.Load() != "identity" {
		t.Errorf("Accept-Encoding %q", codifica.Load())
	}
	if massimo.Load() != v.Dimensione {
		t.Errorf("avanzamento finale %d", massimo.Load())
	}
}

// tagliaA serve il file con Range ma, finché taglia è vero, chiude la connessione arrivato al byte
// a (dal file intero), dopo aver promesso tutto con Content-Length.
func tagliaA(dati []byte, a int64, taglia *atomic.Bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !taglia.Load() {
			serviTutto(dati)(w, r)
			return
		}
		da := int64(0)
		if rg := r.Header.Get("Range"); rg != "" {
			n, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(rg, "bytes="), "-"), 10, 64)
			if err != nil {
				http.Error(w, "range", http.StatusBadRequest)
				return
			}
			da = n
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", da, len(dati)-1, len(dati)))
			w.Header().Set("Content-Length", strconv.Itoa(len(dati)-int(da)))
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.Header().Set("Content-Length", strconv.Itoa(len(dati)))
			w.WriteHeader(http.StatusOK)
		}
		if da < a {
			_, _ = w.Write(dati[da:a]) // il client può aver già chiuso: non conta
		}
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler) // connessione chiusa a metà
	}
}

// Un taglio a metà lascia il .parziale e torna Interrotto; la chiamata dopo riprende con Range dal
// byte dove si era fermata e finisce con il file verificato.
func TestRiprendeDopoUnTaglio(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	meta := int64(len(dati) / 2)
	var taglia atomic.Bool
	taglia.Store(true)
	s := nuovoServer(t, tagliaA(dati, meta, &taglia))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	sc := scaricatoreDi(s)

	_, err := sc.Scarica(context.Background(), cartella, v)
	var interrotto *Interrotto
	if !errors.As(err, &interrotto) || interrotto.Fatti != meta || interrotto.Totale != v.Dimensione {
		t.Fatalf("primo giro: %v", err)
	}
	parziale := Percorso(cartella, v) + EstensioneParziale
	if b := leggi(t, parziale); !bytes.Equal(b, dati[:meta]) {
		t.Fatalf(".parziale di %d byte, voluti i primi %d", len(b), meta)
	}
	if fi, _ := os.Stat(parziale); fi.Mode().Perm() != 0o600 {
		t.Errorf("permessi del .parziale %04o", fi.Mode().Perm())
	}
	nonCe(t, Percorso(cartella, v))
	if n, ok := Parziale(cartella, v); !ok || n != meta {
		t.Errorf("Parziale: %d %v", n, ok)
	}

	taglia.Store(false)
	es, err := sc.Scarica(context.Background(), cartella, v)
	if err != nil {
		t.Fatal(err)
	}
	if es.Ripresi != meta || es.Scaricati != v.Dimensione-meta {
		t.Errorf("esito %+v", es)
	}
	r := s.rangeRicevuti()
	if ultimo := r[len(r)-1]; ultimo != "bytes="+strconv.FormatInt(meta, 10)+"-" {
		t.Errorf("range della ripresa %q", ultimo)
	}
	controllaBuono(t, cartella, v)
}

// Dentro la stessa chiamata un tentativo che porta byte nuovi azzera il conto: dopo un taglio si
// riprende da soli anche con un solo tentativo senza progressi.
func TestRitentaDaSoloDopoUnProgresso(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	var taglia atomic.Bool
	taglia.Store(true)
	var prima atomic.Bool
	gestore := tagliaA(dati, int64(len(dati)/3), &taglia)
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		if prima.Swap(true) {
			taglia.Store(false)
		}
		gestore(w, r)
	})
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	es, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if err != nil {
		t.Fatal(err)
	}
	if es.Tentativi != 2 || es.Scaricati != v.Dimensione {
		t.Errorf("esito %+v", es)
	}
	controllaBuono(t, cartella, v)
}

// Un server che non sa riprendere (risponde 200 al Range) fa ripartire da zero: i byte vecchi del
// .parziale, anche sbagliati, non restano.
func TestServerSenzaRange(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(dati)))
		_, _ = w.Write(dati) // ignora il Range
	})
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	scrivi(t, Percorso(cartella, v)+EstensioneParziale, bytes.Repeat([]byte{7}, len(dati)/2), 0o600)
	es, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if err != nil {
		t.Fatal(err)
	}
	if es.Ripresi != 0 || es.Scaricati != v.Dimensione { // il .parziale troncato non è servito
		t.Errorf("esito %+v", es)
	}
	if r := s.rangeRicevuti(); len(r) != 1 || r[0] == "" {
		t.Errorf("range %q: voluto uno con Range", r)
	}
	controllaBuono(t, cartella, v)
}

// Un 206 che non risponde alla domanda (inizio, totale, fine, lunghezza sbagliati, intestazione
// assente) ferma lo scaricamento senza altri tentativi e senza toccare il .parziale.
func TestContentRangeSbagliato(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	meta := len(dati) / 2
	n := len(dati)
	casi := []struct {
		nome, contentRange string
		lunghezza          int
		dice               string
	}{
		{"inizio diverso", fmt.Sprintf("bytes %d-%d/%d", meta-10, n-1, n), n - meta + 10, "riprende da"},
		{"inizio zero", fmt.Sprintf("bytes 0-%d/%d", n-1, n), n, "riprende da"},
		{"totale diverso", fmt.Sprintf("bytes %d-%d/%d", meta, n, n+1), n - meta + 1, "in tutto"},
		{"totale ignoto", fmt.Sprintf("bytes %d-%d/*", meta, n-1), n - meta, "Content-Range"},
		{"fine oltre", fmt.Sprintf("bytes %d-%d/%d", meta, n, n), n - meta + 1, "fuori"},
		{"fine prima", fmt.Sprintf("bytes %d-%d/%d", meta, meta-1, n), 0, "fuori"},
		{"assente", "", n - meta, "Content-Range"},
		{"illeggibile", "bytes x-y/z", n - meta, "Content-Range"},
		{"lunghezza diversa", fmt.Sprintf("bytes %d-%d/%d", meta, n-1, n), n - meta - 1, "Content-Length"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
				if c.contentRange != "" {
					w.Header().Set("Content-Range", c.contentRange)
				}
				w.Header().Set("Content-Length", strconv.Itoa(c.lunghezza))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(dati[n-c.lunghezza:])
			})
			v := voceDi(s, dati)
			cartella := cartellaDiProva(t)
			parziale := Percorso(cartella, v) + EstensioneParziale
			scrivi(t, parziale, dati[:meta], 0o600)
			sc := scaricatoreDi(s)
			sc.Tentativi = 3
			_, err := sc.Scarica(context.Background(), cartella, v)
			if !errors.Is(err, ErrRisposta) || !strings.Contains(err.Error(), c.dice) {
				t.Errorf("errore %v, voluto ErrRisposta con %q", err, c.dice)
			}
			if s.richieste.Load() != 1 {
				t.Errorf("%d richieste: una risposta sbagliata non si ritenta", s.richieste.Load())
			}
			if !bytes.Equal(leggi(t, parziale), dati[:meta]) {
				t.Error(".parziale cambiato")
			}
			nonCe(t, Percorso(cartella, v))
		})
	}
	// Un 206 a una richiesta senza Range (nessun .parziale) non vale.
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", n-1, n))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(dati)
	})
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); !errors.Is(err, ErrRisposta) {
		t.Errorf("206 senza Range: %v", err)
	}
	nonCe(t, Percorso(cartella, v))
}

// Un server che manda più byte del catalogo: con Content-Length si rifiuta prima di scrivere; senza
// (a pezzi) non si scrive mai oltre la dimensione e il .parziale si svuota.
func TestFilePiuLungoDelDichiarato(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	lungo := append(append([]byte(nil), dati...), datiDiProva(1000)...)
	t.Run("con Content-Length", func(t *testing.T) {
		s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(lungo)))
			_, _ = w.Write(lungo)
		})
		v := voceDi(s, dati)
		cartella := cartellaDiProva(t)
		sc := scaricatoreDi(s)
		sc.Avanzamento = func(int64, int64) { t.Error("scritto qualcosa") }
		if _, err := sc.Scarica(context.Background(), cartella, v); !errors.Is(err, ErrRisposta) {
			t.Errorf("errore %v", err)
		}
		if n, _ := Parziale(cartella, v); n != 0 {
			t.Errorf(".parziale di %d byte", n)
		}
		nonCe(t, Percorso(cartella, v))
	})
	t.Run("a pezzi", func(t *testing.T) {
		s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			for b := range aPezzi(lungo, 64<<10) {
				_, _ = w.Write(b)
				w.(http.Flusher).Flush()
			}
		})
		v := voceDi(s, dati)
		cartella := cartellaDiProva(t)
		sc := scaricatoreDi(s)
		var oltre atomic.Bool
		sc.Avanzamento = func(fatti, totale int64) { oltre.Store(oltre.Load() || fatti > totale) }
		if _, err := sc.Scarica(context.Background(), cartella, v); !errors.Is(err, ErrTroppoLungo) {
			t.Errorf("errore %v", err)
		}
		if oltre.Load() {
			t.Error("scritto oltre la dimensione del catalogo")
		}
		if n, ok := Parziale(cartella, v); ok && n != 0 {
			t.Errorf(".parziale di %d byte", n)
		}
		nonCe(t, Percorso(cartella, v))
	})
}

// aPezzi taglia b in pezzi da n byte.
func aPezzi(b []byte, n int) func(func([]byte) bool) {
	return func(yield func([]byte) bool) {
		for len(b) > 0 {
			k := min(n, len(b))
			if !yield(b[:k]) {
				return
			}
			b = b[k:]
		}
	}
}

// Stessa dimensione, byte diversi: l'impronta non torna, il file scaricato si toglie e il finale non
// nasce. Anche un .parziale già intero (blackout prima della rinomina) si riverifica.
func TestImprontaSbagliata(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	altri := bytes.Clone(dati)
	altri[len(altri)/2] ^= 1
	s := nuovoServer(t, serviTutto(altri))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); !errors.Is(err, ErrImpronta) {
		t.Fatalf("errore %v", err)
	}
	nonCe(t, Percorso(cartella, v))
	nonCe(t, Percorso(cartella, v)+EstensioneParziale)

	scrivi(t, Percorso(cartella, v)+EstensioneParziale, altri, 0o600)
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); !errors.Is(err, ErrImpronta) {
		t.Fatalf(".parziale intero sbagliato: %v", err)
	}
	if s.richieste.Load() != 1 {
		t.Errorf("%d richieste: un .parziale intero non si riscarica", s.richieste.Load())
	}
	nonCe(t, Percorso(cartella, v))
}

// Un .parziale già intero e giusto (blackout fra la verifica e la rinomina) si pubblica senza rete.
func TestParzialeInteroSiPubblica(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	scrivi(t, Percorso(cartella, v)+EstensioneParziale, dati, 0o600)
	// Non manca niente: lo spazio non si controlla (qui non ci sarebbe nemmeno il margine).
	sc := scaricatoreDi(s)
	sc.SpazioLibero = func(string) (uint64, error) { return 0, nil }
	sc.Margine = MargineDiDefault
	es, err := sc.Scarica(context.Background(), cartella, v)
	if err != nil || es.Ripresi != v.Dimensione || es.Scaricati != 0 {
		t.Fatalf("%+v %v", es, err)
	}
	if s.richieste.Load() != 0 {
		t.Errorf("%d richieste", s.richieste.Load())
	}
	controllaBuono(t, cartella, v)
}

// Un .parziale più lungo del catalogo si butta e si riparte da zero.
func TestParzialeOltreLaDimensione(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	scrivi(t, Percorso(cartella, v)+EstensioneParziale, append(bytes.Clone(dati), 1), 0o600)
	es, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if err != nil || es.Ripresi != 0 {
		t.Fatalf("%+v %v", es, err)
	}
	if r := s.rangeRicevuti(); len(r) != 1 || r[0] != "" {
		t.Errorf("range %q", r)
	}
	controllaBuono(t, cartella, v)
}

// Lo spazio si controlla prima della prima richiesta: serve la parte che manca più il margine,
// giusta al byte.
func TestSpazioInsufficiente(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	const margine = 5 << 20
	meta := int64(len(dati) / 2)
	scrivi(t, Percorso(cartella, v)+EstensioneParziale, dati[:meta], 0o600)
	var chiesta atomic.Value
	sc := scaricatoreDi(s)
	sc.Margine = margine
	libero := uint64(v.Dimensione-meta) + margine - 1
	sc.SpazioLibero = func(dir string) (uint64, error) { chiesta.Store(dir); return libero, nil }
	_, err := sc.Scarica(context.Background(), cartella, v)
	if !errors.Is(err, ErrSpazio) || !strings.Contains(err.Error(), "MiB") {
		t.Fatalf("errore %v", err)
	}
	if s.richieste.Load() != 0 {
		t.Errorf("%d richieste con lo spazio che non basta", s.richieste.Load())
	}
	if chiesta.Load() != cartella {
		t.Errorf("spazio chiesto per %v", chiesta.Load())
	}
	if !bytes.Equal(leggi(t, Percorso(cartella, v)+EstensioneParziale), dati[:meta]) {
		t.Error(".parziale cambiato")
	}
	vuota := cartellaDiProva(t)
	if _, err := sc.Scarica(context.Background(), vuota, v); !errors.Is(err, ErrSpazio) {
		t.Errorf("senza .parziale: %v", err)
	}
	nonCe(t, Percorso(vuota, v)+EstensioneParziale) // niente .parziale vuoto lasciato in giro
	sc.SpazioLibero = func(string) (uint64, error) { return 0, errors.New("statfs rotto") }
	if _, err := sc.Scarica(context.Background(), cartella, v); !errors.Is(err, ErrSpazio) {
		t.Errorf("spazio illeggibile: %v", err)
	}
	libero++
	sc.SpazioLibero = func(string) (uint64, error) { return libero, nil }
	if _, err := sc.Scarica(context.Background(), cartella, v); err != nil {
		t.Fatalf("spazio giusto al byte: %v", err)
	}
	controllaBuono(t, cartella, v)
}

// Un modello già presente e verificato non si tocca: nessuna richiesta, stessi byte, stessi
// permessi, stessa ora di modifica.
func TestModelloBuonoNonSiTocca(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	p := Percorso(cartella, v)
	scrivi(t, p, dati, 0o440)
	vecchia := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(p, vecchia, vecchia); err != nil {
		t.Fatal(err)
	}
	es, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if err != nil || !es.GiaPresente {
		t.Fatalf("%+v %v", es, err)
	}
	if s.richieste.Load() != 0 {
		t.Errorf("%d richieste", s.richieste.Load())
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o440 || !fi.ModTime().Equal(vecchia) || !bytes.Equal(leggi(t, p), dati) {
		t.Errorf("modello toccato: %v %v", fi.Mode(), fi.ModTime())
	}
	nonCe(t, p+EstensioneParziale)
}

// Un file finale diverso dal catalogo (impronta, dimensione, collegamento, cartella) non si
// sovrascrive mai e non si scarica niente: l'errore dice cosa fare.
func TestFinaleDiversoNonSiSovrascrive(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	corrotto := bytes.Clone(dati)
	corrotto[0] ^= 0xff
	casi := map[string]func(t *testing.T, p string){
		"impronta":     func(t *testing.T, p string) { scrivi(t, p, corrotto, 0o400) },
		"dimensione":   func(t *testing.T, p string) { scrivi(t, p, dati[:100], 0o400) },
		"collegamento": func(t *testing.T, p string) { mustSymlink(t, filepath.Join(t.TempDir(), "altrove"), p) },
		"cartella":     func(t *testing.T, p string) { mustMkdir(t, p) },
	}
	for nome, prepara := range casi {
		t.Run(nome, func(t *testing.T) {
			s := nuovoServer(t, serviTutto(dati))
			v := voceDi(s, dati)
			cartella := cartellaDiProva(t)
			p := Percorso(cartella, v)
			prepara(t, p)
			prima, _ := os.Lstat(p)
			_, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
			if !errors.Is(err, ErrFinaleDiverso) || !strings.Contains(err.Error(), "non lo sovrascrivo") {
				t.Fatalf("errore %v", err)
			}
			if s.richieste.Load() != 0 {
				t.Errorf("%d richieste", s.richieste.Load())
			}
			dopo, _ := os.Lstat(p)
			if prima.Mode() != dopo.Mode() || prima.Size() != dopo.Size() || !prima.ModTime().Equal(dopo.ModTime()) {
				t.Errorf("file finale toccato")
			}
			if nome == "impronta" && !bytes.Equal(leggi(t, p), corrotto) {
				t.Error("byte del file finale cambiati")
			}
			nonCe(t, p+EstensioneParziale)
		})
	}
}

func mustSymlink(t *testing.T, a, p string) {
	t.Helper()
	if err := os.Symlink(a, p); err != nil {
		t.Fatal(err)
	}
}

func mustMkdir(t *testing.T, p string) {
	t.Helper()
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
}

// fermaA manda i primi a byte e poi resta muto finché la richiesta non finisce.
func fermaA(dati []byte, a int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(dati)))
		_, _ = w.Write(dati[:a])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
}

// Il contesto annullato a metà ferma lo scaricamento subito: Interrotto con context.Canceled, il
// .parziale resta con i byte arrivati.
func TestAnnullamento(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	meta := len(dati) / 2
	s := nuovoServer(t, fermaA(dati, meta))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	sc := scaricatoreDi(s)
	sc.Tentativi = 5
	sc.Avanzamento = func(fatti, _ int64) {
		if fatti == int64(meta) {
			annulla()
		}
	}
	_, err := sc.Scarica(ctx, cartella, v)
	var interrotto *Interrotto
	if !errors.As(err, &interrotto) || !errors.Is(err, context.Canceled) || interrotto.Fatti != int64(meta) {
		t.Fatalf("errore %v", err)
	}
	if n, ok := Parziale(cartella, v); !ok || n != int64(meta) {
		t.Errorf(".parziale %d %v", n, ok)
	}
	if s.richieste.Load() != 1 {
		t.Errorf("%d richieste dopo l'annullamento", s.richieste.Load())
	}
	nonCe(t, Percorso(cartella, v))
}

// Un server che smette di mandare dati: dopo Inattivita il tentativo si chiude; con un solo
// tentativo senza progressi lo scaricamento si ferma con ErrInattivo e il .parziale resta.
func TestServerMuto(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	meta := len(dati) / 2
	s := nuovoServer(t, fermaA(dati, meta))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	sc := scaricatoreDi(s)
	sc.Inattivita = time.Second // abbastanza per una macchina carica: il server non manda più niente
	_, err := sc.Scarica(context.Background(), cartella, v)
	var interrotto *Interrotto
	if !errors.As(err, &interrotto) || !errors.Is(err, ErrInattivo) || interrotto.Fatti != int64(meta) {
		t.Fatalf("errore %v", err)
	}
	if s.richieste.Load() != 2 {
		t.Errorf("%d richieste, volute 2 (la seconda riprende e resta muta)", s.richieste.Load())
	}
}

// Un rinvio verso http si rifiuta prima di seguirlo (il server in chiaro non riceve niente); verso
// https si segue, con il Range.
func TestRinvii(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	var inChiaro atomic.Int32
	chiaro := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inChiaro.Add(1)
		_, _ = w.Write(dati)
	}))
	t.Cleanup(chiaro.Close)
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/verso-http":
			http.Redirect(w, r, chiaro.URL+"/prova.gguf", http.StatusFound)
		case "/verso-https":
			http.Redirect(w, r, "/prova.gguf", http.StatusMovedPermanently)
		case "/in-giro":
			http.Redirect(w, r, "/in-giro", http.StatusFound)
		default:
			if k, ok := strings.CutPrefix(r.URL.Path, "/catena/"); ok { // k rinvii prima del file
				if n, _ := strconv.Atoi(k); n > 0 {
					http.Redirect(w, r, "/catena/"+strconv.Itoa(n-1), http.StatusFound)
					return
				}
			}
			serviTutto(dati)(w, r)
		}
	})
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	v.URL = s.URL + "/verso-http"
	sc := scaricatoreDi(s)
	sc.Tentativi = 3
	if _, err := sc.Scarica(context.Background(), cartella, v); !errors.Is(err, ErrRinvio) || !strings.Contains(err.Error(), "https") {
		t.Fatalf("rinvio verso http: %v", err)
	}
	if inChiaro.Load() != 0 {
		t.Error("il server in chiaro ha ricevuto una richiesta")
	}
	if s.richieste.Load() != 1 {
		t.Errorf("%d richieste: un rinvio rifiutato non si ritenta", s.richieste.Load())
	}
	nonCe(t, Percorso(cartella, v))
	if n, _ := Parziale(cartella, v); n != 0 {
		t.Errorf(".parziale di %d byte", n)
	}

	v.URL = s.URL + "/in-giro"
	if _, err := sc.Scarica(context.Background(), cartella, v); !errors.Is(err, ErrRinvio) {
		t.Errorf("rinvii in giro: %v", err)
	}

	// Il confine dei rinvii, come il client di default della libreria standard: la richiesta dopo
	// il decimo rinvio non parte (9 rinvii si seguono, 10 no).
	v9 := v
	v9.URL = s.URL + "/catena/9"
	if _, err := sc.Scarica(context.Background(), cartellaDiProva(t), v9); err != nil {
		t.Errorf("9 rinvii: %v", err)
	}
	v10 := v
	v10.URL = s.URL + "/catena/10"
	if _, err := sc.Scarica(context.Background(), cartellaDiProva(t), v10); !errors.Is(err, ErrRinvio) {
		t.Errorf("10 rinvii: %v", err)
	}

	meta := len(dati) / 2
	scrivi(t, Percorso(cartella, v)+EstensioneParziale, dati[:meta], 0o600)
	v.URL = s.URL + "/verso-https"
	if _, err := sc.Scarica(context.Background(), cartella, v); err != nil {
		t.Fatalf("rinvio verso https: %v", err)
	}
	r := s.rangeRicevuti()
	if want := "bytes=" + strconv.Itoa(meta) + "-"; r[len(r)-1] != want || r[len(r)-2] != want {
		t.Errorf("range dopo il rinvio: %q", r[len(r)-2:])
	}
	controllaBuono(t, cartella, v)
}

// Un 5xx si ritenta (con l'attesa), un 4xx no; un 416 alla ripresa fa ripartire da zero.
func TestRispostaDiErrore(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	t.Run("503 poi bene", func(t *testing.T) {
		var n atomic.Int32
		s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
			if n.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			serviTutto(dati)(w, r)
		})
		v := voceDi(s, dati)
		cartella := cartellaDiProva(t)
		sc := scaricatoreDi(s)
		sc.Tentativi = 2
		es, err := sc.Scarica(context.Background(), cartella, v)
		if err != nil || es.Tentativi != 2 {
			t.Fatalf("%+v %v", es, err)
		}
		controllaBuono(t, cartella, v)
	})
	t.Run("503 sempre", func(t *testing.T) {
		s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) })
		v := voceDi(s, dati)
		sc := scaricatoreDi(s)
		sc.Tentativi = 3
		_, err := sc.Scarica(context.Background(), cartellaDiProva(t), v)
		var interrotto *Interrotto
		if !errors.As(err, &interrotto) || !errors.Is(err, ErrRisposta) || s.richieste.Load() != 3 {
			t.Errorf("errore %v dopo %d richieste", err, s.richieste.Load())
		}
	})
	t.Run("404", func(t *testing.T) {
		s := nuovoServer(t, http.NotFound)
		v := voceDi(s, dati)
		sc := scaricatoreDi(s)
		sc.Tentativi = 3
		_, err := sc.Scarica(context.Background(), cartellaDiProva(t), v)
		if !errors.Is(err, ErrRisposta) || !strings.Contains(err.Error(), "404") || s.richieste.Load() != 1 {
			t.Errorf("errore %v dopo %d richieste", err, s.richieste.Load())
		}
	})
	t.Run("416", func(t *testing.T) {
		s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			serviTutto(dati)(w, r)
		})
		v := voceDi(s, dati)
		cartella := cartellaDiProva(t)
		scrivi(t, Percorso(cartella, v)+EstensioneParziale, dati[:1000], 0o600)
		sc := scaricatoreDi(s)
		sc.Tentativi = 2
		if _, err := sc.Scarica(context.Background(), cartella, v); err != nil {
			t.Fatal(err)
		}
		if r := s.rangeRicevuti(); len(r) != 2 || r[1] != "" {
			t.Errorf("range %q", r)
		}
		controllaBuono(t, cartella, v)
	})
	// Un 416 senza una ripresa chiesta (niente .parziale) è una risposta sbagliata come un 404: non
	// si ritenta e non resta niente.
	t.Run("416 senza ripresa", func(t *testing.T) {
		s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Range", "bytes */"+strconv.Itoa(len(dati)))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		})
		v := voceDi(s, dati)
		cartella := cartellaDiProva(t)
		sc := scaricatoreDi(s)
		sc.Tentativi = 3
		_, err := sc.Scarica(context.Background(), cartella, v)
		var interrotto *Interrotto
		if !errors.Is(err, ErrRisposta) || !strings.Contains(err.Error(), "416") || errors.As(err, &interrotto) {
			t.Errorf("errore %v", err)
		}
		if s.richieste.Load() != 1 {
			t.Errorf("%d richieste", s.richieste.Load())
		}
		nonCe(t, Percorso(cartella, v)+EstensioneParziale)
	})
}

// Due scaricamenti nella stessa cartella non si pestano: il secondo trova il lucchetto.
func TestUnoScaricamentoAllaVolta(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	l, err := bloccaCartella(cartella)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); !errors.Is(err, ErrOccupata) {
		t.Errorf("errore %v", err)
	}
	if s.richieste.Load() != 0 {
		t.Errorf("%d richieste", s.richieste.Load())
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); err != nil {
		t.Fatal(err)
	}
}

// La cartella dei modelli deve essere una cartella vera e scrivibile solo dal proprietario; il
// .parziale non può essere un collegamento.
func TestCartellaEParzialeSicuri(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)

	aperta := filepath.Join(t.TempDir(), "aperta")
	mustMkdir(t, aperta)
	if err := os.Chmod(aperta, 0o777); err != nil {
		t.Fatal(err)
	}
	if _, err := scaricatoreDi(s).Scarica(context.Background(), aperta, v); !errors.Is(err, ErrCartella) {
		t.Errorf("cartella scrivibile da altri: %v", err)
	}
	gruppo := filepath.Join(t.TempDir(), "gruppo")
	mustMkdir(t, gruppo)
	if err := os.Chmod(gruppo, 0o770); err != nil {
		t.Fatal(err)
	}
	if _, err := scaricatoreDi(s).Scarica(context.Background(), gruppo, v); !errors.Is(err, ErrCartella) {
		t.Errorf("cartella scrivibile dal gruppo: %v", err)
	}
	vera := cartellaDiProva(t)
	link := filepath.Join(t.TempDir(), "link")
	mustSymlink(t, vera, link)
	if _, err := scaricatoreDi(s).Scarica(context.Background(), link, v); !errors.Is(err, ErrCartella) {
		t.Errorf("cartella collegamento: %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	scrivi(t, file, nil, 0o600)
	if _, err := scaricatoreDi(s).Scarica(context.Background(), file, v); !errors.Is(err, ErrCartella) {
		t.Errorf("cartella che è un file: %v", err)
	}

	cartella := cartellaDiProva(t)
	bersaglio := filepath.Join(t.TempDir(), "bersaglio")
	scrivi(t, bersaglio, []byte("non toccare"), 0o600)
	mustSymlink(t, bersaglio, Percorso(cartella, v)+EstensioneParziale)
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); err == nil {
		t.Error(".parziale collegamento accettato")
	}
	if string(leggi(t, bersaglio)) != "non toccare" {
		t.Error("scritto attraverso il collegamento")
	}
	if s.richieste.Load() != 0 {
		t.Errorf("%d richieste", s.richieste.Load())
	}
}

// Una voce sbagliata si rifiuta prima di qualunque cosa (anche se arriva da fuori dal catalogo).
func TestVoceSbagliataRifiutata(t *testing.T) {
	v := Voce{Nome: "x", File: "x.gguf", URL: "http://esempio.invalid/x", Dimensione: 1, SHA256: impronta0, Licenza: "MIT"}
	cartella := filepath.Join(t.TempDir(), "mai")
	if _, err := Nuovo().Scarica(context.Background(), cartella, v); !errors.Is(err, ErrCatalogo) {
		t.Errorf("errore %v", err)
	}
	nonCe(t, cartella)
}

// Verifica dice lo stato senza scrivere: assente, verificato, dimensione o impronta sbagliate, non
// un file; e si ferma con il contesto.
func TestVerifica(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	v := Voce{Nome: "prova", File: "prova.gguf", URL: "https://esempio.invalid/p", Dimensione: int64(len(dati)),
		SHA256: improntaDiByte(dati), Licenza: "MIT"}
	cartella := cartellaDiProva(t)
	p := Percorso(cartella, v)
	stato := func() Stato {
		t.Helper()
		st, err := Verifica(context.Background(), cartella, v)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := stato(); st != Assente || st.String() != "non scaricato" {
		t.Errorf("assente: %v", st)
	}
	scrivi(t, p, dati, 0o400)
	if st := stato(); st != Buono || st.String() != "verificato" {
		t.Errorf("buono: %v", st)
	}
	ctx, annulla := context.WithCancel(context.Background())
	annulla()
	if _, err := Verifica(ctx, cartella, v); !errors.Is(err, context.Canceled) {
		t.Errorf("contesto finito: %v", err)
	}
	mustRemove(t, p)
	scrivi(t, p, dati[1:], 0o400)
	if st := stato(); st != DimensioneDiversa {
		t.Errorf("corto: %v", st)
	}
	mustRemove(t, p)
	altri := bytes.Clone(dati)
	altri[5] ^= 1
	scrivi(t, p, altri, 0o400)
	if st := stato(); st != ImprontaDiversa || !strings.Contains(st.String(), "SHA-256") {
		t.Errorf("impronta: %v", st)
	}
	mustRemove(t, p)
	altrove := filepath.Join(t.TempDir(), "buono")
	scrivi(t, altrove, dati, 0o400)
	mustSymlink(t, altrove, p)
	if st := stato(); st != NonFile {
		t.Errorf("collegamento a un file buono: %v", st)
	}
}

func mustRemove(t *testing.T, p string) {
	t.Helper()
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
}

// cartellaDiProva è una cartella temporanea 0700 (t.TempDir segue la umask, che può lasciarla
// scrivibile dal gruppo: lo scaricamento la rifiuterebbe).
func cartellaDiProva(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.Chmod(d, 0o700); err != nil {
		t.Fatal(err)
	}
	return d
}

// Un file finale che compare fra la verifica e la rinomina (un altro processo, una copia a mano) non
// si sovrascrive: errore, il suo contenuto resta, quello scaricato resta come .parziale.
func TestFinaleComparsoNonSiSovrascrive(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	primaDiPubblicare = func(finale string) { scrivi(t, finale, []byte("altro"), 0o600) }
	t.Cleanup(func() { primaDiPubblicare = nil })
	_, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if !errors.Is(err, ErrFinaleDiverso) || !strings.Contains(err.Error(), "comparso") {
		t.Fatalf("errore %v", err)
	}
	if string(leggi(t, Percorso(cartella, v))) != "altro" {
		t.Error("file comparso sovrascritto")
	}
	if !bytes.Equal(leggi(t, Percorso(cartella, v)+EstensioneParziale), dati) {
		t.Error("file scaricato perso")
	}
	// Il .parziale va a 0400 solo dopo la rinomina: qui non è stato pubblicato e resta 0600.
	if fi, err := os.Stat(Percorso(cartella, v) + EstensioneParziale); err != nil {
		t.Error(err)
	} else if fi.Mode().Perm() != 0o600 {
		t.Errorf("permessi del .parziale non pubblicato %04o, voluti 0600", fi.Mode().Perm())
	}
	// Tolto l'altro file, si rilancia: il .parziale (rimasto scrivibile) si pubblica senza rete.
	primaDiPubblicare = nil
	mustRemove(t, Percorso(cartella, v))
	es, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if err != nil || es.Ripresi != v.Dimensione || es.Scaricati != 0 {
		t.Fatalf("dopo aver tolto il file comparso: %+v %v", es, err)
	}
	if s.richieste.Load() != 1 {
		t.Errorf("%d richieste: il .parziale intero non si riscarica", s.richieste.Load())
	}
	controllaBuono(t, cartella, v)
}

// M1 della revisione: un .parziale rimasto senza permesso di scrittura (0400, come lo lasciava la
// prima versione della 202 dopo un blackout fra il chmod e la rinomina) si riapre, si riporta a
// 0600 e si riprende: intero si pubblica senza rete, a metà riprende con Range.
func TestParzialeA0400SiRiprende(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	scrivi(t, Percorso(cartella, v)+EstensioneParziale, dati, 0o400)
	es, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if err != nil || es.Ripresi != v.Dimensione || s.richieste.Load() != 0 {
		t.Fatalf("intero a 0400: %+v %v, %d richieste", es, err, s.richieste.Load())
	}
	controllaBuono(t, cartella, v)

	altra := cartellaDiProva(t)
	meta := len(dati) / 2
	scrivi(t, Percorso(altra, v)+EstensioneParziale, dati[:meta], 0o400)
	es, err = scaricatoreDi(s).Scarica(context.Background(), altra, v)
	if err != nil || es.Ripresi != int64(meta) {
		t.Fatalf("a metà a 0400: %+v %v", es, err)
	}
	if r := s.rangeRicevuti(); r[len(r)-1] != "bytes="+strconv.Itoa(meta)+"-" {
		t.Errorf("range %q", r)
	}
	controllaBuono(t, altra, v)
}

// risponde416 dà un 416 con «bytes */T» (T 0: senza Content-Range) alle prime k riprese, poi serve
// il file come un server vero.
func risponde416(dati []byte, totale int, k int32) (http.HandlerFunc, *atomic.Int32) {
	var visti atomic.Int32
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" && visti.Add(1) <= k {
			if totale > 0 {
				w.Header().Set("Content-Range", "bytes */"+strconv.Itoa(totale))
			}
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		serviTutto(dati)(w, r)
	}, &visti
}

// M2 della revisione: un 416 con il totale del catalogo non butta il .parziale (si ritenta la
// ripresa); al secondo 416 di fila, o senza Content-Range, si riparte da zero; con un altro totale è
// ErrRisposta, senza ritentare e senza toccare il .parziale.
func TestRisposta416(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	meta := len(dati) / 2
	ripresa := "bytes=" + strconv.Itoa(meta) + "-"
	prepara := func(t *testing.T, g http.HandlerFunc) (*serverDiProva, Voce, string) {
		s := nuovoServer(t, g)
		v := voceDi(s, dati)
		cartella := cartellaDiProva(t)
		scrivi(t, Percorso(cartella, v)+EstensioneParziale, dati[:meta], 0o600)
		return s, v, cartella
	}
	t.Run("uno, totale giusto", func(t *testing.T) {
		g, _ := risponde416(dati, len(dati), 1)
		s, v, cartella := prepara(t, g)
		sc := scaricatoreDi(s)
		sc.Tentativi = 2
		es, err := sc.Scarica(context.Background(), cartella, v)
		if err != nil || es.Ripresi != int64(meta) || es.Scaricati != v.Dimensione-int64(meta) {
			t.Fatalf("%+v %v", es, err)
		}
		if r := s.rangeRicevuti(); len(r) != 2 || r[0] != ripresa || r[1] != ripresa {
			t.Errorf("range %q", r)
		}
		controllaBuono(t, cartella, v)
	})
	t.Run("due di fila", func(t *testing.T) {
		g, _ := risponde416(dati, len(dati), 2)
		s, v, cartella := prepara(t, g)
		sc := scaricatoreDi(s)
		sc.Tentativi = 3
		es, err := sc.Scarica(context.Background(), cartella, v)
		if err != nil || es.Ripresi != 0 {
			t.Fatalf("%+v %v", es, err)
		}
		if r := s.rangeRicevuti(); len(r) != 3 || r[0] != ripresa || r[1] != ripresa || r[2] != "" {
			t.Errorf("range %q", r)
		}
		controllaBuono(t, cartella, v)
	})
	t.Run("senza Content-Range", func(t *testing.T) {
		g, _ := risponde416(dati, 0, 1)
		s, v, cartella := prepara(t, g)
		sc := scaricatoreDi(s)
		sc.Tentativi = 2
		if _, err := sc.Scarica(context.Background(), cartella, v); err != nil {
			t.Fatal(err)
		}
		if r := s.rangeRicevuti(); len(r) != 2 || r[1] != "" {
			t.Errorf("range %q", r)
		}
		controllaBuono(t, cartella, v)
	})
	// «Di fila» vuol dire senza altre risposte in mezzo: 416, un pezzo con 206, di nuovo 416 non
	// fanno ripartire da zero (il secondo 416 si ritenta come il primo).
	t.Run("non di fila", func(t *testing.T) {
		pezzo := meta + 1000
		var k atomic.Int32
		s, v, cartella := prepara(t, func(w http.ResponseWriter, r *http.Request) {
			switch k.Add(1) {
			case 1, 3:
				w.Header().Set("Content-Range", "bytes */"+strconv.Itoa(len(dati)))
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			case 2:
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", meta, pezzo-1, len(dati)))
				w.Header().Set("Content-Length", strconv.Itoa(pezzo-meta))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(dati[meta:pezzo])
			default:
				serviTutto(dati)(w, r)
			}
		})
		sc := scaricatoreDi(s)
		sc.Tentativi = 3
		es, err := sc.Scarica(context.Background(), cartella, v)
		if err != nil || es.Ripresi != int64(meta) {
			t.Fatalf("%+v %v", es, err)
		}
		dopo := "bytes=" + strconv.Itoa(pezzo) + "-"
		if r := s.rangeRicevuti(); len(r) != 4 || r[0] != ripresa || r[1] != ripresa || r[2] != dopo || r[3] != dopo {
			t.Errorf("range %q", r)
		}
		controllaBuono(t, cartella, v)
	})
	t.Run("totale diverso", func(t *testing.T) {
		g, _ := risponde416(dati, len(dati)+1, 5)
		s, v, cartella := prepara(t, g)
		sc := scaricatoreDi(s)
		sc.Tentativi = 3
		if _, err := sc.Scarica(context.Background(), cartella, v); !errors.Is(err, ErrRisposta) || !strings.Contains(err.Error(), "in tutto") {
			t.Fatalf("errore %v", err)
		}
		if s.richieste.Load() != 1 {
			t.Errorf("%d richieste", s.richieste.Load())
		}
		if !bytes.Equal(leggi(t, Percorso(cartella, v)+EstensioneParziale), dati[:meta]) {
			t.Error(".parziale cambiato")
		}
	})
}

// B1 della revisione: un 206 si legge solo fino alla fine del suo Content-Range; se il corpo (a
// pezzi, senza Content-Length) ne ha di più, ErrTroppoLungo e niente oltre quella fine sul disco.
func TestRisposta206OltreIlSuoRange(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	meta := len(dati) / 2
	fine := meta + 999
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", meta, fine, len(dati)))
		w.WriteHeader(http.StatusPartialContent)
		for b := range aPezzi(dati[meta:], 500) {
			_, _ = w.Write(b)
			w.(http.Flusher).Flush()
		}
	})
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	scrivi(t, Percorso(cartella, v)+EstensioneParziale, dati[:meta], 0o600)
	sc := scaricatoreDi(s)
	sc.Tentativi = 3
	_, err := sc.Scarica(context.Background(), cartella, v)
	if !errors.Is(err, ErrTroppoLungo) || !strings.Contains(err.Error(), "Content-Range") {
		t.Fatalf("errore %v", err)
	}
	if b := leggi(t, Percorso(cartella, v)+EstensioneParziale); !bytes.Equal(b, dati[:fine+1]) {
		t.Errorf(".parziale di %d byte, voluti %d", len(b), fine+1)
	}
	if s.richieste.Load() != 1 {
		t.Errorf("%d richieste", s.richieste.Load())
	}
}

// Un 206 con un Content-Range più corto del resto del file è buono: si scrive il pezzo e si chiede
// il resto.
func TestRisposta206APezzi(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		rg := r.Header.Get("Range")
		if rg == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(dati)))
			_, _ = w.Write(dati[:1000])
			w.(http.Flusher).Flush()
			panic(http.ErrAbortHandler)
		}
		da, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(rg, "bytes="), "-"))
		a := min(da+40000, len(dati)) - 1
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", da, a, len(dati)))
		w.Header().Set("Content-Length", strconv.Itoa(a-da+1))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(dati[da : a+1])
	})
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); err != nil {
		t.Fatal(err)
	}
	controllaBuono(t, cartella, v)
}

// B3 della revisione: un server senza Range che cade sempre allo stesso punto non fa progressi (dal
// secondo giro riparte da zero e torna lì): dopo Tentativi giri senza superare il massimo si ferma.
func TestSenzaRangeCheCadeSempre(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	meta := len(dati) / 2
	s := nuovoServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(dati)))
		_, _ = w.Write(dati[:meta])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	v := voceDi(s, dati)
	sc := scaricatoreDi(s)
	sc.Tentativi = 2
	_, err := sc.Scarica(context.Background(), cartellaDiProva(t), v)
	var interrotto *Interrotto
	if !errors.As(err, &interrotto) || interrotto.Fatti != int64(meta) {
		t.Fatalf("errore %v", err)
	}
	if s.richieste.Load() != 3 {
		t.Errorf("%d richieste, volute 3 (una con progressi, due senza)", s.richieste.Load())
	}
}

// B6 della revisione: il client di default (trasporto della libreria standard, senza compressione,
// con i timeout) scarica; nei test cambia solo la fiducia nel certificato di httptest.
func TestClientDiDefault(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	sc := Nuovo()
	sc.SpazioLibero = func(string) (uint64, error) { return 1 << 40, nil }
	var visto *http.Transport
	sc.ritocca = func(tr *http.Transport) {
		visto = tr
		tr.TLSClientConfig = s.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	}
	if _, err := sc.Scarica(context.Background(), cartella, v); err != nil {
		t.Fatal(err)
	}
	if visto == nil || !visto.DisableCompression || visto.TLSHandshakeTimeout != 30*time.Second || visto.ResponseHeaderTimeout != time.Minute {
		t.Errorf("trasporto %+v", visto)
	}
	controllaBuono(t, cartella, v)
}

// Un certificato rifiutato non si ritenta.
func TestCertificatoRifiutatoNonSiRitenta(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	sc := scaricatoreDi(s)
	sc.Client = &http.Client{Transport: &http.Transport{}} // non si fida del certificato di httptest
	sc.Tentativi = 3
	es, err := sc.Scarica(context.Background(), cartellaDiProva(t), v)
	var interrotto *Interrotto
	if err == nil || errors.As(err, &interrotto) || !certificato(err) || es.Tentativi != 1 {
		t.Errorf("%+v %v", es, err)
	}
}

// Una cartella di un altro utente (sudo) si rifiuta.
func TestCartellaDiUnAltroUtente(t *testing.T) {
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	uidDelProcesso = func() int { return os.Geteuid() + 1 }
	t.Cleanup(func() { uidDelProcesso = os.Geteuid })
	if _, err := scaricatoreDi(s).Scarica(context.Background(), cartellaDiProva(t), v); !errors.Is(err, ErrCartella) || !strings.Contains(err.Error(), "sudo") {
		t.Errorf("errore %v", err)
	}
	if s.richieste.Load() != 0 {
		t.Errorf("%d richieste", s.richieste.Load())
	}
}
