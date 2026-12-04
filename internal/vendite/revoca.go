package vendite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/rivo/uniseg"
)

// La revoca del link di una revisione (slice 155, VEN-26 parte interna; risposta G del piano T4.12), come
// OnlineSales.revoke_public_access/3 e SaleRevisionRevocation.changeset/2 dello standalone a go-baseline:
//   - la revisione deve essere della vendita mostrata (SalesLive la cerca fra le revisioni della pagina) e la vendita fuori
//     dal cestino (Multi.run(:revision) con repo.get(Sale, …) sotto il filtro di prepare_query/3: «a sale in the trash has
//     every link closed already»); altrimenti ErrRevocaNonConsentita, prima di guardare il motivo;
//   - il motivo: String.trim/1, obbligatorio, da 1 a 2000 grafemi (validate_required e validate_length); altrimenti
//     ErrMotivoRevoca;
//   - una revoca per revisione (unique_constraint(:sale_revision_id)): la seconda è ErrGiaRevocata. L'INSERT ha le guardie
//     (revisione della vendita, vendita fuori dal cestino, nessuna revoca già scritta) e deve prendere una riga;
//   - la riga d'audit sale.public_access_revoked sulla risorsa sale_revision con l'id della revisione e nessun dato, come lo
//     standalone (Audit.insert/5 senza metadata): mai il token né la sua impronta;
//   - lo stato della vendita non conta (lo standalone non lo guarda): si revoca una revisione di un'emessa o di una chiusa;
//     una bozza non ha revisioni.
// Tutto in una transazione di scrittura (BEGIN IMMEDIATE, una sola connessione): se la riga d'audit non si scrive, la
// revoca non resta; di due revoche insieme della stessa revisione ne riesce una sola. La revoca non si annulla e le
// revisioni, le foto e i sigilli non si toccano (i trigger della 0009 e della 0027).

// Gli errori della revoca.
var (
	// ErrRevocaNonConsentita: la revisione non è della vendita, non c'è, o la vendita non c'è o è nel cestino (:not_found).
	ErrRevocaNonConsentita = errors.New("vendite: revoca non consentita")
	// ErrMotivoRevoca: il motivo manca, è di soli spazi o supera i 2000 grafemi (il changeset della revoca).
	ErrMotivoRevoca = errors.New("vendite: motivo della revoca non valido")
	// ErrGiaRevocata: il link della revisione è già revocato (unique_constraint(:sale_revision_id)).
	ErrGiaRevocata = errors.New("vendite: link già revocato")
)

// motivoRevocaMax è validate_length(:reason, max: 2_000) di SaleRevisionRevocation.changeset/2.
const motivoRevocaMax = 2000

// motivoDiRevoca è il motivo ripulito di SaleRevisionRevocation.changeset/2, o ErrMotivoRevoca (nil: non arrivato come testo).
func motivoDiRevoca(p *string) (string, error) {
	m := ripulito(p)
	if m == nil || uniseg.GraphemeClusterCount(*m) > motivoRevocaMax {
		return "", ErrMotivoRevoca
	}
	return *m, nil
}

// Revoca è revoke_public_access/3 per la revisione revisione della vendita vendita, con il motivo (nil: non arrivato come
// testo). ErrRevocaNonConsentita, ErrMotivoRevoca, ErrGiaRevocata o l'errore del database (anche la riga d'audit che non si
// scrive): in tutti i casi niente cambia.
func (v *Vendite) Revoca(ctx context.Context, vendita, revisione int64, motivo *string, c audit.Contesto) error {
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	var n int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM revisioni_vendite r JOIN vendite v ON v.id = r.vendita_id
		WHERE r.id = ? AND r.vendita_id = ? AND v.cancellata_il IS NULL`, revisione, vendita).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return ErrRevocaNonConsentita
	}
	m, err := motivoDiRevoca(motivo)
	if err != nil {
		return err
	}
	if err := scriviRevoca(ctx, tx, vendita, revisione, m, v.adesso()); err != nil {
		return err
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.public_access_revoked", "sale_revision", revisione, "ok", nil); err != nil {
		return err
	}
	return tx.Commit()
}

// scriviRevoca è il Multi.insert(:revocation) con le guardie: la revoca della revisione con il motivo e l'ora, solo se la
// revisione è della vendita, la vendita è fuori dal cestino e il link non è già revocato. Nessuna riga: ErrGiaRevocata se
// la revoca c'è già, altrimenti ErrRevocaNonConsentita.
func scriviRevoca(ctx context.Context, tx *sql.Tx, vendita, revisione int64, motivo, adesso string) error {
	r, err := tx.ExecContext(ctx, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il)
		SELECT r.id, ?, ? FROM revisioni_vendite r JOIN vendite v ON v.id = r.vendita_id
		WHERE r.id = ? AND r.vendita_id = ? AND v.cancellata_il IS NULL
		AND NOT EXISTS (SELECT 1 FROM revoche_revisioni_vendite k WHERE k.revisione_vendita_id = r.id)`,
		motivo, adesso, revisione, vendita)
	if err != nil {
		return err
	}
	k, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if k == 1 {
		return nil
	}
	var gia int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM revoche_revisioni_vendite WHERE revisione_vendita_id = ?`,
		revisione).Scan(&gia); err != nil {
		return err
	}
	if gia > 0 {
		return ErrGiaRevocata
	}
	return ErrRevocaNonConsentita
}
