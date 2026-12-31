package assist

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/L0cutus/gestrip/tools/banco/modellofinto"
)

// L'AI del negozio (slice 201e-1, D-197, D-217): con il sidecar dell'estrazione configurato (Impostazioni.Locale)
// l'estrazione va solo a lui, con la chiave vuota e solo verso questa macchina; in avvio o giù è un errore chiaro e
// MAI il remoto. Senza sidecar resta quello di prima: l'indirizzo della pagina. Indirizzi di questa macchina, chiavi
// inventate.

// motoreFinto è un MotoreLocale con lo stato che il test sceglie.
type motoreFinto struct {
	mu        sync.Mutex
	stato     StatoLocale
	indirizzo string
}

func (m *motoreFinto) Stato() StatoLocale {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.stato
}

func (m *motoreFinto) Indirizzo() string { return m.indirizzo }
func (m *motoreFinto) Modello() string   { return "modello-del-catalogo" }

func (m *motoreFinto) metti(f FaseLocale, motivo string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stato = StatoLocale{Fase: f, Motivo: motivo}
}

// localeERemoto: le impostazioni con il remoto salvato (con la chiave) e il sidecar finto nella fase data.
func localeERemoto(t *testing.T, f FaseLocale) (*Impostazioni, *motoreFinto, *modellofinto.Server, *modellofinto.Server) {
	t.Helper()
	i, _ := impostazioniDiProva(t)
	remoto := modelloFintoPerLaPagina(t, i) // indirizzo, modello «gestrip-prova» e chiaveFinta
	locale := modellofinto.Nuovo()
	s := httptest.NewServer(locale)
	t.Cleanup(s.Close)
	m := &motoreFinto{indirizzo: s.URL}
	m.metti(f, "")
	i.Locale = m
	return i, m, remoto, locale
}

func negozioVuoto(context.Context) (Negozio, error) { return Negozio{}, nil }

const dettatoDiProva = "anello in oro da lucidare per sabato"

// inventario: RIP-H-46
// Test obbligatorio della 201e-1: con il sidecar in avvio o giù e il remoto configurato con la chiave, nessuna
// richiesta parte verso il remoto (né verso il locale), per l'estrazione e per la prova; l'errore dice quale dei due.
func TestLocaleNonProntoMaiIlRemoto(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		fase   FaseLocale
		atteso error
	}{{LocaleInAvvio, ErrLocaleInAvvio}, {LocaleGiu, ErrLocaleGiu}, {FaseLocale(""), ErrLocaleGiu}, {FaseLocale("strana"), ErrLocaleGiu}} {
		i, _, remoto, locale := localeERemoto(t, c.fase)
		if _, err := i.EstraiDettato(ctx, dettatoDiProva, negozioVuoto, chi); !errors.Is(err, c.atteso) || !errors.Is(err, ErrLocaleNonPronto) {
			t.Errorf("%q dettato: %v", c.fase, err)
		}
		if _, err := i.Prova(ctx, chi); !errors.Is(err, c.atteso) {
			t.Errorf("%q prova: %v", c.fase, err)
		}
		if n := len(remoto.Richieste()); n != 0 {
			t.Errorf("%q: %d richieste al remoto", c.fase, n)
		}
		if n := len(locale.Richieste()); n != 0 {
			t.Errorf("%q: %d richieste al locale non pronto", c.fase, n)
		}
		// Il riquadro del dettato resta: l'AI c'è, solo non è pronta.
		if ok, err := i.EstrazioneConfigurata(ctx); !ok || err != nil {
			t.Errorf("%q configurata: %v %v", c.fase, ok, err)
		}
	}
}

// inventario: RIP-H-46
// Pronto: la richiesta va al locale, senza chiave (la chiave remota non va mai al locale), con il nome del modello
// del motore; il remoto non riceve niente. L'audit dice motore «locale».
func TestLocaleProntoSenzaChiave(t *testing.T) {
	ctx := context.Background()
	i, _, remoto, locale := localeERemoto(t, LocalePronta)
	e, err := i.EstraiDettato(ctx, dettatoDiProva, negozioVuoto, chi)
	if err != nil || e.Proposta.Descrizione == "" {
		t.Fatalf("dettato %+v %v", e, err)
	}
	if _, err := i.Prova(ctx, chi); err != nil {
		t.Fatalf("prova %v", err)
	}
	r := locale.Richieste()
	if len(r) != 2 {
		t.Fatalf("richieste al locale %d", len(r))
	}
	for _, q := range r {
		if q.Autorizzazione != "" || q.Corpo["model"] != "modello-del-catalogo" {
			t.Errorf("richiesta al locale %+v", q)
		}
	}
	if n := len(remoto.Richieste()); n != 0 {
		t.Errorf("%d richieste al remoto", n)
	}
	if ev := ultimoEvento(t, i.d, "assist.extract"); ev.Dati["motore"] != MotoreLocaleAudit || ev.Esito != "ok" {
		t.Errorf("audit %+v", ev)
	}
}

// Sul locale la connessione è solo verso il loopback (SoloLocale), anche se la copia non è isolata: un motore che desse
// un indirizzo fuori dalla macchina non riceve niente.
func TestLocaleSoloLoopback(t *testing.T) {
	i, m, remoto, locale := localeERemoto(t, LocalePronta)
	vero := risolviNome
	t.Cleanup(func() { risolviNome = vero })
	risolviNome = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("10.0.0.5")}}, nil
	}
	m.indirizzo = "http://localhost:" + m.indirizzo[strings.LastIndex(m.indirizzo, ":")+1:] // dirottato dal risolutore finto
	if _, err := i.Prova(context.Background(), chi); !errors.As(err, new(ErrModello)) {
		t.Errorf("prova verso un locale che esce: %v", err)
	}
	if n := len(remoto.Richieste()) + len(locale.Richieste()); n != 0 {
		t.Errorf("%d richieste arrivate", n)
	}
	c, err := i.estrazione(context.Background())
	if err != nil || !c.soloLocale || c.cfg.Chiave != "" || c.motore != MotoreLocaleAudit {
		t.Errorf("scelta %+v %v", c, err)
	}
}

// Il locale torna pronto dopo un avvio: la stessa Impostazioni passa a lui senza rileggere niente.
func TestLocaleDaAvvioAPronto(t *testing.T) {
	ctx := context.Background()
	i, m, remoto, locale := localeERemoto(t, LocaleInAvvio)
	if _, err := i.Prova(ctx, chi); !errors.Is(err, ErrLocaleInAvvio) {
		t.Fatalf("in avvio: %v", err)
	}
	m.metti(LocalePronta, "")
	if _, err := i.Prova(ctx, chi); err != nil {
		t.Fatalf("pronto: %v", err)
	}
	if len(locale.Richieste()) != 1 || len(remoto.Richieste()) != 0 {
		t.Errorf("locale %d, remoto %d", len(locale.Richieste()), len(remoto.Richieste()))
	}
}

// Senza sidecar tutto come prima: il remoto con la sua chiave, e l'audit dice motore «remoto».
func TestSenzaLocaleComePrima(t *testing.T) {
	ctx := context.Background()
	i, d := impostazioniDiProva(t)
	if ok, err := i.EstrazioneConfigurata(ctx); ok || err != nil {
		t.Errorf("senza niente configurata: %v %v", ok, err)
	}
	if _, err := i.EstraiDettato(ctx, dettatoDiProva, negozioVuoto, chi); err != ErrNonConfigurato {
		t.Errorf("senza niente: %v", err)
	}
	remoto := modelloFintoPerLaPagina(t, i)
	if _, err := i.EstraiDettato(ctx, dettatoDiProva, negozioVuoto, chi); err != nil {
		t.Fatal(err)
	}
	r := remoto.Richieste()
	if len(r) != 1 || r[0].Autorizzazione != "Bearer "+chiaveFinta || r[0].Corpo["model"] != "gestrip-prova" {
		t.Errorf("richieste %+v", r)
	}
	if ev := ultimoEvento(t, d, "assist.extract"); ev.Dati["motore"] != MotoreRemotoAudit {
		t.Errorf("audit %+v", ev)
	}
	p, err := i.Pagina(ctx)
	if err != nil || p.Locale != nil {
		t.Errorf("pagina senza sidecar %+v %v", p, err)
	}
}

// La pagina dice lo stato dell'AI del negozio, con il motivo del motore così com'è (testi fissi del supervisore).
func TestPaginaConLocale(t *testing.T) {
	i, m, _, _ := localeERemoto(t, LocaleGiu)
	m.metti(LocaleGiu, "porta occupata")
	p, err := i.Pagina(context.Background())
	if err != nil || p.Locale == nil || *p.Locale != (StatoLocale{Fase: LocaleGiu, Motivo: "porta occupata"}) {
		t.Errorf("pagina %+v %v", p.Locale, err)
	}
	// Il remoto salvato si vede lo stesso (la pagina mostra quello che è salvato).
	if p.Estrazione.Modello != "gestrip-prova" {
		t.Errorf("estrazione %+v", p.Estrazione)
	}
}

// Le frasi per il negozio: dicono cosa fare, e non sono quella del modello remoto.
func TestMessaggiDelLocale(t *testing.T) {
	avvio, giu := MessaggioDiRifiuto(ErrLocaleInAvvio), MessaggioDiRifiuto(ErrLocaleGiu)
	if avvio != "⚠ L'AI del negozio si sta avviando: riprova fra un minuto." {
		t.Errorf("in avvio: %q", avvio)
	}
	if giu != "⚠ L'AI del negozio non risponde: riprova fra qualche minuto e, se resta così, chiama chi ti aiuta con GestRip." {
		t.Errorf("giù: %q", giu)
	}
	if MessaggioDiRifiuto(fmt.Errorf("x: %w", ErrLocaleGiu)) != giu {
		t.Error("errore avvolto")
	}
	if strings.Contains(ErrLocaleGiu.Error(), "http") || strings.Contains(ErrLocaleInAvvio.Error(), "127.0.0.1") {
		t.Error("errore con un indirizzo")
	}
}

// Prima i rifiuti del testo, poi l'AI del negozio non pronta: un testo corto o lungo lo dice, qualunque sia la fase.
func TestLocaleRifiutiDelTestoPrima(t *testing.T) {
	i, _, remoto, locale := localeERemoto(t, LocaleGiu)
	ctx := context.Background()
	if _, err := i.EstraiDettato(ctx, "  anello ", negozioVuoto, chi); err != ErrTestoCorto {
		t.Errorf("corto: %v", err)
	}
	if _, err := i.EstraiDettato(ctx, strings.Repeat("a", DettatoMassimo+1), negozioVuoto, chi); err != ErrTestoLungo {
		t.Errorf("lungo: %v", err)
	}
	if len(remoto.Richieste())+len(locale.Richieste()) != 0 {
		t.Error("richieste partite")
	}
}
