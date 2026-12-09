package emergenza

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/uscita"
)

// La riga libera e la numerazione (slice 182, EME-05, EME-07, EME-11, EME-22 in parte), come create_entry/5 e
// @insert_entry dello standalone a go-baseline (emergency_register_test.exs: "create_entry/4 arithmetic", "create_entry/4
// refusals", "the annual sequence", "a line bound to a bag"). Tutti i dati sono inventati.

// rigaDi legge una riga dal modulo, che deve essere valida.
func rigaDi(t *testing.T, descrizione, importo string) Riga {
	t.Helper()
	r, rif := LeggiRiga(ModuloRiga{Descrizione: &descrizione, Importo: &importo})
	if rif != nil {
		t.Fatalf("LeggiRiga: %v", rif.Errori)
	}
	return r
}

type rigaScrittaDB struct {
	evento, anno, numero, lordo, imponibile, iva, giro int64
	aliquota                                           int
	descrizione, pagamento, creato                     string
	cliente, attore                                    *string
	busta, stornoDi                                    *int64
}

func rigaDelDB(t *testing.T, r *Registro, id int64) rigaScrittaDB {
	t.Helper()
	var x rigaScrittaDB
	if err := r.d.Lettura.QueryRow(`SELECT evento_emergenza_id, anno_documento, numero, descrizione, lordo_centesimi, aliquota_iva,
		imponibile_centesimi, iva_centesimi, pagamento, nome_cliente, busta_id, storno_di_id, giro_addebito, attore, creato_il
		FROM righe_emergenza WHERE id = ?`, id).Scan(&x.evento, &x.anno, &x.numero, &x.descrizione, &x.lordo, &x.aliquota,
		&x.imponibile, &x.iva, &x.pagamento, &x.cliente, &x.busta, &x.stornoDi, &x.giro, &x.attore, &x.creato); err != nil {
		t.Fatal(err)
	}
	return x
}

// registroRighe è registroScritture con la funzione che sposta l'orologio.
func registroRighe(t *testing.T) (*Registro, func(time.Time)) {
	t.Helper()
	r, _, o, _ := registroScritture(t)
	return r, o.Imposta
}

func contaRighe(t *testing.T, r *Registro) int {
	t.Helper()
	var n int
	if err := r.d.Lettura.QueryRow(`SELECT count(*) FROM righe_emergenza`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func apriProva(t *testing.T, r *Registro) int64 {
	t.Helper()
	a, err := r.Apri(ctx, leggi(t, ptr("Guasto inventato"), nil), ctxTitolare, false)
	if err != nil {
		t.Fatal(err)
	}
	return a.ID
}

// inventario: EME-05, EME-06, EME-07, EME-22
// Una riga libera: lo scorporo della 179, il numero 1 dell'anno di Roma, autore, istante, nessuna busta, giro 0;
// emergency.entry_create con evento, anno, numero, lordo, aliquota, pagamento e busta (null), mai il cliente né la
// descrizione. Prima un evento chiuso con due righe del 2025: evento (2), riga (3) e numero (1) sono tre valori diversi.
func TestRegistraRigaLibera(t *testing.T) {
	r, _ := registroRighe(t)
	vecchio := apriProva(t, r)
	mettiRigaAnno(t, r, vecchio, 2025, 900)
	mettiRigaAnno(t, r, vecchio, 2025, 901)
	if err := r.Chiudi(ctx, vecchio, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	ev := apriProva(t, r)
	m := ModuloRiga{Descrizione: ptr("  Cinturino <inventato>  "), Importo: ptr("12,20"), Aliquota: ptr("10"),
		Pagamento: ptr("pos"), Cliente: ptr("  Cliente Inventato  ")}
	riga, rif := LeggiRiga(m)
	if rif != nil {
		t.Fatal(rif.Errori)
	}
	s, err := r.Registra(ctx, ev, riga, audit.Contesto{Attore: "banco@esempio.it"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Numero != 1 || s.Anno != 2026 || s.ID != 3 || ev != 2 {
		t.Errorf("scritta: %+v nell'evento %d", s, ev)
	}
	x := rigaDelDB(t, r, s.ID)
	if x.evento != ev || x.anno != 2026 || x.numero != 1 || x.descrizione != "Cinturino <inventato>" || x.lordo != 1220 ||
		x.aliquota != 10 || x.imponibile != 1109 || x.iva != 111 || x.pagamento != "pos" || x.cliente == nil ||
		*x.cliente != "Cliente Inventato" || x.busta != nil || x.stornoDi != nil || x.giro != 0 || x.attore == nil ||
		*x.attore != "banco@esempio.it" || x.creato != "2026-12-09T07:15:30.123456Z" {
		t.Errorf("riga: %+v", x)
	}
	g := righeAudit(t, r.d)
	want := rigaAudit{"banco@esempio.it", "emergency.entry_create", "emergency_entry", sid(s.ID), "ok",
		`{"document_year":2026,"emergency_event_id":` + sid(ev) + `,"gross_cents":1220,"number":1,"payment_method":"pos","repair_id":null,"vat_rate_percent":10}`}
	if len(g) != 4 || g[3] != want || want.id != "3" || !strings.Contains(want.dati, `"emergency_event_id":2,`) {
		t.Fatalf("audit: %+v", g)
	}
	if strings.Contains(g[3].dati, "Cliente") || strings.Contains(g[3].dati, "Cinturino") {
		t.Errorf("audit con il cliente o la descrizione: %s", g[3].dati)
	}
}

// inventario: EME-05, EME-06
// Virgola e punto sono lo stesso importo; senza aliquota e pagamento i predefiniti (22, contanti); 0% è tutto imponibile.
func TestRegistraVirgolaEPunto(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	for i, c := range []struct {
		importo, aliquota string
		lordo, imp, iva   int64
	}{{"12,20", "", 1220, 1000, 220}, {"12.20", "", 1220, 1000, 220}, {"7.5", "4", 750, 721, 29}, {"3", "0", 300, 300, 0}} {
		m := ModuloRiga{Descrizione: ptr("Batteria"), Importo: ptr(c.importo)}
		if c.aliquota != "" {
			m.Aliquota = ptr(c.aliquota)
		}
		riga, rif := LeggiRiga(m)
		if rif != nil {
			t.Fatal(rif.Errori)
		}
		s, err := r.Registra(ctx, ev, riga, ctxTitolare)
		if err != nil {
			t.Fatal(err)
		}
		x := rigaDelDB(t, r, s.ID)
		if s.Numero != int64(i+1) || x.lordo != c.lordo || x.imponibile != c.imp || x.iva != c.iva || x.pagamento != "contanti" {
			t.Errorf("%s: %+v %+v", c.importo, s, x)
		}
	}
}

// inventario: EME-07
// La numerazione è dell'anno, non dell'evento: un secondo evento continua; l'anno scorso non conta; il numero dopo è il
// massimo più uno, non il conto delle righe né l'id.
func TestNumerazioneDellAnno(t *testing.T) {
	r, _ := registroRighe(t)
	primo := apriProva(t, r)
	mettiRigaAnno(t, r, primo, 2025, 900)
	a, err := r.Registra(ctx, primo, rigaDi(t, "Uno", "1"), ctxTitolare)
	if err != nil || a.Numero != 1 {
		t.Fatalf("prima: %+v %v", a, err)
	}
	b, err := r.Registra(ctx, primo, rigaDi(t, "Due", "2"), ctxTitolare)
	if err != nil || b.Numero != 2 {
		t.Fatalf("seconda: %+v %v", b, err)
	}
	if err := r.Chiudi(ctx, primo, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	secondo := apriProva(t, r)
	c, err := r.Registra(ctx, secondo, rigaDi(t, "Tre", "3"), ctxTitolare)
	if err != nil || c.Numero != 3 || c.Anno != 2026 {
		t.Fatalf("secondo evento: %+v %v", c, err)
	}
	mettiRigaAnno(t, r, secondo, 2026, 7)
	d, err := r.Registra(ctx, secondo, rigaDi(t, "Otto", "8"), ctxTitolare)
	if err != nil || d.Numero != 8 {
		t.Fatalf("dopo il 7: %+v %v", d, err)
	}
	if x := rigaDelDB(t, r, c.ID); x.evento != secondo {
		t.Errorf("evento della terza: %d", x.evento)
	}
}

// mettiRigaAnno scrive a mano una riga dell'evento con anno e numero dati.
func mettiRigaAnno(t *testing.T, r *Registro, evento, anno, numero int64) {
	t.Helper()
	if _, err := r.d.Scrittura.Exec(`INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione,
		lordo_centesimi, aliquota_iva, imponibile_centesimi, iva_centesimi, pagamento, creato_il)
		VALUES (?, ?, ?, 'Scritta a mano', 100, 22, 82, 18, 'contanti', '2026-01-02T09:00:00.000000Z')`, evento, anno, numero); err != nil {
		t.Fatal(err)
	}
}

// inventario: EME-07
// L'anno è quello di Roma al momento della scrittura: alle 23:59 del 31 dicembre (22:59 UTC) è ancora il 2026 e il
// numero continua; alle 00:01 del 1° gennaio (23:01 UTC, in UTC ancora il 2026) è il 2027 e si riparte da 1.
func TestNumerazioneACapodanno(t *testing.T) {
	r, imposta := registroRighe(t)
	ev := apriProva(t, r)
	if _, err := r.Registra(ctx, ev, rigaDi(t, "Prima", "1"), ctxTitolare); err != nil {
		t.Fatal(err)
	}
	imposta(time.Date(2026, 12, 31, 22, 59, 0, 0, time.UTC))
	a, err := r.Registra(ctx, ev, rigaDi(t, "Vigilia", "1"), ctxTitolare)
	if err != nil || a.Anno != 2026 || a.Numero != 2 {
		t.Fatalf("23:59 di Roma: %+v %v", a, err)
	}
	imposta(time.Date(2026, 12, 31, 23, 1, 0, 0, time.UTC))
	b, err := r.Registra(ctx, ev, rigaDi(t, "Capodanno", "1"), ctxTitolare)
	if err != nil || b.Anno != 2027 || b.Numero != 1 {
		t.Fatalf("00:01 di Roma: %+v %v", b, err)
	}
	c, err := r.Registra(ctx, ev, rigaDi(t, "Dopo", "1"), ctxTitolare)
	if err != nil || c.Anno != 2027 || c.Numero != 2 {
		t.Fatalf("dopo: %+v %v", c, err)
	}
	if x := rigaDelDB(t, r, b.ID); x.anno != 2027 || x.creato != "2026-12-31T23:01:00.000000Z" {
		t.Errorf("riga di Capodanno: %+v", x)
	}
}

// inventario: EME-11
// Evento chiuso: ErrNonAperto; evento che non c'è: ErrEventoNonTrovato. Niente scritto, nessuna riga d'audit e nessun
// numero consumato: la riga dopo, nell'evento aperto, è la 1. Una riga non finisce mai in un altro evento aperto.
func TestRigaInEventoChiusoOInesistente(t *testing.T) {
	r, _ := registroRighe(t)
	chiuso := apriProva(t, r)
	if err := r.Chiudi(ctx, chiuso, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	aperto := apriProva(t, r)
	if _, err := r.Registra(ctx, chiuso, rigaDi(t, "Rifiutata", "5"), ctxTitolare); !errors.Is(err, ErrNonAperto) {
		t.Errorf("evento chiuso: %v", err)
	}
	if _, err := r.Registra(ctx, 9999, rigaDi(t, "Rifiutata", "5"), ctxTitolare); !errors.Is(err, ErrEventoNonTrovato) {
		t.Errorf("evento inesistente: %v", err)
	}
	if n := contaRighe(t, r); n != 0 || len(righeAudit(t, r.d)) != 3 {
		t.Fatalf("righe %d, audit %+v", n, righeAudit(t, r.d))
	}
	s, err := r.Registra(ctx, aperto, rigaDi(t, "Buona", "5"), ctxTitolare)
	if err != nil || s.Numero != 1 || rigaDelDB(t, r, s.ID).evento != aperto {
		t.Errorf("dopo i rifiuti: %+v %v", s, err)
	}
}

// inventario: EME-22
// Se la riga d'audit non si scrive non si scrive la riga, e il numero non è consumato.
func TestRigaSenzaAuditNonScrive(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	if _, err := r.d.Scrittura.Exec(`CREATE TRIGGER prova_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'emergency.entry_create'
		BEGIN SELECT RAISE(ABORT, 'audit inventato rifiutato'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := r.Registra(ctx, ev, rigaDi(t, "Senza audit", "5"), ctxTitolare)
	if err == nil || errors.Is(err, ErrRigaNonRegistrata) || errors.Is(err, ErrNonAperto) {
		t.Fatalf("scritta senza audit: %v", err)
	}
	if n := contaRighe(t, r); n != 0 {
		t.Fatalf("righe: %d", n)
	}
	if _, err := r.d.Scrittura.Exec(`DROP TRIGGER prova_audit`); err != nil {
		t.Fatal(err)
	}
	if s, err := r.Registra(ctx, ev, rigaDi(t, "Con audit", "5"), ctxTitolare); err != nil || s.Numero != 1 {
		t.Errorf("dopo: %+v %v", s, err)
	}
}

// inventario: EME-05
// Un errore dell'istruzione di scrittura (qui un trigger di prova) è ErrRigaNonRegistrata («Riga non registrata.»), come
// write_refused: niente scritto.
func TestRigaRifiutataDalDatabase(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	if _, err := r.d.Scrittura.Exec(`CREATE TRIGGER prova_riga BEFORE INSERT ON righe_emergenza
		BEGIN SELECT RAISE(ABORT, 'riga inventata rifiutata'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Registra(ctx, ev, rigaDi(t, "Rifiutata", "5"), ctxTitolare); !errors.Is(err, ErrRigaNonRegistrata) {
		t.Errorf("errore: %v", err)
	}
	if contaRighe(t, r) != 0 || len(righeAudit(t, r.d)) != 1 {
		t.Error("scritto qualcosa")
	}
}

// inventario: EME-07
// Venti scritture in gara sullo stesso evento: tutte riuscite, numeri da 1 a 20 senza doppioni né buchi (transazione
// IMMEDIATE e MAX+1 nella stessa istruzione). Limite: lo scrittore del database ha una connessione sola, quindi le
// goroutine si mettono in fila già nel pool; il test non prova due processi che scrivono sullo stesso file (lì decide il
// lucchetto IMMEDIATE di SQLite, come nello standalone).
func TestRigheInGara(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	riga := rigaDi(t, "Gara", "1")
	const n = 20
	numeri := make(chan int64, n)
	errs := make(chan error, n)
	var via sync.WaitGroup
	for range n {
		via.Add(1)
		go func() {
			defer via.Done()
			s, err := r.Registra(ctx, ev, riga, ctxTitolare)
			errs <- err
			numeri <- s.Numero
		}()
	}
	via.Wait()
	close(errs)
	close(numeri)
	for err := range errs {
		if err != nil {
			t.Errorf("errore: %v", err)
		}
	}
	visti := map[int64]bool{}
	for x := range numeri {
		visti[x] = true
	}
	for i := int64(1); i <= n; i++ {
		if !visti[i] {
			t.Errorf("manca il numero %d: %v", i, visti)
		}
	}
	if len(visti) != n || contaRighe(t, r) != n {
		t.Errorf("numeri %v, righe %d", visti, contaRighe(t, r))
	}
}

// postaInPanico va in panico all'accodamento.
type postaInPanico struct{}

func (postaInPanico) Accoda(context.Context, uscita.Destinazione, uscita.Contenuto, audit.Contesto) (int64, error) {
	panic("coda inventata in panico")
}

// inventario: EME-02
// Una coda che va in panico mentre avvisa il titolare: l'evento resta aperto e salvato, l'avviso dice l'errore.
func TestApriConLaCodaInPanico(t *testing.T) {
	r, d, _, _ := registroScritture(t)
	configuraTelegram(t, d)
	r.ConPosta(postaInPanico{})
	a, err := r.Apri(ctx, leggi(t, ptr("Guasto"), nil), audit.Contesto{Attore: "banco@esempio.it"}, true)
	if err != nil || a.Avviso == nil || !strings.Contains(a.Avviso.Error(), "panico") {
		t.Fatalf("Apri: %+v %v", a, err)
	}
	if e := eventoDel(t, d, a.ID); e.fine != nil {
		t.Errorf("evento: %+v", e)
	}
	if c, err := r.EventoCorrente(ctx); err != nil || c == nil || c.ID != a.ID {
		t.Errorf("evento corrente: %+v %v", c, err)
	}
}

// bustaProva scrive a mano una busta inventata (cliente compreso) e ne dà l'id.
func bustaProva(t *testing.T, r *Registro, id int64) int64 {
	t.Helper()
	for _, q := range []string{
		`INSERT OR IGNORE INTO clienti (id, nome, telefono, creato_il, aggiornato_il) VALUES (1, 'Cliente Finto', '+390000000009',
			'2026-01-15T08:05:00.000000Z', '2026-01-15T08:05:00.000000Z')`,
		`INSERT INTO buste (id, cliente_id, nome_cliente, telefono_cliente, numero, data_accettazione, descrizione, hash_token_pubblico,
			token_pubblico_scade_il, creato_il, aggiornato_il) VALUES (?, 1, 'Cliente Finto', '+390000000009', ?, '2026-01-15', 'Anello',
			randomblob(32), '2027-01-15T08:05:00.000000Z', '2026-01-15T08:05:00.000000Z', '2026-01-15T08:05:00.000000Z')`,
	} {
		var err error
		if strings.Contains(q, "buste") {
			_, err = r.d.Scrittura.Exec(q, id, sid(id)+"/26")
		} else {
			_, err = r.d.Scrittura.Exec(q)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// stornoAMano scrive lo storno della riga di, come reverse_entry o un import: numero dopo il massimo del 2026, importi
// di segno opposto, busta data (nil: uno storno importato senza busta).
func stornoAMano(t *testing.T, r *Registro, evento, di int64, busta any) int64 {
	t.Helper()
	res, err := r.d.Scrittura.Exec(`INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione,
		lordo_centesimi, aliquota_iva, imponibile_centesimi, iva_centesimi, pagamento, busta_id, storno_di_id, creato_il)
		SELECT ?, 2026, COALESCE(MAX(numero), 0) + 1, 'STORNO a mano', -100, 22, -82, -18, 'contanti', ?, ?, '2026-12-09T07:00:00.000000Z'
		FROM righe_emergenza WHERE anno_documento = 2026`, evento, busta, di)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// inventario: EME-07
// Il giro di addebito che la stessa INSERT conta (charge_round): una busta addebitata (giro 0) e stornata si addebita di
// nuovo nel giro 1; uno storno importato senza busta conta lo stesso, attraverso il collegamento (giro 2); uno storno di
// uno storno (scritto a mano: il codice non lo fa) non è un addebito stornato e non conta. Una riga libera stornata non
// sposta il giro della riga libera dopo (0): il conto guarda solo le righe della busta. Un secondo addebito vivo della
// stessa busta lo rifiuta l'indice (oggi «Riga non registrata.»; il doppione con il suo messaggio arriva con la 183).
func TestGiroDiAddebito(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	b := bustaProva(t, r, 7)
	giro := func(id int64) int64 { return rigaDelDB(t, r, id).giro }
	addebita := func() (RigaScritta, error) {
		s, ok, err := r.registra(ctx, ev, rigaDi(t, "Rip. "+sid(b), "1"), &b, ctxTitolare)
		if err == nil && !ok {
			t.Fatal("evento non aperto")
		}
		return s, err
	}
	a, err := addebita()
	if err != nil || giro(a.ID) != 0 || *rigaDelDB(t, r, a.ID).busta != b {
		t.Fatalf("primo addebito: %+v %v", a, err)
	}
	if _, err := addebita(); !errors.Is(err, ErrRigaNonRegistrata) {
		t.Errorf("secondo addebito vivo: %v", err)
	}
	s1 := stornoAMano(t, r, ev, a.ID, b)
	stornoAMano(t, r, ev, s1, b) // lo storno dello storno: non conta
	c, err := addebita()
	if err != nil || giro(c.ID) != 1 {
		t.Fatalf("dopo lo storno: %+v %v giro %d", c, err, giro(c.ID))
	}
	stornoAMano(t, r, ev, c.ID, nil)
	d, err := addebita()
	if err != nil || giro(d.ID) != 2 {
		t.Fatalf("dopo lo storno senza busta: %+v %v giro %d", d, err, giro(d.ID))
	}
	f, err := r.Registra(ctx, ev, rigaDi(t, "Libera", "1"), ctxTitolare)
	if err != nil || giro(f.ID) != 0 {
		t.Fatal(err)
	}
	stornoAMano(t, r, ev, f.ID, nil)
	g, err := r.Registra(ctx, ev, rigaDi(t, "Libera dopo", "1"), ctxTitolare)
	if err != nil || giro(g.ID) != 0 || rigaDelDB(t, r, g.ID).busta != nil {
		t.Errorf("riga libera dopo lo storno di una libera: %+v %v giro %d", g, err, giro(g.ID))
	}
}

// orologioRoma dà l'istante con il fuso di Roma, non in UTC.
type orologioRoma struct{ t time.Time }

func (o orologioRoma) Adesso() time.Time { return o.t }

// inventario: EME-07, EME-23
// Un orologio che dà l'ora con il fuso di Roma: la riga salva comunque l'istante in UTC e prende l'anno di Roma (00:30
// del 1° gennaio 2027 a Roma è il 31 dicembre 23:30 UTC).
func TestRigaConOrologioDiRoma(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	roma, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	r.o = orologioRoma{time.Date(2027, 1, 1, 0, 30, 0, 0, roma)}
	s, err := r.Registra(ctx, ev, rigaDi(t, "Capodanno", "1"), ctxTitolare)
	if err != nil {
		t.Fatal(err)
	}
	if x := rigaDelDB(t, r, s.ID); x.anno != 2027 || x.numero != 1 || x.creato != "2026-12-31T23:30:00.000000Z" {
		t.Errorf("riga: %+v", x)
	}
}
