package main

// gestrip notte con il ritorno prenotato (slice 215b, D-231): il titolare prenota «Torna indietro stanotte» dalla
// pagina «Torna alla versione di prima», e alle 23:00 gestrip notte fa nello stesso processo il giro di
// gestrip torna-indietro -conferma (ambienteAggiorna.tornaIndietro) con gli agganci della 213b: tetto prima della
// richiesta, prenotazione tolta appena il giornale è iniziato. Regole e destino della prenotazione in
// docs/SVILUPPO.md, «Torna indietro stanotte (slice 215b, D-231)».

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// tempoMarcatore è il tempo massimo di `versione` della versione di prima quando si controlla il marcatore (al POST
// della prenotazione e di notte prima del giornale); poi si uccide il suo gruppo.
const tempoMarcatore = 5 * time.Second

// controllaVersioneDiPrima lancia `versione` del programma della versione v nella radice, come l'utente di questo
// processo (serve e gestrip notte girano come utente del servizio), e vuole «sa: torna-indietro-2»
// (scambio.CapacitaPrenotazione): senza, un errore che avvolge scambio.ErrSenzaCapacita. Un aggancio per i test.
var controllaVersioneDiPrima = func(ctx context.Context, radice, v string) error {
	return scambio.ControllaVersioneQui(ctx, scambio.BinarioDi(radice, v), v, scambio.CapacitaPrenotazione, tempoMarcatore)
}

// finestraDelRitornoPrenotato è la REGOLA PROVVISORIA di quando il ritorno prenotato dalla pagina può partire (D-231,
// domanda S-a di Stefano ancora aperta: «solo di notte»). Tutta qui, così cambiarla è una correzione piccola: il
// titolare prenota a qualsiasi ora (la pagina dice «stasera» o «domani sera» alle prenotazione.Ora), il ritorno parte
// solo con gestrip notte (gestrip-notte.timer, alle prenotazione.Ora) e solo dentro la finestra della D-215 con il
// margine prima dell'apertura (aggiorna.MargineApertura), all'avvio e dopo il backup. Fuori: rifiuto passeggero, la
// prenotazione resta per la notte dopo.
func finestraDelRitornoPrenotato(adesso time.Time, r aggiorna.Regola) aggiorna.Finestra {
	return aggiorna.FinestraDiScambio(adesso, r, aggiorna.MargineApertura)
}

// errCartellaNonVera: al posto della cartella dei download c'è altro (un collegamento, un file). Non passa da sola, e il
// ritorno prenotato decade; gli altri errori del lucchetto (disco, permessi) possono passare.
var errCartellaNonVera = errors.New("la cartella dei download degli aggiornamenti non è una cartella vera (forse un " +
	"collegamento): chiama chi ti aiuta con GestRip")

// lstatDownload è il controllo della cartella dei download (un aggancio per i test).
var lstatDownload = os.Lstat

// bloccaDownloadCreando prende il lucchetto della cartella dei download (lo stesso della 213b: serve lo prende per
// prenotare e annullare, notte per tutto il giro), creandola 0700 se non c'è: l'aggiornamento da disfare può non
// essere venuto da lì. Una cartella che non è vera è errCartellaNonVera; occupata: prenotazione.ErrInUso.
func bloccaDownloadCreando(dati string) (*os.File, error) {
	dl := cartellaDownload(dati)
	if err := os.Mkdir(dl, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("cartella dei download degli aggiornamenti: %w", err)
	}
	if fi, err := lstatDownload(dl); err != nil {
		return nil, fmt.Errorf("cartella dei download degli aggiornamenti: %w", err)
	} else if !fi.IsDir() {
		return nil, errCartellaNonVera
	}
	l, err := aggiornamenti.BloccaCartella(dl)
	if errors.Is(err, aggiornamenti.ErrOccupata) {
		return nil, prenotazione.ErrInUso
	}
	return l, err
}

// ritornoUguale: l'aggiornamento da disfare di adesso è quello prenotato (stesso id, stesse versioni). Se no è una
// decadenza: nel frattempo un aggiornamento nuovo o un altro ritorno.
func ritornoUguale(rif aggiornamentoFatto, p prenotazione.Prenotazione) error {
	if rif.id != p.Riferimento || rif.a != p.Attuale || rif.da != p.DiPrima {
		return &decadenza{err: errors.New("l'aggiornamento da disfare non è più quello prenotato (nel frattempo c'è stato un " +
			"altro aggiornamento o un altro ritorno): se serve ancora, va prenotato di nuovo")}
	}
	return nil
}

// marcatorePasseggero dice se il controllo del marcatore può riuscire più tardi da solo: solo il tempo scaduto, il
// contesto chiuso e un errore di I/O. Tutto il resto (programma che manca, non eseguibile, non un programma, che
// esce con un errore, che risponde fuori formato o con un'altra versione) resterebbe uguale la notte dopo.
func marcatorePasseggero(err error) bool {
	return errors.Is(err, scambio.ErrTempoVersione) || errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, syscall.EIO)
}

// marcatoreDiPrima controlla che la versione di prima v dichiari il marcatore. Tempo scaduto, contesto chiuso o I/O:
// passeggero (resta per la notte dopo); tutto il resto è una decadenza, con il motivo in parole.
func marcatoreDiPrima(ctx context.Context, radice, v string) error {
	err := controllaVersioneDiPrima(ctx, radice, v)
	switch {
	case err == nil:
		return nil
	case marcatorePasseggero(err):
		return fmt.Errorf("la versione di prima %s non ha detto cosa sa fare: %w", v, err)
	case errors.Is(err, scambio.ErrSenzaCapacita):
		return &decadenza{err: fmt.Errorf("la versione di prima %s non sa mostrare l'esito di un ritorno prenotato (non "+
			"dice «%s%s»): il ritorno lo fa chi ti aiuta con GestRip dalla console", v, scambio.PrefissoCapacita, scambio.CapacitaPrenotazione)}
	case errors.Is(err, scambio.ErrVersioneDiversa):
		return &decadenza{err: fmt.Errorf("il programma della versione di prima %s dice di essere un'altra versione (%v): "+
			"il ritorno si fa a mano, insieme a chi ti aiuta con GestRip", v, err)}
	case errors.Is(err, fs.ErrNotExist):
		return &decadenza{err: fmt.Errorf("il programma della versione di prima %s non c'è più: il ritorno si fa a mano, "+
			"insieme a chi ti aiuta con GestRip", v)}
	}
	// Non eseguibile (EACCES), non un programma (ENOEXEC), uscito con un errore (*exec.ExitError), uscita fuori
	// formato (scambio.ErrUscitaVersione) e il resto.
	return &decadenza{err: fmt.Errorf("il programma della versione di prima %s non si può lanciare o non risponde come "+
		"deve (%v): il ritorno si fa a mano, insieme a chi ti aiuta con GestRip", v, err)}
}

// ambienteDelRitornoNotte è la copia dell'ambiente con cui notte fa il ritorno prenotato p: il tetto prima della
// richiesta (tettoNotte), la regola dell'orario del ritorno prenotato, sotto i lucchetti il ricontrollo del ritorno e
// del marcatore, e la prenotazione tolta appena il giornale è iniziato (iniziato diventa vero). Tetto e attesa
// (a.attesa) sono quelli che TimeoutStartSec deve coprire (tempoMassimoRitornoNotte, un test).
func (a *ambienteAggiorna) ambienteDelRitornoNotte(file string, p prenotazione.Prenotazione, iniziato *bool) ambienteAggiorna {
	b := *a
	b.tettoPrimaDellaRichiesta = tettoNotte
	b.finestra = finestraDelRitornoPrenotato
	b.controlloDelRitorno = func(ctx context.Context, rif aggiornamentoFatto) error {
		if err := ritornoUguale(rif, p); err != nil {
			return err
		}
		return marcatoreDiPrima(ctx, a.radice, rif.da)
	}
	b.dopoInizia = func() error {
		*iniziato = true
		return togliPrenotazione(file)
	}
	return b
}

// notteRitorno è gestrip notte con il ritorno prenotato (p, letto da notte con i suoi byte letti; adesso è l'ora dell'inizio di notte). Ordine:
//
//  1. lucchetto della cartella dei download (creata se non c'è), tenuto fino alla fine; occupato o non preso per un
//     errore di disco o permessi: rifiuto passeggero senza scrivere niente (rimandaSenzaLucchetto); una cartella che
//     non è vera: la prenotazione decade (vedi decadi); sotto il lucchetto la prenotazione si rilegge, e se è cambiata stanotte niente;
//  2. giornale fermo, o aggiornamento da disfare (aggiornamentoDaDisfare) che non c'è più o non è quello prenotato:
//     la prenotazione decade; una lettura non riuscita per permessi o I/O la rimanda;
//  3. la chiavetta dell'unità (come per l'aggiornamento);
//  4. il giro di gestrip torna-indietro -conferma (tornaIndietro su una copia dell'ambiente) con tetto, la finestra
//     della regola del ritorno prenotato, sotto i lucchetti il ricontrollo del ritorno e del marcatore della versione
//     di prima (controlloDelRitorno) e la prenotazione tolta appena il giornale è iniziato.
//
// Destino: rifiuto con il lucchetto preso e prima dell'inizio del giornale → resta con l'ultimo tentativo; una
// *decadenza (aggiornamento da disfare cambiato o sparito, copia di prima sparita o in WAL, versione di prima tolta o
// senza marcatore) o il giornale fermo → decade; dopo l'inizio del giornale non c'è più, e l'esito è nel giornale.
// Codici d'uscita di torna-indietro.
func (a *ambienteAggiorna) notteRitorno(ctx context.Context, out io.Writer, file string, letti []byte, p prenotazione.Prenotazione, adesso time.Time) error {
	dati := filepath.Dir(a.db)
	if primaDelLucchettoNotte != nil {
		primaDelLucchettoNotte()
	}
	ld, err := bloccaDownloadCreando(dati)
	if errors.Is(err, prenotazione.ErrInUso) {
		return a.rimandaSenzaLucchetto(out, p, errors.New("la cartella dei download degli aggiornamenti era in uso (un "+
			"controllo degli aggiornamenti o un'altra operazione)"))
	}
	if errors.Is(err, errCartellaNonVera) {
		return a.decadi(out, file, letti, p, err.Error())
	}
	if err != nil {
		return a.rimandaSenzaLucchetto(out, p, err)
	}
	defer func() { _ = ld.Close() }() // solo il lucchetto: tenuto fino all'esito
	q, dopo, err := leggiPrenotazioneNotte(file)
	if err != nil || !q.presente || !q.Attiva() {
		return q.niente(out, err)
	}
	if !bytes.Equal(letti, dopo) {
		return errCambiataAdesso
	}
	if dataSballata(p, adesso) {
		return a.decadi(out, file, letti, p, motivoDataSballata)
	}
	if s := giornale.Leggi(dati).Stato; s.Fermo() {
		return a.giornaleFermo(out, file, letti, p, s)
	}
	rif, err := a.aggiornamentoDaDisfare()
	if err == nil {
		err = ritornoUguale(rif, p)
	}
	if d := (*decadenza)(nil); errors.As(err, &d) {
		return a.decadi(out, file, letti, p, d.motivo())
	} else if err != nil {
		return a.rimanda(out, file, letti, p, err) // una lettura non riuscita per permessi o I/O
	}
	if err := a.chiavettaDellaNotte(); err != nil {
		return a.rimanda(out, file, letti, p, err)
	}
	_, _ = fmt.Fprintf(out, "Ritorno prenotato da %s il %s: dalla versione %s alla %s.\n", p.Utente,
		clock.Formatta(p.Quando, "02/01/2006 alle 15:04"), p.Attuale, p.DiPrima)

	iniziato := false
	b := a.ambienteDelRitornoNotte(file, p, &iniziato)
	err = b.tornaIndietro(ctx, tornaindietro.Parola, true, out)
	if iniziato || err == nil {
		return a.rimettiSeAltroServe(out, file, p, err)
	}
	if d := (*decadenza)(nil); errors.As(err, &d) {
		return a.decadi(out, file, letti, p, d.motivo())
	}
	if f := (*giornale.ErrFermo)(nil); errors.As(err, &f) {
		return a.giornaleFermo(out, file, letti, p, f.Lettura.Stato)
	}
	return a.rimanda(out, file, letti, p, err)
}
