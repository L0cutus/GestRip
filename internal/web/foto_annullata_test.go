package web

import (
	"context"
	"database/sql/driver"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"modernc.org/sqlite"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Le foto chieste da un browser che poi cambia pagina (slice 245, D-245; voci 12 e 25 di docs/domande-aperte.md): la
// richiesta annullata non è un guasto e non lascia righe ERROR; ogni altro errore sì, con il suo tipo. Dati inventati.

// contestoGuidato è il contesto di una richiesta che finisce quando lo dice la prova, con l'errore che dice la prova.
type contestoGuidato struct {
	context.Context
	mu    sync.Mutex
	err   error
	fatto chan struct{}
}

func nuovoContestoGuidato() *contestoGuidato {
	return &contestoGuidato{Context: context.Background(), fatto: make(chan struct{})}
}

func (c *contestoGuidato) Done() <-chan struct{} { return c.fatto }

func (c *contestoGuidato) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *contestoGuidato) finisci(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = err
		close(c.fatto)
	}
}

// primaDellaFoto è quello che succede fra l'arrivo nel gestore e la lettura vera della foto; un errore è la risposta
// della lettura.
type primaDellaFoto func(context.Context) error

// busteConPrima sono le buste vere, con prima chiamata all'inizio di ogni lettura di una foto.
type busteConPrima struct {
	*buste.Buste
	prima primaDellaFoto
}

func (b busteConPrima) LeggiFotoPersonale(ctx context.Context, busta, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error) {
	if err := b.prima(ctx); err != nil {
		return nil, err
	}
	return b.Buste.LeggiFotoPersonale(ctx, busta, foto, v, c)
}

func (b busteConPrima) LeggiFotoCliente(ctx context.Context, token, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error) {
	if err := b.prima(ctx); err != nil {
		return nil, err
	}
	return b.Buste.LeggiFotoCliente(ctx, token, foto, v, c)
}

func (b busteConPrima) LeggiFotoStorica(ctx context.Context, slug, file, firma, scad string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error) {
	if err := b.prima(ctx); err != nil {
		return nil, err
	}
	return b.Buste.LeggiFotoStorica(ctx, slug, file, firma, scad, v, c)
}

func (b busteConPrima) LeggiFotoArtigiano(ctx context.Context, id, gettone, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error) {
	if err := b.prima(ctx); err != nil {
		return nil, err
	}
	return b.Buste.LeggiFotoArtigiano(ctx, id, gettone, foto, v, c)
}

func (b busteConPrima) LeggiFotoArtigianoStorica(ctx context.Context, scritto, gettone, file string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error) {
	if err := b.prima(ctx); err != nil {
		return nil, err
	}
	return b.Buste.LeggiFotoArtigianoStorica(ctx, scritto, gettone, file, v, c)
}

func (b busteConPrima) LeggiFotoLotto(ctx context.Context, gettone, busta, foto string, v buste.Variante, c audit.Contesto) (*buste.MediaFoto, error) {
	if err := b.prima(ctx); err != nil {
		return nil, err
	}
	return b.Buste.LeggiFotoLotto(ctx, gettone, busta, foto, v, c)
}

// venditeConPrima è busteConPrima per le vendite.
type venditeConPrima struct {
	*vendite.Vendite
	prima primaDellaFoto
}

func (v venditeConPrima) LeggiFotoPersonale(ctx context.Context, id int64, posizione string, c audit.Contesto) (*vendite.FotoLetta, error) {
	if err := v.prima(ctx); err != nil {
		return nil, err
	}
	return v.Vendite.LeggiFotoPersonale(ctx, id, posizione, c)
}

func (v venditeConPrima) FotoGaranzia(ctx context.Context, token, posizione string, corrente bool, ip string) (*vendite.FotoLetta, error) {
	if err := v.prima(ctx); err != nil {
		return nil, err
	}
	return v.Vendite.FotoGaranzia(ctx, token, posizione, corrente, ip)
}

func (v venditeConPrima) FotoGaranziaFlask(ctx context.Context, id, nome string, c vendite.CredenzialeFotoFlask, ip string) (*vendite.FotoLetta, error) {
	if err := v.prima(ctx); err != nil {
		return nil, err
	}
	return v.Vendite.FotoGaranziaFlask(ctx, id, nome, c, ip)
}

// rottaFotoProva è una rotta che serve una foto buona, con la riga ERROR del suo gestore.
type rottaFotoProva struct {
	nome, percorso, messaggio string
	interna                   bool
	ip                        string // uno per rotta: le finestre della D-122 sono per indirizzo
	d                         *db.DB
}

// proveFotoAnnullate sono gli otto gestori delle foto (nove rotte) su database, archivi e firme veri.
type proveFotoAnnullate struct {
	c     provaCliente
	g     provaGaranzia
	rotte []rottaFotoProva
	// mai sono i valori che il registro non deve avere: token, firme, nomi di file, chiavi, cartelle.
	mai []string
	reg *registroSicuro
	// flush: nell'ultima risposta di chiedi le intestazioni sono partite prima del corpo, quindi senza lunghezza.
	flush bool
}

func nuoveProveFotoAnnullate(t *testing.T) *proveFotoAnnullate {
	t.Helper()
	c := paginaClienteProva(t)
	inserisciConti(t, c.d, contiBase)
	const segreto = "segreto-flask-SINTETICO-della-245"
	s := firmeflask.Nuovo(segreto)
	c.b.ConSegretoFlask(s).ConLinkArtigiano([]byte("sottochiave-artigiano-SINTETICA-245-di-32b"), standaloneArtigiano)
	b := c.busta(t, nil)
	f := c.allega(t, b.ID, "nome-riservato.png", sintetiche.PNG(300, 300, 1))
	eseguiSQL(t, c.d, `UPDATE foto_buste SET visibile_cliente = 1, visibile_artigiano = 1 WHERE id = ?`, f.ID)
	eseguiSQL(t, c.d, `UPDATE buste SET numero = '45/26', codice_flask_revocato_il = NULL WHERE id = ?`, b.ID)
	o := c.busta(t, func(a *buste.Accettazione) { a.OreficeriaID, a.CodiceQR = "2", "RIP-2026-0046" })
	fo := c.allega(t, o.ID, "altro-riservato.png", sintetiche.PNG(300, 300, 2))
	eseguiSQL(t, c.d, `UPDATE foto_buste SET visibile_oreficeria = 1 WHERE id = ?`, fo.ID)
	eseguiSQL(t, c.d, `UPDATE buste SET stato = 'pronta', data_pronta = '2026-10-15' WHERE id = ?`, o.ID)
	lottoPubblico092(t, &provaAnteprima{d: c.d}, gettoneFlask092, o.ID)
	scad := c.o.Adesso().Unix() + 3600
	exp := strconv.FormatInt(scad, 10)
	sig, artigiano, artigianoFlask := s.FirmaFotoBusta("45_26", f.NomeFile, scad), c.b.GettoneArtigiano(b.ID), s.FirmaArtigiano("45/26", scad)

	g, vendita, e, _ := facceFlaskFoto(t)
	firmaT := firmaGaranziaFlask("4711", scadFlask2100)

	return &proveFotoAnnullate{c: c, g: g, reg: &registroSicuro{}, rotte: []rottaFotoProva{
		{"busta", percorsoFoto(b.ID, f.ID), "foto non letta", true, "198.51.100.1", c.d},
		{"cliente", "/r/" + b.Token + "/foto/" + itoa(f.ID), "foto del cliente non letta", false, "198.51.100.2", c.d},
		{"storica", "/foto/45_26/" + f.NomeFile + "?sig=" + sig + "&exp=" + exp, "foto storica non letta", false, "198.51.100.3", c.d},
		{"artigiano", "/artigiano/" + itoa(b.ID) + "/foto/" + itoa(f.ID) + "?t=" + url.QueryEscape(artigiano), "foto dell'artigiano non letta", false, "198.51.100.4", c.d},
		{"artigiano storica", "/artigiano/45/26/foto/" + f.NomeFile + "?t=" + artigianoFlask, "foto dell'artigiano non letta", false, "198.51.100.5", c.d},
		{"lotto", "/lotto/" + gettoneFlask092 + "/buste/" + itoa(o.ID) + "/foto/" + itoa(fo.ID), "foto del lotto non letta", false, "198.51.100.6", c.d},
		{"vendita", "/sales/" + itoa(vendita) + "/photos/1", "foto della vendita non letta", true, "198.51.100.7", g.d},
		{"garanzia", "/w/" + e.Token + "/photos/1", "foto della garanzia non letta", false, "198.51.100.8", g.d},
		{"vecchio QR", "/g/4711/foto/1?t=" + firmaT + "&exp=" + scadFlask2100, "foto del vecchio QR non letta", false, "198.51.100.9", g.d},
	}, mai: []string{b.Token, sig, artigiano, artigianoFlask, gettoneFlask092, e.Token, firmaT, f.NomeFile, fo.NomeFile,
		f.Chiave, fo.Chiave, c.dir, g.archivio.Cartella(), "riservato"}}
}

// faccia è la faccia (interna o pubblica) della rotta, con prima davanti a ogni lettura e il registro di p.
func (p *proveFotoAnnullate) faccia(t *testing.T, r rottaFotoProva, prima primaDellaFoto) http.Handler {
	t.Helper()
	l := slog.New(slog.NewTextHandler(p.reg, &slog.HandlerOptions{Level: slog.LevelDebug}))
	o := p.c.o
	if r.d == p.g.d {
		o = p.g.o
	}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, l, accounts.NuoviUtenti(r.d, o))
	dd.Orologio, dd.Limiti = o, ratelimit.Nuovo(o)
	dd.Buste, dd.Vendite = busteConPrima{p.c.b, prima}, venditeConPrima{p.g.v, prima}
	if r.interna {
		return mustInterna(t, dd)
	}
	h, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// chiedi manda la GET della rotta alla faccia h con il contesto ctx (dopo l'accesso, sulla faccia interna) e dà la
// risposta e il pezzo di registro che ha lasciato, senza ora e id.
func (p *proveFotoAnnullate) chiedi(t *testing.T, r rottaFotoProva, h http.Handler, ctx context.Context) (risposta, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(ctx, "GET", "https://localhost"+r.percorso, nil)
	req.RemoteAddr = r.ip + ":40000"
	if r.interna {
		b := titolareDentro(t, h)
		u, err := url.Parse(b.srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range b.c.Jar.Cookies(u) {
			req.AddCookie(k)
		}
	}
	prima := len(p.reg.String())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	p.flush = w.Flushed
	return risposta{codice: w.Code, corpo: w.Body.String(), h: w.Header()}, senzaIdRichiesta(p.reg.String()[prima:])
}

// letture conta le righe d'audit delle letture di foto, concesse e rifiutate.
func letture(t *testing.T, d *db.DB) int {
	t.Helper()
	return contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE '%.%photo_viewed' OR azione LIKE '%.%photo_denied'`)
}

// rigaAnnullata è la riga di una richiesta annullata: di debug (serve registra da INFO) e senza l'errore.
var rigaAnnullata = regexp.MustCompile(`(?m)level=DEBUG msg="lettura annullata dal browser"$`)

// controlla: la risposta è sempre la pagina 500 senza byte di foto, come prima della 245, e il registro non ha niente di
// riservato. Con tipo vuoto la richiesta è annullata: nessuna riga ERROR, solo quella di debug. Altrimenti una sola riga ERROR, con il messaggio
// di sempre e quel tipo.
func (p *proveFotoAnnullate) controlla(t *testing.T, cosa string, r rottaFotoProva, x risposta, reg, tipo string) {
	t.Helper()
	if x.codice != http.StatusInternalServerError || x.corpo != "Internal Server Error" || x.h.Get("X-Photo-Variant") != "" ||
		x.h.Get("Cache-Control") != "max-age=0, private, must-revalidate" || x.h.Get("Referrer-Policy") != "no-referrer" ||
		strings.HasPrefix(x.h.Get("Content-Type"), "image/") {
		t.Errorf("%s, %s: %d, %d byte, %v", r.nome, cosa, x.codice, len(x.corpo), x.h)
	}
	if tipo == "" {
		if strings.Contains(reg, "level=ERROR") {
			t.Errorf("%s, %s: riga ERROR per una richiesta annullata:\n%s", r.nome, cosa, reg)
		}
		if !rigaAnnullata.MatchString(reg) {
			t.Errorf("%s, %s: manca la riga di debug, senza altri campi:\n%s", r.nome, cosa, reg)
		}
	} else if n := strings.Count(reg, "level=ERROR"); n != 1 || !strings.Contains(reg, `level=ERROR msg="`+r.messaggio+`"`) ||
		!strings.Contains(reg, " tipo="+tipo+"\n") {
		t.Errorf("%s, %s: attesa una riga ERROR «%s» con tipo=%s:\n%s", r.nome, cosa, r.messaggio, tipo, reg)
	}
	for _, mai := range p.mai {
		if strings.Contains(reg, mai) {
			t.Errorf("%s, %s: nel registro c'è %q", r.nome, cosa, mai)
		}
	}
}

// inventario: RIP-S-33, CLI-04, CLI-20, ART-25, ART-26, ORE-16, VEN-10, VEN-24, VEN-29
// Gli otto gestori delle foto. Annullata dal browser (la lettura vera trova il contesto annullato): il 500 di sempre,
// niente byte, nessuna riga d'audit e nessuna riga ERROR. Restano ERROR, con il messaggio di sempre e il tipo: una
// scadenza passata, un guasto diverso mentre la richiesta è annullata, un annullamento che non è della richiesta, la riga
// d'audit che non si scrive (D-100). Alla fine la stessa foto si serve, con la sua riga: l'annullata non ha aperto la
// finestra della D-122.
func TestFotoRichiestaAnnullata(t *testing.T) {
	p := nuoveProveFotoAnnullate(t)
	guasto := &os.PathError{Op: "open", Path: "/percorso/riservato/x", Err: os.ErrPermission}
	for _, r := range p.rotte {
		for _, c := range []struct {
			nome   string
			fine   error // come finisce il contesto della richiesta prima della lettura; nil: non finisce
			err    error // l'errore della lettura; nil: la lettura vera
			atteso string
		}{
			{"annullata", context.Canceled, nil, ""},
			{"scadenza passata", context.DeadlineExceeded, nil, "context.deadlineExceededError"},
			{"annullata con un altro guasto", context.Canceled, guasto, "*fs.PathError"},
			{"annullamento non della richiesta", nil, context.Canceled, "*errors.errorString"},
		} {
			ctx := nuovoContestoGuidato()
			h := p.faccia(t, r, func(context.Context) error {
				if c.fine != nil {
					ctx.finisci(c.fine)
				}
				return c.err
			})
			prima := letture(t, r.d)
			x, reg := p.chiedi(t, r, h, ctx)
			p.controlla(t, c.nome, r, x, reg, c.atteso)
			if n := letture(t, r.d); n != prima {
				t.Errorf("%s, %s: %d righe d'audit", r.nome, c.nome, n-prima)
			}
		}
		h := p.faccia(t, r, func(context.Context) error { return nil })
		eseguiSQL(t, r.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit WHEN NEW.azione LIKE '%photo%'
			BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
		x, reg := p.chiedi(t, r, h, context.Background())
		p.controlla(t, "audit guasto", r, x, reg, "*sqlite.Error codice_sqlite=1811")
		eseguiSQL(t, r.d, `DROP TRIGGER audit_rotto`)
		prima := letture(t, r.d)
		if x, reg := p.chiedi(t, r, h, context.Background()); x.codice != http.StatusOK || !strings.HasPrefix(x.corpo, "\xff\xd8") ||
			strings.Contains(reg, "level=ERROR") {
			t.Errorf("%s: la foto buona dà %d\n%s", r.nome, x.codice, reg)
		}
		if n := letture(t, r.d); n != prima+1 {
			t.Errorf("%s: %d righe d'audit per la foto buona", r.nome, n-prima)
		}
	}
}

// miniaturaAnnullata annulla la richiesta mentre la miniatura si fa e aspetta, come imaging.Lavoratore quando ferma il
// figlio.
type miniaturaAnnullata struct{ annulla func() }

func (m miniaturaAnnullata) Miniatura(ctx context.Context, _ []byte) ([]byte, error) {
	m.annulla()
	<-ctx.Done()
	return nil, ctx.Err()
}

// inventario: RIP-S-33, CLI-04
// Il browser se ne va mentre la miniatura si fa: la lettura ripiega sulla foto intera, ma la riga d'audit trova il
// contesto annullato. Foto interna e foto del cliente.
func TestFotoAnnullataDuranteLaMiniatura(t *testing.T) {
	p := nuoveProveFotoAnnullate(t)
	for _, r := range p.rotte[:2] {
		ctx, annulla := context.WithCancel(context.Background())
		defer annulla()
		p.c.b.ConMiniature(media.NuoveMiniature(media.Nuovo(media.CartellaDi(filepath.Join(p.c.dir, "gestrip.db"))),
			media.MiniatureDi(filepath.Join(p.c.dir, "gestrip.db")), miniaturaAnnullata{annulla}))
		r.percorso += "?size=thumb"
		prima := letture(t, r.d)
		x, reg := p.chiedi(t, r, p.faccia(t, r, func(context.Context) error { return nil }), ctx)
		if ctx.Err() == nil {
			t.Fatalf("%s: la miniatura non è stata chiesta", r.nome)
		}
		p.controlla(t, "durante la miniatura", r, x, reg, "")
		if n := letture(t, r.d); n != prima {
			t.Errorf("%s: %d righe d'audit", r.nome, n-prima)
		}
	}
}

// inventario: VEN-24
// Il browser se ne va mentre la riga d'audit aspetta la connessione di scrittura, occupata da un'altra scrittura.
func TestFotoAnnullataInAttesaDellaScrittura(t *testing.T) {
	p := nuoveProveFotoAnnullate(t)
	r := p.rotte[7]
	h := p.faccia(t, r, func(context.Context) error { return nil })
	tx, err := r.d.Scrittura.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	attese := r.d.Scrittura.Stats().WaitCount
	go func() {
		for limite := time.Now().Add(10 * time.Second); r.d.Scrittura.Stats().WaitCount == attese && time.Now().Before(limite); {
			time.Sleep(time.Millisecond)
		}
		annulla()
	}()
	x, reg := p.chiedi(t, r, h, ctx)
	if r.d.Scrittura.Stats().WaitCount == attese {
		t.Fatal("la riga d'audit non ha aspettato la connessione")
	}
	p.controlla(t, "in attesa della scrittura", r, x, reg, "")
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if n := letture(t, r.d); n != 0 {
		t.Errorf("%d righe d'audit", n)
	}
}

// annullaDaSQL è quello che fa la funzione SQL prova_annulla_richiesta, registrata nel driver solo nei test.
var annullaDaSQL atomic.Pointer[context.CancelFunc]

func init() {
	sqlite.MustRegisterScalarFunction("prova_annulla_richiesta", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
		if f := annullaDaSQL.Load(); f != nil {
			(*f)()
		}
		return int64(1), nil
	})
}

// inventario: RIP-S-33, CLI-04, VEN-24
// Il browser se ne va mentre SQLite scrive davvero la riga d'audit: un trigger annulla la richiesta dentro la INSERT e poi
// conta fino a un numero che non raggiunge mai, quindi la INSERT finisce solo se il driver la interrompe.
func TestFotoAnnullataAMetaDellaQuery(t *testing.T) {
	p := nuoveProveFotoAnnullate(t)
	for _, d := range []*db.DB{p.c.d, p.g.d} {
		eseguiSQL(t, d, `CREATE VIEW prova_lunga(n) AS WITH RECURSIVE c(n) AS
			(SELECT prova_annulla_richiesta() UNION ALL SELECT n + 1 FROM c LIMIT 1000000000000) SELECT count(*) FROM c`)
		eseguiSQL(t, d, `CREATE TRIGGER annulla_a_meta BEFORE INSERT ON eventi_audit WHEN NEW.azione LIKE '%photo_viewed'
			BEGIN SELECT n FROM prova_lunga; END`)
	}
	defer annullaDaSQL.Store(nil)
	for _, i := range []int{0, 1, 7} {
		r := p.rotte[i]
		ctx, annulla := context.WithCancel(context.Background())
		defer annulla()
		annullaDaSQL.Store(&annulla)
		x, reg := p.chiedi(t, r, p.faccia(t, r, func(context.Context) error { return nil }), ctx)
		if ctx.Err() == nil {
			t.Fatalf("%s: il trigger non è partito", r.nome)
		}
		p.controlla(t, "a metà della query", r, x, reg, "")
		if n := letture(t, r.d); n != 0 {
			t.Errorf("%s: %d righe d'audit", r.nome, n)
		}
	}
}

// inventario: RIP-S-33
// Con un server e un client veri: il client chiude la connessione a richiesta in corso, net/http annulla il contesto.
func TestFotoAnnullataDalClient(t *testing.T) {
	p := nuoveProveFotoAnnullate(t)
	r := p.rotte[0]
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	b := titolareDentro(t, p.faccia(t, r, func(c context.Context) error {
		annulla()
		select {
		case <-c.Done():
			return nil
		case <-time.After(10 * time.Second):
			return errors.New("la richiesta non si è annullata")
		}
	}))
	prima := len(p.reg.String())
	req, err := http.NewRequestWithContext(ctx, "GET", b.srv.URL+r.percorso, nil)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := b.c.Do(req); !errors.Is(err, context.Canceled) {
		if err == nil {
			_ = x.Body.Close()
		}
		t.Fatalf("il client: %v", err)
	}
	b.srv.Close() // aspetta la fine del gestore
	reg := p.reg.String()[prima:]
	if !strings.Contains(reg, "codice=500") || strings.Contains(reg, "level=ERROR") {
		t.Errorf("registro:\n%s", reg)
	}
	if n := letture(t, r.d); n != 0 {
		t.Errorf("%d righe d'audit", n)
	}
}
