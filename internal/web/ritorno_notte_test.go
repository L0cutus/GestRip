package web

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// «Torna indietro stanotte» (slice 215b, D-231): il pulsante con la parola nella pagina «Torna alla versione di
// prima», l'annullamento, una prenotazione alla volta e il riquadro del ritorno nella pagina «Aggiornamenti». La
// prenotazione vera (file, lucchetto, marcatore, audit) è di serve (cmd/gestrip); qui un finto.

const (
	rottaRitornoProva        = "/settings/aggiornamenti/torna-indietro/stanotte"
	rottaRitornoAnnullaProva = "/settings/aggiornamenti/torna-indietro/stanotte/annulla"
)

type ritornoFinto struct {
	stato                *StatoPrenotazione
	prenotati, annullati int
	attori               []string
	visti                []RitornoVisto
	err                  error
	presa                time.Time // come in prenotazioneFinta
	dopo                 func()
}

func (r *ritornoFinto) Stato(context.Context) *StatoPrenotazione { return r.stato }

func (r *ritornoFinto) Prenota(_ context.Context, c audit.Contesto, visto RitornoVisto) (string, time.Time, error) {
	r.prenotati++
	r.visti = append(r.visti, visto)
	r.attori = append(r.attori, c.Attore)
	return "1.4.0", istanteFinto(r.presa, r.dopo), r.err
}

func (r *ritornoFinto) Annulla(_ context.Context, c audit.Contesto) error {
	r.annullati++
	r.attori = append(r.attori, c.Attore)
	return r.err
}

// facciaRitorno è la faccia interna con l'anteprima e il ritorno dati (r nil: senza la dipendenza).
func facciaRitorno(t *testing.T, ap tornaindietro.Anteprima, r *ritornoFinto) http.Handler {
	t.Helper()
	h, _ := facciaRitornoConOrologio(t, ap, r)
	return h
}

// facciaRitornoConOrologio è facciaRitorno che dà anche l'orologio finto.
func facciaRitornoConOrologio(t *testing.T, ap tornaindietro.Anteprima, r *ritornoFinto) (http.Handler, *clock.Finto) {
	t.Helper()
	d, err := db.Apri(conModello(t, filepath.Join(t.TempDir(), "gestrip.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(martediPromemoria)
	if _, err := d.Migra(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	inserisciConti(t, d, contiBase)
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti = o, ratelimit.Nuovo(o)
	dd.TornaIndietro = &tornaFinto{ap: ap}
	if r != nil {
		dd.RitornoNotte = r
	}
	return mustInterna(t, dd), o
}

func ritornoAttivo() *StatoPrenotazione {
	return &StatoPrenotazione{Operazione: prenotazione.OperazioneTornaIndietro, Versione: "1.5.0", DiPrima: "1.4.0",
		Utente: "titolare@esempio.it", Quando: time.Date(2026, 11, 17, 8, 30, 0, 0, time.UTC)}
}

func aggiornamentoAttivo() *StatoPrenotazione {
	return &StatoPrenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: "1.6.0", Utente: "titolare@esempio.it",
		Quando: time.Date(2026, 11, 17, 8, 30, 0, 0, time.UTC)}
}

// Con un aggiornamento da disfare, i conteggi e niente prenotato: il modulo con il token, il campo della parola, quando
// parte e il PC acceso; gli avvisi della D-171 restano; il comando del tecnico resta come alternativa.
func TestPulsanteTornaIndietroStanotte(t *testing.T) {
	tit := titolareDentro(t, facciaRitorno(t, anteprimaPiena(), &ritornoFinto{}))
	r := tit.vai("GET", rottaTornaIndietroProva, nil, nil)
	contiene(t, "pagina", r.corpo, `id="rollback-night"`,
		`<form id="rollback-night-book" action="`+rottaRitornoProva+`" method="post"`,
		`name="_csrf_token" type="hidden" value="`+tit.token+`"`, `name="parola"`, "Per confermare scrivi",
		`name="riferimento" type="hidden" value="`+riferimentoProva+`"`, `name="di_prima" type="hidden" value="1.4.0"`,
		"<strong>TORNA-INDIETRO</strong>", ">Torna indietro stanotte</button>", "stasera alle 23:00", "Lascia il PC acceso",
		"tutti, titolare compreso, devono rifare il login", `<th scope="row">buste</th>`,
		`<code id="rollback-command">gestrip torna-indietro -conferma TORNA-INDIETRO</code>`)
	nonContiene(t, "pagina", r.corpo, "Da qui si guarda soltanto", `id="rollback-night-cancel"`, `id="rollback-night-booked"`)
	// Dalle 23:00 di Roma: «domani sera».
	h, o := facciaRitornoConOrologio(t, anteprimaPiena(), &ritornoFinto{})
	tit = titolareDentro(t, h)
	o.Imposta(time.Date(2026, 11, 17, 22, 0, 0, 0, time.UTC))
	contiene(t, "dopo le 23", tit.vai("GET", rottaTornaIndietroProva, nil, nil).corpo, "domani sera alle 23:00")
}

// inventario: OPS-21
// La prenotazione: la parola giusta (esatta) arriva a serve con l'attore, poi la pagina dice «prenotato» e quando
// parte; una parola sbagliata non arriva a serve e lo dice; senza token o con un token sbagliato 403; il dipendente
// torna a / e niente parte.
func TestPrenotaRitornoConLaParola(t *testing.T) {
	r := &ritornoFinto{}
	h := facciaRitorno(t, anteprimaPiena(), r)
	tit := titolareDentro(t, h)
	tit.vai("GET", rottaTornaIndietroProva, nil, nil)
	for _, parola := range []string{"", "torna-indietro", "TORNA-INDIETRO ", "SI", " TORNA-INDIETRO"} {
		v := url.Values{"_csrf_token": {tit.token}, "parola": {parola}}
		if x := tit.vai("POST", rottaRitornoProva, v, nil); !redirectA(x, rottaTornaIndietroProva) {
			t.Fatalf("%q: %d %q", parola, x.codice, x.location)
		}
		contiene(t, parola, tit.vai("GET", rottaTornaIndietroProva, nil, nil).corpo, "Per prenotare il ritorno scrivi",
			"TORNA-INDIETRO", "niente prenotato")
	}
	if r.prenotati != 0 {
		t.Fatalf("arrivato a serve con la parola sbagliata: %d", r.prenotati)
	}
	x := tit.vai("POST", rottaRitornoProva, url.Values{"_csrf_token": {tit.token}, "parola": {"TORNA-INDIETRO"},
		"riferimento": {riferimentoProva}, "di_prima": {"1.4.0"}}, nil)
	if !redirectA(x, rottaTornaIndietroProva) || r.prenotati != 1 || r.attori[0] != "titolare@esempio.it" ||
		r.visti[0] != (RitornoVisto{Riferimento: riferimentoProva, DiPrima: "1.4.0"}) {
		t.Fatalf("%d %q %+v", x.codice, x.location, r)
	}
	contiene(t, "dopo", tit.vai("GET", rottaTornaIndietroProva, nil, nil).corpo,
		"Ritorno alla versione 1.4.0 prenotato per stasera alle 23:00", "Lascia il PC acceso stanotte")
	for nome, v := range map[string]url.Values{"senza token": {"parola": {"TORNA-INDIETRO"}},
		"token sbagliato": {"_csrf_token": {"inventato"}, "parola": {"TORNA-INDIETRO"}}} {
		if x := tit.vai("POST", rottaRitornoProva, v, nil); x.codice != 403 {
			t.Errorf("%s: %d", nome, x.codice)
		}
		if x := tit.vai("POST", rottaRitornoAnnullaProva, v, nil); x.codice != 403 {
			t.Errorf("annulla %s: %d", nome, x.codice)
		}
	}
	dip := dipendenteDentro(t, h)
	dip.vai("GET", "/", nil, nil)
	if x := dip.vai("POST", rottaRitornoProva, url.Values{"_csrf_token": {dip.token}, "parola": {"TORNA-INDIETRO"}}, nil); !redirectA(x, "/") {
		t.Errorf("dipendente: %d %q", x.codice, x.location)
	}
	if x := dip.vai("POST", rottaRitornoAnnullaProva, url.Values{"_csrf_token": {dip.token}}, nil); !redirectA(x, "/") {
		t.Errorf("dipendente annulla: %d %q", x.codice, x.location)
	}
	if r.prenotati != 1 || r.annullati != 0 {
		t.Fatalf("partito da chi non poteva: %+v", r)
	}
}

// I rifiuti di serve in parole.
func TestPrenotaRitornoRifiuti(t *testing.T) {
	for err, dice := range map[error][]string{
		prenotazione.ErrSenzaMarcatore:  {"non sa ancora", "gestrip torna-indietro -conferma TORNA-INDIETRO"},
		prenotazione.ErrDiPrimaNonVa:    {"non può tornare da sola: il ritorno lo fa chi ti aiuta con GestRip", "gestrip torna-indietro -conferma TORNA-INDIETRO"},
		prenotazione.ErrAltraOperazione: {"annulla prima l&#39;aggiornamento"},
		prenotazione.ErrGiàPrenotata:    {"già prenotato"},
		prenotazione.ErrNonDisfacibile:  {"la situazione è cambiata: ricarica la pagina"},
		prenotazione.ErrInUso:           {"riprova più tardi"},
		prenotazione.ErrIlleggibile:     {"chiedi a chi ti aiuta con GestRip"},
		errors.New("disco"):             {"non riuscita"},
	} {
		r := &ritornoFinto{err: err}
		tit := titolareDentro(t, facciaRitorno(t, anteprimaPiena(), r))
		tit.vai("GET", rottaTornaIndietroProva, nil, nil)
		tit.vai("POST", rottaRitornoProva, url.Values{"_csrf_token": {tit.token}, "parola": {"TORNA-INDIETRO"}}, nil)
		corpo := tit.vai("GET", rottaTornaIndietroProva, nil, nil).corpo
		contiene(t, err.Error(), corpo, dice...)
		nonContiene(t, err.Error(), corpo, "prenotato per stasera")
	}
}

// Il pulsante c'è solo quando si può: niente da disfare, conteggi mancanti, prenotazione illeggibile, ritorno già
// prenotato (allora il riquadro e l'annullamento), aggiornamento prenotato (allora l'avviso), senza la dipendenza.
// Con l'altra operazione decaduta, o il ritorno decaduto, il pulsante c'è.
func TestPulsanteRitornoSoloQuandoSiPuo(t *testing.T) {
	niente := anteprimaPiena()
	niente.Niente = "l'ultima operazione del giornale non lo è"
	scaduti := anteprimaPiena()
	scaduti.Conteggi = tornaindietro.ConteggiScaduti
	decaduto := ritornoAttivo()
	decaduto.Decaduta = &TentativoNotte{Quando: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC), Motivo: "la copia di prima è sparita"}
	aggDecaduto := aggiornamentoAttivo()
	aggDecaduto.Decaduta = &TentativoNotte{Quando: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC), Motivo: "pacchetto sparito"}
	nonPartito := ritornoAttivo()
	nonPartito.UltimoTentativo = &TentativoNotte{Quando: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC), Motivo: "negozio aperto"}
	casi := []struct {
		nome    string
		ap      tornaindietro.Anteprima
		r       *ritornoFinto
		ci      []string
		non     []string
		bottone bool
	}{
		{"niente da disfare", niente, &ritornoFinto{}, nil, []string{`id="rollback-night"`}, false},
		{"niente da disfare con il ritorno decaduto", niente, &ritornoFinto{stato: decaduto},
			[]string{`id="rollback-night-lapsed"`, "la copia di prima è sparita"}, nil, false},
		{"conteggi scaduti", scaduti, &ritornoFinto{}, []string{`id="rollback-night-no-counts"`}, nil, false},
		{"prenotazione illeggibile", anteprimaPiena(), &ritornoFinto{stato: &StatoPrenotazione{Problema: "non si legge: chiedi a chi ti aiuta con GestRip"}},
			[]string{`id="rollback-night-problem"`, "non si legge"}, nil, false},
		{"ritorno prenotato", anteprimaPiena(), &ritornoFinto{stato: nonPartito},
			[]string{`id="rollback-night-booked"`, "Prenotato per stasera alle 23:00: ritorno dalla versione 1.5.0 alla 1.4.0",
				"titolare@esempio.it", "17/11/2026 alle 09:30", `id="rollback-night-keep-on"`,
				`<form id="rollback-night-cancel" action="` + rottaRitornoAnnullaProva + `" method="post"`,
				">Annulla la prenotazione</button>", `id="rollback-night-not-started"`, "Non partito stanotte: negozio aperto"},
			nil, false},
		{"aggiornamento prenotato", anteprimaPiena(), &ritornoFinto{stato: aggiornamentoAttivo()},
			[]string{`id="rollback-night-other"`, "versione 1.6.0", "annulla prima l'aggiornamento",
				`href="/settings/aggiornamenti"`}, []string{`id="rollback-night-cancel"`}, false},
		{"aggiornamento decaduto", anteprimaPiena(), &ritornoFinto{stato: aggDecaduto}, nil, []string{`id="rollback-night-other"`}, true},
		{"ritorno decaduto", anteprimaPiena(), &ritornoFinto{stato: decaduto},
			[]string{`id="rollback-night-lapsed"`, "Decaduta: la copia di prima è sparita"}, []string{`id="rollback-night-cancel"`}, true},
		{"senza la dipendenza", anteprimaPiena(), nil, []string{"Da qui si guarda soltanto"}, []string{`id="rollback-night"`}, false},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			corpo := titolareDentro(t, facciaRitorno(t, c.ap, c.r)).vai("GET", rottaTornaIndietroProva, nil, nil).corpo
			contiene(t, c.nome, corpo, c.ci...)
			nonContiene(t, c.nome, corpo, c.non...)
			if ha := strings.Contains(corpo, `id="rollback-night-book"`); ha != c.bottone {
				t.Errorf("pulsante %v, atteso %v", ha, c.bottone)
			}
			if c.bottone {
				contiene(t, c.nome, corpo, `name="parola"`)
			}
		})
	}
}

// L'annullamento: il finto lo riceve, la pagina lo dice; niente da annullare e l'altra operazione in parole.
func TestAnnullaRitorno(t *testing.T) {
	r := &ritornoFinto{stato: ritornoAttivo()}
	tit := titolareDentro(t, facciaRitorno(t, anteprimaPiena(), r))
	tit.vai("GET", rottaTornaIndietroProva, nil, nil)
	x := tit.vai("POST", rottaRitornoAnnullaProva, url.Values{"_csrf_token": {tit.token}}, nil)
	if !redirectA(x, rottaTornaIndietroProva) || r.annullati != 1 {
		t.Fatalf("%d %q %+v", x.codice, x.location, r)
	}
	contiene(t, "annullato", tit.vai("GET", rottaTornaIndietroProva, nil, nil).corpo, "Prenotazione del ritorno annullata")
	for err, dice := range map[error]string{prenotazione.ErrNessuna: "nessun ritorno prenotato da annullare",
		prenotazione.ErrAltraOperazione: "non è un ritorno", prenotazione.ErrInUso: "riprova più tardi",
		errors.New("disco"): "Annullamento non riuscito"} {
		r.err = err
		tit.vai("POST", rottaRitornoAnnullaProva, url.Values{"_csrf_token": {tit.token}}, nil)
		contiene(t, err.Error(), tit.vai("GET", rottaTornaIndietroProva, nil, nil).corpo, dice)
	}
}

// La pagina Aggiornamenti con il ritorno prenotato: il suo riquadro (prenotato, non partito, decaduto) con
// l'annullamento verso la rotta del ritorno, e niente pulsante «Aggiorna stanotte» finché il ritorno vale.
func TestAggiornamentiConIlRitorno(t *testing.T) {
	st := statoPieno() // pronta la 1.6.0
	st.Prenotazione = ritornoAttivo()
	st.Prenotazione.UltimoTentativo = &TentativoNotte{Quando: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC), Motivo: "negozio aperto"}
	d := dipendenzePerAggiornamenti(t)
	d.Aggiornamenti = &paginaFinta{st: st}
	d.Prenotazione = &prenotazioneFinta{}
	d.RitornoNotte = &ritornoFinto{}
	corpo := titolareDentro(t, mustInterna(t, d)).vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "ritorno", corpo, `id="updates-rollback-night"`, `id="updates-rollback-night-booked"`,
		"ritorno dalla versione 1.5.0 alla 1.4.0", "Prenotato per stasera alle 23:00", `id="updates-rollback-night-not-started"`,
		"negozio aperto", `<form id="updates-rollback-night-cancel" action="`+rottaRitornoAnnullaProva+`" method="post"`,
		`id="updates-night-other"`, "annulla prima il ritorno")
	nonContiene(t, "ritorno", corpo, `id="updates-night-book"`, `id="updates-night-booked"`, `id="updates-night-cancel"`)
	// Decaduto: il motivo, e il pulsante dell'aggiornamento torna.
	st.Prenotazione = ritornoAttivo()
	st.Prenotazione.Decaduta = &TentativoNotte{Quando: time.Date(2026, 11, 16, 22, 0, 0, 0, time.UTC), Motivo: "la copia di prima è sparita"}
	d.Aggiornamenti = &paginaFinta{st: st}
	corpo = titolareDentro(t, mustInterna(t, d)).vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "decaduto", corpo, `id="updates-rollback-night-lapsed"`, "Decaduta: la copia di prima è sparita",
		`id="updates-night-book"`, `value="1.6.0"`)
	nonContiene(t, "decaduto", corpo, `id="updates-rollback-night-cancel"`, `id="updates-night-other"`)
	// Senza versione pronta e con il solo ritorno: c'è il riquadro del ritorno, non la sezione dell'aggiornamento.
	st.Disponibile = ""
	st.Prenotazione = ritornoAttivo()
	d.Aggiornamenti = &paginaFinta{st: st}
	corpo = titolareDentro(t, mustInterna(t, d)).vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "solo ritorno", corpo, `id="updates-rollback-night-booked"`)
	nonContiene(t, "solo ritorno", corpo, `id="updates-night-title"`)
}

// Secondo giro (215b). Senza «Aggiorna stanotte» (controllo degli aggiornamenti spento) il ritorno prenotato ha il suo
// riquadro nella pagina Aggiornamenti, senza la sezione dell'aggiornamento.
func TestAggiornamentiRitornoSenzaControllo(t *testing.T) {
	st := statoPieno()
	st.Disponibile = ""
	st.Prenotazione = ritornoAttivo()
	d := dipendenzePerAggiornamenti(t)
	d.Aggiornamenti = &paginaFinta{st: st}
	d.RitornoNotte = &ritornoFinto{}
	corpo := titolareDentro(t, mustInterna(t, d)).vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "senza controllo", corpo, `id="updates-rollback-night-booked"`, `id="updates-rollback-night-cancel"`)
	nonContiene(t, "senza controllo", corpo, `id="updates-night-title"`, `id="updates-night-book"`)
}

// «Aggiorna stanotte» e il suo «Annulla» con il ritorno prenotato: ErrAltraOperazione in parole, senza errore nel
// registro.
func TestAggiornaStanotteConIlRitornoPrenotato(t *testing.T) {
	var reg bytes.Buffer
	d := dipendenzePerAggiornamenti(t)
	d.Registro = slog.New(slog.NewTextHandler(&reg, nil))
	d.Aggiornamenti = &paginaFinta{st: statoPieno()}
	d.Prenotazione = &prenotazioneFinta{err: prenotazione.ErrAltraOperazione}
	tit := titolareDentro(t, mustInterna(t, d))
	tit.vai("GET", rottaAggiornamentiProva, nil, nil)
	tit.vai("POST", rottaStanotteProva, url.Values{"_csrf_token": {tit.token}, "versione": {"1.6.0"}}, nil)
	contiene(t, "prenota", tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo, "annulla prima il ritorno")
	tit.vai("POST", rottaStanotteProva+"/annulla", url.Values{"_csrf_token": {tit.token}}, nil)
	contiene(t, "annulla", tit.vai("GET", rottaAggiornamentiProva, nil, nil).corpo, "annulla prima il ritorno")
	if strings.Contains(reg.String(), "level=ERROR") {
		t.Fatalf("registro:\n%s", reg.String())
	}
}

// Terzo giro: il testo del ritorno cambiato non parla di conteggi confrontati.
func TestTestoRitornoCambiato(t *testing.T) {
	if strings.Contains(msgRitornoNonDisfacibile, "conteggi") {
		t.Fatalf("%q", msgRitornoNonDisfacibile)
	}
}

// Terzo giro: un «Aggiorna stanotte» ancora valido si vede sempre nella pagina Aggiornamenti, anche senza versione
// pronta (controllo spento) e con il ritorno offerto: con l'annullamento se serve offre la prenotazione, senza se no.
func TestAggiornamentoPrenotatoSempreVisibile(t *testing.T) {
	st := statoPieno()
	st.Disponibile = ""
	st.Prenotazione = aggiornamentoAttivo()
	for _, c := range []struct {
		nome        string
		prenotaz    PrenotazioneNotte
		annullabile bool
	}{{"con la prenotazione", &prenotazioneFinta{}, true}, {"senza la prenotazione", nil, false}} {
		t.Run(c.nome, func(t *testing.T) {
			d := dipendenzePerAggiornamenti(t)
			d.Aggiornamenti = &paginaFinta{st: st}
			d.Prenotazione = c.prenotaz
			d.RitornoNotte = &ritornoFinto{}
			corpo := titolareDentro(t, mustInterna(t, d)).vai("GET", rottaAggiornamentiProva, nil, nil).corpo
			contiene(t, c.nome, corpo, `id="updates-night-booked"`, "1.6.0")
			nonContiene(t, c.nome, corpo, `id="updates-night-book"`)
			if ha := strings.Contains(corpo, `id="updates-night-cancel"`); ha != c.annullabile {
				t.Fatalf("annulla %v", ha)
			}
		})
	}
}

// Quarto giro (M21): senza RitornoNotte il riquadro del ritorno prenotato si vede ma senza il suo annullamento.
func TestRitornoSenzaDipendenzaNonAnnullabile(t *testing.T) {
	st := statoPieno()
	st.Disponibile = ""
	st.Prenotazione = ritornoAttivo()
	v := vistaNotte(st, false, false, martediPromemoria)
	if v == nil || v.Ritorno == nil || v.Ritorno.Annullabile {
		t.Fatalf("%+v", v)
	}
	d := dipendenzePerAggiornamenti(t)
	d.Aggiornamenti = &paginaFinta{st: st}
	corpo := titolareDentro(t, mustInterna(t, d)).vai("GET", rottaAggiornamentiProva, nil, nil).corpo
	contiene(t, "senza dipendenza", corpo, `id="updates-rollback-night-booked"`)
	nonContiene(t, "senza dipendenza", corpo, `action="`+rottaRitornoAnnullaProva+`"`, `id="updates-rollback-night-cancel"`)
}
