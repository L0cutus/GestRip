//go:build linux

package scambio

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// giroDopoIlDatabase è uno dei tre giri che cambiano current con il database già rimesso.
type giroDopoIlDatabase struct {
	nome, da, verso, bene string
	// prepara dà la prova, il registro dell'aiutante e quando comincia il cambio da guastare.
	prepara func(t *testing.T) (p *prova, registro fmt.Stringer, adesso func() bool)
}

func giriDopoIlDatabase() []giroDopoIlDatabase {
	return []giroDopoIlDatabase{
		{"ritorno", "1.3.0", "1.0.0", aggiorna.EsitoRitornato, func(t *testing.T) (*prova, fmt.Stringer, func() bool) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.erroriUnaVolta["binario"] = errFinto
			registro := &strings.Builder{}
			p.a.registro = registro
			return p, registro, func() bool { return p.corrente(t) == "1.3.0" }
		}},
		{"torna-indietro", "1.3.0", "1.0.0", aggiorna.EsitoRitornato, func(t *testing.T) (*prova, fmt.Stringer, func() bool) {
			p := nuovaProvaTorna(t)
			return p.prova, p.registro, func() bool { return true }
		}},
		{"rientro", "1.0.0", "1.3.0", aggiorna.EsitoRientrato, func(t *testing.T) (*prova, fmt.Stringer, func() bool) {
			p := nuovaProvaRientro(t)
			return p.prova, p.registro, func() bool { return p.nelRientro }
		}},
	}
}

// Con il database già rimesso nessuna versione si avvia se current non è sicuro sul disco (slice 272, D-269). Il disco finto
// ricorda l'ultimo current durevole, quello che si ritroverebbe dopo un blackout.
func TestDopoIlDatabaseSoloConUnCambioDurevole(t *testing.T) {
	type attesa struct {
		avanti, incerto, notaDisco, notaVecchio bool
	}
	guasti := []struct {
		nome                          string
		cambia, durevole, secondoCade bool
		err                           error
		attesa
	}{
		{"bene", true, true, false, nil, attesa{avanti: true}},
		{"collegamento vecchio", true, true, false, aggiorna.ErrCollegamentoVecchio, attesa{avanti: true, notaVecchio: true}},
		{"fsync, il secondo riesce", true, false, false, aggiorna.ErrScambioNonDurevole, attesa{avanti: true, notaDisco: true}},
		{"fsync e collegamento, il secondo riesce", true, false, false,
			errors.Join(aggiorna.ErrScambioNonDurevole, aggiorna.ErrCollegamentoVecchio), attesa{avanti: true, notaDisco: true, notaVecchio: true}},
		{"fsync due volte", true, false, true, aggiorna.ErrScambioNonDurevole, attesa{incerto: true}},
		{"fsync due volte e collegamento", true, false, true,
			errors.Join(aggiorna.ErrScambioNonDurevole, aggiorna.ErrCollegamentoVecchio), attesa{incerto: true}},
		{"rimesso com'era, fsync caduto", false, false, false, aggiorna.ErrScambioNonDurevole, attesa{incerto: true}},
		{"non cambiato", false, false, false, errFinto, attesa{}},
		{"cambiato con un errore che non si conosce", true, false, false, errFinto, attesa{incerto: true}},
	}
	for _, giro := range giriDopoIlDatabase() {
		for _, c := range guasti {
			t.Run(giro.nome+"/"+c.nome, func(t *testing.T) {
				p, registro, adesso := giro.prepara(t)
				durevole, guastato, secondi, dopoIlCambio := "", false, 0, 0
				vero := p.a.scambia
				p.a.scambia = func(radice, v string) error {
					if v != giro.verso || !adesso() {
						err := vero(radice, v)
						durevole = p.corrente(t)
						return err
					}
					guastato, durevole, dopoIlCambio = true, giro.da, len(p.chiamate)
					if c.cambia {
						if err := aggiorna.Scambia(radice, v); err != nil {
							t.Fatal(err)
						}
					}
					if c.durevole {
						durevole = v
					}
					if c.err == nil {
						return nil
					}
					return fmt.Errorf("%w: %w", c.err, errFinto)
				}
				veroFsync := fsyncDellaCartella
				t.Cleanup(func() { fsyncDellaCartella = veroFsync })
				fsyncDellaCartella = func(d string) error {
					if !guastato || d != p.a.radice {
						return veroFsync(d)
					}
					secondi++
					if c.secondoCade {
						return errFinto
					}
					durevole = p.corrente(t)
					return nil
				}
				avviate, riaccese := 0, 0
				p.a.servizio = servizioCheAvvisa{p.a.servizio, func() {
					if !guastato {
						return
					}
					if p.dopoFallito() { // la pagina di blocco (slice 278): mai con current incerto
						if riaccese++; p.corrente(t) == giro.verso || durevole != p.corrente(t) {
							t.Errorf("riaccesa %s con current durevole su %s", p.corrente(t), durevole)
						}
						return
					}
					avviate++
					if v := p.corrente(t); v != giro.verso || durevole != v {
						t.Errorf("avviata %s con current durevole su %s", v, durevole)
					}
				}}
				var messaggi []string
				registra := p.a.registra
				p.a.registra = func(file string, sc aggiorna.Scambio) error {
					if guastato {
						messaggi = append(messaggi, sc.Messaggio)
					}
					return registra(file, sc)
				}
				esito, _ := p.a.esegui(context.Background())
				u := p.ultimo(t)
				if !guastato || u.DatiNuovi == "" || u.Esito != esito {
					t.Fatalf("guastato %v, %q, %+v", guastato, esito, u)
				}
				if vuole := map[bool]int{true: 1}[!c.avanti && !c.incerto]; riaccese != vuole {
					t.Errorf("riaccesa %d volte, voluta %d", riaccese, vuole)
				}
				secondi -= riaccese // prima di riaccendere si rende durevole current com'è
				if vuole := c.err != nil && c.cambia && errors.Is(c.err, aggiorna.ErrScambioNonDurevole); (secondi == 1) != vuole || secondi > 1 {
					t.Errorf("%d secondi fsync", secondi)
				}
				if c.avanti {
					if esito != giro.bene || avviate != 1 {
						t.Fatalf("%q, %d avvii, %q", esito, avviate, u.Messaggio)
					}
				} else if esito != aggiorna.EsitoFallito || avviate != 0 {
					t.Fatalf("%q, %d avvii, %q", esito, avviate, u.Messaggio)
				}
				// Fermato di nuovo solo nel dubbio, prima dell'esito: può averlo avviato qualcuno a mano.
				if !c.avanti && slices.Contains(p.chiamate[dopoIlCambio:], "ferma") != c.incerto {
					t.Errorf("chiamate %v", p.chiamate)
				}
				if strings.HasPrefix(u.Messaggio, aggiorna.InizioCurrentIncerto) != c.incerto {
					t.Errorf("inizio del messaggio: %q", u.Messaggio)
				}
				if !c.avanti && !c.incerto && !strings.Contains(u.Messaggio, "current non è tornato alla versione "+giro.verso) {
					t.Errorf("messaggio %q", u.Messaggio)
				}
				if strings.Contains(u.Messaggio, ": servizio fermo") == c.avanti {
					t.Errorf("servizio fermo: %q", u.Messaggio)
				}
				for _, m := range messaggi {
					if strings.Contains(m, aggiorna.NotaDisco) != c.notaDisco ||
						strings.Contains(m, "current scambiato ma con un errore") != c.notaVecchio {
						t.Errorf("note: %q", m)
					}
				}
				if strings.Contains(registro.String(), aggiorna.NotaDisco) != c.notaDisco {
					t.Errorf("registro: %q", registro)
				}
			})
		}
	}
}

// Current illeggibile dopo un errore: non si sa dov'è, quindi incerto.
func TestDopoIlDatabaseCurrentIlleggibile(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.scambia = func(radice, _ string) error { p.a.radice = t.TempDir(); return errFinto }
	esito, err := p.a.esegui(context.Background())
	if m := p.ultimo(t).Messaggio; esito != aggiorna.EsitoFallito || !strings.Contains(fmt.Sprint(err), aggiorna.ErrNessunaCorrente.Error()) ||
		!strings.HasPrefix(m, aggiorna.InizioCurrentIncerto) || slices.Contains(p.chiamate, "avvia") {
		t.Errorf("%q %v %q %v", esito, err, m, p.chiamate)
	}
}

// La seconda fermata non riuscita si dice: il servizio può essere acceso.
func TestDopoIlDatabaseFermataNonRiuscita(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.scambia = func(radice, v string) error {
		p.errori["ferma"] = errFinto
		return errors.Join(aggiorna.Scambia(radice, v), errFinto)
	}
	esito, err := p.a.esegui(context.Background())
	if m := p.ultimo(t).Messaggio; esito != aggiorna.EsitoFallito || err == nil || !strings.HasPrefix(m, aggiorna.InizioCurrentIncerto) ||
		!strings.Contains(m, "fermata del servizio non riuscita") || strings.Contains(m, "servizio fermo") {
		t.Errorf("%q %v %q", esito, err, m)
	}
}

type servizioCheAvvisa struct {
	Servizio
	avvio func()
}

func (s servizioCheAvvisa) Avvia(ctx context.Context) error { s.avvio(); return s.Servizio.Avvia(ctx) }
