package scambio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// gestrip torna-indietro, il lato dell'aiutante (slice 214, D-224): current 1.3.0 dopo l'aggiornamento riuscito
// idRiferimento da 1.0.0; si torna a 1.0.0 con la copia scambio-prima/<idRiferimento>/gestrip.db, il database di adesso
// e i collegamenti fissi dell'archivio media vanno in messi-da-parte/<AAAAMMGG-hhmmss>-<id>/.

// cartellaMessaAtteso è la cartella dei dati messi da parte nel giro di prova (ora finta 2026-12-19 02:30 UTC).
const cartellaMessaAtteso = CartellaMessiDaParte + "/20261219-023000-" + idDiProva

// I file dell'archivio media di prova, con le sottocartelle (relativi a media/).
var fileMedia = map[string]string{
	"f0":       "foto zero",
	"aa/bb/f1": "foto uno",
	"x/y/z/f2": "foto due",
	"x/f3":     "foto tre",
}

type provaTorna struct {
	*prova
	registro  *bytes.Buffer
	chown     []string // le cartelle passate a chown (percorso relativo alla cartella dei dati)
	collegati int
	// collegaKo: alla chiamata n (da 1) il collegamento fallisce con questo errore.
	collegaKo  int
	erroreLink error
}

// nuovaProvaTorna: releases/1.0.0 e 1.3.0, current su 1.3.0 (il programma), stato «riuscito» per idRiferimento da
// 1.0.0 a 1.3.0, la copia di prima, il database della nuova con il -wal, l'archivio media con sottocartelle, e la
// richiesta del torna-indietro.
func nuovaProvaTorna(t *testing.T) *provaTorna {
	t.Helper()
	p := &provaTorna{prova: nuovaProva(t), registro: &bytes.Buffer{}}
	a := p.a
	if err := os.MkdirAll(filepath.Join(a.radice, "releases", "1.3.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := aggiorna.Scambia(a.radice, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	a.programma = "1.3.0"
	if err := aggiorna.AggiornaMassimo(a.fileStato, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if err := aggiorna.RegistraScambio(a.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idRiferimento,
		Da: "1.0.0", A: "1.3.0", Quando: time.Date(2026, 12, 18, 22, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(a.cartellaDati, CartellaCopie, idRiferimento)
	if err := os.MkdirAll(copia, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(copia), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copia, NomeDatabase), []byte(contenutoDiPrima), 0o600); err != nil {
		t.Fatal(err)
	}
	for nome, c := range fileMedia {
		f := filepath.Join(a.cartellaDati, CartellaMedia, filepath.FromSlash(nome))
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.registro = p.registro
	a.chown = func(fd int, u Utente) error {
		if u != p.utente {
			return errors.New("chown a un utente sbagliato")
		}
		dove, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd))
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(a.cartellaDati, dove)
		p.chown = append(p.chown, rel)
		return nil
	}
	a.collega = func(dfdDa int, da string, dfdA int, nome string) error {
		p.collegati++
		if p.collegati == p.collegaKo {
			return p.erroreLink
		}
		return collegaSenzaSeguire(dfdDa, da, dfdA, nome)
	}
	a.copiaDB = copiaVietata{p.prova}
	p.richiediTorna(t, "1.0.0", idRiferimento)
	return p
}

// copiaVietata: nel torna-indietro la copia del database non si fa (c'è già quella dell'aggiornamento).
type copiaVietata struct{ p *prova }

func (c copiaVietata) Copia(context.Context, string, string, Utente) error {
	return c.p.passo("copia vietata")
}

func (p *provaTorna) richiediTorna(t *testing.T, ver, rif string) {
	t.Helper()
	b, err := CodificaRichiesta(Richiesta{Tipo: TipoTornaIndietro, Id: p.id, Versione: ver, Riferimento: rif})
	if err != nil {
		t.Fatal(err)
	}
	p.scriviRichiesta(t, b)
}

func (p *provaTorna) messa(nome string) string { return filepath.Join(cartellaMessaAtteso, nome) }

// vocMedia è quello che si guarda di ogni voce dell'archivio media prima e dopo: niente deve cambiare.
type vocMedia struct {
	tipo     fs.FileMode
	perm     fs.FileMode
	dim      int64
	mtime    time.Time
	ino, dev uint64
	uid      uint32
}

// fotoMedia è l'elenco intero dell'archivio media (senza seguire collegamenti) con tipo, permessi, dimensione, mtime,
// inode e proprietario di ogni voce.
func fotoMedia(t *testing.T, dir string) map[string]vocMedia {
	t.Helper()
	foto := map[string]vocMedia{}
	err := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		st := fi.Sys().(*syscall.Stat_t)
		rel, _ := filepath.Rel(dir, p)
		foto[rel] = vocMedia{tipo: fi.Mode().Type(), perm: fi.Mode().Perm(), dim: fi.Size(), mtime: fi.ModTime(), ino: st.Ino,
			dev: st.Dev, uid: st.Uid}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return foto
}

func (p *provaTorna) media() string { return filepath.Join(p.a.cartellaDati, CartellaMedia) }

// mediaUguale: l'archivio media è com'era (elenco, dimensioni, mtime, inode).
func mediaUguale(t *testing.T, prima, dopo map[string]vocMedia) {
	t.Helper()
	if !maps.Equal(prima, dopo) {
		t.Fatalf("l'archivio media è cambiato:\nprima %v\ndopo  %v", prima, dopo)
	}
}

// niente toccato: database della nuova al suo posto, copia nella sua cartella, current sulla nuova, niente messo da
// parte.
func (p *provaTorna) nienteToccato(t *testing.T) {
	t.Helper()
	if p.leggi(t, NomeDatabase) != contenutoNuovo || p.leggi(t, NomeDatabase+"-wal") != walNuovo ||
		p.leggi(t, filepath.Join(CartellaCopie, idRiferimento, NomeDatabase)) != contenutoDiPrima || p.corrente(t) != "1.3.0" {
		t.Fatalf("toccato: db %q copia %q current %s", p.leggi(t, NomeDatabase),
			p.leggi(t, filepath.Join(CartellaCopie, idRiferimento, NomeDatabase)), p.corrente(t))
	}
}

func (p *provaTorna) nienteMessoDaParte(t *testing.T) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(p.a.cartellaDati, cartellaMessaAtteso)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("cartella messa da parte creata: %v", err)
	}
}

var giroTornaFinoAlBinario = []string{"versione " + CapacitaTornaIndietro, "ferma", "esito", "ferma", "scambia", "esito", "avvia", "stato",
	"salute", "binario"}

// inventario: OPS-21
// Il giro buono, con -wal, -shm e -journal accanto al database e un archivio media con sottocartelle, un collegamento
// simbolico e una FIFO (saltati e scritti nel registro): database di prima al suo posto, il database di adesso e i
// suoi vicini messi da parte, i media collegati (stessi inode), current sulla versione di prima, «ritorno-in-corso»
// prima dell'avvio e «ritornato» dopo il controllo; l'archivio media non cambia.
func TestTornaIndietroRiuscito(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := p.a.cartellaDati
	for _, v := range []string{"-shm", "-journal"} {
		if err := os.WriteFile(filepath.Join(d, NomeDatabase+v), []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(p.media(), "aa", "collegamento")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../x", filepath.Join(p.media(), "aa", "cartella-collegata")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(p.media(), "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	prima := fotoMedia(t, p.media())
	esiti := p.registraEsiti()
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("esito %q %v", esito, err)
	}
	p.chiamateUguali(t, append(slices.Clone(giroTornaFinoAlBinario), "esito")...)
	if !slices.Equal(*esiti, []string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato}) {
		t.Fatalf("esiti %v", *esiti)
	}
	if p.versioneV[0] != binarioDi(p.a.radice, "1.0.0")+" 1.0.0 "+CapacitaTornaIndietro {
		t.Fatalf("controllo della versione %v", p.versioneV)
	}
	if v := p.corrente(t); v != "1.0.0" {
		t.Fatalf("current su %s", v)
	}
	if p.leggi(t, NomeDatabase) != contenutoDiPrima || p.leggi(t, NomeDatabase+"-wal") != "" || p.leggi(t, NomeDatabase+"-shm") != "" ||
		p.leggi(t, NomeDatabase+"-journal") != "" {
		t.Fatal("database di prima non rimesso da solo")
	}
	if p.leggi(t, p.messa(NomeDatabase)) != contenutoNuovo || p.leggi(t, p.messa(NomeDatabase+"-wal")) != walNuovo ||
		p.leggi(t, p.messa(NomeDatabase+"-shm")) != "-shm" || p.leggi(t, p.messa(NomeDatabase+"-journal")) != "-journal" {
		t.Fatal("database attuale non messo da parte")
	}
	if p.leggi(t, filepath.Join(CartellaCopie, idRiferimento, NomeDatabase)) != "" {
		t.Fatal("la copia è ancora nella sua cartella")
	}
	// I media: collegamenti fissi agli stessi inode, con le sottocartelle; niente collegamenti simbolici né FIFO.
	for nome, c := range fileMedia {
		orig := filepath.Join(p.media(), filepath.FromSlash(nome))
		messo := filepath.Join(d, p.messa(CartellaMedia), filepath.FromSlash(nome))
		a, errA := os.Lstat(orig)
		b, errB := os.Lstat(messo)
		if errA != nil || errB != nil || !os.SameFile(a, b) || p.leggi(t, filepath.Join(p.messa(CartellaMedia), nome)) != c {
			t.Fatalf("%s non collegato: %v %v", nome, errA, errB)
		}
	}
	for _, nome := range []string{"aa/collegamento", "aa/cartella-collegata", "fifo"} {
		if _, err := os.Lstat(filepath.Join(d, p.messa(CartellaMedia), nome)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s portato nei media messi da parte: %v", nome, err)
		}
		if !strings.Contains(p.registro.String(), strconv.Quote(nome)) {
			t.Fatalf("%s saltato senza riga nel registro: %s", nome, p.registro.String())
		}
	}
	mediaUguale(t, prima, fotoMedia(t, p.media()))
	// Le cartelle nuove: 0700 e date all'utente del servizio.
	nuove := []string{CartellaMessiDaParte, cartellaMessaAtteso, p.messa(CartellaMedia), p.messa("media/aa"), p.messa("media/aa/bb"),
		p.messa("media/x"), p.messa("media/x/y"), p.messa("media/x/y/z")}
	for _, c := range nuove {
		fi, err := os.Lstat(filepath.Join(d, c))
		if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
			t.Fatalf("%s: %v %v", c, fi, err)
		}
		if !slices.Contains(p.chown, c) {
			t.Fatalf("%s non data all'utente del servizio (chown %v)", c, p.chown)
		}
	}
	s, _ := p.stato(t)
	u := s.UltimoScambio
	if u.Id != idDiProva || u.Da != "1.3.0" || u.A != "1.0.0" || u.DatiNuovi != filepath.Join(d, cartellaMessaAtteso) ||
		!strings.Contains(u.Messaggio, "login") || s.Massimo != "1.3.0" {
		t.Fatalf("stato %+v", s)
	}
	if !slices.Contains(p.versioniInstallate(t), "1.3.0") {
		t.Fatal("la versione lasciata è stata tolta")
	}
}

// Senza media (cartella assente) il torna-indietro va lo stesso; media/ messa da parte è vuota.
func TestTornaIndietroSenzaMedia(t *testing.T) {
	p := nuovaProvaTorna(t)
	if err := os.RemoveAll(p.media()); err != nil {
		t.Fatal(err)
	}
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("esito %q %v", esito, err)
	}
	voci, err := os.ReadDir(filepath.Join(p.a.cartellaDati, p.messa(CartellaMedia)))
	if err != nil || len(voci) != 0 {
		t.Fatalf("media messi da parte: %v %v", voci, err)
	}
}

// La versione di prima senza la 214 (non dice «sa: torna-indietro-1»): rifiuto prima di toccare il servizio, con il
// messaggio del tecnico.
func TestTornaIndietroVersioneDiPrimaSenzaLa214(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.errori["versione "+CapacitaTornaIndietro] = fmt.Errorf("%w: finta", ErrSenzaCapacita)
	prima := fotoMedia(t, p.media())
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "si fa a mano, insieme a chi ti aiuta con GestRip")
	p.chiamateUguali(t, "versione "+CapacitaTornaIndietro, "esito")
	p.nienteToccato(t)
	p.nienteMessoDaParte(t)
	mediaUguale(t, prima, fotoMedia(t, p.media()))
	// Un controllo della versione che fallisce per altro: rifiuto anche lui, servizio non toccato.
	q := nuovaProvaTorna(t)
	q.errori["versione "+CapacitaTornaIndietro] = errFinto
	esito, err = q.a.esegui(context.Background())
	q.esitoCon(t, aggiorna.EsitoFallito, esito, err, "versione di prima")
	q.nessunServizio(t)
	q.nienteToccato(t)
}

// I rifiuti prima della fermata: «fallito», servizio mai toccato, niente messo da parte, database e current com'erano.
func TestTornaIndietroRifiuti(t *testing.T) {
	copia := func(p *provaTorna) string {
		return filepath.Join(p.a.cartellaDati, CartellaCopie, idRiferimento, NomeDatabase)
	}
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaTorna)
		dice    string
	}{
		{"copia assente", func(t *testing.T, p *provaTorna) {
			if err := os.Remove(copia(p)); err != nil {
				t.Fatal(err)
			}
		}, "copia del database"},
		{"copia vuota", func(t *testing.T, p *provaTorna) {
			if err := os.WriteFile(copia(p), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "copia del database"},
		{"copia leggibile dal gruppo", func(t *testing.T, p *provaTorna) {
			if err := os.Chmod(copia(p), 0o640); err != nil {
				t.Fatal(err)
			}
		}, "permessi giusti"},
		{"copia collegamento simbolico", func(t *testing.T, p *provaTorna) {
			if err := os.Remove(copia(p)); err != nil {
				t.Fatal(err)
			}
			altro := filepath.Join(t.TempDir(), "db")
			if err := os.WriteFile(altro, []byte(contenutoDiPrima), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(altro, copia(p)); err != nil {
				t.Fatal(err)
			}
		}, "collegamento simbolico"},
		{"cartella della copia collegamento simbolico", func(t *testing.T, p *provaTorna) {
			dir := filepath.Dir(copia(p))
			altra := filepath.Join(p.a.cartellaDati, CartellaCopie, "altra")
			if err := os.Rename(dir, altra); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("altra", dir); err != nil {
				t.Fatal(err)
			}
		}, "cartella"},
		{"-wal accanto alla copia", func(t *testing.T, p *provaTorna) {
			if err := os.WriteFile(copia(p)+"-wal", []byte("w"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "-wal"},
		{"-journal collegamento accanto alla copia", func(t *testing.T, p *provaTorna) {
			if err := os.Symlink("/etc/passwd", copia(p)+"-journal"); err != nil {
				t.Fatal(err)
			}
		}, "-journal"},
		{"stato con un altro id", func(t *testing.T, p *provaTorna) {
			p.registraStato(t, aggiorna.EsitoRiuscito, strings.Repeat("a", 32), "1.0.0", "1.3.0")
		}, "non è l'ultimo"},
		{"stato fallito per quell'id", func(t *testing.T, p *provaTorna) {
			p.registraStato(t, aggiorna.EsitoFallito, idRiferimento, "1.0.0", "1.3.0")
		}, "non è riuscito"},
		{"stato ritornato per quell'id", func(t *testing.T, p *provaTorna) {
			p.registraStato(t, aggiorna.EsitoRitornato, idRiferimento, "1.0.0", "1.3.0")
		}, "non è riuscito"},
		{"stato assente", func(t *testing.T, p *provaTorna) {
			if err := os.Remove(p.a.fileStato); err != nil {
				t.Fatal(err)
			}
		}, "non è l'ultimo"},
		{"versione della richiesta non è il da dell'aggiornamento", func(t *testing.T, p *provaTorna) {
			if err := os.MkdirAll(filepath.Join(p.a.radice, "releases", "0.9.0"), 0o755); err != nil {
				t.Fatal(err)
			}
			p.richiediTorna(t, "0.9.0", idRiferimento)
		}, "solo alla versione 1.0.0"},
		{"current non è la versione installata da quell'aggiornamento", func(t *testing.T, p *provaTorna) {
			p.registraStato(t, aggiorna.EsitoRiuscito, idRiferimento, "1.0.0", "1.2.0")
		}, "current"},
		{"releases della versione di prima assente", func(t *testing.T, p *provaTorna) {
			if err := os.RemoveAll(filepath.Join(p.a.radice, "releases", "1.0.0")); err != nil {
				t.Fatal(err)
			}
		}, "releases/1.0.0"},
		{"releases della versione di prima collegamento", func(t *testing.T, p *provaTorna) {
			r := filepath.Join(p.a.radice, "releases")
			if err := os.Rename(filepath.Join(r, "1.0.0"), filepath.Join(r, "vera")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("vera", filepath.Join(r, "1.0.0")); err != nil {
				t.Fatal(err)
			}
		}, "releases/1.0.0"},
		{"database assente", func(t *testing.T, p *provaTorna) {
			if err := os.Remove(filepath.Join(p.a.cartellaDati, NomeDatabase)); err != nil {
				t.Fatal(err)
			}
		}, "database"},
		{"-wal del database collegamento", func(t *testing.T, p *provaTorna) {
			w := filepath.Join(p.a.cartellaDati, NomeDatabase+"-wal")
			if err := os.Remove(w); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("/etc/passwd", w); err != nil {
				t.Fatal(err)
			}
		}, "-wal"},
		{"media collegamento simbolico", func(t *testing.T, p *provaTorna) {
			altra := filepath.Join(p.a.cartellaDati, "media-vera")
			if err := os.Rename(p.media(), altra); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("media-vera", p.media()); err != nil {
				t.Fatal(err)
			}
		}, "media"},
		{"media su un altro disco", func(t *testing.T, p *provaTorna) {
			p.a.fstat = func(fd int, st *statoFile) error {
				if err := unix.Fstat(fd, st); err != nil {
					return err
				}
				if dove, _ := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd)); dove == p.media() {
					st.Dev++
				}
				return nil
			}
		}, "stesso disco"},
		{"messi-da-parte collegamento simbolico", func(t *testing.T, p *provaTorna) {
			if err := os.Symlink(t.TempDir(), filepath.Join(p.a.cartellaDati, CartellaMessiDaParte)); err != nil {
				t.Fatal(err)
			}
		}, CartellaMessiDaParte},
		{"messi-da-parte leggibile da altri", func(t *testing.T, p *provaTorna) {
			if err := os.Mkdir(filepath.Join(p.a.cartellaDati, CartellaMessiDaParte), 0o755); err != nil {
				t.Fatal(err)
			}
		}, CartellaMessiDaParte},
		{"versione della richiesta uguale a current", func(t *testing.T, p *provaTorna) {
			p.richiediTorna(t, "1.3.0", idRiferimento)
		}, "solo alla versione 1.0.0"},
		{"nessuna current", func(t *testing.T, p *provaTorna) {
			if err := os.Remove(filepath.Join(p.a.radice, "current")); err != nil {
				t.Fatal(err)
			}
		}, "nessuna versione corrente"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			c.prepara(t, p)
			prima := fotoMedia(t, p.media())
			esito, err := p.a.esegui(context.Background())
			if esito != aggiorna.EsitoFallito || err == nil || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("esito %q, errore %v (atteso %q)", esito, err, c.dice)
			}
			p.nessunServizio(t)
			p.nienteMessoDaParte(t)
			if p.leggi(t, NomeDatabase) != "" && p.leggi(t, NomeDatabase) != contenutoNuovo {
				t.Fatal("database toccato")
			}
			if c.nome != "nessuna current" {
				if v := p.corrente(t); v != "1.3.0" {
					t.Fatalf("current su %s", v)
				}
			}
			mediaUguale(t, prima, fotoMedia(t, p.media()))
			s, presente := p.stato(t)
			if !presente || s.UltimoScambio.Esito != aggiorna.EsitoFallito || s.UltimoScambio.Id != idDiProva || s.UltimoScambio.DatiNuovi != "" {
				t.Fatalf("stato %+v", s)
			}
		})
	}
}

func (p *provaTorna) registraStato(t *testing.T, esito, id, da, a string) {
	t.Helper()
	if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: esito, Id: id, Da: da, A: a,
		Quando: time.Date(2026, 12, 18, 22, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
}

// Un collegamento dei media che fallisce a metà (EXDEV, come con un montaggio in sola lettura sopra media):
// «fallito-prima», database e current non toccati, la versione attuale riparte; la cartella con i collegamenti già
// fatti resta (non si cancella) e il messaggio la nomina; l'archivio media non cambia.
func TestTornaIndietroCollegamentoFallisceAMeta(t *testing.T) {
	for _, errore := range []error{unix.EXDEV, unix.EPERM} {
		t.Run(errore.Error(), func(t *testing.T) {
			p := nuovaProvaTorna(t)
			p.collegaKo, p.erroreLink = 2, errore
			prima := fotoMedia(t, p.media())
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, filepath.Join(p.a.cartellaDati, cartellaMessaAtteso))
			p.chiamateUguali(t, "versione "+CapacitaTornaIndietro, "ferma", "esito", "avvia")
			p.nienteToccato(t)
			mediaUguale(t, prima, fotoMedia(t, p.media()))
			if _, err := os.Lstat(filepath.Join(p.a.cartellaDati, p.messa(CartellaMedia))); err != nil {
				t.Fatalf("cartella dei collegamenti parziali tolta: %v", err)
			}
			if s, _ := p.stato(t); s.UltimoScambio.DatiNuovi != "" {
				t.Fatalf("dati_nuovi con fallito-prima: %+v", s)
			}
		})
	}
}

// La fermata non riesce: «fallito-prima», si riavvia l'attuale, niente creato.
func TestTornaIndietroFermataFallita(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.errori["ferma"] = errFinto
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "fermata")
	p.chiamateUguali(t, "versione "+CapacitaTornaIndietro, "ferma", "esito", "avvia")
	p.nienteToccato(t)
	p.nienteMessoDaParte(t)
}

// Le rinomine del database: una che fallisce subito o a metà con le altre disfatte → «fallito-prima» (database non
// toccato, l'attuale riparte); se anche il disfare fallisce → «fallito» con i dati messi da parte, servizio fermo.
func TestTornaIndietroRinomine(t *testing.T) {
	for _, c := range []struct {
		nome      string
		cadeAl    int // la rinomina che fallisce (da 1)
		disfaKo   bool
		esito     string
		chiamate  []string
		datiNuovi bool
	}{
		{"prima rinomina", 1, false, aggiorna.EsitoFallitoPrima, []string{"ferma", "esito", "ferma", "esito", "avvia"}, false},
		{"copia al suo posto, disfatte", 3, false, aggiorna.EsitoFallitoPrima, []string{"ferma", "esito", "ferma", "esito", "avvia"}, false},
		{"disfare non riesce", 3, true, aggiorna.EsitoFallito, []string{"ferma", "esito", "ferma", "esito", "riaccendi"}, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			n := 0
			p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
				n++
				if n == c.cadeAl || (c.disfaKo && n > c.cadeAl) {
					return errFinto
				}
				return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
			}
			esito, err := p.a.esegui(context.Background())
			if esito != c.esito || err == nil {
				t.Fatalf("esito %q %v", esito, err)
			}
			p.chiamateUguali(t, append([]string{"versione " + CapacitaTornaIndietro}, c.chiamate...)...)
			if p.corrente(t) != "1.3.0" {
				t.Fatal("current cambiato")
			}
			s, _ := p.stato(t)
			if (s.UltimoScambio.DatiNuovi != "") != c.datiNuovi {
				t.Fatalf("stato %+v", s)
			}
			if !c.disfaKo {
				p.nienteToccato(t)
			}
		})
	}
}

// La versione di prima non risponde e nemmeno l'attuale dopo il rientro (slice 214b, D-225): la versione di prima si
// ferma, «rientro-in-corso», il database dell'attuale torna al suo posto e quello provato va in prima-provata, current
// torna all'attuale, che non risponde e si ferma: «fallito» con i dati messi da parte, database e current dell'attuale.
func TestTornaIndietroVecchiaNonRisponde(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.errori["salute"] = errFinto
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "ma la versione 1.3.0 non risponde")
	if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, []string{"versione " + CapacitaTornaIndietro, "ferma", "esito",
		"ferma", "scambia", "esito", "avvia", "stato", "salute", "ferma", "esito", "ferma", "scambia", "esito", "avvia", "stato",
		"salute", "ferma", "esito", "riaccendi"}) {
		t.Fatalf("chiamate %v", got)
	}
	if p.corrente(t) != "1.3.0" || p.leggi(t, NomeDatabase) != contenutoNuovo || p.leggi(t, NomeDatabase+"-wal") != walNuovo ||
		p.leggi(t, filepath.Join(cartellaMessaAtteso, CartellaPrimaProvata, NomeDatabase)) != contenutoDiPrima {
		t.Fatal("stato dopo il torna-indietro")
	}
	s, _ := p.stato(t)
	if s.UltimoScambio.DatiNuovi != filepath.Join(p.a.cartellaDati, cartellaMessaAtteso) {
		t.Fatalf("stato %+v", s)
	}
}

// Lo scambio di current non riesce dopo il database: «fallito» con i dati messi da parte, servizio fermo.
func TestTornaIndietroScambioRotto(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.errori["scambia"] = errFinto
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "current")
	p.chiamateUguali(t, "versione "+CapacitaTornaIndietro, "ferma", "esito", "ferma", "scambia", "esito", "riaccendi")
	if p.corrente(t) != "1.3.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
		t.Fatal("stato dopo lo scambio rotto")
	}
	if s, _ := p.stato(t); s.UltimoScambio.DatiNuovi == "" {
		t.Fatal("dati nuovi persi")
	}
}

// Un segnale durante la fermata non interrompe i passi fino a «ritorno-in-corso» (context.WithoutCancel): database,
// current ed esito di transizione ci sono; il controllo della vecchia si tronca e la vecchia si ferma, come quando non
// risponde: «fallito» con servizio fermo (revisione della 214, MEDIA 2).
func TestTornaIndietroSegnaleDuranteIPassi(t *testing.T) {
	p := nuovaProvaTorna(t)
	n := 1 // il segnale arriva alla prima fermata, quella dell'attuale
	p.a.servizio = servizioConSegnaleNelRitorno{servizioFinto{p.prova}, &n}
	esiti := p.registraEsiti()
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "interrotto da un segnale durante il controllo della versione di "+
		"prima: servizio fermato")
	if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima || p.leggi(t, p.messa(NomeDatabase)) != contenutoNuovo {
		t.Fatal("passi interrotti dal segnale")
	}
	if !slices.Equal(*esiti, []string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoFallito}) {
		t.Fatalf("esiti %v", *esiti)
	}
	if i := slices.Index(p.chiamate, "avvia"); i < 0 || !slices.Contains(p.chiamate[i:], "ferma") {
		t.Fatalf("vecchia non fermata dopo il segnale: %v", p.chiamate)
	}
	if s, _ := p.stato(t); s.UltimoScambio.DatiNuovi == "" || s.UltimoScambio.Riferimento != idRiferimento {
		t.Fatalf("stato %+v", s)
	}
}

// Scambia dà errore ma current è già sulla versione di prima: si va avanti e l'errore va in nota negli esiti
// «ritorno-in-corso» e «ritornato» (revisione della 214, BASSA 3).
func TestTornaIndietroScambioConErroreDopo(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.scambia = func(radice, v string) error {
		if err := aggiorna.Scambia(radice, v); err != nil {
			return err
		}
		return fmt.Errorf("%w: %w", aggiorna.ErrCollegamentoVecchio, errFinto)
	}
	var messaggi []string
	reg := p.a.registra
	p.a.registra = func(file string, sc aggiorna.Scambio) error {
		messaggi = append(messaggi, sc.Esito+": "+sc.Messaggio)
		return reg(file, sc)
	}
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("esito %q %v", esito, err)
	}
	if len(messaggi) != 3 {
		t.Fatalf("messaggi %v", messaggi)
	}
	for _, m := range messaggi[1:] { // il primo, «dati-in-movimento», viene prima dello scambio
		if !strings.Contains(m, "current scambiato ma con un errore") {
			t.Fatalf("nota mancante: %q", m)
		}
	}
}

// Le voci saltate dell'archivio media si contano e il numero va nel messaggio dell'esito (BASSA 5).
func TestTornaIndietroSaltatiNelMessaggio(t *testing.T) {
	p := nuovaProvaTorna(t)
	if err := os.Symlink("/etc/passwd", filepath.Join(p.media(), "aa", "collegamento")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(filepath.Join(p.media(), "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatal(esito, err)
	}
	if s, _ := p.stato(t); !strings.Contains(s.UltimoScambio.Messaggio, "; 2 voci dell'archivio media saltate") {
		t.Fatalf("messaggio %q", s.UltimoScambio.Messaggio)
	}
	q := nuovaProvaTorna(t)
	esito, err = q.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatal(esito, err)
	}
	if s, _ := q.stato(t); strings.Contains(s.UltimoScambio.Messaggio, "saltate") {
		t.Fatalf("saltate senza voci saltate: %q", s.UltimoScambio.Messaggio)
	}
}

// La cartella messa da parte sostituita fra i media e il database (BASSA 4): il database non la segue per nome, si
// rifiuta («fallito-prima», database e current non toccati); niente si cancella.
func TestTornaIndietroCartellaMessaScambiata(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := p.a.cartellaDati
	p.a.dopoIMedia = func() {
		messa := filepath.Join(d, cartellaMessaAtteso)
		if err := os.Rename(messa, messa+"-spostata"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(messa, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "non è più quella dei media")
	p.nienteToccato(t)
	if _, err := os.Lstat(filepath.Join(d, cartellaMessaAtteso+"-spostata", CartellaMedia, "f0")); err != nil {
		t.Fatalf("media messi da parte persi: %v", err)
	}
	if ents, _ := os.ReadDir(filepath.Join(d, cartellaMessaAtteso)); len(ents) != 0 {
		t.Fatalf("scritto nella cartella sostituita: %v", ents)
	}
}

// Riprovare dopo un tentativo fallito pulito (MEDIA 1): l'ultimo esito è «fallito» o «fallito-prima» di un
// torna-indietro con lo stesso riferimento, senza dati_nuovi e con current ancora sull'attuale → si fa. Con
// dati_nuovi, con current spostato, con un altro riferimento o senza riferimento → rifiuto, servizio non toccato.
func TestTornaIndietroRiprova(t *testing.T) {
	const altroId = "11111111111111111111111111111111"
	fallito := func(esito, da, a, rif, dati string) func(*testing.T, *provaTorna) {
		return func(t *testing.T, p *provaTorna) {
			if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: esito, Id: altroId, Da: da, A: a,
				Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC), Messaggio: "x", Riferimento: rif, DatiNuovi: dati}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for nome, c := range map[string]struct {
		prepara func(*testing.T, *provaTorna)
		esito   string
		atteso  string
	}{
		"dopo fallito":       {fallito(aggiorna.EsitoFallito, "1.3.0", "1.0.0", idRiferimento, ""), aggiorna.EsitoRitornato, ""},
		"dopo fallito-prima": {fallito(aggiorna.EsitoFallitoPrima, "1.3.0", "1.0.0", idRiferimento, ""), aggiorna.EsitoRitornato, ""},
		"con dati_nuovi": {fallito(aggiorna.EsitoFallito, "1.3.0", "1.0.0", idRiferimento, "/var/lib/gestrip/x"),
			aggiorna.EsitoFallito, "ha già messo da parte"},
		"current spostato": {func(t *testing.T, p *provaTorna) {
			fallito(aggiorna.EsitoFallito, "1.3.0", "1.0.0", idRiferimento, "")(t, p)
			if err := aggiorna.Scambia(p.a.radice, "1.0.0"); err != nil {
				t.Fatal(err)
			}
		}, aggiorna.EsitoFallito, ""},
		"altro riferimento": {fallito(aggiorna.EsitoFallito, "1.3.0", "1.0.0", strings.Repeat("c", 32), ""),
			aggiorna.EsitoFallito, "non è l'ultimo"},
		"senza riferimento": {fallito(aggiorna.EsitoFallito, "1.3.0", "1.0.0", "", ""), aggiorna.EsitoFallito, "non è l'ultimo"},
		"ritornato":         {fallito(aggiorna.EsitoRitornato, "1.3.0", "1.0.0", idRiferimento, ""), aggiorna.EsitoFallito, "non è l'ultimo"},
	} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			c.prepara(t, p)
			esito, err := p.a.esegui(context.Background())
			if c.esito == aggiorna.EsitoRitornato {
				if esito != aggiorna.EsitoRitornato || err != nil {
					t.Fatalf("riprova non riuscita: %q %v", esito, err)
				}
				if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
					t.Fatal("riprova senza effetto")
				}
				return
			}
			p.esitoCon(t, c.esito, esito, err, c.atteso)
			p.nessunServizio(t)
		})
	}
}

// Due tentativi falliti puliti di fila (un rifiuto dopo il controllo e un fallito-prima), poi un terzo riuscito.
func TestTornaIndietroDueFallitiPoiRiuscito(t *testing.T) {
	p := nuovaProvaTorna(t)
	// 1: la versione di prima non risponde al controllo della capacità → rifiuto («fallito» pulito) con il riferimento.
	cap := "versione " + CapacitaTornaIndietro
	p.errori[cap] = errFinto
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "rifiutato")
	delete(p.errori, cap)
	p.nessunServizio(t)
	if s, _ := p.stato(t); s.UltimoScambio.Riferimento != idRiferimento || s.UltimoScambio.DatiNuovi != "" {
		t.Fatalf("stato dopo il primo tentativo %+v", s)
	}
	// 2: la fermata non riesce → «fallito-prima» con il riferimento, niente toccato.
	p.idNuovo(t)
	p.richiediTorna(t, "1.0.0", idRiferimento)
	p.errori["ferma"] = errFinto
	esito, err = p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "fermata")
	delete(p.errori, "ferma")
	if s, _ := p.stato(t); s.UltimoScambio.Riferimento != idRiferimento || s.UltimoScambio.DatiNuovi != "" {
		t.Fatalf("stato dopo il secondo tentativo %+v", s)
	}
	// 3: riesce.
	p.idNuovo(t)
	p.richiediTorna(t, "1.0.0", idRiferimento)
	esito, err = p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("terzo tentativo: %q %v", esito, err)
	}
	if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
		t.Fatal("terzo tentativo senza effetto")
	}
}

// «Mai una versione più vecchia» resta per l'aggiornamento: una richiesta senza tipo verso una versione più vecchia
// di current si rifiuta (l'eccezione vale solo per il torna-indietro e solo verso il «da» del suo aggiornamento).
func TestAggiornamentoVersoUnaPiùVecchiaAncoraRifiutato(t *testing.T) {
	p := nuovaProvaTorna(t)
	vecchio, pub, _ := pacchettoFirmato(t, "1.2.0")
	p.pub = pub
	if err := os.Remove(p.fileRichiesta()); err != nil {
		t.Fatal(err)
	}
	b, err := CodificaRichiesta(Richiesta{Id: idDiProva, Versione: "1.2.0", Sorgente: vecchio})
	if err != nil {
		t.Fatal(err)
	}
	p.scriviRichiesta(t, b)
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoFallito || err == nil {
		t.Fatalf("esito %q %v", esito, err)
	}
	p.nessunServizio(t)
	if slices.Contains(p.versioniInstallate(t), "1.2.0") || p.corrente(t) != "1.3.0" {
		t.Fatal("installata una versione più vecchia")
	}
}
