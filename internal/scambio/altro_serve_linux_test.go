package scambio

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Un gestrip serve lanciato a mano, che systemd non ferma, tiene il database (voce 87; slice 285, D-287): l'aiutante non sposta niente.

// altroServe è quel serve: tiene il lucchetto condiviso fino alla fine della prova, e i dati che ha aperto non devono spostarsi.
func altroServe(t *testing.T, dati string) {
	t.Helper()
	l, err := giornale.TieniServe(dati)
	if err != nil {
		t.Errorf("l'altro serve non parte: %v", err)
		return
	}
	t.Cleanup(func() { _ = l.Rilascia() })
}

// saluteConAltroServe: mentre si prova la versione avviata, e non risponde, qualcuno lancia un altro serve.
type saluteConAltroServe struct {
	Salute
	parte func()
}

func (s *saluteConAltroServe) Prova(ctx context.Context) error {
	if s.parte != nil {
		s.parte()
		s.parte = nil
	}
	return s.Salute.Prova(ctx)
}

func TestAltroServeGiàAcceso(t *testing.T) {
	t.Run("aggiornamento", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		altroServe(t, p.a.cartellaDati)
		db := inodo(t, filepath.Join(p.a.cartellaDati, NomeDatabase))
		esito, err := p.a.esegui(context.Background())
		if err == nil || esito != aggiorna.EsitoFallitoPrima {
			t.Fatalf("%q %v", esito, err)
		}
		s, _ := p.stato(t)
		if m := s.UltimoScambio.Messaggio; !strings.HasPrefix(m, aggiorna.MotivoAltroServe) || strings.Count(m, "un altro GestRip") != 1 {
			t.Errorf("messaggio %q", m)
		}
		if p.corrente(t) != "1.0.0" || inodo(t, filepath.Join(p.a.cartellaDati, NomeDatabase)) != db || slices.Contains(p.chiamate, "copiadb") {
			t.Errorf("toccato: current %s, %v", p.corrente(t), p.chiamate)
		}
		if p.chiamate[len(p.chiamate)-1] != "avvia" {
			t.Errorf("servizio non riavviato: %v", p.chiamate)
		}
	})
	t.Run("torna-indietro", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		altroServe(t, p.a.cartellaDati)
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, aggiorna.MotivoAltroServe)
		p.chiamateUguali(t, "versione "+CapacitaTornaIndietro, "ferma", "esito", "avvia")
		p.nienteToccato(t)
		p.nienteMessoDaParte(t)
	})
}

// File che manca (comando di una versione che non lo creava): non si sa se c'è un altro serve, quindi niente.
func TestLucchettoDiServeMancante(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	f := filepath.Join(p.a.cartellaDati, giornale.NomeLucchettoServe)
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	p.a.servizio = servizioSenzaLucchetto{p}
	esito, err := p.a.esegui(context.Background())
	if err == nil || esito != aggiorna.EsitoFallitoPrima || !strings.Contains(err.Error(), "non si sa se un altro GestRip") {
		t.Fatalf("%q %v", esito, err)
	}
	if _, err := os.Lstat(f); !os.IsNotExist(err) {
		t.Errorf("creato da root: %v", err)
	}
	if p.corrente(t) != "1.0.0" || slices.Contains(p.chiamate, "copiadb") {
		t.Errorf("toccato: %v", p.chiamate)
	}
}

// servizioSenzaLucchetto è servizioFinto senza la prova del lucchetto, che creerebbe il file.
type servizioSenzaLucchetto struct{ p *prova }

func (s servizioSenzaLucchetto) Ferma(ctx context.Context) error { return s.p.passoCtx(ctx, "ferma") }
func (s servizioSenzaLucchetto) Avvia(ctx context.Context) error { return s.p.passoCtx(ctx, "avvia") }
func (s servizioSenzaLucchetto) Stato(ctx context.Context) (StatoServizio, error) {
	return servizioFinto(s).Stato(ctx)
}

// L'altro serve parte a giro cominciato, mentre si prova una versione che non risponde: «fallito», niente spostato, pagina di blocco.
func TestAltroServeDuranteIlRitorno(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.errori["salute"] = errFinto
	var db uint64
	p.a.salute = &saluteConAltroServe{p.a.salute, func() {
		altroServe(t, p.a.cartellaDati)
		db = inodo(t, filepath.Join(p.a.cartellaDati, NomeDatabase))
	}}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, altroServeInMezzo)
	s, _ := p.stato(t)
	if m := s.UltimoScambio.Messaggio; !strings.Contains(m, altroServeInMezzo) || s.UltimoScambio.DatiNuovi != "" {
		t.Errorf("stato %+v", s.UltimoScambio)
	}
	if p.corrente(t) != "1.3.0" || inodo(t, filepath.Join(p.a.cartellaDati, NomeDatabase)) != db {
		t.Errorf("spostato: current %s", p.corrente(t))
	}
	if p.chiamate[len(p.chiamate)-1] != "riaccendi" {
		t.Errorf("servizio non riacceso: %v", p.chiamate)
	}
}

func TestAltroServeDuranteIlRientro(t *testing.T) {
	p := nuovaProvaRientro(t)
	p.a.salute = &saluteConAltroServe{p.a.salute, func() { altroServe(t, p.a.cartellaDati) }}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, altroServeInMezzo)
	p.statoDiPrimaConIlProvato(t)
	p.datiNuoviECartella(t)
	if inodo(t, filepath.Join(p.a.cartellaDati, NomeDatabase)) != p.inodoCopia || p.nelRientro {
		t.Error("il database dell'altro serve è stato spostato")
	}
	if p.chiamate[len(p.chiamate)-1] != "riaccendi" {
		t.Errorf("servizio non riacceso: %v", p.chiamate)
	}
}

// Le due riprese dopo un blackout: rifiuto con niente toccato, e il servizio si riaccende.
func TestAltroServeDuranteLaRipresa(t *testing.T) {
	prova := func(t *testing.T, n *negozio) {
		altroServe(t, n.a.cartellaDati)
		prima := n.foto()
		e, err := n.riprendi()
		if err == nil || e != "" || !strings.Contains(err.Error(), errAltroServe.Error()) {
			t.Fatalf("%q %v", e, err)
		}
		n.comePrima(prima)
		if n.fermate != 1 || n.avvii != 1 {
			t.Errorf("fermate %d, avvii %d", n.fermate, n.avvii)
		}
	}
	for _, q := range quadriRitorno() {
		t.Run(q.nome, func(t *testing.T) { prova(t, rimesso(t, q)) })
	}
	t.Run("versione nuova in prova", func(t *testing.T) { prova(t, inProva(t, false)) })
}
