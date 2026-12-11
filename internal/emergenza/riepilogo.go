package emergenza

import (
	"context"
	"database/sql"
	"strconv"
)

// Il riepilogo dell'evento come dati (slice 187, EME-16), come EmergencyDocuments.load/1, summary_filename/1 e i testi
// di summary_html/3 dello standalone a go-baseline (vat_line/1, closing/1, total/2). Il PDF lo impagina internal/stampe
// (RiepilogoEmergenza). La stessa lettura servirà al pacchetto della 188 (riepilogo e CSV dagli stessi dati).

// PiedeRiepilogo è il piè del riepilogo (.foot di summary_html/3, con gli a capo del sorgente HTML fusi in spazi).
const PiedeRiepilogo = "Documento riepilogativo dei corrispettivi registrati durante il fermo del registratore telematico. " +
	"Da trasmettere all'AdE alla riapertura del RT (Procedure di emergenza — Fatture e Corrispettivi)."

// RiepilogoLetto è ciò che il riepilogo stampa, da una sola lettura: l'evento, le sue righe per numero (storni compresi)
// e il profilo del negozio (nil se il negozio non ne ha uno).
type RiepilogoLetto struct {
	Evento  EventoSalvato
	Righe   []RigaSalvata
	Negozio *NegozioDocumenti
}

// Riepilogo è load/1 per un id già letto, in una transazione di sola lettura: evento, righe (come Evento) e profilo.
// Un evento che non c'è è ErrEventoNonTrovato; aperto o chiuso, il riepilogo c'è.
func (r *Registro) Riepilogo(ctx context.Context, id int64) (RiepilogoLetto, error) {
	tx, err := r.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RiepilogoLetto{}, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	var out RiepilogoLetto
	if out.Evento, out.Righe, err = eventoConRighe(ctx, tx, id); err != nil {
		return RiepilogoLetto{}, err
	}
	if out.Negozio, err = negozioDocumenti(ctx, tx); err != nil {
		return RiepilogoLetto{}, err
	}
	return out, nil
}

// NomeRiepilogo è summary_filename/1: «riepilogo-evento-<id>.pdf».
func NomeRiepilogo(evento int64) string {
	return "riepilogo-evento-" + strconv.FormatInt(evento, 10) + ".pdf"
}

// TitoloRiepilogo è l'h1 del riepilogo: «<negozio> — Riepilogo evento emergenza» (shop_name/1).
func TitoloRiepilogo(n *NegozioDocumenti) string {
	return NomeNegozioDocumenti(n) + " — Riepilogo evento emergenza"
}

// RigaPartitaIVARiepilogo è vat_line/1: «P.IVA <p.iva>», "" senza la partita IVA; il riepilogo non stampa mai il C.F.
func RigaPartitaIVARiepilogo(n *NegozioDocumenti) string {
	if n == nil || !pieno(n.PartitaIVA) {
		return ""
	}
	return "P.IVA " + *n.PartitaIVA
}

// FineRiepilogo è closing/1: la chiusura a Roma, «(aperto)» per l'evento aperto.
func FineRiepilogo(e EventoSalvato) string {
	if e.Fine == nil {
		return "(aperto)"
	}
	return Timbro(*e.Fine)
}

// TotaleImporto è amount(total(…)) dei TOTALI: la somma dei centesimi (storni negativi compresi) con il punto e due
// decimali, in math/big perché in Elixir la somma non ha limite (scelta tecnica 6 del piano T4.14).
func TotaleImporto(valori []int64) string { return totale(valori, ".") }
