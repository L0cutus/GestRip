//go:build linux

package scambio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Il lato root di gestrip torna-indietro (slice 214, D-224): rimette la versione di prima dell'ULTIMO aggiornamento
// riuscito con il database com'era prima di quell'aggiornamento (la copia scambio-prima/<id>/gestrip.db che la 212 fa
// in ogni giro, con la chiave del server già rinnovata: D-171). Quello scritto dopo va da parte, mai cancellato, in
// messi-da-parte/<AAAAMMGG-hhmmss>-<id>/ con il database e i suoi vicini e i collegamenti fissi di tutto l'archivio
// media. Un passo solo indietro: l'aggiornamento di riferimento deve essere l'ultimo esito dell'aiutante.
//
// Root non apre mai SQLite e non apre per scrittura, non crea e non modifica niente dentro media: legge le cartelle
// senza seguire collegamenti e fa collegamenti fissi (linkat senza AT_SYMLINK_FOLLOW) dei soli file normali
// dell'utente del servizio; collegamenti simbolici e altri tipi si saltano e vanno nel registro. Le cartelle nuove
// nascono 0700 da root e passano all'utente del servizio con fchown sul descrittore.

// profonditaMassimaMedia è il tetto delle sottocartelle dell'archivio media (oggi due livelli): oltre, rifiuto.
const profonditaMassimaMedia = 32

// tornaIndietro è il giro del torna-indietro. Ordine: controlli (stato dell'aggiornamento di riferimento, current,
// releases della versione di prima, database e vicini, copia, media sullo stesso disco, messi-da-parte) e la versione
// di prima che dice «sa: torna-indietro-1», tutto prima di toccare il servizio («fallito»); poi stop dell'attuale,
// collegamenti dei media, «dati-in-movimento» e una seconda fermata (annunciaLoSpostamento, slice 274), PRIMA il database
// (scambiaIlDatabase), POI current alla versione di prima,
// «ritorno-in-corso», avvio e controllo della versione di prima, «ritornato». Nessun segnale interrompe i passi dallo
// stop a «ritorno-in-corso»; un segnale durante il controllo lo tronca e la versione di prima si ferma, come quando
// non risponde («fallito»), ma se il comando è morto resta «ritorno-in-corso» per la ripresa (lasciaAllaRipresa, slice
// 286). Se invece la versione di prima non risponde (senza segnale) e si ferma, il rientro all'attuale con i suoi dati
// (rientro, slice 214b).
func (a *ambiente) tornaIndietro(ctx context.Context, g *giro) (string, error) {
	prima := g.ric.Versione
	media, err := a.controllaTornaIndietro(ctx, g)
	var dr rifiutoDopoIlRientro
	if errors.As(err, &dr) {
		// Slice 214b (D-225, decisione 3): niente in stato.json, «rientrato» resta con il suo riferimento (l'eccezione
		// di serve per l'attuale dipende da lui).
		return "", fmt.Errorf("torna-indietro rifiutato, servizio non toccato e stato non scritto: %w", err)
	}
	if err != nil {
		motivo := "torna-indietro rifiutato, servizio non toccato"
		if errors.Is(err, ErrSenzaCapacita) {
			motivo = "la versione di prima " + prima + " non sa tornare indietro da sola (è di prima della 214): il ritorno " +
				"a questa versione si fa a mano, insieme a chi ti aiuta con GestRip. Servizio non toccato"
		}
		return g.fallito(err, motivo)
	}

	segnali := make(chan os.Signal, 1)
	signal.Notify(segnali, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(segnali)
	ctx, annulla := context.WithCancel(ctx)
	defer annulla()
	var interrotto atomic.Bool
	go func() {
		select {
		case <-segnali:
			interrotto.Store(true)
			annulla()
		case <-ctx.Done():
		}
	}()
	// Dallo stop a «ritorno-in-corso» nessun segnale ferma i passi (pochi secondi, come il ritorno della 212).
	fermo := context.WithoutCancel(ctx)

	if err := a.ancoraAtteso(g.ric.Id); err != nil { // slice 269, come in finestraDelServizio
		return g.fallito(err, "torna-indietro non fatto, servizio non toccato")
	}
	if err := g.fermaPerIDati(fermo); err != nil {
		motivo, causa := motivoFermata(err, "fermata del servizio non riuscita: niente toccato, riavviata la versione "+g.da)
		return g.fallitoPrima(fermo, causa, motivo)
	}
	cartella, cfd, err := a.mettiDaParteIMedia(g, media)
	saltati := ""
	if g.saltati > 0 {
		saltati = fmt.Sprintf("; %d voci dell'archivio media saltate (collegamenti simbolici, file di altri o di tipo "+
			"strano: elenco nel giornale di systemd)", g.saltati)
	}
	if err != nil {
		dove := ""
		if cartella != "" {
			dove = "; i collegamenti dei media già fatti restano in " + cartella + " (non è stato cancellato niente)"
		}
		return g.fallitoPrima(fermo, err, "collegamenti dell'archivio media non riusciti: database e current non "+
			"toccati, riavviata la versione "+g.da+dove+saltati)
	}
	defer func() { _ = unix.Close(cfd) }() // le scritture si chiudono con gli fsync
	dati := "; il database e i media di adesso sono in " + cartella + saltati
	restano := "; i collegamenti dei media restano in " + cartella + " (non è stato cancellato niente)" + saltati
	if guasto, err := g.annunciaLoSpostamento(fermo, cartella, "torna-indietro: GestRip è fermo; metto da parte il database di "+
		"adesso in "+cartella+", accanto ai media, e rimetto quello di prima"+saltati); err != nil {
		return g.fallitoPrima(fermo, err, guasto+": database e current non toccati, si resta alla versione "+g.da+restano)
	}
	if err := a.mettiDaParteIlDatabase(g, cfd, filepath.Base(cartella)); err != nil {
		var er *erroreRitorno
		if errors.As(err, &er) && er.toccato {
			return g.fallito(err, "torna-indietro non riuscito a metà: la cartella dei dati non è più com'era (dettagli "+
				"nel giornale di systemd), servizio fermo, current sulla versione "+g.da+
				er.dove("il database e i media di adesso", cartella)+saltati)
		}
		g.datiNuovi = ""
		return g.fallitoPrima(fermo, err, "database non rimesso, lasciato com'era: current non toccato, si resta alla versione "+g.da+restano)
	}
	g.messo = a.gruppoMesso(cfd, g.utente)
	c := g.scambiaDopoIlDatabase(prima)
	if c.err != nil {
		return g.fallito(c.err, c.inizio+"database di prima rimesso ma "+c.guasto+dati)
	}
	nota := c.nota
	if err := g.registra(aggiorna.EsitoRitornoInCorso, "torna-indietro: database di prima rimesso e current sulla "+
		"versione "+prima+", che si avvia e si controlla adesso"+dati+nota); err != nil {
		// Senza l'esito la versione di prima non passerebbe il giornale: non la si avvia.
		return "", err
	}
	if interrotto.Load() && a.siSpegne() {
		return "", spegnimento(nil) // non si avvia nemmeno
	}
	err = g.avvia(fermo)
	if err == nil {
		_, err = a.aspettaLaVersione(ctx, binarioDi(a.radice, prima), senzaSoglia, g.ric.Id)
	}
	fatto := "torna-indietro fatto (versione " + prima + ", database di prima, tutti i login annullati)"
	if errors.Is(err, errComandoMorto) { // resta «ritorno-in-corso»: lo finisce finisciIlRitorno (slice 291)
		return "", fmt.Errorf("%s, lasciato alla ripresa: %w", fatto, err)
	}
	segnale := interrotto.Load() // una lettura sola, come in ritorno
	if (segnale || err != nil) && a.siSpegne() {
		return "", spegnimento(err) // resta «ritorno-in-corso»: lo finisce finisciIlRitorno
	}
	if segnale || err != nil {
		// Un segnale tronca il controllo: la versione di prima si ferma come quando non risponde, così lo stato dopo
		// un «fallito» è sempre lo stesso (servizio fermo, database di prima, current sulla versione di prima).
		perché := " ma la versione di prima non risponde"
		if segnale {
			perché = " ma interrotto da un segnale durante il controllo della versione di prima"
		}
		errF := g.ferma(fermo)
		if !segnale && errF == nil {
			// Non risponde e si è fermata: si torna all'attuale con i suoi dati (slice 214b, D-225).
			return a.rientro(ctx, g, cfd, err, fatto, cartella, saltati, nota, &interrotto)
		}
		if segnale {
			if errR := a.lasciaAllaRipresa(fermo, g, errF, fatto); errR != nil {
				return "", errors.Join(err, errR)
			}
		}
		return g.fallito(errors.Join(err, errF), fatto+perché+": "+esitoFermata(errF)+dati+nota)
	}
	if err := g.registra(aggiorna.EsitoRitornato, "torna-indietro alla versione "+prima+" con il database di prima "+
		"dell'aggiornamento (tutti i login annullati)"+dati+nota); err != nil {
		return aggiorna.EsitoRitornoInCorso, err
	}
	return aggiorna.EsitoRitornato, nil
}

// rifiutoDopoIlRientro è il rifiuto di un torna-indietro dopo «rientrato», «rientro-in-corso» o «dati-in-movimento» con lo
// stesso riferimento (slice 214b e 274): tornaIndietro non scrive niente in stato.json.
type rifiutoDopoIlRientro string

func (e rifiutoDopoIlRientro) Error() string { return string(e) }

// rifiutaSubito chiude il giro prima di verifica, servizio, current e database: la richiesta è stata tolta ma l'fsync
// della sua cartella non è riuscito (slice 250, D-247), oppure non sono riuscite la pulizia delle temporanee o la
// lettura di current (slice 254, D-251). L'esito è «fallito» con il motivo dato. Per il torna-indietro si guarda prima
// lo stato dell'aiutante (sola lettura): con il riferimento controllato il «fallito» si può riprovare, e dopo
// «rientrato» o «rientro-in-corso» con lo stesso riferimento non si scrive niente (slice 214b, D-225).
func (a *ambiente) rifiutaSubito(g *giro, causa error, motivo string) (string, error) {
	if g.ric.Tipo == TipoTornaIndietro {
		// Gli altri rifiuti non contano qui: il motivo resta quello dato, il riferimento resta vuoto.
		err := a.controllaRiferimento(g)
		var dr rifiutoDopoIlRientro
		if errors.As(err, &dr) {
			return "", fmt.Errorf("%s, stato non scritto: %w", motivo, errors.Join(causa, err))
		}
	}
	return g.fallito(causa, motivo)
}

// infoMedia è l'archivio media come l'hanno visto i controlli prima dello stop.
type infoMedia struct {
	presente bool
	dev, ino uint64
}

// controllaRiferimento è il primo dei controlli del torna-indietro, in sola lettura: l'aggiornamento di riferimento
// secondo il file di stato dell'aiutante (letto da esegui), contro current e la richiesta. Se va, mette g.riferimento. Il rifiuto dopo un
// rientro viene prima di tutto, anche senza current (slice 254, D-251): chi chiama non deve riscrivere lo stato.
func (a *ambiente) controllaRiferimento(g *giro) error {
	ric, prima := g.ric, g.ric.Versione
	u0, presente := g.stato.UltimoScambio, g.statoPresente
	if presente && u0.Riferimento == ric.Riferimento && u0.Esito == aggiorna.EsitoDatiInMovimento {
		// Slice 274: vale anche se il tecnico ha già risolto l'operazione a mano (DatiInMovimento).
		return rifiutoDopoIlRientro("il torna-indietro di prima per l'aggiornamento " + ric.Riferimento + " si è fermato mentre " +
			"spostava i dati («" + u0.Esito + "», id " + u0.Id + "): non si sa quale database è al suo posto. I dati possono anche non " +
			"essere stati ancora spostati; quelli messi da parte sono, in tutto o in parte, in " + u0.DatiNuovi + ". Non riprovo, serve chi ti aiuta con GestRip")
	}
	if presente && u0.Riferimento == ric.Riferimento &&
		(u0.Esito == aggiorna.EsitoRientrato || u0.Esito == aggiorna.EsitoRientroInCorso) {
		// Slice 214b (D-225): dopo il rientro la copia non c'è più (il database provato è in prima-provata, mai di nuovo
		// in scambio-prima) e la versione di prima non ha risposto: niente secondo tentativo.
		if u0.Esito == aggiorna.EsitoRientroInCorso {
			// Dalla 274 si scrive con i dati e current già rimessi, ma le versioni di prima lo scrivevano prima di spostarli, e
			// uno stato loro può essere ancora qui: non si sa quale database è al suo posto.
			return rifiutoDopoIlRientro("il torna-indietro di prima per l'aggiornamento " + ric.Riferimento + " si è fermato mentre " +
				"rimetteva la versione attuale («" + u0.Esito + "»): non si sa quale database è al suo posto, i dati messi da parte " +
				"erano in " + u0.DatiNuovi + ". Non riprovo, serve chi ti aiuta con GestRip")
		}
		return rifiutoDopoIlRientro("il torna-indietro di prima per l'aggiornamento " + ric.Riferimento +
			" è già tornato alla versione attuale («" + u0.Esito + "», database provato dalla versione di prima in " +
			filepath.Join(u0.DatiNuovi, CartellaPrimaProvata) + "): non riprovo, serve chi ti aiuta con GestRip")
	}
	if g.da == "" {
		return pubblico("nessuna versione corrente")
	}
	// L'aggiornamento di riferimento è l'ultimo esito dell'aiutante, riuscito, da «prima» a current; oppure l'ultimo
	// esito è un torna-indietro fallito pulito per quello stesso riferimento (slice 214, revisione: si può riprovare),
	// cioè «fallito» o «fallito-prima» senza dati messi da parte, da current a «prima».
	riprova := presente && u0.Riferimento == ric.Riferimento && u0.Id != ric.Riferimento &&
		(u0.Esito == aggiorna.EsitoFallito || u0.Esito == aggiorna.EsitoFallitoPrima)
	switch {
	case riprova && u0.DatiNuovi != "":
		return pubblico("il tentativo di prima ha già messo da parte dei dati (" + u0.DatiNuovi + "): non " +
			"riprovo, serve chi ti aiuta con GestRip")
	case riprova && (u0.Da != g.da || u0.A != prima):
		return pubblico("il tentativo di prima era da " + u0.Da + " a " + u0.A + ", ma current è " + g.da +
			" e la richiesta dice " + prima + ": non riprovo, serve chi ti aiuta con GestRip")
	case riprova:
	case !presente || u0.Id != ric.Riferimento:
		return pubblico("l'aggiornamento " + ric.Riferimento + " non è l'ultimo registrato dall'aiutante: " +
			"si torna indietro solo dall'ultimo")
	case u0.Esito != aggiorna.EsitoRiuscito:
		return pubblico("l'aggiornamento " + ric.Riferimento + " non è riuscito («" + u0.Esito + "»)")
	case u0.A != g.da:
		return pubblico("current è la versione " + g.da + ", ma l'aggiornamento " + ric.Riferimento +
			" ha installato la " + u0.A)
	case u0.Da == "" || u0.Da != prima || prima == g.da:
		// L'eccezione al «mai una versione più vecchia» vale solo verso il «da» di quell'aggiornamento.
		return pubblico("dall'aggiornamento " + ric.Riferimento + " si torna solo alla versione " + u0.Da +
			", non alla " + prima)
	}
	// Da qui il riferimento è controllato: va negli esiti, così un fallimento pulito si può riprovare.
	g.riferimento = ric.Riferimento
	return nil
}

// controllaTornaIndietro fa tutti i controlli prima di toccare il servizio e dà l'archivio media visto. Ogni errore è
// un rifiuto («fallito»); con la versione di prima senza la capacità l'errore avvolge ErrSenzaCapacita.
func (a *ambiente) controllaTornaIndietro(ctx context.Context, g *giro) (infoMedia, error) {
	ric, u, prima := g.ric, g.utente, g.ric.Versione
	if err := a.controllaRiferimento(g); err != nil {
		return infoMedia{}, err
	}
	rel := filepath.Join(a.radice, aggiorna.CartellaReleases, prima)
	if fi, err := os.Lstat(rel); err != nil || !fi.IsDir() {
		return infoMedia{}, errors.Join(pubblico(aggiorna.CartellaReleases+"/"+prima+" non c'è o non è una cartella vera"), err)
	}
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return infoMedia{}, err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	db, err := a.fileDellUtente(dfd, NomeDatabase, u, 0o022)
	if err != nil {
		return infoMedia{}, err
	}
	if !db.presente {
		return infoMedia{}, pubblico("il database non c'è")
	}
	g.attuale = db
	for _, v := range accanto {
		if _, err := a.fileDellUtente(dfd, NomeDatabase+v, u, 0o022); err != nil {
			return infoMedia{}, err
		}
	}
	cfd, err := a.apriCopia(dfd, ric.Riferimento, u)
	if err != nil {
		return infoMedia{}, err
	}
	c, err := a.controllaCopiaIn(cfd, u)
	_ = unix.Close(cfd) // solo lettura
	if err != nil {
		return infoMedia{}, err
	}
	g.copia = c
	media, err := a.controllaMedia(dfd, u)
	if err != nil {
		return infoMedia{}, err
	}
	if err := a.controllaMessiDaParte(dfd, u); err != nil {
		return infoMedia{}, err
	}
	// La versione di prima deve saper ripartire come versione di prima di un torna-indietro (eccezione di serve della
	// 214): lo dice `versione`, lanciata come utente del servizio.
	if err := a.versione.Controlla(ctx, binarioDi(a.radice, prima), prima, CapacitaTornaIndietro, u); err != nil {
		if errors.Is(err, ErrSenzaCapacita) {
			return infoMedia{}, err
		}
		return infoMedia{}, errors.Join(pubblico("la versione di prima "+prima+" non dice la sua versione"), err)
	}
	return media, nil
}

// controllaMedia: l'archivio media, se c'è, è una cartella vera (non un collegamento) dell'utente del servizio sullo
// stesso disco della cartella dei dati: i collegamenti fissi non passano da un disco all'altro (EXDEV).
func (a *ambiente) controllaMedia(dfd int, u Utente) (infoMedia, error) {
	var sd statoFile
	if err := a.fstat(dfd, &sd); err != nil {
		return infoMedia{}, err
	}
	mfd, err := unix.Openat(dfd, CartellaMedia, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return infoMedia{}, nil
	}
	if err != nil {
		return infoMedia{}, errors.Join(pubblico("l'archivio media non è una cartella vera (un collegamento simbolico non va)"), err)
	}
	defer func() { _ = unix.Close(mfd) }() // solo lettura
	var sm statoFile
	if err := a.fstat(mfd, &sm); err != nil {
		return infoMedia{}, err
	}
	switch {
	case sm.Mode&unix.S_IFMT != unix.S_IFDIR || sm.Uid != u.Uid:
		return infoMedia{}, pubblico("l'archivio media non è una cartella dell'utente del servizio")
	case sm.Dev != sd.Dev:
		return infoMedia{}, pubblico("l'archivio media non è sullo stesso disco della cartella dei dati: i suoi file non " +
			"si possono mettere da parte con collegamenti fissi")
	}
	return infoMedia{presente: true, dev: uint64(sm.Dev), ino: sm.Ino}, nil
}

// controllaMessiDaParte: la cartella dei dati messi da parte, se c'è già, è una cartella vera dell'utente del servizio
// senza permessi per gruppo e altri.
func (a *ambiente) controllaMessiDaParte(dfd int, u Utente) error {
	pfd, err := a.apriMessiDaParte(dfd, u)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return err
	}
	return unix.Close(pfd)
}

// apriMessiDaParte apre messi-da-parte nella cartella dei dati senza seguire collegamenti; deve essere dell'utente del
// servizio, 0700 (nessun permesso per gruppo e altri). Assente: un errore che avvolge unix.ENOENT.
func (a *ambiente) apriMessiDaParte(dfd int, u Utente) (int, error) {
	pfd, err := unix.Openat(dfd, CartellaMessiDaParte, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return -1, err
	}
	if err != nil {
		return -1, errors.Join(pubblico(CartellaMessiDaParte+" non è una cartella vera (un collegamento simbolico non va)"), err)
	}
	var st statoFile
	if err := a.fstat(pfd, &st); err != nil {
		_ = unix.Close(pfd)
		return -1, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != u.Uid || st.Mode&0o077 != 0 {
		_ = unix.Close(pfd)
		return -1, pubblico(CartellaMessiDaParte + " deve essere una cartella dell'utente del servizio senza permessi per " +
			"gruppo e altri (0700)")
	}
	return pfd, nil
}

// creaCartella crea la cartella nome in dfd (0700, mai sopra una che c'è), la apre senza seguire collegamenti,
// controlla che sia una cartella di chi la crea (root nel programma: una sostituita nel frattempo dall'utente
// del servizio sarebbe sua) e la dà
// all'utente del servizio (fchown sul descrittore), 0700 qualunque sia la umask.
func (a *ambiente) creaCartella(dfd int, nome string, u Utente) (int, error) {
	if err := unix.Mkdirat(dfd, nome, 0o700); err != nil {
		return -1, fmt.Errorf("creazione di %s: %w", nome, err)
	}
	fd, err := unix.Openat(dfd, nome, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("apertura di %s appena creata: %w", nome, err)
	}
	var st statoFile
	err = a.fstat(fd, &st)
	switch {
	case err != nil:
	case st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != uint32(os.Geteuid()):
		err = pubblico("la cartella " + nome + " appena creata è stata cambiata")
	default:
		err = errors.Join(a.chown(fd, u), unix.Fchmod(fd, 0o700))
	}
	if err != nil {
		_ = unix.Close(fd)
		return -1, fmt.Errorf("cartella %s: %w", nome, err)
	}
	return fd, nil
}

// mettiDaParteIMedia, a servizio fermo: crea messi-da-parte (se manca) e messi-da-parte/<AAAAMMGG-hhmmss>-<id> con
// dentro media/, e ci fa i collegamenti fissi di tutto l'archivio media, con le sue sottocartelle (le voci saltate in
// g.saltati). Dà il percorso della cartella messa da parte (anche con un errore, se l'ha già creata: non si toglie) e,
// se tutto è andato, il suo descrittore aperto (lo chiude chi chiama): il database ci va attraverso lui, mai
// riaprendola per nome.
func (a *ambiente) mettiDaParteIMedia(g *giro, visto infoMedia) (string, int, error) {
	u := g.utente
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return "", -1, err
	}
	defer func() { _ = unix.Close(dfd) }() // le scritture si chiudono con gli fsync qui sotto
	pfd, err := a.apriMessiDaParte(dfd, u)
	if errors.Is(err, unix.ENOENT) {
		pfd, err = a.creaCartella(dfd, CartellaMessiDaParte, u)
		if err == nil {
			err = a.fsyncCartella(dfd)
		}
	}
	if err != nil {
		return "", -1, err
	}
	defer func() { _ = unix.Close(pfd) }()
	nome := a.adesso().UTC().Format(FormatoTimbroMessiDaParte) + "-" + g.ric.Id
	cfd, err := a.creaCartella(pfd, nome, u)
	if err != nil {
		return "", -1, err
	}
	cartella := filepath.Join(a.cartellaDati, CartellaMessiDaParte, nome)
	err = a.fsyncCartella(pfd)
	if err == nil {
		var dst int
		dst, err = a.creaCartella(cfd, CartellaMedia, u)
		if err == nil {
			err = errors.Join(a.collegaIMedia(dfd, dst, u, visto, &g.saltati), a.fsyncCartella(cfd))
			_ = unix.Close(dst)
		}
	}
	if err != nil {
		_ = unix.Close(cfd)
		return cartella, -1, err
	}
	if a.dopoIMedia != nil {
		a.dopoIMedia()
	}
	return cartella, cfd, nil
}

// collegaIMedia apre l'archivio media (lo stesso visto prima dello stop) e ne collega tutto in dst.
func (a *ambiente) collegaIMedia(dfd, dst int, u Utente, visto infoMedia, saltati *int) error {
	src, err := unix.Openat(dfd, CartellaMedia, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) && !visto.presente {
		return a.fsyncCartella(dst)
	}
	if err != nil {
		return fmt.Errorf("archivio media: %w", err)
	}
	defer func() { _ = unix.Close(src) }() // solo lettura
	var st statoFile
	if err := a.fstat(src, &st); err != nil {
		return err
	}
	if !visto.presente || uint64(st.Dev) != visto.dev || st.Ino != visto.ino {
		return pubblico("l'archivio media non è più quello controllato prima della fermata")
	}
	return a.collegaCartella(src, dst, u, CartellaMedia, 0, saltati)
}

// collegaCartella collega in dst ogni file normale dell'utente del servizio della cartella src (aperta senza seguire
// collegamenti) e rifà le sottocartelle; il resto (collegamenti simbolici, file di altri, FIFO, dispositivi…) si salta
// con una riga nel registro. Dentro src non si scrive niente: si leggono i nomi, fstatat senza seguire e linkat senza
// AT_SYMLINK_FOLLOW; dopo ogni collegamento si controlla che il nome nuovo sia lo stesso file visto.
func (a *ambiente) collegaCartella(src, dst int, u Utente, rel string, profondita int, saltati *int) error {
	if profondita > profonditaMassimaMedia {
		return pubblico("l'archivio media ha troppe sottocartelle annidate")
	}
	nomi, err := nomiDi(src)
	if err != nil {
		return fmt.Errorf("lettura di %s: %w", rel, err)
	}
	for _, nome := range nomi {
		voce := rel + "/" + nome
		var st unix.Stat_t
		if err := unix.Fstatat(src, nome, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return fmt.Errorf("%s: %w", voce, err)
		}
		switch {
		case st.Mode&unix.S_IFMT == unix.S_IFDIR:
			if err := a.collegaSottocartella(src, dst, u, nome, voce, st, profondita, saltati); err != nil {
				return err
			}
		case st.Mode&unix.S_IFMT == unix.S_IFREG && st.Uid == u.Uid:
			if err := a.collega(src, nome, dst, nome); err != nil {
				return fmt.Errorf("collegamento di %s: %w", voce, err)
			}
			var sd unix.Stat_t
			if err := unix.Fstatat(dst, nome, &sd, unix.AT_SYMLINK_NOFOLLOW); err != nil {
				return fmt.Errorf("%s collegato: %w", voce, err)
			}
			if sd.Dev != st.Dev || sd.Ino != st.Ino {
				return pubblico("il collegamento di " + strconv.Quote(voce) + " non è il file visto (cambiato durante il lavoro)")
			}
		default:
			*saltati++
			_, _ = fmt.Fprintf(a.registro, "gestrip: scambio: torna-indietro: saltato %s nell'archivio media (non è un file "+
				"normale dell'utente del servizio né una cartella: collegamento simbolico, file di un altro, FIFO o altro)\n",
				strconv.Quote(voce[len(CartellaMedia)+1:]))
		}
	}
	return a.fsyncCartella(dst)
}

// collegaSottocartella apre la sottocartella nome di src senza seguire collegamenti (deve essere quella vista da
// fstatat), crea la sua gemella in dst e ci collega dentro.
func (a *ambiente) collegaSottocartella(src, dst int, u Utente, nome, voce string, visto unix.Stat_t, profondita int,
	saltati *int) error {
	sfd, err := unix.Openat(src, nome, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("%s: %w", voce, err)
	}
	defer func() { _ = unix.Close(sfd) }() // solo lettura
	var st statoFile
	if err := a.fstat(sfd, &st); err != nil {
		return fmt.Errorf("%s: %w", voce, err)
	}
	if st.Dev != visto.Dev || st.Ino != visto.Ino {
		return pubblico("la cartella " + strconv.Quote(voce) + " dell'archivio media è cambiata durante il lavoro")
	}
	dfd, err := a.creaCartella(dst, nome, u)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }()
	return a.collegaCartella(sfd, dfd, u, voce, profondita+1, saltati)
}

// nomiDi legge i nomi di una cartella aperta (su un descrittore suo, così fd resta com'è).
func nomiDi(fd int) ([]string, error) {
	lfd, err := unix.Openat(fd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(lfd), ".")
	defer func() { _ = f.Close() }() // solo lettura
	return f.Readdirnames(-1)
}

// mettiDaParteIlDatabase: il database di adesso e i suoi vicini vanno nella cartella messa da parte (il descrittore
// mfd aperto nel passo dei media, gestrip.db più i suffissi), la copia dell'aggiornamento di riferimento al posto del
// database (scambiaIlDatabase). Prima si controlla che messi-da-parte/<nome> sia ancora quella cartella (dispositivo e
// inode): una sostituita nel frattempo si rifiuta, così dati_nuovi dice sempre dove sono davvero i dati.
func (a *ambiente) mettiDaParteIlDatabase(g *giro, mfd int, nome string) error {
	u := g.utente
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return &erroreRitorno{err: err}
	}
	defer func() { _ = unix.Close(dfd) }() // le scritture si chiudono con l'fsync in scambiaIlDatabase
	var visto, ora statoFile
	if err := a.fstat(mfd, &visto); err != nil {
		return &erroreRitorno{err: err}
	}
	if err := unix.Fstatat(dfd, CartellaMessiDaParte+"/"+nome, &ora, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return &erroreRitorno{err: fmt.Errorf("cartella messa da parte: %w", err)}
	}
	if ora.Dev != visto.Dev || ora.Ino != visto.Ino || ora.Mode&unix.S_IFMT != unix.S_IFDIR {
		return &erroreRitorno{err: pubblico("la cartella " + CartellaMessiDaParte + "/" + nome + " non è più quella dei " +
			"media messi da parte (cambiata durante il lavoro): database non toccato")}
	}
	cfd, err := a.apriCopia(dfd, g.ric.Riferimento, u)
	if err != nil {
		return &erroreRitorno{err: err}
	}
	defer func() { _ = unix.Close(cfd) }()
	return a.scambiaIlDatabase(u, dfd, cfd, g.copia, mfd, NomeDatabase)
}

// collegaSenzaSeguire è linkat senza AT_SYMLINK_FOLLOW fra due cartelle aperte: un collegamento simbolico non si segue
// mai (al peggio si collegherebbe lui stesso).
func collegaSenzaSeguire(dfdDa int, da string, dfdA int, a string) error {
	if err := unix.Linkat(dfdDa, da, dfdA, a, 0); err != nil {
		return fmt.Errorf("collegamento di %s: %w", da, err)
	}
	return nil
}
