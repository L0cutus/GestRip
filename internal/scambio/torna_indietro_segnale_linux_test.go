//go:build linux

package scambio

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Slice 286 (voce 84, D-288): un segnale mentre il torna-indietro controlla la versione di prima.

// saluteConSegnale: alla prima prova della salute, cioè nel controllo della versione di prima, succede prima e poi arriva un SIGTERM. La
// prova finisce quando l'aiutante ha annullato il contesto (passoCtx), quindi non dipende dai tempi.
type saluteConSegnale struct {
	p     *prova
	prima *func()
}

func (s saluteConSegnale) Prova(ctx context.Context) error {
	if f := *s.prima; f != nil {
		*s.prima = nil
		f()
		s.p.segnaleIn = "salute"
	}
	return s.p.passoCtx(ctx, "salute")
}

func segnaleNelControllo(p *prova, prima func()) { p.a.salute = saluteConSegnale{p, &prima} }

// Il comando è morto: nessuno chiude il giornale, e con «fallito» serve resterebbe fermo per sempre. Resta «ritorno-in-corso», il
// servizio si riaccende con il lucchetto di serve libero (lo guarda servizioFinto) e la ripresa arriva a «ritornato».
func TestTornaIndietroSegnaleSenzaComandoRipreso(t *testing.T) {
	c := comandoInAttesa(t, true)
	c.scrivi()
	segnaleNelControllo(c.prova, c.muori)
	e, err := c.a.esegui(context.Background())
	u := c.ultimo(t)
	if e != "" || err == nil || u.Id != c.id || u.Esito != aggiorna.EsitoRitornoInCorso || u.DatiNuovi == "" {
		t.Fatalf("%q %v, stato %+v", e, err, u)
	}
	if coda := []string{"ferma", "avvia"}; !slices.Equal(c.chiamate[len(c.chiamate)-2:], coda) {
		t.Errorf("il servizio non è stato fermato e riacceso: %v", c.chiamate)
	}
	if s := giornale.Leggi(c.a.cartellaDati).Stato; s != giornale.Interrotta || c.corrente(t) != "1.0.0" {
		t.Fatalf("giornale %v, current %s", s, c.corrente(t))
	}

	n := nuovoNegozio(t, c.prova, true)
	n.a.accensione = func() (string, error) { return "accensione-1", nil }
	e, err = n.chiedi(t, ripresaDi(c.id)) // la scrive serve, riacceso
	fine := n.ultimo(t)
	if e != aggiorna.EsitoRitornato || err != nil || fine.Esito != aggiorna.EsitoRitornato || fine.Id != c.id || fine.DatiNuovi != u.DatiNuovi {
		t.Fatalf("ripresa: %q %v, stato %+v", e, err, fine)
	}
	if !n.acceso || !n.chiuso || n.corrente(t) != "1.0.0" || n.leggi(t, NomeDatabase) != contenutoDiPrima {
		t.Errorf("acceso %v, giornale chiuso %v, current %s", n.acceso, n.chiuso, n.corrente(t))
	}
	if b, err := os.ReadFile(filepath.Join(u.DatiNuovi, NomeDatabase)); err != nil || string(b) != contenutoNuovo {
		t.Errorf("i dati messi da parte non ci sono più: %q %v", b, err)
	}
}

// Con il comando vivo, la fermata non riuscita o senza sapere se il comando aspetta resta «fallito».
func TestTornaIndietroSegnaleFallito(t *testing.T) {
	for _, c := range []struct {
		nome       string
		atteso     bool
		errComando error
		fermataKo  bool
		coda       []string
		testo      string
	}{
		{"comando vivo", true, nil, false, []string{"ferma", "esito", "riaccendi"}, "servizio fermato"},
		{"non si sa", false, errFinto, false, []string{"ferma", "esito", "riaccendi"}, "servizio fermato"},
		{"comando morto, fermata non riuscita", false, nil, true, []string{"ferma", "esito"}, "fermata del servizio non riuscita"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			segnaleNelControllo(p.prova, func() {
				p.a.comandoAspetta = func(string) (bool, error) { return c.atteso, c.errComando }
				if c.fermataKo {
					p.errori["ferma"] = errFinto
				}
			})
			e, err := p.a.esegui(context.Background())
			p.fallitoCon(t, e, err, c.testo)
			if !slices.Equal(p.chiamate[len(p.chiamate)-len(c.coda):], c.coda) {
				t.Errorf("chiamate %v", p.chiamate)
			}
		})
	}
}

// Un comando vivo davvero, con i suoi lucchetti e il giornale in corso: è lui che chiude, e l'esito gli serve.
func TestTornaIndietroSegnaleConIlComandoVivo(t *testing.T) {
	c := comandoInAttesa(t, true)
	c.scrivi()
	segnaleNelControllo(c.prova, func() {})
	e, err := c.a.esegui(context.Background())
	c.fallitoCon(t, e, err, "interrotto da un segnale durante il controllo")
}
