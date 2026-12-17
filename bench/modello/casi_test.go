package modello

import "testing"

// I quattro banchi sono nel binario, non vuoti, e File dice tutti e soli quelli incorporati.
func TestBanchiIncorporati(t *testing.T) {
	for _, f := range File {
		b, err := Leggi(f)
		if err != nil || len(b) == 0 {
			t.Errorf("%s: %d byte, %v", f, len(b), err)
		}
	}
	voci, err := banchi.ReadDir(".")
	if err != nil || len(voci) != len(File) {
		t.Errorf("%d file incorporati, %v", len(voci), err)
	}
}
