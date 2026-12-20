package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/versione"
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
		return nil, "aggiornamenti_indirizzo vuoto"
	case programma == versione.Sviluppo:
		return nil, "programma di sviluppo"
	case !ciSonoChiavi():
		return nil, "nessuna chiave di firma"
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
// percorsi risolti dai collegamenti); nil se sta altrove. Occupato: rifiuto, senza toccare niente.
func bloccaSeDownload(sorgente, cart string) (*os.File, error) {
	risolta, err1 := filepath.EvalSymlinks(sorgente)
	base, err2 := filepath.EvalSymlinks(cart)
	if err1 != nil || err2 != nil || !strings.HasPrefix(risolta, base+string(filepath.Separator)) {
		return nil, nil
	}
	l, err := aggiornamenti.BloccaCartella(base)
	if errors.Is(err, aggiornamenti.ErrOccupata) {
		return nil, fmt.Errorf("la cartella dei download degli aggiornamenti (%s) è in uso: un controllo degli aggiornamenti "+
			"o un'altra installazione. Riprova fra qualche minuto. Non ho toccato niente", base)
	}
	if err != nil {
		return nil, fmt.Errorf("%w. Non ho toccato niente", err)
	}
	return l, nil
}
