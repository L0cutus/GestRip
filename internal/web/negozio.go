package web

import (
	"errors"
	"html/template"
	"net/http"
	"regexp"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/buste"
)

// La pagina «Impostazioni del negozio», sezione del profilo (slice 087, ADM-02), come ShopLive dello standalone
// (go-baseline) per gli eventi save, save_operator, save_estimate e save_appearance, solo per il titolare (live_session
// :owner). «Logo e icone» (ADM-05) dalla slice 171, in logo.go. Senza LiveView:
//   - GET /settings/shop disegna il modulo #shop-form con il profilo salvato (vuoto senza profilo);
//   - POST /settings/shop è l'evento save (shop_profile[<campo>], gli stessi nomi dello standalone):
//     riuscito, ritorno alla pagina (302) con «Impostazioni salvate. I documenti emessi restano invariati.»
//     (come put_flash e il modulo ricostruito dal profilo salvato); rifiutato, la pagina ridisegnata (200)
//     con l'errore sotto ogni campo e i valori del changeset, senza messaggio in alto;
//   - un modulo senza la mappa shop_profile è il catch-all di handle_event: «Richiesta non riconosciuta:
//     nessuna impostazione salvata.»
//   - la sezione «Stima tempi» (slice 102, ADM-04, RIP-H-55) ha il suo modulo #estimate-form e la sua rotta, POST
//     /settings/shop/stima (l'evento save_estimate: estimate[enabled], estimate[artisan_min], estimate[artisan_max]):
//     riuscito, ritorno alla pagina (302, come push_navigate) con «Stima tempi salvata.»; un modulo senza la mappa
//     estimate è lo stesso catch-all; un guasto del database «Stima tempi non salvata: riprova.» con le impostazioni
//     lette di nuovo (non quelle scritte). I giorni non si rifiutano mai: si riportano (buste.SalvaStima).
//   - la sezione «Operatività» (slice 169, ADM-03), fra il profilo e la stima come in ShopLive, ha il modulo #operator-form
//     e la rotta POST /settings/shop/operativita (l'evento save_operator: operator[due_days], operator[show_ready],
//     operator[show_delivered], operator[gallery_size]): riuscito, ritorno alla pagina (302) con «Impostazioni di
//     operatività salvate.» (D-164: lo standalone scrive «operativita» senza accento); un modulo senza la mappa operator
//     è lo stesso catch-all; un guasto del database «Impostazioni non salvate: riprova.» con le impostazioni rilette.
//     Niente si rifiuta: si riporta (buste.SalvaOperativita, le regole della lettura della home).
//   - la sezione «Colori della barra» (slice 172, ADM-06), dopo «Logo e icone» come in ShopLive, ha il modulo
//     #appearance-form e la rotta POST /settings/shop/aspetto (l'evento save_appearance: appearance[navbar_bg],
//     appearance[navbar_text], appearance[navbar_logo_size]): riuscito, ritorno alla pagina (302, push_navigate) con
//     «Aspetto della barra aggiornato.», così la barra si ridisegna con i colori nuovi; un colore che non è #RRGGBB
//     «Colori non validi (formato #RRGGBB richiesto).» con i valori salvati (non quelli scritti); un guasto del
//     database «Aspetto non salvato: riprova.»; un modulo senza la mappa appearance è lo stesso catch-all.
//     L'anteprima (l'evento preview_appearance, che non salva niente) è uno script della pagina (app.js, scelta
//     tecnica 7 del piano T4.15): senza JavaScript non c'è anteprima, ma il salvataggio funziona.
//   - la sezione «Accessi all'installazione» (slice 173, ACC-12), l'ultima come in ShopLive, è già nello standalone un
//     modulo normale con il CSRF e la conferma (data-confirm) verso POST /settings/sessions/terminate-all, lo stesso
//     percorso (SessionController.terminate_all): riuscito, le sessioni di tutti gli account cadono, anche questa
//     (accounts.TerminaSessioni), i cookie della faccia interna si rifanno vuoti (la sessione con il solo messaggio, il
//     segreto CSRF nuovo, come clear_session e renew) e si va a /login con «Sessioni terminate. Ogni utente deve rifare
//     il login.»; rifiutato (chi chiede non è più titolare attivo con la stessa sessione) si torna alla pagina con
//     «Sessioni non terminate: riprova dopo un nuovo accesso.»; un guasto, anche della riga del registro, è un 500 come
//     l'eccezione dello standalone, e non cambia niente.
//
// Le regole del changeset e la scrittura sono in buste.SalvaProfilo, buste.SalvaOperativita e buste.SalvaStima. Il
// profilo non va mai nel registro, né i valori dell'operatività e della stima.

const (
	rottaPaginaNegozio      = "/settings/shop"
	rottaStimaNegozio       = "/settings/shop/stima"
	rottaOperativitaNegozio = "/settings/shop/operativita"
	rottaAspettoNegozio     = "/settings/shop/aspetto"
	rottaTerminaTutte       = "/settings/sessions/terminate-all"
	msgSessioniTerminate    = "Sessioni terminate. Ogni utente deve rifare il login."
	msgSessioniNonTerminate = "Sessioni non terminate: riprova dopo un nuovo accesso."
	msgAspettoSalvato       = "Aspetto della barra aggiornato."
	msgColoriNonValidi      = "Colori non validi (formato #RRGGBB richiesto)."
	msgAspettoNonSalvato    = "Aspetto non salvato: riprova."
	nomeAnteprimaAspetto    = "Nome negozio"                         // @profile.shop_name || "Nome negozio", senza profilo
	msgOperativitaSalvata   = "Impostazioni di operatività salvate." // D-164: «operativita» senza accento nello standalone
	msgStimaSalvata         = "Stima tempi salvata."
	msgStimaNonSalvata      = "Stima tempi non salvata: riprova."
	msgNegozioSalvato       = "Impostazioni salvate. I documenti emessi restano invariati."
	msgNegozioNonRiconosc   = "Richiesta non riconosciuta: nessuna impostazione salvata."
	msgNegozioNonSalvato    = "Impostazioni non salvate: riprova."
	introNegozio            = "I dati sono congelati in ogni documento al momento dell'emissione. Nome e sottotitolo sono la testata della ricevuta che il cliente porta a casa."
	campoNegozioTesto       = "text"
	campoNegozioEmail       = "email"
	campoNegozioAreaDiTest  = "textarea"
)

// campoNegozio è un campo del modulo, con l'etichetta e gli attributi di ShopLive.render/1.
type campoNegozio struct {
	Chiave, Etichetta, Tipo string
	Obbligatorio            bool
	SenzaCompletamento      bool // autocomplete="off"
	Valore                  string
	Errori                  []string
}

// chiaveGaranzia è il campo di più righe: ha il suo blocco nel modello (la casella col nome scritto per esteso).
const chiaveGaranzia = "warranty_terms"

// campiNegozio sono i campi nell'ordine e con le etichette del modulo dello standalone (le etichette sono
// quelle, salvo «Città» con l'accento, che nello standalone è «Citta»: D-97).
var campiNegozio = []campoNegozio{
	{Chiave: "shop_name", Etichetta: "Nome negozio", Tipo: campoNegozioTesto, Obbligatorio: true},
	{Chiave: "subtitle", Etichetta: "Sottotitolo", Tipo: campoNegozioTesto},
	{Chiave: "legal_name", Etichetta: "Ragione sociale", Tipo: campoNegozioTesto},
	{Chiave: "fiscal_id", Etichetta: "Identificativo fiscale", Tipo: campoNegozioTesto},
	{Chiave: "tax_code", Etichetta: "Codice fiscale (vuoto = uguale alla P.IVA)", Tipo: campoNegozioTesto, SenzaCompletamento: true},
	{Chiave: "address", Etichetta: "Indirizzo", Tipo: campoNegozioTesto},
	{Chiave: "postal_code", Etichetta: "CAP", Tipo: campoNegozioTesto},
	{Chiave: "city", Etichetta: "Città", Tipo: campoNegozioTesto},
	{Chiave: "province", Etichetta: "Provincia", Tipo: campoNegozioTesto},
	{Chiave: "phone", Etichetta: "Telefono", Tipo: campoNegozioTesto},
	{Chiave: "email", Etichetta: "Email", Tipo: campoNegozioEmail},
	{Chiave: "sales_email", Etichetta: "Email vendite", Tipo: campoNegozioEmail},
	{Chiave: "opening_hours", Etichetta: "Orari (nei messaggi al cliente)", Tipo: campoNegozioTesto},
	{Chiave: "instagram", Etichetta: "Instagram", Tipo: campoNegozioTesto},
	{Chiave: "facebook", Etichetta: "Facebook", Tipo: campoNegozioTesto},
	{Chiave: "website", Etichetta: "Blog o sito", Tipo: campoNegozioTesto},
	{Chiave: "warranty_terms", Etichetta: "Condizioni di garanzia", Tipo: campoNegozioAreaDiTest, Obbligatorio: true},
}

type datiNegozio struct {
	Intro       string
	Campi       []campoNegozio // tutti tranne la garanzia
	Garanzia    campoNegozio
	Operativita operativitaNegozio
	Stima       stimaNegozio
	Logo        logoNegozio
	Aspetto     aspettoNegozio
}

// aspettoNegozio è la sezione «Colori della barra»: le scelte salvate come le manda il modulo (form_values/1, con i
// predefiniti) e l'anteprima #navbar-mockup disegnata con quelle. Gli style sono fatti solo di valori controllati
// (buste.LeggiAspetto): mai testo libero.
type aspettoNegozio struct {
	Sfondo, Testo, Grandezza  string
	StileAnteprima, StileLogo template.CSS
	Logo                      string // l'indirizzo del logo con la versione, come l'anteprima di «Logo e icone»
	Nome                      string
}

// sezioneAspetto è la sezione dei colori con l'aspetto salvato a, il logo e il nome del negozio.
func sezioneAspetto(a buste.Aspetto, logo string, p buste.ProfiloNegozio) aspettoNegozio {
	v := a.ValoriModulo()
	s := aspettoNegozio{Sfondo: v.Sfondo, Testo: v.Testo, Grandezza: v.Grandezza, Logo: logo, Nome: nomeAnteprimaAspetto,
		StileAnteprima: template.CSS("background-color:" + v.Sfondo + ";color:" + v.Testo),
		StileLogo:      template.CSS("height:" + v.Grandezza + "px;width:" + v.Grandezza + "px")}
	if p.Presente {
		s.Nome = p.Nome
	}
	return s
}

// operativitaNegozio è la sezione «Operatività»: le impostazioni della home come si leggono (riparate, Operator.read/0),
// con le tre grandezze della galleria nell'ordine del modulo dello standalone.
type operativitaNegozio struct {
	Giorni             int
	Pronte, Consegnate bool
	Galleria           []opzioneGalleria
}

// opzioneGalleria è un'opzione della grandezza delle foto: {"Piccole", "S"}, {"Medie", "M"}, {"Grandi", "L"}.
type opzioneGalleria struct {
	Valore, Etichetta string
	Scelta            bool
}

// stimaNegozio è la sezione «Stima tempi»: le impostazioni salvate (quelle riparate che si leggono, non quelle scritte) e la
// riga «Oggi».
type stimaNegozio struct {
	Attiva   bool
	Min, Max int64
	// Oggi è «Pronta di solito in N-M giorni dal ritiro», o vuoto senza abbastanza buste pronte.
	Oggi                       string
	Minimo, Bottega, Artigiano int64
	Supplemento                buste.Stima
	Fonte                      string // «misurato sui dati» o «dalle impostazioni» (supplement_source/1)
}

// mostraNegozio disegna la pagina con i valori dati (nil: quelli salvati) e gli errori per campo.
func (f *facciaWeb) mostraNegozio(w http.ResponseWriter, r *http.Request, errore string, valori map[string]string, errori map[string][]string) {
	if valori == nil {
		var err error
		if valori, err = f.buste.ProfiloPerModulo(r.Context()); err != nil {
			f.registro.Error("profilo del negozio non letto", "errore", err.Error())
			Errore(w, r)
			return
		}
	}
	imp, err := f.buste.LeggiImpostazioniHome(r.Context())
	if err != nil {
		f.registro.Error("impostazioni di operatività non lette", "errore", err.Error())
		Errore(w, r)
		return
	}
	p, err := f.buste.PaginaStima(r.Context())
	if err != nil {
		f.registro.Error("stima dei tempi non letta", "errore", err.Error())
		Errore(w, r)
		return
	}
	logo, err := f.sezioneLogo(r)
	if err != nil {
		f.registro.Error("logo del negozio non letto", "errore", err.Error())
		Errore(w, r)
		return
	}
	aspetto, err := f.buste.LeggiAspetto(r.Context())
	if err != nil {
		f.registro.Error("colori della barra non letti", "errore", err.Error())
		Errore(w, r)
		return
	}
	profilo, err := f.buste.LeggiProfiloNegozio(r.Context())
	if err != nil {
		f.registro.Error("profilo del negozio non letto", "errore", err.Error())
		Errore(w, r)
		return
	}
	d := datiNegozio{Intro: introNegozio, Logo: logo, Aspetto: sezioneAspetto(aspetto, logo.Anteprima, profilo), Stima: stimaNegozio{Attiva: p.Attiva, Min: p.Min, Max: p.Max, Minimo: p.Minimo,
		Bottega: p.Bottega, Artigiano: p.Artigiano, Supplemento: p.Supplemento, Fonte: "dalle impostazioni"}}
	if p.Oggi != nil {
		d.Stima.Oggi = p.Oggi.Frase()
	}
	d.Operativita = operativitaNegozio{Giorni: imp.GiorniScadenza, Pronte: imp.MostraPronte, Consegnate: imp.MostraConsegnate}
	for _, o := range [][2]string{{"S", "Piccole"}, {"M", "Medie"}, {"L", "Grandi"}} {
		d.Operativita.Galleria = append(d.Operativita.Galleria, opzioneGalleria{Valore: o[0], Etichetta: o[1], Scelta: o[0] == imp.GalleriaDim})
	}
	if p.Misurato {
		d.Stima.Fonte = "misurato sui dati"
	}
	for _, c := range campiNegozio {
		c.Valore, c.Errori = valori[c.Chiave], errori[c.Chiave]
		if c.Chiave == chiaveGaranzia {
			d.Garanzia = c
		} else {
			d.Campi = append(d.Campi, c)
		}
	}
	f.mostraCon(w, r, "negozio", http.StatusOK, errore, d)
}

// paginaNegozio è GET /settings/shop (mount di ShopLive).
func (f *facciaWeb) paginaNegozio(w http.ResponseWriter, r *http.Request) {
	f.mostraNegozio(w, r, "", nil, nil)
}

// reCampoNegozio e reCampoStima sono un nome del modulo: shop_profile[<campo>] o estimate[<campo>] con, dopo, niente
// (un testo) o altre parentesi (una lista o una mappa).
var (
	reCampoNegozio     = regexp.MustCompile(`^shop_profile\[([^\[\]]+)\](.*)$`)
	reCampoStima       = regexp.MustCompile(`^estimate\[([^\[\]]+)\](.*)$`)
	reCampoOperativita = regexp.MustCompile(`^operator\[([^\[\]]+)\](.*)$`)
	reCampoAspetto     = regexp.MustCompile(`^appearance\[([^\[\]]+)\](.*)$`)
)

// moduloDelNegozio legge shop_profile[<campo>] (l'ultimo valore, come Plug). Il secondo valore dice se il modulo è
// la mappa shop_profile (%{"shop_profile" => attrs}): almeno un campo shop_profile[…], e nessun «shop_profile» o
// «shop_profile[]», che Plug farebbe testo o lista. Un campo del profilo scritto come lista o mappa arriva nil (non
// è un testo).
func moduloDelNegozio(r *http.Request) (buste.ModuloProfilo, bool) {
	campi, mappa := moduloAMappa(r, "shop_profile", reCampoNegozio)
	m := buste.ModuloProfilo(campi)
	if v := m[chiaveGaranzia]; v != nil {
		a := aCapoUnix(*v) // la casella è di LiveView nello standalone: «\n» (decisione 069c)
		m[chiaveGaranzia] = &a
	}
	return m, mappa
}

// moduloDellaStima legge estimate[<campo>] come moduloDelNegozio legge shop_profile[<campo>]: la mappa estimate di
// %{"estimate" => attrs} dell'evento save_estimate.
func moduloDellaStima(r *http.Request) (buste.ModuloStima, bool) {
	campi, mappa := moduloAMappa(r, "estimate", reCampoStima)
	return buste.ModuloStima(campi), mappa
}

// moduloAMappa legge i campi <mappa>[<campo>] del modulo (l'ultimo valore, come Plug) e dice se il modulo è la mappa
// <mappa>: almeno un campo <mappa>[…], e nessun «<mappa>» o «<mappa>[]», che Plug farebbe testo o lista. Un campo scritto
// come lista o mappa arriva nil (non è un testo), qualunque sia l'ordine delle chiavi.
func moduloAMappa(r *http.Request, mappa string, re *regexp.Regexp) (map[string]*string, bool) {
	m := map[string]*string{}
	trovata := false
	var testi []string // le chiavi con un testo, applicate dopo il giro: una forma lista o mappa dello stesso campo vince sempre
	for k := range r.PostForm {
		if k == mappa || k == mappa+"[]" {
			return nil, false
		}
		sotto := re.FindStringSubmatch(k)
		if sotto == nil {
			continue
		}
		trovata = true
		if sotto[2] != "" {
			m[sotto[1]] = nil
		} else {
			testi = append(testi, k)
		}
	}
	for _, k := range testi {
		campo := re.FindStringSubmatch(k)[1]
		if _, nonTesto := m[campo]; nonTesto {
			continue
		}
		v, _ := ultimo(r, k)
		m[campo] = &v
	}
	return m, trovata
}

// salvaNegozio è l'evento save.
func (f *facciaWeb) salvaNegozio(w http.ResponseWriter, r *http.Request) {
	m, mappa := moduloDelNegozio(r)
	if !mappa {
		f.mostraNegozio(w, r, msgNegozioNonRiconosc, nil, nil)
		return
	}
	err := f.buste.SalvaProfilo(r.Context(), m, contestoDi(r))
	var rifiuto *buste.ProfiloRifiutato
	switch {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgNegozioSalvato, true
		f.vaiA(w, r, rottaPaginaNegozio)
	case errors.As(err, &rifiuto):
		f.mostraNegozio(w, r, "", rifiuto.Valori, rifiuto.Errori)
	default:
		// Un guasto del database: i valori scritti nel modulo, mai il testo nel registro.
		f.registro.Error("profilo del negozio non salvato", "errore", err.Error())
		scritti := map[string]string{}
		for k, v := range m {
			if v != nil {
				scritti[k] = *v
			}
		}
		f.mostraNegozio(w, r, msgNegozioNonSalvato, scritti, nil)
	}
}

// salvaStima è l'evento save_estimate: i giorni non si rifiutano, si riportano; riuscito, ritorno alla pagina (push_navigate)
// con il messaggio. Un guasto del database ridisegna la pagina con le impostazioni lette di nuovo.
func (f *facciaWeb) salvaStima(w http.ResponseWriter, r *http.Request) {
	m, mappa := moduloDellaStima(r)
	if !mappa {
		f.mostraNegozio(w, r, msgNegozioNonRiconosc, nil, nil)
		return
	}
	if err := f.buste.SalvaStima(r.Context(), m, contestoDi(r)); err != nil {
		// Mai i valori scritti nel registro.
		f.registro.Error("stima dei tempi non salvata", "errore", err.Error())
		f.mostraNegozio(w, r, msgStimaNonSalvata, nil, nil)
		return
	}
	st := statoDi(r)
	st.dati.Info, st.cambiata = msgStimaSalvata, true
	f.vaiA(w, r, rottaPaginaNegozio)
}

// salvaOperativita è l'evento save_operator: niente si rifiuta, si riporta; riuscito, ritorno alla pagina (push_navigate)
// con il messaggio. Un guasto del database ridisegna la pagina con le impostazioni rilette (assign_operator(Operator.read())).
func (f *facciaWeb) salvaOperativita(w http.ResponseWriter, r *http.Request) {
	campi, mappa := moduloAMappa(r, "operator", reCampoOperativita)
	if !mappa {
		f.mostraNegozio(w, r, msgNegozioNonRiconosc, nil, nil)
		return
	}
	if err := f.buste.SalvaOperativita(r.Context(), buste.ModuloOperativita(campi), contestoDi(r)); err != nil {
		// Mai i valori scritti nel registro.
		f.registro.Error("impostazioni di operatività non salvate", "errore", err.Error())
		f.mostraNegozio(w, r, msgNegozioNonSalvato, nil, nil)
		return
	}
	st := statoDi(r)
	st.dati.Info, st.cambiata = msgOperativitaSalvata, true
	f.vaiA(w, r, rottaPaginaNegozio)
}

// salvaAspetto è l'evento save_appearance: i due colori #RRGGBB o niente; riuscito, ritorno alla pagina (push_navigate)
// con il messaggio. Un rifiuto o un guasto ridisegnano la pagina con i colori salvati (assign_appearance(Appearance.read())).
func (f *facciaWeb) salvaAspetto(w http.ResponseWriter, r *http.Request) {
	campi, mappa := moduloAMappa(r, "appearance", reCampoAspetto)
	if !mappa {
		f.mostraNegozio(w, r, msgNegozioNonRiconosc, nil, nil)
		return
	}
	_, err := f.buste.SalvaAspetto(r.Context(), buste.ModuloAspetto(campi), contestoDi(r))
	switch {
	case errors.Is(err, buste.ErrColoriNonValidi):
		f.mostraNegozio(w, r, msgColoriNonValidi, nil, nil)
	case err != nil:
		// Mai i valori scritti nel registro.
		f.registro.Error("colori della barra non salvati", "errore", err.Error())
		f.mostraNegozio(w, r, msgAspettoNonSalvato, nil, nil)
	default:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgAspettoSalvato, true
		f.vaiA(w, r, rottaPaginaNegozio)
	}
}

// registraNegozio registra le rotte della pagina (solo il titolare).
func (f *facciaWeb) registraNegozio(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET /settings/shop", soloTitolare, f.paginaNegozio)
	f.rottaConGuscio(mux, "POST /settings/shop", soloTitolare, f.salvaNegozio) // ridisegna dopo un rifiuto
	f.rottaConGuscio(mux, "POST "+rottaOperativitaNegozio, soloTitolare, f.salvaOperativita)
	f.rottaConGuscio(mux, "POST "+rottaStimaNegozio, soloTitolare, f.salvaStima)
	f.rottaConGuscio(mux, "POST "+rottaAspettoNegozio, soloTitolare, f.salvaAspetto)
	f.rottaConFile(mux, "POST "+rottaLogo, soloTitolare, limiteLogo+margineTesteLogo, f.caricaLogo) // slice 171, logo.go
	f.rotta(mux, "POST "+rottaTerminaTutte, soloTitolare, f.terminaTutte)                           // slice 173
}

// terminaTutte è SessionController.terminate_all: tutte le sessioni dell'installazione cadono, anche questa. Riuscito,
// la sessione di questo browser si rifà con il solo messaggio e il segreto CSRF si rinnova (clear_session e renew: le
// pagine aperte prima non mandano più niente), poi /login. Non c'è un messaggio ai browser aperti (il broadcast
// «disconnect» dello standalone): senza LiveView ogni richiesta dopo ricontrolla la sessione (ACC-04).
func (f *facciaWeb) terminaTutte(w http.ResponseWriter, r *http.Request) {
	st := statoDi(r)
	_, err := f.utenti.TerminaSessioni(r.Context(), *st.utente, contestoDi(r))
	switch {
	case err == nil:
		st.dati, st.cambiata = datiSessione{Info: msgSessioniTerminate}, true
		f.csrf.Rinnova(w)
		f.vaiA(w, r, "/login")
	case errors.Is(err, accounts.ErrSessioniNonTerminate):
		f.vaiAConErrore(w, r, rottaPaginaNegozio, msgSessioniNonTerminate)
	default:
		f.registro.Error("sessioni non terminate", "errore", err.Error())
		Errore(w, r)
	}
}
