package web

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

var etichette = regexp.MustCompile(`<[^>]*>`)

// testoDi è quello che si legge nella pagina, una riga per blocco.
func testoDi(pagina string) string {
	_, corpo, _ := strings.Cut(pagina, "<body>")
	return strings.TrimSpace(html.UnescapeString(etichette.ReplaceAllString(corpo, "")))
}

// Le parole della pagina, per intero: sono quelle che Stefano ha letto e approvato (C-137, D-277).
func TestPaginaDiBloccoParole(t *testing.T) {
	const apposta = "GestRip si è fermato apposta, per non rischiare di rovinare i dati.\n"
	const nonCancellare = "Riprova\nNon cancellare e non spostare niente. Spegnere e riaccendere più volte non serve.\n"
	const chiama = "Che cosa fare. Chiama chi ti aiuta con GestRip.\n"
	for _, c := range []struct {
		b     Blocco
		vuole string
	}{
		{Blocco{Motivo: BloccoInterrotto, Dettagli: "aggiornamento dalla 1.4 alla 1.5, iniziato il 12 marzo alle 23:00", Comando: "gestrip giornale stato"},
			"GestRip è fermo\nUn aggiornamento, o un'altra operazione sul programma, si è interrotto a metà. Di solito succede quando manca la corrente.\n" +
				apposta + "Che cosa fare. Se è appena mancata la corrente aspetta 20 minuti con il computer acceso: GestRip prova a ripartire da solo. " +
				"Poi premi «Riprova». Se la pagina è ancora questa, chiama chi ti aiuta con GestRip.\n" + nonCancellare +
				"Per chi interviene: aggiornamento dalla 1.4 alla 1.5, iniziato il 12 marzo alle 23:00. Comando: gestrip giornale stato"},
		{Blocco{Motivo: BloccoNonRiuscito, Dettagli: "x", Comando: "c"},
			"GestRip è fermo\nL'ultimo aggiornamento non è riuscito, e GestRip non è potuto tornare da solo alla versione di prima.\n" +
				apposta + chiama + nonCancellare + "Per chi interviene: x. Comando: c"},
		{Blocco{Comando: "c"},
			"GestRip è fermo\nIl file in cui GestRip segna gli aggiornamenti è rovinato: non si può sapere se l'ultimo è finito bene.\n" +
				apposta + chiama + nonCancellare + "Per chi interviene. Comando: c"},
		{Blocco{Motivo: BloccoDatabaseRovinato, Dettagli: "x", Comando: "c"}, // slice 288, D-290
			"GestRip è fermo\nIl database, cioè l'archivio di clienti e riparazioni, risulta rovinato. Può succedere quando manca la corrente.\n" +
				"GestRip si è fermato apposta, per non peggiorare il danno.\n" +
				"Che cosa fare. Chiama chi ti aiuta con GestRip: bisogna rimettere i dati dall'ultimo backup buono. Quello che è stato scritto " +
				"dopo quel backup potrebbe mancare.\n" + nonCancellare + "Per chi interviene: x. Comando: c"},
		{Blocco{Motivo: BloccoDatabaseMancante, Dettagli: "x", Comando: "c"}, // slice 290, C-153, D-293
			"GestRip è fermo\nIl database, cioè l'archivio di clienti e riparazioni, non è al suo posto.\n" + apposta +
				"Che cosa fare. Chiama chi ti aiuta con GestRip: bisogna ritrovarlo o rimettere i dati dall'ultimo backup buono. Quello che è " +
				"stato scritto dopo quel backup potrebbe mancare.\n" + nonCancellare + "Per chi interviene: x. Comando: c"},
		{Blocco{Motivo: BloccoConfigurazioneMancante, Dettagli: "x"}, // slice 292, D-298
			"GestRip è fermo\nIl file con le impostazioni di questo computer non è al suo posto.\n" +
				"GestRip si è fermato apposta: senza quel file non farebbe i backup e i dettati potrebbero uscire dal negozio.\n" +
				"Che cosa fare. Chiama chi ti aiuta con GestRip: bisogna rimettere quel file. I tuoi dati non sono stati toccati.\n" +
				nonCancellare + "Per chi interviene: x"},
	} {
		h, _, err := PagineDiBlocco(c.b)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if s := testoDi(rec.Body.String()); s != c.vuole {
			t.Errorf("motivo %d:\n%s\nvoluto:\n%s", c.b.Motivo, s, c.vuole)
		}
	}
	if testoManutenzione != "Questa pagina è momentaneamente in manutenzione. Riprova più tardi o contatta il negozio.\n" {
		t.Errorf("testo dei clienti: %q", testoManutenzione)
	}
}

// Ogni percorso, con ogni metodo, sulle due facce: 503, niente cache, niente cookie né redirect, corpo mai letto. Ai clienti niente
// dettagli. /healthz non dice mai «ok».
func TestPaginaDiBloccoRispondeATutto(t *testing.T) {
	interna, pubblica, err := PagineDiBlocco(Blocco{Motivo: BloccoInterrotto, Dettagli: "SEGNO-INTERNO", Comando: "gestrip giornale stato"})
	if err != nil {
		t.Fatal(err)
	}
	for nome, h := range map[string]http.Handler{"interna": interna, "pubblica": pubblica} {
		for _, metodo := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE", "PROPFIND"} {
			for _, percorso := range []string{"/", "/login", "/buste", "/r/TOKEN", "/r/TOKEN/email", "/g/x", "/static/app.css", "/assets/app.js",
				"/healthz", "/healthz/", "/%2Fhealthz", "/healthz?x=1", "//", "/../x"} {
				r := httptest.NewRequest(metodo, percorso, nil)
				r.Body, r.ContentLength = corpoVietato{t}, 10
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				k, corpo := rec.Header(), rec.Body.String()
				if rec.Code != http.StatusServiceUnavailable || k.Get("Cache-Control") != "no-store" || k.Get("Set-Cookie") != "" ||
					k.Get("Location") != "" || k.Get("X-Content-Type-Options") != "nosniff" || k.Get("Connection") != "close" || corpo == "ok" {
					t.Errorf("%s %s %s: %d %v", nome, metodo, percorso, rec.Code, k)
				}
				salute := r.URL.Path == "/healthz"
				switch {
				case salute && corpo != "unavailable":
					t.Errorf("%s %s %s: %q", nome, metodo, percorso, corpo)
				case !salute && nome == "pubblica" && (corpo != testoManutenzione || k.Get("Retry-After") == ""):
					t.Errorf("clienti, %s %s: %q %v", metodo, percorso, corpo, k)
				case !salute && nome == "interna" && !strings.Contains(corpo, "SEGNO-INTERNO"):
					t.Errorf("personale, %s %s: %q", metodo, percorso, corpo)
				}
			}
		}
	}
}

// La CSP ammette solo il foglio che c'è davvero nella pagina; niente script, niente file da fuori, e un testo del giornale non
// diventa HTML. L'unico collegamento è «Riprova», alla pagina iniziale.
func TestPaginaDiBloccoChiusa(t *testing.T) {
	h, _, err := PagineDiBlocco(Blocco{Dettagli: `<script>alert(1)</script><img src=x>`, Comando: `gestrip giornale stato -db '/a"b'`})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	corpo := rec.Body.String()
	_, stile, _ := strings.Cut(corpo, "<style>")
	stile, _, _ = strings.Cut(stile, "</style>")
	impronta := sha256.Sum256([]byte(stile))
	if csp := rec.Header().Get("Content-Security-Policy"); stile == "" || csp != "default-src 'none'; style-src 'sha256-"+
		base64.StdEncoding.EncodeToString(impronta[:])+"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'" {
		t.Errorf("CSP %q", csp)
	}
	for _, no := range []string{"<script", "<img", "<link", "src=", "url(", "@import", "http:", "https:", " style=", "<form"} {
		if strings.Contains(strings.ReplaceAll(corpo, "&lt;img src=x&gt;", ""), no) {
			t.Errorf("nella pagina c'è %q", no)
		}
	}
	if strings.Count(corpo, "href=") != 1 || !strings.Contains(corpo, `<a href="/">Riprova</a>`) {
		t.Error("collegamenti inattesi")
	}
}

// Su un server vero la risposta arriva anche se il corpo annunciato non arriva mai.
func TestPaginaDiBloccoNonAspettaIlCorpo(t *testing.T) {
	h, _, err := PagineDiBlocco(Blocco{Comando: "c"})
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(h)
	defer s.Close()
	corpo, fine := io.Pipe()
	defer func() { _ = fine.Close() }()
	r, err := http.NewRequestWithContext(context.Background(), "POST", s.URL+"/buste", corpo)
	if err != nil {
		t.Fatal(err)
	}
	r.ContentLength = 50 << 20
	r.Header.Set("Expect", "100-continue")
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true, ExpectContinueTimeout: 1 << 40}}).Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusServiceUnavailable || !resp.Close {
		t.Errorf("%d, chiusura %v", resp.StatusCode, resp.Close)
	}
}
