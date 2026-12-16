package modelli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Stato è quello che Verifica trova nella cartella per una voce del catalogo.
type Stato int

const (
	// Assente: il file non c'è.
	Assente Stato = iota
	// Buono: dimensione e SHA-256 sono quelli del catalogo.
	Buono
	// DimensioneDiversa: il file c'è ma non ha la dimensione del catalogo.
	DimensioneDiversa
	// ImprontaDiversa: dimensione giusta, SHA-256 diversa.
	ImprontaDiversa
	// NonFile: al posto del file c'è un collegamento, una cartella o altro.
	NonFile
)

// String è lo stato come lo leggono i messaggi del comando.
func (s Stato) String() string {
	switch s {
	case Assente:
		return "non scaricato"
	case Buono:
		return "verificato"
	case DimensioneDiversa:
		return "dimensione sbagliata"
	case ImprontaDiversa:
		return "impronta SHA-256 sbagliata"
	case NonFile:
		return "non è un file normale"
	}
	return fmt.Sprintf("stato %d", int(s))
}

// Percorso è il file della voce nella cartella dei modelli.
func Percorso(cartella string, v Voce) string { return filepath.Join(cartella, v.File) }

// Verifica guarda il file della voce nella cartella: senza seguire collegamenti, prima la
// dimensione e poi lo SHA-256 del file intero (letto dal disco). Non scrive niente. Un errore è
// solo un errore di lettura o il contesto finito.
func Verifica(ctx context.Context, cartella string, v Voce) (Stato, error) {
	p := Percorso(cartella, v)
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return Assente, nil
	}
	if err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() {
		return NonFile, nil
	}
	if fi.Size() != v.Dimensione {
		return DimensioneDiversa, nil
	}
	f, err := apriInLettura(p)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }() // solo lettura: niente da perdere
	fi, err = f.Stat()
	if err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() {
		return NonFile, nil
	}
	impronta, n, err := improntaDi(ctx, f)
	if err != nil {
		return 0, err
	}
	if n != v.Dimensione {
		return DimensioneDiversa, nil // cambiato fra lo stat e la lettura
	}
	if impronta != v.SHA256 {
		return ImprontaDiversa, nil
	}
	return Buono, nil
}

// Parziale dice quanti byte di uno scaricamento interrotto ci sono (<file>.parziale), se c'è.
func Parziale(cartella string, v Voce) (int64, bool) {
	fi, err := os.Lstat(Percorso(cartella, v) + EstensioneParziale)
	if err != nil || !fi.Mode().IsRegular() {
		return 0, false
	}
	return fi.Size(), true
}

// improntaDi dà lo SHA-256 esadecimale del file dall'inizio e i byte letti; si ferma con il
// contesto (un modello può essere di qualche GB).
func improntaDi(ctx context.Context, f *os.File) (string, int64, error) {
	h := sha256.New()
	n, err := copiaConContesto(ctx, h, io.NewSectionReader(f, 0, 1<<62))
	if err != nil {
		return "", n, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// copiaConContesto copia r in h a blocchi di 1 MiB e guarda il contesto fra un blocco e l'altro.
func copiaConContesto(ctx context.Context, h hash.Hash, r io.Reader) (int64, error) {
	buf := make([]byte, 1<<20)
	var n int64
	for {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		m, err := r.Read(buf)
		if m > 0 {
			_, _ = h.Write(buf[:m]) // hash.Hash.Write non sbaglia mai
			n += int64(m)
		}
		if errors.Is(err, io.EOF) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
	}
}
