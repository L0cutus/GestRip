package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// Slice 221 (D-218): le porte di default di serve stanno fuori dall'intervallo effimero di default di Linux, così
// una connessione in uscita non se le prende mentre serve è fermo (riavvio, scambio della 211b).
func TestPorteDiServeDiDefaultFuoriDalleEffimere(t *testing.T) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	o := opzioniDiServe(fs)
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if o.Interna != "127.0.0.1:27101" || o.Pubblica != "127.0.0.1:27102" {
		t.Errorf("facce di default %s e %s, attese 127.0.0.1:27101 e 127.0.0.1:27102", o.Interna, o.Pubblica)
	}
	e := apparecchio.IntervalloEffimeroDiDefault
	for _, ind := range []string{o.Interna, o.Pubblica} {
		_, p, _ := net.SplitHostPort(ind)
		porta, err := net.LookupPort("tcp", p)
		if err != nil || porta >= e.Primo && porta <= e.Ultimo {
			t.Errorf("faccia di default %s dentro le effimere di default %d-%d (%v)", ind, e.Primo, e.Ultimo, err)
		}
	}
	if err := controllaPorteDelleFacce(o.Interna, o.Pubblica, e, nil); err != nil {
		t.Errorf("default rifiutati: %v", err)
	}
}

// Il controllo delle due facce, estremi compresi; la porta 0 (i test) passa sempre.
func TestControllaPorteDelleFacce(t *testing.T) {
	def := apparecchio.IntervalloEffimeroDiDefault
	casi := []struct {
		interna, pubblica string
		e                 apparecchio.Intervallo
		errore            string // vuoto: accettate
	}{
		{"127.0.0.1:27101", "127.0.0.1:27102", def, ""},
		{"127.0.0.1:0", "127.0.0.1:0", def, ""},
		{"127.0.0.1:32767", "127.0.0.1:61000", def, ""},
		{"0.0.0.0:32767", ":61000", def, ""},
		{"127.0.0.1:47101", "127.0.0.1:27102", def,
			"faccia interna (-interna 127.0.0.1:47101): la porta 47101 sta fra le porte effimere del sistema (32768-60999)"},
		{"127.0.0.1:27101", "127.0.0.1:47102", def,
			"faccia pubblica (-pubblica 127.0.0.1:47102): la porta 47102 sta fra le porte effimere del sistema (32768-60999)"},
		{"127.0.0.1:32768", "127.0.0.1:27102", def, "faccia interna (-interna 127.0.0.1:32768): la porta 32768 "},
		{"127.0.0.1:60999", "127.0.0.1:27102", def, "faccia interna (-interna 127.0.0.1:60999): la porta 60999 "},
		{"127.0.0.1:27101", "127.0.0.1:32768", def, "faccia pubblica (-pubblica 127.0.0.1:32768): la porta 32768 "},
		{"127.0.0.1:27101", "127.0.0.1:60999", def, "faccia pubblica (-pubblica 127.0.0.1:60999): la porta 60999 "},
		{"0.0.0.0:47101", ":27102", def, "faccia interna (-interna 0.0.0.0:47101): la porta 47101 "},
		{"127.0.0.1:27101", ":47102", def, "faccia pubblica (-pubblica :47102): la porta 47102 "},
		{"127.0.0.1:27101", "127.0.0.1:27102", apparecchio.Intervallo{Primo: 1024, Ultimo: 65535},
			"faccia interna (-interna 127.0.0.1:27101): la porta 27101 sta fra le porte effimere del sistema (1024-65535), " +
				"che il sistema dà alle connessioni in uscita: con questo intervallo non c'è nessuna porta possibile"},
		{"127.0.0.1:0", "127.0.0.1:0", apparecchio.Intervallo{Primo: 0, Ultimo: 65535}, ""},
		// Una porta vuota farebbe scegliere al sistema una porta a caso (effimera): rifiutata. Lo 0 scritto resta per i test.
		{"127.0.0.1:", "127.0.0.1:27102", def, "faccia interna (-interna 127.0.0.1:): manca la porta"},
		{"127.0.0.1:27101", ":", def, "faccia pubblica (-pubblica :): manca la porta"},
		// Un indirizzo che non si scompone lo rifiuta l'apertura, ma l'altra faccia si controlla lo stesso.
		{"senza-porta", "127.0.0.1:47102", def, "faccia pubblica (-pubblica 127.0.0.1:47102): la porta 47102 "},
		{"127.0.0.1:27101", "senza-porta", def, ""},
	}
	for _, c := range casi {
		err := controllaPorteDelleFacce(c.interna, c.pubblica, c.e, nil)
		switch {
		case c.errore == "" && err != nil:
			t.Errorf("%s %s con %v: rifiutate: %v", c.interna, c.pubblica, c.e, err)
		case c.errore != "" && (err == nil || !strings.HasPrefix(err.Error(), c.errore)):
			t.Errorf("%s %s con %v: errore %v, atteso che inizi con %q", c.interna, c.pubblica, c.e, err, c.errore)
		}
	}
	// Il messaggio dice gli spazi liberi, come quello dei sidecar della 203.
	err := controllaPorteDelleFacce("127.0.0.1:47101", "127.0.0.1:27102", def, nil)
	if err == nil || !strings.HasSuffix(err.Error(), "scegline una fra 1024 e 32767 o fra 61000 e 65535") {
		t.Errorf("spazi liberi: %v", err)
	}
}

// serve rifiuta all'avvio una faccia dentro l'intervallo effimero, prima di creare il database e di aprire le facce,
// anche con -ascolto-non-locale.
func TestServeRifiutaLeFacceDentroLeEffimere(t *testing.T) {
	def := apparecchio.IntervalloEffimeroDiDefault
	casi := []struct {
		nome              string
		interna, pubblica string
		nonLocale         bool
		errore            string
	}{
		{"interna", "127.0.0.1:47101", "127.0.0.1:27102", false,
			"faccia interna (-interna 127.0.0.1:47101): la porta 47101 sta fra le porte effimere del sistema (32768-60999)"},
		{"pubblica", "127.0.0.1:27101", "127.0.0.1:47102", false,
			"faccia pubblica (-pubblica 127.0.0.1:47102): la porta 47102 sta fra le porte effimere del sistema (32768-60999)"},
		{"interna non locale", "0.0.0.0:47101", ":27102", true, "faccia interna (-interna 0.0.0.0:47101): la porta 47101 "},
		{"pubblica non locale", "0.0.0.0:27101", ":47102", true, "faccia pubblica (-pubblica :47102): la porta 47102 "},
		// L'intervallo iniettato prende il posto di quello del sistema: qui anche i default sono effimeri.
		{"intervallo iniettato", "127.0.0.1:27101", "127.0.0.1:27102", false,
			"faccia interna (-interna 127.0.0.1:27101): la porta 27101 sta fra le porte effimere del sistema (20000-30000)"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			e := def
			if c.nome == "intervallo iniettato" {
				e = apparecchio.Intervallo{Primo: 20000, Ultimo: 30000}
			}
			db := filepath.Join(t.TempDir(), "g.db")
			aperte := 0
			o := opzioniServe{SenzaVolumeCifrato: true, AscoltoNonLocale: c.nonLocale, DB: db, Interna: c.interna,
				Pubblica: c.pubblica, effimere: &e, avvisi: io.Discard,
				ascolta: func(string, string) (net.Listener, error) { aperte++; return nil, errors.New("non doveva aprire") }}
			err := serve(context.Background(), o, nil)
			if err == nil || !strings.HasPrefix(err.Error(), c.errore) {
				t.Fatalf("errore %v, atteso che inizi con %q", err, c.errore)
			}
			if aperte != 0 {
				t.Errorf("%d facce aperte prima del rifiuto", aperte)
			}
			if _, err := os.Lstat(db); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("database creato prima del rifiuto: %v", err)
			}
		})
	}
}

// Le facce sulla porta di un sidecar del file dell'apparecchio: rifiutate, con il nome del sidecar.
func TestControllaPorteDelleFacceControISidecar(t *testing.T) {
	def := apparecchio.IntervalloEffimeroDiDefault
	sc := []sidecar.Comando{{Nome: "estrazione", Porta: 27301}, {Nome: "trascrizione", Porta: 27302}}
	casi := []struct{ interna, pubblica, errore string }{
		{"127.0.0.1:27101", "127.0.0.1:27102", ""},
		{"127.0.0.1:0", "127.0.0.1:0", ""},
		{"127.0.0.1:27301", "127.0.0.1:27102", "faccia interna (-interna 127.0.0.1:27301): la porta 27301 è quella del sidecar estrazione"},
		{"127.0.0.1:27101", "127.0.0.1:27302", "faccia pubblica (-pubblica 127.0.0.1:27302): la porta 27302 è quella del sidecar trascrizione"},
	}
	for _, c := range casi {
		err := controllaPorteDelleFacce(c.interna, c.pubblica, def, sc)
		if (c.errore == "") != (err == nil) || err != nil && !strings.HasPrefix(err.Error(), c.errore) {
			t.Errorf("%s %s: errore %v, atteso %q", c.interna, c.pubblica, err, c.errore)
		}
	}
}

// Il controllo delle porte viene prima di quello del volume cifrato: su un volume in chiaro l'errore è quello della
// porta, e il database non nasce.
func TestServeControllaLePortePrimaDelVolume(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "gestrip.db")
	def := apparecchio.IntervalloEffimeroDiDefault
	err := serve(context.Background(), opzioniServe{DB: db, radiceSistema: sistemaSintetico(t, dir, false),
		Interna: "127.0.0.1:47101", Pubblica: "127.0.0.1:27102", effimere: &def, avvisi: io.Discard,
		ascolta: func(string, string) (net.Listener, error) { return nil, errors.New("non doveva aprire") }}, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "faccia interna (-interna 127.0.0.1:47101): la porta 47101 ") ||
		strings.Contains(err.Error(), "volume") {
		t.Errorf("errore %v, atteso quello della porta", err)
	}
	if _, err := os.Lstat(db); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("database creato: %v", err)
	}
}

// Senza intervallo iniettato serve legge quello del sistema, sotto la radice di /proc (radiceSistema): con un
// ip_local_port_range finto 20000-30000 anche le porte di default sono effimere. Senza il file vale il ripiego.
func TestServeLeggeLeEffimereDelSistema(t *testing.T) {
	scrivi := func(t *testing.T, radice, testo string) {
		p := filepath.Join(radice, "proc/sys/net/ipv4/ip_local_port_range")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(testo), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	casi := []struct {
		nome, proc, interna, pubblica, errore string
	}{
		{"finto", "20000\t30000\n", "127.0.0.1:27101", "127.0.0.1:27102",
			"faccia interna (-interna 127.0.0.1:27101): la porta 27101 sta fra le porte effimere del sistema (20000-30000)"},
		{"finto pubblica", "27102\t27102\n", "127.0.0.1:27101", "127.0.0.1:27102",
			"faccia pubblica (-pubblica 127.0.0.1:27102): la porta 27102 sta fra le porte effimere del sistema (27102-27102)"},
		{"ripiego", "", "127.0.0.1:27101", "127.0.0.1:60999",
			"faccia pubblica (-pubblica 127.0.0.1:60999): la porta 60999 sta fra le porte effimere del sistema (32768-60999)"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			radice := t.TempDir()
			if c.proc != "" {
				scrivi(t, radice, c.proc)
			}
			err := serve(context.Background(), opzioniServe{SenzaVolumeCifrato: true, DB: filepath.Join(t.TempDir(), "g.db"),
				radiceSistema: radice, Interna: c.interna, Pubblica: c.pubblica, avvisi: io.Discard,
				ascolta: func(string, string) (net.Listener, error) { return nil, errors.New("non doveva aprire") }}, nil)
			if err == nil || !strings.HasPrefix(err.Error(), c.errore) {
				t.Errorf("errore %v, atteso che inizi con %q", err, c.errore)
			}
		})
	}
	// Con la radice vera si legge il /proc di questa macchina: una porta dentro il suo intervallo è rifiutata.
	vero := apparecchio.IntervalloEffimero()
	ind := fmt.Sprintf("127.0.0.1:%d", vero.Primo)
	err := serve(context.Background(), opzioniServe{SenzaVolumeCifrato: true, DB: filepath.Join(t.TempDir(), "g.db"),
		Interna: ind, Pubblica: "127.0.0.1:0", avvisi: io.Discard,
		ascolta: func(string, string) (net.Listener, error) { return nil, errors.New("non doveva aprire") }}, nil)
	atteso := fmt.Sprintf("faccia interna (-interna %s): la porta %d sta fra le porte effimere del sistema (%d-%d)",
		ind, vero.Primo, vero.Primo, vero.Ultimo)
	if err == nil || !strings.HasPrefix(err.Error(), atteso) {
		t.Errorf("con il /proc vero: %v, atteso %q", err, atteso)
	}
}
