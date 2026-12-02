package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

// Gli oggetti dell'archivio per la raccolta dei file orfani (slice 144): list_objects/0, object_identity/1,
// same_object?/1, referenced?/1 e deletion_pending?/1 dello standalone.

// inventario: RIP-S-57, RIP-S-55
// Oggetti dà i file normali e non vuoti con il nome di una chiave, in ordine di nome; restano fuori i temporanei, i nomi
// che non sono una chiave, le cartelle, i link (anche verso un oggetto) e i file vuoti. Una cartella che non c'è non ha
// oggetti; una che non si legge è ErrSalvataggio.
func TestOggetti(t *testing.T) {
	b := bancoPulizia(t)
	var chiavi []string
	for _, c := range []string{"uno", "due", "tre"} {
		chiavi = append(chiavi, b.oggetto(t, c))
	}
	slices.Sort(chiavi)
	vuoto := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	link := "00" + chiavi[0][2:]
	cartella := "ff" + chiavi[0][2:]
	for _, f := range []func() error{
		func() error { return os.WriteFile(filepath.Join(b.media, ".upload-abc"), []byte("x"), 0o600) },
		func() error { return os.WriteFile(filepath.Join(b.media, "LEGGIMI"), []byte("x"), 0o600) },
		func() error { return os.WriteFile(filepath.Join(b.media, chiavi[0][:63]), []byte("x"), 0o600) },
		func() error { return os.WriteFile(filepath.Join(b.media, vuoto), nil, 0o400) },
		func() error { return os.Symlink(filepath.Join(b.media, chiavi[0]), filepath.Join(b.media, link)) },
		func() error { return os.Mkdir(filepath.Join(b.media, cartella), 0o700) },
	} {
		if err := f(); err != nil {
			t.Fatal(err)
		}
	}
	oo, err := b.a.Oggetti()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range oo {
		got = append(got, o.Chiave)
		fi, err := os.Lstat(filepath.Join(b.media, o.Chiave))
		if err != nil {
			t.Fatal(err)
		}
		if o.Byte != fi.Size() || !o.Modificato.Equal(fi.ModTime()) || o.Cambiato.Before(o.Modificato) {
			t.Errorf("%s: %+v", o.Chiave, o)
		}
	}
	if !reflect.DeepEqual(got, chiavi) {
		t.Errorf("oggetti %v, attesi %v", got, chiavi)
	}
	if v, err := Nuovo(filepath.Join(t.TempDir(), "non-c-e")).Oggetti(); err != nil || v != nil {
		t.Errorf("cartella che non c'è: %v, %v", v, err)
	}
	if os.Geteuid() != 0 {
		if err := os.Chmod(b.media, 0o000); err != nil {
			t.Fatal(err)
		}
		_, err := b.a.Oggetti()
		_ = os.Chmod(b.media, 0o700)
		if !errors.Is(err, ErrSalvataggio) {
			t.Errorf("cartella che non si legge: %v", err)
		}
	}
	if _, ok := b.a.Oggetto("non una chiave"); ok {
		t.Error("una chiave non valida è un oggetto")
	}
}

// inventario: RIP-S-55
// Stesso è same_object?/1: un file tolto e risalvato con lo stesso contenuto (un altro inode), o con le ore cambiate, non
// è più lo stesso; lo stesso file riletto sì.
func TestOggettoStesso(t *testing.T) {
	b := bancoPulizia(t)
	k := b.oggetto(t, "contenuto")
	o, ok := b.a.Oggetto(k)
	if !ok {
		t.Fatal("oggetto mancante")
	}
	if ora, _ := b.a.Oggetto(k); !ora.Stesso(o) {
		t.Error("lo stesso file non è lo stesso")
	}
	if (Oggetto{}).Stesso(o) || o.Stesso(Oggetto{}) {
		t.Error("l'oggetto vuoto è uguale a un file")
	}
	vecchio := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(b.media, k), vecchio, vecchio); err != nil {
		t.Fatal(err)
	}
	toccato, _ := b.a.Oggetto(k)
	if toccato.Stesso(o) || !toccato.Modificato.Equal(vecchio) {
		t.Errorf("file toccato uguale: %+v", toccato)
	}
	if err := os.Remove(filepath.Join(b.media, k)); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.a.Oggetto(k); ok {
		t.Error("un file tolto è ancora un oggetto")
	}
	time.Sleep(10 * time.Millisecond)
	b.oggetto(t, "contenuto")
	nuovo, _ := b.a.Oggetto(k)
	if nuovo.Stesso(toccato) || nuovo.Stesso(o) {
		t.Error("un file risalvato è lo stesso di prima")
	}
	// Stessi byte e ore, un altro file: non lo stesso.
	altro := nuovo
	altro.fi, _ = os.Lstat(filepath.Join(b.media, b.oggetto(t, "altro contenuto")))
	if altro.Stesso(nuovo) {
		t.Error("un altro inode è lo stesso file")
	}
	for _, cambia := range []func(*Oggetto){
		func(x *Oggetto) { x.Chiave = "00" + x.Chiave[2:] },
		func(x *Oggetto) { x.Byte++ },
		func(x *Oggetto) { x.Modificato = x.Modificato.Add(time.Nanosecond) },
		func(x *Oggetto) { x.Cambiato = x.Cambiato.Add(time.Nanosecond) },
	} {
		x := nuovo
		cambia(&x)
		if x.Stesso(nuovo) || nuovo.Stesso(x) {
			t.Errorf("cambiato e ancora lo stesso: %+v", x)
		}
	}
}

// inventario: RIP-S-55
// SogliaBackup è il più tardo fra modifica e cambio, più un secondo (l'orologio grossolano del kernel), all'ultimo
// microsecondo del suo secondo (modified_at + 999 999 µs dello standalone).
func TestOggettoSogliaBackup(t *testing.T) {
	ora := func(s string) time.Time {
		x, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, c := range []struct{ mod, cam, attesa string }{
		{"2026-11-03T09:00:00.2Z", "2026-11-03T09:00:05.7Z", "2026-11-03T09:00:06.999999Z"},
		{"2026-11-03T09:00:07.1Z", "2026-11-03T09:00:05.7Z", "2026-11-03T09:00:08.999999Z"},
		{"2026-11-03T09:00:00Z", "2026-11-03T09:00:00Z", "2026-11-03T09:00:01.999999Z"},
		{"2026-11-03T09:00:00.999999999Z", "2026-11-03T08:00:00Z", "2026-11-03T09:00:01.999999Z"},
		{"2026-11-03T10:00:00.5+01:00", "2026-11-03T08:00:00Z", "2026-11-03T09:00:01.999999Z"},
	} {
		o := Oggetto{Modificato: ora(c.mod), Cambiato: ora(c.cam)}
		if s := o.SogliaBackup(); !s.Equal(ora(c.attesa)) || s.Location() != time.UTC {
			t.Errorf("%s, %s: %v, attesa %s", c.mod, c.cam, s, c.attesa)
		}
	}
}

// inventario: RIP-S-57, RIP-S-55
// UsateOInCoda, Usata e InCoda: una chiave usata da ognuna delle colonne di Riferimenti, o in coda, è fra le usate; una
// chiave che nessuno nomina no. Usata non conta la coda e InCoda non conta le righe.
func TestUsateOInCoda(t *testing.T) {
	ctx := context.Background()
	b := bancoPulizia(t)
	b.basi(t)
	usate := map[string]bool{}
	for _, r := range Riferimenti {
		k := b.oggetto(t, "usato da "+r.Tabella+"."+r.Colonna)
		b.usa(t, r, k)
		usate[k] = true
		if u, err := Usata(ctx, b.d.Lettura, k); err != nil || !u {
			t.Errorf("Usata di %s.%s: %v, %v", r.Tabella, r.Colonna, u, err)
		}
		if c, err := InCoda(ctx, b.d.Lettura, k); err != nil || c {
			t.Errorf("InCoda di %s.%s: %v, %v", r.Tabella, r.Colonna, c, err)
		}
	}
	coda := b.oggetto(t, "in coda")
	b.accoda(t, coda)
	usate[coda] = true
	if u, err := Usata(ctx, b.d.Lettura, coda); err != nil || u {
		t.Errorf("Usata della chiave in coda: %v, %v", u, err)
	}
	if c, err := InCoda(ctx, b.d.Lettura, coda); err != nil || !c {
		t.Errorf("InCoda della chiave in coda: %v, %v", c, err)
	}
	libero := b.oggetto(t, "nessuno")
	if u, err := Usata(ctx, b.d.Lettura, libero); err != nil || u {
		t.Errorf("Usata di un orfano: %v, %v", u, err)
	}
	if c, err := InCoda(ctx, b.d.Lettura, libero); err != nil || c {
		t.Errorf("InCoda di un orfano: %v, %v", c, err)
	}
	b.esegui(t, `UPDATE buste SET firma_chiave = NULL`)
	firma := ""
	for k := range usate {
		if u, _ := Usata(ctx, b.d.Lettura, k); !u && k != coda {
			firma = k
		}
	}
	delete(usate, firma) // la firma azzerata senza evento non è più usata
	got, err := UsateOInCoda(ctx, b.d.Lettura)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, usate) {
		t.Errorf("usate o in coda %v,\nattese %v", got, usate)
	}
	b.esegui(t, `DROP TABLE immagini_negozio`)
	if _, err := UsateOInCoda(ctx, b.d.Lettura); err == nil {
		t.Error("una tabella di Riferimenti che manca non è un errore")
	}
	if _, err := Usata(ctx, b.d.Lettura, libero); err == nil {
		t.Error("Usata senza una tabella di Riferimenti non è un errore")
	}
}
