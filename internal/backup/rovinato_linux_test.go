//go:build linux

package backup

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// Il database rovinato prima del backup (slice 288, D-290).

const motivoRovinato = "Il database, cioè l'archivio di clienti e riparazioni, risulta rovinato. Chiama chi ti aiuta con GestRip."

// rovinaSotto guasta una pagina in mezzo al database aperto, in una tabella che non serve a nessuno.
func rovinaSotto(t *testing.T, d *db.DB) {
	t.Helper()
	for _, q := range []string{`CREATE TABLE riempi (a TEXT)`,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 6000) INSERT INTO riempi SELECT hex(randomblob(200)) FROM n`,
		`PRAGMA wal_checkpoint(TRUNCATE)`} {
		if _, err := d.Scrittura.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.OpenFile(d.Percorso(), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := f.Stat()
	if err == nil {
		_, err = f.WriteAt([]byte(strings.Repeat("\xff", 4096)), fi.Size()/4096/2*4096)
	}
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	if err := db.Integro(t.Context(), d.Percorso()); !errors.Is(err, db.ErrRovinato) {
		t.Fatalf("la prova non lo rovina: %v", err)
	}
}

// contenuti sono i file della cartella con i loro byte.
func contenuti(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, n := range voceDi(t, dir) {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		m[n] = string(b)
	}
	return m
}

func uguale(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Rovinato: fallito con le parole per il titolare, nessun archivio nuovo, quelli vecchi intatti, nessuna copia remota, l'errore intero
// solo nel registro. Non si fa nemmeno la copia: Cifra non parte.
func TestBackupDatabaseRovinato(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 23, 2, 30))
	ctx := context.Background()
	if _, _, err := pn.n.Giro(ctx); err != nil {
		t.Fatal(err)
	}
	prima := contenuti(t, pn.s.chiavetta)
	rovinaSotto(t, pn.p.s.DB)
	registro := registroProva(pn.n)
	pn.n.verifica = func(context.Context, string, string) (Verificato, error) {
		t.Error("è arrivato alla verifica")
		return Verificato{}, errors.New("no")
	}
	pn.o.Imposta(alle(2026, 11, 24, 2, 30))
	e, fatto, err := pn.n.Giro(ctx)
	if !fatto || !errors.Is(err, db.ErrRovinato) || e.Esito != EsitoFallito || e.Errore != motivoRovinato || e.Archivio != "" {
		t.Errorf("giro: %+v %v %v", e, fatto, err)
	}
	if err != nil && err.Error() != motivoRovinato {
		t.Errorf("il testo per la console e il giornale: %q", err)
	}
	if dopo := contenuti(t, pn.s.chiavetta); !uguale(prima, dopo) {
		t.Errorf("la chiavetta è cambiata: %v", voceDi(t, pn.s.chiavetta))
	}
	if s := registro.String(); !strings.Contains(s, "Tree") {
		t.Errorf("registro senza l'errore di SQLite:\n%s", s)
	}
	s, err := pn.n.Stato(ctx)
	if err != nil || s.Esecuzioni[0].Errore != motivoRovinato {
		t.Fatalf("pagina: %+v %v", s.Esecuzioni, err)
	}
	// Quello che va in banner, email e Telegram: niente errore di SQLite né percorsi.
	for _, p := range s.Problemi() {
		for _, no := range []string{"Tree", "malformed", pn.p.dir} {
			if strings.Contains(p.Testo, no) {
				t.Errorf("avviso con %q: %s", no, p.Testo)
			}
		}
	}
}

// Con la copia remota configurata: il server non si chiama nemmeno. Il danno qui lo dice solo il controllo, così senza di lui backup e
// copia riuscirebbero.
func TestBackupDatabaseRovinatoNienteCopiaRemota(t *testing.T) {
	sc := nuovaScenaRemota(t, alle(2026, 11, 23, 2, 30))
	collegamenti := 0
	sc.prepara = func(r *Remoto) {
		componi := r.Componi
		r.Componi = func(ctx context.Context, i string) (net.Conn, error) { collegamenti++; return componi(ctx, i) }
	}
	if _, _, err := sc.pn.n.Giro(t.Context()); err != nil || collegamenti == 0 {
		t.Fatalf("prima notte: %v, collegamenti %d", err, collegamenti)
	}
	vero := integro
	t.Cleanup(func() { integro = vero })
	integro = func(context.Context, string) error { return db.ErrRovinato }
	prima := contenuti(t, sc.pn.s.chiavetta)
	collegamenti = 0
	sc.pn.o.Imposta(alle(2026, 11, 24, 2, 30))
	if _, _, err := sc.pn.n.Giro(t.Context()); !errors.Is(err, db.ErrRovinato) || collegamenti != 0 || !uguale(prima, contenuti(t, sc.pn.s.chiavetta)) {
		t.Errorf("%v, collegamenti %d, chiavetta %v", err, collegamenti, voceDi(t, sc.pn.s.chiavetta))
	}
}

// Il database rovinato resta nella pagina finché un controllo non dice che è intero: anche se la riga non si scrive, anche per «Esegui
// adesso», e anche se il tentativo dopo si ferma prima del controllo. Mai due volte, e nell'ordine vero.
func TestBackupDatabaseRovinatoRestaDetto(t *testing.T) {
	for _, avvio := range []string{AvvioAutomatico, AvvioAMano} {
		t.Run(avvio, func(t *testing.T) {
			pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
			vera, vero, montaggi := inserisciEsecuzione, integro, pn.s.sis.info
			t.Cleanup(func() { inserisciEsecuzione, integro = vera, vero })
			nonScrive := func(context.Context, *db.DB, string, ...any) (sql.Result, error) {
				return nil, errors.New("database disk image is malformed")
			}
			rotto := func(context.Context, string) error { return db.ErrRovinato }
			ctx := context.Background()
			giro := func(cosa string, rovinato bool, voluti ...string) {
				t.Helper()
				if avvio == AvvioAutomatico {
					_, _, _ = pn.n.Giro(ctx)
				} else {
					pn.n.ConSottofondo(ctx, func(f func()) bool { f(); return true })
					if err := pn.n.EseguiAdesso(); err != nil {
						t.Fatal(err)
					}
				}
				s, err := pn.n.Stato(ctx)
				var v []string
				for _, e := range s.Esecuzioni {
					switch {
					case e.Avvio != avvio:
						t.Errorf("%s: avvio %s", cosa, e.Avvio)
					case e.Errore == motivoRovinato:
						v = append(v, "rovinato")
					case e.Esito == EsitoFallito:
						v = append(v, "chiavetta")
					default:
						v = append(v, e.Esito)
					}
				}
				if err != nil || !slices.Equal(v, voluti) || pn.n.DatabaseRovinato() != rovinato {
					t.Errorf("%s: %v (rovinato %v) %v", cosa, v, pn.n.DatabaseRovinato(), err)
				}
				pn.o.Sposta(AttesaFraTentativi)
			}
			inserisciEsecuzione, integro = nonScrive, rotto
			giro("riga non scritta", true, "rovinato")
			inserisciEsecuzione, pn.s.sis.info = vera, rigaRadice()
			giro("chiavetta tolta", true, "chiavetta", "rovinato")
			pn.s.sis.info = montaggi
			giro("riga scritta", true, "rovinato", "chiavetta")
			pn.o.Imposta(alle(2026, 11, 25, 2, 30))
			integro = func(context.Context, string) error { return context.DeadlineExceeded }
			pn.n.verifica = func(context.Context, string, string) (Verificato, error) {
				return Verificato{}, errors.New("verifica finta")
			}
			giro("non si sa", true, "chiavetta", "rovinato", "chiavetta") // «chiavetta» qui è la verifica fallita
			integro = vero
			giro("controllo riuscito", false, "chiavetta", "chiavetta", "rovinato", "chiavetta")
		})
	}
}

// Un backup buono dopo un controllo che non ha saputo rispondere non toglie l'allarme: la copia può aver rifatto un indice rovinato.
func TestBackupBuonoNonToglieLAllarme(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
	vero := integro
	t.Cleanup(func() { integro = vero })
	for i, c := range []struct {
		integro  func(context.Context, string) error
		esito    string
		rovinato bool
	}{
		{func(context.Context, string) error { return db.ErrRovinato }, EsitoFallito, true},
		{func(context.Context, string) error { return context.DeadlineExceeded }, EsitoOK, true},
		{vero, EsitoOK, false},
	} {
		pn.o.Imposta(alle(2026, 11, 24+i, 2, 30))
		integro = c.integro
		if e, _, _ := pn.n.Giro(t.Context()); e.Esito != c.esito || pn.n.DatabaseRovinato() != c.rovinato {
			t.Errorf("giro %d: %+v, rovinato %v", i, e, pn.n.DatabaseRovinato())
		}
		// Detto fra i problemi, una volta sola: se no la pagina direbbe «Tutto a posto».
		s, err := pn.n.Stato(t.Context())
		var codici []string
		for _, p := range s.Problemi() {
			if p.Codice == ProblemaBackupFallito || p.Codice == ProblemaDatabaseRovinato {
				codici = append(codici, p.Codice)
			}
		}
		if voluti := [][]string{{ProblemaDatabaseRovinato}, {ProblemaDatabaseRovinato}, nil}[i]; err != nil || !slices.Equal(codici, voluti) {
			t.Errorf("giro %d: problemi %v, voluti %v (%v)", i, codici, voluti, err)
		}
	}
}

// Rovinata è proprio la tabella dello storico: né scrivere né leggere, ma «Esegui adesso» lo scopre e resta detto (la pagina lo mostra
// anche con lo stato illeggibile: internal/web, TestPaginaBackupStoricoIlleggibile).
func TestStoricoIlleggibileDatabaseRovinato(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
	d := pn.p.s.DB
	var radice int64
	if err := errors.Join(d.Lettura.QueryRow(`SELECT rootpage FROM sqlite_master WHERE name = 'esecuzioni_backup'`).Scan(&radice), d.Chiudi()); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(d.Percorso(), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt([]byte(strings.Repeat("\xff", 4096)), (radice-1)*4096)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	if d, err = db.Apri(d.Percorso()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	n := NuovoNotturno(d, pn.p.s.Archivio, pn.s.chiavetta, pn.o)
	n.ConSottofondo(t.Context(), func(f func()) bool { f(); return true })
	if n.DatabaseRovinato() {
		t.Error("detto prima di saperlo")
	}
	if err := n.EseguiAdesso(); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Stato(t.Context()); err == nil || !n.DatabaseRovinato() {
		t.Errorf("stato %v, rovinato %v", err, n.DatabaseRovinato())
	}
}

// Il file di zero byte: rovinato solo se il negozio ha già lavorato.
func TestControllaVuoto(t *testing.T) {
	const lavorato = "è vuoto (0 byte), ma il negozio ha già lavorato"
	for _, c := range []struct {
		nome     string
		prepara  func(t *testing.T, p string) error
		rovinato bool
		motivo   string
	}{
		{"manca", func(_ *testing.T, p string) error { return os.Remove(p) }, false, ""},
		{"prima installazione interrotta", func(*testing.T, string) error { return nil }, false, ""},
		{"cartella dei media senza foto", func(_ *testing.T, p string) error {
			return errors.Join(os.Mkdir(media.CartellaDi(p), 0o700), os.WriteFile(filepath.Join(media.CartellaDi(p), ".upload-x"), []byte("x"), 0o600))
		}, false, ""},
		{"lucchetto dei backup", func(_ *testing.T, p string) error {
			return os.WriteFile(filepath.Join(filepath.Dir(p), LucchettoBackup), nil, 0o600)
		}, true, lavorato},
		{"una foto", func(_ *testing.T, p string) error {
			_, err := media.Nuovo(media.CartellaDi(p)).Salva([]byte("foto inventata"))
			return err
		}, true, lavorato},
		{"non un file normale, lo dice db.Integro", func(_ *testing.T, p string) error {
			return errors.Join(os.Remove(p), syscall.Mkfifo(p, 0o600), os.WriteFile(filepath.Join(filepath.Dir(p), LucchettoBackup), nil, 0o600))
		}, false, ""},
		{"non vuoto", func(_ *testing.T, p string) error {
			return errors.Join(os.WriteFile(p, []byte("x"), 0o600), os.WriteFile(filepath.Join(filepath.Dir(p), LucchettoBackup), nil, 0o600))
		}, false, ""},
		{"lucchetto e -wal pieno", func(_ *testing.T, p string) error {
			return errors.Join(os.WriteFile(p+"-wal", []byte("x"), 0o600), os.WriteFile(filepath.Join(filepath.Dir(p), LucchettoBackup), nil, 0o600))
		}, true, lavorato},
		{"foto su un disco non montato", func(t *testing.T, p string) error {
			return os.Symlink(filepath.Join(t.TempDir(), "manca"), media.CartellaDi(p))
		}, true, "non so se il negozio ha già lavorato"},
		{"media che non si leggono", func(_ *testing.T, p string) error { return os.WriteFile(media.CartellaDi(p), nil, 0o600) }, true, "non so se il negozio ha già lavorato"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "gestrip.db")
			if err := errors.Join(os.WriteFile(p, nil, 0o600), c.prepara(t, p)); err != nil {
				t.Fatal(err)
			}
			err := ControllaVuoto(p)
			if errors.Is(err, db.ErrRovinato) != c.rovinato || (err != nil) != c.rovinato || (c.rovinato && !strings.Contains(err.Error(), c.motivo)) {
				t.Errorf("%v", err)
			}
			if err != nil && strings.Contains(err.Error(), string(filepath.Separator)+"media") { // un percorso può avere dentro il nome di un cliente
				t.Errorf("percorso nel motivo: %v", err)
			}
		})
	}
}

// Il file diventa di zero byte con serve acceso: il giro ha il lucchetto dei backup, quindi è rovinato.
func TestBackupDatabaseDiZeroByte(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
	if _, err := pn.p.s.DB.Scrittura.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(pn.p.s.DB.Percorso(), 0); err != nil {
		t.Fatal(err)
	}
	l, err := PrendiLucchetto(pn.p.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	_, err = Giro{Lucchetto: l, DB: pn.p.s.DB, Archivio: pn.p.s.Archivio, Chiavetta: pn.s.chiavetta, Log: pn.n.log}.Esegui(t.Context())
	if err == nil || err.Error() != motivoRovinato || len(voceDi(t, pn.s.chiavetta)) != 0 {
		t.Errorf("%v %v", err, voceDi(t, pn.s.chiavetta))
	}
}

// Tempo scaduto o «non si sa»: una riga e il backup si fa. Uno stop è uno stop: niente riga dello storico.
func TestBackupControlloNonRiuscito(t *testing.T) {
	vero := integro
	t.Cleanup(func() { integro = vero })
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
	registro := registroProva(pn.n)
	integro = func(ctx context.Context, _ string) error {
		if fine, ok := ctx.Deadline(); !ok || time.Until(fine) > time.Minute {
			t.Error("senza tempo massimo")
		}
		return context.DeadlineExceeded
	}
	if e, _, err := pn.n.Giro(t.Context()); err != nil || e.Esito != EsitoOK || !strings.Contains(registro.String(), "non so se è intero") {
		t.Errorf("%+v %v\n%s", e, err, registro)
	}
	ctx, ferma := context.WithCancel(t.Context())
	defer ferma()
	integro = func(context.Context, string) error { ferma(); return errors.New("interrupted (9)") }
	pn.o.Imposta(alle(2026, 11, 25, 2, 30))
	if _, fatto, err := pn.n.Giro(ctx); fatto || !errors.Is(err, context.Canceled) || len(pn.righeStorico(t)) != 1 {
		t.Errorf("stop: %v %v %v", fatto, err, pn.righeStorico(t))
	}
}

// Con il database rovinato «Esegui adesso» non può riuscire: del backup vecchio, o che non c'è, resta il fatto e non il consiglio.
// Il codice è lo stesso, quindi il testo che cambia non fa ripartire l'avviso.
func TestBackupVecchioConDatabaseRovinato(t *testing.T) {
	conRovinato := func(s *Stato) { s.DatabaseRovinato = true }
	senzaBackup := func(s *Stato) { s.CeBackup = false }
	vecchio := func(cambia ...func(*Stato)) string {
		s := statoBuono()
		for _, c := range cambia {
			c(&s)
		}
		for _, p := range s.Problemi() {
			if p.Codice == ProblemaBackupVecchio {
				return p.Testo
			}
		}
		return ""
	}
	s := statoBuono()
	conVecchio(&s)
	fatto := "L'ultimo backup buono è del " + clock.Timbro(s.UltimoBackup.CatturatoIl)
	const consiglio = "premi «Esegui adesso» nella pagina Backup."
	fermato := func(s *Stato) { s.Esecuzioni[0].Esito, s.Esecuzioni[0].Errore = EsitoFallito, TestoRovinato }
	for _, c := range []struct{ nome, avuto, voluto string }{
		{"vecchio, rovinato", vecchio(conVecchio, conRovinato), fatto + "."},
		{"vecchio, ultimo giro fermato", vecchio(conVecchio, fermato), fatto + "."},
		{"nessuno, rovinato", vecchio(senzaBackup, conRovinato), "Sulla chiavetta non c'è ancora nessun backup buono."},
		{"fresco, rovinato", vecchio(conRovinato), ""},
	} {
		if c.avuto != c.voluto {
			t.Errorf("%s: %q", c.nome, c.avuto)
		}
	}
	for _, x := range []string{vecchio(conVecchio), vecchio(senzaBackup)} {
		if !strings.HasSuffix(x, consiglio) {
			t.Errorf("senza database rovinato: %q", x)
		}
	}

	pa := nuoviAvvisiProva(t)
	g := func(adesso time.Time, cambia ...func(*Stato)) string {
		pa.con(adesso, cambia...)
		return pa.giro(t, pa.a)
	}
	m := g(alleRoma(2026, 11, 25, 10, 0, 0), conVecchio, conRovinato)
	if !strings.HasPrefix(m, "⚠ Backup del negozio: c'è un problema nuovo.\n\nNuovo:\n• "+TestoRovinato+"\n• L'ultimo backup buono è del ") ||
		strings.Contains(m, "Esegui adesso") || strings.Contains(m, "26 ore") {
		t.Errorf("avviso: %q", m)
	}
	righe := pa.righe(t) // email e Telegram
	if len(righe) != 2 {
		t.Errorf("righe %+v", righe)
	}
	for _, r := range righe {
		if r.testo != m {
			t.Errorf("%s: %q", r.canale, r.testo)
		}
	}
	// Solo il testo del backup vecchio cambia: niente, poi il solo «risolto» del database.
	if m := g(alleRoma(2026, 11, 25, 11, 0, 0), conVecchio); m != "" {
		t.Errorf("testo cambiato: %q", m)
	}
	if m := g(alleRoma(2026, 11, 25, 11, 30, 0), conVecchio); !strings.Contains(m, "Risolto:\n• database rovinato") || strings.Contains(m, "Nuovo:") || !strings.Contains(m, consiglio) {
		t.Errorf("risolto: %q", m)
	}
	// E all'inverso: il database si rovina con il backup vecchio già detto.
	if m := g(alleRoma(2026, 11, 25, 12, 0, 0), conVecchio, conRovinato); strings.Count(m, "Nuovo:\n• "+TestoRovinato) != 1 || !strings.Contains(m, "Ancora da sistemare:\n• (dal 25/11/2026 10:00) L'ultimo backup buono") {
		t.Errorf("rovinato dopo: %q", m)
	}
}

// Con il database rovinato già detto, un backup fallito per un altro motivo si dice lo stesso.
func TestBackupFallitoPerAltroConDatabaseRovinato(t *testing.T) {
	s := statoBuono()
	s.DatabaseRovinato = true
	s.Esecuzioni[0].Esito, s.Esecuzioni[0].Errore = EsitoFallito, "un altro motivo"
	if c := codici(s.Problemi()); !slices.Equal(c, []string{ProblemaDatabaseRovinato, ProblemaBackupFallito}) {
		t.Errorf("%v", c)
	}
}

// Fra i risolti il database sta dove sta nel banner: dopo la chiavetta, prima del backup fallito.
func TestOrdineDelDatabaseRovinato(t *testing.T) {
	if c, d, f := ordineCodice(ProblemaChiavetta), ordineCodice(ProblemaDatabaseRovinato), ordineCodice(ProblemaBackupFallito); c >= d || d >= f {
		t.Errorf("%s %s %s", c, d, f)
	}
}

// L'esecuzione tenuta in memoria va al suo posto nel tempo, anche in mezzo, e una volta sola.
func TestConRovinatoAlSuoPosto(t *testing.T) {
	e := func(id int64, ora int) Esecuzione { return Esecuzione{ID: id, IniziatoIl: alle(2026, 11, 24, ora, 0)} }
	r := e(0, 5)
	n := &Notturno{rovinato: &r}
	for _, c := range []struct{ prima, dopo []Esecuzione }{
		{nil, []Esecuzione{r}},
		{[]Esecuzione{e(1, 4)}, []Esecuzione{r, e(1, 4)}},
		{[]Esecuzione{e(3, 8), e(2, 6), e(1, 4)}, []Esecuzione{e(3, 8), e(2, 6), r, e(1, 4)}},
		{[]Esecuzione{e(3, 8), e(2, 6)}, []Esecuzione{e(3, 8), e(2, 6), r}},
	} {
		if v := n.conRovinato(slices.Clone(c.prima)); !slices.EqualFunc(v, c.dopo, func(a, b Esecuzione) bool { return a.ID == b.ID && a.IniziatoIl.Equal(b.IniziatoIl) }) {
			t.Errorf("%v, voluto %v", v, c.dopo)
		}
	}
	r.ID = 2
	if v := n.conRovinato([]Esecuzione{e(3, 8), e(2, 6)}); len(v) != 2 {
		t.Errorf("due volte: %v", v)
	}
}

// Il controllo riuscito toglie l'allarme anche se poi la copia fallisce.
func TestControlloRiuscitoECopiaFallita(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
	vero, rinomina, collega := integro, renameat2, linkat
	t.Cleanup(func() { integro, renameat2, linkat = vero, rinomina, collega })
	integro = func(context.Context, string) error { return db.ErrRovinato }
	if _, _, _ = pn.n.Giro(t.Context()); !pn.n.DatabaseRovinato() {
		t.Fatal("allarme che manca")
	}
	integro = vero
	renameat2 = func(int, string, int, string, uint) error { return syscall.EINVAL }
	linkat = func(int, string, int, string, int) error { return syscall.EOPNOTSUPP }
	pn.o.Imposta(alle(2026, 11, 25, 2, 30))
	if e, _, err := pn.n.Giro(t.Context()); !errors.Is(err, ErrRinominaNonSupportata) || e.Esito != EsitoFallito || pn.n.DatabaseRovinato() {
		t.Errorf("%+v %v, rovinato %v", e, err, pn.n.DatabaseRovinato())
	}
}

// L'allarme si legge dalle pagine mentre un backup lo scrive: ogni accesso aspetta il lucchetto.
func TestAllarmeConIlLucchetto(t *testing.T) {
	n := &Notturno{}
	for nome, f := range map[string]func(){
		"ricordaRovinato":  func() { n.ricordaRovinato(&Esecuzione{}, EsitoGiro{}) },
		"DatabaseRovinato": func() { n.DatabaseRovinato() },
		"conRovinato":      func() { n.conRovinato(nil) },
	} {
		n.muNonScritte.Lock()
		fatto := make(chan struct{})
		go func() { f(); close(fatto) }()
		select {
		case <-fatto:
			t.Errorf("%s non aspetta il lucchetto", nome)
		case <-time.After(50 * time.Millisecond):
		}
		n.muNonScritte.Unlock()
		<-fatto
	}
}
