package vendite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// La scheda di una vendita in sola lettura (slice 149, VEN-03), come OnlineSales.get_sale/1 dello standalone a
// go-baseline: la vendita con le sue revisioni e le loro revoche (preload revisions: :revocation).
//   - una vendita nel cestino non c'è (il filtro globale di Repo.prepare_query/3): la stessa risposta di un id che
//     nessuno ha scritto;
//   - l'id lo legge la pagina (Id.positive/1); qui arriva già un intero;
//   - le revisioni nell'ordine del loro numero (il preload dello standalone non ne dà uno: legge l'indice unico
//     sale_id, revision_number), poi l'id;
//   - niente righe d'audit: SalesLive non ne scrive per l'apertura di una vendita;
//   - le foto della griglia (slice 151) con la regola di visible/2 per il personale (foto.go);
//   - il metodo si chiama Dettaglio e non Scheda: TestLetturaSenzaAuditSoloDaiChiamantiNoti (internal/web) conta ogni
//     chiamata .Scheda(ctx, id) come la lettura senza audit della busta.

// ErrVenditaNonTrovata: la vendita non c'è o è nel cestino.
var ErrVenditaNonTrovata = errors.New("vendite: vendita non trovata")

// Scheda è una vendita con quello che la sua scheda mostra.
type Scheda struct {
	Riga
	NumeroSerie                      *string
	MesiGaranzia                     int64
	Indirizzo, CAP, Citta, Provincia *string
	Email, Telefono, IDFiscale       *string
	NoteInterne                      *string
	DataChiusura, MotivoChiusura     *string
	Revisioni                        []Revisione
	// Foto è la griglia #staff-photos (slice 151): FotoVisibili, la stessa risposta della rotta dei byte.
	Foto []Foto
}

// Revisione è una riga dell'elenco delle revisioni della scheda.
type Revisione struct {
	ID, Numero  int64
	DataVendita string // AAAA-MM-GG
	Descrizione string
	Revoca      *Revoca // nil se il link della revisione non è revocato
}

// Revoca è la revoca del link di una revisione.
type Revoca struct {
	Motivo string
	Il     time.Time
}

// RigaIndirizzo è buyer_address/1 di SalesLive: via, CAP, città e provincia che ci sono e non sono vuoti, separati da
// uno spazio. Il secondo valore dice se la riga si mostra: solo con la via o la città scritte, anche vuote (il :if dello
// standalone guarda nil, non il testo), quindi una vendita con il solo CAP non ha la riga.
func (s Scheda) RigaIndirizzo() (string, bool) {
	riga := ""
	for _, p := range []*string{s.Indirizzo, s.CAP, s.Citta, s.Provincia} {
		if p == nil || *p == "" {
			continue
		}
		if riga != "" {
			riga += " "
		}
		riga += *p
	}
	return riga, s.Indirizzo != nil || s.Citta != nil
}

// Dettaglio è get_sale/1 per un id già letto: la vendita fuori dal cestino con le sue revisioni, o ErrVenditaNonTrovata.
// Non scrive niente. Vendita, revisioni e foto si leggono in una transazione di sola lettura (slice 151, correzione dopo
// la revisione): un'emissione che arriva in mezzo non può dare la griglia della bozza a una vendita già emessa.
func (v *Vendite) Dettaglio(ctx context.Context, id int64) (Scheda, error) {
	tx, err := v.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Scheda{}, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	return dettaglio(ctx, tx, id)
}

func dettaglio(ctx context.Context, tx *sql.Tx, id int64) (Scheda, error) {
	var s Scheda
	err := tx.QueryRowContext(ctx, `SELECT `+colonneRegistro+`, v.numero_serie, v.mesi_garanzia, v.acquirente_indirizzo,
		v.acquirente_cap, v.acquirente_citta, v.acquirente_provincia, v.acquirente_email, v.acquirente_telefono,
		v.acquirente_id_fiscale, v.note_interne, v.data_chiusura, v.motivo_chiusura
		FROM vendite v WHERE v.id = ? AND v.cancellata_il IS NULL`, id).Scan(&s.ID, &s.Anno, &s.Numero, &s.DataVendita,
		&s.Canale, &s.Descrizione, &s.Acquirente, &s.Stato, &s.PrezzoTesto, &s.PrezzoCentesimi, &s.NumeroSerie,
		&s.MesiGaranzia, &s.Indirizzo, &s.CAP, &s.Citta, &s.Provincia, &s.Email, &s.Telefono, &s.IDFiscale, &s.NoteInterne,
		&s.DataChiusura, &s.MotivoChiusura)
	if errors.Is(err, sql.ErrNoRows) {
		return Scheda{}, ErrVenditaNonTrovata
	}
	if err != nil {
		return Scheda{}, err
	}
	righe, err := tx.QueryContext(ctx, `SELECT r.id, r.numero_revisione, r.data_vendita, r.descrizione, k.motivo,
		k.revocata_il FROM revisioni_vendite r LEFT JOIN revoche_revisioni_vendite k ON k.revisione_vendita_id = r.id
		WHERE r.vendita_id = ? ORDER BY r.numero_revisione, r.id`, id)
	if err != nil {
		return Scheda{}, err
	}
	defer func() { _ = righe.Close() }()
	for righe.Next() {
		var x Revisione
		var motivo, il *string
		if err := righe.Scan(&x.ID, &x.Numero, &x.DataVendita, &x.Descrizione, &motivo, &il); err != nil {
			return Scheda{}, err
		}
		if il != nil {
			t, err := time.Parse(db.FormatoIstante, *il)
			if err != nil {
				return Scheda{}, err
			}
			x.Revoca = &Revoca{Motivo: *motivo, Il: t} // motivo è NOT NULL: con la revoca c'è
		}
		s.Revisioni = append(s.Revisioni, x)
	}
	if err := righe.Err(); err != nil {
		return Scheda{}, err
	}
	if err := righe.Close(); err != nil {
		return Scheda{}, err
	}
	if s.Foto, err = fotoPerStato(ctx, tx, id, s.Stato); err != nil {
		return Scheda{}, err
	}
	return s, nil
}
