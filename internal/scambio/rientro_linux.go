//go:build linux

package scambio

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Il rientro del torna-indietro (slice 214b, D-225): la versione di prima non risponde dopo il torna-indietro e si è
// fermata. L'aiutante rimette l'attuale con i SUOI dati: il database dell'attuale (con i vicini) torna dalla cartella
// messa da parte al suo posto, quello provato dalla versione di prima va in messi-da-parte/<…>/prima-provata (mai di
// nuovo in scambio-prima: è stato aperto, magari migrato, e non è più la copia intatta), current torna all'attuale,
// che si avvia e si controlla. Nessun login da rifare: il database è quello di prima del torna-indietro. L'archivio
// media non si tocca (i suoi collegamenti in messi-da-parte restano). Root non apre mai SQLite: solo fstat su
// descrittori, rinomine RENAME_NOREPLACE fra cartelle aperte e fsync, come la 212 e la 214.

// rientro, con la versione di prima già fermata (causa: perché non rispondeva). Ordine:
//  1. «dati-in-movimento» e una seconda fermata (annunciaLoSpostamento, slice 274, D-269), PRIMA di ogni rinomina: la
//     versione di prima perde l'eccezione di serve di «ritorno-in-corso» prima che il database dell'attuale torni al suo
//     posto, e l'attuale non ha ancora la sua. Fino alla 274 qui si scriveva già «rientro-in-corso», che lasciava partire
//     l'attuale mentre i database si muovevano. Se non si scrive, o il servizio non si ferma, niente rientro e «fallito»
//     come prima della 214b;
//  2. il database (rimettiLAttuale): rinomine disfatte → «fallito» come prima della 214b; disfa non riuscito o fsync
//     mancato → «fallito» che dice dove sta ogni file;
//  3. current all'attuale (scambiaDopoIlDatabase: senza un cambio durevole l'attuale non si avvia, slice 272), e solo allora
//     «rientro-in-corso», che le permette di partire: se non si scrive, «fallito» senza avviarla;
//  4. avvio e lo stesso controllo (TempoAvvio) sul binario dell'attuale → «rientrato»; se non risponde, o un segnale
//     è arrivato durante il controllo, l'attuale si ferma e «fallito» con il database e current dell'attuale.
//
// Dalla fermata della versione di prima alle rinomine comprese nessun segnale ferma i passi (context.WithoutCancel);
// un segnale arrivato fin lì lascia l'attuale non avviata («fallito» subito, database e current dell'attuale), uno
// durante il controllo lo tronca.
func (a *ambiente) rientro(ctx context.Context, g *giro, mfd int, causa error, fatto, cartella, saltati, nota string,
	interrotto *atomic.Bool) (string, error) {
	fermo := context.WithoutCancel(ctx)
	prima, attuale := g.ric.Versione, g.da
	provata := filepath.Join(cartella, CartellaPrimaProvata)
	nonRisponde := fatto + " ma la versione di prima non risponde: servizio fermato"
	// Nei rami con il database dell'attuale (anche solo in parte) nella cartella dei dati i login non sono annullati
	// (revisione della 214b, BASSA 2): fatto senza la frase sui login.
	fattoR := "torna-indietro fatto (versione " + prima + ", database di prima)"
	nonRispondeR := fattoR + " ma la versione di prima non risponde: servizio fermato"
	incerti := "; dopo un blackout i due database possono essere in " + cartella + ", " + aggiorna.NotaDatiIncerti
	// comeOggi è lo stato di un «fallito» senza rientro: database provato e current sulla versione di prima, il
	// database e i media dell'attuale nella cartella messa da parte.
	comeOggi := nonRisponde + "; il database e i media di adesso sono in " + cartella + saltati + nota
	nonFatto := "; rientro alla versione " + attuale + " non fatto"
	// La versione di prima è già ferma, ma mentre si provava può essere partito un altro serve (slice 285).
	if err := a.escludiServe(fermo); err != nil {
		guasto := "non si sa se un altro GestRip sta usando i dati"
		if errors.Is(err, errAltroServe) {
			guasto = altroServeInMezzo
		}
		return g.fallito(errors.Join(causa, err), comeOggi+nonFatto+" ("+guasto+")")
	}
	if guasto, err := g.annunciaLoSpostamento(fermo, cartella, "torna-indietro: la versione di prima "+prima+" non risponde "+
		"ed è ferma; rimetto la versione "+attuale+" con i suoi dati (dalla cartella messa da parte "+cartella+"; il "+
		"database provato dalla versione di prima va in "+provata+")"+saltati+nota); err != nil {
		return g.fallito(errors.Join(causa, err), comeOggi+nonFatto+" ("+guasto+")")
	}
	if err := a.rimettiLAttuale(g, mfd, filepath.Base(cartella), provata); err != nil {
		var er *erroreRientro
		switch {
		case errors.As(err, &er) && er.alPosto:
			return g.fallito(errors.Join(causa, err), nonRispondeR+"; rientro alla versione "+attuale+": "+
				aggiorna.NotaAttualeAlSuoPosto+" ma non reso durevole, database provato dalla "+
				"versione di prima in "+provata+"; current sulla versione di prima "+prima+", servizio fermo"+incerti+saltati+nota)
		case errors.As(err, &er) && er.toccato:
			return g.fallito(errors.Join(causa, err), nonRispondeR+"; rientro alla versione "+attuale+" non riuscito a "+
				"metà (dettagli nel giornale di systemd): "+er.dove+" current sulla versione di prima "+prima+", servizio "+
				"fermo; i media di adesso sono in "+cartella+incerti+saltati+nota)
		}
		return g.fallito(errors.Join(causa, err), comeOggi+nonFatto+" (cartella dei dati lasciata com'era)")
	}
	dove := ", database provato dalla versione di prima in " + provata
	c := g.scambiaDopoIlDatabase(attuale)
	if c.err != nil {
		return g.fallito(errors.Join(causa, c.err), c.inizio+nonRispondeR+"; rientro alla versione "+attuale+": "+
			aggiorna.NotaAttualeAlSuoPosto+dove+", ma "+c.guasto+saltati+nota)
	}
	notaR := c.nota
	rimessa := fattoR + " ma la versione di prima non risponde; rientro fatto (versione " + attuale + " con i suoi dati, " +
		aggiorna.NotaAttualeAlSuoPosto + dove + ")"
	if interrotto.Load() {
		// Un segnale durante la fermata della versione di prima o le rinomine (revisione della 214b, BASSA 4): l'attuale
		// non si avvia nemmeno.
		return g.fallito(errors.Join(causa, context.Canceled), "rientro fatto, attuale non avviata per il segnale: "+
			rimessa+", current sulla versione "+attuale+", servizio fermo"+saltati+nota+notaR)
	}
	if err := g.registra(aggiorna.EsitoRientroInCorso, rimessa+", current sulla versione "+attuale+", che si avvia e si "+
		"controlla adesso"+saltati+nota+notaR); err != nil {
		return g.fallito(errors.Join(causa, err), rimessa+
			", ma l'esito del rientro non si è scritto: attuale non avviata, "+
			"servizio fermo"+saltati+nota+notaR)
	}
	err := g.avvia(fermo)
	if err == nil {
		_, err = a.aspettaLaVersione(ctx, binarioDi(a.radice, attuale), senzaSoglia, "")
	}
	if interrotto.Load() || err != nil {
		perché := " ma la versione " + attuale + " non risponde"
		if interrotto.Load() {
			perché = " ma interrotto da un segnale prima della fine del controllo della versione " + attuale
		}
		errF := g.ferma(fermo)
		return g.fallito(errors.Join(causa, err, errF), rimessa+perché+": "+esitoFermata(errF)+saltati+nota+notaR)
	}
	messaggio := "torna-indietro non riuscito: la versione di prima " + prima + " non risponde; GestRip è di nuovo " +
		"sulla versione " + attuale + " con i suoi dati, nessun login da rifare; il database provato dalla versione di " +
		"prima è in " + provata + "; il torna-indietro non si riprova, serve chi ti aiuta con GestRip" + saltati + nota + notaR
	if err := g.registra(aggiorna.EsitoRientrato, messaggio); err != nil {
		return aggiorna.EsitoRientroInCorso, errors.Join(causa, err)
	}
	return aggiorna.EsitoRientrato, fmt.Errorf("%s: %w", messaggio, causa)
}

// erroreRientro dice a che punto si è fermato rimettiLAttuale: toccato vuol dire che la cartella dei dati NON è più
// com'era (dove dice dove sta ogni file dei due gruppi); alPosto che il database dell'attuale è già di nuovo al suo
// posto e manca solo l'fsync.
type erroreRientro struct {
	err     error
	toccato bool
	alPosto bool
	dove    string
}

func (e *erroreRientro) Error() string { return e.err.Error() }
func (e *erroreRientro) Unwrap() error { return e.err }

// voceRientro è un file di uno dei due gruppi, la cartella in cui sta adesso e come l'hanno visto i controlli.
type voceRientro struct {
	nome   string
	inDati bool
	info   infoFile
}

// rimettiLAttuale, a servizio fermo: il gruppo provato dalla versione di prima (gestrip.db della cartella dei dati e
// i vicini che ci sono) va in prima-provata, nuova dentro la cartella messa da parte (mfd, il descrittore aperto nel
// passo dei media), poi il gruppo dell'attuale torna da mfd nella cartella dei dati, prima i vicini e gestrip.db per
// ultimo; poi fsync delle tre cartelle. Prima i controlli: messi-da-parte/<nome> è ancora la cartella di mfd,
// gestrip.db della cartella dei dati è ancora la copia rimessa (dispositivo e inode di g.copia: il contenuto può
// essere cambiato, la versione di prima l'ha aperto), in mfd ci sono esattamente gestrip.db e i vicini spostati dal
// torna-indietro (g.attuale e g.messo: dispositivo e inode), tutti file normali dell'utente del servizio; dopo ogni
// rinomina il nome nuovo deve essere il file controllato. Rinomine RENAME_NOREPLACE; se una fallisce, quelle fatte si
// disfano in ordine inverso fino al primo errore. L'errore è sempre un *erroreRientro. provata è il percorso di
// prima-provata, per i messaggi.
func (a *ambiente) rimettiLAttuale(g *giro, mfd int, nome, provata string) error {
	u := g.utente
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return &erroreRientro{err: err}
	}
	defer func() { _ = unix.Close(dfd) }() // le scritture si chiudono con gli fsync qui sotto
	var visto, ora statoFile
	if err := a.fstat(mfd, &visto); err != nil {
		return &erroreRientro{err: err}
	}
	if err := unix.Fstatat(dfd, CartellaMessiDaParte+"/"+nome, &ora, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return &erroreRientro{err: fmt.Errorf("cartella messa da parte: %w", err)}
	}
	if ora.Dev != visto.Dev || ora.Ino != visto.Ino || ora.Mode&unix.S_IFMT != unix.S_IFDIR {
		return &erroreRientro{err: pubblico("la cartella " + CartellaMessiDaParte + "/" + nome + " non è più quella " +
			"messa da parte (cambiata durante il lavoro): database non toccati")}
	}
	// I due gruppi, con dove sta ogni file adesso: il provato tutto nella cartella dei dati, l'attuale tutto in mfd.
	// Il provato: gestrip.db deve essere la copia rimessa (g.copia); i suoi vicini li ha creati la versione di prima,
	// senza un inode da confrontare prima: si ricordano adesso e si ricontrollano dopo ogni rinomina. L'attuale:
	// esattamente i file spostati dal torna-indietro (g.messo, gestrip.db e vicini, stessi dispositivo e inode).
	db, err := a.fileDellUtente(dfd, NomeDatabase, u, 0o022)
	if err != nil {
		return &erroreRientro{err: err}
	}
	if !db.presente || db.dev != g.copia.dev || db.ino != g.copia.ino {
		return &erroreRientro{err: pubblico("il database della cartella dei dati non è più la copia rimessa dal " +
			"torna-indietro (file cambiato): non lo sposto")}
	}
	att, err := a.fileDellUtente(mfd, NomeDatabase, u, 0o022)
	if err != nil {
		return &erroreRientro{err: err}
	}
	if !att.presente || att.dev != g.attuale.dev || att.ino != g.attuale.ino {
		return &erroreRientro{err: pubblico("il database messo da parte non è più quello dell'attuale (file cambiato): " +
			"non lo rimetto")}
	}
	const gruppoProvato, gruppoAttuale = "database provato dalla versione di prima", "database dell'attuale"
	provato := []voceRientro{{nome: NomeDatabase, inDati: true, info: db}}
	var dellAttuale []voceRientro
	for _, s := range append([]string{""}, accanto...) {
		w, err := a.fileDellUtente(mfd, NomeDatabase+s, u, 0o022)
		if err != nil {
			return &erroreRientro{err: err}
		}
		m, spostato := g.messo[s]
		if w.presente != spostato || (spostato && (w.dev != m.dev || w.ino != m.ino)) {
			return &erroreRientro{err: pubblico("nella cartella messa da parte " + NomeDatabase + s + " non è più quello " +
				"spostato dal torna-indietro (file cambiato, sparito o comparso): non rimetto il database dell'attuale")}
		}
		if s == "" {
			continue
		}
		if w.presente {
			dellAttuale = append(dellAttuale, voceRientro{nome: NomeDatabase + s, info: w})
		}
		v, err := a.fileDellUtente(dfd, NomeDatabase+s, u, 0o022)
		if err != nil {
			return &erroreRientro{err: err}
		}
		if v.presente {
			provato = append(provato, voceRientro{nome: NomeDatabase + s, inDati: true, info: v})
		}
	}
	dellAttuale = append(dellAttuale, voceRientro{nome: NomeDatabase, info: att}) // gestrip.db per ultimo
	pfd, err := a.creaCartella(mfd, CartellaPrimaProvata, u)
	if err != nil {
		return &erroreRientro{err: err}
	}
	defer func() { _ = unix.Close(pfd) }()
	if err := a.fsyncCartella(mfd); err != nil {
		return &erroreRientro{err: fmt.Errorf("fsync dopo la creazione di %s: %w", CartellaPrimaProvata, err)}
	}
	sincronizza := func() error {
		return errors.Join(a.fsyncCartella(dfd), a.fsyncCartella(mfd), a.fsyncCartella(pfd))
	}
	messa := filepath.Join(a.cartellaDati, CartellaMessiDaParte, nome)
	// mossa è una rinomina fatta: la voce, il suo gruppo, da quale cartella a quale (con i nomi per i messaggi).
	type mossa struct {
		v               *voceRientro
		gruppo          string
		da, per         int
		nomeDa, nomePer string
	}
	var fatte []mossa
	dove := func() string {
		return descriviGruppo(gruppoProvato, provato, provata) + " " + descriviGruppo(gruppoAttuale, dellAttuale, messa)
	}
	// disfa rimette le rinomine fatte in ordine inverso e si ferma al PRIMO errore (revisione della 214b, MEDIA 1):
	// così il disco resta sempre un prefisso della sequenza delle rinomine, mai i due gruppi mescolati, e il messaggio
	// dice a che rinomina si è fermato.
	disfa := func(causa error) error {
		for i := len(fatte) - 1; i >= 0; i-- {
			m := fatte[i]
			if err := a.rinominaIn(m.per, m.v.nome, m.da, m.v.nome); err != nil {
				punto := fmt.Sprintf("disfa fermato alla rimessa di %s del %s (da %s a %s), rinomina %d di %d fatte; ",
					m.v.nome, m.gruppo, m.nomePer, m.nomeDa, i+1, len(fatte))
				return &erroreRientro{err: errors.Join(causa, fmt.Errorf("%s non rimesso dov'era: %w", m.v.nome, err)),
					toccato: true, dove: punto + dove()}
			}
			m.v.inDati = !m.v.inDati
		}
		if len(fatte) > 0 {
			if err := sincronizza(); err != nil {
				return &erroreRientro{err: errors.Join(causa, err), toccato: true, dove: "rinomine disfatte ma non rese " +
					"durevoli; " + dove()}
			}
		}
		return &erroreRientro{err: causa}
	}
	// muovi fa una rinomina e controlla che il nome nuovo sia proprio il file visto (dispositivo e inode).
	muovi := func(v *voceRientro, gruppo string, da, per int, nomeDa, nomePer string) error {
		if err := a.rinominaIn(da, v.nome, per, v.nome); err != nil {
			return fmt.Errorf("%s del %s: %w", v.nome, gruppo, err)
		}
		v.inDati = !v.inDati
		fatte = append(fatte, mossa{v, gruppo, da, per, nomeDa, nomePer})
		var st unix.Stat_t
		if err := unix.Fstatat(per, v.nome, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return fmt.Errorf("%s del %s spostato: %w", v.nome, gruppo, err)
		}
		if uint64(st.Dev) != v.info.dev || st.Ino != v.info.ino {
			return pubblico(v.nome + " del " + gruppo + " spostato non è il file controllato (cambiato durante il lavoro)")
		}
		return nil
	}
	for i := range provato {
		if err := muovi(&provato[i], gruppoProvato, dfd, pfd, "cartella dei dati", provata); err != nil {
			return disfa(err)
		}
	}
	for i := range dellAttuale {
		if err := muovi(&dellAttuale[i], gruppoAttuale, mfd, dfd, messa, "cartella dei dati"); err != nil {
			return disfa(err)
		}
	}
	// Durevole prima di toccare current, come nella 212: senza, un blackout potrebbe riportare sotto l'attuale il
	// database provato.
	if err := sincronizza(); err != nil {
		return &erroreRientro{err: fmt.Errorf("fsync dopo le rinomine: %w", err), toccato: true, alPosto: true,
			dove: dove()}
	}
	return nil
}

// descriviGruppo: «quale: gestrip.db nella cartella dei dati, gestrip.db-wal in <altrove>;».
func descriviGruppo(quale string, voci []voceRientro, altrove string) string {
	parti := make([]string, 0, len(voci))
	for _, v := range voci {
		dove := "in " + altrove
		if v.inDati {
			dove = "nella cartella dei dati"
		}
		parti = append(parti, v.nome+" "+dove)
	}
	return quale + ": " + strings.Join(parti, ", ") + ";"
}

// gruppoMesso dà gestrip.db e i vicini presenti nella cartella messa da parte (fd), con dispositivo e inode, subito
// dopo lo spostamento del torna-indietro: il rientro rimette solo questi file. Con un errore dà nil (il rientro poi
// rifiuta: meglio il tecnico che un file sconosciuto al posto del database).
func (a *ambiente) gruppoMesso(fd int, u Utente) map[string]infoFile {
	gruppo := map[string]infoFile{}
	for _, s := range append([]string{""}, accanto...) {
		v, err := a.fileDellUtente(fd, NomeDatabase+s, u, 0o022)
		if err != nil {
			return nil
		}
		if v.presente {
			gruppo[s] = v
		}
	}
	return gruppo
}
