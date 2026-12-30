package main

// gestrip notte (slice 213b, D-229): l'aggiornamento prenotato dal titolare con «Aggiorna stanotte» nella pagina
// «Aggiornamenti». Lo lancia gestrip-notte.timer alle 23:00 (deploy/), come utente del servizio, senza argomenti e con
// i percorsi fissi di gestrip aggiorna. Senza prenotazione non fa niente e non scrive niente; con la prenotazione
// prende il lucchetto della cartella dei download (213) per tutto il giro, ricontrolla che il pacchetto scaricato sia
// ancora quello prenotato e fa nello stesso processo il giro di gestrip aggiorna (ambienteAggiorna.esegui). Regole e
// destino della prenotazione in docs/SVILUPPO.md, «Aggiorna stanotte (slice 213b, D-229)». Dalla slice 215b (D-231)
// anche il ritorno prenotato con «Torna indietro stanotte», con il percorso di gestrip torna-indietro -conferma
// (notte_ritorno.go).

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// tettoPrimaDellaRichiestaNotte è il tempo massimo dall'avvio di gestrip notte alla richiesta di scambio: 3 ore per i
// controlli e il backup verificato sulla chiavetta (il backup del negozio, database e foto cifrati e verificati, oggi
// dura minuti; 3 ore lasciano posto a un archivio molto più grande o a una chiavetta lenta). Passato il tetto il backup
// si ferma, il giornale si chiude «fallita con ritorno pulito» e la richiesta non si scrive. Serve a
// TimeoutStartSec di gestrip-notte.service (tetto + tempoAttesaEsito + margine, un test li lega): così systemd non
// manda mai SIGTERM durante l'attesa dell'esito, che lascerebbe GestRip fermo sul giornale la mattina dopo. Vale
// uguale per il ritorno prenotato (215b).
const tettoPrimaDellaRichiestaNotte = 3 * time.Hour

// tettoNotte è il tetto che notte applica davvero (tettoPrimaDellaRichiestaNotte; una variabile solo per i test dei
// tempi corti).
var tettoNotte = tettoPrimaDellaRichiestaNotte

// chiavettaDellUnità è la chiavetta dei backup che gestrip-notte.service rende scrivibile (ReadWritePaths, un test lo
// controlla): lo stesso esempio di backup_chiavetta del file dell'apparecchio. Con ProtectSystem=strict ogni altra
// cartella è in sola lettura, quindi notte rimanda se backup_chiavetta dice un'altra cartella. La T5.4 li tiene uguali.
const chiavettaDellUnità = "/media/gestrip-backup"

// improntaManifest e primaDelLucchettoNotte sono agganci per i test (un errore di lettura del manifest; un cambio
// della prenotazione fra la prima lettura e il lucchetto). primaDelLucchettoNotte nil nel programma.
var (
	improntaManifest       = prenotazione.ImprontaManifest
	primaDelLucchettoNotte func()
)

// motivoGiornaleFermo è la decadenza con il giornale fermo: dopo la sistemazione del tecnico la prenotazione non deve
// ripartire da sola (per esempio dopo un blackout fra l'inizio del giornale e il togli della prenotazione).
const motivoGiornaleFermo = "il giornale delle operazioni è fermo: serve chi ti aiuta con GestRip; dopo, prenota di nuovo"

// motivoOperazioneInCorso è il rifiuto passeggero con un'altra operazione in corso alle 23:00 (giornale «in corso»,
// con il suo lucchetto tenuto): la prenotazione resta (terzo giro della 215b, per tutte e due le operazioni).
const motivoOperazioneInCorso = "un'altra operazione è in corso (il giornale delle operazioni ha il lucchetto preso)"

// giornaleFermo è il destino della prenotazione con il giornale che ferma nello stato s: «in corso» la rimanda, ogni
// altro stato (interrotta, fallita senza ritorno, illeggibile) la fa decadere.
func (a *ambienteAggiorna) giornaleFermo(out io.Writer, file string, letti []byte, p prenotazione.Prenotazione, s giornale.Stato) error {
	if s == giornale.InCorso {
		return a.rimanda(out, file, letti, p, errors.New(motivoOperazioneInCorso))
	}
	return a.decadi(out, file, letti, p, motivoGiornaleFermo)
}

// margineUnitàNotte è il margine di TimeoutStartSec oltre tetto e attesa: lettura della prenotazione, chiusura del
// giornale e uscita.
const margineUnitàNotte = 10 * time.Minute

// togliPrenotazione toglie la prenotazione appena il giornale è iniziato (un aggancio per i test).
var togliPrenotazione = prenotazione.Togli

// leggiPrenotazione e scriviPrenotazione sono la lettura e la scrittura della prenotazione di notte (agganci per i
// test: un annullamento subito dopo la lettura o proprio prima della scrittura).
var (
	leggiPrenotazione  = prenotazione.Leggi
	scriviPrenotazione = prenotazione.Scrivi
)

// errUsoNotte: argomenti sbagliati, main esce con 2.
var errUsoNotte = errors.New("uso: gestrip notte   (senza argomenti: lo lancia gestrip-notte.timer alle " +
	prenotazione.Ora + " e installa l'aggiornamento prenotato dalla pagina Aggiornamenti)")

// argomentiNotte: gestrip notte non prende argomenti (percorsi fissi come gestrip aggiorna).
func argomentiNotte(args []string) error {
	if len(args) != 0 {
		return errUsoNotte
	}
	return nil
}

// notte è gestrip notte. Il ritorno prenotato va a notteRitorno (215b). Ordine per l'aggiornamento:
//
//  1. root rifiutato; prenotazione assente o decaduta: uscita 0 senza scrivere; illeggibile: uscita 1 senza toccarla;
//     fatta dalle 23:00 in poi e ancora da far partire (nonAncora): uscita 0 senza scrivere;
//  2. lucchetto della cartella dei download, tenuto fino alla fine (attesa dell'esito compresa); occupato o non preso
//     per un errore: rifiuto passeggero senza scrivere niente (rimandaSenzaLucchetto). Sotto il lucchetto la
//     prenotazione si rilegge (serve la cambia solo con il lucchetto preso);
//  3. il pacchetto <download>/<versione> c'è ed è quello prenotato (impronta del manifest): se no la prenotazione decade;
//  4. il giro di gestrip aggiorna (esegui), con la prenotazione tolta appena il giornale è iniziato.
//
// Destino della prenotazione: un rifiuto con il lucchetto preso e prima dell'inizio del giornale la lascia con
// l'ultimo tentativo e il motivo (si riprova la notte dopo), tranne un pacchetto rifiutato dalla verifica, non
// ammissibile o difettoso (*pacchetto.Rifiuto: non cambierebbe la notte dopo), che la fa decadere; dopo l'inizio del giornale non
// c'è più, e l'esito è nel giornale e nello stato dell'aiutante come per gestrip aggiorna. Codici d'uscita quelli di
// gestrip aggiorna.
func (a *ambienteAggiorna) notte(ctx context.Context, out io.Writer) error {
	if a.uid() == 0 {
		return errRoot
	}
	adesso := a.orologio.Adesso()
	dati := filepath.Dir(a.db)
	file := prenotazione.Percorso(dati)
	p, letti, err := leggiPrenotazioneNotte(file)
	if err != nil || !p.presente || !p.Attiva() {
		return p.niente(out, err)
	}
	if nonAncora(out, p.Prenotazione, adesso) {
		return nil
	}
	if p.Operazione == prenotazione.OperazioneTornaIndietro {
		return a.notteRitorno(ctx, out, file, letti, p.Prenotazione, adesso)
	}
	dl := cartellaDownload(dati)
	// Decadenze senza il lucchetto: qui non si può prendere (vedi decadi).
	if fi, err := os.Lstat(dl); errors.Is(err, fs.ErrNotExist) {
		return a.decadi(out, file, letti, p.Prenotazione, "la cartella dei download degli aggiornamenti non c'è più: "+
			"il pacchetto della versione "+p.Versione+" non c'è più (installato, ritirato o tolto)")
	} else if err == nil && !fi.IsDir() {
		return a.decadi(out, file, letti, p.Prenotazione, "la cartella dei download degli aggiornamenti non è una "+
			"cartella vera (forse un collegamento): non la uso")
	}
	if primaDelLucchettoNotte != nil {
		primaDelLucchettoNotte()
	}
	ld, err := aggiornamenti.BloccaCartella(dl)
	if errors.Is(err, aggiornamenti.ErrOccupata) {
		return a.rimandaSenzaLucchetto(out, p.Prenotazione, errors.New("la cartella dei download degli aggiornamenti era "+
			"in uso (un controllo degli aggiornamenti o un'altra installazione)"))
	}
	if err != nil {
		return a.rimandaSenzaLucchetto(out, p.Prenotazione, err)
	}
	defer func() { _ = ld.Close() }() // solo il lucchetto: tenuto fino all'esito
	// Sotto il lucchetto: il titolare può averla annullata o cambiata un attimo prima.
	p, dopo, err := leggiPrenotazioneNotte(file)
	if err != nil || !p.presente || !p.Attiva() {
		return p.niente(out, err)
	}
	if !bytes.Equal(letti, dopo) {
		return errCambiataAdesso
	}
	if dataSballata(p.Prenotazione, adesso) {
		return a.decadi(out, file, letti, p.Prenotazione, motivoDataSballata)
	}
	if s := giornale.Leggi(dati).Stato; s.Fermo() {
		return a.giornaleFermo(out, file, letti, p.Prenotazione, s)
	}
	sorgente := filepath.Join(dl, p.Versione)
	sha, err := improntaManifest(sorgente)
	var errno syscall.Errno
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return a.decadi(out, file, letti, p.Prenotazione, "il pacchetto della versione "+p.Versione+" non c'è più nella "+
			"cartella dei download (installato, ritirato o sostituito da una versione più nuova)")
	case errors.As(err, &errno) && errno != syscall.ELOOP:
		// Un errore del disco o dei permessi (EIO, EACCES…) può passare: si riprova la notte dopo. Un collegamento
		// (ELOOP) e le forme sbagliate (non una cartella, manifest non normale o troppo grande) restano decadenza.
		return a.rimanda(out, file, letti, p.Prenotazione, fmt.Errorf("il pacchetto della versione %s non si è potuto "+
			"leggere: %w", p.Versione, err))
	case err != nil:
		return a.decadi(out, file, letti, p.Prenotazione, "il pacchetto della versione "+p.Versione+" nella cartella dei "+
			"download non si legge più: "+err.Error())
	case sha != p.SHA256:
		return a.decadi(out, file, letti, p.Prenotazione, "il pacchetto della versione "+p.Versione+" scaricato adesso è "+
			"diverso da quello prenotato (impronta del manifest diversa): va prenotato di nuovo")
	}
	if err := a.chiavettaDellaNotte(); err != nil {
		return a.rimanda(out, file, letti, p.Prenotazione, err)
	}
	_, _ = fmt.Fprintf(out, "Aggiornamento prenotato da %s il %s: versione %s.\n", p.Utente,
		clock.Formatta(p.Quando, "02/01/2006 alle 15:04"), p.Versione)

	b := *a
	b.downloadBloccato = true
	b.tettoPrimaDellaRichiesta = tettoNotte
	iniziato := false
	b.dopoInizia = func() error {
		iniziato = true
		return togliPrenotazione(file)
	}
	err = b.esegui(ctx, sorgente, out)
	if iniziato || err == nil {
		return a.rimettiSeAltroServe(out, file, p.Prenotazione, err)
	}
	if r := (*pacchetto.Rifiuto)(nil); errors.As(err, &r) {
		return a.decadi(out, file, letti, p.Prenotazione, pacchettoRifiutato(r))
	}
	if f := (*giornale.ErrFermo)(nil); errors.As(err, &f) {
		return a.giornaleFermo(out, file, letti, p.Prenotazione, f.Lettura.Stato)
	}
	return a.rimanda(out, file, letti, p.Prenotazione, err)
}

// chiavettaDellaNotte: con ProtectSystem=strict l'unità può scrivere solo in chiavettaNotte, quindi backup_chiavetta
// deve dire quella (un rifiuto passeggero se no). Vuota: il rifiuto «non è configurata» lo danno esegui e tornaIndietro.
func (a *ambienteAggiorna) chiavettaDellaNotte() error {
	conf, err := apparecchio.LeggiCon(a.config, a.regole)
	if err != nil {
		return fmt.Errorf("configurazione del PC: %w", err)
	}
	if c := strings.TrimSpace(conf.ChiavettaBackup); c != "" && filepath.Clean(c) != a.chiavettaNotte {
		return fmt.Errorf("la chiavetta dei backup è configurata in %s, ma l'aggiornamento notturno può scrivere solo in "+
			"%s: chiama chi ti aiuta con GestRip", c, a.chiavettaNotte)
	}
	return nil
}

// partenzaPrenotata è la prima volta che a Roma sono le 23:00 (prenotazione.Ora) dopo quando; le 23:00 esatte contano già
// per il giorno dopo, come «stasera» e «domani sera» della pagina (quandoParte in internal/web; un test con la stessa
// tabella le tiene uguali).
func partenzaPrenotata(quando time.Time) time.Time {
	ora, err := time.Parse("15:04", prenotazione.Ora)
	if err != nil {
		panic(err) // costante
	}
	q := clock.Locale(quando)
	p := time.Date(q.Year(), q.Month(), q.Day(), ora.Hour(), ora.Minute(), 0, 0, clock.Roma)
	if !q.Before(p) {
		p = time.Date(q.Year(), q.Month(), q.Day()+1, ora.Hour(), ora.Minute(), 0, 0, clock.Roma)
	}
	return p
}

// nonAncora dice se la prenotazione p parte più tardi di adesso (slice 264, D-260): allora lo stampa, e non si fa né si
// scrive niente. Una prenotazione fatta dalle 23:00 in poi non parte quella sera: la pagina ha detto «domani sera». Con una
// data sballata (dataSballata) è falso: ci pensa chi ha il lucchetto. adesso è l'ora dell'inizio di notte, la stessa per
// tutto il giro: se l'orologio si sposta in mezzo le risposte non si contraddicono. Sotto il lucchetto non si richiede: la
// prenotazione deve essere la stessa della prima lettura.
func nonAncora(out io.Writer, p prenotazione.Prenotazione, adesso time.Time) bool {
	quando := partenzaPrenotata(p.Quando)
	if !adesso.Before(quando) || dataSballata(p, adesso) {
		return false
	}
	_, _ = fmt.Fprintf(out, "La prenotazione %s parte dal %s: adesso niente da fare.\n", cosaPrenotata(p), clock.Timbro(quando))
	return true
}

// motivoDataSballata è il motivo della decadenza di una prenotazione con dataSballata.
const motivoDataSballata = "risulta fatta in una data futura rispetto all'orologio di questo PC: controlla l'orologio e " +
	"prenota di nuovo"

// dataSballata: la prenotazione p risulta fatta più di un giorno dopo adesso, di solito perché l'orologio del PC
// era avanti, o è indietro adesso. La pagina direbbe «stasera» ogni giorno fino a quella data: con il lucchetto preso si fa
// decadere. Uno spostamento più piccolo (l'orologio che si corregge) aspetta e basta.
func dataSballata(p prenotazione.Prenotazione, adesso time.Time) bool {
	return p.Quando.After(adesso.Add(24 * time.Hour))
}

// errCambiataAdesso: la prenotazione è cambiata fra le due letture del file, o sotto il lucchetto non ha più i byte
// della prima lettura (il titolare l'ha annullata e ha prenotato di nuovo proprio in quel momento). Stanotte niente; la prenotazione nuova resta per la notte dopo.
var errCambiataAdesso = &erroreAggiorna{codice: uscitaNienteCambiato, err: errors.New("la prenotazione è cambiata " +
	"proprio mentre partivo: adesso non faccio niente e non la tocco, vale dal prossimo giro delle " +
	prenotazione.Ora)}

// cosaPrenotata è la prenotazione in parole, per i messaggi: «dell'aggiornamento alla versione X» o «del ritorno
// dalla versione A alla B».
func cosaPrenotata(p prenotazione.Prenotazione) string {
	if p.Operazione == prenotazione.OperazioneTornaIndietro {
		return "del ritorno dalla versione " + p.Attuale + " alla " + p.DiPrima
	}
	return "dell'aggiornamento alla versione " + p.Versione
}

// errInterrottoNotte è il motivo di un contesto chiuso prima dell'inizio del giornale (SIGTERM, spegnimento del PC).
var errInterrottoNotte = errors.New("interrotto prima di cominciare (GestRip o il PC si stavano fermando): niente toccato")

// inParole traduce gli errori del contesto prima dell'inizio del giornale (anche avvolti, per esempio dalla lettura
// dei giorni di apertura): il tetto con il suo testo, il resto «interrotto»; mai «context canceled» alla pagina.
func inParole(err error) error {
	switch {
	case errors.Is(err, errTettoPrimaDellaRichiesta), errors.Is(err, context.DeadlineExceeded):
		return errTettoPrimaDellaRichiesta
	case errors.Is(err, context.Canceled):
		return errInterrottoNotte
	}
	return err
}

// prenotazioneLetta è la prenotazione letta da notte, con presente falso se il file non c'è.
type prenotazioneLetta struct {
	prenotazione.Prenotazione
	presente bool
}

// leggiPrenotazioneNotte legge la prenotazione e i suoi byte (per non riscrivere sopra un cambio di serve). Le letture
// sono due e serve può annullare o cambiare in mezzo: un file sparito in una qualunque delle due è «nessuna
// prenotazione», e se i byte non dicono la prenotazione di Leggi (la sola che controlla anche proprietario e permessi)
// è errCambiataAdesso.
func leggiPrenotazioneNotte(file string) (prenotazioneLetta, []byte, error) {
	p, presente, err := leggiPrenotazione(file)
	if err != nil {
		// Sparito mentre Leggi lo apriva: per Leggi è illeggibile, ma non c'è più.
		if _, errF := os.Lstat(file); errors.Is(errF, fs.ErrNotExist) {
			return prenotazioneLetta{}, nil, nil
		}
		return prenotazioneLetta{presente: presente}, nil, err
	}
	if !presente {
		return prenotazioneLetta{}, nil, nil
	}
	letti, err := prenotazione.LeggiByte(file)
	if err != nil {
		return prenotazioneLetta{presente: true}, nil, err
	}
	if letti == nil {
		return prenotazioneLetta{}, nil, nil
	}
	if q, err := prenotazione.Decodifica(letti); err != nil || !reflect.DeepEqual(p, q) {
		return prenotazioneLetta{presente: true}, nil, errCambiataAdesso
	}
	return prenotazioneLetta{Prenotazione: p, presente: true}, letti, nil
}

// niente è l'uscita senza niente da fare: nessuna prenotazione o decaduta (0), illeggibile (1, file non toccato).
func (p prenotazioneLetta) niente(out io.Writer, err error) error {
	switch {
	case errors.Is(err, errCambiataAdesso):
		return err
	case err != nil:
		return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("la prenotazione notturna non si legge "+
			"(%w): non faccio niente e non la tocco; la pagina Aggiornamenti lo dice al titolare, chi ti aiuta con GestRip la guarda e "+
			"la toglie (%s)", err, prenotazione.NomeFile)}
	case !p.presente:
		_, _ = fmt.Fprintln(out, "Nessuna operazione prenotata per stanotte (né aggiornamento né ritorno): niente da fare.")
	default:
		_, _ = fmt.Fprintf(out, "La prenotazione %s è decaduta (%s): niente da fare.\n", cosaPrenotata(p.Prenotazione),
			p.Decaduta.Motivo)
	}
	return nil
}

// rimanda scrive nella prenotazione l'ultimo tentativo con il motivo (resta valida: si riprova la notte dopo) e dà
// il rifiuto (uscita 1). Solo con il lucchetto della cartella dei download preso: senza, rimandaSenzaLucchetto.
func (a *ambienteAggiorna) rimanda(out io.Writer, file string, letti []byte, p prenotazione.Prenotazione, causa error) error {
	motivo := prenotazione.Motivo(messaggioAggiorna(inParole(causa)))
	p.UltimoTentativo = &prenotazione.Tentativo{Quando: a.orologio.Adesso(), Motivo: motivo}
	errS := scriviSeUguale(file, letti, p)
	resta := "la prenotazione resta e"
	if errS != nil {
		resta = "la prenotazione, se c'è ancora, vale e"
	}
	return nonPartito(out, p, resta, motivo+nota(errS))
}

// rimettiSeAltroServe riscrive la prenotazione p, già tolta all'inizio del giornale, se l'operazione non si è fatta solo perché un serve
// lanciato a mano teneva il database (slice 285, D-287): si riprova la notte dopo, come per gli altri rifiuti passeggeri. Ogni altro err
// torna com'è. Il lucchetto dei download è preso dall'inizio, quindi il titolare non può averla annullata o rifatta: se un file c'è lo
// stesso, non si tocca. Il giornale è già chiuso: un'interruzione prima di qui perde la prenotazione, non la raddoppia.
func (a *ambienteAggiorna) rimettiSeAltroServe(out io.Writer, file string, p prenotazione.Prenotazione, err error) error {
	if !errors.Is(err, errAltroServe) {
		return err
	}
	motivo := prenotazione.Motivo(aggiorna.MotivoAltroServe + ". Spegni e riaccendi il computer: la prossima notte riprovo")
	p.UltimoTentativo = &prenotazione.Tentativo{Quando: a.orologio.Adesso(), Motivo: motivo}
	adesso, errS := prenotazione.LeggiByte(file)
	if errS == nil && adesso != nil {
		errS = errors.New("c'è già un'altra prenotazione: non la tocco")
	}
	if errS == nil {
		errS = scriviPrenotazione(file, p)
	}
	if errS != nil {
		return fmt.Errorf("%w. La prenotazione forse non è stata rimessa, va controllata nella pagina: %w", err, errS)
	}
	return nonPartito(out, p, "la prenotazione resta e", motivo)
}

// rimandaSenzaLucchetto è il rifiuto (uscita 1) quando il lucchetto della cartella dei download non si è preso
// (occupato o un errore): non scrive niente (slice 264, D-259). Chi ha il lucchetto può togliere la prenotazione in
// qualunque momento, e riscriverla la farebbe tornare attiva. Il motivo sta solo nel messaggio d'uscita, quindi nel
// giornale di systemd, e il messaggio dice che la pagina non lo mostra.
func (a *ambienteAggiorna) rimandaSenzaLucchetto(out io.Writer, p prenotazione.Prenotazione, causa error) error {
	return nonPartito(out, p, "la prenotazione non l'ho toccata: se c'è ancora, vale e",
		prenotazione.Motivo(messaggioAggiorna(inParole(causa)))+". Senza il lucchetto della cartella dei download non "+
			"scrivo nella prenotazione: nella pagina il motivo di stanotte non c'è")
}

// nonPartito stampa che l'operazione prenotata p non è partita, con il destino della prenotazione, e dà il rifiuto con
// il motivo.
func nonPartito(out io.Writer, p prenotazione.Prenotazione, destino, motivo string) error {
	cosa := "Aggiornamento"
	if p.Operazione == prenotazione.OperazioneTornaIndietro {
		cosa = "Ritorno"
	}
	_, _ = fmt.Fprintf(out, "%s prenotato non partito stanotte: %s si riprova la notte dopo alle %s.\n", cosa, destino,
		prenotazione.Ora)
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("%s prenotato non partito: %s",
		strings.ToLower(cosa), motivo)}
}

// decadi fa decadere la prenotazione con il motivo (resta nel file solo perché la pagina lo dica) e dà il rifiuto
// (uscita 1). Si chiama con il lucchetto della cartella dei download preso, tranne dove non si può prendere perché la
// cartella non c'è o non è vera (in notte e notteRitorno): lì scrive lo stesso, perché «decaduta» non fa partire niente e senza la
// pagina direbbe «prenotato» per sempre.
func (a *ambienteAggiorna) decadi(out io.Writer, file string, letti []byte, p prenotazione.Prenotazione, motivo string) error {
	motivo = prenotazione.Motivo(motivo)
	p.Decaduta = &prenotazione.Tentativo{Quando: a.orologio.Adesso(), Motivo: motivo}
	errS := scriviSeUguale(file, letti, p)
	if p.Operazione == prenotazione.OperazioneTornaIndietro {
		_, _ = fmt.Fprintln(out, "La prenotazione del ritorno è decaduta: niente cambiato. Il titolare può prenotare di "+
			"nuovo dalla pagina «Torna alla versione di prima».")
	} else {
		_, _ = fmt.Fprintln(out, "La prenotazione è decaduta: niente aggiornato. Il titolare può prenotare di nuovo dalla "+
			"pagina Aggiornamenti.")
	}
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("la prenotazione %s è decaduta: %s. Non ho "+
		"toccato niente%s", cosaPrenotata(p), motivo, nota(errS))}
}

// scriviSeUguale scrive p solo se il file c'è e ha ancora i byte letti all'inizio. Un file che non c'è più è una
// prenotazione tolta: non si riscrive mai, nemmeno con il lucchetto preso. Con il lucchetto della cartella dei download
// serve e un'altra notte non cambiano il file, e il confronto è solo una difesa in più. Senza lucchetto scrive solo
// decadi, dove la cartella non c'è o non è vera, e lì resta una finestra fra il confronto e la rinomina (il tempo di
// scrivere e rendere durevole il temporaneo):
//   - un annullamento in mezzo: il file torna, ma «decaduta», quindi non parte niente; il titolare la toglie di nuovo;
//   - annullata e prenotata di nuovo in mezzo (serve ricrea la cartella che manca, e allora il lucchetto lo prende): la
//     prenotazione nuova resta coperta da quella vecchia decaduta e va rifatta. Non parte niente neanche qui.
//
// Una prenotazione attiva senza lucchetto non la scrive nessuno (rimandaSenzaLucchetto).
func scriviSeUguale(file string, letti []byte, p prenotazione.Prenotazione) error {
	adesso, err := prenotazione.LeggiByte(file)
	if err != nil {
		return err
	}
	if adesso == nil {
		return errors.New("la prenotazione intanto non c'è più: non la riscrivo")
	}
	if !bytes.Equal(adesso, letti) {
		return errors.New("la prenotazione è cambiata intanto: non la riscrivo")
	}
	return scriviPrenotazione(file, p)
}

// Il tempo massimo di ciascun giro di gestrip notte: tetto prima della richiesta (controlli, backup e, per il
// ritorno, il controllo del marcatore della versione di prima, al più tempoMarcatore), attesa dell'esito e margine.
// Oggi sono uguali: aggiorna e torna-indietro hanno lo stesso tetto e la stessa attesa.
const (
	tempoMassimoAggiornaNotte = tettoPrimaDellaRichiestaNotte + tempoAttesaEsito + margineUnitàNotte
	tempoMassimoRitornoNotte  = tettoPrimaDellaRichiestaNotte + tempoAttesaEsito + margineUnitàNotte
)

// tempoMassimoNotte è il TimeoutStartSec di gestrip-notte.service, il più lungo dei due giri: un test lo tiene uguale
// alla riga dell'unità.
const tempoMassimoNotte = max(tempoMassimoAggiornaNotte, tempoMassimoRitornoNotte)
