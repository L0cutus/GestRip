package imaging

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"testing"

	"github.com/L0cutus/gestrip/internal/figlitest"
	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
	"github.com/gen2brain/webp"
	xwebp "golang.org/x/image/webp"
)

// La compressione della conservazione delle foto (slice 143, compress_retained_image.py dello standalone a go-baseline e
// i suoi due test in photo_retention_test.exs: «the production compressor bounds dimensions and strips PNG metadata» e
// «a photo stored as JPEG (slice 191) is compressed to a smaller JPEG, never refused»). Pillow e Go non danno gli stessi
// byte: si confronta il comportamento (formato, dimensioni, metadati, qualità), non i file. Foto tutte inventate.

func compressa(t *testing.T, in []byte) []byte {
	t.Helper()
	out, err := Comprimi(in)
	if err != nil {
		t.Fatalf("Comprimi: %v", err)
	}
	return out
}

// dimensioniPNG legge larghezza, altezza e tipo di colore dall'IHDR, e dice se c'è un chunk di testo.
func dimensioniPNG(t *testing.T, p []byte) (int, int, image.Config) {
	t.Helper()
	cfg, err := png.DecodeConfig(bytes.NewReader(p))
	if err != nil {
		t.Fatalf("non è un PNG: %v", err)
	}
	return cfg.Width, cfg.Height, cfg
}

// Voce RIP-S-55, in parte (senza segno «inventario:»: gli orfani sono della 144).
// Un PNG largo 1400 px con un testo nei metadati: esce PNG, nel riquadro di 1280, senza il testo, e si salva
// nell'archivio con la sua impronta (qui: si decodifica intero).
func TestComprimiPNGNelRiquadroSenzaMetadati(t *testing.T) {
	segreto := "nome-del-cliente-che-deve-sparire"
	in := sintetiche.ConChunkPNG(sintetiche.CodificaPNG(image.NewRGBA(image.Rect(0, 0, 1400, 2))), "tEXt",
		append([]byte("customer\x00"), segreto...))
	if !bytes.Contains(in, []byte(segreto)) {
		t.Fatal("il PNG di prova non ha il testo")
	}
	out := compressa(t, in)
	if l, a, _ := dimensioniPNG(t, out); l != 1280 || a != 2 {
		t.Errorf("%d×%d, attese 1280×2", l, a)
	}
	if bytes.Contains(out, []byte(segreto)) || bytes.Contains(out, []byte("tEXt")) {
		t.Error("il testo dei metadati è rimasto")
	}
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Errorf("il PNG compresso non si decodifica: %v", err)
	}
}

// Voce RIP-S-55, in parte.
// Senza perdita: un PNG che sta già nel riquadro esce con gli stessi pixel (in RGB: convert("RGB") toglie l'alfa e
// tiene i colori), non ingrandito.
func TestComprimiPNGSenzaPerdita(t *testing.T) {
	src := sintetiche.Gradiente(300, 200, 5)
	out := compressa(t, sintetiche.CodificaPNG(src))
	m, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := m.Bounds(); b.Dx() != 300 || b.Dy() != 200 {
		t.Fatalf("%v, attese 300×200", b)
	}
	for _, p := range [][2]int{{0, 0}, {150, 100}, {299, 199}, {17, 183}} {
		r1, g1, b1 := sintetiche.Colore(src, p[0], p[1])
		r2, g2, b2 := sintetiche.Colore(m, p[0], p[1])
		if r1 != r2 || g1 != g2 || b1 != b2 {
			t.Errorf("punto %v: %d,%d,%d diventato %d,%d,%d", p, r1, g1, b1, r2, g2, b2)
		}
	}
}

// Voce RIP-S-55, in parte.
// La foto più grande che la normalizzazione salva (JPEG 4096 × 4096): esce un JPEG di base 1280 × 1280, qualità 80 (il
// primo valore della tabella della luminanza è 6, 16 × 40 %, non il 3 della qualità 90), senza EXIF né ICC, più piccolo.
func TestComprimiJPEGGrande(t *testing.T) {
	salvata, err := Normalizza(sintetiche.JPEG(sintetiche.Liscio(4096, 4096), sintetiche.OpzioniJPEG{}))
	if err != nil {
		t.Fatal(err)
	}
	out := compressa(t, salvata)
	i, ok := sintetiche.LeggiJPEG(out)
	if !ok || i.Larghezza != 1280 || i.Altezza != 1280 || !i.Base || i.EXIF || i.ICC || i.LumaQ0 != 6 || i.Componenti != 3 {
		t.Errorf("JPEG compresso: %+v %v", i, ok)
	}
	if len(out) >= len(salvata) {
		t.Errorf("%d byte, non meno dei %d della foto", len(out), len(salvata))
	}
}

// Voce RIP-S-55, in parte.
// Un JPEG importato con EXIF (orientamento 6) e ICC: esce raddrizzato (il riquadro vale dopo exif_transpose) e senza
// metadati; uno piccolo non si ingrandisce.
func TestComprimiJPEGRaddrizzatoEPiccolo(t *testing.T) {
	out := compressa(t, sintetiche.JPEG(sintetiche.Gradiente(1600, 800, 2), sintetiche.OpzioniJPEG{Orientamento: 6}))
	if i, ok := sintetiche.LeggiJPEG(out); !ok || i.Larghezza != 640 || i.Altezza != 1280 || i.EXIF || i.ICC {
		t.Errorf("raddrizzato: %+v %v", i, ok)
	}
	out = compressa(t, sintetiche.JPEG(sintetiche.Gradiente(200, 120, 3), sintetiche.OpzioniJPEG{}))
	if i, ok := sintetiche.LeggiJPEG(out); !ok || i.Larghezza != 200 || i.Altezza != 120 {
		t.Errorf("piccolo: %+v %v", i, ok)
	}
}

// Voce RIP-S-55, in parte.
// Un WebP importato esce WebP con perdita (VP8), nel riquadro, e si decodifica.
func TestComprimiWebP(t *testing.T) {
	out := compressa(t, sintetiche.WebP(2000, 1000, 4))
	l, a, ok := sintetiche.DimensioniWebP(out)
	if !ok || l != 1280 || a != 640 || !WebPIntero(out) {
		t.Errorf("WebP compresso: %d×%d %v", l, a, ok)
	}
	if _, err := xwebp.Decode(bytes.NewReader(out)); err != nil {
		t.Errorf("non si decodifica: %v", err)
	}
}

// Voce RIP-S-55, in parte.
// I rifiuti dello script: non un'immagine, vuota, oltre 16 MiB, oltre 4096² pixel, più fotogrammi (un JPEG Ultra HDR,
// MPO per Pillow: lo script non lo accetta, anche se la normalizzazione sì). Sui limiti esatti la foto passa.
func TestComprimiRifiuti(t *testing.T) {
	for _, c := range []struct {
		cosa string
		in   []byte
	}{
		{"non un'immagine", []byte("not an image at all")},
		{"vuota", nil},
		{"oltre 16 MiB", sintetiche.JPEG(sintetiche.Gradiente(64, 64, 1), sintetiche.OpzioniJPEG{Pad: MaxByteUscita + 1})},
		{"oltre 4096² pixel", sintetiche.CodificaPNG(image.NewGray(image.Rect(0, 0, 4097, 4096)))},
		{"MPO", sintetiche.UltraHDR(sintetiche.Gradiente(64, 48, 1), image.NewGray(image.Rect(0, 0, 32, 24)), 0)},
	} {
		if out, err := Comprimi(c.in); !errors.Is(err, ErrImmagine) || out != nil {
			t.Errorf("%s: %d byte, %v", c.cosa, len(out), err)
		}
	}
	if i, ok := sintetiche.LeggiJPEG(compressa(t, sintetiche.JPEG(sintetiche.Gradiente(64, 64, 1), sintetiche.OpzioniJPEG{Pad: MaxByteUscita}))); !ok || i.Larghezza != 64 {
		t.Errorf("16 MiB esatti: %+v", i)
	}
	if l, a, _ := dimensioniPNG(t, compressa(t, sintetiche.CodificaPNG(image.NewGray(image.Rect(0, 0, 4096, 4096))))); l != 1280 || a != 1280 {
		t.Errorf("4096² esatti: %d×%d", l, a)
	}
}

// Voce RIP-S-55, in parte.
// Nel figlio (gestrip image-worker comprimi) gli stessi byte della compressione nel processo; i rifiuti sono ErrImmagine.
func TestLavoratoreComprimi(t *testing.T) {
	l := lavoratore(t)
	in := sintetiche.JPEG(sintetiche.Gradiente(1500, 900, 6), sintetiche.OpzioniJPEG{Orientamento: 3})
	atteso := compressa(t, in)
	if avuto, err := l.Comprimi(ctx, in); err != nil || !bytes.Equal(avuto, atteso) {
		t.Fatalf("comprimi nel figlio: %d byte, %v; attesi %d", len(avuto), err, len(atteso))
	}
	for _, c := range []struct {
		cosa string
		in   []byte
	}{
		{"byte a caso", []byte("not an image")},
		{"niente", nil},
		{"oltre 16 MiB", make([]byte, MaxByteUscita+1)},
	} {
		if out, err := l.Comprimi(ctx, c.in); !errors.Is(err, ErrImmagine) || out != nil {
			t.Errorf("%s: %d byte, %v", c.cosa, len(out), err)
		}
	}
	// Il figlio vero, avviato come gestrip image-worker comprimi (mai Figlio nel processo dei test: si darebbe i limiti).
	cmd := exec.Command(os.Args[0], ComandoFiglio, OpComprimi)
	cmd.Stdin = bytes.NewReader(sintetiche.PNG(8, 8, 1))
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := figlitest.Avvia(t, cmd).Wait(); err != nil {
		t.Fatal(err)
	}
	if l, a, _ := dimensioniPNG(t, out.Bytes()); l != 8 || a != 8 {
		t.Errorf("figlio comprimi: %d×%d", l, a)
	}
}

// Voce RIP-S-55, in parte.
// Le opzioni dei codificatori: per ogni formato il risultato è proprio la foto raddrizzata e nel riquadro codificata con
// le opzioni dello script (JPEG qualità 80, PNG con la compressione più forte, WebP qualità 80 metodo 4).
func TestComprimiOpzioniDelFormato(t *testing.T) {
	for _, c := range []struct {
		cosa     string
		in       []byte
		codifica func(*bytes.Buffer, image.Image) error
	}{
		{"JPEG", sintetiche.JPEG(sintetiche.Gradiente(1500, 900, 1), sintetiche.OpzioniJPEG{}), func(b *bytes.Buffer, m image.Image) error {
			return jpeg.Encode(b, m, &jpeg.Options{Quality: 80})
		}},
		{"PNG", sintetiche.PNG(1400, 700, 2), func(b *bytes.Buffer, m image.Image) error {
			return (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(b, m)
		}},
		{"WebP", sintetiche.WebP(1600, 1200, 3), func(b *bytes.Buffer, m image.Image) error {
			return webp.Encode(b, m, webp.Options{Quality: 80, Method: 4})
		}},
	} {
		_, m, err := raddrizzataNelRiquadro(c.in, MaxPixelMiniatura, 1280)
		if err != nil {
			t.Fatal(err)
		}
		var atteso bytes.Buffer
		if err := c.codifica(&atteso, m); err != nil {
			t.Fatal(err)
		}
		if out := compressa(t, c.in); !bytes.Equal(out, atteso.Bytes()) {
			t.Errorf("%s: %d byte, attesi %d", c.cosa, len(out), atteso.Len())
		}
	}
}

// Voce RIP-S-55, in parte.
// Revisione della 143: un risultato grande (un PNG 1280² di rumore, quasi 5 MB senza perdita) esce intero, nel processo e
// dal figlio: il limite dell'uscita è MaxByteUscita (16 MiB), non quello della miniatura.
func TestComprimiRisultatoGrande(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 1280, 1280))
	s := uint32(12345)
	for i := range m.Pix {
		s ^= s << 13
		s ^= s >> 17
		s ^= s << 5
		m.Pix[i] = byte(s)
		if i%4 == 3 {
			m.Pix[i] = 0xff
		}
	}
	in := sintetiche.CodificaPNG(m)
	atteso := compressa(t, in)
	if len(atteso) <= 4<<20 {
		t.Fatalf("la foto di prova pesa solo %d byte", len(atteso))
	}
	if avuto, err := lavoratore(t).Comprimi(ctx, in); err != nil || !bytes.Equal(avuto, atteso) {
		t.Fatalf("nel figlio: %d byte, %v; attesi %d", len(avuto), err, len(atteso))
	}
}
