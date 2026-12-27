package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/pulizia"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/versione"
	"github.com/L0cutus/gestrip/internal/web"
)

// ciSonoChiavi dice se il programma ha chiavi fidate; variabile per i test.
var ciSonoChiavi = pacchetto.CiSonoChiaviDelProgramma

// controlloAggiornamenti è controlloAggiornamentiCon senza il motivo.
func controlloAggiornamenti(conf apparecchio.Configurazione, dati, programma string, d *db.DB, registro *slog.Logger) *aggiornamenti.Controllore {
	c, _ := controlloAggiornamentiCon(conf, dati, programma, d, registro)
	return c
}

// controlloAggiornamentiCon è il controllo degli aggiornamenti da internet di serve (slice 213, D-223), o nil con il
// motivo se non parte: senza aggiornamenti_indirizzo nel file dell'apparecchio, con il programma di sviluppo o senza
// chiavi fidate nel programma (fino alla D-201: ogni indice si rifiuterebbe). Allora nessuna connessione. I download
// vanno in <dati>/aggiornamenti (in negozio /var/lib/gestrip/aggiornamenti); gli annunci nell'audit del database d
// (nil: nessuno).
func controlloAggiornamentiCon(conf apparecchio.Configurazione, dati, programma string, d *db.DB, registro *slog.Logger) (*aggiornamenti.Controllore, string) {
	switch {
	case conf.IndirizzoAggiornamenti == "":
		return nil, motivoSenzaIndirizzo
	case programma == versione.Sviluppo:
		return nil, motivoSviluppo
	case !ciSonoChiavi():
		return nil, motivoSenzaChiavi
	}
	c := aggiornamenti.Nuovo(conf.IndirizzoAggiornamenti, conf.Canale(), programma, cartellaDownload(dati))
	c.Registro = registro
	if d != nil {
		reg := audit.Nuovo(d, clock.Sistema{})
		c.Annuncia, c.AnnunciaRitiro = aggiornamenti.AnnunciaNellAudit(d, reg), aggiornamenti.RitiroNellAudit(d, reg)
	}
	return c, ""
}

// cartellaDownload è la cartella dei download degli aggiornamenti accanto al database (cartella dei dati dati).
func cartellaDownload(dati string) string { return filepath.Join(dati, "aggiornamenti") }

// prontoDelControllo adatta il controllo all'interfaccia del banner della faccia (web.AggiornamentoPronto).
type prontoDelControllo struct{ c *aggiornamenti.Controllore }

func (p prontoDelControllo) Pronto() (string, string, bool) {
	x, ok := p.c.Pronto()
	return x.Versione, x.Canale, ok
}

// bloccaSeDownload prende il lucchetto della cartella dei download cart se la sorgente sta lì dentro (confronto sui
// percorsi risolti dai collegamenti); nil se sta altrove. Occupato: rifiuto, senza toccare niente. ritirata: la
// sorgente è di una versione ritirata (slice 244, D-244), solo con il lucchetto preso.
func bloccaSeDownload(sorgente, cart string) (l *os.File, ritirata bool, err error) {
	risolta, err1 := filepath.EvalSymlinks(sorgente)
	base, err2 := filepath.EvalSymlinks(cart)
	if err1 != nil || err2 != nil || !strings.HasPrefix(risolta, base+string(filepath.Separator)) {
		return nil, false, nil
	}
	l, err = aggiornamenti.BloccaCartella(base)
	if errors.Is(err, aggiornamenti.ErrOccupata) {
		return nil, false, fmt.Errorf("la cartella dei download degli aggiornamenti (%s) è in uso: un controllo degli aggiornamenti "+
			"o un'altra installazione. Riprova fra qualche minuto. Non ho toccato niente", base)
	}
	if err != nil {
		return nil, false, fmt.Errorf("%w. Non ho toccato niente", err)
	}
	return l, aggiornamenti.SottoRitirata(base, risolta), nil
}

// puliziaDeiResti è la pulizia dei resti degli aggiornamenti di serve (slice 216a, D-226) nella cartella del database
// percorso: scambio-prima, copie prima delle migrazioni, dati messi da parte a 90 giorni e, senza
// aggiornamenti_indirizzo, la cartella dei download. Audit nel database d (nil: nessuna riga).
func puliziaDeiResti(conf apparecchio.Configurazione, percorso string, d *db.DB, registro *slog.Logger) *pulizia.Pulitore {
	dati := filepath.Dir(percorso)
	p := &pulizia.Pulitore{Dati: dati, Database: filepath.Base(percorso), FileStato: scambio.FileStato,
		Download: cartellaDownload(dati), SenzaIndirizzo: conf.IndirizzoAggiornamenti == "", Registro: registro}
	if d != nil {
		p.DB, p.Audit = d, audit.Nuovo(d, clock.Sistema{})
	}
	return p
}

// messiDellaPulizia adatta la pulizia all'interfaccia del banner della faccia (web.MessiDaParteInScadenza).
type messiDellaPulizia struct{ p *pulizia.Pulitore }

func (m messiDellaPulizia) InScadenza(adesso time.Time) []web.MessaDaParte {
	var r []web.MessaDaParte
	for _, v := range m.p.InScadenza(adesso) {
		r = append(r, messaDaParteDi(v))
	}
	return r
}

// messaDaParteDi è una voce della pulizia per il banner e per la pagina «Aggiornamenti» (slice 216b): la stessa data
// di cancellazione per tutte e due.
func messaDaParteDi(v pulizia.Voce) web.MessaDaParte {
	return web.MessaDaParte{Cosa: v.Nome, Versione: v.Versione, Cancellazione: v.Cancellazione(), NonPrima: v.NonPrimaDel()}
}
