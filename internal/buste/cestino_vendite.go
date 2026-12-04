package buste

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il cestino delle vendite, prima parte (slice 158, T4.12; VEN-18 spostamento, pagina e ripristino), come
// Trash.discard(:sale, …), Trash.restore(:sale, …), discarded(:sale) e Trash.owner_only?(:sale) dello standalone a
// go-baseline, con l'evento trash di SalesLive per la regola dello stato. Il cestino resta qui (scelta tecnica 5 del piano
// T4.12): questo pacchetto non importa internal/vendite, quindi lo stato «bozza» è scritto qui con il nome dello standalone.
//   - SpostaVenditaNelCestino: la sola scrittura condizionata `WHERE id = ? AND cancellata_il IS NULL AND stato <> 'draft'`
//     decide, nella stessa transazione della riga sale.trashed (risorsa "sale", senza dati, come write_transaction/6). Lo
//     standalone guarda lo stato nell'evento (socket.assigns.sale.status != "draft"), su una lettura che può essere vecchia;
//     qui la guardia è nella scrittura, quindi una bozza non va mai nel cestino, nemmeno se è tornata bozza nel frattempo
//     (non può: nessuna azione riporta un'emessa a bozza). Se la scrittura non prende la riga, una lettura nella stessa
//     transazione dice se è una bozza (ErrVenditaInBozza: l'evento risponde owner_denied/1) o no (ErrVenditaNonCestinabile:
//     che non c'è, già nel cestino o un id non positivo, lo stesso rifiuto, come {:error, :not_found}). Un errore qualsiasi
//     (anche dell'audit) lascia la vendita dov'era. Revisioni, sigilli, foto e revoche non si toccano (trigger della 0009 e
//     della 0027); il link pubblico smette di aprire perché ogni lettura delle vendite ha il filtro del cestino.
//   - Il ruolo (solo il titolare, owner_only?(:sale)) lo decide la rotta;
//   - venditeNelCestino è discarded(:sale): l'etichetta è la descrizione dell'articolo (label), il dettaglio il nome
//     dell'acquirente (detail), lo stato com'è salvato; in più anno e numero del documento, che la pagina mette davanti
//     all'etichetta (D-137). Mai il token né la sua impronta;
//   - il ripristino è RipristinaDalCestino (cestino_pagina.go) con sqlRipristinoVendita: tocca solo cancellata_il e
//     aggiornato_il, la riga sale.restored nella stessa transazione;
//   - l'eliminazione definitiva di una vendita è della slice 159: la famiglia non è eliminabile (Eliminabile), la pagina non
//     disegna il pulsante e la rotta non c'è; il motore della 139 la rifiuta comunque (ErrNienteDaEliminare).

// FamigliaVendite sono le vendite (:sale).
const FamigliaVendite FamigliaCestino = "sale"

// StatoVenditaBozza è lo stato «draft» delle vendite (Sale.statuses/0): una bozza ha la sua eliminazione e non va nel
// cestino. È esportata solo per il test che la lega a vendite.StatoBozza (TestStatoBozzaUgualeNeiDuePacchetti in
// internal/web: buste non importa vendite).
const StatoVenditaBozza = "draft"

// azioneVenditaCestinata è la riga d'audit dello spostamento di una vendita ("#{family}.#{verb}").
const azioneVenditaCestinata = "sale.trashed"

var (
	// ErrVenditaNonCestinabile è il rifiuto dello spostamento: una vendita che non c'è, già nel cestino o un id non
	// positivo ({:error, :not_found}).
	ErrVenditaNonCestinabile = errors.New("buste: vendita non spostata nel cestino")
	// ErrVenditaInBozza è lo spostamento di una bozza, che lo standalone rifiuta come owner_denied/1.
	ErrVenditaInBozza = errors.New("buste: una bozza non va nel cestino")
)

// sqlCestinaVendita è la scrittura dello spostamento (Trash.discard/4 con la guardia dello stato dell'evento trash).
const sqlCestinaVendita = `UPDATE vendite SET cancellata_il = ?1, aggiornato_il = ?1
	WHERE id = ?2 AND cancellata_il IS NULL AND stato <> '` + StatoVenditaBozza + `'`

// sqlRipristinoVendita è la scrittura del ripristino di una vendita (Trash.restore/4 con la guardia not is_nil(deleted_at)).
const sqlRipristinoVendita = `UPDATE vendite SET cancellata_il = NULL, aggiornato_il = ?1 WHERE id = ?2 AND cancellata_il IS NOT NULL`

// SpostaVenditaNelCestino è Trash.discard(:sale, id, contesto) dopo la regola dello stato dell'evento trash.
// ErrVenditaNonCestinabile o ErrVenditaInBozza per i rifiuti; ogni errore non scrive niente.
func (b *Buste) SpostaVenditaNelCestino(ctx context.Context, id int64, c audit.Contesto) error {
	if id < 1 {
		return ErrVenditaNonCestinabile
	}
	_, ora := b.adesso()
	tx, err := b.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	res, err := tx.ExecContext(ctx, sqlCestinaVendita, ora, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return rifiutoCestinoVendita(ctx, tx, id)
	}
	if err := b.reg.Scrivi(ctx, tx, c, azioneVenditaCestinata, string(FamigliaVendite), id, "ok", nil); err != nil {
		return err
	}
	if err := b.provaPrimaDelCommit(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// rifiutoCestinoVendita dice perché la scrittura non ha preso la vendita id: una bozza fuori dal cestino è
// ErrVenditaInBozza, tutto il resto ErrVenditaNonCestinabile.
func rifiutoCestinoVendita(ctx context.Context, tx *sql.Tx, id int64) error {
	var stato string
	err := tx.QueryRowContext(ctx, `SELECT stato FROM vendite WHERE id = ? AND cancellata_il IS NULL`, id).Scan(&stato)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrVenditaNonCestinabile
	case err != nil:
		return err
	case stato == StatoVenditaBozza:
		return ErrVenditaInBozza
	}
	// Una vendita fuori dal cestino e non in bozza la scrittura l'avrebbe presa: non succede nella stessa transazione.
	return ErrVenditaNonCestinabile
}

// venditeNelCestino è discarded(:sale): le vendite nel cestino, con la descrizione dell'articolo, il nome
// dell'acquirente, lo stato e il numero del documento.
func (b *Buste) venditeNelCestino(ctx context.Context) ([]VoceCestino, error) {
	rr, err := b.d.Lettura.QueryContext(ctx, `SELECT id, anno_documento, numero_documento, descrizione, acquirente_nome, stato,
		cancellata_il FROM vendite WHERE cancellata_il IS NOT NULL ORDER BY cancellata_il DESC, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rr.Close() }()
	var out []VoceCestino
	for rr.Next() {
		var (
			v      VoceCestino
			quando string
		)
		if err := rr.Scan(&v.ID, &v.AnnoDocumento, &v.NumeroDocumento, &v.Etichetta, &v.Dettaglio, &v.Stato, &quando); err != nil {
			return nil, err
		}
		if v.CancellataIl, err = time.Parse(db.FormatoIstante, quando); err != nil {
			return nil, err
		}
		v.Famiglia = FamigliaVendite
		out = append(out, v)
	}
	return out, rr.Err()
}
