//go:build linux

package pulizia

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// Tipi di una voce vista con fstatat senza seguire i collegamenti.
const (
	tipoAltro = iota
	tipoFile
	tipoCartella
)

// voceDisco è una voce di una cartella aperta.
type voceDisco struct {
	nome     string
	tipo     int
	modifica time.Time
}

// cartella è una cartella aperta con O_NOFOLLOW: ogni operazione è relativa al suo descrittore, nessun collegamento
// simbolico si segue. Una cartella nil (che non c'è) non ha voci.
type cartella struct{ fd int }

// Agganci per i test.
var (
	// rinomina è renameat2 RENAME_NOREPLACE nella stessa cartella.
	rinomina = func(fd int, da, a string) error { return unix.Renameat2(fd, da, fd, a, unix.RENAME_NOREPLACE) }
	// dopoRinomina si chiama fra la rinomina nella temporanea e la rimozione (nil nel programma): uno stop a metà.
	dopoRinomina func(temporanea string) error
)

const flagCartella = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// apriCartella apre il percorso (l'ultimo pezzo non deve essere un collegamento simbolico).
func apriCartella(percorso string) (*cartella, error) {
	fd, err := unix.Open(percorso, flagCartella, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w (deve essere una cartella vera, non un collegamento)", percorso, err)
	}
	return &cartella{fd: fd}, nil
}

// sotto apre la sottocartella nome; (nil, nil) se non c'è; un errore se è un collegamento simbolico o altro.
func (c *cartella) sotto(nome string) (*cartella, error) {
	fd, err := unix.Openat(c.fd, nome, flagCartella, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w (deve essere una cartella vera, non un collegamento: non la tocco)", nome, err)
	}
	return &cartella{fd: fd}, nil
}

func (c *cartella) chiudi() {
	if c != nil {
		_ = unix.Close(c.fd)
	}
}

// elenca dà le voci con tipo e data di modifica (fstatat senza seguire).
func (c *cartella) elenca() ([]voceDisco, error) {
	if c == nil {
		return nil, nil
	}
	nomi, err := nomiDi(c.fd)
	if err != nil {
		return nil, err
	}
	voci := make([]voceDisco, 0, len(nomi))
	for _, n := range nomi {
		var st unix.Stat_t
		if err := unix.Fstatat(c.fd, n, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			continue // sparita nel frattempo
		}
		voci = append(voci, voceDisco{nome: n, tipo: tipoDi(st.Mode), modifica: istante(st.Mtim)})
	}
	return voci, nil
}

// istante è la data di modifica in UTC (time.Unix darebbe un istante in time.Local, che fuori da internal/clock non
// si usa: guardia_test.go).
func istante(t unix.Timespec) time.Time {
	sec, nsec := t.Unix()
	return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(sec)*time.Second + time.Duration(nsec))
}

func tipoDi(m uint32) int {
	switch m & unix.S_IFMT {
	case unix.S_IFREG:
		return tipoFile
	case unix.S_IFDIR:
		return tipoCartella
	}
	return tipoAltro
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

// togli cancella la voce nome, che deve essere una cartella vera (èCartella) o un file normale: prima la rinomina,
// atomica e senza sostituire, in una temporanea della pulizia nella stessa cartella con fsync della cartella, poi la
// rimozione senza seguire collegamenti. Un tipo diverso (un collegamento simbolico al posto della cartella o del file)
// non si tocca.
func (c *cartella) togli(nome string, èCartella bool) error {
	var st unix.Stat_t
	if err := unix.Fstatat(c.fd, nome, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	atteso := tipoFile
	if èCartella {
		atteso = tipoCartella
	}
	if tipoDi(st.Mode) != atteso {
		return fmt.Errorf("non è una cartella vera o un file normale (forse un collegamento): non la tocco")
	}
	var caso [8]byte
	if _, err := rand.Read(caso[:]); err != nil {
		return err
	}
	tmp := PrefissoTemporanea + hex.EncodeToString(caso[:])
	if err := rinomina(c.fd, nome, tmp); err != nil {
		return fmt.Errorf("rinomina nella temporanea: %w", err)
	}
	if err := unix.Fsync(c.fd); err != nil {
		return fmt.Errorf("fsync dopo la rinomina (la temporanea %s la toglie il giro dopo): %w", tmp, err)
	}
	if dopoRinomina != nil {
		if err := dopoRinomina(tmp); err != nil {
			return err
		}
	}
	if err := c.rimuoviTutto(tmp); err != nil {
		return fmt.Errorf("rimozione non finita (la temporanea %s la toglie il giro dopo): %w", tmp, err)
	}
	return nil
}

// rimuoviTutto toglie la voce nome; se è una cartella vera, prima il suo contenuto. Mai seguire un collegamento
// simbolico: si toglie il collegamento. I collegamenti fissi dei media in messi-da-parte tolgono solo il nome.
func (c *cartella) rimuoviTutto(nome string) error { return rimuovi(c.fd, nome, 0) }

func rimuovi(fd int, nome string, profondita int) error {
	if profondita > 64 {
		return fmt.Errorf("%s: cartelle annidate troppo in profondità", nome)
	}
	var st unix.Stat_t
	if err := unix.Fstatat(fd, nome, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return nil
		}
		return err
	}
	if tipoDi(st.Mode) != tipoCartella {
		return unix.Unlinkat(fd, nome, 0)
	}
	cfd, err := unix.Openat(fd, nome, flagCartella, 0)
	if err != nil {
		return err
	}
	nomi, err := nomiDi(cfd)
	if err == nil {
		for _, n := range nomi {
			if err = rimuovi(cfd, n, profondita+1); err != nil {
				break
			}
		}
	}
	_ = unix.Close(cfd)
	if err != nil {
		return err
	}
	return unix.Unlinkat(fd, nome, unix.AT_REMOVEDIR)
}
