//go:build linux

package aggiornamenti

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/modelli"
)

var bg = context.Background()

// Indice e pacchetto validi: il pacchetto scaricato, estratto e verificato sta in <cartella>/<versione>, pronto per il
// banner e annunciato una volta; un secondo controllo non riscarica e non riannuncia.
func TestIndiceEPacchettoValidi(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if _, ok := p.c.Pronto(); ok {
		t.Fatal("pronto prima del controllo")
	}
	es, err := p.c.Controlla(bg)
	if err != nil || es.Pronta != "1.3.0" {
		t.Fatalf("controllo: %+v %v", es, err)
	}
	if x, ok := p.c.Pronto(); !ok || x != (Pronto{Versione: "1.3.0", Canale: "stabile"}) {
		t.Fatalf("pronto: %+v %v", x, ok)
	}
	p.vociSono(t, "1.3.0", NomeScaricamento)
	if _, err := os.Stat(filepath.Join(p.c.Cartella, "1.3.0", "bin", "gestrip")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{p.c.Cartella, filepath.Join(p.c.Cartella, "1.3.0")} {
		if fi, err := os.Lstat(c); err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("%s: permessi %v %v", c, fi.Mode(), err)
		}
	}
	if fi, err := os.Lstat(filepath.Join(p.c.Cartella, "1.3.0", "share", "leggimi.txt")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file di dati: %v %v", fi.Mode(), err)
	}
	if fi, err := os.Lstat(filepath.Join(p.c.Cartella, "1.3.0", "bin", "gestrip")); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("eseguibile: %v %v", fi.Mode(), err)
	}
	if len(p.annunci) != 1 {
		t.Fatalf("annunci %v", p.annunci)
	}
	tar := p.s.quante("/stabile/gestrip-")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	if p.s.quante("/stabile/gestrip-") != tar || len(p.annunci) != 1 {
		t.Fatalf("riscaricato o riannunciato: %d richieste, annunci %v", p.s.quante("/stabile/gestrip-"), p.annunci)
	}
}

// Una macchina beta legge beta/indice.json e accetta anche una beta.
func TestCanaleBeta(t *testing.T) {
	p := nuovaProva(t, "beta")
	p.s.pubblica(t, p.k, "beta", "1.3.0-beta.1")
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "1.3.0-beta.1" {
		t.Fatalf("%+v %v", es, err)
	}
	if x, _ := p.c.Pronto(); x.Canale != "beta" {
		t.Fatalf("%+v", x)
	}
	if p.s.quante("/stabile/") != 0 {
		t.Fatal("letto il canale stabile")
	}
}

func TestFirmaDellIndiceSbagliata(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	altra := nuovaChiave(t)
	dati, _ := indice(t, altra, "stabile", "1.3.0", p.pacchetto(t, "stabile", "1.3.0"))
	p.s.metti("/stabile/indice.json.minisig", altra.firma(t, dati, "gestrip-indice stabile 1.3.0"))
	p.s.metti("/stabile/indice.json", dati)
	_, err := p.c.Controlla(bg)
	erroreCon(t, err, "chiave che il programma non conosce")
	if p.s.quante("/stabile/gestrip-") != 0 {
		t.Fatal("pacchetto chiesto con un indice non firmato")
	}
	// Indice cambiato dopo la firma.
	dati2, firma2 := indice(t, p.k, "stabile", "1.3.0", p.pacchetto(t, "stabile", "1.3.0"))
	p.s.metti("/stabile/indice.json", bytes.Replace(dati2, []byte("1.3.0"), []byte("1.4.0"), 1))
	p.s.metti("/stabile/indice.json.minisig", firma2)
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "firma non valida: indice.json")
	// Commento fidato che non è quello dell'indice (per esempio la firma di un manifest).
	p.s.metti("/stabile/indice.json", dati2)
	p.s.metti("/stabile/indice.json.minisig", p.k.firma(t, dati2, "gestrip 1.3.0 stabile"))
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "commento fidato")
	if _, ok := p.c.Pronto(); ok {
		t.Fatal("pronto")
	}
}

// pacchetto è il tar già pubblicato sul server per canale e versione.
func (p *prova) pacchetto(t *testing.T, canale, ver string) []byte {
	t.Helper()
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	return p.s.file["/"+canale+"/gestrip-"+ver+".tar"]
}

func TestFirmaDelPacchettoSbagliata(t *testing.T) {
	p := nuovaProva(t, "stabile")
	altra := nuovaChiave(t)
	tarb := pacchettoTar(t, altra, "1.3.0") // manifest firmato da un'altra chiave, indice buono
	dati, firma := indice(t, p.k, "stabile", "1.3.0", tarb)
	p.s.metti("/stabile/indice.json", dati)
	p.s.metti("/stabile/indice.json.minisig", firma)
	p.s.metti("/stabile/gestrip-1.3.0.tar", tarb)
	_, err := p.c.Controlla(bg)
	erroreCon(t, err, "chiave che il programma non conosce")
	p.vociSono(t, NomeScaricamento) // niente estrazione, niente tar, niente .parziale
	if _, ok := p.c.Pronto(); ok || len(p.annunci) != 0 {
		t.Fatal("pronto o annunciato")
	}
}

func TestCanaleDellIndiceDiversoDalPercorso(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
	dati, firma := indice(t, p.k, "beta", "1.3.0", tarb) // firmato per beta, servito sotto stabile
	p.s.metti("/stabile/indice.json", dati)
	p.s.metti("/stabile/indice.json.minisig", firma)
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "canale «beta»")
	if p.s.quante("/stabile/gestrip-") != 0 {
		t.Fatal("pacchetto chiesto")
	}
}

func TestMacchinaStabileEPacchettoBeta(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := pacchettoTar(t, p.k, "1.3.0-beta.1")
	dati, firma := indice(t, p.k, "stabile", "1.3.0-beta.1", tarb)
	p.s.metti("/stabile/indice.json", dati)
	p.s.metti("/stabile/indice.json.minisig", firma)
	p.s.metti("/stabile/gestrip-1.3.0-beta.1.tar", tarb)
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "beta")
	if p.s.quante("/stabile/gestrip-") != 0 {
		t.Fatal("pacchetto chiesto")
	}
}

// Versioni non più nuove del programma o del massimo installato: niente download, niente errore.
func TestVersioneVecchiaOUguale(t *testing.T) {
	for _, c := range []struct{ nome, programma, massimo, pubblicata string }{
		{"uguale al programma", "1.3.0", "", "1.3.0"},
		{"più vecchia del programma", "1.4.0", "", "1.3.0"},
		{"uguale al massimo", "1.2.0", "1.3.0", "1.3.0"},
		{"sotto il massimo", "1.2.0", "1.5.0", "1.3.0"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t, "stabile")
			p.c.Programma, p.massimo = c.programma, c.massimo
			p.s.pubblica(t, p.k, "stabile", c.pubblicata)
			es, err := p.c.Controlla(bg)
			if err != nil || es.Pronta != "" {
				t.Fatalf("%+v %v", es, err)
			}
			if p.s.quante("/stabile/gestrip-") != 0 {
				t.Fatal("pacchetto chiesto")
			}
			if _, ok := p.c.Pronto(); ok {
				t.Fatal("pronto")
			}
		})
	}
}

func TestIndiceOltreIlTetto(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.s.metti("/stabile/indice.json", bytes.Repeat([]byte(" "), LimiteIndice+1))
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "più grande")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.s.metti("/stabile/indice.json.minisig", bytes.Repeat([]byte("a"), LimiteFirmaIndice+1))
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "più grande")
}

func TestPacchettoOltreIlTetto(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	dati := []byte(`{"formato":1,"canale":"stabile","versione":"1.3.0","pacchetto":"gestrip-1.3.0.tar","dimensione":` +
		"2147483649" + `,"sha256":"` + strings.Repeat("a", 64) + `"}`)
	p.s.metti("/stabile/indice.json", dati)
	p.s.metti("/stabile/indice.json.minisig", p.k.firma(t, dati, "gestrip-indice stabile 1.3.0"))
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "dimensione")
	if p.s.quante("/stabile/gestrip-") != 0 {
		t.Fatal("pacchetto chiesto")
	}
	// Il server manda più byte di quelli dell'indice: si ferma e non resta niente.
	tarb := p.pacchetto(t, "stabile", "1.3.0")
	dati, firma := indice(t, p.k, "stabile", "1.3.0", tarb[:len(tarb)-512])
	p.s.metti("/stabile/indice.json", dati)
	p.s.metti("/stabile/indice.json.minisig", firma)
	_, err := p.c.Controlla(bg)
	if !errors.Is(err, modelli.ErrTroppoLungo) && !errors.Is(err, modelli.ErrRisposta) {
		t.Fatalf("%v", err)
	}
	p.vociSono(t, NomeScaricamento)
}

func TestDiscoPieno(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
	// Serve il pacchetto due volte (download ed estrazione) più il margine della 212.
	p.libero = 2*uint64(len(tarb)) + MargineSpazio - 1
	_, err := p.c.Controlla(bg)
	if !errors.Is(err, modelli.ErrSpazio) {
		t.Fatalf("%v", err)
	}
	if p.s.quante("/stabile/gestrip-") != 0 {
		t.Fatal("scaricato senza spazio")
	}
	p.vociSono(t, NomeScaricamento)
	p.libero = 2*uint64(len(tarb)) + MargineSpazio
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "1.3.0" {
		t.Fatalf("%+v %v", es, err)
	}
}

// Un download interrotto lascia il .parziale e il controllo dopo riprende con Range da lì.
func TestDownloadInterrottoERipreso(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.c.nuovoScaricatore = func() *modelli.Scaricatore {
		sc := modelli.Nuovo()
		sc.Tentativi, sc.Attesa = 1, 0
		return sc
	}
	taglio := 1500
	var tagliare atomic.Bool
	tagliare.Store(true)
	p.s.aggancio = func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasSuffix(r.URL.Path, ".tar") || !tagliare.Load() {
			return false
		}
		if r.Header.Get("Range") != "" { // il server poi resta giù: il primo controllo si arrende
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(tarb)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(tarb[:taglio])
		w.(http.Flusher).Flush()
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = conn.Close()
		}
		return true
	}
	_, err := p.c.Controlla(bg)
	var interrotto *modelli.Interrotto
	if !errors.As(err, &interrotto) {
		t.Fatalf("%v", err)
	}
	p.vociSono(t, NomeScaricamento, NomeScaricamento+"/gestrip-1.3.0.tar.parziale")
	tagliare.Store(false)
	es, err := p.c.Controlla(bg)
	if err != nil || es.Pronta != "1.3.0" {
		t.Fatalf("%+v %v", es, err)
	}
	p.s.mu.Lock()
	r := p.s.ranges[len(p.s.ranges)-1]
	p.s.mu.Unlock()
	if r != "bytes=1500-" {
		t.Fatalf("ripresa con %q", r)
	}
	p.vociSono(t, "1.3.0", NomeScaricamento)
}

func TestImprontaSbagliata(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
	altro := bytes.Clone(tarb)
	altro[600] ^= 1
	p.s.metti("/stabile/gestrip-1.3.0.tar", altro)
	_, err := p.c.Controlla(bg)
	if !errors.Is(err, modelli.ErrImpronta) {
		t.Fatalf("%v", err)
	}
	p.vociSono(t, NomeScaricamento)
}

// Nessun rinvio si segue, né per l'indice né per il pacchetto (anche verso lo stesso server in https).
func TestRinvio(t *testing.T) {
	for _, quale := range []string{"/stabile/indice.json", "/stabile/gestrip-1.3.0.tar"} {
		t.Run(quale, func(t *testing.T) {
			p := nuovaProva(t, "stabile")
			p.s.pubblica(t, p.k, "stabile", "1.3.0")
			p.s.aggancio = func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path == quale {
					http.Redirect(w, r, p.s.URL+"/altrove"+quale, http.StatusFound)
					return true
				}
				return false
			}
			_, err := p.c.Controlla(bg)
			erroreCon(t, err, "rinvi")
			if p.s.quante("/altrove") != 0 {
				t.Fatal("rinvio seguito")
			}
			if strings.HasSuffix(quale, ".tar") {
				p.vociSono(t, NomeScaricamento)
			} else {
				p.vociSono(t)
			}
		})
	}
}

// Indirizzo vuoto: controllo spento, nessuna richiesta, nemmeno una cartella creata.
func TestIndirizzoVuoto(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.c.Indirizzo = ""
	es, err := p.c.Controlla(bg)
	if err != nil || !es.Spento {
		t.Fatalf("%+v %v", es, err)
	}
	if p.s.quante("/") != 0 {
		t.Fatal("richieste fatte")
	}
	if _, err := os.Lstat(p.c.Cartella); !os.IsNotExist(err) {
		t.Fatalf("cartella creata: %v", err)
	}
}

func TestHttpRifiutato(t *testing.T) {
	var chiamate atomic.Int32
	chiaro := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { chiamate.Add(1) }))
	defer chiaro.Close()
	p := nuovaProva(t, "stabile")
	p.c.Indirizzo = chiaro.URL
	p.c.Client = chiaro.Client()
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "https")
	if chiamate.Load() != 0 {
		t.Fatal("richiesta in chiaro")
	}
}

// Pulizia: una versione più nuova pronta toglie quella di prima; un'altra versione rimasta o una temporanea si tolgono.
func TestPuliziaDelleVersioniVecchie(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(p.c.Cartella, ".estrazione-1.2.9-123"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.c.Cartella, NomeScaricamento, "gestrip-1.2.9.tar.parziale"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.s.pubblica(t, p.k, "stabile", "1.4.0")
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "1.4.0" {
		t.Fatalf("%+v %v", es, err)
	}
	p.vociSono(t, "1.4.0", NomeScaricamento)
	if len(p.annunci) != 2 || p.annunci[1].Versione != "1.4.0" {
		t.Fatalf("annunci %v", p.annunci)
	}
	// Installata la 1.4.0 (il massimo sale), il controllo dopo toglie la cartella e il banner.
	p.massimo = "1.4.0"
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	p.vociSono(t, NomeScaricamento)
	if _, ok := p.c.Pronto(); ok {
		t.Fatal("ancora pronto")
	}
}

// All'avvio (Riprendi) la versione già scaricata si riverifica: buona torna pronta e si annuncia (l'annuncio vero
// guarda l'audit), cambiata si toglie; le altre voci si tolgono.
func TestRiprendi(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	nuovo := Nuovo(p.c.Indirizzo, "stabile", "1.2.0", p.c.Cartella)
	nuovo.Massimo, nuovo.FirmaIndice, nuovo.Verifica, nuovo.Annuncia = p.c.Massimo, p.c.FirmaIndice, p.c.Verifica, p.c.Annuncia
	if err := os.Mkdir(filepath.Join(p.c.Cartella, "1.2.5"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := nuovo.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if x, ok := nuovo.Pronto(); !ok || x.Versione != "1.3.0" {
		t.Fatalf("%+v %v", x, ok)
	}
	p.vociSono(t, "1.3.0", NomeScaricamento)
	// Un file cambiato nella cartella: al prossimo avvio si toglie.
	if err := os.WriteFile(filepath.Join(p.c.Cartella, "1.3.0", "share", "leggimi.txt"), []byte("cambiato"), 0o600); err != nil {
		t.Fatal(err)
	}
	altro := Nuovo(p.c.Indirizzo, "stabile", "1.2.0", p.c.Cartella)
	altro.Massimo, altro.FirmaIndice, altro.Verifica, altro.Annuncia = p.c.Massimo, p.c.FirmaIndice, p.c.Verifica, p.c.Annuncia
	if err := altro.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := altro.Pronto(); ok {
		t.Fatal("pronto con un file cambiato")
	}
	p.vociSono(t, NomeScaricamento)
	// Macchina passata a stabile con una beta scaricata: si toglie.
	pb := nuovaProva(t, "beta")
	pb.s.pubblica(t, pb.k, "beta", "1.3.0-beta.1")
	if _, err := pb.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	st := Nuovo(pb.c.Indirizzo, "stabile", "1.2.0", pb.c.Cartella)
	st.Massimo, st.FirmaIndice, st.Verifica, st.Annuncia = pb.c.Massimo, pb.c.FirmaIndice, pb.c.Verifica, pb.c.Annuncia
	if err := st.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Pronto(); ok {
		t.Fatal("beta pronta su una macchina stabile")
	}
	pb.vociSono(t, NomeScaricamento)
}

// La cartella degli aggiornamenti deve essere dell'utente e non scrivibile da altri.
func TestCartellaNonSicura(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if err := os.MkdirAll(p.c.Cartella, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p.c.Cartella, 0o777); err != nil {
		t.Fatal(err)
	}
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "scrivibile")
	if p.s.quante("/") != 0 {
		t.Fatal("richieste con la cartella non sicura")
	}
}

// Senza chiavi fidate nel programma (fino alla D-201) il controllo non chiede niente al server.
func TestSenzaChiaviNessunaRichiesta(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.c.CiSonoChiavi = func() bool { return false }
	es, err := p.c.Controlla(bg)
	if err != nil || !es.Spento {
		t.Fatalf("%+v %v", es, err)
	}
	if p.s.quante("/") != 0 {
		t.Fatal("richieste senza chiavi")
	}
	// Il controllore di produzione guarda le chiavi vere, che oggi sono vuote.
	if Nuovo("https://x.invalid", "stabile", "1.2.0", t.TempDir()).CiSonoChiavi() {
		t.Fatal("chiavi del programma non vuote: aggiornare il test con la D-201")
	}
}

// Con la cartella dei download sotto lucchetto (gestrip aggiorna sta installando da lì) il controllo salta il giro
// senza richieste e senza toccare niente.
func TestCartellaOccupata(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	p.s.pubblica(t, p.k, "stabile", "1.4.0")
	richieste := p.s.quante("/")
	l, err := BloccaCartella(p.c.Cartella)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.c.Controlla(bg)
	if !errors.Is(err, ErrOccupata) {
		t.Fatalf("%v", err)
	}
	if p.s.quante("/") != richieste {
		t.Fatal("richieste con la cartella occupata")
	}
	p.vociSono(t, "1.3.0", NomeScaricamento)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "1.4.0" {
		t.Fatalf("%+v %v", es, err)
	}
}

// L'indice indica una versione più vecchia di quella pronta (versione ritirata): la pronta si toglie, il banner sparisce
// e c'è un annuncio di ritiro; con la stessa versione non cambia niente.
func TestVersioneRitirata(t *testing.T) {
	p := nuovaProva(t, "stabile")
	var ritiri []Pronto
	p.c.AnnunciaRitiro = func(_ context.Context, x Pronto) error { ritiri = append(ritiri, x); return nil }
	p.c.Programma = "1.3.0" // l'indice tornerà alla 1.3.0, che è quella del programma: niente da scaricare
	p.s.pubblica(t, p.k, "stabile", "1.4.0")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.c.Pronto(); !ok || len(ritiri) != 0 {
		t.Fatalf("stessa versione: ritiri %v", ritiri)
	}
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "" {
		t.Fatalf("%+v %v", es, err)
	}
	if _, ok := p.c.Pronto(); ok {
		t.Fatal("ancora pronta")
	}
	if len(ritiri) != 1 || ritiri[0].Versione != "1.4.0" {
		t.Fatalf("ritiri %v", ritiri)
	}
	p.vociSono(t, NomeScaricamento)
	if p.s.quante("/stabile/gestrip-1.3.0") != 0 {
		t.Fatal("scaricata la più vecchia")
	}
	// Con un programma più vecchio la versione dell'indice, ancora più nuova del programma, diventa la pronta.
	q := nuovaProva(t, "stabile")
	q.s.pubblica(t, q.k, "stabile", "1.4.0")
	if _, err := q.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	q.s.pubblica(t, q.k, "stabile", "1.3.0")
	if es, err := q.c.Controlla(bg); err != nil || es.Pronta != "1.3.0" {
		t.Fatalf("%+v %v", es, err)
	}
	q.vociSono(t, "1.3.0", NomeScaricamento)
}

// Riprendi: una voce con il nome di una versione che è un collegamento non vale e si toglie (il collegamento, non quello
// a cui punta).
func TestRiprendiCollegamento(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	altrove := filepath.Join(t.TempDir(), "altrove")
	if err := os.Rename(filepath.Join(p.c.Cartella, "1.3.0"), altrove); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(altrove, filepath.Join(p.c.Cartella, "1.3.0")); err != nil {
		t.Fatal(err)
	}
	n := Nuovo(p.c.Indirizzo, "stabile", "1.2.0", p.c.Cartella)
	n.Massimo, n.FirmaIndice, n.Verifica = p.c.Massimo, p.c.FirmaIndice, p.c.Verifica
	if err := n.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.Pronto(); ok {
		t.Fatal("pronta attraverso un collegamento")
	}
	p.vociSono(t, NomeScaricamento)
	if _, err := os.Stat(filepath.Join(altrove, "bin", "gestrip")); err != nil {
		t.Fatalf("toccato quello a cui punta: %v", err)
	}
}

// Riprendi: una cartella con il nome di una versione ma dentro il pacchetto firmato e valido di un'altra non vale, si
// toglie e non torna pronta (come in scarica, il manifest firmato deve dire la versione attesa).
func TestRiprendiVersioneDiversaDalNome(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(p.c.Cartella, "1.3.0"), filepath.Join(p.c.Cartella, "1.4.0")); err != nil {
		t.Fatal(err)
	}
	n := Nuovo(p.c.Indirizzo, "stabile", "1.2.0", p.c.Cartella)
	n.Massimo, n.FirmaIndice, n.Verifica = p.c.Massimo, p.c.FirmaIndice, p.c.Verifica
	if err := n.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if x, ok := n.Pronto(); ok {
		t.Fatalf("pronta %+v con dentro il pacchetto 1.3.0", x)
	}
	p.vociSono(t, NomeScaricamento)
}

// indiceCon pubblica la 1.3.0 e poi un indice firmato con i campi cambiati (nil: il campo si toglie) e il commento dato
// ("" quello giusto).
func (p *prova) indiceCon(t *testing.T, cambi map[string]any, commento string) {
	t.Helper()
	tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
	campi := map[string]any{"formato": 1, "canale": "stabile", "versione": "1.3.0", "pacchetto": "gestrip-1.3.0.tar",
		"dimensione": len(tarb), "sha256": impronta(tarb)}
	for k, v := range cambi {
		if v == nil {
			delete(campi, k)
		} else {
			campi[k] = v
		}
	}
	dati, err := json.Marshal(campi)
	if err != nil {
		t.Fatal(err)
	}
	if commento == "" {
		commento = "gestrip-indice stabile 1.3.0"
	}
	p.s.metti("/stabile/indice.json", dati)
	p.s.metti("/stabile/indice.json.minisig", p.k.firma(t, dati, commento))
}

// Indici firmati con la chiave giusta ma non validi: rifiuto (chiude il giorno), nessun pacchetto chiesto.
func TestIndiceFirmatoMaNonValido(t *testing.T) {
	for _, c := range []struct {
		nome     string
		cambi    map[string]any
		commento string
		dice     string
	}{
		{"commento con un'altra versione", nil, "gestrip-indice stabile 1.4.0", "commento fidato"},
		{"commento con un altro canale", nil, "gestrip-indice beta 1.3.0", "commento fidato"},
		{"pacchetto che risale", map[string]any{"pacchetto": "../gestrip-1.3.0.tar"}, "", "si deve chiamare"},
		{"pacchetto con un altro nome", map[string]any{"pacchetto": "altro.tar"}, "", "si deve chiamare"},
		{"formato futuro", map[string]any{"formato": 2}, "", "formato 2 sconosciuto"},
		{"campo sconosciuto", map[string]any{"nuovo": 1}, "", "formato atteso"},
		{"campo mancante", map[string]any{"sha256": nil}, "", "manca un campo"},
		{"sha256 maiuscola", map[string]any{"sha256": strings.Repeat("A", 64)}, "", "sha256 non valida"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t, "stabile")
			if c.nome == "sha256 maiuscola" {
				tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
				c.cambi["sha256"] = strings.ToUpper(impronta(tarb))
			}
			p.indiceCon(t, c.cambi, c.commento)
			_, err := p.c.Controlla(bg)
			erroreCon(t, err, c.dice)
			if !errors.Is(err, ErrRifiutato) || !controlloChiuso(err) {
				t.Fatalf("non è un rifiuto: %v", err)
			}
			if p.s.quante("/stabile/gestrip-") != 0 || p.s.quante("/gestrip-") != 0 {
				t.Fatal("pacchetto chiesto")
			}
			if _, ok := p.c.Pronto(); ok {
				t.Fatal("pronto")
			}
		})
	}
}

// Un indice oltre il tetto senza Content-Length (a pezzi) si ferma al tetto.
func TestIndiceOltreIlTettoSenzaLunghezza(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.s.aggancio = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/stabile/indice.json" {
			return false
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		_, _ = w.Write(bytes.Repeat([]byte(" "), LimiteIndice+1))
		return true
	}
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "più grande")
}

// Solo un 200 vale: un'altra risposta 2xx con l'indice giusto si rifiuta.
func TestIndiceConRispostaNon200(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.s.mu.Lock()
	dati := p.s.file["/stabile/indice.json"]
	p.s.mu.Unlock()
	p.s.aggancio = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/stabile/indice.json" {
			return false
		}
		w.WriteHeader(http.StatusNonAuthoritativeInfo)
		_, _ = w.Write(dati)
		return true
	}
	erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "risponde 203")
	if p.s.quante("/stabile/gestrip-") != 0 {
		t.Fatal("pacchetto chiesto")
	}
}

// Il pacchetto scaricato dichiara nel manifest firmato una versione diversa dall'indice: rifiutato, non resta niente.
func TestManifestDiversoDallIndice(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := pacchettoTar(t, p.k, "1.4.0")
	dati, firma := indice(t, p.k, "stabile", "1.3.0", tarb)
	p.s.metti("/stabile/indice.json", dati)
	p.s.metti("/stabile/indice.json.minisig", firma)
	p.s.metti("/stabile/gestrip-1.3.0.tar", tarb)
	_, err := p.c.Controlla(bg)
	erroreCon(t, err, "il manifest firmato 1.4.0")
	if _, ok := p.c.Pronto(); ok {
		t.Fatal("pronto")
	}
	p.vociSono(t, NomeScaricamento)
}

// Lo spazio si ricontrolla prima di estrarre: scaricato il tar, se non c'è posto per estrarlo non si estrae e il tar
// si toglie.
func TestSpazioPerEstrarre(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
	finale := filepath.Join(p.c.Cartella, NomeScaricamento, "gestrip-1.3.0.tar")
	p.c.SpazioLibero = func(string) (uint64, error) {
		if _, err := os.Lstat(finale); err == nil {
			return uint64(len(tarb)) + MargineSpazio - 1, nil
		}
		return 1 << 40, nil
	}
	_, err := p.c.Controlla(bg)
	if !errors.Is(err, modelli.ErrSpazio) {
		t.Fatalf("%v", err)
	}
	if _, ok := p.c.Pronto(); ok {
		t.Fatal("pronto")
	}
	p.vociSono(t, NomeScaricamento)
}

// Un canale della macchina che non è stabile o beta non si usa nel percorso: nessuna richiesta.
func TestCanaleDellaMacchinaNonValido(t *testing.T) {
	for _, canale := range []string{"", "../stabile", "Stabile", "nightly"} {
		p := nuovaProva(t, canale)
		p.s.pubblica(t, p.k, "stabile", "1.3.0")
		erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), "canale della macchina")
		if p.s.quante("/") != 0 {
			t.Fatalf("%q: richieste fatte", canale)
		}
	}
}

// La cartella dei download: scrivibile dal gruppo, di un altro utente o un collegamento si rifiuta senza richieste.
func TestCartellaDeiDownloadNonSicura(t *testing.T) {
	for _, c := range []struct {
		nome  string
		rompi func(t *testing.T, cart string)
		dice  string
	}{
		{"scrivibile dal gruppo", func(t *testing.T, cart string) {
			if err := os.Mkdir(cart, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(cart, 0o770); err != nil {
				t.Fatal(err)
			}
		}, "scrivibile"},
		{"di un altro utente", func(t *testing.T, cart string) {
			vecchio := uidDelProcesso
			uidDelProcesso = func() int { return os.Geteuid() + 1 }
			t.Cleanup(func() { uidDelProcesso = vecchio })
		}, "dell'utente"},
		{"collegamento", func(t *testing.T, cart string) {
			vera := filepath.Join(t.TempDir(), "vera")
			if err := os.Mkdir(vera, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(vera, cart); err != nil {
				t.Fatal(err)
			}
		}, "non è una cartella"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t, "stabile")
			p.s.pubblica(t, p.k, "stabile", "1.3.0")
			c.rompi(t, p.c.Cartella)
			erroreCon(t, func() error { _, err := p.c.Controlla(bg); return err }(), c.dice)
			if p.s.quante("/") != 0 {
				t.Fatal("richieste fatte")
			}
		})
	}
}

// L'annuncio si scrive una volta per versione nel processo: Riprendi dopo un controllo non lo ripete.
func TestAnnuncioUnaVoltaNelProcesso(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	if err := p.c.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if x, ok := p.c.Pronto(); !ok || x.Versione != "1.3.0" || len(p.annunci) != 1 {
		t.Fatalf("%+v %v, annunci %v", x, ok, p.annunci)
	}
}

// Slice 242 (voce 46): l'annuncio non riuscito si ritenta al controllo dopo, anche se la versione è già pronta, finché
// riesce; il banner c'è lo stesso e il pacchetto non si riscarica.
func TestAnnuncioNonRiuscitoSiRitenta(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	chiamate := 0
	p.c.Annuncia = func(_ context.Context, x Pronto) error {
		chiamate++
		if chiamate == 1 {
			return errors.New("audit non scritto")
		}
		p.annunci = append(p.annunci, x)
		return nil
	}
	for i, attese := range []struct{ chiamate, annunci int }{{1, 0}, {2, 1}, {2, 1}} {
		if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "1.3.0" {
			t.Fatalf("controllo %d: %+v %v", i+1, es, err)
		}
		if x, ok := p.c.Pronto(); !ok || x != (Pronto{Versione: "1.3.0", Canale: "stabile"}) {
			t.Fatalf("controllo %d: pronto %+v %v", i+1, x, ok)
		}
		if chiamate != attese.chiamate || len(p.annunci) != attese.annunci {
			t.Fatalf("controllo %d: %d chiamate e annunci %v, attesi %+v", i+1, chiamate, p.annunci, attese)
		}
	}
	if p.annunci[0] != (Pronto{Versione: "1.3.0", Canale: "stabile"}) {
		t.Fatalf("annunci %v", p.annunci)
	}
	if n := p.s.quante("/stabile/gestrip-"); n != 1 {
		t.Fatalf("pacchetto chiesto %d volte", n)
	}
}

// Slice 242 (voce 46), con l'audit vero: la prima scrittura la rifiuta il database, il controllo dopo scrive la riga, e
// resta una sola anche dopo altri controlli e un riavvio.
func TestAnnuncioNellAuditSiRitenta(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	d, o := databaseDiProva(t)
	vera := AnnunciaNellAudit(d, audit.Nuovo(d, o))
	var errAnnuncio error
	p.c.Annuncia = func(ctx context.Context, x Pronto) error { errAnnuncio = vera(ctx, x); return errAnnuncio }
	esegui := func(q string) {
		t.Helper()
		if _, err := d.Scrittura.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	controlla := func(c *Controllore, righe int) {
		t.Helper()
		if es, err := c.Controlla(bg); err != nil || es.Pronta != "1.3.0" {
			t.Fatalf("%+v %v", es, err)
		}
		if n := righeAudit(t, d, AzioneAudit, "1.3.0"); n != righe {
			t.Fatalf("%d righe %s, attese %d", n, AzioneAudit, righe)
		}
	}
	esegui(`CREATE TRIGGER prova_rifiuta BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'rifiutato per prova'); END`)
	controlla(p.c, 0)
	erroreCon(t, errAnnuncio, "rifiutato per prova")
	esegui(`DROP TRIGGER prova_rifiuta`)
	controlla(p.c, 1)
	controlla(p.c, 1)
	c := p.riavviato()
	if err := c.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if x, ok := c.Pronto(); !ok || x.Versione != "1.3.0" {
		t.Fatalf("dopo il riavvio: %+v %v", x, ok)
	}
	controlla(c, 1)
}

// interrompi fa un controllo che lascia il .parziale della 1.3.0 (il server taglia la connessione a metà, poi risponde
// 503 alla ripresa) e lascia allaRipresa a rispondere alle riprese dei controlli dopo.
func (p *prova) interrompi(t *testing.T, tarb []byte, allaRipresa http.HandlerFunc) {
	t.Helper()
	p.c.nuovoScaricatore = func() *modelli.Scaricatore {
		sc := modelli.Nuovo()
		sc.Tentativi, sc.Attesa = 1, 0
		return sc
	}
	var dopo atomic.Bool
	p.s.aggancio = func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasSuffix(r.URL.Path, ".tar") {
			return false
		}
		if r.Header.Get("Range") != "" && !dopo.Load() { // il primo controllo si arrende con il server giù
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		if r.Header.Get("Range") != "" {
			allaRipresa(w, r)
			return true
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(tarb)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(tarb[:1500])
		w.(http.Flusher).Flush()
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = conn.Close()
		}
		return true
	}
	_, err := p.c.Controlla(bg)
	var interrotto *modelli.Interrotto
	if !errors.As(err, &interrotto) {
		t.Fatalf("%v", err)
	}
	p.vociSono(t, NomeScaricamento, NomeScaricamento+"/gestrip-1.3.0.tar.parziale")
	dopo.Store(true)
}

// Un .parziale di un download interrotto, poi rifiutato alla ripresa (il server riprende dal punto sbagliato): non si
// riprende più e si toglie.
func TestParzialeRifiutatoAllaRipresa(t *testing.T) {
	p := nuovaProva(t, "stabile")
	tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
	p.interrompi(t, tarb, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Range", "bytes 0-"+strconv.Itoa(len(tarb)-1)+"/"+strconv.Itoa(len(tarb)))
		w.Header().Set("Content-Length", strconv.Itoa(len(tarb)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(tarb)
	})
	_, err := p.c.Controlla(bg)
	var interrotto *modelli.Interrotto
	if !errors.Is(err, modelli.ErrRisposta) || errors.As(err, &interrotto) {
		t.Fatalf("%v", err)
	}
	p.vociSono(t, NomeScaricamento)
}

// Slice 242 (voce 47): un rinvio alla ripresa di un download interrotto è un rifiuto, non un'altra interruzione: non si
// segue e il .parziale si toglie.
func TestRinvioAllaRipresa(t *testing.T) {
	for _, stato := range []int{http.StatusFound, http.StatusTemporaryRedirect} {
		t.Run(strconv.Itoa(stato), func(t *testing.T) {
			p := nuovaProva(t, "stabile")
			tarb := p.s.pubblica(t, p.k, "stabile", "1.3.0")
			var rinviate atomic.Int32 // solo richieste con Range
			p.interrompi(t, tarb, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") == "bytes=1500-" {
					rinviate.Add(1)
				}
				http.Redirect(w, r, p.s.URL+"/altrove"+r.URL.Path, stato)
			})
			_, err := p.c.Controlla(bg)
			var interrotto *modelli.Interrotto
			if !errors.Is(err, modelli.ErrRinvio) || errors.As(err, &interrotto) {
				t.Fatalf("%v", err)
			}
			if n := rinviate.Load(); n != 1 {
				t.Fatalf("%d riprese rinviate, attesa 1", n)
			}
			if p.s.quante("/altrove") != 0 {
				t.Fatal("rinvio seguito")
			}
			p.vociSono(t, NomeScaricamento)
		})
	}
}

// Slice 216b (revisione): il lavoro ricorda anche la versione pronta trovata dall'ultimo controllo.
func TestUltimoControlloConVersionePronta(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	quando := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	giri := 0
	p.c.Lavoro(bg, func(context.Context, time.Duration) bool { giri++; return giri == 1 }, clock.NuovoFinto(quando), 7*time.Hour)
	if u, ok := p.c.Ultimo(); !ok || u.Esito != ControlloFatto || u.Pronta != "1.3.0" || !u.Quando.Equal(quando) {
		t.Fatalf("%+v %v", u, ok)
	}
}
