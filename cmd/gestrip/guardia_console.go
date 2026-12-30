package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Comandi della console e giornale delle operazioni (slice console, D-227; supera la D-220 F per il backup a mano): i
// comandi che scrivono nella cartella dei dati (conferma-ripristino dalla slice 283, reset-link, primo-titolare, invito, esporta-dettati, backup,
// backup-remoto, prova-backup, chiave-backup, chiave-sftp) non girano da root, né durante un aggiornamento, un ritorno,
// un torna-indietro o un'altra operazione del giornale, né con il giornale fermo o con una richiesta di scambio: lo
// scritto finirebbe in un database poi messo da parte. verifica-backup prende solo root e il lucchetto: è lo strumento
// del tecnico per scegliere il backup da ripristinare, anche con il giornale fermo. Restano liberi versione,
// verifica-pacchetto, giornale stato, verifica-modello e modelli. Il backup notturno e «Esegui adesso» dentro serve non
// cambiano (D-220 F resta per loro).

// giornaleFermoConsole: rifiuto di un comando della console con il giornale che ferma GestRip. db è il -db del comando:
// il messaggio dà il comando esatto (comandoStato, come messaggioFermo di serve).
type giornaleFermoConsole struct {
	stato giornale.Stato
	db    string
}

func (e *giornaleFermoConsole) Error() string {
	return fmt.Sprintf("GestRip è fermo per il giornale delle operazioni (%s): prima va risolto (%s). Non ho fatto niente.",
		e.stato, comandoStato(e.db))
}

// richiestaConsole: rifiuto di un comando della console con una richiesta di scambio nella cartella dei dati (o se non
// si riesce a guardare se c'è), come la pulizia dei resti (216a). db come in giornaleFermoConsole.
type richiestaConsole struct{ db string }

func (e *richiestaConsole) Error() string {
	return "c'è una richiesta di scambio (o non si riesce a guardare se c'è): un'operazione la sta aspettando o è " +
		"rimasta; controlla con " + comandoStato(e.db) + ". Non ho fatto niente"
}

// rootConsole: rifiuto di root di un comando della console. Risponde a errRoot; il testo nomina il proprietario vero
// della cartella dei dati (utenteDeiDati).
type rootConsole struct{ utente string }

func (e *rootConsole) Error() string        { return testoRoot(e.utente) }
func (e *rootConsole) Is(target error) bool { return target == errRoot }

// proprietarioDi dà l'uid del proprietario di p (senza seguire un collegamento); cercaUtente è user.LookupId. Agganci
// per i test.
var (
	proprietarioDi = func(p string) (uint32, error) {
		fi, err := os.Lstat(p)
		if err != nil {
			return 0, err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok {
			return 0, errors.New("proprietario non leggibile")
		}
		return st.Uid, nil
	}
	cercaUtente = user.LookupId
)

// utenteDeiDati è il nome del proprietario della cartella dei dati dati, da mettere nel messaggio di root: solo se non è
// root e si trova; altrimenti il nome dell'utente del servizio dell'installazione (utenteDelServizio, slice 225a).
func utenteDeiDati(dati string) string {
	uid, err := proprietarioDi(dati)
	if err != nil || uid == 0 {
		return utenteDelServizio
	}
	u, err := cercaUtente(strconv.FormatUint(uint64(uid), 10))
	if err != nil || u == nil || strings.TrimSpace(u.Username) == "" {
		return utenteDelServizio
	}
	return u.Username
}

// guardiaConsole è la guardia dei comandi della console che scrivono nella cartella dei dati, in quest'ordine: rifiuto
// di root (*rootConsole, che risponde a errRoot e nomina il proprietario della cartella dei dati); rifiuto di un -db
// che è un collegamento simbolico (dbNonCollegamento, slice 223);
// lucchetto del giornale esclusivo nella cartella di db (prendiLucchettoOperazioni: occupato → giornale.ErrOccupato); poi, se ancheFermo è falso, giornale.Leggi e rifiuto se il
// giornale ferma (*giornaleFermoConsole: interrotto, in corso, fallito senza ritorno, illeggibile, la nozione di serve
// e della pulizia) o se c'è scambio/richiesta.json (*richiestaConsole); per ultimo, un database di
// zero byte (databaseNonVuoto, slice 288). Con ancheFermo vero (verifica-backup) si
// fermano solo root, il lucchetto e un primo avvio interrotto. Il lucchetto, se preso, va tenuto fino alla fine del comando e rilasciato dal
// chiamante (Rilascia su nil non fa niente); su un rifiuto è già lasciato. Va presa prima del lucchetto dei backup
// (ordine dei lucchetti: il giornale prima di tutti, come aggiorna).
func guardiaConsole(db string, ancheFermo bool) (*giornale.Lucchetto, error) {
	dati := filepath.Dir(db)
	if err := rifiutaRoot(); err != nil {
		return nil, &rootConsole{utente: utenteDeiDati(dati)}
	}
	if err := dbNonCollegamento(db); err != nil {
		return nil, err
	}
	l, err := prendiLucchettoOperazioni(dati)
	if err != nil {
		return nil, err
	}
	vuoto := databaseNonVuoto(db, ancheFermo)
	if ancheFermo {
		if vuoto != nil {
			_ = l.Rilascia()
			return nil, vuoto
		}
		return l, nil
	}
	let := giornale.Leggi(dati)
	stato := let.Stato
	// Leggi guarda se il lucchetto è tenuto per distinguere «in corso» da «interrotta»: lo teniamo noi, quindi
	// un'operazione senza esito qui è interrotta (un'altra in corso avrebbe tenuto il lucchetto).
	if stato == giornale.InCorso && l != nil {
		stato = giornale.Interrotta
	}
	if stato.Fermo() {
		_ = l.Rilascia()
		return nil, &giornaleFermoConsole{stato: stato, db: db}
	}
	richiesta := filepath.Join(dati, filepath.Base(scambio.CartellaRichiesta), scambio.NomeRichiesta)
	if _, err := os.Lstat(richiesta); !errors.Is(err, fs.ErrNotExist) {
		_ = l.Rilascia()
		return nil, &richiestaConsole{db: db}
	}
	if vuoto != nil { // per ultimo: un giornale fermo vince
		_ = l.Rilascia()
		return nil, vuoto
	}
	return l, nil
}

// rifiutoDellaConsole dice se err è un rifiuto di guardiaConsole (per i messaggi che lo dicono com'è).
func rifiutoDellaConsole(err error) bool {
	var f *giornaleFermoConsole
	var r *richiestaConsole
	return errors.Is(err, errRoot) || errors.Is(err, giornale.ErrOccupato) || errors.As(err, &r) || errors.As(err, &f)
}

// databaseNonVuoto rifiuta un database di zero byte (slice 288), prima che db.Apri lo riempia e lo faccia sembrare nuovo, e prima del
// lucchetto dei backup, che è il segno di un negozio che ha lavorato (backup.ControllaVuoto). Con ancheRovinato (verifica-backup, che
// serve proprio allora e non apre il database) si ferma solo una prima installazione interrotta.
func databaseNonVuoto(p string, ancheRovinato bool) error {
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() || fi.Size() != 0 {
		return nil
	}
	err := backup.ControllaVuoto(p)
	switch {
	case err == nil && ancheRovinato: // qui il giornale può essere fermo: nessun consiglio sui dati
		return fmt.Errorf("il database %s è vuoto (0 byte) e il negozio non risulta aver mai lavorato. Non ho fatto niente", p)
	case err == nil:
		return fmt.Errorf("il database %s è vuoto (0 byte), resto di un primo avvio interrotto. Se devi ancora mettere i dati (import o "+
			"ripristino) sposta da un'altra parte quel file, e gli stessi con -wal e -shm in fondo se ci sono, e fallo adesso, prima di avviare "+
			"GestRip; se no lo prepara «gestrip serve». Non ho fatto niente", p)
	case ancheRovinato:
		return nil
	}
	_, _ = fmt.Fprintf(os.Stderr, "gestrip: %v\n", err)
	return backup.PerIlTitolare(err)
}

// dbNonCollegamento rifiuta un -db il cui ultimo elemento è un collegamento simbolico (voce 51 di docs/domande-aperte.md,
// slice 223, D-230): i comandi prendono la cartella dei dati con filepath.Dir(-db), e con un collegamento lucchetto del
// giornale, giornale e secrets/ si cercherebbero nella cartella del collegamento e non in quella vera. Guarda solo
// l'ultimo elemento (Lstat): un collegamento nelle cartelle sopra va bene, perché la cartella è la stessa. Un -db che
// non c'è (o che non si riesce a guardare) passa: lo giudica il comando, come prima.
func dbNonCollegamento(db string) error {
	if fi, err := os.Lstat(db); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("-db %s è un collegamento simbolico: indica il file vero del database. Non ho fatto niente", db)
	}
	return nil
}
