//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// La ripresa di un ritorno con il database di prima già rimesso (slice 276): 1.0.0 è la versione di prima, 1.3.0 l'altra.

type quadroRitorno struct {
	nome             string
	torna, suPrima   bool // torna-indietro; current già sulla versione di prima
	partita          bool // «ritorno-in-corso»: la versione di prima può aver già scritto
	da, a, operaz    string
	riferimento      string
	datiNuovi, copia string // relativi alla cartella dei dati
}

func quadriRitorno() []quadroRitorno {
	var q []quadroRitorno
	for _, torna := range []bool{false, true} {
		for i, nome := range []string{"current sull'altra", "mai partita", "forse partita"} {
			if torna && i == 1 { // si confonde con un rientro appena annunciato: resta fermo (TestRitornoORientro)
				continue
			}
			x := quadroRitorno{nome: nome, torna: torna, suPrima: i > 0, partita: i == 2, da: "1.0.0", a: "1.3.0",
				operaz: giornale.OperazioneAggiornamento, copia: CartellaCopie + "/" + idInterrotta,
				datiNuovi: PrefissoDopo + idInterrotta + "-20261228T210000Z"}
			if torna {
				x.da, x.a, x.operaz, x.riferimento = "1.3.0", "1.0.0", giornale.OperazioneTornaIndietro, idDaDisfare
				x.copia = CartellaCopie + "/" + idDaDisfare
				x.datiNuovi = CartellaMessiDaParte + "/20261228-210000-" + idInterrotta
			}
			x.nome = x.operaz + ", " + nome
			q = append(q, x)
		}
	}
	return q
}

func (q quadroRitorno) scambio(p *prova) aggiorna.Scambio {
	e := aggiorna.EsitoDatiInMovimento
	if q.partita {
		e = aggiorna.EsitoRitornoInCorso
	}
	return aggiorna.Scambio{Esito: e, Id: idInterrotta, Da: q.da, A: q.a, Riferimento: q.riferimento, Messaggio: "x",
		DatiNuovi: filepath.Join(p.a.cartellaDati, filepath.FromSlash(q.datiNuovi))}
}

// negozio è il computer visto dalla ripresa: il servizio parte solo se serve lo permetterebbe (tabella chi-parte.json con i
// due lucchetti tenuti; «ritornato» e «rientrato» con il giornale interrotto, che serve chiude), e dopo ogni passo qualcuno prova
// ad avviare da fuori tutte e due le versioni.
type negozio struct {
	*prova
	t               *testing.T
	torna           bool
	regole          map[string]map[string][]string
	acceso, chiuso  bool
	sordo           bool // acceso ma non risponde
	fermate, avvii  int
	eventi          []string
	spegniA         int
	spegni          func()
	dopoLaFermata   func()
	sottoLucchetti  func()
	fermaKo         func(volta int) error
	avviaKo, altroB bool
	nuovaPuò        bool // slice 280: la nuova è in prova, e parte dopo «prova-in-corso» (283)
	nuovaSorda      bool // parte ma non risponde
	nuovaApre       bool // parte e si apre: lo segna come serve
	altroSullaPorta bool // risponde un programma che non è il servizio
	lucchettiKo     bool // lasciare i lucchetti dà errore
	registraKo      map[string]error
}

// fsyncVero: fsyncDellaCartella è una variabile sola, e una prova può fare più negozi.
var fsyncVero = fsyncDellaCartella

func nuovoNegozio(t *testing.T, p *prova, torna bool) *negozio {
	t.Helper()
	n := &negozio{prova: p, t: t, torna: torna, regole: chiParte(t), registraKo: map[string]error{}}
	a := p.a
	a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(a.cartellaDati, id) }
	registra, scambia, fsync, fsyncC, fstat, stesso := a.registra, a.scambia, a.fsyncCartella, fsyncVero, a.fstat, a.stessoBinario
	a.registra = func(f string, s aggiorna.Scambio) error {
		n.evento("prima di " + s.Esito)
		if err := n.registraKo[s.Esito]; err != nil {
			return err
		}
		err := registra(f, s)
		n.evento(s.Esito)
		if n.lucchettiKo && s.Esito == aggiorna.EsitoRitornato {
			n.rompiILucchetti()
		}
		return err
	}
	a.scambia = func(r, v string) error {
		n.evento("prima di current")
		err := scambia(r, v)
		n.evento("current " + v)
		return err
	}
	a.fsyncCartella = func(fd int) error {
		err := fsync(fd)
		n.evento("fsync")
		return err
	}
	t.Cleanup(func() { fsyncDellaCartella = fsyncC })
	fsyncDellaCartella = func(d string) error {
		err := fsyncC(d)
		n.evento("fsync " + filepath.Base(d))
		return err
	}
	a.fstat = func(fd int, st *statoFile) error {
		if f := n.sottoLucchetti; f != nil && giornale.AggiornamentoInCorso(a.cartellaDati) {
			n.sottoLucchetti = nil
			f()
		}
		return fstat(fd, st)
	}
	a.stessoBinario = func(pid int, b string) error {
		if n.altroB {
			return errFinto
		}
		return stesso(pid, b)
	}
	a.servizio, a.salute = servizioNegozio{n}, saluteNegozio{n}
	return n
}

// rompiILucchetti chiude da sotto i descrittori dei lucchetti dell'operazione: lasciarli darà errore.
func (n *negozio) rompiILucchetti() {
	n.t.Helper()
	voci, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		n.t.Fatal(err)
	}
	chiusi := 0
	for _, v := range voci {
		dove, _ := os.Readlink("/proc/self/fd/" + v.Name())
		if dove == filepath.Join(n.a.cartellaDati, giornale.NomeLucchettoAggiornamento) || dove == filepath.Join(n.a.cartellaDati, giornale.NomeLucchetto) {
			fd, err := strconv.Atoi(v.Name())
			if err := errors.Join(err, unix.Close(fd)); err != nil {
				n.t.Fatal(err)
			}
			chiusi++
		}
	}
	if chiusi != 2 {
		n.t.Fatalf("chiusi %d lucchetti", chiusi)
	}
}

func (n *negozio) evento(nome string) {
	n.t.Helper()
	n.eventi = append(n.eventi, nome)
	if n.spegniA == len(n.eventi) {
		if n.spegni != nil {
			n.spegni()
		}
		panic(blackout{})
	}
	if n.acceso {
		return
	}
	for _, v := range []string{"1.0.0", "1.3.0"} {
		if n.parte(v) && (v != "1.0.0" || !slices.Contains(n.eventi, aggiorna.EsitoRitornoInCorso)) {
			u := n.ultimo(n.t)
			if v == "1.3.0" && (u.Esito == aggiorna.EsitoRientrato || (n.nuovaPuò && (u.Esito == aggiorna.EsitoRiuscito || (u.Esito == aggiorna.EsitoProvaInCorso && slices.Contains(n.eventi, u.Esito))))) {
				continue // rientro finito, o prova annunciata in questo giro (non quella trovata nello stato): è lei che deve partire
			}
			if v != "1.0.0" || (u.Esito != aggiorna.EsitoRitornoInCorso && u.Esito != aggiorna.EsitoRitornato) {
				n.t.Errorf("dopo «%s» parte da fuori la %s: %v", nome, v, n.eventi)
			}
		}
	}
}

// parte dice se serve della versione v partirebbe adesso.
func (n *negozio) parte(v string) bool {
	c, err := aggiorna.Corrente(n.a.radice)
	s, _, errS := aggiorna.LeggiStato(n.a.fileStato)
	if err != nil || errS != nil || c.String() != v {
		return false
	}
	e := s.UltimoScambio.Esito
	switch giornale.Leggi(n.a.cartellaDati).Stato {
	case giornale.Interrotta:
		return (v == "1.3.0" && !n.torna && e == aggiorna.EsitoRiuscito) || (v == "1.0.0" && e == aggiorna.EsitoRitornato) || (v == "1.3.0" && n.torna && e == aggiorna.EsitoRientrato)
	case giornale.InCorso:
		operazione, ruolo := giornale.OperazioneAggiornamento, "partenza"
		if n.torna {
			operazione, ruolo = giornale.OperazioneTornaIndietro, "arrivo"
		}
		if v != "1.0.0" {
			ruolo = map[string]string{"partenza": "arrivo", "arrivo": "partenza"}[ruolo]
		}
		r := giornale.Leggi(n.a.cartellaDati).Reg
		if r.Passo < 1 || r.Passi[r.Passo-1] != passiVeri(operazione)[1] {
			return false
		}
		return giornale.AggiornamentoInCorso(n.a.cartellaDati) && slices.Contains(n.regole[operazione][e], ruolo)
	}
	return false
}

type servizioNegozio struct{ n *negozio }

func (s servizioNegozio) Ferma(context.Context) error {
	n := s.n
	n.fermate++
	if n.fermaKo != nil {
		if err := n.fermaKo(n.fermate); err != nil {
			return err
		}
	}
	n.acceso, n.sordo = false, false
	if f := n.dopoLaFermata; f != nil {
		n.dopoLaFermata = nil
		f()
	}
	n.evento("ferma")
	return nil
}

func (s servizioNegozio) Avvia(context.Context) error {
	n := s.n
	n.avvii++
	v := n.corrente(n.t)
	if n.parte(v) {
		n.acceso, n.sordo = true, n.avviaKo || (v == "1.3.0" && n.nuovaSorda)
		n.chiuso = giornale.Leggi(n.a.cartellaDati).Stato == giornale.Interrotta
		wal := filepath.Join(n.a.cartellaDati, NomeDatabase+"-wal")
		if v == "1.3.0" && n.nuovaApre {
			if err := SegnaAperta(n.a.cartellaDati, idInterrotta); err != nil {
				n.t.Error(err)
			}
		}
		if v == "1.0.0" {
			scriviFile(n.t, wal, "wal di prima")
		} else if err := os.Chtimes(wal, time.Time{}, n.a.adesso()); err != nil { // la nuova scrive mentre è in prova
			n.t.Error(err)
		}
	}
	n.evento("avvia")
	return nil
}

func (s servizioNegozio) Stato(context.Context) (StatoServizio, error) {
	if !s.n.acceso {
		return StatoServizio{Attivo: "inactive"}, nil
	}
	return StatoServizio{Attivo: "active", PID: 4242}, nil
}

type saluteNegozio struct{ n *negozio }

func (s saluteNegozio) Prova(context.Context) error {
	if s.n.altroSullaPorta {
		return nil
	}
	if e := s.n.eventi; s.n.acceso && !(s.n.sordo && len(e) > 0 && e[len(e)-1] == "salute") { // un'attesa a vuoto è un passo solo
		s.n.evento("salute")
	}
	if !s.n.acceso || s.n.sordo {
		return errFinto
	}
	return nil
}

// rimesso prepara il quadro q.
func rimesso(t *testing.T, q quadroRitorno) *negozio {
	t.Helper()
	p := nuovaProva(t)
	dati := func(x string) string { return filepath.Join(p.a.cartellaDati, filepath.FromSlash(x)) }
	scriviFile(t, binarioDi(p.a.radice, "1.3.0"), "programma finto della versione nuova")
	if !q.suPrima {
		if err := aggiorna.Scambia(p.a.radice, "1.3.0"); err != nil {
			t.Fatal(err)
		}
	}
	da := dati(q.datiNuovi)
	if q.torna {
		scriviFile(t, filepath.Join(da, CartellaMedia, "x"), "x")
		da = filepath.Join(da, NomeDatabase)
	}
	for _, s := range []string{"", "-wal"} {
		if err := os.Rename(dati(NomeDatabase+s), da+s); err != nil {
			t.Fatal(err)
		}
	}
	scriviFile(t, dati(NomeDatabase), contenutoDiPrima)
	if q.partita {
		scriviFile(t, dati(NomeDatabase+"-wal"), "wal di prima")
		scriviFile(t, dati(NomeDatabase+"-shm"), "shm di prima")
	}
	if err := os.MkdirAll(dati(q.copia), 0o700); err != nil {
		t.Fatal(err)
	}
	p.interrompi(t, q.operaz, q.da, q.a, idInterrotta, 2)
	p.segnaStato(t, q.scambio(p))
	return nuovoNegozio(t, p, q.torna)
}

// finito controlla la fine buona: versione di prima al lavoro, i suoi dati, quelli dell'altra ancora da parte.
func (n *negozio) finito(q quadroRitorno) {
	n.t.Helper()
	u, voluto := n.ultimo(n.t), q.scambio(n.prova)
	if u.Esito != aggiorna.EsitoRitornato || u.Id != idInterrotta || u.Da != q.da || u.A != q.a || u.Riferimento != q.riferimento ||
		u.DatiNuovi != voluto.DatiNuovi {
		n.t.Errorf("stato %+v", u)
	}
	if !n.acceso || !n.chiuso || n.corrente(n.t) != "1.0.0" {
		n.t.Errorf("acceso %v, giornale chiuso %v, current %s: %v", n.acceso, n.chiuso, n.corrente(n.t), n.eventi)
	}
	da := u.DatiNuovi
	if q.torna {
		da = filepath.Join(da, NomeDatabase)
	}
	for f, c := range map[string]string{filepath.Join(n.a.cartellaDati, NomeDatabase): contenutoDiPrima, da: contenutoNuovo, da + "-wal": walNuovo} {
		if b, err := os.ReadFile(f); err != nil || string(b) != c {
			n.t.Errorf("%s: %q %v", f, b, err)
		}
	}
}

func (n *negozio) riprendi() (string, error) { return n.chiedi(n.t, ripresaDi(idInterrotta)) }

func TestRitornoRipreso(t *testing.T) {
	for _, q := range quadriRitorno() {
		t.Run(q.nome, func(t *testing.T) {
			n := rimesso(t, q)
			if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
				t.Fatalf("%q %v", e, err)
			}
			n.finito(q)
			if m := n.ultimo(t).Messaggio; !strings.HasPrefix(m, aggiorna.InizioRitornoRipreso) || strings.Contains(m, aggiorna.NotaDisco) {
				t.Errorf("messaggio %q", m)
			}
			if n.fermate != 2 || n.avvii != 2 {
				t.Errorf("fermate %d, avvii %d", n.fermate, n.avvii)
			}
			voluti := []string{"fsync stato", "ferma", "fsync", "fsync"}
			if q.torna {
				voluti = append(voluti, "fsync")
			}
			voluti = append(voluti, "prima di current", "current 1.0.0", "prima di ritorno-in-corso", "ritorno-in-corso", "avvia", "salute",
				"prima di ritornato", "ritornato", "ferma", "avvia")
			// Il primo fsync è quello della richiesta tolta.
			if n.eventi = n.eventi[1:]; !slices.Equal(n.eventi, voluti) {
				t.Errorf("passi %v\nvoluti %v", n.eventi, voluti)
			}
		})
	}
}

// interrompiA fa la ripresa e toglie la corrente al passo k; falso se è arrivata in fondo.
func (n *negozio) interrompiA(k int) (spento bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(blackout); !ok {
				panic(r)
			}
			spento = true
		}
	}()
	n.eventi, n.spegniA = nil, k
	_, _ = n.riprendi()
	return false
}

// riaccendiIlPC: accensione nuova; serve chiude se l'esito è già finale, se no chiede la ripresa. Dice se resta da riprendere.
func (n *negozio) riaccendiIlPC(volta int) bool {
	n.a.accensione = func() (string, error) { return fmt.Sprintf("accensione-%d", volta), nil }
	n.eventi, n.spegniA, n.acceso, n.fermate, n.avvii = nil, 0, false, 0, 0
	if n.ultimo(n.t).Esito != aggiorna.EsitoRitornato {
		return true
	}
	if err := n.a.servizio.Avvia(context.Background()); err != nil {
		n.t.Fatal(err)
	}
	return false
}

// ambiguo: torna-indietro con «dati-in-movimento» e current già sulla versione di prima, come un rientro appena annunciato. Dura
// dal cambio di current all'esito dopo: lì la ripresa deve rifiutare con niente toccato, e resta al tecnico.
func (n *negozio) ambiguo(q quadroRitorno) bool {
	n.t.Helper()
	if !q.torna || n.ultimo(n.t).Esito != aggiorna.EsitoDatiInMovimento || n.corrente(n.t) != "1.0.0" {
		return false
	}
	prima := n.foto()
	if e, err := n.riprendi(); err == nil || e != "" || n.fermate+n.avvii != 0 || !strings.Contains(err.Error(), "può essere un rientro") {
		n.t.Errorf("%q %v, fermate %d, avvii %d", e, err, n.fermate, n.avvii)
	}
	n.comePrima(prima)
	return true
}

// La corrente manca a ogni passo della ripresa, e poi di nuovo a ogni passo della ripresa rifatta: si finisce sempre bene.
func TestRitornoRipresoDueBlackout(t *testing.T) {
	for _, q := range quadriRitorno() {
		if q.suPrima && !q.partita { // ci si passa dal primo quadro, spento dopo current
			continue
		}
		t.Run(q.nome, func(t *testing.T) {
			passi := 0
			for i := 1; ; i++ {
				n := rimesso(t, q)
				if !n.interrompiA(i) {
					break
				}
				passi++
				for j := 1; ; j++ {
					n := rimesso(t, q)
					n.interrompiA(i)
					if !n.riaccendiIlPC(2) {
						n.finito(q)
						break
					}
					if n.ambiguo(q) {
						break
					}
					if !n.interrompiA(j) {
						n.finito(q)
						break
					}
					if n.riaccendiIlPC(3) {
						if n.ambiguo(q) {
							continue
						}
						if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
							t.Fatalf("blackout %d e %d: %q %v", i, j, e, err)
						}
					}
					n.finito(q)
					if t.Failed() {
						t.Fatalf("blackout ai passi %d e %d", i, j)
					}
				}
			}
			if passi < 14 {
				t.Errorf("solo %d passi", passi)
			}
		})
	}
}

// Il giro normale spento a ogni passo: se il database di prima era già al suo posto la ripresa lo finisce, se no resta com'era.
func TestRitornoRipresoDaiGiriVeri(t *testing.T) {
	for gi, g := range giriMovimento()[:2] {
		ripresi, provati := 0, 0
		for k := 1; ; k++ {
			m := osserva(t, g)
			m.senzaAltr, m.spegniA = true, k
			m.p.interrompi(t, []string{giornale.OperazioneAggiornamento, giornale.OperazioneTornaIndietro}[gi], g.da, g.a, m.p.id, 2)
			spento := func() (s bool) {
				defer func() { _, s = recover().(blackout) }()
				_, _ = m.p.a.esegui(context.Background())
				return false
			}()
			if !spento {
				break
			}
			m.spegniA = 0
			u := m.p.ultimo(t)
			transizione := u.Id == m.p.id && (u.Esito == aggiorna.EsitoDatiInMovimento || u.Esito == aggiorna.EsitoRitornoInCorso)
			ambiguo := g.torna && u.Esito == aggiorna.EsitoDatiInMovimento && m.p.corrente(t) == "1.0.0"
			copia := m.p.id
			if g.torna {
				copia = idRiferimento
			}
			_, errCopia := os.Lstat(filepath.Join(m.p.a.cartellaDati, CartellaCopie, copia, NomeDatabase))
			n := nuovoNegozio(t, m.p, g.torna)
			n.a.accensione = func() (string, error) { return "accensione-2", nil }
			inProva := !g.torna && errCopia == nil && m.p.corrente(t) == g.a && !slices.Contains(m.eventi, "rinomina") && (u.Id != m.p.id ||
				slices.Contains([]string{aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso, aggiorna.EsitoDatiInMovimento}, u.Esito))
			n.nuovaPuò = inProva
			scritti(t, n.a, n.a.adesso())
			delete(m.p.erroriUnaVolta, "binario") // adesso la nuova risponde
			m.acceso = false
			prima := n.foto()
			e, err := n.chiedi(t, ripresaDi(m.p.id))
			if transizione && errors.Is(errCopia, os.ErrNotExist) && !ambiguo {
				ripresi++
				if err != nil || e != aggiorna.EsitoRitornato || !n.acceso || n.corrente(t) != "1.0.0" {
					t.Errorf("%s, spento al passo %d (%v): %q %v", g.nome, k, m.eventi, e, err)
				}
				continue
			}
			if inProva { // slice 280
				provati++
				voluto, v := aggiorna.EsitoRiuscito, g.a
				if transizione {
					voluto, v = aggiorna.EsitoRitornato, g.da
				}
				if e != voluto || (err != nil) != transizione || !n.acceso || !n.chiuso || n.corrente(t) != v {
					t.Errorf("%s, spento al passo %d (%v): %q %v", g.nome, k, m.eventi, e, err)
				}
				continue
			}
			if u.Id == m.p.id && u.Esito == aggiorna.EsitoRitornato { // già finito: si riavvia soltanto
				if err != nil || n.fermate != 0 || !n.acceso {
					t.Errorf("%s, spento al passo %d: %q %v", g.nome, k, e, err)
				}
				continue
			}
			if !uguali(prima.dati, foto(t, n.a.cartellaDati)) || n.fermate != 0 {
				t.Errorf("%s, spento al passo %d (%v): toccato", g.nome, k, m.eventi)
			}
			if transizione && (!g.torna || ambiguo) && (err == nil || prima.stato != n.foto().stato) {
				t.Errorf("%s, spento al passo %d: doveva restare fermo: %q", g.nome, k, e)
			}
		}
		if ripresi < 4 || (provati > 3) == g.torna {
			t.Errorf("%s: solo %d passi ripresi, %d in prova", g.nome, ripresi, provati)
		}
	}
}

const figlioRitorno = "GESTRIP_FIGLIO_RITORNO"

func TestFiglioRitorno(t *testing.T) {
	v := os.Getenv(figlioRitorno)
	if v == "" {
		t.Skip("lo lancia TestRitornoRipresoUcciso")
	}
	var i, k int
	var segnale syscall.Signal
	if _, err := fmt.Sscan(v, &i, &k, &segnale); err != nil {
		t.Fatal(err)
	}
	n := rimesso(t, quadriRitorno()[i])
	a := n.a
	b, err := json.Marshal(luoghiFiglio{a.radice, a.cartellaDati, a.cartellaStato, a.fileStato, a.cartellaRichiesta, ""})
	if err != nil {
		t.Fatal(err)
	}
	scriviFile(t, filepath.Join(os.Getenv("TMPDIR"), "luoghi.json"), string(b))
	n.spegni = func() {
		_ = syscall.Kill(os.Getpid(), segnale)
		time.Sleep(10 * time.Second) // chi intercetta il segnale arriva vivo in fondo, e la prova lo vede
	}
	n.interrompiA(k)
}

// ucciso lancia la ripresa del quadro i in un processo a sé e lo ferma al passo k con il segnale dato. nil se è arrivata in fondo.
func ucciso(t *testing.T, i, k int, segnale syscall.Signal) *negozio {
	t.Helper()
	q, tmp := quadriRitorno()[i], t.TempDir()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestFiglioRitorno$", "-test.v")
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d %d %d", figlioRitorno, i, k, int(segnale)), "TMPDIR="+tmp)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	var uscita *exec.ExitError
	if !errors.As(err, &uscita) || uscita.Sys().(syscall.WaitStatus).Signal() != segnale {
		t.Fatalf("il figlio non è morto per %v: %v\n%s", segnale, err, out)
	}
	var l luoghiFiglio
	b, err := os.ReadFile(filepath.Join(tmp, "luoghi.json"))
	if err := errors.Join(err, json.Unmarshal(b, &l)); err != nil {
		t.Fatal(err)
	}
	p := nuovaProva(t)
	p.a.radice, p.a.cartellaDati, p.a.cartellaStato, p.a.fileStato, p.a.cartellaRichiesta = l.Radice, l.Dati, l.CartellaStato, l.FileStato, l.Richieste
	p.a.stessoBinario = func(_ int, b string) error {
		if b != binarioDi(l.Radice, "1.0.0") {
			return errFinto
		}
		return nil
	}
	return nuovoNegozio(t, p, q.torna)
}

// Lo stesso con un processo ucciso davvero (niente defer, lucchetti lasciati dal sistema).
func TestRitornoRipresoUcciso(t *testing.T) {
	for i, q := range quadriRitorno() {
		if q.suPrima != q.partita { // i due «mai partita» si vedono già nelle prove sopra
			continue
		}
		for k := 1; ; k++ {
			n := ucciso(t, i, k, syscall.SIGKILL)
			if n == nil {
				if k < 15 {
					t.Errorf("%s: solo %d passi", q.nome, k-1)
				}
				break
			}
			if n.riaccendiIlPC(2) {
				if n.ambiguo(q) {
					continue
				}
				if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
					t.Errorf("%s, ucciso al passo %d: %q %v", q.nome, k, e, err)
				}
			}
			n.finito(q)
		}
	}
}

// Il PC spento dal pulsante o riavviato mentre la ripresa controlla la versione di prima: SIGTERM. L'aiutante non lo intercetta e
// muore lì, l'esito resta «ritorno-in-corso» e all'accensione dopo si finisce. Intercettarlo per scrivere «fallito» vorrebbe il
// tecnico per un riavvio qualunque.
func TestRitornoRipresoSpegnimentoOrdinato(t *testing.T) {
	for i, q := range quadriRitorno() {
		t.Run(q.nome, func(t *testing.T) {
			liscio := rimesso(t, q)
			if e, err := liscio.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
				t.Fatalf("%q %v", e, err)
			}
			k := slices.Index(liscio.eventi, "salute") + 1
			if k == 0 {
				t.Fatalf("nessun controllo: %v", liscio.eventi)
			}
			n := ucciso(t, i, k, syscall.SIGTERM)
			if n == nil {
				t.Fatal("la ripresa è arrivata in fondo nonostante il SIGTERM")
			}
			if u := n.ultimo(t); u.Esito != aggiorna.EsitoRitornoInCorso || n.corrente(t) != "1.0.0" {
				t.Fatalf("dopo il SIGTERM: %+v, current %s", u, n.corrente(t))
			}
			n.riaccendiIlPC(2)
			if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
				t.Fatalf("alla riaccensione: %q %v", e, err)
			}
			n.finito(q)
		})
	}
}

// guastiRitorno: ogni condizione tolta da sola. solo: "" tutti i quadri.
func guastiRitorno() map[string]struct {
	vale   func(q quadroRitorno) bool
	guasta func(t *testing.T, n *negozio, q quadroRitorno)
} {
	type g = struct {
		vale   func(q quadroRitorno) bool
		guasta func(t *testing.T, n *negozio, q quadroRitorno)
	}
	dati := func(n *negozio, x string) string { return filepath.Join(n.a.cartellaDati, filepath.FromSlash(x)) }
	togli := func(t *testing.T, p string) {
		t.Helper()
		if err := errors.Join(func() error { _, err := os.Lstat(p); return err }(), os.RemoveAll(p)); err != nil {
			t.Fatal(err)
		}
	}
	file := func(x string) func(*testing.T, *negozio, quadroRitorno) {
		return func(t *testing.T, n *negozio, _ quadroRitorno) { scriviFile(t, dati(n, x), "x") }
	}
	database := func(n *negozio, q quadroRitorno) string {
		if q.torna {
			return dati(n, q.datiNuovi+"/"+NomeDatabase)
		}
		return dati(n, q.datiNuovi)
	}
	stato := func(f func(n *negozio, s *aggiorna.Scambio)) func(*testing.T, *negozio, quadroRitorno) {
		return func(t *testing.T, n *negozio, q quadroRitorno) {
			s := q.scambio(n.prova)
			f(n, &s)
			n.segnaStato(t, s)
		}
	}
	registro := func(operaz func(q quadroRitorno) string, da, a, id string, passo int) func(*testing.T, *negozio, quadroRitorno) {
		return func(t *testing.T, n *negozio, q quadroRitorno) {
			togli(t, dati(n, giornale.NomeGiornale))
			if da == "" {
				da, a = q.da, q.a
			}
			n.interrompi(t, operaz(q), da, a, id, passo)
		}
	}
	sua := func(q quadroRitorno) string { return q.operaz }
	tutti := func(quadroRitorno) bool { return true }
	torna := func(q quadroRitorno) bool { return q.torna }
	agg := func(q quadroRitorno) bool { return !q.torna }
	mai := func(q quadroRitorno) bool { return !q.partita }
	partita := func(q quadroRitorno) bool { return q.partita }
	return map[string]g{
		"giornale illeggibile":       {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) { scriviFile(t, dati(n, giornale.NomeGiornale), "{") }},
		"giornale di un altro id":    {tutti, registro(sua, "", "", idDiUnAltro, 2)},
		"operazione sconosciuta":     {tutti, registro(func(quadroRitorno) string { return "ripristino" }, "", "", idInterrotta, 2)},
		"giornale al passo di prima": {tutti, registro(sua, "", "", idInterrotta, 1)},
		"giornale senza passi fatti": {tutti, registro(sua, "", "", idInterrotta, 0)},
		"giornale con un altro passo": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) {
			p := dati(n, giornale.NomeGiornale)
			b, err := os.ReadFile(p)
			if err != nil || strings.Count(string(b), passiVeri(q.operaz)[1]) != 1 {
				t.Fatalf("%v: %s", err, b)
			}
			scriviFile(t, p, strings.Replace(string(b), passiVeri(q.operaz)[1], "avvio", 1))
		}},
		"giornale con un passo dopo": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) {
			p, ultimo := dati(n, giornale.NomeGiornale), `"`+passiVeri(q.operaz)[1]+`"`
			b, err := os.ReadFile(p)
			if err != nil || strings.Count(string(b), ultimo) != 1 {
				t.Fatalf("%v: %s", err, b)
			}
			scriviFile(t, p, strings.Replace(string(b), ultimo, ultimo+`,"altro"`, 1))
			if let := giornale.Leggi(n.a.cartellaDati); let.Stato != giornale.Interrotta || len(let.Reg.Passi) != 3 {
				t.Fatalf("%+v", let)
			}
		}},
		"torna-indietro mai partito, current già cambiato": {func(q quadroRitorno) bool { return q.torna && !q.partita },
			func(t *testing.T, n *negozio, _ quadroRitorno) {
				if err := aggiorna.Scambia(n.a.radice, "1.0.0"); err != nil {
					t.Fatal(err)
				}
			}},
		"database da parte vuoto": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) { scriviFile(t, database(n, q), "") }},
		"database da parte che è lo stesso file": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) {
			if err := errors.Join(os.Remove(database(n, q)), os.Link(dati(n, NomeDatabase), database(n, q))); err != nil {
				t.Fatal(err)
			}
		}},
		"database da parte che è lo stesso file del -wal": {func(q quadroRitorno) bool { return q.partita }, func(t *testing.T, n *negozio, q quadroRitorno) {
			if err := errors.Join(os.Remove(database(n, q)), os.Link(dati(n, NomeDatabase+"-wal"), database(n, q))); err != nil {
				t.Fatal(err)
			}
		}},
		"-wal da parte che è lo stesso file del -wal": {func(q quadroRitorno) bool { return q.partita }, func(t *testing.T, n *negozio, q quadroRitorno) {
			if err := errors.Join(os.Remove(database(n, q)+"-wal"), os.Link(dati(n, NomeDatabase+"-wal"), database(n, q)+"-wal")); err != nil {
				t.Fatal(err)
			}
		}},
		"stato illeggibile":     {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) { scriviFile(t, n.a.fileStato, "{") }},
		"nessun esito":          {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) { togli(t, n.a.fileStato) }},
		"esito di un altro id":  {tutti, stato(func(_ *negozio, s *aggiorna.Scambio) { s.Id = idDiUnAltro })},
		"un'altra partenza":     {tutti, stato(func(_ *negozio, s *aggiorna.Scambio) { s.Da = "0.9.0" })},
		"un altro arrivo":       {tutti, stato(func(_ *negozio, s *aggiorna.Scambio) { s.A = "0.9.0" })},
		"fallito":               {tutti, stato(func(_ *negozio, s *aggiorna.Scambio) { s.Esito = aggiorna.EsitoFallito })},
		"rientro in corso":      {tutti, stato(func(_ *negozio, s *aggiorna.Scambio) { s.Esito = aggiorna.EsitoRientroInCorso })},
		"riferimento che manca": {torna, stato(func(_ *negozio, s *aggiorna.Scambio) { s.Riferimento = "" })},
		"riferimento di troppo": {agg, stato(func(_ *negozio, s *aggiorna.Scambio) { s.Riferimento = idDaDisfare })},
		"dati da parte altrove": {tutti, stato(func(n *negozio, s *aggiorna.Scambio) {
			s.DatiNuovi = filepath.Join(n.a.cartellaDati, "altrove", filepath.Base(s.DatiNuovi))
		})},
		"dati da parte non detti": {partita, stato(func(_ *negozio, s *aggiorna.Scambio) { s.DatiNuovi = "" })},
		"dati da parte con un altro timbro": {agg, func(t *testing.T, n *negozio, q quadroRitorno) {
			s := q.scambio(n.prova)
			s.DatiNuovi = dati(n, PrefissoDopo+idInterrotta+"-ieri")
			for _, x := range []string{"", "-wal"} {
				if err := os.Rename(database(n, q)+x, s.DatiNuovi+x); err != nil {
					t.Fatal(err)
				}
			}
			n.segnaStato(t, s)
		}},
		"current sull'altra con ritorno in corso": {partita, func(t *testing.T, n *negozio, _ quadroRitorno) {
			if err := aggiorna.Scambia(n.a.radice, "1.3.0"); err != nil {
				t.Fatal(err)
			}
		}},
		"current su una terza versione": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) {
			scriviFile(t, binarioDi(n.a.radice, "1.2.0"), "x")
			if err := aggiorna.Scambia(n.a.radice, "1.2.0"); err != nil {
				t.Fatal(err)
			}
		}},
		"current che manca": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) { togli(t, filepath.Join(n.a.radice, "current")) }},
		"versione di prima che manca": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) {
			togli(t, filepath.Join(n.a.radice, "releases", "1.0.0"))
		}},
		"versione di prima che è un collegamento": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) {
			d := filepath.Join(n.a.radice, "releases", "1.0.0")
			if err := errors.Join(os.Rename(d, d+"x"), os.Symlink("1.0.0x", d)); err != nil {
				t.Fatal(err)
			}
		}},
		"programma di prima che manca": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) { togli(t, binarioDi(n.a.radice, "1.0.0")) }},
		"database che manca":           {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) { togli(t, dati(n, NomeDatabase)) }},
		"database vuoto":               {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) { scriviFile(t, dati(n, NomeDatabase), "") }},
		"database che è un collegamento": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) {
			if err := errors.Join(os.Rename(dati(n, NomeDatabase), dati(n, "x")), os.Symlink("x", dati(n, NomeDatabase))); err != nil {
				t.Fatal(err)
			}
		}},
		"database in WAL": {mai, func(t *testing.T, n *negozio, _ quadroRitorno) {
			scriviFile(t, dati(n, NomeDatabase), "SQLite format 3\x00\x10\x00\x02\x02")
		}},
		"-wal accanto":              {mai, file(NomeDatabase + "-wal")},
		"-shm accanto":              {mai, file(NomeDatabase + "-shm")},
		"-journal accanto":          {tutti, file(NomeDatabase + "-journal")},
		"copia ancora al suo posto": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) { scriviFile(t, dati(n, q.copia+"/"+NomeDatabase), "x") }},
		"cartella della copia che manca": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) {
			togli(t, dati(n, q.copia))
		}},
		"database da parte che manca": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) { togli(t, database(n, q)) }},
		"database da parte che è un collegamento": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) {
			d := database(n, q)
			if err := errors.Join(os.Rename(d, dati(n, "x")), os.Symlink("x", d)); err != nil {
				t.Fatal(err)
			}
		}},
		"un file in più da parte": {tutti, func(t *testing.T, n *negozio, q quadroRitorno) { scriviFile(t, database(n, q)+"-x", "x") }},
		"due gruppi da parte":     {tutti, file(PrefissoDopo + idInterrotta + "-20261228T220000Z")},
		"due cartelle da parte":   {tutti, file(CartellaMessiDaParte + "/20261228-220000-" + idInterrotta + "/" + CartellaMedia + "/x")},
		"rientro cominciato (prima-provata)": {torna, func(t *testing.T, n *negozio, q quadroRitorno) {
			if err := os.Mkdir(dati(n, q.datiNuovi+"/"+CartellaPrimaProvata), 0o700); err != nil {
				t.Fatal(err)
			}
		}},
		"media da parte che mancano": {torna, func(t *testing.T, n *negozio, q quadroRitorno) { togli(t, dati(n, q.datiNuovi+"/"+CartellaMedia)) }},
		"lucchetto delle operazioni che manca": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) {
			togli(t, dati(n, giornale.NomeLucchetto))
		}},
		"lucchetto dell'aggiornamento che manca": {tutti, func(t *testing.T, n *negozio, _ quadroRitorno) {
			togli(t, dati(n, giornale.NomeLucchettoAggiornamento))
		}},
	}
}

type fotoNegozio struct {
	dati, radice map[string]string
	stato        string
}

func (n *negozio) foto() fotoNegozio {
	b, _ := os.ReadFile(n.a.fileStato)
	return fotoNegozio{foto(n.t, n.a.cartellaDati), foto(n.t, n.a.radice), string(b)}
}

func (n *negozio) comePrima(f fotoNegozio) {
	n.t.Helper()
	if g := n.foto(); !uguali(f.dati, g.dati) || !uguali(f.radice, g.radice) || f.stato != g.stato {
		n.t.Error("un rifiuto ha cambiato qualcosa")
	}
}

// Ogni condizione tolta da sola è un rifiuto con niente toccato: prima della fermata il servizio non si tocca; se il guasto
// arriva dopo la fermata, il servizio si riaccende una volta sola, e mai se la versione corrente non è certa.
func TestRitornoNonRipreso(t *testing.T) {
	for _, q := range quadriRitorno() {
		for nome, g := range guastiRitorno() {
			if !g.vale(q) {
				continue
			}
			dopoLaFermata := strings.HasPrefix(nome, "lucchetto") // lo si scopre solo prendendolo
			t.Run(q.nome+"/"+nome, func(t *testing.T) {
				n := rimesso(t, q)
				g.guasta(t, n, q)
				prima := n.foto()
				if e, err := n.riprendi(); err == nil || e != "" {
					t.Fatalf("accettato: %q %v", e, err)
				}
				n.comePrima(prima)
				if v := map[bool]int{true: 1}[dopoLaFermata]; n.fermate != v || n.avvii != v {
					t.Errorf("fermate %d, avvii %d", n.fermate, n.avvii)
				}
			})
			if dopoLaFermata {
				continue
			}
			t.Run(q.nome+"/dopo la fermata/"+nome, func(t *testing.T) {
				n := rimesso(t, q)
				var prima fotoNegozio
				n.dopoLaFermata = func() { g.guasta(t, n, q); prima = n.foto() }
				if e, err := n.riprendi(); err == nil || e != "" {
					t.Fatalf("accettato: %q %v", e, err)
				}
				n.comePrima(prima)
				spento := nome == "current che manca" || nome == "stato illeggibile"
				if n.fermate != 1 || (n.avvii == 0) != spento || n.avvii > 1 {
					t.Errorf("fermate %d, avvii %d", n.fermate, n.avvii)
				}
			})
		}
	}
}

// Un guasto comparso mentre l'aiutante prende i lucchetti: lo vede l'ultimo quadro. Poi, nella stessa accensione, il segno
// resta e un'altra ripresa non ferma e non avvia più niente.
func TestRitornoRifiutatoSottoILucchetti(t *testing.T) {
	for _, q := range quadriRitorno() {
		t.Run(q.nome, func(t *testing.T) {
			n := rimesso(t, q)
			var prima fotoNegozio
			n.sottoLucchetti = func() {
				scriviFile(t, filepath.Join(n.a.cartellaDati, PrefissoDopo+idInterrotta+"-x"), "x")
				prima = n.foto()
			}
			if e, err := n.riprendi(); err == nil || e != "" || n.fermate != 1 || n.avvii != 1 {
				t.Fatalf("%q %v, fermate %d, avvii %d", e, err, n.fermate, n.avvii)
			}
			n.comePrima(prima)
			if giornale.Leggi(n.a.cartellaDati).Stato != giornale.Interrotta || giornale.AggiornamentoInCorso(n.a.cartellaDati) {
				t.Error("lucchetti ancora tenuti")
			}
			if già, err := GiàTentata(filepath.Join(n.a.cartellaStato, NomeRipresa), idInterrotta, "accensione-1"); err != nil || !già {
				t.Errorf("segno: %v %v", già, err)
			}
			if err := os.Remove(filepath.Join(n.a.cartellaDati, PrefissoDopo+idInterrotta+"-x")); err != nil {
				t.Fatal(err)
			}
			if e, err := n.riprendi(); err == nil || e != "" || n.fermate != 1 || n.avvii != 1 {
				t.Errorf("seconda volta: %q %v, fermate %d, avvii %d", e, err, n.fermate, n.avvii)
			}
			if n.riaccendiIlPC(2); true {
				if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
					t.Errorf("all'accensione dopo: %q %v", e, err)
				}
			}
		})
	}
}

func TestRitornoRipresoGuasti(t *testing.T) {
	estraneo := func(n *negozio) {
		scriviFile(n.t, filepath.Join(n.a.cartellaDati, PrefissoDopo+idInterrotta+"-x"), "x")
	}
	guastaFsync := func(n *negozio, cartella string) {
		vera := fsyncDellaCartella
		fsyncDellaCartella = func(d string) error {
			if d == cartella {
				return errFinto
			}
			return vera(d)
		}
	}
	for _, q := range quadriRitorno() {
		// rifiutato: niente scritto. fallito: servizio fermo, dati_nuovi giusti.
		fallito := func(t *testing.T, n *negozio, e string, err error) {
			t.Helper()
			u := n.ultimo(t)
			if err == nil || e != aggiorna.EsitoFallito || u.Esito != e || u.DatiNuovi != q.scambio(n.prova).DatiNuovi || u.Riferimento != q.riferimento || n.acceso {
				t.Errorf("%q %v, acceso %v, %+v", e, err, n.acceso, u)
			}
		}
		t.Run(q.nome+"/fermata non riuscita", func(t *testing.T) {
			n := rimesso(t, q)
			n.fermaKo = func(int) error { return errFinto }
			prima := n.foto()
			if e, err := n.riprendi(); err == nil || e != "" || n.avvii != 0 {
				t.Errorf("%q %v, avvii %d", e, err, n.avvii)
			}
			n.comePrima(prima)
		})
		t.Run(q.nome+"/segno non scritto", func(t *testing.T) {
			n := rimesso(t, q)
			guastaFsync(n, n.a.cartellaStato)
			prima := n.foto()
			if e, err := n.riprendi(); err == nil || e != "" || n.fermate+n.avvii != 0 {
				t.Errorf("%q %v", e, err)
			}
			n.comePrima(prima)
		})
		t.Run(q.nome+"/rifiuto con la radice non durevole", func(t *testing.T) {
			n := rimesso(t, q)
			guastaFsync(n, n.a.radice)
			n.dopoLaFermata = func() { estraneo(n) }
			if e, err := n.riprendi(); err == nil || e != "" || n.fermate != 1 || n.avvii != 0 {
				t.Errorf("%q %v, fermate %d, avvii %d", e, err, n.fermate, n.avvii)
			}
		})
		t.Run(q.nome+"/rifiuto con l'esito incerto", func(t *testing.T) {
			n := rimesso(t, q)
			n.dopoLaFermata = func() {
				s := q.scambio(n.prova)
				s.Esito, s.Messaggio = aggiorna.EsitoFallito, aggiorna.InizioCurrentIncerto+"x"
				n.segnaStato(t, s)
			}
			if e, err := n.riprendi(); err == nil || e != "" || n.fermate != 1 || n.avvii != 0 {
				t.Errorf("%q %v, fermate %d, avvii %d", e, err, n.fermate, n.avvii)
			}
		})
		cartelle := 2
		if q.torna {
			cartelle = 3
		}
		for i := range cartelle {
			t.Run(fmt.Sprintf("%s/rinomine non durevoli %d", q.nome, i), func(t *testing.T) {
				n := rimesso(t, q)
				vera, volte := n.a.fsyncCartella, 0
				n.a.fsyncCartella = func(fd int) error {
					if n.fermate == 1 {
						if volte++; volte == i+1 {
							return errFinto
						}
					}
					return vera(fd)
				}
				prima := n.foto()
				if e, err := n.riprendi(); !errors.Is(err, errFinto) || e != "" || n.avvii != 1 {
					t.Errorf("%q %v, avvii %d", e, err, n.avvii)
				}
				n.comePrima(prima)
			})
		}
		for _, secondo := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/current non durevole, secondo fsync riuscito=%v", q.nome, secondo), func(t *testing.T) {
				n := rimesso(t, q)
				vera := n.a.scambia
				n.a.scambia = func(r, v string) error { return errors.Join(vera(r, v), aggiorna.ErrScambioNonDurevole) }
				if !secondo {
					guastaFsync(n, n.a.radice)
				}
				if secondo { // la nota c'era già: una volta sola
					x := q.scambio(n.prova)
					x.Messaggio = "x; ATTENZIONE: " + aggiorna.NotaDisco
					n.segnaStato(t, x)
				}
				e, err := n.riprendi()
				if secondo {
					if err != nil || e != aggiorna.EsitoRitornato || strings.Count(n.ultimo(t).Messaggio, aggiorna.NotaDisco) != 1 {
						t.Errorf("%q %v %+v", e, err, n.ultimo(t))
					}
					return
				}
				fallito(t, n, e, err)
				if n.avvii != 0 || !strings.HasPrefix(n.ultimo(t).Messaggio, aggiorna.InizioCurrentIncerto) {
					t.Errorf("avvii %d, %+v", n.avvii, n.ultimo(t))
				}
			})
		}
		if rimesso(t, q).corrente(t) != "1.0.0" {
			t.Run(q.nome+"/current non cambiato", func(t *testing.T) {
				n := rimesso(t, q)
				n.a.scambia = func(string, string) error { return errFinto }
				e, err := n.riprendi()
				fallito(t, n, e, err)
				if n.fermate != 1 || n.avvii != 1 { // fermato all'inizio, e riacceso per la pagina di blocco (slice 278)
					t.Errorf("fermate %d, avvii %d", n.fermate, n.avvii)
				}
			})
		}
		t.Run(q.nome+"/nota sul disco già nell'esito", func(t *testing.T) {
			n := rimesso(t, q)
			s := q.scambio(n.prova)
			s.Messaggio = "x; ATTENZIONE: " + aggiorna.NotaDisco
			n.segnaStato(t, s)
			if e, err := n.riprendi(); err != nil || strings.Count(n.ultimo(t).Messaggio, aggiorna.NotaDisco) != 1 {
				t.Errorf("%q %v %+v", e, err, n.ultimo(t))
			}
		})
		t.Run(q.nome+"/la versione di prima non risponde", func(t *testing.T) {
			n := rimesso(t, q)
			n.avviaKo = true
			e, err := n.riprendi()
			fallito(t, n, e, err)
			if n.fermate != 2 || n.avvii != 2 || n.corrente(t) != "1.0.0" {
				t.Errorf("fermate %d, avvii %d, current %s", n.fermate, n.avvii, n.corrente(t))
			}
		})
		t.Run(q.nome+"/ritorno in corso non scritto", func(t *testing.T) {
			n := rimesso(t, q)
			n.registraKo[aggiorna.EsitoRitornoInCorso] = errFinto
			e, err := n.riprendi()
			fallito(t, n, e, err)
			if n.avvii != 1 { // la sola riaccensione per la pagina di blocco (slice 278)
				t.Errorf("avvii %d", n.avvii)
			}
		})
		for _, scritto := range []bool{false, true} {
			// Non scritto, oppure scritto ma non durevole: la versione di prima resta al lavoro, il motivo torna a chi lo mette nel
			// registro, e all'accensione dopo si finisce.
			t.Run(fmt.Sprintf("%s/ritornato non registrato, si legge lo stesso=%v", q.nome, scritto), func(t *testing.T) {
				n := rimesso(t, q)
				if !scritto {
					n.registraKo[aggiorna.EsitoRitornato] = errFinto
				} else {
					vera := n.a.registra
					n.a.registra = func(f string, s aggiorna.Scambio) error {
						err := vera(f, s)
						if s.Esito == aggiorna.EsitoRitornato {
							err = errors.Join(err, errFinto)
						}
						return err
					}
				}
				e, err := n.riprendi()
				if !errors.Is(err, errFinto) || e != aggiorna.EsitoRitornoInCorso || !n.acceso || n.fermate != 1 {
					t.Errorf("%q %v, acceso %v, fermate %d", e, err, n.acceso, n.fermate)
				}
				var registro strings.Builder
				if uscita(e, err, &registro) != 1 || !strings.Contains(registro.String(), "esito non registrato: "+errFinto.Error()) {
					t.Errorf("registro: %s", registro.String())
				}
				delete(n.registraKo, aggiorna.EsitoRitornato)
				if n.riaccendiIlPC(2) == scritto {
					t.Errorf("stato all'accensione dopo: %+v", n.ultimo(t))
				}
				if !scritto {
					if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
						t.Fatalf("all'accensione dopo: %q %v", e, err)
					}
				}
				n.finito(q)
			})
		}
		t.Run(q.nome+"/ultima fermata con errore", func(t *testing.T) {
			n := rimesso(t, q)
			n.fermaKo = func(volta int) error { return map[int]error{2: errFinto}[volta] }
			if e, err := n.riprendi(); !errors.Is(err, errFinto) || e != aggiorna.EsitoRitornato || !n.acceso || n.avvii != 2 {
				t.Errorf("%q %v, acceso %v, avvii %d", e, err, n.acceso, n.avvii)
			}
		})
		t.Run(q.nome+"/lucchetti che non si lasciano", func(t *testing.T) {
			n := rimesso(t, q)
			n.lucchettiKo = true
			if e, err := n.riprendi(); err == nil || !strings.Contains(err.Error(), "lucchetti") || e != aggiorna.EsitoRitornato || !n.acceso || n.fermate != 1 {
				t.Errorf("%q %v, acceso %v, fermate %d", e, err, n.acceso, n.fermate)
			}
		})
	}
}

// È morto solo l'aiutante e la versione di prima sta già lavorando: niente toccato, nemmeno il segno, anche se il suo binario non si
// riesce a confrontare. Un serve ancora vivo che non risponde, o un altro programma sulla porta con il servizio spento, invece non
// bastano: la ripresa si fa.
func TestRitornoConLaVersioneDiPrimaAlLavoro(t *testing.T) {
	for _, q := range quadriRitorno() {
		if !q.suPrima {
			continue
		}
		for _, binario := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/risponde, binario riconosciuto=%v", q.nome, binario), func(t *testing.T) {
				n := rimesso(t, q)
				n.acceso, n.altroB = true, !binario
				prima := n.foto()
				e, err := n.riprendi()
				if err == nil || e != "" || !strings.Contains(err.Error(), "è attivo e risponde") || n.fermate+n.avvii != 0 || !n.acceso {
					t.Errorf("%q %v, fermate %d, avvii %d", e, err, n.fermate, n.avvii)
				}
				n.comePrima(prima)
				if _, err := os.Lstat(filepath.Join(n.a.cartellaStato, NomeRipresa)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("segno del tentativo: %v", err)
				}
			})
		}
		t.Run(q.nome+"/attivo ma non risponde", func(t *testing.T) {
			n := rimesso(t, q)
			n.acceso, n.sordo = true, true
			if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
				t.Fatalf("%q %v", e, err)
			}
			n.finito(q)
		})
		t.Run(q.nome+"/risponde un altro, servizio spento", func(t *testing.T) {
			n := rimesso(t, q)
			n.altroSullaPorta = true
			n.dopoLaFermata = func() { n.altroSullaPorta = false }
			if e, err := n.riprendi(); err != nil || e != aggiorna.EsitoRitornato {
				t.Fatalf("%q %v", e, err)
			}
			n.finito(q)
		})
	}
}

// rientroSpento è un torna-indietro vero con la versione di prima che si ferma prima di aprire il database (niente WAL, niente
// accanto), poi il rientro. rotta è la rinomina del rientro che non riesce (0: nessuna), spegniA l'evento a cui manca la corrente.
// Dà gli eventi visti; niente è l'evento 0.
func rientroSpento(t *testing.T, rotta, spegniA int) (p *prova, eventi []string, spento bool) {
	t.Helper()
	r := nuovaProvaRientro(t)
	p = r.prova
	a := p.a
	a.servizio = servizioFinto{p}
	a.tempoAvvio = 1 // un giro solo
	p.interrompi(t, giornale.OperazioneTornaIndietro, "1.3.0", "1.0.0", p.id, 2)
	attivo := true
	evento := func(nome string) {
		if !attivo {
			return
		}
		if eventi = append(eventi, nome); len(eventi) == spegniA {
			attivo = false
			panic(blackout{})
		}
	}
	registra, scambia, rinomina, fsync, chown, mossi := a.registra, a.scambia, a.rinominaIn, a.fsyncCartella, a.chown, 0
	a.registra = func(f string, s aggiorna.Scambio) error {
		evento("prima di " + s.Esito)
		err := registra(f, s)
		evento(s.Esito + " scritto")
		return err
	}
	a.scambia = func(d, v string) error {
		evento("prima di current " + v)
		err := scambia(d, v)
		evento("current " + v)
		return err
	}
	a.rinominaIn = func(da int, x string, per int, y string) error {
		if r.nelRientro && attivo {
			if mossi++; mossi == rotta {
				return errFinto
			}
		}
		err := rinomina(da, x, per, y)
		evento("rinomina di " + x)
		return err
	}
	a.fsyncCartella = func(fd int) error { err := fsync(fd); evento("fsync di una cartella"); return err }
	a.chown = func(fd int, u Utente) error { evento("cartella creata"); return chown(fd, u) }
	a.servizio = servizioConEventi{a.servizio, evento}
	defer func() {
		if x := recover(); x != nil {
			if _, spento = x.(blackout); !spento {
				panic(x)
			}
		}
	}()
	_, _ = a.esegui(context.Background())
	attivo = false
	return p, eventi, false
}

type servizioConEventi struct {
	Servizio
	evento func(string)
}

func (s servizioConEventi) Ferma(ctx context.Context) error {
	err := s.Servizio.Ferma(ctx)
	s.evento("servizio fermato")
	return err
}

func (s servizioConEventi) Avvia(ctx context.Context) error {
	err := s.Servizio.Avvia(ctx)
	s.evento("servizio avviato")
	return err
}

// Torna-indietro con la versione di prima mai partita, e rientro appena annunciato: sul disco sono la stessa cosa, e tutti e due
// restano fermi con lo stesso motivo.
func TestRitornoORientro(t *testing.T) {
	_, eventi, _ := rientroSpento(t, 0, 0)
	annunci := 0
	var foto2 []fotoNegozio
	var stati []aggiorna.Scambio
	var motivi []string
	for i, e := range eventi {
		if e == "dati-in-movimento scritto" {
			annunci++
		}
		if e != "current 1.0.0" && (e != "dati-in-movimento scritto" || annunci != 2) {
			continue
		}
		p, _, _ := rientroSpento(t, 0, i+1)
		n := nuovoNegozio(t, p, true)
		n.a.accensione = func() (string, error) { return "accensione-2", nil }
		prima := n.foto()
		foto2, stati = append(foto2, prima), append(stati, n.ultimo(t))
		esito, err := n.chiedi(t, ripresaDi(p.id))
		if err == nil || esito != "" || n.fermate+n.avvii != 0 {
			t.Fatalf("%s: %q %v", e, esito, err)
		}
		n.comePrima(prima)
		motivi = append(motivi, err.Error())
	}
	if len(foto2) != 2 {
		t.Fatalf("trovati %d momenti: %v", len(foto2), eventi)
	}
	for i := range stati {
		stati[i].Messaggio = ""
		if _, err := os.Lstat(filepath.Join(stati[i].DatiNuovi, CartellaPrimaProvata)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("prima-provata: %v", err)
		}
		stati[i].DatiNuovi = filepath.Base(stati[i].DatiNuovi)
	}
	if !uguali(foto2[0].dati, foto2[1].dati) || !uguali(foto2[0].radice, foto2[1].radice) || stati[0] != stati[1] {
		t.Errorf("non sono lo stesso disco: %+v %+v", stati[0], stati[1])
	}
	if motivi[0] != motivi[1] || !strings.Contains(motivi[0], "può essere un rientro") {
		t.Errorf("motivi:\n%s\n%s", motivi[0], motivi[1])
	}
}

// Ogni altro momento del rientro, anche con una rinomina che non riesce e quelle fatte che si disfano: da quando è annunciato nessuno
// somiglia a un ritorno da finire. Prima dell'annuncio è ancora un ritorno in corso, e si finisce.
func TestRientroMomentoPerMomento(t *testing.T) {
	for rotta := range 6 { // il rientro qui ha cinque rinomine
		annunciati, provati := 0, 0
		for k := 1; ; k++ {
			p, eventi, spento := rientroSpento(t, rotta, k)
			if !spento {
				break
			}
			i := slices.Index(eventi, "ritorno-in-corso scritto")
			if i < 0 { // la parte del ritorno: TestRitornoRipresoDaiGiriVeri
				continue
			}
			provati++
			annunciato := slices.Contains(eventi[i:], "dati-in-movimento scritto")
			n := nuovoNegozio(t, p, true)
			n.a.accensione = func() (string, error) { return "accensione-2", nil }
			u, c, prima := n.ultimo(t), n.corrente(t), n.foto()
			_, errP := os.Lstat(filepath.Join(u.DatiNuovi, CartellaPrimaProvata))
			esito, err := n.chiedi(t, ripresaDi(p.id))
			come := "ferma"
			switch {
			case !annunciato:
				come = "finisce il ritorno"
				if err != nil || esito != aggiorna.EsitoRitornato {
					t.Errorf("rinomina rotta %d, %v: %q %v", rotta, eventi[i:], esito, err)
				}
			case u.Esito == aggiorna.EsitoRientrato:
				come = "già finito, si riavvia"
				if err != nil || esito != "" || n.fermate != 0 || n.avvii != 1 || !n.acceso || !n.chiuso || c != "1.3.0" {
					t.Errorf("rinomina rotta %d, %v: %q %v", rotta, eventi[i:], esito, err)
				}
			default:
				annunciati++
				if err == nil || esito != "" || n.fermate+n.avvii != 0 {
					t.Errorf("rinomina rotta %d, %v: %q %v", rotta, eventi[i:], esito, err)
				}
				n.comePrima(prima)
			}
			t.Logf("rotta %d | %s | %s | current %s | prima-provata %v | %s", rotta, eventi[k-1], u.Esito, c, errP == nil, come)
		}
		if annunciati < 5 || provati == annunciati {
			t.Errorf("rinomina rotta %d: %d momenti, %d dopo l'annuncio", rotta, provati, annunciati)
		}
	}
}

// La ripresa della 269 può trovare il servizio acceso e sano: è morto solo il comando. Non lo ferma.
func TestRipresaIntattaNonFerma(t *testing.T) {
	p := interrotta(t, false)
	n := nuovoNegozio(t, p, false)
	n.acceso = true
	e, err := n.chiedi(t, Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente})
	if err != nil || e != aggiorna.EsitoFallitoPrima || n.fermate != 0 || !n.acceso {
		t.Errorf("%q %v, fermate %d", e, err, n.fermate)
	}
}
