//go:build linux

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Il database si apre solo con i lucchetti presi e dopo i controlli (slice 274): un secondo comando non deve aprirlo, né crearne
// uno vuoto, mentre l'aiutante sposta quello del negozio.

// secondiComandi sono i modi di lanciare aggiorna e torna-indietro.
var secondiComandi = []struct {
	nome    string
	prepara func(t *testing.T) (*provaAggiorna, func() error)
}{
	{"aggiorna", func(t *testing.T) (*provaAggiorna, func() error) {
		p := nuovaProvaAggiorna(t)
		return p, func() error { _, err := p.esegui(); return err }
	}},
	{"torna-indietro", func(t *testing.T) (*provaAggiorna, func() error) {
		p := nuovaProvaTorna(t)
		return p, func() error { _, err := p.torna("TORNA-INDIETRO", true); return err }
	}},
	{"notte, aggiornamento", func(t *testing.T) (*provaAggiorna, func() error) {
		p := nuovaProvaNotte(t)
		return p.provaAggiorna, func() error { _, err := p.notte(); return err }
	}},
	{"notte, ritorno", func(t *testing.T) (*provaAggiorna, func() error) {
		p := nuovaProvaRitorno(t)
		return p.provaAggiorna, func() error { _, err := p.notte(); return err }
	}},
}

// spostamento è una rinomina dell'aiutante, dentro la cartella dei dati.
type spostamento struct{ da, a string }

const daParteDiProva = "messi-da-parte/prova"

// treGiri sono le rinomine del database (e dei suoi vicini) nei tre giri dell'aiutante.
var treGiri = []struct {
	nome, operazione, versione string
	passi                      []spostamento
}{
	{"ritorno automatico", operazioneAggiornamento, "1.9.0", append(viaIlDatabase(daParteDiProva), spostamento{"copia-di-prima", "gestrip.db"})},
	{"torna-indietro", operazioneTornaIndietro, "1.3.0", append(viaIlDatabase(daParteDiProva), spostamento{"copia-di-prima", "gestrip.db"})},
	{"rientro", operazioneTornaIndietro, "1.3.0", append(viaIlDatabase(daParteDiProva+"/"+scambio.CartellaPrimaProvata),
		spostamento{daParteDiProva + "/gestrip.db", "gestrip.db"}, spostamento{daParteDiProva + "/gestrip.db-wal", "gestrip.db-wal"})},
}

func viaIlDatabase(dove string) (p []spostamento) {
	for _, n := range []string{"gestrip.db", "gestrip.db-wal", "gestrip.db-shm"} {
		p = append(p, spostamento{n, dove + "/" + n})
	}
	return p
}

// primoComando comincia l'operazione di un altro comando e ne ferma l'aiutante dopo n rinomine. vivo: il comando tiene ancora i
// lucchetti (li lascia la fine della prova); se no è stato ucciso e l'aiutante lavora da solo.
func primoComando(t *testing.T, p *provaAggiorna, giro, n int, vivo bool) {
	t.Helper()
	g := treGiri[giro]
	l, err := giornale.Prendi(p.dati)
	must(t, err)
	la, err := giornale.PrendiAggiornamento(p.dati)
	must(t, err)
	op, err := giornale.IniziaConId(l, p.orologio, g.operazione, p.a.programma, g.versione, idFermato, []string{"backup", "scambio"})
	must(t, err)
	must(t, op.Passo(2))
	lascia := func() { must(t, errors.Join(la.Rilascia(), l.Rilascia())) }
	if vivo {
		t.Cleanup(lascia)
	} else {
		lascia()
	}
	inMovimento(t, p.fileStato, idFermato, "", filepath.Join(p.dati, daParteDiProva))
	b, err := os.ReadFile(p.db)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(p.dati, daParteDiProva, scambio.CartellaPrimaProvata), 0o700))
	for _, f := range []string{"copia-di-prima", daParteDiProva + "/gestrip.db", daParteDiProva + "/gestrip.db-wal"} {
		if giro == 2 || f == "copia-di-prima" {
			must(t, os.WriteFile(filepath.Join(p.dati, f), b, 0o600))
		}
	}
	for _, f := range []string{"-wal", "-shm"} { // rimasti da un processo ucciso
		must(t, os.WriteFile(p.db+f, []byte("vicino"), 0o600))
	}
	for _, s := range g.passi[:n] {
		must(t, os.Rename(filepath.Join(p.dati, s.da), filepath.Join(p.dati, s.a)))
	}
}

// impronte: contenuto, permessi, inode e data di ogni file sotto dati. La prenotazione la può riscrivere gestrip notte.
func impronte(t *testing.T, p *provaAggiorna) map[string]string {
	t.Helper()
	m := map[string]string{}
	must(t, filepath.WalkDir(p.dati, func(f string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), "prenotazione") {
			return err
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		var st unix.Stat_t
		if err := unix.Lstat(f, &st); err != nil {
			return err
		}
		m[strings.TrimPrefix(f, p.dati)] = fmt.Sprintf("%x %o %d %v", b, st.Mode, st.Ino, st.Mtim)
		return nil
	}))
	return m
}

// contaAperture sostituisce l'apertura del database e conta le volte.
func contaAperture(t *testing.T, prima func()) *int {
	t.Helper()
	vera, n := apriDatabase, 0
	apriDatabase = func(f string) (*db.DB, error) {
		n++
		if prima != nil {
			prima()
		}
		return vera(f)
	}
	t.Cleanup(func() { apriDatabase = vera })
	return &n
}

func TestSecondoComandoDuranteLoSpostamento(t *testing.T) {
	for _, c := range secondiComandi {
		for giro, g := range treGiri {
			for n := range len(g.passi) + 1 {
				for _, vivo := range []bool{true, false} {
					for _, sospeso := range []bool{true, false} {
						t.Run(fmt.Sprintf("%s/%s, %d rinomine/primo vivo=%v, secondo già partito=%v", c.nome, g.nome, n, vivo, sospeso), func(t *testing.T) {
							p, lancia := c.prepara(t)
							aperture := contaAperture(t, nil)
							var prima map[string]string
							altro := func() { primoComando(t, p, giro, n, vivo); prima = impronte(t, p) }
							if sospeso { // ha già passato i primi controlli
								p.a.controllaChiavetta = func(string, string) error { altro(); return nil }
							} else {
								altro()
							}
							err := lancia()
							if err == nil || prima == nil || *aperture != 0 || len(p.eventi) != 0 {
								t.Errorf("%v, aperture %d, eventi %v", err, *aperture, p.eventi)
							}
							if dopo := impronte(t, p); !maps.Equal(prima, dopo) {
								t.Errorf("file cambiati: prima %v, dopo %v", slices.Sorted(maps.Keys(prima)), slices.Sorted(maps.Keys(dopo)))
							}
							var fermo *giornale.ErrFermo
							if sospeso && !strings.HasPrefix(c.nome, "notte") && (errors.Is(err, giornale.ErrOccupato) != vivo || errors.As(err, &fermo) == vivo) {
								t.Errorf("rifiuto sbagliato: %v", err)
							}
							// La prenotazione resta se l'altra operazione è in corso, decade se è interrotta (giornaleFermo).
							if strings.HasPrefix(c.nome, "notte") {
								if pr, c, err := prenotazione.Leggi(prenotazione.Percorso(p.dati)); err != nil || !c || pr.Attiva() != vivo {
									t.Errorf("prenotazione: presente %v, attiva %v, voluta %v (%v)", c, pr.Attiva(), vivo, err)
								}
							}
						})
					}
				}
			}
		}
	}
}

// All'apertura del database i due lucchetti sono presi: nessun altro comando può cominciare lì in mezzo.
func TestDatabaseApertoSottoILucchetti(t *testing.T) {
	for _, c := range secondiComandi {
		t.Run(c.nome, func(t *testing.T) {
			p, lancia := c.prepara(t)
			p.erroreBackup = errors.New("basta così")
			n := contaAperture(t, func() {
				if l, err := giornale.Prendi(p.dati); !errors.Is(err, giornale.ErrOccupato) {
					t.Errorf("lucchetto delle operazioni libero: %v", errors.Join(err, l.Rilascia()))
				}
				if l, err := giornale.PrendiAggiornamento(p.dati); err == nil {
					t.Errorf("lucchetto dell'aggiornamento libero: %v", l.Rilascia())
				}
			})
			if err := lancia(); !strings.Contains(fmt.Sprint(err), "basta così") || *n != 1 {
				t.Errorf("%v, aperture %d", err, *n)
			}
		})
	}
	for _, c := range secondiComandi {
		t.Run(c.nome+", senza database", func(t *testing.T) {
			p, lancia := c.prepara(t)
			must(t, os.Remove(p.db))
			n := contaAperture(t, nil)
			if err := lancia(); !strings.Contains(fmt.Sprint(err), "non trovato") || *n != 0 {
				t.Errorf("%v, aperture %d", err, *n)
			}
		})
	}
	t.Run("anteprima", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		n := contaAperture(t, nil)
		if _, err := p.torna("", false); err != nil || *n != 0 {
			t.Errorf("%v, aperture %d", err, *n)
		}
	})
}

// Il database si chiude prima di lasciare i lucchetti, sia con un rifiuto appena aperto sia dopo il backup. La chiusura
// dell'ultima connessione toglie il -wal, quella dei lucchetti chiude i loro file: l'ordine lo dice il sistema.
func TestDatabaseChiusoPrimaDeiLucchetti(t *testing.T) {
	for _, c := range secondiComandi[:2] {
		for _, aperto := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, negozio aperto=%v", c.nome, aperto), func(t *testing.T) {
				p, lancia := c.prepara(t)
				p.erroreBackup = errors.New("basta così")
				if aperto {
					p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
				}
				fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
				must(t, err)
				defer func() { _ = unix.Close(fd) }()
				_, err = unix.InotifyAddWatch(fd, p.dati, unix.IN_DELETE|unix.IN_CLOSE_WRITE|unix.IN_CLOSE_NOWRITE)
				must(t, err)
				if err := lancia(); err == nil {
					t.Fatal("nessun rifiuto")
				}
				ultimo := map[string]int{}
				b := make([]byte, 1<<20)
				n, err := unix.Read(fd, b)
				must(t, err)
				for i, k := 0, 1; i < n; k++ {
					lungo := int(binary.NativeEndian.Uint32(b[i+12:]))
					ultimo[strings.TrimRight(string(b[i+16:i+16+lungo]), "\x00")] = k
					i += 16 + lungo
				}
				wal, bak := ultimo["gestrip.db-wal"], ultimo[backup.LucchettoBackup]
				op, agg := ultimo[giornale.NomeLucchetto], ultimo[giornale.NomeLucchettoAggiornamento]
				if wal == 0 || wal > bak || bak > agg || agg > op {
					t.Errorf("ordine: -wal %d, backup %d, aggiornamento %d, operazioni %d", wal, bak, agg, op)
				}
			})
		}
	}
}

// Un altro giro cambia current fra il primo controllo e i lucchetti, e ha già finito: questo programma non è più la versione di
// partenza. Il pacchetto resta ammissibile (1.5.0, più nuovo della 1.4.5).
func TestCorrenteCambiataPrimaDeiLucchetti(t *testing.T) {
	for _, c := range secondiComandi {
		for _, illeggibile := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, illeggibile=%v", c.nome, illeggibile), func(t *testing.T) {
				p, lancia := c.prepara(t)
				n := contaAperture(t, nil)
				var prima map[string]string
				p.a.controllaChiavetta = func(string, string) error {
					p.scambia(t, "1.4.5")
					if illeggibile {
						must(t, os.Remove(filepath.Join(p.radice, aggiorna.NomeCorrente)))
					}
					prima = impronte(t, p)
					return nil
				}
				dice := map[bool]string{false: "ma la versione corrente è 1.4.5", true: "non riesco a leggere la versione corrente"}[illeggibile]
				err := lancia()
				if codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), dice) || *n != 0 || len(p.eventi) != 0 {
					t.Errorf("%v, aperture %d, eventi %v", err, *n, p.eventi)
				}
				dopo := impronte(t, p)
				for _, l := range []string{giornale.NomeLucchetto, giornale.NomeLucchettoAggiornamento} {
					delete(prima, "/"+l)
					delete(dopo, "/"+l)
				}
				if !maps.Equal(prima, dopo) {
					t.Error("file cambiati")
				}
			})
		}
	}
}
