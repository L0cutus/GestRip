package scambio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Il rientro del torna-indietro (slice 214b, D-225): la versione di prima non risponde dopo il torna-indietro →
// si ferma, «rientro-in-corso», il database provato dalla versione di prima va in messi-da-parte/<…>/prima-provata, il
// database dell'attuale torna al suo posto (stessi inode), current torna all'attuale, avvio e controllo, «rientrato».

const (
	contenutoProvato = "database provato dalla versione di prima"
	walProvato       = "wal della versione di prima"
	shmProvato       = "shm della versione di prima"
)

// provataAttesa è la cartella del database provato, relativa alla cartella dei dati.
const provataAttesa = cartellaMessaAtteso + "/" + CartellaPrimaProvata

// saluteRientro: la versione di prima (current 1.0.0) non risponde mai; l'attuale (1.3.0) risponde, se non è muta.
type saluteRientro struct {
	p           *prova
	attualeMuta *bool
}

func (s saluteRientro) Prova(ctx context.Context) error {
	if err := s.p.passoCtx(ctx, "salute"); err != nil {
		return err
	}
	c, err := aggiorna.Corrente(s.p.a.radice)
	switch {
	case err != nil:
		return err
	case c.String() == "1.0.0":
		return errors.New("503 della versione di prima")
	case *s.attualeMuta:
		return errors.New("503 dell'attuale")
	}
	return nil
}

// servizioRientro: all'avvio della versione di prima scrive come serve sulla copia rimessa (stesso inode) e le crea
// accanto -wal e -shm; alla fermata numero segnaleAlla (da 1) arriva un SIGTERM e la fermata riesce lo stesso.
type servizioRientro struct {
	servizioFinto
	fermate     *int
	segnaleAlla int
}

func (s servizioRientro) Avvia(ctx context.Context) error {
	if c, err := aggiorna.Corrente(s.p.a.radice); err == nil && c.String() == "1.0.0" && !s.p.dopoFallito() {
		d := s.p.a.cartellaDati
		f, err := os.OpenFile(filepath.Join(d, NomeDatabase), os.O_WRONLY|os.O_TRUNC, 0)
		if err != nil {
			return err
		}
		_, err = f.WriteString(contenutoProvato)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		for nome, c := range map[string]string{NomeDatabase + "-wal": walProvato, NomeDatabase + "-shm": shmProvato} {
			if err := os.WriteFile(filepath.Join(d, nome), []byte(c), 0o600); err != nil {
				return err
			}
		}
	}
	return s.servizioFinto.Avvia(ctx)
}

func (s servizioRientro) Ferma(ctx context.Context) error {
	*s.fermate++
	if *s.fermate != s.segnaleAlla {
		return s.servizioFinto.Ferma(ctx)
	}
	s.p.chiamate = append(s.p.chiamate, "ferma")
	if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(300 * time.Millisecond):
		return nil
	}
}

type provaRientro struct {
	*provaTorna
	attualeMuta bool
	fermate     int
	// inode del database dell'attuale e dei suoi vicini, e della copia, visti prima del giro.
	inodi      map[string]uint64
	inodoCopia uint64
	mediaPrima map[string]vocMedia
	esiti      *[]string
	// nelRientro: vero da quando si registra il «dati-in-movimento» del rientro, il secondo del giro (per contare le sue
	// rinomine).
	nelRientro bool
	// ultimoRifiuto: il testo dell'ultimo rifiuto di una riprova.
	ultimoRifiuto string
}

func inodo(t *testing.T, p string) uint64 {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Sys().(*syscall.Stat_t).Ino
}

// nuovaProvaRientro: il torna-indietro di prova con -shm e -journal accanto al database dell'attuale, la versione di
// prima che non risponde e scrive sulla copia, l'attuale che risponde.
func nuovaProvaRientro(t *testing.T) *provaRientro {
	t.Helper()
	p := &provaRientro{provaTorna: nuovaProvaTorna(t)}
	d := p.a.cartellaDati
	for _, v := range []string{"-shm", "-journal"} {
		if err := os.WriteFile(filepath.Join(d, NomeDatabase+v), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p.inodi = map[string]uint64{}
	for _, v := range []string{"", "-wal", "-shm", "-journal"} {
		p.inodi[v] = inodo(t, filepath.Join(d, NomeDatabase+v))
	}
	p.inodoCopia = inodo(t, filepath.Join(d, CartellaCopie, idRiferimento, NomeDatabase))
	p.mediaPrima = fotoMedia(t, p.media())
	p.a.salute = saluteRientro{p.prova, &p.attualeMuta}
	p.a.servizio = servizioRientro{servizioFinto{p.prova}, &p.fermate, 0}
	var esiti []string
	vero := p.a.registra
	p.a.registra = func(file string, sc aggiorna.Scambio) error {
		esiti = append(esiti, sc.Esito)
		if sc.Esito == aggiorna.EsitoDatiInMovimento && slices.Contains(esiti, aggiorna.EsitoRitornoInCorso) {
			p.nelRientro = true
		}
		return vero(file, sc)
	}
	p.esiti = &esiti
	return p
}

// attualeAlSuoPosto: il database dell'attuale e i suoi vicini sono di nuovo nella cartella dei dati, stessi inode e
// stesso contenuto, e niente del gruppo è rimasto nella cartella messa da parte.
func (p *provaRientro) attualeAlSuoPosto(t *testing.T) {
	t.Helper()
	d := p.a.cartellaDati
	contenuti := map[string]string{"": contenutoNuovo, "-wal": walNuovo, "-shm": "-shm", "-journal": "-journal"}
	for v, c := range contenuti {
		if got := p.leggi(t, NomeDatabase+v); got != c {
			t.Fatalf("%s: %q, atteso %q", NomeDatabase+v, got, c)
		}
		if inodo(t, filepath.Join(d, NomeDatabase+v)) != p.inodi[v] {
			t.Fatalf("%s non è lo stesso file dell'attuale", NomeDatabase+v)
		}
		if _, err := os.Lstat(filepath.Join(d, p.messa(NomeDatabase+v))); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s rimasto nella cartella messa da parte: %v", NomeDatabase+v, err)
		}
	}
}

// provatoInPrimaProvata: il database provato dalla versione di prima (lo stesso inode della copia) e i suoi -wal e
// -shm sono in prima-provata.
func (p *provaRientro) provatoInPrimaProvata(t *testing.T) {
	t.Helper()
	d := p.a.cartellaDati
	for nome, c := range map[string]string{NomeDatabase: contenutoProvato, NomeDatabase + "-wal": walProvato,
		NomeDatabase + "-shm": shmProvato} {
		if got := p.leggi(t, filepath.Join(provataAttesa, nome)); got != c {
			t.Fatalf("prima-provata/%s: %q", nome, got)
		}
	}
	if inodo(t, filepath.Join(d, provataAttesa, NomeDatabase)) != p.inodoCopia {
		t.Fatal("il database in prima-provata non è la copia rimessa")
	}
	if _, err := os.Lstat(filepath.Join(d, provataAttesa, NomeDatabase+"-journal")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("-journal inventato in prima-provata: %v", err)
	}
}

// copiaVuota: in scambio-prima/<rif> non c'è più un database, né i suoi vicini (la regola di D-225: il database
// provato non torna mai lì).
func (p *provaRientro) copiaVuota(t *testing.T) {
	t.Helper()
	for _, v := range []string{"", "-wal", "-shm", "-journal"} {
		f := filepath.Join(p.a.cartellaDati, CartellaCopie, idRiferimento, NomeDatabase+v)
		if _, err := os.Lstat(f); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s c'è ancora: %v", f, err)
		}
	}
}

// statoDiPrimaConIlProvato: come dopo un «fallito» di oggi: current sulla versione di prima, il database provato
// nella cartella dei dati, quello dell'attuale nella cartella messa da parte.
func (p *provaRientro) statoDiPrimaConIlProvato(t *testing.T) {
	t.Helper()
	if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoProvato || p.leggi(t, NomeDatabase+"-wal") != walProvato ||
		p.leggi(t, p.messa(NomeDatabase)) != contenutoNuovo || p.leggi(t, p.messa(NomeDatabase+"-wal")) != walNuovo {
		t.Fatalf("stato: current %s db %q messo %q", p.corrente(t), p.leggi(t, NomeDatabase), p.leggi(t, p.messa(NomeDatabase)))
	}
}

func (p *provaRientro) datiNuoviECartella(t *testing.T) aggiorna.Scambio {
	t.Helper()
	s, _ := p.stato(t)
	u := s.UltimoScambio
	if u.DatiNuovi != filepath.Join(p.a.cartellaDati, cartellaMessaAtteso) || u.Riferimento != idRiferimento {
		t.Fatalf("stato %+v", u)
	}
	return u
}

// Il giro: la versione di prima non risponde, l'attuale sì → «rientrato». Database dell'attuale con -wal, -shm e
// -journal di nuovo al suo posto (stessi inode), quello provato in prima-provata, media invariati e i loro
// collegamenti ancora nella cartella messa da parte, current sull'attuale, scambio-prima/<rif> senza database.
func TestRientroRiuscito(t *testing.T) {
	p := nuovaProvaRientro(t)
	var rinomine []string
	p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
		if p.nelRientro {
			rinomine = append(rinomine, filepath.Base(percorsoDi(t, dfdA))+"/"+a)
		}
		return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRientrato, esito, err, "prima-provata")
	if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, []string{"versione " + CapacitaTornaIndietro, "ferma",
		"esito", "ferma", "scambia", "esito", "avvia", "stato", "salute", "ferma", "esito", "ferma", "scambia", "esito", "avvia", "stato", "salute", "binario",
		"esito"}) {
		t.Fatalf("chiamate %v", got)
	}
	if !slices.Equal(*p.esiti, []string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoDatiInMovimento,
		aggiorna.EsitoRientroInCorso, aggiorna.EsitoRientrato}) {
		t.Fatalf("esiti %v", *p.esiti)
	}
	if p.corrente(t) != "1.3.0" {
		t.Fatalf("current %s", p.corrente(t))
	}
	// Prima tutto il provato via, poi i vicini dell'attuale e il suo gestrip.db per ultimo.
	if want := []string{CartellaPrimaProvata + "/" + NomeDatabase, CartellaPrimaProvata + "/" + NomeDatabase + "-wal",
		CartellaPrimaProvata + "/" + NomeDatabase + "-shm", "dati/" + NomeDatabase + "-wal", "dati/" + NomeDatabase + "-shm",
		"dati/" + NomeDatabase + "-journal", "dati/" + NomeDatabase}; !slices.Equal(rinomine, want) {
		t.Fatalf("rinomine %v", rinomine)
	}
	p.attualeAlSuoPosto(t)
	p.provatoInPrimaProvata(t)
	p.copiaVuota(t)
	mediaUguale(t, p.mediaPrima, fotoMedia(t, p.media()))
	for nome := range fileMedia {
		if _, err := os.Lstat(filepath.Join(p.a.cartellaDati, p.messa(CartellaMedia), filepath.FromSlash(nome))); err != nil {
			t.Fatalf("collegamento dei media %s tolto: %v", nome, err)
		}
	}
	fi, err := os.Lstat(filepath.Join(p.a.cartellaDati, provataAttesa))
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 || !slices.Contains(p.chown, provataAttesa) {
		t.Fatalf("prima-provata: %v %v (chown %v)", fi, err, p.chown)
	}
	u := p.datiNuoviECartella(t)
	for _, frase := range []string{"non risponde", "versione 1.3.0", "nessun login da rifare", "non si riprova",
		filepath.Join(p.a.cartellaDati, provataAttesa)} {
		if !strings.Contains(u.Messaggio, frase) {
			t.Fatalf("messaggio senza %q: %q", frase, u.Messaggio)
		}
	}
	if s, _ := p.stato(t); s.Massimo != "1.3.0" || !slices.Contains(p.versioniInstallate(t), "1.0.0") {
		t.Fatalf("massimo o versioni cambiati: %+v %v", s, p.versioniInstallate(t))
	}
}

// Senza -wal, -shm né -journal da nessuna parte il rientro va lo stesso (i vicini sono facoltativi).
func TestRientroSenzaVicini(t *testing.T) {
	p := nuovaProvaRientro(t)
	d := p.a.cartellaDati
	for _, v := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(filepath.Join(d, NomeDatabase+v)); err != nil {
			t.Fatal(err)
		}
	}
	p.a.servizio = servizioFinto{p.prova}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRientrato, esito, err, "prima-provata")
	if p.leggi(t, NomeDatabase) != contenutoNuovo || inodo(t, filepath.Join(d, NomeDatabase)) != p.inodi[""] {
		t.Fatal("database dell'attuale non rimesso")
	}
	if p.leggi(t, filepath.Join(provataAttesa, NomeDatabase)) != contenutoDiPrima {
		t.Fatal("database provato non in prima-provata")
	}
	voci, _ := os.ReadDir(filepath.Join(d, provataAttesa))
	if len(voci) != 1 {
		t.Fatalf("prima-provata: %v", voci)
	}
}

// L'attuale non risponde dopo il rientro: si ferma, «fallito» con il database e current dell'attuale, servizio fermo.
func TestRientroAttualeNonRisponde(t *testing.T) {
	p := nuovaProvaRientro(t)
	p.attualeMuta = true
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "ma la versione 1.3.0 non risponde")
	if !slices.Equal(*p.esiti, []string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoDatiInMovimento,
		aggiorna.EsitoRientroInCorso, aggiorna.EsitoFallito}) {
		t.Fatalf("esiti %v", *p.esiti)
	}
	if got := senzaRipetizioni(p.chiamate); !slices.Equal(got[len(got)-3:], []string{"ferma", "esito", "riaccendi"}) {
		t.Fatalf("attuale non fermata: %v", got)
	}
	if p.corrente(t) != "1.3.0" {
		t.Fatal("current non sull'attuale")
	}
	p.attualeAlSuoPosto(t)
	p.provatoInPrimaProvata(t)
	if u := p.datiNuoviECartella(t); strings.Contains(u.Messaggio, "login annullati") {
		t.Fatalf("login annullati con il database dell'attuale: %q", u.Messaggio)
	}
}

// L'attuale non risponde e nemmeno la sua fermata riesce: il messaggio dice «fermata del servizio non riuscita», non
// «servizio fermato» (revisione della 214b, BASSA 3).
func TestRientroAttualeNonRispondeFermataRotta(t *testing.T) {
	p := nuovaProvaRientro(t)
	p.attualeMuta = true
	n := 0
	p.a.servizio = servizioCheContaLeFermate{p.a.servizio, &n, 5}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "ma la versione 1.3.0 non risponde: fermata del servizio non riuscita")
	if s, _ := p.stato(t); strings.Contains(s.UltimoScambio.Messaggio, "servizio fermato") {
		t.Fatalf("messaggio %q", s.UltimoScambio.Messaggio)
	}
	p.attualeAlSuoPosto(t)
}

// La fermata della versione di prima non riesce: niente rientro, «fallito» come oggi.
func TestRientroFermataDellaPrimaRotta(t *testing.T) {
	p := nuovaProvaRientro(t)
	n := 0
	p.a.servizio = servizioCheContaLeFermate{p.a.servizio, &n, 3}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "la versione di prima non risponde: fermata del servizio non riuscita")
	if s, _ := p.stato(t); strings.Contains(s.UltimoScambio.Messaggio, "servizio fermato") {
		t.Fatalf("dice «servizio fermato» con la fermata rotta: %q", s.UltimoScambio.Messaggio)
	}
	if slices.Contains(*p.esiti, aggiorna.EsitoRientroInCorso) {
		t.Fatalf("rientro con la fermata rotta: %v", *p.esiti)
	}
	if p.corrente(t) != "1.0.0" || p.leggi(t, p.messa(NomeDatabase)) != contenutoNuovo {
		t.Fatal("toccato dopo la fermata rotta")
	}
}

// servizioCheContaLeFermate: la fermata numero rotta (da 1) fallisce.
type servizioCheContaLeFermate struct {
	Servizio
	n     *int
	rotta int
}

func (s servizioCheContaLeFermate) Ferma(ctx context.Context) error {
	*s.n++
	if *s.n == s.rotta {
		_ = s.Servizio.Ferma(ctx)
		return errFinto
	}
	return s.Servizio.Ferma(ctx)
}

// Le rinomine del rientro (7 nel giro di prova: il provato gestrip.db, -wal, -shm in prima-provata; poi -wal, -shm,
// -journal e gestrip.db dell'attuale nella cartella dei dati) che falliscono in più punti. Disfatte → «fallito» con
// dati_nuovi come oggi, stato di prima del rientro. Disfa rotto alla rimessa numero disfaKoAl (da 1): il disfa si
// ferma lì (revisione della 214b, MEDIA 1), il disco resta un prefisso della sequenza e il «fallito» dice a che punto
// si è fermato e dove sta ogni file (confrontato con il disco).
func TestRientroRinomine(t *testing.T) {
	sequenza := []struct{ nome, gruppo string }{
		{NomeDatabase, "database provato dalla versione di prima"},
		{NomeDatabase + "-wal", "database provato dalla versione di prima"},
		{NomeDatabase + "-shm", "database provato dalla versione di prima"},
		{NomeDatabase + "-wal", "database dell'attuale"},
		{NomeDatabase + "-shm", "database dell'attuale"},
		{NomeDatabase + "-journal", "database dell'attuale"},
		{NomeDatabase, "database dell'attuale"},
	}
	for _, c := range []struct {
		nome      string
		cadeAl    int
		disfaKoAl int
	}{
		{"prima rinomina", 1, 0},
		{"a metà del provato", 2, 0},
		{"primo vicino dell'attuale", 4, 0},
		{"database dell'attuale", 7, 0},
		{"a metà del provato, prima rimessa rotta", 3, 1},
		{"vicino dell'attuale, prima rimessa rotta", 5, 1},
		{"database dell'attuale, prima rimessa rotta", 7, 1},
		{"database dell'attuale, rimessa a metà rotta", 7, 3},
		{"database dell'attuale, ultima rimessa rotta", 7, 6},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRientro(t)
			n := 0
			p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
				if p.nelRientro {
					n++
					if n == c.cadeAl || (c.disfaKoAl > 0 && n == c.cadeAl+c.disfaKoAl) {
						return errFinto
					}
				}
				return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
			}
			esito, err := p.a.esegui(context.Background())
			if c.disfaKoAl == 0 {
				p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
				p.statoDiPrimaConIlProvato(t)
				p.datiNuoviECartella(t)
				if got := senzaRipetizioni(p.chiamate); slices.Contains(got[10:], "scambia") || slices.Contains(got[10:], "avvia") {
					t.Fatalf("avanti dopo le rinomine disfatte: %v", got)
				}
				return
			}
			p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non riuscito a metà")
			if n != c.cadeAl+c.disfaKoAl {
				t.Fatalf("rinomine tentate %d, attese %d: il disfa non si è fermato al primo errore", n, c.cadeAl+c.disfaKoAl)
			}
			u := p.datiNuoviECartella(t)
			ferma := sequenza[c.cadeAl-c.disfaKoAl-1]
			if !strings.Contains(u.Messaggio, "disfa fermato alla rimessa di "+ferma.nome+" del "+ferma.gruppo) {
				t.Fatalf("messaggio senza il punto del disfa (%s del %s): %q", ferma.nome, ferma.gruppo, u.Messaggio)
			}
			d := p.a.cartellaDati
			// Da dove a dove andava la rimessa fermata, e a che rinomina (mutazioni della 214b).
			daA := "(da " + filepath.Join(d, provataAttesa) + " a cartella dei dati)"
			if ferma.gruppo == "database dell'attuale" {
				daA = "(da cartella dei dati a " + filepath.Join(d, cartellaMessaAtteso) + ")"
			}
			if numero := fmt.Sprintf("rinomina %d di %d fatte", c.cadeAl-c.disfaKoAl, c.cadeAl-1); !strings.Contains(u.Messaggio, daA) ||
				!strings.Contains(u.Messaggio, numero) || strings.Contains(u.Messaggio, "login annullati") {
				t.Fatalf("messaggio senza %q o %q, o con i login annullati: %q", daA, numero, u.Messaggio)
			}
			// Il disco è il prefisso della sequenza lungo cadeAl-disfaKoAl, e il messaggio dice lo stesso.
			prefisso := c.cadeAl - c.disfaKoAl
			for k, m := range sequenza {
				spostato := k < prefisso
				altrove := filepath.Join(d, provataAttesa)
				if m.gruppo == "database dell'attuale" {
					altrove = filepath.Join(d, cartellaMessaAtteso)
				}
				// Il provato spostato sta in prima-provata; l'attuale spostato sta nella cartella dei dati.
				inDati := spostato == (m.gruppo == "database dell'attuale")
				dove := "nella cartella dei dati"
				if !inDati {
					dove = "in " + altrove
				}
				if _, err := os.Lstat(filepath.Join(altrove, m.nome)); (err == nil) == inDati {
					t.Fatalf("%s del %s: sul disco non è %s (%v)", m.nome, m.gruppo, dove, err)
				}
				// La parte del messaggio sul gruppo: da «gruppo: » al primo «;».
				i := strings.Index(u.Messaggio, m.gruppo+": ")
				if i < 0 {
					t.Fatalf("messaggio senza il %s: %q", m.gruppo, u.Messaggio)
				}
				parte := u.Messaggio[i:]
				parte = parte[:strings.Index(parte, ";")+1]
				voce := m.nome + " " + dove
				if !strings.Contains(parte, " "+voce+",") && !strings.Contains(parte, " "+voce+";") {
					t.Fatalf("per il %s manca «%s»: %q", m.gruppo, voce, parte)
				}
			}
			if p.corrente(t) != "1.0.0" {
				t.Fatal("current spostato")
			}
		})
	}
}

// L'fsync dopo le rinomine del rientro non riesce: il database dell'attuale è al suo posto ma non durevole →
// «fallito» che lo dice, current non toccato (resta sulla versione di prima), servizio fermo.
func TestRientroFsyncRotto(t *testing.T) {
	p := nuovaProvaRientro(t)
	p.a.fsyncCartella = func(fd int) error {
		if p.nelRientro && percorsoDi(t, fd) == p.a.cartellaDati {
			return errFinto
		}
		return fsyncDescrittore(fd)
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "non reso durevole")
	if p.corrente(t) != "1.0.0" {
		t.Fatal("current scambiato senza fsync")
	}
	p.attualeAlSuoPosto(t)
	p.provatoInPrimaProvata(t)
	u := p.datiNuoviECartella(t)
	if !strings.Contains(u.Messaggio, filepath.Join(p.a.cartellaDati, provataAttesa)) || strings.Contains(u.Messaggio, "login annullati") {
		t.Fatalf("messaggio %q", u.Messaggio)
	}
	if got := senzaRipetizioni(p.chiamate); got[len(got)-1] != "riaccendi" || slices.Contains(got[10:], "avvia") {
		t.Fatalf("chiamate %v", got)
	}
}

// Scambia rotto nel rientro: prima dello scambio (current resta sulla versione di prima) → «fallito» che dice dove
// sono i database; dopo lo scambio (current già sull'attuale) → si va avanti e l'errore va in nota in «rientrato».
func TestRientroScambiaRotto(t *testing.T) {
	t.Run("prima dello scambio", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.a.scambia = func(radice, v string) error {
			if p.nelRientro {
				return errFinto
			}
			return aggiorna.Scambia(radice, v)
		}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "current non è tornato alla versione 1.3.0")
		if p.corrente(t) != "1.0.0" {
			t.Fatal("current")
		}
		p.attualeAlSuoPosto(t)
		p.provatoInPrimaProvata(t)
		if u := p.datiNuoviECartella(t); !strings.Contains(u.Messaggio, "prima-provata") ||
			strings.Contains(u.Messaggio, "login annullati") {
			t.Fatalf("messaggio %q", u.Messaggio)
		}
		if got := senzaRipetizioni(p.chiamate); slices.Contains(got[10:], "avvia") {
			t.Fatalf("avviato con current sbagliato: %v", got)
		}
	})
	t.Run("dopo lo scambio", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.a.scambia = func(radice, v string) error {
			if err := aggiorna.Scambia(radice, v); err != nil {
				return err
			}
			if p.nelRientro {
				return fmt.Errorf("%w: %w", aggiorna.ErrCollegamentoVecchio, errFinto)
			}
			return nil
		}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoRientrato, esito, err, "current scambiato ma con un errore")
		if p.corrente(t) != "1.3.0" {
			t.Fatal("current")
		}
		p.attualeAlSuoPosto(t)
	})
}

// Inode sostituiti prima del rientro: la copia rimessa (gestrip.db della cartella dei dati) o il database
// dell'attuale messo da parte non sono più quei file → niente rientro, «fallito» come oggi, niente spostato.
func TestRientroInodiSostituiti(t *testing.T) {
	for nome, dove := range map[string]string{"copia rimessa": NomeDatabase, "database dell'attuale": filepath.Join(cartellaMessaAtteso, NomeDatabase)} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaRientro(t)
			p.a.salute = saluteCheSostituisce{saluteRientro{p.prova, &p.attualeMuta}, filepath.Join(p.a.cartellaDati, dove), new(bool)}
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
			if p.corrente(t) != "1.0.0" {
				t.Fatal("current")
			}
			if _, err := os.Lstat(filepath.Join(p.a.cartellaDati, provataAttesa)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("prima-provata creata: %v", err)
			}
			if p.leggi(t, NomeDatabase+"-wal") != walProvato || p.leggi(t, p.messa(NomeDatabase+"-wal")) != walNuovo {
				t.Fatal("spostato qualcosa")
			}
			p.datiNuoviECartella(t)
		})
	}
}

// saluteCheSostituisce: alla prima prova sostituisce il file con un altro (stesso contenuto, inode nuovo).
type saluteCheSostituisce struct {
	saluteRientro
	file  string
	fatto *bool
}

func (s saluteCheSostituisce) Prova(ctx context.Context) error {
	if !*s.fatto {
		*s.fatto = true
		b, err := os.ReadFile(s.file)
		if err == nil {
			err = os.WriteFile(s.file+".nuovo", b, 0o600)
		}
		if err == nil {
			err = os.Rename(s.file+".nuovo", s.file)
		}
		if err != nil {
			return err
		}
	}
	return s.saluteRientro.Prova(ctx)
}

// Segnali: durante il controllo della versione di prima → come oggi (fermata, «fallito», niente rientro); durante la
// fermata della versione di prima → il rientro va avanti fino alle rinomine comprese (context.WithoutCancel), poi il
// controllo dell'attuale si tronca, l'attuale si ferma, «fallito» con database e current dell'attuale; durante il
// controllo dell'attuale → lo stesso.
func TestRientroSegnali(t *testing.T) {
	t.Run("controllo della versione di prima", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.segnaleIn = "salute"
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "interrotto da un segnale durante il controllo della versione di prima")
		if slices.Contains(*p.esiti, aggiorna.EsitoRientroInCorso) || p.corrente(t) != "1.0.0" {
			t.Fatalf("rientro dopo un segnale: %v", *p.esiti)
		}
	})
	// Segnale durante la fermata della versione di prima: rinomine e current fatti, l'attuale NON si avvia
	// (revisione della 214b, BASSA 4): «fallito» subito, database e current dell'attuale, senza «rientro-in-corso», che le
	// permetterebbe di partire (slice 274).
	t.Run("fermata della versione di prima", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.a.servizio = servizioRientro{servizioFinto{p.prova}, &p.fermate, 3}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro fatto, attuale non avviata per il segnale")
		if !slices.Equal(*p.esiti, []string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoDatiInMovimento,
			aggiorna.EsitoFallito}) {
			t.Fatalf("esiti %v", *p.esiti)
		}
		if p.corrente(t) != "1.3.0" {
			t.Fatal("current")
		}
		p.attualeAlSuoPosto(t)
		p.provatoInPrimaProvata(t)
		if got := senzaRipetizioni(p.chiamate); !slices.Equal(got[9:], []string{"ferma", "esito", "ferma", "scambia", "esito", "riaccendi"}) {
			t.Fatalf("chiamate dopo la fermata della versione di prima: %v", got)
		}
	})
	t.Run("controllo dell'attuale", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.a.salute = saluteConSegnaleSullAttuale{saluteRientro{p.prova, &p.attualeMuta}}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "interrotto da un segnale prima della fine del controllo della versione 1.3.0")
		if !slices.Equal(*p.esiti, []string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoDatiInMovimento,
			aggiorna.EsitoRientroInCorso, aggiorna.EsitoFallito}) {
			t.Fatalf("esiti %v", *p.esiti)
		}
		if p.corrente(t) != "1.3.0" {
			t.Fatal("current")
		}
		p.attualeAlSuoPosto(t)
		p.provatoInPrimaProvata(t)
		if got := senzaRipetizioni(p.chiamate); !slices.Equal(got[len(got)-3:], []string{"ferma", "esito", "riaccendi"}) {
			t.Fatalf("attuale non fermata: %v", got)
		}
	})
}

// saluteConSegnaleSullAttuale: alla prima prova dell'attuale arriva un SIGTERM.
type saluteConSegnaleSullAttuale struct{ saluteRientro }

func (s saluteConSegnaleSullAttuale) Prova(ctx context.Context) error {
	if c, err := aggiorna.Corrente(s.p.a.radice); err == nil && c.String() == "1.3.0" && s.p.segnaleIn != "fatto" {
		s.p.segnaleIn = "salute"
		err := s.saluteRientro.Prova(ctx)
		s.p.segnaleIn = "fatto"
		return err
	}
	return s.saluteRientro.Prova(ctx)
}

// Esito non scritto: il «dati-in-movimento» del rientro → niente rientro, «fallito» come oggi; «rientro-in-corso» → database
// e current già dell'attuale, che non si avvia: «fallito» che lo dice, o «dati-in-movimento» se non si scrive neanche lui;
// «rientrato» → l'esito resta «rientro-in-corso» con l'errore, l'attuale resta avviata.
func TestRientroEsitoNonScritto(t *testing.T) {
	t.Run(aggiorna.EsitoDatiInMovimento, func(t *testing.T) {
		p := nuovaProvaRientro(t)
		vero := p.a.registra
		p.a.registra = func(file string, sc aggiorna.Scambio) error {
			if sc.Esito == aggiorna.EsitoDatiInMovimento && p.corrente(t) == "1.0.0" {
				return errFinto
			}
			return vero(file, sc)
		}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
		p.statoDiPrimaConIlProvato(t)
		if got := senzaRipetizioni(p.chiamate); slices.Contains(got[10:], "scambia") {
			t.Fatalf("rientro senza esito: %v", got)
		}
	})
	for _, resta := range []string{aggiorna.EsitoFallito, aggiorna.EsitoDatiInMovimento} {
		t.Run(aggiorna.EsitoRientroInCorso+", resta "+resta, func(t *testing.T) {
			p := nuovaProvaRientro(t)
			vero := p.a.registra
			p.a.registra = func(file string, sc aggiorna.Scambio) error {
				if sc.Esito == aggiorna.EsitoRientroInCorso ||
					resta == aggiorna.EsitoDatiInMovimento && sc.Esito == aggiorna.EsitoFallito {
					return errFinto
				}
				return vero(file, sc)
			}
			esito, err := p.a.esegui(context.Background())
			if esito != aggiorna.EsitoFallito || !strings.Contains(err.Error(), errFinto.Error()) || !strings.Contains(err.Error(), aggiorna.NotaAttualeAlSuoPosto) ||
				!strings.Contains(err.Error(), "l'esito del rientro non si è scritto: attuale non avviata") {
				t.Fatalf("%q %v", esito, err)
			}
			if u := p.datiNuoviECartella(t); u.Esito != resta {
				t.Fatalf("stato %+v", u)
			}
			if p.corrente(t) != "1.3.0" {
				t.Fatal("current")
			}
			p.attualeAlSuoPosto(t)
			p.provatoInPrimaProvata(t)
			if got := senzaRipetizioni(p.chiamate); slices.Contains(got[10:], "avvia") {
				t.Fatalf("attuale avviata: %v", got)
			}
		})
	}
	t.Run(aggiorna.EsitoRientrato, func(t *testing.T) {
		p := nuovaProvaRientro(t)
		vero := p.a.registra
		p.a.registra = func(file string, sc aggiorna.Scambio) error {
			if sc.Esito == aggiorna.EsitoRientrato {
				return errFinto
			}
			return vero(file, sc)
		}
		esito, err := p.a.esegui(context.Background())
		if esito != aggiorna.EsitoRientroInCorso || !errors.Is(err, errFinto) {
			t.Fatalf("esito %q %v", esito, err)
		}
		if s, _ := p.stato(t); s.UltimoScambio.Esito != aggiorna.EsitoRientroInCorso {
			t.Fatalf("stato %+v", s)
		}
		if got := senzaRipetizioni(p.chiamate); got[len(got)-1] != "binario" {
			t.Fatalf("attuale fermata: %v", got)
		}
		p.attualeAlSuoPosto(t)
	})
}

// Dopo «rientrato» la copia non c'è più in scambio-prima/<rif> e una nuova richiesta di torna-indietro con lo stesso
// riferimento si rifiuta prima di toccare il servizio, con un messaggio che lo dice (anche con «rientro-in-corso»).
// Il rifiuto NON scrive niente in stato.json (D-225, decisione 3): «rientrato» resta, byte per byte, con il suo
// riferimento, perché l'eccezione di serve per l'attuale dipende da lui.
func TestRientroRiprovaRifiutata(t *testing.T) {
	riprova := func(t *testing.T, p *provaRientro, testo string) {
		t.Helper()
		prima, err := os.ReadFile(p.a.fileStato)
		if err != nil {
			t.Fatal(err)
		}
		p.chiamate = nil
		p.idNuovo(t)
		p.richiediTorna(t, "1.0.0", idRiferimento)
		esito, err := p.a.esegui(context.Background())
		if esito != "" || err == nil || !strings.Contains(err.Error(), testo) ||
			!strings.Contains(err.Error(), "serve chi ti aiuta con GestRip") || !strings.Contains(err.Error(), "stato non scritto") {
			t.Fatalf("riprova: %q %v", esito, err)
		}
		p.ultimoRifiuto = err.Error()
		if dopo, err := os.ReadFile(p.a.fileStato); err != nil || !bytes.Equal(prima, dopo) {
			t.Fatalf("stato.json cambiato dal rifiuto:\nprima %s\ndopo  %s (%v)", prima, dopo, err)
		}
		p.nessunServizio(t)
		if slices.Contains(p.chiamate, "esito") || slices.Contains(p.chiamate, "versione "+CapacitaTornaIndietro) {
			t.Fatalf("chiamate %v", p.chiamate)
		}
		p.richiestaTolta(t)
	}
	p := nuovaProvaRientro(t)
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRientrato, esito, err, "prima-provata")
	p.copiaVuota(t)
	riprova(t, p, testoDelRientro[aggiorna.EsitoRientrato])
	if s, _ := p.stato(t); !strings.Contains(p.ultimoRifiuto, filepath.Join(s.UltimoScambio.DatiNuovi, CartellaPrimaProvata)) {
		t.Fatalf("rifiuto senza prima-provata: %q", p.ultimoRifiuto)
	}
	p.attualeAlSuoPosto(t)
	if s, _ := p.stato(t); s.UltimoScambio.Esito != aggiorna.EsitoRientrato || s.UltimoScambio.Riferimento != idRiferimento {
		t.Fatalf("stato %+v", s)
	}

	q := nuovaProvaRientro(t)
	if err := aggiorna.RegistraScambio(q.a.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRientroInCorso,
		Id: "11111111111111111111111111111111", Da: "1.3.0", A: "1.0.0", Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC),
		Riferimento: idRiferimento, DatiNuovi: "/var/lib/gestrip/messi-da-parte/x"}); err != nil {
		t.Fatal(err)
	}
	riprova(t, q, testoDelRientro[aggiorna.EsitoRientroInCorso])
}

// Vicini sostituiti (revisione della 214b, decisione 6): un -wal del database dell'attuale messo da parte che non è
// più quello spostato dal torna-indietro, o un -wal del provato sostituito fra il controllo e la sua rinomina → niente
// rientro (o rinomine disfatte), «fallito» come oggi.
func TestRientroViciniSostituiti(t *testing.T) {
	t.Run("vicino dell'attuale", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.a.salute = saluteCheSostituisce{saluteRientro{p.prova, &p.attualeMuta},
			filepath.Join(p.a.cartellaDati, cartellaMessaAtteso, NomeDatabase+"-wal"), new(bool)}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
		if _, err := os.Lstat(filepath.Join(p.a.cartellaDati, provataAttesa)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("prima-provata creata: %v", err)
		}
		p.statoDiPrimaConIlProvato(t)
	})
	t.Run("vicino dell'attuale in più", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		if err := os.Remove(filepath.Join(p.a.cartellaDati, NomeDatabase+"-journal")); err != nil {
			t.Fatal(err)
		}
		p.a.salute = saluteCheAggiunge{saluteRientro{p.prova, &p.attualeMuta},
			filepath.Join(p.a.cartellaDati, cartellaMessaAtteso, NomeDatabase+"-journal"), new(bool)}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
		p.statoDiPrimaConIlProvato(t)
	})
	t.Run("vicino del provato fra controllo e rinomina", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		d := p.a.cartellaDati
		fatto := false
		p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
			if p.nelRientro && !fatto && da == NomeDatabase+"-wal" && percorsoDi(t, dfdDa) == d {
				fatto = true
				f := filepath.Join(d, NomeDatabase+"-wal")
				if err := os.WriteFile(f+".nuovo", []byte(walProvato), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(f+".nuovo", f); err != nil {
					t.Fatal(err)
				}
			}
			return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
		}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
		if !fatto {
			t.Fatal("sostituzione non fatta")
		}
		p.statoDiPrimaConIlProvato(t)
	})
}

// saluteCheAggiunge: alla prima prova crea il file (un vicino che prima non c'era).
type saluteCheAggiunge struct {
	saluteRientro
	file  string
	fatto *bool
}

func (s saluteCheAggiunge) Prova(ctx context.Context) error {
	if !*s.fatto {
		*s.fatto = true
		if err := os.WriteFile(s.file, []byte("in più"), 0o600); err != nil {
			return err
		}
	}
	return s.saluteRientro.Prova(ctx)
}

// Le prove qui sotto vengono dalle mutazioni della 214b: ognuna chiude un buco che un mutante sopravvissuto aveva
// mostrato.

// saluteCheRispondeAlSegnale: alla prima prova dell'attuale arriva un SIGTERM, la prova aspetta che il contesto si
// chiuda (al più 5 secondi) e poi dice che l'attuale risponde lo stesso.
type saluteCheRispondeAlSegnale struct {
	saluteRientro
	fatto, annullato *bool
}

func (s saluteCheRispondeAlSegnale) Prova(ctx context.Context) error {
	if c, err := aggiorna.Corrente(s.p.a.radice); err == nil && c.String() == "1.3.0" && !*s.fatto {
		*s.fatto = true
		if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			*s.annullato = true
		case <-time.After(5 * time.Second):
		}
		return nil
	}
	return s.saluteRientro.Prova(ctx)
}

// servizioCheGuardaIlContesto: ricorda se una fermata o un avvio dopo «rientro-in-corso» ha avuto un contesto già
// chiuso (dal SIGTERM): non deve succedere, i passi del rientro usano context.WithoutCancel.
type servizioCheGuardaIlContesto struct {
	Servizio
	p      *provaRientro
	chiuso *[]string
}

func (s servizioCheGuardaIlContesto) Ferma(ctx context.Context) error {
	if s.p.nelRientro && ctx.Err() != nil {
		*s.chiuso = append(*s.chiuso, "ferma")
	}
	return s.Servizio.Ferma(ctx)
}

func (s servizioCheGuardaIlContesto) Avvia(ctx context.Context) error {
	if s.p.nelRientro && ctx.Err() != nil {
		*s.chiuso = append(*s.chiuso, "avvia")
	}
	return s.Servizio.Avvia(ctx)
}

// Un segnale durante il controllo dell'attuale anche se l'attuale risponde: il controllo si tronca (il contesto
// del controllo si chiude), «fallito» per il segnale e non «rientrato», e la fermata dell'attuale non riceve il
// contesto chiuso.
func TestRientroSegnaleConLAttualeCheRisponde(t *testing.T) {
	p := nuovaProvaRientro(t)
	var fatto, annullato bool
	p.a.salute = saluteCheRispondeAlSegnale{saluteRientro{p.prova, &p.attualeMuta}, &fatto, &annullato}
	var chiuso []string
	p.a.servizio = servizioCheGuardaIlContesto{p.a.servizio, p, &chiuso}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "interrotto da un segnale prima della fine del controllo della versione 1.3.0")
	if !fatto || !annullato {
		t.Fatalf("segnale %v, contesto del controllo chiuso %v", fatto, annullato)
	}
	if len(chiuso) > 0 {
		t.Fatalf("passi del rientro con il contesto chiuso dal segnale: %v", chiuso)
	}
	if got := senzaRipetizioni(p.chiamate); !slices.Equal(got[len(got)-3:], []string{"ferma", "esito", "riaccendi"}) {
		t.Fatalf("attuale non fermata: %v", got)
	}
}

// Gli errori del rientro portano con sé la causa: perché la versione di prima non rispondeva e, con il segnale,
// context.Canceled.
func TestRientroErroriConLaCausa(t *testing.T) {
	p := nuovaProvaRientro(t)
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRientrato, esito, err, "prima-provata")
	if !strings.Contains(err.Error(), "503 della versione di prima") {
		t.Fatalf("errore senza la causa: %v", err)
	}
	q := nuovaProvaRientro(t)
	q.a.servizio = servizioRientro{servizioFinto{q.prova}, &q.fermate, 3}
	esito, err = q.a.esegui(context.Background())
	q.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro fatto, attuale non avviata per il segnale")
	if !strings.Contains(err.Error(), context.Canceled.Error()) {
		t.Fatalf("errore senza context.Canceled: %v", err)
	}
}

// I messaggi dei rami del rientro: dove sta il database provato quando l'attuale non risponde, la nota di Scambia
// fallito dopo lo scambio anche nei «fallito» (attuale muta, segnale durante la fermata), le voci saltate dei media
// con il database al suo posto ma non durevole, il motivo del «fallito» con le rinomine mai iniziate.
func TestRientroMessaggi(t *testing.T) {
	scambiaConErroreDopo := func(p *provaRientro) {
		p.a.scambia = func(radice, v string) error {
			if err := aggiorna.Scambia(radice, v); err != nil {
				return err
			}
			if p.nelRientro {
				return fmt.Errorf("%w: %w", aggiorna.ErrCollegamentoVecchio, errFinto)
			}
			return nil
		}
	}
	t.Run("attuale muta", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.attualeMuta = true
		scambiaConErroreDopo(p)
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "current scambiato ma con un errore")
		if u := p.datiNuoviECartella(t); !strings.Contains(u.Messaggio, filepath.Join(p.a.cartellaDati, provataAttesa)) {
			t.Fatalf("messaggio senza prima-provata: %q", u.Messaggio)
		}
	})
	t.Run("segnale durante la fermata", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.a.servizio = servizioRientro{servizioFinto{p.prova}, &p.fermate, 3}
		scambiaConErroreDopo(p)
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "current scambiato ma con un errore")
	})
	t.Run("saltati con fsync rotto", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		if err := os.Symlink("/etc/passwd", filepath.Join(p.media(), "aa", "collegamento")); err != nil {
			t.Fatal(err)
		}
		p.a.fsyncCartella = func(fd int) error {
			if p.nelRientro && percorsoDi(t, fd) == p.a.cartellaDati {
				return errFinto
			}
			return fsyncDescrittore(fd)
		}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "non reso durevole")
		if u := p.datiNuoviECartella(t); !strings.Contains(u.Messaggio, "1 voci dell'archivio media saltate") {
			t.Fatalf("messaggio senza le voci saltate: %q", u.Messaggio)
		}
	})
	t.Run("rinomine mai iniziate", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		p.a.salute = saluteCheSostituisce{saluteRientro{p.prova, &p.attualeMuta}, filepath.Join(p.a.cartellaDati, NomeDatabase), new(bool)}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "(cartella dei dati lasciata com'era)")
	})
	t.Run("esito del rientro non scritto", func(t *testing.T) {
		p := nuovaProvaRientro(t)
		vero := p.a.registra
		p.a.registra = func(file string, sc aggiorna.Scambio) error {
			if sc.Esito == aggiorna.EsitoDatiInMovimento && p.corrente(t) == "1.0.0" {
				return errFinto
			}
			return vero(file, sc)
		}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "(inizio dello spostamento dei dati non scritto in modo sicuro nello stato)")
	})
}

// Il disfa delle rinomine del rientro rese durevoli: con l'fsync della cartella dei dati rotto dopo il disfa il
// «fallito» dice «non riuscito a metà» (la cartella dei dati non si sa com'è sul disco); senza rinomine fatte non c'è
// niente da rendere durevole e il «fallito» resta «non fatto».
func TestRientroDisfaNonDurevole(t *testing.T) {
	for _, c := range []struct {
		cadeAl int
		dice   string
	}{{4, "rinomine disfatte ma non rese durevoli"}, {1, "rientro alla versione 1.3.0 non fatto"}} {
		p := nuovaProvaRientro(t)
		n := 0
		p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
			if p.nelRientro {
				n++
				if n == c.cadeAl {
					return errFinto
				}
			}
			return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
		}
		p.a.fsyncCartella = func(fd int) error {
			if p.nelRientro && percorsoDi(t, fd) == p.a.cartellaDati {
				return errFinto
			}
			return fsyncDescrittore(fd)
		}
		esito, err := p.a.esegui(context.Background())
		p.esitoCon(t, aggiorna.EsitoFallito, esito, err, c.dice)
		if c.cadeAl == 4 && !strings.Contains(err.Error(), "non riuscito a metà") {
			t.Fatalf("disfa non durevole senza «non riuscito a metà»: %v", err)
		}
	}
}

// Gli fsync del rientro: la cartella messa da parte dopo la creazione di prima-provata e prima di ogni rinomina, poi
// dopo le rinomine tutte e tre le cartelle (dati, messa da parte, prima-provata).
func TestRientroFsync(t *testing.T) {
	p := nuovaProvaRientro(t)
	var eventi []string
	p.a.fsyncCartella = func(fd int) error {
		if p.nelRientro {
			eventi = append(eventi, "fsync "+percorsoDi(t, fd))
		}
		return fsyncDescrittore(fd)
	}
	p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
		if p.nelRientro {
			eventi = append(eventi, "rinomina")
		}
		return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRientrato, esito, err, "prima-provata")
	d := p.a.cartellaDati
	messa, provata := filepath.Join(d, cartellaMessaAtteso), filepath.Join(d, provataAttesa)
	prima := slices.Index(eventi, "rinomina")
	if prima < 0 || !slices.Contains(eventi[:prima], "fsync "+messa) {
		t.Fatalf("cartella messa da parte non resa durevole prima delle rinomine: %v", eventi)
	}
	dopo := eventi[len(eventi)-3:]
	for _, c := range []string{d, messa, provata} {
		if !slices.Contains(dopo, "fsync "+c) {
			t.Fatalf("%s non reso durevole dopo le rinomine: %v", c, eventi)
		}
	}
}

// I controlli di rimettiLAttuale, uno per uno, con fstat che dopo «rientro-in-corso» dice qualcosa di diverso su un
// file o una cartella (alla chiamata numero alla per quel percorso, 0 = tutte): ognuno deve fermare il rientro
// («non fatto», stato come oggi) e, se è un controllo di prima delle rinomine, prima-provata non si crea nemmeno.
func TestRientroControlliDiFstat(t *testing.T) {
	cambiaDev := func(st *statoFile) error { st.Dev ^= 1; return nil }
	cambiaIno := func(st *statoFile) error { st.Ino ^= 1; return nil }
	for _, c := range []struct {
		nome      string
		percorso  string // relativo alla cartella dei dati; "." è la cartella dei dati
		alla      int
		cambia    func(st *statoFile) error
		creaProva bool // prima-provata creata anche dall'originale (controllo dopo la creazione)
	}{
		{"cartella dei dati illeggibile", ".", 0, func(*statoFile) error { return errFinto }, false},
		{"cartella messa da parte illeggibile", cartellaMessaAtteso, 0, func(*statoFile) error { return errFinto }, false},
		{"cartella messa da parte con un altro dispositivo", cartellaMessaAtteso, 0, cambiaDev, false},
		{"cartella messa da parte con un altro inode", cartellaMessaAtteso, 0, cambiaIno, false},
		{"copia rimessa con un altro dispositivo", NomeDatabase, 0, cambiaDev, false},
		{"copia rimessa scrivibile dal gruppo", NomeDatabase, 0, func(st *statoFile) error { st.Mode |= 0o020; return nil }, false},
		{"database dell'attuale con un altro dispositivo", filepath.Join(cartellaMessaAtteso, NomeDatabase), 1, cambiaDev, false},
		{"database dell'attuale con un altro inode", filepath.Join(cartellaMessaAtteso, NomeDatabase), 1, cambiaIno, false},
		{"vicino dell'attuale con un altro dispositivo", filepath.Join(cartellaMessaAtteso, NomeDatabase+"-wal"), 0, cambiaDev, false},
		{"vicino del provato con un altro dispositivo", NomeDatabase + "-wal", 0, cambiaDev, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaRientro(t)
			d := p.a.cartellaDati
			bersaglio := filepath.Join(d, c.percorso)
			n := 0
			vero := p.a.fstat
			p.a.fstat = func(fd int, st *statoFile) error {
				if err := vero(fd, st); err != nil || !p.nelRientro || percorsoDi(t, fd) != bersaglio {
					return err
				}
				n++
				if c.alla == 0 || n == c.alla {
					return c.cambia(st)
				}
				return nil
			}
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
			p.statoDiPrimaConIlProvato(t)
			if n == 0 {
				t.Fatal("fstat del bersaglio mai chiamato")
			}
			if _, errP := os.Lstat(filepath.Join(d, provataAttesa)); !c.creaProva && !errors.Is(errP, fs.ErrNotExist) {
				t.Fatalf("prima-provata creata: %v", errP)
			}
			if strings.Contains(c.nome, "illeggibile") && !strings.Contains(err.Error(), errFinto.Error()) {
				t.Fatalf("errore senza la causa: %v", err)
			}
		})
	}
}

// prima-provata c'è già (creata da qualcun altro durante il controllo della versione di prima): niente rientro,
// «non fatto», current resta sulla versione di prima.
func TestRientroPrimaProvataGiàCè(t *testing.T) {
	p := nuovaProvaRientro(t)
	vero := p.a.registra
	p.a.registra = func(file string, sc aggiorna.Scambio) error {
		if sc.Esito == aggiorna.EsitoDatiInMovimento && p.corrente(t) == "1.0.0" {
			if err := os.Mkdir(filepath.Join(p.a.cartellaDati, provataAttesa), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		return vero(file, sc)
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rientro alla versione 1.3.0 non fatto")
	p.statoDiPrimaConIlProvato(t)
}

// Il rifiuto della riprova riguarda solo il rientro con lo stesso riferimento: un «rientrato» di un altro
// aggiornamento non dà il messaggio del rientro.
func TestRientroDiUnAltroRiferimento(t *testing.T) {
	p := nuovaProvaRientro(t)
	if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRientrato,
		Id: "11111111111111111111111111111111", Da: "1.3.0", A: "1.0.0", Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC),
		Riferimento: "22222222222222222222222222222222", DatiNuovi: "/var/lib/gestrip/messi-da-parte/x"}); err != nil {
		t.Fatal(err)
	}
	_, err := p.a.esegui(context.Background())
	if err != nil && strings.Contains(err.Error(), "è già tornato alla versione attuale") {
		t.Fatalf("rientro di un altro riferimento preso per questo: %v", err)
	}
}
