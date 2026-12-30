package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pulizia"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Slice console (D-227): i comandi della console che scrivono nella cartella dei dati rispettano il giornale delle
// operazioni come restore, import, aggiorna e torna-indietro.

const urlConsole = "https://negozio.esempio.ts.net:8443"

// comandoConsole è un comando della console da provare con la guardia: prepara dà il database (in una cartella
// temporanea sua) e i posti fuori dalla cartella dei dati dove il comando scriverebbe; esegui lo lancia; riesce dice se
// con la guardia che passa il comando deve finire senza errore (prova-backup fuori da una chiavetta vera non riesce,
// ma passa la guardia e scrive la sua riga).
type comandoConsole struct {
	nome    string
	prepara func(t *testing.T) (dbp string, fuori []string)
	esegui  func(ctx context.Context, dbp string, fuori []string, out io.Writer) error
	riesce  bool
}

func comandiConsole() []comandoConsole {
	soloDB := func(f func(t *testing.T) string) func(t *testing.T) (string, []string) {
		return func(t *testing.T) (string, []string) { return f(t), nil }
	}
	return []comandoConsole{
		// Dalla slice 283 (voce 75): con il comando di un aggiornamento ucciso l'aiutante può star spostando proprio questo database.
		{"conferma-ripristino", soloDB(copiaIsolataDaConfermare), func(ctx context.Context, p string, _ []string, out io.Writer) error {
			return confermaRipristino(ctx, opzioniConfermaRipristino{DB: p}, out, strings.NewReader("\nCONFERMO\n"))
		}, true},
		{"reset-link", soloDB(databaseConTitolare), func(ctx context.Context, p string, _ []string, out io.Writer) error {
			return resetLink(ctx, opzioniReset{DB: p, URL: urlConsole}, out)
		}, true},
		{"primo-titolare", soloDB(databaseVuoto), func(ctx context.Context, p string, _ []string, out io.Writer) error {
			return primoTitolare(ctx, opzioniPrimo{DB: p, URL: urlConsole}, out)
		}, true},
		{"invito", soloDB(databaseVuoto), func(ctx context.Context, p string, _ []string, out io.Writer) error {
			return invito(ctx, opzioniInvito{DB: p, URL: urlConsole, Email: "nuovo@esempio.it"}, out)
		}, true},
		{"esporta-dettati", func(t *testing.T) (string, []string) {
			return dbConDettati(t), []string{filepath.Join(t.TempDir(), "dettati.jsonl")}
		}, func(ctx context.Context, p string, fuori []string, out io.Writer) error {
			return esportaDettati(ctx, opzioniEsporta{DB: p, File: fuori[0]}, out)
		}, true},
		{"backup", func(t *testing.T) (string, []string) {
			return databaseConChiave(t), []string{t.TempDir()}
		}, func(ctx context.Context, p string, fuori []string, out io.Writer) error {
			return faiBackup(ctx, opzioniBackup{DB: p, Cartella: fuori[0]}, out)
		}, true},
		{"backup-remoto -togli", soloDB(databaseVuoto), func(ctx context.Context, p string, _ []string, out io.Writer) error {
			return backupRemoto(ctx, opzioniBackupRemoto{DB: p, Togli: true}, out, oraChiave)
		}, true},
		{"prova-backup", func(t *testing.T) (string, []string) {
			return databaseConChiave(t), []string{t.TempDir()}
		}, func(ctx context.Context, p string, fuori []string, out io.Writer) error {
			return provaBackup(ctx, opzioniProvaBackup{DB: p, Chiavetta: fuori[0]}, out)
		}, false},
		{"chiave-backup", soloDB(databaseVuoto), func(_ context.Context, p string, _ []string, out io.Writer) error {
			return chiaveBackup(opzioniChiave{DB: p}, out, oraChiave)
		}, true},
		{"chiave-sftp", soloDB(databaseVuoto), func(_ context.Context, p string, _ []string, out io.Writer) error {
			return chiaveSFTP(opzioniChiaveSFTP{DB: p}, out)
		}, true},
	}
}

// fotografia dà, per ogni voce sotto dir (dir compresa), il tipo, i permessi e l'impronta del contenuto: due
// fotografie uguali vogliono dire nessun file, nessuna riga, nessuna chiave e nessun archivio nuovi o cambiati.
func fotografia(t *testing.T, dir string) string {
	t.Helper()
	var righe []string
	err := filepath.WalkDir(dir, func(p string, v fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && p == dir {
			righe = append(righe, "assente")
			return filepath.SkipAll
		}
		if err != nil {
			return err
		}
		fi, err := v.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		riga := rel + " " + fi.Mode().String()
		if fi.Mode().IsRegular() {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			s := sha256.Sum256(b)
			riga += " " + hex.EncodeToString(s[:])
		}
		righe = append(righe, riga)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(righe)
	return strings.Join(righe, "\n")
}

// lucchettoGiàCreato crea il file del lucchetto del giornale come sull'apparecchio (c'è dalla prima operazione), così
// la fotografia della cartella dei dati confronta solo quello che fa il comando.
func lucchettoGiàCreato(t *testing.T, dati string) {
	t.Helper()
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Rilascia(); err != nil {
		t.Fatal(err)
	}
}

func mettiRichiesta(t *testing.T, dati string) {
	t.Helper()
	c := filepath.Join(dati, filepath.Base(scambio.CartellaRichiesta))
	if err := os.MkdirAll(c, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c, scambio.NomeRichiesta), []byte(`{"formato":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// risolto scrive un giornale interrotto e lo risolve a mano come gestrip giornale risolvi.
func risolto(t *testing.T, dati string) {
	t.Helper()
	mettiGiornale(t, dati, interrottaAlPasso2)
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	if _, err := giornale.Risolvi(l, clock.NuovoFinto(oraGiornale.Add(time.Hour)), "controllato"); err != nil {
		t.Fatal(err)
	}
}

// rifiutoDellaGuardia dice se err è un rifiuto della guardia della console.
func rifiutoDellaGuardia(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, errRoot) || errors.Is(err, giornale.ErrOccupato) ||
		strings.Contains(err.Error(), "GestRip è fermo per il giornale delle operazioni") ||
		strings.Contains(err.Error(), "c'è una richiesta di scambio")
}

// Ogni comando della lista, con root, con il lucchetto del giornale tenuto da un altro, con il giornale che ferma o con
// una richiesta di scambio, si rifiuta con un errore (uscita 1) e non cambia niente: cartella dei dati (database,
// secrets, giornale), posti fuori (archivi, file esportati), uscita. Con un giornale chiuso passa.
func TestComandiConsoleRispettanoIlGiornale(t *testing.T) {
	type rifiuto struct {
		nome      string
		prepara   func(t *testing.T, dati string) func()
		controlla func(t *testing.T, err error, dbp string)
		// senzaLucchetto: il file del lucchetto non c'è prima e non deve esserci dopo (root si rifiuta prima di crearlo).
		senzaLucchetto bool
	}
	// Il comando nel messaggio ha il -db vero (qui mai quello predefinito).
	fermo := func(stato string) func(t *testing.T, err error, dbp string) {
		return func(t *testing.T, err error, dbp string) {
			t.Helper()
			if err == nil || !strings.Contains(err.Error(), "GestRip è fermo per il giornale delle operazioni ("+stato+
				"): prima va risolto (gestrip giornale stato -db "+dbp+"). Non ho fatto niente.") {
				t.Errorf("errore: %v", err)
			}
		}
	}
	tieni := func(t *testing.T, dati string) func() {
		l, err := giornale.Prendi(dati)
		if err != nil {
			t.Fatal(err)
		}
		return func() { _ = l.Rilascia() }
	}
	occupato := func(t *testing.T, err error, _ string) {
		t.Helper()
		if !errors.Is(err, giornale.ErrOccupato) || !strings.Contains(err.Error(), "non ho fatto niente") {
			t.Errorf("errore: %v", err)
		}
	}
	rifiuti := []rifiuto{
		{"root", func(t *testing.T, _ string) func() {
			vecchio := uidEffettivo
			uidEffettivo = func() int { return 0 }
			return func() { uidEffettivo = vecchio }
		}, func(t *testing.T, err error, _ string) {
			t.Helper()
			// La cartella dei dati è dell'utente dei test, non di root: il messaggio lo nomina.
			if !errors.Is(err, errRoot) || !strings.Contains(err.Error(), "sudo -u "+utenteDeiTest(t)+" gestrip") {
				t.Errorf("errore: %v", err)
			}
		}, true},
		{"lucchetto occupato", tieni, occupato, false},
		{"in corso", func(t *testing.T, dati string) func() {
			mettiGiornale(t, dati, interrottaAlPasso2)
			return tieni(t, dati)
		}, occupato, false},
		{"interrotta", func(t *testing.T, dati string) func() { mettiGiornale(t, dati, interrottaAlPasso2); return func() {} },
			fermo("interrotta"), false},
		{"fallita senza ritorno", func(t *testing.T, dati string) func() {
			mettiGiornale(t, dati, func(r *giornale.Registrazione) { r.Esito, r.Errore = giornale.EsitoFallitaSenzaRitorno, "x" })
			return func() {}
		}, fermo("fallita senza ritorno indietro pulito"), false},
		{"illeggibile", func(t *testing.T, dati string) func() {
			if err := os.WriteFile(filepath.Join(dati, giornale.NomeGiornale), []byte(`{"formato":1,"oper`), 0o600); err != nil {
				t.Fatal(err)
			}
			return func() {}
		}, fermo("giornale illeggibile"), false},
		{"richiesta presente", func(t *testing.T, dati string) func() { mettiRichiesta(t, dati); return func() {} },
			func(t *testing.T, err error, dbp string) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), "c'è una richiesta di scambio") ||
					!strings.Contains(err.Error(), "controlla con gestrip giornale stato -db "+dbp+". Non ho fatto niente") {
					t.Errorf("errore: %v", err)
				}
			}, false},
	}
	passa := []struct {
		nome    string
		prepara func(t *testing.T, dati string)
	}{
		{"nessun giornale", func(*testing.T, string) {}},
		{"riuscita", func(t *testing.T, dati string) { mettiGiornale(t, dati, nil) }},
		{"fallita con ritorno pulito", func(t *testing.T, dati string) {
			mettiGiornale(t, dati, func(r *giornale.Registrazione) { r.Esito, r.Errore = giornale.EsitoFallitaConRitorno, "x" })
		}},
		{"risolta a mano", risolto},
	}
	ctx := context.Background()
	for _, c := range comandiConsole() {
		for _, r := range rifiuti {
			t.Run(c.nome+"/"+r.nome, func(t *testing.T) {
				p, fuori := c.prepara(t)
				dati := filepath.Dir(p)
				lucchetto := filepath.Join(dati, giornale.NomeLucchetto)
				if r.senzaLucchetto {
					// databaseConChiave passa da chiave-backup, che ora crea il lucchetto: qui non deve esserci.
					if err := os.Remove(lucchetto); err != nil && !errors.Is(err, fs.ErrNotExist) {
						t.Fatal(err)
					}
				} else {
					lucchettoGiàCreato(t, dati)
				}
				lascia := r.prepara(t, dati)
				defer lascia()
				prima := fotografia(t, dati)
				var primaFuori []string
				for _, f := range fuori {
					primaFuori = append(primaFuori, fotografia(t, f))
				}
				var out bytes.Buffer
				err := c.esegui(ctx, p, fuori, &out)
				r.controlla(t, err, p)
				if _, errL := os.Lstat(lucchetto); r.senzaLucchetto && !errors.Is(errL, fs.ErrNotExist) {
					t.Errorf("file del lucchetto creato prima del rifiuto: %v", errL)
				}
				if out.Len() != 0 {
					t.Errorf("uscita: %q", out.String())
				}
				lascia()
				if dopo := fotografia(t, dati); dopo != prima {
					t.Errorf("cartella dei dati cambiata:\n%s\n→\n%s", prima, dopo)
				}
				for i, f := range fuori {
					if dopo := fotografia(t, f); dopo != primaFuori[i] {
						t.Errorf("%s cambiata:\n%s\n→\n%s", f, primaFuori[i], dopo)
					}
				}
				// Il lucchetto è di nuovo libero.
				l, err := giornale.Prendi(dati)
				if err != nil {
					t.Fatalf("lucchetto dopo il rifiuto: %v", err)
				}
				_ = l.Rilascia()
			})
		}
		for _, s := range passa {
			t.Run(c.nome+"/"+s.nome, func(t *testing.T) {
				p, fuori := c.prepara(t)
				dati := filepath.Dir(p)
				s.prepara(t, dati)
				var out bytes.Buffer
				err := c.esegui(ctx, p, fuori, &out)
				if rifiutoDellaGuardia(err) || (c.riesce && err != nil) {
					t.Fatalf("rifiutato: %v", err)
				}
				l, err := giornale.Prendi(dati)
				if err != nil {
					t.Fatalf("lucchetto dopo il comando: %v", err)
				}
				_ = l.Rilascia()
			})
		}
	}
}

// verifica-backup è lo strumento del tecnico per scegliere il backup da ripristinare: passa anche con il giornale
// fermo o con una richiesta rimasta, ma non da root né con il lucchetto del giornale tenuto da un altro.
func TestVerificaBackupConIlGiornaleFermo(t *testing.T) {
	p := databaseConChiave(t)
	dati := filepath.Dir(p)
	dest := t.TempDir()
	ctx := context.Background()
	if err := faiBackup(ctx, opzioniBackup{DB: p, Cartella: dest}, io.Discard); err != nil {
		t.Fatal(err)
	}
	archivi, _ := filepath.Glob(filepath.Join(dest, "*.tar.age"))
	if len(archivi) != 1 {
		t.Fatalf("archivi: %v", archivi)
	}
	o := opzioniVerificaBackup{DB: p, Archivio: archivi[0]}
	mettiGiornale(t, dati, interrottaAlPasso2)
	mettiRichiesta(t, dati)
	var out bytes.Buffer
	if err := verificaBackup(ctx, o, &out); err != nil || !strings.Contains(out.String(), "verificato: decifrato") {
		t.Fatalf("verifica-backup con il giornale fermo: %v\n%s", err, out.String())
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatalf("lucchetto dopo verifica-backup: %v", err)
	}
	out.Reset()
	if err := verificaBackup(ctx, o, &out); !errors.Is(err, giornale.ErrOccupato) || out.Len() != 0 {
		t.Errorf("verifica-backup con il lucchetto del giornale tenuto: %v", err)
	}
	_ = l.Rilascia()
	vecchio := uidEffettivo
	uidEffettivo = func() int { return 0 }
	defer func() { uidEffettivo = vecchio }()
	if err := verificaBackup(ctx, o, &out); !errors.Is(err, errRoot) || out.Len() != 0 {
		t.Errorf("verifica-backup da root: %v", err)
	}
	// Su una cartella senza il file del lucchetto root si rifiuta prima di crearlo.
	q := databaseVuoto(t)
	if err := verificaBackup(ctx, opzioniVerificaBackup{DB: q, Archivio: archivi[0]}, &out); !errors.Is(err, errRoot) {
		t.Errorf("verifica-backup da root: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(q), giornale.NomeLucchetto)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("verifica-backup da root ha creato il lucchetto: %v", err)
	}
}

// utenteDeiTest è il nome dell'utente che lancia i test (proprietario delle cartelle temporanee).
func utenteDeiTest(t *testing.T) string {
	t.Helper()
	u, err := user.Current()
	if err != nil {
		t.Skipf("utente dei test sconosciuto: %v", err)
	}
	if u.Uid == "0" {
		t.Skip("i test non girano da root")
	}
	return u.Username
}

// Il messaggio di root nomina il proprietario vero della cartella dei dati (sudo -u NOME gestrip …), ma solo se non è
// root; se è root, se la cartella non si legge o se l'utente non si trova, l'utente del servizio dell'installazione
// (gestrip, slice 225a).
func TestRootNominaIlProprietarioDeiDati(t *testing.T) {
	vecchi := []any{uidEffettivo, proprietarioDi, cercaUtente}
	t.Cleanup(func() {
		uidEffettivo = vecchi[0].(func() int)
		proprietarioDi = vecchi[1].(func(string) (uint32, error))
		cercaUtente = vecchi[2].(func(string) (*user.User, error))
	})
	uidEffettivo = func() int { return 0 }
	predefinito := "sudo -u gestrip gestrip"
	casi := []struct {
		nome   string
		prop   func(string) (uint32, error)
		cerca  func(string) (*user.User, error)
		voluto string
	}{
		{"proprietario normale", func(string) (uint32, error) { return 1234, nil }, func(id string) (*user.User, error) {
			if id != "1234" {
				return nil, user.UnknownUserIdError(1)
			}
			return &user.User{Uid: id, Username: "servizio-finto"}, nil
		}, "sudo -u servizio-finto gestrip"},
		{"proprietario root", func(string) (uint32, error) { return 0, nil }, func(id string) (*user.User, error) {
			return &user.User{Uid: id, Username: "root"}, nil
		}, predefinito},
		{"cartella illeggibile", func(string) (uint32, error) { return 0, errors.New("illeggibile inventata") }, user.LookupId,
			predefinito},
		{"utente sconosciuto", func(string) (uint32, error) { return 4321, nil }, func(string) (*user.User, error) {
			return nil, user.UnknownUserIdError(4321)
		}, predefinito},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			proprietarioDi, cercaUtente = c.prop, c.cerca
			p := databaseConTitolare(t)
			err := resetLink(context.Background(), opzioniReset{DB: p, URL: urlConsole}, io.Discard)
			if !errors.Is(err, errRoot) || !strings.Contains(err.Error(), c.voluto) {
				t.Errorf("errore: %v", err)
			}
		})
	}
}

// Il lucchetto del giornale resta tenuto fino alla fine anche per invito: durante il lavoro sul database un altro
// tentativo di prenderlo riceve «occupato»; finito il comando è libero.
func TestInvitoTieneIlLucchettoFinoAllaFine(t *testing.T) {
	p := databaseVuoto(t)
	dati := filepath.Dir(p)
	var visto error
	chiamato := false
	inInvito = func() {
		chiamato = true
		l, err := giornale.Prendi(dati)
		if err == nil {
			_ = l.Rilascia()
		}
		visto = err
	}
	t.Cleanup(func() { inInvito = nil })
	if err := invito(context.Background(), opzioniInvito{DB: p, URL: urlConsole, Email: "nuovo@esempio.it"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !chiamato || !errors.Is(visto, giornale.ErrOccupato) {
		t.Errorf("lucchetto durante invito: chiamato %v, %v", chiamato, visto)
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatalf("lucchetto dopo invito: %v", err)
	}
	_ = l.Rilascia()
}

// Ordine dei lucchetti (come aggiorna): prima quello del giornale, poi quello dei backup. Con tutti e due tenuti da
// altri il rifiuto è quello del giornale; con il solo lucchetto dei backup tenuto il rifiuto è quello dei backup e il
// lucchetto del giornale torna libero.
func TestConsoleOrdineDeiLucchetti(t *testing.T) {
	p := databaseConChiave(t)
	dati := filepath.Dir(p)
	ctx := context.Background()
	comandi := map[string]func() error{
		"backup":       func() error { return faiBackup(ctx, opzioniBackup{DB: p, Cartella: t.TempDir()}, io.Discard) },
		"prova-backup": func() error { return provaBackup(ctx, opzioniProvaBackup{DB: p, Chiavetta: t.TempDir()}, io.Discard) },
		"chiave-sftp":  func() error { return chiaveSFTP(opzioniChiaveSFTP{DB: p}, io.Discard) },
		"verifica-backup": func() error {
			return verificaBackup(ctx, opzioniVerificaBackup{DB: p, Archivio: filepath.Join(dati, "manca.tar.age")}, io.Discard)
		},
	}
	lb, err := backup.PrendiLucchetto(dati)
	if err != nil {
		t.Fatal(err)
	}
	lg, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	for nome, f := range comandi {
		if err := f(); !errors.Is(err, giornale.ErrOccupato) || errors.Is(err, backup.ErrBackupInCorso) {
			t.Errorf("%s con tutti e due i lucchetti tenuti: %v", nome, err)
		}
	}
	_ = lg.Rilascia()
	for nome, f := range comandi {
		if err := f(); !errors.Is(err, backup.ErrBackupInCorso) {
			t.Errorf("%s con il lucchetto dei backup tenuto: %v", nome, err)
		}
		l, err := giornale.Prendi(dati)
		if err != nil {
			t.Fatalf("%s non ha lasciato il lucchetto del giornale: %v", nome, err)
		}
		_ = l.Rilascia()
	}
	_ = lb.Rilascia()
}

// Mentre gira un backup a mano il lucchetto del giornale è tenuto (insieme a quello dei backup): aggiorna si rifiuta
// con «occupato» e la pulizia dei resti salta il giro come occupato; finito il backup tutti e due sono liberi.
func TestBackupAManoTieneIlLucchettoDelGiornale(t *testing.T) {
	pa := nuovaProvaAggiorna(t)
	if err := chiaveBackup(opzioniChiave{DB: pa.db}, io.Discard, oraChiave); err != nil {
		t.Fatal(err)
	}
	dati := pa.dati
	dentro, via := make(chan struct{}), make(chan struct{})
	vecchia := verificaArchivio
	verificaArchivio = func(ctx context.Context, d, a string) (backup.Verificato, error) {
		close(dentro)
		<-via
		return vecchia(ctx, d, a)
	}
	t.Cleanup(func() { verificaArchivio = vecchia })
	fatto := make(chan error, 1)
	go func() {
		fatto <- faiBackup(context.Background(), opzioniBackup{DB: pa.db, Cartella: t.TempDir()}, io.Discard)
	}()
	select {
	case <-dentro:
	case err := <-fatto:
		t.Fatalf("backup finito prima della verifica: %v", err)
	}
	if _, err := pa.esegui(); !errors.Is(err, giornale.ErrOccupato) {
		t.Errorf("aggiorna durante il backup a mano: %v", err)
	}
	pu := &pulizia.Pulitore{Dati: dati, Database: "gestrip.db", FileStato: pa.fileStato}
	if es, err := pu.Giro(context.Background(), time.Now()); err != nil || !es.Occupato {
		t.Errorf("pulizia durante il backup a mano: %+v %v", es, err)
	}
	close(via)
	if err := <-fatto; err != nil {
		t.Fatal(err)
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatalf("lucchetto del giornale dopo il backup: %v", err)
	}
	_ = l.Rilascia()
}

// Con un altro collegamento che tiene aperto il database (come serve acceso) backup e invito funzionano: la guardia
// prende solo i lucchetti del giornale e dei backup, non il database.
func TestConsoleConIlDatabaseAperto(t *testing.T) {
	p := databaseConChiave(t)
	d, err := db.Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	var n int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM utenti`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := faiBackup(ctx, opzioniBackup{DB: p, Cartella: t.TempDir()}, io.Discard); err != nil {
		t.Errorf("backup: %v", err)
	}
	var out bytes.Buffer
	if err := invito(ctx, opzioniInvito{DB: p, URL: urlConsole, Email: "nuovo@esempio.it"}, &out); err != nil {
		t.Errorf("invito: %v", err)
	}
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM utenti WHERE email = 'nuovo@esempio.it'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("invito non visto dall'altro collegamento: %d %v", n, err)
	}
}

// esporta-dettati dice i rifiuti della guardia senza percorsi: né la cartella del lucchetto né il -db nel comando.
func TestEsportaDettatiRifiutiSenzaPercorsi(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cartella-del-cliente", "gestrip.db")
	for _, err := range []error{
		&giornaleFermoConsole{stato: giornale.Interrotta, db: p},
		&richiestaConsole{db: p},
		fmt.Errorf("%w (lucchetto delle operazioni in %s): non ho fatto niente", giornale.ErrOccupato, filepath.Dir(p)),
	} {
		m := messaggioEsportazione(err)
		if strings.Contains(m, "cartella-del-cliente") || !strings.HasPrefix(m, "Esportazione non fatta: ") ||
			!strings.Contains(strings.ToLower(m), "non ho fatto niente") {
			t.Errorf("%q", m)
		}
	}
}

// Slice console (D-227), buchi trovati dalle mutazioni: rami dei comandi, lucchetto tenuto fino alla fine per ogni
// comando, richiesta che non si riesce a guardare, testi dei messaggi.

// comandiConsoleRami sono i rami dei comandi della console che comandiConsole non prova: backup -chiavetta,
// prova-backup -remota e backup-remoto che configura (qui con un campo sbagliato: con la guardia che passa il comando
// finisce con un errore suo, senza rete).
func comandiConsoleRami() []comandoConsole {
	return []comandoConsole{
		{"backup -chiavetta", func(t *testing.T) (string, []string) {
			return databaseConChiave(t), []string{t.TempDir()}
		}, func(ctx context.Context, p string, fuori []string, out io.Writer) error {
			return faiBackup(ctx, opzioniBackup{DB: p, Chiavetta: fuori[0]}, out)
		}, false},
		{"prova-backup -remota", func(t *testing.T) (string, []string) { return databaseConChiave(t), nil },
			func(ctx context.Context, p string, _ []string, out io.Writer) error {
				return provaBackup(ctx, opzioniProvaBackup{DB: p, Remota: true}, out)
			}, false},
		{"backup-remoto (configura)", func(t *testing.T) (string, []string) { return databaseVuoto(t), nil },
			func(ctx context.Context, p string, _ []string, out io.Writer) error {
				return backupRemoto(ctx, opzioniBackupRemoto{DB: p, Host: "", Porta: 23, Utente: "u1", Cartella: "gestrip"}, out, oraChiave)
			}, false},
	}
}

// Ogni ramo, con root, con il lucchetto del giornale tenuto, con il giornale fermo o con una richiesta, si rifiuta con
// l'errore della guardia, senza uscita e senza toccare la cartella dei dati; con un giornale chiuso il rifiuto, se c'è,
// non è della guardia.
func TestComandiConsoleRamiRispettanoIlGiornale(t *testing.T) {
	ctx := context.Background()
	casi := []struct {
		nome    string
		prepara func(t *testing.T, dati string) func()
		voluto  func(err error) bool
	}{
		{"root", func(t *testing.T, _ string) func() {
			vecchio := uidEffettivo
			uidEffettivo = func() int { return 0 }
			return func() { uidEffettivo = vecchio }
		}, func(err error) bool { return errors.Is(err, errRoot) }},
		{"lucchetto occupato", func(t *testing.T, dati string) func() {
			l, err := giornale.Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, func(err error) bool { return errors.Is(err, giornale.ErrOccupato) }},
		{"interrotta", func(t *testing.T, dati string) func() { mettiGiornale(t, dati, interrottaAlPasso2); return func() {} },
			func(err error) bool { var f *giornaleFermoConsole; return errors.As(err, &f) }},
		{"richiesta presente", func(t *testing.T, dati string) func() { mettiRichiesta(t, dati); return func() {} },
			func(err error) bool { var r *richiestaConsole; return errors.As(err, &r) }},
	}
	for _, c := range comandiConsoleRami() {
		for _, k := range casi {
			t.Run(c.nome+"/"+k.nome, func(t *testing.T) {
				p, fuori := c.prepara(t)
				dati := filepath.Dir(p)
				lucchettoGiàCreato(t, dati)
				lascia := k.prepara(t, dati)
				defer lascia()
				prima := fotografia(t, dati)
				var primaFuori []string
				for _, f := range fuori {
					primaFuori = append(primaFuori, fotografia(t, f))
				}
				var out bytes.Buffer
				if err := c.esegui(ctx, p, fuori, &out); !k.voluto(err) {
					t.Errorf("errore: %v", err)
				}
				if out.Len() != 0 {
					t.Errorf("uscita: %q", out.String())
				}
				lascia()
				if dopo := fotografia(t, dati); dopo != prima {
					t.Errorf("cartella dei dati cambiata:\n%s\n→\n%s", prima, dopo)
				}
				for i, f := range fuori {
					if dopo := fotografia(t, f); dopo != primaFuori[i] {
						t.Errorf("%s cambiata", f)
					}
				}
			})
		}
		t.Run(c.nome+"/nessun giornale", func(t *testing.T) {
			p, fuori := c.prepara(t)
			if err := c.esegui(ctx, p, fuori, io.Discard); rifiutoDellaGuardia(err) {
				t.Fatalf("rifiutato: %v", err)
			}
		})
	}
}

// spiaLucchetto è un'uscita che, a ogni scrittura, guarda se il lucchetto del giornale in dati è ancora tenuto.
type spiaLucchetto struct {
	t                 *testing.T
	dati              string
	scritture, libero int
}

func (s *spiaLucchetto) Write(b []byte) (int, error) {
	s.scritture++
	l, err := giornale.Prendi(s.dati)
	if err == nil {
		s.libero++
		_ = l.Rilascia()
	} else if !errors.Is(err, giornale.ErrOccupato) {
		s.t.Errorf("lucchetto: %v", err)
	}
	return len(b), nil
}

// Il lucchetto del giornale resta tenuto fino alla fine del comando, anche mentre il comando scrive la sua uscita (che
// viene dopo il lavoro): ogni comando della console, ogni ramo.
func TestComandiConsoleTengonoIlLucchettoFinoAllUscita(t *testing.T) {
	ctx := context.Background()
	verifica := comandoConsole{"verifica-backup", func(t *testing.T) (string, []string) {
		p := databaseConChiave(t)
		dest := t.TempDir()
		if err := faiBackup(ctx, opzioniBackup{DB: p, Cartella: dest}, io.Discard); err != nil {
			t.Fatal(err)
		}
		archivi, _ := filepath.Glob(filepath.Join(dest, "*.tar.age"))
		if len(archivi) != 1 {
			t.Fatalf("archivi: %v", archivi)
		}
		return p, archivi
	}, func(ctx context.Context, p string, fuori []string, out io.Writer) error {
		return verificaBackup(ctx, opzioniVerificaBackup{DB: p, Archivio: fuori[0]}, out)
	}, true}
	for _, c := range append(append(comandiConsole(), comandiConsoleRami()...), verifica) {
		t.Run(c.nome, func(t *testing.T) {
			p, fuori := c.prepara(t)
			s := &spiaLucchetto{t: t, dati: filepath.Dir(p)}
			err := c.esegui(ctx, p, fuori, s)
			if rifiutoDellaGuardia(err) {
				t.Fatalf("rifiutato: %v", err)
			}
			if s.scritture == 0 {
				t.Skipf("niente uscita (%v)", err)
			}
			if s.libero != 0 {
				t.Errorf("lucchetto libero in %d scritture su %d", s.libero, s.scritture)
			}
		})
	}
}

// Una richiesta di scambio che non si riesce a guardare (cartella non leggibile) o che è un collegamento rotto è un
// rifiuto come una richiesta presente.
func TestConsoleRichiestaNonLeggibile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano")
	}
	for _, c := range comandiConsole() {
		t.Run(c.nome+"/cartella non leggibile", func(t *testing.T) {
			p, fuori := c.prepara(t)
			dati := filepath.Dir(p)
			cartella := filepath.Join(dati, filepath.Base(scambio.CartellaRichiesta))
			if err := os.MkdirAll(cartella, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(cartella, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(cartella, 0o700) })
			var out bytes.Buffer
			err := c.esegui(context.Background(), p, fuori, &out)
			var r *richiestaConsole
			if !errors.As(err, &r) || out.Len() != 0 {
				t.Errorf("errore: %v, uscita %q", err, out.String())
			}
		})
		t.Run(c.nome+"/collegamento rotto", func(t *testing.T) {
			p, fuori := c.prepara(t)
			dati := filepath.Dir(p)
			cartella := filepath.Join(dati, filepath.Base(scambio.CartellaRichiesta))
			if err := os.MkdirAll(cartella, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(dati, "manca"), filepath.Join(cartella, scambio.NomeRichiesta)); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := c.esegui(context.Background(), p, fuori, &out)
			var r *richiestaConsole
			if !errors.As(err, &r) || out.Len() != 0 {
				t.Errorf("errore: %v, uscita %q", err, out.String())
			}
		})
	}
}

// Il proprietario si cerca sulla cartella dei dati (non sul file -db) e un nome vuoto vale come utente sconosciuto.
func TestRootProprietarioDellaCartella(t *testing.T) {
	vecchi := []any{uidEffettivo, proprietarioDi, cercaUtente}
	t.Cleanup(func() {
		uidEffettivo = vecchi[0].(func() int)
		proprietarioDi = vecchi[1].(func(string) (uint32, error))
		cercaUtente = vecchi[2].(func(string) (*user.User, error))
	})
	uidEffettivo = func() int { return 0 }
	p := databaseConTitolare(t)
	var guardato []string
	proprietarioDi = func(q string) (uint32, error) { guardato = append(guardato, q); return 1234, nil }
	cercaUtente = func(id string) (*user.User, error) { return &user.User{Uid: id, Username: "  "}, nil }
	err := resetLink(context.Background(), opzioniReset{DB: p, URL: urlConsole}, io.Discard)
	if !errors.Is(err, errRoot) || !strings.Contains(err.Error(), "sudo -u gestrip gestrip") {
		t.Errorf("nome vuoto: %v", err)
	}
	if len(guardato) != 1 || guardato[0] != filepath.Dir(p) {
		t.Errorf("proprietario guardato su %q, voluto %q", guardato, filepath.Dir(p))
	}
	// Gli agganci veri: il proprietario è l'uid (non il gruppo) e il nome si cerca per uid.
	proprietarioDi, cercaUtente = vecchi[1].(func(string) (uint32, error)), vecchi[2].(func(string) (*user.User, error))
	if u, err := cercaUtente("0"); err != nil || u.Username != "root" {
		t.Errorf("cercaUtente(0): %v %v", u, err)
	}
	dir := t.TempDir()
	gruppi, _ := os.Getgroups()
	for _, g := range gruppi {
		if g != os.Getgid() && g != os.Getuid() && os.Chown(dir, -1, g) == nil {
			break
		}
	}
	if uid, err := proprietarioDi(dir); err != nil || uid != uint32(os.Getuid()) {
		t.Errorf("proprietarioDi: %d %v, voluto %d", uid, err, os.Getuid())
	}
	// errRoot (gli altri comandi) dà lo stesso testo con l'utente del servizio dell'installazione.
	if !strings.Contains(errRoot.Error(), "sudo -u gestrip gestrip …") {
		t.Errorf("errRoot: %v", errRoot)
	}
}

// esporta-dettati tiene lo stato del giornale nel suo messaggio, e il rifiuto «occupato» nomina i comandi della
// console fra le operazioni che tengono il lucchetto.
func TestConsoleMessaggiDeiRifiuti(t *testing.T) {
	m := messaggioEsportazione(&giornaleFermoConsole{stato: giornale.FallitaSenzaRitorno, db: "/x/gestrip.db"})
	if !strings.Contains(m, "("+giornale.FallitaSenzaRitorno.String()+")") || strings.HasSuffix(m, "..") {
		t.Errorf("%q", m)
	}
	// Il rifiuto di root è della guardia (lo dice com'è, con il proprietario), non un «occupato».
	root := &rootConsole{utente: "servizio-finto"}
	if errors.Is(root, giornale.ErrOccupato) {
		t.Errorf("root è anche occupato")
	}
	if m := messaggioEsportazione(root); !strings.HasPrefix(m, "Esportazione non fatta: ") || !strings.Contains(m, "sudo -u servizio-finto gestrip") {
		t.Errorf("%q", m)
	}
	if !strings.Contains(giornale.ErrOccupato.Error(), "un comando della console") {
		t.Errorf("ErrOccupato: %v", giornale.ErrOccupato)
	}
}
