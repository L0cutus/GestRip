package web

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/buste"
)

// Il modo demo (slice 268, D-263): il negozio finto aperto a chiunque, con un solo dipendente comune. Lo accende serve
// (Dipendenze.Demo) solo con la riga «demo = si» e il segno del negozio finto nel database. Qui, nelle due facce:
//   - la fascia testoFasciaDemo su ogni pagina (guscioPer) e una /privacy apposta; i testi sono in demo_testi.go;
//   - le scritture: passano solo quelle di scrittureInDemo, le letture solo se elencate; ogni altra rotta è il 403 di rifiutaInDemo, per chiunque;
//   - WhatsApp sempre senza numero (indirizzoWaMe, senzaNumero) e nessun link tel: (attributoTel, scheda.go), anche con
//     un numero scritto da un visitatore;
//   - il freno degli accessi non chiude fuori il dipendente comune (passaIlFreno), e le password verificate insieme hanno un tetto.
//
// Provider, lavori, backup, aggiornamenti, stampanti e assistente li toglie serve (cmd/gestrip). Con Demo falso niente di
// questo file cambia una risposta.

// scrittureInDemo classifica ogni rotta POST delle due facce: true passa, false è chiusa. Una rotta che non c'è è chiusa
// lo stesso, e TestDemoOgniRottaClassificata cade finché qualcuno non la scrive qui. Le azioni del solo titolare sono
// tutte chiuse (nella demo quell'account non si usa), come tutte le /settings, comprese le anagrafiche del personale.
var scrittureInDemo = map[string]bool{
	// L'accesso.
	"POST /login":              true,
	"POST /logout":             true,
	"POST /reset-request":      false,
	"POST /reset/{token}":      false,
	"POST /invito/{token}":     false,
	"POST /configura/{codice}": false,

	// La lista e le buste.
	"POST /cerca-qr":                            true,
	"POST /nuova":                               true,
	"POST /nuova/estrai":                        false, // AI
	"POST /nuova/trascrivi":                     false, // clip audio
	"POST /repairs/{id}/qr-avanza":              true,
	"POST /repairs/{id}/qr-preventivo":          true,
	"POST /repairs/{id}/rapido":                 true,
	"POST /repairs/{id}/stato-lista":            true,
	"POST /repairs/{id}/pin":                    true,
	"POST /repairs/{id}/modifica":               true,
	"POST /repairs/{id}/togli-data":             true,
	"POST /repairs/{id}/stato":                  true,
	"POST /repairs/{id}/riapri":                 true,
	"POST /repairs/{id}/attesa":                 true,
	"POST /repairs/{id}/rientro":                true,
	"POST /repairs/{id}/preventivo/revoca":      true,
	"POST /repairs/{id}/risposta":               true,
	"POST /repairs/{id}/avviso":                 true, // WhatsApp senza numero
	"POST /repairs/{id}/azzera-avviso":          true,
	"POST /repairs/{id}/togli-invio":            true,
	"POST /repairs/{id}/cestino":                true,
	"POST /repairs/{id}/notifica-telegram":      false,
	"POST /repairs/{id}/foto":                   false,
	"POST /repairs/{id}/photos":                 false,
	"POST /repairs/{id}/foto/{foto}/visibilita": false,
	"POST /repairs/{id}/foto/{foto}/elimina":    false,
	"POST /repairs/{id}/firma":                  false,
	"POST /repairs/{id}/firma/reset":            false,
	"POST /repairs/{id}/stampa-etichetta":       false,
	"POST /repairs/{id}/revoca-link":            false,
	"POST /repairs/{id}/nuovo-link":             false,
	"POST /repairs/{id}/revoca-link-artigiano":  false,
	"POST /repairs/{id}/escludi-raccolta":       false,
	"POST /labels/azzera":                       false,
	"POST /labels/stampa":                       false,

	// Le consegne agli artigiani e i solleciti.
	"POST /handovers":                          true,
	"POST /handovers/{id}/aggiungi":            true,
	"POST /handovers/{id}/buste/{busta}/togli": true,
	"POST /handovers/{id}/conferma":            true,
	"POST /handovers/{id}/scansione":           true,
	"POST /handovers/{id}/riprendi":            true,
	"POST /handovers/{id}/svuota":              true,
	"POST /handovers/{id}/stampa-conferma":     false,
	"POST /handovers/history/{id}/delete":      false,
	"POST /handovers/history/{id}/detach":      false,
	"POST /handovers/reminders":                true,

	// Gli avvisi alle oreficerie.
	"POST /ready-lots":                             true,
	"POST /ready-lots/{id}/aggiungi":               true,
	"POST /ready-lots/{id}/qr":                     true,
	"POST /ready-lots/{id}/buste/{busta}/aggiungi": true,
	"POST /ready-lots/{id}/buste/{busta}/togli":    true,
	"POST /ready-lots/{id}/scansione":              true,
	"POST /ready-lots/{id}/invia":                  true,
	"POST /ready-lots/{id}/spegni-link":            false,
	"POST /ready-lots/history/{id}/prepara":        true,
	"POST /ready-lots/history/{id}/reinvia":        true,
	"POST /ready-lots/history/{id}/spegni-link":    false,

	// Le vendite.
	"POST /sales/nuova":                         true,
	"POST /sales/{id}/modifica":                 true,
	"POST /sales/{id}/emetti":                   true,
	"POST /sales/{id}/chiudi":                   true,
	"POST /sales/{id}/document.pdf":             true,
	"POST /sales/{id}/foto":                     false,
	"POST /sales/{id}/foto/{posizione}/rimuovi": false,
	"POST /sales/{id}/correggi":                 false,
	"POST /sales/{id}/cestino":                  false,
	"POST /sales/{id}/elimina":                  false,
	"POST /sales/{id}/riapri":                   false,
	"POST /sales/{id}/revoca":                   false,

	// Il cestino: il ripristino di una busta. Quello delle vendite e l'eliminazione definitiva sono del titolare.
	"POST /cestino/repair/{id}/ripristina": true,
	"POST /cestino/repair/{id}/elimina":    false,
	"POST /cestino/sale/{id}/ripristina":   false,
	"POST /cestino/sale/{id}/elimina":      false,

	// Il registro di emergenza: un evento aperto lo chiude solo il titolare, quindi il primo visitatore che lo apre
	// lascerebbe il banner a tutti.
	"POST /emergenza/apri":        false,
	"POST /emergenza/{id}/chiudi": false,
	"POST /emergenza/{id}/righe":  false,
	"POST /emergenza/{id}/qr":     false,
	"POST /emergenza/{id}/scegli": false,

	// Le impostazioni.
	"POST /settings/shop":                                          false,
	"POST /settings/logo":                                          false,
	"POST /settings/sessions/terminate-all":                        false,
	"POST /settings/templates":                                     false,
	"POST /settings/templates/ripristina":                          false,
	"POST /settings/utenti/{id}/disattiva":                         false,
	"POST /settings/utenti/{id}/ruolo":                             false,
	"POST /settings/utenti/invita":                                 false,
	"POST /settings/utenti/{id}/nuovo-link":                        false,
	"POST /settings/stampanti":                                     false,
	"POST /settings/cestino":                                       false,
	"POST /settings/retention-foto":                                false,
	"POST /settings/shop/aspetto":                                  false,
	"POST /settings/shop/operativita":                              false,
	"POST /settings/shop/stima":                                    false,
	"POST /settings/anagrafiche/artigiani":                         false,
	"POST /settings/anagrafiche/artigiani/{id}":                    false,
	"POST /settings/anagrafiche/artigiani/{id}/elimina":            false,
	"POST /settings/anagrafiche/oreficerie":                        false,
	"POST /settings/anagrafiche/oreficerie/{id}":                   false,
	"POST /settings/providers/smtp":                                false,
	"POST /settings/providers/prova":                               false,
	"POST /settings/providers/accensione":                          false,
	"POST /settings/providers/sospese/{id}/scarta":                 false,
	"POST /settings/providers/sospese/{id}/manda":                  false,
	"POST /settings/providers/telegram":                            false,
	"POST /settings/providers/prova-telegram":                      false,
	"POST /settings/providers/accensione-telegram":                 false,
	"POST /settings/providers/notifiche-clienti":                   false,
	"POST /settings/assistente/estrazione":                         false,
	"POST /settings/assistente/trascrizione":                       false,
	"POST /settings/assistente/prova":                              false,
	"POST /settings/assistente/conferma":                           false,
	"POST /settings/assistente/raccolta/accendi":                   false,
	"POST /settings/assistente/raccolta/spegni":                    false,
	"POST /settings/assistente/raccolta/escludi":                   false,
	"POST /settings/assistente/raccolta/escludi-cliente":           false,
	"POST /settings/assistente/raccolta/lotto":                     false,
	"POST /settings/promemoria":                                    false,
	"POST /settings/promemoria/esegui":                             false,
	"POST /settings/backup/esegui":                                 false,
	"POST /settings/backup/ora":                                    false,
	"POST /settings/backup/chiave-sftp":                            false,
	"POST /settings/backup/remoto":                                 false,
	"POST /settings/backup/remoto/impronta":                        false,
	"POST /settings/backup/remoto/prova":                           false,
	"POST /settings/backup/remoto/togli":                           false,
	"POST /settings/backup/ripristino":                             false,
	"POST /settings/aggiornamenti/stanotte":                        false,
	"POST /settings/aggiornamenti/stanotte/annulla":                false,
	"POST /settings/aggiornamenti/torna-indietro/stanotte":         false,
	"POST /settings/aggiornamenti/torna-indietro/stanotte/annulla": false,

	// La faccia pubblica: la risposta al preventivo e i messaggi dal link della busta. I link storici /stato del
	// vecchio programma il negozio finto non li ha; email e Telegram nella demo non partono.
	"POST /r/{token}/preventivo/approva":         true,
	"POST /r/{token}/preventivo/rifiuta":         true,
	"POST /r/{token}/messaggio":                  true,
	"POST /r/{token}/email-optin":                false,
	"POST /r/{token}/email-optout":               false,
	"POST /r/{token}/telegram-optin":             false,
	"POST /r/{token}/telegram-optout":            false,
	"POST /stato/{busta}/{anno}/messaggio":       false,
	"POST /stato/{busta}/{anno}/email-optin":     false,
	"POST /stato/{busta}/{anno}/email-optout":    false,
	"POST /stato/{busta}/{anno}/telegram-optin":  false,
	"POST /stato/{busta}/{anno}/telegram-optout": false,
	"POST /stato/email-conferma":                 false,
	"POST /stato/email-disattiva":                false,
	"POST /stato/email-ripiego":                  false,
}

// lettureConEffetti classifica i GET che scrivono nel database o fanno partire qualcosa: true passa, false è chiuso.
var lettureConEffetti = map[string]bool{
	"GET /labels.pdf":          false, // consuma i numeri: l'ultimo numero stampato va avanti per tutti (D-22)
	"GET /r/{token}/telegram":  false, // crea un gettone e rimanda al bot su t.me
	"GET /settings/assistente": false, // l'assistente è spento: la pagina non avrebbe niente da mostrare
	"GET /repairs/{id}":        true,  // i segni «letto» dei messaggi e della risposta al preventivo, più la visita

	// Aggiungono solo la riga della visita nel registro delle azioni (le foto anche la miniatura su disco).
	"GET /{$}":                                     true,
	"GET /audit":                                   true,
	"GET /repairs/report.pdf":                      true,
	"GET /repairs/{id}/anteprima-cliente":          true,
	"GET /repairs/{id}/firma.png":                  true,
	"GET /repairs/{id}/label.pdf":                  true,
	"GET /repairs/{id}/photos/{foto}":              true,
	"GET /repairs/{id}/receipt.pdf":                true,
	"GET /repairs/{id}/scheda.pdf":                 true,
	"GET /handovers/history":                       true,
	"GET /handovers/{storico}/{id}":                true,
	"GET /handovers/reminders":                     true,
	"GET /handovers/{id}/labels.pdf":               true,
	"GET /sales/{id}/photos/{posizione}":           true,
	"GET /r/{token}":                               true,
	"GET /r/{token}/foto/{foto}":                   true,
	"GET /stato/{busta}/{anno}":                    true,
	"GET /foto/{slug}/{file}":                      true,
	"GET /thumb/{slug}/{file}":                     true,
	"GET /artigiano/{id}":                          true,
	"GET /artigiano/{id}/foto/{foto}":              true,
	"GET /artigiano/{busta}/{anno}":                true,
	"GET /artigiano/{busta}/{anno}/foto/{file}":    true,
	"GET /lotto/{token}":                           true,
	"GET /lotto/{token}/buste/{busta}/foto/{foto}": true,
	"GET /w/{token}":                               true,
	"GET /w/{token}/current":                       true,
	"GET /w/{token}/photos/{posizione}":            true,
	"GET /w/{token}/current/photos/{posizione}":    true,
	"GET /g/{id}":                                  true,
	"GET /g/{id}/foto/{nome}":                      true,
}

// lettureSenzaEffetti sono i GET che nella demo passano perché non scrivono e non fanno partire niente. Un GET nuovo va
// scritto qui o in lettureConEffetti: finché non c'è, nella demo è chiuso e TestDemoOgniRottaClassificata cade.
var lettureSenzaEffetti = map[string]bool{
	// Salute, statici, marchio e PWA.
	"GET /healthz": true, "GET /assets/{nome}": true, "GET /branding/logo.jpg": true, "GET /branding/icon-192.png": true,
	"GET /branding/icon-512.png": true, "GET /manifest.webmanifest": true, "GET /sw.js": true,
	// L'accesso e le pagine dei link a uso unico (il loro POST è chiuso).
	"GET /login": true, "GET /reset-request": true, "GET /reset/{token}": true, "GET /invito/{token}": true, "GET /configura/{codice}": true,
	// Le pagine del personale.
	"GET /cerca": true, "GET /nuova": true, "GET /repairs/{id}/avviso": true, "GET /repairs/{id}/firma": true, "GET /cestino": true,
	"GET /labels": true, "GET /labels/stampa": true, "GET /handovers": true, "GET /handovers/{id}": true,
	"GET /ready-lots": true, "GET /ready-lots/{id}": true, "GET /ready-lots/history": true, "GET /ready-lots/history/{id}": true,
	"GET /sales": true, "GET /sales/filtra": true, "GET /sales/nuova": true, "GET /sales/{id}": true,
	"GET /emergenza": true, "GET /emergenza/{id}": true, "GET /emergenza/{evento}/cumulativo.pdf": true,
	"GET /emergenza/{evento}/export.csv": true, "GET /emergenza/{evento}/pacchetto.pdf": true, "GET /emergenza/{evento}/riga/{id}/ricevuta.pdf": true,
	// Le impostazioni si guardano; i loro POST sono tutti chiusi.
	"GET /settings": true, "GET /settings/aggiornamenti": true, "GET /settings/aggiornamenti/torna-indietro": true, "GET /settings/anagrafiche": true,
	"GET /settings/backup": true, "GET /settings/backup/ripristino": true, "GET /settings/cestino": true,
	"GET /settings/promemoria": true, "GET /settings/providers": true, "GET /settings/retention-foto": true, "GET /settings/shop": true,
	"GET /settings/stampanti": true, "GET /settings/templates": true, "GET /settings/utenti": true,
	// La faccia pubblica.
	"GET /r/{token}/poll": true, "GET /stato/{busta}/{anno}/poll": true, "GET /stato/email-conferma": true, "GET /stato/email-disattiva": true,
	"GET /privacy": true, "GET /m/{codice}": true, "GET /m/{codice}/{resto...}": true, "GET /m/{codice}/sw.js": true,
}

// chiusaInDemo dice se nel modo demo la rotta risponde con rifiutaInDemo. Passa solo una rotta scritta come permessa in
// uno dei tre elenchi: un'altra, di qualunque metodo o senza metodo, è chiusa. HEAD segue il suo GET.
func chiusaInDemo(pattern string) bool {
	return !scrittureInDemo[pattern] && !lettureConEffetti[pattern] && !lettureSenzaEffetti[pattern]
}

// primaIlRifiutoDemo mette il 403 della demo davanti al limite della faccia pubblica: una rotta chiusa risponde lo stesso
// anche a un indirizzo bloccato, e non conta fra i suoi tentativi (non guarda nessun token).
func primaIlRifiutoDemo(mux *http.ServeMux, limite filtro) filtro {
	return func(w http.ResponseWriter, r *http.Request, avanti http.HandlerFunc) {
		if _, pattern := mux.Handler(r); pattern != "" && chiusaInDemo(pattern) {
			avanti(w, r)
			return
		}
		limite(w, r, avanti)
	}
}

// rifiutaInDemo è il 403 di una funzione chiusa: una pagina con la fascia e la frase, o il JSON degli errori a chi lo
// chiede. Non legge il corpo (registra lo mette al posto di tutta la catena), la sessione né il database.
func (f *facciaWeb) rifiutaInDemo(w http.ResponseWriter, r *http.Request) {
	Pagina(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		if formatoErrore(r) == "json" {
			h.Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write(jsonComeJason(map[string]any{"errors": map[string]string{"detail": msgSpentoInDemo}}))
			return
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_ = pagine.ExecuteTemplate(w, "demo_chiusa", datiPagina{ // un errore qui è un client andato via
			Guscio: guscio{ColoreBarra: inchiostro, Demo: f.fasciaDemo()}, Dati: datiDemoChiusa{Frase: msgSpentoInDemo, Lista: f.interna}})
	})).ServeHTTP(w, r)
}

// datiDemoChiusa è quello che demo_chiusa riceve; Lista mette il link alla lista (sulla faccia pubblica non c'è).
type datiDemoChiusa struct {
	Frase string
	Lista bool
}

// datiPrivacyDemo è quello che privacy_demo riceve.
type datiPrivacyDemo struct{ Paragrafi []string }

func (datiPrivacyDemo) titoloPagina() string { return "Privacy del negozio di prova" }

// fasciaDemo è il testo della fascia, "" fuori dal modo demo.
func (f *facciaWeb) fasciaDemo() string {
	if !f.demo {
		return ""
	}
	return testoFasciaDemo(f.demoRicambio)
}

// indirizzoWaMe è buste.IndirizzoWaMe per le pagine: nel modo demo il numero non si usa mai e wa.me chiede il contatto.
// Le pagine passano da qui (o da senzaNumero), mai da buste.IndirizzoWaMe (TestDemoWaMeSoloDaQui).
func (f *facciaWeb) indirizzoWaMe(numero, testo string) string {
	return f.senzaNumero(buste.IndirizzoWaMe(numero, testo))
}

// senzaNumero toglie, solo nel modo demo, il numero da un indirizzo wa.me già composto dalle buste.
func (f *facciaWeb) senzaNumero(indirizzo string) string {
	if !f.demo {
		return indirizzo
	}
	_, query, _ := strings.Cut(indirizzo, "?") // numero e testo sono codificati: il primo «?» è quello della query
	return "https://wa.me/?" + query
}

// Le password che si verificano insieme nel modo demo: una verifica costa CPU, e gli indirizzi possono essere tanti. Due
// posti sotto il freno e due oltre, a parte, così chi sta oltre il freno non toglie il posto agli altri: quattro in tutto.
const (
	postiSottoIlFreno = 2
	postiOltreIlFreno = 2
	// inAttesaDiVerifica sono le richieste che aspettano un posto, per ciascuna delle due code: quella dopo è subito un 429.
	inAttesaDiVerifica = 10
	// attesaDiVerifica è quanto una richiesta aspetta un posto, prima del 429.
	attesaDiVerifica = 5 * time.Second
)

// codaVerifiche conta le verifiche di password in corso (posti) e le richieste dentro, in corso o in attesa.
type codaVerifiche struct {
	posti  chan struct{}
	dentro atomic.Int64
}

func nuovaCodaVerifiche(posti int) *codaVerifiche {
	return &codaVerifiche{posti: make(chan struct{}, posti)}
}

// prendi dà un posto, da rendere con libera; falso se la coda è piena o il posto non arriva in tempo.
func (c *codaVerifiche) prendi(ctx context.Context) (libera func(), ok bool) {
	if c.dentro.Add(1) > int64(cap(c.posti)+inAttesaDiVerifica) {
		c.dentro.Add(-1)
		return nil, false
	}
	ctx, fine := context.WithTimeout(ctx, attesaDiVerifica)
	defer fine()
	select {
	case c.posti <- struct{}{}:
		libera = func() { <-c.posti; c.dentro.Add(-1) }
		if ctx.Err() != nil { // con tutti e due pronti select sceglie a caso: un annullato non tiene il posto
			libera()
			return nil, false
		}
		return libera, true
	case <-ctx.Done():
		c.dentro.Add(-1)
		return nil, false
	}
}

// autentica verifica la password sotto il freno. Nel modo demo prende prima un posto di verifica: posto è falso se non
// c'è, e la password non si guarda. Fuori dalla demo è solo Autentica.
func (f *facciaWeb) autentica(ctx context.Context, email, password string) (u accounts.Utente, ok, posto bool, err error) {
	if f.demo {
		libera, preso := f.sottoIlFreno.prendi(ctx)
		if !preso {
			return accounts.Utente{}, false, false, nil
		}
		defer libera()
	}
	u, ok, err = f.utenti.Autentica(ctx, email, password)
	return u, ok, true, err
}

// passaIlFreno decide, solo nel modo demo, un accesso che il freno ha fermato. Tutti usano lo stesso account e, dietro lo
// stesso indirizzo, lo stesso conto degli errori: cinque password sbagliate di uno chiuderebbero fuori gli altri per un
// quarto d'ora. Qui la password giusta di un dipendente passa anche a freno chiuso. Il freno resta: per il titolare vale
// come sempre (il suo accesso è il 429 anche con la password giusta, così non dice se era giusta), chi sbaglia riceve il
// 429, e le verifiche insieme e in attesa hanno un tetto.
func (f *facciaWeb) passaIlFreno(ctx context.Context, email, password string) (accounts.Utente, bool) {
	if !f.demo {
		return accounts.Utente{}, false
	}
	libera, preso := f.oltreIlFreno.prendi(ctx)
	if !preso {
		return accounts.Utente{}, false
	}
	defer libera()
	u, ok, err := f.utenti.Autentica(ctx, email, password)
	if err != nil || !ok || u.Ruolo != accounts.Dipendente {
		return accounts.Utente{}, false
	}
	return u, true
}
