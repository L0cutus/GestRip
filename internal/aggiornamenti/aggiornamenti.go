// Package aggiornamenti controlla da internet se c'è una versione nuova di GestRip, la scarica e la verifica, senza
// installarla (slice 213, D-202, D-223). L'installazione resta a `gestrip aggiorna` e all'aiutante della 211b (il
// pulsante «Aggiorna stanotte» è la 213b).
//
// Il giro di un controllo (Controlla), una volta al giorno dal lavoro in sottofondo di serve (Lavoro):
//
//  1. con l'indirizzo del server vuoto non fa niente (nessuna connessione); l'indirizzo deve essere https;
//  2. legge <indirizzo>/<canale>/indice.json e la sua firma .minisig, con tetti piccoli, senza seguire rinvii;
//  3. verifica la firma con le chiavi dei pacchetti (pacchetto.VerificaFirmaConChiaviDelProgramma), poi il JSON stretto
//     e il commento fidato «gestrip-indice <canale> <versione>»; il canale dell'indice deve essere quello del percorso;
//  4. una versione non più nuova del programma, del massimo mai installato o di quella già pronta si ignora;
//  5. scarica il tar del pacchetto con lo scaricatore dei modelli (ripresa con Range, SHA-256 dell'indice, spazio
//     controllato prima: il tar due volte, per scaricarlo ed estrarlo, più il margine della 212), senza rinvii;
//  6. lo estrae in una cartella temporanea (estraiTar: solo cartelle e file normali, percorsi puliti, tetti), fa la
//     verifica completa di `gestrip aggiorna` (pacchetto.Verifica e aggiorna.Ammissibile con il canale della macchina)
//     e la rinomina in <cartella>/<versione>, che è un pacchetto pronto per `gestrip aggiorna <cartella>/<versione>`;
//  7. tiene solo quella: le altre versioni, i tar e le temporanee si tolgono; un download non valido si toglie, uno
//     interrotto resta (.parziale) e il controllo dopo lo riprende.
//
// Se l'indice indica una versione più vecchia di quella pronta, la pronta è ritirata (slice 243, D-243): la sua cartella
// prende subito il nome .ritirata-<versione>, che Riprendi e gestrip notte non guardano, e si svuota; il nome resta come
// segno finché la riga dell'audit non è scritta, anche dopo un arresto (finisciRitiri). Limiti: voce 61 di
// docs/domande-aperte.md.
//
// Quando una versione è pronta il banner del titolare la mostra (Pronto) e l'audit ha una riga, una volta per versione.
package aggiornamenti

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	jsonv2 "encoding/json/v2"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/disco"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/versione"
)

// I file dell'indice nella cartella del canale sul server.
const (
	NomeIndice      = "indice.json"
	NomeFirmaIndice = NomeIndice + ".minisig"
)

// FormatoIndice è il solo formato dell'indice che questo programma conosce.
const FormatoIndice = 1

// Tetti. L'indice è un oggetto di sei campi (meno di 300 byte), la firma Ed25519 prehashed meno di 400; il pacchetto
// scaricato al più MassimoPacchetto (oggi il programma e i suoi file pesano qualche decina di MiB; i modelli non
// stanno nel pacchetto).
const (
	LimiteIndice      = 4 << 10
	LimiteFirmaIndice = 4 << 10
	MassimoPacchetto  = 2 << 30 // 2 GiB
)

// CartellaDiDefault è la cartella dei download sull'apparecchio, dell'utente del servizio (0700), fuori dal database e
// dal backup. NomeScaricamento è la sua sottocartella dei tar in arrivo (quella dello scaricatore dei modelli).
const (
	CartellaDiDefault = scambio.CartellaDati + "/aggiornamenti"
	NomeScaricamento  = "scaricamento"
)

// MargineSpazio è lo spazio che deve restare libero oltre al tar (scaricato ed estratto): quello della 212.
const MargineSpazio = aggiorna.MargineSpazio

// TempoIndice è il tempo massimo di ciascuna delle due richieste dell'indice.
const TempoIndice = 30 * time.Second

// prefissoEstrazione è l'inizio del nome delle cartelle temporanee dell'estrazione.
const prefissoEstrazione = ".estrazione-"

// prefissoRitirata è l'inizio del nome che prende la cartella di una versione ritirata: .ritirata-<versione>.
const prefissoRitirata = ".ritirata-"

// SottoRitirata dice se la sorgente è, o sta sotto, la cartella di una versione ritirata nella cartella dei download
// cartella (slice 244, D-244). I due percorsi devono essere già risolti dai collegamenti.
func SottoRitirata(cartella, sorgente string) bool {
	rel, err := filepath.Rel(cartella, sorgente)
	return err == nil && strings.HasPrefix(rel, prefissoRitirata)
}

// ErrRifiutato: l'indice del server non è valido (firma, formato, canale, versione, nome, tetti). Come un pacchetto
// rifiutato (*pacchetto.Rifiuto), chiude il controllo del giorno: riprovare non cambia niente.
var ErrRifiutato = errors.New("aggiornamenti: indice rifiutato")

// ErrOccupata: la cartella dei download è sotto lucchetto (un altro controllo, o `gestrip aggiorna` che installa da
// lì): il controllo salta il giro senza toccare niente.
var ErrOccupata = errors.New("aggiornamenti: la cartella dei download è in uso (un altro controllo o un'installazione da lì)")

// Indice è indice.json: l'ultima versione del canale e il suo pacchetto.
type Indice struct {
	Formato    int    `json:"formato"`
	Canale     string `json:"canale"`
	Versione   string `json:"versione"`
	Pacchetto  string `json:"pacchetto"` // gestrip-<versione>.tar, nella cartella del canale
	Dimensione int64  `json:"dimensione"`
	SHA256     string `json:"sha256"`
}

// Pronto è una versione scaricata, verificata e ammissibile, in <cartella>/<Versione>; Canale è quello della versione
// (una stabile arrivata a una macchina beta dice «stabile»).
type Pronto struct {
	Versione, Canale string
}

// Esito dice com'è andato un controllo riuscito.
type Esito struct {
	// Spento: indirizzo del server vuoto, nessuna connessione.
	Spento bool
	// Pronta è la versione pronta dopo il controllo ("" se nessuna nuova).
	Pronta string
}

// Controllore controlla, scarica e tiene la versione pronta. Si crea con Nuovo; i campi si cambiano nei test.
type Controllore struct {
	// Indirizzo è la radice del server (aggiornamenti_indirizzo); vuoto: spento. Canale è quello della macchina,
	// Programma la versione di questo GestRip, Cartella quella dei download.
	Indirizzo, Canale, Programma, Cartella string
	// Massimo è la versione più alta mai installata (aggiorna.MassimoInstallato sullo stato dell'aiutante).
	Massimo func() (string, error)
	// FirmaIndice verifica la firma dell'indice e ne dà il commento fidato (le chiavi del programma).
	FirmaIndice func(dati, firma []byte, nome string) (string, error)
	// Verifica è la verifica completa di un pacchetto (pacchetto.VerificaConChiaviDelProgramma).
	Verifica func(cartella, corrente string) (pacchetto.Risultato, error)
	// Annuncia scrive l'annuncio di una versione pronta (AnnunciaNellAudit); nil: nessuno.
	Annuncia func(ctx context.Context, p Pronto) error
	// AnnunciaRitiro scrive l'annuncio di una versione pronta tolta perché l'indice ne indica una più vecchia
	// (RitiroNellAudit); nil: nessuno.
	AnnunciaRitiro func(ctx context.Context, p Pronto) error
	// CiSonoChiavi dice se il programma ha chiavi fidate (pacchetto.CiSonoChiaviDelProgramma): senza, nessun controllo e
	// nessuna connessione.
	CiSonoChiavi func() bool
	// Client fa le richieste; nil: un client della libreria standard con i tempi massimi. I rinvii non si seguono mai.
	Client *http.Client
	// SpazioLibero dà i byte liberi nella cartella; nil: disco.SpazioLibero.
	SpazioLibero func(dir string) (uint64, error)
	// Registro riceve le righe del lavoro; nil: niente.
	Registro *slog.Logger

	nuovoScaricatore func() *modelli.Scaricatore
	mu               sync.Mutex // un controllo alla volta
	pronto           atomic.Pointer[Pronto]
	annunciata       string                          // la versione già annunciata da questo processo
	ultimo           atomic.Pointer[UltimoControllo] // l'ultimo controllo del lavoro (Ultimo)
}

// Nuovo è il controllore di produzione: chiavi del programma, stato dell'aiutante della 211b, scaricatore dei modelli.
func Nuovo(indirizzo, canale, programma, cartella string) *Controllore {
	return &Controllore{
		Indirizzo: indirizzo, Canale: canale, Programma: programma, Cartella: cartella,
		Massimo:          func() (string, error) { return aggiorna.MassimoInstallato(scambio.Radice, scambio.FileStato) },
		FirmaIndice:      pacchetto.VerificaFirmaConChiaviDelProgramma,
		Verifica:         pacchetto.VerificaConChiaviDelProgramma,
		CiSonoChiavi:     pacchetto.CiSonoChiaviDelProgramma,
		nuovoScaricatore: modelli.Nuovo,
	}
}

// Pronto è la versione pronta, se c'è: per il banner del titolare. Non legge il disco.
func (c *Controllore) Pronto() (Pronto, bool) {
	if p := c.pronto.Load(); p != nil {
		return *p, true
	}
	return Pronto{}, false
}

func (c *Controllore) log() *slog.Logger {
	if c.Registro == nil {
		return slog.New(slog.DiscardHandler)
	}
	return c.Registro
}

// Controlla fa un controllo intero (il commento del pacchetto). Un errore lascia com'era la versione pronta di prima.
func (c *Controllore) Controlla(ctx context.Context) (Esito, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Indirizzo == "" || (c.CiSonoChiavi != nil && !c.CiSonoChiavi()) {
		return Esito{Spento: true}, nil
	}
	radice, err := apparecchio.ControllaIndirizzoAggiornamenti(c.Indirizzo)
	if err != nil {
		return Esito{}, fmt.Errorf("aggiornamenti: indirizzo del server non valido: %w", err)
	}
	if err := c.controllaProgramma(); err != nil {
		return Esito{}, err
	}
	lucchetto, err := c.prendiCartella(true)
	if err != nil {
		return Esito{}, err
	}
	defer func() { _ = lucchetto.Close() }()
	c.finisciRitiri(ctx) // prima dell'indice: anche con il server giù

	ind, v, err := c.leggiIndice(ctx, radice+"/"+c.Canale)
	if err != nil {
		return Esito{}, err
	}
	massimo, err := c.Massimo()
	if err != nil {
		return Esito{}, fmt.Errorf("aggiornamenti: non riesco a sapere la versione più alta già installata: %w", err)
	}
	c.lasciaSeSuperata(massimo)
	if p, ok := c.Pronto(); ok {
		if vp, _ := versione.Analizza(p.Versione); v.Confronta(vp) < 0 {
			// L'indice indica una versione più vecchia di quella pronta: la pronta è stata ritirata, non si installa.
			// Prima di tutto lo dice il disco: un arresto da qui in poi non la rende di nuovo pronta.
			errSegno := c.segnaRitirata(p.Versione)
			c.pronto.Store(nil)
			c.log().Warn("aggiornamenti: la versione pronta non è più nell'indice (ritirata) e si toglie",
				"versione", p.Versione, "indice", ind.Versione)
			if errSegno == nil {
				c.finisciRitiri(ctx)
			} else {
				// Senza il segno l'annuncio si tenta una volta sola e la cartella la toglie pulisci.
				c.log().Warn("aggiornamenti: la cartella della versione pronta non ha preso il nome di ritirata",
					"versione", p.Versione, "tipo", fmt.Sprintf("%T", errSegno))
				_ = c.annunciaRitiro(ctx, p) // l'avviso è già nel log
			}
			if c.annunciata == p.Versione {
				c.annunciata = ""
			}
		}
	}
	if !c.piùNuova(v, massimo) {
		c.pulisci(c.versionePronta(), "")
		return Esito{Pronta: c.versionePronta()}, nil
	}
	if p, ok := c.Pronto(); ok {
		if vp, _ := versione.Analizza(p.Versione); v.Confronta(vp) <= 0 {
			c.pulisci(p.Versione, "")
			c.annuncia(ctx, p) // solo se finora non è riuscito
			return Esito{Pronta: p.Versione}, nil
		}
	}
	c.pulisci(c.versionePronta(), ind.Pacchetto)
	if err := c.scarica(ctx, radice+"/"+c.Canale, ind, massimo); err != nil {
		return Esito{}, err
	}
	p := Pronto{Versione: ind.Versione, Canale: v.Canale()}
	c.pronto.Store(&p)
	c.pulisci(p.Versione, "")
	c.annuncia(ctx, p)
	return Esito{Pronta: p.Versione}, nil
}

// controllaProgramma: un programma di sviluppo o con la versione non valida non si aggiorna, e non chiede niente.
func (c *Controllore) controllaProgramma() error {
	if c.Programma == versione.Sviluppo {
		return errors.New("aggiornamenti: programma di sviluppo, niente aggiornamenti")
	}
	if v, err := versione.Analizza(c.Programma); err != nil || v.String() != c.Programma {
		return fmt.Errorf("aggiornamenti: la versione del programma %q non è valida", c.Programma)
	}
	if c.Canale != versione.CanaleStabile && c.Canale != versione.CanaleBeta {
		return fmt.Errorf("aggiornamenti: il canale della macchina %q non è valido", c.Canale)
	}
	return nil
}

func (c *Controllore) versionePronta() string {
	p, _ := c.Pronto()
	return p.Versione
}

// piùNuova dice se v è più nuova del programma e del massimo mai installato.
func (c *Controllore) piùNuova(v versione.V, massimo string) bool {
	vp, err := versione.Analizza(c.Programma)
	if err != nil || v.Confronta(vp) <= 0 {
		return false
	}
	if massimo == "" {
		return true
	}
	vm, err := versione.Analizza(massimo)
	return err == nil && v.Confronta(vm) > 0
}

// lasciaSeSuperata toglie la versione pronta se non è più nuova del programma o del massimo (installata intanto).
func (c *Controllore) lasciaSeSuperata(massimo string) {
	p, ok := c.Pronto()
	if !ok {
		return
	}
	if vp, err := versione.Analizza(p.Versione); err != nil || !c.piùNuova(vp, massimo) {
		c.pronto.Store(nil)
	}
}

// annuncia scrive l'annuncio una volta per versione e processo (l'annuncio vero guarda anche l'audit).
func (c *Controllore) annuncia(ctx context.Context, p Pronto) {
	if c.Annuncia == nil || c.annunciata == p.Versione {
		return
	}
	if err := c.Annuncia(context.WithoutCancel(ctx), p); err != nil {
		c.log().Warn("aggiornamenti: annuncio della versione pronta non scritto, si riprova al prossimo controllo",
			"versione", p.Versione, "tipo", fmt.Sprintf("%T", err))
		return
	}
	c.annunciata = p.Versione
}

// segnaRitirata dà alla cartella della versione ver il nome .ritirata-<ver> (un segno vecchio si toglie prima) e
// sincronizza la cartella dei download; se solo questo non riesce è un avviso.
func (c *Controllore) segnaRitirata(ver string) error {
	segno := filepath.Join(c.Cartella, prefissoRitirata+ver)
	if err := os.RemoveAll(segno); err != nil {
		return err
	}
	if err := disco.RinominaSenzaSovrascrivere(filepath.Join(c.Cartella, ver), segno); err != nil {
		return err
	}
	d, err := os.Open(c.Cartella)
	if err == nil {
		err = d.Sync()
		_ = d.Close()
	}
	if err != nil {
		c.log().Warn("aggiornamenti: cartella dei download non sincronizzata dopo il ritiro", "versione", ver,
			"tipo", fmt.Sprintf("%T", err))
	}
	return nil
}

// annunciaRitiro scrive l'annuncio del ritiro di p; un errore è anche un avviso nel log.
func (c *Controllore) annunciaRitiro(ctx context.Context, p Pronto) error {
	if c.AnnunciaRitiro == nil {
		return nil
	}
	err := c.AnnunciaRitiro(context.WithoutCancel(ctx), p)
	if err != nil {
		c.log().Warn("aggiornamenti: annuncio del ritiro non scritto", "versione", p.Versione, "tipo", fmt.Sprintf("%T", err))
	}
	return err
}

// finisciRitiri porta avanti i ritiri segnati nella cartella dei download (.ritirata-<versione>): svuota la cartella (il
// nome basta come segno), scrive l'annuncio e solo allora toglie il segno; quello che non riesce si ritenta al prossimo
// controllo o al prossimo avvio. L'annuncio può ripetersi: quello vero scrive una riga sola per versione. Un nome che non
// è di una versione, o una voce che non è una cartella vera, si toglie senza annuncio. I collegamenti non si seguono mai.
func (c *Controllore) finisciRitiri(ctx context.Context) {
	avviso := func(nome string, err error) {
		c.log().Warn("aggiornamenti: resto di una versione ritirata non tolto, si riprova", "nome", nome, "tipo", fmt.Sprintf("%T", err))
	}
	voci, err := os.ReadDir(c.Cartella)
	if err != nil {
		avviso(filepath.Base(c.Cartella), err)
		return
	}
	for _, e := range voci {
		ver, ok := strings.CutPrefix(e.Name(), prefissoRitirata)
		if !ok {
			continue
		}
		segno := filepath.Join(c.Cartella, e.Name())
		if v, err := versione.Analizza(ver); err == nil && v.String() == ver && e.IsDir() {
			dentro, err := os.ReadDir(segno)
			for _, x := range dentro {
				if errVoce := os.RemoveAll(filepath.Join(segno, x.Name())); errVoce != nil {
					err = errVoce
				}
			}
			if err != nil {
				avviso(e.Name(), err)
			}
			if c.annunciaRitiro(ctx, Pronto{Versione: ver, Canale: v.Canale()}) != nil {
				continue
			}
		}
		if err := os.RemoveAll(segno); err != nil {
			avviso(e.Name(), err)
		}
	}
}

// prendiCartella crea (se crea) e controlla la cartella dei download, poi ne prende il lucchetto senza aspettare.
func (c *Controllore) prendiCartella(crea bool) (*os.File, error) {
	if crea {
		if err := os.MkdirAll(c.Cartella, 0o700); err != nil {
			return nil, fmt.Errorf("aggiornamenti: %w", err)
		}
	}
	if err := controllaCartella(c.Cartella); err != nil {
		return nil, err
	}
	return BloccaCartella(c.Cartella)
}

// BloccaCartella prende senza aspettare il lucchetto (flock) della cartella dei download: lo tengono il controllo per
// tutto il giro e `gestrip aggiorna` quando installa da una versione scaricata lì, per tutto l'aggiornamento (e così
// farà la 213b). Occupato: ErrOccupata. Si rilascia chiudendo il file.
func BloccaCartella(cartella string) (*os.File, error) {
	f, err := disco.BloccaCartella(cartella)
	if errors.Is(err, disco.ErrOccupata) {
		return nil, ErrOccupata
	}
	if err != nil {
		return nil, fmt.Errorf("aggiornamenti: lucchetto della cartella dei download: %w", err)
	}
	return f, nil
}

// uidDelProcesso è l'utente che scarica; variabile per i test.
var uidDelProcesso = os.Geteuid

// controllaCartella vuole una cartella vera (non un collegamento), dell'utente del processo, che gruppo e altri non
// possono scrivere.
func controllaCartella(cartella string) error {
	fi, err := os.Lstat(cartella)
	if err != nil {
		return fmt.Errorf("aggiornamenti: %w", err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("aggiornamenti: %s non è una cartella (o è un collegamento)", cartella)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("aggiornamenti: %s è scrivibile da altri utenti (permessi %04o)", cartella, fi.Mode().Perm())
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != uidDelProcesso() {
		return fmt.Errorf("aggiornamenti: %s è dell'utente %d, il programma gira come %d", cartella, st.Uid, uidDelProcesso())
	}
	return nil
}

// cliente è il client dell'indice: quello dato (copiato) o uno nuovo con i tempi massimi; mai rinvii.
func (c *Controllore) cliente() *http.Client {
	var cl http.Client
	if c.Client != nil {
		cl = *c.Client
	} else {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.DisableCompression = true
		tr.TLSHandshakeTimeout = TempoIndice
		tr.ResponseHeaderTimeout = TempoIndice
		cl.Transport = tr
	}
	cl.CheckRedirect = func(*http.Request, []*http.Request) error {
		return fmt.Errorf("%w: il server rinvia a un altro indirizzo e qui i rinvii non si seguono", modelli.ErrRinvio)
	}
	cl.Timeout = TempoIndice
	return &cl
}

// prendi legge un file piccolo dal server, al più limite byte.
func (c *Controllore) prendi(ctx context.Context, cl *http.Client, indirizzo, nome string, limite int64) ([]byte, error) {
	ctx, annulla := context.WithTimeout(ctx, TempoIndice)
	defer annulla()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, indirizzo+"/"+nome, nil)
	if err != nil {
		return nil, fmt.Errorf("aggiornamenti: %w", err)
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, fmt.Errorf("aggiornamenti: %s: %w", nome, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("aggiornamenti: il server risponde %d per %s", resp.StatusCode, nome)
	}
	if resp.ContentLength > limite {
		return nil, fmt.Errorf("aggiornamenti: %s è più grande di %d byte", nome, limite)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limite+1))
	if err != nil {
		return nil, fmt.Errorf("aggiornamenti: %s: %w", nome, err)
	}
	if int64(len(b)) > limite {
		return nil, fmt.Errorf("aggiornamenti: %s è più grande di %d byte", nome, limite)
	}
	return b, nil
}

var formaSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// leggiIndice prende indice e firma dalla cartella del canale e li controlla tutti (passo 3 del pacchetto).
func (c *Controllore) leggiIndice(ctx context.Context, cartella string) (Indice, versione.V, error) {
	cl := c.cliente()
	defer cl.CloseIdleConnections()
	dati, err := c.prendi(ctx, cl, cartella, NomeIndice, LimiteIndice)
	if err != nil {
		return Indice{}, versione.V{}, err
	}
	firma, err := c.prendi(ctx, cl, cartella, NomeFirmaIndice, LimiteFirmaIndice)
	if err != nil {
		return Indice{}, versione.V{}, err
	}
	commento, err := c.FirmaIndice(dati, firma, NomeIndice)
	if err != nil {
		return Indice{}, versione.V{}, fmt.Errorf("%w: %w", ErrRifiutato, err)
	}
	ind, err := decodificaIndice(dati)
	if err != nil {
		return Indice{}, versione.V{}, err
	}
	sbagliato := func(formato string, a ...any) (Indice, versione.V, error) {
		return Indice{}, versione.V{}, fmt.Errorf("%w: "+formato, append([]any{ErrRifiutato}, a...)...)
	}
	if ind.Formato != FormatoIndice {
		return sbagliato("formato %d sconosciuto (questo programma conosce il %d)", ind.Formato, FormatoIndice)
	}
	if ind.Canale != c.Canale {
		return sbagliato("dichiara il canale «%s» ma sta nella cartella del canale «%s»", visibile(ind.Canale), c.Canale)
	}
	v, err := versione.Analizza(ind.Versione)
	if err != nil || v.String() != ind.Versione {
		return sbagliato("versione «%s» non valida", visibile(ind.Versione))
	}
	if commento != "gestrip-indice "+ind.Canale+" "+ind.Versione {
		return sbagliato("il commento fidato della firma non corrisponde: deve essere «gestrip-indice %s %s»", ind.Canale, ind.Versione)
	}
	if c.Canale == versione.CanaleStabile && v.Canale() == versione.CanaleBeta {
		return sbagliato("la macchina è sul canale stabile e l'indice indica la beta %s", v)
	}
	if ind.Pacchetto != "gestrip-"+ind.Versione+".tar" {
		return sbagliato("il pacchetto si deve chiamare gestrip-%s.tar, non «%s»", ind.Versione, visibile(ind.Pacchetto))
	}
	if ind.Dimensione < 1 || ind.Dimensione > MassimoPacchetto {
		return sbagliato("dimensione del pacchetto %d fuori dai limiti (da 1 byte a %d)", ind.Dimensione, int64(MassimoPacchetto))
	}
	if !formaSHA256.MatchString(ind.SHA256) {
		return sbagliato("sha256 non valida (64 cifre esadecimali minuscole)")
	}
	return ind, v, nil
}

// indiceGrezzo è Indice con i campi a puntatore: un campo che manca (o null) si rifiuta.
type indiceGrezzo struct {
	Formato    *int    `json:"formato"`
	Canale     *string `json:"canale"`
	Versione   *string `json:"versione"`
	Pacchetto  *string `json:"pacchetto"`
	Dimensione *int64  `json:"dimensione"`
	SHA256     *string `json:"sha256"`
}

// decodificaIndice legge l'indice in JSON stretto (un solo oggetto, nessun campo sconosciuto o ripetuto, tutti i
// campi), come il manifest.
func decodificaIndice(b []byte) (Indice, error) {
	var g indiceGrezzo
	if !bytes.HasPrefix(bytes.TrimLeft(b, " \t\r\n"), []byte("{")) ||
		jsonv2.Unmarshal(b, &g, jsonv2.RejectUnknownMembers(true)) != nil {
		return Indice{}, fmt.Errorf("%w: non è nel formato atteso (un solo oggetto JSON, nessun campo sconosciuto o ripetuto)", ErrRifiutato)
	}
	if g.Formato == nil || g.Canale == nil || g.Versione == nil || g.Pacchetto == nil || g.Dimensione == nil || g.SHA256 == nil {
		return Indice{}, fmt.Errorf("%w: manca un campo (formato, canale, versione, pacchetto, dimensione, sha256)", ErrRifiutato)
	}
	return Indice{Formato: *g.Formato, Canale: *g.Canale, Versione: *g.Versione, Pacchetto: *g.Pacchetto,
		Dimensione: *g.Dimensione, SHA256: *g.SHA256}, nil
}

// spazio dà i byte liberi nella cartella.
func (c *Controllore) spazio(dir string) (uint64, error) {
	if c.SpazioLibero != nil {
		return c.SpazioLibero(dir)
	}
	return disco.SpazioLibero(dir)
}

// scarica porta il pacchetto dell'indice in <cartella>/<versione>, verificato (passi 5–6 del pacchetto). Con un errore
// non resta niente, tranne il .parziale di un download interrotto.
func (c *Controllore) scarica(ctx context.Context, cartellaServer string, ind Indice, massimo string) error {
	sc := c.nuovoScaricatore()
	sc.Client, sc.SenzaRinvii = c.Client, true
	sc.SpazioLibero = c.spazio
	// Lo scaricatore vuole libera la parte che manca più il margine: il margine comprende anche il tar estratto.
	sc.Margine = uint64(ind.Dimensione) + MargineSpazio
	voce := modelli.Voce{Nome: "gestrip", File: ind.Pacchetto, URL: cartellaServer + "/" + ind.Pacchetto,
		Dimensione: ind.Dimensione, SHA256: ind.SHA256, Licenza: "GestRip"}
	scar := filepath.Join(c.Cartella, NomeScaricamento)
	tarb := filepath.Join(scar, ind.Pacchetto)
	if _, err := sc.Scarica(ctx, scar, voce); err != nil {
		var interrotto *modelli.Interrotto
		if !errors.As(err, &interrotto) {
			// Un download non valido non si riprende: via il .parziale (e un finale diverso).
			_ = os.Remove(tarb + modelli.EstensioneParziale) // se resta, la pulizia del giro dopo lo toglie
			if errors.Is(err, modelli.ErrFinaleDiverso) {
				_ = os.Remove(tarb)
			}
		}
		return fmt.Errorf("aggiornamenti: pacchetto %s non scaricato: %w", ind.Versione, err)
	}
	defer func() { _ = os.Remove(tarb) }() // estratto o rifiutato, il tar non serve più
	libero, err := c.spazio(c.Cartella)
	if err != nil {
		return fmt.Errorf("aggiornamenti: lo spazio libero non si legge: %w", err)
	}
	if serve := uint64(ind.Dimensione) + MargineSpazio; libero < serve {
		return fmt.Errorf("%w: per estrarre il pacchetto servono %d byte, ce ne sono %d", modelli.ErrSpazio, serve, libero)
	}
	var casuale [8]byte
	if _, err := rand.Read(casuale[:]); err != nil {
		return err
	}
	tmp := filepath.Join(c.Cartella, prefissoEstrazione+ind.Versione+"-"+hex.EncodeToString(casuale[:]))
	tenuta := false
	defer func() {
		if !tenuta {
			_ = os.RemoveAll(tmp) // se resta, la pulizia del giro dopo la toglie
		}
	}()
	if err := estraiTar(tarb, tmp, ind.Dimensione); err != nil {
		return fmt.Errorf("aggiornamenti: pacchetto %s rifiutato: %w", ind.Versione, err)
	}
	r, err := c.Verifica(tmp, c.Programma)
	if err != nil {
		return fmt.Errorf("aggiornamenti: pacchetto %s rifiutato: %w", ind.Versione, err)
	}
	if r.Versione.String() != ind.Versione {
		return fmt.Errorf("aggiornamenti: pacchetto rifiutato: l'indice dice %s, il manifest firmato %s", ind.Versione, r.Versione)
	}
	if err := aggiorna.Ammissibile(c.Programma, massimo, c.Canale, r.Manifest); err != nil {
		return fmt.Errorf("aggiornamenti: pacchetto %s rifiutato: %w", ind.Versione, err)
	}
	finale := filepath.Join(c.Cartella, ind.Versione)
	if err := os.RemoveAll(finale); err != nil { // una cartella rimasta che non era pronta
		return fmt.Errorf("aggiornamenti: %w", err)
	}
	if err := disco.RinominaSenzaSovrascrivere(tmp, finale); err != nil {
		return fmt.Errorf("aggiornamenti: %w", err)
	}
	tenuta = true
	if d, err := os.Open(c.Cartella); err == nil {
		_ = d.Sync() // un blackout qui: all'avvio Riprendi riverifica la cartella
		_ = d.Close()
	}
	return nil
}

// pulisci toglie dalla cartella dei download tutto tranne la sottocartella dello scaricamento e la versione tieni
// ("" nessuna), e dallo scaricamento tutto tranne il tar (e il .parziale) del pacchetto tieniTar ("" nessuno). I segni
// delle versioni ritirate li gestisce solo finisciRitiri. Un errore è solo una riga: si riprova al giro dopo.
func (c *Controllore) pulisci(tieni, tieniTar string) {
	togli := func(p string) {
		if err := os.RemoveAll(p); err != nil {
			c.log().Warn("aggiornamenti: pulizia non riuscita", "nome", filepath.Base(p), "tipo", fmt.Sprintf("%T", err))
		}
	}
	voci, err := os.ReadDir(c.Cartella)
	if err != nil {
		return
	}
	for _, e := range voci {
		if e.Name() == NomeScaricamento || (tieni != "" && e.Name() == tieni) || strings.HasPrefix(e.Name(), prefissoRitirata) {
			continue
		}
		togli(filepath.Join(c.Cartella, e.Name()))
	}
	scar := filepath.Join(c.Cartella, NomeScaricamento)
	voci, err = os.ReadDir(scar)
	if err != nil {
		return
	}
	for _, e := range voci {
		if tieniTar != "" && (e.Name() == tieniTar || e.Name() == tieniTar+modelli.EstensioneParziale) {
			continue
		}
		togli(filepath.Join(scar, e.Name()))
	}
}

// Riprendi rilegge all'avvio la versione già scaricata: la più alta delle cartelle che si chiamano come una versione,
// se è ancora più nuova del programma e del massimo, si riverifica per intero (firma, file, Ammissibile con il canale
// di adesso) e torna pronta; tutto il resto, tranne lo scaricamento, si toglie. Prima finisce i ritiri rimasti a metà.
// Nessuna connessione. Senza la cartella non fa niente.
func (c *Controllore) Riprendi(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := os.Lstat(c.Cartella); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := c.controllaProgramma(); err != nil {
		return err
	}
	lucchetto, err := c.prendiCartella(false)
	if err != nil {
		return err
	}
	defer func() { _ = lucchetto.Close() }()
	c.finisciRitiri(ctx)
	massimo, err := c.Massimo()
	if err != nil {
		return fmt.Errorf("aggiornamenti: non riesco a sapere la versione più alta già installata: %w", err)
	}
	voci, err := os.ReadDir(c.Cartella)
	if err != nil {
		return fmt.Errorf("aggiornamenti: %w", err)
	}
	var migliore string
	var vm versione.V
	for _, e := range voci {
		v, err := versione.Analizza(e.Name())
		if err != nil || v.String() != e.Name() || !e.IsDir() {
			continue
		}
		if migliore == "" || v.Confronta(vm) > 0 {
			migliore, vm = e.Name(), v
		}
	}
	tieni := ""
	if migliore != "" && c.piùNuova(vm, massimo) {
		r, err := c.Verifica(filepath.Join(c.Cartella, migliore), c.Programma)
		if err == nil && r.Versione.String() != migliore {
			err = fmt.Errorf("aggiornamenti: pacchetto rifiutato: il nome della cartella dice %s, il manifest firmato %s", migliore, r.Versione)
		}
		if err == nil {
			err = aggiorna.Ammissibile(c.Programma, massimo, c.Canale, r.Manifest)
		}
		if err == nil {
			tieni = migliore
		} else {
			c.log().Warn("aggiornamenti: la versione scaricata non è più valida e si toglie", "versione", migliore,
				"motivo", err.Error())
		}
	}
	c.pulisci(tieni, "")
	if tieni == "" {
		c.pronto.Store(nil)
		return nil
	}
	p := Pronto{Versione: tieni, Canale: vm.Canale()}
	c.pronto.Store(&p)
	c.annuncia(ctx, p)
	return nil
}
