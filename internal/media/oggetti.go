package media

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// Gli oggetti dell'archivio per la raccolta dei file orfani (slice 144, RIP-S-55 parte «orfani», RIP-S-57), come
// MediaStore.list_objects/0, object_identity/1, same_object?/1, referenced?/1 e deletion_pending?/1 dello standalone a
// go-baseline (lib/gestrip_standalone/media_store.ex). Chi decide se un orfano va in coda è il giro della conservazione
// delle foto (buste.GiroConservazioneFoto): qui c'è solo come si vedono i file e chi li usa.

// Oggetto è un file dell'archivio come lo vede la raccolta degli orfani (object_identity/1): la chiave, i byte, l'ora di
// modifica (mtime) e l'ora di cambio (ctime) del file, e il file stesso (inode e dispositivo).
//
// L'ora di cambio è in più rispetto allo standalone (che guarda solo mtime): il file prende il suo nome con un link
// (SalvaConLucchetto), che aggiorna il ctime ma non il mtime. Un backup catturato dopo il ctime ha quindi elencato la
// cartella quando il file c'era già con il suo nome (il backup elenca i media dopo l'ora di cattura e, mentre legge,
// nessuno cancella: SenzaCancellazioni), e un file che c'è ancora non è mai stato tolto nel frattempo (solo la coda
// toglie file). Con il solo mtime resterebbe un buco: il file scritto un istante prima della cattura e linkato dopo
// l'elenco del backup.
type Oggetto struct {
	Chiave               string
	Byte                 int64
	Modificato, Cambiato time.Time
	fi                   os.FileInfo
}

// SogliaBackup è l'istante dopo il quale va catturato il backup che permette di mettere l'oggetto in coda: il più tardo
// fra modifica e cambio, **più un secondo**, portato all'ultimo microsecondo del suo secondo. Lo standalone fa
// modified_at + 999_999 µs (le ore dei file si leggono al secondo intero, e una cattura dentro quel secondo può precedere
// il nome definitivo); il secondo in più è perché il kernel scrive le ore dei file con un orologio grossolano, che può
// restare indietro di qualche millisecondo rispetto all'ora che il backup legge: a cavallo di un secondo la sola
// arrotondatura non basterebbe. Più severo dello standalone: al più un giro di ritardo.
func (o Oggetto) SogliaBackup() time.Time {
	t := o.Modificato
	if o.Cambiato.After(t) {
		t = o.Cambiato
	}
	return t.UTC().Add(time.Second).Truncate(time.Second).Add(time.Second - time.Microsecond)
}

// Stesso è same_object?/1: la stessa chiave, lo stesso file (inode e dispositivo), gli stessi byte e le stesse ore di
// modifica e di cambio.
func (o Oggetto) Stesso(p Oggetto) bool {
	return o.fi != nil && p.fi != nil && o.Chiave == p.Chiave && o.Byte == p.Byte &&
		o.Modificato.Equal(p.Modificato) && o.Cambiato.Equal(p.Cambiato) && os.SameFile(o.fi, p.fi)
}

// Oggetto è object_identity/1: ok solo per una chiave valida che nomina un file normale (un link non si segue) non vuoto.
// Tutto il resto (manca, è una cartella, un link, vuoto, non si legge) non è un oggetto: la raccolta lo lascia stare.
func (a *Archivio) Oggetto(k string) (Oggetto, bool) {
	if !ChiaveValida(k) {
		return Oggetto{}, false
	}
	fi, err := os.Lstat(filepath.Join(a.dir, k))
	if err != nil || !fi.Mode().IsRegular() || fi.Size() < 1 {
		return Oggetto{}, false
	}
	return Oggetto{Chiave: k, Byte: fi.Size(), Modificato: fi.ModTime().UTC(), Cambiato: cambiatoIl(fi).UTC(), fi: fi}, true
}

// Oggetti è list_objects/0: gli oggetti della cartella in ordine di nome; i temporanei «.upload-», i nomi che non sono
// una chiave e i file che non sono oggetti restano fuori. Una cartella che non c'è non ha oggetti; una cartella che non
// si legge è ErrSalvataggio (:storage_failed).
func (a *Archivio) Oggetti() ([]Oggetto, error) {
	ee, err := os.ReadDir(a.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, ErrSalvataggio
	}
	nomi := make([]string, 0, len(ee))
	for _, e := range ee {
		nomi = append(nomi, e.Name())
	}
	slices.Sort(nomi)
	var v []Oggetto
	for _, n := range nomi {
		if o, ok := a.Oggetto(n); ok {
			v = append(v, o)
		}
	}
	return v, nil
}

// Usata è referenced?/1: una riga di Riferimenti nomina la chiave k. Va bene sulla lettura e dentro una transazione.
func Usata(ctx context.Context, q db.Interrogatore, k string) (bool, error) {
	var usata bool
	err := q.QueryRowContext(ctx, interrogazioneUsata, k).Scan(&usata)
	return usata, err
}

// InCoda è deletion_pending?/1: la chiave k è già nella coda delle cancellazioni.
func InCoda(ctx context.Context, q db.Interrogatore, k string) (bool, error) {
	var c bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cancellazioni_media WHERE chiave = ?)`, k).Scan(&c)
	return c, err
}

// Righe è il database che dà più righe: la lettura o una transazione.
type Righe interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// interrogazioneUsateOInCoda sono tutte le chiavi che una riga di Riferimenti nomina, più quelle in coda: in una sola
// lettura, per scegliere le candidate senza una domanda per file (la transazione di ogni orfano ricontrolla con Usata e
// InCoda).
var interrogazioneUsateOInCoda = func() string {
	v := make([]string, 0, len(Riferimenti)+1)
	for _, r := range Riferimenti {
		v = append(v, "SELECT "+r.Colonna+" FROM "+r.Tabella+" WHERE "+r.Colonna+" IS NOT NULL")
	}
	v = append(v, "SELECT chiave FROM cancellazioni_media")
	return strings.Join(v, " UNION ")
}()

// UsateOInCoda sono le chiavi che una riga di Riferimenti nomina o che sono già in coda (referenced?/1 o
// deletion_pending?/1 per tutte insieme), lette su q.
func UsateOInCoda(ctx context.Context, q Righe) (map[string]bool, error) {
	rr, err := q.QueryContext(ctx, interrogazioneUsateOInCoda)
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for rr.Next() {
		var k string
		if err := rr.Scan(&k); err != nil {
			_ = rr.Close()
			return nil, err
		}
		m[k] = true
	}
	return m, errors.Join(rr.Err(), rr.Close())
}
