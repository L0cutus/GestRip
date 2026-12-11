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

// La ricevuta PDF della riga (slice 186, EME-15, EME-19, EME-20), come EmergencyDocumentController.receipt/2 e
// EmergencyDocuments.receipt/3 dello standalone a go-baseline, e i pulsanti delle righe con la D-176. Tutti i dati sono
// inventati.

// Ricevuta del registro contato che si può guastare: load_entry/2 nello standalone solleva su un database guasto.
func (e *emergenzaContata) Ricevuta(ctx context.Context, evento, riga int64) (emergenza.RicevutaLetta, error) {
	if e.guasto {
		return emergenza.RicevutaLetta{}, errors.New("database guasto")
	}
	return e.Registro.Ricevuta(ctx, evento, riga)
}

// conGeneratore sostituisce per il test il generatore della ricevuta (il renderer configurabile dello standalone).
func conGeneratore(t *testing.T, g func(emergenza.RicevutaLetta) ([]byte, error)) {
	t.Helper()
	prima := pdfRicevutaEmergenza
	pdfRicevutaEmergenza = g
	t.Cleanup(func() { pdfRicevutaEmergenza = prima })
}

// inventario: EME-15, EME-19
// GET /emergenza/{evento}/riga/{riga}/ricevuta.pdf per tutto il personale, della riga e del suo storno, a evento chiuso
// e aperto: 200 con application/pdf; charset=utf-8 (put_resp_content_type/2), «inline» o, con ?download= non vuoto,
// «attachment», filename="ricevuta-em-AAAA-NNNN.pdf", no-store, no-referrer, la lunghezza; il PDF è quello della riga
// (numero, descrizione, importi col punto, storno col meno). Gli id come Id.positive/1 («+N», «00N»). Nessuna lettura
// del banner e nessuna riga d'audit.
func TestEmergenzaRicevutaComeLoStandalone(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	chiuso := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Blackout di prova", nil)
	aperto := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	riga := p.riga(t, chiuso, 7, "Anello di prova", 3550, 22, "non_riscosso", "Cliente Prova", nil, "2026-11-20T15:10:00.000000Z")
	storno := p.riga(t, chiuso, 8, "STORNO Anello di prova", -3550, 22, "non_riscosso", "Cliente Prova", riga, "2026-11-20T15:20:00.000000Z")
	inAperto := p.riga(t, aperto, 12345, "Batteria", 500, 10, "pos", nil, nil, "2026-12-02T08:10:00.000000Z")
	audit := contaRighe(t, p.d, `SELECT COUNT(*) FROM eventi_audit`)
	for _, c := range []struct {
		evento, riga int64
		nome         string
		testi        []string
	}{
		{chiuso, riga, "ricevuta-em-2026-0007.pdf", []string{"Bottega di Prova", emergenza.TitoloRicevuta, "7 / 2026", "20/11/2026 16:10",
			"Cliente Prova", "#" + sid(chiuso) + " — inizio 20/11/2026 16:00", "Anello di prova", "29.10 €", "6.40 €", "35.50 €", "non_riscosso"}},
		{chiuso, storno, "ricevuta-em-2026-0008.pdf", []string{"8 / 2026", "STORNO Anello di prova", "-29.10 €", "-6.40 €", "-35.50 €"}},
		{aperto, inAperto, "ricevuta-em-2026-12345.pdf", []string{"12345 / 2026", "Batteria", "4.55 €", "0.45 €", "5.00 €", "IVA 10%", "pos"}},
	} {
		e, r := sid(c.evento), sid(c.riga)
		for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
			for percorso, disp := range map[string]string{
				"/emergenza/" + e + "/riga/" + r + "/ricevuta.pdf":                      "inline",
				"/emergenza/+" + e + "/riga/00" + r + "/ricevuta.pdf":                   "inline",
				"/emergenza/00" + e + "/riga/%2B" + r + "/ricevuta.pdf":                 "inline",
				"/emergenza/" + e + "/riga/" + r + "/ricevuta.pdf?download=":            "inline",
				"/emergenza/" + e + "/riga/" + r + "/ricevuta.pdf?download=1":           "attachment",
				"/emergenza/" + e + "/riga/" + r + "/ricevuta.pdf?download=0":           "attachment",
				"/emergenza/" + e + "/riga/" + r + "/ricevuta.pdf?download=1&download=": "inline",
			} {
				p.reg.letture = 0
				x := b.vai("GET", percorso, nil, nil)
				if x.codice != http.StatusOK || x.h.Get("Content-Type") != "application/pdf; charset=utf-8" ||
					x.h.Get("Content-Disposition") != disp+`; filename="`+c.nome+`"` || x.h.Get("Cache-Control") != "no-store" ||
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
		t.Errorf("righe d'audit per una ricevuta: %d → %d", audit, n)
	}
}

// inventario: EME-15, EME-19
// Ogni rifiuto della ricevuta è lo stesso 404 «Documento non disponibile.» senza Content-Type: la riga di un altro
// evento (load_entry/2 cerca la riga con l'evento), una riga o un evento che non ci sono, un id di riga o di evento che
// non è un intero positivo (anche oltre int64), il generatore che fallisce o che non dà un PDF («%PDF-»). Chi non è
// entrato va a /login; un database guasto è il 500.
func TestEmergenzaRicevutaNonDisponibile(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	altro := p.evento(t, "2026-11-01T08:00:00.000000Z", "2026-11-01T09:00:00.000000Z", "Altro", nil)
	riga := p.riga(t, ev, 1, "Batteria", 500, 22, "contanti", nil, nil, "2026-11-20T15:10:00.000000Z")
	diAltro := p.riga(t, altro, 2, "Cinturino", 900, 22, "pos", nil, nil, "2026-11-01T08:10:00.000000Z")
	e, r := sid(ev), sid(riga)
	var percorsi []string
	percorsi = append(percorsi, "/emergenza/"+e+"/riga/"+sid(diAltro)+"/ricevuta.pdf", "/emergenza/"+sid(altro)+"/riga/"+r+"/ricevuta.pdf",
		"/emergenza/"+e+"/riga/"+sid(diAltro+100)+"/ricevuta.pdf", "/emergenza/"+sid(ev+100)+"/riga/"+r+"/ricevuta.pdf")
	for _, id := range []string{"mai", "0", "-1", "-" + r, "1.5", "%20" + r, r + "%20", "9223372036854775808", "99999999999999999999", "1e1", "0x1"} {
		percorsi = append(percorsi, "/emergenza/"+e+"/riga/"+id+"/ricevuta.pdf", "/emergenza/"+id+"/riga/"+r+"/ricevuta.pdf")
	}
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		for _, percorso := range percorsi {
			documentoNegato(t, percorso, b.vai("GET", percorso, nil, nil))
			documentoNegato(t, percorso+"?download=1", b.vai("GET", percorso+"?download=1", nil, nil))
		}
	}
	b := titolareDentro(t, p.h)
	buona := "/emergenza/" + e + "/riga/" + r + "/ricevuta.pdf"
	for nome, g := range map[string]func(emergenza.RicevutaLetta) ([]byte, error){
		"generatore guasto":   func(emergenza.RicevutaLetta) ([]byte, error) { return nil, errors.New("guasto") },
		"non un PDF":          func(emergenza.RicevutaLetta) ([]byte, error) { return []byte("<html>"), nil },
		"vuoto":               func(emergenza.RicevutaLetta) ([]byte, error) { return nil, nil },
		"%PDF senza trattino": func(emergenza.RicevutaLetta) ([]byte, error) { return []byte("%PDF1.4"), nil },
	} {
		conGeneratore(t, g)
		documentoNegato(t, nome, b.vai("GET", buona, nil, nil))
	}
	conGeneratore(t, func(emergenza.RicevutaLetta) ([]byte, error) { return []byte("%PDF-finto"), nil })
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

// inventario: EME-15, EME-20
// Con la rotta vera (senza rotte di prova) ogni riga ha «📄 Ricevuta» (in una nuova scheda) e «📲 Condividi / Stampa»
// (data-share-pdf con il PDF, il link di ripiego con ?download=1), anche lo storno; a evento chiuso i due pulsanti
// restano (D-176: lo standalone li nasconde), mentre storno ed eliminazione no.
func TestEmergenzaPulsantiDellaRicevuta(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	chiuso := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	aperto := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	riga := p.riga(t, chiuso, 1, "Batteria", 500, 22, "contanti", nil, nil, "2026-11-20T15:10:00.000000Z")
	storno := p.riga(t, chiuso, 2, "STORNO Batteria", -500, 22, "contanti", nil, riga, "2026-11-20T15:20:00.000000Z")
	inAperto := p.riga(t, aperto, 3, "Cinturino", 900, 22, "pos", nil, nil, "2026-12-02T08:10:00.000000Z")
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		for _, c := range [][2]int64{{chiuso, riga}, {chiuso, storno}, {aperto, inAperto}} {
			e, r := sid(c[0]), sid(c[1])
			pagina := b.vai("GET", "/emergenza/"+e, nil, nil)
			pdf := "/emergenza/" + e + "/riga/" + r + "/ricevuta.pdf"
			contiene(t, "riga "+r, pagina.corpo, `<div class="emergenza-riga-azioni"><a id="emergency-entry-`+r+`-receipt" href="`+pdf+
				`" target="_blank" class="pulsante-contorno">📄 Ricevuta</a> <a id="emergency-entry-`+r+`-share" href="`+pdf+
				`?download=1" data-share-pdf="`+pdf+`" class="pulsante-contorno">📲 Condividi / Stampa</a></div>`)
			if x := b.vai("GET", pdf, nil, nil); x.codice != http.StatusOK {
				t.Errorf("il link della pagina %s: %d", pdf, x.codice)
			}
		}
		chiusa := b.vai("GET", "/emergenza/"+sid(chiuso), nil, nil).corpo
		nonContiene(t, "evento chiuso", chiusa, `-reverse"`, `-delete"`)
	}
}
