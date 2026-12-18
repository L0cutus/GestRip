package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"golang.org/x/term"
)

// MinimoPassword è la lunghezza minima della password della chiave, in caratteri (D-213).
const MinimoPassword = 12

// errNienteTerminale: la password si chiede solo da un terminale, mai da argomenti, variabili d'ambiente o pipe.
var errNienteTerminale = errors.New("la password si scrive solo dal terminale, e qui l'ingresso non è un terminale " +
	"(pipe, file o programma): lancia il comando a mano in un terminale, senza «<», «|» o redirezioni")

// leggiPassword chiede la password sul terminale, senza eco, scrivendo la domanda su stderr. I test la sostituiscono
// (aggancio interno, non esportato); il programma vero la legge solo dallo standard input se è un terminale.
var leggiPassword = leggiPasswordDalTerminale

func leggiPasswordDalTerminale(domanda string, stderr io.Writer) ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, errNienteTerminale
	}
	// Con un segnale durante la lettura il terminale torna come prima (con l'eco): lo fa la pulizia.
	stato, err := term.GetState(fd)
	if err != nil {
		return nil, errNienteTerminale
	}
	togli := allaFine(func() { _ = term.Restore(fd, stato) })
	defer togli()
	_, _ = fmt.Fprint(stderr, domanda)
	p, err := term.ReadPassword(fd)
	_, _ = fmt.Fprintln(stderr)
	if err != nil {
		return nil, fmt.Errorf("non riesco a leggere la password dal terminale: %v", err)
	}
	blocca(p, stderr)
	return p, nil
}

// passwordAbbastanzaLunga rifiuta una password con meno di MinimoPassword caratteri.
func passwordAbbastanzaLunga(pw []byte) error {
	if n := utf8.RuneCount(pw); n < MinimoPassword {
		return fmt.Errorf("la password è troppo corta (%d caratteri): ne servono almeno %d, per esempio quattro parole a caso", n, MinimoPassword)
	}
	return nil
}

// azzera mette a zero i byte di un segreto (password, file della chiave) dopo l'uso. Le copie fatte dalla libreria
// minisign (che prende la password come string) non si possono azzerare da qui.
func azzera(b []byte) {
	clear(b)
}
