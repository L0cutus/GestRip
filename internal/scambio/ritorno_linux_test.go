package scambio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Ritorno automatico (slice 212, D-222): la nuova non risponde → si ferma, il database di adesso (con -wal e -shm) va
// da parte con una rinomina, la copia di prima torna al suo posto, current torna alla vecchia, «ritornato» scritto
// prima di avviare la vecchia, che deve rispondere come la nuova (stesso controllo, binario vecchio).

// dopoAtteso è il nome dei dati della nuova messi da parte nel giro di prova (ora finta 2026-12-19 02:30 UTC).
const dopoAtteso = NomeDatabase + ".dopo-" + idDiProva + "-20261219T023000Z"

// leggi dà il contenuto di un file della cartella dei dati ("" se non c'è).
func (p *prova) leggi(t *testing.T, nome string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p.a.cartellaDati, nome))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (p *prova) copiaDiPrima() string {
	return filepath.Join(CartellaCopie, idDiProva, NomeDatabase)
}

// databaseIntatto: il database della nuova è dove stava, niente messo da parte, la copia di prima ancora nella sua
// cartella.
func (p *prova) databaseIntatto(t *testing.T) {
	t.Helper()
	if p.leggi(t, NomeDatabase) != contenutoNuovo || p.leggi(t, NomeDatabase+"-wal") != walNuovo ||
		p.leggi(t, dopoAtteso) != "" || p.leggi(t, dopoAtteso+"-wal") != "" {
		t.Fatalf("database toccato: %q %q %q", p.leggi(t, NomeDatabase), p.leggi(t, NomeDatabase+"-wal"), p.leggi(t, dopoAtteso))
	}
}

var giroFinoAlBinario = []string{"verifica", "copia", "versione", "ferma", "copiadb", "cambio", "scambia", "prova", "avvia", "stato", "salute",
	"binario"}

// inventario: OPS-20
func TestRitornoRiuscito(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	// Lo -shm e un -journal ci sono anche loro: vanno da parte con gli altri.
	for _, v := range []string{"-shm", "-journal"} {
		if err := os.WriteFile(filepath.Join(p.a.cartellaDati, NomeDatabase+v), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	esiti := p.registraEsiti()
	p.erroriUnaVolta["binario"] = errFinto // la nuova risponde, ma il processo non è il binario nuovo
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRitornato, esito, err, "i dati della versione nuova sono in "+filepath.Join(p.a.cartellaDati, dopoAtteso))
	// «dati-in-movimento» e una seconda fermata prima di spostare i dati, «ritorno-in-corso» prima di avviare la vecchia, «ritornato» solo dopo che ha risposto.
	p.chiamateUguali(t, append(slices.Clone(giroFinoAlBinario), "ferma", "esito", "ferma", "scambia", "esito", "avvia", "stato",
		"salute", "binario", "esito")...)
	if !slices.Equal(*esiti, []string{aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso, aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso,
		aggiorna.EsitoRitornato}) {
		t.Fatalf("esiti %v", *esiti)
	}
	if p.leggi(t, NomeDatabase+"-journal") != "" || p.leggi(t, dopoAtteso+"-journal") != "-journal" {
		t.Fatal("-journal della nuova non messo da parte")
	}
	if v := p.corrente(t); v != "1.0.0" {
		t.Fatalf("current su %s", v)
	}
	if p.leggi(t, NomeDatabase) != contenutoDiPrima || p.leggi(t, NomeDatabase+"-wal") != "" || p.leggi(t, NomeDatabase+"-shm") != "" {
		t.Fatal("database di prima non rimesso")
	}
	if p.leggi(t, dopoAtteso) != contenutoNuovo || p.leggi(t, dopoAtteso+"-wal") != walNuovo || p.leggi(t, dopoAtteso+"-shm") != "-shm" {
		t.Fatal("dati della nuova non messi da parte")
	}
	if p.leggi(t, p.copiaDiPrima()) != "" {
		t.Fatal("la copia è ancora nella sua cartella")
	}
	if st, err := os.Lstat(filepath.Join(p.a.cartellaDati, NomeDatabase)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("database rimesso: %v %v", st, err)
	}
	// La versione nuova è diventata corrente una volta: resta installata; il massimo non cambia.
	s, _ := p.stato(t)
	if !slices.Contains(p.versioniInstallate(t), "1.3.0") || s.Massimo != "" || s.UltimoScambio.Da != "1.0.0" || s.UltimoScambio.A != "1.3.0" {
		t.Fatalf("releases %v, stato %+v", p.versioniInstallate(t), s)
	}
	if !strings.Contains(s.UltimoScambio.Messaggio, "login") || s.UltimoScambio.DatiNuovi != filepath.Join(p.a.cartellaDati, dopoAtteso) {
		t.Fatalf("messaggio o dati nuovi: %+v", s.UltimoScambio)
	}
}

// registraEsiti tiene la sequenza degli esiti registrati.
func (p *prova) registraEsiti() *[]string {
	var esiti []string
	vero := p.a.registra
	p.a.registra = func(file string, sc aggiorna.Scambio) error {
		esiti = append(esiti, sc.Esito)
		return vero(file, sc)
	}
	return &esiti
}

// inventario: OPS-20
// La vecchia non risponde neanche dopo il ritorno: si ferma, «fallito» al posto di «ritornato»; il database di prima
// e current sulla vecchia restano (la vecchia sui suoi dati), i dati della nuova restano da parte.
func TestRitornoVecchiaNonRisponde(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.errori["salute"] = errFinto
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "la versione di prima non risponde")
	if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, append(slices.Clone(giroFinoAlBinario[:11]), "ferma", "esito", "ferma",
		"scambia", "esito", "avvia", "stato", "salute", "ferma", "esito", "riaccendi")) {
		t.Fatalf("chiamate %v", got)
	}
	if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima || p.leggi(t, dopoAtteso) != contenutoNuovo {
		t.Fatal("stato dopo il ritorno")
	}
	s, _ := p.stato(t)
	if !strings.Contains(s.UltimoScambio.Messaggio, dopoAtteso) || s.UltimoScambio.DatiNuovi != filepath.Join(p.a.cartellaDati, dopoAtteso) {
		t.Fatalf("esito senza i dati messi da parte: %+v", s.UltimoScambio)
	}
}

// Spazio insufficiente per la copia (o non misurabile): rifiuto prima della fermata, servizio mai toccato.
func TestSpazioInsufficiente(t *testing.T) {
	for _, nome := range []string{"poco", "errore"} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			if nome == "poco" {
				p.libero = uint64(len(contenutoNuovo) + len(walNuovo))
			} else {
				p.errori["spazio"] = errFinto
			}
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, "spazio")
			p.nessunServizio(t)
			p.chiamateUguali(t, "verifica", "copia", "versione", "togli", "esito")
			p.databaseIntatto(t)
		})
	}
}

// Una rinomina che fallisce a metà del ritorno: si disfano quelle fatte, il database della nuova torna com'era,
// current resta sulla nuova, servizio fermo, «fallito».
func TestRitornoRinominaAMeta(t *testing.T) {
	for _, n := range []int{1, 2, 3} { // 1: il database; 2: il -wal; 3: la copia al posto del database
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			if err := os.WriteFile(filepath.Join(p.a.cartellaDati, NomeDatabase+"-shm"), []byte("shm"), 0o600); err != nil {
				t.Fatal(err)
			}
			p.erroriUnaVolta["binario"] = errFinto
			vera, chiamata := p.a.rinominaIn, 0
			p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
				chiamata++
				if chiamata == n {
					return errFinto
				}
				return vera(dfdDa, da, dfdA, a)
			}
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, "ritorno non riuscito")
			if !slices.Equal(p.chiamate, append(slices.Clone(giroFinoAlBinario), "ferma", "esito", "ferma", "esito", "riaccendi")) {
				t.Fatalf("chiamate %v", p.chiamate)
			}
			if p.corrente(t) != "1.3.0" {
				t.Fatal("current")
			}
			p.databaseIntatto(t)
			if p.leggi(t, NomeDatabase+"-shm") != "shm" || p.leggi(t, p.copiaDiPrima()) != contenutoDiPrima {
				t.Fatal("-shm o copia di prima persi")
			}
			if s, _ := p.stato(t); s.UltimoScambio.DatiNuovi != "" {
				t.Fatalf("dati nuovi con le rinomine disfatte: %+v", s.UltimoScambio)
			}
		})
	}
}

// inventario: OPS-20
// La copia si fa sempre, anche in un giro riuscito (l'aiutante non sa se la nuova migrerà): resta in
// scambio-prima/<id>, 0600, e il database non si tocca.
func TestCopiaSempreAncheNelGiroRiuscito(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
	if p.leggi(t, p.copiaDiPrima()) != contenutoDiPrima {
		t.Fatal("copia non fatta")
	}
	p.databaseIntatto(t)
	if strings.Contains(strings.Join(p.versioneV, " "), "sbagliat") {
		t.Fatalf("copia o versione con utente o binario sbagliati: %v", p.versioneV)
	}
}

// Collegamenti simbolici e copie sbagliate: mai seguiti, mai rinominati al posto del database.
func TestCollegamentiSimboliciNelRitorno(t *testing.T) {
	t.Run("database collegamento prima della fermata", func(t *testing.T) {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		db := filepath.Join(p.a.cartellaDati, NomeDatabase)
		if err := os.Rename(db, db+".vero"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(NomeDatabase+".vero", db); err != nil {
			t.Fatal(err)
		}
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "servizio non toccato")
		p.nessunServizio(t)
	})
	for _, caso := range []string{"collegamento", "leggibile da altri", "leggibile dal gruppo", "-wal collegamento"} {
		t.Run("copia "+caso, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.copiaFatta = func(percorso string) error {
				switch caso {
				case "collegamento":
					return os.Symlink(filepath.Join(p.a.cartellaDati, NomeDatabase), percorso)
				case "leggibile dal gruppo": // 0640: il controllo vuole niente per gruppo e altri, non solo la scrittura
					if err := os.WriteFile(percorso, []byte(contenutoDiPrima), 0o600); err != nil {
						return err
					}
					return os.Chmod(percorso, 0o640)
				case "-wal collegamento":
					if err := os.WriteFile(percorso, []byte(contenutoDiPrima), 0o600); err != nil {
						return err
					}
					return os.Symlink("/etc/passwd", percorso+"-wal")
				}
				if err := os.WriteFile(percorso, []byte(contenutoDiPrima), 0o600); err != nil {
					return err
				}
				return os.Chmod(percorso, 0o644)
			}
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "copia del database")
			if caso == "-wal collegamento" {
				if s, _ := p.stato(t); !strings.Contains(s.UltimoScambio.Messaggio, "accanto alla copia del database c'è un -wal che "+
					"non è un file normale") {
					t.Fatalf("messaggio %q", s.UltimoScambio.Messaggio)
				}
			}
			p.chiamateUguali(t, "verifica", "copia", "versione", "ferma", "copiadb", "togli", "esito", "avvia")
			p.databaseIntatto(t)
		})
	}
	for _, nome := range []string{NomeDatabase, NomeDatabase + "-wal"} {
		t.Run(nome+" collegamento al momento del ritorno", func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.erroriUnaVolta["binario"] = errFinto
			vera := p.a.scambia
			p.a.scambia = func(radice, v string) error {
				if v == "1.3.0" { // la nuova, compromessa, mette un collegamento al posto del file
					f := filepath.Join(p.a.cartellaDati, nome)
					if err := os.Remove(f); err != nil {
						return err
					}
					if err := os.Symlink("/etc/passwd", f); err != nil {
						return err
					}
				}
				return vera(radice, v)
			}
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, "ritorno non riuscito")
			if p.corrente(t) != "1.3.0" || p.leggi(t, dopoAtteso) != "" || p.leggi(t, p.copiaDiPrima()) != contenutoDiPrima {
				t.Fatal("ritorno fatto con un collegamento")
			}
			if l, err := os.Readlink(filepath.Join(p.a.cartellaDati, nome)); err != nil || l != "/etc/passwd" {
				t.Fatalf("collegamento toccato: %q %v", l, err)
			}
		})
	}
}

// servizioConFermataRotta: la seconda fermata (quella della nuova, nel ritorno) non riesce.
type servizioConFermataRotta struct {
	servizioFinto
	n *int
}

func (s servizioConFermataRotta) Ferma(ctx context.Context) error {
	*s.n++
	if *s.n == 2 {
		s.p.chiamate = append(s.p.chiamate, "ferma")
		return errFinto
	}
	return s.servizioFinto.Ferma(ctx)
}

// La nuova non si ferma: niente ritorno, database e current non toccati.
func TestRitornoFermataDellaNuovaRotta(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.erroriUnaVolta["binario"] = errFinto
	n := 0
	p.a.servizio = servizioConFermataRotta{servizioFinto{p}, &n}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "database non toccato")
	if p.corrente(t) != "1.3.0" {
		t.Fatal("current")
	}
	p.databaseIntatto(t)
}

// Current che non torna alla vecchia: il database di prima è già al suo posto, lo si dice; servizio fermo.
func TestRitornoScambioRotto(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.erroriUnaVolta["binario"] = errFinto
	vera := p.a.scambia
	p.a.scambia = func(radice, v string) error {
		p.chiamate = append(p.chiamate, "scambia")
		if v == "1.0.0" {
			return errFinto
		}
		return vera(radice, v)
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "current non è tornato")
	if p.corrente(t) != "1.3.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima || p.leggi(t, dopoAtteso) != contenutoNuovo {
		t.Fatal("stato")
	}
	n := len(p.chiamate)
	if p.chiamate[n-1] != "riaccendi" || slices.Contains(p.chiamate[len(giroFinoAlBinario):], "avvia") {
		t.Fatalf("chiamate %v", p.chiamate)
	}
}

// Rinomine che non si disfano: i dati della nuova restano (in parte) da parte, e il loro percorso va nell'esito.
func TestRitornoDisfaNonRiesce(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.erroriUnaVolta["binario"] = errFinto
	vera, chiamata := p.a.rinominaIn, 0
	p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
		chiamata++
		if chiamata >= 2 { // il -wal non si sposta, e il database non torna indietro
			return errFinto
		}
		return vera(dfdDa, da, dfdA, a)
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "ritorno non riuscito a metà")
	s, _ := p.stato(t)
	dati := filepath.Join(p.a.cartellaDati, dopoAtteso)
	if s.UltimoScambio.DatiNuovi != dati || !strings.Contains(s.UltimoScambio.Messaggio, dati) || p.leggi(t, dopoAtteso) != contenutoNuovo {
		t.Fatalf("%+v", s.UltimoScambio)
	}
	if p.corrente(t) != "1.3.0" {
		t.Fatal("current")
	}
}

// fsync della cartella che non riesce dopo le rinomine: current non si tocca, l'esito dice dove sono i dati.
func TestRitornoFsyncNonRiesce(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.erroriUnaVolta["binario"] = errFinto
	p.a.fsyncCartella = func(fd int) error {
		if percorsoDi(t, fd) == p.a.cartellaRichiesta {
			return fsyncDescrittore(fd) // la richiesta tolta (slice 250): il guasto è dopo le rinomine
		}
		return errFinto
	}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "non reso durevole")
	s, _ := p.stato(t)
	if s.UltimoScambio.DatiNuovi != filepath.Join(p.a.cartellaDati, dopoAtteso) || p.corrente(t) != "1.3.0" ||
		p.leggi(t, NomeDatabase) != contenutoDiPrima {
		t.Fatalf("%+v", s.UltimoScambio)
	}
	if slices.Contains(p.chiamate[len(giroFinoAlBinario):], "scambia") {
		t.Fatalf("current toccato: %v", p.chiamate)
	}
}

// La copia cambiata fra il controllo (dopo averla fatta) e il ritorno: stesso contenuto su un altro file, o stesso
// file con un'altra dimensione. Niente ritorno, «fallito».
func TestRitornoCopiaCambiata(t *testing.T) {
	for _, caso := range []string{"altro file", "altra dimensione"} {
		t.Run(caso, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.erroriUnaVolta["binario"] = errFinto
			vera := p.a.scambia
			p.a.scambia = func(radice, v string) error {
				if v == "1.3.0" { // mentre gira la nuova
					c := filepath.Join(p.a.cartellaDati, p.copiaDiPrima())
					if caso == "altro file" {
						if err := os.WriteFile(c+".altro", []byte(contenutoDiPrima), 0o600); err != nil {
							return err
						}
						if err := os.Rename(c+".altro", c); err != nil {
							return err
						}
					} else {
						f, err := os.OpenFile(c, os.O_WRONLY|os.O_APPEND, 0)
						if err != nil {
							return err
						}
						_, err = f.WriteString(" e altro")
						if err := errors.Join(err, f.Close()); err != nil {
							return err
						}
					}
				}
				return vera(radice, v)
			}
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, "ritorno non riuscito")
			if !strings.Contains(err.Error(), "non è più quella controllata") || p.corrente(t) != "1.3.0" {
				t.Fatalf("%v", err)
			}
			p.databaseIntatto(t)
		})
	}
}

// servizioConSegnaleNelRitorno: alla seconda fermata (quella della nuova, nel ritorno) arriva un SIGTERM. Il ritorno
// deve andare avanti (passi non interrompibili fino all'avvio): se la fermata vedesse il contesto annullato, fallirebbe.
type servizioConSegnaleNelRitorno struct {
	servizioFinto
	n *int
}

func (s servizioConSegnaleNelRitorno) Ferma(ctx context.Context) error {
	*s.n++
	if *s.n != 2 {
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

func TestSegnaleDuranteIlRitorno(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.erroriUnaVolta["binario"] = errFinto
	n := 0
	p.a.servizio = servizioConSegnaleNelRitorno{servizioFinto{p}, &n}
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "interrotto da un segnale durante il controllo della versione di prima")
	if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
		t.Fatal("ritorno non fatto")
	}
	k := len(giroFinoAlBinario)
	if !slices.Equal(p.chiamate[k:k+6], []string{"ferma", "esito", "ferma", "scambia", "esito", "avvia"}) || !slices.Equal(p.chiamate[len(p.chiamate)-3:], []string{"ferma", "esito", "riaccendi"}) {
		t.Fatalf("chiamate %v", p.chiamate)
	}
	if s, _ := p.stato(t); s.UltimoScambio.DatiNuovi == "" {
		t.Fatal("dati nuovi persi")
	}
}
