package scambio

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// esegui è un giro dell'aiutante. Dà l'esito registrato (uno degli Esito* di internal/aggiorna) oppure "" se non ha
// registrato niente (nessuna richiesta, richiesta illeggibile, non root, lucchetto, un rifiuto dopo un rientro: D-225, una
// richiesta già eseguita: D-249, uno stato rimasto con i dati in movimento o che non si legge: D-271, con il
// rifiuto nel registro per il comando che aspetta, una richiesta già nel registro: registro.go); l'errore dice perché non è andata
// (anche con «riuscito», se dopo lo scambio non si è potuto scrivere il massimo o l'esito; sempre con «ritornato»).
//
// Ordine: root, lucchetto, pulizia delle temporanee, richiesta (letta e tolta, con
// la cancellazione resa durevole: slice 250, D-247), registro dell'ultima richiesta (slice 274),
// confronto del suo id con l'ultimo scambio registrato (slice 255,
// D-249: uguale, il giro finisce senza esito), «cominciata» nel registro, potatura delle versioni vecchie (216a), current, verifica da root, versione
// della richiesta uguale a quella del manifest, copia, controllo del binario nuovo, database e spazio per la sua
// copia, poi e solo poi il servizio: ferma, copia del database di prima (binario vecchio, utente del servizio),
// scambia, avvia senza aspettare, attesa della nuova, massimo, esito; se la nuova non risponde, il ritorno
// (ritorno). Ogni rifiuto prima della fermata non tocca il servizio.
//
// La cancellazione della richiesta è durevole prima di verifica, installazione, current, database e servizio (la
// pulizia delle temporanee resta prima): se il suo fsync non riesce il giro finisce lì, con «fallito». Anche una
// pulizia o una lettura di current non riuscite finiscono il giro con «fallito». Per un torna-indietro questi tre
// «fallito» passano da rifiutaSubito (slice 254, D-251): portano il riferimento se si può controllare, e dopo
// «rientrato» o «rientro-in-corso» non si scrivono.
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
	// La potatura si fa solo senza una richiesta, o dopo averla segnata «cominciata» (slice 274): prima di una ripresa o di un
	// rifiuto sul disco non deve essere cambiato niente.
	pota := func() {
		if errPulizia == nil {
			a.potaLeVersioni()
		}
	}
	ric, utente, err := a.leggiRichiesta()
	var nonDurevole *erroreNonDurevole
	var errFsync error
	switch {
	case errors.As(err, &nonDurevole):
		errFsync = err // la richiesta è buona: l'esito si registra più sotto
	case errors.Is(err, errAssente):
		pota()
		return "", errPulizia
	case err != nil:
		return "", err
	}
	// La ripresa di un'operazione interrotta (slice 269): prima di giàEseguita, perché l'id è quello di prima e l'ultimo
	// scambio registrato può avere già lui. Con un errore prima (pulizia, fsync) non si
	// riprende, ma il tentativo conta: si riprova alla prossima accensione.
	if ric.Tipo == TipoRiprendi {
		if err := errors.Join(errPulizia, errFsync); err != nil {
			return "", fmt.Errorf("ripresa non fatta, niente toccato: %w", errors.Join(err, a.segnaTentativo(ric.Id)))
		}
		return a.riprendi(ctx, ric.Id, utente)
	}
	// vista: un giro di prima ha già cominciato o rifiutato proprio questa richiesta, o non si sa (slice 274). Resta com'è nel
	// registro, e più sotto non si esegue.
	vista, errRegistro := a.giàNelRegistro(ric.Id)
	rifiuta := func(motivo error) error {
		if vista {
			return errRegistro
		}
		return a.segnaRifiutata(ric.Id, motivo)
	}
	// Prima di ogni ramo che scrive un esito. Uno stato che non si legge neanche riprovando ferma tutto (slice 274, D-271):
	// potrebbe tornare leggibile fra poco e un esito coprirebbe un «dati-in-movimento», e non si sa nemmeno se la richiesta è già
	// stata eseguita. Assente non è un errore.
	s, presente, err := a.leggiStatoConCalma()
	if err != nil {
		motivo := StatoNonLetto(a.fileStato, err)
		return "", errors.Join(fmt.Errorf("richiesta %s non eseguita e tolta, servizio non toccato e stato non scritto: %w. Non si sa "+
			"nemmeno se la richiesta è già stata eseguita", ric.Id, motivo), errPulizia, errFsync, rifiuta(motivo))
	}
	// Lo stato di una richiesta già eseguita non si riscrive (slice 255, D-249).
	if err := giàEseguita(s.UltimoScambio, ric); err != nil {
		return "", errors.Join(err, errPulizia, errFsync, errRegistro)
	}
	// E lo stato di un'operazione ferma con i dati in movimento non si copre (slice 274, D-271).
	if err := DatiInMovimento(a.cartellaDati, s.UltimoScambio); err != nil {
		return "", errors.Join(fmt.Errorf("richiesta %s non eseguita, servizio non toccato e stato non scritto: %w", ric.Id, err),
			errPulizia, errFsync, rifiuta(err))
	}

	g := &giro{a: a, ric: ric, utente: utente, stato: s, statoPresente: presente}
	// Il comando che ha scritto la richiesta non c'è più (blackout fra la scrittura e la lettura, voce 56): non si
	// esegue niente, e se il quadro è chiaro si chiude l'operazione interrotta.
	atteso, errAtteso := a.comandoAspetta(ric.Id)
	if errAtteso == nil && !atteso {
		if err := errors.Join(errPulizia, errFsync); err != nil {
			return "", fmt.Errorf("richiesta non eseguita: il comando che l'ha scritta non c'è più; ripresa non fatta: %w",
				errors.Join(err, a.segnaTentativo(ric.Id)))
		}
		return a.riprendi(ctx, ric.Id, utente)
	}
	// Il comando aspetta, ma un giro di prima l'ha già cominciata o rifiutata, o non si sa. Niente esito nello stato: chiuderebbe
	// come se niente fosse stato toccato.
	if vista {
		return "", errors.Join(fmt.Errorf("richiesta %s già cominciata o rifiutata da un giro di prima: non eseguita, servizio non "+
			"toccato e stato non scritto", ric.Id), errRegistro, errAtteso, errPulizia, errFsync)
	}
	motivo := "non si sa se il comando che ha chiesto lo scambio aspetta ancora"
	if errAtteso == nil {
		motivo, errAtteso = "la richiesta non si riesce a segnare come cominciata", a.segnaCominciata(ric.Id)
	}
	if errAtteso != nil {
		if corrente, err := aggiorna.Corrente(a.radice); err == nil {
			g.da = corrente.String() // serve per controllare il riferimento, come qui sotto
		}
		return a.rifiutaSubito(g, errors.Join(errAtteso, errPulizia, errFsync), motivo+": niente installato, servizio "+
			"non toccato")
	}
	pota()
	if errPulizia != nil {
		causa := errors.Join(errPulizia, errFsync)
		if ric.Tipo == TipoTornaIndietro {
			// Slice 254 (D-251): current serve per controllare il riferimento; se non si legge, il riferimento resta vuoto.
			corrente, err := aggiorna.Corrente(a.radice)
			if err == nil {
				g.da = corrente.String()
			}
			causa = errors.Join(causa, err)
		}
		return a.rifiutaSubito(g, causa, "pulizia delle temporanee non riuscita, niente installato")
	}
	corrente, err := aggiorna.Corrente(a.radice)
	switch {
	case errors.Is(err, aggiorna.ErrNessunaCorrente):
	case err != nil:
		return a.rifiutaSubito(g, errors.Join(err, errFsync), "current non leggibile, niente installato")
	default:
		g.da = corrente.String()
	}
	if errFsync != nil {
		return a.rifiutaSubito(g, errFsync, "richiesta tolta ma la cancellazione non è resa durevole (fsync della sua "+
			"cartella non riuscito): niente scambio, servizio non toccato")
	}
	// gestrip torna-indietro (slice 214, D-224): niente pacchetto, niente installazione.
	if ric.Tipo == TipoTornaIndietro {
		esito, err := a.tornaIndietro(ctx, g)
		return esito, a.dopoIlFallito(ctx, g, esito, err)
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
	canale, err := a.canale()
	if err != nil {
		return g.fallito(err, "canale della macchina illeggibile nel file dell'apparecchio, niente installato")
	}
	if a.dopoVerifica != nil {
		a.dopoVerifica()
	}
	// Prima di copiare: la ripresa dopo un blackout toglie da releases solo una versione che risulta copiata da questo giro.
	if err := a.segnaInstallazione(ric.Id, ric.Versione); err != nil {
		return g.fallito(err, "segno dell'installazione non scritto, niente installato")
	}
	err = a.installa(a.radice, ric.Sorgente, r, a.programma, canale, a.fileStato)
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
	if err := a.versione.Controlla(ctx, binario, ric.Versione, "", utente); err != nil {
		return g.fallito(err, "il binario nuovo non dice la sua versione, servizio non toccato")
	}
	// La copia del database la fa il binario della versione di prima: senza current non c'è (nel programma non
	// succede, l'aiutante gira proprio da current).
	if g.da == "" {
		return g.fallito(pubblico("nessuna versione corrente"), "niente copia del database possibile, servizio non toccato")
	}
	if err := a.controllaSpazio(utente); err != nil {
		return g.fallito(err, "controllo del database e dello spazio per la sua copia non riuscito, servizio non toccato")
	}
	esito, err := a.finestraDelServizio(ctx, g, binario)
	return esito, a.dopoIlFallito(ctx, g, esito, err)
}

// finestraDelServizio ferma il servizio, scambia current, avvia e aspetta la nuova. «cambio-in-corso» si scrive prima di toccare
// current, «prova-in-corso» solo quando è durevole sulla nuova: chi avvia il servizio da fuori fa partire la nuova solo da lì in poi
// (slice 283, D-285). Un SIGTERM, SIGINT o SIGHUP in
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

	// Verifica e copia possono durare: se intanto il comando ha smesso di aspettare, il servizio non si tocca (voce 56).
	if err := a.ancoraAtteso(g.ric.Id); err != nil {
		return g.fallito(err, "niente scambio, servizio non toccato")
	}
	err := g.fermaPerIDati(ctx)
	if interrotto.Load() {
		return g.interrotto(ctx, err)
	}
	if err != nil {
		motivo, causa := motivoFermata(err, "fermata del servizio non riuscita, niente scambio, riavviata la vecchia")
		return g.fallitoPrima(ctx, causa, motivo)
	}
	// La copia del database di prima, SEMPRE (l'aiutante non sa se la nuova migrerà), a servizio fermo e prima di
	// cambiare current: è quella che il ritorno rimette al suo posto.
	err = a.copiaPrima(ctx, g)
	if interrotto.Load() {
		return g.interrotto(ctx, err)
	}
	if err != nil {
		return g.fallitoPrima(ctx, err, "copia del database di prima non riuscita o non valida, niente scambio, riavviata la vecchia")
	}
	// Prima del cambio: non c'è mai la nuova corrente senza il segno. Senza, l'aggiornamento va avanti lo stesso: manca solo il
	// permesso di tornare indietro dopo un'interruzione (slice 280, D-280).
	if err := a.segnaProva(g); err != nil {
		_, _ = fmt.Fprintf(a.registro, "gestrip: scambio: segno della prova non scritto: se si interrompe tutto non si potrà tornare "+
			"indietro da soli: %v\n", err)
	}
	// Fra la rinomina di current e il suo fsync qualcuno può avviare il servizio: la nuova migrerebbe il database con un cambio che un
	// blackout può ancora disfare (voce 72, slice 283). Finché c'è «cambio-in-corso» non parte nessuno.
	if err := g.registra(aggiorna.EsitoCambioInCorso, "sto passando dalla versione "+g.da+" alla "+v); err != nil {
		return g.fallitoPrima(ctx, err, "inizio del cambio di versione non scritto in modo sicuro nello stato, niente scambio, riavviata la vecchia")
	}
	var nota string
	if err := a.scambia(a.radice, v); err != nil {
		// L'errore dice da solo dov'è current, senza rileggerlo: cambiato ma non durevole (si annulla, prima di ogni altra
		// cosa, segnali compresi), cambiato e durevole con il collegamento vecchio rimasto (si va avanti), non cambiato.
		switch {
		case errors.Is(err, aggiorna.ErrScambioNonDurevole):
			return a.annullaLoScambio(ctx, g, err)
		case errors.Is(err, aggiorna.ErrCollegamentoVecchio):
		case interrotto.Load():
			return g.interrotto(ctx, err)
		default:
			return g.fallitoPrima(ctx, err, "scambio di current non riuscito, riavviata la vecchia")
		}
		nota = "current scambiato ma con un errore: " + testoPerStato(err)
	}
	// current è sicuro sul disco: da qui la nuova può partire. Prima di guardare i segnali, perché interrotto la avvia.
	if err := g.registra(aggiorna.EsitoProvaInCorso, "versione "+v+" corrente: si avvia e si controlla adesso"); err != nil {
		if a.siSpegne() {
			return "", spegnimento(err)
		}
		// Lo stato può dirlo lo stesso, e la nuova essere partita da fuori: rimettere solo current non basta, serve il ritorno intero.
		return a.ritorno(ctx, g, err, "inizio del controllo della versione nuova non scritto in modo sicuro nello stato, non l'ho avviata", &interrotto)
	}
	if interrotto.Load() {
		return g.interrotto(ctx, nil)
	}
	err = g.avvia(ctx)
	ultimo := StatoServizio{}
	if err == nil {
		ultimo, err = a.aspettaLaVersione(ctx, binario, RiavviiMassimi, g.ric.Id)
	}
	if errors.Is(err, errComandoMorto) { // resta «prova-in-corso»: la finisce finisciLaProva (slice 291)
		return "", fmt.Errorf("prova della versione nuova %s lasciata alla ripresa: %w", v, err)
	}
	if err != nil && !interrotto.Load() && a.siSpegne() {
		return "", spegnimento(err) // la nuova può essersi fermata un attimo prima del segnale
	}
	if err != nil && interrotto.Load() { // con la risposta già buona il segnale non conta
		return g.interrotto(ctx, err)
	}
	if err != nil {
		// D-214 risposta 5: la vecchia sui dati già migrati è vietata; si torna alla vecchia solo con il database di
		// prima (ritorno, D-222).
		motivo := "la versione nuova non risponde"
		var ciclo *erroreCiclo
		switch {
		case errors.As(err, &ciclo):
			motivo = ciclo.motivo()
		case ultimo.Attivo == "activating":
			motivo = "la versione nuova era ancora in avvio dopo il tempo massimo"
		}
		return a.ritorno(ctx, g, err, motivo, &interrotto)
	}
	messaggio := nota
	errMassimo := a.aggiornaMassimo(a.fileStato, v)
	if errMassimo != nil {
		errMassimo = fmt.Errorf("massimo non aggiornato: %w", errMassimo)
		messaggio = unisci(messaggio, "massimo non aggiornato: "+testoPerStato(errMassimo))
	}
	return aggiorna.EsitoRiuscito, errors.Join(errMassimo, g.registra(aggiorna.EsitoRiuscito, messaggio))
}

// annullaLoScambio: il cambio di current non è durevole (slice 269, D-264). La nuova non si avvia: se scrivesse nel database
// e poi mancasse la corrente, current potrebbe tornare alla vecchia con quei dati, e sembrerebbe un database mai toccato. Il
// database qui è intatto, quindi si rimette current sulla vecchia e l'esito è «fallito-prima». Se nemmeno questo cambio è
// durevole, o current non si legge, non si avvia niente: gestrip aggiorna riconosce InizioCurrentIncerto e scrive «fallita
// senza ritorno», che ferma tutte e due le versioni anche dopo un riavvio.
func (a *ambiente) annullaLoScambio(ctx context.Context, g *giro, causa error) (string, error) {
	err := a.scambia(a.radice, g.da)
	// Serve la conferma che questo cambio è sul disco: vedere current sulla vecchia non basta, può esserci tornato prima.
	if (err == nil || errors.Is(err, aggiorna.ErrCollegamentoVecchio)) && !errors.Is(err, aggiorna.ErrScambioNonDurevole) {
		return g.fallitoPrima(ctx, errors.Join(causa, err), "cambio di versione non reso durevole sul disco: nuova mai avviata, "+
			"riavviata la vecchia. Il disco va controllato")
	}
	g.installata = false // current può puntarci: releases/<v> resta
	return g.fallito(errors.Join(causa, err), aggiorna.InizioCurrentIncerto+"cambio non reso durevole sul disco, né in "+
		"avanti né indietro: nuova mai avviata, database non toccato, servizio fermo. Il disco va controllato")
}

// ritorno (slice 212, D-222): la nuova non risponde. Ordine: si ferma la nuova; «dati-in-movimento» e una seconda fermata
// (annunciaLoSpostamento, slice 274); PRIMA il database (quello di adesso e i suoi vicini da parte, la copia di prima al suo posto, fsync), POI current alla vecchia; «ritorno-in-corso»
// scritto PRIMA di avviare la vecchia (l'eccezione di serve per la vecchia lo accetta, D-220/D-222; gestrip aggiorna
// non lo prende come esito e continua ad aspettare); avvio e lo stesso controllo della nuova sul binario vecchio;
// «ritornato» solo dopo che la vecchia ha risposto. Se la vecchia non risponde si ferma e l'esito diventa «fallito».
// Se un passo prima dell'avvio non riesce il servizio resta fermo e l'esito «fallito» dice fin dove si è arrivati e dov'è
// current: sulla nuova, oppure incerto (scambiaDopoIlDatabase); gestrip aggiorna scrive «fallita senza ritorno» e serve non riparte.
// Ogni esito dopo lo spostamento dei dati porta il loro percorso (Scambio.DatiNuovi). Dopo un «fallito» a servizio fermo lo
// riaccende dopoIlFallito (slice 278), fuori da qui.
//
// I passi fino all'avvio non si interrompono con un segnale (pochi secondi; un SIGKILL resta scoperto, come nella
// 211b); un segnale durante l'attesa della vecchia la tronca: il servizio si ferma, poi «fallito» (slice 283, voce 74). Lasciato
// avviato può essere un processo della nuova partito da fuori e ancora prima del controllo del giornale: l'avvio della vecchia non fa
// niente se il servizio è già attivo, e quello si sveglierebbe a giornale chiuso. A riaccendere pensa dopoIlFallito, da current.
func (a *ambiente) ritorno(ctx context.Context, g *giro, causa error, motivo string, interrotto *atomic.Bool) (string, error) {
	fermo := context.WithoutCancel(ctx)
	// La nuova è stata corrente: releases/<v> resta installata (fallito non deve toglierla).
	g.installata = false
	if err := g.fermaPerIDati(fermo); err != nil {
		guasto := "fermata della nuova non riuscita"
		if errors.Is(err, errAltroServe) {
			guasto = altroServeInMezzo
		}
		return g.fallito(errors.Join(causa, err), motivo+"; "+guasto+": niente ritorno, database non toccato, current sulla nuova")
	}
	// Il nome dei dati da parte si decide qui, perché va nello stato prima di spostarli.
	dopo := PrefissoDopo + g.ric.Id + "-" + a.adesso().UTC().Format(FormatoTimbroDopo)
	posto := filepath.Join(a.cartellaDati, dopo)
	if guasto, err := g.annunciaLoSpostamento(fermo, posto, motivo+": la versione nuova è ferma; rimetto il database di prima e "+
		"metto da parte i dati della versione nuova in "+posto); err != nil {
		return g.fallito(errors.Join(causa, err), motivo+"; "+guasto+": niente ritorno, database non toccato, current sulla nuova")
	}
	dati := "; i dati della versione nuova sono in " + posto
	if err := a.rimettiIlDatabase(g, dopo); err != nil {
		var er *erroreRitorno
		switch {
		case errors.As(err, &er) && er.copiaAlPosto:
			return g.fallito(errors.Join(causa, err), motivo+"; ritorno non riuscito: database di prima al suo posto ma non "+
				"reso durevole, servizio fermo, current sulla nuova"+er.dove("i dati della versione nuova", posto))
		case errors.As(err, &er) && er.toccato:
			// dati_nuovi dice un file che c'è: il database se è rimasto da parte, se no un suo vicino, se no niente.
			g.datiNuovi = ""
			if n := len(er.rimasti); n > 0 {
				g.datiNuovi = posto + er.rimasti[n-1] // disfatti in ordine inverso: il database è l'ultimo
			}
			return g.fallito(errors.Join(causa, err), motivo+"; ritorno non riuscito a metà: la cartella dei dati non è più "+
				"com'era (dettagli nel giornale di systemd), servizio fermo, current sulla nuova"+
				er.dove("i dati della versione nuova", posto))
		}
		g.datiNuovi = ""
		return g.fallito(errors.Join(causa, err), motivo+"; ritorno non riuscito, database della nuova lasciato com'era, "+
			"servizio fermo, current sulla nuova")
	}
	c := g.scambiaDopoIlDatabase(g.da)
	if c.err != nil {
		return g.fallito(errors.Join(causa, c.err), c.inizio+motivo+"; database di prima rimesso al suo posto ma "+c.guasto+dati)
	}
	dati += c.nota
	if err := g.registra(aggiorna.EsitoRitornoInCorso, motivo+": database di prima rimesso e current sulla versione "+g.da+
		", che si avvia e si controlla adesso"+dati); err != nil {
		// Senza l'esito la vecchia non passerebbe il giornale: non la si avvia, gestrip aggiorna non vede esito.
		return "", errors.Join(causa, err)
	}
	if interrotto.Load() && a.siSpegne() {
		return "", errors.Join(causa, spegnimento(nil)) // la vecchia non si avvia nemmeno
	}
	err := g.avvia(fermo)
	if err == nil {
		id := g.ric.Id
		if g.ripresa {
			id = "" // il comando non c'è più, e c'è una ripresa sola per accensione: è questa
		}
		_, err = a.aspettaLaVersione(ctx, binarioDi(a.radice, g.da), senzaSoglia, id)
	}
	fatto := "ritorno fatto (versione " + g.da + ", database di prima, tutti i login annullati)"
	if errors.Is(err, errComandoMorto) { // resta «ritorno-in-corso»: lo finisce finisciIlRitorno (slice 291)
		return "", errors.Join(causa, fmt.Errorf("%s, lasciato alla ripresa: %w", fatto, err))
	}
	segnale := interrotto.Load() // una lettura sola: arrivato dopo, con la risposta già buona, non conta
	if (segnale || err != nil) && a.siSpegne() {
		return "", errors.Join(causa, spegnimento(err)) // resta «ritorno-in-corso»: lo finisce finisciIlRitorno
	}
	if g.ripresa && (segnale || ctx.Err() != nil) {
		// Nessuno aspetta l'esito: resta «ritorno-in-corso», e lo finisce la prossima accensione (finisciIlRitorno).
		return "", errors.Join(causa, err, errors.New(fatto+", ma il controllo si è interrotto: si finisce alla prossima accensione"))
	}
	if segnale {
		errF := g.ferma(fermo)
		if errR := a.lasciaAllaRipresa(fermo, g, errF, fatto); errR != nil {
			return "", errors.Join(causa, err, errR)
		}
		esito, errG := g.fallito(errors.Join(err, errF), motivo+"; "+fatto+" ma interrotto da un segnale durante il controllo della versione "+
			"di prima: "+esitoFermata(errF)+dati)
		return esito, errors.Join(causa, errG)
	}
	if err != nil {
		errF := g.ferma(fermo)
		esito, errG := g.fallito(errors.Join(err, errF), motivo+"; "+fatto+" ma la versione di prima non risponde: "+
			"servizio fermato"+dati)
		return esito, errors.Join(causa, errG)
	}
	messaggio := motivo + ": ritorno alla versione " + g.da + " con il database di prima (tutti i login annullati)" + dati
	if err := g.registra(aggiorna.EsitoRitornato, messaggio); err != nil {
		return aggiorna.EsitoRitornoInCorso, errors.Join(causa, err)
	}
	return aggiorna.EsitoRitornato, fmt.Errorf("%s: %w", messaggio, causa)
}

// lasciaAllaRipresa, dopo un segnale durante il controllo della versione di prima (errF: com'è andata la fermata), è uguale nel ritorno e
// nel torna-indietro (slice 283 e 286). Se il comando è morto nessuno chiude il giornale, e con «fallito» serve non partirebbe più: resta
// «ritorno-in-corso», e serve, riacceso, chiede la ripresa che lo finisce (finisciIlRitorno). Dà l'errore con cui chiudere il giro senza
// esito; nil se tocca a «fallito»: fermata non riuscita, comando vivo o non si sa.
func (a *ambiente) lasciaAllaRipresa(ctx context.Context, g *giro, errF error, fatto string) error {
	if atteso, err := a.comandoAspetta(g.ric.Id); errF != nil || err != nil || atteso {
		return nil
	}
	return errors.Join(errors.New(fatto+", ma il controllo si è interrotto e il comando non aspetta più: si finisce con la ripresa"),
		a.riaccendi(ctx, ""))
}

// esitoFermata è la fine del messaggio dopo una fermata del servizio: «servizio fermato», o «fermata del servizio non
// riuscita» se non è andata (revisione della 214b, BASSA 3).
func esitoFermata(errF error) string {
	if errF != nil {
		return "fermata del servizio non riuscita (servizio da controllare)"
	}
	return "servizio fermato"
}

// annunciaLoSpostamento, a servizio fermato e prima di ogni rinomina del database, è uguale nei tre giri che lo spostano
// (ritorno, torna-indietro, rientro; slice 274, D-269): scrive «dati-in-movimento» con il posto dei dati messi da parte, e
// ferma di nuovo il servizio. Fra la prima fermata e lo stato un avvio da fuori può ancora passare, con il permesso di prima;
// dopo lo stato non parte più nessuno, quindi la seconda fermata chiude la finestra. Con un errore non si sposta niente,
// g.datiNuovi torna com'era e guasto dice perché.
func (g *giro) annunciaLoSpostamento(ctx context.Context, posto, messaggio string) (guasto string, err error) {
	prima := g.datiNuovi
	g.datiNuovi, g.annunciato = posto, true
	if err = g.registra(aggiorna.EsitoDatiInMovimento, messaggio); err != nil {
		guasto = "inizio dello spostamento dei dati non scritto in modo sicuro nello stato"
	} else if err = g.ferma(ctx); err != nil {
		guasto = "seconda fermata del servizio non riuscita (servizio da controllare)"
	}
	if err != nil {
		g.datiNuovi = prima
	}
	return guasto, err
}

// cambioDopoIlDatabase è com'è andato scambiaDopoIlDatabase. Con err la versione non si avvia, e il messaggio dell'esito è
// inizio (InizioCurrentIncerto, oppure "" se current è di sicuro rimasto dov'era), poi il resto con guasto, che dice anche se il servizio è fermo. Senza err
// c'è solo nota, da aggiungere a ogni esito dopo.
type cambioDopoIlDatabase struct {
	nota, inizio, guasto string
	err                  error
}

// scambiaDopoIlDatabase porta current alla versione v quando il suo database è già al suo posto: ritorno, torna-indietro e
// rientro (slice 272, D-269). La versione si può avviare solo se il cambio è durevole: se scrivesse nel database e poi
// mancasse la corrente, current potrebbe tornare all'altra versione con quei dati. Se cade solo l'fsync se ne prova un
// secondo; qui annullare non serve, il database dell'altra versione è già da parte.
func (g *giro) scambiaDopoIlDatabase(v string) cambioDopoIlDatabase {
	a := g.a
	err := a.scambia(a.radice, v)
	nota := ""
	if errors.Is(err, aggiorna.ErrCollegamentoVecchio) {
		nota = "; current scambiato ma con un errore: " + testoPerStato(err)
	}
	c, errC := aggiorna.Corrente(a.radice)
	switch {
	case err == nil:
		return cambioDopoIlDatabase{}
	case errors.Is(err, aggiorna.ErrScambioNonDurevole):
		if errC == nil && c.String() == v {
			errF := fsyncDellaCartella(a.radice)
			if errF == nil {
				_, _ = fmt.Fprintf(a.registro, "gestrip: scambio: ATTENZIONE: %s: %v\n", aggiorna.NotaDisco, err)
				return cambioDopoIlDatabase{nota: nota + "; ATTENZIONE: " + aggiorna.NotaDisco}
			}
			err = errors.Join(err, fmt.Errorf("secondo fsync: %w", errF))
		}
	case errors.Is(err, aggiorna.ErrCollegamentoVecchio):
		return cambioDopoIlDatabase{nota: nota}
	case errC == nil && c.String() != v:
		return cambioDopoIlDatabase{guasto: "current non è tornato alla versione " + v + ": servizio fermo", err: err}
	}
	guasto := "non è certo che current resti sulla versione " + v + " dopo un blackout (il disco va controllato)"
	// Con «dati-in-movimento» serve non parte e il servizio è già fermato due volte: si ferma ancora perché nel dubbio non deve
	// girare niente, e l'esito possa dirlo.
	errF := g.ferma(context.Background())
	if errF != nil {
		guasto += ": fermata del servizio non riuscita (servizio da controllare)"
	} else {
		guasto += ": servizio fermo"
	}
	return cambioDopoIlDatabase{inizio: aggiorna.InizioCurrentIncerto, err: errors.Join(err, errC, errF), guasto: guasto}
}

// senzaSoglia: aspettaLaVersione non guarda i riavvii e aspetta fino al tempo massimo.
const senzaSoglia = 0

// erroreCiclo: la versione nuova non resta in funzione e systemd continua a riavviarla (slice 258, D-254). da e a
// sono NRestarts, il minimo visto e l'ultimo; dopo è il tempo passato dall'inizio dell'attesa.
type erroreCiclo struct {
	da, a int
	dopo  time.Duration
}

// Error porta i numeri di systemd: va nel giornale accanto al motivo.
func (e *erroreCiclo) Error() string {
	return fmt.Sprintf("ciclo di riavvii: NRestarts da %d a %d, servizio «activating» senza processo", e.da, e.a)
}

// motivo è il testo per l'esito.
func (e *erroreCiclo) motivo() string {
	return fmt.Sprintf("la versione nuova non resta in funzione: %d riavvii in %.0f secondi", e.a-e.da, e.dopo.Seconds())
}

// aspettaLaVersione aspetta, al più a.tempoAvvio, che gestrip.service sia attivo con un processo principale, che
// /healthz risponda «ok» e che quel processo esegua proprio il binario dato (la nuova nel giro, la vecchia dopo il
// ritorno: un altro processo potrebbe aver preso la porta mentre il servizio era fermo). Un servizio «failed» o un
// processo che non è quel binario si rifiutano subito. Dà l'ultimo stato visto.
//
// Con soglia sopra zero (slice 258, D-254) finisce prima, con un *erroreCiclo, anche quando in una stessa risposta di
// systemd il servizio è «activating», «auto-restart», senza processo e i riavvii contati da quando si aspetta sono almeno
// soglia. «auto-restart» è l'attesa dopo un avvio fallito; il conto sale già con «auto-restart-queued», quando l'avvio dopo,
// magari sano, deve ancora partire: lì si aspetta. Un servizio che esce subito con errore aspetta il riavvio dopo e non diventa mai «failed». Si conta dal minimo visto
// durante l'attesa, mai il valore assoluto (StatoServizio); con un processo vivo, che potrebbe migrare il database, o senza
// il conto si aspetta. La soglia si accende solo per la versione nuova dopo un aggiornamento: dopo c'è il ritorno. Le
// altre attese passano senzaSoglia, per lasciare a una versione buona tutto il tempo di riprendersi.
//
// Con id, quello della richiesta, finisce prima anche con errComandoMorto (slice 291, D-293): vedi restaIlBlocco. Servono due sguardi
// interi di fila sullo stesso processo, così tutto è riletto subito prima di smettere. Le riprese e il rientro passano "".
func (a *ambiente) aspettaLaVersione(ctx context.Context, binario string, soglia int, id string) (StatoServizio, error) {
	partenza := clock.Parti()
	var ultimo StatoServizio
	minimo := -1  // i riavvii più bassi visti in questa attesa; -1: non ancora noti
	bloccato := 0 // il processo che allo sguardo prima mostrava la pagina di blocco con il comando morto; 0: nessuno
	for {
		prima := bloccato
		bloccato = 0
		st, err := a.servizio.Stato(ctx)
		if err == nil {
			ultimo = st
			if st.RiavviiNoti && (minimo < 0 || st.Riavvii < minimo) {
				minimo = st.Riavvii
			}
			switch {
			case st.Attivo == "failed":
				return st, errors.New("il servizio è fallito all'avvio")
			case soglia > 0 && st.Attivo == "activating" && st.Sotto == "auto-restart" && st.PID == 0 && st.RiavviiNoti && st.Riavvii-minimo >= soglia:
				return st, &erroreCiclo{da: minimo, a: st.Riavvii, dopo: partenza.Trascorso()}
			case st.Attivo != "active" || st.PID <= 0:
				err = fmt.Errorf("servizio %q, processo %d", st.Attivo, st.PID)
			default:
				if err = a.salute.Prova(ctx); err == nil {
					if err := a.stessoBinario(st.PID, binario); err != nil {
						return st, fmt.Errorf("il processo del servizio non è il binario atteso: %w", err)
					}
					return st, nil
				}
				if id != "" && a.restaIlBlocco(id, err) {
					if prima == st.PID {
						return st, errors.Join(errComandoMorto, err)
					}
					bloccato = st.PID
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

// errComandoMorto: il comando che aspettava l'esito è morto e serve mostra la pagina di blocco. Aspettare ancora non serve: serve ha già
// chiesto la ripresa, e la unit path fa ripartire l'aiutante appena questo giro finisce (slice 291, voce 92).
var errComandoMorto = errors.New("il comando che aspettava l'esito non c'è più e GestRip mostra la pagina di blocco: nessun esito, si finisce " +
	"con la ripresa")

// restaIlBlocco, a servizio attivo e con errSalute appena avuto da /healthz: ha risposto 503, il comando di id è morto di sicuro, nessun
// serve tiene il database e la richiesta «riprendi» di id è già lì. Il 503 da solo non basta: lo dà anche un serve partito che non legge il database, ma quello tiene il
// lucchetto, o non lo conosce (prima della 285, dopo un torna-indietro) e allora non ha chiesto niente: la richiesta la scrive solo un serve
// fermato dal giornale. Senza, dopo questo giro non finirebbe nessuno. Ogni errore e ogni dubbio, anche il file del lucchetto che manca, valgono no: si aspetta come sempre.
func (a *ambiente) restaIlBlocco(id string, errSalute error) bool {
	var r *erroreSalute
	if !errors.As(errSalute, &r) || r.codice != http.StatusServiceUnavailable {
		return false
	}
	if atteso, err := a.comandoAspetta(id); err != nil || atteso {
		return false
	}
	l, err := giornale.EscludiServe(a.cartellaDati)
	return err == nil && l.Rilascia() == nil && a.ripresaChiesta(id)
}

// giro tiene quello che serve per registrare l'esito di una richiesta.
type giro struct {
	a   *ambiente
	ric Richiesta
	da  string
	// utente è l'utente del servizio (il proprietario della cartella della richiesta).
	utente Utente
	// stato (e se c'era) è quello letto all'inizio del giro: con il lucchetto preso lo scrive solo questo giro.
	stato         aggiorna.Stato
	statoPresente bool
	// installata: releases/<v> l'ha creata questo giro e non è mai diventata corrente.
	installata bool
	// copia: la copia del database di prima come l'ha controllata copiaPrima (il ritorno la vuole uguale).
	copia infoFile
	// datiNuovi: il percorso dei dati della nuova messi da parte dal ritorno ("" prima); va in ogni esito dopo.
	// Nel rientro è già la cartella vera, e resta anche se non si sposta niente.
	datiNuovi string
	// annunciato: si è provato a scrivere «dati-in-movimento» (annunciaLoSpostamento).
	annunciato bool
	// scritto: l'ultimo esito è nello stato, durevole.
	scritto bool
	// fermato: l'ultimo comando dato al servizio è una fermata riuscita (ferma e avvia).
	fermato bool
	// ripresa: il giro finisce un aggiornamento interrotto (slice 280): il comando non c'è più.
	ripresa bool
	// segno (o errSegno): il segno della prova come l'ha letto quadroInProva. Una lettura sola: due potrebbero non concordare.
	segno    segnoProva
	errSegno error
	// riferimento: nel torna-indietro (slice 214), l'id dell'aggiornamento da disfare, solo dopo averlo controllato;
	// va in ogni esito dopo (aggiorna.Scambio.Riferimento).
	riferimento string
	// saltati: le voci dell'archivio media non collegate dal torna-indietro (non file normali dell'utente del servizio).
	saltati int
	// attuale: nel torna-indietro, il database dell'attuale come l'hanno visto i controlli (dispositivo e inode): il
	// rientro (slice 214b) lo rimette al suo posto solo se in messi-da-parte c'è ancora lui.
	attuale infoFile
	// messo: nel torna-indietro, gestrip.db e i vicini dell'attuale come sono arrivati nella cartella messa da parte
	// (suffisso → dispositivo e inode); il rientro rimette esattamente questi.
	messo map[string]infoFile
}

func (g *giro) ferma(ctx context.Context) error {
	err := g.a.servizio.Ferma(ctx)
	g.fermato = err == nil
	return err
}

func (g *giro) avvia(ctx context.Context) error {
	g.fermato = false
	return g.a.avviaServizio(ctx)
}

// fermaPerIDati è ferma prima di toccare current o i dati (slice 285, D-287): in più nessun altro serve deve avere il database aperto, e
// da qui all'avvio non ne parte nessuno. errAltroServe se ce n'è uno. Con un errore del lucchetto il servizio risulta comunque fermato.
func (g *giro) fermaPerIDati(ctx context.Context) error {
	if err := g.ferma(ctx); err != nil {
		return err
	}
	return g.a.escludiServe(ctx)
}

// errAltroServe: un gestrip serve che non è il servizio, di solito lanciato a mano, tiene il database.
var errAltroServe = pubblico("un altro GestRip, avviato a mano su questo computer, sta usando i dati")

// altroServeInMezzo è per il tecnico: l'altro serve è comparso a giro cominciato, e lo spostamento dei dati non si fa.
const altroServeInMezzo = "un altro gestrip serve, avviato a mano, sta usando i dati: va chiuso, poi si segue deploy/README.md"

// escludiServe prende il lucchetto di serve, se non è già di questo giro. Riprova per poco, come gli altri lucchetti.
func (a *ambiente) escludiServe(ctx context.Context) error {
	if a.serveEscluso != nil {
		return nil
	}
	l, err := prendiConCalma(ctx, giornale.EscludiServe, a.cartellaDati)
	switch {
	case errors.Is(err, giornale.ErrOccupato):
		return errAltroServe
	case err != nil:
		return errors.Join(pubblico("non si sa se un altro GestRip sta usando i dati"), err)
	}
	a.serveEscluso = l
	return nil
}

// prendiConCalma riprova un lucchetto occupato: può essere serve che lo prova per un istante.
func prendiConCalma[L any](ctx context.Context, prendi func(string) (L, error), dati string) (L, error) {
	l, err := prendi(dati)
	for i := 0; i < 3 && errors.Is(err, giornale.ErrOccupato); i++ {
		clock.Aspetta(ctx, 200*time.Millisecond)
		l, err = prendi(dati)
	}
	return l, err
}

// avviaServizio è l'unico avvio del servizio: prima lascia il lucchetto di serve, se no la versione avviata si fermerebbe subito.
func (a *ambiente) avviaServizio(ctx context.Context) error {
	_ = a.serveEscluso.Rilascia() // solo il lucchetto: niente da perdere
	a.serveEscluso = nil
	return a.servizio.Avvia(ctx)
}

// motivoFermata è il motivo di un giro chiuso a fermaPerIDati, senza la causa se la dice già.
func motivoFermata(err error, altro string) (motivo string, causa error) {
	if errors.Is(err, errAltroServe) {
		return aggiorna.MotivoAltroServe, nil
	}
	return altro, err
}

// dopoIlFallito, alla fine di un giro che ha lasciato il servizio fermo, lo riaccende: con il giornale che ferma serve mostra la
// pagina di blocco (slice 277 e 278, D-274, D-279), se no il negozio vedrebbe «impossibile connettersi». Nessuna eccezione del
// giornale vale con «fallito». Se il comando ha già chiuso «fallita con ritorno pulito» (ritorno finito, ma la versione di prima non
// rispondeva) serve riprova davvero a partire, con la versione e i dati di prima, come dopo un riavvio del PC.
// Solo con «fallito» scritto e durevole e con l'ultima fermata riuscita; di current decide riaccendi. Lo stato non si riscrive: la
// pagina di blocco lo guarda, e uscirebbe per niente.
func (a *ambiente) dopoIlFallito(ctx context.Context, g *giro, esito string, err error) error {
	if esito != aggiorna.EsitoFallito || !g.scritto || !g.fermato {
		return err
	}
	if errA := a.riaccendi(context.WithoutCancel(ctx), g.ric.Id); errA != nil {
		return errors.Join(err, errA)
	}
	_, _ = fmt.Fprintln(a.registro, "gestrip: scambio: riacceso il servizio dopo il fallimento: se il giornale lo ferma mostra solo la "+
		"pagina «GestRip è fermo»")
	return err
}

func (g *giro) registra(esito, messaggio string) error {
	err := g.a.registra(g.a.fileStato, aggiorna.Scambio{Esito: esito, Id: g.ric.Id, Da: g.da, A: g.ric.Versione,
		Quando: g.a.adesso(), Messaggio: messaggio, DatiNuovi: g.datiNuovi, Riferimento: g.riferimento})
	g.scritto = err == nil
	if err != nil {
		return fmt.Errorf("esito non registrato: %w", err)
	}
	return nil
}

// fallito toglie releases/<v> se questo giro l'ha installata e non è mai diventata corrente (altrimenti
// MassimoInstallato la conterebbe e bloccherebbe ogni versione fino a lei), registra «fallito» con il motivo e una
// forma ridotta della causa (lo stato è leggibile da tutti), e dà l'errore intero.
func (g *giro) fallito(causa error, motivo string) (string, error) {
	return g.chiudi(aggiorna.EsitoFallito, causa, motivo)
}

// fallitoPrima: fallito dopo la fermata e prima dello scambio di current (fermata, copia del database o scambio non
// riusciti, segnale). Il database è quello di prima (mai toccato, o rinomine disfatte per intero): si registra
// «fallito-prima» PRIMA di riavviare la vecchia, perché la sua eccezione di serve lo vuole (D-220, D-222); se poi l'avvio
// non riesce, lo si aggiunge al messaggio.
// Nel torna-indietro si chiama anche dopo «dati-in-movimento», se il database è rimasto com'era: lì si riavvia solo se
// «fallito-prima» è scritto davvero (slice 274, D-271), altrimenti nello stato può esserci ancora quello e serve non parte.
func (g *giro) fallitoPrima(ctx context.Context, causa error, motivo string) (string, error) {
	esito, err := g.chiudi(aggiorna.EsitoFallitoPrima, causa, motivo)
	if g.annunciato && !g.scritto {
		return esito, errors.Join(err, errors.New("servizio lasciato fermo: serve chi ti aiuta con GestRip"))
	}
	if errA := g.avvia(context.WithoutCancel(ctx)); errA != nil {
		err = errors.Join(err, fmt.Errorf("avvio della versione di prima non riuscito: %w", errA))
		errR := g.registra(aggiorna.EsitoFallitoPrima, motivo+"; avvio della versione di prima non riuscito: "+testoPerStato(errA))
		err = errors.Join(err, errR)
	}
	return esito, err
}

// chiudi è fallito con l'esito dato.
func (g *giro) chiudi(esitoFallito string, causa error, motivo string) (string, error) {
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
	return esitoFallito, errors.Join(errors.New(completo), g.registra(esitoFallito, messaggio))
}

// interrotto: un segnale nella finestra del servizio. Si avvia la versione di current (senza il contesto annullato).
// Se current è ancora sulla versione di prima (segnale prima dello scambio) è «fallito-prima», scritto prima
// dell'avvio; altrimenti si avvia la nuova e si registra «fallito: interrotto» (come nella 211b). Se però è il PC che si spegne non si
// avvia e non si scrive niente (spegnimento).
func (g *giro) interrotto(ctx context.Context, causa error) (string, error) {
	ctx = context.WithoutCancel(ctx)
	quale := "nessuna"
	if c, err := aggiorna.Corrente(g.a.radice); err == nil {
		quale = c.String()
	}
	motivo := "interrotto da un segnale: avviata la versione di current (" + quale + ")"
	if quale == g.da {
		return g.fallitoPrima(ctx, causa, motivo)
	}
	if g.a.siSpegne() { // anche se current non si legge: alla riaccensione si guarda di nuovo
		return "", spegnimento(causa) // senza esito: la prova la finisce finisciLaProva
	}
	causa = errors.Join(causa, g.avvia(ctx))
	return g.fallito(causa, motivo)
}

// spegnimento (slice 281): il PC si sta spegnendo o riavviando mentre l'aiutante aspetta una versione. Il controllo non dice più niente
// di quella versione, e nessuno aspetta l'esito: resta tutto come dopo un blackout, e si finisce alla prossima accensione.
func spegnimento(causa error) error {
	return errors.Join(errors.New("il computer si sta spegnendo: nessun esito, si finisce alla prossima accensione"), causa)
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

// giàEseguita dà un errore se l'ultimo scambio registrato u ha già l'id della richiesta, con qualunque esito, anche di
// transizione (slice 255, D-249): chi scrive la richiesta fa ogni volta un id nuovo, quindi è la stessa richiesta
// ricomparsa (la sua cancellazione non era durevole e poi è mancata la corrente). Un giro interrotto non si riprende
// rifacendo la richiesta. Con lo stato assente non c'è niente da confrontare e si va avanti; uno che non si
// legge ferma il giro prima (esegui).
func giàEseguita(u aggiorna.Scambio, ric Richiesta) error {
	if u.Id == "" || u.Id != ric.Id {
		return nil
	}
	return fmt.Errorf("richiesta già eseguita, non la ripeto: l'id %s è quello dell'ultimo scambio registrato (esito «%s», "+
		"versione d'arrivo %s, %s). Di solito il file ricompare dopo un'interruzione di corrente. Richiesta tolta; "+
		"servizio, database, current e stato non toccati: vale l'esito già registrato",
		u.Id, u.Esito, u.A, u.Quando.UTC().Format(time.RFC3339))
}

// potaLeVersioni toglie da releases le versioni vecchie (slice 216a, D-226: aggiorna.PotaVersioni). Ogni versione tolta
// e ogni errore sono una riga nel registro dell'aiutante (il giornale di systemd); un errore non ferma il giro.
func (a *ambiente) potaLeVersioni() {
	if a.potaVersioni == nil {
		return
	}
	tolte, err := a.potaVersioni(a.radice, a.fileStato)
	if a.registro == nil {
		return
	}
	for _, v := range tolte {
		_, _ = fmt.Fprintf(a.registro, "gestrip: scambio: potatura: tolta la versione vecchia %s/%s\n", aggiorna.CartellaReleases, v)
	}
	if err != nil {
		_, _ = fmt.Fprintf(a.registro, "gestrip: scambio: potatura delle versioni non riuscita (il giro va avanti): %v\n", err)
	}
}
