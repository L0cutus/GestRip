//go:build linux

package scambio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// fermataKo: la fermata numero cade (da 1) non riesce.
type fermataKo struct {
	Servizio
	n    *int
	cade int
}

func (s fermataKo) Ferma(ctx context.Context) error {
	if *s.n++; *s.n == s.cade {
		return errFinto
	}
	return s.Servizio.Ferma(ctx)
}

// Dopo un «fallito» a servizio fermo l'aiutante lo riaccende per la pagina di blocco (slice 278, D-279), ma solo se l'esito è
// scritto, la fermata è riuscita e current è sicuro. Il giro è sempre lo stesso: la nuova non risponde e nemmeno quella di prima.
func TestRiaccensioneDopoFallito(t *testing.T) {
	for _, c := range []struct {
		nome     string
		prepara  func(t *testing.T, p *prova)
		riaccesa bool
		dice     string
	}{
		{"buona", func(*testing.T, *prova) {}, true, ""},
		{"fermata non riuscita", func(_ *testing.T, p *prova) {
			p.a.servizio = fermataKo{p.a.servizio, new(int), 4}
		}, false, ""},
		{"fallito non scritto", func(_ *testing.T, p *prova) {
			vera := p.a.registra
			p.a.registra = func(f string, s aggiorna.Scambio) error {
				if s.Esito == aggiorna.EsitoFallito {
					return errFinto
				}
				return vera(f, s)
			}
		}, false, "esito non registrato"},
		{"fallito scritto ma non durevole", func(_ *testing.T, p *prova) {
			vera := p.a.registra
			p.a.registra = func(f string, s aggiorna.Scambio) error {
				if err := vera(f, s); err != nil || s.Esito != aggiorna.EsitoFallito {
					return err
				}
				return errFinto
			}
		}, false, "esito non registrato"},
		{"current illeggibile", func(t *testing.T, p *prova) {
			vera := p.a.registra
			p.a.registra = func(f string, s aggiorna.Scambio) error {
				if s.Esito == aggiorna.EsitoFallito {
					if err := os.Remove(filepath.Join(p.a.radice, aggiorna.NomeCorrente)); err != nil {
						t.Error(err)
					}
				}
				return vera(f, s)
			}
		}, false, "la versione corrente non è sicura"},
		{"stato sparito", func(_ *testing.T, p *prova) {
			vera := p.a.registra
			p.a.registra = func(f string, s aggiorna.Scambio) error {
				err := vera(f, s)
				if s.Esito == aggiorna.EsitoFallito {
					err = os.Remove(f)
				}
				return err
			}
		}, false, "nello stato non c'è più"},
		{"stato di un'altra operazione", func(_ *testing.T, p *prova) {
			vera := p.a.registra
			p.a.registra = func(f string, s aggiorna.Scambio) error {
				if s.Esito == aggiorna.EsitoFallito {
					s.Id = strings.Repeat("f", 32)
				}
				return vera(f, s)
			}
		}, false, "nello stato non c'è più"},
		{"stato con un altro esito", func(_ *testing.T, p *prova) {
			vera := p.a.registra
			p.a.registra = func(f string, s aggiorna.Scambio) error {
				if s.Esito == aggiorna.EsitoFallito {
					s.Esito = aggiorna.EsitoRitornoInCorso
				}
				return vera(f, s)
			}
		}, false, "nello stato non c'è più"},
		{"current non durevole", func(t *testing.T, p *prova) {
			vero := fsyncDellaCartella
			t.Cleanup(func() { fsyncDellaCartella = vero })
			fsyncDellaCartella = func(d string) error {
				if d == p.a.radice {
					return errFinto
				}
				return vero(d)
			}
		}, false, "la versione corrente non è sicura"},
		{"avvio non riuscito", func(_ *testing.T, p *prova) { p.errori["riaccendi"] = errFinto }, true, "fermato e non riavviato"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.errori["salute"] = errFinto
			var registro bytes.Buffer
			p.a.registro = &registro
			c.prepara(t, p)
			avvii := 0 // tutti, comunque il servizio finto li chiami
			p.a.servizio = servizioCheAvvisa{p.a.servizio, func() { avvii++ }}
			esito, err := p.a.esegui(context.Background())
			if esito != aggiorna.EsitoFallito || err == nil || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("%q %v", esito, err)
			}
			n := 0
			for _, s := range p.chiamate {
				if s == "riaccendi" {
					n++
				}
			}
			if n != map[bool]int{true: 1}[c.riaccesa] || slices.Contains(p.chiamate[:len(p.chiamate)-1], "riaccendi") {
				t.Errorf("riaccesa %d volte: %v", n, p.chiamate)
			}
			if voluti := 2 + map[bool]int{true: 1}[c.riaccesa]; avvii != voluti { // la nuova e quella di prima
				t.Errorf("%d avvii, voluti %d: %v", avvii, voluti, p.chiamate)
			}
			if detto := strings.Contains(registro.String(), "riacceso il servizio dopo il fallimento"); detto != (c.riaccesa && c.dice == "") {
				t.Errorf("registro: %q", registro.String())
			}
			// Lo stato non si riscrive dopo la riaccensione: la pagina di blocco uscirebbe per niente.
			if c.riaccesa && !strings.Contains(p.ultimo(t).Messaggio, "servizio fermato") {
				t.Errorf("stato %+v", p.ultimo(t))
			}
		})
	}
}

// Prima di riaccendere lo stato si legge una volta sola: se fra due letture sparisse, la seconda non direbbe più niente contro la
// versione nuova.
func TestRiaccensioneUnaLetturaSola(t *testing.T) {
	vera := leggiStatoDaFile
	t.Cleanup(func() { leggiStatoDaFile = vera })
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.errori["salute"] = errFinto
	letture := 0
	leggiStatoDaFile = func(f string) (aggiorna.Stato, bool, error) {
		if s, presente, err := vera(f); err != nil || s.UltimoScambio.Esito != aggiorna.EsitoFallito {
			return s, presente, err
		}
		letture++
		return vera(f)
	}
	if esito, _ := p.a.esegui(context.Background()); esito != aggiorna.EsitoFallito || letture != 1 || p.chiamate[len(p.chiamate)-1] != "riaccendi" {
		t.Errorf("%q, %d letture dopo «fallito»: %v", esito, letture, p.chiamate)
	}
}

// avvioColContesto rifiuta l'avvio con un contesto annullato, come fa systemctl lanciato con quel contesto.
type avvioColContesto struct{ Servizio }

func (s avvioColContesto) Avvia(ctx context.Context) error {
	return errors.Join(ctx.Err(), s.Servizio.Avvia(ctx))
}

// Un segnale arrivato quando «fallito» è già scritto non toglie la riaccensione.
func TestRiaccensioneDopoUnSegnale(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.errori["salute"] = errFinto
	p.a.servizio = avvioColContesto{p.a.servizio}
	ctx, segnale := context.WithCancel(context.Background())
	defer segnale()
	vera := p.a.registra
	p.a.registra = func(f string, s aggiorna.Scambio) error {
		if s.Esito == aggiorna.EsitoFallito {
			segnale()
		}
		return vera(f, s)
	}
	if esito, err := p.a.esegui(ctx); esito != aggiorna.EsitoFallito || errors.Is(err, context.Canceled) || p.chiamate[len(p.chiamate)-1] != "riaccendi" {
		t.Errorf("%q %v: %v", esito, err, p.chiamate)
	}
}

// Il conto delle fermate dice sempre l'ultima, anche quella fatta con current incerto.
func TestFermataConCurrentIncerto(t *testing.T) {
	vero := fsyncDellaCartella
	t.Cleanup(func() { fsyncDellaCartella = vero })
	fsyncDellaCartella = func(string) error { return errFinto }
	for _, cade := range []int{0, 1} {
		p := nuovaProva(t)
		p.a.scambia = func(string, string) error { return aggiorna.ErrScambioNonDurevole }
		p.a.servizio = fermataKo{p.a.servizio, new(int), cade}
		g := &giro{a: p.a, fermato: true}
		if c := g.scambiaDopoIlDatabase("1.0.0"); c.err == nil || c.inizio != aggiorna.InizioCurrentIncerto || g.fermato != (cade == 0) {
			t.Errorf("fermata %d: %+v, fermato %v", cade, c, g.fermato)
		}
	}
}

// Un «fallito» prima della fermata, o dopo un segnale che lascia il servizio avviato, non lo riavvia.
func TestRiaccensioneSoloSeFermato(t *testing.T) {
	t.Run("servizio mai toccato", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.errori["copia"] = errFinto
		if esito, _ := p.a.esegui(context.Background()); esito != aggiorna.EsitoFallito || slices.Contains(p.chiamate, "riaccendi") {
			t.Errorf("%q %v", esito, p.chiamate)
		}
	})
	t.Run("segnale con la nuova avviata", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.segnaleIn = "stato"
		if esito, _ := p.a.esegui(context.Background()); esito != aggiorna.EsitoFallito || slices.Contains(p.chiamate, "riaccendi") {
			t.Errorf("%q %v", esito, p.chiamate)
		}
	})
}

// La riaccensione della ripresa (slice 276) arriva a lucchetti lasciati: se no serve troverebbe «in corso» e uscirebbe.
func TestRiaccensioneALucchettiLasciati(t *testing.T) {
	for _, q := range quadriRitorno() {
		t.Run(q.nome, func(t *testing.T) {
			n := rimesso(t, q)
			n.registraKo[aggiorna.EsitoRitornoInCorso] = errFinto
			riaccesa := false
			n.a.servizio = servizioCheAvvisa{n.a.servizio, func() {
				riaccesa = true
				if s := giornale.Leggi(n.a.cartellaDati).Stato; s != giornale.Interrotta || giornale.AggiornamentoInCorso(n.a.cartellaDati) {
					t.Errorf("riaccesa con il giornale %s, lucchetto dell'aggiornamento tenuto %v", s, giornale.AggiornamentoInCorso(n.a.cartellaDati))
				}
			}}
			if e, err := n.riprendi(); e != aggiorna.EsitoFallito || err == nil || !riaccesa {
				t.Errorf("%q %v, riaccesa %v", e, err, riaccesa)
			}
		})
	}
}
