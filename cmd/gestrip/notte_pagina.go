package main

// «Aggiorna stanotte» in serve (slice 213b, D-229): la prenotazione del titolare dalla pagina «Aggiornamenti»
// (web.PrenotazioneNotte) e la parte della pagina che la legge. Il file è prenotazione.json nella cartella dei dati;
// lo scrive serve con il lucchetto della cartella dei download preso (lo stesso che tiene gestrip notte per tutto il
// giro: così il titolare non cambia né annulla una prenotazione mentre sta partendo), con la riga d'audit nella stessa
// transazione chiusa dopo il file.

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
	"github.com/L0cutus/gestrip/internal/web"
)

// Le azioni dell'audit della prenotazione (risorsa update, id la versione, come updates.ready della 213).
const (
	azionePrenotata = "updates.booked"
	azioneAnnullata = "updates.booking_cancelled"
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
func nuovaPrenotazioneDiServe(dati string, c *aggiornamenti.Controllore, d *db.DB, o clock.Orologio) *prenotazioneDiServe {
	return &prenotazioneDiServe{dati: dati, d: d, orologio: o, pronto: func() (string, bool) {
		p, ok := c.Pronto()
		return p.Versione, ok
	}}
}

// blocca prende il lucchetto della cartella dei download (occupato: prenotazione.ErrInUso).
func (s *prenotazioneDiServe) blocca() (func(), error) {
	l, err := aggiornamenti.BloccaCartella(cartellaDownload(s.dati))
	if errors.Is(err, aggiornamenti.ErrOccupata) {
		return nil, prenotazione.ErrInUso
	}
	if err != nil {
		return nil, err
	}
	return func() { _ = l.Close() }, nil
}

// Prenota prenota per la notte la versione v, se è quella pronta: con il lucchetto dei download, impronta del suo
// manifest, prenotazione scritta (una sola: sostituisce quella che c'era, anche decaduta) e riga updates.booked. Una
// prenotazione che c'è e non si legge non si sovrascrive (la guarda il tecnico).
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
	if _, _, err := prenotazione.Leggi(file); err != nil {
		return err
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

// Annulla toglie la prenotazione (anche decaduta), con il lucchetto dei download e la riga updates.booking_cancelled.
func (s *prenotazioneDiServe) Annulla(ctx context.Context, a audit.Contesto) error {
	lascia, err := s.blocca()
	if err != nil {
		return err
	}
	defer lascia()
	file := prenotazione.Percorso(s.dati)
	p, presente, err := prenotazione.Leggi(file)
	switch {
	case err != nil:
		return err
	case !presente:
		return prenotazione.ErrNessuna
	}
	return s.conAudit(ctx, a, azioneAnnullata, p.Versione, map[string]any{"version": p.Versione, "lapsed": !p.Attiva()},
		func() error { return prenotazione.Togli(file) })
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
const testoPrenotazioneIlleggibile = "la prenotazione dell'aggiornamento notturno non si legge, quindi stanotte non " +
	"parte niente: chiedi al tecnico"

// partePrenotazione è il nome della parte nel registro e negli agganci dei test.
const partePrenotazione = "prenotazione"

// prenotazionePerLaPagina legge la prenotazione per la pagina: nil se non c'è.
func (s paginaAggiornamentiDiServe) prenotazionePerLaPagina() *web.StatoPrenotazione {
	p, presente, err := prenotazione.Leggi(prenotazione.Percorso(filepath.Dir(s.a.db)))
	switch {
	case err != nil:
		s.log().Warn("aggiornamenti: pagina, prenotazione non letta", "motivo", err.Error())
		return &web.StatoPrenotazione{Problema: testoPrenotazioneIlleggibile}
	case !presente:
		return nil
	}
	tentativo := func(t *prenotazione.Tentativo) *web.TentativoNotte {
		if t == nil {
			return nil
		}
		return &web.TentativoNotte{Quando: t.Quando, Motivo: t.Motivo}
	}
	return &web.StatoPrenotazione{Versione: p.Versione, Utente: p.Utente, Quando: p.Quando,
		UltimoTentativo: tentativo(p.UltimoTentativo), Decaduta: tentativo(p.Decaduta)}
}

// prenotazioneNelloStato mette in st la prenotazione, con il tempo massimo della pagina.
func (s paginaAggiornamentiDiServe) prenotazioneNelloStato(cc context.Context, st *web.StatoAggiornamenti) {
	p, e := entro(cc, s, partePrenotazione, s.prenotazionePerLaPagina)
	if e != parteFatta {
		p = &web.StatoPrenotazione{Problema: problema(e, testoScaduto)}
	}
	st.Prenotazione = p
}

var _ web.PrenotazioneNotte = (*prenotazioneDiServe)(nil)
