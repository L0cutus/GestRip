package imaging

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os/exec"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
)

// Le immagini di questi test sono inventate e fatte qui: forme e colori, mai un logo vero.

var (
	bluMarchio  = color.NRGBA{B: 255, A: 255}
	rossoMarchi = color.NRGBA{R: 255, A: 255}
)

// logoDiProva è un'immagine di 300 × 180: sfondo blu (o trasparente) con un rettangolo rosso al centro
// (100…200 × 60…120).
func logoDiProva(trasparente bool) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, 300, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 300; x++ {
			switch {
			case x >= 100 && x < 200 && y >= 60 && y < 120:
				m.SetNRGBA(x, y, rossoMarchi)
			case !trasparente:
				m.SetNRGBA(x, y, bluMarchio)
			}
		}
	}
	return m
}

func jpegDecode(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }

func pngDi(m image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// decodificaPNG legge un'icona: l'immagine e se il PNG ha il canale alfa (tipo di colore 4 o 6).
func decodificaPNG(t *testing.T, cosa string, b []byte, lato int) (image.Image, bool) {
	t.Helper()
	if !latoPNG(b, lato) {
		t.Fatalf("%s: non è un PNG %d×%d", cosa, lato, lato)
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("%s: %v", cosa, err)
	}
	return m, b[25] == 4 || b[25] == 6
}

// vicino dice se il colore c è quello atteso, con la tolleranza del ridimensionamento.
func vicino(c color.Color, atteso color.NRGBA) bool {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	d := func(a, b uint8) bool { return a-b < 12 || b-a < 12 }
	return d(n.R, atteso.R) && d(n.G, atteso.G) && d(n.B, atteso.B) && d(n.A, atteso.A)
}

// inventario: ADM-05
// Le quattro modalità come render_icon: formato, lato, trasparenza solo in centrato_trasparente, sfondo agli angoli e
// posizione dell'immagine dentro l'icona (± 1 px, scelta tecnica 6 del piano T4.15). Il logo tiene le dimensioni della
// sorgente ed è piatto su bianco.
func TestMarchioModalita(t *testing.T) {
	sfondo := color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}
	vuoto := color.NRGBA{}
	opaca := pngDi(logoDiProva(false))
	punti := func(m image.Image, cosa string, attesi map[image.Point]color.NRGBA) {
		t.Helper()
		for p, c := range attesi {
			if !vicino(m.At(p.X, p.Y), c) {
				t.Errorf("%s: in %v %v, atteso %v", cosa, p, color.NRGBAModel.Convert(m.At(p.X, p.Y)), c)
			}
		}
	}
	for _, c := range []struct {
		modalita string
		margine  int
		alfa     bool
		in192    map[image.Point]color.NRGBA
		in512    map[image.Point]color.NRGBA
	}{
		// Stirata al quadrato, il margine non conta: angoli blu, centro rosso.
		{ModalitaStira, 20, false,
			map[image.Point]color.NRGBA{{0, 0}: bluMarchio, {191, 191}: bluMarchio, {96, 96}: rossoMarchi},
			map[image.Point]color.NRGBA{{0, 0}: bluMarchio, {511, 0}: bluMarchio, {256, 256}: rossoMarchi}},
		// Il quadrato centrale (180²) portato a int(192·0,8) = 153, al centro da 19: fuori lo sfondo.
		{ModalitaRitaglio, 20, false,
			map[image.Point]color.NRGBA{{0, 0}: sfondo, {17, 96}: sfondo, {21, 96}: bluMarchio, {96, 96}: rossoMarchi, {174, 96}: sfondo},
			map[image.Point]color.NRGBA{{0, 0}: sfondo, {50, 256}: sfondo, {55, 256}: bluMarchio, {256, 256}: rossoMarchi}},
		// Nel riquadro di 192: 192 × 115 da y = 38; nel 512 non si ingrandisce: 300 × 180 da (106, 166).
		{ModalitaCentratoSfondo, 0, false,
			map[image.Point]color.NRGBA{{0, 0}: sfondo, {96, 36}: sfondo, {96, 40}: bluMarchio, {96, 96}: rossoMarchi, {96, 155}: sfondo},
			map[image.Point]color.NRGBA{{0, 0}: sfondo, {104, 256}: sfondo, {108, 256}: bluMarchio, {256, 256}: rossoMarchi, {256, 164}: sfondo, {256, 168}: bluMarchio}},
		{ModalitaCentratoTrasparente, 0, true,
			map[image.Point]color.NRGBA{{0, 0}: vuoto, {96, 36}: vuoto, {96, 40}: bluMarchio, {96, 96}: rossoMarchi},
			map[image.Point]color.NRGBA{{0, 0}: vuoto, {104, 256}: vuoto, {108, 256}: bluMarchio, {256, 256}: rossoMarchi}},
	} {
		m, err := DisegnaMarchio(opaca, SceltaMarchio{Modalita: c.modalita, Sfondo: "#112233", Margine: c.margine})
		if err != nil {
			t.Fatalf("%s: %v", c.modalita, err)
		}
		i192, a192 := decodificaPNG(t, c.modalita+" 192", m.Icona192, 192)
		i512, a512 := decodificaPNG(t, c.modalita+" 512", m.Icona512, 512)
		if a192 != c.alfa || a512 != c.alfa {
			t.Errorf("%s: alfa %v/%v, attesa %v", c.modalita, a192, a512, c.alfa)
		}
		punti(i192, c.modalita+" 192", c.in192)
		punti(i512, c.modalita+" 512", c.in512)
		info, ok := sintetiche.LeggiJPEG(m.Logo)
		if !ok || info.Larghezza != 300 || info.Altezza != 180 {
			t.Errorf("%s: logo %+v", c.modalita, info)
		}
	}
	// Il logo di un'immagine trasparente è piatto su bianco, qualunque sfondo si scelga per le icone.
	m, err := DisegnaMarchio(pngDi(logoDiProva(true)), SceltaMarchio{Modalita: ModalitaCentratoSfondo, Sfondo: "#112233"})
	if err != nil {
		t.Fatal(err)
	}
	logo, err := jpegDecode(m.Logo)
	if err != nil {
		t.Fatal(err)
	}
	punti(logo, "logo trasparente", map[image.Point]color.NRGBA{{2, 2}: {R: 255, G: 255, B: 255, A: 255}, {150, 90}: rossoMarchi})
	i192, _ := decodificaPNG(t, "trasparente su sfondo", m.Icona192, 192)
	punti(i192, "trasparente su sfondo", map[image.Point]color.NRGBA{{96, 40}: sfondo, {96, 96}: rossoMarchi})
}

// inventario: ADM-05
// La rotazione EXIF (exif_transpose) vale per il logo e per le icone: un JPEG 300 × 180 con l'orientamento 6 dà un logo
// 180 × 300.
func TestMarchioRuotaSecondoLEXIF(t *testing.T) {
	in := sintetiche.JPEG(sintetiche.Gradiente(300, 180, 1), sintetiche.OpzioniJPEG{Orientamento: 6})
	m, err := DisegnaMarchio(in, SceltaMarchio{Modalita: ModalitaStira, Sfondo: "#FFFFFF"})
	if err != nil {
		t.Fatal(err)
	}
	if info, ok := sintetiche.LeggiJPEG(m.Logo); !ok || info.Larghezza != 180 || info.Altezza != 300 {
		t.Errorf("logo ruotato: %+v", info)
	}
	if !latoPNG(m.Icona192, 192) || !latoPNG(m.Icona512, 512) {
		t.Error("icone")
	}
	// Un WebP fermo si accetta.
	if _, err := DisegnaMarchio(sintetiche.WebP(64, 48, 1), SceltaMarchio{Modalita: ModalitaRitaglio, Sfondo: "#abcdef", Margine: 99}); err != nil {
		t.Errorf("WebP: %v", err)
	}
}

// inventario: ADM-05
// Quello che lo script rifiuta: niente, un file oltre 8 MiB, byte che non sono un'immagine, un GIF (riconosciuto dai byte,
// non dal nome), un PNG o un JPEG troncati, un PNG animato, un WebP animato e un JPEG MPO (Ultra HDR, due fotogrammi per
// Pillow), oltre 16 milioni di pixel (16 milioni
// esatti passano), una modalità o un colore fuori regola.
func TestMarchioRifiuti(t *testing.T) {
	buona := SceltaMarchio{Modalita: ModalitaCentratoSfondo, Sfondo: "#FFFFFF"}
	p := sintetiche.PNG(32, 32, 1)
	j := sintetiche.JPEG(sintetiche.Gradiente(64, 64, 1), sintetiche.OpzioniJPEG{})
	actl := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 2), 0)
	anim := webpConEXIF(nil, 0x02)
	anim = append(anim, []byte("ANMF\x00\x00\x00\x00ANMF\x00\x00\x00\x00")...)
	binary.LittleEndian.PutUint32(anim[4:], uint32(len(anim)-8))
	for _, c := range []struct {
		cosa string
		in   []byte
		s    SceltaMarchio
	}{
		{"vuoto", nil, buona},
		{"oltre 8 MiB", sintetiche.JPEG(sintetiche.Gradiente(16, 16, 1), sintetiche.OpzioniJPEG{Pad: MaxByteMarchio + 1}), buona},
		{"testo", []byte("non sono un'immagine, solo testo"), buona},
		{"GIF", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), buona},
		{"PNG troncato", p[:len(p)/2], buona},
		{"JPEG troncato", j[:len(j)/2], buona},
		{"PNG animato", sintetiche.ConChunkPNG(p, "acTL", actl), buona},
		{"WebP animato", anim, buona},
		{"16 MP più uno", sintetiche.PNGRighe(4001, 4000, 0, 8, sintetiche.Sfumata), buona},
		{"MPO", sintetiche.UltraHDR(sintetiche.Gradiente(64, 48, 1), image.NewGray(image.Rect(0, 0, 32, 24)), 0), buona},
		{"modalità", p, SceltaMarchio{Modalita: "tonda", Sfondo: "#FFFFFF"}},
		{"colore", p, SceltaMarchio{Modalita: ModalitaStira, Sfondo: "white"}},
		{"colore corto", p, SceltaMarchio{Modalita: ModalitaStira, Sfondo: "#FFF"}},
	} {
		if m, err := DisegnaMarchio(c.in, c.s); !errors.Is(err, ErrImmagine) || m.Logo != nil {
			t.Errorf("%s: %v", c.cosa, err)
		}
	}
	if testing.Short() {
		return
	}
	// 4000 × 4000 = 16 milioni esatti: passa.
	if _, err := DisegnaMarchio(sintetiche.PNGRighe(4000, 4000, 0, 8, sintetiche.Sfumata), buona); err != nil {
		t.Errorf("16 MP esatti: %v", err)
	}
}

// inventario: ADM-05
// Una sorgente sottile e alta (250 × 64000, 16 MP) si stira e si centra senza un passaggio intermedio grande
// (ridimensionaConAlfa lavora a righe; x/image/draw ne vorrebbe 1 GB). Una di 1 × 16 milioni no: il logo JPEG non
// supera 65500 pixel di lato, come in Pillow (libjpeg), ed è un rifiuto.
func TestMarchioSorgenteSottile(t *testing.T) {
	if testing.Short() {
		t.Skip("16 MP")
	}
	in := sintetiche.PNGRighe(250, 64000, 0, 8, sintetiche.Sfumata)
	for _, mod := range ModalitaMarchio {
		m, err := DisegnaMarchio(in, SceltaMarchio{Modalita: mod, Sfondo: "#FFFFFF", Margine: 10})
		if err != nil || !latoPNG(m.Icona512, 512) {
			t.Errorf("%s: %v", mod, err)
		}
	}
	if _, err := DisegnaMarchio(sintetiche.PNGRighe(1, 16_000_000, 0, 8, sintetiche.Sfumata), SceltaMarchio{Modalita: ModalitaStira, Sfondo: "#FFFFFF"}); !errors.Is(err, ErrImmagine) {
		t.Errorf("1 × 16 milioni: %v", err)
	}
}

// inventario: ADM-05
// Nel figlio: gli stessi byte del processo, una scelta fuori regola rifiutata senza figlio, un file non immagine
// rifiutato dal figlio (ErrImmagine, non ErrRisorse).
func TestMarchioNelFiglio(t *testing.T) {
	soloLinux(t)
	l := lavoratore(t)
	in := pngDi(logoDiProva(true))
	s := SceltaMarchio{Modalita: ModalitaCentratoTrasparente, Sfondo: "#00ff00", Margine: 5}
	atteso, err := DisegnaMarchio(in, s)
	if err != nil {
		t.Fatal(err)
	}
	m, err := l.Marchio(ctx, in, s)
	if err != nil || !bytes.Equal(m.Logo, atteso.Logo) || !bytes.Equal(m.Icona192, atteso.Icona192) || !bytes.Equal(m.Icona512, atteso.Icona512) {
		t.Errorf("nel figlio: %v", err)
	}
	figli := 0
	prima := eseguiFiglio
	eseguiFiglio = func(cmd *exec.Cmd) error { figli++; return prima(cmd) }
	t.Cleanup(func() { eseguiFiglio = prima })
	if _, err := l.Marchio(ctx, in, SceltaMarchio{Modalita: "x", Sfondo: "#000000"}); !errors.Is(err, ErrImmagine) || figli != 0 {
		t.Errorf("scelta fuori regola: %v, %d figli", err, figli)
	}
	if _, err := l.Marchio(ctx, nil, s); !errors.Is(err, ErrImmagine) || figli != 0 {
		t.Errorf("vuoto: %v, %d figli", err, figli)
	}
	if _, err := l.Marchio(ctx, []byte("testo che non è un'immagine"), s); !errors.Is(err, ErrImmagine) || errors.Is(err, ErrRisorse) || figli != 1 {
		t.Errorf("non immagine: %v, %d figli", err, figli)
	}
}

// inventario: ADM-05
// Il figlio del marchio si dà i suoi limiti: 512 MiB di memoria (MemoriaMarchio, un'allocazione oltre esce come
// ErrRisorse «memoria») e la CPU del padre (un disegno che non finisce, con 1 s, esce come ErrRisorse «cpu»). Il
// servizio non cade: l'errore torna al chiamante.
func TestMarchioFiglioNeiLimiti(t *testing.T) {
	soloLinux(t)
	l := lavoratoreFotoGrandi(t)
	in := sintetiche.PNG(8, 8, 1)
	if out, err := l.esegui(ctx, "prova-marchio-memoria", in, MaxByteIngresso, MaxByteUscitaMarchio); !risorse(err, CausaMemoria) || out != nil {
		t.Errorf("oltre la memoria: %d byte, %v (causa %q)", len(out), err, CausaDi(err))
	}
	if out, err := l.esegui(ctx, "prova-marchio-poca", in, MaxByteIngresso, MaxByteUscitaMarchio); err != nil || string(out) != "sopravvissuto" {
		t.Errorf("sotto la memoria: %q, %v", out, err)
	}
	uno := lavoratoreFotoGrandi(t)
	uno.CPU = 1
	if out, err := uno.esegui(ctx, "prova-marchio-cpu", in, MaxByteIngresso, MaxByteUscitaMarchio); !risorse(err, CausaCPU) || out != nil {
		t.Errorf("oltre la CPU: %d byte, %v (causa %q)", len(out), err, CausaDi(err))
	}
}

// inventario: ADM-05
// Le immagini più pesanti da decodificare fino a 16 MP stanno nei limiti del figlio del marchio (512 MiB, 8 s di CPU):
// JPEG progressivo CMYK e progressivo 4:4:4 di 4000 × 4000, PNG RGBA a 16 bit di 4000 × 4000.
func TestMarchioNeiLimiti(t *testing.T) {
	soloLinux(t)
	if testing.Short() {
		t.Skip("immagini da 16 MP")
	}
	l := lavoratoreFotoGrandi(t)
	cpu := cpuDelFiglio(t)
	for _, c := range []struct {
		cosa string
		in   func() []byte
	}{
		{"progressivo CMYK 4000²", func() []byte {
			return sintetiche.JPEGPiatto(4000, 4000, sintetiche.OpzioniJPEGPiatto{Progressivo: true, Componenti: 4})
		}},
		{"progressivo 4:4:4 4000²", func() []byte {
			return sintetiche.JPEGPiatto(4000, 4000, sintetiche.OpzioniJPEGPiatto{Progressivo: true})
		}},
		{"PNG RGBA 16 bit 4000²", func() []byte { return sintetiche.PNGRighe(4000, 4000, 6, 16, sintetiche.Sfumata) }},
	} {
		in := c.in()
		if len(in) > MaxByteMarchio {
			t.Fatalf("%s: %d byte, oltre il file più grande", c.cosa, len(in))
		}
		inizio := time.Now()
		if _, err := l.Marchio(ctx, in, SceltaMarchio{Modalita: ModalitaCentratoTrasparente, Sfondo: "#FFFFFF"}); err != nil {
			t.Errorf("%s: %v (causa %q) dopo %v", c.cosa, err, CausaDi(err), time.Since(inizio))
		}
		controllaCPU(t, c.cosa, cpu())
		t.Logf("%s: %v di orologio", c.cosa, time.Since(inizio))
	}
}

// inventario: ADM-05
// L'uscita del figlio si controlla come Branding.decode/1: tre parti intere, un JPEG e due PNG dei lati giusti.
func TestLeggiMarchio(t *testing.T) {
	m, err := DisegnaMarchio(sintetiche.PNG(40, 30, 1), SceltaMarchio{Modalita: ModalitaStira, Sfondo: "#FFFFFF"})
	if err != nil {
		t.Fatal(err)
	}
	parti := func(v ...[]byte) []byte {
		var out []byte
		for _, b := range v {
			out = binary.BigEndian.AppendUint32(out, uint32(len(b)))
			out = append(out, b...)
		}
		return out
	}
	if _, err := leggiMarchio(parti(m.Logo, m.Icona192, m.Icona512)); err != nil {
		t.Errorf("buona: %v", err)
	}
	for cosa, out := range map[string][]byte{
		"vuota":           nil,
		"due parti":       parti(m.Logo, m.Icona192),
		"in più":          append(parti(m.Logo, m.Icona192, m.Icona512), 0),
		"icone scambiate": parti(m.Logo, m.Icona512, m.Icona192),
		"logo PNG":        parti(m.Icona192, m.Icona192, m.Icona512),
		"parte vuota":     parti(m.Logo, nil, m.Icona512),
		"troncata":        parti(m.Logo, m.Icona192, m.Icona512)[:100],
	} {
		if _, err := leggiMarchio(out); !errors.Is(err, ErrImmagine) {
			t.Errorf("%s: %v", cosa, err)
		}
	}
}

// inventario: ADM-05
// Il lato del logo JPEG: fino a 65500 pixel passa, 65501 è un rifiuto (JPEG_MAX_DIMENSION di libjpeg, che Pillow usa;
// l'encoder di Go arriverebbe a 65535).
func TestMarchioLatoMassimoJPEG(t *testing.T) {
	s := SceltaMarchio{Modalita: ModalitaStira, Sfondo: "#FFFFFF"}
	if _, err := DisegnaMarchio(sintetiche.PNGRighe(1, 65500, 0, 8, sintetiche.Sfumata), s); err != nil {
		t.Errorf("65500: %v", err)
	}
	for _, in := range [][]byte{sintetiche.PNGRighe(1, 65501, 0, 8, sintetiche.Sfumata), sintetiche.PNGRighe(65501, 1, 0, 8, sintetiche.Sfumata)} {
		if _, err := DisegnaMarchio(in, s); !errors.Is(err, ErrImmagine) {
			t.Errorf("65501: %v", err)
		}
	}
}

// inventario: ADM-05
// In centrato_trasparente le icone sono sempre PNG RGBA (tipo di colore 6), come Pillow, anche quando vengono tutte
// opache (un'immagine quadrata opaca, margine 0); nelle altre modalità RGB (tipo 2).
func TestMarchioTrasparenteSempreRGBA(t *testing.T) {
	in := image.NewNRGBA(image.Rect(0, 0, 600, 600))
	for i := 0; i < len(in.Pix); i += 4 {
		in.Pix[i], in.Pix[i+1], in.Pix[i+2], in.Pix[i+3] = 30, 120, 200, 255
	}
	for _, c := range []struct {
		modalita string
		tipo     byte
	}{{ModalitaCentratoTrasparente, 6}, {ModalitaCentratoSfondo, 2}, {ModalitaRitaglio, 2}, {ModalitaStira, 2}} {
		m, err := DisegnaMarchio(pngDi(in), SceltaMarchio{Modalita: c.modalita, Sfondo: "#FFFFFF"})
		if err != nil {
			t.Fatalf("%s: %v", c.modalita, err)
		}
		for _, b := range [][]byte{m.Icona192, m.Icona512} {
			if len(b) < 26 || b[25] != c.tipo {
				t.Errorf("%s: tipo di colore %d, atteso %d", c.modalita, b[25], c.tipo)
			}
		}
	}
}

// inventario: ADM-05
// D-180 (slice 178): centrato_trasparente compone l'immagine sulla tela trasparente con l'alfa corretto, come
// Image.alpha_composite di Pillow, non come paste(im, box, im) dello standalone: i bordi semitrasparenti restano
// quelli dell'originale. Valori misurati con Pillow 10.2 su una tela (0, 0, 0, 0): (200, 100, 50, 128) resta tale
// (lo standalone dava (100, 50, 25, 64)); (200, 100, 50, 255) resta; (200, 100, 50, 0) esce (0, 0, 0, 0);
// (10, 20, 30, 1) resta (lo standalone dava (0, 0, 0, 0)); (255, 255, 255, 64) resta (lo standalone (64, 64, 64, 16)).
// L'immagine è più piccola dell'icona: thumbnail non la tocca. Le icone restano RGBA (TestMarchioTrasparenteSempreRGBA).
func TestMarchioComponiAlfa(t *testing.T) {
	colonne := []color.NRGBA{{200, 100, 50, 128}, {200, 100, 50, 255}, {200, 100, 50, 0}, {10, 20, 30, 1}, {255, 255, 255, 64}}
	attesi := []color.NRGBA{{200, 100, 50, 128}, {200, 100, 50, 255}, {}, {10, 20, 30, 1}, {255, 255, 255, 64}}
	in := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			in.SetNRGBA(x, y, colonne[x%len(colonne)])
		}
	}
	m, err := DisegnaMarchio(pngDi(in), SceltaMarchio{Modalita: ModalitaCentratoTrasparente, Sfondo: "#FFFFFF"})
	if err != nil {
		t.Fatal(err)
	}
	ic, _ := decodificaPNG(t, "192", m.Icona192, 192)
	for _, y := range []int{91, 100} {
		for x := 0; x < 10; x++ {
			if c := color.NRGBAModel.Convert(ic.At(91+x, y)).(color.NRGBA); c != attesi[x%len(attesi)] {
				t.Errorf("(%d, %d): %v, atteso %v", 91+x, y, c, attesi[x%len(attesi)])
			}
		}
	}
	if c := color.NRGBAModel.Convert(ic.At(90, 90)).(color.NRGBA); c != (color.NRGBA{}) {
		t.Errorf("fuori dall'immagine: %v", c)
	}
}

// D-180 (slice 178): componiAlfa è Image.alpha_composite di Pillow anche su una tela non vuota (in centrato_trasparente
// la tela è sempre vuota, ma la formula è quella generale). Coppie (tela, sorgente) → risultato misurate con Pillow 10.2
// (Image.alpha_composite(Image.new("RGBA", (1, 1), tela), Image.new("RGBA", (1, 1), sorgente)).getpixel((0, 0))).
func TestComponiAlfaComePillow(t *testing.T) {
	casi := []struct{ tela, src, atteso color.NRGBA }{
		{color.NRGBA{}, color.NRGBA{200, 100, 50, 128}, color.NRGBA{200, 100, 50, 128}},
		{color.NRGBA{}, color.NRGBA{200, 100, 50, 255}, color.NRGBA{200, 100, 50, 255}},
		{color.NRGBA{}, color.NRGBA{200, 100, 50, 0}, color.NRGBA{}},
		{color.NRGBA{}, color.NRGBA{10, 20, 30, 1}, color.NRGBA{10, 20, 30, 1}},
		{color.NRGBA{}, color.NRGBA{255, 255, 255, 64}, color.NRGBA{255, 255, 255, 64}},
		{color.NRGBA{40, 80, 120, 200}, color.NRGBA{200, 100, 50, 128}, color.NRGBA{130, 91, 81, 228}},
		{color.NRGBA{40, 80, 120, 200}, color.NRGBA{200, 100, 50, 255}, color.NRGBA{200, 100, 50, 255}},
		{color.NRGBA{40, 80, 120, 200}, color.NRGBA{200, 100, 50, 0}, color.NRGBA{40, 80, 120, 200}},
		{color.NRGBA{40, 80, 120, 200}, color.NRGBA{10, 20, 30, 1}, color.NRGBA{40, 80, 120, 200}},
		{color.NRGBA{40, 80, 120, 200}, color.NRGBA{255, 255, 255, 64}, color.NRGBA{104, 132, 160, 214}},
		{color.NRGBA{255, 0, 0, 100}, color.NRGBA{200, 100, 50, 128}, color.NRGBA{215, 72, 36, 178}},
		{color.NRGBA{255, 0, 0, 100}, color.NRGBA{10, 20, 30, 1}, color.NRGBA{253, 0, 0, 101}},
		{color.NRGBA{255, 0, 0, 100}, color.NRGBA{255, 255, 255, 64}, color.NRGBA{255, 117, 117, 139}},
	}
	for _, c := range casi {
		tela := image.NewNRGBA(image.Rect(0, 0, 2, 1))
		tela.SetNRGBA(1, 0, c.tela)
		src := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		src.SetNRGBA(0, 0, c.src)
		componiAlfa(tela, src, 1, 0)
		if got := tela.NRGBAAt(1, 0); got != c.atteso {
			t.Errorf("tela %v, sorgente %v: %v, atteso %v", c.tela, c.src, got, c.atteso)
		}
		if got := tela.NRGBAAt(0, 0); got != (color.NRGBA{}) {
			t.Errorf("fuori dall'immagine: %v", got)
		}
	}
}

// tabelleDQT sono i segmenti DQT di un JPEG (fino a SOS), uno dopo l'altro.
func tabelleDQT(t *testing.T, b []byte) []byte {
	t.Helper()
	var dqt []byte
	for i := 2; i+4 <= len(b) && b[i] == 0xFF && b[i+1] != 0xDA; {
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if b[i+1] == 0xDB {
			dqt = append(dqt, b[i+4:i+2+n]...)
		}
		i += 2 + n
	}
	if len(dqt) == 0 {
		t.Fatal("nessuna tabella DQT")
	}
	return dqt
}

// inventario: ADM-05
// Il logo è un JPEG di qualità 90 (save(logo, "JPEG", quality=90)): le tabelle di quantizzazione sono quelle di
// image/jpeg a qualità 90, non a 89 o 91.
func TestMarchioLogoQualita90(t *testing.T) {
	m, err := DisegnaMarchio(pngDi(logoDiProva(false)), SceltaMarchio{Modalita: ModalitaStira, Sfondo: "#FFFFFF"})
	if err != nil {
		t.Fatal(err)
	}
	var q90col bytes.Buffer
	if err := jpeg.Encode(&q90col, image.NewRGBA(image.Rect(0, 0, 8, 8)), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(tabelleDQT(t, m.Logo), tabelleDQT(t, q90col.Bytes())) {
		t.Error("le tabelle del logo non sono quelle della qualità 90")
	}
}
