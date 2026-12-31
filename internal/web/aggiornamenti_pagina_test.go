package web

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// La pagina «Aggiornamenti» (aggiornamenti_pagina.go, slice 216b, D-226): solo il titolare, in sola lettura,
// calcolata solo quando la si apre.

const rottaAggiornamentiProva = "/settings/aggiornamenti"

// paginaFinta dà sempre lo stesso stato, conta le chiamate e ricorda il contesto.
type paginaFinta struct {
	st       StatoAggiornamenti
	chiamate int
	ctx      context.Context
}

func (f *paginaFinta) Stato(ctx context.Context) StatoAggiornamenti {
	f.chiamate++
	f.ctx = ctx
	return f.st
}

// statoPieno: la 1.5.0 dopo un aggiornamento da disfare, una versione nuova pronta, due gruppi messi da parte (uno
// già avvisato, uno no) e uno senza data.
func statoPieno() StatoAggiornamenti {
	return StatoAggiornamenti{Versione: "1.5.0", Canale: "stabile", IndirizzoImpostato: true,
		UltimoControllo: &ControlloFatto{Quando: time.Date(2026, 12, 16, 11, 3, 0, 0, time.UTC), Esito: "fatto, versione nuova trovata"},
		Disponibile:     "1.6.0", CanaleDisponibile: "stabile",
		Giornale: UltimaOperazione{Operazione: "aggiornamento", Da: "1.4.0", A: "1.5.0", Quando: time.Date(2026, 12, 15, 21, 10, 0, 0, time.UTC), Esito: "riuscita"},
		Stato:    UltimaOperazione{Operazione: "aggiornamento", Da: "1.4.0", A: "1.5.0", Quando: time.Date(2026, 12, 15, 21, 8, 0, 0, time.UTC), Esito: "riuscito"},
		Versioni: []string{"1.3.0", "1.4.0", "1.5.0"}, Corrente: "1.5.0",
		Spazio: SpazioAggiornamenti{CopieScambio: Occupato{Voci: 2, Byte: 3 << 20, Condivisi: 2}, CopieMigrazione: Occupato{Voci: 1, Byte: 1 << 20},
			Regole: &RegolePulizia{CopieDaTenere: 4, GiorniConservazione: 60, GiorniAvviso: 10, Fascia: "fra le 07:00 e le 19:59"},
			MessiDaParte: []GruppoMessoDaParte{
				{MessaDaParte: MessaDaParte{Cosa: "messi-da-parte/20261001-101500-00112233445566778899aabbccddeeff", Versione: "1.3.0",
					Cancellazione: time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC), NonPrima: time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC)},
					Occupato: Occupato{Byte: 5 << 20, Condivisi: 40}},
				{MessaDaParte: MessaDaParte{Cosa: "gestrip.db.dopo-ffeeddccbbaa99887766554433221100-20261210T210000Z",
					NonPrima: time.Date(2027, 3, 10, 21, 0, 0, 0, time.UTC)}, Occupato: Occupato{Byte: 2 << 20}},
				{MessaDaParte: MessaDaParte{Cosa: "messi-da-parte/20261211-090000-aabbccddeeff00112233445566778899"}, Occupato: Occupato{Byte: 1 << 20}},
			}},
		DaDisfare: true}
}

func facciaAggiornamenti(t *testing.T, p PaginaAggiornamenti) http.Handler {
	t.Helper()
	d := dipendenzePerAggiornamenti(t)
	d.Aggiornamenti = p
	return mustInterna(t, d)
}

// inventario: OPS-20
// Il titolare vede versione, canale, server solo «impostato», controllo, ultimo controllo, versione nuova, ultimo esito
// del giornale e dello stato dell'aiutante, versioni tenute con la corrente, spazio di copie e messi da parte con la
// data di cancellazione, il link al torna-indietro. Niente pulsanti né moduli; lo stato si calcola solo aprendo la
// pagina, con il contesto della richiesta; la scheda «Aggiornamenti» è aperta.
func TestPaginaAggiornamenti(t *testing.T) {
	f := &paginaFinta{st: statoPieno()}
	h := facciaAggiornamenti(t, f)
	tit := titolareDentro(t, h)
	tit.vai("GET", "/", nil, nil)
	tit.vai("GET", "/settings/backup", nil, nil)
	if f.chiamate != 0 {
		t.Fatalf("stato calcolato fuori dalla pagina: %d", f.chiamate)
	}
	r := tit.vai("GET", rottaAggiornamentiProva, nil, nil)
	if r.codice != 200 || f.chiamate != 1 {
		t.Fatalf("pagina: %d, chiamate %d", r.codice, f.chiamate)
	}
	if f.ctx == nil || f.ctx.Value(http.ServerContextKey) == nil {
		t.Fatal("lo stato non usa il contesto della richiesta")
	}
	contiene(t, "pagina", r.corpo, "<h1>Aggiornamenti</h1>",
		`id="updates-version">1.5.0<`, `id="updates-channel">stabile<`, `id="updates-server">impostato<`,
		`id="updates-check">acceso<`, `id="updates-last-check">16/12/2026 alle 12:03: fatto, versione nuova trovata<`,
		`id="updates-available">`, "1.6.0 (canale stabile)", "già scaricata e controllata",
		`id="updates-journal">`, "aggiornamento da 1.4.0 a 1.5.0", "15/12/2026 alle 22:10", "riuscita",
		`id="updates-state">`, "15/12/2026 alle 22:08", "riuscito",
		`id="updates-releases">1.3.0, 1.4.0, 1.5.0 (quella in uso)<`,
		`id="updates-copies-swap">`, "2 copie", "3,0 MB", `id="updates-copies-migration">`, "1 copia", "1,0 MB",
		html.EscapeString("messi-da-parte/20261001-101500-00112233445566778899aabbccddeeff"), "della versione 1.3.0", "5,0 MB",
		"40 file in comune con altri file (non occupano spazio in più)", "2 file in comune con altri file", "si cancella il 30/12/2026",
		"gestrip.db.dopo-ffeeddccbbaa99887766554433221100-20261210T210000Z", "non prima del 10/03/2027",
		"messi-da-parte/20261211-090000-aabbccddeeff00112233445566778899",
		"data non ancora calcolata: la pulizia passa ogni giorno fra le 07:00 e le 19:59",
		"Le copie si tengono le ultime 4", "i dati messi da parte 60 giorni, con un avviso 10 giorni prima",
		`<a id="updates-rollback" href="/settings/aggiornamenti/torna-indietro">`,
		`id="settings-tab-aggiornamenti" href="/settings/aggiornamenti" aria-current="page"`,
		"Da qui si guarda soltanto")
	nonContiene(t, "pagina", r.corpo, `id="updates-unavailable"`, "per ora non si cancella da solo", "pulizia automatica qui è spenta",
		"ultime 3", "90 giorni", `id="updates-rollback-problem"`)
	// Nessun modulo né pulsante nel contenuto della pagina (il guscio ha i suoi).
	_, corpo, _ := strings.Cut(r.corpo, "<h1>Aggiornamenti</h1>")
	corpo, _, _ = strings.Cut(corpo, "</main>")
	nonContiene(t, "contenuto", corpo, "<form", "<button", "<input")
	// Nessuna azione: una POST non arriva allo stato.
	if r := tit.vai("POST", rottaAggiornamentiProva, url.Values{"_csrf_token": {tit.token}}, nil); r.codice == 200 || f.chiamate != 1 {
		t.Errorf("POST: %d, chiamate %d", r.codice, f.chiamate)
	}
	// Il dipendente non la apre.
	dip := dipendenteDentro(t, h)
	if r := dip.vai("GET", rottaAggiornamentiProva, nil, nil); !redirectA(r, "/") || f.chiamate != 1 {
		t.Errorf("dipendente: %d %q, chiamate %d", r.codice, r.location, f.chiamate)
	}
}

// Server non impostato e controllo spento con il motivo; nessun controllo ancora fatto, nessuna versione nuova,
// giornale e stato vuoti, nessun aggiornamento da disfare (niente link): mai un 500.
func TestPaginaAggiornamentiVuota(t *testing.T) {
	st := StatoAggiornamenti{Versione: "1.5.0", Canale: "stabile", ControlloSpento: "manca l'indirizzo del server degli aggiornamenti",
		Giornale: UltimaOperazione{Nessuna: true}, Stato: UltimaOperazione{Nessuna: true}, Versioni: []string{"1.5.0"}, Corrente: "1.5.0",
		Spazio: SpazioAggiornamenti{MessiDaParte: []GruppoMessoDaParte{{MessaDaParte: MessaDaParte{Cosa: "messi-da-parte/20261211-090000-aabbccddeeff00112233445566778899"}}}}}
	r := titolareDentro(t, facciaAggiornamenti(t, &paginaFinta{st: st})).vai("GET", rottaAggiornamentiProva, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "pagina", r.corpo, `id="updates-server">non impostato<`,
		`id="updates-check">spento: manca l&#39;indirizzo del server degli aggiornamenti<`,
		`id="updates-last-check">non ancora fatto da quando GestRip è partito<`, `id="updates-available">nessuna<`,
		`id="updates-journal">nessuna operazione registrata<`, `id="updates-state">nessuno scambio registrato<`,
		`id="updates-releases">1.5.0 (quella in uso)<`, "0 copie", "nessuna data di cancellazione: per ora non si cancella da solo",
		"pulizia automatica qui è spenta")
	nonContiene(t, "pagina", r.corpo, `id="updates-rollback"`, "si tengono le ultime", "data non ancora calcolata", "in comune con altri file")
}

// Una parte che non si legge (o il cui tempo è scaduto) dice il suo messaggio; il resto si vede.
func TestPaginaAggiornamentiPartiMancanti(t *testing.T) {
	st := statoPieno()
	st.Giornale = UltimaOperazione{Problema: "il giornale delle operazioni non si legge"}
	st.Stato = UltimaOperazione{Problema: "la lettura ci ha messo troppo"}
	st.Versioni, st.VersioniProblema = nil, "le versioni installate non si leggono"
	st.Spazio = SpazioAggiornamenti{Problema: "il conto dello spazio ci ha messo troppo"}
	st.DaDisfare, st.DaDisfareProblema = false, "non controllato: tempo scaduto"
	r := titolareDentro(t, facciaAggiornamenti(t, &paginaFinta{st: st})).vai("GET", rottaAggiornamentiProva, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "pagina", r.corpo, `id="updates-journal">il giornale delle operazioni non si legge<`,
		`id="updates-state">la lettura ci ha messo troppo<`, `id="updates-releases">le versioni installate non si leggono<`,
		`id="updates-space-problem"`, "il conto dello spazio ci ha messo troppo", `id="updates-version">1.5.0<`, "1.6.0",
		`id="updates-rollback-problem"`, "Torna alla versione di prima: non controllato: tempo scaduto")
	nonContiene(t, "pagina", r.corpo, `id="updates-copies-swap"`, `id="updates-rollback"`)
}

// Senza la dipendenza: la pagina risponde senza errori e dice che qui non si guarda.
func TestPaginaAggiornamentiSenzaDipendenza(t *testing.T) {
	r := titolareDentro(t, facciaAggiornamenti(t, nil)).vai("GET", rottaAggiornamentiProva, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "pagina", r.corpo, `id="updates-unavailable"`)
}

// I banner dell'aggiornamento pronto e dei dati messi da parte portano alla pagina; la sottopagina del torna-indietro
// apre la scheda «Aggiornamenti», non più «Backup».
func TestBannerPortanoAllaPaginaAggiornamenti(t *testing.T) {
	d := dipendenzePerAggiornamenti(t)
	d.Aggiornamento = &aggiornamentoFinto{versione: "1.6.0", canale: "stabile", pronto: true}
	d.MessiDaParte = messiFinti{}
	d.Aggiornamenti = &paginaFinta{st: statoPieno()}
	d.TornaIndietro = &tornaFinto{ap: anteprimaPiena()}
	tit := titolareDentro(t, mustInterna(t, d))
	r := tit.vai("GET", "/", nil, nil)
	contiene(t, "banner", r.corpo, idBannerAggiornamento, idBannerMessi)
	if n := strings.Count(r.corpo, `href="/settings/aggiornamenti"`); n != 2 {
		t.Errorf("link alla pagina nei banner: %d", n)
	}
	r = tit.vai("GET", rottaTornaIndietroProva, nil, nil)
	contiene(t, "torna-indietro", r.corpo, `id="settings-tab-aggiornamenti" href="/settings/aggiornamenti" aria-current="page"`)
	nonContiene(t, "torna-indietro", r.corpo, `id="settings-tab-backup" href="/settings/backup" aria-current="page"`)
}

// dipendenzePerAggiornamenti sono le dipendenze della faccia interna con un database vero e l'orologio finto.
func dipendenzePerAggiornamenti(t *testing.T) Dipendenze {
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
	return dd
}

// Senza gruppi messi da parte: «Nessuno».
func TestPaginaAggiornamentiSenzaGruppi(t *testing.T) {
	st := statoPieno()
	st.Spazio.MessiDaParte = nil
	r := titolareDentro(t, facciaAggiornamenti(t, &paginaFinta{st: st})).vai("GET", rottaAggiornamentiProva, nil, nil)
	contiene(t, "pagina", r.corpo, `id="updates-set-aside-none"`)
}

// Il giornale risolto a mano (slice 223): «Risolta a mano dal tecnico il …» con l'ora del negozio, e l'operazione di
// prima se si sa; mai «operazione senza nome».
func TestOperazioneRisoltaAMano(t *testing.T) {
	q := time.Date(2026, 12, 17, 21, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		u      UltimaOperazione
		voluto string
	}{
		{UltimaOperazione{RisoltaAMano: true, Quando: q}, "Risolta a mano da chi ti aiuta con GestRip il 17/12/2026 alle 22:30"},
		{UltimaOperazione{RisoltaAMano: true, Quando: q, Operazione: "aggiornamento", Da: "1.4.0", A: "1.5.0"},
			"Risolta a mano da chi ti aiuta con GestRip il 17/12/2026 alle 22:30 (era: aggiornamento da 1.4.0 a 1.5.0)"},
	} {
		if g := operazione(c.u, "nessuna"); g != c.voluto {
			t.Errorf("%q, voluto %q", g, c.voluto)
		}
	}
}

// Uno stato ricostruito a mano non ha un'operazione: la riga comincia dalla data (slice 289a).
func TestOperazioneSenzaNome(t *testing.T) {
	q := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	if s := operazione(UltimaOperazione{Quando: q, Esito: "sistemato"}, "nessuna"); s != quando(q)+": sistemato" {
		t.Errorf("%q", s)
	}
}
