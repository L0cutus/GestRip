package imaging

// Il logo del negozio e le due icone dell'app (slice 171, ADM-05): priv/render_branding.py dello standalone
// (go-baseline), che Branding.replace/3 fa girare con 512 MB di spazio d'indirizzi e 8 s di CPU. Da un'immagine
// ferma (JPEG, PNG o WebP riconosciuti dai byte, un solo fotogramma, fino a MaxByteMarchio e MaxPixelMarchio),
// raddrizzata secondo l'EXIF e portata in RGBA:
//   - il logo: tutta l'immagine, alle sue dimensioni, piatta su bianco, JPEG qualità QualitaLogo;
//   - le icone PNG di LatoIcona192 e LatoIcona512 in una delle quattro modalità (render_icon), con il colore di
//     sfondo e il margine in percento (0…MargineMassimoMarchio): «stira» piatta e stirata al quadrato (il margine non
//     conta); «crop» il quadrato centrale piatto, portato al lato interno e messo al centro su sfondo pieno; le due
//     «centrato» l'immagine intera nel riquadro del lato interno (mai ingrandita, come thumbnail), al centro su sfondo
//     pieno o su sfondo trasparente.
//
// Scelta tecnica 6 del piano T4.15 (nessuna D): ridimensionamento CatmullRom al posto del Lanczos di Pillow, PNG e
// JPEG della libreria standard; i byte non sono quelli dello standalone, restano formato, dimensioni, trasparenza
// (solo in centrato_trasparente), sfondo agli angoli e posizione dell'immagine nell'icona (± 1 px).
//
// In produzione si chiama sempre attraverso Lavoratore.Marchio (il processo figlio con i limiti), mai in un processo
// che serve le pagine: decodifica immagini di chiunque.

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// I limiti e i valori di render_branding.py.
const (
	// MaxByteMarchio è il file più grande (os.stat: 0 < st_size <= 8 MiB).
	MaxByteMarchio = 8 * 1024 * 1024
	// MaxPixelMarchio è Image.MAX_IMAGE_PIXELS con DecompressionBombWarning come errore: oltre si rifiuta.
	MaxPixelMarchio = 16_000_000
	// MargineMassimoMarchio è il margine più grande, in percento (max(0, min(30, margine))).
	MargineMassimoMarchio = 30
	// QualitaLogo è la qualità del logo JPEG.
	QualitaLogo = 90
	// LatoMassimoLogo è il lato più lungo del logo JPEG: JPEG_MAX_DIMENSION di libjpeg, con cui Pillow non salva oltre
	// (l'encoder di Go arriverebbe a 65535). inventario: ADM-05
	LatoMassimoLogo = 65500
	// I lati delle due icone.
	LatoIcona192 = 192
	LatoIcona512 = 512
)

// Le quattro modalità delle icone (MODES dello script, @modes di Branding).
const (
	ModalitaCentratoSfondo      = "centrato_sfondo"
	ModalitaCentratoTrasparente = "centrato_trasparente"
	ModalitaRitaglio            = "crop"
	ModalitaStira               = "stira"
)

// ModalitaMarchio sono le modalità nell'ordine del modulo dello standalone (logo_modes/0).
var ModalitaMarchio = []string{ModalitaCentratoSfondo, ModalitaCentratoTrasparente, ModalitaRitaglio, ModalitaStira}

// reSfondo è il colore che lo script accetta (re.fullmatch(r"#[0-9A-Fa-f]{6}", background)).
var reSfondo = regexp.MustCompile(`\A#[0-9A-Fa-f]{6}\z`)

// SceltaMarchio sono la modalità, il colore di sfondo («#rrggbb») e il margine delle icone. Le riporta ai predefiniti
// chi chiama (buste, come Branding.replace/3): qui una scelta fuori regola è un rifiuto, come nello script.
type SceltaMarchio struct {
	Modalita string
	Sfondo   string
	Margine  int
}

// valida dice se la scelta è una che lo script accetta; il margine si porta in 0…MargineMassimoMarchio.
func (s SceltaMarchio) valida() (SceltaMarchio, bool) {
	if !slices.Contains(ModalitaMarchio, s.Modalita) || !reSfondo.MatchString(s.Sfondo) {
		return s, false
	}
	s.Margine = max(0, min(MargineMassimoMarchio, s.Margine))
	return s, true
}

// Marchio sono il logo JPEG e le due icone PNG.
type Marchio struct {
	Logo, Icona192, Icona512 []byte
}

// DisegnaMarchio è render_branding.py: ErrImmagine per ogni rifiuto (file vuoto o oltre MaxByteMarchio, formato non
// riconosciuto dai byte, più di un fotogramma, oltre MaxPixelMarchio, file troncato o illeggibile, scelta fuori regola).
func DisegnaMarchio(in []byte, s SceltaMarchio) (Marchio, error) {
	s, ok := s.valida()
	if !ok || len(in) == 0 || len(in) > MaxByteMarchio {
		return Marchio{}, ErrImmagine
	}
	t, cfg, err := apri(in, MaxPixelMarchio, false)
	// inventario: ADM-05: il logo ha le dimensioni della sorgente, e libjpeg non ne salva uno oltre LatoMassimoLogo.
	if err != nil || cfg.Width > LatoMassimoLogo || cfg.Height > LatoMassimoLogo {
		return Marchio{}, ErrImmagine
	}
	m, err := decodifica(t.formato, in)
	if err != nil {
		return Marchio{}, ErrImmagine
	}
	src := orientaNRGBA(inNRGBA(m), t.orientamento)
	m = nil // la decodifica non serve più: la memoria del figlio è poca
	sfondo := coloreSfondo(s.Sfondo)
	var logo bytes.Buffer
	if err := jpeg.Encode(&logo, vistaRGBA(appiattisci(src, color.NRGBA{R: 255, G: 255, B: 255, A: 255})), &jpeg.Options{Quality: QualitaLogo}); err != nil {
		return Marchio{}, ErrImmagine
	}
	var icone [2][]byte
	for i, lato := range []int{LatoIcona192, LatoIcona512} {
		var b bytes.Buffer
		ic := icona(src, lato, s.Modalita, sfondo, s.Margine)
		var daScrivere image.Image = ic
		if s.Modalita == ModalitaCentratoTrasparente {
			daScrivere = sempreRGBA{ic} // inventario: ADM-05
		}
		if err := png.Encode(&b, daScrivere); err != nil {
			return Marchio{}, ErrImmagine
		}
		icone[i] = b.Bytes()
	}
	return Marchio{Logo: logo.Bytes(), Icona192: icone[0], Icona512: icone[1]}, nil
}

// sempreRGBA è un'icona che l'encoder PNG scrive sempre RGBA (tipo di colore 6), anche se è tutta opaca: Pillow in
// centrato_trasparente salva la tela RGBA così com'è. inventario: ADM-05
type sempreRGBA struct{ *image.NRGBA }

// Opaque dice all'encoder di non togliere il canale alfa.
func (sempreRGBA) Opaque() bool { return false }

// coloreSfondo è il colore «#rrggbb» (già valido) come lo legge Image.new.
func coloreSfondo(s string) color.NRGBA {
	v, _ := strconv.ParseUint(s[1:], 16, 32) // valido: reSfondo
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

// icona è render_icon(source, size, mode, background, margin).
func icona(src *image.NRGBA, lato int, modalita string, sfondo color.NRGBA, margine int) *image.NRGBA {
	interno := max(1, int(float64(lato)*(1-float64(margine)/100)))
	b := src.Bounds()
	switch modalita {
	case ModalitaStira:
		return ridimensionaConAlfa(appiattisci(src, sfondo), lato, lato)
	case ModalitaRitaglio:
		l := min(b.Dx(), b.Dy())
		x, y := (b.Dx()-l)/2, (b.Dy()-l)/2
		quadrato := src.SubImage(image.Rect(x, y, x+l, y+l)).(*image.NRGBA)
		quadrato = ridimensionaConAlfa(appiattisci(quadrato, sfondo), interno, interno)
		tela := pieno(lato, sfondo)
		incolla(tela, quadrato, (lato-interno)/2, (lato-interno)/2)
		return tela
	}
	// thumbnail((interno, interno)): mai ingrandita.
	adattata := src
	if l, a := dentroDelRiquadro(b.Dx(), b.Dy(), interno); l != b.Dx() || a != b.Dy() {
		adattata = ridimensionaConAlfa(src, l, a)
	}
	ab := adattata.Bounds()
	x, y := (lato-ab.Dx())/2, (lato-ab.Dy())/2
	if modalita == ModalitaCentratoTrasparente {
		tela := image.NewNRGBA(image.Rect(0, 0, lato, lato))
		componiAlfa(tela, adattata, x, y)
		return tela
	}
	tela := pieno(lato, sfondo)
	incolla(tela, appiattisci(adattata, sfondo), x, y)
	return tela
}

// pieno è Image.new("RGB", (lato, lato), sfondo).
func pieno(lato int, c color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, lato, lato))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return m
}

// miscela è il BLEND di Pillow a 8 bit (ImagingPaste con una maschera): a·m + b·(255−m), diviso 255 arrotondando.
func miscela(a, b, m uint8) uint8 {
	t := uint32(a)*uint32(m) + uint32(b)*(255-uint32(m)) + 128
	return uint8((t + t>>8) >> 8)
}

// appiattisci è flatten(image, background): l'immagine sopra un colore pieno, opaca (paste con la maschera alfa).
func appiattisci(src *image.NRGBA, c color.NRGBA) *image.NRGBA {
	b := src.Bounds()
	d := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		s := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):]
		o := d.Pix[y*d.Stride:]
		for x := 0; x < b.Dx(); x++ {
			i := x * 4
			al := s[i+3]
			o[i], o[i+1], o[i+2], o[i+3] = miscela(s[i], c.R, al), miscela(s[i+1], c.G, al), miscela(s[i+2], c.B, al), 255
		}
	}
	return d
}

// incolla è canvas.paste(im, offset) senza maschera: i pixel si copiano.
func incolla(tela, im *image.NRGBA, x, y int) {
	b := im.Bounds()
	for r := 0; r < b.Dy(); r++ {
		copy(tela.Pix[tela.PixOffset(x, y+r):tela.PixOffset(x+b.Dx(), y+r)], im.Pix[im.PixOffset(b.Min.X, b.Min.Y+r):])
	}
}

// componiAlfa mette im sulla tela con l'alfa corretto, come Image.alpha_composite di Pillow (D-180, slice 178): lo
// standalone fa canvas.paste(fitted, offset, fitted), che miscela anche l'alfa con la tela trasparente e scurisce i
// bordi semitrasparenti; qui i bordi restano quelli dell'originale. In centrato_trasparente la tela è sempre vuota
// (0, 0, 0, 0), e allora il risultato è il pixel di im se il suo alfa è > 0, (0, 0, 0, 0) se è 0; la formula è
// comunque quella generale di Pillow (AlphaComposite.c, aritmetica intera con 7 bit di precisione), così vale anche su
// una tela non vuota.
func componiAlfa(tela, im *image.NRGBA, x, y int) {
	const bit = 7
	div255 := func(a uint32) uint32 { return ((a >> 8) + a) >> 8 } // SHIFTFORDIV255
	b := im.Bounds()
	for r := 0; r < b.Dy(); r++ {
		s := im.Pix[im.PixOffset(b.Min.X, b.Min.Y+r):]
		o := tela.Pix[tela.PixOffset(x, y+r):]
		for c := 0; c < b.Dx(); c++ {
			i := c * 4
			sa := uint32(s[i+3])
			if sa == 0 {
				continue // il pixel della tela resta com'è
			}
			fuori255 := sa*255 + uint32(o[i+3])*(255-sa)
			c1 := sa * 255 * 255 << bit / fuori255
			c2 := 255<<bit - c1
			for k := 0; k < 3; k++ {
				o[i+k] = uint8(div255(uint32(s[i+k])*c1+uint32(o[i+k])*c2+0x80<<bit) >> bit)
			}
			o[i+3] = uint8(div255(fuori255 + 0x80))
		}
	}
}

// vistaRGBA è m vista come RGBA: per un'immagine opaca i byte sono gli stessi (l'encoder JPEG ha la via veloce per
// RGBA).
func vistaRGBA(m *image.NRGBA) *image.RGBA {
	return &image.RGBA{Pix: m.Pix, Stride: m.Stride, Rect: m.Rect}
}

// orientaNRGBA è orienta per un NRGBA (orienta sposta i pixel di quattro byte, senza guardarli).
func orientaNRGBA(m *image.NRGBA, o int) *image.NRGBA {
	r := orienta(vistaRGBA(m), o)
	return &image.NRGBA{Pix: r.Pix, Stride: r.Stride, Rect: r.Rect}
}

// inNRGBA è convert("RGBA") dopo la decodifica, in un NRGBA che parte da (0, 0): i colori senza alfa sono opachi.
func inNRGBA(m image.Image) *image.NRGBA {
	b := m.Bounds()
	if n, ok := m.(*image.NRGBA); ok && b.Min == (image.Point{}) {
		return n
	}
	d := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	switch m.(type) {
	case *image.YCbCr, *image.Gray, *image.CMYK:
		// Senza alfa: le vie veloci delle foto (leggiRiga), alfa pieno.
		riga := make([]uint8, b.Dx()*3)
		for y := 0; y < b.Dy(); y++ {
			leggiRiga(m, b.Min.Y+y, riga)
			o := d.Pix[y*d.Stride:]
			for x := 0; x < b.Dx(); x++ {
				o[x*4], o[x*4+1], o[x*4+2], o[x*4+3] = riga[x*3], riga[x*3+1], riga[x*3+2], 255
			}
		}
	default:
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				d.SetNRGBA(x, y, color.NRGBAModel.Convert(m.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
			}
		}
	}
	return d
}

// ridimensionaConAlfa è ridimensiona con il canale alfa: CatmullRom sui colori premoltiplicati (come Pillow, che per
// RGBA ridimensiona in RGBa), poi di nuovo non premoltiplicati. A righe come ridimensiona: la memoria non dipende
// dall'altezza della sorgente (una sorgente di 1 × 16 milioni di pixel si stira senza un passaggio intermedio enorme).
func ridimensionaConAlfa(src *image.NRGBA, l, a int) *image.NRGBA {
	b := src.Bounds()
	ph, pv := calcolaPesi(b.Dx(), l), calcolaPesi(b.Dy(), a)
	dst := image.NewNRGBA(image.Rect(0, 0, l, a))
	prima := 0
	var finestra [][]float32
	ridotta := func(y int) []float32 {
		for prima+len(finestra) <= y {
			riga := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+prima+len(finestra)):]
			r := make([]float32, l*4)
			for x := 0; x < l; x++ {
				var c0, c1, c2, c3 float32
				i := ph.inizio[x] * 4
				for _, w := range ph.pesi[x] {
					al := float32(riga[i+3])
					wa := w * al / 255
					c0 += wa * float32(riga[i])
					c1 += wa * float32(riga[i+1])
					c2 += wa * float32(riga[i+2])
					c3 += w * al
					i += 4
				}
				r[x*4], r[x*4+1], r[x*4+2], r[x*4+3] = c0, c1, c2, c3
			}
			finestra = append(finestra, r)
		}
		return finestra[y-prima]
	}
	for y := 0; y < a; y++ {
		if salta := pv.inizio[y] - prima; salta > 0 {
			salta = min(salta, len(finestra))
			finestra = finestra[salta:]
			prima += salta
			if len(finestra) == 0 {
				prima = pv.inizio[y]
			}
		}
		out := dst.Pix[y*dst.Stride : y*dst.Stride+l*4]
		acc := make([]float32, l*4)
		for k, w := range pv.pesi[y] {
			r := ridotta(pv.inizio[y] + k)
			for i, v := range r {
				acc[i] += w * v
			}
		}
		for x := 0; x < l; x++ {
			al := acc[x*4+3]
			if al < 0.5 {
				out[x*4], out[x*4+1], out[x*4+2], out[x*4+3] = 0, 0, 0, 0
				continue
			}
			out[x*4] = satura(acc[x*4] * 255 / al)
			out[x*4+1] = satura(acc[x*4+1] * 255 / al)
			out[x*4+2] = satura(acc[x*4+2] * 255 / al)
			out[x*4+3] = satura(al)
		}
	}
	return dst
}

// Il protocollo di OpMarchio fra il padre e il figlio. Sullo standard input una riga di testa con la modalità, lo
// sfondo e il margine separati da uno spazio, poi i byte dell'immagine; sullo standard output le tre immagini (logo,
// icona 192, icona 512), ognuna preceduta dalla sua lunghezza in quattro byte big endian.
const (
	// maxTestaMarchio è la riga di testa più lunga («centrato_trasparente #rrggbb 30\n» sono 32 byte).
	maxTestaMarchio = 64
	// MaxByteUscitaMarchio è quanto il padre legge dal figlio: il logo di un'immagine da 16 MP più le icone. Un logo
	// oltre l'archivio dei media (16 MiB) arriva al padre e non si salva («Logo non salvato: riprova.», come il
	// vincolo di branding_assets nello standalone).
	MaxByteUscitaMarchio = 40 * 1024 * 1024
)

// testaMarchio è la riga di testa della scelta s (già valida).
func testaMarchio(s SceltaMarchio) []byte {
	return []byte(s.Modalita + " " + s.Sfondo + " " + strconv.Itoa(s.Margine) + "\n")
}

// marchioNelFiglio è OpMarchio nel Figlio: la testa, poi DisegnaMarchio, poi le tre immagini con la loro lunghezza.
func marchioNelFiglio(dati []byte) ([]byte, error) {
	fine := bytes.IndexByte(dati[:min(len(dati), maxTestaMarchio)], '\n')
	if fine < 0 {
		return nil, ErrImmagine
	}
	campi := strings.Split(string(dati[:fine]), " ")
	if len(campi) != 3 {
		return nil, ErrImmagine
	}
	margine, err := strconv.Atoi(campi[2])
	if err != nil {
		return nil, ErrImmagine
	}
	m, err := DisegnaMarchio(dati[fine+1:], SceltaMarchio{Modalita: campi[0], Sfondo: campi[1], Margine: margine})
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, b := range [][]byte{m.Logo, m.Icona192, m.Icona512} {
		out = binary.BigEndian.AppendUint32(out, uint32(len(b)))
		out = append(out, b...)
	}
	return out, nil
}

// leggiMarchio legge l'uscita del figlio e la controlla come Branding.decode/1: tre parti intere e niente dopo, il
// logo che comincia come un JPEG, le icone PNG di 192 e 512 (IHDR). Altrimenti ErrImmagine.
func leggiMarchio(out []byte) (Marchio, error) {
	var parti [3][]byte
	for i := range parti {
		if len(out) < 4 {
			return Marchio{}, ErrImmagine
		}
		n := binary.BigEndian.Uint32(out)
		out = out[4:]
		if n == 0 || uint64(n) > uint64(len(out)) {
			return Marchio{}, ErrImmagine
		}
		parti[i], out = out[:n], out[n:]
	}
	if len(out) != 0 || !bytes.HasPrefix(parti[0], []byte{0xFF, 0xD8, 0xFF}) ||
		!latoPNG(parti[1], LatoIcona192) || !latoPNG(parti[2], LatoIcona512) {
		return Marchio{}, ErrImmagine
	}
	return Marchio{Logo: parti[0], Icona192: parti[1], Icona512: parti[2]}, nil
}

// latoPNG dice se b è un PNG quadrato di lato l (png_dimensions/1: la firma, poi IHDR con larghezza e altezza).
func latoPNG(b []byte, l int) bool {
	return len(b) >= 24 && string(b[:8]) == "\x89PNG\r\n\x1a\n" && string(b[12:16]) == "IHDR" &&
		binary.BigEndian.Uint32(b[16:]) == uint32(l) && binary.BigEndian.Uint32(b[20:]) == uint32(l)
}

// Marchio è DisegnaMarchio nel figlio, con i limiti di OpMarchio (LimitiMarchio). Gli errori sono quelli di
// Normalizza: ErrImmagine per un rifiuto (anche una scelta fuori regola o un'uscita che non è quella attesa),
// ErrRisorse con la causa per un figlio fermato o senza memoria, l'errore del contesto se la richiesta è annullata.
func (l *Lavoratore) Marchio(ctx context.Context, in []byte, s SceltaMarchio) (Marchio, error) {
	s, ok := s.valida()
	if !ok || len(in) == 0 || len(in) > MaxByteMarchio {
		return Marchio{}, ErrImmagine
	}
	out, err := l.esegui(ctx, OpMarchio, append(testaMarchio(s), in...), MaxByteMarchio+maxTestaMarchio, MaxByteUscitaMarchio)
	if err != nil {
		return Marchio{}, err
	}
	return leggiMarchio(out)
}
