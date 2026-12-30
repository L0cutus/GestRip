//go:build linux

package scambio

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// La ripresa con la versione nuova in prova (slice 280): 1.0.0 è la versione di prima, 1.3.0 la nuova, già corrente.

// scritti dà a database e -wal la stessa ora di ultima scrittura.
func scritti(t *testing.T, a *ambiente, quando time.Time) {
	t.Helper()
	for _, s := range []string{"", "-wal"} {
		if err := os.Chtimes(filepath.Join(a.cartellaDati, NomeDatabase+s), time.Time{}, quando); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
}

func (n *negozio) dati(x string) string {
	return filepath.Join(n.a.cartellaDati, filepath.FromSlash(x))
}

func (n *negozio) segno() segnoProva {
	n.t.Helper()
	var s segnoProva
	b, err := os.ReadFile(filepath.Join(n.a.cartellaStato, NomeProva))
	if err := errors.Join(err, jsonv2.Unmarshal(b, &s)); err != nil {
		n.t.Fatal(err)
	}
	return s
}

func (n *negozio) scriviSegnoProva(s segnoProva) {
	n.t.Helper()
	if err := n.a.scriviSegno(NomeProva, s); err != nil {
		n.t.Fatal(err)
	}
}

// inizioProva: la prova è cominciata un'ora prima della ripresa, nell'accensione di prima.
func inizioProva(a *ambiente) time.Time { return a.adesso().Add(-time.Hour) }

// inProva prepara il quadro; inMovimento: con «dati-in-movimento» già scritto e niente spostato.
func inProva(t *testing.T, inMovimento bool) *negozio {
	t.Helper()
	p := nuovaProva(t)
	scriviFile(t, binarioDi(p.a.radice, "1.3.0"), "programma finto della versione nuova")
	if err := aggiorna.Scambia(p.a.radice, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	scriviFile(t, filepath.Join(p.a.cartellaDati, CartellaCopie, idInterrotta, NomeDatabase), contenutoDiPrima)
	p.interrompi(t, giornale.OperazioneAggiornamento, "1.0.0", "1.3.0", idInterrotta, 2)
	if err := p.a.scriviSegno(NomeProva, segnoProva{Id: idInterrotta, Da: "1.0.0", A: "1.3.0", Accensione: "accensione-0", Quando: inizioProva(p.a),
		RitornoPermesso: true, Copia: copiaDi(t, p)}); err != nil {
		t.Fatal(err)
	}
	scritti(t, p.a, inizioProva(p.a).Add(10*time.Minute))
	if inMovimento {
		sc := movimentoDi(p)
		if err := aggiorna.RegistraScambio(p.a.fileStato, sc); err != nil {
			t.Fatal(err)
		}
	}
	n := nuovoNegozio(t, p, false)
	n.nuovaPuò = true
	rinomina := n.a.rinominaIn
	n.a.rinominaIn = func(d int, da string, e int, a string) error {
		n.evento("prima di rinomina " + da)
		err := rinomina(d, da, e, a)
		n.evento("rinomina " + da)
		return err
	}
	return n
}

// trovato: l'esito di transizione dell'aggiornamento già nello stato quando è mancata la corrente (slice 283); "" niente.
func (n *negozio) trovato(esito string) {
	n.t.Helper()
	if esito == "" {
		return
	}
	if err := aggiorna.RegistraScambio(n.a.fileStato, aggiorna.Scambio{Esito: esito, Id: idInterrotta, Da: "1.0.0", A: "1.3.0", Messaggio: "x",
		Quando: inizioProva(n.a)}); err != nil {
		n.t.Fatal(err)
	}
}

// copiaDi è la copia di prima come la scrive nel segno il giro normale.
func copiaDi(t *testing.T, p *prova) segnoCopia {
	t.Helper()
	fi, err := os.Stat(filepath.Join(p.a.cartellaDati, CartellaCopie, idInterrotta, NomeDatabase))
	if err != nil {
		t.Fatal(err)
	}
	return segnoCopia{Inode: fi.Sys().(*syscall.Stat_t).Ino, Byte: fi.Size(), Scritta: fi.ModTime().UTC()}
}

func segnaAperta(n *negozio, id string) {
	n.t.Helper()
	if err := SegnaAperta(n.a.cartellaDati, id); err != nil {
		n.t.Fatal(err)
	}
}

func movimentoDi(p *prova) aggiorna.Scambio {
	return aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: idInterrotta, Da: "1.0.0", A: "1.3.0", Messaggio: "x",
		Quando: inizioProva(p.a).Add(11 * time.Minute), DatiNuovi: filepath.Join(p.a.cartellaDati, PrefissoDopo+idInterrotta+"-20261219T014100Z")}
}

// provaFinita: la nuova al lavoro, i dati dove erano, il giornale chiuso.
func (n *negozio) provaFinita() {
	n.t.Helper()
	s, _, err := aggiorna.LeggiStato(n.a.fileStato)
	if u := s.UltimoScambio; err != nil || u.Esito != aggiorna.EsitoRiuscito || u.Id != idInterrotta || u.Da != "1.0.0" || u.A != "1.3.0" ||
		u.DatiNuovi != "" || !strings.HasPrefix(u.Messaggio, aggiorna.InizioProvaRipresa) || s.Massimo != "1.3.0" {
		n.t.Errorf("stato %+v %v", s, err)
	}
	if !n.acceso || !n.chiuso || n.corrente(n.t) != "1.3.0" {
		n.t.Errorf("acceso %v, chiuso %v, current %s: %v", n.acceso, n.chiuso, n.corrente(n.t), n.eventi)
	}
	n.contenuti(map[string]string{NomeDatabase: contenutoNuovo, NomeDatabase + "-wal": walNuovo, CartellaCopie + "/" + idInterrotta + "/" + NomeDatabase: contenutoDiPrima})
}

// tornata: la versione di prima al lavoro sulla sua copia, i dati della nuova da parte, tutti.
func (n *negozio) tornata(inizio string) {
	n.t.Helper()
	u := n.ultimo(n.t)
	if u.Esito != aggiorna.EsitoRitornato || u.Id != idInterrotta || u.Da != "1.0.0" || u.A != "1.3.0" || !strings.HasPrefix(u.Messaggio, inizio) {
		n.t.Errorf("stato %+v", u)
	}
	if !n.acceso || !n.chiuso || n.corrente(n.t) != "1.0.0" {
		n.t.Errorf("acceso %v, chiuso %v, current %s: %v", n.acceso, n.chiuso, n.corrente(n.t), n.eventi)
	}
	dopo := filepath.Base(u.DatiNuovi)
	n.contenuti(map[string]string{NomeDatabase: contenutoDiPrima, dopo: contenutoNuovo, dopo + "-wal": walNuovo})
}

func (n *negozio) contenuti(m map[string]string) {
	n.t.Helper()
	for f, c := range m {
		if b, err := os.ReadFile(n.dati(f)); err != nil || string(b) != c {
			n.t.Errorf("%s: %q %v", f, b, err)
		}
	}
}

func ultimoAvvio(eventi []string) int {
	for i, e := range slices.Backward(eventi) {
		if e == "avvia" {
			return i
		}
	}
	return -1
}

// restaFerma: «fallito» con la nuova corrente, nessun dato toccato; dopo, il servizio riacceso per la pagina di blocco.
func (n *negozio) restaFerma(e string, err error, perché string) {
	n.t.Helper()
	u := n.ultimo(n.t)
	if err == nil || e != aggiorna.EsitoFallito || u.Esito != e || u.Id != idInterrotta || u.DatiNuovi != "" || !strings.Contains(u.Messaggio, perché) {
		n.t.Errorf("%q %v %+v", e, err, u)
	}
	if n.acceso || n.corrente(n.t) != "1.3.0" || slices.Index(n.eventi, aggiorna.EsitoFallito) > ultimoAvvio(n.eventi) {
		n.t.Errorf("acceso %v, avvii %d, current %s", n.acceso, n.avvii, n.corrente(n.t))
	}
	n.contenuti(map[string]string{NomeDatabase: contenutoNuovo, NomeDatabase + "-wal": walNuovo, CartellaCopie + "/" + idInterrotta + "/" + NomeDatabase: contenutoDiPrima})
}

func TestProvaRipresa(t *testing.T) {
	t.Run("risponde", func(t *testing.T) {
		n := inProva(t, false)
		if e, err := n.riprendi(); e != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("%q %v", e, err)
		}
		n.provaFinita()
		voluti := []string{"fsync stato", "ferma", "fsync opt", "prima di cambio-in-corso", "cambio-in-corso", "fsync stato", "prima di prova-in-corso", "prova-in-corso", "avvia", "salute", "prima di riuscito", "riuscito", "ferma", "avvia"}
		if n.eventi = n.eventi[1:]; !slices.Equal(n.eventi, voluti) {
			t.Errorf("passi %v\nvoluti %v", n.eventi, voluti)
		}
		if s := n.segno(); s.Id != idInterrotta || s.Accensione != "accensione-1" || !s.Quando.Equal(n.a.adesso()) || s.Riprese != 1 || !s.RitornoPermesso {
			t.Errorf("segno %+v", s)
		}
	})
	t.Run("non risponde", func(t *testing.T) {
		n := inProva(t, false)
		n.nuovaSorda = true
		if e, err := n.riprendi(); e != aggiorna.EsitoRitornato || err == nil {
			t.Fatalf("%q %v", e, err)
		}
		n.tornata(aggiorna.InizioAggiornamentoTornato)
	})
	t.Run("ritorno già deciso", func(t *testing.T) {
		n := inProva(t, true)
		if e, err := n.riprendi(); e != aggiorna.EsitoRitornato || err == nil {
			t.Fatalf("%q %v", e, err)
		}
		n.tornata(aggiorna.InizioRitornoRipreso)
		// La nuova non si riavvia: il primo avvio viene dopo «ritorno-in-corso».
		if i, j := slices.Index(n.eventi, "avvia"), slices.Index(n.eventi, aggiorna.EsitoRitornoInCorso); i < j || j < 0 {
			t.Errorf("%v", n.eventi)
		}
		if s := n.segno(); s.Riprese != 0 {
			t.Errorf("segno %+v", s)
		}
	})
	t.Run("massimo e stato non scritti", func(t *testing.T) {
		n := inProva(t, false)
		n.errori["massimo"] = errFinto
		if e, err := n.riprendi(); e != aggiorna.EsitoRiuscito || !errors.Is(err, errFinto) || !strings.Contains(n.ultimo(t).Messaggio, "massimo non aggiornato") {
			t.Errorf("%q %v", e, err)
		}
		n = inProva(t, false)
		n.registraKo[aggiorna.EsitoRiuscito] = errFinto
		if e, err := n.riprendi(); e != "" || !errors.Is(err, errFinto) || !n.acceso || n.fermate != 1 {
			t.Errorf("%q %v, acceso %v, fermate %d", e, err, n.acceso, n.fermate)
		}
	})
}

// Il permesso di tornare indietro: ogni condizione tolta da sola lo nega, e la nuova che non risponde lascia tutto fermo.
func TestProvaPermessoDiTornare(t *testing.T) {
	cambia := func(f func(n *negozio, s *segnoProva)) func(*negozio) {
		return func(n *negozio) { s := n.segno(); f(n, &s); n.scriviSegnoProva(s) }
	}
	scritto := func(file string, dopo time.Duration) func(*negozio) {
		return func(n *negozio) {
			if err := os.Chtimes(n.dati(file), time.Time{}, inizioProva(n.a).Add(dopo)); err != nil {
				n.t.Fatal(err)
			}
		}
	}
	segno := filepath.FromSlash("prova.json")
	for nome, c := range map[string]struct {
		guasta func(*negozio)
		perché string
	}{
		"segno assente":                {func(n *negozio) { _ = os.Remove(filepath.Join(n.a.cartellaStato, segno)) }, "non c'è il segno"},
		"segno rotto":                  {func(n *negozio) { scriviFile(n.t, filepath.Join(n.a.cartellaStato, segno), "{") }, "non si legge"},
		"segno di un'altra operazione": {cambia(func(_ *negozio, s *segnoProva) { s.Id = idDaDisfare }), "non c'è il segno"},
		"riprese negative":             {cambia(func(_ *negozio, s *segnoProva) { s.Riprese = -1 }), "incompleto"},
		"già vietato":                  {cambia(func(_ *negozio, s *segnoProva) { s.RitornoPermesso = false }), "già vietato"},
		"accensione mancante":          {cambia(func(_ *negozio, s *segnoProva) { s.Accensione = "" }), "incompleto"},
		"ora mancante":                 {cambia(func(_ *negozio, s *segnoProva) { s.Quando = time.Time{} }), "incompleto"},
		"si era aperta":                {func(n *negozio) { segnaAperta(n, idInterrotta) }, "già aperta"},
		"apertura rotta":               {func(n *negozio) { scriviFile(n.t, n.dati(NomeAperta), "{") }, "non si sa se"},
		"apertura senza id":            {func(n *negozio) { scriviFile(n.t, n.dati(NomeAperta), "{}") }, "non si sa se"},
		"apertura con un collegamento": {func(n *negozio) {
			if err := os.Symlink("altrove", n.dati(NomeAperta)); err != nil {
				n.t.Fatal(err)
			}
		}, "non si sa se"},
		"copia scambiata": {func(n *negozio) {
			c := n.dati(CartellaCopie + "/" + idInterrotta + "/" + NomeDatabase)
			if err := errors.Join(os.Rename(c, c+".x"), os.WriteFile(c, []byte(contenutoDiPrima), 0o600), os.Remove(c+".x")); err != nil {
				n.t.Fatal(err)
			}
		}, "non è più quella"},
		"copia più lunga":           {cambia(func(_ *negozio, s *segnoProva) { s.Copia.Byte-- }), "non è più quella"},
		"copia riscritta":           {cambia(func(_ *negozio, s *segnoProva) { s.Copia.Scritta = s.Copia.Scritta.Add(-1) }), "non è più quella"},
		"stessa accensione":         {cambia(func(_ *negozio, s *segnoProva) { s.Accensione = "accensione-1" }), "mai spento"},
		"nel futuro":                {cambia(func(n *negozio, s *segnoProva) { s.Quando = n.a.adesso().Add(time.Second) }), "nel futuro"},
		"database scritto dopo":     {scritto(NomeDatabase, margineProva+time.Second), "si è lavorato"},
		"wal scritto dopo":          {scritto(NomeDatabase+"-wal", margineProva+time.Second), "si è lavorato"},
		"versione di prima assente": {func(n *negozio) { _ = os.RemoveAll(filepath.Join(n.a.radice, "releases", "1.0.0")) }, "1.0.0 non è installata"},
		"senza il suo programma":    {func(n *negozio) { _ = os.Remove(binarioDi(n.a.radice, "1.0.0")) }, "manca il programma"},
	} {
		t.Run(nome, func(t *testing.T) {
			n := inProva(t, false)
			c.guasta(n)
			n.nuovaSorda = true
			e, err := n.riprendi()
			n.restaFerma(e, err, c.perché)
			if n.segno().RitornoPermesso {
				t.Error("il divieto non è rimasto nel segno")
			}
			// Alla riaccensione l'esito c'è già: non si riprova.
			n.a.accensione = func() (string, error) { return "accensione-2", nil }
			prima := n.foto()
			if e, err := n.riprendi(); err == nil || e != "" {
				t.Errorf("riprovato: %q %v", e, err)
			}
			n.comePrima(prima)

			// La stessa cosa con la nuova che risponde: finire si può sempre.
			n = inProva(t, false)
			c.guasta(n)
			if e, err := n.riprendi(); e != aggiorna.EsitoRiuscito || err != nil {
				t.Fatalf("%q %v", e, err)
			}
			n.provaFinita()
		})
	}
	for _, campo := range []string{"id", "da", "a", "accensione", "quando", "riprese", "ritorno_permesso", "copia"} {
		for _, nullo := range []bool{false, true} {
			n := inProva(t, false)
			var m map[string]any
			file := filepath.Join(n.a.cartellaStato, segno)
			b, err := os.ReadFile(file)
			if err := errors.Join(err, jsonv2.Unmarshal(b, &m)); err != nil {
				t.Fatal(err)
			}
			if delete(m, campo); nullo {
				m[campo] = nil
			}
			b, err = jsonv2.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			scriviFile(t, file, string(b))
			n.nuovaSorda = true
			e, err := n.riprendi()
			n.restaFerma(e, err, "incompleto: manca "+campo)
		}
	}
	// Aperta la versione nuova di un aggiornamento di prima: non conta.
	n := inProva(t, false)
	segnaAperta(n, idDaDisfare)
	n.nuovaSorda = true
	if e, _ := n.riprendi(); e != aggiorna.EsitoRitornato {
		t.Errorf("aperta un'altra: %q", e)
	}
	// Se si apre solo durante la ripresa, con l'aiutante vivo, il ritorno è quello di sempre.
	n = inProva(t, false)
	n.nuovaSorda, n.nuovaApre = true, true
	if e, _ := n.riprendi(); e != aggiorna.EsitoRitornato {
		t.Errorf("aperta nella ripresa: %q", e)
	}
	// La copia cambia, stesso file e stessa lunghezza, mentre si aspetta la nuova.
	n = inProva(t, false)
	n.nuovaSorda = true
	n.a.salute = saluteFunzione(func() error {
		if n.acceso {
			c := n.dati(CartellaCopie + "/" + idInterrotta + "/" + NomeDatabase)
			if err := os.Chtimes(c, time.Time{}, n.a.adesso().Add(time.Hour)); err != nil {
				t.Error(err)
			}
		}
		return errFinto
	})
	e, err := n.riprendi()
	n.restaFerma(e, err, "")
	for _, f := range []string{NomeDatabase, NomeDatabase + "-wal"} {
		n := inProva(t, false)
		scritto(f, margineProva)(n)
		n.nuovaSorda = true
		if e, _ := n.riprendi(); e != aggiorna.EsitoRitornato {
			t.Errorf("%s scritto al limite: %q", f, e)
		}
	}
	if margineProva != 20*time.Minute || ripreseMassime != 3 {
		t.Error("D-280: 20 minuti e tre riprese")
	}
}

// Muoiono comando e aiutante, il PC resta acceso con la nuova al lavoro tutta la notte, poi manca la corrente e la nuova non
// riparte. Si era aperta: si resta fermi, che il backup delle 2:30 abbia scritto nel database o no. Se risponde si finisce.
func TestProvaNotteIntera(t *testing.T) {
	for _, backup := range []bool{false, true} {
		for _, sorda := range []bool{false, true} {
			n := inProva(t, false)
			s := n.segno()
			s.Quando = n.a.adesso().Add(-12 * time.Hour)
			n.scriviSegnoProva(s)
			segnaAperta(n, idInterrotta)
			scritti(t, n.a, s.Quando.Add(5*time.Minute))
			if backup {
				if err := os.Chtimes(n.dati(NomeDatabase+"-wal"), time.Time{}, s.Quando.Add(6*time.Hour)); err != nil {
					t.Fatal(err)
				}
			}
			n.nuovaSorda = sorda
			e, err := n.riprendi()
			if sorda {
				n.restaFerma(e, err, "già aperta")
			} else {
				n.provaFinita()
			}
		}
	}
}

// Quattro blackout di fila mentre si aspetta la nuova: tre volte si riavvia, la quarta si torna indietro, o si resta fermi. Gli esiti
// della 283 trovati nello stato non cambiano né il conto dei tentativi né il permesso di tornare.
func TestProvaBlackoutRipetuti(t *testing.T) {
	for giro := range 6 {
		vietato, primaDi := giro%2 == 1, []string{"", aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso}[giro/2] // vietato: la nuova al primo riavvio si apre
		n := inProva(t, false)
		n.trovato(primaDi)
		n.nuovaApre = vietato
		for i := 1; i <= 3; i++ {
			n.a.accensione = func() (string, error) { return "accensione-" + string(rune('0'+i)), nil }
			n.acceso, n.fermate, n.avvii = false, 0, 0
			passo := 11 // il primo evento è la richiesta tolta
			if vietato {
				passo++ // il segno che si apre
			}
			if !n.interrompiA(passo) || n.eventi[passo-1] != "salute" {
				t.Fatalf("blackout %d: %v", i, n.eventi)
			}
			if s := n.segno(); s.Riprese != i || s.RitornoPermesso != (!vietato || i == 1) || n.avvii != 1 || n.ultimo(t).Esito != aggiorna.EsitoProvaInCorso {
				t.Fatalf("blackout %d: %+v, avvii %d", i, s, n.avvii)
			}
		}
		n.riaccendiIlPC(4)
		// Chi arriva da fuori con i lucchetti già presi, prima della decisione: la nuova non parte, nemmeno con il «prova-in-corso» di prima.
		guardato, dati := false, foto(t, n.a.cartellaDati)
		n.sottoLucchetti = func() {
			guardato = true
			if n.parte("1.3.0") || n.parte("1.0.0") || !uguali(dati, foto(t, n.a.cartellaDati)) {
				t.Errorf("giro %d: sotto i lucchetti parte da fuori, o dati cambiati: %+v", giro, n.ultimo(t))
			}
		}
		e, err := n.riprendi()
		if !guardato {
			t.Error("lucchetti mai visti presi")
		}
		// La quarta volta la nuova non si riavvia: il primo avvio viene dopo l'esito.
		if i, j := slices.Index(n.eventi, "avvia"), slices.IndexFunc(n.eventi, func(x string) bool {
			return x == aggiorna.EsitoRitornoInCorso || x == aggiorna.EsitoFallito
		}); j < 0 || i < j {
			t.Errorf("vietato %v: %v", vietato, n.eventi)
		}
		if slices.Contains(n.eventi, aggiorna.EsitoProvaInCorso) { // darebbe alla nuova il permesso di partire da fuori
			t.Errorf("vietato %v: «prova-in-corso» scritto a tentativi finiti: %v", vietato, n.eventi)
		}
		if vietato {
			n.restaFerma(e, err, "troppe volte")
			continue
		}
		if e != aggiorna.EsitoRitornato || err == nil {
			t.Fatalf("%q %v", e, err)
		}
		n.tornata(aggiorna.InizioAggiornamentoTornato)
	}
}

// Senza un segno buono (aggiornamento fatto da una versione che non lo scriveva) la ripresa ne scrive uno suo: dopo un secondo blackout
// deve valere, e la nuova che risponde finisce l'aggiornamento.
func TestProvaSenzaSegnoDueBlackout(t *testing.T) {
	for _, contenuto := range []string{"", "{"} {
		n := inProva(t, false)
		file := filepath.Join(n.a.cartellaStato, NomeProva)
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if contenuto != "" {
			scriviFile(t, file, contenuto)
		}
		if !n.interrompiA(11) || n.avvii != 1 {
			t.Fatalf("%v", n.eventi)
		}
		n.riaccendiIlPC(2)
		if e, err := n.riprendi(); e != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("%q %v", e, err)
		}
		n.provaFinita()
		if s := n.segno(); s.RitornoPermesso || s.Riprese != 2 {
			t.Errorf("segno %+v", s)
		}
	}
}

// La corrente manca a ogni passo della ripresa: alla riaccensione si finisce, tranne con le rinomine a metà.
func TestProvaRipresaBlackoutOvunque(t *testing.T) {
	for _, c := range []struct {
		nome                       string
		inMovimento, sorda, aperta bool
		minimo, fermiAttesi        int
	}{{"risponde", false, false, false, 10, 0}, {"risponde e si apre", false, false, true, 10, 0}, {"non risponde", false, true, false, 20, 4},
		{"si apre e non risponde", false, true, true, 20, 4}, {"ritorno già deciso", true, false, false, 18, 4}} {
		t.Run(c.nome, func(t *testing.T) {
			fermi := 0
			for k := 1; ; k++ {
				n := inProva(t, c.inMovimento)
				n.nuovaSorda, n.nuovaApre = c.sorda, c.aperta
				if !n.interrompiA(k) {
					if k <= c.minimo || fermi != c.fermiAttesi {
						t.Errorf("%d passi, %d fermi", k-1, fermi)
					}
					break
				}
				passo := n.eventi[k-1]
				_, errDB := os.Lstat(n.dati(NomeDatabase))
				_, errCopia := os.Lstat(n.dati(CartellaCopie + "/" + idInterrotta + "/" + NomeDatabase))
				gruppo, _ := filepath.Glob(n.dati(PrefissoDopo + idInterrotta + "*"))
				aMetà := len(gruppo) > 0 && errCopia == nil
				n.a.accensione = func() (string, error) { return "accensione-2", nil }
				n.eventi, n.spegniA, n.acceso, n.fermate, n.avvii = nil, 0, false, 0, 0
				prima := n.foto()
				_, errAperta := os.Lstat(n.dati(NomeAperta))
				apertaPrima, decisoPrima := errAperta == nil, n.ultimo(t).Id == idInterrotta && n.ultimo(t).Esito != aggiorna.EsitoProvaInCorso && n.ultimo(t).Esito != aggiorna.EsitoCambioInCorso
				if u := n.ultimo(t); u.Id == idInterrotta && (u.Esito == aggiorna.EsitoRiuscito || u.Esito == aggiorna.EsitoRitornato) {
					if err := n.a.servizio.Avvia(t.Context()); err != nil {
						t.Fatal(err)
					}
				} else if e, err := n.riprendi(); aMetà {
					fermi++
					if err == nil || e != "" || errDB == nil && len(gruppo) == 0 {
						t.Errorf("passo %d (%s): doveva restare fermo: %q %v", k, passo, e, err)
					}
					n.comePrima(prima)
					continue
				}
				switch { // l'esito giusto si sa prima
				case c.inMovimento:
					n.tornata(aggiorna.InizioRitornoRipreso)
				case !c.sorda:
					n.provaFinita()
				case apertaPrima && n.ultimo(t).Esito == aggiorna.EsitoFallito && !decisoPrima:
					n.restaFerma(aggiorna.EsitoFallito, errFinto, "")
				default:
					if apertaPrima && !decisoPrima {
						t.Errorf("passo %d (%s): si era aperta, non si torna", k, passo)
					}
					n.tornata("") // se il ritorno era già cominciato la frase è l'altra
				}
				if t.Failed() {
					t.Fatalf("spento al passo %d (%s)", k, passo)
				}
			}
		})
	}
}

// Il «riuscito» che fa dire «i dati ci sono tutti» (C-142): solo con il database al suo posto, niente messo da parte e la nuova che risponde.
func TestProvaRiuscitaSoloConIDati(t *testing.T) {
	for nome, c := range map[string]struct {
		guasta func(n *negozio)
		esce   bool
	}{
		"tutto a posto": {func(*negozio) {}, true},
		"database assente": {func(n *negozio) {
			if err := os.Remove(n.dati(NomeDatabase)); err != nil {
				n.t.Fatal(err)
			}
		}, false},
		"database messo da parte": {func(n *negozio) { scriviFile(n.t, n.dati(PrefissoDopo+idInterrotta+"-20261219T014100Z"), "x") }, false},
		"cartella messa da parte": {func(n *negozio) {
			scriviFile(n.t, n.dati(CartellaMessiDaParte+"/20261219-014100-"+idInterrotta+"/x"), "x")
		}, false},
		"la nuova non risponde": {func(n *negozio) { n.nuovaSorda = true }, false},
	} {
		n := inProva(t, false)
		c.guasta(n)
		e, err := n.riprendi()
		if u := n.ultimo(t); (e == aggiorna.EsitoRiuscito) != c.esce || (u.Esito == aggiorna.EsitoRiuscito) != c.esce {
			t.Errorf("%s: %q %v, stato %+v", nome, e, err, u)
		}
	}
}

// Ogni condizione del quadro tolta da sola: niente toccato, byte per byte.
func TestProvaNonRipresa(t *testing.T) {
	togli := func(f func(n *negozio) string) func(*negozio) {
		return func(n *negozio) {
			p := f(n)
			if _, err := os.Lstat(p); err != nil {
				n.t.Fatal(err)
			}
			if err := os.RemoveAll(p); err != nil {
				n.t.Fatal(err)
			}
		}
	}
	file := func(x string) func(*negozio) { return func(n *negozio) { scriviFile(n.t, n.dati(x), "x") } }
	stato := func(f func(n *negozio, s *aggiorna.Scambio)) func(*negozio) {
		return func(n *negozio) {
			s := movimentoDi(n.prova)
			f(n, &s)
			if err := aggiorna.RegistraScambio(n.a.fileStato, s); err != nil {
				n.t.Fatal(err)
			}
		}
	}
	registro := func(operaz, da, a, id string, passo int) func(*negozio) {
		return func(n *negozio) {
			if err := os.Remove(n.dati(giornale.NomeGiornale)); err != nil {
				n.t.Fatal(err)
			}
			n.interrompi(n.t, operaz, da, a, id, passo)
		}
	}
	copia := CartellaCopie + "/" + idInterrotta
	agg := giornale.OperazioneAggiornamento
	tutti := map[string]func(*negozio){
		"giornale assente":            togli(func(n *negozio) string { return n.dati(giornale.NomeGiornale) }),
		"giornale di un'altra":        registro(agg, "1.0.0", "1.3.0", idDaDisfare, 2),
		"giornale al passo di prima":  registro(agg, "1.0.0", "1.3.0", idInterrotta, 1),
		"giornale di un ritorno":      registro(giornale.OperazioneTornaIndietro, "1.0.0", "1.3.0", idInterrotta, 2),
		"giornale verso un'altra":     registro(agg, "1.0.0", "1.4.0", idInterrotta, 2),
		"stato rotto":                 func(n *negozio) { scriviFile(n.t, n.a.fileStato, "{") },
		"nuova senza programma":       togli(func(n *negozio) string { return binarioDi(n.a.radice, "1.3.0") }),
		"database assente":            togli(func(n *negozio) string { return n.dati(NomeDatabase) }),
		"database vuoto":              func(n *negozio) { scriviFile(n.t, n.dati(NomeDatabase), "") },
		"journal accanto":             file(NomeDatabase + "-journal"),
		"copia assente":               togli(func(n *negozio) string { return n.dati(copia + "/" + NomeDatabase) }),
		"cartella della copia":        togli(func(n *negozio) string { return n.dati(copia) }),
		"copia con un wal":            file(copia + "/" + NomeDatabase + "-wal"),
		"database già messo da parte": file(PrefissoDopo + idInterrotta + "-20261219T014100Z"),
		"solo un vicino da parte":     file(PrefissoDopo + idInterrotta + "-20261219T014100Z-wal"),
		"cartella messa da parte":     file(CartellaMessiDaParte + "/20261219-014100-" + idInterrotta + "/x"),
		"esito fallito":               stato(func(_ *negozio, s *aggiorna.Scambio) { s.Esito, s.DatiNuovi = aggiorna.EsitoFallito, "" }),
		"ritorno in corso":            stato(func(_ *negozio, s *aggiorna.Scambio) { s.Esito = aggiorna.EsitoRitornoInCorso }),
		"movimento da un'altra":       stato(func(_ *negozio, s *aggiorna.Scambio) { s.Da = "0.9.0" }),
		"movimento verso un'altra":    stato(func(_ *negozio, s *aggiorna.Scambio) { s.A = "1.4.0" }),
		"movimento in un altro posto": stato(func(n *negozio, s *aggiorna.Scambio) { s.DatiNuovi = n.dati("altrove") }),
		"movimento di un'altra operazione": stato(func(n *negozio, s *aggiorna.Scambio) {
			s.Id, s.DatiNuovi = idDaDisfare, n.dati(PrefissoDopo+idDaDisfare+"-20261219T014100Z")
		}),
	}
	// Un'altra versione di partenza nel giornale, installata anche lei: la copia non è sua. Nemmeno se la nuova risponde.
	tutti["giornale con un'altra partenza"] = func(n *negozio) {
		scriviFile(n.t, binarioDi(n.a.radice, "0.9.0"), "x")
		registro(agg, "0.9.0", "1.3.0", idInterrotta, 2)(n)
	}
	tutti["segno verso un'altra"] = func(n *negozio) {
		s := n.segno()
		s.A = "1.4.0"
		n.scriviSegnoProva(s)
	}
	for _, e := range []string{aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso} { // slice 283
		tutti[e+" da un'altra"] = stato(func(_ *negozio, s *aggiorna.Scambio) { s.Esito, s.DatiNuovi, s.Da = e, "", "0.9.0" })
		tutti[e+" verso un'altra"] = stato(func(_ *negozio, s *aggiorna.Scambio) { s.Esito, s.DatiNuovi, s.A = e, "", "1.4.0" })
		tutti[e+" di un torna-indietro"] = stato(func(_ *negozio, s *aggiorna.Scambio) { s.Esito, s.DatiNuovi, s.Riferimento = e, "", idDaDisfare })
	}
	soloMovimento := map[string]func(*negozio){
		"versione di prima assente": togli(func(n *negozio) string { return filepath.Join(n.a.radice, "releases", "1.0.0") }),
		"copia scambiata": func(n *negozio) {
			s := n.segno()
			s.Copia.Inode++
			n.scriviSegnoProva(s)
		},
		"segno rotto":               func(n *negozio) { scriviFile(n.t, filepath.Join(n.a.cartellaStato, NomeProva), "{") },
		"scritto dopo il movimento": func(n *negozio) { scritti(n.t, n.a, movimentoDi(n.prova).Quando.Add(margineMovimento+time.Second)) },
	}
	for _, inMovimento := range []bool{false, true} {
		casi := maps.Clone(tutti)
		if inMovimento {
			maps.Copy(casi, soloMovimento)
		}
		for nome, guasta := range casi {
			n := inProva(t, inMovimento)
			guasta(n)
			prima := n.foto()
			if e, err := n.riprendi(); err == nil || e != "" || n.fermate+n.avvii != 0 {
				t.Errorf("%s (movimento %v): %q %v, fermate %d, avvii %d", nome, inMovimento, e, err, n.fermate, n.avvii)
			}
			n.comePrima(prima)

			// Lo stesso guasto quando il servizio è già stato fermato: niente toccato, e si riaccende per la pagina di blocco.
			n = inProva(t, inMovimento)
			prima = n.foto()
			n.dopoLaFermata = func() { guasta(n); prima = n.foto() }
			avvii := 1
			if nome == "stato rotto" { // non si sa se una versione può partire: resta spento (slice 278)
				avvii = 0
			}
			if e, err := n.riprendi(); err == nil || e != "" || n.acceso || n.avvii != avvii || (avvii == 1 && n.eventi[len(n.eventi)-1] != "avvia") {
				t.Errorf("%s dopo la fermata (movimento %v): %q %v, acceso %v, avvii %d", nome, inMovimento, e, err, n.acceso, n.avvii)
			}
			n.comePrima(prima)
		}
	}
	for nome, cambia := range map[string]func(*negozio){
		"scritto al limite": func(n *negozio) { scritti(t, n.a, movimentoDi(n.prova).Quando.Add(margineMovimento)) },
		"senza segno": func(n *negozio) {
			if err := os.Remove(filepath.Join(n.a.cartellaStato, NomeProva)); err != nil {
				t.Fatal(err)
			}
		},
		"si era aperta": func(n *negozio) { segnaAperta(n, idInterrotta) },
	} {
		n := inProva(t, true)
		cambia(n)
		if e, _ := n.riprendi(); e != aggiorna.EsitoRitornato {
			t.Errorf("movimento, %s: %q", nome, e)
		}
	}
	// current sulla versione di prima non è la prova della nuova.
	n := inProva(t, false)
	if _, err := n.a.quadroInProva(idInterrotta, n.utente, giornale.Interrotta); err != nil {
		t.Fatal(err)
	}
	if err := aggiorna.Scambia(n.a.radice, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := n.a.quadroInProva(idInterrotta, n.utente, giornale.Interrotta); err == nil || !strings.Contains(err.Error(), "non quella nuova") {
		t.Errorf("current sulla versione di prima: %v", err)
	}
}

// I guasti dell'aiutante prima di riavviare la nuova sono un rifiuto; la nuova già al lavoro non si ferma.
func TestProvaRipresaGuasti(t *testing.T) {
	t.Run("già al lavoro", func(t *testing.T) {
		n := inProva(t, false)
		n.acceso = true
		if e, err := n.riprendi(); err == nil || e != "" || n.fermate != 0 || !n.acceso || !strings.Contains(err.Error(), "attiva e risponde") {
			t.Errorf("%q %v", e, err)
		}
	})
	t.Run("già tentata in questa accensione", func(t *testing.T) {
		n := inProva(t, false)
		if err := n.a.segnaTentativo(idInterrotta); err != nil {
			t.Fatal(err)
		}
		if e, err := n.riprendi(); err == nil || e != "" || n.fermate != 0 {
			t.Errorf("%q %v", e, err)
		}
	})
	t.Run("fermata non riuscita", func(t *testing.T) {
		n := inProva(t, false)
		n.fermaKo = func(int) error { return errFinto }
		if e, err := n.riprendi(); !errors.Is(err, errFinto) || e != "" || n.avvii != 0 {
			t.Errorf("%q %v", e, err)
		}
	})
	t.Run("segno non scritto", func(t *testing.T) {
		n := inProva(t, false)
		fsync, volte := fsyncDellaCartella, 0
		fsyncDellaCartella = func(d string) error {
			if d == n.a.cartellaStato {
				if volte++; volte == 2 { // il primo è il tentativo
					return errFinto
				}
			}
			return fsync(d)
		}
		if e, err := n.riprendi(); !errors.Is(err, errFinto) || e != "" || n.ultimo(t).Esito != aggiorna.EsitoCambioInCorso || n.acceso || n.avvii != 1 {
			t.Errorf("%q %v, avvii %d", e, err, n.avvii)
		}
	})
	t.Run("current non durevole", func(t *testing.T) {
		n := inProva(t, false)
		fsync := fsyncDellaCartella
		fsyncDellaCartella = func(d string) error {
			if d == n.a.radice {
				return errFinto
			}
			return fsync(d)
		}
		if e, err := n.riprendi(); !errors.Is(err, errFinto) || e != "" || n.avvii != 0 || n.segno().Riprese != 0 {
			t.Errorf("%q %v, avvii %d", e, err, n.avvii)
		}
	})
}

// Un segnale durante la ripresa. Mentre si aspetta una versione non resta nessun esito, e si finisce all'accensione dopo; fra le
// rinomine il ritorno va avanti fino all'attesa della versione di prima.
func TestProvaRipresaSegnale(t *testing.T) {
	for _, c := range []struct {
		nome, evento, resta string
		inMovimento         bool
	}{
		{"aspettando la nuova", "1.3.0", "", false},
		{"fra le rinomine", "rinomina " + NomeDatabase, aggiorna.EsitoRitornoInCorso, true},
		{"prima di avviare la versione di prima", aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornoInCorso, true},
		{"aspettando la versione di prima", "1.0.0", aggiorna.EsitoRitornoInCorso, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			n := inProva(t, c.inMovimento)
			n.nuovaSorda, n.avviaKo = true, true // l'attesa deve finire per il segnale
			n.a.tempoAvvio = 20 * time.Second
			registra, rinomina, mandati := n.a.registra, n.a.rinominaIn, 0
			manda := func(nome string) {
				if nome != c.evento || mandati > 0 {
					return
				}
				mandati++
				if !giornale.AggiornamentoInCorso(n.a.cartellaDati) {
					t.Error("segnale a lucchetti non tenuti")
				}
				segnala(t)
			}
			n.a.registra = func(f string, s aggiorna.Scambio) error { err := registra(f, s); manda(s.Esito); return err }
			n.a.rinominaIn = func(d int, da string, e int, a string) error {
				err := rinomina(d, da, e, a)
				manda("rinomina " + da)
				return err
			}
			n.a.salute = saluteFunzione(func() error { // solo dopo un avvio: la prima domanda viene prima della fermata
				if n.acceso {
					manda(n.corrente(t))
				}
				return errFinto
			})
			inizio := time.Now()
			e, err := n.riprendi()
			u := n.ultimo(t)
			if mandati != 1 || time.Since(inizio) > 15*time.Second {
				t.Fatalf("segnali %d in %v", mandati, time.Since(inizio))
			}
			if e != "" || err == nil || (c.resta == "" && u.Esito != aggiorna.EsitoProvaInCorso) || (c.resta != "" && u.Esito != c.resta) {
				t.Fatalf("%q %v %+v", e, err, u)
			}
			n.a.tempoAvvio, n.a.salute, n.a.rinominaIn, n.a.registra = 300*time.Millisecond, saluteNegozio{n}, rinomina, registra
			n.nuovaSorda, n.avviaKo = false, false
			n.riaccendiIlPC(2)
			if _, err := n.riprendi(); err != nil {
				t.Fatal(err)
			}
			if c.inMovimento {
				n.tornata(aggiorna.InizioRitornoRipreso)
			} else {
				n.provaFinita()
			}
		})
	}
}

// La nuova che esce appena parte si riconosce dai riavvii, senza aspettare TempoAvvio, come nel giro normale.
func TestProvaRipresaInCiclo(t *testing.T) {
	n := inProva(t, false)
	segnaAperta(n, idInterrotta)
	n.a.tempoAvvio = time.Minute
	ciclo := &servizioInCiclo{Servizio: n.a.servizio, p: n.prova, cadute: map[string]int{"1.3.0": sempre}, letture: map[string]int{}}
	n.a.servizio = ciclo
	inizio := time.Now()
	e, err := n.riprendi()
	if n.restaFerma(e, err, "già aperta"); time.Since(inizio) > 20*time.Second || !strings.Contains(err.Error(), "riavvi") || ciclo.letture["1.3.0"] != RiavviiMassimi+1 {
		t.Errorf("ha aspettato %v, %d letture: %v", time.Since(inizio), ciclo.letture["1.3.0"], err)
	}
	// Una caduta sotto la soglia non basta: poi risponde.
	n = inProva(t, false)
	n.a.servizio = &servizioInCiclo{Servizio: n.a.servizio, p: n.prova, cadute: map[string]int{"1.3.0": RiavviiMassimi}, letture: map[string]int{}}
	if e, err := n.riprendi(); e != aggiorna.EsitoRiuscito || err != nil {
		t.Errorf("sotto la soglia: %q %v", e, err)
	}
}

// La nuova sta lavorando e la domanda si interrompe: non vuol dire che non risponde, e non si ferma.
func TestProvaGiàAlLavoroInterrotta(t *testing.T) {
	n := inProva(t, false)
	n.acceso = true
	ctx, annulla := context.WithCancel(t.Context())
	n.a.salute = saluteFunzione(func() error { annulla(); return errFinto })
	if e, err := n.a.riprendi(ctx, idInterrotta, n.utente); e != "" || !errors.Is(err, context.Canceled) || n.fermate != 0 || !n.acceso {
		t.Errorf("%q %v, fermate %d", e, err, n.fermate)
	}
}

// segnala manda SIGTERM a questo processo e aspetta che sia arrivato: il runtime lo dà a tutti i canali nello stesso giro. Il margine in più è
// per la goroutine dell'aiutante che lo legge.
func segnala(t *testing.T) {
	t.Helper()
	arrivato := make(chan os.Signal, 1)
	signal.Notify(arrivato, syscall.SIGTERM)
	defer signal.Stop(arrivato)
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Error(err)
		return
	}
	select {
	case <-arrivato:
		time.Sleep(200 * time.Millisecond)
	case <-time.After(10 * time.Second):
		t.Error("il segnale non è arrivato")
	}
}

// Un segnale durante i controlli sotto i lucchetti: niente è cominciato. La nuova non si riprova, si riaccende solo la pagina di blocco.
func TestProvaSegnalePrimaDellAvvio(t *testing.T) {
	for _, inMovimento := range []bool{false, true} {
		n := inProva(t, inMovimento)
		n.sottoLucchetti = func() {
			segnala(t)
		}
		if e, err := n.riprendi(); e != "" || !errors.Is(err, context.Canceled) || n.acceso || n.avvii != 1 || n.eventi[len(n.eventi)-1] != "avvia" {
			t.Fatalf("movimento %v: %q %v, avvii %d: %v", inMovimento, e, err, n.avvii, n.eventi)
		}
		if !inMovimento && n.segno().Riprese != 0 {
			t.Errorf("ripresa contata senza un avvio: %+v", n.segno())
		}
		n.riaccendiIlPC(2)
		if e, err := n.riprendi(); e == "" {
			t.Fatal(err)
		}
		if inMovimento {
			n.tornata(aggiorna.InizioRitornoRipreso)
		} else {
			n.provaFinita()
		}
	}
}

// Il segnale arriva dopo che la ripresa è stata contata, mentre si scrive il segno: la nuova non si avvia lo stesso.
func TestProvaSegnaleMentreSiScrive(t *testing.T) {
	n := inProva(t, false)
	adesso := n.a.adesso
	n.sottoLucchetti = func() {
		n.a.adesso = func() time.Time {
			n.a.adesso = adesso
			segnala(t)
			return adesso()
		}
	}
	if e, err := n.riprendi(); e != "" || !errors.Is(err, context.Canceled) || n.acceso || n.avvii != 1 || n.segno().Riprese != 1 {
		t.Errorf("%q %v, avvii %d, segno %+v", e, err, n.avvii, n.segno())
	}
}

// Il segno si legge una volta sola, con il quadro: se subito dopo non si legge più il conto delle riprese non riparte.
func TestProvaSegnoLettoUnaVolta(t *testing.T) {
	n := inProva(t, false)
	s := n.segno()
	s.Riprese = ripreseMassime
	n.scriviSegnoProva(s)
	g, err := n.a.quadroInProva(idInterrotta, n.utente, giornale.Interrotta)
	if err := errors.Join(err, os.Remove(filepath.Join(n.a.cartellaStato, NomeProva))); err != nil {
		t.Fatal(err)
	}
	if s, perché, err := n.a.provaDopo(g); err != nil || perché != "" || s.Riprese != ripreseMassime {
		t.Errorf("%+v %q %v", s, perché, err)
	}
}

// Chi ha chiamato non aspetta più: non vuol dire che la nuova non risponde.
func TestProvaRipresaContestoAnnullato(t *testing.T) {
	for _, inMovimento := range []bool{false, true} {
		n := inProva(t, inMovimento)
		ctx, annulla := context.WithCancel(t.Context())
		defer annulla()
		n.nuovaSorda, n.avviaKo = true, true
		n.a.salute = saluteFunzione(func() error {
			if n.acceso {
				annulla()
			}
			return errFinto
		})
		e, err := n.a.riprendi(ctx, idInterrotta, n.utente)
		if u := n.ultimo(t); e != "" || !errors.Is(err, context.Canceled) || (!inMovimento && u.Esito != aggiorna.EsitoProvaInCorso) ||
			(inMovimento && u.Esito != aggiorna.EsitoRitornoInCorso) || (n.corrente(t) == "1.0.0") != inMovimento {
			t.Errorf("movimento %v: %q %v %+v", inMovimento, e, err, u)
		}
		n.a.salute, n.nuovaSorda, n.avviaKo = saluteNegozio{n}, false, false
		n.riaccendiIlPC(2)
		if _, err := n.riprendi(); err != nil {
			t.Fatal(err)
		}
		if inMovimento {
			n.tornata(aggiorna.InizioRitornoRipreso)
		} else {
			n.provaFinita()
		}
	}
}

// Nel giro normale il segno si scrive prima di cambiare current; se non si scrive l'aggiornamento va avanti lo stesso.
func TestSegnoDellaProvaNelGiroNormale(t *testing.T) {
	for _, ko := range []bool{false, true} {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		var registro strings.Builder
		p.a.registro = &registro
		if ko {
			p.a.accensione = func() (string, error) { return "", errFinto }
		}
		scambia, visto := p.a.scambia, false
		p.a.scambia = func(r, v string) error {
			var s segnoProva
			b, err := os.ReadFile(filepath.Join(p.a.cartellaStato, NomeProva))
			visto = err == nil && jsonv2.Unmarshal(b, &s) == nil && s == segnoProva{Id: p.id, Da: "1.0.0", A: "1.3.0", Accensione: "accensione-1", Quando: p.a.adesso(),
				RitornoPermesso: true, Copia: s.Copia} && s.Copia.Byte > 0 && s.Copia.Inode > 0 && !s.Copia.Scritta.IsZero()
			return scambia(r, v)
		}
		if e, err := p.a.esegui(t.Context()); e != aggiorna.EsitoRiuscito || err != nil || visto == ko || strings.Contains(registro.String(), "segno della prova") != ko {
			t.Errorf("ko %v: %q %v, visto %v, registro %q", ko, e, err, visto, registro.String())
		}
	}
}

type saluteFunzione func() error

func (s saluteFunzione) Prova(context.Context) error { return s() }
