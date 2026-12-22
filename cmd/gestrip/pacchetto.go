package main

// gestrip versione e gestrip verifica-pacchetto (slice 208, D-209). La verifica è in internal/pacchetto, la versione in
// internal/versione. verifica-pacchetto non installa e non scrive niente: dice se una cartella è un pacchetto di
// aggiornamento buono per questo programma. Uscite: 0 buono, 1 rifiutato, 2 uso sbagliato.

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// errUsoVersione e errUsoVerificaPacchetto: argomenti sbagliati, main esce con 2.
var (
	errUsoVersione          = errors.New("uso: gestrip versione")
	errUsoVerificaPacchetto = errors.New("uso: gestrip verifica-pacchetto CARTELLA   (una cartella sola; se il nome comincia con «-» scrivi ./-NOME)")
)

// comandoVersione stampa la versione del programma («sviluppo» se compilato senza -ldflags) e, dalla 214, le righe
// «sa: …» delle capacità (scambio.UscitaVersione): l'aiutante dello scambio vuole la versione nella prima riga e
// accetta solo righe «sa: …» dopo; per il torna-indietro vuole «sa: torna-indietro-1» dalla versione di prima. Dalla
// 215b (D-231) anche «sa: torna-indietro-2»: la pagina e gestrip notte la vogliono dalla versione di prima per il
// ritorno prenotato.
func comandoVersione(args []string, out io.Writer, v string) error {
	if len(args) != 0 {
		return errUsoVersione
	}
	_, err := io.WriteString(out, scambio.UscitaVersione(v))
	return err
}

// cartellaDaVerificare legge l'unico argomento di verifica-pacchetto: una cartella, non un'opzione.
func cartellaDaVerificare(args []string) (string, error) {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
		return "", errUsoVerificaPacchetto
	}
	return args[0], nil
}

// verificaDelProgramma è la verifica di produzione: chiavi del programma e versione corrente data (main passa
// versione.Versione).
func verificaDelProgramma(corrente string) func(string) (pacchetto.Risultato, error) {
	return func(cartella string) (pacchetto.Risultato, error) {
		return pacchetto.VerificaConChiaviDelProgramma(cartella, corrente)
	}
}

// comandoVerificaPacchetto verifica la cartella con verifica (main passa verificaDelProgramma; i test una verifica con
// chiavi finte). Con il pacchetto buono stampa versione, canale, numero di file ed esito; con un rifiuto restituisce il
// *pacchetto.Rifiuto e non stampa niente del manifest, che non è affidabile. Se la stampa fallisce l'errore non è un
// rifiuto.
func comandoVerificaPacchetto(cartella string, out io.Writer, verifica func(string) (pacchetto.Risultato, error)) error {
	r, err := verifica(cartella)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "versione: %s\ncanale: %s\nfile: %d\nesito: pacchetto buono (firma, versione, inventario "+
		"e impronte verificati; non ho installato né scritto niente)\n", r.Versione, r.Manifest.Canale, len(r.Manifest.File))
	if err != nil {
		return fmt.Errorf("pacchetto buono ma non riesco a scrivere l'esito: %w", err)
	}
	return nil
}

// messaggioVerificaPacchetto è la riga per stderr quando verifica-pacchetto non esce con 0 (sempre con 1): un rifiuto
// del pacchetto o un altro errore, ognuno con le sue parole.
func messaggioVerificaPacchetto(err error) string {
	var r *pacchetto.Rifiuto
	if errors.As(err, &r) {
		return "gestrip: pacchetto rifiutato: " + r.Messaggio
	}
	return "gestrip: verifica-pacchetto: " + err.Error()
}
