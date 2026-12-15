package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	pngenc "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/media"
)

// Il logo e le icone del negozio in lettura (slice 170): BrandingController.logo/2, icon_192/2, icon_512/2
// dello standalone (go-baseline), su tutte e due le facce, senza sessione. Immagini inventate, generate qui.

// immagineProva è un'immagine inventata lato×lato, PNG o JPEG.
func immagineProva(t *testing.T, lato int, comeJPEG bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, lato, lato))
	for y := range lato {
		for x := range lato {
			img.Set(x, y, color.RGBA{R: uint8(x * 3), G: 120, B: uint8(y * 5), A: 255})
		}
	}
	var b bytes.Buffer
	var err error
	if comeJPEG {
		err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 90})
	} else {
		err = pngenc.Encode(&b, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// mettiImmagineNegozio salva dati nell'archivio delle facce e scrive la riga di immagini_negozio, come l'import.
func (p *provaAnteprima) mettiImmagineNegozio(t *testing.T, tipo, mime string, dati []byte) string {
	t.Helper()
	k, err := media.Nuovo(media.CartellaDi(filepath.Join(p.dir, "gestrip.db"))).Salva(dati)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(dati)
	eseguiSQL(t, p.d, `INSERT INTO immagini_negozio (tipo, chiave, nome_file, tipo_mime, byte, sha256, importata_il)
		VALUES (?, ?, 'x', ?, ?, ?, '2026-12-07T10:00:00.000000Z')`, tipo, k, mime, len(dati), h[:])
	return k
}

const cacheImmagini = "public, max-age=300, must-revalidate"

// controllaImmagine vuole un 200 con i byte, il tipo con il charset (put_resp_content_type), la cache di 5 minuti,
// nessun cookie e nessuna delle intestazioni delle pagine (la rotta è fuori da :browser nello standalone).
func controllaImmagine(t *testing.T, cosa string, r risposta, tipo string, attesi []byte) {
	t.Helper()
	if r.codice != http.StatusOK || r.corpo != string(attesi) || r.h.Get("Content-Type") != tipo+"; charset=utf-8" ||
		r.h.Get("Cache-Control") != cacheImmagini || r.h.Get("Set-Cookie") != "" {
		t.Errorf("%s: %d %q %q, %d byte (attesi %d)", cosa, r.codice, r.h.Get("Content-Type"), r.h.Get("Cache-Control"), len(r.corpo), len(attesi))
	}
	for k := range intestazioniPagina {
		if k == ovunque {
			if r.h.Get(k) != "nosniff" {
				t.Errorf("%s: %s = %q", cosa, k, r.h.Get(k))
			}
			continue
		}
		if r.h.Get(k) != "" {
			t.Errorf("%s: %s = %q fuori da :browser", cosa, k, r.h.Get(k))
		}
	}
}

// inventario: ADM-05, ADM-07
// Senza logo caricato: le icone di ripiego (gli stessi byte dello standalone) e, al posto del logo, l'icona di
// GestRip da 192 (D-165: lo standalone serve images/logo.svg, il marchio di Phoenix). Su tutte e due le facce,
// anche con una query (la versione ?v=), senza sessione.
func TestImmaginiNegozioSenzaLogo(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	icona192, icona512 := leggiStatico("icon-192.png"), leggiStatico("icon-512.png")
	for nome, h := range map[string]http.Handler{"interna": p.interna, "pubblica": p.pubblica} {
		b := nuovoBrowser(t, h)
		controllaImmagine(t, nome+" logo", b.vai("GET", "/branding/logo.jpg", nil, nil), "image/png", icona192)
		controllaImmagine(t, nome+" logo con la versione", b.vai("GET", "/branding/logo.jpg?v=0123456789ab", nil, nil), "image/png", icona192)
		controllaImmagine(t, nome+" icona 192", b.vai("GET", "/branding/icon-192.png", nil, nil), "image/png", icona192)
		controllaImmagine(t, nome+" icona 512", b.vai("GET", "/branding/icon-512.png", nil, nil), "image/png", icona512)
	}
}

// inventario: ADM-05, ADM-07
// Con il logo importato (o caricato): i byte dell'archivio con il tipo salvato, su tutte e due le facce. Un
// percorso vicino non è un'immagine: niente file scelti dal client.
func TestImmaginiNegozioDalLogo(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	logo, i192, i512 := immagineProva(t, 60, true), immagineProva(t, 192, false), immagineProva(t, 512, false)
	p.mettiImmagineNegozio(t, "logo", "image/jpeg", logo)
	p.mettiImmagineNegozio(t, "icon_192", "image/png", i192)
	p.mettiImmagineNegozio(t, "icon_512", "image/png", i512)
	for nome, h := range map[string]http.Handler{"interna": p.interna, "pubblica": p.pubblica} {
		b := nuovoBrowser(t, h)
		controllaImmagine(t, nome+" logo", b.vai("GET", "/branding/logo.jpg", nil, nil), "image/jpeg", logo)
		controllaImmagine(t, nome+" logo con la versione", b.vai("GET", "/branding/logo.jpg?v=x", nil, nil), "image/jpeg", logo)
		controllaImmagine(t, nome+" icona 192", b.vai("GET", "/branding/icon-192.png", nil, nil), "image/png", i192)
		controllaImmagine(t, nome+" icona 512", b.vai("GET", "/branding/icon-512.png", nil, nil), "image/png", i512)
		for _, x := range []string{"/branding/logo.png", "/branding/", "/branding/icon-192.png/x", "/branding/..%2Fgestrip.db"} {
			if r := b.vai("GET", x, nil, nil); r.codice != http.StatusNotFound || strings.Contains(r.corpo, "\x89PNG") {
				t.Errorf("%s %s: %d", nome, x, r.codice)
			}
		}
	}
}

// inventario: ADM-05
// Un file rovinato (byte cambiati nell'archivio) o tolto: 503 senza corpo e senza tipo, la cache di Plug (nessuna
// copia pubblica), mai i byte; le altre immagini restano servite.
func TestImmaginiNegozioGuaste(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	logo := immagineProva(t, 60, true)
	kLogo := p.mettiImmagineNegozio(t, "logo", "image/jpeg", logo)
	k192 := p.mettiImmagineNegozio(t, "icon_192", "image/png", immagineProva(t, 192, false))
	i512 := immagineProva(t, 512, false)
	p.mettiImmagineNegozio(t, "icon_512", "image/png", i512)
	cartella := media.CartellaDi(filepath.Join(p.dir, "gestrip.db"))
	rovinato := filepath.Join(cartella, kLogo)
	if err := os.Chmod(rovinato, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rovinato, append([]byte{}, logo[:len(logo)-1]...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(cartella, k192)); err != nil {
		t.Fatal(err)
	}
	for nome, h := range map[string]http.Handler{"interna": p.interna, "pubblica": p.pubblica} {
		b := nuovoBrowser(t, h)
		for _, x := range []string{"/branding/logo.jpg", "/branding/icon-192.png"} {
			r := b.vai("GET", x, nil, nil)
			if r.codice != http.StatusServiceUnavailable || r.corpo != "" || len(r.h.Values("Content-Type")) != 0 ||
				r.h.Get("Cache-Control") != cacheBase || r.h.Get("Set-Cookie") != "" {
				t.Errorf("%s %s: %d %q %q, %d byte", nome, x, r.codice, r.h.Values("Content-Type"), r.h.Get("Cache-Control"), len(r.corpo))
			}
		}
		controllaImmagine(t, nome+" icona 512", b.vai("GET", "/branding/icon-512.png", nil, nil), "image/png", i512)
	}
}

// inventario: ADM-05
// Il logo nella barra di ogni pagina interna, accanto a «GestRip» (layouts.ex:62-66 e la barra della bottega,
// workshop_live.ex:1962): l'indirizzo senza versione, alt vuoto, la classe navbar-logo; il foglio gli dà la
// grandezza della barra (--navbar-logo-size, 2rem di partenza). Il login e le pagine pubbliche non hanno la barra.
func TestBarraConIlLogo(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	b := titolareDentro(t, p.interna)
	img := `<img src="/branding/logo.jpg" alt="" class="navbar-logo">`
	// /settings/shop ha anche l'anteprima della sezione «Logo e icone» (slice 171) e quella dei colori della barra (172).
	for x, quanti := range map[string]int{"/": 1, "/settings/shop": 3, "/audit": 1} {
		r := b.vai("GET", x, nil, nil)
		if r.codice != http.StatusOK || strings.Count(r.corpo, img) != 1 || strings.Count(r.corpo, "/branding/logo.jpg") != quanti {
			t.Errorf("%s: %d, logo %d volte", x, r.codice, strings.Count(r.corpo, img))
		}
		testata := r.corpo[strings.Index(r.corpo, `<header class="navbar`):]
		testata = testata[:strings.Index(testata, "</header>")]
		if !strings.Contains(testata, img) {
			t.Errorf("%s: il logo non è nella barra", x)
		}
	}
	if r := nuovoBrowser(t, p.interna).vai("GET", "/login", nil, nil); strings.Contains(r.corpo, "/branding/logo.jpg") {
		t.Error("il login ha il logo")
	}
	css := string(leggiStatico("app.css"))
	for _, s := range []string{".navbar-logo {", "height: var(--navbar-logo-size, 2rem);", "width: var(--navbar-logo-size, 2rem);",
		"border-radius: 9999px;", "background: #fff;", "object-fit: contain;"} {
		if !strings.Contains(css, s) {
			t.Errorf("app.css senza %q", s)
		}
	}
}

// inventario: ADM-07
// Il manifest e il titolo sotto l'icona su iOS dicono il nome del negozio dal profilo (OnlineSales.shop_name/0),
// «Negozio» senza profilo; il resto del manifest non cambia.
func TestManifestConIlNomeDelNegozio(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	b := titolareDentro(t, p.interna)
	atteso := func(nome string) string {
		return `{"background_color":"#b8960c","description":"Gestione riparazioni oreficeria","display":"standalone","icons":[{"purpose":"any","sizes":"192x192","src":"/branding/icon-192.png","type":"image/png"},{"purpose":"any maskable","sizes":"512x512","src":"/branding/icon-512.png","type":"image/png"}],"name":"` +
			nome + `","orientation":"portrait","scope":"/","short_name":"GestRip","start_url":"/","theme_color":"#b8960c"}`
	}
	for _, c := range []struct {
		sql, nome, html string
	}{
		{"", "Bottega di Prova", "Bottega di Prova"},
		{`UPDATE profilo_negozio SET nome = 'Oro & "Argento"'`, `Oro & \"Argento\"`, "Oro &amp; &#34;Argento&#34;"},
		{`DELETE FROM profilo_negozio`, "Negozio", "Negozio"},
	} {
		if c.sql != "" {
			eseguiSQL(t, p.d, c.sql)
		}
		r := nuovoBrowser(t, p.interna).vai("GET", "/manifest.webmanifest", nil, nil)
		if r.codice != http.StatusOK || r.corpo != atteso(c.nome) || r.h.Get("Content-Type") != "application/manifest+json; charset=utf-8" ||
			r.h.Get("Set-Cookie") != "" {
			t.Errorf("manifest %q: %d %s", c.nome, r.codice, r.corpo)
		}
		for _, x := range []string{"/", "/settings/shop"} {
			if testa := testaDi(b.vai("GET", x, nil, nil).corpo); !strings.Contains(testa, `<meta name="apple-mobile-web-app-title" content="`+c.html+`">`) {
				t.Errorf("%s %q: titolo iOS mancante", x, c.nome)
			}
		}
	}
}

// nomeGuasto avvolge le buste di una prova: con guasto acceso la lettura del profilo fallisce come un database guasto.
type nomeGuasto struct {
	Buste
	guasto *bool
}

func (n nomeGuasto) LeggiProfiloNegozio(ctx context.Context) (buste.ProfiloNegozio, error) {
	if *n.guasto {
		return buste.ProfiloNegozio{}, errors.New("guasto della lettura")
	}
	return n.Buste.LeggiProfiloNegozio(ctx)
}

// inventario: ADM-07
// Una pagina interna con il profilo del negozio che non si legge è il 500 con la riga nel registro, come il manifest e
// come lo standalone (OnlineSales.shop_name/0 solleva nel layout): niente ripiego «Negozio» (coordinatore, revisione
// della 170, nessuna D).
func TestPaginaInternaProfiloIlleggibile(t *testing.T) {
	var reg bytes.Buffer
	guasto := false
	h, _ := facciaConBusteCon(t, &reg, func(b Buste) Buste { return nomeGuasto{Buste: b, guasto: &guasto} })
	b := titolareDentro(t, h)
	if r := b.vai("GET", "/", nil, nil); r.codice != http.StatusOK {
		t.Fatalf("senza guasto: %d", r.codice)
	}
	guasto = true
	for _, x := range []string{"/", "/settings/shop"} {
		r := b.vai("GET", x, nil, nil)
		if r.codice != http.StatusInternalServerError || strings.Contains(r.corpo, "apple-mobile-web-app-title") {
			t.Errorf("%s con il profilo illeggibile: %d", x, r.codice)
		}
	}
	contiene(t, "registro", reg.String(), "profilo del negozio non letto per il guscio")
}
