package sidecar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Un controllo prima dell'avvio che non passa (slice 203: il modello non verificato) non fa mai partire il figlio: il
// registro scrive il motivo fisso e si riprova con le attese crescenti, come un avvio fallito. GestRip resta su.
func TestControlloPrimaDellAvvioRifiuta(t *testing.T) {
	c := finto(t, "sano")
	var chiamate atomic.Int64
	c.PrimaDiAvviare = func(context.Context) error {
		chiamate.Add(1)
		return Motivo("modello non verificato: impronta SHA-256 sbagliata")
	}
	p := parti(t, c, tempiProva)
	aspettaChe(t, "tre attese", func() bool { return len(p.s.Stato().Attese) >= 3 })
	st := p.s.Stato()
	if st.Avvii != 0 || st.Pid != 0 {
		t.Errorf("il figlio è partito: %+v", st)
	}
	if want := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond}; len(st.Attese) < 3 ||
		st.Attese[0] != want[0] || st.Attese[1] != want[1] || st.Attese[2] != want[2] {
		t.Errorf("attese %v", st.Attese)
	}
	if chiamate.Load() < 3 {
		t.Errorf("controlli %d: uno prima di ogni avvio", chiamate.Load())
	}
	if st.UltimoMotivo != "modello non verificato: impronta SHA-256 sbagliata" {
		t.Errorf("ultimo motivo %q", st.UltimoMotivo)
	}
	reg := p.registro.String()
	if !strings.Contains(reg, "motivo=\"modello non verificato: impronta SHA-256 sbagliata\"") {
		t.Errorf("registro:\n%s", reg)
	}
}

// Un errore del controllo che non è un Motivo non va nel registro così com'è (può avere un percorso): solo «errore».
func TestControlloErroreSenzaPercorso(t *testing.T) {
	c := finto(t, "sano")
	c.PrimaDiAvviare = func(context.Context) error {
		return errors.New("open /var/lib/gestrip-models/segreto.gguf: permission denied")
	}
	p := parti(t, c, tempiProva)
	aspettaChe(t, "due attese", func() bool { return len(p.s.Stato().Attese) >= 2 })
	p.ferma(t)
	reg := p.registro.String()
	if strings.Contains(reg, "segreto.gguf") || strings.Contains(reg, "/var/lib") || !strings.Contains(reg, "motivo=errore") {
		t.Errorf("registro:\n%s", reg)
	}
	if p.s.Stato().Avvii != 0 {
		t.Error("il figlio è partito")
	}
	if m := p.s.Stato().UltimoMotivo; m != "controllo prima dell'avvio non riuscito" {
		t.Errorf("ultimo motivo %q: una frase fissa, mai il testo con il percorso", m)
	}
}

// Un controllo che passa lascia partire il figlio, e si rifà prima di ogni nuovo avvio: dentro il gancio la fase è
// quella del controllo e gli avvii sono quelli di prima (uno in meno delle chiamate), quindi il controllo viene prima.
func TestControlloPassaEParte(t *testing.T) {
	c := finto(t, "sano")
	var chiamate atomic.Int64
	var sup atomic.Pointer[Supervisore]
	var mu sync.Mutex
	var sbagli []string
	c.PrimaDiAvviare = func(context.Context) error {
		n := chiamate.Add(1)
		s := sup.Load()
		if s == nil {
			mu.Lock()
			sbagli = append(sbagli, "gancio prima del supervisore")
			mu.Unlock()
			return nil
		}
		if st := s.Stato(); st.Fase != FaseControllo || int64(st.Avvii) != n-1 || st.Pid != 0 {
			mu.Lock()
			sbagli = append(sbagli, fmt.Sprintf("chiamata %d: %+v", n, st))
			mu.Unlock()
		}
		return nil
	}
	p := partiDopo(t, c, tempiProva, func(s *Supervisore) { sup.Store(s) })
	p.cadutaVoluta(t)
	if n := chiamate.Load(); n < 2 {
		t.Errorf("controlli %d dopo due avvii", n)
	}
	p.ferma(t)
	mu.Lock()
	defer mu.Unlock()
	if len(sbagli) > 0 {
		t.Errorf("ordine sbagliato: %v", sbagli)
	}
}

// partiDopo è parti, ma prima di far girare Lavoro dà il supervisore a prima.
func partiDopo(t *testing.T, c Comando, tm Tempi, prima func(*Supervisore)) *inProva {
	t.Helper()
	reg := &registroBuffer{}
	s, err := Nuovo(c, tm, slog.New(slog.NewTextHandler(reg, nil)))
	if err != nil {
		t.Fatal(err)
	}
	prima(s)
	ctx, annulla := context.WithCancel(context.Background())
	p := &inProva{s: s, registro: reg, annulla: annulla, fatto: make(chan struct{}), pids: map[int]bool{}}
	go func() { defer close(p.fatto); s.Lavoro(ctx) }()
	t.Cleanup(func() { p.ferma(t) })
	return p
}

// Un controllo lungo (lo SHA-256 di un modello da GB) non blocca l'arresto: segue il contesto e Lavoro torna.
func TestControlloLungoEArresto(t *testing.T) {
	c := finto(t, "sano")
	entrato := make(chan struct{})
	c.PrimaDiAvviare = func(ctx context.Context) error {
		close(entrato)
		<-ctx.Done()
		return ctx.Err()
	}
	p := parti(t, c, tempiProva)
	select {
	case <-entrato:
	case <-time.After(20 * time.Second):
		t.Fatal("controllo mai chiamato")
	}
	if st := p.s.Stato(); st.Fase != FaseControllo {
		t.Errorf("fase durante il controllo: %+v", st)
	}
	p.ferma(t)
	if p.s.Stato().Avvii != 0 {
		t.Error("il figlio è partito")
	}
	if strings.Contains(p.registro.String(), "motivo") {
		t.Errorf("l'arresto non è un controllo fallito:\n%s", p.registro)
	}
}
