package web

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/imaging"
)

// Il caricamento del logo (slice 171, ADM-05): BrandingController.update/2 e la sezione «Logo e icone» di ShopLive dello
// standalone (go-baseline). Immagini inventate, generate qui; il disegno gira nel processo (disegnoQui).

type disegnoQui struct{}

func (disegnoQui) Marchio(_ context.Context, in []byte, s imaging.SceltaMarchio) (imaging.Marchio, error) {
	return imaging.DisegnaMarchio(in, s)
}

// facceLogo sono le facce con l'archivio e il disegnatore del logo.
func facceLogo(t *testing.T) *provaAnteprima {
	t.Helper()
	p := facceAnteprima(t, indirizzoPubblicoProva)
	p.b.ConMarchio(disegnoQui{})
	return p
}

// caricaLogo manda il modulo #logo-form come il browser: il token, il file nel campo logo, poi modalita, sfondo e
// margine dati (i campi dopo il file, come nella pagina).
func (b *browser) caricaLogo(nome string, dati []byte, coda ...string) risposta {
	b.t.Helper()
	var file []fileProva
	if nome != "-" {
		file = []fileProva{{campo: "logo", nome: nome, tipo: "image/png", dati: dati}}
	}
	var c [][2]string
	for i := 0; i+1 < len(coda); i += 2 {
		c = append(c, [2]string{coda[i], coda[i+1]})
	}
	corpo, tipo := corpoMultipart(b.t, [][2]string{{"_csrf_token", b.token}}, file, c)
	return b.inviaCorpo("/settings/logo", tipo, bytes.NewReader(corpo), nil)
}

// righeDelLogo è quante righe di immagini_negozio e d'audit «branding.updated» ci sono.
func (p *provaAnteprima) righeDelLogo(t *testing.T) int {
	t.Helper()
	return contaRighe(t, p.d, `SELECT count(*) FROM immagini_negozio`) + contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'branding.updated'`)
}

// inventario: ADM-05
// La sezione «Logo e icone» della pagina del negozio, dopo la stima come in ShopLive: la frase, l'anteprima del logo
// (senza versione senza logo), il modulo #logo-form multipart verso /settings/logo con il token in testa, il file
// obbligatorio con i tipi ammessi, le quattro modalità con le etichette dello standalone, il colore e il margine 0-30
// con le scelte predefinite, il pulsante.
func TestSezioneLogo(t *testing.T) {
	p := facceLogo(t)
	b := titolareDentro(t, p.interna)
	r := b.vai("GET", rottaNegozio, nil, nil)
	contiene(t, "pagina", r.corpo, `<section id="shop-logo" class="negozio-sezione">`, `<h2>Logo e icone</h2>`,
		`Il logo compare nella barra dell'app; le icone dell'app installabile vengono rigenerate da questo logo. Scegli un'immagine JPG, PNG o WebP fino a 8 MB.`,
		`<img id="logo-preview" src="/branding/logo.jpg" alt="Logo attuale" class="logo-anteprima">`,
		`<form id="logo-form" action="/settings/logo" method="post" enctype="multipart/form-data" data-invio-unico>`+"\n"+`<input name="_csrf_token" type="hidden" value="`,
		`<input id="logo-file" type="file" name="logo" accept="image/jpeg,image/png,image/webp" required>`,
		`<select id="logo-mode" name="modalita"><option value="centrato_sfondo" selected>Centrato su sfondo</option><option value="centrato_trasparente">Centrato, sfondo trasparente</option><option value="crop">Ritaglia al quadrato</option><option value="stira">Adatta stirando</option></select>`,
		`<input id="logo-background" type="color" name="sfondo" value="#FFFFFF">`,
		`<input id="logo-margin" type="number" name="margine" min="0" max="30" value="0">`,
		`<button type="submit">Carica logo e rigenera le icone</button>`)
	if strings.Index(r.corpo, `id="shop-estimate"`) > strings.Index(r.corpo, `id="shop-logo"`) {
		t.Error("la sezione del logo viene prima della stima")
	}
}

// inventario: ADM-05
// Un caricamento riuscito: ritorno a /settings/shop con «Logo aggiornato. Le icone PWA sono state rigenerate.», le tre
// immagini servite subito, l'anteprima con la versione del logo (?v= con i primi 12 caratteri della chiave) e il modulo
// con le ultime scelte (riportate: il margine troncato).
func TestCaricaLogo(t *testing.T) {
	p := facceLogo(t)
	b := titolareDentro(t, p.interna)
	b.vai("GET", rottaNegozio, nil, nil)
	r := b.caricaLogo("negozio.png", immagineProva(t, 90, false), "modalita", "crop", "sfondo", "#123456", "margine", "10.9")
	if !redirectA(r, rottaNegozio) {
		t.Fatalf("atteso il ritorno alla pagina, avuto %d %q", r.codice, r.location)
	}
	r = b.vai("GET", rottaNegozio, nil, nil)
	v, err := p.b.VersioneLogo(context.Background())
	if err != nil || len(v) != 12 {
		t.Fatalf("versione %q %v", v, err)
	}
	contiene(t, "dopo", r.corpo, `<div role="status" class="flash flash-info">Logo aggiornato. Le icone PWA sono state rigenerate.</div>`,
		`<img id="logo-preview" src="/branding/logo.jpg?v=`+v+`"`, `<option value="crop" selected>Ritaglia al quadrato</option>`,
		`name="sfondo" value="#123456">`, `name="margine" min="0" max="30" value="10">`)
	for _, c := range []struct{ percorso, tipo string }{{"/branding/logo.jpg", "image/jpeg"}, {"/branding/icon-192.png", "image/png"}, {"/branding/icon-512.png", "image/png"}} {
		if r := b.vai("GET", c.percorso, nil, nil); r.codice != 200 || r.h.Get("Content-Type") != c.tipo+"; charset=utf-8" {
			t.Errorf("%s: %d %q", c.percorso, r.codice, r.h.Get("Content-Type"))
		}
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'branding.updated' AND attore = 'titolare@esempio.it'`); n != 1 {
		t.Errorf("audit %d", n)
	}
}

// inventario: ADM-05
// I rifiuti tornano alla pagina con il messaggio e non scrivono niente: un file che non è un'immagine, un GIF, un file
// vuoto «Il file deve essere un'immagine JPG, PNG o WebP (fino a 16 megapixel).»; nessun file, un campo file senza scelta
// (nome vuoto), un modulo senza file (urlencoded) o con logo come testo «Nessun file selezionato.».
func TestCaricaLogoRifiuti(t *testing.T) {
	p := facceLogo(t)
	b := titolareDentro(t, p.interna)
	b.vai("GET", rottaNegozio, nil, nil)
	nonImmagine := `<div role="alert" class="flash flash-errore">Il file deve essere un&#39;immagine JPG, PNG o WebP (fino a 16 megapixel).</div>`
	nessuno := `<div role="alert" class="flash flash-errore">Nessun file selezionato.</div>`
	for _, c := range []struct {
		cosa   string
		invia  func() risposta
		atteso string
	}{
		{"testo", func() risposta { return b.caricaLogo("logo.png", []byte("non sono un'immagine")) }, nonImmagine},
		{"GIF", func() risposta { return b.caricaLogo("logo.gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")) }, nonImmagine},
		{"vuoto", func() risposta { return b.caricaLogo("logo.png", nil) }, nonImmagine},
		{"senza file", func() risposta { return b.caricaLogo("-", nil, "modalita", "crop") }, nessuno},
		{"campo senza scelta", func() risposta { return b.caricaLogo("", nil) }, nessuno},
		{"logo come testo dopo il file", func() risposta { return b.caricaLogo("logo.png", immagineProva(t, 20, false), "logo", "x") }, nessuno},
		{"urlencoded", func() risposta {
			return b.vai("POST", "/settings/logo", url.Values{"_csrf_token": {b.token}, "logo": {"x"}}, nil)
		}, nessuno},
	} {
		r := c.invia()
		if !redirectA(r, rottaNegozio) {
			t.Errorf("%s: %d %q", c.cosa, r.codice, r.location)
			continue
		}
		contiene(t, c.cosa, b.vai("GET", rottaNegozio, nil, nil).corpo, c.atteso)
	}
	if n := p.righeDelLogo(t); n != 0 {
		t.Errorf("i rifiuti hanno scritto %d righe", n)
	}
}

// inventario: ADM-05
// Il corpo oltre gli 8 000 000 di byte di Plug.Parsers (contati sui contenuti delle parti, come Plug: qui il token, il
// file e «crop») è il 413 e non scrive niente; a 8 000 000 esatti il file passa al disegno (qui rifiutato perché non è
// un'immagine). Il limite è scritto qui con il numero, non con la costante.
func TestCaricaLogoTroppoGrande(t *testing.T) {
	p := facceLogo(t)
	b := titolareDentro(t, p.interna)
	b.vai("GET", rottaNegozio, nil, nil)
	esatto := 8_000_000 - len(b.token) - len("crop")
	r := b.caricaLogo("grande.png", bytes.Repeat([]byte("x"), esatto+1), "modalita", "crop")
	if r.codice != http.StatusRequestEntityTooLarge || r.corpo != "Request Entity Too Large" {
		t.Errorf("oltre il limite: %d %q", r.codice, r.corpo)
	}
	r = b.caricaLogo("esatto.png", bytes.Repeat([]byte("x"), esatto), "modalita", "crop")
	if !redirectA(r, rottaNegozio) {
		t.Errorf("al limite: %d", r.codice)
	}
	if n := p.righeDelLogo(t); n != 0 {
		t.Errorf("scritte %d righe", n)
	}
}

// inventario: ADM-05
// Solo il titolare (la riga della tabella dei permessi): il dipendente va alla home, chi non è entrato al login, un
// modulo senza token è il 403; nessuno scrive niente.
func TestCaricaLogoSoloTitolare(t *testing.T) {
	p := facceLogo(t)
	dip := dipendenteDentro(t, p.interna)
	dip.vai("GET", "/", nil, nil)
	if r := dip.caricaLogo("logo.png", immagineProva(t, 20, false)); !redirectA(r, "/") {
		t.Errorf("dipendente: %d %q", r.codice, r.location)
	}
	tit := titolareDentro(t, p.interna)
	tit.vai("GET", rottaNegozio, nil, nil)
	corpo, tipo := corpoMultipart(t, nil, []fileProva{{campo: "logo", nome: "logo.png", tipo: "image/png", dati: immagineProva(t, 20, false)}}, nil)
	if r := tit.inviaCorpo("/settings/logo", tipo, bytes.NewReader(corpo), nil); r.codice != http.StatusForbidden {
		t.Errorf("senza token: %d", r.codice)
	}
	anon := nuovoBrowser(t, p.interna)
	anon.vai("GET", "/login", nil, nil)
	if r := anon.caricaLogo("logo.png", immagineProva(t, 20, false)); !redirectA(r, "/login") {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	if n := p.righeDelLogo(t); n != 0 {
		t.Errorf("scritte %d righe", n)
	}
}

// logoGuasto avvolge le buste: il salvataggio del logo non riesce come un archivio o un database guasti.
type logoGuasto struct{ Buste }

func (logoGuasto) SostituisciLogo(context.Context, []byte, buste.ModuloLogo, audit.Contesto) (buste.SceltaLogo, error) {
	return buste.SceltaLogo{}, errors.Join(buste.ErrLogoNonSalvato, errors.New("disco pieno"))
}

// inventario: ADM-05
// Il logo che non si salva (archivio o database): «Logo non salvato: riprova.» e una riga nel registro.
func TestCaricaLogoNonSalvato(t *testing.T) {
	var reg bytes.Buffer
	h, _ := facciaConBusteCon(t, &reg, func(b Buste) Buste { return logoGuasto{b} })
	b := titolareDentro(t, h)
	b.vai("GET", rottaNegozio, nil, nil)
	if r := b.caricaLogo("logo.png", immagineProva(t, 20, false)); !redirectA(r, rottaNegozio) {
		t.Fatalf("%d %q", r.codice, r.location)
	}
	contiene(t, "pagina", b.vai("GET", rottaNegozio, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Logo non salvato: riprova.</div>`)
	contiene(t, "registro", reg.String(), "logo non salvato")
}

// inviaLogo manda /settings/logo con la query q, i campi di testa (dopo il token), i file e i campi di coda.
func (b *browser) inviaLogo(q string, testa [][2]string, file []fileProva, coda [][2]string) risposta {
	b.t.Helper()
	corpo, tipo := corpoMultipart(b.t, append([][2]string{{"_csrf_token", b.token}}, testa...), file, coda)
	return b.inviaCorpo("/settings/logo"+q, tipo, bytes.NewReader(corpo), nil)
}

// inventario: ADM-05
// I parametri come quelli di Phoenix: la query vale come il corpo e il corpo vince (Plug.Parsers fonde i parametri del
// corpo sopra quelli della query); per ogni nome vale l'ultima parte, anche per il file (un logo che non è
// un'immagine seguito da uno buono passa, e al contrario no); una parte file chiamata modalita, sfondo o margine è un
// %Plug.Upload{} e riporta al predefinito.
func TestCaricaLogoParametri(t *testing.T) {
	p := facceLogo(t)
	b := titolareDentro(t, p.interna)
	b.vai("GET", rottaNegozio, nil, nil)
	buona := fileProva{campo: "logo", nome: "logo.png", tipo: "image/png", dati: immagineProva(t, 20, false)}
	finta := fileProva{campo: "logo", nome: "finto.png", tipo: "image/png", dati: []byte("non sono un'immagine")}
	comeFile := func(campo string) fileProva {
		return fileProva{campo: campo, nome: "x.txt", tipo: "text/plain", dati: []byte("crop")}
	}
	for _, c := range []struct {
		cosa   string
		q      string
		testa  [][2]string
		file   []fileProva
		coda   [][2]string
		attesa buste.SceltaLogo
	}{
		{"solo la query", "?modalita=stira&sfondo=%23123456&margine=7", nil, []fileProva{buona}, nil, buste.SceltaLogo{Modalita: "stira", Sfondo: "#123456", Margine: 7}},
		{"il corpo vince sulla query", "?modalita=stira&margine=7", nil, []fileProva{buona}, [][2]string{{"modalita", "crop"}, {"margine", "3"}}, buste.SceltaLogo{Modalita: "crop", Sfondo: "#FFFFFF", Margine: 3}},
		{"l'ultima modalità vince", "", [][2]string{{"modalita", "stira"}}, []fileProva{buona}, [][2]string{{"modalita", "centrato_trasparente"}, {"modalita", "crop"}}, buste.SceltaLogo{Modalita: "crop", Sfondo: "#FFFFFF", Margine: 0}},
		{"campi come file", "?modalita=stira&sfondo=%23123456&margine=7", [][2]string{{"modalita", "crop"}, {"sfondo", "#654321"}, {"margine", "5"}},
			[]fileProva{buona, comeFile("modalita"), comeFile("sfondo"), comeFile("margine")}, nil, buste.SceltaLogo{Modalita: "centrato_sfondo", Sfondo: "#FFFFFF", Margine: 0}},
		{"l'ultimo file vince", "", nil, []fileProva{finta, buona}, [][2]string{{"modalita", "stira"}}, buste.SceltaLogo{Modalita: "stira", Sfondo: "#FFFFFF", Margine: 0}},
	} {
		if r := b.inviaLogo(c.q, c.testa, c.file, c.coda); !redirectA(r, rottaNegozio) {
			t.Errorf("%s: %d %q", c.cosa, r.codice, r.location)
			continue
		}
		contiene(t, c.cosa, b.vai("GET", rottaNegozio, nil, nil).corpo, `<div role="status" class="flash flash-info">Logo aggiornato.`)
		if s, err := p.b.PreferenzeLogo(context.Background()); err != nil || s != c.attesa {
			t.Errorf("%s: %+v %v, attesa %+v", c.cosa, s, err, c.attesa)
		}
	}
	if r := b.inviaLogo("", nil, []fileProva{buona, finta}, nil); !redirectA(r, rottaNegozio) {
		t.Fatalf("file buono poi finto: %d", r.codice)
	}
	contiene(t, "file buono poi finto", b.vai("GET", rottaNegozio, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Il file deve essere`)
}

// inventario: ADM-05
// Il figlio delle immagini che non parte (l'eseguibile manca) è il 500, come System.cmd che solleva con :enoent nello
// standalone, non «Il file deve essere…»; niente si scrive.
func TestCaricaLogoFiglioNonPartito(t *testing.T) {
	p := facceLogo(t)
	p.b.ConMarchio(&imaging.Lavoratore{Eseguibile: "/percorso/che/non/esiste/gestrip"})
	b := titolareDentro(t, p.interna)
	b.vai("GET", rottaNegozio, nil, nil)
	r := b.caricaLogo("logo.png", immagineProva(t, 20, false))
	if r.codice != http.StatusInternalServerError {
		t.Errorf("%d %q", r.codice, r.location)
	}
	if n := p.righeDelLogo(t); n != 0 {
		t.Errorf("scritte %d righe", n)
	}
}
