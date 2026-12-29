package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Gli archivi di backup rimasti senza riga nel registro dopo un ritorno alla versione precedente (slice 271, D-265 e
// D-268). Il ritorno riporta il database a prima dell'aggiornamento e verifiche_backup con lui: gli archivi fatti dopo
// restano sulla chiavetta e sul server, e la rotazione, che toglie solo quelli che il registro conosce, non li
// toglierebbe mai. Lo standalone non ha né ritorno né rotazione.
//
//   - **Recupero** (recuperaRighe): il lavoro notturno, prima del suo primo giro, copia in archivi_solo_rotazione le
//     righe che mancano, da tutti i database messi da parte. Il database messo da parte non si apre: se ne apre una
//     copia temporanea. Nel lavoro notturno e non all'avvio di serve perché copiare e controllare un database non deve
//     ritardare la partenza né pesare mentre l'aiutante guarda se la versione rimessa risponde; e perché così non parte
//     dove il lavoro notturno non parte (demo, copia isolata, -senza-lavori-automatici, senza chiavetta).
//   - **Rotazione:** dopo le regole di sempre Ruota e ruota tolgono un archivio di quelli solo se è scaduto e se
//     percorso, byte e impronta ricalcolata combaciano. Ogni dubbio è un avviso e l'archivio resta; un errore qui non
//     è mai un errore della rotazione.
//   - **Orologio:** la scadenza vale solo se dal ritorno ci sono anche GiorniDopoIlRitorno turni di backup diversi
//     nello storico (siToglieDal). Un orologio andato avanti non li inventa, uno tornato indietro non fa scadere niente;
//     un ritorno con una data nel nome che non torna conta dal più tardo degli istanti conosciuti (istanteDelRitorno).
//     Il prezzo: le notti a PC spento allungano l'attesa di altrettanti giorni.

// GiorniDopoIlRitorno è per quanti giorni dal ritorno i suoi archivi non si toccano: la conservazione dei dati messi da
// parte (pulizia.GiorniConservazione; un test controlla che siano uguali).
const GiorniDopoIlRitorno = 90

// TempoMassimoImprontaRemota è il tempo massimo per rileggere dal server l'impronta di un archivio (uno per notte):
// bastano per 3,6 GB a 4 Mbit/s. Oltre l'archivio resta e si prova il prossimo la notte dopo.
const TempoMassimoImprontaRemota = 2 * time.Hour

// prefissoRecupero è il nome della cartella temporanea con la copia di un database messo da parte, nel volume dei dati
// (PulisciResti la riconosce).
const prefissoRecupero = ".recupero-backup-"

// messoDaParte è un database messo da parte da un ritorno.
type messoDaParte struct {
	id     string
	quando time.Time // l'ora nel nome
	file   string
}

// messiDaParte cerca nella cartella dei dati i database messi da parte: gestrip.db.dopo-… (ritorno automatico) e
// messi-da-parte/<…>/gestrip.db (torna-indietro), con i nomi stretti di scambio, senza seguire collegamenti. Una cartella
// senza gestrip.db è quella di un ritorno rientrato: il suo database è di nuovo quello in uso, non serve.
func messiDaParte(dati string) ([]messoDaParte, error) {
	var v []messoDaParte
	aggiungi := func(id string, quando time.Time, file string) error {
		fi, err := os.Lstat(file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case !fi.Mode().IsRegular():
			return fmt.Errorf("%s non è un file normale", file)
		}
		v = append(v, messoDaParte{id, quando, file})
		return nil
	}
	voci, err := os.ReadDir(dati)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, x := range voci {
		if id, quando, _, suffisso, ok := scambio.LeggiNomeDopo(x.Name()); ok && suffisso == "" {
			errs = append(errs, aggiungi(id, quando, filepath.Join(dati, x.Name())))
		}
		if x.Name() != scambio.CartellaMessiDaParte || !x.IsDir() {
			continue
		}
		messi := filepath.Join(dati, x.Name())
		sotto, err := os.ReadDir(messi)
		errs = append(errs, err)
		for _, y := range sotto {
			if id, quando, ok := scambio.LeggiNomeMessiDaParte(y.Name()); ok && y.IsDir() {
				errs = append(errs, aggiungi(id, quando, filepath.Join(messi, y.Name(), scambio.NomeDatabase)))
			}
		}
	}
	return v, errors.Join(errs...)
}

// istanteDelRitorno è da quando contano i 90 giorni: l'ora nel nome. Se è prima dell'ultimo istante del registro messo
// da parte l'orologio al ritorno era indietro (il ritorno viene dopo): allora il più tardo fra quell'istante e adesso.
func istanteDelRitorno(nome, ultimo, adesso time.Time) time.Time {
	if !nome.Before(ultimo) {
		return nome
	}
	if adesso.After(ultimo) {
		return adesso
	}
	return ultimo
}

// recuperaRighe copia in archivi_solo_rotazione le righe dei database messi da parte che mancano nel registro. fatto
// falso: il lucchetto dei backup è occupato, si riprova. Un database che non si legge non ferma gli altri. Vuole il
// lucchetto perché la cartella temporanea ha un nome che la pulizia dei resti toglie.
func (n *Notturno) recuperaRighe(ctx context.Context) (fatto bool, err error) {
	messi, err := messiDaParte(n.dati)
	if len(messi) == 0 {
		return true, err
	}
	l, errL := PrendiLucchetto(n.dati)
	if errors.Is(errL, ErrBackupInCorso) {
		return false, nil
	}
	if errL != nil {
		return true, errors.Join(err, errL)
	}
	defer func() { err = errors.Join(err, l.Rilascia()) }()
	for _, m := range messi {
		k, errM := n.recuperaDa(ctx, m)
		if errM != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", m.file, errM))
		}
		if k > 0 {
			n.log.Info("archivi di backup di prima di un ritorno annotati per la rotazione", "ritorno", m.id, "archivi", k)
		}
	}
	return true, err
}

func (n *Notturno) recuperaDa(ctx context.Context, m messoDaParte) (aggiunti int, err error) {
	tmp, err := copiaMessoDaParte(ctx, n.dati, m.file)
	if tmp != "" {
		defer func() {
			if errRm := os.RemoveAll(tmp); errRm != nil {
				err = errors.Join(err, fmt.Errorf("copia temporanea da togliere: %w", errRm))
			}
		}()
	}
	if err != nil {
		return 0, err
	}
	v, ultimo, err := db.ArchiviDellaCopia(ctx, filepath.Join(tmp, scambio.NomeDatabase))
	if err != nil {
		return 0, err
	}
	ritornato := istanteDelRitorno(m.quando, ultimo, n.o.Adesso())
	for i := range v {
		v[i].Ritorno, v[i].RitornatoIl, v[i].ScadeIl = m.id, ritornato, ritornato.AddDate(0, 0, GiorniDopoIlRitorno)
	}
	return db.AggiungiArchiviSoloRotazione(ctx, n.d, v)
}

// copiaMessoDaParte copia il database file con il suo -wal e il suo -journal (il -shm si rifà) in una cartella
// temporanea di dati, che dà anche con un errore dopo averla creata: la toglie chi chiama. Prima guarda lo spazio:
// due volte i file (il -wal torna dentro il database) più MargineSpazio. L'originale si apre solo in lettura; se
// cambia mentre si copia è un errore.
func copiaMessoDaParte(ctx context.Context, dati, file string) (tmp string, err error) {
	suffissi := []string{"", "-wal", "-journal"}
	guarda := func() ([]os.FileInfo, error) {
		v := make([]os.FileInfo, len(suffissi))
		for i, s := range suffissi {
			fi, err := os.Lstat(file + s)
			switch {
			case errors.Is(err, fs.ErrNotExist) && s != "":
				continue
			case err != nil:
				return nil, err
			case !fi.Mode().IsRegular():
				return nil, fmt.Errorf("%s non è un file normale", file+s)
			}
			v[i] = fi
		}
		return v, nil
	}
	prima, err := guarda()
	if err != nil {
		return "", err
	}
	var serve uint64 = MargineSpazio
	for _, fi := range prima {
		if fi != nil {
			serve += 2 * uint64(fi.Size())
		}
	}
	libero, err := spazioLibero(dati)
	if err != nil {
		return "", fmt.Errorf("spazio libero non leggibile: %w", err)
	}
	if libero < serve {
		return "", fmt.Errorf("%w: servono %d byte, ce ne sono %d", ErrSpazio, serve, libero)
	}
	if tmp, err = os.MkdirTemp(dati, prefissoRecupero); err != nil { // 0700
		return "", err
	}
	for i, s := range suffissi {
		if prima[i] == nil {
			continue
		}
		if err := copiaFile(ctx, file+s, filepath.Join(tmp, scambio.NomeDatabase+s)); err != nil {
			return tmp, err
		}
	}
	if dopoCopiaMesso != nil {
		dopoCopiaMesso(tmp)
	}
	dopo, err := guarda()
	if err != nil {
		return tmp, err
	}
	for i := range suffissi {
		a, b := prima[i], dopo[i]
		if (a == nil) != (b == nil) || a != nil && (!os.SameFile(a, b) || a.Size() != b.Size() || !a.ModTime().Equal(b.ModTime())) {
			return tmp, fmt.Errorf("%s è cambiato mentre si copiava", file+suffissi[i])
		}
	}
	return tmp, nil
}

// dopoCopiaMesso, solo nei test, gira dopo la copia di un database messo da parte, prima di riguardarlo.
var dopoCopiaMesso func(tmp string)

func copiaFile(ctx context.Context, da, a string) error {
	f, err := apriSenzaCollegamenti(da)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // sola lettura
	w, err := os.OpenFile(a, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, lettoreConContesto{ctx: ctx, r: f})
	return errors.Join(err, w.Close())
}

// recuperoProtetto fa recuperaRighe quando serve: al primo giro del lavoro notturno e, se qualcosa non è andato, una
// volta al giorno. Un errore o un panico è una riga di avviso.
func (n *Notturno) recuperoProtetto(ctx context.Context) {
	oggi := clock.DataDi(n.o.Adesso())
	if n.lavoroSpento || n.recuperato || n.recuperoProvato == oggi {
		return
	}
	defer func() {
		if v := recover(); v != nil {
			n.recuperoProvato = oggi
			n.log.Error("archivi di backup di prima di un ritorno: recupero interrotto da un panico", "tipo", fmt.Sprintf("%T", v),
				"stack", string(debug.Stack()))
		}
	}()
	fatto, err := n.recuperaRighe(ctx)
	switch {
	case !fatto || ctx.Err() != nil:
		return
	case err != nil:
		n.recuperoProvato = oggi
		n.log.Warn("archivi di backup di prima di un ritorno non annotati tutti: per ora restano, riprovo domani", "motivo", err.Error())
	default:
		n.recuperato = true
	}
}

// diPrima è un archivio presente nella destinazione che verifiche_backup non conosce e archivi_solo_rotazione sì.
type diPrima struct {
	archivioInCartella
	righe []db.ArchivioSoloRotazione // tutte quelle del suo percorso, anche con altri byte
	buone []db.ArchivioSoloRotazione // quelle con i suoi byte e l'impronta mai risultata diversa
}

// scegliDiPrima sceglie fra gli archivi aa quelli di prima di un ritorno. conosciuto dice se verifiche_backup ha una riga
// con quel percorso, anche con altri byte (un dubbio: resta); suo se una riga della tabella è di quel nome.
func scegliDiPrima(aa []archivioInCartella, righe []db.ArchivioSoloRotazione, conosciuto func(nome string) bool,
	suo func(r db.ArchivioSoloRotazione, nome string) bool) []diPrima {
	var v []diPrima
	for _, a := range aa {
		if a.registrato || conosciuto(a.voce.nome) {
			continue
		}
		p := diPrima{archivioInCartella: a}
		for _, r := range righe {
			if !suo(r, a.voce.nome) {
				continue
			}
			p.righe = append(p.righe, r)
			if r.Byte == a.voce.byte && !r.Diverso {
				p.buone = append(p.buone, r)
			}
		}
		if len(p.buone) > 0 {
			v = append(v, p)
		}
	}
	return v
}

// siToglieDal è il primo istante in cui l'archivio si può togliere, visto adesso: la scadenza più tarda delle sue righe,
// e mai prima che dal ritorno ci siano GiorniDopoIlRitorno turni di backup (se ne mancano k, fra k giorni).
func (p diPrima) siToglieDal(ctx context.Context, q db.Interrogatore, adesso time.Time) (time.Time, error) {
	var dal time.Time
	for _, r := range p.righe {
		notti, err := db.NottiDiBackup(ctx, q, r.RitornatoIl, adesso)
		if err != nil {
			return time.Time{}, err
		}
		t := r.ScadeIl
		if notti < GiorniDopoIlRitorno {
			if x := adesso.AddDate(0, 0, GiorniDopoIlRitorno-notti); x.After(t) {
				t = x
			}
		}
		if t.After(dal) {
			dal = t
		}
	}
	return dal, nil
}

// scaduti tiene, di v, gli archivi che adesso si possono togliere.
func scaduti(ctx context.Context, q db.Interrogatore, v []diPrima, adesso time.Time) ([]diPrima, error) {
	var s []diPrima
	for _, p := range v {
		dal, err := p.siToglieDal(ctx, q, adesso)
		if err != nil {
			return nil, err
		}
		if !adesso.Before(dal) {
			s = append(s, p)
		}
	}
	return s, nil
}

func (p diPrima) id() []int64 {
	var v []int64
	for _, r := range p.buone {
		v = append(v, r.ID)
	}
	return v
}

// haImpronta dice se l'impronta è quella di una delle sue righe.
func (p diPrima) haImpronta(sha string) bool {
	return slices.ContainsFunc(p.buone, func(r db.ArchivioSoloRotazione) bool { return r.SHA256 == sha })
}

// togliDiPrima toglie dalla chiavetta gli archivi di prima di un ritorno scaduti, fra quelli (aa) che Ruota ha guardato.
// Di ognuno rilegge tutti i byte dal file aperto nella cartella bloccata, che dev'essere quello dell'elenco prima e dopo
// la lettura. Un dubbio o un errore è un avviso in e, e l'archivio resta.
func (d *Destinazione) togliDiPrima(ctx context.Context, q *db.DB, registro []db.ArchivioRegistrato, aa []archivioInCartella,
	adesso time.Time, e *EsitoRotazione) {
	v, err := d.diPrima(ctx, q, registro, aa)
	if err == nil {
		v, err = scaduti(ctx, q.Lettura, v, adesso)
	}
	if err != nil {
		e.avvisa("archivi di prima di un ritorno non guardati: %v", err)
		return
	}
	for _, p := range v {
		n := p.voce.nome
		sha, err := d.improntaDi(ctx, p.voce)
		if err != nil {
			e.avvisa("%s, di prima di un ritorno, resta: %v", n, err)
			continue
		}
		if !p.haImpronta(sha) {
			e.avvisa("%s, di prima di un ritorno, resta: il contenuto non è quello registrato", n)
			if err := db.SegnaArchiviDiversi(ctx, q, p.id(), adesso); err != nil {
				e.avvisa("%s: %v", n, err)
			}
			continue
		}
		if primaDiTogliereArchivio != nil {
			primaDiTogliereArchivio(n)
		}
		if w, err := guardaVoce(d.d, n); err != nil || w != p.voce {
			e.avvisa("%s, di prima di un ritorno, resta: è cambiato mentre si controllava", n)
			continue
		}
		if err := togliVoce(d.d, n); err != nil {
			e.avvisa("%s, di prima di un ritorno, resta: %v", n, err)
			continue
		}
		e.toltoDiPrima(n)
	}
}

// diPrima sono gli archivi di prima di un ritorno fra quelli della chiavetta.
func (d *Destinazione) diPrima(ctx context.Context, q *db.DB, registro []db.ArchivioRegistrato, aa []archivioInCartella) ([]diPrima, error) {
	righe, err := db.ArchiviSoloRotazione(ctx, q.Lettura, db.DestinazioneChiavetta)
	if err != nil {
		return nil, err
	}
	return scegliDiPrima(aa, righe,
		func(n string) bool {
			return slices.ContainsFunc(registro, func(r db.ArchivioRegistrato) bool { return r.Archivio == filepath.Join(d.Cartella, n) })
		},
		func(r db.ArchivioSoloRotazione, n string) bool { return r.Archivio == filepath.Join(d.Cartella, n) }), nil
}

// improntaDi rilegge lo SHA-256 dell'archivio v: il file aperto è quello visto, prima e dopo la lettura.
func (d *Destinazione) improntaDi(ctx context.Context, v voceCartella) (string, error) {
	f, err := apriNome(d.d, v.nome)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // sola lettura
	if w, err := guardaAperto(f, v.nome); err != nil || w != v {
		return "", errors.Join(errors.New("non è più il file dell'elenco"), err)
	}
	h := sha256.New()
	if _, err := io.Copy(h, lettoreConContesto{ctx: ctx, r: f}); err != nil {
		return "", err
	}
	if w, err := guardaAperto(f, v.nome); err != nil || w != v {
		return "", errors.Join(errors.New("è cambiato mentre si leggeva"), err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// togliDiPrima è quella della chiavetta per la cartella remota, ma prova un archivio solo per notte: rileggerlo vuol
// dire scaricarlo tutto (a flusso, niente su disco), in al più tempoImpronta. Si comincia da quello provato meno di
// recente, segnato prima di cominciare: uno che non si riesce mai a leggere non ferma gli altri. visti sono le voci
// dell'elenco, registro le righe «sftp» della cartella. SFTP non dà l'inode: il file si riconosce, come nella
// rotazione di sempre, da tipo, byte e ora di modifica.
func (s *sessione) togliDiPrima(ctx context.Context, q *db.DB, cartella string, registro []db.ArchivioRegistrato,
	aa []archivioInCartella, visti map[string]os.FileInfo, adesso time.Time, e *EsitoRotazione) {
	righe, err := db.ArchiviSoloRotazione(ctx, q.Lettura, db.DestinazioneSFTP)
	var v []diPrima
	if err == nil {
		v, err = scaduti(ctx, q.Lettura, scegliDiPrima(aa, righe,
			func(n string) bool {
				return slices.ContainsFunc(registro, func(r db.ArchivioRegistrato) bool { return path.Base(r.Archivio) == n })
			},
			func(r db.ArchivioSoloRotazione, n string) bool {
				return path.Base(r.Archivio) == n && db.StessaCartellaRemota(path.Dir(r.Archivio), cartella)
			}), adesso)
	}
	if err != nil {
		e.avvisa("archivi remoti di prima di un ritorno non guardati: %v", err)
		return
	}
	if len(v) == 0 {
		return
	}
	provato := func(p diPrima) time.Time {
		return slices.MaxFunc(p.buone, func(a, b db.ArchivioSoloRotazione) int { return a.ProvatoIl.Compare(b.ProvatoIl) }).ProvatoIl
	}
	p := slices.MinFunc(v, func(a, b diPrima) int {
		if c := provato(a).Compare(provato(b)); c != 0 {
			return c
		}
		return a.t.Compare(b.t)
	})
	n := p.voce.nome
	if err := db.SegnaArchiviProvati(ctx, q, p.id(), adesso); err != nil {
		e.avvisa("%s sul server, di prima di un ritorno, resta: %v", n, err)
		return
	}
	prima, sulServer := visti[n], path.Join(cartella, n)
	uguale := func(fi os.FileInfo) bool {
		return fi.Mode().IsRegular() && fi.Size() == prima.Size() && fi.ModTime().Equal(prima.ModTime())
	}
	sha, err := s.improntaDi(ctx, sulServer, prima.Size(), uguale)
	if err != nil {
		e.avvisa("%s sul server, di prima di un ritorno, resta: %v", n, senzaIndirizzo(s.causa(err)))
		return
	}
	if !p.haImpronta(sha) {
		e.avvisa("%s sul server, di prima di un ritorno, resta: il contenuto non è quello registrato", n)
		if err := db.SegnaArchiviDiversi(ctx, q, p.id(), adesso); err != nil {
			e.avvisa("%s: %v", n, err)
		}
		return
	}
	if primaDiTogliereRemoto != nil {
		primaDiTogliereRemoto(n)
	}
	if fi, err := s.sftp.Lstat(sulServer); err != nil || !uguale(fi) {
		e.avvisa("%s sul server, di prima di un ritorno, resta: è cambiato mentre si controllava", n)
		return
	}
	if err := s.sftp.Remove(sulServer); err != nil {
		e.avvisa("%s sul server, di prima di un ritorno, resta: %v", n, senzaIndirizzo(s.causa(err)))
		return
	}
	e.toltoDiPrima(n)
}

// errTempoImpronta: la rilettura di un archivio remoto è durata più di tempoImpronta.
var errTempoImpronta = errors.New("rileggerlo dura più del tempo massimo")

// improntaDi scarica il file p del server calcolando lo SHA-256, senza scrivere niente. Il file aperto dev'essere uguale
// a quello dell'elenco, e i byte quelli attesi. Un server zitto lo ferma il sorvegliante.
func (s *sessione) improntaDi(ctx context.Context, p string, byte int64, uguale func(os.FileInfo) bool) (string, error) {
	ctx, annulla := context.WithTimeoutCause(ctx, s.tempoImpronta, errTempoImpronta)
	defer annulla()
	f, err := s.sftp.Open(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // sola lettura
	if fi, err := f.Stat(); err != nil || !uguale(fi) {
		return "", errors.Join(errors.New("non è più il file dell'elenco"), err)
	}
	h := sha256.New()
	n, err := f.WriteTo(&scrittoreConTetto{w: scrittoreConContesto{ctx: ctx, w: h}, resta: byte})
	if err != nil {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		return "", err
	}
	if n != byte {
		return "", fmt.Errorf("letti %d byte invece di %d", n, byte)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// inizioDiPrima apre la frase sugli archivi di prima di un ritorno nel motivo di un backup fallito: Problemi la riconosce
// nello storico e la porta nell'avviso.
const inizioDiPrima = "Sulla chiavetta "

// conArchiviDiPrima aggiunge all'errore di un backup che non ci sta sulla chiavetta quanti archivi di prima di un ritorno
// ci sono, quanto occupano e da quando si tolgono da soli. Non cancella niente e non dice al titolare di farlo. Se non
// si riesce a contarli l'errore resta com'è.
func (d *Destinazione) conArchiviDiPrima(ctx context.Context, q *db.DB, adesso time.Time, errPieno error) error {
	if !errors.Is(errPieno, ErrSpazioDestinazione) && !errors.Is(errPieno, syscall.ENOSPC) {
		return errPieno
	}
	registro, err := db.ArchiviNellaCartella(ctx, q.Lettura, d.Cartella)
	if err != nil {
		return errPieno
	}
	nomi, err := nomiDi(d.d)
	if err != nil {
		return errPieno
	}
	var aa []archivioInCartella
	for _, n := range nomi {
		t, ok := istanteDelNome(reArchivio, n)
		if !ok {
			continue
		}
		if v, err := guardaVoce(d.d, n); err == nil && v.normale && v.id.dev == d.id.dev {
			aa = append(aa, archivioInCartella{voce: v, t: t})
		}
	}
	v, err := d.diPrima(ctx, q, registro, aa)
	if err != nil || len(v) == 0 {
		return errPieno
	}
	var byte int64
	var primo time.Time
	for _, p := range v {
		dal, err := p.siToglieDal(ctx, q.Lettura, adesso)
		if err != nil {
			return errPieno
		}
		if primo.IsZero() || dal.Before(primo) {
			primo = dal
		}
		byte += p.voce.byte
	}
	return fmt.Errorf("%w. %s", errPieno, testoDiPrima(len(v), byte, primo, adesso))
}

// testoDiPrima è la frase per il titolare. I GB sono quelli delle chiavette (10^9). «Dopo un backup riuscito» perché la
// rotazione parte solo da lì: finché la chiavetta è piena non si toglie niente da solo, e il posto lo fa l'assistenza.
func testoDiPrima(quanti int, byte int64, dal, adesso time.Time) string {
	cosa := "ci sono " + strconv.Itoa(quanti) + " backup"
	si, da := "si tolgono", "da soli"
	if quanti == 1 {
		cosa, si, da = "c'è 1 backup", "si toglie", "da solo"
	}
	gb := "meno di 0,1 GB"
	if byte >= 1e8 {
		gb = strings.Replace(strconv.FormatFloat(float64(byte)/1e9, 'f', 1, 64), ".", ",", 1) + " GB"
	}
	quando := "dal " + clock.Locale(dal).Format("02/01/2006") + ", dopo un backup riuscito"
	if !adesso.Before(dal) {
		quando = "dopo il prossimo backup riuscito"
	}
	return inizioDiPrima + cosa + " di prima di un ritorno alla versione precedente (" + gb + "): " + si + " " + da + " " + quando +
		". Per avere posto prima chiama l'assistenza."
}
