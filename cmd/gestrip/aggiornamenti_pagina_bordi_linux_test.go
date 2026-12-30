package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/versione"
	"github.com/L0cutus/gestrip/internal/web"
)

// Casi di bordo della pagina «Aggiornamenti» (slice 216b) trovati con i mutanti.

// Con il contesto della richiesta già finito (il titolare ha chiuso la pagina) nessuna parte parte: tutte dicono che il
// tempo è scaduto e nessuna lettura del disco comincia.
func TestPaginaAggiornamentiRichiestaFinita(t *testing.T) {
	p := nuovaProvaTorna(t)
	partite := make(chan string, 10)
	prima := parteFinita
	parteFinita = func(parte string) { partite <- parte }
	t.Cleanup(func() { parteFinita = prima })
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	st := paginaDi(p, nil).Stato(ctx)
	// Una parte partita finisce subito (nessuna attesa): se in mezzo secondo non ne arriva nessuna, nessuna è partita.
	select {
	case x := <-partite:
		t.Errorf("parte %s partita con la richiesta finita", x)
	case <-time.After(500 * time.Millisecond):
	}
	if st.Giornale.Problema != testoScaduto || st.Stato.Problema != testoScaduto || st.VersioniProblema != testoScaduto ||
		st.Spazio.Problema != testoSpazioScaduto || st.DaDisfare || st.DaDisfareProblema != testoNonControllato {
		t.Fatalf("%+v", st)
	}
}

// Nomi giusti (scambio-prima con un id, messi-da-parte e dopo-… nel formato vero) su voci che non sono quelle attese:
// un dopo-… che è un collegamento o una cartella, una messi-da-parte che è un collegamento o un file; e nomi sbagliati
// su cartelle vere: una scambio-prima che non è un id, una messi-da-parte senza data e id. Niente si conta.
func TestSpazioNomiGiustiVociSbagliate(t *testing.T) {
	dati, fuori := t.TempDir(), t.TempDir()
	scriviFile(t, filepath.Join(fuori, "file"), 1000)
	scriviFile(t, filepath.Join(fuori, "cartella", "gestrip.db"), 1000)
	q := time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC)
	dopoLink := scambio.PrefissoDopo + idDopoPagina + "-" + q.Format(scambio.FormatoTimbroDopo)
	dopoDir := scambio.PrefissoDopo + idMessiPagina + "-" + q.Add(time.Hour).Format(scambio.FormatoTimbroDopo)
	if _, _, _, _, ok := scambio.LeggiNomeDopo(dopoLink); !ok {
		t.Fatalf("nome dopo-… non valido: %s", dopoLink)
	}
	if err := os.Symlink(filepath.Join(fuori, "file"), filepath.Join(dati, dopoLink)); err != nil {
		t.Fatal(err)
	}
	scriviFile(t, filepath.Join(dati, dopoDir, "dentro"), 500)
	messi := filepath.Join(dati, scambio.CartellaMessiDaParte)
	nomeLink := q.Format(scambio.FormatoTimbroMessiDaParte) + "-" + idMessiPagina
	nomeFile := q.Add(time.Hour).Format(scambio.FormatoTimbroMessiDaParte) + "-" + idDopoPagina
	if _, _, ok := scambio.LeggiNomeMessiDaParte(nomeLink); !ok {
		t.Fatalf("nome messi-da-parte non valido: %s", nomeLink)
	}
	if err := os.MkdirAll(messi, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fuori, "cartella"), filepath.Join(messi, nomeLink)); err != nil {
		t.Fatal(err)
	}
	scriviFile(t, filepath.Join(messi, nomeFile), 700)
	scriviFile(t, filepath.Join(messi, "non-un-nome", scambio.NomeDatabase), 800)
	scriviFile(t, filepath.Join(dati, scambio.CartellaCopie, "non-un-id", scambio.NomeDatabase), 900)
	sp, err := spazioDegliAggiornamenti(context.Background(), dati, "gestrip.db", nil)
	if err != nil || sp.CopieScambio != (web.Occupato{}) || sp.CopieMigrazione != (web.Occupato{}) || len(sp.MessiDaParte) != 0 {
		t.Fatalf("%+v %v", sp, err)
	}
}

// Il nome del database viene da quello di serve: le copie prima delle migrazioni di un database che non si chiama
// gestrip.db si contano.
func TestSpazioConAltroDatabase(t *testing.T) {
	dati := t.TempDir()
	scriviFile(t, filepath.Join(dati, "negozio.db.prima-di-0042-20261201T100000.000Z"), 100)
	scriviFile(t, filepath.Join(dati, "gestrip.db.prima-di-0042-20261201T100000.000Z"), 30)
	s := paginaAggiornamentiDiServe{a: &ambienteAggiorna{db: filepath.Join(dati, "negozio.db"), radice: t.TempDir(),
		fileStato: filepath.Join(t.TempDir(), "stato.json"), programma: "1.5.0"}, tempo: time.Minute}
	if st := s.Stato(context.Background()); st.Spazio.CopieMigrazione != (web.Occupato{Voci: 1, Byte: 100}) {
		t.Fatalf("%+v", st.Spazio)
	}
}

// Una cartella sparita prima del conto (tolta intanto dalla pulizia) conta zero, senza errore.
func TestSpazioCartellaSparita(t *testing.T) {
	var o web.Occupato
	if err := contaOccupato(context.Background(), filepath.Join(t.TempDir(), "sparita"), &o); err != nil || o != (web.Occupato{}) {
		t.Fatalf("%v %+v", err, o)
	}
}

// Un file sostituito da un collegamento simbolico durante il conto non conta (né i byte del collegamento).
func TestSpazioFileDiventaCollegamento(t *testing.T) {
	dir := t.TempDir()
	scriviFile(t, filepath.Join(dir, "a"), 10)
	scriviFile(t, filepath.Join(dir, "b"), 20)
	prima := dopoElenco
	dopoElenco = func(p string) {
		if filepath.Base(p) == "a" {
			_ = os.Remove(p)
			_ = os.Symlink(strings.Repeat("x", 300), p)
		}
	}
	t.Cleanup(func() { dopoElenco = prima })
	var o web.Occupato
	if err := contaOccupato(context.Background(), dir, &o); err != nil || o != (web.Occupato{Byte: 20}) {
		t.Fatalf("%v %+v", err, o)
	}
}

// Con il tempo già finito il conto dello spazio si ferma anche fra le voci della cartella dei dati.
func TestSpazioSiFermaFraLeVociDeiDati(t *testing.T) {
	dati := t.TempDir()
	scriviFile(t, filepath.Join(dati, "gestrip.db.prima-di-0042-20261201T100000.000Z"), 100)
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	if _, err := spazioDegliAggiornamenti(ctx, dati, "gestrip.db", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
}

// finisceDopo è un contesto che non scade mai da solo (Done nil) ma dice finito dopo che fine si è chiusa: il conto
// dello spazio si ferma per il tempo e la parte torna con l'errore prima che la pagina veda la scadenza.
type finisceDopo struct {
	context.Context
	finito *bool
}

func (c finisceDopo) Done() <-chan struct{} { return nil }
func (c finisceDopo) Err() error {
	if *c.finito {
		return context.DeadlineExceeded
	}
	return nil
}

// Il conto dello spazio fermato dal tempo a metà dice che il tempo è scaduto, non che c'è un errore.
func TestSpazioFermatoAMetaDalTempo(t *testing.T) {
	p := nuovaProvaTorna(t)
	finito := false
	s := paginaDi(p, nil)
	s.prima = func(parte string) {
		if parte == parteSpazio {
			finito = true
		}
	}
	var st web.StatoAggiornamenti
	s.spazio(finisceDopo{Context: context.Background(), finito: &finito}, p.dati, &st)
	if st.Spazio.Problema != testoSpazioScaduto {
		t.Fatalf("%+v", st.Spazio)
	}
}

// Un giornale risolto a mano (solo la risoluzione, senza il nome dell'operazione) non dà una riga vuota: dice quando
// l'ha risolto il tecnico (Risolta.Quando) e, dal giornale di prima conservato nello storico, quale operazione era
// (slice 223). La nota del tecnico non c'è.
func TestPaginaAggiornamentiGiornaleRisolto(t *testing.T) {
	dati := t.TempDir()
	risolto(t, dati)
	g := ultimaDelGiornale(dati)
	if !g.RisoltaAMano || !g.Quando.Equal(oraGiornale.Add(time.Hour)) || g.Operazione != "aggiornamento" || g.Da != "1.4.0" ||
		g.A != "1.5.0" || g.Problema != "" || g.Nessuna || strings.Contains(fmt.Sprintf("%+v", g), "controllato") {
		t.Fatalf("%+v", g)
	}
}

// Con il giornale di prima non leggibile dallo storico (tolto, illeggibile o un nome che non è di uno storico) il
// nome dell'operazione non si inventa: solo quando l'ha risolto il tecnico.
func TestPaginaAggiornamentiGiornaleRisoltoSenzaStorico(t *testing.T) {
	for _, caso := range []string{"tolto", "illeggibile", "risolto anche lui", "risolto con un'operazione"} {
		t.Run(caso, func(t *testing.T) {
			dati := t.TempDir()
			risolto(t, dati)
			let := giornale.Leggi(dati)
			storico := filepath.Join(dati, let.Reg.Risolta.Storico)
			var err error
			switch caso {
			case "tolto":
				err = os.Remove(storico)
			case "illeggibile":
				err = errors.Join(os.Remove(storico), os.WriteFile(storico, []byte(`{"formato":1,"oper`), 0o600))
			case "risolto anche lui":
				err = os.Remove(storico)
				if err == nil {
					err = os.Link(filepath.Join(dati, giornale.NomeGiornale), storico)
				}
			case "risolto con un'operazione":
				// M31: una risoluzione che ha anche il nome di un'operazione (giornale.Leggi non la accetta: non deve
				// dare il nome nemmeno se un giorno la accettasse).
				err = errors.Join(os.Remove(storico), os.WriteFile(storico, []byte(`{"formato":1,"operazione":"aggiornamento",`+
					`"da":"1.4.0","a":"1.5.0","risolta_a_mano":{"quando":"2026-12-17T21:30:00Z","storico":"giornale-storico-20261217-203000.json","stato_prima":"interrotta"}}`), 0o600))
			}
			if err != nil {
				t.Fatal(err)
			}
			g := ultimaDelGiornale(dati)
			if !g.RisoltaAMano || !g.Quando.Equal(oraGiornale.Add(time.Hour)) || g.Operazione != "" || g.Da != "" || g.A != "" ||
				g.Problema != "" || g.Nessuna {
				t.Fatalf("%+v", g)
			}
		})
	}
}

// Un file di stato dell'aiutante con solo la versione più alta (nessuno scambio ancora): «nessuno scambio».
func TestPaginaAggiornamentiStatoSoloMassimo(t *testing.T) {
	file := filepath.Join(t.TempDir(), "stato.json")
	if err := aggiorna.AggiornaMassimo(file, "1.5.0"); err != nil {
		t.Fatal(err)
	}
	if u := ultimoScambio(file, t.TempDir()); !u.Nessuna || u.Problema != "" {
		t.Fatalf("%+v", u)
	}
}

// L'ultimo controllo del lavoro arriva alla pagina, in parole.
func TestPaginaAggiornamentiUltimoControllo(t *testing.T) {
	p := nuovaProvaTorna(t)
	c := &aggiornamenti.Controllore{Cartella: t.TempDir()}
	adesso := time.Date(2026, 12, 16, 11, 3, 0, 0, time.UTC)
	giri := 0
	c.Lavoro(context.Background(), func(context.Context, time.Duration) bool { giri++; return giri == 1 },
		clock.NuovoFinto(adesso), 7*time.Hour)
	s := paginaDi(p, nil)
	s.controllo = c
	st := s.Stato(context.Background())
	if st.UltimoControllo == nil || !st.UltimoControllo.Quando.Equal(adesso) || st.UltimoControllo.Esito != "fatto, nessuna versione nuova" ||
		st.Disponibile != "" {
		t.Fatalf("%+v", st)
	}
}

// Un motivo che la pagina non conosce si mostra così com'è, non vuoto.
func TestSpentoPerLaPaginaMotivoSconosciuto(t *testing.T) {
	if s := spentoPerLaPagina("motivo nuovo"); s != "motivo nuovo" {
		t.Fatalf("%q", s)
	}
}

// Con -senza-lavori-automatici la pagina c'è, con il controllo spento per quel motivo e senza la pulizia.
func TestServeDaLaPaginaAggiornamentiSenzaLavori(t *testing.T) {
	var partiti sync.Map
	a := serveIsolatoCon(t, databaseVuoto(t), &partiti, func(o *opzioniServe) { o.SenzaLavoriAutomatici = true })
	defer func() { _ = a.ferma() }()
	pa, ok := a.dip.Aggiornamenti.(paginaAggiornamentiDiServe)
	if !ok || pa.spento != spentoPerLaPagina(motivoSenzaLavori) || pa.controllo != nil || pa.pulizia != nil || pa.isolata {
		t.Fatalf("%#v", a.dip.Aggiornamenti)
	}
}

// Con il controllo degli aggiornamenti acceso (indirizzo, chiavi, programma con la versione) la pagina ha lo stesso
// controllo del banner, acceso.
func TestServeDaLaPaginaAggiornamentiIlControllo(t *testing.T) {
	vere, vera := ciSonoChiavi, versione.Versione
	t.Cleanup(func() { ciSonoChiavi, versione.Versione = vere, vera })
	ciSonoChiavi, versione.Versione = func() bool { return true }, "1.2.0"
	config := filepath.Join(t.TempDir(), "apparecchio.conf")
	if err := os.WriteFile(config, []byte("backup_chiavetta = /mnt/chiavetta-inventata\naggiornamenti_indirizzo = https://aggiornamenti.esempio.invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var partiti sync.Map
	a := serveIsolatoCon(t, databaseVuoto(t), &partiti, func(o *opzioniServe) { o.Config = config })
	defer func() { _ = a.ferma() }()
	pa, ok := a.dip.Aggiornamenti.(paginaAggiornamentiDiServe)
	if !ok || pa.controllo == nil || pa.spento != "" || !pa.indirizzo || pa.a.programma != "1.2.0" {
		t.Fatalf("%#v", a.dip.Aggiornamenti)
	}
	if b, ok := a.dip.Aggiornamento.(prontoDelControllo); !ok || b.c != pa.controllo {
		t.Fatalf("banner %#v, pagina %p", a.dip.Aggiornamento, pa.controllo)
	}
}

// Una cartella sparita fra il controllo e la lettura (tolta intanto dalla pulizia) è vuota, senza errore.
func TestSpazioLeggiCartellaSparita(t *testing.T) {
	if v, err := leggiCartella(filepath.Join(t.TempDir(), "sparita")); err != nil || v != nil {
		t.Fatalf("%v %v", v, err)
	}
}

// La versione nuova pronta (riletta all'avvio dal controllo) arriva alla pagina con il suo canale.
func TestPaginaAggiornamentiVersionePronta(t *testing.T) {
	p := nuovaProvaTorna(t)
	cartella := filepath.Join(t.TempDir(), "aggiornamenti")
	if err := os.MkdirAll(filepath.Join(cartella, "1.6.0"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cartella, 0o700); err != nil { // la cartella dei download non dev'essere scrivibile da altri
		t.Fatal(err)
	}
	c := &aggiornamenti.Controllore{Cartella: cartella, Programma: "1.5.0", Canale: "stabile",
		Massimo: func() (string, error) { return "1.5.0", nil },
		Verifica: func(string, string) (pacchetto.Risultato, error) {
			v, err := versione.Analizza("1.6.0")
			return pacchetto.Risultato{Versione: v, Manifest: pacchetto.Manifest{Versione: "1.6.0", Canale: "stabile",
				File: []pacchetto.VoceFile{{Percorso: "bin/gestrip", Eseguibile: true}}}}, err
		}}
	if err := c.Riprendi(context.Background()); err != nil {
		t.Fatal(err)
	}
	s := paginaDi(p, nil)
	s.controllo = c
	if st := s.Stato(context.Background()); st.Disponibile != "1.6.0" || st.CanaleDisponibile != "stabile" || st.UltimoControllo != nil {
		t.Fatalf("%+v", st)
	}
}
