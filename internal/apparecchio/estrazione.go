package apparecchio

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// ThreadEstrazione sono i thread di CPU di llama-server per l'estrazione (-t). 4 come la corsa vera della 112 (330
// casi in 205 s sul PC di sviluppo): è una stima, si rivede con le misure della 207 sul mini PC, dove con più thread
// la nuova busta può contendere la CPU alle foto e al resto di GestRip.
const ThreadEstrazione = 4

// ContestoEstrazione è la finestra di contesto (-c) della corsa vera della 112: basta per il prompt dell'estrazione
// e tiene la memoria di llama-server sotto 1,2 GB con il modello da 0.8B (VmHWM 1,13 GB misurato).
const ContestoEstrazione = 2048

// Intervallo è un intervallo di porte, estremi compresi.
type Intervallo struct{ Primo, Ultimo int }

// IntervalloEffimeroDiDefault è quello di Linux, se /proc non si legge.
var IntervalloEffimeroDiDefault = Intervallo{Primo: 32768, Ultimo: 60999}

// fileIntervalloEffimero è dove Linux dice le porte che dà alle connessioni in uscita.
const fileIntervalloEffimero = "/proc/sys/net/ipv4/ip_local_port_range"

// IntervalloEffimero è l'intervallo delle porte effimere del sistema (IntervalloEffimeroDiDefault se non si legge).
func IntervalloEffimero() Intervallo { return IntervalloEffimeroIn("/") }

// IntervalloEffimeroIn è IntervalloEffimero con /proc sotto radice (la radice finta dei test di serve, slice 221).
func IntervalloEffimeroIn(radice string) Intervallo {
	return leggiIntervallo(filepath.Join(radice, fileIntervalloEffimero))
}

// leggiIntervallo legge «primo ultimo» dal file; un file che manca o sbagliato dà il default.
func leggiIntervallo(p string) Intervallo {
	b, err := os.ReadFile(p)
	if err != nil {
		return IntervalloEffimeroDiDefault
	}
	campi := strings.Fields(string(b))
	if len(campi) != 2 {
		return IntervalloEffimeroDiDefault
	}
	a, errA := strconv.Atoi(campi[0])
	z, errZ := strconv.Atoi(campi[1])
	if errA != nil || errZ != nil || a < 1 || z > 65535 || a > z {
		return IntervalloEffimeroDiDefault
	}
	return Intervallo{Primo: a, Ultimo: z}
}

// Regole sono quello che Leggi controlla fuori dal file: il catalogo dei modelli e l'intervallo effimero. Un campo nil
// prende quello vero (il catalogo incorporato, modelli.DelRepo, e l'intervallo del sistema): solo i test li cambiano.
// SoloForma salta i controlli contro la macchina e il catalogo (vedi Leggi).
type Regole struct {
	Catalogo  *modelli.Catalogo
	Effimere  *Intervallo
	SoloForma bool
}

// fuoriDalleEffimere è la fine del messaggio di una porta dentro l'intervallo effimero e: gli spazi liberi da
// sidecar.PortaMinima a 65535, solo quelli non vuoti, o che non ce n'è nessuno.
func fuoriDalleEffimere(e Intervallo) string {
	var liberi []string
	if e.Primo-1 >= sidecar.PortaMinima {
		liberi = append(liberi, fmt.Sprintf("fra %d e %d", sidecar.PortaMinima, e.Primo-1))
	}
	if e.Ultimo+1 <= 65535 {
		liberi = append(liberi, fmt.Sprintf("fra %d e 65535", max(e.Ultimo+1, sidecar.PortaMinima)))
	}
	testa := fmt.Sprintf("sta fra le porte effimere del sistema (%d-%d), che il sistema dà alle connessioni in uscita: ", e.Primo, e.Ultimo)
	if len(liberi) == 0 {
		return testa + "con questo intervallo non c'è nessuna porta possibile; allarga o sposta l'intervallo in " + fileIntervalloEffimero +
			" (ip_local_port_range)"
	}
	return testa + "scegline una " + strings.Join(liberi, " o ")
}

// ControllaFuoriDalleEffimere rifiuta una porta dentro l'intervallo effimero e, estremi compresi, con lo stesso
// messaggio dei sidecar della 203 (gli spazi liberi, o che non ce n'è nessuno). La porta 0 (il sistema ne sceglie una
// libera, solo nei test) passa. Serve alle facce di serve (slice 221, D-218).
func ControllaFuoriDalleEffimere(porta int, e Intervallo) error {
	if porta != 0 && porta >= e.Primo && porta <= e.Ultimo {
		return fmt.Errorf("la porta %d %s", porta, fuoriDalleEffimere(e))
	}
	return nil
}

// catalogo dà il catalogo delle regole, o quello incorporato.
func (r Regole) catalogo() (modelli.Catalogo, error) {
	if r.Catalogo != nil {
		return *r.Catalogo, nil
	}
	return modelli.DelRepo()
}

// effimere dà l'intervallo delle regole, o quello del sistema.
func (r Regole) effimere() Intervallo {
	if r.Effimere != nil {
		return *r.Effimere
	}
	return IntervalloEffimero()
}

// estrazioneLetta sono le righe della ricetta dell'estrazione (slice 203, D-206).
type estrazioneLetta struct {
	modello, programma, salute string
	porta                      int
	viste                      bool
	programmaAssente           bool // il programma non c'è sul disco (slice 260)
}

// ArgomentiEstrazione sono gli argomenti di llama-server per l'estrazione, sempre gli stessi: quelli della corsa vera
// della 112 (solo CPU, niente ragionamento, al più 256 token di risposta, niente cache dei prompt in RAM, che con
// dettati tutti diversi cresceva fino a 8 GiB). SegnapostoPorta diventa la porta.
func ArgomentiEstrazione(modello string) []string {
	return []string{"-m", modello, "--host", "127.0.0.1", "--port", sidecar.SegnapostoPorta,
		"--device", "none", "-ngl", "0", "-t", strconv.Itoa(ThreadEstrazione), "-c", strconv.Itoa(ContestoEstrazione),
		"-np", "1", "--jinja", "--reasoning", "off", "-n", "256", "--cache-ram", "0"}
}

// AmbienteEstrazione è tutto l'ambiente del figlio dell'estrazione: nessuna GPU, come le prove; niente
// dell'ambiente di GestRip.
var AmbienteEstrazione = []string{"CUDA_VISIBLE_DEVICES="}

// comandoEstrazione compone il sidecar dell'estrazione dalla ricetta: la voce del catalogo, il programma (già
// controllato) e la cartella dei modelli. Prima di ogni avvio il modello si verifica (con il ricordo in memoria).
func comandoEstrazione(e estrazioneLetta, v modelli.Voce, cartella string) sidecar.Comando {
	return sidecar.Comando{
		Nome:           SidecarEstrazione,
		Programma:      e.programma,
		Argomenti:      ArgomentiEstrazione(modelli.Percorso(cartella, v)),
		Porta:          e.porta,
		Salute:         e.salute,
		Ambiente:       append([]string(nil), AmbienteEstrazione...),
		PrimaDiAvviare: controlloModello(cartella, v, &modelli.Ricordo{}),
	}
}

// controlloModello è il controllo prima dell'avvio: il file della voce nella cartella deve avere dimensione e SHA-256
// del catalogo. Il motivo è fisso (lo stato di modelli.Verifica o «file illeggibile»): mai percorsi né impronte.
//
// Prima del modello si controlla la cartella in sola lettura, come la 202 (modelli.ControllaCartella): una cartella
// vera, non un collegamento, non scrivibile dal gruppo o dagli altri, dell'utente del servizio.
func controlloModello(cartella string, v modelli.Voce, r *modelli.Ricordo) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := modelli.ControllaCartella(cartella); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return sidecar.Motivo("modello non verificato: cartella dei modelli assente")
			}
			return sidecar.Motivo("modello non verificato: cartella dei modelli non sicura")
		}
		st, err := r.Verifica(ctx, cartella, v)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return sidecar.Motivo("modello non verificato: file illeggibile")
		}
		if st != modelli.Buono {
			return sidecar.Motivo("modello non verificato: " + st.String())
		}
		return nil
	}
}

// errProgrammaAssente: il programma dell'estrazione non c'è (nemmeno in fondo a un collegamento, o manca una sua
// cartella). Alla lettura del file dell'apparecchio non è un rifiuto (slice 260, D-255); per il candidato sì.
var errProgrammaAssente = errors.New("non esiste")

// controllaProgramma: percorso assoluto di un file regolare ed eseguibile. Un collegamento si segue (os.Stat): va bene
// se porta a un file regolare eseguibile, perché /opt/gestrip/current/ sarà probabilmente un collegamento alla
// versione installata; nel Comando resta il percorso scritto. Eseguibile vuol dire almeno un bit x: se l'utente del
// servizio non può eseguirlo lo dice il supervisore a ogni avvio («permesso negato»).
func controllaProgramma(p string) error {
	if !filepath.IsAbs(p) {
		return errors.New("serve il percorso assoluto del programma (llama-server)")
	}
	fi, err := os.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("il programma %s %w", p, errProgrammaAssente)
	case err != nil:
		return fmt.Errorf("il programma non si legge: %w", err)
	case !fi.Mode().IsRegular():
		return fmt.Errorf("il programma %s non è un file regolare", p)
	case fi.Mode().Perm()&0o111 == 0:
		return fmt.Errorf("il programma %s non è eseguibile (permessi %04o)", p, fi.Mode().Perm())
	}
	return nil
}
