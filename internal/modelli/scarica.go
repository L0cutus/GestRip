package modelli

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Errori dello scaricamento. Il messaggio dice cosa fare; il comando li mostra così come sono.
var (
	// ErrFinaleDiverso: il file finale c'è ma non è quello del catalogo. Non si sovrascrive mai.
	ErrFinaleDiverso = errors.New("modelli: il file c'è già ma non è quello del catalogo")
	// ErrSpazio: lo spazio libero non basta per la parte che manca più il margine.
	ErrSpazio = errors.New("modelli: spazio libero insufficiente")
	// ErrImpronta: il file scaricato per intero ha un'altra SHA-256 (il .parziale si toglie).
	ErrImpronta = errors.New("modelli: l'impronta SHA-256 del file scaricato non è quella del catalogo")
	// ErrRisposta: il server risponde in un modo che non torna con il catalogo o con la richiesta.
	ErrRisposta = errors.New("modelli: risposta del server non valida")
	// ErrTroppoLungo: il server manda più byte della dimensione del catalogo.
	ErrTroppoLungo = errors.New("modelli: il server manda più byte della dimensione del catalogo")
	// ErrRinvio: un rinvio (redirect) verso un indirizzo che non è https, o troppi rinvii.
	ErrRinvio = errors.New("modelli: rinvio rifiutato")
	// ErrOccupata: un altro scaricamento sta già scrivendo nella stessa cartella.
	ErrOccupata = errors.New("modelli: un altro scaricamento è in corso in questa cartella")
	// ErrCartella: la cartella dei modelli non è una cartella sicura.
	ErrCartella = errors.New("modelli: cartella dei modelli non valida")
	// ErrInattivo: il server non ha mandato niente per Inattivita.
	ErrInattivo = errors.New("modelli: il server non manda dati da troppo tempo")
	// ErrRinominaNonSupportata: il file system della cartella non sa rinominare senza sovrascrivere né fare
	// collegamenti (slice 222b); lo scaricamento non pubblica invece di rischiare.
	ErrRinominaNonSupportata = errors.New("modelli: il file system della cartella dei modelli non sa rinominare un " +
		"file senza rischiare di sovrascriverne un altro (renameat2 RENAME_NOREPLACE e link non supportati, per " +
		"esempio una condivisione di rete o un file system FUSE): sposta la cartella dei modelli su un disco locale")
)

// Valori di default di Nuovo.
const (
	MargineDiDefault    = 512 << 20 // spazio che deve restare libero dopo lo scaricamento
	TentativiDiDefault  = 5         // tentativi di fila senza un byte in più
	AttesaDiDefault     = 2 * time.Second
	InattivitaDiDefault = 2 * time.Minute
	tentativiMassimi    = 100 // anche con progressi, un tetto ai giri in una chiamata
)

// Scaricatore scarica le voci del catalogo. Si crea con Nuovo; i campi si cambiano nei test.
type Scaricatore struct {
	// Client fa le richieste; nil: un client della libreria standard con i timeout di sotto e
	// senza compressione. CheckRedirect e Timeout si sostituiscono sempre (solo https).
	Client *http.Client
	// SpazioLibero dà i byte liberi nella cartella; nil: statfs.
	SpazioLibero func(dir string) (uint64, error)
	// Margine sono i byte che devono restare liberi oltre alla parte che manca.
	Margine uint64
	// Tentativi di fila senza progressi prima di arrendersi (almeno 1).
	Tentativi int
	// Attesa prima del secondo tentativo, poi il doppio a ogni tentativo senza progressi.
	Attesa time.Duration
	// Inattivita: senza un byte dal server per questo tempo il tentativo si interrompe.
	Inattivita time.Duration
	// Avanzamento, se c'è, riceve i byte scritti e il totale dopo ogni blocco.
	Avanzamento func(fatti, totale int64)
	// SenzaRinvii rifiuta ogni rinvio (redirect), anche verso https: lo usano gli aggiornamenti da internet (slice
	// 213), che scaricano solo dall'indirizzo scritto nell'indice firmato. Falso (i modelli): i rinvii https si
	// seguono come sempre.
	SenzaRinvii bool
	// ritocca, nei test, cambia il trasporto del client di default (il certificato di httptest).
	ritocca func(*http.Transport)
}

// Nuovo dà uno scaricatore con i valori di default.
func Nuovo() *Scaricatore {
	return &Scaricatore{Margine: MargineDiDefault, Tentativi: TentativiDiDefault, Attesa: AttesaDiDefault,
		Inattivita: InattivitaDiDefault}
}

// Esito dice com'è andato uno scaricamento riuscito.
type Esito struct {
	// GiaPresente: il modello c'era già, verificato; non si è toccato niente.
	GiaPresente bool
	// Ripresi sono i byte di un .parziale che c'erano all'inizio e sono serviti (0 se si parte da
	// zero, anche quando il server non riprende e il .parziale si tronca).
	Ripresi int64
	// Scaricati sono i byte arrivati dalla rete in questa chiamata.
	Scaricati int64
	// Tentativi sono le richieste fatte.
	Tentativi int
}

// Interrotto è l'errore di uno scaricamento fermato a metà: il .parziale resta e il prossimo
// Scarica riprende da Fatti.
type Interrotto struct {
	Fatti, Totale int64
	Err           error
}

func (e *Interrotto) Error() string {
	return fmt.Sprintf("scaricamento interrotto a %d di %d byte: %v", e.Fatti, e.Totale, e.Err)
}

func (e *Interrotto) Unwrap() error { return e.Err }

// ritentabile segna un errore dopo cui ha senso un altro tentativo (rete caduta, server lento,
// 5xx); gli altri fermano subito.
type ritentabile struct{ error }

func (r ritentabile) Unwrap() error { return r.error }

// Scarica porta il modello v nella cartella:
//
//  1. controlla la voce e la cartella (creata 0700 se manca; un collegamento, una cartella
//     scrivibile da altri o di un altro utente si rifiutano) e ne prende il lucchetto (ErrOccupata);
//  2. se il file finale c'è ed è buono torna GiaPresente senza toccarlo; se c'è ed è diverso torna
//     ErrFinaleDiverso senza scaricare;
//  3. apre <file>.parziale (0600; uno rimasto 0400 si riporta a 0600): i byte che ci sono si tengono
//     (oltre la dimensione si riparte da zero), controlla lo spazio (parte che manca + Margine) e
//     scarica il resto con Range;
//  4. a file intero ne ricalcola lo SHA-256 dal disco: diverso → toglie il .parziale e torna
//     ErrImpronta; uguale → fsync, rinomina che non sovrascrive, poi 0400 e fsync sul descrittore
//     ancora aperto, fsync della cartella. Fino alla rinomina il .parziale resta 0600, così dopo un
//     blackout o un errore il prossimo giro lo riapre.
//
// Un'interruzione (rete caduta più volte, server muto, contesto finito) lascia il .parziale e torna
// *Interrotto; una risposta che non torna con il catalogo torna il suo errore (ErrRisposta,
// ErrTroppoLungo, ErrRinvio, certificato) senza altri tentativi.
func (s *Scaricatore) Scarica(ctx context.Context, cartella string, v Voce) (Esito, error) {
	if err := v.Controlla(); err != nil {
		return Esito{}, err
	}
	if err := preparaCartella(cartella); err != nil {
		return Esito{}, err
	}
	lucchetto, err := bloccaCartella(cartella)
	if err != nil {
		if errors.Is(err, ErrOccupata) {
			return Esito{}, err
		}
		return Esito{}, fmt.Errorf("%w: %w", ErrCartella, err)
	}
	defer func() { _ = lucchetto.Close() }() // solo il lucchetto: niente da perdere

	switch st, err := Verifica(ctx, cartella, v); {
	case err != nil:
		return Esito{}, err
	case st == Buono:
		return Esito{GiaPresente: true}, nil
	case st != Assente:
		return Esito{}, fmt.Errorf("%w (%s: %s): non lo sovrascrivo; spostalo o cancellalo a mano, poi rilancia",
			ErrFinaleDiverso, Percorso(cartella, v), st)
	}

	parziale := Percorso(cartella, v) + EstensioneParziale
	f, err := apriParziale(parziale)
	if err != nil {
		return Esito{}, err
	}
	chiuso := false
	defer func() {
		if chiuso {
			return
		}
		// Un .parziale vuoto (spazio che non basta, server che rifiuta subito) non serve a riprendere.
		if fi, err := f.Stat(); err == nil && fi.Size() == 0 {
			_ = os.Remove(parziale) // se resta, è vuoto e il prossimo giro lo riusa
		}
		_ = f.Close() // i byte scritti sono già sincronizzati a fine tentativo; un errore qui non cambia l'esito
	}()
	fi, err := f.Stat()
	if err != nil {
		return Esito{}, err
	}
	fatti := fi.Size()
	if fatti > v.Dimensione {
		if err := f.Truncate(0); err != nil {
			return Esito{}, err
		}
		fatti = 0
	}
	es := Esito{Ripresi: fatti}
	if fatti < v.Dimensione {
		if err := s.controllaSpazio(cartella, uint64(v.Dimensione-fatti)); err != nil {
			return es, err
		}
		g := &giro{s: s, f: f, v: v, es: &es, client: s.cliente(), massimo: fatti}
		fatti, err = g.scaricaIlResto(ctx, fatti)
		g.client.CloseIdleConnections()
		if err != nil {
			return es, err
		}
	}

	impronta, n, err := improntaDi(ctx, f)
	if err != nil {
		return es, &Interrotto{Fatti: fatti, Totale: v.Dimensione, Err: err}
	}
	if n != v.Dimensione || impronta != v.SHA256 {
		chiuso = true
		_ = f.Close()           // si butta: l'errore di chiusura non conta
		_ = os.Remove(parziale) // un file sbagliato non si riprende; se resta, il prossimo giro lo ritrova e lo riverifica
		return es, fmt.Errorf("%w: ho tolto il file scaricato; controlla la voce del catalogo o riprova più tardi", ErrImpronta)
	}
	if err := f.Sync(); err != nil {
		return es, err
	}
	if primaDiPubblicare != nil {
		primaDiPubblicare(Percorso(cartella, v))
	}
	if err := rinominaSenzaSovrascrivere(parziale, Percorso(cartella, v)); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return es, fmt.Errorf("%w: un file con lo stesso nome è comparso durante lo scaricamento e non lo sovrascrivo; quello scaricato e verificato resta come %s (spostato o tolto l'altro, rilancia: si pubblica senza riscaricare)",
				ErrFinaleDiverso, filepath.Base(parziale))
		}
		return es, err
	}
	// Pubblicato: adesso sola lettura, sul descrittore ancora aperto (un blackout prima di qui lascia
	// il modello 0600, buono lo stesso: Verifica non guarda i permessi).
	err = f.Chmod(0o400)
	if err == nil {
		err = f.Sync()
	}
	chiuso = true
	if err = errors.Join(err, f.Close()); err != nil {
		return es, fmt.Errorf("modelli: file pubblicato, ma non messo in sola lettura: %w", err)
	}
	if err := sincronizzaCartella(cartella); err != nil {
		return es, fmt.Errorf("modelli: file pubblicato, ma la cartella non si sincronizza: %w", err)
	}
	return es, nil
}

// primaDiPubblicare, nei test, gira subito prima della rinomina (un file finale che compare).
var primaDiPubblicare func(finale string)

// apriParziale apre il .parziale in lettura e scrittura (creato 0600, mai attraverso un
// collegamento) e lo riporta a 0600. Un .parziale rimasto senza permesso di scrittura (0400, per
// esempio da una versione vecchia o a mano) si apre in sola lettura, si rimette a 0600 dal
// descrittore e si riapre.
func apriParziale(parziale string) (*os.File, error) {
	f, err := apriSenzaCollegamenti(parziale, os.O_RDWR|os.O_CREATE, 0o600)
	if errors.Is(err, fs.ErrPermission) {
		var r *os.File
		r, err = apriSenzaCollegamenti(parziale, os.O_RDONLY, 0)
		if err != nil {
			return nil, err
		}
		err = controllaRegolare(r, parziale)
		if err == nil {
			err = r.Chmod(0o600)
		}
		if err = errors.Join(err, r.Close()); err != nil {
			return nil, err
		}
		f, err = apriSenzaCollegamenti(parziale, os.O_RDWR, 0)
	}
	if err != nil {
		return nil, err
	}
	if err := controllaRegolare(f, parziale); err != nil {
		_ = f.Close() // non è un file da scrivere: niente da perdere
		return nil, err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close() // non ancora scritto: niente da perdere
		return nil, err
	}
	return f, nil
}

// controllaRegolare vuole che il descrittore sia un file normale.
func controllaRegolare(f *os.File, p string) error {
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: %s non è un file normale", ErrCartella, filepath.Base(p))
	}
	return nil
}

// uidDelProcesso è l'utente che scrive i modelli; variabile per i test.
var uidDelProcesso = os.Geteuid

// preparaCartella crea la cartella dei modelli (0700) se manca e controlla che sia una cartella
// vera, non un collegamento, dell'utente che scarica e scrivibile solo da lui. Un altro utente
// (per esempio root con sudo) lascerebbe modelli che l'utente del servizio non può leggere: si
// rifiuta, come le chiavi del backup che devono essere dell'utente del programma.
func preparaCartella(cartella string) error {
	if err := os.MkdirAll(cartella, 0o700); err != nil {
		return fmt.Errorf("%w: %w", ErrCartella, err)
	}
	return ControllaCartella(cartella)
}

// ControllaCartella è il controllo di preparaCartella in sola lettura (non crea niente): una cartella vera, non un
// collegamento, che il gruppo e gli altri non possono scrivere, dell'utente del processo. Lo usa anche serve prima di
// ogni avvio del sidecar dell'estrazione (slice 203). Non guarda le cartelle sopra. Gli errori avvolgono ErrCartella
// (e fs.ErrNotExist se manca) e contengono il percorso.
func ControllaCartella(cartella string) error {
	fi, err := os.Lstat(cartella)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCartella, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("%w: %s non è una cartella (o è un collegamento)", ErrCartella, cartella)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%w: %s è scrivibile da altri utenti (permessi %04o)", ErrCartella, cartella, fi.Mode().Perm())
	}
	if uid, ok := proprietario(fi); ok && uid != uidDelProcesso() {
		return fmt.Errorf("%w: %s è dell'utente %d, il comando gira come %d: lancialo come il proprietario della cartella (l'utente del servizio), non con sudo",
			ErrCartella, cartella, uid, uidDelProcesso())
	}
	return nil
}

// controllaSpazio vuole libera la parte che manca più il margine.
func (s *Scaricatore) controllaSpazio(cartella string, mancano uint64) error {
	libero := s.SpazioLibero
	if libero == nil {
		libero = spazioLiberoDi
	}
	c, err := libero(cartella)
	if err != nil {
		return fmt.Errorf("%w: lo spazio libero non si legge: %w", ErrSpazio, err)
	}
	if serve := mancano + s.Margine; c < serve {
		return fmt.Errorf("%w: servono %d MiB (la parte che manca più %d MiB di margine), ci sono %d MiB",
			ErrSpazio, mibInSu(serve), mibInSu(s.Margine), c>>20)
	}
	return nil
}

func mibInSu(b uint64) uint64 { return (b + 1<<20 - 1) >> 20 }

// giro è lo stato di uno Scarica mentre scarica: il client (uno per chiamata), il .parziale, il
// massimo di byte raggiunto (solo superarlo è un progresso) e i 416 di fila.
type giro struct {
	s       *Scaricatore
	f       *os.File
	v       Voce
	es      *Esito
	client  *http.Client
	massimo int64
	di416   int
}

// scaricaIlResto ripete i tentativi finché il file è intero. Un tentativo che porta il file oltre il
// massimo già raggiunto azzera il conto e l'attesa (un server senza Range che cade sempre allo stesso
// punto non è un progresso); Tentativi di fila senza progressi fermano con *Interrotto, come il
// contesto finito. Un errore che non si ritenta (risposta che non torna, rinvio, certificato, disco)
// torna così com'è.
func (g *giro) scaricaIlResto(ctx context.Context, fatti int64) (int64, error) {
	s, v := g.s, g.v
	senza, attesa := 0, s.Attesa
	tetto := max(s.Tentativi, 1)
	for n := 1; fatti < v.Dimensione; n++ {
		var err error
		fatti, err = g.tentativo(ctx, fatti)
		g.es.Tentativi++
		if errSync := g.f.Sync(); err == nil && errSync != nil {
			return fatti, errSync
		}
		progresso := fatti > g.massimo
		g.massimo = max(g.massimo, fatti)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return fatti, &Interrotto{Fatti: fatti, Totale: v.Dimensione, Err: ctx.Err()}
		}
		var r ritentabile
		if !errors.As(err, &r) {
			return fatti, err // risposta sbagliata, rinvio, certificato, disco: un altro tentativo non cambierebbe niente
		}
		if progresso {
			senza, attesa = 0, s.Attesa
		} else {
			senza++
		}
		if senza >= tetto || n >= tentativiMassimi {
			return fatti, &Interrotto{Fatti: fatti, Totale: v.Dimensione, Err: r.error}
		}
		if senza > 0 {
			if !clock.Aspetta(ctx, attesa) {
				return fatti, &Interrotto{Fatti: fatti, Totale: v.Dimensione, Err: ctx.Err()}
			}
			attesa *= 2
		}
	}
	return fatti, nil
}

// certificato dice se l'errore è un certificato TLS rifiutato: non si ritenta (un altro tentativo
// troverebbe lo stesso certificato).
func certificato(err error) bool {
	var (
		verifica *tls.CertificateVerificationError
		ignota   x509.UnknownAuthorityError
		invalido x509.CertificateInvalidError
		nome     x509.HostnameError
	)
	return errors.As(err, &verifica) || errors.As(err, &ignota) || errors.As(err, &invalido) || errors.As(err, &nome)
}

// controllaRinvio è il CheckRedirect: solo https, senza credenziali, al più 9 rinvii (la richiesta dopo il decimo non parte, come nel client di Go). L'errore
// arriva avvolto in *url.Error e resta riconoscibile con errors.Is(err, ErrRinvio).
func controllaRinvio(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return fmt.Errorf("%w: dieci rinvii, non seguo il decimo", ErrRinvio)
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("%w: il server rinvia a un indirizzo %s, si scarica solo da https", ErrRinvio, req.URL.Scheme)
	}
	if req.URL.User != nil {
		return fmt.Errorf("%w: rinvio a un indirizzo con utente o password", ErrRinvio)
	}
	return nil
}

// nessunRinvio è il CheckRedirect di SenzaRinvii: nessun rinvio si segue.
func nessunRinvio(req *http.Request, _ []*http.Request) error {
	return fmt.Errorf("%w: il server rinvia a un altro indirizzo e qui non si seguono rinvii", ErrRinvio)
}

// cliente dà il client di uno Scarica (uno per chiamata, le connessioni inattive si chiudono alla
// fine): quello dato (copiato) o uno nuovo, sempre con il controllo dei rinvii e senza un timeout
// totale (un modello grande può volere ore; c'è Inattivita).
func (s *Scaricatore) cliente() *http.Client {
	var c http.Client
	if s.Client != nil {
		c = *s.Client
	} else {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.DisableCompression = true // i byte devono essere quelli del file, non un gzip decompresso
		tr.TLSHandshakeTimeout = 30 * time.Second
		tr.ResponseHeaderTimeout = time.Minute
		if s.ritocca != nil {
			s.ritocca(tr)
		}
		c.Transport = tr
	}
	c.CheckRedirect = controllaRinvio
	if s.SenzaRinvii {
		c.CheckRedirect = nessunRinvio
	}
	c.Timeout = 0
	return &c
}

// formaContentRange è «bytes A-B/T».
var formaContentRange = regexp.MustCompile(`^bytes ([0-9]{1,19})-([0-9]{1,19})/([0-9]{1,19})$`)

// formaContentRange416 è «bytes */T», il Content-Range di un 416.
var formaContentRange416 = regexp.MustCompile(`^bytes \*/([0-9]{1,19})$`)

// tentativo fa una richiesta e scrive nel .parziale dalla posizione fatti: con Range se fatti > 0.
// Accetta un 206 solo con Content-Range che parte da fatti e ha il totale del catalogo, e ne legge
// al più fino alla fine dichiarata; un 200 vuol dire che il server non riprende, e si riparte da
// zero (il .parziale si tronca). Non scrive mai oltre v.Dimensione: se con un 200 il server ne manda
// di più, ErrTroppoLungo e il .parziale si svuota. Torna i byte che il .parziale ha adesso; i byte
// arrivati si contano in Esito.Scaricati.
func (g *giro) tentativo(ctx context.Context, fatti int64) (int64, error) {
	s, f, v, es := g.s, g.f, g.v, g.es
	ctxT, annulla := context.WithCancelCause(ctx)
	defer annulla(nil)
	inattivita := s.Inattivita
	if inattivita <= 0 {
		inattivita = InattivitaDiDefault
	}
	sveglia := time.AfterFunc(inattivita, func() { annulla(ErrInattivo) })
	defer sveglia.Stop()
	errDi := func(err error) error {
		if c := context.Cause(ctxT); errors.Is(c, ErrInattivo) && ctx.Err() == nil {
			return ritentabile{ErrInattivo}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, ErrRinvio) || certificato(err) {
			return err
		}
		return ritentabile{err}
	}
	tronca := func() error {
		if err := f.Truncate(0); err != nil {
			return err
		}
		es.Ripresi = 0
		return nil
	}

	req, err := http.NewRequestWithContext(ctxT, http.MethodGet, v.URL, nil)
	if err != nil {
		return fatti, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "gestrip-modelli")
	if fatti > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(fatti, 10)+"-")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return fatti, errDi(err)
	}
	defer func() { _ = resp.Body.Close() }() // corpo già letto o abbandonato: niente da perdere
	if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		g.di416 = 0
	}

	fine := v.Dimensione // fino a dove si legge (escluso)
	switch {
	case resp.StatusCode == http.StatusOK:
		if resp.ContentLength >= 0 && resp.ContentLength != v.Dimensione {
			return fatti, fmt.Errorf("%w: il server dice %d byte, il catalogo %d", ErrRisposta, resp.ContentLength, v.Dimensione)
		}
		if fatti > 0 { // il server non riprende: si riparte da zero
			if err := tronca(); err != nil {
				return fatti, err
			}
			fatti = 0
		}
	case resp.StatusCode == http.StatusPartialContent:
		b, err := controllaRisposta206(resp, fatti, v.Dimensione)
		if err != nil {
			return fatti, err
		}
		fine = b + 1
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && fatti > 0:
		return g.risposta416(resp, fatti, tronca)
	default:
		err := fmt.Errorf("%w: il server risponde %d", ErrRisposta, resp.StatusCode)
		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusTooManyRequests {
			return fatti, ritentabile{err}
		}
		return fatti, err
	}

	buf := make([]byte, 256<<10)
	for fatti < fine {
		chiedi := buf[:min(int64(len(buf)), fine-fatti)]
		n, errL := resp.Body.Read(chiedi)
		if n > 0 {
			sveglia.Reset(inattivita)
			if _, err := f.WriteAt(chiedi[:n], fatti); err != nil {
				return fatti, err // disco pieno, errore di scrittura: non si ritenta
			}
			fatti += int64(n)
			es.Scaricati += int64(n)
			if s.Avanzamento != nil {
				s.Avanzamento(fatti, v.Dimensione)
			}
		}
		if errors.Is(errL, io.EOF) {
			break
		}
		if errL != nil {
			return fatti, errDi(errL)
		}
	}
	if fatti < fine {
		return fatti, ritentabile{fmt.Errorf("%w: il server ha chiuso prima della fine", io.ErrUnexpectedEOF)}
	}
	// Arrivato tutto quello che la risposta prometteva: il server non deve avere altro.
	var uno [1]byte
	for range 1000 {
		n, errL := resp.Body.Read(uno[:])
		if n > 0 {
			if resp.StatusCode == http.StatusPartialContent {
				// I byte scritti stanno dentro il Content-Range: restano, li giudica lo SHA-256.
				return fatti, fmt.Errorf("%w: il server manda più byte del suo Content-Range", ErrTroppoLungo)
			}
			if err := tronca(); err != nil {
				return fatti, errors.Join(ErrTroppoLungo, err)
			}
			return 0, fmt.Errorf("%w (dichiarati %d): ho svuotato il file scaricato", ErrTroppoLungo, v.Dimensione)
		}
		if errL != nil {
			break // EOF o rete caduta dopo l'ultimo byte: i byte ci sono tutti, decide lo SHA-256
		}
	}
	return fatti, nil
}

// risposta416 decide su un 416 a una ripresa. Con «Content-Range: bytes */T»: T diverso dal
// catalogo → ErrRisposta, senza toccare il .parziale né ritentare; T uguale → si ritenta senza
// troncare (un intoppo del server o di un intermediario), e solo al secondo 416 di fila si riparte
// da zero. Senza Content-Range leggibile si riparte subito da zero.
func (g *giro) risposta416(resp *http.Response, fatti int64, tronca func() error) (int64, error) {
	g.di416++
	m := formaContentRange416.FindStringSubmatch(resp.Header.Get("Content-Range"))
	if m != nil {
		t, err := strconv.ParseInt(m[1], 10, 64)
		if err == nil && t != g.v.Dimensione {
			return fatti, fmt.Errorf("%w: il server rifiuta la ripresa (416) e dice %d byte in tutto, il catalogo %d", ErrRisposta, t, g.v.Dimensione)
		}
		if err == nil && g.di416 < 2 {
			return fatti, ritentabile{fmt.Errorf("%w: il server rifiuta la ripresa (416), riprovo", ErrRisposta)}
		}
	}
	if err := tronca(); err != nil {
		return fatti, err
	}
	g.di416 = 0
	return 0, ritentabile{fmt.Errorf("%w: il server rifiuta la ripresa (416), riparto da zero", ErrRisposta)}
}

// controllaRisposta206 vuole un 206 che risponde alla richiesta: Range chiesto (fatti > 0),
// Content-Range «bytes fatti-B/totale» con il totale del catalogo e B dentro il file, e un
// Content-Length (se c'è) uguale a B-fatti+1. Torna B.
func controllaRisposta206(resp *http.Response, fatti, totale int64) (int64, error) {
	if fatti == 0 {
		return 0, fmt.Errorf("%w: 206 senza una ripresa chiesta", ErrRisposta)
	}
	m := formaContentRange.FindStringSubmatch(resp.Header.Get("Content-Range"))
	if m == nil {
		return 0, fmt.Errorf("%w: Content-Range assente o illeggibile", ErrRisposta)
	}
	a, errA := strconv.ParseInt(m[1], 10, 64)
	b, errB := strconv.ParseInt(m[2], 10, 64)
	t, errT := strconv.ParseInt(m[3], 10, 64)
	switch {
	case errA != nil || errB != nil || errT != nil:
		return 0, fmt.Errorf("%w: Content-Range illeggibile", ErrRisposta)
	case t != totale:
		return 0, fmt.Errorf("%w: il server dice %d byte in tutto, il catalogo %d", ErrRisposta, t, totale)
	case a != fatti:
		return 0, fmt.Errorf("%w: il server riprende da %d invece che da %d", ErrRisposta, a, fatti)
	case b < a || b >= t:
		return 0, fmt.Errorf("%w: Content-Range fuori dal file", ErrRisposta)
	case resp.ContentLength >= 0 && resp.ContentLength != b-a+1:
		return 0, fmt.Errorf("%w: Content-Length e Content-Range non tornano", ErrRisposta)
	}
	return b, nil
}

// sincronizzaCartella fa fsync della cartella: la rinomina sopravvive a un blackout.
func sincronizzaCartella(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
