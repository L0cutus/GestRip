package versione

import (
	"errors"
	"testing"
)

// Senza -ldflags il programma è «sviluppo».
func TestVersioneDiDefault(t *testing.T) {
	if Versione != Sviluppo || Sviluppo != "sviluppo" {
		t.Fatalf("Versione = %q, attesa %q", Versione, "sviluppo")
	}
}

// Le forme accettate: MAJOR.MINOR.PATCH con -beta.N facoltativo.
func TestAnalizzaBuone(t *testing.T) {
	casi := []struct {
		testo  string
		attesa V
	}{
		{"0.0.0", V{}},
		{"1.2.3", V{Major: 1, Minor: 2, Patch: 3}},
		{"10.20.30", V{Major: 10, Minor: 20, Patch: 30}},
		{"1.3.0-beta.1", V{Major: 1, Minor: 3, Beta: 1}},
		{"1.3.0-beta.10", V{Major: 1, Minor: 3, Beta: 10}},
		{"999999999.0.0", V{Major: 999999999}},
	}
	for _, c := range casi {
		v, err := Analizza(c.testo)
		if err != nil {
			t.Errorf("%q: %v", c.testo, err)
			continue
		}
		if v != c.attesa {
			t.Errorf("%q = %+v, atteso %+v", c.testo, v, c.attesa)
		}
		if v.String() != c.testo {
			t.Errorf("%q torna testo %q", c.testo, v.String())
		}
		canale := CanaleStabile
		if c.attesa.Beta > 0 {
			canale = CanaleBeta
		}
		if v.Canale() != canale {
			t.Errorf("%q: canale %q, atteso %q", c.testo, v.Canale(), canale)
		}
	}
}

// Ogni forma diversa si rifiuta: niente zeri iniziali, spazi, «v», altri suffissi, beta.0.
func TestAnalizzaCattive(t *testing.T) {
	cattive := []string{
		"", "sviluppo", "1", "1.2", "1.2.3.4", "v1.2.3", "V1.2.3", " 1.2.3", "1.2.3 ", "1.2.3\n",
		"01.2.3", "1.02.3", "1.2.03", "00.0.0", "1..3", ".1.2", "1.2.", "-1.2.3", "+1.2.3", "1.2.-3",
		"1.2.3-beta", "1.2.3-beta.", "1.2.3-beta.0", "1.2.3-beta.01", "1.2.3-beta.-1", "1.2.3-beta.1a",
		"1.2.3-rc.1", "1.2.3-Beta.1", "1.2.3-beta.1+build", "1.2.3+build", "1.2.3-beta.1-beta.2",
		"1.2.3-alpha", "1.2.3-", "１.2.3", "1.2.3-beta.１", "1.2.3-beta1", "1.2.3beta.1",
		"18446744073709551616.0.0", "1.2.3-beta.18446744073709551616", "1.2.x", "a.b.c", "1.2.0-1", "1.2.0-",
	}
	for _, s := range cattive {
		if v, err := Analizza(s); err == nil {
			t.Errorf("%q accettata come %+v", s, v)
		} else if !errors.Is(err, ErrVersioneNonValida) {
			t.Errorf("%q: errore %v, atteso ErrVersioneNonValida", s, err)
		}
	}
	if _, err := Analizza("1.2.3" + string(make([]byte, 80))); err == nil {
		t.Error("testo lunghissimo accettato")
	}
}

// Il confronto alla semver: la beta viene prima della stabile, beta.2 prima di beta.10.
func TestConfronta(t *testing.T) {
	ordine := []string{
		"0.0.0", "0.0.1", "0.1.0", "0.9.9", "0.10.0", "1.0.0-beta.1", "1.0.0-beta.2", "1.0.0-beta.10",
		"1.0.0", "1.0.1", "1.2.0-beta.3", "1.2.0", "1.10.0", "2.0.0-beta.1", "2.0.0", "10.0.0",
	}
	for i := range ordine {
		for j := range ordine {
			a, b := deve(t, ordine[i]), deve(t, ordine[j])
			atteso := 0
			if i < j {
				atteso = -1
			} else if i > j {
				atteso = 1
			}
			if c := a.Confronta(b); c != atteso {
				t.Errorf("%s confronta %s = %d, atteso %d", ordine[i], ordine[j], c, atteso)
			}
		}
	}
}

func deve(t *testing.T, s string) V {
	t.Helper()
	v, err := Analizza(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
