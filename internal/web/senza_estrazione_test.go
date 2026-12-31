package web

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// estrazioneFinta è EstrazioneLocale con la risposta scritta dal test.
type estrazioneFinta struct{ ferma bool }

func (e *estrazioneFinta) NonDisponibile() bool { return e.ferma }

const (
	idBannerSenzaEstrazione    = `id="extraction-unavailable"`
	testoBannerSenzaEstrazione = "<p>⚠ L'estrazione automatica dai dettati non è disponibile. Il resto di GestRip funziona. Chiama chi ti aiuta con GestRip.</p>"
)

// senzaBanner: la risposta è quella attesa (stato e un pezzo della pagina) e non ha il banner.
func senzaBanner(t *testing.T, nome string, r risposta, codice int, pagina string) {
	t.Helper()
	if r.codice != codice {
		t.Errorf("%s: %d, atteso %d", nome, r.codice, codice)
	}
	contiene(t, nome, r.corpo, pagina)
	nonContiene(t, nome, r.corpo, idBannerSenzaEstrazione)
}

// inventario: RIP-H-54, OPS-08
// Il banner dell'estrazione senza il suo programma (slice 260, D-255): solo il titolare, una riga, sulle pagine interne;
// mai al dipendente né a chi non è entrato, e sparisce quando l'estrazione torna o se non c'è niente da dire.
func TestBannerSenzaEstrazione(t *testing.T) {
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
	e := &estrazioneFinta{ferma: true}
	dd.EstrazioneLocale = e
	hi := mustInterna(t, dd)
	tit := titolareDentro(t, hi)
	for _, p := range []string{"/", "/settings/utenti", "/audit"} {
		r := tit.vai("GET", p, nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", p, r.codice)
		}
		contiene(t, "titolare "+p, r.corpo, idBannerSenzaEstrazione, testoBannerSenzaEstrazione)
	}
	dip := dipendenteDentro(t, hi)
	for _, p := range []string{"/", "/nuova"} {
		senzaBanner(t, "dipendente "+p, dip.vai("GET", p, nil, nil), 200, `action="/logout"`)
	}
	// Chi non è entrato: la pagina di accesso e, sulla faccia pubblica, l'informativa.
	senzaBanner(t, "anonimo", nuovoBrowser(t, hi).vai("GET", "/login", nil, nil), 200, "Accesso laboratorio")
	pub, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	senzaBanner(t, "faccia pubblica", nuovoBrowser(t, pub).vai("GET", "/privacy", nil, nil), 200, "<h1>Informativa sul trattamento dei dati personali dei clienti</h1>")
	e.ferma = false
	senzaBanner(t, "estrazione tornata", tit.vai("GET", "/", nil, nil), 200, `action="/logout"`)
	dd.EstrazioneLocale = nil
	senzaBanner(t, "programma al suo posto", titolareDentro(t, mustInterna(t, dd)).vai("GET", "/", nil, nil), 200, `action="/logout"`)
}
