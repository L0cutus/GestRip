package emergenza

import (
	"context"
	"database/sql"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// Le letture del registro (slice 180, EME-01, EME-03, EME-04, EME-21), come EmergencyRegister.current_event/0,
// closed_events/0, get_event/1 ed entries/1 dello standalone a go-baseline:
//   - l'evento corrente è l'evento senza chiusura con l'id più alto: l'unica domanda «il registro è aperto?», che fanno
//     il banner del guscio, l'indice e (dalla 181) le scritture;
//   - lo storico sono i soli eventi chiusi, dal più recente per inizio (a parità l'id più alto), al massimo 50;
//   - il dettaglio è l'evento con le sue righe per numero; l'id lo legge la pagina (Id.positive/1), qui arriva un intero;
//   - niente righe d'audit: le pagine del registro non ne scrivono per una lettura.
// Gli istanti sono quelli salvati (UTC, db.FormatoIstante); le pagine li scrivono a Roma (Timbro, Ora).

// MassimoStorico è @history_limit: gli eventi chiusi che l'indice mostra.
const MassimoStorico = 50

// ErrEventoNonTrovato: l'evento con quell'id non c'è.
var ErrEventoNonTrovato = errors.New("emergenza: evento non trovato")

// Registro legge il registro di emergenza del database.
type Registro struct {
	d     *db.DB
	o     clock.Orologio
	reg   *audit.Registro
	posta Posta // l'avviso al titolare (scritture.go), nil senza coda
}

// NuovoRegistro dà il registro del database d, con l'orologio del negozio per le scritture e le loro righe d'audit.
func NuovoRegistro(d *db.DB, o clock.Orologio) *Registro {
	return &Registro{d: d, o: o, reg: audit.Nuovo(d, o)}
}

// EventoSalvato è un evento come la pagina lo mostra.
type EventoSalvato struct {
	ID        int64
	Inizio    time.Time
	Fine      *time.Time // nil: aperto
	Motivo    string
	Matricola *string
}

// RigaSalvata è una riga dell'evento come la pagina e i documenti (CSV dalla 185) la leggono.
type RigaSalvata struct {
	ID, Numero  int64
	Anno        int // anno_documento: l'anno della numerazione
	Descrizione string
	Lordo, IVA  int64
	Imponibile  int64 // imponibile_centesimi, letto dalla colonna come lo standalone
	Aliquota    int
	Pagamento   string // il valore salvato («non_riscosso»): la pagina scrive l'etichetta (EtichettaPagamento, D-175)
	Cliente     *string
	Busta       *int64 // busta_id (repair_id dello standalone), nil: riga libera
	StornoDi    *int64 // nil: non è uno storno
	Il          time.Time
}

const colonneEvento = `id, iniziato_il, chiuso_il, motivo, matricola_registratore`

type scansione interface{ Scan(...any) error }

func leggiEvento(s scansione) (EventoSalvato, error) {
	var e EventoSalvato
	var inizio string
	var fine *string
	if err := s.Scan(&e.ID, &inizio, &fine, &e.Motivo, &e.Matricola); err != nil {
		return EventoSalvato{}, err
	}
	var err error
	if e.Inizio, err = time.Parse(db.FormatoIstante, inizio); err != nil {
		return EventoSalvato{}, err
	}
	if fine != nil {
		t, err := time.Parse(db.FormatoIstante, *fine)
		if err != nil {
			return EventoSalvato{}, err
		}
		e.Fine = &t
	}
	return e, nil
}

// colonneRiga sono le colonne di una riga dell'evento, nell'ordine di leggiRiga.
const colonneRiga = `id, numero, anno_documento, descrizione, lordo_centesimi, aliquota_iva, imponibile_centesimi, iva_centesimi,
		pagamento, nome_cliente, busta_id, storno_di_id, creato_il`

func leggiRiga(s scansione) (RigaSalvata, error) {
	var x RigaSalvata
	var il string
	if err := s.Scan(&x.ID, &x.Numero, &x.Anno, &x.Descrizione, &x.Lordo, &x.Aliquota, &x.Imponibile, &x.IVA,
		&x.Pagamento, &x.Cliente, &x.Busta, &x.StornoDi, &il); err != nil {
		return RigaSalvata{}, err
	}
	var err error
	if x.Il, err = time.Parse(db.FormatoIstante, il); err != nil {
		return RigaSalvata{}, err
	}
	return x, nil
}

// EventoCorrente è current_event/0: l'evento aperto, nil se non ce n'è.
func (r *Registro) EventoCorrente(ctx context.Context) (*EventoSalvato, error) {
	e, err := leggiEvento(r.d.Lettura.QueryRowContext(ctx, `SELECT `+colonneEvento+`
		FROM eventi_emergenza WHERE chiuso_il IS NULL ORDER BY id DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// Storico è closed_events/0.
func (r *Registro) Storico(ctx context.Context) ([]EventoSalvato, error) {
	righe, err := r.d.Lettura.QueryContext(ctx, `SELECT `+colonneEvento+` FROM eventi_emergenza
		WHERE chiuso_il IS NOT NULL ORDER BY iniziato_il DESC, id DESC LIMIT ?`, MassimoStorico)
	if err != nil {
		return nil, err
	}
	defer func() { _ = righe.Close() }()
	var out []EventoSalvato
	for righe.Next() {
		e, err := leggiEvento(righe)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, righe.Err()
}

// Evento è get_event/1 ed entries/1 per un id già letto, in una transazione di sola lettura: una riga scritta in mezzo
// non può comparire sotto un evento letto prima. È anche load/1 dei documenti (EmergencyDocuments, dalla 185): la
// stessa lettura dà la pagina e i byte del CSV. Per numero come order_by: [asc: entry.number]; a parità di numero (un
// evento a cavallo di Capodanno) l'id, cioè l'ordine di scrittura.
func (r *Registro) Evento(ctx context.Context, id int64) (EventoSalvato, []RigaSalvata, error) {
	tx, err := r.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return EventoSalvato{}, nil, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	return eventoConRighe(ctx, tx, id)
}

// eventoConRighe legge nella transazione tx l'evento e le sue righe per numero (a parità l'id): Evento e Riepilogo.
func eventoConRighe(ctx context.Context, tx *sql.Tx, id int64) (EventoSalvato, []RigaSalvata, error) {
	e, err := leggiEvento(tx.QueryRowContext(ctx, `SELECT `+colonneEvento+` FROM eventi_emergenza WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return EventoSalvato{}, nil, ErrEventoNonTrovato
	}
	if err != nil {
		return EventoSalvato{}, nil, err
	}
	righe, err := tx.QueryContext(ctx, `SELECT `+colonneRiga+`
		FROM righe_emergenza WHERE evento_emergenza_id = ? ORDER BY numero, id`, id)
	if err != nil {
		return EventoSalvato{}, nil, err
	}
	defer func() { _ = righe.Close() }()
	var out []RigaSalvata
	for righe.Next() {
		x, err := leggiRiga(righe)
		if err != nil {
			return EventoSalvato{}, nil, err
		}
		out = append(out, x)
	}
	if err := righe.Err(); err != nil {
		return EventoSalvato{}, nil, err
	}
	return e, out, nil
}

// TotaleEuro è «Totale: X €» della pagina: Entry.euros/1 della somma dei lordi (storni compresi). In Elixir la somma non
// ha limite; qui si fa in math/big, così anche oltre int64 il numero stampato è quello giusto, mai uno girato (scelta
// tecnica 6 del piano T4.14).
func TotaleEuro(lordi []int64) string { return totale(lordi, ",") }

// totale è la somma dei centesimi in math/big, scritta con il separatore sep e due decimali, il meno se negativa.
func totale(valori []int64, sep string) string {
	var s big.Int
	for _, l := range valori {
		s.Add(&s, big.NewInt(l))
	}
	segno := ""
	if s.Sign() < 0 {
		segno = "-"
		s.Neg(&s)
	}
	var euro, cent big.Int
	euro.QuoRem(&s, big.NewInt(100), &cent)
	c := cent.String()
	return segno + euro.String() + sep + strings.Repeat("0", 2-len(c)) + c
}
