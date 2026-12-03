package vendite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io"
	"strconv"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/media"
)

// Le foto delle vendite per il personale (slice 151, VEN-08, VEN-09, VEN-10), come SalePhotos dello standalone a
// go-baseline (sale_photos.ex: attach/3, remove/3, visible/2 con il pubblico :staff, read_staff/4):
//   - FotoAllegata è attach/3: la foto si normalizza prima (MediaStore.normalize/1: JPEG di base senza metadati, come le
//     foto delle buste, imaging.Normalizza nel processo figlio), poi con il lucchetto dell'archivio e in una transazione:
//     la vendita fuori dal cestino (Repo.get con il filtro di prepare_query/3) e in bozza, la prima posizione libera fra
//     1 e MaxFotoBozza, il file nell'archivio per SHA-256, la riga di foto_vendite («photo» più l'estensione dei byte, il
//     tipo dei byte) e sale.photo_added con la posizione. Un rifiuto dopo il salvataggio lascia il file orfano: lo
//     raccoglie la pulizia della 144, come nello standalone;
//   - RimuoviFoto è remove/3: la vendita in bozza, la foto alla posizione scritta così (to_string/1: «01» non è la 1),
//     via la riga con sale.photo_removed e la posizione; il file resta (lo può usare una revisione: con lo stesso
//     indirizzo di contenuto, e la raccolta degli orfani della 144 conta foto_vendite e foto_revisioni_vendite);
//   - FotoVisibili è visible/2 con :staff, l'unica risposta per la griglia della scheda e per i byte: di una bozza le
//     foto della bozza, di una vendita emessa o chiusa quelle della revisione corrente (la più alta sigillata), mai le
//     foto della bozza; senza revisione sigillata nessuna (chiude, come lo standalone);
//   - LeggiFotoPersonale è read_staff/4: i byte si leggono fuori da ogni transazione, poi una riga
//     sale.staff_photo_viewed per ogni lettura, «ok» o «denied», con l'id della vendita e i dati {}; se la riga non si
//     scrive, un errore e niente byte (D-100).
// Nel registro dell'applicazione mai nomi, chiavi o byte delle foto.

// MaxFotoBozza sono le foto al più di una bozza (Enum.find(1..6, …) di attach/3).
const MaxFotoBozza = 6

// Gli errori delle foto (i motivi dello standalone).
var (
	ErrTroppeFoto     = errors.New("vendite: la bozza ha già sei foto")     // :photo_limit
	ErrFotoNonTrovata = errors.New("vendite: foto non trovata")             // :not_found
	ErrSenzaArchivio  = errors.New("vendite: archivio delle foto mancante") // la faccia senza i media
	// ErrFileCaricamento è il file del caricamento che non si legge: un guasto del disco, non una foto non valida.
	ErrFileCaricamento = errors.New("vendite: file del caricamento non letto")
)

// Normalizzatore fa la foto da salvare (imaging.Lavoratore; nei test la funzione nel processo).
type Normalizzatore interface {
	Normalizza(ctx context.Context, in []byte) ([]byte, error)
}

// ConFoto dà alle vendite l'archivio dei media e il normalizzatore delle foto.
func (v *Vendite) ConFoto(a *media.Archivio, n Normalizzatore) *Vendite {
	v.archivio, v.normalizzatore = a, n
	return v
}

// Foto è una foto della griglia (le colonne di list/3 dello standalone).
type Foto struct {
	Posizione          int64
	Chiave             string
	NomeFile, TipoMime string
}

// interrogatore è la lettura o una transazione.
type interrogatore interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// statoDi è Repo.get(Sale, id) per le foto: lo stato della vendita fuori dal cestino, o ErrVenditaNonTrovata.
func statoDi(ctx context.Context, q interrogatore, id int64) (string, error) {
	var stato string
	err := q.QueryRowContext(ctx, `SELECT stato FROM vendite WHERE id = ? AND cancellata_il IS NULL`, id).Scan(&stato)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrVenditaNonTrovata
	}
	return stato, err
}

// elencoFoto è list/3: le foto della tabella per il proprietario dato, nell'ordine della posizione.
func elencoFoto(ctx context.Context, q interrogatore, query string, id int64) ([]Foto, error) {
	righe, err := q.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = righe.Close() }()
	var v []Foto
	for righe.Next() {
		var f Foto
		if err := righe.Scan(&f.Posizione, &f.Chiave, &f.NomeFile, &f.TipoMime); err != nil {
			return nil, err
		}
		v = append(v, f)
	}
	return v, righe.Err()
}

const (
	queryFotoBozza = `SELECT posizione, chiave, nome_file, tipo_mime FROM foto_vendite WHERE vendita_id = ? ORDER BY posizione`
	queryFotoRev   = `SELECT posizione, chiave, nome_file, tipo_mime FROM foto_revisioni_vendite WHERE revisione_vendita_id = ?
		ORDER BY posizione`
)

// fotoPerStato è visible/2 con :staff per una vendita nello stato dato: la bozza le sue foto; le altre quelle della
// revisione corrente (current_revision/2: la più alta con il sigillo), nessuna senza.
func fotoPerStato(ctx context.Context, q interrogatore, id int64, stato string) ([]Foto, error) {
	if stato == StatoBozza {
		return elencoFoto(ctx, q, queryFotoBozza, id)
	}
	var rev int64
	err := q.QueryRowContext(ctx, `SELECT r.id FROM revisioni_vendite r JOIN sigilli_revisioni_vendite s
		ON s.revisione_vendita_id = r.id WHERE r.vendita_id = ? ORDER BY r.numero_revisione DESC LIMIT 1`, id).Scan(&rev)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return elencoFoto(ctx, q, queryFotoRev, rev)
}

// FotoVisibili è visible/2 con :staff per la vendita id: ErrVenditaNonTrovata se non c'è o è nel cestino. Lo stato e le
// foto si leggono nella stessa transazione di sola lettura (correzione dopo la revisione): un'emissione che arriva fra
// le due letture non può dare le foto della bozza di una vendita già emessa.
func (v *Vendite) FotoVisibili(ctx context.Context, id int64) ([]Foto, error) {
	tx, err := v.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	stato, err := statoDi(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return fotoPerStato(ctx, tx, id, stato)
}

// FotoAllegata è attach/3 per il file del caricamento percorso (già controllato dalla pagina: un file, un formato
// ammesso, al più imaging.MaxByteIngresso): dà la posizione della foto nuova. Gli errori: ErrFileCaricamento, quelli
// del normalizzatore (imaging.ErrImmagine, imaging.ErrRisorse), ErrVenditaNonTrovata, ErrNonInBozza, ErrTroppeFoto,
// quelli dell'archivio e del database (anche la riga d'audit che non si scrive: niente foto).
func (v *Vendite) FotoAllegata(ctx context.Context, id int64, percorso string, c audit.Contesto) (int64, error) {
	if v.archivio == nil || v.normalizzatore == nil {
		return 0, ErrSenzaArchivio
	}
	in, err := leggiCaricamento(percorso)
	if err != nil {
		return 0, errors.Join(ErrFileCaricamento, err)
	}
	out, err := v.normalizzatore.Normalizza(ctx, in)
	if err != nil {
		return 0, err
	}
	var pos int64
	err = v.archivio.ConLucchetto(func() error {
		var err error
		pos, err = v.scriviFoto(ctx, id, out, c)
		return err
	})
	return pos, err
}

// leggiCaricamento legge il file del caricamento senza seguire un link, al più imaging.MaxByteIngresso + 1 byte (un
// file cresciuto oltre il limite lo rifiuta il normalizzatore).
func leggiCaricamento(p string) ([]byte, error) {
	f, err := media.ApriInLettura(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // in sola lettura: niente da perdere
	return io.ReadAll(io.LimitReader(f, imaging.MaxByteIngresso+1))
}

// scriviFoto è la transazione di attach/3, con il lucchetto dell'archivio già preso.
func (v *Vendite) scriviFoto(ctx context.Context, id int64, b []byte, c audit.Contesto) (int64, error) {
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	stato, err := statoDi(ctx, tx, id)
	if err != nil {
		return 0, err
	}
	if stato != StatoBozza {
		return 0, ErrNonInBozza
	}
	ff, err := elencoFoto(ctx, tx, queryFotoBozza, id)
	if err != nil {
		return 0, err
	}
	pos := primaLibera(ff)
	if pos == 0 {
		return 0, ErrTroppeFoto
	}
	k, err := v.archivio.SalvaConLucchetto(b)
	if err != nil {
		return 0, err
	}
	h := sha256.Sum256(b)
	if _, err := tx.ExecContext(ctx, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256,
		creato_il) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, pos, k, "photo"+media.Estensione(b), media.TipoImmagine(b), len(b), h[:],
		v.adesso()); err != nil {
		return 0, err
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.photo_added", "sale", id, "ok", map[string]any{"position": pos}); err != nil {
		return 0, err
	}
	return pos, tx.Commit()
}

// primaLibera è la prima posizione fra 1 e MaxFotoBozza che nessuna foto usa; 0 se sono tutte prese.
func primaLibera(ff []Foto) int64 {
	prese := map[int64]bool{}
	for _, f := range ff {
		prese[f.Posizione] = true
	}
	for p := int64(1); p <= MaxFotoBozza; p++ {
		if !prese[p] {
			return p
		}
	}
	return 0
}

// RimuoviFoto è remove/3 per la posizione come arriva dall'indirizzo: ErrVenditaNonTrovata, ErrNonInBozza,
// ErrFotoNonTrovata, o l'errore del database (anche la riga d'audit: niente tolto).
func (v *Vendite) RimuoviFoto(ctx context.Context, id int64, posizione string, c audit.Contesto) error {
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	stato, err := statoDi(ctx, tx, id)
	if err != nil {
		return err
	}
	if stato != StatoBozza {
		return ErrNonInBozza
	}
	ff, err := elencoFoto(ctx, tx, queryFotoBozza, id)
	if err != nil {
		return err
	}
	f, ok := allaPosizione(ff, posizione)
	if !ok {
		return ErrFotoNonTrovata
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM foto_vendite WHERE vendita_id = ? AND posizione = ?`, id, f.Posizione); err != nil {
		return err
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.photo_removed", "sale", id, "ok", map[string]any{"position": f.Posizione}); err != nil {
		return err
	}
	return tx.Commit()
}

// allaPosizione è Enum.find(photos, &(to_string(&1.position) == position)): la posizione scritta come la scrive
// to_string/1 di un intero.
func allaPosizione(ff []Foto, posizione string) (Foto, bool) {
	for _, f := range ff {
		if strconv.FormatInt(f.Posizione, 10) == posizione {
			return f, true
		}
	}
	return Foto{}, false
}

// FotoLetta è la risposta di una lettura concessa: i byte e il loro tipo (image_type/1: dai byte soli, «application/
// octet-stream» se non hanno una firma nota).
type FotoLetta struct {
	Byte []byte
	Tipo string
}

// LeggiFotoPersonale è read_staff/4 per la vendita id (già letta dall'indirizzo) e la posizione com'è scritta: nil
// (con la riga «denied») se la vendita non c'è, è nel cestino, la foto non è fra quelle visibili o il file è guasto;
// un errore se la riga d'audit non si scrive, e allora niente byte.
func (v *Vendite) LeggiFotoPersonale(ctx context.Context, id int64, posizione string, c audit.Contesto) (*FotoLetta, error) {
	if v.archivio == nil {
		return nil, ErrSenzaArchivio
	}
	m, err := v.fotoAutorizzata(ctx, id, posizione)
	if err != nil {
		return nil, err
	}
	esito := "denied"
	if m != nil {
		esito = "ok"
	}
	if err := v.reg.Registra(ctx, c, "sale.staff_photo_viewed", "sale", id, esito, nil); err != nil {
		return nil, err
	}
	return m, nil
}

// fotoAutorizzata è authorized/4 con :staff, fuori da ogni transazione: nil se la foto non si dà.
func (v *Vendite) fotoAutorizzata(ctx context.Context, id int64, posizione string) (*FotoLetta, error) {
	ff, err := v.FotoVisibili(ctx, id)
	if errors.Is(err, ErrVenditaNonTrovata) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, ok := allaPosizione(ff, posizione)
	if !ok {
		return nil, nil
	}
	b, err := v.archivio.Leggi(f.Chiave)
	if err != nil {
		return nil, nil
	}
	return &FotoLetta{Byte: b, Tipo: media.TipoImmagine(b)}, nil
}
