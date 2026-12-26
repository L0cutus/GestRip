package aggiornamenti

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Il minuto della macchina: stabile per lo stesso identificativo, diverso fra macchine diverse, sempre fra le 07:00
// e le 20:00 (fuori dalla finestra d'installazione della D-215, 21:00–06:30 nei giorni d'apertura).
func TestMinutoDellaMacchina(t *testing.T) {
	a := MinutoDellaMacchina([]byte("0123456789abcdef0123456789abcdef"))
	if a != MinutoDellaMacchina([]byte("0123456789abcdef0123456789abcdef")) {
		t.Fatal("non stabile")
	}
	visti := map[time.Duration]bool{}
	for i := range 200 {
		m := MinutoDellaMacchina([]byte("macchina-" + itoaL(i)))
		if m < 7*time.Hour || m >= 20*time.Hour || m%time.Minute != 0 {
			t.Fatalf("minuto %v fuori dalla fascia", m)
		}
		visti[m] = true
	}
	if len(visti) < 150 {
		t.Fatalf("solo %d minuti diversi su 200 macchine", len(visti))
	}
	if MinutoDellaMacchina([]byte("a")) == MinutoDellaMacchina([]byte("b")) {
		t.Fatal("due macchine allo stesso minuto (cambiare gli esempi se è un caso)")
	}
	// Senza identificativo: un minuto fisso nella fascia, non un errore.
	if m := MinutoDellaMacchina(nil); m < 7*time.Hour || m >= 20*time.Hour {
		t.Fatalf("senza identificativo: %v", m)
	}
	for _, id := range [][]byte{nil, {}} {
		if m := MinutoDellaMacchina(id); m != 13*time.Hour {
			t.Fatalf("senza identificativo: %v, atteso le 13:00", m)
		}
	}
}

func itoaL(i int) string {
	if i == 0 {
		return "0"
	}
	s := ""
	for ; i > 0; i /= 10 {
		s = string(rune('0'+i%10)) + s
	}
	return s
}

// Quando è dovuto: dal minuto della macchina in poi, una volta al giorno se riesce; se non riesce al più
// TentativiAlGiorno volte, a distanza di AttesaFraTentativi.
func TestDovuto(t *testing.T) {
	minuto := 9*time.Hour + 17*time.Minute
	giorno := func(g, h, m int) time.Time { return time.Date(2026, 12, g, h, m, 0, 0, clock.Roma) }
	var s turno
	if s.dovuto(giorno(21, 9, 16), minuto) {
		t.Fatal("prima del minuto")
	}
	if !s.dovuto(giorno(21, 9, 17), minuto) {
		t.Fatal("al minuto")
	}
	s.segna(giorno(21, 9, 17), true)
	if s.dovuto(giorno(21, 15, 0), minuto) || s.dovuto(giorno(21, 23, 59), minuto) {
		t.Fatal("due volte nello stesso giorno")
	}
	if s.dovuto(giorno(22, 9, 0), minuto) || !s.dovuto(giorno(22, 9, 17), minuto) {
		t.Fatal("il giorno dopo")
	}
	// Fallimenti: dopo 30 minuti, al più 3 al giorno.
	var f turno
	f.segna(giorno(21, 9, 17), false)
	if f.dovuto(giorno(21, 9, 46), minuto) || !f.dovuto(giorno(21, 9, 47), minuto) {
		t.Fatal("attesa fra i tentativi")
	}
	f.segna(giorno(21, 9, 47), false)
	f.segna(giorno(21, 10, 17), false)
	if f.dovuto(giorno(21, 18, 0), minuto) {
		t.Fatal("più di 3 tentativi")
	}
	if !f.dovuto(giorno(22, 9, 17), minuto) {
		t.Fatal("il giorno dopo si riprova")
	}
	// Fuori dalla fascia 07:00–19:59 mai, nemmeno dopo un riavvio (finestra della D-215).
	var r turno
	if r.dovuto(giorno(21, 23, 0), minuto) {
		t.Fatal("riavvio alle 23:00: dovuto")
	}
	if r.dovuto(giorno(22, 6, 0), minuto) {
		t.Fatal("riavvio alle 06:00: dovuto")
	}
	if r.dovuto(giorno(21, 20, 0), minuto) || !r.dovuto(giorno(21, 19, 59), minuto) {
		t.Fatal("fine della fascia")
	}
	// Il terzo tentativo cadrebbe dopo le 20:00: salta al giorno dopo.
	tardi := 19*time.Hour + 10*time.Minute
	var g turno
	g.segna(giorno(21, 19, 10), false)
	g.segna(giorno(21, 19, 40), false)
	if g.dovuto(giorno(21, 20, 10), tardi) {
		t.Fatal("terzo tentativo oltre le 20:00")
	}
	if g.dovuto(giorno(22, 19, 9), tardi) || !g.dovuto(giorno(22, 19, 10), tardi) {
		t.Fatal("il giorno dopo al minuto")
	}
	// Orologio tornato indietro: si riprova.
	var o turno
	o.segna(giorno(21, 12, 0), false)
	if !o.dovuto(giorno(21, 11, 0), minuto) {
		t.Fatal("orologio indietro")
	}
}

// Un rifiuto (indice o pacchetto non validi, rinvio) chiude il giorno; rete e disco si ritentano.
func TestRifiutoChiudeIlGiorno(t *testing.T) {
	for _, c := range []struct {
		err     error
		rifiuto bool
	}{
		{nil, true},
		{fmt.Errorf("x: %w", ErrRifiutato), true},
		{fmt.Errorf("x: %w", &pacchetto.Rifiuto{Messaggio: "firma"}), true},
		{fmt.Errorf("x: %w", modelli.ErrRinvio), true},
		{fmt.Errorf("x: %w", modelli.ErrImpronta), true},
		{fmt.Errorf("x: %w", modelli.ErrTroppoLungo), true},
		{fmt.Errorf("x: %w", modelli.ErrSpazio), false},
		{fmt.Errorf("x: %w", ErrOccupata), false},
		{errors.New("connessione rifiutata"), false},
		{&modelli.Interrotto{Err: errors.New("rete")}, false},
	} {
		if got := controlloChiuso(c.err); got != c.rifiuto {
			t.Errorf("%v: %v", c.err, got)
		}
	}
}

// databaseDiProva è un database vero e vuoto, migrato, con un orologio finto.
func databaseDiProva(t *testing.T) (*db.DB, clock.Orologio) {
	t.Helper()
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	return d, o
}

// righeAudit conta le righe dell'azione per la versione.
func righeAudit(t *testing.T, d *db.DB, azione, versione string) int {
	t.Helper()
	var n int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit WHERE azione = ? AND id_risorsa = ?`, azione, versione).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// L'annuncio nell'audit: una riga updates.ready per versione, anche dopo un riavvio (si guarda l'audit, non la memoria).
func TestAnnuncioUnaVoltaPerVersione(t *testing.T) {
	d, o := databaseDiProva(t)
	conta := func(v string) int { return righeAudit(t, d, AzioneAudit, v) }
	for range 3 {
		if err := AnnunciaNellAudit(d, audit.Nuovo(d, o))(context.Background(), Pronto{Versione: "1.3.0", Canale: "stabile"}); err != nil {
			t.Fatal(err)
		}
	}
	if conta("1.3.0") != 1 {
		t.Fatalf("%d righe per 1.3.0", conta("1.3.0"))
	}
	if err := AnnunciaNellAudit(d, audit.Nuovo(d, o))(context.Background(), Pronto{Versione: "1.4.0", Canale: "stabile"}); err != nil {
		t.Fatal(err)
	}
	if conta("1.4.0") != 1 {
		t.Fatal("1.4.0")
	}
	var attore, dati string
	if err := d.Lettura.QueryRow(`SELECT attore, dati FROM eventi_audit WHERE azione = ? AND id_risorsa = '1.3.0'`, AzioneAudit).Scan(&attore, &dati); err != nil {
		t.Fatal(err)
	}
	if attore != AttoreAudit || dati != `{"channel":"stabile","version":"1.3.0"}` {
		t.Fatalf("%q %q", attore, dati)
	}
}

// Slice 216b: l'ultimo controllo del lavoro resta in memoria per la pagina «Aggiornamenti» (ora ed esito in tre
// categorie, senza il motivo, che può contenere l'indirizzo del server); prima del primo controllo non c'è.
func TestUltimoControlloInMemoria(t *testing.T) {
	quando := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC) // le 12:00 di Roma, nella fascia
	for _, c := range []struct {
		indirizzo string
		esito     string
	}{
		{"", ControlloFatto},
		{"http://aggiornamenti.esempio.invalid", ControlloNonRiuscito},
	} {
		co := &Controllore{Indirizzo: c.indirizzo, Canale: "stabile", Programma: "1.2.0", Cartella: filepath.Join(t.TempDir(), "assente")}
		if _, ok := co.Ultimo(); ok {
			t.Fatal("ultimo controllo prima del lavoro")
		}
		giri := 0
		co.Lavoro(context.Background(), func(context.Context, time.Duration) bool { giri++; return giri == 1 },
			clock.NuovoFinto(quando), 7*time.Hour)
		u, ok := co.Ultimo()
		if !ok || !u.Quando.Equal(quando) || u.Esito != c.esito || u.Pronta != "" {
			t.Errorf("%q: %+v %v", c.indirizzo, u, ok)
		}
	}
	for err, atteso := range map[error]string{nil: ControlloFatto, fmt.Errorf("x: %w", ErrRifiutato): ControlloRifiutato,
		errors.New("rete"): ControlloNonRiuscito} {
		if e := esitoDelControllo(err); e != atteso {
			t.Errorf("%v: %q", err, e)
		}
	}
}
