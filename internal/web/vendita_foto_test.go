package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	pngenc "image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Le foto di una vendita (slice 151, VEN-08, VEN-09, VEN-10), come save-photo, remove-photo, la griglia #staff-photos di
// SalesLive e SalePhotoController.show/2 dello standalone a go-baseline e i loro test (sales_live_test.exs: «staff
// attaches a validated photo to a saved draft», «an issued sale's grid draws the sealed revision…»; sale_photos_test.exs),
// senza LiveView. Le immagini si fanno nel test; la normalizzazione gira nel processo del test.

type provaFotoVendite struct {
	provaVendite
	archivio    *media.Archivio
	caricamenti string
	reg         *registroSicuro
	v           *vendite.Vendite
}

// facciaFotoVendite è la faccia interna con account, vendite vere con l'archivio e il normalizzatore n (nil: quello vero,
// nel processo) e la cartella dei caricamenti.
func facciaFotoVendite(t *testing.T, n vendite.Normalizzatore) *provaFotoVendite {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Apri(conModello(t, filepath.Join(dir, "gestrip.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	inserisciConti(t, d, contiBase)
	if n == nil {
		n = normalizzaQui{}
	}
	p := &provaFotoVendite{provaVendite: provaVendite{d: d}, reg: &registroSicuro{}, caricamenti: filepath.Join(dir, "caricamenti")}
	p.archivio = media.Nuovo(media.CartellaDi(filepath.Join(dir, "gestrip.db")))
	p.v = vendite.Nuove(d, o).ConFoto(p.archivio, n)
	l := slog.New(slog.NewTextHandler(p.reg, &slog.HandlerOptions{Level: slog.LevelDebug}))
	dd := dipendenzeProva(&sondaFinta{pronto: true}, l, accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti, dd.Vendite, dd.Caricamenti = o, ratelimit.Nuovo(o), p.v, p.caricamenti
	p.h = mustInterna(t, dd)
	return p
}

// bozza scrive una bozza inventata e dà il suo id.
func (p *provaFotoVendite) bozza(t *testing.T) int64 {
	t.Helper()
	return p.vendita(t, "2026-11-03", "Etsy", "Anello inventato", "Acquirente Prova", "", 0, 0, nil, false)
}

// immagineVendita è il file di un PNG di 2×2 pixel del colore n, nel campo photo.
func immagineVendita(t *testing.T, n int, nome string) fileProva {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for x := range 2 {
		for y := range 2 {
			m.Set(x, y, color.RGBA{R: uint8(n * 41), G: uint8(200 - n*13), B: uint8(n * 7), A: 255})
		}
	}
	var b bytes.Buffer
	if err := pngenc.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return fileProva{campo: "photo", nome: nome, tipo: "image/png", dati: b.Bytes()}
}

// posizioniBozza sono le posizioni delle foto della bozza id nel database.
func (p *provaFotoVendite) posizioniBozza(t *testing.T, id int64) string {
	t.Helper()
	var s string
	if err := p.d.Lettura.QueryRow(`SELECT coalesce(group_concat(posizione, ','), '') FROM (SELECT posizione FROM foto_vendite
		WHERE vendita_id = ? ORDER BY posizione)`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// fotoSalvaBozza scrive a mano la foto della bozza alla posizione, con i byte dati nell'archivio.
func (p *provaFotoVendite) fotoSalvaBozza(t *testing.T, id, pos int64, b []byte) {
	t.Helper()
	k, err := p.archivio.Salva(b)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	if _, err := p.d.Scrittura.Exec(`INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256,
		creato_il) VALUES (?, ?, ?, 'photo.jpg', 'image/jpeg', ?, ?, '2026-11-20T09:00:00.000000Z')`, id, pos, k, len(b), h[:]); err != nil {
		t.Fatal(err)
	}
}

// revisioneSigillataConFoto scrive la revisione 1 sigillata della vendita con le foto date (posizione → byte).
func (p *provaFotoVendite) revisioneSigillataConFoto(t *testing.T, id int64, foto map[int64][]byte) {
	t.Helper()
	r := p.revisioneVendita(t, id, 1, "2026-10-15", "Anello inventato")
	for pos, b := range foto {
		k, err := p.archivio.Salva(b)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		if _, err := p.d.Scrittura.Exec(`INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file,
			tipo_mime, byte, sha256, creato_il) VALUES (?, ?, ?, 'photo.jpg', 'image/jpeg', ?, ?, '2026-11-20T09:00:00.000000Z')`,
			r, pos, k, len(b), h[:]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.d.Scrittura.Exec(`INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il)
		VALUES (?, '2026-11-20T09:00:00.000000Z')`, r); err != nil {
		t.Fatal(err)
	}
}

// conTokenVendite apre la home, così il browser ha il token della sessione dopo l'accesso, e lo dà.
func conTokenVendite(b *browser) *browser {
	b.t.Helper()
	b.vai("GET", "/", nil, nil)
	return b
}

func percorsoFotoVendita(id int64) string { return "/sales/" + sid(id) + "/foto" }

func moduloFotoAtteso(b *browser, id int64, sel string, quante int, errori ...string) string {
	disabled := ""
	if quante >= 6 {
		disabled = " disabled"
	}
	e := ""
	for _, x := range errori {
		e += `<p class="field-error">` + x + "</p>\n"
	}
	return `<form id="photo-form" action="/sales/` + sid(id) + `/foto` + sel + `" method="post" enctype="multipart/form-data" class="riquadro vendita-foto-modulo" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + b.token + `">
<p id="photo-count">Foto salvate: ` + sid(int64(quante)) + ` / 6</p>
<p class="vendita-foto-nota">Una foto per caricamento, JPEG/PNG/WebP, massimo 25 MiB. I metadati vengono rimossi.</p>
<input type="file" name="photo" accept=".jpg,.jpeg,.png,.webp" aria-label="Foto articolo">
` + e + `<button type="submit"` + disabled + `>Salva foto</button>
</form>`
}

func cellaFotoAttesa(b *browser, id, pos int64, sel string) string {
	return `<div class="vendita-foto-cella">
<img src="/sales/` + sid(id) + `/photos/` + sid(pos) + `" alt="Foto articolo ` + sid(pos) + `">
<form action="/sales/` + sid(id) + `/foto/` + sid(pos) + `/rimuovi` + sel + `" method="post" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + b.token + `">
<button type="submit" class="pulsante-contorno" data-confirm="Rimuovere la foto dalla bozza?">Rimuovi foto ` + sid(pos) + `</button>
</form>
</div>`
}

const (
	flashFotoSalvata   = `<div role="status" class="flash flash-info">Foto salvata.</div>`
	flashFotoRifiutata = `<div role="alert" class="flash flash-errore">Foto rifiutata: massimo sei immagini valide, solo su bozza salvata.</div>`
	flashRimozioneNo   = `<div role="alert" class="flash flash-errore">Rimozione non consentita.</div>`
)

// inventario: VEN-03, VEN-08, VEN-10
// La scheda di una bozza senza foto: la griglia vuota sotto il riquadro, il modulo del caricamento dopo quello della bozza
// («Foto salvate: 0 / 6», il testo dello standalone, il campo photo con i formati, «Salva foto»), con i filtri del
// registro nell'azione; con due foto le celle con «Rimuovi foto N» e la conferma; con sei «Salva foto» spento. Una
// vendita nuova non ha né griglia né caricamento.
func TestFotoVenditaGrigliaEModulo(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	id := p.bozza(t)
	for nome, b := range map[string]*browser{"titolare": conTokenVendite(titolareDentro(t, p.h)), "dipendente": conTokenVendite(dipendenteDentro(t, p.h))} {
		r := b.vai("GET", "/sales/"+sid(id)+"?stato=draft", nil, nil)
		contiene(t, nome, r.corpo, "</div>\n"+`<div id="staff-photos" class="vendita-foto">
</div>
<form id="sale-form"`, "</form>\n"+moduloFotoAtteso(b, id, "?stato=draft", 0))
		if i, j := strings.Index(r.corpo, `id="sale-form"`), strings.Index(r.corpo, `id="photo-form"`); i < 0 || j < i {
			t.Errorf("%s: il caricamento non è dopo il modulo della bozza", nome)
		}
		for _, u := range []string{"/sales/nuova", "/sales"} {
			nonContiene(t, nome+" "+u, b.vai("GET", u, nil, nil).corpo, `id="staff-photos"`, `id="photo-form"`)
		}
	}
	p.fotoSalvaBozza(t, id, 1, []byte("uno inventato"))
	p.fotoSalvaBozza(t, id, 3, []byte("tre inventato"))
	b := conTokenVendite(dipendenteDentro(t, p.h))
	r := b.vai("GET", "/sales/"+sid(id)+"?cerca=anello", nil, nil)
	contiene(t, "due foto", r.corpo, `<div id="staff-photos" class="vendita-foto">
`+cellaFotoAttesa(b, id, 1, "?cerca=anello")+"\n"+cellaFotoAttesa(b, id, 3, "?cerca=anello")+"\n</div>",
		moduloFotoAtteso(b, id, "?cerca=anello", 2))
	for _, pos := range []int64{2, 4, 5, 6} {
		p.fotoSalvaBozza(t, id, pos, []byte("altra inventata "+sid(pos)))
	}
	contiene(t, "sei foto", b.vai("GET", "/sales/"+sid(id), nil, nil).corpo, moduloFotoAtteso(b, id, "", 6))
}

// inventario: VEN-03, VEN-10
// Il rischio della slice: la scheda di una vendita emessa con le foto della bozza ancora nella tabella e una revisione
// sigillata con altre foto disegna le foto della revisione (l'indirizzo della posizione 2, che solo la revisione ha), mai
// la 1 che solo la bozza ha, senza «Rimuovi» e senza caricamento; i byte sono quelli della revisione.
func TestFotoVenditaEmessaSoloDellaRevisione(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Prova", "", 2026, 1, nil, false)
	p.fotoSalvaBozza(t, id, 1, []byte("della bozza, inventata"))
	p.revisioneSigillataConFoto(t, id, map[int64][]byte{2: []byte("della revisione, inventata")})
	b := conTokenVendite(titolareDentro(t, p.h))
	r := b.vai("GET", "/sales/"+sid(id), nil, nil)
	contiene(t, "scheda", r.corpo, `<div id="staff-photos" class="vendita-foto">
<div class="vendita-foto-cella">
<img src="/sales/`+sid(id)+`/photos/2" alt="Foto articolo 2">
</div>
</div>`)
	nonContiene(t, "scheda", r.corpo, `/photos/1"`, "Rimuovi foto", `id="photo-form"`)
	if r := b.vai("GET", "/sales/"+sid(id)+"/photos/2", nil, nil); r.codice != http.StatusOK || r.corpo != "della revisione, inventata" {
		t.Errorf("posizione 2: %d %q", r.codice, r.corpo)
	}
	if r := b.vai("GET", "/sales/"+sid(id)+"/photos/1", nil, nil); r.codice != http.StatusNotFound || r.corpo != msgFotoNonDisponibile {
		t.Errorf("posizione 1 della bozza: %d %q", r.codice, r.corpo)
	}
}

// inventario: VEN-08
// Il caricamento riuscito, per titolare e dipendente: la foto normalizzata in JPEG alla prima posizione libera, 302 alla
// scheda con i filtri, «Foto salvata.» una volta, il contatore e la cella; la riga sale.photo_added con l'attore; i file
// del caricamento tolti.
func TestCaricaFotoVendita(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	for i, nome := range []string{"titolare", "dipendente"} {
		b := conTokenVendite(map[string]func(*testing.T, http.Handler) *browser{"titolare": titolareDentro, "dipendente": dipendenteDentro}[nome](t, p.h))
		id := p.bozza(t)
		b.vai("GET", "/sales/"+sid(id), nil, nil)
		r := b.carica(percorsoFotoVendita(id)+"?stato=draft", immagineVendita(t, i, "IMG_0001.PNG"))
		if !redirectA(r, "/sales/"+sid(id)+"?stato=draft") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		r = b.vai("GET", r.location, nil, nil)
		contiene(t, nome, r.corpo, flashFotoSalvata, moduloFotoAtteso(b, id, "?stato=draft", 1), cellaFotoAttesa(b, id, 1, "?stato=draft"))
		nonContiene(t, nome, r.corpo, "flash-errore", "field-error")
		if strings.Contains(b.vai("GET", "/sales/"+sid(id), nil, nil).corpo, "Foto salvata.") {
			t.Errorf("%s: il messaggio resta", nome)
		}
		var nomeFile, tipo string
		if err := p.d.Lettura.QueryRow(`SELECT nome_file, tipo_mime FROM foto_vendite WHERE vendita_id = ?`, id).Scan(&nomeFile, &tipo); err != nil ||
			nomeFile != "photo.jpg" || tipo != "image/jpeg" {
			t.Errorf("%s: %q %q %v", nome, nomeFile, tipo, err)
		}
		email := map[string]string{"titolare": "titolare@esempio.it", "dipendente": "banco@esempio.it"}[nome]
		if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.photo_added' AND risorsa = 'sale' AND id_risorsa = ?
			AND attore = ? AND dati = '{"position":1}' AND ip IS NULL`, sid(id), email); n != 1 {
			t.Errorf("%s: audit %d", nome, n)
		}
		f := b.vai("GET", "/sales/"+sid(id)+"/photos/1", nil, nil)
		if f.codice != http.StatusOK || f.h.Get("Content-Type") != "image/jpeg" || media.TipoImmagine([]byte(f.corpo)) != media.TipoJPEG {
			t.Errorf("%s: la foto %d %q", nome, f.codice, f.h.Get("Content-Type"))
		}
	}
	if !(&provaCaricamento{caricamenti: p.caricamenti}).caricamentiVuoti(t) {
		t.Error("resti nei caricamenti")
	}
}

// erroriFoto sono gli errori sotto il campo del caricamento.
func erroriFoto(corpo string) []string {
	var v []string
	for _, riga := range strings.Split(corpo, "\n") {
		if x, ok := strings.CutPrefix(riga, `<p class="field-error">`); ok {
			v = append(v, strings.TrimSuffix(x, "</p>"))
		}
	}
	return v
}

// inventario: VEN-08
// I rifiuti del caricamento: nessun file; un formato fuori da .jpg .jpeg .png .webp (not_accepted) anche con l'estensione
// buona e il tipo sbagliato no (accepted?/2: basta uno dei due); oltre 25 MiB (too_large); più file nello stesso invio
// (too_many_files, e nessuna si salva, anche se sono tutte buone: correzione dopo la revisione); un file che non è
// un'immagine; la settima. Ogni volta «Foto rifiutata: …» in rosso sulla scheda e gli errori di LiveView sotto il campo,
// una volta sola.
func TestCaricaFotoVenditaRifiuti(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	b := conTokenVendite(titolareDentro(t, p.h))
	nonImmagine := fileProva{campo: "photo", nome: "finta.png", tipo: "image/png", dati: []byte("<svg onload='alert(1)'></svg>")}
	estensione := immagineVendita(t, 3, "foto.png")
	estensione.tipo = "application/octet-stream"
	tipo := immagineVendita(t, 4, "foto")
	// Una bozza sola, i casi in ordine: le posizioni salvate crescono fino alla sesta.
	sale := p.bozza(t)
	for _, c := range []struct {
		nome   string
		file   []fileProva
		esito  string
		errori []string
		dopo   string
	}{
		{"nessun file", nil, flashFotoRifiutata, nil, ""},
		{"campo vuoto", []fileProva{{campo: "photo", nome: "", tipo: "application/octet-stream"}}, flashFotoRifiutata, nil, ""},
		{"gif", []fileProva{gif("photo", "a.gif")}, "", []string{"Formato non supportato."}, ""},
		{"testo", []fileProva{{campo: "photo", nome: "nota.txt", tipo: "text/plain", dati: []byte("nota")}}, "", []string{"Formato non supportato."}, ""},
		{"grande", []fileProva{enorme("photo", "grande.jpg")}, "", []string{"Foto oltre il limite di 25 MiB."}, ""},
		{"non immagine", []fileProva{nonImmagine}, flashFotoRifiutata, nil, ""},
		{"due, la prima gif", []fileProva{gif("photo", "a.gif"), immagineVendita(t, 7, "b.png")}, "",
			[]string{"Una foto per volta.", "Formato non supportato."}, ""},
		{"solo estensione", []fileProva{estensione}, flashFotoSalvata, nil, "1"},
		{"solo tipo", []fileProva{tipo}, flashFotoSalvata, nil, "1,2"},
		{"due", []fileProva{immagineVendita(t, 5, "a.png"), immagineVendita(t, 6, "b.png")}, "", []string{"Una foto per volta."}, "1,2"},
		{"due, la seconda grande", []fileProva{immagineVendita(t, 8, "a.png"), enorme("photo", "b.jpg")}, "",
			[]string{"Una foto per volta.", "Foto oltre il limite di 25 MiB."}, "1,2"},
		{"tre buone", []fileProva{immagineVendita(t, 12, "a.png"), immagineVendita(t, 13, "b.png"), immagineVendita(t, 14, "c.png")},
			"", []string{"Una foto per volta."}, "1,2"},
		{"terza", []fileProva{immagineVendita(t, 15, "c.png")}, flashFotoSalvata, nil, "1,2,3"},
		{"quarta", []fileProva{immagineVendita(t, 16, "c.png")}, flashFotoSalvata, nil, "1,2,3,4"},
		{"quinta", []fileProva{immagineVendita(t, 9, "c.png")}, flashFotoSalvata, nil, "1,2,3,4,5"},
		{"sesta", []fileProva{immagineVendita(t, 10, "d.png")}, flashFotoSalvata, nil, "1,2,3,4,5,6"},
		{"settima", []fileProva{immagineVendita(t, 11, "e.png")}, flashFotoRifiutata, nil, "1,2,3,4,5,6"},
	} {
		r := b.carica(percorsoFotoVendita(sale), c.file...)
		if !redirectA(r, "/sales/"+sid(sale)) {
			t.Fatalf("%s: %d %q %q", c.nome, r.codice, r.location, r.corpo)
		}
		r = b.vai("GET", r.location, nil, nil)
		if c.esito == "" {
			// Con un errore di LiveView lo standalone non manda il modulo: solo gli errori sotto il campo (banco s151a).
			nonContiene(t, c.nome, r.corpo, "flash-errore", "flash-info")
		} else {
			contiene(t, c.nome, r.corpo, c.esito)
		}
		if got := erroriFoto(r.corpo); strings.Join(got, "|") != strings.Join(c.errori, "|") {
			t.Errorf("%s: errori %q, attesi %q", c.nome, got, c.errori)
		}
		if got := p.posizioniBozza(t, sale); got != c.dopo {
			t.Errorf("%s: posizioni %q, attese %q", c.nome, got, c.dopo)
		}
		if again := b.vai("GET", "/sales/"+sid(sale), nil, nil); len(erroriFoto(again.corpo)) != 0 || strings.Contains(again.corpo, "Foto rifiutata") {
			t.Errorf("%s: errori o messaggio rimasti", c.nome)
		}
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.photo_added'`); n != 6 {
		t.Errorf("audit %d", n)
	}
	// Gli errori del campo sono della loro vendita: un'altra bozza aperta subito dopo non li mostra, e li toglie.
	altra := p.bozza(t)
	b.carica(percorsoFotoVendita(sale), gif("photo", "x.gif"))
	if errs := erroriFoto(b.vai("GET", "/sales/"+sid(altra), nil, nil).corpo); len(errs) != 0 {
		t.Errorf("errori su un'altra bozza: %v", errs)
	}
	if errs := erroriFoto(b.vai("GET", "/sales/"+sid(sale), nil, nil).corpo); len(errs) != 0 {
		t.Errorf("errori rimasti dopo un'altra pagina: %v", errs)
	}
	// Un file solo oltre il limite del corpo (25 MiB e due MiB): la lettura si ferma, la voce è too_large, non il 413.
	enormissimo := fileProva{campo: "photo", nome: "enorme.jpg", tipo: "image/jpeg", dati: make([]byte, imaging.MaxByteIngresso+2<<20)}
	r := b.carica(percorsoFotoVendita(altra), enormissimo)
	if !redirectA(r, "/sales/"+sid(altra)) {
		t.Fatalf("oltre il corpo: %d %q", r.codice, r.location)
	}
	if got := erroriFoto(b.vai("GET", r.location, nil, nil).corpo); strings.Join(got, "|") != "Foto oltre il limite di 25 MiB." {
		t.Errorf("oltre il corpo: errori %v", got)
	}
	// Nessuno di questi rifiuti è un guasto: niente nel registro dell'applicazione.
	if strings.Contains(p.reg.String(), "foto della vendita non") {
		t.Errorf("rifiuti nel registro: %s", p.reg.String())
	}
	if !(&provaCaricamento{caricamenti: p.caricamenti}).caricamentiVuoti(t) {
		t.Error("resti nei caricamenti")
	}
}

// inventario: VEN-08
// Il caricamento su una vendita che non è più una bozza (emessa o chiusa: la scheda con «Foto rifiutata: …», senza il
// modulo), nel cestino, che non c'è o con un id illeggibile (il registro con i filtri e lo stesso messaggio, gli errori
// del campo non restano per un'altra pagina). Niente scritto.
func TestCaricaFotoVenditaNonBozza(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	b := conTokenVendite(dipendenteDentro(t, p.h))
	emessa := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Prova", "", 2026, 1, nil, false)
	chiusa := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Prova", "returned", 2026, 2, nil, false)
	cestino := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Prova", "", 0, 0, nil, true)
	for _, id := range []int64{emessa, chiusa} {
		r := b.carica(percorsoFotoVendita(id)+"?stato=issued", immagineVendita(t, 1, "a.png"))
		if !redirectA(r, "/sales/"+sid(id)+"?stato=issued") {
			t.Fatalf("%d: %d %q", id, r.codice, r.location)
		}
		r = b.vai("GET", r.location, nil, nil)
		contiene(t, "non bozza", r.corpo, flashFotoRifiutata)
		nonContiene(t, "non bozza", r.corpo, `id="photo-form"`)
	}
	for nome, u := range map[string]string{"cestino": sid(cestino), "assente": "999", "zero": "0", "testo": "abc"} {
		r := b.carica("/sales/"+u+"/foto?stato=draft", immagineVendita(t, 2, "a.png"))
		if !redirectA(r, "/sales?stato=draft") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		r = b.vai("GET", r.location, nil, nil)
		contiene(t, nome, r.corpo, flashFotoRifiutata)
		bz := p.bozza(t)
		if errs := erroriFoto(b.vai("GET", "/sales/"+sid(bz), nil, nil).corpo); len(errs) != 0 {
			t.Errorf("%s: errori su un'altra vendita %v", nome, errs)
		}
	}
	if n := p.conta(t, `SELECT count(*) FROM foto_vendite`) + p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.photo%'`); n != 0 {
		t.Errorf("scritto %d", n)
	}
	if strings.Contains(p.reg.String(), "foto della vendita non") {
		t.Errorf("rifiuti nel registro: %s", p.reg.String())
	}
}

// inventario: VEN-08
// I moduli che un browser non manda: un file in un altro campo (400), il token mancante (403), senza accesso (al login);
// gli errori del normalizzatore e del database: «Foto rifiutata: …» e una riga nel registro (mai il nome del file);
// la cartella dei caricamenti che non si crea: la pagina d'errore.
func TestCaricaFotoVenditaForgiatiEGuasti(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	id := p.bozza(t)
	b := conTokenVendite(titolareDentro(t, p.h))
	f := immagineVendita(t, 1, "segreto-nome.png")
	f.campo = "gallery"
	if r := b.carica(percorsoFotoVendita(id), f); r.codice != http.StatusBadRequest {
		t.Errorf("altro campo: %d", r.codice)
	}
	corpo, tipo := corpoMultipart(t, nil, []fileProva{immagineVendita(t, 1, "a.png")}, nil)
	if r := b.inviaCorpo(percorsoFotoVendita(id), tipo, bytes.NewReader(corpo), nil); r.codice != http.StatusForbidden {
		t.Errorf("senza token: %d", r.codice)
	}
	fuori := nuovoBrowser(t, p.h)
	if r := fuori.vai("GET", "/sales/"+sid(id)+"/photos/1", nil, nil); r.codice != http.StatusFound || r.location != "/login" {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	if p.posizioniBozza(t, id) != "" {
		t.Fatal("scritto")
	}
	for nome, err := range map[string]error{"risorse": errors.Join(imaging.ErrRisorse, errors.New("figlio")),
		"immagine": imaging.ErrImmagine, "altro": errors.New("disco pieno")} {
		q := facciaFotoVendite(t, normalizzaCon{err: err})
		bq := conTokenVendite(titolareDentro(t, q.h))
		bid := q.bozza(t)
		r := bq.carica(percorsoFotoVendita(bid), immagineVendita(t, 1, "segreto-nome.png"))
		r = bq.vai("GET", r.location, nil, nil)
		// D-48 estesa (Stefano 03/12/2026): il processo delle foto che non ce la fa adesso non è un rifiuto.
		if nome == "risorse" {
			contiene(t, nome, r.corpo, `<div role="alert" class="flash flash-errore">Foto non elaborata adesso: riprova tra poco.</div>`)
			nonContiene(t, nome, r.corpo, "Foto rifiutata")
		} else {
			contiene(t, nome, r.corpo, flashFotoRifiutata)
		}
		log := q.reg.String()
		if strings.Contains(log, "segreto-nome") {
			t.Errorf("%s: il nome del file nel registro", nome)
		}
		atteso := map[string]string{"risorse": "foto della vendita non elaborata adesso", "altro": "foto della vendita non salvata"}[nome]
		if atteso == "" && strings.Contains(log, "foto della vendita non") || atteso != "" && !strings.Contains(log, atteso) ||
			nome == "risorse" && strings.Contains(log, "non salvata") {
			t.Errorf("%s: registro %q", nome, log)
		}
	}
	q := facciaFotoVendite(t, nil)
	if _, err := q.d.Scrittura.Exec(`CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`); err != nil {
		t.Fatal(err)
	}
	bq := conTokenVendite(titolareDentro(t, q.h))
	bid := q.bozza(t)
	r := bq.carica(percorsoFotoVendita(bid), immagineVendita(t, 1, "a.png"))
	contiene(t, "audit", bq.vai("GET", r.location, nil, nil).corpo, flashFotoRifiutata)
	if q.posizioniBozza(t, bid) != "" || !strings.Contains(q.reg.String(), "foto della vendita non salvata") {
		t.Error("audit rotto: foto salvata o niente nel registro")
	}
}

// inventario: VEN-09
// remove-photo per titolare e dipendente: riuscita, la scheda con i filtri senza messaggio, la cella sparita, la riga
// sale.photo_removed con la posizione; una posizione che non c'è o scritta diversa, una vendita emessa: «Rimozione non
// consentita.» sulla scheda; nel cestino, che non c'è o con un id illeggibile: sul registro. Il token serve.
func TestRimuoviFotoVendita(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	for _, nome := range []string{"titolare", "dipendente"} {
		b := conTokenVendite(map[string]func(*testing.T, http.Handler) *browser{"titolare": titolareDentro, "dipendente": dipendenteDentro}[nome](t, p.h))
		id := p.bozza(t)
		p.fotoSalvaBozza(t, id, 1, []byte("uno "+nome))
		p.fotoSalvaBozza(t, id, 2, []byte("due "+nome))
		tok := url.Values{"_csrf_token": {b.token}}
		for _, pos := range []string{"01", "3", "0", "%2B1"} {
			r := b.vai("POST", "/sales/"+sid(id)+"/foto/"+pos+"/rimuovi?stato=draft", tok, nil)
			if !redirectA(r, "/sales/"+sid(id)+"?stato=draft") {
				t.Fatalf("%s %s: %d %q", nome, pos, r.codice, r.location)
			}
			contiene(t, nome+" "+pos, b.vai("GET", r.location, nil, nil).corpo, flashRimozioneNo)
		}
		r := b.vai("POST", "/sales/"+sid(id)+"/foto/1/rimuovi?stato=draft", tok, nil)
		if !redirectA(r, "/sales/"+sid(id)+"?stato=draft") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		r = b.vai("GET", r.location, nil, nil)
		nonContiene(t, nome, r.corpo, "flash-errore", "flash-info", `/photos/1"`)
		contiene(t, nome, r.corpo, cellaFotoAttesa(b, id, 2, "?stato=draft"), moduloFotoAtteso(b, id, "?stato=draft", 1))
		email := map[string]string{"titolare": "titolare@esempio.it", "dipendente": "banco@esempio.it"}[nome]
		if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.photo_removed' AND id_risorsa = ? AND attore = ?
			AND dati = '{"position":1}'`, sid(id), email); n != 1 || p.posizioniBozza(t, id) != "2" {
			t.Errorf("%s: audit %d, posizioni %q", nome, n, p.posizioniBozza(t, id))
		}
		if r := b.vai("POST", "/sales/"+sid(id)+"/foto/2/rimuovi", url.Values{}, nil); r.codice != http.StatusForbidden || p.posizioniBozza(t, id) != "2" {
			t.Errorf("%s: senza token %d", nome, r.codice)
		}
	}
	b := conTokenVendite(titolareDentro(t, p.h))
	tok := url.Values{"_csrf_token": {b.token}}
	emessa := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Prova", "", 2026, 1, nil, false)
	p.fotoSalvaBozza(t, emessa, 1, []byte("bozza dell'emessa"))
	r := b.vai("POST", "/sales/"+sid(emessa)+"/foto/1/rimuovi", tok, nil)
	if !redirectA(r, "/sales/"+sid(emessa)) {
		t.Fatalf("emessa: %d %q", r.codice, r.location)
	}
	contiene(t, "emessa", b.vai("GET", r.location, nil, nil).corpo, flashRimozioneNo)
	cestino := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Prova", "", 0, 0, nil, true)
	p.fotoSalvaBozza(t, cestino, 1, []byte("bozza del cestino"))
	for nome, u := range map[string]string{"cestino": sid(cestino), "assente": "999", "testo": "abc"} {
		r := b.vai("POST", "/sales/"+u+"/foto/1/rimuovi?cerca=anello", tok, nil)
		if !redirectA(r, "/sales?cerca=anello") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, b.vai("GET", r.location, nil, nil).corpo, flashRimozioneNo)
	}
	if p.conta(t, `SELECT count(*) FROM foto_vendite WHERE vendita_id IN (?, ?)`, emessa, cestino) != 2 {
		t.Error("tolta una foto che non doveva")
	}
	if strings.Contains(p.reg.String(), "foto della vendita non") {
		t.Errorf("rifiuti nel registro: %s", p.reg.String())
	}
}

// inventario: VEN-10
// GET /sales/{id}/photos/{posizione}: la foto con il tipo dei suoi byte, no-store e no-referrer, una riga
// sale.staff_photo_viewed «ok» con il solo attore; il 404 «Foto non disponibile» senza tipo (posizione che non c'è o
// scritta diversa, vendita nel cestino o che non c'è) con la sua riga «denied»; un id illeggibile o non positivo il 404
// senza riga. Per titolare e dipendente.
func TestRottaFotoVendita(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	id := p.bozza(t)
	pngB := []byte("\x89PNG\r\n\x1a\ninventato")
	p.fotoSalvaBozza(t, id, 1, pngB)
	p.fotoSalvaBozza(t, id, 2, []byte("senza firma"))
	cestino := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Prova", "", 0, 0, nil, true)
	p.fotoSalvaBozza(t, cestino, 1, []byte("bozza del cestino"))
	for _, nome := range []string{"titolare", "dipendente"} {
		b := conTokenVendite(map[string]func(*testing.T, http.Handler) *browser{"titolare": titolareDentro, "dipendente": dipendenteDentro}[nome](t, p.h))
		email := map[string]string{"titolare": "titolare@esempio.it", "dipendente": "banco@esempio.it"}[nome]
		prima := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.staff_photo_viewed'`)
		for pos, tipo := range map[string]string{"1": "image/png", "2": "application/octet-stream"} {
			r := b.vai("GET", "/sales/"+sid(id)+"/photos/"+pos, nil, map[string]string{"User-Agent": "prova"})
			if r.codice != http.StatusOK || r.h.Get("Content-Type") != tipo || r.h.Get("Cache-Control") != "no-store" ||
				r.h.Get("Referrer-Policy") != "no-referrer" || r.h.Get("X-Photo-Variant") != "" {
				t.Errorf("%s %s: %d %v", nome, pos, r.codice, r.h)
			}
		}
		if string(b.vai("GET", "/sales/"+sid(id)+"/photos/1", nil, nil).corpo) != string(pngB) {
			t.Errorf("%s: byte diversi", nome)
		}
		for _, u := range []string{sid(id) + "/photos/3", sid(id) + "/photos/01", sid(id) + "/photos/%2B1", sid(cestino) + "/photos/1",
			"999/photos/1"} {
			r := b.vai("GET", "/sales/"+u, nil, nil)
			if r.codice != http.StatusNotFound || r.corpo != msgFotoNonDisponibile || len(r.h.Values("Content-Type")) != 0 ||
				r.h.Get("Cache-Control") != "no-store" || r.h.Get("Referrer-Policy") != "no-referrer" {
				t.Errorf("%s %s: %d %q %v", nome, u, r.codice, r.corpo, r.h)
			}
		}
		dopo := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.staff_photo_viewed'`)
		for _, u := range []string{"abc/photos/1", "0/photos/1", "-1/photos/1"} {
			if r := b.vai("GET", "/sales/"+u, nil, nil); r.codice != http.StatusNotFound || r.corpo != msgFotoNonDisponibile {
				t.Errorf("%s %s: %d %q", nome, u, r.codice, r.corpo)
			}
		}
		if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.staff_photo_viewed'`) != dopo {
			t.Errorf("%s: riga per un id illeggibile", nome)
		}
		if ok := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.staff_photo_viewed' AND esito = 'ok' AND risorsa = 'sale'
			AND id_risorsa = ? AND attore = ? AND dati = '{}' AND ip IS NULL AND user_agent IS NULL`, sid(id), email); ok != 3 {
			t.Errorf("%s: righe ok %d", nome, ok)
		}
		if n := dopo - prima; n != 8 {
			t.Errorf("%s: righe %d", nome, n)
		}
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.staff_photo_viewed' AND esito = 'denied' AND id_risorsa IN (?, '999')`, sid(cestino)); n != 4 {
		t.Errorf("righe denied del cestino e dell'assente %d", n)
	}
}

// inventario: VEN-10, VEN-32
// D-100: se la riga d'audit non si scrive la rotta dà la pagina d'errore 500 senza byte (lo standalone il 404); le
// vendite guaste o assenti lo stesso; le azioni con le vendite guaste i loro messaggi.
func TestRottaFotoVenditaSenzaAudit(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	id := p.bozza(t)
	p.fotoSalvaBozza(t, id, 1, []byte("byte che non devono uscire"))
	if _, err := p.d.Scrittura.Exec(`CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`); err != nil {
		t.Fatal(err)
	}
	b := conTokenVendite(titolareDentro(t, p.h))
	for _, pos := range []string{"1", "2"} {
		r := b.vai("GET", "/sales/"+sid(id)+"/photos/"+pos, nil, nil)
		if r.codice != http.StatusInternalServerError || strings.Contains(r.corpo, "byte che non") {
			t.Errorf("%s: %d", pos, r.codice)
		}
	}
	for nome, v := range map[string]Vendite{"guaste": venditeGuaste{}, "assenti": nil} {
		reg := &registroSicuro{}
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)),
			accounts.NuoviUtenti(p.d, clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))))
		dd.Vendite, dd.Caricamenti = v, filepath.Join(t.TempDir(), "caricamenti")
		h := mustInterna(t, dd)
		bv := conTokenVendite(titolareDentro(t, h))
		if r := bv.vai("GET", "/sales/1/photos/1", nil, nil); r.codice != http.StatusInternalServerError {
			t.Errorf("%s: lettura %d", nome, r.codice)
		}
		r := bv.carica(percorsoFotoVendita(1), immagineVendita(t, 1, "a.png"))
		if v == nil {
			if r.codice != http.StatusInternalServerError {
				t.Errorf("assenti: caricamento %d", r.codice)
			}
		} else if !redirectA(r, "/sales/1") {
			t.Errorf("guaste: caricamento %d %q", r.codice, r.location)
		}
		r = bv.vai("POST", "/sales/1/foto/1/rimuovi", url.Values{"_csrf_token": {bv.token}}, nil)
		if v == nil {
			if r.codice != http.StatusInternalServerError {
				t.Errorf("assenti: rimozione %d", r.codice)
			}
		} else if !redirectA(r, "/sales/1") {
			t.Errorf("guaste: rimozione %d %q", r.codice, r.location)
		}
		attese := []string{"foto della vendita senza le vendite"}
		if v != nil {
			attese = []string{"foto della vendita non letta", "foto della vendita non salvata", "foto della vendita non tolta"}
		}
		for _, x := range attese {
			if !strings.Contains(reg.String(), x) {
				t.Errorf("%s: manca %q nel registro", nome, x)
			}
		}
	}
}

// inventario: VEN-08
// Come la busta (revisione della 118b): con una voce oltre 25 MiB la lettura si ferma al limite del corpo, che non è
// finito; la scadenza dell'ultimo pezzo resta, e un client fermo dopo il limite ha la risposta (il ritorno alla scheda)
// entro il tempo del pezzo (300 ms), non quando chiude (qui dopo 5 s). Niente scritto.
func TestCaricaFotoVenditaOltreIlLimiteClienteFermo(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	id := p.bozza(t)
	o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, accounts.NuoviUtenti(p.d, o))
	dd.Orologio, dd.Limiti, dd.Vendite, dd.Caricamenti = o, ratelimit.Nuovo(o), p.v, p.caricamenti
	h, _, err := costruisciInterna(dd, func(f *facciaWeb, _ *http.ServeMux) { f.tempoPezzo = 300 * time.Millisecond })
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ReadTimeout = 60 * time.Second
	srv.StartTLS()
	t.Cleanup(srv.Close)
	b := browserSu(t, srv)
	if r := b.prova("titolare@esempio.it", pwProva); !redirectA(r, "/") {
		t.Fatalf("accesso: %d", r.codice)
	}
	conTokenVendite(b)
	corpo, tipo := corpoMultipart(t, b.testaDelModulo(), []fileProva{{campo: "photo", nome: "grande.jpg", tipo: "image/jpeg",
		dati: make([]byte, limiteCaricamentoVendita+100_000)}}, nil)
	pr, pw := io.Pipe()
	chiuso := make(chan struct{})
	go func() {
		_, _ = pw.Write(corpo) // tutti i byte, ma il corpo a pezzi resta aperto: il client è fermo
		time.Sleep(5 * time.Second)
		close(chiuso)
		_ = pw.Close()
	}()
	req, _ := http.NewRequest("POST", srv.URL+percorsoFotoVendita(id), pr)
	req.Header.Set("Content-Type", tipo)
	inizio := time.Now()
	res, err := b.c.Do(req)
	select {
	case <-chiuso:
		t.Errorf("risposta solo dopo che il client ha chiuso (%v)", time.Since(inizio))
	default:
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusFound {
		t.Errorf("codice %d", res.StatusCode)
	}
	if p.posizioniBozza(t, id) != "" {
		t.Error("scritto")
	}
}

// inventario: VEN-08, RIP-S-29
// Gli errori del caricamento in sessione (ErroriFoto) sono uno solo per buste e vendite (correzione dopo la revisione):
// un caricamento di una famiglia toglie l'id dell'altra, così gli errori di una busta non finiscono sotto il campo di una
// vendita e viceversa, anche se la pagina dopo il primo caricamento non si apre.
func TestErroriFotoNonPassanoFraBusteEVendite(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, accounts.NuoviUtenti(p.d, o))
	dd.Orologio, dd.Limiti, dd.Vendite, dd.Caricamenti = o, ratelimit.Nuovo(o), p.v, p.caricamenti
	dd.Buste = buste.Nuove(p.d, o).ConFoto(p.archivio, normalizzaQui{})
	h := mustInterna(t, dd)
	busta := bustaScheda(t, p.d, o, nil)
	vendita := p.bozza(t)
	b := conTokenVendite(titolareDentro(t, h))
	// Vendita con errori, poi busta con errori, senza aprire le pagine: la vendita non mostra quelli della busta.
	b.carica(percorsoFotoVendita(vendita), gif("photo", "a.gif"))
	b.carica(percorsoCaricamento(busta), gif("gallery", "b.gif"))
	if errs := erroriFoto(b.vai("GET", "/sales/"+sid(vendita), nil, nil).corpo); len(errs) != 0 {
		t.Errorf("la vendita mostra gli errori della busta: %v", errs)
	}
	// Busta con errori, poi vendita con errori: la busta non mostra quelli della vendita.
	b.carica(percorsoCaricamento(busta), gif("gallery", "c.gif"))
	b.carica(percorsoFotoVendita(vendita), gif("photo", "d.gif"))
	if r := b.vai("GET", percorsoScheda(busta), nil, nil); len(riquadroErrori(t, r.corpo)) != 0 {
		t.Errorf("la busta mostra gli errori della vendita: %v", riquadroErrori(t, r.corpo))
	}
	// Ognuna, da sola, mostra i suoi.
	b.carica(percorsoFotoVendita(vendita), gif("photo", "e.gif"))
	if errs := erroriFoto(b.vai("GET", "/sales/"+sid(vendita), nil, nil).corpo); strings.Join(errs, "|") != "Formato non supportato." {
		t.Errorf("la vendita non mostra i suoi errori: %v", errs)
	}
	b.carica(percorsoCaricamento(busta), gif("gallery", "f.gif"))
	if errs := riquadroErrori(t, b.vai("GET", percorsoScheda(busta), nil, nil).corpo); strings.Join(errs, "|") != "Formato non supportato." {
		t.Errorf("la busta non mostra i suoi errori: %v", errs)
	}
}

// inventario: VEN-08
// Due file nello stesso invio forgiato, tutti e due buoni: nessuno si salva (né file nell'archivio né righe né audit),
// «Foto rifiutata: …» e too_many_files sotto il campo.
func TestCaricaFotoVenditaDueFileNienteSalvato(t *testing.T) {
	p := facciaFotoVendite(t, nil)
	id := p.bozza(t)
	b := conTokenVendite(dipendenteDentro(t, p.h))
	r := b.carica(percorsoFotoVendita(id), immagineVendita(t, 1, "a.png"), immagineVendita(t, 2, "b.png"))
	if !redirectA(r, "/sales/"+sid(id)) {
		t.Fatalf("%d %q", r.codice, r.location)
	}
	r = b.vai("GET", r.location, nil, nil)
	nonContiene(t, "due", r.corpo, "flash-errore", "flash-info")
	if errs := erroriFoto(r.corpo); strings.Join(errs, "|") != "Una foto per volta." {
		t.Errorf("errori %v", errs)
	}
	if p.posizioniBozza(t, id) != "" || p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.photo_added'`) != 0 ||
		(&provaCaricamento{archivio: p.archivio}).fileNellArchivio(t) != 0 || !(&provaCaricamento{caricamenti: p.caricamenti}).caricamentiVuoti(t) {
		t.Error("qualcosa è stato scritto")
	}
}

// inventario: VEN-08
// D-144 (Stefano 03/12/2026): gli errori sotto il campo sono le frasi della busta, senza il prefisso «Caricamento non
// valido: » e senza le parole inglesi di LiveView che lo standalone stampa.
func TestErroriCaricamentoVenditaD144(t *testing.T) {
	if msgFotoOltreLimite != "Foto oltre il limite di 25 MiB." || msgFormatoFoto != "Formato non supportato." || msgUnaFotoPerVolta != "Una foto per volta." {
		t.Errorf("frasi %q %q %q", msgFotoOltreLimite, msgFormatoFoto, msgUnaFotoPerVolta)
	}
	p := facciaFotoVendite(t, nil)
	id := p.bozza(t)
	b := conTokenVendite(titolareDentro(t, p.h))
	r := b.vai("GET", b.carica(percorsoFotoVendita(id), gif("photo", "a.gif"), enorme("photo", "b.jpg")).location, nil, nil)
	contiene(t, "errori", r.corpo, "<p class=\"field-error\">Una foto per volta.</p>\n<p class=\"field-error\">Formato non supportato.</p>\n"+
		"<p class=\"field-error\">Foto oltre il limite di 25 MiB.</p>\n<button type=\"submit\">Salva foto</button>")
	nonContiene(t, "errori", r.corpo, "Caricamento non valido", "too_large", "not_accepted", "too_many_files")
}
