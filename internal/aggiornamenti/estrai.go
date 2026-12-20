package aggiornamenti

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// massimoVoci è il tetto delle voci del tar: i file del pacchetto (pacchetto.MassimoFile) più manifest e firma, e
// altrettante cartelle.
const massimoVoci = 2*pacchetto.MassimoFile + 2

// estraiTar estrae il tar del pacchetto nella cartella dest, che non deve esistere (si crea 0700). Il contenitore è un
// tar semplice, senza compressione (niente bombe di decompressione: i byte estratti non superano il tar, che ha già la
// SHA-256 dell'indice). Regole: solo cartelle e file normali (collegamenti, dispositivi, FIFO e ogni altro tipo si
// rifiutano), percorsi relativi e puliti (niente «/» all'inizio, «..», «.», «//», «\», caratteri di controllo, UTF-8
// non valido; i tetti di lunghezza della 208), ogni nome una volta sola, al più massimoVoci voci, ogni file al più
// pacchetto.MassimoPerFile e tutti insieme al più limite byte. Tutto si scrive dentro un os.Root aperto su dest
// (nessuna uscita, nemmeno con un collegamento comparso), file nuovi (O_EXCL) 0600 o 0700 se nel tar hanno un bit x,
// cartelle 0700. Con un errore dest resta a metà: la toglie chi chiama. Il contenuto lo controlla poi pacchetto.Verifica
// (inventario esatto, dimensioni e impronte firmate).
func estraiTar(file, dest string, limite int64) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // solo lettura
	if err := os.Mkdir(dest, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	tr := tar.NewReader(f)
	viste := map[string]bool{}
	var totale int64
	for n := 1; ; n++ {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tar illeggibile: %w", err)
		}
		if n > massimoVoci {
			return fmt.Errorf("il tar ha più di %d voci", massimoVoci)
		}
		nome := h.Name
		if h.Typeflag == tar.TypeDir {
			nome = strings.TrimSuffix(nome, "/")
		}
		if motivo := percorsoNonValido(nome); motivo != "" {
			return fmt.Errorf("percorso non valido nel tar (%s): %q", motivo, visibile(nome))
		}
		if viste[nome] {
			return fmt.Errorf("%q compare due volte nel tar", visibile(nome))
		}
		viste[nome] = true
		switch h.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(nome, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if h.Size < 0 || h.Size > pacchetto.MassimoPerFile {
				return fmt.Errorf("%q oltre il tetto di %d byte per file", visibile(nome), int64(pacchetto.MassimoPerFile))
			}
			if totale += h.Size; totale > limite {
				return fmt.Errorf("il contenuto del tar va oltre il tetto di %d byte", limite)
			}
			if err := scriviFile(root, tr, nome, h); err != nil {
				return err
			}
		default:
			return fmt.Errorf("tipo di voce non ammesso per %q (solo cartelle e file normali)", visibile(nome))
		}
	}
}

// scriviFile scrive un file del tar dentro root, creando le cartelle sopra.
func scriviFile(root *os.Root, tr io.Reader, nome string, h *tar.Header) error {
	if d := path.Dir(nome); d != "." {
		if err := root.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	modo := os.FileMode(0o600)
	if h.Mode&0o111 != 0 {
		modo = 0o700
	}
	out, err := root.OpenFile(nome, os.O_WRONLY|os.O_CREATE|os.O_EXCL, modo)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(tr, h.Size))
	if err == nil && n != h.Size {
		err = fmt.Errorf("%q più corto di quanto dice il tar", visibile(nome))
	}
	if err == nil {
		err = out.Chmod(modo) // qualunque sia la umask
	}
	return errors.Join(err, out.Close())
}

// percorsoNonValido dice perché un nome del tar non va bene ("" se va bene).
func percorsoNonValido(p string) string {
	switch {
	case p == "" || p == ".":
		return "vuoto"
	case strings.HasPrefix(p, "/"):
		return "assoluto"
	case !utf8.ValidString(p):
		return "UTF-8 non valido"
	case strings.ContainsFunc(p, func(r rune) bool { return unicode.IsControl(r) || r == '\\' }):
		return "caratteri di controllo o «\\»"
	case path.Clean(p) != p:
		return "non pulito"
	case len(p) > pacchetto.MassimoPercorso:
		return "troppo lungo"
	}
	for _, pezzo := range strings.Split(p, "/") {
		if pezzo == ".." {
			return "risale con «..»"
		}
		if len(pezzo) > pacchetto.MassimoNome {
			return "nome troppo lungo"
		}
	}
	return ""
}

// visibile rende visibili i caratteri strani di un nome e lo accorcia, per i messaggi.
func visibile(s string) string {
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	q := fmt.Sprintf("%+q", s)
	return q[1 : len(q)-1]
}
