package scambio

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Il marcatore «sa: torna-indietro-2» (slice 215b, D-231): l'uscita di `gestrip versione` lo dichiara accanto a
// «sa: torna-indietro-1», l'aiutante accetta l'uscita nuova (anche chiedendo la -1), e ControllaVersioneQui lancia
// `versione` come l'utente del processo con lo stesso controllo dell'aiutante.

// L'aiutante legge l'uscita nuova di `gestrip versione`: la versione nella prima riga, le due capacità dopo.
func TestAiutanteAccettaLUscitaConIlMarcatore(t *testing.T) {
	uscita := UscitaVersione("1.4.0")
	ver, sa, ok := leggiUscitaVersione(uscita)
	if !ok || ver != "1.4.0" || len(sa) != 2 || sa[0] != CapacitaTornaIndietro || sa[1] != CapacitaPrenotazione {
		t.Fatalf("%q: %v %v %v", uscita, ver, sa, ok)
	}
	bin := copione(t, "printf '"+strings.ReplaceAll(uscita, "\n", `\n`)+"'")
	for _, capacita := range []string{"", CapacitaTornaIndietro, CapacitaPrenotazione} {
		if err := versioneDiProva.Controlla(context.Background(), bin, "1.4.0", capacita, utenteDiProva); err != nil {
			t.Errorf("capacità %q: %v", capacita, err)
		}
	}
	if CapacitaPrenotazione != "torna-indietro-2" {
		t.Fatalf("marcatore %q", CapacitaPrenotazione)
	}
}

// ControllaVersioneQui: con il marcatore va; senza dà ErrSenzaCapacita; un binario che non c'è un errore con
// fs.ErrNotExist; il tempo massimo vale.
func TestControllaVersioneQui(t *testing.T) {
	con := copione(t, `echo 1.4.0; echo "sa: torna-indietro-1"; echo "sa: torna-indietro-2"`)
	if err := ControllaVersioneQui(context.Background(), con, "1.4.0", CapacitaPrenotazione, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	senza := copione(t, `echo 1.4.0; echo "sa: torna-indietro-1"`)
	if err := ControllaVersioneQui(context.Background(), senza, "1.4.0", CapacitaPrenotazione, 5*time.Second); !errors.Is(err, ErrSenzaCapacita) {
		t.Fatalf("senza marcatore: %v", err)
	}
	// Secondo giro della 215b: un'altra versione si riconosce (di notte la prenotazione decade), il testo resta.
	altra := copione(t, `echo 1.4.1; echo "sa: torna-indietro-1"; echo "sa: torna-indietro-2"`)
	if err := ControllaVersioneQui(context.Background(), altra, "1.4.0", CapacitaPrenotazione, 5*time.Second); !errors.Is(err, ErrVersioneDiversa) ||
		!strings.Contains(err.Error(), "stampa") || errors.Is(err, ErrSenzaCapacita) {
		t.Fatalf("altra versione: %v", err)
	}
	if err := ControllaVersioneQui(context.Background(), senza, "1.4.0", CapacitaPrenotazione, 5*time.Second); errors.Is(err, ErrVersioneDiversa) {
		t.Fatalf("senza marcatore come versione diversa: %v", err)
	}
	// Terzo giro: uscita fuori formato e tempo scaduto riconoscibili, con il testo di sempre.
	strana := copione(t, `echo 1.4.0; echo "ciao mondo"`)
	if err := ControllaVersioneQui(context.Background(), strana, "1.4.0", CapacitaPrenotazione, 5*time.Second); !errors.Is(err, ErrUscitaVersione) ||
		!strings.Contains(err.Error(), "stampa") || errors.Is(err, ErrVersioneDiversa) {
		t.Fatalf("uscita strana: %v", err)
	}
	manca := filepath.Join(t.TempDir(), "gestrip")
	if err := ControllaVersioneQui(context.Background(), manca, "1.4.0", CapacitaPrenotazione, 5*time.Second); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("binario assente: %v", err)
	}
	lento := copione(t, "/bin/sleep 30")
	inizio := time.Now()
	if err := ControllaVersioneQui(context.Background(), lento, "1.4.0", CapacitaPrenotazione, 300*time.Millisecond); err == nil ||
		!strings.Contains(err.Error(), "tempo") || !errors.Is(err, ErrTempoVersione) {
		t.Fatalf("lento: %v", err)
	}
	if time.Since(inizio) > 5*time.Second {
		t.Fatal("il tempo massimo non vale")
	}
	if BinarioDi("/opt/gestrip", "1.4.0") != "/opt/gestrip/releases/1.4.0/bin/gestrip" {
		t.Fatal(BinarioDi("/opt/gestrip", "1.4.0"))
	}
}
