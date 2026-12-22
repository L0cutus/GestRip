package main

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// Il processo vero: verifica-pacchetto con le chiavi del programma (vuote) esce con 1 e il messaggio fisso anche con
// un pacchetto ben firmato; con argomenti sbagliati esce con 2; versione stampa «sviluppo» (il binario dei test non
// ha -ldflags) ed esce con 0.
func TestVerificaPacchettoProcessoVero(t *testing.T) {
	dir, _ := pacchettoFinto(t, "1.3.0", "stabile")
	esegui := func(argomenti ...string) (string, string, int) {
		t.Helper()
		var out bytes.Buffer
		cmd, righe := figlioCon(t, func(c *exec.Cmd) { c.Stdout = &out }, nil, argomenti...)
		stderr, err := uscitaEntro(t, cmd, righe, tempoUscitaGiornale)
		var uscita *exec.ExitError
		switch {
		case err == nil:
			return out.String(), stderr, 0
		case errors.As(err, &uscita):
			return out.String(), stderr, uscita.ExitCode()
		}
		t.Fatal(err)
		return "", "", -1
	}
	out, e, codice := esegui("verifica-pacchetto", dir)
	if codice != 1 || e != "gestrip: pacchetto rifiutato: nessuna chiave di firma nel programma: aggiornamenti disattivati\n" || out != "" {
		t.Errorf("verifica-pacchetto: uscita %d, stdout %q, stderr %q", codice, out, e)
	}
	for _, args := range [][]string{{"verifica-pacchetto"}, {"verifica-pacchetto", dir, dir}, {"verifica-pacchetto", "-x"}} {
		if _, e, codice := esegui(args...); codice != 2 || !strings.Contains(e, "uso: gestrip verifica-pacchetto CARTELLA") {
			t.Errorf("%q: uscita %d, stderr %q", args, codice, e)
		}
	}
	if out, _, codice := esegui("versione"); codice != 0 || out != "sviluppo\nsa: torna-indietro-1\nsa: torna-indietro-2\n" {
		t.Errorf("versione: uscita %d, stdout %q", codice, out)
	}
	if _, _, codice := esegui("versione", "x"); codice != 2 {
		t.Errorf("versione x: uscita %d", codice)
	}
}
