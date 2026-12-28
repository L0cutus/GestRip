package web

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"html/template"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clientip"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// Accesso, uscita e controllo della sessione (ACC-01…04), sulla faccia interna (D-28).

// Utenti è quello che le facce chiedono agli account (internal/accounts).
type Utenti interface {
	Autentica(ctx context.Context, email, password string) (accounts.Utente, bool, error)
	DiSessione(ctx context.Context, id, versione int64, sessione string) (accounts.Utente, bool, error)
	ApriSessione(ctx context.Context, id int64, sessione string, scade time.Time) error // D-192, slice 199
	ChiudiSessione(ctx context.Context, sessione string) error                          // «Esci», D-192
	RegistraAccesso(ctx context.Context, id int64) error
	ElencoUtenti(ctx context.Context) ([]accounts.VoceUtente, error)
	Disattiva(ctx context.Context, id int64, c audit.Contesto) error
	CambiaRuolo(ctx context.Context, id int64, ruolo string, c audit.Contesto) error
	TerminaSessioni(ctx context.Context, chi accounts.Utente, c audit.Contesto) (int64, error) // ACC-12, slice 173
}

// Registro scrive una riga d'audit fuori da una transazione (internal/audit).
type Registro interface {
	Registra(ctx context.Context, c audit.Contesto, azione, risorsa string, id any, esito string, dati map[string]any) error
}

//go:embed pagine/*.html
var filePagine embed.FS

var pagine = template.Must(template.New("").Funcs(template.FuncMap{"asset": percorsoAsset, "conModuli": conModuli, "rigaConv": rigaConv, "iconaConv": iconaConv,
	"latiConversazione": func() []string { return latiConversazione }, "indirizzoLogoNegozio": func() string { return indirizzoLogo }}).ParseFS(filePagine, "pagine/*.html"))

const (
	msgCredenziali = "Email o password non validi."
	msgAccedi      = "Devi accedere per continuare."
)

// datiPagina è quello che le pagine ricevono.
type datiPagina struct {
	Token  string
	Errore string
	Info   string
	Dati   any    // quello che serve alla pagina
	Guscio guscio // testa, menu e coda secondo la superficie della rotta (guscio.go)
	// Telegram è il popup della notifica Telegram dopo un cambio di stato (telegram_avvisi.go), nil senza.
	Telegram *datiPopupTelegram
}

// conTitolo è una pagina interna il cui titolo dipende dai dati (titoloDelModello è per i titoli
// fissi).
type conTitolo interface{ titoloPagina() string }

// conBottega è una pagina con l'intestazione della bottega (shop_header/1): il nome del negozio
// sotto «GestRip» e «Banco riparazioni».
type conBottega interface{ bottega() string }

// mostra scrive una pagina: token CSRF, messaggio una volta sola (quello della sessione dopo un
// redirect, o quello di questa risposta), cookie di sessione se è cambiata.
func (f *facciaWeb) mostra(w http.ResponseWriter, r *http.Request, nome string, codice int, errore string) {
	f.mostraCon(w, r, nome, codice, errore, nil)
}

// mostraCon è mostra con i dati della pagina; anche il messaggio di esito si mostra una volta.
func (f *facciaWeb) mostraCon(w http.ResponseWriter, r *http.Request, nome string, codice int, errore string, dati any) {
	f.mostraConInfo(w, r, nome, codice, errore, "", dati)
}

// mostraConInfo è mostraCon con un messaggio di esito di questa risposta: vince su quello della
// sessione, che si consuma comunque.
func (f *facciaWeb) mostraConInfo(w http.ResponseWriter, r *http.Request, nome string, codice int, errore, esito string, dati any) {
	st := statoDi(r)
	if st.dati.Errore != "" {
		if errore == "" {
			errore = st.dati.Errore
		}
		st.dati.Errore, st.cambiata = "", true
	}
	info := st.dati.Info
	if info != "" {
		st.dati.Info, st.cambiata = "", true
	}
	// Gli errori del caricamento delle foto si vedono una volta, sulla loro scheda (disegnaScheda li
	// ha già presi): qualunque pagina li toglie.
	if st.dati.ErroriFoto != nil || st.dati.ErroriFotoBusta != 0 || st.dati.ErroriFotoVendita != 0 {
		st.dati.ErroriFoto, st.dati.ErroriFotoBusta, st.dati.ErroriFotoVendita, st.cambiata = nil, 0, 0, true
	}
	// Il segno della pagina dei solleciti vale solo per la pagina subito dopo il sollecito.
	if st.dati.DopoSollecito {
		st.dati.DopoSollecito, st.cambiata = false, true
	}
	if esito != "" {
		info = esito
	}
	g, ok := f.guscioPer(r, nome)
	if !ok {
		Errore(w, r)
		return
	}
	// Il banner del registro di emergenza (slice 180, EME-21): solo le pagine interne, una lettura per pagina; mai sulla
	// firma (D-183). Un registro che non si legge è l'errore, tranne sulle pagine del backup (voce 41, slice 189).
	if g.Interna && !senzaBannerEmergenza[nome] {
		if g.Emergenza, ok = f.bannerEmergenza(r, dati); !ok && !emergenzaIlleggibileTollerata[nome] {
			Errore(w, r)
			return
		}
	}
	d := datiPagina{Token: f.csrf.Token(w, r), Errore: errore, Info: info, Dati: dati, Guscio: g}
	// Il popup della notifica Telegram, una volta, su una pagina del personale.
	if d.Guscio.Interna {
		d.Telegram = f.popupTelegram(st, d.Token)
	}
	// Una pagina con il titolo dai suoi dati («Busta #N»): come assign(:page_title, …) nel mount.
	if t, ok := dati.(conTitolo); ok && d.Guscio.Interna {
		d.Guscio.Titolo = t.titoloPagina()
	}
	// L'intestazione della bottega con il nome del negozio (shop_header/1 della home, slice 050).
	if b, ok := dati.(conBottega); ok && d.Guscio.Interna {
		d.Guscio.Bottega = b.bottega()
	}
	f.salva(w, st)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(codice)
	_ = pagine.ExecuteTemplate(w, nome, d) // un errore qui è un client andato via: niente da fare
}

// vaiA è il redirect di Phoenix: 302, Location e il suo corpo HTML, con l'indirizzo escapato
// come Plug.HTML.html_escape.
func (f *facciaWeb) vaiA(w http.ResponseWriter, r *http.Request, dove string) {
	f.salva(w, statoDi(r))
	rimanda(w, dove)
}

// rimanda è il 302 di redirect/2 di Phoenix, con il suo corpo.
func rimanda(w http.ResponseWriter, dove string) {
	w.Header().Set("Location", dove)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusFound)
	_, _ = w.Write([]byte(`<html><body>You are being <a href="` + escapePlug(dove) + `">redirected</a>.</body></html>`))
}

var sostituzioniPlug = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func escapePlug(s string) string { return sostituzioniPlug.Replace(s) }

// richiedeAccesso: senza un account valido si va a /login con «Devi accedere per continuare.»,
// ricordando la pagina se è una lettura (GET) navigata (Sec-Fetch-Dest assente o document)
// e sicura; una pagina non valida cancella quella ricordata prima (ACC-02). Con l'accesso la
// risposta è «Cache-Control: no-store» (D-192), salvo un gestore che ne sceglie un altro (le
// miniature delle foto): il browser non tiene le pagine interne, e dopo «Esci» il tasto
// «indietro» non rimostra le schede dei clienti.
func (f *facciaWeb) richiedeAccesso(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := statoDi(r)
		if st.utente != nil {
			w.Header().Set("Cache-Control", "no-store")
			h.ServeHTTP(w, r)
			return
		}
		if dest := r.Header.Get("Sec-Fetch-Dest"); r.Method == http.MethodGet && (dest == "" || dest == "document") {
			st.dati.Ritorno = ""
			if ritornoSicuro(r.RequestURI) {
				st.dati.Ritorno = r.RequestURI
			}
		}
		st.dati.Errore, st.cambiata = msgAccedi, true
		f.vaiA(w, r, "/login")
	})
}

// seFuori: chi è già dentro e apre /login va a /.
func (f *facciaWeb) seFuori(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if statoDi(r).utente != nil {
			f.vaiA(w, r, "/")
			return
		}
		h.ServeHTTP(w, r)
	})
}

var (
	reRitorno        = regexp.MustCompile(`\A/[A-Za-z0-9\-._~!$&'()*+,;=:@%/?#]*\z`)
	reRitornoVietato = regexp.MustCompile(`%(?:[01][0-9A-Fa-f]|7[Ff]|5[Cc])`)
)

// ritornoSicuro sono le regole di UserAuth.safe_return_to/1 dello standalone: un percorso di
// questo sito (un solo «/» non seguito da «/» o «\»), solo caratteri ammessi, al massimo 2000
// byte, nessun carattere di controllo né la barra rovesciata codificati.
func ritornoSicuro(p string) bool {
	return len(p) <= 2000 && reRitorno.MatchString(p) && !strings.HasPrefix(p, "//") && !reRitornoVietato.MatchString(p)
}

func (f *facciaWeb) paginaLogin(w http.ResponseWriter, r *http.Request) {
	f.mostra(w, r, "login", http.StatusOK, "")
}

// entra è POST /login (ACC-01): email normalizzata, solo account attivi con password; ogni
// rifiuto è lo stesso 422. Dopo l'accesso sessione e segreto CSRF sono nuovi, l'accesso è
// registrato e si torna alla pagina chiesta prima, o a /.
func (f *facciaWeb) entra(w http.ResponseWriter, r *http.Request) {
	email, password := r.PostForm["user[email]"], r.PostForm["user[password]"]
	if len(email) == 0 || len(password) == 0 {
		f.mostra(w, r, "login", http.StatusUnprocessableEntity, msgCredenziali)
		return
	}
	// Il limite si guarda prima di cercare l'account e di verificare la password (ACC-20): si
	// prenotano i due posti, account e indirizzo (slice 219), così sessanta login mandati insieme
	// verificano cinque password, non sessanta. Se uno è rifiutato l'altro si restituisce, e la
	// password non si controlla nemmeno. Prima l'indirizzo (slice 200): un indirizzo già bloccato non prenota il posto
	// dell'account, così a forza di email sempre nuove non crea chiavi nel limitatore; il blocco dell'account si legge
	// senza crearne (Bloccato), per il messaggio del blocco più lungo.
	ip := clientip.Di(r)
	account := chiaveAccount(ip, email[len(email)-1])
	var bAcc ratelimit.Biglietto
	var attesaAcc time.Duration
	bIP, attesaIP := f.limiti.Prenota(ratelimit.LoginIndirizzo, ip)
	if attesaIP > 0 {
		attesaAcc = f.limiti.Bloccato(ratelimit.LoginAccount, account)
	} else {
		bAcc, attesaAcc = f.limiti.Prenota(ratelimit.LoginAccount, account)
	}
	if attesaAcc > 0 || attesaIP > 0 {
		f.limiti.Rilascia(ratelimit.LoginAccount, account, bAcc)
		f.limiti.Rilascia(ratelimit.LoginIndirizzo, ip, bIP)
		if u, ok := f.passaIlFreno(r.Context(), email[len(email)-1], password[len(password)-1]); ok { // solo in demo
			f.apriAccesso(w, r, u)
			return
		}
		f.mostra(w, r, "login", http.StatusTooManyRequests, msgTroppi(max(attesaAcc, attesaIP)))
		return
	}
	u, ok, posto, err := f.autentica(r.Context(), email[len(email)-1], password[len(password)-1])
	if !posto { // solo in demo: troppe verifiche insieme, la password non è stata guardata e il tentativo non conta
		f.limiti.Rilascia(ratelimit.LoginAccount, account, bAcc)
		f.limiti.Rilascia(ratelimit.LoginIndirizzo, ip, bIP)
		f.mostra(w, r, "login", http.StatusTooManyRequests, msgTroppi(attesaDiVerifica))
		return
	}
	if err != nil {
		if f.demo && r.Context().Err() != nil { // in demo un accesso annullato rende i posti, che sono di tutti
			f.limiti.Rilascia(ratelimit.LoginAccount, account, bAcc)
			f.limiti.Rilascia(ratelimit.LoginIndirizzo, ip, bIP)
		}
		// Come lo standalone, dove un'eccezione nel controller non sistema i posti: restano
		// occupati fino a fine finestra, senza mai contare per un blocco (review della 009b).
		Errore(w, r)
		return
	}
	if !ok {
		// Il recupero conta l'errore per l'avviso dei molti errori su un account (slice 200), in disparte.
		f.recupero.PasswordSbagliata(r.Context(), email[len(email)-1], ip)
		// I due posti diventano falliti; il rifiuto che fa partire il blocco è già il 429
		// (misurato). Ogni blocco che parte scrive la sua riga d'audit.
		if f.limiti.Fallito(ratelimit.LoginAccount, account, bAcc) {
			f.registraBlocco(r.Context(), ip, ratelimit.LoginAccount)
		}
		if f.limiti.Fallito(ratelimit.LoginIndirizzo, ip, bIP) {
			f.registraBlocco(r.Context(), ip, ratelimit.LoginIndirizzo)
		}
		if attesa := f.attesaLogin(ip, account); attesa > 0 {
			f.mostra(w, r, "login", http.StatusTooManyRequests, msgTroppi(attesa))
			return
		}
		f.mostra(w, r, "login", http.StatusUnprocessableEntity, msgCredenziali)
		return
	}
	// Login riuscito: il posto dell'indirizzo torna libero, l'account si azzera.
	f.limiti.Rilascia(ratelimit.LoginIndirizzo, ip, bIP)
	f.limiti.Azzera(ratelimit.LoginAccount, account)
	f.apriAccesso(w, r, u)
}

// apriAccesso è la fine di un accesso riuscito: l'accesso registrato, la sessione nuova sul server e nel cookie, il
// segreto CSRF nuovo e il ritorno alla pagina chiesta prima, o a /.
func (f *facciaWeb) apriAccesso(w http.ResponseWriter, r *http.Request, u accounts.Utente) {
	if err := f.utenti.RegistraAccesso(r.Context(), u.ID); err != nil {
		Errore(w, r)
		return
	}
	st := statoDi(r)
	dove := "/"
	if ritornoSicuro(st.dati.Ritorno) {
		dove = st.dati.Ritorno
	}
	// Il codice casuale del cookie è anche la chiave della sessione sul server (D-192): 32 byte, e il server ne tiene
	// solo l'impronta.
	nonce := make([]byte, 32)
	_, _ = rand.Read(nonce) // crypto/rand.Read non fallisce (in caso estremo il processo si ferma)
	codice, adesso := base64.RawURLEncoding.EncodeToString(nonce), f.orologio.Adesso()
	if err := f.utenti.ApriSessione(r.Context(), u.ID, codice, adesso.Add(durataSessione)); err != nil {
		Errore(w, r)
		return
	}
	st.dati, st.cambiata = datiSessione{Utente: u.ID, Versione: u.Versione, Nonce: codice, Accesso: adesso.Unix()}, true
	f.csrf.Rinnova(w)
	f.vaiA(w, r, dove)
}

// esci è l'uscita (ACC-03): chiude la sessione di questo browser anche sul server (D-192: una
// copia del cookie presa prima non vale più), cancella il cookie, rinnova il segreto CSRF e porta
// a /login. Le altre sessioni restano (per quelle c'è «chiudi tutte»). Prima si chiude la riga:
// se non si può, la risposta è il 500 e il cookie **resta**, così un nuovo «Esci» porta ancora il
// codice della sessione e la chiude (review della 199: cancellato il cookie, il secondo «Esci» non
// avrebbe più saputo quale riga chiudere e la copia sarebbe rimasta valida).
func (f *facciaWeb) esci(w http.ResponseWriter, r *http.Request) {
	st := statoDi(r)
	st.cambiata = false
	if err := f.utenti.ChiudiSessione(r.Context(), st.dati.Nonce); err != nil {
		f.registro.Error("sessione non chiusa sul server all'uscita")
		Errore(w, r)
		return
	}
	f.sessioni.cancella(w)
	f.csrf.Rinnova(w)
	f.vaiA(w, r, "/login")
}
