package tornaindietro

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// schemaFinto ha le tabelle dei tipi mostrati, una tabella che non si mostra, il registro e le migrazioni.
const schemaFinto = `CREATE TABLE schema_migrations (versione INTEGER PRIMARY KEY);
INSERT INTO schema_migrations VALUES (1);
CREATE TABLE buste (id INTEGER PRIMARY KEY);
CREATE TABLE vendite (id INTEGER PRIMARY KEY);
CREATE TABLE foto_buste (id INTEGER PRIMARY KEY);
CREATE TABLE foto_vendite (id INTEGER PRIMARY KEY);
CREATE TABLE righe_emergenza (id INTEGER PRIMARY KEY);
CREATE TABLE clienti (id INTEGER PRIMARY KEY);
CREATE TABLE sessioni (id INTEGER PRIMARY KEY);
CREATE TABLE eventi_audit (id INTEGER PRIMARY KEY AUTOINCREMENT, azione TEXT);`

func apriFinto(t *testing.T, percorso string) *sql.DB {
	t.Helper()
	c, err := sql.Open("sqlite", db.URIDi(percorso))
	if err != nil {
		t.Fatal(err)
	}
	c.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func esegui(t *testing.T, c *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := c.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func righe(t *testing.T, c *sql.DB, tabella string, n int) {
	t.Helper()
	for range n {
		esegui(t, c, `INSERT INTO "`+tabella+`" DEFAULT VALUES`)
	}
}

// databasiFinti: il database di adesso e la copia di prima (VACUUM INTO, come una copia in rollback), con righe
// diverse. Nella copia: 3 buste, 1 vendita, 2 foto delle buste, 5 eventi. Dopo: 2 buste e 1 vendita in più, 1 foto
// di una vendita, 4 righe di emergenza, 2 clienti tolti, 7 sessioni (non si mostrano), 6 eventi nuovi.
func databasiFinti(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	adesso := apriFinto(t, filepath.Join(dir, "gestrip.db"))
	esegui(t, adesso, schemaFinto)
	righe(t, adesso, "buste", 3)
	righe(t, adesso, "vendite", 1)
	righe(t, adesso, "foto_buste", 2)
	righe(t, adesso, "clienti", 5)
	righe(t, adesso, "eventi_audit", 5)
	copia := filepath.Join(dir, "scambio-prima", "0123", "gestrip.db")
	if err := os.MkdirAll(filepath.Dir(copia), 0o700); err != nil {
		t.Fatal(err)
	}
	esegui(t, adesso, `VACUUM INTO ?`, copia)
	righe(t, adesso, "buste", 2)
	righe(t, adesso, "vendite", 1)
	righe(t, adesso, "foto_vendite", 1)
	righe(t, adesso, "righe_emergenza", 4)
	esegui(t, adesso, `DELETE FROM clienti WHERE id <= 2`)
	righe(t, adesso, "sessioni", 7)
	righe(t, adesso, "eventi_audit", 6)
	// Un evento vecchio cancellato (pulizia dei 5 anni) non cambia il conto: contano gli id dopo l'ultimo della copia.
	esegui(t, adesso, `DELETE FROM eventi_audit WHERE id = 1`)
	return adesso, copia
}

// inventario: OPS-21
// Voce OPS-20 (slice 215a): «cosa si perde» per tipo, in parole, adesso e nella copia di prima, più gli eventi del
// registro dopo l'ultimo della copia.
func TestContaPerdite(t *testing.T) {
	adesso, copia := databasiFinti(t)
	p, err := ContaPerdite(context.Background(), adesso, copia)
	if err != nil {
		t.Fatal(err)
	}
	attese := []Voce{{"buste", 5, 3}, {"vendite", 2, 1}, {"foto", 3, 2}, {"righe del registro di emergenza", 4, 0},
		{"clienti", 3, 5}, {"consegne agli artigiani", 0, 0}}
	if !slices.Equal(p.Voci, attese) {
		t.Errorf("voci %+v, attese %+v", p.Voci, attese)
	}
	if p.EventiDopo != 6 {
		t.Errorf("eventi dopo %d", p.EventiDopo)
	}
	if d := p.Voci[0].Differenza(); d != 2 {
		t.Errorf("differenza %d", d)
	}
}

// Ogni tabella dei tipi mostrati c'è nello schema vero (una tabella rinominata non deve sparire in silenzio), e il
// conto gira su un database migrato e sulla sua copia.
func TestContaPerditeSchemaVero(t *testing.T) {
	dir := t.TempDir()
	d, err := db.Apri(filepath.Join(dir, "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	if _, err := d.Migra(context.Background(), clock.NuovoFinto(time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	var tabelle []string
	r, err := d.Lettura.Query(`SELECT name FROM sqlite_schema WHERE type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	for r.Next() {
		var n string
		if err := r.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tabelle = append(tabelle, n)
	}
	if err := errors.Join(r.Err(), r.Close()); err != nil {
		t.Fatal(err)
	}
	for _, tipo := range tipiMostrati {
		for _, n := range tipo.tabelle {
			if !slices.Contains(tabelle, n) {
				t.Errorf("la tabella %s di «%s» non c'è nello schema", n, tipo.cosa)
			}
		}
	}
	copia := filepath.Join(dir, "copia.db")
	if _, err := d.Scrittura.Exec(`VACUUM INTO ?`, copia); err != nil {
		t.Fatal(err)
	}
	p, err := ContaPerdite(context.Background(), d.Lettura, copia)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Voci) != len(tipiMostrati) || p.EventiDopo != 0 {
		t.Errorf("%+v", p)
	}
}

// Una tabella nuova (che la copia di prima non ha, perché creata da una migrazione della versione nuova) conta tutta
// come persa.
func TestContaPerditeTabellaNuova(t *testing.T) {
	adesso, copia := databasiFinti(t)
	esegui(t, adesso, `CREATE TABLE consegne_artigiani (id INTEGER PRIMARY KEY)`)
	righe(t, adesso, "consegne_artigiani", 2)
	p, err := ContaPerdite(context.Background(), adesso, copia)
	if err != nil {
		t.Fatal(err)
	}
	if v := p.Voci[5]; v != (Voce{"consegne agli artigiani", 2, 0}) {
		t.Errorf("%+v", v)
	}
}

// Con il tempo scaduto il conto si ferma con l'errore del contesto (la pagina dice «troppo lento» e mostra il resto).
func TestContaPerditeTempoScaduto(t *testing.T) {
	adesso, copia := databasiFinti(t)
	ctx, ferma := context.WithTimeout(context.Background(), time.Nanosecond)
	defer ferma()
	<-ctx.Done()
	if _, err := ContaPerdite(ctx, adesso, copia); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("errore %v", err)
	}
}

// Il tempo massimo dei conteggi è corto: a negozio aperto la pagina non deve rallentare serve.
func TestTempoMassimoConteggi(t *testing.T) {
	if TempoMassimoConteggi != 5*time.Second {
		t.Fatalf("%v", TempoMassimoConteggi)
	}
}

// fotoDelFile sono inode, dimensione, mtime e permessi di un file.
type fotoDelFile struct {
	inode   uint64
	dim     int64
	mtime   time.Time
	modo    os.FileMode
	esiste  bool
	vicini  []string
	stCtime syscall.Timespec
}

func fotografaFile(t *testing.T, f string) fotoDelFile {
	t.Helper()
	fi, err := os.Lstat(f)
	if err != nil {
		t.Fatal(err)
	}
	st := fi.Sys().(*syscall.Stat_t)
	v, err := os.ReadDir(filepath.Dir(f))
	if err != nil {
		t.Fatal(err)
	}
	var nomi []string
	for _, e := range v {
		nomi = append(nomi, e.Name())
	}
	return fotoDelFile{inode: st.Ino, dim: fi.Size(), mtime: fi.ModTime(), modo: fi.Mode(), esiste: true, vicini: nomi, stCtime: st.Ctim}
}

func copiaIntatta(t *testing.T, copia string, prima fotoDelFile, contenuto []byte) {
	t.Helper()
	dopo := fotografaFile(t, copia)
	if dopo.inode != prima.inode || dopo.dim != prima.dim || !dopo.mtime.Equal(prima.mtime) || dopo.modo != prima.modo ||
		dopo.stCtime != prima.stCtime {
		t.Errorf("la copia è cambiata: prima %+v, dopo %+v", prima, dopo)
	}
	if !slices.Equal(dopo.vicini, prima.vicini) {
		t.Errorf("la cartella della copia è cambiata: prima %v, dopo %v", prima.vicini, dopo.vicini)
	}
	b, err := os.ReadFile(copia)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b, contenuto) {
		t.Error("il contenuto della copia è cambiato")
	}
}

// T3 (slice 215a): la copia si apre in sola lettura e immutabile: inode, dimensione, mtime, ctime, contenuto e
// cartella (nessun -wal, -shm o -journal creato) restano uguali.
func TestContaPerditeNonToccaLaCopia(t *testing.T) {
	adesso, copia := databasiFinti(t)
	if err := os.Chmod(copia, 0o600); err != nil {
		t.Fatal(err)
	}
	prima := fotografaFile(t, copia)
	contenuto, err := os.ReadFile(copia)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ContaPerdite(context.Background(), adesso, copia); err != nil {
		t.Fatal(err)
	}
	copiaIntatta(t, copia, prima, contenuto)
}

// T3, voce 49 di docs/domande-aperte.md: una copia con l'intestazione in WAL (byte 18-19 a 2) senza il -wal accanto,
// come dopo una chiusura ordinata. Si legge lo stesso, con i conti giusti, e niente compare accanto.
func TestContaPerditeCopiaConIntestazioneWAL(t *testing.T) {
	adesso, _ := databasiFinti(t)
	dir := t.TempDir()
	copia := filepath.Join(dir, "gestrip.db")
	c := apriFinto(t, copia)
	esegui(t, c, `PRAGMA journal_mode = WAL`)
	esegui(t, c, schemaFinto)
	righe(t, c, "buste", 4)
	righe(t, c, "eventi_audit", 8)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	contenuto, err := os.ReadFile(copia)
	if err != nil {
		t.Fatal(err)
	}
	if len(contenuto) < 20 || contenuto[18] != 2 || contenuto[19] != 2 {
		t.Fatalf("intestazione non in WAL: %v", contenuto[18:20])
	}
	prima := fotografaFile(t, copia)
	if !slices.Equal(prima.vicini, []string{"gestrip.db"}) {
		t.Fatalf("vicini dopo la chiusura ordinata: %v", prima.vicini)
	}
	p, err := ContaPerdite(context.Background(), adesso, copia)
	if err != nil {
		t.Fatal(err)
	}
	// Eventi di adesso: 2…11; dopo l'8 della copia: 9, 10, 11.
	if p.Voci[0] != (Voce{"buste", 5, 4}) || p.EventiDopo != 3 {
		t.Errorf("voci %+v, eventi dopo %d", p.Voci, p.EventiDopo)
	}
	copiaIntatta(t, copia, prima, contenuto)
}

// Una copia che non c'è non si crea (mode=ro): errore, e la cartella resta vuota.
func TestContaPerditeCopiaAssente(t *testing.T) {
	adesso, _ := databasiFinti(t)
	dir := t.TempDir()
	if _, err := ContaPerdite(context.Background(), adesso, filepath.Join(dir, "gestrip.db")); err == nil {
		t.Fatal("nessun errore")
	}
	if v, _ := os.ReadDir(dir); len(v) != 0 {
		t.Fatalf("creato %v", v)
	}
}

// Il tempo scade dopo i conteggi, prima di ognuna delle due letture del registro: ContaPerdite si ferma con l'errore
// del tempo scaduto anche lì (ogni lettura usa il contesto del chiamante, non uno suo).
func TestContaPerditeTempoScadePrimaDelRegistro(t *testing.T) {
	for _, passo := range []string{passoUltimoDellaCopia, passoEventiDiAdesso} {
		t.Run(passo, func(t *testing.T) {
			adesso, copia := databasiFinti(t)
			var visti []string
			vecchio := primaDi
			primaDi = func(ctx context.Context, p string) context.Context {
				visti = append(visti, p)
				if p != passo {
					return ctx
				}
				scaduto, ferma := context.WithDeadline(ctx, time.Now().Add(-time.Second))
				t.Cleanup(ferma)
				return scaduto
			}
			t.Cleanup(func() { primaDi = vecchio })
			_, err := ContaPerdite(context.Background(), adesso, copia)
			if !errors.Is(err, context.DeadlineExceeded) || visti[len(visti)-1] != passo {
				t.Fatalf("errore %v, passi %v", err, visti)
			}
		})
	}
}

// Gli id della copia con un buco (un evento cancellato prima dell'aggiornamento): conta l'id più alto della copia, non
// il numero delle sue righe. Copia: 1, 2, 4, 5. Adesso: 2, 4, 5 e 6…11 → 6 eventi dopo.
func TestContaPerditeIdConBuchi(t *testing.T) {
	dir := t.TempDir()
	adesso := apriFinto(t, filepath.Join(dir, "gestrip.db"))
	esegui(t, adesso, schemaFinto)
	righe(t, adesso, "eventi_audit", 5)
	esegui(t, adesso, `DELETE FROM eventi_audit WHERE id = 3`)
	copia := filepath.Join(dir, "copia.db")
	esegui(t, adesso, `VACUUM INTO ?`, copia)
	righe(t, adesso, "eventi_audit", 6)
	esegui(t, adesso, `DELETE FROM eventi_audit WHERE id = 1`)
	p, err := ContaPerdite(context.Background(), adesso, copia)
	if err != nil {
		t.Fatal(err)
	}
	if p.EventiDopo != 6 {
		t.Fatalf("eventi dopo %d", p.EventiDopo)
	}
}

// Il tempo scade durante una lettura lunga (una tabella grande, nella copia o nel database di adesso): la lettura si
// interrompe a metà, molto prima della sua fine naturale, con l'errore del tempo scaduto. Con la tabella grande nella
// copia il tempo è un decimo del giro intero (scade nella copia); nel database di adesso è un terzo (la copia è piccola e
// finisce, scade nel conto di adesso).
func TestContaPerditeTempoScadeDuranteUnaLettura(t *testing.T) {
	if testing.Short() {
		t.Skip("tabella grande")
	}
	// Righe larghe: il conto deve leggere tutte le pagine della tabella (circa 60 MB), non solo contare numeri.
	const grande = `CREATE TABLE grande (x BLOB);
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 200000)
		INSERT INTO grande (x) SELECT zeroblob(300) FROM n`
	for _, c := range []struct {
		dove     string
		frazione time.Duration
	}{{"copia", 10}, {"adesso", 3}} {
		t.Run(c.dove, func(t *testing.T) {
			adesso, copia := databasiFinti(t)
			if c.dove == "adesso" {
				esegui(t, adesso, grande)
			} else {
				cc := apriFinto(t, copia)
				esegui(t, cc, grande)
				if err := cc.Close(); err != nil {
					t.Fatal(err)
				}
			}
			intero := time.Duration(1 << 62)
			for range 3 {
				inizio := time.Now()
				if _, err := ContaPerdite(context.Background(), adesso, copia); err != nil {
					t.Fatal(err)
				}
				intero = min(intero, time.Since(inizio))
			}
			ctx, ferma := context.WithTimeout(context.Background(), intero/c.frazione)
			defer ferma()
			inizio := time.Now()
			_, err := ContaPerdite(ctx, adesso, copia)
			fermato := time.Since(inizio)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("errore %v (giro intero %v)", err, intero)
			}
			if fermato > intero*3/4 {
				t.Fatalf("fermato dopo %v, giro intero %v: la lettura non si è interrotta", fermato, intero)
			}
			t.Logf("giro intero %v, fermato dopo %v", intero, fermato)
		})
	}
}

// La copia si apre in sola lettura (mode=ro): una scrittura per sbaglio è rifiutata, non solo evitata.
func TestApriCopiaRifiutaLeScritture(t *testing.T) {
	_, copia := databasiFinti(t)
	c, err := ApriCopia(copia)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if _, err := c.Exec(`INSERT INTO buste DEFAULT VALUES`); err == nil {
		t.Fatal("scrittura riuscita sulla copia")
	}
}

// Voce 52 delle domande aperte, ripiego semplice (slice 223, D-230): se la copia cambia fra il Lstat di prima dei
// conteggi e quello di dopo (altro inode, dimensione o ora di modifica), niente numeri e ErrCopiaCambiata.
func TestContaPerditeCopiaCambiataDuranteLaLettura(t *testing.T) {
	for _, caso := range []string{"sostituita", "allungata", "toccata"} {
		t.Run(caso, func(t *testing.T) {
			adesso, copia := databasiFinti(t)
			chiamate := 0
			vecchio := fraILstat
			fraILstat = func(c string) {
				chiamate++
				if c != copia {
					t.Errorf("aggancio sulla copia %s", c)
				}
				vecchia, err := os.Lstat(copia)
				if err != nil {
					t.Fatal(err)
				}
				// Sostituita e allungata rimettono l'ora di modifica di prima: la prima la vede solo il confronto del
				// file (SameFile), la seconda solo quello della dimensione.
				rimettiOra := func() {
					if err := os.Chtimes(copia, vecchia.ModTime(), vecchia.ModTime()); err != nil {
						t.Fatal(err)
					}
				}
				switch caso {
				case "sostituita":
					b, err := os.ReadFile(copia)
					if err == nil {
						err = os.WriteFile(copia+".nuova", b, 0o600)
					}
					if err == nil {
						err = os.Rename(copia+".nuova", copia)
					}
					if err != nil {
						t.Fatal(err)
					}
					rimettiOra()
				case "allungata":
					f, err := os.OpenFile(copia, os.O_WRONLY|os.O_APPEND, 0)
					if err == nil {
						_, err = f.Write(make([]byte, 512))
						err = errors.Join(err, f.Close())
					}
					if err != nil {
						t.Fatal(err)
					}
					rimettiOra()
				case "toccata":
					fi, err := os.Lstat(copia)
					if err == nil {
						err = os.Chtimes(copia, fi.ModTime(), fi.ModTime().Add(-time.Hour))
					}
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			t.Cleanup(func() { fraILstat = vecchio })
			p, err := ContaPerdite(context.Background(), adesso, copia)
			if !errors.Is(err, ErrCopiaCambiata) || p.Voci != nil || p.EventiDopo != 0 || chiamate != 1 {
				t.Fatalf("copia cambiata: %+v, %v, aggancio chiamato %d volte", p, err, chiamate)
			}
		})
	}
	// Senza cambi l'aggancio non cambia niente: i numeri ci sono.
	adesso, copia := databasiFinti(t)
	if p, err := ContaPerdite(context.Background(), adesso, copia); err != nil || len(p.Voci) == 0 {
		t.Fatalf("copia ferma: %+v, %v", p, err)
	}
}

// Slice 223, secondo giro: una copia che al primo Lstat non è un file normale (un collegamento a un database vero, una
// cartella) è ErrCopiaCambiata senza aprirla: con il collegamento i conteggi riuscirebbero.
func TestContaPerditeCopiaNonFileNormale(t *testing.T) {
	adesso, copia := databasiFinti(t)
	link := filepath.Join(t.TempDir(), "gestrip.db")
	if err := os.Symlink(copia, link); err != nil {
		t.Fatal(err)
	}
	cartella := t.TempDir()
	for _, c := range []string{link, cartella} {
		if p, err := ContaPerdite(context.Background(), adesso, c); !errors.Is(err, ErrCopiaCambiata) || p.Voci != nil {
			t.Errorf("%s: %+v %v", c, p, err)
		}
	}
	if _, err := os.Lstat(cartella + "-journal"); !errors.Is(err, os.ErrNotExist) {
		t.Error("la cartella è stata aperta come database")
	}
}

// Slice 223, secondo giro: conteggi non riusciti (copia che non è un database) con il contesto non scaduto: il
// confronto Lstat si fa lo stesso; se la copia è cambiata è ErrCopiaCambiata, se no l'errore dei conteggi.
func TestContaPerditeNonRiuscitiConLaCopiaCambiata(t *testing.T) {
	for _, cambiata := range []bool{true, false} {
		t.Run(fmt.Sprint("cambiata ", cambiata), func(t *testing.T) {
			adesso, copia := databasiFinti(t)
			if err := os.WriteFile(copia, []byte("non sono un database, ma un file di prova abbastanza lungo"), 0o600); err != nil {
				t.Fatal(err)
			}
			vecchio := fraILstat
			fraILstat = func(c string) {
				if !cambiata {
					return
				}
				if err := errors.Join(os.WriteFile(c+".nuova", []byte("altro"), 0o600), os.Rename(c+".nuova", c)); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() { fraILstat = vecchio })
			_, err := ContaPerdite(context.Background(), adesso, copia)
			if err == nil || errors.Is(err, ErrCopiaCambiata) != cambiata {
				t.Fatalf("%v", err)
			}
		})
	}
}
