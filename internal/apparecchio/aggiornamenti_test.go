package apparecchio

import (
	"strings"
	"testing"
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
