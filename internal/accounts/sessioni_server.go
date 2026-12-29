package accounts

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// Le sessioni tenute sul server (slice 199, D-192, migrazione 0030). Il cookie porta un codice casuale per accesso;
// qui sta solo la sua impronta SHA-256, con l'account e la scadenza (i 30 giorni della D-31). DiSessione vuole la riga:
// «Esci» la cancella (ChiudiSessione) e una copia del cookie presa prima non vale più. La versione di sessione
// dell'account resta il modo di chiudere tutte le sessioni di un account («Termina tutte», disattivazione, reset).

// improntaSessione è l'impronta del codice del cookie; un codice vuoto non ha impronta (nessuna riga gli corrisponde).
func improntaSessione(sessione string) []byte {
	if sessione == "" {
		return nil
	}
	h := sha256.Sum256([]byte("gestrip sessione\x00" + sessione))
	return h[:]
}

// ApriSessione scrive la riga di un accesso riuscito, che vale fino a scade; nella stessa transazione toglie le righe già
// scadute di tutti gli account, così la tabella non cresce.
func (u *Utenti) ApriSessione(ctx context.Context, id int64, sessione string, scade time.Time) (err error) {
	ora := u.o.Adesso().UTC().Format(db.FormatoIstante)
	tx, err := u.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback() // l'errore utile è quello della scrittura
		}
	}()
	if _, err = tx.ExecContext(ctx, `DELETE FROM sessioni WHERE scade_il <= ?`, ora); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO sessioni (impronta, utente_id, scade_il, creato_il) VALUES (?, ?, ?, ?)`,
		improntaSessione(sessione), id, scade.UTC().Format(db.FormatoIstante), ora); err != nil {
		return err
	}
	if u.tettoSessioni > 0 {
		// rowid è l'ordine degli accessi (il nuovo ha sempre il più alto), anche se l'orologio torna indietro.
		if _, err = tx.ExecContext(ctx, `DELETE FROM sessioni WHERE rowid IN (SELECT rowid FROM sessioni ORDER BY rowid DESC LIMIT -1 OFFSET ?)`,
			u.tettoSessioni); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ConTettoSessioni limita le sessioni aperte insieme, di tutti gli account: oltre n un accesso nuovo chiude la più vecchia
// (slice 270, D-267). Solo per il modo demo, dove tutti usano lo stesso account; va chiamata prima di aprire le facce.
func (u *Utenti) ConTettoSessioni(n int) *Utenti {
	u.tettoSessioni = n
	return u
}

// ChiudiSessione cancella la riga della sessione (ACC-03, «Esci»); una sessione che non c'è più non è un errore.
func (u *Utenti) ChiudiSessione(ctx context.Context, sessione string) error {
	if sessione == "" {
		return nil
	}
	_, err := u.d.Scrittura.ExecContext(ctx, `DELETE FROM sessioni WHERE impronta = ?`, improntaSessione(sessione))
	return err
}
