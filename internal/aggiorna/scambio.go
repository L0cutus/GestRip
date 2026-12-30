package aggiorna

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/L0cutus/gestrip/internal/versione"
)

// ErrNessunaCorrente: nella radice non c'è il collegamento current (nessuna versione è mai stata attivata).
var ErrNessunaCorrente = errors.New("aggiorna: nessuna versione corrente (manca il collegamento current)")

// analizzaNome legge una versione che deve essere scritta esattamente nella forma di versione.Analizza (così è anche
// un nome di cartella sicuro: niente «/», niente «..»).
func analizzaNome(v string) (versione.V, bool) {
	pv, err := versione.Analizza(v)
	return pv, err == nil && pv.String() == v
}

// prefissoCorrenteTemporaneo è l'inizio del nome dei collegamenti temporanei di Scambia nella radice.
const prefissoCorrenteTemporaneo = "." + NomeCorrente + ".tmp-"

// Agganci per i test.
var (
	// scambiaNomi scambia atomicamente due nomi (RENAME_EXCHANGE).
	scambiaNomi = scambiaNomiOS
	// togliCollegamento toglie il collegamento uscito dallo scambio.
	togliCollegamento = os.Remove
	// dopoControlloCorrente si chiama fra il controllo di current e la rinomina (nil nel programma).
	dopoControlloCorrente func()
)

// ErrScambioNonDurevole: current è stato cambiato, ma il risultato non è sicuro sul disco: un blackout può riportarlo
// all'altra versione. Chi chiama non deve avviare la versione nuova (slice 269, D-264). Ogni altro errore di Scambia,
// tranne ErrCollegamentoVecchio, vuol dire che questa chiamata non ha cambiato current.
var ErrScambioNonDurevole = errors.New("aggiorna: scambio di " + NomeCorrente + " non reso durevole")

// ErrCollegamentoVecchio: current è cambiato in modo durevole, ma il collegamento vecchio, con il suo nome temporaneo, è rimasto.
var ErrCollegamentoVecchio = errors.New("aggiorna: scambio fatto, collegamento vecchio non tolto")

// MotivoAltroServe è il motivo di «fallito-prima» quando un gestrip serve lanciato a mano tiene il database (slice 285, D-287). Lo legge
// anche il titolare; che cosa fare lo aggiunge il comando.
const MotivoAltroServe = "un altro GestRip, avviato a mano su questo computer, sta usando i dati: non ho cambiato niente"

// InizioCurrentIncerto apre il messaggio di un «fallito» in cui non si sa a quale versione punterà current dopo un blackout:
// gestrip aggiorna scrive «fallita senza ritorno» dovunque punti adesso (slice 269).
const InizioCurrentIncerto = "versione corrente incerta: "

// NotaDisco è la nota di un cambio di current riuscito solo al secondo fsync, dopo che il database era già stato rimesso
// (slice 272, D-269). Il secondo «sì» può essere falso: chi la legge deve far controllare il disco anche se tutto riparte.
const NotaDisco = "il disco ha sbagliato una scrittura durante il cambio di versione e va controllato, anche se GestRip è ripartito"

// InizioRitornoRipreso apre il messaggio di un «ritornato» finito dalla ripresa dopo un'interruzione (slice 276): serve ci
// riconosce quale frase scrivere per il titolare.
const InizioRitornoRipreso = "ritorno finito dopo un'interruzione: "

// InizioProvaRipresa apre il messaggio di un «riuscito» finito dalla ripresa: la versione nuova era in prova quando tutto si è
// interrotto (slice 280). Anche qui serve ci sceglie la frase.
const InizioProvaRipresa = "prova finita dopo un'interruzione: "

// InizioAggiornamentoTornato apre il messaggio di un «ritornato» deciso dalla ripresa di una prova interrotta (slice 280): prima
// dell'interruzione nessuno stava tornando indietro.
const InizioAggiornamentoTornato = "aggiornamento interrotto e non riuscito: "

// NotaAttualeAlSuoPosto è nel messaggio di un «fallito» del rientro fermato con il database dell'attuale già rimesso (slice 274):
// chi lo legge non deve cercarlo fra i dati messi da parte.
const NotaAttualeAlSuoPosto = "database dell'attuale di nuovo al suo posto nella cartella dei dati"

// NotaDatiIncerti è nel messaggio di un «fallito» con le rinomine del database disfatte solo in parte, o non sicure sul disco
// (slice 274): non si può dire che i dati sono tutti da una parte.
const NotaDatiIncerti = "in tutto o in parte: va guardata anche la cartella dei dati"

// Scambia fa puntare current a releases/<versione>: un collegamento simbolico relativo nuovo con un nome temporaneo
// nella radice prende il posto di current in modo atomico (in ogni istante current punta alla versione vecchia o alla
// nuova), poi fsync della radice, anche quando il collegamento vecchio non si toglie; se l'fsync cade l'errore avvolge
// ErrScambioNonDurevole. Rifiuta (con *pacchetto.Rifiuto) una versione scritta male, releases che non è una
// cartella (anche un collegamento simbolico a una cartella), releases/<versione> che non c'è o non è una cartella, e un
// current che c'è ma non è un collegamento simbolico, che non si tocca.
//
// Niente finestra fra il controllo di current e la sostituzione: se current non c'era, la rinomina è RENAME_NOREPLACE
// (un current comparso nel frattempo resta e si rifiuta); se c'era, i due nomi si scambiano con RENAME_EXCHANGE e si
// guarda che cosa è uscito: se non è un collegamento simbolico (un file o una cartella messi lì nel frattempo) si
// riscambia e si rifiuta. Non guarda se la versione è più nuova: decide chi chiama (anche il ritorno della 212).
func Scambia(radice, v string) error {
	if _, ok := analizzaNome(v); !ok {
		return rifiuta("«%s» non è una versione valida", visibile(v))
	}
	if st, err := os.Lstat(filepath.Join(radice, CartellaReleases)); err != nil || !st.IsDir() {
		return rifiuta("%s non è una cartella (o è un collegamento simbolico)", CartellaReleases)
	}
	st, err := os.Lstat(filepath.Join(radice, CartellaReleases, v))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return rifiuta("%s/%s non c'è: la versione non è installata", CartellaReleases, v)
	case err != nil:
		return fmt.Errorf("aggiorna: %w", err)
	case !st.IsDir():
		return rifiuta("%s/%s non è una cartella", CartellaReleases, v)
	}
	corrente := filepath.Join(radice, NomeCorrente)
	st, err = os.Lstat(corrente)
	esiste := err == nil
	switch {
	case esiste && st.Mode()&fs.ModeSymlink == 0:
		return rifiuta("%s non è un collegamento simbolico: non lo sostituisco, va spostato a mano", NomeCorrente)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("aggiorna: %w", err)
	}

	var caso [8]byte
	if _, err := rand.Read(caso[:]); err != nil {
		return fmt.Errorf("aggiorna: %w", err)
	}
	tmp := filepath.Join(radice, prefissoCorrenteTemporaneo+hex.EncodeToString(caso[:]))
	if err := os.Symlink(CartellaReleases+"/"+v, tmp); err != nil {
		return fmt.Errorf("aggiorna: collegamento temporaneo: %w", err)
	}
	if dopoControlloCorrente != nil {
		dopoControlloCorrente()
	}
	var errVecchio error
	if !esiste {
		if err := rinominaSenzaSostituire(tmp, corrente); err != nil {
			_ = os.Remove(tmp) // già in errore; se resta, lo toglie PulisciTemporanee
			if errors.Is(err, fs.ErrExist) {
				return rifiuta("%s è comparso durante lo scambio: non lo sostituisco, va controllato a mano", NomeCorrente)
			}
			return fmt.Errorf("aggiorna: scambio di %s: %w", NomeCorrente, err)
		}
	} else {
		if err := scambiaNomi(tmp, corrente); err != nil {
			_ = os.Remove(tmp) // già in errore; se resta, lo toglie PulisciTemporanee
			return fmt.Errorf("aggiorna: scambio di %s: %w", NomeCorrente, err)
		}
		// Ora tmp è il current di prima: deve essere un collegamento simbolico.
		if uscito, err := os.Lstat(tmp); err != nil || uscito.Mode()&fs.ModeSymlink == 0 {
			if err := scambiaNomi(tmp, corrente); err != nil {
				return fmt.Errorf("%w: %s è diventato qualcos'altro (o non si legge) e non riesco a rimetterlo: ora è %s: %w",
					ErrScambioNonDurevole, NomeCorrente, tmp, err)
			}
			_ = os.Remove(tmp) // il nostro collegamento nuovo; se resta, lo toglie PulisciTemporanee
			if err := sincronizzaCartella(radice); err != nil {
				return fmt.Errorf("%w: rimesso com'era, ma fsync di %s: %w", ErrScambioNonDurevole, radice, err)
			}
			return rifiuta("%s è diventato qualcos'altro durante lo scambio: non lo sostituisco, va spostato a mano", NomeCorrente)
		}
		if err := togliCollegamento(tmp); err != nil {
			errVecchio = fmt.Errorf("%w (%s): %w", ErrCollegamentoVecchio, tmp, err)
		}
	}
	if err := sincronizzaCartella(radice); err != nil {
		return errors.Join(fmt.Errorf("%w: fsync di %s: %w", ErrScambioNonDurevole, radice, err), errVecchio)
	}
	return errVecchio
}

// Corrente dice a quale versione punta current. ErrNessunaCorrente se current non c'è; un errore se non è un
// collegamento simbolico o se non punta esattamente a releases/<versione> (relativo, una versione scritta bene). Non
// controlla che la cartella della versione ci sia.
func Corrente(radice string) (versione.V, error) {
	p := filepath.Join(radice, NomeCorrente)
	st, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return versione.V{}, ErrNessunaCorrente
	case err != nil:
		return versione.V{}, fmt.Errorf("aggiorna: %w", err)
	case st.Mode()&fs.ModeSymlink == 0:
		return versione.V{}, fmt.Errorf("aggiorna: %s non è un collegamento simbolico", p)
	}
	dest, err := os.Readlink(p)
	if err != nil {
		return versione.V{}, fmt.Errorf("aggiorna: %w", err)
	}
	nome, ok := strings.CutPrefix(dest, CartellaReleases+"/")
	pv, valida := analizzaNome(nome)
	if !ok || !valida {
		return versione.V{}, fmt.Errorf("aggiorna: %s punta fuori da %s o a un nome che non è una versione: «%s»",
			NomeCorrente, CartellaReleases, visibile(dest))
	}
	return pv, nil
}

// ErrVersioneCorrente: TogliVersione non toglie la versione a cui punta current.
var ErrVersioneCorrente = errors.New("aggiorna: è la versione corrente: non si toglie")

// rinominaVersioneDaTogliere sposta releases/<v> sul nome temporaneo (un aggancio per i test).
var rinominaVersioneDaTogliere = func(da, a string) error { return rinominaSenzaSostituire(da, a) }

// TogliVersione toglie releases/<versione> installata da un Installa il cui scambio non è mai avvenuto (slice 211b):
// altrimenti MassimoInstallato la conterebbe e ogni versione fino a lei resterebbe «non più nuova». Mai la versione a
// cui punta current (ErrVersioneCorrente; current illeggibile: errore, non si toglie niente), mai un collegamento
// simbolico o un file. Prima la cartella si rinomina, in modo atomico, in releases/<versione>.tmp-<cifre> (un nome di
// PulisciTemporanee: da lì non conta più come versione) con fsync di releases, poi si toglie il contenuto senza mai
// seguire collegamenti (os.RemoveAll); se la rimozione si interrompe, il resto lo toglie PulisciTemporanee.
func TogliVersione(radice, v string) error {
	if _, ok := analizzaNome(v); !ok {
		return rifiuta("«%s» non è una versione valida", visibile(v))
	}
	c, err := Corrente(radice)
	switch {
	case err == nil && c.String() == v:
		return ErrVersioneCorrente
	case err != nil && !errors.Is(err, ErrNessunaCorrente):
		return err
	}
	releases := filepath.Join(radice, CartellaReleases)
	p := filepath.Join(releases, v)
	st, err := os.Lstat(p)
	if err != nil {
		return fmt.Errorf("aggiorna: %w", err)
	}
	if !st.IsDir() {
		return rifiuta("%s/%s non è una cartella: non la tolgo", CartellaReleases, v)
	}
	var caso [8]byte
	if _, err := rand.Read(caso[:]); err != nil {
		return fmt.Errorf("aggiorna: %w", err)
	}
	n := uint64(0)
	for _, b := range caso {
		n = n<<8 | uint64(b)
	}
	tmp := filepath.Join(releases, fmt.Sprintf("%s%s%d", v, suffissoTemporanea, n))
	if err := rinominaVersioneDaTogliere(p, tmp); err != nil {
		return fmt.Errorf("aggiorna: %s/%s non si sposta per toglierla: %w", CartellaReleases, v, err)
	}
	if err := sincronizzaCartella(releases); err != nil {
		return fmt.Errorf("aggiorna: fsync di %s dopo aver tolto %s: %w", CartellaReleases, v, err)
	}
	if err := os.RemoveAll(tmp); err != nil {
		return fmt.Errorf("aggiorna: %s/%s spostata ma non tolta del tutto (la finisce PulisciTemporanee): %w", CartellaReleases, v, err)
	}
	return nil
}
