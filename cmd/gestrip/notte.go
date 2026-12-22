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
	"strings"
	"syscall"
	"time"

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
const motivoGiornaleFermo = "il giornale delle operazioni è fermo: serve il tecnico; dopo, prenota di nuovo"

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
//  2. lucchetto della cartella dei download, tenuto fino alla fine (attesa dell'esito compresa); occupato: rifiuto
//     passeggero. Sotto il lucchetto la prenotazione si rilegge (serve la cambia solo con il lucchetto preso);
//  3. il pacchetto <download>/<versione> c'è ed è quello prenotato (impronta del manifest): se no la prenotazione decade;
//  4. il giro di gestrip aggiorna (esegui), con la prenotazione tolta appena il giornale è iniziato.
//
// Destino della prenotazione: un rifiuto prima dell'inizio del giornale la lascia con l'ultimo tentativo e il motivo
// (si riprova la notte dopo), tranne un pacchetto rifiutato dalla verifica o non ammissibile (*pacchetto.Rifiuto: non
// cambierebbe la notte dopo), che la fa decadere; dopo l'inizio del giornale non c'è più, e l'esito è nel giornale e
// nello stato dell'aiutante come per gestrip aggiorna. Codici d'uscita quelli di gestrip aggiorna.
func (a *ambienteAggiorna) notte(ctx context.Context, out io.Writer) error {
	if a.uid() == 0 {
		return errRoot
	}
	dati := filepath.Dir(a.db)
	file := prenotazione.Percorso(dati)
	p, letti, err := leggiPrenotazioneNotte(file)
	if err != nil || !p.presente || !p.Attiva() {
		return p.niente(out, err)
	}
	if p.Operazione == prenotazione.OperazioneTornaIndietro {
		return a.notteRitorno(ctx, out, file, letti, p.Prenotazione)
	}
	dl := cartellaDownload(dati)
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
		return a.rimanda(out, file, letti, p.Prenotazione, errors.New("la cartella dei download degli aggiornamenti era "+
			"in uso (un controllo degli aggiornamenti o un'altra installazione)"))
	}
	if err != nil {
		return a.rimanda(out, file, letti, p.Prenotazione, err)
	}
	defer func() { _ = ld.Close() }() // solo il lucchetto: tenuto fino all'esito
	// Sotto il lucchetto: il titolare può averla annullata o cambiata un attimo prima.
	if p, letti, err = leggiPrenotazioneNotte(file); err != nil || !p.presente || !p.Attiva() {
		return p.niente(out, err)
	}
	if p.Operazione != prenotazione.OperazioneAggiorna {
		return errCambiataAdesso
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
		return err
	}
	if r := (*pacchetto.Rifiuto)(nil); errors.As(err, &r) {
		return a.decadi(out, file, letti, p.Prenotazione, messaggioAggiorna(err))
	}
	if f := (*giornale.ErrFermo)(nil); errors.As(err, &f) {
		return a.giornaleFermo(out, file, letti, p.Prenotazione, f.Lettura.Stato)
	}
	return a.rimanda(out, file, letti, p.Prenotazione, err)
}

// chiavettaDellaNotte: con ProtectSystem=strict l'unità può scrivere solo in chiavettaNotte, quindi backup_chiavetta
// deve dire quella (un rifiuto passeggero se no). Vuota: il rifiuto «non è configurata» lo danno esegui e tornaIndietro.
func (a *ambienteAggiorna) chiavettaDellaNotte() error {
	conf, err := apparecchio.Leggi(a.config)
	if err != nil {
		return fmt.Errorf("configurazione del PC: %w", err)
	}
	if c := strings.TrimSpace(conf.ChiavettaBackup); c != "" && filepath.Clean(c) != a.chiavettaNotte {
		return fmt.Errorf("la chiavetta dei backup è configurata in %s, ma l'aggiornamento notturno può scrivere solo in "+
			"%s: chiama il tecnico", c, a.chiavettaNotte)
	}
	return nil
}

// errCambiataAdesso: sotto il lucchetto la prenotazione è diventata dell'altra operazione (il titolare l'ha annullata
// e ha prenotato l'altra proprio in quel momento). Stanotte niente; la prenotazione nuova resta per la notte dopo.
var errCambiataAdesso = &erroreAggiorna{codice: uscitaNienteCambiato, err: errors.New("la prenotazione è cambiata " +
	"proprio mentre partivo (adesso è prenotata un'altra operazione): stanotte non faccio niente e non la tocco, si fa " +
	"la notte dopo")}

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

// leggiPrenotazioneNotte legge la prenotazione e i suoi byte (per non riscrivere sopra un cambio di serve).
func leggiPrenotazioneNotte(file string) (prenotazioneLetta, []byte, error) {
	p, presente, err := prenotazione.Leggi(file)
	if err != nil {
		return prenotazioneLetta{presente: presente}, nil, err
	}
	var letti []byte
	if presente {
		if letti, err = prenotazione.LeggiByte(file); err != nil {
			return prenotazioneLetta{presente: true}, nil, err
		}
	}
	return prenotazioneLetta{Prenotazione: p, presente: presente}, letti, nil
}

// niente è l'uscita senza niente da fare: nessuna prenotazione o decaduta (0), illeggibile (1, file non toccato).
func (p prenotazioneLetta) niente(out io.Writer, err error) error {
	switch {
	case err != nil:
		return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("la prenotazione notturna non si legge "+
			"(%w): non faccio niente e non la tocco; la pagina Aggiornamenti lo dice al titolare, il tecnico la guarda e "+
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
// il rifiuto (uscita 1).
func (a *ambienteAggiorna) rimanda(out io.Writer, file string, letti []byte, p prenotazione.Prenotazione, causa error) error {
	motivo := prenotazione.Motivo(messaggioAggiorna(inParole(causa)))
	p.UltimoTentativo = &prenotazione.Tentativo{Quando: a.orologio.Adesso(), Motivo: motivo}
	errS := scriviSeUguale(file, letti, p)
	cosa := "Aggiornamento"
	if p.Operazione == prenotazione.OperazioneTornaIndietro {
		cosa = "Ritorno"
	}
	_, _ = fmt.Fprintf(out, "%s prenotato non partito stanotte: la prenotazione resta e si riprova la notte dopo alle "+
		"%s.\n", cosa, prenotazione.Ora)
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("%s prenotato non partito: %s%s",
		strings.ToLower(cosa), motivo, nota(errS))}
}

// decadi fa decadere la prenotazione con il motivo (resta nel file solo perché la pagina lo dica) e dà il rifiuto
// (uscita 1).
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

// scriviSeUguale scrive p solo se il file ha ancora i byte letti all'inizio: senza il lucchetto dei download (era
// occupato, o la cartella non c'è) serve potrebbe averla appena cambiata o tolta, e una prenotazione nuova del
// titolare non si copre con quella vecchia. Resta una finestra di pochi microsecondi fra il confronto e la rinomina,
// accettata: il caso peggiore è un motivo perso o una prenotazione da rifare, mai un aggiornamento non voluto.
func scriviSeUguale(file string, letti []byte, p prenotazione.Prenotazione) error {
	adesso, err := prenotazione.LeggiByte(file)
	if err != nil {
		return err
	}
	if !bytes.Equal(adesso, letti) {
		return errors.New("la prenotazione è cambiata intanto: non la riscrivo")
	}
	return prenotazione.Scrivi(file, p)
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
