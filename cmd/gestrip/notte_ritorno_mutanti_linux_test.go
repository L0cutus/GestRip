package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// Quarto giro della 215b: test che uccidono mutanti rimasti vivi (M08, M26, M27, M36).

// M08: con un'altra operazione in corso (giornale «in corso», lucchetto tenuto) aggiornamentoDaDisfare rifiuta senza
// *decadenza (passeggero); con il giornale «interrotta» sì.
func TestAggiornamentoDaDisfareInCorsoNonDecade(t *testing.T) {
	p := nuovaProvaRitorno(t)
	l, err := giornale.Prendi(p.dati)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := giornale.IniziaConId(l, p.orologio, operazioneTornaIndietro, "1.5.0", "1.4.0", idTorna, passiTornaIndietro); err != nil {
		t.Fatal(err)
	}
	if s := giornale.Leggi(p.dati).Stato; s != giornale.InCorso {
		t.Fatalf("stato %v", s)
	}
	_, err = p.a.aggiornamentoDaDisfare()
	if d := (*decadenza)(nil); err == nil || errors.As(err, &d) {
		t.Fatalf("in corso: %v (decadenza %v)", err, d != nil)
	}
	_ = l.Rilascia() // senza Fine: «interrotta»
	if s := giornale.Leggi(p.dati).Stato; s != giornale.Interrotta {
		t.Fatalf("stato %v", s)
	}
	_, err = p.a.aggiornamentoDaDisfare()
	if d := (*decadenza)(nil); !errors.As(err, &d) {
		t.Fatalf("interrotta: %v", err)
	}
}

// M26: anche la sola versione di prima diversa fa decadere.
func TestRitornoUgualeGuardaLaVersioneDiPrima(t *testing.T) {
	rif := aggiornamentoFatto{id: idAggiorna, a: "1.5.0", da: "1.2.0"}
	p := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneTornaIndietro, Riferimento: idAggiorna,
		Attuale: "1.5.0", DiPrima: "1.1.0"}
	if d := (*decadenza)(nil); !errors.As(ritornoUguale(rif, p), &d) {
		t.Fatal("versione di prima diversa non decade")
	}
	p.DiPrima = "1.2.0"
	if err := ritornoUguale(rif, p); err != nil {
		t.Fatalf("uguale: %v", err)
	}
}

// M27: il ricontrollo sotto i lucchetti guarda prima che il ritorno sia quello prenotato, e solo dopo lancia la
// versione di prima per il marcatore.
func TestControlloDelRitornoPrimaIlRiferimento(t *testing.T) {
	p := nuovaProvaRitorno(t)
	chiamate := 0
	vecchio := controllaVersioneDiPrima
	t.Cleanup(func() { controllaVersioneDiPrima = vecchio })
	controllaVersioneDiPrima = func(context.Context, string, string) error {
		chiamate++
		return nil
	}
	b := p.a.ambienteDelRitornoNotte(p.file, ritornoPrenotato(), new(bool))
	altro := aggiornamentoFatto{id: strings.Repeat("e", 32), a: "1.5.0", da: "1.4.0"}
	if d := (*decadenza)(nil); !errors.As(b.controlloDelRitorno(context.Background(), altro), &d) || chiamate != 0 {
		t.Fatalf("altro riferimento: decadenza %v, marcatore chiamato %d volte", d != nil, chiamate)
	}
	stesso := aggiornamentoFatto{id: idAggiorna, a: "1.5.0", da: "1.4.0"}
	if err := b.controlloDelRitorno(context.Background(), stesso); err != nil || chiamate != 1 {
		t.Fatalf("stesso: %v, %d chiamate", err, chiamate)
	}
}

// M36: la prenotazione diventa un «aggiorna» valido fra la prima lettura e il lucchetto: notte si ferma con
// errCambiataAdesso, non tocca la prenotazione nuova e non parte niente.
func TestNotteRitornoDiventaAggiornaSottoIlLucchetto(t *testing.T) {
	p := nuovaProvaRitorno(t)
	nuova := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: "1.6.0",
		SHA256: strings.Repeat("ab", 32), Utente: "titolare@example.com", Quando: oraChiusa}
	vecchio := primaDelLucchettoNotte
	t.Cleanup(func() { primaDelLucchettoNotte = vecchio })
	var scritti []byte
	primaDelLucchettoNotte = func() {
		if err := prenotazione.Scrivi(p.file, nuova); err != nil {
			t.Fatal(err)
		}
		scritti, _ = os.ReadFile(p.file)
	}
	prima := giornale.Leggi(p.dati)
	out, err := p.notte()
	if !errors.Is(err, errCambiataAdesso) || codiceAggiorna(err) != uscitaNienteCambiato {
		t.Fatalf("%v\n%s", err, out)
	}
	b, _ := os.ReadFile(p.file)
	letta, presente, errL := prenotazione.Leggi(p.file)
	if errL != nil || !presente || !letta.Attiva() || letta.Operazione != prenotazione.OperazioneAggiorna ||
		letta.Versione != "1.6.0" || letta.UltimoTentativo != nil || len(scritti) == 0 || string(b) != string(scritti) {
		t.Fatalf("prenotazione nuova toccata: %+v %v", letta, errL)
	}
	if dopo := giornale.Leggi(p.dati); len(p.eventi) != 0 || dopo.Stato != prima.Stato || dopo.Reg.Id != prima.Reg.Id {
		t.Fatalf("partito qualcosa: %v, giornale %v → %v", p.eventi, prima.Stato, dopo.Stato)
	}
}
