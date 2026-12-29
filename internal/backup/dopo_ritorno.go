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
	"regexp"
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
//   - **Orologio:** la scadenza vale solo se dal ritorno ci sono anche GiorniDopoIlRitorno turni diversi con un
//     backup riuscito nello storico (siToglieDal). Un orologio andato avanti non li inventa, uno tornato indietro non fa
//     scadere niente;
//     un ritorno con una data nel nome che non torna conta dal più tardo degli istanti conosciuti (istanteDelRitorno).
//     Il prezzo: le notti a PC spento, o con il backup fallito, allungano l'attesa di altrettanti giorni.

// GiorniDopoIlRitorno è per quanti giorni dal ritorno i suoi archivi non si toccano: la conservazione dei dati messi da
// parte (pulizia.GiorniConservazione; un test controlla che siano uguali).
const GiorniDopoIlRitorno = 90

// TempoMassimoImprontaRemota è il tempo massimo per rileggere dal server l'impronta di un archivio (uno per turno):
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
// messi-da-parte/<…>/gestrip.db (torna-indietro), con i nomi stretti di scambio. Che siano file normali lo guarda
// copiaMessoDaParte. Una cartella senza gestrip.db è quella di un ritorno rientrato: il suo database è di nuovo quello
// in uso, non serve.
func messiDaParte(dati string) ([]messoDaParte, error) {
	var v []messoDaParte
	aggiungi := func(id string, quando time.Time, file string) error {
		if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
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

// recuperaRighe copia in archivi_solo_rotazione le righe dei database messi da parte che mancano nel registro; un
// ritorno già annotato non si ricopia. fatto
// falso: il lucchetto dei backup è occupato, si riprova. Un database che non si legge non ferma gli altri. Vuole il
// lucchetto perché la cartella temporanea ha un nome che la pulizia dei resti toglie.
func (n *Notturno) recuperaRighe(ctx context.Context) (fatto bool, err error) {
	tutti, err := messiDaParte(n.dati)
	var messi []messoDaParte
	for _, m := range tutti {
		gia, errG := db.RitornoAnnotato(ctx, n.d.Lettura, m.id)
		err = errors.Join(err, errG)
		if errG == nil && !gia {
			messi = append(messi, m)
		}
	}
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
// con quel percorso, anche con altri byte (un dubbio: resta); suo se una riga della tabella è di quel nome. Un percorso
// da cui la rotazione ha già tolto un archivio non si guarda più: quello che c'è adesso l'ha messo qualcuno.
func scegliDiPrima(aa []archivioInCartella, righe []db.ArchivioSoloRotazione, conosciuto func(nome string) bool,
	suo func(r db.ArchivioSoloRotazione, nome string) bool) []diPrima {
	var v []diPrima
	for _, a := range aa {
		if conosciuto(a.voce.nome) {
			continue
		}
		p, tolto := diPrima{archivioInCartella: a}, false
		for _, r := range righe {
			if !suo(r, a.voce.nome) {
				continue
			}
			tolto = tolto || r.Tolto
			p.righe = append(p.righe, r)
			if r.Byte == a.voce.byte && !r.Diverso {
				p.buone = append(p.buone, r)
			}
		}
		if len(p.buone) > 0 && !tolto {
			v = append(v, p)
		}
	}
	return v
}

// siToglieDal è il primo istante in cui l'archivio si può togliere, visto adesso: la scadenza più tarda delle sue righe,
// e mai prima che dal ritorno ci siano GiorniDopoIlRitorno turni con un backup riuscito (se ne mancano k, fra k giorni).
func (p diPrima) siToglieDal(ctx context.Context, q db.Interrogatore, adesso time.Time) (time.Time, error) {
	var dal time.Time
	for _, r := range p.righe {
		notti, err := db.NottiConBackup(ctx, q, r.RitornatoIl, adesso)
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

// scaduti tiene, di v, gli archivi che adesso si possono togliere. È un errore, e non si toglie niente:
//   - con un'ora nel futuro nel registro dei backup: l'orologio di adesso non è affidabile (la rotazione di sempre si
//     ferma solo se il file di quella riga c'è ancora);
//   - se nella destinazione manca uno dei 7 + 4 (settePiuQuattro).
func scaduti(ctx context.Context, q db.Interrogatore, v []diPrima, registro []db.ArchivioRegistrato, presenti []archivioInCartella,
	adesso time.Time) ([]diPrima, error) {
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
	if len(s) == 0 {
		return nil, nil
	}
	if _, avanti, err := db.IstantiRegistroBackup(ctx, q); err != nil {
		return nil, err
	} else if avanti.After(adesso) {
		return nil, errors.New("nel registro dei backup c'è un'ora nel futuro (orologio?)")
	}
	if err := settePiuQuattro(registro, presenti); err != nil {
		return nil, err
	}
	return s, nil
}

// settePiuQuattro è un errore se nella destinazione non ci sono, con i byte giusti, tutti gli archivi che la rotazione
// vuole tenere secondo il registro (le righe della cartella). daTenere di solito sceglie fra i file presenti e non si
// accorge di quelli che mancano: su una chiavetta cambiata, con sopra le copie dei vecchi e un backup solo, i vecchi
// sono tutto quello che c'è. Un archivio che manca smette di contare quando esce dalla finestra: al più 7 giorni di
// backup e poi 4 settimane.
func settePiuQuattro(registro []db.ArchivioRegistrato, presenti []archivioInCartella) error {
	byte := map[string]int64{}
	for _, r := range registro { // in ordine di id: vale l'ultima verifica
		if r.Riuscita {
			byte[path.Base(r.Archivio)] = r.Byte
		}
	}
	var aa []archivioInCartella
	for n, b := range byte {
		if t, ok := istanteDelNome(reArchivio, n); ok {
			aa = append(aa, archivioInCartella{voce: voceCartella{nome: n, byte: b}, t: t, verificato: true})
		}
	}
	slices.SortFunc(aa, func(a, b archivioInCartella) int { return b.t.Compare(a.t) })
	mancano := 0
	for n := range daTenere(aa, fusoRotazione) {
		if !slices.ContainsFunc(presenti, func(p archivioInCartella) bool {
			return p.voce.nome == n && p.voce.normale && p.voce.byte == byte[n]
		}) {
			mancano++
		}
	}
	if mancano > 0 {
		return fmt.Errorf("dei backup da tenere (7 + 4) ne mancano %d", mancano)
	}
	return nil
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

// prossimo è l'archivio da rileggere adesso: quello provato meno di recente, poi il più vecchio.
func prossimo(v []diPrima) diPrima {
	provato := func(p diPrima) time.Time {
		return slices.MaxFunc(p.buone, func(a, b db.ArchivioSoloRotazione) int { return a.ProvatoIl.Compare(b.ProvatoIl) }).ProvatoIl
	}
	return slices.MinFunc(v, func(a, b diPrima) int {
		if c := provato(a).Compare(provato(b)); c != 0 {
			return c
		}
		return a.t.Compare(b.t)
	})
}

// togli rilegge l'archivio p con impronta e, se è uno di quelli registrati, lo cancella con cancella. Un dubbio o un
// errore è un avviso in e, e l'archivio resta. Prima di leggere si segna provato: uno che non si riesce mai a leggere
// non ferma gli altri. Prima di cancellare si segna tolto: se la corrente manca in mezzo l'archivio resta per sempre, ma
// una copia rimessa lì da qualcuno non si cancella mai. La lettura può durare ore: pronto rifà tutti i controlli su
// quello che c'è adesso; si chiede prima del segno, per non consumare la riga, e di nuovo subito prima di cancellare.
func (p diPrima) togli(ctx context.Context, q *db.DB, adesso time.Time, e *EsitoRotazione, impronta func() (string, error),
	pronto func() error, ultimo func(nome string), cancella func() error) {
	n := p.voce.nome
	resta := func(err error) { e.avvisa("%s, di prima di un ritorno, resta: %v", n, err) }
	if err := db.SegnaArchiviProvati(ctx, q, p.id(), adesso); err != nil {
		resta(err)
		return
	}
	sha, err := impronta()
	if err != nil {
		resta(err)
		return
	}
	if !p.haImpronta(sha) {
		resta(errors.New("il contenuto non è quello registrato"))
		if err := db.SegnaArchiviDiversi(ctx, q, p.id(), adesso); err != nil {
			e.avvisa("%s: %v", n, err)
		}
		return
	}
	controlla := func() error {
		err := pronto()
		if fermo := context.Cause(ctx); fermo != nil { // anche arrivato durante pronto
			return fermo
		}
		return err
	}
	if err := controlla(); err != nil {
		resta(err)
		return
	}
	if err := db.SegnaArchiviTolti(ctx, q, p.id(), adesso); err != nil {
		resta(err)
		return
	}
	if ultimo != nil {
		ultimo(n)
	}
	if err := controlla(); err != nil {
		resta(err)
		return
	}
	if err := cancella(); err != nil {
		resta(err)
		return
	}
	e.toltoDiPrima(n)
}

// Gli errori di pronto.
var (
	errNuovoCambiato  = errors.New("il backup appena fatto non c'è più o è cambiato")
	errCambiato       = errors.New("è cambiato mentre si controllava")
	errNonScaduto     = errors.New("adesso non è più scaduto (orologio?)")
	errRemotoCambiato = errors.New("la copia remota è stata spenta o cambiata")
)

// ancoraScaduto rifà i controlli di scaduti per il solo p, con gli archivi presenti e l'ora riletti.
func ancoraScaduto(ctx context.Context, q db.Interrogatore, p diPrima, registro []db.ArchivioRegistrato, presenti []archivioInCartella,
	adesso time.Time) error {
	v, err := scaduti(ctx, q, []diPrima{p}, registro, presenti, adesso)
	if err == nil && len(v) == 0 {
		err = errNonScaduto
	}
	return err
}

// presenti rilegge gli archivi della chiavetta, nella cartella bloccata.
func (d *Destinazione) presenti() ([]archivioInCartella, error) {
	nomi, err := nomiDi(d.d)
	if err != nil {
		return nil, err
	}
	var aa []archivioInCartella
	for _, n := range nomi {
		t, ok := istanteDelNome(reArchivio, n)
		if !ok {
			continue
		}
		v, err := guardaVoce(d.d, n)
		if err != nil {
			return nil, err
		}
		if v.id.dev == d.id.dev {
			aa = append(aa, archivioInCartella{voce: v, t: t})
		}
	}
	return aa, nil
}

// togliDiPrima toglie dalla chiavetta un archivio di prima di un ritorno scaduto, fra quelli (aa) che Ruota ha guardato:
// uno per backup, perché rileggerli tutti ritarderebbe la copia remota di ore. nuovo è il nome del backup appena fatto.
// Il file riletto è quello aperto nella cartella bloccata, e dev'essere quello dell'elenco prima e dopo la lettura.
func (d *Destinazione) togliDiPrima(ctx context.Context, q *db.DB, registro []db.ArchivioRegistrato, aa []archivioInCartella,
	nuovo string, o clock.Orologio, e *EsitoRotazione) {
	adesso := o.Adesso()
	v, err := d.diPrima(ctx, q, registro, aa)
	if err == nil {
		// aa ha ancora gli archivi appena tolti da Ruota, ma fra i 7 + 4 non ce n'è nessuno: se quelli scelti dal registro
		// ci sono tutti, daTenere li aveva scelti anche fra i presenti.
		v, err = scaduti(ctx, q.Lettura, v, registro, aa, adesso)
	}
	if err != nil {
		e.avvisa("archivi di prima di un ritorno non toccati: %v", err)
		return
	}
	if len(v) == 0 {
		return
	}
	// Ruota l'ha già trovato.
	visto := aa[slices.IndexFunc(aa, func(a archivioInCartella) bool { return a.voce.nome == nuovo })].voce
	p := prossimo(v)
	p.togli(ctx, q, adesso, e, func() (string, error) { return d.improntaDi(ctx, p.voce) },
		func() error {
			presenti, err := d.presenti()
			if err != nil {
				return err
			}
			if w, err := guardaVoce(d.d, nuovo); err != nil || w != visto {
				return errNuovoCambiato
			}
			if w, err := guardaVoce(d.d, p.voce.nome); err != nil || w != p.voce {
				return errCambiato
			}
			return ancoraScaduto(ctx, q.Lettura, p, registro, presenti, o.Adesso())
		}, primaDiTogliereArchivio, func() error { return togliVoce(d.d, p.voce.nome) })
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

// TogliDiPrima toglie dal server un archivio di prima di un ritorno scaduto, dopo la copia remota riuscita (copia) di
// ris e la sua rotazione. Uno per turno di backup (ora è l'ora del backup), anche con «Esegui adesso», il comando o un
// riavvio: rileggerlo vuol dire scaricarlo tutto (a flusso, niente su disco). Ha una connessione sua, aperta solo se in
// tabella c'è qualcosa di scaduto che quella rotazione ha visto e lasciato, che il sorvegliante chiude dopo
// TempoImpronta: finisce così qualunque operazione in corso, anche con un server che risponde piano. Si fa dopo aver
// scritto le righe della copia e del backup, che in quelle ore non devono sembrare mancanti né perdersi con la
// corrente. Un dubbio o un errore è un avviso, e l'archivio resta. SFTP non dà l'inode: il file si riconosce, come
// nella rotazione di sempre, da tipo, byte e ora di modifica.
func (r *Remoto) TogliDiPrima(ctx context.Context, q *db.DB, copia EsitoCopiaRemota, ris Risultato, ora time.Duration,
	adesso clock.Orologio) (e EsitoRotazione) {
	nonToccati := func(err error) EsitoRotazione {
		e.avvisa("archivi di prima di un ritorno sul server non toccati: %v", err)
		return e
	}
	cartella, inizio := r.Config.Cartella, adesso.Adesso()
	righe, err := db.ArchiviSoloRotazione(ctx, q.Lettura, db.DestinazioneSFTP)
	if err != nil {
		return nonToccati(err)
	}
	daProvare := false
	for _, x := range righe {
		if !x.ProvatoIl.IsZero() && Turno(x.ProvatoIl, ora) == Turno(inizio, ora) {
			return e
		}
		daProvare = daProvare || !x.Tolto && !x.Diverso && !inizio.Before(x.ScadeIl) &&
			slices.Contains(copia.Rotazione.Lasciati, path.Base(x.Archivio))
	}
	if !daProvare {
		return e
	}
	registro, err := db.ArchiviRemotiNellaCartella(ctx, q.Lettura, cartella)
	if err != nil {
		return nonToccati(err)
	}
	firma, err := LeggiChiaveSFTP(r.Dati)
	if err != nil {
		return nonToccati(err)
	}
	ctx, annulla := context.WithTimeoutCause(ctx, durataODi(r.TempoImpronta, TempoMassimoImprontaRemota), errTempoMassimo)
	defer annulla()
	s, err := r.collega(ctx, firma)
	if err != nil {
		return nonToccati(senzaIndirizzo(err))
	}
	defer s.chiudi()
	elenco := func() (aa []archivioInCartella, visti map[string]os.FileInfo, err error) {
		if err := s.cartella(cartella); err != nil { // non un collegamento, come in Copia
			return nil, nil, senzaIndirizzo(err)
		}
		voci, err := s.sftp.ReadDir(cartella)
		if err != nil {
			return nil, nil, senzaIndirizzo(s.causa(err))
		}
		visti = map[string]os.FileInfo{}
		for _, fi := range voci {
			if t, ok := istanteDelNome(reArchivio, fi.Name()); ok && fi.Mode().IsRegular() {
				visti[fi.Name()] = fi
				aa = append(aa, archivioInCartella{voce: voceCartella{nome: fi.Name(), normale: true, byte: fi.Size()}, t: t})
			}
		}
		return aa, visti, nil
	}
	aa, visti, err := elenco()
	if err != nil {
		return nonToccati(err)
	}
	nuovo := path.Base(copia.Archivio)
	if fi := visti[nuovo]; fi == nil || fi.Size() != ris.ByteCifrati {
		return nonToccati(errNuovoCambiato)
	}
	v, err := scaduti(ctx, q.Lettura, scegliDiPrima(aa, righe,
		func(n string) bool {
			return slices.ContainsFunc(registro, func(r db.ArchivioRegistrato) bool { return path.Base(r.Archivio) == n })
		},
		func(r db.ArchivioSoloRotazione, n string) bool {
			return path.Base(r.Archivio) == n && db.StessaCartellaRemota(path.Dir(r.Archivio), cartella)
		}), registro, aa, inizio)
	if err != nil {
		return nonToccati(err)
	}
	if len(v) == 0 {
		return e
	}
	uguale := func(n string, fi os.FileInfo) bool {
		return fi.Mode().IsRegular() && fi.Size() == visti[n].Size() && fi.ModTime().Equal(visti[n].ModTime())
	}
	p := prossimo(v)
	n := p.voce.nome
	p.togli(ctx, q, inizio, &e, func() (string, error) {
		sha, err := s.improntaDi(path.Join(cartella, n), visti[n].Size(), func(fi os.FileInfo) bool { return uguale(n, fi) })
		if err != nil {
			return "", senzaIndirizzo(s.causa(err))
		}
		return sha, nil
	}, func() error {
		presenti, _, err := elenco()
		if err != nil {
			return err
		}
		if fi, err := s.sftp.Lstat(copia.Archivio); err != nil || !uguale(nuovo, fi) {
			return errNuovoCambiato
		}
		if fi, err := s.sftp.Lstat(path.Join(cartella, n)); err != nil || !uguale(n, fi) {
			return errCambiato
		}
		if c, _, configurata, err := LeggiConfigRemota(ctx, q.Lettura); err != nil || !configurata || c != r.Config {
			return errRemotoCambiato
		}
		return ancoraScaduto(ctx, q.Lettura, p, registro, presenti, adesso.Adesso())
	}, primaDiTogliereRemoto, func() error {
		if err := s.sftp.Remove(path.Join(cartella, n)); err != nil {
			return senzaIndirizzo(s.causa(err))
		}
		return nil
	})
	return e
}

// improntaDi scarica il file p del server calcolando lo SHA-256, senza scrivere niente. Il file aperto dev'essere uguale
// a quello dell'elenco, e i byte quelli attesi. Un server zitto, o troppo lento, lo ferma il sorvegliante.
func (s *sessione) improntaDi(p string, byte int64, uguale func(os.FileInfo) bool) (string, error) {
	f, err := s.sftp.Open(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() // sola lettura
	if fi, err := f.Stat(); err != nil {
		return "", err
	} else if !uguale(fi) {
		return "", errors.New("non è più il file dell'elenco")
	}
	h := sha256.New()
	n, err := f.WriteTo(&scrittoreConTetto{w: h, resta: byte})
	if err != nil {
		return "", err
	}
	if n != byte {
		return "", fmt.Errorf("letti %d byte invece di %d", n, byte)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// DiPrimaSulServer è Remoto.TogliDiPrima dopo un giro, se la sua copia remota e la rotazione sono riuscite: chi fa il
// giro la chiama per ultima, con il lucchetto ancora preso, quando ha scritto le sue righe. Dice cosa ha fatto con Dire.
func (g Giro) DiPrimaSulServer(ctx context.Context, eg EsitoGiro) (EsitoRotazione, error) {
	if g.Remoto == nil || !eg.Remoto.Ruotata {
		return EsitoRotazione{}, nil
	}
	var e EsitoRotazione
	if ora, err := (&Notturno{d: g.DB}).Ora(ctx); err != nil { // le due copie sono riuscite: è solo un avviso
		e.avvisa("archivi di prima di un ritorno sul server non toccati: %v", err)
	} else {
		e = g.Remoto.TogliDiPrima(ctx, g.DB, eg.Remoto, eg.Risultato, ora, orologioODi(g.Registro))
	}
	for _, n := range e.DiPrima {
		if err := g.dire("tolto %s dal server remoto (di prima di un ritorno alla versione precedente, scaduto)\n", n); err != nil {
			return e, err
		}
	}
	for _, a := range e.Avvisi {
		if err := g.dire("server remoto: %s\n", a); err != nil {
			return e, err
		}
	}
	return e, nil
}

// codaDiPrima chiude la frase di testoDiPrima: che cosa fare (testo approvato il 29/12/2026; lo cambia la slice 230).
const codaDiPrima = " Per avere posto prima serve una chiavetta più grande, preparata da chi ti aiuta con GestRip. " +
	"Conserva quella piena e non cancellare i file a mano."

// codaDiPrimaVecchia è la coda fino alla slice 279: sta nei motivi già registrati, che vanno riconosciuti ancora.
const codaDiPrimaVecchia = " Per avere posto prima serve una chiavetta più grande, preparata da chi ha installato GestRip. " +
	"Conserva quella piena e non cancellare i file a mano."

// reDiPrima è la frase di testoDiPrima in fondo al motivo di un backup fallito: Problemi la riconosce intera, così il
// nome di un file dentro un altro errore non finisce mai nell'avviso.
var reDiPrima = regexp.MustCompile(`\. (Sulla chiavetta (?:c'è 1 backup|ci sono [0-9]+ backup) di prima di un ritorno alla versione precedente ` +
	`\((?:meno di 0,1|[0-9]+,[0-9]) GB\): si (?:toglie da solo|tolgono da soli) a partire dal ` +
	`(?:[0-9]{2}/[0-9]{2}/[0-9]{4}, dopo un|prossimo) backup riuscito\.` + `(?:` + regexp.QuoteMeta(codaDiPrima) + `|` + regexp.QuoteMeta(codaDiPrimaVecchia) + `))$`)

// conArchiviDiPrima aggiunge all'errore di un backup che non ci sta sulla chiavetta quanti archivi di prima di un ritorno
// ci sono, quanto occupano e da quando si tolgono da soli. Non cancella niente e non dice al titolare di farlo. Se non
// si riesce a contarli l'errore resta com'è.
func (d *Destinazione) conArchiviDiPrima(ctx context.Context, q *db.DB, adesso time.Time, errPieno error) error {
	// ENOSPC può venire anche dal disco dei dati (la copia del database): conta solo su un file della chiavetta.
	var suFile *os.PathError
	if !errors.Is(errPieno, ErrSpazioDestinazione) &&
		(!errors.As(errPieno, &suFile) || !errors.Is(suFile, syscall.ENOSPC) || filepath.Dir(suFile.Path) != d.Cartella) {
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
// rotazione parte solo da lì: finché la chiavetta è piena non si toglie
// niente da solo. «A partire»: se ne toglie uno per backup.
func testoDiPrima(quanti int, byte int64, dal, adesso time.Time) string {
	cosa, si := "ci sono "+strconv.Itoa(quanti)+" backup", "si tolgono da soli"
	if quanti == 1 {
		cosa, si = "c'è 1 backup", "si toglie da solo"
	}
	gb := "meno di 0,1 GB"
	if byte >= 1e8 {
		gb = strings.Replace(strconv.FormatFloat(float64(byte)/1e9, 'f', 1, 64), ".", ",", 1) + " GB"
	}
	quando := clock.Locale(dal).Format("02/01/2006") + ", dopo un"
	if !adesso.Before(dal) {
		quando = "prossimo"
	}
	return "Sulla chiavetta " + cosa + " di prima di un ritorno alla versione precedente (" + gb + "): " + si +
		" a partire dal " + quando + " backup riuscito." + codaDiPrima
}
