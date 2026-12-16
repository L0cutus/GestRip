package modelli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Il ricordo della verifica (slice 203) sta solo in memoria: la prima volta lo SHA-256 si calcola sempre, poi solo se
// il file cambia (dimensione, ora di modifica o di cambio, inode, dispositivo) o se cambia la voce o la cartella. Si
// ricordano Buono e ImprontaDiversa (revisione M1: un file rovinato e fermo non si ricalcola a ogni tentativo).
func TestRicordoDellaVerifica(t *testing.T) {
	ctx := context.Background()
	cartella := t.TempDir()
	dati := datiDiProva(64 << 10)
	v := Voce{Nome: "prova", File: "prova.gguf", URL: "https://esempio.invalid/prova.gguf", Dimensione: int64(len(dati)),
		SHA256: improntaDiByte(dati), Licenza: "Apache-2.0"}
	p := Percorso(cartella, v)
	var r Ricordo
	controlla := func(cosa string, want Stato, calcoli int) {
		t.Helper()
		st, err := r.Verifica(ctx, cartella, v)
		if err != nil || st != want || r.calcoli != calcoli {
			t.Fatalf("%s: stato %v err %v calcoli %d; voglio %v e %d", cosa, st, err, r.calcoli, want, calcoli)
		}
	}
	controlla("assente", Assente, 0)
	if err := os.WriteFile(p, dati, 0o400); err != nil {
		t.Fatal(err)
	}
	controlla("prima volta", Buono, 1)
	controlla("seconda volta", Buono, 1)
	controlla("terza volta", Buono, 1)

	// Stessa dimensione, contenuto diverso (e ora di modifica rimessa com'era): si rifà e non si ricorda.
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	altri := append([]byte(nil), dati...)
	altri[100] ^= 0xff
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, altri, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	controlla("cambiato", ImprontaDiversa, 2)
	controlla("cambiato, di nuovo", ImprontaDiversa, 2)
	controlla("cambiato, terza volta", ImprontaDiversa, 2)

	if err := os.WriteFile(p, dati, 0o600); err != nil {
		t.Fatal(err)
	}
	controlla("rimesso", Buono, 3)
	controlla("rimesso, di nuovo", Buono, 3)

	// Solo l'ora di modifica: si rifà.
	if err := os.Chtimes(p, time.Now(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	controlla("ora cambiata", Buono, 4)
	controlla("ora cambiata, di nuovo", Buono, 4)

	// Un file nuovo con lo stesso contenuto al posto del vecchio (altro inode): si rifà.
	nuovo := filepath.Join(cartella, "nuovo")
	if err := os.WriteFile(nuovo, dati, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(nuovo, p); err != nil {
		t.Fatal(err)
	}
	controlla("sostituito", Buono, 5)

	// Un'altra cartella o un'altra voce non usano il ricordo.
	altra := t.TempDir()
	if err := os.WriteFile(Percorso(altra, v), dati, 0o400); err != nil {
		t.Fatal(err)
	}
	if st, err := r.Verifica(ctx, altra, v); err != nil || st != Buono || r.calcoli != 6 {
		t.Fatalf("altra cartella: %v %v %d", st, err, r.calcoli)
	}
	v2 := v
	v2.Nome = "prova2"
	if st, err := r.Verifica(ctx, altra, v2); err != nil || st != Buono || r.calcoli != 7 {
		t.Fatalf("altra voce: %v %v %d", st, err, r.calcoli)
	}

	// Il file tolto: si vede subito, anche con un ricordo buono.
	if err := os.Remove(Percorso(altra, v)); err != nil {
		t.Fatal(err)
	}
	if st, err := r.Verifica(ctx, altra, v2); err != nil || st != Assente {
		t.Fatalf("tolto: %v %v", st, err)
	}

	// Il contesto finito ferma il calcolo: errore, niente ricordo.
	var r2 Ricordo
	finito, annulla := context.WithCancel(ctx)
	annulla()
	if _, err := r2.Verifica(finito, cartella, v); err == nil {
		t.Fatal("contesto finito senza errore")
	}
	if st, err := r2.Verifica(ctx, cartella, v); err != nil || st != Buono || r2.calcoli != 2 {
		t.Fatalf("dopo il contesto finito: %v %v %d", st, err, r2.calcoli)
	}
}

// Un file cambiato mentre si calcola lo SHA-256 (fra la lettura e lo stat «dopo» sullo stesso descrittore) non si
// ricorda: l'esito vale per i byte letti, non per il file com'è adesso. Senza il confronto fra la chiave di prima e
// quella di dopo, qui il ricordo direbbe Buono per un file rovinato.
func TestRicordoFileCambiatoDuranteIlCalcolo(t *testing.T) {
	ctx := context.Background()
	cartella := t.TempDir()
	dati := datiDiProva(64 << 10)
	v := Voce{Nome: "prova", File: "prova.gguf", URL: "https://esempio.invalid/prova.gguf", Dimensione: int64(len(dati)),
		SHA256: improntaDiByte(dati), Licenza: "Apache-2.0"}
	p := Percorso(cartella, v)
	if err := os.WriteFile(p, dati, 0o600); err != nil {
		t.Fatal(err)
	}
	rovinati := append([]byte(nil), dati...)
	rovinati[7] ^= 0xff
	var r Ricordo
	r.dopoIlCalcolo = func() {
		r.dopoIlCalcolo = nil // una volta sola
		f, err := os.OpenFile(p, os.O_WRONLY, 0)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := f.WriteAt(rovinati[7:8], 7); err != nil {
			t.Error(err)
		}
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}
	if st, err := r.Verifica(ctx, cartella, v); err != nil || st != Buono || r.calcoli != 1 {
		t.Fatalf("primo calcolo (sui byte buoni): %v %v %d", st, err, r.calcoli)
	}
	if st, err := r.Verifica(ctx, cartella, v); err != nil || st != ImprontaDiversa || r.calcoli != 2 {
		t.Fatalf("dopo il cambio durante il calcolo: %v %v %d; voglio un nuovo calcolo e l'impronta diversa", st, err, r.calcoli)
	}
}

// ControllaCartella (revisione M2 della 203) è il controllo della 202 in sola lettura: una cartella vera, non un
// collegamento, non scrivibile dal gruppo o dagli altri, dell'utente del processo; non crea niente.
func TestControllaCartella(t *testing.T) {
	buona := t.TempDir()
	if err := os.Chmod(buona, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := ControllaCartella(buona); err != nil {
		t.Errorf("cartella 0700 del processo: %v", err)
	}
	if err := os.Chmod(buona, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ControllaCartella(buona); err != nil {
		t.Errorf("cartella 0755 (leggibile da altri) del processo: %v", err)
	}
	manca := filepath.Join(t.TempDir(), "manca")
	if err := ControllaCartella(manca); !errors.Is(err, ErrCartella) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("cartella che manca: %v", err)
	}
	if _, err := os.Lstat(manca); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ControllaCartella ha creato la cartella: %v", err)
	}
	for _, perm := range []os.FileMode{0o770, 0o702, 0o777} {
		d := t.TempDir()
		if err := os.Chmod(d, perm); err != nil {
			t.Fatal(err)
		}
		if err := ControllaCartella(d); !errors.Is(err, ErrCartella) {
			t.Errorf("%04o: %v", perm, err)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if err := ControllaCartella(link); !errors.Is(err, ErrCartella) {
		t.Errorf("collegamento: %v", err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ControllaCartella(file); !errors.Is(err, ErrCartella) {
		t.Errorf("file: %v", err)
	}
	uidDelProcesso = func() int { return os.Geteuid() + 1 }
	t.Cleanup(func() { uidDelProcesso = os.Geteuid })
	if err := ControllaCartella(buona); !errors.Is(err, ErrCartella) {
		t.Errorf("cartella di un altro utente: %v", err)
	}
}
