package aggiorna

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStatoDiAltraVersione(t *testing.T) {
	const buono = `{"formato":1,"massimo":"1.0.0","ultimo_scambio":{"esito":"","id":"","da":"","a":"","quando":"","messaggio":""}}`
	for _, c := range []struct {
		da, a string
		vuole bool
	}{
		{"", "", false},
		{`"formato":1`, `"formato":2`, true},
		{`"esito":""`, `"esito":"nuovo"`, true},
		{`"formato":1`, `"formato":1,"in_più":1`, true},
		{`"esito":""`, `"esito":"","in_più":1`, true},
		{`"massimo"`, `"massimp"`, false}, // manca un campo di oggi: è rovinato
		{`"id"`, `"ie"`, false},
		{`}}`, `}`, false},
	} {
		if StatoDiAltraVersione([]byte(strings.Replace(buono, c.da, c.a, 1))) != c.vuole {
			t.Errorf("%+v", c)
		}
	}
}

func TestScriviRicostruitoNonSovrascrive(t *testing.T) {
	f := filepath.Join(t.TempDir(), "stato.json")
	sc := Scambio{Esito: EsitoFallito, Id: strings.Repeat("7", LunghezzaId), A: "1.0.0", Quando: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)}
	if err := ScriviRicostruito(f, "1.0.0", sc); err != nil {
		t.Fatal(err)
	}
	prima, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := ScriviRicostruito(f, "2.0.0", sc); err == nil {
		t.Error("sovrascritto")
	}
	if b, err := os.ReadFile(f); err != nil || string(b) != string(prima) {
		t.Errorf("%s %v", b, err)
	}
}
