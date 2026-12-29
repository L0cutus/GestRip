package web

import (
	"testing"
	"time"
)

// Casi di bordo della pagina «Aggiornamenti» (slice 216b) trovati con i mutanti.

// Ogni conto delle copie sta al suo posto e un solo file in comune si dice; i giorni dell'avviso sono quelli della
// pulizia; la data di cancellazione è quella di Roma anche a cavallo della mezzanotte UTC.
func TestPaginaAggiornamentiBordi(t *testing.T) {
	st := statoPieno()
	st.Spazio.CopieMigrazione = Occupato{Voci: 1, Byte: 1 << 20, Condivisi: 1}
	st.Spazio.MessiDaParte[0].Cancellazione = time.Date(2026, 12, 30, 23, 30, 0, 0, time.UTC)
	r := titolareDentro(t, facciaAggiornamenti(t, &paginaFinta{st: st})).vai("GET", rottaAggiornamentiProva, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "pagina", r.corpo,
		`id="updates-copies-swap">2 copie, 3,0 MB, più 2 file in comune con altri file (non occupano spazio in più)<`,
		`id="updates-copies-migration">1 copia, 1,0 MB, più 1 file in comune con altri file (non occupano spazio in più)<`,
		"si cancella il 31/12/2026",
		"non prima del 10/03/2027 (l&#39;avviso arriva 10 giorni prima)")
	nonContiene(t, "pagina", r.corpo, "si cancella il 30/12/2026")
}

// I testi di «nessun gruppo» e della pagina non disponibile, non solo i loro id.
func TestPaginaAggiornamentiTestiVuoti(t *testing.T) {
	st := statoPieno()
	st.Spazio.MessiDaParte = nil
	r := titolareDentro(t, facciaAggiornamenti(t, &paginaFinta{st: st})).vai("GET", rottaAggiornamentiProva, nil, nil)
	contiene(t, "pagina", r.corpo, `id="updates-set-aside-none" class="sotto">Nessuno.</p>`)
	r = titolareDentro(t, facciaAggiornamenti(t, nil)).vai("GET", rottaAggiornamentiProva, nil, nil)
	contiene(t, "non disponibile", r.corpo, `id="updates-unavailable" class="sotto">Su questa copia lo stato degli aggiornamenti non si guarda da qui: chiedi a chi ti aiuta con GestRip.</p>`)
}
