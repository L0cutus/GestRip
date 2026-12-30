//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Il database rovinato all'avvio (slice 288, D-290).

const fraseRovinato = "Il database, cioè l&#39;archivio di clienti e riparazioni, risulta rovinato."

// databasePieno mette in p un database migrato con abbastanza righe da avere pagine in mezzo; conWal: le ultime scritture stanno solo
// nel -wal, com'è dopo un blackout.
func databasePieno(t *testing.T, p string, conWal bool) {
	t.Helper()
	vivo := filepath.Join(t.TempDir(), "vivo.db")
	d, err := db.Apri(vivo)
	must(t, err)
	_, err = d.Migra(t.Context(), oraRovinato{})
	must(t, err)
	for _, q := range []string{`CREATE TABLE riempi (a TEXT)`,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 3000) INSERT INTO riempi SELECT hex(randomblob(200)) FROM n`,
		`PRAGMA wal_checkpoint(TRUNCATE)`, `CREATE TABLE ultima (a TEXT)`} {
		_, err := d.Scrittura.Exec(q)
		must(t, err)
	}
	if !conWal {
		must(t, d.Chiudi())
	}
	for _, s := range []string{"", "-wal"} {
		_ = os.Remove(p + s)
		b, err := os.ReadFile(vivo + s)
		if s != "" && !conWal {
			continue
		}
		must(t, errors.Join(err, os.WriteFile(p+s, b, 0o600)))
	}
	if conWal {
		must(t, d.Chiudi())
	}
}

type oraRovinato struct{}

func (oraRovinato) Adesso() time.Time { return oraGiornale }

// rovina guasta il database in p: una pagina in mezzo, o l'intestazione (codice 26).
func rovina(t *testing.T, p, dove string) {
	t.Helper()
	b, err := os.ReadFile(p)
	must(t, err)
	da, a := len(b)/4096/2*4096, (len(b)/4096/2+1)*4096
	if dove == "intestazione" {
		da, a = 0, 16
	}
	for i := da; i < a; i++ {
		b[i] = 0xff
	}
	must(t, os.WriteFile(p, b, 0o600))
	_, errWal := os.Lstat(p + "-wal")
	if err := db.Integro(t.Context(), p); !errors.Is(err, db.ErrRovinato) {
		t.Fatalf("la prova non lo rovina: %v", err)
	}
	if errWal != nil { // come lo trova serve: il controllo ne lascia uno vuoto
		_, _ = os.Remove(p+"-wal"), os.Remove(p+"-shm")
	}
}

// rovinato è un database rovinato in una cartella dei dati nuova.
func rovinato(t *testing.T, dove string, conWal bool) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "gestrip.db")
	databasePieno(t, p, conWal)
	rovina(t, p, dove)
	return p
}

// conAiutante sostituisce la domanda a systemd.
func conAiutante(t *testing.T, risposta func(context.Context) (bool, error)) {
	t.Helper()
	vero := aiutanteAlLavoro
	t.Cleanup(func() { aiutanteAlLavoro = vero })
	aiutanteAlLavoro = risposta
}

func risponde(si bool, err error) func(context.Context) (bool, error) {
	return func(context.Context) (bool, error) { return si, err }
}

// esceSenzaPagina: serve esce con un errore e senza aprire nessuna porta. Rende l'errore e il registro.
func esceSenzaPagina(t *testing.T, o opzioniServe) (string, error) {
	t.Helper()
	var avvisi bytes.Buffer
	o.Interna, o.Pubblica, o.SenzaVolumeCifrato, o.avvisi = "127.0.0.1:0", "127.0.0.1:0", o.radiceSistema == "", &avvisi // come blocca
	if o.fileStatoScambio == "" {
		o.fileStatoScambio = filepath.Join(t.TempDir(), "stato.json")
	}
	o.ascolta = func(string, string) (net.Listener, error) { t.Error("aperta una porta"); return nil, errors.New("no") }
	ctx, ferma := context.WithTimeout(t.Context(), 30*time.Second)
	defer ferma()
	err := serve(ctx, o, nil)
	if err == nil || ctx.Err() != nil {
		t.Errorf("uscita %v (tempo: %v)", err, ctx.Err())
	}
	return avvisi.String(), err
}

func righeCon(s, cosa string) (n int) {
	for r := range strings.Lines(s) {
		if strings.Contains(r, cosa) {
			n++
		}
	}
	return n
}

// Rovinato: la pagina con il suo motivo, l'errore di SQLite solo nel registro, niente toccato e niente lucchetti. Rimesso un database
// buono si esce, e l'avvio dopo parte.
func TestDatabaseRovinatoPagina(t *testing.T) {
	for _, dove := range []string{"pagina", "intestazione"} {
		for _, conWal := range []bool{false, true} {
			if dove == "intestazione" && conWal {
				continue // nel -wal c'è una prima pagina buona: per SQLite il database è intero
			}
			t.Run(dove+map[bool]string{true: " con il wal"}[conWal], func(t *testing.T) {
				p := rovinato(t, dove, conWal)
				prima, err := os.ReadFile(p)
				must(t, err)
				stato := filepath.Join(t.TempDir(), "stato.json")
				b := blocca(t, opzioniServe{DB: p, fileStatoScambio: stato})
				b.guarda(t)
				b.guarda(t) // il controllo non cambia quello che la pagina guarda
				codice, corpo := richiesta(t, "GET", b.interna+"/")
				if codice != http.StatusServiceUnavailable || !strings.Contains(corpo, fraseRovinato) ||
					!strings.Contains(corpo, "journalctl -u gestrip") {
					t.Errorf("%d\n%s", codice, corpo)
				}
				for _, no := range []string{p, "malformed", "not a database", "SQL", "quick_check", "Tree", "giornale stato"} {
					if strings.Contains(corpo, no) {
						t.Errorf("sulla pagina c'è %q", no)
					}
				}
				if codice, corpo := richiesta(t, "GET", b.pubblica+"/r/TOKEN"); codice != 503 || !strings.Contains(corpo, "in manutenzione") {
					t.Errorf("clienti: %d %q", codice, corpo)
				}
				if codice, _ := richiesta(t, "GET", b.interna+"/healthz"); codice != 503 {
					t.Errorf("salute: %d", codice)
				}
				if dopo, err := os.ReadFile(p); err != nil || !bytes.Equal(prima, dopo) {
					t.Errorf("il database è cambiato: %v", err)
				}
				l, err := giornale.EscludiServe(filepath.Dir(p)) // l'aiutante deve poter lavorare
				if err != nil {
					t.Fatalf("la pagina tiene il lucchetto di serve: %v", err)
				}
				must(t, l.Rilascia())
				databasePieno(t, p+".x", false)
				_ = os.Remove(p + "-wal")
				must(t, os.Rename(p+".x", p))
				b.siAccorge(t)
				avvisi := b.avvisi.String()
				if righeCon(avvisi, "è rovinato") != 1 || !strings.Contains(avvisi, map[string]string{"pagina": "Tree", "intestazione": "(26)"}[dove]) {
					t.Errorf("registro:\n%s", avvisi)
				}
				if err := avviaServe(t, opzioniServe{DB: p, SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: stato}); err != nil {
					t.Errorf("con il database buono: %v", err)
				}
			})
		}
	}
}

// La pagina guarda database e -wal, non -shm che cambia anche solo leggendo.
func TestDatabaseRovinatoSiAccorgeDeiCambi(t *testing.T) {
	for nome, c := range map[string]struct {
		cambia func(t *testing.T, p string)
		esce   bool
	}{
		"database tolto": {func(t *testing.T, p string) { must(t, os.Remove(p)) }, true},
		"stessa copia":   {func(t *testing.T, p string) { copiaSopra(t, p) }, true},
		"riscritto con la stessa data": {func(t *testing.T, p string) {
			fi, err := os.Stat(p)
			must(t, err)
			b, err := os.ReadFile(p)
			must(t, errors.Join(err, os.WriteFile(p, b, 0o600), os.Chtimes(p, time.Time{}, fi.ModTime())))
		}, true},
		"data":              {func(t *testing.T, p string) { must(t, os.Chtimes(p, time.Time{}, oraGiornale)) }, true},
		"dimensione":        {func(t *testing.T, p string) { must(t, os.Truncate(p, 8192)) }, true},
		"-wal comparso":     {func(t *testing.T, p string) { must(t, os.WriteFile(p+"-wal", []byte("x"), 0o600)) }, true},
		"-shm comparso":     {func(t *testing.T, p string) { must(t, os.WriteFile(p+"-shm", nil, 0o600)) }, false},
		"giornale rotto":    {func(t *testing.T, p string) { mettiGiornale(t, filepath.Dir(p), interrottaAlPasso2) }, true},
		"niente è cambiato": {func(*testing.T, string) {}, false},
	} {
		t.Run(nome, func(t *testing.T) {
			p := rovinato(t, "pagina", false)
			b := blocca(t, opzioniServe{DB: p})
			c.cambia(t, p)
			if c.esce {
				b.siAccorge(t)
				return
			}
			b.guarda(t)
			b.guarda(t)
			b.ferma()
			b.esce(t, nil)
		})
	}
}

func copiaSopra(t *testing.T, p string) {
	t.Helper()
	fi, err := os.Stat(p)
	must(t, err)
	b, err := os.ReadFile(p)
	must(t, errors.Join(err, os.WriteFile(p+".x", b, 0o600), os.Chtimes(p+".x", time.Time{}, fi.ModTime()), os.Rename(p+".x", p)))
}

// Il controllo non cambia la fotografia, con e senza -wal: se no la pagina si chiuderebbe da sola ogni cinque secondi.
func TestControlloNonCambiaLaFotografia(t *testing.T) {
	for _, guasto := range []bool{false, true} {
		for _, conWal := range []bool{false, true} {
			p := filepath.Join(t.TempDir(), "gestrip.db")
			databasePieno(t, p, conWal)
			if guasto {
				rovina(t, p, "pagina")
			}
			prima := comeStaIlDatabase(p)
			if err := db.Integro(t.Context(), p); (err != nil) != guasto {
				t.Fatal(err)
			}
			if dopo := comeStaIlDatabase(p); dopo != prima || strings.Contains(prima, "-wal: assente") == conWal {
				t.Errorf("guasto %v, wal %v:\n%s\n%s", guasto, conWal, prima, dopo)
			}
		}
	}
}

// Con un -wal buono si parte. Il controllo si fa una volta, con il lucchetto di serve tenuto e il -wal ancora lì: db.Apri viene dopo.
func TestDatabaseBuonoConIlWal(t *testing.T) {
	p, o, avvisi := corrente(t)
	databasePieno(t, p.db, true)
	volte := 0
	p.l.integro = func(ctx context.Context, f string) error {
		volte++
		if fi, err := os.Lstat(f + "-wal"); err != nil || fi.Size() == 0 {
			t.Errorf("il -wal non c'è più: %v", err)
		}
		if l, err := giornale.EscludiServe(p.dati); err == nil {
			t.Error("lucchetto di serve libero")
			_ = l.Rilascia()
		}
		return db.Integro(ctx, f)
	}
	if err := avviaServe(t, o); err != nil || volte != 1 || strings.Contains(avvisi.String(), "controllo del database") {
		t.Errorf("%v, controlli %d\n%s", err, volte, avvisi)
	}
}

// Un database che manca o di zero byte non è rovinato: si parte come sempre.
func TestDatabaseMancanteOVuoto(t *testing.T) {
	for _, vuoto := range []bool{false, true} {
		p := filepath.Join(t.TempDir(), "gestrip.db")
		if vuoto {
			must(t, os.WriteFile(p, nil, 0o600))
		}
		var avvisi bytes.Buffer
		if err := avviaServe(t, opzioniServe{DB: p, SenzaVolumeCifrato: true, avvisi: &avvisi, fileStatoScambio: filepath.Join(t.TempDir(), "stato.json")}); err != nil {
			t.Errorf("vuoto %v: %v", vuoto, err)
		}
		if strings.Contains(avvisi.String(), "controllo del database") {
			t.Errorf("vuoto %v:\n%s", vuoto, avvisi.String())
		}
	}
}

// corrente è un database buono di una versione corrente, senza operazioni in corso.
func corrente(t *testing.T) (*provaRipresa, opzioniServe, *bytes.Buffer) {
	t.Helper()
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	must(t, os.Remove(filepath.Join(p.dati, giornale.NomeGiornale)))
	databasePieno(t, p.db, false)
	avvisi := &bytes.Buffer{}
	return p, opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: avvisi, versione: "1.5.0", fileStatoScambio: p.stato, ripresa: p.l,
		Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0"}, avvisi
}

// Tempo scaduto o un altro errore: una riga e si parte. Uno stop durante il controllo è uno stop.
func TestControlloNonRiuscito(t *testing.T) {
	for nome, errore := range map[string]error{"tempo scaduto": context.DeadlineExceeded, "altro": errors.New("disco che non risponde")} {
		p, o, avvisi := corrente(t)
		p.l.integro = func(ctx context.Context, _ string) error {
			if fine, ok := ctx.Deadline(); !ok || time.Until(fine) > tempoIntegro {
				t.Error("senza tempo massimo")
			}
			return errore
		}
		if err := avviaServe(t, o); err != nil {
			t.Errorf("%s: %v", nome, err)
		}
		if s := avvisi.String(); righeCon(s, "non so se è intero") != 1 || !strings.Contains(s, errore.Error()) {
			t.Errorf("%s:\n%s", nome, s)
		}
	}

	p, o, avvisi := corrente(t)
	ctx, ferma := context.WithCancel(t.Context())
	defer ferma()
	p.l.integro = func(ctx context.Context, _ string) error { ferma(); return ctx.Err() }
	if err := serve(ctx, o, nil); err != errFermatoInAvvio || strings.Contains(avvisi.String(), "intero") {
		t.Errorf("stop: %v\n%s", err, avvisi)
	}
}

// Permessi sbagliati: come sempre, l'errore di db.Apri e niente pagina.
func TestControlloSenzaPermessi(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root legge tutto")
	}
	p := rovinato(t, "pagina", false)
	must(t, os.Chmod(p, 0))
	if avvisi, err := esceSenzaPagina(t, opzioniServe{DB: p}); errors.Is(err, db.ErrRovinato) || !strings.Contains(avvisi, "non so se è intero") {
		t.Errorf("%v\n%s", err, avvisi)
	}
}

// Un giornale fermo vince; la demo e una versione che non è la corrente non mostrano mai la pagina.
func TestDatabaseRovinatoAltriFermi(t *testing.T) {
	p := rovinato(t, "pagina", false)
	mettiGiornale(t, filepath.Dir(p), interrottaAlPasso2)
	b := blocca(t, opzioniServe{DB: p})
	if _, corpo := richiesta(t, "GET", b.interna+"/"); strings.Contains(corpo, fraseRovinato) || !strings.Contains(corpo, "si è interrotto a metà") {
		t.Errorf("con il giornale fermo:\n%s", corpo)
	}

	demo := filepath.Join(t.TempDir(), "gestrip.db")
	databasePieno(t, demo, false)
	d, err := db.Apri(demo)
	must(t, err)
	_, err = d.Scrittura.Exec(fmt.Sprintf(`PRAGMA application_id = %d`, db.SegnoNegozioFinto))
	must(t, errors.Join(err, d.Chiudi()))
	rovina(t, demo, "pagina")
	if _, err := esceSenzaPagina(t, opzioniServe{DB: demo, Config: configurazione(t, "demo = si\ndemo_ricambio = 2h\n")}); !errors.Is(err, db.ErrRovinato) {
		t.Errorf("demo: %v", err)
	}

	r, o, _ := corrente(t)
	rovina(t, r.db, "pagina")
	o.versione = "1.4.0"
	if _, err := esceSenzaPagina(t, o); !strings.Contains(err.Error(), "quella in uso è la 1.5.0") {
		t.Errorf("versione lanciata a mano: %v", err)
	}
	o.versione = "1.5.0" // la corrente, a mano o da systemd: la pagina
	blocca(t, o)
}

// Con il giornale «in corso» si esce solo se l'aiutante aspetta davvero questa versione; in ogni altro caso la pagina, che non fa
// riavviare serve ogni 30 secondi.
func TestDatabaseRovinatoSottoLAiutante(t *testing.T) {
	const agg, torna = operazioneAggiornamento, operazioneTornaIndietro
	for _, c := range []struct {
		nome, operazione, da, a, programma, esito string
		systemd                                   func(context.Context) (bool, error)
		esce                                      bool
	}{
		{"niente ancora scritto", agg, "1.4.0", "1.5.0", "1.5.0", "", risponde(true, nil), true},
		{"in prova", agg, "1.4.0", "1.5.0", "1.5.0", aggiorna.EsitoProvaInCorso, risponde(true, nil), true},
		{"in ritorno, copia rovinata", agg, "1.4.0", "1.5.0", "1.4.0", aggiorna.EsitoRitornoInCorso, risponde(true, nil), true},
		{"torna-indietro in ritorno", torna, "1.4.0", "1.3.0", "1.3.0", aggiorna.EsitoRitornoInCorso, risponde(true, nil), true},
		{"in rientro", torna, "1.4.0", "1.3.0", "1.4.0", aggiorna.EsitoRientroInCorso, risponde(true, nil), true},
		{"aiutante morto, comando vivo", agg, "1.4.0", "1.5.0", "1.5.0", aggiorna.EsitoProvaInCorso, risponde(false, nil), false},
		{"systemctl non risponde", agg, "1.4.0", "1.5.0", "1.5.0", aggiorna.EsitoProvaInCorso, risponde(true, errors.New("guasto finto")), false},
		{"già riuscito", agg, "1.4.0", "1.5.0", "1.5.0", aggiorna.EsitoRiuscito, risponde(true, nil), false},
		{"già ritornato", agg, "1.4.0", "1.5.0", "1.4.0", aggiorna.EsitoRitornato, risponde(true, nil), false},
		{"fallito prima", agg, "1.4.0", "1.5.0", "1.4.0", aggiorna.EsitoFallitoPrima, risponde(true, nil), false},
		{"già rientrato", torna, "1.4.0", "1.3.0", "1.4.0", aggiorna.EsitoRientrato, risponde(true, nil), false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaRipresa(t, c.operazione, c.a, c.programma)
			databasePieno(t, p.db, false)
			rovina(t, p.db, "pagina")
			if c.esito != "" {
				sc := aggiorna.Scambio{Esito: c.esito, Id: idRipresa, Da: c.da, A: c.a}
				if c.operazione == torna {
					sc.Riferimento = idRipresaAlt
				}
				p.esito(t, sc)
			}
			l, err := giornale.Prendi(p.dati)
			must(t, err)
			la, err := giornale.PrendiAggiornamento(p.dati)
			must(t, err)
			t.Cleanup(func() { must(t, errors.Join(la.Rilascia(), l.Rilascia())) })
			conAiutante(t, c.systemd)
			o := opzioniServe{DB: p.db, versione: c.programma, fileStatoScambio: p.stato, ripresa: p.l}
			if c.esce {
				if _, err := esceSenzaPagina(t, o); !errors.Is(err, db.ErrRovinato) {
					t.Errorf("%v", err)
				}
				return
			}
			b := blocca(t, o)
			if _, corpo := richiesta(t, "GET", b.interna+"/"); !strings.Contains(corpo, fraseRovinato) {
				t.Errorf("%s", corpo)
			}
			b.guarda(t)
			b.guarda(t) // resta su
		})
	}
}

// Blackout durante la prova, con il database rovinato. Prima la richiesta di ripresa e la pagina del giornale; poi l'aiutante, che tiene
// lui i lucchetti, riavvia la nuova, che esce; se il ritorno è vietato scrive «fallito», lascia i lucchetti e riaccende: di nuovo la pagina.
func TestDatabaseRovinatoDopoUnBlackoutInProva(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	databasePieno(t, p.db, false)
	rovina(t, p.db, "pagina")
	sc := aggiorna.Scambio{Esito: aggiorna.EsitoProvaInCorso, Id: idRipresa, Da: "1.4.0", A: "1.5.0"}
	p.esito(t, sc)
	conAiutante(t, risponde(false, nil))
	o := opzioniServe{DB: p.db, versione: "1.5.0", fileStatoScambio: p.stato, ripresa: p.l}
	paginaDelGiornale := func(o opzioniServe) {
		t.Helper()
		b := blocca(t, o)
		if _, corpo := richiesta(t, "GET", b.interna+"/"); !strings.Contains(corpo, "si è interrotto a metà") {
			t.Errorf("%s", corpo)
		}
		b.ferma()
		b.esce(t, nil)
	}
	paginaDelGiornale(o)
	if p.richiesta(t) == nil {
		t.Fatal("ripresa non chiesta")
	}

	// La versione che riparte, con l'aiutante che la aspetta.
	must(t, os.Remove(filepath.Join(p.l.richieste, scambio.NomeRichiesta)))
	conAiutante(t, risponde(true, nil))
	l, err := giornale.Prendi(p.dati)
	must(t, err)
	la, err := giornale.PrendiAggiornamento(p.dati)
	must(t, err)
	if _, err := esceSenzaPagina(t, o); !errors.Is(err, db.ErrRovinato) {
		t.Errorf("%v", err)
	}
	sc.Esito = aggiorna.EsitoFallito
	p.esito(t, sc)
	must(t, errors.Join(la.Rilascia(), l.Rilascia()))
	paginaDelGiornale(o)
}

// Il comando muore e l'aiutante resta vivo ad aspettare la nuova: il giornale è «interrotta» e vince lui. La ripresa la chiede serve,
// una volta sola, e l'aiutante la legge quando ha finito.
func TestDatabaseRovinatoComandoMortoAiutanteVivo(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoProvaInCorso, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
	p.l.integro = func(context.Context, string) error { t.Error("database controllato"); return nil }
	conAiutante(t, risponde(true, nil))
	for range 2 {
		b := blocca(t, opzioniServe{DB: p.db, versione: "1.5.0", fileStatoScambio: p.stato, ripresa: p.l})
		if codice, corpo := richiesta(t, "GET", b.interna+"/healthz"); codice != 503 || corpo == "ok" {
			t.Errorf("salute %d %q", codice, corpo)
		}
		if p.richiesta(t) == nil {
			t.Error("ripresa non chiesta")
		}
		b.ferma()
		b.esce(t, nil)
	}
}

// La prova finita dalla ripresa: il controllo si fa una volta sola e il registro lo dice una volta sola. Il giornale si chiude come
// prima e poi si mostra la pagina, che non si chiude per quella scrittura. Se fra i due il file cambia si ricontrolla.
func TestDatabaseRovinatoDopoLaRipresa(t *testing.T) {
	prepara := func(t *testing.T) (*provaRipresa, opzioniServe, *int) {
		p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
		databasePieno(t, p.db, false)
		p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idRipresa, Da: "1.4.0", A: "1.5.0", Messaggio: aggiorna.InizioProvaRipresa + "x"})
		volte := 0
		p.l.integro = func(ctx context.Context, f string) error { volte++; return db.Integro(ctx, f) }
		return p, opzioniServe{DB: p.db, versione: "1.5.0", fileStatoScambio: p.stato, ripresa: p.l}, &volte
	}
	t.Run("rovinato", func(t *testing.T) {
		p, o, volte := prepara(t)
		rovina(t, p.db, "pagina")
		b := blocca(t, o)
		b.guarda(t)
		b.guarda(t)
		if _, corpo := richiesta(t, "GET", b.interna+"/"); !strings.Contains(corpo, fraseRovinato) {
			t.Errorf("%s", corpo)
		}
		b.ferma()
		b.esce(t, nil)
		if s := b.avvisi.String(); *volte != 1 || righeCon(s, "è rovinato") != 1 || giornale.Leggi(p.dati).Stato != giornale.Riuscita {
			t.Errorf("controlli %d, giornale %v\n%s", *volte, giornale.Leggi(p.dati).Stato, s)
		}
	})
	t.Run("tempo scaduto", func(t *testing.T) {
		p, o, _ := prepara(t)
		volte := 0
		p.l.integro = func(context.Context, string) error { volte++; return context.DeadlineExceeded }
		var avvisi bytes.Buffer
		o.SenzaVolumeCifrato, o.avvisi = true, &avvisi
		if err := avviaServe(t, o); err != nil || volte != 1 || righeCon(avvisi.String(), "non so se è intero") != 1 {
			t.Errorf("%v, controlli %d\n%s", err, volte, avvisi.String())
		}
	})
	t.Run("il file cambia dopo", func(t *testing.T) {
		p, o, _ := prepara(t)
		volte := 0
		p.l.integro = func(ctx context.Context, f string) error {
			volte++
			err := db.Integro(ctx, f)
			if volte == 1 {
				rovina(t, f, "pagina")
			}
			return err
		}
		blocca(t, o)
		if volte != 2 {
			t.Errorf("controlli %d", volte)
		}
	})
}

// gestrip torna-indietro con il database attuale rovinato: l'anteprima va, il ritorno no, perché prima vuole un backup verificato. Con il
// giornale ancora aperto si ferma prima, già all'anteprima: chiuderlo non toglie nessuna strada.
func TestTornaIndietroConIlDatabaseRovinato(t *testing.T) {
	p := nuovaProvaTorna(t)
	databasePieno(t, p.db, false)
	rovina(t, p.db, "pagina")
	p.a.backup = func(ctx context.Context, l *backup.Lucchetto, d *db.DB, _ string, out io.Writer) error {
		_, err := backup.Giro{Lucchetto: l, DB: d, Archivio: media.Nuovo(media.CartellaDi(d.Percorso())), Cartella: t.TempDir()}.Esegui(ctx)
		return err
	}
	if out, err := p.torna("", false); err != nil {
		t.Errorf("anteprima: %v\n%s", err, out)
	}
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || !strings.Contains(err.Error(), "backup non riuscito, niente cambiato") {
		t.Errorf("ritorno: %v", err)
	}
	let := giornale.Leggi(p.dati)
	if let.Stato != giornale.FallitaConRitorno || !strings.Contains(let.Reg.Errore, "risulta rovinato. Chiama chi ti aiuta") || strings.Contains(let.Reg.Errore, "Tree") {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, err := os.Lstat(filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase)); err != nil {
		t.Errorf("la copia di prima: %v", err)
	}

	p = nuovaProvaTorna(t)
	mettiGiornale(t, p.dati, func(r *giornale.Registrazione) { r.Id = idAggiorna; interrottaAlPasso2(r) })
	if _, err := p.torna("", false); err == nil || !strings.Contains(err.Error(), "ferma GestRip") {
		t.Errorf("a giornale aperto: %v", err)
	}
}

// gestrip backup dalla console: le parole per il titolare, nessun archivio.
func TestComandoBackupDatabaseRovinato(t *testing.T) {
	p, dest := rovinato(t, "pagina", false), t.TempDir()
	var out bytes.Buffer
	err := faiBackup(t.Context(), opzioniBackup{DB: p, Cartella: dest}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "Il database, cioè l'archivio di clienti e riparazioni, risulta rovinato.") || strings.Contains(err.Error(), "Tree") {
		t.Errorf("%v\n%s", err, out.String())
	}
	if voci, err := os.ReadDir(dest); err != nil || len(voci) > 1 { // al più il lucchetto della cartella
		t.Errorf("%v %v", voci, err)
	}
}

// Il giornale cambia mentre si controlla (muore il comando, che teneva i lucchetti): vince il giornale di adesso. Il database sano non si
// apre, e di quello rovinato il registro non parla.
func TestGiornaleCambiatoDuranteIlControllo(t *testing.T) {
	for _, guasto := range []bool{false, true} {
		p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
		databasePieno(t, p.db, true)
		if guasto {
			rovina(t, p.db, "pagina")
		}
		p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoProvaInCorso, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
		l, err := giornale.Prendi(p.dati)
		must(t, err)
		la, err := giornale.PrendiAggiornamento(p.dati)
		must(t, err)
		conAiutante(t, risponde(true, nil))
		prima := comeStaIlDatabase(p.db)
		p.l.integro = func(ctx context.Context, f string) error {
			must(t, errors.Join(la.Rilascia(), l.Rilascia()))
			return db.Integro(ctx, f)
		}
		avvisi, err := esceSenzaPagina(t, opzioniServe{DB: p.db, versione: "1.5.0", fileStatoScambio: p.stato, ripresa: p.l})
		if err == nil || errors.Is(err, db.ErrRovinato) || !strings.Contains(err.Error(), "GestRip non parte: ") || strings.Contains(avvisi, "è rovinato") {
			t.Errorf("guasto %v: %v\n%s", guasto, err, avvisi)
		}
		if comeStaIlDatabase(p.db) != prima {
			t.Errorf("guasto %v: database toccato", guasto)
		}
	}
}

// Un database di zero byte dopo che il negozio ha lavorato è rovinato: lo dicono il lucchetto dei backup, che serve crea dopo le
// migrazioni, o una foto. Senza nessuno dei due è una prima installazione interrotta, e si parte.
func TestDatabaseDiZeroByte(t *testing.T) {
	vuoto := func(t *testing.T) string {
		p := filepath.Join(t.TempDir(), "gestrip.db")
		must(t, os.WriteFile(p, nil, 0o600))
		return p
	}
	pagina := func(t *testing.T, p string) {
		t.Helper()
		b := blocca(t, opzioniServe{DB: p})
		if _, corpo := richiesta(t, "GET", b.interna+"/"); !strings.Contains(corpo, fraseRovinato) || strings.Contains(corpo, "0 byte") {
			t.Errorf("%s", corpo)
		}
		b.ferma()
		b.esce(t, nil)
		if fi, err := os.Lstat(p); err != nil || fi.Size() != 0 || righeCon(b.avvisi.String(), "è vuoto (0 byte)") != 1 {
			t.Errorf("%v\n%s", err, b.avvisi)
		}
	}
	t.Run("dopo una prima installazione vera", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "gestrip.db")
		o := opzioniServe{DB: p, SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: filepath.Join(t.TempDir(), "stato.json")}
		must(t, avviaServe(t, o))
		must(t, os.Truncate(p, 0))
		pagina(t, p)
	})
	t.Run("con una foto e un -wal vuoto", func(t *testing.T) {
		p := vuoto(t)
		must(t, os.WriteFile(p+"-wal", nil, 0o600))
		_, err := media.Nuovo(media.CartellaDi(p)).Salva([]byte("foto inventata"))
		must(t, err)
		pagina(t, p)
	})
	t.Run("con un -wal pieno, che resta", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "gestrip.db")
		databasePieno(t, p, true)
		must(t, errors.Join(os.Truncate(p, 0), os.WriteFile(filepath.Join(filepath.Dir(p), backup.LucchettoBackup), nil, 0o600)))
		wal, err := os.ReadFile(p + "-wal")
		must(t, err)
		pagina(t, p)
		if dopo, err := os.ReadFile(p + "-wal"); err != nil || !bytes.Equal(dopo, wal) {
			t.Errorf("il -wal è cambiato: %v", err)
		}
	})
	t.Run("segno che non si legge", func(t *testing.T) {
		p := vuoto(t)
		must(t, os.WriteFile(media.CartellaDi(p), nil, 0o600)) // un file al posto della cartella
		pagina(t, p)
	})
	t.Run("prima installazione interrotta", func(t *testing.T) {
		p := vuoto(t)
		for _, d := range []string{"media", "secrets"} { // nascono anche prima del database
			must(t, os.Mkdir(filepath.Join(filepath.Dir(p), d), 0o700))
		}
		l, err := giornale.TieniServe(filepath.Dir(p))
		must(t, errors.Join(err, l.Rilascia()))
		if err := avviaServe(t, opzioniServe{DB: p, SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: filepath.Join(t.TempDir(), "stato.json")}); err != nil {
			t.Errorf("non parte: %v", err)
		}
	})
}

// I comandi della console guardano prima di prendere il lucchetto dei backup, che è il segno, e di aprire, che riempirebbe il file o
// cancellerebbe il -wal. Senza segno chiedono di avviare serve e non lasciano segni.
func TestComandiDatabaseDiZeroByte(t *testing.T) {
	for _, segno := range []bool{true, false} {
		dati := t.TempDir()
		p, l, wal := filepath.Join(dati, "gestrip.db"), filepath.Join(dati, backup.LucchettoBackup), []byte("ultime scritture")
		must(t, errors.Join(os.WriteFile(p, nil, 0o600), os.WriteFile(p+"-wal", wal, 0o600)))
		if segno {
			must(t, os.WriteFile(l, nil, 0o600))
		}
		_, errGuardia := guardiaConsole(p, false)
		for nome, err := range map[string]error{"backup": faiBackup(t.Context(), opzioniBackup{DB: p, Cartella: t.TempDir()}, io.Discard),
			"prova-backup": provaBackup(t.Context(), opzioniProvaBackup{DB: p, Chiavetta: t.TempDir()}, io.Discard),
			"chiave-sftp":  chiaveSFTP(opzioniChiaveSFTP{DB: p}, io.Discard),
			"guardia":      errGuardia, "aggiorna e torna-indietro": databaseNonVuoto(p, false)} {
			if err == nil || (err.Error() == backup.TestoRovinato) != segno || (!segno && !strings.Contains(err.Error(), "«gestrip serve»")) {
				t.Errorf("%s, segno %v: %v", nome, segno, err)
			}
		}
		// verifica-backup serve proprio con il database rovinato.
		visto := false
		vera := verificaArchivio
		verificaArchivio = func(context.Context, string, string) (backup.Verificato, error) {
			visto = true
			return backup.Verificato{}, nil
		}
		err := verificaBackup(t.Context(), opzioniVerificaBackup{DB: p, Archivio: "x.tar.age"}, io.Discard)
		verificaArchivio = vera
		if (err == nil) != segno || visto != segno || (err != nil && strings.Contains(err.Error(), "sposta")) {
			t.Errorf("verifica-backup, segno %v: %v", segno, err)
		}
		fi, err := os.Lstat(p)
		dopo, errW := os.ReadFile(p + "-wal")
		_, errL := os.Lstat(l)
		if errors.Join(err, errW) != nil || fi.Size() != 0 || !bytes.Equal(dopo, wal) || (errL == nil) != segno {
			t.Errorf("segno %v: qualcosa è cambiato: %v %v %v", segno, err, errW, errL)
		}
	}
}

// aggiorna e torna-indietro non passano da guardiaConsole: guardano da soli, prima del lucchetto dei backup e di aprire.
func TestAggiornaETornaDatabaseDiZeroByte(t *testing.T) {
	for nome, prova := range map[string]func(*testing.T) (*provaAggiorna, func() (string, error)){
		"aggiorna": func(t *testing.T) (*provaAggiorna, func() (string, error)) {
			p := nuovaProvaAggiorna(t)
			return p, p.esegui
		},
		"torna-indietro": func(t *testing.T) (*provaAggiorna, func() (string, error)) {
			p := nuovaProvaTorna(t)
			return p, func() (string, error) { return p.torna("TORNA-INDIETRO", true) }
		},
	} {
		for _, segno := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s segno %v", nome, segno), func(t *testing.T) {
				p, esegui := prova(t)
				l, wal := filepath.Join(p.dati, backup.LucchettoBackup), []byte("ultime scritture")
				_ = os.Remove(l)
				must(t, errors.Join(os.RemoveAll(media.CartellaDi(p.db)), os.WriteFile(p.db, nil, 0o600), os.WriteFile(p.db+"-wal", wal, 0o600)))
				if segno {
					must(t, os.WriteFile(l, nil, 0o600))
				}
				voluto := "«gestrip serve»"
				if segno {
					voluto = backup.TestoRovinato
				}
				if out, err := esegui(); err == nil || !strings.Contains(err.Error(), voluto) {
					t.Errorf("%v\n%s", err, out)
				}
				fi, err := os.Lstat(p.db)
				dopo, errW := os.ReadFile(p.db + "-wal")
				_, errL := os.Lstat(l)
				if errors.Join(err, errW) != nil || fi.Size() != 0 || !bytes.Equal(dopo, wal) || (errL == nil) != segno {
					t.Errorf("qualcosa è cambiato: %v %v %v", err, errW, errL)
				}
			})
		}
	}
}

// La copia che fa l'aiutante: il database si è vuotato dopo il backup dell'aggiornamento. Niente cartella, niente apertura.
func TestCopiaPerIlRitornoDatabaseDiZeroByte(t *testing.T) {
	p := databaseVuoto(t)
	dati := filepath.Dir(p)
	aggiornamentoVivo(t, dati, operazioneAggiornamento, idAggiorna)
	must(t, errors.Join(os.WriteFile(filepath.Join(dati, backup.LucchettoBackup), nil, 0o600), os.WriteFile(p, nil, 0o600),
		os.WriteFile(p+"-wal", []byte("ultime scritture"), 0o600)))
	prima := fotografia(t, dati)
	if err := comandoCopiaPerIlRitorno(t.Context(), []string{idAggiorna}, dati, clock.Sistema{}); err == nil || !strings.Contains(err.Error(), backup.TestoRovinato) {
		t.Errorf("%v", err)
	}
	if dopo := fotografia(t, dati); dopo != prima {
		t.Errorf("cambiata:\n%s\n%s", prima, dopo)
	}
}

// Un giornale fermo vince anche sul file vuoto: niente consiglio di spostarlo.
func TestGiornaleFermoVinceSulFileVuoto(t *testing.T) {
	dati := t.TempDir()
	p := filepath.Join(dati, "gestrip.db")
	must(t, os.WriteFile(p, nil, 0o600))
	mettiGiornale(t, dati, interrottaAlPasso2)
	var f *giornaleFermoConsole
	if _, err := guardiaConsole(p, false); !errors.As(err, &f) {
		t.Errorf("%v", err)
	}
}

// Un rifiuto della guardia lascia il lucchetto delle operazioni, anche per verifica-backup.
func TestGuardiaSulFileVuotoLasciaIlLucchetto(t *testing.T) {
	for _, ancheFermo := range []bool{false, true} {
		p := filepath.Join(t.TempDir(), "gestrip.db")
		must(t, os.WriteFile(p, nil, 0o600))
		if _, err := guardiaConsole(p, ancheFermo); err == nil {
			t.Fatalf("%v: non rifiuta", ancheFermo)
		}
		l, err := giornale.Prendi(filepath.Dir(p))
		if err != nil {
			t.Fatalf("%v: %v", ancheFermo, err)
		}
		must(t, l.Rilascia())
	}
}

// Il dettaglio tecnico va su stderr, il titolare legge le sue parole. Quello che non è un file normale lo dice chi apre.
func TestDatabaseNonVuotoDettaglio(t *testing.T) {
	dati := t.TempDir()
	p := filepath.Join(dati, "gestrip.db")
	must(t, errors.Join(os.WriteFile(p, nil, 0o600), os.WriteFile(filepath.Join(dati, backup.LucchettoBackup), nil, 0o600)))
	f, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	must(t, err)
	vero := os.Stderr
	os.Stderr = f
	errVuoto := databaseNonVuoto(p, false)
	os.Stderr = vero
	must(t, f.Close())
	b, err := os.ReadFile(f.Name())
	must(t, err)
	if errVuoto == nil || errVuoto.Error() != backup.TestoRovinato || righeCon(string(b), "è vuoto (0 byte), ma il negozio ha già lavorato") != 1 {
		t.Errorf("%v\n%s", errVuoto, b)
	}
	must(t, errors.Join(os.Remove(p), syscall.Mkfifo(p, 0o600)))
	if err := databaseNonVuoto(p, false); err != nil {
		t.Errorf("fifo: %v", err)
	}
}
