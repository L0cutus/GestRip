package aggiornamenti

import "testing"

// SottoRitirata (slice 244, D-244): conta solo il primo nome sotto la cartella dei download.
func TestSottoRitirata(t *testing.T) {
	const cart = "/dati/aggiornamenti"
	for _, c := range []struct {
		sorgente string
		attesa   bool
	}{
		{cart + "/.ritirata-1.4.0", true},
		{cart + "/.ritirata-1.4.0/", true},
		{cart + "/.ritirata-1.4.0/dentro/ancora", true},
		{cart + "/.ritirata-", true},
		{cart, false},
		{cart + "/1.4.0", false},
		{cart + "/1.4.0/.ritirata-1.4.0", false},
		{cart + "/.ritirataX", false},
		{cart + "/.ritirata", false},
		{cart + "/ritirata-1.4.0", false},
		{cart + "/x.ritirata-1.4.0", false},
		{cart + "/.estrazione-1", false},
		{"/dati", false},
		{"/dati/.ritirata-1.4.0", false},
		{"/dati/aggiornamenti.ritirata-1.4.0", false},
		{"/dati/aggiornamenti2/.ritirata-1.4.0", false},
		{"/altrove/.ritirata-1.4.0", false},
	} {
		if ha := SottoRitirata(cart, c.sorgente); ha != c.attesa {
			t.Errorf("SottoRitirata(%q) = %v, attesa %v", c.sorgente, ha, c.attesa)
		}
	}
}
