package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/sftpfinto"
)

// Gli archivi rimasti senza riga dopo un ritorno (slice 271, D-268). Orologio finto, dati e archivi inventati, chiavetta
// finta della 123, server SFTP finto. L'aiutante non gira qui: il ritorno è quello che lascia sul disco (il database
// messo da parte con i suoi vicini, la copia di CopiaPerIlRitorno al suo posto).

var idRitorno = strings.Repeat("a1", 16)

func ist(t time.Time) string { return t.UTC().Format(db.FormatoIstante) }

// fotoFile è nome → impronta e ora di modifica di tutti i file sotto dir.
func fotoFile(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	if err := filepath.WalkDir(dir, func(p string, x fs.DirEntry, err error) error {
		if err != nil || x.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fi, err := x.Info()
		m[p] = fmt.Sprintf("%x %v", sha256.Sum256(b), fi.ModTime())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return m
}

func fotoUguali(a, b map[string]string) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

// mettiDaParte copia il database aperto d, con il -wal com'è sul disco (come dopo un processo ucciso), in
// messi-da-parte/<quando>-<id>. Dà la cartella.
func mettiDaParte(t *testing.T, dati string, d *db.DB, id string, quando time.Time) string {
	t.Helper()
	dir := filepath.Join(dati, scambio.CartellaMessiDaParte, quando.UTC().Format(scambio.FormatoTimbroMessiDaParte)+"-"+id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", "-wal", "-shm"} {
		b, err := os.ReadFile(d.Percorso() + s)
		if err != nil || (s == "-wal" && len(b) == 0) {
			t.Fatalf("%s: %d byte, %v", s, len(b), err)
		}
		if err := os.WriteFile(filepath.Join(dir, scambio.NomeDatabase+s), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func righeDiPrima(t *testing.T, d *db.DB, destinazione string) []db.ArchivioSoloRotazione {
	t.Helper()
	v, err := db.ArchiviSoloRotazione(context.Background(), d.Lettura, destinazione)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// notti scrive nello storico quante notti di backup dal giorno dopo dal.
func notti(t *testing.T, d *db.DB, dal time.Time, quante int) {
	t.Helper()
	for i := 1; i <= quante; i++ {
		g := dal.In(clock.Roma).AddDate(0, 0, i)
		riga(t, d, AvvioAutomatico, g.Format(time.DateOnly), EsitoOK, alle(g.Year(), g.Month(), g.Day(), 2, 35))
	}
}

func resti(t *testing.T, dati string) []string {
	t.Helper()
	v, err := filepath.Glob(filepath.Join(dati, prefissoRecupero+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// registroProva raccoglie le righe del registro di serve.
func registroProva(n *Notturno) *strings.Builder {
	var b strings.Builder
	n.ConRegistro(slog.New(slog.NewTextHandler(&b, nil)))
	return &b
}

// Il giro intero con backup veri: una notte, la copia per il ritorno, altre due notti, il ritorno. Il lavoro notturno
// annota i due archivi (le cui righe stanno solo nel -wal messo da parte), senza toccare l'originale; dopo un riavvio
// non li raddoppia. La novantesima notte ci sono ancora, la notte dopo si tolgono e i backup di adesso restano.
func TestDopoUnRitorno(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 9, 1, 2, 30))
	ctx := context.Background()
	giro := func(n *Notturno, at time.Time) string {
		t.Helper()
		pn.o.Imposta(at)
		e, fatto, err := n.Giro(ctx)
		if err != nil || !fatto || e.Esito != EsitoOK {
			t.Fatalf("giro del %v: %+v %v %v", at, e, fatto, err)
		}
		return filepath.Base(e.Archivio)
	}
	uno := giro(pn.n, alle(2026, 9, 1, 2, 30))
	vecchio := pn.p.s.DB
	copia := filepath.Join(t.TempDir(), "copia.db")
	if err := vecchio.CopiaPerIlRitorno(ctx, copia, pn.o); err != nil {
		t.Fatal(err)
	}
	due, tre := giro(pn.n, alle(2026, 9, 2, 2, 30)), giro(pn.n, alle(2026, 9, 3, 2, 30))
	ritorno := alle(2026, 9, 3, 23, 5)
	messa := mettiDaParte(t, pn.p.dir, vecchio, idRitorno, ritorno)
	if err := vecchio.Chiudi(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(copia, vecchio.Percorso()); err != nil {
		t.Fatal(err)
	}
	d, err := db.Apri(vecchio.Percorso())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	prima := fotoFile(t, messa)

	pn.o.Imposta(alle(2026, 9, 3, 23, 6))
	n := NuovoNotturno(d, pn.p.s.Archivio, pn.s.chiavetta, pn.o)
	a := &aspettaFinta{giri: 1}
	n.Lavoro(ctx, a.aspetta)
	v := righeDiPrima(t, d, db.DestinazioneChiavetta)
	if len(v) != 2 || filepath.Base(v[0].Archivio) != due || filepath.Base(v[1].Archivio) != tre || v[0].Ritorno != idRitorno ||
		!v[0].RitornatoIl.Equal(ritorno) || !v[0].ScadeIl.Equal(ritorno.AddDate(0, 0, 90)) {
		t.Fatalf("righe %+v", v)
	}
	if !fotoUguali(prima, fotoFile(t, messa)) || len(resti(t, pn.p.dir)) != 0 {
		t.Errorf("messi da parte cambiati, o resti %v", resti(t, pn.p.dir))
	}
	n = NuovoNotturno(d, pn.p.s.Archivio, pn.s.chiavetta, pn.o)
	volte := 0
	dopoCopiaMesso = func(string) { volte++ }
	defer func() { dopoCopiaMesso = nil }()
	n.recuperoProtetto(ctx)
	pn.o.Sposta(48 * time.Hour)
	n.recuperoProtetto(ctx)
	if volte != 0 {
		t.Errorf("già annotato, ma ricopiato %d volte", volte)
	}
	if v := righeDiPrima(t, d, db.DestinazioneChiavetta); len(v) != 2 || !n.recuperato {
		t.Errorf("dopo un riavvio %d righe", len(v))
	}

	// Le notti dal 4/9 all'1/12 sono 89 nello storico, quella del 2/12 (la novantesima) è vera ma è prima delle 90
	// giornate intere; il 3/12 e il 4/12 se ne toglie uno per notte.
	notti(t, d, ritorno, 89)
	giro(n, alle(2026, 12, 2, 2, 30))
	if v := voceDi(t, pn.s.chiavetta); !slices.Contains(v, due) || !slices.Contains(v, tre) {
		t.Fatalf("tolti prima dei 90 giorni: %v", v)
	}
	giro(n, alle(2026, 12, 3, 2, 30))
	if v := voceDi(t, pn.s.chiavetta); slices.Contains(v, due) || !slices.Contains(v, tre) {
		t.Fatalf("la prima notte se ne toglie uno, il più vecchio: %v", v)
	}
	giro(n, alle(2026, 12, 4, 2, 30))
	v2 := voceDi(t, pn.s.chiavetta)
	if slices.Contains(v2, due) || slices.Contains(v2, tre) || !slices.Contains(v2, uno) || len(v2) != 5 { // uno, quello subito dopo il ritorno, 2/12, 3/12 e 4/12
		t.Errorf("dopo i 90 giorni: %v", v2)
	}
}

// messoFinto è un database messo da parte con le righe v nel registro, chiuso, in file.
func messoFinto(t *testing.T, file string, v ...db.VerificaBackup) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	d, err := db.Apri(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := d.Chiudi(); err != nil {
			t.Fatal(err)
		}
	}()
	if _, err := d.Migra(context.Background(), clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	for _, x := range v {
		if err := db.RegistraVerificaBackup(context.Background(), d, x); err != nil {
			t.Fatal(err)
		}
	}
}

func verificaFinta(destinazione, archivio string, at time.Time) db.VerificaBackup {
	return db.VerificaBackup{Riuscita: true, Destinazione: destinazione, Archivio: archivio, SHA256: strings.Repeat("c", 64), Byte: 10,
		CatturatoIl: at, VerificatoIl: at.Add(time.Minute), Conteggi: map[string]int64{"buste": 1}}
}

// Si guardano tutti i messi da parte: quelli del torna-indietro, quelli del ritorno automatico e anche quelli vecchi. Si
// copiano solo le righe di chiavetta e server (anche fallite) che il registro di adesso non ha. Un database rovinato è
// un avviso e non ferma gli altri; il giorno dopo si riprova.
func TestRecuperoTuttiIMessiDaParte(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 12, 0))
	ctx := context.Background()
	d, dati := pn.p.s.DB, pn.p.dir
	at := alle(2026, 10, 1, 2, 30)
	noto := verificaFinta(db.DestinazioneChiavetta, "/ch/noto", at)
	if err := db.RegistraVerificaBackup(ctx, d, noto); err != nil {
		t.Fatal(err)
	}
	fallita := verificaFinta(db.DestinazioneChiavetta, "/ch/fallita", at)
	fallita.Riuscita, fallita.Errore, fallita.Conteggi = false, "finta", nil
	altriByte := noto
	altriByte.Byte++
	id := func(c string) string { return strings.Repeat(c, 32) }
	messo := func(quando time.Time, id string) string {
		return filepath.Join(dati, scambio.CartellaMessiDaParte, quando.UTC().Format(scambio.FormatoTimbroMessiDaParte)+"-"+id)
	}
	messoFinto(t, filepath.Join(messo(alle(2026, 10, 2, 23, 0), id("1")), scambio.NomeDatabase), noto, altriByte, fallita,
		verificaFinta(db.DestinazioneSFTP, "/backup/a", at), verificaFinta(db.DestinazioneCartella, "/altrove/b", at))
	auto := filepath.Join(dati, scambio.PrefissoDopo+id("2")+"-"+alle(2026, 10, 3, 23, 0).Format(scambio.FormatoTimbroDopo))
	messoFinto(t, auto, verificaFinta(db.DestinazioneChiavetta, "/ch/auto", at))
	if err := os.WriteFile(auto+"-wal", nil, 0o600); err != nil { // un vicino, non un altro database
		t.Fatal(err)
	}
	rotto := filepath.Join(dati, scambio.PrefissoDopo+id("3")+"-"+alle(2026, 10, 4, 23, 0).Format(scambio.FormatoTimbroDopo))
	if err := os.WriteFile(rotto, []byte("non un database, ma abbastanza lungo"), 0o600); err != nil {
		t.Fatal(err)
	}
	// L'orologio era indietro al ritorno: l'ora nel nome è prima dell'ultimo backup del suo registro.
	messoFinto(t, filepath.Join(messo(alle(2026, 1, 1, 0, 0), id("5")), scambio.NomeDatabase),
		verificaFinta(db.DestinazioneChiavetta, "/ch/indietro", at))
	// Un ritorno rientrato: solo il database provato dalla versione di prima, che non si guarda.
	messoFinto(t, filepath.Join(messo(alle(2026, 10, 5, 23, 0), id("4")), scambio.CartellaPrimaProvata, scambio.NomeDatabase),
		verificaFinta(db.DestinazioneChiavetta, "/ch/provata", at))
	// Un nome che non è di un ritorno.
	messoFinto(t, filepath.Join(dati, scambio.CartellaMessiDaParte, "a-mano", scambio.NomeDatabase),
		verificaFinta(db.DestinazioneChiavetta, "/ch/a-mano", at))

	log := registroProva(pn.n)
	pn.n.recuperoProtetto(ctx)
	percorsi := func() []string {
		var v []string
		for _, a := range append(righeDiPrima(t, d, db.DestinazioneChiavetta), righeDiPrima(t, d, db.DestinazioneSFTP)...) {
			v = append(v, a.Archivio)
		}
		slices.Sort(v)
		return v
	}
	attesi := []string{"/backup/a", "/ch/auto", "/ch/fallita", "/ch/indietro"}
	for _, a := range righeDiPrima(t, d, db.DestinazioneChiavetta) {
		if a.Archivio == "/ch/indietro" && !a.RitornatoIl.Equal(pn.o.Adesso()) {
			t.Errorf("con l'orologio indietro al ritorno conta dal %v", a.RitornatoIl)
		}
	}
	if v := percorsi(); !slices.Equal(v, attesi) {
		t.Errorf("copiati %v, attesi %v", v, attesi)
	}
	if s := log.String(); strings.Count(s, "level=WARN") != 1 || !strings.Contains(s, filepath.Base(rotto)) || strings.Contains(s, "-wal") || pn.n.recuperato {
		t.Errorf("avvisi: %s", s)
	}
	if len(resti(t, dati)) != 0 {
		t.Errorf("resti %v", resti(t, dati))
	}
	// Sistemato il guasto: lo stesso giorno no, il giorno dopo sì.
	if err := os.Remove(rotto); err != nil {
		t.Fatal(err)
	}
	messoFinto(t, rotto, verificaFinta(db.DestinazioneChiavetta, "/ch/rotto", at))
	pn.o.Sposta(time.Hour)
	pn.n.recuperoProtetto(ctx)
	if v := percorsi(); len(v) != 4 {
		t.Errorf("riprovato lo stesso giorno: %v", v)
	}
	pn.o.Sposta(24 * time.Hour)
	pn.n.recuperoProtetto(ctx)
	if v := percorsi(); !slices.Contains(v, "/ch/rotto") || len(v) != 5 || !pn.n.recuperato {
		t.Errorf("il giorno dopo: %v", v)
	}
}

// Ogni dubbio sul database messo da parte è un avviso, nessuna riga e nessun resto; l'originale non cambia.
func TestRecuperoConUnDubbio(t *testing.T) {
	at := alle(2026, 11, 20, 2, 30)
	for _, c := range []struct {
		nome, avviso string
		prepara      func(t *testing.T, file string)
	}{
		{"manca lo spazio, un byte", "spazio libero insufficiente", func(t *testing.T, file string) {
			fi, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			spazioLibero = func(string) (uint64, error) { return MargineSpazio + 2*uint64(fi.Size()) - 1, nil }
		}},
		{"spazio illeggibile", "spazio libero non leggibile", func(t *testing.T, file string) {
			spazioLibero = func(string) (uint64, error) { return 1 << 50, errors.New("finto") }
		}},
		{"cambia mentre si copia", "cambiato mentre si copiava", func(t *testing.T, file string) {
			dopoCopiaMesso = func(string) { _ = os.Chtimes(file, at, at) }
		}},
		{"compare un -wal mentre si copia", "cambiato mentre si copiava", func(t *testing.T, file string) {
			dopoCopiaMesso = func(string) { _ = os.WriteFile(file+"-wal", []byte("x"), 0o600) }
		}},
		{"compare un -journal mentre si copia", "cambiato mentre si copiava", func(t *testing.T, file string) {
			dopoCopiaMesso = func(string) { _ = os.WriteFile(file+"-journal", []byte("x"), 0o600) }
		}},
		{"si allunga con la stessa ora", "cambiato mentre si copiava", func(t *testing.T, file string) {
			fi, _ := os.Stat(file)
			dopoCopiaMesso = func(string) {
				_ = os.Truncate(file, fi.Size()+1)
				_ = os.Chtimes(file, fi.ModTime(), fi.ModTime())
			}
		}},
		{"un altro file con gli stessi byte e la stessa ora", "cambiato mentre si copiava", func(t *testing.T, file string) {
			fi, _ := os.Stat(file)
			b, _ := os.ReadFile(file)
			dopoCopiaMesso = func(string) {
				_ = os.WriteFile(file+".altro", b, 0o600)
				_ = os.Chtimes(file+".altro", fi.ModTime(), fi.ModTime())
				_ = os.Rename(file+".altro", file)
			}
		}},
		{"un collegamento", "non è un file normale", func(t *testing.T, file string) {
			if err := errors.Join(os.Rename(file, file+".vero"), os.Symlink(file+".vero", file)); err != nil {
				t.Fatal(err)
			}
		}},
		{"il -wal è un collegamento", "non è un file normale", func(t *testing.T, file string) {
			if err := os.Symlink(file, file+"-wal"); err != nil {
				t.Fatal(err)
			}
		}},
		{"copia rovinata", "copia", func(t *testing.T, file string) {
			dopoCopiaMesso = func(tmp string) {
				p := filepath.Join(tmp, scambio.NomeDatabase)
				b, _ := os.ReadFile(p)
				for i := 4096; i < len(b); i++ {
					b[i] = 0xff
				}
				_ = os.WriteFile(p, b, 0o600)
			}
		}},
		{"copia che si legge ma non è integra", "integrità della copia", func(t *testing.T, file string) {
			d, err := db.Apri(file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := d.Scrittura.Exec(`PRAGMA ignore_check_constraints = ON;
				INSERT INTO esecuzioni_backup (avvio, turno, iniziato_il, finito_il, esito) VALUES ('boh', 'x', 'x', 'x', 'ok')`); err != nil {
				t.Fatal(err)
			}
			if err := d.Chiudi(); err != nil {
				t.Fatal(err)
			}
		}},
		{"schema senza una colonna", "no such column", func(t *testing.T, file string) {
			d, err := db.Apri(file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := d.Scrittura.Exec(`ALTER TABLE verifiche_backup RENAME COLUMN sha256 TO impronta`); err != nil {
				t.Fatal(err)
			}
			if err := d.Chiudi(); err != nil {
				t.Fatal(err)
			}
		}},
		{"un panico", "interrotto da un panico", func(t *testing.T, file string) {
			dopoCopiaMesso = func(string) { panic("finto") }
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 12, 0))
			t.Cleanup(func() { dopoCopiaMesso = nil })
			file := filepath.Join(pn.p.dir, scambio.PrefissoDopo+idRitorno+"-"+at.Format(scambio.FormatoTimbroDopo))
			messoFinto(t, file, verificaFinta(db.DestinazioneChiavetta, "/ch/x", at.Add(-time.Hour)))
			c.prepara(t, file)
			prima, _ := os.ReadFile(file)
			log := registroProva(pn.n)
			pn.n.recuperoProtetto(context.Background())
			if s := log.String(); !strings.Contains(s, c.avviso) || pn.n.recuperato {
				t.Errorf("avviso: %s", s)
			}
			if v := righeDiPrima(t, pn.p.s.DB, db.DestinazioneChiavetta); len(v) != 0 {
				t.Errorf("righe %+v", v)
			}
			dopo, _ := os.ReadFile(file)
			if string(prima) != string(dopo) && c.nome != "si allunga con la stessa ora" {
				t.Error("originale cambiato")
			}
			if v := resti(t, pn.p.dir); len(v) != 0 && c.nome != "un panico" {
				t.Errorf("resti %v", v)
			}
			// Il lucchetto è libero.
			l, err := PrendiLucchetto(pn.p.dir)
			if err != nil {
				t.Fatal(err)
			}
			_ = l.Rilascia()
		})
	}
}

// Con il lucchetto dei backup occupato si riprova al giro dopo; con i lavori spenti (demo, copia isolata, banco) mai. Una
// copia temporanea rimasta da un blackout la toglie la pulizia di sempre, e il recupero si rifà.
func TestRecuperoLucchettoSpentoEBlackout(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 12, 0))
	ctx := context.Background()
	at := alle(2026, 11, 20, 2, 30)
	messoFinto(t, filepath.Join(pn.p.dir, scambio.PrefissoDopo+idRitorno+"-"+at.Format(scambio.FormatoTimbroDopo)),
		verificaFinta(db.DestinazioneChiavetta, "/ch/x", at.Add(-time.Hour)))
	conta := func() int { return len(righeDiPrima(t, pn.p.s.DB, db.DestinazioneChiavetta)) }
	spento := NuovoNotturno(pn.p.s.DB, pn.p.s.Archivio, pn.s.chiavetta, pn.o).ConLavoroSpento()
	spento.recuperoProtetto(ctx)
	if conta() != 0 {
		t.Error("lavori spenti: righe copiate")
	}
	l, err := PrendiLucchetto(pn.p.dir)
	if err != nil {
		t.Fatal(err)
	}
	pn.n.recuperoProtetto(ctx)
	if conta() != 0 || pn.n.recuperato {
		t.Error("lucchetto occupato: righe copiate")
	}
	rimasta := filepath.Join(pn.p.dir, prefissoRecupero+"123")
	// Un blackout a metà della copia: la cartella con dentro mezzo database e mezzo -wal.
	if err := os.Mkdir(rimasta, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"", "-wal"} {
		if err := os.WriteFile(filepath.Join(rimasta, scambio.NomeDatabase+x), []byte(strings.Repeat("x", 5000)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if v, err := l.PulisciResti(); err != nil || !slices.Contains(v, filepath.Base(rimasta)) {
		t.Errorf("resti tolti %v %v", v, err)
	}
	if v := resti(t, pn.p.dir); len(v) != 0 {
		t.Errorf("resti %v", v)
	}
	_ = l.Rilascia()
	// Lo stop a metà della copia: niente righe, niente resti, e non conta come tentativo.
	fermo, annulla := context.WithCancel(ctx)
	dopoCopiaMesso = func(string) { annulla() }
	pn.n.recuperoProtetto(fermo)
	dopoCopiaMesso = nil
	if v := resti(t, pn.p.dir); conta() != 0 || len(v) != 0 || pn.n.recuperato {
		t.Errorf("con lo stop: %d righe, resti %v", conta(), v)
	}
	pn.n.recuperoProtetto(ctx)
	if conta() != 1 || !pn.n.recuperato {
		t.Errorf("al giro dopo: %d righe", conta())
	}
}

// Da quando contano i 90 giorni: l'ora nel nome, anche nel futuro; se è prima dell'ultimo backup messo da parte
// l'orologio era indietro e vale il più tardo fra quel backup e adesso.
func TestIstanteDelRitorno(t *testing.T) {
	g := func(n int) time.Time { return alle(2026, 11, n, 12, 0) }
	for _, c := range []struct {
		nome                        string
		nel, ultimo, adesso, atteso time.Time
	}{
		{"normale", g(10), g(9), g(11), g(10)},
		{"senza righe", g(10), time.Time{}, g(11), g(10)},
		{"uguale all'ultimo", g(10), g(10), g(11), g(10)},
		{"nome nel futuro", g(20), g(9), g(11), g(20)},
		{"orologio indietro al ritorno", g(1), g(9), g(11), g(11)},
		{"orologio indietro anche adesso", g(1), g(9), g(2), g(9)},
	} {
		if v := istanteDelRitorno(c.nel, c.ultimo, c.adesso); !v.Equal(c.atteso) {
			t.Errorf("%s: %v, atteso %v", c.nome, v, c.atteso)
		}
	}
}

// aggiungiDiPrima annota l'archivio ris per la rotazione, da un ritorno a ritorno.
func aggiungiDiPrima(t *testing.T, d *db.DB, destinazione, archivio string, ris Risultato, id string, ritorno time.Time) {
	t.Helper()
	n, err := db.AggiungiArchiviSoloRotazione(context.Background(), d, []db.ArchivioSoloRotazione{{Destinazione: destinazione,
		Archivio: archivio, SHA256: ris.SHA256, Byte: ris.ByteCifrati, CatturatoIl: ritorno.Add(-24 * time.Hour), Ritorno: id,
		RitornatoIl: ritorno, ScadeIl: ritorno.AddDate(0, 0, GiorniDopoIlRitorno)}})
	if err != nil || n != 1 {
		t.Fatalf("aggiunti %d: %v", n, err)
	}
}

// La scena delle prove di Ruota: dieci notti registrate (la rotazione toglie 16, 17 e 18) e un archivio del 10/8 di
// prima di un ritorno dell'11/8, con 90 notti nello storico: scaduto dal 9/11.
func scenaDiPrima(t *testing.T) (r *ruotaProva, nuovo, vecchio Risultato, adesso time.Time) {
	t.Helper()
	r = nuovaRuotaProva(t)
	nuovo, adesso = dieciNotti(t, r)
	vecchio = r.archivio(t, alle(2026, 8, 10, 2, 30), false, false)
	ritorno := alle(2026, 8, 11, 12, 0)
	aggiungiDiPrima(t, r.d, db.DestinazioneChiavetta, vecchio.File, vecchio, idRitorno, ritorno)
	notti(t, r.d, ritorno, 90)
	return r, nuovo, vecchio, adesso
}

// Un archivio di prima di un ritorno si toglie solo se tutte le guardie passano; ogni dubbio lo lascia, senza errore, e
// la rotazione di sempre toglie comunque i suoi tre.
func TestRuotaDiPrimaDiUnRitorno(t *testing.T) {
	esegui := func(t *testing.T, r *ruotaProva, q string, arg ...any) {
		t.Helper()
		if _, err := r.d.Scrittura.Exec(q, arg...); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		nome    string
		tolto   bool
		avviso  string
		prepara func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time)
	}{
		{"scaduto e uguale", true, "", nil},
		{"scade adesso", true, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE archivi_solo_rotazione SET scade_il = ?`, ist(*adesso))
		}},
		{"scade fra un attimo", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE archivi_solo_rotazione SET scade_il = ?`, ist(adesso.Add(time.Microsecond)))
		}},
		{"orologio avanti: 89 notti nello storico", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `DELETE FROM esecuzioni_backup WHERE id = 90`)
		}},
		{"una notte con il backup fallito", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE esecuzioni_backup SET esito = 'fallito', errore = 'motivo inventato' WHERE id = 90`)
		}},
		{"una notte riuscita con un avviso", true, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE esecuzioni_backup SET esito = 'avviso', errore = 'motivo inventato' WHERE id = 90`)
		}},
		{"due esecuzioni della stessa notte non sono due notti", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE esecuzioni_backup SET turno = (SELECT turno FROM esecuzioni_backup WHERE id = 89) WHERE id = 90`)
		}},
		{"notti di prima del ritorno", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE esecuzioni_backup SET iniziato_il = '2026-08-01T00:00:00.000000Z' WHERE id = 90`)
		}},
		{"notti nel futuro", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE esecuzioni_backup SET iniziato_il = ? WHERE id = 90`, ist(adesso.Add(time.Hour)))
		}},
		{"anche in un ritorno più recente", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			aggiungiDiPrima(t, r.d, db.DestinazioneChiavetta, v.File, v, strings.Repeat("b", 32), adesso.AddDate(0, 0, -20))
		}},
		{"un ritorno più recente l'ha visto con altri byte", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			altro := v
			altro.ByteCifrati++
			aggiungiDiPrima(t, r.d, db.DestinazioneChiavetta, v.File, altro, strings.Repeat("b", 32), adesso.AddDate(0, 0, -20))
		}},
		{"annotato per il server", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE archivi_solo_rotazione SET destinazione = 'sftp'`)
		}},
		{"un'altra cartella", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE archivi_solo_rotazione SET archivio = ?`, "/altrove/"+filepath.Base(v.File))
		}},
		{"il registro conosce il percorso con altri byte", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			altro := v
			altro.ByteCifrati++
			r.riga(t, altro, alle(2026, 8, 10, 2, 30), true)
		}},
		{"byte diversi", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			if err := os.WriteFile(v.File, []byte("un altro contenuto, più lungo di quello di prima"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"stessi byte, un'altra impronta", false, "il contenuto non è quello registrato", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			if err := os.WriteFile(v.File, []byte(strings.Repeat("x", int(v.ByteCifrati))), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
		{"già risultato diverso", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `UPDATE archivi_solo_rotazione SET diverso_il = ?`, ist(*adesso))
		}},
		{"un collegamento", false, "", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			vero := filepath.Join(r.sopra, "vero")
			if err := errors.Join(os.Rename(v.File, vero), os.Symlink(vero, v.File)); err != nil {
				t.Fatal(err)
			}
		}},
		{"cambia prima di leggerlo", false, "non è più il file dell'elenco", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			// Dopo l'elenco e prima della lettura: l'ultimo dei tre tolti dalla rotazione di sempre.
			primaDiTogliereArchivio = func(n string) {
				if n == NomeArchivio(alle(2026, 11, 16, 2, 30)) {
					_ = os.Chtimes(v.File, *adesso, *adesso)
				}
			}
		}},
		{"cambia fra la lettura e la cancellazione", false, "è cambiato mentre si controllava", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			primaDiTogliereArchivio = func(n string) {
				if n == filepath.Base(v.File) {
					_ = os.Chtimes(v.File, *adesso, *adesso)
				}
			}
		}},
		{"non si cancella", false, "EIO finto", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			vecchio := togliVoce
			t.Cleanup(func() { togliVoce = vecchio })
			togliVoce = func(d *os.File, n string) error {
				if n == filepath.Base(v.File) {
					return errors.New("EIO finto")
				}
				return vecchio(d, n)
			}
		}},
		{"un'ora nel futuro nel registro, senza il file", false, "un'ora nel futuro", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			f := verificaFinta(db.DestinazioneChiavetta, filepath.Join(r.chiavetta, NomeArchivio(adesso.Add(time.Hour))), adesso.Add(time.Hour))
			f.Riuscita, f.Errore, f.Conteggi = false, "finta", nil
			if err := db.RegistraVerificaBackup(context.Background(), r.d, f); err != nil {
				t.Fatal(err)
			}
		}},
		{"il backup appena fatto sparisce prima della cancellazione", false, "il backup appena fatto", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			primaDiTogliereArchivio = func(n string) {
				if n == filepath.Base(v.File) {
					_ = os.Remove(filepath.Join(r.chiavetta, NomeArchivio(alle(2026, 11, 25, 2, 30))))
				}
			}
		}},
		{"manca un settimanale del registro", false, "ne mancano 1", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			w := r.archivio(t, alle(2026, 11, 1, 2, 30), true, true)
			if err := os.Remove(w.File); err != nil {
				t.Fatal(err)
			}
		}},
		{"il segno «tolto» non si scrive", false, "segno finto", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `CREATE TRIGGER t BEFORE UPDATE OF tolto_il ON archivi_solo_rotazione BEGIN SELECT RAISE(ABORT, 'segno finto'); END`)
		}},
		{"la tabella non si legge", false, "non toccati", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
			esegui(t, r, `DROP TABLE archivi_solo_rotazione`)
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			r, nuovo, vecchio, adesso := scenaDiPrima(t)
			t.Cleanup(func() { primaDiTogliereArchivio = nil })
			if c.prepara != nil {
				c.prepara(t, r, vecchio, &adesso)
			}
			d := r.apri(t)
			e, err := d.Ruota(context.Background(), r.d, nuovo, clock.NuovoFinto(adesso))
			if err != nil || len(e.Tolti) != 3 || len(e.Tenuti) != 7 {
				t.Fatalf("rotazione di sempre: %+v %v", e, err)
			}
			n := filepath.Base(vecchio.File)
			_, errF := os.Lstat(vecchio.File)
			if tolto := errors.Is(errF, fs.ErrNotExist); tolto != c.tolto || slices.Contains(e.DiPrima, n) != c.tolto ||
				slices.Contains(e.Lasciati, n) == c.tolto {
				t.Errorf("tolto %v, esito %+v", tolto, e)
			}
			if a := strings.Join(e.Avvisi, "\n"); (c.avviso == "") != (a == "") || !strings.Contains(a, c.avviso) {
				t.Errorf("avvisi %q", a)
			}
			if strings.Contains(c.avviso, "contenuto") {
				// Segnato: la notte dopo non si rilegge.
				if e, err := d.Ruota(context.Background(), r.d, nuovo, clock.NuovoFinto(adesso)); err != nil || len(e.Avvisi) != 0 || len(e.DiPrima) != 0 {
					t.Errorf("seconda volta: %+v %v", e, err)
				}
			}
		})
	}
	// Le guardie di sempre vengono prima: con un dubbio sul nuovo archivio non si toglie neanche questo.
	r, nuovo, vecchio, adesso := scenaDiPrima(t)
	nuovo.SHA256 = strings.Repeat("0", 64)
	if e, err := r.apri(t).Ruota(context.Background(), r.d, nuovo, clock.NuovoFinto(adesso)); !errors.Is(err, ErrRotazione) || len(e.DiPrima) != 0 {
		t.Errorf("con un dubbio: %+v %v", e, err)
	}
	if _, err := os.Lstat(vecchio.File); err != nil {
		t.Error(err)
	}
	// Lo stop: resta, e non è un errore della cancellazione.
	r, nuovo, vecchio, adesso = scenaDiPrima(t)
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	primaDiTogliereArchivio = func(n string) {
		if n == NomeArchivio(alle(2026, 11, 16, 2, 30)) {
			annulla()
		}
	}
	defer func() { primaDiTogliereArchivio = nil }()
	if e, _ := r.apri(t).Ruota(ctx, r.d, nuovo, clock.NuovoFinto(adesso)); len(e.DiPrima) != 0 {
		t.Errorf("con lo stop: %+v", e)
	}
	if _, err := os.Lstat(vecchio.File); err != nil {
		t.Error(err)
	}
}

// La rilettura si ferma con lo stop e si accorge di un file che cambia mentre lo legge (non è «un altro contenuto», che
// lo segnerebbe per sempre). Il fsync della cartella c'è anche se si toglie solo un archivio di prima di un ritorno.
func TestImprontaDiPrimaEFsync(t *testing.T) {
	r, nuovo, vecchio, adesso := scenaDiPrima(t)
	d := r.apri(t)
	n := filepath.Base(vecchio.File)
	v, err := guardaVoce(d.d, n)
	if err != nil {
		t.Fatal(err)
	}
	fermo, annulla := context.WithCancel(context.Background())
	annulla()
	if _, err := d.improntaDi(fermo, v); !errors.Is(err, context.Canceled) {
		t.Errorf("con lo stop: %v", err)
	}
	if s, err := d.improntaDi(context.Background(), v); err != nil || s != vecchio.SHA256 {
		t.Errorf("impronta %s %v", s, err)
	}
	fi, _ := os.Stat(vecchio.File)
	cambia := ctxCheCambia{context.Background(), func() { _ = os.Chtimes(vecchio.File, adesso, adesso) }}
	if _, err := d.improntaDi(cambia, v); err == nil || !strings.Contains(err.Error(), "cambiato mentre si leggeva") {
		t.Errorf("cambiato: %v", err)
	}
	if err := os.Chtimes(vecchio.File, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}

	vera := togliVoce
	defer func() { togliVoce = vera }()
	if _, err := r.d.Scrittura.Exec(`UPDATE archivi_solo_rotazione SET scade_il = ?`, ist(adesso.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if e, err := d.Ruota(context.Background(), r.d, nuovo, clock.NuovoFinto(adesso)); err != nil || len(e.Tolti) != 3 || len(e.DiPrima) != 0 {
		t.Fatalf("prima volta: %+v %v", e, err)
	}
	if _, err := r.d.Scrittura.Exec(`UPDATE archivi_solo_rotazione SET scade_il = ?`, ist(adesso)); err != nil {
		t.Fatal(err)
	}
	togliVoce = func(c *os.File, x string) error { return errors.Join(vera(c, x), c.Close()) } // chiusa: il fsync fallisce
	if e, err := d.Ruota(context.Background(), r.d, nuovo, clock.NuovoFinto(adesso)); err == nil || !strings.Contains(err.Error(), "fsync") ||
		len(e.Tolti) != 0 || len(e.DiPrima) != 1 {
		t.Errorf("fsync: %+v %v", e, err)
	}
}

// ctxCheCambia fa qualcosa ogni volta che si guarda se è finito, cioè a ogni lettura.
type ctxCheCambia struct {
	context.Context
	fai func()
}

func (c ctxCheCambia) Err() error {
	c.fai()
	return nil
}

// Il vincolo della D-265: con la tabella piena, anche di archivi più nuovi e buoni, quello che sblocca le cancellazioni
// (D-11) e quello che si tiene dei 7 + 4 è identico.
func TestDiPrimaNonSbloccaNiente(t *testing.T) {
	ctx := context.Background()
	esito := func(piena bool) string {
		r := nuovaRuotaProva(t)
		base := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
		var nuovo Risultato
		for i := 12; i >= 0; i-- {
			nuovo = r.archivio(t, base.AddDate(0, 0, -i), true, true)
		}
		// Uno dopo l'ultimo del registro, con il file al suo posto, e uno per giorno in mezzo.
		var extra []Risultato
		extra = append(extra, r.archivio(t, base.Add(10*time.Minute), false, false))
		for i := 1; i < 12; i++ {
			extra = append(extra, r.archivio(t, base.AddDate(0, 0, -i).Add(time.Minute), false, false))
		}
		if piena {
			for _, x := range extra {
				aggiungiDiPrima(t, r.d, db.DestinazioneChiavetta, x.File, x, idRitorno, base.AddDate(0, 0, -1))
			}
		}
		u, ok, err := db.UltimoVerificatoSullaChiavetta(ctx, r.d.Lettura)
		dopo, errD := db.BackupVerificatoDopo(ctx, r.d.Lettura, base.Add(time.Minute))
		_, prova, errP := db.ProvaBackupDopo(ctx, r.d.Lettura, base.Add(time.Minute))
		e, errR := r.apri(t).Ruota(ctx, r.d, nuovo, clock.NuovoFinto(base.Add(time.Hour)))
		if err != nil || errD != nil || errP != nil || errR != nil || dopo || prova == db.ProvaValida || len(e.DiPrima) != 0 {
			t.Fatalf("piena %v: %v %v %v %v, sblocca %v %v, %+v", piena, err, errD, errP, errR, dopo, prova, e)
		}
		return fmt.Sprint(filepath.Base(u.Archivio), ok, prova, e.Tenuti, e.Tolti, e.Lasciati)
	}
	vuota, piena := esito(false), esito(true)
	// Le due scene hanno ore vere diverse di qualche secondo: si confrontano i giorni.
	taglia := func(s string) string {
		var v []string
		for _, x := range strings.Fields(s) {
			if i := strings.Index(x, "T"); i > 0 {
				x = x[:i]
			}
			v = append(v, x)
		}
		return strings.Join(v, " ")
	}
	if taglia(vuota) != taglia(piena) {
		t.Errorf("con la tabella vuota\n%s\npiena\n%s", vuota, piena)
	}
}

// La tabella e le sue funzioni compaiono solo dove servono: chi le usa altrove deve fermarsi qui a rileggere la D-265.
func TestSoloLaRotazioneLeggeLaTabella(t *testing.T) {
	permessi := map[string]bool{"internal/backup/dopo_ritorno.go": true, "internal/db/archivi_rotazione.go": true,
		"internal/db/ripristino.go": true, "internal/importer/mappa.go": true}
	radice := filepath.Join("..", "..")
	for _, dir := range []string{"internal", "cmd"} {
		if err := filepath.WalkDir(filepath.Join(radice, dir), func(p string, x fs.DirEntry, err error) error {
			if err != nil || x.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p)
			rel, _ := filepath.Rel(radice, p)
			if s := string(b); !permessi[filepath.ToSlash(rel)] && (strings.Contains(s, "archivi_solo_rotazione") || strings.Contains(s, "ArchiviSoloRotazione")) {
				t.Errorf("%s usa archivi_solo_rotazione", rel)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// notteRemota è la copia remota di un backup nuovo di at e quello che si fa per ultimo, TogliDiPrima.
func (c *copiaProva) notteRemota(t *testing.T, at time.Time) EsitoRotazione {
	t.Helper()
	ris, v := c.archivioGrande(t, at, 5000)
	e, err := c.copia(t, context.Background(), ris, v, at)
	if err != nil || !e.Registrato || !e.Ruotata {
		t.Fatalf("copia: %+v %v", e, err)
	}
	return c.rm.TogliDiPrima(context.Background(), c.d, e, ris, OraPredefinita, clock.NuovoFinto(at.Add(10*time.Minute)))
}

// remotoDiPrima mette sul server un archivio di prima di un ritorno dell'11/8, scaduto dal 9/11.
func (c *copiaProva) remotoDiPrima(t *testing.T, at time.Time, cartella string) string {
	t.Helper()
	n := c.remotoRegistrato(t, at, false, false)
	b, err := os.ReadFile(c.srv.Locale(path.Join(cartellaRemota, n)))
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	aggiungiDiPrima(t, c.d, db.DestinazioneSFTP, path.Join(cartella, n), Risultato{SHA256: hex.EncodeToString(h[:]), ByteCifrati: int64(len(b))},
		idRitorno, alle(2026, 8, 11, 12, 0))
	return n
}

// La copia remota: un archivio per notte, dal più vecchio, riletto a flusso; la riga e la copia della notte sono buone.
// Vale anche visto dall'altra porta della Storage Box.
func TestRotazioneRemotaDiPrimaDiUnRitorno(t *testing.T) {
	c := nuovaCopiaProva(t)
	notti(t, c.d, alle(2026, 8, 11, 12, 0), 90)
	due := c.remotoDiPrima(t, alle(2026, 8, 10, 2, 30), "/home"+cartellaRemota)
	uno := c.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
	estraneo := c.remotoRegistrato(t, alle(2026, 8, 8, 2, 30), false, false)
	c.remotoDiPrima(t, alle(2026, 8, 7, 2, 30), "/altra-cartella") // stesso nome altrove: anche questo resta
	notte := func(g int) EsitoRotazione {
		t.Helper()
		prima := voceDi(t, c.dati)
		e := c.notteRemota(t, alle(2026, 11, g, 2, 30))
		if len(e.Avvisi) != 0 {
			t.Fatalf("notte %d: %+v", g, e)
		}
		if dopo := voceDi(t, c.dati); !slices.Equal(prima, dopo) {
			t.Errorf("scritto sul disco: %v, prima %v", dopo, prima)
		}
		return e
	}
	if e := notte(9); len(e.DiPrima) != 0 {
		t.Errorf("prima della scadenza: %+v", e)
	}
	if e := notte(20); !slices.Equal(e.DiPrima, []string{uno}) || slices.Contains(c.sulServer(t), uno) {
		t.Errorf("prima notte: %+v", e)
	}
	// Nello stesso turno («Esegui adesso», il comando, un riavvio) non se ne prova un altro; al turno dopo sì.
	riavviato := *c.rm
	c.rm = &riavviato
	for _, at := range []time.Time{alle(2026, 11, 20, 15, 0), alle(2026, 11, 21, 2, 15)} {
		if e := c.notteRemota(t, at); len(e.DiPrima)+len(e.Avvisi) != 0 {
			t.Errorf("stesso turno, %v: %+v", at, e)
		}
	}
	if e := notte(21); !slices.Equal(e.DiPrima, []string{due}) {
		t.Errorf("seconda notte: %+v", e)
	}
	if e := notte(22); len(e.DiPrima) != 0 || !slices.Contains(c.sulServer(t), estraneo) {
		t.Errorf("terza notte: %+v, sul server %v", e, c.sulServer(t))
	}
	// Una copia rimessa a mano dove ne è stato tolto uno resta.
	b, err := os.ReadFile(c.srv.Locale(path.Join(cartellaRemota, estraneo)))
	if err != nil {
		t.Fatal(err)
	}
	b = []byte(strings.Replace(string(b), alle(2026, 8, 8, 2, 30).Format(time.RFC3339), alle(2026, 8, 9, 2, 30).Format(time.RFC3339), 1))
	if err := os.WriteFile(c.srv.Locale(path.Join(cartellaRemota, uno)), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if e := notte(23); len(e.DiPrima)+len(e.Avvisi) != 0 || !slices.Contains(c.sulServer(t), uno) {
		t.Errorf("rimesso a mano: %+v", e)
	}
}

// Ogni dubbio sull'archivio remoto lo lascia, e la copia della notte è riuscita lo stesso. Quello provato va in fondo: la
// notte dopo tocca all'altro.
func TestRotazioneRemotaDiPrimaConUnDubbio(t *testing.T) {
	for _, c := range []struct {
		nome, avviso string
		prepara      func(t *testing.T, c *copiaProva, file string)
		altro        bool // la notte dopo si toglie l'altro (no se manca uno dei 7 + 4)
	}{
		{"un'altra impronta", "il contenuto non è quello registrato", func(t *testing.T, c *copiaProva, file string) {
			b, _ := os.ReadFile(file)
			b[0]++
			if err := os.WriteFile(file, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}, true},
		{"la connessione cade", "resta", func(t *testing.T, c *copiaProva, file string) {
			c.srv.Imposta(sftpfinto.Guasti{LetturaCadeDopo: 5})
		}, true},
		{"il server non risponde", "non risponde", func(t *testing.T, c *copiaProva, file string) {
			c.rm.TempoSenzaRisposte = 300 * time.Millisecond
			c.srv.Imposta(sftpfinto.Guasti{FermoAllaLettura: true})
		}, true},
		{"dura troppo", "durata massima", func(t *testing.T, c *copiaProva, file string) {
			c.rm.TempoImpronta = 20 * time.Millisecond
			c.srv.Imposta(sftpfinto.Guasti{AllaPrimaLettura: func() { time.Sleep(100 * time.Millisecond) }})
		}, true},
		{"più byte di quelli dichiarati", ErrProvaRemotaTroppoGrande.Error(), func(t *testing.T, c *copiaProva, file string) {
			c.srv.Imposta(sftpfinto.Guasti{OltreLaFine: 100})
		}, true},
		{"meno byte di quelli dichiarati", "letti ", func(t *testing.T, c *copiaProva, file string) {
			c.srv.Imposta(sftpfinto.Guasti{AllaPrimaLettura: func() { _ = os.Truncate(file, 3) }})
		}, true},
		{"si allunga con la stessa ora", "è cambiato mentre si controllava", func(t *testing.T, c *copiaProva, file string) {
			fi, _ := os.Stat(file)
			primaDiTogliereRemoto = func(string) {
				_ = os.Truncate(file, fi.Size()+1)
				_ = os.Chtimes(file, fi.ModTime(), fi.ModTime())
			}
		}, true},
		{"diventa un collegamento con gli stessi byte e la stessa ora", "è cambiato mentre si controllava", func(t *testing.T, c *copiaProva, file string) {
			fi, _ := os.Stat(file)
			primaDiTogliereRemoto = func(string) {
				ora := unix.NsecToTimespec(fi.ModTime().UnixNano())
				if err := errors.Join(os.Remove(file), os.Symlink(strings.Repeat("x", int(fi.Size())), file),
					unix.UtimesNanoAt(unix.AT_FDCWD, file, []unix.Timespec{ora, ora}, unix.AT_SYMLINK_NOFOLLOW)); err != nil {
					t.Error(err)
				}
			}
		}, true},
		{"cambia mentre si legge", "è cambiato mentre si controllava", func(t *testing.T, c *copiaProva, file string) {
			c.srv.Imposta(sftpfinto.Guasti{AllaPrimaLettura: func() { _ = os.Chtimes(file, time.Unix(1, 0), time.Unix(1, 0)) }})
		}, true},
		{"cambia dopo l'elenco", "non è più il file dell'elenco", func(t *testing.T, c *copiaProva, file string) {
			// Il terzo elenco (il primo è dei .pending, il secondo della rotazione di sempre).
			n := 0
			c.srv.Imposta(sftpfinto.Guasti{DopoLista: func() {
				if n++; n == 3 {
					_ = os.Chtimes(file, time.Unix(1, 0), time.Unix(1, 0))
				}
			}})
		}, true},
		{"la copia appena fatta sparisce durante la lettura", errNuovoCambiato.Error(), func(t *testing.T, c *copiaProva, file string) {
			c.srv.Imposta(sftpfinto.Guasti{AllaPrimaLettura: func() {
				_ = os.Remove(c.srv.Locale(path.Join(cartellaRemota, NomeArchivio(alle(2026, 11, 26, 2, 30)))))
			}})
		}, false},
		{"la copia appena fatta cambia prima della cancellazione", errNuovoCambiato.Error(), func(t *testing.T, c *copiaProva, file string) {
			primaDiTogliereRemoto = func(string) {
				_ = os.Chtimes(c.srv.Locale(path.Join(cartellaRemota, NomeArchivio(alle(2026, 11, 26, 2, 30)))), time.Unix(1, 0), time.Unix(1, 0))
			}
		}, true},
		{"non si cancella", "resta", func(t *testing.T, c *copiaProva, file string) {
			c.srv.Imposta(sftpfinto.Guasti{RifiutaRemove: true})
		}, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaCopiaProva(t)
			t.Cleanup(func() { primaDiTogliereRemoto = nil })
			notti(t, p.d, alle(2026, 8, 11, 12, 0), 90)
			uno := p.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
			due := p.remotoDiPrima(t, alle(2026, 8, 10, 2, 30), cartellaRemota)
			c.prepara(t, p, p.srv.Locale(path.Join(cartellaRemota, uno)))
			at := alle(2026, 11, 26, 2, 30)
			var e EsitoRotazione
			aspettaChiusura(t, 20*time.Second, func() { e = p.notteRemota(t, at) })
			if a := strings.Join(e.Avvisi, "\n"); len(e.DiPrima) != 0 || !strings.Contains(a, uno) || !strings.Contains(a, c.avviso) {
				t.Errorf("esito %+v", e)
			}
			if s := p.sulServer(t); !slices.Contains(s, uno) || !slices.Contains(s, due) {
				t.Errorf("sul server %v", s)
			}
			for _, r := range righeDiPrima(t, p.d, db.DestinazioneSFTP) {
				if r.Diverso != (path.Base(r.Archivio) == uno && c.nome == "un'altra impronta") {
					t.Errorf("segnato diverso: %+v", r)
				}
			}
			primaDiTogliereRemoto = nil
			p.srv.Imposta(sftpfinto.Guasti{})
			p.rm.TempoImpronta, p.rm.TempoSenzaRisposte = 0, 0
			if e := p.notteRemota(t, at.AddDate(0, 0, 1)); slices.Equal(e.DiPrima, []string{due}) != c.altro {
				t.Errorf("la notte dopo: %+v", e)
			}
		})
	}
	// Il registro lo conosce con altri byte: resta, e non si scarica.
	p := nuovaCopiaProva(t)
	notti(t, p.d, alle(2026, 8, 11, 12, 0), 90)
	uno := p.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
	if err := db.RegistraVerificaBackup(context.Background(), p.d, verificaFinta(db.DestinazioneSFTP, "/home"+cartellaRemota+"/"+uno,
		alle(2026, 8, 9, 2, 30))); err != nil {
		t.Fatal(err)
	}
	if e := p.notteRemota(t, alle(2026, 11, 26, 2, 30)); len(e.DiPrima)+len(e.Avvisi) != 0 {
		t.Errorf("conosciuto: %+v", e)
	}
}

// La chiavetta piena: il backup fallisce come sempre e non si toglie niente; il motivo nello storico e l'avviso del
// titolare dicono quanti archivi di prima di un ritorno ci sono, quanto occupano e da quando si tolgono da soli.
func TestChiavettaPienaDopoUnRitorno(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
	ctx := context.Background()
	d := pn.p.s.DB
	ritorno := alle(2026, 11, 20, 23, 5)
	r := &ruotaProva{scena: pn.s, d: d}
	for g := 18; g <= 20; g++ {
		x := r.archivio(t, alle(2026, 11, g, 2, 30), false, false)
		// Il 19 è anche di un ritorno dopo: conta la data più vicina fra gli archivi.
		aggiungiDiPrima(t, d, db.DestinazioneChiavetta, x.File, x, idRitorno, ritorno.AddDate(0, 0, (g%2)*3))
	}
	// Uno annotato che non c'è più, uno risultato diverso e uno sconosciuto non si contano.
	via := r.archivio(t, alle(2026, 11, 15, 2, 30), false, false)
	aggiungiDiPrima(t, d, db.DestinazioneChiavetta, via.File, via, idRitorno, ritorno)
	if err := os.Remove(via.File); err != nil {
		t.Fatal(err)
	}
	diverso := r.archivio(t, alle(2026, 11, 16, 2, 30), false, false)
	aggiungiDiPrima(t, d, db.DestinazioneChiavetta, diverso.File, diverso, idRitorno, ritorno)
	if _, err := d.Scrittura.Exec(`UPDATE archivi_solo_rotazione SET diverso_il = ? WHERE archivio = ?`, ist(ritorno), diverso.File); err != nil {
		t.Fatal(err)
	}
	r.archivio(t, alle(2026, 11, 14, 2, 30), false, false)
	notti(t, d, ritorno, 3) // 21, 22 e 23: ne mancano 87 dal 24/11, cioè il 19/2/2027 come la scadenza
	prima := voceDi(t, pn.s.chiavetta)
	spazioLibero = func(dir string) (uint64, error) {
		if dir == pn.s.chiavetta {
			return 1000, nil
		}
		return 1 << 50, nil
	}
	e, fatto, err := pn.n.Giro(ctx)
	if !fatto || !errors.Is(err, ErrSpazioDestinazione) || e.Esito != EsitoFallito {
		t.Fatalf("giro: %+v %v %v", e, fatto, err)
	}
	frase := "Sulla chiavetta ci sono 3 backup di prima di un ritorno alla versione precedente (meno di 0,1 GB): si tolgono da soli " +
		"a partire dal 19/02/2027, dopo un backup riuscito. Per avere posto prima serve una chiavetta più grande, preparata da chi ti " +
		"aiuta con GestRip. Conserva quella piena e non cancellare i file a mano."
	if !strings.HasSuffix(e.Errore, frase) {
		t.Errorf("motivo %q", e.Errore)
	}
	if dopo := voceDi(t, pn.s.chiavetta); !slices.Equal(prima, dopo) {
		t.Errorf("sulla chiavetta %v, prima %v", dopo, prima)
	}
	s, err := pn.n.Stato(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(s.Problemi(), func(p Problema) bool {
		return p.Codice == ProblemaBackupFallito && strings.HasSuffix(p.Testo, "non è riuscito. La chiavetta dei backup è piena. "+frase)
	}) {
		t.Errorf("problemi %+v", s.Problemi())
	}
	// Anche se il disco si riempie a metà; un altro errore resta com'è.
	dest := r.apri(t)
	if err := dest.conArchiviDiPrima(ctx, d, pn.o.Adesso(), fmt.Errorf("x: %w", &os.PathError{Op: "write", Path: filepath.Join(pn.s.chiavetta, "x"), Err: syscall.ENOSPC})); !strings.Contains(err.Error(), ". Sulla chiavetta ci sono 3 backup") {
		t.Errorf("ENOSPC: %v", err)
	}
	for _, altro := range []error{errors.New("altro"), &os.PathError{Op: "mkdir", Path: filepath.Join(pn.p.dir, "x"), Err: syscall.ENOSPC},
		&os.PathError{Op: "write", Path: filepath.Join(pn.s.chiavetta, "x"), Err: syscall.EIO}, syscall.ENOSPC} {
		if err := dest.conArchiviDiPrima(ctx, d, pn.o.Adesso(), altro); err != altro {
			t.Errorf("altro errore: %v", err)
		}
	}
	// Un errore che contiene l'inizio della frase, per esempio nel nome di un file, non entra nell'avviso.
	for _, m := range []string{"file inatteso x. Sulla chiavetta ci sono 3 backup di prima di un ritorno, chiama il 123", "x. " + frase + "\ny", "x. " + frase + " Chiama il 123.", frase} {
		s.Esecuzioni[0].Errore = m
		for _, p := range s.Problemi() {
			if strings.Contains(p.Testo, "Sulla chiavetta ci sono") {
				t.Errorf("motivo %q: avviso %q", m, p.Testo)
			}
		}
	}
	if _, err := d.Scrittura.Exec(`DELETE FROM archivi_solo_rotazione`); err != nil {
		t.Fatal(err)
	}
	if err := dest.conArchiviDiPrima(ctx, d, pn.o.Adesso(), ErrSpazioDestinazione); err != ErrSpazioDestinazione {
		t.Errorf("senza archivi: %v", err)
	}
}

func TestTestoDiPrima(t *testing.T) {
	adesso := alle(2027, 3, 1, 2, 30)
	fine := " backup riuscito. Per avere posto prima serve una chiavetta più grande, preparata da chi ti aiuta con GestRip. " +
		"Conserva quella piena e non cancellare i file a mano."
	for s, atteso := range map[string]string{
		testoDiPrima(1, 3_600_000_000, adesso, adesso): "Sulla chiavetta c'è 1 backup di prima di un ritorno alla versione precedente (3,6 GB): " +
			"si toglie da solo a partire dal prossimo" + fine,
		testoDiPrima(11, 39_600_000_000, alle(2027, 3, 2, 0, 30), adesso): "Sulla chiavetta ci sono 11 backup di prima di un ritorno alla versione " +
			"precedente (39,6 GB): si tolgono da soli a partire dal 02/03/2027, dopo un" + fine,
		testoDiPrima(2, 10, adesso, adesso): "Sulla chiavetta ci sono 2 backup di prima di un ritorno alla versione precedente (meno di 0,1 GB): " +
			"si tolgono da soli a partire dal prossimo" + fine,
	} {
		if s != atteso {
			t.Errorf("%q, atteso %q", s, atteso)
		}
		if m := reDiPrima.FindStringSubmatch("errore. " + s); m == nil || m[1] != s {
			t.Errorf("non riconosciuta: %q", s)
		}
		// I motivi registrati prima della slice 279 hanno le parole vecchie, e l'avviso li deve riconoscere ancora.
		vecchia := strings.Replace(s, "chi ti aiuta con GestRip", "chi ha installato GestRip", 1)
		if m := reDiPrima.FindStringSubmatch("errore. " + vecchia); vecchia == s || m == nil || m[1] != vecchia {
			t.Errorf("non riconosciuta: %q", vecchia)
		}
	}
}

// Un archivio tolto non si toglie una seconda volta: né una copia rimessa a mano, né il file rimasto da un blackout fra
// il segno e la cancellazione; e un ritorno annotato dopo non riattiva quel percorso.
func TestDiPrimaToltoUnaVoltaSola(t *testing.T) {
	ctx := context.Background()
	for _, blackout := range []bool{false, true} {
		r, nuovo, vecchio, adesso := scenaDiPrima(t)
		d := r.apri(t)
		b, err := os.ReadFile(vecchio.File)
		if err != nil {
			t.Fatal(err)
		}
		if blackout {
			primaDiTogliereArchivio = func(n string) {
				if n == filepath.Base(vecchio.File) {
					panic("blackout finto")
				}
			}
			func() {
				defer func() { primaDiTogliereArchivio = nil; _ = recover() }()
				_, _ = d.Ruota(ctx, r.d, nuovo, clock.NuovoFinto(adesso))
			}()
		} else if e, err := d.Ruota(ctx, r.d, nuovo, clock.NuovoFinto(adesso)); err != nil || len(e.DiPrima) != 1 {
			t.Fatalf("%+v %v", e, err)
		} else if err := os.WriteFile(vecchio.File, b, 0o600); err != nil {
			t.Fatal(err)
		}
		aggiungiDiPrima(t, r.d, db.DestinazioneChiavetta, vecchio.File, vecchio, strings.Repeat("b", 32), alle(2026, 8, 11, 12, 0))
		if e, err := d.Ruota(ctx, r.d, nuovo, clock.NuovoFinto(adesso)); err != nil || len(e.DiPrima)+len(e.Avvisi) != 0 {
			t.Errorf("blackout %v, seconda volta: %+v %v", blackout, e, err)
		}
		if _, err := os.Lstat(vecchio.File); err != nil {
			t.Error(err)
		}
	}
}

// Uno per backup, a turno: uno che non si legge resta e la volta dopo tocca all'altro. Uno stop, o il backup appena fatto
// che cambia durante la lettura, fermano tutto prima del segno: la riga si usa ancora.
func TestRuotaDiPrimaUnoPerVolta(t *testing.T) {
	ctx := context.Background()
	r, nuovo, vecchio, adesso := scenaDiPrima(t)
	d := r.apri(t)
	altro := r.archivio(t, alle(2026, 8, 10, 14, 0), false, false)
	aggiungiDiPrima(t, r.d, db.DestinazioneChiavetta, altro.File, altro, idRitorno, alle(2026, 8, 11, 12, 0))
	tolti := func() (n int) {
		for _, x := range righeDiPrima(t, r.d, db.DestinazioneChiavetta) {
			if x.Tolto {
				n++
			}
		}
		return n
	}
	i := 0
	cambia := ctxCheCambia{ctx, func() { i++; _ = os.Chtimes(nuovo.File, adesso.Add(time.Duration(i)*time.Second), adesso) }}
	if e, err := d.Ruota(cambia, r.d, nuovo, clock.NuovoFinto(adesso)); err != nil || len(e.DiPrima) != 0 || tolti() != 0 {
		t.Errorf("backup nuovo cambiato: %+v %v, segnati tolti %d", e, err, tolti())
	}
	if _, err := r.d.Scrittura.Exec(`UPDATE archivi_solo_rotazione SET provato_il = NULL`); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(vecchio.File, 0); err != nil {
		t.Fatal(err)
	}
	if e, err := d.Ruota(ctx, r.d, nuovo, clock.NuovoFinto(adesso)); err != nil || len(e.DiPrima) != 0 || len(e.Avvisi) != 1 || !strings.Contains(e.Avvisi[0], filepath.Base(vecchio.File)) {
		t.Errorf("illeggibile: %+v %v", e, err)
	}
	if e, err := d.Ruota(ctx, r.d, nuovo, clock.NuovoFinto(adesso.Add(time.Minute))); err != nil || !slices.Equal(e.DiPrima, []string{filepath.Base(altro.File)}) {
		t.Errorf("la volta dopo: %+v %v", e, err)
	}
	// Lo stop arrivato dopo la lettura (0), durante i controlli prima del segno (1), dopo il segno (2) e durante i controlli
	// subito prima della cancellazione (3).
	for quando := range 4 {
		r, _, vecchio, adesso := scenaDiPrima(t)
		aa := voceAperta(t, r.apri(t), vecchio)
		fermo, annulla := context.WithCancel(ctx)
		var e EsitoRotazione
		p := diPrima{archivioInCartella: aa, buone: righeDiPrima(t, r.d, db.DestinazioneChiavetta)}
		cancellato, controlli := false, 0
		ferma := func(x int) {
			if x == quando {
				annulla()
			}
		}
		p.togli(fermo, r.d, adesso, &e, func() (string, error) { ferma(0); return vecchio.SHA256, nil },
			func() error { controlli++; ferma(2*controlli - 1); return nil }, func(string) { ferma(2) },
			func() error { cancellato = true; return nil })
		annulla()
		x := righeDiPrima(t, r.d, db.DestinazioneChiavetta)[0]
		if cancellato || len(e.DiPrima) != 0 || len(e.Avvisi) != 1 || x.Tolto != (quando >= 2) {
			t.Errorf("stop %d: %+v, cancellato %v, riga %+v", quando, e, cancellato, x)
		}
	}
}

func voceAperta(t *testing.T, d *Destinazione, v Risultato) archivioInCartella {
	t.Helper()
	w, err := guardaVoce(d.d, filepath.Base(v.File))
	if err != nil {
		t.Fatal(err)
	}
	return archivioInCartella{voce: w}
}

// Un'altra chiavetta con le copie identiche dei vecchi e il solo backup nuovo: i 7 + 4 del registro non ci sono, non si
// toglie niente. Quando si sono riformati sì. Anche uno solo con altri byte ferma. Lo stesso sul server.
func TestDiPrimaSoloConI7piu4(t *testing.T) {
	ctx := context.Background()
	r, _, vecchio, _ := scenaDiPrima(t)
	d := r.apri(t)
	for _, n := range voceDi(t, r.chiavetta) {
		if n != filepath.Base(vecchio.File) {
			if err := os.Remove(filepath.Join(r.chiavetta, n)); err != nil {
				t.Fatal(err)
			}
		}
	}
	tolto := time.Time{}
	for _, at := range ogniNotte(alle(2026, 11, 26, 0, 0), alle(2027, 1, 20, 0, 0)) {
		e, err := d.Ruota(ctx, r.d, r.archivio(t, at, true, true), clock.NuovoFinto(at.Add(time.Hour)))
		if err != nil {
			t.Fatal(err)
		}
		if len(e.DiPrima) == 1 {
			tolto = at
			break
		}
		if len(e.Avvisi) != 1 || !strings.Contains(e.Avvisi[0], "da tenere (7 + 4)") {
			t.Fatalf("%v: %+v", at, e)
		}
	}
	// La settimana del 23/11 è mista: il suo ultimo archivio è di domenica 29, su quella nuova. Quella del 16/11, l'ultima
	// solo sulla vecchia, esce quando il più vecchio dei giornalieri è nella quinta settimana dopo (21/12): il 27/12.
	if g := tolto.In(clock.Roma).Format(time.DateOnly); g != "2026-12-27" {
		t.Errorf("tolto il %s", g)
	}

	r, nuovo, _, adesso := scenaDiPrima(t)
	if err := os.WriteFile(filepath.Join(r.chiavetta, NomeArchivio(alle(2026, 11, 22, 2, 30))), []byte("altri byte"), 0o600); err != nil {
		t.Fatal(err)
	}
	if e, err := r.apri(t).Ruota(ctx, r.d, nuovo, clock.NuovoFinto(adesso)); err != nil || len(e.DiPrima) != 0 || !strings.Contains(strings.Join(e.Avvisi, ""), "ne mancano 1") {
		t.Errorf("altri byte: %+v %v", e, err)
	}

	// Un file non normale non conta, anche con i byte giusti.
	n := NomeArchivio(alle(2026, 11, 25, 2, 30))
	if err := settePiuQuattro([]db.ArchivioRegistrato{{Riuscita: true, Archivio: "/x/" + n, Byte: 5}},
		[]archivioInCartella{{voce: voceCartella{nome: n, byte: 5}}}); err == nil {
		t.Error("contato un file non normale")
	}

	for _, manca := range []string{"", "file", "byte", "collegamento"} {
		c := nuovaCopiaProva(t)
		notti(t, c.d, alle(2026, 8, 11, 12, 0), 90)
		uno := c.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
		f := c.srv.Locale(path.Join(cartellaRemota, c.remotoRegistratoIn(t, alle(2026, 11, 20, 2, 30), cartellaRemota, "/home"+cartellaRemota, true, true)))
		switch manca {
		case "file":
			_ = os.Remove(f)
		case "collegamento":
			fi, _ := os.Stat(f)
			_ = os.Remove(f)
			_ = os.Symlink(strings.Repeat("x", int(fi.Size())), f)
		case "byte":
			_ = os.WriteFile(f, []byte("altri byte"), 0o600)
		}
		e := c.notteRemota(t, alle(2026, 11, 26, 2, 30))
		if slices.Contains(e.DiPrima, uno) != (manca == "") || slices.Contains(c.sulServer(t), uno) != (manca != "") || (len(e.Avvisi) == 0) != (manca == "") {
			t.Errorf("server, manca %q: %+v", manca, e)
		}
	}
}

// In un uso normale, con più backup al giorno, verifiche fallite, settimane saltate e l'ora che cambia, i 7 + 4 scelti dal
// registro intero sono sempre fra quelli che la rotazione di sempre ha tenuto: la guardia non resta ferma. Con archivi
// persi (tolti dalla versione nuova prima di un ritorno, o a mano) riparte da sola.
func TestI7piu4DelRegistroCiSonoSempre(t *testing.T) {
	for seme := range uint64(30) {
		caso := rand.New(rand.NewPCG(seme, 271))
		var registro []db.ArchivioRegistrato
		var presenti []archivioInCartella
		persi, ferma := -1, 0
		for g := range 400 {
			if g%90 > 70 && g%90 < 70+int(seme%15) {
				continue // il PC spento anche due settimane
			}
			for range 1 + caso.IntN(3) {
				at := alle(2026, 1, 1+g, 0, 0).Add(time.Duration(caso.IntN(24*60*60)) * time.Second)
				if len(presenti) > 0 && !at.After(presenti[0].t) {
					continue
				}
				ok := caso.IntN(8) > 0
				n := NomeArchivio(at)
				registro = append(registro, db.ArchivioRegistrato{Riuscita: ok, Archivio: "/x/" + n, Byte: int64(g + 1)})
				presenti = append([]archivioInCartella{{voce: voceCartella{nome: n, normale: true, byte: int64(g + 1)}, t: at,
					registrato: true, verificato: ok}}, presenti...)
				tieni := daTenere(presenti, fusoRotazione)
				presenti = slices.DeleteFunc(presenti, func(a archivioInCartella) bool { return ok && !tieni[a.voce.nome] })
				err := settePiuQuattro(registro, presenti)
				if persi < 0 && err != nil {
					t.Fatalf("seme %d, giorno %d: %v", seme, g, err)
				}
				if err != nil {
					ferma = g
				}
			}
			if g == 200 {
				persi = g
				presenti = presenti[:1]
			}
		}
		if ferma < 200 || ferma > 260 {
			t.Errorf("seme %d: con gli archivi persi il giorno 200 ferma fino al %d", seme, ferma)
		}
	}
}

// Senza niente di scaduto da provare, o con la rotazione remota non riuscita, non si apre nemmeno la connessione. Se la
// copia appena fatta non è più nell'elenco lo si dice.
func TestDiPrimaSulServerSenzaMotivo(t *testing.T) {
	ctx := context.Background()
	c := nuovaCopiaProva(t)
	notti(t, c.d, alle(2026, 8, 11, 12, 0), 90)
	uno := c.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
	at := alle(2026, 11, 26, 2, 30)
	ris, v := c.archivioGrande(t, at, 5000)
	copia, err := c.copia(t, ctx, ris, v, at)
	if err != nil {
		t.Fatal(err)
	}
	collegamenti := 0
	vera := c.rm.Componi
	c.rm.Componi = func(ctx context.Context, indirizzo string) (net.Conn, error) {
		collegamenti++
		return vera(ctx, indirizzo)
	}
	o := clock.NuovoFinto(at.Add(10 * time.Minute))
	for _, q := range []string{`tolto_il = '2026-11-20T00:00:00.000000Z'`, `diverso_il = '2026-11-20T00:00:00.000000Z'`, `scade_il = '2026-12-20T00:00:00.000000Z'`} {
		if _, err := c.d.Scrittura.Exec(`UPDATE archivi_solo_rotazione SET ` + q); err != nil {
			t.Fatal(err)
		}
		if e := c.rm.TogliDiPrima(ctx, c.d, copia, ris, OraPredefinita, o); len(e.DiPrima)+len(e.Avvisi)+collegamenti != 0 {
			t.Errorf("%s: %+v, %d collegamenti", q, e, collegamenti)
		}
		if _, err := c.d.Scrittura.Exec(`UPDATE archivi_solo_rotazione SET tolto_il = NULL, diverso_il = NULL, scade_il = '2026-11-09T10:00:00.000000Z'`); err != nil {
			t.Fatal(err)
		}
	}
	g := Giro{DB: c.d, Remoto: c.rm, Registro: o}
	copia.Ruotata = false
	if e, err := g.DiPrimaSulServer(ctx, EsitoGiro{Risultato: ris, Remoto: copia}); err != nil || len(e.DiPrima)+len(e.Avvisi)+collegamenti != 0 {
		t.Errorf("rotazione non riuscita: %+v %v", e, err)
	}
	copia.Ruotata = true
	// Una riga scaduta di un file che la rotazione non ha visto (non c'è più, o sta in un'altra cartella).
	senza := copia
	senza.Rotazione.Lasciati = []string{NomeArchivio(alle(2026, 8, 8, 2, 30))}
	if e, err := g.DiPrimaSulServer(ctx, EsitoGiro{Risultato: ris, Remoto: senza}); err != nil || len(e.DiPrima)+len(e.Avvisi)+collegamenti != 0 {
		t.Errorf("file non visto: %+v %v", e, err)
	}
	var righe strings.Builder
	g.Dire = func(r string) error { righe.WriteString(r); return nil }
	f := c.srv.Locale(copia.Archivio)
	if err := os.Rename(f, f+".via"); err != nil {
		t.Fatal(err)
	}
	if e, err := g.DiPrimaSulServer(ctx, EsitoGiro{Risultato: ris, Remoto: copia}); err != nil || len(e.DiPrima) != 0 ||
		!strings.Contains(righe.String(), errNuovoCambiato.Error()) {
		t.Errorf("copia sparita: %+v %v %q", e, err, righe.String())
	}
	if err := os.Rename(f+".via", f); err != nil {
		t.Fatal(err)
	}
	if e, err := g.DiPrimaSulServer(ctx, EsitoGiro{Risultato: ris, Remoto: copia}); err != nil || !slices.Equal(e.DiPrima, []string{uno}) ||
		!strings.Contains(righe.String(), "tolto "+uno+" dal server") {
		t.Errorf("alla fine: %+v %v %q", e, err, righe.String())
	}
}

// Il tempo massimo ferma qualunque operazione, non solo la lettura: il giro finisce subito dopo, anche se il server
// tiene viva la connessione. La copia resta riuscita.
func TestDiPrimaTempoMassimoSulServer(t *testing.T) {
	lento := func() { time.Sleep(3 * time.Second) }
	for nome, g := range map[string]func(n *int) sftpfinto.Guasti{
		"elenco": func(n *int) sftpfinto.Guasti {
			return sftpfinto.Guasti{DopoLista: func() {
				if *n++; *n == 3 {
					lento()
				}
			}}
		},
		"lettura":        func(*int) sftpfinto.Guasti { return sftpfinto.Guasti{AllaPrimaLettura: lento} },
		"lettura e fine": func(*int) sftpfinto.Guasti { return sftpfinto.Guasti{FermoAllaLettura: true} },
	} {
		t.Run(nome, func(t *testing.T) {
			c := nuovaCopiaProva(t)
			notti(t, c.d, alle(2026, 8, 11, 12, 0), 90)
			uno := c.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
			c.rm.TempoImpronta, c.rm.TempoSenzaRisposte = 300*time.Millisecond, time.Minute
			n := 0
			c.srv.Imposta(g(&n))
			at := alle(2026, 11, 26, 2, 30)
			ris, v := c.archivioGrande(t, at, 5000)
			copia, err := c.copia(t, context.Background(), ris, v, at)
			if err != nil || !copia.Ruotata {
				t.Fatal(err)
			}
			p := clock.Parti()
			e := c.rm.TogliDiPrima(context.Background(), c.d, copia, ris, OraPredefinita, clock.NuovoFinto(at.Add(10*time.Minute)))
			if d := p.Trascorso(); d > 2*time.Second {
				t.Errorf("finito dopo %v", d)
			}
			if len(e.DiPrima) != 0 || len(e.Avvisi) != 1 || !strings.Contains(e.Avvisi[0], "durata massima") || !slices.Contains(c.sulServer(t), uno) {
				t.Errorf("esito %+v", e)
			}
		})
	}
}

// La rilettura dal server comincia quando la copia remota e il backup sono già scritti: ventisei ore dopo la copia di
// prima, con la rilettura ancora in corso, nessun allarme; e un blackout lì non perde niente.
func TestDiPrimaDopoAverRegistratoTutto(t *testing.T) {
	ctx := context.Background()
	at := alle(2026, 11, 26, 2, 30)
	sc := nuovaScenaRemota(t, at)
	c := &copiaProva{ruotaProva: &ruotaProva{scena: sc.pn.s, d: sc.d}, srv: sc.srv}
	notti(t, sc.d, alle(2026, 8, 11, 12, 0), 90)
	uno := c.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
	visto := false
	sc.srv.Imposta(sftpfinto.Guasti{AllaPrimaLettura: func() {
		visto = true
		if v := sc.pn.n.InCorso(); !v.IsZero() { // slice 296: l'esito c'è già, la pagina non aspetta ore
			t.Errorf("durante la rilettura il backup è ancora in corso dalle %v", v)
		}
		var copie, esecuzioni int
		if err := sc.d.Lettura.QueryRow(`SELECT (SELECT count(*) FROM copie_remote WHERE esito = 'ok'),
			(SELECT count(*) FROM esecuzioni_backup WHERE esito = 'ok' AND iniziato_il > '2026-11-25')`).Scan(&copie, &esecuzioni); err != nil || copie != 1 || esecuzioni != 1 {
			t.Errorf("durante la rilettura: %d copie e %d backup, %v", copie, esecuzioni, err)
		}
	}})
	log := registroProva(sc.pn.n)
	if e, fatto, err := sc.pn.n.Giro(ctx); err != nil || !fatto || e.Esito != EsitoOK {
		t.Fatalf("giro: %+v %v %v", e, fatto, err)
	}
	if !visto || slices.Contains(c.sulServer(t), uno) || !strings.Contains(log.String(), uno) {
		t.Errorf("riletto %v, sul server %v, registro %s", visto, c.sulServer(t), log)
	}
}

// Voce B della decisione: i 90 turni arrivano solo se lo storico non si sfoltisce. Cento turni e un backup vero ci sono
// ancora tutti, e nessun codice né migrazione cancella righe di esecuzioni_backup (il ripristino la svuota con la
// tabella nuova). Chi vuole sfoltirla deve tenere almeno GiorniDopoIlRitorno turni dopo ogni ritorno annotato.
func TestLoStoricoTiene90Turni(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 26, 2, 30))
	ritorno := alle(2026, 8, 1, 12, 0)
	notti(t, pn.p.s.DB, ritorno, 100)
	if _, _, err := pn.n.Giro(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n, err := db.NottiConBackup(context.Background(), pn.p.s.DB.Lettura, ritorno, pn.o.Adesso()); err != nil || n != 101 {
		t.Errorf("%d turni, %v", n, err)
	}
	cancella := regexp.MustCompile(`(?i)(delete\s+from|drop\s+table(\s+if\s+exists)?|replace\s+into|update|alter\s+table)\s+["\x60]?esecuzioni_backup`)
	permessi := map[string]bool{"internal/backup/notturno.go": true, "internal/db/archivi_rotazione.go": true, "internal/db/ripristino.go": true,
		"internal/importer/mappa.go": true, "internal/db/migrazioni/0022_esecuzioni_backup.sql": true,
		"internal/db/migrazioni/0023_prove_ripristino.sql": true, "internal/db/migrazioni/0024_copie_remote.sql": true}
	radice := filepath.Join("..", "..")
	for _, dir := range []string{"internal", "cmd"} {
		if err := filepath.WalkDir(filepath.Join(radice, dir), func(p string, x fs.DirEntry, err error) error {
			if err != nil || x.IsDir() || strings.HasSuffix(p, "_test.go") || !strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, ".sql") {
				return err
			}
			b, err := os.ReadFile(p)
			rel, _ := filepath.Rel(radice, p)
			if s := string(b); strings.Contains(s, "esecuzioni_backup") && !permessi[filepath.ToSlash(rel)] || cancella.MatchString(s) {
				t.Errorf("%s: esecuzioni_backup serve intera alla scadenza della slice 271", rel)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// La rilettura può durare ore: quello che cambia intanto (o fra il segno e la cancellazione) ferma tutto, sulla chiavetta.
func TestDiPrimaCambiaDuranteLaRilettura(t *testing.T) {
	t.Cleanup(func() { primaDiTogliereArchivio = nil })
	for nome, c := range map[string]struct {
		avviso string
		fai    func(t *testing.T, r *ruotaProva, nuovo Risultato, o *clock.Finto)
	}{
		"sparisce uno dei 7 + 4": {"ne mancano 1", func(t *testing.T, r *ruotaProva, _ Risultato, _ *clock.Finto) {
			_ = os.Remove(filepath.Join(r.chiavetta, NomeArchivio(alle(2026, 11, 22, 2, 30))))
		}},
		"orologio indietro, prima della verifica": {"un'ora nel futuro", func(t *testing.T, r *ruotaProva, nuovo Risultato, o *clock.Finto) {
			_, avanti, err := db.IstantiRegistroBackup(context.Background(), r.d.Lettura)
			if err != nil {
				t.Error(err)
			}
			o.Imposta(avanti.Add(-time.Second))
		}},
		"orologio indietro, prima della scadenza": {errNonScaduto.Error(), func(t *testing.T, r *ruotaProva, _ Risultato, o *clock.Finto) {
			o.Imposta(alle(2026, 11, 8, 2, 30))
		}},
	} {
		for _, dopoIlSegno := range []bool{false, true} {
			t.Run(fmt.Sprint(nome, ", dopo il segno ", dopoIlSegno), func(t *testing.T) {
				r, nuovo, vecchio, adesso := scenaDiPrima(t)
				o := clock.NuovoFinto(adesso)
				tolti, fatto := 0, false
				fai := func() {
					if !fatto {
						fatto = true
						c.fai(t, r, nuovo, o)
					}
				}
				primaDiTogliereArchivio = func(n string) {
					if tolti++; n == filepath.Base(vecchio.File) {
						fai()
					}
				}
				ctx := ctxCheCambia{context.Background(), func() {
					if !dopoIlSegno && tolti == 3 { // la rotazione di sempre ha finito
						fai()
					}
				}}
				e, err := r.apri(t).Ruota(ctx, r.d, nuovo, o)
				if err != nil || !fatto || len(e.DiPrima) != 0 || len(e.Avvisi) != 1 || !strings.Contains(e.Avvisi[0], c.avviso) {
					t.Errorf("fatto %v, %+v %v", fatto, e, err)
				}
				if x := righeDiPrima(t, r.d, db.DestinazioneChiavetta)[0]; x.Tolto != dopoIlSegno || !slices.Contains(voceDi(t, r.chiavetta), filepath.Base(vecchio.File)) {
					t.Errorf("riga %+v", x)
				}
			})
		}
	}
}

// Lo stesso sul server, dove può anche spegnersi o cambiare la copia remota e la cartella diventare un collegamento.
func TestDiPrimaCambiaDuranteLaRiletturaDalServer(t *testing.T) {
	t.Cleanup(func() { primaDiTogliereRemoto = nil })
	ctx := context.Background()
	at := alle(2026, 11, 26, 2, 30)
	collegamento := func(t *testing.T, c *copiaProva, _ *clock.Finto) {
		f := c.srv.Locale(cartellaRemota)
		if err := errors.Join(os.Rename(f, f+"-vera"), os.Symlink(f+"-vera", f)); err != nil {
			t.Error(err)
		}
	}
	for nome, c := range map[string]struct {
		avviso string
		fai    func(t *testing.T, c *copiaProva, o *clock.Finto)
	}{
		"sparisce uno dei 7 + 4": {"ne mancano 1", func(t *testing.T, c *copiaProva, _ *clock.Finto) {
			_ = os.Remove(c.srv.Locale(path.Join(cartellaRemota, NomeArchivio(alle(2026, 11, 20, 2, 30)))))
		}},
		"orologio indietro": {errNonScaduto.Error(), func(t *testing.T, _ *copiaProva, o *clock.Finto) {
			o.Imposta(alle(2026, 11, 8, 2, 30))
		}},
		"copia remota spenta": {errRemotoCambiato.Error(), func(t *testing.T, c *copiaProva, _ *clock.Finto) {
			if err := TogliConfigRemota(ctx, c.d); err != nil {
				t.Error(err)
			}
		}},
		"copia remota cambiata": {errRemotoCambiato.Error(), func(t *testing.T, c *copiaProva, _ *clock.Finto) {
			x := c.rm.Config
			x.Host = "altro.invalid"
			if err := ScriviConfigRemota(ctx, c.d, x, at); err != nil {
				t.Error(err)
			}
		}},
		"configurazione illeggibile": {errRemotoCambiato.Error(), func(t *testing.T, c *copiaProva, _ *clock.Finto) {
			if _, err := c.d.Scrittura.Exec(`UPDATE impostazioni SET valore = '{}' WHERE chiave = ?`, ChiaveRemoto); err != nil {
				t.Error(err)
			}
		}},
		"la cartella diventa un collegamento": {ErrCartellaRemota.Error(), collegamento},
	} {
		for _, dopoIlSegno := range []bool{false, true} {
			t.Run(fmt.Sprint(nome, ", dopo il segno ", dopoIlSegno), func(t *testing.T) {
				p := nuovaCopiaProva(t)
				notti(t, p.d, alle(2026, 8, 11, 12, 0), 90)
				p.remotoRegistrato(t, alle(2026, 11, 20, 2, 30), true, true)
				uno := p.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
				o := clock.NuovoFinto(at.Add(10 * time.Minute))
				ris, v := p.archivioGrande(t, at, 5000)
				copia, err := p.copia(t, ctx, ris, v, at)
				if err != nil {
					t.Fatal(err)
				}
				primaDiTogliereRemoto = nil
				if dopoIlSegno {
					primaDiTogliereRemoto = func(string) { c.fai(t, p, o) }
				} else {
					p.srv.Imposta(sftpfinto.Guasti{AllaPrimaLettura: func() { c.fai(t, p, o) }})
				}
				e := p.rm.TogliDiPrima(ctx, p.d, copia, ris, OraPredefinita, o)
				if len(e.DiPrima) != 0 || len(e.Avvisi) != 1 || !strings.Contains(e.Avvisi[0], uno) || !strings.Contains(e.Avvisi[0], c.avviso) {
					t.Errorf("%+v", e)
				}
				if x := righeDiPrima(t, p.d, db.DestinazioneSFTP)[0]; x.Tolto != dopoIlSegno || !slices.Contains(p.sulServer(t), uno) {
					t.Errorf("riga %+v, sul server %v", x, p.sulServer(t))
				}
			})
		}
	}
	// La cartella già un collegamento quando ci si ricollega: non si legge niente.
	p := nuovaCopiaProva(t)
	notti(t, p.d, alle(2026, 8, 11, 12, 0), 90)
	uno := p.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
	ris, v := p.archivioGrande(t, at, 5000)
	copia, err := p.copia(t, ctx, ris, v, at)
	if err != nil {
		t.Fatal(err)
	}
	collegamento(t, p, nil)
	e := p.rm.TogliDiPrima(ctx, p.d, copia, ris, OraPredefinita, clock.NuovoFinto(at.Add(10*time.Minute)))
	if len(e.DiPrima) != 0 || len(e.Avvisi) != 1 || strings.Contains(e.Avvisi[0], uno) || !strings.Contains(e.Avvisi[0], ErrCartellaRemota.Error()) {
		t.Errorf("collegamento: %+v", e)
	}
}

// Se la riga dello storico o quella della copia remota non si scrive, la rilettura non parte: per ore il backup o la
// copia sembrerebbero mancare.
func TestDiPrimaSenzaLeRigheDelGiro(t *testing.T) {
	ctx := context.Background()
	vecchio := inserisciEsecuzione
	t.Cleanup(func() { inserisciEsecuzione = vecchio })
	for _, manca := range []string{"", "storico", "copia"} {
		sc := nuovaScenaRemota(t, alle(2026, 11, 26, 2, 30))
		c := &copiaProva{ruotaProva: &ruotaProva{scena: sc.pn.s, d: sc.d}, srv: sc.srv}
		notti(t, sc.d, alle(2026, 8, 11, 12, 0), 90)
		uno := c.remotoDiPrima(t, alle(2026, 8, 9, 2, 30), cartellaRemota)
		inserisciEsecuzione = vecchio
		switch manca {
		case "storico":
			inserisciEsecuzione = func(context.Context, *db.DB, string, ...any) (sql.Result, error) {
				return nil, errors.New("scrittura non riuscita")
			}
		case "copia":
			if _, err := sc.d.Scrittura.Exec(`CREATE TRIGGER prova BEFORE INSERT ON copie_remote BEGIN SELECT RAISE(ABORT, 'prova'); END`); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := sc.pn.n.Giro(ctx); (err == nil) != (manca == "") {
			t.Errorf("manca %q: %v", manca, err)
		}
		if x := righeDiPrima(t, sc.d, db.DestinazioneSFTP)[0]; x.ProvatoIl.IsZero() != (manca != "") || slices.Contains(c.sulServer(t), uno) != (manca != "") {
			t.Errorf("manca %q: riga %+v", manca, x)
		}
	}
}

// Se dopo le due copie riuscite non si legge l'ora del backup, la rilettura non parte ed è un avviso, non un errore.
func TestDiPrimaSulServerSenzaOra(t *testing.T) {
	p := nuovaCopiaProva(t)
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	var righe []string
	g := Giro{DB: p.d, Remoto: p.rm, Dire: func(r string) error { righe = append(righe, r); return nil }}
	e, err := g.DiPrimaSulServer(ctx, EsitoGiro{Remoto: EsitoCopiaRemota{Ruotata: true}})
	if err != nil || len(e.Avvisi) != 1 || len(e.DiPrima) != 0 || len(righe) != 1 || !strings.Contains(righe[0], "non toccati") {
		t.Errorf("%+v %v %q", e, err, righe)
	}
}
