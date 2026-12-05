package vendite

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// La versione aggiornata /w/<token>/current e l'effetto pubblico della revoca (slice 162, VEN-22, VEN-26; D-160), come
// OnlineSales.get_public_revision/2 con current_public_revision/2 e PublicSaleController.document/3 con :current dello
// standalone a go-baseline. Tutti i dati e i token sono inventati.

// apriDopo sposta l'orologio oltre la finestra della D-160 e apre la pagina (corrente: la versione aggiornata) del token
// dall'indirizzo ip: ogni apertura riuscita scrive la sua riga, così le righe attese si contano passo per passo.
func apriDopo(p provaFoto, corrente bool, e Emissione, ip string) (PaginaGaranzia, error) {
	p.o.Sposta(FinestraRigaGaranzia)
	if corrente {
		return p.v.VersioneCorrente(ctx, e.Token, pubblico(ip))
	}
	return p.v.PaginaGaranzia(ctx, e.Token, pubblico(ip))
}

// inventario: VEN-22
// La versione aggiornata di una vendita corretta due volte: da ogni QR (revisione 1, 2 e 3) è la proiezione della
// revisione 3, la sigillata più alta, uguale alla sua pagina: non sostituita, con la corrente aperta. Le pagine originali
// delle revisioni 1 e 2 sono «sostituite» con la corrente aperta (il link «Consulta la versione corrente»), la 3 no. La
// riga d'audit di /current è quella della pagina del token (sale.public_viewed sulla revisione del token, con il suo
// numero), come lo standalone, e condivide con la pagina la finestra della D-160 (stessa revisione, stesso indirizzo).
func TestVersioneCorrente(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	emetti(t, p.v, crea(t, p.v, minimo("item_description", "Altra vendita inventata"))) // id delle revisioni ≠ numeri
	id, e1, e2 := corretta(t, p)
	e3 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "item_description", "Anello ricorretto"))
	attesa, err := p.v.PaginaGaranzia(ctx, e3.Token, pubblico("192.0.2.42"))
	if err != nil {
		t.Fatal(err)
	}
	if attesa.NumeroRevisione != 3 || attesa.Descrizione != "Anello ricorretto" || attesa.Sostituita || !attesa.CorrenteAperta {
		t.Fatalf("revisione 3: %+v", attesa)
	}
	attese := []string{vista(e3.Revisione, 3, "192.0.2.42")}
	for _, c := range []struct {
		e Emissione
		n int
	}{{e1, 1}, {e2, 2}, {e3, 3}} {
		g, err := p.v.VersioneCorrente(ctx, c.e.Token, pubblico("192.0.2.41"))
		if err != nil {
			t.Fatalf("corrente dalla revisione %d: %v", c.n, err)
		}
		if !reflect.DeepEqual(g, attesa) {
			t.Errorf("corrente dalla revisione %d:\n%+v\nattesa\n%+v", c.n, g, attesa)
		}
		attese = append(attese, vista(c.e.Revisione, c.n, "192.0.2.41"))
		o, err := p.v.PaginaGaranzia(ctx, c.e.Token, pubblico("192.0.2.40"))
		if err != nil {
			t.Fatal(err)
		}
		if o.NumeroRevisione != int64(c.n) || o.Sostituita != (c.n < 3) || !o.CorrenteAperta {
			t.Errorf("pagina della revisione %d: %+v", c.n, o)
		}
		attese = append(attese, vista(c.e.Revisione, c.n, "192.0.2.40"))
		// Dentro la finestra la versione aggiornata dallo stesso indirizzo della pagina non scrive (D-160).
		if _, err := p.v.VersioneCorrente(ctx, c.e.Token, pubblico("192.0.2.40")); err != nil {
			t.Fatal(err)
		}
	}
	if got := righeGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token, e3.Token)
}

// inventario: VEN-22, VEN-26
// L'effetto pubblico della revoca (VEN-26), visibile subito. Revocata la revisione corrente: la versione aggiornata di
// ogni QR della vendita è il rifiuto, la pagina originale del QR vecchio resta («sostituita», senza la corrente aperta),
// e il QR della revisione revocata è il rifiuto su pagina e corrente. Il rifiuto della sola corrente, con il token buono,
// scrive la riga della pagina vista (come lo standalone: get_public_revision/2 scrive sale.public_viewed prima che
// document/3 scelga), il token revocato quella del rifiuto. Una correzione riapre le /current dei QR non revocati, sulla
// revisione nuova; revocare una revisione vecchia chiude solo il suo QR (pagina e corrente), non quelli delle altre.
func TestVersioneCorrenteRevoca(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p)
	if err := p.v.Revoca(ctx, id, e2.Revisione, ptr("Revisione sbagliata"), chi); err != nil {
		t.Fatal(err)
	}
	var attese []string
	nonDisponibile := func(nome string, corrente bool, e Emissione, riga string) {
		t.Helper()
		g, err := apriDopo(p, corrente, e, "198.51.100.20")
		if !errors.Is(err, ErrGaranziaNonDisponibile) || !reflect.DeepEqual(g, PaginaGaranzia{}) {
			t.Errorf("%s: %v %+v", nome, err, g)
		}
		attese = append(attese, riga)
	}
	pagina := func(nome string, corrente bool, e Emissione, n int, numero int64, sostituita, aperta bool) {
		t.Helper()
		g, err := apriDopo(p, corrente, e, "198.51.100.20")
		if err != nil || g.NumeroRevisione != numero || g.Sostituita != sostituita || g.CorrenteAperta != aperta {
			t.Errorf("%s: %v %+v", nome, err, g)
		}
		attese = append(attese, vista(e.Revisione, n, "198.51.100.20"))
	}
	pagina("QR vecchio, corrente revocata", false, e1, 1, 1, true, false)
	nonDisponibile("corrente dal QR vecchio, corrente revocata", true, e1, vista(e1.Revisione, 1, "198.51.100.20"))
	nonDisponibile("QR revocato", false, e2, negata("198.51.100.20"))
	nonDisponibile("corrente dal QR revocato", true, e2, negata("198.51.100.20"))

	e3 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "item_description", "Anello ricorretto"))
	pagina("QR vecchio dopo la correzione", false, e1, 1, 1, true, true)
	pagina("corrente dal QR vecchio dopo la correzione", true, e1, 1, 3, false, true)
	nonDisponibile("corrente dal QR revocato dopo la correzione", true, e2, negata("198.51.100.20"))
	pagina("corrente dal QR nuovo", true, e3, 3, 3, false, true)

	if err := p.v.Revoca(ctx, id, e1.Revisione, ptr("QR smarrito"), chi); err != nil {
		t.Fatal(err)
	}
	nonDisponibile("QR vecchio revocato", false, e1, negata("198.51.100.20"))
	nonDisponibile("corrente dal QR vecchio revocato", true, e1, negata("198.51.100.20"))
	pagina("QR nuovo dopo la revoca del vecchio", false, e3, 3, 3, false, true)
	pagina("corrente dal QR nuovo dopo la revoca del vecchio", true, e3, 3, 3, false, true)
	if got := righeGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
}

// inventario: VEN-22
// La corrente scaduta (una correzione con meno mesi di garanzia scade prima della revisione vecchia): la pagina vecchia
// resta, «sostituita» senza la corrente aperta, e la versione aggiornata è il rifiuto; un microsecondo prima della
// scadenza della corrente vale ancora. Il cestino chiude anche la versione aggiornata (D-138, con la riga del rifiuto),
// il ripristino la riapre. La corrente ha lo stato di adesso della vendita: rossa da chiusa, verde da riaperta.
func TestVersioneCorrenteScadutaCestinoChiusura(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := crea(t, p.v, minimo("sale_on", "2026-09-05"))
	e1 := emetti(t, p.v, id)                                                             // scade il 2030-09-05
	e2 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "warranty_months", "12")) // garanzia al 2027-09-05, scade il 2029-09-05
	p.o.Imposta(time.Date(2029, 9, 5, 23, 59, 59, 999998000, time.UTC))
	if g, err := p.v.VersioneCorrente(ctx, e1.Token, pubblico("192.0.2.50")); err != nil || g.NumeroRevisione != 2 ||
		g.StatoGaranzia != GaranziaTerminata {
		t.Errorf("un microsecondo prima della scadenza della corrente: %v %+v", err, g)
	}
	p.o.Imposta(time.Date(2029, 9, 5, 23, 59, 59, 999999000, time.UTC))
	if g, err := p.v.PaginaGaranzia(ctx, e1.Token, pubblico("192.0.2.51")); err != nil || !g.Sostituita || g.CorrenteAperta {
		t.Errorf("pagina vecchia con la corrente scaduta: %v %+v", err, g)
	}
	for _, e := range []Emissione{e1, e2} {
		if _, err := p.v.VersioneCorrente(ctx, e.Token, pubblico("192.0.2.52")); !errors.Is(err, ErrGaranziaNonDisponibile) {
			t.Errorf("corrente scaduta: %v", err)
		}
	}
	p.o.Imposta(time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC))
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, id)
	if _, err := p.v.VersioneCorrente(ctx, e1.Token, pubblico("192.0.2.53")); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Errorf("nel cestino: %v", err)
	}
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, id)
	if g, err := p.v.VersioneCorrente(ctx, e1.Token, pubblico("192.0.2.53")); err != nil || g.NumeroRevisione != 2 {
		t.Errorf("ripristinata: %v %+v", err, g)
	}
	if err := p.v.Chiudi(ctx, id, StatoReso, ptr("2026-11-20"), ptr("Motivo inventato"), chi); err != nil {
		t.Fatal(err)
	}
	if g, err := p.v.VersioneCorrente(ctx, e1.Token, pubblico("192.0.2.54")); err != nil || g.StatoGaranzia != GaranziaNonAttiva ||
		g.StatoVendita != StatoReso || valoreDi(g.DataChiusura) != "2026-11-20" {
		t.Errorf("chiusa: %v %+v", err, g)
	}
	if err := p.v.Riapri(ctx, id, ptr("Riapertura inventata"), chi); err != nil {
		t.Fatal(err)
	}
	if g, err := p.v.VersioneCorrente(ctx, e1.Token, pubblico("192.0.2.54")); err != nil || g.StatoGaranzia != GaranziaValida {
		t.Errorf("riaperta: %v %+v", err, g)
	}
	// Le righe: le viste dei token buoni (anche con la sola corrente scaduta), il rifiuto del token scaduto e del cestino.
	attese := []string{vista(e1.Revisione, 1, "192.0.2.50"), vista(e1.Revisione, 1, "192.0.2.51"),
		vista(e1.Revisione, 1, "192.0.2.52"), negata("192.0.2.52"), negata("192.0.2.53"), vista(e1.Revisione, 1, "192.0.2.53"),
		vista(e1.Revisione, 1, "192.0.2.54")}
	if got := righeGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
}

// inventario: VEN-22
// La versione aggiornata non esce mai senza la sua riga: con la riga d'audit che non si scrive dà l'errore del database
// (non ErrGaranziaNonDisponibile), nessuna pagina, e il token mai nell'errore.
func TestVersioneCorrenteSenzaRigaNonEsce(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	_, e1, e2 := corretta(t, p)
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, tk := range []string{e1.Token, e2.Token, strings.Repeat("D", 43)} {
		g, err := p.v.VersioneCorrente(ctx, tk, pubblico("192.0.2.60"))
		if err == nil || errors.Is(err, ErrGaranziaNonDisponibile) || !reflect.DeepEqual(g, PaginaGaranzia{}) {
			t.Errorf("%v %+v", err, g)
		}
		if err != nil && (strings.Contains(err.Error(), e1.Token) || strings.Contains(err.Error(), e2.Token)) {
			t.Error("il token nell'errore")
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if got := righeGaranzia(t, p); len(got) != 0 {
		t.Errorf("righe scritte col guasto: %q", got)
	}
}

// inventario: VEN-22
// Pagina e versione aggiornata dello stesso QR aperte insieme dallo stesso indirizzo: tutte rispondono, e la riga della
// D-160 è una sola (la finestra è della revisione del token). Da far girare anche con -race.
func TestVersioneCorrenteRigheConcorrenti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	_, e1, _ := corretta(t, p)
	var wg sync.WaitGroup
	errori := make(chan error, 30)
	for i := range 30 {
		wg.Go(func() {
			var g PaginaGaranzia
			var err error
			if i%2 == 0 {
				g, err = p.v.VersioneCorrente(ctx, e1.Token, pubblico("192.0.2.70"))
				if err == nil && g.NumeroRevisione != 2 {
					err = errors.New("corrente sbagliata")
				}
			} else {
				g, err = p.v.PaginaGaranzia(ctx, e1.Token, pubblico("192.0.2.70"))
				if err == nil && g.NumeroRevisione != 1 {
					err = errors.New("pagina sbagliata")
				}
			}
			errori <- err
		})
	}
	wg.Wait()
	close(errori)
	for err := range errori {
		if err != nil {
			t.Error(err)
		}
	}
	if got, want := righeGaranzia(t, p), []string{vista(e1.Revisione, 1, "192.0.2.70")}; !slices.Equal(got, want) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, want)
	}
}

// inventario: VEN-22
// La corrente è la revisione **sigillata** più alta **della vendita**: con l'ultima revisione senza sigillo (tolto via SQL,
// come una revisione rimasta a metà) la corrente è la precedente sigillata, la pagina del QR vecchio è «sostituita» con la
// corrente aperta (il link la segue) e quella della revisione 2 non è sostituita. Un'altra vendita con più revisioni non
// cambia niente: il massimo è della vendita del token.
func TestVersioneCorrenteSoloSigillataDellaVendita(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	altra := crea(t, p.v, minimo("sale_on", "2026-09-04", "item_description", "Altra vendita inventata"))
	emetti(t, p.v, altra)
	for _, d := range []string{"Altra corretta", "Altra ricorretta", "Altra terza correzione"} {
		correggi(t, p.v, altra, minimo("sale_on", "2026-09-04", "item_description", d))
	}
	id, e1, e2 := corretta(t, p)
	e3 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "item_description", "Anello senza sigillo"))
	eseguiSQL(t, p.d, `DROP TRIGGER sigilli_revisioni_vendite_immutabili_cancellazione`)
	eseguiSQL(t, p.d, `DELETE FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ?`, e3.Revisione)
	for _, e := range []Emissione{e1, e2} {
		g, err := p.v.VersioneCorrente(ctx, e.Token, pubblico("192.0.2.80"))
		if err != nil || g.NumeroRevisione != 2 || g.Descrizione != "Anello corretto" || g.Sostituita || !g.CorrenteAperta {
			t.Errorf("corrente: %v %+v", err, g)
		}
	}
	if g, err := p.v.PaginaGaranzia(ctx, e1.Token, pubblico("192.0.2.81")); err != nil || !g.Sostituita || !g.CorrenteAperta {
		t.Errorf("pagina della revisione 1: %v %+v", err, g)
	}
	if g, err := p.v.PaginaGaranzia(ctx, e2.Token, pubblico("192.0.2.81")); err != nil || g.Sostituita || !g.CorrenteAperta {
		t.Errorf("pagina della revisione 2: %v %+v", err, g)
	}
	if _, err := p.v.VersioneCorrente(ctx, e3.Token, pubblico("192.0.2.82")); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Errorf("token della revisione senza sigillo: %v", err)
	}
}

// correnteRotta è un interrogatore che dà un errore del database (una tabella che non c'è) alla sola queryCorrente.
type correnteRotta struct{ d *sql.DB }

func (c correnteRotta) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return c.d.QueryContext(ctx, q, args...)
}

func (c correnteRotta) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	if q == queryCorrente {
		return c.d.QueryRowContext(ctx, `SELECT * FROM tabella_che_non_c_e`)
	}
	return c.d.QueryRowContext(ctx, q, args...)
}

// inventario: VEN-22
// Un errore del database nella lettura della corrente (non «non trovata») è un guasto: niente pagina, nemmeno senza il
// link, e non ErrGaranziaNonDisponibile.
func TestLeggiGaranziaCorrenteGuasta(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	_, e1, _ := corretta(t, p)
	adesso := p.o.Adesso().UTC().Format(db.FormatoIstante)
	if _, cor, _, err := leggiGaranzia(ctx, p.d.Lettura, ImprontaToken(e1.Token), adesso, "2026-11-21"); err != nil || cor == nil {
		t.Fatalf("senza guasto: %v %v", err, cor)
	}
	g, cor, rev, err := leggiGaranzia(ctx, correnteRotta{p.d.Lettura}, ImprontaToken(e1.Token), adesso, "2026-11-21")
	if err == nil || errors.Is(err, ErrGaranziaNonDisponibile) || cor != nil || rev != 0 || !reflect.DeepEqual(g, PaginaGaranzia{}) {
		t.Errorf("corrente guasta: %v %v %d %+v", err, cor, rev, g)
	}
}
