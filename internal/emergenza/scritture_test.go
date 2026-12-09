package emergenza

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/uscita"
	"modernc.org/sqlite"
)

// Apertura e chiusura dell'evento (slice 181, EME-02, EME-14, EME-22 in parte), come open_event/3 e close_event/2 dello
// standalone a go-baseline (emergency_register_test.exs, describe "open_event/2 and current_event/0" e "close_event/2").
// Tutti i dati sono inventati.

var ctxTitolare = audit.Contesto{Attore: "titolare@esempio.it"}

const chatNegozio = "-1009999999999"

// postaFinta è la coda in uscita: tiene i messaggi e, per ognuno, se l'evento era già confermato quando è arrivato (letto
// con il collegamento di lettura, che non vede una transazione aperta).
type postaFinta struct {
	d        *db.DB
	errore   error
	messaggi []uscita.Destinazione
	testi    []string
	visto    []bool
}

func (p *postaFinta) Accoda(ctx context.Context, dest uscita.Destinazione, cont uscita.Contenuto, _ audit.Contesto) (int64, error) {
	var n int
	if err := p.d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM eventi_emergenza WHERE chiuso_il IS NULL`).Scan(&n); err != nil {
		return 0, err
	}
	p.visto = append(p.visto, n == 1)
	if p.errore != nil {
		return 0, p.errore
	}
	p.messaggi, p.testi = append(p.messaggi, dest), append(p.testi, cont.Testo)
	return int64(len(p.messaggi)), nil
}

func registroScritture(t *testing.T) (*Registro, *db.DB, *clock.Finto, *postaFinta) {
	t.Helper()
	r, d := registroProva(t)
	o := clock.NuovoFinto(time.Date(2026, 12, 9, 7, 15, 30, 123456000, time.UTC))
	r.o, r.reg = o, audit.Nuovo(d, o)
	p := &postaFinta{d: d}
	return r.ConPosta(p), d, o, p
}

func configuraTelegram(t *testing.T, d *db.DB) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO segreti_provider (nome, valore, aggiornato_il) VALUES ('outgoing.telegram.bot_token', '123456:AAH-token-di-prova', '2026-12-01T09:00:00.000000Z')`,
		`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('outgoing.telegram.chat_id', '` + chatNegozio + `', '2026-12-01T09:00:00.000000Z')`,
	} {
		if _, err := d.Scrittura.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

type rigaAudit struct{ attore, azione, risorsa, id, esito, dati string }

func righeAudit(t *testing.T, d *db.DB) []rigaAudit {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT attore, azione, risorsa, id_risorsa, esito, dati FROM eventi_audit WHERE azione LIKE 'emergency.%' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var out []rigaAudit
	for rr.Next() {
		var x rigaAudit
		if err := rr.Scan(&x.attore, &x.azione, &x.risorsa, &x.id, &x.esito, &x.dati); err != nil {
			t.Fatal(err)
		}
		out = append(out, x)
	}
	return out
}

type eventoScritto struct {
	inizio, motivo, creato, aggiornato  string
	fine, matricola, apertoDa, chiusoDa *string
	blocco                              int
}

func eventoDel(t *testing.T, d *db.DB, id int64) eventoScritto {
	t.Helper()
	var e eventoScritto
	if err := d.Lettura.QueryRow(`SELECT iniziato_il, chiuso_il, motivo, matricola_registratore, aperto_da, chiuso_da, blocco_aperto,
		creato_il, aggiornato_il FROM eventi_emergenza WHERE id = ?`, id).Scan(&e.inizio, &e.fine, &e.motivo, &e.matricola, &e.apertoDa,
		&e.chiusoDa, &e.blocco, &e.creato, &e.aggiornato); err != nil {
		t.Fatal(err)
	}
	return e
}

func contaEventi(t *testing.T, d *db.DB) int {
	t.Helper()
	var n int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM eventi_emergenza`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func leggi(t *testing.T, motivo, matricola *string) Evento {
	t.Helper()
	e, rif := LeggiEvento(motivo, matricola)
	if rif != nil {
		t.Fatalf("LeggiEvento: %v", rif.Errori)
	}
	return e
}

// inventario: EME-02, EME-22
// L'apertura scrive l'evento con l'istante di adesso, il motivo, la matricola, l'autore e il blocco; è l'evento corrente;
// emergency.event_open con il solo recorder_serial_present. Il motivo vuoto o assente è quello della D-178 (LeggiEvento),
// la matricola vuota nessuna e quella con gli spazi ripulita.
func TestApriEvento(t *testing.T) {
	r, d, _, _ := registroScritture(t)
	a, err := r.Apri(ctx, leggi(t, ptr("  Guasto <inventato>  "), ptr("  BY-9  ")), ctxTitolare, false)
	if err != nil || a.Avviso != nil {
		t.Fatalf("Apri: %v %v", err, a.Avviso)
	}
	e := eventoDel(t, d, a.ID)
	if e.inizio != "2026-12-09T07:15:30.123456Z" || e.creato != e.inizio || e.aggiornato != e.inizio || e.fine != nil ||
		e.motivo != "Guasto <inventato>" || e.matricola == nil || *e.matricola != "BY-9" || e.apertoDa == nil ||
		*e.apertoDa != "titolare@esempio.it" || e.chiusoDa != nil || e.blocco != 1 {
		t.Errorf("evento scritto: %+v", e)
	}
	c, err := r.EventoCorrente(ctx)
	if err != nil || c == nil || c.ID != a.ID {
		t.Fatalf("evento corrente: %+v %v", c, err)
	}
	want := []rigaAudit{{"titolare@esempio.it", "emergency.event_open", "emergency_event", sid(a.ID), "ok", `{"recorder_serial_present":true}`}}
	if g := righeAudit(t, d); len(g) != 1 || g[0] != want[0] {
		t.Errorf("audit: %+v", g)
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	for _, motivo := range []*string{nil, ptr(""), ptr("   ")} {
		a, err := r.Apri(ctx, leggi(t, motivo, ptr("   ")), ctxTitolare, false)
		if err != nil {
			t.Fatal(err)
		}
		if e := eventoDel(t, d, a.ID); e.motivo != "Registratore telematico non disponibile" || e.matricola != nil {
			t.Errorf("motivo %v: %+v", motivo, e)
		}
		g := righeAudit(t, d)
		if x := g[len(g)-1]; x.azione != "emergency.event_open" || x.dati != `{"recorder_serial_present":false}` {
			t.Errorf("audit senza matricola: %+v", x)
		}
		if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
			t.Fatal(err)
		}
	}
}

// inventario: EME-02
// Il secondo evento aperto lo rifiuta l'indice unico parziale: ErrGiaAperto, niente scritto (né evento né audit), il
// corrente resta il primo. Chiuso il primo, il registro si riapre e il primo va nello storico.
func TestApriSecondoEventoRifiutato(t *testing.T) {
	r, d, _, _ := registroScritture(t)
	primo, err := r.Apri(ctx, leggi(t, ptr("Primo"), nil), ctxTitolare, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apri(ctx, leggi(t, ptr("Secondo"), nil), ctxTitolare, true); !errors.Is(err, ErrGiaAperto) {
		t.Fatalf("secondo: %v", err)
	}
	if n := contaEventi(t, d); n != 1 {
		t.Errorf("eventi: %d", n)
	}
	if g := righeAudit(t, d); len(g) != 1 {
		t.Errorf("audit: %+v", g)
	}
	if c, _ := r.EventoCorrente(ctx); c == nil || c.ID != primo.ID {
		t.Errorf("corrente: %+v", c)
	}
	if err := r.Chiudi(ctx, primo.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	secondo, err := r.Apri(ctx, leggi(t, ptr("Secondo guasto"), nil), ctxTitolare, false)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := r.EventoCorrente(ctx); c == nil || c.ID != secondo.ID {
		t.Errorf("corrente dopo la riapertura: %+v", c)
	}
	if s, _ := r.Storico(ctx); len(s) != 1 || s[0].ID != primo.ID {
		t.Errorf("storico: %+v", s)
	}
}

// inventario: EME-02
// L'avviso al titolare (notify_owner/2): solo se lo chiede la pagina (ha aperto chi non è il titolare), in coda per la
// chat del negozio, dopo il commit, con il testo dello standalone; il titolare non avvisa nessuno; Telegram non
// configurato, senza coda o una coda che rifiuta non tolgono l'evento (l'esito dice perché).
func TestApriAvvisaIlTitolare(t *testing.T) {
	r, d, _, p := registroScritture(t)
	configuraTelegram(t, d)
	a, err := r.Apri(ctx, leggi(t, ptr("Blackout"), nil), audit.Contesto{Attore: "banco@esempio.it"}, true)
	if err != nil || a.Avviso != nil {
		t.Fatalf("Apri: %v %v", err, a.Avviso)
	}
	if len(p.messaggi) != 1 || p.messaggi[0] != (uscita.Destinazione{Canale: "telegram", Destinatario: "shop", Indirizzo: chatNegozio}) ||
		p.testi[0] != "🚨 Registro d'Emergenza aperto da staff.\nMotivo: Blackout\nEvento #"+sid(a.ID) || !p.visto[0] {
		t.Errorf("avviso: %+v %q %v", p.messaggi, p.testi, p.visto)
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	// Il titolare: nessun avviso.
	a, err = r.Apri(ctx, leggi(t, ptr("Blackout"), nil), ctxTitolare, false)
	if err != nil || a.Avviso != nil || len(p.visto) != 1 {
		t.Fatalf("titolare: %v %v %d", err, a.Avviso, len(p.visto))
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	// Una coda che rifiuta: l'evento resta aperto.
	p.errore = uscita.ErrNonConfigurato
	a, err = r.Apri(ctx, leggi(t, ptr("Blackout"), nil), audit.Contesto{Attore: "banco@esempio.it"}, true)
	if err != nil || !errors.Is(a.Avviso, uscita.ErrNonConfigurato) {
		t.Fatalf("coda che rifiuta: %v %v", err, a.Avviso)
	}
	if c, _ := r.EventoCorrente(ctx); c == nil || c.ID != a.ID {
		t.Errorf("evento tolto dalla coda che rifiuta: %+v", c)
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	// Senza coda.
	r.posta = nil
	a, err = r.Apri(ctx, leggi(t, ptr("Blackout"), nil), audit.Contesto{Attore: "banco@esempio.it"}, true)
	if err != nil || !errors.Is(a.Avviso, uscita.ErrNonConfigurato) {
		t.Fatalf("senza coda: %v %v", err, a.Avviso)
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
}

// inventario: EME-02
// Telegram non configurato: nessun messaggio, l'evento è aperto.
func TestApriSenzaTelegram(t *testing.T) {
	r, _, _, p := registroScritture(t)
	a, err := r.Apri(ctx, leggi(t, ptr("Blackout"), nil), audit.Contesto{Attore: "banco@esempio.it"}, true)
	if err != nil || !errors.Is(a.Avviso, uscita.ErrNonConfigurato) || len(p.visto) != 0 {
		t.Fatalf("Apri: %v %v %d", err, a.Avviso, len(p.visto))
	}
	if c, _ := r.EventoCorrente(ctx); c == nil || c.ID != a.ID {
		t.Errorf("corrente: %+v", c)
	}
}

// inventario: EME-14, EME-22
// La chiusura: chiuso_il, chiuso_da e aggiornato_il di adesso, emergency.event_close senza dati; la seconda chiusura è
// ErrGiaChiuso e non scrive niente (una sola riga d'audit), un evento che non c'è ErrEventoNonTrovato.
func TestChiudiEvento(t *testing.T) {
	r, d, o, _ := registroScritture(t)
	a, err := r.Apri(ctx, leggi(t, ptr("Guasto"), nil), ctxTitolare, false)
	if err != nil {
		t.Fatal(err)
	}
	o.Sposta(90 * time.Minute)
	if err := r.Chiudi(ctx, a.ID, audit.Contesto{Attore: "altro.titolare@esempio.it"}); err != nil {
		t.Fatal(err)
	}
	e := eventoDel(t, d, a.ID)
	if e.fine == nil || *e.fine != "2026-12-09T08:45:30.123456Z" || e.aggiornato != *e.fine || e.inizio != "2026-12-09T07:15:30.123456Z" ||
		e.chiusoDa == nil || *e.chiusoDa != "altro.titolare@esempio.it" {
		t.Errorf("evento chiuso: %+v", e)
	}
	if c, _ := r.EventoCorrente(ctx); c != nil {
		t.Errorf("ancora corrente: %+v", c)
	}
	o.Sposta(time.Minute)
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); !errors.Is(err, ErrGiaChiuso) {
		t.Fatalf("seconda chiusura: %v", err)
	}
	if e2 := eventoDel(t, d, a.ID); *e2.fine != *e.fine || *e2.chiusoDa != *e.chiusoDa {
		t.Errorf("la seconda chiusura ha scritto: %+v", e2)
	}
	if err := r.Chiudi(ctx, 9999, ctxTitolare); !errors.Is(err, ErrEventoNonTrovato) {
		t.Fatalf("inesistente: %v", err)
	}
	g := righeAudit(t, d)
	want := rigaAudit{"altro.titolare@esempio.it", "emergency.event_close", "emergency_event", sid(a.ID), "ok", "{}"}
	if len(g) != 2 || g[1] != want {
		t.Errorf("audit: %+v", g)
	}
}

// inventario: EME-22
// La riga d'audit nella stessa transazione: se emergency.event_open o emergency.event_close non si scrivono, non si
// apre e non si chiude niente, e l'avviso non parte.
func TestApriEChiudiSenzaAuditNonScrivono(t *testing.T) {
	r, d, _, p := registroScritture(t)
	configuraTelegram(t, d)
	if _, err := d.Scrittura.Exec(`CREATE TRIGGER prova_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione LIKE 'emergency.%'
		BEGIN SELECT RAISE(ABORT, 'audit inventato rifiutato'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apri(ctx, leggi(t, ptr("Guasto"), nil), audit.Contesto{Attore: "banco@esempio.it"}, true); err == nil {
		t.Fatal("aperto senza audit")
	}
	if n := contaEventi(t, d); n != 0 || len(p.visto) != 0 {
		t.Errorf("eventi %d, avvisi %d", n, len(p.visto))
	}
	if _, err := d.Scrittura.Exec(`DROP TRIGGER prova_audit`); err != nil {
		t.Fatal(err)
	}
	a, err := r.Apri(ctx, leggi(t, ptr("Guasto"), nil), ctxTitolare, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Scrittura.Exec(`CREATE TRIGGER prova_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'emergency.event_close'
		BEGIN SELECT RAISE(ABORT, 'audit inventato rifiutato'); END`); err != nil {
		t.Fatal(err)
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err == nil || errors.Is(err, ErrGiaChiuso) {
		t.Fatalf("chiuso senza audit: %v", err)
	}
	if e := eventoDel(t, d, a.ID); e.fine != nil || e.chiusoDa != nil {
		t.Errorf("chiusura scritta senza audit: %+v", e)
	}
}

// inventario: EME-02
// Il doppione si riconosce dalla colonna nel messaggio di SQLite (scelta tecnica 5 del piano): se il messaggio cambiasse,
// il secondo «Apri» non sarebbe più ErrGiaAperto e questo test lo direbbe; un altro errore resta un errore.
func TestDoppioneDelBloccoDalMessaggio(t *testing.T) {
	_, d, _, _ := registroScritture(t)
	ins := `INSERT INTO eventi_emergenza (iniziato_il, motivo, blocco_aperto, creato_il, aggiornato_il) VALUES
		('2026-12-01T09:00:00.000000Z', 'Prova', 1, '2026-12-01T09:00:00.000000Z', '2026-12-01T09:00:00.000000Z')`
	if _, err := d.Scrittura.Exec(ins); err != nil {
		t.Fatal(err)
	}
	_, err := d.Scrittura.Exec(ins)
	if !bloccoAperto(err) {
		t.Fatalf("doppione non riconosciuto: %v", err)
	}
	if bloccoAperto(sql.ErrNoRows) || bloccoAperto(nil) {
		t.Error("un altro errore preso per il doppione")
	}
}

// Un altro vincolo UNIQUE (qui un indice unico di prova sul motivo, stesso codice 2067) non è il doppione dell'evento
// aperto: bloccoAperto guarda la colonna del blocco, e Apri lo restituisce com'è, non come ErrGiaAperto.
func TestAltroVincoloUnicoNonEIlDoppione(t *testing.T) {
	r, d, _, _ := registroScritture(t)
	if _, err := d.Scrittura.Exec(`CREATE UNIQUE INDEX prova_motivo_unico ON eventi_emergenza (motivo)`); err != nil {
		t.Fatal(err)
	}
	a, err := r.Apri(ctx, leggi(t, ptr("Uguale"), nil), ctxTitolare, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	_, err = r.Apri(ctx, leggi(t, ptr("Uguale"), nil), ctxTitolare, false)
	var se *sqlite.Error
	if !errors.As(err, &se) || se.Code() != sqliteUnico {
		t.Fatalf("atteso un altro UNIQUE (2067): %v", err)
	}
	if bloccoAperto(err) || errors.Is(err, ErrGiaAperto) {
		t.Errorf("un altro vincolo UNIQUE preso per il doppione: %v", err)
	}
	if n := contaEventi(t, d); n != 1 {
		t.Errorf("eventi: %d", n)
	}
	if g := righeAudit(t, d); len(g) != 2 {
		t.Errorf("audit: %+v", g)
	}
}

// Due aperture in gara: l'indice unico parziale ne lascia passare una sola, l'altra è ErrGiaAperto.
func TestApriInGara(t *testing.T) {
	r, d, _, _ := registroScritture(t)
	errs := make(chan error, 2)
	var via sync.WaitGroup
	for _, e := range []Evento{leggi(t, ptr("Gara uno"), nil), leggi(t, ptr("Gara due"), nil)} {
		via.Add(1)
		go func() {
			defer via.Done()
			_, err := r.Apri(ctx, e, ctxTitolare, false)
			errs <- err
		}()
	}
	via.Wait()
	close(errs)
	var ok, doppi int
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrGiaAperto):
			doppi++
		default:
			t.Errorf("errore inatteso: %v", err)
		}
	}
	if ok != 1 || doppi != 1 || contaEventi(t, d) != 1 {
		t.Errorf("riuscite %d, doppioni %d, eventi %d", ok, doppi, contaEventi(t, d))
	}
}

func sid(id int64) string { return strconv.FormatInt(id, 10) }
