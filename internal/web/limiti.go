package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clientip"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// Il limite ai tentativi falliti (CLI-21, ACC-20), come la slice 208 dello standalone; misurato
// sul banco contro go-baseline il 30/10/2026 (ricevuta della 009).

// famiglia è una famiglia di percorsi pubblici che conta i suoi 404, con il rifiuto delle sue
// rotte.
type famiglia struct {
	secchio ratelimit.Secchio
	testo   string // corpo del 404 delle sue rotte
	robots  bool   // X-Robots-Tag: le pagine delle vendite (/w e /g)
}

const (
	rifiutoRiparazione = "Riparazione non disponibile"
	rifiutoDocumento   = "Documento non disponibile"
	rifiutoLotto       = "Lotto non disponibile"
)

// famigliaDi è PublicAttempts.family/1: le pagine di /stato/<busta>/<anno> e tutto quello che sta
// sotto nel secchio corto; le pagine a token lungo nel secchio dei token; **le foto no** (un 404 di
// foto è normale, e alla foto si arriva da una pagina che ha già contato il suo token), né le
// conferme email (/stato/email-…, due segmenti). Le foto hanno dalla slice 145 un limite loro su
// tutte le richieste (fotoConcessa, D-122).
func famigliaDi(percorso string) (famiglia, bool) {
	var s []string
	for _, x := range strings.Split(percorso, "/") {
		if x != "" {
			s = append(s, x)
		}
	}
	return famigliaDiSegmenti(s)
}

// famigliaDiRichiesta legge i segmenti come il mux: il percorso codificato diviso sulle «/», poi
// ogni segmento decodificato da solo, così un «%2F» resta dentro il suo segmento (come
// path_info nello standalone).
func famigliaDiRichiesta(r *http.Request) (famiglia, bool) {
	var s []string
	for _, x := range strings.Split(r.URL.EscapedPath(), "/") {
		if x == "" {
			continue
		}
		if d, err := url.PathUnescape(x); err == nil {
			x = d
		}
		s = append(s, x)
	}
	return famigliaDiSegmenti(s)
}

func famigliaDiSegmenti(s []string) (famiglia, bool) {
	if len(s) == 0 {
		return famiglia{}, false
	}
	n := len(s)
	riparazione := famiglia{ratelimit.Token, rifiutoRiparazione, false}
	documento := famiglia{ratelimit.Token, rifiutoDocumento, true}
	switch s[0] {
	case "stato":
		if n >= 3 {
			return famiglia{ratelimit.Corto, rifiutoRiparazione, false}, true
		}
	case "r":
		if n == 4 && s[2] == "foto" {
			return famiglia{}, false
		}
		if n >= 2 {
			return riparazione, true
		}
	case "lotto":
		if n == 2 {
			return famiglia{ratelimit.Token, rifiutoLotto, false}, true
		}
	case "artigiano":
		if (n == 4 && s[2] == "foto") || (n == 5 && s[3] == "foto") {
			return famiglia{}, false
		}
		return riparazione, true
	case "w":
		if (n == 4 && s[2] == "photos") || (n == 5 && s[2] == "current" && s[3] == "photos") {
			return famiglia{}, false
		}
		return documento, true
	case "g":
		if n == 4 && s[2] == "foto" {
			return famiglia{}, false
		}
		return documento, true
	}
	return famiglia{}, false
}

// RifiutoPubblico è il 404 di una rotta pubblica, misurato sullo standalone: il testo da solo,
// senza Content-Type, no-store e no-referrer con le intestazioni di sicurezza delle pagine;
// X-Robots-Tag sulle pagine delle vendite. Le rotte pubbliche rifiutano **solo** da qui, così il
// 404 di un indirizzo bloccato è per costruzione identico a quello di un token che non c'è (D-05).
func RifiutoPubblico(w http.ResponseWriter, r *http.Request, testo string, robots bool) {
	k := w.Header()
	k.Set("Cache-Control", "no-store")
	k.Set("Content-Security-Policy", cspStandalone) // testo semplice, non una pagina (giro 200a)
	k.Set("Referrer-Policy", "no-referrer")
	k.Set("X-Content-Type-Options", "nosniff")
	k.Set("X-Permitted-Cross-Domain-Policies", "none")
	if robots {
		k.Set("X-Robots-Tag", "noindex, nofollow")
	}
	k["Content-Type"] = nil // net/http non ne indovina uno: lo standalone non lo manda
	w.WriteHeader(http.StatusNotFound)
	// Le intestazioni partono prima del corpo, come rispostaSenzaTipo (078): se arrivano insieme il
	// Caddy davanti mette «text/plain» (banco s084p, slice 084).
	_ = http.NewResponseController(w).Flush()
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(testo))
	}
}

// limitePubblico è PublicAttempts: prima della scelta della rotta. Si prenota un posto prima che la
// rotta verifichi il codice o il token (slice 219): un indirizzo bloccato, o con i posti pieni,
// riceve il rifiuto della famiglia per ogni percorso della famiglia, buono o no, e la rotta non
// lavora; se no, ogni 404 della famiglia (anche di un percorso che nessuna rotta serve) rende il
// posto un fallito, e ogni altra risposta lo restituisce. La famiglia si legge dai segmenti
// decodificati, quelli della rotta instradata.
func limitePubblico(l *ratelimit.Limitatore, blocco func(ctx context.Context, ip string, s ratelimit.Secchio)) filtro {
	return func(w http.ResponseWriter, r *http.Request, avanti http.HandlerFunc) {
		f, ok := famigliaDiRichiesta(r)
		if !ok {
			avanti(w, r)
			return
		}
		ip := clientip.Di(r)
		b, attesa := l.Prenota(f.secchio, ip)
		if attesa > 0 {
			RifiutoPubblico(w, r, f.testo, f.robots)
			return
		}
		// Un gestore che va in panic restituisce il posto, come la pagina d'errore dello
		// standalone (before_send gira anche lì).
		sistemato := false
		defer func() {
			if !sistemato {
				l.Rilascia(f.secchio, ip, b)
			}
		}()
		c := &conCodice{ResponseWriter: w}
		avanti(c, r)
		sistemato = true
		if c.codice() == http.StatusNotFound {
			if l.Fallito(f.secchio, ip, b) {
				blocco(r.Context(), ip, f.secchio)
			}
		} else {
			l.Rilascia(f.secchio, ip, b)
		}
	}
}

// fotoConcessa è il limite delle foto delle pagine pubbliche (D-122, slice 145, solo del Go): ogni
// richiesta di una foto conta, ratelimit.RichiesteFoto per indirizzo in ratelimit.FinestraFoto. Lo chiama
// ogni rotta di una foto pubblica (/r, /stato con /foto e /thumb, /artigiano, /lotto; /w con
// fotoGaranziaConcessa, slice 163) dopo le sue intestazioni e prima di guardare token, firme o database. Oltre il limite la risposta è il 404 «Foto
// non disponibile» della rotta, identico a quello di una foto che non c'è (come il blocco dei tentativi,
// D-05): niente byte e nessuna riga d'audit. Il primo rifiuto di un indirizzo lascia una riga nel
// registro del processo, senza l'indirizzo.
func (f *facciaWeb) fotoConcessa(w http.ResponseWriter, r *http.Request) bool {
	if f.limiteFotoPassa(r) {
		return true
	}
	rispostaFotoPubblica(w, nil)
	return false
}

// fotoGaranziaConcessa è fotoConcessa per le foto della garanzia /w (slice 163, D-122 estesa): lo stesso conto per
// indirizzo, e oltre il limite il loro 404 «Documento non disponibile», identico a quello di una foto che non c'è.
func (f *facciaWeb) fotoGaranziaConcessa(w http.ResponseWriter, r *http.Request) bool {
	if f.limiteFotoPassa(r) {
		return true
	}
	RifiutoPubblico(w, r, rifiutoDocumento, false)
	return false
}

// limiteFotoPassa conta la richiesta nel limite delle foto pubbliche; il primo rifiuto di un indirizzo lascia la riga nel
// registro del processo, senza l'indirizzo.
func (f *facciaWeb) limiteFotoPassa(r *http.Request) bool {
	passa, primo := f.limiti.Foto(clientip.Di(r))
	if !passa && primo {
		f.registro.Warn("limite delle foto pubbliche raggiunto da un indirizzo")
	}
	return passa
}

// registraBlocco è record_block/2: all'inizio di ogni blocco una riga security.attempts_blocked
// con l'indirizzo e il secchio, e nient'altro di quello che il cliente ha scritto. Se la riga non si
// scrive, la risposta non cambia: resta un avviso nel registro del processo, senza dettagli. La
// scrittura non dipende dalla richiesta: un cliente che chiude la connessione non toglie il suo
// blocco dal registro (review della 010); ha comunque un tempo massimo.
func (f *facciaWeb) registraBlocco(ctx context.Context, ip string, s ratelimit.Secchio) {
	ctx, fine := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer fine()
	falliti, finestra, blocco := ratelimit.Regola(s)
	err := f.audit.Registra(ctx, audit.Contesto{Attore: "public", IP: ip}, "security.attempts_blocked", "attempt_limit", s.String(), "denied",
		map[string]any{"failures": falliti, "window_minutes": int(finestra / time.Minute), "block_minutes": int(blocco / time.Minute)})
	if err != nil {
		f.registro.Warn("blocco dei tentativi non scritto nel registro delle azioni")
	}
}

// Login (ACC-20): 5 falliti per indirizzo e account e 20 per indirizzo in 15 minuti.

// chiaveAccount è l'indirizzo con l'email come la cerca il login (normalizzata, al massimo 254
// caratteri, come String.slice/3 nello standalone).
func chiaveAccount(ip, email string) string {
	e := []rune(accounts.NormalizzaEmail(email))
	if len(e) > 254 {
		e = e[:254]
	}
	return ip + "\x00" + string(e)
}

// attesaLogin è il blocco più lungo fra indirizzo e account; 0 se nessuno dei due è bloccato.
func (f *facciaWeb) attesaLogin(ip, account string) time.Duration {
	return max(f.limiti.Bloccato(ratelimit.LoginIndirizzo, ip), f.limiti.Bloccato(ratelimit.LoginAccount, account))
}

// msgTroppi è il 429 dello standalone: i minuti che mancano, arrotondati in su (div(left +
// 59_999, 60_000)); l'ultimo minuto è «1 minuto» (slice 220, minutes/1 di SessionController).
func msgTroppi(attesa time.Duration) string {
	ms := int64(attesa / time.Millisecond)
	minuti := (ms + 59_999) / 60_000
	if minuti == 1 {
		return "Troppi tentativi, riprova fra 1 minuto."
	}
	return fmt.Sprintf("Troppi tentativi, riprova fra %d minuti.", minuti)
}

// robotsLinkPubblici è l'X-Robots-Tag delle pagine dei link pubblici (slice 198, solo Go): come quelle
// dell'artigiano e delle vendite.
const robotsLinkPubblici = "noindex, nofollow"

// prefissiNoindex sono i primi segmenti dei link pubblici che nello standalone non hanno X-Robots-Tag e nel Go sì
// (slice 198): /r/ (la busta del cliente), /stato/ (i vecchi link del Flask e le conferme email) e /lotto/ (il
// lotto delle oreficerie). Come per l'artigiano e le vendite, solo le pagine (anche il 404 e i redirect), non le foto
// (un segmento «foto»): un'immagine ha le intestazioni dei media.
var prefissiNoindex = map[string]bool{"r": true, "stato": true, "lotto": true}

// conNoindex è prima con X-Robots-Tag «noindex, nofollow» sulle risposte dei prefissiNoindex, messo prima di ogni
// altra cosa (anche del limite: il 404 di un indirizzo bloccato è identico a quello di un token che non c'è). I
// segmenti si leggono decodificati, come il mux (famigliaDiRichiesta).
func conNoindex(prima filtro) filtro {
	return func(w http.ResponseWriter, r *http.Request, avanti http.HandlerFunc) {
		var s []string
		for _, x := range strings.Split(r.URL.EscapedPath(), "/") {
			if x == "" {
				continue
			}
			if d, err := url.PathUnescape(x); err == nil {
				x = d
			}
			s = append(s, x)
		}
		if len(s) > 0 && prefissiNoindex[s[0]] && !slices.Contains(s[1:], "foto") {
			w.Header().Set("X-Robots-Tag", robotsLinkPubblici)
		}
		prima(w, r, avanti)
	}
}
