package buste

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/L0cutus/gestrip/internal/media"
)

// Le immagini del negozio in lettura (slice 170): Branding.read/1 e Branding.logo_version/0 dello standalone
// (go-baseline). Immagini inventate, generate qui.

// pngProva è un PNG inventato di lato×lato (una sfumatura).
func pngProva(t *testing.T, lato int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, lato, lato))
	for y := range lato {
		for x := range lato {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// conImmagini sono le buste con l'archivio dei media, e la sua cartella.
func conImmagini(t *testing.T) (*Buste, string) {
	t.Helper()
	b, p := conFoto(t)
	return b, p.mediaDi
}

// mettiImmagine salva b nell'archivio e scrive la riga dell'immagine tipo, come la lascia l'import.
func mettiImmagine(t *testing.T, b *Buste, tipo, mime string, dati []byte) string {
	t.Helper()
	k, err := b.archivio.Salva(dati)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(dati)
	esegui(t, b.d, `INSERT INTO immagini_negozio (tipo, chiave, nome_file, tipo_mime, byte, sha256, importata_il)
		VALUES (?, ?, 'logo.jpg', ?, ?, ?, '2026-12-07T10:00:00.000000Z')`, tipo, k, mime, len(dati), h[:])
	return k
}

// inventario: ADM-05
// Senza la riga il negozio non ha l'immagine (il chiamante serve il ripiego), e la versione del logo è vuota;
// un tipo che non è dei tre è come uno che manca (read(_kind)).
func TestImmagineNegozioSenzaRiga(t *testing.T) {
	b, _ := conImmagini(t)
	for _, tipo := range []string{TipoLogo, TipoIcona192, TipoIcona512, "altro", "../logo"} {
		im, ok, err := b.LeggiImmagineNegozio(ctx, tipo)
		if err != nil || ok || im.Byte != nil {
			t.Errorf("%s: %v %v %v", tipo, ok, err, im)
		}
	}
	if v, err := b.VersioneLogo(ctx); err != nil || v != "" {
		t.Errorf("versione senza logo: %q %v", v, err)
	}
}

// inventario: ADM-05
// Con la riga e il file giusto: i byte, il tipo salvato e la chiave; la versione del logo sono i primi 12
// caratteri della sua chiave (non di quelle delle icone).
func TestImmagineNegozioLetta(t *testing.T) {
	b, _ := conImmagini(t)
	logo, i192 := pngProva(t, 40), pngProva(t, 192)
	kLogo := mettiImmagine(t, b, TipoLogo, "image/jpeg", logo)
	k192 := mettiImmagine(t, b, TipoIcona192, "image/png", i192)
	im, ok, err := b.LeggiImmagineNegozio(ctx, TipoLogo)
	if err != nil || !ok || !bytes.Equal(im.Byte, logo) || im.TipoMime != "image/jpeg" || im.Chiave != kLogo {
		t.Errorf("logo: %v %v %q %q", ok, err, im.TipoMime, im.Chiave)
	}
	im, ok, err = b.LeggiImmagineNegozio(ctx, TipoIcona192)
	if err != nil || !ok || !bytes.Equal(im.Byte, i192) || im.TipoMime != "image/png" || im.Chiave != k192 {
		t.Errorf("icona 192: %v %v %q", ok, err, im.TipoMime)
	}
	if _, ok, err := b.LeggiImmagineNegozio(ctx, TipoIcona512); ok || err != nil {
		t.Errorf("icona 512 senza riga: %v %v", ok, err)
	}
	if v, err := b.VersioneLogo(ctx); err != nil || v != kLogo[:12] {
		t.Errorf("versione: %q %v", v, err)
	}
}

// inventario: ADM-05
// verify/1: i byte si rileggono e si confrontano a ogni lettura con dimensione e SHA-256 salvati; un file cambiato,
// tolto, sostituito da un link, o una dimensione diversa nella riga è un'immagine guasta (503 nel web), mai byte
// serviti. Senza archivio non si legge niente: anche quello è guasto, non «senza logo».
func TestImmagineNegozioGuasta(t *testing.T) {
	casi := []struct {
		nome   string
		rovina func(t *testing.T, b *Buste, dir, k string)
	}{
		{"byte cambiati", func(t *testing.T, _ *Buste, dir, k string) {
			p := filepath.Join(dir, k)
			if err := os.Chmod(p, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("non è più il logo"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		// Stessa lunghezza, un byte diverso: lo prende solo il controllo dello SHA-256 (revisione della 170).
		{"un byte cambiato, stessa lunghezza", func(t *testing.T, _ *Buste, dir, k string) {
			p := filepath.Join(dir, k)
			dati, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			dati[len(dati)/2] ^= 0xff
			if err := os.Chmod(p, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, dati, 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"file tolto", func(t *testing.T, _ *Buste, dir, k string) {
			if err := os.Remove(filepath.Join(dir, k)); err != nil {
				t.Fatal(err)
			}
		}},
		{"un link al posto del file", func(t *testing.T, _ *Buste, dir, k string) {
			p := filepath.Join(dir, k)
			vero := filepath.Join(t.TempDir(), "vero")
			dati, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(vero, dati, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(vero, p); err != nil {
				t.Fatal(err)
			}
		}},
		{"dimensione diversa nella riga", func(t *testing.T, b *Buste, _, _ string) {
			esegui(t, b.d, `UPDATE immagini_negozio SET byte = byte + 1`)
		}},
		{"senza archivio", func(_ *testing.T, b *Buste, _, _ string) { b.archivio = nil }},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			b, dir := conImmagini(t)
			k := mettiImmagine(t, b, TipoIcona512, "image/png", pngProva(t, 64))
			c.rovina(t, b, dir, k)
			im, ok, err := b.LeggiImmagineNegozio(ctx, TipoIcona512)
			if !errors.Is(err, ErrImmagineGuasta) || ok || im.Byte != nil {
				t.Errorf("%v %v %d byte", ok, err, len(im.Byte))
			}
		})
	}
}

// Il nome del file nella riga non conta per la lettura: i byte si cercano solo per chiave, nella cartella
// dell'archivio (mai un percorso dal client o dalla riga).
func TestImmagineNegozioSoloPerChiave(t *testing.T) {
	b, dir := conImmagini(t)
	dati := pngProva(t, 32)
	mettiImmagine(t, b, TipoLogo, "image/png", dati)
	esegui(t, b.d, `UPDATE immagini_negozio SET nome_file = '../../etc/passwd'`)
	im, ok, err := b.LeggiImmagineNegozio(ctx, TipoLogo)
	if err != nil || !ok || !bytes.Equal(im.Byte, dati) {
		t.Errorf("%v %v", ok, err)
	}
	if filepath.Dir(filepath.Join(dir, im.Chiave)) != dir || !media.ChiaveValida(im.Chiave) {
		t.Errorf("chiave %q", im.Chiave)
	}
}
