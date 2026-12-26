//go:build linux

package aggiornamenti

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// chiave è la coppia finta dei test, generata in memoria: mai una chiave vera.
type chiave struct {
	pub  minisign.PublicKey
	priv minisign.PrivateKey
}

func nuovaChiave(t *testing.T) chiave {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return chiave{pub, priv}
}

func (k chiave) firma(t *testing.T, dati []byte, commento string) []byte {
	t.Helper()
	r := minisign.NewReader(bytes.NewReader(dati))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	return r.SignWithComments(k.priv, commento, "firma di prova")
}

func impronta(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func canaleDi(v string) string {
	if strings.Contains(v, "-beta.") {
		return "beta"
	}
	return "stabile"
}

// voceTar è un'entrata scritta a mano nel tar (per i casi cattivi).
type voceTar struct {
	nome, contenuto, collegamento string
	tipo                          byte
	modo                          int64
	formato                       tar.Format // 0: PAX
}

func scriviTar(t *testing.T, voci []voceTar) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, v := range voci {
		h := &tar.Header{Name: v.nome, Typeflag: v.tipo, Mode: v.modo, Size: int64(len(v.contenuto)), Linkname: v.collegamento,
			ModTime: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC), Format: tar.FormatPAX}
		if v.formato != 0 {
			h.Format = v.formato
		}
		if v.tipo != tar.TypeReg {
			h.Size = 0
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if v.tipo == tar.TypeReg {
			if _, err := w.Write([]byte(v.contenuto)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// pacchettoTar è il tar di un pacchetto firmato con k: bin/gestrip eseguibile e un file di dati.
func pacchettoTar(t *testing.T, k chiave, ver string) []byte {
	t.Helper()
	file := map[string]string{"bin/gestrip": "#!/bin/sh\necho " + ver + "\n", "share/leggimi.txt": "ciao " + ver}
	m := pacchetto.Manifest{Formato: 1, Versione: ver, Canale: canaleDi(ver), Creato: "2026-12-20T10:00:00Z"}
	for _, p := range []string{"bin/gestrip", "share/leggimi.txt"} {
		m.File = append(m.File, pacchetto.VoceFile{Percorso: p, Dimensione: int64(len(file[p])), SHA256: impronta([]byte(file[p])),
			Eseguibile: p == "bin/gestrip"})
	}
	man, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return scriviTar(t, []voceTar{
		{nome: "bin/", tipo: tar.TypeDir, modo: 0o755},
		{nome: "bin/gestrip", tipo: tar.TypeReg, contenuto: file["bin/gestrip"], modo: 0o755},
		{nome: "share/leggimi.txt", tipo: tar.TypeReg, contenuto: file["share/leggimi.txt"]},
		{nome: pacchetto.NomeManifest, tipo: tar.TypeReg, contenuto: string(man)},
		{nome: pacchetto.NomeFirma, tipo: tar.TypeReg, contenuto: string(k.firma(t, man, "gestrip "+ver+" "+canaleDi(ver)))},
	})
}

// indice è l'indice firmato con k per il canale del percorso.
func indice(t *testing.T, k chiave, canale, ver string, tarb []byte) (dati, firma []byte) {
	t.Helper()
	dati, err := json.Marshal(map[string]any{"formato": 1, "canale": canale, "versione": ver, "pacchetto": "gestrip-" + ver + ".tar",
		"dimensione": len(tarb), "sha256": impronta(tarb)})
	if err != nil {
		t.Fatal(err)
	}
	return dati, k.firma(t, dati, "gestrip-indice "+canale+" "+ver)
}

// server è il server finto degli aggiornamenti (TLS di httptest): file per percorso, Range con http.ServeContent, le
// richieste contate, un aggancio per cambiare la risposta.
type server struct {
	*httptest.Server
	mu        sync.Mutex
	file      map[string][]byte
	richieste []string
	ranges    []string
	aggancio  func(w http.ResponseWriter, r *http.Request) bool // true: risposta già data
}

func nuovoServer(t *testing.T) *server {
	t.Helper()
	s := &server{file: map[string][]byte{}}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.richieste = append(s.richieste, r.URL.Path)
		s.ranges = append(s.ranges, r.Header.Get("Range"))
		b, ok := s.file[r.URL.Path]
		agg := s.aggancio
		s.mu.Unlock()
		if agg != nil && agg(w, r) {
			return
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *server) metti(p string, b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.file[p] = b
}

func (s *server) quante(prefisso string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.richieste {
		if strings.HasPrefix(r, prefisso) {
			n++
		}
	}
	return n
}

// pubblica mette sul server indice e pacchetto della versione ver sul canale.
func (s *server) pubblica(t *testing.T, k chiave, canale, ver string) []byte {
	t.Helper()
	tarb := pacchettoTar(t, k, ver)
	dati, firma := indice(t, k, canale, ver, tarb)
	s.metti("/"+canale+"/indice.json", dati)
	s.metti("/"+canale+"/indice.json.minisig", firma)
	s.metti("/"+canale+"/gestrip-"+ver+".tar", tarb)
	return tarb
}

// prova è un Controllore sui finti: chiave, server, cartella temporanea, massimo e spazio dati dal test.
type prova struct {
	k       chiave
	s       *server
	c       *Controllore
	massimo string
	libero  uint64
	annunci []Pronto
}

func nuovaProva(t *testing.T, canale string) *prova {
	t.Helper()
	p := &prova{k: nuovaChiave(t), s: nuovoServer(t), libero: 1 << 40}
	chiavi := []minisign.PublicKey{p.k.pub}
	p.c = Nuovo(p.s.URL, canale, "1.2.0", filepath.Join(t.TempDir(), "aggiornamenti"))
	p.c.Massimo = func() (string, error) { return p.massimo, nil }
	p.c.CiSonoChiavi = func() bool { return true }
	p.c.FirmaIndice = func(d, f []byte, n string) (string, error) { return pacchetto.VerificaFirma(d, f, chiavi, n) }
	p.c.Verifica = func(c, corrente string) (pacchetto.Risultato, error) { return pacchetto.Verifica(c, chiavi, corrente) }
	p.c.Annuncia = func(_ context.Context, x Pronto) error { p.annunci = append(p.annunci, x); return nil }
	p.c.Client = p.s.Client()
	p.c.SpazioLibero = func(string) (uint64, error) { return p.libero, nil }
	p.c.nuovoScaricatore = func() *modelli.Scaricatore {
		sc := modelli.Nuovo()
		sc.Attesa = time.Millisecond
		return sc
	}
	return p
}

// riavviato è un Controllore nuovo con le stesse impostazioni di p.c, come dopo un riavvio di serve: stessa cartella,
// niente in memoria.
func (p *prova) riavviato() *Controllore {
	c := Nuovo(p.c.Indirizzo, p.c.Canale, p.c.Programma, p.c.Cartella)
	c.Massimo, c.CiSonoChiavi, c.FirmaIndice, c.Verifica = p.c.Massimo, p.c.CiSonoChiavi, p.c.FirmaIndice, p.c.Verifica
	c.Annuncia, c.AnnunciaRitiro = p.c.Annuncia, p.c.AnnunciaRitiro
	c.Client, c.SpazioLibero, c.nuovoScaricatore = p.c.Client, p.c.SpazioLibero, p.c.nuovoScaricatore
	return c
}

// voci sono i nomi nella cartella degli aggiornamenti e in quella dello scaricamento (con «scaricamento/» davanti).
func (p *prova) voci(t *testing.T) []string {
	t.Helper()
	var nomi []string
	es, err := os.ReadDir(p.c.Cartella)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		nomi = append(nomi, e.Name())
		if e.Name() == NomeScaricamento {
			sotto, err := os.ReadDir(filepath.Join(p.c.Cartella, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range sotto {
				nomi = append(nomi, NomeScaricamento+"/"+x.Name())
			}
		}
	}
	return nomi
}

func (p *prova) vociSono(t *testing.T, attese ...string) {
	t.Helper()
	got := strings.Join(p.voci(t), ",")
	if want := strings.Join(attese, ","); got != want {
		t.Fatalf("nella cartella %q, attese %q", got, want)
	}
}

func erroreCon(t *testing.T, err error, testo string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), testo) {
		t.Fatalf("errore %v, atteso con %q", err, testo)
	}
}
