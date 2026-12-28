// Package prenotazione è la prenotazione notturna. Dell'aggiornamento (slice 213b, D-229): il titolare prenota dalla
// pagina «Aggiornamenti» la versione scaricata e controllata, e alle 23:00 `gestrip notte` (gestrip-notte.timer) la
// installa con lo stesso percorso di `gestrip aggiorna`. Dalla slice 215b (D-231) anche del ritorno alla versione di
// prima, prenotato dalla pagina «Torna alla versione di prima» e fatto da `gestrip notte` con il percorso di
// `gestrip torna-indietro -conferma`. Una prenotazione sola alla volta, dell'una o dell'altra operazione. La
// prenotazione sta in un file a parte nella cartella dei dati (in negozio /var/lib/gestrip/prenotazione.json), non
// nel database: la legge e la toglie anche un processo che il database non lo apre ancora, e non viaggia con i backup
// (un ripristino altrove non si porta dietro una prenotazione fatta su un'altra macchina). Regole in docs/SVILUPPO.md,
// «Aggiorna stanotte (slice 213b, D-229)» e «Torna indietro stanotte (slice 215b, D-231)».
//
// Il file è dell'utente del servizio, scritto con un temporaneo nella stessa cartella, fsync, rinomina e fsync della
// cartella: chi lo legge vede la prenotazione di prima o quella nuova, mai un pezzo. La lettura è rigorosa come quella
// dello stato dell'aiutante (internal/aggiorna): un file che non è valido è illeggibile, e una prenotazione
// illeggibile non si esegue mai.
package prenotazione

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/versione"
)

// NomeFile è il nome del file della prenotazione nella cartella dei dati.
const NomeFile = "prenotazione.json"

// Ora è l'ora in cui parte gestrip notte (OnCalendar di deploy/gestrip-notte.timer, un test le tiene uguali), come la
// dice la pagina.
const Ora = "23:00"

// Formato è il solo formato del file che questo programma conosce.
const Formato = 1

// DimensioneMassima è il tetto di lettura del file: una prenotazione con due motivi lunghi sta in pochi KiB.
const DimensioneMassima = 16 << 10

// MassimoMotivo è la lunghezza massima in byte di un motivo (ultimo tentativo o decadenza): i messaggi di
// `gestrip aggiorna` sono più corti; uno più lungo si accorcia con Motivo.
const MassimoMotivo = 2000

// massimoUtente è la lunghezza massima in byte di chi ha prenotato (l'email del titolare: al più 254 caratteri).
const massimoUtente = 320

// Le operazioni prenotabili. OperazioneAggiorna è il pulsante «Aggiorna stanotte» (213b): campi versione e sha256.
// OperazioneTornaIndietro è il pulsante «Torna indietro stanotte» (215b): campi riferimento, attuale e di_prima. Un
// file con un'altra operazione, o con i campi dell'altra, è illeggibile (non si esegue).
const (
	OperazioneAggiorna      = "aggiorna"
	OperazioneTornaIndietro = "torna-indietro"
)

// campiComuni sono i campi obbligatori di ogni prenotazione; campiDi quelli obbligatori di ciascuna operazione (e
// vietati all'altra); campiFacoltativi quelli che possono mancare.
var (
	campiComuni = []string{"formato", "operazione", "utente", "prenotata"}
	campiDi     = map[string][]string{OperazioneAggiorna: {"versione", "sha256"},
		OperazioneTornaIndietro: {"riferimento", "attuale", "di_prima"}}
	campiFacoltativi = []string{"ultimo_tentativo", "decaduta"}
)

// ErrIlleggibile: il file c'è ma non è una prenotazione valida (JSON non valido, troncato, campi sconosciuti,
// ripetuti o mancanti, formato o operazione sconosciuti, valori fuori forma, non un file normale, di un altro utente
// o scrivibile da gruppo e altri). Non si esegue niente; la pagina lo mostra come problema.
var ErrIlleggibile = errors.New("prenotazione illeggibile")

// ErrPacchetto: la cartella del pacchetto o il suo manifest non sono quelli che servono (non c'è, non è una cartella
// vera, il manifest non è un file normale o è troppo grande).
var ErrPacchetto = errors.New("pacchetto prenotato non leggibile")

// Rifiuti di una prenotazione o di un annullamento dalla pagina (la pagina li dice in parole).
var (
	// ErrNonPronta: la versione da prenotare non è più quella scaricata e controllata (o il suo pacchetto non si legge).
	ErrNonPronta = errors.New("la versione da prenotare non è più quella pronta")
	// ErrInUso: la cartella dei download è sotto lucchetto (un controllo degli aggiornamenti, gestrip notte che sta
	// installando o un aggiornamento dalla console).
	ErrInUso = errors.New("la cartella dei download degli aggiornamenti è in uso")
	// ErrNessuna: non c'è una prenotazione da annullare.
	ErrNessuna = errors.New("nessuna prenotazione")
	// ErrAltraOperazione: c'è già una prenotazione valida dell'altra operazione (una sola alla volta: si annulla prima
	// quella), o si chiede di annullare un'operazione che non è quella prenotata.
	ErrAltraOperazione = errors.New("c'è già prenotata l'altra operazione")
	// ErrGiàPrenotata: il ritorno è già prenotato.
	ErrGiàPrenotata = errors.New("il ritorno è già prenotato")
	// ErrNonDisfacibile: adesso non c'è un aggiornamento da disfare, o i conteggi di «cosa si perde» non si sono
	// potuti fare (il titolare deve vederli prima di prenotare).
	ErrNonDisfacibile = errors.New("adesso il ritorno non si può prenotare")
	// ErrSenzaMarcatore: la versione di prima non dichiara «sa: torna-indietro-2» (non conosce prenotazione.json): il
	// ritorno lo fa il tecnico dalla console.
	ErrSenzaMarcatore = errors.New("la versione di prima non sa mostrare l'esito di un ritorno prenotato")
	// ErrDiPrimaNonVa: il programma della versione di prima non c'è, dice un'altra versione, risponde fuori formato o
	// non si può lanciare: non può tornare da sola, il ritorno lo fa il tecnico (slice 215b, terzo giro).
	ErrDiPrimaNonVa = errors.New("la versione di prima non può tornare da sola")
	// ErrStatoIncerto: il cambio non è riuscito e non è riuscito nemmeno rimettere la prenotazione di prima: non si sa
	// quale delle due resta nel file. La pagina non dice «non riuscita», dice di rileggere.
	ErrStatoIncerto = errors.New("stato della prenotazione incerto")
)

// Tentativo è un momento con il suo motivo: l'ultimo tentativo non partito, o la decadenza.
type Tentativo struct {
	Quando time.Time
	Motivo string
}

// Prenotazione è il contenuto del file. Decaduta non nil: la prenotazione non vale più (versione cambiata, pacchetto
// sparito o rifiutato) e non si esegue; resta nel file solo perché la pagina dica il motivo, finché il titolare non
// prenota di nuovo o la toglie.
type Prenotazione struct {
	Operazione string
	// Solo per OperazioneAggiorna: Versione è la versione prenotata; SHA256 l'impronta del suo manifest firmato
	// (ImprontaManifest), in cifre esadecimali minuscole: lo stesso numero di versione con un altro pacchetto non vale.
	Versione, SHA256 string
	// Solo per OperazioneTornaIndietro: Riferimento è l'id dell'aggiornamento da disfare (quello del giornale e di
	// stato.json, lo stesso che usa gestrip torna-indietro -conferma); Attuale la versione da cui si torna indietro
	// (quella installata da quell'aggiornamento), DiPrima quella a cui si torna.
	Riferimento, Attuale, DiPrima string
	// Utente è chi ha prenotato (l'attore dell'audit), Quando quando.
	Utente string
	Quando time.Time
	// UltimoTentativo è l'ultima notte in cui non è partita, con il motivo (nil se nessuna).
	UltimoTentativo *Tentativo
	Decaduta        *Tentativo
}

// Attiva dice se la prenotazione è da eseguire (non decaduta).
func (p Prenotazione) Attiva() bool { return p.Decaduta == nil }

// Percorso è il file della prenotazione nella cartella dei dati dati.
func Percorso(dati string) string { return filepath.Join(dati, NomeFile) }

// suDisco è la forma JSON. I campi facoltativi si scrivono solo se ci sono.
type suDisco struct {
	Formato         int          `json:"formato"`
	Operazione      string       `json:"operazione"`
	Versione        string       `json:"versione,omitempty"`
	SHA256          string       `json:"sha256,omitempty"`
	Riferimento     string       `json:"riferimento,omitempty"`
	Attuale         string       `json:"attuale,omitempty"`
	DiPrima         string       `json:"di_prima,omitempty"`
	Utente          string       `json:"utente"`
	Prenotata       string       `json:"prenotata"` // RFC 3339 in UTC
	UltimoTentativo *tentativoJS `json:"ultimo_tentativo,omitempty"`
	Decaduta        *tentativoJS `json:"decaduta,omitempty"`
}

type tentativoJS struct {
	Quando string `json:"quando"`
	Motivo string `json:"motivo"`
}

// grezzo ha i campi a puntatore: un campo obbligatorio assente o null resta nil e rende illeggibile.
type grezzo struct {
	Formato         *int         `json:"formato"`
	Operazione      *string      `json:"operazione"`
	Versione        *string      `json:"versione"`
	SHA256          *string      `json:"sha256"`
	Riferimento     *string      `json:"riferimento"`
	Attuale         *string      `json:"attuale"`
	DiPrima         *string      `json:"di_prima"`
	Utente          *string      `json:"utente"`
	Prenotata       *string      `json:"prenotata"`
	UltimoTentativo *tentativoGr `json:"ultimo_tentativo"`
	Decaduta        *tentativoGr `json:"decaduta"`
}

type tentativoGr struct {
	Quando *string `json:"quando"`
	Motivo *string `json:"motivo"`
}

func illeggibile(motivo string) error { return fmt.Errorf("%w: %s", ErrIlleggibile, motivo) }

// uidDelProcesso è l'utente del processo (un aggancio per i test).
var uidDelProcesso = os.Geteuid

// Leggi legge la prenotazione. Se il file non c'è: presente falso, nessun errore. Un file che non è una prenotazione
// valida dà un errore che avvolge ErrIlleggibile; un errore di lettura (permessi e simili) è un errore e basta: in
// tutti e due i casi chi la usa non esegue niente.
func Leggi(file string) (p Prenotazione, presente bool, err error) {
	prima, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Prenotazione{}, false, nil
	}
	if err != nil {
		return Prenotazione{}, false, fmt.Errorf("prenotazione: %w", err)
	}
	if !prima.Mode().IsRegular() {
		return Prenotazione{}, true, illeggibile(fmt.Sprintf("non è un file normale (%v)", prima.Mode().Type()))
	}
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ELOOP):
		return Prenotazione{}, true, illeggibile("cambiato durante la lettura")
	case err != nil:
		return Prenotazione{}, true, fmt.Errorf("prenotazione: %w", err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	dopo, err := f.Stat()
	if err != nil || !dopo.Mode().IsRegular() || !os.SameFile(prima, dopo) {
		return Prenotazione{}, true, illeggibile("cambiato durante la lettura")
	}
	// Come la richiesta di scambio per l'aiutante: un file di un altro utente, o che altri possono scrivere, non è
	// stato scritto da GestRip e non si esegue.
	if st, ok := dopo.Sys().(*syscall.Stat_t); !ok || int64(st.Uid) != int64(uidDelProcesso()) {
		return Prenotazione{}, true, illeggibile("il file non è dell'utente del servizio")
	}
	if dopo.Mode().Perm()&0o022 != 0 {
		return Prenotazione{}, true, illeggibile(fmt.Sprintf("il file è scrivibile da gruppo o altri (permessi %v)", dopo.Mode().Perm()))
	}
	b, err := io.ReadAll(io.LimitReader(f, DimensioneMassima+1))
	if err != nil {
		return Prenotazione{}, true, fmt.Errorf("prenotazione: %w", err)
	}
	if len(b) > DimensioneMassima {
		return Prenotazione{}, true, illeggibile("troppo grande")
	}
	p, err = Decodifica(b)
	return p, true, err
}

// Decodifica legge il contenuto del file: un solo oggetto JSON, nessun campo sconosciuto, ripetuto o con maiuscole
// diverse, UTF-8 valido, solo spazi dopo; i campi obbligatori presenti e non null; poi i valori (Controlla).
func Decodifica(b []byte) (Prenotazione, error) {
	if !bytes.HasPrefix(bytes.TrimLeft(b, " \t\r\n"), []byte("{")) {
		return Prenotazione{}, illeggibile("non è un oggetto JSON")
	}
	var g grezzo
	if err := jsonv2.Unmarshal(b, &g, jsonv2.RejectUnknownMembers(true)); err != nil {
		return Prenotazione{}, illeggibile("JSON non valido, troncato, con campi sconosciuti o ripetuti o con dati dopo")
	}
	if g.Formato == nil || g.Operazione == nil || g.Utente == nil || g.Prenotata == nil {
		return Prenotazione{}, illeggibile("manca un campo")
	}
	if *g.Formato != Formato {
		return Prenotazione{}, illeggibile(fmt.Sprintf("formato %d sconosciuto (atteso %d)", *g.Formato, Formato))
	}
	if err := campiDellOperazione(b, *g.Operazione); err != nil {
		return Prenotazione{}, err
	}
	p := Prenotazione{Operazione: *g.Operazione, Utente: *g.Utente}
	for _, c := range []struct{ g, dove *string }{{g.Versione, &p.Versione}, {g.SHA256, &p.SHA256},
		{g.Riferimento, &p.Riferimento}, {g.Attuale, &p.Attuale}, {g.DiPrima, &p.DiPrima}} {
		if c.g != nil {
			*c.dove = *c.g
		}
	}
	q, err := time.Parse(time.RFC3339Nano, *g.Prenotata)
	if err != nil {
		return Prenotazione{}, illeggibile("data della prenotazione non in RFC 3339")
	}
	p.Quando = q
	for _, c := range []struct {
		g    *tentativoGr
		dove **Tentativo
		nome string
	}{{g.UltimoTentativo, &p.UltimoTentativo, "ultimo tentativo"}, {g.Decaduta, &p.Decaduta, "decadenza"}} {
		if c.g == nil {
			continue
		}
		if c.g.Quando == nil || c.g.Motivo == nil {
			return Prenotazione{}, illeggibile("manca un campo di " + c.nome)
		}
		q, err := time.Parse(time.RFC3339Nano, *c.g.Quando)
		if err != nil {
			return Prenotazione{}, illeggibile("data di " + c.nome + " non in RFC 3339")
		}
		*c.dove = &Tentativo{Quando: q, Motivo: *c.g.Motivo}
	}
	if err := Controlla(p); err != nil {
		return Prenotazione{}, err
	}
	return p, nil
}

// campiDellOperazione guarda i nomi dei campi del file (anche quelli null): ci sono tutti quelli dell'operazione, e
// oltre a loro solo i comuni e i facoltativi; nessuno dell'altra operazione. Un'operazione sconosciuta è illeggibile.
func campiDellOperazione(b []byte, operazione string) error {
	propri, ok := campiDi[operazione]
	if !ok {
		return illeggibile(fmt.Sprintf("operazione «%s» sconosciuta", visibile(operazione)))
	}
	var campi map[string]jsontext.Value
	if err := jsonv2.Unmarshal(b, &campi); err != nil {
		return illeggibile("JSON non valido")
	}
	ammessi := map[string]bool{}
	for _, l := range [][]string{campiComuni, propri, campiFacoltativi} {
		for _, c := range l {
			ammessi[c] = true
		}
	}
	for c := range campi {
		if !ammessi[c] {
			return illeggibile(fmt.Sprintf("campo «%s» fuori posto in una prenotazione «%s»", visibile(c), operazione))
		}
	}
	for _, c := range propri {
		if v, ok := campi[c]; !ok || v.Kind() == 'n' {
			return illeggibile("manca un campo")
		}
	}
	return nil
}

// versioneValida: una versione scritta nella sua forma canonica.
func versioneValida(s string) bool {
	v, err := versione.Analizza(s)
	return err == nil && v.String() == s
}

// Controlla dice se i valori sono quelli di una prenotazione valida (errore che avvolge ErrIlleggibile se no): i
// campi dell'operazione validi, quelli dell'altra vuoti.
func Controlla(p Prenotazione) error {
	switch p.Operazione {
	case OperazioneAggiorna:
		if !versioneValida(p.Versione) {
			return illeggibile("versione non valida")
		}
		if !ImprontaValida(p.SHA256) {
			return illeggibile("sha256 non valida")
		}
		if p.Riferimento != "" || p.Attuale != "" || p.DiPrima != "" {
			return illeggibile("campi del ritorno in una prenotazione dell'aggiornamento")
		}
	case OperazioneTornaIndietro:
		if !aggiorna.IdValido(p.Riferimento) {
			return illeggibile("riferimento non valido")
		}
		if !versioneValida(p.Attuale) || !versioneValida(p.DiPrima) || p.Attuale == p.DiPrima {
			return illeggibile("versioni del ritorno non valide")
		}
		if p.Versione != "" || p.SHA256 != "" {
			return illeggibile("campi dell'aggiornamento in una prenotazione del ritorno")
		}
	default:
		return illeggibile(fmt.Sprintf("operazione «%s» sconosciuta", visibile(p.Operazione)))
	}
	if p.Utente == "" || len(p.Utente) > massimoUtente || !testoPulito(p.Utente) {
		return illeggibile("utente non valido")
	}
	if p.Quando.IsZero() {
		return illeggibile("prenotazione senza data")
	}
	for _, t := range []*Tentativo{p.UltimoTentativo, p.Decaduta} {
		if t == nil {
			continue
		}
		if t.Quando.IsZero() || t.Motivo == "" || len(t.Motivo) > MassimoMotivo || !testoPulito(t.Motivo) {
			return illeggibile("motivo o data di un tentativo non validi")
		}
	}
	return nil
}

// ImprontaValida dice se s è una SHA-256 in 64 cifre esadecimali minuscole.
func ImprontaValida(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// testoPulito: UTF-8 valido, senza caratteri di controllo.
func testoPulito(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

// visibile scrive un valore letto dal file senza caratteri di controllo né UTF-8 non valido, per i messaggi.
func visibile(s string) string {
	if len(s) > 64 {
		s = s[:64]
	}
	return strings.ToValidUTF8(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s), "?")
}

// Motivo prepara un messaggio come motivo da scrivere: i caratteri di controllo (a capo compresi) diventano spazi,
// l'UTF-8 non valido «?», e oltre MassimoMotivo byte si taglia su un carattere intero con «…».
func Motivo(s string) string {
	s = strings.ToValidUTF8(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s), "?")
	s = strings.TrimSpace(s)
	if s == "" {
		s = "motivo sconosciuto"
	}
	if len(s) <= MassimoMotivo {
		return s
	}
	const puntini = "…"
	taglio := MassimoMotivo - len(puntini)
	for taglio > 0 && !utf8.RuneStart(s[taglio]) {
		taglio--
	}
	return s[:taglio] + puntini
}

// rinomina è la rinomina del temporaneo (un aggancio per i test della scrittura atomica).
var rinomina = os.Rename

// Scrivi scrive la prenotazione in file: temporaneo 0600 nella stessa cartella, fsync, rinomina sopra il file di
// prima, fsync della cartella. Una prenotazione non valida non si scrive. Con un errore prima della rinomina il file
// di prima resta com'era e il temporaneo si toglie; un errore dell'fsync della cartella dopo la rinomina è un errore
// con la prenotazione nuova già al suo posto.
func Scrivi(file string, p Prenotazione) error {
	if err := Controlla(p); err != nil {
		return fmt.Errorf("prenotazione da scrivere non valida: %w", err)
	}
	d := suDisco{Formato: Formato, Operazione: p.Operazione, Versione: p.Versione, SHA256: p.SHA256,
		Riferimento: p.Riferimento, Attuale: p.Attuale, DiPrima: p.DiPrima, Utente: p.Utente,
		Prenotata: p.Quando.UTC().Format(time.RFC3339Nano)}
	if t := p.UltimoTentativo; t != nil {
		d.UltimoTentativo = &tentativoJS{Quando: t.Quando.UTC().Format(time.RFC3339Nano), Motivo: t.Motivo}
	}
	if t := p.Decaduta; t != nil {
		d.Decaduta = &tentativoJS{Quando: t.Quando.UTC().Format(time.RFC3339Nano), Motivo: t.Motivo}
	}
	b, err := jsonv2.Marshal(d)
	if err != nil {
		return fmt.Errorf("prenotazione: %w", err)
	}
	return ScriviByte(file, append(b, '\n'))
}

// ScriviByte scrive b in file come Scrivi, senza controllarlo: serve a rimettere i byte di prima quando l'audit di un
// cambio non si scrive.
func ScriviByte(file string, b []byte) (err error) {
	dir := filepath.Dir(file)
	f, err := os.CreateTemp(dir, ".prenotazione-*.tmp")
	if err != nil {
		return fmt.Errorf("prenotazione: %w", err)
	}
	tmp := f.Name()
	rinominato := false
	defer func() {
		if !rinominato {
			_ = f.Close()      // già in errore o già chiuso
			_ = os.Remove(tmp) // il temporaneo è solo nostro
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		return fmt.Errorf("prenotazione: %w", err)
	}
	if _, err := f.Write(b); err != nil {
		return fmt.Errorf("prenotazione: %w", err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("prenotazione (fsync): %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("prenotazione: %w", err)
	}
	if err := rinomina(tmp, file); err != nil {
		return fmt.Errorf("prenotazione (rinomina): %w", err)
	}
	rinominato = true
	if err := sincronizzaCartella(dir); err != nil {
		return fmt.Errorf("prenotazione (fsync della cartella): %w", err)
	}
	return nil
}

// LeggiByte dà i byte del file così come sono (nil se non c'è), per rimetterli con ScriviByte.
func LeggiByte(file string) ([]byte, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// Togli toglie il file della prenotazione e rende durevole la cartella. Un file che non c'è non è un errore.
func Togli(file string) error {
	if err := os.Remove(file); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("prenotazione: %w", err)
	}
	if err := sincronizzaCartella(filepath.Dir(file)); err != nil {
		return fmt.Errorf("prenotazione (fsync della cartella): %w", err)
	}
	return nil
}

// sincronizzaCartella è l'fsync della cartella dopo la rinomina o la rimozione (un aggancio per i test).
var sincronizzaCartella = func(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// ImprontaManifest è la SHA-256 del manifest firmato del pacchetto nella cartella (cifre esadecimali minuscole). Il
// manifest firmato elenca ogni file con la sua impronta, e la verifica completa di `gestrip aggiorna` controlla i file
// su di lui: la stessa impronta più la verifica vuol dire lo stesso pacchetto. Il tar scaricato non c'è più dopo
// l'estrazione (slice 213), quindi la SHA-256 dell'indice non si può ricontrollare. La cartella deve essere una
// cartella vera (non un collegamento) e il manifest un file normale entro pacchetto.LimiteManifest.
func ImprontaManifest(cartella string) (string, error) {
	fi, err := os.Lstat(cartella)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrPacchetto, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%w: %s non è una cartella vera", ErrPacchetto, filepath.Base(cartella))
	}
	f, err := os.OpenFile(filepath.Join(cartella, pacchetto.NomeManifest), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrPacchetto, err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	st, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrPacchetto, err)
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%w: il manifest non è un file normale", ErrPacchetto)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, pacchetto.LimiteManifest+1))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrPacchetto, err)
	}
	if n > pacchetto.LimiteManifest {
		return "", fmt.Errorf("%w: manifest troppo grande", ErrPacchetto)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
