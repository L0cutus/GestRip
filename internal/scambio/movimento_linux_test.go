//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// «dati-in-movimento» (slice 274, D-269) nei tre giri che spostano il database: servizio fermato, stato scritto, servizio
// fermato di nuovo, rinomine, current durevole, e solo allora l'esito che lascia partire la versione giusta.

// giroMovimento è uno dei tre giri; volta dice quale «dati-in-movimento» del giro è il suo (il rientro viene dopo un
// torna-indietro).
type giroMovimento struct {
	nome, da, a, bene, poi string
	torna                  bool
	volta                  int
	prepara                func(t *testing.T) *prova
}

func giriMovimento() []giroMovimento {
	return []giroMovimento{
		{"ritorno", "1.0.0", "1.3.0", aggiorna.EsitoRitornato, aggiorna.EsitoRitornoInCorso, false, 1, func(t *testing.T) *prova {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.erroriUnaVolta["binario"] = errFinto
			return p
		}},
		{"torna-indietro", "1.3.0", "1.0.0", aggiorna.EsitoRitornato, aggiorna.EsitoRitornoInCorso, true, 1, func(t *testing.T) *prova {
			return nuovaProvaTorna(t).prova
		}},
		{"rientro", "1.3.0", "1.0.0", aggiorna.EsitoRientrato, aggiorna.EsitoRientroInCorso, true, 2, func(t *testing.T) *prova {
			return nuovaProvaRientro(t).prova
		}},
	}
}

// chiParte sono le eccezioni di serve (cmd/gestrip, giornale.go) per operazione ed esito: un test di cmd/gestrip controlla che
// siano proprio quelle vere.
func chiParte(t *testing.T) map[string]map[string][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "chi-parte.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]map[string][]string
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// mondo guarda un giro da fuori: dopo ogni passo qualcuno prova ad avviare il servizio, che parte se serve lo permette.
type mondo struct {
	t         *testing.T
	p         *prova
	g         giroMovimento
	regole    map[string]map[string][]string
	durevole  string // l'ultimo current sicuro sul disco
	acceso    bool
	eventi    []string
	partite   map[string]bool // versione partita da fuori, dopo quale passo
	movimenti int             // i «dati-in-movimento» chiesti fin qui
	rinomine  int             // quelle riuscite del movimento del giro
	// guasti e blackout.
	registra  func(esito string, vera func() error) error
	ferma     func(vera func() error) error
	rinomina  func(vera func() error) error
	spegniA   int    // l'evento a cui manca la corrente (da 1)
	spegni    func() // il blackout; nil: un panico
	senzaAltr bool
}

func osserva(t *testing.T, g giroMovimento) *mondo {
	t.Helper()
	m := &mondo{t: t, p: g.prepara(t), g: g, regole: chiParte(t), partite: map[string]bool{}}
	m.durevole = m.p.corrente(t)
	a := m.p.a
	registra, scambia, rinomina := a.registra, a.scambia, a.rinominaIn
	a.registra = func(file string, sc aggiorna.Scambio) error {
		if sc.Esito == aggiorna.EsitoDatiInMovimento {
			m.movimenti++
		}
		m.passo("prima di " + sc.Esito)
		vera := func() error { return registra(file, sc) }
		err := vera
		if m.registra != nil {
			err = func() error { return m.registra(sc.Esito, vera) }
		}
		e := err()
		m.passo(sc.Esito)
		return e
	}
	a.scambia = func(radice, v string) error {
		err := scambia(radice, v)
		if c, errC := aggiorna.Corrente(radice); errC == nil && c.String() == v {
			m.daFuori("la rinomina di current verso " + v) // si vede già, ma non è ancora durevole
		}
		if err == nil {
			m.durevole = v
		}
		m.passo("scambia " + v)
		return err
	}
	a.rinominaIn = func(dfdDa int, da string, dfdA int, nome string) error {
		if m.acceso {
			t.Errorf("rinomina di %s con il servizio acceso: %v", da, m.eventi)
		}
		vera := func() error { return rinomina(dfdDa, da, dfdA, nome) }
		var err error
		if m.rinomina != nil && m.nelMovimento() {
			err = m.rinomina(vera)
		} else {
			err = vera()
		}
		if err == nil && m.nelMovimento() {
			m.rinomine++
		}
		m.passo("rinomina")
		return err
	}
	a.servizio = servizioOsservato{a.servizio, m}
	return m
}

func (m *mondo) nelMovimento() bool { return m.movimenti == m.g.volta }

type servizioOsservato struct {
	Servizio
	m *mondo
}

func (s servizioOsservato) Ferma(ctx context.Context) error {
	vera := func() error {
		err := s.Servizio.Ferma(ctx)
		s.m.acceso = s.m.acceso && err != nil
		return err
	}
	var err error
	if s.m.ferma != nil && s.m.nelMovimento() {
		err = s.m.ferma(vera)
	} else {
		err = vera()
	}
	s.m.passo("ferma")
	return err
}

func (s servizioOsservato) Avvia(ctx context.Context) error {
	if s.m.eventi[len(s.m.eventi)-1] == aggiorna.EsitoFallito {
		// La riaccensione della 278: serve mostra la pagina, e non lavora sui dati.
		if v := s.m.p.corrente(s.m.t); s.m.puòPartire(v) || v != s.m.durevole {
			s.m.t.Errorf("riaccesa la %s, current durevole %s: %v", v, s.m.durevole, s.m.eventi)
		}
		err := s.Servizio.Avvia(ctx)
		s.m.passo("riaccendi")
		return err
	}
	if v := s.m.p.corrente(s.m.t); !s.m.puòPartire(v) {
		s.m.t.Errorf("l'aiutante avvia la %s, ma serve la ferma: %v", v, s.m.eventi)
	}
	err := s.Servizio.Avvia(ctx)
	s.m.acceso = true
	s.m.passo("avvia")
	return err
}

// puòPartire: le eccezioni di serve, con il giornale in corso, per la versione v.
func (m *mondo) puòPartire(v string) bool {
	u := m.p.ultimo(m.t)
	operazione, esito, ruolo := giornale.OperazioneAggiornamento, "", "arrivo"
	if m.g.torna {
		operazione = giornale.OperazioneTornaIndietro
	}
	if u.Id == m.p.id {
		esito = u.Esito
	}
	if v == m.g.da {
		ruolo = "partenza"
	}
	return slices.Contains(m.regole[operazione][esito], ruolo)
}

// passo è un passo dell'aiutante appena fatto: qualcuno prova ad avviare il servizio (systemd avvia sempre la versione di
// current; una lanciata a mano da releases la ferma versioneFuoriPosto).
func (m *mondo) passo(nome string) {
	m.t.Helper()
	m.eventi = append(m.eventi, nome)
	if m.spegniA == len(m.eventi) {
		if m.spegni != nil {
			m.spegni()
		}
		panic(blackout{})
	}
	m.daFuori(nome)
}

// daFuori è un tentativo di avvio dopo quel passo.
func (m *mondo) daFuori(nome string) {
	m.t.Helper()
	v := m.p.corrente(m.t)
	if m.senzaAltr || m.acceso || !m.puòPartire(v) {
		return
	}
	if v != m.durevole {
		m.t.Errorf("dopo «%s» parte la %s, ma sul disco current è %s", nome, v, m.durevole)
	}
	b, err := os.ReadFile(filepath.Join(m.p.a.cartellaDati, NomeDatabase))
	if suo := string(b) == contenutoNuovo; err != nil || suo != (v == "1.3.0") {
		m.t.Errorf("dopo «%s» parte la %s sul database «%s» (%v): %v", nome, v, b, err, m.eventi)
	}
	m.acceso = true
	m.partite[v+" dopo "+nome] = true
}

// Il giro buono: nessuno parte sui dati di un'altra versione, le rinomine trovano sempre il servizio fermo e l'ordine è quello
// della D-269.
func TestMovimentoOrdine(t *testing.T) {
	for _, g := range giriMovimento() {
		t.Run(g.nome, func(t *testing.T) {
			m := osserva(t, g)
			if esito, _ := m.p.a.esegui(context.Background()); esito != g.bene {
				t.Fatalf("%q, voluto %q: %v", esito, g.bene, m.eventi)
			}
			// Dall'ultimo «dati-in-movimento» all'esito che lascia partire.
			i := len(m.eventi) - 1
			for ; i > 0 && m.eventi[i] != aggiorna.EsitoDatiInMovimento; i-- {
			}
			if i == 0 {
				t.Fatalf("«dati-in-movimento» mai scritto: %v", m.eventi)
			}
			if m.eventi[i-2] != "ferma" {
				t.Errorf("il servizio non era fermato prima dello stato: %v", m.eventi)
			}
			verso := "scambia " + map[bool]string{true: "1.3.0", false: "1.0.0"}[g.nome == "rientro"]
			voluti := append(append([]string{"ferma"}, slices.Repeat([]string{"rinomina"}, m.rinomine)...), verso, "prima di "+g.poi, g.poi, "avvia")
			if resto := m.eventi[i+1:]; m.rinomine < 2 || len(resto) < len(voluti) || !slices.Equal(resto[:len(voluti)], voluti) {
				t.Errorf("dopo lo stato %v, voluti %v", resto, voluti)
			}
			// La finestra fra la prima fermata e lo stato c'è davvero nel ritorno e nel rientro: senza, la seconda fermata non
			// proverebbe niente.
			if v := m.partite["1.3.0 dopo ferma"] || m.partite["1.0.0 dopo ferma"]; v != (g.nome != "torna-indietro") {
				t.Errorf("riaccesi da fuori: %v", m.partite)
			}
		})
	}
}

// Quello che «dati-in-movimento» dice: id, versioni, riferimento e il posto vero dei dati, già deciso prima di spostarli.
func TestMovimentoStatoScritto(t *testing.T) {
	for _, g := range giriMovimento() {
		t.Run(g.nome, func(t *testing.T) {
			m := osserva(t, g)
			var visto aggiorna.Scambio
			m.registra = func(esito string, vera func() error) error {
				err := vera()
				if esito == aggiorna.EsitoDatiInMovimento {
					visto = m.p.ultimo(t)
				}
				return err
			}
			_, _ = m.p.a.esegui(context.Background())
			u := m.p.ultimo(t)
			riferimento := ""
			if g.torna {
				riferimento = idRiferimento
			}
			if visto.Id != m.p.id || visto.Da != g.da || visto.A != g.a || visto.Riferimento != riferimento || visto.Messaggio == "" ||
				visto.DatiNuovi != u.DatiNuovi || u.DatiNuovi == "" {
				t.Errorf("stato %+v, alla fine %+v", visto, u)
			}
			if _, err := os.Lstat(u.DatiNuovi); err != nil {
				t.Error(err)
			}
		})
	}
}

// Stato non scritto, scritto ma non durevole, seconda fermata non riuscita: nessuna rinomina, e nessun esito dice dati che non
// ci sono. Nel torna-indietro l'attuale riparte, ma solo con «fallito-prima» scritto davvero.
func TestMovimentoNonComincia(t *testing.T) {
	inMovimento := aggiorna.EsitoDatiInMovimento
	for _, g := range giriMovimento() {
		for _, c := range []struct {
			nome string
			// stato: "" si scrive, «no» non si scrive, «non durevole» si scrive ma l'fsync cade; lo stesso per l'esito finale.
			stato, finale string
			fermata       error
		}{
			{"stato non scritto", "no", "", nil},
			{"stato non durevole", "non durevole", "", nil},
			{"seconda fermata non riuscita", "", "", errFinto},
			{"stato ed esito non scritti", "no", "no", nil},
			{"stato non durevole, esito non scritto", "non durevole", "no", nil},
			{"stato non scritto, esito non durevole", "no", "non durevole", nil},
			{"seconda fermata non riuscita, esito non scritto", "", "no", errFinto},
			{"seconda fermata non riuscita, esito non durevole", "", "non durevole", errFinto},
		} {
			t.Run(g.nome+"/"+c.nome, func(t *testing.T) {
				m := osserva(t, g)
				// Qui interessa chi avvia l'aiutante, non chi arriva da fuori.
				m.senzaAltr = true
				guasto := func(come string, vera func() error) error {
					switch come {
					case "no":
						return errFinto
					case "non durevole":
						return errors.Join(vera(), errFinto)
					}
					return vera()
				}
				fermate, dopoLoStato := 0, 0
				m.registra = func(esito string, vera func() error) error {
					switch {
					case !m.nelMovimento():
						return vera()
					case esito == inMovimento:
						dopoLoStato = len(m.eventi) + 1
						return guasto(c.stato, vera)
					}
					return guasto(c.finale, vera)
				}
				m.ferma = func(vera func() error) error {
					fermate++
					if c.fermata != nil {
						return c.fermata
					}
					return vera()
				}
				prima := foto(t, m.p.a.cartellaDati)
				esito, err := m.p.a.esegui(context.Background())
				voluto := aggiorna.EsitoFallito
				if g.nome == "torna-indietro" {
					voluto = aggiorna.EsitoFallitoPrima
				}
				if esito != voluto || !errors.Is(err, errFinto) && !strings.Contains(fmt.Sprint(err), errFinto.Error()) {
					t.Fatalf("%q %v", esito, err)
				}
				if m.rinomine != 0 || slices.Contains(m.eventi[dopoLoStato:], "rinomina") {
					t.Errorf("rinomine: %v", m.eventi)
				}
				if voluta := map[bool]int{true: 1}[c.fermata != nil]; fermate != voluta {
					t.Errorf("%d fermate dopo lo stato, volute %d: %v", fermate, voluta, m.eventi)
				}
				riparte := slices.Contains(m.eventi[dopoLoStato:], "avvia")
				if riparte != (g.nome == "torna-indietro" && c.finale == "") {
					t.Errorf("riparte %v: %v", riparte, m.eventi)
				}
				u := m.p.ultimo(t)
				switch {
				case c.finale != "no":
					if u.Esito != voluto || u.Id != m.p.id {
						t.Errorf("stato %+v", u)
					}
					if g.nome == "rientro" {
						if u.DatiNuovi != filepath.Join(m.p.a.cartellaDati, cartellaMessaAtteso) {
							t.Errorf("i dati dell'attuale sono ancora da parte, ma lo stato dice %q", u.DatiNuovi)
						}
					} else if u.DatiNuovi != "" {
						t.Errorf("dati_nuovi di dati che non ci sono: %q", u.DatiNuovi)
					}
				case c.stato != "no":
					if u.Esito != inMovimento {
						t.Errorf("doveva restare «dati-in-movimento»: %+v", u)
					}
				}
				if g.nome == "ritorno" {
					dopo := foto(t, m.p.a.cartellaDati)
					for k, v := range prima {
						if dopo[k] != v {
							t.Errorf("%s cambiato", k)
						}
					}
					for k := range dopo {
						if strings.Contains(k, ".dopo-") {
							t.Errorf("messo da parte %s", k)
						}
					}
				}
			})
		}
	}
}

// Rinomine disfatte per intero, o una non disfatta: gli esiti di prima della 274, che coprono «dati-in-movimento»; dati_nuovi
// c'è solo se qualcosa è rimasto da parte. Nel torna-indietro l'attuale riparte solo con l'esito scritto.
func TestMovimentoRinomineDisfatte(t *testing.T) {
	for _, g := range giriMovimento() {
		for _, c := range []struct {
			nome              string
			resta, nonScritto bool
		}{{"disfatte", false, false}, {"disfatte, esito non scritto", false, true}, {"una non disfatta", true, false}} {
			t.Run(g.nome+"/"+c.nome, func(t *testing.T) {
				m := osserva(t, g)
				m.senzaAltr = true
				n := 0
				m.rinomina = func(vera func() error) error {
					if n++; n == 2 || c.resta && n > 2 {
						return errFinto
					}
					return vera()
				}
				if c.nonScritto {
					m.registra = func(esito string, vera func() error) error {
						if m.nelMovimento() && esito != aggiorna.EsitoDatiInMovimento {
							return errFinto
						}
						return vera()
					}
				}
				esito, err := m.p.a.esegui(context.Background())
				voluto := aggiorna.EsitoFallito
				if g.nome == "torna-indietro" && !c.resta {
					voluto = aggiorna.EsitoFallitoPrima
				}
				u := m.p.ultimo(t)
				if err == nil || esito != voluto || n < 3 {
					t.Fatalf("%q %v, %d rinomine", esito, err, n)
				}
				if c.nonScritto {
					voluto = aggiorna.EsitoDatiInMovimento
				}
				if u.Esito != voluto {
					t.Errorf("stato %+v", u)
				}
				if riparte := m.eventi[len(m.eventi)-1] == "avvia"; riparte != (g.nome == "torna-indietro" && !c.resta && !c.nonScritto) {
					t.Errorf("riparte %v: %v", riparte, m.eventi)
				}
				if vuole := c.resta || c.nonScritto || g.nome == "rientro"; (u.DatiNuovi != "") != vuole {
					t.Errorf("dati_nuovi %q", u.DatiNuovi)
				}
			})
		}
	}
}

// Rinomine disfatte solo in parte (una inversa cade, un'altra riesce), oppure fatte o disfatte ma non durevoli: il messaggio non
// dice mai che i dati sono tutti da parte, e dati_nuovi non è mai un nome che non c'è.
func TestMovimentoDatiIncerti(t *testing.T) {
	for _, g := range giriMovimento() {
		for _, c := range []struct {
			nome   string
			cadono []int // le rinomine che cadono, da 1: database, -wal, copia, poi quelle inverse
			fsync  bool
			dopo   string // per il ritorno, il suffisso del nome in dati_nuovi; "no": vuoto
		}{
			{"disfatte in parte", []int{3, 4}, false, "-wal"},
			{"disfatte, non durevoli", []int{3}, true, "no"},
			{"fatte, non durevoli", nil, true, ""},
		} {
			t.Run(g.nome+"/"+c.nome, func(t *testing.T) {
				m := osserva(t, g)
				m.senzaAltr = true
				n := 0
				m.rinomina = func(vera func() error) error {
					if n++; slices.Contains(c.cadono, n) {
						return errFinto
					}
					return vera()
				}
				vera := m.p.a.fsyncCartella
				m.p.a.fsyncCartella = func(fd int) error {
					if c.fsync && n >= 3 {
						return errFinto
					}
					return vera(fd)
				}
				esito, err := m.p.a.esegui(context.Background())
				u := m.p.ultimo(t)
				if esito != aggiorna.EsitoFallito || err == nil || u.Esito != esito || m.eventi[len(m.eventi)-1] == "avvia" {
					t.Fatalf("%q %v %+v", esito, err, u)
				}
				if !strings.Contains(u.Messaggio, aggiorna.NotaDatiIncerti) || strings.Contains(u.Messaggio, "i dati della versione nuova sono in ") ||
					strings.Contains(u.Messaggio, "il database e i media di adesso sono in ") {
					t.Errorf("messaggio: %s", u.Messaggio)
				}
				voluto := filepath.Join(m.p.a.cartellaDati, cartellaMessaAtteso)
				if g.nome == "ritorno" {
					voluto = filepath.Join(m.p.a.cartellaDati, dopoAtteso+c.dopo)
					if c.dopo == "no" {
						voluto = ""
					}
				}
				if u.DatiNuovi != voluto {
					t.Errorf("dati_nuovi %q, voluto %q", u.DatiNuovi, voluto)
				}
				if _, err := os.Lstat(u.DatiNuovi); u.DatiNuovi != "" && err != nil {
					t.Errorf("dati_nuovi non c'è: %v", err)
				}
				if c.dopo == "-wal" && g.nome != "rientro" {
					if !strings.Contains(u.Messaggio, "non al suo posto: "+NomeDatabase+"-wal") {
						t.Errorf("il messaggio non dice quale file manca: %s", u.Messaggio)
					}
				}
			})
		}
	}
}

// Manca la corrente a ogni passo dei tre giri. Con il giornale interrotto nessuno parte; la ripresa chiude i quadri in
// cui il database non è stato toccato («dati-in-movimento» solo nel torna-indietro, prima della prima rinomina; «cambio-in-corso» con
// current ancora sulla partenza, slice 283), finisce le prove della nuova, e quelli in
// cui il database di prima è già al suo posto (slice 276). Le rinomine a metà e il rientro restano fermi.
func TestMovimentoBlackoutOvunque(t *testing.T) {
	for _, g := range giriMovimento() {
		t.Run(g.nome, func(t *testing.T) {
			ripresiInMovimento, fermi, visti := 0, 0, map[string]bool{} // visti: gli esiti trovati con la nuova corrente
			for n := 1; ; n++ {
				m := osserva(t, g)
				m.senzaAltr, m.spegniA = true, n
				operazione := giornale.OperazioneAggiornamento
				if g.torna {
					operazione = giornale.OperazioneTornaIndietro
				}
				m.p.interrompi(t, operazione, g.da, g.a, m.p.id, 2)
				spento := func() (spento bool) {
					defer func() {
						if x := recover(); x != nil {
							if _, spento = x.(blackout); !spento {
								panic(x)
							}
						}
					}()
					_, _ = m.p.a.esegui(context.Background())
					return false
				}()
				if !spento {
					if n < 10 || fermi == 0 || (ripresiInMovimento > 0) != (g.nome == "torna-indietro") {
						t.Errorf("%d passi, %d fermi, %d ripresi con i dati in movimento", n-1, fermi, ripresiInMovimento)
					}
					if g.nome == "ritorno" && !(visti[aggiorna.EsitoCambioInCorso] && visti[aggiorna.EsitoProvaInCorso] && visti[aggiorna.EsitoDatiInMovimento]) {
						t.Errorf("con la nuova corrente visti solo %v", visti)
					}
					return
				}
				passo := fmt.Sprintf("passo %d (%s)", n, m.eventi[n-1])
				u := m.p.ultimo(t)
				suo := u.Id == m.p.id
				rinominato := slices.Contains(m.eventi, "rinomina")
				finale := suo && slices.Contains([]string{aggiorna.EsitoRitornato, aggiorna.EsitoRientrato}, u.Esito)
				intatto := !rinominato && !finale && m.p.corrente(t) == g.da
				copia := m.p.id
				if g.torna {
					copia = idRiferimento
				}
				_, errCopia := os.Lstat(filepath.Join(m.p.a.cartellaDati, CartellaCopie, copia, NomeDatabase))
				// movimenti a 2 e lo stato già scritto: il rientro è cominciato.
				rimesso := suo && !finale && rinominato && errors.Is(errCopia, os.ErrNotExist) &&
					(m.movimenti < 2 || u.Esito == aggiorna.EsitoRitornoInCorso) &&
					(!g.torna || u.Esito == aggiorna.EsitoRitornoInCorso || m.p.corrente(t) != "1.0.0") // lì può essere un rientro
				// Slice 280: la nuova era in prova, o si stava per spostare i dati.
				inProva := !g.torna && !finale && !rinominato && m.p.corrente(t) == g.a &&
					(!suo || slices.Contains([]string{aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso, aggiorna.EsitoDatiInMovimento}, u.Esito))
				visti[u.Esito] = visti[u.Esito] || (inProva && suo)
				scritti(t, m.p.a, m.p.a.adesso())
				primaDati := foto(t, m.p.a.cartellaDati)
				primaStato, _ := os.ReadFile(m.p.a.fileStato) // può non esserci ancora
				// Alla nuova accensione il comando non c'è più.
				m.spegniA = 0
				m.p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(m.p.a.cartellaDati, id) }
				m.p.a.accensione = func() (string, error) { return "accensione-2", nil }
				m.p.erroriUnaVolta["salute"] = errFinto // il servizio finto risponde sempre, ma al PC riacceso è fermo
				esito, err := m.p.chiedi(t, ripresaDi(m.p.id))
				dopoStato, _ := os.ReadFile(m.p.a.fileStato)
				if (!rimesso || g.nome != "rientro") && !inProva && !uguali(primaDati, foto(t, m.p.a.cartellaDati)) {
					t.Errorf("%s: la ripresa ha cambiato i dati", passo)
				}
				switch {
				case finale:
					if err != nil || esito != "" {
						t.Errorf("%s: %q %v", passo, esito, err)
					}
				case intatto:
					if v := m.p.ultimo(t); err != nil || esito != aggiorna.EsitoFallitoPrima || v.Esito != esito || v.DatiNuovi != "" || !m.acceso {
						t.Errorf("%s: doveva riprendersi: %q %v %+v", passo, esito, err, v)
					}
					if u.Esito == aggiorna.EsitoDatiInMovimento && m.nelMovimento() {
						ripresiInMovimento++
					}
				case inProva:
					v := m.p.ultimo(t)
					riuscita := esito == aggiorna.EsitoRiuscito && u.Esito != aggiorna.EsitoDatiInMovimento && uguali(primaDati, foto(t, m.p.a.cartellaDati)) && m.p.corrente(t) == g.a
					tornata := esito == aggiorna.EsitoRitornato && m.p.corrente(t) == g.da && v.DatiNuovi != ""
					if v.Esito != esito || !m.acceso || (!riuscita && !tornata) {
						t.Errorf("%s: doveva finire la prova o il ritorno: %q %v %+v", passo, esito, err, v)
					}
				case rimesso:
					voluto := aggiorna.EsitoRitornato
					if g.nome == "rientro" { // lì la versione di prima non risponde: nessun rientro da solo, serve il tecnico
						voluto = aggiorna.EsitoFallito
					}
					if v := m.p.ultimo(t); esito != voluto || (err == nil) != (g.nome != "rientro") || v.Esito != esito || v.DatiNuovi != u.DatiNuovi ||
						m.p.corrente(t) != "1.0.0" {
						t.Errorf("%s: doveva finire il ritorno: %q %v %+v", passo, esito, err, v)
					}
				default:
					fermi++
					if err == nil || esito != "" || m.p.chiamate != nil || string(primaStato) != string(dopoStato) {
						t.Errorf("%s: doveva restare fermo: %q %v %v", passo, esito, err, m.p.chiamate)
					}
				}
			}
		})
	}
}

// La cartella media di messi-da-parte c'è sempre quando si scrive «dati-in-movimento», anche in un negozio senza archivio
// media: la ripresa la pretende (cartellaDelMovimento).
func TestMovimentoMediaSempre(t *testing.T) {
	p := nuovaProvaTorna(t)
	if err := os.RemoveAll(p.media()); err != nil {
		t.Fatal(err)
	}
	registra, visti := p.a.registra, 0
	p.a.registra = func(file string, sc aggiorna.Scambio) error {
		if sc.Esito == aggiorna.EsitoDatiInMovimento {
			visti++
			if fi, err := os.Lstat(filepath.Join(sc.DatiNuovi, CartellaMedia)); err != nil || !fi.IsDir() {
				t.Errorf("media: %v %v", fi, err)
			}
		}
		return registra(file, sc)
	}
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRitornato || err != nil || visti != 1 {
		t.Fatalf("%q %v, visti %d", esito, err, visti)
	}
}
