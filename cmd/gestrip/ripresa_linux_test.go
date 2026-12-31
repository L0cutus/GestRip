//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
)

const (
	idRipresa    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	idRipresaAlt = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type provaRipresa struct {
	db, dati, stato string
	l               *luoghiRipresa
	o               *clock.Finto
}

// nuovaRipresa: un'operazione interrotta da 1.4.0 ad arrivo, con current sulla versione data.
func nuovaRipresa(t *testing.T, operazione, arrivo, current string) *provaRipresa {
	t.Helper()
	base := t.TempDir()
	p := &provaRipresa{dati: filepath.Join(base, "dati"), stato: filepath.Join(base, "stato", "stato.json"),
		o: clock.NuovoFinto(time.Date(2026, 12, 28, 22, 0, 0, 0, time.UTC))}
	p.db = filepath.Join(p.dati, "gestrip.db")
	p.l = &luoghiRipresa{radice: filepath.Join(base, "opt"), richieste: filepath.Join(p.dati, "scambio"),
		segno: filepath.Join(base, "stato", scambio.NomeRipresa), accensione: func() (string, error) { return "prima", nil }, integro: db.Integro}
	for _, d := range []string{p.dati, p.l.richieste, filepath.Dir(p.stato), filepath.Join(p.l.radice, "releases", current)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("releases/"+current, filepath.Join(p.l.radice, "current")); err != nil {
		t.Fatal(err)
	}
	must(t, os.WriteFile(p.db, []byte("database finto"), 0o600))
	l, err := giornale.Prendi(p.dati)
	if err != nil {
		t.Fatal(err)
	}
	passi := passiAggiornamento
	if operazione == operazioneTornaIndietro {
		passi = passiTornaIndietro
	}
	op, err := giornale.IniziaConId(l, p.o, operazione, "1.4.0", arrivo, idRipresa, passi)
	if err == nil {
		err = op.Passo(len(passi)) // dove lo lascia l'aiutante
	}
	if err := errors.Join(err, l.Rilascia()); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *provaRipresa) esito(t *testing.T, sc aggiorna.Scambio) {
	t.Helper()
	sc.Quando = p.o.Adesso()
	if err := aggiorna.RegistraScambio(p.stato, sc); err != nil {
		t.Fatal(err)
	}
}

func (p *provaRipresa) avvia(programma string) string {
	var b bytes.Buffer
	riprendiAllAvvio(context.Background(), p.db, &b, programma, p.stato, p.l, p.o)
	return b.String()
}

func (p *provaRipresa) richiesta(t *testing.T) *scambio.Richiesta {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p.l.richieste, scambio.NomeRichiesta))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(p.dati, giornale.NomeLucchettoServe)); err != nil {
		t.Errorf("richiesta senza il lucchetto di serve, l'aiutante la rifiuterebbe: %v", err)
	}
	r, err := scambio.DecodificaRichiesta(b)
	if err != nil {
		t.Fatal(err)
	}
	return &r
}

// Ogni esito finale con current sulle due versioni: si chiude solo dove l'esito dice, e serve poi parte.
func TestRipresaServeChiude(t *testing.T) {
	const torna = operazioneTornaIndietro
	for _, c := range []struct {
		operazione, arrivo, esito, current string
		voluto                             giornale.Stato
		testo                              string // vuoto: non si chiude; «chiede»: un ritorno forse da finire (slice 276)
	}{
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoRiuscito, "1.5.0", giornale.Riuscita, "già finito bene"},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoRiuscito, "1.4.0", giornale.Interrotta, ""},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoRitornato, "1.4.0", giornale.FallitaConRitorno, "già tornato"},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoRitornato, "1.5.0", giornale.Interrotta, ""},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoFallitoPrima, "1.4.0", giornale.FallitaConRitorno, "non sono stati toccati"},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoFallitoPrima, "1.5.0", giornale.Interrotta, ""},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoRitornoInCorso, "1.4.0", giornale.Interrotta, "chiede"},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoRitornoInCorso, "1.5.0", giornale.Interrotta, ""},
		{torna, "1.3.0", aggiorna.EsitoRientroInCorso, "1.3.0", giornale.Interrotta, ""},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoRientrato, "1.4.0", giornale.Interrotta, ""},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoDatiInMovimento, "1.4.0", giornale.Interrotta, "chiede"},
		{operazioneAggiornamento, "1.5.0", aggiorna.EsitoDatiInMovimento, "1.5.0", giornale.Interrotta, "chiede"},
		{torna, "1.3.0", aggiorna.EsitoDatiInMovimento, "1.3.0", giornale.Interrotta, ""},
		{torna, "1.3.0", aggiorna.EsitoDatiInMovimento, "1.4.0", giornale.Interrotta, "chiede"},
		{torna, "1.3.0", aggiorna.EsitoRitornoInCorso, "1.3.0", giornale.Interrotta, "chiede"},
		{torna, "1.3.0", aggiorna.EsitoRitornoInCorso, "1.4.0", giornale.Interrotta, ""},
		{torna, "1.3.0", aggiorna.EsitoRitornato, "1.3.0", giornale.Riuscita, "già finito bene"},
		{torna, "1.3.0", aggiorna.EsitoRitornato, "1.4.0", giornale.Interrotta, ""},
		{torna, "1.3.0", aggiorna.EsitoRientrato, "1.4.0", giornale.FallitaConRitorno, "serve chi ti aiuta con GestRip"},
		{torna, "1.3.0", aggiorna.EsitoRientrato, "1.3.0", giornale.Interrotta, ""},
		{torna, "1.3.0", aggiorna.EsitoFallitoPrima, "1.4.0", giornale.FallitaConRitorno, "non sono stati toccati"},
		{torna, "1.3.0", aggiorna.EsitoRientroInCorso, "1.4.0", giornale.Interrotta, ""},
		{torna, "1.3.0", aggiorna.EsitoRiuscito, "1.3.0", giornale.Interrotta, ""},
	} {
		t.Run(c.operazione+" "+c.esito+" "+c.current, func(t *testing.T) {
			p := nuovaRipresa(t, c.operazione, c.arrivo, c.current)
			sc := aggiorna.Scambio{Esito: c.esito, Id: idRipresa, Da: "1.4.0", A: c.arrivo}
			if c.operazione == torna {
				sc.Riferimento = idRipresaAlt
			}
			if c.esito == aggiorna.EsitoDatiInMovimento {
				sc.DatiNuovi = "/x/y"
			}
			p.esito(t, sc)
			avvisi := p.avvia(c.current)
			let := giornale.Leggi(p.dati)
			if let.Stato != c.voluto || (p.richiesta(t) != nil) != (c.testo == "chiede") {
				t.Fatalf("giornale %v, richiesta %v\n%s", let.Stato, p.richiesta(t), avvisi)
			}
			err := controllaGiornaleCon(p.db, &bytes.Buffer{}, c.current, p.stato)
			if (err == nil) != (c.voluto != giornale.Interrotta) {
				t.Errorf("serve parte: %v", err)
			}
			if c.testo == "" || c.testo == "chiede" {
				return
			}
			if u := ultimaDelGiornale(p.dati); !strings.Contains(u.Esito, inizioRichiusa) || !strings.Contains(u.Esito, c.testo) {
				t.Errorf("pagina: %q", u.Esito)
			}
			// Un altro avvio non cambia più niente.
			prima, _ := os.ReadFile(let.Percorso)
			if a := p.avvia(c.current); a != "" {
				t.Errorf("secondo avvio: %s", a)
			}
			if dopo, _ := os.ReadFile(let.Percorso); !bytes.Equal(prima, dopo) {
				t.Error("secondo avvio: giornale riscritto")
			}
		})
	}
}

func TestRipresaServeChiede(t *testing.T) {
	scambioDi := func(esito, id, dati string) aggiorna.Scambio {
		return aggiorna.Scambio{Esito: esito, Id: id, Da: "1.4.0", A: "1.5.0", DatiNuovi: dati}
	}
	for _, c := range []struct {
		nome               string
		current, programma string
		stato              *aggiorna.Scambio
		chiede             bool
	}{
		{"niente nello stato", "1.4.0", "1.4.0", nil, true},
		{"stato di un'altra operazione", "1.4.0", "1.4.0", new(scambioDi(aggiorna.EsitoFallito, idRipresaAlt, "")), true},
		{"fallito pulito", "1.4.0", "1.4.0", new(scambioDi(aggiorna.EsitoFallito, idRipresa, "")), true},
		{"fallito con dati da parte", "1.4.0", "1.4.0", new(scambioDi(aggiorna.EsitoFallito, idRipresa, "/x/y")), false},
		{"ritorno in corso", "1.4.0", "1.4.0", new(scambioDi(aggiorna.EsitoRitornoInCorso, idRipresa, "/x/y")), true},
		{"dati in movimento", "1.4.0", "1.4.0", new(scambioDi(aggiorna.EsitoDatiInMovimento, idRipresa, "/x/y")), true},
		{"nuova in prova", "1.5.0", "1.5.0", nil, true},
		{"nuova in prova, stato di un'altra", "1.5.0", "1.5.0", new(scambioDi(aggiorna.EsitoFallito, idRipresaAlt, "")), true},
		{"nuova, dati in movimento", "1.5.0", "1.5.0", new(scambioDi(aggiorna.EsitoDatiInMovimento, idRipresa, "/x/y")), true},
		{"nuova, fallito", "1.5.0", "1.5.0", new(scambioDi(aggiorna.EsitoFallito, idRipresa, "")), false},
		{"nuova, ritorno in corso", "1.5.0", "1.5.0", new(scambioDi(aggiorna.EsitoRitornoInCorso, idRipresa, "/x/y")), false},
		{"programma che non è current", "1.4.0", "1.5.0", nil, false},
		// Slice 283: con la partenza solo «cambio-in-corso» può voler dire «database mai toccato» (D-285).
		{"cambio in corso", "1.4.0", "1.4.0", new(scambioDi(aggiorna.EsitoCambioInCorso, idRipresa, "")), true},
		{"prova in corso con current sulla partenza", "1.4.0", "1.4.0", new(scambioDi(aggiorna.EsitoProvaInCorso, idRipresa, "")), false},
		{"nuova, cambio in corso", "1.5.0", "1.5.0", new(scambioDi(aggiorna.EsitoCambioInCorso, idRipresa, "")), true},
		{"nuova, prova in corso", "1.5.0", "1.5.0", new(scambioDi(aggiorna.EsitoProvaInCorso, idRipresa, "")), true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", c.current)
			if c.stato != nil {
				p.esito(t, *c.stato)
			}
			avvisi := p.avvia(c.programma)
			r := p.richiesta(t)
			if (r != nil) != c.chiede || (r != nil && *r != scambio.Richiesta{Tipo: scambio.TipoRiprendi, Id: idRipresa}) {
				t.Fatalf("richiesta %+v\n%s", r, avvisi)
			}
			if s := giornale.Leggi(p.dati).Stato; s != giornale.Interrotta {
				t.Errorf("giornale %v", s)
			}
			if err := controllaGiornaleCon(p.db, &bytes.Buffer{}, c.programma, p.stato); err == nil {
				t.Error("serve parte prima del controllo dell'aiutante")
			}
		})
	}
}

// Un torna-indietro fermato con «dati-in-movimento» (slice 274) può non aver ancora spostato niente, o aver già rimesso il
// database di prima (slice 276): lo guarda l'aiutante.
func TestRipresaServeChiedeConDatiInMovimento(t *testing.T) {
	p := nuovaRipresa(t, operazioneTornaIndietro, "1.3.0", "1.4.0")
	p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: idRipresa, Da: "1.4.0", A: "1.3.0", DatiNuovi: "/x/y",
		Riferimento: idRipresaAlt})
	avvisi := p.avvia("1.4.0")
	if r := p.richiesta(t); r == nil || *r != (scambio.Richiesta{Tipo: scambio.TipoRiprendi, Id: idRipresa}) {
		t.Fatalf("richiesta %+v\n%s", r, avvisi)
	}
	if err := controllaGiornaleCon(p.db, &bytes.Buffer{}, "1.4.0", p.stato); err == nil {
		t.Error("serve parte prima del controllo dell'aiutante")
	}
}

func TestRipresaServeNonInsiste(t *testing.T) {
	// Una richiesta già presente resta com'è, byte per byte.
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	file := filepath.Join(p.l.richieste, scambio.NomeRichiesta)
	if err := os.WriteFile(file, []byte("di un altro"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.avvia("1.4.0")
	if b, _ := os.ReadFile(file); string(b) != "di un altro" {
		t.Errorf("richiesta sovrascritta: %s", b)
	}
	// Già provato in questa accensione: niente; alla prossima sì.
	p = nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	if err := os.WriteFile(p.l.segno, []byte(`{"id":"`+idRipresa+`","accensione":"prima"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.avvia("1.4.0"); p.richiesta(t) != nil {
		t.Error("chiesto due volte nella stessa accensione")
	}
	p.l.accensione = func() (string, error) { return "seconda", nil }
	if p.avvia("1.4.0"); p.richiesta(t) == nil {
		t.Error("non chiesto alla nuova accensione")
	}
	// Un serve su un'altra cartella non parla con l'aiutante.
	if luoghiDellaMacchina(p.db) != nil || luoghiDellaMacchina(dbDiDefault) == nil {
		t.Error("luoghi della macchina")
	}
}

// La nuova è in prova solo all'ultimo passo di un aggiornamento.
func TestRipresaProvaDaFinire(t *testing.T) {
	for passo := 0; passo <= len(passiAggiornamento)+1; passo++ {
		r := &giornale.Registrazione{Operazione: operazioneAggiornamento, Da: "1.4.0", A: "1.5.0", Passi: passiAggiornamento, Passo: passo}
		if provaDaFinire(r, "1.5.0") != (passo == len(passiAggiornamento)) || provaDaFinire(r, "1.4.0") {
			t.Errorf("passo %d", passo)
		}
	}
	p := nuovaRipresa(t, operazioneTornaIndietro, "1.3.0", "1.3.0")
	if avvisi := p.avvia("1.3.0"); p.richiesta(t) != nil {
		t.Errorf("chiesto per un torna-indietro: %s", avvisi)
	}
}

// La nuova in prova segna che si apre prima di aprire le porte; se non ci riesce non si apre. Fuori dalla prova non scrive niente.
func TestServeSegnaCheSiApre(t *testing.T) {
	occupata, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer func() { _ = occupata.Close() }()
	senzaLuoghi := false
	prova := func(operazione, da, arrivo string, rompi func(aperta string), interna string) (string, error) {
		p := nuovaRipresa(t, operazione, arrivo, arrivo)
		must(t, os.Remove(p.db)) // serve ne crea uno vero
		if da == "" {
			must(t, os.Remove(filepath.Join(p.dati, giornale.NomeGiornale)))
		} else { // comando e aiutante vivi, come nel giro normale
			l, err := giornale.Prendi(p.dati)
			must(t, err)
			defer func() { _ = l.Rilascia() }()
			la, err := giornale.PrendiAggiornamento(p.dati)
			must(t, err)
			defer func() { _ = la.Rilascia() }()
		}
		if operazione == operazioneTornaIndietro {
			p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoRitornoInCorso, Id: idRipresa, Da: "1.4.0", A: arrivo, DatiNuovi: "/x/y", Riferimento: idRipresaAlt})
		}
		aperta := filepath.Join(p.dati, scambio.NomeAperta)
		if rompi != nil {
			rompi(aperta)
		}
		ctx, ferma := context.WithTimeout(t.Context(), time.Minute)
		defer ferma()
		o := opzioniServe{DB: p.db, Interna: interna, Pubblica: "127.0.0.1:0", SenzaVolumeCifrato: true, SenzaLavoriAutomatici: true, avvisi: io.Discard,
			versione: arrivo, fileStatoScambio: p.stato, ripresa: p.l, effimere: &apparecchio.Intervallo{}}
		if senzaLuoghi {
			collegamento := filepath.Join(t.TempDir(), "x")
			must(t, os.Symlink(p.dati, collegamento))
			o.DB, o.ripresa = filepath.Join(collegamento, "gestrip.db"), nil
		}
		partita := false
		err := serve(ctx, o, func(net.Addr, net.Addr) { partita = true; ferma() })
		if partita != (rompi == nil && interna == "127.0.0.1:0") {
			t.Errorf("%s verso %s: partita %v, %v", operazione, arrivo, partita, err)
		}
		b, errB := os.ReadFile(aperta)
		if errB != nil && !errors.Is(errB, fs.ErrNotExist) && rompi == nil {
			t.Error(errB)
		}
		return string(b), err
	}
	// Un database che non è quello della macchina (luoghiDellaMacchina dà nil), detto con un collegamento: il segno c'è lo stesso.
	senzaLuoghi = true
	if b, err := prova(operazioneAggiornamento, "1.4.0", "1.5.0", nil, "127.0.0.1:0"); !strings.Contains(b, idRipresa) || err != nil {
		t.Errorf("con un collegamento nel percorso: %q %v", b, err)
	}
	senzaLuoghi = false
	const voluto = `{"id":"` + idRipresa + `"}` + "\n"
	if b, err := prova(operazioneAggiornamento, "1.4.0", "1.5.0", nil, "127.0.0.1:0"); b != voluto || err != nil {
		t.Errorf("in prova: %q %v", b, err)
	}
	if b, err := prova(operazioneAggiornamento, "1.4.0", "1.5.0", nil, occupata.Addr().String()); b != voluto || err == nil {
		t.Errorf("il segno viene dopo le porte: %q %v", b, err)
	}
	if _, err := prova(operazioneAggiornamento, "1.4.0", "1.5.0", func(f string) { must(t, os.Mkdir(f, 0o700)) }, "127.0.0.1:0"); err == nil ||
		!strings.Contains(err.Error(), "è in prova") {
		t.Errorf("segno non scritto: %v", err)
	}
	if b, err := prova(operazioneAggiornamento, "", "1.5.0", nil, "127.0.0.1:0"); b != "" || err != nil {
		t.Errorf("avvio normale: %q %v", b, err)
	}
	if b, err := prova(operazioneTornaIndietro, "1.4.0", "1.3.0", nil, "127.0.0.1:0"); b != "" || err != nil {
		t.Errorf("torna-indietro: %q %v", b, err)
	}
}

// La prenotazione rimasta da un blackout subito dopo l'inizio decade, così non riparte da sola la notte dopo.
func TestRipresaPrenotazioneDecade(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
	file := prenotazione.Percorso(p.dati)
	if err := prenotazione.Scrivi(file, prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: "1.5.0",
		SHA256: strings.Repeat("a", 64), Utente: "titolare@example.invalid", Quando: p.o.Adesso().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	// Finché non si riesce a farla decadere, il giornale resta fermo.
	vera := scriviPrenotazione
	t.Cleanup(func() { scriviPrenotazione = vera })
	scriviPrenotazione = func(string, prenotazione.Prenotazione) error { return errors.New("disco finto") }
	p.avvia("1.4.0")
	if s := giornale.Leggi(p.dati).Stato; s != giornale.Interrotta {
		t.Errorf("chiuso con la prenotazione ancora attiva: %v", s)
	}
	scriviPrenotazione = vera
	avvisi := p.avvia("1.4.0")
	q, presente, err := prenotazione.Leggi(file)
	if err != nil || !presente || q.Attiva() {
		t.Errorf("prenotazione ancora attiva: %+v %v %v\n%s", q, presente, err, avvisi)
	}
	if s := giornale.Leggi(p.dati).Stato; s != giornale.FallitaConRitorno {
		t.Errorf("giornale %v", s)
	}
}

// Un esito finale che non corrisponde al giornale in un campo solo non chiude niente.
func TestRipresaEsitoIncoerente(t *testing.T) {
	const torna = operazioneTornaIndietro
	for _, c := range []struct {
		nome, operazione, arrivo, current string
		sc                                aggiorna.Scambio
	}{
		{"arrivo diverso", operazioneAggiornamento, "1.5.0", "1.5.0", aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Da: "1.4.0", A: "1.6.0"}},
		{"partenza diversa", operazioneAggiornamento, "1.5.0", "1.5.0", aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Da: "1.3.0", A: "1.5.0"}},
		{"riferimento in un aggiornamento", operazioneAggiornamento, "1.5.0", "1.4.0",
			aggiorna.Scambio{Esito: aggiorna.EsitoRitornato, Da: "1.4.0", A: "1.5.0", Riferimento: idRipresaAlt}},
		{"torna-indietro senza riferimento", torna, "1.3.0", "1.4.0", aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Da: "1.4.0", A: "1.3.0"}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaRipresa(t, c.operazione, c.arrivo, c.current)
			c.sc.Id = idRipresa
			p.esito(t, c.sc)
			avvisi := p.avvia(c.current)
			if s := giornale.Leggi(p.dati).Stato; s != giornale.Interrotta || p.richiesta(t) != nil || !strings.Contains(avvisi, "non corrisponde") {
				t.Errorf("giornale %v\n%s", s, avvisi)
			}
		})
	}
}

// Con tutti e due i lucchetti tenuti da altri, una versione lanciata a mano che non è current non passa dall'eccezione della
// D-207; quella corrente sì, come nel giro normale. A giornale chiuso vale lo stesso (voce 74, slice 283): la nuova partita da fuori può
// svegliarsi dopo il ritorno, con il database di prima già al suo posto.
func TestRipresaVersioneFuoriPosto(t *testing.T) {
	const sbagliata = "questa è la versione 1.5.0, ma quella in uso è la 1.4.0: GestRip non parte, per non aprire i dati con la versione " +
		"sbagliata. Si avvia con «sudo systemctl start gestrip»"
	for _, c := range []struct {
		current string
		parte   bool
	}{{"1.4.0", false}, {"1.5.0", true}} {
		p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", c.current)
		controlla := func(quando string) {
			t.Helper()
			var avvisi bytes.Buffer
			err := versioneFuoriPosto(giornale.Leggi(p.dati), "1.5.0", p.l, &avvisi)
			if (err == nil) != c.parte || (err != nil && err.Error() != sbagliata) || avvisi.Len() != 0 {
				t.Errorf("%s, current %s: %v, avvisi %q", quando, c.current, err, avvisi.String())
			}
			if !c.parte { // anche serve intero, che chiama il controllo prima dell'eccezione e del database
				prima := fotografia(t, p.dati)
				err := avviaServe(t, opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: io.Discard, versione: "1.5.0",
					fileStatoScambio: p.stato, ripresa: p.l})
				if err == nil || err.Error() != sbagliata {
					t.Errorf("%s, serve: %v", quando, err)
				}
				if dopo := fotografia(t, p.dati); dopo != prima {
					t.Errorf("%s, dati cambiati:\n%s\n%s", quando, prima, dopo)
				}
			}
			if err := versioneFuoriPosto(giornale.Leggi(p.dati), "1.5.0", nil, io.Discard); err != nil {
				t.Errorf("%s, fuori dal database della macchina: %v", quando, err)
			}
		}
		lg, err := giornale.Prendi(p.dati)
		must(t, err)
		op, err := giornale.Riprendi(lg, p.o, giornale.Leggi(p.dati).Reg)
		must(t, err)
		la, err := giornale.PrendiAggiornamento(p.dati)
		must(t, err)
		if ok, _ := eccezioneDellAggiornamento(giornale.Leggi(p.dati), "1.5.0", p.stato); !ok {
			t.Fatal("la prova non arriva all'eccezione")
		}
		controlla("in corso")
		must(t, errors.Join(op.Fine(giornale.EsitoFallitaConRitorno, "x"), la.Rilascia(), lg.Rilascia()))
		controlla("finita")
		must(t, os.Remove(filepath.Join(p.dati, giornale.NomeGiornale)))
		controlla("senza giornale")
	}
}

// current che non c'è o non si legge: con un'operazione senza esito non si parte mai; a giornale chiuso si parte solo se non c'è, e
// con una riga negli avvisi (D-285). Un giornale che ferma da solo dice il suo motivo.
func TestVersioneInUsoNonLeggibile(t *testing.T) {
	for _, c := range []struct {
		nome    string
		current func(t *testing.T, file string)
		chiuso  bool
		parte   bool
	}{
		{"manca, giornale chiuso", func(*testing.T, string) {}, true, true},
		{"manca, senza esito", func(*testing.T, string) {}, false, false},
		{"non è un collegamento, giornale chiuso", func(t *testing.T, f string) { must(t, os.WriteFile(f, []byte("x"), 0o600)) }, true, false},
		{"punta altrove, giornale chiuso", func(t *testing.T, f string) { must(t, os.Symlink("altrove", f)) }, true, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			if c.chiuso {
				must(t, os.Remove(filepath.Join(p.dati, giornale.NomeGiornale)))
			}
			file := filepath.Join(p.l.radice, "current")
			must(t, os.Remove(file))
			c.current(t, file)
			var avvisi bytes.Buffer
			err := versioneFuoriPosto(giornale.Leggi(p.dati), "1.4.0", p.l, &avvisi)
			if c.parte {
				if err != nil || strings.Count(avvisi.String(), "\n") != 1 || !strings.Contains(avvisi.String(), "ATTENZIONE") {
					t.Errorf("%v, avvisi %q", err, avvisi.String())
				}
			} else if err == nil || !strings.HasPrefix(err.Error(), "la versione in uso non si legge: GestRip non parte: ") || avvisi.Len() != 0 {
				t.Errorf("%v, avvisi %q", err, avvisi.String())
			}
		})
	}
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	must(t, os.WriteFile(filepath.Join(p.dati, giornale.NomeGiornale), []byte("{"), 0o600))
	if err := versioneFuoriPosto(giornale.Leggi(p.dati), "1.5.0", p.l, io.Discard); err != nil {
		t.Errorf("giornale rovinato: %v", err)
	}
}

// Con il lucchetto dei download tenuto (gestrip notte) non si chiude se la prenotazione è di questa operazione; una diversa resta
// com'è e non trattiene niente.
func TestRipresaPrenotazioneDiUnAltraOperazione(t *testing.T) {
	for _, sua := range []bool{false, true} {
		p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
		p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
		file := prenotazione.Percorso(p.dati)
		versione, voluto := "1.6.0", giornale.FallitaConRitorno
		if sua {
			versione, voluto = "1.5.0", giornale.Interrotta
		}
		must(t, prenotazione.Scrivi(file, prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: versione,
			SHA256: strings.Repeat("a", 64), Utente: "titolare@example.invalid", Quando: p.o.Adesso().Add(-time.Hour)}))
		prima, err := os.ReadFile(file)
		must(t, err)
		ld, err := bloccaDownloadCreando(p.dati)
		must(t, err)
		p.avvia("1.4.0")
		dopo, err := os.ReadFile(file)
		must(t, err)
		if s := giornale.Leggi(p.dati).Stato; s != voluto || !bytes.Equal(prima, dopo) {
			t.Errorf("sua %v: giornale %v, prenotazione %s", sua, s, dopo)
		}
		must(t, ld.Close())
	}
}

// Un altro aggiornamento alla stessa versione finisce fra i primi controlli e i lucchetti: si rifiuta prima di iniziare il
// giornale, così la ripresa può credere sua la versione che trova in releases.
func TestAggiornaRicontrollaSottoILucchetti(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.a.controllaChiavetta = func(string, string) error {
		return os.MkdirAll(filepath.Join(p.radice, aggiorna.CartellaReleases, "1.5.0"), 0o755)
	}
	_, err := p.esegui()
	if s := giornale.Leggi(p.dati).Stato; err == nil || s != giornale.Nessuna || len(p.eventi) != 0 {
		t.Errorf("%v, giornale %v, %v", err, s, p.eventi)
	}
}

// Senza il database al suo posto l'esito già scritto non chiude niente: serve ne creerebbe uno vuoto.
func TestRipresaServeSenzaDatabase(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
	must(t, os.Remove(p.db))
	if a := p.avvia("1.5.0"); giornale.Leggi(p.dati).Stato != giornale.Interrotta {
		t.Errorf("chiuso: %s", a)
	}
}

// Il ritorno prenotato con la cartella dei download che manca: gestrip notte la creerebbe, quindi la crea e la blocca anche
// serve. Decade solo la prenotazione con lo stesso riferimento.
func TestRipresaPrenotazioneDelRitorno(t *testing.T) {
	for _, suo := range []bool{true, false} {
		p := nuovaRipresa(t, operazioneTornaIndietro, "1.3.0", "1.4.0")
		p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.3.0", Riferimento: idRipresaAlt})
		rif := idRipresaAlt
		if !suo {
			rif = strings.Repeat("c", 32)
		}
		file := prenotazione.Percorso(p.dati)
		must(t, prenotazione.Scrivi(file, prenotazione.Prenotazione{Operazione: prenotazione.OperazioneTornaIndietro, Riferimento: rif,
			Attuale: "1.4.0", DiPrima: "1.3.0", Utente: "titolare@example.invalid", Quando: p.o.Adesso().Add(-time.Hour)}))
		occupata := false
		vera := scriviPrenotazione
		t.Cleanup(func() { scriviPrenotazione = vera })
		scriviPrenotazione = func(f string, q prenotazione.Prenotazione) error {
			_, err := bloccaDownloadCreando(p.dati)
			occupata = errors.Is(err, prenotazione.ErrInUso)
			return vera(f, q)
		}
		p.avvia("1.4.0")
		q, _, err := prenotazione.Leggi(file)
		if err != nil || q.Attiva() == suo || occupata != suo || giornale.Leggi(p.dati).Stato != giornale.FallitaConRitorno {
			t.Errorf("suo %v: attiva %v, cartella bloccata %v, %v", suo, q.Attiva(), occupata, err)
		}
	}
}

// inventario: OPS-22
// Con un'operazione interrotta un comando nuovo si ferma prima di prendere il lucchetto dell'aggiornamento.
func TestAggiornaFermoPrimaDelSecondoLucchetto(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	l, err := giornale.Prendi(p.dati)
	must(t, err)
	_, err = giornale.IniziaConId(l, p.orologio, operazioneAggiornamento, "1.4.0", "1.5.0", idRipresa, passiAggiornamento)
	must(t, errors.Join(err, l.Rilascia()))
	_, err = p.esegui()
	var fermo *giornale.ErrFermo
	if !errors.As(err, &fermo) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(p.dati, giornale.NomeLucchettoAggiornamento)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("il lucchetto dell'aggiornamento è stato preso: %v", err)
	}
}

// Un «fallito» con la versione corrente incerta è «fallita senza ritorno» anche se adesso current è sulla partenza.
func TestAggiornaCurrentIncerto(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		registraEsito(t, p.fileStato, aggiorna.EsitoFallito, p.leggiRichiesta(t).Id, aggiorna.InizioCurrentIncerto+"disco rotto")
	}
	if _, err := p.esegui(); err == nil || giornale.Leggi(p.dati).Stato != giornale.FallitaSenzaRitorno {
		t.Errorf("%v, giornale %v", err, giornale.Leggi(p.dati).Stato)
	}
}

// Il disco che ha sbagliato una scrittura resta scritto nel giornale anche con un ritorno riuscito (slice 272); con la versione
// corrente incerta il torna-indietro è «fallita senza ritorno» dovunque punti current.
func TestTornaIndietroDiscoCheSbaglia(t *testing.T) {
	esito := func(e, messaggio, corrente string) (string, giornale.Lettura, error) {
		p := nuovaProvaTorna(t)
		p.aiutante = func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			p.scambia(t, corrente)
			if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: e, Id: idTorna, Da: "1.5.0", A: "1.4.0",
				Quando: oraChiusa, Messaggio: messaggio, DatiNuovi: datiMessiDiProva}); err != nil {
				t.Fatal(err)
			}
		}
		out, err := p.torna("TORNA-INDIETRO", true)
		return out, giornale.Leggi(p.dati), err
	}
	for _, nota := range []bool{true, false} {
		m := "fatto"
		if nota {
			m += "; ATTENZIONE: " + aggiorna.NotaDisco
		}
		out, let, err := esito(aggiorna.EsitoRitornato, m, "1.4.0")
		if err != nil || let.Stato != giornale.Riuscita || strings.Contains(let.Reg.Errore, aggiorna.NotaDisco) != nota ||
			strings.Contains(out, aggiorna.NotaDisco) != nota || (let.Reg.Errore != "") != nota {
			t.Errorf("nota %v: %v, %v %q\n%s", nota, err, let.Stato, let.Reg.Errore, out)
		}
	}
	for _, corrente := range []string{"1.4.0", "1.5.0"} {
		if _, let, err := esito(aggiorna.EsitoFallito, aggiorna.InizioCurrentIncerto+"disco", corrente); err == nil ||
			let.Stato != giornale.FallitaSenzaRitorno {
			t.Errorf("%s: %v, %v", corrente, err, let.Stato)
		}
	}
}

func TestTornaIndietroFermoPrimaDelSecondoLucchetto(t *testing.T) {
	p := nuovaProvaTorna(t)
	// L'operazione interrotta compare fra i primi controlli e i lucchetti.
	p.a.controllaChiavetta = func(string, string) error {
		l, err := giornale.Prendi(p.dati)
		if err != nil {
			return err
		}
		_, err = giornale.IniziaConId(l, p.orologio, operazioneAggiornamento, "1.4.0", "1.5.0", idRipresa, passiAggiornamento)
		_ = os.Remove(filepath.Join(p.dati, giornale.NomeLucchettoAggiornamento)) // quello dell'aggiornamento di prima
		return errors.Join(err, l.Rilascia())
	}
	_, err := p.torna("TORNA-INDIETRO", true)
	if giornale.Leggi(p.dati).Reg.Id != idRipresa {
		t.Fatal("la prova non arriva ai lucchetti")
	}
	if _, errL := os.Lstat(filepath.Join(p.dati, giornale.NomeLucchettoAggiornamento)); err == nil || !errors.Is(errL, fs.ErrNotExist) {
		t.Errorf("%v; lucchetto dell'aggiornamento: %v", err, errL)
	}
}

// Con «link/..» si guarda il database che poi si apre, non quello che il sistema troverebbe seguendo il link: se il vero
// manca l'operazione non si chiude.
func TestRipresaPercorsoRipulito(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
	altrove := t.TempDir()
	must(t, os.Mkdir(filepath.Join(altrove, "sotto"), 0o700))
	must(t, os.WriteFile(filepath.Join(altrove, "gestrip.db"), []byte("negozio finto"), 0o600))
	must(t, os.Symlink(filepath.Join(altrove, "sotto"), filepath.Join(p.dati, "link")))
	must(t, os.Remove(p.db))
	p.db = p.dati + "/link/../gestrip.db"
	avvisi := p.avvia("1.4.0")
	if s := giornale.Leggi(p.dati).Stato; s != giornale.Interrotta || !strings.Contains(avvisi, "il database non è al suo posto") {
		t.Errorf("giornale %v\n%s", s, avvisi)
	}
}

// Con la demo configurata serve non tocca il giornale né chiede niente all'aiutante, nemmeno se -db è quello del negozio;
// senza la demo, con gli stessi file, la ripresa lavora.
func TestDemoNonRiprende(t *testing.T) {
	for _, demo := range []bool{true, false} {
		for _, conEsito := range []bool{true, false} {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			if conEsito {
				p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
			}
			conf := filepath.Join(t.TempDir(), "apparecchio.conf")
			riga := "demo = no\n"
			if demo {
				riga = "demo = si\n"
			}
			must(t, os.WriteFile(conf, []byte(riga), 0o600))
			if err := avviaServe(t, opzioniServe{DB: p.db, Config: conf, SenzaVolumeCifrato: true, avvisi: &bytes.Buffer{}, versione: "1.4.0",
				fileStatoScambio: p.stato, ripresa: p.l}); err == nil {
				t.Fatal("serve è partito su un database finto")
			}
			toccato := giornale.Leggi(p.dati).Stato != giornale.Interrotta || p.richiesta(t) != nil
			if toccato == demo {
				t.Errorf("demo %v, esito %v: giornale o richiesta toccati = %v", demo, conEsito, toccato)
			}
		}
	}
}

// «I dati ci sono tutti» (C-142) esce solo da un «riuscito» della ripresa, senza niente messo da parte.
func TestRipresaFraseDatiTutti(t *testing.T) {
	buono := aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Messaggio: aggiorna.InizioProvaRipresa + "x"}
	r := &giornale.Registrazione{Operazione: operazioneAggiornamento, Da: "1.4.0", A: "1.5.0"}
	for nome, c := range map[string]struct {
		cambia         func(*aggiorna.Scambio)
		esce, rovinato bool
	}{
		"buono":               {cambia: func(*aggiorna.Scambio) {}, esce: true},
		"dati messi da parte": {cambia: func(s *aggiorna.Scambio) { s.DatiNuovi = "/x/y" }, esce: false},
		"tornato":             {cambia: func(s *aggiorna.Scambio) { s.Esito = aggiorna.EsitoRitornato }, esce: false},
		"fallito":             {cambia: func(s *aggiorna.Scambio) { s.Esito = aggiorna.EsitoFallito }, esce: false},
		"non controllato":     {cambia: func(*aggiorna.Scambio) {}, rovinato: true},
		"giro normale":        {cambia: func(s *aggiorna.Scambio) { s.Messaggio = "x" }, esce: false},
	} {
		s := buono
		c.cambia(&s)
		if f := fraseDiChiusura(r, s, chiusura{testo: "x"}, !c.rovinato); strings.Contains(f, "i dati ci sono tutti") != c.esce {
			t.Errorf("%s: %q", nome, f)
		}
	}
}

// Prima di dirlo serve controlla il database vero. Se è rovinato, o non si sa, chiude lo stesso con la frase di sempre e lo scrive nel registro.
func TestRipresaControllaIlDatabase(t *testing.T) {
	const tutti, sempre = "i dati ci sono tutti", "L'aggiornamento però era già finito bene: GestRip è alla versione 1.5.0."
	for nome, c := range map[string]struct {
		prepara        func(p *provaRipresa)
		voluta, avviso string
	}{
		"intero": {func(p *provaRipresa) {
			must(t, os.Remove(p.db))
			d, err := db.Apri(p.db)
			must(t, err)
			_, err = d.Migra(t.Context(), p.o)
			must(t, errors.Join(err, d.Chiudi()))
		}, tutti, ""},
		"rovinato":       {func(*provaRipresa) {}, sempre, "è rovinato, va controllato"}, // «database finto»
		"non eseguibile": {func(p *provaRipresa) { p.l.integro = func(context.Context, string) error { return errors.New("x") } }, sempre, "non so se è intero"},
		"troppo lento": {func(p *provaRipresa) {
			p.l.integro = func(ctx context.Context, _ string) error {
				if fine, ok := ctx.Deadline(); !ok || time.Until(fine) > tempoIntegro {
					t.Error("senza tempo massimo")
				}
				return context.DeadlineExceeded
			}
		}, sempre, "non so se è intero"},
	} {
		p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
		p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idRipresa, Da: "1.4.0", A: "1.5.0", Messaggio: aggiorna.InizioProvaRipresa + "x"})
		c.prepara(p)
		avvisi := p.avvia("1.5.0")
		let := giornale.Leggi(p.dati)
		if let.Stato != giornale.Riuscita || !strings.Contains(let.Reg.Errore, c.voluta) || (c.voluta != tutti && strings.Contains(let.Reg.Errore, tutti)) {
			t.Errorf("%s: %v %+v", nome, let.Stato, let.Reg)
		}
		if !strings.Contains(avvisi, c.avviso) || strings.Contains(avvisi, "database") != (c.avviso != "") {
			t.Errorf("%s: registro %q", nome, avvisi)
		}
	}
}

// Uno stop durante il controllo: il giornale resta com'è e si chiude al prossimo avvio. Per un giro normale il controllo non si fa.
func TestRipresaControlloFermato(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	sc := aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idRipresa, Da: "1.4.0", A: "1.5.0", Messaggio: aggiorna.InizioProvaRipresa + "x"}
	p.esito(t, sc)
	ctx, annulla := context.WithCancel(t.Context())
	defer annulla()
	p.l.integro = func(ctx context.Context, _ string) error { annulla(); return ctx.Err() }
	if !riprendiAllAvvio(ctx, p.db, io.Discard, "1.5.0", p.stato, p.l, p.o) || giornale.Leggi(p.dati).Stato != giornale.Interrotta {
		t.Errorf("giornale %v", giornale.Leggi(p.dati).Stato)
	}
	// Lo stesso da serve: esce come per ogni stop in avvio, senza errore.
	ctx, fermaServe := context.WithCancel(t.Context())
	defer fermaServe()
	p.l.integro = func(ctx context.Context, _ string) error { fermaServe(); return ctx.Err() }
	err := serve(ctx, opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: io.Discard, versione: "1.5.0", fileStatoScambio: p.stato, ripresa: p.l}, nil)
	if !errors.Is(err, errFermatoInAvvio) || giornale.Leggi(p.dati).Stato != giornale.Interrotta {
		t.Errorf("serve: %v", err)
	}
	sc.Messaggio = ""
	p.esito(t, sc)
	p.l.integro = func(context.Context, string) error { t.Error("controllato"); return nil }
	if p.avvia("1.5.0"); giornale.Leggi(p.dati).Stato != giornale.Riuscita {
		t.Error("non chiusa")
	}
}

// Le frasi di un ritorno finito dalla ripresa (slice 276; testi approvati con C-137, D-277), nella pagina «Aggiornamenti».
func TestRipresaFrasiDelRitorno(t *testing.T) {
	const aParte = " Quello che è stato scritto dopo non si vede più, ma è conservato a parte su questo computer per almeno 90 giorni: " +
		"se ti serve, chiama chi ti aiuta con GestRip. Tutti devono rifare l'accesso."
	const disco = " Il disco di questo computer ha sbagliato una scrittura. GestRip funziona, ma fai controllare il disco da chi ti aiuta con GestRip."
	for _, c := range []struct {
		operazione, arrivo, current, messaggio, voluta string
	}{
		{operazioneAggiornamento, "1.5.0", "1.5.0", aggiorna.InizioProvaRipresa + "x", "L'aggiornamento alla 1.5.0 si era interrotto, di " +
			"solito perché è mancata la corrente. Adesso è finito: GestRip è alla versione 1.5.0 e i dati ci sono tutti."},
		{operazioneAggiornamento, "1.5.0", "1.5.0", "x", inizioRichiusa + "L'aggiornamento però era già finito bene: GestRip è alla versione 1.5.0."},
		{operazioneAggiornamento, "1.5.0", "1.4.0", aggiorna.InizioAggiornamentoTornato + "x", "L'aggiornamento alla 1.5.0 si era interrotto, " +
			"di solito perché è mancata la corrente, e non è andato a buon fine. GestRip è tornato da solo alla versione 1.4.0, con " +
			"i dati di prima dell'aggiornamento iniziato il 28/12/2026 alle 23:00." + aParte},
		{operazioneAggiornamento, "1.5.0", "1.4.0", aggiorna.InizioRitornoRipreso + "x", "La versione nuova 1.5.0 non è partita bene, e mentre " +
			"GestRip tornava alla 1.4.0 si è interrotto tutto, di solito perché è mancata la corrente. Adesso il ritorno è finito: GestRip è alla " +
			"versione 1.4.0, con i dati di prima dell'aggiornamento iniziato il 28/12/2026 alle 23:00." + aParte},
		{operazioneTornaIndietro, "1.3.0", "1.3.0", aggiorna.InizioRitornoRipreso + "x", "Il ritorno alla versione di prima si era interrotto, " +
			"di solito perché è mancata la corrente. Adesso è finito: GestRip è alla versione 1.3.0, con i dati di prima dell'ultimo " +
			"aggiornamento." + aParte},
		// Già finito prima dell'interruzione: la frase di sempre, con la nota sul disco se c'è.
		{operazioneTornaIndietro, "1.3.0", "1.3.0", "x", inizioRichiusa + "Il ritorno però era già finito bene: GestRip è alla versione 1.3.0."},
	} {
		for _, nota := range []bool{false, true} {
			p := nuovaRipresa(t, c.operazione, c.arrivo, c.current)
			sc := aggiorna.Scambio{Esito: aggiorna.EsitoRitornato, Id: idRipresa, Da: "1.4.0", A: c.arrivo, Messaggio: c.messaggio, DatiNuovi: "/x/y"}
			if c.operazione == operazioneTornaIndietro {
				sc.Riferimento = idRipresaAlt
			}
			if c.operazione == operazioneAggiornamento && c.current == c.arrivo {
				sc.Esito, sc.DatiNuovi = aggiorna.EsitoRiuscito, ""
			}
			voluta := c.voluta
			if nota {
				sc.Messaggio += "; ATTENZIONE: " + aggiorna.NotaDisco
				voluta += disco
			}
			p.l.integro = func(context.Context, string) error { return nil }
			p.esito(t, sc)
			avvisi := p.avvia(c.current)
			if u := ultimaDelGiornale(p.dati); !strings.HasSuffix(u.Esito, ". "+voluta) || !strings.Contains(avvisi, voluta) {
				t.Errorf("%s: pagina %q\nvoluta %q\n%s", c.operazione, u.Esito, voluta, avvisi)
			}
		}
	}
}
