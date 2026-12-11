package emergenza

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// La ricevuta della riga come dati (slice 186, EME-15), come EmergencyDocuments.load_entry/2, receipt_filename/1 e le
// righe di testa di receipt_html/3 dello standalone a go-baseline (shop_name/1, address_line/1, fiscal_line/1). Il PDF
// lo impagina internal/stampe (RicevutaEmergenza).

// Il testo fisso della ricevuta. **L'intestazione sta solo qui** (TitoloRicevuta): è oggetto di una domanda al
// commercialista, e un cambio deve essere di una riga (con il suo test, TestTitoloRicevuta). Lo standalone la scrive in
// grassetto con l'emoji davanti, «📋 Documento commerciale d'emergenza»: il Go la scrive senza (D-174).
const (
	// TitoloRicevuta è l'intestazione del riquadro, in grassetto.
	TitoloRicevuta = "Documento commerciale d'emergenza"
	// AvvisoRicevuta è il resto del riquadro, subito dopo il titolo.
	AvvisoRicevuta = " — emesso ai sensi del Provv. AdE 28/10/2016, art. 2 c. 6. Il registratore telematico è temporaneamente " +
		"non disponibile. I corrispettivi verranno trasmessi a chiusura evento."
	// PiedeRicevuta è il piè della ricevuta.
	PiedeRicevuta = "Documento non fiscale. La ricevuta fiscale definitiva verrà trasmessa all'Agenzia delle Entrate alla " +
		"riapertura del registratore telematico."
)

// ErrRigaNonTrovata: la riga con quell'id non c'è in quell'evento (anche quando c'è in un altro, o l'evento non c'è).
var ErrRigaNonTrovata = errors.New("emergenza: riga non trovata nell'evento")

// NegozioDocumenti sono i campi del profilo del negozio che i documenti del registro stampano (get_shop_profile/0); i
// campi sono nil quando la colonna è NULL e restano com'è scritti: chi li stampa decide cosa vale come assente.
type NegozioDocumenti struct {
	Nome                                        string
	Indirizzo, Citta, PartitaIVA, CodiceFiscale *string
}

// RicevutaLetta è ciò che la ricevuta stampa, da una sola lettura: la riga, il suo evento e il profilo del negozio (nil
// se il negozio non ne ha uno).
type RicevutaLetta struct {
	Evento  EventoSalvato
	Riga    RigaSalvata
	Negozio *NegozioDocumenti
}

// Ricevuta è load_entry/2 per due id già letti, in una transazione di sola lettura: la riga si cerca **con** l'evento,
// quindi la riga di un altro evento non si trova (ErrRigaNonTrovata), poi l'evento per l'intestazione e il profilo.
func (r *Registro) Ricevuta(ctx context.Context, evento, riga int64) (RicevutaLetta, error) {
	tx, err := r.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RicevutaLetta{}, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	var out RicevutaLetta
	out.Riga, err = leggiRiga(tx.QueryRowContext(ctx, `SELECT `+colonneRiga+`
		FROM righe_emergenza WHERE id = ? AND evento_emergenza_id = ?`, riga, evento))
	if errors.Is(err, sql.ErrNoRows) {
		return RicevutaLetta{}, ErrRigaNonTrovata
	}
	if err != nil {
		return RicevutaLetta{}, err
	}
	if out.Evento, err = leggiEvento(tx.QueryRowContext(ctx, `SELECT `+colonneEvento+` FROM eventi_emergenza WHERE id = ?`,
		evento)); err != nil {
		// La chiave esterna della riga lo vuole: un evento che manca qui è un database guasto, non un rifiuto.
		return RicevutaLetta{}, fmt.Errorf("evento della riga: %w", err)
	}
	if out.Negozio, err = negozioDocumenti(ctx, tx); err != nil {
		return RicevutaLetta{}, err
	}
	return out, nil
}

// negozioDocumenti è get_shop_profile/0 nella transazione dei documenti: nil se il negozio non ha un profilo.
func negozioDocumenti(ctx context.Context, tx *sql.Tx) (*NegozioDocumenti, error) {
	var n NegozioDocumenti
	switch err := tx.QueryRowContext(ctx, `SELECT nome, indirizzo, citta, partita_iva, codice_fiscale FROM profilo_negozio
		WHERE ambito = 'default'`).Scan(&n.Nome, &n.Indirizzo, &n.Citta, &n.PartitaIVA, &n.CodiceFiscale); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &n, nil
}

// NomeRicevuta è receipt_filename/1: «ricevuta-em-AAAA-NNNN.pdf», il numero con gli zeri fino a 4 cifre.
func NomeRicevuta(anno int, numero int64) string {
	return fmt.Sprintf("ricevuta-em-%d-%04d.pdf", anno, numero)
}

func pieno(p *string) bool { return p != nil && *p != "" }

// NomeNegozioDocumenti è shop_name/1: il nome del negozio, «Negozio» senza profilo o con il nome vuoto.
func NomeNegozioDocumenti(n *NegozioDocumenti) string {
	if n == nil || n.Nome == "" {
		return "Negozio"
	}
	return n.Nome
}

// RigaIndirizzoDocumenti è address_line/1: «via - città» (la città solo se non è vuota), "" senza la via: la città da
// sola non si stampa.
func RigaIndirizzoDocumenti(n *NegozioDocumenti) string {
	if n == nil || !pieno(n.Indirizzo) {
		return ""
	}
	if pieno(n.Citta) {
		return *n.Indirizzo + " - " + *n.Citta
	}
	return *n.Indirizzo
}

// RigaFiscaleRicevuta è fiscal_line/1 della ricevuta: «P.IVA <p.iva> · C.F. <c.f.>», con la partita IVA al posto del
// codice fiscale che manca o è vuoto; "" senza la partita IVA (il riepilogo stampa solo la P.IVA: slice 187).
func RigaFiscaleRicevuta(n *NegozioDocumenti) string {
	if n == nil || !pieno(n.PartitaIVA) {
		return ""
	}
	cf := *n.PartitaIVA
	if pieno(n.CodiceFiscale) {
		cf = *n.CodiceFiscale
	}
	return "P.IVA " + *n.PartitaIVA + " · C.F. " + cf
}
