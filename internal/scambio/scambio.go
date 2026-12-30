// Package scambio è l'aiutante root dell'aggiornamento, `gestrip scambio` (slice 211b, D-214).
//
// Lo lancia gestrip-scambio.service (oneshot, root) quando gestrip-scambio.path vede il file di richiesta scritto
// dall'utente del servizio (211c). Gira il binario VECCHIO, /opt/gestrip/current/bin/gestrip: la versione nuova non si
// autorizza da sola (D-204). Rifà da root la verifica completa del pacchetto, lo installa con internal/aggiorna,
// controlla che il binario nuovo dica la sua versione (girando come utente del servizio, mai come root), ferma il
// servizio, fa fare la copia del database al binario vecchio (come utente del servizio), scambia current, lo riavvia e
// aspetta /healthz; se la nuova non risponde, la ferma, rimette il database di prima e current sulla vecchia e
// controlla che la vecchia risponda (ritorno automatico, slice 212). Registra l'esito con l'id della richiesta nel
// file di stato. Non scrive il giornale (lo scrive solo l'utente del servizio). Regole in docs/SVILUPPO.md, «Aiutante
// dello scambio (slice 211b, D-214)» e «Ritorno automatico (slice 212, D-222)».
//
// Percorsi fissi nel codice: un binario root non prende percorsi da opzioni, argomenti o variabili d'ambiente. Solo i
// test li cambiano, nella struttura ambiente (non esportata).
package scambio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Percorsi e nomi fissi (le unità in deploy/ usano gli stessi: lo controlla un test).
const (
	// Radice è la cartella dell'aggiornamento: releases/<versione> e current.
	Radice = "/opt/gestrip"
	// Programma è il binario che lancia l'unità: quello della versione corrente.
	Programma = Radice + "/" + aggiorna.NomeCorrente + "/bin/gestrip"
	// CartellaStato è la cartella di root dell'aiutante: stato e lucchetto.
	CartellaStato = "/var/lib/gestrip-scambio"
	// FileStato è il file di stato dell'aggiornamento (internal/aggiorna).
	FileStato = CartellaStato + "/stato.json"
	// NomeLucchetto è il file del lucchetto (flock) in CartellaStato.
	NomeLucchetto = "lucchetto"
	// NomeRipresa e FileRipresa: il segno dell'ultimo tentativo di ripresa (slice 269, D-266). È un file a parte perché un
	// campo in più nello stato lo renderebbe illeggibile a una versione vecchia.
	NomeRipresa = "ripresa.json"
	FileRipresa = CartellaStato + "/" + NomeRipresa
	// NomeRegistro e FileRegistro: il registro dell'ultima richiesta di scambio, cominciata o rifiutata (slice 274).
	NomeRegistro = "ultima-richiesta.json"
	// NomeProva: il segno della versione nuova in prova (slice 280, D-280), che dice se dopo un'interruzione si può tornare indietro.
	NomeProva    = "prova.json"
	FileRegistro = CartellaStato + "/" + NomeRegistro
	// CartellaDati è la cartella dei dati di serve, dell'utente del servizio: il database, il giornale, la richiesta
	// e le copie per il ritorno (slice 212). È la cartella di dbDiDefault in cmd/gestrip (lo controlla un test).
	CartellaDati = "/var/lib/gestrip"
	// NomeDatabase è il file del database in CartellaDati.
	NomeDatabase = "gestrip.db"
	// CartellaCopie è la cartella, dentro CartellaDati, delle copie del database di prima: CartellaCopie/<id>/gestrip.db.
	CartellaCopie = "scambio-prima"
	// CartellaMessiDaParte è la cartella, dentro CartellaDati, dei dati messi da parte da gestrip torna-indietro
	// (slice 214, D-224): CartellaMessiDaParte/<AAAAMMGG-hhmmss>-<id>/ con gestrip.db (e vicini) e media/.
	CartellaMessiDaParte = "messi-da-parte"
	// CartellaPrimaProvata è la cartella, dentro CartellaMessiDaParte/<…>/, del database provato dalla versione di
	// prima quando non risponde e l'aiutante rimette l'attuale (rientro, slice 214b, D-225): gestrip.db e i vicini che
	// c'erano. Non torna mai in CartellaCopie: è stato aperto (e magari migrato) e non è più la copia intatta.
	CartellaPrimaProvata = "prima-provata"
	// CartellaMedia è l'archivio media dentro CartellaDati (media.Cartella in internal/media: lo controlla un test).
	CartellaMedia = "media"
	// ComandoCopia è il sottocomando del binario VECCHIO che fa la copia del database di prima, come utente del
	// servizio (cmd/gestrip, `gestrip copia-per-il-ritorno ID`).
	ComandoCopia = "copia-per-il-ritorno"
	// CartellaRichiesta è la cartella della richiesta, di proprietà dell'utente del servizio: il suo proprietario È
	// l'utente del servizio per l'aiutante.
	CartellaRichiesta = CartellaDati + "/scambio"
	// NomeAperta, dentro CartellaDati: l'id dell'aggiornamento la cui versione nuova si è aperta mentre era in prova (slice 280). Lo
	// scrive serve, quindi per l'aiutante può solo vietare il ritorno.
	NomeAperta = "prova-aperta.json"
	// NomeRichiesta è il file di richiesta in CartellaRichiesta.
	NomeRichiesta = "richiesta.json"
	// FileRichiesta è il percorso intero della richiesta (quello che guarda gestrip-scambio.path).
	FileRichiesta = CartellaRichiesta + "/" + NomeRichiesta
	// Systemctl è il programma che ferma e avvia il servizio.
	Systemctl = "/usr/bin/systemctl"
	// NomeServizio è il servizio di gestrip serve (PIANO, decisione del 30/10/2026).
	NomeServizio = "gestrip.service"
	// NomeAiutante è l'unità di questo programma, l'aiutante.
	NomeAiutante = "gestrip-scambio.service"
	// IndirizzoSalute è la faccia interna di serve com'è di default (-interna in cmd/gestrip, lo controlla un test).
	// Fissa: l'indirizzo vero sta nella riga ExecStart dell'unità, che l'aiutante non legge.
	IndirizzoSalute = "127.0.0.1:27101"
)

// Tempi.
const (
	// TempoVersione è il tempo massimo di `gestrip versione` del binario nuovo; poi si uccide il suo gruppo.
	TempoVersione = 10 * time.Second
	// TempoSystemctl è il tempo massimo di un comando systemctl (stop, start --no-block, show).
	TempoSystemctl = 3 * time.Minute
	// TempoSpegnimento è il tempo massimo per sapere da systemd se il PC si sta spegnendo: poco, perché allora non ce n'è.
	TempoSpegnimento = 5 * time.Second
	// TempoAvvio è l'unico tempo massimo dell'attesa della versione nuova dopo `start --no-block`: servizio attivo,
	// /healthz «ok» e processo principale che è il binario nuovo. Comprende la migrazione del database all'avvio.
	// Vincolo per la T5.4: il TimeoutStartSec di gestrip.service deve stare sotto questo tempo, così systemd ha già
	// rinunciato all'avvio quando l'aiutante lo ferma.
	TempoAvvio = 15 * time.Minute
	// RiavviiMassimi: nella sola attesa della versione nuova dopo un aggiornamento, dopo tanti riavvii automatici contati
	// da systemd durante l'attesa si torna indietro senza aspettare TempoAvvio (slice 258, D-254). Con RestartSec=30s sono
	// quattro avvii falliti in un minuto e mezzo; una porta o un database occupati per un momento ne danno uno o due.
	RiavviiMassimi = 3
	// IntervalloAvvio è la pausa fra due controlli durante l'attesa.
	IntervalloAvvio = 2 * time.Second
	// TempoProvaSalute è il tempo massimo di una singola richiesta a /healthz.
	TempoProvaSalute = 5 * time.Second
	// MassimoUscitaVersione è il tetto dei byte letti dall'uscita di `gestrip versione`.
	MassimoUscitaVersione = 256
	// TempoCopiaDatabase è il tempo massimo della copia del database di prima (VACUUM INTO, rinnovo della chiave,
	// verifica); poi si uccide il gruppo del figlio.
	TempoCopiaDatabase = 15 * time.Minute
	// MargineSpazio è lo spazio libero che deve restare nella cartella dei dati oltre alla copia del database.
	MargineSpazio = 64 << 20
	// TempoMassimoAiutante è il TimeoutStartSec di gestrip-scambio.service (deploy/, lo controlla un test): la copia
	// del pacchetto e tutto il giro della 211b (era 1 ora) più la copia del database (TempoCopiaDatabase), il ritorno
	// (fermata della nuova, avvio della vecchia e una fermata se non risponde: 3 TempoSystemctl) e l'attesa della
	// vecchia (TempoAvvio), arrotondato a 1 ora e 45 minuti. Quello d'attesa di gestrip aggiorna deve stare sopra.
	TempoMassimoAiutante = 105 * time.Minute
)

// Utente è l'utente del servizio: il proprietario della cartella della richiesta.
type Utente struct {
	Uid, Gid uint32
}

// StatoServizio è quello che systemd dice di gestrip.service in una sola risposta: ActiveState, SubState, MainPID (0 se non c'è)
// e NRestarts, i riavvii automatici contati, che valgono solo con RiavviiNoti. Il numero da solo non dice niente: con
// systemd 255 uno stop mentre si aspetta il riavvio non lo azzera, e la versione avviata dopo riparte dal conto di quella di
// prima (con il 259 riparte da zero).
type StatoServizio struct {
	Attivo      string
	Sotto       string // SubState; vuoto se non noto
	PID         int
	Riavvii     int
	RiavviiNoti bool
}

// Servizio ferma, avvia (senza aspettare) e interroga gestrip.service (quello vero è systemctl).
type Servizio interface {
	Ferma(ctx context.Context) error
	Avvia(ctx context.Context) error
	Stato(ctx context.Context) (StatoServizio, error)
}

// Salute prova una volta se il servizio risponde (quella vera è GET /healthz con 200 e corpo esatto «ok»).
type Salute interface {
	Prova(ctx context.Context) error
}

// erroreSalute: /healthz ha risposto, ma non «ok».
type erroreSalute struct {
	codice int
	corpo  string
}

func (e *erroreSalute) Error() string {
	return fmt.Sprintf("/healthz: risposta %d %q", e.codice, e.corpo)
}

// CopiaDelDatabase fa la copia del database di prima con il binario VECCHIO, come utente del servizio: quella vera
// lancia `binario copia-per-il-ritorno id` (ComandoCopia).
type CopiaDelDatabase interface {
	Copia(ctx context.Context, binario, id string, u Utente) error
}

// ControlloVersione lancia `binario versione` come utente e controlla che la prima riga sia esattamente attesa (le
// righe dopo sono solo «sa: …», UscitaVersione); con capacita non vuota vuole anche la riga «sa: capacita», e senza dà
// un errore che avvolge ErrSenzaCapacita.
type ControlloVersione interface {
	Controlla(ctx context.Context, binario, attesa, capacita string, u Utente) error
}

// Le capacità che `gestrip versione` dichiara, una riga «sa: <nome>» ciascuna dopo quella della versione (slice 214,
// D-224). Il nome porta un numero: se un giorno il modo di tornare indietro cambia, cambia il numero.
const (
	// PrefissoCapacita apre le righe delle capacità.
	PrefissoCapacita = "sa: "
	// CapacitaTornaIndietro: il programma sa ripartire come versione di prima di un torna-indietro (eccezione di serve
	// per l'operazione «torna-indietro») e il suo aiutante sa farlo.
	CapacitaTornaIndietro = "torna-indietro-1"
	// CapacitaPrenotazione (slice 215b, D-231): il programma conosce prenotazione.json (anche il ritorno prenotato) e
	// sa mostrare l'esito di un ritorno prenotato. La pagina e gestrip notte la vogliono dalla versione di prima prima
	// di prenotare e di far partire un ritorno dalla pagina; senza, il ritorno lo fa il tecnico dalla console.
	CapacitaPrenotazione = "torna-indietro-2"
)

// intestazioneSQLite è l'inizio di ogni database SQLite; i byte 18 e 19 dell'intestazione dicono la versione di
// scrittura e di lettura: 2 vuol dire WAL.
const intestazioneSQLite = "SQLite format 3\x00"

// LunghezzaIntestazione sono i byte dell'inizio del database che servono a IntestazioneInWAL.
const LunghezzaIntestazione = 20

// IntestazioneInWAL dice se b, l'inizio di un file, è l'intestazione di un database SQLite in WAL (byte 18 o 19 a 2).
// Un inizio più corto di LunghezzaIntestazione o che non comincia come SQLite non è in WAL. La usano il controllo
// della copia di prima dell'aiutante (copiaNonInWAL) e quello della console e della pagina del torna-indietro
// (controllaCopiaDiPrima), così anteprima ed esecuzione dicono la stessa cosa (slice 223, D-230).
func IntestazioneInWAL(b []byte) bool {
	return len(b) >= LunghezzaIntestazione && string(b[:len(intestazioneSQLite)]) == intestazioneSQLite &&
		(b[18] == 2 || b[19] == 2)
}

// UscitaVersione è l'uscita di `gestrip versione` per la versione v: la versione e poi le capacità.
func UscitaVersione(v string) string {
	return v + "\n" + PrefissoCapacita + CapacitaTornaIndietro + "\n" + PrefissoCapacita + CapacitaPrenotazione + "\n"
}

// ErrSenzaCapacita: il binario dice la versione giusta ma non la capacità richiesta (per esempio una versione di prima
// della 214 per il torna-indietro).
var ErrSenzaCapacita = errors.New("il programma di quella versione non dichiara la capacità richiesta")

// ErrVersioneDiversa: il binario risponde a `versione` in forma giusta ma con un'altra versione (slice 215b: di notte
// il ritorno prenotato decade, perché la notte dopo non cambierebbe).
var ErrVersioneDiversa = errors.New("il programma di quella versione dice un'altra versione")

// ErrUscitaVersione: l'uscita di `versione` non è nel formato (righe sconosciute, troppo lunga). ErrTempoVersione:
// `versione` non ha risposto nel tempo massimo o il contesto è stato chiuso (slice 215b: di notte il primo fa decadere
// il ritorno prenotato, il secondo lo rimanda).
var (
	ErrUscitaVersione = errors.New("l'uscita di `versione` non è nel formato")
	ErrTempoVersione  = errors.New("`versione` non ha risposto in tempo")
)

// rifiutoVersione è un rifiuto di `versione` con il testo di sempre e la sua sentinella per errors.Is
// (ErrVersioneDiversa, ErrUscitaVersione, ErrTempoVersione).
type rifiutoVersione struct {
	testo      string
	sentinella error
}

func (e rifiutoVersione) Error() string     { return e.testo }
func (e rifiutoVersione) Is(err error) bool { return err == e.sentinella }

// versioneDiversa è il rifiuto di un'altra versione (ErrVersioneDiversa).
func versioneDiversa(stampa, attesa string) error {
	return rifiutoVersione{fmt.Sprintf("`versione` del binario stampa %q invece di %q", stampa, attesa), ErrVersioneDiversa}
}

// ErrOccupato: un altro aiutante tiene il lucchetto; non si fa niente (la richiesta resta per il prossimo giro).
var ErrOccupato = errors.New("scambio: un altro aiutante è già al lavoro (lucchetto preso)")

// ErrNonRoot: l'aiutante gira solo da root.
var ErrNonRoot = errors.New("scambio: l'aiutante gira solo da root (lo lancia gestrip-scambio.service)")

// errAssente: nessuna richiesta (la unit path può scattare a vuoto).
var errAssente = errors.New("nessuna richiesta")

// erroreNonDurevole: la richiesta è buona ed è stata tolta, ma l'fsync della sua cartella non è riuscito (slice 250,
// D-247). leggiRichiesta lo dà solo insieme a una richiesta e a un utente buoni.
type erroreNonDurevole struct{ err error }

func (e *erroreNonDurevole) Error() string { return e.err.Error() }
func (e *erroreNonDurevole) Unwrap() error { return e.err }

// ambiente è tutto quello che l'aiutante usa da fuori: nel programma i percorsi fissi e le funzioni vere, nei test
// cartelle temporanee e finti.
type ambiente struct {
	radice, fileStato, cartellaStato, cartellaRichiesta string
	// cartellaDati è la cartella del database (CartellaDati nel programma).
	cartellaDati string
	// programma è la versione di questo binario (versione.Versione).
	programma string

	èRoot    func() bool
	verifica func(cartella, corrente string) (pacchetto.Risultato, error)
	// dopoVerifica si chiama fra la verifica e la copia (nil nel programma).
	dopoVerifica func()
	// canale è il canale degli aggiornamenti della macchina, riletto da root dal file dell'apparecchio (slice 213,
	// D-223: l'ammissione si rifà senza fidarsi di chi ha scritto la richiesta).
	canale              func() (string, error)
	installa            func(radice, sorgente string, r pacchetto.Risultato, programma, canale, fileStato string) error
	sincronizzaReleases func(radice string) error
	scambia             func(radice, v string) error
	aggiornaMassimo     func(file, v string) error
	registra            func(file string, s aggiorna.Scambio) error
	togliVersione       func(radice, v string) error
	// potaVersioni toglie da releases le versioni vecchie a inizio giro (aggiorna.PotaVersioni, slice 216a).
	potaVersioni func(radice, fileStato string) ([]string, error)
	versione     ControlloVersione
	copiaDB      CopiaDelDatabase
	// spazioLibero dà i byte liberi nella cartella (disco.SpazioLibero nel programma).
	spazioLibero func(dir string) (uint64, error)
	// rinominaIn rinomina da (relativo alla cartella aperta dfdDa) in a (relativo a dfdA) senza mai sovrascrivere
	// (renameat2 RENAME_NOREPLACE nel programma; un aggancio per i guasti a metà nei test).
	rinominaIn func(dfdDa int, da string, dfdA int, a string) error
	// fsyncCartella è l'fsync di una cartella aperta (un aggancio per i guasti nei test).
	fsyncCartella func(fd int) error
	servizio      Servizio
	salute        Salute
	// stessoBinario dice se il processo pid esegue il file binario (quello vero confronta /proc/<pid>/exe).
	stessoBinario func(pid int, binario string) error
	// tempoAvvio e intervalloAvvio: l'attesa della versione nuova (TempoAvvio e IntervalloAvvio nel programma).
	tempoAvvio, intervalloAvvio time.Duration
	adesso                      func() time.Time
	// fstat legge i dati di un descrittore (un aggancio per i test del proprietario, che non possono fare chown).
	fstat func(fd int, st *statoFile) error
	// gidDi dà il gruppo principale dell'utente uid dal database degli utenti (non dalla cartella).
	gidDi func(uid uint32) (uint32, error)
	// dopoAperturaCartella si chiama appena aperta la cartella della richiesta (nil nel programma).
	dopoAperturaCartella func()
	// Il torna-indietro (slice 214). registro è il registro dell'aiutante (stderr, nel giornale di systemd): ci vanno le
	// voci dei media saltate. collega fa un collegamento fisso fra due cartelle aperte senza seguire collegamenti
	// simbolici (linkat senza AT_SYMLINK_FOLLOW). chown dà all'utente del servizio una cartella creata da root
	// (fchown sul descrittore).
	registro io.Writer
	collega  func(dfdDa int, da string, dfdA int, a string) error
	chown    func(fd int, u Utente) error
	// comandoAspetta dice se gestrip aggiorna o gestrip torna-indietro sta aspettando l'esito di quell'id; accensione è
	// l'identificativo dell'accensione del PC (boot_id). Slice 269.
	comandoAspetta func(id string) (bool, error)
	accensione     func() (string, error)
	// siSpegne dice se il PC si sta spegnendo o riavviando (slice 281); se non si sa, falso.
	siSpegne func() bool
	// unitàAttive dà le unità di GestRip non ferme, per ricostruisci-stato (slice 289a).
	unitàAttive func(context.Context) ([]string, error)
	// serveEscluso è il lucchetto di serve, tenuto da fermaPerIDati fino al prossimo avvio (slice 285).
	serveEscluso *giornale.LucchettoServe
	// dopoIMedia si chiama dopo i collegamenti dei media, prima del database (nil nel programma).
	dopoIMedia func()
}

// Comando è `gestrip scambio`: nessun argomento. Uscite: 0 niente da fare o scambio riuscito, 1 rifiuto, scambio
// fallito o errore, 2 uso sbagliato. I messaggi vanno su stderr (nel giornale di systemd).
func Comando(args []string, stderr io.Writer, programma string) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintln(stderr, "uso: gestrip scambio   (senza argomenti: lo lancia gestrip-scambio.service da root)")
		return 2
	}
	a, err := ambienteVero(programma)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "gestrip:", err)
		return 1
	}
	esito, err := a.esegui(context.Background())
	return uscita(esito, err, stderr)
}

// uscita traduce il risultato di esegui in codice d'uscita e riga per stderr.
func uscita(esito string, err error, stderr io.Writer) int {
	switch {
	case err != nil:
		_, _ = fmt.Fprintln(stderr, "gestrip: scambio:", err)
		return 1
	case esito == "":
		_, _ = fmt.Fprintln(stderr, "gestrip: scambio: nessuna richiesta, niente da fare")
	default:
		_, _ = fmt.Fprintln(stderr, "gestrip: scambio:", esito)
	}
	return 0
}

// infoFile è quello che root guarda di un file dell'utente del servizio.
type infoFile struct {
	presente   bool
	dimensione int64
	// dispositivo e inode: la copia controllata deve essere la stessa rimessa al posto del database.
	dev, ino uint64
	// scritto è l'ora dell'ultima scrittura (mtime).
	scritto time.Time
}

// binarioDi è il binario della versione v nella radice.
func binarioDi(radice, v string) string {
	return filepath.Join(radice, aggiorna.CartellaReleases, v, "bin", "gestrip")
}

// BinarioDi è binarioDi per chi sta fuori dall'aiutante (il controllo del marcatore della 215b).
func BinarioDi(radice, v string) string { return binarioDi(radice, v) }
