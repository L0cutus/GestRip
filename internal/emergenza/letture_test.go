package emergenza

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// Le letture del registro (slice 180, EME-01, EME-03, EME-04, EME-21), come current_event/0, closed_events/0,
// get_event/1 ed entries/1 dello standalone a go-baseline. Tutti i dati sono inventati.

var ctx = context.Background()

func registroProva(t *testing.T) (*Registro, *db.DB) {
	t.Helper()
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(ctx, o); err != nil {
		t.Fatal(err)
	}
	return NuovoRegistro(d, o), d
}

func istante(t time.Time) string { return t.UTC().Format(db.FormatoIstante) }

// mettiEvento scrive un evento; fine nil è un evento aperto.
func mettiEvento(t *testing.T, d *db.DB, inizio time.Time, fine *time.Time, motivo string, matricola *string) int64 {
	t.Helper()
	var chiuso any
	if fine != nil {
		chiuso = istante(*fine)
	}
	r, err := d.Scrittura.ExecContext(ctx, `INSERT INTO eventi_emergenza (iniziato_il, chiuso_il, motivo, matricola_registratore,
		creato_il, aggiornato_il) VALUES (?, ?, ?, ?, ?, ?)`, istante(inizio), chiuso, motivo, matricola, istante(inizio), istante(inizio))
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// mettiRiga scrive una riga dell'evento con lo scorporo della 179; stornoDi 0: non è uno storno.
func mettiRiga(t *testing.T, d *db.DB, evento, numero, lordo int64, aliquota int, pagamento string, cliente *string, stornoDi int64, il time.Time) int64 {
	t.Helper()
	imp, iva := Scorpora(lordo, aliquota)
	var storno any
	if stornoDi != 0 {
		storno = stornoDi
	}
	r, err := d.Scrittura.ExecContext(ctx, `INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione,
		lordo_centesimi, aliquota_iva, imponibile_centesimi, iva_centesimi, pagamento, nome_cliente, storno_di_id, creato_il)
		VALUES (?, 2026, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, evento, numero, fmt.Sprintf("Riga di prova %d", numero), lordo, aliquota,
		imp, iva, pagamento, cliente, storno, istante(il))
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

var base = time.Date(2026, 12, 2, 8, 30, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

// inventario: EME-21, EME-01
// L'evento corrente è quello senza chiusura con l'id più alto; nessuno aperto: nil.
func TestEventoCorrente(t *testing.T) {
	reg, d := registroProva(t)
	if e, err := reg.EventoCorrente(ctx); err != nil || e != nil {
		t.Fatalf("registro vuoto: %+v %v", e, err)
	}
	mettiEvento(t, d, base, ptr(base.Add(time.Hour)), "Chiuso", nil)
	if e, err := reg.EventoCorrente(ctx); err != nil || e != nil {
		t.Fatalf("solo un evento chiuso: %+v %v", e, err)
	}
	id := mettiEvento(t, d, base.Add(2*time.Hour), nil, "Aperto di prova", ptr("MATR-PROVA"))
	e, err := reg.EventoCorrente(ctx)
	if err != nil || e == nil || e.ID != id || e.Motivo != "Aperto di prova" || e.Matricola == nil || *e.Matricola != "MATR-PROVA" ||
		e.Fine != nil || !e.Inizio.Equal(base.Add(2*time.Hour)) {
		t.Fatalf("evento aperto: %+v %v", e, err)
	}
	// Due eventi aperti: l'indice unico parziale guarda blocco_aperto (sempre 1 dal codice), quindi uno scritto a mano
	// con un altro valore passa. Vince l'id più alto, anche iniziato prima.
	if _, err := d.Scrittura.ExecContext(ctx, `INSERT INTO eventi_emergenza (iniziato_il, motivo, blocco_aperto, creato_il,
		aggiornato_il) VALUES (?, 'Secondo aperto', 2, ?, ?)`, istante(base), istante(base), istante(base)); err != nil {
		t.Fatal(err)
	}
	if e, err := reg.EventoCorrente(ctx); err != nil || e == nil || e.ID != id+1 || e.Motivo != "Secondo aperto" {
		t.Fatalf("due aperti: %+v %v", e, err)
	}
}

// inventario: EME-03
// Lo storico: solo i chiusi, dal più recente per inizio (a parità, l'id più alto), al massimo 50.
func TestStoricoEventiChiusi(t *testing.T) {
	reg, d := registroProva(t)
	if s, err := reg.Storico(ctx); err != nil || len(s) != 0 {
		t.Fatalf("vuoto: %v %v", s, err)
	}
	vecchio := mettiEvento(t, d, base, ptr(base.Add(time.Hour)), "Vecchio", nil)
	recente := mettiEvento(t, d, base.Add(48*time.Hour), ptr(base.Add(49*time.Hour)), "Recente", nil)
	// Scritto dopo ma iniziato in mezzo: l'ordine è dell'inizio, non dell'id.
	mezzo := mettiEvento(t, d, base.Add(24*time.Hour), ptr(base.Add(25*time.Hour)), "In mezzo", ptr("M-1"))
	pari := mettiEvento(t, d, base.Add(24*time.Hour), ptr(base.Add(26*time.Hour)), "Stesso inizio", nil)
	mettiEvento(t, d, base.Add(72*time.Hour), nil, "Aperto", nil)
	s, err := reg.Storico(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, e := range s {
		ids = append(ids, e.ID)
		if e.Fine == nil {
			t.Errorf("evento aperto nello storico: %+v", e)
		}
	}
	if fmt.Sprint(ids) != fmt.Sprint([]int64{recente, pari, mezzo, vecchio}) {
		t.Errorf("ordine %v", ids)
	}
	for i := range 60 {
		mettiEvento(t, d, base.Add(-time.Duration(i+1)*time.Hour), ptr(base), "Altro", nil)
	}
	if MassimoStorico != 50 {
		t.Errorf("MassimoStorico = %d, lo standalone 50", MassimoStorico)
	}
	if s, err = reg.Storico(ctx); err != nil || len(s) != 50 || s[0].ID != recente {
		t.Errorf("con 64 chiusi: %d eventi, %v", len(s), err)
	}
}

// inventario: EME-04
// Il dettaglio: l'evento e le sue righe per numero (non per id), solo le sue; un evento che non c'è è
// ErrEventoNonTrovato.
func TestDettaglioEvento(t *testing.T) {
	reg, d := registroProva(t)
	if _, _, err := reg.Evento(ctx, 1); !errors.Is(err, ErrEventoNonTrovato) {
		t.Fatalf("evento che non c'è: %v", err)
	}
	ev := mettiEvento(t, d, base, nil, "Prova", nil)
	altro := mettiEvento(t, d, base.Add(-48*time.Hour), ptr(base.Add(-47*time.Hour)), "Altro", nil)
	mettiRiga(t, d, altro, 1, 100, 22, "pos", nil, 0, base)
	seconda := mettiRiga(t, d, ev, 3, 1220, 22, "pos", ptr("Cliente Inventato"), 0, base.Add(time.Minute))
	prima := mettiRiga(t, d, ev, 2, 3550, 10, "non_riscosso", nil, 0, base)
	storno := mettiRiga(t, d, ev, 4, -3550, 10, "non_riscosso", nil, prima, base.Add(2*time.Minute))
	e, righe, err := reg.Evento(ctx, ev)
	if err != nil || e.ID != ev || e.Motivo != "Prova" || e.Fine != nil {
		t.Fatalf("evento: %+v %v", e, err)
	}
	if len(righe) != 3 || righe[0].ID != prima || righe[1].ID != seconda || righe[2].ID != storno {
		t.Fatalf("righe: %+v", righe)
	}
	r := righe[1]
	if r.Numero != 3 || r.Descrizione != "Riga di prova 3" || r.Lordo != 1220 || r.Aliquota != 22 || r.IVA != 220 ||
		r.Pagamento != "pos" || r.Cliente == nil || *r.Cliente != "Cliente Inventato" || r.StornoDi != nil ||
		!r.Il.Equal(base.Add(time.Minute)) {
		t.Errorf("riga: %+v", r)
	}
	if s := righe[2]; s.StornoDi == nil || *s.StornoDi != prima || s.Lordo != -3550 || s.Cliente != nil {
		t.Errorf("storno: %+v", s)
	}
	if _, righe, err := reg.Evento(ctx, altro); err != nil || len(righe) != 1 {
		t.Errorf("l'altro evento: %v %v", righe, err)
	}
}

// inventario: EME-04, EME-23
// Il totale della pagina è la somma dei lordi, storni compresi, con la virgola; in Elixir la somma non ha limite: qui
// si somma in math/big e il numero esce giusto anche oltre int64 (scelta tecnica 6 del piano T4.14).
func TestTotaleEuro(t *testing.T) {
	for _, c := range []struct {
		lordi  []int64
		atteso string
	}{
		{nil, "0,00"},
		{[]int64{3550, -3550}, "0,00"},
		{[]int64{1220, 5}, "12,25"},
		{[]int64{-5}, "-0,05"},
		{[]int64{math.MaxInt64}, "92233720368547758,07"},
		{[]int64{math.MaxInt64, math.MaxInt64}, "184467440737095516,14"},
		{[]int64{math.MinInt64, math.MinInt64}, "-184467440737095516,16"},
		{[]int64{math.MaxInt64, 1, -1}, "92233720368547758,07"},
	} {
		if g := TotaleEuro(c.lordi); g != c.atteso {
			t.Errorf("TotaleEuro(%v) = %q, atteso %q", c.lordi, g, c.atteso)
		}
	}
}
