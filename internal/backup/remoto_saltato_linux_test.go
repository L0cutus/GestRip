package backup

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/sftpfinto"
)

// La copia remota spenta, cambiata o illeggibile a backup partito (slice 273, D-270, voce 69).

const cartellaNuova = "/nuova"

// giroSaltato è un negozio con una copia remota riuscita il 23/11, da ruotare e con un .pending rimasto, pronto per il
// giro del 24/11.
type giroSaltato struct {
	*provaNotturno
	c           *copiaProva
	cfg         ConfigRemota
	pending     string
	connessioni int
}

func nuovoGiroSaltato(t *testing.T) *giroSaltato {
	t.Helper()
	ctx := context.Background()
	pn := nuovaProvaNotturno(t, alle(2026, 11, 23, 2, 30))
	srv := sftpfinto.Nuovo(t)
	for _, d := range []string{cartellaRemota, cartellaNuova} {
		if err := os.Mkdir(srv.Locale(d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := CreaChiaveSFTP(pn.p.dir); err != nil {
		t.Fatal(err)
	}
	firma, err := LeggiChiaveSFTP(pn.p.dir)
	if err != nil {
		t.Fatal(err)
	}
	srv.Autorizza(firma.PublicKey())
	g := &giroSaltato{provaNotturno: pn, c: &copiaProva{ruotaProva: &ruotaProva{d: pn.p.s.DB}, srv: srv},
		cfg: ConfigRemota{Host: "storage.invalid", Porta: 23, Utente: "u1", Cartella: cartellaRemota,
			TipoChiaveServer: ssh.KeyAlgoED25519, Impronta: srv.Impronta()}}
	if err := ScriviConfigRemota(ctx, g.c.d, g.cfg, alle(2026, 11, 22, 12, 0)); err != nil {
		t.Fatal(err)
	}
	g.prepara(nil)
	if e, _, err := pn.n.Giro(ctx); err != nil || e.Esito != EsitoOK {
		t.Fatalf("primo giro: %+v %v", e, err)
	}
	// Otto giorni di fila di ottobre: qualcuno la rotazione lo toglierebbe.
	for i := range 8 {
		g.c.remotoRegistrato(t, alle(2026, 10, 1+i, 2, 30), true, true)
	}
	g.pending = NomeArchivio(alle(2026, 11, 22, 2, 30)) + ".pending"
	if err := os.WriteFile(srv.Locale(path.Join(cartellaRemota, g.pending)), []byte("mezzo"), 0o600); err != nil {
		t.Fatal(err)
	}
	pn.o.Imposta(alle(2026, 11, 24, 2, 30))
	return g
}

// prepara conta le connessioni e fa girare dopo quando la configurazione del giro è stata letta.
func (g *giroSaltato) prepara(dopo func()) {
	g.connessioni = 0
	g.n.preparaRemoto = func(r *Remoto) {
		r.Componi = func(ctx context.Context, i string) (net.Conn, error) {
			g.connessioni++
			return g.c.srv.Componi(ctx, i)
		}
		if dopo != nil {
			dopo()
		}
	}
}

func TestCopiaRemotaCambiataABackupPartito(t *testing.T) {
	ctx := context.Background()
	cambi := []struct {
		nome, motivo string
		fai          func(g *giroSaltato) error
	}{
		{"spenta", saltataSpenta, func(g *giroSaltato) error { return TogliConfigRemota(ctx, g.c.d) }},
		{"cambiata", saltataCambiata, func(g *giroSaltato) error {
			x := g.cfg
			x.Cartella = cartellaNuova
			return ScriviConfigRemota(ctx, g.c.d, x, g.o.Adesso())
		}},
		{"illeggibile", saltataIlleggibile, func(g *giroSaltato) error {
			_, err := g.c.d.Scrittura.Exec(`UPDATE impostazioni SET valore = '{}' WHERE chiave = ?`, ChiaveRemoto)
			return err
		}},
		{"salvata uguale", "", func(g *giroSaltato) error { return ScriviConfigRemota(ctx, g.c.d, g.cfg, g.o.Adesso()) }},
	}
	for _, quando := range []string{"prima di collegarsi", "prima dei pending", "dopo l'elenco", "prima di caricare", "durante il caricamento"} {
		for _, k := range cambi {
			t.Run(k.nome+" "+quando, func(t *testing.T) {
				g := nuovoGiroSaltato(t)
				prima := g.c.sulServer(t)
				var una sync.Once
				cambia := func() {
					una.Do(func() {
						if err := k.fai(g); err != nil {
							t.Error(err)
						}
					})
				}
				switch quando {
				case "prima di collegarsi":
					g.prepara(cambia)
				case "prima dei pending":
					g.prepara(nil)
					g.c.srv.Imposta(sftpfinto.Guasti{AlLstat: func(p string) {
						if p == cartellaRemota {
							cambia()
						}
					}})
				case "dopo l'elenco":
					g.prepara(nil)
					g.c.srv.Imposta(sftpfinto.Guasti{DopoLista: cambia})
				case "prima di caricare": // l'ultima cosa chiesta al server è se c'è già un .pending con il nome nuovo
					g.prepara(nil)
					if err := os.Remove(g.c.srv.Locale(path.Join(cartellaRemota, g.pending))); err != nil {
						t.Fatal(err)
					}
					prima = g.c.sulServer(t)
					g.c.srv.Imposta(sftpfinto.Guasti{AlLstat: func(p string) {
						if strings.HasSuffix(p, ".pending") {
							cambia()
						}
					}})
				default:
					g.prepara(nil)
					g.c.srv.Imposta(sftpfinto.Guasti{AllaPrimaScrittura: cambia})
				}
				e, fatto, err := g.n.Giro(ctx)
				g.c.srv.Imposta(sftpfinto.Guasti{})
				copia, _, errC := db.UltimaCopiaRemota(ctx, g.c.d.Lettura)
				if !fatto || errC != nil {
					t.Fatalf("giro: %+v %v %v", e, err, errC)
				}
				nuovo, dopo := filepath.Base(e.Archivio), g.c.sulServer(t)
				if u, ok, _ := db.UltimoVerificatoSullaChiavetta(ctx, g.c.d.Lettura); !ok || u.Archivio != e.Archivio {
					t.Errorf("il backup sulla chiavetta non vale: %+v", u)
				}
				if k.motivo == "" {
					if err != nil || e.Esito != EsitoOK || copia.Esito != db.EsitoCopiaOK || !slices.Contains(dopo, nuovo) ||
						slices.Contains(dopo, g.pending) || len(dopo) >= len(prima) {
						t.Fatalf("salvata uguale: %+v %v %+v\n%v", e, err, copia, dopo)
					}
					return
				}
				if (g.connessioni == 0) != (quando == "prima di collegarsi") {
					t.Errorf("connessioni: %d", g.connessioni)
				}
				if e.Esito != EsitoAvviso || err == nil || !strings.HasSuffix(e.Errore, k.motivo) ||
					strings.Contains(e.Errore, "riuscita") || strings.Contains(e.Errore, "invalid") {
					t.Errorf("storico: %+v %v", e, err)
				}
				if quando == "durante il caricamento" {
					// Caricata e registrata; tolto solo il .pending, prima del cambio; nessun archivio tolto.
					attesi := append(slices.DeleteFunc(slices.Clone(prima), func(n string) bool { return n == g.pending }), nuovo)
					slices.Sort(attesi)
					slices.Sort(dopo)
					if !slices.Equal(dopo, attesi) {
						t.Errorf("sul server\n%v\nattesi\n%v", dopo, attesi)
					}
					if !strings.HasPrefix(e.Errore, "copia remota caricata, ma la rotazione sul server è stata saltata") ||
						copia.Esito != db.EsitoCopiaAvviso || copia.Codice != CodiceRemotoRotazione || copia.Errore != e.Errore ||
						path.Base(copia.Archivio) != nuovo {
						t.Errorf("%+v\n%+v", e, copia)
					}
				} else {
					if !slices.Equal(dopo, prima) {
						t.Errorf("sul server\n%v\nprima\n%v", dopo, prima)
					}
					if !strings.HasPrefix(e.Errore, "copia remota saltata: ") {
						t.Errorf("motivo %q", e.Errore)
					}
					if k.nome == "illeggibile" {
						if copia.Esito != db.EsitoCopiaFallita || copia.Codice != CodiceRemotoConfigurazione || copia.Errore != e.Errore {
							t.Errorf("riga %+v", copia)
						}
					} else if copia.Esito != db.EsitoCopiaOK || path.Base(copia.Archivio) == nuovo {
						t.Errorf("riga scritta per una copia saltata: %+v", copia)
					}
				}
				g.nottiDopo(t, k.nome)
			})
		}
	}
}

// nottiDopo: spenta non fa partire nessun allarme, né subito né quando l'ultima copia ha più di 26 ore; cambiata, il
// backup dopo va nella destinazione nuova e quella di prima non si tocca più.
func (g *giroSaltato) nottiDopo(t *testing.T, nome string) {
	t.Helper()
	ctx := context.Background()
	if nome == "illeggibile" {
		return
	}
	allarmi := func() []string {
		s, err := g.n.Stato(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return codici(s.Problemi())
	}
	if nome == "spenta" {
		if v := allarmi(); len(v) != 0 {
			t.Errorf("allarmi subito dopo: %v", v)
		}
	}
	prima := g.c.sulServer(t)
	g.prepara(nil)
	g.o.Imposta(alle(2026, 11, 26, 2, 30))
	e, _, err := g.n.Giro(ctx)
	if err != nil || e.Esito != EsitoOK {
		t.Fatalf("giro dopo: %+v %v", e, err)
	}
	if v := allarmi(); len(v) != 0 {
		t.Errorf("allarmi due notti dopo: %v", v)
	}
	if v := g.c.sulServer(t); !slices.Equal(v, prima) {
		t.Errorf("il server di prima è cambiato: %v", v)
	}
	attesi := []string{filepath.Base(e.Archivio)}
	if nome == "spenta" {
		attesi = nil
	}
	if v := voceDi(t, g.c.srv.Locale(cartellaNuova)); !slices.Equal(v, attesi) {
		t.Errorf("destinazione nuova %v, attesi %v", v, attesi)
	}
}

// rigaDuranteLaLettura fa girare durante prima della lettura e poi la fa davvero: lo stop o il tempo scaduto arrivano
// quando la rilettura è già cominciata.
type rigaDuranteLaLettura struct {
	db.Interrogatore
	durante func()
}

func (q rigaDuranteLaLettura) QueryRowContext(ctx context.Context, s string, a ...any) *sql.Row {
	q.durante()
	return q.Interrogatore.QueryRowContext(ctx, s, a...)
}

// Lo stop e il tempo massimo durante la rilettura restano tali, non una configurazione illeggibile, anche se il
// sorvegliante non se n'è ancora accorto.
func TestStopETempoDuranteLaRilettura(t *testing.T) {
	c := nuovaCopiaProva(t)
	var s *copiaRemotaSaltata

	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	err := c.rm.ancoraQuella(ctx, rigaDuranteLaLettura{c.d.Lettura, annulla}, CodiceRemotoConfigurazione)
	var conCodice *ErrRemoto
	if !errors.Is(err, context.Canceled) || errors.As(err, &s) || errors.As(err, &conCodice) {
		t.Errorf("stop: %v", err)
	}

	ctx, annullaTempo := context.WithTimeoutCause(context.Background(), 20*time.Millisecond, errTempoMassimo)
	defer annullaTempo()
	err = c.rm.ancoraQuella(ctx, rigaDuranteLaLettura{c.d.Lettura, func() { <-ctx.Done() }}, CodiceRemotoConfigurazione)
	if !errors.Is(err, ErrTempoRemoto) || errors.As(err, &s) || codice(err) != CodiceRemotoRete {
		t.Errorf("tempo massimo: %v (%s)", err, codice(err))
	}
}

// Il server di prima dà errore dopo il cambio, a caricamento non partito: saltata, non fallita. Senza un cambio l'errore
// resta il suo.
func TestCopiaSaltataConUnErroreDelServer(t *testing.T) {
	for _, k := range []struct {
		nome, codice string
		cambia       bool
		guasto       func(c *copiaProva, cambia func())
	}{
		{"connessione", CodiceRemotoRete, true, func(c *copiaProva, cambia func()) {
			c.rm.Componi = func(context.Context, string) (net.Conn, error) { cambia(); return nil, errors.New("rifiutata") }
		}},
		{"connessione, senza cambio", CodiceRemotoRete, false, func(c *copiaProva, cambia func()) {
			c.rm.Componi = func(context.Context, string) (net.Conn, error) { cambia(); return nil, errors.New("rifiutata") }
		}},
		{"spazio", CodiceRemotoSpazio, true, func(c *copiaProva, cambia func()) {
			c.srv.Imposta(sftpfinto.Guasti{Liberi: 1000, DopoLista: cambia})
		}},
		{"caricamento già partito", CodiceRemotoCaricamento, true, func(c *copiaProva, cambia func()) {
			c.srv.Imposta(sftpfinto.Guasti{SpazioFinito: 1000, AllaPrimaScrittura: cambia})
		}},
	} {
		t.Run(k.nome, func(t *testing.T) {
			c := nuovaCopiaProva(t)
			at := alle(2026, 11, 26, 2, 30)
			ris, v := c.archivioGrande(t, at, 50_000)
			k.guasto(c, func() {
				if k.cambia {
					if err := TogliConfigRemota(context.Background(), c.d); err != nil {
						t.Error(err)
					}
				}
			})
			_, err := c.copia(t, context.Background(), ris, v, at.Add(10*time.Minute))
			var s *copiaRemotaSaltata
			if k.cambia && k.codice != CodiceRemotoCaricamento {
				if !errors.As(err, &s) || s.motivo != saltataSpenta {
					t.Errorf("non saltata: %v (%s)", err, codice(err))
				}
			} else if err == nil || errors.As(err, &s) || codice(err) != k.codice {
				t.Errorf("errore %v (%s), atteso %s", err, codice(err), k.codice)
			}
			if v := c.sulServer(t); len(v) != 0 {
				t.Errorf("sul server %v", v)
			}
		})
	}
}

// La configurazione si rilegge prima di ogni .pending tolto, non una volta sola.
func TestPendingRilettaPerOgnuno(t *testing.T) {
	c := nuovaCopiaProva(t)
	var nomi []string
	for g := range 3 {
		n := NomeArchivio(alle(2026, 11, 20+g, 2, 30)) + ".pending"
		if err := os.WriteFile(c.srv.Locale(path.Join(cartellaRemota, n)), []byte("mezzo"), 0o600); err != nil {
			t.Fatal(err)
		}
		nomi = append(nomi, n)
	}
	firma, err := LeggiChiaveSFTP(c.dati)
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.rm.collega(context.Background(), firma)
	if err != nil {
		t.Fatal(err)
	}
	defer s.chiudi()
	volte, basta := 0, errors.New("basta")
	tolti, err := s.pulisciPending(cartellaRemota, func() error {
		if volte++; volte > 1 {
			return basta
		}
		return nil
	})
	if !errors.Is(err, basta) || !slices.Equal(tolti, nomi[:1]) || !slices.Equal(c.sulServer(t), nomi[1:]) {
		t.Errorf("tolti %v, rimasti %v: %v", tolti, c.sulServer(t), err)
	}
}

// Il comando dice la stessa cosa a chi guarda, e mai «riuscita».
func TestCopiaSaltataDettaAChiGuarda(t *testing.T) {
	c := nuovaCopiaProva(t)
	at := alle(2026, 11, 26, 2, 30)
	ris, v := c.archivioGrande(t, at, 5000)
	if err := TogliConfigRemota(context.Background(), c.d); err != nil {
		t.Fatal(err)
	}
	dest := c.apri(t)
	defer func() { _ = dest.Chiudi() }()
	var righe strings.Builder
	g := Giro{DB: c.d, Remoto: c.rm, Registro: clock.NuovoFinto(at.Add(10 * time.Minute)),
		Dire: func(r string) error { righe.WriteString(r); return nil }}
	err := g.copiaRemota(context.Background(), dest, ris, v, &EsitoGiro{})
	if err == nil || !strings.Contains(righe.String(), "copia remota saltata: "+saltataSpenta+"\n") || strings.Contains(righe.String(), "RIUSCITA") ||
		strings.Contains(righe.String(), "riuscita") {
		t.Errorf("%v\n%s", err, righe.String())
	}
}
