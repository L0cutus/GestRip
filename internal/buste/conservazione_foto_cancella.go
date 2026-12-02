package buste

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// La conservazione delle foto, la cancellazione dopo i mesi della soglia (slice 142, T4.11; RIP-S-55 parte
// «cancellazione», OPS-17), come PhotoRetention.run/1 dello standalone a go-baseline
// (lib/gestrip_standalone/photo_retention.ex) per l'azione :delete. La compressione (:compress) è della 143, i file
// orfani della 144: qui una foto che ha l'età della compressione ma non quella della cancellazione non si tocca.
// Irreversibile: ogni dubbio è un «no».
//
// L'ordine:
//  1. fuori da transazioni e lucchetti, i blocchi che saltano il giro senza errore (il giorno vale fatto, si riprova
//     il giorno dopo): l'orologio del negozio andato avanti rispetto all'evento d'audit più recente (D-110, come la
//     scadenza dei dettati) e il blocco dopo l'import senza un backup verificato (D-55, D-110); poi le soglie
//     (LeggiConservazioneFotoPerCancellare): con la chiave della cancellazione salvata e rovinata non si cancella
//     niente e il registro attività riceve un avviso (D-130, più severo dello standalone);
//  2. le foto candidate (photo_candidates/0): buste chiuse (consegnata, annullata, chiusa), fuori dal cestino, con
//     l'orologio della conservazione (conservazione_iniziata_il, retention_started_at); la riapertura lo azzera
//     (riapertura.go), quindi una busta riaperta non c'è. Dell'età conta il giorno del negozio: la data d'inizio più i
//     mesi (il giorno che non c'è nel mese di arrivo è l'ultimo del mese: 29 febbraio + 12 mesi = 28 febbraio) deve
//     essere arrivata (old_enough?/3, add_months/2). Il giorno di riferimento è il minimo fra adesso e l'evento d'audit
//     più recente (D-110 punto 3): un orologio avanti di meno del margine non anticipa niente;
//  3. la prova del backup, una volta per giro (verify_after/1, che lo standalone chiama per ogni foto con lo stesso
//     risultato): db.ProvaBackupDopo con la soglia più bassa fra le candidate. La soglia di una foto è il più tardo fra
//     l'ultima modifica della foto, quella della busta, l'inizio della conservazione (require_fresh_proof/3, latest/1)
//     e, se il database viene da un import, l'import (D-128, come l'eliminazione definitiva). Senza prova il giro è un
//     errore (si riprova al giro dopo, come run_retention/3); una foto con la soglia non prima della cattura ferma il
//     giro (:stale_backup), le foto già cancellate restano cancellate;
//  4. per ogni foto, nell'ordine dell'id: i lucchetti dei media (media.Pulizia.ConLucchettiESvuota, l'ordine del giro e
//     del backup) e una transazione immediata che ricontrolla tutto (delete_transaction/3, current/1): la foto c'è
//     ancora, della stessa busta e con lo stesso file; la busta ancora chiusa, fuori dal cestino, con l'età; le soglie
//     rilette (non rovinate); l'orologio; la soglia del backup riletta e la prova ancora valida (ProvaBackup.AncoraValida).
//     Poi via la riga, il file in coda (media.Accoda), repair.photo_retention_deleted. Dopo il commit, con i lucchetti
//     ancora presi, la coda si svuota (drain_after/3): un suo errore non disfa la cancellazione.
//
// Le firme della consegna, le foto delle vendite e i documenti non si toccano: il giro guarda solo foto_buste. Un file
// usato anche da un'altra riga (un'altra busta, una vendita) resta finché qualcuno lo usa (la coda, referenced?/1).

// Le righe d'audit della conservazione delle foto. L'attore è quello dei lavori di conservazione («retention»).
const (
	// azioneFotoConservataCancellata è la riga di ogni foto cancellata (repair.photo_retention_deleted).
	azioneFotoConservataCancellata = "repair.photo_retention_deleted"
	// AzioneCancellazioneFotoSospesa è l'avviso della D-130 (solo Go): la chiave della cancellazione salvata è rovinata
	// e il giro non cancella niente. La pagina /audit la mostra con MsgCancellazioneFotoSospesa (coordinatore, MEDIO
	// della revisione della 142).
	AzioneCancellazioneFotoSospesa = "photo_retention.deletion_skipped"
)

// MsgCancellazioneFotoSospesa è il testo dell'avviso della D-130 nel registro attività (nei dati della riga e nella
// colonna «Azione» di /audit). Lo standalone non ha il caso: testo approvato da Stefano (D-130, dubbio 1 della 142).
const MsgCancellazioneFotoSospesa = "Conservazione delle foto: il valore salvato di «Elimina dopo (mesi)» non è valido, " +
	"quindi oggi nessuna foto è stata cancellata. Apri Impostazioni → Foto e salva di nuovo."

// sqlFotoDaConservare sono le foto candidate (photo_candidates/0), in ordine di id: buste chiuse, fuori dal cestino, con
// l'orologio della conservazione.
const sqlFotoDaConservare = `SELECT f.id, f.busta_id, f.chiave, f.aggiornato_il, b.aggiornato_il, b.conservazione_iniziata_il
	FROM foto_buste f JOIN buste b ON b.id = f.busta_id
	WHERE b.cancellata_il IS NULL AND b.stato IN ` + statiChiusiSQL + ` AND b.conservazione_iniziata_il IS NOT NULL
	ORDER BY f.id`

// sqlFotoConservataAdesso rilegge la foto e la sua busta nella transazione (current/1): la busta fuori dal cestino.
const sqlFotoConservataAdesso = `SELECT f.busta_id, f.posizione, f.chiave, f.byte, f.aggiornato_il,
	b.stato, b.aggiornato_il, b.conservazione_iniziata_il
	FROM foto_buste f JOIN buste b ON b.id = f.busta_id
	WHERE f.id = ? AND b.cancellata_il IS NULL`

// fotoConservata è una foto come la vede il giro: gli istanti come sono scritti nel database.
type fotoConservata struct {
	id, busta int64
	chiave    string
	// aggiornataFoto, aggiornataBusta e iniziata: foto_buste.aggiornato_il, buste.aggiornato_il e
	// buste.conservazione_iniziata_il.
	aggiornataFoto, aggiornataBusta, iniziata time.Time
}

// LeggiConservazioneFotoPerCancellare è LeggiConservazioneFoto (le soglie come le legge lo standalone, e come le mostra
// la pagina) più il segnale della D-130: rovinata dice che la chiave della cancellazione è salvata ma le soglie non la
// leggono com'è scritta (non un intero, fuori da 1–120, o la coppia non valida che fa tornare tutte e due le basi).
// Allora la cancellazione non si fa. La chiave non salvata non è rovinata: vale la base (24) e si cancella.
func LeggiConservazioneFotoPerCancellare(ctx context.Context, q lettore) (c ConservazioneFoto, rovinata bool, err error) {
	if c, err = LeggiConservazioneFoto(ctx, q); err != nil {
		return ConservazioneFoto{}, false, err
	}
	v, salvata, err := leggiImpostazione(ctx, q, ChiaveMesiEliminaFoto)
	if err != nil {
		return ConservazioneFoto{}, false, err
	}
	if !salvata {
		return c, false, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < MesiFotoMin || n > MesiFotoMax {
		return c, true, nil
	}
	// La coppia: la compressione com'è letta da sola (la sua base se è rovinata o non salvata) deve stare sotto.
	comprimi, err := mesiFotoDa(ctx, q, ChiaveMesiComprimiFoto, MesiComprimiFotoBase)
	if err != nil {
		return ConservazioneFoto{}, false, err
	}
	if n <= comprimi || n != c.EliminaDopo {
		return c, true, nil
	}
	return c, false, nil
}

// aggiungiMesi è add_months/2: la data più mesi; il giorno che non c'è nel mese di arrivo diventa l'ultimo del mese.
func aggiungiMesi(d clock.Data, mesi int64) clock.Data {
	indice := int64(d.Anno)*12 + int64(d.Mese) - 1 + mesi
	anno, mese := int(indice/12), time.Month(indice%12+1)
	giorno := d.Giorno
	if ultimo := time.Date(anno, mese+1, 0, 12, 0, 0, 0, time.UTC).Day(); giorno > ultimo {
		giorno = ultimo
	}
	return clock.Data{Anno: anno, Mese: mese, Giorno: giorno}
}

// abbastanzaVecchia è old_enough?/3: il giorno del negozio dell'inizio più mesi è arrivato al giorno di riferimento.
func abbastanzaVecchia(iniziata, riferimento time.Time, mesi int64) bool {
	return aggiungiMesi(clock.DataDi(iniziata), mesi).Sub(clock.DataDi(riferimento)) <= 0
}

// riferimentoConservazione è il giorno di riferimento dell'età (D-110): ok false se l'orologio del negozio è andato
// avanti oltre audit.MargineOrologio rispetto all'evento d'audit più recente (le righe di questo lavoro non contano);
// altrimenti il minimo fra adesso e quell'evento (D-110 punto 3).
func riferimentoConservazione(ctx context.Context, q db.Interrogatore, adesso time.Time) (time.Time, bool, error) {
	recente, avanti, err := audit.OrologioAvanti(ctx, q, adesso, azioneFotoConservataCancellata, AzioneCancellazioneFotoSospesa)
	if err != nil || avanti {
		return time.Time{}, false, err
	}
	if !recente.IsZero() && recente.Before(adesso) {
		return recente, true, nil
	}
	return adesso, true, nil
}

// sogliaFoto è latest/1 della foto (l'ultima modifica della foto e della busta, l'inizio della conservazione) e
// dell'import (D-128): il backup che la cancella va catturato strettamente dopo.
func sogliaFoto(f fotoConservata, importato time.Time) time.Time {
	s := f.aggiornataFoto
	for _, t := range []time.Time{f.aggiornataBusta, f.iniziata, importato} {
		if t.After(s) {
			s = t
		}
	}
	return s
}

// istanteImport è db.IstanteImport con lo zero se il database non viene da un import; un errore è un «no».
func istanteImport(ctx context.Context, q db.Interrogatore) (time.Time, error) {
	t, ok, err := db.IstanteImport(ctx, q)
	if err != nil {
		return time.Time{}, errors.Join(ErrBackupNonVerificabile, err)
	}
	if !ok {
		return time.Time{}, nil
	}
	return t, nil
}

// leggiIstanti legge gli istanti scritti nell'ordine dei puntatori; uno illeggibile è un errore.
func leggiIstanti(scritti []string, in ...*time.Time) error {
	for i, s := range scritti {
		t, err := time.Parse(db.FormatoIstante, s)
		if err != nil {
			return fmt.Errorf("buste: conservazione delle foto: istante illeggibile: %w", err)
		}
		*in[i] = t
	}
	return nil
}

// fotoDaCancellare sono le candidate che hanno l'età della cancellazione al giorno riferimento.
func (b *Buste) fotoDaCancellare(ctx context.Context, riferimento time.Time, mesi int64) ([]fotoConservata, error) {
	rr, err := b.d.Lettura.QueryContext(ctx, sqlFotoDaConservare)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rr.Close() }()
	var v []fotoConservata
	for rr.Next() {
		var (
			f                   fotoConservata
			foto, busta, inizio string
		)
		if err := rr.Scan(&f.id, &f.busta, &f.chiave, &foto, &busta, &inizio); err != nil {
			return nil, err
		}
		if err := leggiIstanti([]string{foto, busta, inizio}, &f.aggiornataFoto, &f.aggiornataBusta, &f.iniziata); err != nil {
			return nil, err
		}
		if abbastanzaVecchia(f.iniziata, riferimento, mesi) {
			v = append(v, f)
		}
	}
	return v, rr.Err()
}

// GiroConservazioneFoto è PhotoRetention.run/1 per la cancellazione (vedi il commento in cima al file): dice quante foto
// ha cancellato. nil senza foto cancellate vuol dire che il giro è finito anche se saltato (orologio avanti, blocco dopo
// l'import, chiave rovinata, niente da cancellare): la pulizia segna il giorno. Un errore (nessun backup buono, una foto
// più recente del backup, un guasto) lascia il giorno da rifare; le foto già cancellate in questo giro restano
// cancellate.
//
// L'errore è sempre un *ErroreConservazioneFoto, con il genere per il registro della pulizia (mai il testo).
func (b *Buste) GiroConservazioneFoto(ctx context.Context) (int64, error) {
	n, err := b.giroConservazioneFoto(ctx)
	if err != nil {
		return n, &ErroreConservazioneFoto{genere: genereConservazione(err), err: err}
	}
	return n, nil
}

// ErroreConservazioneFoto è un errore del giro della conservazione delle foto con il suo genere (Genere), che la pulizia
// scrive nel registro al posto del testo: niente percorsi né chiavi.
type ErroreConservazioneFoto struct {
	genere string
	err    error
}

func (e *ErroreConservazioneFoto) Error() string { return e.err.Error() }
func (e *ErroreConservazioneFoto) Unwrap() error { return e.err }

// Genere è il tipo dell'errore per il registro: senza_backup, backup_precedente, backup_non_verificabile, coda_media,
// database.
func (e *ErroreConservazioneFoto) Genere() string { return e.genere }

func genereConservazione(err error) string {
	switch {
	case errors.Is(err, ErrSenzaCodaMedia):
		return "coda_media"
	case errors.Is(err, ErrSenzaBackupVerificato):
		return "senza_backup"
	case errors.Is(err, ErrBackupPrecedente):
		return "backup_precedente"
	case errors.Is(err, ErrBackupNonVerificabile):
		return "backup_non_verificabile"
	}
	return "database"
}

func (b *Buste) giroConservazioneFoto(ctx context.Context) (int64, error) {
	if b.pulizia == nil || (b.archivio != nil && b.archivio != b.pulizia.Archivio()) {
		return 0, ErrSenzaCodaMedia
	}
	adesso, _ := b.adesso()
	riferimento, ok, err := riferimentoConservazione(ctx, b.d.Lettura, adesso)
	if err != nil || !ok {
		return 0, err
	}
	// Il ricontrollo dell'archivio del backup dopo un import può leggere qualche GB: prima di tutto il resto.
	if err := db.PreparaBloccoImport(ctx, b.d.Lettura); err != nil {
		return 0, err
	}
	if bloccata, err := db.BloccatoDopoImport(ctx, b.d.Lettura); err != nil || bloccata {
		return 0, err
	}
	soglie, rovinata, err := LeggiConservazioneFotoPerCancellare(ctx, b.d.Lettura)
	if err != nil {
		return 0, err
	}
	if rovinata {
		return 0, b.reg.Registra(ctx, audit.Contesto{Attore: attoreScadenza}, AzioneCancellazioneFotoSospesa, "photo_retention", "config",
			"skipped", map[string]any{"reason": "invalid_delete_after_months", "message": MsgCancellazioneFotoSospesa})
	}
	candidate, err := b.fotoDaCancellare(ctx, riferimento, soglie.EliminaDopo)
	if err != nil || len(candidate) == 0 {
		return 0, err
	}
	importato, err := istanteImport(ctx, b.d.Lettura)
	if err != nil {
		return 0, err
	}
	minima := sogliaFoto(candidate[0], importato)
	for _, f := range candidate[1:] {
		if s := sogliaFoto(f, importato); s.Before(minima) {
			minima = s
		}
	}
	// Fuori da transazioni e lucchetti: rilegge tutto l'archivio, una volta per giro.
	prova, esito, err := db.ProvaBackupDopo(ctx, b.d.Lettura, minima)
	if err := rifiutoProva(esito, err); err != nil {
		return 0, err
	}
	var cancellate int64
	for _, f := range candidate {
		if !prova.CatturatoIl.After(sogliaFoto(f, importato)) {
			return cancellate, fmt.Errorf("%w: foto %d", ErrBackupPrecedente, f.id)
		}
		if b.primaDellaFotoConservata != nil {
			b.primaDellaFotoConservata(f.id)
		}
		var fatta bool
		_, err := b.pulizia.ConLucchettiESvuota(ctx, func() error {
			var err error
			fatta, err = b.cancellaFotoConservata(ctx, f, prova)
			return err
		})
		if err != nil {
			return cancellate, err
		}
		if fatta {
			cancellate++
		}
	}
	return cancellate, nil
}

// cancellaFotoConservata è delete_transaction/3: ricontrolla e cancella una foto, tutto o niente. fatta false (senza
// errore) è :skipped: la foto o la busta sono cambiate e non hanno più l'età, o le soglie sono rovinate, o l'orologio
// è andato avanti. Un backup che non vale più per la foto è un errore (:stale_backup) che ferma il giro.
func (b *Buste) cancellaFotoConservata(ctx context.Context, f fotoConservata, prova db.ProvaBackup) (fatta bool, _ error) {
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
	soglie, rovinata, err := LeggiConservazioneFotoPerCancellare(ctx, tx)
	if err != nil || rovinata {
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
		Scan(&ora.busta, &posizione, &ora.chiave, &byteFoto, &foto, &stato, &busta, &iniziata)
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
	if !abbastanzaVecchia(ora.iniziata, riferimento, soglie.EliminaDopo) {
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
	res, err := tx.ExecContext(ctx, `DELETE FROM foto_buste WHERE id = ? AND busta_id = ? AND chiave = ?`, f.id, f.busta, f.chiave)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	if err := media.Accoda(ctx, tx, []string{f.chiave}, adesso); err != nil {
		return false, err
	}
	dati := map[string]any{
		"photo_id":              f.id,
		"position":              posizione,
		"status":                stato,
		"retention_started_at":  iniziata.String,
		"compress_after_months": soglie.ComprimiDopo,
		"delete_after_months":   soglie.EliminaDopo,
		"previous_storage_key":  f.chiave,
		"byte_size":             byteFoto,
		"backup_sha256":         prova.SHA256,
		"backup_captured_at":    prova.CatturatoIl.UTC().Format(db.FormatoIstante),
	}
	if err := b.reg.Scrivi(ctx, tx, audit.Contesto{Attore: attoreScadenza}, azioneFotoConservataCancellata, "repair", f.busta, "ok", dati); err != nil {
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
