// Package versione è la versione del programma e il suo formato (slice 208, D-209).
//
// La versione si mette al build:
//
//	go build -ldflags "-X github.com/L0cutus/gestrip/internal/versione.Versione=1.3.0" ./cmd/gestrip
//
// Senza -ldflags vale «sviluppo»: un programma così non accetta nessun pacchetto di aggiornamento.
//
// Il formato è MAJOR.MINOR.PATCH con, facoltativo, -beta.N (N intero ≥ 1). Ogni numero è fatto solo di cifre
// ASCII, senza zeri iniziali (lo zero da solo va bene); niente spazi, niente «v» davanti, nessun altro suffisso.
// Il confronto è quello di semver: 1.2.0-beta.3 < 1.2.0, beta.2 < beta.10.
package versione

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Sviluppo è la versione di un programma compilato senza -ldflags.
const Sviluppo = "sviluppo"

// Versione è la versione di questo programma; la imposta il build con -ldflags -X (vedi il commento del pacchetto).
var Versione = Sviluppo

// I due canali dei pacchetti: una versione -beta.N sta sul canale beta, le altre sullo stabile.
const (
	CanaleStabile = "stabile"
	CanaleBeta    = "beta"
)

// lunghezzaMassima è il testo più lungo che Analizza guarda (tre numeri a 20 cifre, -beta. e un quarto numero).
const lunghezzaMassima = 3*20 + 2 + len("-beta.") + 20

// prefissoBeta è il solo suffisso ammesso.
const prefissoBeta = "-beta."

// ErrVersioneNonValida è un testo che non è una versione nel formato di GestRip.
var ErrVersioneNonValida = errors.New("versione non valida")

// V è una versione analizzata. Beta = 0 è una versione stabile; Beta = N è -beta.N.
type V struct {
	Major, Minor, Patch uint64
	Beta                uint64
}

// Analizza legge una versione nel formato stretto; ogni altra forma è ErrVersioneNonValida.
func Analizza(s string) (V, error) {
	if len(s) > lunghezzaMassima {
		return V{}, fmt.Errorf("%w: testo troppo lungo", ErrVersioneNonValida)
	}
	base, beta, conBeta := strings.Cut(s, prefissoBeta)
	parti := strings.Split(base, ".")
	if len(parti) != 3 {
		return V{}, fmt.Errorf("%w: servono tre numeri separati da punti", ErrVersioneNonValida)
	}
	var v V
	for i, p := range parti {
		n, err := numero(p)
		if err != nil {
			return V{}, err
		}
		switch i {
		case 0:
			v.Major = n
		case 1:
			v.Minor = n
		default:
			v.Patch = n
		}
	}
	if conBeta {
		n, err := numero(beta)
		if err != nil {
			return V{}, err
		}
		if n == 0 {
			return V{}, fmt.Errorf("%w: beta.0 non esiste, si parte da beta.1", ErrVersioneNonValida)
		}
		v.Beta = n
	}
	return v, nil
}

// numero legge un numero di sole cifre ASCII, senza zeri iniziali, che sta in 64 bit.
func numero(p string) (uint64, error) {
	if p == "" {
		return 0, fmt.Errorf("%w: numero mancante", ErrVersioneNonValida)
	}
	for i := 0; i < len(p); i++ {
		if p[i] < '0' || p[i] > '9' {
			return 0, fmt.Errorf("%w: solo cifre", ErrVersioneNonValida)
		}
	}
	if len(p) > 1 && p[0] == '0' {
		return 0, fmt.Errorf("%w: niente zeri iniziali", ErrVersioneNonValida)
	}
	n, err := strconv.ParseUint(p, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: numero troppo grande", ErrVersioneNonValida)
	}
	return n, nil
}

// String è la versione nel formato di Analizza.
func (v V) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Beta > 0 {
		s += prefissoBeta + strconv.FormatUint(v.Beta, 10)
	}
	return s
}

// Canale è CanaleBeta per una -beta.N, CanaleStabile per le altre.
func (v V) Canale() string {
	if v.Beta > 0 {
		return CanaleBeta
	}
	return CanaleStabile
}

// Confronta dà -1, 0 o +1 come v è prima, uguale o dopo w. A parità dei tre numeri la beta viene prima della
// stabile, e fra due beta decide N.
func (v V) Confronta(w V) int {
	if c := cmp.Compare(v.Major, w.Major); c != 0 {
		return c
	}
	if c := cmp.Compare(v.Minor, w.Minor); c != 0 {
		return c
	}
	if c := cmp.Compare(v.Patch, w.Patch); c != 0 {
		return c
	}
	switch {
	case v.Beta == w.Beta:
		return 0
	case v.Beta == 0:
		return 1
	case w.Beta == 0:
		return -1
	}
	return cmp.Compare(v.Beta, w.Beta)
}
