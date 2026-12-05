package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Il token della vendita sintetica (slice 161, scelta tecnica 3 del piano T4.13): scritto dal passo della vendita in un
// file dell'istanza, montato in sola lettura accanto alle credenziali quando l'istanza è della catena, letto da confronta
// e messo solo nel percorso di {token_vendita}. Mai nell'uscita: risposte ed errori hanno il segnaposto al suo posto.

// inventario: VEN-21
func TestTokenVenditaNelPercorsoMaiNellUscita(t *testing.T) {
	var visto string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visto = r.URL.EscapedPath()
		w.Header().Set("Location", r.URL.Path+"/current")
		_, _ = w.Write([]byte(`<a href="` + r.URL.Path + `/photos/1">foto</a>`))
	}))
	defer s.Close()
	ist := istanza{"go", s.URL, s.Client()}
	cred := credenziali{TokenVendita: tokenVenditaFinto}
	r, err := chiediCon(ist, passo{Metodo: "GET", Percorso: "/w/{token_vendita}"}, "", cred)
	if err != nil || visto != "/w/"+tokenVenditaFinto {
		t.Fatalf("percorso %q, %v", visto, err)
	}
	if r.Corpo != `<a href="/w/{token_vendita}/photos/1">foto</a>` || http.Header(r.Intestazioni).Get("Location") != "/w/{token_vendita}/current" {
		t.Errorf("risposta con il token: %+v", r)
	}
	// Senza il token (istanza senza catena) il passo è un errore che lo dice, senza richiesta.
	visto = ""
	if _, err := chiediCon(ist, passo{Metodo: "GET", Percorso: "/w/{token_vendita}"}, "", credenziali{}); err == nil ||
		!strings.Contains(err.Error(), "{token_vendita} senza il token") || visto != "" {
		t.Errorf("senza token: %v, percorso %q", err, visto)
	}
	// L'errore del client (che porta l'indirizzo) ha il segnaposto.
	chiuso := httptest.NewServer(http.NotFoundHandler())
	ic := istanza{"go", chiuso.URL, chiuso.Client()}
	chiuso.Close()
	if _, err := chiediCon(ic, passo{Metodo: "GET", Percorso: "/w/{token_vendita}"}, "", cred); err == nil ||
		strings.Contains(err.Error(), tokenVenditaFinto) || !strings.Contains(err.Error(), "{token_vendita}") {
		t.Errorf("errore del client: %v", err)
	}
}

// inventario: VEN-21
// leggiTokenVendita vuole la forma di issue_sale e non mette mai il contenuto del file nell'errore.
func TestLeggiTokenVendita(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "token")
	if _, err := leggiTokenVendita(p); err == nil {
		t.Error("file assente accettato")
	}
	for _, x := range []string{"", tokenVenditaFinto[:42], tokenVenditaFinto + "\n", tokenVenditaFinto[:42] + "=", tokenVenditaFinto + "A"} {
		if err := os.WriteFile(p, []byte(x), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := leggiTokenVendita(p); err == nil || (x != "" && strings.Contains(err.Error(), strings.TrimSpace(x))) {
			t.Errorf("%q: %v", x, err)
		}
	}
	if err := os.WriteFile(p, []byte(tokenVenditaFinto), 0o600); err != nil {
		t.Fatal(err)
	}
	if tk, err := leggiTokenVendita(p); err != nil || tk != tokenVenditaFinto {
		t.Errorf("token buono: %q, %v", tk, err)
	}
}

// inventario: VEN-21
// {token_vendita} solo nel percorso e solo in uno scenario con prova_con [sintetici-import].
func TestScenarioConTokenVendita(t *testing.T) {
	buono := `{"nome":"x","prova_con":["sintetici-import"],"passi":[{"metodo":"GET","percorso":"/w/{token_vendita}","confronta":["codice"]}]}`
	if _, err := leggiScenario("x.json", strings.NewReader(buono)); err != nil {
		t.Fatalf("buono rifiutato: %v", err)
	}
	for nome, j := range map[string]string{
		"senza prova_con": `{"nome":"x","passi":[{"metodo":"GET","percorso":"/w/{token_vendita}","confronta":["codice"]}]}`,
		"nel corpo": `{"nome":"x","prova_con":["sintetici-import"],"passi":[{"metodo":"POST","percorso":"/x","corpo":"t={token_vendita}",
			"confronta":["codice"]}]}`,
		"in un'intestazione": `{"nome":"x","prova_con":["sintetici-import"],"passi":[{"metodo":"GET","percorso":"/x",
			"intestazioni":{"X-T":"{token_vendita}"},"confronta":["codice"]}]}`,
	} {
		if _, err := leggiScenario("x.json", strings.NewReader(j)); err == nil {
			t.Errorf("%s: accettato", nome)
		}
	}
}

// inventario: VEN-21
// confronta riceve il file del token in sola lettura in /banco/cred/token_vendita solo con i dati della catena e se il
// passo della vendita l'ha scritto.
func TestComandiEseguiMontanoIlTokenVendita(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GESTRIP_BANCO_RUN", dir)
	n, _ := nomiPer("t0")
	for _, f := range []string{"banco", "dev.json"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("[]"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "scen"), 0o700); err != nil {
		t.Fatal(err)
	}
	monta := ",dst=/banco/cred/token_vendita,readonly"
	conta := func(dati string) int {
		t.Helper()
		cmds, err := comandiEsegui(n, filepath.Join(dir, "banco"), filepath.Join(dir, "scen"), filepath.Join(dir, "dev.json"), "", dati)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(strings.Join(cmds[1], " "), monta)
	}
	if c := conta(datiSinteticiImport); c != 0 {
		t.Errorf("token montato senza il file: %d", c)
	}
	tk := catenaPer(n).tokenVendita
	if err := os.MkdirAll(filepath.Dir(tk), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tk, []byte(tokenVenditaFinto), 0o600); err != nil {
		t.Fatal(err)
	}
	if c := conta(datiSinteticiImport); c != 1 {
		t.Errorf("token montato %d volte con la catena", c)
	}
	if c := conta(""); c != 0 {
		t.Errorf("token montato senza la catena: %d", c)
	}
}
