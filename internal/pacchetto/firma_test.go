package pacchetto

import (
	"testing"

	"aead.dev/minisign"
)

// VerificaFirma (slice 213): le stesse regole della firma del manifest per un altro file firmato (l'indice degli
// aggiornamenti), con il commento fidato restituito e il nome del file nei messaggi.
func TestVerificaFirma(t *testing.T) {
	k, altra := nuovaChiaveFinta(t), nuovaChiaveFinta(t)
	dati := []byte(`{"formato":1}`)
	firma := k.firmaPrehashed(t, dati, "gestrip-indice stabile 1.3.0")
	c, err := VerificaFirma(dati, firma, []minisign.PublicKey{k.pub}, "indice.json")
	if err != nil || c != "gestrip-indice stabile 1.3.0" {
		t.Fatalf("buona: %q %v", c, err)
	}
	if _, err := VerificaFirma(append(dati, ' '), firma, []minisign.PublicKey{k.pub}, "indice.json"); err == nil ||
		err.Error() != "firma non valida: indice.json o la sua firma sono stati cambiati" {
		t.Errorf("dati cambiati: %v", err)
	}
	if _, err := VerificaFirma(dati, firma, []minisign.PublicKey{altra.pub}, "indice.json"); err == nil {
		t.Error("chiave sconosciuta accettata")
	}
	if _, err := VerificaFirma(dati, []byte("niente"), []minisign.PublicKey{k.pub}, "indice.json"); err == nil ||
		err.Error() != "indice.json.minisig non è una firma minisign nella forma attesa" {
		t.Errorf("firma storta: %v", err)
	}
	if _, err := VerificaFirma(dati, minisign.SignWithComments(k.priv, dati, "x", "y"), []minisign.PublicKey{k.pub}, "indice.json"); err == nil {
		t.Error("firma non prehashed accettata")
	}
	if _, err := VerificaFirma(dati, firma, nil, "indice.json"); err == nil {
		t.Error("senza chiavi accettata")
	}
	// Con le chiavi del programma (vuote fino alla D-201) tutto si rifiuta.
	if _, err := VerificaFirmaConChiaviDelProgramma(dati, firma, "indice.json"); err == nil {
		t.Error("chiavi del programma: accettata")
	}
}
