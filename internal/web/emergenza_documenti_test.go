package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/L0cutus/gestrip/internal/emergenza"
)

// Il CSV del registro di emergenza e le regole comuni dei documenti (slice 185, EME-18, EME-19), come
// EmergencyDocumentController (csv/2, send_document/3, disposition/1, headers/1) ed EmergencyDocuments.csv/1 dello
// standalone a go-baseline. Tutti i dati sono inventati.

// Evento del registro contato che si può guastare: la lettura dei documenti (load/1). Un guasto del database nello
// standalone è un'eccezione, non un rifiuto.
func (e *emergenzaContata) Evento(ctx context.Context, id int64) (emergenza.EventoSalvato, []emergenza.RigaSalvata, error) {
	if e.guasto {
		return emergenza.EventoSalvato{}, nil, errors.New("database guasto")
	}
	return e.Registro.Evento(ctx, id)
}

// documentoNegato controlla il 404 unico dei documenti: il testo esatto, niente Content-Type né Content-Disposition,
// no-store e no-referrer.
func documentoNegato(t *testing.T, cosa string, r risposta) {
	t.Helper()
	if r.codice != http.StatusNotFound || r.corpo != msgDocumentoEmergenza || len(r.h.Values("Content-Type")) != 0 ||
		r.h.Get("Content-Disposition") != "" || r.h.Get("Cache-Control") != "no-store" || r.h.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("%s: %d %q %v", cosa, r.codice, r.corpo, r.h)
	}
}

// inventario: EME-18, EME-19, EME-23
// GET /emergenza/{id}/export.csv per tutto il personale: i byte di EmergencyDocuments.csv/1 (le righe dell'evento
// soltanto, per numero, lo storno con il «-», la busta e la riga stornata, le virgolette), 200 con text/csv;
// charset=utf-8 (put_resp_content_type/2), sempre «attachment» con filename="evento-<id>.csv" anche con ?download= vuoto,
// no-store e no-referrer, la lunghezza; anche a evento aperto; id come Id.positive/1 («+N», «00N»). Nessuna lettura
// del banner e nessuna riga d'audit.
func TestEmergenzaCSVComeLoStandalone(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Blackout di prova", nil)
	altro := p.evento(t, "2026-11-01T08:00:00.000000Z", "2026-11-01T09:00:00.000000Z", "Altro", nil)
	aperto := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	terza := p.riga(t, ev, 3, "Batteria", 500, 10, "pos", nil, nil, "2026-11-20T15:30:00.000000Z")
	p.riga(t, altro, 9, "Riga di un altro evento", 700, 22, "contanti", nil, nil, "2026-11-01T08:10:00.000000Z")
	prima := p.riga(t, ev, 1, "Anello; oro", 1220, 22, "contanti", `Cliente "Prova"`, nil, "2026-11-20T15:10:00.123456Z")
	storno := p.riga(t, ev, 2, "STORNO Anello; oro", -1220, 22, "contanti", `Cliente "Prova"`, prima, "2026-11-20T15:20:00.000000Z")
	busta := bustaScheda(t, p.d, p.o, nil)
	eseguiSQL(t, p.d, `UPDATE righe_emergenza SET busta_id = ? WHERE id IN (?, ?)`, busta, prima, storno)
	_ = terza
	atteso := "numero;anno;data;ora;descrizione;importo_lordo;aliquota_iva;imponibile;iva;pagamento;cliente;riparazione_id;storno_di_id;created_at\r\n" +
		`1;2026;2026-11-20;16:10:00;"Anello; oro";12.20;22;10.00;2.20;contanti;"Cliente ""Prova""";` + sid(busta) + ";;2026-11-20 16:10:00\r\n" +
		`2;2026;2026-11-20;16:20:00;"STORNO Anello; oro";-12.20;22;-10.00;-2.20;contanti;"Cliente ""Prova""";` + sid(busta) + ";" + sid(prima) +
		";2026-11-20 16:20:00\r\n" +
		"3;2026;2026-11-20;16:30:00;Batteria;5.00;10;4.55;0.45;pos;;;;2026-11-20 16:30:00\r\n"
	audit := contaRighe(t, p.d, `SELECT COUNT(*) FROM eventi_audit`)
	e := sid(ev)
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		for _, percorso := range []string{"/emergenza/" + e + "/export.csv", "/emergenza/+" + e + "/export.csv", "/emergenza/00" + e + "/export.csv",
			"/emergenza/" + e + "/export.csv?download=", "/emergenza/" + e + "/export.csv?download=1"} {
			p.reg.letture = 0
			r := b.vai("GET", percorso, nil, nil)
			if r.codice != http.StatusOK || r.corpo != atteso {
				t.Errorf("%s: %d\n%q\natteso\n%q", percorso, r.codice, r.corpo, atteso)
			}
			if r.h.Get("Content-Type") != "text/csv; charset=utf-8" || r.h.Get("Content-Disposition") != `attachment; filename="evento-`+e+`.csv"` ||
				r.h.Get("Cache-Control") != "no-store" || r.h.Get("Referrer-Policy") != "no-referrer" ||
				r.h.Get("Content-Length") != strconv.Itoa(len(atteso)) {
				t.Errorf("%s: intestazioni %v", percorso, r.h)
			}
			if p.reg.letture != 0 {
				t.Errorf("%s: %d letture del banner", percorso, p.reg.letture)
			}
		}
	}
	// A evento aperto e senza righe: la sola intestazione, con il nome del suo evento.
	r := titolareDentro(t, p.h).vai("GET", "/emergenza/"+sid(aperto)+"/export.csv", nil, nil)
	if r.codice != http.StatusOK || r.corpo != string(emergenza.CSV(nil)) ||
		r.h.Get("Content-Disposition") != `attachment; filename="evento-`+sid(aperto)+`.csv"` {
		t.Errorf("evento aperto: %d %q %v", r.codice, r.corpo, r.h)
	}
	if n := contaRighe(t, p.d, `SELECT COUNT(*) FROM eventi_audit`); n != audit {
		t.Errorf("righe d'audit per un documento: %d → %d", audit, n)
	}
}

// inventario: EME-19
// Ogni rifiuto è lo stesso 404 «Documento non disponibile.» (send_resp/3 dopo headers/1): un evento che non c'è, un id
// che non è un intero positivo (testo, zero, negativo, decimale, spazio, oltre il massimo int64), per tutti e due i
// ruoli e con ?download=. Chi non è entrato va a /login e non vede niente. Un guasto del database è il 500 (lo
// standalone solleva), non il 404.
func TestEmergenzaDocumentoNonDisponibile(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	p.riga(t, ev, 1, "Batteria", 500, 22, "contanti", nil, nil, "2026-11-20T15:10:00.000000Z")
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		for _, id := range []string{sid(ev + 100), "mai", "0", "-1", "-" + sid(ev), "1.5", "%20" + sid(ev), sid(ev) + "%20", "9223372036854775808",
			"99999999999999999999999", "1e1", "0x1"} {
			documentoNegato(t, id, b.vai("GET", "/emergenza/"+id+"/export.csv", nil, nil))
			documentoNegato(t, id+" ?download=1", b.vai("GET", "/emergenza/"+id+"/export.csv?download=1", nil, nil))
		}
	}
	fuori := nuovoBrowser(t, p.h)
	if r := fuori.vai("GET", "/emergenza/"+sid(ev)+"/export.csv", nil, nil); !redirectA(r, "/login") {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	b := titolareDentro(t, p.h)
	p.reg.guasto = true
	if r := b.vai("GET", "/emergenza/"+sid(ev)+"/export.csv", nil, nil); r.codice != http.StatusInternalServerError {
		t.Errorf("database guasto: %d %q", r.codice, r.corpo)
	}
}

// inventario: EME-19
// disposition/1 dei documenti: «attachment» solo con ?download= non vuoto (anche «0»), altrimenti «inline»; con la
// chiave ripetuta vale l'ultima, come Plug.Conn.Query; «download[]» non è «download».
func TestDisposizioneDocumentoEmergenza(t *testing.T) {
	for query, attesa := range map[string]string{
		"": "inline", "?download=": "inline", "?download": "inline", "?download=1": "attachment", "?download=0": "attachment",
		"?download=1&download=": "inline", "?download=&download=1": "attachment", "?download[]=1": "inline", "?altro=1": "inline",
	} {
		r := httptest.NewRequest("GET", "/emergenza/1/cumulativo.pdf"+query, nil)
		if got := disposizioneEmergenza(r); got != attesa {
			t.Errorf("%q: %q, attesa %q", query, got, attesa)
		}
	}
}
