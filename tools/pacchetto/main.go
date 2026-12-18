// Comando pacchetto: crea la chiave di firma, crea e firma i pacchetti di aggiornamento di GestRip e li verifica con una
// chiave data (slice 209, D-213; formato e verifica della slice 208, D-209; la chiave privata non sta mai su un disco
// fisso, D-201).
//
// È un programma a parte: non entra nel binario gestrip, che continua a usare solo le sue chiavi incorporate.
//
//	pacchetto chiave-nuova -out CARTELLA
//	pacchetto crea -versione V -da CARTELLA -chiave FILE -out CARTELLA
//	pacchetto verifica -chiave-pubblica FILE -versione-programma V CARTELLA
//
// Uscite: 0 riuscito, 1 rifiuto o errore (messaggio «pacchetto: …» su stderr), 2 uso sbagliato. La procedura per
// Stefano è in tools/pacchetto/README.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const uso = `uso:
  pacchetto chiave-nuova -out CARTELLA
  pacchetto crea -versione V -da CARTELLA -chiave FILE -out CARTELLA
  pacchetto verifica -chiave-pubblica FILE -versione-programma V CARTELLA
`

// errUso è un uso sbagliato del comando (uscita 2).
type errUso struct{ messaggio string }

func (e *errUso) Error() string { return e.messaggio }

func usoSbagliato(formato string, a ...any) error {
	return &errUso{messaggio: fmt.Sprintf(formato, a...)}
}

func main() {
	proteggiProcesso()
	gestisciSegnali()
	os.Exit(esegui(os.Args[1:], os.Stdout, os.Stderr))
}

// esegui fa il comando e dà il codice di uscita.
func esegui(argomenti []string, stdout, stderr io.Writer) int {
	if avvisoProva != "" {
		_, _ = fmt.Fprintln(stderr, avvisoProva)
	}
	if len(argomenti) == 0 {
		_, _ = fmt.Fprint(stderr, uso)
		return 2
	}
	var err error
	switch argomenti[0] {
	case "chiave-nuova":
		err = comandoChiaveNuova(argomenti[1:], stdout, stderr)
	case "crea":
		err = comandoCrea(argomenti[1:], stdout, stderr)
	case "verifica":
		err = comandoVerifica(argomenti[1:], stdout, stderr)
	default:
		err = usoSbagliato("comando sconosciuto %q", argomenti[0])
	}
	var u *errUso
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		_, _ = fmt.Fprint(stderr, uso)
		return 2
	case errors.As(err, &u):
		_, _ = fmt.Fprintf(stderr, "pacchetto: %s\n%s", u.messaggio, uso)
		return 2
	}
	_, _ = fmt.Fprintf(stderr, "pacchetto: %s\n", err)
	return 1
}

// leggiOpzioni legge le opzioni di un comando; le opzioni elencate in obbligatorie devono esserci e non essere vuote.
// Dà gli argomenti che restano.
func leggiOpzioni(fs *flag.FlagSet, argomenti []string, obbligatorie ...string) ([]string, error) {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(argomenti); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, err
		}
		return nil, usoSbagliato("%s: %v", fs.Name(), err)
	}
	for _, o := range obbligatorie {
		if fs.Lookup(o).Value.String() == "" {
			return nil, usoSbagliato("%s: manca -%s", fs.Name(), o)
		}
	}
	return fs.Args(), nil
}
