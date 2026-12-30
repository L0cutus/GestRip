//go:build linux

package scambio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// «cambio-in-corso» e «prova-in-corso» (slice 283, voce 72): la nuova parte solo quando current è sicuro sul disco.

// giroBuono è l'aggiornamento in cui la nuova risponde.
func giroBuono() giroMovimento {
	return giroMovimento{nome: "aggiornamento", da: "1.0.0", a: "1.3.0", bene: aggiorna.EsitoRiuscito, volta: 1, prepara: func(t *testing.T) *prova {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		return p
	}}
}

// L'ordine: servizio fermo, «cambio-in-corso», current, «prova-in-corso», avvio. Chi arriva da fuori fa partire la nuova solo dopo
// «prova-in-corso»: osserva controlla che allora current sia durevole.
func TestCambioInCorsoOrdine(t *testing.T) {
	cambio, inProva := aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso
	m := osserva(t, giroBuono())
	if e, err := m.p.a.esegui(t.Context()); e != aggiorna.EsitoRiuscito || err != nil {
		t.Fatalf("%q %v: %v", e, err, m.eventi)
	}
	voluti := []string{"ferma", "prima di " + cambio, cambio, "scambia 1.3.0", "prima di " + inProva, inProva, "avvia",
		"prima di " + aggiorna.EsitoRiuscito, aggiorna.EsitoRiuscito}
	if !slices.Equal(m.eventi, voluti) {
		t.Errorf("%v, voluti %v", m.eventi, voluti)
	}
	if len(m.partite) != 1 || !m.partite["1.3.0 dopo "+inProva] {
		t.Errorf("partite da fuori: %v", m.partite)
	}
}

// Il cambio di current non è durevole: l'fsync cade, oppure manca la corrente e current torna quello di prima. In mezzo nessuno ha
// potuto far partire la nuova, quindi «database mai toccato» è vero.
func TestCambioNonDurevoleNessunoParte(t *testing.T) {
	for _, corrente := range []bool{true, false} { // corrente: c'è ancora, cade solo l'fsync
		m := osserva(t, giroBuono())
		m.p.interrompi(t, giornale.OperazioneAggiornamento, "1.0.0", "1.3.0", m.p.id, 2)
		prima := foto(t, m.p.a.cartellaDati)
		volte := 0
		m.p.a.scambia = func(radice, v string) error {
			err := aggiorna.Scambia(radice, v)
			if volte++; volte > 1 || err != nil {
				m.durevole = v
				return err
			}
			m.daFuori("la rinomina di current")
			m.senzaAltr = true // dopo «fallito-prima» la vecchia può partire
			if !corrente {
				panic(blackout{})
			}
			return fmt.Errorf("%w: %w", aggiorna.ErrScambioNonDurevole, errFinto)
		}
		func() {
			defer func() {
				if x := recover(); x != nil && x != (blackout{}) {
					panic(x)
				}
			}()
			_, _ = m.p.a.esegui(t.Context())
		}()
		if !corrente {
			if err := aggiorna.Scambia(m.p.a.radice, "1.0.0"); err != nil {
				t.Fatal(err)
			}
			m.p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(m.p.a.cartellaDati, id) }
			if e, err := m.p.chiedi(t, ripresaDi(m.p.id)); e != aggiorna.EsitoFallitoPrima || err != nil {
				t.Errorf("ripresa: %q %v", e, err)
			}
		}
		if u := m.p.ultimo(t); u.Esito != aggiorna.EsitoFallitoPrima || m.p.corrente(t) != "1.0.0" || len(m.partite) != 0 {
			t.Errorf("corrente %v: %+v, partite da fuori %v", corrente, u, m.partite)
		}
		dopo := foto(t, m.p.a.cartellaDati)
		for nome, c := range prima {
			if dopo[nome] != c {
				t.Errorf("corrente %v: %s cambiato", corrente, nome)
			}
		}
	}
}

// servizioContato chiama quando prima di ogni avvio.
type servizioContato struct {
	Servizio
	quando func()
}

func (s servizioContato) Avvia(ctx context.Context) error { s.quando(); return s.Servizio.Avvia(ctx) }

// Se «cambio-in-corso» non si scrive non si cambia niente. Se non si scrive «prova-in-corso» current è già sulla nuova, e lo stato può
// dirlo lo stesso: non si annulla, si torna indietro con la copia del database, e la nuova non si avvia mai da qui.
func TestCambioEProvaNonScritti(t *testing.T) {
	for _, esito := range []string{aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso} {
		for _, scritto := range []bool{false, true} { // scritto: nel file c'è, ma non è durevole
			t.Run(fmt.Sprintf("%s, scritto %v", esito, scritto), func(t *testing.T) {
				m := osserva(t, giroBuono())
				m.senzaAltr = true
				m.registra = func(e string, vera func() error) error {
					if e != esito {
						return vera()
					}
					if scritto {
						return errors.Join(vera(), errFinto)
					}
					return errFinto
				}
				var avviate []string
				m.p.a.servizio = servizioContato{m.p.a.servizio, func() { avviate = append(avviate, m.p.corrente(t)) }}
				e, err := m.p.a.esegui(t.Context())
				if err == nil || !strings.Contains(err.Error(), errFinto.Error()) || m.p.ultimo(t).Esito != e || m.p.corrente(t) != "1.0.0" || !slices.Equal(avviate, []string{"1.0.0"}) {
					t.Fatalf("%q %v, avviate %v: %v", e, err, avviate, m.eventi)
				}
				if esito == aggiorna.EsitoCambioInCorso {
					if e != aggiorna.EsitoFallitoPrima || slices.Contains(m.eventi, "scambia 1.3.0") || slices.Contains(m.eventi, "rinomina") {
						t.Errorf("%q: %v", e, m.eventi)
					}
					return
				}
				if e != aggiorna.EsitoRitornato || m.p.leggi(t, NomeDatabase) != contenutoDiPrima || m.p.leggi(t, dopoAtteso) != contenutoNuovo {
					t.Errorf("%q: %v", e, m.eventi)
				}
			})
		}
	}
}

// Il PC che si spegne proprio mentre «prova-in-corso» non si scrive: nessun esito, si finisce alla prossima accensione.
func TestProvaNonScrittaMentreSiSpegne(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.errori["prova"] = errFinto
	p.a.siSpegne = func() bool { return true }
	if e, err := p.a.esegui(t.Context()); e != "" || !errors.Is(err, errFinto) || p.ultimo(t).Esito != aggiorna.EsitoCambioInCorso ||
		p.corrente(t) != "1.3.0" || slices.Contains(p.chiamate, "avvia") {
		t.Errorf("%q %v %+v: %v", e, err, p.ultimo(t), p.chiamate)
	}
}

// Nella ripresa la nuova si riavvia solo con «prova-in-corso» scritto; se non si scrive è un rifiuto, a servizio riacceso per la pagina
// di blocco, e alla prossima accensione si finisce.
func TestRipresaProvaNonScritta(t *testing.T) {
	for _, trovato := range []string{"", aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso} {
		n := inProva(t, false)
		n.trovato(trovato)
		n.registraKo[aggiorna.EsitoProvaInCorso] = errFinto
		prima := foto(t, n.a.cartellaDati)
		if e, err := n.riprendi(); e != "" || !errors.Is(err, errFinto) || n.acceso || n.avvii != 1 || n.eventi[len(n.eventi)-1] != "avvia" {
			t.Errorf("«%s»: %q %v, acceso %v: %v", trovato, e, err, n.acceso, n.eventi)
		}
		if n.ultimo(t).Esito != trovato || !uguali(prima, foto(t, n.a.cartellaDati)) {
			t.Errorf("«%s»: cambiato: %+v", trovato, n.ultimo(t))
		}
		n.registraKo = map[string]error{}
		n.riaccendiIlPC(2)
		if e, err := n.riprendi(); e != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("«%s»: %q %v", trovato, e, err)
		}
		n.provaFinita()
	}
}

// Un segnale mentre si controlla la versione di prima: il servizio si ferma prima di scrivere «fallito» (voce 74). Lasciato avviato
// poteva essere un processo della nuova, partito da fuori e rimasto fermo a metà, che si sveglia a giornale chiuso.
func TestRitornoInterrottoFermaIlServizio(t *testing.T) {
	for _, ko := range []bool{false, true} { // ko: nemmeno la fermata riesce
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.erroriUnaVolta["binario"] = errFinto
		n := 0
		p.a.servizio = servizioConSegnaleNelRitorno{servizioFinto{p}, &n}
		registra := p.a.registra
		p.a.registra = func(f string, s aggiorna.Scambio) error {
			if s.Esito == aggiorna.EsitoRitornoInCorso && ko {
				p.errori["ferma"] = errFinto // da qui in poi
			}
			return registra(f, s)
		}
		e, err := p.a.esegui(context.Background())
		coda := []string{"ferma", "esito", "riaccendi"}
		testo := "servizio fermato"
		if ko { // non si sa che cosa gira: non si avvia niente
			coda, testo = []string{"ferma", "esito"}, "fermata del servizio non riuscita"
		}
		p.fallitoCon(t, e, err, testo)
		if !slices.Equal(p.chiamate[len(p.chiamate)-len(coda):], coda) || strings.Contains(p.ultimo(t).Messaggio, "avviata") {
			t.Errorf("ko %v: %v, %q", ko, p.chiamate, p.ultimo(t).Messaggio)
		}
		if _, err := os.Lstat(filepath.Join(p.a.cartellaDati, dopoAtteso)); err != nil || p.leggi(t, NomeDatabase) != contenutoDiPrima {
			t.Errorf("ko %v: ritorno non fatto: %v", ko, err)
		}
	}
}
