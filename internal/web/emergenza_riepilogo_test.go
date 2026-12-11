package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/pdf/lettura"
)

// Il riepilogo PDF dell'evento (slice 187, EME-16, EME-19, EME-20), come EmergencyDocumentController.summary/2 e
// EmergencyDocuments.summary/2 dello standalone a go-baseline, e i pulsanti della sezione dei documenti. Tutti i dati
// sono inventati.

// Riepilogo del registro contato che si può guastare: load/1 nello standalone solleva su un database guasto.
func (e *emergenzaContata) Riepilogo(ctx context.Context, id int64) (emergenza.RiepilogoLetto, error) {
	if e.guasto {
		return emergenza.RiepilogoLetto{}, errors.New("database guasto")
	}
	return e.Registro.Riepilogo(ctx, id)
}

// conGeneratoreRiepilogo sostituisce per il test il generatore del riepilogo.
func conGeneratoreRiepilogo(t *testing.T, g func(emergenza.RiepilogoLetto) ([]byte, error)) {
	t.Helper()
	prima := pdfRiepilogoEmergenza
	pdfRiepilogoEmergenza = g
	t.Cleanup(func() { pdfRiepilogoEmergenza = prima })
}

// inventario: EME-16, EME-19
// GET /emergenza/{evento}/cumulativo.pdf per tutto il personale, a evento chiuso e aperto: 200 con application/pdf;
// charset=utf-8, «inline» o, con ?download= non vuoto, «attachment», filename="riepilogo-evento-<id>.pdf", no-store,
// no-referrer, la lunghezza; il PDF è quello dell'evento (righe, storno con «↶», TOTALI, «(aperto)», matricola). Gli id
// come Id.positive/1. Nessuna lettura del banner e nessuna riga d'audit.
func TestEmergenzaRiepilogoComeLoStandalone(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	chiuso := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Blackout di prova", "RT-PROVA-9")
	aperto := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	riga := p.riga(t, chiuso, 7, "Anello di prova", 3550, 22, "non_riscosso", "Cliente Prova", nil, "2026-11-20T15:10:00.000000Z")
	p.riga(t, chiuso, 8, "STORNO Anello di prova", -3550, 22, "non_riscosso", "Cliente Prova", riga, "2026-11-20T15:20:00.000000Z")
	p.riga(t, chiuso, 9, "Batteria", 500, 10, "pos", nil, nil, "2026-11-20T15:30:00.000000Z")
	p.riga(t, aperto, 12345, "Cinturino", 900, 22, "pos", nil, nil, "2026-12-02T08:10:00.000000Z")
	audit := contaRighe(t, p.d, `SELECT COUNT(*) FROM eventi_audit`)
	for _, c := range []struct {
		evento int64
		testi  []string
	}{
		{chiuso, []string{"Bottega di Prova — Riepilogo evento emergenza", "#" + sid(chiuso) + " — Blackout di prova",
			"Fine 21/11/2026 08:30", "Matricola RT RT-PROVA-9", "Righe registrate 3",
			"7 20/11/2026 16:10 Anello di prova Cliente Prova 29.10 22 6.40 35.50 non_riscosso",
			"8 ↶ 20/11/2026 16:20 STORNO Anello di prova Cliente Prova -29.10 22 -6.40 -35.50 non_riscosso",
			"9 20/11/2026 16:30 Batteria — 4.55 10 0.45 5.00 pos", "TOTALI 0.45 € 5.00 €"}},
		{aperto, []string{"Fine (aperto)", "Righe registrate 1", "TOTALI 1.62 € 9.00 €"}},
	} {
		e := sid(c.evento)
		nome := "riepilogo-evento-" + e + ".pdf"
		for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
			for percorso, disp := range map[string]string{
				"/emergenza/" + e + "/cumulativo.pdf":                      "inline",
				"/emergenza/%2B" + e + "/cumulativo.pdf":                   "inline",
				"/emergenza/00" + e + "/cumulativo.pdf":                    "inline",
				"/emergenza/" + e + "/cumulativo.pdf?download=":            "inline",
				"/emergenza/" + e + "/cumulativo.pdf?download=1":           "attachment",
				"/emergenza/" + e + "/cumulativo.pdf?download=1&download=": "inline",
			} {
				p.reg.letture = 0
				x := b.vai("GET", percorso, nil, nil)
				if x.codice != http.StatusOK || x.h.Get("Content-Type") != "application/pdf; charset=utf-8" ||
					x.h.Get("Content-Disposition") != disp+`; filename="`+nome+`"` || x.h.Get("Cache-Control") != "no-store" ||
					x.h.Get("Referrer-Policy") != "no-referrer" || x.h.Get("Content-Length") != strconv.Itoa(len(x.corpo)) {
					t.Errorf("%s: %d %v", percorso, x.codice, x.h)
					continue
				}
				l, err := lettura.Leggi([]byte(x.corpo))
				if err != nil {
					t.Fatalf("%s: %v", percorso, err)
				}
				testo := lettura.TestoNormalizzato(l)
				for _, s := range c.testi {
					if !strings.Contains(testo, s) {
						t.Errorf("%s: manca %q in %q", percorso, s, testo)
					}
				}
				if p.reg.letture != 0 {
					t.Errorf("%s: %d letture del banner", percorso, p.reg.letture)
				}
			}
		}
	}
	if n := contaRighe(t, p.d, `SELECT COUNT(*) FROM eventi_audit`); n != audit {
		t.Errorf("righe d'audit per un riepilogo: %d → %d", audit, n)
	}
}

// inventario: EME-16, EME-19
// Ogni rifiuto del riepilogo è lo stesso 404 «Documento non disponibile.» senza Content-Type: un evento che non c'è,
// un id che non è un intero positivo (anche oltre int64), il generatore che fallisce o che non dà un PDF. Chi non è
// entrato va a /login; un database guasto è il 500.
func TestEmergenzaRiepilogoNonDisponibile(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	e := sid(ev)
	percorsi := []string{"/emergenza/" + sid(ev+100) + "/cumulativo.pdf"}
	for _, id := range []string{"mai", "0", "-1", "-" + e, "1.5", "%20" + e, e + "%20", "9223372036854775808", "99999999999999999999", "1e1", "0x1"} {
		percorsi = append(percorsi, "/emergenza/"+id+"/cumulativo.pdf")
	}
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		for _, percorso := range percorsi {
			documentoNegato(t, percorso, b.vai("GET", percorso, nil, nil))
			documentoNegato(t, percorso+"?download=1", b.vai("GET", percorso+"?download=1", nil, nil))
		}
	}
	b := titolareDentro(t, p.h)
	buona := "/emergenza/" + e + "/cumulativo.pdf"
	for nome, g := range map[string]func(emergenza.RiepilogoLetto) ([]byte, error){
		"generatore guasto":   func(emergenza.RiepilogoLetto) ([]byte, error) { return nil, errors.New("guasto") },
		"non un PDF":          func(emergenza.RiepilogoLetto) ([]byte, error) { return []byte("<html>"), nil },
		"vuoto":               func(emergenza.RiepilogoLetto) ([]byte, error) { return nil, nil },
		"%PDF senza trattino": func(emergenza.RiepilogoLetto) ([]byte, error) { return []byte("%PDF1.4"), nil },
	} {
		conGeneratoreRiepilogo(t, g)
		documentoNegato(t, nome, b.vai("GET", buona, nil, nil))
	}
	conGeneratoreRiepilogo(t, func(emergenza.RiepilogoLetto) ([]byte, error) { return []byte("%PDF-finto"), nil })
	if x := b.vai("GET", buona, nil, nil); x.codice != http.StatusOK || x.corpo != "%PDF-finto" {
		t.Errorf("«%%PDF-» in testa basta, come lo standalone: %d %q", x.codice, x.corpo)
	}
	if x := nuovoBrowser(t, p.h).vai("GET", buona, nil, nil); !redirectA(x, "/login") {
		t.Errorf("senza accesso: %d %q", x.codice, x.location)
	}
	p.reg.guasto = true
	if x := b.vai("GET", buona, nil, nil); x.codice != http.StatusInternalServerError {
		t.Errorf("database guasto: %d %q", x.codice, x.corpo)
	}
}

// inventario: EME-16, EME-20
// Con la rotta vera la sezione «📦 Documenti dell'evento» ha «📋 Riepilogo» (in una nuova scheda) e «📲 Riepilogo:
// Condividi / Stampa» (data-share-pdf con il PDF, il ripiego con ?download=1), a evento aperto e chiuso, e i link
// rispondono.
func TestEmergenzaPulsantiDelRiepilogo(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	chiuso := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	aperto := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		for _, ev := range []int64{chiuso, aperto} {
			e := sid(ev)
			pdf := "/emergenza/" + e + "/cumulativo.pdf"
			pagina := b.vai("GET", "/emergenza/"+e, nil, nil)
			contiene(t, "evento "+e, pagina.corpo, `<a id="emergency-summary" href="`+pdf+`" target="_blank" class="pulsante-contorno">📋 Riepilogo</a> <a id="emergency-summary-share" href="`+
				pdf+`?download=1" data-share-pdf="`+pdf+`" class="pulsante-contorno">📲 Riepilogo: Condividi / Stampa</a>`)
			if x := b.vai("GET", pdf, nil, nil); x.codice != http.StatusOK {
				t.Errorf("il link della pagina %s: %d", pdf, x.codice)
			}
		}
	}
}
