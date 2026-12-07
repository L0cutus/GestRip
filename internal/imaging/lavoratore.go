package imaging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strconv"
	"time"
)

// La conversione gira in un processo figlio dello stesso binario (`gestrip image-worker`), con un
// limite di memoria e di tempo, come gli script Python dello standalone (`timeout --signal=KILL
// 10s python3 -I …`, con RLIMIT_AS di 512 MiB e RLIMIT_CPU di 8 s): se una foto malevola fa
// esplodere la memoria, cade il figlio, non il negozio (tema H, PIANO §2.2).

// ComandoFiglio è il comando di gestrip che fa da figlio.
const ComandoFiglio = "image-worker"

// Le operazioni del figlio.
const (
	OpNormalizza = "normalizza"
	OpMiniatura  = "miniatura"
	// OpComprimi è la compressione della conservazione delle foto (slice 143).
	OpComprimi = "comprimi"
	// OpMarchio è il logo del negozio e le due icone dell'app (slice 171, marchio.go).
	OpMarchio = "marchio"
)

// TempoMassimo è quanto il padre aspetta il figlio prima di ucciderlo (timeout 10s dello
// standalone). È tempo di orologio, quindi dipende dal carico della macchina: misurato (slice 037c)
// il JPEG progressivo CMYK 8640×6480, la foto accettata più pesante, vuole 2,5 s di CPU e 2,4 s di
// orologio da solo, 10,1 s con un quarto di CPU. Un figlio fermato dopo il tempo è ErrRisorse
// (CausaTempo), non un rifiuto.
const TempoMassimo = 10 * time.Second

// Limiti sono i limiti che il figlio si dà prima di leggere la foto.
type Limiti struct {
	// Memoria in byte, oltre ai dati che il processo ha già all'avvio (RLIMIT_DATA: in Go
	// RLIMIT_AS non si può usare, il runtime riserva molto più spazio d'indirizzi di quanto usa).
	Memoria uint64
	// CPU in secondi (RLIMIT_CPU).
	CPU uint64
}

// LimitiDelFiglio: 8 s di CPU come gli script dello standalone; di memoria 1440 MiB oltre l'avvio
// invece dei 512 MiB di spazio d'indirizzi dello script, perché si accettino le stesse foto. I
// decoder di Go tengono più memoria di Pillow (il JPEG progressivo tiene i coefficienti a 32 bit di
// tutta la foto, il PNG a 16 bit 8 byte per pixel): misurato con le foto più pesanti che lo script
// accetta nell'immagine dello standalone, il JPEG progressivo CMYK 8640×6480 ne vuole 1312, il
// progressivo 4:4:4 da 60 MP 875, il PNG RGB a 16 bit da 59,5 MP 544. 1440 è quel massimo con un
// margine di circa il 10% (slice 036, review).
// Rimisurato nella slice 037c per bisezione con il Figlio vero: il CMYK passa con 1309–1315 MiB,
// uguale con 24 o 4 processori e con un quarto di CPU; sotto, il figlio esce con 2 (memoria).
var LimitiDelFiglio = Limiti{Memoria: 1440 * 1024 * 1024, CPU: 8}

// MemoriaMarchio è il limite di memoria del figlio di OpMarchio (slice 171): i 512 MiB di render_branding.py, oltre i
// dati dell'avvio come per le foto. L'immagine è al più di MaxPixelMarchio (16 MP), un quarto delle foto; la CPU è
// quella di LimitiDelFiglio (8 s, come lo script). Misura delle immagini più pesanti in TestMarchioNeiLimiti.
const MemoriaMarchio = 512 * 1024 * 1024

// MaxFigli è il massimo di processi delle immagini che girano insieme in tutto il processo di
// gestrip (domanda 13, Stefano 01/11/2026): normalizzazione e miniature, dalle pagine e dal
// riscaldatore, di qualunque Lavoratore. Con il limite di memoria di ognuno (LimitiDelFiglio) il
// caso peggiore è due volte la memoria dell'avvio più 1440 MiB; alla T5 si misura sull'apparecchio.
const MaxFigli = 2

// posti sono i posti dei figli: uno occupato per ogni figlio che gira, per tutto il processo.
var posti = make(chan struct{}, MaxFigli)

// eseguiFiglio fa partire il figlio e lo aspetta; i test lo sostituiscono per contare i figli.
var eseguiFiglio = func(cmd *exec.Cmd) error { return cmd.Run() }

// prendiPosto aspetta un posto libero finché il contesto vale: se la richiesta se ne va, smette di
// aspettare e dà l'errore del contesto. Un contesto già finito non prende il posto nemmeno se c'è.
// Il posto si rende con lasciaPosto.
func prendiPosto(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case posti <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func lasciaPosto() { <-posti }

// Lavoratore fa girare le conversioni nel processo figlio.
type Lavoratore struct {
	// Eseguibile è il binario di gestrip (os.Executable).
	Eseguibile string
	// Tempo è l'attesa massima; 0 vuol dire TempoMassimo.
	Tempo time.Duration
	// CPU è il limite di CPU del figlio in secondi; 0 vuol dire LimitiDelFiglio.CPU (8 s). Lo
	// cambiano solo i test (slice 037e: nella CI il runner di GitHub è più lento di pc-fisso).
	// NuovoLavoratore, quindi serve, lo lascia a 0, e nessuna variabile d'ambiente né file lo
	// legge. Il padre lo manda al figlio come argomento; il figlio accetta solo da MinCPUFiglio a
	// MaxCPUFiglio (limitiDagliArgomenti), altrimenti esce con UscitaOperazione.
	CPU uint64
}

// Il limite di CPU che il figlio accetta dal padre, in secondi (slice 037e). Sotto 1 s RLIMIT_CPU
// a 0 non sarebbe un limite; 60 s è il tetto scritto per i test su macchine lente: in produzione il
// limite è sempre 8 s e i 10 s di orologio di TempoMassimo fermano il figlio prima.
const (
	MinCPUFiglio = 1
	MaxCPUFiglio = 60
)

// cpu è il limite di CPU che il padre manda al figlio.
func (l *Lavoratore) cpu() uint64 {
	if l.CPU == 0 {
		return LimitiDelFiglio.CPU
	}
	return l.CPU
}

// limitiDagliArgomenti dà i limiti del figlio dagli argomenti dopo l'operazione: nessuno vuol dire
// LimitiDelFiglio; uno è il limite di CPU in secondi, in cifre decimali, da MinCPUFiglio a
// MaxCPUFiglio. La memoria è sempre quella di LimitiDelFiglio. ok è false per ogni altra cosa.
func limitiDagliArgomenti(args []string) (l Limiti, ok bool) {
	l = LimitiDelFiglio
	switch len(args) {
	case 0:
		return l, true
	case 1:
		c, err := strconv.ParseUint(args[0], 10, 64)
		if err != nil || c < MinCPUFiglio || c > MaxCPUFiglio {
			return Limiti{}, false
		}
		l.CPU = c
		return l, true
	}
	return Limiti{}, false
}

// NuovoLavoratore dà il lavoratore sul binario che gira.
func NuovoLavoratore() (*Lavoratore, error) {
	e, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("imaging: binario del lavoratore: %w", err)
	}
	return &Lavoratore{Eseguibile: e}, nil
}

// Normalizza è Normalizza nel figlio: ErrImmagine per ogni rifiuto (anche un risultato vuoto o
// oltre il massimo); ErrRisorse, con la causa, per un figlio fermato dopo il suo tempo, ucciso, senza
// memoria o che non parte (slice 037c); l'errore del contesto se la richiesta è stata annullata.
func (l *Lavoratore) Normalizza(ctx context.Context, in []byte) ([]byte, error) {
	return l.esegui(ctx, OpNormalizza, in, MaxByteIngresso, MaxByteUscita)
}

// Miniatura è Miniatura nel figlio, con gli stessi errori di Normalizza.
func (l *Lavoratore) Miniatura(ctx context.Context, in []byte) ([]byte, error) {
	return l.esegui(ctx, OpMiniatura, in, MaxByteUscita, MaxByteMiniatura)
}

// Comprimi è Comprimi nel figlio (compress_object/1 dello standalone, slice 143), con gli stessi errori di Normalizza.
func (l *Lavoratore) Comprimi(ctx context.Context, in []byte) ([]byte, error) {
	return l.esegui(ctx, OpComprimi, in, MaxByteUscita, MaxByteUscita)
}

// esegui manda in al figlio sullo standard input e ne prende lo standard output, al più maxOut
// byte, quando c'è un posto (MaxFigli). Il figlio parte con un ambiente vuoto (niente dell'ambiente del negozio, segreti compresi),
// senza standard error (un panic o un «out of memory» non finiscono nel registro) e, su Linux,
// muore con il padre.
func (l *Lavoratore) esegui(ctx context.Context, op string, in []byte, maxIn, maxOut int) ([]byte, error) {
	if len(in) == 0 || len(in) > maxIn {
		return nil, ErrImmagine
	}
	// Il tempo del figlio parte quando ha il posto: l'attesa la limita solo il contesto.
	if err := prendiPosto(ctx); err != nil {
		return nil, err
	}
	defer lasciaPosto()
	tempo := l.Tempo
	if tempo == 0 {
		tempo = TempoMassimo
	}
	c, annulla := context.WithTimeout(ctx, tempo)
	defer annulla()
	cpu := l.cpu()
	cmd := exec.CommandContext(c, l.Eseguibile, ComandoFiglio, op, strconv.FormatUint(cpu, 10))
	cmd.Env = []string{}
	cmd.Dir = "/"
	cmd.Stdin = bytes.NewReader(in)
	out := &limitato{max: maxOut}
	cmd.Stdout = out
	cmd.SysProcAttr = attributiFiglio()
	cmd.WaitDelay = time.Second
	// Pdeathsig vale per il thread che ha creato il figlio, non per il processo: se quel thread
	// finisse (il runtime di Go può chiuderne), il figlio riceverebbe SIGKILL a metà lavoro. Il
	// goroutine resta sullo stesso thread da Start a Wait.
	runtime.LockOSThread()
	err := eseguiFiglio(cmd)
	runtime.UnlockOSThread()
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if out.troppo {
		return nil, ErrImmagine
	}
	// Il tempo è passato se il contesto del figlio è scaduto mentre quello del chiamante vale ancora
	// (un annullamento del chiamante è già uscito sopra, con il suo errore).
	scaduto := errors.Is(c.Err(), context.DeadlineExceeded) && ctx.Err() == nil
	if err := esitoDelFiglio(err, cmd.ProcessState, scaduto, tempo, cpu); err != nil {
		return nil, err
	}
	if out.b.Len() == 0 {
		return nil, ErrImmagine
	}
	return out.b.Bytes(), nil
}

// ErrRisorse è una foto che il figlio non ha elaborato adesso senza averla rifiutata (slice 037c):
// fermato dopo il suo tempo, ucciso da un segnale (anche al limite di CPU), memoria negata, figlio
// che non parte o che esce fuori dal protocollo. Riprovare può riuscire. L'errore vero è un
// *ErroreRisorse con la causa per il registro (CausaDi). È una differenza dichiarata: nello
// standalone il timeout e i limiti dello script escono come un rifiuto della foto.
var ErrRisorse = errors.New("imaging: elaborazione non riuscita adesso")

// Causa è perché il figlio non ha dato un risultato quando non è un rifiuto della foto.
type Causa string

// Le cause di ErrRisorse. Nessuna dice niente della foto.
const (
	// CausaTempo: il padre ha fermato il figlio dopo il suo tempo (Lavoratore.Tempo, TempoMassimo).
	CausaTempo Causa = "tempo"
	// CausaCPU: il kernel ha ucciso il figlio al limite di CPU (RLIMIT_CPU: Lavoratore.CPU, di base
	// LimitiDelFiglio).
	CausaCPU Causa = "cpu"
	// CausaSegnale: il figlio è morto per un altro segnale (per esempio il killer della memoria del
	// kernel).
	CausaSegnale Causa = "segnale"
	// CausaMemoria: il figlio è uscito con 2, l'uscita del runtime di Go per un errore fatale. Di
	// solito è l'allocazione negata dal limite dei dati («fatal error: out of memory»): i panic
	// della conversione sono rifiuti (converti). Ma non sempre: anche un altro errore fatale del
	// runtime (un thread che non si crea, un panic in un'altra goroutine) esce con 2.
	CausaMemoria Causa = "memoria"
	// CausaAvvio: il figlio non è partito, o non si è dato i limiti (UscitaSenzaLimiti).
	CausaAvvio Causa = "avvio"
	// CausaUscita: un codice d'uscita fuori dal protocollo, o un errore dopo un'uscita 0.
	CausaUscita Causa = "uscita"
)

// DettaglioNonPartito è il dettaglio di CausaAvvio per un figlio che non è nemmeno partito (l'eseguibile manca o non si
// esegue), diverso da un figlio partito che non si è dato i limiti.
const DettaglioNonPartito = "non partito"

// NonPartito dice se err è un figlio che non è partito (CausaAvvio con DettaglioNonPartito). inventario: ADM-05
func NonPartito(err error) bool {
	var e *ErroreRisorse
	return errors.As(err, &e) && e.Causa == CausaAvvio && e.Dettaglio == DettaglioNonPartito
}

// ErroreRisorse è ErrRisorse con la sua causa. Dettaglio è il segnale, il codice d'uscita o il
// tempo, mai niente della foto né un percorso: l'errore si può scrivere nel registro.
type ErroreRisorse struct {
	Causa     Causa
	Dettaglio string
}

func (e *ErroreRisorse) Error() string {
	if e.Dettaglio == "" {
		return ErrRisorse.Error() + " (" + string(e.Causa) + ")"
	}
	return ErrRisorse.Error() + " (" + string(e.Causa) + ", " + e.Dettaglio + ")"
}

// Is fa valere errors.Is(err, ErrRisorse).
func (e *ErroreRisorse) Is(t error) bool { return t == ErrRisorse }

// CausaDi è la causa di un ErrRisorse dentro err, o "" se err non lo è (un rifiuto, il contesto).
func CausaDi(err error) Causa {
	var e *ErroreRisorse
	if errors.As(err, &e) {
		return e.Causa
	}
	return ""
}

// I codici d'uscita del figlio (slice 037c). Sono diversi da 1 (un'uscita generica) e da 2,
// l'uscita del runtime di Go per un errore fatale e per un panic: così il padre distingue un rifiuto
// dalla memoria negata senza leggere lo standard error.
const (
	// UscitaRiuscita: il risultato è sullo standard output.
	UscitaRiuscita = 0
	// UscitaRifiuto: la foto è rifiutata (ErrImmagine).
	UscitaRifiuto = 3
	// UscitaSenzaLimiti: il figlio non si è potuto dare i limiti e non ha letto la foto.
	UscitaSenzaLimiti = 4
	// UscitaOperazione: operazione sconosciuta o argomenti sbagliati.
	UscitaOperazione = 5
)

// uscitaRuntime è l'uscita del runtime di Go per un errore fatale (anche «out of memory»).
const uscitaRuntime = 2

// esitoDelFiglio dà l'errore del figlio finito con err e lo stato ps: nil se è uscito con 0,
// ErrImmagine per UscitaRifiuto, altrimenti un *ErroreRisorse. scaduto dice che il tempo del figlio
// è passato, cpu è il limite di CPU che il padre gli ha mandato. Un figlio uscito da sé con un codice ha la precedenza sul tempo (un rifiuto arrivato
// alla scadenza resta un rifiuto); il tempo spiega solo un figlio ucciso o senza stato.
func esitoDelFiglio(err error, ps *os.ProcessState, scaduto bool, tempo time.Duration, cpu uint64) error {
	switch {
	case err == nil:
		return nil
	case ps != nil && ps.Exited():
		return esitoDellUscita(ps.ExitCode())
	case scaduto:
		return &ErroreRisorse{Causa: CausaTempo, Dettaglio: "oltre " + tempo.String()}
	case ps == nil:
		// Il dettaglio è fisso: l'errore di exec nomina il percorso dell'eseguibile.
		return &ErroreRisorse{Causa: CausaAvvio, Dettaglio: DettaglioNonPartito}
	}
	if causa, segnale, ok := causaDelSegnale(ps, cpu); ok {
		return &ErroreRisorse{Causa: causa, Dettaglio: segnale}
	}
	return esitoDellUscita(ps.ExitCode())
}

// esitoDellUscita è l'errore di un figlio uscito con il codice c (diverso da 0, o 0 con un errore
// dopo, per esempio nella lettura del risultato).
func esitoDellUscita(c int) error {
	switch c {
	case UscitaRifiuto:
		return ErrImmagine
	case uscitaRuntime:
		return &ErroreRisorse{Causa: CausaMemoria, Dettaglio: "uscita 2"}
	case UscitaSenzaLimiti:
		return &ErroreRisorse{Causa: CausaAvvio, Dettaglio: "limiti non messi"}
	default:
		return &ErroreRisorse{Causa: CausaUscita, Dettaglio: "uscita " + strconv.Itoa(c)}
	}
}

// converti è f sui dati, con un panic che diventa un rifiuto (come un'eccezione di Pillow nello
// standalone). Un errore fatale del runtime (la memoria negata) non è un panic: il figlio esce con 2.
func converti(f func([]byte) ([]byte, error), dati []byte) (r []byte, err error) {
	defer func() {
		if recover() != nil {
			r, err = nil, ErrImmagine
		}
	}()
	return f(dati)
}

// limitato tiene al più max byte; oltre, rifiuta la scrittura e lo ricorda.
type limitato struct {
	b      bytes.Buffer
	max    int
	troppo bool
}

func (w *limitato) Write(p []byte) (int, error) {
	if w.troppo || w.b.Len()+len(p) > w.max {
		w.troppo = true
		return 0, errTroppo
	}
	return w.b.Write(p)
}

var errTroppo = errors.New("imaging: risultato oltre il massimo")

// normalizzaNelFiglio è la conversione di OpNormalizza nel Figlio; i test la sostituiscono nel
// processo figlio per provare che un panic è un rifiuto.
var normalizzaNelFiglio = Normalizza

// marchioNelFiglioFn è marchioNelFiglio; i test la sostituiscono nel processo figlio per provarne i limiti.
var marchioNelFiglioFn = marchioNelFiglio

// Figlio è `gestrip image-worker <operazione> [<secondi di CPU>]`: si dà i limiti (quelli di
// LimitiDelFiglio, con il limite di CPU del padre se c'è: limitiDagliArgomenti), legge la foto da
// in (al più il massimo dell'operazione), scrive il risultato su out e dà il codice d'uscita:
// UscitaRiuscita solo se ha scritto un risultato, UscitaRifiuto per un rifiuto (anche un panic della conversione),
// UscitaSenzaLimiti se i limiti non si mettono, UscitaOperazione per un'operazione sconosciuta o
// argomenti sbagliati.
func Figlio(args []string, in io.Reader, out io.Writer) int {
	if len(args) == 0 {
		return UscitaOperazione
	}
	lim, ok := limitiDagliArgomenti(args[1:])
	if !ok {
		return UscitaOperazione
	}
	var f func([]byte) ([]byte, error)
	var maxIn int
	switch args[0] {
	case OpNormalizza:
		f, maxIn = normalizzaNelFiglio, MaxByteIngresso
	case OpMiniatura:
		f, maxIn = Miniatura, MaxByteUscita
	case OpComprimi:
		f, maxIn = Comprimi, MaxByteUscita
	case OpMarchio:
		f, maxIn = marchioNelFiglioFn, MaxByteMarchio+maxTestaMarchio
		lim.Memoria = min(lim.Memoria, MemoriaMarchio)
	default:
		return UscitaOperazione
	}
	if err := preparaFiglio(lim); err != nil {
		return UscitaSenzaLimiti
	}
	dati, err := io.ReadAll(io.LimitReader(in, int64(maxIn)+1))
	if err != nil || len(dati) > maxIn {
		return UscitaRifiuto
	}
	r, err := converti(f, dati)
	if err != nil {
		return UscitaRifiuto
	}
	if _, err := out.Write(r); err != nil {
		return UscitaRifiuto // il padre ha smesso di leggere: un risultato oltre il massimo
	}
	return UscitaRiuscita
}

// preparaFiglio dà al figlio i limiti l e un tetto morbido alla memoria del runtime un po'
// sotto, così la raccolta lavora prima di arrivare al limite vero.
func preparaFiglio(l Limiti) error {
	if err := impostaLimiti(l); err != nil {
		return err
	}
	debug.SetMemoryLimit(int64(l.Memoria) - 32<<20)
	return nil
}
