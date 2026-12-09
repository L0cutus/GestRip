package emergenza

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/uscita"
	"modernc.org/sqlite"
)

// Apertura e chiusura dell'evento (slice 181, EME-02, EME-14, EME-22 in parte), come EmergencyRegister.open_event/3 e
// close_event/2 dello standalone a go-baseline:
//   - la scrittura è la decisione: l'apertura è un INSERT e il secondo evento aperto lo rifiuta l'indice unico parziale
//     (eventi_emergenza_uno_aperto), mai un controllo fatto prima; la chiusura è un UPDATE … WHERE chiuso_il IS NULL, e
//     il perché di un rifiuto (già chiuso o inesistente) si legge dopo, a transazione finita (close_failure/1);
//   - emergency.event_open (con il solo recorder_serial_present) ed emergency.event_close (senza dati) nella stessa
//     transazione: se la riga d'audit non si scrive, non si apre né si chiude niente;
//   - l'avviso Telegram al titolare quando apre chi non è il titolare (notify_owner/2): in coda per la chat del negozio
//     dopo il commit, come buste.avvisaNegozio; un errore, Telegram non configurato o spento non tolgono l'evento.

// Le azioni e la risorsa del registro delle azioni, come lo standalone.
const (
	AzioneApertura = "emergency.event_open"
	AzioneChiusura = "emergency.event_close"
	risorsaEvento  = "emergency_event"
)

// I rifiuti delle due scritture; ErrEventoNonTrovato (letture.go) per una chiusura di un evento che non c'è.
var (
	// ErrGiaAperto è {:error, :already_open}: c'è già un evento aperto, niente scritto.
	ErrGiaAperto = errors.New("emergenza: c'è già un evento aperto")
	// ErrGiaChiuso è {:error, :already_closed}: l'evento c'è ed è già chiuso, niente scritto.
	ErrGiaChiuso = errors.New("emergenza: evento già chiuso")
)

// sqliteUnico è SQLITE_CONSTRAINT_UNIQUE.
const sqliteUnico = 2067

// Posta è la coda in uscita, per l'avviso al titolare (uscita.Coda).
type Posta interface {
	Accoda(ctx context.Context, dest uscita.Destinazione, cont uscita.Contenuto, a audit.Contesto) (int64, error)
}

// ConPosta dà al registro la coda per l'avviso Telegram al titolare; senza, l'avviso non parte mai (come Telegram non
// configurato).
func (r *Registro) ConPosta(p Posta) *Registro {
	r.posta = p
	return r
}

// Aperto è l'esito di un'apertura: l'evento scritto e, se c'era da avvisare il titolare e non si è potuto, il perché
// (l'evento resta aperto comunque).
type Aperto struct {
	ID     int64
	Avviso error
}

// TestoAvvisoApertura è notice_content/1: il messaggio al titolare quando apre il registro chi non è il titolare.
func TestoAvvisoApertura(motivo string, id int64) string {
	return "🚨 Registro d'Emergenza aperto da staff.\nMotivo: " + motivo + "\nEvento #" + strconv.FormatInt(id, 10)
}

// Apri è open_event/3 su un evento già letto dal modulo (LeggiEvento): l'INSERT con l'istante di adesso e l'autore,
// l'indice unico che rifiuta un secondo evento aperto (ErrGiaAperto, niente scritto), emergency.event_open nella stessa
// transazione. avvisaTitolare è notify_owner: lo decide chi sa chi ha aperto (la pagina), mai una colonna; l'avviso
// parte dopo il commit.
func (r *Registro) Apri(ctx context.Context, e Evento, c audit.Contesto, avvisaTitolare bool) (Aperto, error) {
	adesso := r.o.Adesso().UTC().Format(db.FormatoIstante)
	tx, err := r.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return Aperto{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	res, err := tx.ExecContext(ctx, `INSERT INTO eventi_emergenza (iniziato_il, motivo, matricola_registratore, aperto_da,
		blocco_aperto, creato_il, aggiornato_il) VALUES (?, ?, ?, ?, 1, ?, ?)`, adesso, e.Motivo, e.Matricola, attore(c), adesso, adesso)
	if err != nil {
		if bloccoAperto(err) {
			return Aperto{}, ErrGiaAperto
		}
		return Aperto{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Aperto{}, err
	}
	if err := r.reg.Scrivi(ctx, tx, c, AzioneApertura, risorsaEvento, id, "ok",
		map[string]any{"recorder_serial_present": e.Matricola != nil}); err != nil {
		return Aperto{}, err
	}
	if err := tx.Commit(); err != nil {
		return Aperto{}, err
	}
	a := Aperto{ID: id}
	if avvisaTitolare {
		a.Avviso = r.avvisaTitolare(ctx, TestoAvvisoApertura(e.Motivo, id), c)
	}
	return a, nil
}

// bloccoAperto è il doppione dell'indice unico parziale dell'evento aperto (unique_constraint(:open_lock)): SQLite
// nomina la colonna, come lo vede ecto_sqlite3.
func bloccoAperto(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqliteUnico && strings.Contains(se.Error(), "eventi_emergenza.blocco_aperto")
}

// attore è actor/1: chi fa l'azione, nil senza (aperto_da e chiuso_da restano vuoti).
func attore(c audit.Contesto) any {
	if c.Attore == "" {
		return nil
	}
	return c.Attore
}

// avvisaTitolare è notify_owner/2: destination_for_shop(:telegram) ed enqueue/3 dopo il commit, il testo semplice alla
// chat del negozio. Senza coda o senza configurazione uscita.ErrNonConfigurato; un panico è un errore.
func (r *Registro) avvisaTitolare(ctx context.Context, testo string, c audit.Contesto) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errors.New("emergenza: avviso al titolare andato in panico")
		}
	}()
	if r.posta == nil {
		return uscita.ErrNonConfigurato
	}
	conf, err := uscita.LeggiTelegram(ctx, r.d.Lettura)
	if err != nil {
		return err
	}
	if !conf.Usabile() {
		return uscita.ErrNonConfigurato
	}
	_, err = r.posta.Accoda(ctx, uscita.Destinazione{Canale: uscita.CanaleTelegram, Destinatario: "shop", Indirizzo: conf.Chat},
		uscita.Contenuto{Testo: testo}, c)
	return err
}

// Chiudi è close_event/2 su un id già letto (Id.positive/1 lo fa la pagina): l'UPDATE solo se l'evento è ancora aperto,
// emergency.event_close nella stessa transazione; se non scrive niente, il perché si legge dopo la transazione:
// ErrGiaChiuso se l'evento c'è, ErrEventoNonTrovato se no.
func (r *Registro) Chiudi(ctx context.Context, id int64, c audit.Contesto) error {
	chiuso, err := r.chiudi(ctx, id, c)
	if err != nil || chiuso {
		return err
	}
	var x int64
	switch err := r.d.Lettura.QueryRowContext(ctx, `SELECT id FROM eventi_emergenza WHERE id = ?`, id).Scan(&x); {
	case errors.Is(err, sql.ErrNoRows):
		return ErrEventoNonTrovato
	case err != nil:
		return err
	}
	return ErrGiaChiuso
}

func (r *Registro) chiudi(ctx context.Context, id int64, c audit.Contesto) (bool, error) {
	adesso := r.o.Adesso().UTC().Format(db.FormatoIstante)
	tx, err := r.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	res, err := tx.ExecContext(ctx, `UPDATE eventi_emergenza SET chiuso_il = ?, chiuso_da = ?, aggiornato_il = ?
		WHERE id = ? AND chiuso_il IS NULL`, adesso, attore(c), adesso, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if err := r.reg.Scrivi(ctx, tx, c, AzioneChiusura, risorsaEvento, id, "ok", nil); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
