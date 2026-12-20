package giornale

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Slice 211c (D-220, risposta A): il campo id facoltativo, uguale all'id della richiesta di scambio, nel formato 1.

const idProva = "0123456789abcdef0123456789abcdef"

// IniziaConId scrive l'id nel giornale; Leggi lo ridà; Passo e Fine lo tengono. Inizia senza id non scrive il campo.
func TestIniziaConId(t *testing.T) {
	dati := t.TempDir()
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	op, err := IniziaConId(l, clock.NuovoFinto(oraProva), "aggiornamento", "1.4.0", "1.5.0", idProva, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if err := op.Passo(2); err != nil {
		t.Fatal(err)
	}
	if let := Leggi(dati); let.Stato != InCorso || let.Reg == nil || let.Reg.Id != idProva {
		t.Fatalf("lettura: %+v", let)
	}
	if err := op.Fine(EsitoRiuscita, ""); err != nil {
		t.Fatal(err)
	}
	if let := Leggi(dati); let.Stato != Riuscita || let.Reg.Id != idProva {
		t.Fatalf("lettura: %+v", let)
	}
	op2, err := Inizia(l, clock.NuovoFinto(oraProva), "aggiornamento", "1.5.0", "1.6.0", []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	_ = op2
	b, err := os.ReadFile(filepath.Join(dati, NomeGiornale))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"id"`) {
		t.Errorf("id scritto senza id:\n%s", b)
	}
}

// Un id che non è di 32 cifre esadecimali minuscole non si scrive e non si legge (illeggibile); un id con una
// risoluzione a mano è illeggibile.
func TestIdNonValido(t *testing.T) {
	dati := t.TempDir()
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	for _, id := range []string{"x", strings.ToUpper(idProva), idProva + "0", idProva[:31] + "g"} {
		if _, err := IniziaConId(l, clock.NuovoFinto(oraProva), "aggiornamento", "1", "2", id, []string{"a"}); err == nil {
			t.Errorf("id %q accettato", id)
		}
		scriviGrezzo(t, dati, registrazioneJSON(t, func(r *Registrazione) { r.Id = id }))
		if let := Leggi(dati); let.Stato != Illeggibile {
			t.Errorf("id %q: %v", id, let.Stato)
		}
	}
	scriviGrezzo(t, dati, `{"formato":1,"passo":0,"id":"`+idProva+`","risolta_a_mano":{"quando":"2026-12-17T20:30:00Z","storico":"x","stato_prima":"y"}}`)
	if let := Leggi(dati); let.Stato != Illeggibile {
		t.Errorf("risoluzione con id: %v", let.Stato)
	}
	scriviGrezzo(t, dati, registrazioneJSON(t, func(r *Registrazione) { r.Id = idProva }))
	if let := Leggi(dati); let.Stato != Riuscita || let.Reg.Id != idProva {
		t.Errorf("id valido: %+v", let)
	}
}
