package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il guscio delle pagine (ADM-22, ADM-01, ADM-08, e di ADM-07 quanto serve al guscio), come
// Layouts.app/1, Layouts.settings/1, root.html.heex e GestripStandalone.Pwa dello standalone:
//   - ogni pagina del personale ha la stessa barra con il menu ☰ (le voci delle aree che il Go ha,
//     «Cambia tema», «Esci»), «🏠 Lista» e il selettore delle tavolozze;
//   - login e reset collegano manifest e worker ma restano senza tavolozza e senza menu;
//   - le altre pagine aperte (l'invito) non hanno né manifest né tavolozza.
//
// La superficie la decide la rotta, come i pipeline :staff_shell e :login_page: il guscio interno
// solo per le rotte registrate con rottaConGuscio, l'ingresso per quelle in rotteIngresso, il
// resto è pubblico. Una pagina dimenticata, anche del personale (come l'anteprima del cliente
// dello standalone), riceve meno, mai di più.

const (
	chiaveTema = "app-tema"
	oro        = "#b8960c"
	inchiostro = "#1c1409" // la barra del browser sul login e sulle pagine pubbliche
	// Gli indirizzi del manifest e delle icone, scritti una volta (Pwa.precache/0).
	indirizzoManifest = "/manifest.webmanifest"
	indirizzoIcona192 = "/branding/icon-192.png"
	indirizzoIcona512 = "/branding/icon-512.png"
)

// tema è una tavolozza di Pwa.themes/0: colore della pagina, delle superfici, accento,
// inchiostro, linee, e se è scura.
type tema struct {
	ID, Etichetta                                  string
	Pagina, Superficie, Accento, Inchiostro, Linea string
	Scuro                                          bool
}

// Campioni sono i quattro colori che il bottone della tavolozza dipinge, nell'ordine dello
// standalone (pagina, superficie, accento, inchiostro).
func (t tema) Campioni() []string { return []string{t.Pagina, t.Superficie, t.Accento, t.Inchiostro} }

// temi sono le otto tavolozze dello standalone, nel suo ordine; la prima, senza id, è quella di
// partenza e sta sul :root nudo.
var temi = []tema{
	{"", "Oro gestrip (default)", "#faf9f5", "#ffffff", oro, inchiostro, "#e2d9c0", false},
	{"sabbia", "Sabbia", "#faf6f0", "#fffaf2", "#92400e", "#1c1917", "#e7d6bf", false},
	{"chiaro", "Chiaro", "#f8fafc", "#ffffff", "#2563eb", "#0f172a", "#e2e8f0", false},
	{"marina", "Marina", "#f0f6fc", "#ffffff", "#1e40af", "#1e293b", "#cbd5e1", false},
	{"smeraldo", "Smeraldo", "#f0fdf4", "#ffffff", "#065f46", "#064e3b", "#bbf7d0", false},
	{"crepuscolo", "Crepuscolo", "#3a4253", "#4a5468", "#fbbf24", "#f1f5f9", "#5a6478", true},
	{"notte", "Notte", "#0f172a", "#1e293b", "#d4a017", "#e5e7eb", "#334155", true},
	{"ambra", "Ambra", "#1c1c1c", "#2a2a2a", "#ff9900", "#f5f5f5", "#3f3f3f", true},
}

// temiScuri sono gli id delle tre tavolozze scure: lo script mette data-theme="dark" accanto.
func temiScuri() []string {
	var s []string
	for _, t := range temi {
		if t.Scuro {
			s = append(s, t.ID)
		}
	}
	return s
}

// cssTemi è il foglio delle tavolozze, scritto dalla tabella come Pwa.theme_css/0 (stesso testo):
// un blocco per tavolozza, il corpo dipinto con il colore della pagina, la scelta attiva segnata e
// il comando «Cambia tema» rivelato (è disegnato hidden, così dove non c'è la tavolozza non c'è
// nemmeno il comando).
func cssTemi() string {
	var b strings.Builder
	for _, t := range temi {
		sel := `:root[data-tema="` + t.ID + `"]`
		if t.ID == "" {
			sel = ":root"
		}
		schema := "light"
		if t.Scuro {
			schema = "dark"
		}
		b.WriteString(sel + " {\n  --color-base-100: " + t.Superficie + ";\n  --color-base-200: " + t.Pagina +
			";\n  --color-base-300: " + t.Linea + ";\n  --color-base-content: " + t.Inchiostro + ";\n  --color-primary: " + t.Accento +
			";\n  color-scheme: " + schema + ";\n}\n")
	}
	b.WriteString("body { background-color: var(--color-base-200); }\n")
	b.WriteString("[data-theme-choose][data-theme-active] { border-color: var(--color-primary); border-width: 3px; }\n")
	b.WriteString("@layer base { [data-theme-picker-open][hidden] { display: inline-flex !important; } }\n")
	return b.String()
}

// voceMenu è una voce del menu ☰ di Layouts.navigation/1. Rotta è il pattern Go che la fa
// comparire: finché l'area non c'è nel Go, la voce non si mostra (niente link verso un 404).
type voceMenu struct {
	Href, Etichetta, Rotta  string
	SoloTitolare, Rimandata bool
}

// vociMenu sono tutte le voci dello standalone, nel suo ordine e con le sue etichette. «Esci» e
// «Cambia tema» non sono qui: ci sono sempre. «Statistiche» è dopo la v1 (inventario, ADM-22).
var vociMenu = []voceMenu{
	{"/", "Riparazioni", "GET /{$}", false, false},
	{"/sales", "Vendite", "GET /sales", false, false},
	{"/settings", "Impostazioni", "GET /settings", true, false},
	{"/audit", "Registro attività", "GET /audit", true, false},
	{"/handovers", "📤 Consegne", "GET /handovers", false, false},
	{"/handovers/history", "📋 Storico consegne", "GET /handovers/history", false, false},
	{"/handovers/reminders", "⏰ Solleciti pendenti", "GET /handovers/reminders", false, false},
	{"/ready-lots", "📦 Avvisi oreficeria", "GET /ready-lots", false, false},
	{"/emergenza", "🚨 Registro Emergenza", "GET /emergenza", false, false},
	{"/settings/anagrafiche", "Anagrafiche", "GET /settings/anagrafiche", false, false},
	{"/labels", "🏷️ Etichette QR", "GET /labels", false, false},
	{"/statistiche", "📊 Statistiche", "GET /statistiche", false, true},
	{"/cestino", "🗑 Cestino", "GET /cestino", false, false},
}

// schedaImpostazioni è una scheda di Layouts.settings/1; Rotta la fa comparire, come per il menu.
type schedaImpostazioni struct {
	Chiave, Etichetta, Href, Rotta string
}

var schedeImpostazioni = []schedaImpostazioni{
	{"shop", "Negozio", "/settings/shop", "GET /settings/shop"},
	{"templates", "Messaggi WhatsApp", "/settings/templates", "GET /settings/templates"},
	{"providers", "Provider", "/settings/providers", "GET /settings/providers"},
	{"assistente", "Assistente", "/settings/assistente", "GET /settings/assistente"},
	{"promemoria", "Promemoria", "/settings/promemoria", "GET /settings/promemoria"},
	{"utenti", "Utenti", "/settings/utenti", "GET /settings/utenti"},
	{"cestino", "Cestino", "/settings/cestino", "GET /settings/cestino"},
	{"retention-foto", "Foto", "/settings/retention-foto", "GET /settings/retention-foto"},
}

// schedeSoloGo sono le schede che lo standalone non ha, dopo le sue: la stampa diretta (slice 046,
// D-08 e D-09), il backup (slice 126, OPS-28: lo standalone lo fa fuori dal pacchetto) e gli aggiornamenti (slice
// 216b, D-226).
var schedeSoloGo = []schedaImpostazioni{
	{"stampanti", "Stampanti", "/settings/stampanti", "GET /settings/stampanti"},
	{"backup", "Backup", "/settings/backup", "GET /settings/backup"},
	{"aggiornamenti", "Aggiornamenti", "/settings/aggiornamenti", "GET /settings/aggiornamenti"},
}

// schedaDelModello dice quale scheda è aperta per ogni pagina delle impostazioni.
var schedaDelModello = map[string]string{"negozio": "shop", "utenti": "utenti", "stampanti": "stampanti", "testi": "templates", "provider": "providers", "assistente": "assistente", "promemoria": "promemoria", "backup": "backup", "ripristino": "backup", "aggiornamenti": "aggiornamenti", "torna_indietro": "aggiornamenti", "cestino_durata": "cestino", "conservazione_foto": "retention-foto"}

// varianteDelModello: la pagina iniziale ha il menu della bottega (variant="workshop" di
// WorkshopLive), le altre quello dell'app.
var varianteDelModello = map[string]string{"home": "workshop", "nuova": "workshop", "cercaqr": "workshop", "conferma_consegna": "workshop"}

// titoloDelModello è il page_title delle pagine che lo hanno: live_title lo scrive con il suffisso
// « · Laboratorio»; le altre restano «GestRip».
var titoloDelModello = map[string]string{"anagrafiche": "Anagrafiche", "promemoria": "Promemoria e job", "consegne": "Consegna ad artigiano", "lotti": "Avviso oreficeria", "lotti_storico": "Storico lotti", "lotto_storico": "Storico lotti", "storico": "Storico consegne", "solleciti": "Solleciti pendenti", "nuova": "Nuova riparazione", "home": "Riparazioni", "cercaqr": "Riparazioni", "conferma_consegna": "Riparazioni", "cestino": "Cestino", "cestino_durata": "Cestino", "vendite": "Vendite", "conservazione_foto": "Ritenzione foto"}

// senzaAllarmeDelModello sono le pagine del titolare senza il banner dei backup: la pagina Backup (i problemi sono
// nel suo riquadro) e la firma, che il titolare passa al cliente sul tablet (slice 126, revisione).
var senzaAllarmeDelModello = map[string]bool{"backup": true, "firma": true}

// senzaPulsantiDelModello sono le pagine interne senza i pulsanti flottanti (fabs={false}).
var senzaPulsantiDelModello = map[string]bool{"firma": true}

// superficie è il segno che la rotta mette sulla pagina (page_surface dello standalone).
type superficie int

const (
	superficiePubblica superficie = iota // nessun manifest, nessuna tavolozza
	superficieIngresso                   // login e reset: manifest sì, tavolozza no
	superficieInterna                    // le pagine del personale: tutto
)

// rotteIngresso sono le rotte del pipeline :login_page dello standalone.
var rotteIngresso = []string{"GET /login", "POST /login", "GET /reset-request", "POST /reset-request", "GET /reset/{token}", "POST /reset/{token}"}

// superficieDi: il guscio interno solo se la rotta lo chiede (rottaConGuscio); login e reset sono
// l'ingresso; tutto il resto, anche una pagina del personale non marcata, è pubblico.
func superficieDi(pattern string, guscio bool) superficie {
	switch {
	case guscio:
		return superficieInterna
	case slices.Contains(rotteIngresso, pattern):
		return superficieIngresso
	}
	return superficiePubblica
}

type chiaveSuperficie struct{}

func conSuperficie(s superficie, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), chiaveSuperficie{}, s)))
	})
}

func superficieRichiesta(r *http.Request) superficie {
	s, _ := r.Context().Value(chiaveSuperficie{}).(superficie)
	return s
}

// schedaVista è una scheda come la pagina la disegna.
type schedaVista struct {
	schedaImpostazioni
	Aperta bool
}

// guscio è quello che base.html riceve per la testa, la barra e la coda.
type guscio struct {
	Interna, Installabile bool
	ColoreBarra           string
	NomeNegozio           string
	Variante              string     // "app" o "workshop"
	Titolo                string     // page_title, "" se la pagina non lo ha
	Menu                  []voceMenu // le voci per questo ruolo
	Schede                []schedaVista
	SchedaAperta          string
	Temi                  []tema
	// ScuriTesto sono le tavolozze scure separate da uno spazio, per l'attributo data-scure di tema.js (non «scuri»: html/template legge un nome con «uri» come un indirizzo) (slice 200).
	ScuriTesto string
	Chiave     string
	// Utente è l'id dell'utente della sessione, nel meta gestrip-utente delle pagine interne: la coda
	// delle foto in background (slice 044b) manda solo le foto scelte da quell'utente. Non è un
	// segreto (nessun accesso si fa con l'id); 0 se la pagina non ha un utente.
	Utente int64
	// SenzaPulsanti toglie «🏠 Lista» (fabs={false} di Layouts.app): la pagina di firma non ha
	// pulsanti flottanti sopra il riquadro, come firma.html della sorgente.
	SenzaPulsanti bool
	// Bottega è il nome del negozio nell'intestazione della bottega (conBottega), "" senza.
	Bottega string
	// StileBarra e BarraColorata sono lo style e la classe navbar-tinted della barra (slice 172, ADM-06: Appearance.css/1
	// e tinted?/1 in Layouts.app e nella barra di WorkshopLive): "" e falso finché il titolare non sceglie. Lo style è
	// fatto solo dei valori che buste.LeggiAspetto ha ricontrollato (colori #RRGGBB, grandezza intera), mai testo libero.
	StileBarra    template.CSS
	BarraColorata bool
	// Campanella è la campanella del negozio (CLI-15), nil senza un utente o se non si legge.
	Campanella *campanellaVista
	// AllarmeBackup è il banner rosso dei backup (slice 126, risposta H): solo per il titolare, solo sulle pagine
	// interne, nil senza problemi. Non sulle pagine di senzaAllarmeDelModello (Backup e firma).
	AllarmeBackup *allarmeVista
	// Aggiornamento è il banner «c'è un aggiornamento» (slice 213, D-223): solo per il titolare, sulle pagine interne
	// del banner dei backup, nil senza una versione pronta.
	Aggiornamento *aggiornamentoVista
	// MessiDaParte è il banner dei dati messi da parte vicini alla cancellazione dei 90 giorni (slice 216a, D-226): solo
	// per il titolare, sulle pagine interne del banner dei backup, vuoto senza voci.
	MessiDaParte []messaDaParteVista
	// SenzaEstrazione è il banner «l'estrazione automatica dai dettati non è disponibile» (slice 260, D-255): solo per il
	// titolare, sulle pagine interne del banner dei backup.
	SenzaEstrazione bool
	// CopiaIsolata è il banner della copia ripristinata ancora isolata (slice 131, D-118 (d)): per tutto il
	// personale, sulle pagine interne, finché serve non riparte; nil fuori da una copia isolata.
	CopiaIsolata *copiaIsolataVista
	// Emergenza è il banner del registro di emergenza aperto (slice 180, EME-21): per tutto il personale, su ogni pagina
	// interna, nil senza un evento aperto. Lo mette mostraConInfo (bannerEmergenza, emergenza.go), non guscioPer: la
	// pagina dell'indice gli passa l'evento che ha già letto.
	Emergenza *bannerEmergenzaVista
	// Demo è il testo della fascia del modo demo (slice 268), su ogni pagina di ogni superficie; "" fuori dalla demo.
	Demo string
}

// preparaGuscio sceglie, dopo la registrazione delle rotte, le voci del menu e le schede che hanno
// la loro rotta. «🏠 Lista» porta a /, che c'è sempre: si mostra su ogni pagina interna.
func (f *facciaWeb) preparaGuscio() {
	registrate := map[string]bool{}
	for _, r := range f.rotte {
		registrate[r.pattern] = true
	}
	f.menu = nil
	for _, v := range vociMenu {
		if registrate[v.Rotta] && !v.Rimandata {
			f.menu = append(f.menu, v)
		}
	}
	f.schede = nil
	for _, s := range slices.Concat(schedeImpostazioni, schedeSoloGo) {
		if registrate[s.Rotta] {
			f.schede = append(f.schede, s)
		}
	}
}

// guscioPer è il guscio della pagina nome per questa richiesta. Il falso è un profilo del negozio che non si legge
// su una pagina interna: il chiamante risponde 500, come lo standalone (shop_name/0 solleva nel layout).
func (f *facciaWeb) guscioPer(r *http.Request, nome string) (guscio, bool) {
	s := superficieRichiesta(r)
	g := guscio{ColoreBarra: inchiostro, Installabile: s != superficiePubblica, Demo: f.fasciaDemo()}
	if s != superficieInterna {
		return g, true
	}
	nomeNegozio, ok := f.nomeNegozioPerApp(r)
	if !ok {
		return g, false
	}
	titolare := false
	var utente int64
	if u := statoDi(r).utente; u != nil {
		titolare, utente = u.Ruolo == accounts.Titolare, u.ID
	}
	aspetto, err := f.buste.LeggiAspetto(r.Context())
	if err != nil {
		// Appearance.read/0 solleva nel layout dello standalone: la pagina è quella d'errore.
		f.letturaNonRiuscita(r, "colori della barra non letti", "tipo", err)
		return g, false
	}
	g.StileBarra, g.BarraColorata = template.CSS(aspetto.CSS()), aspetto.Colorata()
	g.Interna, g.ColoreBarra, g.NomeNegozio, g.Utente = true, oro, nomeNegozio, utente
	g.Variante, g.Titolo, g.SenzaPulsanti = "app", titoloDelModello[nome], senzaPulsantiDelModello[nome]
	if v, ok := varianteDelModello[nome]; ok {
		g.Variante = v
	}
	for _, v := range f.menu {
		if !v.SoloTitolare || titolare {
			g.Menu = append(g.Menu, v)
		}
	}
	if aperta, ok := schedaDelModello[nome]; ok {
		g.SchedaAperta = aperta
		for _, x := range f.schede {
			g.Schede = append(g.Schede, schedaVista{x, x.Chiave == aperta})
		}
	}
	g.Temi, g.ScuriTesto, g.Chiave = temi, strings.Join(temiScuri(), " "), chiaveTema
	if utente != 0 {
		g.Campanella = f.campanella(r)
	}
	if titolare && !senzaAllarmeDelModello[nome] {
		g.AllarmeBackup = f.allarmeBackup(r)
		g.Aggiornamento = f.bannerAggiornamento()
		g.MessiDaParte = f.bannerMessiDaParte()
		g.SenzaEstrazione = f.bannerSenzaEstrazione()
	}
	if utente != 0 {
		g.CopiaIsolata = f.bannerCopiaIsolata(r, nome, titolare)
	}
	return g, true
}

// campanellaVista è la campanella come la disegna Layouts.bell/1 (CLI-15): letta a ogni pagina e
// ferma, come put_bell/2 delle pagine di controller dello standalone (il Go non ha l'aggiornamento
// in diretta di LiveView né il toast).
type campanellaVista struct {
	Totale int64
	Titolo string // bell_title/1: «2 msg · 1 confermati»
	Voci   []voceCampanella
}

type voceCampanella struct {
	Tipo                   string // message, approved, rejected
	ID                     int64
	Etichetta, Quando, ISO string
	Nome, Numero           string
}

var etichetteCampanella = map[string]string{"message": "💬 Messaggio", "approved": "🤝 Confermato", "rejected": "🤝 Rifiutato"}

// campanella legge la campanella; un errore la toglie dalla pagina, che resta.
func (f *facciaWeb) campanella(r *http.Request) *campanellaVista {
	c, err := f.buste.LeggiCampanella(r.Context())
	if err != nil {
		f.letturaNonRiuscita(r, "campanella non letta", "tipo", err)
		return nil
	}
	v := &campanellaVista{Totale: c.Totale}
	var parti []string
	for _, p := range []struct {
		n      int64
		parola string
	}{{c.Messaggi, "msg"}, {c.Approvati, "confermati"}, {c.Rifiutati, "rifiutati"}} {
		if p.n != 0 {
			parti = append(parti, strconv.FormatInt(p.n, 10)+" "+p.parola)
		}
	}
	v.Titolo = strings.Join(parti, " · ")
	oggi := clock.Oggi(f.orologio)
	for _, n := range c.Recenti {
		v.Voci = append(v.Voci, voceCampanella{Tipo: n.Tipo, ID: n.BustaID, Etichetta: etichetteCampanella[n.Tipo],
			Quando: quandoCampanella(n.Il, oggi), ISO: n.Il.UTC().Format(db.FormatoIstante), Nome: n.Nome, Numero: n.Numero})
	}
	return v
}

// quandoCampanella è bell_when/1: «oggi 14:32», «ieri 09:10», poi il giorno («03/11 09:10»).
func quandoCampanella(t time.Time, oggi clock.Data) string {
	ora := clock.Formatta(t, "15:04")
	switch oggi.Sub(clock.DataDi(t)) {
	case 0:
		return "oggi " + ora
	case 1:
		return "ieri " + ora
	}
	return clock.Formatta(t, "02/01 15:04")
}

// impostazioni è /settings: nello standalone è la scheda Negozio (ADM-02, nel Go dalla slice 087), la prima
// delle schede; va alla prima scheda che c'è.
func (f *facciaWeb) impostazioni(w http.ResponseWriter, r *http.Request) {
	dove := "/"
	if len(f.schede) > 0 {
		dove = f.schede[0].Href
	}
	f.vaiA(w, r, dove)
}

// ---- PWA: manifest, worker, icone (ADM-07, quanto serve al guscio) ----

// nomeNegozioPerApp è il nome sotto l'icona dell'app (ADM-07, slice 170): OnlineSales.shop_name/0, il nome
// del profilo o «Negozio». Un profilo che non si legge ferma la pagina con il 500, come il manifest e come lo
// standalone (shop_name/0 solleva nel layout; coordinatore, revisione della 170): il falso, con la riga nel registro.
func (f *facciaWeb) nomeNegozioPerApp(r *http.Request) (string, bool) {
	p, err := f.buste.LeggiProfiloNegozio(r.Context())
	if err != nil {
		f.letturaNonRiuscita(r, "profilo del negozio non letto per il guscio", "tipo", err)
		return "", false
	}
	return nomeDelNegozio(p), true
}

// manifesto è Pwa.manifest/0 con il nome del negozio (OnlineSales.shop_name/0).
func manifesto(nome string) map[string]any {
	return map[string]any{
		"name":             nome,
		"short_name":       "GestRip",
		"description":      "Gestione riparazioni oreficeria",
		"start_url":        "/",
		"scope":            "/",
		"display":          "standalone",
		"orientation":      "portrait",
		"background_color": oro,
		"theme_color":      oro,
		"icons": []map[string]string{
			{"src": indirizzoIcona192, "sizes": "192x192", "type": "image/png", "purpose": "any"},
			{"src": indirizzoIcona512, "sizes": "512x512", "type": "image/png", "purpose": "any maskable"},
		},
	}
}

// precache sono gli indirizzi che il worker mette in cache all'installazione (Pwa.precache/0).
func precache() []string { return []string{indirizzoManifest, indirizzoIcona192, indirizzoIcona512} }

// jsonComeJason scrive come Jason: chiavi di una mappa in ordine, nessun escape HTML, senza a capo.
func jsonComeJason(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err) // solo mappe e stringhe: non succede
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// serviManifest è PwaController.manifest/2: niente sessione, la cache di Plug, il nome dal profilo (slice
// 170). Un profilo che non si legge è il 500, come shop_name/0 che solleva nello standalone.
func (f *facciaWeb) serviManifest(w http.ResponseWriter, r *http.Request) {
	p, err := f.buste.LeggiProfiloNegozio(r.Context())
	if err != nil {
		f.letturaNonRiuscita(r, "profilo del negozio non letto per il manifest", "tipo", err)
		Errore(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	_, _ = w.Write(jsonComeJason(manifesto(nomeDelNegozio(p)))) // un client andato via: niente da fare
}

// corpoWorker è priv/sw.js dello standalone con la lista del precache scritta dentro.
var corpoWorker = strings.Replace(string(leggiStatico("sw.js")), "__PRECACHE__", string(jsonComeJason(precache())), 1)

// serviWorker è PwaController.service_worker/2: Service-Worker-Allowed e no-cache, così un worker
// nuovo si scarica davvero.
func serviWorker(w http.ResponseWriter, _ *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("Service-Worker-Allowed", "/")
	h.Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(corpoWorker))
}

// ---- Asset: foglio e script delle pagine, nel binario ----

//go:embed statici
var fileStatici embed.FS

func leggiStatico(nome string) []byte {
	b, err := fileStatici.ReadFile("statici/" + nome)
	if err != nil {
		panic(err) // un file incorporato che manca è un errore di compilazione
	}
	return b
}

type fileAsset struct {
	tipo  string
	corpo []byte
}

// Gli asset delle pagine: ognuno servito sotto /assets/ con un pezzo dell'hash nel nome, così si
// tiene in cache un anno e cambia indirizzo quando cambia (come phx.digest). Niente query: il
// worker non mette in cache un indirizzo con la query. jsqr.min.js (jsQR 1.4.0, Apache-2.0, licenza
// in statici/LICENSE-jsqr.txt; slice 055) è il decodificatore del lettore con la fotocamera: sta nel
// binario, niente CDN, perché il negozio deve funzionare anche senza internet. app.js lo carica solo
// al primo tocco su 📷, dall'indirizzo scritto al posto di "__JSQR__" (per questo jsqr.min.js viene
// prima: il suo indirizzo entra nell'hash di app.js).
//
// Dalla slice 200 (Content-Security-Policy, script-src e style-src 'self') sono asset anche quello che prima era scritto
// nelle pagine: pwa.js (la registrazione del worker), tema.js (le tavolozze), temi.css (il loro foglio, scritto da
// cssTemi), privacy.css (la stampa dell'informativa) e processore-audio.js (l'AudioWorklet del microfono, che app.js
// carica dall'indirizzo scritto al posto di "__PROCESSORE__", come jsQR).
var assetPerNome, percorsiAsset = caricaAsset(map[string]string{"temi.css": cssTemi()},
	"jsqr.min.js", "processore-audio.js", "app.css", "app.js", "settings-tabs.css", "pwa.js", "tema.js", "temi.css", "privacy.css", "demo.css")

// segnapostoJsQR e segnapostoProcessore sono i testi di app.js che diventano gli indirizzi di jsqr.min.js e di
// processore-audio.js (stringhe JSON).
const (
	segnapostoJsQR       = `"__JSQR__"`
	segnapostoProcessore = `"__PROCESSORE__"`
)

// caricaAsset legge gli asset nomi dal binario, o da generati quando il nome c'è (un foglio scritto dal programma).
func caricaAsset(generati map[string]string, nomi ...string) (map[string]fileAsset, map[string]string) {
	perNome, percorsi := map[string]fileAsset{}, map[string]string{}
	tipi := map[string]string{".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8"}
	for _, n := range nomi {
		var corpo []byte
		if g, ok := generati[n]; ok {
			corpo = []byte(g)
		} else {
			corpo = leggiStatico(n)
		}
		if n == "app.js" {
			for _, x := range []struct{ segnaposto, asset string }{{segnapostoJsQR, "jsqr.min.js"}, {segnapostoProcessore, "processore-audio.js"}} {
				p, ok := percorsi[x.asset]
				if !ok || bytes.Count(corpo, []byte(x.segnaposto)) != 1 {
					panic("web: app.js senza il segnaposto di " + x.asset + ", o " + x.asset + " dopo app.js")
				}
				corpo = bytes.Replace(corpo, []byte(x.segnaposto), jsonComeJason(p), 1)
			}
		}
		h := sha256.Sum256(corpo)
		ext := path.Ext(n)
		conHash := strings.TrimSuffix(n, ext) + "-" + hex.EncodeToString(h[:6]) + ext
		perNome[conHash] = fileAsset{tipi[ext], corpo}
		percorsi[n] = "/assets/" + conHash
	}
	return perNome, percorsi
}

// percorsoAsset è l'indirizzo di un asset per le pagine ({{asset "app.css"}}).
func percorsoAsset(nome string) string {
	p, ok := percorsiAsset[nome]
	if !ok {
		panic("web: asset sconosciuto " + nome)
	}
	return p
}

// serviAsset è GET /assets/{nome}: un nome che non c'è è il 404 dello standalone. L'asset si
// serve solo dal suo indirizzo esatto, come arriva (senza barre in più, senza caratteri
// codificati): faccia ripulisce il percorso, e il worker terrebbe in cache due copie degli stessi
// byte sotto due chiavi.
func serviAsset(w http.ResponseWriter, r *http.Request) {
	nome := r.PathValue("nome")
	a, ok := assetPerNome[nome]
	if !ok || percorsoArrivato(r) != "/assets/"+nome {
		NonTrovata(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.tipo)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(a.corpo)
}

// percorsoArrivato è il percorso della richiesta come l'ha scritto il client, prima della pulizia
// di faccia (la query non conta).
func percorsoArrivato(r *http.Request) string {
	p, _, _ := strings.Cut(r.RequestURI, "?")
	if !strings.HasPrefix(p, "/") {
		// forma assoluta (http://host/percorso): conta il percorso, così com'è scritto
		if u, err := url.ParseRequestURI(p); err == nil {
			return u.EscapedPath()
		}
		return ""
	}
	return p
}

// registraGuscio registra /settings, manifest, worker, logo e icone (marchio.go) e asset sulla faccia interna.
func (f *facciaWeb) registraGuscio(mux *http.ServeMux) {
	f.rotta(mux, "GET /settings", soloTitolare, f.impostazioni)
	f.speciale(mux, "GET "+indirizzoManifest, aperta, http.HandlerFunc(f.serviManifest))
	f.speciale(mux, "GET /sw.js", aperta, http.HandlerFunc(serviWorker))
	f.registraMarchio(mux)
	f.speciale(mux, "GET /assets/{nome}", aperta, http.HandlerFunc(serviAsset))
}
