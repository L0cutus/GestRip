package main

import (
	"bytes"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
)

// Un passo con corpo_multipart manda le parti nell'ordine, con il token dell'ultima pagina al posto di {csrf} e il
// Content-Type con il boundary; i file li genera il banco.
func TestEseguiCorpoMultipart(t *testing.T) {
	var visti []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pagina" {
			_, _ = w.Write([]byte(`<meta name="csrf-token" content="TOK+/=">`))
			return
		}
		tipo, par, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || tipo != "multipart/form-data" {
			t.Errorf("tipo %q", r.Header.Get("Content-Type"))
			return
		}
		mr := multipart.NewReader(r.Body, par["boundary"])
		var parti []string
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			b, _ := io.ReadAll(p)
			x := p.FormName() + "=" + string(b)
			if p.FileName() != "" {
				x = p.FormName() + "@" + p.FileName() + ":" + p.Header.Get("Content-Type") + ":" + string(b[:min(4, len(b))])
			}
			parti = append(parti, x)
		}
		visti = append(visti, strings.Join(parti, "|"))
	}))
	defer s.Close()
	sc := []scenario{{Nome: "a", Passi: []passo{
		{Metodo: "GET", Percorso: "/pagina", Confronta: []string{"codice"}},
		{Metodo: "POST", Percorso: "/logo", Confronta: []string{"codice"}, CorpoMultipart: []parteMultipart{
			{Nome: "_csrf_token", Valore: "{csrf}"}, {Nome: "logo", File: "a.png", Genera: "logo-inventato"}, {Nome: "modalita", Valore: "crop"}}},
	}}}
	rap := eseguiScenariCon(sc, nil, istanza{"standalone", s.URL, s.Client()}, istanza{"go", s.URL, s.Client()}, credenziali{}, "")
	if !rap.ok() {
		t.Fatalf("rapporto = %+v", rap)
	}
	atteso := "_csrf_token=TOK+/=|logo@a.png:image/png:\x89PNG|modalita=crop"
	if !slices.Equal(visti, []string{atteso, atteso}) {
		t.Errorf("parti %q", visti)
	}
	rap = eseguiScenariCon([]scenario{{Nome: "c", Passi: []passo{{Metodo: "POST", Percorso: "/x", Confronta: []string{"codice"},
		CorpoMultipart: []parteMultipart{{Nome: "_csrf_token", Valore: "{csrf}"}}}}}},
		nil, istanza{"standalone", s.URL, s.Client()}, istanza{"go", s.URL, s.Client()}, credenziali{}, "")
	if len(rap.Errori) == 0 {
		t.Error("{csrf} nel modulo senza token non segnalato")
	}
}

// I file generati: due immagini inventate (un PNG 300×180, un JPEG 300×180 con l'orientamento 6), un testo che non è
// un'immagine, un file vuoto e uno oltre gli 8 000 000 di byte del corpo.
func TestGeneratoriDeiModuli(t *testing.T) {
	logo, err := generatori["logo-inventato"].fai()
	if err != nil {
		t.Fatal(err)
	}
	if c, err := png.DecodeConfig(bytes.NewReader(logo)); err != nil || c.Width != latoModuloX || c.Height != latoModuloY {
		t.Errorf("logo inventato: %+v %v", c, err)
	}
	ruotato, _ := generatori["logo-ruotato"].fai()
	if i, ok := sintetiche.LeggiJPEG(ruotato); !ok || i.Larghezza != latoModuloX || i.Altezza != latoModuloY || !i.EXIF || !bytes.Contains(ruotato, sintetiche.TIFF(6)) {
		t.Errorf("logo ruotato: %+v", i)
	}
	testo, _ := generatori["testo"].fai()
	vuoto, _ := generatori["vuoto"].fai()
	grande, _ := generatori["grande"].fai()
	if bytes.HasPrefix(testo, []byte("\x89PNG")) || len(testo) == 0 || len(vuoto) != 0 || len(grande) <= 8_000_000 {
		t.Errorf("testo %d, vuoto %d, grande %d", len(testo), len(vuoto), len(grande))
	}
}

// Le parti di un modulo si controllano alla lettura dello scenario.
func TestLeggiScenarioMultipartRifiuta(t *testing.T) {
	for cosa, j := range map[string]string{
		"con un corpo":       `[{"nome":"a","valore":"b"}],"corpo":"a=b"`,
		"con corpo_base64":   `[{"nome":"a","valore":"b"}],"corpo_base64":"AA=="`,
		"senza nome":         `[{"valore":"b"}]`,
		"file senza genera":  `[{"nome":"logo","file":"a.png"}]`,
		"genera sconosciuto": `[{"nome":"logo","file":"a.png","genera":"foto-vera"}]`,
		"file con valore":    `[{"nome":"logo","file":"a.png","genera":"vuoto","valore":"x"}]`,
		"genera senza file":  `[{"nome":"logo","genera":"vuoto"}]`,
	} {
		sc := `{"nome":"x","passi":[{"metodo":"POST","percorso":"/","confronta":["codice"],"corpo_multipart":` + j + `}]}`
		if _, err := leggiScenario("x.json", strings.NewReader(sc)); err == nil {
			t.Errorf("%s: accettato", cosa)
		}
	}
}

// inventario: ADM-05
// Lo scenario branding-caricamento gira in fondo (cambia il logo, che branding-lettura confronta byte per byte), non
// confronta mai i byte delle immagini dopo un caricamento (il Go disegna con altri byte: scelta tecnica 6 del piano
// T4.15) ma i messaggi, il tipo e le dimensioni; carica le due immagini inventate, un file non immagine, uno vuoto, uno
// troppo grande e un modulo senza file.
func TestScenarioBrandingCaricamento(t *testing.T) {
	ss, err := leggiScenari(filepath.Join("..", "..", "bench", "scenari"))
	if err != nil {
		t.Fatal(err)
	}
	var s *scenario
	for i := range ss {
		if ss[i].Nome == "branding-caricamento" {
			s = &ss[i]
		}
	}
	if s == nil || !s.InFondo || !slices.Equal(s.Inventario, []string{"ADM-05"}) {
		t.Fatalf("scenario: %+v", s)
	}
	var generati []string
	senzaFile := false
	for i, p := range s.Passi {
		if p.SoloGo != "" || p.SoloStandalone != "" || p.Normalizza != "" {
			t.Errorf("passo %d: deve girare uguale sulle due app", i)
		}
		if strings.HasPrefix(p.Percorso, "/branding/") {
			for _, c := range p.Confronta {
				if c == "impronta" || c == "lunghezza" || c == "corpo" {
					t.Errorf("passo %d: %s confronta i byte", i, p.Percorso)
				}
			}
			if !slices.Contains(p.Confronta, "dimensioni") || p.Atteso["dimensioni"] == "" {
				t.Errorf("passo %d: %s senza le dimensioni", i, p.Percorso)
			}
		}
		if p.Percorso == "/settings/logo" {
			file := false
			for _, x := range p.CorpoMultipart {
				if x.File != "" {
					generati, file = append(generati, x.Genera), true
				}
			}
			senzaFile = senzaFile || !file
		}
	}
	slices.Sort(generati)
	if !slices.Equal(generati, []string{"grande", "logo-inventato", "logo-ruotato", "testo", "vuoto"}) || !senzaFile {
		t.Errorf("file caricati %q, senza file %v", generati, senzaFile)
	}
	// Nessuno scenario che non gira in fondo carica un logo.
	for _, x := range ss {
		for _, p := range x.Passi {
			if p.Percorso == "/settings/logo" && !x.InFondo {
				t.Errorf("%s carica il logo e non gira in fondo", x.Nome)
			}
		}
	}
}
