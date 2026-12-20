package main

import (
	"strings"
	"testing"
)

// Il passo dell'indirizzo remoto importato (slice 201e-2, D-221) gira come gli altri: immagine dello standalone, senza
// rete, con le protezioni e i dati dell'istanza; lo toglie anche banco giu.
func TestComandoAssistenteRemoto(t *testing.T) {
	n, _ := istanzaDiProva(t)
	c := comandoAssistenteRemoto(n, "img:1", []string{"--env", "DATABASE_PATH=/data/gestrip.db"})
	s := strings.Join(c, " ")
	if valoreDopo(c, "--name") != n.base+"-"+passoAssistenteRemoto || valoreDopo(c, "--network") != "none" || indice(c, "--rm") < 0 {
		t.Errorf("nome, rete o --rm: %s", s)
	}
	if !strings.Contains(s, strings.Join(protezioniStandalone(n), " ")) || !strings.Contains(s, strings.Join(montaggiStandalone(n), " ")) {
		t.Errorf("protezioni o dati dell'istanza: %s", s)
	}
	i := indice(c, "img:1")
	if i < 0 || len(c) != i+4 || c[i+1] != "bin/gestrip_standalone" || c[i+2] != "eval" || c[i+3] != scriptAssistenteRemoto() {
		t.Fatalf("comando = %v", c)
	}
	found := false
	for _, x := range suffissiContainer() {
		found = found || x == "-"+passoAssistenteRemoto
	}
	if !found {
		t.Error("banco giu non toglie il container del passo")
	}
}

// Lo script scrive solo l'indirizzo dell'estrazione (niente modello, niente chiave, niente trascrizione) con la
// funzione della pagina, e controlla che l'estrazione resti non configurata. L'indirizzo è https verso un .invalid.
func TestScriptAssistenteRemoto(t *testing.T) {
	if indirizzoImportatoBanco != "https://modello-importato.invalid" {
		t.Errorf("indirizzo %q", indirizzoImportatoBanco)
	}
	s := scriptAssistenteRemoto()
	for _, voluto := range []string{`Settings.put(Repo, "assist.ai.endpoint", "https://modello-importato.invalid")`, "Assist.configured?(:ai)",
		`{{:ok, _}, "https://modello-importato.invalid", nil, false} -> IO.puts("GR_ASSISTENTE:ok")`, "System.halt(1)", "LegacyImport.Release.quiet!()"} {
		if !strings.Contains(s, voluto) {
			t.Errorf("lo script non contiene %q", voluto)
		}
	}
	for _, vietato := range []string{"assist.ai.model", "api_key", "assist.stt", "remoto_confermato", "http://"} {
		if strings.Contains(s, vietato) {
			t.Errorf("lo script contiene %q", vietato)
		}
	}
}

func TestLeggiEsitoAssistenteRemoto(t *testing.T) {
	if err := leggiEsitoAssistenteRemoto("altro\nGR_ASSISTENTE:ok\n"); err != nil {
		t.Error(err)
	}
	for _, out := range []string{"", "GR_ASSISTENTE:ok\nGR_ASSISTENTE:ok\n", "GR_ASSISTENTE:errore {{:ok, %{}}, nil, nil, true}\n"} {
		if leggiEsitoAssistenteRemoto(out) == nil {
			t.Errorf("%q accettato", out)
		}
	}
}
