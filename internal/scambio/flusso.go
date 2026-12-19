package scambio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// esegui è un giro dell'aiutante. Dà l'esito registrato (aggiorna.EsitoRiuscito o aggiorna.EsitoFallito) oppure ""
// se non ha registrato niente (nessuna richiesta, richiesta illeggibile, non root, lucchetto); l'errore dice perché
// non è andata (anche con «riuscito», se dopo lo scambio non si è potuto scrivere il massimo o l'esito).
//
// Ordine: root, lucchetto, pulizia delle temporanee, richiesta (letta e tolta), current, verifica da root, versione
// della richiesta uguale a quella del manifest, copia, controllo del binario nuovo, poi e solo poi il servizio:
// ferma, scambia, avvia senza aspettare, attesa della nuova, massimo, esito. Ogni rifiuto prima della fermata non
// tocca il servizio.
func (a *ambiente) esegui(ctx context.Context) (string, error) {
	if !a.èRoot() {
		return "", ErrNonRoot
	}
	libera, err := a.prendiLucchetto()
	if errors.Is(err, ErrOccupato) {
		return "", err // la richiesta resta: la unit path riscatta quando l'altro ha finito
	}
	if err != nil {
		// Nessun giro potrà andare: la richiesta si toglie lo stesso, così la unit path non riscatta a vuoto.
		return "", errors.Join(err, a.scartaRichiesta())
	}
	defer libera()

	_, errPulizia := aggiorna.PulisciTemporanee(a.radice)
	ric, utente, err := a.leggiRichiesta()
	switch {
	case errors.Is(err, errAssente):
		return "", errPulizia
	case err != nil:
		return "", err
	}

	g := &giro{a: a, ric: ric}
	if errPulizia != nil {
		return g.fallito(errPulizia, "pulizia delle temporanee non riuscita, niente installato")
	}
	corrente, err := aggiorna.Corrente(a.radice)
	switch {
	case errors.Is(err, aggiorna.ErrNessunaCorrente):
	case err != nil:
		return g.fallito(err, "current non leggibile, niente installato")
	default:
		g.da = corrente.String()
	}

	// La verifica completa da root. Il Risultato porta il manifest decodificato dagli stessi byte di cui si è
	// controllata la firma, letti una volta sola: la copia confronta con quello, mai con il manifest sul disco.
	r, err := a.verifica(ric.Sorgente, a.programma)
	if err != nil {
		return g.fallito(err, "pacchetto rifiutato")
	}
	// Ridondante con Installa (che rifiuta un Risultato incoerente), tenuto per un messaggio chiaro.
	if v := r.Versione.String(); v != ric.Versione || r.Manifest.Versione != ric.Versione {
		return g.fallito(pubblico(fmt.Sprintf("la richiesta dice %s, il manifest firmato %s", ric.Versione, v)),
			"versione della richiesta diversa da quella del manifest")
	}
	if a.dopoVerifica != nil {
		a.dopoVerifica()
	}
	err = a.installa(a.radice, ric.Sorgente, r, a.programma, a.fileStato)
	if errors.Is(err, aggiorna.ErrInstallataSenzaFsync) {
		g.installata = true
		// Un solo nuovo tentativo: se cade ancora, current non si scambia verso una versione che un blackout potrebbe
		// far sparire.
		if errFsync := a.sincronizzaReleases(a.radice); errFsync != nil {
			return g.fallito(errors.Join(err, errFsync), "installata ma fsync di releases fallito due volte, current non cambiato")
		}
		err = nil
	}
	if err != nil {
		return g.fallito(err, "installazione non riuscita")
	}
	g.installata = true
	binario := binarioDi(a.radice, ric.Versione)
	if err := a.versione.Controlla(ctx, binario, ric.Versione, utente); err != nil {
		return g.fallito(err, "il binario nuovo non dice la sua versione, servizio non toccato")
	}
	return a.finestraDelServizio(ctx, g, binario)
}

// finestraDelServizio ferma il servizio, scambia current, avvia e aspetta la nuova. Un SIGTERM, SIGINT o SIGHUP in
// questa finestra (systemctl stop dell'aiutante, TimeoutStartSec) non lascia il servizio fermo senza esito: si avvia
// la versione a cui punta current e si registra «fallito: interrotto». SIGKILL e OOM restano scoperti.
func (a *ambiente) finestraDelServizio(ctx context.Context, g *giro, binario string) (string, error) {
	ctx, annulla := context.WithCancel(ctx)
	defer annulla()
	segnali := make(chan os.Signal, 1)
	signal.Notify(segnali, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(segnali)
	var interrotto atomic.Bool
	go func() {
		select {
		case <-segnali:
			interrotto.Store(true)
			annulla()
		case <-ctx.Done():
		}
	}()
	v := g.ric.Versione

	err := a.servizio.Ferma(ctx)
	if interrotto.Load() {
		return g.interrotto(ctx, err)
	}
	if err != nil {
		return g.fallito(errors.Join(err, a.servizio.Avvia(ctx)), "fermata del servizio non riuscita, niente scambio, riavviata la vecchia")
	}
	var nota string
	if err := a.scambia(a.radice, v); err != nil {
		// Scambia può fallire DOPO lo scambio (collegamento vecchio non tolto, fsync della radice): si guarda dove
		// punta current davvero.
		if c, errC := aggiorna.Corrente(a.radice); errC != nil || c.String() != v {
			if interrotto.Load() {
				return g.interrotto(ctx, err)
			}
			return g.fallito(errors.Join(err, a.servizio.Avvia(ctx)), "scambio di current non riuscito, riavviata la vecchia")
		}
		nota = "current scambiato ma con un errore: " + testoPerStato(err)
	}
	if interrotto.Load() {
		return g.interrotto(ctx, nil)
	}
	err = a.servizio.Avvia(ctx)
	ultimo := StatoServizio{}
	if err == nil {
		ultimo, err = a.aspettaLaNuova(ctx, binario)
	}
	if interrotto.Load() {
		return g.interrotto(ctx, err)
	}
	if err != nil {
		// D-214 risposta 5: la vecchia sui dati già migrati è vietata. Si ferma la nuova e current resta su di lei; il
		// ritorno è della 212.
		motivo := "la versione nuova non risponde: servizio fermato, current sulla nuova (ritorno della 212)"
		if ultimo.Attivo == "activating" {
			motivo = "la versione nuova era ancora in avvio dopo il tempo massimo: servizio fermato, current sulla nuova (ritorno della 212)"
		}
		return g.fallito(errors.Join(err, a.servizio.Ferma(context.WithoutCancel(ctx))), motivo)
	}
	messaggio := nota
	errMassimo := a.aggiornaMassimo(a.fileStato, v)
	if errMassimo != nil {
		errMassimo = fmt.Errorf("massimo non aggiornato: %w", errMassimo)
		messaggio = unisci(messaggio, "massimo non aggiornato: "+testoPerStato(errMassimo))
	}
	return aggiorna.EsitoRiuscito, errors.Join(errMassimo, g.registra(aggiorna.EsitoRiuscito, messaggio))
}

// aspettaLaNuova aspetta, al più a.tempoAvvio, che gestrip.service sia attivo con un processo principale, che
// /healthz risponda «ok» e che quel processo esegua proprio il binario nuovo (un altro processo potrebbe aver preso
// la porta mentre il servizio era fermo). Un servizio «failed» o un processo che non è il binario nuovo si rifiutano
// subito. Dà l'ultimo stato visto.
func (a *ambiente) aspettaLaNuova(ctx context.Context, binario string) (StatoServizio, error) {
	partenza := clock.Parti()
	var ultimo StatoServizio
	for {
		st, err := a.servizio.Stato(ctx)
		if err == nil {
			ultimo = st
			switch {
			case st.Attivo == "failed":
				return st, errors.New("il servizio è fallito all'avvio")
			case st.Attivo != "active" || st.PID <= 0:
				err = fmt.Errorf("servizio %q, processo %d", st.Attivo, st.PID)
			default:
				if err = a.salute.Prova(ctx); err == nil {
					if err := a.stessoBinario(st.PID, binario); err != nil {
						return st, fmt.Errorf("il processo del servizio non è il binario nuovo: %w", err)
					}
					return st, nil
				}
			}
		}
		if partenza.Trascorso() >= a.tempoAvvio {
			return ultimo, fmt.Errorf("tempo massimo di %v scaduto (ultimo stato %q): %w", a.tempoAvvio, ultimo.Attivo, err)
		}
		if !clock.Aspetta(ctx, a.intervalloAvvio) {
			return ultimo, ctx.Err()
		}
	}
}

// giro tiene quello che serve per registrare l'esito di una richiesta.
type giro struct {
	a   *ambiente
	ric Richiesta
	da  string
	// installata: releases/<v> l'ha creata questo giro.
	installata bool
}

func (g *giro) registra(esito, messaggio string) error {
	err := g.a.registra(g.a.fileStato, aggiorna.Scambio{Esito: esito, Id: g.ric.Id, Da: g.da, A: g.ric.Versione,
		Quando: g.a.adesso(), Messaggio: messaggio})
	if err != nil {
		return fmt.Errorf("esito non registrato: %w", err)
	}
	return nil
}

// fallito toglie releases/<v> se questo giro l'ha installata e non è mai diventata corrente (altrimenti
// MassimoInstallato la conterebbe e bloccherebbe ogni versione fino a lei), registra «fallito» con il motivo e una
// forma ridotta della causa (lo stato è leggibile da tutti), e dà l'errore intero.
func (g *giro) fallito(causa error, motivo string) (string, error) {
	if g.installata {
		v := g.ric.Versione
		if c, err := aggiorna.Corrente(g.a.radice); err != nil || c.String() != v {
			if err := g.a.togliVersione(g.a.radice, v); err != nil {
				causa = errors.Join(causa, fmt.Errorf("%s/%s non tolta: %w", aggiorna.CartellaReleases, v, err))
			}
		}
	}
	messaggio, completo := motivo, motivo
	if causa != nil {
		messaggio = motivo + ": " + testoPerStato(causa)
		completo = motivo + ": " + causa.Error()
	}
	return aggiorna.EsitoFallito, errors.Join(errors.New(completo), g.registra(aggiorna.EsitoFallito, messaggio))
}

// interrotto: un segnale nella finestra del servizio. Si avvia la versione di current (senza il contesto annullato)
// e si registra «fallito: interrotto».
func (g *giro) interrotto(ctx context.Context, causa error) (string, error) {
	ctx = context.WithoutCancel(ctx)
	quale := "nessuna"
	if c, err := aggiorna.Corrente(g.a.radice); err == nil {
		quale = c.String()
	}
	causa = errors.Join(causa, g.a.servizio.Avvia(ctx))
	return g.fallito(causa, "interrotto da un segnale: avviata la versione di current ("+quale+")")
}

// erroreDiPubblico è un errore scritto dall'aiutante stesso, senza percorsi interni: va nello stato com'è.
type erroreDiPubblico string

func (e erroreDiPubblico) Error() string { return string(e) }

func pubblico(s string) error { return erroreDiPubblico(s) }

// testoPerStato è la forma di un errore che va nel file di stato (0644, leggibile da tutti): i rifiuti del pacchetto
// e gli errori dell'aiutante com'è, gli altri (errori di sistema, con i percorsi interni) ridotti; l'errore intero va
// su stderr, nel giornale di systemd.
func testoPerStato(err error) string {
	var r *pacchetto.Rifiuto
	var p erroreDiPubblico
	switch {
	case errors.As(err, &r):
		return r.Messaggio
	case errors.As(err, &p):
		return string(p)
	}
	return "errore di sistema (dettagli nel giornale di systemd)"
}

func unisci(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
