package main

// I passi con un modulo multipart/form-data (slice 171, il caricamento del logo): le parti nell'ordine dello scenario,
// testo o file. Il contenuto di un file lo genera il banco a ogni giro (genera): immagini inventate (forme e colori), un
// testo che non è un'immagine, un file vuoto, uno oltre il limite del corpo; mai byte nel JSON, mai immagini vere.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/textproto"
	"strings"

	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
)

// parteMultipart è una parte del modulo: un testo (valore; {csrf} è il token dell'ultima pagina così com'è) o un file
// (file è il nome che manda il browser, genera il contenuto).
type parteMultipart struct {
	Nome   string `json:"nome"`
	Valore string `json:"valore,omitempty"`
	File   string `json:"file,omitempty"`
	Genera string `json:"genera,omitempty"`
}

// Le dimensioni delle immagini inventate dei moduli.
const (
	latoModuloX = 300
	latoModuloY = 180
	// byteOltreIlLimite è il file «grande»: poco oltre gli 8 000 000 di byte di Plug.Parsers (e del Go), così il resto del
	// corpo dopo il rifiuto è piccolo e tutte e due le app lo leggono prima di rispondere.
	byteOltreIlLimite = 8_050_000
)

// generatori sono i contenuti dei file dei moduli, con il tipo che il browser dichiarerebbe.
var generatori = map[string]struct {
	tipo string
	fai  func() ([]byte, error)
}{
	// Un PNG 300×180 con lo sfondo trasparente, un tondo verde e un quadrato arancio.
	"logo-inventato": {"image/png", logoDelModulo},
	// Un JPEG 300×180 (una sfumatura inventata) con l'orientamento EXIF 6: il logo esce 180×300.
	"logo-ruotato": {"image/jpeg", func() ([]byte, error) {
		return sintetiche.JPEG(sintetiche.Gradiente(latoModuloX, latoModuloY, 7), sintetiche.OpzioniJPEG{Orientamento: 6}), nil
	}},
	"testo":  {"image/png", func() ([]byte, error) { return []byte("questo file non è un'immagine\n"), nil }},
	"vuoto":  {"image/png", func() ([]byte, error) { return nil, nil }},
	"grande": {"image/png", func() ([]byte, error) { return bytes.Repeat([]byte("x"), byteOltreIlLimite), nil }},
}

// logoDelModulo è il PNG inventato di logo-inventato.
func logoDelModulo() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, latoModuloX, latoModuloY))
	for y := range latoModuloY {
		for x := range latoModuloX {
			dx, dy := x-90, y-90
			switch {
			case dx*dx+dy*dy <= 70*70:
				img.Set(x, y, color.NRGBA{R: 20, G: 140, B: 70, A: 255})
			case x >= 180 && x < 270 && y >= 45 && y < 135:
				img.Set(x, y, color.NRGBA{R: 230, G: 120, B: 20, A: 255})
			}
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}

// controllaMultipart controlla le parti di un passo: un nome; un file con un generatore noto e senza valore, un testo
// senza generatore.
func controllaMultipart(parti []parteMultipart) error {
	for i, p := range parti {
		_, noto := generatori[p.Genera]
		switch {
		case p.Nome == "":
			return fmt.Errorf("parte %d senza nome", i)
		case p.File != "" && (!noto || p.Valore != ""):
			return fmt.Errorf("parte %d: un file vuole genera fra quelli del banco e niente valore", i)
		case p.File == "" && p.Genera != "":
			return fmt.Errorf("parte %d: genera senza file", i)
		}
	}
	return nil
}

// corpoMultipart scrive il modulo e dà il corpo e il Content-Type con il boundary.
func corpoMultipart(parti []parteMultipart, token string) ([]byte, string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range parti {
		if p.File == "" {
			if strings.Contains(p.Valore, "{csrf}") && token == "" {
				return nil, "", fmt.Errorf("{csrf} senza una pagina che dia il token")
			}
			if err := w.WriteField(p.Nome, strings.ReplaceAll(p.Valore, "{csrf}", token)); err != nil {
				return nil, "", err
			}
			continue
		}
		g := generatori[p.Genera]
		dati, err := g.fai()
		if err != nil {
			return nil, "", err
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, p.Nome, p.File))
		h.Set("Content-Type", g.tipo)
		parte, err := w.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		if _, err := parte.Write(dati); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return b.Bytes(), w.FormDataContentType(), nil
}
