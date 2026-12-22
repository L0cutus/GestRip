package prenotazione

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// Il ritorno prenotato (slice 215b, D-231): l'operazione «torna-indietro» con i suoi campi (riferimento, attuale, di
// prima) e la lettura rigorosa per operazione.

const idDiProva = "0123456789abcdef0123456789abcdef"

func ritornoValido() Prenotazione {
	return Prenotazione{Operazione: OperazioneTornaIndietro, Attuale: "1.5.0", DiPrima: "1.4.0", Riferimento: idDiProva,
		Utente: "titolare@example.com", Quando: quando}
}

// Scrittura e lettura del ritorno: i suoi campi tornano uguali, quelli dell'aggiornamento non ci sono nel file.
func TestScriviELeggiRitorno(t *testing.T) {
	file := Percorso(t.TempDir())
	p := ritornoValido()
	p.UltimoTentativo = &Tentativo{Quando: quando.Add(time.Hour), Motivo: "negozio aperto"}
	if err := Scrivi(file, p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	for _, c := range []string{`"operazione":"torna-indietro"`, `"riferimento":"` + idDiProva + `"`, `"attuale":"1.5.0"`,
		`"di_prima":"1.4.0"`} {
		if !strings.Contains(string(b), c) {
			t.Errorf("manca %s: %s", c, b)
		}
	}
	for _, c := range []string{`"versione"`, `"sha256"`} {
		if strings.Contains(string(b), c) {
			t.Errorf("c'è %s: %s", c, b)
		}
	}
	l, presente, err := Leggi(file)
	if err != nil || !presente || !l.Attiva() || l.Operazione != OperazioneTornaIndietro || l.Attuale != "1.5.0" ||
		l.DiPrima != "1.4.0" || l.Riferimento != idDiProva || l.Versione != "" || l.SHA256 != "" ||
		l.UltimoTentativo.Motivo != "negozio aperto" {
		t.Fatalf("%+v %v %v", l, presente, err)
	}
	// Nel file dell'aggiornamento non ci sono i campi del ritorno.
	if err := Scrivi(file, valida()); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(file)
	for _, c := range []string{`"riferimento"`, `"attuale"`, `"di_prima"`} {
		if strings.Contains(string(b), c) {
			t.Errorf("aggiorna con %s: %s", c, b)
		}
	}
}

// Lettura rigorosa per operazione: ciascuna vuole i suoi campi e nessuno dell'altra (nemmeno null).
func TestLetturaRigorosaRitorno(t *testing.T) {
	buono := `{"formato":1,"operazione":"torna-indietro","riferimento":"` + idDiProva + `","attuale":"1.5.0",` +
		`"di_prima":"1.4.0","utente":"titolare@example.com","prenotata":"2026-12-22T10:00:00Z"}`
	if _, err := Decodifica([]byte(buono)); err != nil {
		t.Fatalf("il buono: %v", err)
	}
	conDecaduta := strings.Replace(buono, `}`, `,"decaduta":{"quando":"2026-12-22T22:00:00Z","motivo":"cambiato"}}`, 1)
	if p, err := Decodifica([]byte(conDecaduta)); err != nil || p.Attiva() {
		t.Fatalf("decaduta: %+v %v", p, err)
	}
	casi := map[string]string{
		"con la versione":       strings.Replace(buono, `"utente"`, `"versione":"1.5.0","utente"`, 1),
		"con versione null":     strings.Replace(buono, `"utente"`, `"versione":null,"utente"`, 1),
		"con lo sha256":         strings.Replace(buono, `"utente"`, `"sha256":"`+strings.Repeat("ab", 32)+`","utente"`, 1),
		"senza riferimento":     strings.Replace(buono, `"riferimento":"`+idDiProva+`",`, ``, 1),
		"riferimento null":      strings.Replace(buono, `"`+idDiProva+`"`, `null`, 1),
		"riferimento corto":     strings.Replace(buono, idDiProva, "0123", 1),
		"riferimento maiuscolo": strings.Replace(buono, idDiProva, strings.ToUpper(idDiProva), 1),
		"senza attuale":         strings.Replace(buono, `"attuale":"1.5.0",`, ``, 1),
		"senza di prima":        strings.Replace(buono, `"di_prima":"1.4.0",`, ``, 1),
		"attuale storta":        strings.Replace(buono, `"attuale":"1.5.0"`, `"attuale":"01.5.0"`, 1),
		"di prima storta":       strings.Replace(buono, `"di_prima":"1.4.0"`, `"di_prima":"uno"`, 1),
		"stessa versione":       strings.Replace(buono, `"di_prima":"1.4.0"`, `"di_prima":"1.5.0"`, 1),
		"campo ripetuto":        strings.Replace(buono, `"attuale":"1.5.0",`, `"attuale":"1.5.0","attuale":"1.5.0",`, 1),
		"campo sconosciuto":     strings.Replace(buono, `"attuale"`, `"altro":1,"attuale"`, 1),
	}
	for nome, c := range casi {
		if _, err := Decodifica([]byte(c)); !errors.Is(err, ErrIlleggibile) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	// L'aggiornamento con un campo del ritorno, anche null, è illeggibile.
	aggiorna := `{"formato":1,"operazione":"aggiorna","versione":"1.5.0","sha256":"` + strings.Repeat("ab", 32) +
		`","utente":"titolare@example.com","prenotata":"2026-12-22T10:00:00Z"}`
	for nome, campo := range map[string]string{"riferimento": `"riferimento":"` + idDiProva + `",`,
		"attuale": `"attuale":"1.5.0",`, "di_prima": `"di_prima":"1.4.0",`, "riferimento null": `"riferimento":null,`} {
		c := strings.Replace(aggiorna, `"utente"`, campo+`"utente"`, 1)
		if _, err := Decodifica([]byte(c)); !errors.Is(err, ErrIlleggibile) {
			t.Errorf("aggiorna con %s: %v", nome, err)
		}
	}
}

// Un ritorno con campi mancanti o dell'altra operazione non si scrive.
func TestScriviRifiutaRitornoNonValido(t *testing.T) {
	file := Percorso(t.TempDir())
	for nome, cambia := range map[string]func(*Prenotazione){
		"con versione":      func(p *Prenotazione) { p.Versione = "1.5.0" },
		"con sha256":        func(p *Prenotazione) { p.SHA256 = strings.Repeat("ab", 32) },
		"senza riferimento": func(p *Prenotazione) { p.Riferimento = "" },
		"senza di prima":    func(p *Prenotazione) { p.DiPrima = "" },
		"stessa versione":   func(p *Prenotazione) { p.DiPrima = p.Attuale },
	} {
		p := ritornoValido()
		cambia(&p)
		if err := Scrivi(file, p); err == nil {
			t.Errorf("%s: scritta", nome)
		}
	}
	p := valida()
	p.Riferimento = idDiProva
	if err := Scrivi(file, p); err == nil {
		t.Error("aggiorna con il riferimento: scritta")
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file creato: %v", err)
	}
}
