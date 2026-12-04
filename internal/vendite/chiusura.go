package vendite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/rivo/uniseg"
)

// La chiusura e la riapertura di una vendita emessa (slice 154, VEN-16, VEN-17), come OnlineSales.return_sale/4,
// refund_sale/4, annul_sale/4, close_sale/6, reopen_sale/3 e require_reason/1, e Sale.close_changeset/2 dello standalone a
// go-baseline:
//   - la chiusura (reso, rimborso totale, annullamento) porta una vendita EMESSA fuori dal cestino (fetch_sale/2 e
//     require_status/2) nello stato chiuso, con la data e il motivo. Il changeset: la data è il cast :date di Ecto
//     (leggiData), vuota o di soli spazi è mancante; il motivo, vuoto o di soli spazi mancante, si ripulisce dagli spazi ai
//     bordi (trim_strings) e ha da 1 a 2000 grafemi; tutti e due obbligatori; lo stato deve essere uno dei chiusi
//     (validate_inclusion); la data non può essere prima della data di vendita (validate_closed_on). Poi l'UPDATE, con la
//     guardia sullo stato e sul cestino (deve prendere una riga), e la riga d'audit sale.returned, sale.refunded o
//     sale.annulled con {"document": "V-AAAA-NNNN"} e, solo nel Go (D-151, Stefano), la data e il motivo della chiusura
//     ({"closed_on", "reason"}): la riapertura li toglie dalla vendita, la riga d'audit li conserva. Chi può chiudere come (il dipendente solo il reso) lo decide la pagina,
//     come SalesLive;
//   - la riapertura riporta una vendita CHIUSA fuori dal cestino a emessa e toglie data e motivo della chiusura. Prima il
//     motivo (require_reason/1: un testo, ripulito, non vuoto), poi un solo UPDATE con la guardia «stato chiuso e fuori dal
//     cestino» (closed/1 con il filtro di prepare_query/3): è l'unica autorità, quindi di due riaperture insieme ne riesce
//     una sola; poi sale.reopened con {"reason": <motivo ripulito>}. La riga d'audit della chiusura resta.
// Tutto in una transazione di scrittura (BEGIN IMMEDIATE, una sola connessione): se la riga d'audit non si scrive, niente
// cambia. Revisioni, foto, sigilli e revoche non si toccano (i trigger della 0009 e della 0027 lo impediscono comunque).

// Gli errori della chiusura e della riapertura che non sono del modulo.
var (
	// ErrNonChiusa: la vendita da riaprire non è chiusa, non c'è o è nel cestino (:not_closed: l'UPDATE non ha preso righe).
	ErrNonChiusa = errors.New("vendite: la vendita non è chiusa")
	// ErrMotivoRiapertura: il motivo della riapertura manca o è di soli spazi (:reason_required).
	ErrMotivoRiapertura = errors.New("vendite: motivo della riapertura mancante")
)

// Le chiavi del modulo della chiusura (closure[…] di SalesLive) e i limiti di close_changeset/2.
const (
	chiaveStatoChiusura  = "status"
	chiaveDataChiusura   = "closed_on"
	chiaveMotivoChiusura = "closed_reason"
	motivoChiusuraMax    = 2000
	// MsgPrimaDellaVendita è «cannot be before sale date» (fuori dal catalogo it dello standalone: la pagina non lo mostra).
	MsgPrimaDellaVendita = "Non può essere prima della data di vendita."
)

// ChiusuraRifiutata è una chiusura che close_changeset/2 ha rifiutato: gli errori per campo (status, closed_on,
// closed_reason). La pagina dello standalone non li mostra: dice solo «Chiusura non consentita: …».
type ChiusuraRifiutata struct {
	Errori map[string][]string
}

func (e *ChiusuraRifiutata) Error() string { return "vendite: chiusura rifiutata" }

// StatiChiusi sono gli stati di una vendita chiusa (@closed_statuses: Sale.statuses/0 tolti bozza ed emessa), nel loro
// ordine: gli unici in cui Chiudi porta una vendita e da cui Riapri la riprende.
func StatiChiusi() []string {
	var v []string
	for _, s := range stati {
		if s != StatoBozza && s != StatoEmessa {
			v = append(v, s)
		}
	}
	return v
}

// azioneChiusura è l'azione d'audit di ogni stato chiuso (return_sale/4, refund_sale/4, annul_sale/4).
var azioneChiusura = map[string]string{StatoReso: "sale.returned", StatoRimborsata: "sale.refunded", StatoAnnullata: "sale.annulled"}

// ripulito è String.trim/1 su un testo: nil se manca o se resta vuoto.
func ripulito(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimFunc(*p, unicode.IsSpace)
	if t == "" {
		return nil
	}
	return &t
}

// cambioDiChiusura è close_changeset/2 sulla vendita con la data di vendita dataVendita: lo stato, la data e il motivo
// ripulito da scrivere, o il rifiuto. data e motivo nil: il campo non è arrivato come testo.
func cambioDiChiusura(stato string, data, motivo *string, dataVendita string) (string, string, error) {
	errori := map[string][]string{}
	aggiungi := func(k, msg string) { errori[k] = append(errori[k], msg) }
	if !contiene(StatiChiusi(), stato) {
		aggiungi(chiaveStatoChiusura, MsgNonValido)
	}
	var giorno string
	switch {
	case data == nil || vuoto(*data):
		aggiungi(chiaveDataChiusura, MsgObbligatorio)
	default:
		iso, _, ok := leggiData(*data)
		if !ok {
			aggiungi(chiaveDataChiusura, MsgNonValido)
		} else {
			giorno = iso
		}
	}
	m := ripulito(motivo)
	switch {
	case m == nil:
		aggiungi(chiaveMotivoChiusura, MsgObbligatorio)
	case uniseg.GraphemeClusterCount(*m) > motivoChiusuraMax:
		aggiungi(chiaveMotivoChiusura, MsgTroppoLungo(motivoChiusuraMax))
	}
	// validate_closed_on: le date ISO dell'anno 1 in su si confrontano come testo; una data di un anno zero o negativo
	// (leggiData la scrive con «0000» o con il «-» davanti) viene prima di qualunque data di vendita, come Date.before?/2.
	if giorno != "" && giorno < dataVendita {
		aggiungi(chiaveDataChiusura, MsgPrimaDellaVendita)
	}
	if len(errori) > 0 {
		return "", "", &ChiusuraRifiutata{Errori: errori}
	}
	return giorno, *m, nil
}

// Chiudi è close_sale/6 per la vendita emessa id: lo stato chiuso dato (StatoReso, StatoRimborsata o StatoAnnullata), la
// data e il motivo del modulo (nil: non arrivati come testo). ErrVenditaNonTrovata, ErrNonEmessa, *ChiusuraRifiutata o
// l'errore del database (anche la riga d'audit che non si scrive): in tutti i casi niente cambia.
func (v *Vendite) Chiudi(ctx context.Context, id int64, stato string, data, motivo *string, c audit.Contesto) error {
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	attuale, s, err := leggiPerScrivere(ctx, tx, id)
	if err != nil {
		return err
	}
	if attuale != StatoEmessa {
		return ErrNonEmessa
	}
	giorno, m, err := cambioDiChiusura(stato, data, motivo, s.DataVendita)
	if err != nil {
		return err
	}
	if err := scriviChiusura(ctx, tx, id, stato, giorno, m, v.adesso()); err != nil {
		return err
	}
	if err := v.reg.Scrivi(ctx, tx, c, azioneChiusura[stato], "sale", id, "ok",
		map[string]any{"document": CodiceDocumento(s.Anno, s.Numero), "closed_on": giorno, "reason": m}); err != nil {
		return err
	}
	return tx.Commit()
}

// scriviChiusura è repo.update/1 del changeset della chiusura, con la guardia: la vendita id prende lo stato chiuso, la
// data, il motivo e aggiornato_il solo se è ancora emessa e fuori dal cestino; altrimenti ErrNonEmessa.
func scriviChiusura(ctx context.Context, tx *sql.Tx, id int64, stato, giorno, motivo, adesso string) error {
	r, err := tx.ExecContext(ctx, `UPDATE vendite SET stato = ?, data_chiusura = ?, motivo_chiusura = ?, aggiornato_il = ?
		WHERE id = ? AND stato = ? AND cancellata_il IS NULL`, stato, giorno, motivo, adesso, id, StatoEmessa)
	if err != nil {
		return err
	}
	if k, err := r.RowsAffected(); err != nil || k != 1 {
		return errors.Join(ErrNonEmessa, err)
	}
	return nil
}

// Riapri è reopen_sale/3 per la vendita chiusa id con il motivo dato (nil: non arrivato come testo). ErrMotivoRiapertura
// (prima di toccare il database), ErrNonChiusa (non chiusa, non c'è o nel cestino) o l'errore del database (anche la riga
// d'audit che non si scrive): in tutti i casi niente cambia.
func (v *Vendite) Riapri(ctx context.Context, id int64, motivo *string, c audit.Contesto) error {
	m := ripulito(motivo)
	if m == nil {
		return ErrMotivoRiapertura
	}
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	args := []any{StatoEmessa, v.adesso(), id}
	for _, x := range StatiChiusi() {
		args = append(args, x)
	}
	// La guardia è l'unica autorità (closed/1): nessuna lettura prima, così due riaperture insieme non possono trovare
	// tutte e due la vendita chiusa.
	r, err := tx.ExecContext(ctx, `UPDATE vendite SET stato = ?, data_chiusura = NULL, motivo_chiusura = NULL, aggiornato_il = ?
		WHERE id = ? AND stato IN (?`+strings.Repeat(", ?", len(args)-4)+`) AND cancellata_il IS NULL`, args...)
	if err != nil {
		return err
	}
	if k, err := r.RowsAffected(); err != nil || k != 1 {
		return errors.Join(ErrNonChiusa, err)
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.reopened", "sale", id, "ok", map[string]any{"reason": *m}); err != nil {
		return err
	}
	return tx.Commit()
}
