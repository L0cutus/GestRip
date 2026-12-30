// Package giornale è il giornale delle operazioni di ciclo di vita (slice 210, D-207; voce OPS-22, PIANO §2.6):
// un'operazione alla volta e niente pasticci dopo un blackout.
//
//   - Il lucchetto (Prendi): flock esclusivo su .lucchetto-giornale nella cartella dei dati, senza aspettare, come il
//     lucchetto dei backup (slice 124). Un secondo comando esce subito con ErrOccupato. Il kernel lo toglie da solo se
//     il processo muore (SIGKILL, blackout).
//   - Il giornale (giornale.json, accanto al database): l'intenzione (operazione, versione da/a, elenco dei passi),
//     il passo corrente e l'esito. Ogni scrittura va in un file temporaneo nella stessa cartella, fsync, rinomina
//     sopra il giornale, fsync della cartella: dopo un blackout c'è il giornale vecchio o il nuovo, mai mezzo.
//   - La lettura (Leggi) dà uno Stato; Stato.Fermo dice se GestRip deve rifiutarsi di partire. Fermano solo
//     un'operazione interrotta (o ancora in corso), un giornale illeggibile e una fallita senza ritorno pulito.
//     Non si indovina mai: lo sblocco è solo a mano (Risolvi), dopo che il tecnico ha controllato.
//
// Un temporaneo rimasto (blackout fra la scrittura e la rinomina) non si usa mai: il giornale valido resta quello
// che c'era. Leggi lo segnala in Lettura.Temporanei e nessuno lo toglie da solo (lo toglie il tecnico, se vuole).
//
// Ordine dei lucchetti: questo viene prima di tutti gli altri (backup, media). Lo prendono gestrip giornale risolvi,
// gestrip aggiorna e torna-indietro (che scrivono il giornale), restore, conferma-ripristino e import (solo il
// lucchetto, slice 211c), la pulizia dei resti di serve (216a) e, dalla slice console (D-227), i comandi della console
// che scrivono nella cartella dei dati, backup a mano compreso (supera la D-220 F per il backup a mano); il backup
// notturno ed «Esegui adesso» dentro serve no. gestrip aggiorna tiene in più il lucchetto dell'aggiornamento
// (PrendiAggiornamento), preso dopo questo e lasciato prima.
package giornale

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Le operazioni che passano dall'aiutante dello scambio, come stanno nel giornale: le scrivono gestrip aggiorna e gestrip
// torna-indietro, le legge anche l'aiutante quando chiude un'operazione interrotta (slice 269).
const (
	OperazioneAggiornamento = "aggiornamento"
	OperazioneTornaIndietro = "torna-indietro"
)

// I passi in cui l'aiutante lavora, l'ultimo delle due operazioni: serve parte con il giornale «in corso» solo lì, e la ripresa
// di un ritorno li pretende (slice 276).
const (
	PassoAvvio   = "avvio e controllo"
	PassoRitorno = "ritorno e controllo"
)

const (
	// NomeGiornale è il file del giornale nella cartella dei dati.
	NomeGiornale = "giornale.json"
	// NomeLucchetto è il file del flock, nella cartella dei dati. Il file resta: conta solo il flock.
	NomeLucchetto = ".lucchetto-giornale"
	// FormatoAttuale è la versione del formato di giornale.json: un formato diverso è illeggibile.
	FormatoAttuale = 1

	prefissoTemporaneo = ".giornale-"
	suffissoTemporaneo = ".tmp"
	prefissoStorico    = "giornale-storico-"
	dimensioneMassima  = 1 << 20
	massimoStorici     = 1000
)

// Stato è lo stato del giornale. Lo zero non è uno stato: ferma, come ogni valore sconosciuto.
type Stato int

const (
	// Nessuna: il giornale non c'è (nessuna operazione mai fatta). Non ferma.
	Nessuna Stato = iota + 1
	// RisoltaAMano: l'ultima operazione è stata risolta a mano dal tecnico; nessuna operazione in sospeso. Non ferma.
	RisoltaAMano
	// Riuscita: l'ultima operazione è finita bene. Non ferma.
	Riuscita
	// FallitaConRitorno: l'ultima operazione è fallita ed è tornata indietro pulita. Non ferma (avviso).
	FallitaConRitorno
	// InCorso: intenzione senza esito e il lucchetto è tenuto da un processo vivo. Ferma.
	InCorso
	// Interrotta: intenzione senza esito e nessuno tiene il lucchetto (blackout, SIGKILL, disco pieno). Ferma.
	Interrotta
	// FallitaSenzaRitorno: l'operazione è fallita e il ritorno indietro non è riuscito del tutto. Ferma.
	FallitaSenzaRitorno
	// Illeggibile: il giornale c'è ma è troncato, non valido o non si legge. Ferma.
	Illeggibile
)

// Fermo dice se con questo stato GestRip non deve partire né iniziare un'altra operazione.
func (s Stato) Fermo() bool {
	switch s {
	case Nessuna, RisoltaAMano, Riuscita, FallitaConRitorno:
		return false
	default:
		return true
	}
}

func (s Stato) String() string {
	switch s {
	case Nessuna:
		return "nessuna operazione"
	case RisoltaAMano:
		return "risolta a mano"
	case Riuscita:
		return "riuscita"
	case FallitaConRitorno:
		return "fallita con ritorno indietro pulito"
	case InCorso:
		return "in corso"
	case Interrotta:
		return "interrotta"
	case FallitaSenzaRitorno:
		return "fallita senza ritorno indietro pulito"
	case Illeggibile:
		return "giornale illeggibile"
	default:
		return fmt.Sprintf("Stato(%d)", int(s))
	}
}

// Esito è l'esito scritto da Fine.
type Esito string

const (
	EsitoRiuscita            Esito = "riuscita"
	EsitoFallitaConRitorno   Esito = "fallita_ritorno_pulito"
	EsitoFallitaSenzaRitorno Esito = "fallita_senza_ritorno"
)

func (e Esito) valido() bool {
	return e == EsitoRiuscita || e == EsitoFallitaConRitorno || e == EsitoFallitaSenzaRitorno
}

// Registrazione è il contenuto di giornale.json: un'operazione (intenzione, passo, esito) oppure, dopo Risolvi, solo
// la risoluzione a mano.
type Registrazione struct {
	Formato    int        `json:"formato"`
	Operazione string     `json:"operazione,omitempty"`
	Da         string     `json:"da,omitempty"`
	A          string     `json:"a,omitempty"`
	Passi      []string   `json:"passi,omitempty"`
	Iniziata   *time.Time `json:"iniziata,omitempty"`
	// Passo è il passo iniziato per ultimo, da 1 a len(Passi); 0: nessun passo ancora iniziato. Si scrive prima di
	// fare il passo: con l'esito mancante, il lavoro si è fermato durante questo passo (o subito dopo).
	Passo   int          `json:"passo"`
	Esito   Esito        `json:"esito,omitempty"`
	Finita  *time.Time   `json:"finita,omitempty"`
	Errore  string       `json:"errore,omitempty"`
	Risolta *Risoluzione `json:"risolta_a_mano,omitempty"`
	// Id è facoltativo (slice 211c, D-220): l'id della richiesta di scambio di gestrip aggiorna, 32 cifre esadecimali
	// minuscole come aggiorna.IdValido. Entra nel formato 1 senza cambiarne il numero perché nessuna macchina aveva
	// ancora scritto un giornale; è facoltativo, quindi un giornale senza id resta valido. L'eccezione di serve
	// (D-207/D-220) lo confronta con l'id dell'esito nel file di stato dell'aiutante.
	Id string `json:"id,omitempty"`
}

// Risoluzione è lo sblocco a mano scritto da Risolvi.
type Risoluzione struct {
	Quando time.Time `json:"quando"`
	Nota   string    `json:"nota,omitempty"`
	// Storico è il nome (nella cartella dei dati) del giornale di prima, conservato byte per byte.
	Storico    string `json:"storico"`
	StatoPrima string `json:"stato_prima"`
}

// Lettura è quello che Leggi ha trovato.
type Lettura struct {
	Stato    Stato
	Percorso string
	// Reg è la registrazione letta; nil se il giornale manca o è illeggibile.
	Reg *Registrazione
	// Problema dice perché il giornale è illeggibile.
	Problema string
	// Temporanei sono i file temporanei del giornale rimasti nella cartella (scritture mai rinominate): ignorati.
	Temporanei []string
}

// Leggi legge il giornale della cartella dei dati dati. Non scrive e non crea niente; non dà errori: ogni problema
// è lo stato Illeggibile, che ferma. Con un'operazione senza esito guarda il lucchetto: tenuto da un processo vivo è
// InCorso, libero è Interrotta.
func Leggi(dati string) Lettura { return leggi(dati, true) }

func leggi(dati string, sonda bool) Lettura {
	let := Lettura{Percorso: filepath.Join(dati, NomeGiornale), Temporanei: temporanei(dati)}
	reg, problema, err := leggiFile(let.Percorso)
	switch {
	case errors.Is(err, os.ErrNotExist):
		let.Stato = Nessuna
		return let
	case err != nil:
		let.Stato, let.Problema = Illeggibile, err.Error()
		return let
	case problema != "":
		let.Stato, let.Problema = Illeggibile, problema
		return let
	}
	let.Reg = reg
	switch {
	case reg.Risolta != nil:
		let.Stato = RisoltaAMano
	case reg.Esito == EsitoRiuscita:
		let.Stato = Riuscita
	case reg.Esito == EsitoFallitaConRitorno:
		let.Stato = FallitaConRitorno
	case reg.Esito == EsitoFallitaSenzaRitorno:
		let.Stato = FallitaSenzaRitorno
	case sonda && lucchettoTenuto(dati):
		let.Stato = InCorso
	default:
		let.Stato = Interrotta
	}
	return let
}

// leggiFile legge e controlla giornale.json: err per un file che non si apre (ErrNotExist se manca), problema per un
// contenuto non valido.
func leggiFile(p string) (*Registrazione, string, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, "", err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Sprintf("%s non è un file normale (%v)", NomeGiornale, fi.Mode().Type()), nil
	}
	f, err := apriSenzaSeguire(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) { // sparito fra Lstat e open: non è «assente», è strano
			return nil, "", fmt.Errorf("%s sparito durante la lettura", NomeGiornale)
		}
		return nil, "", err
	}
	b, err := io.ReadAll(io.LimitReader(f, dimensioneMassima+1))
	_ = f.Close() // solo lettura
	if err != nil {
		return nil, "", err
	}
	if len(b) > dimensioneMassima {
		return nil, "troppo grande per essere un giornale", nil
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, "vuoto", nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var reg *Registrazione
	if err := dec.Decode(&reg); err != nil {
		return nil, "JSON non valido o troncato: " + err.Error(), nil
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, "dati in più dopo il JSON", nil
	}
	if reg == nil {
		return nil, "vuoto (null)", nil
	}
	if p := valida(reg); p != "" {
		return nil, p, nil
	}
	return reg, "", nil
}

// valida dice cosa non va in una registrazione decodificata ("" se va bene).
func valida(r *Registrazione) string {
	if r.Formato != FormatoAttuale {
		return fmt.Sprintf("formato %d sconosciuto (atteso %d)", r.Formato, FormatoAttuale)
	}
	if r.Id != "" && !idValido(r.Id) {
		return "id non valido (servono 32 cifre esadecimali minuscole)"
	}
	if r.Risolta != nil {
		if r.Id != "" || r.Operazione != "" || r.Da != "" || r.A != "" || len(r.Passi) > 0 || r.Iniziata != nil || r.Passo != 0 ||
			r.Esito != "" || r.Finita != nil || r.Errore != "" {
			return "risoluzione a mano insieme a un'operazione"
		}
		if r.Risolta.Quando.IsZero() || r.Risolta.Storico == "" {
			return "risoluzione a mano senza data o senza storico"
		}
		return ""
	}
	switch {
	case strings.TrimSpace(r.Operazione) == "":
		return "operazione senza nome"
	case len(r.Passi) == 0:
		return "operazione senza passi"
	case r.Iniziata == nil:
		return "operazione senza data d'inizio"
	case r.Passo < 0 || r.Passo > len(r.Passi):
		return fmt.Sprintf("passo %d fuori dall'elenco di %d passi", r.Passo, len(r.Passi))
	case r.Esito != "" && !r.Esito.valido():
		return fmt.Sprintf("esito %q sconosciuto", r.Esito)
	case (r.Esito == "") != (r.Finita == nil):
		return "esito e data di fine non vanno insieme"
	}
	for _, p := range r.Passi {
		if strings.TrimSpace(p) == "" {
			return "passo senza nome"
		}
	}
	return ""
}

// temporanei dà i nomi dei temporanei del giornale rimasti in dati, in ordine.
func temporanei(dati string) []string {
	voci, err := os.ReadDir(dati)
	if err != nil {
		return nil
	}
	var nomi []string
	for _, v := range voci {
		if n := v.Name(); strings.HasPrefix(n, prefissoTemporaneo) && strings.HasSuffix(n, suffissoTemporaneo) {
			nomi = append(nomi, n)
		}
	}
	sort.Strings(nomi)
	return nomi
}

// ErrOccupato: un'altra operazione tiene il lucchetto, in questo processo o in un altro.
var ErrOccupato = errors.New("un'altra operazione sul programma (aggiornamento, ritorno, torna-indietro, ripristino, import, " +
	"risoluzione del giornale, pulizia dei resti o un comando della console come backup o invito) è in corso adesso: " +
	"riprova quando ha finito")

// ErrNienteDaRisolvere: Risolvi su un giornale che non ferma.
var ErrNienteDaRisolvere = errors.New("niente da risolvere")

// ErrNonFileNormale: Risolvi su un giornale.json che non è un file normale (una cartella, un collegamento): non si
// tocca, lo sposta a mano il tecnico.
var ErrNonFileNormale = errors.New(NomeGiornale + " non è un file normale")

// errSenzaLucchetto: scrittura senza il lucchetto preso.
var errSenzaLucchetto = errors.New("giornale: scrittura senza il lucchetto delle operazioni")

// ErrFermo: Inizia su un giornale che ferma. Lettura dice cosa ha trovato.
type ErrFermo struct{ Lettura Lettura }

func (e *ErrFermo) Error() string {
	return fmt.Sprintf("giornale: l'operazione precedente è %s: prima va risolta a mano (gestrip giornale stato)", e.Lettura.Stato)
}

// Lucchetto è il lucchetto delle operazioni preso.
type Lucchetto struct {
	dati string
	f    *os.File
}

// Prendi prende il lucchetto delle operazioni della cartella dei dati dati, senza aspettare: se è tenuto, ErrOccupato.
func Prendi(dati string) (*Lucchetto, error) {
	assoluta, err := filepath.Abs(dati)
	if err != nil {
		return nil, fmt.Errorf("giornale: lucchetto delle operazioni: %w", err)
	}
	f, err := bloccaFile(filepath.Join(assoluta, NomeLucchetto))
	if err != nil {
		return nil, err
	}
	return &Lucchetto{dati: assoluta, f: f}, nil
}

// TieniOperazioni è Prendi senza mai creare il file, per l'aiutante (slice 276), come TieniAggiornamento.
func TieniOperazioni(dati string) (*Lucchetto, error) {
	f, err := bloccaFileEsistente(filepath.Join(dati, NomeLucchetto))
	if err != nil {
		return nil, err
	}
	return &Lucchetto{dati: dati, f: f}, nil
}

// preso dice se il lucchetto è ancora tenuto.
func (l *Lucchetto) preso() bool { return l != nil && l.f != nil }

// Rilascia lascia il lucchetto. Una seconda volta non fa niente.
func (l *Lucchetto) Rilascia() error {
	if !l.preso() {
		return nil
	}
	f := l.f
	l.f = nil
	return f.Close()
}

// NomeLucchettoAggiornamento è il file del lucchetto dell'aggiornamento, nella cartella dei dati (slice 211c, D-220).
const NomeLucchettoAggiornamento = ".lucchetto-aggiornamento"

// LucchettoAggiornamento è il lucchetto tenuto SOLO da gestrip aggiorna, per tutto il suo giro, insieme a quello
// delle operazioni (preso prima, lasciato dopo). Il lucchetto delle operazioni lo tengono anche restore, import,
// conferma-ripristino e risolvi: l'eccezione di serve (cmd/gestrip) sonda questo, così un'operazione di un altro
// comando non passa per un aggiornamento vivo. Non serve a scrivere il giornale.
type LucchettoAggiornamento struct{ f *os.File }

// PrendiAggiornamento prende il lucchetto dell'aggiornamento di dati senza aspettare: tenuto → ErrOccupato.
func PrendiAggiornamento(dati string) (*LucchettoAggiornamento, error) {
	assoluta, err := filepath.Abs(dati)
	if err != nil {
		return nil, fmt.Errorf("giornale: lucchetto dell'aggiornamento: %w", err)
	}
	f, err := bloccaFile(filepath.Join(assoluta, NomeLucchettoAggiornamento))
	if err != nil {
		return nil, err
	}
	return &LucchettoAggiornamento{f: f}, nil
}

// TieniAggiornamento prende il lucchetto dell'aggiornamento di dati senza mai creare il file: lo usa l'aiutante, che è root
// e non deve lasciare file suoi nella cartella dell'utente del servizio (slice 269, D-266). Tenuto → ErrOccupato; se il
// file manca l'errore avvolge os.ErrNotExist.
func TieniAggiornamento(dati string) (*LucchettoAggiornamento, error) {
	f, err := bloccaFileEsistente(filepath.Join(dati, NomeLucchettoAggiornamento))
	if err != nil {
		return nil, err
	}
	return &LucchettoAggiornamento{f: f}, nil
}

// Rilascia lascia il lucchetto dell'aggiornamento. Una seconda volta, o su nil, non fa niente.
func (l *LucchettoAggiornamento) Rilascia() error {
	if l == nil || l.f == nil {
		return nil
	}
	f := l.f
	l.f = nil
	return f.Close()
}

// AggiornamentoInCorso dice se un processo vivo tiene il lucchetto dell'aggiornamento di dati. Non crea niente; nel
// dubbio dice di no.
func AggiornamentoInCorso(dati string) bool {
	return fileTenuto(filepath.Join(dati, NomeLucchettoAggiornamento))
}

// NomeLucchettoServe è il file del lucchetto di chi ha il database aperto, nella cartella dei dati (slice 285, D-287). Non si cancella mai.
const NomeLucchettoServe = ".lucchetto-serve"

// LucchettoServe è il lucchetto che gestrip serve tiene finché vive, condiviso: un serve lanciato a mano e dimenticato non impedisce al
// servizio di partire. L'aiutante lo prende esclusivo, a servizio fermo, prima di toccare current e i dati: se è tenuto c'è un altro
// serve, che systemd non conosce e non ferma (voce 87).
type LucchettoServe struct{ f *os.File }

// TieniServe prende il lucchetto condiviso di dati, e crea il file se manca. ErrOccupato: lo ha l'aiutante.
func TieniServe(dati string) (*LucchettoServe, error) {
	f, err := bloccaServe(filepath.Join(dati, NomeLucchettoServe), false)
	if err != nil {
		return nil, err
	}
	return &LucchettoServe{f: f}, nil
}

// PreparaLucchettoServe crea il file se manca e non tiene niente. Lo chiama chi sta per chiedere qualcosa all'aiutante, che è root e nella
// cartella dell'utente del servizio non lascia file suoi.
func PreparaLucchettoServe(dati string) error {
	return creaServe(filepath.Join(dati, NomeLucchettoServe))
}

// EscludiServe prende il lucchetto esclusivo di dati senza mai creare il file. ErrOccupato: un serve è vivo. File che manca: l'errore
// avvolge os.ErrNotExist, e non si sa se c'è un serve.
func EscludiServe(dati string) (*LucchettoServe, error) {
	f, err := bloccaServe(filepath.Join(dati, NomeLucchettoServe), true)
	if err != nil {
		return nil, err
	}
	return &LucchettoServe{f: f}, nil
}

// Rilascia lascia il lucchetto. Una seconda volta, o su nil, non fa niente.
func (l *LucchettoServe) Rilascia() error {
	if l == nil || l.f == nil {
		return nil
	}
	f := l.f
	l.f = nil
	return f.Close()
}

// Operazione è un'operazione scritta nel giornale da Inizia.
type Operazione struct {
	l        *Lucchetto
	orologio clock.Orologio
	reg      Registrazione
	finita   bool
}

// Inizia scrive l'intenzione (Passo 0, nessun esito) e dà l'operazione. Solo con il lucchetto preso; con un giornale
// che ferma rifiuta con *ErrFermo senza toccarlo. Un giornale chiuso (riuscita, fallita con ritorno pulito, risolta a
// mano) prima si archivia sempre nello storico (collegamento fisso, byte per byte, nome datato mai sovrascritto),
// poi si sostituisce. Il chiamante non deve fare niente dell'operazione prima che Inizia sia tornata senza errore: se
// Inizia fallisce, l'operazione non è iniziata. Attenzione: se la rinomina riesce ma l'fsync della cartella dopo
// fallisce, Inizia dà errore ma giornale.json può già dire l'intenzione: alla lettura dopo sarà «interrotta», che
// ferma finché il tecnico non risolve (non si indovina). Lo stesso vale per Passo e Fine.
func Inizia(l *Lucchetto, o clock.Orologio, operazione, da, a string, passi []string) (*Operazione, error) {
	return IniziaConId(l, o, operazione, da, a, "", passi)
}

// IniziaConId è Inizia con l'id facoltativo dell'operazione ("" nessuno; altrimenti 32 cifre esadecimali minuscole):
// gestrip aggiorna (slice 211c) ci scrive l'id della sua richiesta di scambio.
func IniziaConId(l *Lucchetto, o clock.Orologio, operazione, da, a, id string, passi []string) (*Operazione, error) {
	if !l.preso() {
		return nil, errSenzaLucchetto
	}
	if id != "" && !idValido(id) {
		return nil, errors.New("giornale: id dell'operazione non valido (servono 32 cifre esadecimali minuscole)")
	}
	if strings.TrimSpace(operazione) == "" || len(passi) == 0 {
		return nil, errors.New("giornale: un'operazione vuole un nome e almeno un passo")
	}
	for _, p := range passi {
		if strings.TrimSpace(p) == "" {
			return nil, errors.New("giornale: un passo senza nome")
		}
	}
	let := leggi(l.dati, false)
	if let.Stato.Fermo() {
		return nil, &ErrFermo{Lettura: let}
	}
	inizio := o.Adesso().UTC()
	if let.Stato != Nessuna {
		if _, err := conservaStorico(l.dati, clock.Formatta(inizio, "20060102-150405")); err != nil {
			return nil, err
		}
	}
	op := &Operazione{l: l, orologio: o, reg: Registrazione{Formato: FormatoAttuale, Operazione: operazione, Da: da, A: a,
		Passi: append([]string(nil), passi...), Iniziata: &inizio, Id: id}}
	if err := scriviAtomico(l.dati, op.reg); err != nil {
		return nil, err
	}
	return op, nil
}

// NonFermo rifiuta con *ErrFermo se il giornale ferma, come farebbe Inizia. I comandi lo chiamano prima di prendere il
// lucchetto dell'aggiornamento: con tutti e due i lucchetti in mano, anche per un istante, l'operazione interrotta di un
// altro sembrerebbe viva a serve (eccezione della D-207) e all'aiutante (slice 269).
func NonFermo(l *Lucchetto) error {
	if !l.preso() {
		return errSenzaLucchetto
	}
	if let := leggi(l.dati, false); let.Stato.Fermo() {
		return &ErrFermo{Lettura: let}
	}
	return nil
}

// Riprendi dà l'operazione interrotta r, per scriverne l'esito (slice 269, D-264): serve la usa quando l'esito dell'aiutante
// per lo stesso id c'è già. Rilegge il giornale sotto il lucchetto: se non è «interrotta», o non è più identico a quello
// letto prima, è un errore e non scrive niente.
func Riprendi(l *Lucchetto, o clock.Orologio, r *Registrazione) (*Operazione, error) {
	if !l.preso() {
		return nil, errSenzaLucchetto
	}
	let := leggi(l.dati, false)
	if let.Stato != Interrotta || !idValido(r.Id) || !reflect.DeepEqual(let.Reg, r) {
		return nil, fmt.Errorf("giornale: l'operazione %s non è più quella interrotta (il giornale dice «%s»)", r.Id, let.Stato)
	}
	return &Operazione{l: l, orologio: o, reg: *let.Reg}, nil
}

// Passo scrive che il passo n (da 1) sta per cominciare. I passi vanno solo avanti; si può saltarne. Con un errore
// il passo non va fatto; se l'errore viene dall'fsync della cartella dopo una rinomina riuscita, il giornale può già
// dire il passo nuovo (vedi Inizia): in ogni caso, senza Fine, alla lettura dopo è «interrotta».
func (op *Operazione) Passo(n int) error {
	if err := op.utilizzabile(); err != nil {
		return err
	}
	if n <= op.reg.Passo || n > len(op.reg.Passi) {
		return fmt.Errorf("giornale: passo %d non valido (passo attuale %d di %d)", n, op.reg.Passo, len(op.reg.Passi))
	}
	nuova := op.reg
	nuova.Passo = n
	if err := scriviAtomico(op.l.dati, nuova); err != nil {
		return err
	}
	op.reg = nuova
	return nil
}

// Fine scrive l'esito. Dopo Fine (anche andata male a metà) l'operazione non si usa più. Un errore di Fine lascia il
// giornale senza esito: alla lettura dopo è «interrotta», che ferma (non si indovina).
func (op *Operazione) Fine(e Esito, errore string) error {
	if err := op.utilizzabile(); err != nil {
		return err
	}
	if !e.valido() {
		return fmt.Errorf("giornale: esito %q sconosciuto", e)
	}
	op.finita = true
	nuova := op.reg
	fine := op.orologio.Adesso().UTC()
	nuova.Esito, nuova.Finita, nuova.Errore = e, &fine, errore
	if err := scriviAtomico(op.l.dati, nuova); err != nil {
		return err
	}
	op.reg = nuova
	return nil
}

func (op *Operazione) utilizzabile() error {
	if op.finita {
		return errors.New("giornale: l'operazione è già finita")
	}
	if !op.l.preso() {
		return errSenzaLucchetto
	}
	return nil
}

// Risolvi sblocca a mano un giornale che ferma, dopo che il tecnico ha controllato: il giornale di prima resta così
// com'è (un collegamento fisso, byte per byte) in giornale-storico-AAAAMMGG-hhmmss[-N].json accanto, mai
// sovrascritto, e il giornale corrente diventa «risolta a mano» con data, nota e stato di prima. Non cancella niente
// e non indovina: non tocca i dati, né i temporanei rimasti. Solo con il lucchetto preso; su un giornale che non
// ferma, ErrNienteDaRisolvere.
func Risolvi(l *Lucchetto, o clock.Orologio, nota string) (Risoluzione, error) {
	if !l.preso() {
		return Risoluzione{}, errSenzaLucchetto
	}
	let := leggi(l.dati, false)
	if !let.Stato.Fermo() {
		return Risoluzione{}, fmt.Errorf("%w: il giornale dice «%s»", ErrNienteDaRisolvere, let.Stato)
	}
	if fi, err := os.Lstat(let.Percorso); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		// Un collegamento non si sposta alla cieca: può puntare a qualcosa che serve.
		dove := "non riesco a leggere dove punta"
		if dest, err := os.Readlink(let.Percorso); err == nil {
			dove = "punta a " + strconv.Quote(dest) // Quote rende visibili controllo, bidi e U+2028/2029
		}
		return Risoluzione{}, &erroreNonFileNormale{testo: NomeGiornale + " è un collegamento (" + dove + "): non lo tocco. " +
			"Guarda prima cosa contiene e dove punta; se non sai cosa sia, non spostarlo e chiama chi ti aiuta con GestRip."}
	} else if err == nil && !fi.Mode().IsRegular() {
		return Risoluzione{}, fmt.Errorf("%w (è %s): non lo tocco. Spostalo a mano fuori dalla cartella dei dati (per "+
			"esempio in una cartella da controllare), poi rilancia gestrip giornale stato: senza giornale GestRip riparte "+
			"e risolvi non serve più", ErrNonFileNormale, tipoDi(fi.Mode()))
	}
	adesso := o.Adesso().UTC()
	storico, err := conservaStorico(l.dati, clock.Formatta(adesso, "20060102-150405"))
	if err != nil {
		return Risoluzione{}, err
	}
	r := Risoluzione{Quando: adesso, Nota: nota, Storico: storico, StatoPrima: let.Stato.String()}
	if err := scriviAtomico(l.dati, Registrazione{Formato: FormatoAttuale, Risolta: &r}); err != nil {
		return Risoluzione{}, fmt.Errorf("giornale: il giornale di prima è conservato in %s, ma non riesco a scrivere la "+
			"risoluzione, quindi il giornale è ancora fermo: sistemato il problema, rilancia risolvi (farà un altro "+
			"storico): %w", storico, err)
	}
	return r, nil
}

// Storico dà le operazioni conservate nello storico della cartella dei dati (giornale-storico-AAAAMMGG-hhmmss[-N].json,
// scritti da Inizia e da Risolvi), dalla più recente alla più vecchia: per nome, cioè per il timbro dell'archiviazione
// e poi per il numero (crescono con il tempo; la data di chiusura no: un giornale archiviato da Risolvi non ne ha).
// Un file storico illeggibile o non valido è un errore: chi cerca una catena di operazioni si deve fermare. Non scrive
// niente.
func Storico(dati string) ([]Registrazione, error) {
	voci, err := os.ReadDir(dati)
	if err != nil {
		return nil, fmt.Errorf("giornale: storico: %w", err)
	}
	type voce struct {
		reg    Registrazione
		timbro string
		n      int
	}
	var tutte []voce
	for _, v := range voci {
		timbro, n, ok := nomeStorico(v.Name())
		if !ok {
			continue
		}
		r, problema, err := leggiFile(filepath.Join(dati, v.Name()))
		if err != nil {
			// %w: chi legge distingue una lettura non riuscita (permessi, I/O) da un file rotto (slice 215b).
			return nil, fmt.Errorf("giornale: storico %s illeggibile: %w", v.Name(), err)
		}
		if problema != "" {
			return nil, fmt.Errorf("giornale: storico %s illeggibile: %s", v.Name(), problema)
		}
		tutte = append(tutte, voce{reg: *r, timbro: timbro, n: n})
	}
	sort.Slice(tutte, func(i, j int) bool {
		if tutte[i].timbro != tutte[j].timbro {
			return tutte[i].timbro > tutte[j].timbro
		}
		return tutte[i].n > tutte[j].n
	})
	regs := make([]Registrazione, len(tutte))
	for i, x := range tutte {
		regs[i] = x.reg
	}
	return regs, nil
}

// LeggiStorico legge un solo storico della cartella dei dati per nome (per esempio Risoluzione.Storico, per dire quale
// operazione ha risolto il tecnico: slice 223). Il nome deve essere un nome di storico senza cartelle; un file che
// manca, che non è un file normale o rovinato è un errore. Non scrive niente.
func LeggiStorico(dati, nome string) (*Registrazione, error) {
	if _, _, ok := nomeStorico(nome); !ok || filepath.Base(nome) != nome {
		return nil, fmt.Errorf("giornale: %q non è il nome di uno storico", nome)
	}
	r, problema, err := leggiFile(filepath.Join(dati, nome))
	if err != nil {
		return nil, fmt.Errorf("giornale: storico %s: %w", nome, err)
	}
	if problema != "" {
		return nil, fmt.Errorf("giornale: storico %s illeggibile: %s", nome, problema)
	}
	return r, nil
}

// nomeStorico legge un nome di storico: il timbro AAAAMMGG-hhmmss e il numero (1 senza suffisso).
func nomeStorico(nome string) (string, int, bool) {
	resto, ok := strings.CutPrefix(nome, prefissoStorico)
	if !ok {
		return "", 0, false
	}
	resto, ok = strings.CutSuffix(resto, ".json")
	if !ok || len(resto) < 15 {
		return "", 0, false
	}
	timbro, suffisso := resto[:15], resto[15:]
	if _, err := time.Parse("20060102-150405", timbro); err != nil {
		return "", 0, false
	}
	if suffisso == "" {
		return timbro, 1, true
	}
	n, err := strconv.Atoi(strings.TrimPrefix(suffisso, "-"))
	if !strings.HasPrefix(suffisso, "-") || err != nil || n < 2 {
		return "", 0, false
	}
	return timbro, n, true
}

// conservaStorico fa un collegamento fisso del giornale con il primo nome di storico libero e rende durevole la
// cartella. Il collegamento non sovrascrive mai (EEXIST) e non copia: lo storico è il giornale di prima.
func conservaStorico(dati, timbro string) (string, error) {
	sorgente := filepath.Join(dati, NomeGiornale)
	for i := 1; i <= massimoStorici; i++ {
		nome := prefissoStorico + timbro + ".json"
		if i > 1 {
			nome = fmt.Sprintf("%s%s-%d.json", prefissoStorico, timbro, i)
		}
		err := os.Link(sorgente, filepath.Join(dati, nome))
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("giornale: conservare il giornale di prima: %w", err)
		}
		if err := sincronizzaCartella(dati); err != nil {
			return "", fmt.Errorf("giornale: conservare il giornale di prima: %w", err)
		}
		return nome, nil
	}
	return "", fmt.Errorf("giornale: troppi storici con la data %s", timbro)
}

// scriviAtomico scrive reg in giornale.json: temporaneo nella stessa cartella (0600), fsync, rinomina, fsync della
// cartella. Con un errore prima della rinomina il temporaneo si toglie e il giornale resta quello di prima.
func scriviAtomico(dati string, reg Registrazione) (err error) {
	b, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return fmt.Errorf("giornale: %w", err)
	}
	b = append(b, '\n')
	f, err := os.CreateTemp(dati, prefissoTemporaneo+"*"+suffissoTemporaneo)
	if err != nil {
		return fmt.Errorf("giornale: scrittura: %w", err)
	}
	tmp := f.Name()
	rinominato := false
	defer func() {
		if err != nil && !rinominato {
			_ = f.Close()      // già in errore
			_ = os.Remove(tmp) // il temporaneo è solo nostro; se resta, Leggi lo ignora
		}
	}()
	if err = scriviDati(f, b); err != nil {
		return fmt.Errorf("giornale: scrittura: %w", err)
	}
	if err = f.Sync(); err != nil {
		return fmt.Errorf("giornale: scrittura (fsync): %w", err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("giornale: scrittura: %w", err)
	}
	if err = rinomina(tmp, filepath.Join(dati, NomeGiornale)); err != nil {
		return fmt.Errorf("giornale: rinomina: %w", err)
	}
	rinominato = true
	if err = sincronizzaCartella(dati); err != nil {
		return fmt.Errorf("giornale: fsync della cartella: %w", err)
	}
	return nil
}

// sincronizzaCartella fa l'fsync della cartella, così la rinomina o il collegamento sopravvivono a un blackout.
func sincronizzaCartella(dati string) error {
	d, err := os.Open(dati)
	if err != nil {
		return err
	}
	err = d.Sync()
	if e := d.Close(); err == nil {
		err = e
	}
	return err
}

// Variabili per i test: rinomina mancata e disco pieno.
var (
	rinomina   = os.Rename
	scriviDati = func(f *os.File, b []byte) error { _, err := f.Write(b); return err }
)

// lunghezzaId è la lunghezza dell'id di un'operazione (come aggiorna.LunghezzaId: il giornale non dipende da aggiorna).
const lunghezzaId = 32

// idValido: esattamente lunghezzaId cifre esadecimali minuscole.
func idValido(id string) bool {
	if len(id) != lunghezzaId {
		return false
	}
	for _, c := range []byte(id) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// tipoDi dice in parole che cosa è un nome che non è un file normale.
func tipoDi(m os.FileMode) string {
	switch {
	case m.IsDir():
		return "una cartella"
	case m&os.ModeSymlink != 0:
		return "un collegamento simbolico"
	default:
		return "un file speciale"
	}
}

// erroreNonFileNormale è ErrNonFileNormale con un testo tutto suo (quello del collegamento).
type erroreNonFileNormale struct{ testo string }

func (e *erroreNonFileNormale) Error() string        { return e.testo }
func (e *erroreNonFileNormale) Is(target error) bool { return target == ErrNonFileNormale }
