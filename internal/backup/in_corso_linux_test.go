package backup

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// Slice 296 (D-308), voce OPS-28 in parte: il segno del backup in corso, per la sola pagina Backup.

// spento vuole nessun backup in corso, nel segno e nello stato.
func spento(t *testing.T, n *Notturno, quando string) {
	t.Helper()
	s, err := n.Stato(context.Background())
	if t2 := n.InCorso(); !t2.IsZero() || err != nil || !s.InCorso.IsZero() {
		t.Errorf("%s: in corso dalle %v, stato %v %v", quando, t2, s.InCorso, err)
	}
}

// «Esegui adesso»: acceso già alla risposta, prima che il lavoro in sottofondo parta; un secondo tentativo rifiutato non lo
// cambia; spento all'esito. Se il lavoro non parte, spento.
func TestInCorsoEseguiAdesso(t *testing.T) {
	pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
	inizio := pn.o.Adesso()
	var lavoro func()
	pn.n.ConSottofondo(context.Background(), func(f func()) bool { lavoro = f; return true })
	spento(t, pn.n, "prima")
	if err := pn.n.EseguiAdesso(); err != nil {
		t.Fatal(err)
	}
	pn.o.Sposta(time.Minute)
	if err := pn.n.EseguiAdesso(); !errors.Is(err, ErrBackupInCorso) {
		t.Errorf("secondo: %v", err)
	}
	if s, err := pn.n.Stato(context.Background()); err != nil || !s.InCorso.Equal(inizio) {
		t.Errorf("alla risposta: in corso dalle %v, voluto %v (%v)", s.InCorso, inizio, err)
	}
	lavoro()
	spento(t, pn.n, "dopo")
	if v := pn.righeStorico(t); len(v) != 1 {
		t.Errorf("storico %v", v)
	}
	pn.n.ConSottofondo(context.Background(), func(func()) bool { return false })
	if err := pn.n.EseguiAdesso(); !errors.Is(err, ErrFermato) {
		t.Errorf("serve che si ferma: %v", err)
	}
	spento(t, pn.n, "non partito")
}

// Il backup notturno accende il segno mentre gira, e ogni uscita lo spegne: riuscito, non riuscito, panico, stop, storico
// che non si scrive. Quando la riga dello storico si scrive è ancora acceso: la pagina non vede mai «finito» senza esito.
func TestInCorsoGiroEUscite(t *testing.T) {
	for nome, verifica := range map[string]func(context.CancelFunc) error{
		"riuscito": nil,
		"fallito":  func(context.CancelFunc) error { return errors.New("guasto inventato") },
		"panico":   func(context.CancelFunc) error { panic("guasto inventato") },
		"stop":     func(ferma context.CancelFunc) error { ferma(); return context.Canceled },
		"storico":  nil,
	} {
		t.Run(nome, func(t *testing.T) {
			pn := nuovaProvaNotturno(t, alle(2026, 11, 24, 2, 30))
			ctx, ferma := context.WithCancel(context.Background())
			defer ferma()
			inizio, verifiche, righe := pn.o.Adesso(), 0, 0
			guarda := func() {
				if !pn.n.InCorso().Equal(inizio) {
					t.Errorf("durante: in corso dalle %v", pn.n.InCorso())
				}
			}
			vera := inserisciEsecuzione
			t.Cleanup(func() { inserisciEsecuzione = vera })
			inserisciEsecuzione = func(ctx context.Context, d *db.DB, q string, arg ...any) (sql.Result, error) {
				righe++
				guarda()
				if nome == "storico" {
					return nil, errors.New("guasto inventato")
				}
				return vera(ctx, d, q, arg...)
			}
			if verifica != nil {
				pn.n.verifica = func(context.Context, string, string) (Verificato, error) {
					verifiche++
					guarda()
					return Verificato{}, verifica(ferma)
				}
			}
			_, _, _ = pn.n.Giro(ctx)
			if v := map[string][2]int{"riuscito": {0, 1}, "fallito": {1, 1}, "panico": {1, 1}, "stop": {1, 0}, "storico": {0, 1}}[nome]; v != [2]int{verifiche, righe} {
				t.Errorf("verifiche e righe guardate: %d e %d, volute %v", verifiche, righe, v)
			}
			spento(t, pn.n, "dopo")
		})
	}
}

// La pagina a backup in corso toglie solo i problemi che il backup può risolvere, e nessuno con il database rovinato. Il
// banner e gli avvisi (Problemi, Allarme) non guardano il segno.
func TestProblemiDellaPagina(t *testing.T) {
	s := statoBuono()
	s.Chiavetta, s.CeBackup, s.PiuAvanti = ErrNonMontata, false, s.Adesso.Add(48*time.Hour)
	s.Esecuzioni = []Esecuzione{{IniziatoIl: s.Adesso.Add(-time.Hour), Esito: EsitoFallito, Errore: "motivo inventato"}}
	s.CeProva, s.Prova = true, db.ProvaRipristino{FinitoIl: s.Adesso.Add(-time.Hour)}
	s.Rovinati, s.Remoto, s.ErrRemoto = 2, true, errors.New("guasto inventato")
	fermo := codici(s.ProblemiDellaPagina())
	if v := codici(s.Problemi()); !reflect.DeepEqual(v, fermo) {
		t.Errorf("senza backup in corso: %v, voluti %v", fermo, v)
	}
	c := s
	c.InCorso = s.Adesso
	if a, v := strings.Join(codici(c.ProblemiDellaPagina()), " "), strings.Join([]string{ProblemaChiavetta, ProblemaOrologio, ProblemaProvaFallita, ProblemaMediaRovinati, ProblemaRemoto}, " "); a != v {
		t.Errorf("in corso: %s\nvoluti: %s", a, v)
	}
	if !reflect.DeepEqual(c.Problemi(), s.Problemi()) || !reflect.DeepEqual(c.Allarme(), s.Allarme()) {
		t.Error("il banner o gli avvisi cambiano con un backup in corso")
	}
	s.DatabaseRovinato, c.DatabaseRovinato = true, true
	if a, v := codici(c.ProblemiDellaPagina()), codici(s.ProblemiDellaPagina()); !reflect.DeepEqual(a, v) {
		t.Errorf("database rovinato, in corso: %v, voluti %v", a, v)
	}
}

// Nessun testo che la pagina Backup mostra rimanda alla pagina Backup, e nel sorgente non ce n'è uno senza il suo cambio.
func TestRimandiDellaPagina(t *testing.T) {
	quanti := 0
	for _, f := range []string{"stato.go", "remoto.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range strings.Split(string(b), "\n") {
			if t := strings.TrimSpace(r); strings.HasPrefix(t, "//") || !strings.Contains(r, "pagina Backup") || strings.Contains(r, `", "`) {
				continue
			}
			quanti++
			// Una riga che finisce con il rimando: il testo prosegue sotto o si chiude con un punto.
			if v := TestoDellaPagina(r); strings.Contains(v, "pagina Backup") {
				t.Errorf("%s:%d: %s", f, i+1, strings.TrimSpace(v))
			}
		}
	}
	if quanti != 10 {
		t.Errorf("rimandi trovati nel sorgente: %d", quanti)
	}
	const banner = "Il motivo è nella pagina Backup: sistemato il problema, premi «Esegui adesso»."
	if a := TestoDellaPagina(banner); a != "Il motivo è qui sotto, in «Ultimi backup»: sistemato il problema, premi «Esegui adesso»." {
		t.Error(a)
	}
	s := statoBuono()
	s.Esecuzioni = []Esecuzione{{IniziatoIl: s.Adesso, Esito: EsitoFallito, Errore: "motivo inventato"}}
	if p := s.Allarme(); len(p) != 1 || !strings.HasSuffix(p[0].Testo, banner) {
		t.Errorf("il testo del banner è cambiato: %v", p)
	}
}

// Il segno informa e basta: nel programma lo leggono solo la lettura dello stato, ProblemiDellaPagina e la pagina Backup.
func TestInCorsoSoloPerLaPagina(t *testing.T) {
	voluti := map[string]int{
		"internal/backup/notturno.go inCorso.Load": 1,
		"internal/backup/stato.go .InCorso()":      1, // la lettura dello stato
		"internal/backup/stato.go s.InCorso":       1, // ProblemiDellaPagina
		"internal/web/backup.go .InCorso()":        1, // la pagina
		"internal/web/backup.go s.InCorso":         3, // la pagina
	}
	avuti := map[string]int{}
	for _, radice := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(radice, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p)
			for _, r := range strings.Split(string(b), "\n") {
				if strings.HasPrefix(strings.TrimSpace(r), "//") {
					continue
				}
				r, _, _ = strings.Cut(r, " // ")
				for _, c := range []string{".InCorso()", "s.InCorso", "inCorso.Load"} {
					if k := strings.Count(r, c); k > 0 {
						avuti[strings.TrimPrefix(filepath.ToSlash(p), "../../")+" "+c] += k
					}
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(avuti, voluti) {
		t.Errorf("chi legge il backup in corso:\n%v\nvoluti:\n%v", avuti, voluti)
	}
}
