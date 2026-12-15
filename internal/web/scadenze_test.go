package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// inventario: ACC-18
// Il tempo massimo di scrittura del server (slice 200) vale per tutta la richiesta dopo la testa: un caricamento lungo
// lo sposta a ogni pezzo come la scadenza di lettura (allungaLettura), così una foto grande da rete lenta non perde la
// risposta. Qui il server ha 200 ms di WriteTimeout e il gestore risponde dopo 500 ms: senza lo spostamento la
// connessione si chiude senza risposta.
func TestCaricamentoLungoSpostaLaScadenzaDiScrittura(t *testing.T) {
	gestore := func(sposta bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if sposta {
				allungaLettura(w, time.Second)()
			}
			time.Sleep(500 * time.Millisecond)
			_, _ = io.WriteString(w, "ok")
		}
	}
	for _, sposta := range []bool{true, false} {
		srv := httptest.NewUnstartedServer(gestore(sposta))
		srv.Config.WriteTimeout = 200 * time.Millisecond
		srv.Start()
		r, err := srv.Client().Get(srv.URL)
		var corpo []byte
		if err == nil {
			corpo, err = io.ReadAll(r.Body)
			_ = r.Body.Close()
		}
		srv.Close()
		if sposta && (err != nil || string(corpo) != "ok") {
			t.Errorf("con lo spostamento: %q %v", corpo, err)
		}
		if !sposta && err == nil && string(corpo) == "ok" {
			t.Error("senza lo spostamento la risposta arriva lo stesso: il test non prova niente")
		}
	}
	if TempoScrittura < 3*time.Minute {
		t.Errorf("TempoScrittura %v: sotto i 90 s dell'assistente con il suo nuovo tentativo e i download sul telefono", TempoScrittura)
	}
}
