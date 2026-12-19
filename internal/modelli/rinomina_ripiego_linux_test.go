package modelli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// Slice 222b: la rinomina di modelli passa da disco.RinominaConRipiego, con gli agganci renameat2 e linkat del
// pacchetto. Dove renameat2 RENAME_NOREPLACE non c'è (EINVAL, ENOSYS) si pubblica con link + unlink.

func fingiRinomina(t *testing.T, errR, errL error) {
	t.Helper()
	vr, vl := renameat2, linkat
	t.Cleanup(func() { renameat2, linkat = vr, vl })
	renameat2 = func(int, string, int, string, uint) error { return errR }
	if errL != nil {
		linkat = func(int, string, int, string, int) error { return errL }
	}
}

// S30 (ricevuta 202): con EINVAL o ENOSYS lo scaricamento si pubblica lo stesso, con il collegamento.
func TestScaricaConRipiegoSuLink(t *testing.T) {
	for _, e := range []error{unix.EINVAL, unix.ENOSYS} {
		t.Run(e.Error(), func(t *testing.T) {
			fingiRinomina(t, e, nil)
			dati := datiDiProva(dimensioneProva)
			s := nuovoServer(t, serviTutto(dati))
			v := voceDi(s, dati)
			cartella := cartellaDiProva(t)
			if _, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v); err != nil {
				t.Fatal(err)
			}
			controllaBuono(t, cartella, v)
		})
	}
}

// Né renameat2 né link: ErrRinominaNonSupportata con le due cause, il nome finale non c'è, il .parziale verificato
// resta.
func TestScaricaRinominaNonSupportata(t *testing.T) {
	fingiRinomina(t, unix.EINVAL, unix.EPERM)
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	_, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if !errors.Is(err, ErrRinominaNonSupportata) || !errors.Is(err, unix.EINVAL) || !errors.Is(err, unix.EPERM) {
		t.Fatalf("errore %v", err)
	}
	atteso := ErrRinominaNonSupportata.Error() + " (renameat2: " + unix.EINVAL.Error() + "; link: " +
		unix.EPERM.Error() + ")"
	if err.Error() != atteso {
		t.Errorf("testo %q, atteso %q", err.Error(), atteso)
	}
	if !strings.Contains(err.Error(), "sposta la cartella dei modelli su un disco locale") {
		t.Errorf("il messaggio non dice cosa fare: %q", err.Error())
	}
	nonCe(t, Percorso(cartella, v))
	if !bytes.Equal(leggi(t, Percorso(cartella, v)+EstensioneParziale), dati) {
		t.Error("file scaricato perso")
	}
}

// Link EEXIST: come prima, fs.ErrExist, che Scarica traduce in ErrFinaleDiverso.
func TestRinominaRipiegoSuNomeCheCe(t *testing.T) {
	fingiRinomina(t, unix.ENOSYS, nil)
	dir := t.TempDir()
	da, a := filepath.Join(dir, "m.gguf"+EstensioneParziale), filepath.Join(dir, "m.gguf")
	scrivi(t, da, []byte("nuovo"), 0o600)
	scrivi(t, a, []byte("altro"), 0o600)
	err := rinominaSenzaSovrascrivere(da, a)
	var le *os.LinkError
	if !errors.Is(err, fs.ErrExist) || !errors.As(err, &le) || le.Op != "link" {
		t.Fatalf("errore %#v", err)
	}
	if string(leggi(t, a)) != "altro" {
		t.Error("sovrascritto")
	}
}

// Link riuscito ma il .parziale non si toglie: un errore con il nome del parziale e la causa; il modello è
// pubblicato.
func TestRinominaRipiegoParzialeRimasto(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root la cartella senza scrittura si scrive lo stesso")
	}
	fingiRinomina(t, unix.EINVAL, nil)
	base := t.TempDir()
	partenza := filepath.Join(base, "partenza")
	mustMkdir(t, partenza)
	da, a := filepath.Join(partenza, "m.gguf"+EstensioneParziale), filepath.Join(base, "m.gguf")
	scrivi(t, da, []byte("nuovo"), 0o600)
	if err := os.Chmod(partenza, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(partenza, 0o700) })
	err := rinominaSenzaSovrascrivere(da, a)
	if err == nil {
		t.Fatal("nessun errore con il .parziale rimasto")
	}
	atteso := "modelli: modello pubblicato con un collegamento, ma m.gguf" + EstensioneParziale + " non si toglie: "
	if !strings.HasPrefix(err.Error(), atteso) || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("errore %q, atteso che cominci con %q e con EACCES", err.Error(), atteso)
	}
	if string(leggi(t, a)) != "nuovo" {
		t.Error("modello non pubblicato")
	}
}

// Un errore di link che non dice «non supportato» (ENOSPC, EROFS, EACCES, EIO…) torna come *os.LinkError «link»,
// come con os.Link prima della 222b: niente consiglio di spostare la cartella.
func TestRinominaRipiegoAltroErroreDiLink(t *testing.T) {
	for _, e := range []error{unix.ENOSPC, unix.EDQUOT, unix.EROFS, unix.EACCES, unix.ENOENT, unix.EIO} {
		fingiRinomina(t, unix.EINVAL, e)
		dir := t.TempDir()
		da, a := filepath.Join(dir, "m.gguf"+EstensioneParziale), filepath.Join(dir, "m.gguf")
		scrivi(t, da, []byte("nuovo"), 0o600)
		err := rinominaSenzaSovrascrivere(da, a)
		var le *os.LinkError
		if !errors.As(err, &le) || le.Op != "link" || le.Old != da || le.New != a || !errors.Is(err, e) ||
			errors.Is(err, ErrRinominaNonSupportata) {
			t.Errorf("%v: errore %#v, atteso *os.LinkError link", e, err)
		}
		if want := (&os.LinkError{Op: "link", Old: da, New: a, Err: e}).Error(); err != nil && err.Error() != want {
			t.Errorf("%v: testo %q, atteso %q", e, err.Error(), want)
		}
	}
	// EPERM, EOPNOTSUPP ed ENOSYS invece sono «non supportato».
	for _, e := range []error{unix.EPERM, unix.EOPNOTSUPP, unix.ENOSYS} {
		fingiRinomina(t, unix.ENOSYS, e)
		dir := t.TempDir()
		da := filepath.Join(dir, "m.gguf"+EstensioneParziale)
		scrivi(t, da, []byte("nuovo"), 0o600)
		if err := rinominaSenzaSovrascrivere(da, filepath.Join(dir, "m.gguf")); !errors.Is(err, ErrRinominaNonSupportata) {
			t.Errorf("%v: errore %v, atteso ErrRinominaNonSupportata", e, err)
		}
	}
}

// linkat interrotta (EINTR) si ripete, come faceva os.Link.
func TestRinominaRipiegoLinkInterrotto(t *testing.T) {
	vr, vl := renameat2, linkat
	t.Cleanup(func() { renameat2, linkat = vr, vl })
	renameat2 = func(int, string, int, string, uint) error { return unix.EINVAL }
	chiamate := 0
	linkat = func(dfd int, da string, adfd int, a string, flag int) error {
		chiamate++
		if chiamate <= 2 {
			return unix.EINTR
		}
		return unix.Linkat(dfd, da, adfd, a, flag)
	}
	dir := t.TempDir()
	da, a := filepath.Join(dir, "m.gguf"+EstensioneParziale), filepath.Join(dir, "m.gguf")
	scrivi(t, da, []byte("nuovo"), 0o600)
	if err := rinominaSenzaSovrascrivere(da, a); err != nil {
		t.Fatal(err)
	}
	if chiamate != 3 || string(leggi(t, a)) != "nuovo" {
		t.Errorf("linkat chiamata %d volte", chiamate)
	}
	nonCe(t, da)
}

// Da capo a fondo: senza renameat2 (ENOSYS) e con un file finale comparso prima della pubblicazione, link dà EEXIST
// e Scarica risponde ErrFinaleDiverso; il file comparso resta, quello scaricato resta come .parziale.
func TestScaricaRipiegoFinaleComparso(t *testing.T) {
	fingiRinomina(t, unix.ENOSYS, nil)
	dati := datiDiProva(dimensioneProva)
	s := nuovoServer(t, serviTutto(dati))
	v := voceDi(s, dati)
	cartella := cartellaDiProva(t)
	primaDiPubblicare = func(finale string) { scrivi(t, finale, []byte("altro"), 0o600) }
	t.Cleanup(func() { primaDiPubblicare = nil })
	_, err := scaricatoreDi(s).Scarica(context.Background(), cartella, v)
	if !errors.Is(err, ErrFinaleDiverso) || !strings.Contains(err.Error(), "comparso") {
		t.Fatalf("errore %v", err)
	}
	if string(leggi(t, Percorso(cartella, v))) != "altro" {
		t.Error("file comparso sovrascritto")
	}
	if !bytes.Equal(leggi(t, Percorso(cartella, v)+EstensioneParziale), dati) {
		t.Error("file scaricato perso")
	}
}
