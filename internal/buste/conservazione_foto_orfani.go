package buste

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// I file orfani (slice 144, T4.11; RIP-S-55 parte «orfani», RIP-S-57, RIP-S-32), come orphan_candidates/0,
// process_orphans/4 e queue_orphan/3 di PhotoRetention.run/1 dello standalone a go-baseline
// (lib/gestrip_standalone/photo_retention.ex). Un orfano è un file dell'archivio che nessuna riga usa (media.Riferimenti,
// referenced?/1) e che non è già in coda (deletion_pending?/1): il file di una foto tolta dalla scheda (RIP-S-32: la
// rimozione toglie solo la riga), il file nuovo di una compressione la cui transazione è saltata (143), un caricamento la
// cui riga non si è scritta. Va in coda (media.Accoda) solo con un backup verificato catturato dopo il file; la coda lo
// toglie poi solo se nessuna riga lo usa (cancellaUna). Irreversibile: ogni dubbio è un «no».
//
// L'ordine, dentro il giro della conservazione (GiroConservazioneFoto):
//  1. le candidate si scelgono **prima** delle foto (orphan_candidates/0 prima di process_photos/5): un file nuovo della
//     compressione di questo giro non è fra loro, e i file delle foto cancellate o compresse ora sono già in coda;
//  2. dopo le foto (se il giro delle foto è finito senza errore), la prova del backup: quella delle foto se c'è,
//     altrimenti db.ProvaBackupDopo con la soglia più bassa fra le candidate. La soglia di un file è
//     media.Oggetto.SogliaBackup (il più tardo fra mtime e ctime, più un secondo, al secondo intero per eccesso:
//     più severa dello standalone, che guarda solo mtime) e, se il database viene da un import, l'import (D-128, D-55);
//  3. per ogni candidata, nell'ordine del nome: una soglia non prima della cattura ferma il giro (:stale_backup); poi i
//     lucchetti dei media (media.Pulizia.ConLucchettiESvuota: le cancellazioni, poi l'archivio, che i caricamenti
//     tengono dal salvataggio del file alla riga scritta) e, come queue_orphan/3, il file letto con la sua impronta
//     (read_object/1: un file guasto ferma il giro) e ancora lo stesso (same_object?/1, altrimenti saltato); poi una
//     transazione immediata che ricontrolla tutto: l'orologio (D-110), la chiave della cancellazione non rovinata
//     (D-130, dubbio 1), nessuna riga lo usa, non è in coda, lo stesso file, la soglia riletta con l'import, la prova
//     ancora valida (AncoraValida). Poi media.Accoda e media.orphan_queued, nella stessa transazione; dopo il commit la
//     coda si svuota con i lucchetti ancora presi.
//
// Il margine per un caricamento in corso è quello dello standalone: il lucchetto dell'archivio (il file e la sua riga si
// scrivono tenendolo, e la transazione dell'orfano lo tiene) e il backup, che deve essere catturato dopo il file. Un file
// appena caricato è sempre più recente dell'ultimo backup: non va in coda, e ferma il giro fino al backup dopo.

// azioneOrfanoInCoda è la riga di ogni file orfano messo in coda (media.orphan_queued dello standalone).
const azioneOrfanoInCoda = "media.orphan_queued"

// ErrArchivioOrfani è l'archivio dei media che non si legge per la raccolta degli orfani (:storage_failed,
// :corrupt_object dello standalone): la cartella non si elenca, o il file di una candidata non si legge o non ha la sua
// impronta. Ferma il giro (come lo standalone); niente va in coda.
var ErrArchivioOrfani = errors.New("buste: conservazione delle foto: archivio dei media non leggibile per i file orfani")

// candidateOrfane è orphan_candidates/0: gli oggetti dell'archivio della pulizia, in ordine di nome, che nessuna riga usa
// e che non sono in coda.
func (b *Buste) candidateOrfane(ctx context.Context) ([]media.Oggetto, error) {
	oggetti, err := b.pulizia.Archivio().Oggetti()
	if err != nil {
		return nil, errors.Join(ErrArchivioOrfani, err)
	}
	if len(oggetti) == 0 {
		return nil, nil
	}
	usate, err := media.UsateOInCoda(ctx, b.d.Lettura)
	if err != nil {
		return nil, err
	}
	var v []media.Oggetto
	for _, o := range oggetti {
		if !usate[o.Chiave] {
			v = append(v, o)
		}
	}
	return v, nil
}

// sogliaOrfano è la soglia del backup di un file orfano: la sua (media.Oggetto.SogliaBackup) e l'import (D-128).
func sogliaOrfano(o media.Oggetto, importato time.Time) time.Time {
	s := o.SogliaBackup()
	if importato.After(s) {
		return importato
	}
	return s
}

// orfaniInCoda è process_orphans/4: mette in coda le candidate, nell'ordine; dice quante. prova è quella delle foto di
// questo giro (nil: nessuna, la si chiede qui). mancanti è il conto della D-135: un file sparito lo aumenta, e quello che
// supera la soglia ferma il giro (*archivioMancante) al posto del suo avviso.
func (b *Buste) orfaniInCoda(ctx context.Context, candidate []media.Oggetto, prova *db.ProvaBackup, mancanti *contoMancanti) (int64, error) {
	if len(candidate) == 0 {
		return 0, nil
	}
	importato, err := istanteImport(ctx, b.d.Lettura)
	if err != nil {
		return 0, err
	}
	if prova == nil {
		minima := sogliaOrfano(candidate[0], importato)
		for _, o := range candidate[1:] {
			if s := sogliaOrfano(o, importato); s.Before(minima) {
				minima = s
			}
		}
		// Fuori da transazioni e lucchetti: rilegge tutto l'archivio del backup.
		p, esito, err := db.ProvaBackupDopo(ctx, b.d.Lettura, minima)
		if err := rifiutoProva(esito, err); err != nil {
			return 0, err
		}
		prova = &p
	}
	var n int64
	for _, o := range candidate {
		if !prova.CatturatoIl.After(sogliaOrfano(o, importato)) {
			return n, fmt.Errorf("%w: file orfano più recente del backup", ErrBackupPrecedente)
		}
		if b.primaDellOrfano != nil {
			b.primaDellOrfano(o.Chiave)
		}
		var fatto bool
		_, err := b.pulizia.ConLucchettiESvuota(ctx, func() error {
			var err error
			fatto, err = b.accodaOrfano(ctx, o, *prova)
			return err
		})
		// D-134: il file rovinato o sparito si salta con un avviso (fuori dai lucchetti) e il giro va avanti.
		var s *saltata
		if errors.As(err, &s) && s.motivo == media.GuastoMancante && mancanti.aggiungi(o.Chiave) {
			return n, mancanti.fermo()
		}
		if errors.As(err, &s) {
			err = b.avvisaSaltata(ctx, AzioneOrfanoSaltato, "media_object", o.Chiave, 0, map[string]any{
				"reason": s.motivo, "message": MsgOrfanoSaltato})
		}
		if err != nil {
			return n, err
		}
		if fatto {
			n++
		}
	}
	return n, nil
}

// accodaOrfano è queue_orphan/3, con i lucchetti dei media già presi: fatto false senza errore è :skipped (il file è
// cambiato, o una riga lo usa, o è già in coda, o l'orologio è andato avanti).
func (b *Buste) accodaOrfano(ctx context.Context, o media.Oggetto, prova db.ProvaBackup) (fatto bool, _ error) {
	a := b.pulizia.Archivio()
	if _, err := a.Leggi(o.Chiave); err != nil {
		// D-134: il file rovinato o sparito (lui solo, non la cartella né il disco) si salta.
		if motivo, ok := a.GuastoDelFile(o.Chiave); ok {
			return false, &saltata{motivo: motivo}
		}
		return false, errors.Join(ErrArchivioOrfani, err)
	}
	if ora, ok := a.Oggetto(o.Chiave); !ok || !ora.Stesso(o) {
		return false, nil
	}
	tx, err := b.d.Scrittura.BeginTx(ctx, nil) // immediate (_txlock del DSN)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	adesso, _ := b.adesso()
	if _, ok, err := riferimentoConservazione(ctx, tx, adesso); err != nil || !ok {
		return false, err
	}
	if _, rovinata, err := LeggiConservazioneFotoPerCancellare(ctx, tx); err != nil || rovinata {
		return false, err
	}
	usata, err := media.Usata(ctx, tx, o.Chiave)
	if err != nil || usata {
		return false, err
	}
	inCoda, err := media.InCoda(ctx, tx, o.Chiave)
	if err != nil || inCoda {
		return false, err
	}
	if ora, ok := a.Oggetto(o.Chiave); !ok || !ora.Stesso(o) {
		return false, nil
	}
	importato, err := istanteImport(ctx, tx)
	if err != nil {
		return false, err
	}
	soglia := sogliaOrfano(o, importato)
	if !prova.CatturatoIl.After(soglia) {
		return false, fmt.Errorf("%w: file orfano più recente del backup", ErrBackupPrecedente)
	}
	if err := prova.AncoraValida(ctx, tx, soglia); err != nil {
		return false, errors.Join(ErrBackupNonVerificabile, err)
	}
	if err := media.Accoda(ctx, tx, []string{o.Chiave}, adesso); err != nil {
		return false, err
	}
	dati := map[string]any{
		"byte_size":          o.Byte,
		"modified_at":        o.Modificato.Truncate(time.Second).Add(time.Second - time.Microsecond).Format(db.FormatoIstante),
		"backup_sha256":      prova.SHA256,
		"backup_captured_at": prova.CatturatoIl.UTC().Format(db.FormatoIstante),
	}
	if err := b.reg.Scrivi(ctx, tx, audit.Contesto{Attore: attoreScadenza}, azioneOrfanoInCoda, "media_object", o.Chiave, "ok", dati); err != nil {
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
