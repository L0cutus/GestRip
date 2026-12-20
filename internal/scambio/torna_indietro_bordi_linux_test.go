package scambio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Altri bordi del torna-indietro (slice 214, D-224), aggiunti dopo i mutanti: conto dei saltati, esiti non scritti,
// segnali, fsync, archivio media cambiato durante la fermata, sottocartelle troppo annidate, collegamenti e cartelle
// cambiati durante il lavoro, umask.

// servizioConFermata: alla prima fermata (quella dell'attuale) chiama prima e poi ferma come il finto.
type servizioConFermata struct {
	servizioFinto
	prima *func()
}

func (s servizioConFermata) Ferma(ctx context.Context) error {
	if f := *s.prima; f != nil {
		*s.prima = nil
		f()
	}
	return s.servizioFinto.Ferma(ctx)
}

// servizioCheGuardaLAvvio: ricorda se l'avvio ha ricevuto un contesto già annullato.
type servizioCheGuardaLAvvio struct {
	servizioFinto
	annullato *bool
}

func (s servizioCheGuardaLAvvio) Avvia(ctx context.Context) error {
	if ctx.Err() != nil {
		*s.annullato = true
	}
	return s.servizioFinto.Avvia(ctx)
}

// Una voce saltata sola si conta anche lei nel messaggio.
func TestTornaIndietroUnaVoceSaltata(t *testing.T) {
	p := nuovaProvaTorna(t)
	if err := os.Symlink("/etc/passwd", filepath.Join(p.media(), "collegamento")); err != nil {
		t.Fatal(err)
	}
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatal(esito, err)
	}
	if s, _ := p.stato(t); !strings.Contains(s.UltimoScambio.Messaggio, "; 1 voci dell'archivio media saltate") {
		t.Fatalf("messaggio %q", s.UltimoScambio.Messaggio)
	}
}

// «ritorno-in-corso» non scritto: la versione di prima non si avvia (senza l'esito non passerebbe il giornale).
// «ritornato» non scritto: l'esito resta «ritorno-in-corso» con l'errore.
func TestTornaIndietroEsitoNonScritto(t *testing.T) {
	for _, quale := range []string{aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato} {
		t.Run(quale, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			vero := p.a.registra
			p.a.registra = func(file string, sc aggiorna.Scambio) error {
				if sc.Esito == quale {
					return errFinto
				}
				return vero(file, sc)
			}
			esito, err := p.a.esegui(context.Background())
			if !errors.Is(err, errFinto) {
				t.Fatalf("errore %v", err)
			}
			if quale == aggiorna.EsitoRitornoInCorso {
				for _, c := range p.chiamate {
					if c == "avvia" {
						t.Fatalf("avviata senza «ritorno-in-corso»: %v", p.chiamate)
					}
				}
				return
			}
			if esito != aggiorna.EsitoRitornoInCorso {
				t.Fatalf("esito %q", esito)
			}
		})
	}
}

// Un segnale durante il controllo della versione di prima lo tronca davvero (il contesto del controllo si annulla).
func TestTornaIndietroSegnaleDuranteIlControllo(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.segnaleIn = "salute"
	inizio := time.Now()
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "interrotto da un segnale durante il controllo")
	if !strings.Contains(err.Error(), context.Canceled.Error()) || time.Since(inizio) > 5*time.Second {
		t.Fatalf("controllo non troncato dal segnale: %v", err)
	}
}

// Un segnale prima dell'avvio (durante lo scambio di current) non annulla l'avvio della versione di prima; tronca
// solo il controllo.
func TestTornaIndietroSegnalePrimaDellAvvio(t *testing.T) {
	p := nuovaProvaTorna(t)
	annullato := false
	p.a.servizio = servizioCheGuardaLAvvio{servizioFinto{p.prova}, &annullato}
	p.a.scambia = func(radice, v string) error {
		if err := aggiorna.Scambia(radice, v); err != nil {
			return err
		}
		if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
			return err
		}
		time.Sleep(300 * time.Millisecond)
		return nil
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, "interrotto da un segnale")
	if annullato {
		t.Fatal("avvio con il contesto annullato dal segnale")
	}
	if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
		t.Fatal("passi non fatti")
	}
}

// contaPer conta gli fsync per cartella.
func contaPer(cartelle []string) map[string]int {
	n := map[string]int{}
	for _, c := range cartelle {
		n[c]++
	}
	return n
}

// Il giro buono rende durevole ogni cartella toccata: la cartella dei dati (messi-da-parte creata, database rimesso),
// messi-da-parte (cartella nuova dentro), la cartella messa da parte (media/ creata, database arrivato), ogni cartella
// dei media collegati e quella della copia.
func TestTornaIndietroFsync(t *testing.T) {
	p := nuovaProvaTorna(t)
	cartelle := p.contaFsync(t)
	esito, err := p.a.esegui(context.Background())
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatal(esito, err)
	}
	d := p.a.cartellaDati
	n := contaPer(*cartelle)
	messa := filepath.Join(d, cartellaMessaAtteso)
	attesi := map[string]int{
		d: 2, filepath.Join(d, CartellaMessiDaParte): 1, messa: 2,
		filepath.Join(d, CartellaCopie, idRiferimento): 1,
	}
	for _, sotto := range []string{"", "aa", "aa/bb", "x", "x/y", "x/y/z"} {
		attesi[filepath.Join(messa, CartellaMedia, sotto)] = 1
	}
	for c, v := range attesi {
		if n[c] != v {
			t.Fatalf("fsync di %s: %d volte, attese %d (%v)", c, n[c], v, *cartelle)
		}
	}
}

// Le rinomine disfatte si rendono durevoli in tutte e due le cartelle: quella dei dati e quella messa da parte.
func TestTornaIndietroDisfaConFsync(t *testing.T) {
	p := nuovaProvaTorna(t)
	cartelle := p.contaFsync(t)
	n := 0
	p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
		n++
		if n == 3 {
			return errFinto
		}
		return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "database non rimesso")
	p.nienteToccato(t)
	c := contaPer(*cartelle)
	d := p.a.cartellaDati
	if c[d] != 2 || c[filepath.Join(d, cartellaMessaAtteso)] != 2 {
		t.Fatalf("fsync %v", *cartelle)
	}
}

// L'archivio media cambiato durante la fermata (sparito, sostituito da un collegamento a sé stesso, sostituito da
// un'altra cartella): niente collegamenti, «fallito-prima», database e current non toccati.
func TestTornaIndietroMediaCambiatoDuranteLaFermata(t *testing.T) {
	for nome, cambia := range map[string]func(t *testing.T, p *provaTorna){
		"sparito": func(t *testing.T, p *provaTorna) {
			if err := os.RemoveAll(p.media()); err != nil {
				t.Fatal(err)
			}
		},
		"collegamento alla stessa cartella": func(t *testing.T, p *provaTorna) {
			if err := os.Rename(p.media(), p.media()+"-vera"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(CartellaMedia+"-vera", p.media()); err != nil {
				t.Fatal(err)
			}
		},
		"un'altra cartella": func(t *testing.T, p *provaTorna) {
			if err := os.Rename(p.media(), p.media()+"-vecchia"); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(p.media(), 0o700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			f := func() { cambia(t, p) }
			p.a.servizio = servizioConFermata{servizioFinto{p.prova}, &f}
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "collegamenti dell'archivio media non riusciti")
			p.nienteToccato(t)
		})
	}
}

// Un archivio media con troppe sottocartelle annidate si rifiuta («fallito-prima»).
func TestTornaIndietroMediaTroppoProfondo(t *testing.T) {
	p := nuovaProvaTorna(t)
	dir := p.media()
	for range profonditaMassimaMedia + 1 {
		dir = filepath.Join(dir, "d")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "troppe sottocartelle")
	p.nienteToccato(t)
}

// Il nome collegato che non è il file visto (cambiato durante il lavoro) si rifiuta.
func TestTornaIndietroCollegamentoNonEIlFileVisto(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.collega = func(_ int, _ string, dfdA int, nome string) error {
		fd, err := unix.Openat(dfdA, nome, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_CLOEXEC, 0o600)
		if err != nil {
			return err
		}
		return unix.Close(fd)
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "non è il file visto")
	p.nienteToccato(t)
}

// Una sottocartella dei media diversa da quella vista da fstatat (cambiata durante il lavoro) si rifiuta.
func TestTornaIndietroSottocartellaCambiata(t *testing.T) {
	p := nuovaProvaTorna(t)
	aa := filepath.Join(p.media(), "aa")
	p.a.fstat = func(fd int, st *statoFile) error {
		if err := unix.Fstat(fd, st); err != nil {
			return err
		}
		if dove, _ := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd)); dove == aa {
			st.Ino++
		}
		return nil
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "è cambiata durante il lavoro")
	p.nienteToccato(t)
}

// La cartella messa da parte sostituita da un collegamento simbolico a sé stessa (stesso inode se lo si seguisse):
// si rifiuta lo stesso.
func TestTornaIndietroCartellaMessaCollegamento(t *testing.T) {
	p := nuovaProvaTorna(t)
	messa := filepath.Join(p.a.cartellaDati, cartellaMessaAtteso)
	p.a.dopoIMedia = func() {
		if err := os.Rename(messa, messa+"-vera"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Base(messa)+"-vera", messa); err != nil {
			t.Fatal(err)
		}
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "non è più quella dei media")
	p.nienteToccato(t)
}

// La cartella appena creata che non è di chi la crea (sostituita nel frattempo) si rifiuta.
func TestTornaIndietroCartellaCreataCambiata(t *testing.T) {
	p := nuovaProvaTorna(t)
	messi := filepath.Join(p.a.cartellaDati, CartellaMessiDaParte)
	p.a.fstat = func(fd int, st *statoFile) error {
		if err := unix.Fstat(fd, st); err != nil {
			return err
		}
		if dove, _ := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd)); dove == messi {
			st.Uid++
		}
		return nil
	}
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoFallitoPrima, esito, err, "appena creata è stata cambiata")
	p.nienteToccato(t)
}

// Le cartelle nuove sono 0700 qualunque sia la umask (anche una che toglie la scrittura al proprietario).
func TestTornaIndietroCartelleNuoveConLaUmask(t *testing.T) {
	p := nuovaProvaTorna(t)
	vecchia := syscall.Umask(0o277)
	esito, err := p.a.esegui(context.Background())
	syscall.Umask(vecchia)
	if esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatal(esito, err)
	}
	for _, c := range []string{CartellaMessiDaParte, cartellaMessaAtteso, p.messa(CartellaMedia), p.messa("media/x/y")} {
		fi, err := os.Lstat(filepath.Join(p.a.cartellaDati, c))
		if err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("%s: %v %v", c, fi, err)
		}
	}
}

// collegaSenzaSeguire su un collegamento simbolico collega lui, non il file a cui punta.
func TestCollegaSenzaSeguire(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", filepath.Join(dir, "l")); err != nil {
		t.Fatal(err)
	}
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Close(fd) }()
	if err := collegaSenzaSeguire(fd, "l", fd, "m"); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(filepath.Join(dir, "m"))
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("collegato il file puntato: %v %v", fi, err)
	}
}

// fstatConUidCambiato: fstat che fa sembrare di un altro utente la cartella dove.
func fstatConUidCambiato(dove string) func(int, *statoFile) error {
	return func(fd int, st *statoFile) error {
		if err := unix.Fstat(fd, st); err != nil {
			return err
		}
		if p, _ := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd)); p == dove {
			st.Uid++
		}
		return nil
	}
}

// Altri rifiuti prima della fermata, come in TestTornaIndietroRifiuti: «fallito», servizio mai toccato, niente messo
// da parte.
func TestTornaIndietroAltriRifiuti(t *testing.T) {
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaTorna)
		dice    string
	}{
		{"database scrivibile dal gruppo", func(t *testing.T, p *provaTorna) {
			if err := os.Chmod(filepath.Join(p.a.cartellaDati, NomeDatabase), 0o620); err != nil {
				t.Fatal(err)
			}
		}, "permessi giusti"},
		{"media di un altro utente", func(t *testing.T, p *provaTorna) {
			p.a.fstat = fstatConUidCambiato(p.media())
		}, "non è una cartella dell'utente del servizio"},
		{"messi-da-parte di un altro utente", func(t *testing.T, p *provaTorna) {
			messi := filepath.Join(p.a.cartellaDati, CartellaMessiDaParte)
			if err := os.Mkdir(messi, 0o700); err != nil {
				t.Fatal(err)
			}
			p.a.fstat = fstatConUidCambiato(messi)
		}, CartellaMessiDaParte + " deve essere"},
		{"messi-da-parte collegamento a una cartella 0700", func(t *testing.T, p *provaTorna) {
			vera := filepath.Join(t.TempDir(), "vera")
			if err := os.Mkdir(vera, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(vera, filepath.Join(p.a.cartellaDati, CartellaMessiDaParte)); err != nil {
				t.Fatal(err)
			}
		}, "collegamento simbolico non va"},
		{"aggiornamento da una versione a sé stessa", func(t *testing.T, p *provaTorna) {
			p.registraStato(t, aggiorna.EsitoRiuscito, idRiferimento, "1.3.0", "1.3.0")
			p.richiediTorna(t, "1.3.0", idRiferimento)
		}, "si torna solo alla versione"},
		{"riprova verso un'altra versione", func(t *testing.T, p *provaTorna) {
			if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallito,
				Id: "11111111111111111111111111111111", Da: "1.3.0", A: "1.2.0", Messaggio: "x", Riferimento: idRiferimento,
				Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)}); err != nil {
				t.Fatal(err)
			}
		}, "non riprovo"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			c.prepara(t, p)
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoFallito, esito, err, c.dice)
			p.nessunServizio(t)
			p.nienteMessoDaParte(t)
			p.nienteToccato(t)
		})
	}
}

// Un'uscita di `versione` troppo lunga si rifiuta anche se il pezzo tenuto (MassimoUscitaVersione byte, tagliato
// proprio a fine riga) sarebbe valido.
func TestControlloVersioneTroppaAFineRiga(t *testing.T) {
	// "1.3.0\n" (6 byte) e 25 righe "sa: abcde\n" (10 byte) fanno 256 byte giusti; poi altre righe.
	if MassimoUscitaVersione != 256 {
		t.Skip("il conto delle righe vale per 256 byte")
	}
	corpo := `echo 1.3.0; i=0; while [ $i -lt 30 ]; do echo "sa: abcde"; i=$((i+1)); done`
	if err := versioneDiProva.Controlla(context.Background(), copione(t, corpo), "1.3.0", "", utenteDiProva); err == nil {
		t.Fatal("uscita troppo lunga accettata")
	}
}
