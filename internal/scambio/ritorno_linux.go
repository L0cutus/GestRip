//go:build linux

package scambio

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
)

// Il lato root della copia del database e del ritorno automatico (slice 212, D-222). Root non apre mai SQLite: la
// copia la fa il binario vecchio come utente del servizio (copiaVera); root controlla i file con fstat su descrittori
// aperti con O_NOFOLLOW (O_PATH per i file), sposta solo con rinomine relative a cartelle aperte senza seguire
// collegamenti (renameat2 RENAME_NOREPLACE: mai sopra un nome che c'è) e vuole tutto dell'utente del servizio, come
// la cartella della richiesta della 211b. Una rinomina non segue mai un collegamento simbolico: al peggio sposta il
// collegamento stesso, mai il file a cui punta.

// apriCartellaDellUtente apre la cartella nome (relativa a dfd, o assoluta con unix.AT_FDCWD) senza seguire
// collegamenti e controlla che sia una cartella dell'utente del servizio non scrivibile da gruppo e altri.
func (a *ambiente) apriCartellaDellUtente(dfd int, nome string, u Utente) (int, error) {
	fd, err := unix.Openat(dfd, nome, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("cartella %s: %w", nome, err)
	}
	var st statoFile
	if err := a.fstat(fd, &st); err != nil {
		_ = unix.Close(fd)
		return -1, fmt.Errorf("cartella %s: %w", nome, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != u.Uid || st.Mode&0o022 != 0 {
		_ = unix.Close(fd)
		return -1, pubblico(fmt.Sprintf("la cartella %s non è dell'utente del servizio o è scrivibile da gruppo e altri",
			filepath.Base(nome)))
	}
	return fd, nil
}

// fileDellUtente guarda il file nome nella cartella dfd senza seguirlo: assente → presente false, nessun errore;
// altrimenti deve essere un file normale dell'utente del servizio senza i bit di permesso in vietati.
func (a *ambiente) fileDellUtente(dfd int, nome string, u Utente, vietati uint32) (infoFile, error) {
	fd, err := unix.Openat(dfd, nome, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return infoFile{}, nil
	}
	if err != nil {
		return infoFile{}, fmt.Errorf("%s: %w", nome, err)
	}
	defer func() { _ = unix.Close(fd) }() // solo un O_PATH
	var st statoFile
	if err := a.fstat(fd, &st); err != nil {
		return infoFile{}, fmt.Errorf("%s: %w", nome, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Uid != u.Uid || st.Mode&vietati != 0 {
		return infoFile{}, pubblico(fmt.Sprintf("%s non è un file normale dell'utente del servizio con i permessi giusti "+
			"(un collegamento simbolico non va)", nome))
	}
	return infoFile{presente: true, dimensione: st.Size, dev: uint64(st.Dev), ino: st.Ino, scritto: clock.DaUnix(st.Mtim.Unix())}, nil
}

// accanto sono i file che SQLite tiene accanto al database: vanno con lui (un -wal o un -journal rimasti accanto alla
// copia rimessa verrebbero applicati a lei).
var accanto = []string{"-wal", "-shm", "-journal"}

// controllaSpazio, prima di fermare il servizio: il database deve essere un file normale dell'utente del servizio
// nella sua cartella, e nella cartella deve esserci posto per la copia (database più -wal) più MargineSpazio.
func (a *ambiente) controllaSpazio(u Utente) error {
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	db, err := a.fileDellUtente(dfd, NomeDatabase, u, 0o022)
	if err != nil {
		return err
	}
	if !db.presente {
		return pubblico("il database non c'è")
	}
	wal, err := a.fileDellUtente(dfd, NomeDatabase+"-wal", u, 0o022)
	if err != nil {
		return err
	}
	libero, err := a.spazioLibero(a.cartellaDati)
	if err != nil {
		return fmt.Errorf("spazio libero: %w", err)
	}
	if serve := uint64(db.dimensione+wal.dimensione) + MargineSpazio; libero < serve {
		return pubblico(fmt.Sprintf("spazio libero insufficiente per la copia del database: servono %d MiB, liberi %d MiB",
			(serve+(1<<20)-1)>>20, libero>>20))
	}
	return nil
}

// apriCopia apre la cartella della copia del giro (CartellaCopie/<id>) dentro la cartella dei dati già aperta.
func (a *ambiente) apriCopia(dfd int, id string, u Utente) (int, error) {
	pfd, err := a.apriCartellaDellUtente(dfd, CartellaCopie, u)
	if err != nil {
		return -1, err
	}
	defer func() { _ = unix.Close(pfd) }() // solo lettura
	return a.apriCartellaDellUtente(pfd, id, u)
}

// controllaCopiaIn: nella cartella della copia c'è gestrip.db, file normale dell'utente del servizio, senza permessi
// per gruppo e altri (0600 o meno), non vuoto, nessun -wal o -journal (la copia è un file solo, journal DELETE) e
// l'intestazione non in WAL (copiaNonInWAL). Dà dispositivo, inode e dimensione della copia.
func (a *ambiente) controllaCopiaIn(cfd int, u Utente) (infoFile, error) {
	c, err := a.fileDellUtente(cfd, NomeDatabase, u, 0o077)
	if err != nil {
		return infoFile{}, err
	}
	if !c.presente || c.dimensione == 0 {
		return infoFile{}, pubblico("la copia del database non c'è o è vuota")
	}
	for _, s := range []string{"-wal", "-journal"} {
		v, err := a.fileDellUtente(cfd, NomeDatabase+s, u, 0o077)
		switch {
		case err != nil:
			return infoFile{}, errors.Join(pubblico("accanto alla copia del database c'è un "+s+" che non è un file "+
				"normale dell'utente del servizio (per esempio un collegamento simbolico): la copia non si usa"), err)
		case v.presente:
			return infoFile{}, pubblico("accanto alla copia del database c'è un " + s + ": la copia deve essere un file solo")
		}
	}
	if err := a.copiaNonInWAL(cfd, c); err != nil {
		return infoFile{}, err
	}
	return c, nil
}

// copiaNonInWAL rifiuta una copia con l'intestazione in WAL (slice 223, D-230): la copia per il ritorno nasce in
// journal DELETE; se è in WAL qualcuno l'ha aperta come la apre serve dopo la copia (anche chiusa in modo ordinato,
// senza -wal accanto) e non è più la copia di prima. Root legge solo i primi 20 byte, con O_NOFOLLOW e senza bloccarsi,
// dallo stesso file controllato (dispositivo e inode); non apre mai SQLite. Un file che non comincia come un
// database SQLite non si giudica qui.
func (a *ambiente) copiaNonInWAL(cfd int, c infoFile) error {
	fd, err := unix.Openat(cfd, NomeDatabase, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("copia del database: %w", err)
	}
	defer func() { _ = unix.Close(fd) }() // solo lettura
	var st statoFile
	if err := a.fstat(fd, &st); err != nil {
		return fmt.Errorf("copia del database: %w", err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || uint64(st.Dev) != c.dev || st.Ino != c.ino {
		return pubblico("la copia del database è cambiata durante il controllo: la copia non si usa")
	}
	b := make([]byte, LunghezzaIntestazione)
	n, err := unix.Pread(fd, b, 0)
	if err != nil {
		return fmt.Errorf("intestazione della copia del database: %w", err)
	}
	if IntestazioneInWAL(b[:n]) {
		return pubblico("la copia del database è in modalità WAL: è stata aperta da un programma dopo la copia e non " +
			"è più la copia di prima; la copia non si usa")
	}
	return nil
}

// copiaPrima fa fare la copia del database al binario vecchio, come utente del servizio, e la controlla da root.
func (a *ambiente) copiaPrima(ctx context.Context, g *giro) error {
	if err := a.copiaDB.Copia(ctx, binarioDi(a.radice, g.da), g.ric.Id, g.utente); err != nil {
		return err
	}
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, g.utente)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	cfd, err := a.apriCopia(dfd, g.ric.Id, g.utente)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(cfd) }() // solo lettura
	c, err := a.controllaCopiaIn(cfd, g.utente)
	if err != nil {
		return err
	}
	g.copia = c
	return nil
}

// erroreRitorno dice a che punto si è fermato il ritorno del database: toccato vuol dire che la cartella dei dati NON
// è più com'era (una rinomina non disfatta, o la copia già al posto del database).
type erroreRitorno struct {
	err     error
	toccato bool
	// copiaAlPosto: la copia è già al posto del database, manca solo l'fsync.
	copiaAlPosto bool
	// rimasti: i suffissi dei file che il disfacimento non ha rimesso al loro posto ("" è gestrip.db).
	rimasti []string
}

// dove è la frase sui dati quando toccato, con quali e il posto in cui si mettevano da parte: non si può dire che sono tutti lì.
func (e *erroreRitorno) dove(quali, posto string) string {
	s := "; " + quali + " possono essere in " + posto + ", " + aggiorna.NotaDatiIncerti
	if len(e.rimasti) > 0 {
		s += " (non al suo posto: " + NomeDatabase + strings.Join(e.rimasti, ", "+NomeDatabase) + ")"
	}
	return s
}

func (e *erroreRitorno) Error() string { return e.err.Error() }
func (e *erroreRitorno) Unwrap() error { return e.err }

// rimettiIlDatabase, a servizio fermo: il database di adesso e i suoi -wal, -shm, -journal vanno da parte con una
// rinomina a dopo, gestrip.db.dopo-<id>-<UTC> (stessi suffissi, così il gruppo si apre ancora come un database; mai
// cancellati), poi la copia di prima va al posto del database, poi fsync delle due cartelle (scambiaIlDatabase). L'errore è
// sempre un *erroreRitorno: se non dice toccato, con quel nome non è rimasto niente.
func (a *ambiente) rimettiIlDatabase(g *giro, dopo string) error {
	u := g.utente
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return &erroreRitorno{err: err}
	}
	defer func() { _ = unix.Close(dfd) }() // le scritture si chiudono con l'fsync in scambiaIlDatabase
	cfd, err := a.apriCopia(dfd, g.ric.Id, u)
	if err != nil {
		return &erroreRitorno{err: err}
	}
	defer func() { _ = unix.Close(cfd) }()
	return a.scambiaIlDatabase(u, dfd, cfd, g.copia, dfd, dopo)
}

// scambiaIlDatabase, a servizio fermo: il database della cartella dfd e i suoi -wal, -shm, -journal vanno da parte
// con rinomine nella cartella dest con il nome base (più gli stessi suffissi; dest può essere dfd stessa), poi la copia
// (gestrip.db nella cartella cfd) va al posto del database, poi fsync delle cartelle. Prima tutti i controlli (copia:
// la stessa controllata prima, stesso dispositivo, inode, dimensione e ora di scrittura; database e vicini: file normali dell'utente del
// servizio). Se una rinomina fallisce, quelle già fatte si disfano in ordine inverso. L'errore è sempre un
// *erroreRitorno: toccato se la cartella dei dati non è più com'era.
func (a *ambiente) scambiaIlDatabase(u Utente, dfd, cfd int, copia infoFile, dest int, base string) error {
	c, err := a.controllaCopiaIn(cfd, u)
	if err != nil {
		return &erroreRitorno{err: err}
	}
	if c.dev != copia.dev || c.ino != copia.ino || c.dimensione != copia.dimensione || !c.scritto.Equal(copia.scritto) {
		return &erroreRitorno{err: pubblico("la copia del database non è più quella controllata dopo averla fatta " +
			"(file, dimensione o ora cambiati): non la rimetto")}
	}
	db, err := a.fileDellUtente(dfd, NomeDatabase, u, 0o022)
	if err != nil {
		return &erroreRitorno{err: err}
	}
	if !db.presente {
		return &erroreRitorno{err: pubblico("il database attuale non c'è")}
	}
	daSpostare := []string{""}
	for _, s := range accanto {
		v, err := a.fileDellUtente(dfd, NomeDatabase+s, u, 0o022)
		if err != nil {
			return &erroreRitorno{err: err}
		}
		if v.presente {
			daSpostare = append(daSpostare, s)
		}
	}
	// sincronizza fa l'fsync della cartella dei dati e, se è un'altra, di quella dove vanno i dati messi da parte.
	sincronizza := func() error {
		err := a.fsyncCartella(dfd)
		if dest != dfd {
			err = errors.Join(err, a.fsyncCartella(dest))
		}
		return err
	}
	var fatti []string
	// disfa rimette i nomi spostati; se non riesce, l'errore dice che la cartella non è più com'era.
	disfa := func(causa error) error {
		var errD error
		var rimasti []string
		for i := len(fatti) - 1; i >= 0; i-- {
			if err := a.rinominaIn(dest, base+fatti[i], dfd, NomeDatabase+fatti[i]); err != nil {
				errD = errors.Join(errD, fmt.Errorf("%s non rimesso al suo posto: %w", NomeDatabase+fatti[i], err))
				rimasti = append(rimasti, fatti[i])
			}
		}
		if errD == nil && len(fatti) > 0 {
			errD = sincronizza()
		}
		if errD != nil {
			return &erroreRitorno{err: errors.Join(causa, errD), toccato: true, rimasti: rimasti}
		}
		return &erroreRitorno{err: causa}
	}
	for _, s := range daSpostare {
		if err := a.rinominaIn(dfd, NomeDatabase+s, dest, base+s); err != nil {
			return disfa(fmt.Errorf("%s messo da parte: %w", NomeDatabase+s, err))
		}
		fatti = append(fatti, s)
	}
	if err := a.rinominaIn(cfd, NomeDatabase, dfd, NomeDatabase); err != nil {
		return disfa(fmt.Errorf("copia di prima al posto del database: %w", err))
	}
	// Durevole prima di toccare current: senza, un blackout potrebbe riportare il database lasciato sotto la versione
	// di prima (D-204).
	if err := errors.Join(sincronizza(), a.fsyncCartella(cfd)); err != nil {
		return &erroreRitorno{err: fmt.Errorf("fsync dopo le rinomine: %w", err), toccato: true, copiaAlPosto: true}
	}
	return nil
}

// fsyncDescrittore è l'fsync di una cartella aperta (a.fsyncCartella nel programma).
func fsyncDescrittore(fd int) error {
	if err := unix.Fsync(fd); err != nil {
		return fmt.Errorf("fsync: %w", err)
	}
	return nil
}

// rinominaSenzaSovrascrivereIn è renameat2 con RENAME_NOREPLACE fra due cartelle aperte.
func rinominaSenzaSovrascrivereIn(dfdDa int, da string, dfdA int, a string) error {
	if err := unix.Renameat2(dfdDa, da, dfdA, a, unix.RENAME_NOREPLACE); err != nil {
		return fmt.Errorf("rinomina di %s in %s: %w", da, a, err)
	}
	return nil
}

// copiaVera lancia `binario copia-per-il-ritorno id` come utente del servizio, mai come root, come `versione`:
// ambiente vuoto, cartella «/», stdin da /dev/null, gruppo di processi suo, tempo massimo; stderr (con un tetto) va
// nell'errore, quindi nel giornale di systemd.
type copiaVera struct {
	tempo time.Duration
	// senzaCambioUtente: solo i test (che non sono root) non cambiano utente.
	senzaCambioUtente bool
}

func (c copiaVera) Copia(ctx context.Context, binario, id string, u Utente) error {
	if u.Uid == 0 || u.Gid == 0 {
		return errors.New("la copia del database non gira mai come root")
	}
	ctx, annulla := context.WithTimeout(ctx, c.tempo)
	defer annulla()
	cmd := exec.CommandContext(ctx, binario, ComandoCopia, id)
	cmd.Env = []string{}
	cmd.Dir = "/"
	cmd.Stdin = nil
	var uscita limitato
	cmd.Stdout = &uscita
	cmd.Stderr = &uscita
	figlioNelSuoGruppo(cmd)
	if !c.senzaCambioUtente {
		cmd.SysProcAttr.Credential = credenziale(u)
	}
	err := cmd.Run()
	switch {
	case ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("copia del database: tempo massimo di %v scaduto", c.tempo)
	case err != nil:
		return fmt.Errorf("copia del database (%s %s): %w: %s", ComandoCopia, id, err, uscita.b.String())
	}
	return nil
}
