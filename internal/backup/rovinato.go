package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// Il controllo del database prima di copiarlo (slice 288, D-290, voce 81): uno rovinato non deve finire in un archivio nuovo, né far
// togliere dalla rotazione quelli vecchi, che possono essere gli ultimi buoni.

// TestoRovinato è il motivo per il titolare: storico, console e giornale delle operazioni.
const TestoRovinato = "Il database, cioè l'archivio di clienti e riparazioni, risulta rovinato. Chiama chi ti aiuta con GestRip."

// tempoIntegro è il tempo massimo del controllo, come all'avvio di serve.
const tempoIntegro = time.Minute

// integro è db.Integro; una variabile per i test.
var integro = db.Integro

// databaseRovinato ha il testo per il titolare; la causa, con l'errore di SQLite, va solo nel registro.
type databaseRovinato struct{ causa error }

func (e *databaseRovinato) Error() string { return TestoRovinato }
func (e *databaseRovinato) Unwrap() error { return e.causa }

// PerIlTitolare è l'errore di un database rovinato con le parole per il titolare: err resta sotto, per il registro.
func PerIlTitolare(err error) error { return &databaseRovinato{err} }

// ControllaVuoto vede il database che un blackout ha lasciato di zero byte: per SQLite è un database nuovo e intero, e il negozio
// ripartirebbe da zero. È rovinato (db.ErrRovinato) solo se il negozio ha già lavorato: c'è il lucchetto dei backup, che serve crea dopo le
// migrazioni, o almeno un media. Se no è una prima installazione interrotta (db.Apri crea il file prima di SQLite), e si parte. Va
// guardato prima di db.Integro: accanto a un file vuoto SQLite cancella un -wal pieno, anche in sola lettura (misurato), e lì possono
// esserci le ultime scritture. Se il segno non si riesce a leggere ci si ferma lo stesso.
func ControllaVuoto(percorso string) error {
	if fi, err := os.Lstat(percorso); err != nil || !fi.Mode().IsRegular() || fi.Size() != 0 {
		return nil // lo dice db.Integro
	}
	lavorato, err := haLavorato(percorso)
	switch {
	case err != nil:
		return fmt.Errorf("%w: il file è vuoto (0 byte) e non so se il negozio ha già lavorato: %w", db.ErrRovinato, err)
	case lavorato:
		return fmt.Errorf("%w: il file è vuoto (0 byte), ma il negozio ha già lavorato", db.ErrRovinato)
	}
	return nil
}

// ControllaSenzaTabelle vede il database SQLite buono ma senza nessuna tabella dove il negozio ha già lavorato (slice 290): fino alla 289
// ne nasceva uno se il file spariva mentre serve lavorava, e le migrazioni ne farebbero un negozio nuovo. Va chiamato dopo db.Integro.
func ControllaSenzaTabelle(ctx context.Context, percorso string) error {
	if lavorato, err := haLavorato(percorso); err == nil && !lavorato {
		return nil
	}
	n, err := db.ContaTabelle(ctx, percorso)
	if err != nil || n > 0 {
		return err
	}
	return fmt.Errorf("%w: il file non ha dentro nessuna tabella, ma il negozio ha già lavorato", db.ErrRovinato)
}

// haLavorato: accanto al database c'è il lucchetto dei backup, o almeno un media.
func haLavorato(percorso string) (bool, error) {
	_, err := os.Lstat(filepath.Join(filepath.Dir(percorso), LucchettoBackup))
	lavorato := err == nil
	if errors.Is(err, fs.ErrNotExist) {
		dir := media.CartellaDi(percorso)
		_, errL := os.Lstat(dir)
		_, errS := os.Stat(dir)
		if lavorato, err = media.Nuovo(dir).Disponibile(); err == nil && errL == nil {
			err = errS // un collegamento a un disco non montato: le foto possono esserci
		}
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err // senza il percorso, che può avere dentro il nome di un cliente (esporta-dettati)
	}
	return lavorato, err
}

// sincronizzaIlSegno e togliIlSegno: variabili per i test.
var (
	sincronizzaIlSegno = sincronizzaCartella
	togliIlSegno       = os.Remove
)

// SegnaLavorato crea il lucchetto dei backup se manca, e lo rende durevole con il database accanto. serve lo chiama dopo le migrazioni e
// prima di aprire le porte: da lì in poi è il segno di un negozio che ha lavorato (slice 290). Se non si riesce a crearlo in modo durevole
// è un errore, e il file appena creato si toglie: l'avvio dopo non deve trovarlo e crederlo sicuro. Se c'era già non si tocca e si
// risincronizza la cartella: può essere di un avvio ucciso prima di farlo. Lì un guasto è solo un avviso, perché un negozio che lavora
// non resta chiuso per questo.
func SegnaLavorato(percorso string) (avviso, err error) {
	dir := filepath.Dir(percorso)
	file := filepath.Join(dir, LucchettoBackup)
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // EXCL: solo se manca, mai attraverso un collegamento
	if errors.Is(err, fs.ErrExist) {
		if err := sincronizzaIlSegno(dir); err != nil {
			return fmt.Errorf("non so se il segno del negozio che lavora (%s) è al sicuro sul disco: %w", LucchettoBackup, err), nil
		}
		return nil, nil
	}
	if err == nil {
		if err = errors.Join(f.Close(), sincronizzaIlSegno(dir)); err != nil {
			if errT := togliIlSegno(file); errT != nil {
				err = errors.Join(err, fmt.Errorf("e il file appena creato non si toglie: %w", errT))
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("GestRip non parte: il segno del negozio che lavora (%s) non si scrive: %w", LucchettoBackup, err)
	}
	return nil, nil
}

// ErrMancante: il database non c'è, ma accanto c'è il segno di un negozio che ha già lavorato.
var ErrMancante = errors.New("il database manca")

// ControllaMancante si chiama quando il database non c'è, e dice se la cartella è di un negozio che ha già lavorato (slice 290, D-293, voce 93): db.Apri ne
// creerebbe uno vuoto, e in un mese la rotazione toglierebbe i backup buoni. I segni sono il lucchetto dei backup, che serve crea dopo le
// migrazioni, un -wal non vuoto e la cartella media, anche vuota: una prima installazione non ne ha nessuno. Un segno che non si riesce a
// guardare vale come se ci fosse. Non riguarda il database: nil vuol dire solo «nessun segno», e chi chiama su quello decide di crearlo.
func ControllaMancante(percorso string) error {
	for _, segno := range []string{filepath.Join(filepath.Dir(percorso), LucchettoBackup), percorso + "-wal", media.CartellaDi(percorso)} {
		fi, err := os.Lstat(segno)
		switch {
		case errors.Is(err, fs.ErrNotExist), err == nil && segno == percorso+"-wal" && fi.Size() == 0:
			continue
		case err != nil:
			return fmt.Errorf("%w: %s non c'è, e non so se il negozio ha già lavorato: %w", ErrMancante, percorso, err)
		}
		return fmt.Errorf("%w: %s non c'è, ma il negozio ha già lavorato (accanto c'è %s)", ErrMancante, percorso, segno)
	}
	return nil
}

// controllaOriginale dà un *databaseRovinato se il database è rovinato; intero: di sicuro no. Legge il file con una connessione nuova,
// perché quelle aperte possono avere ancora in memoria le pagine buone. Se non si sa (tempo scaduto, disco che non risponde) una riga e
// si va avanti.
func (g Giro) controllaOriginale(ctx context.Context) (intero bool, _ error) {
	log := g.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	c, annulla := context.WithTimeout(ctx, tempoIntegro)
	defer annulla()
	err := ControllaVuoto(g.DB.Percorso())
	if err == nil {
		err = integro(c, g.DB.Percorso())
	}
	switch {
	case err == nil:
		return true, nil
	case ctx.Err() != nil:
		return false, ctx.Err() // uno stop
	case errors.Is(err, db.ErrRovinato):
		log.Error("backup: il database è rovinato, nessun archivio nuovo e quelli vecchi restano", "errore", err)
		return false, PerIlTitolare(err)
	}
	log.Warn("backup: il controllo del database non è riuscito, non so se è intero: il backup va avanti", "errore", err)
	return false, nil
}

// ricordaRovinato tiene in memoria l'ultima esecuzione fermata dal database rovinato finché un controllo riuscito non dice il
// contrario (un backup buono non basta: la copia può rifare un indice rovinato): la sua riga può non scriversi, e le letture dello stato possono non riuscire.
func (n *Notturno) ricordaRovinato(e *Esecuzione, eg EsitoGiro) {
	n.muNonScritte.Lock()
	defer n.muNonScritte.Unlock()
	switch {
	case e.Errore == TestoRovinato:
		n.rovinato = e
	case eg.DatabaseIntero:
		n.rovinato = nil
	}
}

// DatabaseRovinato: l'ultimo controllo di un backup che ha saputo rispondere ha trovato il database rovinato. Non legge il database.
func (n *Notturno) DatabaseRovinato() bool {
	n.muNonScritte.Lock()
	defer n.muNonScritte.Unlock()
	return n.rovinato != nil
}

// conRovinato aggiunge allo storico, al suo posto nel tempo, l'esecuzione tenuta in memoria che non c'è già.
func (n *Notturno) conRovinato(es []Esecuzione) []Esecuzione {
	n.muNonScritte.Lock()
	defer n.muNonScritte.Unlock()
	r := n.rovinato
	if r == nil || slices.ContainsFunc(es, func(e Esecuzione) bool { return e.ID == r.ID }) {
		return es
	}
	i := slices.IndexFunc(es, func(e Esecuzione) bool { return e.IniziatoIl.Before(r.IniziatoIl) })
	if i < 0 {
		i = len(es)
	}
	return slices.Insert(es, i, *r)
}
