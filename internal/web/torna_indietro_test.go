package web

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// La pagina «Torna alla versione di prima» (torna_indietro.go, slice 215a, D-228): solo il titolare, in sola lettura,
// calcolata solo quando la si apre.

const rottaTornaIndietroProva = "/settings/aggiornamenti/torna-indietro"

// tornaFinto dà sempre la stessa anteprima e conta le chiamate.
type tornaFinto struct {
	ap       tornaindietro.Anteprima
	chiamate int
}

func (f *tornaFinto) Anteprima(context.Context) tornaindietro.Anteprima {
	f.chiamate++
	return f.ap
}

// anteprimaPiena: un aggiornamento da disfare iniziato martedì 15/12/2026 alle 22:00 di Roma, negozio chiuso.
// riferimentoProva è l'id dell'aggiornamento da disfare dell'anteprima di prova.
const riferimentoProva = "0123456789abcdef0123456789abcdef"

func anteprimaPiena() tornaindietro.Anteprima {
	return tornaindietro.Anteprima{Adesso: "1.5.0", DiPrima: "1.4.0", Riferimento: riferimentoProva, Iniziato: time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC),
		MessiDaParte: "/var/lib/gestrip/messi-da-parte",
		Perdite: tornaindietro.Perdite{Voci: []tornaindietro.Voce{{Cosa: "buste", Adesso: 1205, Prima: 1200},
			{Cosa: "vendite", Adesso: 40, Prima: 38}, {Cosa: "foto", Adesso: 3000, Prima: 3000}, {Cosa: "clienti", Adesso: 9, Prima: 10}},
			EventiDopo: 27},
		Finestra: aggiorna.Finestra{Si: true, Motivo: "fuori dalle fasce di apertura di martedì"},
		Comando:  "gestrip torna-indietro -conferma TORNA-INDIETRO"}
}

// facciaTornaIndietro è la faccia interna con l'anteprima data (nil: senza la dipendenza).
func facciaTornaIndietro(t *testing.T, ti TornaIndietro) http.Handler {
	t.Helper()
	h, _ := facciaTornaIndietroConDB(t, ti)
	return h
}

// facciaTornaIndietroConDB è facciaTornaIndietro che dà anche il database (per contare le righe del registro).
func facciaTornaIndietroConDB(t *testing.T, ti TornaIndietro) (http.Handler, *db.DB) {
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
	dd.TornaIndietro = ti
	return mustInterna(t, dd), d
}

// inventario: OPS-20, OPS-21
// Il titolare vede versioni, inizio dell'aggiornamento, cosa si perde per tipo con i conteggi, gli eventi, la cartella
// prevista (ora e codice non ancora noti), gli avvisi della D-171, la finestra e il comando per il tecnico. Niente
// pulsante né parola di conferma (215b). L'anteprima si calcola solo aprendo la pagina.
func TestPaginaTornaIndietro(t *testing.T) {
	f := &tornaFinto{ap: anteprimaPiena()}
	h, d := facciaTornaIndietroConDB(t, f)
	tit := titolareDentro(t, h)
	tit.vai("GET", "/", nil, nil)
	tit.vai("GET", "/settings/backup", nil, nil)
	if f.chiamate != 0 {
		t.Fatalf("anteprima calcolata fuori dalla pagina: %d", f.chiamate)
	}
	righeAudit := func() int {
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	primaAudit := righeAudit()
	r := tit.vai("GET", rottaTornaIndietroProva, nil, nil)
	if r.codice != 200 || f.chiamate != 1 {
		t.Fatalf("pagina: %d, chiamate %d", r.codice, f.chiamate)
	}
	// T6: aprire la pagina non scrive righe nel registro delle attività.
	if dopo := righeAudit(); dopo != primaAudit {
		t.Errorf("righe del registro: prima %d, dopo %d", primaAudit, dopo)
	}
	contiene(t, "pagina", r.corpo, "Torna alla versione di prima", `id="rollback-now">1.5.0<`, `id="rollback-previous">1.4.0<`,
		"15/12/2026 alle 22:00",
		// Slice 287: sul telefono le quattro colonne stanno nel riquadro, e sotto i 390 pixel scorrono lì dentro.
		`<div class="tabella-scorrevole"><table class="backup-tabella">`, `<th scope="col">Prima</th>`,
		`<th scope="row">buste</th><td>1205</td><td>1200</td><td>5 in più</td>`,
		`<th scope="row">vendite</th><td>40</td><td>38</td><td>2 in più</td>`,
		`<th scope="row">foto</th><td>3000</td><td>3000</td><td>nessuna differenza</td>`,
		`<th scope="row">clienti</th><td>9</td><td>10</td><td>1 in meno</td>`,
		`id="rollback-events">27<`,
		"non si buttano: vengono messi da parte", "chi ti aiuta con GestRip li può recuperare",
		"/var/lib/gestrip/messi-da-parte/", "AAAAMMGG-hhmmss-",
		"tutti, titolare compreso, devono rifare il login",
		"I link dati a clienti e artigiani dopo il 15/12/2026 alle 22:00 non funzioneranno più",
		"almeno "+aggiorna.TestoDurata(aggiorna.MargineApertura)+" prima dell'apertura",
		`id="rollback-window-yes"`, html.EscapeString("fuori dalle fasce di apertura di martedì"),
		`<code id="rollback-command">gestrip torna-indietro -conferma TORNA-INDIETRO</code>`)
	nonContiene(t, "pagina", r.corpo, `name="parola"`, `action="`+rottaTornaIndietroProva+`"`, `id="rollback-nothing"`,
		`id="rollback-counts-timeout"`, `id="rollback-counts-failed"`)
	// Nessuna azione: una POST non arriva all'anteprima.
	if r := tit.vai("POST", rottaTornaIndietroProva, url.Values{"_csrf_token": {tit.token}, "parola": {"TORNA-INDIETRO"}}, nil); r.codice == 200 ||
		f.chiamate != 1 {
		t.Errorf("POST: %d, chiamate %d", r.codice, f.chiamate)
	}
	// Il dipendente non la apre.
	dip := dipendenteDentro(t, h)
	if r := dip.vai("GET", rottaTornaIndietroProva, nil, nil); !redirectA(r, "/") || f.chiamate != 1 {
		t.Errorf("dipendente: %d %q, chiamate %d", r.codice, r.location, f.chiamate)
	}
}

// Fuori dalla finestra: il motivo e da quando si potrà.
func TestPaginaTornaIndietroFuoriFinestra(t *testing.T) {
	ap := anteprimaPiena()
	ap.Finestra = aggiorna.Finestra{Motivo: "il negozio apre mercoledì alle 06:30, fra meno di 2 ore e 5 minuti",
		Apre: time.Date(2026, 12, 16, 6, 30, 0, 0, clock.Roma), Dalle: time.Date(2026, 12, 16, 21, 0, 0, 0, clock.Roma)}
	r := titolareDentro(t, facciaTornaIndietro(t, &tornaFinto{ap: ap})).vai("GET", rottaTornaIndietroProva, nil, nil)
	contiene(t, "pagina", r.corpo, `id="rollback-window-no"`, "il negozio apre mercoledì alle 06:30, fra meno di 2 ore e 5 minuti",
		"Si potrà fare dalle 21:00 di mercoledì 16/12")
	nonContiene(t, "pagina", r.corpo, `id="rollback-window-yes"`)
}

// Conteggi scaduti, non riusciti o con la copia cambiata durante la lettura (slice 223): la pagina lo dice e mostra
// il resto.
func TestPaginaTornaIndietroConteggiMancanti(t *testing.T) {
	for _, c := range []struct {
		stato tornaindietro.Conteggi
		id    string
	}{{tornaindietro.ConteggiScaduti, `id="rollback-counts-timeout"`}, {tornaindietro.ConteggiNonRiusciti, `id="rollback-counts-failed"`},
		{tornaindietro.ConteggiCopiaCambiata, `id="rollback-counts-changed"`}} {
		ap := anteprimaPiena()
		ap.Perdite, ap.Conteggi = tornaindietro.Perdite{}, c.stato
		r := titolareDentro(t, facciaTornaIndietro(t, &tornaFinto{ap: ap})).vai("GET", rottaTornaIndietroProva, nil, nil)
		if r.codice != 200 {
			t.Fatalf("%d", r.codice)
		}
		contiene(t, c.id, r.corpo, c.id, `id="rollback-previous">1.4.0<`, `id="rollback-command"`, "rifare il login")
		nonContiene(t, c.id, r.corpo, `id="rollback-events"`)
		if c.stato == tornaindietro.ConteggiCopiaCambiata {
			contiene(t, c.id, r.corpo, "cambiata durante la lettura")
		}
	}
}

// Niente da disfare: un messaggio chiaro con il motivo, nessun 500, niente conteggi né comando.
func TestPaginaTornaIndietroNienteDaDisfare(t *testing.T) {
	ap := tornaindietro.Anteprima{Adesso: "1.5.0", Niente: "la copia del database di prima dell'aggiornamento non c'è"}
	r := titolareDentro(t, facciaTornaIndietro(t, &tornaFinto{ap: ap})).vai("GET", rottaTornaIndietroProva, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "pagina", r.corpo, `id="rollback-nothing"`, "Adesso non c'è un aggiornamento da disfare",
		html.EscapeString("la copia del database di prima dell'aggiornamento non c'è"), `id="rollback-now">1.5.0<`)
	nonContiene(t, "pagina", r.corpo, `id="rollback-command"`, `id="rollback-events"`, `id="rollback-previous"`)
}

// Senza la dipendenza (copia isolata): la pagina risponde senza errori e dice che qui non si guarda.
func TestPaginaTornaIndietroSenzaDipendenza(t *testing.T) {
	r := titolareDentro(t, facciaTornaIndietro(t, nil)).vai("GET", rottaTornaIndietroProva, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "pagina", r.corpo, `id="rollback-unavailable"`)
	nonContiene(t, "pagina", r.corpo, `id="rollback-command"`)
}

// Il margine scritto nella pagina viene da aggiorna.MargineApertura, non è fisso nel modello.
func TestPaginaTornaIndietroMargineDalCodice(t *testing.T) {
	if d := datiDelTornaIndietro(anteprimaPiena()); d.Margine != aggiorna.TestoDurata(aggiorna.MargineApertura) {
		t.Fatalf("margine %q", d.Margine)
	}
}

// Testi chiave della pagina che il primo test non guarda: l'inizio dell'aggiornamento nei dati, l'avviso del backup
// prima del ritorno, «si guarda soltanto» e la scheda Aggiornamenti segnata come aperta (slice 216b; prima Backup).
func TestPaginaTornaIndietroTestiChiave(t *testing.T) {
	r := titolareDentro(t, facciaTornaIndietro(t, &tornaFinto{ap: anteprimaPiena()})).vai("GET", rottaTornaIndietroProva, nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "pagina", r.corpo, `id="rollback-started">15/12/2026 alle 22:00<`,
		"Prima del ritorno si fa un backup verificato sulla chiavetta",
		"Da qui si guarda soltanto: non cambia niente.",
		`id="settings-tab-aggiornamenti" href="/settings/aggiornamenti" aria-current="page"`)
}

// tornaColContesto ricorda il contesto con cui la pagina chiede l'anteprima.
type tornaColContesto struct{ ctx context.Context }

func (f *tornaColContesto) Anteprima(ctx context.Context) tornaindietro.Anteprima {
	f.ctx = ctx
	return anteprimaPiena()
}

// L'anteprima si calcola con il contesto della richiesta (si ferma se il titolare chiude la pagina), non con uno
// sganciato.
func TestPaginaTornaIndietroContestoDellaRichiesta(t *testing.T) {
	f := &tornaColContesto{}
	if r := titolareDentro(t, facciaTornaIndietro(t, f)).vai("GET", rottaTornaIndietroProva, nil, nil); r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	if f.ctx == nil || f.ctx.Value(http.ServerContextKey) == nil {
		t.Fatalf("contesto %v: non è quello della richiesta", f.ctx)
	}
}
