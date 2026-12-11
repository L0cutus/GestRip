package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const inventarioFinto = `# Inventario

| D-01 | RIP-S-46 | tabella delle deviazioni, non è una voce |

## Parte uno

### RIP-H-01 — Accesso alla home
- **Destino Go:** v1 — «home».

### RIP-H-56 — Segno «⚠ Senza QR»
- **Destino Go:** v1.

### STA-01 — Statistiche
- **Destino Go:** dopo-v1 insieme alle statistiche.

### OPS-11 — Strumento ritirato
- **Destino Go:** mai.

### OPS-16 — Backup
- **Destino Go:** sostituita — backup age.

### Da verificare
- ### RIP-H-99 — non è un titolo
`

func TestLeggiInventario(t *testing.T) {
	voci, err := leggiInventario(strings.NewReader(inventarioFinto))
	if err != nil {
		t.Fatal(err)
	}
	attese := map[string]string{
		"RIP-H-01": "v1", "RIP-H-56": "v1", "STA-01": "dopo-v1", "OPS-11": "mai", "OPS-16": "sostituita",
	}
	if len(voci) != len(attese) {
		t.Fatalf("voci = %d, attese %d: %v", len(voci), len(attese), voci)
	}
	for id, destino := range attese {
		v, ok := voci[id]
		if !ok {
			t.Fatalf("manca %s", id)
		}
		if v.Destino != destino {
			t.Errorf("%s destino = %q, atteso %q", id, v.Destino, destino)
		}
	}
	if voci["RIP-H-56"].Titolo != "Segno «⚠ Senza QR»" {
		t.Errorf("titolo = %q", voci["RIP-H-56"].Titolo)
	}
}

func TestLeggiInventarioRifiutaDuplicatiEDestiniIgnoti(t *testing.T) {
	dup := "### RIP-H-01 — a\n- **Destino Go:** v1\n### RIP-H-01 — b\n- **Destino Go:** v1\n"
	if _, err := leggiInventario(strings.NewReader(dup)); err == nil {
		t.Error("ID duplicato accettato")
	}
	ignoto := "### RIP-H-01 — a\n- **Destino Go:** Da decidere\n"
	if _, err := leggiInventario(strings.NewReader(ignoto)); err == nil || !strings.Contains(err.Error(), "non riconosciuto") {
		t.Errorf("destino «Da decidere»: err = %v, atteso «non riconosciuto» (l'inventario va riallineato)", err)
	}
	senza := "### RIP-H-01 — a\n- **Regole:** niente\n"
	if _, err := leggiInventario(strings.NewReader(senza)); err == nil {
		t.Error("voce senza destino accettata")
	}
}

const modulo = "github.com/L0cutus/gestrip"

const testFinto = `package esempio

import "testing"

// inventario: RIP-H-01, RIP-H-56
// La home mostra i contatori.
func TestHomeContatori(t *testing.T) {}

// inventario: OPS-16
func TestBackup(t *testing.T) {
	t.Run("cifrato", func(t *testing.T) {})
}

func TestSenzaSegno(t *testing.T) {}

func helper() {}
`

func TestLeggiSegni(t *testing.T) {
	segni, err := leggiSegni("esempio/a_test.go", strings.NewReader(testFinto))
	if err != nil {
		t.Fatal(err)
	}
	want := []segno{
		{File: "esempio/a_test.go", Riga: 5, Test: "TestHomeContatori", Voci: []string{"RIP-H-01", "RIP-H-56"}},
		{File: "esempio/a_test.go", Riga: 9, Test: "TestBackup", Voci: []string{"OPS-16"}},
	}
	if len(segni) != len(want) {
		t.Fatalf("segni = %+v", segni)
	}
	for i := range want {
		g, w := segni[i], want[i]
		if g.Test != w.Test || g.Riga != w.Riga || strings.Join(g.Voci, ",") != strings.Join(w.Voci, ",") {
			t.Errorf("segno %d = %+v, atteso %+v", i, g, w)
		}
	}
}

func TestLeggiSegniRifiutaSegnoSenzaTest(t *testing.T) {
	src := "package x\n\n// inventario: RIP-H-01\nfunc helper() {}\n"
	if _, err := leggiSegni("x_test.go", strings.NewReader(src)); err == nil {
		t.Error("segno sopra una funzione che non è un test accettato")
	}
	malformato := "package x\n\n// inventario: rip-h-1\nfunc TestX(t *testing.T) {}\n"
	if _, err := leggiSegni("x_test.go", strings.NewReader(malformato)); err == nil {
		t.Error("ID malformato accettato")
	}
}

const risultatiFinti = `{"Action":"run","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestHomeContatori"}
{"Action":"pass","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestHomeContatori","Elapsed":0}
{"Action":"run","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestBackup"}
{"Action":"run","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestBackup/cifrato"}
{"Action":"fail","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestBackup/cifrato","Elapsed":0}
{"Action":"fail","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestBackup","Elapsed":0}
{"Action":"pass","Package":"github.com/L0cutus/gestrip/esempio","Elapsed":0}
`

func TestCalcolaStato(t *testing.T) {
	voci, _ := leggiInventario(strings.NewReader(inventarioFinto))
	segni, _ := leggiSegni("esempio/a_test.go", strings.NewReader(testFinto))
	esiti, err := leggiRisultati(strings.NewReader(risultatiFinti))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := calcola(voci, segni, esiti, modulo)
	if err != nil {
		t.Fatal(err)
	}
	stati := map[string]string{}
	for _, r := range rep.Righe {
		stati[r.ID] = r.Stato
	}
	attesi := map[string]string{
		"RIP-H-01": statoChiusa,  // test verde
		"RIP-H-56": statoChiusa,  // stesso test
		"OPS-16":   statoRossa,   // test rosso
		"STA-01":   statoFuoriV1, // dopo-v1
		"OPS-11":   statoFuoriV1, // mai
	}
	for id, s := range attesi {
		if stati[id] != s {
			t.Errorf("%s stato = %q, atteso %q", id, stati[id], s)
		}
	}
	if rep.Conteggi[statoChiusa] != 2 || rep.Conteggi[statoRossa] != 1 || rep.Conteggi[statoFuoriV1] != 2 {
		t.Errorf("conteggi = %v", rep.Conteggi)
	}
}

func TestCalcolaSenzaRisultati(t *testing.T) {
	voci, _ := leggiInventario(strings.NewReader(inventarioFinto))
	segni, _ := leggiSegni("esempio/a_test.go", strings.NewReader(testFinto))
	rep, err := calcola(voci, segni, nil, modulo)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Righe {
		if r.ID == "RIP-H-01" && r.Stato != statoParziale {
			t.Errorf("senza esiti RIP-H-01 = %q, atteso %q", r.Stato, statoParziale)
		}
	}
}

func TestCalcolaRifiutaSegnoVersoVoceInesistente(t *testing.T) {
	voci, _ := leggiInventario(strings.NewReader(inventarioFinto))
	segni := []segno{{File: "x_test.go", Riga: 3, Test: "TestX", Voci: []string{"RIP-H-77"}}}
	if _, err := calcola(voci, segni, nil, modulo); err == nil {
		t.Error("segno verso una voce inesistente accettato")
	}
}

func TestVoceSenzaTestEAperta(t *testing.T) {
	voci, _ := leggiInventario(strings.NewReader("### RIP-H-02 — x\n- **Destino Go:** v1.\n"))
	rep, err := calcola(voci, nil, nil, modulo)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Righe[0].Stato != statoAperta {
		t.Errorf("stato = %q, atteso %q", rep.Righe[0].Stato, statoAperta)
	}
}

func TestLeggiSegniIgnoraLeStringheERifiutaISegniAppesi(t *testing.T) {
	inStringa := "package x\n\nconst s = `\n// inventario: RIP-H-01\n`\n"
	segni, err := leggiSegni("x_test.go", strings.NewReader(inStringa))
	if err != nil || len(segni) != 0 {
		t.Errorf("segno dentro una stringa: segni=%v err=%v", segni, err)
	}
	appeso := "package x\n\nfunc TestX(t *testing.T) {\n\t// inventario: RIP-H-01\n}\n"
	if _, err := leggiSegni("x_test.go", strings.NewReader(appeso)); err == nil {
		t.Error("segno dentro il corpo di un test accettato")
	}
	metodo := "package x\n\n// inventario: RIP-H-01\nfunc (s *S) TestX(t *testing.T) {}\n"
	if _, err := leggiSegni("x_test.go", strings.NewReader(metodo)); err == nil {
		t.Error("segno sopra un metodo accettato")
	}
}

func TestLeggiScenarioDelBanco(t *testing.T) {
	ids, pc, err := leggiScenarioBanco("bench/scenari/healthz.json", strings.NewReader(`{"nome":"healthz","inventario":["ADM-20","RIP-H-01"],"prova_con":["sintetici-import"],"passi":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(ids, ",") != "ADM-20,RIP-H-01" || strings.Join(pc, ",") != "sintetici-import" {
		t.Errorf("voci = %v, prova_con = %v", ids, pc)
	}
	if _, _, err := leggiScenarioBanco("x.json", strings.NewReader(`{"inventario":["adm-20"]}`)); err == nil {
		t.Error("ID malformato accettato")
	}
}

func TestCalcolaRiportaIlBanco(t *testing.T) {
	voci, _ := leggiInventario(strings.NewReader(inventarioFinto))
	rep, err := calcolaConBanco(voci, nil, nil, modulo, map[string][]string{"RIP-H-01": {"healthz"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Righe {
		if r.ID == "RIP-H-01" && (len(r.Banco) != 1 || r.Banco[0] != "healthz") {
			t.Errorf("banco = %v", r.Banco)
		}
	}
	if _, err := calcolaConBanco(voci, nil, nil, modulo, map[string][]string{"RIP-H-77": {"x"}}, nil); err == nil {
		t.Error("scenario verso una voce inesistente accettato")
	}
}

func TestUnFallimentoNonSiCopreESkipNonERosso(t *testing.T) {
	r := `{"Action":"fail","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestHomeContatori"}
{"Action":"pass","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestHomeContatori"}
{"Action":"skip","Package":"github.com/L0cutus/gestrip/esempio","Test":"TestBackup"}
`
	e, err := leggiRisultati(strings.NewReader(r))
	if err != nil {
		t.Fatal(err)
	}
	voci, _ := leggiInventario(strings.NewReader(inventarioFinto))
	segni, _ := leggiSegni("esempio/a_test.go", strings.NewReader(testFinto))
	rep, _ := calcola(voci, segni, e, modulo)
	for _, x := range rep.Righe {
		if x.ID == "RIP-H-01" && x.Stato != statoRossa {
			t.Errorf("fail seguito da pass: %q, atteso rossa", x.Stato)
		}
		if x.ID == "OPS-16" && x.Stato != statoParziale {
			t.Errorf("test saltato: %q, atteso parziale", x.Stato)
		}
	}
}

func TestPackageEsatto(t *testing.T) {
	r := `{"Action":"pass","Package":"github.com/L0cutus/gestrip/altro/esempio","Test":"TestHomeContatori"}
{"Action":"fail","Package":"github.com/L0cutus/gestrip","Test":"TestRadice"}
`
	e, _ := leggiRisultati(strings.NewReader(r))
	if _, trovato := e.esito(segno{File: "esempio/a_test.go", Test: "TestHomeContatori"}, modulo); trovato {
		t.Error("esito preso da un package che finisce solo con lo stesso nome")
	}
	if v, trovato := e.esito(segno{File: "a_test.go", Test: "TestRadice"}, modulo); !trovato || v {
		t.Error("esito della radice del modulo non trovato")
	}
}

func TestBancoDecideLaChiusura(t *testing.T) {
	voci, _ := leggiInventario(strings.NewReader(inventarioFinto))
	segni, _ := leggiSegni("esempio/a_test.go", strings.NewReader(testFinto))
	e, _ := leggiRisultati(strings.NewReader(risultatiFinti))
	banco := map[string][]string{"RIP-H-01": {"healthz"}}
	stato := func(esitoBanco map[string]bool) string {
		rep, err := calcolaConBanco(voci, segni, e, modulo, banco, esitoBanco)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range rep.Righe {
			if x.ID == "RIP-H-01" {
				return x.Stato
			}
		}
		return ""
	}
	if s := stato(nil); s != statoParziale {
		t.Errorf("scenario senza esito del banco: %q, atteso parziale", s)
	}
	if s := stato(map[string]bool{"healthz": false}); s != statoParziale {
		t.Errorf("banco rosso: %q, atteso parziale", s)
	}
	if s := stato(map[string]bool{"healthz": true}); s != statoChiusa {
		t.Errorf("banco verde: %q, atteso chiusa", s)
	}
}

// Una voce di vociDivise resta parziale con test e banco verdi, con la sua nota; la voce rossa resta rossa. OPS-27 è
// divisa fra la T4.13 (166) e la T5, ADM-07 fra la 170 e la T5, EME-23 fra la 179 e le slice dopo della T4.14, EME-03
// ed EME-04 fra la 180 e le slice dopo, EME-22 fra la 181 e le slice dopo (EME-01 ed EME-21 finite nella 181), EME-07
// ed EME-11 fra la 182 e la 184 (EME-05 finita nella 183), EME-19 fra la 185 e le slice dei PDF (EME-15 finita nella 186, EME-16 nella 187), EME-20 fra la 186 e la
// 188; VEN-20 (156 e 157), VEN-18 (158 e 159), VEN-26 (155 e
// 162-164, tolta nella 167) e ADM-05 (170 e 171, tolta nella 171) non lo sono più.
func TestVociDiviseRestanoParziali(t *testing.T) {
	voci, _ := leggiInventario(strings.NewReader(inventarioFinto))
	segni, _ := leggiSegni("esempio/a_test.go", strings.NewReader(testFinto))
	e, _ := leggiRisultati(strings.NewReader(risultatiFinti))
	banco := map[string][]string{"RIP-H-01": {"healthz"}}
	vecchie := vociDivise
	t.Cleanup(func() { vociDivise = vecchie })
	vociDivise = map[string]string{"RIP-H-01": "parte fatta qui, il resto dopo"}
	rep, err := calcolaConBanco(voci, segni, e, modulo, banco, map[string]bool{"healthz": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range rep.Righe {
		if x.ID == "RIP-H-01" && (x.Stato != statoParziale || x.Nota != "parte fatta qui, il resto dopo") {
			t.Errorf("voce divisa: %q %q", x.Stato, x.Nota)
		}
	}
	// OPS-27 (slice 166, incongruenza 6 del piano T4.13): il resto è dell'installer e del cutover della T5.
	if !strings.Contains(vecchie["OPS-27"], "T5") {
		t.Errorf("OPS-27 non è fra le voci divise con la T5: %v", vecchie)
	}
	_, c20 := vecchie["VEN-20"]
	_, c26 := vecchie["VEN-26"]
	_, a05 := vecchie["ADM-05"]
	_, e01 := vecchie["EME-01"]
	_, e21 := vecchie["EME-21"]
	_, e05 := vecchie["EME-05"]
	_, e18 := vecchie["EME-18"]
	_, e15 := vecchie["EME-15"]
	_, e16 := vecchie["EME-16"]
	if _, c18 := vecchie["VEN-18"]; c18 || c20 || c26 || a05 || e01 || e21 || e05 || e18 || e15 || e16 || len(vecchie) != 13 {
		t.Errorf("voci divise dopo la 187: %v (OPS-27, ADM-07, ADM-23, CLI-54, EME-03, EME-04, EME-07, EME-10, EME-11, EME-19, EME-20, EME-22, EME-23)", vecchie)
	}
	// EME-19 (slice 185–187): la risposta comune, il CSV, la ricevuta e il riepilogo fatti, il pacchetto nella 188.
	if n := vecchie["EME-19"]; !strings.Contains(n, "(185") || !strings.Contains(n, "(186") || !strings.Contains(n, "(187)") ||
		!strings.Contains(n, "(188)") {
		t.Errorf("EME-19 non è fra le voci divise della 185: %q", n)
	}
	// EME-20 (slice 186, coordinatore): i Condividi di ricevuta e riepilogo fatti (186, 187), quello del pacchetto nella 188.
	if n := vecchie["EME-20"]; !strings.Contains(n, "(186)") || !strings.Contains(n, "(187)") || !strings.Contains(n, "slice 188") {
		t.Errorf("EME-20 non è fra le voci divise della 186: %q", n)
	}
	// EME-10 (slice 183, revisione): gli addebiti fatti, lo storno dalla pagina nella 184.
	if n := vecchie["EME-10"]; !strings.Contains(n, "(183") || !strings.Contains(n, "184") {
		t.Errorf("EME-10 non è fra le voci divise della 183: %q", n)
	}
	// EME-23 (slice 179, piano T4.14): le regole pure fatte, i documenti dopo.
	if n := vecchie["EME-23"]; !strings.Contains(n, "179") || !strings.Contains(n, "180, 182") || !strings.Contains(n, "185") || !strings.Contains(n, "186") ||
		!strings.Contains(n, "187") {
		t.Errorf("EME-23 non è fra le voci divise della 179 e della 180: %q", n)
	}
	// EME-07 ed EME-11 (slice 182 e 183): le righe e la scansione fatte, storni ed eliminazione nella 184.
	for _, id := range []string{"EME-07", "EME-11"} {
		if n := vecchie[id]; !strings.Contains(n, "(182") || !strings.Contains(n, "184") {
			t.Errorf("%s non è fra le voci divise della 182: %q", id, n)
		}
	}
	// EME-03 ed EME-04 (slice 180): le pagine in lettura; il resto nelle slice dopo.
	for id, dopo := range map[string]string{"EME-03": "185", "EME-04": "186"} {
		if n := vecchie[id]; !strings.Contains(n, "(180)") || !strings.Contains(n, dopo) {
			t.Errorf("%s non è fra le voci divise della 180: %q", id, n)
		}
	}
	// EME-22 (slice 181, 182 e 183): le due righe dell'evento, quella della riga e quella della scansione; le altre nella
	// 184, il controllo nella 189.
	if n := vecchie["EME-22"]; !strings.Contains(n, "(181)") || !strings.Contains(n, "(182)") || !strings.Contains(n, "(183)") ||
		!strings.Contains(n, "189") {
		t.Errorf("EME-22 non è fra le voci divise della 181: %q", n)
	}
	// ADM-23 e CLI-54 (slice 175, incongruenza 4 e domanda D del piano T4.15): la stessa pagina /privacy, fatta
	// nella 065; il testo nuovo aspetta la D-168 e la slice 176, spostata nella T5.
	for _, id := range []string{"ADM-23", "CLI-54"} {
		if n := vecchie[id]; !strings.Contains(n, "testo da riscrivere prima del cutover") || !strings.Contains(n, "D-168") ||
			!strings.Contains(n, "T5") {
			t.Errorf("%s non è fra le voci divise con il testo da riscrivere: %q", id, n)
		}
	}
	// ADM-07 (slice 170): la prova dell'app installata su HTTPS alla T5.
	if !strings.Contains(vecchie["ADM-07"], "T5") {
		t.Errorf("ADM-07 non è fra le voci divise: %v", vecchie)
	}
}

func TestSegniScrittiMaleSonoErrori(t *testing.T) {
	for _, src := range []string{
		"package x\n\n//inventario: RIP-H-01\nfunc TestX(t *testing.T) {}\n",
		"package x\n\n// Inventario: RIP-H-01\nfunc TestX(t *testing.T) {}\n",
		"package x\n\n/* inventario: RIP-H-01 */\nfunc TestX(t *testing.T) {}\n",
		"package x\n\n// inventario: RIP-H-01\nfunc Testx(t *testing.T) {}\n",
	} {
		if _, err := leggiSegni("x_test.go", strings.NewReader(src)); err == nil {
			t.Errorf("accettato: %q", src)
		}
	}
}

// Gli scenari del livello browser (bench/browser, slice 040a) coprono le voci come quelli HTTP,
// con il nome del file; uno stesso nome nelle due cartelle è un errore (l'esito è per nome).
func TestScenariDelBancoAncheBrowser(t *testing.T) {
	dir := t.TempDir()
	scrivi := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	scrivi("bench/scenari/galleria.json", `{"nome":"galleria","inventario":["RIP-S-28"],"passi":[]}`)
	scrivi("bench/browser/visualizzatore.json", `{"nome":"visualizzatore","inventario":["RIP-S-28","RIP-S-29"]}`)
	banco, _, err := scenariDelBanco(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(banco["RIP-S-28"], ",") != "galleria,visualizzatore" || strings.Join(banco["RIP-S-29"], ",") != "visualizzatore" {
		t.Errorf("banco = %v", banco)
	}
	scrivi("bench/browser/galleria.json", `{"nome":"galleria","inventario":[]}`)
	if _, _, err := scenariDelBanco(dir); err == nil {
		t.Error("stesso nome di scenario HTTP e browser accettato")
	}
}

// Un esito del banco su database vuoto non chiude le voci degli scenari che provano qualcosa solo con
// i dati importati (prova_con), anche se il banco li dice verdi; con i dati importati sì. Si legge
// dagli scenari veri del repo.
func TestEsitoSuDatabaseVuotoNonChiudeLeVociDeiDati(t *testing.T) {
	banco, provaCon, err := scenariDelBanco(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tutti := map[string]bool{}
	for _, ss := range banco {
		for _, s := range ss {
			tutti[s] = true
		}
	}
	esito := func(dati string) []byte {
		b, _ := json.Marshal(map[string]any{"verde": true, "dati": dati, "scenari": tutti})
		return b
	}
	verde := func(e map[string]bool, voce string) bool {
		for _, s := range banco[voce] {
			if !e[s] {
				return false
			}
		}
		return len(banco[voce]) > 0
	}
	vuoto, err := esitoDelBanco(esito("account-seminati"), provaCon)
	if err != nil {
		t.Fatal(err)
	}
	importati, err := esitoDelBanco(esito("sintetici-import"), provaCon)
	if err != nil {
		t.Fatal(err)
	}
	for _, voce := range []string{"RIP-S-28", "RIP-S-32"} {
		if verde(vuoto, voce) {
			t.Errorf("%s: chiusa da un giro su database vuoto (scenari %v)", voce, banco[voce])
		}
		if !verde(importati, voce) {
			t.Errorf("%s: non chiusa dal giro con i dati importati (scenari %v)", voce, banco[voce])
		}
	}
	// Uno scenario che il banco dice non provato non è verde, e un esito senza dati non si accetta.
	b, _ := json.Marshal(map[string]any{"verde": true, "dati": "sintetici-import", "scenari": map[string]bool{"healthz": true}, "non_provati": []string{"healthz"}})
	if e, err := esitoDelBanco(b, provaCon); err != nil || e["healthz"] {
		t.Errorf("non provato verde: %v %v", e, err)
	}
	for _, j := range []string{`{"verde":true,"scenari":{}}`, `{"verde":true,"dati":"altri","scenari":{}}`} {
		if _, err := esitoDelBanco([]byte(j), provaCon); err == nil {
			t.Errorf("esito accettato: %s", j)
		}
	}
}
