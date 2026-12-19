package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/web"
)

// serve collega il sidecar dell'estrazione all'assistente (slice 201e-1, D-217): con il llama-server finto pronto la
// prova va a lui, senza la chiave del remoto salvato (il finto risponde 401 a una richiesta con Authorization) e con
// il nome del modello del catalogo; il remoto, configurato con la sua chiave, non riceve niente. La pagina dice
// «pronta». Con il modello sbagliato il sidecar non parte mai: la prova è «giù» e il remoto, ancora, niente.

// chiaveRemotaFinta è una chiave inventata: in una costante, perché scritta accanto ad "api_key" gitleaks la
// prenderebbe per una chiave vera.
const chiaveRemotaFinta = "chiave-finta-201e"

func TestServeAssistenteSulSidecar(t *testing.T) {
	for _, buono := range []bool{true, false} {
		conf, cat, modello := ricettaDiProva(t, portaLiberaServe(t))
		if !buono {
			if err := os.Chmod(modello, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(modello, []byte(strings.ToUpper(string(datiModelloFinto))), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var remote atomic.Int64
		remoto := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			remote.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(remoto.Close)
		var imp *assist.Impostazioni
		// Locale si guarda quando serve dà le dipendenze alle facce, prima che servano: una richiesta del primo istante
		// trova già l'AI del negozio (mai il remoto).
		primaDelleFacce := false
		sup, _, chiudi := serveConSidecarE(t, conf, cat, func(d web.Dipendenze) {
			imp, _ = d.Assistente.(*assist.Impostazioni)
			primaDelleFacce = imp != nil && imp.Locale != nil
		})
		if imp == nil || !primaDelleFacce || len(sup) != 1 {
			t.Fatalf("assistente %v, supervisori %d", imp, len(sup))
		}
		if imp.Locale.Indirizzo() != sup[0].Indirizzo() || imp.Locale.Modello() != "prova-0.8b" {
			t.Errorf("motore %q %q", imp.Locale.Indirizzo(), imp.Locale.Modello())
		}
		ctx := context.Background()
		chi := audit.Contesto{Attore: "titolare@esempio.invalid"}
		if rif, err := imp.Salva(ctx, assist.FamigliaEstrazione, assist.Modulo{"endpoint": remoto.URL, "model": "remoto", "api_key": chiaveRemotaFinta}, chi); err != nil || rif != nil {
			t.Fatalf("salva %v %v", rif, err)
		}
		fine := time.Now().Add(20 * time.Second)
		if buono {
			for sup[0].Stato().Fase != sidecar.FasePronto {
				if time.Now().After(fine) {
					t.Fatalf("sidecar mai pronto: %+v", sup[0].Stato())
				}
				time.Sleep(5 * time.Millisecond)
			}
			e, err := imp.Prova(ctx, chi)
			if err != nil || e.Proposta.Descrizione != "anello del sidecar" || e.Modello != "finto-del-sidecar" {
				t.Errorf("prova sul sidecar %+v %v", e, err)
			}
			if p, err := imp.Pagina(ctx); err != nil || p.Locale == nil || p.Locale.Fase != assist.LocalePronta {
				t.Errorf("pagina %+v %v", p.Locale, err)
			}
		} else {
			for len(sup[0].Stato().Attese) < 1 {
				if time.Now().After(fine) {
					t.Fatalf("nessuna attesa: %+v", sup[0].Stato())
				}
				time.Sleep(5 * time.Millisecond)
			}
			if _, err := imp.Prova(ctx, chi); !errors.Is(err, assist.ErrLocaleNonPronto) {
				t.Errorf("prova con il sidecar giù: %v", err)
			}
			p, err := imp.Pagina(ctx)
			if err != nil || p.Locale == nil || p.Locale.Fase == assist.LocalePronta || !strings.HasPrefix(p.Locale.Motivo, "modello non verificato") {
				t.Errorf("pagina %+v %v", p.Locale, err)
			}
		}
		if n := remote.Load(); n != 0 {
			t.Errorf("%d richieste al remoto", n)
		}
		if err := chiudi(); err != nil {
			t.Errorf("chiusura: %v", err)
		}
	}
}

// Solo il sidecar della trascrizione: l'assistente resta sull'indirizzo della pagina (nessun motore locale).
func TestServeSoloTrascrizioneNienteLocale(t *testing.T) {
	conf := "sidecar_trascrizione = /opt/prova/non-c-e {porta}\nsidecar_trascrizione_porta = " + strconv.Itoa(portaLiberaServe(t)) + "\n"
	var imp *assist.Impostazioni
	_, _, chiudi := serveConSidecarE(t, conf, nil, func(d web.Dipendenze) { imp, _ = d.Assistente.(*assist.Impostazioni) })
	if imp == nil || imp.Locale != nil {
		t.Errorf("assistente %+v", imp)
	}
	if err := chiudi(); err != nil {
		t.Errorf("chiusura: %v", err)
	}
}
