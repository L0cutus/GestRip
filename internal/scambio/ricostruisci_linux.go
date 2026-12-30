//go:build linux

package scambio

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// L'uscita per uno stato.json rovinato (slice 289a, voce 73, D-292). La usa il tecnico, da root e a servizi fermi. Il file rovinato si
// mette da parte e se ne scrive uno nuovo con quello che si sa da altre fonti: registro dell'aiutante, giornale, versioni installate.
//
// L'ordine conta. Prima il registro rotto, poi lo stato, poi lo stato nuovo: dopo uno spegnimento in qualunque punto il comando si
// rilancia, perché il file messo da parte accanto dice che uno stato c'era.

// unitàDaFermare sono quelle del punto 1 della procedura in deploy/README.md.
var unitàDaFermare = []string{NomeServizio, NomeAiutante, "gestrip-scambio.path", "gestrip-notte.timer", "gestrip-notte.service"}

// segnoRovinato sta fra il nome del file messo da parte e la data.
const segnoRovinato = ".rovinato-"

// NonSiSaDeiDati è l'avviso prima della conferma quando nessuno dice com'è finita l'ultima operazione.
const NonSiSaDeiDati = "non posso sapere se i dati erano in movimento: controlla quale database è al suo posto"

// RicostruisciStato è `gestrip ricostruisci-stato` con i percorsi della macchina.
func RicostruisciStato(ctx context.Context, programma string, o OpzioniRicostruisci, out io.Writer) error {
	a, err := ambienteVero(programma)
	if err != nil {
		return err
	}
	return a.ricostruisci(ctx, o, out)
}

// gruppoDaParte è un gruppo di dati messi da parte: nome è relativo alla cartella dei dati.
type gruppoDaParte struct {
	nome   string
	id     string // dell'operazione
	quando time.Time
	byte   int64
}

// ricostruzione è quello che si è trovato e che si scriverebbe.
type ricostruzione struct {
	perché        string // com'è lo stato di adesso
	statoManca    bool
	registroRotto bool
	corrente      string
	massimo       string
	massimoRotto  string // letto nel file rovinato
	id, daDove    string
	giornale      string // l'ultima operazione, in parole
	datiIncerti   bool
	finite        map[string]bool // le operazioni di cui il giornale dice la fine
	gruppi        []gruppoDaParte
	scelto        string
}

func (a *ambiente) ricostruisci(ctx context.Context, o OpzioniRicostruisci, out io.Writer) error {
	if !a.èRoot() {
		return ErrNonRoot
	}
	attive, err := a.unitàAttive(ctx)
	if err != nil {
		return fmt.Errorf("non riesco a sapere se GestRip è fermo (%w): non ho fatto niente", err)
	}
	if len(attive) > 0 {
		return fmt.Errorf("prima va fermato tutto, come al punto 1 della procedura in deploy/README.md. Adesso è attivo: %s. Non ho fatto niente",
			strings.Join(attive, ", "))
	}
	libera, senzaLucchetto, err := a.lucchettiPerRicostruire()
	if err != nil {
		return err
	}
	defer libera()
	r, err := a.guardaPerRicostruire(ctx, o)
	if err != nil {
		return err
	}
	if o.Conferma && senzaLucchetto { // un rifiuto non lascia file: il lucchetto che manca si crea solo adesso, e si riguarda
		liberaMio, err := a.prendiLucchetto()
		if err != nil {
			return fmt.Errorf("%w. Non ho fatto niente", err)
		}
		defer liberaMio()
		if r, err = a.guardaPerRicostruire(ctx, o); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(out, a.racconta(r, o)); err != nil || !o.Conferma {
		return err
	}
	return a.scriviRicostruito(r, out)
}

// lucchettiPerRicostruire prende i lucchetti dell'aiutante, del giornale, dell'aggiornamento e di serve, senza creare file: uno che manca
// non lo tiene nessuno. senzaLucchetto: manca quello dell'aiutante.
func (a *ambiente) lucchettiPerRicostruire() (libera func(), senzaLucchetto bool, err error) {
	var presi []func()
	libera = func() {
		for _, f := range slices.Backward(presi) {
			f()
		}
	}
	prova := func(chi string, prendi func() (func(), error)) error {
		f, err := prendi()
		switch {
		case err == nil:
			presi = append(presi, f)
			return nil
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case errors.Is(err, ErrOccupato) || errors.Is(err, giornale.ErrOccupato):
			return fmt.Errorf("%s sta ancora lavorando: aspetta che finisca. Non ho fatto niente", chi)
		}
		return fmt.Errorf("%w. Non ho fatto niente", err)
	}
	_, errL := os.Lstat(filepath.Join(a.cartellaStato, NomeLucchetto))
	if senzaLucchetto = errors.Is(errL, fs.ErrNotExist); !senzaLucchetto {
		err = prova("l'aiutante dello scambio", a.prendiLucchetto)
	}
	if err == nil {
		err = prova("un'operazione di GestRip (aggiornamento, ripristino, backup…)", func() (func(), error) {
			l, err := giornale.TieniOperazioni(a.cartellaDati)
			return func() { _ = l.Rilascia() }, err
		})
	}
	if err == nil {
		err = prova("un aggiornamento", func() (func(), error) {
			l, err := giornale.TieniAggiornamento(a.cartellaDati)
			return func() { _ = l.Rilascia() }, err
		})
	}
	if err == nil {
		err = prova("un «gestrip serve» avviato a mano", func() (func(), error) {
			l, err := giornale.EscludiServe(a.cartellaDati)
			return func() { _ = l.Rilascia() }, err
		})
	}
	if err != nil {
		libera()
		return nil, false, err
	}
	return libera, senzaLucchetto, nil
}

// guardaPerRicostruire fa tutti i controlli e raccoglie quello che serve, senza scrivere niente. Ogni rifiuto dice come se ne esce.
func (a *ambiente) guardaPerRicostruire(ctx context.Context, o OpzioniRicostruisci) (*ricostruzione, error) {
	r := &ricostruzione{}
	installate, err := aggiorna.MassimoInstallato(a.radice, filepath.Join(a.radice, "non-c-è")) // solo releases: lo stato è quello rotto
	if err != nil {
		return nil, fmt.Errorf("%w. Non ho fatto niente", err)
	}
	utente, err := a.utenteDelServizio()
	if err != nil {
		return nil, fmt.Errorf("non so chi è l'utente del servizio (%w): la cartella %s la crea la posa. Non ho fatto niente", err, a.cartellaRichiesta)
	}
	rotto, err := a.comeStaLoStato(ctx, r, installate, utente)
	if err != nil {
		return nil, err
	}

	if err := a.richiestaRimasta(); err != nil {
		return nil, err
	}

	let := giornale.Leggi(a.cartellaDati)
	if let.Stato == giornale.InCorso {
		let.Stato = giornale.Interrotta // il lucchetto è il nostro
	}
	if let.Stato.Fermo() {
		return nil, fmt.Errorf("il giornale delle operazioni ferma GestRip («%s»): prima si controlla quale database è al suo posto e si "+
			"risolve («gestrip giornale stato» dice come), poi si rilancia questo comando. Non ho fatto niente", let.Stato)
	}

	c, err := aggiorna.Corrente(a.radice)
	if err == nil { // lo lancia come utente del servizio: è quello che dovrà partire
		err = a.versione.Controlla(ctx, binarioDi(a.radice, c.String()), c.String(), "", utente)
	}
	if err != nil {
		return nil, fmt.Errorf("%s non porta a una versione che funziona (%w): va rimessa a posto quella, si chiama chi segue lo sviluppo. Non ho fatto niente",
			filepath.Join(a.radice, aggiorna.NomeCorrente), err)
	}
	r.corrente = c.String()

	// Il giornale non conta per il massimo: lo scrive l'utente del servizio.
	pavimento := aggiorna.PiùAlta(installate, r.corrente)
	r.massimoRotto = aggiorna.MassimoNelRovinato(rotto)
	// Anche quelli già messi da parte, e sempre: un rilancio dopo uno spegnimento deve dare lo stesso massimo che si è confermato.
	for _, n := range a.giàMessiDaParte(filepath.Base(a.fileStato)) {
		r.massimoRotto = aggiorna.PiùAlta(r.massimoRotto, aggiorna.MassimoNelRovinato(leggiQuelloCheSiPuò(filepath.Join(a.cartellaStato, n))))
	}
	r.massimo = aggiorna.PiùAlta(pavimento, r.massimoRotto)
	if o.Massimo != "" {
		if !aggiorna.VersioneScritta(o.Massimo) {
			return nil, fmt.Errorf("-massimo %q non è una versione. Non ho fatto niente", o.Massimo)
		}
		if aggiorna.PiùAlta(pavimento, o.Massimo) != o.Massimo {
			return nil, fmt.Errorf("-massimo %s è più basso della versione %s, che è installata. Non ho fatto niente", o.Massimo, pavimento)
		}
		r.massimo = o.Massimo
	}

	if err := a.ultimaOperazione(r, let); err != nil {
		return nil, err
	}
	if r.gruppi, err = a.gruppiDaParte(); err != nil {
		return nil, fmt.Errorf("dati messi da parte: %w. Non ho fatto niente", err)
	}
	if r.statoManca && len(r.gruppi) == 0 && !r.registroRotto && r.daDove == "" && r.giornale == "" &&
		len(a.giàMessiDaParte(filepath.Base(a.fileStato), NomeRegistro)) == 0 {
		return nil, fmt.Errorf("%w: %s non c'è, e né il registro dell'aiutante né il giornale parlano di un aggiornamento. Non è mai servito",
			ErrNienteDaRicostruire, a.fileStato)
	}
	if r.id == "" {
		b := make([]byte, aggiorna.LunghezzaId/2)
		_, _ = rand.Read(b) // crypto/rand.Read non fallisce
		r.id, r.daDove = hex.EncodeToString(b), "inventato adesso: non l'ho trovato da nessuna parte"
	}

	// Dati messi da parte da un'operazione di cui non si sa la fine: quella può essersi fermata a metà.
	for _, g := range r.gruppi {
		r.datiIncerti = r.datiIncerti || !r.finite[g.id]
	}
	return r, r.scegli(o.DatiDaParte)
}

// utenteDelServizio è il proprietario della cartella delle richieste, come per l'aiutante.
func (a *ambiente) utenteDelServizio() (Utente, error) {
	dfd, err := apriCartellaRichiesta(a.cartellaRichiesta)
	if err != nil {
		return Utente{}, err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	return a.utenteDellaCartella(dfd)
}

// comeStaLoStato decide se lo stato è da ricostruire e ne dà i byte, per quello che si legge. installate è la più alta in releases.
func (a *ambiente) comeStaLoStato(ctx context.Context, r *ricostruzione, installate string, u Utente) ([]byte, error) {
	s, presente, err := aggiorna.LeggiStato(a.fileStato)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return nil, fmt.Errorf("%w. È un problema di permessi, il file può essere buono: si rimettono quelli e si riprova. Non ho fatto niente", err)
	case errors.Is(err, aggiorna.ErrStatoCambiato):
		return nil, fmt.Errorf("%w. Qualcuno lo sta scrivendo: controlla che sia tutto fermo. Non ho fatto niente", err)
	case err == nil && presente:
		if fi, err := os.Lstat(a.fileStato); err == nil && fi.Mode().Perm()&0o004 == 0 {
			return nil, fmt.Errorf("%w: il file è buono, ma GestRip non lo può leggere. Si rimettono i permessi: chmod 0644 %s", ErrNienteDaRicostruire, a.fileStato)
		}
		if strings.HasPrefix(s.UltimoScambio.Messaggio, aggiorna.InizioStatoRicostruito) {
			return nil, ErrGiàRicostruito
		}
		return nil, fmt.Errorf("%w: %s si legge", ErrNienteDaRicostruire, a.fileStato)
	case err == nil:
		r.statoManca, r.perché = true, "non c'è più"
		return nil, nil
	}
	r.perché = strings.TrimPrefix(err.Error(), aggiorna.ErrStatoIlleggibile.Error()+": ")
	b := leggiQuelloCheSiPuò(a.fileStato)
	if aggiorna.StatoDiAltraVersione(b) {
		// Un solo bit rovinato può dare lo stesso quadro: conta solo se una versione più nuova di questo programma c'è ancora, e funziona.
		alta := installate
		if alta != "" && alta != a.programma && aggiorna.PiùAlta(alta, a.programma) == alta {
			err := a.versione.Controlla(ctx, binarioDi(a.radice, alta), alta, "", u)
			switch {
			case err == nil:
				return nil, fmt.Errorf("lo stato sembra buono, ma scritto da una versione più nuova di questa (%s): va usato il comando di quella, "+
					"per esempio %s %s. Non ho fatto niente", a.programma, binarioDi(a.radice, alta), ComandoRicostruisci)
			case errors.Is(err, ErrTempoVersione) || ctx.Err() != nil: // lenta non vuol dire guasta: lo stato può essere suo
				return nil, fmt.Errorf("lo stato può essere di una versione più nuova, la %s, che non ha risposto in tempo (%w): si riprova fra poco. "+
					"Se succede ancora si chiama chi segue lo sviluppo. Non ho fatto niente", alta, err)
			}
		}
	}
	return b, nil
}

// leggiQuelloCheSiPuò dà l'inizio di un file rovinato, anche se il disco a un certo punto non risponde. Mai un collegamento o un file speciale.
func leggiQuelloCheSiPuò(file string) []byte {
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }() // solo lettura
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(f, aggiorna.DimensioneMassimaStato)) // vale quello che si è letto
	return b
}

// richiestaRimasta rifiuta con una richiesta di scambio ancora lì: riaccendendo la path l'aiutante la prenderebbe.
func (a *ambiente) richiestaRimasta() error {
	file := filepath.Join(a.cartellaRichiesta, NomeRichiesta)
	_, err := os.Lstat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("non so se c'è una richiesta di scambio (%w). Non ho fatto niente", err)
	}
	return fmt.Errorf("c'è ancora una richiesta di scambio, che a servizi fermi non aspetta più nessuno. Si sposta fuori dalla cartella "+
		"guardata dall'aiutante, poi si rilancia questo comando:\n    mv -nT %s %s\nNon ho fatto niente", file,
		filepath.Join(a.cartellaStato, NomeRichiesta+".da-parte-"+a.adesso().UTC().Format(FormatoTimbroMessiDaParte)))
}

// ultimaOperazione cerca l'id dell'ultima operazione e com'è finita. Il registro lo scrive root e vale di più; il giornale dice l'esito.
// Se nessuno dice com'è finita proprio quella, i dati potevano essere in movimento.
func (a *ambiente) ultimaOperazione(r *ricostruzione, let giornale.Lettura) error {
	reg, err := leggiRegistro(filepath.Join(a.cartellaStato, NomeRegistro))
	switch {
	case err == nil:
		r.id, r.daDove = reg.Id, "preso dal registro dell'aiutante"
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("il registro dell'aiutante %s: %w. Non ho fatto niente", NomeRegistro, err)
	case !errors.Is(err, fs.ErrNotExist):
		r.registroRotto = true
	}
	regs, errS := giornale.Storico(a.cartellaDati)
	if errS != nil {
		regs = nil // uno storico rotto non ferma: vale come un giornale che non dice niente
	}
	if let.Reg != nil {
		regs = append([]giornale.Registrazione{*let.Reg}, regs...)
	}
	r.finite = map[string]bool{}
	for _, g := range regs {
		if g.Esito == giornale.EsitoRiuscita || g.Esito == giornale.EsitoFallitaConRitorno || (g.Id != "" && risoltaAMano(a.cartellaDati, g.Id) == nil) {
			r.finite[g.Id] = true
		}
	}
	// Senza il registro l'ultima è quella del giornale di adesso. Se manca, o rimanda a uno storico che non c'è, lo storico può parlare solo
	// di operazioni più vecchie.
	continuo := reg.Id != "" || (errS == nil && let.Reg != nil)
	if g := let.Reg; continuo && reg.Id == "" && g.Risolta != nil {
		_, err := giornale.LeggiStorico(a.cartellaDati, g.Risolta.Storico)
		continuo = err == nil
	}
	r.datiIncerti = true
	for _, g := range regs {
		if (g.Operazione != giornale.OperazioneAggiornamento && g.Operazione != giornale.OperazioneTornaIndietro) || !aggiorna.IdValido(g.Id) ||
			(r.id != "" && g.Id != r.id) {
			continue
		}
		if r.id == "" { // anche se è vecchio: due richieste non hanno mai lo stesso id
			r.id, r.daDove = g.Id, "preso dal giornale"
		}
		fine := "senza un esito"
		switch {
		case risoltaAMano(a.cartellaDati, g.Id) == nil:
			fine, r.datiIncerti = "risolta a mano", false
		case g.Esito == giornale.EsitoRiuscita:
			fine, r.datiIncerti = "riuscita", false
		case g.Esito == giornale.EsitoFallitaConRitorno:
			fine, r.datiIncerti = "fallita con ritorno indietro pulito", false
		}
		r.giornale = fmt.Sprintf("%s da %s a %s, %s", g.Operazione, perTerminale(g.Da), perTerminale(g.A), fine)
		break
	}
	r.datiIncerti = r.datiIncerti || !continuo
	// «Rifiutata» parla di una richiesta mai cominciata: di quella di prima, forse ferma a metà, non si sa niente.
	if reg.Fase == faseRifiutata {
		r.datiIncerti = true
	}
	return nil
}

// perTerminale toglie quello che non è stampabile da un testo scritto dall'utente del servizio.
func perTerminale(s string) string {
	q := fmt.Sprintf("%+q", s)
	return q[1 : len(q)-1]
}

// giàMessiDaParte dà i file rovinati di quei nomi già messi da parte: un giro di prima si può essere fermato a metà.
func (a *ambiente) giàMessiDaParte(nomi ...string) (trovati []string) {
	voci, _ := os.ReadDir(a.cartellaStato) // in dubbio nessuno
	for _, e := range voci {
		if slices.ContainsFunc(nomi, func(n string) bool { return strings.HasPrefix(e.Name(), n+segnoRovinato) }) {
			trovati = append(trovati, e.Name())
		}
	}
	return trovati
}

// gruppiDaParte elenca i dati messi da parte dal ritorno automatico e dal torna-indietro, dal più vecchio, con gli stessi nomi della pulizia.
func (a *ambiente) gruppiDaParte() ([]gruppoDaParte, error) {
	var gruppi []gruppoDaParte
	aggiungi := func(nome, id string, quando time.Time, b int64) {
		if i := slices.IndexFunc(gruppi, func(g gruppoDaParte) bool { return g.nome == nome }); i >= 0 {
			gruppi[i].byte += b
			return
		}
		gruppi = append(gruppi, gruppoDaParte{nome, id, quando, b})
	}
	voci, err := os.ReadDir(a.cartellaDati)
	if err != nil {
		return nil, err
	}
	for _, e := range voci {
		if id, quando, base, _, ok := LeggiNomeDopo(e.Name()); ok && e.Type().IsRegular() {
			fi, err := e.Info()
			if err != nil {
				return nil, err
			}
			aggiungi(base, id, quando, fi.Size())
		}
		if e.Name() != CartellaMessiDaParte || !e.IsDir() {
			continue
		}
		dentro, err := os.ReadDir(filepath.Join(a.cartellaDati, CartellaMessiDaParte))
		if err != nil {
			return nil, err
		}
		for _, d := range dentro {
			id, quando, ok := LeggiNomeMessiDaParte(d.Name())
			if !ok || !d.IsDir() {
				continue
			}
			nome := filepath.Join(CartellaMessiDaParte, d.Name())
			b, err := pesoDi(filepath.Join(a.cartellaDati, nome))
			if err != nil {
				return nil, err
			}
			aggiungi(nome, id, quando, b)
		}
	}
	slices.SortStableFunc(gruppi, func(x, y gruppoDaParte) int { return x.quando.Compare(y.quando) })
	return gruppi, nil
}

// pesoDi somma i file di una cartella, senza seguire collegamenti.
func pesoDi(cartella string) (tot int64, err error) {
	err = filepath.WalkDir(cartella, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		fi, err := d.Info()
		if err == nil {
			tot += fi.Size()
		}
		return err
	})
	return tot, err
}

// scegli decide quale gruppo di dati messi da parte ricordare nello stato: la pulizia non lo toccherà.
func (r *ricostruzione) scegli(chiesto string) error {
	switch {
	case chiesto != "":
		if !slices.ContainsFunc(r.gruppi, func(g gruppoDaParte) bool { return g.nome == chiesto }) {
			return fmt.Errorf("-dati-da-parte %q non è fra i dati messi da parte:\n%sNon ho fatto niente", chiesto, r.elenco())
		}
		r.scelto = chiesto
	case len(r.gruppi) == 1:
		r.scelto = r.gruppi[0].nome
	case len(r.gruppi) > 1:
		return fmt.Errorf("ci sono più gruppi di dati messi da parte, e non so quale serve ancora:\n%sQuello scelto non si cancella da solo fino al "+
			"prossimo tentativo di aggiornamento; gli altri, e poi anche lui, dopo 90 giorni e con l'avviso, come sempre. Si rilancia con -dati-da-parte NOME; nel dubbio il più recente. Non ho fatto niente", r.elenco())
	}
	return nil
}

func (r *ricostruzione) elenco() string {
	var b strings.Builder
	for _, g := range r.gruppi {
		fmt.Fprintf(&b, "    %s   del %s, %d MB\n", g.nome, clock.Formatta(g.quando, "02/01/2006 alle 15:04"), (g.byte+1<<20-1)>>20)
	}
	if b.Len() == 0 {
		return "    nessuno\n"
	}
	return b.String()
}

// racconta è il testo prima della conferma.
func (a *ambiente) racconta(r *ricostruzione, o OpzioniRicostruisci) string {
	var b strings.Builder
	riga := func(f string, x ...any) { fmt.Fprintf(&b, f+"\n", x...) }
	riga("Il file di stato degli aggiornamenti è da ricostruire: %s (%s)", a.fileStato, r.perché)
	riga("Versione in uso: %s. Versione più alta mai installata: %s", r.corrente, r.massimo)
	if r.massimoRotto != "" && r.massimoRotto == r.massimo && o.Massimo == "" && aggiorna.PiùAlta(r.corrente, r.massimo) != r.corrente {
		riga("  La più alta l'ho letta in un file rovinato: se non è mai esistita si corregge con -massimo VERSIONE,")
		riga("  altrimenti gli aggiornamenti fino a quella si rifiutano.")
	}
	if r.giornale == "" {
		riga("Ultima operazione del giornale: il giornale non ne parla")
	} else {
		riga("Ultima operazione del giornale: %s", r.giornale)
	}
	riga("Id: %s, %s", r.id, r.daDove)
	riga("Dati messi da parte:\n%s", strings.TrimSuffix(r.elenco(), "\n"))
	if r.scelto != "" {
		riga("  Da ricordare: %s. Non si cancella da solo fino al prossimo tentativo di aggiornamento: se serve va copiato altrove prima", r.scelto)
	}
	if r.registroRotto {
		riga("Anche il registro dell'aiutante %s non si legge: si mette da parte pure quello", NomeRegistro)
	}
	if r.datiIncerti {
		riga("\nATTENZIONE: %s.", NonSiSaDeiDati)
	}
	if o.Conferma {
		return b.String()
	}
	riga("\nSe confermi:")
	if !r.statoManca {
		riga("  - il file rovinato resta, con il nome %s%sDATA", filepath.Base(a.fileStato), segnoRovinato)
	}
	riga("  - gli aggiornamenti si possono fare di nuovo")
	riga("  - NON si può più tornare alla versione di prima, fino al prossimo aggiornamento riuscito")
	riga("Conferma solo se hai controllato che nella cartella dei dati c'è il database giusto.")
	opzioni := ""
	if o.Massimo != "" {
		opzioni += " -massimo " + o.Massimo
	}
	if o.DatiDaParte != "" {
		opzioni += " -dati-da-parte " + o.DatiDaParte
	}
	riga("Per confermare: gestrip %s%s -conferma %s", ComandoRicostruisci, opzioni, ParolaRicostruisci)
	return b.String()
}

// scriviRicostruito mette da parte i file rovinati e scrive lo stato nuovo. Prima rende sicuro quello su cui si basa: current, e la
// cartella dove la richiesta non c'è più.
func (a *ambiente) scriviRicostruito(r *ricostruzione, out io.Writer) error {
	if err := errors.Join(fsyncDellaCartella(a.radice), fsyncSeCè(a.cartellaRichiesta)); err != nil {
		return fmt.Errorf("il disco non conferma quello che c'è (%w): non ho fatto niente", err)
	}
	adesso := a.adesso()
	aMetà := func(err error) error {
		return fmt.Errorf("%w. Lo stato nuovo non è sicuro sul disco: rilancia questo comando. Se succede ancora il disco va controllato", err)
	}
	var messi []string
	daParte := func(nome string) error {
		n, err := a.mettiDaParteIlRovinato(nome, adesso)
		if n != "" {
			messi = append(messi, n)
		}
		return err
	}
	if r.registroRotto {
		if err := daParte(NomeRegistro); err != nil {
			return aMetà(err)
		}
	}
	if !r.statoManca {
		if err := daParte(filepath.Base(a.fileStato)); err != nil {
			return aMetà(err)
		}
	}
	sc := aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: r.id, A: r.corrente, Quando: adesso,
		Messaggio: aggiorna.InizioStatoRicostruito + "id " + r.daDove}
	if len(messi) > 0 {
		sc.Messaggio += "; messo da parte: " + strings.Join(messi, ", ")
	}
	if r.scelto != "" {
		sc.DatiNuovi = filepath.Join(a.cartellaDati, r.scelto)
	}
	if err := aggiorna.ScriviRicostruito(a.fileStato, r.massimo, sc); err != nil {
		return aMetà(err)
	}
	if _, presente, err := aggiorna.LeggiStato(a.fileStato); err != nil || !presente {
		return aMetà(errors.Join(errors.New("riletto, lo stato nuovo non va bene"), err))
	}
	fatto := "\nFatto: lo stato è ricostruito e gli aggiornamenti si possono fare di nuovo.\n"
	for _, m := range messi {
		fatto += "Il file rovinato è in " + filepath.Join(a.cartellaStato, m) + "\n"
	}
	_, err := io.WriteString(out, fatto+"Adesso si riaccende GestRip (punto 9 della procedura in deploy/README.md).\n")
	return err
}

func fsyncSeCè(cartella string) error {
	if err := fsyncDellaCartella(cartella); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// mettiDaParteIlRovinato rinomina nome, nella cartella dell'aiutante, senza aprirlo e senza mai sovrascrivere: se il nome c'è già ne prova
// un altro. Dà il nome nuovo, anche se poi il disco non conferma.
func (a *ambiente) mettiDaParteIlRovinato(nome string, adesso time.Time) (string, error) {
	base := nome + segnoRovinato + adesso.UTC().Format(FormatoTimbroMessiDaParte)
	for i := 1; i <= 100; i++ {
		nuovo := base
		if i > 1 {
			nuovo = fmt.Sprintf("%s-%d", base, i)
		}
		err := a.rinominaIn(unix.AT_FDCWD, filepath.Join(a.cartellaStato, nome), unix.AT_FDCWD, filepath.Join(a.cartellaStato, nuovo))
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return nuovo, fsyncDellaCartella(a.cartellaStato)
	}
	return "", fmt.Errorf("troppi file %s*", base)
}
