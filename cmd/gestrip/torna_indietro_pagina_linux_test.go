package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
	"github.com/L0cutus/gestrip/internal/versione"
)

// La pagina «Torna alla versione di prima» (slice 215a, D-228): l'anteprima calcolata da serve con gli stessi
// controlli di gestrip torna-indietro, in sola lettura.

// copiaVeraDiPrima mette al posto della copia finta di nuovaProvaTorna una copia vera del database (VACUUM INTO,
// 0600) e apre il database di adesso come serve.
func copiaVeraDiPrima(t *testing.T, p *provaAggiorna) *db.DB {
	t.Helper()
	d, err := db.Apri(p.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	copia := filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase)
	if err := os.Remove(copia); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Scrittura.Exec(`VACUUM INTO ?`, copia); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(copia, 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func eventoDopo(t *testing.T, d *db.DB) {
	t.Helper()
	if _, err := d.Scrittura.Exec(`INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il)
		VALUES ('prova', 'busta.stato', 'busta', '1', 'ok', '2026-12-16T09:00:00.000000Z')`); err != nil {
		t.Fatal(err)
	}
}

// fotoDellaCartella sono nome, tipo, dimensione e mtime di tutto quello che c'è sotto le cartelle, tranne il database
// di adesso con i suoi vicini (lo tiene aperto serve).
func fotoDellaCartella(t *testing.T, cartelle ...string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, c := range cartelle {
		err := filepath.WalkDir(c, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if b := filepath.Base(p); strings.HasPrefix(b, "gestrip.db") && filepath.Dir(p) == c {
				return nil
			}
			fi, err := os.Lstat(p)
			if err != nil {
				return err
			}
			m[p] = fmt.Sprintf("%v %v %d", fi.Mode(), fi.ModTime(), fi.Size())
			if fi.Mode().IsRegular() {
				b, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				m[p] += " " + string(b)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func anteprimaDi(p *provaAggiorna, d *db.DB) anteprimaDiServe {
	return anteprimaDiServe{a: p.a, d: d, tempo: tornaindietro.TempoMassimoConteggi}
}

// Voce OPS-20: con un aggiornamento da disfare l'anteprima dice versioni, inizio dell'aggiornamento, cartella dei messi
// da parte, cosa si perde, finestra e comando; e non scrive niente (giornale, stato, richiesta, copia, cartelle).
func TestAnteprimaTornaIndietroDiServe(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	eventoDopo(t, d)
	eventoDopo(t, d)
	iniziata := giornale.Leggi(p.dati).Reg.Iniziata
	prima := fotoDellaCartella(t, p.dati, filepath.Dir(p.fileStato), p.radice)
	ap := anteprimaDi(p, d).Anteprima(context.Background())
	if ap.Niente != "" || ap.Adesso != "1.5.0" || ap.DiPrima != "1.4.0" || iniziata == nil || !ap.Iniziato.Equal(*iniziata) {
		t.Fatalf("anteprima %+v", ap)
	}
	if ap.MessiDaParte != filepath.Join(p.dati, scambio.CartellaMessiDaParte) || ap.Comando != "gestrip torna-indietro -conferma TORNA-INDIETRO" {
		t.Errorf("cartella %q, comando %q", ap.MessiDaParte, ap.Comando)
	}
	if ap.Conteggi != tornaindietro.ConteggiFatti || ap.Perdite.EventiDopo != 2 || len(ap.Perdite.Voci) == 0 {
		t.Errorf("conteggi %v %+v", ap.Conteggi, ap.Perdite)
	}
	if !ap.Finestra.Si {
		t.Errorf("finestra %+v", ap.Finestra)
	}
	dopo := fotoDellaCartella(t, p.dati, filepath.Dir(p.fileStato), p.radice)
	if len(dopo) != len(prima) {
		t.Errorf("file prima %d, dopo %d", len(prima), len(dopo))
	}
	for k, v := range prima {
		if dopo[k] != v {
			t.Errorf("%s cambiato", k)
		}
	}
	giornaleDellAggiornamento(t, p)
}

// Dentro il margine prima dell'apertura l'anteprima dice di no e da quando si potrà.
func TestAnteprimaTornaIndietroDentroIlMargine(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	p.orologio.Imposta(oraDentroIlMargine)
	ap := anteprimaDi(p, d).Anteprima(context.Background())
	if ap.Niente != "" || ap.Finestra.Si || !ap.Finestra.Dalle.Equal(time.Date(2026, 12, 16, 21, 0, 0, 0, clock.Roma)) {
		t.Fatalf("%+v", ap)
	}
}

// Il tempo dei conteggi scade: la pagina lo dice e mostra il resto.
func TestAnteprimaTornaIndietroConteggiScaduti(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	s := anteprimaDi(p, d)
	s.tempo = time.Nanosecond
	ap := s.Anteprima(context.Background())
	if ap.Conteggi != tornaindietro.ConteggiScaduti || ap.Niente != "" || ap.DiPrima != "1.4.0" || ap.Perdite.Voci != nil {
		t.Fatalf("%+v", ap)
	}
}

// Una copia che non è un database: i conteggi non riescono, il resto c'è.
func TestAnteprimaTornaIndietroCopiaIlleggibile(t *testing.T) {
	p := nuovaProvaTorna(t) // la copia è un file con «copia di prima»
	d, err := db.Apri(p.db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	ap := anteprimaDi(p, d).Anteprima(context.Background())
	if ap.Conteggi != tornaindietro.ConteggiNonRiusciti || ap.Niente != "" || ap.DiPrima != "1.4.0" {
		t.Fatalf("%+v", ap)
	}
}

// Niente da disfare: il motivo della console, senza «Non ho toccato niente», e nessun conto.
func TestAnteprimaTornaIndietroNienteDaDisfare(t *testing.T) {
	casi := []struct {
		nome    string
		prepara func(t *testing.T) *provaAggiorna
		dice    string
	}{
		{"nessun aggiornamento", func(t *testing.T) *provaAggiorna { return nuovaProvaAggiorna(t) },
			"si torna indietro solo dall'ultimo aggiornamento riuscito"},
		{"copia mancante", func(t *testing.T) *provaAggiorna {
			p := nuovaProvaTorna(t)
			if err := os.RemoveAll(filepath.Join(p.dati, scambio.CartellaCopie)); err != nil {
				t.Fatal(err)
			}
			return p
		}, "la copia del database di prima dell'aggiornamento non c'è"},
		{"versione corrente diversa", func(t *testing.T) *provaAggiorna {
			p := nuovaProvaTorna(t)
			p.a.programma = "1.6.0"
			return p
		}, "la versione corrente è 1.5.0"},
		{"giornale fermo", func(t *testing.T) *provaAggiorna {
			p := nuovaProvaTorna(t)
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := giornale.Inizia(l, p.orologio, "import", "", "", []string{"p"}); err != nil {
				t.Fatal(err)
			}
			if err := l.Rilascia(); err != nil {
				t.Fatal(err)
			}
			return p
		}, "il giornale delle operazioni ferma GestRip"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := c.prepara(t)
			d, err := db.Apri(p.db)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = d.Chiudi() }()
			ap := anteprimaDi(p, d).Anteprima(context.Background())
			if !strings.Contains(ap.Niente, c.dice) || strings.Contains(ap.Niente, "Non ho toccato niente") ||
				ap.DiPrima != "" || ap.Perdite.Voci != nil || ap.Adesso != p.a.programma {
				t.Fatalf("%+v", ap)
			}
		})
	}
}

// serve su una macchina normale dà alla faccia l'anteprima con il suo database e la sua versione.
func TestServeDaLAnteprimaDelTornaIndietro(t *testing.T) {
	var partiti sync.Map
	percorso := databaseVuoto(t)
	a := serveIsolatoCon(t, percorso, &partiti, nil)
	defer func() { _ = a.ferma() }()
	s, ok := a.dip.TornaIndietro.(anteprimaDiServe)
	if !ok || s.a.db != percorso || s.a.programma != versione.Versione || s.d == nil || s.tempo != tornaindietro.TempoMassimoConteggi {
		t.Fatalf("%#v", a.dip.TornaIndietro)
	}
}

// Il tempo scade a metà dei conteggi (una tabella grande nel database di adesso, pochi millisecondi): la pagina dice
// «conteggi scaduti» e mostra il resto.
func TestAnteprimaTornaIndietroScadeAMeta(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	if _, err := d.Scrittura.Exec(`CREATE TABLE grande (x BLOB);
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 200000)
		INSERT INTO grande (x) SELECT zeroblob(300) FROM n`); err != nil {
		t.Fatal(err)
	}
	s := anteprimaDi(p, d)
	s.tempo = 3 * time.Millisecond
	ap := s.Anteprima(context.Background())
	if ap.Conteggi != tornaindietro.ConteggiScaduti || ap.Niente != "" || ap.DiPrima != "1.4.0" || ap.Comando == "" {
		t.Fatalf("%+v", ap)
	}
}

// I giorni di apertura non si leggono (database chiuso): la finestra dice di no con il motivo, mai «si può».
func TestAnteprimaTornaIndietroOrarioIlleggibile(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	ap := anteprimaDi(p, d).Anteprima(context.Background())
	if ap.Niente != "" || ap.Finestra.Si || !strings.Contains(ap.Finestra.Motivo, "i giorni di apertura non si leggono") ||
		ap.Conteggi != tornaindietro.ConteggiNonRiusciti {
		t.Fatalf("%+v", ap)
	}
}

// T6: l'anteprima non scrive righe nel registro delle attività.
func TestAnteprimaTornaIndietroSenzaRegistro(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	conta := func() int {
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	prima := conta()
	if ap := anteprimaDi(p, d).Anteprima(context.Background()); ap.Niente != "" || ap.Conteggi != tornaindietro.ConteggiFatti {
		t.Fatalf("%+v", ap)
	}
	if dopo := conta(); dopo != prima {
		t.Fatalf("righe del registro: prima %d, dopo %d", prima, dopo)
	}
}

// Il contesto della richiesta è già chiuso (il titolare ha chiuso la pagina): niente letture, i conteggi risultano
// scaduti e la finestra dice di no perché i giorni di apertura non si leggono.
func TestAnteprimaTornaIndietroContestoChiuso(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	ap := anteprimaDi(p, d).Anteprima(ctx)
	if ap.Niente != "" || ap.Conteggi != tornaindietro.ConteggiScaduti || ap.Perdite.Voci != nil || ap.Finestra.Si ||
		!strings.Contains(ap.Finestra.Motivo, "i giorni di apertura non si leggono") {
		t.Fatalf("%+v", ap)
	}
}

// I conteggi usano il collegamento in lettura di serve: uno scrittore che tiene occupato l'unico collegamento in
// scrittura non li ferma.
func TestAnteprimaTornaIndietroNonAspettaLoScrittore(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	c, err := d.Scrittura.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	s := anteprimaDi(p, d)
	s.tempo = 2 * time.Second
	if ap := s.Anteprima(context.Background()); ap.Niente != "" || ap.Conteggi != tornaindietro.ConteggiFatti || len(ap.Perdite.Voci) == 0 {
		t.Fatalf("%+v", ap)
	}
}
