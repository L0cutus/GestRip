package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Il token del link della password dimenticata nel banco (slice 174): preso dal messaggio del bot finto, usato solo
// nel percorso dei passi del Go con Telegram, mai nell'uscita del banco (differenze, errori).

const tokenResetFinto = "RESETsinteticoDELbancoRESETsinteticoDELbanc" // 43 caratteri, come un token vero

func testoResetBanco(tok string) string {
	return "🔐 Reset password del titolare\nNegozio: Negozio\n\nLink valido 30 min, monouso:\n" + indirizzoGoTelegram +
		"/reset/" + tok + "\n\nSe non hai richiesto il reset, ignora questo messaggio."
}

// mandaAlBot fa un sendMessage al bot finto, come il Go con Telegram.
func mandaAlBot(t *testing.T, bot *httptest.Server, chat, testo string) {
	t.Helper()
	j, _ := json.Marshal(map[string]string{"chat_id": chat, "text": testo})
	if c, b := chiamaBot(t, bot, "POST", apiBanco+"/sendMessage", string(j)); c != 200 {
		t.Fatalf("sendMessage %d %s", c, b)
	}
}

// goResetFinto è la pagina del reset: registra i percorsi e risponde con il token nel modulo e in un'intestazione.
type goResetFinto struct {
	mu       sync.Mutex
	percorsi []string
}

func (g *goResetFinto) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	g.percorsi = append(g.percorsi, r.URL.Path)
	g.mu.Unlock()
	w.Header().Set("Location", r.URL.Path)
	w.WriteHeader(http.StatusBadRequest)
	_, _ = fmt.Fprintf(w, `<form action="%s"></form>`, r.URL.Path)
}

// inventario: ACC-13, ACC-14
// {token_reset} viene dal link del messaggio del bot finto (la chat del negozio), va nel percorso del passo dopo del
// Go con Telegram e in tutte le risposte (corpo, intestazioni) e nelle differenze diventa di nuovo il segnaposto.
func TestTokenResetDalBotMaiNellUscita(t *testing.T) {
	bot := botDiProva(t)
	g := &goResetFinto{}
	gtg := httptest.NewServer(g)
	defer gtg.Close()
	tg := istanzeTelegram{Go: istanza{"go-telegram", gtg.URL, gtg.Client()}, Bot: istanza{"bot", bot.URL, bot.Client()}}
	mandaAlBot(t, bot, chatNegozioBanco, testoResetBanco(tokenResetFinto))
	sc := scenario{Nome: "r", Istanza: istanzaGoTelegram, ProvaCon: []string{datiSinteticiImport}, Passi: []passo{
		{Metodo: "GET", Percorso: "/_prova/mandati?metodo=sendMessage&chat=" + chatNegozioBanco, Bot: true, SoloGo: "D-166",
			Atteso: map[string]string{"json:ultimo.text": testoResetBanco(segnapostoTokenReset)}},
		// Due attese sbagliate: le differenze stampano corpo e intestazione, con il segnaposto.
		{Metodo: "GET", Percorso: "/reset/{token_reset}", SoloGo: "D-166",
			Atteso: map[string]string{"codice": "400", "testo:<form action=\"/reset/x\">": "presente", "intestazione:location": "/reset/x"}},
	}}
	rap := eseguiScenariTutti([]scenario{sc}, nil, tg.Go, tg.Go, tg, credenziali{}, datiSinteticiImport)
	if len(g.percorsi) != 1 || g.percorsi[0] != "/reset/"+tokenResetFinto {
		t.Fatalf("percorsi del Go %q", g.percorsi)
	}
	if rap.Passi != 2 || rap.Inattese != 2 || len(rap.Errori) != 0 {
		t.Fatalf("rapporto %+v", rap)
	}
	uscita := strings.Join(rap.Righe, "\n")
	if strings.Contains(uscita, tokenResetFinto) || !strings.Contains(uscita, "/reset/{token_reset}") {
		t.Errorf("uscita del banco: %s", uscita)
	}
	// Il messaggio non corrisponde (un altro testo): differenza senza il token, e il passo dopo senza token è un errore.
	mandaAlBot(t, bot, chatNegozioBanco, "altro "+indirizzoGoTelegram+"/reset/"+tokenResetFinto+" altro")
	sc.Passi[1].Atteso = map[string]string{"codice": "400"}
	g.percorsi = nil
	rap = eseguiScenariTutti([]scenario{sc}, nil, tg.Go, tg.Go, tg, credenziali{}, datiSinteticiImport)
	uscita = strings.Join(rap.Righe, "\n") + strings.Join(rap.Errori, "\n")
	if rap.Inattese != 1 || strings.Contains(uscita, tokenResetFinto) {
		t.Errorf("messaggio diverso: %+v", rap)
	}
	// Nessun link nel messaggio: {token_reset} è un errore, senza richiesta al Go.
	mandaAlBot(t, bot, chatNegozioBanco, "nessun link")
	g.percorsi = nil
	rap = eseguiScenariTutti([]scenario{sc}, nil, tg.Go, tg.Go, tg, credenziali{}, datiSinteticiImport)
	if len(rap.Errori) != 1 || !strings.Contains(rap.Errori[0], segnapostoTokenReset) || len(g.percorsi) != 0 {
		t.Errorf("senza link: %+v, percorsi %q", rap, g.percorsi)
	}
}

// inventario: ACC-13
// L'errore del client (che porta l'indirizzo) ha il segnaposto, non il token.
func TestTokenResetNegliErrori(t *testing.T) {
	chiuso := httptest.NewServer(http.NotFoundHandler())
	ic := istanza{"go", chiuso.URL, chiuso.Client()}
	chiuso.Close()
	_, err := chiediCon(ic, passo{Metodo: "GET", Percorso: "/reset/{token_reset}"}, "", credenziali{TokenReset: tokenResetFinto})
	if err == nil || strings.Contains(err.Error(), tokenResetFinto) || !strings.Contains(err.Error(), segnapostoTokenReset) {
		t.Errorf("errore del client: %v", err)
	}
}

// {token_reset} solo nel percorso di un passo del Go in uno scenario go-telegram.
func TestLeggiScenarioTokenReset(t *testing.T) {
	ok := `{"nome":"t","istanza":"go-telegram","prova_con":["sintetici-import"],"passi":[
		{"metodo":"GET","percorso":"/_prova/mandati","bot":true,"solo_go":"D-166","atteso":{"codice":"200"}},
		{"metodo":"POST","percorso":"/reset/{token_reset}","corpo":"a=1","solo_go":"D-166","atteso":{"codice":"302"}}]}`
	if _, err := leggiScenario("ok.json", strings.NewReader(ok)); err != nil {
		t.Fatalf("scenario valido: %v", err)
	}
	for nome, j := range map[string]string{
		"nel corpo":         strings.Replace(ok, `"corpo":"a=1"`, `"corpo":"a={token_reset}"`, 1),
		"in intestazione":   strings.Replace(ok, `"corpo":"a=1"`, `"intestazioni":{"X-A":"{token_reset}"}`, 1),
		"nel bot":           strings.Replace(ok, `"percorso":"/_prova/mandati"`, `"percorso":"/_prova/mandati?t={token_reset}"`, 1),
		"senza go-telegram": `{"nome":"t","passi":[{"metodo":"GET","percorso":"/reset/{token_reset}","solo_go":"D-166","atteso":{"codice":"200"}}]}`,
	} {
		if _, err := leggiScenario(nome+".json", strings.NewReader(j)); err == nil {
			t.Errorf("%s: accettato", nome)
		}
	}
}

// inventario: ACC-13, ACC-14
// Lo scenario del repo: sul Go con Telegram, solo con i dati importati; il link arriva alla chat del negozio con il
// testo dello standalone sull'indirizzo interno del Go con Telegram, poi il reset con la password sintetica di
// sempre (gli scenari dopo accedono come prima) e l'avviso sulla stessa chat, senza link.
func TestScenarioResetTelegramNelRepo(t *testing.T) {
	ss, err := leggiScenari("../../bench/scenari")
	if err != nil {
		t.Fatal(err)
	}
	var s *scenario
	for i := range ss {
		if ss[i].Nome == "reset-telegram" {
			s = &ss[i]
		}
	}
	if s == nil {
		t.Fatal("manca bench/scenari/reset-telegram.json")
	}
	if s.Istanza != istanzaGoTelegram || len(s.ProvaCon) != 1 || s.ProvaCon[0] != datiSinteticiImport || len(s.Passi) != 7 {
		t.Fatalf("scenario %+v", s)
	}
	link, avviso := s.Passi[2], s.Passi[6]
	if !link.Bot || link.Atteso["json:ultimo.text"] != testoResetBanco(segnapostoTokenReset) || link.Atteso["json:ultimo.chat_id"] != chatNegozioBanco {
		t.Errorf("passo del link %+v", link)
	}
	if !avviso.Bot || avviso.Atteso["testo:/reset/"] != "assente" || avviso.Atteso["json:ultimo.chat_id"] != chatNegozioBanco {
		t.Errorf("passo dell'avviso %+v", avviso)
	}
	if p := s.Passi[4]; p.Metodo != "POST" || p.Percorso != "/reset/"+segnapostoTokenReset ||
		!strings.Contains(p.Corpo, "password%5Bpassword%5D={password}&password%5Bpassword_confirmation%5D={password}") {
		t.Errorf("passo del reset %+v", p)
	}
}
