package web

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// Slice 265 (D-261): la conferma dice la sera dell'istante preso da serve con i lucchetti in mano, non promette
// «stasera» se le 23:00 di quell'istante sono già passate, e con lo stato incerto non dice «non riuscita».

// La sera della conferma: presa è l'istante scritto nella prenotazione, adesso quello della conferma ("" a cavallo).
func TestQuandoPrenotata(t *testing.T) {
	roma := func(g, h, m, s int) time.Time { return time.Date(2026, 12, g, h, m, s, 0, clock.Roma) }
	for _, c := range []struct {
		presa, adesso time.Time
		dice          string
	}{
		{roma(15, 10, 0, 0), roma(15, 10, 0, 1), "stasera"},
		{roma(15, 22, 59, 58), roma(15, 22, 59, 59), "stasera"},
		{roma(15, 22, 59, 59), roma(15, 23, 0, 0).Add(-time.Nanosecond), "stasera"},
		{roma(15, 22, 59, 59), roma(15, 23, 0, 0), ""},
		{roma(15, 22, 59, 59), roma(15, 23, 0, 5), ""},
		{roma(15, 22, 59, 59), roma(16, 0, 0, 1), ""},
		{roma(15, 23, 0, 0), roma(15, 23, 0, 1), "domani sera"},
		{roma(15, 23, 0, 1), roma(15, 22, 59, 59), "domani sera"}, // orologio corretto di due secondi
		{roma(15, 23, 59, 59), roma(16, 0, 0, 1), "stasera"},      // passata la mezzanotte la sera dopo è «stasera»
		{roma(15, 23, 59, 59), roma(16, 23, 0, 0), ""},
		{roma(16, 0, 0, 0), roma(16, 0, 0, 1), "stasera"},
		{roma(31, 23, 30, 0), roma(31, 23, 30, 1), "domani sera"},
	} {
		if q := quandoPrenotata(c.presa, c.adesso); q != c.dice {
			t.Errorf("presa %v, adesso %v: %q, attesa %q", c.presa, c.adesso, q, c.dice)
		}
	}
}

// operazioneNotte è una delle due pagine con il suo finto di serve.
type operazioneNotte struct {
	nome, pagina, prenota, annulla string
	valori                         url.Values
	cosa                           string
	// faccia apre la pagina con il finto che dà presa ed err, e porta l'orologio a poi prima di rispondere.
	faccia func(t *testing.T, reg *slog.Logger, presa, poi time.Time, err error) *browser
}

func operazioniNotte() []operazioneNotte {
	return []operazioneNotte{
		{"aggiornamento", rottaAggiornamentiProva, rottaStanotteProva, rottaAnnullaProva,
			url.Values{"versione": {"1.6.0"}}, "Aggiornamento alla versione 1.6.0 prenotato",
			func(t *testing.T, reg *slog.Logger, presa, poi time.Time, err error) *browser {
				d := dipendenzePerAggiornamenti(t)
				d.Registro = reg
				d.Aggiornamenti = &paginaFinta{st: statoPieno()}
				d.Prenotazione = &prenotazioneFinta{err: err, presa: presa, dopo: func() { d.Orologio.(*clock.Finto).Imposta(poi) }}
				return titolareDentro(t, mustInterna(t, d))
			}},
		{"ritorno", rottaTornaIndietroProva, rottaRitornoProva, rottaRitornoAnnullaProva,
			url.Values{"parola": {"TORNA-INDIETRO"}, "riferimento": {riferimentoProva}, "di_prima": {"1.4.0"}},
			"Ritorno alla versione 1.4.0 prenotato",
			func(t *testing.T, reg *slog.Logger, presa, poi time.Time, err error) *browser {
				d := dipendenzePerAggiornamenti(t)
				d.Registro = reg
				d.TornaIndietro = &tornaFinto{ap: anteprimaPiena()}
				d.RitornoNotte = &ritornoFinto{err: err, presa: presa, dopo: func() { d.Orologio.(*clock.Finto).Imposta(poi) }}
				return titolareDentro(t, mustInterna(t, d))
			}},
	}
}

// manda fa il POST della rotta con il token e dà la pagina dopo.
func (o operazioneNotte) manda(t *testing.T, tit *browser, rotta string) string {
	t.Helper()
	tit.vai("GET", o.pagina, nil, nil)
	v := url.Values{"_csrf_token": {tit.token}}
	for k, x := range o.valori {
		v[k] = x
	}
	if r := tit.vai("POST", rotta, v, nil); !redirectA(r, o.pagina) {
		t.Fatalf("%s: %d %q", o.nome, r.codice, r.location)
	}
	return tit.vai("GET", o.pagina, nil, nil).corpo
}

func TestConfermaConLIstanteDiServe(t *testing.T) {
	alle23 := time.Date(2026, 11, 17, 23, 0, 0, 0, clock.Roma)
	const (
		solita = " per %s alle 23:00. Lascia il PC acceso stanotte: se è spento"
		cavall = " proprio mentre passavano le 23:00: può partire già stasera, se no parte domani sera alle 23:00. " +
			"Lascia il PC acceso tutte e due le sere."
	)
	for _, o := range operazioniNotte() {
		for _, c := range []struct {
			nome       string
			presa, poi time.Time
			dice, non  string
		}{
			{"prima", alle23.Add(-2 * time.Second), alle23.Add(-time.Second), fmt.Sprintf(solita, "stasera"), "tutte e due le sere"},
			{"a cavallo", alle23.Add(-time.Second), alle23.Add(time.Second), cavall, "prenotato per"},
			{"dopo", alle23, alle23.Add(time.Second), fmt.Sprintf(solita, "domani sera"), "tutte e due le sere"},
		} {
			t.Run(o.nome+" "+c.nome, func(t *testing.T) {
				corpo := o.manda(t, o.faccia(t, nessunRegistro, c.presa, c.poi, nil), o.prenota)
				contiene(t, c.nome, corpo, o.cosa+c.dice)
				nonContiene(t, c.nome, corpo, c.non)
			})
		}
	}
}

// Stato incerto, per prenota e annulla delle due operazioni: la pagina dice di rileggere, mai «non riuscita» né
// «prenotato» o «annullata»; il dettaglio sta solo nel registro. Vale anche se fra le cause c'è un altro rifiuto.
func TestStatoIncerto(t *testing.T) {
	err := fmt.Errorf("%w: disco finto rotto: %w", prenotazione.ErrStatoIncerto, prenotazione.ErrIlleggibile)
	for _, o := range operazioniNotte() {
		for nome, rotta := range map[string]string{"prenota": o.prenota, "annulla": o.annulla} {
			t.Run(o.nome+" "+nome, func(t *testing.T) {
				var reg bytes.Buffer
				tit := o.faccia(t, slog.New(slog.NewTextHandler(&reg, nil)), martediPromemoria, martediPromemoria, err)
				corpo := o.manda(t, tit, rotta)
				contiene(t, nome, corpo, "Non è sicuro se la prenotazione è cambiata o no: ricarica la pagina e guarda che cosa "+
					"risulta prenotato. Se non è quello che vuoi, prenota o annulla di nuovo; se succede ancora chiedi a chi ti aiuta con GestRip.")
				nonContiene(t, nome, corpo, "non riuscit", "disco finto", "non si legge", o.cosa, "annullata", "annullato")
				if !strings.Contains(reg.String(), "level=ERROR") || !strings.Contains(reg.String(), "disco finto rotto") {
					t.Fatalf("registro:\n%s", reg.String())
				}
			})
		}
	}
}
