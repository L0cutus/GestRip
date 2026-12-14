package accounts

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// «Termina tutte le sessioni» (sessioni.go, slice 173), come Accounts.terminate_all_sessions/1 e
// session_revocation_test.exs dello standalone (go-baseline). Dati inventati.

// versioni dà «id:versione» di ogni account, in ordine di id.
func versioni(t *testing.T, d *db.DB) string {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT id, versione_sessione FROM utenti ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rr.Close()
	var out []string
	for rr.Next() {
		var id, v int64
		if err := rr.Scan(&id, &v); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%d:%d", id, v))
	}
	return strings.Join(out, " ")
}

// restoDegliAccount è tutto degli account tranne versione e ora dell'ultimo aggiornamento: email, ruolo, attivo,
// hash, nome, uscita e ultimo accesso.
func restoDegliAccount(t *testing.T, d *db.DB) string {
	t.Helper()
	var s string
	if err := d.Lettura.QueryRow(`SELECT group_concat(riga, char(10)) FROM (SELECT id || '|' || email || '|' || ruolo || '|' || attivo || '|' ||
		coalesce(hash_password, '-') || '|' || coalesce(nome_visibile, '-') || '|' || coalesce(disattivato_il, '-') || '|' ||
		coalesce(ultimo_accesso_il, '-') || '|' || creato_il AS riga FROM utenti ORDER BY id)`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func righeTerminate(t *testing.T, d *db.DB) int {
	t.Helper()
	return conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sessions.terminated_all'`)
}

var titolareUno = Utente{ID: 1, Email: "titolare@esempio.it", Ruolo: Titolare, Versione: 0}

// inventario: ACC-12
// Una richiesta del titolare fa salire la versione di tutti gli account, anche dell'invitato, dell'uscito e di sé
// stesso (il titolare ha l'id più basso: la condizione sulla sua versione non deve fermare le righe dopo la sua), con
// l'ora del negozio; una riga «sessions.terminated_all» con il numero di account. Le sessioni vecchie cadono, il
// login di nuovo dà la versione nuova; il resto degli account non cambia.
func TestTerminaSessioni(t *testing.T) {
	u, d := utentiProva(t)
	apriSessione(t, u, 1, "sessione-vecchia")
	u.o = clock.NuovoFinto(time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC)) // un'ora diversa da quella degli account
	aggiungi(t, d, "socia@esempio.it", Titolare, vettoriStandalone[0].hash, 1)
	prima := restoDegliAccount(t, d)
	n, err := u.TerminaSessioni(ctx, titolareUno, chi)
	if err != nil || n != 5 {
		t.Fatalf("TerminaSessioni = %d, %v", n, err)
	}
	if v := versioni(t, d); v != "1:1 2:1 3:1 4:1 5:1" {
		t.Errorf("versioni %s", v)
	}
	if c := conta(t, d, `SELECT count(*) FROM utenti WHERE aggiornato_il = '2026-11-02T08:00:00.000000Z'`); c != 5 {
		t.Errorf("aggiornato_il con l'ora del negozio: %d", c)
	}
	if dopo := restoDegliAccount(t, d); dopo != prima {
		t.Errorf("account cambiati:\n%s\nprima:\n%s", dopo, prima)
	}
	righe := eventi(t, d)
	if len(righe) != 1 || righe[0] != `titolare@esempio.it|sessions.terminated_all|installation|sessions|ok|{"accounts":5}` {
		t.Errorf("registro %q", righe)
	}
	if _, ok, _ := u.DiSessione(ctx, 1, 0, "sessione-vecchia"); ok {
		t.Error("la sessione vecchia del titolare vale ancora")
	}
	ut, ok, err := u.Autentica(ctx, "titolare@esempio.it", vettoriStandalone[0].password)
	if err != nil || !ok || ut.Versione != 1 {
		t.Fatalf("login dopo: %+v %v %v", ut, ok, err)
	}
	apriSessione(t, u, 1, "sessione-nuova")
	if _, ok, _ := u.DiSessione(ctx, 1, 1, "sessione-nuova"); !ok {
		t.Error("la sessione nuova non vale")
	}
}

// inventario: ACC-12
// Il comando ripetuto con la stessa sessione, un ruolo cambiato nel frattempo, un account uscito, un dipendente o un
// account che non c'è: rifiuto, niente scritto, nessuna riga (replayed domain command, a role changed since
// authentication).
func TestTerminaSessioniRifiuti(t *testing.T) {
	u, d := utentiProva(t)
	if _, err := u.TerminaSessioni(ctx, titolareUno, chi); err != nil {
		t.Fatal(err)
	}
	casi := map[string]Utente{
		"ripetuto":    titolareUno,
		"dipendente":  {ID: 2, Ruolo: Dipendente, Versione: 1},
		"uscito":      {ID: 3, Ruolo: Dipendente, Versione: 1},
		"inesistente": {ID: 99, Ruolo: Titolare, Versione: 1},
	}
	ex := aggiungi(t, d, "ex@esempio.it", Titolare, vettoriStandalone[0].hash, 1) // versione 0
	eseguiTest(t, d, `UPDATE utenti SET ruolo = 'dipendente' WHERE id = ?`, ex)
	casi["declassato"] = Utente{ID: ex, Ruolo: Titolare, Versione: 0}
	fuori := aggiungi(t, d, "fuori@esempio.it", Titolare, vettoriStandalone[0].hash, 0)
	casi["titolare uscito"] = Utente{ID: fuori, Ruolo: Titolare, Versione: 0}
	prima := versioni(t, d)
	for nome, ut := range casi {
		if n, err := u.TerminaSessioni(ctx, ut, chi); !errors.Is(err, ErrSessioniNonTerminate) || n != 0 {
			t.Errorf("%s: %d, %v", nome, n, err)
		}
	}
	if dopo := versioni(t, d); dopo != prima {
		t.Errorf("versioni %s, prima %s", dopo, prima)
	}
	if r := righeTerminate(t, d); r != 1 {
		t.Errorf("righe %d", r)
	}
	// Con la versione giusta il titolare ex non torna titolare per questo: il ruolo conta adesso.
	eseguiTest(t, d, `UPDATE utenti SET ruolo = 'titolare' WHERE id = ?`, ex)
	if n, err := u.TerminaSessioni(ctx, Utente{ID: ex, Versione: 0}, chi); err != nil || n != 6 {
		t.Errorf("titolare di nuovo: %d, %v", n, err)
	}
}

// inventario: ACC-12
// Se la riga del registro non si scrive (un trigger che la rifiuta, o l'attore vuoto) non cambia niente: tutte le
// versioni restano (audit failure rolls every generation back).
func TestTerminaSessioniSenzaRegistro(t *testing.T) {
	u, d := utentiProva(t)
	if _, err := u.TerminaSessioni(ctx, titolareUno, audit.Contesto{}); err == nil || errors.Is(err, ErrSessioniNonTerminate) {
		t.Errorf("senza attore: %v", err)
	}
	eseguiTest(t, d, `CREATE TRIGGER blocca BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sessions.terminated_all' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if _, err := u.TerminaSessioni(ctx, titolareUno, chi); err == nil || errors.Is(err, ErrSessioniNonTerminate) {
		t.Errorf("con il trigger: %v", err)
	}
	if v := versioni(t, d); v != "1:0 2:0 3:0 4:0" {
		t.Errorf("versioni %s", v)
	}
	if c := conta(t, d, `SELECT count(*) FROM utenti WHERE aggiornato_il <> '`+istante+`'`); c != 0 {
		t.Errorf("aggiornato_il cambiato: %d", c)
	}
	if r := len(eventi(t, d)); r != 0 {
		t.Errorf("righe %d", r)
	}
}

// inventario: ACC-12
// Un invito aperto resta valido dopo (replayed domain command … unrelated onboarding invitations survive) e si accetta.
func TestTerminaSessioniLasciaGliInviti(t *testing.T) {
	inv, u, d, _ := invitiProva(t)
	i, err := inv.Invita(ctx, "nuovo@esempio.it", "", Dipendente, chi)
	if err != nil {
		t.Fatal(err)
	}
	prima := righeInvito(t, d)
	if n, err := u.TerminaSessioni(ctx, titolareUno, chi); err != nil || n != 5 {
		t.Fatalf("TerminaSessioni = %d, %v", n, err)
	}
	if dopo := righeInvito(t, d); fmt.Sprint(dopo) != fmt.Sprint(prima) {
		t.Errorf("inviti cambiati: %v, prima %v", dopo, prima)
	}
	if e, ok, err := inv.Destinatario(ctx, i.Token); err != nil || !ok || e != "nuovo@esempio.it" {
		t.Errorf("Destinatario = %q, %v, %v", e, ok, err)
	}
	if err := inv.Accetta(ctx, i.Token, "una-password-lunga-di-prova"); err != nil {
		t.Errorf("Accetta: %v", err)
	}
}

func eseguiTest(t *testing.T, d *db.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.Scrittura.Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}
