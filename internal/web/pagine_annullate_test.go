package web

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// Le pagine chieste da un browser che poi cambia pagina (slice 257, D-253; voce 62 di docs/domande-aperte.md): la regola
// delle foto (slice 245, foto_annullata_test.go) per le pagine. Che valga per tutte lo dice la guardia sul codice
// (letture_annullate_statico_test.go); qui se ne provano alcune diverse fra loro, e quello che deve restare ERROR. Dati
// inventati.

// colpo è quello che succede a una richiesta appena arriva al metodo dato delle buste: il contesto finisce con fine (nil:
// non finisce) e il metodo dà err (nil: risponde quello vero, che trova il contesto com'è).
type colpo struct {
	metodo    string
	fine, err error
}

// bersaglio tiene il colpo della prossima richiesta e il suo contesto.
type bersaglio struct {
	mu     sync.Mutex
	attivo *colpo
	ctx    *contestoGuidato
	preso  int
}

func (b *bersaglio) tocca(metodo string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.attivo == nil || b.attivo.metodo != metodo {
		return nil
	}
	b.preso++
	if b.attivo.fine != nil {
		b.ctx.finisci(b.attivo.fine)
	}
	return b.attivo.err
}

// bustePagine sono le buste vere con il bersaglio davanti ai metodi delle pagine provate.
type bustePagine struct {
	*buste.Buste
	b *bersaglio
}

func (b bustePagine) LeggiAspetto(ctx context.Context) (buste.Aspetto, error) {
	if err := b.b.tocca("LeggiAspetto"); err != nil {
		return buste.Aspetto{}, err
	}
	return b.Buste.LeggiAspetto(ctx)
}

func (b bustePagine) ApriScheda(ctx context.Context, id string, c audit.Contesto) (buste.Scheda, error) {
	err := b.b.tocca("ApriScheda")
	if err == nil {
		err = ctx.Err() // la busta è già letta: non si scrive la riga dell'apertura
	}
	if err != nil {
		return buste.Scheda{}, fmt.Errorf("%w: %w", buste.ErrAperturaNonRiuscita, err)
	}
	return b.Buste.ApriScheda(ctx, id, c)
}

func (b bustePagine) ElencoFoto(ctx context.Context, busta int64) ([]buste.Foto, error) {
	if err := b.b.tocca("ElencoFoto"); err != nil {
		return nil, err
	}
	return b.Buste.ElencoFoto(ctx, busta)
}

func (b bustePagine) RegistraLista(ctx context.Context, chiavi []string, c audit.Contesto) error {
	if err := b.b.tocca("RegistraLista"); err != nil {
		return err
	}
	return b.Buste.RegistraLista(ctx, chiavi, c)
}

func (b bustePagine) Lista(ctx context.Context, f buste.Filtri) (buste.Lista, error) {
	if err := b.b.tocca("Lista"); err != nil {
		return buste.Lista{}, err
	}
	return b.Buste.Lista(ctx, f)
}

func (b bustePagine) PaginaCliente(ctx context.Context, token string) (buste.PaginaCliente, error) {
	if err := b.b.tocca("PaginaCliente"); err != nil {
		return buste.PaginaCliente{}, err
	}
	return b.Buste.PaginaCliente(ctx, token)
}

func (b bustePagine) SchedaPDF(ctx context.Context, id string, c audit.Contesto, fai func(buste.DatiSchedaPDF) ([]byte, error)) ([]byte, buste.DatiSchedaPDF, error) {
	if err := b.b.tocca("SchedaPDF"); err != nil {
		return nil, buste.DatiSchedaPDF{}, err
	}
	return b.Buste.SchedaPDF(ctx, id, c, func(d buste.DatiSchedaPDF) ([]byte, error) {
		pdf, err := fai(d)
		if e := b.b.tocca("riga della scheda PDF"); e != nil { // a PDF fatto, prima della riga d'audit
			return nil, e
		}
		return pdf, err
	})
}

func (b bustePagine) GeneraEtichette(ctx context.Context, f buste.FoglioEtichette, c audit.Contesto, fai func(buste.FoglioEtichette) ([]byte, error)) ([]byte, error) {
	if err := b.b.tocca("GeneraEtichette"); err != nil {
		return nil, fmt.Errorf("%w: %w", buste.ErrPDFNonFatto, err) // come quello vero
	}
	return b.Buste.GeneraEtichette(ctx, f, c, fai)
}

func (b bustePagine) ControllaConferma(ctx context.Context, tok string) (buste.EsitoConferma, error) {
	if err := b.b.tocca("ControllaConferma"); err != nil {
		return buste.EsitoConferma{}, err
	}
	return b.Buste.ControllaConferma(ctx, tok)
}

func (b bustePagine) ConfermaEmail(ctx context.Context, tok string, c audit.Contesto) (buste.EsitoConferma, error) {
	if err := b.b.tocca("ConfermaEmail"); err != nil {
		return buste.EsitoConferma{}, err
	}
	return b.Buste.ConfermaEmail(ctx, tok, c)
}

func (b bustePagine) PulisciLottiVuoti(ctx context.Context) (int64, error) {
	if err := b.b.tocca("PulisciLottiVuoti"); err != nil {
		return 0, err
	}
	return b.Buste.PulisciLottiVuoti(ctx)
}

func (b bustePagine) CercaPerQR(ctx context.Context, codice string, ancheNessuna bool, c audit.Contesto) ([]buste.RigaQR, error) {
	if err := b.b.tocca("CercaPerQR"); err != nil {
		return nil, err
	}
	return b.Buste.CercaPerQR(ctx, codice, ancheNessuna, c)
}

func (b bustePagine) CambiaFissata(ctx context.Context, id int64, c audit.Contesto) (bool, error) {
	if err := b.b.tocca("CambiaFissata"); err != nil {
		return false, err
	}
	return b.Buste.CambiaFissata(ctx, id, c)
}

// provePagine sono le due facce su un database vero, con un browser per faccia (il titolare è già dentro).
type provePagine struct {
	c                 provaCliente
	busta             buste.Creata
	b                 *bersaglio
	reg               *registroSicuro
	interna, pubblica *browser
}

// nuoveProvePagine fa le due facce; cambia ritocca le dipendenze prima.
func nuoveProvePagine(t *testing.T, cambia ...func(*provePagine, *Dipendenze)) *provePagine {
	t.Helper()
	c := paginaClienteProva(t)
	inserisciConti(t, c.d, contiBase)
	p := &provePagine{c: c, busta: c.busta(t, nil), b: &bersaglio{}, reg: &registroSicuro{}}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(p.reg, &slog.HandlerOptions{Level: slog.LevelDebug})), accounts.NuoviUtenti(c.d, c.o))
	dd.Orologio, dd.Limiti = c.o, ratelimit.Nuovo(c.o)
	dd.Buste = bustePagine{c.b, p.b}
	for _, f := range cambia {
		f(p, &dd)
	}
	hp, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	// Ogni richiesta ha il contesto del bersaglio al posto del suo: così finisce quando e come dice la prova.
	guida := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p.b.mu.Lock()
			ctx := p.b.ctx
			p.b.mu.Unlock()
			if ctx != nil {
				r = r.WithContext(ctx)
			}
			h.ServeHTTP(w, r)
		})
	}
	p.interna, p.pubblica = titolareDentro(t, guida(mustInterna(t, dd))), nuovoBrowser(t, guida(hp))
	return p
}

// chiedi manda la richiesta con il colpo c e dà la risposta e le righe di registro che ha lasciato, senza ora e id. Il
// metodo del colpo dev'essere stato chiamato.
func (p *provePagine) chiedi(t *testing.T, b *browser, metodo, percorso string, form url.Values, c colpo) (risposta, string) {
	t.Helper()
	if metodo == http.MethodPost {
		form = cloneValues(form)
		form.Set("_csrf_token", b.token)
	}
	return p.colpisci(t, metodo+" "+percorso, c, func() risposta { return b.vai(metodo, percorso, form, nil) })
}

// colpisci è chiedi per una richiesta qualunque, fatta da manda.
func (p *provePagine) colpisci(t *testing.T, cosa string, c colpo, manda func() risposta) (risposta, string) {
	t.Helper()
	p.b.mu.Lock()
	p.b.attivo, p.b.ctx, p.b.preso = &c, nuovoContestoGuidato(), 0
	p.b.mu.Unlock()
	defer func() {
		p.b.mu.Lock()
		p.b.attivo, p.b.ctx = nil, nil
		p.b.mu.Unlock()
	}()
	prima := len(p.reg.String())
	x := manda()
	if p.b.preso != 1 {
		t.Fatalf("%s: %s chiamato %d volte", cosa, c.metodo, p.b.preso)
	}
	return x, senzaIdRichiesta(p.reg.String()[prima:])
}

// percorsoRiservato è un percorso che si riconosce, dentro gli errori delle prove: nel registro non deve arrivare.
const percorsoRiservato = "/cartella/riservata/cliente.db"

// guastoConPercorso è un guasto del disco avvolto, con il percorso nel PathError e nel testo.
func guastoConPercorso() error {
	return fmt.Errorf("lettura di %s: %w", percorsoRiservato, &fs.PathError{Op: "open", Path: percorsoRiservato, Err: syscall.EACCES})
}

// fineDellaRichiesta sono i cinque modi di non riuscire di una lettura; annullata è vero solo per quello che non è un guasto.
var fineDellaRichiesta = []struct {
	nome      string
	fine, err error
	annullata bool
}{
	{"annullata", context.Canceled, nil, true},
	{"scadenza passata", context.DeadlineExceeded, nil, false},
	{"annullata con un altro guasto", context.Canceled, guastoConPercorso(), false},
	{"annullamento non della richiesta", nil, context.Canceled, false},
	{"guasto", nil, guastoConPercorso(), false},
}

// controllaRegistro: niente percorsi né testi di errori; per una richiesta annullata nessuna riga ERROR e quella di debug,
// altrimenti una riga ERROR con il messaggio di sempre e, per il guasto del disco, il suo numero.
func controllaRegistro(t *testing.T, cosa, reg, messaggio string, annullata, disco bool) {
	t.Helper()
	for _, mai := range []string{"riservat", "permission denied", "context canceled", "deadline exceeded"} {
		if strings.Contains(reg, mai) {
			t.Errorf("%s: nel registro c'è %q:\n%s", cosa, mai, reg)
		}
	}
	if annullata {
		if strings.Contains(reg, "level=ERROR") || !rigaAnnullata.MatchString(reg) {
			t.Errorf("%s: attesa solo la riga di debug:\n%s", cosa, reg)
		}
		return
	}
	if strings.Count(reg, "level=ERROR") != 1 || strings.Count(reg, `level=ERROR msg="`+messaggio+`" tipo=`) != 1 {
		t.Errorf("%s: attesa una riga ERROR «%s»:\n%s", cosa, messaggio, reg)
	}
	if disco != strings.Contains(reg, " errno=13 errno_nome=EACCES\n") {
		t.Errorf("%s: il numero dell'errore di sistema:\n%s", cosa, reg)
	}
}

// inventario: ADM-07, RIP-S-15, RIP-S-01, CLI-01, RIP-S-42
// Guscio, scheda (con l'apertura che si registra e a scheda aperta), lista (con la sua riga e senza), pagina del cliente e
// PDF (prima e dopo il PDF): la risposta è sempre quella di un guasto, la stessa di prima della 257; la riga ERROR manca
// solo se il browser ha annullato la richiesta e l'errore viene da lì.
func TestPagineRichiestaAnnullata(t *testing.T) {
	p := nuoveProvePagine(t)
	scheda := "/repairs/" + itoa(p.busta.ID)
	const errore = "Internal Server Error"
	for _, x := range []struct {
		nome, percorso, metodo, messaggio string
		b                                 *browser
		codice                            int
		corpo, location                   string
	}{
		{"guscio", "/settings/anagrafiche", "LeggiAspetto", "colori della barra non letti", p.interna, 500, errore, ""},
		{"scheda, apertura", scheda, "ApriScheda", "apertura della busta non registrata", p.interna, 302, `<html><body>You are being <a href="/">redirected</a>.</body></html>`, "/"},
		{"scheda, foto", scheda, "ElencoFoto", "foto della busta non lette", p.interna, 500, errore, ""},
		{"lista, riga", "/", "RegistraLista", "lettura della lista non registrata", p.interna, 500, errore, ""},
		{"lista", "/", "Lista", "lista delle buste non letta", p.interna, 500, errore, ""},
		{"pagina del cliente", "/r/" + p.busta.Token, "PaginaCliente", "pagina del cliente non letta", p.pubblica, 500, errore, ""},
		{"PDF", scheda + "/scheda.pdf", "SchedaPDF", "scheda non letta", p.interna, 500, errore, ""},
		{"PDF, riga", scheda + "/scheda.pdf", "riga della scheda PDF", "scheda non fatta", p.interna, 503, msgPDFNonDisponibile, ""},
	} {
		var prima http.Header
		for _, c := range fineDellaRichiesta {
			cosa := x.nome + ", " + c.nome
			r, reg := p.chiedi(t, x.b, "GET", x.percorso, nil, colpo{x.metodo, c.fine, c.err})
			if r.codice != x.codice || r.corpo != x.corpo || r.location != x.location {
				t.Errorf("%s: %d, a %q, %q", cosa, r.codice, r.location, r.corpo)
			}
			// La scheda che non si apre torna alla lista con l'avviso nel cookie, che è cifrato: cambia ogni volta.
			r.h.Del("Date")
			r.h.Del("X-Request-Id")
			if r.h.Get("Set-Cookie") != "" {
				r.h.Set("Set-Cookie", "c'è")
			}
			if prima == nil {
				prima = r.h
			} else if fmt.Sprint(prima) != fmt.Sprint(r.h) {
				t.Errorf("%s: intestazioni\n%v\ninvece di\n%v", cosa, r.h, prima)
			}
			controllaRegistro(t, cosa, reg, x.messaggio, c.annullata, c.err != nil && c.err != context.Canceled)
		}
	}
	for _, percorso := range []string{"/", scheda, scheda + "/scheda.pdf"} { // e dopo tutto si leggono ancora
		if r := p.interna.vai("GET", percorso, nil, nil); r.codice != http.StatusOK {
			t.Errorf("%s dà %d", percorso, r.codice)
		}
	}
}

// inventario: RIP-H-22
// La scansione di un QR (POST /cerca-qr) scrive solo la sua riga del registro, repair.qr_lookup, come le letture con
// apertura: la risposta è un 500 come prima della 257 e la riga ERROR manca solo se il browser ha annullato la richiesta
// e l'errore viene da lì, dalla lettura o dalla riga. Dopo la ricerca il guscio legge ancora: se la richiesta è finita la
// risposta è l'errore senza pagina, con la riga del guscio; altrimenti è la pagina con «Ricerca non riuscita.».
func TestCercaQRRichiestaAnnullata(t *testing.T) {
	p := nuoveProvePagine(t)
	const messaggio, codice = "ricerca per QR non riuscita", "QR-RISERVATO"
	form := url.Values{"cerca": {codice}, "via": {"qr"}}
	p.interna.vai("GET", "/", nil, nil)
	riga := fmt.Errorf("buste: repair.qr_lookup non scritta: %w", context.Canceled)
	casi := append(slices.Clone(fineDellaRichiesta), struct {
		nome      string
		fine, err error
		annullata bool
	}{"annullata sulla riga", context.Canceled, riga, true})
	for _, c := range casi {
		r, reg := p.chiedi(t, p.interna, "POST", "/cerca-qr", form, colpo{"CercaPerQR", c.fine, c.err})
		if r.codice != http.StatusInternalServerError {
			t.Errorf("%s: %d", c.nome, r.codice)
		}
		if c.fine != nil {
			if r.corpo != "Internal Server Error" {
				t.Errorf("%s: corpo %q", c.nome, r.corpo)
			}
		} else if !strings.Contains(r.corpo, "⚠️ Ricerca non riuscita.") || !strings.Contains(r.corpo, `data-qr-esito="ko"`) ||
			strings.Contains(r.corpo, "qr-action") || r.h.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control %q, pagina\n%s", c.nome, r.h.Get("Cache-Control"), r.corpo)
		}
		for _, mai := range []string{codice, "riservat", "permission denied", "context canceled", "deadline exceeded"} {
			if strings.Contains(reg, mai) {
				t.Errorf("%s: nel registro c'è %q:\n%s", c.nome, mai, reg)
			}
		}
		if c.annullata {
			if strings.Contains(reg, "level=ERROR") || len(rigaAnnullata.FindAllString(reg, -1)) != 2 { // la ricerca e il guscio
				t.Errorf("%s: attese solo le due righe di debug:\n%s", c.nome, reg)
			}
			continue
		}
		errori := 1
		if c.fine == context.DeadlineExceeded {
			errori = 2 // anche il guscio
		}
		if strings.Count(reg, "level=ERROR") != errori || strings.Count(reg, `level=ERROR msg="`+messaggio+`" tipo=`) != 1 {
			t.Errorf("%s: attese %d righe ERROR, una «%s»:\n%s", c.nome, errori, messaggio, reg)
		}
		if disco := c.err != nil && c.err != context.Canceled; disco != strings.Contains(reg, " errno=13 errno_nome=EACCES\n") {
			t.Errorf("%s: il numero dell'errore di sistema:\n%s", c.nome, reg)
		}
	}
	if r := p.interna.vai("POST", "/cerca-qr", url.Values{"_csrf_token": {p.interna.token}, "cerca": {codice}, "via": {"qr"}}, nil); r.codice != http.StatusOK {
		t.Errorf("dopo tutto la ricerca dà %d", r.codice)
	}
}

// annullaDentro fa finire la richiesta mentre SQLite scrive: il trigger quando (per esempio «AFTER INSERT ON eventi_audit»)
// parte a riga già scritta, annulla la richiesta e poi conta a lungo, così la scrittura arriva in fondo solo se il driver non la
// interrompe. chiedi manda la richiesta; dopo il trigger non c'è più.
func (p *provePagine) annullaDentro(t *testing.T, quando string, chiedi func() risposta) (risposta, string) {
	t.Helper()
	eseguiSQL(t, p.c.d, `CREATE VIEW prova_lunga(n) AS WITH RECURSIVE c(n) AS
		(SELECT prova_annulla_richiesta() UNION ALL SELECT n + 1 FROM c LIMIT 20000000) SELECT count(*) FROM c`)
	eseguiSQL(t, p.c.d, `CREATE TRIGGER annulla_dentro `+quando+` BEGIN SELECT n FROM prova_lunga; END`)
	ctx := nuovoContestoGuidato()
	var annulla context.CancelFunc = func() { ctx.finisci(context.Canceled) }
	annullaDaSQL.Store(&annulla)
	p.b.mu.Lock()
	p.b.ctx = ctx
	p.b.mu.Unlock()
	prima := len(p.reg.String())
	r := chiedi()
	p.b.mu.Lock()
	p.b.ctx = nil
	p.b.mu.Unlock()
	annullaDaSQL.Store(nil)
	if ctx.Err() == nil {
		t.Fatal("la scrittura non è partita: il trigger non ha annullato la richiesta")
	}
	eseguiSQL(t, p.c.d, `DROP TRIGGER annulla_dentro`)
	eseguiSQL(t, p.c.d, `DROP VIEW prova_lunga`)
	return r, senzaIdRichiesta(p.reg.String()[prima:])
}

// inventario: RIP-H-22
// La scansione annullata mentre si scrive la sua riga d'audit: nel database non resta repair.qr_lookup e nel registro non
// c'è una riga ERROR. La stessa scansione, non annullata, la scrive.
func TestCercaQRAnnullataNellaScrittura(t *testing.T) {
	p := nuoveProvePagine(t)
	p.interna.vai("GET", "/", nil, nil)
	cerca := func() risposta {
		return p.interna.vai("POST", "/cerca-qr", url.Values{"_csrf_token": {p.interna.token}, "cerca": {"QR-NESSUNO"}, "via": {"qr"}}, nil)
	}
	r, reg := p.annullaDentro(t, `AFTER INSERT ON eventi_audit WHEN NEW.azione = 'repair.qr_lookup'`, cerca)
	if r.codice != http.StatusInternalServerError || strings.Contains(reg, "level=ERROR") || !rigaAnnullata.MatchString(reg) {
		t.Errorf("annullata: %d, registro\n%s", r.codice, reg)
	}
	if n := righeAudit(t, p.c.d, "repair.qr_lookup"); n != 0 {
		t.Errorf("annullata: %d righe repair.qr_lookup", n)
	}
	if r := cerca(); r.codice != http.StatusOK || righeAudit(t, p.c.d, "repair.qr_lookup") != 1 {
		t.Errorf("non annullata: %d, %d righe repair.qr_lookup", r.codice, righeAudit(t, p.c.d, "repair.qr_lookup"))
	}
}

// inventario: ORE-15
// La pagina pubblica del lotto annullata mentre lo chiude: chiuso_il resta vuoto e nel registro non c'è una riga ERROR;
// la lettura dopo, non annullata, chiude il lotto.
func TestLottoPubblicoAnnullatoNellaChiusura(t *testing.T) {
	p := nuoveProvePagine(t)
	l := lottoProva(t, p.c.d, 2, "2026-10-31T08:05:00.000000Z")
	eseguiSQL(t, p.c.d, `UPDATE lotti_avviso SET hash_token = gestrip_sha256_esadecimale('gettone-annullato'), inviato_il = '2026-10-31T08:30:00.000000Z' WHERE id = ?`, l)
	eseguiSQL(t, p.c.d, `UPDATE buste SET oreficeria_id = 2, lotto_avviso_id = ?, stato = 'consegnata', data_consegna = '2026-10-31' WHERE id = ?`, l, p.busta.ID)
	leggi := func() risposta { return p.pubblica.vai("GET", "/lotto/gettone-annullato", nil, nil) }
	chiusi := func() int {
		return contaRighe(t, p.c.d, `SELECT count(*) FROM lotti_avviso WHERE chiuso_il IS NOT NULL AND id = `+itoa(l))
	}
	r, reg := p.annullaDentro(t, `AFTER UPDATE OF chiuso_il ON lotti_avviso`, leggi)
	if r.codice != http.StatusInternalServerError || strings.Contains(reg, "level=ERROR") || !rigaAnnullata.MatchString(reg) {
		t.Errorf("annullata: %d, registro\n%s", r.codice, reg)
	}
	if chiusi() != 0 {
		t.Error("annullata: il lotto è chiuso")
	}
	if r := leggi(); r.codice != http.StatusOK || !strings.Contains(r.corpo, `id="public-lot-complete"`) || chiusi() != 1 {
		t.Errorf("la lettura dopo: %d, chiusi %d", r.codice, chiusi())
	}
}

// inventario: RIP-S-43, CLI-15, ORE-06, RIP-S-05
// Quello che scrive resta ERROR anche se il browser ha annullato la richiesta: /labels.pdf, che salva il contatore; la
// conferma dell'email dal POST (il GET legge soltanto: TestConfermaEmailAnnullata); la pulizia dei lotti vuoti
// di un GET; un POST.
func TestScrittureAnnullateRestanoErrore(t *testing.T) {
	p := nuoveProvePagine(t)
	p.interna.vai("GET", "/", nil, nil)
	p.pubblica.vai("GET", "/r/"+p.busta.Token, nil, nil)
	for _, x := range []struct {
		nome, metodoHTTP, percorso, metodo, riga string
		b                                        *browser
		codice                                   int
	}{
		{"etichette QR", "GET", "/labels.pdf?da=1&a=2&anno=2026&continua=1", "GeneraEtichette", `msg="etichette QR non fatta" errore=`, p.interna, 503},
		{"etichette QR, metodo vero", "GET", "/labels.pdf?da=1&a=2&anno=2026&continua=1", "GeneraEtichette", `msg="etichette QR non fatta" errore=`, p.interna, 503},
		{"conferma dell'email", "POST", "/stato/email-conferma", "ConfermaEmail", `msg="conferma dell'email non letta"`, p.pubblica, 500},
		{"pulizia dei lotti", "GET", "/ready-lots", "PulisciLottiVuoti", `msg="lotti vuoti non puliti" errore=`, p.interna, 500},
		{"pin", "POST", "/repairs/" + itoa(p.busta.ID) + "/pin", "CambiaFissata", `msg="pin della busta non cambiato"`, p.interna, 302},
	} {
		c := colpo{x.metodo, context.Canceled, context.Canceled}
		if strings.HasSuffix(x.nome, "metodo vero") {
			c.err = nil // la transazione vera trova la richiesta annullata
		}
		r, reg := p.chiedi(t, x.b, x.metodoHTTP, x.percorso, nil, c)
		if r.codice != x.codice || x.codice == http.StatusServiceUnavailable && r.corpo != msgPDFNonDisponibile {
			t.Errorf("%s: %d %q", x.nome, r.codice, r.corpo)
		}
		if strings.Count(reg, "level=ERROR") != 1 || !strings.Contains(reg, "level=ERROR "+x.riga) || rigaAnnullata.MatchString(reg) {
			t.Errorf("%s: attesa la riga ERROR %s:\n%s", x.nome, x.riga, reg)
		}
	}
}

// inventario: ACC-19
// Un errore che unisce l'annullamento della richiesta a un guasto è un guasto: la riga ERROR, con i codici. Restano muti
// l'annullamento da solo, unito a sé stesso o avvolto, e quello dentro gli errori del programma che dicono solo quale
// passo non è riuscito (apertura, anteprima, PDF, ricevuta, clienti del dettato).
func TestLetturaAnnullataConGuasto(t *testing.T) {
	c := paginaClienteProva(t)
	eseguiSQL(t, c.d, `CREATE TABLE prova_unica (n INTEGER UNIQUE)`)
	eseguiSQL(t, c.d, `INSERT INTO prova_unica VALUES (1)`)
	_, unico := c.d.Scrittura.Exec(`INSERT INTO prova_unica VALUES (1)`)
	if unico == nil {
		t.Fatal("il doppione è entrato")
	}
	annullata, via := context.WithCancel(context.Background())
	via()
	scaduta, via2 := context.WithTimeout(context.Background(), 0)
	defer via2()
	avvolto := fmt.Errorf("lettura: %w", context.Canceled)
	for _, x := range []struct {
		nome string
		ctx  context.Context
		err  error
		coda string // la fine della riga ERROR; vuota: solo la riga di debug
	}{
		{"da solo", annullata, context.Canceled, ""},
		{"avvolto", annullata, avvolto, ""},
		{"unito a niente", annullata, errors.Join(context.Canceled, nil), ""},
		{"unito a sé stesso", annullata, errors.Join(avvolto, context.Canceled), ""},
		{"apertura", annullata, fmt.Errorf("%w: %w", buste.ErrAperturaNonRiuscita, avvolto), ""},
		{"anteprima", annullata, fmt.Errorf("%w: %w", buste.ErrAnteprimaNonRegistrata, avvolto), ""},
		{"PDF", annullata, fmt.Errorf("%w: %w", buste.ErrPDFNonFatto, avvolto), ""},
		{"ricevuta", annullata, fmt.Errorf("%w: %w", buste.ErrRicevutaNonFatta, avvolto), ""},
		{"dettato", annullata, fmt.Errorf("%w: %w", assist.ErrNegozio, avvolto), ""},
		{"con il disco", annullata, errors.Join(context.Canceled, syscall.EIO), "tipo=*errors.joinError errno=5 errno_nome=EIO"},
		{"con la scadenza", annullata, errors.Join(context.Canceled, context.DeadlineExceeded), "tipo=*errors.joinError"},
		{"con SQLite", annullata, errors.Join(unico, context.Canceled), "tipo=*errors.joinError codice_sqlite=2067"},
		{"con un errore qualunque", annullata, errors.Join(context.Canceled, errors.New(percorsoRiservato)), "tipo=*errors.joinError"},
		{"PDF con il disco", annullata, fmt.Errorf("%w: %w", buste.ErrPDFNonFatto, errors.Join(context.Canceled, guastoConPercorso())), "tipo=*fmt.wrapErrors errno=13 errno_nome=EACCES"},
		{"PDF senza annullamento", annullata, buste.ErrPDFNonFatto, "tipo=*errors.errorString"},
		{"apertura scaduta", scaduta, fmt.Errorf("%w: %w", buste.ErrAperturaNonRiuscita, context.DeadlineExceeded), "tipo=*fmt.wrapErrors"},
		{"apertura, richiesta viva", context.Background(), fmt.Errorf("%w: %w", buste.ErrAperturaNonRiuscita, avvolto), "tipo=*fmt.wrapErrors"},
	} {
		reg := &registroSicuro{}
		f := &facciaWeb{registro: slog.New(slog.NewTextHandler(reg, &slog.HandlerOptions{Level: slog.LevelDebug}))}
		f.letturaNonRiuscita(httptest.NewRequestWithContext(x.ctx, "GET", "/", nil), "prova non letta", "tipo", x.err)
		coda := `level=DEBUG msg="lettura annullata dal browser"`
		if x.coda != "" {
			coda = `level=ERROR msg="prova non letta" ` + x.coda
		}
		if righe := strings.Split(strings.TrimSpace(reg.String()), "\n"); len(righe) != 1 || !strings.HasSuffix(righe[0], " "+coda) {
			t.Errorf("%s: %q, attesa la coda %q", x.nome, righe, coda)
		}
	}
}

// erroreMuto è un errore che nel testo ha solo il percorso.
type erroreMuto struct{ dentro error }

func (e erroreMuto) Error() string { return percorsoRiservato }
func (e erroreMuto) Unwrap() error { return e.dentro }

// inventario: ACC-19
// I campi di una lettura non riuscita: il tipo, il codice di SQLite (quello esteso) e l'errno, anche dentro altri errori, e
// mai il testo, che può avere un percorso.
func TestLetturaNonRiuscitaCampi(t *testing.T) {
	c := paginaClienteProva(t)
	eseguiSQL(t, c.d, `CREATE TABLE prova_unica (n INTEGER UNIQUE)`)
	eseguiSQL(t, c.d, `INSERT INTO prova_unica VALUES (1)`)
	_, unico := c.d.Scrittura.Exec(`INSERT INTO prova_unica VALUES (1)`)
	if unico == nil {
		t.Fatal("il doppione è entrato")
	}
	_, nonApre := os.Open(percorsoRiservato)
	for _, x := range []struct {
		nome string
		err  error
		coda string
	}{
		{"senza codici", errors.New(percorsoRiservato), "tipo=*errors.errorString"},
		{"SQLite", unico, "tipo=*sqlite.Error codice_sqlite=2067"},
		{"SQLite avvolto", fmt.Errorf("%s: %w: %w", percorsoRiservato, buste.ErrPDFNonFatto, unico), "tipo=*fmt.wrapErrors codice_sqlite=2067"},
		{"PathError", nonApre, "tipo=*fs.PathError errno=2 errno_nome=ENOENT"},
		{"PathError avvolto", guastoConPercorso(), "tipo=*fs.PathError errno=13 errno_nome=EACCES"},
		{"LinkError", &os.LinkError{Op: "rename", Old: percorsoRiservato, New: percorsoRiservato, Err: syscall.EXDEV}, "tipo=*os.LinkError errno=18 errno_nome=EXDEV"},
		{"errno senza nome", syscall.Errno(4000), "tipo=syscall.Errno errno=4000"},
		{"tutti e due", erroreMuto{errors.Join(unico, syscall.ENOSPC)}, "tipo=web.erroreMuto codice_sqlite=2067 errno=28 errno_nome=ENOSPC"},
	} {
		reg := &registroSicuro{}
		f := &facciaWeb{registro: slog.New(slog.NewTextHandler(reg, nil))}
		f.letturaNonRiuscita(httptest.NewRequest("GET", "/", nil), "prova non letta", "tipo", x.err, "id", 7)
		righe := strings.Split(strings.TrimSpace(reg.String()), "\n")
		if len(righe) != 1 || !strings.HasSuffix(righe[0], ` level=ERROR msg="prova non letta" id=7 `+x.coda) {
			t.Errorf("%s: %q, attesa la coda %q", x.nome, righe, x.coda)
		}
		if slices.ContainsFunc(righe, func(s string) bool { return strings.Contains(s, "riservata") }) {
			t.Errorf("%s: il percorso è nel registro: %q", x.nome, righe)
		}
	}
}
