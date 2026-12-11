package web

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/pdf/lettura"
	"github.com/L0cutus/gestrip/internal/stampe"
)

// Il pacchetto dell'evento (slice 188, EME-17, EME-19, EME-20), come EmergencyDocumentController.package/2,
// EmergencyDocuments.package/2 e PdfAttachment.embed/4 dello standalone a go-baseline: il riepilogo con dentro il CSV,
// da una sola lettura. Tutti i dati sono inventati.

// inventario: EME-17, EME-19
// GET /emergenza/{evento}/pacchetto.pdf per tutto il personale, a evento chiuso e aperto: 200 con application/pdf;
// charset=utf-8, «inline» o, con ?download= non vuoto, «attachment», filename="pacchetto-evento-<id>.pdf", no-store,
// no-referrer, la lunghezza. Il pacchetto comincia con i byte del riepilogo, ha il titolo del riepilogo nell'ultimo
// trailer e un solo allegato: «evento-<id>.csv», text/csv, «Corrispettivi emergenza CSV (trasmissione AdE)», con i
// byte del CSV scaricato. Nessuna lettura del banner e nessuna riga d'audit.
func TestEmergenzaPacchettoComeLoStandalone(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	chiuso := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Blackout di prova", "RT-PROVA-9")
	aperto := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	riga := p.riga(t, chiuso, 7, "Anello; \"di\" prova", 3550, 22, "non_riscosso", "Cliente Prova", nil, "2026-11-20T15:10:00.000000Z")
	p.riga(t, chiuso, 8, "STORNO Anello di prova", -3550, 22, "non_riscosso", "Cliente Prova", riga, "2026-11-20T15:20:00.000000Z")
	p.riga(t, chiuso, 9, "Batteria", 500, 10, "pos", nil, nil, "2026-11-20T15:30:00.000000Z")
	p.riga(t, aperto, 12345, "Cinturino", 900, 22, "pos", nil, nil, "2026-12-02T08:10:00.000000Z")
	audit := contaRighe(t, p.d, `SELECT COUNT(*) FROM eventi_audit`)
	for _, ev := range []int64{chiuso, aperto} {
		e := sid(ev)
		nome := "pacchetto-evento-" + e + ".pdf"
		for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
			csv := b.vai("GET", "/emergenza/"+e+"/export.csv", nil, nil)
			riepilogo := b.vai("GET", "/emergenza/"+e+"/cumulativo.pdf", nil, nil)
			if csv.codice != http.StatusOK || riepilogo.codice != http.StatusOK {
				t.Fatalf("CSV %d, riepilogo %d", csv.codice, riepilogo.codice)
			}
			for percorso, disp := range map[string]string{
				"/emergenza/" + e + "/pacchetto.pdf":                      "inline",
				"/emergenza/%2B" + e + "/pacchetto.pdf":                   "inline",
				"/emergenza/00" + e + "/pacchetto.pdf":                    "inline",
				"/emergenza/" + e + "/pacchetto.pdf?download=":            "inline",
				"/emergenza/" + e + "/pacchetto.pdf?download=1":           "attachment",
				"/emergenza/" + e + "/pacchetto.pdf?download=1&download=": "inline",
			} {
				p.reg.letture = 0
				x := b.vai("GET", percorso, nil, nil)
				if x.codice != http.StatusOK || x.h.Get("Content-Type") != "application/pdf; charset=utf-8" ||
					x.h.Get("Content-Disposition") != disp+`; filename="`+nome+`"` || x.h.Get("Cache-Control") != "no-store" ||
					x.h.Get("Referrer-Policy") != "no-referrer" || x.h.Get("Content-Length") != strconv.Itoa(len(x.corpo)) {
					t.Errorf("%s: %d %v", percorso, x.codice, x.h)
					continue
				}
				// Il motore dà sempre gli stessi byte per gli stessi dati: il pacchetto comincia con il riepilogo scaricato.
				if !strings.HasPrefix(x.corpo, riepilogo.corpo) || len(x.corpo) <= len(riepilogo.corpo) {
					t.Errorf("%s: il pacchetto non comincia con i byte del riepilogo", percorso)
				}
				if prima, err := lettura.Precedente([]byte(x.corpo)); err != nil || string(prima) != riepilogo.corpo {
					t.Errorf("%s: il documento prima dell'aggiornamento non è il riepilogo: %v", percorso, err)
				}
				if tt, err := lettura.Titolo([]byte(x.corpo)); err != nil || tt != "Riepilogo evento emergenza #"+e {
					t.Errorf("%s: titolo %q, %v", percorso, tt, err)
				}
				aa, err := lettura.Allegati([]byte(x.corpo))
				if err != nil || len(aa) != 1 || aa[0].Nome != "evento-"+e+".csv" || aa[0].NomeUnicode != "evento-"+e+".csv" ||
					aa[0].Descrizione != "Corrispettivi emergenza CSV (trasmissione AdE)" || aa[0].Tipo != "text/csv" ||
					aa[0].Dimensione != int64(len(csv.corpo)) || string(aa[0].Dati) != csv.corpo {
					t.Errorf("%s: allegati %+v, %v (CSV %q)", percorso, aa, err, csv.corpo)
				}
				if p.reg.letture != 0 {
					t.Errorf("%s: %d letture del banner", percorso, p.reg.letture)
				}
			}
		}
	}
	if n := contaRighe(t, p.d, `SELECT COUNT(*) FROM eventi_audit`); n != audit {
		t.Errorf("righe d'audit per un pacchetto: %d → %d", audit, n)
	}
}

// inventario: EME-17
// Una sola lettura (load/1 una volta, csv_bytes/1 sulle stesse righe): una riga scritta mentre il riepilogo si stampa
// non entra né nella pagina né nel CSV allegato, che restano uguali fra loro; il CSV scaricato dopo la vede.
func TestEmergenzaPacchettoUnaSolaLettura(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	p.riga(t, ev, 1, "Prima riga", 1000, 22, "contanti", nil, nil, "2026-12-02T08:10:00.000000Z")
	scritte := 0
	conGeneratoreRiepilogo(t, func(x emergenza.RiepilogoLetto) ([]byte, error) {
		scritte++
		p.riga(t, ev, int64(1+scritte), "Riga scritta durante la stampa", 2000, 22, "pos", nil, nil, "2026-12-02T08:20:00.000000Z")
		return stampe.RiepilogoEmergenza(x)
	})
	b := titolareDentro(t, p.h)
	x := b.vai("GET", "/emergenza/"+sid(ev)+"/pacchetto.pdf", nil, nil)
	if x.codice != http.StatusOK || scritte != 1 {
		t.Fatalf("pacchetto %d, %d stampe", x.codice, scritte)
	}
	aa, err := lettura.Allegati([]byte(x.corpo))
	if err != nil || len(aa) != 1 {
		t.Fatalf("allegati %v, %v", aa, err)
	}
	if bytes.Contains(aa[0].Dati, []byte("durante la stampa")) || !bytes.Contains(aa[0].Dati, []byte("Prima riga")) ||
		bytes.Count(aa[0].Dati, []byte("\r\n")) != 2 {
		t.Errorf("il CSV allegato non è quello della lettura del riepilogo: %q", aa[0].Dati)
	}
	d, err := lettura.Leggi([]byte(x.corpo))
	if err != nil {
		t.Fatal(err)
	}
	if testo := lettura.TestoNormalizzato(d); strings.Contains(testo, "durante la stampa") || !strings.Contains(testo, "Righe registrate 1") {
		t.Errorf("la pagina non è quella della lettura: %q", testo)
	}
	if csv := b.vai("GET", "/emergenza/"+sid(ev)+"/export.csv", nil, nil); !strings.Contains(csv.corpo, "durante la stampa") {
		t.Errorf("il CSV dopo non vede la riga scritta: %q", csv.corpo)
	}
}

// inventario: EME-17, EME-19
// Ogni rifiuto del pacchetto è lo stesso 404 «Documento non disponibile.» senza Content-Type: un evento che non c'è,
// un id che non è un intero positivo, il generatore che fallisce o che non dà un PDF, e il pacchetto impossibile (rifiuto
// chiuso): un PDF il cui startxref non porta a una tabella «xref» (come una xref a flusso), cifrato, con /Names già
// nel catalogo, o che comincia con «%PDF-» e basta (il riepilogo lo consegnerebbe). Chi non è entrato va a /login; un database guasto è il 500.
func TestEmergenzaPacchettoNonDisponibile(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	e := sid(ev)
	percorsi := []string{"/emergenza/" + sid(ev+100) + "/pacchetto.pdf"}
	for _, id := range []string{"mai", "0", "-1", "-" + e, "1.5", "%20" + e, e + "%20", "9223372036854775808", "99999999999999999999", "1e1", "0x1"} {
		percorsi = append(percorsi, "/emergenza/"+id+"/pacchetto.pdf")
	}
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		for _, percorso := range percorsi {
			documentoNegato(t, percorso, b.vai("GET", percorso, nil, nil))
			documentoNegato(t, percorso+"?download=1", b.vai("GET", percorso+"?download=1", nil, nil))
		}
	}
	b := titolareDentro(t, p.h)
	buona := "/emergenza/" + e + "/pacchetto.pdf"
	vero := func(x emergenza.RiepilogoLetto) []byte {
		v, err := stampe.RiepilogoEmergenza(x)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for nome, g := range map[string]func(emergenza.RiepilogoLetto) ([]byte, error){
		"generatore guasto":   func(emergenza.RiepilogoLetto) ([]byte, error) { return nil, errDocumentoEmergenza },
		"non un PDF":          func(emergenza.RiepilogoLetto) ([]byte, error) { return []byte("<html>"), nil },
		"vuoto":               func(emergenza.RiepilogoLetto) ([]byte, error) { return nil, nil },
		"%PDF senza trattino": func(emergenza.RiepilogoLetto) ([]byte, error) { return []byte("%PDF1.4"), nil },
		"solo %PDF-":          func(emergenza.RiepilogoLetto) ([]byte, error) { return []byte("%PDF-finto"), nil },
		"cifrato": func(x emergenza.RiepilogoLetto) ([]byte, error) {
			return bytes.Replace(vero(x), []byte("/Root 1 0 R"), []byte("/Encrypt 9 0 R /Root 1 0 R"), 1), nil
		},
		"catalogo con /Names": func(x emergenza.RiepilogoLetto) ([]byte, error) {
			return bytes.Replace(vero(x), []byte("/Pages 2 0 R\n>>"), []byte("/Pages 2 0 R /Names 2 0 R\n>>"), 1), nil
		},
		"startxref che non porta a una xref": func(x emergenza.RiepilogoLetto) ([]byte, error) {
			v := vero(x)
			i := bytes.LastIndex(v, []byte("xref\n0 "))
			return append(v[:i:i], []byte("startxref\n"+strconv.Itoa(i-1)+"\n%%EOF\n")...), nil
		},
	} {
		conGeneratoreRiepilogo(t, g)
		documentoNegato(t, nome, b.vai("GET", buona, nil, nil))
		documentoNegato(t, nome+" ?download=1", b.vai("GET", buona+"?download=1", nil, nil))
	}
	if x := nuovoBrowser(t, p.h).vai("GET", buona, nil, nil); !redirectA(x, "/login") {
		t.Errorf("senza accesso: %d %q", x.codice, x.location)
	}
	p.reg.guasto = true
	if x := b.vai("GET", buona, nil, nil); x.codice != http.StatusInternalServerError {
		t.Errorf("database guasto: %d %q", x.codice, x.corpo)
	}
}

// inventario: EME-03, EME-04, EME-17, EME-20
// Con la rotta vera la sezione «📦 Documenti dell'evento» ha «📦 Pacchetto completo (firma)» (sempre ?download=1) e
// «📲 Pacchetto: Condividi / Stampa» (data-share-pdf con il PDF, il ripiego con ?download=1) e la frase del pacchetto, a
// evento aperto e chiuso; lo storico ha «Pacchetto · CSV»; i link rispondono.
func TestEmergenzaPulsantiDelPacchetto(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	chiuso := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	aperto := p.evento(t, "2026-12-02T08:00:00.000000Z", nil, "Aperto", nil)
	for _, b := range []*browser{titolareDentro(t, p.h), dipendenteDentro(t, p.h)} {
		e := "/emergenza/" + sid(chiuso)
		contiene(t, "storico", b.vai("GET", "/emergenza", nil, nil).corpo,
			`<p class="emergenza-link"><a href="`+e+`/pacchetto.pdf?download=1">Pacchetto</a> · <a href="`+e+`/export.csv">CSV</a></p>`)
		for _, ev := range []int64{chiuso, aperto} {
			e := "/emergenza/" + sid(ev)
			pagina := b.vai("GET", e, nil, nil)
			contiene(t, "evento "+e, pagina.corpo, `<div class="emergenza-documenti"><a id="emergency-package" href="`+e+
				`/pacchetto.pdf?download=1" class="pulsante emergenza-pulsante">📦 Pacchetto completo (firma)</a> <a id="emergency-package-share" href="`+
				e+`/pacchetto.pdf?download=1" data-share-pdf="`+e+`/pacchetto.pdf" class="pulsante-contorno">📲 Pacchetto: Condividi / Stampa</a> `,
				"Il pacchetto è un PDF con il CSV allegato: scaricalo, firmalo (firma digitale + marca temporale) e trasmettilo.")
			for _, q := range []string{"", "?download=1"} {
				if x := b.vai("GET", e+"/pacchetto.pdf"+q, nil, nil); x.codice != http.StatusOK {
					t.Errorf("il link della pagina %s/pacchetto.pdf%s: %d", e, q, x.codice)
				}
			}
		}
	}
}
