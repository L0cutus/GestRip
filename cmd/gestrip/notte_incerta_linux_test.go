package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// Slice 265 (D-261): la prenotazione di serve quando il disco o il database danno errore a cambio già fatto, e un solo
// istante per la prenotazione e la conferma. Tutto per l'aggiornamento e per il ritorno.

// provaServe è una delle due prenotazioni di serve (aggiornamento o ritorno), con quello che serve qui.
type provaServe struct {
	*provaAggiorna
	file    string
	d       *db.DB
	s       *prenotazioneDiServe
	ctx     context.Context // il contesto della richiesta
	prenota func() (time.Time, error)
	annulla func() error
	// decaduta è una prenotazione che si può sostituire; azioni sono quelle dell'audit (prenota, annulla).
	decaduta prenotazione.Prenotazione
	azioni   [2]string
}

func perTutteEDueServe(t *testing.T, f func(t *testing.T, p *provaServe)) {
	decaduta := func(p prenotazione.Prenotazione) prenotazione.Prenotazione {
		p.Decaduta = &prenotazione.Tentativo{Quando: oraChiusa.Add(-24 * time.Hour), Motivo: "motivo inventato"}
		return p
	}
	t.Run("aggiornamento", func(t *testing.T) {
		n, s, d := provaPrenota(t)
		p := &provaServe{provaAggiorna: n.provaAggiorna, file: n.file, d: d, s: s, ctx: context.Background(),
			decaduta: decaduta(prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: "1.4.9",
				SHA256: strings.Repeat("ab", 32), Utente: "titolare@example.com", Quando: oraChiusa.Add(-36 * time.Hour)}),
			azioni: [2]string{azionePrenotata, azioneAnnullata}}
		p.prenota = func() (time.Time, error) { return s.Prenota(p.ctx, "1.5.0", titolareProva) }
		p.annulla = func() error { return s.Annulla(p.ctx, titolareProva) }
		f(t, p)
	})
	t.Run("ritorno", func(t *testing.T) {
		n, r, d := provaRitornoServe(t)
		p := &provaServe{provaAggiorna: n.provaAggiorna, file: n.file, d: d, s: r.prenotazioni, ctx: context.Background(),
			decaduta: decaduta(ritornoPrenotato()),
			azioni:   [2]string{azioneRitornoPrenotato, azioneRitornoAnnullato}}
		p.prenota = func() (time.Time, error) {
			_, quando, err := r.Prenota(p.ctx, titolareProva, vistoProva)
			return quando, err
		}
		p.annulla = func() error { return r.Annulla(p.ctx, titolareProva) }
		f(t, p)
	})
}

// perOgniCambio fa la prova con i tre cambi del file (prenotare da zero, prenotare sopra una decaduta, annullare):
// prima sono i byte del file prima del cambio, vuoti se non c'era.
func perOgniCambio(t *testing.T, f func(t *testing.T, p *provaServe, cambia func() error, prima string)) {
	for _, c := range []string{"prenota", "prenota sopra una decaduta", "annulla"} {
		t.Run(c, func(t *testing.T) {
			perTutteEDueServe(t, func(t *testing.T, p *provaServe) {
				cambia := func() error { _, err := p.prenota(); return err }
				switch c {
				case "prenota sopra una decaduta":
					if err := prenotazione.Scrivi(p.file, p.decaduta); err != nil {
						t.Fatal(err)
					}
				case "annulla":
					pr := p.decaduta
					pr.Decaduta = nil
					if err := prenotazione.Scrivi(p.file, pr); err != nil {
						t.Fatal(err)
					}
					cambia = p.annulla
				}
				f(t, p, cambia, p.contenuto(t))
			})
		})
	}
}

// contenuto dà i byte della prenotazione, vuoto se non c'è.
func (p *provaServe) contenuto(t *testing.T) string {
	t.Helper()
	b, err := prenotazione.LeggiByte(p.file)
	if err != nil || (b != nil && len(b) == 0) {
		t.Fatalf("file %q %v", b, err)
	}
	return string(b)
}

// senzaAudit controlla che il registro delle attività non dica né prenotata né annullata.
func (p *provaServe) senzaAudit(t *testing.T) {
	t.Helper()
	for _, a := range p.azioni {
		if r := righeAudit(t, p.d, a); len(r) != 0 {
			t.Errorf("audit %s: %v", a, r)
		}
	}
}

var (
	errCambioFinto     = errors.New("fsync della cartella finto rotto")
	errRipristinoFinto = errors.New("ripristino finto rotto")
	errCommitFinto     = errors.New("commit finto rotto")
)

// agganciServe rimette alla fine gli agganci delle scritture di serve e del commit.
func agganciServe(t *testing.T) {
	s, g, r, c := scriviDiServe, togliDiServe, rimettiDiServe, commitPrenotazione
	t.Cleanup(func() { scriviDiServe, togliDiServe, rimettiDiServe, commitPrenotazione = s, g, r, c })
}

// cambioCheCade: il cambio (scrivi o togli) si fa se fatto è vero, poi dà errCambioFinto, come l'fsync della cartella
// che cade dopo la rinomina o la rimozione. Solo la prima volta: togliDiServe serve anche a rimettere «nessun file».
func cambioCheCade(t *testing.T, fatto bool) {
	agganciServe(t)
	caduto := false
	scriviDiServe = func(file string, p prenotazione.Prenotazione) error {
		caduto = true
		if fatto {
			if err := prenotazione.Scrivi(file, p); err != nil {
				t.Error(err)
			}
		}
		return errCambioFinto
	}
	togliDiServe = func(file string) error {
		if caduto {
			return prenotazione.Togli(file)
		}
		caduto = true
		if fatto {
			if err := prenotazione.Togli(file); err != nil {
				t.Error(err)
			}
		}
		return errCambioFinto
	}
}

func commitCheCade(tx *sql.Tx) error {
	_ = tx.Rollback()
	return errCommitFinto
}

// ripristinoCheCade: rimettere i byte di prima (o togliere il file) dà errRipristinoFinto; fatto dice se il file però
// torna com'era (è caduto solo l'fsync della cartella). Da chiamare dopo gli altri agganci.
func ripristinoCheCade(t *testing.T, fatto, primaCera bool) {
	rimettiDiServe = func(file string, b []byte) error {
		if fatto {
			if err := prenotazione.ScriviByte(file, b); err != nil {
				t.Error(err)
			}
		}
		return errRipristinoFinto
	}
	if primaCera {
		return
	}
	togliDiServe = func(file string) error {
		if fatto {
			if err := prenotazione.Togli(file); err != nil {
				t.Error(err)
			}
		}
		return errRipristinoFinto
	}
}

// L'fsync della cartella cade dopo la rinomina o la rimozione: il file torna com'era, niente audit, e l'errore è un
// «non riuscita» normale (lo stato è certo).
func TestServeCambioCadutoDopo(t *testing.T) {
	perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
		cambioCheCade(t, true)
		err := cambia()
		if !errors.Is(err, errCambioFinto) || errors.Is(err, prenotazione.ErrStatoIncerto) {
			t.Fatalf("%v", err)
		}
		if dopo := p.contenuto(t); dopo != prima {
			t.Fatalf("file non rimesso:\n%q\n%q", prima, dopo)
		}
		p.senzaAudit(t)
	})
}

// Il cambio cade prima di toccare il file: non si rimette niente, quindi un ripristino che cadrebbe non rende incerto
// uno stato che è certo.
func TestServeCambioCadutoPrima(t *testing.T) {
	perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
		cambioCheCade(t, false)
		rimettiDiServe = func(string, []byte) error { t.Error("rimesso senza motivo"); return errRipristinoFinto }
		scritture := 0 // il cambio e basta: anche un togli su un file che non c'è sarebbe di troppo
		scrivi, togli := scriviDiServe, togliDiServe
		scriviDiServe = func(file string, pr prenotazione.Prenotazione) error { scritture++; return scrivi(file, pr) }
		togliDiServe = func(file string) error { scritture++; return togli(file) }
		err := cambia()
		if scritture != 1 {
			t.Errorf("%d scritture", scritture)
		}
		if !errors.Is(err, errCambioFinto) || errors.Is(err, prenotazione.ErrStatoIncerto) {
			t.Fatalf("%v", err)
		}
		if dopo := p.contenuto(t); dopo != prima {
			t.Fatalf("file cambiato:\n%q\n%q", prima, dopo)
		}
		p.senzaAudit(t)
	})
}

// Cade anche il ripristino, dopo il cambio o dopo il commit: stato incerto, con tutte e due le cause per il registro.
// Anche se i byte di prima sono tornati e manca solo l'fsync: dopo un blackout potrebbe esserci l'altra versione.
func TestServeRipristinoCaduto(t *testing.T) {
	for _, fatto := range []bool{false, true} {
		t.Run(map[bool]string{false: "file non rimesso", true: "rimesso senza fsync"}[fatto], func(t *testing.T) {
			perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
				for _, causa := range []error{errCambioFinto, errCommitFinto} {
					t.Run(causa.Error(), func(t *testing.T) {
						agganciServe(t)
						if causa == errCommitFinto {
							commitPrenotazione = commitCheCade
						} else {
							cambioCheCade(t, true)
						}
						scrivi := scriviDiServe
						scriviDiServe = func(file string, pr prenotazione.Prenotazione) error {
							ripristinoCheCade(t, fatto, prima != "")
							return scrivi(file, pr)
						}
						togli := togliDiServe
						togliDiServe = func(file string) error {
							ripristinoCheCade(t, fatto, prima != "")
							return togli(file)
						}
						err := cambia()
						if !errors.Is(err, prenotazione.ErrStatoIncerto) || !errors.Is(err, causa) || !errors.Is(err, errRipristinoFinto) {
							t.Fatalf("%v", err)
						}
						if dopo := p.contenuto(t); (dopo == prima) != fatto {
							t.Fatalf("file:\n%q\n%q", prima, dopo)
						}
						p.senzaAudit(t)
						// Per la prossima causa il file torna com'era.
						if prima == "" {
							err = prenotazione.Togli(p.file)
						} else {
							err = prenotazione.ScriviByte(p.file, []byte(prima))
						}
						if err != nil {
							t.Fatal(err)
						}
					})
				}
			})
		})
	}
}

// Il commit che cade, con il ripristino riuscito: il file com'era, niente audit, stato certo.
func TestServeCommitCaduto(t *testing.T) {
	perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
		agganciServe(t)
		commitPrenotazione = commitCheCade
		err := cambia()
		if !errors.Is(err, errCommitFinto) || errors.Is(err, prenotazione.ErrStatoIncerto) {
			t.Fatalf("%v", err)
		}
		if dopo := p.contenuto(t); dopo != prima {
			t.Fatalf("file non rimesso:\n%q\n%q", prima, dopo)
		}
		p.senzaAudit(t)
	})
}

// Senza agganci: una cartella dei dati che non si apre in lettura fa cadere davvero l'fsync dopo la rinomina o la
// rimozione, e anche quello del ripristino. Il file torna com'era, ma lo stato è incerto.
func TestServeCartellaSenzaLettura(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
		fi, err := os.Lstat(p.dati)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p.dati, 0o300); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p.dati, fi.Mode().Perm()) })
		if err := cambia(); !errors.Is(err, prenotazione.ErrStatoIncerto) || !strings.Contains(err.Error(), "fsync della cartella") {
			t.Fatalf("%v", err)
		}
		if dopo := p.contenuto(t); dopo != prima {
			t.Fatalf("file non rimesso:\n%q\n%q", prima, dopo)
		}
		p.senzaAudit(t)
	})
}

// La richiesta arriva alle 22:59:59 e aspetta il lucchetto di scrittura del database fino a dopo le 23:00: l'istante è
// quello preso con i lucchetti in mano, lo stesso nel file, nella risposta e nel registro delle attività; gestrip notte
// non la fa partire quella sera.
func TestServeIstanteDopoLAttesa(t *testing.T) {
	alle23 := time.Date(2026, 12, 15, 23, 0, 0, 0, clock.Roma)
	perTutteEDueServe(t, func(t *testing.T, p *provaServe) {
		p.orologio.Imposta(alle23.Add(-time.Second))
		tx, err := p.d.Scrittura.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		type esito struct {
			quando time.Time
			err    error
		}
		attese := p.d.Scrittura.Stats().WaitCount
		fine := make(chan esito, 1)
		go func() {
			q, err := p.prenota()
			fine <- esito{q, err}
		}()
		scade := time.Now().Add(20 * time.Second)
		for p.d.Scrittura.Stats().WaitCount == attese {
			if time.Now().After(scade) {
				t.Fatal("non aspetta il database")
			}
			time.Sleep(time.Millisecond)
		}
		dopo := alle23.Add(3 * time.Second)
		p.orologio.Imposta(dopo)
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		e := <-fine
		if e.err != nil || !e.quando.Equal(dopo) {
			t.Fatalf("%v %v, atteso %v", e.quando, e.err, dopo)
		}
		p.unSoloIstante(t, e.quando)
		if q := partenzaPrenotata(e.quando); !q.Equal(alle23.AddDate(0, 0, 1)) {
			t.Fatalf("parte %v", q)
		}
	})
}

// unSoloIstante controlla che il file e la riga d'audit dicano l'istante della risposta.
func (p *provaServe) unSoloIstante(t *testing.T, quando time.Time) {
	t.Helper()
	pr, presente, err := prenotazione.Leggi(p.file)
	if err != nil || !presente || !pr.Quando.Equal(quando) {
		t.Fatalf("file %+v %v %v, risposta %v", pr, presente, err, quando)
	}
	var creato string
	if err := p.d.Lettura.QueryRow(`SELECT creato_il FROM eventi_audit WHERE azione = ?`, p.azioni[0]).Scan(&creato); err != nil {
		t.Fatal(err)
	}
	if a, err := time.Parse(db.FormatoIstante, creato); err != nil || !a.Equal(quando) {
		t.Fatalf("audit %s %v, risposta %v", creato, err, quando)
	}
}

// orologioCheCorre va avanti di un secondo a ogni lettura.
type orologioCheCorre struct{ t time.Time }

func (o *orologioCheCorre) Adesso() time.Time { o.t = o.t.Add(time.Second); return o.t }

// Anche se il tempo passa fra un passo e l'altro file, risposta e registro dicono lo stesso istante, anche partendo da
// un'ora con i nanosecondi (il registro tiene i microsecondi).
func TestServeUnSoloIstante(t *testing.T) {
	perTutteEDueServe(t, func(t *testing.T, p *provaServe) {
		p.s.orologio = &orologioCheCorre{oraChiusa.Add(123456789)}
		quando, err := p.prenota()
		if err != nil {
			t.Fatal(err)
		}
		p.unSoloIstante(t, quando)
	})
}

// La scrittura comincia alle 22:59:59 e finisce dopo le 23:00: file, risposta e registro dicono le 22:59:59, e la
// partenza è già passata (la conferma lo dice: internal/web). Il giro di stasera, se deve ancora leggere, la fa partire;
// se è già passato la fa partire quello di domani.
func TestServeScritturaACavallo(t *testing.T) {
	alle23 := time.Date(2026, 12, 15, 23, 0, 0, 0, clock.Roma)
	perTutteEDueServe(t, func(t *testing.T, p *provaServe) {
		p.orologio.Imposta(alle23.Add(-time.Second))
		agganciServe(t)
		scriviDiServe = func(file string, pr prenotazione.Prenotazione) error {
			p.orologio.Imposta(alle23.Add(2 * time.Second))
			return prenotazione.Scrivi(file, pr)
		}
		quando, err := p.prenota()
		if err != nil || !quando.Equal(alle23.Add(-time.Second)) {
			t.Fatalf("%v %v", quando, err)
		}
		p.unSoloIstante(t, quando)
		pr, _, err := prenotazione.Leggi(p.file)
		if err != nil {
			t.Fatal(err)
		}
		for _, giro := range []time.Time{alle23.Add(30 * time.Second), alle23.AddDate(0, 0, 1)} {
			if nonAncora(&strings.Builder{}, pr, giro) {
				t.Errorf("il giro delle %v non la fa partire", giro)
			}
		}
	})
}

// orologioCheGuarda fa guarda a ogni lettura dell'ora.
type orologioCheGuarda struct {
	clock.Orologio
	guarda func()
}

func (o orologioCheGuarda) Adesso() time.Time { o.guarda(); return o.Orologio.Adesso() }

// L'ora si legge una volta, con i due lucchetti in mano: in quel momento né quello dei download né quello di scrittura
// del database si possono prendere da fuori.
func TestServeOraConILucchetti(t *testing.T) {
	perTutteEDueServe(t, func(t *testing.T, p *provaServe) {
		altro, err := sql.Open("sqlite", db.URIDi(p.db)+"?_pragma=busy_timeout(0)&_txlock=immediate")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = altro.Close() }()
		// liberi dice se i download e il database si possono prendere adesso.
		liberi := func() (bool, bool) {
			l, errL := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
			if errL == nil {
				_ = l.Close()
			} else if !errors.Is(errL, aggiornamenti.ErrOccupata) {
				t.Error(errL)
			}
			tx, errD := altro.Begin()
			if errD == nil {
				_ = tx.Rollback()
			} else if !strings.Contains(errD.Error(), "locked") {
				t.Error(errD)
			}
			return errL == nil, errD == nil
		}
		letture := 0
		p.s.orologio = orologioCheGuarda{p.orologio, func() {
			letture++
			if l, d := liberi(); l || d {
				t.Errorf("ora letta con i lucchetti liberi: download %v, database %v", l, d)
			}
		}}
		if _, err := p.prenota(); err != nil {
			t.Fatal(err)
		}
		if letture != 1 {
			t.Errorf("ora letta %d volte", letture)
		}
		if l, d := liberi(); !l || !d {
			t.Errorf("lucchetti ancora presi: download libero %v, database libero %v", l, d)
		}
	})
}

// Il browser che interrompe dopo il cambio del file e prima del commit: l'operazione riesce lo stesso, con la sua riga
// d'audit. Se si annullasse, la pagina riletta nel frattempo avrebbe mostrato uno stato che poi torna indietro.
func TestServeBrowserInterrompeDopoIlCambio(t *testing.T) {
	perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
		agganciServe(t)
		ctx, interrompi := context.WithCancel(context.Background())
		defer interrompi()
		p.ctx = ctx
		commitVero, cambiato := commitPrenotazione, ""
		commitPrenotazione = func(tx *sql.Tx) error {
			cambiato = p.contenuto(t)
			interrompi()
			// Un contesto ancora collegato chiuderebbe la transazione da un'altra goroutine: le si dà il tempo.
			for inizio := time.Now(); time.Since(inizio) < 100*time.Millisecond; time.Sleep(time.Millisecond) {
				if _, err := tx.Exec(`SELECT 1`); err != nil {
					t.Errorf("transazione chiusa dal browser: %v", err)
					break
				}
			}
			return commitVero(tx)
		}
		if err := cambia(); err != nil {
			t.Fatal(err)
		}
		if dopo := p.contenuto(t); dopo != cambiato || dopo == prima {
			t.Fatalf("file:\n%q\n%q\n%q", prima, cambiato, dopo)
		}
		attese := [2]int{1, 0}
		if cambiato == "" {
			attese = [2]int{0, 1}
		}
		for i, a := range p.azioni {
			if r := righeAudit(t, p.d, a); len(r) != attese[i] {
				t.Errorf("audit %s: %v", a, r)
			}
		}
	})
}

// Interrotto prima di cominciare, o mentre aspetta il database: niente cambia, e il file non si tocca nemmeno per un
// momento.
func TestServeBrowserInterrompePrima(t *testing.T) {
	for _, inAttesa := range []bool{false, true} {
		t.Run(map[bool]string{false: "prima di cominciare", true: "mentre aspetta"}[inAttesa], func(t *testing.T) {
			perOgniCambio(t, func(t *testing.T, p *provaServe, _ func() error, prima string) {
				agganciServe(t)
				scriviDiServe = func(string, prenotazione.Prenotazione) error { t.Error("scritto"); return errCambioFinto }
				togliDiServe = func(string) error { t.Error("tolto"); return errCambioFinto }
				ctx, interrompi := context.WithCancel(context.Background())
				defer interrompi()
				if !inAttesa {
					interrompi()
				} else {
					// L'orologio si guarda appena presi i lucchetti: il browser se n'è andato durante l'attesa.
					p.s.orologio = orologioCheGuarda{p.orologio, func() { t.Error("andato avanti") }}
					tx, err := p.d.Scrittura.Begin()
					if err != nil {
						t.Fatal(err)
					}
					attese := p.d.Scrittura.Stats().WaitCount
					go func() {
						for p.d.Scrittura.Stats().WaitCount == attese && ctx.Err() == nil {
							time.Sleep(time.Millisecond)
						}
						interrompi()
						_ = tx.Rollback()
					}()
				}
				_, err := p.s.conAudit(ctx, titolareProva, p.azioni[0], "1.5.0", nil, func(time.Time) error {
					return togliDiServe(p.file)
				})
				if !errors.Is(err, context.Canceled) || errors.Is(err, prenotazione.ErrStatoIncerto) {
					t.Fatalf("%v", err)
				}
				if dopo := p.contenuto(t); dopo != prima {
					t.Fatalf("file cambiato:\n%q\n%q", prima, dopo)
				}
				p.senzaAudit(t)
			})
		})
	}
}

// Il browser interrompe mentre lo scrittore del database resta occupato da un altro: si torna subito, senza aspettare il
// tempo massimo, e il lucchetto dei download è libero (il giro delle 23:00 lo trova). File e registro intatti.
func TestServeBrowserInterrompeConDatabaseOccupato(t *testing.T) {
	perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
		tx, err := p.d.Scrittura.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		ctx, interrompi := context.WithCancel(context.Background())
		defer interrompi()
		p.ctx = ctx
		attese := p.d.Scrittura.Stats().WaitCount
		fine := make(chan error, 1)
		go func() { fine <- cambia() }()
		scade := time.Now().Add(5 * time.Second)
		for p.d.Scrittura.Stats().WaitCount == attese {
			if time.Now().After(scade) {
				t.Fatal("non aspetta il database")
			}
			time.Sleep(time.Millisecond)
		}
		if l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati)); !errors.Is(err, aggiornamenti.ErrOccupata) {
			_ = l.Close()
			t.Fatalf("download liberi durante l'attesa: %v", err)
		}
		interrompi()
		select {
		case err = <-fine:
		case <-time.After(tempoMassimoCambio / 2):
			t.Error("aspetta ancora il database")
			_ = tx.Rollback()
			err = <-fine
		}
		if !errors.Is(err, context.Canceled) || errors.Is(err, prenotazione.ErrStatoIncerto) {
			t.Fatalf("%v", err)
		}
		l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
		if err != nil {
			t.Fatalf("download: %v", err)
		}
		_ = l.Close()
		if dopo := p.contenuto(t); dopo != prima {
			t.Fatalf("file cambiato:\n%q\n%q", prima, dopo)
		}
		p.senzaAudit(t)
	})
}

// ctxAppenaChiuso è una richiesta interrotta nell'istante in cui la transazione è pronta: Err lo dice già, ma Done è
// ancora aperto, quindi la funzione di context.AfterFunc non parte, la transazione si ottiene e lo scollegamento riesce.
type ctxAppenaChiuso struct{ ctxConDone }

func (ctxAppenaChiuso) Err() error { return context.Canceled }

func TestServeBrowserInterrompeAllaTransazione(t *testing.T) {
	perOgniCambio(t, func(t *testing.T, p *provaServe, _ func() error, prima string) {
		p.s.orologio = orologioCheGuarda{p.orologio, func() { t.Error("andato avanti") }}
		_, err := p.s.conAudit(ctxAppenaChiuso{ctxConDone{context.Background(), make(chan struct{})}}, titolareProva, p.azioni[0], "1.5.0", nil,
			func(time.Time) error { t.Error("cambiato"); return nil })
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("%v", err)
		}
		if dopo := p.contenuto(t); dopo != prima {
			t.Fatalf("file cambiato:\n%q\n%q", prima, dopo)
		}
		p.senzaAudit(t)
	})
}

// ctxConDone è un contesto con il canale Done dato.
type ctxConDone struct {
	context.Context
	done chan struct{}
}

func (c ctxConDone) Done() <-chan struct{} { return c.done }

// Il tempo massimo scade dopo il cambio del file e prima del commit: il file torna com'era, niente audit, «non riuscita»;
// se cade anche il ripristino lo stato è incerto.
func TestServeTempoMassimoDopoIlCambio(t *testing.T) {
	t.Cleanup(func() { tempoCambio = tempoMassimoCambio })
	for _, incerto := range []bool{false, true} {
		t.Run(map[bool]string{false: "ripristino riuscito", true: "ripristino caduto"}[incerto], func(t *testing.T) {
			perOgniCambio(t, func(t *testing.T, p *provaServe, cambia func() error, prima string) {
				agganciServe(t)
				tempoCambio = 500 * time.Millisecond
				commitVero := commitPrenotazione
				commitPrenotazione = func(tx *sql.Tx) error {
					if p.contenuto(t) == prima {
						t.Error("file non ancora cambiato")
					}
					// Fino a quando la scadenza ha chiuso la transazione.
					for inizio := time.Now(); ; time.Sleep(time.Millisecond) {
						if _, err := tx.Exec(`SELECT 1`); err != nil {
							break
						}
						if time.Since(inizio) > 10*time.Second {
							t.Error("il tempo massimo non scade")
							break
						}
					}
					if incerto {
						ripristinoCheCade(t, false, prima != "")
					}
					return commitVero(tx)
				}
				err := cambia()
				// database/sql dice la scadenza, o che la transazione è già annullata se il suo rollback è finito.
				if (!errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, sql.ErrTxDone)) ||
					errors.Is(err, prenotazione.ErrStatoIncerto) != incerto {
					t.Fatalf("%v", err)
				}
				if dopo := p.contenuto(t); (dopo == prima) == incerto {
					t.Fatalf("file:\n%q\n%q", prima, dopo)
				}
				p.senzaAudit(t)
			})
		})
	}
}

// Senza la richiesta a fermarlo, un database che non si libera ferma il cambio al tempo massimo: niente cambia. Il tempo
// massimo sta fra l'attesa del database (5 s) e quella dell'arresto di serve (10 s).
func TestServeTempoMassimoDelCambio(t *testing.T) {
	if tempoCambio != tempoMassimoCambio || tempoMassimoCambio <= 5*time.Second || tempoMassimoCambio >= 10*time.Second {
		t.Fatalf("tempo massimo %v", tempoCambio)
	}
	t.Cleanup(func() { tempoCambio = tempoMassimoCambio })
	perTutteEDueServe(t, func(t *testing.T, p *provaServe) {
		tempoCambio = 50 * time.Millisecond
		tx, err := p.d.Scrittura.Begin()
		if err != nil {
			t.Fatal(err)
		}
		libera := time.AfterFunc(10*time.Second, func() { _ = tx.Rollback() }) // se il tempo massimo non c'è
		_, err = p.prenota()
		libera.Stop()
		_ = tx.Rollback()
		if !errors.Is(err, context.DeadlineExceeded) || p.contenuto(t) != "" {
			t.Fatalf("%v", err)
		}
		p.senzaAudit(t)
	})
}

// La rilettura che fallisce in rimettiPrima non dice niente del file: si rimette comunque, e se riesce lo stato è certo.
func TestRimettiPrimaRiletturaCaduta(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	for _, c := range []struct {
		nome    string
		prima   []byte
		cade    bool
		incerto bool
	}{
		{"c'era", []byte("prima"), false, false},
		{"non c'era", nil, false, false},
		{"c'era, ripristino caduto", []byte("prima"), true, true},
		{"non c'era, ripristino caduto", nil, true, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			agganciServe(t)
			file := prenotazione.Percorso(t.TempDir())
			if err := os.WriteFile(file, []byte("nuova"), 0o000); err != nil {
				t.Fatal(err)
			}
			if _, err := prenotazione.LeggiByte(file); err == nil {
				t.Fatal("si legge")
			}
			if c.cade {
				ripristinoCheCade(t, false, c.prima != nil)
			}
			err := rimettiPrima(file, c.prima, errCambioFinto)
			if !errors.Is(err, errCambioFinto) || errors.Is(err, prenotazione.ErrStatoIncerto) != c.incerto {
				t.Fatalf("%v", err)
			}
			if c.cade {
				return
			}
			if b, err := prenotazione.LeggiByte(file); err != nil || string(b) != string(c.prima) || (b == nil) != (c.prima == nil) {
				t.Fatalf("file %q %v", b, err)
			}
		})
	}
}
