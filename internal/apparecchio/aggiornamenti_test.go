package apparecchio

import (
	"strings"
	"testing"
	"time"
)

// Canale e indirizzo degli aggiornamenti da internet (slice 213, D-223): proprietà della macchina, nel file
// dell'apparecchio. Il canale manca = stabile; l'indirizzo manca = controllo spento, nessun predefinito.
func TestCanaleEIndirizzoAggiornamenti(t *testing.T) {
	c, err := LeggiCon(scrivi(t, "# niente\n"), Regole{SoloForma: true})
	if err != nil || c.Canale() != "stabile" || c.IndirizzoAggiornamenti != "" {
		t.Fatalf("predefiniti: %q %q %v", c.Canale(), c.IndirizzoAggiornamenti, err)
	}
	if c, err := LeggiCon(scrivi(t, ""), Regole{SoloForma: true}); err != nil || c.Canale() != "stabile" {
		t.Errorf("file vuoto: %q %v", c.Canale(), err)
	}
	c, err = LeggiCon(scrivi(t, "aggiornamenti_canale = beta\naggiornamenti_indirizzo = https://Aggiornamenti.esempio.it/gestrip/\n"),
		Regole{SoloForma: true})
	if err != nil || c.Canale() != "beta" || c.IndirizzoAggiornamenti != "https://Aggiornamenti.esempio.it/gestrip" {
		t.Fatalf("beta e indirizzo: %q %q %v", c.Canale(), c.IndirizzoAggiornamenti, err)
	}
	c, err = LeggiCon(scrivi(t, "aggiornamenti_canale = stabile\naggiornamenti_indirizzo = https://192.0.2.7:8443\n"), Regole{SoloForma: true})
	if err != nil || c.Canale() != "stabile" || c.IndirizzoAggiornamenti != "https://192.0.2.7:8443" {
		t.Fatalf("stabile e IP: %q %q %v", c.Canale(), c.IndirizzoAggiornamenti, err)
	}
	for _, testo := range []string{
		"aggiornamenti_canale = Beta\n",
		"aggiornamenti_canale = nightly\n",
		"aggiornamenti_canale = \n",
		"aggiornamenti_canale = beta\naggiornamenti_canale = stabile\n",
		"aggiornamenti_indirizzo = http://aggiornamenti.esempio.it\n",
		"aggiornamenti_indirizzo = ftp://aggiornamenti.esempio.it\n",
		"aggiornamenti_indirizzo = https://utente:segreto@aggiornamenti.esempio.it\n",
		"aggiornamenti_indirizzo = https://aggiornamenti.esempio.it/?canale=beta\n",
		"aggiornamenti_indirizzo = https://aggiornamenti.esempio.it/#x\n",
		"aggiornamenti_indirizzo = https://aggiornamenti.esempio.it/a/../b\n",
		"aggiornamenti_indirizzo = https://aggiornamenti.esempio.it/a%2Fb\n",
		"aggiornamenti_indirizzo = https://\n",
		"aggiornamenti_indirizzo = aggiornamenti.esempio.it\n",
		"aggiornamenti_indirizzo = \n",
	} {
		_, err := LeggiCon(scrivi(t, testo), Regole{SoloForma: true})
		if err == nil {
			t.Errorf("%q accettato", strings.TrimSpace(testo))
			continue
		}
		if strings.HasPrefix(testo, "aggiornamenti_canale") && strings.Count(testo, "\n") == 1 && !strings.Contains(err.Error(), "stabile") {
			t.Errorf("%q: il messaggio non dice i valori ammessi: %v", strings.TrimSpace(testo), err)
		}
	}
}

// La riga «demo» (slice 268, D-263): si o no, scritti così; ogni altro valore, o la riga due volte, è un errore.
func TestRigaDemo(t *testing.T) {
	for testo, atteso := range map[string]bool{"": false, "demo = no\n": false, "demo = si\n": true} {
		if c, err := LeggiCon(scrivi(t, testo), Regole{}); err != nil || c.Demo != atteso {
			t.Errorf("%q: %v %v", testo, c.Demo, err)
		}
	}
	for _, testo := range []string{"demo = sì\n", "demo = 1\n", "demo = \n", "demo = SI\n", "demo = si\ndemo = si\n"} {
		if _, err := LeggiCon(scrivi(t, testo), Regole{}); err == nil {
			t.Errorf("%q accettata", testo)
		}
	}
}

// La riga demo_ricambio (slice 270, D-267): ore intere da 1h a 24h; il resto è un errore. Con «demo = si» e senza la riga la
// lettura riesce, e il rifiuto è di serve.
func TestDemoRicambio(t *testing.T) {
	for testo, atteso := range map[string]time.Duration{"": 0, "demo = si\n": 0, "demo_ricambio = 1h\n": time.Hour,
		"demo = si\ndemo_ricambio = 2h\n": 2 * time.Hour, "demo = no\ndemo_ricambio = 24h\n": 24 * time.Hour} {
		c, err := Leggi(scrivi(t, testo))
		if err != nil || c.DemoRicambio != atteso {
			t.Errorf("%q: %v %v", testo, c.DemoRicambio, err)
		}
	}
	for _, v := range []string{"", "2", "0h", "25h", "-1h", "+2h", "02h", "2 h", "90m", "1h30m", "2H", "2h\ndemo_ricambio = 2h"} {
		if c, err := Leggi(scrivi(t, "demo = si\ndemo_ricambio = "+v+"\n")); err == nil || c.DemoRicambio != 0 {
			t.Errorf("%q accettata: %v", v, c.DemoRicambio)
		}
	}
}
