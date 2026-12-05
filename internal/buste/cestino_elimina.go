package buste

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// L'eliminazione definitiva dal cestino, il motore (slice 139, T4.11; RIP-S-53 parte «motore», OPS-17 parte «chi la
// usa», D-11, D-121), come Trash.purge/4 dello standalone a go-baseline (lib/gestrip_standalone/trash.ex); la pagina e la
// rotta sono della 140. Irreversibile: ogni dubbio è un «no», con un errore che dice quale. Dalla slice 159 (T4.12,
// VEN-18) vale anche per le vendite (famiglia "sale", cestino_elimina_vendite.go): lo stesso ordine, le stesse prove e gli
// stessi errori; cambia solo il punto 3 (cosa si cancella), che ogni famiglia porta con sé (famigliaCestino.cancella).
//
// L'ordine, lo stesso dello standalone:
//  1. fuori da transazioni e lucchetti: la conferma, la famiglia, la busta nel cestino, la finestra scaduta (giorni di
//     calendario del negozio, come countdown/3 della 137: oggi − giorno del cestinamento ≥ GiorniCestino), poi la prova
//     del backup (db.ProvaBackupDopo, cioè BackupVerificatoDopo(soglia) con la riga usata): l'ultima verifica
//     riuscita sulla chiavetta, catturata strettamente dopo la soglia (sogliaBackup, D-128: il cestinamento e, se il
//     database viene da un import, anche l'import, D-55), con l'archivio al suo posto e lo SHA-256 ricalcolato
//     leggendo tutto l'archivio (qualche GB: per questo fuori, come verify_after prima della transazione);
//  2. i lucchetti dei media nell'ordine del giro (media.Pulizia.ConLucchettiESvuota: cancellazioni, poi archivio; difetto
//     6a), poi una transazione immediata che **ricontrolla tutto**: la busta ancora nel cestino con la stessa data
//     (un ripristino o un nuovo cestinamento nel frattempo annullano), la finestra riletta (cambiata nel frattempo
//     annulla), la soglia riletta e la riga del registro usata (ProvaBackup.AncoraValida: ancora l'ultima, ancora dopo
//     la soglia, archivio ancora lo stesso file);
//  3. nella transazione, per le buste (cancellaBusta): le chiavi dei media della busta, poi **ogni** tabella figlia (figlieBusta, D-121: anche quelle
//     che lo standalone non ha, e i messaggi in uscita invece del SET NULL dello schema), le righe di emergenza
//     staccate con i loro dati fiscali, la busta (con la guardia sulla data del cestino), il cliente se non ha altre
//     buste (anche nel cestino); per le vendite cancellaVendita (il permesso temporaneo, revoche, foto, sigilli,
//     revisioni e foto della bozza, la vendita). Poi, per tutte, le chiavi in coda (media.Accoda), la riga
//     «<famiglia>.purged» con la data del cestino, la finestra, l'impronta e l'ora di cattura del backup e quante chiavi
//     in coda. Un errore qualsiasi annulla tutto, anche l'audit (e il permesso, che non esce mai dalla transazione);
//  4. dopo il commit, con i lucchetti ancora presi, la coda si svuota (delete_pending_while_locked/0): un suo errore non
//     disfa l'eliminazione e torna in Eliminazione.Svuotamento; la coda la finisce il giro dopo.
//
// Nessuna eliminazione automatica a tempo (domanda C): la chiama solo il titolare (la rotta della 140).

// Gli errori dell'eliminazione: ogni «no» ha il suo, e nessuno cancella niente. MessaggioEliminazione dà il testo dello
// standalone per la pagina (la 140).
var (
	// ErrConfermaEliminazione: manca la conferma (:confirmation_required).
	ErrConfermaEliminazione = errors.New("buste: eliminazione definitiva senza conferma")
	// ErrNienteDaEliminare: famiglia sconosciuta, id non positivo, busta che non c'è o fuori dal cestino (:not_found).
	ErrNienteDaEliminare = errors.New("buste: niente da eliminare nel cestino")
	// ErrFinestraNonScaduta: la finestra del cestino non è ancora passata, anche riletta dentro la transazione
	// (:not_eligible).
	ErrFinestraNonScaduta = errors.New("buste: la finestra del cestino non è ancora scaduta")
	// ErrSenzaBackupVerificato: nessun backup verificato sulla chiavetta nel registro (:missing).
	ErrSenzaBackupVerificato = errors.New("buste: nessun backup verificato sulla chiavetta")
	// ErrBackupPrecedente: l'ultimo backup verificato sulla chiavetta è catturato prima del cestinamento o nello stesso
	// istante (:stale).
	ErrBackupPrecedente = errors.New("buste: l'ultimo backup verificato precede il cestinamento")
	// ErrBackupNonVerificabile: il backup non si può verificare (:unverifiable): archivio sparito o cambiato, registro
	// illeggibile, orologio che non torna, la riga usata non più valida dentro la transazione. La causa è unita
	// (errors.Is con db.ErrArchivioCambiato, db.ErrOrologioBackup, db.ErrProvaCambiata).
	ErrBackupNonVerificabile = errors.New("buste: il backup non è verificabile")
	// ErrCambiataNelFrattempo: fra il controllo e la transazione la busta è stata ripristinata, rimessa nel cestino o
	// eliminata (:changed).
	ErrCambiataNelFrattempo = errors.New("buste: la busta è cambiata durante l'eliminazione")
	// ErrSenzaCodaMedia: le buste non hanno la pulizia dei media (ConPulizia) o ne hanno una con un altro archivio: senza
	// i suoi lucchetti non si elimina.
	ErrSenzaCodaMedia = errors.New("buste: eliminazione definitiva senza la coda dei media")
	// ErrBackupInCorso (D-129, slice 140; lo standalone non ha il caso): un backup tiene il lucchetto delle cancellazioni
	// dei media per tutta l'attesa (AttesaEliminazione). La causa è unita (media.ErrCancellazioniOccupate).
	ErrBackupInCorso = errors.New("buste: eliminazione definitiva ferma per un backup in corso")
	// ErrFileNonValido (D-128 dubbio 4, D-129; lo standalone non ha il caso): una chiave dei media della busta è
	// malformata (dati importati) e media.Accoda la rifiuta: in coda fermerebbe la pulizia per sempre, quindi la busta
	// non si elimina. La causa è unita (media.ErrChiave).
	ErrFileNonValido = errors.New("buste: la busta ha un file dei media con un nome non valido")
)

// AttesaEliminazione è quanto l'eliminazione definitiva aspetta un backup che tiene il lucchetto delle cancellazioni dei
// media prima di rinunciare con ErrBackupInCorso (D-129).
const AttesaEliminazione = 30 * time.Second

// I messaggi dello standalone (trash_live.ex, evento purge).
const (
	MsgFinestraNonScaduta    = "La finestra non è ancora scaduta."
	MsgServeBackupVerificato = "Serve un backup verificato dopo il cestinamento."
	MsgBackupPrecedente      = "Il backup verificato precede il cestinamento."
	MsgBackupNonVerificabile = "Il backup non è verificabile."
)

// I messaggi dei due casi che lo standalone non ha (D-129, Stefano 01/12/2026).
const (
	MsgBackupInCorso = "È in corso un backup: riprova fra qualche minuto."
	MsgFileNonValido = "Questa busta ha un file con un nome non valido e non si può eliminare. Avvisa chi ti segue il programma."
)

// MessaggioEliminazione è il testo che la pagina mostra per un errore dell'eliminazione, come la clausola else
// dell'evento purge di TrashLive: i quattro rifiuti hanno il loro messaggio, più i due della D-129 (backup in corso,
// file con un nome non valido); gli altri ("") nessuno (lo standalone li ignora). Va scelto con errors.Is, nell'ordine,
// perché un errore porta anche la sua causa.
func MessaggioEliminazione(err error) string {
	switch {
	case errors.Is(err, ErrBackupInCorso):
		return MsgBackupInCorso
	case errors.Is(err, ErrFileNonValido):
		return MsgFileNonValido
	case errors.Is(err, ErrFinestraNonScaduta):
		return MsgFinestraNonScaduta
	case errors.Is(err, ErrSenzaBackupVerificato):
		return MsgServeBackupVerificato
	case errors.Is(err, ErrBackupPrecedente):
		return MsgBackupPrecedente
	case errors.Is(err, ErrBackupNonVerificabile):
		return MsgBackupNonVerificabile
	}
	return ""
}

// suffissoEliminata è la fine della riga d'audit dell'eliminazione ("#{family}.purged": repair.purged, sale.purged).
const suffissoEliminata = ".purged"

// cosaFiglia è quello che l'eliminazione fa delle righe di una tabella figlia.
type cosaFiglia int

const (
	// cancellaFiglia: le righe della busta si cancellano.
	cancellaFiglia cosaFiglia = iota
	// staccaFiglia: le righe restano, con il riferimento alla busta a NULL.
	staccaFiglia
)

// figliaBusta è una colonna dello schema che nomina una busta, e cosa ne fa l'eliminazione.
type figliaBusta struct {
	tabella, colonna string
	cosa             cosaFiglia
}

// figlieBusta sono **tutte** le colonne dello schema che nominano una busta con una chiave esterna (D-121), nell'ordine
// in cui si toccano (gli eventi dell'avviso prima dei messaggi in uscita che nominano). Una tabella nuova con un
// riferimento alle buste va aggiunta qui: TestFiglieBustaCopronoLoSchema legge lo schema delle migrazioni e fallisce
// per ogni chiave esterna verso buste (e ogni colonna con «busta» nel nome) che non è qui né fra le escluse con il
// perché. Lo standalone (purge_dependents/2) tocca: foto, eventi di firma, preventivo e avviso, messaggi, solleciti,
// messaggi in uscita, righe di emergenza; il resto è solo del Go (o lì andava via con la chiave esterna).
var figlieBusta = []figliaBusta{
	{"invii_foto", "busta_id", cancellaFiglia},           // solo Go (0015): gli invii delle foto
	{"giri_artigiani", "busta_id", cancellaFiglia},       // solo Go (0019): i giri dagli artigiani
	{"eventi_avviso_pronta", "busta_id", cancellaFiglia}, // ready_notice_events
	{"messaggi_in_uscita", "busta_id", cancellaFiglia},   // outgoing_messages; D-121: non il SET NULL dello schema
	{"messaggi_buste", "busta_id", cancellaFiglia},       // repair_messages
	{"solleciti_artigiani", "busta_id", cancellaFiglia},  // artisan_reminders
	{"eventi_preventivo", "busta_id", cancellaFiglia},    // quote_decision_events
	{"eventi_firma_consegna", "busta_id", cancellaFiglia},
	{"iscrizioni_telegram", "busta_id", cancellaFiglia},  // telegram_subscriptions (nello standalone via con la chiave esterna)
	{"token_telegram", "busta_id", cancellaFiglia},       // telegram_link_tokens (idem)
	{"versioni_stato_buste", "busta_id", cancellaFiglia}, // solo Go: il contatore dei cambi di stato
	{"dettati_addestramento", "busta_id", cancellaFiglia},
	{"foto_buste", "busta_id", cancellaFiglia},    // repair_photos
	{"righe_emergenza", "busta_id", staccaFiglia}, // emergency_entries: i dati fiscali restano (nome, importi)
}

// sqlChiaviMediaBusta sono gli oggetti dell'archivio che la busta usa: le foto, la firma attuale e quelle degli eventi
// di firma (purge_dependents(:repair)). Si cancellano solo quando nessun'altra riga li usa (la coda).
const sqlChiaviMediaBusta = `SELECT chiave FROM foto_buste WHERE busta_id = ?1
	UNION SELECT firma_chiave FROM buste WHERE id = ?1 AND firma_chiave IS NOT NULL
	UNION SELECT chiave FROM eventi_firma_consegna WHERE busta_id = ?1
	ORDER BY 1`

// sqlBustaDaEliminare legge la data del cestino e il cliente della busta, anche nel cestino (eligible_row/3 e il
// ricontrollo di purge_transaction/6, con with_discarded).
const sqlBustaDaEliminare = `SELECT cancellata_il, cliente_id FROM buste WHERE id = ?`

// sqlEliminaBusta toglie la busta solo se è ancora nel cestino con la stessa data.
const sqlEliminaBusta = `DELETE FROM buste WHERE id = ?1 AND cancellata_il = ?2`

// sqlClienteOrfano è purge_orphan_parent(:repair): il cliente va via solo se non ha altre buste, anche nel cestino
// (una busta nel cestino si può ancora ripristinare e vuole il suo cliente).
const sqlClienteOrfano = `DELETE FROM clienti WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM buste WHERE cliente_id = ?1)`

// Eliminazione è l'esito di un'eliminazione riuscita.
type Eliminazione struct {
	ID int64
	// MediaInCoda è quante chiavi dell'archivio sono andate in coda (media_objects_queued).
	MediaInCoda int
	// ClienteEliminato: il cliente non aveva altre buste ed è andato via con lei.
	ClienteEliminato bool
	// Svuotamento è l'errore dello svuotamento della coda dopo il commit (nil se svuotata o in attesa del backup dopo
	// un import): l'eliminazione è fatta lo stesso, la coda la finisce il giro della pulizia.
	Svuotamento error
}

// ConAttesaEliminazione cambia l'attesa massima di un backup in corso (AttesaEliminazione, D-129): solo per i test, che
// non aspettano 30 secondi veri. d ≤ 0 rimette AttesaEliminazione.
func (b *Buste) ConAttesaEliminazione(d time.Duration) *Buste {
	b.attesaEliminazione = d
	return b
}

// attesaPerEliminare è l'attesa massima di un backup in corso: AttesaEliminazione, o quella dei test.
func (b *Buste) attesaPerEliminare() time.Duration {
	if b.attesaEliminazione <= 0 {
		return AttesaEliminazione
	}
	return b.attesaEliminazione
}

// ConPulizia dà alle buste la pulizia dei media (lo stesso archivio di ConFoto): l'eliminazione definitiva ne prende i
// lucchetti e ne svuota la coda. Senza, l'eliminazione rifiuta (ErrSenzaCodaMedia).
func (b *Buste) ConPulizia(p *media.Pulizia) *Buste {
	b.pulizia = p
	return b
}

// rigaNelCestino è la riga da eliminare: la data del cestino com'è scritta e, per una busta, il cliente (0 per una
// vendita, che non ha un genitore: purge_orphan_parent(:sale) non fa niente).
type rigaNelCestino struct {
	cancellata string
	quando     time.Time
	cliente    int64
}

// leggiBustaNelCestino è la busta id con la data del cestino; ok è false se non c'è o non è nel cestino.
func leggiBustaNelCestino(ctx context.Context, q lettore, id int64) (rigaNelCestino, bool, error) {
	return leggiRigaNelCestino(ctx, q, sqlBustaDaEliminare, id)
}

// leggiRigaNelCestino legge con la query q (data del cestino e cliente) la riga id; ok è false se non c'è o non è nel
// cestino.
func leggiRigaNelCestino(ctx context.Context, q lettore, query string, id int64) (rigaNelCestino, bool, error) {
	var (
		v          rigaNelCestino
		cancellata sql.NullString
	)
	err := q.QueryRowContext(ctx, query, id).Scan(&cancellata, &v.cliente)
	if errors.Is(err, sql.ErrNoRows) {
		return rigaNelCestino{}, false, nil
	}
	if err != nil {
		return rigaNelCestino{}, false, err
	}
	if !cancellata.Valid {
		return rigaNelCestino{}, false, nil
	}
	v.cancellata = cancellata.String
	if v.quando, err = time.Parse(db.FormatoIstante, v.cancellata); err != nil {
		return rigaNelCestino{}, false, fmt.Errorf("buste: data del cestino illeggibile: %w", err)
	}
	return v, true, nil
}

// finestraScaduta è eligible?/3: i giorni di calendario del negozio fra il cestinamento e adesso sono almeno la
// finestra. Una data del cestino nel futuro (un orologio tornato indietro) non è mai scaduta.
func finestraScaduta(adesso, cancellata time.Time, finestra int64) bool {
	return int64(clock.DataDi(adesso).Sub(clock.DataDi(cancellata))) >= finestra
}

// rifiutoProva traduce l'esito della prova del backup nel suo errore.
func rifiutoProva(esito db.EsitoProva, err error) error {
	if err != nil {
		return errors.Join(ErrBackupNonVerificabile, err)
	}
	switch esito {
	case db.ProvaValida:
		return nil
	case db.ProvaAssente:
		return ErrSenzaBackupVerificato
	case db.ProvaPrecedente:
		return ErrBackupPrecedente
	case db.ProvaArchivioAssente:
		return fmt.Errorf("%w: l'archivio dell'ultimo backup verificato non c'è (chiavetta tolta?)", ErrBackupNonVerificabile)
	case db.ProvaFutura:
		// La finestra è scaduta per l'orologio del negozio ma il cestinamento, o l'import (D-128), è nel futuro per
		// quello del registro: i due orologi non tornano.
		return errors.Join(ErrBackupNonVerificabile, fmt.Errorf("%w: cestinamento o import nel futuro del registro", db.ErrOrologioBackup))
	}
	return fmt.Errorf("%w: esito %d sconosciuto", ErrBackupNonVerificabile, esito)
}

// sogliaBackup è l'istante dopo il quale va catturato il backup che sblocca l'eliminazione (D-128): il cestinamento e,
// se il database viene da un import, anche l'import (D-55), cioè il più tardo dei due. L'ora dell'import è quella del
// blocco dopo l'import (db.IstanteImport). Un segno dell'import illeggibile è ErrBackupNonVerificabile; un import nel
// futuro lo rifiuta la prova (db.ProvaFutura fuori, db.ErrProvaCambiata dentro). Ogni dubbio: non cancella.
func sogliaBackup(ctx context.Context, q db.Interrogatore, cancellata time.Time) (time.Time, error) {
	importato, ok, err := db.IstanteImport(ctx, q)
	if err != nil {
		return time.Time{}, errors.Join(ErrBackupNonVerificabile, err)
	}
	if ok && importato.After(cancellata) {
		return importato, nil
	}
	return cancellata, nil
}

// EliminaDefinitivamente è Trash.purge(famiglia, id, contesto, confirmed: confermata). Vedi il commento in cima al file
// per l'ordine dei controlli. Ogni errore non cancella niente e non scrive l'audit, tranne Eliminazione.Svuotamento, che
// arriva dopo il commit. Il ruolo (solo il titolare) lo decide la rotta.
func (b *Buste) EliminaDefinitivamente(ctx context.Context, famiglia FamigliaCestino, id int64, c audit.Contesto, confermata bool) (Eliminazione, error) {
	e, _, err := b.eliminaUnaVolta(ctx, famiglia, id, c, confermata, b.attesaPerEliminare())
	return e, err
}

// eliminaUnaVolta è un tentativo di EliminaDefinitivamente con al massimo attesa per il lucchetto delle cancellazioni
// dei media (attesa ≤ 0: ErrBackupInCorso subito, senza prendere lucchetti). atteso è quanto ha aspettato quel
// lucchetto (tutta attesa se non l'ha avuto, zero se non ci è arrivato).
func (b *Buste) eliminaUnaVolta(ctx context.Context, famiglia FamigliaCestino, id int64, c audit.Contesto, confermata bool, attesa time.Duration) (_ Eliminazione, atteso time.Duration, _ error) {
	if b.inizioTentativo != nil {
		b.inizioTentativo()
	}
	if !confermata {
		return Eliminazione{}, 0, ErrConfermaEliminazione
	}
	f, ok := famigliaDi(famiglia)
	if !ok || !f.eliminabile || id < 1 {
		return Eliminazione{}, 0, ErrNienteDaEliminare
	}
	if b.pulizia == nil || (b.archivio != nil && b.archivio != b.pulizia.Archivio()) {
		return Eliminazione{}, 0, ErrSenzaCodaMedia
	}
	adesso, _ := b.adesso()
	prima, ok, err := f.leggiNelCestino(ctx, b.d.Lettura, id)
	if err != nil {
		return Eliminazione{}, 0, err
	}
	if !ok {
		return Eliminazione{}, 0, ErrNienteDaEliminare
	}
	finestra, err := b.GiorniCestino(ctx)
	if err != nil {
		return Eliminazione{}, 0, err
	}
	if !finestraScaduta(adesso, prima.quando, finestra) {
		return Eliminazione{}, 0, ErrFinestraNonScaduta
	}
	soglia, err := sogliaBackup(ctx, b.d.Lettura, prima.quando)
	if err != nil {
		return Eliminazione{}, 0, err
	}
	// Fuori da transazioni e lucchetti: rilegge tutto l'archivio.
	prova, esito, err := db.ProvaBackupDopo(ctx, b.d.Lettura, soglia)
	if err := rifiutoProva(esito, err); err != nil {
		return Eliminazione{}, 0, err
	}
	if b.traProvaETransazione != nil {
		b.traProvaETransazione()
	}
	if attesa <= 0 {
		// Il tempo per i backup in corso è già finito (D-129: 30 secondi in tutto). Mai ConLucchettiESvuotaEntro con
		// zero, che vorrebbe dire «senza limite».
		return Eliminazione{}, 0, errors.Join(ErrBackupInCorso, media.ErrCancellazioniOccupate)
	}
	var e Eliminazione
	inizio := b.oraAttesa()
	atteso = attesa
	svuotata, err := b.pulizia.ConLucchettiESvuotaEntro(ctx, attesa, func() error {
		atteso = b.oraAttesa().Sub(inizio)
		var err error
		e, err = b.eliminaNellaTransazione(ctx, f, id, prima, prova, c, adesso)
		return err
	})
	if errors.Is(err, media.ErrCancellazioniOccupate) {
		return Eliminazione{}, attesa, errors.Join(ErrBackupInCorso, err)
	}
	if err != nil {
		return Eliminazione{}, atteso, err
	}
	e.Svuotamento = svuotata
	return e, atteso, nil
}

// EliminaDalCestino è l'eliminazione definitiva della pagina /cestino (slice 140): EliminaDefinitivamente e, se la
// prova del backup è cambiata fra il controllo e la transazione (db.ErrProvaCambiata: per esempio il backup della notte
// finito mentre l'eliminazione aspettava il suo lucchetto), un secondo tentativo da capo, uno solo (D-128 dubbio 3,
// D-129): la prova si rifà con il registro di adesso. Se cade ancora, l'errore del secondo tentativo, con il suo
// messaggio (MessaggioEliminazione). L'attesa di un backup in corso è AttesaEliminazione **in tutto** (D-129): il
// secondo tentativo ha solo quello che il primo non ha aspettato, e con niente rimasto è subito ErrBackupInCorso. Conta
// solo l'attesa del lucchetto, non la lettura dell'archivio per la prova (minuti con qualche GB, e non è un backup in
// corso).
func (b *Buste) EliminaDalCestino(ctx context.Context, famiglia FamigliaCestino, id int64, c audit.Contesto, confermata bool) (Eliminazione, error) {
	resto := b.attesaPerEliminare()
	e, atteso, err := b.eliminaUnaVolta(ctx, famiglia, id, c, confermata, resto)
	if errors.Is(err, db.ErrProvaCambiata) {
		e, _, err = b.eliminaUnaVolta(ctx, famiglia, id, c, confermata, resto-atteso)
	}
	return e, err
}

// oraAttesa è l'orologio che misura l'attesa del lucchetto (quello del sistema; i test lo fingono con orologioAttesa).
func (b *Buste) oraAttesa() time.Time {
	if b.orologioAttesa != nil {
		return b.orologioAttesa()
	}
	return clock.Sistema{}.Adesso() // l'attesa del lucchetto è tempo vero, non l'orologio del negozio
}

// eliminaNellaTransazione è purge_transaction/6: ricontrolla e cancella, tutto o niente.
func (b *Buste) eliminaNellaTransazione(ctx context.Context, f famigliaCestino, id int64, prima rigaNelCestino, prova db.ProvaBackup, c audit.Contesto, adesso time.Time) (Eliminazione, error) {
	tx, err := b.d.Scrittura.BeginTx(ctx, nil) // immediate (_txlock del DSN)
	if err != nil {
		return Eliminazione{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	dopo, ok, err := f.leggiNelCestino(ctx, tx, id)
	if err != nil {
		return Eliminazione{}, err
	}
	if !ok || dopo.cancellata != prima.cancellata || dopo.cliente != prima.cliente {
		return Eliminazione{}, ErrCambiataNelFrattempo
	}
	v, salvato, err := b.impostazione(ctx, tx, ChiaveGiorniCestino)
	if err != nil {
		return Eliminazione{}, err
	}
	finestra := giorniCestinoDa(v, salvato)
	if !finestraScaduta(adesso, dopo.quando, finestra) {
		return Eliminazione{}, ErrFinestraNonScaduta
	}
	soglia, err := sogliaBackup(ctx, tx, dopo.quando)
	if err != nil {
		return Eliminazione{}, err
	}
	if err := prova.AncoraValida(ctx, tx, soglia); err != nil {
		return Eliminazione{}, errors.Join(ErrBackupNonVerificabile, err)
	}
	chiavi, clienteEliminato, err := f.cancella(ctx, tx, id, prima)
	if err != nil {
		return Eliminazione{}, err
	}
	if err := media.Accoda(ctx, tx, chiavi, adesso); err != nil {
		if errors.Is(err, media.ErrChiave) {
			return Eliminazione{}, errors.Join(ErrFileNonValido, err)
		}
		return Eliminazione{}, err
	}
	dati := map[string]any{
		"deleted_at":           prima.cancellata,
		"retention_days":       finestra,
		"backup_sha256":        prova.SHA256,
		"backup_captured_at":   prova.CatturatoIl.UTC().Format(db.FormatoIstante),
		"media_objects_queued": len(chiavi),
	}
	if err := b.reg.Scrivi(ctx, tx, c, string(f.nome)+suffissoEliminata, string(f.nome), id, "ok", dati); err != nil {
		return Eliminazione{}, err
	}
	if err := b.provaPrimaDelCommit(tx); err != nil {
		return Eliminazione{}, err
	}
	if err := tx.Commit(); err != nil {
		return Eliminazione{}, err
	}
	return Eliminazione{ID: id, MediaInCoda: len(chiavi), ClienteEliminato: clienteEliminato}, nil
}

// cancellaBusta è purge_dependents(:repair) più la busta e purge_orphan_parent(:repair), nella transazione che ha già
// ricontrollato tutto: le chiavi dei media, ogni tabella figlia (figlieBusta), la busta con la guardia sulla data del
// cestino (un'altra data: ErrCambiataNelFrattempo), il cliente se non ha altre buste.
func cancellaBusta(ctx context.Context, tx *sql.Tx, id int64, prima rigaNelCestino) (chiavi []string, clienteEliminato bool, _ error) {
	chiavi, err := chiaviMedia(ctx, tx, sqlChiaviMediaBusta, id)
	if err != nil {
		return nil, false, err
	}
	for _, f := range figlieBusta {
		q := "DELETE FROM " + f.tabella + " WHERE " + f.colonna + " = ?"
		if f.cosa == staccaFiglia {
			q = "UPDATE " + f.tabella + " SET " + f.colonna + " = NULL WHERE " + f.colonna + " = ?"
		}
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return nil, false, fmt.Errorf("buste: eliminazione, %s: %w", f.tabella, err)
		}
	}
	if err := eliminaUnaRiga(ctx, tx, sqlEliminaBusta, id, prima.cancellata); err != nil {
		return nil, false, err
	}
	res, err := tx.ExecContext(ctx, sqlClienteOrfano, prima.cliente)
	if err != nil {
		return nil, false, err
	}
	clienti, err := res.RowsAffected()
	if err != nil {
		return nil, false, err
	}
	return chiavi, clienti == 1, nil
}

// eliminaUnaRiga esegue la DELETE q (?1 id, ?2 la data del cestino) e vuole proprio una riga: nessuna è
// ErrCambiataNelFrattempo.
func eliminaUnaRiga(ctx context.Context, tx *sql.Tx, q string, id int64, cancellata string) error {
	res, err := tx.ExecContext(ctx, q, id, cancellata)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrCambiataNelFrattempo
	}
	return nil
}

// chiaviMedia sono le chiavi della query q (sqlChiaviMediaBusta, sqlChiaviMediaVendita) per la riga id, senza
// ripetizioni (UNION).
func chiaviMedia(ctx context.Context, tx *sql.Tx, q string, id int64) ([]string, error) {
	rr, err := tx.QueryContext(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rr.Close() }()
	var v []string
	for rr.Next() {
		var k string
		if err := rr.Scan(&k); err != nil {
			return nil, err
		}
		v = append(v, k)
	}
	return v, rr.Err()
}
