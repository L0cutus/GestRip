package vendite

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// La chiusura e la riapertura (slice 154, VEN-16, VEN-17), come OnlineSales.return_sale/4, refund_sale/4, annul_sale/4,
// reopen_sale/3 e i test di online_sales_test.exs dello standalone a go-baseline («return, refund, and annulment require a
// date and reason and are terminal», «reopening a closed sale returns it to issued and leaves the closure in the audit»,
// «reopening refuses a sale that is not closed and changes nothing», «a second reopening of the same sale finds nothing
// left to reopen», «reopening without a reason writes neither the status nor an audit line», «reopening moves the sale it
// names and leaves every other closed sale closed», «a failed reopening audit rolls the status back»). Tutti i dati sono
// inventati.

const istanteChiusura = "2026-11-20T10:00:00.000000Z"

// emessaDiProva crea ed emette una vendita del 5/9/2026 con una foto e dà il suo id; l'orologio va avanti di un'ora.
func emessaDiProva(t *testing.T, p provaFoto) int64 {
	t.Helper()
	id := crea(t, p.v, minimo("sale_on", "2026-09-05", "internal_notes", "Nota interna inventata"))
	p.allega(t, id, 1)
	emetti(t, p.v, id)
	p.o.Sposta(time.Hour)
	return id
}

// soloRevisioni è istantanea senza la riga della vendita e senza il conto dell'audit: revisioni, foto, sigilli e contatori.
func soloRevisioni(t *testing.T, d *db.DB, id int64) string {
	t.Helper()
	var v []string
	for _, riga := range strings.Split(istantanea(t, d, id), "\n") {
		if !strings.HasPrefix(riga, "vendita ") && !strings.HasPrefix(riga, "audit ") {
			v = append(v, riga)
		}
	}
	return strings.Join(v, "\n")
}

func chiudiErr(v *Vendite, id int64, stato string, data, motivo *string) error {
	return v.Chiudi(ctx, id, stato, data, motivo, chi)
}

// inventario: VEN-16
// Le tre chiusure di una vendita emessa (return, refund, annul): lo stato chiuso, la data (anche scritta con l'ora, che il
// cast :date toglie) e il motivo ripulito dagli spazi ai bordi, aggiornato_il dell'ora della chiusura; il resto della
// vendita (documento, emissione, campi, note interne) com'era; revisioni, foto, sigilli e contatori identici; una riga
// sale.returned, sale.refunded o sale.annulled con il documento, la data e il motivo ripulito (D-151). La chiusura è definitiva: una seconda chiusura è
// ErrNonEmessa e non cambia niente. La data uguale a quella di vendita passa.
func TestChiudiVendita(t *testing.T) {
	for _, x := range []struct{ stato, azione, data, giorno string }{
		{StatoReso, "sale.returned", "2026-11-20", "2026-11-20"},
		{StatoRimborsata, "sale.refunded", "2026-09-05", "2026-09-05"},
		{StatoAnnullata, "sale.annulled", "2026-11-20T10:30:00Z", "2026-11-20"},
	} {
		t.Run(x.stato, func(t *testing.T) {
			p := provaConFoto(t)
			profiloProva(t, p.d, nil)
			id := emessaDiProva(t, p)
			prima, revisioni := colonne(t, p.d, id), soloRevisioni(t, p.d, id)
			if err := chiudiErr(p.v, id, x.stato, testo(x.data), testo("  Richiesta acquirente\n")); err != nil {
				t.Fatal(err)
			}
			dopo := colonne(t, p.d, id)
			atteso := maps.Clone(prima)
			atteso["stato"], atteso["data_chiusura"], atteso["motivo_chiusura"] = x.stato, x.giorno, "Richiesta acquirente"
			atteso["aggiornato_il"] = istanteChiusura
			if !maps.Equal(dopo, atteso) {
				t.Errorf("vendita chiusa:\n%v\nattesa\n%v", dopo, atteso)
			}
			if got := soloRevisioni(t, p.d, id); got != revisioni {
				t.Errorf("revisioni cambiate:\n%s\n%s", revisioni, got)
			}
			if got := righeAudit(t, p.d, x.azione, id); !slices.Equal(got, []string{`ok {"closed_on":"` + x.giorno + `","document":"V-2026-0001","reason":"Richiesta acquirente"}`}) {
				t.Errorf("audit %v", got)
			}
			if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.%' AND azione NOT IN ('sale.draft_created', 'sale.photo_added', 'sale.issued', ?)`, x.azione); n != 0 {
				t.Errorf("altre righe d'audit: %d", n)
			}
			s := scheda(t, p.v, id)
			if s.Stato != x.stato || !uguale(s.DataChiusura, x.giorno) || !uguale(s.MotivoChiusura, "Richiesta acquirente") {
				t.Errorf("scheda %q %v %v", s.Stato, s.DataChiusura, s.MotivoChiusura)
			}
			// Definitiva: una seconda chiusura (anche di un altro tipo) non trova un'emessa.
			fermo := istantanea(t, p.d, id)
			for _, altro := range StatiChiusi() {
				if err := chiudiErr(p.v, id, altro, testo("2026-11-21"), testo("Secondo tentativo")); !errors.Is(err, ErrNonEmessa) {
					t.Errorf("seconda chiusura %s: %v", altro, err)
				}
			}
			if got := istantanea(t, p.d, id); got != fermo {
				t.Errorf("la seconda chiusura ha cambiato qualcosa")
			}
		})
	}
}

// inventario: VEN-16
// I rifiuti della chiusura, nell'ordine di close_sale/6: una vendita che non c'è, con l'id 0 o nel cestino
// (ErrVenditaNonTrovata), una bozza o una vendita già chiusa (ErrNonEmessa, prima del modulo), poi close_changeset/2: lo
// stato che non è chiuso, la data mancante, vuota, di soli spazi, illeggibile o prima della data di vendita (anche
// dell'anno zero o negativa), il motivo mancante, vuoto, di soli spazi o oltre 2000 grafemi. Ogni volta niente cambia.
// 2000 grafemi passano anche se sono più di 2000 caratteri.
func TestChiudiRifiuti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := emessaDiProva(t, p)
	bozza := crea(t, p.v, minimo())
	chiusa := metti(t, p.d, vendita{anno: 2026, numero: 9, stato: StatoRimborsata})
	cestino := metti(t, p.d, vendita{anno: 2026, numero: 10, cestino: true})
	data, motivo := testo("2026-11-20"), testo("Reso del cliente")
	tutte := func() string {
		var b strings.Builder
		for _, x := range []int64{id, bozza, chiusa, cestino} {
			b.WriteString(istantanea(t, p.d, x))
		}
		return b.String()
	}
	for nome, x := range map[string]struct {
		id  int64
		err error
	}{
		"assente": {999, ErrVenditaNonTrovata}, "zero": {0, ErrVenditaNonTrovata}, "cestino": {cestino, ErrVenditaNonTrovata},
		"bozza": {bozza, ErrNonEmessa}, "chiusa": {chiusa, ErrNonEmessa},
	} {
		prima := tutte()
		if err := chiudiErr(p.v, x.id, StatoReso, data, motivo); !errors.Is(err, x.err) {
			t.Errorf("%s: %v", nome, err)
		}
		if got := tutte(); got != prima {
			t.Errorf("%s: è cambiato qualcosa", nome)
		}
	}
	// Lo stato si guarda prima del modulo (require_status/2 prima di close_changeset/2): una chiusa con dati non validi è
	// ErrNonEmessa, non un rifiuto del modulo.
	if err := chiudiErr(p.v, chiusa, "ignoto", nil, nil); !errors.Is(err, ErrNonEmessa) {
		t.Errorf("chiusa con dati non validi: %v", err)
	}
	lungo := strings.Repeat("e\u0301", motivoChiusuraMax) // «e» e l'accento che si combina: 2000 grafemi, 4000 caratteri
	for nome, x := range map[string]struct {
		stato        string
		data, motivo *string
		errori       map[string][]string
	}{
		"stato emessa":   {StatoEmessa, data, motivo, map[string][]string{"status": {MsgNonValido}}},
		"stato bozza":    {StatoBozza, data, motivo, map[string][]string{"status": {MsgNonValido}}},
		"stato ignoto":   {"return", data, motivo, map[string][]string{"status": {MsgNonValido}}},
		"data mancante":  {StatoReso, nil, motivo, map[string][]string{"closed_on": {MsgObbligatorio}}},
		"data vuota":     {StatoReso, testo(""), motivo, map[string][]string{"closed_on": {MsgObbligatorio}}},
		"data di spazi":  {StatoReso, testo(" \t "), motivo, map[string][]string{"closed_on": {MsgObbligatorio}}},
		"data storta":    {StatoReso, testo("2026-02-30"), motivo, map[string][]string{"closed_on": {MsgNonValido}}},
		"data con spazi": {StatoReso, testo(" 2026-11-20"), motivo, map[string][]string{"closed_on": {MsgNonValido}}},
		"data prima":     {StatoReso, testo("2026-09-04"), motivo, map[string][]string{"closed_on": {MsgPrimaDellaVendita}}},
		"anno zero":      {StatoReso, testo("0000-01-01"), motivo, map[string][]string{"closed_on": {MsgPrimaDellaVendita}}},
		"anno negativo":  {StatoReso, testo("-2027-01-01"), motivo, map[string][]string{"closed_on": {MsgPrimaDellaVendita}}},
		"motivo assente": {StatoReso, data, nil, map[string][]string{"closed_reason": {MsgObbligatorio}}},
		"motivo vuoto":   {StatoReso, data, testo(""), map[string][]string{"closed_reason": {MsgObbligatorio}}},
		"motivo spazi":   {StatoReso, data, testo(" \n "), map[string][]string{"closed_reason": {MsgObbligatorio}}},
		"motivo lungo":   {StatoReso, data, testo(lungo + "e"), map[string][]string{"closed_reason": {MsgTroppoLungo(motivoChiusuraMax)}}},
		"tutto": {StatoEmessa, testo("2026-09-01"), nil, map[string][]string{"status": {MsgNonValido},
			"closed_on": {MsgPrimaDellaVendita}, "closed_reason": {MsgObbligatorio}}},
	} {
		prima := istantanea(t, p.d, id)
		err := chiudiErr(p.v, id, x.stato, x.data, x.motivo)
		var r *ChiusuraRifiutata
		if !errors.As(err, &r) || !maps.EqualFunc(r.Errori, x.errori, slices.Equal) {
			t.Errorf("%s: %v %+v", nome, err, r)
		}
		if got := istantanea(t, p.d, id); got != prima {
			t.Errorf("%s: è cambiato qualcosa", nome)
		}
	}
	// 2000 grafemi (con gli spazi ai bordi, che si tolgono) passano.
	if err := chiudiErr(p.v, id, StatoAnnullata, data, testo(" "+lungo+" ")); err != nil {
		t.Fatalf("motivo di 2000 grafemi: %v", err)
	}
	if c := colonne(t, p.d, id); c["motivo_chiusura"] != lungo || c["stato"] != StatoAnnullata {
		t.Errorf("chiusa con %q, motivo di %d byte", c["stato"], len(c["motivo_chiusura"]))
	}
}

// inventario: VEN-16
// La guardia dell'UPDATE della chiusura: se fra la lettura e la scrittura la vendita non è più emessa o è finita nel
// cestino (qui scriviChiusura chiamata da sola, nella sua transazione), la riga non si prende ed è ErrNonEmessa; un'altra
// vendita emessa non si tocca.
func TestScriviChiusuraGuardia(t *testing.T) {
	_, d := prova(t)
	id := metti(t, d, vendita{anno: 2026, numero: 1})
	altra := metti(t, d, vendita{anno: 2026, numero: 2})
	for nome, cambio := range map[string]string{
		"chiusa":  `UPDATE vendite SET stato = 'returned', data_chiusura = '2026-11-20', motivo_chiusura = 'reso' WHERE id = ?`,
		"cestino": `UPDATE vendite SET cancellata_il = '` + istanteProva + `' WHERE id = ?`,
		"bozza":   `UPDATE vendite SET stato = 'draft', anno_documento = NULL, numero_documento = NULL, emessa_il = NULL WHERE id = ?`,
		"assente": `DELETE FROM vendite WHERE id = ?`,
	} {
		tx := txScrittura(t, d)
		if _, err := tx.Exec(cambio, id); err != nil {
			t.Fatal(err)
		}
		if err := scriviChiusura(ctx, tx, id, StatoRimborsata, "2026-11-21", "rimborso", istanteChiusura); !errors.Is(err, ErrNonEmessa) {
			t.Errorf("%s: %v", nome, err)
		}
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM vendite WHERE stato = 'refunded'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: rimborsate %d %v", nome, n, err)
		}
		_ = tx.Rollback()
	}
	tx := txScrittura(t, d)
	if err := scriviChiusura(ctx, tx, id, StatoRimborsata, "2026-11-21", "rimborso", istanteChiusura); err != nil {
		t.Fatal(err)
	}
	var stato, altroStato string
	if err := tx.QueryRow(`SELECT (SELECT stato FROM vendite WHERE id = ?), (SELECT stato FROM vendite WHERE id = ?)`, id, altra).Scan(&stato, &altroStato); err != nil {
		t.Fatal(err)
	}
	if stato != StatoRimborsata || altroStato != StatoEmessa {
		t.Errorf("stati %q %q", stato, altroStato)
	}
}

// inventario: VEN-16, VEN-32
// Una chiusura che fallisce (l'UPDATE della vendita o la riga d'audit) non lascia niente: la vendita resta emessa, nessuna
// riga d'audit. Tolto il guasto, la stessa chiusura riesce.
func TestChiusuraFallitaNonLasciaNiente(t *testing.T) {
	for nome, guasto := range map[string]string{
		"vendita": `CREATE TRIGGER guasto BEFORE UPDATE ON vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"audit":   `CREATE TRIGGER guasto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.returned' BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
	} {
		t.Run(nome, func(t *testing.T) {
			p := provaConFoto(t)
			profiloProva(t, p.d, nil)
			id := emessaDiProva(t, p)
			prima := istantanea(t, p.d, id)
			eseguiSQL(t, p.d, guasto)
			if err := chiudiErr(p.v, id, StatoReso, testo("2026-11-20"), testo("Reso")); err == nil || errors.Is(err, ErrNonEmessa) {
				t.Fatalf("chiusa con il guasto: %v", err)
			}
			if got := istantanea(t, p.d, id); got != prima {
				t.Errorf("è rimasto qualcosa:\n%s\n%s", prima, got)
			}
			eseguiSQL(t, p.d, `DROP TRIGGER guasto`)
			if err := chiudiErr(p.v, id, StatoReso, testo("2026-11-20"), testo("Reso")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// chiusaDiProva è una vendita emessa (con revisione e foto) poi chiusa con lo stato dato il 20/11/2026; l'orologio va
// avanti di un'ora.
func chiusaDiProva(t *testing.T, p provaFoto, stato string) int64 {
	t.Helper()
	id := emessaDiProva(t, p)
	if err := chiudiErr(p.v, id, stato, testo("2026-11-20"), testo("Motivo della chiusura")); err != nil {
		t.Fatal(err)
	}
	p.o.Sposta(time.Hour)
	return id
}

// inventario: VEN-17
// La riapertura di ognuno dei tre stati chiusi: la vendita torna emessa, senza data e motivo della chiusura, con
// aggiornato_il dell'ora della riapertura e il resto com'era; revisioni, foto e sigilli identici; sale.reopened con il solo
// motivo ripulito, e la riga della chiusura resta con la data e il motivo della chiusura (D-151). Riaperta, si può chiudere di nuovo.
func TestRiapriVendita(t *testing.T) {
	for _, x := range []struct{ stato, azione string }{
		{StatoReso, "sale.returned"}, {StatoRimborsata, "sale.refunded"}, {StatoAnnullata, "sale.annulled"},
	} {
		t.Run(x.stato, func(t *testing.T) {
			p := provaConFoto(t)
			profiloProva(t, p.d, nil)
			id := chiusaDiProva(t, p, x.stato)
			prima, revisioni := colonne(t, p.d, id), soloRevisioni(t, p.d, id)
			if err := p.v.Riapri(ctx, id, testo("\t Reso registrato per errore \n"), chi); err != nil {
				t.Fatal(err)
			}
			atteso := maps.Clone(prima)
			atteso["stato"], atteso["data_chiusura"], atteso["motivo_chiusura"] = StatoEmessa, "<nil>", "<nil>"
			atteso["aggiornato_il"] = "2026-11-20T11:00:00.000000Z"
			if got := colonne(t, p.d, id); !maps.Equal(got, atteso) {
				t.Errorf("vendita riaperta:\n%v\nattesa\n%v", got, atteso)
			}
			if got := soloRevisioni(t, p.d, id); got != revisioni {
				t.Errorf("revisioni cambiate")
			}
			if got := righeAudit(t, p.d, "sale.reopened", id); !slices.Equal(got, []string{`ok {"reason":"Reso registrato per errore"}`}) {
				t.Errorf("audit %v", got)
			}
			// D-151: la riga della chiusura conserva data e motivo che la riapertura ha tolto dalla vendita.
			if got := righeAudit(t, p.d, x.azione, id); !slices.Equal(got, []string{`ok {"closed_on":"2026-11-20","document":"V-2026-0001","reason":"Motivo della chiusura"}`}) {
				t.Errorf("la riga della chiusura: %v", got)
			}
			if err := chiudiErr(p.v, id, StatoReso, testo("2026-11-22"), testo("Reso vero")); err != nil {
				t.Errorf("chiusa di nuovo: %v", err)
			}
		})
	}
}

// inventario: VEN-17
// I rifiuti della riapertura: il motivo mancante, vuoto o di soli spazi è ErrMotivoRiapertura prima di guardare la vendita
// (anche una che non c'è); una vendita emessa, una bozza, una che non c'è o una chiusa nel cestino è ErrNonChiusa. Ogni
// volta niente cambia, nemmeno l'audit. Una seconda riapertura non trova più niente da riaprire. Riaprire una vendita lascia
// chiuse le altre.
func TestRiapriRifiuti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := chiusaDiProva(t, p, StatoAnnullata)
	altra := metti(t, p.d, vendita{anno: 2026, numero: 8, stato: StatoRimborsata})
	emessa := metti(t, p.d, vendita{anno: 2026, numero: 9})
	bozza := metti(t, p.d, vendita{})
	cestino := metti(t, p.d, vendita{anno: 2026, numero: 10, stato: StatoReso, cestino: true})
	tutte := func() string {
		var b strings.Builder
		for _, x := range []int64{id, altra, emessa, bozza, cestino} {
			b.WriteString(istantanea(t, p.d, x))
		}
		return b.String()
	}
	prima := tutte()
	for nome, motivo := range map[string]*string{"assente": nil, "vuoto": testo(""), "spazi": testo(" \r\n\t ")} {
		for _, x := range []int64{id, 999} {
			if err := p.v.Riapri(ctx, x, motivo, chi); !errors.Is(err, ErrMotivoRiapertura) {
				t.Errorf("%s %d: %v", nome, x, err)
			}
		}
	}
	for nome, x := range map[string]int64{"emessa": emessa, "bozza": bozza, "assente": 999, "zero": 0, "cestino": cestino} {
		if err := p.v.Riapri(ctx, x, testo("Motivo"), chi); !errors.Is(err, ErrNonChiusa) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	if got := tutte(); got != prima {
		t.Errorf("è cambiato qualcosa")
	}
	if err := p.v.Riapri(ctx, id, testo("Annullamento sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	if err := p.v.Riapri(ctx, id, testo("Di nuovo"), chi); !errors.Is(err, ErrNonChiusa) {
		t.Errorf("seconda riapertura: %v", err)
	}
	if c := colonne(t, p.d, altra); c["stato"] != StatoRimborsata || c["data_chiusura"] != "2026-11-01" {
		t.Errorf("l'altra vendita: %v", c)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.reopened'`); n != 1 {
		t.Errorf("righe sale.reopened %d", n)
	}
}

// inventario: VEN-17, VEN-32
// Una riapertura la cui riga d'audit non si scrive (a fail reopening audit rolls the status back) non lascia niente: la
// vendita resta chiusa con data e motivo. Lo stesso con l'UPDATE guasto.
func TestRiaperturaFallitaNonLasciaNiente(t *testing.T) {
	for nome, guasto := range map[string]string{
		"vendita": `CREATE TRIGGER guasto BEFORE UPDATE ON vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"audit":   `CREATE TRIGGER guasto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.reopened' BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
	} {
		t.Run(nome, func(t *testing.T) {
			p := provaConFoto(t)
			profiloProva(t, p.d, nil)
			id := chiusaDiProva(t, p, StatoReso)
			prima := istantanea(t, p.d, id)
			eseguiSQL(t, p.d, guasto)
			if err := p.v.Riapri(ctx, id, testo("Motivo valido"), chi); err == nil || errors.Is(err, ErrNonChiusa) {
				t.Fatalf("riaperta con il guasto: %v", err)
			}
			if got := istantanea(t, p.d, id); got != prima {
				t.Errorf("è rimasto qualcosa:\n%s\n%s", prima, got)
			}
			eseguiSQL(t, p.d, `DROP TRIGGER guasto`)
			if err := p.v.Riapri(ctx, id, testo("Motivo valido"), chi); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// inventario: VEN-17
// Riaperture insieme: otto riaperture della stessa vendita chiusa che partono insieme; ne riesce una sola, le altre sono
// ErrNonChiusa (la guardia dell'UPDATE è l'unica autorità), una sola riga sale.reopened. Lo stesso per otto chiusure della
// stessa vendita emessa, di tipi diversi: una sola riesce, una sola riga di chiusura. Da far girare anche con -race.
func TestRiapertureConcorrenti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := chiusaDiProva(t, p, StatoRimborsata)
	const quante = 8
	insieme := func(f func(i int) error) []error {
		via := make(chan struct{})
		var wg sync.WaitGroup
		errs := make([]error, quante)
		for i := range quante {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-via
				errs[i] = f(i)
			}()
		}
		close(via)
		wg.Wait()
		return errs
	}
	riuscite := func(errs []error, atteso error) int {
		n := 0
		for i, err := range errs {
			switch {
			case err == nil:
				n++
			case !errors.Is(err, atteso):
				t.Errorf("%d: %v", i, err)
			}
		}
		return n
	}
	errs := insieme(func(i int) error {
		return p.v.Riapri(context.Background(), id, testo("Riapertura "+string(rune('A'+i))), chi)
	})
	if n := riuscite(errs, ErrNonChiusa); n != 1 {
		t.Errorf("riaperture riuscite %d", n)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.reopened'`); n != 1 {
		t.Errorf("righe sale.reopened %d", n)
	}
	if c := colonne(t, p.d, id); c["stato"] != StatoEmessa {
		t.Errorf("stato %q", c["stato"])
	}
	errs = insieme(func(i int) error {
		return p.v.Chiudi(context.Background(), id, StatiChiusi()[i%3], testo("2026-11-21"), testo("Chiusura"), chi)
	})
	if n := riuscite(errs, ErrNonEmessa); n != 1 {
		t.Errorf("chiusure riuscite %d", n)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione IN ('sale.returned', 'sale.refunded', 'sale.annulled')`); n != 2 {
		t.Errorf("righe di chiusura %d (attese 2: quella di prima e una nuova)", n)
	}
}

// inventario: VEN-16, VEN-17
// Gli stati chiusi sono i tre di @closed_statuses, nell'ordine dello schema, ognuno con la sua azione d'audit.
func TestStatiChiusi(t *testing.T) {
	if got := StatiChiusi(); !slices.Equal(got, []string{"returned", "refunded", "annulled"}) {
		t.Errorf("stati chiusi %v", got)
	}
	if !maps.Equal(azioneChiusura, map[string]string{"returned": "sale.returned", "refunded": "sale.refunded", "annulled": "sale.annulled"}) {
		t.Errorf("azioni %v", azioneChiusura)
	}
}
