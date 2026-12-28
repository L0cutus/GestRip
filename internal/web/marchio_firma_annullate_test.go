package web

import (
	"context"
	"database/sql"
	"encoding/base64"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il logo, le icone e la firma chiesti da un browser che poi cambia pagina (slice 248, D-246; voce 62 di
// docs/domande-aperte.md): la regola delle foto (slice 245, foto_annullata_test.go) anche per loro. Dati inventati.

func (b busteConPrima) LeggiImmagineNegozio(ctx context.Context, tipo string) (buste.ImmagineNegozio, bool, error) {
	if err := b.prima(ctx); err != nil {
		return buste.ImmagineNegozio{}, false, err
	}
	return b.Buste.LeggiImmagineNegozio(ctx, tipo)
}

// LeggiFirma dà l'errore della prova insieme ai byte della firma, cosa che le buste vere non fanno: il gestore non li deve
// servire nemmeno così.
func (b busteConPrima) LeggiFirma(ctx context.Context, id string, c audit.Contesto) ([]byte, error) {
	if err := b.prima(ctx); err != nil {
		png, _ := base64.StdEncoding.DecodeString(firmaPNG)
		return png, err
	}
	return b.Buste.LeggiFirma(ctx, id, c)
}

// rottaImmagineProva è una rotta del logo, delle icone o della firma.
type rottaImmagineProva struct {
	rottaFotoProva
	// quale è il campo «tipo» del registro per le immagini del negozio («logo», …); vuoto per la firma.
	quale string
	buona []byte
}

func (r rottaImmagineProva) firma() bool { return r.quale == "" }

// proveImmagini sono le rotte delle immagini del negozio, sulle due facce, e della firma, con database e archivio veri.
type proveImmagini struct {
	*proveFotoAnnullate
	immagini []rottaImmagineProva
}

func nuoveProveImmagini(t *testing.T) *proveImmagini {
	t.Helper()
	c := paginaClienteProva(t)
	inserisciConti(t, c.d, contiBase)
	a := &provaAnteprima{d: c.d, dir: c.dir}
	logo, i192, i512 := immagineProva(t, 60, true), immagineProva(t, 192, false), immagineProva(t, 512, false)
	chiavi := []string{a.mettiImmagineNegozio(t, buste.TipoLogo, "image/jpeg", logo),
		a.mettiImmagineNegozio(t, buste.TipoIcona192, "image/png", i192), a.mettiImmagineNegozio(t, buste.TipoIcona512, "image/png", i512)}
	b, chi := c.busta(t, nil), audit.Contesto{Attore: "titolare@esempio.it"}
	if _, err := c.b.CambiaStato(context.Background(), b.ID, "pronta", chi); err != nil {
		t.Fatal(err)
	}
	if err := c.b.CatturaFirma(context.Background(), itoa(b.ID), "data:image/png;base64,"+firmaPNG, "", chi); err != nil {
		t.Fatal(err)
	}
	var chiaveFirma string
	if err := c.d.Lettura.QueryRow(`SELECT firma_chiave FROM buste WHERE id = ?`, b.ID).Scan(&chiaveFirma); err != nil {
		t.Fatal(err)
	}
	negozio := func(nome, percorso, quale string, interna bool, buona []byte) rottaImmagineProva {
		return rottaImmagineProva{rottaFotoProva{nome, percorso, "immagine del negozio non letta", interna, "198.51.100.1", c.d}, quale, buona}
	}
	return &proveImmagini{
		proveFotoAnnullate: &proveFotoAnnullate{c: c, reg: &registroSicuro{},
			mai: append(chiavi, chiaveFirma, c.dir, b.Token, "riservato", "Riservato", "context canceled", "deadline exceeded", "audit rotto")},
		immagini: []rottaImmagineProva{
			negozio("logo", indirizzoLogo, buste.TipoLogo, false, logo),
			negozio("logo interno", indirizzoLogo, buste.TipoLogo, true, logo),
			negozio("icona 192", indirizzoIcona192, buste.TipoIcona192, false, i192),
			negozio("icona 512", indirizzoIcona512, buste.TipoIcona512, false, i512),
			{rottaFotoProva{"firma", "/repairs/" + itoa(b.ID) + "/firma.png", "lettura della firma non registrata", true, "198.51.100.2", c.d}, "", firmaByte(t)},
		},
	}
}

// vistaFirma conta le righe d'audit delle letture della firma, concesse e rifiutate.
func vistaFirma(t *testing.T, d *db.DB) int {
	t.Helper()
	return contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.signature_viewed'`)
}

// controllaImmagineNonLetta: la risposta è quella di prima della 248 (500 per le immagini del negozio; per la firma il 404
// «Firma non disponibile», che parte senza lunghezza), senza byte dell'immagine e senza riga d'audit; il registro non ha
// niente di riservato né il testo di un errore. Con tipo vuoto la richiesta è annullata: solo la riga di debug. Altrimenti
// una sola riga ERROR con il messaggio di sempre e quel tipo.
func (p *proveImmagini) controllaImmagineNonLetta(t *testing.T, cosa string, r rottaImmagineProva, x risposta, reg, tipo string) {
	t.Helper()
	codice, corpo, tipoCorpo, cache := http.StatusInternalServerError, "Internal Server Error", []string{"text/html; charset=utf-8"}, cacheBase
	campi := " tipo=" + r.quale + " errore_tipo=" + tipo
	if r.firma() {
		codice, corpo, tipoCorpo, cache = http.StatusNotFound, msgFirmaNonDisponibile, nil, "no-store"
		campi = " tipo=" + tipo
	}
	if x.codice != codice || x.corpo != corpo || !slices.Equal(x.h.Values("Content-Type"), tipoCorpo) ||
		!slices.Equal(x.h.Values("Cache-Control"), []string{cache}) || p.flush != r.firma() ||
		(r.firma() && x.h.Get("Referrer-Policy") != "no-referrer") {
		t.Errorf("%s, %s: %d, %d byte, flush %v, %v", r.nome, cosa, x.codice, len(x.corpo), p.flush, x.h)
	}
	if strings.Contains(x.corpo, "PNG") {
		t.Errorf("%s, %s: i byte dell'immagine sono usciti", r.nome, cosa)
	}
	if n := vistaFirma(t, r.d); n != 0 {
		t.Errorf("%s, %s: %d righe d'audit", r.nome, cosa, n)
	}
	if tipo == "" {
		if strings.Contains(reg, "level=ERROR") {
			t.Errorf("%s, %s: riga ERROR per una richiesta annullata:\n%s", r.nome, cosa, reg)
		}
		if len(rigaAnnullata.FindAllString(reg, -1)) != 1 {
			t.Errorf("%s, %s: attesa una riga di debug, senza altri campi:\n%s", r.nome, cosa, reg)
		}
	} else if strings.Count(reg, "level=ERROR") != 1 || !strings.Contains(reg, `level=ERROR msg="`+r.messaggio+`"`+campi+"\n") ||
		rigaAnnullata.MatchString(reg) {
		t.Errorf("%s, %s: attesa una riga ERROR «%s» con%s:\n%s", r.nome, cosa, r.messaggio, campi, reg)
	}
	for _, mai := range p.mai {
		if strings.Contains(reg, mai) {
			t.Errorf("%s, %s: nel registro c'è %q", r.nome, cosa, mai)
		}
	}
}

// inventario: ADM-05, ADM-07, RIP-S-39
// Annullata dal browser (la lettura vera trova il contesto annullato): la risposta di sempre e nessuna riga ERROR.
// Restano ERROR, con il tipo e mai il testo: una scadenza passata, un guasto diverso su una richiesta annullata, un
// annullamento che non è della richiesta, un guasto qualunque. Alla fine la stessa immagine si serve.
func TestImmaginiRichiestaAnnullata(t *testing.T) {
	p := nuoveProveImmagini(t)
	guasto := &os.PathError{Op: "open", Path: "/percorso/riservato/x", Err: os.ErrPermission}
	for _, r := range p.immagini {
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
			{"guasto", nil, guasto, "*fs.PathError"},
		} {
			ctx := nuovoContestoGuidato()
			h := p.faccia(t, r.rottaFotoProva, func(context.Context) error {
				if c.fine != nil {
					ctx.finisci(c.fine)
				}
				return c.err
			})
			x, reg := p.chiedi(t, r.rottaFotoProva, h, ctx)
			p.controllaImmagineNonLetta(t, c.nome, r, x, reg, c.atteso)
		}
		h := p.faccia(t, r.rottaFotoProva, func(context.Context) error { return nil })
		if x, reg := p.chiedi(t, r.rottaFotoProva, h, context.Background()); x.codice != http.StatusOK || x.corpo != string(r.buona) ||
			strings.Contains(reg, "level=ERROR") || rigaAnnullata.MatchString(reg) {
			t.Errorf("%s: l'immagine buona dà %d\n%s", r.nome, x.codice, reg)
		}
	}
	if n := vistaFirma(t, p.c.d); n != 1 {
		t.Errorf("%d righe d'audit per la firma buona", n)
	}
}

// inventario: ADM-05
// Un'immagine guasta resta la riga WARN e il 503 senza corpo, anche se intanto il browser ha annullato la richiesta.
func TestImmagineNegozioGuastaAnnullata(t *testing.T) {
	p := nuoveProveImmagini(t)
	for _, r := range p.immagini {
		if r.firma() {
			continue
		}
		for _, annullata := range []bool{false, true} {
			ctx := nuovoContestoGuidato()
			h := p.faccia(t, r.rottaFotoProva, func(context.Context) error {
				if annullata {
					ctx.finisci(context.Canceled)
				}
				return buste.ErrImmagineGuasta
			})
			x, reg := p.chiedi(t, r.rottaFotoProva, h, ctx)
			if x.codice != http.StatusServiceUnavailable || x.corpo != "" || len(x.h.Values("Content-Type")) != 0 {
				t.Errorf("%s, annullata %v: %d, %d byte, %v", r.nome, annullata, x.codice, len(x.corpo), x.h)
			}
			if !strings.Contains(reg, `level=WARN msg="immagine del negozio guasta" tipo=`+r.quale+"\n") ||
				strings.Contains(reg, "level=ERROR") || rigaAnnullata.MatchString(reg) {
				t.Errorf("%s, annullata %v: registro\n%s", r.nome, annullata, reg)
			}
		}
	}
}

// annullaInAttesa annulla la richiesta appena qualcuno si mette in attesa di una connessione di q; la funzione che dà
// dice se è successo.
func annullaInAttesa(q *sql.DB, annulla context.CancelFunc) (atteso func() bool) {
	attese := q.Stats().WaitCount
	go func() {
		for limite := time.Now().Add(10 * time.Second); q.Stats().WaitCount == attese && time.Now().Before(limite); {
			time.Sleep(time.Millisecond)
		}
		annulla()
	}()
	return func() bool { return q.Stats().WaitCount > attese }
}

// inventario: ADM-05, ADM-07, RIP-S-39
// Il browser se ne va mentre la lettura aspetta una connessione, tutte occupate. Si occupano dentro il gestore, dopo i
// controlli dell'accesso, che leggono anche loro.
func TestImmaginiAnnullateInAttesaDellaLettura(t *testing.T) {
	p := nuoveProveImmagini(t)
	for _, r := range p.immagini {
		ctx, annulla := context.WithCancel(context.Background())
		defer annulla()
		var occupate []*sql.Conn
		libera := func() {
			for _, c := range occupate {
				_ = c.Close()
			}
			occupate = nil
		}
		defer libera()
		atteso := func() bool { return false }
		h := p.faccia(t, r.rottaFotoProva, func(context.Context) error {
			for range r.d.Lettura.Stats().MaxOpenConnections {
				c, err := r.d.Lettura.Conn(context.Background())
				if err != nil {
					return err
				}
				occupate = append(occupate, c)
			}
			atteso = annullaInAttesa(r.d.Lettura, annulla)
			return nil
		})
		x, reg := p.chiedi(t, r.rottaFotoProva, h, ctx)
		if !atteso() {
			t.Fatalf("%s: la lettura non ha aspettato la connessione", r.nome)
		}
		libera()
		p.controllaImmagineNonLetta(t, "in attesa della lettura", r, x, reg, "")
	}
}

// inventario: ADM-05, ADM-07
// Il browser se ne va mentre SQLite legge davvero la riga dell'immagine: al posto della tabella c'è una vista che annulla
// la richiesta e poi conta fino a un numero che non raggiunge mai, quindi finisce solo se il driver la interrompe.
func TestImmaginiNegozioAnnullateAMetaDellaQuery(t *testing.T) {
	p := nuoveProveImmagini(t)
	eseguiSQL(t, p.c.d, `DROP TABLE immagini_negozio`)
	eseguiSQL(t, p.c.d, `CREATE VIEW immagini_negozio(tipo, chiave, tipo_mime, byte, sha256) AS WITH RECURSIVE c(n) AS
		(SELECT prova_annulla_richiesta() UNION ALL SELECT n + 1 FROM c LIMIT 1000000000000)
		SELECT t.tipo, 'x', 'image/png', (SELECT count(*) FROM c), x'00'
		FROM (SELECT 'logo' AS tipo UNION ALL SELECT 'icon_192' UNION ALL SELECT 'icon_512') t`)
	defer annullaDaSQL.Store(nil)
	for _, r := range p.immagini {
		if r.firma() {
			continue
		}
		ctx, annulla := context.WithCancel(context.Background())
		defer annulla()
		annullaDaSQL.Store(&annulla)
		x, reg := p.chiedi(t, r.rottaFotoProva, p.faccia(t, r.rottaFotoProva, func(context.Context) error { return nil }), ctx)
		if ctx.Err() == nil {
			t.Fatalf("%s: la vista non ha annullato la richiesta", r.nome)
		}
		p.controllaImmagineNonLetta(t, "a metà della query", r, x, reg, "")
	}
}

// inventario: RIP-S-39
// La firma esce solo se la sua riga d'audit è scritta. Il browser se ne va quando i byte sono già letti e verificati:
// mentre la riga aspetta la connessione di scrittura, e mentre SQLite la scrive. Lo stesso 404, nessun byte, nessuna riga.
// Una riga che non si scrive per un guasto è lo stesso 404, ma con la riga ERROR.
func TestFirmaAnnullataDuranteLAudit(t *testing.T) {
	p := nuoveProveImmagini(t)
	r := p.immagini[len(p.immagini)-1]
	h := p.faccia(t, r.rottaFotoProva, func(context.Context) error { return nil })

	// L'accesso di chiedi scrive: la scrittura si occupa dentro il gestore.
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	var tx *sql.Tx
	atteso := func() bool { return false }
	x, reg := p.chiedi(t, r.rottaFotoProva, p.faccia(t, r.rottaFotoProva, func(context.Context) (err error) {
		if tx, err = r.d.Scrittura.Begin(); err == nil {
			atteso = annullaInAttesa(r.d.Scrittura, annulla)
		}
		return err
	}), ctx)
	if tx == nil {
		t.Fatal("la scrittura non si è occupata")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if !atteso() {
		t.Fatal("la riga d'audit non ha aspettato la connessione")
	}
	p.controllaImmagineNonLetta(t, "in attesa della scrittura", r, x, reg, "")

	eseguiSQL(t, r.d, `CREATE VIEW prova_lunga(n) AS WITH RECURSIVE c(n) AS
		(SELECT prova_annulla_richiesta() UNION ALL SELECT n + 1 FROM c LIMIT 1000000000000) SELECT count(*) FROM c`)
	eseguiSQL(t, r.d, `CREATE TRIGGER annulla_a_meta BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'repair.signature_viewed'
		BEGIN SELECT n FROM prova_lunga; END`)
	defer annullaDaSQL.Store(nil)
	ctx, annulla = context.WithCancel(context.Background())
	defer annulla()
	annullaDaSQL.Store(&annulla)
	x, reg = p.chiedi(t, r.rottaFotoProva, h, ctx)
	if ctx.Err() == nil {
		t.Fatal("il trigger non è partito")
	}
	p.controllaImmagineNonLetta(t, "a metà della scrittura", r, x, reg, "")
	eseguiSQL(t, r.d, `DROP TRIGGER annulla_a_meta`)

	eseguiSQL(t, r.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'repair.signature_viewed'
		BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	x, reg = p.chiedi(t, r.rottaFotoProva, h, context.Background())
	p.controllaImmagineNonLetta(t, "audit guasto", r, x, reg, "*sqlite.Error codice_sqlite=1811")
}
