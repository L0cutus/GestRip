package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/stampe"
)

// Dati inventati: un documento di cortesia vero, fatto da stampe, con un QR verso un link sintetico.
const (
	pubblicoPDFBrowser = "https://negozio.esempio.test"
	tokenPDFBrowser    = "SINTETICO-banco-browser-xxxxxxxxxxxxxxxxxxx"
)

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func pdfDiProva(t *testing.T) []byte {
	t.Helper()
	b, err := stampe.DocumentoCortesia(stampe.Cortesia{Anno: 2021, Numero: 1, DataVendita: "2021-04-12", Canale: "Sito",
		Descrizione: "Anello inventato", MesiGaranzia: 12, GaranziaAl: "2022-04-12", Condizioni: "Condizioni inventate.",
		AcquirenteNome: "Acquirente Inventato", VenditoreNome: "Negozio Inventato"},
		stampe.NuovoQRCortesia(pubblicoPDFBrowser, tokenPDFBrowser))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// inventario: VEN-20
// espandiPDF (slice 157): il PDF in base64 di «scarica:pdf» diventa formato, testo e QR (uguale al link mostrato, dalla sua
// impronta); i due campi grezzi spariscono; il token non è in nessun valore. Con l'impronta di un altro link il QR dice solo
// la forma; un «:pdf» che non è base64 o non è un PDF dà «(non un PDF)»; un'impronta senza PDF sparisce; gli altri campi
// restano com'erano.
func TestEspandiPDFDelBrowser(t *testing.T) {
	b := pdfDiProva(t)
	link := pubblicoPDFBrowser + stampe.PercorsoQR + tokenPDFBrowser
	m := map[string]string{"scarica:pdf": base64.StdEncoding.EncodeToString(b), "scarica:pdf-link": sha256Hex(link),
		"altro:pdf": base64.StdEncoding.EncodeToString(b), "altro:pdf-link": sha256Hex("https://altro.test/w/x"),
		"rotto:pdf": "%%%", "testo:pdf": base64.StdEncoding.EncodeToString([]byte("<html>")),
		"sola:pdf-link": sha256Hex(link), "scarica.codice": "200"}
	espandiPDF(m)
	if m["scarica:pdf:qr"] != qrUgualeAlLink {
		t.Errorf("qr: %q", m["scarica:pdf:qr"])
	}
	if m["scarica:pdf:formato"] != valorePDF(string(b), campoPDFFormato) || m["scarica:pdf:formato"] == nonUnPDF {
		t.Errorf("formato: %q", m["scarica:pdf:formato"])
	}
	if m["scarica:pdf:testo"] != valorePDF(string(b), campoPDFTesto) || !strings.Contains(m["scarica:pdf:testo"], "Anello inventato") {
		t.Errorf("testo: %q", m["scarica:pdf:testo"])
	}
	if want := "<origine>/w/<token di 43> " + qrDiversoDalLink; m["altro:pdf:qr"] != want {
		t.Errorf("altro: %q, atteso %q", m["altro:pdf:qr"], want)
	}
	for _, k := range []string{"rotto:pdf", "testo:pdf"} {
		for _, c := range []string{":formato", ":testo", ":qr"} {
			if m[k+c] != nonUnPDF {
				t.Errorf("%s%s: %q", k, c, m[k+c])
			}
		}
	}
	for _, k := range []string{"scarica:pdf", "scarica:pdf-link", "altro:pdf", "altro:pdf-link", "rotto:pdf", "testo:pdf", "sola:pdf-link"} {
		if _, c := m[k]; c {
			t.Errorf("%s non tolto", k)
		}
	}
	if m["scarica.codice"] != "200" || len(m) != 1+4*3 {
		t.Errorf("campi: %v", m)
	}
	for k, v := range m {
		if strings.Contains(v, tokenPDFBrowser) || strings.Contains(k, tokenPDFBrowser) {
			t.Errorf("%s: il token nel valore", k)
		}
	}
}

// inventario: VEN-20
// qrRispettoAlLink: un QR che non è un link /w/ non dice nulla del suo testo; senza impronta non è mai «uguale».
func TestQRRispettoAlLink(t *testing.T) {
	for _, c := range []struct{ q, impronta, atteso string }{
		{"https://a.test/w/abc", sha256Hex("https://a.test/w/abc"), qrUgualeAlLink},
		{"https://a.test/w/abc", "", "<origine>/w/<token di 3> " + qrDiversoDalLink},
		{"", "", qrDiversoDalLink},
		{"testo qualunque segreto", sha256Hex("altro"), qrDiversoDalLink},
		{"https://a.test/w/abc/current", sha256Hex("x"), qrDiversoDalLink},
	} {
		if got := qrRispettoAlLink(c.q, c.impronta); got != c.atteso {
			t.Errorf("%q %q: %q, atteso %q", c.q, c.impronta, got, c.atteso)
		}
	}
}

// inventario: VEN-20
// leggiUscitaBrowser espande i PDF di ogni scenario e vista.
func TestUscitaBrowserEspandeIPDF(t *testing.T) {
	b := pdfDiProva(t)
	link := pubblicoPDFBrowser + stampe.PercorsoQR + tokenPDFBrowser
	j := `{"osservazioni":{"go":{"vendite-pdf":{"desktop":{"s:pdf":"` + base64.StdEncoding.EncodeToString(b) + `","s:pdf-link":"` +
		sha256Hex(link) + `"}}}}}`
	u, err := leggiUscitaBrowser(strings.NewReader(j))
	if err != nil {
		t.Fatal(err)
	}
	m := u.Osservazioni["go"]["vendite-pdf"]["desktop"]
	if m["s:pdf:qr"] != qrUgualeAlLink || m["s:pdf"] != "" || len(m) != 3 {
		t.Errorf("%v", m)
	}
}

// inventario: VEN-20
// venditePDF in banco.mjs ha il link ancora valido (120 mesi di garanzia) e prende il link mostrato dal TESTO del riquadro (come formaLink della 152), non dall'href: lo
// standalone ha nell'href solo «/w/<token>», quindi con l'href il suo QR non sarebbe mai «= link mostrato».
func TestVenditePDFLeggeIlLinkDalTesto(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("browser", "banco.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, "async function venditePDF(")
	if i < 0 {
		t.Fatal("venditePDF non trovata")
	}
	f := s[i:]
	if j := strings.Index(f[1:], "\nasync function "); j >= 0 {
		f = f[:j+1]
	}
	m := regexp.MustCompile(`(?s)const linkMostrato = async p => \{(.*?)\n  \};`).FindStringSubmatch(f)
	if m == nil {
		t.Fatal("linkMostrato non trovata in venditePDF")
	}
	if !strings.Contains(m[1], `innerText()`) || !strings.Contains(m[1], `/^Link mostrato una volta: (\S+)$/`) ||
		strings.Contains(m[1], "href") {
		t.Errorf("linkMostrato non legge il testo del riquadro:%s", m[1])
	}
	// Il link scade a fine garanzia + 24 mesi: con la vendita del 2021 servono i 120 mesi (s157a, 12 mesi: link scaduto).
	if !strings.Contains(f, "fill('2021-04-12')") || !strings.Contains(f, "#sale_warranty_months').fill('120')") {
		t.Error("venditePDF: data o mesi di garanzia")
	}
	// Il testo del riquadro del Go è proprio l'indirizzo intero.
	if !regexp.MustCompile(`^Link mostrato una volta: (\S+)$`).MatchString("Link mostrato una volta: https://h.test/w/" + tokenPDFBrowser) {
		t.Error("la forma del testo")
	}
}
