package main

// «Aggiorna stanotte» in serve (slice 213b, D-229): la prenotazione del titolare dalla pagina «Aggiornamenti»
// (web.PrenotazioneNotte) e la parte della pagina che la legge. Il file è prenotazione.json nella cartella dei dati;
// lo scrive serve con il lucchetto della cartella dei download preso (lo stesso che tiene gestrip notte per tutto il
// giro: così il titolare non cambia né annulla una prenotazione mentre sta partendo), con la riga d'audit nella stessa
// transazione chiusa dopo il file. Dalla slice 215b (D-231) anche il ritorno prenotato dalla pagina «Torna alla
// versione di prima» (ritornoDiServe, web.RitornoNotte), con lo stesso file e lo stesso lucchetto: una prenotazione
// sola alla volta.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
	"github.com/L0cutus/gestrip/internal/web"
)

// Le azioni dell'audit della prenotazione (risorsa update, id la versione, come updates.ready della 213). Per il
// ritorno (215b) l'id è la versione attuale, quella installata dall'aggiornamento che si disfa.
const (
	azionePrenotata        = "updates.booked"
	azioneAnnullata        = "updates.booking_cancelled"
	azioneRitornoPrenotato = "updates.rollback_booked"
	azioneRitornoAnnullato = "updates.rollback_booking_cancelled"
)

// prenotazioneDiServe è web.PrenotazioneNotte.
type prenotazioneDiServe struct {
	// dati è la cartella dei dati (prenotazione.json e la cartella dei download).
	dati string
	// pronto è la versione scaricata e controllata del controllo degli aggiornamenti della 213 (Controllore.Pronto).
	pronto   func() (string, bool)
	d        *db.DB
	orologio clock.Orologio
}

// nuovaPrenotazioneDiServe è la prenotazione di serve con il controllo degli aggiornamenti c.
// Senza controllo (c nil, slice 215b) non c'è mai una versione pronta: resta il ritorno.
func nuovaPrenotazioneDiServe(dati string, c *aggiornamenti.Controllore, d *db.DB, o clock.Orologio) *prenotazioneDiServe {
	return &prenotazioneDiServe{dati: dati, d: d, orologio: o, pronto: func() (string, bool) {
		if c == nil {
			return "", false
		}
		p, ok := c.Pronto()
		return p.Versione, ok
	}}
}

// prenotazioniDiServe dà «Aggiorna stanotte» e «Torna indietro stanotte» di serve, con lo stesso file e lo stesso
// lucchetto. Nella copia isolata e con -senza-lavori-automatici nessuno dei due (nil). Altrimenti tutti e due, anche
// con il controllo degli aggiornamenti spento (c nil): il ritorno non dipende dal controllo, e «Aggiorna stanotte»
// allora non prenota niente (nessuna versione pronta) ma un aggiornamento prenotato prima si vede e si annulla.
func prenotazioniDiServe(dati string, c *aggiornamenti.Controllore, d *db.DB, o clock.Orologio, torna anteprimaDiServe,
	isolata, senzaLavori bool) (*prenotazioneDiServe, *ritornoDiServe) {
	if isolata || senzaLavori {
		return nil, nil
	}
	pr := nuovaPrenotazioneDiServe(dati, c, d, o)
	return pr, &ritornoDiServe{prenotazioni: pr, torna: torna}
}

// blocca prende il lucchetto della cartella dei download (occupato: prenotazione.ErrInUso), creandola se non c'è: con
// il controllo degli aggiornamenti spento può mancare, e un aggiornamento prenotato prima si deve poter annullare
// (terzo giro della 215b).
func (s *prenotazioneDiServe) blocca() (func(), error) {
	l, err := bloccaDownloadCreando(s.dati)
	if err != nil {
		return nil, err
	}
	return func() { _ = l.Close() }, nil
}

// Prenota prenota per la notte la versione v, se è quella pronta: con il lucchetto dei download, impronta del suo
// manifest, prenotazione scritta (una sola: sostituisce un aggiornamento prenotato prima e una prenotazione decaduta,
// mai un ritorno valido: prenotazione.ErrAltraOperazione) e riga updates.booked. Una prenotazione che c'è e non si
// legge non si sovrascrive (la guarda il tecnico). Dà l'istante scritto nella prenotazione (conAudit).
func (s *prenotazioneDiServe) Prenota(ctx context.Context, v string, a audit.Contesto) (time.Time, error) {
	if p, ok := s.pronto(); !ok || p != v {
		return time.Time{}, prenotazione.ErrNonPronta
	}
	lascia, err := s.blocca()
	if err != nil {
		return time.Time{}, err
	}
	defer lascia()
	file := prenotazione.Percorso(s.dati)
	if q, presente, err := prenotazione.Leggi(file); err != nil {
		return time.Time{}, err
	} else if presente && q.Attiva() && q.Operazione != prenotazione.OperazioneAggiorna {
		return time.Time{}, prenotazione.ErrAltraOperazione
	}
	sha, err := prenotazione.ImprontaManifest(filepath.Join(cartellaDownload(s.dati), v))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %w", prenotazione.ErrNonPronta, err)
	}
	p := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: v, SHA256: sha, Utente: a.Attore}
	return s.conAudit(ctx, a, azionePrenotata, v, map[string]any{"version": v, "sha256": sha}, func(adesso time.Time) error {
		p.Quando = adesso
		return scriviDiServe(file, p)
	})
}

// Annulla toglie la prenotazione dell'aggiornamento (anche decaduta), con il lucchetto dei download e la riga
// updates.booking_cancelled. Un ritorno prenotato non si tocca (prenotazione.ErrAltraOperazione).
func (s *prenotazioneDiServe) Annulla(ctx context.Context, a audit.Contesto) error {
	lascia, err := s.blocca()
	if err != nil {
		return err
	}
	defer lascia()
	return s.annulla(ctx, a, prenotazione.OperazioneAggiorna)
}

// annulla toglie la prenotazione dell'operazione op (anche decaduta), con il lucchetto già preso e la sua riga
// d'audit; con l'altra operazione prenotata non toglie niente.
func (s *prenotazioneDiServe) annulla(ctx context.Context, a audit.Contesto, op string) error {
	file := prenotazione.Percorso(s.dati)
	p, presente, err := prenotazione.Leggi(file)
	switch {
	case err != nil:
		return err
	case !presente:
		return prenotazione.ErrNessuna
	case p.Operazione != op:
		return prenotazione.ErrAltraOperazione
	}
	azione, v := azioneAnnullata, p.Versione
	dati := map[string]any{"version": p.Versione, "lapsed": !p.Attiva()}
	if op == prenotazione.OperazioneTornaIndietro {
		azione, v = azioneRitornoAnnullato, p.Attuale
		dati = map[string]any{"version": p.Attuale, "previous_version": p.DiPrima, "reference": p.Riferimento,
			"lapsed": !p.Attiva()}
	}
	_, err = s.conAudit(ctx, a, azione, v, dati, func(time.Time) error { return togliDiServe(file) })
	return err
}

// ritornoDiServe è web.RitornoNotte: «Torna indietro stanotte» della pagina «Torna alla versione di prima» (slice
// 215b, D-231). Usa il file, il lucchetto e l'audit della prenotazione di serve e l'anteprima della 215a, che fa gli
// stessi controlli di gestrip torna-indietro e i conteggi di «cosa si perde».
type ritornoDiServe struct {
	prenotazioni *prenotazioneDiServe
	torna        anteprimaDiServe
}

// Stato è la prenotazione che c'è (di qualsiasi operazione: la pagina dice anche l'altra), nil se non c'è.
func (r *ritornoDiServe) Stato(context.Context) *web.StatoPrenotazione {
	st, _ := statoDellaPrenotazione(prenotazione.Percorso(r.prenotazioni.dati))
	return st
}

// Prenota prenota il ritorno per la notte, con il lucchetto dei download preso (la cartella si crea se non c'è): niente
// prenotazione valida già presente (dell'aggiornamento: ErrAltraOperazione; del ritorno: ErrGiàPrenotata; una
// decaduta si sostituisce), l'anteprima della pagina con un aggiornamento da disfare e i conteggi fatti
// (ErrNonDisfacibile; anche se non è il ritorno che il titolare ha visto: riferimento o versione di prima diversi), la
// versione di prima che dichiara il marcatore (ErrSenzaMarcatore; controllato solo qui e di
// notte, mai a una visita della pagina), poi file e riga updates.rollback_booked con i conteggi mostrati al titolare
// (ricalcolati adesso: sono quelli del momento della prenotazione). Dà la versione di prima
// e l'istante scritto nella prenotazione (conAudit).
func (r *ritornoDiServe) Prenota(ctx context.Context, a audit.Contesto, visto web.RitornoVisto) (string, time.Time, error) {
	s := r.prenotazioni
	l, err := bloccaDownloadCreando(s.dati)
	if err != nil {
		return "", time.Time{}, err
	}
	defer func() { _ = l.Close() }() // solo il lucchetto
	file := prenotazione.Percorso(s.dati)
	if q, presente, err := prenotazione.Leggi(file); err != nil {
		return "", time.Time{}, err
	} else if presente && q.Attiva() {
		if q.Operazione == prenotazione.OperazioneTornaIndietro {
			return "", time.Time{}, prenotazione.ErrGiàPrenotata
		}
		return "", time.Time{}, prenotazione.ErrAltraOperazione
	}
	ap := r.torna.Anteprima(ctx)
	switch {
	case ap.Niente != "":
		return "", time.Time{}, fmt.Errorf("%w: %s", prenotazione.ErrNonDisfacibile, ap.Niente)
	case ap.Conteggi != tornaindietro.ConteggiFatti:
		return "", time.Time{}, fmt.Errorf("%w: i conteggi di cosa si perde non si sono potuti fare", prenotazione.ErrNonDisfacibile)
	case ap.Riferimento != visto.Riferimento || ap.DiPrima != visto.DiPrima:
		return "", time.Time{}, fmt.Errorf("%w: la situazione è cambiata dopo che la pagina è stata aperta", prenotazione.ErrNonDisfacibile)
	}
	if err := controllaVersioneDiPrima(ctx, r.torna.a.radice, ap.DiPrima); errors.Is(err, scambio.ErrSenzaCapacita) {
		return "", time.Time{}, fmt.Errorf("%w: %w", prenotazione.ErrSenzaMarcatore, err)
	} else if err != nil && !marcatorePasseggero(err) {
		// Un'altra versione, programma che manca o fuori formato, non si lancia: come di notte, non può tornare da sola.
		return "", time.Time{}, fmt.Errorf("%w: %w", prenotazione.ErrDiPrimaNonVa, err)
	} else if err != nil {
		return "", time.Time{}, err
	}
	p := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneTornaIndietro, Riferimento: ap.Riferimento,
		Attuale: ap.Adesso, DiPrima: ap.DiPrima, Utente: a.Attore}
	conti := make([]map[string]any, 0, len(ap.Perdite.Voci))
	for _, v := range ap.Perdite.Voci {
		conti = append(conti, map[string]any{"what": v.Cosa, "now": v.Adesso, "before": v.Prima})
	}
	dati := map[string]any{"version": ap.Adesso, "previous_version": ap.DiPrima, "reference": ap.Riferimento,
		"counts": conti, "events_after": ap.Perdite.EventiDopo}
	quando, err := s.conAudit(ctx, a, azioneRitornoPrenotato, ap.Adesso, dati, func(adesso time.Time) error {
		p.Quando = adesso
		return scriviDiServe(file, p)
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return ap.DiPrima, quando, nil
}

// Annulla toglie il ritorno prenotato (anche decaduto), con il lucchetto dei download e la riga
// updates.rollback_booking_cancelled; un aggiornamento prenotato non si tocca (ErrAltraOperazione).
func (r *ritornoDiServe) Annulla(ctx context.Context, a audit.Contesto) error {
	l, err := bloccaDownloadCreando(r.prenotazioni.dati)
	if err != nil {
		return err
	}
	defer func() { _ = l.Close() }() // solo il lucchetto
	return r.prenotazioni.annulla(ctx, a, prenotazione.OperazioneTornaIndietro)
}

// commitPrenotazione chiude la transazione dell'audit della prenotazione (un aggancio per i test del ripristino).
var commitPrenotazione = func(tx *sql.Tx) error { return tx.Commit() }

// Le scritture della prenotazione di serve: il cambio (scriviDiServe, togliDiServe) e i byte di prima rimessi
// (rimettiDiServe, o togliDiServe se prima il file non c'era). Agganci per i test: un errore dopo la rinomina o la
// rimozione, un ripristino che non riesce.
var (
	scriviDiServe  = prenotazione.Scrivi
	togliDiServe   = prenotazione.Togli
	rimettiDiServe = prenotazione.ScriviByte
)

// tempoMassimoCambio limita l'attesa del lucchetto di scrittura del database e l'inizio del commit. Otto secondi: più dei
// 5 di busy_timeout (internal/db), così un database occupato risponde con il suo errore, e meno dei 10 che serve aspetta
// all'arresto. Non ferma un fsync, un ripristino o un commit già cominciati: con il disco fermo serve può chiudersi prima
// che finiscano.
const tempoMassimoCambio = 8 * time.Second

// tempoCambio è il tempo che conAudit applica davvero (tempoMassimoCambio; una variabile solo per i test).
var tempoCambio = tempoMassimoCambio

// istante è un orologio fermo: la riga d'audit ha la stessa ora della prenotazione.
type istante time.Time

func (i istante) Adesso() time.Time { return time.Time(i) }

// conAudit scrive la riga d'audit e cambia il file nella stessa transazione: prima la riga, poi il file, poi il
// commit. Se il cambio o il commit non riesce la transazione si annulla e il file torna com'era (rimettiPrima), così
// file e audit non si contraddicono. Si chiama con il lucchetto dei download preso, e la transazione prende quello di
// scrittura del database: solo allora si guarda l'ora, che è una sola per il file, l'audit e chi chiama (slice 265,
// D-261). Presa prima, un'attesa a cavallo delle 23:00 farebbe dire «stasera» a una prenotazione scritta dopo. L'ora è
// troncata ai microsecondi, quelli che tiene l'audit, così i tre valori sono identici.
//
// Il browser che interrompe (ctx) ferma l'attesa del database, così il lucchetto dei download si lascia subito e non fa
// saltare il giro delle 23:00; se ha interrotto prima che la transazione ci sia non si cambia niente. Da lì in poi non
// conta più, solo tempoMassimoCambio: un'altra pagina può leggere il file appena cambiato, e un rollback
// lo rimetterebbe com'era dopo che il titolare lo ha visto.
func (s *prenotazioneDiServe) conAudit(ctx context.Context, a audit.Contesto, azione, v string, dati map[string]any,
	cambia func(adesso time.Time) error) (time.Time, error) {
	file := prenotazione.Percorso(s.dati)
	prima, err := prenotazione.LeggiByte(file)
	if err != nil {
		return time.Time{}, err
	}
	cambio, lascia := context.WithTimeout(context.WithoutCancel(ctx), tempoCambio)
	defer lascia()
	scollega := context.AfterFunc(ctx, lascia)
	defer scollega()
	tx, err := s.d.Scrittura.BeginTx(cambio, nil) // il rollback segue il contesto dato qui
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	// Prima si scollega, poi si guarda ctx: un'interruzione arrivata fin qui ferma tutto, anche se la funzione collegata
	// non è ancora partita; una dopo non conta più.
	scollega()
	if err := ctx.Err(); err != nil {
		return time.Time{}, err
	}
	adesso := s.orologio.Adesso().Truncate(time.Microsecond)
	if err := audit.Nuovo(s.d, istante(adesso)).Scrivi(cambio, tx, a, azione, "update", v, "ok", dati); err != nil {
		return time.Time{}, err
	}
	if err := cambia(adesso); err != nil {
		return time.Time{}, rimettiPrima(file, prima, err)
	}
	if err := commitPrenotazione(tx); err != nil {
		return time.Time{}, rimettiPrima(file, prima, fmt.Errorf("audit della prenotazione: %w", err))
	}
	return adesso, nil
}

// rimettiPrima rimette nel file i byte di prima (nil: lo toglie) dopo un cambio non riuscito per causa, e dà l'errore
// per la pagina: causa se il file è di sicuro com'era, se no un errore che avvolge prenotazione.ErrStatoIncerto. Un
// cambio caduto prima della rinomina o della rimozione non ha toccato il file (mai vuoto, se c'è): non si riscrive niente.
// È incerto anche quando i byte sono tornati ma è caduto l'fsync della cartella: il file adesso è quello di prima, ma
// dopo un blackout potrebbe esserci quello nuovo, e «non riuscita» sarebbe una promessa che non si può fare.
func rimettiPrima(file string, prima []byte, causa error) error {
	if adesso, err := prenotazione.LeggiByte(file); err == nil && bytes.Equal(adesso, prima) {
		return causa
	}
	var err error
	if prima == nil {
		err = togliDiServe(file)
	} else {
		err = rimettiDiServe(file, prima)
	}
	if err != nil {
		return fmt.Errorf("%w: %w; la prenotazione di prima non rimessa: %w", prenotazione.ErrStatoIncerto, causa, err)
	}
	return causa
}

// testoPrenotazioneIlleggibile è il problema della pagina con una prenotazione che non si legge (mai il contenuto). Non
// promette che stanotte non parte: un errore di lettura può passare prima delle 23:00.
const testoPrenotazioneIlleggibile = "la prenotazione per la notte (aggiornamento o ritorno) non si legge: " +
	"finché resta così non parte niente. Chiedi a chi ti aiuta con GestRip"

// partePrenotazione è il nome della parte nel registro e negli agganci dei test.
const partePrenotazione = "prenotazione"

// prenotazionePerLaPagina legge la prenotazione per la pagina: nil se non c'è.
func (s paginaAggiornamentiDiServe) prenotazionePerLaPagina() *web.StatoPrenotazione {
	st, err := statoDellaPrenotazione(prenotazione.Percorso(filepath.Dir(s.a.db)))
	if err != nil {
		s.log().Warn("aggiornamenti: pagina, prenotazione non letta", "motivo", err.Error())
	}
	return st
}

// statoDellaPrenotazione legge il file della prenotazione per le pagine: nil se non c'è; illeggibile: solo il
// problema (mai il contenuto), con l'errore per il registro. Per il ritorno Versione è la versione attuale.
func statoDellaPrenotazione(file string) (*web.StatoPrenotazione, error) {
	p, presente, err := prenotazione.Leggi(file)
	switch {
	case err != nil:
		return &web.StatoPrenotazione{Problema: testoPrenotazioneIlleggibile}, err
	case !presente:
		return nil, nil
	}
	tentativo := func(t *prenotazione.Tentativo) *web.TentativoNotte {
		if t == nil {
			return nil
		}
		return &web.TentativoNotte{Quando: t.Quando, Motivo: t.Motivo}
	}
	st := &web.StatoPrenotazione{Operazione: p.Operazione, Versione: p.Versione, Utente: p.Utente, Quando: p.Quando,
		UltimoTentativo: tentativo(p.UltimoTentativo), Decaduta: tentativo(p.Decaduta)}
	if p.Operazione == prenotazione.OperazioneTornaIndietro {
		st.Versione, st.DiPrima = p.Attuale, p.DiPrima
	}
	return st, nil
}

// prenotazioneNelloStato mette in st la prenotazione, con il tempo massimo della pagina.
func (s paginaAggiornamentiDiServe) prenotazioneNelloStato(cc context.Context, st *web.StatoAggiornamenti) {
	p, e := entro(cc, s, partePrenotazione, s.prenotazionePerLaPagina)
	if e != parteFatta {
		p = &web.StatoPrenotazione{Problema: problema(e, testoScaduto)}
	}
	st.Prenotazione = p
}

var (
	_ web.PrenotazioneNotte = (*prenotazioneDiServe)(nil)
	_ web.RitornoNotte      = (*ritornoDiServe)(nil)
)
