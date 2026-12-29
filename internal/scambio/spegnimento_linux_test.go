//go:build linux

package scambio

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Il PC spento dal pulsante o riavviato mentre l'aiutante aspetta una versione (slice 281, voce 77): come un blackout. Nessun esito,
// niente avviato, e alla riaccensione si finisce. Il segnale può arrivare dopo che la versione si è già fermata.

// spegniAllaProva: alla prova numero k (da 1) il PC comincia a spegnersi. Con il segnale arriva un SIGTERM, senza la versione
// risulta solo fallita.
func spegniAllaProva(t *testing.T, p *prova, k int, segnale bool) {
	t.Helper()
	n, spento := 0, false
	p.a.siSpegne = func() bool { return spento }
	p.a.salute = saluteFunzione(func() error {
		n++
		if n < k {
			return nil
		}
		spento = true
		if segnale {
			if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
				return err
			}
			time.Sleep(50 * time.Millisecond)
		}
		return errFinto
	})
	p.a.servizio = servizioCheFallisce{p.a.servizio, &spento, segnale}
}

// servizioCheFallisce: con il PC che si spegne e senza segnale il servizio risulta «failed».
type servizioCheFallisce struct {
	Servizio
	spento  *bool
	segnale bool
}

func (s servizioCheFallisce) Stato(ctx context.Context) (StatoServizio, error) {
	if *s.spento && !s.segnale {
		return StatoServizio{Attivo: "failed"}, nil
	}
	return s.Servizio.Stato(ctx)
}

// interrottoDalloSpegnimento: nessun esito finale, e niente comandi al servizio dopo l'ultimo «avvia».
func interrottoDalloSpegnimento(t *testing.T, p *prova, esito string, err error, resta string) {
	t.Helper()
	if esito != "" || err == nil || !strings.Contains(err.Error(), "si sta spegnendo") {
		t.Fatalf("%q %v", esito, err)
	}
	s, _ := p.stato(t)
	if u := s.UltimoScambio; (resta == "") == (u.Id == p.id) || (resta != "" && u.Esito != resta) {
		t.Fatalf("stato %+v", u)
	}
	i := slices.Index(p.chiamate, "avvia")
	for j, c := range slices.Backward(p.chiamate) {
		if c == "avvia" {
			i = j
			break
		}
	}
	if resto := p.chiamate[i+1:]; i < 0 || slices.Contains(resto, "ferma") || slices.Contains(resto, "esito") {
		t.Errorf("chiamate %v", p.chiamate)
	}
}

// riaccendiDopoLoSpegnimento: il PC riparte, il comando è morto con il giornale all'ultimo passo.
func riaccendiDopoLoSpegnimento(t *testing.T, p *prova, operazione, da, a string) (string, error) {
	t.Helper()
	p.interrompi(t, operazione, da, a, p.id, 2)
	p.a.accensione = func() (string, error) { return "accensione-2", nil }
	p.a.siSpegne = func() bool { return false }
	p.a.servizio, p.a.salute = servizioFinto{p}, saluteFinta{p}
	p.saluteKo = 1 // prima della ripresa c'è la pagina di blocco: /healthz non dice «ok»
	return p.a.riprendi(t.Context(), p.id, p.utente)
}

func TestSpegnimentoDuranteLaProva(t *testing.T) {
	for _, segnale := range []bool{false, true} {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		spegniAllaProva(t, p, 1, segnale)
		esito, err := p.a.esegui(t.Context())
		interrottoDalloSpegnimento(t, p, esito, err, "")
		if p.corrente(t) != "1.3.0" {
			t.Fatal("current")
		}
		p.databaseIntatto(t)
		if e, err := riaccendiDopoLoSpegnimento(t, p, giornale.OperazioneAggiornamento, "1.0.0", "1.3.0"); e != aggiorna.EsitoRiuscito || err != nil {
			t.Errorf("segnale %v, alla riaccensione: %q %v", segnale, e, err)
		}
		p.databaseIntatto(t)
	}
}

// Il segnale fra il cambio di current e l'avvio: la nuova non si avvia.
func TestSpegnimentoPrimaDellAvvio(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	scambia := p.a.scambia
	p.a.siSpegne = func() bool { return true }
	p.a.scambia = func(r, v string) error {
		err := scambia(r, v)
		if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
			t.Error(err)
		}
		time.Sleep(50 * time.Millisecond)
		return err
	}
	esito, err := p.a.esegui(t.Context())
	if s, _ := p.stato(t); esito != "" || err == nil || s.UltimoScambio.Id == p.id || slices.Contains(p.chiamate, "avvia") || p.corrente(t) != "1.3.0" {
		t.Errorf("%q %v %v", esito, err, p.chiamate)
	}
}

// Prima del cambio di current niente è diverso: «fallito-prima», e alla riaccensione serve chiude da solo.
func TestSpegnimentoPrimaDelloScambio(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.siSpegne = func() bool { return true }
	p.segnaleIn = "copiadb"
	esito, err := p.a.esegui(t.Context())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "interrotto da un segnale")
}

func TestSpegnimentoDuranteIlRitorno(t *testing.T) {
	for _, segnale := range []bool{false, true} {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.erroriUnaVolta["binario"] = errFinto // la nuova non va: si torna indietro
		spegniAllaProva(t, p, 2, segnale)
		esito, err := p.a.esegui(t.Context())
		interrottoDalloSpegnimento(t, p, esito, err, aggiorna.EsitoRitornoInCorso)
		if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
			t.Fatal("ritorno non fatto")
		}
		if e, err := riaccendiDopoLoSpegnimento(t, p, giornale.OperazioneAggiornamento, "1.0.0", "1.3.0"); e != aggiorna.EsitoRitornato || err != nil {
			t.Errorf("segnale %v, alla riaccensione: %q %v", segnale, e, err)
		}
	}
}

func TestSpegnimentoDuranteIlTornaIndietro(t *testing.T) {
	for _, segnale := range []bool{false, true} {
		p := nuovaProvaTorna(t)
		spegniAllaProva(t, p.prova, 1, segnale)
		esito, err := p.a.esegui(t.Context())
		interrottoDalloSpegnimento(t, p.prova, esito, err, aggiorna.EsitoRitornoInCorso)
		if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
			t.Fatal("ritorno non fatto")
		}
		if e, err := riaccendiDopoLoSpegnimento(t, p.prova, giornale.OperazioneTornaIndietro, "1.3.0", "1.0.0"); e != aggiorna.EsitoRitornato || err != nil {
			t.Errorf("segnale %v, alla riaccensione: %q %v", segnale, e, err)
		}
	}
}

// Anche la ripresa può trovare la versione già fermata dallo spegnimento, prima del segnale.
func TestSpegnimentoDuranteLaRipresa(t *testing.T) {
	spegni := func(n *negozio) {
		spento := false
		n.a.siSpegne = func() bool { return spento }
		n.a.servizio = servizioCheFallisce{n.a.servizio, &spento, false}
		n.a.salute = saluteFunzione(func() error {
			spento = n.acceso
			return errFinto
		})
	}
	riaccendi := func(n *negozio) {
		n.a.siSpegne = func() bool { return false }
		n.a.servizio, n.a.salute = servizioNegozio{n}, saluteNegozio{n}
		n.riaccendiIlPC(2)
	}
	n := inProva(t, false)
	spegni(n)
	if e, err := n.riprendi(); e != "" || err == nil || n.ultimo(t).Id != "" || n.corrente(t) != "1.3.0" {
		t.Fatalf("prova: %q %v", e, err)
	}
	riaccendi(n)
	if _, err := n.riprendi(); err != nil {
		t.Fatal(err)
	}
	n.provaFinita()
	for _, q := range quadriRitorno() {
		n := rimesso(t, q)
		spegni(n)
		if e, err := n.riprendi(); e != "" || err == nil || n.ultimo(t).Esito != aggiorna.EsitoRitornoInCorso {
			t.Fatalf("%s: %q %v %+v", q.nome, e, err, n.ultimo(t))
		}
		riaccendi(n)
		if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
			t.Fatalf("%s, alla riaccensione: %q %v", q.nome, e, err)
		}
		n.finito(q)
	}
}

// systemctl is-system-running esce con 1 mentre dice «stopping»: conta il testo. Tutto il resto, o niente, è «no».
func TestSiSpegne(t *testing.T) {
	for corpo, voluto := range map[string]bool{
		`[ "$*" = "--no-ask-password is-system-running" ] || exit 9; echo stopping; exit 1`: true,
		"echo running":                 false,
		"echo degraded; exit 1":        false,
		"echo stopping piano":          false,
		"echo stopping >&2; exit 1":    false,
		"exit 1":                       false,
		"echo stopping; /bin/sleep 60": false,
	} {
		inizio := time.Now()
		s := servizioSystemctl{programma: copione(t, corpo), tempo: 300 * time.Millisecond}
		if s.siSpegne() != voluto || time.Since(inizio) > 5*time.Second {
			t.Errorf("%q: %v", corpo, !voluto)
		}
	}
	if v := spegnimentoVero(); v.programma != Systemctl || v.tempo != TempoSpegnimento || TempoSpegnimento > 10*time.Second {
		t.Errorf("%+v", v)
	}
	if errors.Is(spegnimento(nil), nil) {
		t.Error("spegnimento senza errore")
	}
}
