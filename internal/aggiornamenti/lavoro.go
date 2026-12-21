package aggiornamenti

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Il calendario del controllo: un giro al minuto, il controllo una volta al giorno dal minuto della macchina; se non
// riesce, al più TentativiAlGiorno volte a distanza di AttesaFraTentativi. Lo stato sta in memoria: dopo un riavvio di
// serve, passato il minuto, il controllo si rifà (una richiesta in più, innocua).
const (
	OgniQuanto         = time.Minute
	TentativiAlGiorno  = 3
	AttesaFraTentativi = 30 * time.Minute
)

// La fascia del minuto della macchina: dalle 07:00 alle 19:59, ora di Roma. Sta fuori dalla finestra d'installazione
// della D-215 (21:00–06:30 nei giorni d'apertura), così la versione è già scaricata quando la finestra si apre; nei
// giorni di chiusura la finestra è tutto il giorno e il minuto resta quello.
const (
	inizioFascia    = 7 * time.Hour
	fineFascia      = 20 * time.Hour // esclusa
	minutiFascia    = 13 * 60
	minutoSenzaId   = 13 * time.Hour
	etichettaMinuto = "gestrip: minuto del controllo degli aggiornamenti"
)

// MinutoDellaMacchina è il minuto del giorno (dalla mezzanotte) del controllo di questa macchina: HMAC-SHA256 con
// chiave l'identificativo della macchina su un'etichetta fissa, ridotto alla fascia 07:00–19:59. Stesso
// identificativo, stesso minuto; macchine diverse sono sparse sulla fascia (non tutte alla stessa ora sul server).
// L'HMAC non lascia risalire all'identificativo (come gli id per applicazione di systemd). Senza identificativo: le
// 13:00.
func MinutoDellaMacchina(id []byte) time.Duration {
	if len(id) == 0 {
		return minutoSenzaId
	}
	m := hmac.New(sha256.New, id)
	m.Write([]byte(etichettaMinuto))
	n := binary.BigEndian.Uint64(m.Sum(nil)[:8]) % minutiFascia
	return inizioFascia + time.Duration(n)*time.Minute
}

// IdentificativoMacchina è un identificativo stabile che l'installazione ha già: /etc/machine-id (quello di systemd,
// creato all'installazione del sistema), poi /var/lib/dbus/machine-id, poi il nome della macchina; nil se non c'è
// niente. Non si scrive né si manda da nessuna parte: serve solo a MinutoDellaMacchina.
func IdentificativoMacchina() []byte {
	for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if b, err := os.ReadFile(p); err == nil {
			if s := strings.TrimSpace(string(b)); s != "" && len(s) <= 128 {
				return []byte(s)
			}
		}
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return []byte(h)
	}
	return nil
}

// turno è lo stato del controllo di oggi.
type turno struct {
	giorno    clock.Data
	fatto     bool
	tentativi int
	ultimo    time.Time
}

func oraDelGiorno(t time.Time) time.Duration {
	l := clock.Locale(t)
	return time.Duration(l.Hour())*time.Hour + time.Duration(l.Minute())*time.Minute + time.Duration(l.Second())*time.Second
}

// dovuto dice se adesso il controllo è da fare.
//
// Solo nella fascia 07:00–19:59 di ogni giorno (fuori dalla finestra d'installazione della D-215): un riavvio di serve
// alle 23:00 non controlla subito, e un tentativo che cadrebbe dopo le 19:59 salta al giorno dopo, al minuto.
func (t *turno) dovuto(adesso time.Time, minuto time.Duration) bool {
	if ora := oraDelGiorno(adesso); ora < minuto || ora < inizioFascia || ora >= fineFascia {
		return false
	}
	if clock.DataDi(adesso) != t.giorno {
		return true
	}
	if t.fatto || t.tentativi >= TentativiAlGiorno {
		return false
	}
	d := adesso.Sub(t.ultimo)
	return d < 0 || d >= AttesaFraTentativi
}

// segna registra un controllo fatto adesso.
func (t *turno) segna(adesso time.Time, riuscito bool) {
	if g := clock.DataDi(adesso); g != t.giorno {
		*t = turno{giorno: g}
	}
	t.tentativi++
	t.ultimo = adesso
	t.fatto = t.fatto || riuscito
}

// controlloChiuso dice se dopo questo esito il controllo di oggi è fatto: riuscito, o rifiutato (indice o pacchetto non
// validi, rinvio, impronta o lunghezza che non tornano con l'indice: riprovare non cambia niente). Si ritentano solo
// rete, server giù, disco e cartella occupata.
func controlloChiuso(err error) bool {
	var r *pacchetto.Rifiuto
	return err == nil || errors.Is(err, ErrRifiutato) || errors.As(err, &r) || errors.Is(err, modelli.ErrRinvio) ||
		errors.Is(err, modelli.ErrImpronta) || errors.Is(err, modelli.ErrTroppoLungo)
}

// Lavoro è il lavoro in sottofondo di serve: Riprendi subito (nessuna connessione), poi un giro al minuto, il
// controllo quando è dovuto. Finisce con il contesto (lo stop di serve, che lo aspetta prima di chiudere il
// database). Un panico in un giro è solo una riga.
func (c *Controllore) Lavoro(ctx context.Context, aspetta func(context.Context, time.Duration) bool, o clock.Orologio, minuto time.Duration) {
	if err := c.Riprendi(ctx); err != nil && ctx.Err() == nil {
		c.log().Warn("aggiornamenti: versione scaricata non riletta all'avvio", "motivo", err.Error())
	}
	var t turno
	for aspetta(ctx, OgniQuanto) {
		if ctx.Err() != nil {
			return
		}
		adesso := o.Adesso()
		if !t.dovuto(adesso, minuto) {
			continue
		}
		es, err := c.controllaProtetto(ctx)
		if ctx.Err() != nil {
			return
		}
		t.segna(adesso, controlloChiuso(err))
		c.ultimo.Store(&UltimoControllo{Quando: adesso, Esito: esitoDelControllo(err), Pronta: es.Pronta})
		switch {
		case err != nil && t.fatto:
			c.log().Warn("aggiornamenti: controllo rifiutato, si riprova domani", "motivo", err.Error())
		case err != nil:
			c.log().Warn("aggiornamenti: controllo non riuscito", "tentativo", t.tentativi, "motivo", err.Error())
		case es.Pronta != "":
			c.log().Info("aggiornamenti: controllo fatto, versione pronta", "versione", es.Pronta)
		default:
			c.log().Info("aggiornamenti: controllo fatto, nessuna versione nuova")
		}
	}
}

// Esiti dell'ultimo controllo per la pagina «Aggiornamenti» (slice 216b): solo la categoria, mai il motivo, che può
// contenere l'indirizzo del server.
const (
	ControlloFatto       = "fatto"
	ControlloRifiutato   = "rifiutato"    // indice o pacchetto non validi: si riprova domani
	ControlloNonRiuscito = "non riuscito" // rete, server, disco o cartella occupata: si ritenta oggi
)

// UltimoControllo è l'ultimo controllo del lavoro di serve: ora, esito (ControlloFatto, …) e versione pronta dopo.
type UltimoControllo struct {
	Quando time.Time
	Esito  string
	Pronta string
}

// esitoDelControllo è la categoria dell'esito err di un controllo.
func esitoDelControllo(err error) string {
	switch {
	case err == nil:
		return ControlloFatto
	case controlloChiuso(err):
		return ControlloRifiutato
	}
	return ControlloNonRiuscito
}

// Ultimo è l'ultimo controllo fatto dal lavoro, se c'è. Sta in memoria: dopo un riavvio di serve non c'è finché il
// lavoro non ne fa uno. Non legge il disco né la rete.
func (c *Controllore) Ultimo() (UltimoControllo, bool) {
	if u := c.ultimo.Load(); u != nil {
		return *u, true
	}
	return UltimoControllo{}, false
}

func (c *Controllore) controllaProtetto(ctx context.Context) (es Esito, err error) {
	defer func() {
		if v := recover(); v != nil {
			c.log().Error("aggiornamenti: controllo interrotto da un panico", "tipo", fmt.Sprintf("%T", v), "stack", string(debug.Stack()))
			es, err = Esito{}, fmt.Errorf("panico (%T)", v)
		}
	}()
	return c.Controlla(ctx)
}

// L'annuncio nell'audit di una versione pronta.
const (
	AzioneAudit       = "updates.ready"
	AzioneAuditRitiro = "updates.withdrawn"
	AttoreAudit       = "scheduler"
)

// RitiroNellAudit è l'annuncio del ritiro: una riga updates.withdrawn per versione, come AnnunciaNellAudit.
func RitiroNellAudit(d *db.DB, reg *audit.Registro) func(ctx context.Context, p Pronto) error {
	return rigaUnaVolta(d, reg, AzioneAuditRitiro)
}

// AnnunciaNellAudit è l'annuncio di produzione: una riga updates.ready (risorsa update, id la versione, dati versione
// e canale) se l'audit non ne ha già una per quella versione, nella stessa transazione del controllo.
func AnnunciaNellAudit(d *db.DB, reg *audit.Registro) func(ctx context.Context, p Pronto) error {
	return rigaUnaVolta(d, reg, AzioneAudit)
}

// rigaUnaVolta scrive la riga azione per la versione se l'audit non ne ha già una.
func rigaUnaVolta(d *db.DB, reg *audit.Registro, azione string) func(ctx context.Context, p Pronto) error {
	return func(ctx context.Context, p Pronto) error {
		tx, err := d.Scrittura.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM eventi_audit WHERE azione = ? AND id_risorsa = ?`,
			azione, p.Versione).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		if err := reg.Scrivi(ctx, tx, audit.Contesto{Attore: AttoreAudit}, azione, "update", p.Versione, "ok",
			map[string]any{"version": p.Versione, "channel": p.Canale}); err != nil {
			return err
		}
		return tx.Commit()
	}
}
