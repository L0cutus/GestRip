//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/web"
)

// serveBloccato è un serve che mostra la pagina di blocco, con gli sguardi al giornale dati a mano.
type serveBloccato struct {
	interna, pubblica string
	avvisi            *bytes.Buffer // da leggere dopo l'uscita
	sguardi           chan struct{}
	finito            chan error
	ferma             context.CancelFunc
}

// blocca lancia serve con o e pretende la pagina di blocco.
func blocca(t *testing.T, o opzioniServe) *serveBloccato {
	t.Helper()
	ctx, ferma := context.WithCancel(context.Background())
	b := &serveBloccato{avvisi: &bytes.Buffer{}, sguardi: make(chan struct{}), finito: make(chan error, 1), ferma: ferma}
	if o.fileStatoScambio == "" {
		o.fileStatoScambio = filepath.Join(t.TempDir(), "stato.json")
	}
	// Con radiceSistema è il PC del negozio: niente -senza-volume-cifrato.
	o.Interna, o.Pubblica, o.SenzaVolumeCifrato, o.avvisi = "127.0.0.1:0", "127.0.0.1:0", o.radiceSistema == "", b.avvisi
	aperta := make(chan [2]string, 1)
	o.conBlocco = func(i, p net.Addr) { aperta <- [2]string{"http://" + i.String(), "http://" + p.String()} }
	o.aspettaBlocco = func(ctx context.Context) bool {
		select {
		case <-b.sguardi:
			return true
		case <-ctx.Done():
			return false
		}
	}
	uscito := make(chan struct{})
	go func() {
		b.finito <- serve(ctx, o, func(net.Addr, net.Addr) { t.Error("serve è partito davvero"); ferma() })
		close(uscito)
	}()
	t.Cleanup(func() { ferma(); <-uscito })
	select {
	case a := <-aperta:
		b.interna, b.pubblica = a[0], a[1]
	case err := <-b.finito:
		t.Fatalf("serve è uscito senza pagina: %v\n%s", err, b.avvisi)
	case <-time.After(20 * time.Second):
		t.Fatal("la pagina di blocco non si apre")
	}
	return b
}

// guarda comincia uno sguardo ai due file; quando ne comincia un altro il primo è finito.
func (b *serveBloccato) guarda(t *testing.T) {
	t.Helper()
	select {
	case b.sguardi <- struct{}{}:
	case err := <-b.finito:
		t.Fatalf("serve è uscito: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("nessuno guarda il giornale")
	}
}

// siAccorge: dopo un cambio serve esce per riavviarsi, al più dopo uno sguardo.
func (b *serveBloccato) siAccorge(t *testing.T) {
	t.Helper()
	select {
	case b.sguardi <- struct{}{}:
	case err := <-b.finito: // l'ha visto lo sguardo di prima
		b.finito <- err
	case <-time.After(20 * time.Second):
		t.Fatal("nessuno guarda il giornale")
	}
	b.esce(t, errFermoCambiato)
}

func (b *serveBloccato) esce(t *testing.T, voluto error) {
	t.Helper()
	select {
	case err := <-b.finito:
		b.finito <- err
		if err != voluto {
			t.Errorf("uscita %v, voluta %v", err, voluto)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("serve resta sulla pagina di blocco")
	}
}

// impronta è ogni voce della cartella con permessi, data, e contenuto.
func impronta(t *testing.T, dir string) string {
	t.Helper()
	var s strings.Builder
	must(t, filepath.WalkDir(dir, func(p string, v fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := v.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(&s, "%s %v %v", p, fi.Mode(), fi.ModTime().UnixNano())
		if fi.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			fmt.Fprintf(&s, " %x", b)
		}
		s.WriteByte('\n')
		return nil
	}))
	return s.String()
}

func fermi() map[string]func(t *testing.T, dati string) {
	return map[string]func(t *testing.T, dati string){
		"interrotta": func(t *testing.T, dati string) { mettiGiornale(t, dati, interrottaAlPasso2) },
		"fallita senza ritorno": func(t *testing.T, dati string) {
			mettiGiornale(t, dati, func(r *giornale.Registrazione) { r.Esito, r.Errore = giornale.EsitoFallitaSenzaRitorno, "x" })
		},
		"illeggibile": func(t *testing.T, dati string) {
			must(t, os.WriteFile(filepath.Join(dati, giornale.NomeGiornale), []byte(`{"formato":1,"oper`), 0o600))
		},
	}
}

// Per ogni stato fermo le due facce rispondono 503 a tutto, i lucchetti restano liberi e la cartella dei dati è uguale prima e dopo:
// né database, né lucchetti, né date cambiate.
func TestPaginaDiBloccoNonToccaNiente(t *testing.T) {
	frasi := map[string]string{"interrotta": "si è interrotto a metà", "fallita senza ritorno": "aggiornamento non è riuscito",
		"illeggibile": "è rovinato"}
	for nome, prepara := range fermi() {
		for _, conDatabase := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, database %v", nome, conDatabase), func(t *testing.T) {
				dati := t.TempDir()
				prepara(t, dati)
				if conDatabase { // un file qualunque: se qualcuno lo aprisse come database si vedrebbe
					must(t, os.WriteFile(filepath.Join(dati, "gestrip.db"), []byte("database finto"), 0o600))
				}
				prima := impronta(t, dati)
				b := blocca(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db")})
				for _, metodo := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
					for _, percorso := range []string{"/", "/login", "/buste/nuova", "/healthz", "/r/TOKEN", "/g/x"} {
						for _, faccia := range []string{b.interna, b.pubblica} {
							if codice, corpo := richiesta(t, metodo, faccia+percorso); codice != http.StatusServiceUnavailable || corpo == "ok" {
								t.Errorf("%s %s%s: %d %q", metodo, faccia, percorso, codice, corpo)
							}
						}
					}
				}
				if _, corpo := richiesta(t, "GET", b.interna+"/"); !strings.Contains(corpo, frasi[nome]) {
					t.Errorf("pagina:\n%s", corpo)
				}
				if _, corpo := richiesta(t, "GET", b.pubblica+"/r/TOKEN"); corpo != "Questa pagina è momentaneamente in manutenzione. Riprova più tardi o contatta il negozio.\n" {
					t.Errorf("clienti: %q", corpo)
				}
				b.guarda(t)
				b.guarda(t) // il primo sguardo è finito
				if dopo := impronta(t, dati); dopo != prima {
					t.Errorf("cartella dei dati cambiata:\n%s\n%s", prima, dopo)
				}
				l, err := giornale.Prendi(dati)
				must(t, err)
				la, err := giornale.PrendiAggiornamento(dati)
				must(t, err)
				b.guarda(t) // con i lucchetti presi da altri non cambia niente
				b.guarda(t)
				must(t, errors.Join(la.Rilascia(), l.Rilascia()))
				b.ferma() // systemctl stop
				b.esce(t, nil)
			})
		}
	}
}

// «gestrip giornale risolvi» con la pagina accesa riesce al primo colpo, e la pagina se ne va con un errore perché systemd riavvii;
// l'avvio dopo non è più fermo per il giornale.
func TestPaginaDiBloccoRisoltoAMano(t *testing.T) {
	for nome, prepara := range fermi() {
		t.Run(nome, func(t *testing.T) {
			dati := t.TempDir()
			prepara(t, dati)
			db, stato := filepath.Join(dati, "gestrip.db"), filepath.Join(t.TempDir(), "stato.json")
			b := blocca(t, opzioniServe{DB: db, fileStatoScambio: stato})
			must(t, comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: db, Conferma: parolaRisolto}, io.Discard, clock.NuovoFinto(oraGiornale)))
			b.siAccorge(t)
			if err := avviaServe(t, opzioniServe{DB: db, SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: stato}); err != nil {
				t.Errorf("dopo la risoluzione serve non parte: %v", err)
			}
		})
	}
}

// Ogni cambio di uno dei due file fa uscire, anche se il giornale resta fermo; riscriverli uguali no.
func TestPaginaDiBloccoSiAccorgeDeiCambi(t *testing.T) {
	giornaleDi := func(dati, _ string) string { return filepath.Join(dati, giornale.NomeGiornale) }
	statoDi := func(_, stato string) string { return stato }
	scrivi := func(testo string) func(*testing.T, string) {
		return func(t *testing.T, f string) { must(t, os.WriteFile(f, []byte(testo), 0o600)) }
	}
	riscrivi := func(t *testing.T, f string) {
		b, err := os.ReadFile(f)
		must(t, errors.Join(err, os.WriteFile(f+".x", b, 0o600), os.Rename(f+".x", f)))
	}
	for _, c := range []struct {
		nome     string
		file     func(dati, stato string) string
		conStato bool
		cambia   func(*testing.T, string)
		esce     bool
	}{
		{"giornale tolto", giornaleDi, false, func(t *testing.T, f string) { must(t, os.Remove(f)) }, true},
		{"giornale rovinato", giornaleDi, false, scrivi("{"), true},
		{"giornale con un byte in più", giornaleDi, false, func(t *testing.T, f string) {
			b, err := os.ReadFile(f)
			must(t, errors.Join(err, os.WriteFile(f, append(b, '\n'), 0o600)))
		}, true},
		{"giornale diventato una pipe", giornaleDi, false, func(t *testing.T, f string) {
			must(t, errors.Join(os.Remove(f), syscall.Mkfifo(f, 0o600)))
		}, true},
		{"giornale riscritto uguale", giornaleDi, false, riscrivi, false},
		{"stato comparso", statoDi, false, scrivi("{}"), true},
		{"stato cambiato", statoDi, true, scrivi("{ }"), true},
		{"stato tolto", statoDi, true, func(t *testing.T, f string) { must(t, os.Remove(f)) }, true},
		{"stato riscritto uguale", statoDi, true, riscrivi, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			dati, stato := t.TempDir(), filepath.Join(t.TempDir(), "stato.json")
			mettiGiornale(t, dati, interrottaAlPasso2)
			if c.conStato {
				must(t, os.WriteFile(stato, []byte("{}"), 0o600))
			}
			b := blocca(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), fileStatoScambio: stato})
			c.cambia(t, c.file(dati, stato))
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

// Un cambio fatto mentre serve chiede la ripresa, o mentre apre le facce, si vede al primo sguardo, senza aspettare. Se i byte di
// partenza si leggessero dopo, la pagina resterebbe per sempre.
func TestPaginaDiBloccoCambioPrimaDellApertura(t *testing.T) {
	for _, quando := range []string{"mentre chiede la ripresa", "mentre apre le facce"} {
		t.Run(quando, func(t *testing.T) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			certifica := func() {
				p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
			}
			o := opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: io.Discard, versione: "1.4.0", fileStatoScambio: p.stato, ripresa: p.l,
				Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", aspettaBlocco: func(ctx context.Context) bool { <-ctx.Done(); return false }}
			if quando == "mentre chiede la ripresa" {
				p.l.accensione = func() (string, error) { certifica(); return "prima", nil }
			} else {
				o.ascolta = func(rete, indirizzo string) (net.Listener, error) {
					if s := giornale.Leggi(p.dati).Stato; s != giornale.Interrotta {
						t.Errorf("giornale %v", s)
					}
					certifica()
					return net.Listen(rete, indirizzo)
				}
			}
			ctx, ferma := context.WithTimeout(context.Background(), 20*time.Second)
			defer ferma()
			if err := serve(ctx, o, nil); err != errFermoCambiato {
				t.Errorf("uscita %v", err)
			}
		})
	}
}

// La ripresa della 269 con la pagina accesa: serve chiede e mostra la pagina, l'aiutante scrive l'esito, la pagina se ne va e
// l'avvio dopo chiude il giornale.
func TestPaginaDiBloccoLasciaRipartireLaRipresa(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	o := opzioniServe{DB: p.db, versione: "1.4.0", fileStatoScambio: p.stato, ripresa: p.l}
	b := blocca(t, o)
	if p.richiesta(t) == nil {
		t.Fatal("la pagina è aperta e la ripresa non è stata chiesta")
	}
	p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
	b.siAccorge(t)
	metteUnDatabaseVero(t, p.db)
	o.SenzaVolumeCifrato, o.avvisi = true, io.Discard
	if err := avviaServe(t, o); err != nil || giornale.Leggi(p.dati).Stato != giornale.FallitaConRitorno {
		t.Errorf("secondo avvio: %v, giornale %v", err, giornale.Leggi(p.dati).Stato)
	}
}

// metteUnDatabaseVero mette al posto del database finto uno vero e vuoto, su cui serve parte.
func metteUnDatabaseVero(t *testing.T, p string) {
	t.Helper()
	must(t, os.Remove(p))
	d, err := db.Apri(p)
	must(t, err)
	must(t, d.Chiudi())
}

// Una richiesta di ripresa tolta dall'aiutante e mai provata non cambia nessuno dei due file. Dopo dieci minuti si esce lo stesso, e
// l'avvio nuovo la chiede di nuovo.
func TestPaginaDiBloccoRiprovaOgniTanto(t *testing.T) {
	if d := sguardiDelBlocco * ogniQuantoIlBlocco; d != 10*time.Minute || int(scambio.TempoAvvio/d)+1 >= scambio.RiavviiMassimi {
		t.Errorf("ogni %v: l'aiutante aspetta %v e conta fino a %d riavvii", d, scambio.TempoAvvio, scambio.RiavviiMassimi)
	}
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
	o := opzioniServe{DB: p.db, versione: "1.4.0", fileStatoScambio: p.stato, ripresa: p.l}
	b := blocca(t, o)
	must(t, os.Remove(filepath.Join(p.l.richieste, scambio.NomeRichiesta)))
	for range sguardiDelBlocco {
		b.guarda(t)
	}
	b.esce(t, errBloccoDaRifare)
	blocca(t, o)
	if p.richiesta(t) == nil {
		t.Error("l'avvio nuovo non ha chiesto la ripresa")
	}
}

// Fermato mentre la pagina si sta già chiudendo per un cambio: è uno stop, non un errore per cui systemd riavvia. Una connessione
// aperta e muta tiene in attesa la chiusura.
func TestPaginaDiBloccoFermataMentreSiChiude(t *testing.T) {
	dati := t.TempDir()
	mettiGiornale(t, dati, interrottaAlPasso2)
	b := blocca(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db")})
	indirizzo := strings.TrimPrefix(b.interna, "http://")
	muta, err := net.Dial("tcp", indirizzo)
	must(t, err)
	// Una richiesta finita dopo: anche la connessione muta, più vecchia, è già stata accettata.
	resp, err := http.Get(b.interna + "/healthz")
	must(t, err)
	must(t, resp.Body.Close())
	must(t, os.Remove(filepath.Join(dati, giornale.NomeGiornale)))
	b.guarda(t)
	for fine := time.Now().Add(20 * time.Second); ; { // chiusa la porta, la chiusura è cominciata
		c, err := net.Dial("tcp", indirizzo)
		if err != nil {
			break
		}
		must(t, c.Close())
		if time.Now().After(fine) {
			t.Fatal("la pagina non si chiude")
		}
	}
	b.ferma()
	must(t, muta.Close())
	b.esce(t, nil)
}

// All'uscita chi guarda i due file ha finito.
func TestPaginaDiBloccoAspettaChiGuarda(t *testing.T) {
	dati := t.TempDir()
	mettiGiornale(t, dati, interrottaAlPasso2)
	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	var finito atomic.Bool
	err := serve(ctx, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", SenzaVolumeCifrato: true,
		avvisi: io.Discard, fileStatoScambio: filepath.Join(t.TempDir(), "stato.json"), conBlocco: func(net.Addr, net.Addr) { ferma() },
		aspettaBlocco: func(ctx context.Context) bool {
			<-ctx.Done()
			time.Sleep(200 * time.Millisecond)
			finito.Store(true)
			return false
		}}, func(net.Addr, net.Addr) { t.Error("serve è partito davvero") })
	if err != nil || !finito.Load() {
		t.Errorf("uscita %v, chi guarda ha finito: %v", err, finito.Load())
	}
}

// L'attesa vera fra due sguardi è ogniQuantoIlBlocco.
func TestPaginaDiBloccoAttesaVera(t *testing.T) {
	vera := aspettaPer
	t.Cleanup(func() { aspettaPer = vera })
	durate := make(chan time.Duration, 1)
	aspettaPer = func(ctx context.Context, d time.Duration) bool { durate <- d; <-ctx.Done(); return false }
	dati := t.TempDir()
	mettiGiornale(t, dati, interrottaAlPasso2)
	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	finito := make(chan error, 1)
	go func() {
		finito <- serve(ctx, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0",
			SenzaVolumeCifrato: true, avvisi: io.Discard, fileStatoScambio: filepath.Join(dati, "stato.json")}, nil)
	}()
	select {
	case d := <-durate:
		if d != ogniQuantoIlBlocco {
			t.Errorf("attesa %v", d)
		}
		ferma()
		must(t, <-finito)
	case err := <-finito:
		t.Fatalf("serve è uscito: %v", err)
	case <-time.After(20 * time.Second):
		ferma()
		t.Fatalf("nessuna attesa; uscita %v", <-finito)
	}
}

// Un lucchetto tenuto da un altro comando ferma la chiusura di un'operazione già finita. Finché è occupato serve esce senza pagina e
// systemd riprova; appena è libero il giornale si chiude e si va avanti. Con la pagina accesa non cambierebbe più nessun file, e
// resterebbe su per sempre.
func TestPaginaDiBloccoLucchettoOccupatoPoiLibero(t *testing.T) {
	for nome, occupa := range map[string]func(t *testing.T, dati string) (libera func() error){
		"giornale": func(t *testing.T, dati string) func() error {
			l, err := giornale.Prendi(dati)
			must(t, err)
			return l.Rilascia
		},
		"download": func(t *testing.T, dati string) func() error {
			ld, err := bloccaDownloadCreando(dati)
			must(t, err)
			return ld.Close
		},
	} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			metteUnDatabaseVero(t, p.db)
			p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
			must(t, prenotazione.Scrivi(prenotazione.Percorso(p.dati), prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna,
				Versione: "1.5.0", SHA256: strings.Repeat("a", 64), Utente: "titolare@example.invalid", Quando: p.o.Adesso().Add(-time.Hour)}))
			o := opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: io.Discard, versione: "1.4.0", fileStatoScambio: p.stato, ripresa: p.l}
			libera := occupa(t, p.dati)
			// Anche se si liberasse subito dopo, prima che serve rilegga il giornale, non ci deve essere la pagina.
			if !riprendiAllAvvio(context.Background(), p.db, io.Discard, "1.4.0", p.stato, p.l, p.o) {
				t.Error("occupato: la ripresa non è da rifare")
			}
			for range 2 { // systemd riprova finché è occupato
				if err := avviaServe(t, o); err == nil || errors.Is(err, errPaginaDiBlocco) || !strings.Contains(err.Error(), "GestRip non parte") {
					t.Errorf("occupato: uscita %v", err)
				}
			}
			must(t, libera())
			if err := avviaServe(t, o); err != nil {
				t.Errorf("libero: uscita %v", err)
			}
			if s := giornale.Leggi(p.dati).Stato; s != giornale.FallitaConRitorno {
				t.Errorf("libero: giornale %v", s)
			}
		})
	}
}

// Dove la pagina non deve comparire non si apre nessuna porta, e serve esce con un errore come prima.
func TestPaginaDiBloccoQuandoNo(t *testing.T) {
	interrotta := func(t *testing.T, o *opzioniServe) { mettiGiornale(t, filepath.Dir(o.DB), interrottaAlPasso2) }
	for _, c := range []struct {
		nome, vuole string
		prepara     func(*testing.T, *opzioniServe)
	}{
		{"demo", "GestRip non parte", func(t *testing.T, o *opzioniServe) {
			interrotta(t, o)
			o.Config = configurazione(t, "demo = si\ndemo_ricambio = 2h\n")
		}},
		{"configurazione illeggibile", "GestRip non parte", func(t *testing.T, o *opzioniServe) {
			interrotta(t, o)
			o.Config = configurazione(t, "demo = si\nriga senza uguale\n")
		}},
		{"in corso", "in questo momento è in corso", func(t *testing.T, o *opzioniServe) {
			interrotta(t, o)
			l, err := giornale.Prendi(filepath.Dir(o.DB))
			must(t, err)
			t.Cleanup(func() { _ = l.Rilascia() })
		}},
		{"versione fuori posto", "ma quella in uso è la 1.4.0", func(t *testing.T, o *opzioniServe) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			o.DB, o.fileStatoScambio, o.ripresa, o.versione = p.db, p.stato, p.l, "1.5.0"
		}},
		{"versione fuori posto, giornale illeggibile", "rovinato", func(t *testing.T, o *opzioniServe) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			must(t, os.WriteFile(filepath.Join(p.dati, giornale.NomeGiornale), []byte("{"), 0o600))
			o.DB, o.fileStatoScambio, o.ripresa, o.versione = p.db, p.stato, p.l, "1.5.0"
		}},
		{"versione corrente illeggibile, giornale illeggibile", "rovinato", func(t *testing.T, o *opzioniServe) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			must(t, os.WriteFile(filepath.Join(p.dati, giornale.NomeGiornale), []byte("{"), 0o600))
			must(t, os.Remove(filepath.Join(p.l.radice, "current")))
			o.DB, o.fileStatoScambio, o.ripresa, o.versione = p.db, p.stato, p.l, "1.4.0"
		}},
		{"indirizzo non locale", "GestRip non parte", func(t *testing.T, o *opzioniServe) {
			interrotta(t, o)
			o.Interna = "0.0.0.0:0"
		}},
		{"porta effimera", "GestRip non parte", func(t *testing.T, o *opzioniServe) {
			interrotta(t, o)
			o.effimere = &apparecchio.Intervallo{Primo: 32768, Ultimo: 60999}
			o.Pubblica = "127.0.0.1:40000"
		}},
		// La chiusura riuscirà fra poco: si esce e systemd riprova, se no la pagina resterebbe su un'operazione già finita.
		{"download tenuti da un altro", "GestRip non parte", func(t *testing.T, o *opzioniServe) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idRipresa, Da: "1.4.0", A: "1.5.0"})
			must(t, prenotazione.Scrivi(prenotazione.Percorso(p.dati), prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna,
				Versione: "1.5.0", SHA256: strings.Repeat("a", 64), Utente: "titolare@example.invalid", Quando: p.o.Adesso().Add(-time.Hour)}))
			ld, err := bloccaDownloadCreando(p.dati)
			must(t, err)
			t.Cleanup(func() { _ = ld.Close() })
			o.DB, o.fileStatoScambio, o.ripresa, o.versione = p.db, p.stato, p.l, "1.4.0"
		}},
		{"richiesta non scritta", "GestRip non parte", func(t *testing.T, o *opzioniServe) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.4.0")
			must(t, os.RemoveAll(p.l.richieste))
			o.DB, o.fileStatoScambio, o.ripresa, o.versione = p.db, p.stato, p.l, "1.4.0"
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			o := opzioniServe{DB: filepath.Join(t.TempDir(), "gestrip.db"), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", SenzaVolumeCifrato: true,
				avvisi: io.Discard, fileStatoScambio: filepath.Join(t.TempDir(), "stato.json")}
			c.prepara(t, &o)
			o.ascolta = func(string, string) (net.Listener, error) { t.Error("aperta una porta"); return nil, errors.New("no") }
			ctx, ferma := context.WithTimeout(context.Background(), 20*time.Second)
			defer ferma()
			if err := serve(ctx, o, nil); err == nil || !strings.Contains(err.Error(), c.vuole) {
				t.Errorf("uscita %v", err)
			}
		})
	}
}

// ascoltoDiProva dice quando si chiude e, se finto, un indirizzo non locale.
type ascoltoDiProva struct {
	net.Listener
	chiuso atomic.Bool
	finto  bool
}

func (a *ascoltoDiProva) Close() error { a.chiuso.Store(true); return a.Listener.Close() }
func (a *ascoltoDiProva) Addr() net.Addr {
	if a.finto {
		return &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1}
	}
	return a.Listener.Addr()
}

// Una faccia che non si apre, che ascolta altrove o che cade: l'altra si chiude e serve esce con l'errore di sempre.
func TestPaginaDiBloccoFacciaCheManca(t *testing.T) {
	for _, guasto := range []string{"non si apre", "ascolta altrove", "cade"} {
		for quale := range 2 {
			t.Run(fmt.Sprintf("%s, faccia %d", guasto, quale), func(t *testing.T) {
				dati := t.TempDir()
				mettiGiornale(t, dati, interrottaAlPasso2)
				var aperte []*ascoltoDiProva
				var avvisi bytes.Buffer
				giri := 0
				o := opzioniServe{DB: filepath.Join(dati, "gestrip.db"), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", SenzaVolumeCifrato: true,
					avvisi: &avvisi, fileStatoScambio: filepath.Join(t.TempDir(), "stato.json"),
					aspettaBlocco: func(ctx context.Context) bool { <-ctx.Done(); return false }}
				o.ascolta = func(rete, indirizzo string) (net.Listener, error) {
					giri++
					if guasto == "non si apre" && giri-1 == quale {
						return nil, errors.New("porta presa")
					}
					l, err := net.Listen(rete, indirizzo)
					must(t, err)
					a := &ascoltoDiProva{Listener: l, finto: guasto == "ascolta altrove" && giri-1 == quale}
					aperte = append(aperte, a)
					return a, nil
				}
				o.conBlocco = func(net.Addr, net.Addr) {
					if guasto != "cade" {
						t.Error("pagina aperta")
					}
					_ = aperte[quale].Listener.Close()
				}
				ctx, ferma := context.WithTimeout(context.Background(), 20*time.Second)
				defer ferma()
				err := serve(ctx, o, nil)
				if err == nil || !strings.Contains(err.Error(), "GestRip non parte") || !strings.Contains(avvisi.String(), "la pagina di blocco non si può mostrare") {
					t.Errorf("uscita %v\n%s", err, avvisi.String())
				}
				for i, a := range aperte {
					// Se l'altra cade prima che il suo server parta, la chiude lui appena parte: un istante dopo l'uscita.
					for fine := time.Now().Add(20 * time.Second); !a.chiuso.Load() && time.Now().Before(fine); {
						time.Sleep(time.Millisecond)
					}
					if !a.chiuso.Load() {
						t.Errorf("la faccia %d è rimasta aperta", i)
					}
				}
			})
		}
	}
}

// La riga per chi interviene: quello che manca si omette, quello che è strano si vede com'è scritto e non è mai lungo.
func TestPaginaDiBloccoDettagli(t *testing.T) {
	inizio := time.Date(2027, 3, 12, 22, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		r     *giornale.Registrazione
		vuole string
	}{
		{nil, ""},
		{&giornale.Registrazione{Operazione: "aggiornamento", Da: "1.4", A: "1.5", Iniziata: &inizio, Passi: passiAggiornamento, Passo: 2},
			"aggiornamento dalla 1.4 alla 1.5, iniziato il 12 marzo alle 23:00, fermo durante «avvio e controllo»"},
		{&giornale.Registrazione{Operazione: "import", Passi: []string{"x"}}, "import"},
		{&giornale.Registrazione{Operazione: "a\u202eb\n", A: strings.Repeat("è", 81), Passi: []string{"x"}, Passo: 3},
			`a\u202eb\u000a alla ` + strings.Repeat("è", 80) + "…"},
	} {
		if s := dettagliDelBlocco(c.r); s != c.vuole {
			t.Errorf("%q, voluto %q", s, c.vuole)
		}
	}
	if b := bloccoPer(giornale.Lettura{Stato: giornale.Illeggibile}, dbDiDefault); b != (web.Blocco{Motivo: web.BloccoNonSiSa, Comando: "gestrip giornale stato"}) {
		t.Errorf("%+v", b)
	}
}
