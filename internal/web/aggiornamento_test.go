package web

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// facciaConAggiornamento è la faccia interna di facciaBackup con il controllo degli aggiornamenti finto.
func facciaConAggiornamento(t *testing.T, a AggiornamentoPronto) http.Handler {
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
	dd.Aggiornamento = a
	return mustInterna(t, dd)
}

// aggiornamentoFinto è la versione pronta del controllo degli aggiornamenti (slice 213), scritta dal test.
type aggiornamentoFinto struct {
	versione, canale string
	pronto           bool
}

func (a *aggiornamentoFinto) Pronto() (string, string, bool) { return a.versione, a.canale, a.pronto }

const idBannerAggiornamento = `id="update-ready"`

// Il banner «c'è un aggiornamento» (slice 213, D-223): solo il titolare, su ogni pagina interna, con versione e canale,
// in HTML semplice (si vede anche senza JavaScript); mai al dipendente, mai senza una versione pronta.
func TestBannerAggiornamento(t *testing.T) {
	a := &aggiornamentoFinto{versione: "1.3.0", canale: "stabile", pronto: true}
	hi := facciaConAggiornamento(t, a)
	tit := titolareDentro(t, hi)
	for _, p := range []string{"/", "/settings/utenti", "/audit"} {
		r := tit.vai("GET", p, nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", p, r.codice)
		}
		contiene(t, "titolare "+p, r.corpo, idBannerAggiornamento, `aria-labelledby="update-ready-title"`, "1.3.0", "canale stabile")
	}
	dip := dipendenteDentro(t, hi)
	for _, p := range []string{"/", "/nuova"} {
		nonContiene(t, "dipendente "+p, dip.vai("GET", p, nil, nil).corpo, idBannerAggiornamento, "1.3.0")
	}
	a.pronto = false
	nonContiene(t, "senza versione pronta", tit.vai("GET", "/", nil, nil).corpo, idBannerAggiornamento)
	a.pronto, a.versione, a.canale = true, "1.4.0-beta.2", "beta"
	contiene(t, "beta", tit.vai("GET", "/", nil, nil).corpo, idBannerAggiornamento, "1.4.0-beta.2", "canale beta")
}

// messiFinti sono i dati messi da parte in scadenza della pulizia (slice 216a): la voce c'è dal momento dal in poi
// (la pulizia la dà dal 76° giorno, internal/pulizia).
type messiFinti struct{ dal time.Time }

func (m messiFinti) InScadenza(adesso time.Time) []MessaDaParte {
	if adesso.Before(m.dal) {
		return nil
	}
	return []MessaDaParte{{Cosa: "messi-da-parte/20261001-101500-00112233445566778899aabbccddeeff", Versione: "1.3.0",
		Cancellazione: time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC)}}
}

const idBannerMessi = `id="set-aside-expiring"`

// Il banner dei dati messi da parte in scadenza (slice 216a, D-226): solo il titolare, con l'ora della faccia (la
// pulizia decide dal 76° giorno), con cartella, versione e data; nessun pulsante «tieni ancora».
func TestBannerMessiDaParte(t *testing.T) {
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
	dd.MessiDaParte = messiFinti{dal: martediPromemoria.Add(time.Hour)}
	hi := mustInterna(t, dd)
	tit := titolareDentro(t, hi)
	nonContiene(t, "prima", tit.vai("GET", "/", nil, nil).corpo, idBannerMessi)
	o.Sposta(time.Hour)
	for _, p := range []string{"/", "/audit"} {
		r := tit.vai("GET", p, nil, nil)
		contiene(t, "titolare "+p, r.corpo, idBannerMessi, "della versione 1.3.0",
			"messi-da-parte/20261001-101500-00112233445566778899aabbccddeeff", "cancellati il 30/12/2026",
			"chiama chi ti aiuta con GestRip prima del 30/12/2026")
		nonContiene(t, "pulsante "+p, r.corpo, "tieni ancora")
	}
	dip := dipendenteDentro(t, hi)
	nonContiene(t, "dipendente", dip.vai("GET", "/", nil, nil).corpo, idBannerMessi)
}

// messiFissi dà sempre le stesse voci.
type messiFissi []MessaDaParte

func (m messiFissi) InScadenza(time.Time) []MessaDaParte { return m }

// Slice 216a: la data del banner è il giorno di Roma (non quello UTC) e senza versione la frase non la nomina.
func TestBannerMessiDaParteGiornoDiRomaSenzaVersione(t *testing.T) {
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
	dd.MessiDaParte = messiFissi{{Cosa: "gestrip.db.dopo-00112233445566778899aabbccddeeff-20261001T101500Z",
		Cancellazione: time.Date(2026, 12, 29, 23, 30, 0, 0, time.UTC)}}
	tit := titolareDentro(t, mustInterna(t, dd))
	r := tit.vai("GET", "/", nil, nil).corpo
	contiene(t, "giorno di Roma", r, idBannerMessi, "cancellati il 30/12/2026")
	nonContiene(t, "senza versione", r, "I dati della versione")
}
