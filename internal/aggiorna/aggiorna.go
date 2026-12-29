// Package aggiorna è la parte libreria dell'aggiornamento (slice 211a, D-214): copia di un pacchetto verificato in
// releases/<versione> con l'impronta ricontrollata sulla copia, scambio del collegamento current, file di stato
// (massimo mai installato, esito dell'ultimo scambio), regole d'ammissione e finestra oraria.
//
// Niente comando, niente root, niente servizi: tutte le funzioni lavorano su una radice data (in produzione
// /opt/gestrip, nei test una cartella temporanea) e su un file di stato dato (in produzione
// /var/lib/gestrip-scambio/stato.json). L'aiutante root che le usa è della 211b, il comando `gestrip aggiorna` della
// 211c. Regole in docs/SVILUPPO.md, «Aggiornamento, parte libreria (slice 211a, D-214)».
package aggiorna

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Nomi fissi nella radice.
const (
	// CartellaReleases contiene una cartella per versione, releases/<versione>.
	CartellaReleases = "releases"
	// NomeCorrente è il collegamento simbolico relativo releases/<versione> della versione attiva.
	NomeCorrente = "current"
)

// MargineSpazio sono i byte che devono restare liberi oltre alla somma delle dimensioni dei file (blocchi parziali,
// cartelle, il resto del sistema).
const MargineSpazio = 64 << 20 // 64 MiB

// MargineInode sono gli inode che devono restare liberi oltre a quelli dei file e delle cartelle della versione.
const MargineInode = 64

// dimensioneBlocco è quanto si legge e si scrive per volta nella copia (una variabile solo per i test a blocchi
// piccoli).
var dimensioneBlocco = 1 << 20

// ErrInstallataSenzaFsync: la versione è in releases/<versione> per intero (rinomina riuscita), ma l'fsync di releases
// è fallito, quindi dopo un blackout la rinomina potrebbe non esserci. Chi chiama (211b) non deve scambiare current
// verso una versione che potrebbe sparire: rifà l'fsync una volta con SincronizzaReleases e, se cade ancora, si ferma e
// lo segnala; un nuovo Installa della stessa versione si rifiuta (la versione è già in releases).
var ErrInstallataSenzaFsync = errors.New("aggiorna: versione installata ma fsync di releases fallito")

// Agganci per i test; nel programma sono le funzioni vere.
var (
	// sincronizza fa l'fsync di un file o di una cartella.
	sincronizza = func(f *os.File) error { return f.Sync() }
	// rinominaSenzaSostituire rinomina la temporanea nella versione senza mai sostituire.
	rinominaSenzaSostituire = rinominaNoReplace
	// spazioLibero dà i byte liberi nel file system della cartella.
	spazioLibero = spazioDisponibile
	// scriviBlocco scrive un pezzo della copia (per simulare il disco pieno a metà).
	scriviBlocco = func(f *os.File, b []byte) (int, error) { return f.Write(b) }
	// dopoLstat si chiama fra Lstat e apertura di un file della sorgente, dopoApertura appena il file aperto si è
	// rivelato quello giusto, dopoLstatCartella fra Lstat e apertura della cartella sorgente (nil nel programma).
	dopoLstat, dopoApertura, dopoLstatCartella func(nome string)
)

var errNonRegolare = errors.New("non è un file normale")

func rifiuta(formato string, a ...any) error {
	return &pacchetto.Rifiuto{Messaggio: fmt.Sprintf(formato, a...)}
}

// Installa copia il pacchetto verificato r, che sta nella cartella sorgente, in radice/releases/<versione>.
//
// Non si fida di chi chiama: controlla che r sia coerente e nei tetti della 208, poi rifà l'ammissione (Ammissibile)
// con la versione del programma e il canale della macchina dati e con il massimo di MassimoInstallato (stato in fileStato e versioni già in
// releases), prima di copiare qualsiasi cosa. Chi la usa da root (211b) deve anche rifare da sé pacchetto.Verifica
// sulla cartella: r non deve arrivare da un processo meno fidato.
//
// La copia installata è quella misurata: dimensione e SHA-256 si calcolano sui byte letti MENTRE si scrivono nella
// copia e si confrontano con i valori firmati; un file che cambia fra la verifica e la copia si rifiuta, e uno che
// cambia dopo non tocca la copia (che è un file nuovo, mai un collegamento). Accanto ai file restano manifest.json e la
// sua firma, scritti dai byte verificati di r e mai riletti dalla sorgente (slice 261, D-256). Prima di cominciare lo
// spazio libero deve bastare per i file, manifest e firma compresi, più MargineSpazio, e gli inode liberi per file,
// cartelle e MargineInode. La copia va in
// releases/<versione>.tmp-<casuale>; ogni file e ogni cartella hanno fsync, poi la temporanea si rinomina senza
// sostituire (RENAME_NOREPLACE) e si fa l'fsync di releases. Con un errore o un rifiuto prima della rinomina la
// temporanea si toglie (se il processo muore resta: la toglie PulisciTemporanee). I rifiuti sono *pacchetto.Rifiuto;
// gli altri errori (disco, permessi, stato illeggibile) sono errori comuni; ErrInstallataSenzaFsync se fallisce solo
// l'fsync finale.
func Installa(radice, sorgente string, r pacchetto.Risultato, programma, canale, fileStato string) (err error) {
	v := r.Versione.String()
	if r.Manifest.Versione != v {
		return fmt.Errorf("aggiorna: risultato della verifica incoerente (versione %s, manifest %q)", v, visibile(r.Manifest.Versione))
	}
	if len(r.ByteManifest) == 0 || len(r.ByteFirma) == 0 {
		return errors.New("aggiorna: risultato della verifica incoerente (senza i byte del manifest o della firma)")
	}
	totale, err := totaleNeiTetti(r.Manifest.File)
	if err != nil {
		return err
	}
	totale += uint64(len(r.ByteManifest)) + uint64(len(r.ByteFirma))
	releases := filepath.Join(radice, CartellaReleases)
	if st, err := os.Lstat(releases); err != nil || !st.IsDir() {
		return fmt.Errorf("aggiorna: %s non c'è o non è una cartella (un collegamento simbolico non vale)", releases)
	}
	massimo, err := MassimoInstallato(radice, fileStato)
	if err != nil {
		return err
	}
	if err := Ammissibile(programma, massimo, canale, r.Manifest); err != nil {
		return err
	}
	dest := filepath.Join(releases, v)

	cartelleNecessarie := map[string]bool{}
	for _, f := range r.Manifest.File {
		for d := path.Dir(f.Percorso); d != "." && d != "/"; d = path.Dir(d) {
			cartelleNecessarie[d] = true
		}
	}
	inodeNecessari := uint64(len(r.Manifest.File)+len(cartelleNecessarie)+1+2) + MargineInode // la temporanea; manifest e firma
	libero, inodeLiberi, err := spazioLibero(releases)
	if err != nil {
		return fmt.Errorf("aggiorna: non riesco a misurare lo spazio libero in %s: %w", releases, err)
	}
	if libero < totale+MargineSpazio {
		return rifiuta("spazio libero insufficiente in %s: servono %d byte (%d dei file più %d di margine), ce ne sono %d",
			releases, totale+MargineSpazio, totale, uint64(MargineSpazio), libero)
	}
	if inodeLiberi < inodeNecessari {
		return rifiuta("inode liberi insufficienti in %s: ne servono %d, ce ne sono %d", releases, inodeNecessari, inodeLiberi)
	}

	src, err := apriSorgente(sorgente)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // solo lettura

	tmp, err := os.MkdirTemp(releases, v+".tmp-")
	if err != nil {
		return fmt.Errorf("aggiorna: cartella temporanea: %w", err)
	}
	rinominata := false
	defer func() {
		if !rinominata {
			_ = os.RemoveAll(tmp) // già in errore; una temporanea rimasta non è mai una versione
		}
	}()
	// MkdirTemp la fa 0700 (e con la umask): i permessi si mettono sempre a mano.
	if err := os.Chmod(tmp, 0o755); err != nil {
		return fmt.Errorf("aggiorna: %w", err)
	}
	dst, err := os.OpenRoot(tmp)
	if err != nil {
		return fmt.Errorf("aggiorna: %w", err)
	}
	defer func() { _ = dst.Close() }() // solo la radice, i file sono già chiusi

	var cartelle []string // in ordine di creazione: una cartella viene sempre dopo quella che la contiene
	fatte := map[string]bool{}
	for _, f := range r.Manifest.File {
		if err := creaCartelle(dst, path.Dir(f.Percorso), fatte, &cartelle); err != nil {
			return err
		}
		if err := copia(src, dst, f); err != nil {
			return err
		}
	}
	if err := scriviNuovo(dst, pacchetto.NomeManifest, r.ByteManifest); err != nil {
		return err
	}
	if err := scriviNuovo(dst, pacchetto.NomeFirma, r.ByteFirma); err != nil {
		return err
	}
	for i := len(cartelle) - 1; i >= 0; i-- {
		if err := sincronizzaCartella(filepath.Join(tmp, filepath.FromSlash(cartelle[i]))); err != nil {
			return fmt.Errorf("aggiorna: fsync di %s: %w", cartelle[i], err)
		}
	}
	if err := sincronizzaCartella(tmp); err != nil {
		return fmt.Errorf("aggiorna: fsync della cartella temporanea: %w", err)
	}

	// Proprietario: niente chown. Nella 211b la copia la fa l'aiutante che gira da root, quindi file e cartelle nascono
	// già root:root; nei test sono dell'utente che li lancia. La libreria non dipende dal proprietario.

	if err := rinominaSenzaSostituire(tmp, dest); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return rifiuta("la versione %s è già installata (%s/%s è comparsa durante la copia): non la sostituisco", v, CartellaReleases, v)
		}
		return fmt.Errorf("aggiorna: rinomina in %s: %w", dest, err)
	}
	rinominata = true
	if err := sincronizzaCartella(releases); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrInstallataSenzaFsync, releases, err)
	}
	return nil
}

// SincronizzaReleases rifà l'fsync di radice/releases: è il nuovo tentativo dell'aiutante della 211b dopo
// ErrInstallataSenzaFsync (la rinomina c'è già, manca solo la garanzia che sopravviva a un blackout).
func SincronizzaReleases(radice string) error {
	if err := sincronizzaCartella(filepath.Join(radice, CartellaReleases)); err != nil {
		return fmt.Errorf("aggiorna: fsync di %s: %w", CartellaReleases, err)
	}
	return nil
}

// totaleNeiTetti controlla che i file del risultato stiano nei tetti della 208 (almeno un file, al più MassimoFile,
// ogni dimensione fra 0 e MassimoPerFile, totale al più MassimoTotale: niente trabocchi) e dà il totale.
func totaleNeiTetti(file []pacchetto.VoceFile) (uint64, error) {
	if len(file) == 0 || len(file) > pacchetto.MassimoFile {
		return 0, fmt.Errorf("aggiorna: risultato della verifica con %d file (da 1 a %d)", len(file), pacchetto.MassimoFile)
	}
	var totale uint64
	for _, f := range file {
		if f.Dimensione < 0 || f.Dimensione > pacchetto.MassimoPerFile {
			return 0, fmt.Errorf("aggiorna: risultato della verifica con una dimensione fuori dai tetti (%d)", f.Dimensione)
		}
		totale += uint64(f.Dimensione) // al più 5000 × 4 GiB: niente trabocco
		if totale > pacchetto.MassimoTotale {
			return 0, fmt.Errorf("aggiorna: risultato della verifica oltre %d byte in tutto", int64(pacchetto.MassimoTotale))
		}
	}
	return totale, nil
}

// MassimoInstallato è il pavimento dell'ammissione: il più alto fra il massimo del file di stato e le versioni
// presenti in radice/releases (solo i nomi che sono esattamente una versione: le temporanee .tmp-* e gli altri nomi
// non contano). Così uno stato perso o cancellato non rende di nuovo installabile una versione tolta con il ritorno
// finché la sua cartella o una più alta è ancora in releases. "" se non c'è niente; errore se lo stato è illeggibile o
// releases non si legge.
func MassimoInstallato(radice, fileStato string) (string, error) {
	s, _, err := LeggiStato(fileStato)
	if err != nil {
		return "", err
	}
	voci, err := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if err != nil {
		return "", fmt.Errorf("aggiorna: %w", err)
	}
	massimo := s.Massimo
	vm, _ := analizzaNome(massimo)
	for _, e := range voci {
		if pv, ok := analizzaNome(e.Name()); ok && (massimo == "" || pv.Confronta(vm) > 0) {
			massimo, vm = e.Name(), pv
		}
	}
	return massimo, nil
}

// PulisciTemporanee toglie le temporanee rimaste dopo un processo ucciso o un blackout: in releases le voci che si
// chiamano esattamente <versione>.tmp-<cifre> (le cartelle di Installa), nella radice i .current.tmp-<16 cifre
// esadecimali> (i collegamenti di Scambia). Nessun altro nome si tocca; un collegamento con quei nomi si toglie lui,
// mai quello a cui punta. Va chiamata solo quando nessun Installa o Scambia è in corso (l'aiutante della 211b gira una
// volta alla volta). Dà i nomi tolti, relativi alla radice.
func PulisciTemporanee(radice string) ([]string, error) {
	var tolti []string
	voci, err := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if err != nil {
		return nil, fmt.Errorf("aggiorna: %w", err)
	}
	for _, e := range voci {
		if !èTemporaneaDiInstalla(e.Name()) {
			continue
		}
		nome := CartellaReleases + "/" + e.Name()
		if err := os.RemoveAll(filepath.Join(radice, CartellaReleases, e.Name())); err != nil {
			return tolti, fmt.Errorf("aggiorna: pulizia di %s: %w", nome, err)
		}
		tolti = append(tolti, nome)
	}
	voci, err = os.ReadDir(radice)
	if err != nil {
		return tolti, fmt.Errorf("aggiorna: %w", err)
	}
	for _, e := range voci {
		if !èTemporaneaDiScambia(e.Name()) {
			continue
		}
		if err := os.Remove(filepath.Join(radice, e.Name())); err != nil {
			return tolti, fmt.Errorf("aggiorna: pulizia di %s: %w", e.Name(), err)
		}
		tolti = append(tolti, e.Name())
	}
	return tolti, nil
}

const suffissoTemporanea = ".tmp-"

func èTemporaneaDiInstalla(nome string) bool {
	i := strings.LastIndex(nome, suffissoTemporanea)
	if i < 0 {
		return false
	}
	_, ok := analizzaNome(nome[:i])
	return ok && soloCifre(nome[i+len(suffissoTemporanea):], "0123456789")
}

func èTemporaneaDiScambia(nome string) bool {
	resto, ok := strings.CutPrefix(nome, prefissoCorrenteTemporaneo)
	return ok && len(resto) == 16 && soloCifre(resto, "0123456789abcdef")
}

func soloCifre(s, ammesse string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune(ammesse, c) {
			return false
		}
	}
	return true
}

// creaCartelle crea dir (relativa, con «/») e quelle sopra, 0755 qualunque sia la umask, annotandole in ordine.
func creaCartelle(dst *os.Root, dir string, fatte map[string]bool, ordine *[]string) error {
	if dir == "." || fatte[dir] {
		return nil
	}
	if err := creaCartelle(dst, path.Dir(dir), fatte, ordine); err != nil {
		return err
	}
	if err := dst.Mkdir(dir, 0o755); err != nil {
		return fmt.Errorf("aggiorna: cartella %s: %w", dir, err)
	}
	if err := dst.Chmod(dir, 0o755); err != nil {
		return fmt.Errorf("aggiorna: cartella %s: %w", dir, err)
	}
	fatte[dir] = true
	*ordine = append(*ordine, dir)
	return nil
}

// copia copia un file del pacchetto nella temporanea: legge al più la dimensione firmata più un byte, calcola
// SHA-256 e conta i byte mentre scrive, poi confronta con il manifest e fa l'fsync.
func copia(src, dst *os.Root, f pacchetto.VoceFile) (err error) {
	in, err := apriNormale(src, f.Percorso)
	switch {
	case errors.Is(err, errNonRegolare):
		return rifiuta("%q è cambiato dopo la verifica (non è più un file normale)", f.Percorso)
	case errors.Is(err, fs.ErrNotExist):
		return rifiuta("%q non c'è più nella cartella del pacchetto", f.Percorso)
	case err != nil:
		return fmt.Errorf("aggiorna: non riesco a leggere %q nella cartella del pacchetto: %w", f.Percorso, err)
	}
	defer func() { _ = in.Close() }() // solo lettura

	perm := fs.FileMode(0o644)
	if f.Eseguibile {
		perm = 0o755
	}
	out, err := dst.OpenFile(f.Percorso, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, perm)
	if err != nil {
		return fmt.Errorf("aggiorna: creazione di %q: %w", f.Percorso, err)
	}
	chiuso := false
	defer func() {
		if !chiuso {
			_ = out.Close() // già in errore: la temporanea si toglie
		}
	}()
	if err := out.Chmod(perm); err != nil { // indipendente dalla umask
		return fmt.Errorf("aggiorna: permessi di %q: %w", f.Percorso, err)
	}

	h := sha256.New()
	var n int64
	buf := make([]byte, dimensioneBlocco)
	limitato := io.LimitReader(in, f.Dimensione+1)
	for {
		k, errLettura := limitato.Read(buf)
		if k > 0 {
			n += int64(k)
			if n > f.Dimensione {
				return rifiuta("%q è più grande di quanto firmato (%d byte): è cambiato dopo la verifica", f.Percorso, f.Dimensione)
			}
			_, _ = h.Write(buf[:k]) // hash.Hash non sbaglia mai
			if err := scriviTutto(out, buf[:k]); err != nil {
				return fmt.Errorf("aggiorna: scrittura di %q: %w", f.Percorso, err)
			}
		}
		if errLettura == io.EOF {
			break
		}
		if errLettura != nil {
			return fmt.Errorf("aggiorna: lettura di %q: %w", f.Percorso, errLettura)
		}
	}
	if n != f.Dimensione {
		return rifiuta("dimensione sbagliata per %q nella copia: %d byte invece di %d", f.Percorso, n, f.Dimensione)
	}
	if hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		return rifiuta("impronta SHA-256 sbagliata per %q nella copia", f.Percorso)
	}
	if err := sincronizza(out); err != nil {
		return fmt.Errorf("aggiorna: fsync di %q: %w", f.Percorso, err)
	}
	chiuso = true
	if err := out.Close(); err != nil {
		return fmt.Errorf("aggiorna: chiusura di %q: %w", f.Percorso, err)
	}
	return nil
}

// scriviNuovo scrive b nel file nuovo nome della temporanea, 0644 qualunque sia la umask, con fsync.
func scriviNuovo(dst *os.Root, nome string, b []byte) error {
	const perm fs.FileMode = 0o644
	out, err := dst.OpenFile(nome, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, perm)
	if err != nil {
		return fmt.Errorf("aggiorna: creazione di %q: %w", nome, err)
	}
	chiuso := false
	defer func() {
		if !chiuso {
			_ = out.Close() // già in errore: la temporanea si toglie
		}
	}()
	if err := out.Chmod(perm); err != nil {
		return fmt.Errorf("aggiorna: permessi di %q: %w", nome, err)
	}
	if err := scriviTutto(out, b); err != nil {
		return fmt.Errorf("aggiorna: scrittura di %q: %w", nome, err)
	}
	if err := sincronizza(out); err != nil {
		return fmt.Errorf("aggiorna: fsync di %q: %w", nome, err)
	}
	chiuso = true
	if err := out.Close(); err != nil {
		return fmt.Errorf("aggiorna: chiusura di %q: %w", nome, err)
	}
	return nil
}

// scriviTutto scrive b per intero con scriviBlocco.
func scriviTutto(f *os.File, b []byte) error {
	for len(b) > 0 {
		k, err := scriviBlocco(f, b)
		if err != nil {
			return err
		}
		if k <= 0 {
			return io.ErrShortWrite
		}
		b = b[k:]
	}
	return nil
}

// apriSorgente apre la cartella del pacchetto come fa la verifica della 208: non un collegamento simbolico, e dopo
// l'apertura la stessa vista da Lstat.
func apriSorgente(cartella string) (*os.Root, error) {
	cartella = filepath.Clean(cartella) // con «/link/» Lstat seguirebbe il collegamento
	st, err := os.Lstat(cartella)
	switch {
	case err != nil:
		return nil, rifiuta("la cartella del pacchetto non c'è o non si legge")
	case st.Mode()&fs.ModeSymlink != 0:
		return nil, rifiuta("la cartella del pacchetto è un collegamento simbolico: indica la cartella vera")
	case !st.IsDir():
		return nil, rifiuta("la cartella del pacchetto non è una cartella")
	}
	if dopoLstatCartella != nil {
		dopoLstatCartella(cartella)
	}
	r, err := os.OpenRoot(cartella)
	if err != nil {
		return nil, rifiuta("la cartella del pacchetto non c'è o non si legge")
	}
	if aperta, err := r.Stat("."); err != nil || !os.SameFile(st, aperta) {
		_ = r.Close() // solo lettura
		return nil, rifiuta("la cartella del pacchetto è cambiata dopo la verifica")
	}
	return r, nil
}

// apriNormale apre nome solo se è un file normale e lo stesso visto da Lstat un attimo prima (O_NONBLOCK perché una
// FIFO scambiata all'ultimo non blocchi l'apertura). O_NOFOLLOW è una difesa in più: un collegamento messo al posto
// del file dopo Lstat lo ferma già os.SameFile (il file puntato non è quello visto da Lstat), per cui togliere
// O_NOFOLLOW non fa fallire nessun test.
func apriNormale(r *os.Root, nome string) (*os.File, error) {
	prima, err := r.Lstat(nome)
	if err != nil {
		return nil, err
	}
	if !prima.Mode().IsRegular() {
		return nil, errNonRegolare
	}
	if dopoLstat != nil {
		dopoLstat(nome)
	}
	f, err := r.OpenFile(nome, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, errNonRegolare
		}
		return nil, err
	}
	dopo, err := f.Stat()
	if err != nil || !dopo.Mode().IsRegular() || !os.SameFile(prima, dopo) {
		_ = f.Close() // solo lettura
		return nil, errNonRegolare
	}
	if dopoApertura != nil {
		dopoApertura(nome)
	}
	return f, nil
}

// sincronizzaCartella fa l'fsync di una cartella, così creazioni e rinomine sopravvivono a un blackout.
func sincronizzaCartella(p string) error {
	d, err := os.Open(p)
	if err != nil {
		return err
	}
	err = sincronizza(d)
	if e := d.Close(); err == nil {
		err = e
	}
	return err
}
