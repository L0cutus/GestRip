package scambio

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"aead.dev/minisign"
	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

var giroCompleto = []string{"verifica", "copia", "versione", "ferma", "copiadb", "cambio", "scambia", "prova", "avvia", "stato", "salute",
	"binario", "massimo", "esito"}

// inventario: OPS-20
func TestGiroRiuscito(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	esito, err := p.a.esegui(context.Background())
	if err != nil || esito != aggiorna.EsitoRiuscito {
		t.Fatalf("esito %q %v", esito, err)
	}
	p.chiamateUguali(t, giroCompleto...)
	p.richiestaTolta(t)
	if v := p.corrente(t); v != "1.3.0" {
		t.Fatalf("current su %s", v)
	}
	s, _ := p.stato(t)
	u := s.UltimoScambio
	if s.Massimo != "1.3.0" || u.Esito != aggiorna.EsitoRiuscito || u.Id != idDiProva || u.Da != "1.0.0" || u.A != "1.3.0" ||
		!u.Quando.Equal(p.a.adesso()) {
		t.Fatalf("stato %+v", s)
	}
	// Il controllo della versione gira sul binario nuovo, con l'utente proprietario della cartella della richiesta.
	if !slices.Equal(p.versioneV, []string{binarioDi(p.a.radice, "1.3.0") + " 1.3.0"}) {
		t.Fatalf("controllo della versione: %v", p.versioneV)
	}
	if st, err := os.Stat(binarioDi(p.a.radice, "1.3.0")); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("binario nuovo: %v %v", st, err)
	}
	// Un secondo giro senza richiesta non fa niente.
	p.chiamate = nil
	if esito, err := p.a.esegui(context.Background()); esito != "" || err != nil || len(p.chiamate) != 0 {
		t.Fatalf("secondo giro: %q %v %v", esito, err, p.chiamate)
	}
}

// Un guasto a ogni passo: chiamate, current, servizio, releases ed esito attesi. Prima che current passi alla
// nuova, releases/1.3.0 creata dal giro si toglie (altrimenti MassimoInstallato la conterebbe per sempre).
func TestGuastoAOgniPasso(t *testing.T) {
	prima := []string{"verifica", "copia", "versione"}
	dopo := func(c ...string) []string { return append(slices.Clone(prima), c...) }
	casi := []struct {
		passo, messaggio string
		chiamate         []string
		corrente         string
		installata       bool
		esito            string
	}{
		{"verifica", "pacchetto rifiutato", []string{"verifica", "esito"}, "1.0.0", false, aggiorna.EsitoFallito},
		{"copia", "installazione non riuscita", []string{"verifica", "copia", "esito"}, "1.0.0", false, aggiorna.EsitoFallito},
		{"versione", "non dice la sua versione", []string{"verifica", "copia", "versione", "togli", "esito"}, "1.0.0", false,
			aggiorna.EsitoFallito},
		// Dopo la fermata e prima dello scambio: «fallito-prima» scritto PRIMA di riavviare la vecchia (la sua eccezione
		// di serve lo vuole, D-220/D-222).
		{"ferma", "fermata", dopo("ferma", "togli", "esito", "avvia"), "1.0.0", false, aggiorna.EsitoFallitoPrima},
		{"copiadb", "copia del database", dopo("ferma", "copiadb", "togli", "esito", "avvia"), "1.0.0", false,
			aggiorna.EsitoFallitoPrima},
		{"cambio", "inizio del cambio di versione non scritto", dopo("ferma", "copiadb", "cambio", "togli", "esito", "avvia"), "1.0.0", false,
			aggiorna.EsitoFallitoPrima},
		{"scambia", "scambio", dopo("ferma", "copiadb", "cambio", "scambia", "togli", "esito", "avvia"), "1.0.0", false,
			aggiorna.EsitoFallitoPrima},
		// La nuova che non risponde: il ritorno (TestRitorno*, ritorno_linux_test.go).
	}
	for _, c := range casi {
		t.Run(c.passo, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.errori[c.passo] = errFinto
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, c.esito, esito, err, c.messaggio)
			if !strings.Contains(err.Error(), "guasto finto") {
				t.Fatalf("causa persa nell'errore: %v", err)
			}
			if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, c.chiamate) {
				t.Fatalf("chiamate %v, attese %v", got, c.chiamate)
			}
			p.richiestaTolta(t)
			if v := p.corrente(t); v != c.corrente {
				t.Fatalf("current su %s, atteso %s", v, c.corrente)
			}
			if got := slices.Contains(p.versioniInstallate(t), "1.3.0"); got != c.installata {
				t.Fatalf("releases %v", p.versioniInstallate(t))
			}
			s, _ := p.stato(t)
			if s.Massimo != "" || s.UltimoScambio.Da != "1.0.0" || s.UltimoScambio.A != "1.3.0" {
				t.Fatalf("stato %+v", s)
			}
			// Tolta la 1.3.0 mai diventata corrente, la stessa versione si può di nuovo installare.
			if !c.installata {
				if m, err := aggiorna.MassimoInstallato(p.a.radice, p.a.fileStato); err != nil || m != "1.0.0" {
					t.Fatalf("massimo installato %q %v", m, err)
				}
			}
		})
	}
	t.Run("massimo", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.errori["massimo"] = errFinto
		esito, err := p.a.esegui(context.Background())
		if esito != aggiorna.EsitoRiuscito || err == nil {
			t.Fatalf("%q %v", esito, err)
		}
		p.chiamateUguali(t, giroCompleto...)
		s, _ := p.stato(t)
		if s.UltimoScambio.Esito != aggiorna.EsitoRiuscito || !strings.Contains(s.UltimoScambio.Messaggio, "massimo") ||
			p.corrente(t) != "1.3.0" {
			t.Fatalf("%+v", s)
		}
	})
	t.Run("esito", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.errori["esito"] = errFinto
		esito, err := p.a.esegui(context.Background())
		if esito != aggiorna.EsitoRiuscito || !errors.Is(err, errFinto) {
			t.Fatalf("%q %v", esito, err)
		}
		if _, presente := p.stato(t); !presente { // il massimo c'è, l'esito no
			t.Fatal("massimo non scritto")
		}
	})
}

// Scambia che fallisce DOPO aver scambiato current in modo durevole (collegamento vecchio non tolto): current è già
// sulla nuova, quindi si va avanti con la nuova (avvio, attesa, massimo) e l'esito è «riuscito» con la nota.
func TestScambioAMeta(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.scambia = func(radice, v string) error {
		p.chiamate = append(p.chiamate, "scambia")
		if err := aggiorna.Scambia(radice, v); err != nil {
			return err
		}
		return fmt.Errorf("%w: %w", aggiorna.ErrCollegamentoVecchio, errFinto)
	}
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRiuscito || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
	p.chiamateUguali(t, giroCompleto...)
	s, _ := p.stato(t)
	if s.Massimo != "1.3.0" || s.UltimoScambio.Esito != aggiorna.EsitoRiuscito ||
		!strings.Contains(s.UltimoScambio.Messaggio, "current scambiato ma con un errore") || p.corrente(t) != "1.3.0" {
		t.Fatalf("%+v", s)
	}
}

// inventario: OPS-20
// L'attesa della nuova: in ritardo ma in tempo, ancora in avvio, fallita.
func TestAttesaDellaNuova(t *testing.T) {
	t.Run("in ritardo ma in tempo", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.stati = []StatoServizio{{Attivo: "activating"}, {Attivo: "activating"}, {Attivo: "active", PID: 4242}}
		p.saluteKo = 3
		if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("%q %v", esito, err)
		}
		if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, giroCompleto) {
			t.Fatalf("chiamate %v", got)
		}
	})
	// Ancora in avvio o fallita: ritorno alla vecchia (che qui resta uguale, quindi non risponde neanche lei).
	t.Run("ancora in avvio", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.stati = []StatoServizio{{Attivo: "activating"}}
		inizio := time.Now()
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "ancora in avvio dopo il tempo massimo")
		if time.Since(inizio) < 2*p.a.tempoAvvio {
			t.Fatal("fermata prima del tempo massimo")
		}
		if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, append(giroCompleto[:10:10], "ferma", "esito", "ferma", "scambia", "esito",
			"avvia", "stato", "ferma", "esito", "riaccendi")) {
			t.Fatalf("chiamate %v", got)
		}
		if p.corrente(t) != "1.0.0" {
			t.Fatal("current")
		}
	})
	t.Run("fallito", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.stati = []StatoServizio{{Attivo: "failed"}}
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "non risponde")
		p.chiamateUguali(t, append(giroCompleto[:10:10], "ferma", "esito", "ferma", "scambia", "esito", "avvia", "stato", "ferma", "esito", "riaccendi")...)
	})
	// Il comando è morto e serve mostra la pagina di blocco: attivo, ma la salute dice 503. L'aiutante non la prende per buona e non
	// aspetta quindici minuti: smette senza esito, e finisce la ripresa (slice 291, D-293).
	t.Run("pagina di blocco con il comando morto", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("unavailable"))
		}))
		defer srv.Close()
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.tempoAvvio = 30 * time.Second
		p.a.servizio = servizioCheChiede{servizioFinto{p}, t}
		p.a.salute = saluteHTTP{url: srv.URL + "/healthz", tempo: time.Second}
		p.a.comandoAspetta = func(string) (bool, error) { return !slices.Contains(p.chiamate, "avvia"), nil }
		inizio := time.Now()
		esito, err := p.a.esegui(context.Background())
		if esito != "" || !errors.Is(err, errComandoMorto) || p.ultimo(t).Esito != aggiorna.EsitoProvaInCorso || p.corrente(t) != "1.3.0" {
			t.Fatalf("%q %v, stato %+v, current %s", esito, err, p.ultimo(t), p.corrente(t))
		}
		if d := time.Since(inizio); d > 10*time.Second {
			t.Errorf("durata %v", d)
		}
	})
	t.Run("salute vera", func(t *testing.T) {
		var n atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if n.Add(1) < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte("ok"))
		}))
		defer srv.Close()
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.salute = saluteHTTP{url: srv.URL + "/healthz", tempo: time.Second}
		if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("%q %v", esito, err)
		}
	})
}

// Un SIGTERM nella finestra del servizio: si avvia la versione di current e si registra «interrotto».
func TestSegnaleNellaFinestraDelServizio(t *testing.T) {
	casi := []struct {
		passo    string
		chiamate []string
		corrente string
	}{
		{"ferma", []string{"verifica", "copia", "versione", "ferma", "togli", "esito", "avvia"}, "1.0.0"},
		{"copiadb", []string{"verifica", "copia", "versione", "ferma", "copiadb", "togli", "esito", "avvia"}, "1.0.0"},
		{"salute", []string{"verifica", "copia", "versione", "ferma", "copiadb", "cambio", "scambia", "prova", "avvia", "stato", "salute", "avvia",
			"esito"}, "1.3.0"},
	}
	for _, c := range casi {
		t.Run(c.passo, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.segnaleIn = c.passo
			esito, err := p.a.esegui(context.Background())
			// Prima dello scambio «fallito-prima» (la vecchia riparte con l'eccezione di serve), dopo «fallito».
			voluto := aggiorna.EsitoFallitoPrima
			if c.corrente == "1.3.0" {
				voluto = aggiorna.EsitoFallito
			}
			p.esitoCon(t, voluto, esito, err, "interrotto da un segnale: avviata la versione di current ("+c.corrente+")")
			p.chiamateUguali(t, c.chiamate...)
			if p.corrente(t) != c.corrente {
				t.Fatal("current")
			}
		})
	}
}

// Nello stato (0644) non finiscono i percorsi interni di un errore di sistema; nell'errore (stderr) sì.
func TestMessaggioRidottoNelloStato(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.installa = func(string, string, pacchetto.Risultato, string, string, string) error {
		return &fs.PathError{Op: "open", Path: "/opt/gestrip/releases/interno-riservato", Err: syscall.EACCES}
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "installazione non riuscita")
	s, _ := p.stato(t)
	if strings.Contains(s.UltimoScambio.Messaggio, "interno-riservato") || !strings.Contains(err.Error(), "interno-riservato") {
		t.Fatalf("stato %q, errore %v", s.UltimoScambio.Messaggio, err)
	}
}

// Blackout (processo che muore) a ogni passo: al giro dopo, senza richiesta, l'aiutante non fa niente e quello che
// resta è coerente (current su una delle due versioni, nessuna temporanea, stato leggibile).
func TestBlackoutAOgniPasso(t *testing.T) {
	for _, passo := range giroCompleto {
		t.Run(passo, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.panico = passo
			func() {
				defer func() {
					if r := recover(); r != (blackout{}) {
						t.Fatalf("panico atteso, avuto %v", r)
					}
				}()
				_, _ = p.a.esegui(context.Background())
			}()
			// Una temporanea rimasta da una copia interrotta.
			tmp := filepath.Join(p.a.radice, "releases", "1.3.0.tmp-123")
			if err := os.Mkdir(tmp, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
				t.Fatal(err)
			}
			p.panico, p.chiamate = "", nil
			if esito, err := p.a.esegui(context.Background()); esito != "" || err != nil || len(p.chiamate) != 0 {
				t.Fatalf("giro dopo il blackout: %q %v %v", esito, err, p.chiamate)
			}
			if _, err := os.Lstat(tmp); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("temporanea non pulita")
			}
			if v := p.corrente(t); v != "1.0.0" && v != "1.3.0" {
				t.Fatalf("current su %s", v)
			}
			p.stato(t)
		})
	}
}

// Il punto in più del coordinatore: fra la verifica e la copia cambiano sia il manifest (rifirmato con la stessa
// chiave, quindi valido) sia un file del pacchetto. La copia confronta il manifest letto e firmato una volta sola in
// memoria: rifiuto, niente installato, servizio mai toccato.
func TestManifestEFileCambiatiFraVerificaECopia(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.dopoVerifica = func() {
		bin := filepath.Join(p.sorgente, "bin", "gestrip")
		// Stessa lunghezza del contenuto firmato: lo ferma l'impronta, non la dimensione.
		if err := os.WriteFile(bin, []byte("programma FALSO della versione nuova"), 0o644); err != nil {
			t.Fatal(err)
		}
		firmaManifest(t, p.sorgente, "1.3.0", fileDelPacchetto, p.priv)
		// Il pacchetto cambiato è di per sé buono: rileggerlo dal disco lo farebbe passare.
		if _, err := pacchetto.Verifica(p.sorgente, []minisign.PublicKey{p.pub}, "1.0.0"); err != nil {
			t.Fatalf("il pacchetto cambiato doveva essere valido: %v", err)
		}
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "impronta")
	p.chiamateUguali(t, "verifica", "copia", "esito")
	p.nessunServizio(t)
	if v := p.versioniInstallate(t); !slices.Equal(v, []string{"1.0.0"}) {
		t.Fatalf("releases %v", v)
	}
	if v := p.corrente(t); v != "1.0.0" {
		t.Fatalf("current su %s", v)
	}
}

func TestVersioneDellaRichiestaDiversaDalManifest(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.4.0")
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "manifest")
	p.chiamateUguali(t, "verifica", "esito")
	if v := p.versioniInstallate(t); !slices.Equal(v, []string{"1.0.0"}) {
		t.Fatalf("releases %v", v)
	}
}

// Rifiuti della verifica vera: pacchetto cambiato, programma di sviluppo, chiavi del programma (vuote).
func TestRifiutiDellaVerifica(t *testing.T) {
	t.Run("file cambiato prima", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		if err := os.WriteFile(filepath.Join(p.sorgente, "LEGGIMI.txt"), []byte("altro testo"), 0o644); err != nil {
			t.Fatal(err)
		}
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "LEGGIMI.txt")
		p.chiamateUguali(t, "verifica", "esito")
	})
	t.Run("programma di sviluppo", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.programma = "sviluppo"
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "sviluppo")
		p.chiamateUguali(t, "verifica", "esito")
	})
	t.Run("chiavi vuote del programma", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.verifica = pacchetto.VerificaConChiaviDelProgramma
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "nessuna chiave")
		p.chiamateUguali(t, "esito")
	})
}

func TestErrInstallataSenzaFsync(t *testing.T) {
	for _, riesce := range []bool{true, false} {
		t.Run(fmt.Sprint(riesce), func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			vera := p.a.installa
			p.a.installa = func(radice, sorgente string, r pacchetto.Risultato, programma, canale, fileStato string) error {
				if err := vera(radice, sorgente, r, programma, canale, fileStato); err != nil {
					return err
				}
				return fmt.Errorf("%w: finto", aggiorna.ErrInstallataSenzaFsync)
			}
			if !riesce {
				p.errori["fsync releases"] = errFinto
			}
			esito, err := p.a.esegui(context.Background())
			if riesce {
				if esito != aggiorna.EsitoRiuscito || err != nil {
					t.Fatalf("%q %v", esito, err)
				}
				p.chiamateUguali(t, "verifica", "copia", "fsync releases", "versione", "ferma", "copiadb", "cambio", "scambia", "prova",
					"avvia", "stato", "salute", "binario", "massimo", "esito")
				return
			}
			p.fallitoCon(t, esito, err, "fsync")
			p.chiamateUguali(t, "verifica", "copia", "fsync releases", "togli", "esito")
			if p.corrente(t) != "1.0.0" {
				t.Fatal("current cambiato")
			}
		})
	}
}

func TestNonRoot(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.èRoot = func() bool { return false }
	if esito, err := p.a.esegui(context.Background()); !errors.Is(err, ErrNonRoot) || esito != "" {
		t.Fatalf("%q %v", esito, err)
	}
	if len(p.chiamate) != 0 {
		t.Fatal(p.chiamate)
	}
	if _, err := os.Lstat(p.fileRichiesta()); err != nil {
		t.Fatal("la richiesta doveva restare")
	}
	if _, presente := p.stato(t); presente {
		t.Fatal("stato scritto")
	}
}

func TestLucchettoPreso(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	f, err := os.OpenFile(filepath.Join(p.a.cartellaStato, NomeLucchetto), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if esito, err := p.a.esegui(context.Background()); !errors.Is(err, ErrOccupato) || esito != "" {
		t.Fatalf("%q %v", esito, err)
	}
	if len(p.chiamate) != 0 {
		t.Fatal(p.chiamate)
	}
	if _, err := os.Lstat(p.fileRichiesta()); err != nil {
		t.Fatal("la richiesta doveva restare")
	}
	// Tolto il lucchetto, il giro va.
	_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
}

func TestCorrenteRottaSiRifiutaPrimaDelServizio(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	cur := filepath.Join(p.a.radice, "current")
	if err := os.Remove(cur); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/altrove", cur); err != nil {
		t.Fatal(err)
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "current")
	p.chiamateUguali(t, "esito")
	p.richiestaTolta(t)
}

func TestUscita(t *testing.T) {
	var b strings.Builder
	if uscita("", nil, &b) != 0 || !strings.Contains(b.String(), "niente da fare") {
		t.Fatal(b.String())
	}
	b.Reset()
	if uscita(aggiorna.EsitoRiuscito, nil, &b) != 0 || !strings.Contains(b.String(), "riuscito") {
		t.Fatal(b.String())
	}
	b.Reset()
	if uscita(aggiorna.EsitoFallito, errFinto, &b) != 1 || !strings.Contains(b.String(), "guasto finto") {
		t.Fatal(b.String())
	}
	b.Reset()
	if Comando([]string{"-radice", "/tmp"}, &b, "1.0.0") != 2 || !strings.Contains(b.String(), "uso:") {
		t.Fatal(b.String())
	}
	if os.Geteuid() != 0 {
		b.Reset()
		if Comando(nil, &b, "1.0.0") != 1 || !strings.Contains(b.String(), "root") {
			t.Fatal(b.String())
		}
	}
}

// Un lucchetto che non si apre (cartella di stato mancante): nessun giro può andare, la richiesta si toglie.
func TestLucchettoNonApribile(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.cartellaStato = filepath.Join(p.a.cartellaStato, "manca")
	if esito, err := p.a.esegui(context.Background()); err == nil || esito != "" || len(p.chiamate) != 0 {
		t.Fatalf("%q %v %v", esito, err, p.chiamate)
	}
	p.richiestaTolta(t)
}
