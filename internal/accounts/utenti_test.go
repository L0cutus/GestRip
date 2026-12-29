package accounts

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

var ctx = context.Background()

func orologio() *clock.Finto {
	return clock.NuovoFinto(time.Date(2026, 10, 30, 9, 15, 7, 0, time.UTC))
}

const istante = "2026-10-30T09:15:07.000000Z"

// utentiProva: un database migrato con quattro account inventati.
func utentiProva(t *testing.T) (*Utenti, *db.DB) {
	t.Helper()
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	if _, err := d.Migra(ctx, orologio()); err != nil {
		t.Fatal(err)
	}
	h := vettoriStandalone[0].hash // password-sintetica-di-prova
	for _, u := range []struct {
		email, ruolo string
		hash         any
		attivo       int
	}{
		{"titolare@esempio.it", "titolare", h, 1},
		{"invitato@esempio.it", "dipendente", nil, 1},
		{"uscito@esempio.it", "dipendente", h, 0},
		{"rotto@esempio.it", "dipendente", "pbkdf2_sha256$600000$rotto", 1},
	} {
		if _, err := d.Scrittura.Exec(`INSERT INTO utenti (email, ruolo, hash_password, attivo, creato_il, aggiornato_il) VALUES (?, ?, ?, ?, ?, ?)`,
			u.email, u.ruolo, u.hash, u.attivo, istante, istante); err != nil {
			t.Fatal(err)
		}
	}
	return NuoviUtenti(d, orologio()), d
}

// inventario: ACC-01
// Entra solo un account attivo con la password giusta; l'email si normalizza (spazi tolti,
// minuscole), come Accounts.authenticate/2 dello standalone.
func TestAutentica(t *testing.T) {
	u, _ := utentiProva(t)
	pw := vettoriStandalone[0].password
	for email, atteso := range map[string]bool{
		"titolare@esempio.it":      true,
		"  TITOLARE@Esempio.IT \t": true,
		"invitato@esempio.it":      false, // in attesa: senza password
		"uscito@esempio.it":        false, // disattivato
		"rotto@esempio.it":         false, // hash malformato
		"nessuno@esempio.it":       false,
		"":                         false,
	} {
		ut, ok, err := u.Autentica(ctx, email, pw)
		if err != nil || ok != atteso {
			t.Errorf("Autentica(%q) = %v, %v; atteso %v", email, ok, err, atteso)
		}
		if ok && (ut.ID != 1 || ut.Ruolo != "titolare" || ut.Versione != 0) {
			t.Errorf("utente = %+v", ut)
		}
	}
	if _, ok, _ := u.Autentica(ctx, "titolare@esempio.it", pw+"x"); ok {
		t.Error("password sbagliata accettata")
	}
}

// inventario: ACC-01
// Email inesistente, account in attesa, hash malformato e password sbagliata costano lo stesso
// calcolo (hash fittizio dello standalone): i tempi non dicono quali email esistono.
func TestAutenticaACostoPieno(t *testing.T) {
	u, _ := utentiProva(t)
	misura := func(email string) time.Duration {
		inizio := time.Now()
		if _, ok, err := u.Autentica(ctx, email, "password-sbagliata"); ok || err != nil {
			t.Fatalf("%s: %v %v", email, ok, err)
		}
		return time.Since(inizio)
	}
	rif := misura("titolare@esempio.it")
	for _, e := range []string{"nessuno@esempio.it", "invitato@esempio.it", "rotto@esempio.it", "uscito@esempio.it"} {
		if d := misura(e); d < rif/2 {
			t.Errorf("%s: %v contro %v di una password sbagliata: il tempo rivela l'account", e, d, rif)
		}
	}
}

// apriSessione apre sul server la sessione codice dell'account id, per un'ora dall'ora dell'orologio dei test.
func apriSessione(t *testing.T, u *Utenti, id int64, codice string) {
	t.Helper()
	if err := u.ApriSessione(ctx, id, codice, u.o.Adesso().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// inventario: ACC-04
// La sessione vale solo per un account ancora attivo con la stessa versione di sessione e con la
// sua riga sul server, non scaduta (D-192).
func TestDiSessione(t *testing.T) {
	u, d := utentiProva(t)
	apriSessione(t, u, 1, "s1")
	apriSessione(t, u, 3, "s3")
	if ut, ok, err := u.DiSessione(ctx, 1, 0, "s1"); !ok || err != nil || ut.Ruolo != "titolare" {
		t.Errorf("sessione valida rifiutata: %v %v", ok, err)
	}
	for nome, c := range map[string]struct {
		id, versione int64
		codice       string
	}{"versione vecchia": {1, 1, "s1"}, "disattivato": {3, 0, "s3"}, "inesistente": {99, 0, "s1"}, "id zero": {0, 0, "s1"},
		"codice di un altro account": {1, 0, "s3"}, "codice mai aperto": {1, 0, "s2"}, "senza codice": {1, 0, ""}} {
		if _, ok, err := u.DiSessione(ctx, c.id, c.versione, c.codice); ok || err != nil {
			t.Errorf("%s: accettata (%v)", nome, err)
		}
	}
	// «Esci» (D-192): la riga se ne va e lo stesso cookie non vale più; chiuderla di nuovo non è un errore.
	apriSessione(t, u, 1, "s-esci")
	for range 2 {
		if err := u.ChiudiSessione(ctx, "s-esci"); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok, _ := u.DiSessione(ctx, 1, 0, "s-esci"); ok {
		t.Error("dopo «Esci» il cookie vale ancora")
	}
	if _, ok, _ := u.DiSessione(ctx, 1, 0, "s1"); !ok {
		t.Error("«Esci» ha chiuso anche un'altra sessione")
	}
	if _, err := d.Scrittura.Exec(`UPDATE utenti SET versione_sessione = 1 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := u.DiSessione(ctx, 1, 0, "s1"); ok {
		t.Error("dopo «chiudi tutte» la sessione vecchia vale ancora")
	}
	apriSessione(t, u, 1, "s1-nuova")
	if _, err := d.Scrittura.Exec(`UPDATE utenti SET attivo = 0, disattivato_il = ? WHERE id = 1`, istante); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := u.DiSessione(ctx, 1, 1, "s1-nuova"); ok {
		t.Error("account disattivato: la sessione vale ancora (ACC-10, ACC-04)")
	}
}

// inventario: ACC-04
// La riga vale fino alla sua scadenza (esclusa); un accesso nuovo toglie le righe scadute di tutti gli account e
// nel database c'è solo l'impronta del codice, mai il codice.
func TestSessioniScadute(t *testing.T) {
	u, d := utentiProva(t)
	o := orologio()
	u.o = o
	if err := u.ApriSessione(ctx, 1, "breve", o.Adesso().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	apriSessione(t, u, 1, "lunga")
	o.Sposta(time.Minute - time.Microsecond)
	if _, ok, _ := u.DiSessione(ctx, 1, 0, "breve"); !ok {
		t.Error("un istante prima della scadenza la sessione non vale")
	}
	o.Sposta(time.Microsecond)
	if _, ok, _ := u.DiSessione(ctx, 1, 0, "breve"); ok {
		t.Error("alla scadenza la sessione vale ancora")
	}
	var n int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM sessioni`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("righe prima del nuovo accesso: %d %v", n, err)
	}
	apriSessione(t, u, 1, "dopo")
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM sessioni`).Scan(&n); err != nil || n != 2 {
		t.Errorf("la riga scaduta non si è tolta: %d righe %v", n, err)
	}
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM sessioni WHERE impronta IN (CAST('lunga' AS BLOB), 'lunga', CAST('dopo' AS BLOB), 'dopo')`).Scan(&n); err != nil || n != 0 {
		t.Errorf("il codice è nel database in chiaro: %d %v", n, err)
	}
}

// inventario: ACC-01
// L'accesso riuscito segna l'ora dell'ultimo accesso e dell'aggiornamento.
func TestRegistraAccesso(t *testing.T) {
	_, d := utentiProva(t)
	o := orologio()
	o.Sposta(time.Hour)
	u := NuoviUtenti(d, o)
	if err := u.RegistraAccesso(ctx, 1); err != nil {
		t.Fatal(err)
	}
	var ultimo, agg string
	if err := d.Lettura.QueryRow(`SELECT ultimo_accesso_il, aggiornato_il FROM utenti WHERE id = 1`).Scan(&ultimo, &agg); err != nil {
		t.Fatal(err)
	}
	if ultimo != "2026-10-30T10:15:07.000000Z" || agg != ultimo {
		t.Errorf("ultimo %q, aggiornato %q", ultimo, agg)
	}
}

func TestNormalizzaEmail(t *testing.T) {
	// Misurati su Elixir (String.trim e String.downcase) il 30/10/2026: spazi Unicode tolti ai
	// lati, ZWSP e BOM no; «İ» diventa «i» più il punto combinante; niente sigma finale.
	for in, atteso := range map[string]string{
		"  Anna@Esempio.IT\n":   "anna@esempio.it",
		"\u00a0ÀNNA@x.it\u3000": "ànna@x.it",
		"\u200bA@x.it":          "\u200ba@x.it",
		"\ufeffA@x.it":          "\ufeffa@x.it",
		"\u0130@x.it":           "i\u0307@x.it",
		"ΟΔΟΣ@x.it":             "οδοσ@x.it",
	} {
		if got := NormalizzaEmail(in); got != atteso {
			t.Errorf("NormalizzaEmail(%q) = %q", in, got)
		}
	}
}

// Il tetto delle sessioni del modo demo (slice 270, D-267): l'accesso numero 201 chiude il più vecchio e solo quello, anche se
// l'orologio torna indietro e anche fra account diversi. Senza il tetto le sessioni restano tutte.
func TestTettoDelleSessioni(t *testing.T) {
	for _, tetto := range []int{200, 0} {
		u, d := utentiProva(t)
		o := orologio()
		u.o = o
		u.ConTettoSessioni(tetto)
		vale := func(id int64, s string) bool {
			_, ok, err := u.DiSessione(ctx, id, 0, s)
			if err != nil {
				t.Fatal(err)
			}
			return ok
		}
		apriSessione(t, u, 1, "prima")
		for i := range 199 {
			apriSessione(t, u, 1, fmt.Sprint("s", i))
		}
		if !vale(1, "prima") {
			t.Fatalf("tetto %d: con 200 sessioni la prima è già chiusa", tetto)
		}
		o.Sposta(-time.Hour)
		apriSessione(t, u, 1, "duecentouno")
		if vale(1, "prima") != (tetto == 0) || !vale(1, "s0") || !vale(1, "duecentouno") {
			t.Errorf("tetto %d: prima %v, seconda %v, nuova %v", tetto, vale(1, "prima"), vale(1, "s0"), vale(1, "duecentouno"))
		}
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM sessioni`).Scan(&n); err != nil || tetto > 0 && n != tetto || tetto == 0 && n != 201 {
			t.Errorf("tetto %d: %d righe %v", tetto, n, err)
		}
		// Un'uscita lascia il posto: l'accesso dopo non chiude nessuno.
		if err := u.ChiudiSessione(ctx, "duecentouno"); err != nil {
			t.Fatal(err)
		}
		if apriSessione(t, u, 1, "dopo"); !vale(1, "s0") || !vale(1, "dopo") {
			t.Errorf("tetto %d: dopo un'uscita l'accesso nuovo ha chiuso una sessione", tetto)
		}
	}
}
