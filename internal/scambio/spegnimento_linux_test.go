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
func spegniAllaProva(t *testing.T, p *prova, k int, segnale bool) *int {
	t.Helper()
	n, spento, chiamate := 0, false, 0
	p.a.siSpegne = func() bool { return spento }
	p.a.salute = saluteFunzione(func() error {
		n++
		if n < k {
			return nil
		}
		if !spento {
			spento, chiamate = true, len(p.chiamate)
		}
		if segnale {
			if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
				return err
			}
			time.Sleep(50 * time.Millisecond)
		}
		return errFinto
	})
	p.a.servizio = servizioCheFallisce{p.a.servizio, &spento, segnale}
	return &chiamate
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

// interrottoDalloSpegnimento: nessun esito finale, e da quando comincia lo spegnimento (spento, il numero di chiamate fatte) niente comandi.
func interrottoDalloSpegnimento(t *testing.T, p *prova, esito string, err error, spento *int, resta string) {
	t.Helper()
	if esito != "" || err == nil || !strings.Contains(err.Error(), "si sta spegnendo") {
		t.Fatalf("%q %v", esito, err)
	}
	s, _ := p.stato(t)
	if u := s.UltimoScambio; (resta == "") == (u.Id == p.id) || (resta != "" && u.Esito != resta) {
		t.Fatalf("stato %+v", u)
	}
	if resto := p.chiamate[*spento:]; *spento == 0 || slices.ContainsFunc(resto, func(c string) bool { return c != "stato" }) {
		t.Errorf("dopo l'inizio dello spegnimento %v (tutte: %v)", resto, p.chiamate)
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
		spento := spegniAllaProva(t, p, 1, segnale)
		esito, err := p.a.esegui(t.Context())
		interrottoDalloSpegnimento(t, p, esito, err, spento, "")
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

// La nuova ha già risposto: è «riuscito» anche se il PC si sta spegnendo, e anche se il segnale arriva all'ultimo controllo.
func TestSpegnimentoDopoLaRisposta(t *testing.T) {
	for _, spegne := range []bool{true, false} {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		p.a.siSpegne = func() bool { return spegne }
		stesso := p.a.stessoBinario
		p.a.stessoBinario = func(pid int, binario string) error {
			err := stesso(pid, binario)
			if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
				t.Error(err)
			}
			time.Sleep(50 * time.Millisecond)
			return err
		}
		if esito, err := p.a.esegui(t.Context()); esito != aggiorna.EsitoRiuscito || err != nil {
			t.Errorf("si spegne %v: %q %v", spegne, esito, err)
		}
	}
}

// Nel torna-indietro il segnale arrivato all'ultimo controllo, a PC che si spegne, non ferma niente e non scrive «fallito».
func TestSpegnimentoDopoLaRispostaTornaIndietro(t *testing.T) {
	p := nuovaProvaTorna(t).prova
	p.a.siSpegne = func() bool { return true }
	stesso := p.a.stessoBinario
	p.a.stessoBinario = func(pid int, binario string) error {
		err := stesso(pid, binario)
		if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
			t.Error(err)
		}
		time.Sleep(50 * time.Millisecond)
		return err
	}
	esito, err := p.a.esegui(t.Context())
	if s, _ := p.stato(t); esito != "" || err == nil || s.UltimoScambio.Esito != aggiorna.EsitoRitornoInCorso {
		t.Errorf("%q %v %+v", esito, err, s.UltimoScambio)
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
		spento := spegniAllaProva(t, p, 2, segnale)
		esito, err := p.a.esegui(t.Context())
		interrottoDalloSpegnimento(t, p, esito, err, spento, aggiorna.EsitoRitornoInCorso)
		if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
			t.Fatal("ritorno non fatto")
		}
		if e, err := riaccendiDopoLoSpegnimento(t, p, giornale.OperazioneAggiornamento, "1.0.0", "1.3.0"); e != aggiorna.EsitoRitornato || err != nil {
			t.Errorf("segnale %v, alla riaccensione: %q %v", segnale, e, err)
		}
	}
}

// Il segnale arriva mentre si cambia current nel ritorno: i passi finiscono, ma la versione di prima non si avvia.
func TestSpegnimentoDuranteLeRinomine(t *testing.T) {
	segnala := func(p *prova, v string) {
		scambia := p.a.scambia
		p.a.siSpegne = func() bool { return p.corrente(t) == v }
		p.a.scambia = func(r, x string) error {
			err := scambia(r, x)
			if x == v {
				if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
					t.Error(err)
				}
				time.Sleep(50 * time.Millisecond)
			}
			return err
		}
	}
	for _, torna := range []bool{false, true} {
		var p *prova
		avvii := 0
		if torna {
			p = nuovaProvaTorna(t).prova
		} else {
			p, avvii = nuovaProva(t), 1 // la nuova, prima
			p.richiedi(t, "1.3.0")
			p.erroriUnaVolta["binario"] = errFinto
		}
		segnala(p, "1.0.0")
		esito, err := p.a.esegui(t.Context())
		s, _ := p.stato(t)
		n := 0
		for _, c := range p.chiamate {
			if c == "avvia" {
				n++
			}
		}
		if esito != "" || err == nil || s.UltimoScambio.Esito != aggiorna.EsitoRitornoInCorso || n != avvii || p.leggi(t, NomeDatabase) != contenutoDiPrima {
			t.Errorf("torna %v: %q %v %+v %v", torna, esito, err, s.UltimoScambio, p.chiamate)
		}
	}
}

// Il segnale arriva durante la domanda a systemd, che risponde di no: la ripresa non torna indietro lo stesso.
func TestSpegnimentoDuranteLaDomanda(t *testing.T) {
	n := inProva(t, false)
	n.nuovaSorda = true
	ctx, annulla := context.WithCancel(t.Context())
	defer annulla()
	n.a.siSpegne = func() bool { annulla(); return false }
	if e, err := n.a.riprendi(ctx, idInterrotta, n.utente); e != "" || err == nil || n.ultimo(t).Id != "" || n.corrente(t) != "1.3.0" {
		t.Errorf("%q %v %+v", e, err, n.ultimo(t))
	}
}

func TestSpegnimentoDuranteIlTornaIndietro(t *testing.T) {
	for _, segnale := range []bool{false, true} {
		p := nuovaProvaTorna(t)
		spento := spegniAllaProva(t, p.prova, 1, segnale)
		esito, err := p.a.esegui(t.Context())
		interrottoDalloSpegnimento(t, p.prova, esito, err, spento, aggiorna.EsitoRitornoInCorso)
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
		"echo running":                                 false,
		"echo degraded; exit 1":                        false,
		"echo stopping piano":                          false,
		`printf "%-300s" stopping; echo piano; exit 1`: false,
		"echo stopping >&2; exit 1":                    false,
		"exit 1":                                       false,
		"echo stopping; /bin/sleep 60":                 false,
	} {
		inizio := time.Now()
		s := servizioSystemctl{programma: copione(t, corpo), tempo: 300 * time.Millisecond}
		if s.siSpegne() != voluto || time.Since(inizio) > 2500*time.Millisecond {
			t.Errorf("%q: %v", corpo, !voluto)
		}
	}
	// Il segnale dello spegnimento uccide la prima domanda: si rifà.
	dir := t.TempDir()
	s := servizioSystemctl{programma: copione(t, `if /bin/mkdir `+dir+`/prima 2>/dev/null; then kill -TERM $$; fi; echo stopping; exit 1`), tempo: 5 * time.Second}
	if !s.siSpegne() {
		t.Error("domanda uccisa e non rifatta")
	}
	if v := spegnimentoVero(); v.programma != Systemctl || v.tempo != TempoSpegnimento || TempoSpegnimento != 5*time.Second {
		t.Errorf("%+v", v)
	}
	if errors.Is(spegnimento(nil), nil) {
		t.Error("spegnimento senza errore")
	}
}
