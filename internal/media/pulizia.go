package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// La pulizia dei media (RIP-S-57), come MediaCleanup e MediaStore.delete_pending/0,
// delete_pending_while_locked/0, delete_one_pending/1, cleanup_temporary_uploads_while_locked/0,
// queue_deletions/1 e referenced?/1 dello standalone a go-baseline
// (lib/gestrip_standalone/media_cleanup.ex, media_store.ex).
//
// La coda (cancellazioni_media) tiene le chiavi degli oggetti che un'operazione confermata ha
// lasciato senza righe: la mettono lì, nella propria transazione, il cestino definitivo, la
// sostituzione del logo e la conservazione delle foto (queue_deletions/1; nel Go l'eliminazione
// definitiva dalla 139, la cancellazione delle foto conservate dalla 142), e l'import
// (media_deletion_jobs dello standalone). Togliere una foto
// da una busta non la mette in coda (RepairPhotos.remove/3): quel file lo raccoglie la pulizia degli
// orfani dopo un backup verificato (RIP-S-55, slice 144: buste.GiroConservazioneFoto con Oggetti, Usata e
// InCoda di oggetti.go, che lo mettono in coda con media.orphan_queued).

// OgniQuantoPulizia è l'attesa fra due giri della pulizia (tick_interval_ms di MediaCleanup in
// config/config.exs).
const OgniQuantoPulizia = 60 * time.Second

// prefissoTemporaneo è il nome dei temporanei di SalvaConLucchetto.
const prefissoTemporaneo = ".upload-"

// Riferimento è una colonna del database che nomina un oggetto dell'archivio con la sua chiave.
type Riferimento struct{ Tabella, Colonna string }

// Riferimenti sono **tutte** le colonne che nominano un oggetto dell'archivio (referenced?/1): la
// pulizia non cancella un oggetto in coda che una di queste righe usa ancora, e la raccolta degli orfani
// (slice 144) non mette in coda un file che una di queste righe usa: un file usato da una colonna che
// manca qui sarebbe preso per orfano e cancellato per sempre. Ci sono tutte da
// oggi, anche quelle delle funzioni che il Go non ha ancora, perché l'import le riempie:
//   - foto_buste: le foto delle buste (T4.3);
//   - buste.firma_chiave ed eventi_firma_consegna: la firma della consegna; una firma azzerata
//     (firma_chiave NULL) resta protetta dal suo evento;
//   - foto_vendite e foto_revisioni_vendite: le foto delle vendite e delle loro revisioni;
//   - documenti_storici: i PDF del Flask;
//   - immagini_negozio: logo e icone.
//
// Una tabella nuova con una colonna che nomina un oggetto va aggiunta qui:
// TestRiferimentiCopronoLoSchema fallisce per ogni colonna dello schema che sembra puntare a un file
// (per il nome o per il vincolo da indirizzo di contenuto) e non è qui né tra le escluse con il perché.
var Riferimenti = []Riferimento{
	{"foto_buste", "chiave"},
	{"buste", "firma_chiave"},
	{"eventi_firma_consegna", "chiave"},
	{"foto_vendite", "chiave"},
	{"foto_revisioni_vendite", "chiave"},
	{"documenti_storici", "chiave"},
	{"immagini_negozio", "chiave"},
}

// interrogazioneUsata dice se una riga di Riferimenti nomina la chiave ?1.
var interrogazioneUsata = func() string {
	v := make([]string, len(Riferimenti))
	for i, r := range Riferimenti {
		v[i] = fmt.Sprintf("EXISTS (SELECT 1 FROM %s WHERE %s = ?1)", r.Tabella, r.Colonna)
	}
	return "SELECT " + strings.Join(v, " OR ")
}()

// Esecutore è la transazione di chi mette in coda.
type Esecutore interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

// Accoda è queue_deletions/1: mette in coda le chiavi, nella transazione tx di chi ha tolto le
// righe, con l'istante adesso; una chiave ripetuta conta una volta e una già in coda tiene il suo
// istante (INSERT OR IGNORE). A differenza dello standalone una chiave malformata è ErrChiave e
// non accoda niente: in coda bloccherebbe il giro per sempre.
func Accoda(ctx context.Context, tx Esecutore, chiavi []string, adesso time.Time) error {
	for _, k := range chiavi {
		if !ChiaveValida(k) {
			return ErrChiave
		}
	}
	quando := adesso.UTC().Format(db.FormatoIstante)
	for _, k := range chiavi {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO cancellazioni_media (chiave, creato_il) VALUES (?, ?)`, k, quando); err != nil {
			return err
		}
	}
	return nil
}

// Pulizia è il giro di MediaCleanup sull'archivio a, con la coda del database d e la cache delle
// miniature m (può essere nil).
type Pulizia struct {
	d *db.DB
	a *Archivio
	m *Miniature
	// traFileERiga, solo nei test, gira dopo la rimozione del file e prima di quella della riga.
	traFileERiga func() error
	// attesaDetta: la riga «la coda aspetta il backup verificato» è già nel registro di questo avvio.
	attesaDetta bool
	// dopoEliminazione, solo nei test, gira all'inizio dello svuotamento di ConLucchettiESvuota (un panico, un ctx).
	dopoEliminazione func()
	// La scadenza dei dettati (run_training_expiry/3, slice 115): l'orologio del negozio, il lavoro (nil: non c'è) e
	// l'ultimo giorno del negozio in cui è riuscita (training_date; ok false: ancora mai).
	orologio       clock.Orologio
	scadenza       func(context.Context) (int64, error)
	giornoScadenza clock.Data
	scadenzaFatta  bool
	// La conservazione delle foto (run_retention/3, slice 142): il lavoro (nil: non c'è), l'ultimo giorno del negozio in
	// cui è riuscita (retention_date; ok false: ancora mai) e l'ultimo giorno in cui un suo errore è andato nel registro
	// (una riga al giorno: il giro dopo riprova ogni minuto, come lo standalone).
	conservazione             func(context.Context) (int64, error)
	giornoConservazione       clock.Data
	conservazioneFatta        bool
	giornoAvvisoConservazione clock.Data
	avvisoConservazioneDetto  bool
}

// ConConservazioneFoto aggiunge al giro la conservazione delle foto (buste.GiroConservazioneFoto, slice 142), una volta
// al giorno del negozio letto su o, prima della scadenza dei dettati (l'ordine di drain/1); il pacchetto media non
// conosce le buste, quindi il lavoro arriva da serve.
func (p *Pulizia) ConConservazioneFoto(o clock.Orologio, conservazione func(context.Context) (int64, error)) *Pulizia {
	p.orologio, p.conservazione = o, conservazione
	return p
}

// ConScadenzaDettati aggiunge al giro la scadenza dei dettati di addestramento (buste.ScadenzaDettati), una volta al
// giorno del negozio letto su o; il pacchetto media non conosce le buste, quindi il lavoro arriva da serve.
func (p *Pulizia) ConScadenzaDettati(o clock.Orologio, scadenza func(context.Context) (int64, error)) *Pulizia {
	p.orologio, p.scadenza = o, scadenza
	return p
}

// NuovaPulizia dà la pulizia dell'archivio a. L'archivio deve essere lo stesso dei caricamenti:
// il lucchetto è il suo.
func NuovaPulizia(d *db.DB, a *Archivio, m *Miniature) *Pulizia {
	return &Pulizia{d: d, a: a, m: m}
}

// CancellaInCoda è delete_pending/0: lo svuotamento della coda con i lucchetti delle cancellazioni e
// dell'archivio, che lo separano da backup, caricamenti, cancellazioni ed esportazioni.
func (p *Pulizia) CancellaInCoda(ctx context.Context) error {
	_, err := p.cancellaInCoda(ctx)
	return err
}

func (p *Pulizia) cancellaInCoda(ctx context.Context) (inAttesa bool, err error) {
	// Il ricontrollo dell'archivio del backup dopo un import (slice 122) può leggere qualche GB: prima
	// dell'attesa e del lucchetto, così i caricamenti non aspettano. Con un errore il giro va avanti (i
	// temporanei si tolgono comunque) e la coda resta: BloccatoDopoImport, senza memoria, dice bloccata.
	errPrepara := db.PreparaBloccoImport(ctx, p.d.Lettura)
	defer func() { err = errors.Join(errPrepara, err) }()
	// Prima l'attesa di un backup che legge l'archivio (SenzaCancellazioni), poi il lucchetto: chi
	// aspetta il backup non tiene fermi i caricamenti. L'attesa vale anche per un backup di un altro
	// processo e finisce con ctx (slice 120).
	err = p.a.conCancellazioni(ctx, true, func() error {
		return p.a.ConLucchetto(func() error {
			var err error
			inAttesa, err = p.cancellaInCodaConLucchetto(ctx)
			return err
		})
	})
	return inAttesa, err
}

// Archivio è l'archivio della pulizia: chi toglie righe e mette in coda (l'eliminazione definitiva, slice 139) deve
// usare lo stesso, perché i lucchetti sono i suoi.
func (p *Pulizia) Archivio() *Archivio { return p.a }

// ConLucchettiESvuota è il pezzo di Trash.purge/4 dello standalone dentro MediaStore.with_lock/1: esegue dentro (la
// transazione di chi toglie le righe e mette in coda con Accoda) con i lucchetti delle cancellazioni presi e, se
// dentro riesce, svuota subito la coda (delete_pending_while_locked/0) con gli stessi lucchetti ancora presi.
//
// Ordine dei lucchetti (difetto 6a della 120, che la vecchia CancellaInCodaConLucchetto invertiva: chi la chiamava
// teneva mu e poi prendeva le cancellazioni, il giro le prende al contrario): lo stesso del giro (CancellaInCoda) e
// del backup (124): 1. le cancellazioni (RWMutex del processo e flock del file, in scrittura, con l'attesa che guarda
// ctx: aspetta un backup che legge l'archivio); 2. mu dell'archivio (caricamenti, sostituzioni); 3. la connessione di
// scrittura del database, dentro dentro e nello svuotamento. Il backup prende 1 (in lettura) e poi la connessione
// per VACUUM INTO: chi aprisse la transazione prima di 1 potrebbe aspettare per sempre un backup che aspetta lui.
// Prima di tutto, fuori dai lucchetti, db.PreparaBloccoImport (come CancellaInCoda): lo svuotamento con il lucchetto
// non rilegge mai l'archivio del backup.
//
// err è l'errore dei lucchetti o di dentro: allora la coda non si svuota. svuotata è l'errore dello svuotamento (o
// del suo prepara, o un suo panico): non annulla quello che dentro ha già fatto (una pulizia che si rompe non
// disfa un'eliminazione confermata, «a cleaner crash cannot undo a committed purge»); la coda resta e la ripulisce
// il giro dopo. Dopo un import senza backup verificato lo svuotamento non tocca la coda (BloccatoDopoImport) e non è
// un errore.
func (p *Pulizia) ConLucchettiESvuota(ctx context.Context, dentro func() error) (svuotata, err error) {
	return p.ConLucchettiESvuotaEntro(ctx, 0, dentro)
}

// ErrCancellazioniOccupate: il lucchetto delle cancellazioni è rimasto occupato (un backup che legge l'archivio) per
// tutta l'attesa concessa a ConLucchettiESvuotaEntro; dentro non è partito e niente è cambiato.
var ErrCancellazioniOccupate = errors.New("media: le cancellazioni sono ferme per un backup in corso")

// ConLucchettiESvuotaEntro è ConLucchettiESvuota con un limite all'attesa del lucchetto delle cancellazioni (D-129,
// slice 140: l'eliminazione definitiva aspetta un backup al massimo 30 secondi): se dopo attesa il lucchetto non è
// ancora preso, ErrCancellazioniOccupate senza eseguire dentro. Il limite vale solo per l'attesa: dentro e lo
// svuotamento usano ctx. attesa ≤ 0: nessun limite oltre ctx.
func (p *Pulizia) ConLucchettiESvuotaEntro(ctx context.Context, attesa time.Duration, dentro func() error) (svuotata, err error) {
	errPrepara := db.PreparaBloccoImport(ctx, p.d.Lettura)
	ctxAttesa := ctx
	if attesa > 0 {
		var ferma context.CancelFunc
		ctxAttesa, ferma = context.WithTimeout(ctx, attesa)
		defer ferma()
	}
	preso := false
	err = p.a.conCancellazioni(ctxAttesa, true, func() error {
		preso = true
		return p.a.ConLucchetto(func() error {
			if err := dentro(); err != nil {
				return err
			}
			svuotata = p.svuotaSenzaPanico(ctx)
			return nil
		})
	})
	if err != nil {
		if !preso && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w (attesa %s)", ErrCancellazioniOccupate, attesa)
		}
		return nil, err
	}
	return errors.Join(errPrepara, svuotata), nil
}

// svuotaSenzaPanico è cancellaInCodaConLucchetto con un panico trasformato in errore (drain_media/1 dello standalone
// con rescue e catch).
func (p *Pulizia) svuotaSenzaPanico(ctx context.Context) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("pulizia dei media: svuotamento interrotto da un panico (%T)", v)
		}
	}()
	if p.dopoEliminazione != nil {
		p.dopoEliminazione()
	}
	_, err = p.cancellaInCodaConLucchetto(ctx)
	return err
}

// cancellaInCodaConLucchetto è delete_pending_while_locked/0, con i lucchetti delle cancellazioni e dell'archivio già
// presi (CancellaInCoda, ConLucchettiESvuota): prima i temporanei abbandonati, poi le chiavi in coda in ordine, una
// transazione per chiave; si ferma al primo errore e la coda resta da riprovare.
//
// Differenza dallo standalone, in attesa della domanda aperta 20: dopo un import dallo standalone, finché non c'è un
// backup verificato catturato dopo l'import con l'archivio ancora al suo posto (db.BloccatoDopoImport, slice 122), la
// coda non si tocca (inAttesa); se il controllo dà errore la coda non si tocca e l'errore torna. I temporanei si tolgono
// comunque: non sono dati. Il controllo non rilegge mai l'archivio del backup: usa la memoria che chi chiama ha
// riempito con db.PreparaBloccoImport prima dei lucchetti; senza, la coda aspetta.
func (p *Pulizia) cancellaInCodaConLucchetto(ctx context.Context) (inAttesa bool, err error) {
	if err := p.togliTemporanei(); err != nil {
		return false, err
	}
	bloccata, err := db.BloccatoDopoImport(ctx, p.d.Scrittura)
	if err != nil || bloccata {
		return bloccata, err
	}
	chiavi, err := p.inCoda(ctx)
	if err != nil {
		return false, err
	}
	for _, k := range chiavi {
		if err := p.cancellaUna(ctx, k); err != nil {
			return false, err
		}
	}
	return false, nil
}

func (p *Pulizia) inCoda(ctx context.Context) ([]string, error) {
	r, err := p.d.Scrittura.QueryContext(ctx, `SELECT chiave FROM cancellazioni_media ORDER BY chiave`)
	if err != nil {
		return nil, err
	}
	var v []string
	for r.Next() {
		var k string
		if err := r.Scan(&k); err != nil {
			_ = r.Close()
			return nil, err
		}
		v = append(v, k)
	}
	return v, errors.Join(r.Err(), r.Close())
}

// cancellaUna è delete_one_pending/1, in una transazione (immediate: nessuno scrive una riga che
// usa la chiave fra il controllo e la fine). Se nessuna riga usa la chiave: via il file (se manca
// va bene), fsync della cartella, via la miniatura. Poi via la riga della coda. Un errore del file
// o della cartella annulla la transazione e la riga resta: un file già tolto non torna, e al giro
// dopo «manca» va bene.
func (p *Pulizia) cancellaUna(ctx context.Context, k string) error {
	if !ChiaveValida(k) {
		return ErrChiave
	}
	tx, err := p.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	var usata bool
	if err := tx.QueryRowContext(ctx, interrogazioneUsata, k).Scan(&usata); err != nil {
		return err
	}
	if !usata {
		if err := os.Remove(filepath.Join(p.a.Cartella(), k)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ErrSalvataggio
		}
		if err := p.a.sincronizzaDir(); err != nil {
			return ErrSalvataggio
		}
		if p.m != nil {
			p.m.Togli(k)
		}
	}
	if p.traFileERiga != nil {
		if err := p.traFileERiga(); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cancellazioni_media WHERE chiave = ?`, k); err != nil {
		return err
	}
	return tx.Commit()
}

// togliTemporanei è cleanup_temporary_uploads_while_locked/0: con il lucchetto un temporaneo
// «.upload-…» è di un salvataggio interrotto, quindi si toglie; uno che manca va bene, uno che non
// si toglie è ErrSalvataggio. Se ne ha tolti, fsync della cartella. Una cartella che non c'è non ha
// temporanei.
func (p *Pulizia) togliTemporanei() error {
	v, err := os.ReadDir(p.a.Cartella())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ErrSalvataggio
	}
	tolti := false
	for _, e := range v {
		if !strings.HasPrefix(e.Name(), prefissoTemporaneo) {
			continue
		}
		if err := os.Remove(filepath.Join(p.a.Cartella(), e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ErrSalvataggio
		}
		tolti = true
	}
	if tolti {
		if err := p.a.sincronizzaDir(); err != nil {
			return ErrSalvataggio
		}
	}
	return nil
}

// Lavoro è il lavoro di serve (MediaCleanup): un giro subito (handle_continue :drain, quindi anche
// i temporanei rimasti da un arresto) e uno dopo ogni attesa, finché aspetta dice di smettere. Un
// errore o un panico vanno nel registro e il giro dopo riprova: la pulizia non ferma serve.
func (p *Pulizia) Lavoro(ctx context.Context, aspetta func(context.Context) bool, log *slog.Logger) {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	for {
		p.giro(ctx, log)
		if !aspetta(ctx) {
			return
		}
	}
}

// giro è drain/1, nell'ordine dello standalone. Le parti che non ci sono ancora sono segnate al loro
// posto (test saltati in pulizia_resto_test.go).
func (p *Pulizia) giro(ctx context.Context, log *slog.Logger) {
	defer func() {
		if v := recover(); v != nil {
			// Il valore di un panico può avere una chiave o un percorso: solo il tipo.
			log.Error("pulizia dei media: giro interrotto da un panico, si riprova al prossimo giro", "tipo", fmt.Sprintf("%T", v))
		}
	}()
	// Da fare: le esportazioni vecchie (cleanup_stale_exports/0), con l'esportazione dell'istanza.
	p.conservazioneFoto(ctx, log)
	p.scadenzaDettati(ctx, log)
	inAttesa, err := p.cancellaInCoda(ctx)
	if inAttesa && !p.attesaDetta {
		p.attesaDetta = true
		log.Warn("pulizia dei media: il database viene da un import e manca un backup verificato, la coda delle cancellazioni aspetta (domanda aperta 20)")
	}
	if err == nil || ctx.Err() != nil {
		// Lo stop: quello che è fatto resta, la coda riprende al prossimo avvio.
		return
	}
	log.Warn("pulizia dei media rimandata: la coda resta da riprovare", "causa", causa(err))
}

// scadenzaDettati è run_training_expiry/3: se oggi (giorno del negozio) non è ancora riuscita, la fa; riuscita, segna
// il giorno; altrimenti il giro dopo riprova. Un errore o un panico vanno nel registro con il solo tipo (un dettato
// potrebbe stare nel messaggio) e non fermano il resto del giro; allo stop niente avviso.
func (p *Pulizia) scadenzaDettati(ctx context.Context, log *slog.Logger) {
	if p.scadenza == nil {
		return
	}
	oggi := clock.DataDi(p.orologio.Adesso())
	if p.scadenzaFatta && p.giornoScadenza == oggi {
		return
	}
	defer func() {
		if v := recover(); v != nil {
			log.Warn("pulizia dei media: scadenza dei dettati non riuscita, si riprova al prossimo giro", "tipo", fmt.Sprintf("%T", v))
		}
	}()
	if _, err := p.scadenza(ctx); err != nil {
		if ctx.Err() == nil {
			log.Warn("pulizia dei media: scadenza dei dettati non riuscita, si riprova al prossimo giro", "tipo", fmt.Sprintf("%T", err))
		}
		return
	}
	p.giornoScadenza, p.scadenzaFatta = oggi, true
}

// conservazioneFoto è run_retention/3: se oggi (giorno del negozio) non è ancora riuscita, la fa; riuscita (anche
// saltata dai suoi blocchi, che non sono errori), segna il giorno; altrimenti il giro dopo riprova. Un errore o un panico
// vanno nel registro con il solo tipo, al più una riga al giorno (senza backup verificato il giro riprova ogni minuto),
// e non fermano il resto del giro; allo stop niente avviso.
func (p *Pulizia) conservazioneFoto(ctx context.Context, log *slog.Logger) {
	if p.conservazione == nil {
		return
	}
	oggi := clock.DataDi(p.orologio.Adesso())
	if p.conservazioneFatta && p.giornoConservazione == oggi {
		return
	}
	avvisa := func(tipo string) {
		if p.avvisoConservazioneDetto && p.giornoAvvisoConservazione == oggi {
			return
		}
		p.giornoAvvisoConservazione, p.avvisoConservazioneDetto = oggi, true
		log.Warn("pulizia dei media: conservazione delle foto non riuscita, si riprova al prossimo giro", "tipo", tipo)
	}
	defer func() {
		if v := recover(); v != nil {
			avvisa(fmt.Sprintf("%T", v))
		}
	}()
	if _, err := p.conservazione(ctx); err != nil {
		if ctx.Err() == nil {
			tipo := fmt.Sprintf("%T", err)
			var g interface{ Genere() string }
			if errors.As(err, &g) {
				tipo = g.Genere()
			}
			avvisa(tipo)
		}
		return
	}
	p.giornoConservazione, p.conservazioneFatta = oggi, true
}

// causa è il genere dell'errore per il registro, mai il testo: niente chiavi né percorsi.
func causa(err error) string {
	switch {
	case errors.Is(err, ErrChiave):
		return "chiave"
	case errors.Is(err, ErrSalvataggio):
		return "archivio"
	case errors.Is(err, ErrLucchetto):
		return "lucchetto"
	case errors.Is(err, db.ErrArchivioCambiato), errors.Is(err, db.ErrOrologioBackup):
		// Il blocco dopo l'import (slice 122): l'ultimo backup verificato non torna; la coda aspetta.
		return "registro_backup"
	}
	return "database"
}
