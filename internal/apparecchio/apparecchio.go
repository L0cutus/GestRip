// Package apparecchio legge la configurazione della macchina, quella che scrive l'installer e che
// servono più comandi: gli indirizzi delle due facce, su cui si costruiscono i link (interna:
// reset, inviti; pubblica: il link cliente /r/ di una busta nuova). È l'equivalente di PHX_HOST e PHX_URL_PORT dello standalone: sta sulla
// macchina, non nel database, quindi non viaggia con il backup (su un'altra macchina l'indirizzo è
// un altro) e un link non si costruisce mai sull'Host della richiesta (ACC-13).
package apparecchio

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/versione"
)

// PercorsoConfigurazione è il file di configurazione dell'apparecchio.
const PercorsoConfigurazione = "/etc/gestrip/apparecchio.conf"

// ComandoRiavvio riavvia gestrip serve sull'apparecchio, che legge il file solo all'avvio. Il
// servizio systemd si chiama gestrip (lo installa l'installer, T5).
const ComandoRiavvio = "sudo systemctl restart gestrip"

const (
	chiaveIndirizzoInterno  = "indirizzo_interno"
	chiaveIndirizzoPubblico = "indirizzo_pubblico"
	chiaveChiavettaBackup   = "backup_chiavetta"
	chiaveCartellaModelli   = "modelli_cartella"
	// Aggiornamenti da internet (slice 213, D-223).
	chiaveCanaleAggiornamenti    = "aggiornamenti_canale"
	chiaveIndirizzoAggiornamenti = "aggiornamenti_indirizzo"
	// ChiaveDemo accende il modo demo, insieme al segno del negozio finto nel database (slice 268, D-263).
	ChiaveDemo = "demo"
	// ChiaveDemoRicambio è ogni quanto la demo si azzera (slice 270, D-267): obbligatoria con «demo = si».
	ChiaveDemoRicambio = "demo_ricambio"
)

// Famiglie dei sidecar dell'IA (PIANO §1.8, slice 111). L'estrazione ha la ricetta fissa (slice 203, D-206): il nome
// del modello, il programma, la porta e la salute facoltativa. La trascrizione (fuori dalla v1) ha ancora la riga
// libera della 111: il programma e gli argomenti, la porta e la salute facoltativa.
const (
	famigliaEstrazione   = "estrazione"
	famigliaTrascrizione = "trascrizione"
)

// SidecarEstrazione è il Nome del sidecar.Comando dell'estrazione in Configurazione.Sidecar: serve lo cerca per
// collegarlo all'assistente (slice 201e-1).
const SidecarEstrazione = famigliaEstrazione

// massimoFile: la configurazione è di poche righe; un file più grande è un errore. Sta sotto il
// limite di una riga di bufio.Scanner, quindi nessuna riga si tronca.
const massimoFile = 16 << 10

// ErrNonConfigurato: l'apparecchio non ha ancora l'indirizzo della faccia interna.
var ErrNonConfigurato = errors.New("indirizzo della faccia interna non configurato")

// ErrFileMancante: il file di configurazione non c'è (slice 292, D-298). Sul PC del negozio è un guasto, perché posa.sh lo crea sempre.
var ErrFileMancante = errors.New("il file con le impostazioni di questo computer non è al suo posto")

// ComeRimetterlo è che cosa fare quando il file manca: mai scriverne uno con una riga sola, che nasconderebbe il guasto.
const ComeRimetterlo = "rimetti la copia che hai messo da parte; se non c'è, vedi deploy/README.md"

// Mancante è ErrFileMancante con il percorso e che cosa fare.
func Mancante(percorso string) error {
	return fmt.Errorf("%w (%s): %s", ErrFileMancante, percorso, ComeRimetterlo)
}

// ComeConfigurare dice quale riga scrivere e in quale file, per chi trova ErrNonConfigurato.
// Senza percorso (-config vuoto) non c'è un file da indicare.
func ComeConfigurare(percorso string) string {
	if percorso == "" {
		return "scrivi «indirizzo_interno = https://host[:porta]» in un file e daglielo con -config"
	}
	return "scrivi «indirizzo_interno = https://host[:porta]» in " + percorso
}

// Configurazione è il contenuto del file dell'apparecchio. Un campo vuoto non è configurato.
type Configurazione struct {
	// Assente dice che il file non c'è: gli altri campi sono vuoti come con un file vuoto, ma sul PC del negozio è un guasto (slice 292,
	// D-298). Senza percorso (-config vuoto) è falso: nessuno ha chiesto un file.
	Assente          bool
	IndirizzoInterno string
	// IndirizzoPubblico è la faccia pubblica (Funnel, porta 443: D-26), su cui si costruisce il
	// link cliente di una busta (Endpoint.url() dello standalone). Decisione del 31/10/2026.
	IndirizzoPubblico string
	// Sidecar sono i sidecar dell'IA da avviare (slice 111), nell'ordine estrazione, trascrizione;
	// vuoto (il default) vuol dire nessun sidecar: GestRip parla solo con i server indicati nelle
	// impostazioni dell'assistente.
	//
	// L'estrazione ha la ricetta fissa (slice 203, D-206): il nome di una voce del catalogo dei modelli
	// (internal/modelli, quello dentro il binario), llama-server e la porta; gli argomenti li compone
	// GestRip (ArgomentiEstrazione) e il modello si verifica prima di ogni avvio:
	//
	//	sidecar_estrazione_modello = NOME
	//	sidecar_estrazione_programma = /opt/gestrip/current/llama-server
	//	sidecar_estrazione_porta = 27301
	//	sidecar_estrazione_salute = /health   (facoltativa, di default /health)
	//	modelli_cartella = /var/lib/gestrip-models   (facoltativa, questo è il default)
	//
	// La trascrizione ha la riga libera della 111 (programma e argomenti separati da spazi, niente
	// virgolette; {porta} diventa la porta):
	//
	//	sidecar_trascrizione = /percorso/assoluto/server {porta}
	//	sidecar_trascrizione_porta = 27302
	//
	// Le porte stanno fuori dall'intervallo effimero del sistema. Il figlio non riceve l'ambiente di
	// GestRip.
	Sidecar []sidecar.Comando
	// ModelloEstrazione è il nome della voce del catalogo della ricetta dell'estrazione (sidecar_estrazione_modello),
	// quello che l'assistente mette nelle richieste all'AI del negozio (slice 201e-1); vuoto senza il sidecar
	// dell'estrazione (e con Regole.SoloForma, come Sidecar).
	ModelloEstrazione string
	// ProgrammaEstrazioneAssente dice che alla lettura il programma dell'estrazione non c'era sul disco (slice 260,
	// D-255). Il sidecar resta in Sidecar, uguale: il supervisore lo tiene «giù» e il testo
	// del dettato non va all'AI esterna per l'estrazione (l'audio e il trascrittore sono un'altra strada: D-199, D-221).
	// Sempre falso con Regole.SoloForma, che il disco non lo guarda.
	ProgrammaEstrazioneAssente bool
	// CartellaModelli è la riga modelli_cartella (vuota se manca: allora vale modelli.CartellaDiDefault).
	CartellaModelli string
	// ChiavettaBackup è il punto di montaggio della chiavetta dei backup notturni (slice 124): un percorso
	// assoluto, già pulito, non la radice. Lo scrive l'installer (T5.4), che decide come si monta la
	// chiavetta: sta sulla macchina e non nel database, quindi non viaggia con il backup e una copia
	// ripristinata su un'altra macchina non scrive sulla chiavetta di quella vecchia. Vuoto: backup notturno
	// non configurato.
	//
	//	backup_chiavetta = /media/gestrip-backup
	ChiavettaBackup string
	// CanaleAggiornamenti è la riga aggiornamenti_canale (slice 213, D-223): «stabile» o «beta», "" se manca (allora
	// vale stabile: lo dice Canale). Una proprietà della macchina, come la chiavetta: non viaggia con il backup.
	//
	//	aggiornamenti_canale = stabile
	CanaleAggiornamenti string
	// IndirizzoAggiornamenti è la riga aggiornamenti_indirizzo: la radice https del server degli aggiornamenti, senza
	// barra finale (l'indice di un canale sta in <indirizzo>/<canale>/indice.json). Nessun valore predefinito: vuoto
	// vuol dire controllo spento e nessuna connessione.
	//
	//	aggiornamenti_indirizzo = https://host[:porta][/percorso]
	IndirizzoAggiornamenti string
	// Demo è la riga «demo = si» (slice 268, D-263), metà dell'accensione del modo demo: l'altra metà è il segno del
	// negozio finto nel database (db.SegnoNegozioFinto). Con una sola delle due serve non parte. Sul PC del negozio la
	// riga non c'è.
	//
	//	demo = si
	Demo bool
	// DemoRicambio è la riga demo_ricambio (slice 270, D-267), 0 se manca: l'unica fonte della durata fra un azzeramento
	// e l'altro. La leggono lo strumento demo-ricambio, che azzera, e i testi della demo, che lo promettono. La lettura
	// non la pretende con Demo: lo fa serve, che così resta nel modo demo anche per il rifiuto.
	//
	//	demo_ricambio = 2h
	DemoRicambio time.Duration
}

// Canale è il canale degli aggiornamenti della macchina: quello della riga aggiornamenti_canale, stabile se manca.
func (c Configurazione) Canale() string {
	if c.CanaleAggiornamenti == "" {
		return versione.CanaleStabile
	}
	return c.CanaleAggiornamenti
}

// Leggi legge il file di configurazione: righe «chiave = valore», righe vuote e commenti con #.
// Un file che manca è una configurazione vuota con Assente; una chiave sconosciuta o ripetuta, una riga
// senza «=» o un indirizzo sbagliato sono errori, mai un link.
//
// Dalla slice 200 il file non si legge se il gruppo o gli altri possono scriverlo, se è un link o se non è un file
// regolare (leggiFile): come i segreti (segreti.LeggiFile), solo che leggerlo può chiunque.
//
// Chi fa quali controlli (slice 203): Leggi, e LeggiCon con Regole senza SoloForma (serve, il banco), controlla tutto:
// la forma di ogni riga, il programma dell'estrazione sul disco (file regolare eseguibile; se manca del tutto non è un
// errore ma ProgrammaEstrazioneAssente, slice 260), il nome del modello nel
// catalogo incorporato e le porte fuori dall'intervallo effimero letto da /proc. Con Regole.SoloForma (IndirizzoInterno
// per i comandi dei link della console, CartellaModelli per «gestrip modelli») si controlla solo la forma: niente
// disco, /proc o catalogo, e Sidecar resta vuoto, perché quei comandi non avviano sidecar e non devono fallire per
// la macchina. La verifica del modello non si fa mai qui: la fa il supervisore prima di ogni avvio.
func Leggi(percorso string) (Configurazione, error) { return LeggiCon(percorso, Regole{}) }

// LeggiCon è Leggi con le regole date (il catalogo dei modelli e l'intervallo effimero, che i test cambiano, e
// SoloForma).
func LeggiCon(percorso string, regole Regole) (Configurazione, error) {
	c, err := leggiConSidecar(percorso, regole)
	if err == nil && regole.SoloForma {
		c.Sidecar, c.ModelloEstrazione = nil, ""
	}
	return c, err
}

// leggiConSidecar è LeggiCon senza togliere i sidecar con SoloForma: LeggiPerIlCandidato (slice 205) ne vuole le porte
// e il programma dell'estrazione, letti nella sola forma.
func leggiConSidecar(percorso string, regole Regole) (Configurazione, error) {
	var c Configurazione
	b, err := leggiFile(percorso)
	if errors.Is(err, fs.ErrNotExist) {
		c.Assente = percorso != ""
		return c, nil
	}
	if err != nil {
		return c, err
	}
	viste := map[string]bool{}
	var trascrizione *sidecar.Comando
	var estrazione estrazioneLetta
	sc := bufio.NewScanner(bytes.NewReader(b))
	for n := 1; sc.Scan(); n++ {
		riga := strings.TrimSpace(sc.Text())
		if riga == "" || strings.HasPrefix(riga, "#") {
			continue
		}
		k, v, ok := strings.Cut(riga, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || viste[k] {
			return Configurazione{}, fmt.Errorf("%s, riga %d: serve «chiave = valore», una volta per chiave", percorso, n)
		}
		viste[k] = true
		switch k {
		case chiaveIndirizzoInterno:
			s, err := ControllaIndirizzo(v)
			if err != nil {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %w", percorso, n, err)
			}
			c.IndirizzoInterno = s
		case chiaveIndirizzoPubblico:
			s, err := controlla(v, "pubblica")
			if err != nil {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %w", percorso, n, err)
			}
			c.IndirizzoPubblico = s
		case chiaveChiavettaBackup:
			if !filepath.IsAbs(v) || filepath.Clean(v) != v || v == "/" {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %s vuole il percorso assoluto del punto di montaggio, "+
					"senza barra finale, non la radice", percorso, n, k)
			}
			c.ChiavettaBackup = v
		case chiaveCartellaModelli:
			if !filepath.IsAbs(v) || filepath.Clean(v) != v || v == "/" {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %s vuole il percorso assoluto della cartella dei modelli, "+
					"senza barra finale, non la radice", percorso, n, k)
			}
			c.CartellaModelli = v
		case chiaveCanaleAggiornamenti:
			if v != versione.CanaleStabile && v != versione.CanaleBeta {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %s vuole «%s» o «%s», non %q", percorso, n, k,
					versione.CanaleStabile, versione.CanaleBeta, v)
			}
			c.CanaleAggiornamenti = v
		case chiaveIndirizzoAggiornamenti:
			s, err := ControllaIndirizzoAggiornamenti(v)
			if err != nil {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %w", percorso, n, err)
			}
			c.IndirizzoAggiornamenti = s
		case ChiaveDemo:
			if v != "si" && v != "no" {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %s vuole «si» o «no» (senza accento), non %q", percorso, n, k, v)
			}
			c.Demo = v == "si"
		case ChiaveDemoRicambio:
			ore, ok := strings.CutSuffix(v, "h")
			o, err := strconv.Atoi(ore)
			if !ok || err != nil || o < 1 || o > 24 || strconv.Itoa(o) != ore {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %s vuole ore intere da 1h a 24h, non %q", percorso, n, k, v)
			}
			c.DemoRicambio = time.Duration(o) * time.Hour
		default:
			f, campo, ok := chiaveSidecar(k)
			if !ok {
				return Configurazione{}, fmt.Errorf("%s, riga %d: chiave sconosciuta %q", percorso, n, k)
			}
			var err error
			if f == famigliaEstrazione {
				err = leggiEstrazione(&estrazione, campo, v, regole.SoloForma)
			} else {
				if trascrizione == nil {
					trascrizione = &sidecar.Comando{Nome: f}
				}
				err = leggiSidecar(trascrizione, campo, v)
			}
			if err != nil {
				return Configurazione{}, fmt.Errorf("%s, riga %d: %s: %w", percorso, n, k, err)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return c, err
	}
	if estrazione.viste {
		s, err := ricettaEstrazione(estrazione, c.CartellaModelli, regole)
		if err != nil {
			return Configurazione{}, fmt.Errorf("%s: %w", percorso, err)
		}
		c.Sidecar = append(c.Sidecar, s)
		c.ModelloEstrazione = estrazione.modello
		c.ProgrammaEstrazioneAssente = estrazione.programmaAssente
	}
	if s := trascrizione; s != nil {
		f := famigliaTrascrizione
		if s.Programma == "" || s.Porta == 0 {
			return Configurazione{}, fmt.Errorf("%s: il sidecar %s vuole sia «sidecar_%s» sia «sidecar_%s_porta»", percorso, f, f, f)
		}
		c.Sidecar = append(c.Sidecar, *s)
	}
	var effimere *Intervallo
	for i, s := range c.Sidecar {
		if err := s.Controlla(); err != nil {
			return Configurazione{}, fmt.Errorf("%s: %w", percorso, err)
		}
		// Una porta effimera può andare a una connessione in uscita prima che il figlio la apra (revisione della 111, M1).
		if effimere == nil && !regole.SoloForma {
			e := regole.effimere()
			effimere = &e
		}
		// s.Controlla ha già rifiutato le porte sotto sidecar.PortaMinima, quindi lo 0 qui non arriva.
		if effimere != nil && ControllaFuoriDalleEffimere(s.Porta, *effimere) != nil {
			return Configurazione{}, fmt.Errorf("%s: la porta %d del sidecar %s %s", percorso, s.Porta, s.Nome, fuoriDalleEffimere(*effimere))
		}
		for _, altro := range c.Sidecar[:i] {
			if altro.Porta == s.Porta {
				return Configurazione{}, fmt.Errorf("%s: i sidecar %s e %s non possono avere la stessa porta", percorso, altro.Nome, s.Nome)
			}
		}
	}
	return c, nil
}

// ricettaEstrazione compone il sidecar dell'estrazione dalle righe lette: le tre righe obbligatorie, il nome nel
// catalogo (incorporato, quindi noto già qui: un nome sbagliato ferma l'avvio invece di riprovare per sempre).
func ricettaEstrazione(e estrazioneLetta, cartella string, regole Regole) (sidecar.Comando, error) {
	var mancano []string
	for _, r := range []struct {
		chiave string
		vuota  bool
	}{{"modello", e.modello == ""}, {"programma", e.programma == ""}, {"porta", e.porta == 0}} {
		if r.vuota {
			mancano = append(mancano, "«sidecar_estrazione_"+r.chiave+"»")
		}
	}
	if len(mancano) > 0 {
		return sidecar.Comando{}, fmt.Errorf("il sidecar estrazione vuole «sidecar_estrazione_modello», «sidecar_estrazione_programma» "+
			"e «sidecar_estrazione_porta»: manca %s", strings.Join(mancano, ", "))
	}
	if cartella == "" {
		cartella = modelli.CartellaDiDefault
	}
	if regole.SoloForma { // solo per i controlli di forma del Comando, poi si butta
		return comandoEstrazione(e, modelli.Voce{File: "modello"}, cartella), nil
	}
	cat, err := regole.catalogo()
	if err != nil {
		return sidecar.Comando{}, err
	}
	v, ok := cat.Cerca(e.modello)
	if !ok {
		if len(cat.Modelli) == 0 {
			return sidecar.Comando{}, fmt.Errorf("sidecar_estrazione_modello: il modello «%s» non c'è: il catalogo di questo GestRip è vuoto", e.modello)
		}
		return sidecar.Comando{}, fmt.Errorf("sidecar_estrazione_modello: il modello «%s» non è nel catalogo di questo GestRip "+
			"(«gestrip modelli elenco» dice quelli che ci sono)", e.modello)
	}
	return comandoEstrazione(e, v, cartella), nil
}

// leggiFile legge il file della configurazione con le regole di segreti.LeggiFile che servono qui (slice 200): il file
// stesso, regolare (aperto senza seguire un link e senza restare appeso su una FIFO: aperturaFile), che il gruppo e
// gli altri non possono scrivere (chi lo cambia sceglie gli indirizzi dei link e i programmi dei sidecar), al più
// massimoFile byte. Leggibile da tutti va bene: non contiene segreti. Un file che manca dà fs.ErrNotExist.
func leggiFile(percorso string) ([]byte, error) {
	f, err := os.OpenFile(percorso, os.O_RDONLY|aperturaFile, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if errors.Is(err, erroreLink) { // O_NOFOLLOW su un link
		return nil, fmt.Errorf("%s: non si apre: deve essere il file stesso, non un link", percorso)
	}
	if err != nil {
		return nil, err // l'errore vero, con il percorso (permesso negato, …)
	}
	defer func() { _ = f.Close() }() // in sola lettura: la chiusura non perde niente
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	switch {
	case !st.Mode().IsRegular():
		return nil, fmt.Errorf("%s: deve essere un file regolare", percorso)
	case st.Mode().Perm()&0o022 != 0:
		return nil, fmt.Errorf("%s: il gruppo o gli altri possono scriverlo (permessi %04o): toglilo con «sudo chmod go-w %s» "+
			"(vanno bene 0644 o 0600)", percorso, st.Mode().Perm(), percorso)
	case st.Size() > massimoFile:
		return nil, fmt.Errorf("%s: file troppo grande", percorso)
	}
	b, err := io.ReadAll(io.LimitReader(f, massimoFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > massimoFile {
		return nil, fmt.Errorf("%s: file troppo grande", percorso)
	}
	return b, nil
}

// chiaveSidecar riconosce sidecar_estrazione[_modello|_programma|_porta|_salute] e
// sidecar_trascrizione[_porta|_salute].
func chiaveSidecar(k string) (famiglia, campo string, ok bool) {
	const e, t = "sidecar_" + famigliaEstrazione, "sidecar_" + famigliaTrascrizione
	switch k {
	case e:
		return famigliaEstrazione, "comando", true
	case e + "_modello":
		return famigliaEstrazione, "modello", true
	case e + "_programma":
		return famigliaEstrazione, "programma", true
	case e + "_porta":
		return famigliaEstrazione, "porta", true
	case e + "_salute":
		return famigliaEstrazione, "salute", true
	case t:
		return famigliaTrascrizione, "comando", true
	case t + "_porta":
		return famigliaTrascrizione, "porta", true
	case t + "_salute":
		return famigliaTrascrizione, "salute", true
	}
	return "", "", false
}

// leggiEstrazione mette il valore v nel campo della ricetta dell'estrazione. La vecchia riga libera della 111 si
// rifiuta: gli argomenti ora li compone GestRip.
// Con soloForma del programma si guarda solo che il percorso sia assoluto. Un programma che non c'è non è un rifiuto
// (slice 260, D-255): si segna, e il sidecar resta configurato.
func leggiEstrazione(e *estrazioneLetta, campo, v string, soloForma bool) error {
	e.viste = true
	switch campo {
	case "comando":
		return errors.New("la riga con il comando libero non si usa più (slice 203): scrivi «sidecar_estrazione_modello = NOME» " +
			"(un modello del catalogo) e «sidecar_estrazione_programma = /percorso/assoluto/llama-server»; gli argomenti li compone GestRip")
	case "modello":
		if v == "" {
			return errors.New("serve il nome di un modello del catalogo")
		}
		e.modello = v
	case "programma":
		if soloForma && !filepath.IsAbs(v) {
			return errors.New("serve il percorso assoluto del programma (llama-server)")
		}
		if !soloForma {
			err := controllaProgramma(v)
			if err != nil && !errors.Is(err, errProgrammaAssente) {
				return err
			}
			e.programmaAssente = err != nil
		}
		e.programma = v
	case "porta":
		var s sidecar.Comando
		if err := leggiSidecar(&s, campo, v); err != nil {
			return err
		}
		e.porta = s.Porta
	case "salute":
		if v == "" {
			return errors.New("il percorso di salute non può essere vuoto")
		}
		e.salute = v
	}
	return nil
}

// leggiSidecar mette il valore v nel campo del sidecar s.
func leggiSidecar(s *sidecar.Comando, campo, v string) error {
	switch campo {
	case "comando":
		parti := strings.Fields(v)
		if len(parti) == 0 || !filepath.IsAbs(parti[0]) {
			return errors.New("serve il percorso assoluto del programma, poi gli argomenti")
		}
		s.Programma, s.Argomenti = parti[0], parti[1:]
	case "porta":
		n, err := strconv.Atoi(v)
		if err != nil || n < sidecar.PortaMinima || n > 65535 {
			return fmt.Errorf("la porta deve essere un numero fra %d e 65535", sidecar.PortaMinima)
		}
		s.Porta = n
	case "salute":
		if v == "" {
			return errors.New("il percorso di salute non può essere vuoto")
		}
		s.Salute = v
	}
	return nil
}

// IndirizzoInterno dà l'indirizzo della faccia interna dal file; ErrNonConfigurato se manca la riga, ErrFileMancante se manca il file. Legge con SoloForma:
// i comandi dei link non avviano sidecar.
func IndirizzoInterno(percorso string) (string, error) {
	c, err := LeggiCon(percorso, Regole{SoloForma: true})
	if err != nil {
		return "", err
	}
	if c.Assente {
		return "", Mancante(percorso)
	}
	if c.IndirizzoInterno == "" {
		return "", ErrNonConfigurato
	}
	return c.IndirizzoInterno, nil
}

// CartellaModelli è la cartella dei modelli del file dell'apparecchio (modelli_cartella), o modelli.CartellaDiDefault
// se la riga o il file mancano. Legge con SoloForma, per «gestrip modelli» (slice 203).
func CartellaModelli(percorso string) (string, error) {
	c, err := LeggiCon(percorso, Regole{SoloForma: true})
	if err != nil {
		return "", err
	}
	if c.CartellaModelli == "" {
		return modelli.CartellaDiDefault, nil
	}
	return c.CartellaModelli, nil
}

var reNomeHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// ControllaIndirizzo controlla l'indirizzo della faccia interna e lo dà nella forma dei link:
// https, un nome di host valido (o un indirizzo IP), al più una porta da 1 a 65535, niente altro;
// senza barra finale e senza la porta 443, come lo standalone. Dove punti lo decide il titolare,
// che configura l'apparecchio.
func ControllaIndirizzo(s string) (string, error) { return controlla(s, "interna") }

// reSegmentoAggiornamenti è un pezzo del percorso dell'indirizzo degli aggiornamenti: niente «.» o «..», niente
// codifiche %, niente caratteri che cambiano senso in un URL.
var reSegmentoAggiornamenti = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,63}$`)

// ControllaIndirizzoAggiornamenti controlla la radice del server degli aggiornamenti (slice 213): https, un host (nome
// o IP), la porta facoltativa, un percorso facoltativo di pezzi semplici; niente utente, domanda o frammento. Dà
// l'indirizzo senza barra finale.
func ControllaIndirizzoAggiornamenti(s string) (string, error) {
	sbagliato := errors.New("aggiornamenti_indirizzo deve essere https://host[:porta][/percorso], senza utente, «?» o «#»")
	s = strings.TrimSuffix(s, "/")
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.RawPath != "" || strings.ContainsAny(s, "?#%\\") {
		return "", sbagliato
	}
	radice, err := controlla("https://"+u.Host, "degli aggiornamenti")
	if err != nil {
		return "", sbagliato
	}
	if u.Path == "" {
		return radice, nil
	}
	for _, pezzo := range strings.Split(strings.TrimPrefix(u.Path, "/"), "/") {
		if !reSegmentoAggiornamenti.MatchString(pezzo) {
			return "", sbagliato
		}
	}
	return radice + u.Path, nil
}

// controlla è ControllaIndirizzo per una faccia: l'errore la nomina.
func controlla(s, faccia string) (string, error) {
	sbagliato := errors.New("l'indirizzo della faccia " + faccia + " deve essere https://host[:porta]")
	u, err := url.Parse(strings.TrimSuffix(s, "/"))
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil || u.Path != "" || u.RawQuery != "" ||
		u.Fragment != "" || strings.ContainsAny(s, "?#") {
		return "", sbagliato
	}
	host, porta := u.Hostname(), u.Port()
	if _, e := netip.ParseAddr(host); e != nil && !reNomeHost.MatchString(strings.ToLower(host)) {
		return "", sbagliato
	}
	if strings.HasSuffix(u.Host, ":") {
		return "", sbagliato
	}
	if porta == "" {
		return "https://" + u.Host, nil
	}
	n, err := strconv.Atoi(porta)
	if err != nil || n < 1 || n > 65535 {
		return "", sbagliato
	}
	if n == 443 {
		if strings.Contains(host, ":") {
			return "https://[" + host + "]", nil
		}
		return "https://" + host, nil
	}
	return "https://" + net.JoinHostPort(host, strconv.Itoa(n)), nil
}
