package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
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
		riga(t, d, AvvioAutomatico, g.Format(time.DateOnly), EsitoFallito, alle(g.Year(), g.Month(), g.Day(), 2, 35))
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
	if volte != 1 {
		t.Errorf("riuscito, ma rifatto: %d copie", volte)
	}
	if v := righeDiPrima(t, d, db.DestinazioneChiavetta); len(v) != 2 || !n.recuperato {
		t.Errorf("dopo un riavvio %d righe", len(v))
	}

	// Le notti dal 4/9 all'1/12 sono 89 nello storico, quella del 2/12 (la novantesima) è vera ma è prima delle 90
	// giornate intere; il 3/12 si tolgono.
	notti(t, d, ritorno, 89)
	giro(n, alle(2026, 12, 2, 2, 30))
	if v := voceDi(t, pn.s.chiavetta); !slices.Contains(v, due) || !slices.Contains(v, tre) {
		t.Fatalf("tolti prima dei 90 giorni: %v", v)
	}
	giro(n, alle(2026, 12, 3, 2, 30))
	v2 := voceDi(t, pn.s.chiavetta)
	if slices.Contains(v2, due) || slices.Contains(v2, tre) || !slices.Contains(v2, uno) || len(v2) != 4 { // uno, quello subito dopo il ritorno, 2/12 e 3/12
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
	if s := log.String(); strings.Count(s, "level=WARN") != 1 || !strings.Contains(s, filepath.Base(rotto)) || pn.n.recuperato {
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
	if err := os.Mkdir(rimasta, 0o700); err != nil {
		t.Fatal(err)
	}
	if v, err := l.PulisciResti(); err != nil || !slices.Contains(v, filepath.Base(rimasta)) {
		t.Errorf("resti tolti %v %v", v, err)
	}
	_ = l.Rilascia()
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
		{"la tabella non si legge", false, "non guardati", func(t *testing.T, r *ruotaProva, v Risultato, adesso *time.Time) {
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
			e, err := d.Ruota(context.Background(), r.d, nuovo, adesso)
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
				if e, err := d.Ruota(context.Background(), r.d, nuovo, adesso); err != nil || len(e.Avvisi) != 0 || len(e.DiPrima) != 0 {
					t.Errorf("seconda volta: %+v %v", e, err)
				}
			}
		})
	}
	// Le guardie di sempre vengono prima: con un dubbio sul nuovo archivio non si toglie neanche questo.
	r, nuovo, vecchio, adesso := scenaDiPrima(t)
	nuovo.SHA256 = strings.Repeat("0", 64)
	if e, err := r.apri(t).Ruota(context.Background(), r.d, nuovo, adesso); !errors.Is(err, ErrRotazione) || len(e.DiPrima) != 0 {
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
	if e, _ := r.apri(t).Ruota(ctx, r.d, nuovo, adesso); len(e.DiPrima) != 0 {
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
	togliVoce = func(c *os.File, x string) error {
		if x == n {
			return errors.New("finto")
		}
		return vera(c, x)
	}
	if e, err := d.Ruota(context.Background(), r.d, nuovo, adesso); err != nil || len(e.Tolti) != 3 || len(e.DiPrima) != 0 {
		t.Fatalf("prima volta: %+v %v", e, err)
	}
	togliVoce = func(c *os.File, x string) error { return errors.Join(vera(c, x), c.Close()) } // chiusa: il fsync fallisce
	if e, err := d.Ruota(context.Background(), r.d, nuovo, adesso); err == nil || !strings.Contains(err.Error(), "fsync") ||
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
		e, errR := r.apri(t).Ruota(ctx, r.d, nuovo, base.Add(time.Hour))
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
	notte := func(g int) EsitoCopiaRemota {
		t.Helper()
		at := alle(2026, 11, g, 2, 30)
		ris, v := c.archivioGrande(t, at, 5000)
		prima := voceDi(t, c.dati)
		e, err := c.copia(t, context.Background(), ris, v, at.Add(10*time.Minute))
		if err != nil || !e.Registrato || len(e.Rotazione.Avvisi) != 0 {
			t.Fatalf("notte %d: %+v %v", g, e, err)
		}
		if dopo := voceDi(t, c.dati); !slices.Equal(prima, dopo) {
			t.Errorf("scritto sul disco: %v, prima %v", dopo, prima)
		}
		return e
	}
	if e := notte(9); len(e.Rotazione.DiPrima) != 0 {
		t.Errorf("prima della scadenza: %+v", e.Rotazione)
	}
	if e := notte(20); !slices.Equal(e.Rotazione.DiPrima, []string{uno}) || !slices.Contains(e.Rotazione.Lasciati, due) {
		t.Errorf("prima notte: %+v", e.Rotazione)
	}
	if e := notte(21); !slices.Equal(e.Rotazione.DiPrima, []string{due}) {
		t.Errorf("seconda notte: %+v", e.Rotazione)
	}
	if e := notte(22); len(e.Rotazione.DiPrima) != 0 || !slices.Contains(c.sulServer(t), estraneo) {
		t.Errorf("terza notte: %+v, sul server %v", e.Rotazione, c.sulServer(t))
	}
}

// Ogni dubbio sull'archivio remoto lo lascia, e la copia della notte è riuscita lo stesso. Quello provato va in fondo: la
// notte dopo tocca all'altro.
func TestRotazioneRemotaDiPrimaConUnDubbio(t *testing.T) {
	for _, c := range []struct {
		nome, avviso string
		prepara      func(t *testing.T, c *copiaProva, file string)
		altro        bool // la connessione resta buona: la notte dopo si toglie l'altro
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
		{"dura troppo", errTempoImpronta.Error(), func(t *testing.T, c *copiaProva, file string) {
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
			// Il secondo elenco è quello della rotazione (il primo è dei .pending).
			n := 0
			c.srv.Imposta(sftpfinto.Guasti{DopoLista: func() {
				if n++; n == 2 {
					_ = os.Chtimes(file, time.Unix(1, 0), time.Unix(1, 0))
				}
			}})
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
			ris, v := p.archivioGrande(t, at, 5000)
			var e EsitoCopiaRemota
			var err error
			aspettaChiusura(t, 20*time.Second, func() { e, err = p.copia(t, context.Background(), ris, v, at) })
			if err != nil || !e.Registrato || len(e.Rotazione.DiPrima) != 0 {
				t.Fatalf("copia: %+v %v", e, err)
			}
			if a := strings.Join(e.Rotazione.Avvisi, "\n"); !strings.Contains(a, uno) || !strings.Contains(a, c.avviso) {
				t.Errorf("avvisi %q", a)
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
			ris, v = p.archivioGrande(t, at.AddDate(0, 0, 1), 5000)
			e, err = p.copia(t, context.Background(), ris, v, at.AddDate(0, 0, 1))
			if err != nil || !slices.Equal(e.Rotazione.DiPrima, []string{due}) {
				t.Errorf("la notte dopo: %+v %v", e, err)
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
	at := alle(2026, 11, 26, 2, 30)
	ris, v := p.archivioGrande(t, at, 5000)
	if e, err := p.copia(t, context.Background(), ris, v, at); err != nil || len(e.Rotazione.DiPrima)+len(e.Rotazione.Avvisi) != 0 {
		t.Errorf("conosciuto: %+v %v", e, err)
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
		"dal 19/02/2027, dopo un backup riuscito. Per avere posto prima chiama l'assistenza."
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
	if err := dest.conArchiviDiPrima(ctx, d, pn.o.Adesso(), &os.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}); !strings.Contains(err.Error(), ". Sulla chiavetta ci sono 3 backup") {
		t.Errorf("ENOSPC: %v", err)
	}
	altro := errors.New("altro")
	if err := dest.conArchiviDiPrima(ctx, d, pn.o.Adesso(), altro); err != altro {
		t.Errorf("altro errore: %v", err)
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
	if s := testoDiPrima(1, 3_600_000_000, adesso, adesso); s != "Sulla chiavetta c'è 1 backup di prima di un ritorno alla versione "+
		"precedente (3,6 GB): si toglie da solo dopo il prossimo backup riuscito. Per avere posto prima chiama l'assistenza." {
		t.Error(s)
	}
	if s := testoDiPrima(11, 39_600_000_000, alle(2027, 3, 2, 0, 30), adesso); !strings.Contains(s, "11 backup di prima") ||
		!strings.Contains(s, "(39,6 GB): si tolgono da soli dal 02/03/2027, dopo") {
		t.Error(s)
	}
}
