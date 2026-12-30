//go:build linux

package scambio

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Slice 291 (voce 92, D-293): il comando muore mentre l'aiutante aspetta una versione, e serve mostra la pagina di blocco.

var errPagina = &erroreSalute{codice: http.StatusServiceUnavailable, corpo: "unavailable"}

// servizioCheChiede: chi parte è fermato dal giornale e scrive la richiesta «riprendi», come serve.
type servizioCheChiede struct {
	servizioFinto
	t *testing.T
}

func (s servizioCheChiede) Avvia(ctx context.Context) error {
	s.p.scriviRichiesta(s.t, richiestaInByte(s.t, ripresaDi(s.p.id)))
	return s.servizioFinto.Avvia(ctx)
}

// aOgniSguardo è una salute che chiama la funzione con il numero dello sguardo, da 1.
func aOgniSguardo(f func(n int) error) saluteFunzione {
	n := 0
	return func() error { n++; return f(n) }
}

// tieniServe prende il lucchetto come un serve partito; lascia lo rilascia, una volta sola.
func tieniServe(t *testing.T, p *prova) (lascia func()) {
	t.Helper()
	l, err := giornale.TieniServe(p.a.cartellaDati)
	if err != nil {
		t.Error(err)
	}
	lascia = func() {
		if err := l.Rilascia(); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(lascia)
	return lascia
}

// smette controlla un giro finito perché il comando è morto: nessun esito, niente fermate dopo l'ultimo avvio, la richiesta della pagina
// ancora lì e il tentativo dell'accensione non consumato.
func (c *inAttesa) smette(t *testing.T, inizio time.Time, e string, err error, esito string) {
	t.Helper()
	if e != "" || !errors.Is(err, errComandoMorto) {
		t.Fatalf("%q %v", e, err)
	}
	if d := time.Since(inizio); d >= c.a.tempoAvvio {
		t.Errorf("ha aspettato %v", d)
	}
	if u := c.ultimo(t); u.Id != c.id || u.Esito != esito {
		t.Fatalf("stato %+v, voluto «%s»", u, esito)
	}
	for i := len(c.chiamate) - 1; c.chiamate[i] != "avvia"; i-- {
		if x := c.chiamate[i]; x != "stato" && x != "salute" {
			t.Errorf("dopo l'avvio ha fatto «%s»: %v", x, c.chiamate)
			break
		}
	}
	if _, err := os.Lstat(c.fileRichiesta()); err != nil {
		t.Errorf("la richiesta della pagina non c'è più: %v", err)
	}
	if già, err := GiàTentata(filepath.Join(c.a.cartellaStato, NomeRipresa), c.id, "accensione-1"); già || err != nil {
		t.Errorf("tentativo già segnato %v, %v", già, err)
	}
}

// Il comando muore prima che serve prenda il lucchetto: il giro smette subito e quello dopo, nella stessa accensione, finisce.
func TestComandoMortoPrimaDelLucchetto(t *testing.T) {
	for _, risponde := range []bool{true, false} {
		c := comandoInAttesa(t, false)
		c.scrivi()
		c.a.salute = aOgniSguardo(func(n int) error {
			if n == 1 {
				c.muori()
				c.scriviRichiesta(t, richiestaInByte(t, ripresaDi(c.id)))
			}
			return errPagina
		})
		inizio := time.Now()
		e, err := c.a.esegui(context.Background())
		c.smette(t, inizio, e, err, aggiorna.EsitoProvaInCorso)

		n := nuovoNegozio(t, c.prova, false)
		n.a.accensione = func() (string, error) { return "accensione-1", nil }
		n.nuovaPuò, n.nuovaSorda = true, !risponde
		prima := n.leggi(t, NomeDatabase)
		e, err = n.a.esegui(context.Background())
		voluto := aggiorna.EsitoRiuscito
		if !risponde {
			voluto = aggiorna.EsitoFallito
		}
		if u := n.ultimo(t); e != voluto || (err == nil) != risponde || u.Esito != voluto || u.DatiNuovi != "" {
			t.Errorf("risponde %v: %q %v, stato %+v", risponde, e, err, u)
		}
		if n.corrente(t) != "1.3.0" || n.leggi(t, NomeDatabase) != prima || (risponde && (!n.acceso || !n.chiuso)) {
			t.Errorf("risponde %v: current %s, acceso %v, chiuso %v", risponde, n.corrente(t), n.acceso, n.chiuso)
		}
		if _, err := os.Lstat(n.fileRichiesta()); !os.IsNotExist(err) {
			t.Errorf("la richiesta c'è ancora: %v", err)
		}
	}
}

// Un serve partito tiene il lucchetto: con il comando morto e 503 si aspetta lo stesso, e se poi risponde l'aggiornamento è riuscito.
// Se invece esce e lascia il posto alla pagina, si smette.
func TestComandoMortoDuranteLaMigrazione(t *testing.T) {
	for _, risponde := range []bool{true, false} {
		c := comandoInAttesa(t, false)
		c.scrivi()
		var lascia func()
		fine := 0
		c.a.salute = aOgniSguardo(func(n int) error {
			switch {
			case n == 1:
				lascia = tieniServe(t, c.prova)
				c.muori()
			case n == 20 && risponde:
				return nil
			case n == 20:
				lascia()
				c.scriviRichiesta(t, richiestaInByte(t, ripresaDi(c.id)))
			}
			fine = n
			return errPagina
		})
		inizio := time.Now()
		e, err := c.a.esegui(context.Background())
		if risponde {
			if e != aggiorna.EsitoRiuscito || err != nil || c.ultimo(t).Esito != aggiorna.EsitoRiuscito {
				t.Errorf("%q %v, stato %+v", e, err, c.ultimo(t))
			}
			continue
		}
		c.smette(t, inizio, e, err, aggiorna.EsitoProvaInCorso)
		if fine != 21 {
			t.Errorf("ha smesso allo sguardo %d: dopo il lucchetto libero ne servono due", fine)
		}
	}
}

// Il comando muore un attimo prima del «sì»: la nuova risponde, e l'aggiornamento è riuscito come oggi. Vale anche dopo uno sguardo solo
// alla pagina di blocco.
func TestComandoMortoPrimaDelSì(t *testing.T) {
	for _, pagine := range []int{0, 1} {
		c := comandoInAttesa(t, false)
		c.scrivi()
		c.a.salute = aOgniSguardo(func(n int) error {
			c.muori()
			if n <= pagine {
				c.scriviRichiesta(t, richiestaInByte(t, ripresaDi(c.id)))
				return errPagina
			}
			return nil
		})
		if e, err := c.a.esegui(context.Background()); e != aggiorna.EsitoRiuscito || err != nil {
			t.Errorf("%d pagine: %q %v", pagine, e, err)
		}
	}
}

// Il comando muore durante il controllo della versione di prima, nel ritorno e nel torna-indietro: resta «ritorno-in-corso», senza
// fermate né rientro, e la ripresa arriva a «ritornato».
func TestComandoMortoNelRitorno(t *testing.T) {
	for _, torna := range []bool{false, true} {
		c := comandoInAttesa(t, torna)
		c.scrivi()
		c.a.salute = saluteFunzione(func() error {
			if c.corrente(t) != "1.0.0" {
				return errPagina // la nuova non risponde, con il comando vivo
			}
			if _, err := os.Lstat(c.fileRichiesta()); os.IsNotExist(err) {
				c.muori()
				c.scriviRichiesta(t, richiestaInByte(t, ripresaDi(c.id)))
			}
			return errPagina
		})
		var ultimoAvvio time.Time
		scambia := c.a.scambia
		c.a.scambia = func(r, v string) error { ultimoAvvio = time.Now(); return scambia(r, v) }
		e, err := c.a.esegui(context.Background())
		c.smette(t, ultimoAvvio, e, err, aggiorna.EsitoRitornoInCorso)
		u := c.ultimo(t)
		if u.DatiNuovi == "" {
			t.Errorf("torna %v: nello stato mancano i dati messi da parte", torna)
		}

		n := nuovoNegozio(t, c.prova, torna)
		n.a.accensione = func() (string, error) { return "accensione-1", nil }
		e, err = n.a.esegui(context.Background())
		if f := n.ultimo(t); e != aggiorna.EsitoRitornato || err != nil || f.Esito != aggiorna.EsitoRitornato || f.DatiNuovi != u.DatiNuovi {
			t.Fatalf("torna %v, ripresa: %q %v, stato %+v", torna, e, err, f)
		}
		if !n.acceso || !n.chiuso || n.corrente(t) != "1.0.0" || n.leggi(t, NomeDatabase) != contenutoDiPrima {
			t.Errorf("torna %v: acceso %v, chiuso %v, current %s", torna, n.acceso, n.chiuso, n.corrente(t))
		}
	}
}

// Ogni dubbio vale «si aspetta»: si arriva al tempo massimo e si decide come prima. Le prove che cambiano da uno sguardo all'altro
// dicono che tutto si rilegge: vero una volta sola non basta.
func TestComandoMortoNelDubbio(t *testing.T) {
	morto := func(string) (bool, error) { return false, nil }
	for nome, prepara := range map[string]func(t *testing.T, p *prova){
		"comando vivo": func(_ *testing.T, p *prova) {
			p.a.comandoAspetta = func(string) (bool, error) { return true, nil }
		},
		"non si sa se è vivo": func(_ *testing.T, p *prova) {
			p.a.comandoAspetta = func(string) (bool, error) { return false, errFinto }
		},
		"comando morto uno sguardo sì e uno no": func(_ *testing.T, p *prova) {
			n := 0
			p.a.comandoAspetta = func(string) (bool, error) { n++; return n%2 == 0, nil }
		},
		"serve vivo": func(t *testing.T, p *prova) { tieniServe(t, p) },
		"lucchetto libero uno sguardo sì e uno no": func(t *testing.T, p *prova) {
			var lascia func()
			p.a.salute = aOgniSguardo(func(n int) error {
				if n%2 == 0 {
					lascia = tieniServe(t, p)
				} else if lascia != nil {
					lascia()
				}
				return errPagina
			})
		},
		"file del lucchetto che manca": func(t *testing.T, p *prova) {
			if err := os.Remove(filepath.Join(p.a.cartellaDati, giornale.NomeLucchettoServe)); err != nil {
				t.Error(err)
			}
		},
		"nessuno ha chiesto la ripresa": func(t *testing.T, p *prova) {
			if err := os.Remove(p.fileRichiesta()); err != nil {
				t.Error(err)
			}
		},
		"ripresa di un'altra operazione": func(t *testing.T, p *prova) {
			p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(idRiferimento)))
		},
		"una richiesta di altro tipo": func(t *testing.T, p *prova) { p.richiedi(t, "1.3.0") },
		"richiesta illeggibile":       func(t *testing.T, p *prova) { p.scriviRichiesta(t, []byte("{")) },
		"richiesta che altri possono scrivere": func(t *testing.T, p *prova) {
			if err := os.Chmod(p.fileRichiesta(), 0o666); err != nil {
				t.Error(err)
			}
		},
		"richiesta che è un collegamento": func(t *testing.T, p *prova) {
			vera := filepath.Join(t.TempDir(), "vera")
			if err := errors.Join(os.Rename(p.fileRichiesta(), vera), os.Symlink(vera, p.fileRichiesta())); err != nil {
				t.Error(err)
			}
		},
		"nessuna risposta": func(_ *testing.T, p *prova) { p.a.salute = saluteFunzione(func() error { return errFinto }) },
		"un altro errore del sito": func(_ *testing.T, p *prova) {
			p.a.salute = saluteFunzione(func() error { return &erroreSalute{codice: 500} })
		},
		"risponde 200 ma non ok": func(_ *testing.T, p *prova) {
			p.a.salute = saluteFunzione(func() error { return &erroreSalute{codice: 200} })
		},
		"503 uno sguardo sì e uno no": func(_ *testing.T, p *prova) {
			p.a.salute = aOgniSguardo(func(n int) error {
				if n%2 == 0 {
					return errFinto
				}
				return errPagina
			})
		},
		"processo che cambia": func(_ *testing.T, p *prova) {
			for i := range 5000 {
				p.stati = append(p.stati, StatoServizio{Attivo: "active", PID: 4242 + i%2})
			}
		},
		"servizio che si riavvia in mezzo": func(_ *testing.T, p *prova) {
			for i := range 5000 {
				p.stati = append(p.stati, []StatoServizio{{Attivo: "active", PID: 4242}, {Attivo: "activating"}}[i%2])
			}
		},
	} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.a.tempoAvvio = 100 * time.Millisecond
			p.a.comandoAspetta, p.a.salute = morto, saluteFunzione(func() error { return errPagina })
			p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(p.id)))
			prepara(t, p)
			inizio := time.Now()
			st, err := p.a.aspettaLaVersione(context.Background(), binarioDi(p.a.radice, "1.0.0"), senzaSoglia, p.id)
			if err == nil || errors.Is(err, errComandoMorto) || time.Since(inizio) < p.a.tempoAvvio {
				t.Errorf("dopo %v: %+v %v", time.Since(inizio), st, err)
			}
		})
	}
	// Il controllo delle prove qui sopra: senza dubbi smette.
	p := nuovaProva(t)
	p.a.comandoAspetta, p.a.salute = morto, saluteFunzione(func() error { return errPagina })
	p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(p.id)))
	if _, err := p.a.aspettaLaVersione(context.Background(), "", senzaSoglia, p.id); !errors.Is(err, errComandoMorto) {
		t.Error(err)
	}
	// Senza id, come nelle riprese e nel rientro, non smette mai.
	p.a.tempoAvvio = 50 * time.Millisecond
	if _, err := p.a.aspettaLaVersione(context.Background(), "", senzaSoglia, ""); err == nil || errors.Is(err, errComandoMorto) {
		t.Error(err)
	}
}

// La ripresa è una sola per accensione: anche con la pagina di blocco e il comando morto arriva a un esito, non lascia il lavoro a un giro
// che non ci sarà. Vale per la prova, per il ritorno che ne segue e per il ritorno ripreso.
func TestComandoMortoNellaRipresa(t *testing.T) {
	soloPagina := func(n *negozio) {
		n.a.tempoAvvio = 50 * time.Millisecond
		n.a.comandoAspetta = func(string) (bool, error) { return false, nil }
		n.a.salute = saluteFunzione(func() error {
			n.scriviRichiesta(t, richiestaInByte(t, ripresaDi(idInterrotta))) // anche se la pagina la riscrivesse
			return errPagina
		})
	}
	n := inProva(t, false)
	soloPagina(n)
	if e, err := n.chiedi(t, ripresaDi(idInterrotta)); e != aggiorna.EsitoFallito || errors.Is(err, errComandoMorto) || n.corrente(t) != "1.0.0" {
		t.Errorf("prova e ritorno: %q %v, current %s", e, err, n.corrente(t))
	}
	for _, q := range quadriRitorno() {
		r := rimesso(t, q)
		soloPagina(r)
		inizio := time.Now()
		e, err := r.chiedi(t, ripresaDi(idInterrotta))
		if d := time.Since(inizio); e != aggiorna.EsitoFallito || errors.Is(err, errComandoMorto) || d < r.a.tempoAvvio {
			t.Errorf("ritorno, %s: %q %v dopo %v", q.nome, e, err, d)
		}
	}
}

// Il rientro resta com'è (la voce 89): con il comando morto si aspetta e si scrive l'esito.
func TestComandoMortoNelRientro(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.tempoAvvio = 50 * time.Millisecond
	p.a.comandoAspetta = func(string) (bool, error) {
		return p.corrente(t) == "1.0.0" || p.ultimo(t).Esito != aggiorna.EsitoRientroInCorso, nil
	}
	p.a.salute = saluteFunzione(func() error {
		if p.corrente(t) == "1.3.0" {
			p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(p.id)))
		}
		return errPagina
	})
	var rientra time.Time
	registra := p.a.registra
	p.a.registra = func(f string, s aggiorna.Scambio) error {
		if s.Esito == aggiorna.EsitoRientroInCorso {
			rientra = time.Now()
		}
		return registra(f, s)
	}
	e, err := p.a.esegui(context.Background())
	if e != aggiorna.EsitoFallito || errors.Is(err, errComandoMorto) || rientra.IsZero() || time.Since(rientra) < p.a.tempoAvvio {
		t.Errorf("%q %v", e, err)
	}
}
