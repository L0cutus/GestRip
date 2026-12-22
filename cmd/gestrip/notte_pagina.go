package main

// «Aggiorna stanotte» in serve (slice 213b, D-229): la prenotazione del titolare dalla pagina «Aggiornamenti»
// (web.PrenotazioneNotte) e la parte della pagina che la legge. Il file è prenotazione.json nella cartella dei dati;
// lo scrive serve con il lucchetto della cartella dei download preso (lo stesso che tiene gestrip notte per tutto il
// giro: così il titolare non cambia né annulla una prenotazione mentre sta partendo), con la riga d'audit nella stessa
// transazione chiusa dopo il file. Dalla slice 215b (D-231) anche il ritorno prenotato dalla pagina «Torna alla
// versione di prima» (ritornoDiServe, web.RitornoNotte), con lo stesso file e lo stesso lucchetto: una prenotazione
// sola alla volta.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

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
// legge non si sovrascrive (la guarda il tecnico).
func (s *prenotazioneDiServe) Prenota(ctx context.Context, v string, a audit.Contesto) error {
	if p, ok := s.pronto(); !ok || p != v {
		return prenotazione.ErrNonPronta
	}
	lascia, err := s.blocca()
	if err != nil {
		return err
	}
	defer lascia()
	file := prenotazione.Percorso(s.dati)
	if q, presente, err := prenotazione.Leggi(file); err != nil {
		return err
	} else if presente && q.Attiva() && q.Operazione != prenotazione.OperazioneAggiorna {
		return prenotazione.ErrAltraOperazione
	}
	sha, err := prenotazione.ImprontaManifest(filepath.Join(cartellaDownload(s.dati), v))
	if err != nil {
		return fmt.Errorf("%w: %w", prenotazione.ErrNonPronta, err)
	}
	p := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: v, SHA256: sha, Utente: a.Attore,
		Quando: s.orologio.Adesso()}
	return s.conAudit(ctx, a, azionePrenotata, v, map[string]any{"version": v, "sha256": sha}, func() error {
		return prenotazione.Scrivi(file, p)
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
	togli := func() error { return prenotazione.Togli(file) }
	if op == prenotazione.OperazioneTornaIndietro {
		return s.conAudit(ctx, a, azioneRitornoAnnullato, p.Attuale, map[string]any{"version": p.Attuale,
			"previous_version": p.DiPrima, "reference": p.Riferimento, "lapsed": !p.Attiva()}, togli)
	}
	return s.conAudit(ctx, a, azioneAnnullata, p.Versione, map[string]any{"version": p.Versione, "lapsed": !p.Attiva()}, togli)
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
// (ricalcolati adesso: sono quelli del momento della prenotazione). Dà la versione di prima.
func (r *ritornoDiServe) Prenota(ctx context.Context, a audit.Contesto, visto web.RitornoVisto) (string, error) {
	s := r.prenotazioni
	l, err := bloccaDownloadCreando(s.dati)
	if err != nil {
		return "", err
	}
	defer func() { _ = l.Close() }() // solo il lucchetto
	file := prenotazione.Percorso(s.dati)
	if q, presente, err := prenotazione.Leggi(file); err != nil {
		return "", err
	} else if presente && q.Attiva() {
		if q.Operazione == prenotazione.OperazioneTornaIndietro {
			return "", prenotazione.ErrGiàPrenotata
		}
		return "", prenotazione.ErrAltraOperazione
	}
	ap := r.torna.Anteprima(ctx)
	switch {
	case ap.Niente != "":
		return "", fmt.Errorf("%w: %s", prenotazione.ErrNonDisfacibile, ap.Niente)
	case ap.Conteggi != tornaindietro.ConteggiFatti:
		return "", fmt.Errorf("%w: i conteggi di cosa si perde non si sono potuti fare", prenotazione.ErrNonDisfacibile)
	case ap.Riferimento != visto.Riferimento || ap.DiPrima != visto.DiPrima:
		return "", fmt.Errorf("%w: la situazione è cambiata dopo che la pagina è stata aperta", prenotazione.ErrNonDisfacibile)
	}
	if err := controllaVersioneDiPrima(ctx, r.torna.a.radice, ap.DiPrima); errors.Is(err, scambio.ErrSenzaCapacita) {
		return "", fmt.Errorf("%w: %w", prenotazione.ErrSenzaMarcatore, err)
	} else if err != nil && !marcatorePasseggero(err) {
		// Un'altra versione, programma che manca o fuori formato, non si lancia: come di notte, non può tornare da sola.
		return "", fmt.Errorf("%w: %w", prenotazione.ErrDiPrimaNonVa, err)
	} else if err != nil {
		return "", err
	}
	p := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneTornaIndietro, Riferimento: ap.Riferimento,
		Attuale: ap.Adesso, DiPrima: ap.DiPrima, Utente: a.Attore, Quando: s.orologio.Adesso()}
	conti := make([]map[string]any, 0, len(ap.Perdite.Voci))
	for _, v := range ap.Perdite.Voci {
		conti = append(conti, map[string]any{"what": v.Cosa, "now": v.Adesso, "before": v.Prima})
	}
	dati := map[string]any{"version": ap.Adesso, "previous_version": ap.DiPrima, "reference": ap.Riferimento,
		"counts": conti, "events_after": ap.Perdite.EventiDopo}
	if err := s.conAudit(ctx, a, azioneRitornoPrenotato, ap.Adesso, dati, func() error {
		return prenotazione.Scrivi(file, p)
	}); err != nil {
		return "", err
	}
	return ap.DiPrima, nil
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

// conAudit scrive la riga d'audit e cambia il file nella stessa transazione: prima la riga, poi il file, poi il
// commit. Se il file non cambia la transazione si annulla; se il commit non riesce si rimettono i byte di prima del
// file (o lo si toglie), così file e audit non si contraddicono.
func (s *prenotazioneDiServe) conAudit(ctx context.Context, a audit.Contesto, azione, v string, dati map[string]any, cambia func() error) error {
	file := prenotazione.Percorso(s.dati)
	prima, err := prenotazione.LeggiByte(file)
	if err != nil {
		return err
	}
	tx, err := s.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	if err := audit.Nuovo(s.d, s.orologio).Scrivi(ctx, tx, a, azione, "update", v, "ok", dati); err != nil {
		return err
	}
	if err := cambia(); err != nil {
		return err
	}
	if err := commitPrenotazione(tx); err != nil {
		var errR error
		if prima == nil {
			errR = prenotazione.Togli(file)
		} else {
			errR = prenotazione.ScriviByte(file, prima)
		}
		return errors.Join(fmt.Errorf("audit della prenotazione: %w", err), errR)
	}
	return nil
}

// testoPrenotazioneIlleggibile è il problema della pagina con una prenotazione che non si legge (mai il contenuto).
const testoPrenotazioneIlleggibile = "la prenotazione per la notte (aggiornamento o ritorno) non si legge, quindi " +
	"stanotte non parte niente: chiedi al tecnico"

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
