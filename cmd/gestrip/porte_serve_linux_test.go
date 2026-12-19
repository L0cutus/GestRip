package main

import (
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
)

// Slice 221: serve rifiuta una faccia sulla porta di un sidecar del file dell'apparecchio, prima di aprire le facce
// (il sidecar non partirebbe mai, o la faccia cadrebbe all'avvio).
func TestServeRifiutaUnaFacciaSullaPortaDiUnSidecar(t *testing.T) {
	testo, cat, _ := ricettaDiProva(t, 27301)
	err := serve(context.Background(), opzioniServe{SenzaVolumeCifrato: true, DB: filepath.Join(t.TempDir(), "g.db"),
		Interna: "127.0.0.1:27301", Pubblica: "127.0.0.1:0", avvisi: io.Discard, catalogo: cat,
		effimere: &effimereDiProva, Config: configurazione(t, testo),
		ascolta: func(string, string) (net.Listener, error) { return nil, errors.New("non doveva aprire") }}, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "faccia interna (-interna 127.0.0.1:27301): la porta 27301 è quella del sidecar estrazione") {
		t.Errorf("faccia sulla porta del sidecar: %v", err)
	}
}
