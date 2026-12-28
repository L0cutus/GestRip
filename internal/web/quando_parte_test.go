package web

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Slice 264 (D-260): «stasera» e «domani sera» della pagina sulla stessa tabella con cui cmd/gestrip prova quando parte
// gestrip notte.
func TestQuandoParteTabellaInComune(t *testing.T) {
	b, err := os.ReadFile("testdata/quando_parte.txt")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for r := range strings.Lines(string(b)) {
		if strings.HasPrefix(r, "#") {
			continue
		}
		c := strings.Split(strings.TrimSpace(r), " | ")
		fatta, err := time.Parse(time.RFC3339Nano, c[0])
		if err != nil || len(c) != 3 {
			t.Fatalf("%q %v", r, err)
		}
		n++
		if q := quandoParte(fatta); q != c[1] {
			t.Errorf("%s: %s, attesa %s", c[0], q, c[1])
		}
	}
	if n < 10 {
		t.Fatalf("%d casi", n)
	}
}
