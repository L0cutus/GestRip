package web

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// «Aggiorna stanotte» (slice 213b, D-229): il pulsante del titolare nella pagina «Aggiornamenti», l'annullamento e
// lo stato della prenotazione. La prenotazione vera (file, lucchetto, audit) è di serve (cmd/gestrip); qui un finto.

const (
	rottaStanotteProva = "/settings/aggiornamenti/stanotte"
	rottaAnnullaProva  = "/settings/aggiornamenti/stanotte/annulla"
)

type prenotazioneFinta struct {
	prenotate []string
	annullate int
	attori    []string
	err       error
	// presa è l'istante preso da serve (martediPromemoria se vuoto); dopo gira prima di rispondere.
	presa time.Time
	dopo  func()
}

func (p *prenotazioneFinta) Prenota(_ context.Context, v string, c audit.Contesto) (time.Time, error) {
	p.prenotate = append(p.prenotate, v)
	p.attori = append(p.attori, c.Attore)
	return istanteFinto(p.presa, p.dopo), p.err
}

// istanteFinto fa dopo e dà presa, o martediPromemoria se è vuota (l'ora delle dipendenze di prova).
func istanteFinto(presa time.Time, dopo func()) time.Time {
	if dopo != nil {
		dopo()
	}
	if presa.IsZero() {
		return martediPromemoria
	}
	return presa
}

func (p *prenotazioneFinta) Annulla(_ context.Context, c audit.Contesto) error {
	p.annullate++
	p.attori = append(p.attori, c.Attore)
	return p.err
}

func facciaNotte(t *testing.T, st StatoAggiornamenti, p *prenotazioneFinta) (*browser, Dipendenze) {
	t.Helper()
	d := dipendenzePerAggiornamenti(t)
	d.Aggiornamenti = &paginaFinta{st: st}
	d.Prenotazione = p
	return titolareDentro(t, mustInterna(t, d)), d
}

// Con una versione pronta e niente prenotato: il pulsante «Aggiorna stanotte» con il token e la versione, niente
// annullamento; la riga della versione nuova non dice più «chiama il tecnico».
func TestPulsanteAggiornaStanotte(t *testing.T) {
	tit, _ := facciaNotte(t, statoPieno(), &prenotazioneFinta{})
	r := tit.vai("GET", rottaAggiornamentiProva, nil, nil)
	contiene(t, "pagina", r.corpo, `id="updates-night"`, `<form id="updates-night-book" action="`+rottaStanotteProva+`" method="post"`,
		`name="_csrf_token" type="hidden" value="`+tit.token+`"`, `name="versione" type="hidden" value="1.6.0"`,
		">Aggiorna stanotte</button>", "23:00", "Lascia il PC acceso")
	nonContiene(t, "pagina", r.corpo, `id="updates-night-cancel"`, "Per installarla chiama chi ti aiuta con GestRip", `id="updates-night-booked"`,
		"Da qui si guarda soltanto")
	// Senza versione pronta e senza prenotazione: niente sezione.
	st := statoPieno()
	st.Disponibile = ""
	tit, _ = facciaNotte(t, st, &prenotazioneFinta{})
	nonContiene(t, "senza versione", tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo, `id="updates-night"`, "<form id=\"updates-night")
}

// La prenotazione: solo il titolare con il token; il finto riceve versione e attore; la pagina dopo dice «prenotato»
// e di lasciare il PC acceso. Il dipendente torna a / e niente parte; senza token o con un token sbagliato 403.
func TestPrenotaStanotte(t *testing.T) {
	p := &prenotazioneFinta{}
	tit, d := facciaNotte(t, statoPieno(), p)
	tit.vai("GET", rottaAggiornamentiProva, nil, nil)
	r := tit.vai("POST", rottaStanotteProva, url.Values{"_csrf_token": {tit.token}, "versione": {"1.6.0"}}, nil)
	if !redirectA(r, rottaAggiornamentiProva) {
		t.Fatalf("%d %q", r.codice, r.location)
	}
	if len(p.prenotate) != 1 || p.prenotate[0] != "1.6.0" || p.attori[0] != "titolare@esempio.it" {
		t.Fatalf("%+v", p)
	}
	contiene(t, "dopo", tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo,
		"Aggiornamento alla versione 1.6.0 prenotato per stasera alle 23:00", "Lascia il PC acceso stanotte")
	for nome, v := range map[string]url.Values{"senza token": {"versione": {"1.6.0"}},
		"token sbagliato": {"_csrf_token": {"inventato"}, "versione": {"1.6.0"}}} {
		if r := tit.vai("POST", rottaStanotteProva, v, nil); r.codice != 403 {
			t.Errorf("%s: %d", nome, r.codice)
		}
		if r := tit.vai("POST", rottaAnnullaProva, v, nil); r.codice != 403 {
			t.Errorf("annulla %s: %d", nome, r.codice)
		}
	}
	dip := dipendenteDentro(t, mustInterna(t, d))
	dip.vai("GET", "/", nil, nil)
	if r := dip.vai("POST", rottaStanotteProva, url.Values{"_csrf_token": {dip.token}, "versione": {"1.6.0"}}, nil); !redirectA(r, "/") {
		t.Errorf("dipendente: %d %q", r.codice, r.location)
	}
	if r := dip.vai("POST", rottaAnnullaProva, url.Values{"_csrf_token": {dip.token}}, nil); !redirectA(r, "/") {
		t.Errorf("dipendente annulla: %d %q", r.codice, r.location)
	}
	if len(p.prenotate) != 1 || p.annullate != 0 {
		t.Fatalf("partito da chi non poteva: %+v", p)
	}
}

// I rifiuti della prenotazione in parole: versione non più pronta, cartella in uso, prenotazione illeggibile, altro.
func TestPrenotaStanotteRifiuti(t *testing.T) {
	for err, dice := range map[error]string{
		prenotazione.ErrNonPronta:   "non è più quella scaricata",
		prenotazione.ErrInUso:       "riprova più tardi",
		prenotazione.ErrIlleggibile: "chiedi a chi ti aiuta con GestRip",
		errors.New("disco"):         "non riuscita",
	} {
		p := &prenotazioneFinta{err: err}
		tit, _ := facciaNotte(t, statoPieno(), p)
		tit.vai("GET", rottaAggiornamentiProva, nil, nil)
		tit.vai("POST", rottaStanotteProva, url.Values{"_csrf_token": {tit.token}, "versione": {"1.6.0"}}, nil)
		corpo := tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo
		contiene(t, err.Error(), corpo, dice)
		nonContiene(t, err.Error(), corpo, "prenotato per stasera", "fra qualche minuto")
	}
	// Una versione vuota non arriva a serve.
	p := &prenotazioneFinta{}
	tit, _ := facciaNotte(t, statoPieno(), p)
	tit.vai("GET", rottaAggiornamentiProva, nil, nil)
	tit.vai("POST", rottaStanotteProva, url.Values{"_csrf_token": {tit.token}}, nil)
	if len(p.prenotate) != 0 {
		t.Fatal("prenotata senza versione")
	}
}

// Con una prenotazione attiva per la versione pronta: «prenotato per stasera alle 23:00», chi e quando, lascia il PC
// acceso, l'annullamento e niente pulsante di prenotazione; dopo una notte non partita anche il motivo.
func TestPaginaConPrenotazione(t *testing.T) {
	st := statoPieno()
	st.Prenotazione = &StatoPrenotazione{Versione: "1.6.0", Utente: "titolare@esempio.it",
		Quando: time.Date(2026, 11, 17, 8, 30, 0, 0, time.UTC)}
	p := &prenotazioneFinta{}
	tit, _ := facciaNotte(t, st, p)
	corpo := tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "prenotata", corpo, `id="updates-night-booked"`, "Prenotato per stasera alle 23:00", "versione 1.6.0",
		"titolare@esempio.it", "17/11/2026 alle 09:30", `id="updates-night-keep-on"`, "Lascia il PC acceso stanotte",
		`<form id="updates-night-cancel" action="`+rottaAnnullaProva+`" method="post"`, ">Annulla la prenotazione</button>")
	nonContiene(t, "prenotata", corpo, `id="updates-night-book"`, `id="updates-night-not-started"`, `id="updates-night-lapsed"`)
	st.Prenotazione.UltimoTentativo = &TentativoNotte{Quando: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC),
		Motivo: "la chiavetta dei backup non si può usare"}
	tit, _ = facciaNotte(t, st, p)
	contiene(t, "non partita", tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo, `id="updates-night-not-started"`,
		"Non partito stanotte: la chiavetta dei backup non si può usare", "16/11/2026 alle 23:00")
	// L'annullamento.
	r := tit.vai("POST", rottaAnnullaProva, url.Values{"_csrf_token": {tit.token}}, nil)
	if !redirectA(r, rottaAggiornamentiProva) || p.annullate != 1 {
		t.Fatalf("%d %q %+v", r.codice, r.location, p)
	}
	contiene(t, "annullata", tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo, "Prenotazione annullata")
	p.err = prenotazione.ErrNessuna
	tit.vai("POST", rottaAnnullaProva, url.Values{"_csrf_token": {tit.token}}, nil)
	contiene(t, "niente da annullare", tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo, "nessuna prenotazione da annullare")
}

// Dalle 23:00 (ora di Roma) in poi, compreso il minuto esatto, la prenotazione vale per la sera dopo: «domani sera»;
// prima «stasera» (anche fra mezzanotte e l'alba, dove «stanotte» sarebbe ambiguo).
func TestPrenotazioneStaseraODomani(t *testing.T) {
	for _, c := range []struct {
		ora  time.Time
		dice string
	}{
		{time.Date(2026, 11, 17, 22, 0, 0, 0, time.UTC), "Prenotato per domani sera alle 23:00"},  // 23:00 di Roma
		{time.Date(2026, 11, 17, 22, 30, 0, 0, time.UTC), "Prenotato per domani sera alle 23:00"}, // 23:30
		{time.Date(2026, 11, 17, 21, 59, 0, 0, time.UTC), "Prenotato per stasera alle 23:00"},     // 22:59
		{time.Date(2026, 11, 18, 1, 0, 0, 0, time.UTC), "Prenotato per stasera alle 23:00"},       // 02:00
	} {
		st := statoPieno()
		st.Prenotazione = &StatoPrenotazione{Versione: "1.6.0", Utente: "titolare@esempio.it", Quando: c.ora}
		tit, d := facciaNotte(t, st, &prenotazioneFinta{})
		d.Orologio.(*clock.Finto).Imposta(c.ora)
		corpo := tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo
		contiene(t, c.ora.String(), corpo, c.dice)
		nonContiene(t, c.ora.String(), corpo, "per stanotte", "domani notte")
	}
}

// Prenotata la 1.5.0 e pronta una più nuova: la prenotazione si vede, si annulla, e il pulsante resta per la nuova.
func TestPrenotazioneConVersionePiuNuova(t *testing.T) {
	st := statoPieno() // pronta la 1.6.0
	st.Prenotazione = &StatoPrenotazione{Versione: "1.5.9", Utente: "titolare@esempio.it", Quando: martediPromemoria}
	tit, _ := facciaNotte(t, st, &prenotazioneFinta{})
	corpo := tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "più nuova", corpo, `id="updates-night-booked"`, "versione 1.5.9", `id="updates-night-cancel"`,
		`id="updates-night-book"`, `name="versione" type="hidden" value="1.6.0"`)
}

// Decaduta: il motivo, e con una versione pronta di nuovo il pulsante. Illeggibile: il problema, niente moduli.
func TestPaginaPrenotazioneDecadutaEIlleggibile(t *testing.T) {
	st := statoPieno()
	st.Prenotazione = &StatoPrenotazione{Versione: "1.5.9", Utente: "titolare@esempio.it", Quando: time.Date(2026, 11, 16, 8, 0, 0, 0, time.UTC),
		Decaduta: &TentativoNotte{Quando: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC), Motivo: "il pacchetto della versione 1.5.9 non c'è più"}}
	tit, _ := facciaNotte(t, st, &prenotazioneFinta{})
	corpo := tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "decaduta", corpo, `id="updates-night-lapsed"`, "Decaduta: il pacchetto della versione 1.5.9 non c&#39;è più",
		`id="updates-night-book"`, `value="1.6.0"`)
	nonContiene(t, "decaduta", corpo, `id="updates-night-booked"`, `id="updates-night-cancel"`)
	st.Prenotazione = &StatoPrenotazione{Problema: "la prenotazione non si legge: chiedi a chi ti aiuta con GestRip"}
	tit, _ = facciaNotte(t, st, &prenotazioneFinta{})
	corpo = tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "illeggibile", corpo, `id="updates-night-problem"`, "la prenotazione non si legge")
	nonContiene(t, "illeggibile", corpo, `id="updates-night-book"`, `id="updates-night-cancel"`)
}

// Il banner «c'è un aggiornamento» non dice più di chiamare il tecnico: rimanda alla pagina Aggiornamenti.
func TestBannerRimandaAllaPagina(t *testing.T) {
	hi := facciaConAggiornamento(t, &aggiornamentoFinto{versione: "1.3.0", canale: "stabile", pronto: true})
	corpo := titolareDentro(t, hi).vai("GET", "/", nil, nil).corpo
	_, banner, _ := strings.Cut(corpo, idBannerAggiornamento)
	banner, _, _ = strings.Cut(banner, "</aside>")
	contiene(t, "banner", banner, "Aggiorna stanotte", `href="/settings/aggiornamenti"`)
	nonContiene(t, "banner", banner, "chiama chi ti aiuta con GestRip")
}
