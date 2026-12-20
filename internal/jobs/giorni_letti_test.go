package jobs

import (
	"context"
	"testing"
	"time"
)

// Slice 211c (D-220, risposta H): gestrip aggiorna deve sapere se i giorni di apertura sono stati letti davvero o se
// vale il ripiego martedì–sabato dei lavori automatici (che non cambia). GiorniLetti lo dice.
func TestGiorniLetti(t *testing.T) {
	d, _ := apriDB(t)
	c, err := LeggiConfig(context.Background(), d.Lettura)
	if err != nil {
		t.Fatal(err)
	}
	if c.GiorniLetti() || !c.Aperto(time.Tuesday) || c.Aperto(time.Monday) {
		t.Errorf("senza riga: letti %v, martedì %v, lunedì %v", c.GiorniLetti(), c.Aperto(time.Tuesday), c.Aperto(time.Monday))
	}
	for _, v := range []string{"", "lunedì", "0,2", "8", "2,,3"} {
		imposta(t, d, ChiaveGiorniApertura, v)
		c, err := LeggiConfig(context.Background(), d.Lettura)
		if err != nil {
			t.Fatal(err)
		}
		if c.GiorniLetti() || !c.Aperto(time.Tuesday) || c.Aperto(time.Monday) {
			t.Errorf("giorni %q: letti %v (il ripiego martedì–sabato dei lavori resta)", v, c.GiorniLetti())
		}
	}
	imposta(t, d, ChiaveGiorniApertura, "1,3")
	c, err = LeggiConfig(context.Background(), d.Lettura)
	if err != nil {
		t.Fatal(err)
	}
	if !c.GiorniLetti() || !c.Aperto(time.Monday) || c.Aperto(time.Tuesday) {
		t.Errorf("giorni «1,3»: letti %v", c.GiorniLetti())
	}
	if (Config{}).GiorniLetti() {
		t.Error("Config zero: letti")
	}
}
