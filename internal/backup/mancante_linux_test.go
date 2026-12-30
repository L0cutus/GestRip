//go:build linux

package backup

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Il database che manca (slice 290, D-293, voce 93).

func TestControllaMancante(t *testing.T) {
	const db = "gestrip.db"
	for nome, c := range map[string]struct {
		prepara func(dir string) error
		manca   bool
	}{
		"cartella vuota":       {func(string) error { return nil }, false},
		"cartella che non c'è": {os.Remove, false},
		"solo secrets e giornale": {func(d string) error {
			return errors.Join(os.Mkdir(filepath.Join(d, CartellaSegreti), 0o700), os.WriteFile(filepath.Join(d, "giornale.lock"), nil, 0o600))
		}, false},
		"-wal vuoto":            {func(d string) error { return os.WriteFile(filepath.Join(d, db+"-wal"), nil, 0o600) }, false},
		"-wal pieno":            {func(d string) error { return os.WriteFile(filepath.Join(d, db+"-wal"), []byte("x"), 0o600) }, true},
		"lucchetto dei backup":  {func(d string) error { return os.WriteFile(filepath.Join(d, LucchettoBackup), nil, 0o600) }, true},
		"media vuota":           {func(d string) error { return os.Mkdir(filepath.Join(d, "media"), 0o700) }, true},
		"media, disco smontato": {func(d string) error { return os.Symlink("/non/c'è", filepath.Join(d, "media")) }, true},
	} {
		dir := filepath.Join(t.TempDir(), "dati")
		if err := errors.Join(os.Mkdir(dir, 0o700), c.prepara(dir)); err != nil {
			t.Fatal(err)
		}
		if err := ControllaMancante(filepath.Join(dir, db)); errors.Is(err, ErrMancante) != c.manca || (err != nil) != c.manca {
			t.Errorf("%s: %v", nome, err)
		}
	}
}

// Un segno che non si riesce a guardare ferma: qui il nome del -wal è troppo lungo per il disco, quello del database no.
func TestControllaMancanteNonSiSa(t *testing.T) {
	if err := ControllaMancante(filepath.Join(t.TempDir(), strings.Repeat("a", 253))); !errors.Is(err, ErrMancante) || !errors.Is(err, syscall.ENAMETOOLONG) {
		t.Errorf("%v", err)
	}
}

// Il segno nasce una volta e non si tocca se c'è. È proprio il lucchetto dei backup, e tenuto da un backup non ferma serve.
func TestSegnaLavorato(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "gestrip.db")
	segna := func() {
		t.Helper()
		if avviso, err := SegnaLavorato(p); avviso != nil || err != nil {
			t.Fatal(avviso, err)
		}
	}
	segna()
	segna()
	l, err := PrendiLucchetto(dir)
	if err != nil {
		t.Fatal(err)
	}
	segna()
	if err := l.Rilascia(); err != nil {
		t.Error(err)
	}
	// Chi chiama ha visto mancare il database: se intanto è ricomparso il segno vale lo stesso.
	for _, ricomparso := range []bool{false, true} {
		if ricomparso {
			if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := ControllaMancante(p); !errors.Is(err, ErrMancante) {
			t.Errorf("ricomparso %v: %v", ricomparso, err)
		}
	}
	if avviso, err := SegnaLavorato(filepath.Join(dir, "manca", "gestrip.db")); avviso != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v %v", avviso, err)
	}
}

// La cartella non si sincronizza: il segno appena creato si toglie e l'avvio dopo rifà tutto; quello che c'era già resta, con un avviso.
func TestSegnaLavoratoDiscoGuasto(t *testing.T) {
	sincronizza, togli := sincronizzaIlSegno, togliIlSegno
	t.Cleanup(func() { sincronizzaIlSegno, togliIlSegno = sincronizza, togli })
	guasto, guastoTogli := errors.New("fsync finto"), errors.New("rimozione finta")
	p := filepath.Join(t.TempDir(), "gestrip.db")
	segno := filepath.Join(filepath.Dir(p), LucchettoBackup)
	volte := 0
	rotto := func(string) error { volte++; return guasto }
	buono := func(d string) error { volte++; return sincronizza(d) }

	sincronizzaIlSegno = rotto
	if avviso, err := SegnaLavorato(p); avviso != nil || !errors.Is(err, guasto) {
		t.Errorf("alla creazione: %v %v", avviso, err)
	}
	if _, err := os.Lstat(segno); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("il segno è rimasto: %v", err)
	}
	sincronizzaIlSegno, volte = buono, 0
	if avviso, err := SegnaLavorato(p); avviso != nil || err != nil || volte != 1 {
		t.Errorf("l'avvio dopo: %v %v, sincronizzata %d volte", avviso, err, volte)
	}

	// C'è già, e dentro c'è qualcosa di un altro: resta com'è.
	if err := os.WriteFile(segno, []byte("di un altro"), 0o600); err != nil {
		t.Fatal(err)
	}
	togliIlSegno = func(string) error { t.Error("ha provato a togliere un segno non suo"); return nil }
	for _, c := range []struct {
		sincronizza func(string) error
		avviso      error
	}{{rotto, guasto}, {buono, nil}} {
		sincronizzaIlSegno, volte = c.sincronizza, 0
		if avviso, err := SegnaLavorato(p); !errors.Is(avviso, c.avviso) || err != nil || volte != 1 {
			t.Errorf("già lì: %v %v, sincronizzata %d volte", avviso, err, volte)
		}
	}
	if b, err := os.ReadFile(segno); err != nil || string(b) != "di un altro" {
		t.Errorf("segno toccato: %q %v", b, err)
	}

	// Nemmeno la rimozione riesce: l'errore dice tutte e due.
	if err := os.Remove(segno); err != nil {
		t.Fatal(err)
	}
	sincronizzaIlSegno, togliIlSegno = rotto, func(string) error { return guastoTogli }
	if avviso, err := SegnaLavorato(p); avviso != nil || !errors.Is(err, guasto) || !errors.Is(err, guastoTogli) {
		t.Errorf("rimozione: %v %v", avviso, err)
	}
}

// Il database tolto mentre serve lavora: il backup fallisce, quelli vecchi restano, e il file non rinasce nemmeno dopo una scrittura
// interrotta, quando il driver butta la connessione e ne apre un'altra. Nato vuoto, al riavvio sembrerebbe un negozio nuovo.
func TestDatabaseSparitoSottoIlBackup(t *testing.T) {
	for _, interrotta := range []bool{false, true} {
		pn := nuovaProvaNotturno(t, alle(2026, 11, 23, 2, 30))
		d := pn.p.s.DB
		for g := 1; g <= 23; g++ { // la rotazione è a regime: ogni notte buona toglie un archivio
			pn.o.Imposta(alle(2026, 11, g, 2, 30))
			if _, fatto, err := pn.n.Giro(t.Context()); err != nil || !fatto {
				t.Fatal(g, fatto, err)
			}
		}
		prima := contenuti(t, pn.s.chiavetta)
		if len(prima) < 8 {
			t.Fatalf("archivi: %v", voceDi(t, pn.s.chiavetta))
		}
		for _, s := range []string{"", "-wal", "-shm"} {
			if err := os.Remove(d.Percorso() + s); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
		}
		if interrotta {
			ctx, ferma := context.WithTimeout(t.Context(), 50*time.Millisecond)
			_, err := d.Scrittura.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n)
				INSERT INTO impostazioni (chiave, valore, aggiornata_il) SELECT i, i, i FROM n`)
			ferma()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("la scrittura non si è interrotta: %v", err)
			}
			if _, err := d.Scrittura.Exec(`UPDATE impostazioni SET valore = valore`); err == nil || !strings.Contains(err.Error(), "unable to open") {
				t.Errorf("la connessione non si è riaperta, la prova non prova niente: %v", err)
			}
		}
		pn.o.Imposta(alle(2026, 11, 24, 2, 30))
		if _, _, err := pn.n.Giro(t.Context()); err == nil {
			t.Error("il backup è riuscito senza il database")
		}
		if dopo := contenuti(t, pn.s.chiavetta); !uguale(prima, dopo) {
			t.Errorf("la chiavetta è cambiata: %v", voceDi(t, pn.s.chiavetta))
		}
		if _, err := os.Lstat(d.Percorso()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("interrotta %v: il database è rinato: %v", interrotta, err)
		}
	}
}
