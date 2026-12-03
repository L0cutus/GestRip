package buste

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/media"
)

// La conservazione delle foto, la compressione dopo i mesi della soglia (slice 143, T4.11; RIP-S-55 parte
// «compressione»), come PhotoRetention.run/1 dello standalone a go-baseline per l'azione :compress
// (mutate_photo(:compress), compress_transaction/3, MediaStore.compress_object/1). Il giro è quello della cancellazione
// (conservazione_foto_cancella.go): stesse candidate, stessi blocchi, stessa prova del backup, stesso ordine; qui c'è
// solo quello che si fa di una foto da comprimere:
//  1. fuori da lucchetti e transazioni: il file letto dall'archivio (con la sua impronta) e ricodificato dal processo
//     delle immagini (CompressoreFoto: imaging.Lavoratore, il figlio con i limiti di memoria e CPU), stesso formato, lato
//     lungo 1280 px, senza metadati. Se il risultato non è più piccolo si tiene la foto com'è (compress_object/1): la riga
//     si segna compressa lo stesso, e il file non cambia;
//  2. con i lucchetti dei media (media.Pulizia.ConLucchettiESvuota, come la cancellazione): prima il file nuovo nell'archivio
//     (store_while_locked/1), poi la transazione immediata che ricontrolla tutto (compress_transaction/3: la foto ancora
//     lì con la stessa busta e lo stesso file, non compressa; la busta chiusa, fuori dal cestino, con l'età della
//     compressione e non quella della cancellazione; le soglie rilette; l'orologio; il backup ancora valido) e aggiorna la
//     riga (chiave, impronta, byte, compressa_il e aggiornato_il all'ora del giro), mette in coda il file vecchio
//     (media.Accoda) e scrive repair.photo_compressed. Dopo il commit la coda si svuota: il file vecchio va via se
//     nessun'altra riga lo usa.
//
// Una foto cambiata nel frattempo è saltata senza errore (:skipped); il file nuovo già scritto resta senza riga, come
// nello standalone: lo raccoglie il giro dei file orfani (144). Un errore della lettura, del processo delle immagini o del
// salvataggio ferma il giro (:compression_failed, :storage_failed) e il giro dopo riprova. La foto originale non si tocca
// mai prima del commit, e il suo file va via solo dalla coda.

// azioneFotoConservataCompressa è la riga di ogni foto compressa (repair.photo_compressed).
const azioneFotoConservataCompressa = "repair.photo_compressed"

// ErrCompressioneFoto è una compressione non riuscita (:compression_failed, :storage_failed dello standalone): il file
// della foto non si legge o è guasto, il processo delle immagini la rifiuta o non ce la fa adesso, il risultato non è dello
// stesso formato, o il file nuovo non si salva. Ferma il giro; niente è cambiato nel database.
var ErrCompressioneFoto = errors.New("buste: compressione della foto non riuscita")

// CompressoreFoto ricodifica una foto salvata per la conservazione (imaging.Lavoratore.Comprimi, o la funzione nel
// processo nei test).
type CompressoreFoto interface {
	Comprimi(ctx context.Context, in []byte) ([]byte, error)
}

// ConCompressoreFoto dà alle buste il compressore delle foto della conservazione (slice 143). Senza, il giro della
// conservazione non comprime niente e cancella soltanto.
func (b *Buste) ConCompressoreFoto(c CompressoreFoto) *Buste {
	b.compressore = c
	return b
}

// comprimiFotoConservata è mutate_photo(:compress): comprime la foto fuori dai lucchetti, poi con i lucchetti salva il
// file nuovo e aggiorna la riga. fatta false senza errore: la foto è cambiata nel frattempo (:skipped).
func (b *Buste) comprimiFotoConservata(ctx context.Context, f fotoConservata, prova db.ProvaBackup) (fatta bool, _ error) {
	a := b.pulizia.Archivio()
	prima, err := a.Leggi(f.chiave)
	if err != nil {
		// D-134: il file che manca o è rovinato (lui solo, non la cartella né il disco) si salta.
		if motivo, ok := a.GuastoDelFile(f.chiave); ok {
			return false, &saltata{motivo: motivo}
		}
		return false, fmt.Errorf("%w: foto %d: %w", ErrCompressioneFoto, f.id, err)
	}
	dopo, err := b.compressore.Comprimi(ctx, prima)
	if err != nil {
		if e := ctx.Err(); e != nil {
			return false, e
		}
		// D-134: la foto rifiutata dal processo delle immagini si salta; il figlio che non parte o non ce la fa adesso
		// (imaging.ErrRisorse) no.
		if errors.Is(err, imaging.ErrImmagine) {
			return false, &saltata{motivo: motivoImmagineRifiutata}
		}
		return false, fmt.Errorf("%w: foto %d: %w", ErrCompressioneFoto, f.id, err)
	}
	// Stesso formato (la riga tiene il suo tipo e il suo nome): un risultato di un altro tipo non si salva. Lo standalone
	// si fida dello script; qui è una guardia in più contro una foto rovinata dalla ricodifica. Una foto salvata che non è
	// di un formato riconosciuto si salta (D-134); un risultato di un altro formato è un errore del processo delle immagini,
	// non della foto, e ferma il giro.
	t := media.TipoImmagine(prima)
	if t == media.TipoIgnoto {
		return false, &saltata{motivo: motivoImmagineRifiutata}
	}
	if media.TipoImmagine(dopo) != t {
		return false, fmt.Errorf("%w: foto %d: formato diverso", ErrCompressioneFoto, f.id)
	}
	if len(dopo) >= len(prima) {
		dopo = prima // tenuta solo se più piccola (compress_object/1)
	}
	_, err = b.pulizia.ConLucchettiESvuota(ctx, func() error {
		nuova, err := a.SalvaConLucchetto(dopo)
		if err != nil {
			return fmt.Errorf("%w: foto %d: %w", ErrCompressioneFoto, f.id, err)
		}
		fatta, err = b.comprimiFotoTx(ctx, f, nuova, dopo, prova)
		return err
	})
	return fatta, err
}

// comprimiFotoTx è compress_transaction/3: ricontrolla e aggiorna la riga della foto, tutto o niente.
func (b *Buste) comprimiFotoTx(ctx context.Context, f fotoConservata, nuova string, dopo []byte, prova db.ProvaBackup) (bool, error) {
	tx, err := b.d.Scrittura.BeginTx(ctx, nil) // immediate (_txlock del DSN)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	adesso, _ := b.adesso()
	riferimento, ok, err := riferimentoConservazione(ctx, tx, adesso)
	if err != nil || !ok {
		return false, err
	}
	soglie, s, _, err := b.leggiSogliePerGiro(ctx, tx)
	if err != nil {
		return false, err
	}
	var (
		ora                 fotoConservata
		posizione, byteFoto int64
		stato               string
		foto, busta         string
		iniziata            sql.NullString
	)
	err = tx.QueryRowContext(ctx, sqlFotoConservataAdesso, f.id).
		Scan(&ora.busta, &posizione, &ora.chiave, &byteFoto, &foto, &ora.compressa, &stato, &busta, &iniziata)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if ora.busta != f.busta || ora.chiave != f.chiave || !iniziata.Valid || !slices.Contains(statiChiusi, stato) {
		return false, nil
	}
	if err := leggiIstanti([]string{foto, busta, iniziata.String}, &ora.aggiornataFoto, &ora.aggiornataBusta, &ora.iniziata); err != nil {
		return false, err
	}
	if azioneConservazione(ora.iniziata, riferimento, ora.compressa, s) != azioneComprimi {
		return false, nil
	}
	importato, err := istanteImport(ctx, tx)
	if err != nil {
		return false, err
	}
	soglia := sogliaFoto(ora, importato)
	if !prova.CatturatoIl.After(soglia) {
		return false, fmt.Errorf("%w: foto %d cambiata dopo il backup", ErrBackupPrecedente, f.id)
	}
	if err := prova.AncoraValida(ctx, tx, soglia); err != nil {
		return false, errors.Join(ErrBackupNonVerificabile, err)
	}
	h := sha256.Sum256(dopo) // nuova è la sua forma esadecimale (SalvaConLucchetto)
	ts := adesso.UTC().Format(db.FormatoIstante)
	res, err := tx.ExecContext(ctx, `UPDATE foto_buste SET chiave = ?, sha256 = ?, byte = ?, compressa_il = ?, aggiornato_il = ?
		WHERE id = ? AND busta_id = ? AND chiave = ? AND compressa_il IS NULL`, nuova, h[:], len(dopo), ts, ts, f.id, f.busta, f.chiave)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	if nuova != f.chiave {
		if err := media.Accoda(ctx, tx, []string{f.chiave}, adesso); err != nil {
			return false, err
		}
	}
	dati := map[string]any{
		"photo_id":              f.id,
		"position":              posizione,
		"status":                stato,
		"retention_started_at":  iniziata.String,
		"compress_after_months": s.comprimiDopo,
		"delete_after_months":   soglie.EliminaDopo,
		"previous_storage_key":  f.chiave,
		"from_bytes":            byteFoto,
		"to_bytes":              len(dopo),
		"new_storage_key":       nuova,
		"backup_sha256":         prova.SHA256,
		"backup_captured_at":    prova.CatturatoIl.UTC().Format(db.FormatoIstante),
	}
	if err := b.reg.Scrivi(ctx, tx, audit.Contesto{Attore: attoreScadenza}, azioneFotoConservataCompressa, "repair", f.busta, "ok", dati); err != nil {
		return false, err
	}
	if err := b.provaPrimaDelCommit(tx); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
