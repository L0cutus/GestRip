package web

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clientip"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/firmephoenix"
	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/pdf/lettura"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/uscita"
	"github.com/L0cutus/gestrip/internal/vendite"
)

const (
	pwDemo         = "password-della-prova-268"
	dipendenteDemo = "demo@example.invalid"
	titolareDemo   = "direzione@example.invalid"
	telefonoDemo   = "333 0002680"
	pubblicoDemo   = "https://demo.example.invalid"
)

// facceDemo costruisce le due facce con le dipendenze finte e dà le rotte registrate.
func facceDemo(t *testing.T, demo bool) (interna, pubblica *facciaWeb) {
	t.Helper()
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), &utentiFinti{attivo: true})
	dd.Demo = demo
	_, i, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, p, err := costruisciPubblica(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	return i, p
}

// aperteNellaDemo sono le rotte che nella demo passano, scritte a mano qui: le prove le confrontano con le risposte vere,
// non con gli elenchi di demo.go. Tutte le altre sono chiuse. Chi apre una rotta deve scriverla anche qui.
var aperteNellaDemo = func() map[string]bool {
	m := map[string]bool{}
	for riga := range strings.Lines(`
POST /login
POST /logout
POST /cerca-qr
POST /nuova
POST /repairs/{id}/qr-avanza
POST /repairs/{id}/qr-preventivo
POST /repairs/{id}/rapido
POST /repairs/{id}/stato-lista
POST /repairs/{id}/pin
POST /repairs/{id}/modifica
POST /repairs/{id}/togli-data
POST /repairs/{id}/stato
POST /repairs/{id}/riapri
POST /repairs/{id}/attesa
POST /repairs/{id}/rientro
POST /repairs/{id}/preventivo/revoca
POST /repairs/{id}/risposta
POST /repairs/{id}/avviso
POST /repairs/{id}/azzera-avviso
POST /repairs/{id}/togli-invio
POST /repairs/{id}/cestino
POST /cestino/repair/{id}/ripristina
POST /handovers
POST /handovers/reminders
POST /handovers/{id}/aggiungi
POST /handovers/{id}/buste/{busta}/togli
POST /handovers/{id}/conferma
POST /handovers/{id}/scansione
POST /handovers/{id}/riprendi
POST /handovers/{id}/svuota
POST /ready-lots
POST /ready-lots/{id}/aggiungi
POST /ready-lots/{id}/qr
POST /ready-lots/{id}/buste/{busta}/aggiungi
POST /ready-lots/{id}/buste/{busta}/togli
POST /ready-lots/{id}/scansione
POST /ready-lots/{id}/invia
POST /ready-lots/history/{id}/prepara
POST /ready-lots/history/{id}/reinvia
POST /sales/nuova
POST /sales/{id}/modifica
POST /sales/{id}/emetti
POST /sales/{id}/chiudi
POST /sales/{id}/document.pdf
POST /r/{token}/preventivo/approva
POST /r/{token}/preventivo/rifiuta
POST /r/{token}/messaggio
GET /{$}
GET /healthz
GET /assets/{nome}
GET /branding/logo.jpg
GET /branding/icon-192.png
GET /branding/icon-512.png
GET /manifest.webmanifest
GET /sw.js
GET /login
GET /reset-request
GET /reset/{token}
GET /invito/{token}
GET /configura/{codice}
GET /cerca
GET /nuova
GET /audit
GET /repairs/report.pdf
GET /repairs/{id}
GET /repairs/{id}/avviso
GET /repairs/{id}/anteprima-cliente
GET /repairs/{id}/firma
GET /repairs/{id}/firma.png
GET /repairs/{id}/label.pdf
GET /repairs/{id}/receipt.pdf
GET /repairs/{id}/scheda.pdf
GET /repairs/{id}/photos/{foto}
GET /cestino
GET /labels
GET /labels/stampa
GET /handovers
GET /handovers/{id}
GET /handovers/{id}/labels.pdf
GET /handovers/history
GET /handovers/{storico}/{id}
GET /handovers/reminders
GET /ready-lots
GET /ready-lots/{id}
GET /ready-lots/history
GET /ready-lots/history/{id}
GET /sales
GET /sales/filtra
GET /sales/nuova
GET /sales/{id}
GET /sales/{id}/photos/{posizione}
GET /emergenza
GET /emergenza/{id}
GET /emergenza/{evento}/cumulativo.pdf
GET /emergenza/{evento}/export.csv
GET /emergenza/{evento}/pacchetto.pdf
GET /emergenza/{evento}/riga/{id}/ricevuta.pdf
GET /settings
GET /settings/aggiornamenti
GET /settings/aggiornamenti/torna-indietro
GET /settings/anagrafiche
GET /settings/backup
GET /settings/backup/ripristino
GET /settings/cestino
GET /settings/promemoria
GET /settings/providers
GET /settings/retention-foto
GET /settings/shop
GET /settings/stampanti
GET /settings/templates
GET /settings/utenti
GET /r/{token}
GET /r/{token}/poll
GET /r/{token}/foto/{foto}
GET /stato/{busta}/{anno}
GET /stato/{busta}/{anno}/poll
GET /stato/email-conferma
GET /stato/email-disattiva
GET /foto/{slug}/{file}
GET /thumb/{slug}/{file}
GET /artigiano/{id}
GET /artigiano/{id}/foto/{foto}
GET /artigiano/{busta}/{anno}
GET /artigiano/{busta}/{anno}/foto/{file}
GET /lotto/{token}
GET /lotto/{token}/buste/{busta}/foto/{foto}
GET /w/{token}
GET /w/{token}/current
GET /w/{token}/photos/{posizione}
GET /w/{token}/current/photos/{posizione}
GET /g/{id}
GET /g/{id}/foto/{nome}
GET /privacy
GET /m/{codice}
GET /m/{codice}/{resto...}
GET /m/{codice}/sw.js
`) {
		if riga = strings.TrimSpace(riga); riga != "" {
			m[riga] = true
		}
	}
	return m
}()

// Ogni rotta delle due facce, di qualunque metodo, sta in uno solo degli elenchi di demo.go, e ogni voce è una rotta vera.
// Una rotta non scritta è chiusa: anche un GET, una rotta senza metodo o di un metodo nuovo.
func TestDemoOgniRottaClassificata(t *testing.T) {
	i, p := facceDemo(t, true)
	elenchi := map[string]map[string]bool{"scrittureInDemo": scrittureInDemo, "lettureConEffetti": lettureConEffetti, "lettureSenzaEffetti": lettureSenzaEffetti}
	viste := map[string]bool{}
	for _, r := range append(slices.Clone(i.rotte), p.rotte...) {
		viste[r.pattern] = true
		n := 0
		for _, e := range elenchi {
			if _, ok := e[r.pattern]; ok {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%q sta in %d elenchi di demo.go: decidi se nella demo passa e scrivila in uno", r.pattern, n)
		}
		if _, ok := scrittureInDemo[r.pattern]; ok == strings.HasPrefix(r.pattern, "GET ") {
			t.Errorf("%q è nell'elenco sbagliato", r.pattern)
		}
	}
	for nome, e := range elenchi {
		for pattern := range e {
			if !viste[pattern] {
				t.Errorf("%q è in %s ma non è registrata", pattern, nome)
			}
		}
	}
	for _, pattern := range []string{"GET /rotta-nuova", "POST /rotta-nuova", "PUT /login", "/login", "/healthz", ""} {
		if !chiusaInDemo(pattern) {
			t.Errorf("%q non è elencata e passa", pattern)
		}
	}
}

// corpoVietato fa cadere la prova se qualcuno legge il corpo.
type corpoVietato struct{ t *testing.T }

func (c corpoVietato) Read([]byte) (int, error) {
	c.t.Error("corpo letto")
	return 0, io.EOF
}
func (corpoVietato) Close() error { return nil }

// Ogni rotta chiusa, delle due facce, risponde il 403 della demo a chi non ha sessione né token CSRF (la catena della
// rotta non gira), senza leggere il corpo, con la fascia; con Accept JSON la frase è nel JSON. Le permesse no: arrivano
// alla loro catena, che senza token dà un altro rifiuto.
func TestDemoRotteChiuse(t *testing.T) {
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), &utentiFinti{attivo: true})
	dd.Demo = true
	hi, i, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	hp, p, err := costruisciPubblica(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	segnaposto := regexp.MustCompile(`\{[^}]*\}`)
	chiuse, registrate := 0, map[string]bool{}
	for _, faccia := range []struct {
		h     http.Handler
		rotte []rottaDichiarata
		lista bool
	}{{hi, i.rotte, true}, {hp, p.rotte, false}} {
		for _, r := range faccia.rotte {
			metodo, perc, _ := strings.Cut(r.pattern, " ")
			perc = segnaposto.ReplaceAllString(strings.TrimSuffix(perc, "{$}"), "1")
			aperta := aperteNellaDemo[r.pattern]
			registrate[r.pattern] = true
			for _, accept := range []string{"text/html", "application/json"} {
				q := httptest.NewRequest(metodo, "https://demo.example.invalid"+perc, nil)
				if !aperta {
					q.Body, q.ContentLength = corpoVietato{t}, 1000
				}
				q.Header.Set("Accept", accept)
				q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				w := httptest.NewRecorder()
				faccia.h.ServeHTTP(w, q)
				corpo := w.Body.String()
				if aperta {
					if strings.Contains(corpo, msgSpentoInDemo) {
						t.Errorf("%s: permessa ma rifiutata dalla demo", r.pattern)
					}
					continue
				}
				chiuse++
				if w.Code != http.StatusForbidden || !strings.Contains(corpo, msgSpentoInDemo) || w.Header().Get("Cache-Control") != "no-store" {
					t.Errorf("%s (%s): %d %q", r.pattern, accept, w.Code, corpo)
				}
				if accept == "text/html" && (!strings.Contains(corpo, `id="demo-band"`) || strings.Contains(corpo, `<a href="/">`) != faccia.lista) {
					t.Errorf("%s: pagina del rifiuto senza fascia o con il link sbagliato: %q", r.pattern, corpo)
				}
				if accept == "application/json" && !strings.HasPrefix(corpo, `{"errors":{"detail":`) {
					t.Errorf("%s: JSON %q", r.pattern, corpo)
				}
			}
		}
	}
	if chiuse < 150 {
		t.Errorf("rotte chiuse provate: %d risposte", chiuse)
	}
	for pattern := range aperteNellaDemo {
		if !registrate[pattern] {
			t.Errorf("%q è fra le aperte della prova ma non è registrata", pattern)
		}
	}
	// HEAD segue il suo GET: chiuso dove il GET è chiuso.
	w := httptest.NewRecorder()
	hi.ServeHTTP(w, httptest.NewRequest("HEAD", "https://demo.example.invalid/labels.pdf", nil))
	if w.Code != http.StatusForbidden {
		t.Errorf("HEAD di una rotta chiusa: %d", w.Code)
	}
}

// Le richieste chiuse per decisione (D-263 A) restano chiuse: chi le apre deve cambiare anche questa prova.
func TestDemoChiuseDiSicuro(t *testing.T) {
	i, p := facceDemo(t, true)
	for _, r := range append(slices.Clone(i.rotte), p.rotte...) {
		metodo, perc, _ := strings.Cut(r.pattern, " ")
		if metodo == "GET" {
			continue
		}
		for _, parte := range []string{"/settings", "foto", "photos", "firma", "trascrivi", "estrai", "stampa", "invito", "configura", "reset",
			"link", "telegram", "email", "/elimina", "emergenza"} {
			if strings.Contains(perc, parte) && !chiusaInDemo(r.pattern) {
				t.Errorf("%s è aperta", r.pattern)
			}
		}
		if r.chi == soloTitolare && !chiusaInDemo(r.pattern) {
			t.Errorf("%s è del solo titolare ed è aperta", r.pattern)
		}
	}
}

// L'indirizzo wa.me si compone solo in demo.go: una pagina nuova che chiama buste.IndirizzoWaMe, o manda l'URL di un
// avviso senza senzaNumero, salterebbe la regola della demo.
func TestDemoWaMeSoloDaQui(t *testing.T) {
	file, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	nudo := regexp.MustCompile(`(^|[^(])\binv\.URL`)
	for _, nome := range file {
		if strings.HasSuffix(nome, "_test.go") || nome == "demo.go" {
			continue
		}
		b, err := os.ReadFile(nome)
		if err != nil {
			t.Fatal(err)
		}
		for n, riga := range strings.Split(string(b), "\n") {
			codice, _, _ := strings.Cut(riga, " // ")
			if strings.HasPrefix(strings.TrimSpace(codice), "//") {
				continue
			}
			if strings.Contains(codice, "buste.IndirizzoWaMe(") || strings.Contains(codice, `"https://wa.me`) || nudo.MatchString(codice) {
				t.Errorf("%s:%d: %s", nome, n+1, strings.TrimSpace(riga))
			}
		}
	}
}

// negozioFintoVero costruisce il negozio con tools/negoziofinto (il programma vero, come lo lancerà la demo) e apre il
// database.
func negozioFintoVero(t *testing.T, adesso time.Time) (*db.DB, string) {
	t.Helper()
	dir := t.TempDir()
	programma, dati := filepath.Join(dir, "negoziofinto"), filepath.Join(dir, "dati")
	cmd := exec.Command("go", "build", "-tags", "nodynamic", "-o", programma, "github.com/L0cutus/gestrip/tools/negoziofinto")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	pw := filepath.Join(dir, "password")
	if err := os.WriteFile(pw, []byte(pwDemo+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(programma, "-dati", dati, "-password-file", pw, "-adesso", adesso.Format(time.RFC3339)).CombinedOutput(); err != nil {
		t.Fatalf("negoziofinto: %v\n%s", err, out)
	}
	percorso := filepath.Join(dati, "gestrip.db")
	// negoziofinto chiude il database: il segno è nel file, senza -wal, e l'accensione della demo lo vede.
	if segno, err := db.SegnoNelFile(percorso); err != nil || !segno {
		t.Fatalf("segno nel file: %v %v", segno, err)
	}
	if _, err := os.Stat(percorso + "-wal"); !os.IsNotExist(err) {
		t.Fatalf("-wal rimasto: %v", err)
	}
	d, err := db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	return d, percorso
}

// provaDemo è il negozio finto con le due facce nel modo demo e un numero di telefono in ogni posto che ne tiene uno.
type provaDemo struct {
	interna, pubblica http.Handler
	rotte             []rottaDichiarata
	diPubblica        int // da qui in poi x.rotte sono della faccia pubblica
	d                 *db.DB
	b                 *buste.Buste
	ind               map[string]string // il percorso vero di ogni rotta con un segnaposto
}

func nuovaProvaDemo(t *testing.T) *provaDemo {
	t.Helper()
	ctx := context.Background()
	o := clock.NuovoFinto(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC))
	d, percorso := negozioFintoVero(t, o.Adesso())
	// La password del titolare è a caso: qui le due si danno uguali.
	eseguiSQL(t, d, `UPDATE utenti SET hash_password = ? WHERE email = ?`, accounts.Hash(pwDemo), titolareDemo)
	// Il numero di un visitatore dappertutto.
	for _, q := range []string{`UPDATE clienti SET telefono = ?`, `UPDATE buste SET telefono_cliente = ?`, `UPDATE artigiani SET telefono = ?`,
		`UPDATE oreficerie SET telefono = ?`, `UPDATE profilo_negozio SET telefono = ?`} {
		eseguiSQL(t, d, q, telefonoDemo)
	}
	archivio := media.Nuovo(media.CartellaDi(percorso))
	b := buste.Nuove(d, o).ConFoto(archivio, normalizzaQui{}).ConIndirizzoPubblico(pubblicoDemo).
		ConMiniature(media.NuoveMiniature(archivio, media.MiniatureDi(percorso), miniaturaQui{})).
		ConLinkArtigiano([]byte("sottochiave-artigiano-SINTETICA-32-byte"), firmephoenix.Segreto{}).ConSegretoFlask(firmeflask.Nuovo(segretoStorico))
	v := vendite.Nuove(d, o).ConFoto(archivio, normalizzaQui{}).ConSegretoFlask(firmeflask.Nuovo(segretoFlaskGaranzia))
	registro := audit.Nuovo(d, o)
	em := emergenza.NuovoRegistro(d, o)
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti, dd.Audit, dd.Consultazione = o, ratelimit.Nuovo(o), registro, registro
	dd.Recupero, dd.Inviti, dd.PrimoTitolare = accounts.NuovoRecupero(d, o), accounts.NuoviInviti(d, o), accounts.NuovoPrimoTitolare(d, o)
	dd.Buste, dd.Vendite, dd.Emergenza = b, v, em
	dd.Uscita = uscita.Nuova(d, o, map[string]uscita.Provider{})
	dd.IndirizzoInterno, dd.IndirizzoPubblico, dd.Demo = "https://banco.example.invalid", pubblicoDemo, true
	hi, i, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	hp, p, err := costruisciPubblica(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	x := &provaDemo{interna: hi, pubblica: hp, rotte: append(slices.Clone(i.rotte), p.rotte...), diPubblica: len(i.rotte), d: d, b: b, ind: map[string]string{}}

	// Una vendita emessa con il telefono di chi compra e del negozio, con la sua garanzia; corretta, così c'è /current.
	chi := audit.Contesto{Attore: titolareDemo}
	m := vendite.ModuloBozza{}
	for k, val := range map[string]string{"sale_on": "2026-12-20", "channel": "Vinted", "item_description": "Anello inventato",
		"buyer_display_name": "Acquirente Inventato", "buyer_phone": telefonoDemo} {
		m[k] = &val
	}
	venduta, err := v.CreaBozza(ctx, m, chi)
	if err != nil {
		t.Fatal(err)
	}
	png := filepath.Join(t.TempDir(), "foto.png")
	if err := os.WriteFile(png, sintetiche.PNG(40, 30, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := v.FotoAllegata(ctx, venduta, png, chi); err != nil {
		t.Fatal(err)
	}
	e1, err := v.Emetti(ctx, venduta, chi)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Correggi(ctx, venduta, m, chi); err != nil {
		t.Fatal(err)
	}
	if n := contaSQL(t, d, `SELECT count(*) FROM revisioni_vendite WHERE acquirente_telefono IS NOT NULL AND venditore_telefono IS NOT NULL`); n == 0 {
		t.Fatal("nessuna revisione con i telefoni")
	}
	eseguiSQL(t, d, `UPDATE vendite SET id_flask = 4711 WHERE id = ?`, venduta)
	x.ind["GET /w/{token}"] = "/w/" + e1.Token
	x.ind["GET /w/{token}/current"] = "/w/" + e1.Token + "/current"
	x.ind["GET /g/{id}"] = qrFlask("4711")
	x.ind["GET /sales/{id}"] = fmt.Sprint("/sales/", venduta)
	x.ind["GET /sales/{id}/photos/{posizione}"] = fmt.Sprintf("/sales/%d/photos/1", venduta)

	// Un evento di emergenza con una riga.
	ap, err := em.Apri(ctx, emergenza.Evento{Motivo: "Prova"}, chi, false)
	if err != nil {
		t.Fatal(err)
	}
	riga, err := em.Registra(ctx, ap.ID, emergenza.Riga{Descrizione: "Prova", Lordo: 1220, Aliquota: 22, Imponibile: 1000, IVA: 220, Pagamento: "contanti"}, chi)
	if err != nil {
		t.Fatal(err)
	}
	x.ind["GET /emergenza/{id}"] = fmt.Sprint("/emergenza/", ap.ID)
	x.ind["GET /emergenza/{evento}/cumulativo.pdf"] = fmt.Sprintf("/emergenza/%d/cumulativo.pdf", ap.ID)
	x.ind["GET /emergenza/{evento}/pacchetto.pdf"] = fmt.Sprintf("/emergenza/%d/pacchetto.pdf", ap.ID)
	x.ind["GET /emergenza/{evento}/export.csv"] = fmt.Sprintf("/emergenza/%d/export.csv", ap.ID)
	x.ind["GET /emergenza/{evento}/riga/{id}/ricevuta.pdf"] = fmt.Sprintf("/emergenza/%d/riga/%d/ricevuta.pdf", ap.ID, riga.ID)
	return x
}

func (x *provaDemo) uno(t *testing.T, q string, args ...any) string {
	t.Helper()
	var s string
	if err := x.d.Lettura.QueryRow(q, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return s
}

// numeroNelLink trova un link che chiama o scrive a un numero: uno schema tel: o un wa.me con qualcosa prima della query.
var numeroNelLink = regexp.MustCompile(`(?i)\btel:|wa\.me/[^?"'\s]|wa\.me/?["'\s]|api\.whatsapp|[?&;]phone=`)

// controllaPagina: una pagina HTML ha la fascia, senza un comando per chiuderla, e nessun link con un numero.
func controllaPagina(t *testing.T, cosa string, r risposta) {
	t.Helper()
	// Le risposte d'errore senza pagina (404 e 500 dello standalone: solo una frase, senza <html>) non hanno la fascia.
	if strings.HasPrefix(r.h.Get("Content-Type"), "text/html") && r.location == "" && strings.Contains(r.corpo, "<") {
		if n := strings.Count(r.corpo, `<div id="demo-band" role="note" class="fascia-demo">`+testoFasciaDemo(2*time.Hour)+`</div>`); n != 1 {
			t.Errorf("%s: %d fasce della demo", cosa, n)
		}
		if !strings.Contains(r.corpo, `content="telephone=no"`) {
			t.Errorf("%s: il telefono del visitatore può fare da solo un link dei numeri", cosa)
		}
	}
	if strings.HasPrefix(r.h.Get("Content-Type"), "application/pdf") && r.codice == http.StatusOK {
		controllaPDF(t, cosa, []byte(r.corpo))
		return
	}
	if m := numeroNelLink.FindString(r.corpo + " " + r.location); m != "" {
		t.Errorf("%s: link con un numero (%q)", cosa, m)
	}
}

// controllaPDF cerca i link con un numero nel testo e nei codici QR decodificati di un PDF, e nei suoi indirizzi (/URI).
func controllaPDF(t *testing.T, cosa string, b []byte) {
	t.Helper()
	d, err := lettura.Leggi(b)
	if err != nil {
		t.Errorf("%s: PDF non letto: %v", cosa, err)
		return
	}
	testo := lettura.TestoNormalizzato(d)
	for _, p := range d.Pagine {
		qr, err := lettura.CodiciQR(p)
		if err != nil {
			t.Errorf("%s: QR non letti: %v", cosa, err)
		}
		for _, q := range qr {
			testo += "\n" + q.Testo
			qrLetti++
		}
	}
	if strings.TrimSpace(testo) == "" {
		t.Errorf("%s: PDF senza testo: la prova non guarda niente", cosa)
	}
	if m := numeroNelLink.FindString(testo); m != "" {
		t.Errorf("%s: link con un numero nel PDF (%q)", cosa, m)
	}
	if bytes.Contains(b, []byte("/URI")) {
		t.Errorf("%s: il PDF ha un indirizzo da toccare", cosa)
	}
	pdfLetti++
	if strings.Contains(strings.ReplaceAll(testo, " ", ""), strings.ReplaceAll(telefonoDemo, " ", "")) {
		pdfConNumero++
	}
}

// pdfLetti, qrLetti e pdfConNumero contano quello che controllaPDF ha guardato: TestDemoTutteLePagine li vuole sopra zero.
var pdfLetti, qrLetti, pdfConNumero int

// Tutte le pagine delle due facce sul negozio finto vero, con un numero scritto dappertutto: la fascia c'è, nessun link
// chiama o scrive a quel numero, e un GET che scrive nel database è classificato in lettureConEffetti. Un GET nuovo con
// un segnaposto cade finché non ha qui il suo percorso.
func TestDemoTutteLePagine(t *testing.T) {
	x := nuovaProvaDemo(t)
	dip, tit, pub := nuovoBrowser(t, x.interna), nuovoBrowser(t, x.interna), nuovoBrowser(t, x.pubblica)
	fuori := nuovoBrowser(t, x.interna)
	for b, e := range map[*browser]string{dip: dipendenteDemo, tit: titolareDemo} {
		if r := b.prova(e, pwDemo); !redirectA(r, "/") {
			t.Fatalf("accesso di %s: %d", e, r.codice)
		}
	}
	// Il lotto si apre e si manda dalle pagine: il codice del suo link esiste solo lì.
	lotto := x.lottoInviato(t, dip)
	x.percorsi(t, lotto)

	conNumero := 0
	scrivono := map[string]bool{}
	for n, r := range x.rotte {
		metodo, perc, _ := strings.Cut(r.pattern, " ")
		if metodo != "GET" || !aperteNellaDemo[r.pattern] {
			continue
		}
		if strings.Contains(perc, "{") && perc != "/{$}" {
			if perc = x.ind[r.pattern]; perc == "" {
				t.Errorf("%s: manca il suo percorso nella prova", r.pattern)
				continue
			}
		}
		perc = strings.TrimSuffix(perc, "{$}")
		chi := map[string]*browser{"dipendente": dip, "titolare": tit, "fuori": fuori}
		if n >= x.diPubblica {
			chi = map[string]*browser{"pubblica": pub}
		}
		buona := false
		for nome, b := range chi {
			var prima, dopo int64
			if err := x.d.Scrittura.QueryRow(`SELECT total_changes()`).Scan(&prima); err != nil {
				t.Fatal(err)
			}
			q := b.vai("GET", perc, nil, nil)
			if err := x.d.Scrittura.QueryRow(`SELECT total_changes()`).Scan(&dopo); err != nil {
				t.Fatal(err)
			}
			buona = buona || q.codice == http.StatusOK
			if dopo != prima {
				scrivono[r.pattern] = true
			}
			controllaPagina(t, nome+" "+r.pattern, q)
			if strings.Contains(q.corpo, telefonoDemo) {
				conNumero++
			}
		}
		if atteso := !senza200[r.pattern]; buona != atteso {
			t.Errorf("%s (%s): qualcuno riceve 200 = %v, atteso %v", r.pattern, perc, buona, atteso)
		}
	}
	for p := range scrivono {
		if _, ok := lettureConEffetti[p]; !ok {
			t.Errorf("%q scrive nel database e non è in lettureConEffetti", p)
		}
	}
	// Ogni busta: la scheda, i popup dell'avviso al cliente e all'artigiano, l'anteprima e la pagina del cliente.
	rr, err := x.d.Lettura.Query(`SELECT id, coalesce(token_pubblico, '') FROM buste ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	type busta struct{ id, token string }
	var bb []busta
	for rr.Next() {
		var c busta
		if err := rr.Scan(&c.id, &c.token); err != nil {
			t.Fatal(err)
		}
		bb = append(bb, c)
	}
	if err := rr.Err(); err != nil {
		t.Fatal(err)
	}
	for _, c := range bb {
		for _, p := range []string{"", "/avviso", "/avviso?scopo=artigiano", "/anteprima-cliente"} {
			q := dip.vai("GET", "/repairs/"+c.id+p, nil, nil)
			controllaPagina(t, "busta "+c.id+p, q)
			if strings.Contains(q.corpo, telefonoDemo) {
				conNumero++
			}
		}
		controllaPagina(t, "cliente della busta "+c.id, pub.vai("GET", "/r/"+c.token, nil, nil))
	}
	if pdfLetti < 10 || qrLetti == 0 || pdfConNumero == 0 {
		t.Errorf("PDF letti %d, codici QR %d, PDF con il numero %d: la prova non guarda niente", pdfLetti, qrLetti, pdfConNumero)
	}
	if conNumero < 20 {
		t.Errorf("solo %d pagine mostrano il numero: la prova non guarda niente", conNumero)
	}
}

// visitaDi è la riga che ogni GET della demo aggiunge al registro delle azioni; chi non c'è non ne aggiunge nel giro di
// TestDemoTettoDelleVisite.
var visitaDi = map[string]string{
	"GET /{$}":                                     "repair.index_viewed",
	"GET /audit":                                   "audit.viewed",
	"GET /repairs/{id}":                            "repair.viewed",
	"GET /repairs/{id}/photos/{foto}":              "repair.staff_photo_viewed",
	"GET /repairs/{id}/anteprima-cliente":          "repair.customer_preview_viewed",
	"GET /repairs/{id}/receipt.pdf":                "repair.receipt_generated",
	"GET /repairs/{id}/label.pdf":                  "repair.label_generated",
	"GET /repairs/{id}/scheda.pdf":                 "repair.sheet_generated",
	"GET /repairs/report.pdf":                      "repair.report_generated",
	"GET /repairs/{id}/firma.png":                  "repair.signature_viewed",
	"GET /handovers/{id}/labels.pdf":               "handover.labels_generated",
	"GET /handovers/history":                       "handover.history_viewed",
	"GET /handovers/{storico}/{id}":                "handover.history_detail_viewed",
	"GET /handovers/reminders":                     "handover.reminders_viewed",
	"GET /sales/{id}/photos/{posizione}":           "sale.staff_photo_viewed",
	"GET /r/{token}/foto/{foto}":                   "repair.public_photo_viewed",
	"GET /stato/{busta}/{anno}":                    "repair.legacy_public_viewed",
	"GET /foto/{slug}/{file}":                      "repair.public_photo_viewed",
	"GET /artigiano/{id}":                          "repair.public_artisan_viewed",
	"GET /artigiano/{busta}/{anno}":                "repair.legacy_artisan_viewed",
	"GET /artigiano/{id}/foto/{foto}":              "repair.public_photo_viewed",
	"GET /lotto/{token}/buste/{busta}/foto/{foto}": "repair.public_photo_viewed",
	"GET /w/{token}/photos/{posizione}":            "sale.public_photo_viewed",
	"GET /w/{token}/current/photos/{posizione}":    "sale.public_photo_viewed",
}

// senza200 sono i GET che nella prova non danno 200 a nessuno: rimandi, link a uso unico o ritirati, una firma che non c'è
// e le pagine del titolare che vogliono pezzi di serve (con la fascia le guarda TestServeDemo in cmd/gestrip).
var senza200 = map[string]bool{"GET /cerca": true, "GET /sales/filtra": true, "GET /settings": true, "GET /repairs/{id}/firma.png": true,
	"GET /reset/{token}": true, "GET /invito/{token}": true, "GET /configura/{codice}": true, "GET /assets/{nome}": true, "GET /m/{codice}": true,
	"GET /m/{codice}/{resto...}": true, "GET /stato/email-conferma": true, "GET /settings/promemoria": true,
	"GET /settings/backup": true, "GET /settings/backup/ripristino": true}

// percorsi riempie x.ind con i percorsi veri del negozio finto.
func (x *provaDemo) percorsi(t *testing.T, lotto string) {
	t.Helper()
	ctx := context.Background()
	id := x.uno(t, `SELECT busta_id FROM foto_buste WHERE busta_id IN (SELECT id FROM buste WHERE cancellata_il IS NULL AND lotto_avviso_id IS NULL
		AND stato IN ('in_lavorazione', 'preventivo')) ORDER BY id LIMIT 1`)
	foto := x.uno(t, `SELECT id FROM foto_buste WHERE busta_id = ? LIMIT 1`, id)
	token := x.uno(t, `SELECT token_pubblico FROM buste WHERE id = ?`, id)
	for _, p := range []string{"", "/anteprima-cliente", "/avviso", "/firma", "/firma.png", "/label.pdf", "/receipt.pdf", "/scheda.pdf"} {
		x.ind["GET /repairs/{id}"+p] = "/repairs/" + id + p
	}
	x.ind["GET /repairs/{id}/firma"] = "/repairs/" + x.uno(t, `SELECT id FROM buste WHERE stato = 'pronta' AND cancellata_il IS NULL LIMIT 1`) + "/firma"
	x.ind["GET /repairs/{id}/photos/{foto}"] = "/repairs/" + id + "/photos/" + foto
	x.ind["GET /r/{token}"], x.ind["GET /r/{token}/poll"] = "/r/"+token, "/r/"+token+"/poll"
	x.ind["GET /r/{token}/foto/{foto}"] = "/r/" + token + "/foto/" + foto
	x.ind["GET /r/{token}/telegram"] = "/r/" + token + "/telegram"
	x.ind["GET /lotto/{token}"] = lotto

	art := x.uno(t, `SELECT id FROM buste WHERE artigiano_id IS NOT NULL AND consegnata_artigiano_il IS NOT NULL AND rientrata_artigiano_il IS NULL
		AND cancellata_il IS NULL ORDER BY id LIMIT 1`)
	var n int64
	if _, err := fmt.Sscan(art, &n); err != nil {
		t.Fatal(err)
	}
	for i := range 2 { // la pagina dell'artigiano mostra solo la foto del pezzo, la seconda
		png := filepath.Join(t.TempDir(), "pezzo.png")
		if err := os.WriteFile(png, sintetiche.PNG(40, 30, uint32(i+7)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := x.b.AllegaFoto(ctx, n, []buste.Caricamento{{NomeOriginale: "pezzo.png", Percorso: png}}, nil, audit.Contesto{Attore: titolareDemo}); err != nil {
			t.Fatal(err)
		}
	}
	link, err := x.b.LinkArtigiano(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	x.ind["GET /artigiano/{id}"] = u.RequestURI()
	eseguiSQL(t, x.d, `UPDATE buste SET numero = '46/26', numero_import = '0046/26', codice_qr = NULL, hash_codice_flask = ? WHERE id = ?`,
		firmeflask.ImprontaCodice("0046/26", "CODICE"), id)
	x.ind["GET /stato/{busta}/{anno}"] = "/stato/0046/26?pw=CODICE"
	x.ind["GET /stato/{busta}/{anno}/poll"] = "/stato/0046/26/poll?pw=CODICE"
	numero := x.uno(t, `SELECT numero FROM buste WHERE id = ?`, art)
	x.ind["GET /artigiano/{busta}/{anno}"] = "/artigiano/" + numero + "?t=" +
		firmeflask.Nuovo(segretoStorico).FirmaArtigiano(numero, time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC).Unix())
	consegna := x.uno(t, `SELECT id FROM consegne_artigiani ORDER BY chiusa_il IS NULL DESC, id LIMIT 1`)
	x.ind["GET /handovers/{id}"], x.ind["GET /handovers/{id}/labels.pdf"] = "/handovers/"+consegna, "/handovers/"+consegna+"/labels.pdf"
	x.ind["GET /handovers/{storico}/{id}"] = "/handovers/history/" + x.uno(t, `SELECT id FROM giri_artigiani LIMIT 1`)

	// I link a uso unico e quelli ritirati: basta la loro pagina di rifiuto.
	x.ind["GET /reset/{token}"], x.ind["GET /invito/{token}"], x.ind["GET /configura/{codice}"] = "/reset/x", "/invito/x", "/configura/x"
	x.ind["GET /m/{codice}"], x.ind["GET /m/{codice}/{resto...}"], x.ind["GET /m/{codice}/sw.js"] = "/m/x", "/m/x/y", "/m/x/sw.js"
	x.ind["GET /assets/{nome}"] = "/assets/x"

	// Le foto delle pagine pubbliche: i link si leggono dalla loro pagina.
	b := nuovoBrowser(t, x.pubblica)
	for pattern, re := range map[string][2]string{
		"GET /artigiano/{id}/foto/{foto}":              {"GET /artigiano/{id}", `/artigiano/\d+/foto/[^"]+`},
		"GET /artigiano/{busta}/{anno}/foto/{file}":    {"GET /artigiano/{busta}/{anno}", `/artigiano/[^"/]+/\d+/foto/[^"]+`},
		"GET /lotto/{token}/buste/{busta}/foto/{foto}": {"GET /lotto/{token}", `/lotto/[^"]+/foto/[^"]+`},
		"GET /foto/{slug}/{file}":                      {"GET /stato/{busta}/{anno}", `/foto/[^"]+`},
		"GET /w/{token}/photos/{posizione}":            {"GET /w/{token}", `/w/[^"/]+/photos/[^"]+`},
		"GET /w/{token}/current/photos/{posizione}":    {"GET /w/{token}/current", `/w/[^"/]+/current/photos/[^"]+`},
		"GET /g/{id}/foto/{nome}":                      {"GET /g/{id}", `/g/[^"]+/foto/[^"]+`},
	} {
		pagina := b.vai("GET", x.ind[re[0]], nil, nil)
		x.ind[pattern] = html.UnescapeString(regexp.MustCompile(re[1]).FindString(pagina.corpo))
		if x.ind[pattern] == "" {
			t.Errorf("%s: nessuna foto nella pagina (%d)", pattern, pagina.codice)
		}
	}
	x.ind["GET /thumb/{slug}/{file}"] = strings.Replace(x.ind["GET /foto/{slug}/{file}"], "/foto/", "/thumb/", 1)
}

// senzaNumeroVerso controlla la risposta di una scrittura che apre WhatsApp: porta a wa.me, senza un numero.
func senzaNumeroVerso(t *testing.T, cosa string, r risposta) {
	t.Helper()
	controllaPagina(t, cosa, r)
	if r.codice >= 400 || !strings.Contains(r.location+r.corpo, "https://wa.me/?text=") {
		t.Errorf("%s: non porta a WhatsApp senza numero: %d %q %.300q", cosa, r.codice, r.location, r.corpo)
	}
}

// lottoInviato apre un lotto per un'oreficeria con una busta pronta, lo manda e lo reinvia; dà il percorso del suo link.
func (x *provaDemo) lottoInviato(t *testing.T, b *browser) string {
	t.Helper()
	busta := x.uno(t, `SELECT id FROM buste WHERE stato = 'pronta' AND oreficeria_id > 1 AND lotto_avviso_id IS NULL AND cancellata_il IS NULL LIMIT 1`)
	b.vai("GET", "/ready-lots", nil, nil)
	r := b.vai("POST", "/ready-lots", modulo(b, "lot[oreficeria_id]", x.uno(t, `SELECT oreficeria_id FROM buste WHERE id = ?`, busta)), nil)
	lotto := r.location
	if !strings.HasPrefix(lotto, "/ready-lots/") {
		t.Fatalf("lotto non aperto: %d %q", r.codice, r.location)
	}
	x.ind["GET /ready-lots/{id}"] = lotto
	b.vai("GET", lotto, nil, nil)
	if r := b.vai("POST", lotto+"/buste/"+busta+"/aggiungi", modulo(b), nil); r.codice >= 400 {
		t.Fatalf("busta non aggiunta: %d", r.codice)
	}
	controllaPagina(t, "lotto aperto", b.vai("GET", lotto, nil, nil))
	r = b.vai("POST", lotto+"/invia", modulo(b), nil)
	senzaNumeroVerso(t, "lotto inviato", r)
	m := regexp.MustCompile(`/lotto/[A-Za-z0-9_-]+`).FindString(r.corpo)
	if m == "" {
		t.Fatalf("lotto senza link: %d %.500q", r.codice, r.corpo)
	}
	storico := strings.Replace(lotto, "/ready-lots/", "/ready-lots/history/", 1)
	x.ind["GET /ready-lots/history/{id}"] = storico
	for _, via := range []string{"numero", "scegli"} {
		b.vai("GET", storico, nil, nil)
		r = b.vai("POST", storico+"/prepara", modulo(b), nil)
		controllaPagina(t, "reinvio preparato", r)
		chiave := regexp.MustCompile(`name="reinvio" value="([^"]+)"`).FindStringSubmatch(r.corpo)
		if chiave == nil {
			t.Fatalf("reinvio non preparato: %d", r.codice)
		}
		senzaNumeroVerso(t, "reinvio "+via, b.vai("POST", storico+"/reinvia", modulo(b, "reinvio", chiave[1], "via", via), nil))
		senzaNumeroVerso(t, "reinvio JSON "+via, b.vai("POST", storico+"/reinvia", modulo(b, "reinvio", chiave[1], "via", via),
			map[string]string{"Accept": "application/json"}))
		// Il messaggio reinviato ha un link nuovo o lo stesso: quello buono è l'ultimo.
		if n := regexp.MustCompile(`/lotto/[A-Za-z0-9_-]+`).FindString(r.corpo); n != "" {
			m = n
		}
	}
	return m
}

// Le altre scritture che aprono WhatsApp, con un numero scritto in tutte le buste e agli artigiani: l'avviso al cliente e
// il sollecito all'artigiano dal popup (redirect e JSON), i solleciti dalla loro pagina, «valutata» dal pannello QR.
func TestDemoWhatsAppSenzaNumero(t *testing.T) {
	x := nuovaProvaDemo(t)
	b := nuovoBrowser(t, x.interna)
	if r := b.prova(dipendenteDemo, pwDemo); !redirectA(r, "/") {
		t.Fatalf("accesso: %d", r.codice)
	}
	avvisa := func(cosa, id, scopo string, h map[string]string) {
		b.vai("GET", "/repairs/"+id, nil, nil)
		f := moduloAvviso(t, b.vai("GET", "/repairs/"+id+"/avviso?scopo="+scopo+"&mostra="+b.segno, nil, nil).corpo)
		f.Set("_csrf_token", b.token)
		senzaNumeroVerso(t, cosa, b.vai("POST", "/repairs/"+id+"/avviso", f, h))
	}
	jsonH := map[string]string{"Accept": "application/json"}
	pronta := x.uno(t, `SELECT id FROM buste WHERE stato = 'pronta' AND cancellata_il IS NULL ORDER BY id LIMIT 1`)
	avvisa("avviso", pronta, "controparte", nil)
	avvisa("avviso JSON", pronta, "controparte", jsonH)
	fuori := x.uno(t, `SELECT id FROM buste WHERE artigiano_id IS NOT NULL AND consegnata_artigiano_il IS NOT NULL AND rientrata_artigiano_il IS NULL
		AND cancellata_il IS NULL ORDER BY id LIMIT 1`)
	avvisa("sollecito", fuori, "artigiano", nil)
	avvisa("sollecito JSON", fuori, "artigiano", jsonH)

	eseguiSQL(t, x.d, `UPDATE buste SET consegnata_artigiano_il = '2026-10-01T09:00:00.000000Z' WHERE id = ?`, fuori)
	artigiano := x.uno(t, `SELECT artigiano_id FROM buste WHERE id = ?`, fuori)
	for _, h := range []map[string]string{nil, jsonH} {
		for _, wa := range []string{"numero", "scegli"} {
			b.vai("GET", "/handovers/reminders?giorni=14", nil, nil)
			senzaNumeroVerso(t, "solleciti "+wa, b.vai("POST", "/handovers/reminders", modulo(b, "artigiano", artigiano, "giorni", "14", "wa", wa), h))
		}
	}

	lavora := x.uno(t, `SELECT id FROM buste WHERE stato = 'in_lavorazione' AND cancellata_il IS NULL AND artigiano_id IS NULL ORDER BY id LIMIT 1`)
	eseguiSQL(t, x.d, `UPDATE buste SET compro_oro = 1, stato = 'in_valutazione' WHERE id = ?`, lavora)
	b.vai("GET", "/", nil, nil)
	r := b.vai("POST", "/repairs/"+lavora+"/qr-avanza", modulo(b, "stato_visto", "in_valutazione", "compro_oro", "1", "conferma", "1"), nil)
	senzaNumeroVerso(t, "valutata dal QR", r)
	if x.uno(t, `SELECT stato FROM buste WHERE id = ?`, lavora) != "valutata" {
		t.Error("la busta non è avanzata")
	}
}

// Nella demo cinque password sbagliate, e poi venti dallo stesso indirizzo, non chiudono fuori il dipendente comune: la
// password giusta entra. Il freno resta: chi sbaglia riceve il 429, il titolare pure con la password giusta. Fuori dalla
// demo il 429 vale per tutti, come sempre.
func TestDemoFrenoDegliAccessi(t *testing.T) {
	faccia := func(demo bool) http.Handler {
		o := clock.NuovoFinto(time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC))
		d, err := db.Apri(conModello(t, filepath.Join(t.TempDir(), "gestrip.db")))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Chiudi() })
		if _, err := d.Migra(context.Background(), o); err != nil {
			t.Fatal(err)
		}
		inserisciConti(t, d, contiBase)
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), accounts.NuoviUtenti(d, o))
		dd.Orologio, dd.Limiti, dd.Demo = o, ratelimit.Nuovo(o), demo
		return mustInterna(t, dd)
	}
	for _, demo := range []bool{true, false} {
		h := faccia(demo)
		prova := func(email, pw string) risposta {
			b := nuovoBrowser(t, h)
			b.ip = "203.0.113.68"
			return b.prova(email, pw)
		}
		sbaglia := func(n int, email string) (ultima int) {
			for range n {
				ultima = prova(email, "password-sbagliata-268").codice
			}
			return ultima
		}
		if c := sbaglia(6, "banco@esempio.it"); c != http.StatusTooManyRequests {
			t.Fatalf("demo %v: dopo sei errori %d", demo, c)
		}
		if r := prova("banco@esempio.it", pwProva); redirectA(r, "/") != demo {
			t.Errorf("demo %v: password giusta con il blocco dell'account: %d", demo, r.codice)
		}
		if c := sbaglia(1, "banco@esempio.it"); c != http.StatusTooManyRequests {
			t.Errorf("demo %v: password sbagliata oltre il freno: %d", demo, c)
		}
		if c := sbaglia(6, "titolare@esempio.it"); c != http.StatusTooManyRequests {
			t.Fatalf("demo %v: titolare dopo sei errori %d", demo, c)
		}
		if r := prova("titolare@esempio.it", pwProva); r.codice != http.StatusTooManyRequests {
			t.Errorf("demo %v: il titolare passa il freno: %d", demo, r.codice)
		}
		for i := range 20 { // il blocco dell'indirizzo, con email sempre diverse
			sbaglia(1, fmt.Sprintf("nessuno%d@example.invalid", i))
		}
		if r := prova("banco@esempio.it", pwProva); redirectA(r, "/") != demo {
			t.Errorf("demo %v: password giusta con il blocco dell'indirizzo: %d", demo, r.codice)
		}
		if r := prova("uscito@esempio.it", pwProva); r.codice != http.StatusTooManyRequests {
			t.Errorf("demo %v: un account disattivato passa: %d", demo, r.codice)
		}
	}
}

// Le due code delle verifiche: con i posti presi una richiesta aspetta; con anche l'attesa piena la successiva è rifiutata
// subito, senza guardare la password; liberato un posto passa la prima. Una coda piena non tocca l'altra. Fuori dalla demo
// non c'è nessun posto da prendere e il freno non si salta.
func TestDemoTettoDelleVerifiche(t *testing.T) {
	const posti, attese = 2, 10 // per coda, scritti qui a mano: con le costanti del codice un tetto alzato passerebbe
	u := &utentiFinti{attivo: true, ruolo: accounts.Dipendente}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), u)
	dd.Demo = true
	_, f, err := costruisciInterna(dd, nil) // le code sono quelle di serve
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	sotto := func() bool {
		_, ok, posto, err := f.autentica(ctx, emailProva, passwordProva)
		return ok && posto && err == nil
	}
	oltre := func() bool { _, ok := f.passaIlFreno(ctx, emailProva, passwordProva); return ok }
	for nome, x := range map[string]struct {
		c            *codaVerifiche
		prova, altra func() bool
	}{"sotto": {f.sottoIlFreno, sotto, oltre}, "oltre": {f.oltreIlFreno, oltre, sotto}} {
		if cap(x.c.posti) != posti {
			t.Fatalf("%s: %d posti, attesi %d", nome, cap(x.c.posti), posti)
		}
		var liberi []func()
		for range posti {
			libera, ok := x.c.prendi(ctx)
			if !ok {
				t.Fatalf("%s: posto non dato", nome)
			}
			liberi = append(liberi, libera)
		}
		esiti := make(chan bool, attese)
		for range attese {
			go func() { esiti <- x.prova() }()
		}
		for fine := time.Now().Add(3 * time.Second); x.c.dentro.Load() != posti+attese; {
			if time.Now().After(fine) {
				t.Fatalf("%s: in coda %d", nome, x.c.dentro.Load())
			}
			time.Sleep(time.Millisecond)
		}
		prima, inizio := u.autentiche, time.Now()
		if x.prova() || u.autentiche != prima || time.Since(inizio) > time.Second {
			t.Errorf("%s: oltre il tetto passa, verifica o aspetta (%v)", nome, time.Since(inizio))
		}
		if !x.altra() {
			t.Errorf("%s: la coda piena ferma anche l'altra", nome)
		}
		for _, libera := range liberi {
			libera()
		}
		for range attese {
			if !<-esiti {
				t.Errorf("%s: chi aspettava non passa quando il posto si libera", nome)
			}
		}
		if x.c.dentro.Load() != 0 || len(x.c.posti) != 0 {
			t.Errorf("%s: posti non resi: %d %d", nome, x.c.dentro.Load(), len(x.c.posti))
		}
	}
	f.demo = false
	prima := u.autentiche
	if oltre() || u.autentiche != prima {
		t.Error("fuori dalla demo il freno si salta")
	}
	f.sottoIlFreno, f.oltreIlFreno = nil, nil
	if !sotto() {
		t.Error("fuori dalla demo l'accesso passa dalla coda")
	}
}

// Dalla pagina: a coda piena il login è il 429, anche al primo tentativo e con la password giusta, e non conta come errore.
func TestDemoLoginACodaPiena(t *testing.T) {
	u := &utentiFinti{attivo: true, ruolo: accounts.Dipendente}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), u)
	dd.Demo = true
	h, f, err := costruisciInterna(dd, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.sottoIlFreno.dentro.Store(2 + 10) // due verifiche e dieci attese
	b := nuovoBrowser(t, h)
	for range 25 { // più dei due limiti degli errori: cinque per account, venti per indirizzo
		if r := b.entra(emailProva, passwordProva); r.codice != http.StatusTooManyRequests || u.autentiche != 0 {
			t.Fatalf("coda piena: %d, verifiche %d", r.codice, u.autentiche)
		}
	}
	f.sottoIlFreno.dentro.Store(0)
	if r := b.entra(emailProva, passwordProva); !redirectA(r, "/") {
		t.Errorf("coda libera: %d", r.codice)
	}
}

// Un accesso annullato non prende un posto di verifica, nemmeno se è libero, e in demo rende le due prenotazioni del
// freno, sia prima della verifica sia durante. Fuori dalla demo l'errore le lascia occupate, come sempre.
func TestDemoAccessoAnnullato(t *testing.T) {
	annullato, annulla := context.WithCancel(context.Background())
	annulla()
	c := nuovaCodaVerifiche(2)
	for range 200 { // select sceglie a caso fra il posto libero e l'annullamento
		if _, ok := c.prendi(annullato); ok {
			t.Fatal("posto dato a un accesso annullato")
		}
	}
	if len(c.posti) != 0 || c.dentro.Load() != 0 {
		t.Fatalf("posti non resi: %d %d", len(c.posti), c.dentro.Load())
	}
	for nome, x := range map[string]struct{ demo, prima, bloccato bool }{
		"demo, annullato prima":            {true, true, false},
		"demo, annullato nella verifica":   {true, false, false},
		"spenta, annullato nella verifica": {false, false, true},
	} {
		u := &utentiCheAnnullano{utentiFinti: &utentiFinti{attivo: true, ruolo: accounts.Dipendente}}
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), u)
		dd.Demo = x.demo
		_, f, err := costruisciInterna(dd, nil)
		if err != nil {
			t.Fatal(err)
		}
		for range 25 {
			ctx, annulla := context.WithCancel(context.Background())
			if u.annulla = annulla; x.prima {
				annulla()
			}
			q := httptest.NewRequest("POST", "/login", nil).WithContext(context.WithValue(ctx, chiaveStato{}, &stato{}))
			q.PostForm = url.Values{"user[email]": {emailProva}, "user[password]": {passwordProva}}
			f.entra(httptest.NewRecorder(), q)
			annulla()
		}
		q := httptest.NewRequest("POST", "/login", nil)
		_, ip := f.limiti.Prenota(ratelimit.LoginIndirizzo, clientip.Di(q))
		_, acc := f.limiti.Prenota(ratelimit.LoginAccount, chiaveAccount(clientip.Di(q), emailProva))
		if (acc > 0) != x.bloccato || x.demo && ip > 0 {
			t.Errorf("%s: attesa indirizzo %v, account %v", nome, ip, acc)
		}
	}
}

// utentiCheAnnullano annulla la richiesta durante la verifica e dà l'errore del contesto, come il database vero.
type utentiCheAnnullano struct {
	*utentiFinti
	annulla context.CancelFunc
}

func (u *utentiCheAnnullano) Autentica(ctx context.Context, _, _ string) (accounts.Utente, bool, error) {
	u.annulla()
	return accounts.Utente{}, false, ctx.Err()
}

// Una rotta chiusa è il 403 della demo anche per un indirizzo che il limite della faccia pubblica ha bloccato; una aperta
// resta il 404 del blocco.
func TestDemoChiusaAncheBloccata(t *testing.T) {
	x := nuovaProvaDemo(t)
	b := nuovoBrowser(t, x.pubblica)
	b.ip = "203.0.113.69"
	token := x.uno(t, `SELECT token_pubblico FROM buste WHERE cancellata_il IS NULL AND stato = 'in_lavorazione' LIMIT 1`)
	if r := b.vai("GET", "/r/"+token, nil, nil); r.codice != http.StatusOK {
		t.Fatalf("pagina del cliente: %d", r.codice)
	}
	for i := range 40 {
		b.vai("GET", fmt.Sprintf("/r/inventato%d", i), nil, nil)
	}
	if r := b.vai("GET", "/r/"+token, nil, nil); r.codice != http.StatusNotFound {
		t.Fatalf("indirizzo non bloccato: %d", r.codice)
	}
	for perc, metodo := range map[string]string{"/r/" + token + "/telegram": "GET", "/r/" + token + "/email-optin": "POST"} {
		if r := b.vai(metodo, perc, nil, nil); r.codice != http.StatusForbidden || !strings.Contains(r.corpo, msgSpentoInDemo) ||
			r.h.Get("X-Robots-Tag") != "noindex, nofollow" {
			t.Errorf("%s: %d %q %.100q", perc, r.codice, r.h.Get("X-Robots-Tag"), r.corpo)
		}
	}
}

// Una busta nuova senza foto nella demo si salva subito: la domanda «Aggiungi foto» porterebbe a comandi che non ci sono.
func TestDemoNuovaSenzaDomandaDelleFoto(t *testing.T) {
	x := nuovaProvaDemo(t)
	b := nuovoBrowser(t, x.interna)
	b.prova(dipendenteDemo, pwDemo)
	prima := contaSQL(t, x.d, `SELECT count(*) FROM buste`)
	b.vai("GET", "/nuova", nil, nil)
	r := b.vai("POST", "/nuova", modulo(b, "repair[customer_name]", "Cliente Inventato", "repair[customer_phone]", telefonoDemo,
		"repair[accepted_on]", "2026-12-28", "repair[description]", "Anello inventato", "qr_avvisato", "1", "intake_photos", "0"), nil)
	if dopo := contaSQL(t, x.d, `SELECT count(*) FROM buste`); dopo != prima+1 || strings.Contains(r.corpo, "Aggiungi foto") {
		t.Errorf("busta non salvata subito: %d buste in più, risposta %d %q", dopo-prima, r.codice, regexp.MustCompile(`(?s)<main.*`).FindString(r.corpo))
	}
}

// Più accessi con lo stesso dipendente convivono: il secondo non chiude il primo, e «Esci» chiude solo il proprio.
func TestDemoAccessiInsieme(t *testing.T) {
	x := nuovaProvaDemo(t)
	var bb []*browser
	for i := range 4 {
		b := nuovoBrowser(t, x.interna)
		if r := b.prova(dipendenteDemo, pwDemo); !redirectA(r, "/") {
			t.Fatalf("accesso %d: %d", i, r.codice)
		}
		bb = append(bb, b)
	}
	bb[0].vai("GET", "/", nil, nil)
	if r := bb[0].vai("POST", "/logout", modulo(bb[0]), nil); r.codice != http.StatusFound {
		t.Fatalf("uscita: %d", r.codice)
	}
	if r := bb[0].vai("GET", "/", nil, nil); r.location != "/login" {
		t.Errorf("chi è uscito è ancora dentro: %d", r.codice)
	}
	for i, b := range bb[1:] {
		if r := b.vai("GET", "/", nil, nil); r.codice != http.StatusOK {
			t.Errorf("accesso %d buttato fuori: %d %q", i+1, r.codice, r.location)
		}
	}
}

// Ogni scrittura permessa, provata da chi può farla e su righe che esistono, arriva alla sua pagina: né rifiutata, né 404,
// né un rimando a «non trovata». Con i moduli quasi vuoti basta l'errore del modulo; gli esiti veri li provano le altre.
func TestDemoScritturePermesseArrivano(t *testing.T) {
	x := nuovaProvaDemo(t)
	dip, pub := nuovoBrowser(t, x.interna), nuovoBrowser(t, x.pubblica)
	if r := dip.prova(dipendenteDemo, pwDemo); !redirectA(r, "/") {
		t.Fatalf("accesso: %d", r.codice)
	}
	x.percorsi(t, x.lottoInviato(t, dip))
	ultimo := func(perc string) string { return perc[strings.LastIndex(perc, "/")+1:] }
	busta, lotto, giro := ultimo(x.ind["GET /repairs/{id}"]), ultimo(x.ind["GET /ready-lots/{id}"]), ultimo(x.ind["GET /handovers/{id}"])
	delCestino := x.uno(t, `SELECT id FROM buste WHERE cancellata_il IS NULL AND id <> ? AND stato = 'in_lavorazione' LIMIT 1`, busta)
	provate := 0
	for n, r := range x.rotte {
		metodo, perc, _ := strings.Cut(r.pattern, " ")
		if metodo != "POST" || !aperteNellaDemo[r.pattern] || perc == "/login" || perc == "/logout" ||
			r.pattern == rottaDocumentoVendita { // il suo rifiuto è un 404: lo prova TestDemoVenditaEmessaEDocumento
			continue
		}
		provate++
		b, id, prima := dip, busta, "/repairs/"+busta
		switch {
		case perc == "/repairs/{id}/cestino":
			id, prima = delCestino, "/repairs/"+delCestino
		case strings.HasPrefix(perc, "/cestino/"): // la busta che la rotta qui sopra ci ha messo
			id, prima = delCestino, "/cestino"
		case strings.HasPrefix(perc, "/ready-lots/"):
			id = lotto
		case strings.HasPrefix(perc, "/handovers/"):
			id = giro
		case strings.HasPrefix(perc, "/sales/"):
			id = ultimo(x.ind["GET /sales/{id}"])
		case n >= x.diPubblica:
			b, prima = pub, x.ind["GET /r/{token}"]
		}
		perc = strings.NewReplacer("{id}", id, "{busta}", busta, "{token}", ultimo(x.ind["GET /r/{token}"])).Replace(perc)
		b.vai("GET", prima, nil, nil)
		q := b.vai("POST", perc, modulo(b), nil)
		corpo := q.corpo
		if q.codice == http.StatusFound {
			corpo += b.vai("GET", q.location, nil, nil).corpo
		}
		if q.codice != http.StatusOK && q.codice != http.StatusFound || strings.Contains(corpo, msgSpentoInDemo) || nonTrovata.MatchString(corpo) {
			t.Errorf("%s: %d %q %q", perc, q.codice, q.location, nonTrovata.FindString(corpo))
		}
	}
	if provate < 40 {
		t.Errorf("solo %d scritture provate", provate)
	}
}

var nonTrovata = regexp.MustCompile(`role="alert"[^>]*>[^<]*non trovat[^<]*`)

// Una vendita dalla bozza al documento, tutta dalle pagine e con il telefono di chi compra: l'emissione dà il link della
// garanzia, che si apre sulla faccia pubblica, e il PDF si legge, ha il QR di quel link e nessun link con un numero.
func TestDemoVenditaEmessaEDocumento(t *testing.T) {
	x := nuovaProvaDemo(t)
	dip, pub := nuovoBrowser(t, x.interna), nuovoBrowser(t, x.pubblica)
	if r := dip.prova(dipendenteDemo, pwDemo); !redirectA(r, "/") {
		t.Fatalf("accesso: %d", r.codice)
	}
	dip.vai("GET", "/sales/nuova", nil, nil)
	r := dip.vai("POST", "/sales/nuova", bozzaMinima(dip, "buyer_phone", telefonoDemo), nil)
	id := x.uno(t, `SELECT max(id) FROM vendite`)
	scheda := "/sales/" + id
	if r.codice != http.StatusFound || !strings.HasPrefix(r.location, scheda) {
		t.Fatalf("bozza: %d %q", r.codice, r.location)
	}
	dip.vai("GET", scheda, nil, nil)
	r = dip.vai("POST", scheda+"/emetti", modulo(dip), nil)
	if stato := x.uno(t, `SELECT stato FROM vendite WHERE id = ?`, id); r.codice != http.StatusFound || stato != "issued" {
		t.Fatalf("emissione: %d %q, stato %q", r.codice, r.location, stato)
	}
	emessa := dip.vai("GET", r.location, nil, nil)
	contiene(t, "emissione", emessa.corpo, msgDocumentoEmesso)
	controllaPagina(t, "vendita emessa", emessa)
	link := regexp.MustCompile(regexp.QuoteMeta(pubblicoDemo) + `/w/[A-Za-z0-9_-]{43}`).FindString(emessa.corpo)
	if link == "" {
		t.Fatal("emissione senza il link della garanzia")
	}
	percorso := strings.TrimPrefix(link, pubblicoDemo)
	if g := pub.vai("GET", percorso, nil, nil); g.codice != http.StatusOK {
		t.Errorf("garanzia: %d", g.codice)
	}
	revisione := x.uno(t, `SELECT id FROM revisioni_vendite WHERE vendita_id = ?`, id)
	p := dip.vai("POST", scheda+"/document.pdf", modulo(dip, "revision_id", revisione, "public_token", strings.TrimPrefix(percorso, "/w/")), nil)
	if p.codice != http.StatusOK || p.h.Get("Content-Type") != "application/pdf; charset=utf-8" {
		t.Fatalf("documento: %d %q %.100q", p.codice, p.h.Get("Content-Type"), p.corpo)
	}
	controllaPDF(t, "documento della vendita", []byte(p.corpo))
	d, err := lettura.Leggi([]byte(p.corpo))
	if err != nil {
		t.Fatal(err)
	}
	contiene(t, "documento", lettura.TestoNormalizzato(d), "Anello inventato", "Acquirente Prova")
	var codici []string
	for _, pagina := range d.Pagine {
		qr, err := lettura.CodiciQR(pagina)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range qr {
			codici = append(codici, q.Testo)
		}
	}
	if !slices.Contains(codici, link) {
		t.Errorf("il QR del documento non porta alla garanzia: %d codici", len(codici))
	}
}

// Il cestino è permesso (D): il dipendente cancella una busta e la ripristina.
func TestDemoCestinoPermesso(t *testing.T) {
	x := nuovaProvaDemo(t)
	b := nuovoBrowser(t, x.interna)
	b.prova(dipendenteDemo, pwDemo)
	id := x.uno(t, `SELECT id FROM buste WHERE stato = 'in_lavorazione' AND cancellata_il IS NULL LIMIT 1`)
	nel := func() bool { return x.uno(t, `SELECT cancellata_il IS NOT NULL FROM buste WHERE id = ?`, id) == "1" }
	b.vai("GET", "/repairs/"+id, nil, nil)
	if r := b.vai("POST", "/repairs/"+id+"/cestino", modulo(b), nil); r.codice != http.StatusFound || !nel() {
		t.Fatalf("cestino: %d %v", r.codice, nel())
	}
	b.vai("GET", "/cestino", nil, nil)
	if r := b.vai("POST", "/cestino/repair/"+id+"/ripristina", modulo(b), nil); r.codice != http.StatusFound || nel() {
		t.Fatalf("ripristino: %d %v", r.codice, nel())
	}
}

// Anche con email e Telegram accesi e un cliente iscritto, nella demo la sua pagina non ha i due riquadri: le loro rotte
// sono chiuse. Gli stessi dati fuori dalla demo li mostrano tutti e due.
func TestDemoClienteSenzaRiquadri(t *testing.T) {
	p := telegramWebProva(t)
	nuova, iscritta := p.busta(t, nil), p.busta(t, func(a *buste.Accettazione) { a.NomeCliente = "Cliente Iscritto" })
	iscrittaWeb(t, p.d, iscritta.ID)
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), accounts.NuoviUtenti(p.d, p.o))
	dd.Orologio, dd.Buste, dd.IndirizzoPubblico = p.o, p.b, pubblicoEmail
	for _, demo := range []bool{false, true} {
		dd.Demo, dd.Limiti = demo, ratelimit.Nuovo(p.o)
		h, err := Pubblica(dd)
		if err != nil {
			t.Fatal(err)
		}
		for nome, token := range map[string]string{"nuova": nuova.Token, "iscritta": iscritta.Token} {
			r := nuovoBrowser(t, h).vai("GET", "/r/"+token, nil, nil)
			email, telegram := strings.Contains(r.corpo, `id="public-email`), strings.Contains(r.corpo, `id="public-telegram`)
			if r.codice != http.StatusOK || email == demo || telegram == demo {
				t.Errorf("demo %v, %s: %d, email %v, Telegram %v", demo, nome, r.codice, email, telegram)
			}
		}
	}
}

// /privacy nella demo è la pagina corta, senza l'informativa del negozio; fuori resta quella di sempre, e nessuna pagina
// ha una traccia della demo.
func TestDemoPrivacyESpenta(t *testing.T) {
	p := paginaClienteProva(t)
	c := p.busta(t, nil)
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), accounts.NuoviUtenti(p.d, p.o))
	dd.Buste, dd.Orologio = p.b, p.o
	for _, demo := range []bool{true, false} {
		dd.Demo, dd.Limiti = demo, ratelimit.Nuovo(p.o)
		h, err := Pubblica(dd)
		if err != nil {
			t.Fatal(err)
		}
		b, dentro := nuovoBrowser(t, h), nuovoBrowser(t, mustInterna(t, dd))
		privacy := b.vai("GET", "/privacy", nil, nil)
		if privacy.codice != http.StatusOK || strings.Contains(privacy.corpo, `id="demo-privacy"`) != demo {
			t.Fatalf("demo %v: privacy %d", demo, privacy.codice)
		}
		if demo {
			for _, s := range testoPrivacyDemo(2 * time.Hour) {
				contiene(t, "privacy", privacy.corpo, "<p>"+html.EscapeString(s)+"</p>")
			}
			nonContiene(t, "privacy", privacy.corpo, "Bottega di Prova", "bottega@esempio.it")
			// Testi definitivi (D-272): il contatto è il gruppo Telegram, senza segnaposto, indirizzi o link d'invito.
			testo := testoLetto(privacy.corpo, "demo-privacy")
			if !strings.HasSuffix(testo, "Per domande, o per far togliere subito qualcosa, scrivi nel gruppo Telegram di GestRip.") {
				t.Errorf("il contatto non chiude la pagina: %q", testo)
			}
			nonContiene(t, "privacy", strings.ToLower(testo), "[", "]", "da decidere", "bozza", "@", "t.me", "http")
			controllaPagina(t, "privacy", privacy)
			continue
		}
		cliente := b.vai("GET", "/r/"+c.Token, nil, nil)
		for _, r := range []risposta{privacy, cliente, dentro.vai("GET", "/login", nil, nil)} {
			// Senza i valori a caso, che ogni tanto contengono «demo».
			corpo := strings.ReplaceAll(senzaCSRFDellaPagina(r.corpo), c.Token, "")
			nonContiene(t, "demo spenta", strings.ToLower(corpo), "demo", "fascia", "format-detection")
		}
		if r := dentro.vai("POST", "/settings/logo", nil, nil); strings.Contains(r.corpo, msgSpentoInDemo) {
			t.Error("demo spenta: una rotta è chiusa dalla demo")
		}
	}
}

// A tetto pieno nessuna pagina, foto, documento o link sbagliato scrive nel registro delle azioni (slice 270): una lettura
// nuova che scrive una riga fuori dall'elenco di internal/audit/visite.go cade qui. Le modifiche si scrivono sempre.
func TestDemoTettoDelleVisite(t *testing.T) {
	x := nuovaProvaDemo(t)
	dip, pub := nuovoBrowser(t, x.interna), nuovoBrowser(t, x.pubblica)
	if r := dip.prova(dipendenteDemo, pwDemo); !redirectA(r, "/") {
		t.Fatalf("accesso: %d", r.codice)
	}
	tit := nuovoBrowser(t, x.interna)
	if r := tit.prova(titolareDemo, pwDemo); !redirectA(r, "/") {
		t.Fatalf("accesso del titolare: %d", r.codice)
	}
	x.percorsi(t, x.lottoInviato(t, dip))
	righe := func() int { return contaSQL(t, x.d, `SELECT count(*) FROM eventi_audit`) }
	ultima := func() string { return x.uno(t, `SELECT azione FROM eventi_audit ORDER BY id DESC LIMIT 1`) }
	viste := map[string]bool{}
	giro := func(cosa string) (scritte int) {
		for n, r := range x.rotte {
			perc, get := strings.CutPrefix(r.pattern, "GET ")
			if !get || !aperteNellaDemo[r.pattern] {
				continue
			}
			if v := x.ind[r.pattern]; v != "" {
				perc = v
			}
			b := dip
			if n >= x.diPubblica {
				b = pub
			} else if perc == "/login" {
				b = nuovoBrowser(t, x.interna)
			} else if !senza200[r.pattern] && (perc == "/audit" || strings.HasPrefix(perc, "/settings")) {
				// Le vede solo il titolare. Quelle di senza200 qui non hanno lavori e backup: le prova TestServeDemo.
				b = tit
			}
			prima := righe()
			codice := b.vai("GET", strings.TrimSuffix(perc, "{$}"), nil, nil).codice
			n := righe() - prima
			scritte += n
			if (codice != http.StatusOK) != senza200[r.pattern] || codice >= 500 || codice == http.StatusForbidden {
				t.Errorf("%s: %s risponde %d", cosa, r.pattern, codice)
			}
			if x.d.Visite != nil {
				if n != 0 {
					t.Errorf("%s: %s scrive %d righe a tetto pieno: %s", cosa, r.pattern, n, ultima())
				}
				continue
			}
			viste[r.pattern] = true
			voluta := visitaDi[r.pattern]
			sue := contaSQL(t, x.d, `SELECT count(*) FROM (SELECT azione FROM eventi_audit ORDER BY id DESC LIMIT ?) WHERE azione = ?`, n, voluta)
			if (n == 0) != (voluta == "") || n > 0 && sue == 0 {
				t.Errorf("%s: %s scrive %d righe, l'ultima %q, voluta %q", cosa, r.pattern, n, ultima(), voluta)
			}
		}
		return scritte
	}
	if n := giro("senza tetto"); n < 20 {
		t.Fatalf("senza tetto solo %d righe: la prova non guarda niente", n)
	}
	for p := range visitaDi {
		if !viste[p] {
			t.Errorf("%s: mai provata", p)
		}
	}
	if err := audit.LimitaVisite(context.Background(), x.d, 1); err != nil {
		t.Fatal(err)
	}
	giro("a tetto pieno")
	prima := righe()
	for _, p := range []string{"/r/sbagliato", "/w/sbagliato", "/g/9?t=x", "/lotto/sbagliato", "/artigiano/1?t=x", "/stato/9999/26?pw=x"} {
		for range 30 { // oltre il limite della faccia pubblica
			if c := pub.vai("GET", p, nil, nil).codice; c < 400 || c >= 500 {
				t.Errorf("%s: %d", p, c)
			}
		}
	}
	if r := dip.vai("POST", "/cerca-qr", modulo(dip, "codice", "non-c-e"), nil); r.codice >= 400 {
		t.Errorf("ricerca: %d", r.codice)
	}
	// I blocchi si registrano anche a tetto pieno, e sono le sole righe nuove.
	sicurezza := contaSQL(t, x.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'security.%' AND id > (SELECT max(id) FROM eventi_audit) - ?`, righe()-prima)
	if n := righe() - prima; n == 0 || n != sicurezza {
		t.Errorf("link sbagliati e ricerche: %d righe a tetto pieno, %d di sicurezza, l'ultima %s", n, sicurezza, ultima())
	}
	prima = righe()
	if _, err := x.b.CambiaFissata(context.Background(), 1, audit.Contesto{Attore: dipendenteDemo}); err != nil {
		t.Fatal(err)
	}
	if n := righe() - prima; n != 1 {
		t.Errorf("una modifica a tetto pieno: %d righe, voluta una", n)
	}
}

// La durata nei testi (slice 270): una sola fonte, e senza la durata le facce della demo non si costruiscono.
func TestDemoDurataNeiTesti(t *testing.T) {
	for ore, vuole := range map[int]string{1: "Ogni ora", 2: "Ogni due ore", 10: "Ogni dieci ore", 11: "Ogni 11 ore", 24: "Ogni 24 ore"} {
		d := time.Duration(ore) * time.Hour
		contiene(t, "fascia", testoFasciaDemo(d), " "+vuole+" si cancella tutto")
		contiene(t, "privacy", strings.Join(testoPrivacyDemo(d), "\n"), "\n"+vuole+" i dati della prova")
	}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.DiscardHandler), &utentiFinti{attivo: true})
	dd.Demo, dd.DemoRicambio = true, 0
	if _, err := Interna(dd); err == nil {
		t.Error("faccia interna della demo costruita senza la durata")
	}
	if _, err := Pubblica(dd); err == nil {
		t.Error("faccia pubblica della demo costruita senza la durata")
	}
	if dd.Demo = false; mustInterna(t, dd) == nil {
		t.Error("a demo spenta la durata non serve")
	}
}

// Il corpo di un modulo ha un tetto basso solo nella demo: oltre è il 413 di sempre, prima del token.
func TestDemoModuloPiccolo(t *testing.T) {
	x := nuovaProvaDemo(t)
	corpo := func(n int) url.Values { return url.Values{"x": {strings.Repeat("a", n-len("x="))}} }
	for n, vuole := range map[int]int{limiteModuloDemo: http.StatusForbidden, limiteModuloDemo + 1: http.StatusRequestEntityTooLarge} {
		if r := nuovoBrowser(t, x.interna).vai("POST", "/nuova", corpo(n), nil); r.codice != vuole {
			t.Errorf("interna, %d byte: %d, voluto %d", n, r.codice, vuole)
		}
		if r := nuovoBrowser(t, x.pubblica).vai("POST", "/r/x/messaggio", corpo(n), nil); r.codice != vuole {
			t.Errorf("pubblica, %d byte: %d, voluto %d", n, r.codice, vuole)
		}
	}
	dip := nuovoBrowser(t, x.interna)
	if r := dip.prova(dipendenteDemo, pwDemo); !redirectA(r, "/") {
		t.Fatalf("accesso: %d", r.codice)
	}
	dip.vai("GET", "/nuova", nil, nil)
	lunga := strings.Repeat("è", 5500)
	if r := dip.vai("POST", "/nuova", con(bustaProva(dip), "repair[description]", lunga), nil); r.codice != http.StatusFound ||
		contaSQL(t, x.d, `SELECT count(*) FROM buste WHERE descrizione = ?`, lunga) != 1 {
		t.Errorf("lavorazione di 5.500 accentate: %d", r.codice)
	}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.DiscardHandler), &utentiFinti{attivo: true})
	for n, vuole := range map[int]int{LimiteModulo: http.StatusForbidden, LimiteModulo + 1: http.StatusRequestEntityTooLarge} {
		if r := nuovoBrowser(t, mustInterna(t, dd)).vai("POST", "/login", corpo(n), nil); r.codice != vuole {
			t.Errorf("demo spenta, %d byte: %d, voluto %d", n, r.codice, vuole)
		}
	}
}
