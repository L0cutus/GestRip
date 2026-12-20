package web

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// facciaConAggiornamento è la faccia interna di facciaBackup con il controllo degli aggiornamenti finto.
func facciaConAggiornamento(t *testing.T, a AggiornamentoPronto) http.Handler {
	t.Helper()
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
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
