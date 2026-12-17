package verifica

import (
	"strings"
	"testing"
	"time"
)

// fileDelVerdetto sono i quattro banchi del verdetto.
var fileDelVerdetto = []string{"B.jsonl", "C.jsonl", "D.jsonl", "D2.jsonl"}

// riassuntoBuono è un riassunto di 100 casi che passa ogni soglia, proprio al bordo dove c'è un bordo: 85 schede
// tutte giuste, ogni file al 70%, preventivo e acconto al 95%, un illeggibile, un rifiuto, p90 di 3 s.
func riassuntoBuono() Riassunto {
	return Riassunto{Casi: 100, TutteGiuste: 85,
		PerFile:     map[string]Conto{"B.jsonl": {7, 10}, "C.jsonl": {7, 10}, "D.jsonl": {14, 20}, "D2.jsonl": {42, 60}},
		PerCampo:    map[string]Conto{"preventivo": {95, 100}, "acconto": {95, 100}},
		Illeggibili: 1, Rifiutati: map[string]int{"ai:http:500": 1}, P90: 3 * time.Second}
}

// inventario: RIP-H-54, OPS-08
// Ogni soglia al bordo passa, un caso in meno (o in più) no; le altre restano ok. I confronti sono fra interi: 84,9%
// non arrotonda a 85%. Le righe non dicono mai il valore della soglia per una soglia mancata: «almeno» tronca, «al
// più» e il p90 arrotondano per eccesso (al decimo).
func TestGiudicaSogliaPerSoglia(t *testing.T) {
	v := Giudica(riassuntoBuono(), fileDelVerdetto, MemoriaMassima, true)
	if !v.Promuovibile() || len(v.Soglie) != 13 {
		t.Fatalf("al bordo:\n%s", strings.Join(v.Righe(), "\n"))
	}
	for _, c := range []struct {
		nome   string
		cambia func(*Riassunto, *int64, *bool)
		riga   string
	}{
		{"tutte giuste 84/100", func(r *Riassunto, _ *int64, _ *bool) { r.TutteGiuste = 84 },
			"  a. schede tutte giuste: 84,0% (84/100), soglia almeno 85%: mancata"},
		{"tutte giuste 84,9%", func(r *Riassunto, _ *int64, _ *bool) {
			r.Casi, r.TutteGiuste = 1000, 849
			r.Illeggibili = 0
			r.Rifiutati = nil
		},
			"  a. schede tutte giuste: 84,9% (849/1000), soglia almeno 85%: mancata"},
		{"file sotto il 70%", func(r *Riassunto, _ *int64, _ *bool) { r.PerFile["D2.jsonl"] = Conto{41, 60} },
			"  b. schede tutte giuste in D2.jsonl: 68,3% (41/60), soglia almeno 70%: mancata"},
		{"file che manca", func(r *Riassunto, _ *int64, _ *bool) { delete(r.PerFile, "C.jsonl") },
			"  b. schede tutte giuste in C.jsonl: nessun caso, soglia almeno 70%: mancata"},
		{"preventivo 94/100", func(r *Riassunto, _ *int64, _ *bool) { r.PerCampo["preventivo"] = Conto{94, 100} },
			"  c. preventivo giusto: 94,0% (94/100), soglia almeno 95%: mancata"},
		{"acconto 94/100", func(r *Riassunto, _ *int64, _ *bool) { r.PerCampo["acconto"] = Conto{94, 100} },
			"  c. acconto giusto: 94,0% (94/100), soglia almeno 95%: mancata"},
		{"acconto mai contato", func(r *Riassunto, _ *int64, _ *bool) { delete(r.PerCampo, "acconto") },
			"  c. acconto giusto: nessun caso, soglia almeno 95%: mancata"},
		{"un acconto inventato", func(r *Riassunto, _ *int64, _ *bool) { r.AccontiInventati = 1 },
			"  d. acconti inventati: 1, soglia al più 0: mancata"},
		{"una busta inventata", func(r *Riassunto, _ *int64, _ *bool) { r.BusteInventate = 1 },
			"  d. buste inventate: 1, soglia al più 0: mancata"},
		{"due illeggibili", func(r *Riassunto, _ *int64, _ *bool) { r.Illeggibili = 2 },
			"  e. risposte illeggibili: 2,0% (2/100), soglia al più 1%: mancata"},
		{"due rifiuti", func(r *Riassunto, _ *int64, _ *bool) { r.Rifiutati["non mandato"] = 1 },
			"  e. rifiuti: 2,0% (2/100), soglia al più 1%: mancata"},
		{"p90 oltre 3 s", func(r *Riassunto, _ *int64, _ *bool) { r.P90 = 3*time.Second + time.Millisecond },
			"  f. tempo per scheda p90: 3001,0 ms, soglia al più 3000 ms: mancata"},
		{"p90 oltre 3 s di un nanosecondo", func(r *Riassunto, _ *int64, _ *bool) { r.P90 = 3*time.Second + 1 },
			"  f. tempo per scheda p90: 3000,1 ms, soglia al più 3000 ms: mancata"},
		{"illeggibili 1,01%", func(r *Riassunto, _ *int64, _ *bool) {
			r.Casi, r.TutteGiuste, r.Illeggibili, r.Rifiutati = 990, 990, 10, nil
		}, "  e. risposte illeggibili: 1,1% (10/990), soglia al più 1%: mancata"},
		{"picco oltre 2 GiB", func(_ *Riassunto, p *int64, _ *bool) { *p = MemoriaMassima + 1 },
			"  g. memoria di llama-server a fine corsa (VmHWM): 2048,1 MiB, soglia al più 2048 MiB: mancata"},
		{"picco oltre 2 GiB di 1 KiB", func(_ *Riassunto, p *int64, _ *bool) { *p = MemoriaMassima + 1<<10 },
			"  g. memoria di llama-server a fine corsa (VmHWM): 2048,1 MiB, soglia al più 2048 MiB: mancata"},
		{"picco non letto", func(_ *Riassunto, _ *int64, letto *bool) { *letto = false },
			"  g. memoria di llama-server a fine corsa (VmHWM): non letto, soglia al più 2048 MiB: mancata"},
	} {
		r, picco, letto := riassuntoBuono(), MemoriaMassima, true
		c.cambia(&r, &picco, &letto)
		v := Giudica(r, fileDelVerdetto, picco, letto)
		righe := v.Righe()
		if v.Promuovibile() || righe[0] != "Verdetto: non promuovibile" || !strings.Contains(strings.Join(righe, "\n")+"\n", c.riga+"\n") ||
			strings.Count(strings.Join(righe, "\n"), "mancata") != 1 {
			t.Errorf("%s:\n%s", c.nome, strings.Join(righe, "\n"))
		}
	}
	// Al bordo esatto: 85,0%, 70,0%, 95,0%, 1,0%, 3000 ms, 2048,0 MiB sono tutti ok.
	testo := strings.Join(v.Righe(), "\n")
	for _, r := range []string{"Verdetto: promuovibile", "  a. schede tutte giuste: 85,0% (85/100), soglia almeno 85%: ok",
		"  b. schede tutte giuste in D2.jsonl: 70,0% (42/60), soglia almeno 70%: ok", "  c. preventivo giusto: 95,0% (95/100), soglia almeno 95%: ok",
		"  e. risposte illeggibili: 1,0% (1/100), soglia al più 1%: ok", "  e. rifiuti: 1,0% (1/100), soglia al più 1%: ok",
		"  f. tempo per scheda p90: 3000,0 ms, soglia al più 3000 ms: ok",
		"  g. memoria di llama-server a fine corsa (VmHWM): 2048,0 MiB, soglia al più 2048 MiB: ok"} {
		if !strings.Contains(testo, r) {
			t.Errorf("manca %q:\n%s", r, testo)
		}
	}
}

// inventario: RIP-H-54, OPS-08
// Nessun caso non è mai promuovibile: ogni soglia che si misura sui casi (a, b, c, e, f) è mancata. Le d e la g
// non dipendono dal numero dei casi (zero inventati, picco letto e basso) e restano ok.
func TestGiudicaSenzaCasi(t *testing.T) {
	v := Giudica(Riassunto{}, fileDelVerdetto, 1, true)
	if v.Promuovibile() {
		t.Errorf("senza casi:\n%s", strings.Join(v.Righe(), "\n"))
	}
	for _, s := range v.Soglie {
		if s.OK != (s.Lettera == "d" || s.Lettera == "g") {
			t.Errorf("senza casi: %s", s.Riga())
		}
	}
	if (Verdetto{}).Promuovibile() {
		t.Error("verdetto vuoto promuovibile")
	}
}

// Il picco in MiB con un decimale arrotondato per eccesso, come il p90: mai una stima per difetto.
func TestMiBPerEccesso(t *testing.T) {
	for b, atteso := range map[int64]string{920<<20 + 400<<10: "920,4 MiB", 920<<20 + 1: "920,1 MiB", 920 << 20: "920,0 MiB",
		0: "0,0 MiB", MemoriaMassima + 1<<10: "2048,1 MiB", MemoriaMassima: "2048,0 MiB"} {
		if s := mibPerEccesso(b); s != atteso {
			t.Errorf("%d: %q invece di %q", b, s, atteso)
		}
	}
}

// Le righe a ed e con 2/3 (troncata e per eccesso) e la e al bordo fra 1/100 (ok) e 1/99 (mancata).
func TestGiudicaRigheEBordiDellE(t *testing.T) {
	r := riassuntoBuono()
	r.Casi, r.TutteGiuste, r.Illeggibili, r.Rifiutati = 3, 2, 0, map[string]int{"ai:http:500": 2}
	testo := strings.Join(Giudica(r, fileDelVerdetto, 1, true).Righe(), "\n") + "\n"
	for _, riga := range []string{"  a. schede tutte giuste: 66,6% (2/3), soglia almeno 85%: mancata\n",
		"  e. rifiuti: 66,7% (2/3), soglia al più 1%: mancata\n"} {
		if !strings.Contains(testo, riga) {
			t.Errorf("manca %q:\n%s", riga, testo)
		}
	}
	for casi, ok := range map[int]bool{100: true, 99: false} {
		r := riassuntoBuono()
		r.Casi, r.TutteGiuste, r.Illeggibili, r.Rifiutati = casi, casi, 1, nil
		for _, s := range Giudica(r, fileDelVerdetto, 1, true).Soglie {
			if s.Nome == "risposte illeggibili" && s.OK != ok {
				t.Errorf("1/%d: %s", casi, s.Riga())
			}
		}
	}
}
