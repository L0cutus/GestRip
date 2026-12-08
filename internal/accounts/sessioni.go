package accounts

import (
	"context"
	"errors"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// «Termina tutte le sessioni» (ACC-12), come Accounts.terminate_all_sessions/1 dello standalone (go-baseline): la
// versione di sessione di **tutti** gli account sale di 1, compreso il titolare che chiede, così ogni browser e
// telefono deve rifare il login alla richiesta dopo (DiSessione). Password, account, inviti aperti e link dei clienti
// non cambiano.

// ErrSessioniNonTerminate è il rifiuto {:error, :not_authorized}: chi chiede non è più titolare attivo con la stessa
// versione di sessione (comando ripetuto, ruolo cambiato o account uscito nel frattempo). Niente è scritto.
var ErrSessioniNonTerminate = errors.New("accounts: sessioni non terminate: chi chiede non è più titolare attivo con la stessa sessione")

// titolareConLaSuaSessione è la condizione della scrittura: l'account chi (id e versione della sua sessione) è ancora
// titolare attivo con quella versione. Sta dentro la UPDATE, nella stessa transazione, come la subquery owner dello
// standalone.
const titolareConLaSuaSessione = `EXISTS (SELECT 1 FROM utenti AS chi
	WHERE chi.id = ? AND chi.attivo = 1 AND chi.ruolo = 'titolare' AND chi.versione_sessione = ?)`

// TerminaSessioni fa salire di 1 la versione di sessione di tutti gli account se chi è ancora titolare attivo con la
// stessa versione, e dà quanti account ha toccato. La riga d'audit «sessions.terminated_all» (risorsa «installation»,
// id «sessions», il numero di account) sta nella stessa transazione: se non si scrive, non cambia niente. Un rifiuto è
// ErrSessioniNonTerminate, senza riga.
func (u *Utenti) TerminaSessioni(ctx context.Context, chi Utente, c audit.Contesto) (n int64, err error) {
	adesso := u.o.Adesso().UTC().Format(db.FormatoIstante)
	tx, err := u.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback() // l'errore utile è quello della scrittura
		}
	}()
	r, err := tx.ExecContext(ctx, `UPDATE utenti SET versione_sessione = versione_sessione + 1, aggiornato_il = ? WHERE `+
		titolareConLaSuaSessione, adesso, chi.ID, chi.Versione)
	if err != nil {
		return 0, err
	}
	if n, err = r.RowsAffected(); err != nil {
		return 0, err
	}
	if n == 0 {
		err = ErrSessioniNonTerminate
		return 0, err
	}
	// Un errore del registro è sempre un 500: nello standalone un Audit.insert che torna {:error, changeset} darebbe il
	// rifiuto «Sessioni non terminate…», ma l'attore c'è sempre e il caso non si raggiunge (revisione 173).
	if err = u.reg.Scrivi(ctx, tx, c, "sessions.terminated_all", "installation", "sessions", "ok", map[string]any{"accounts": n}); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}
