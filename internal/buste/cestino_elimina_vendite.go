package buste

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// L'eliminazione definitiva di una vendita dal cestino (slice 159, T4.12; VEN-18 «eliminazione definitiva», D-138), come
// purge_dependents(:sale) e purge_orphan_parent(:sale) dello standalone a go-baseline (trash.ex), dentro il motore della
// 139 (cestino_elimina.go): la stessa finestra, la stessa prova del backup verificato dopo il cestinamento (fuori dalla
// transazione e riletta dentro), gli stessi lucchetti dei media, gli stessi errori e messaggi. Qui solo il punto 3, le
// cancellazioni nella transazione che ha già ricontrollato tutto (cancellaVendita):
//  1. le chiavi dei media: le foto della bozza e quelle delle revisioni (sqlChiaviMediaVendita);
//  2. il **permesso temporaneo** (permessi_eliminazione_definitiva, migrazione 0028): una riga ('sale', id) che fa
//     passare i trigger di cancellazione di revisioni, foto delle revisioni, sigilli e revoche **di questa vendita
//     soltanto**. Esiste solo dentro questa transazione: si scrive qui, si toglie qui prima della vendita, e un errore
//     qualsiasi la porta via con il rollback. Prima di andare avanti la tabella dei permessi deve essere vuota
//     (nessun permesso di nessuna vendita): un avanzo, che non può esserci, ferma l'eliminazione invece di restare
//     (D-157; la pagina ha il messaggio del guasto, il registro una riga fissa);
//  3. ogni tabella figlia (figlieVendita): revoche, foto delle revisioni, sigilli (finché le revisioni ci sono, perché i
//     loro trigger cercano la vendita passando dalla revisione), le revisioni, le foto della bozza;
//  4. la vendita, con la guardia sulla data del cestino. Nessun genitore orfano (purge_orphan_parent(:sale) non fa
//     niente: una vendita non ha un cliente in anagrafica).
//
// Le revisioni si cancellano dalla più recente: prima quelle che nessun'altra nomina come precedente (la chiave esterna
// revisione_precedente_id è RESTRICT, controllata riga per riga), poi le altre, finché non ne resta nessuna. Lo standalone
// invece stacca il legame con un UPDATE (e per questo apre anche il trigger delle modifiche); qui il permesso apre solo
// le DELETE (migrazione 0028, **D-157**: le modifiche e le riscritture restano chiuse). Una revisione che resta (un legame da un'altra vendita, un giro) ferma tutto.
//
// Restano, come nello standalone: le righe d'audit della vendita (D-14) e il contatore dell'anno
// (sequenze_documenti_cortesia): il numero V-AAAA-NNNN di una vendita eliminata non si riusa mai (risposta E del piano).

// cosaFigliaVendita è come si trovano le righe di una tabella figlia della vendita.
type cosaFigliaVendita int

const (
	// perRevisione: le righe nominano una revisione della vendita (revisione_vendita_id).
	perRevisione cosaFigliaVendita = iota
	// revisioni: le revisioni della vendita, dalla più recente (cancellaRevisioni).
	revisioni
	// perVendita: le righe nominano la vendita (vendita_id).
	perVendita
)

// figliaVendita è una colonna dello schema che nomina una vendita o una sua revisione con una chiave esterna.
type figliaVendita struct {
	tabella, colonna string
	cosa             cosaFigliaVendita
}

// figlieVendita sono **tutte** le colonne dello schema con una chiave esterna verso vendite o revisioni_vendite (tranne il
// legame fra le revisioni, che va via con le revisioni), nell'ordine in cui si cancellano: quelle delle revisioni
// finché le revisioni ci sono. È l'ordine di purge_dependents(:sale). Una tabella nuova con un riferimento a una vendita
// o a una revisione va aggiunta qui: TestFiglieVenditaCopronoLoSchema legge lo schema delle migrazioni e fallisce per
// ogni chiave esterna (e ogni colonna con un nome da vendita) che non è qui né fra le escluse con il perché.
var figlieVendita = []figliaVendita{
	{"revoche_revisioni_vendite", "revisione_vendita_id", perRevisione}, // sale_revision_revocations
	{"foto_revisioni_vendite", "revisione_vendita_id", perRevisione},    // sale_revision_photos
	{"sigilli_revisioni_vendite", "revisione_vendita_id", perRevisione}, // sale_revision_seals
	{"revisioni_vendite", "vendita_id", revisioni},                      // sale_revisions
	{"foto_vendite", "vendita_id", perVendita},                          // sale_photos (la bozza)
}

// sqlVenditaDaEliminare legge la data del cestino della vendita, anche nel cestino (eligible_row/3 e il ricontrollo di
// purge_transaction/6, con with_discarded); 0 al posto del cliente, che una vendita non ha.
const sqlVenditaDaEliminare = `SELECT cancellata_il, 0 FROM vendite WHERE id = ?`

// sqlChiaviMediaVendita sono gli oggetti dell'archivio che la vendita usa: le foto della bozza e quelle delle sue
// revisioni (purge_dependents(:sale)). Si cancellano solo quando nessun'altra riga li usa (la coda).
const sqlChiaviMediaVendita = `SELECT chiave FROM foto_vendite WHERE vendita_id = ?1
	UNION SELECT f.chiave FROM foto_revisioni_vendite f JOIN revisioni_vendite r ON r.id = f.revisione_vendita_id
	WHERE r.vendita_id = ?1
	ORDER BY 1`

// Il permesso temporaneo (migrazione 0028).
const (
	sqlScriviPermesso = `INSERT INTO permessi_eliminazione_definitiva (famiglia, id_risorsa) VALUES ('sale', ?)`
	sqlTogliPermesso  = `DELETE FROM permessi_eliminazione_definitiva WHERE famiglia = 'sale' AND id_risorsa = ?`
	sqlContaPermessi  = `SELECT count(*) FROM permessi_eliminazione_definitiva`
)

// sqlRevisioniFoglie cancella le revisioni della vendita che nessun'altra revisione nomina come precedente.
const sqlRevisioniFoglie = `DELETE FROM revisioni_vendite WHERE vendita_id = ?1 AND id NOT IN
	(SELECT revisione_precedente_id FROM revisioni_vendite WHERE revisione_precedente_id IS NOT NULL)`

// sqlContaRevisioni conta le revisioni della vendita rimaste dopo la cancellazione.
const sqlContaRevisioni = `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`

// sqlEliminaVendita toglie la vendita solo se è ancora nel cestino con la stessa data.
const sqlEliminaVendita = `DELETE FROM vendite WHERE id = ?1 AND cancellata_il = ?2`

// ErrPermessoRimasto: nella tabella dei permessi temporanei c'è una riga che non è di questa eliminazione (o la sua non
// si è tolta). Non può succedere (ogni permesso vive in una transazione immediata): se succede, l'eliminazione non va
// avanti e non lascia niente (D-157).
var ErrPermessoRimasto = errors.New("buste: permesso di eliminazione definitiva fuori dalla sua transazione")

// errRevisioniLegate: dopo la cancellazione dalla più recente resta una revisione della vendita (un legame da un'altra
// vendita o un giro, che lo schema non vieta ma nessun codice scrive). Un guasto: niente si cancella.
var errRevisioniLegate = errors.New("buste: revisioni della vendita ancora legate dopo la cancellazione")

// leggiVenditaNelCestino è la vendita id con la data del cestino; ok è false se non c'è o non è nel cestino.
func leggiVenditaNelCestino(ctx context.Context, q lettore, id int64) (rigaNelCestino, bool, error) {
	return leggiRigaNelCestino(ctx, q, sqlVenditaDaEliminare, id)
}

// cancellaVendita è purge_dependents(:sale) più la vendita (vedi il commento in cima al file). Nessun cliente da
// togliere: clienteEliminato è sempre false.
// provaDopoIlPermesso, solo nei test (nil altrimenti), gira nella transazione subito dopo la scrittura del permesso: la
// prova guarda da un'altra connessione che il permesso non si vede mai fuori (revisione B3). Lo impostano solo test non
// paralleli.
var provaDopoIlPermesso func(tx *sql.Tx) error

func cancellaVendita(ctx context.Context, tx *sql.Tx, id int64, prima rigaNelCestino) (chiavi []string, _ bool, _ error) {
	chiavi, err := chiaviMedia(ctx, tx, sqlChiaviMediaVendita, id)
	if err != nil {
		return nil, false, err
	}
	if err := permessiVuoti(ctx, tx); err != nil {
		return nil, false, err
	}
	if _, err := tx.ExecContext(ctx, sqlScriviPermesso, id); err != nil {
		return nil, false, fmt.Errorf("buste: permesso di eliminazione: %w", err)
	}
	if provaDopoIlPermesso != nil {
		if err := provaDopoIlPermesso(tx); err != nil {
			return nil, false, err
		}
	}
	for _, f := range figlieVendita {
		var err error
		switch f.cosa {
		case perRevisione:
			_, err = tx.ExecContext(ctx, "DELETE FROM "+f.tabella+" WHERE "+f.colonna+
				" IN (SELECT id FROM revisioni_vendite WHERE vendita_id = ?)", id)
		case revisioni:
			err = cancellaRevisioni(ctx, tx, id)
		default:
			_, err = tx.ExecContext(ctx, "DELETE FROM "+f.tabella+" WHERE "+f.colonna+" = ?", id)
		}
		if err != nil {
			return nil, false, fmt.Errorf("buste: eliminazione, %s: %w", f.tabella, err)
		}
	}
	res, err := tx.ExecContext(ctx, sqlTogliPermesso, id)
	if err != nil {
		return nil, false, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return nil, false, errors.Join(ErrPermessoRimasto, err)
	}
	if err := permessiVuoti(ctx, tx); err != nil {
		return nil, false, err
	}
	if err := eliminaUnaRiga(ctx, tx, sqlEliminaVendita, id, prima.cancellata); err != nil {
		return nil, false, err
	}
	return chiavi, false, nil
}

// permessiVuoti vuole la tabella dei permessi temporanei vuota (ErrPermessoRimasto altrimenti).
func permessiVuoti(ctx context.Context, tx *sql.Tx) error {
	var n int
	if err := tx.QueryRowContext(ctx, sqlContaPermessi).Scan(&n); err != nil {
		return err
	}
	if n != 0 {
		return ErrPermessoRimasto
	}
	return nil
}

// cancellaRevisioni cancella le revisioni della vendita dalla più recente: a ogni giro quelle che nessun'altra nomina
// come precedente, finché un giro non ne toglie più. Ne deve restare nessuna (errRevisioniLegate).
func cancellaRevisioni(ctx context.Context, tx *sql.Tx, id int64) error {
	for {
		res, err := tx.ExecContext(ctx, sqlRevisioniFoglie, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
	}
	var resto int
	if err := tx.QueryRowContext(ctx, sqlContaRevisioni, id).Scan(&resto); err != nil {
		return err
	}
	if resto != 0 {
		return errRevisioniLegate
	}
	return nil
}
