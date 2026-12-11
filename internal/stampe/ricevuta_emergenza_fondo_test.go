package stampe

import (
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/pdf"
)

// inventario: EME-15
// Il margine in basso di @page (18 mm) vale anche quando il testo arriva in fondo: con una testa così lunga da passare
// alla pagina dopo, ogni riga di ogni pagina resta fra 18 e 279 mm, la prima pagina arriva a meno di una riga dal fondo
// (il salto non è troppo presto) e la testa continua sulla seconda dal margine in alto.
func TestRicevutaEmergenzaMargineInBasso(t *testing.T) {
	r := ricevutaFixture(false)
	r.Negozio.Nome = strings.Repeat("Bottega Sintetica ", 200)
	l, _ := leggiRicevutaEmergenza(t, r)
	if len(l.Pagine) < 2 {
		t.Fatalf("il testo non passa alla pagina dopo: %d pagine", len(l.Pagine))
	}
	for i, p := range l.Pagine {
		piuBasso, piuAlto := 0.0, 1000.0
		for _, x := range p.Righe {
			alto := x.Y - pdf.Ascesa*x.Corpo*mmPerPt
			basso := x.Y + pdf.Discesa*x.Corpo*mmPerPt
			if alto < 18-0.01 || basso > 279+0.01 {
				t.Errorf("pagina %d: riga fuori dai margini (%.2f–%.2f): %+v", i+1, alto, basso, x)
			}
			piuBasso, piuAlto = max(piuBasso, basso), min(piuAlto, alto)
		}
		if i == 0 && piuBasso < 279-pdf.AltezzaRiga(pdf.Casella{Corpo: 15}) {
			t.Errorf("la prima pagina finisce a %.2f mm, troppo presto", piuBasso)
		}
		if i == 1 && piuAlto > 18+1 {
			t.Errorf("pagina %d: comincia a %.2f mm invece che dal margine in alto", i+1, piuAlto)
		}
	}
}
