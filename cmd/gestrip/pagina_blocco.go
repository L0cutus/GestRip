package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/web"
)

// La pagina di blocco (slice 277, D-274): con il giornale fermo, o con il database rovinato (slice 288), serve, invece di uscire, tiene
// aperte le due facce con una pagina che dice che cosa è successo. Non apre il database, non prende lucchetti e non scrive niente. Non
// passa mai da qui al programma vero: quando il giornale, lo stato dell'aiutante, il database o il file di configurazione cambiano, e comunque ogni dieci
// minuti, esce con un errore, systemd lo riavvia e decide da capo.

// ogniQuantoIlBlocco è l'attesa fra due sguardi al giornale e allo stato.
const ogniQuantoIlBlocco = 5 * time.Second

// sguardiDelBlocco: dopo tanti sguardi senza un cambio, dieci minuti, si esce lo stesso. Un intoppo passeggero può non lasciare
// tracce nei due file (una lettura non riuscita all'avvio, una richiesta di ripresa tolta e mai provata, current rimesso a posto
// a mano), e allora solo un avvio nuovo fa ripartire GestRip. Meno dei 20 minuti che la pagina dice di aspettare; e uno ogni dieci
// minuti non arriva ai riavvii che l'aiutante conta nella sua attesa (scambio.RiavviiMassimi in scambio.TempoAvvio).
const sguardiDelBlocco = 120

// errFermoCambiato è l'uscita per un cambio: un errore, perché systemd riavvia solo quelli (Restart=on-failure).
var errFermoCambiato = errors.New("il giornale delle operazioni, lo stato dell'aiutante, il database o il file di configurazione è cambiato: chiudo la pagina " +
	"di blocco e ricomincio dall'avvio")

// errBloccoDaRifare è l'uscita dopo sguardiDelBlocco.
var errBloccoDaRifare = errors.New("GestRip è ancora fermo: chiudo la pagina di blocco e riprovo dall'avvio")

// vuoleLaPagina: non «in corso», dove serve deve uscire perché l'aiutante conta le uscite di una versione che non parte.
func vuoleLaPagina(s giornale.Stato) bool {
	return s == giornale.Interrotta || s == giornale.FallitaSenzaRitorno || s == giornale.Illeggibile
}

// ilFermo è com'erano i due file a cui guarda la pagina di blocco.
type ilFermo struct{ giornale, stato string }

// guardaIlFermo legge i byte e basta. Non giornale.Leggi: quello prova i lucchetti, e un comando del tecnico nello stesso istante
// li troverebbe occupati.
func guardaIlFermo(db, fileStato string) ilFermo {
	return ilFermo{comeSta(filepath.Join(filepath.Dir(db), giornale.NomeGiornale)), comeSta(fileStato)}
}

// fileAssente è comeSta di un file che non c'è.
const fileAssente = "assente"

// comeSta dà il contenuto di un file. Anche «non c'è», «non si legge» e «non è un file» sono valori: conta solo se cambiano.
func comeSta(file string) string {
	fi, err := os.Lstat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fileAssente
	case err != nil:
		return "errore: " + err.Error()
	case !fi.Mode().IsRegular():
		return "non è un file: " + fi.Mode().String()
	}
	// O_NONBLOCK: se nel frattempo è diventato una pipe non si resta appesi.
	f, err := os.OpenFile(file, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "errore: " + err.Error()
	}
	defer func() { _ = f.Close() }() // solo lettura
	b, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil {
		return "errore: " + err.Error()
	}
	return "letto: " + string(b)
}

// mostraIlBlocco tiene aperta la pagina di blocco. fermo è l'errore con cui serve sarebbe uscito, e con cui esce se la pagina non si
// può mostrare. cambiato si guarda anche subito: fra la partenza e l'apertura può essere già successo.
func mostraIlBlocco(ctx context.Context, o opzioniServe, conf apparecchio.Configurazione, avvisi io.Writer, b web.Blocco,
	fermo error, cambiato func() bool) error {
	senzaPagina := func(err error) error {
		_, _ = fmt.Fprintf(avvisi, "gestrip: la pagina di blocco non si può mostrare: %v\n", err)
		return fermo
	}
	if err := controllaFacce(o, conf, avvisi); err != nil {
		return senzaPagina(err)
	}
	interna, pubblica, err := web.PagineDiBlocco(b)
	if err != nil {
		return senzaPagina(err)
	}
	// Prima di aprire: chi legge il registro trova il motivo anche se la pagina resta su per giorni. Il database rovinato c'è già, una
	// volta sola e con il suo dettaglio.
	if b.Motivo != web.BloccoDatabaseRovinato {
		_, _ = fmt.Fprintf(avvisi, "gestrip: %v\n", fermo)
	}
	li, lp, err := apriFacce(o)
	if err != nil {
		return senzaPagina(err)
	}
	accese := accendiFacce(li, lp, interna, pubblica)
	_, _ = fmt.Fprintf(avvisi, "gestrip: GestRip resta fermo, mostro la pagina di blocco: interna %s, pubblica %s\n", li.Addr(), lp.Addr())
	if o.conBlocco != nil {
		o.conBlocco(li.Addr(), lp.Addr())
	}

	aspetta := o.aspettaBlocco
	if aspetta == nil {
		aspetta = func(ctx context.Context) bool { return aspettaPer(ctx, ogniQuantoIlBlocco) }
	}
	ctxGiro, fermaGiro := context.WithCancel(ctx)
	var giro sync.WaitGroup
	defer giro.Wait()
	defer fermaGiro()
	basta := make(chan error, 1)
	giro.Go(func() {
		for range sguardiDelBlocco {
			if cambiato() {
				basta <- errFermoCambiato
				return
			}
			if !aspetta(ctxGiro) {
				return
			}
		}
		basta <- errBloccoDaRifare
	})
	select {
	case <-ctx.Done():
		return accese.spegni()
	case err := <-accese.cadute:
		accese.chiudi()
		return senzaPagina(err)
	case perché := <-basta:
		err := accese.spegni()
		if ctx.Err() != nil {
			return err // fermato nello stesso momento: è uno stop
		}
		return perché // si esce comunque, anche se una richiesta non è finita
	}
}

// bloccoConfigurazione è quello che la pagina dice del file di configurazione che manca (slice 292, D-298). Nessun comando: rilanciare la
// posa non basta, e il file si rimette a mano.
func bloccoConfigurazione(percorso string) web.Blocco {
	return web.Blocco{Motivo: web.BloccoConfigurazioneMancante, Dettagli: "manca " + corto(percorso) + ": " + apparecchio.ComeRimetterlo}
}

// bloccoPer è quello che la pagina dice di un giornale fermo.
func bloccoPer(let giornale.Lettura, db string) web.Blocco {
	b := web.Blocco{Comando: visibile(comandoStato(db)), Dettagli: dettagliDelBlocco(let.Reg)}
	switch let.Stato {
	case giornale.Interrotta:
		b.Motivo = web.BloccoInterrotto
	case giornale.FallitaSenzaRitorno:
		b.Motivo = web.BloccoNonRiuscito
	}
	return b
}

// dettagliDelBlocco è la riga per chi interviene: «aggiornamento dalla 1.4.0 alla 1.5.0, iniziato il 12 marzo alle 23:00, fermo
// durante «avvio e controllo»». Quello che manca si omette. Il giornale lo scrive l'utente del servizio: ogni pezzo è reso
// visibile e accorciato.
func dettagliDelBlocco(r *giornale.Registrazione) string {
	if r == nil {
		return ""
	}
	s := corto(r.Operazione)
	if r.Da != "" {
		s += " dalla " + corto(r.Da)
	}
	if r.A != "" {
		s += " alla " + corto(r.A)
	}
	if r.Iniziata != nil {
		t := clock.Locale(*r.Iniziata)
		s += fmt.Sprintf(", iniziato il %d %s alle %s", t.Day(), mesiDelBlocco[t.Month()-1], t.Format("15:04"))
	}
	if r.Passo >= 1 && r.Passo <= len(r.Passi) {
		s += ", fermo durante «" + corto(r.Passi[r.Passo-1]) + "»"
	}
	return s
}

var mesiDelBlocco = strings.Fields("gennaio febbraio marzo aprile maggio giugno luglio agosto settembre ottobre novembre dicembre")

// corto è visibile su al più 80 caratteri.
func corto(s string) string {
	if utf8.RuneCountInString(s) > 80 {
		s = string([]rune(s)[:80]) + "…"
	}
	return visibile(s)
}
