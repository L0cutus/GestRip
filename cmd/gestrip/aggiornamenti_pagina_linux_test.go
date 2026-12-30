package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pulizia"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
	"github.com/L0cutus/gestrip/internal/versione"
	"github.com/L0cutus/gestrip/internal/web"
)

// La pagina «Aggiornamenti» (slice 216b, D-226): lo stato calcolato da serve, in sola lettura.

const (
	idMessiPagina = "00112233445566778899aabbccddeeff"
	idDopoPagina  = "ffeeddccbbaa99887766554433221100"
)

func scriviFile(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Repeat("x", n)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// restiDiProva mette nella cartella dei dati di p, dopo l'aggiornamento da disfare: una copia prima di una migrazione
// (100 byte), un gruppo messo da parte di 80 giorni fa (1000 byte, una foto in comune con l'archivio con un
// collegamento fisso, un collegamento simbolico verso un file grande che non conta), un gruppo dopo-… di 10 giorni fa
// (200 + 50 byte), una voce scambio-prima finta che è un collegamento simbolico (non si segue) e un nome strano.
func restiDiProva(t *testing.T, p *provaAggiorna, adesso time.Time) (messi, dopo string) {
	t.Helper()
	fuori := t.TempDir()
	scriviFile(t, filepath.Join(fuori, "grande"), 1<<20)
	scriviFile(t, filepath.Join(p.dati, "gestrip.db.prima-di-0042-20261201T100000.000Z"), 100)
	scriviFile(t, filepath.Join(p.dati, "gestrip.db.prima-di-strano"), 7777)
	q := adesso.Add(-80 * 24 * time.Hour).UTC()
	messi = filepath.Join(scambio.CartellaMessiDaParte, q.Format(scambio.FormatoTimbroMessiDaParte)+"-"+idMessiPagina)
	scriviFile(t, filepath.Join(p.dati, messi, scambio.NomeDatabase), 1000)
	foto := filepath.Join(p.dati, "media", "foto.jpg")
	scriviFile(t, foto, 3000)
	if err := os.MkdirAll(filepath.Join(p.dati, messi, "media"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(foto, filepath.Join(p.dati, messi, "media", "foto.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fuori, "grande"), filepath.Join(p.dati, messi, "collegamento")); err != nil {
		t.Fatal(err)
	}
	dopo = scambio.PrefissoDopo + idDopoPagina + "-" + adesso.Add(-10*24*time.Hour).UTC().Format(scambio.FormatoTimbroDopo)
	scriviFile(t, filepath.Join(p.dati, dopo), 200)
	scriviFile(t, filepath.Join(p.dati, dopo+"-wal"), 50)
	if err := os.Symlink(fuori, filepath.Join(p.dati, scambio.CartellaCopie, "0000000000000000000000000000000a")); err != nil {
		t.Fatal(err)
	}
	return messi, dopo
}

func paginaDi(p *provaAggiorna, pul *pulizia.Pulitore) paginaAggiornamentiDiServe {
	return paginaAggiornamentiDiServe{a: p.a, canale: "stabile", indirizzo: true, pulizia: pul, tempo: tornaindietro.TempoMassimoConteggi}
}

// Con un aggiornamento da disfare: versione, canale, ultimo esito del giornale e dello stato dell'aiutante, versioni
// tenute con la corrente, spazio di copie e messi da parte (senza seguire i collegamenti, le foto in comune a parte),
// le date di cancellazione uguali a quelle del banner, il link al torna-indietro. E niente scritto: cartelle, stato,
// giornale e audit identici.
func TestPaginaAggiornamentiDiServe(t *testing.T) {
	p := nuovaProvaTorna(t)
	adesso := time.Now().UTC()
	messi, dopo := restiDiProva(t, p, adesso)
	d, err := db.Apri(p.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	pul := &pulizia.Pulitore{Dati: p.dati, Database: scambio.NomeDatabase, FileStato: p.fileStato, DB: d, Audit: audit.Nuovo(d, clock.Sistema{})}
	if err := pul.Rileggi(context.Background(), adesso); err != nil {
		t.Fatal(err)
	}
	conta := func() int {
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	primaAudit := conta()
	prima := fotoDellaCartella(t, p.dati, p.radice, filepath.Dir(p.fileStato))
	st := paginaDi(p, pul).Stato(context.Background())
	if dopoFoto := fotoDellaCartella(t, p.dati, p.radice, filepath.Dir(p.fileStato)); fmt.Sprint(dopoFoto) != fmt.Sprint(prima) {
		t.Errorf("la pagina ha cambiato le cartelle")
	}
	if conta() != primaAudit {
		t.Errorf("righe del registro scritte dalla pagina")
	}
	if st.Versione != "1.5.0" || st.Canale != "stabile" || !st.IndirizzoImpostato || !st.DaDisfare {
		t.Fatalf("%+v", st)
	}
	g := st.Giornale
	if g.Problema != "" || g.Nessuna || g.Operazione != operazioneAggiornamento || g.Da != "1.4.0" || g.A != "1.5.0" ||
		g.Esito != giornale.Riuscita.String() || g.Quando.IsZero() {
		t.Errorf("giornale %+v", g)
	}
	s := st.Stato
	if s.Problema != "" || s.Nessuna || s.Operazione != operazioneAggiornamento || s.Da != "1.4.0" || s.A != "1.5.0" ||
		s.Esito != "riuscito" || !s.Quando.Equal(oraChiusa) {
		t.Errorf("stato %+v", s)
	}
	if st.VersioniProblema != "" || fmt.Sprint(st.Versioni) != "[1.4.0 1.5.0]" || st.Corrente != "1.5.0" {
		t.Errorf("versioni %v %q %q", st.Versioni, st.Corrente, st.VersioniProblema)
	}
	sp := st.Spazio
	if sp.Problema != "" || sp.Regole == nil || *sp.Regole != (web.RegolePulizia{CopieDaTenere: pulizia.CopieDaTenere,
		GiorniConservazione: pulizia.GiorniConservazione, GiorniAvviso: pulizia.GiorniAvviso, Fascia: pulizia.FasciaInParole()}) {
		t.Fatalf("spazio %+v", sp)
	}
	if sp.CopieScambio != (web.Occupato{Voci: 1, Byte: int64(len("copia di prima"))}) {
		t.Errorf("copie degli scambi %+v", sp.CopieScambio)
	}
	if sp.CopieMigrazione != (web.Occupato{Voci: 1, Byte: 100}) {
		t.Errorf("copie delle migrazioni %+v", sp.CopieMigrazione)
	}
	if len(sp.MessiDaParte) != 2 {
		t.Fatalf("messi da parte %+v", sp.MessiDaParte)
	}
	m, o := sp.MessiDaParte[0], sp.MessiDaParte[1]
	voci := pul.Voci()
	if m.Cosa != messi || m.Occupato != (web.Occupato{Byte: 1000, Condivisi: 1}) || m.Cancellazione.IsZero() ||
		!m.Cancellazione.Equal(voci[0].Cancellazione()) || !m.NonPrima.Equal(voci[0].NonPrimaDel()) {
		t.Errorf("gruppo messo da parte %+v (pulizia %+v)", m, voci[0])
	}
	if o.Cosa != dopo || o.Occupato != (web.Occupato{Byte: 250}) || !o.Cancellazione.IsZero() || !o.NonPrima.Equal(voci[1].NonPrimaDel()) {
		t.Errorf("gruppo dopo il ritorno %+v", o)
	}
	// Le date sono quelle del banner (stessa funzione).
	b := messiDellaPulizia{pul}.InScadenza(adesso)
	if len(b) != 1 || b[0].Cosa != m.Cosa || !b[0].Cancellazione.Equal(m.Cancellazione) {
		t.Errorf("banner %+v, pagina %+v", b, m)
	}
}

// Nessun aggiornamento fatto, pulizia spenta: giornale e stato «nessuno», niente link, niente messi da parte.
func TestPaginaAggiornamentiSenzaAggiornamenti(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.a.programma = "1.4.0"
	st := paginaDi(p, nil).Stato(context.Background())
	if st.DaDisfare || !st.Giornale.Nessuna || !st.Stato.Nessuna || st.Giornale.Problema != "" || st.Stato.Problema != "" ||
		st.Spazio.Regole != nil || st.Spazio.Problema != "" || len(st.Spazio.MessiDaParte) != 0 ||
		st.Spazio.CopieScambio != (web.Occupato{}) || fmt.Sprint(st.Versioni) != "[1.4.0]" || st.Corrente != "1.4.0" {
		t.Fatalf("%+v", st)
	}
}

// Giornale, stato dell'aiutante, releases e messi-da-parte illeggibili: un messaggio per la parte che manca, il resto
// si vede, niente link.
func TestPaginaAggiornamentiIlleggibili(t *testing.T) {
	p := nuovaProvaTorna(t)
	if err := os.WriteFile(filepath.Join(p.dati, giornale.NomeGiornale), []byte("{rotto"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.fileStato, []byte("{rotto"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(p.radice, aggiorna.CartellaReleases)); err != nil {
		t.Fatal(err)
	}
	messi := filepath.Join(p.dati, scambio.CartellaMessiDaParte, "20261001-101500-"+idMessiPagina)
	if err := os.MkdirAll(messi, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(messi, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(messi, 0o700) })
	var reg strings.Builder
	s := paginaDi(p, nil)
	s.registro = slog.New(slog.NewTextHandler(&reg, nil))
	st := s.Stato(context.Background())
	if st.DaDisfare || st.Versione != "1.5.0" || !strings.Contains(st.Giornale.Problema, "non si legge") ||
		!strings.Contains(st.Stato.Problema, "non si legge") || !strings.Contains(st.VersioniProblema, "non si leggono") ||
		st.Spazio.Problema != testoSpazioNonRiuscito {
		t.Fatalf("%+v", st)
	}
	// Il percorso sta solo nel registro, mai nella pagina.
	if strings.Contains(st.Spazio.Problema, p.dati) || !strings.Contains(reg.String(), idMessiPagina) {
		t.Fatalf("problema %q, registro %q", st.Spazio.Problema, reg.String())
	}
}

// Tempo scaduto: le parti dal disco dicono che si sono fermate, versione, canale e controllo (in memoria) restano.
func TestPaginaAggiornamentiTempoScaduto(t *testing.T) {
	p := nuovaProvaTorna(t)
	s := paginaDi(p, nil)
	s.tempo = 0
	st := s.Stato(context.Background())
	for nome, x := range map[string]string{"giornale": st.Giornale.Problema, "stato": st.Stato.Problema,
		"versioni": st.VersioniProblema, "spazio": st.Spazio.Problema} {
		if !strings.Contains(x, "ci ha messo troppo") {
			t.Errorf("%s: %q", nome, x)
		}
	}
	if st.DaDisfare || st.DaDisfareProblema != testoNonControllato || st.Versione != "1.5.0" || st.Canale != "stabile" {
		t.Fatalf("%+v", st)
	}
}

// Il conto dello spazio si ferma a metà quando il tempo scade (molti file).
func TestSpazioSiFermaAlTempo(t *testing.T) {
	dir := t.TempDir()
	for i := range 300 {
		scriviFile(t, filepath.Join(dir, fmt.Sprintf("f%03d", i)), 1)
	}
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	var o web.Occupato
	if err := contaOccupato(ctx, dir, &o); err == nil || o.Byte != 0 {
		t.Fatalf("%v %+v", err, o)
	}
	if err := contaOccupato(context.Background(), dir, &o); err != nil || o.Byte != 300 {
		t.Fatalf("%v %+v", err, o)
	}
}

// Il controllo giornaliero in parole, senza l'indirizzo.
func TestSpentoPerLaPagina(t *testing.T) {
	for _, m := range []string{motivoSenzaIndirizzo, motivoSviluppo, motivoSenzaChiavi, motivoCopiaIsolata, motivoSenzaLavori} {
		if m == motivoNelRegistro {
			t.Errorf("motivo della pagina uguale alla riga del registro: %q", m)
		}
		if s := spentoPerLaPagina(m); s == "" || s == m || strings.Contains(s, "http") {
			t.Errorf("%q: %q", m, s)
		}
	}
	if _, motivo := controlloAggiornamentiCon(apparecchio.Configurazione{}, t.TempDir(), "1.2.0", nil, nil); motivo != motivoSenzaIndirizzo {
		t.Errorf("%q", motivo)
	}
}

// Mutante C11 della 216a: serve passa davvero al banner e alla pagina le voci messe da parte lette con il file di
// stato dell'aiutante (aggancio fileStato al posto del percorso fisso), con la stessa data di cancellazione.
func TestServeDaIMessiDaParteABannerEPagina(t *testing.T) {
	var partiti sync.Map
	percorso := databaseVuoto(t)
	dati := filepath.Dir(percorso)
	fileStato := filepath.Join(t.TempDir(), "stato.json")
	adesso := time.Now().UTC()
	if err := aggiorna.RegistraScambio(fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idAggiorna, Da: "1.0.0",
		A: "1.1.0", Quando: adesso, Messaggio: "prova"}); err != nil {
		t.Fatal(err)
	}
	q := adesso.Add(-80 * 24 * time.Hour)
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(q), pulizia.OperazioneTornaIndietro, "1.2.0", "1.1.0", idMessiPagina, []string{"uno"})
	if err != nil {
		t.Fatal(err)
	}
	if err := op.Fine(giornale.EsitoRiuscita, ""); err != nil {
		t.Fatal(err)
	}
	_ = l.Rilascia()
	nome := filepath.Join(scambio.CartellaMessiDaParte, q.Format(scambio.FormatoTimbroMessiDaParte)+"-"+idMessiPagina)
	scriviFile(t, filepath.Join(dati, nome, scambio.NomeDatabase), 10)
	a := serveIsolatoCon(t, percorso, &partiti, func(o *opzioniServe) { o.fileStato = fileStato })
	defer func() { _ = a.ferma() }()
	var banner []web.MessaDaParte
	for fine := time.Now().Add(10 * time.Second); time.Now().Before(fine); time.Sleep(20 * time.Millisecond) {
		if a.dip.MessiDaParte != nil {
			if banner = a.dip.MessiDaParte.InScadenza(time.Now()); len(banner) > 0 {
				break
			}
		}
	}
	if len(banner) != 1 || banner[0].Cosa != nome || banner[0].Versione != "1.2.0" {
		t.Fatalf("banner %+v", banner)
	}
	pa, ok := a.dip.Aggiornamenti.(paginaAggiornamentiDiServe)
	if !ok || pa.a.fileStato != fileStato || pa.pulizia == nil || pa.pulizia.FileStato != fileStato || pa.a.db != percorso {
		t.Fatalf("%#v", a.dip.Aggiornamenti)
	}
	g := pa.Stato(context.Background()).Spazio.MessiDaParte
	if len(g) != 1 || g[0].Cosa != nome || g[0].Versione != "1.2.0" || !g[0].Cancellazione.Equal(banner[0].Cancellazione) {
		t.Fatalf("pagina %+v, banner %+v", g, banner)
	}
}

// Senza l'aggancio serve usa i percorsi fissi dell'aiutante, per la pagina e per la pulizia.
func TestServeDaLaPaginaAggiornamenti(t *testing.T) {
	var partiti sync.Map
	percorso := databaseVuoto(t)
	a := serveIsolatoCon(t, percorso, &partiti, nil)
	defer func() { _ = a.ferma() }()
	pa, ok := a.dip.Aggiornamenti.(paginaAggiornamentiDiServe)
	if !ok || pa.a.fileStato != scambio.FileStato || pa.a.radice != scambio.Radice || pa.a.db != percorso ||
		pa.a.programma != versione.Versione || pa.pulizia == nil || pa.pulizia.FileStato != scambio.FileStato || pa.isolata ||
		pa.tempo != tornaindietro.TempoMassimoConteggi || pa.canale != "stabile" || pa.indirizzo ||
		pa.spento != spentoPerLaPagina(motivoSenzaIndirizzo) || pa.giàDetti == nil {
		t.Fatalf("%#v", a.dip.Aggiornamenti)
	}
}

// Una parte che va in panico: la pagina dice che quella parte non è riuscita, il resto si vede, una riga nel
// registro; serve non si ferma.
func TestPaginaAggiornamentiPanico(t *testing.T) {
	p := nuovaProvaTorna(t)
	var reg strings.Builder
	s := paginaDi(p, nil)
	s.registro = slog.New(slog.NewTextHandler(&reg, nil))
	s.prima = func(parte string) {
		if parte == parteSpazio || parte == parteTornaIndietro {
			panic("prova")
		}
	}
	st := s.Stato(context.Background())
	if st.Spazio.Problema != testoNonRiuscita || st.DaDisfare || st.DaDisfareProblema != testoNonControllato ||
		st.Giornale.Problema != "" || st.Stato.Problema != "" || st.VersioniProblema != "" {
		t.Fatalf("%+v", st)
	}
	if strings.Count(reg.String(), "panico") != 2 || !strings.Contains(reg.String(), "parte="+parteSpazio) {
		t.Fatalf("registro %q", reg.String())
	}
}

// Tempo scaduto con un'attesa vera: la parte dello stato resta bloccata, la pagina non l'aspetta oltre il tempo e
// le parti dopo dicono che il tempo è scaduto. Liberata, la parte finisce (canale con posto: nessuna goroutine resta
// bloccata).
func TestPaginaAggiornamentiScadeConAttesa(t *testing.T) {
	p := nuovaProvaTorna(t)
	libera, finita := make(chan struct{}), make(chan string, 10)
	s := paginaDi(p, nil)
	s.tempo = 50 * time.Millisecond
	s.prima = func(parte string) {
		if parte == parteStato {
			<-libera
		}
	}
	prima := parteFinita
	parteFinita = func(parte string) { finita <- parte }
	t.Cleanup(func() { parteFinita = prima })
	inizio := time.Now()
	st := s.Stato(context.Background())
	if d := time.Since(inizio); d > 3*time.Second {
		t.Fatalf("la pagina ha aspettato %v", d)
	}
	if st.Giornale.Problema != "" || st.Stato.Problema != testoScaduto || st.VersioniProblema != testoScaduto ||
		st.Spazio.Problema != testoSpazioScaduto || st.DaDisfareProblema != testoNonControllato {
		t.Fatalf("%+v", st)
	}
	close(libera)
	for {
		select {
		case x := <-finita:
			if x == parteStato {
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("la parte liberata non è finita: goroutine bloccata")
		}
	}
}

// Un file che sparisce durante il conto (tolto dalla pulizia o da un torna-indietro) non è un errore.
func TestSpazioFileCheSpariscono(t *testing.T) {
	dir := t.TempDir()
	scriviFile(t, filepath.Join(dir, "a"), 10)
	scriviFile(t, filepath.Join(dir, "b"), 20)
	prima := dopoElenco
	dopoElenco = func(p string) {
		if filepath.Base(p) == "a" {
			_ = os.Remove(p)
		}
	}
	t.Cleanup(func() { dopoElenco = prima })
	var o web.Occupato
	if err := contaOccupato(context.Background(), dir, &o); err != nil || o.Byte != 20 {
		t.Fatalf("%v %+v", err, o)
	}
	if err := aggiungiFile(filepath.Join(dir, "non-c-e"), &o); err != nil || o.Byte != 20 {
		t.Fatalf("%v %+v", err, o)
	}
}

// Collegamenti simbolici e voci che non sono file: messi-da-parte e scambio-prima che sono collegamenti a cartelle
// vere, un prima-di e un dopo-… che sono collegamenti a file veri, un prima-di e un dopo-… che sono cartelle: niente
// si conta, niente è un errore.
func TestSpazioCollegamentiEVociStrane(t *testing.T) {
	dati, fuori := t.TempDir(), t.TempDir()
	scriviFile(t, filepath.Join(fuori, "messi", "20261001-101500-"+idMessiPagina, "gestrip.db"), 1000)
	scriviFile(t, filepath.Join(fuori, "copie", idAggiorna, "gestrip.db"), 1000)
	scriviFile(t, filepath.Join(fuori, "file"), 1000)
	for nome, verso := range map[string]string{scambio.CartellaMessiDaParte: "messi", scambio.CartellaCopie: "copie",
		"gestrip.db.prima-di-0042-20261201T100000.000Z":               "file",
		scambio.PrefissoDopo + idDopoPagina + "-20261210T210000.000Z": "file"} {
		if err := os.Symlink(filepath.Join(fuori, verso), filepath.Join(dati, nome)); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"gestrip.db.prima-di-0043-20261202T100000.000Z", scambio.PrefissoDopo + idMessiPagina + "-20261211T210000.000Z"} {
		if err := os.Mkdir(filepath.Join(dati, n), 0o700); err != nil {
			t.Fatal(err)
		}
		scriviFile(t, filepath.Join(dati, n, "dentro"), 500)
	}
	sp, err := spazioDegliAggiornamenti(context.Background(), dati, "gestrip.db", nil)
	if err != nil || sp.CopieScambio != (web.Occupato{}) || sp.CopieMigrazione != (web.Occupato{}) || len(sp.MessiDaParte) != 0 {
		t.Fatalf("%+v %v", sp, err)
	}
}

// Copia isolata: le versioni e il file di stato della macchina non si leggono (la copia non è la macchina), niente
// link al torna-indietro; giornale e spazio sono quelli della copia.
func TestPaginaAggiornamentiCopiaIsolata(t *testing.T) {
	p := nuovaProvaTorna(t)
	if err := os.WriteFile(p.fileStato, []byte("{rotto"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := paginaDi(p, nil)
	s.isolata = true
	s.prima = func(parte string) {
		if parte == parteStato || parte == parteVersioni || parte == parteTornaIndietro {
			t.Errorf("parte %s letta nella copia isolata", parte)
		}
	}
	st := s.Stato(context.Background())
	if st.DaDisfare || st.DaDisfareProblema != "" || st.Stato.Problema != testoIsolata || st.VersioniProblema != testoIsolata ||
		st.Versioni != nil || st.Giornale.Problema != "" || st.Giornale.Operazione != operazioneAggiornamento || st.Spazio.Problema != "" {
		t.Fatalf("%+v", st)
	}
}

// Il link al torna-indietro vuole anche la versione corrente uguale al programma che gira.
func TestPaginaAggiornamentiCorrenteDiversa(t *testing.T) {
	p := nuovaProvaTorna(t)
	if st := paginaDi(p, nil).Stato(context.Background()); !st.DaDisfare {
		t.Fatalf("prima: %+v", st)
	}
	if err := aggiorna.Scambia(p.radice, "1.4.0"); err != nil {
		t.Fatal(err)
	}
	if st := paginaDi(p, nil).Stato(context.Background()); st.DaDisfare || st.DaDisfareProblema != "" || st.Corrente != "1.4.0" {
		t.Fatalf("dopo: %+v", st)
	}
}

// Le parole per il titolare degli esiti di passaggio (slice 283): «… in corso» solo se il giornale ha quell'operazione ancora aperta.
// Aiutante ucciso e giornale risolto a mano, o già a un'altra operazione: lo stato non cambia più, e la pagina non deve dire per
// sempre che è in corso.
func TestPaginaAggiornamentiEsitiDiPassaggio(t *testing.T) {
	const interrotto = "interrotto prima della fine"
	for esito, parole := range map[string]string{
		aggiorna.EsitoCambioInCorso:   "cambio di versione in corso",
		aggiorna.EsitoProvaInCorso:    "controllo della versione nuova in corso",
		aggiorna.EsitoDatiInMovimento: "spostamento dei dati in corso",
		aggiorna.EsitoRitornoInCorso:  "ritorno alla versione di prima in corso",
		aggiorna.EsitoRientroInCorso:  "rientro alla versione attuale in corso",
	} {
		aperta := func(r *giornale.Registrazione) { interrottaAlPasso2(r); r.Id = idAggiorna }
		for _, c := range []struct {
			nome, voluto string
			prepara      func(dati string)
		}{
			{"aperta", parole, func(dati string) { mettiGiornale(t, dati, aperta) }},
			{"risolta a mano", interrotto, func(dati string) {
				mettiGiornale(t, dati, aperta)
				l, err := giornale.Prendi(dati)
				must(t, err)
				_, err = giornale.Risolvi(l, clock.NuovoFinto(oraChiusa), "")
				must(t, errors.Join(err, l.Rilascia()))
			}},
			{"chiusa", interrotto, func(dati string) {
				mettiGiornale(t, dati, func(r *giornale.Registrazione) { r.Id, r.Esito = idAggiorna, giornale.EsitoFallitaSenzaRitorno })
			}},
			{"aperta un'altra", interrotto, func(dati string) {
				mettiGiornale(t, dati, func(r *giornale.Registrazione) { interrottaAlPasso2(r); r.Id = idMessiPagina })
			}},
			{"senza giornale", interrotto, func(string) {}},
		} {
			dati, file := t.TempDir(), filepath.Join(t.TempDir(), "stato.json")
			c.prepara(dati)
			sc := aggiorna.Scambio{Esito: esito, Id: idAggiorna, Da: "1.4.0", A: "1.5.0", Quando: oraChiusa, Messaggio: "prova"}
			if esito != aggiorna.EsitoCambioInCorso && esito != aggiorna.EsitoProvaInCorso {
				sc.DatiNuovi = "/x/da-parte"
			}
			must(t, aggiorna.RegistraScambio(file, sc))
			if u := ultimoScambio(file, dati); u.Operazione != operazioneAggiornamento || u.Esito != c.voluto {
				t.Errorf("%s, %s: %+v", esito, c.nome, u)
			}
		}
	}
}

// Lo stato dell'aiutante di un torna-indietro (con il riferimento) si dice «torna-indietro»; il giornale dà l'ora di
// fine se c'è, altrimenti quella d'inizio.
func TestPaginaAggiornamentiTornaIndietroEOre(t *testing.T) {
	dati, file := t.TempDir(), filepath.Join(t.TempDir(), "stato.json")
	if err := aggiorna.RegistraScambio(file, aggiorna.Scambio{Esito: aggiorna.EsitoRientrato, Id: idMessiPagina, Riferimento: idAggiorna,
		Da: "1.5.0", A: "1.4.0", Quando: oraChiusa, Messaggio: "prova"}); err != nil {
		t.Fatal(err)
	}
	u := ultimoScambio(file, dati)
	if u.Operazione != operazioneTornaIndietro || u.Esito != esitiInParole[aggiorna.EsitoRientrato] || u.Da != "1.5.0" {
		t.Fatalf("%+v", u)
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	o := clock.NuovoFinto(oraChiusa)
	op, err := giornale.IniziaConId(l, o, operazioneTornaIndietro, "1.5.0", "1.4.0", idMessiPagina, []string{"uno"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	if g := ultimaDelGiornale(dati); !g.Quando.Equal(oraChiusa) || g.Esito != giornale.InCorso.String() {
		t.Fatalf("senza fine: %+v", g)
	}
	o.Sposta(time.Hour)
	if err := op.Fine(giornale.EsitoRiuscita, ""); err != nil {
		t.Fatal(err)
	}
	if g := ultimaDelGiornale(dati); !g.Quando.Equal(oraChiusa.Add(time.Hour)) || g.Operazione != operazioneTornaIndietro {
		t.Fatalf("con la fine: %+v", g)
	}
}

// L'ultimo controllo in parole, per ogni esito.
func TestEsitoDelControlloInParole(t *testing.T) {
	for u, atteso := range map[aggiornamenti.UltimoControllo]string{
		{Esito: aggiornamenti.ControlloFatto}:                  "fatto, nessuna versione nuova",
		{Esito: aggiornamenti.ControlloFatto, Pronta: "1.6.0"}: "fatto, c'è la versione 1.6.0",
		{Esito: aggiornamenti.ControlloRifiutato}:              "il server ha dato un aggiornamento non valido, che non si usa: si riprova domani",
		{Esito: aggiornamenti.ControlloNonRiuscito}:            "non riuscito (rete, server o disco): si riprova più tardi",
	} {
		if e := esitoDelControlloInParole(u); e != atteso {
			t.Errorf("%+v: %q", u, e)
		}
	}
}

// Una messi-da-parte che non è una cartella vera dà una sola riga nel registro finché serve resta acceso, anche con
// più visite della pagina (come la pulizia della 216a per i collegamenti).
func TestPaginaAggiornamentiUnaRigaPerNome(t *testing.T) {
	p := nuovaProvaTorna(t)
	if err := os.Symlink(t.TempDir(), filepath.Join(p.dati, scambio.CartellaMessiDaParte)); err != nil {
		t.Fatal(err)
	}
	var reg strings.Builder
	s := paginaDi(p, nil)
	s.registro, s.giàDetti = slog.New(slog.NewTextHandler(&reg, nil)), &sync.Map{}
	for range 2 {
		if st := s.Stato(context.Background()); st.Spazio.Problema != "" {
			t.Fatalf("%+v", st.Spazio)
		}
	}
	if n := strings.Count(reg.String(), "non è una cartella vera"); n != 1 {
		t.Fatalf("righe %d: %q", n, reg.String())
	}
}
