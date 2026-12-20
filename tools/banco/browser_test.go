package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const scenarioBrowserProva = `{
  "nome": "prova",
  "inventario": ["RIP-S-28"],
  "prova_con": ["sintetici-import"],
  "atteso": {"desktop": {"contatore": "(assente)"}},
  "atteso_dati": {"sintetici-import": {"desktop": {"contatore": "1 / 3"}, "telefono": {"contatore": "1 / 3"}}},
  "da_decidere": [{"campo": "anteprima", "standalone": "true", "go": "false", "motivo": "il Go non ha l'anteprima: domanda aperta"}]
}`

func TestLeggiScenarioBrowser(t *testing.T) {
	s, err := leggiScenarioBrowser("prova.json", strings.NewReader(scenarioBrowserProva))
	if err != nil {
		t.Fatal(err)
	}
	if s.Nome != "prova" || !slices.Equal(s.Inventario, []string{"RIP-S-28"}) || len(s.DaDecidere) != 1 ||
		!slices.Equal(s.ProvaCon, []string{datiSinteticiImport}) || s.DaDecidere[0].Standalone != "true" || s.DaDecidere[0].Go != "false" {
		t.Errorf("scenario = %+v", s)
	}
	if got := attesePerBrowser(s, "desktop", ""); got["contatore"] != "(assente)" || len(got) != 1 {
		t.Errorf("attese senza dati = %v", got)
	}
	if got := attesePerBrowser(s, "desktop", datiSinteticiImport); got["contatore"] != "1 / 3" {
		t.Errorf("attese con i dati = %v", got)
	}
	if got := attesePerBrowser(s, "telefono", ""); len(got) != 0 {
		t.Errorf("attese del telefono senza dati = %v", got)
	}
}

func TestLeggiScenarioBrowserRifiuta(t *testing.T) {
	casi := map[string]string{
		"campo sconosciuto":                    `{"nome":"prova","inventario":[],"passi":[]}`,
		"nome diverso":                         `{"nome":"altro","inventario":[]}`,
		"senza nome":                           `{"inventario":[]}`,
		"vista sconosciuta":                    `{"nome":"prova","atteso":{"tablet":{"a":"b"}}}`,
		"voce malformata":                      `{"nome":"prova","inventario":["rip-s-28"]}`,
		"dati sconosciuti":                     `{"nome":"prova","atteso_dati":{"altri":{"desktop":{"a":"b"}}}}`,
		"campo non valido":                     `{"nome":"prova","atteso":{"desktop":{"A B":"b"}}}`,
		"da decidere vuoto":                    `{"nome":"prova","da_decidere":[{"campo":"anteprima","standalone":"a","go":"b","motivo":""}]}`,
		"da decidere doppio":                   `{"nome":"prova","da_decidere":[{"campo":"a","standalone":"a","go":"b","motivo":"x"},{"campo":"a","standalone":"a","go":"b","motivo":"y"}]}`,
		"atteso da decidere":                   `{"nome":"prova","atteso":{"desktop":{"a":"b"}},"da_decidere":[{"campo":"a","standalone":"a","go":"b","motivo":"x"}]}`,
		"da decidere con attesa solo nei dati": `{"nome":"prova","atteso_dati":{"sintetici-import":{"telefono":{"a":"b"}}},"da_decidere":[{"campo":"a","standalone":"a","go":"b","motivo":"x"}]}`,
		"da decidere senza coppia":             `{"nome":"prova","da_decidere":[{"campo":"a","motivo":"x"}]}`,
		"da decidere coppia uguale":            `{"nome":"prova","da_decidere":[{"campo":"a","standalone":"b","go":"b","motivo":"x"}]}`,
		"prova_con sconosciuto":                `{"nome":"prova","prova_con":["altri"]}`,
		"prova_con vuoto":                      `{"nome":"prova","prova_con":[]}`,
	}
	for nome, j := range casi {
		if _, err := leggiScenarioBrowser("prova.json", strings.NewReader(j)); err == nil {
			t.Errorf("%s: accettato %s", nome, j)
		}
	}
}

func osservazioniProva(sa, gox map[string]map[string]string) uscitaBrowser {
	return uscitaBrowser{Osservazioni: map[string]map[string]map[string]map[string]string{
		"standalone": {"prova": sa}, "go": {"prova": gox}}}
}

func vistaUguale(campi map[string]string) map[string]map[string]string {
	return map[string]map[string]string{"desktop": campi, "telefono": campi}
}

func TestConfrontaBrowser(t *testing.T) {
	s, err := leggiScenarioBrowser("prova.json", strings.NewReader(scenarioBrowserProva))
	if err != nil {
		t.Fatal(err)
	}
	ss := []scenarioBrowser{s}
	base := map[string]string{"contatore": "1 / 3", "anteprima": "true", "esc": "#repair-photos"}
	conGo := func(c, v string) map[string]string {
		m := map[string]string{}
		for k, x := range base {
			m[k] = x
		}
		m[c] = v
		return m
	}

	t.Run("uguali con le attese, solo la differenza da decidere", func(t *testing.T) {
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), vistaUguale(conGo("anteprima", "false"))), nil, datiSinteticiImport)
		if !rap.ok() || rap.Inattese != 0 || rap.DaDecidere != 2 || rap.Passi != 2 || rap.Scenari != 1 {
			t.Fatalf("rapporto = %+v", rap)
		}
		if rap.Verdi["prova"] {
			t.Error("uno scenario con una differenza da decidere non è verde per la copertura")
		}
		if !strings.Contains(strings.Join(rap.Righe, "\n"), "DA DECIDERE") {
			t.Errorf("righe = %v", rap.Righe)
		}
	})
	t.Run("differenza inattesa", func(t *testing.T) {
		gox := vistaUguale(conGo("anteprima", "false"))
		gox["telefono"] = conGo("esc", "#altro")
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), gox), nil, datiSinteticiImport)
		if rap.ok() || rap.Inattese != 1 || rap.DaDecidere != 1 || rap.Verdi["prova"] {
			t.Fatalf("rapporto = %+v", rap)
		}
		righe := strings.Join(rap.Righe, "\n")
		if !strings.Contains(righe, `INATTESA prova[1] esc: standalone "#repair-photos", go "#altro"`) {
			t.Errorf("righe = %s", righe)
		}
	})
	t.Run("un campo che manca da una parte", func(t *testing.T) {
		gox := vistaUguale(conGo("anteprima", "false"))
		gox["desktop"] = map[string]string{"contatore": "1 / 3", "anteprima": "false"}
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), gox), nil, datiSinteticiImport)
		if rap.ok() || !strings.Contains(strings.Join(rap.Righe, "\n"), `esc: standalone "#repair-photos", go "(assente)"`) {
			t.Fatalf("rapporto = %+v", rap)
		}
	})
	t.Run("deviazione approvata", func(t *testing.T) {
		gox := vistaUguale(conGo("anteprima", "false"))
		gox["desktop"] = conGo("esc", "#altro")
		gox["desktop"]["anteprima"] = "false"
		devs := deviazioni{{ID: "D-99", Livello: "browser", Scenario: "prova", Passo: 0, Campo: "esc", Standalone: "#repair-photos", Go: "#altro", Motivo: "prova"}}
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), gox), devs, datiSinteticiImport)
		if !rap.ok() || rap.Attese != 1 || rap.Inattese != 0 {
			t.Fatalf("rapporto = %+v", rap)
		}
		// Una D-xx del livello HTTP non copre il browser.
		devs[0].Livello = ""
		if rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), gox), devs, datiSinteticiImport); rap.ok() {
			t.Fatalf("deviazione HTTP usata dal browser: %+v", rap)
		}
	})
	t.Run("attesa mancata dalle due parti", func(t *testing.T) {
		m := conGo("contatore", "2 / 3")
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(m), vistaUguale(conGo("contatore", "2 / 3"))), nil, datiSinteticiImport)
		if rap.ok() || rap.Inattese != 2 {
			t.Fatalf("rapporto = %+v", rap)
		}
	})
	t.Run("attesa mancata da una parte sola", func(t *testing.T) {
		gox := vistaUguale(conGo("anteprima", "false"))
		gox["desktop"] = conGo("contatore", "2 / 3")
		gox["desktop"]["anteprima"] = "false"
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), gox), nil, datiSinteticiImport)
		righe := strings.Join(rap.Righe, "\n")
		if rap.ok() || rap.Inattese != 2 || !strings.Contains(righe, `INATTESA prova[0] atteso contatore=1 / 3: standalone "1 / 3", go "2 / 3"`) {
			t.Fatalf("l'attesa va controllata su ognuna delle due app: %+v", rap)
		}
	})
	t.Run("le attese seguono i dati", func(t *testing.T) {
		vuoto := map[string]string{"busta-1.errore": "Riparazione non trovata."}
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(vuoto), vistaUguale(vuoto)), nil, "")
		// Sul database vuoto lo scenario non prova niente (prova_con): né verde né rosso.
		if !rap.ok() || rap.Verdi["prova"] || !slices.Equal(rap.NonProvati, []string{"prova"}) {
			t.Fatalf("senza dati: %+v", rap)
		}
		if _, c := rap.Verdi["prova"]; c {
			t.Errorf("uno scenario non provato non ha un esito: %+v", rap.Verdi)
		}
		rap = confrontaBrowser(ss, osservazioniProva(vistaUguale(vuoto), vistaUguale(vuoto)), nil, datiSinteticiImport)
		if rap.ok() {
			t.Fatalf("con i dati l'attesa del contatore manca: %+v", rap)
		}
	})
	t.Run("da decidere con un'altra coppia", func(t *testing.T) {
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), vistaUguale(conGo("anteprima", "forse"))), nil, datiSinteticiImport)
		if rap.ok() || rap.Inattese != 2 || rap.DaDecidere != 0 ||
			!strings.Contains(strings.Join(rap.Righe, "\n"), `INATTESA prova[0] anteprima: standalone "true", go "forse"`) {
			t.Fatalf("una coppia diversa da quella fissata è inattesa: %+v", rap)
		}
	})
	t.Run("da decidere osservato da una parte sola", func(t *testing.T) {
		gox := vistaUguale(map[string]string{"contatore": "1 / 3", "esc": "#repair-photos"})
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), gox), nil, datiSinteticiImport)
		if rap.ok() || rap.Inattese != 2 || len(rap.Errori) != 0 {
			t.Fatalf("un campo mancante da una parte è inatteso, e non è una voce da togliere: %+v", rap)
		}
	})
	t.Run("osservazioni vuote da una parte", func(t *testing.T) {
		gox := vistaUguale(conGo("anteprima", "false"))
		gox["telefono"] = map[string]string{}
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), gox), nil, datiSinteticiImport)
		if rap.ok() || rap.Verdi["prova"] || rap.Passi != 1 {
			t.Fatalf("rapporto = %+v", rap)
		}
	})
	t.Run("errore generale", func(t *testing.T) {
		semplice := []scenarioBrowser{{Nome: "prova"}}
		u := osservazioniProva(vistaUguale(base), vistaUguale(base))
		if rap := confrontaBrowser(semplice, u, nil, datiSinteticiImport); !rap.ok() || !rap.Verdi["prova"] {
			t.Fatalf("senza errori: %+v", rap)
		}
		u.Errori = []string{"accesso desktop go: TimeoutError"}
		rap := confrontaBrowser(semplice, u, nil, datiSinteticiImport)
		if rap.ok() || rap.Verdi["prova"] || !strings.Contains(strings.Join(rap.Errori, "\n"), "accesso desktop go") {
			t.Fatalf("un errore senza scenario è del giro e nessuno scenario è verde: %+v", rap)
		}
	})
	t.Run("da decidere ormai uguale", func(t *testing.T) {
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), vistaUguale(base)), nil, datiSinteticiImport)
		if rap.ok() || !strings.Contains(strings.Join(rap.Errori, "\n"), "anteprima") {
			t.Fatalf("una voce da decidere che non differisce più va tolta: %+v", rap)
		}
	})
	t.Run("vista mancante", func(t *testing.T) {
		sa := vistaUguale(base)
		delete(sa, "telefono")
		rap := confrontaBrowser(ss, osservazioniProva(sa, vistaUguale(conGo("anteprima", "false"))), nil, datiSinteticiImport)
		if rap.ok() || rap.Verdi["prova"] || len(rap.Errori) == 0 {
			t.Fatalf("rapporto = %+v", rap)
		}
	})
	t.Run("errore del browser", func(t *testing.T) {
		u := osservazioniProva(vistaUguale(base), vistaUguale(conGo("anteprima", "false")))
		u.Errori = []string{"prova telefono go (fase tre): TimeoutError: locator.waitFor"}
		rap := confrontaBrowser(ss, u, nil, datiSinteticiImport)
		if rap.ok() || rap.Verdi["prova"] {
			t.Fatalf("rapporto = %+v", rap)
		}
	})
	t.Run("scenario osservato ma sconosciuto", func(t *testing.T) {
		u := osservazioniProva(vistaUguale(base), vistaUguale(conGo("anteprima", "false")))
		u.Osservazioni["go"]["altro"] = vistaUguale(base)
		if rap := confrontaBrowser(ss, u, nil, datiSinteticiImport); rap.ok() {
			t.Fatalf("rapporto = %+v", rap)
		}
	})
	t.Run("dati sconosciuti", func(t *testing.T) {
		rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(base), vistaUguale(base)), nil, "altri")
		if rap.ok() || rap.Passi != 0 || len(rap.Errori) != 1 {
			t.Fatalf("rapporto = %+v", rap)
		}
	})
}

func TestLeggiUscitaBrowserStretta(t *testing.T) {
	if _, err := leggiUscitaBrowser(strings.NewReader(`{"osservazioni":{},"errori":[],"altro":1}`)); err == nil {
		t.Error("campo sconosciuto accettato")
	}
	if _, err := leggiUscitaBrowser(strings.NewReader(`{"osservazioni":{"safari":{}},"errori":[]}`)); err == nil {
		t.Error("app sconosciuta accettata")
	}
	u, err := leggiUscitaBrowser(strings.NewReader(`{"osservazioni":{"standalone":{"prova":{"desktop":{"a":"b"}}}},"errori":["x"]}`))
	if err != nil || u.Osservazioni["standalone"]["prova"]["desktop"]["a"] != "b" || len(u.Errori) != 1 {
		t.Errorf("uscita = %+v, %v", u, err)
	}
}

type esitoProva struct {
	Verde                 bool            `json:"verde"`
	Dati                  string          `json:"dati"`
	Scenari               map[string]bool `json:"scenari"`
	NonProvati            []string        `json:"non_provati"`
	InventarioControllato bool            `json:"inventario_controllato"`
	Browser               struct {
		Verde      bool   `json:"verde"`
		VerdeHTTP  bool   `json:"verde_http"`
		DaDecidere int    `json:"da_decidere"`
		Errore     string `json:"errore"`
	} `json:"browser"`
}

func leggiEsitoProva(t *testing.T, p string) (esitoProva, string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var e esitoProva
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(err)
	}
	return e, string(b)
}

func TestUnisciEsito(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "esito.json")
	if err := os.WriteFile(p, []byte(`{"verde":true,"dati":"sintetici-import","scenari":{"healthz":true},"non_provati":["foto"],"inventario_controllato":true,"quando":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rap := rapporto{Passi: 2, Verdi: map[string]bool{"visualizzatore": true, "caricamento": false}, DaDecidere: 3, NonProvati: []string{"conferme"}}
	if err := unisciEsito(p, rap, datiSinteticiImport); err != nil {
		t.Fatal(err)
	}
	e, b := leggiEsitoProva(t, p)
	if !e.Verde || !e.Scenari["healthz"] || !e.Scenari["visualizzatore"] || e.Scenari["caricamento"] ||
		!e.InventarioControllato || !e.Browser.Verde || e.Browser.DaDecidere != 3 || !slices.Equal(e.NonProvati, []string{"conferme", "foto"}) {
		t.Errorf("esito = %s", b)
	}
	if _, c := e.Scenari["conferme"]; c {
		t.Errorf("scenario non provato con un esito: %s", b)
	}
	// Un browser rosso fa rosso tutto il banco; ripetere un giro con gli stessi nomi va bene.
	rap.Inattese = 1
	if err := unisciEsito(p, rap, datiSinteticiImport); err != nil {
		t.Fatalf("giro ripetuto con gli stessi nomi: %v", err)
	}
	if e, b := leggiEsitoProva(t, p); e.Verde || e.Browser.Verde || !e.Browser.VerdeHTTP {
		t.Errorf("esito = %s", b)
	}
	// Dopo un browser rosso, un browser verde rilegge il verdetto del livello HTTP, non quello di prima.
	rap.Inattese = 0
	if err := unisciEsito(p, rap, datiSinteticiImport); err != nil {
		t.Fatal(err)
	}
	if e, b := leggiEsitoProva(t, p); !e.Verde || !e.Browser.Verde {
		t.Errorf("esito = %s", b)
	}
	// Un nome già usato da uno scenario HTTP non si sovrascrive.
	if err := unisciEsito(p, rapporto{Passi: 1, Verdi: map[string]bool{"healthz": true}}, datiSinteticiImport); err == nil {
		t.Error("nome dello scenario HTTP sovrascritto")
	}
	if err := unisciEsito(p, rapporto{Passi: 1, NonProvati: []string{"foto"}}, datiSinteticiImport); err == nil {
		t.Error("nome di uno scenario HTTP non provato sovrascritto")
	}
	// Dati diversi da quelli del livello HTTP: i due livelli non hanno girato sulla stessa istanza.
	if err := unisciEsito(p, rap, ""); err == nil {
		t.Error("dati diversi accettati")
	}
	// Un livello HTTP rosso resta rosso anche con il browser verde.
	q := filepath.Join(dir, "rosso.json")
	if err := os.WriteFile(q, []byte(`{"verde":false,"dati":"account-seminati","scenari":{"healthz":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := unisciEsito(q, rapporto{Passi: 1, Verdi: map[string]bool{"visualizzatore": true}}, ""); err != nil {
		t.Fatal(err)
	}
	if e, b := leggiEsitoProva(t, q); e.Verde || e.Browser.VerdeHTTP {
		t.Errorf("esito = %s", b)
	}
	// Senza l'esito del livello HTTP non si inventa niente.
	if err := unisciEsito(filepath.Join(dir, "manca.json"), rap, datiSinteticiImport); err == nil {
		t.Error("esito HTTP mancante accettato")
	}
}

// Appena parte il browser l'esito dice «non eseguito» e non è verde: se il giro si ferma a metà,
// non resta un esito verde del solo livello HTTP.
func TestSegnaBrowserNonEseguito(t *testing.T) {
	p := filepath.Join(t.TempDir(), "esito.json")
	if err := os.WriteFile(p, []byte(`{"verde":true,"dati":"sintetici-import","scenari":{"healthz":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := segnaBrowserNonEseguito(p); err != nil {
		t.Fatal(err)
	}
	e, b := leggiEsitoProva(t, p)
	if e.Verde || e.Browser.Verde || e.Browser.Errore != "non eseguito" || !e.Browser.VerdeHTTP || !e.Scenari["healthz"] {
		t.Errorf("esito = %s", b)
	}
	// Il risultato vero lo sovrascrive.
	if err := unisciEsito(p, rapporto{Passi: 1, Verdi: map[string]bool{"visualizzatore": true}}, datiSinteticiImport); err != nil {
		t.Fatal(err)
	}
	if e, b := leggiEsitoProva(t, p); !e.Verde || !e.Browser.Verde || e.Browser.Errore != "" {
		t.Errorf("esito = %s", b)
	}
	if err := segnaBrowserNonEseguito(filepath.Join(t.TempDir(), "manca.json")); err == nil {
		t.Error("esito mancante accettato")
	}
}

func TestComandoBrowser(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GESTRIP_BANCO_RUN", dir)
	n, _ := nomiPer("t0")
	script := filepath.Join(dir, "banco.mjs")
	if err := os.WriteFile(script, []byte("//"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := comandoBrowser(n, script, []string{"visualizzatore", "conferme"}, datiSinteticiImport)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Join(c, " ")
	for _, v := range []string{"run --rm", "--name grgo-t0-browser", "--network grgo-t0-net", "--label grgo=1",
		"--user 1000:1000", "--cap-drop ALL", "--security-opt no-new-privileges:true", "--read-only",
		"--security-opt seccomp=" + filepath.Join(n.dir, "chromium-seccomp.json"),
		"src=" + script + ",dst=/gate/banco.mjs,readonly",
		",dst=/banco/ca.crt,readonly", ",dst=/banco/cred/email,readonly", ",dst=/banco/cred/password,readonly",
		",dst=/banco/cred/dipendente_email,readonly", ",dst=/banco/cred/dipendente_password,readonly",
		"src=" + filepath.Join(n.dir, "esito", "browser") + ",dst=/banco/esito",
		"src=" + filepath.Join(n.dir, "fotocamere") + ",dst=/banco/fotocamere,readonly",
		"--pull never",
		"--env TEST_CA_FILE=/banco/ca.crt", "--env STANDALONE_URL=https://synthetic-t0:8443",
		"--env GO_URL=https://synthetic-t0-go:8443", "--env DATI=sintetici-import",
		"--env SCENARI=visualizzatore,conferme", "--env USCITA=/banco/esito/browser.json"} {
		if !strings.Contains(s, v) {
			t.Errorf("manca %q in %s", v, s)
		}
	}
	if !slices.Contains(suffissiContainer(), "-browser") {
		t.Error("banco giu non toglie il container del browser")
	}
	if c[len(c)-1] != immagineBrowser {
		t.Errorf("l'immagine non è l'ultimo argomento: %v", c)
	}
	for _, v := range []string{" -p ", "--publish", "DEBUG", "sh -c", "--privileged"} {
		if strings.Contains(s, v) {
			t.Errorf("comando non ammesso (%s): %s", v, s)
		}
	}
	// Dei segreti dell'istanza solo le credenziali sintetiche del titolare e del dipendente (lo
	// scenario sfondo, slice 044b): mai le chiavi dello standalone né altro.
	if n := strings.Count(s, "/secrets/"); n != 4 {
		t.Errorf("segreti montati %d, attesi 4 (email e password del titolare e del dipendente): %s", n, s)
	}
	if !strings.Contains(s, "--env MODELLO_URL=http://modello.invalid:8082") {
		t.Errorf("con i dati senza il modello finto: %s", s)
	}
	// Con i dati il Go con l'indirizzo pubblico (slice 153, voce 26): l'indirizzo che banco su gli dà.
	if !strings.Contains(s, "--env GO_TELEGRAM_URL="+indirizzoGoTelegram+" ") || indirizzoGoTelegram != "https://go-telegram.invalid:8443" {
		t.Errorf("con i dati senza il Go con l'indirizzo pubblico: %s", s)
	}
	if c, _ := comandoBrowser(n, script, nil, ""); !strings.Contains(strings.Join(c, " "), "--env DATI= ") || strings.Contains(strings.Join(c, " "), "MODELLO_URL") ||
		strings.Contains(strings.Join(c, " "), "GO_TELEGRAM_URL") {
		t.Errorf("senza dati: %v", c)
	}
	if _, err := comandoBrowser(n, "relativo.mjs", []string{"x"}, ""); err == nil {
		t.Error("script relativo accettato")
	}
	if _, err := comandoBrowser(n, script, []string{"x"}, "altri"); err == nil {
		t.Error("dati sconosciuti accettati")
	}
	if _, err := comandoBrowser(n, script, []string{"a,b"}, ""); err == nil {
		t.Error("nome di scenario con la virgola accettato")
	}
}

// inventario: RIP-S-14, RIP-S-28, RIP-S-29, RIP-S-32, RIP-H-40
// Gli scenari del livello browser (slice 040a e 040b): si leggono, i nomi non si sovrappongono a quelli
// HTTP e ogni voce che toccano ha le sue attese sui dati importati, scritte qui come per gli scenari
// HTTP. Riapri (RIP-S-14) ed Elimina foto (RIP-S-32): «Annulla» nella finestra di data-confirm non
// cambia niente, «OK» fa l'azione. Visualizzatore (RIP-S-28): miniatura, barra, frecce, Esc, dito sul
// telefono, una voce sola nella cronologia. Caricamento (RIP-S-29): invio automatico, «Foto caricata.»
// per 3 s, 3 foto, foto oltre 25 MiB, anteprima e barra di avanzamento (040b). Coda delle foto di
// «Nuova riparazione» (RIP-H-40): scelta, formato, 3 foto, «Rimuovi», due buste di fila con le foto
// che salgono mentre si compila la seconda, la barra, un 422 definitivo, una connessione caduta e
// «Riprova», la conferma prima di ricaricare, le foto di un modulo lasciato che non vanno a un'altra
// busta, l'avviso del QR e un salvataggio rifiutato con le foto che aspettano la busta giusta, l'avviso
// manomesso (chiave diversa: nessuna foto mandata), la prima foto come foto della busta. Dopo un
// caricamento dalla scheda nessuna GET della scheda come documento, nemmeno aprendo e chiudendo il
// visualizzatore e tornando indietro. Su database vuoto ogni busta è «non trovata» dalle due
// parti.
func TestScenariBrowserDelRepo(t *testing.T) {
	ss, err := leggiScenariBrowser(filepath.Join("..", "..", "bench", "browser"))
	if err != nil {
		t.Fatal(err)
	}
	http, err := leggiScenari(filepath.Join("..", "..", "bench", "scenari"))
	if err != nil {
		t.Fatal(err)
	}
	per := map[string]scenarioBrowser{}
	for _, s := range ss {
		per[s.Nome] = s
		for _, h := range http {
			if h.Nome == s.Nome {
				t.Errorf("scenario %q sia HTTP sia browser", s.Nome)
			}
		}
	}
	voci := map[string][]string{"visualizzatore": {"RIP-S-28"}, "conferme": {"RIP-S-14", "RIP-S-32"}, "caricamento": {"RIP-S-29"},
		"coda": {"RIP-H-40"}, "sfondo": {"RIP-H-40"}, "schede": {"RIP-H-40"}, "tentativi": {"RIP-H-40"},
		"firma-riquadro": {"RIP-S-36", "RIP-S-37", "RIP-S-38", "RIP-S-40"}, "pannello-qr": {"RIP-H-23", "RIP-H-24", "RIP-H-25", "RIP-H-26"},
		"lettore-qr": {"RIP-H-22", "RIP-H-27", "RIP-H-28", "ART-09", "ORE-07"}, "riquadro-azioni": {"RIP-H-14", "RIP-H-15", "RIP-H-16", "RIP-H-20"},
		"galleria-home": {"RIP-H-13"},
		"whatsapp":      {"CLI-29", "CLI-30", "CLI-31", "CLI-33", "CLI-34", "CLI-35", "CLI-36", "RIP-H-17", "RIP-S-20", "RIP-S-23"},
		"testi-invii":   {"CLI-37", "CLI-38", "RIP-S-21", "ADM-13"}, "salva-avverti": {"RIP-S-04", "CLI-29"},
		"provider-posta": {"ADM-09", "CLI-52"}, "provider-telegram": {"ADM-10", "CLI-52"},
		"anagrafica-artigiani":  {"ART-01", "ART-02", "ART-03", "ART-04"},
		"anagrafica-oreficerie": {"ORE-01", "ORE-02", "ORE-03"},
		"profilo-negozio":       {"ADM-02"},
		"stima-negozio":         {"ADM-04", "RIP-H-55"},
		"operativita-negozio":   {"ADM-03"},
		"barra-logo":            {"ADM-05"},
		"colori-barra":          {"ADM-06"},
		"lotti-apertura":        {"ORE-04", "ORE-05"},
		"lotti-buste":           {"ORE-06", "ORE-08", "ORE-09"},
		"lotti-invio":           {"ORE-10"},
		"lotti-reinvio":         {"ORE-11", "ORE-12", "ORE-13"},
		"sessioni-consegna":     {"ART-05", "ART-06", "ART-07", "ART-08", "ART-10", "ART-11"},
		"sessioni-rientro":      {"ART-13", "RIP-S-16"},
		"storico-correzioni":    {"ART-16", "ART-17", "ART-18"},
		"consegne-solleciti":    {"ART-20", "ART-21", "ART-22", "RIP-S-17"},
		"sollecito-artigiano":   {"ART-23", "CLI-29"},
		"assistente-salva":      nil,
		"dettato-nuova":         {"RIP-H-42", "RIP-H-43"},
		"dettato-clip":          {"RIP-H-44"}, "dettato-microfono": {"RIP-H-44"},
		"dettato-lotto":         {"RIP-H-48"},
		"raccolta-interruttore": {"RIP-H-49"}, "raccolta-esclusioni": {"RIP-H-49", "RIP-H-50", "ADM-12"}, "messaggio-cliente": {"CLI-12"},
		"domanda-foto": {"RIP-H-29", "RIP-H-40"}, "cestino": {"RIP-S-49", "RIP-S-50", "RIP-S-51", "RIP-S-52", "RIP-S-53"},
		"cestino-durata": {"RIP-S-54", "ADM-14"}, "conservazione-foto": {"RIP-S-56", "ADM-15"},
		"vendite-bozza": {"VEN-04", "VEN-05", "VEN-06", "VEN-07"}, "vendite-foto-bozza": {"VEN-08", "VEN-09", "VEN-10"},
		"vendite-emetti": {"VEN-11", "VEN-12", "VEN-13"}, "vendite-correggi": {"VEN-14"}, "vendite-chiudi": {"VEN-16", "VEN-17"},
		"vendite-revoca-link": {"VEN-26"}, "vendite-pdf": {"VEN-19", "VEN-20"}, "vendite-cestino": {"VEN-18"},
		"vendite-elimina": {"VEN-18"}, "garanzia-pubblica": {"VEN-21", "VEN-22", "VEN-23", "VEN-26"},
		"emergenza-evento": {"ACC-05", "EME-01", "EME-02", "EME-14", "EME-21", "EME-22"},
		"emergenza-riga":   {"EME-05", "EME-07", "EME-22"}, "emergenza-scansione": {"EME-08", "EME-09", "EME-10", "EME-22"},
		"esci-indietro": {"ACC-03", "ACC-04"}, "link-pubblici": {"ORE-14", "ART-23", "CLI-32"}, "assistente-ai-negozio": nil, "assistente-conferma": nil}
	if len(per) != len(voci) {
		t.Errorf("scenari browser = %d, attesi %d", len(per), len(voci))
	}
	for nome, v := range voci {
		if !slices.Equal(per[nome].Inventario, v) {
			t.Errorf("%s: inventario %v, atteso %v", nome, per[nome].Inventario, v)
		}
	}
	attese := map[string]map[string]string{
		"visualizzatore": {"apri.contatore": "1 / 3", "apri.cronologia": "1", "barra-avanti.contatore": "2 / 3",
			"tasto-destra-ultima.contatore": "3 / 3", "tasto-sinistra.contatore": "2 / 3", "esc.hash": "#repair-photos",
			"esc.aperte": "0", "esc.cronologia": "1", "indietro.percorso": "/repairs/1",
			"apri.foto-caricata": "false", "tasto-destra-2.foto-caricata": "true", "tasto-destra-2.foto": "/repairs/1/photos/4"},
		"conferme": {"riapri.annulla.finestra": "confirm: Riaprire questa busta chiusa? Il motivo resta nel registro.",
			"riapri.annulla.modulo": "1", "riapri.annulla.messaggio": "(nessuno)", "riapri.ok.stato": "In lavorazione",
			"riapri.ok.messaggio": "Busta riaperta.", "elimina.annulla.finestra": "confirm: Eliminare la foto?",
			"elimina.annulla.pulsante": "1", "elimina.ok.pulsante": "0", "elimina.ok.messaggio": "Foto eliminata."},
		"caricamento": {"una.messaggio": "Foto caricata.", "seconda.durata": "circa 3 s",
			"seconda.dopo.messaggio": "(nessuno)", "altro.dopo-4s.messaggio": "Foto eliminata.", "altro.sparito": "false",
			"finestre":              "confirm: Eliminare la foto?",
			"cinque.messaggi-visti": "Foto caricata.",
			"grande.errori":         "Foto oltre il limite di 25 MiB.", "grande.foto-in-piu": "0",
			"anteprima": "true", "avanzamento": "true", "una.get-scheda": "0", "seconda.get-scheda": "0",
			"visore.get-scheda": "0"},
		"coda": {"apri.sezione": "true", "formato.errori": "nota-040b.txt: Formato non supportato.",
			"cinque.conteggio": "0", "scelte.conteggio": "3",
			"scelte.anteprime": "Anteprima di uno-040b.png (blob) | Anteprima di rotta-040b.png (blob) | Anteprima di due-040b.png (blob)",
			"salva-1.striscia": "📷 Busta B1: 0/3 foto, N%", "salva-1.barre": "1",
			"esci.striscia":         "📷 Busta B1: 0/3 foto, N%",
			"seconda.striscia-dopo": "❌ Busta B1: 2/3 foto caricate, 1 rifiutata (foto rifiutata). ✕",
			"seconda.percorso-dopo": "/nuova",
			"riprova.striscia":      "❌ Busta B1: 2/3 foto caricate, 1 rifiutata (foto rifiutata). ✕",
			"chiudi.nascosta":       "true",
			"chiave.errori":         "Le foto scelte prima sono state tolte: scegli di nuovo quelle di questa busta.",
			"chiave.striscia":       "(nessuno)",
			"scheda-1.foto":         "Foto (2)", "scheda-1.artigiano": "Artigiano ⛔ | Artigiano ✓",
			"scheda-2.foto": "Foto (1)", "scheda-2.artigiano": "Artigiano ⛔",
			"rifiutate-dal-server": "1", "connessioni-cadute": "1",
			"rifiuto-qr.stato": "1 foto pronta per la busta.", "rifiuto-qr.pulsante": "Genera busta senza QR",
			"rifiuto-nome.errore": "Inserisci il nome del cliente.", "rifiuto-nome.stato": "1 foto pronta per la busta.",
			"rifiuto-nome.foto-mandate": "0", "rifiuto.striscia": "📷 Busta B4: 0/1 foto, N%", "rifiuto.foto-mandate": "1",
			"scheda-4.foto": "Foto (1)", "manomesso.foto-mandate": "0", "manomesso.striscia": "(nessuno)",
			"manomesso-dopo.errori": "(nessuno)", "manomesso-dopo.conteggio": "0", "numeri": "5"},
		// La coda in background (slice 044b, D-58): le foto salgono mentre le pagine cambiano, dopo una
		// ricarica a metà invio senza doppioni, ognuna alla sua busta, e non per un altro utente.
		"sfondo": {"naviga-scelte.conteggio": "4", "naviga.striscia": "📷 Busta B1: 0/4 foto, N%", "naviga.menu": "/audit",
			"naviga.fine": "(nessuno)", "naviga.foto": "Foto (4)", "ricarica.server": "201", "ricarica.fine": "(nessuno)",
			"ricarica.foto": "Foto (2)", "due-buste.foto-prima": "Foto (1)", "due-buste.foto-seconda": "Foto (2)",
			"altro-utente.dipendente-inviate": "0", "altro-utente.dipendente-striscia": "(nessuno)", "altro-utente.foto": "Foto (1)",
			"finestre": "(nessuno)", "numeri": "5", "naviga.server": "201", "scadenza.voci": "0", "scadenza.inviate": "0"},
		// Più schede: una duplicata non toglie le foto della prima; due schede, una sola manda.
		"schede": {"duplicata.seconda.errori": "(nessuno)", "duplicata.prima.stato": "2 foto pronte per la busta.",
			"duplicata.foto": "Foto (2)", "due-schede.invii": "2", "due-schede.doppi": "0", "due-schede.foto": "Foto (2)"},
		// Un errore fisso: 5 tentativi alle loro attese, poi fermo anche cambiando pagina, e «Riprova».
		// Le azioni del riquadro della lista (slice 056): menu, 📌, rapidi con la conferma, «← Indietro».
		"riquadro-azioni": {"menu.stato": "Preventivo", "menu.messaggio": "Stato aggiornato.", "menu.cambia": "0",
			"menu.ritorno.stato": "In lavorazione", "pin.etichetta": "Togli pin", "pin.messaggio": "(nessuno)",
			"pin.tolto.etichetta": "Pinna in cima", "pronta.modulo": "1", "pronta.indietro": "/?stato=in_lavorazione",
			"consegna.annulla.finestra": "confirm: Segnare la busta N come consegnata?", "consegna.annulla.pulsante": "1",
			"consegna.ok.dopo": "/?stato=pronta", "consegna.ok.messaggio": "Stato aggiornato.", "nuova.indietro": "/?stato=pronta"},
		// La galleria della home (slice 057): la foto apre il visualizzatore, «← Indietro» torna alla
		// galleria, le linguette passano dalla lista alla galleria.
		"galleria-home": {"apri.lista": "0", "apri.scelta": "page", "apri.memoria": "/?vista=galleria", "foto.aperte": "1",
			"indietro.dopo": "/?vista=galleria", "linguette.lista.dopo": "/", "linguette.galleria.dopo": "/?vista=galleria"},
		// Il popup «📲 Avvisa cliente» (slice 066): in tutte e due le viste «Invia» registra una riga
		// WhatsApp (le altre attese, per vista, sono in bench/browser/whatsapp.json).
		"whatsapp": {"registro.outgoing-handed-off": "1"},
		// «📲 Salva e avverti cliente» (slice 068): un rifiuto non apre il popup, un salvataggio apre l'avviso
		// di ritiro (le altre attese, per vista, sono in bench/browser/salva-avverti.json).
		"salva-avverti": {"rifiuto.popup": "0", "rifiuto.modulo": "1", "popup.titolo": "📲 Avviso di ritiro"},
		// L'anagrafica degli artigiani (slice 076): nuovo, doppione, nome vuoto, modifica, eliminazioni; alla
		// fine l'anagrafica è com'era (le altre attese, per vista, sono in bench/browser/anagrafica-artigiani.json).
		"anagrafica-artigiani": {"crea.riga": "true", "vuoto.errore": "Il nome è obbligatorio.", "elimina.come-prima": "true",
			"registro.artisan-created": "1", "registro.artisan-deleted": "1"},
		// Le oreficerie clienti (slice 086): nuova, doppione (alla creazione a maiuscole esatte), nome vuoto, modifica
		// (il doppione senza maiuscole), nessun «Elimina»; due righe in più per vista, mai tolte (le altre attese, per
		// vista, sono in bench/browser/anagrafica-oreficerie.json).
		"anagrafica-oreficerie": {"crea.riga": "true", "vuoto.errore": "Il nome è obbligatorio.", "pagina.elimina": "0", "fine.elimina": "0",
			"maiuscole.righe-in-piu": "2", "fine.righe-in-piu": "2", "registro.oreficeria-created": "2", "registro.oreficeria-updated": "1",
			"registro.oreficeria-deleted": "0"},
		// Il profilo del negozio (slice 087): rifiuto con nome e garanzia di soli spazi, campo troppo lungo, codice fiscale non
		// valido, salvataggio, le pagine che lo leggono e, alla fine, il profilo rimesso com'era (le altre attese, per vista,
		// sono in bench/browser/profilo-negozio.json).
		"profilo-negozio": {"pagina.nome": "Negozio", "rifiuto.errori": "Campo obbligatorio. | Campo obbligatorio.", "rifiuto.salvato": "true",
			"lungo.errori": "Troppo lungo (massimo 500 caratteri).", "salva.messaggio": "Impostazioni salvate. I documenti emessi restano invariati.",
			"legge.home-nome": "true", "ripristino.uguale": "true", "ripristino.nome": "Negozio", "registro.shop-profile-updated": "2"},
		// La stima dei tempi nelle impostazioni (slice 102): cinque salvataggi (giorni fuori campo, massimo sotto il minimo, testo
		// che non è un intero, campi vuoti, stima spenta), la stima accesa con la scheda della busta 10 e, alla fine,
		// interruttore e giorni rimessi com'erano (le altre attese, per vista, sono in bench/browser/stima-negozio.json).
		"stima-negozio": {"originale.campi": `{"acceso":false,"min":"7","max":"8"}`, "fuori.campi": `{"acceso":true,"min":"0","max":"90"}`,
			"invertiti.campi": `{"acceso":true,"min":"30","max":"30"}`, "testo.campi": `{"acceso":true,"min":"7","max":"8"}`,
			"accesa.campi": `{"acceso":true,"min":"10","max":"12"}`, "ripristino.uguale": "true", "registro.settings-estimate-updated": "7"},
		// L'operatività della home (slice 169): cinque salvataggi con i valori limite (giorni 0 e 366, «7abc», la casella delle
		// consegnate non mandata, «X» per la galleria) e, alla fine, le impostazioni della semina della home rimesse com'erano
		// (le altre attese, per vista, sono in bench/browser/operativita-negozio.json).
		"operativita-negozio": {"originale.campi": `{"giorni":"12","pronte":true,"consegnate":false,"galleria":"M"}`,
			"zero.campi": `{"giorni":"1","pronte":true,"consegnate":true,"galleria":"S"}`, "oltre.campi": `{"giorni":"365","pronte":true,"consegnate":true,"galleria":"S"}`,
			"testo.campi": `{"giorni":"7","pronte":true,"consegnate":true,"galleria":"S"}`, "mancante.campi": `{"giorni":"20","pronte":true,"consegnate":false,"galleria":"L"}`,
			"galleria-x.campi": `{"giorni":"20","pronte":true,"consegnate":true,"galleria":"M"}`, "ripristino.uguale": "true",
			"registro.settings-operator-updated": "6"},
		// I lotti d'avviso (slice 088): i rifiuti dell'apertura, l'apertura su un'oreficeria dello scenario e la ripresa dello
		// stesso lotto, una riga ready_lot.opened per vista (le altre attese, per vista, sono in bench/browser/lotti-apertura.json).
		"lotti-apertura": {"senza-scelta.errore": "Seleziona un'oreficeria.", "negozio.errore": "Non si può creare un avviso per l'oreficeria principale.",
			"non-trovata.errore": "Oreficeria non trovata.", "apri.percorso": "/ready-lots/L", "riprendi.stesso": "true", "registro.ready-lot-opened": "1"},
		// La pagina del lotto (slice 089): le tre porte dell'aggiunta, «già in questo lotto» come esito, «già avvisata» per la busta
		// avvisata singolarmente, «Rimuovi», il link dalla scheda (le altre attese, per vista, sono in bench/browser/lotti-buste.json).
		"lotti-buste": {"numero.messaggio": "✓ Aggiunta busta #N", "qr.messaggio": "✓ Aggiunta busta #N", "candidata.messaggio": "✓ Aggiunta busta #N",
			"doppia.messaggio": "Busta già in questo lotto.", "doppia.errore": "(nessuno)",
			"avvisata.errore": "Busta già avvisata singolarmente: azzera l'avviso dal dettaglio, poi riprova.", "togli.messaggio": "Busta #N rimossa dal lotto.",
			"scheda.apri": "true", "registro.ready-lot-bag-added": "3", "registro.ready-lot-bag-removed": "1"},
		// Le consegne all'artigiano (slice 077): apertura, aggiunta per etichetta e per QR, «togli» e conferma (le
		// altre attese, per vista, sono in bench/browser/sessioni-consegna.json).
		"sessioni-consegna": {"senza-scelta.errore": "Seleziona un artigiano.", "etichetta.messaggio": "✓ Aggiunta busta #N",
			"etichetta.fuoco": "handover-bag-number", "togli.messaggio": "Busta rimossa dalla consegna.",
			"conferma.percorso": "/?fuori_bottega=1", "conferma.messaggio": "Consegna confermata: 1 busta fuori bottega.",
			"registro.handover-confirmed": "1"},
		// Il rientro dall'artigiano dalla scheda (slice 080): una consegna sua, il riquadro, il rientro con «Fatto»
		// (il predefinito), la consegna chiusa (le altre attese, per vista, sono in bench/browser/sessioni-rientro.json).
		"sessioni-rientro": {"scheda.esito": "fatto", "rientro.finestra": "confirm: Confermare il rientro della busta dall'artigiano?",
			"rientro.messaggio": "Rientro registrato.", "rientro.stato": "Pronta", "rientro.riquadro": "0",
			"sessione.menu": "Incastonatore Sintetico", "registro.repair-returned-from-artisan": "1",
			"registro.repair-status-changed": "0", "rientro.pronta": "(nessuno) → <data>", "fine.artigiano": "—"},
		// Le correzioni dello storico delle consegne (slice 082): «✕ Sgancia» e «✕ Elimina dallo storico» con le
		// domande, su una consegna sua (le altre attese, per vista, sono in bench/browser/storico-correzioni.json).
		"storico-correzioni": {"sgancia.finestra": "confirm: Sganciare la busta <numero> da questa consegna? La busta resta in archivio.",
			"sgancia.messaggio": "Busta sganciata dalla consegna.", "sgancia.buste": "1",
			"elimina.finestra":  "confirm: Eliminare questa consegna dallo storico? Le 1 buste verranno sganciate ma restano in archivio.",
			"elimina.messaggio": "Consegna #N eliminata dallo storico (1 buste sganciate).", "elimina.riga": "0",
			"registro.handover-bag-detached": "1", "registro.handover-deleted": "1", "fine.artigiano": "—"},
		// «🗑 Sposta nel cestino» della scheda (slice 136): una busta sua, la domanda, la busta fuori da ricerca, contatore e
		// scheda, il secondo tocco da una scheda aperta prima (le altre attese, per vista, sono in bench/browser/cestino.json).
		"cestino": {"sposta.finestra": "confirm: Spostare la busta <numero> nel cestino? Resta recuperabile per 30 giorni.",
			"sposta.messaggio": "Busta spostata nel cestino.", "prima.ricerca": "1", "dopo.ricerca": "0", "dopo.lavorazione": "1",
			"dopo.scheda.errore": "Riparazione non trovata.", "di-nuovo.errore": "Busta non spostata nel cestino.",
			"registro.repair-trashed": "1",
			// La pagina /cestino e il ripristino (slice 137): la riga, la domanda, «Ripristinato.», la busta che torna.
			"cestino.riga": "1", "cestino.giorni": "30", "cestino.numero": "<numero>", "cestino.pulsante": "↩ Ripristina",
			"ripristina.finestra": "confirm: Riportare questo elemento fra quelli attivi?", "ripristina.messaggio": "Ripristinato.",
			"ripristina.riga": "0", "ripristina.registro": "1", "tornata.ricerca": "1", "tornata.lavorazione": "0",
			"rimessa.messaggio": "Busta spostata nel cestino.",
			// L'eliminazione definitiva (slice 140): senza pulsante (finestra non scaduta) e il modulo falso rifiutato.
			"cestino.elimina": "(nessuno)", "elimina-falso.errore": "La finestra non è ancora scaduta.", "elimina-falso.riga": "1",
			"elimina-falso.registro": "0"},
		// La bozza di una vendita (slice 150): un rifiuto con quattro errori, una bozza salvata, una modifica rifiutata e una
		// buona, «Elimina bozza» con la domanda, la bozza del dipendente senza «Elimina bozza» tolta dal titolare; nessuna bozza
		// resta (le altre attese, per vista, sono in bench/browser/vendite-bozza.json).
		"vendite-bozza": {"pagina.sezione": "Nuova vendita", "pagina.mesi": "24", "pagina.data-oggi": "true",
			"rifiuto.salvate": "0", "salva.messaggio": "Vendita salvata.", "salva.prezzo-campo": "150,50", "salva.elimina": "1",
			"modifica-rifiuto.errori": "Almeno 0.", "modifica.prezzo": "Prezzo: 99,90 €", "elimina.finestra": "confirm: Eliminare questa bozza?",
			"elimina.messaggio": "(nessuno)", "elimina.cerca": "0 vendite", "dipendente.elimina": "0", "dipendente.pulizia": "0 vendite",
			"registro.sale-draft-created": "2", "registro.sale-draft-updated": "1", "registro.sale-draft-deleted": "2"},
		// Le foto della bozza di una vendita (slice 151): una bozza sua con tre caricamenti buoni (JPEG 320×240), due rifiutati,
		// una rimozione con la domanda e la posizione 1 ripresa; la foto della revisione della vendita sintetica senza
		// «Rimuovi»; la bozza tolta alla fine (le altre attese, per vista, sono in bench/browser/vendite-foto-bozza.json).
		"vendite-foto-bozza": {"bozza.conteggio": "Foto salvate: 0 / 6", "una.messaggio": "Foto salvata.", "una.posizioni": "1",
			"una.foto": "200 image/jpeg 320x240", "non-immagine.errore": "Foto rifiutata: massimo sei immagini valide, solo su bozza salvata.",
			"rimuovi.finestra": "confirm: Rimuovere la foto dalla bozza?", "rimuovi.posizioni": "2", "terza.posizioni": "1,2",
			"pulizia": "0 vendite", "emessa.posizioni": "1", "emessa.rimuovi": "(nessuno)", "emessa.caricamento": "0",
			"registro.sale-photo-added": "3", "registro.sale-photo-removed": "1"},
		// L'emissione (slice 152): le bozze sue con «Emetti dati salvati» e la domanda, per titolare e dipendente. Dalla 153
		// sul Go gira sul Go con l'indirizzo pubblico (SUL_GO_CON_INDIRIZZO, voce 26): l'emissione riuscita si confronta. Le
		// altre attese, per vista, sono in bench/browser/vendite-emetti.json.
		"vendite-emetti": {"bozza.pulsante": "Emetti dati salvati", "bozza.link": "0",
			"emetti.finestra":  "confirm: Emettere i dati salvati? Non saranno modificabili.",
			"emetti.messaggio": "Documento emesso. Conserva subito il link pubblico.", "emetti.errore": "(nessuno)",
			"emetti.link": "Link mostrato una volta: <origine>/w/<token di 43> href=…/w/<token>", "emetti.titolo": "Emessa",
			"emetti.bozza": "0,0,0", "ricarica.link": "0", "ricarica.messaggio": "(nessuno)", "dipendente.pulsanti": "1,0",
			"dipendente.errore": "(nessuno)", "registro.sale-issued": "2"},
		// La correzione (slice 153): la vendita sua emessa, il modulo della correzione, la data fuori dall'anno rifiutata, la
		// correzione riuscita con il link nuovo, la ricarica, il dipendente senza modulo; sul Go con l'indirizzo pubblico. Le
		// altre attese, per vista, sono in bench/browser/vendite-correggi.json.
		"vendite-correggi": {"modulo.pulsante": "1", "modulo.note": "0", "modulo.bozza": "0,0,0",
			"anno.finestra": "confirm: Emettere una nuova revisione immutabile?", "anno.revisioni": "1", "corretta.messaggio": "Documento emesso. Conserva subito il link pubblico.",
			"corretta.link": "Link mostrato una volta: <origine>/w/<token di 43> href=…/w/<token>", "ricarica.link": "0",
			"dipendente.modulo": "0", "registro.sale-issued": "1", "registro.sale-revised": "1"},
		// La chiusura e la riapertura (slice 154): la vendita sua emessa, il modulo della chiusura, la data prima della vendita
		// rifiutata, il rimborso, la riapertura senza motivo e con il motivo, il reso del dipendente; sul Go con l'indirizzo
		// pubblico. Le domande della chiusura sono deviazioni D-139; le altre attese, per vista, in bench/browser/vendite-chiudi.json.
		"vendite-chiudi": {"modulo.operazioni": "return=Reso | refund=Rimborso totale | annul=Annullamento", "modulo.riapertura": "0",
			"prima.errore": "Chiusura non consentita: verifica data e motivo obbligatori.", "prima.titolo": "Emessa",
			"chiusa.messaggio": "Vendita salvata.", "chiusa.titolo": "Rimborsata", "chiusa.moduli": "0,1,0",
			"senza-motivo.errore": "Scrivi il motivo della riapertura.", "senza-motivo.titolo": "Rimborsata",
			"riaperta.finestra": "confirm: Riportare la vendita a emessa?", "riaperta.messaggio": "Vendita riaperta.", "riaperta.titolo": "Emessa",
			"riaperta.moduli": "1,0", "dipendente.operazioni": "return=Reso", "dipendente.titolo": "Reso", "dipendente.moduli": "0,0",
			"registro.sale-issued": "1", "registro.sale-refunded": "1", "registro.sale-returned": "1", "registro.sale-reopened": "1"},
		// La revoca del link di una revisione (slice 155): la vendita sua emessa e corretta, i moduli del titolare (l'avviso solo
		// sulla corrente), il motivo di spazi rifiutato, la revoca della 1, la seconda pagina con «Link già revocato.», il
		// dipendente senza moduli; sul Go con l'indirizzo pubblico. Le altre attese, per vista, in bench/browser/vendite-revoca-link.json.
		"vendite-revoca-link": {"modulo.moduli": "2", "modulo.avvisi": "1=0,2=1", "modulo.campo": "revoke[reason]|2000|true",
			"modulo.nascosto": "uguale", "modulo.pulsante": "Revoca link",
			"modulo.domanda":      "Revocare il link della revisione 1? L'azione non si annulla: il QR già stampato smetterà di aprire il documento.",
			"senza-motivo.errore": "Scrivi il motivo della revoca (al massimo 2000 caratteri).", "senza-motivo.moduli": "2",
			"revocata.messaggio": "Link revocato.", "revocata.riga": "Link revocato il GG/MM/AAAA hh:mm · QR sbagliato banco 155",
			"revocata.moduli": "0,1", "gia-revocata.errore": "Link già revocato.", "gia-revocata.moduli": "0,1",
			"dipendente.moduli": "0", "registro.sale-issued": "1", "registro.sale-revised": "1", "registro.sale-public-access-revoked": "1"},
		// Il cestino delle vendite (slice 158): la vendita sua emessa, «🗑 Sposta nel cestino» (la domanda è la D-138), la
		// vendita fuori da ricerca e scheda, il secondo tocco da una scheda aperta prima, la riga «Vendita» di /cestino (numero e
		// stato sono la D-137), il dipendente senza «↩ Ripristina», il ripristino; sul Go con l'indirizzo pubblico. Le altre
		// attese, per vista, in bench/browser/vendite-cestino.json.
		"vendite-cestino": {"bozza.pulsante": "0", "scheda.pulsante": "🗑 Sposta nel cestino", "sposta.messaggio": "Vendita spostata nel cestino.",
			"di-nuovo.errore": "Vendita non spostata nel cestino.", "dopo.ricerca": "0", "dopo.scheda.errore": "Vendita non trovata.",
			"cestino.riga": "1", "cestino.tipo": "Vendita", "cestino.pulsante": "↩ Ripristina", "cestino.elimina": "(nessuno)",
			"dipendente.riga": "1", "dipendente.pulsante": "(nessuno)", "dipendente.scheda.errore": "Vendita non trovata.",
			"ripristina.finestra": "confirm: Riportare questo elemento fra quelli attivi?", "ripristina.messaggio": "Ripristinato.",
			"ripristina.riga": "0", "tornata.ricerca": "1", "tornata.pulsante": "1",
			"registro.sale-issued": "1", "registro.sale-trashed": "1", "registro.sale-restored": "1"},
		// L'eliminazione definitiva di una vendita (slice 159): la vendita sua (2019) emessa e buttata, nessun pulsante a
		// finestra aperta, il modulo falso dell'eliminazione rifiutato con «La finestra non è ancora scaduta.» (il rifiuto: la
		// riuscita la provano i test Go), il ripristino; sul Go con l'indirizzo pubblico. Le altre attese, per vista, in
		// bench/browser/vendite-elimina.json.
		"vendite-elimina": {"sposta.codice": "V-2019-NNNN", "sposta.messaggio": "Vendita spostata nel cestino.", "cestino.riga": "1",
			"cestino.elimina": "(nessuno)", "elimina-falso.errore": "La finestra non è ancora scaduta.", "elimina-falso.riga": "1",
			"elimina-falso.registro": "0", "ripristina.messaggio": "Ripristinato.", "ripristina.riga": "0",
			"registro.sale-trashed": "1", "registro.sale-restored": "1", "registro.sale-purged": "0"},
		// La pagina della garanzia nel browser (slice 162): la vendita sua (2018) emessa e corretta, la pagina del QR vecchio
		// «sostituita» con il link alla corrente (per forma, mai il token), il link seguito, la revoca della corrente (pagina
		// vecchia senza link, /current e QR revocato rifiutati), chiusura rossa e riapertura verde, cestino e ripristino, una
		// correzione nuova che riapre la /current; sul Go con l'indirizzo pubblico. Le altre attese, per vista, in
		// bench/browser/garanzia-pubblica.json.
		"garanzia-pubblica": {"vecchio.link": "Consulta la versione corrente → /w/<token del QR vecchio>/current", "vecchio.token": "QR vecchio",
			"segui.percorso": "/w/<token del QR vecchio>/current", "segui.sostituita": "(nessuno)", "segui.token": "(nessuno)",
			"revoca.messaggio": "Link revocato.", "dopo-revoca.codice": "200", "dopo-revoca.link": "(nessuno)",
			"dopo-revoca-corrente.codice": "404", "dopo-revoca-corrente.corpo": "Documento non disponibile", "revocato.codice": "404",
			"revocato-corrente.codice": "404", "chiusa.striscia": "❌ Vendita rimborsata — garanzia non attiva",
			"riaperta.striscia": "✅ Garanzia valida fino al 14/03/2028", "nel-cestino.codice": "404", "ripristinata.codice": "200",
			"ricorretta.link": "Consulta la versione corrente → /w/<token del QR vecchio>/current", "ricorretta-corrente.codice": "200"},
		"tentativi": {"errore.tentativi": "5", "errore.attese": "rispettate", "errore.dopo-fermo": "0",
			"errore.striscia": "❌ Busta B1: 0/1 foto caricate, errore 503. Riprova ✕", "riprova.foto": "Foto (1)"},
	}
	for nome, campi := range attese {
		if !slices.Equal(per[nome].ProvaCon, []string{datiSinteticiImport}) {
			t.Errorf("%s: prova_con = %v: sul database vuoto non prova niente", nome, per[nome].ProvaCon)
		}
		for _, vista := range visteBrowser {
			// Nessun errore JavaScript, nessuna risposta 4xx o 5xx, niente fuori dall'origine, con i
			// due dati.
			for _, d := range []string{"", datiSinteticiImport} {
				got := attesePerBrowser(per[nome], vista, d)
				if got["pagina.errori-js"] != "(nessuno)" || got["pagina.risposte-errore"] != "(nessuno)" || got["pagina.fuori-origine"] != "0" {
					t.Errorf("%s %s %q: attese della pagina = %q %q %q", nome, vista, d,
						got["pagina.errori-js"], got["pagina.risposte-errore"], got["pagina.fuori-origine"])
				}
			}
			got := attesePerBrowser(per[nome], vista, datiSinteticiImport)
			for c, v := range campi {
				if got[c] != v {
					t.Errorf("%s %s: %s = %q, atteso %q", nome, vista, c, got[c], v)
				}
			}
			// Su database vuoto la busta non c'è dalle due parti; l'anagrafica degli artigiani è vuota.
			vuoto := attesePerBrowser(per[nome], vista, "")
			if nome == "anagrafica-artigiani" {
				if vuoto["pagina.vuoto"] != "true" || vuoto["pagina.righe"] != "0" {
					t.Errorf("%s %s: senza dati l'anagrafica non è vuota: %v", nome, vista, vuoto)
				}
				continue
			}
			// L'anagrafica delle oreficerie (slice 086) è come quella degli artigiani: sul vuoto solo la pagina, senza righe.
			if nome == "anagrafica-oreficerie" {
				if vuoto["pagina.vuoto"] != "true" || vuoto["pagina.righe"] != "0" || vuoto["pagina.negozio"] != "false" {
					t.Errorf("%s %s: senza dati l'anagrafica non è vuota: %v", nome, vista, vuoto)
				}
				continue
			}
			// Il profilo del negozio (slice 087) sul vuoto guarda solo la pagina: senza un profilo salvare ne crea uno, che non si
			// può rimettere come prima.
			if nome == "profilo-negozio" {
				if vuoto["pagina.titolo"] != "Impostazioni del negozio" || vuoto["pagina.sezione"] != "Profilo negozio" || vuoto["pagina.pulsante"] != "Salva impostazioni" ||
					vuoto["salva.messaggio"] != "" || vuoto["ripristino.uguale"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// La bozza di una vendita (slice 150) sul vuoto guarda solo la pagina /sales/nuova: niente bozze create.
			if nome == "vendite-bozza" {
				if vuoto["pagina.sezione"] != "Nuova vendita" || vuoto["pagina.pulsante"] != "Salva bozza" || vuoto["salva.messaggio"] != "" ||
					vuoto["registro.sale-draft-created"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// Le foto di una vendita (slice 151) sul vuoto guardano solo /sales/nuova: niente bozze create.
			if nome == "vendite-foto-bozza" {
				if vuoto["pagina.griglia"] != "0" || vuoto["pagina.caricamento"] != "0" || vuoto["una.messaggio"] != "" ||
					vuoto["registro.sale-photo-added"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// L'emissione (slice 152) sul vuoto guarda solo /sales/nuova: niente bozze create né emesse.
			if nome == "vendite-emetti" {
				if vuoto["pagina.pulsante"] != "0" || vuoto["emetti.messaggio"] != "" || vuoto["registro.sale-issued"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// La correzione (slice 153) sul vuoto guarda solo /sales/nuova: niente vendite create, emesse o corrette.
			if nome == "vendite-correggi" {
				if vuoto["pagina.pulsante"] != "0" || vuoto["corretta.messaggio"] != "" || vuoto["registro.sale-revised"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// La chiusura (slice 154) sul vuoto guarda solo /sales/nuova: niente vendite create, emesse o chiuse.
			if nome == "vendite-chiudi" {
				if vuoto["pagina.chiusura"] != "0" || vuoto["chiusa.messaggio"] != "" || vuoto["registro.sale-reopened"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// La revoca (slice 155) sul vuoto guarda solo /sales/nuova: niente vendite create, emesse, corrette o revocate.
			if nome == "vendite-revoca-link" {
				if vuoto["pagina.revoca"] != "0" || vuoto["revocata.messaggio"] != "" || vuoto["registro.sale-public-access-revoked"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// La pagina della garanzia (slice 162) sul vuoto guarda solo il rifiuto della /current di un token inventato: niente
			// vendite create, emesse o corrette.
			if nome == "garanzia-pubblica" {
				if vuoto["vuoto.codice"] != "404" || vuoto["vuoto.corpo"] != "Documento non disponibile" || vuoto["emetti.messaggio"] != "" ||
					vuoto["vecchio.codice"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo il rifiuto: %v", nome, vista, vuoto)
				}
				continue
			}
			// L'eliminazione di una vendita (slice 159) sul vuoto guarda solo /cestino: niente vendite create, buttate o eliminate.
			if nome == "vendite-elimina" {
				if vuoto["pagina.elimina"] != "0" || vuoto["sposta.messaggio"] != "" || vuoto["elimina-falso.errore"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// Il cestino delle vendite (slice 158) sul vuoto guarda solo /sales/nuova: niente vendite create, spostate o ripristinate.
			if nome == "vendite-cestino" {
				if vuoto["pagina.cestino"] != "0" || vuoto["sposta.messaggio"] != "" || vuoto["registro.sale-trashed"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// La stima dei tempi (slice 102) sul vuoto guarda solo la pagina: senza dati non c'è niente da cambiare e rimettere.
			if nome == "stima-negozio" {
				if vuoto["pagina.titolo"] != "Impostazioni del negozio" || vuoto["pagina.sezione"] != "Stima tempi" || vuoto["pagina.pulsante"] != "Salva stima tempi" ||
					vuoto["fuori.campi"] != "" || vuoto["ripristino.uguale"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// L'operatività (slice 169) sul vuoto guarda solo la pagina: salvare scriverebbe le quattro righe, che non si tolgono.
			if nome == "operativita-negozio" {
				if vuoto["pagina.titolo"] != "Impostazioni del negozio" || vuoto["pagina.opzioni"] != "S:Piccole | M:Medie | L:Grandi" ||
					vuoto["zero.campi"] != "" || vuoto["ripristino.uguale"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// sessioni-rientro (slice 080) crea la sua busta: sul vuoto guarda solo la lista delle consegne.
			if nome == "sessioni-rientro" {
				if vuoto["vuoto.nessuno"] != "Nessun artigiano in anagrafica. Aggiungine uno" {
					t.Errorf("%s %s: senza dati la lista delle consegne non è vuota: %v", nome, vista, vuoto)
				}
				continue
			}
			// storico-correzioni (slice 082) crea i suoi dati: sul vuoto guarda solo l'elenco dello storico.
			if nome == "storico-correzioni" {
				if vuoto["vuoto.elenco"] != "Nessuna consegna trovata." {
					t.Errorf("%s %s: senza dati lo storico non è vuoto: %v", nome, vista, vuoto)
				}
				continue
			}
			// lotti-apertura (slice 088) sul vuoto guarda solo la pagina: nessuna oreficeria, nessun lotto.
			if nome == "lotti-apertura" {
				if vuoto["pagina.nessuna"] != "Nessuna oreficeria in anagrafica. Aggiungine una." || vuoto["pagina.vuoto"] != "Nessun lotto aperto oggi." || vuoto["registro.ready-lot-opened"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo la pagina: %v", nome, vista, vuoto)
				}
				continue
			}
			// lotti-buste (slice 089) sul vuoto guarda solo un lotto che non c'è: si torna alla lista con «Lotto non trovato.».
			if nome == "lotti-buste" {
				if vuoto["vuoto.percorso"] != "/ready-lots" || vuoto["vuoto.errore"] != "Lotto non trovato." || vuoto["registro.ready-lot-bag-added"] != "" {
					t.Errorf("%s %s: senza dati lo scenario non guarda solo il lotto che non c'è: %v", nome, vista, vuoto)
				}
				continue
			}
			if nome == "sessioni-consegna" {
				if vuoto["pagina.nessuno"] != "Nessun artigiano in anagrafica. Aggiungine uno" || vuoto["pagina.menu"] != "— scegli —" {
					t.Errorf("%s %s: senza dati il menu degli artigiani non è vuoto: %v", nome, vista, vuoto)
				}
				continue
			}
			trovato := false
			for c, v := range vuoto {
				if strings.HasSuffix(c, ".errore") && v == "Riparazione non trovata." {
					trovato = true
				}
			}
			if !trovato {
				t.Errorf("%s %s: senza dati manca «Riparazione non trovata.»: %v", nome, vista, vuoto)
			}
		}
	}
	if got := attesePerBrowser(per["visualizzatore"], "telefono", datiSinteticiImport); got["dito-sinistra.contatore"] == "" || got["dito-corto.contatore"] == "" {
		t.Errorf("visualizzatore sul telefono senza le attese dello scorrimento: %v", got)
	}
	if len(per["caricamento"].SoloGo) != 1 || per["caricamento"].SoloGo[0].Campo != "pagina.risposte-errore" ||
		len(per["visualizzatore"].SoloGo)+len(per["conferme"].SoloGo)+len(per["coda"].SoloGo)+len(per["schede"].SoloGo) != 0 ||
		len(per["tentativi"].SoloGo) != 3 {
		t.Errorf("solo_go: solo pagina.risposte-errore di caricamento: %+v %+v %+v %+v", per["caricamento"].SoloGo,
			per["visualizzatore"].SoloGo, per["conferme"].SoloGo, per["coda"].SoloGo)
	}
	// Nello scenario sfondo sono solo del Go le foto salite e le finestre: lo standalone perde la coda
	// a ogni pagina caricata da capo (D-58).
	var soloSfondo []string
	for _, g := range per["sfondo"].SoloGo {
		soloSfondo = append(soloSfondo, g.Campo)
		if !strings.Contains(g.Motivo, "D-58") {
			t.Errorf("sfondo: solo_go %s senza D-58 nel motivo", g.Campo)
		}
	}
	if !slices.Equal(soloSfondo, []string{"naviga.foto", "ricarica.foto", "due-buste.foto-prima", "due-buste.foto-seconda", "altro-utente.foto", "finestre", "scadenza.voci"}) {
		t.Errorf("sfondo: solo_go %q", soloSfondo)
	}
	// Il «da decidere» di caricamento (domanda 18) è approvato come D-54 (Stefano, 03/11/2026) ed è
	// diventato una deviazione del livello browser, per desktop e telefono: nessun «da decidere» resta.
	for nome, sc := range per {
		if len(sc.DaDecidere) != 0 {
			t.Errorf("%s: da decidere %+v", nome, sc.DaDecidere)
		}
	}
	f, err := os.Open("../../bench/deviazioni.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	devs, err := leggiDeviazioni(f)
	if err != nil {
		t.Fatal(err)
	}
	// D-58 e D-59 (slice 044b), uguali per desktop e telefono. D-54 (l'avviso che nello standalone
	// sparisce dopo 0,2 s con 3 foto) non si vede più: con 5 foto l'avviso resta dalle due parti.
	var browser []string
	for _, d := range devs.delLivello(livelloBrowser) {
		browser = append(browser, fmt.Sprintf("%s %s[%d] %s=%s/%s", d.ID, d.Scenario, d.Passo, d.Campo, d.Standalone, d.Go))
	}
	var deviazioniAttese []string
	// In «Nuova riparazione» (coda e sfondo) il Go dice «per pulsante» (slice 055d, punto 1 della 049).
	m2, m4, mp := "Massimo 2 foto per volta.", "Massimo 4 foto per volta.", "Massimo 4 foto per pulsante."
	for _, x := range [][5]string{
		{"D-59", "caricamento", "cinque.foto-in-piu", "2", "4"}, {"D-59", "caricamento", "cinque.errori-visti", m2, m4},
		{"D-59", "caricamento", "cinque.errori-finali", m2, m4}, {"D-59", "coda", "cinque.errori", m2, mp},
		// D-58 (slice 055d): il conto alla rovescia accanto a «Riprova».
		{"D-58", "coda", "salva-2.striscia", "❌ Busta B1: 2/3 foto caricate, 1 rifiutata (foto rifiutata). ✕ | ❌ Busta B2: 0/1 foto caricate, connessione assente. Riprova ✕",
			"❌ Busta B1: 2/3 foto caricate, 1 rifiutata (foto rifiutata). ✕ | ❌ Busta B2: 0/1 foto caricate, connessione assente. Riprova nuovo tentativo tra N s… ✕"},
		{"D-58", "coda", "esci.finestre", "beforeunload", "(nessuno)"}, {"D-58", "coda", "finestre", "beforeunload", "(nessuno)"},
		{"D-59", "sfondo", "cinque.errori", m2, mp}, {"D-59", "sfondo", "quattro.stato", "(nessuno)", "4 foto pronte per la busta."},
		{"D-59", "sfondo", "quattro.errori", m2, "(nessuno)"}, {"D-59", "sfondo", "quattro.conteggio", "0", "4"},
		{"D-59", "sfondo", "limite-tolte.errori", m2, "(nessuno)"},
		// D-64 (slice 053): il messaggio dopo il salvataggio, «Busta 0045/26 salvata».
		{"D-64", "coda", "salva-1.messaggio", "Riparazione B1 creata.", "Busta B1 salvata"},
		{"D-64", "coda", "chiave.messaggio", "Riparazione B3 creata.", "Busta B3 salvata"},
	} {
		for p := range 2 {
			deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("%s %s[%d] %s=%s/%s", x[0], x[1], p, x[2], x[3], x[4]))
		}
	}
	// D-64 (slice 058): il titolo della pagina della firma, sulla 2/26 (desktop) e sulla 6/26 (telefono).
	for p, n := range []string{"2/26", "6/26"} {
		// Dalla slice 063 con la campanella «(1) » davanti nel Go; lo standalone ce l'ha o no secondo il momento.
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-64 firma-riquadro[%d] pagina.titolo=Firma busta #%s · Laboratorio/(1) Firma busta N. %s · Laboratorio", p, n, n),
			fmt.Sprintf("D-64 firma-riquadro[%d] pagina.titolo=(1) Firma busta #%s · Laboratorio/(1) Firma busta N. %s · Laboratorio", p, n, n))
	}
	// D-88 (slice 076, banco s076p): dopo «+ Aggiungi» riuscito lo standalone lascia il nome scritto nel campo, il
	// Go svuota il modulo.
	for p, v := range []string{"desktop", "telefono"} {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf(`D-88 anagrafica-artigiani[%d] crea.campo-nome="  Artigiano Banco %s  "/""`, p, v))
	}
	// D-88 estesa a ORE-02 (slice 086, approvata da Stefano il 16/11/2026): lo stesso per le oreficerie.
	for p, v := range []string{"desktop", "telefono"} {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf(`D-88 anagrafica-oreficerie[%d] crea.campo-nome="  Zz Banco 086 %s  "/""`, p, v))
	}
	// D-93 (slice 087, approvata da Stefano il 16/11/2026): dopo un rifiuto per nome o garanzia di soli spazi lo
	// standalone lascia «   » nei campi, il Go li svuota.
	for p := range 2 {
		for _, c := range []string{"rifiuto.campo-nome", "rifiuto.campo-garanzia"} {
			deviazioniAttese = append(deviazioniAttese, fmt.Sprintf(`D-93 profilo-negozio[%d] %s="   "/""`, p, c))
		}
	}
	// D-97 (slice 087, correzione del 17/11/2026): l'etichetta del campo della città è «Città» nel Go, «Citta» nello
	// standalone; la riga sta sull'elenco delle etichette della pagina, nelle due viste.
	const etichette = "Nome negozio | Sottotitolo | Ragione sociale | Identificativo fiscale | Codice fiscale (vuoto = uguale alla P.IVA) | Indirizzo | CAP | %s | Provincia | Telefono | Email | Email vendite | Orari (nei messaggi al cliente) | Instagram | Facebook | Blog o sito | Condizioni di garanzia"
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-97 profilo-negozio[%d] pagina.etichette=%s/%s", p, fmt.Sprintf(etichette, "Citta"), fmt.Sprintf(etichette, "Città")))
	}
	// D-99 (slice 091, Stefano 17/11/2026): il rifiuto dell'invio del lotto per una busta nomina il numero visibile nel Go
	// («#N» nello scenario), l'id nello standalone («#ID»), nelle due viste.
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-99 lotti-invio[%d] rifiuto.errore=Busta #ID: non è più pronta. Niente è partito./Busta #N: non è più pronta. Niente è partito.", p))
	}
	// D-18 e D-20 (slice 108): dopo l'estrazione sul PC il Go calcola la consegna dalla frase «c» e mette busta e acconto
	// nelle note per il cliente; lo standalone li prende dai campi della risposta.
	deviazioniAttese = append(deviazioniAttese, "D-18 dettato-nuova[0] estratto.consegna=(vuota)/oggi+14",
		"D-20 dettato-nuova[0] estratto.note=anche pulizia/Busta 31 — Acconto 20 € — anche pulizia")
	// D-25 (slice 110): la clip del microfono, webm nello standalone, WAV mono a 16 kHz con il tono del microfono finto nel Go.
	deviazioniAttese = append(deviazioniAttese, "D-25 dettato-microfono[0] detta.clip=audio/webm/audio/wav, PCM 16000 Hz, 1 canale, 16 bit, tono di 440 Hz circa")
	// D-109 (slice 114): nel Go gli esiti dell'esclusione dalla raccolta nominano il numero visibile (mascherato).
	deviazioniAttese = append(deviazioniAttese,
		"D-109 raccolta-esclusioni[0] busta.messaggio=Busta esclusa: il suo dettato è stato cancellato. / (nessuno)/Busta N. <numero> esclusa: il suo dettato è stato cancellato. / (nessuno)",
		"D-109 raccolta-esclusioni[0] di-nuovo.messaggio=(nessuno) / Questa busta non ha un dettato raccolto./(nessuno) / La busta N. <numero> non ha un dettato raccolto.",
		"D-109 raccolta-esclusioni[0] senza-dettato.messaggio=(nessuno) / Questa busta non ha un dettato raccolto./(nessuno) / La busta N. <numero> non ha un dettato raccolto.",
		"D-109 raccolta-esclusioni[0] cliente.messaggio=Cliente escluso: cancellati 0 dettati; le sue buste future non saranno raccolte. / (nessuno)/Cliente della busta N. <numero> escluso: cancellati 0 dettati; le sue buste future non saranno raccolte. / (nessuno)")
	// D-97 estesa e D-142 (slice 150, Stefano 03/12/2026): nella bozza di una vendita l'etichetta della città è «Città» nel Go,
	// e l'anno oltre il 9987 ha il messaggio italiano (lo standalone quello inglese, fuori dal suo catalogo), nelle due viste.
	const etichetteVendita = "Data vendita | Canale | Articolo | Nome acquirente | Matricola | Prezzo (€) | Garanzia in mesi | Indirizzo | CAP | %s | Provincia | Email | Telefono | Identificativo fiscale | Note interne"
	const erroriVendita = "%s | Campo obbligatorio. | Prezzo non valido: scrivi l'importo in euro, per esempio 150 oppure 150,50. | Al massimo 120. | Troppo lungo (massimo 20 caratteri)."
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese,
			fmt.Sprintf("D-97 vendite-bozza[%d] pagina.etichette=%s/%s", p, fmt.Sprintf(etichetteVendita, "Citta"), fmt.Sprintf(etichetteVendita, "Città")))
	}
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-142 vendite-bozza[%d] rifiuto.errori=%s/%s", p,
			fmt.Sprintf(erroriVendita, "is outside the supported range"), fmt.Sprintf(erroriVendita, "Data fuori dall'intervallo consentito (al massimo il 31/12/9987).")))
	}
	// D-144 (slice 151, Stefano 03/12/2026): gli errori del caricamento delle foto di una vendita con le frasi della busta.
	for _, c := range []string{"formato.errori=Caricamento non valido: not_accepted/Formato non supportato.",
		"due-file.errori=Caricamento non valido: too_many_files/Una foto per volta."} {
		for p := range 2 {
			deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-144 vendite-foto-bozza[%d] %s", p, c))
		}
	}
	// D-148 (slice 153, Stefano 04/12/2026): la data fuori dall'anno del documento in una correzione; lo standalone non
	// disegna l'errore (changeset senza azione), il Go lo mostra sotto il campo.
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-148 vendite-correggi[%d] anno.errori=(nessuno)/Deve restare nell'anno del documento.", p))
	}
	// D-139 (slice 154, Stefano 03/12/2026, risposta H): la domanda della chiusura di una vendita, che si può riaprire.
	for _, c := range []string{"prima", "chiusa", "dipendente"} {
		for p := range 2 {
			deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-139 vendite-chiudi[%d] %s.finestra=confirm: Confermare la chiusura definitiva?/confirm: Confermare la chiusura?", p, c))
		}
	}
	// D-138 e D-137 (slice 158, Stefano 03/12/2026, risposte D e C): la domanda dello spostamento di una vendita nel cestino
	// con la conseguenza per il QR; nella pagina del cestino il numero davanti alla descrizione e lo stato in italiano.
	for p := range 2 {
		for _, c := range []string{"sposta", "di-nuovo"} {
			deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-138 vendite-cestino[%d] %s.finestra=confirm: Spostare questa vendita nel cestino? Resta recuperabile./confirm: Spostare questa vendita nel cestino? Resta recuperabile. Finché resta nel cestino il QR del pacco non apre la garanzia.", p, c))
		}
	}
	for p, v := range []string{"desktop", "telefono"} {
		for _, k := range []string{"cestino", "dipendente"} {
			deviazioniAttese = append(deviazioniAttese,
				fmt.Sprintf("D-137 vendite-cestino[%d] %s.etichetta=Anello banco 158 %s/V-2020-%04d · Anello banco 158 %s", p, k, v, p+1, v),
				fmt.Sprintf("D-137 vendite-cestino[%d] %s.stato=issued/Emessa", p, k))
		}
	}
	// D-159 (slice 167, Stefano 05/12/2026, risposta A del piano T4.13): l'avviso sopra «Revoca link» della corrente a parole.
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-159 vendite-revoca-link[%d] modulo.avviso=%s/%s", p,
			"È la revisione corrente: revocandola smettono di funzionare anche le pagine «versione aggiornata» (/w/…/current) dei QR di questa vendita, finché non ne emetti una nuova revisione, e i vecchi QR /g/.",
			avvisoRevocaCorrenteD159))
	}
	// D-164 (slice 169, Stefano 07/12/2026, risposta C del piano T4.15): gli accenti della sezione «Operatività».
	const fraseOperativita = "I due interruttori tolgono le righe dalla home soltanto quando non %s attivo nessun filtro. I contatori restano sempre completi, e seguire una card li riporta in lista."
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-164 operativita-negozio[%d] pagina.sezione=Operativita/Operatività", p),
			fmt.Sprintf("D-164 operativita-negozio[%d] pagina.frase=%s/%s", p, fmt.Sprintf(fraseOperativita, "e'"), fmt.Sprintf(fraseOperativita, "è")),
			fmt.Sprintf("D-164 operativita-negozio[%d] pagina.pulsante=Salva operativita/Salva operatività", p),
			fmt.Sprintf("D-164 operativita-negozio[%d] zero.messaggio=Impostazioni di operativita salvate./Impostazioni di operatività salvate.", p))
	}
	// D-178 e D-177 (slice 181, Stefano 08/12/2026, risposte H e G del piano T4.14): il motivo predefinito dell'evento
	// d'emergenza e la conferma della chiusura.
	const (
		confermaChiusuraStandalone = "confirm: Chiudere l'evento d'emergenza? Checklist: ✓ Hai scaricato il pacchetto completo (PDF+CSV) da firmare? ✓ Sei pronto a trasmettere i corrispettivi su portale AdE? Dopo la chiusura non potrai aggiungere altre righe."
		confermaChiusuraGo         = "confirm: Chiudere l'evento d'emergenza? Dopo la chiusura non potrai aggiungere altre righe. Poi scarica il pacchetto completo (PDF+CSV) dallo storico, firmalo e trasmetti i corrispettivi sul portale AdE."
	)
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese,
			fmt.Sprintf("D-178 emergenza-evento[%d] pagina.motivo=Billy non disponibile/Registratore telematico non disponibile", p),
			fmt.Sprintf("D-178 emergenza-evento[%d] indice.motivo=Billy non disponibile/Registratore telematico non disponibile", p),
			fmt.Sprintf("D-177 emergenza-evento[%d] chiusura.finestra=%s/%s", p, confermaChiusuraStandalone, confermaChiusuraGo))
	}
	// D-181 (slice 183, coordinatore su delega di Stefano 09/12/2026): l'importo 0 della riga d'emergenza, l'errore sotto il campo.
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese, fmt.Sprintf("D-181 emergenza-riga[%d] zero.errori=(nessuno)/Deve essere maggiore di 0.", p))
	}
	// D-189 (slice 198): le pagine interne del lotto dicono fino a quando vale il link invece di rimostrarlo.
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese,
			fmt.Sprintf("D-189 lotti-invio[%d] dopo.partito=Questo lotto è partito il <data>. Il link pubblico è /lotto/<gettone>./Questo lotto è partito il <data>. Il link mandato all'oreficeria vale fino al <data>. Spegni il link", p))
	}
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese,
			fmt.Sprintf("D-189 lotti-reinvio[%d] dettaglio.link=/lotto/<gettone> | /lotto/<gettone>/Il link mandato all'oreficeria vale fino al <data>. | ", p))
	}
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese,
			fmt.Sprintf("D-189 lotti-reinvio[%d] dettaglio.frase=Stesso link del lotto, messaggio nuovo. Prepararlo non lo registra: finisce tra gli invii solo quando apri WhatsApp./%s", p,
				"Messaggio nuovo con un link nuovo, che vale 90 giorni: quando apri WhatsApp il link mandato prima smette di valere. Prepararlo non lo registra: finisce tra gli invii solo quando apri WhatsApp."))
	}
	// D-194 (slice 200): «Nessuna» cifratura verso un server esterno, sul PC (lo standalone salva, il Go rifiuta).
	deviazioniAttese = append(deviazioniAttese,
		"D-194 provider-posta[0] chiaro.stato=Configurato/Non configurato",
		"D-194 provider-posta[0] chiaro.messaggio=Provider salvato./(nessuno)",
		"D-194 provider-posta[0] chiaro.errori.security=(nessuno)/«Nessuna» vale solo per un server su questo PC (localhost): per un server esterno scegli STARTTLS o TLS diretto.",
		"D-194 provider-posta[0] registro.outgoing-provider-configured=4/3")
	// D-217 (slice 201e-1): l'introduzione della pagina Assistente (l'AI del negozio) e i segnaposto dell'estrazione (niente
	// più Ollama e qwen2.5).
	for p := range 2 {
		deviazioniAttese = append(deviazioniAttese,
			fmt.Sprintf("D-217 assistente-salva[%d] pagina.intro=%s/%s", p,
				"Questa installazione parla soltanto con i modelli che indichi qui: nessun servizio centrale, nessuna quota, nessun invio a fornitori esterni se non ne scrivi uno. Finché non c'è niente, la pagina di accettazione non mostra né il riquadro del dettato né il microfono.",
				"Questa installazione parla soltanto con l'AI del negozio, se questo PC ce l'ha, e con i modelli che indichi qui: nessun servizio centrale, nessuna quota, nessun invio a fornitori esterni se non ne scrivi uno. Finché non c'è niente, la pagina di accettazione non mostra né il riquadro del dettato né il microfono."),
			fmt.Sprintf("D-217 assistente-salva[%d] pagina.ai.campi=%s/%s", p,
				"ai[endpoint]:text:http://127.0.0.1:11434 | ai[model]:text:qwen2.5:7b | ai[api_key]:password: | ai[clear_secret]:checkbox:-",
				"ai[endpoint]:text:http://127.0.0.1:8080 | ai[model]:text:nome del modello addestrato per GestRip | ai[api_key]:password: | ai[clear_secret]:checkbox:-"))
	}
	if !slices.Equal(browser, deviazioniAttese) {
		t.Errorf("deviazioni del browser:\n%q\nattese\n%q", browser, deviazioniAttese)
	}
}

// Le D-xx usate dalle deviazioni e dai passi solo_go devono essere approvate nell'inventario; senza
// inventario nessuna è ammessa (la regola di confronta, condivisa con confronta-browser).
func TestControllaApprovate(t *testing.T) {
	inv := filepath.Join(t.TempDir(), "inv.md")
	if err := os.WriteFile(inv, []byte("| D-01 | approvata | x |\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err := deviazioniApprovate(strings.NewReader("| D-01 | approvata | x |\n"))
	if err != nil || !ok["D-01"] {
		t.Fatalf("formato dell'inventario di prova non riconosciuto: %v %v", ok, err)
	}
	d01 := deviazioni{{ID: "D-01"}}
	d02 := deviazioni{{ID: "D-02"}}
	if err := controllaApprovate(d01, []string{"D-01"}, inv); err != nil {
		t.Errorf("approvate rifiutate: %v", err)
	}
	if err := controllaApprovate(d02, nil, inv); err == nil {
		t.Error("deviazione non approvata accettata")
	}
	if err := controllaApprovate(nil, []string{"D-02"}, inv); err == nil {
		t.Error("solo_go non approvato accettato")
	}
	if err := controllaApprovate(d01, nil, ""); err == nil {
		t.Error("deviazione senza inventario accettata")
	}
	if err := controllaApprovate(nil, []string{"D-01"}, ""); err == nil {
		t.Error("solo_go senza inventario accettato")
	}
	if err := controllaApprovate(nil, nil, ""); err != nil {
		t.Errorf("niente deviazioni e niente inventario: %v", err)
	}
}

// Una D-xx del livello browser lo dice («livello»: «browser»), nomina un campo del browser e la vista
// come passo (0 o 1); una D-xx del livello HTTP non accetta un campo in formato browser.
func TestDeviazioneDelBrowser(t *testing.T) {
	ds, err := leggiDeviazioni(strings.NewReader(`[{"id":"D-99","livello":"browser","scenario":"caricamento","passo":1,"campo":"tre.errori-finali","standalone":"(nessuno)","go":"x","motivo":"m"}]`))
	if err != nil || len(ds) != 1 || ds[0].Livello != "browser" {
		t.Fatalf("deviazione del browser rifiutata: %v", err)
	}
	for nome, j := range map[string]string{
		"campo non valido":        `[{"id":"D-99","livello":"browser","scenario":"x","passo":0,"campo":"Non Valido","standalone":"a","go":"b","motivo":"m"}]`,
		"vista oltre il telefono": `[{"id":"D-99","livello":"browser","scenario":"x","passo":2,"campo":"a","standalone":"a","go":"b","motivo":"m"}]`,
		"vista negativa":          `[{"id":"D-99","livello":"browser","scenario":"x","passo":-1,"campo":"a","standalone":"a","go":"b","motivo":"m"}]`,
		"campo browser in HTTP":   `[{"id":"D-99","scenario":"x","passo":0,"campo":"tre.errori-finali","standalone":"a","go":"b","motivo":"m"}]`,
		"livello sconosciuto":     `[{"id":"D-99","livello":"pdf","scenario":"x","passo":0,"campo":"codice","standalone":"a","go":"b","motivo":"m"}]`,
	} {
		if _, err := leggiDeviazioni(strings.NewReader(j)); err == nil {
			t.Errorf("%s: accettata", nome)
		}
	}
	if _, err := leggiDeviazioni(strings.NewReader(`[{"id":"D-99","scenario":"x","passo":7,"campo":"codice","standalone":"a","go":"b","motivo":"m"}]`)); err != nil {
		t.Errorf("deviazione HTTP rifiutata: %v", err)
	}
}

// L'impronta dell'immagine del browser: Dockerfile, package.json, lock ed entrypoint.sh, non lo
// script degli scenari (montato a ogni giro).
func TestImprontaImmagineBrowser(t *testing.T) {
	dir := t.TempDir()
	for _, f := range append(slices.Clone(fileImmagineBrowser), "banco.mjs") {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, err := improntaImmagineBrowser(dir)
	if err != nil || len(a) != 64 {
		t.Fatalf("impronta = %q, %v", a, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "banco.mjs"), []byte("altro"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, _ := improntaImmagineBrowser(dir); b != a {
		t.Error("lo script degli scenari cambia l'impronta dell'immagine")
	}
	for _, f := range fileImmagineBrowser {
		// Stessa lunghezza, contenuto diverso.
		if err := os.WriteFile(filepath.Join(dir, f), []byte(strings.ToUpper(f)), 0o600); err != nil {
			t.Fatal(err)
		}
		b, _ := improntaImmagineBrowser(dir)
		if b == a {
			t.Errorf("%s non cambia l'impronta", f)
		}
		a = b
	}
	if !slices.Equal(fileImmagineBrowser, []string{"Dockerfile", "package.json", "package-lock.json", "entrypoint.sh"}) {
		t.Errorf("file dell'immagine = %v", fileImmagineBrowser)
	}
	if err := os.Remove(filepath.Join(dir, "Dockerfile")); err != nil {
		t.Fatal(err)
	}
	if _, err := improntaImmagineBrowser(dir); err == nil {
		t.Error("Dockerfile mancante accettato")
	}
}

func TestLeggiScenariBrowserCartellaVuota(t *testing.T) {
	if _, err := leggiScenariBrowser(t.TempDir()); err == nil {
		t.Error("cartella senza scenari accettata")
	}
}

// solo_go: per un campo dello scenario l'attesa vale solo per il Go; il valore dello standalone si
// stampa come NOTA e non fa rosso né il banco né lo scenario. Altrove resta severo.
func TestCampoSoloGo(t *testing.T) {
	j := `{"nome":"prova","atteso":{"desktop":{"pagina.risposte-errore":"(nessuno)","a":"1"}},
	  "solo_go":[{"campo":"pagina.risposte-errore","motivo":"difetto dello standalone"}]}`
	s, err := leggiScenarioBrowser("prova.json", strings.NewReader(j))
	if err != nil {
		t.Fatal(err)
	}
	ss := []scenarioBrowser{s}
	sa := map[string]string{"pagina.risposte-errore": "500 GET /repairs/6/photos/16", "a": "1"}
	gox := map[string]string{"pagina.risposte-errore": "(nessuno)", "a": "1"}
	u := osservazioniProva(map[string]map[string]string{"desktop": sa, "telefono": gox}, vistaUguale(gox))
	rap := confrontaBrowser(ss, u, nil, "")
	righe := strings.Join(rap.Righe, "\n")
	if !rap.ok() || !rap.Verdi["prova"] || rap.Inattese != 0 ||
		!strings.Contains(righe, `NOTA standalone prova[0] pagina.risposte-errore: "500 GET /repairs/6/photos/16" (difetto dello standalone)`) {
		t.Fatalf("rapporto = %+v", rap)
	}
	// Il Go resta severo.
	gox2 := map[string]string{"pagina.risposte-errore": "500 GET /x", "a": "1"}
	rap = confrontaBrowser(ss, osservazioniProva(vistaUguale(gox), map[string]map[string]string{"desktop": gox2, "telefono": gox}), nil, "")
	if rap.ok() || rap.Verdi["prova"] {
		t.Fatalf("Go fuori attesa accettato: %+v", rap)
	}
	// Gli altri campi restano severi anche dalla parte dello standalone.
	sa2 := map[string]string{"pagina.risposte-errore": "(nessuno)", "a": "2"}
	if rap := confrontaBrowser(ss, osservazioniProva(map[string]map[string]string{"desktop": sa2, "telefono": gox}, vistaUguale(gox)), nil, ""); rap.ok() {
		t.Fatalf("altro campo dello standalone non controllato: %+v", rap)
	}
	for _, j := range []string{
		`{"nome":"prova","solo_go":[{"campo":"x","motivo":"m"}]}`,
		`{"nome":"prova","atteso":{"desktop":{"x":"1"}},"solo_go":[{"campo":"x","motivo":""}]}`,
		`{"nome":"prova","atteso":{"desktop":{"x":"1"}},"solo_go":[{"campo":"x","motivo":"m"}],"da_decidere":[{"campo":"x","standalone":"a","go":"b","motivo":"m"}]}`,
	} {
		if _, err := leggiScenarioBrowser("prova.json", strings.NewReader(j)); err == nil {
			t.Errorf("accettato %s", j)
		}
	}
}

// Ogni scenario browser del repo ha la sua funzione in SCENARI di banco.mjs (slice 154): uno scenario nuovo senza la riga
// nella mappa cadrebbe solo al banco.
func TestOgniScenarioBrowserHaLaSuaFunzione(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("browser", "banco.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)\nconst SCENARI = \{(.*?)\};`).FindSubmatch(b)
	if m == nil {
		t.Fatal("SCENARI non trovato in banco.mjs")
	}
	ss, err := leggiScenariBrowser(filepath.Join("..", "..", "bench", "browser"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range ss {
		voce := regexp.MustCompile(`(?:^|[\s{,])(?:'` + regexp.QuoteMeta(s.Nome) + `'\s*:|` + regexp.QuoteMeta(s.Nome) + `\s*[,}]|` +
			regexp.QuoteMeta(s.Nome) + `\s*$)`)
		if !voce.Match(m[1]) {
			t.Errorf("%s: nessuna funzione in SCENARI di banco.mjs", s.Nome)
		}
	}
}

// Gli scenari che sul Go girano sul Go con l'indirizzo pubblico (slice 153, voce 26 di docs/domande-aperte.md): in
// banco.mjs SUL_GO_CON_INDIRIZZO sono vendite-emetti, vendite-correggi, vendite-chiudi (slice 154), vendite-revoca-link (slice 155),
// vendite-pdf, vendite-cestino, vendite-elimina e garanzia-pubblica (slice 162) e link-pubblici (slice 198), scenari del repo che girano solo con i dati
// (senza i dati il Go con Telegram non c'è e banco.mjs non ha GO_TELEGRAM_URL).
func TestScenariSulGoConIndirizzo(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("browser", "banco.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^const SUL_GO_CON_INDIRIZZO = new Set\(\[([^\]]*)\]\);$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("SUL_GO_CON_INDIRIZZO non trovato in banco.mjs")
	}
	var nomi []string
	for _, x := range strings.Split(string(m[1]), ",") {
		nomi = append(nomi, strings.Trim(strings.TrimSpace(x), "'"))
	}
	if !slices.Equal(nomi, []string{"vendite-emetti", "vendite-correggi", "vendite-chiudi", "vendite-revoca-link", "vendite-pdf", "vendite-cestino", "vendite-elimina", "garanzia-pubblica", "link-pubblici"}) {
		t.Errorf("SUL_GO_CON_INDIRIZZO = %v", nomi)
	}
	ss, err := leggiScenariBrowser(filepath.Join("..", "..", "bench", "browser"))
	if err != nil {
		t.Fatal(err)
	}
	for _, nome := range nomi {
		i := slices.IndexFunc(ss, func(s scenarioBrowser) bool { return s.Nome == nome })
		if i < 0 || !slices.Equal(ss[i].ProvaCon, []string{datiSinteticiImport}) {
			t.Errorf("%s: non è uno scenario del repo che gira solo con i dati", nome)
		}
	}
	if !bytes.Contains(b, []byte(`const goConIndirizzo = dati ? origine(process.env.GO_TELEGRAM_URL) : null;`)) {
		t.Error("banco.mjs non legge GO_TELEGRAM_URL solo con i dati")
	}
}

// Le risposte d'errore del browser non portano mai il token della pagina della garanzia (slice 162): in banco.mjs ogni
// risposta ≥400 passa da percorsoErrore prima di finire in pagina.risposte-errore, che toglie il segmento dopo /w/. La
// funzione si prova davvero con node (lo stesso del livello browser; senza node sulla macchina il test si salta, il
// controllo statico resta).
func TestPercorsoErroreSenzaToken(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("browser", "banco.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte("ctx.guasti.risposte.push(`${r.status()} ${r.request().method()} ${percorsoErrore(new URL(r.url()).pathname)}`);")) ||
		bytes.Count(b, []byte("ctx.guasti.risposte.push(")) != 1 {
		t.Fatal("le risposte d'errore non passano tutte da percorsoErrore")
	}
	def := regexp.MustCompile(`(?m)^const percorsoErrore = .*;$`).Find(b)
	if def == nil {
		t.Fatal("percorsoErrore non trovato in banco.mjs")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node non c'è: solo il controllo statico")
	}
	token := "SINTETICO-percorso_errore-0123456789abcdefg"
	firma := "0123456789abcdef0123456789abcdef" // inventata
	casi := map[string]string{
		"/w/" + token:               "/w/<token>",
		"/w/" + token + "/current":  "/w/<token>/current",
		"/w/" + token + "/photos/1": "/w/<token>/photos/1",
		"/w/corto":                  "/w/<token>",
		"/r/abc/foto/1":             "/r/abc/foto/1",
		"/repairs/12/photos":        "/repairs/12/photos",
		"/sales/3/w/" + token:       "/sales/3/w/" + token,
		// I vecchi QR del Flask (slice 164): l'id resta, la firma t e la scadenza no.
		"/g/4711?t=" + firma + "&exp=4102444800": "/g/4711",
		"/g/4711#t=" + firma:                     "/g/4711",
		"/w/" + token + "?t=" + firma:            "/w/<token>",
		// Le foto dei vecchi QR (slice 165): il nome resta, la firma sig e la scadenza no.
		"/g/4711/foto/photo.jpg?sig=" + firma + "&exp=4102444800": "/g/4711/foto/photo.jpg",
	}
	var dentro []string
	for k := range casi {
		dentro = append(dentro, k)
	}
	slices.Sort(dentro)
	js := string(def) + "\nfor (const p of " + mustJSON(t, dentro) + ") console.log(percorsoErrore(p));"
	out, err := exec.Command(node, "-e", js).Output()
	if err != nil {
		t.Fatal(err)
	}
	righe := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(righe) != len(dentro) {
		t.Fatalf("uscita di node: %q", righe)
	}
	// Come lo chiama banco.mjs (new URL(r.url()).pathname): la query di un vecchio QR non arriva nemmeno.
	js = string(def) + "\nconsole.log(percorsoErrore(new URL('https://banco.invalid/g/4711?t=" + firma + "&exp=4102444800').pathname));"
	if out, err := exec.Command(node, "-e", js).Output(); err != nil || strings.TrimSpace(string(out)) != "/g/4711" {
		t.Errorf("vecchio QR dal pathname: %q %v", out, err)
	}
	for i, k := range dentro {
		if righe[i] != casi[k] {
			t.Errorf("%s: %q, atteso %q", strings.ReplaceAll(k, token, "<t>"), righe[i], casi[k])
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Slice 165b (nota 8, opzione B della proposta del 06/12/2026): contaRegistro aspetta la pagina del registro pronta
// (pronta: sullo standalone LiveView collegata, cioè finita la transazione di AuditLog.load) prima di leggere
// #audit-total e cambiare pagina, misura quell'attesa per app e il giro la stampa in una riga a parte.
func TestContaRegistroAspettaLaPagina(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("browser", "banco.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)\nasync function contaRegistro\(page, base, azione\) \{\n(.*?)\n\}\n`).FindSubmatch(b)
	if m == nil {
		t.Fatal("contaRegistro non trovata in banco.mjs")
	}
	corpo := string(m[1])
	vai := strings.Index(corpo, "page.goto(")
	aspetta := strings.Index(corpo, "await pronta(page, app)")
	totale := strings.Index(corpo, "#audit-total")
	if vai < 0 || aspetta < 0 || totale < 0 || !(vai < aspetta && aspetta < totale) {
		t.Errorf("contaRegistro deve andare su /audit, aspettare pronta(page, app) e solo dopo leggere #audit-total:\n%s", corpo)
	}
	if !strings.Contains(string(b), "console.log(`contaRegistro: standalone ${") {
		t.Error("manca la riga di misura «contaRegistro: standalone …» nel riepilogo del giro")
	}
}

// misura_go (slice 167, voce 27): un campo che solo il Go osserva, per una misura il cui valore atteso non è ancora
// deciso. Non si confronta: il valore del Go si stampa come MISURA per ogni vista, e lo scenario resta verde qualunque
// valore abbia (anche assente) e anche se lo standalone non lo osserva. Gli altri campi restano severi. Una misura non ha
// attese, non è da decidere né solo_go, c'è una volta sola e ha il motivo.
func TestCampoMisuraGo(t *testing.T) {
	j := `{"nome":"prova","atteso":{"desktop":{"a":"1"},"telefono":{"a":"1"}},
	  "misura_go":[{"campo":"indietro.link","motivo":"voce 27"}]}`
	s, err := leggiScenarioBrowser("prova.json", strings.NewReader(j))
	if err != nil {
		t.Fatal(err)
	}
	ss := []scenarioBrowser{s}
	sa := map[string]string{"a": "1"}
	gox := map[string]string{"a": "1", "indietro.link": "1"}
	gox2 := map[string]string{"a": "1"}
	rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(sa), map[string]map[string]string{"desktop": gox, "telefono": gox2}), nil, "")
	righe := strings.Join(rap.Righe, "\n")
	if !rap.ok() || !rap.Verdi["prova"] || rap.Inattese != 0 || rap.DaDecidere != 0 ||
		!strings.Contains(righe, `MISURA go prova[0] indietro.link: "1" (voce 27)`) ||
		!strings.Contains(righe, `MISURA go prova[1] indietro.link: "`+assente+`" (voce 27)`) {
		t.Fatalf("rapporto = %+v", rap)
	}
	// Anche lo standalone che la osserva con un altro valore non fa rosso.
	sa2 := map[string]string{"a": "1", "indietro.link": "0"}
	if rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(sa2), vistaUguale(gox)), nil, ""); !rap.ok() || !rap.Verdi["prova"] {
		t.Fatalf("misura confrontata con lo standalone: %+v", rap)
	}
	// Gli altri campi restano severi.
	if rap := confrontaBrowser(ss, osservazioniProva(vistaUguale(sa), vistaUguale(map[string]string{"a": "2", "indietro.link": "1"})), nil, ""); rap.ok() {
		t.Fatalf("altro campo non controllato: %+v", rap)
	}
	for _, j := range []string{
		`{"nome":"prova","misura_go":[{"campo":"x","motivo":""}]}`,
		`{"nome":"prova","misura_go":[{"campo":"X Y","motivo":"m"}]}`,
		`{"nome":"prova","misura_go":[{"campo":"x","motivo":"m"},{"campo":"x","motivo":"n"}]}`,
		`{"nome":"prova","atteso":{"desktop":{"x":"1"}},"misura_go":[{"campo":"x","motivo":"m"}]}`,
		`{"nome":"prova","atteso_dati":{"sintetici-import":{"telefono":{"x":"1"}}},"misura_go":[{"campo":"x","motivo":"m"}]}`,
		`{"nome":"prova","da_decidere":[{"campo":"x","standalone":"a","go":"b","motivo":"m"}],"misura_go":[{"campo":"x","motivo":"m"}]}`,
	} {
		if _, err := leggiScenarioBrowser("prova.json", strings.NewReader(j)); err == nil {
			t.Errorf("accettato %s", j)
		}
	}
}
