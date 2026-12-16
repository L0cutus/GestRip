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
	st, _, _, err := verifica(ctx, cartella, v, nil, nil)
	return st, err
}

// verifica è Verifica per Ricordo. La chiave viene da f.Stat() del file aperto che si legge. ricordato, se c'è, riceve
// la chiave prima del calcolo e può dare l'esito senza leggere; dopo, se c'è, gira fra la lettura e lo stat «dopo»
// (solo i test). Dà la chiave del file letto e se l'esito vale per quella chiave (falso se il file è cambiato durante il
// calcolo o se non c'è chiave): la chiave data è quella «dopo», che vale per i byte letti solo se uguale a «prima».
func verifica(ctx context.Context, cartella string, v Voce, ricordato func(chiaveFile) (Stato, bool),
	dopo func()) (Stato, chiaveFile, bool, error) {
	var nessuna chiaveFile
	p := Percorso(cartella, v)
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return Assente, nessuna, false, nil
	}
	if err != nil {
		return 0, nessuna, false, err
	}
	if !fi.Mode().IsRegular() {
		return NonFile, nessuna, false, nil
	}
	if fi.Size() != v.Dimensione {
		return DimensioneDiversa, nessuna, false, nil
	}
	f, err := apriInLettura(p)
	if err != nil {
		return 0, nessuna, false, err
	}
	defer func() { _ = f.Close() }() // solo lettura: niente da perdere
	fi, err = f.Stat()
	if err != nil {
		return 0, nessuna, false, err
	}
	if !fi.Mode().IsRegular() {
		return NonFile, nessuna, false, nil
	}
	prima, conChiave := chiaveDaInfo(fi)
	if conChiave && ricordato != nil {
		if st, ok := ricordato(prima); ok {
			return st, prima, true, nil
		}
	}
	impronta, n, err := improntaDi(ctx, f)
	if err != nil {
		return 0, nessuna, false, err
	}
	if dopo != nil {
		dopo()
	}
	st := Buono
	switch {
	case n != v.Dimensione:
		st = DimensioneDiversa // cambiato fra lo stat e la lettura
	case impronta != v.SHA256:
		st = ImprontaDiversa
	}
	if !conChiave {
		return st, nessuna, false, nil
	}
	fi, err = f.Stat()
	if err != nil {
		return st, nessuna, false, nil
	}
	ora, ok := chiaveDaInfo(fi)
	return st, ora, ok && ora == prima, nil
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
