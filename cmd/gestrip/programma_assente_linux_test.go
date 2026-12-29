package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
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

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/web"
)

// Il programma dell'estrazione dai dettati che non c'è (slice 260, D-255): serve parte lo stesso, il sidecar resta
// configurato e «giù», il testo del dettato non va mai all'AI esterna per l'estrazione, il titolare ha l'avviso.

// ricettaConProgramma è ricettaDiProva con un altro percorso del programma; dà anche quello buono (il collegamento
// llama-server-finto) e la porta.
func ricettaConProgramma(t *testing.T, programma string) (testo string, cat *modelli.Catalogo, buono string, porta int) {
	t.Helper()
	porta = portaLiberaServe(t)
	testo, cat, _ = ricettaDiProva(t, porta)
	const chiave = "sidecar_estrazione_programma = "
	_, resto, ok := strings.Cut(testo, chiave)
	if !ok {
		t.Fatal("la ricetta di prova non ha il programma")
	}
	buono, _, _ = strings.Cut(resto, "\n")
	return strings.Replace(testo, chiave+buono, chiave+programma, 1), cat, buono, porta
}

const avvisoProgrammaAssente = "gestrip: ATTENZIONE: il programma dell'estrazione dai dettati non esiste (sidecar_estrazione_programma): " +
	"l'estrazione è ferma finché non torna al suo posto; questo non ferma GestRip\n"

func aspettaServe(t *testing.T, cosa string, f func() bool) {
	t.Helper()
	for fine := time.Now().Add(30 * time.Second); !f(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(fine) {
			t.Fatalf("mai: %s", cosa)
		}
	}
}

// inventario: RIP-H-54, OPS-08
func TestServeSenzaIlProgrammaDellEstrazione(t *testing.T) {
	rotto := filepath.Join(t.TempDir(), nomeLlamaFinto)
	if err := os.Symlink(filepath.Join(t.TempDir(), "manca"), rotto); err != nil {
		t.Fatal(err)
	}
	for nome, programma := range map[string]string{
		"file che manca":     filepath.Join(t.TempDir(), nomeLlamaFinto),
		"collegamento rotto": rotto,
		"cartella che manca": filepath.Join(t.TempDir(), "manca", nomeLlamaFinto),
	} {
		t.Run(nome, func(t *testing.T) {
			testo, cat, _, porta := ricettaConProgramma(t, programma)
			var remote atomic.Int64
			remoto := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				remote.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			t.Cleanup(remoto.Close)
			var dip web.Dipendenze
			var avvisi bytes.Buffer
			sup, interna, chiudi := serveConSidecarAvvisi(t, testo, cat, func(d web.Dipendenze) { dip = d }, &avvisi)
			imp, _ := dip.Assistente.(*assist.Impostazioni)
			if len(sup) != 1 || imp == nil || imp.Locale == nil || imp.Locale.Indirizzo() != fmt.Sprintf("http://127.0.0.1:%d", porta) {
				t.Fatalf("il sidecar non è rimasto configurato: %d supervisori, assistente %+v", len(sup), imp)
			}
			if n := strings.Count(avvisi.String(), avvisoProgrammaAssente); n != 1 || strings.Contains(avvisi.String(), programma) {
				t.Errorf("avvisi (%d righe):\n%s", n, avvisi.String())
			}
			r, err := http.Get("http://" + interna + "/healthz")
			if err != nil {
				t.Fatal(err)
			}
			_ = r.Body.Close()
			if r.StatusCode != 200 {
				t.Errorf("/healthz %d", r.StatusCode)
			}
			ctx := context.Background()
			chi := audit.Contesto{Attore: "titolare@esempio.invalid"}
			if rif, err := imp.Salva(ctx, assist.FamigliaEstrazione, assist.Modulo{"endpoint": remoto.URL, "model": "remoto", "api_key": chiaveRemotaFinta}, chi); err != nil || rif != nil {
				t.Fatalf("salva %v %v", rif, err)
			}
			aspettaServe(t, "il sidecar giù", func() bool { return imp.Locale.Stato().Fase == assist.LocaleGiu })
			negozio := func(context.Context) (assist.Negozio, error) { return assist.Negozio{}, nil }
			const dettato = "anello in oro da lucidare per sabato"
			for range 20 {
				_, err := imp.EstraiDettato(ctx, dettato, negozio, chi)
				if !errors.Is(err, assist.ErrLocaleNonPronto) {
					t.Fatalf("dettato: %v", err)
				}
				if m := assist.MessaggioDiRifiuto(err); errors.Is(err, assist.ErrLocaleGiu) &&
					m != "⚠ L'AI del negozio non risponde: riprova fra qualche minuto e, se resta così, chiama chi ti aiuta con GestRip." {
					t.Errorf("messaggio %q", m)
				}
				if _, err := imp.Prova(ctx, chi); !errors.Is(err, assist.ErrLocaleNonPronto) {
					t.Fatalf("prova: %v", err)
				}
				time.Sleep(5 * time.Millisecond)
			}
			if p, err := imp.Pagina(ctx); err != nil || p.Locale == nil || p.Locale.Motivo != "il programma non parte (non trovato)" {
				t.Errorf("pagina %+v %v", p.Locale, err)
			}
			if st := sup[0].Stato(); st.Avvii != 0 {
				t.Errorf("avviato senza programma: %+v", st)
			}
			if dip.EstrazioneLocale == nil || !dip.EstrazioneLocale.NonDisponibile() {
				t.Error("nessun avviso al titolare")
			}
			if n := remote.Load(); n != 0 {
				t.Errorf("%d richieste al remoto", n)
			}
			// La controprova: il remoto era davvero configurato, senza il sidecar il dettato ci andrebbe.
			imp.Locale = nil
			if _, err := imp.EstraiDettato(ctx, dettato, negozio, chi); err == nil || remote.Load() == 0 {
				t.Errorf("controprova: %v, %d richieste", err, remote.Load())
			}
			if err := chiudi(); err != nil {
				t.Errorf("chiusura: %v", err)
			}
		})
	}
}

// inventario: RIP-H-54, OPS-08
// Il programma che torna al suo posto senza riavvio (slice 260, D-255): lo trova il supervisore al tentativo dopo (le
// attese crescenti di sempre). L'avviso sparisce solo con il sidecar pronto e torna se poi cade. Con il programma al suo posto dall'inizio non
// c'è nessun avviso.
func TestServeProgrammaDellEstrazioneTornato(t *testing.T) {
	programma := filepath.Join(t.TempDir(), nomeLlamaFinto)
	testo, cat, buono, _ := ricettaConProgramma(t, programma)
	var dip web.Dipendenze
	sup, _, chiudi := serveConSidecarAvvisi(t, testo, cat, func(d web.Dipendenze) { dip = d }, io.Discard)
	if len(sup) != 1 || dip.EstrazioneLocale == nil {
		t.Fatalf("supervisori %d, avviso %v", len(sup), dip.EstrazioneLocale)
	}
	aspettaServe(t, "un tentativo fallito", func() bool { return len(sup[0].Stato().Attese) > 0 })
	if !dip.EstrazioneLocale.NonDisponibile() {
		t.Error("nessun avviso prima")
	}
	atteso, err := os.ReadFile(filepath.Join(filepath.Dir(buono), fileModelloAtteso))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(programma), fileModelloAtteso), atteso, 0o600); err != nil {
		t.Fatal(err)
	}
	// Prima un programma che parte e muore subito: l'avviso resta (revisione della 260).
	if err := os.WriteFile(programma, []byte("#!/bin/sh\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	aspettaServe(t, "il programma partito e morto", func() bool {
		st := sup[0].Stato()
		return st.Avvii > 0 && st.Fase == sidecar.FaseAttesa
	})
	if !dip.EstrazioneLocale.NonDisponibile() {
		t.Error("avviso spento da un programma che parte e muore")
	}
	if err := os.Remove(programma); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(os.Args[0], programma); err != nil {
		t.Fatal(err)
	}
	aspettaServe(t, "il sidecar pronto", func() bool { return sup[0].Stato().Fase == sidecar.FasePronto })
	if dip.EstrazioneLocale.NonDisponibile() {
		t.Error("avviso ancora lì con il sidecar pronto")
	}
	// Cade dopo essere stato pronto: l'avviso torna.
	pid := sup[0].Stato().Pid
	if pid <= 0 {
		t.Fatalf("pid %d", pid)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	aspettaServe(t, "il sidecar caduto", func() bool { return sup[0].Stato().Fase == sidecar.FaseAttesa })
	if !dip.EstrazioneLocale.NonDisponibile() {
		t.Error("nessun avviso dopo la caduta")
	}
	if err := chiudi(); err != nil {
		t.Errorf("chiusura: %v", err)
	}

	testo, cat, _ = ricettaDiProva(t, portaLiberaServe(t))
	var avvisi bytes.Buffer
	_, _, chiudi = serveConSidecarAvvisi(t, testo, cat, func(d web.Dipendenze) { dip = d }, &avvisi)
	if dip.EstrazioneLocale != nil || strings.Contains(avvisi.String(), "estrazione") {
		t.Errorf("avviso con il programma al suo posto: %v\n%s", dip.EstrazioneLocale, avvisi.String())
	}
	if err := chiudi(); err != nil {
		t.Errorf("chiusura: %v", err)
	}
}

// inventario: RIP-H-54, OPS-08
// Tutto il resto ferma ancora serve (slice 260, D-255, punto 3).
func TestServeRifiutiDelProgrammaDellEstrazione(t *testing.T) {
	senzaX := filepath.Join(t.TempDir(), nomeLlamaFinto)
	if err := os.WriteFile(senzaX, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manca := filepath.Join(t.TempDir(), nomeLlamaFinto)
	for _, c := range []struct{ nome, programma, inPiu, vuole string }{
		{"relativo", "bin/llama-server", "", "percorso assoluto"},
		{"cartella", t.TempDir(), "", "non è un file regolare"},
		{"non eseguibile", senzaX, "", "non è eseguibile"},
		{"chiave sconosciuta", manca, "sidecar_estrazione_argomenti = -t 8\n", "chiave sconosciuta"},
		{"porta", manca, "sidecar_trascrizione = /opt/stt {porta}\nsidecar_trascrizione_porta = 40000\n", "porte effimere"},
	} {
		serveRifiuta(t, c.nome, c.programma, c.inPiu, c.vuole)
	}
	t.Run("permessi", func(t *testing.T) {
		chiusa := t.TempDir()
		senzaPermessi(t, chiusa) // da root si salta
		serveRifiuta(t, "permessi", filepath.Join(chiusa, nomeLlamaFinto), "", "il programma non si legge")
	})
}

// serveRifiuta: con quel programma (e le righe in più) serve si ferma prima del database, con vuole nell'errore.
func serveRifiuta(t *testing.T, nome, programma, inPiu, vuole string) {
	t.Helper()
	testo, cat, _, _ := ricettaConProgramma(t, programma)
	// Se serve partisse lo stesso, si ferma appena pronto: il test fallisce invece di restare appeso.
	ctx, annulla := context.WithTimeout(context.Background(), 30*time.Second)
	dati := filepath.Join(t.TempDir(), "g.db")
	err := serve(ctx, opzioniServe{SenzaVolumeCifrato: true, DB: dati, Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0",
		avvisi: io.Discard, catalogo: cat, effimere: &effimereDiProva, Config: configurazione(t, testo+inPiu)},
		func(net.Addr, net.Addr) { annulla() })
	annulla()
	if err == nil || !strings.Contains(err.Error(), vuole) {
		t.Errorf("%s: %v; voglio %q", nome, err, vuole)
	}
	if _, err := os.Lstat(dati); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: database toccato: %v", nome, err)
	}
}

// senzaProgramma aggiunge al file dell'apparecchio della prova la ricetta dell'estrazione con il programma che manca, e
// dà a chi lo legge il catalogo di prova.
func (p *provaAggiorna) senzaProgramma(t *testing.T) {
	t.Helper()
	testo, cat, _, _ := ricettaConProgramma(t, filepath.Join(t.TempDir(), "manca", nomeLlamaFinto))
	b, err := os.ReadFile(p.config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.config, append(b, testo...), 0o600); err != nil {
		t.Fatal(err)
	}
	p.a.regole = apparecchio.Regole{Catalogo: cat, Effimere: &effimereDiProva}
}

// inventario: OPS-08
// aggiorna, notte e torna-indietro leggono lo stesso file: senza il programma dell'estrazione arrivano in fondo, con il
// backup sulla chiavetta configurata (slice 260, D-255). Un aggiornamento può essere proprio il modo di rimetterlo.
func TestAggiornaNotteETornaIndietroSenzaIlProgramma(t *testing.T) {
	versoLa150 := func(t *testing.T, p *provaAggiorna) {
		p.scambia(t, "1.5.0")
		registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
	}
	controlla := func(t *testing.T, p *provaAggiorna, out string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if let := giornale.Leggi(p.dati); let.Stato != giornale.Riuscita || !slices.Contains(p.eventi, "backup /mnt/chiavetta-inventata") {
			t.Errorf("giornale %v, eventi %v", let.Stato, p.eventi)
		}
	}
	t.Run("aggiorna", func(t *testing.T) {
		p := nuovaProvaAggiorna(t)
		p.senzaProgramma(t)
		p.aiutante = versoLa150
		out, err := p.esegui()
		controlla(t, p, out, err)
	})
	t.Run("notte", func(t *testing.T) {
		p := nuovaProvaNotte(t)
		p.senzaProgramma(t)
		p.aiutante = versoLa150
		out, err := p.notte()
		controlla(t, p.provaAggiorna, out, err)
	})
	t.Run("torna-indietro", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		p.senzaProgramma(t)
		p.aiutante = func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			p.scambia(t, "1.4.0")
			esitoTorna(t, p.fileStato, aggiorna.EsitoRitornato, datiMessiDiProva)
		}
		out, err := p.torna("TORNA-INDIETRO", true)
		controlla(t, p, out, err)
	})
}
