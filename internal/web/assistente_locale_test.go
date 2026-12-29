package web

import (
	"html/template"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/tools/banco/modellofinto"
)

// La riga «AI del negozio» della pagina Assistente (slice 201e-1, D-197, D-217): solo con il sidecar dell'estrazione
// configurato, letta all'apertura della pagina (niente polling, niente JavaScript), con il motivo a testi fissi solo
// quando non è pronta. I testi vecchi (Ollama, qwen2.5, la porta 11434) non ci sono più.

type motoreDiPagina struct {
	stato     assist.StatoLocale
	indirizzo string
}

func (m *motoreDiPagina) Stato() assist.StatoLocale { return m.stato }
func (m *motoreDiPagina) Indirizzo() string         { return m.indirizzo }
func (m *motoreDiPagina) Modello() string           { return "modello-del-catalogo" }

func TestAssistenteRigaAIDelNegozio(t *testing.T) {
	m := &motoreDiPagina{indirizzo: "http://127.0.0.1:1"}
	h, _ := facciaConAssistenteE(t, nil, func(a *assist.Impostazioni) { a.Locale = m })
	b := titolareDentro(t, h)
	for _, c := range []struct {
		stato      assist.StatoLocale
		vuoi, nega []string
	}{
		{assist.StatoLocale{Fase: assist.LocalePronta}, []string{`<p id="ai-local" class="sotto">AI del negozio: <strong id="ai-local-state" class="badge badge-ok">pronta</strong> · <a id="ai-local-refresh" href="/settings/assistente">Aggiorna</a></p>`,
			`<span id="ai-state" class="badge badge-ok">Usa l'AI del negozio</span>`}, []string{"ai-local-reason"}},
		// Un motivo rimasto da prima non si mostra da pronta.
		{assist.StatoLocale{Fase: assist.LocalePronta, Motivo: "porta occupata"}, []string{`class="badge badge-ok">pronta</strong> · <a`}, []string{"ai-local-reason", "porta occupata"}},
		{assist.StatoLocale{Fase: assist.LocaleInAvvio, Motivo: "il server è uscito durante l'avvio"}, []string{`<strong id="ai-local-state" class="badge">in avvio</strong> <span id="ai-local-reason">(ultimo problema: il server è uscito durante l&#39;avvio)</span>`,
			`<span id="ai-state" class="badge">Usa l'AI del negozio</span>`}, nil},
		{assist.StatoLocale{Fase: assist.LocaleGiu, Motivo: "porta occupata"}, []string{`<strong id="ai-local-state" class="badge">giù</strong> <span id="ai-local-reason">(ultimo problema: porta occupata)</span>`}, nil},
		{assist.StatoLocale{Fase: assist.LocaleGiu}, []string{`<strong id="ai-local-state" class="badge">giù</strong> · <a id="ai-local-refresh"`}, []string{"ai-local-reason"}},
	} {
		m.stato = c.stato
		r := b.vai("GET", paginaAssistentePercorso, nil, nil)
		if r.codice != 200 {
			t.Fatalf("%d", r.codice)
		}
		contiene(t, string(c.stato.Fase), r.corpo, c.vuoi...)
		// La spia non dice «Non configurato» (il remoto non salvato) sopra la riga dell'AI del negozio.
		nonContiene(t, string(c.stato.Fase), r.corpo, append(c.nega, "Ollama", "qwen2.5", "11434", "127.0.0.1:1\"", `id="ai-state" class="badge">Non configurato`, "Configurato<")...)
	}
	// La pagina non ha script nuovi per la riga: nessun aggiornamento da solo.
	if r := b.vai("GET", paginaAssistentePercorso, nil, nil); strings.Contains(r.corpo, "setInterval") || strings.Contains(r.corpo, "http-equiv=\"refresh\"") {
		t.Error("la riga si aggiorna da sola")
	}
}

// Senza sidecar la riga non c'è e la pagina è come prima, con i testi nuovi.
func TestAssistenteSenzaAIDelNegozio(t *testing.T) {
	h, _ := facciaConAssistente(t, nil)
	b := titolareDentro(t, h)
	r := b.vai("GET", paginaAssistentePercorso, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	nonContiene(t, "senza sidecar", senzaCSRFDellaPagina(r.corpo), `id="ai-local"`, "AI del negozio:", "Ollama", "qwen2.5", "11434", "vLLM")
	contiene(t, "senza sidecar", r.corpo, template.HTMLEscapeString(introAssistente), template.HTMLEscapeString(testoEstrazione))
	for _, testo := range []string{introAssistente, testoEstrazione} {
		if !strings.Contains(testo, "AI del negozio") {
			t.Errorf("il testo non dice dell'AI del negozio: %q", testo)
		}
	}
	if !strings.Contains(testoEstrazione, "addestrato per GestRip") {
		t.Errorf("il testo non dice del modello addestrato: %q", testoEstrazione)
	}
}

// La prova con l'AI del negozio non pronta: l'esito dice cosa fare; il remoto salvato con la chiave non riceve niente.
func TestAssistenteProvaAIDelNegozioNonPronta(t *testing.T) {
	m := &motoreDiPagina{indirizzo: "http://127.0.0.1:1", stato: assist.StatoLocale{Fase: assist.LocaleInAvvio}}
	h, _ := facciaConAssistenteE(t, nil, func(a *assist.Impostazioni) { a.Locale = m })
	b := titolareNellAssistente(t, h)
	f := modellofinto.Nuovo()
	s := httptest.NewServer(f)
	t.Cleanup(s.Close)
	if r := b.vai("POST", "/settings/assistente/estrazione", moduloAssistente(b, "ai", "endpoint", s.URL, "model", "gestrip-prova", "api_key", chiaveAssistenteProva), nil); r.codice != 302 {
		t.Fatal(r.codice)
	}
	b.vai("GET", paginaAssistentePercorso, nil, nil)
	r := b.vai("POST", "/settings/assistente/prova", moduloAssistente(b, "ai"), nil)
	contiene(t, "in avvio", r.corpo, `<p id="ai-probe" class="assistente-prova text-error">L&#39;AI del negozio si sta avviando: riprova fra un minuto.</p>`)
	m.stato = assist.StatoLocale{Fase: assist.LocaleGiu}
	r = b.vai("POST", "/settings/assistente/prova", moduloAssistente(b, "ai"), nil)
	contiene(t, "giù", r.corpo, `<p id="ai-probe" class="assistente-prova text-error">L&#39;AI del negozio non risponde: riprova fra qualche minuto e, se resta così, chiama chi ti aiuta con GestRip.</p>`)
	if n := len(f.Richieste()); n != 0 {
		t.Errorf("%d richieste al remoto", n)
	}
}

// Il dettato della busta nuova con l'AI del negozio non pronta (slice 201e-1): la frase in rosso sotto la casella, il
// modulo com'era, niente 500 e niente riga d'errore del server (non è un errore del database); il remoto salvato non
// riceve niente. Un testo corto è prima di tutto un testo corto.
func TestDettatoAIDelNegozioNonPronta(t *testing.T) {
	m := &motoreDiPagina{indirizzo: "http://127.0.0.1:1"}
	avvolgiAssistente = func(a Assistente) Assistente { a.(*assist.Impostazioni).Locale = m; return a }
	t.Cleanup(func() { avvolgiAssistente = nil })
	p := nuovoDettato(t, true) // il remoto (modello finto) salvato
	p.semina(t)
	modulo := con(con(bustaProva(p.b), "invio", casuale()), "intake_key", casuale())
	modulo.Set("repair[expected_on]", "2026-12-01")
	atteso := valoriDi(modulo)
	for _, c := range []struct {
		fase             assist.FaseLocale
		testo, messaggio string
	}{
		{assist.LocaleInAvvio, "anello da lucidare per sabato", "⚠ L'AI del negozio si sta avviando: riprova fra un minuto."},
		{assist.LocaleGiu, "anello da lucidare per sabato", "⚠ L'AI del negozio non risponde: riprova fra qualche minuto e, se resta così, chiama chi ti aiuta con GestRip."},
		{assist.LocaleGiu, "  anello  ", "⚠ Testo troppo corto: servono almeno 10 caratteri."},
	} {
		m.stato = assist.StatoLocale{Fase: c.fase}
		r := p.estrai(c.testo, modulo)
		if r.codice != 200 {
			t.Fatalf("%s: %d", c.fase, r.codice)
		}
		if s, rosso := statoDettato(t, r.corpo); s != c.messaggio || !rosso {
			t.Errorf("%s: %q rosso=%v", c.fase, s, rosso)
		}
		if got := valoriModulo(r.corpo); !mappeUguali(got, atteso) {
			t.Errorf("%s: il modulo è cambiato:\n%v\natteso\n%v", c.fase, got, atteso)
		}
	}
	if n := len(p.m.Richieste()); n != 0 {
		t.Errorf("%d richieste al remoto", n)
	}
	if strings.Contains(p.reg.String(), "dettato:") || strings.Contains(p.reg.String(), "level=ERROR") {
		t.Errorf("registro:\n%s", p.reg)
	}
}
