package aggiorna

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
	"unicode/utf8"
)

// LunghezzaId è il numero di cifre esadecimali minuscole dell'id di una richiesta di scambio (16 byte casuali).
const LunghezzaId = 32

// IdValido dice se id è scritto come l'id di una richiesta di scambio: esattamente LunghezzaId cifre esadecimali
// minuscole.
func IdValido(id string) bool {
	return len(id) == LunghezzaId && soloCifre(id, "0123456789abcdef")
}

// FormatoStato è il solo formato del file di stato che questo programma conosce.
const FormatoStato = 1

// DimensioneMassimaStato è il tetto di lettura del file di stato.
const DimensioneMassimaStato = 64 << 10

// Esiti dell'ultimo scambio; "" vuol dire nessuno scambio registrato.
//
// Quelli della 212 (D-222) entrano nel formato 1 (con il campo facoltativo dati_nuovi): un programma di prima della 212 legge uno stato con
// uno di questi esiti come illeggibile (si ferma: aggiorna rifiuta, l'eccezione di serve non vale), che è il verso
// prudente. Regole in docs/SVILUPPO.md, «Ritorno automatico (slice 212, D-222)».
const (
	EsitoRiuscito = "riuscito"
	// EsitoFallito: fallito senza altre garanzie; con questo esito la versione di prima non riparte con l'eccezione
	// di serve (D-220, D-222).
	EsitoFallito = "fallito"
	// EsitoRitornoInCorso: esito di transizione del ritorno. Database di prima rimesso e current sulla versione di
	// prima, che sta per essere avviata e controllata; poi «ritornato» o «fallito». gestrip aggiorna non lo prende come
	// esito e continua ad aspettare; l'eccezione di serve per la versione di prima lo accetta.
	EsitoRitornoInCorso = "ritorno-in-corso"
	// EsitoRitornato: la nuova non rispondeva; il database di prima è rimesso al suo posto, current punta di nuovo alla
	// versione di prima, che ha risposto; i dati della nuova sono messi da parte (Scambio.DatiNuovi).
	EsitoRitornato = "ritornato"
	// EsitoFallitoPrima: fallito prima dello scambio di current, con il servizio già fermato; il database non è mai
	// stato toccato e l'aiutante riavvia la versione di prima.
	EsitoFallitoPrima = "fallito-prima"
	// EsitoRientroInCorso: esito di transizione del rientro del torna-indietro (slice 214b, D-225). La versione di
	// prima non rispondeva ed è ferma; dalla 274 (D-269) l'aiutante ha già rimesso il database dell'attuale (era in
	// Scambio.DatiNuovi, con il riferimento) e current sull'attuale, che adesso avvia e controlla. Le versioni di prima della 274
	// lo scrivevano prima di spostare i dati: trovato fermo, può ancora voler dire dati a metà. Poi «rientrato» o «fallito». gestrip
	// torna-indietro non lo prende come esito e continua ad aspettare; l'eccezione di serve per la versione attuale
	// lo accetta, per quella di prima mai.
	EsitoRientroInCorso = "rientro-in-corso"
	// EsitoRientrato: la versione di prima non rispondeva; il database dell'attuale è di nuovo al suo posto, current
	// punta di nuovo all'attuale, che ha risposto. Il database provato dalla versione di prima è in
	// Scambio.DatiNuovi/prima-provata. Il torna-indietro non si riprova.
	EsitoRientrato = "rientrato"
	// EsitoDatiInMovimento: esito di transizione dei tre giri che spostano il database (ritorno automatico, torna-indietro,
	// rientro; slice 274, D-269). L'aiutante lo scrive, durevole, prima della prima rinomina e lo copre solo quando current è
	// durevole sulla versione giusta: finché c'è non si sa quale database è al suo posto e nessuna versione parte. Scambio.DatiNuovi
	// c'è sempre: dove vanno i dati messi da parte. Una versione di prima della 274 legge lo stato come illeggibile e si ferma.
	EsitoDatiInMovimento = "dati-in-movimento"
	// EsitoCambioInCorso: esito di transizione dell'aggiornamento (slice 283, D-285). L'aiutante lo scrive, durevole, prima di cambiare
	// current: nessuna versione parte finché il cambio non è sicuro sul disco. Lo riscrive anche la ripresa di una prova interrotta, mentre
	// decide. Vuol dire solo «non parte nessuno»: il database non è mai stato toccato se current è ancora sulla versione di partenza;
	// sulla nuova può averci già lavorato lei.
	EsitoCambioInCorso = "cambio-in-corso"
	// EsitoProvaInCorso: esito di transizione dell'aggiornamento (slice 283, D-285). current è durevole sulla versione nuova, che
	// l'aiutante avvia e controlla: parte solo lei. Poi «riuscito», o il ritorno. gestrip aggiorna non prende questi due come esiti e
	// continua ad aspettare. Una versione di prima della 283 legge lo stato come illeggibile e si ferma.
	EsitoProvaInCorso = "prova-in-corso"
)

// esitiConosciuti sono gli esiti che questo programma accetta nello stato (una variabile per i test: una versione più vecchia
// ne conosce meno).
var esitiConosciuti = []string{EsitoRiuscito, EsitoFallito, EsitoRitornoInCorso, EsitoRitornato, EsitoFallitoPrima,
	EsitoRientroInCorso, EsitoRientrato, EsitoDatiInMovimento, EsitoCambioInCorso, EsitoProvaInCorso}

// esitiConDati sono gli esiti che possono avere dati_nuovi.
var esitiConDati = []string{EsitoRitornoInCorso, EsitoRitornato, EsitoFallito, EsitoRientroInCorso, EsitoRientrato, EsitoDatiInMovimento}

// ErrStatoIlleggibile: il file di stato c'è ma non è uno stato valido (troncato, vuoto, null, JSON non valido, campi
// sconosciuti, ripetuti o mancanti, dati dopo, formato sconosciuto, non un file normale). Chi lo usa deve fermarsi:
// senza il massimo mai installato non si può escludere un ritorno a una versione vecchia.
var ErrStatoIlleggibile = errors.New("file di stato dell'aggiornamento illeggibile")

// ErrStatoCambiato: il file di stato è cambiato durante la lettura (la rinomina dell'aiutante); avvolto insieme a
// ErrStatoIlleggibile. Rileggere più tardi può andare (slice 215b: di notte il ritorno prenotato si rimanda).
var ErrStatoCambiato = errors.New("cambiato durante la lettura")

// Stato è il file di stato dell'aiutante (in produzione /var/lib/gestrip-scambio/stato.json).
type Stato struct {
	// Massimo è la versione più alta mai installata ("" se nessuna): mai abbassata, vedi AggiornaMassimo.
	Massimo string
	// UltimoScambio è l'esito dell'ultimo scambio di current (lo scrive la 211b).
	UltimoScambio Scambio
}

// Scambio è l'esito di uno scambio di current. Con Esito "" tutti gli altri campi sono vuoti; altrimenti Id è l'id
// della richiesta (IdValido), A è una versione, Da è una versione o "" (nessuna corrente prima) e Quando non è zero.
type Scambio struct {
	Esito     string
	Id        string // id della richiesta a cui risponde (slice 211b): così chi l'ha scritta riconosce il suo esito
	Da, A     string
	Quando    time.Time
	Messaggio string
	// DatiNuovi è il percorso assoluto dei dati della nuova messi da parte dal ritorno (slice 212), "" se nessuno.
	// Facoltativo nel file: si scrive solo se non è vuoto, e c'è solo con gli esiti di esitiConDati; con
	// «dati-in-movimento» c'è sempre.
	DatiNuovi string
	// Riferimento è l'id dell'aggiornamento di un torna-indietro (slice 214, D-224), "" altrimenti: l'aiutante lo scrive
	// solo dopo aver controllato che quell'aggiornamento è l'ultimo, così un tentativo fallito pulito si può rifare.
	// Facoltativo nel file: si scrive solo se non è vuoto (uno stato senza torna-indietro resta uguale byte per byte).
	Riferimento string
}

// statoSuDisco e scambioSuDisco sono la forma JSON; tutti i campi sono sempre scritti.
type statoSuDisco struct {
	Formato       int            `json:"formato"`
	Massimo       string         `json:"massimo"`
	UltimoScambio scambioSuDisco `json:"ultimo_scambio"`
}

type scambioSuDisco struct {
	Esito       string `json:"esito"`
	Id          string `json:"id"`
	Da          string `json:"da"`
	A           string `json:"a"`
	Quando      string `json:"quando"` // RFC 3339 in UTC, "" senza esito
	Messaggio   string `json:"messaggio"`
	DatiNuovi   string `json:"dati_nuovi,omitempty"`
	Riferimento string `json:"riferimento,omitempty"`
}

// statoGrezzo e scambioGrezzo hanno i campi a puntatore: un campo assente o null resta nil e rende illeggibile.
type statoGrezzo struct {
	Formato       *int           `json:"formato"`
	Massimo       *string        `json:"massimo"`
	UltimoScambio *scambioGrezzo `json:"ultimo_scambio"`
}

type scambioGrezzo struct {
	Esito     *string `json:"esito"`
	Id        *string `json:"id"`
	Da        *string `json:"da"`
	A         *string `json:"a"`
	Quando    *string `json:"quando"`
	Messaggio *string `json:"messaggio"`
	// DatiNuovi è facoltativo (assente = ""): con null o con un valore fuori posto lo stato è illeggibile.
	DatiNuovi *string `json:"dati_nuovi"`
	// Riferimento è facoltativo come dati_nuovi (slice 214): vuoto o non valido rende illeggibile.
	Riferimento *string `json:"riferimento"`
}

func illeggibile(motivo string) error { return fmt.Errorf("%w: %s", ErrStatoIlleggibile, motivo) }

// LeggiStato legge il file di stato. Se non c'è: stato vuoto, presente false, nessun errore. Un contenuto non valido
// o un file che non è normale dà un errore che avvolge ErrStatoIlleggibile.
func LeggiStato(file string) (Stato, bool, error) {
	prima, err := os.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Stato{}, false, nil
	}
	if err != nil {
		return Stato{}, false, fmt.Errorf("aggiorna: stato: %w", err)
	}
	if !prima.Mode().IsRegular() {
		return Stato{}, false, illeggibile(fmt.Sprintf("non è un file normale (%v)", prima.Mode().Type()))
	}
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ELOOP):
		return Stato{}, false, fmt.Errorf("%w: %w", ErrStatoIlleggibile, ErrStatoCambiato)
	case err != nil: // permessi e simili: non è un problema del contenuto
		return Stato{}, false, fmt.Errorf("aggiorna: stato: %w", err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	if dopo, err := f.Stat(); err != nil || !dopo.Mode().IsRegular() || !os.SameFile(prima, dopo) {
		return Stato{}, false, fmt.Errorf("%w: %w", ErrStatoIlleggibile, ErrStatoCambiato)
	}
	b, err := io.ReadAll(io.LimitReader(f, DimensioneMassimaStato+1))
	if err != nil {
		return Stato{}, false, fmt.Errorf("aggiorna: stato: %w", err)
	}
	if len(b) > DimensioneMassimaStato {
		return Stato{}, false, illeggibile("troppo grande")
	}
	s, err := decodificaStato(b)
	if err != nil {
		return Stato{}, false, err
	}
	return s, true, nil
}

// decodificaStato: un solo oggetto JSON, nessun campo sconosciuto, ripetuto o con maiuscole diverse, UTF-8 valido,
// solo spazi dopo; tutti i campi presenti e non null; poi i valori.
func decodificaStato(b []byte) (Stato, error) {
	if !bytes.HasPrefix(bytes.TrimLeft(b, " \t\r\n"), []byte("{")) {
		return Stato{}, illeggibile("non è un oggetto JSON")
	}
	var g statoGrezzo
	if err := jsonv2.Unmarshal(b, &g, jsonv2.RejectUnknownMembers(true)); err != nil {
		return Stato{}, illeggibile("JSON non valido, troncato, con campi sconosciuti o ripetuti o con dati dopo")
	}
	if g.Formato == nil || g.Massimo == nil || g.UltimoScambio == nil {
		return Stato{}, illeggibile("manca un campo")
	}
	u := g.UltimoScambio
	if u.Esito == nil || u.Id == nil || u.Da == nil || u.A == nil || u.Quando == nil || u.Messaggio == nil {
		return Stato{}, illeggibile("manca un campo dell'ultimo scambio")
	}
	if *g.Formato != FormatoStato {
		return Stato{}, illeggibile(fmt.Sprintf("formato %d sconosciuto (atteso %d)", *g.Formato, FormatoStato))
	}
	s := Stato{Massimo: *g.Massimo, UltimoScambio: Scambio{Esito: *u.Esito, Id: *u.Id, Da: *u.Da, A: *u.A, Messaggio: *u.Messaggio}}
	if u.DatiNuovi != nil {
		if *u.DatiNuovi == "" {
			return Stato{}, illeggibile("dati_nuovi vuoto")
		}
		s.UltimoScambio.DatiNuovi = *u.DatiNuovi
	}
	if u.Riferimento != nil {
		if *u.Riferimento == "" {
			return Stato{}, illeggibile("riferimento vuoto")
		}
		s.UltimoScambio.Riferimento = *u.Riferimento
	}
	if *u.Quando != "" {
		q, err := time.Parse(time.RFC3339Nano, *u.Quando)
		if err != nil {
			return Stato{}, illeggibile("data dell'ultimo scambio non in RFC 3339")
		}
		s.UltimoScambio.Quando = q
	}
	if p := s.problema(); p != "" {
		return Stato{}, illeggibile(p)
	}
	return s, nil
}

// problema dice cosa non va nei valori ("" se vanno bene).
func (s Stato) problema() string {
	if s.Massimo != "" {
		if _, ok := analizzaNome(s.Massimo); !ok {
			return "massimo non è una versione valida"
		}
	}
	u := s.UltimoScambio
	if u.Esito == "" {
		if u.Id != "" || u.Da != "" || u.A != "" || !u.Quando.IsZero() || u.Messaggio != "" || u.DatiNuovi != "" ||
			u.Riferimento != "" {
			return "ultimo scambio senza esito ma con dati"
		}
		return ""
	}
	if !slices.Contains(esitiConosciuti, u.Esito) {
		return "esito dell'ultimo scambio sconosciuto"
	}
	if u.Esito == EsitoDatiInMovimento && u.DatiNuovi == "" {
		return "dati in movimento senza dati_nuovi"
	}
	if u.DatiNuovi != "" {
		if !slices.Contains(esitiConDati, u.Esito) {
			return "dati_nuovi con un esito che non è del ritorno"
		}
		if !filepath.IsAbs(u.DatiNuovi) || filepath.Clean(u.DatiNuovi) != u.DatiNuovi || !utf8.ValidString(u.DatiNuovi) {
			return "dati_nuovi non è un percorso assoluto pulito"
		}
	}
	if !IdValido(u.Id) {
		return "id della richiesta dell'ultimo scambio non valido"
	}
	if u.Riferimento != "" && (!IdValido(u.Riferimento) || u.Riferimento == u.Id) {
		return "riferimento dell'ultimo scambio non valido"
	}
	if _, ok := analizzaNome(u.A); !ok {
		return "versione d'arrivo dell'ultimo scambio non valida"
	}
	if u.Da != "" {
		if _, ok := analizzaNome(u.Da); !ok {
			return "versione di partenza dell'ultimo scambio non valida"
		}
	}
	if u.Quando.IsZero() {
		return "ultimo scambio senza data"
	}
	return ""
}

// rinominaStato è la rinomina del temporaneo dello stato (un aggancio per i test dell'ordine degli fsync).
var rinominaStato = os.Rename

// scriviStato scrive lo stato: temporaneo nella stessa cartella (0644 qualunque sia la umask), fsync, rinomina, fsync
// della cartella. Non è esportata: fuori si scrive solo con AggiornaMassimo e RegistraScambio. Il massimo non scende
// mai: si rilegge lo stato su disco e si tiene il più alto fra quello e s.Massimo, qualunque cosa passi chi chiama
// (anche uno stato letto prima di un AggiornaMassimo). Uno stato non valido non si scrive; uno stato su disco
// illeggibile dà errore e non si tocca. Con un errore prima della rinomina il file di prima resta com'era.
func scriviStato(file string, s Stato) (err error) {
	if p := s.problema(); p != "" {
		return fmt.Errorf("aggiorna: stato da scrivere non valido: %s", p)
	}
	suDisco, _, err := LeggiStato(file)
	if err != nil {
		return err
	}
	if suDisco.Massimo != "" {
		vd, _ := analizzaNome(suDisco.Massimo) // già controllati
		vs, _ := analizzaNome(s.Massimo)
		if s.Massimo == "" || vd.Confronta(vs) > 0 {
			s.Massimo = suDisco.Massimo
		}
	}
	d := statoSuDisco{Formato: FormatoStato, Massimo: s.Massimo, UltimoScambio: scambioSuDisco{
		Esito: s.UltimoScambio.Esito, Id: s.UltimoScambio.Id, Da: s.UltimoScambio.Da, A: s.UltimoScambio.A, Messaggio: s.UltimoScambio.Messaggio,
		DatiNuovi: s.UltimoScambio.DatiNuovi, Riferimento: s.UltimoScambio.Riferimento}}
	if !s.UltimoScambio.Quando.IsZero() {
		d.UltimoScambio.Quando = s.UltimoScambio.Quando.UTC().Format(time.RFC3339Nano)
	}
	b, err := jsonv2.Marshal(d)
	if err != nil {
		return fmt.Errorf("aggiorna: stato: %w", err)
	}
	b = append(b, '\n')
	dir := filepath.Dir(file)
	f, err := os.CreateTemp(dir, ".stato-*.tmp")
	if err != nil {
		return fmt.Errorf("aggiorna: stato: %w", err)
	}
	tmp := f.Name()
	rinominato := false
	defer func() {
		if !rinominato {
			_ = f.Close()      // già in errore o già chiuso
			_ = os.Remove(tmp) // il temporaneo è solo nostro
		}
	}()
	if err := f.Chmod(0o644); err != nil {
		return fmt.Errorf("aggiorna: stato: %w", err)
	}
	if err := scriviTutto(f, b); err != nil {
		return fmt.Errorf("aggiorna: stato: %w", err)
	}
	if err := sincronizza(f); err != nil {
		return fmt.Errorf("aggiorna: stato (fsync): %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("aggiorna: stato: %w", err)
	}
	if err := rinominaStato(tmp, file); err != nil {
		return fmt.Errorf("aggiorna: stato (rinomina): %w", err)
	}
	rinominato = true
	if err := sincronizzaCartella(dir); err != nil {
		return fmt.Errorf("aggiorna: stato (fsync della cartella): %w", err)
	}
	return nil
}

// RegistraScambio scrive l'esito dell'ultimo scambio: rilegge lo stato (assente: nuovo; illeggibile: errore, non si
// tocca), cambia solo l'esito e riscrive. Il massimo resta quello su disco.
func RegistraScambio(file string, sc Scambio) error {
	if p := (Stato{UltimoScambio: sc}).problema(); p != "" {
		return fmt.Errorf("aggiorna: scambio da registrare non valido: %s", p)
	}
	s, _, err := LeggiStato(file)
	if err != nil {
		return err
	}
	s.UltimoScambio = sc
	return scriviStato(file, s)
}

// AggiornaMassimo alza il massimo mai installato a v se v è più alta (o se non c'era): mai lo abbassa, e con una v
// uguale o più vecchia non scrive niente. Uno stato illeggibile dà errore e non si tocca. Legge e riscrive senza
// lucchetto: chi la chiama (l'aiutante della 211b) gira una volta alla volta.
func AggiornaMassimo(file, v string) error {
	nuova, ok := analizzaNome(v)
	if !ok {
		return fmt.Errorf("aggiorna: «%s» non è una versione valida", visibile(v))
	}
	s, _, err := LeggiStato(file)
	if err != nil {
		return err
	}
	if s.Massimo != "" {
		vecchio, _ := analizzaNome(s.Massimo) // già controllato da LeggiStato
		if nuova.Confronta(vecchio) <= 0 {
			return nil
		}
	}
	s.Massimo = v
	return scriviStato(file, s)
}
