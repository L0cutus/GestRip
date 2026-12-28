package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/imaging"
)

type normalizzatore struct{}

func (normalizzatore) Normalizza(_ context.Context, in []byte) ([]byte, error) {
	return imaging.Normalizza(in)
}

// ReadDir dà un ordine stabile. Il nome sorgente non finisce nelle schede.
func leggiFoto(dir string) ([]string, error) {
	voci, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var foto []string
	for _, v := range voci {
		if v.Type().IsRegular() && buste.EstensioneAmmessa(v.Name()) {
			foto = append(foto, filepath.Join(dir, v.Name()))
		}
	}
	if len(foto) == 0 {
		return nil, errors.New("nessuna foto JPEG, PNG o WebP nella cartella")
	}
	return foto, nil
}

func disegna(dir string) error {
	for i := solitario; i <= cerchi; i++ {
		m := disegno(i)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, m, &jpeg.Options{Quality: 94}); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d.jpg", i)), buf.Bytes(), 0600); err != nil {
			return err
		}
	}
	return nil
}

var (
	oro    = color.RGBA{224, 166, 69, 255}
	ombra  = color.RGBA{125, 75, 37, 255}
	luce   = color.RGBA{255, 232, 164, 255}
	bianco = color.RGBA{255, 251, 238, 255}
	blu    = color.RGBA{21, 49, 78, 255}
	acqua  = color.RGBA{52, 172, 168, 255}
)

type tela struct{ *image.RGBA }

func (m tela) disco(x, y, r int, c color.RGBA) {
	for j := -r; j <= r; j++ {
		dx := int(math.Sqrt(float64(r*r - j*j)))
		for i := -dx; i <= dx; i++ {
			m.SetRGBA(x+i, y+j, c)
		}
	}
}

func (m tela) linea(x, y, u, v, r int, c color.RGBA) {
	n := max(1, abs(u-x), abs(v-y))
	for i := 0; i <= n; i++ {
		m.disco(x+(u-x)*i/n, y+(v-y)*i/n, r, c)
	}
}

func abs(n int) int { return max(n, -n) }

func ellisse(x, y, a, b int, t float64) (int, int) {
	return x + int(math.Round(float64(a)*math.Cos(t))), y + int(math.Round(float64(b)*math.Sin(t)))
}

func (m tela) anello(x, y, a, b, r int) {
	bordo := func(spessore, quota int, c color.RGBA) {
		for i := range 720 {
			t := float64(i) * math.Pi / 360
			u, v := ellisse(x, y-quota, a, b, t)
			m.disco(u, v, spessore, c)
		}
	}
	bordo(r, 0, ombra)
	bordo(r-2, 1, oro)
	bordo(max(1, r/4), max(2, r/2), luce)
}

func (m tela) gemma(x, y, r int, c color.RGBA) {
	m.disco(x, y, r+5, ombra)
	m.disco(x, y, r+3, luce)
	m.disco(x, y, r, c)
	for i := range 8 {
		t := float64(i) * math.Pi / 4
		u, v := ellisse(x, y, r, r, t)
		a, b := ellisse(x, y, r/2, r/2, t+math.Pi/8)
		m.linea(u, v, a, b, 1, luce)
		u, v = ellisse(x, y, r, r, t+math.Pi/4)
		m.linea(u, v, a, b, 1, luce)
	}
	m.disco(x-r/3, y-r/3, r/7, bianco)
}

func disegno(tipo int) *image.RGBA {
	m := tela{image.NewRGBA(image.Rect(0, 0, 480, 400))}
	sfondo := []color.RGBA{{27, 55, 64, 255}, {244, 229, 206, 255}, {61, 46, 74, 255}}[tipo%3]
	draw.Draw(m, m.Bounds(), image.NewUniform(sfondo), image.Point{}, draw.Src)
	switch tipo {
	case solitario:
		m.anello(240, 225, 108, 104, 13)
		m.gemma(240, 111, 51, blu)
	case fede:
		m.anello(240, 210, 138, 88, 22)
		m.anello(240, 193, 138, 88, 5)
	case bracciale:
		m.anello(240, 200, 170, 113, 13)
		m.anello(240, 200, 149, 92, 6)
		for i := -2; i <= 2; i++ {
			x, y := ellisse(240, 200, 160, 103, math.Pi/2+float64(i)*0.23)
			m.gemma(x, y, 11, acqua)
		}
	case catena:
		for i := range 18 {
			t := float64(i) * math.Pi / 9
			x, y := ellisse(240, 200, 165, 124, t)
			m.anello(x, y, 24, 24, 5)
		}
	case collana, perle:
		m.anello(240, 108, 153, 146, 4)
		if tipo == collana {
			m.anello(240, 270, 10, 19, 4)
			m.gemma(240, 318, 38, acqua)
		} else {
			for i := range 36 {
				x, y := ellisse(240, 108, 153, 146, float64(i)*math.Pi/18)
				m.disco(x, y, 13, luce)
				m.disco(x-2, y-2, 10, bianco)
			}
		}
	case cerchi, pendenti:
		for _, x := range []int{135, 345} {
			if tipo == cerchi {
				m.anello(x, 207, 70, 105, 10)
				m.disco(x, 100, 16, luce)
			} else {
				m.gemma(x, 106, 23, acqua)
				m.anello(x, 167, 10, 37, 5)
				m.gemma(x, 249, 50, acqua)
			}
		}
	case orologio, cronografo:
		quadrante, cinturino := bianco, ombra
		if tipo == cronografo {
			quadrante, cinturino = blu, blu
		}
		m.linea(240, 44, 240, 356, 52, cinturino)
		for _, x := range []int{201, 279} {
			m.linea(x, 14, x, 386, 1, luce)
		}
		m.disco(357, 200, 13, oro)
		m.disco(240, 200, 116, luce)
		m.disco(240, 200, 107, quadrante)
		for i := range 12 {
			t := float64(i) * math.Pi / 6
			x, y := ellisse(240, 200, 94, 94, t)
			m.disco(x, y, 4, oro)
		}
		if tipo == cronografo {
			for _, x := range []int{198, 282} {
				m.anello(x, 235, 23, 23, 4)
				m.linea(x, 235, x+8, 224, 1, bianco)
			}
		}
		m.linea(240, 200, 190, 169, 5, oro)
		m.linea(240, 200, 308, 156, 3, oro)
		m.disco(240, 200, 8, acqua)
	}
	return m.RGBA
}

// Un tratto di fantasia sul riquadro di ritiro.
func firma(id int64) (string, error) {
	m := tela{image.NewRGBA(image.Rect(0, 0, 300, 100))}
	for x := 20; x < 280; x++ {
		y := 50 + int(30*math.Sin(float64(x)/float64(8+id%7))*math.Sin(float64(x)/86))
		m.disco(x, y, 2, blu)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, m); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
