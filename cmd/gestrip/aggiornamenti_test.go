package main

import (
	"path/filepath"
	"testing"

	"github.com/L0cutus/gestrip/internal/apparecchio"
)

// Il controllo degli aggiornamenti di serve (slice 213, D-223): parte solo con l'indirizzo del server scritto nel file
// dell'apparecchio e un programma con la versione; senza, niente controllo e nessuna connessione.
func TestControlloAggiornamentiDiServe(t *testing.T) {
	vere := ciSonoChiavi
	t.Cleanup(func() { ciSonoChiavi = vere })
	ciSonoChiavi = func() bool { return true }
	dati := t.TempDir()
	if c := controlloAggiornamenti(apparecchio.Configurazione{}, dati, "1.2.0", nil, nil); c != nil {
		t.Fatal("controllo acceso senza indirizzo")
	}
	conf := apparecchio.Configurazione{IndirizzoAggiornamenti: "https://aggiornamenti.esempio.invalid", CanaleAggiornamenti: "beta"}
	if c := controlloAggiornamenti(conf, dati, "sviluppo", nil, nil); c != nil {
		t.Fatal("controllo acceso sul programma di sviluppo")
	}
	c := controlloAggiornamenti(conf, dati, "1.2.0", nil, nil)
	if c == nil {
		t.Fatal("controllo spento con l'indirizzo")
	}
	if c.Indirizzo != conf.IndirizzoAggiornamenti || c.Canale != "beta" || c.Programma != "1.2.0" ||
		c.Cartella != filepath.Join(dati, "aggiornamenti") {
		t.Fatalf("%+v", c)
	}
	// Senza chiavi fidate nel programma (oggi, fino alla D-201) il controllo non parte, e il motivo lo dice.
	ciSonoChiavi = vere
	if c, motivo := controlloAggiornamentiCon(conf, dati, "1.2.0", nil, nil); c != nil || motivo != "nessuna chiave di firma" {
		t.Fatalf("senza chiavi: %v %q", c, motivo)
	}
	// Senza una versione pronta il banner tace.
	if _, _, ok := (prontoDelControllo{c}).Pronto(); ok {
		t.Fatal("pronto")
	}
}
